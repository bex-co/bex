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

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// mcpWorkspaceIDDescription is applied to every workspace-scoped tool schema,
// so it is the one place the MCP surface states what product the caller is
// driving. It said "Render workspace" on 180 of 188 tools (w4/113).
//
// The line bex draws, and the one a new tool description should land on: bex
// may REFER to Render when explaining compatibility — "Tracks Render's MCP
// tool", "as Render's dashboard does" tell an agent something true and useful —
// and must never CALL ITSELF Render. A workspace id belongs to bex.
//
// Nothing held the old wording in place: the pinned upstream contract
// (openapi/render-mcp-tools.json) records which tools Render registers, not
// their descriptions, and the string appeared nowhere in it.
const mcpWorkspaceIDDescription = "The ID of the bex workspace to use. Reuse the workspaceId the user confirmed from list_workspaces."

// MCP tools that operate on the caller or an organization rather than on a
// workspace do not expose workspaceId (join_workspace and
// join_workspace_as_admin declare their own required target workspaceId, which
// the caller is not yet a member of so mcpBindCallWorkspace must neither strip
// it nor run ValidateNamedWorkspace). Every other registered tool is a
// workspace resource operation and is scoped uniformly here instead of growing
// adapter-specific ownerId or transport-session state in each feature package.
// The notification tools are deliberately NOT here. They read like caller
// state, but the row they read and write is keyed (tenant_id, subject) and the
// mail fan-out joins on that pair, so "the caller's preferences" is not a
// single answer — it is one per workspace (w4/m128). Classifying them as
// caller-scoped made two of an account's three rows unreachable while all
// three still decided whether it got mail.
var mcpCallerScopedTools = map[string]struct{}{
	"preview_workspace_invite":         {},
	"accept_workspace_invite":          {},
	"list_viewer_workspace_invites":    {},
	"preview_organization_invite":      {},
	"accept_organization_invite":       {},
	"list_viewer_organization_invites": {},
	"list_organizations":               {},
	"get_organization":                 {},
	"create_organization_workspace":    {},
	"list_organization_members":        {},
	"list_organization_invites":        {},
	"invite_organization_member":       {},
	"invite_organization_members":      {},
	"revoke_organization_invite":       {},
	"change_organization_member_role":  {},
	"remove_organization_member":       {},
	"join_workspace":                   {},
	"join_workspace_as_admin":          {},
	"add_ssh_key":                      {},
	"delete_ssh_key":                   {},
	"list_ssh_keys":                    {},
	"list_workspaces":                  {},
	"select_workspace":                 {},
	"get_selected_workspace":           {},
}

// mcpBillingTools are the billing tools: an app a person connected over OAuth
// is not listed them, as Render's MCP server, the only one its OAuth reaches,
// has no billing tool. Every other caller is. Their verbs refuse such an app
// too, with the class gates' 403 that names the dashboard, so one it calls
// anyway is answered as REST and GraphQL answer it (classGateCensus).
var mcpBillingTools = map[string]struct{}{
	"get_billing_readiness":           {},
	"get_billing_info":                {},
	"update_billing_info":             {},
	"get_billing_email":               {},
	"update_billing_email":            {},
	"get_usage":                       {},
	"create_billing_checkout_session": {},
	"create_billing_portal_session":   {},
	"remove_payment_method":           {},
}

// mcpWorkspaceMiddleware lists the tools from mcpToolListing, without the
// billing tools for a connected app (mcpBillingTools), and binds each tool
// call's workspace (mcpBindCallWorkspace).
func mcpWorkspaceMiddleware(gate mcpWorkspaceGate, checkScope func(context.Context, string, json.RawMessage) error) mcp.Middleware {
	listing := &mcpToolListing{tools: map[*mcp.Tool]*mcp.Tool{}}
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		gate := gate
		gate.registry = &mcpToolRegistry{list: next}
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			switch method {
			case "tools/list":
				result, err := next(ctx, method, req)
				if err != nil {
					return nil, err
				}
				listed, ok := result.(*mcp.ListToolsResult)
				if !ok {
					return result, nil
				}
				out := listing.list(listed)
				if gate.base.ConnectedApp(ctx) {
					out.Tools = slices.DeleteFunc(out.Tools, func(tool *mcp.Tool) bool {
						if tool == nil {
							return false
						}
						_, billing := mcpBillingTools[tool.Name]
						return billing
					})
				}
				return out, nil
			case "tools/call":
				return mcpBindCallWorkspace(ctx, gate, method, req, next, checkScope)
			default:
				return next(ctx, method, req)
			}
		}
	}
}

// mcpBindCallWorkspace binds a tool call's explicit workspaceId onto the context
// after checking the caller may act in it, and strips the argument before the
// tool sees it. A resource the call names that the caller can see in another
// workspace is refused first, in Render's words (gate.requireNamedResource).
// A call that names none reads the workspace its MCP session selected
// (w37/m946) — failing closed in Render's words if the session store cannot be
// read — held to what Render's handlers check of it rather than to Resolve's
// check of a named one (requireCallResource, canAccessCallWorkspace, w37/m990).
// With no selection, a read-only tool infers the workspace from the resources
// the call names (gate.inferredWorkspace, render-mcp-server #292, w37/023)
// without saving it, unless the tool answers a missing one itself
// (mcpAnswersMissingService); otherwise the call runs only if the caller has a
// sole workspace (gate.requireSoleWorkspace), as Render's Resolve orders them.
// A caller-scoped tool (one that answers about the caller rather than a
// workspace) passes straight through, as does any request shape that isn't a
// tool call; list_workspaces then selects a sole listed workspace for the
// session, as Render's does.
//
// The order is capability before existence on every path: the scope check runs
// before the workspace is bound or validated, so a narrowed token reads
// insufficient_scope without probing workspace membership, and the answer never
// depends on which workspace was named. REST (withScopeClassREST ahead of
// withCLIWorkspace) and GraphQL (the pre-execution scope gate) already order it
// this way.
//
// A tool the server does not register is the exception: it answers Render's
// JSON-RPC -32602 (mcpToolNotFound) before any credential or workspace check,
// as Render's server does (w37/003). Held to the scope gate, it told a scoped
// key to "create a key with All" for a typo and audited a denial; held to the
// workspace gate, it read "cannot access workspace". REST's unmatched path is
// a 404 the same way (withScopeClassREST checks only a matched pattern).
func mcpBindCallWorkspace(ctx context.Context, gate mcpWorkspaceGate, method string, req mcp.Request, next mcp.MethodHandler, checkScope func(context.Context, string, json.RawMessage) error) (mcp.Result, error) {
	call, ok := req.(*mcp.CallToolRequest)
	if !ok || call.Params == nil {
		return next(ctx, method, req)
	}
	if !gate.registry.registered(ctx, call) {
		return nil, mcpToolNotFound(call.Params.Name)
	}
	if err := mcpRequireScope(ctx, checkScope, call.Params.Name, call.Params.Arguments); err != nil {
		return mcpCallError(ctx, err), nil
	}
	// The text guard runs after the capability gate, as GraphQL's and REST's do:
	// a key that may not call the tool is told so whatever its arguments hold
	// (w2/112).
	if _, bad := invalidMCPText(call.Params.Name, call.Params.Arguments); bad {
		return mcpCallError(ctx, core.NewInvalidTextError("argument")), nil
	}
	if _, callerScoped := mcpCallerScopedTools[call.Params.Name]; callerScoped {
		ctx = mcpMarkCloudAgentsToolset(ctx, call.Params.Name)
		result, err := next(ctx, method, req)
		if call.Params.Name == "list_workspaces" && err == nil {
			if err := gate.sessions.rememberSoleWorkspace(ctx, result); err != nil {
				return mcpCallError(ctx, core.MCPError(err)), nil
			}
		}
		return result, err
	}
	resolved, workspaceID, err := takeMCPWorkspaceID(call)
	if err != nil {
		return mcpCallError(ctx, err), nil
	}
	named := workspaceID != ""
	_, free := mcpWorkspaceFreeTools[call.Params.Name]
	if !named {
		selected, err := gate.sessions.selected(ctx)
		if err != nil {
			return mcpCallError(ctx, errSessionWorkspaceRead(err)), nil
		}
		if selected != "" {
			if free {
				// Render's Resolve returns immediately when the session has a
				// workspace selected (skipping inference) and workspace-free
				// handlers ignore the selection.
				return next(mcpMarkCloudAgentsToolset(ctx, call.Params.Name), method, resolved)
			}
			workspaceID = selected
		}
	}
	if workspaceID != "" {
		if err := gate.requireCallResource(ctx, call.Params.Name, resolved.Params.Arguments, workspaceID, named); err != nil {
			return mcpCallError(ctx, err), nil
		}
		if err := gate.canAccessCallWorkspace(ctx, workspaceID, named); err != nil {
			return mcpCallError(ctx, err), nil
		}
		if named || !mcpSelectionReadsByID(call.Params.Name, resolved.Params.Arguments) {
			ctx = core.WithWorkspace(ctx, workspaceID)
		}
		if named {
			ctx = mcputil.WithNamedWorkspace(ctx)
		}
		return next(mcpMarkCloudAgentsToolset(ctx, call.Params.Name), method, resolved)
	}
	_, answersMissing := mcpAnswersMissingService[call.Params.Name]
	if info, ok := gate.registry.lookup(ctx, call); ok && info.readOnly && !answersMissing {
		inferred, err := gate.inferredWorkspace(ctx, resolved.Params.Arguments, info.resourceIsString)
		if err != nil {
			return mcpCallError(ctx, err), nil
		}
		if inferred != "" {
			ctx = core.WithWorkspace(ctx, inferred)
			return next(mcpMarkCloudAgentsToolset(ctx, call.Params.Name), method, resolved)
		}
	}
	if err := gate.requireSoleWorkspace(ctx, call.Params.Name); err != nil {
		if _, readsFirst := mcpReadBeforeWorkspace[call.Params.Name]; !readsFirst {
			return mcpCallError(ctx, err), nil
		}
		// Render's handler checks some arguments before it reads the
		// workspace, so the call goes on with only those and with the
		// refusal on its context: the SDK checks their schema, the tool its
		// own rules for them, and the handler never runs (w37/m971).
		// By-id tools also look the resource up before reading the workspace,
		// so an id nothing the caller can view holds answers Render's lookup
		// error instead of errNoWorkspace (w37/021).
		refusal, lookupNotFound := gate.noWorkspaceRefusal(ctx, call.Params.Name, resolved.Params.Arguments)
		ctx = mcputil.WithRefusal(ctx, refusal)
		resolved = withMCPArguments(resolved, mcpArgumentsReadBeforeWorkspace(call.Params.Name, resolved.Params.Arguments, lookupNotFound))
	}
	return next(mcpMarkCloudAgentsToolset(ctx, call.Params.Name), method, resolved)
}

