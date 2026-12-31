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

package metrics

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// mcp.go is the metrics MCP fragment. get_metrics mirrors Render's tool: a
// required resourceId (legacy alias: resource[]) and metricTypes, plus the
// optional time window and Render-named options (w2/m91 alias policy: Render
// spelling wins when both a Render name and a legacy bex name are set).

type getMetricsArgs struct {
	// ResourceID is Render's single-id spelling. Resource is the legacy bex
	// multi-id array; when ResourceID is set it wins as a one-element list.
	// A blank ResourceID alone names a resource that exists nowhere (scope).
	ResourceID  *string  `json:"resourceId,omitempty" jsonschema:"id of the resource to read metrics for: a service (srv-... or crn-...), a Postgres (dpg-...) or a Key Value (red-...) — Render's MCP spelling"`
	Resource    []string `json:"resource,omitempty" jsonschema:"legacy bex alias of resourceId as a list of resource ids or service names; ignored when resourceId is also set"`
	Project     string   `json:"project,omitempty" jsonschema:"bex extension (Render REST parity) — project id (prj-...) whose readable resources to read metrics for"`
	Environment string   `json:"environment,omitempty" jsonschema:"bex extension (Render REST parity) — environment id (evm-...) whose readable resources to read metrics for"`
	Region      string   `json:"region,omitempty" jsonschema:"bex extension (Render REST parity) — Render region filter (frankfurt|ohio|oregon|singapore|virginia); requires project or environment"`
	MetricTypes []string `json:"metricTypes" jsonschema:"Render's metric types: cpu_usage|memory_usage|http_request_count|http_latency|instance_count|bandwidth_usage|cpu_limit|memory_limit|cpu_target|memory_target, plus active_connections for a Postgres (dpg-) or Key Value (red-) resource. bex's own ids cpu|memory|http_requests|bandwidth keep working. cpu_target/memory_target report the service's configured autoscaling target utilization and are omitted when autoscaling is disabled"`
	StartTime   *string  `json:"startTime,omitempty" jsonschema:"RFC3339 start of the window (request metrics)"`
	EndTime     *string  `json:"endTime,omitempty" jsonschema:"RFC3339 end of the window (request metrics)"`
	// Resolution is Render's spelling; ResolutionSeconds is the legacy bex alias.
	Resolution        *float64 `json:"resolution,omitempty" jsonschema:"request-metric step in seconds — Render's MCP spelling; bandwidth_usage ignores it and answers one point per UTC hour in mb, as Render's does"`
	ResolutionSeconds *float64 `json:"resolutionSeconds,omitempty" jsonschema:"legacy bex alias of resolution; ignored when resolution is also set"`
	// HTTPLatencyQuantile is Render's spelling; Quantile is the legacy bex alias.
	HTTPLatencyQuantile *float64  `json:"httpLatencyQuantile,omitempty" jsonschema:"http_latency percentile 0..1 (default .95) — Render's MCP spelling"`
	Quantile            *float64  `json:"quantile,omitempty" jsonschema:"legacy bex alias of httpLatencyQuantile; ignored when httpLatencyQuantile is also set"`
	Quantiles           []float64 `json:"quantiles,omitempty" jsonschema:"http_latency percentiles 0..1 to read together — the percentile 'All' overlay (e.g. [0.5,0.9,0.99]); each returned series carries a quantile label so the overlaid percentiles stay distinct"`
	Percentage          bool      `json:"percentage,omitempty" jsonschema:"report cpu_usage and memory_usage as a percentage of each instance's limit. Only applies to those two metric types; other types in the same call are read in their own units."`
	// HTTPHost/HTTPPath are Render's spellings; Host/Path are legacy bex aliases.
	HTTPHost *string `json:"httpHost,omitempty" jsonschema:"filter http_requests/http_latency to one request Host — Render's MCP spelling; read from the request logs. Needs the Pro plan: below it http_requests answers no series. Other metric types in the same call are read unfiltered"`
	Host     string  `json:"host,omitempty" jsonschema:"legacy bex alias of httpHost; ignored when httpHost is also set"`
	HTTPPath *string `json:"httpPath,omitempty" jsonschema:"filter http_requests/http_latency to one request Path (supports * wildcards such as /api/*) — Render's MCP spelling; read from the request logs. http_latency is then in milliseconds instead of seconds, as each series' unit says. Needs the Pro plan: below it http_requests answers no series. Other metric types in the same call are read unfiltered"`
	Path     string  `json:"path,omitempty" jsonschema:"legacy bex alias of httpPath; ignored when httpPath is also set"`
	// CPUUsageAggregationMethod is REST's aggregationMethod on the cpu read,
	// which Render's own MCP server sends it to when the call names one
	// (render-mcp-server pkg/metrics/repo.go getCpuUsage): AVG, MAX or MIN
	// collapse the cpu series into one with no labels, as REST's does
	// (restAggregation, w6/m1168). Other types in the same call are read
	// unaggregated.
	CPUUsageAggregationMethod string `json:"cpuUsageAggregationMethod,omitempty" jsonschema:"AVG, MAX or MIN: answer the cpu series of the resource's instances as one series with no labels, their mean, greatest or least value at each timestamp; omit for one series per instance. Only applies to the cpu metric type."`
	// AggregateHTTPRequestCountsBy groups http_requests by statusCode or by
	// request host (the host breakdown reads the request-log store). Like the
	// cpu aggregation, it reaches that one read only (mcpReadScope).
	AggregateHTTPRequestCountsBy string `json:"aggregateHttpRequestCountsBy,omitempty" jsonschema:"Field to aggregate http_requests by: host (one series per request host; below the Pro plan the total) or statusCode. When not specified, returns total request counts. Only applies to the http_requests metric type; other types in the same call are read unaggregated."`
	// Instance is a bex extension (w5/m89, w34/m589): public instance ids from
	// m87 (or raw pod names) for services and Key Value. Omit for all
	// instances; unresolved ids yield an empty series, never a broaden. A
	// Postgres's series name no instance, so one of its ids is refused, as
	// Render's metrics reads refuse it (w6/371).
	Instance []string `json:"instance,omitempty" jsonschema:"public service or Key Value instance ids to keep (srv-…-<slug>, crn-…-<slug> or red-…-<slug>); a Postgres's instance is refused, as its series name none; omit for all"`
	// AggregateAllMethod is a bex extension mirroring Render GraphQL
	// aggregateAllMethod: MIN|MAX|AVG across selected replicas at each timestamp.
	AggregateAllMethod string `json:"aggregateAllMethod,omitempty" jsonschema:"MIN|MAX|AVG across selected replicas at each timestamp, on every per-instance metric type, keeping the resource label; any other metric type answers its series as they are, one value per step (cpuUsageAggregationMethod collapses the cpu series alone, with no labels)"`
}

