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
	"slices"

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
	Resource    []string `json:"resource,omitempty" jsonschema:"service (srv-), one-off job (job-), build source (bds-), managed Postgres (dpg-), Key Value (red-) or sandbox group (sbg-) ids to read logs for; required unless project is provided, or narrows project when both are set. A sandbox group is read on its own"`
	Sandbox     []string `json:"sandbox,omitempty" jsonschema:"bex extension, Render's REST sandbox filter — the sandboxes (sbx-) of the sandbox group resource whose command output to read; omitted, every sandbox of the group"`
	Project     string   `json:"project,omitempty" jsonschema:"bex extension (Render REST parity) — project id (prj-...) whose services, cron jobs, Postgres and Key Value instances to read logs for"`
	Environment string   `json:"environment,omitempty" jsonschema:"bex extension (Render REST parity) — environment id (evm-...) in the project; requires project"`
	Region      string   `json:"region,omitempty" jsonschema:"bex extension (Render REST parity) — Render region filter (frankfurt|ohio|oregon|singapore|virginia); requires project"`
	Level       []string `json:"level,omitempty" jsonschema:"filter logs by severity level (debug|info|notice|warning|error|critical|alert|emergency; an app or sandbox line with no structured severity is info); * wildcards and /regex/ supported"`
	Type        []string `json:"type,omitempty" jsonschema:"filter logs by type: app (the service's own output) | request (edge access logs) | build (build output) | sandbox (a sandbox group's command output)"`
	Instance    []string `json:"instance,omitempty" jsonschema:"filter logs by the instance (replica) they were emitted from; * wildcards and /regex/ supported"`
	Host        []string `json:"host,omitempty" jsonschema:"filter request logs by their host; * wildcards and /regex/ supported"`
	StatusCode  []string `json:"statusCode,omitempty" jsonschema:"filter request logs by status code (e.g. 404 or the class 4xx); * wildcards and /regex/ supported"`
	Method      []string `json:"method,omitempty" jsonschema:"filter request logs by HTTP method; * wildcards and /regex/ supported"`
	Path        []string `json:"path,omitempty" jsonschema:"filter request logs by their path; * wildcards and /regex/ supported"`
	Build       []string `json:"build,omitempty" jsonschema:"bex extension, Render's REST build filter — filter build logs by build ID (dep- for service builds, bld- for Build Source builds)"`
	Text        []string `json:"text,omitempty" jsonschema:"case-insensitive literal substrings, * wildcards or /regex/ (RE2); match any nonempty value"`
	TextMode    string   `json:"textMode,omitempty" jsonschema:"bex extension — what text matches: raw (default, the stored message bytes) | display (the text a terminal shows, ANSI styling and overwritten text excluded); returned messages stay raw either way"`
	StartTime   *string  `json:"startTime,omitempty" jsonschema:"RFC3339 lower time bound (inclusive); defaults to 1 hour ago (one hour before endTime when endTime is earlier)"`
	EndTime     *string  `json:"endTime,omitempty" jsonschema:"RFC3339 upper time bound (inclusive); defaults to the current time"`
	Direction   string   `json:"direction,omitempty" jsonschema:"which end of the time range to take lines from: backward (default, most recent) | forward (oldest)"`
}

// listLogsArgs mirrors Render's list_logs: the shared filters plus a line cap.
type listLogsArgs struct {
	logFilters
	Limit *int64 `json:"limit,omitempty" jsonschema:"max log lines to return (default 20, max 100)"`
}

// listLogLabelValuesArgs mirrors Render's list_log_label_values: the shared
// filters plus the label to enumerate. Every filter narrows the values as it
// narrows list_logs' lines, the line filters (text/path/host) included
// (w4/m883, docs/ADR010-observability.md § REST surface).
type listLogLabelValuesArgs struct {
	logFilters
	Label string `json:"label" jsonschema:"the label to list values for: host|instance|level|method|statusCode|type"`
}

// scopeQuery maps the shared filters resolveLogScope's Keep and sandbox
// checks read, without judging them: types use the alias/"all" mapping with
// an unrecognized value narrowing nothing (the strict judgment runs after the
// scope authorizes), and the window stays unset. Keep the filter copies in
// sync with query. App stays unset — the caller loops over Resource.
func (f logFilters) scopeQuery() LogQuery {
	// Direction is vetted by the verb (LogQuery.validate) — one refusal, three
	// surfaces.
	return LogQuery{
		Types:      scopeQueryTypes(f.Type),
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
	}
}