// mcpReadBeforeWorkspace is, for each tool whose Render handler checks
// arguments before it reads the workspace, those arguments in the order it
// reads them (render-mcp-server 11c519d, under pkg/). With no workspace
// selected and a caller with several, an invalid one answers its own refusal
// and anything else answers the no-workspace sentence. A renderReadsFirst
// stand-in for the first argument counts as that argument. Every other
// workspace-scoped tool reads the workspace first, list_logs on its first line
// and list_key_value and list_postgres_instances with no arguments, or never
// (mcpWorkspaceFreeTools).
var mcpReadBeforeWorkspace = map[string][]string{
	"list_services": {"includePreviews", "type", "mode"}, // service/tools.go:78-104, repo.go:50
	"list_projects": {"cursor"},                          // project/tools.go:74, :113
	// service/tools.go:276-313 (healthCheckPath after region since #318,
	// 01fc094 :320), then validatedCreateServiceRequest's name (:404-440)
	// and the workspace; repo, branch, autoDeploy, rootDir and envVars come
	// after it.
	"create_web_service": {"runtime", "buildCommand", "startCommand", "dockerfilePath", "dockerContext", "dockerCommand", "plan", "region", "healthCheckPath", "name"},
	"create_cron_job":    {"runtime", "buildCommand", "startCommand", "dockerfilePath", "dockerContext", "dockerCommand", "schedule", "plan", "region", "name"}, // :667-713
	"create_static_site": {"buildCommand", "publishPath", "name"},                                                                                               // :529-551
	// The by-id tools read their arguments, look the resource up, and only
	// then read the workspace (service/repo.go getCronJob, getOwnedService,
	// UpdateEnvVars; deploy/repo.go TriggerDeploy).
	"run_cron_job":                 {"serviceId", "cancelActiveRun"},              // service/tools.go:880-891
	"cancel_cron_job_run":          {"serviceId"},                                 // :925-930
	"suspend_service":              {"serviceId"},                                 // :1024-1036, repo.go:473 rejectDatastoreID
	"resume_service":               {"serviceId"},                                 // :1024-1036, repo.go:549
	"list_environment_variables":   {"serviceId"},                                 // :1074-1085, repo.go:102
	"update_environment_variables": {"serviceId", "envVars", "replace", "deploy"}, // :1154-1193
	"trigger_deploy":               {"serviceId", "clearCache"},                   // deploy/tools.go:167-177
	// The datastore creates read the workspace right after name.
	"create_key_value":      {"name"},  // keyvalue/tools.go:130-171
	"create_postgres":       {"name"},  // postgres/tools.go:138-185
	"list_log_label_values": {"label"}, // logs/tools.go:349-363: resource and every filter come after
	// metrics/tools.go:117-228 reads every argument, then repo.go:79 the workspace.
	"get_metrics":       {"resourceId", "metricTypes", "startTime", "endTime", "resolution", "cpuUsageAggregationMethod", "aggregateHttpRequestCountsBy", "httpLatencyQuantile", "httpHost", "httpPath"},
	"list_blueprints":   {"limit", "cursor"},                                                    // blueprint/tools.go:98-114, repo.go:33
	"create_blueprint":  {"repoUrl", "name", "branch", "path", "autoSync", "existingResources"}, // :437-529
	"get_blueprint":     {"blueprintId"},                                                        // :155, id.go
	"plan_blueprint":    {"blueprintId"},                                                        // :286
	"update_blueprint":  {"blueprintId", "name", "branch", "path", "autoSync"},                  // update.go:26-63
	"approve_blueprint": {"blueprintId", "manualEnvVars"},                                       // approve.go:21-80
}

// mcpReadsBeforeWorkspace reports whether tool's Render handler reads arg
// before the workspace: arg is in its mcpReadBeforeWorkspace row, or stands in
// for the first argument of its renderReadsFirst entry when that one is.
func mcpReadsBeforeWorkspace(tool, arg string) bool {
	row := mcpReadBeforeWorkspace[tool]
	if slices.Contains(row, arg) {
		return true
	}
	first := renderReadsFirst[tool]
	return len(first) > 0 && slices.Contains(row, first[0]) && slices.Contains(first[1:], arg)
}

// mcpArgumentsReadBeforeWorkspace is args with only the arguments tool's
// Render handler reads before the workspace: the call answers the no-workspace
// sentence whatever the others hold, and the SDK, which names one refused
// argument, cannot pick one of them over an invalid argument read first.
//
// For update_environment_variables when replace is not true and the service
// lookup is absent (lookupNotFound), Render calls ListEnvVars before reading
// deploy (pkg/service/tools.go updateEnvVars), so deploy is dropped as well.
func mcpArgumentsReadBeforeWorkspace(tool string, args json.RawMessage, lookupNotFound bool) json.RawMessage {
	var all map[string]json.RawMessage
	if json.Unmarshal(args, &all) != nil {
		return args
	}
	maps.DeleteFunc(all, func(arg string, _ json.RawMessage) bool { return !mcpReadsBeforeWorkspace(tool, arg) })
	if lookupNotFound && tool == "update_environment_variables" && !mcpBoolTrue(all["replace"]) {
		delete(all, "deploy")
	}
	kept, err := json.Marshal(all)
	if err != nil {
		return args
	}
	return kept
}

func mcpBoolTrue(raw json.RawMessage) bool {
	var b bool
	return len(raw) > 0 && json.Unmarshal(raw, &b) == nil && b
}

// mcpPreWorkspaceLookup describes a Render by-id tool whose handler looks up
// its resource before validate.WorkspaceMatches reads the workspace
// (render-mcp-server 7466ded). With no workspace selected and a caller with
// several, an id nothing the caller can view holds answers Render's lookup
// error ("received response code 404: …"; update_blueprint wraps it) instead
// of errNoWorkspace (w37/021). trim is whether the tool trims the id first.
type mcpPreWorkspaceLookup struct {
	arg  string
	trim bool
}