// renderMetricsResponse is Render's MCP get_metrics answer
// (render-mcp-server pkg/metrics/repo.go MetricsResponse): the resource, the
// window the caller asked for, and one entry per requested metric type whose
// data is the REST time-series array for it (w4/m378).
type renderMetricsResponse struct {
	ResourceID string             `json:"resourceId"`
	TimeRange  renderTimeRange    `json:"timeRange"`
	Metrics    []renderMetricData `json:"metrics"`
}

// renderTimeRange echoes the caller's startTime/endTime; Render omits a bound
// the call left out.
type renderTimeRange struct {
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
}

// renderMetricData is Render's MetricData: the metric type as requested, and
// REST's series for it.
type renderMetricData struct {
	Type string               `json:"type"`
	Data []renderMetricSeries `json:"data"`
}

// renderTimeBound formats a parsed bound as Go's time.Time JSON does
// (RFC3339Nano), the way Render's server marshals its StartTimeParam.
func renderTimeBound(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339Nano)
}

// parseMCPResolution validates Render's `resolution` (or legacy
// `resolutionSeconds`) against Render's >= 30 s contract and clamps overflow.
func parseMCPResolution(primary, alias *float64) (time.Duration, error) {
	if primary != nil {
		return parseResolutionSeconds("resolution", *primary, minResolutionSeconds)
	}
	if alias != nil {
		return parseResolutionSeconds("resolutionSeconds", *alias, minResolutionSeconds)
	}
	return 0, nil
}

func (a getMetricsArgs) resolution() (time.Duration, error) {
	return parseMCPResolution(a.Resolution, a.ResolutionSeconds)
}

func (a getMetricsArgs) quantile() float64 {
	return mcputil.PreferPtrOrZero(a.HTTPLatencyQuantile, a.Quantile)
}

// quantileSet reports whether the call named a percentile, so an explicit 0
// reads the minimum as REST's quantile=0 does (w34-routine/547): Render's MCP
// server forwards httpLatencyQuantile 0 (pkg/metrics/tools.go).
func (a getMetricsArgs) quantileSet() bool {
	return a.HTTPLatencyQuantile != nil || a.Quantile != nil
}

// mcpFilter is httpHost or httpPath, or its legacy alias when that is absent
// or blank, as a request read takes it: its one value, or a blank httpHost or
// httpPath counted, since Render's MCP server sends one to REST as it is (read
// live 2026-12-30, w6/528).
func mcpFilter(render *string, legacy string) (values []string, blanks int) {
	if value := mcputil.PreferString(ptr.Deref(render, ""), legacy); value != "" {
		return []string{value}, 0
	}
	if render != nil {
		return nil, 1
	}
	return nil, 0
}

// groupByStatus and groupByHost are MetricQuery.GroupBy's per-status-code and
// per-request-host breakdowns, and groupByStatusHost the two at once, which
// REST's aggregateBy names with both values (parseRESTGroupBy, w6/358).
const (
	groupByStatus     = "status"
	groupByMethod     = "method"
	groupByHost       = "host"
	groupByStatusHost = groupByStatus + "," + groupByHost
)

