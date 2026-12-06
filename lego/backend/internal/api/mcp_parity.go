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
	"fmt"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcp_parity.go classifies bex's MCP tools against the pinned upstream surface
// (render_mcp.go). It is the MCP counterpart of internal/rendertest's allowlist,
// which does the same job for REST.
//
// The class is DERIVED from the pin, never hand-declared. A hand-maintained
// 213-row table would rot the moment a tool changed, which is exactly how the
// ten "checked live <date>" comments this replaces went stale in both
// directions. What IS hand-maintained is the small set of deliberate human
// decisions: which divergences from upstream bex accepts, and why. Everything
// else the guard test computes.

// mcpParityClass is where a bex tool sits relative to Render's official server.
type mcpParityClass string

const (
	// mcpParity1to1 — same name, same argument names as upstream. An agent
	// written against Render's MCP calls it unchanged. This is the contract;
	// renaming one of these breaks that agent.
	mcpParity1to1 mcpParityClass = "Parity1to1"

	// mcpParitySuperset — upstream's name and every upstream argument, plus
	// extra OPTIONAL bex arguments. Still call-compatible with an agent written
	// against Render, because the added arguments may be omitted.
	mcpParitySuperset mcpParityClass = "Superset"

	// mcpParityExtension — no upstream counterpart. bex owns the name and the
	// shape outright; no parity obligation attaches.
	mcpParityExtension mcpParityClass = "Extension"

	// mcpParityDivergent — shares an upstream tool's NAME but not its contract:
	// it drops an argument upstream accepts, or requires one upstream leaves
	// optional. A call an agent writes against Render's docs fails here.
	//
	// This fourth class is a deliberate addition to the three the milestone
	// specified. The pin found eight of these on its first run, and neither of
	// the other classes can express them honestly — "Superset" would claim
	// call-compatibility bex does not have, and "Extension" would claim bex owns
	// a name it shares. Every one needs an explicit, reasoned decision, which is
	// what mcpAcceptedDivergences records.
	mcpParityDivergent mcpParityClass = "Divergent"
)

// mcpDivergence describes exactly how a bex tool departs from upstream's
// contract for the same tool name.
type mcpDivergence struct {
	// MissingArgs are upstream arguments bex does not accept.
	MissingArgs []string
	// AddedRequired are arguments bex requires that upstream leaves optional.
	AddedRequired []string
	// ExtraArgs are bex-only additions; harmless on their own.
	ExtraArgs []string
}

func (d mcpDivergence) breaksCompatibility() bool {
	return len(d.MissingArgs) > 0 || len(d.AddedRequired) > 0
}

// mcpAcceptedDivergences records every tool that shares an upstream name while
// breaking its contract, with the reason bex accepts it. A divergence NOT in
// this map fails the guard — the point is that each one is a decision somebody
// made on purpose, not something that accumulated.
//
// Keep the reason specific enough to re-litigate later: "why is this fine" and
// "what would make it not fine".
var mcpAcceptedDivergences = map[string]string{
	// The four create tools (create_web_service, create_cron_job,
	// create_key_value, create_postgres) used to omit Render's `region`. w8/152
	// (user decision D1, 2026-10-29) gave every surface one region policy: a
	// Render region is accepted and normalized to BEX_REGION, so they now take
	// it and are no longer divergent.

	// create_static_site defaults omitted/blank publishPath to "public" since
	// w5/201, matching Render's MCP and REST (autoDeploy/buildCommand were
	// repaired in w2/m91), so it is now a Superset and no longer divergent.

	// list_services takes Render's includePreviews since w4/660; bex has no
	// preview services (.pm/DO_NOT_DO.md), so either value lists the same.

	// Render's Workflows (task and flow runs) are a deliberate non-goal
	// (.pm/DO_NOT_DO.md), so bex has no task or task run whose logs these
	// filters could select (w3/m367, render-mcp-server #189).
	"list_logs": "`task`/`taskRun` filter Render Workflows task-run logs, a recorded non-goal; bex has no task runs",
}