// mcpLookupBeforeWorkspace is Render's write tools that look their resource up
// first, and list_environment_variables. The read-only tools infer the
// workspace from the id first (gate.inferredWorkspace, w37/023), which answers
// for every id it looks up, so get_blueprint is not here and
// list_environment_variables reaches the table only with a value inference
// skips: a wfl- id or a bex service name.
var mcpLookupBeforeWorkspace = map[string]mcpPreWorkspaceLookup{
	"run_cron_job":                 {arg: "serviceId"},               // service/repo.go getCronJob
	"cancel_cron_job_run":          {arg: "serviceId"},               // service/repo.go getCronJob
	"suspend_service":              {arg: "serviceId", trim: true},   // service/tools.go suspensionHandler, repo.go getOwnedService
	"resume_service":               {arg: "serviceId", trim: true},   // service/tools.go suspensionHandler, repo.go getOwnedService
	"list_environment_variables":   {arg: "serviceId", trim: true},   // service/tools.go listEnvVars, repo.go ListEnvVarKeys
	"update_environment_variables": {arg: "serviceId", trim: true},   // service/tools.go ListEnvVars (!replace), repo.go UpdateEnvVars; bex trims in updateEnvVarsServiceID
	"trigger_deploy":               {arg: "serviceId"},               // deploy/repo.go TriggerDeploy
	"plan_blueprint":               {arg: "blueprintId", trim: true}, // blueprint/id.go, repo.go CheckBlueprintWorkspace
	"approve_blueprint":            {arg: "blueprintId", trim: true}, // blueprint/id.go, repo.go CheckBlueprintWorkspace
	"update_blueprint":             {arg: "blueprintId", trim: true}, // blueprint/id.go, repo.go RetrieveBlueprintAndCheckWorkspace
}

// noWorkspaceRefusal is the refusal mcputil.WithRefusal carries for a call
// that names no workspace from a caller with several: Render's lookup error
// when tool looks up its resource before reading the workspace and nothing the
// caller can view holds it (w37/021), and otherwise o.noWorkspaceFor(tool).
func (o mcpWorkspaceGate) noWorkspaceRefusal(ctx context.Context, tool string, arguments json.RawMessage) (refusal error, lookupNotFound bool) {
	lookup, ok := mcpLookupBeforeWorkspace[tool]
	if !ok {
		return o.noWorkspaceFor(tool), false
	}
	var args map[string]json.RawMessage
	if json.Unmarshal(arguments, &args) != nil {
		return o.noWorkspaceFor(tool), false
	}
	raw, exists := args[lookup.arg]
	if !exists {
		return o.noWorkspaceFor(tool), false
	}
	id, err := decodeMCPStringParam(raw, lookup.arg)
	if err != nil {
		return o.noWorkspaceFor(tool), false
	}
	if lookup.trim {
		id = strings.TrimSpace(id)
	}
	found, err := o.canViewLookupResource(ctx, lookup.arg, id)
	if err != nil || found {
		return o.noWorkspaceFor(tool), false
	}
	return mcpLookupNotFoundRefusal(tool, lookup.arg, id), true
}

// canViewLookupResource reports whether a live resource named by (arg, id)
// exists in a workspace the caller can view. A non-nil error means the lookup
// or authorization store could not answer (including store-off servers), so
// the gate keeps errNoWorkspace rather than fabricating a 404.
func (o mcpWorkspaceGate) canViewLookupResource(ctx context.Context, arg, id string) (bool, error) {
	if o.base == nil {
		return false, core.ErrAuthzUnavailable
	}
	switch arg {
	case "serviceId":
		if o.base.Client == nil {
			return false, core.ErrAuthzUnavailable
		}
		owner, err := o.service(ctx, id)
		if err != nil {
			return false, err
		}
		if owner != "" {
			return o.checkViewableOwner(ctx, owner)
		}
		// A typed id no live service holds, a blank or datastore id and a
		// padded value name nothing; any other value may be a service's name,
		// a bex extension.
		if !isServiceLookupID(id) || isServiceLookupValue(id) || strings.TrimSpace(id) != id {
			return false, nil
		}
		return o.base.HasViewableServiceByName(ctx, id)
	case "blueprintId":
		if o.blueprints == nil {
			return false, core.ErrAuthzUnavailable
		}
		owner, err := o.blueprint(ctx, id)
		if err != nil {
			return false, err
		}
		if owner == "" {
			return false, nil
		}
		return o.checkViewableOwner(ctx, owner)
	}
	return false, core.ErrAuthzUnavailable
}

func (o mcpWorkspaceGate) checkViewableOwner(ctx context.Context, owner string) (bool, error) {
	switch err := o.base.CheckViewableWorkspace(ctx, owner); {
	case err == nil:
		return true, nil
	case errors.Is(err, core.ErrAuthzUnavailable):
		return false, err
	default:
		return false, nil
	}
}

// mcpLookupNotFoundRefusal is Render's API lookup 404 as tool's handler
// answers it (render-mcp-server 7466ded, pkg/client/client.go
// ErrorFromResponse: "received response code 404: <REST message>").
// update_blueprint wraps the Blueprint lookup error in pkg/blueprint/tools.go:208.
// A bex service name list_environment_variables names is a value Render's
// resource-workspace inference looks up before the handler runs (#292,
// pkg/workspace/tools.go isServiceLookupID), so it answers inference's
// not-found sentence; a wfl- id, which inference skips, answers the handler's.
func mcpLookupNotFoundRefusal(tool, arg, id string) error {
	if tool == "list_environment_variables" && isServiceLookupID(id) {
		return errInferredResourceNotFound(id)
	}
	msg := core.ErrNotFound.Error()
	if arg == "blueprintId" {
		msg = core.NotFound("blueprint").Error()
	}
	err := fmt.Errorf("received response code 404: %s", msg)
	if tool == "update_blueprint" {
		return fmt.Errorf("The Blueprint could not be retrieved: %w. This call did not update it or start planning.", err)
	}
	return err
}

// noWorkspaceFor is the endpoint's no-workspace refusal (o.noWorkspace) as
// tool's Render handler answers it. Two wrap it: get_metrics' repo.go:79-82
// and tools.go:228-230, and update_blueprint's Blueprint lookup
// (blueprint/tools.go:207-209). Every other handler answers it bare.
func (o mcpWorkspaceGate) noWorkspaceFor(tool string) error {
	switch tool {
	case "get_metrics":
		return fmt.Errorf("failed to get metrics: failed to get workspace: %w", o.noWorkspace())
	case "update_blueprint":
		return fmt.Errorf("The Blueprint could not be retrieved: %w. This call did not update it or start planning.", o.noWorkspace())
	}
	return o.noWorkspace()
}

// mcpNoWorkspaceSteps is Render's config.ErrNoWorkspace up to its last
// sentence: the three steps that resolve it, each naming a tool or an argument
// both endpoints serve.
const mcpNoWorkspaceSteps = "no workspace selected. To resolve: " +
	"(1) call the `list_workspaces` tool to see the workspaces this account has access to, " +
	"(2) ask the user which workspace to use — do NOT pick one yourself, since acting on the " +
	"wrong workspace can cause destructive changes to unintended resources, " +
	"(3) once the user confirms, retry the original tool call with that `workspaceId`"

// errNoWorkspace is Render's config.ErrNoWorkspace word for word
// (render-mcp-server pkg/config/config.go:21 at 11c519d): what a call that
// names no workspace answers on /mcp when the caller cannot be placed in
// exactly one.
var errNoWorkspace = errors.New(mcpNoWorkspaceSteps +
	". The `select_workspace` tool remains available for clients that rely on MCP session state")

// errNoWorkspaceCloudAgents is what /mcp/cloud-agents answers in its place
// (w37/084): Render's steps without the sentence that points at
// select_workspace, a tool that endpoint does not serve. Devin's MCP server,
// the endpoint's reference (ADR047, ADR094 D1), has no such refusal to follow:
// its tools act in the first organization the caller joined unless an X-Org-Id
// header names another, and what it refuses without a credential names its
// other endpoint, not a step (mcp.deepwiki.com, the server mcp.devin.ai runs,
// read 2026-12-29).
var errNoWorkspaceCloudAgents = errors.New(mcpNoWorkspaceSteps)

