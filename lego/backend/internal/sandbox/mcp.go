/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package sandbox

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// spawnSandboxArgs is the MCP input for spawn_sandbox, Render's create-sandbox
// body plus template. TestSpawnSandboxArgumentsStateTheirLimits holds the
// limits its descriptions state to the ones Create enforces.
type spawnSandboxArgs struct {
	Template           string            `json:"template,omitempty" jsonschema:"the registered template to start from; default base"`
	Plan               string            `json:"plan,omitempty" jsonschema:"the compute size: 1c-2g (1 CPU and 2 GB), 2c-4g, 4c-8g or 8c-16g, or a deprecated name: starter (0.5 CPU and 512 MB), standard (1c-2g) or pro (2c-4g). Default 1c-2g, or the source sandbox's plan when starting from a snapshot"`
	OwnerID            string            `json:"ownerId,omitempty"`
	Region             string            `json:"region,omitempty" jsonschema:"has no effect, so omit it: it is accepted because Render's clients send one, and every sandbox runs in the platform's region, which the answer's region names"`
	TimeoutSeconds     *int              `json:"timeoutSeconds,omitempty" jsonschema:"the longest the sandbox runs before it is terminated, in seconds: 0 for no timeout, or 60 to 2592000 (30 days). Default 86400, or the source sandbox's when starting from a snapshot. Resuming a suspended sandbox restarts it"`
	IdleTimeoutSeconds *int              `json:"idleTimeoutSeconds,omitempty" jsonschema:"seconds without activity before the sandbox is suspended: 0 to never suspend it, or 60 to 86400. Default 900, or the source sandbox's when starting from a snapshot"`
	NetworkPolicy      *NetworkPolicy    `json:"networkPolicy,omitempty" jsonschema:"what the sandbox can reach; default allow-all, or the source sandbox's policy when starting from a snapshot"`
	Name               string            `json:"name,omitempty" jsonschema:"a label for the sandbox: at most 64 characters, not starting with sbx-. Names are not unique, so address a sandbox by its id"`
	Env                map[string]string `json:"env,omitempty" jsonschema:"environment variables to set in the sandbox, as an object of names and string values: at most 100, and 256 KB across names and values. Values are never returned"`
	SandboxGroupID     string            `json:"sandboxGroupId,omitempty" jsonschema:"the sandbox group to create it in (sbg-…, from list_sandbox_groups); default the workspace's default group"`
	BuildID            string            `json:"buildId,omitempty" jsonschema:"start from this imported image (sbb-…, from list_sandbox_images) instead of the template's; it must have succeeded and be in the same sandbox group. Not with buildName, snapshotId or snapshotName"`
	BuildName          string            `json:"buildName,omitempty" jsonschema:"start from the sandbox group's newest succeeded import of this image name. Not with buildId, snapshotId or snapshotName"`
	SnapshotID         string            `json:"snapshotId,omitempty" jsonschema:"start from this snapshot (snp-…, from list_sandbox_snapshots); it must be available and in the same sandbox group. Not with snapshotName, buildId or buildName"`
	SnapshotName       string            `json:"snapshotName,omitempty" jsonschema:"start from the sandbox group's newest available snapshot of this name. Not with snapshotId, buildId or buildName"`
	ExposedPorts       []PortRequest     `json:"exposedPorts,omitempty" jsonschema:"ports to serve at public https URLs from the start: at most 10, each once; default none, also when starting from a snapshot"`
}

// listSandboxesArgs is the MCP input for list_sandboxes: Render's list filters.
type listSandboxesArgs struct {
	Status         []string `json:"status,omitempty" jsonschema:"only sandboxes in these statuses: creating, running, suspending, suspended, resuming, errored, terminated; default all but terminated"`
	Name           string   `json:"name,omitempty" jsonschema:"only sandboxes with exactly this name; several can share one"`
	SandboxGroupID string   `json:"sandboxGroupId,omitempty" jsonschema:"only the sandboxes of this group (sbg-…, from list_sandbox_groups)"`
}

type sandboxIDArgs struct {
	ID      string `json:"id" jsonschema:"the sandbox's id (sbx-…, from list_sandboxes)"`
	OwnerID string `json:"ownerId,omitempty"`
}

type suspendSandboxResult struct {
	Suspended bool `json:"suspended"`
}

// listExecutionsArgs is the MCP input for list_sandbox_executions: Render's
// cursor and limit.
type listExecutionsArgs struct {
	ID      string `json:"id" jsonschema:"the sandbox's id (sbx-…, from list_sandboxes)"`
	OwnerID string `json:"ownerId,omitempty"`
	Cursor  string `json:"cursor,omitempty" jsonschema:"the cursor of the previous page's last execution; omit it for the first page"`
	Limit   *int   `json:"limit,omitempty" jsonschema:"executions per page, 1 to 100; default 20"`
}