// mcpKnownUpstreamOnly records upstream tools bex deliberately does not ship.
// An upstream tool that is neither implemented nor listed here fails the guard,
// so a new Render tool cannot land unnoticed.
var mcpKnownUpstreamOnly = map[string]string{
	// w1/m55 (2026-07-27) adopted Render's request-scoped workspace contract and
	// removed the session-selection tools; every bex tool takes an optional
	// workspaceId instead. Upstream still ships both but treats selection as
	// transitional.
	"select_workspace":       "w1/m55 adopted the request-scoped workspaceId contract and removed session selection; upstream calls its own selection tools transitional",
	"get_selected_workspace": "w1/m55 — see select_workspace",

	// Render Workflows (render-mcp-server #189, re-pinned by w3/m367): an
	// orchestration product, not a hosting primitive, and a recorded non-goal.
	// Upstream narrowed create_workflow's runtime enum from five runtimes to
	// node and python (#283, re-pinned at e67b4a0 by w3/m746): nothing to
	// mirror in a tool bex declines.
	"cancel_flow_run":          mcpWorkflowsNonGoal,
	"create_workflow":          mcpWorkflowsNonGoal,
	"create_workflow_version":  mcpWorkflowsNonGoal,
	"get_flow":                 mcpWorkflowsNonGoal,
	"get_flow_run":             mcpWorkflowsNonGoal,
	"get_flow_run_results":     mcpWorkflowsNonGoal,
	"get_flow_run_step":        mcpWorkflowsNonGoal,
	"get_workflow":             mcpWorkflowsNonGoal,
	"get_workflow_run":         mcpWorkflowsNonGoal,
	"get_workflow_run_results": mcpWorkflowsNonGoal,
	"get_workflow_task":        mcpWorkflowsNonGoal,
	"get_workflow_version":     mcpWorkflowsNonGoal,
	"list_flow_run_steps":      mcpWorkflowsNonGoal,
	"list_flow_runs":           mcpWorkflowsNonGoal,
	"list_flows":               mcpWorkflowsNonGoal,
	"list_workflow_runs":       mcpWorkflowsNonGoal,
	"list_workflow_tasks":      mcpWorkflowsNonGoal,
	"list_workflow_versions":   mcpWorkflowsNonGoal,
	"list_workflows":           mcpWorkflowsNonGoal,
	"start_flow_run":           mcpWorkflowsNonGoal,
}

const mcpWorkflowsNonGoal = "Render Workflows are a recorded non-goal (.pm/DO_NOT_DO.md, ADR018 `—` row); bex serves no workflows, tasks or flows"

// mcpAcceptedTypeDivergences records each "tool.arg" whose bex JSON type
// deliberately differs from upstream's, with the reason (w5/m145). A type
// mismatch not listed here fails TestMCPArgumentTypesMatchUpstream.
var mcpAcceptedTypeDivergences = map[string]string{
	// Upstream render-oss/render-mcp-server@b9c331b pkg/validate/params.go:88-95
	// (EnvVars) checks `if envVarsRaw, ok := ...; ok && envVarsRaw != nil`, so
	// explicit `envVars: null` is accepted as an empty list on these three create
	// tools; keeping ["null", "array"] preserves that runtime compatibility (w9/m797).
	"create_web_service.envVars": "upstream pkg/validate/params.go:95 treats explicit envVars: null as empty; keeping nullable array preserves compatibility",
	"create_static_site.envVars": "upstream pkg/validate/params.go:95 treats explicit envVars: null as empty; keeping nullable array preserves compatibility",
	"create_cron_job.envVars":    "upstream pkg/validate/params.go:95 treats explicit envVars: null as empty; keeping nullable array preserves compatibility",
}

// mcpAcceptedEnumDivergences records each "tool.arg" whose bex JSON Schema enum
// deliberately omits a pinned upstream value or omits "enum" altogether, with
// the reason (w5/m600). An enum mismatch not listed here fails
// TestMCPArgumentEnumsMatchUpstream.
var mcpAcceptedEnumDivergences = map[string]string{}

// mcpAcceptedAnnotationDivergences records each "tool.hint" whose bex behavior
// hint deliberately differs from upstream's, with the reason (w5/m145, narrowed
// to per-hint keys in w5/m602). A hint mismatch not listed here fails
// TestMCPAnnotationsMatchUpstream, and a stale entry fails too.
var mcpAcceptedAnnotationDivergences = map[string]string{
	// Upstream marks list_workspaces readOnlyHint:false (its session-selection
	// lineage); listing workspaces modifies nothing, and bex has no selection.
	// Its other three hints (destructiveHint:false, idempotentHint:true,
	// openWorldHint:false) still match upstream and remain guarded.
	"list_workspaces.readOnlyHint": "a pure read in bex (no session selection); upstream's readOnlyHint:false is its select_workspace lineage",
}