// mcpWorkspaceFreeTools are Render's workspace-scoped tools whose handlers
// never read the call's workspace (render-mcp-server 11c519d: GetService,
// GetDeploy, ListDeploys, ListEvents, GetPostgres, GetKeyValue, and
// query_render_postgres's GetPostgres and GetPostgresConnectionInfo). Render
// serves them with no workspace selected whatever the credential reaches, and
// bex's by-id resolution already finds the resource in any of the caller's
// workspaces, so they skip the sole-workspace rule.
var mcpWorkspaceFreeTools = map[string]struct{}{
	"get_service":           {},
	"get_deploy":            {},
	"list_deploys":          {},
	"list_events":           {},
	"get_postgres":          {},
	"get_key_value":         {},
	"query_render_postgres": {},
}

// mcpAnswersMissingService are the workspace-free tools that answer a service
// they cannot find in the words of the REST list Render's handler forwards
// them to, after the refusals of their other arguments. Render's server answers
// so with no workspace selected too (read live 2026-12-28, w6/477), so with
// none to run in they skip resource-workspace inference, whose own not-found
// sentence would come first: an id finds its service in any of the caller's
// workspaces without it.
var mcpAnswersMissingService = map[string]struct{}{
	"list_deploys": {},
	"list_events":  {},
}

// requireSoleWorkspace is Render's sole-workspace rule (render-mcp-server
// #285, pkg/workspace/tools.go withSoleWorkspace) for a call that names no
// workspace and whose session selected none: it runs only when the caller
// belongs to exactly one, in that one, which is what the caller's default
// resolves to. Several, or a membership lookup that fails, answers the
// endpoint's no-workspace refusal (o.noWorkspace) before the tool runs, never
// the oldest of them. Nothing is stored: the next call decides again.
//
// The membership set is ListOwnerIDs', the one REST's lists span. A caller
// with no membership of its own (the platform bootstrap client) and the
// store-off mode keep the single default workspace, as those lists do.
func (o mcpWorkspaceGate) requireSoleWorkspace(ctx context.Context, tool string) error {
	if _, free := mcpWorkspaceFreeTools[tool]; free || o.base == nil {
		return nil
	}
	members, err := o.base.ListOwnerIDs(ctx, nil)
	if err != nil || len(members) > 1 {
		return o.noWorkspace()
	}
	return nil
}

// noWorkspace is the endpoint's answer to a call no workspace can be found
// for: Render's sentence on /mcp, and on /mcp/cloud-agents the same without
// the select_workspace pointer.
func (o mcpWorkspaceGate) noWorkspace() error {
	if o.cloudAgents {
		return errNoWorkspaceCloudAgents
	}
	return errNoWorkspace
}

// mcpResourceArguments are the arguments Render's validateResourceWorkspace
// reads (render-mcp-server pkg/workspace/tools.go at 11c519d), in its order:
// only the first one a call carries is checked. The logs tools' resource
// array is not among them, as on Render, whose logs API authorizes each
// resource itself.
var mcpResourceArguments = []string{"serviceId", "postgresId", "keyValueId", "blueprintId", "resourceId"}

// mcpWorkspaceGate is what mcpBindCallWorkspace checks a call against: the
// Base that resolves workspaces and the services and datastores a call names,
// and the Blueprint store's owner lookup. base is nil when no feature carries
// one (store-off tests), and blueprints when no Blueprint store is wired.
// cloudAgents is set on /mcp/cloud-agents, which words its no-workspace
// refusal without the tool it does not serve (noWorkspace, w37/084).
type mcpWorkspaceGate struct {
	base        *core.Base
	blueprints  func(ctx context.Context, id string) (string, error)
	sessions    mcpSessions
	registry    *mcpToolRegistry
	cloudAgents bool
}

// mcpToolNotFound is Render's answer to a tool call naming no tool its server
// registers: mcp-go v1.4.0's handleToolCall (server/server.go, pinned by
// render-mcp-server) refuses it JSON-RPC -32602 with
// fmt.Errorf("tool '%s' not found: %w", name, ErrToolNotFound), before any
// tool middleware runs. The go-sdk's own `unknown tool "<name>"` is not that
// sentence, so an agent matching Render's text missed it (w37/013).
// /mcp/cloud-agents answers Devin's instead (mcpUnknownCloudAgentsTool).
func mcpToolNotFound(name string) error {
	return &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: fmt.Sprintf("tool '%s' not found: tool not found", name)}
}

// mcpUnknownCloudAgentsTool is how /mcp/cloud-agents answers a call to a tool
// outside its toolset, as Devin's MCP server answers a tool it does not serve
// (ADR047: Devin is a coding-agent surface's reference; ADR094 D1). That server
// is FastMCP, whose call_tool turns the unknown tool into a tool result with
// isError and the text "Unknown tool: " and the name as Python's repr writes
// it, not into a JSON-RPC error (mcp.deepwiki.com, the same server as
// mcp.devin.ai, read 2026-12-29; w37/082).
func mcpUnknownCloudAgentsTool(name string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "Unknown tool: " + pythonRepr(name)}}}
}