// groupsByHost reports whether a breakdown has a request host axis, which
// only the request-log store carries.
func groupsByHost(groupBy string) bool {
	return groupBy == groupByHost || groupBy == groupByStatusHost
}

// requestGroupBy maps Render's MCP request-count breakdown,
// `aggregateHttpRequestCountsBy` (`statusCode|host`), onto MetricQuery.GroupBy.
// REST's `aggregateBy` maps onto the same values (parseRESTGroupBy), refused
// in Render's REST sentence (w6/351).
func requestGroupBy(param, by string) (string, error) {
	switch strings.TrimSpace(by) {
	case "":
		return "", nil
	case "statusCode":
		return groupByStatus, nil
	case "host":
		return groupByHost, nil
	default:
		return "", fmt.Errorf("%w: %s must be one of statusCode|host", core.ErrBadRequest, param)
	}
}

// renderMetricTypes maps Render's MCP metric-type names onto bex metric ids
// where they differ (w1/m155); every other name, Render's or bex's own, passes
// through unchanged and Metrics rejects an unknown one.
var renderMetricTypes = map[string]string{
	"cpu_usage":          MetricCPU,
	"memory_usage":       MetricMemory,
	"http_request_count": MetricHTTPRequests,
	"bandwidth_usage":    MetricBandwidth,
}

// renderActiveConnections is Render's MCP metric type for a datastore's live
// connections. It targets a Postgres or Key Value resource, so get_metrics
// answers it from the datastore verb rather than the App verb.
const renderActiveConnections = "active_connections"

func metricIDFor(metricType string) string {
	if id, ok := renderMetricTypes[metricType]; ok {
		return id
	}
	return metricType
}

// mcpReadScope holds the get_metrics arguments Render's MCP server sends to
// some reads only (render-mcp-server pkg/metrics/repo.go, commit c6b8bb1):
// cpuUsageAggregationMethod to the cpu read, aggregateHttpRequestCountsBy to
// the request-count read, and httpHost/httpPath to the request-count and
// latency reads. Every other metric type in the same call reads as it would
// alone (w3/096). percentage, bex's extension, follows the same rule: it
// reaches the cpu and memory reads only (w37/m926). REST and GraphQL name one
// metric per request, so they keep refusing them on any other metric.
type mcpReadScope struct {
	cpuAggregation         string
	groupBy                string
	hosts, paths           []string
	blankHosts, blankPaths int
}

// forMetric is q with the arguments that reach metric's read, which answers as
// REST's.
func (sc mcpReadScope) forMetric(q MetricQuery, metric string) MetricQuery {
	q.Metric, q.restAnswer = metric, true
	q.AggregationMethod = ""
	if metric == MetricCPU {
		q.AggregationMethod = sc.cpuAggregation
	}
	q.Percentage = q.Percentage && (metric == MetricCPU || metric == MetricMemory)
	if metric == MetricHTTPRequests || metric == MetricHTTPLatency {
		q.Hosts, q.Paths, q.blankHosts, q.blankPaths = sc.hosts, sc.paths, sc.blankHosts, sc.blankPaths
	}
	if metric == MetricHTTPRequests {
		q.GroupBy = sc.groupBy
	}
	return q
}

// mcpBandwidth is get_metrics' bandwidth_usage for resolved's i-th resource:
// the /metrics/bandwidth series Render's MCP server forwards from REST with
// the window alone (render-mcp-server pkg/metrics/repo.go getBandwidthUsage,
// w6/317).
func (s *Service) mcpBandwidth(ctx context.Context, q MetricQuery, resolved savedsearch.ResolvedScope, i int) ([]renderMetricSeries, error) {
	read, last, err := s.bandwidthHours(q, s.Now())
	if err != nil {
		return nil, err
	}
	if err := s.bandwidthOfAService(ctx, resolved, i); err != nil {
		return nil, err
	}
	series, err := s.hourlyBandwidth(ctx, read, last, resolved.IDs[i])
	if err != nil {
		return nil, err
	}
	return []renderMetricSeries{series}, nil
}

// errNoMetricTypes is Render's get_metrics refusal of an empty metricTypes,
// its sentence alone (render-mcp-server pkg/metrics/tools.go, w5/207).
var errNoMetricTypes = core.BadRequestSentence("at least one metric type must be specified")

// errNoResourceID is Render's get_metrics refusal of a call with no
// resourceId: pkg/validate's sentence under the handler's "resourceId parameter
// error: " lead (render-mcp-server pkg/metrics/tools.go, w5/209). The handler
// reads resourceId before metricTypes, so it is checked first. MCP only: REST
// and GraphQL name their own resource arguments.
var errNoResourceID = core.BadRequestSentence("resourceId parameter error: required parameter not present: resourceId")

// renderMCPMetricTypesList matches pinned render-oss/render-mcp-server@b9c331b
// pkg/metrics/tools.go's exact valid-types order for unknown metricType refusals.
const renderMCPMetricTypesList = "cpu_usage, memory_usage, http_request_count, active_connections, instance_count, http_latency, cpu_limit, cpu_target, memory_limit, memory_target, bandwidth_usage"

