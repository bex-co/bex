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

package logs

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// mcp.go is the MCP fragment for logs. Both tools mirror Render's official MCP
// server (render-oss/render-mcp-server, pkg/logs/tools.go) — same names, same
// argument names and arities — so an agent written against Render's server drives
// bex unchanged:
//
//	list_logs             — the filtered read (resource + the full filter set)
//	list_log_label_values — filter-value discovery ("what levels/statuses exist?")
//
// Every filter is routed through the same Core verbs the REST/GraphQL adapters
// use, so all three surfaces honor a filter identically. Filters bex cannot honor
// in pod-log fallback mode return ErrLogStoreUnavailable rather than being quietly
// dropped — an agent is told, not misled.

// logFilters is the filter set both tools share, in Render's shape (repeatable
// filters are arrays). Embedded so the two tools can never drift apart.
type logFilters struct {
	Resource    []string `json:"resource,omitempty" jsonschema:"service (srv- or crn-), one-off job (job-), build source (bds-), managed Postgres (dpg-), Key Value (red-) or sandbox group (sbg-) ids to read logs for; required unless project is provided, or narrows project when both are set. Sandbox groups are read on their own"`
	Sandbox     []string `json:"sandbox,omitempty" jsonschema:"bex extension, Render's REST sandbox filter — the sandboxes (sbx-) of the requested sandbox group resource(s) whose command output to read; omitted, every sandbox of each group"`
	Project     string   `json:"project,omitempty" jsonschema:"bex extension (Render REST parity) — project id (prj-...) whose services, cron jobs, Postgres and Key Value instances to read logs for"`
	Environment string   `json:"environment,omitempty" jsonschema:"bex extension (Render REST parity) — environment id (evm-...) in the project; requires project"`
	Region      string   `json:"region,omitempty" jsonschema:"bex extension (Render REST parity) — Render region filter (frankfurt|ohio|oregon|singapore|virginia); requires project"`
	Level       []string `json:"level,omitempty" jsonschema:"filter logs by severity level (debug|info|notice|warning|error|critical|alert|emergency; an app or sandbox line with no structured severity is info); ignores case, * wildcards and /regex/ (of the whole level) supported"`
	Type        []string `json:"type,omitempty" jsonschema:"filter logs by type: app (the service's own output) | request (edge access logs) | build (build output) | sandbox (a sandbox group's command output); * wildcards and /regex/ (of the whole type) supported for the first three, and case counts"`
	Instance    []string `json:"instance,omitempty" jsonschema:"filter logs by the instance (replica) they were emitted from: a service's or cron job's instance id (srv-…-<slug>, crn-…-<slug>), as on Render"`
	Host        []string `json:"host,omitempty" jsonschema:"filter request logs by their host; ignores case, * wildcards and /regex/ (of the whole host) supported"`
	StatusCode  []string `json:"statusCode,omitempty" jsonschema:"filter request logs by status code (e.g. 404, or 4* for a class); * wildcards and /regex/ (of the whole code) supported"`
	Method      []string `json:"method,omitempty" jsonschema:"filter request logs by HTTP method; ignores case, * wildcards and /regex/ (of the whole method) supported"`
	Path        []string `json:"path,omitempty" jsonschema:"filter request logs by their path; ignores case, * wildcards and /regex/ (of the whole path) supported"`
	Build       []string `json:"build,omitempty" jsonschema:"bex extension, Render's REST build filter — filter build logs by build ID (bld-, as a build line, label=build and a build event name it)"`
	Text        []string `json:"text,omitempty" jsonschema:"literal substrings, * wildcards or /regex/ (RE2), found anywhere in a line without case; match any nonempty value"`
	TextMode    string   `json:"textMode,omitempty" jsonschema:"bex extension — what text matches: raw (default, the stored message bytes) | display (the text a terminal shows, ANSI styling and overwritten text excluded); returned messages stay raw either way"`
	StartTime   *string  `json:"startTime,omitempty" jsonschema:"RFC3339 lower time bound (inclusive); defaults to 7 days ago, so an endTime alone 7 days back or more is refused"`
	EndTime     *string  `json:"endTime,omitempty" jsonschema:"RFC3339 upper time bound (inclusive); defaults to the current time"`
	Direction   string   `json:"direction,omitempty" jsonschema:"which end of the time range to take lines from: backward (default, most recent) | forward (oldest)"`
}