// pythonRepr is Python's repr of s: in single quotes, or in double quotes when
// s holds a single quote and no double one; the quote and the backslash
// escaped, tab, newline and carriage return as \t, \n and \r, and every other
// character Python's isprintable refuses (Go's unicode.IsPrint refuses the
// same categories) as \xhh, \uhhhh or \Uhhhhhhhh.
func pythonRepr(s string) string {
	quote := '\''
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var b strings.Builder
	b.WriteRune(quote)
	for _, r := range s {
		switch {
		case r == quote, r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case unicode.IsPrint(r):
			b.WriteRune(r)
		case r < 0x100:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r < 0x10000:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
	}
	b.WriteRune(quote)
	return b.String()
}

// mcpToolInfo records the per-tool metadata mcpBindCallWorkspace and
// bexArgumentRefusal read from the server's own tools/list once per server: the
// tool as registered, whether it is read-only (Annotations.ReadOnlyHint, which
// governs resource-workspace inference) and whether its `resource` property is
// a string rather than an array (only bex's get_datastore_metrics legacy alias).
type mcpToolInfo struct {
	tool             *mcp.Tool
	readOnly         bool
	resourceIsString bool
}

// mcpToolRegistry is the set of tools the server registers, which the SDK keeps
// to itself. It is read once, through the server's own tools/list (list is the
// handler inside the workspace gate), the first time a call needs it: no tool
// is registered or removed after buildMCPServerFor returns. The scope table
// (registeredMCPTool) is not this list: a registered tool missing from it would
// skip the gate it exists to fail closed.
type mcpToolRegistry struct {
	list  mcp.MethodHandler
	once  sync.Once
	tools map[string]mcpToolInfo
}

func (r *mcpToolRegistry) load(ctx context.Context, call *mcp.CallToolRequest) map[string]mcpToolInfo {
	if r == nil || call.Session == nil {
		return nil
	}
	r.once.Do(func() { r.tools = r.read(ctx, call.Session) })
	return r.tools
}

// registered reports whether call names a tool the server registers. With no
// listing to read (a gate built without the middleware, a request without a
// session, a listing that failed) every name counts as registered, so the call
// meets the scope and workspace gates as before: unsure is closed.
func (r *mcpToolRegistry) registered(ctx context.Context, call *mcp.CallToolRequest) bool {
	tools := r.load(ctx, call)
	if tools == nil {
		return true
	}
	_, ok := tools[call.Params.Name]
	return ok
}

// lookup returns the registered tool's metadata, or false when the registry
// could not be read (fail closed: no resource-workspace inference).
func (r *mcpToolRegistry) lookup(ctx context.Context, call *mcp.CallToolRequest) (mcpToolInfo, bool) {
	tools := r.load(ctx, call)
	if tools == nil {
		return mcpToolInfo{}, false
	}
	info, ok := tools[call.Params.Name]
	return info, ok
}

func (r *mcpToolRegistry) read(ctx context.Context, session *mcp.ServerSession) map[string]mcpToolInfo {
	tools := map[string]mcpToolInfo{}
	params := &mcp.ListToolsParams{}
	for {
		result, err := r.list(ctx, "tools/list", &mcp.ListToolsRequest{Session: session, Params: params})
		listed, ok := result.(*mcp.ListToolsResult)
		if err != nil || !ok || listed == nil {
			return nil
		}
		for _, tool := range listed.Tools {
			if tool != nil {
				tools[tool.Name] = mcpToolInfo{
					tool:             tool,
					readOnly:         tool.Annotations != nil && tool.Annotations.ReadOnlyHint,
					resourceIsString: toolResourceIsString(tool),
				}
			}
		}
		if listed.NextCursor == "" {
			return tools
		}
		params = &mcp.ListToolsParams{Cursor: listed.NextCursor}
	}
}

func toolResourceIsString(tool *mcp.Tool) bool {
	if tool == nil || tool.InputSchema == nil {
		return false
	}
	// Encoding each schema only to find no such property was most of what
	// reading the registry cost.
	if schema, ok := tool.InputSchema.(*jsonschema.Schema); ok && schema.Properties["resource"] == nil {
		return false
	}
	raw, err := json.Marshal(tool.InputSchema)
	if err != nil {
		return false
	}
	var schema struct {
		Properties map[string]struct {
			Type any `json:"type"`
		} `json:"properties"`
	}
	if json.Unmarshal(raw, &schema) != nil {
		return false
	}
	prop, ok := schema.Properties["resource"]
	if !ok {
		return false
	}
	if prop.Type == "string" {
		return true
	}
	if types, ok := prop.Type.([]any); ok {
		return slices.Contains(types, any("string")) && !slices.Contains(types, any("array"))
	}
	return false
}

// requireCallResource holds the resource a call names to the workspace it
// runs in. For a workspace the call names, that is Render's Resolve
// (requireNamedResource, get_metrics' resourceId held to
// requireMetricsResource). With the session's selection Resolve checks no
// resource, and each Render handler reads the workspace itself: the
// blueprint by-id tools, trigger_deploy, the cron run tools, suspend and
// resume and the two environment-variable tools compare the resource's owner
// with validate.WorkspaceMatches, so they keep the sentence, and so do bex's
// own tools, as Render's writes do. get_metrics only requires a workspace and
// reads the resource with the caller's credential (render-mcp-server cec23e4
// pkg/metrics/repo.go:78-82), so a resource in another of the caller's
// workspaces is served (w37/m990).
func (o mcpWorkspaceGate) requireCallResource(ctx context.Context, tool string, arguments json.RawMessage, workspaceID string, named bool) error {
	if !named && tool == "get_metrics" {
		return nil
	}
	return o.requireNamedResource(ctx, arguments, workspaceID, tool == "get_metrics")
}

// mcpSelectionReadsByID reports whether a call that runs in the session's
// selection reads its resource by id wherever the caller can view it, as
// Render's get_metrics reads a srv-, crn-, dpg- or red- resourceId with the
// caller's credential once a workspace is selected (w37/m990). The call then
// runs with no workspace bound, so the id resolves in any of the caller's
// workspaces, as a workspace-free tool's does; a name, a legacy resource
// array and a project or environment scope are bex's own and stay in the
// selection.
func mcpSelectionReadsByID(tool string, arguments json.RawMessage) bool {
	if tool != "get_metrics" {
		return false
	}
	var args struct {
		ResourceID string `json:"resourceId"`
	}
	if json.Unmarshal(arguments, &args) != nil {
		return false
	}
	_, ok := mcputil.MetricsResourcePrefixKind(strings.TrimSpace(args.ResourceID))
	return ok
}

// canAccessCallWorkspace keeps a call from running in a workspace the caller
// cannot act in. One the call names answers Render's "cannot access
// workspace" (canAccessWorkspace). Render runs a call in the session's
// selection without checking it and its API answers, so a selection the
// caller can no longer act in (a workspace left since) answers the tool's
// own error for it, the membership refusal it would meet, and the tool still
// does not run (w37/m990).
func (o mcpWorkspaceGate) canAccessCallWorkspace(ctx context.Context, workspaceID string, named bool) error {
	if named {
		return o.canAccessWorkspace(ctx, workspaceID)
	}
	return core.MCPError(o.base.ValidateNamedWorkspace(core.WithWorkspace(ctx, workspaceID)))
}

// canAccessWorkspace is Render's check of a workspace a call names or selects:
// the caller must be able to act in it, or the call answers "cannot access
// workspace <id>: …" (render-mcp-server pkg/workspace/tools.go Resolve,
// pkg/owner/tools.go selectWorkspace). An empty id names none, and none is
// found. Only an argument shaped as a workspace id is repeated: anything else,
// a secret pasted into the wrong field say, reads "cannot access workspace: …"
// (ADR006, w34-routine/226).
func (o mcpWorkspaceGate) canAccessWorkspace(ctx context.Context, workspaceID string) error {
	err := core.ErrNotFound
	if workspaceID != "" {
		err = o.base.ValidateNamedWorkspace(core.WithWorkspace(ctx, workspaceID))
	}
	if err == nil {
		return nil
	}
	if kind, ok := ids.KindOf(workspaceID); workspaceID == "" || (ok && kind == ids.Workspace) {
		return fmt.Errorf("cannot access workspace %s: %w", workspaceID, err)
	}
	return fmt.Errorf("cannot access workspace: %w", err)
}

// requireNamedResource is Render's resource check for a call that names a
// workspace (Resolve's validateResourceWorkspace, which runs before the
// workspace's own lookup): a resource the call names that the caller can view
// in another workspace answers validate.WorkspaceMatches' sentence, and the
// tool does not run. A resource the caller cannot view, one that does not
// exist and a value that is no id pass, and the tool answers as it does today
// (not found in the named workspace, or forbidden for a non-member of it), as
// Render's 404 skips the check. So does a lookup that fails: the tool's own
// read meets the same failure. get_metrics' resourceId is held to Render's
// stricter check when metricsResource is set (requireMetricsResource).
func (o mcpWorkspaceGate) requireNamedResource(ctx context.Context, arguments json.RawMessage, named string, metricsResource bool) error {
	if o.base == nil {
		return nil
	}
	var args map[string]json.RawMessage
	if json.Unmarshal(arguments, &args) != nil {
		return nil
	}
	for _, arg := range mcpResourceArguments {
		raw, ok := args[arg]
		if !ok {
			continue
		}
		var id string
		if json.Unmarshal(raw, &id) != nil {
			return nil // a value of another type is the tool's argument validation's to refuse
		}
		if arg == "resourceId" && metricsResource {
			return o.requireMetricsResource(ctx, id, named)
		}
		owner, err := o.workspaceOf(ctx, arg, id)
		if err != nil || owner == "" || owner == named || !o.base.ViewableWorkspace(ctx, owner) {
			return nil
		}
		return errResourceInAnotherWorkspace(owner, named)
	}
	return nil
}

// requireMetricsResource is Render's validateMetricsResourceWorkspace, which
// Resolve runs on get_metrics' resourceId when the call names its workspace.
// Where a 404 lets the other arguments through, a resourceId nothing the
// caller can view holds answers "resource <id> was not found" and the tool
// does not run: a srv-, crn-, dpg- or red- id no live resource has, one held
// where the caller cannot view (a non-member of the named workspace included),
// and a bex id of any other kind, which Render's discovery looks up as a
// service, a Postgres and a Key Value and finds as none. A read replica's id
// is held where its Postgres is, while that Postgres declares the replica
// (w5/m1055). Any other non-blank value is a name the named workspace
// resolves, a bex extension: a non-member of the named workspace gets the same
// sentence here, and a member's call runs get_metrics with WithNamedWorkspace
// so an unresolved name answers Render's sentence there (w37/025) while a
// resolving name keeps its answer. A blank value and a lookup that cannot be
// decided pass through to the tool.
func (o mcpWorkspaceGate) requireMetricsResource(ctx context.Context, resourceID, named string) error {
	id := strings.TrimSpace(resourceID)
	if id == "" {
		return nil
	}
	owner, err := o.workspaceOf(ctx, "resourceId", id)
	_, isID := ids.KindOf(id)
	_, isMetricsPrefix := mcputil.MetricsResourcePrefixKind(id)
	switch {
	case err != nil:
		return nil
	case owner == "" && (isID || isMetricsPrefix):
		return mcputil.ResourceNotFound(resourceID)
	case owner == "", owner == named:
		// A non-typed name resolves only inside the named workspace, and a
		// typed resource already there is viewable only to a member of it.
		// Membership is all a workspace's view needs (every role holds
		// can_view), and asking only that leaves a login requirement the
		// caller has not met to the workspace check's own refusal.
		if errors.Is(o.canAccessWorkspace(ctx, named), core.ErrForbidden) {
			return mcputil.ResourceNotFound(resourceID)
		}
		return nil
	}
	switch err := o.base.CheckViewableWorkspace(ctx, owner); {
	case errors.Is(err, core.ErrAuthzUnavailable):
		return nil
	case err != nil:
		return mcputil.ResourceNotFound(resourceID)
	}
	return errResourceInAnotherWorkspace(owner, named)
}

// isServiceLookupID is Render's check (render-mcp-server pkg/workspace/tools.go
// at 5a70a99): blank, Postgres, Key Value, and Workflow IDs — plus bex's Build
// Source IDs (bds-, w9/m801) — are left for the tool, which explains the
// mistake better than a bare 404 or handles Build Sources itself.
func isServiceLookupID(id string) bool {
	id = strings.TrimSpace(id)
	return id != "" &&
		!strings.HasPrefix(id, "dpg-") &&
		!strings.HasPrefix(id, "red-") &&
		!strings.HasPrefix(id, "wfl-") &&
		!strings.HasPrefix(id, "bds-")
}

// isServiceLookupValue reports whether a trimmed serviceId is a typed ID that
// resource-workspace inference looks up rather than a plain bex service name
// (a bex extension that is not globally unique across workspaces).
func isServiceLookupValue(id string) bool {
	if strings.HasPrefix(id, "srv-") || strings.HasPrefix(id, "crn-") {
		return true
	}
	_, isID := ids.KindOf(id)
	return isID
}

// maxInferredResources is Render's cap on resources inspected by
// inferredWorkspace (render-mcp-server pkg/workspace/tools.go, #292).
const maxInferredResources = 10

type mcpOwnerLookup func(context.Context, string) (string, error)

// inferredWorkspace is Render's resource-workspace inference
// (render-mcp-server #292 / 5a70a99, pkg/workspace/tools.go inferredWorkspace):
// for a read-only tool call with no workspaceId and no selected session
// workspace, return the single viewable workspace that owns every resource the
// call names, "" if there is nothing it can infer from, or Render's error
// sentence naming the resource and the fix.
//
// In store-off mode (base == nil || base.Workspace == nil) there are no
// workspaces to infer from, so it returns "", nil. Every found owner is checked
// against core.Base.CheckViewableWorkspace: an unviewable workspace reads as
// not found (never revealing cross-tenant existence), and ErrAuthzUnavailable
// fails closed with Render's lookup-error sentence. Render Workflows (wfl- and
// workflowId) are a recorded non-goal (.pm/DO_NOT_DO.md) and fall through as
// unknown prefixes.
func (o mcpWorkspaceGate) inferredWorkspace(ctx context.Context, arguments json.RawMessage, resourceIsString bool) (string, error) {
	if o.base == nil || o.base.Workspace == nil || len(arguments) == 0 {
		return "", nil
	}
	var args map[string]json.RawMessage
	if json.Unmarshal(arguments, &args) != nil {
		return "", nil
	}
	type namedResource struct {
		id     string
		kind   string
		lookup mcpOwnerLookup
	}
	var named []namedResource
	for _, param := range []struct {
		name   string
		kind   string
		lookup mcpOwnerLookup
	}{
		{"serviceId", "service", o.service},
		{"postgresId", "postgres", o.base.DatabaseWorkspace},
		{"keyValueId", "key value store", o.base.KeyValueWorkspace},
		{"blueprintId", "blueprint", o.blueprint},
	} {
		raw, ok := args[param.name]
		if !ok {
			continue
		}
		id, err := decodeMCPStringParam(raw, param.name)
		if err != nil {
			return "", err
		}
		trimmed := strings.TrimSpace(id)
		if param.name == "serviceId" {
			if !isServiceLookupID(trimmed) || !isServiceLookupValue(trimmed) {
				return "", nil
			}
		} else if trimmed == "" {
			return "", nil
		}
		named = append(named, namedResource{id: trimmed, kind: param.kind, lookup: param.lookup})
	}

	var resourceIDs []string
	if raw, ok := args["resource"]; ok {
		if resourceIsString {
			id, err := decodeMCPStringParam(raw, "resource")
			if err != nil {
				return "", err
			}
			resourceIDs = append(resourceIDs, id)
		} else {
			list, err := decodeMCPStringArrayParam(raw, "resource")
			if err != nil {
				return "", err
			}
			resourceIDs = append(resourceIDs, list...)
		}
	}
	if raw, ok := args["resourceId"]; ok {
		id, err := decodeMCPStringParam(raw, "resourceId")
		if err != nil {
			return "", err
		}
		resourceIDs = append(resourceIDs, id)
	}
	// Resource array entries and resourceId are kept untrimmed, matching Render
	// (#292): logs and metrics send them untrimmed, so a leading space is an
	// unknown prefix (no lookup) and a trailing space fails as not found.
	for _, id := range resourceIDs {
		kind, lookup := o.prefixOwnerLookup(id)
		if lookup == nil {
			return "", nil
		}
		named = append(named, namedResource{id: id, kind: kind, lookup: lookup})
	}
	if len(named) == 0 {
		return "", nil
	}
	if len(named) > maxInferredResources {
		return "", errTooManyInferredResources(len(named))
	}

	var workspaceID, firstID string
	for _, res := range named {
		ownerID, err := res.lookup(ctx, res.id)
		if err != nil {
			return "", errInferredLookupFailed(res.id, res.kind, err)
		}
		if ownerID != "" {
			if err := o.base.CheckViewableWorkspace(ctx, ownerID); err != nil {
				if errors.Is(err, core.ErrAuthzUnavailable) {
					return "", errInferredLookupFailed(res.id, res.kind, err)
				}
				ownerID = ""
			}
		}
		if ownerID == "" {
			return "", errInferredResourceNotFound(res.id)
		}
		if workspaceID != "" && ownerID != workspaceID {
			return "", errInferredResourcesInDifferentWorkspaces(firstID, workspaceID, res.id, ownerID)
		}
		workspaceID, firstID = ownerID, res.id
	}
	return workspaceID, nil
}

func decodeMCPStringParam(raw json.RawMessage, param string) (string, error) {
	var v string
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &v) != nil {
		return "", core.BadRequestSentence(fmt.Sprintf("parameter %s is not of expected type: string", param))
	}
	return v, nil
}