// mcpMetricsError maps post-authz unknown-metric, quantile-range and
// datastore-bandwidth errors to pinned render-mcp-server's exact sentences
// (pkg/metrics/tools.go, w31/517), and a refused instance selection to the
// `instance` argument it was sent as, leaving authorization errors and every
// other refusal untouched.
func mcpMetricsError(err error, metricType string) error {
	var qe quantileRangeError
	if errors.As(err, &qe) {
		return core.BadRequestSentence(fmt.Sprintf("invalid httpLatencyQuantile: %.6f. Must be between 0.0 and 1.0", qe.value))
	}
	var ue unknownMetricError
	if errors.As(err, &ue) {
		return core.BadRequestSentence(fmt.Sprintf("invalid metric type: %s. Must be one of: %s", metricType, renderMCPMetricTypesList))
	}
	var refused *instanceFilterError
	if errors.As(err, &refused) {
		return refused.argument
	}
	if errors.As(err, new(bandwidthNotAService)) {
		return renderMetricNotFound(metricType)
	}
	return err
}

// renderMetricReads names the read Render's get_metrics makes of each metric
// in the error it answers for a status that is not 200 (render-mcp-server
// pkg/metrics/repo.go); every other metric's is "API".
var renderMetricReads = map[string]string{
	MetricHTTPRequests:      "HTTP metrics API",
	renderActiveConnections: "connections metrics API",
	MetricInstanceCount:     "instance count metrics API",
	MetricHTTPLatency:       "response time metrics API",
	MetricBandwidth:         "bandwidth usage metrics API",
}

// renderMetricNotFound is Render's get_metrics answer when its REST read of
// metricType is a 404: the status alone, and the whole call fails, on the
// first of metricTypes for a resource that does not exist (read live
// 2026-12-22 and, for each metric type, 2026-12-30, w6/318, w6/526).
func renderMetricNotFound(metricType string) error {
	read, ok := renderMetricReads[metricIDFor(metricType)]
	if !ok {
		read = "API"
	}
	return core.NotFoundSentence(fmt.Sprintf("failed to get metrics: failed to fetch %s metrics: %s returned status 404", metricType, read))
}

func (s *Service) mcpMetricReadError(q MetricQuery, err error) error {
	if err == nil {
		return nil
	}
	var coded *core.CodedError
	if q.Metric == MetricHTTPLatency && errors.As(err, &coded) &&
		coded.Code == core.PlanFeatureRequiredCode && coded.Params["feature"] == "latencyMetrics" {
		// The shared reads check their arguments before the plan gate;
		// re-judging the non-plan arguments keeps malformed filters,
		// percentiles, and windows failing on Hobby just as on Pro
		// (w34-routine/033) whatever path raised the refusal.
		return s.checkMetricNonPlanArgs(q)
	}
	return err
}

// scope is the resources a call reads, each value trimmed and a blank one
// absent (w9/m801, w37/m923): resourceId wins over the legacy resource array.
// A blank resourceId that nothing else in the call stands in for stays, as "":
// Render's get_metrics sends it to REST, which finds no such resource (read
// live 2026-12-31, w6/527), and openMetricRead refuses it as a missing one.
func (a getMetricsArgs) scope() savedsearch.ScopeRequest {
	scope := savedsearch.ScopeRequest{
		Project:     a.Project,
		Environment: a.Environment,
		Region:      a.Region,
		Resources:   a.Resource,
	}
	if id := strings.TrimSpace(ptr.Deref(a.ResourceID, "")); id != "" {
		scope.Resources = []string{id}
	}
	scope = scope.Trimmed()
	if a.ResourceID != nil && len(scope.Resources) == 0 && !namesScope(scope) {
		scope.Resources = []string{""}
	}
	return scope
}

// byResourceID reports whether resourceId names the resource scope, the
// call's, reads, rather than bex's own resource list or a project,
// environment or region alone.
func (a getMetricsArgs) byResourceID(scope savedsearch.ScopeRequest) bool {
	return a.ResourceID != nil && slices.Equal(scope.Resources, []string{strings.TrimSpace(*a.ResourceID)})
}

// namesScope reports whether scope names a project, environment or region.
func namesScope(scope savedsearch.ScopeRequest) bool {
	return scope.Project != "" || scope.Environment != "" || scope.Region != ""
}