// listLogsArgs mirrors Render's list_logs: the shared filters plus a line cap.
type listLogsArgs struct {
	logFilters
	Limit *int64 `json:"limit,omitempty" jsonschema:"max log lines to return (default 20, max 100)"`
}

// query is the shared filters' query (logFilters.query) with the line cap,
// which Render's list_logs handler judges itself, after the time bounds
// (parseLogsLimit, pkg/logs/tools.go).
func (in listLogsArgs) query() (LogQuery, error) {
	q, err := in.logFilters.query()
	if err != nil || in.Limit == nil {
		return q, err
	}
	if *in.Limit < 1 || *in.Limit > maxLogLimit {
		return q, core.BadRequestSentence(fmt.Sprintf("invalid limit %d: must be between 1 and %d", *in.Limit, maxLogLimit))
	}
	q.Limit = *in.Limit
	return q, nil
}

// listLogLabelValuesArgs mirrors Render's list_log_label_values: the shared
// filters plus the label to enumerate. Every filter narrows the values as it
// narrows list_logs' lines, the line filters (text/path/host) included
// (w4/m883, docs/ADR010-observability.md § REST surface), with two
// exceptions: instance and type read the whole UTC days the window touches
// (dayLabels, w6/m1162), so list_logs can answer no line for one of their
// values, and level and method are fixed lists (renderListedValues).
//
// The schema checks label's type alone: Render's handler forwards it to
// /logs/values unchecked, which takes the thirteen labels checkLabel takes
// (w6/368). tools/list still advertises Render's six (api.mcpForwardedEnums).
type listLogLabelValuesArgs struct {
	logFilters
	Label string `json:"label" jsonschema:"the label to list values for: host|instance|level|method|statusCode|type"`
}

// scopeQuery maps the shared filters resolveLogScope's Keep and sandbox
// checks read, without judging them: types are the canonical ones sent
// (NormalizeTypes), and the window stays unset. Keep the filter copies in
// sync with query. App stays unset — the caller loops over Resource.
func (f logFilters) scopeQuery() LogQuery {
	// Direction arrives as the tools' enum admits it: Render's MCP server
	// refuses any other value, where its REST API reads one as the default
	// (api.renderLogDirectionRefusal, w6/364).
	return LogQuery{
		Types:      NormalizeTypes(f.Type),
		Search:     f.Text,
		TextMode:   f.TextMode,
		Level:      f.Level,
		Instance:   f.Instance,
		Host:       f.Host,
		StatusCode: f.StatusCode,
		Method:     f.Method,
		Path:       f.Path,
		Build:      f.Build,
		Sandbox:    f.Sandbox,
		Direction:  f.Direction,
	}.withBlankValuesRead()
}

// query resolves the shared filters into a LogQuery (App unset — the caller loops
// over Resource), judging what Render's handlers judge themselves before they
// forward the call to the REST read: the time bounds must parse. The tools
// answer its refusal after the scope resolves (and authorizes), and before
// any refusal of the read (relayedRefusal).
func (f logFilters) query() (LogQuery, error) {
	q := f.scopeQuery()
	q.setTypes(f.Type, f.Resource)
	var err error
	if q.Since, err = core.ParseTimeArgAs("startTime", f.StartTime, renderLogTimeRefusal); err != nil {
		return LogQuery{}, err
	}
	if q.End, err = core.ParseTimeArgAs("endTime", f.EndTime, renderLogTimeRefusal); err != nil {
		return LogQuery{}, err
	}
	return q, nil
}

// renderLogTimeRefusal is Render's list_logs and list_log_label_values answer
// to a bound that is not RFC3339, "" included: time.Parse's own error, which
// quotes the value (pkg/logs/tools.go at render-oss/render-mcp-server@cec23e4).
func renderLogTimeRefusal(_ string, parseErr error) string { return parseErr.Error() }

var mcpLogDirections = []string{DirectionBackward, DirectionForward}

// errNoLogResource is Render's refusal of a logs call that names no resource,
// pkg/validate's sentence alone (render-mcp-server pkg/logs/tools.go, w5/209).
// Both handlers read resource before any filter, so it is checked first. MCP
// only: REST and GraphQL keep savedsearch's refusal, which names the project
// scope.
var errNoLogResource = core.BadRequestSentence("required parameter not present: resource")

// errRelayedForbidden is client.ErrForbidden, what Render's MCP handler
// relays for any 403 of its read: `forbidden`, with no code.
var errRelayedForbidden = core.ForbiddenSentence("forbidden")