func decodeMCPStringArrayParam(raw json.RawMessage, param string) ([]string, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, core.BadRequestSentence(fmt.Sprintf("parameter %s is not a valid array", param))
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil, core.BadRequestSentence(fmt.Sprintf("parameter %s is not a valid array", param))
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		var s string
		if bytes.Equal(bytes.TrimSpace(item), []byte("null")) || json.Unmarshal(item, &s) != nil {
			return nil, core.BadRequestSentence(fmt.Sprintf("parameter %s is not of expected type", param))
		}
		out = append(out, s)
	}
	return out, nil
}

func (o mcpWorkspaceGate) prefixOwnerLookup(resourceID string) (string, mcpOwnerLookup) {
	kind, ok := mcputil.MetricsResourcePrefixKind(resourceID)
	if !ok {
		return "", nil
	}
	switch {
	case ids.IsServiceKind(kind):
		return "service", o.service
	case kind == ids.Postgres:
		return "postgres", o.base.DatabaseWorkspace
	case kind == ids.KeyValue:
		return "key value store", o.base.KeyValueWorkspace
	}
	return "", nil
}

// workspaceOf reads which workspace holds the resource arg names, as Render's
// validate*Workspace lookups do: a serviceId or blueprintId is trimmed, a dpg-
// or red- id passed as serviceId is no service, and a resourceId is read by
// its prefix. Render's discovery for other resourceId shapes (ids newer than
// its server) has no bex counterpart: bex knows every id it mints, and any
// other value is a name the named workspace resolves.
func (o mcpWorkspaceGate) workspaceOf(ctx context.Context, arg, id string) (string, error) {
	switch arg {
	case "serviceId":
		return o.service(ctx, strings.TrimSpace(id))
	case "postgresId":
		return o.base.DatabaseWorkspace(ctx, id)
	case "keyValueId":
		return o.base.KeyValueWorkspace(ctx, id)
	case "blueprintId":
		return o.blueprint(ctx, strings.TrimSpace(id))
	case "resourceId":
		if _, lookup := o.prefixOwnerLookup(id); lookup != nil {
			return lookup(ctx, id)
		}
	}
	return "", nil
}