// mcpAnnotationMismatches lists the MCP behavior hints pinned in up.Annotations
// where got disagrees with upstream (w5/m602). Per the MCP specification, nil
// DestructiveHint and OpenWorldHint pointers (or nil Annotations) default to
// true, while ReadOnlyHint and IdempotentHint default to false.
func mcpAnnotationMismatches(got *mcp.ToolAnnotations, up renderMCPTool) []string {
	var (
		readOnly    bool
		destructive = true
		idempotent  bool
		openWorld   = true
	)
	if got != nil {
		readOnly = got.ReadOnlyHint
		if got.DestructiveHint != nil {
			destructive = *got.DestructiveHint
		}
		idempotent = got.IdempotentHint
		if got.OpenWorldHint != nil {
			openWorld = *got.OpenWorldHint
		}
	}
	actual := map[string]bool{
		"readOnlyHint":    readOnly,
		"destructiveHint": destructive,
		"idempotentHint":  idempotent,
		"openWorldHint":   openWorld,
	}
	var out []string
	for hint, want := range up.Annotations {
		if have, ok := actual[hint]; ok && have != want {
			out = append(out, hint)
		}
	}
	slices.Sort(out)
	return out
}

// mcpArgTypeMismatches lists the upstream arguments bex accepts in a JSON type
// upstream does not send, including arguments where bex emits an untyped {}
// schema or a nullable ["null", T] union while upstream declares a non-null
// type (w5/m600, w9/m797). An integer satisfies a number; an argument upstream
// leaves untyped, or bex does not accept at all (classifyMCPTool's concern),
// is skipped.
func mcpArgTypeMismatches(bexTypes map[string][]string, up renderMCPTool) []string {
	var out []string
	for arg, want := range up.ArgTypes {
		have, ok := bexTypes[arg]
		if !ok || want.Type == "" {
			continue
		}
		if len(have) == 0 || (want.Type != "null" && slices.Contains(have, "null")) {
			out = append(out, arg)
			continue
		}
		compatible := slices.Contains(have, want.Type) ||
			(want.Type == "number" && slices.Contains(have, "integer")) ||
			(want.Type == "integer" && slices.Contains(have, "number"))
		if !compatible {
			out = append(out, arg)
		}
	}
	slices.Sort(out)
	return out
}

// mcpArgEnumMismatches lists every upstream enum-constrained argument where bex
// either emits no JSON Schema "enum" or omits at least one pinned upstream
// value (bexEnum ⊇ upstreamEnum is required). Arguments upstream does not
// constrain with an enum, or that bex does not accept at all, are skipped.
func mcpArgEnumMismatches(bexEnums map[string][]string, up renderMCPTool) []string {
	var out []string
	for arg, want := range up.ArgTypes {
		if len(want.Enum) == 0 {
			continue
		}
		have, ok := bexEnums[arg]
		if !ok {
			continue
		}
		if len(have) == 0 {
			out = append(out, arg)
			continue
		}
		for _, val := range want.Enum {
			if !slices.Contains(have, val) {
				out = append(out, arg)
				break
			}
		}
	}
	slices.Sort(out)
	return out
}

// classifyMCPTool derives a tool's parity class from the pin.
func classifyMCPTool(name string, args, required []string, pin *renderMCPContract) (mcpParityClass, mcpDivergence) {
	up, ok := pin.Tool(name)
	if !ok {
		return mcpParityExtension, mcpDivergence{}
	}

	// upstreamOptional distinguishes "upstream accepts this" from "upstream
	// insists on this": requiring an argument upstream leaves optional rejects a
	// call an agent legitimately writes, while relaxing one upstream requires
	// does not.
	upstreamOptional := make(map[string]bool, len(up.Args))
	for _, a := range up.Args {
		upstreamOptional[a] = true
	}
	for _, r := range up.Required {
		upstreamOptional[r] = false
	}
	have := make(map[string]bool, len(args))
	for _, a := range args {
		have[a] = true
	}

	var d mcpDivergence
	for _, a := range up.Args {
		if !have[a] {
			d.MissingArgs = append(d.MissingArgs, a)
		}
	}
	for _, a := range args {
		if _, upstreamHas := upstreamOptional[a]; !upstreamHas {
			d.ExtraArgs = append(d.ExtraArgs, a)
		}
	}
	for _, r := range required {
		if upstreamOptional[r] {
			d.AddedRequired = append(d.AddedRequired, r)
		}
	}
	slices.Sort(d.MissingArgs)
	slices.Sort(d.ExtraArgs)
	slices.Sort(d.AddedRequired)

	switch {
	case d.breaksCompatibility():
		return mcpParityDivergent, d
	case len(d.ExtraArgs) > 0:
		return mcpParitySuperset, d
	default:
		return mcpParity1to1, d
	}
}

func (d mcpDivergence) String() string {
	return fmt.Sprintf("missing=%v addedRequired=%v extra=%v", d.MissingArgs, d.AddedRequired, d.ExtraArgs)
}