// namedMetricsResourceNotFound reports whether get_metrics failed to resolve a
// resourceId with no typed prefix, a blank one included, in an explicitly named
// workspace (w37/025, w6/527): Render's validateMetricsResourceWorkspace looks
// up any non-prefixed resourceId and answers "resource <id> was not found" when
// none is found. Typed ids and prefixes are already decided by the workspace gate.
// A call with a session-selected or omitted workspace answers
// renderMetricNotFound, and legacy resource arrays and project or environment
// scopes, bex's own, keep their answers.
func namedMetricsResourceNotFound(ctx context.Context, in getMetricsArgs, scope savedsearch.ScopeRequest, err error) bool {
	if !mcputil.NamedWorkspace(ctx) || namesScope(scope) || !in.byResourceID(scope) || !errors.Is(err, core.ErrNotFound) {
		return false
	}
	id := scope.Resources[0]
	if _, isID := ids.KindOf(id); isID {
		return false
	}
	_, isPrefix := mcputil.MetricsResourcePrefixKind(id)
	return !isPrefix
}

// checkBeforeWorkspace is get_metrics' check of a call that names no
// workspace (mcputil.AddTool): the arguments Render's handler judges before
// it reads the workspace, in its order (pkg/metrics/tools.go:117-228), each
// answered as get_metrics answers it with a workspace (w37/m971). Render
// checks resolution's type only and bex's legacy aliases not at all.
func (a getMetricsArgs) checkBeforeWorkspace() error {
	if scope := a.scope(); len(scope.Resources) == 0 && !namesScope(scope) {
		return errNoResourceID
	}
	for _, mt := range a.MetricTypes {
		if !isMCPMetricType(mt) {
			return mcpMetricsError(unknownMetricError{}, mt)
		}
	}
	if len(a.MetricTypes) == 0 {
		return errNoMetricTypes
	}
	if _, _, err := a.window(); err != nil {
		return err
	}
	if a.HTTPLatencyQuantile != nil {
		return mcpMetricsError(checkQuantileRange(MetricQuery{Quantile: *a.HTTPLatencyQuantile}), "")
	}
	return nil
}

// read is the query and filters get_metrics reads each metric with, or the
// first argument that does not parse.
func (a getMetricsArgs) read() (mcpReadScope, MetricQuery, error) {
	cpuAgg, err := parseMCPCPUAggregation(a.CPUUsageAggregationMethod)
	if err != nil {
		return mcpReadScope{}, MetricQuery{}, err
	}
	groupBy, err := requestGroupBy("aggregateHttpRequestCountsBy", a.AggregateHTTPRequestCountsBy)
	if err != nil {
		return mcpReadScope{}, MetricQuery{}, err
	}
	scope := mcpReadScope{cpuAggregation: cpuAgg, groupBy: groupBy}
	scope.hosts, scope.blankHosts = mcpFilter(a.HTTPHost, a.Host)
	scope.paths, scope.blankPaths = mcpFilter(a.HTTPPath, a.Path)
	resolution, err := a.resolution()
	if err != nil {
		return mcpReadScope{}, MetricQuery{}, err
	}
	q := MetricQuery{
		Quantile:    a.quantile(),
		QuantileSet: a.quantileSet(),
		Quantiles:   a.Quantiles,
		Percentage:  a.Percentage,
		Resolution:  resolution,
		Instances:   a.Instance,
	}
	if err := checkNoPostgresInstance(q.Instances); err != nil {
		return mcpReadScope{}, MetricQuery{}, err
	}
	if a.AggregateAllMethod != "" {
		if q.ReplicaAggregate, err = parseReplicaAggregate(a.AggregateAllMethod); err != nil {
			return mcpReadScope{}, MetricQuery{}, err
		}
	}
	if q.Start, q.End, err = a.window(); err != nil {
		return mcpReadScope{}, MetricQuery{}, err
	}
	return scope, q, nil
}

// window reads startTime and endTime as Render's get_metrics handler does:
// omitted is an open bound and a present value, "" included, must be RFC3339
// (pkg/metrics/tools.go at render-oss/render-mcp-server@cec23e4).
func (a getMetricsArgs) window() (start, end time.Time, err error) {
	if start, err = core.ParseTimeArgAs("startTime", a.StartTime, renderMetricsTimeRefusal); err != nil {
		return time.Time{}, time.Time{}, err
	}
	if end, err = core.ParseTimeArgAs("endTime", a.EndTime, renderMetricsTimeRefusal); err != nil {
		return time.Time{}, time.Time{}, err
	}
	return start, end, nil
}

// renderMetricsTimeRefusal is get_metrics' sentence for a bound that is not
// RFC3339: Render's handler wording around time.Parse's error.
func renderMetricsTimeRefusal(field string, parseErr error) string {
	return fmt.Sprintf("invalid %s format, expected RFC3339: %s", field, parseErr)
}