func (o mcpWorkspaceGate) service(ctx context.Context, id string) (string, error) {
	if !isServiceLookupID(id) {
		return "", nil
	}
	return o.base.ServiceWorkspace(ctx, id)
}

// blueprint reads a Blueprint's workspace by its exs- id or the legacy blp-
// key; any other value is refused by the tool before it reads anything.
func (o mcpWorkspaceGate) blueprint(ctx context.Context, id string) (string, error) {
	if o.blueprints == nil || !strings.HasPrefix(id, "exs-") && !strings.HasPrefix(id, "blp-") {
		return "", nil
	}
	owner, err := o.blueprints(ctx, ids.BlueprintStorageID(id))
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	return owner, err
}

// errSessionWorkspaceRead is Render's workspaceSelected error word for word
// (render-mcp-server #292, pkg/workspace/tools.go:157-158), wrapping
// core.MCPError so raw database internals stay server-side.
func errSessionWorkspaceRead(err error) error {
	return fmt.Errorf("could not read the session's selected workspace: %w. "+
		"Retry the call, or pass the `workspaceId` the user confirmed", core.MCPError(err))
}

// errTooManyInferredResources is Render's inferredWorkspace cap refusal word
// for word (render-mcp-server #292, pkg/workspace/tools.go:242-244).
func errTooManyInferredResources(count int) error {
	return fmt.Errorf("this call names %d resources, but the workspace can only be inferred from at most %d. "+
		"Split the call into smaller batches, or pass the `workspaceId` the user confirmed",
		count, maxInferredResources)
}

// errInferredLookupFailed is Render's inferredWorkspace lookup failure word for
// word (render-mcp-server #292, pkg/workspace/tools.go:251-252), wrapping
// core.MCPError so raw store internals stay server-side.
func errInferredLookupFailed(id, kind string, err error) error {
	return fmt.Errorf("could not look up %s to infer its workspace: %s %s: %w. "+
		"Check that the ID is correct and that the user's account can access it",
		id, kind, id, core.MCPError(err))
}

// errInferredResourceNotFound is Render's inferredWorkspace not-found error
// word for word (render-mcp-server #292, pkg/workspace/tools.go:255-257).
func errInferredResourceNotFound(id string) error {
	return fmt.Errorf("resource %s was not found, so its workspace cannot be inferred. "+
		"The ID is probably wrong: look it up again with the matching list tool (for example "+
		"`list_services`) instead of reusing or guessing an ID", id)
}

// errInferredResourcesInDifferentWorkspaces is Render's inferredWorkspace
// mismatch error word for word (render-mcp-server #292, pkg/workspace/tools.go:260-262).
func errInferredResourcesInDifferentWorkspaces(firstID, firstWorkspace, secondID, secondWorkspace string) error {
	return fmt.Errorf("the resources in this call belong to different workspaces: %s is in %s, "+
		"but %s is in %s. One tool call can only act on one workspace. Check that every ID is the "+
		"resource you meant, then make a separate call per workspace",
		firstID, firstWorkspace, secondID, secondWorkspace)
}

// errResourceInAnotherWorkspace is Render's validate.WorkspaceMatches word for
// word (render-mcp-server pkg/validate/workspace.go, unchanged since #91,
// 48a3578): the resource's workspace first, then the one the call named.
func errResourceInAnotherWorkspace(owner, named string) error {
	return fmt.Errorf("resource belongs to workspace %s, but this tool call targets workspace %s. "+
		"Ask the user to confirm the intended workspace before retrying with the matching `workspaceId`",
		owner, named)
}

func mcpRequireScope(ctx context.Context, checkScope func(context.Context, string, json.RawMessage) error, tool string, args json.RawMessage) error {
	if checkScope == nil {
		return nil
	}
	if err := checkScope(ctx, tool, args); err != nil {
		return core.MCPError(err)
	}
	return nil
}

// mcpMarkCloudAgentsToolset carries a bex.cloud_agents admission from the
// dispatch class check to the relation gate. The class gate lets that scope
// through for a read/write tool in the cloud-agents toolset (ADR094 D9), but
// the service verb then authorizes its own relation, which maps to bex.read or
// bex.write — so without the same narrowing on the context every create,
// operate or view inside a session would refuse a token holding only the scope
// the caller consented to. Only a tool the toolset actually contains is marked;
// an unrelated tool, a sensitive/mint class, or a token without the scope is
// left untouched, and OpenFGA still decides the relation.
func mcpMarkCloudAgentsToolset(ctx context.Context, tool string) context.Context {
	id, ok := core.IdentityFrom(ctx)
	if !ok {
		return ctx
	}
	op := "MCP " + tool
	if !cloudAgentsScopeCovers(id, op) {
		return ctx
	}
	id.CloudAgentsToolset = true
	return core.WithIdentity(ctx, id)
}

// mcpToolListing builds each registered tool's listed form once per server
// and serves it from then on (w4/779). The listing is about 300 tools and
// 700 KB, and building it on every tools/list (a JSON round trip of each
// input schema, then the SDK marshalling every *jsonschema.Schema) cost about
// 40 ms of a fast core and 33 MB of garbage a call. bex-api runs under a 200m
// CPU limit, and on production the listing's first byte came about a second
// after a ping's.
//
// The key is the *mcp.Tool the SDK lists: it hands out the pointer it
// registered, so an entry stays right for as long as the registration does,
// and a tool registered later simply gets its own entry.
type mcpToolListing struct {
	mu    sync.Mutex
	tools map[*mcp.Tool]*mcp.Tool
}

func (l *mcpToolListing) list(in *mcp.ListToolsResult) *mcp.ListToolsResult {
	out := *in
	out.Tools = make([]*mcp.Tool, len(in.Tools))
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, tool := range in.Tools {
		if tool == nil {
			continue
		}
		listed, ok := l.tools[tool]
		if !ok {
			listed = listedTool(tool)
			l.tools[tool] = listed
		}
		out.Tools[i] = listed
	}
	return &out
}

// listedTool is the tool as tools/list shows it: a workspace-scoped tool's
// input schema takes workspaceId in place of ownerId, and both schemas are
// encoded once, as the SDK itself encodes a result, so every later listing
// copies those bytes instead of walking the schema again.
func listedTool(tool *mcp.Tool) *mcp.Tool {
	clone := *tool
	clone.InputSchema = encodedSchema(listedInputSchema(tool))
	if clone.OutputSchema != nil {
		clone.OutputSchema = encodedSchema(clone.OutputSchema)
	}
	return &clone
}

// listedInputSchema is the input schema tools/list shows for tool.
func listedInputSchema(tool *mcp.Tool) any {
	schema := withForwardedEnums(tool)
	if _, callerScoped := mcpCallerScopedTools[tool.Name]; callerScoped {
		return schema
	}
	return workspaceInputSchema(schema)
}

// mcpForwardedEnums names, per tool sharing Render's name, the arguments
// Render's server advertises an enum for and forwards to its REST API
// unchecked, each with the enum tools/list shows for it: the pin's when nil,
// or bex's own where bex takes more (TestMCPArgumentEnumsMatchUpstream holds
// it to a superset). bex's tool takes what reaches that API, so the schema the
// SDK checks a call against declares no enum for them. list_log_label_values'
// label reaches /logs/values, which takes thirteen labels (w6/368). The create
// tools' region (w6/415), runtime, autoDeploy, maxmemoryPolicy and
// persistenceMode (w6/423) reach the REST create, whose refusal of a value it
// does not take each tool relays in that create's place. list_events' eventTypes
// is a list, whose items carry the enum, which the pin does not record
// (w6/477). A func, since those types are read from the pinned OpenAPI.
var mcpForwardedEnums = sync.OnceValue(func() map[string]map[string][]string {
	return map[string]map[string][]string{
		"list_log_label_values": {"label": nil},
		"create_web_service":    {"region": nil, "autoDeploy": nil, "runtime": apps.MCPCreateRuntimes},
		"create_cron_job":       {"region": nil, "autoDeploy": nil, "runtime": apps.MCPCreateRuntimes},
		"create_static_site":    {"autoDeploy": nil},
		"create_postgres":       {"region": nil},
		"create_key_value":      {"region": nil, "maxmemoryPolicy": keyvalue.MCPMaxmemoryPolicies, "persistenceMode": keyvalue.MCPPersistenceModes},
		"list_events":           {"eventTypes": events.FilterTypes()},
	}
})