// query resolves the shared filters into a LogQuery (App unset — the caller loops
// over Resource). Time bounds and the type vocabulary are validated here, so a
// malformed filter is an error naming it rather than a silently ignored argument.
// The tools call it after the scope resolves (and authorizes).
func (f logFilters) query() (LogQuery, error) {
	q := f.scopeQuery()
	types, err := NormalizeTypes(f.Type)
	if err != nil {
		return LogQuery{}, err
	}
	q.Types = types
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

// namesNoResource reports a call that names neither a non-blank resource nor
// the project scope bex reads in its place.
func (f logFilters) namesNoResource() bool {
	sc := f.scope()
	return sc.Project == "" && sc.Environment == "" && sc.Region == "" && len(sc.Resources) == 0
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
	mcpLogNonNullProps := mcputil.NonNullProps(
		"resource", "level", "type", "instance", "host", "statusCode", "method", "path", "text",
		"startTime", "endTime",
	)
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "list_logs",
		Title: "List logs",
		Description: "List log lines for one or more services, one-off jobs (job-), Build Sources (bds-), managed Postgres databases, or Key Value stores (Render's `resource` array), filtered by text, time range, and instance; service and Postgres logs also support level; service logs additionally support type, host, statusCode, method, and path; build logs support build ID filtering (dep- for services, bld- for Build Sources). " +
			"A sandbox group (sbg-) resource reads the output of its sandboxes' commands, narrowed by sandbox (sbx- ids) and filtered by text, time range and level. " +
			"Timestamp-sorted and aggregated across instances. Returns Render's paging envelope: hasMore, nextStartTime, nextEndTime, and logs. " +
			"When hasMore is true, call again with startTime=nextStartTime and endTime=nextEndTime (same direction) to fetch the next page — the result is capped at 100 lines. " +
			"Without startTime the last hour is read, as on Render. Logs reach back as far as the workspace plan keeps them; an earlier startTime reads from that limit. " +
			"Use list_log_label_values to discover which filter values exist for a resource.",
		InputSchema: mcputil.InputSchema[listLogsArgs](
			mcputil.PropEnum("direction", mcpLogDirections...),
			mcpLogNonNullProps,
			mcputil.NonNullProps("limit"),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listLogsArgs) (*mcp.CallToolResult, renderLogList, error) {
		if in.namesNoResource() {
			return nil, renderLogList{}, errNoLogResource
		}
		// The scope resolves (and authorizes) before the filters are judged,
		// so an unauthorized caller reads the scope's refusal instead of an
		// argument's 400.
		q := in.scopeQuery()
		ctx = core.WithRequestMemo(core.WithAuditVerb(ctx, AuditVerbQueryLogs))
		resolved, err := s.resolveLogScope(ctx, in.scope(), &q, nil)
		if err != nil {
			return nil, renderLogList{}, err
		}
		jq, err := in.query()
		if err != nil {
			return nil, renderLogList{}, err
		}
		// BEX_MAX_QUERY_HOURS bounds this surface too (w9/004), and an absent
		// startTime reads the last hour (w5/197) — the same renderWindow
		// REST's logsQuery/logsValues and GraphQL's resolvers call, so no
		// adapter lets a caller scan the store unbounded.
		if err := s.renderWindow(&jq); err != nil {
			return nil, renderLogList{}, err
		}
		if in.Limit != nil {
			if *in.Limit < 1 || *in.Limit > maxLogLimit {
				return nil, renderLogList{}, core.BadRequestSentence(fmt.Sprintf("invalid limit %d: must be between 1 and %d", *in.Limit, maxLogLimit))
			}
			jq.Limit = *in.Limit
		}
		jq.mixedResources, jq.projectScope = q.mixedResources, q.projectScope
		q = jq
		if err := checkSandboxResources(resolved.IDs, q); err != nil {
			return nil, renderLogList{}, err
		}
		if len(resolved.IDs) == 0 {
			if err := q.validate(); err != nil {
				return nil, renderLogList{}, err
			}
			n := q.normalized()
			page := logPage{Entries: []LogEntry{}}
			page.NextStartTime, page.NextEndTime = pageCursors(nil, n.Since, n.End, n.Direction)
			return nil, toRenderLogList(page), nil
		}

		page, err := s.queryLogPage(ctx, resolved.IDs, q)
		if err != nil {
			return nil, renderLogList{}, err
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
			"Every filter narrows the values as it narrows list_logs, text, path and host included: a value is listed when a line list_logs returns for the same filters carries it.",
		InputSchema: mcputil.InputSchema[listLogLabelValuesArgs](
			mcputil.PropEnum("direction", mcpLogDirections...),
			mcputil.PropEnum("label", DiscoverableLabels...),
			mcpLogNonNullProps,
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listLogLabelValuesArgs) (*mcp.CallToolResult, any, error) {
		if in.namesNoResource() {
			return nil, nil, errNoLogResource
		}
		// The scope resolves (and authorizes) before the filters are judged,
		// as in list_logs.
		q := in.scopeQuery()
		ctx = core.WithRequestMemo(core.WithAuditVerb(ctx, AuditVerbLogLabelValues))
		resolved, err := s.resolveLogScope(ctx, in.scope(), &q, nil)
		if err != nil {
			return nil, nil, err
		}
		jq, err := in.query()
		if err != nil {
			return nil, nil, err
		}
		if err := s.renderWindow(&jq); err != nil {
			return nil, nil, err
		}
		jq.mixedResources, jq.projectScope = q.mixedResources, q.projectScope
		q = jq
		if err := checkSandboxResources(resolved.IDs, q); err != nil {
			return nil, nil, err
		}
		if resolved.Scoped {
			if err := checkLabel(in.Label, DiscoverableLabels); err != nil {
				return nil, nil, err
			}
			if err := q.validate(); err != nil {
				return nil, nil, err
			}
		}
		all := []string{}
		for _, id := range resolved.IDs {
			if q.skipDatastoreForLabelValues(id, in.Label) {
				if !resolved.Scoped {
					if _, err := s.authorizeLogOwner(ctx, id); err != nil {
						return nil, nil, err
					}
				}
				continue
			}
			values, err := s.LogLabelValues(ctx, in.Label, q.forResource(id))
			if err != nil {
				if resolved.Scoped && (errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrNotFound)) {
					continue
				}
				return nil, nil, err
			}
			all = append(all, values...)
		}
		slices.Sort(all)
		// Render's text: the bare string array (pkg/logs/tools.go).
		return mcputil.RenderText(slices.Compact(all))
	})
}