// RegisterMCP adds the get_metrics tool to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_metrics",
		Title:       "Get resource metrics",
		Description: "Get resource (cpu/memory/instance_count) and request (http_requests/http_latency/bandwidth) metrics for a service, Postgres or Key Value resource. Returns Render's answer: {resourceId, timeRange, metrics: [{type, data}]}, one metrics entry per requested type, each data being the REST time-series array (labels [{field, value}], unit, values). With the legacy multi-id resource array, a JSON array of those objects, one per resource. Prefer Render's resourceId/resolution/httpLatencyQuantile/httpHost/httpPath; legacy resource/resolutionSeconds/quantile/host/path aliases still work (Render spelling wins when both are set).",
		InputSchema: mcputil.InputSchema[getMetricsArgs](
			mcputil.PropEnum("aggregateHttpRequestCountsBy", "host", "statusCode"),
			mcputil.PropEnum("cpuUsageAggregationMethod", replicaAggregateAvg, replicaAggregateMax, replicaAggregateMin),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getMetricsArgs) (*mcp.CallToolResult, any, error) {
		// The read authorizes each service it names, then reads its series,
		// with one List of Apps per service (core.AppLookups).
		ctx = core.WithAppLookups(ctx, &s.appLookups)
		// Each value is read trimmed, and a blank one is absent (w9/m801,
		// w37/m923) but for a resourceId alone: the checks below and the read
		// take the same scope.
		scopeReq := in.scope()
		explicit := scopeReq.Resources
		byScope := namesScope(scopeReq)
		if len(explicit) == 0 && !byScope {
			return nil, nil, errNoResourceID
		}
		if len(in.MetricTypes) == 0 {
			return nil, nil, errNoMetricTypes
		}
		var keep func(savedsearch.Resource) bool
		if byScope && len(explicit) == 0 {
			keep = unionMetricResourcePredicate(in.MetricTypes)
		}
		// The scope resolves (and authorizes) first, and a resource the caller
		// cannot read gives way to the arguments' refusal: Render's handler
		// judges its own arguments before any read, and the REST read it
		// makes judges the window before the resource (argumentsBeforeResource).
		scope, q, argErr := in.read()
		resolved, err := s.openMetricRead(ctx, metricRead{
			scope:        scopeReq,
			maxResources: maxMetricResources,
			keep:         keep,
			named:        s.namedResources,
			arguments: func(scopeErr error) error {
				if namedMetricsResourceNotFound(ctx, in, scopeReq, scopeErr) {
					return mcputil.ResourceNotFound(*in.ResourceID)
				}
				if scopeErr != nil {
					if err := in.checkBeforeWorkspace(); err != nil {
						return err
					}
				} else if byScope && len(explicit) == 0 {
					for _, mt := range in.MetricTypes {
						if !isMCPMetricType(mt) {
							return mcpMetricsError(unknownMetricError{}, mt)
						}
					}
				}
				return argErr
			},
			judge: func() error {
				for _, metricType := range in.MetricTypes {
					read := scope.forMetric(q, metricIDFor(metricType))
					if read.Metric == MetricBandwidth {
						var err error
						if read, _, err = s.bandwidthHours(read, s.Now()); err != nil {
							return err
						}
					}
					if err := s.checkMetricNonPlanArgs(read); err != nil {
						return mcpMetricsError(err, metricType)
					}
				}
				return nil
			},
		})
		if in.byResourceID(scopeReq) && errors.As(err, new(*notFoundNamed)) {
			return nil, nil, renderMetricNotFound(in.MetricTypes[0])
		}
		if err != nil {
			return nil, nil, err
		}
		resources := resolved.IDs
		scoped := resolved.Scoped
		if scoped && len(explicit) == 0 {
			// A scope is authorized as a whole, so each metric's window, plan
			// gates, arguments, percentiles and step are judged before any
			// resource is read: an empty scope (or one filtered to zero
			// resources) refuses them as a read of one service does
			// (w37/m927, w37/m924, w34-routine/033).
			for _, metricType := range in.MetricTypes {
				read := scope.forMetric(q, metricIDFor(metricType))
				if read.Metric == MetricBandwidth {
					if read, _, err = s.bandwidthHours(read, s.Now()); err != nil {
						return nil, nil, err
					}
				}
				if err := s.mcpMetricReadError(read, s.checkEmptyMetricRead(ctx, resolved.WorkspaceID, read)); err != nil {
					return nil, nil, mcpMetricsError(err, metricType)
				}
			}
		}

		if err := checkFanOut(len(resources), len(in.MetricTypes)); err != nil {
			return nil, nil, err
		}
		q.reads = len(resources) * len(in.MetricTypes)
		skipUnreadable := skipsUnreadable(resolved, scopeReq)
		responses := make([]renderMetricsResponse, 0, len(resources))
		for i, id := range resources {
			resp := renderMetricsResponse{
				ResourceID: id,
				TimeRange:  renderTimeRange{Start: renderTimeBound(q.Start), End: renderTimeBound(q.End)},
				Metrics:    make([]renderMetricData, 0, len(in.MetricTypes)),
			}
			skipped := false
			for _, metricType := range in.MetricTypes {
				if skipUnreadable && !mcpMetricResourcePredicate(metricType)(resolved.Resources[i]) {
					continue
				}
				var series []MetricSeries
				var data []renderMetricSeries
				read := scope.forMetric(q, metricIDFor(metricType))
				if metricType == renderActiveConnections {
					series, err = s.activeConnections(ctx, read, id)
				} else if read.Metric == MetricBandwidth {
					data, err = s.mcpBandwidth(ctx, read, resolved, i)
				} else if core.IsDatastoreResource(id) {
					series, err = s.datastoreAppMetric(ctx, read, id)
				} else {
					read.App = id
					// An http_latency read of several quantiles tags each series
					// with its own.
					series, err = s.restServiceSeries(ctx, read)
					if read.GroupBy != "" {
						series = withoutResource(series)
					}
				}
				// An unavailable metric must not erase the series that were
				// successfully read for this resource.
				err = s.mcpMetricReadError(read, err)
				if err != nil {
					if skipUnreadable && unreadable(err) {
						skipped = true
						break
					}
					return nil, nil, mcpMetricsError(err, metricType)
				}
				if data == nil {
					// Only a cpu read carries a method (forMetric), which
					// collapses its series as REST's cpu read does.
					data = toRenderMetrics(restAggregations["cpu"].answer(read.AggregationMethod, series))
				}
				// The entry's type is the caller's own spelling, as Render echoes it.
				resp.Metrics = append(resp.Metrics, renderMetricData{Type: metricType, Data: data})
			}
			if !skipped {
				responses = append(responses, resp)
			}
		}
		// Render's call names one resourceId and gets one object back; only
		// bex's legacy resource array (or project/environment scope) returns a list.
		if !scoped && len(responses) == 1 {
			return mcputil.RenderText(responses[0])
		}
		return mcputil.RenderText(responses)
	}, getMetricsArgs.checkBeforeWorkspace)
	RegisterDatastoreMetricsMCP(s, srv)
}