// withForwardedEnums is tool's input schema with its listed enum on each of
// its mcpForwardedEnums arguments.
func withForwardedEnums(tool *mcp.Tool) any {
	args := mcpForwardedEnums()[tool.Name]
	schema, ok := tool.InputSchema.(*jsonschema.Schema)
	if len(args) == 0 || !ok {
		return tool.InputSchema
	}
	pin, err := renderMCPPin()
	if err != nil {
		return tool.InputSchema
	}
	up, ok := pin.Tool(tool.Name)
	if !ok {
		return tool.InputSchema
	}
	listed := *schema
	listed.Properties = maps.Clone(schema.Properties)
	for arg, enum := range args {
		prop := listed.Properties[arg]
		if enum == nil {
			enum = up.ArgTypes[arg].Enum
		}
		if prop == nil || len(enum) == 0 {
			continue
		}
		withEnum := *prop
		if prop.Items != nil {
			items := *prop.Items
			withEnum.Items = &items
		}
		listed.Properties[arg] = &withEnum
		mcputil.PropEnum(arg, enum...)(&listed)
	}
	return &listed
}

// encodedSchema is schema as encodeAsMCPResult encodes it, so the listed bytes
// are the ones the SDK would have written. A schema that does not encode is
// left for the SDK to report.
func encodedSchema(schema any) any {
	encoded, err := encodeAsMCPResult(schema)
	if err != nil {
		return schema
	}
	return json.RawMessage(encoded)
}

// encodeAsMCPResult encodes v the way the SDK's JSON-RPC layer encodes a
// result: with no HTML escaping.
func encodeAsMCPResult(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func workspaceInputSchema(schema any) any {
	raw, err := json.Marshal(schema)
	if err != nil {
		return schema
	}
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil {
		return schema
	}
	properties, _ := object["properties"].(map[string]any)
	if properties == nil {
		properties = map[string]any{}
	}
	delete(properties, "ownerId")
	delete(properties, "ownerID")
	properties["workspaceId"] = map[string]any{
		"type":        "string",
		"description": mcpWorkspaceIDDescription,
	}
	object["properties"] = properties
	if required, ok := object["required"].([]any); ok {
		filtered := slices.DeleteFunc(required, func(name any) bool {
			return name == "workspaceId" || name == "ownerId" || name == "ownerID"
		})
		if len(filtered) == 0 {
			delete(object, "required")
		} else {
			object["required"] = filtered
		}
	}
	return object
}

var (
	errWorkspaceIDType  = core.BadRequestSentence("parameter workspaceId is not of expected type: string")
	errWorkspaceIDEmpty = core.BadRequestSentence("workspaceId cannot be empty")
)

func takeMCPWorkspaceID(req *mcp.CallToolRequest) (*mcp.CallToolRequest, string, error) {
	var args map[string]json.RawMessage
	if len(req.Params.Arguments) != 0 {
		if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
			return req, "", fmt.Errorf("invalid tool arguments: %w", err)
		}
	}
	if args == nil {
		args = map[string]json.RawMessage{}
	}
	if _, exists := args["ownerId"]; exists {
		return req, "", errors.New("ownerId is not supported by MCP tools; use workspaceId")
	}
	if _, exists := args["ownerID"]; exists {
		return req, "", errors.New("ownerID is not supported by MCP tools; use workspaceId")
	}

	workspaceID := ""
	if raw, exists := args["workspaceId"]; exists {
		// Render's sentences (render-mcp-server pkg/workspace/tools.go Resolve,
		// reading workspaceId through pkg/validate before the tool runs, w5/209).
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &workspaceID) != nil {
			return req, "", errWorkspaceIDType
		}
		if strings.TrimSpace(workspaceID) == "" {
			return req, "", errWorkspaceIDEmpty
		}
		delete(args, "workspaceId")
	}

	arguments, err := json.Marshal(args)
	if err != nil {
		return req, "", fmt.Errorf("encode tool arguments: %w", err)
	}
	return withMCPArguments(req, arguments), workspaceID, nil
}

// withMCPArguments is a copy of the tool call carrying args, leaving the
// caller's request as it came.
func withMCPArguments(req *mcp.CallToolRequest, args json.RawMessage) *mcp.CallToolRequest {
	params := *req.Params
	params.Arguments = args
	call := *req
	call.Params = &params
	return &call
}

// mcpCallError renders a gate's refusal as the tool-visible error result, and
// tells the telemetry middleware which CLASS of refusal it was: SetError keeps
// only the message, so a workspace/scope denial would otherwise be
// indistinguishable from a tool fault (w3/m84, httpmetrics.go).
func mcpCallError(ctx context.Context, err error) *mcp.CallToolResult {
	markToolOutcome(ctx, err)
	var result mcp.CallToolResult
	result.SetError(err)
	return &result
}

// MCP toolsets (ADR094 D1): named, narrow subsets of the one tool registry.
const (
	ToolsetCloudAgents   = "cloud-agents"
	cloudAgentsMountPath = "/mcp/" + ToolsetCloudAgents
)

// mcpToolsets maps a toolset name to its tool names. The cloud-agents toolset
// is the agent-session tools plus the two lookups a caller needs to address
// them (workspace and repository).
var mcpToolsets = map[string]map[string]struct{}{
	ToolsetCloudAgents: toolSet(append(append([]string{}, agentsessions.CloudAgentsTools...), "list_workspaces", "list_repos")),
}

func toolSet(names []string) map[string]struct{} {
	out := make(map[string]struct{}, len(names))
	for _, n := range names {
		out[n] = struct{}{}
	}
	return out
}

// mcpToolsetMiddleware hides every tool outside the toolset from tools/list and
// refuses to run one.
func mcpToolsetMiddleware(allowed map[string]struct{}) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			switch method {
			case "tools/list":
				result, err := next(ctx, method, req)
				if err != nil {
					return nil, err
				}
				listed, ok := result.(*mcp.ListToolsResult)
				if !ok {
					return result, nil
				}
				out := *listed
				out.Tools = make([]*mcp.Tool, 0, len(listed.Tools))
				for _, tool := range listed.Tools {
					if tool == nil {
						continue
					}
					if _, in := allowed[tool.Name]; in {
						out.Tools = append(out.Tools, tool)
					}
				}
				return &out, nil
			case "tools/call":
				if call, ok := req.(*mcp.CallToolRequest); ok && call.Params != nil {
					if _, in := allowed[call.Params.Name]; !in {
						return mcpUnknownCloudAgentsTool(call.Params.Name), nil
					}
				}
			}
			return next(ctx, method, req)
		}
	}
}

// mcpUnreadArguments answers a tools/call whose arguments are a JSON value but
// no object: a string, a number, a boolean or an array (w37/083). null is no
// arguments already, to both SDKs.
//
// mcp-go v1.4.0 hands Render's tools such a value as it was sent
// (CallToolParams.UnmarshalJSON, mcp/tools.go), and they read it with
// GetArguments, which gives no arguments (render-mcp-server 7466ded
// pkg/validate/params.go). So on /mcp the call is handed {}, marked
// (mcputil.WithUnreadArguments), and every gate and the tool meet it as they
// meet {}: a tool that needs an argument refuses it as missing, in Render's
// words. A write tool that needs none still refuses it (mcputil.AddTool).
//
// Devin's MCP server refuses such a call before it looks the tool up, as the
// Python SDK's request validation refuses it: -32602 "Invalid request
// parameters" with data "" (mcp.deepwiki.com, the server mcp.devin.ai runs,
// read 2026-12-29). /mcp/cloud-agents does, as a coding-agent surface follows
// Devin (ADR047), so its middleware sits outside the toolset's.
func mcpUnreadArguments(devin bool) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			call, ok := req.(*mcp.CallToolRequest)
			if !ok || call.Params == nil {
				return next(ctx, method, req)
			}
			switch args := bytes.TrimSpace(call.Params.Arguments); {
			case mcpJSONNull(args) || args[0] == '{':
				return next(ctx, method, req)
			case devin:
				return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "Invalid request parameters", Data: json.RawMessage(`""`)}
			}
			return next(mcputil.WithUnreadArguments(ctx), method, withMCPArguments(call, json.RawMessage(`{}`)))
		}
	}
}