// relayedRefusal is a logs tool's answer to a call its read refused, as
// Render's MCP server answers it (read live 2026-12-24 and 2026-12-25, w6/381,
// w6/397). A scope the read cannot find answers REST's sentence for it
// (restScopeNotFound) relayed, a resource of a workspace the caller may not
// read as one that exists nowhere, and a caller refused the read reads
// `forbidden`; both answer first, as bex authorizes before it judges an
// argument (w34-routine/188). own is the handler's own refusal of the call
// (logFilters.query, listLogsArgs.query), which Render's handler makes before
// it forwards the call, so it answers before any 400 of the read. A refusal
// the read answers in Render's REST sentence (core.IsBadRequestSentence) is
// relayed: the window's, a scope that names nothing or a region without a
// project (savedsearch.IsScopeMissing), resources of two workspaces
// (errResourcesOfTwoWorkspaces, w6/413), a region none of the scope's
// resources are in, an instance id. bex's own words, a refusal with a code of
// its own (a key's grant, a missing sandbox) and the CLI's sentence for a
// region outside Render's keep their text.
func relayedRefusal(err, own error) error {
	if notFound := restScopeNotFound(err); notFound != nil {
		return mcputil.RelayedRefusal(notFound)
	}
	switch {
	case errors.Is(err, core.ErrForbidden) && err.Error() == core.ErrForbidden.Error():
		return errRelayedForbidden
	case own != nil && errors.Is(err, core.ErrBadRequest):
		return own
	case core.IsBadRequestSentence(err):
		return mcputil.RelayedRefusal(err)
	}
	return err
}

// mcpArguments judges a logs tool's arguments once its scope holds: the
// handler's own refusal, then the window. BEX_MAX_QUERY_HOURS bounds this
// surface too (w9/004), and an absent startTime reads the last seven days
// (w6/350) — the same renderWindow REST's logsQuery/logsValues call, and
// GraphQL's resolvers through graphQLWindow, so no adapter lets a caller scan
// the store unbounded.
func (s *Service) mcpArguments(own LogQuery, ownErr error) func() (LogQuery, error) {
	return func() (LogQuery, error) {
		if ownErr != nil {
			return own, ownErr
		}
		if err := s.renderWindow(&own); err != nil {
			return own, err
		}
		return own, nil
	}
}

// listsSplit is f with each value of its list filters split at its commas,
// as Render's tools read them: they send each value to the REST read as one
// value (render-mcp-server pkg/logs/tools.go), which splits it (w6/399).
func (f logFilters) listsSplit() logFilters {
	for _, values := range []*[]string{&f.Resource, &f.Sandbox, &f.Level, &f.Type, &f.Instance, &f.Host, &f.StatusCode, &f.Method, &f.Path, &f.Build, &f.Text} {
		*values = splitAtCommas(*values)
	}
	return f
}

// namesNoResource reports a call that sends no resource and names none of
// the project scope bex reads in its place, which Render's handler refuses
// itself (errNoLogResource). A resource array that is sent reaches the read,
// an empty or blank one too, as Render's does (w6/381): the read refuses it,
// and the tool relays that refusal.
func (f logFilters) namesNoResource() bool {
	sc := f.scope()
	return f.Resource == nil && sc.Project == "" && sc.Environment == "" && sc.Region == ""
}

// scope is the resources the call names, each value trimmed, so a padded id
// reads its resource and a blank project, environment or region is absent
// (w37/m923), as namesNoResource reads them.
func (f logFilters) scope() savedsearch.ScopeRequest {
	return savedsearch.ScopeRequest{
		Project:     f.Project,
		Environment: f.Environment,
		Region:      f.Region,
		Resources:   f.Resource,
	}.Trimmed()
}