// datastoreMetricsResult is get_datastore_metrics' answer (a bex extension,
// so bex's own series shape). Series is nil-coalesced: a nil slice marshals to
// null, while REST always emits [] (w6/m110/t005).
type datastoreMetricsResult struct {
	Series []MetricSeries `json:"series"`
}

// metricSeriesOrEmpty keeps the empty case shaped like REST's [].
func metricSeriesOrEmpty(series []MetricSeries) []MetricSeries {
	if series == nil {
		return []MetricSeries{}
	}
	return series
}

// getDatastoreMetricsArgs is get_datastore_metrics' input — the Database/
// KeyValue-scoped sibling of getMetricsArgs. One resource per call (a
// datastore metric always names exactly one instance, mirroring the
// list_postgres_instances/get_postgres_instance MCP shape rather than
// get_metrics' multi-resource array). resourceId/resolution aliases match
// get_metrics for consistency (w2/m91); this tool remains a bex Extension.
type getDatastoreMetricsArgs struct {
	ResourceID        string   `json:"resourceId,omitempty" jsonschema:"the Postgres, read replica, Key Value, or service id (dpg-…, a read replica's dpg-…-ro-<key>, the name it was created with, red-…, srv-…, crn-…) — Render-shaped alias of resource"`
	Resource          string   `json:"resource,omitempty" jsonschema:"legacy spelling of resourceId — the id, not the display name; ignored when resourceId is also set"`
	Kind              string   `json:"kind,omitempty" jsonschema:"database|keyvalue|service; omit to infer it from the id prefix (red- keyvalue, srv-/crn- service, otherwise database); service reads the disk attached to a service"` // ADR082
	MetricTypes       []string `json:"metricTypes" jsonschema:"metric ids: disk|disk_capacity (Postgres, Key Value, or a service with an attached disk) | db_connections|replication_lag|replication_apply_lag (Postgres only; each lag metric returns one series per read replica with host set to the replica ID) | database_size|database_transaction_exhaustion|database_transaction_exhaustion_limit (Postgres only) | database_replication_slot_active|database_replication_slot_lag|database_replication_slot_retained_wal (per logical slot, labeled slotName) | database_load (average active session count by waitEventType and waitEvent) | kv_memory|kv_connections (Key Value only) | cpu|memory|memory_rss|memory_cache|cpu_limit|memory_limit (Postgres or Key Value: the datastore's own container's CPU, working set, resident set and page cache; a Key Value's memory is kv_memory) | network_activity|transaction_volume|lock_delayed_queries|lock_delayed_seconds (Postgres only; per-bucket bytes, counts or seconds, network split by direction read|write; lock_delayed_queries counts the queries a lock delayed a second or more and lock_delayed_seconds adds up how long they waited, both from the log store) | disk_activity (Postgres, Key Value, or a service with a disk; bytes read and written per bucket, by direction) | disk_operations (Postgres or a service with a disk; read and write operations per bucket, by direction) | bandwidth (Postgres or Key Value; outbound bytes per bucket)"`
	StartTime         *string  `json:"startTime,omitempty" jsonschema:"RFC3339 start of the window"`
	EndTime           *string  `json:"endTime,omitempty" jsonschema:"RFC3339 end of the window"`
	Resolution        *float64 `json:"resolution,omitempty" jsonschema:"step in seconds — Render-shaped alias of resolutionSeconds"`
	ResolutionSeconds *float64 `json:"resolutionSeconds,omitempty" jsonschema:"legacy bex alias of resolution; ignored when resolution is also set"`
	Percentage        bool     `json:"percentage,omitempty" jsonschema:"report cpu and the memory metrics as a percentage of each instance's limit"`
}