type listExecutionsResult struct {
	Executions []ExecutionEnvelope `json:"executions"`
}

type listSandboxesResult struct {
	Sandboxes []Sandbox `json:"sandboxes"`
}

type stopSandboxResult struct {
	Stopped bool `json:"stopped"`
}

// stopExecutionArgs is the MCP input for stop_sandbox_execution: the sandbox
// and the execution of it to stop (an exe- id, from list_sandbox_executions).
type stopExecutionArgs struct {
	SandboxID   string `json:"sandboxId" jsonschema:"the sandbox's id (sbx-…, from list_sandboxes)"`
	ExecutionID string `json:"executionId" jsonschema:"the execution to stop (exe-…, from list_sandbox_executions)"`
	OwnerID     string `json:"ownerId,omitempty"`
}

// execSandboxArgs is the MCP input for sandbox_exec: run one command in a
// sandbox and return its collected output + exit code.
type execSandboxArgs struct {
	ID      string `json:"id" jsonschema:"the sandbox's id (sbx-…, from list_sandboxes)"`
	Command string `json:"command" jsonschema:"the command line, run in a new shell (bash where the sandbox has it, else /bin/sh). The call waits at most 28 seconds for it (REQUEST_TIMEOUT) and returns at most 2 MiB of output (truncated)"`
	OwnerID string `json:"ownerId,omitempty"`
}