// RegisterMCP adds the list_logs + list_log_label_values tools to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "list_logs",
		Title: "List logs",
		Description: "List log lines for one or more services, one-off jobs (job-), Build Sources (bds-), managed Postgres databases, or Key Value stores (Render's `resource` array), filtered by text, time range, and instance; service and Postgres logs also support level; service logs additionally support type, host, statusCode, method, and path; build logs support build ID filtering (bld-). " +
			"A sandbox group (sbg-) resource reads the output of its sandboxes' commands, narrowed by sandbox (sbx- ids) and filtered by text, time range and level. " +
			"Timestamp-sorted and aggregated across instances. Returns Render's paging envelope: hasMore, nextStartTime, nextEndTime, and logs. " +
			"When hasMore is true, call again with startTime=nextStartTime and endTime=nextEndTime (same direction) to fetch the next page — the result is capped at 100 lines. " +
			"Without startTime the last 7 days are read, as on Render. Logs reach back as far as the workspace plan keeps them; an earlier startTime reads from that limit. " +
			"Use list_log_label_values to discover which filter values exist for a resource.",
		InputSchema: mcputil.InputSchema[listLogsArgs](
			mcputil.PropEnum("direction", mcpLogDirections...),
			mcputil.PropEnum("textMode", TextModeRaw, TextModeDisplay),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listLogsArgs) (*mcp.CallToolResult, renderLogList, error) {
		in.logFilters = in.listsSplit()
		if in.namesNoResource() {
			return nil, renderLogList{}, errNoLogResource
		}
		// The scope resolves (and authorizes) before the filters are judged,
		// so an unauthorized caller reads the scope's refusal instead of an
		// argument's 400. Render's handler forwards the call to /v1/logs with
		// the workspace it names or selects as ownerId, which reads a
		// resource named by its id in its own workspace, so a resource of
		// another of the caller's workspaces reads, and resources of two
		// answer the read's 400, relayed (read live 2026-12-25, w6/413).
		ctx = core.WithRequestMemo(core.WithAuditVerb(ctx, AuditVerbQueryLogs))
		own, ownErr := in.query()
		resolved, q, err := s.openLogRead(ctx, logRead{
			scope:          in.scope(),
			filters:        in.scopeQuery(),
			arguments:      s.mcpArguments(own, ownErr),
			byOwnWorkspace: true,
		})
		if err != nil {
			return nil, renderLogList{}, relayedRefusal(err, ownErr)
		}
		page, err := s.readLogPage(inResourcesWorkspace(ctx, resolved), resolved.IDs, q)
		if err != nil {
			return nil, renderLogList{}, relayedRefusal(err, nil)
		}
		// Render's server marshals the REST response (pkg/logs/tools.go), so
		// the lines are REST's: an id, and labels as the ordered [{name, value}]
		// array with resource, never bex's internal map (w4/m378).
		return nil, toRenderLogList(page), nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "list_log_label_values",
		Title: "List log label values",
		Description: "List all values a given log label (host | instance | level | method | statusCode | type) takes in the logs matching the provided filters. " +
			"Use it to discover what values are available for filtering with list_logs, instead of guessing. " +
			"Every filter narrows the values as it narrows list_logs, text, path and host included. " +
			"For host and statusCode so does the time range: a value is listed when a line list_logs returns for the same filters carries it. " +
			"instance and type list the values of every whole UTC day the time range touches, oldest day first, so in a shorter range list_logs can return no line for a value listed here. " +
			"To learn which instances logged in a time range, read the instance labels of the lines list_logs returns for it, every page. " +
			"level and method list every value they can take, for every resource, as Render's do.",
		InputSchema: mcputil.InputSchema[listLogLabelValuesArgs](
			mcputil.PropEnum("direction", mcpLogDirections...),
			mcputil.PropEnum("textMode", TextModeRaw, TextModeDisplay),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listLogLabelValuesArgs) (*mcp.CallToolResult, any, error) {
		in.logFilters = in.listsSplit()
		if in.namesNoResource() {
			return nil, nil, errNoLogResource
		}
		// Render's handler parses the time bounds, then forwards the label
		// to /logs/values, which refuses one it does not take before the
		// scope and the window, and relays that refusal (read live
		// 2026-12-24, w6/368).
		own, ownErr := in.query()
		if err := checkLabel(in.Label); err != nil {
			return nil, nil, relayedRefusal(err, ownErr)
		}
		// The scope resolves (and authorizes) before the filters are judged,
		// and a resource named by its id reads in its own workspace, as in
		// list_logs.
		ctx = core.WithRequestMemo(core.WithAuditVerb(ctx, AuditVerbLogLabelValues))
		resolved, q, err := s.openLogRead(ctx, logRead{
			scope:          in.scope(),
			filters:        in.scopeQuery(),
			arguments:      s.mcpArguments(own, ownErr),
			byOwnWorkspace: true,
		})
		if err != nil {
			return nil, nil, relayedRefusal(err, ownErr)
		}
		all, err := s.queryLogLabelValues(inResourcesWorkspace(ctx, resolved), resolved, in.Label, q)
		if err != nil {
			return nil, nil, relayedRefusal(err, nil)
		}
		// Render's text: the bare string array (pkg/logs/tools.go).
		return mcputil.RenderText(all)
	})
}