func (a getDatastoreMetricsArgs) resource() (string, error) {
	return mcputil.RequireAliasString(a.ResourceID, a.Resource, "resourceId", "resource")
}

func (a getDatastoreMetricsArgs) resolution() (time.Duration, error) {
	return parseMCPResolution(a.Resolution, a.ResolutionSeconds)
}

// checkDatastoreMetricTypes refuses the first entry that is no id
// get_datastore_metrics takes, by its index and the ids it takes for kind, and
// never by the value sent (ADR006 § A refusal names the field and what it
// accepts, w34-routine/569). An id only another kind has is left to
// DatastoreMetrics, whose refusal names it and says which kind that is.
func checkDatastoreMetricTypes(kind string, metricTypes []string) error {
	// database_indexes_size is GraphQL's alone.
	takes := func(metric string) bool { return isDatastoreMetric(metric) && metric != MetricDatabaseIndexesSize }
	i := slices.IndexFunc(metricTypes, func(metric string) bool { return !takes(metric) })
	if i < 0 {
		return nil
	}
	served := core.Filter(datastoreMetricIDs, func(id string) bool {
		_, err := datastoreKindMetric(kind, id)
		return err == nil && takes(id)
	})
	return core.BadEntry("metricTypes", i, "must be one of "+strings.Join(served, "|"))
}

// RegisterDatastoreMetricsMCP adds the get_datastore_metrics tool — split from
// RegisterMCP only so datastore.go's verb and its MCP fragment read together;
// it still contributes into the same shared MCP registry.
func RegisterDatastoreMetricsMCP(s *Service, srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_datastore_metrics",
		Title:       "Get datastore metrics",
		Description: "Get disk usage, disk activity and operations, cpu/memory (working set, resident set and page cache) and their limits, active-connections, replication and apply lag with the replica ID in host, database size, transaction ID exhaustion and its limit, logical replication slot activity, lag and retained WAL, database load by wait event, network activity, transaction volume, and lock-delayed queries and the seconds they waited (Postgres), and connections (Key Value) metrics for one managed Postgres (or one of its read replicas, by its id) or Key Value instance — or, with kind=service, the used/capacity bytes of the persistent disk attached to a service — as Render-shaped time-series.",
		InputSchema: mcputil.InputSchema[getDatastoreMetricsArgs](
			mcputil.PropEnum("kind", DatastoreDatabase, DatastoreKeyValue, DatastoreService),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getDatastoreMetricsArgs) (*mcp.CallToolResult, datastoreMetricsResult, error) {
		if len(in.MetricTypes) == 0 {
			return nil, datastoreMetricsResult{}, errNoMetricTypes
		}
		resource, err := in.resource()
		if err != nil {
			return nil, datastoreMetricsResult{}, err
		}
		kind := in.Kind
		if kind == "" {
			// The same inference as REST's datastore paths (w1/m155), so a red- id
			// without a kind answers alike on both surfaces.
			kind = datastoreKindFor(resource)
		}
		q := DatastoreMetricQuery{Kind: kind, Resource: resource, Percentage: in.Percentage}
		var parseErr error
		if q.Resolution, parseErr = in.resolution(); parseErr == nil {
			q.Start, q.End, parseErr = core.ParseTimeWindowArg(in.StartTime, in.EndTime)
		}
		// The resource is authorized before its resolution, time window, or
		// metric names are judged, so unauthorized or nonexistent callers
		// receive 403/404.
		if _, err := s.openMetricRead(ctx, metricRead{
			scope:        savedsearch.ScopeRequest{Resources: []string{resource}},
			maxResources: 1,
			named:        s.namedDatastores(kind),
			parseErr:     parseErr,
			scopeFirst:   true,
		}); err != nil {
			return nil, datastoreMetricsResult{}, err
		}
		if err := checkFanOut(1, len(in.MetricTypes)); err != nil {
			return nil, datastoreMetricsResult{}, err
		}
		if err := checkDatastoreMetricTypes(kind, in.MetricTypes); err != nil {
			return nil, datastoreMetricsResult{}, err
		}
		var all []MetricSeries
		for _, metric := range in.MetricTypes {
			q.Metric = metric
			series, err := s.DatastoreMetrics(ctx, q)
			if err != nil {
				return nil, datastoreMetricsResult{}, err
			}
			projectPublicReplicaLagLabels(metric, series)
			if len(in.MetricTypes) > 1 || !isPostgresGaugeMetric(metric) {
				setLabelOnEach(series, LabelMetric, metric)
			}
			all = append(all, series...)
		}
		return nil, datastoreMetricsResult{Series: metricSeriesOrEmpty(all)}, nil
	})
}