// mcpError keeps the domain's machine-readable refusal name visible in MCP's
// text error content. REST carries it in `code` and GraphQL in `extensions`;
// the MCP SDK otherwise serializes only Error(), which would erase the name.
// RegisterMCP wires the agent-facing sandbox tools (ADR042 D2 / ADR014 D3 —
// agents drive sandboxes from outside over MCP). spawn_sandbox mirrors the
// Render `ea sandbox create` intent; sandbox_exec runs a command via the same
// authorized gateway path the CLI uses, returning buffered output (no SSE dance).
func (s *Service) RegisterMCP(server *mcp.Server) {
	addTool(s, server, &mcp.Tool{Name: "spawn_sandbox", Title: "Spawn sandbox", Description: fmt.Sprintf("Create a hosted agent sandbox from a registered template and return its id and status. As on Render, the sandbox is returned creating while its image is pulled and it starts; list_sandboxes reads it running once it runs, and sandbox_exec waits for it. A create that fails after that reads errored. networkPolicy is Render's: omitted means allow-all (any public destination); {type:\"deny-all\"} blocks all outbound traffic; {type:\"allow-list\", rules:[{domain}]} allows only HTTPS to the listed hostnames (a leading *. covers one subdomain level). env sets environment variables inside the sandbox (at most %d, %d KB across names and values); values are never returned. sandboxGroupId puts it in one of the workspace's sandbox groups (list_sandbox_groups); omitted, it goes in the default group, which a workspace gets when it first needs one. A group at its concurrencyLimit refuses the create with SANDBOX_GROUP_CONCURRENCY_LIMIT. buildId (an sbb- id) or buildName starts it from an image imported into its group (import_sandbox_image); a name uses that group's newest succeeded import of it. snapshotId (an snp- id) or snapshotName starts it from a snapshot of its group (create_sandbox_snapshot) instead: it has the snapshot's files, and its plan, networkPolicy, timeoutSeconds and idleTimeoutSeconds default to the snapshot's source sandbox's; a name uses the group's newest available snapshot of it. exposedPorts ([{protocol:\"tcp\", port}], at most %d) serves those ports at public https URLs from the start, which the answer lists; expose_sandbox_port and hide_sandbox_port change them later.", maxSandboxEnvVars, maxSandboxEnvBytes/1024, MaxExposedPorts)},
		func(ctx context.Context, _ *mcp.CallToolRequest, in spawnSandboxArgs) (*mcp.CallToolResult, Sandbox, error) {
			sb, err := s.Create(ctx, CreateRequest{
				OwnerID:            in.OwnerID,
				Template:           in.Template,
				Plan:               Plan(in.Plan),
				Region:             in.Region,
				TimeoutSeconds:     in.TimeoutSeconds,
				IdleTimeoutSeconds: in.IdleTimeoutSeconds,
				NetworkPolicy:      in.NetworkPolicy,
				Name:               in.Name,
				Env:                in.Env,
				SandboxGroupID:     in.SandboxGroupID,
				BuildID:            in.BuildID,
				BuildName:          in.BuildName,
				SnapshotID:         in.SnapshotID,
				SnapshotName:       in.SnapshotName,
				ExposedPorts:       in.ExposedPorts,
			})
			return nil, sb, err
		})
	addTool(s, server, &mcp.Tool{Name: "list_sandboxes", Title: "List sandboxes", Description: "List the caller's workspace's sandboxes with their statuses. Optional status: a list of Render sandbox statuses to keep; omitted, terminated sandboxes are hidden. Optional sandboxGroupId keeps only that group's sandboxes."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in listSandboxesArgs) (*mcp.CallToolResult, listSandboxesResult, error) {
			out, err := s.listFiltered(ctx, in.Status, in.Name, in.SandboxGroupID)
			return nil, listSandboxesResult{Sandboxes: out}, err
		})
	addTool(s, server, &mcp.Tool{Name: "stop_sandbox", Title: "Stop sandbox", Description: "Terminate a sandbox by id (from list_sandboxes) and permanently delete its files. It cannot be resumed; suspend_sandbox stops it and keeps the files. Snapshots already taken of it and the shared filesystems it mounts are kept. Returns {stopped: true}, also for a sandbox that had already ended."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in sandboxIDArgs) (*mcp.CallToolResult, stopSandboxResult, error) {
			err := s.Terminate(core.WithWorkspace(ctx, in.OwnerID), in.ID)
			return nil, stopSandboxResult{Stopped: err == nil}, err
		})
	addTool(s, server, &mcp.Tool{Name: "suspend_sandbox", Title: "Suspend sandbox", Description: "Suspend a running sandbox by id (idempotent when already suspending or suspended). Open commands and connections end; the next connection resumes it.", Annotations: mcputil.DestructiveAnnotations(true)},
		func(ctx context.Context, _ *mcp.CallToolRequest, in sandboxIDArgs) (*mcp.CallToolResult, suspendSandboxResult, error) {
			err := s.Suspend(core.WithWorkspace(ctx, in.OwnerID), in.ID)
			return nil, suspendSandboxResult{Suspended: err == nil}, err
		})
	addTool(s, server, &mcp.Tool{Name: "list_sandbox_executions", Title: "List sandbox executions", Description: "List a sandbox's recorded command runs and file transfers, newest first, with each one's command or path, caller, start and stop time, and exit code.",
		InputSchema: mcputil.InputSchema[listExecutionsArgs]()},
		func(ctx context.Context, _ *mcp.CallToolRequest, in listExecutionsArgs) (*mcp.CallToolResult, listExecutionsResult, error) {
			// Resolve (and authorize) the sandbox before judging the
			// limit, like the sibling lists. The As seam keeps the
			// sandbox.ListExecutions audit verb the service verb recorded.
			wctx := core.WithWorkspace(ctx, in.OwnerID)
			h, err := s.executionsTargetAs(wctx, in.ID, core.RelCanView, "sandbox.ListExecutions")
			if err != nil {
				return nil, listExecutionsResult{}, err
			}
			limit, err := listPageLimit(in.Limit)
			if err != nil {
				return nil, listExecutionsResult{}, err
			}
			out, err := s.listExecutionsFetched(wctx, h, in.Cursor, limit)
			return nil, listExecutionsResult{Executions: out}, err
		})
	addTool(s, server, &mcp.Tool{Name: "stop_sandbox_execution", Title: "Stop sandbox execution", Description: "Stop a running command in a sandbox without terminating the sandbox: its processes get SIGTERM, then SIGKILL after 5 seconds. Takes the sandbox id and the execution id (exe-…, from list_sandbox_executions). Idempotent when the command has already finished. A file transfer cannot be stopped.", Annotations: mcputil.DestructiveAnnotations(true)},
		func(ctx context.Context, _ *mcp.CallToolRequest, in stopExecutionArgs) (*mcp.CallToolResult, stopSandboxResult, error) {
			err := s.StopExecution(core.WithWorkspace(ctx, in.OwnerID), in.SandboxID, in.ExecutionID)
			return nil, stopSandboxResult{Stopped: err == nil}, err
		})
	s.registerPortMCP(server)
	s.registerGroupMCP(server)
	s.registerCredentialMCP(server)
	s.registerImageMCP(server)
	s.registerSnapshotMCP(server)
	addTool(s, server, &mcp.Tool{Name: "sandbox_exec", Title: "Run command in sandbox", Description: "Run a shell command in a sandbox and return its stdout, stderr, and exit code."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in execSandboxArgs) (*mcp.CallToolResult, ExecResult, error) {
			res, err := s.ExecBuffered(ctx, ExecRequest{OwnerID: in.OwnerID, SandboxID: in.ID, Command: in.Command})
			return nil, res, err
		})
}
