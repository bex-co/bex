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

// Package metrics is the metrics feature: one Service the REST + GraphQL + MCP
// adapters share, reaching its backends through injected sources so the domain
// stays clientset-free. Resource metrics (cpu/memory/instance_count) come from
// cAdvisor-over-Prometheus via ResourceMetricsRange (stepped history) when it's
// wired, else from metrics-server via ResourceMetrics (single current point) —
// instance count in that fallback is derived from the App's pods directly.
// Request metrics (count/latency/bandwidth) come from Traefik-over-Prometheus.
// Shapes are Render's metrics-API time-series.
package metrics

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/podmetrics"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Metric ids — bex's canonical names (underscored). They map 1:1 to Render's
// metrics endpoints in the REST adapter and to Render's dashboard GraphQL `name`
// enum.
const (
	MetricCPU           = "cpu"
	MetricCPULimit      = "cpu_limit"
	MetricMemory        = "memory"
	MetricMemoryLimit   = "memory_limit"
	MetricInstanceCount = "instance_count"
	MetricHTTPRequests  = "http_requests"
	MetricHTTPLatency   = "http_latency"
	MetricBandwidth     = "bandwidth"
	// MetricCPUTarget/MetricMemoryTarget are bex extensions (w3/m10, w1/m20's
	// autoscaling config): the App's configured target utilization percentage,
	// alongside its current cpu/memory usage. No Render equivalent.
	MetricCPUTarget    = "cpu_target"
	MetricMemoryTarget = "memory_target"
)

// Metric units (the `unit` field of a Render time-series).
const (
	unitCores      = "cpu"        // fractional vCPU (metrics-server usage.cpu)
	unitBytes      = "bytes"      // memory / bandwidth
	unitCount      = "count"      // instance count / request count
	unitSeconds    = "seconds"    // request latency
	unitPercentage = "percentage" // cpu/memory as a fraction of the pod limit (0..100)
)

// defaults for a metrics query.
const (
	defaultResolution = time.Minute
	defaultQuantile   = 0.95 // p95, Render's default latency quantile
	defaultMetricSpan = time.Hour
)

// Render's filter/aggregate field vocabulary, shared between MetricsFilters and
// graphql.go's filter-array parsing. HOST and PATH are named so the parser can
// recognize (and Metrics can then refuse) them; INSTANCE is offered by
// MetricsFilters only.
const (
	filterFieldResource    = "RESOURCE"
	filterFieldProject     = "PROJECT"
	filterFieldEnvironment = "ENVIRONMENT"
	filterFieldRegion      = "REGION"
	// RESOURCE_TYPE narrows a PROJECT or ENVIRONMENT read (w2/m852).
	filterFieldResourceType = "RESOURCE_TYPE"
	filterFieldStatusCode   = "STATUS_CODE"
	filterFieldMethod       = "METHOD"
	filterFieldHost         = "HOST"
	filterFieldPath         = "PATH"
	filterFieldInstance     = "INSTANCE"
)

// MetricPoint is one (timestamp, value) sample of a series.
type MetricPoint struct {
	Timestamp string  `json:"timestamp"`
	Value     float64 `json:"value"`
}

// MetricSeries is one labeled time-series — Render's metrics shape.
type MetricSeries struct {
	Labels map[string]string `json:"labels,omitempty"`
	Unit   string            `json:"unit"`
	Points []MetricPoint     `json:"points"`
	// pod is the Kubernetes name projectInstanceLabels named the series'
	// instance label from, kept so an INSTANCE filter resolves against the
	// pod itself rather than its public id (w4/m736). Never serialized.
	pod string
}

// SetLabel sets one label, allocating the map on first use. Series arrive from
// Prometheus with a nil Labels map whenever aggregation dropped every selector,
// so every caller that tags a series has to handle that — this is the one place
// that does.
func (s *MetricSeries) SetLabel(key, value string) {
	if s.Labels == nil {
		s.Labels = map[string]string{}
	}
	s.Labels[key] = value
}

// setLabelOnEach tags every series in a result set with one label.
func setLabelOnEach(series []MetricSeries, key, value string) {
	for i := range series {
		series[i].SetLabel(key, value)
	}
}

// projectInstanceLabels rewrites each series' raw pod/PVC name into its public
// instance id (w5/m87), naming the read's pods together so two whose
// 5-character ids collide stay apart (ids.ServiceInstanceIDs, w4/m736).
// Internal Prom/cAdvisor matching still uses the Kubernetes name; only the
// public label changes. Series without an instance label (aggregated counts,
// request totals) are left untouched.
func projectInstanceLabels(resourceID string, series []MetricSeries) {
	if resourceID == "" {
		return
	}
	pods := make([]string, 0, len(series))
	for _, ser := range series {
		pods = append(pods, ser.Labels["instance"])
	}
	named := ids.ServiceInstanceIDs(resourceID, pods)
	for i := range series {
		pod := series[i].Labels["instance"]
		if pod == "" {
			continue
		}
		series[i].pod = pod
		series[i].SetLabel("instance", named[pod])
	}
}

// MetricQuery is the resolved request for the Metrics verb, shared by every
// adapter. Metric selects which series to return; the rest are filters/options.
type MetricQuery struct {
	App        string
	Metric     string        // one of the Metric* ids
	Start, End time.Time     // request-metric time range (zero => End=now, Start=now-1h)
	Resolution time.Duration // step (<=0 => checkReadWindow's)
	Quantile   float64       // http_latency percentile 0..1 (<=0 => .95 unless QuantileSet)
	// QuantileSet marks Quantile as explicitly requested, so an explicit 0 is
	// the minimum rather than "unset" (w4/480). Surfaces that cannot tell 0
	// from absent leave it false and keep the default.
	QuantileSet bool
	// Quantiles, when non-empty, requests several http_latency percentiles in one
	// read (the dashboard's percentile "All" overlay, w5/m56) — the multi-quantile
	// sibling of Quantile. Only MetricsWithQuantiles consults it; the single-quantile
	// Metrics verb ignores it, so every existing caller is byte-identical.
	Quantiles   []float64
	Percentage  bool     // cpu/memory as a fraction of the pod limit instead of absolute
	StatusCodes []string // request filter: e.g. ["2xx"] | ["4xx", "500", "502"] | nil
	// statusCodeMatchesNone marks REST's statusCode of a code no response
	// carries, which Render's read takes and answers with no series
	// (parseRESTStatusCode, w6/342): the read judges the rest and reads
	// nothing.
	statusCodeMatchesNone bool
	// restQuantiles are the quantiles a REST http-latency read names, in the
	// query's order, a repeated one and NaN kept (parseRESTQuantiles), which
	// its series answer in (inRESTQuantileOrder). Quantiles holds the distinct
	// ones it reads.
	restQuantiles []float64
	// restAnswer marks a read REST or MCP get_metrics answers, whose answer is
	// Render's REST one. Its labels are: a one-instance Postgres's series by
	// its resource (DatastoreMetricQuery.restAnswer, w6/389), and each
	// instance's series of a service with its service (labelServiceInstances,
	// w6/405). So is what it answers for a resource the metric has no series
	// for: none (instancesNotCounted, noDatastoreSeriesOf, w6/455). GraphQL
	// keeps the labels Render's dashboard reads, and its own refusals.
	restAnswer bool
	// plain marks a REST read of requests or latency that names no
	// aggregateBy, whose GroupBy restServiceSeries picks (plain_request.go).
	plain *plainRead
	// reads is how many metric reads the request this one is part of makes
	// (0: this one alone). They share its fan-out budget and its answer's
	// points (checkAnswerPoints). The adapter that knows its resources sets it.
	reads int
	// latencyBuckets makes an http_latency read answer its lines per latency
	// bucket (RequestMetricsRequest.LatencyBuckets), from which
	// MetricsWithQuantiles computes every percentile. It alone sets it.
	latencyBuckets bool
	// Host/Path carry Render's host/path request filters. Traefik's Prometheus
	// counters (service- and router-level) carry no host or path axis — even with
	// addRoutersLabels the router label is the router NAME, not the matched
	// Host()/Path() — so when either is set the request-metrics read is served
	// from the request-log store (Loki) instead of Prometheus (w5/m58): the
	// Traefik access log carries RequestHost/RequestPath per line. They apply
	// only to http_requests/http_latency (bandwidth has no per-request host/path
	// axis → ErrBadRequest); with the Loki source unwired they surface
	// core.ErrLogStoreUnavailable, never a silently-unfiltered Prometheus result.
	Hosts   []string
	Paths   []string
	GroupBy string // request group-by: "status" | "method" | "host" | "status,host" | "" (checkGroupBy)
	// blankHosts and blankPaths count the blank `host` and `path` values a REST
	// read, or an MCP get_metrics, names. Hosts and Paths leave them out, and
	// requestFiltersInPlan answers them.
	blankHosts, blankPaths int
	// Instances selects public instance ids (m87) for cpu/memory and their
	// limit series. Empty means all instances. Oversized/blank values error;
	// unresolved selectors yield an empty result rather than broadening (w5/m89).
	Instances []string
	// ReplicaAggregate is MIN|MAX|AVG (or SUM, GraphQL's aggregationMethod
	// only) across selected replicas at each timestamp. Empty keeps raw
	// per-instance series.
	ReplicaAggregate string
	// AggregationMethod is REST's aggregationMethod as sent (MCP's
	// cpuUsageAggregationMethod on a cpu read): what a REST read refuses and
	// collapses its merged series by (restAggregation), after every resource
	// is read. The per-resource reads leave it to their adapter. GraphQL's
	// aggregationMethod is Render's dashboard's instead, a ReplicaAggregate
	// (w2/m852).
	AggregationMethod string
	// BandwidthSource narrows a bandwidth read to one egress source ("http",
	// "websocket" or "nat"); "" is every source summed (bandwidth_sources.go).
	BandwidthSource string
}

// normalized fills q's open bounds (defaultWindow); checkReadWindow picks a
// step it names none of.
func (q MetricQuery) normalized(now time.Time) MetricQuery {
	q.Start, q.End = defaultWindow(now, q.Start, q.End)
	q.Quantile = q.resolvedQuantile()
	return q
}

// defaultWindow fills a metrics read's open bounds as Render's /metrics reads
// do: an omitted end is now, and an omitted start an hour before now, whatever
// the end (read live 2026-12-22, w6/316). An endTime alone an hour or more
// back is therefore an empty window, which checkReadWindow refuses.
func defaultWindow(now, start, end time.Time) (time.Time, time.Time) {
	if end.IsZero() {
		end = now
	}
	if start.IsZero() {
		start = now.Add(-defaultMetricSpan)
	}
	return start, end
}

// nanQuantilesOnly reports whether q is a REST http-latency read whose every
// quantile is NaN, which Render reads as a percentile no series has: once
// every check passes, it answers none (read live 2026-12-26, w6/419).
func (q MetricQuery) nanQuantilesOnly() bool {
	return len(q.restQuantiles) > 0 && len(q.Quantiles) == 0
}

// resolvedQuantile is the http_latency percentile q reads: Quantile, or the
// default when none was asked for.
func (q MetricQuery) resolvedQuantile() float64 {
	if q.Quantile <= 0 && !(q.QuantileSet && q.Quantile == 0) {
		return defaultQuantile
	}
	return q.Quantile
}

// quantileRangeError wraps core.ErrBadRequest while preserving the offending
// percentile value so MCP get_metrics can format Render's exact refusal
// sentence without altering REST or GraphQL messages.
type quantileRangeError struct{ value float64 }

func (e quantileRangeError) Error() string {
	return fmt.Sprintf("%s: quantile must be between 0 and 1", core.ErrBadRequest)
}

func (e quantileRangeError) Unwrap() error { return core.ErrBadRequest }

// unknownMetricError wraps core.ErrBadRequest for unrecognized metric names
// so MCP get_metrics can emit Render's exact bare refusal sentence after
// resource authorization while REST and GraphQL keep their own message, which
// names the metrics a read accepts and never the one sent (w22/m1214).
type unknownMetricError struct{}

func (unknownMetricError) Error() string {
	return fmt.Sprintf("%s: metric must be one of %s", core.ErrBadRequest, strings.Join(appMetricIDs, "|"))
}

func (e unknownMetricError) Unwrap() error { return core.ErrBadRequest }

// errPercentageNotApplicable refuses percentage on a read with no limit to
// divide by: only cpu and memory have one. Every read refuses it alike rather
// than answering its own units with a 200 (w34-routine/154).
var errPercentageNotApplicable = fmt.Errorf("%w: percentage applies only to cpu and memory metrics", core.ErrBadRequest)

// appMetricIDs are the metrics Metrics reads for a service.
var appMetricIDs = []string{
	MetricCPU, MetricMemory, MetricCPULimit, MetricMemoryLimit,
	MetricInstanceCount, MetricHTTPRequests, MetricHTTPLatency,
	MetricBandwidth, MetricCPUTarget, MetricMemoryTarget,
}

func isAppMetric(metric string) bool {
	return slices.Contains(appMetricIDs, metric)
}

// checkQuantileRange refuses a latency percentile outside [0, 1]: above 1
// Prometheus answers +Inf, which JSON cannot carry, and a negative value was
// silently replaced by the default (w4/480).
func checkQuantileRange(q MetricQuery) error {
	if !(q.Quantile >= 0 && q.Quantile <= 1) {
		return quantileRangeError{value: q.Quantile}
	}
	for _, v := range q.Quantiles {
		if !(v >= 0 && v <= 1) {
			return quantileRangeError{value: v}
		}
	}
	return nil
}

// PodResourceUsage is one pod's current CPU/memory usage — a metrics-server
// snapshot. CPUCores is fractional vCPU, MemoryBytes is bytes. It is the shared
// decoder's record so the operator autoscaler and these metrics surfaces read
// the same payload identically.
type PodResourceUsage = podmetrics.Usage

// ResourceMetricsSource returns the current per-pod usage for an App's pods. nil
// => cpu/memory metrics report core.ErrMetricsUnavailable (unless
// ResourceMetricsRange serves them).
type ResourceMetricsSource func(ctx context.Context, namespace, app string) ([]PodResourceUsage, error)

// ResourceMetricsRangeRequest is the backend-neutral ranged resource-metric ask
// handed to a ResourceMetricsRangeSource — the resource sibling of
// RequestMetricsRequest. The source owns the query language; the service only
// resolves defaults and delegates.
type ResourceMetricsRangeRequest struct {
	Namespace string
	App       string
	// NotBefore excludes pods created before it — an earlier App of the same
	// name, whose pods share App's name shape (w8/m124). Zero: no exclusion.
	NotBefore time.Time
	// ZeroWhenNone makes an instance_count step that no pod reported in 0, not
	// a gap, unless the monitoring itself was away (zeroWhereNone).
	ZeroWhenNone bool
	// Free is a service whose instances run on the Free plan, whose CPU may
	// pass the plan's (planCPUUsage).
	Free       bool
	Metric     string // cpu | memory | instance_count
	Start, End time.Time
	Resolution time.Duration
}

// ResourceMetricsRangeSource returns stepped resource time-series for an App over
// a time range (cAdvisor scraped by Prometheus) — per-instance series for
// cpu/memory, a single series for instance_count. When non-nil, the service
// prefers it over the snapshot ResourceMetrics source; nil => cpu/memory come
// from ResourceMetrics and instance_count from counting pods. Production wires it
// via NewPrometheusResourceSource.
type ResourceMetricsRangeSource func(ctx context.Context, req ResourceMetricsRangeRequest) ([]MetricSeries, error)

// RequestMetricsRequest is the backend-neutral request-metric ask.
type RequestMetricsRequest struct {
	Namespace string
	App       string
	AppID     string
	Direct    bool
	// Routers are the exact Traefik router metric labels for this App,
	// resolved by the service from the authorized App's actual Ingress. They
	// carry every Prometheus request read: bandwidth, and since w4/559 the
	// count, latency and status-code discovery of every service type, so a
	// request counts whichever backend its public route sent it to (see
	// requestCounters in source.go).
	Routers []string
	Metric  string // http_requests | http_latency | bandwidth
	// BandwidthSource narrows a bandwidth read to one source, as MetricQuery's.
	BandwidthSource string
	// DatastoreKind, egressquery's "postgres" or "key_value", makes a
	// bandwidth read a datastore's: its public proxy's egress, the source
	// billing meters, for AppID's datastore (w6/m868).
	DatastoreKind string
	Start, End    time.Time
	Resolution    time.Duration
	Quantile      float64
	// LatencyBuckets asks an http_latency read for the lines per latency
	// bucket instead of a percentile: a count series per bucket (and per
	// GroupBy value), labelled bucket as the recorder names them
	// (requestlog_recorder.go). The Prometheus source is never sent it.
	LatencyBuckets bool
	StatusCodes    []string
	GroupBy        string
	// lines narrows a breakdown by status code or method to the streams whose
	// label is the value itself, or to the others (readByOwnValue). Only the
	// request-log source sets it.
	lines requestLines
	// HostLines, when set, is the most lines a read by host may have the
	// request log scan where the recorded series could answer the same read by
	// status code: past it the read is refused (errTooManyHostLines).
	HostLines int
	// Host/Path are the per-request filters served by the request-log backend
	// (NewRecordedRequestMetricsSource, w5/m58). The Prometheus source ignores them
	// (a host/path read is never routed to it); the Loki source turns them into
	// LogQL line filters over the Traefik access log's RequestHost/RequestPath.
	Hosts []string
	Paths []string
}

// RequestMetricsSource returns request time-series for an App from the ingress
// metrics backend. nil => request metrics report core.ErrMetricsUnavailable.
type RequestMetricsSource func(ctx context.Context, req RequestMetricsRequest) ([]MetricSeries, error)

// BandwidthBytes is the source-level byte breakdown shared by the expanded
// total and Render-shaped month-to-date category fields.
type BandwidthBytes struct {
	HTTP, NAT, WebSocket float64
}

// AttackWindowReader reads the live attack windows that take a service's
// bandwidth hours off the bill; *store.PGStore satisfies it.
type AttackWindowReader interface {
	EgressAttackWindowsOverlapping(ctx context.Context, workspaceID, serviceID string, from, to time.Time) ([]store.EgressAttackWindow, error)
}

// MonthToDateBandwidthSource returns the egress specs' bytes since the given
// time by category, plus the names of sources whose health product failed
// inside the window (best-effort — ADR023 § Observability reads vs billing
// reads, w1/m50; only a transport failure rejects the result). The specs are
// a service's (egressquery.App) or a datastore's (egressquery.Datastore).
type MonthToDateBandwidthSource func(ctx context.Context, specs []egressquery.Spec, since, at time.Time) (BandwidthBytes, []string, error)

// MetricsFilterValuesSource discovers a Prometheus label's observed values (e.g.
// the `code` label backing STATUS_CODE) for an App's request metrics. nil =>
// that field's values come back empty rather than erroring.
type MetricsFilterValuesSource func(ctx context.Context, req MetricsFilterValuesRequest) ([]string, error)

// MetricsFilterValuesRequest names the series to discover a label's values
// over. It mirrors RequestMetricsRequest's selector fields for the same
// reason: discovery must read the SAME series the chart reads, or the Status
// Code dropdown offers values the chart cannot plot (and, for a static site,
// offered nothing at all — w4/m113).
type MetricsFilterValuesRequest struct {
	Namespace string
	App       string
	// Routers carry the App's per-router attribution, as in
	// RequestMetricsRequest.
	Routers []string
	Label   string
	// Since bounds discovery to values observed at or after it (clamped to the
	// workspace plan's metrics retention floor and App creation time, w7/m427,
	// w34/m588). Zero: unbounded lower bound.
	Since time.Time
	// End bounds discovery to values observed at or before it (w34/m588). Zero:
	// unbounded upper bound.
	End time.Time
}

// InstanceFilterValuesRequest asks Prometheus for pod names observed in
// cAdvisor for one authorized service or managed datastore over [Start, End]
// (w34/m588).
type InstanceFilterValuesRequest struct {
	Kind      string // "" for App service; DatastoreDatabase | DatastoreKeyValue
	Namespace string
	Resource  string // App, Database, or KeyValue metadata.name
	Start     time.Time
	End       time.Time
}

// InstanceFilterValuesSource discovers pod names observed in Prometheus
// cAdvisor series over [Start, End] so historical instances replaced by
// deploys, restarts, crashes, or scale-ins remain discoverable. nil =>
// MetricsFilters falls back gracefully to live pods only.
type InstanceFilterValuesSource func(ctx context.Context, req InstanceFilterValuesRequest) ([]string, error)

// HTTPFilterValuesRequest asks Loki for distinct observed HTTP request hosts
// and status codes from an App's Traefik access logs over [Start, End], with
// optional host/statusCode cross-filtering (w34/m588).
type HTTPFilterValuesRequest struct {
	Namespace   string
	App         string
	Start, End  time.Time
	Hosts       []string
	StatusCodes []string
	Limit       int
	// lines narrows the read to one kind of status label (request_labels.go).
	lines requestLines
}

// HTTPFilterValues holds the distinct observed hosts and status codes
// discovered from Loki's Traefik access logs for one App.
type HTTPFilterValues struct {
	Hosts       []string
	StatusCodes []string
}

// HTTPFilterValuesSource discovers observed HTTP host and status-code values
// (and supports cross-filtering one by the other) from Loki's Traefik access
// logs. nil => cross-filtered HTTP discovery reports core.ErrLogStoreUnavailable
// (503), while unfiltered HOST discovery returns an honest [].
type HTTPFilterValuesSource func(ctx context.Context, req HTTPFilterValuesRequest) (HTTPFilterValues, error)

// PathFilterSuggestionsRequest is the backend-neutral request handed to a
// PathFilterSuggestionsSource for one authorized App.
type PathFilterSuggestionsRequest struct {
	Namespace   string
	App         string
	Start, End  time.Time
	Hosts       []string
	StatusCodes []string
	Paths       []string
	// StatusPattern, HostPattern and PathPattern are RE2 expressions of a
	// line's own code, host and path that REST's filters/path names in place
	// of those lists, "" for any (textPattern).
	StatusPattern, HostPattern, PathPattern string
	Limit                                   int
}

// PathFilterSuggestionsSource discovers distinct HTTP request paths observed
// in an App's recent Traefik access logs (Loki). nil => PathFilterSuggestions
// reports core.ErrLogStoreUnavailable (503).
type PathFilterSuggestionsSource func(ctx context.Context, req PathFilterSuggestionsRequest) ([]string, error)

// PathFilterSuggestionsQuery is the shared service input for REST
// GET /v1/metrics/filters/path and GraphQL metricsPathFilterSuggestions.
type PathFilterSuggestionsQuery struct {
	Apps        []string
	Start, End  time.Time
	Hosts       []string
	StatusCodes []string
	Paths       []string
	// asText reads StatusCodes and Hosts as Render's live filters/path does,
	// and Paths without case (textPattern, w6/539).
	asText bool
}

// Service is the single metrics read every adapter calls, plus the dashboard's
// month-to-date bandwidth and filter-population helpers.
type Service struct {
	*core.Base
	// ResourceMetrics reads current per-pod CPU/memory (metrics-server); nil =>
	// the cpu/memory metrics report core.ErrMetricsUnavailable (unless
	// ResourceMetricsRange serves them).
	ResourceMetrics ResourceMetricsSource
	// ResourceMetricsRange reads stepped cpu/memory/instance-count history
	// (cAdvisor via Prometheus); non-nil => preferred over ResourceMetrics and the
	// pod-count fallback.
	ResourceMetricsRange ResourceMetricsRangeSource
	// ResourceLimitRange reads stepped per-instance limit history
	// (kube-state-metrics via Prometheus, w5/m90); non-nil => percentage mode
	// joins each usage sample against the limit observed at that same
	// timestamp, so a rollout mid-window never lets history inherit the new
	// limit. nil => percentage mode divides by the pods' current spec limits
	// (the only denominator available without limit telemetry).
	ResourceLimitRange ResourceLimitRangeSource
	// RequestMetrics reads request time-series (Traefik via Prometheus); nil =>
	// http_requests/http_latency/bandwidth report core.ErrMetricsUnavailable.
	RequestMetrics RequestMetricsSource
	// RequestLogMetrics reads host/path-filtered request time-series from the
	// request-log store (Traefik access log via Loki, w5/m58) — the only backend
	// that carries a per-request host/path axis. Reached only when a MetricQuery
	// sets Host or Path; nil (BEX_LOKI_URL unset) => a host/path-filtered read
	// reports core.ErrLogStoreUnavailable (the Logs-tab 503 pattern), never a
	// silently-unfiltered Prometheus result. Same signature as RequestMetrics.
	RequestLogMetrics RequestMetricsSource
	// PathFilterSuggestionsSource derives HTTP path filter suggestions from the
	// most recent 5,000 matching Traefik access-log lines in Loki (w34/m587).
	// nil (BEX_LOKI_URL unset) => PathFilterSuggestions reports
	// core.ErrLogStoreUnavailable (503).
	PathFilterSuggestionsSource PathFilterSuggestionsSource
	// MonthToDateBandwidthSource reads cumulative composed egress since a given time.
	MonthToDateBandwidthSource MonthToDateBandwidthSource
	// AttackWindows reads the live DDoS attack windows whose hours are not
	// billed (w4/m709), which the Outbound Bandwidth footer leaves out as the
	// bill does. nil reads every hour as billed.
	AttackWindows AttackWindowReader
	// RouterHistory reads the router names a service had before its current
	// Ingress, so a removed custom domain's or disabled subdomain's traffic
	// stays in its Prometheus reads (routersSince, w6/m869). nil reads the
	// current Ingress's names only.
	RouterHistory egressquery.RouterHistory
	// MetricsFilterValuesSource discovers a Prometheus label's observed values.
	MetricsFilterValuesSource MetricsFilterValuesSource
	// InstanceFilterValuesSource discovers historical pod names observed in
	// Prometheus cAdvisor series over [Start, End] (w34/m588). nil => live pods only.
	InstanceFilterValuesSource InstanceFilterValuesSource
	// HTTPFilterValuesSource discovers observed HTTP host and status-code values
	// (including host/statusCode cross-filtering) from Loki's Traefik access
	// logs (w34/m588). nil => 503 on cross-filtered queries, honest [] on unfiltered HOST.
	HTTPFilterValuesSource HTTPFilterValuesSource
	// DiskUsage reads a managed Database/KeyValue's backing-PVC usage/capacity
	// (w3/m10); nil => disk/disk_capacity report core.ErrMetricsUnavailable.
	DiskUsage DiskUsageSource
	// DBConnections reads a managed Postgres instance's active-connection
	// history (w3/m10, CNPG's exporter); nil => db_connections reports
	// core.ErrMetricsUnavailable.
	DBConnections DBConnectionsSource
	// PostgresGauges reads database size, transaction exhaustion, slots, and load.
	PostgresGauges PostgresGaugeSource
	// ReplicationLag reads a managed Postgres instance's replication-lag
	// history (w3/m10, CNPG's exporter) — reached when a Database has
	// HighAvailabilityEnabled or read replicas configured (w1/m22, w34/011);
	// nil => replication_lag reports core.ErrMetricsUnavailable instead of
	// silently 503ing on a lone primary with no replicas.
	ReplicationLag ReplicationLagSource
	// KeyValueStats reads a managed Key Value (Valkey) instance's used-memory /
	// connected-clients history (redis_exporter via Prometheus, w5/011); nil =>
	// kv_memory/kv_connections report core.ErrMetricsUnavailable.
	KeyValueStats KeyValueStatsSource
	// DatastoreResource reads a managed Postgres or Key Value instance's own
	// container cpu/memory and their limits (w1/m180). nil =>
	// ErrMetricsUnavailable.
	DatastoreResource DatastoreResourceSource
	// DatastoreActivity reads network activity, transaction volume and data
	// volume I/O (w7/m430, Prometheus). nil => those report
	// ErrMetricsUnavailable.
	DatastoreActivity DatastoreActivitySource
	// LockWaits counts a Postgres instance's lock-delayed queries, or adds up
	// the seconds they waited, from its log lines (w7/m430, w2/104, Loki).
	// nil (BEX_LOKI_URL unset) => lock_delayed_queries and
	// lock_delayed_seconds report core.ErrLogStoreUnavailable.
	LockWaits LockWaitsSource
	// MaxQueryHours, when positive, is how far back from its end (or now, when
	// that is earlier) any metrics read reaches: an older start is clamped to
	// it, never refused (capStart, w6/m869). Applied in the shared service
	// (Metrics, DatastoreMetrics and filter discovery), so REST, GraphQL, and
	// MCP cannot drift (codex r7 #13 — it previously
	// lived in the REST adapter alone, letting GraphQL/MCP scan the backends
	// unbounded). 0 = unlimited.
	MaxQueryHours int
	// Projects lists a project's resources for its Service Metrics view
	// (w3/m508); nil => a project read reports ErrProjectMetricsUnavailable.
	Projects ProjectResources
	// appLookups lets the chart reads of one service in flight together find
	// it with one List of Apps (core.AppLookups, w22/m1222/t004). Each REST,
	// GraphQL and MCP read marks its context with it before it authorizes
	// anything, so it lists the service once (w22/m1223/t001).
	appLookups core.AppLookups
}

// Fan-out budgets (codex r7 #13 / w4/029 #14): one API request multiplies
// into len(resources) × len(metricTypes) service reads, each of which is one
// or more Prometheus/Loki queries — and http_latency multiplies again per
// requested percentile. The caps bound that product far above any dashboard
// use (a handful of services × one metric × three percentiles) while keeping
// a single request from becoming an unbounded backend scan.
const (
	maxMetricsFanOut = 100 // (resource, metric) pairs per request
	// maxExactQuantiles is the most http_latency percentiles read one by one,
	// each a scan of the window's lines. More of them, or any number that
	// would take the request past maxMetricsFanOut reads, are computed from
	// one read of the lines per latency bucket (MetricsWithQuantiles), which
	// costs Loki what 4 percentiles do, however many are named (w6/431).
	maxExactQuantiles = 10
	// maxAnswerPoints bounds the points an http_latency answer holds, over
	// its resources and every percentile named, a repeated one included, and
	// a REST bandwidth answer, over every resource named, a repeated one
	// included (seriesPerValue): as many as maxMetricsFanOut reads of
	// maxPointsPerSeries.
	maxAnswerPoints = maxMetricsFanOut * maxPointsPerSeries
	// maxPointsPerSeries bounds window/resolution so a caller cannot pin a
	// 1-second step across the full BEX_MAX_QUERY_HOURS window (round-5 finding
	// 2). The cap limits elapsed hours only; without this, a viewer could
	// force millions of PromQL/LogQL evaluation points per series on the shared
	// observability plane. 11,000 matches Prometheus's own query_range
	// points-per-series hard cap, so nothing that Prometheus serves today is
	// newly rejected — an over-budget request is refused here with a clear
	// "raise resolutionSeconds" message instead of an opaque upstream 400.
	maxPointsPerSeries = 11000

	// minBandwidthStep is the finest bandwidth bucket bex serves: four of the
	// 15s Traefik/cAdvisor scrapes (deploy/gitops/base/prometheus.yaml). Each
	// byte bucket is increase(counter[step]) evaluated every step, and a
	// lookback holding fewer than two samples yields no increase at all — the
	// "or vector(0)" fallback then reported recorded traffic as zero (w4/241).
	// Widening only the lookback would count overlapping bytes, so a finer step
	// or a shorter window is refused instead of silently reshaped.
	minBandwidthStep = time.Minute
)

// checkFanOut bounds the (resource, metric) product one request may expand
// into, called by the REST/GraphQL/MCP adapters before their read loops — the
// array dimensions exist only adapter-side. resources are those the request
// reads, each once however often it names them, as Render reads one named 400
// times (read live 2026-12-28, w6/459). Every dimension clamps to one so
// an absent axis counts as a single read. Latency percentiles do not count:
// MetricsWithQuantiles keeps them within the budget (maxExactQuantiles).
func checkFanOut(resources, metrics int) error {
	reads := max(resources, 1) * max(metrics, 1)
	if reads > maxMetricsFanOut {
		return fmt.Errorf("%w: request expands into %d metric reads; the limit is %d", core.ErrBadRequest, reads, maxMetricsFanOut)
	}
	return nil
}

// checkPointBudget bounds the per-series sample count (window ÷ resolution) a
// single read may request, called by the shared service entry points after
// normalization so every adapter inherits it (round-5 finding 2). resolution is
// always positive after checkReadWindow; a zero step is impossible here.
func checkPointBudget(start, end time.Time, resolution time.Duration) error {
	if resolution <= 0 {
		return nil // defensive: checkReadWindow guarantees a positive step
	}
	if points := int64(end.Sub(start) / resolution); points > maxPointsPerSeries {
		return fmt.Errorf("%w: window ÷ resolution yields %d samples per series; the limit is %d — raise resolutionSeconds", core.ErrBadRequest, points, maxPointsPerSeries)
	}
	return nil
}

// namedQuantiles counts the percentiles q's answer holds series of: each one
// a REST read names, a repeated one again and NaN never, and each distinct
// one of any other read.
func (q MetricQuery) namedQuantiles() int {
	if len(q.restQuantiles) == 0 {
		return len(normalizeQuantiles(q.Quantiles))
	}
	n := 0
	for _, quantile := range q.restQuantiles {
		if !math.IsNaN(quantile) {
			n++
		}
	}
	return n
}

// checkAnswerPoints bounds the points an http_latency answer holds when each
// percentile named has points of them on each of the request's reads.
func (q MetricQuery) checkAnswerPoints(points int) error {
	if q.Metric != MetricHTTPLatency {
		return nil
	}
	named := q.namedQuantiles()
	if total := named * points * max(q.reads, 1); total > maxAnswerPoints {
		return fmt.Errorf("%w: %d quantiles over this window and step answer %d points; the limit is %d — raise resolutionSeconds or name fewer quantiles", core.ErrBadRequest, named, total, maxAnswerPoints)
	}
	return nil
}

// checkMetricWindow is checkReadWindow of q, a service metric's normalized
// read, and the points its percentiles would answer over the window.
func checkMetricWindow(q MetricQuery) (time.Duration, error) {
	step, err := checkReadWindow(q.Metric, q.Start, q.End, q.Resolution)
	if err != nil {
		return 0, err
	}
	return step, q.checkAnswerPoints(int(q.End.Sub(q.Start) / step))
}

// capStart refuses an inverted window and clamps the rest to
// BEX_MAX_QUERY_HOURS (core.CapQueryStart), as a log read is (w8/374):
// Render documents no range limit on its metrics reads, so a longer window
// reads what the cap keeps instead of a 400 (w6/m869). The default cap, 720
// hours, is the longest plan window and the store's retention, so it hides no
// kept point: a client's `now - 30 days` with no end, which reached a few
// milliseconds past it by the time the server read its clock, loses only
// those. Every verb clamps the window as requested, before the plan floor, so
// the cap never depends on the plan and a read widened after it (whole hours,
// bandwidthSources) keeps its width. The clamped start is the cap itself, off
// the request's grid: no read of the unclamped window was ever served.
func (s *Service) capStart(start, end time.Time) (time.Time, error) {
	if err := core.ValidateQueryRange(start, end); err != nil {
		return time.Time{}, err
	}
	return core.CapQueryStart(s.MaxQueryHours, s.Now(), start, end), nil
}

// checkReadWindow picks a normalized read's step when it names none and
// judges its window the same way on every plan (ADR010 § Validation does not
// depend on the plan): bandwidth takes bandwidthStep and every other metric
// defaultResolution, a bandwidth step or window finer than minBandwidthStep
// is refused, and so is a step that puts more than maxPointsPerSeries points
// in the window. Only the plan floor, applied after it, differs by plan.
func checkReadWindow(metric string, start, end time.Time, step time.Duration) (time.Duration, error) {
	// Judged again with the open bounds filled: a startTime alone in the
	// future, or an endTime alone an hour or more back, is empty only now.
	if err := core.ValidateQueryRange(start, end); err != nil {
		return 0, err
	}
	if step <= 0 {
		step = defaultResolution
		if metric == MetricBandwidth {
			step = bandwidthStep(start, end)
		}
	}
	if isPostgresGaugeMetric(metric) && step < minResolutionSeconds*time.Second {
		return 0, fmt.Errorf("%w: resolution must be at least %d seconds", core.ErrBadRequest, minResolutionSeconds)
	}
	if metric == MetricBandwidth {
		if err := checkBandwidthGranularity(start, end, step); err != nil {
			return 0, err
		}
	}
	return step, checkPointBudget(start, end, step)
}

// bandwidthSteps are the bandwidth steps that divide an hour, finest first,
// so a read from a whole hour has a grid point on every hour boundary.
var bandwidthSteps = []time.Duration{
	time.Minute, 2 * time.Minute, 3 * time.Minute, 4 * time.Minute, 5 * time.Minute, 6 * time.Minute,
	10 * time.Minute, 12 * time.Minute, 15 * time.Minute, 20 * time.Minute, 30 * time.Minute, time.Hour,
}

// bandwidthStep is the step of a bandwidth read over [start, end] that names
// none (w6/m869): the finest of bandwidthSteps within the per-series point
// budget, a minute up to about seven and a half days and four minutes for a
// 30-day window. REST's get-bandwidth declares no step, as Render's pinned
// spec does, so with the one-minute default every window past the point
// budget was a 400 the caller could not act on. REST's bandwidth reads read
// their hours at the same step (hourlyRead).
func bandwidthStep(start, end time.Time) time.Duration {
	for _, step := range bandwidthSteps {
		if end.Sub(start)/step <= maxPointsPerSeries {
			return step
		}
	}
	return bandwidthSteps[len(bandwidthSteps)-1]
}

// checkBandwidthGranularity refuses a bandwidth step or window finer than
// minBandwidthStep with a named bad request (see minBandwidthStep).
func checkBandwidthGranularity(start, end time.Time, resolution time.Duration) error {
	if resolution < minBandwidthStep {
		return fmt.Errorf("%w: bandwidth resolution must be at least %d seconds (got %d); finer buckets fall between metric scrapes", core.ErrBadRequest, int(minBandwidthStep/time.Second), int(resolution/time.Second))
	}
	if end.Sub(start) < minBandwidthStep {
		return fmt.Errorf("%w: a bandwidth window must span at least %d seconds", core.ErrBadRequest, int(minBandwidthStep/time.Second))
	}
	return nil
}

// Metrics is the single metrics read every adapter (REST, GraphQL, MCP) calls. It
// fails with core.ErrNotFound for an unknown App, dispatches on q.Metric, and
// returns Render-shaped series.
func (s *Service) Metrics(ctx context.Context, q MetricQuery) ([]MetricSeries, error) {
	return s.metrics(ctx, q, true)
}

// metricsInWindow is Metrics past the requested window's check and cap, for a
// caller that capped the window as requested before widening it:
// bandwidthSources reads whole hours (w8/414).
func (s *Service) metricsInWindow(ctx context.Context, q MetricQuery) ([]MetricSeries, error) {
	return s.metrics(ctx, q, false)
}

func (s *Service) metrics(ctx context.Context, q MetricQuery, capWindow bool) ([]MetricSeries, error) {
	app, err := s.AuthorizeApp(core.WithAppLookups(ctx, &s.appLookups), core.RelCanViewActivity, q.App)
	if err != nil {
		return nil, err // ErrNotFound for unknown apps, exactly like Get
	}
	if capWindow {
		if q.Start, err = s.capStart(q.Start, q.End); err != nil {
			return nil, err
		}
	}
	// Every series' resource label and instance id carries the service's own
	// id, whichever form of its name the request used (w8/380).
	q.App = appResourceID(app, q.App)
	if q, err = checkMetricFilters(q); err != nil {
		return nil, err
	}
	if err := checkQuantileRange(q); err != nil {
		return nil, err
	}
	q = q.normalized(s.Now())
	if q.Resolution, err = checkMetricWindow(q); err != nil {
		return nil, err
	}
	// An unknown metric is refused before a window the service or its plan
	// holds nothing in answers empty below (w34-routine/153).
	if !isAppMetric(q.Metric) {
		return nil, unknownMetricError{}
	}
	if err := checkInstanceBytes(q.Instances); err != nil {
		return nil, err
	}
	// Both plan gates pass the pure validation above, so an invalid read
	// answers its own 400 on any plan and only a valid one meets them:
	// response latency metrics are Pro-and-higher (w8/m138), judged before
	// the host/path request-filters gate as Remote MCP's empty Hobby
	// latency requires (w37/m897, w37/m924).
	if q.Metric == MetricHTTPLatency {
		if err := s.RequirePlanFeature(ctx, app.Labels[core.LabelTenant], core.FeatureLatencyMetrics); err != nil {
			return nil, err
		}
	}
	q, none, err := s.requestFiltersInPlan(ctx, app.Labels[core.LabelTenant], q)
	if err != nil {
		return nil, err
	}
	if none || q.statusCodeMatchesNone || q.nanQuantilesOnly() || q.restAnswer && q.Metric == MetricInstanceCount && instancesNotCounted(app.Spec.Type) {
		return []MetricSeries{}, nil
	}
	// Nothing an App owns predates it: a service recreated under a deleted
	// one's name charts from its own creation (w8/m124). The window stays as
	// requested, because Prometheus evaluates at start+k*step: moving start to
	// the creation moved the whole grid, so a service younger than one step
	// had no point at all and charted "No data" (w4/484). Points before the
	// creation are dropped from the result instead.
	created := core.CreatedAt(app)
	if q.Start.Before(created) && !created.Before(q.End) {
		return []MetricSeries{}, nil
	}
	// Nor is anything older than the workspace plan's window returned
	// (w7/m427): start moves forward along the same grid, and a range wholly
	// before the window answers empty.
	start, kept, err := s.withinRetention(ctx, app.Labels[core.LabelTenant], q.Start, q.End, q.Resolution)
	if err != nil {
		return nil, err
	}
	if !kept {
		return []MetricSeries{}, nil
	}
	q.Start = start
	var series []MetricSeries
	switch q.Metric {
	case MetricCPU, MetricMemory:
		series, err = s.resourceMetric(ctx, q, app)
	case MetricCPULimit, MetricMemoryLimit:
		series, err = s.resourceLimitMetric(ctx, q, app)
	case MetricInstanceCount:
		series, err = s.instanceCountMetric(ctx, q, app)
	case MetricHTTPRequests, MetricHTTPLatency, MetricBandwidth:
		if q.plain != nil {
			series, err = s.plainRequestMetric(ctx, q, app)
		} else {
			series, err = s.requestMetric(ctx, q, app)
		}
	case MetricCPUTarget, MetricMemoryTarget:
		series = autoscaleTargetMetric(app, q, s.Now())
	default:
		return nil, unknownMetricError{}
	}
	if err != nil {
		return nil, err
	}
	series = dropPointsBefore(series, created)
	if q.latencyBuckets {
		// Counts, not yet percentiles: MetricsWithQuantiles collapses those.
		return series, nil
	}
	var live []ids.InstanceCandidate
	if len(q.Instances) > 0 || q.ReplicaAggregate != "" {
		if instanceFilterSupported(q.Metric) {
			pods, podErr := s.OwnAppPods(ctx, app)
			if podErr != nil {
				return nil, podErr
			}
			live = make([]ids.InstanceCandidate, 0, len(pods))
			for _, p := range pods {
				live = append(live, ids.InstanceCandidate{Name: p.Name, UID: string(p.UID)})
			}
		}
	}
	if series, err = applyInstanceSelection(q, series, live); err != nil {
		return nil, err
	}
	if q.restAnswer && app.Spec.Type != appv1alpha1.TypeCronJob {
		labelServiceInstances(q.App, series)
	}
	return series, nil
}

// checkMetricFilters normalizes q's request filters and judges every argument
// against q.Metric: what a read of any one service refuses past its
// authorization, so a scope with none to read refuses the same input
// (checkEmptyMetricRead, w37/m927).
func checkMetricFilters(q MetricQuery) (MetricQuery, error) {
	statusCodes, err := normalizeStatusCodeFilters(q.StatusCodes)
	if err != nil {
		return q, err
	}
	q.StatusCodes = statusCodes
	// Only the two request metrics have a per-request status axis
	// (Prometheus `code` / Loki `status`). Any other metric must refuse the
	// filter like the sibling host/path filters — never answer unfiltered.
	if (len(statusCodes) > 0 || q.statusCodeMatchesNone) && q.Metric != MetricHTTPRequests && q.Metric != MetricHTTPLatency {
		return q, fmt.Errorf("%w: statusCode filters apply only to http_requests and http_latency", core.ErrBadRequest)
	}
	if len(q.Hosts) > 0 || len(q.Paths) > 0 {
		// host/path narrow request traffic only — they have no meaning for a
		// resource metric, and bandwidth (egress L3/L7) carries no per-request
		// host/path axis. Reject anything but the two request metrics up front,
		// with a named error, before touching a store (w5/m58).
		if q.Metric != MetricHTTPRequests && q.Metric != MetricHTTPLatency {
			return q, fmt.Errorf("%w: host/path filters apply only to http_requests and http_latency", core.ErrBadRequest)
		}
		if q.Hosts, err = normalizeHostFilters(q.Hosts); err != nil {
			return q, err
		}
		if q.Paths, err = normalizePathFilters(q.Paths); err != nil {
			return q, err
		}
	}
	if err := checkGroupBy(q.Metric, q.GroupBy); err != nil {
		return q, err
	}
	if q.Percentage && q.Metric != MetricCPU && q.Metric != MetricMemory {
		return q, errPercentageNotApplicable
	}
	// applyInstanceSelection judges the selection again on the series; here
	// it is judged before a window with nothing in it answers empty.
	if err := validateInstanceSelection(q.Instances); err != nil {
		return q, err
	}
	return q, checkInstanceFilter(q.Metric, q.Instances)
}

// requestFiltersInPlan is q, its filters normalized (checkMetricFilters), as
// the workspace's plan answers it, and whether they keep no request (none).
// Requests narrowed to a host or a path, or broken down by host, are Pro and
// higher (w37/m924). Below Pro GraphQL refuses them, and REST and MCP
// get_metrics answer as Render's REST does (read live 2026-12-30, w6/502),
// whose requests then name no host or path: no filter keeps one but a blank
// host, which keeps them all, and a breakdown by host is by its other value
// alone. A status-code filter and a status or method breakdown are open on
// every plan. The filter value reads (MetricsFilters, PathFilterSuggestions)
// ask here too, GraphQL's included, and list no host and no path below Pro.
func (s *Service) requestFiltersInPlan(ctx context.Context, workspace string, q MetricQuery) (_ MetricQuery, none bool, err error) {
	if len(q.Hosts) == 0 && q.blankHosts == 0 && !q.namesPath() && !groupsByHost(q.GroupBy) {
		return q, false, nil
	}
	plan, ok, err := s.WorkspacePlanOf(ctx, workspace)
	if err != nil || !ok || core.PlanAllows(plan, core.FeatureRequestFilters) {
		q, none = q.blankFiltersAnswered()
		return q, none, err
	}
	if !q.restAnswer {
		return q, false, core.NewPlanFeatureError("", plan, core.FeatureRequestFilters)
	}
	none = q.namesPath() || len(q.Hosts) > 0 && q.blankHosts == 0
	q.Hosts = nil
	return q.withoutHost(), none, nil
}

// namesPath reports whether a request read names a `path`, a blank one
// included: Render's REST then answers from another store, by host alone and
// in milliseconds (read live 2026-12-28 and 2026-12-30, w6/503).
func (q MetricQuery) namesPath() bool {
	return len(q.Paths) > 0 || q.blankPaths > 0
}

// blankFiltersAnswered is q with its blank filters answered as Render's REST
// answers them on Pro (read live 2026-12-30, w6/503, w6/528), and whether they
// keep no request. A blank host is a host no request has, but beside a path
// keeps every host's, a host named with it included. One blank path keeps
// every path, and two are paths no request has. Beside another path a blank
// one counts for nothing.
func (q MetricQuery) blankFiltersAnswered() (_ MetricQuery, none bool) {
	if !q.namesPath() {
		return q, q.blankHosts > 0 && len(q.Hosts) == 0
	}
	if q.blankHosts > 0 {
		q.Hosts = nil
	}
	return q, q.blankPaths > 1 && len(q.Paths) == 0
}

// dropPointsBefore removes the points timestamped before an App's creation and
// the series left with none, so a read that starts before the App existed
// reports only what the App itself produced while the grid stays on the
// requested start+k*step (w4/484). A zero or unparsable bound keeps everything.
func dropPointsBefore(series []MetricSeries, created time.Time) []MetricSeries {
	if created.IsZero() {
		return series
	}
	out := series[:0:0]
	for _, ser := range series {
		kept := make([]MetricPoint, 0, len(ser.Points))
		for _, p := range ser.Points {
			ts, err := time.Parse(time.RFC3339, p.Timestamp)
			if err != nil || !ts.Before(created) {
				kept = append(kept, p)
			}
		}
		if len(kept) == 0 && len(ser.Points) > 0 {
			continue
		}
		ser.Points = kept
		out = append(out, ser)
	}
	return out
}

// QuantileSeries is a MetricSeries paired with the http_latency percentile that
// produced it — MetricsWithQuantiles' unit so an adapter can echo the quantile
// per series (GraphQL's `parameters { quantile }`, or the `quantile` label
// MCP carries alongside `resource`/`metric`; REST answers in the query's
// order instead, inRESTQuantileOrder). HasQuantile is
// false for every non-latency metric (quantile carries no meaning there).
type QuantileSeries struct {
	MetricSeries
	Quantile    float64
	HasQuantile bool
}

// MetricsWithQuantiles is Metrics plus http_latency multi-quantile fan-out: when
// q.Metric is http_latency and q.Quantiles names several percentiles, it reads
// each quantile in one pass and returns every series tagged (labels + the paired
// Quantile) with the percentile that produced it — feeding the dashboard's
// percentile "All" overlay (w5/m56). For every other metric, and for a single
// quantile, it is Metrics with the resolved quantile echoed on latency and the
// series left byte-identical (no added label). All of Metrics' auth / normalize /
// store-less / window behavior is preserved (it delegates per quantile).
//
// Any number of percentiles reads, as on Render (w6/431): past
// maxExactQuantiles, or the request's fan-out budget, they are all computed
// from one read of the latency buckets (bucketQuantiles).
func (s *Service) MetricsWithQuantiles(ctx context.Context, q MetricQuery) ([]QuantileSeries, error) {
	isLatency := q.Metric == MetricHTTPLatency
	// Non-latency, or latency with at most one requested quantile: one pass, no
	// added label — identical to calling Metrics directly. The raw Quantiles
	// list rides along so Metrics' checkQuantileRange (past authorization, as
	// ever) refuses an out-of-range entry instead of normalizeQuantiles
	// silently dropping it and answering the default percentile — the refusal
	// REST's parse gives the same input.
	quants := normalizeQuantiles(q.Quantiles)
	if isLatency && (len(quants) > maxExactQuantiles || len(quants)*q.reads > maxMetricsFanOut) {
		return s.bucketQuantiles(ctx, q, quants)
	}
	if !isLatency || len(quants) <= 1 {
		qq := q
		if len(quants) == 1 {
			// A listed percentile is asked for, so a listed 0 is the minimum.
			qq.Quantile, qq.QuantileSet = quants[0], true
		}
		series, err := s.Metrics(ctx, qq)
		if err != nil {
			return nil, err
		}
		echoed := 0.0
		if isLatency {
			echoed = qq.resolvedQuantile()
		}
		out := make([]QuantileSeries, 0, len(series))
		for _, ser := range series {
			out = append(out, QuantileSeries{MetricSeries: ser, Quantile: echoed, HasQuantile: isLatency})
		}
		return out, nil
	}
	// Latency, several quantiles: one Metrics read per percentile, each series
	// tagged so the overlaid p50/p90/p99 stay distinguishable on every surface.
	// The reads run at once, at most maxConcurrentQuantileReads of them, so
	// the overlay waits for its slowest percentile rather than for all of them
	// in turn (w22/m1176). The first failure fails the read.
	reads := make([][]MetricSeries, len(quants))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(maxConcurrentQuantileReads)
	for i, quant := range quants {
		g.Go(func() (err error) {
			qq := q
			qq.Quantile, qq.QuantileSet = quant, true
			reads[i], err = s.Metrics(gctx, qq)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	var out []QuantileSeries
	for i, quant := range quants {
		for _, ser := range reads[i] {
			out = append(out, QuantileSeries{MetricSeries: tagQuantile(ser, quant), Quantile: quant, HasQuantile: true})
		}
	}
	return out, nil
}

// bucketQuantiles answers q's percentiles, each tagged, from one read of its
// lines per latency bucket: the store does the same work for eleven
// percentiles as for ten thousand. Each is within the bound recordedQuantile
// documents, as every percentile of a recorded minute already is, where
// maxExactQuantiles or fewer are exact in the minutes Loki answers. Named
// services, it reads each in place of q.App and answers the percentiles of
// their lines together, with no resource label.
func (s *Service) bucketQuantiles(ctx context.Context, q MetricQuery, quants []float64, services ...string) ([]QuantileSeries, error) {
	read := q
	read.latencyBuckets = true
	var buckets []MetricSeries
	if len(services) == 0 {
		var err error
		if buckets, err = s.Metrics(ctx, read); err != nil {
			return nil, err
		}
	}
	for _, read.App = range services {
		series, err := s.Metrics(ctx, read)
		if err != nil {
			return nil, err
		}
		buckets = append(buckets, withoutResource(series)...)
	}
	groups, err := latencyGroups(buckets)
	if err != nil {
		return nil, err
	}
	points := 0
	for _, g := range groups {
		points += len(g.times)
	}
	// A breakdown's series are known only now.
	if err := q.checkAnswerPoints(points); err != nil {
		return nil, answerPointsError{err}
	}
	out := make([]QuantileSeries, 0, len(quants)*len(groups))
	for _, quant := range quants {
		series := make([]MetricSeries, 0, len(groups))
		for _, g := range groups {
			series = append(series, g.percentile(quant))
		}
		for _, ser := range series {
			out = append(out, QuantileSeries{MetricSeries: tagQuantile(ser, quant), Quantile: quant, HasQuantile: true})
		}
	}
	return out, nil
}

// maxConcurrentQuantileReads bounds the percentile reads one latency read runs
// at once: the dashboard's All overlay reads four (p50, p75, p90, p99).
const maxConcurrentQuantileReads = 4

// normalizeQuantiles keeps only valid percentiles (0 <= q <= 1, the range
// checkQuantileRange accepts: 0 is the minimum and 1 the maximum, w34-routine/547),
// drops duplicates, and sorts ascending — so "All" always reads p50/p90/p99 in
// a stable order regardless of how the caller listed them.
func normalizeQuantiles(qs []float64) []float64 {
	seen := make(map[float64]bool, len(qs))
	out := make([]float64, 0, len(qs))
	for _, q := range qs {
		// The negated range also drops NaN, which no map lookup dedups.
		if !(q >= 0 && q <= 1) || seen[q] {
			continue
		}
		seen[q] = true
		out = append(out, q)
	}
	sort.Float64s(out)
	return out
}

// tagQuantile returns a shallow copy of the series with a `quantile` label added
// (the MCP per-series echo, alongside the existing `resource`/`metric`
// labels) — copying the map so the source series is never mutated.
func tagQuantile(ser MetricSeries, quant float64) MetricSeries {
	labels := make(map[string]string, len(ser.Labels)+1)
	for k, v := range ser.Labels {
		labels[k] = v
	}
	labels["quantile"] = strconv.FormatFloat(quant, 'g', -1, 64)
	ser.Labels = labels
	return ser
}

// resourceMetric returns one series per replica (labels instance + resource) of
// CPU or memory usage: stepped history over the queried range when the ranged
// source (Prometheus) is wired, else a single current point (metrics-server
// snapshot). With Percentage set, each series carries that instance's own
// 0..100 percentages (see normalizeUsageToPercentage); callers must aggregate
// those normalized series (applyInstanceSelection) rather than dividing an
// aggregate by one limit. Without Percentage the series stay absolute, so the
// Total tab and unrelated request metrics keep their existing semantics.
func (s *Service) resourceMetric(ctx context.Context, q MetricQuery, app *appv1alpha1.App) ([]MetricSeries, error) {
	if s.ResourceMetricsRange != nil {
		return s.resourceMetricRange(ctx, q, app)
	}
	if s.ResourceMetrics == nil {
		return nil, core.ErrMetricsUnavailable
	}
	pods, err := s.OwnAppPods(ctx, app)
	if err != nil {
		return nil, err
	}
	// The snapshot source reads pod metrics from the App's per-tenant `<ws>`
	// namespace (ADR043), same as the ranged source in rangedResourceSeries —
	// the shared s.Namespace was emptied of pods by the migration.
	usage, err := s.ResourceMetrics(ctx, app.Namespace, app.Name)
	if err != nil {
		return nil, err
	}
	limits := podResourceLimits(pods, q.Metric) // by pod name
	shares := podPlanCPUShares(pods)

	unit := resourceUnit(q.Metric)
	if q.Percentage {
		unit = unitPercentage
	}
	nowStr := s.Now().UTC().Format(time.RFC3339)

	// The snapshot is a single current point per pod, so the current spec
	// limit is the trustworthy denominator for that same point — no history
	// to inherit. A pod with no (or zero) limit is omitted, never faked.
	limitAt := constantLimitAt(limits)

	// The metrics API selects the App's label, which its Job pods carry too: a
	// disk holder (w6/m559), a disk snapshot, a pre-deploy step. Only its
	// instances are series, as in every other read of them.
	own := make(map[string]bool, len(pods))
	for i := range pods {
		own[pods[i].Name] = true
	}
	out := make([]MetricSeries, 0, len(usage))
	for _, u := range usage {
		if !own[u.Pod] {
			continue
		}
		val := u.CPUCores
		if share, known := shares[u.Pod]; known {
			val = min(val*share, limits[u.Pod]) // as planCPUUsage
		}
		if q.Metric == MetricMemory {
			val = u.MemoryBytes
		}
		ts := u.Timestamp
		if ts == "" {
			ts = nowStr
		}
		ser := MetricSeries{
			Labels: map[string]string{"resource": q.App, "instance": u.Pod},
			Unit:   unit,
			Points: []MetricPoint{{Timestamp: ts, Value: val}},
		}
		if q.Percentage {
			// Normalize while labels still carry the raw pod name (the limit
			// map's key); projection to public instance ids happens after.
			norm := normalizeUsageToPercentage([]MetricSeries{ser}, limitAt)
			if len(norm) == 0 {
				continue
			}
			ser = norm[0]
		}
		out = append(out, ser)
	}
	projectInstanceLabels(q.App, out)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Labels["instance"] < out[j].Labels["instance"] })
	return out, nil
}

// timedValue is one stepped limit observation: the limit in force from ts on
// until the next observation.
type timedValue struct {
	ts    time.Time
	value float64
}

// limitTimelines indexes stepped limit series by raw pod name, each timeline
// sorted ascending — the join input for per-timestamp normalization.
func buildLimitTimelines(series []MetricSeries) map[string][]timedValue {
	out := make(map[string][]timedValue, len(series))
	for _, ser := range series {
		pod := ser.Labels["instance"]
		if pod == "" {
			continue
		}
		for _, p := range ser.Points {
			ts, err := time.Parse(time.RFC3339, p.Timestamp)
			if err != nil {
				continue // an undated denominator proves nothing; skip it
			}
			out[pod] = append(out[pod], timedValue{ts: ts, value: p.Value})
		}
	}
	for pod := range out {
		sort.Slice(out[pod], func(i, j int) bool { return out[pod][i].ts.Before(out[pod][j].ts) })
	}
	return out
}

// steppedLimitAt resolves the denominator for one usage sample: the limit
// observation in force at t (the timeline's last sample at or before t, the
// Prometheus step interpolation). Samples predating the limit history, pods
// with no timeline at all (deleted before limit retention, or a limit the
// source never observed), and zero limits all report untrustworthy — the
// caller omits those samples rather than borrowing another pod's limit or
// dividing by zero.
func steppedLimitAt(timelines map[string][]timedValue, pod string, t time.Time) (float64, bool) {
	tl := timelines[pod]
	// Binary search the last observation at or before t.
	lo, hi := 0, len(tl)
	for lo < hi {
		mid := (lo + hi) / 2
		if !tl[mid].ts.After(t) {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo == 0 {
		return 0, false
	}
	if v := tl[lo-1].value; v > 0 {
		return v, true
	}
	return 0, false
}

// constantLimitAt adapts a pod-name-keyed limit map (podResourceLimits) into
// the per-sample lookup normalizeUsageToPercentage takes: one constant
// denominator per pod, untrustworthy when missing or zero.
func constantLimitAt(limits map[string]float64) func(pod, ts string) (float64, bool) {
	return func(pod string, _ string) (float64, bool) {
		lim, ok := limits[pod]
		if !ok || lim <= 0 {
			return 0, false
		}
		return lim, true
	}
}

// normalizeUsageToPercentage converts absolute per-instance usage series into
// 0..100 percentages, each sample divided by its own instance's trustworthy
// limit at that sample's timestamp (looked up per point, so mixed-limit
// replicas normalize independently and a rollout never blends denominators).
// Points without a trustworthy denominator are dropped — never zero-filled,
// never borrowed from another timestamp or instance; a series left with no
// points is dropped entirely. limitAt receives the series' raw-pod instance
// label and the sample timestamp. The input order is preserved.
func normalizeUsageToPercentage(usage []MetricSeries, limitAt func(pod, ts string) (float64, bool)) []MetricSeries {
	out := make([]MetricSeries, 0, len(usage))
	for _, ser := range usage {
		pod := ser.Labels["instance"]
		points := make([]MetricPoint, 0, len(ser.Points))
		for _, p := range ser.Points {
			lim, ok := limitAt(pod, p.Timestamp)
			if !ok {
				continue
			}
			points = append(points, MetricPoint{Timestamp: p.Timestamp, Value: roundPercent(p.Value / lim * 100)})
		}
		if len(points) == 0 {
			continue
		}
		ser.Points = points
		ser.Unit = unitPercentage
		out = append(out, ser)
	}
	return out
}

// percentDigits is how many significant digits a percentage of a limit
// carries on every surface (w22/m1222/t001): "25.9", "3.46", "0.0123". The
// dashboard shows a percentage to one decimal place. A 12-hour read at 30 s
// of eight instances gzips to about 8 KB with them, and to about 20 KB with
// the 16 or 17 digits a division leaves, which from far away costs another
// round trip between Cloudflare and bex-api. Percentages are bex's own
// extension, so no Render value is changed by it.
const percentDigits = 3

// roundPercent rounds a percentage to percentDigits significant digits.
func roundPercent(v float64) float64 {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return v
	}
	rounded, err := strconv.ParseFloat(strconv.FormatFloat(v, 'g', percentDigits, 64), 64)
	if err != nil {
		return v
	}
	return rounded
}

// rangedResourceSeries funnels one resource-family metric through the ranged
// (Prometheus) source: it owns the MetricQuery→request mapping and the unit
// stamping, so the per-verb wrappers keep only their genuinely different
// fallbacks — the resource-family sibling of requestMetric's single funnel.
func (s *Service) rangedResourceSeries(ctx context.Context, q MetricQuery, app *appv1alpha1.App, metric, unit string) ([]MetricSeries, error) {
	series, err := s.ResourceMetricsRange(ctx, ResourceMetricsRangeRequest{
		// cAdvisor series carry the pod's namespace; under ADR043 that is the
		// App's per-tenant `<ws>` namespace, so resolve it from the app name rather
		// than pinning the shared namespace (which the migration emptied of pods).
		Namespace:    app.Namespace,
		App:          app.Name,
		NotBefore:    core.CreatedAt(app),
		ZeroWhenNone: !instancesNotCounted(app.Spec.Type),
		Free:         !core.PaidPlan(app.RunningTier()),
		Metric:       metric,
		Start:        q.Start,
		End:          q.End,
		Resolution:   q.Resolution,
	})
	if err != nil {
		return nil, err
	}
	for i := range series {
		series[i].SetLabel(LabelResource, q.App)
		series[i].Unit = unit
	}
	return series, nil
}

// resourceMetricRange serves cpu/memory from the ranged (Prometheus) source: one
// stepped series per replica over [Start, End]. Percentage mode normalizes
// each instance against its own trustworthy limit BEFORE any replica
// aggregation (applyInstanceSelection runs later in Metrics): with a limit
// history source wired, every sample joins the limit observed at that same
// timestamp, so a rollout mid-window keeps the old limit for old samples and
// the new limit for new ones; a sample with no trustworthy denominator
// (deleted pod, predated retention, zero limit) is omitted, never faked.
// Without a limit source the pods' current spec limits stand in (the only
// denominator available — production always wires both sources together).
//
// A percentage read sends its limit query with its usage query, not after it,
// so it waits for one Prometheus round trip instead of two (w22/m1222/t003).
// The usage read still decides: its error fails the read, and when it finds
// nothing the limit read's answer, error included, is dropped.
func (s *Service) resourceMetricRange(ctx context.Context, q MetricQuery, app *appv1alpha1.App) ([]MetricSeries, error) {
	unit := resourceUnit(q.Metric)
	var limits *pendingRead[func(pod, ts string) (float64, bool)]
	if q.Percentage {
		unit = unitPercentage
		limits = startRead(ctx, func(ctx context.Context) (func(pod, ts string) (float64, bool), error) {
			return s.percentageDenominators(ctx, q, app)
		})
		defer limits.abandon()
	}
	series, err := s.rangedResourceSeries(ctx, q, app, q.Metric, unit)
	if err != nil {
		return nil, err
	}
	if limits != nil && len(series) > 0 {
		limitAt, err := limits.wait()
		if err != nil {
			return nil, err
		}
		// Normalize while labels still carry the raw pod name (the limit
		// timelines' key); projection to public instance ids happens after.
		series = normalizeUsageToPercentage(series, limitAt)
	}
	projectInstanceLabels(q.App, series)
	sort.SliceStable(series, func(i, j int) bool { return series[i].Labels["instance"] < series[j].Labels["instance"] })
	return series, nil
}

// percentageDenominators resolves the per-sample denominator lookup for one
// ranged percentage read. With a limit history source wired it joins each
// usage timestamp against the limit observed then (step interpolation); the
// ranged request inherits the usage query's window so both histories cover the
// same range. A limit-source error surfaces — a half-joined percentage would
// be worse than none. Without a limit source the pods' current spec limits
// stand in for every sample (documented assumption in ADR010: the deployment
// that wires a ranged usage source without a limit source is a test/dev
// shape — production wires both from the same Prometheus).
func (s *Service) percentageDenominators(ctx context.Context, q MetricQuery, app *appv1alpha1.App) (func(pod, ts string) (float64, bool), error) {
	if s.ResourceLimitRange == nil {
		pods, err := s.OwnAppPods(ctx, app)
		if err != nil {
			return nil, err
		}
		limits := podResourceLimits(pods, q.Metric)
		return constantLimitAt(limits), nil
	}
	limits, err := s.ResourceLimitRange(ctx, ResourceLimitRangeRequest{
		Namespace:  app.Namespace,
		App:        app.Name,
		Metric:     q.Metric,
		Start:      q.Start,
		End:        q.End,
		Resolution: q.Resolution,
	})
	if err != nil {
		return nil, err
	}
	return steppedLimitLookup(limits), nil
}

// pendingRead is a read running in its own goroutine, started before the read
// it goes with so the two are in flight together.
type pendingRead[T any] struct {
	done   chan struct{}
	cancel context.CancelFunc
	val    T
	err    error
}

// startRead starts read with a context of its own, derived from ctx.
func startRead[T any](ctx context.Context, read func(context.Context) (T, error)) *pendingRead[T] {
	ctx, cancel := context.WithCancel(ctx)
	p := &pendingRead[T]{done: make(chan struct{}), cancel: cancel}
	go func() {
		defer close(p.done)
		p.val, p.err = read(ctx)
	}()
	return p
}

// wait returns the read's answer once it has one.
func (p *pendingRead[T]) wait() (T, error) {
	<-p.done
	return p.val, p.err
}

// abandon cancels the read if it is still running and waits for it to
// return, so no read outlives the request that started it. It is safe after
// wait.
func (p *pendingRead[T]) abandon() {
	p.cancel()
	<-p.done
}

// steppedLimitLookup adapts stepped limit series (raw pod names in the instance
// label) into the per-sample denominator callback normalizeUsageToPercentage
// takes, shared by service and datastore percentage normalization.
func steppedLimitLookup(limits []MetricSeries) func(pod, ts string) (float64, bool) {
	timelines := buildLimitTimelines(limits)
	return func(pod, ts string) (float64, bool) {
		t, err := time.Parse(time.RFC3339, ts)
		if err != nil {
			return 0, false
		}
		return steppedLimitAt(timelines, pod, t)
	}
}

// resourceLimitMetric returns one current series per replica of the pod's
// configured CPU/memory limit (from the pod spec, not metrics-server).
func (s *Service) resourceLimitMetric(ctx context.Context, q MetricQuery, app *appv1alpha1.App) ([]MetricSeries, error) {
	pods, err := s.OwnAppPods(ctx, app)
	if err != nil {
		return nil, err
	}
	baseMetric := MetricCPU
	if q.Metric == MetricMemoryLimit {
		baseMetric = MetricMemory
	}
	unit := resourceUnit(q.Metric)
	limits := podResourceLimits(pods, baseMetric)
	nowStr := s.Now().UTC().Format(time.RFC3339)

	out := make([]MetricSeries, 0, len(limits))
	for _, pod := range pods {
		lim, ok := limits[pod.Name]
		if !ok {
			continue
		}
		out = append(out, MetricSeries{
			Labels: map[string]string{"resource": q.App, "instance": pod.Name},
			Unit:   unit,
			Points: []MetricPoint{{Timestamp: nowStr, Value: lim}},
		})
	}
	projectInstanceLabels(q.App, out)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Labels["instance"] < out[j].Labels["instance"] })
	return out, nil
}

// autoscaleTargetMetric returns the App's configured autoscale target
// utilization (w1/m20, App.spec.autoscaling) as a single current-value point —
// a static config value, like cpu_limit/memory_limit, not a usage sample.
// Omitted when autoscaling is inactive on the running plan or service type,
// when it is disabled, or when the specific target isn't configured.
// Takes the App Metrics already fetched (not a second s.GetApp round-trip).
func autoscaleTargetMetric(app *appv1alpha1.App, q MetricQuery, now time.Time) []MetricSeries {
	as := app.Spec.Autoscaling
	if as == nil || !as.Enabled || !appv1alpha1.TypeSupportsScaling(app.Spec.Type) {
		return nil
	}
	if cap, _ := tiers.Compute.InstanceCap(app.RunningTier()); cap == 1 {
		return nil
	}
	target := as.TargetCPUPercent
	if q.Metric == MetricMemoryTarget {
		target = as.TargetMemoryPercent
	}
	if target == nil {
		return nil
	}
	return []MetricSeries{{
		Labels: map[string]string{"resource": q.App},
		Unit:   unitPercentage,
		Points: []MetricPoint{{Timestamp: now.UTC().Format(time.RFC3339), Value: float64(*target)}},
	}}
}

// instanceCountMetric returns the App's replica count: a stepped count-over-time
// series when the ranged (Prometheus) source is wired, else a single-series
// current count of the App's pods — the fallback needs no metrics source at all,
// so it works even on a cluster without metrics-server.
func (s *Service) instanceCountMetric(ctx context.Context, q MetricQuery, app *appv1alpha1.App) ([]MetricSeries, error) {
	if s.ResourceMetricsRange != nil {
		return s.rangedResourceSeries(ctx, q, app, MetricInstanceCount, unitCount)
	}
	pods, err := s.OwnAppPods(ctx, app)
	if err != nil {
		return nil, err
	}
	running := 0
	for i := range pods {
		if pods[i].Status.Phase != corev1.PodSucceeded && pods[i].Status.Phase != corev1.PodFailed {
			running++
		}
	}
	return []MetricSeries{{
		Labels: map[string]string{"resource": q.App},
		Unit:   unitCount,
		Points: []MetricPoint{{Timestamp: s.Now().UTC().Format(time.RFC3339), Value: float64(running)}},
	}}, nil
}

// instancesNotCounted reports whether Render's REST instance-count answers a
// service of type typ no series: a cron job, running or suspended, and a
// static site (read live 2026-12-27, w6/455). GraphQL answers them the pods
// that ran, with no 0 between them.
func instancesNotCounted(typ string) bool {
	return typ == appv1alpha1.TypeCronJob || typ == appv1alpha1.TypeStaticSite
}

// requestMetric delegates to the injected request-metrics source.
func (s *Service) requestMetric(ctx context.Context, q MetricQuery, app *appv1alpha1.App) ([]MetricSeries, error) {
	// A host/path filter is served from the request-log store (Loki) — Traefik's
	// Prometheus counters carry no per-request host/path axis (w5/m58). Metrics()
	// has already rejected host/path on any metric but the two request metrics, so
	// this branch only ever sees http_requests/http_latency.
	//
	// A per-host breakdown is served from there for the same reason, and never
	// falls back to the counter below: it has no host, so it would answer one
	// unlabelled series as if it were the breakdown. The lines per latency
	// bucket are there alone too: Traefik's histogram has buckets of its own.
	if q.readsLogAlone() || groupsByHost(q.GroupBy) {
		if s.RequestLogMetrics == nil {
			return nil, core.ErrLogStoreUnavailable
		}
		// w6/m131/t009: this guard covers "source unwired", not "source wired but
		// the access-log stream is not being produced" — the state that made a
		// host filter zero a real request graph while the unfiltered read showed
		// traffic. That second state is deliberately NOT represented here: it is
		// indistinguishable from a genuinely quiet host at this vantage point,
		// exactly as for the logs read (w6/m131/t002 — the reasoning is recorded
		// in docs/ADR018/logs.md's "Request / HTTP logs" row). A pipeline that has stopped
		// producing is caught out-of-band and loudly by the scheduled
		// request-logs-liveness probe, not by manufacturing an error here that a
		// quiet host would also trigger.
		if groupsByHost(q.GroupBy) {
			return s.hostBreakdown(ctx, q, app)
		}
		return s.readRequestSeries(ctx, s.RequestLogMetrics, q, app, nil)
	}
	// An unfiltered http_requests read prefers the request-log store too, for a
	// different reason: EXACTNESS (w4/m119). Traefik's Prometheus counter can
	// only be turned back into a per-bucket count with increase(), and
	// increase() extrapolates a partial-window counter — so 25 bursty requests
	// read back 27.8 in one query alignment and 6.67 in another (live
	// 2026-09-20), while the access log showed exactly 25. There is no
	// extrapolation-free counter-increase in PromQL; count_over_time on the
	// access-log lines is exact by construction, and it is the same data the
	// Logs tab shows, so the chart and the log finally reconcile — which is
	// what w4/m108 promised and could not deliver from a counter.
	//
	// http_latency reads there too, for COMPLETENESS (w4/605): Traefik
	// creates a router's histogram series on its first request and deletes it
	// when the router's backend leaves the config, so rate() never counts the
	// first request of a series, and a Free service's cold-start wake is always
	// one (its hibernated route points at the activator). Response Times then
	// hid the slowest request a user waited for, while the access log, the
	// same lines the Logs tab shows, has it. Bandwidth has no per-request line.
	//
	// A quiet service and a stopped log pipeline are indistinguishable from
	// here — the same limitation the host/path branch above already
	// dispositions, caught out of band by the scheduled request-logs-liveness
	// probe rather than by manufacturing an error a genuinely idle service
	// would also raise.
	if (q.Metric == MetricHTTPRequests || q.Metric == MetricHTTPLatency) && s.RequestLogMetrics != nil {
		series, err := s.readRequestSeries(ctx, s.RequestLogMetrics, q, app, nil)
		if err == nil {
			return series, nil
		}
		if q.plain != nil && q.GroupBy != "" && answerTooLarge(err) {
			return nil, err // a coarser breakdown is exact, the counter is not
		}
		// Loki is wired but did not answer. Fall back below to Traefik's counter or
		// histogram rather than blanking a chart that works today: that is the
		// behavior before w4/m119 (count) and w4/605 (latency), so the fallback
		// is never worse than what it replaces, while a 503 here would be
		// strictly worse. Unlike the host/path branch, Prometheus CAN answer.
		log.Printf("metrics: request-log %s for %s/%s failed: %v", q.Metric, app.Namespace, app.Name, err)
	}
	return s.counterRequestMetric(ctx, q, app)
}

// readsLogAlone reports whether nothing but the request log can answer q,
// whatever its breakdown: Traefik's counters have no host or path to filter
// by, and its histogram has buckets of its own.
func (q MetricQuery) readsLogAlone() bool {
	return len(q.Hosts) > 0 || len(q.Paths) > 0 || q.latencyBuckets
}

// counterRequestMetric reads q from Traefik's counters and histogram.
func (s *Service) counterRequestMetric(ctx context.Context, q MetricQuery, app *appv1alpha1.App) ([]MetricSeries, error) {
	// Traefik's counters and histogram count what the edge cache answered,
	// which Render leaves out of request metrics and the request log drops
	// (w1/m1201), and no label tells those requests apart: for a service that
	// caches, no answer is better than one that counts them.
	if app.RunsEdgeCache() && (q.Metric == MetricHTTPRequests || q.Metric == MetricHTTPLatency) {
		return nil, core.ErrLogStoreUnavailable
	}
	if s.RequestMetrics == nil {
		return nil, core.ErrMetricsUnavailable
	}
	// Every Prometheus request read selects the App's own routers
	// (requestCounters, w4/m113, w4/559), each one it had in the window.
	routers, err := s.routersSince(ctx, app, q.Start)
	if err != nil {
		// Unclassified on purpose (w5/112): the source is configured, so a
		// failed router lookup is an internal fault the adapters redact,
		// not METRICS_UNAVAILABLE. Fail closed: an empty router list would
		// read as a real zero.
		return nil, err
	}
	return s.readRequestSeries(ctx, s.RequestMetrics, q, app, routers)
}

// routersSince is every Traefik router name app's traffic since since was
// counted under: its Ingresses' current names (TraefikRouterNames) and each
// one RouterHistory recorded as still carried at or after since (w6/m869). A
// router name carries its host, so without the history a removed custom
// domain's or disabled subdomain's traffic left the charts and the
// month-to-date figure while the bill kept it, and with no name left the
// WebSocket bytes went too (egressquery.App). Reading a name for a window it
// never served adds nothing: its counter holds only its own host's traffic.
func (s *Service) routersSince(ctx context.Context, app *appv1alpha1.App, since time.Time) ([]string, error) {
	routers, err := s.TraefikRouterNames(ctx, app)
	if err != nil {
		return nil, err
	}
	return egressquery.RoutersSince(ctx, s.RouterHistory, app.Labels[core.LabelAppID], routers, since)
}

// readRequestSeries issues one request-metric read against the chosen backend
// (Prometheus for the unfiltered path, Loki for a host/path-filtered one) and
// restores the caller-facing resource identity + unit on every returned series —
// the post-processing both backends share.
func (s *Service) readRequestSeries(ctx context.Context, source RequestMetricsSource, q MetricQuery, app *appv1alpha1.App, routers []string) ([]MetricSeries, error) {
	series, err := source(ctx, RequestMetricsRequest{
		// The App CR is in hand — its namespace is the per-tenant `<ws>` namespace
		// under ADR043; use it directly rather than the shared s.Namespace.
		Namespace:       app.Namespace,
		App:             app.Name,
		AppID:           appResourceID(app, q.App),
		Direct:          app.Spec.Type != appv1alpha1.TypeStaticSite,
		Routers:         routers,
		Metric:          q.Metric,
		BandwidthSource: q.BandwidthSource,
		Start:           q.Start,
		End:             q.End,
		Resolution:      q.Resolution,
		Quantile:        q.Quantile,
		LatencyBuckets:  q.latencyBuckets,
		StatusCodes:     q.StatusCodes,
		GroupBy:         q.GroupBy,
		HostLines:       q.hostLines(),
		Hosts:           q.Hosts,
		Paths:           q.Paths,
	})
	if err != nil {
		return nil, err
	}
	unit := requestUnit(q.Metric)
	for i := range series {
		// Aggregation commonly removes every selector label. Restore the
		// caller-facing resource identity here: operational selectors use the
		// resolved App name, but multi-resource REST/GraphQL/MCP responses must
		// remain attributable to the public id or name the caller requested.
		series[i].SetLabel(LabelResource, q.App)
		if series[i].Unit == "" {
			series[i].Unit = unit
		}
	}
	return series, nil
}

// resourceUnit maps a resource metric to its absolute unit — the resource sibling
// of requestUnit. Percentage mode overrides it at the call sites.
func resourceUnit(metric string) string {
	switch metric {
	case MetricMemory, MetricMemoryLimit, MetricMemoryRSS, MetricMemoryCache:
		return unitBytes
	case MetricInstanceCount:
		return unitCount
	}
	return unitCores
}

func requestUnit(metric string) string {
	switch metric {
	case MetricHTTPLatency:
		return unitSeconds
	case MetricBandwidth:
		return unitBytes // per-bucket bytes after w4/m108 (Increase), not B/s
	default: // http_requests — per-bucket count (Increase / count_over_time)
		return unitCount
	}
}

// podResourceLimits reads each pod's CPU (cores) or memory (bytes) limit, summed
// across containers, keyed by pod name. A pod with no limit is absent. The
// CPU limit is the plan's figure, which is the container's request: its own
// limit may be higher (planCPUUsage).
func podResourceLimits(pods []corev1.Pod, metric string) map[string]float64 {
	out := map[string]float64{}
	for i := range pods {
		var total float64
		var found bool
		if metric == MetricMemory {
			total, found = podResource(&pods[i], corev1.ResourceMemory, podLimits)
		} else {
			total, found = podResource(&pods[i], corev1.ResourceCPU, podRequests)
		}
		if found {
			out[pods[i].Name] = total
		}
	}
	return out
}

// podPlanCPUShares is the plan's share of each pod's CPU limit (planCPUUsage),
// read from the pod specs, by pod name.
func podPlanCPUShares(pods []corev1.Pod) map[string]float64 {
	out := map[string]float64{}
	for i := range pods {
		request, _ := podResource(&pods[i], corev1.ResourceCPU, podRequests)
		if limit, _ := podResource(&pods[i], corev1.ResourceCPU, podLimits); request > 0 && limit > 0 {
			out[pods[i].Name] = request / limit
		}
	}
	return out
}

func podRequests(r corev1.ResourceRequirements) corev1.ResourceList { return r.Requests }
func podLimits(r corev1.ResourceRequirements) corev1.ResourceList   { return r.Limits }

// podResource sums one resource over pod's containers, and reports whether any
// names it. The edge-cache sidecar's resources are the platform's, never
// counted against the plan (w5/m151), as the Prometheus queries leave it out
// too (w3/m487).
func podResource(pod *corev1.Pod, name corev1.ResourceName, of func(corev1.ResourceRequirements) corev1.ResourceList) (total float64, found bool) {
	for _, ctr := range pod.Spec.Containers {
		if v, has := of(ctr.Resources)[name]; has && ctr.Name != appv1alpha1.EdgeCacheContainer {
			total += v.AsApproximateFloat64()
			found = true
		}
	}
	return total, found
}

// --- monthToDateBandwidth (Render's dashboard GraphQL, captured live) ---

// MonthToDateBandwidth is bex's answer to Render's monthToDateBandwidth query —
// a cumulative bandwidth figure for the current calendar month. HTTP, direct
// public (Render's NAT-shaped category), and WebSocket bytes are all real.
type MonthToDateBandwidth struct {
	EgressBandwidthMB            float64
	HTTPEgressBandwidthMB        float64
	NATEgressBandwidthMB         float64
	PrivateLinkEgressBandwidthMB float64
	WebsocketEgressBandwidthMB   float64
	// DegradedSources names the egress sources whose health product failed
	// inside the month window (bex extension; empty = fully healthy). The
	// figures above still include whatever those sources recorded.
	DegradedSources []string
}

// MonthToDateBandwidth returns a service's, Postgres's or Key Value's
// month-to-date bandwidth usage. The query is real (increase() over the
// elapsed month); a short-retention Prometheus just under-counts (see
// ADR010-observability.md). A datastore's egress is all Service-Initiated
// (NAT), as its traffic-type split is (trafficSourceSeries).
func (s *Service) MonthToDateBandwidth(ctx context.Context, resource string) (MonthToDateBandwidth, error) {
	now := s.Now().UTC()
	monthStart := store.MonthStartUTC(now)
	target, err := s.egressTarget(ctx, resource, monthStart)
	if err != nil {
		return MonthToDateBandwidth{}, err
	}
	if s.MonthToDateBandwidthSource == nil {
		return MonthToDateBandwidth{}, core.ErrMetricsUnavailable
	}
	// An earlier App of the same name shares its router names (w8/m124).
	if created := target.notBefore.UTC(); monthStart.Before(created) && created.Before(now) {
		monthStart = created
	}
	bytesByCategory, degraded, err := s.MonthToDateBandwidthSource(ctx, target.specs, monthStart, now)
	if err != nil {
		return MonthToDateBandwidth{}, err
	}
	if bytesByCategory, err = s.withoutAttackHours(ctx, target, monthStart, now, bytesByCategory); err != nil {
		return MonthToDateBandwidth{}, err
	}
	const bytesPerMiB = 1 << 20
	httpMB := bytesByCategory.HTTP / bytesPerMiB
	natMB := bytesByCategory.NAT / bytesPerMiB
	wsMB := bytesByCategory.WebSocket / bytesPerMiB
	return MonthToDateBandwidth{
		EgressBandwidthMB:          httpMB + natMB + wsMB,
		HTTPEgressBandwidthMB:      httpMB,
		NATEgressBandwidthMB:       natMB,
		WebsocketEgressBandwidthMB: wsMB,
		DegradedSources:            degraded,
	}, nil
}

// egressTarget is what a resource's billed egress is read by: its egress
// specs, the id usage rows and attack windows name it by, its workspace, and
// the earliest instant its counters can be its own.
type egressTarget struct {
	specs       []egressquery.Spec
	resourceID  string
	workspaceID string
	notBefore   time.Time
}

// egressTarget authorizes resource as a reader of its activity and resolves
// its egress specs since since: a service's routers (each one it had since
// then, routersSince), WebSocket and direct sources, or a Postgres's or Key
// Value's public proxy, the source billing meters (w6/m868).
// A datastore's proxy counter is read whether or not it is public now: it
// counts only what the proxy served, so a store that was never public reads 0,
// as billing records it. A read replica's specs read its own egress, which
// bills under its Postgres's usage rows, so the Postgres's attack windows
// take their hours off it too (w6/261).
func (s *Service) egressTarget(ctx context.Context, resource string, since time.Time) (egressTarget, error) {
	if core.IsDatastoreResource(resource) {
		var obj client.Object
		kind := datastoreKindFor(resource)
		// metered is the id the proxy counts the egress under.
		var metered string
		if kind == DatastoreKeyValue {
			kv, err := s.AuthorizeKeyValue(ctx, core.RelCanViewActivity, resource)
			if err != nil {
				return egressTarget{}, err
			}
			obj, metered = kv, kv.Name
		} else {
			db, err := s.AuthorizeDatabase(ctx, core.RelCanViewActivity, postgresName(resource))
			if err != nil {
				return egressTarget{}, err
			}
			pg, err := postgresTargetOf(db, resource)
			if err != nil {
				return egressTarget{}, err
			}
			obj, metered = db, pg.id
		}
		if err := core.NotFoundIfDeleting(obj); err != nil {
			return egressTarget{}, err
		}
		return egressTarget{
			specs:       egressquery.Datastore(metered, egressKindOf(kind), true),
			resourceID:  obj.GetName(),
			workspaceID: obj.GetLabels()[core.LabelTenant],
		}, nil
	}
	app, err := s.AuthorizeApp(ctx, core.RelCanViewActivity, resource)
	if err != nil {
		return egressTarget{}, err
	}
	routers, err := s.routersSince(ctx, app, since)
	if err != nil {
		return egressTarget{}, err // unclassified on purpose: see requestMetric (w5/112)
	}
	resourceID := appResourceID(app, resource)
	return egressTarget{
		specs:       egressquery.App(resourceID, routers, app.Spec.Type != appv1alpha1.TypeStaticSite),
		resourceID:  resourceID,
		workspaceID: app.Labels[core.LabelTenant],
		notBefore:   core.CreatedAt(app),
	}, nil
}

// withoutAttackHours takes the hours of [since, now) a live attack window
// covers out of served, so the footer reports the bandwidth that bills
// (w4/m709, ADR023 § Bandwidth served to a DDoS attack is not billed). Each
// span of whole hours is read with the same source, so what comes off is
// exactly what those hours added. The bandwidth chart is not touched: it
// keeps showing the traffic as served.
func (s *Service) withoutAttackHours(ctx context.Context, target egressTarget, since, now time.Time, served BandwidthBytes) (BandwidthBytes, error) {
	if s.AttackWindows == nil || target.workspaceID == "" {
		return served, nil
	}
	windows, err := s.AttackWindows.EgressAttackWindowsOverlapping(ctx, target.workspaceID, target.resourceID, since, now)
	if err != nil {
		return BandwidthBytes{}, fmt.Errorf("attack windows: %w", err)
	}
	for _, span := range store.EgressAttackHourSpans(windows, since, now) {
		attack, _, err := s.MonthToDateBandwidthSource(ctx, target.specs, span.Start, span.End)
		if err != nil {
			return BandwidthBytes{}, err
		}
		served.HTTP = max(served.HTTP-attack.HTTP, 0)
		served.NAT = max(served.NAT-attack.NAT, 0)
		served.WebSocket = max(served.WebSocket-attack.WebSocket, 0)
	}
	return served, nil
}

func appResourceID(app *appv1alpha1.App, fallback string) string {
	if app != nil && app.Labels[core.LabelAppID] != "" {
		return app.Labels[core.LabelAppID]
	}
	return fallback
}

// --- metricsFilters (Status Code/Host/Instance filter-dropdown population) ---

// MetricsFiltersQuery asks which values are available for a set of output filter
// fields across one or more resources over [Start, End] (default now-1h..now,
// clamped to plan retention), with optional Hosts/StatusCodes cross-filters.
type MetricsFiltersQuery struct {
	App         string
	Resources   []string
	Start, End  time.Time
	Hosts       []string
	StatusCodes []string
	// Instances narrows the INSTANCE values to the instances named, in any
	// form ids.MatchServiceInstance takes (Render's filters/application
	// `instance`, read live 2026-12-22, w6/336).
	Instances     []string
	OutputFilters []string
	// blankHosts counts the blank `host` values REST's filters/http names, as
	// MetricQuery.blankHosts does (read live 2026-12-31, w6/527), and
	// statusCodeMatchesNone marks its statusCode as MetricQuery's does
	// (w6/539).
	blankHosts            int
	statusCodeMatchesNone bool
	// datastoresAnswerNoHTTP marks REST's filters/http, which answers a
	// Postgres or Key Value no status code and no host, as Render's does (read
	// live 2026-12-27, w6/455). GraphQL refuses the HTTP fields of one.
	datastoresAnswerNoHTTP bool
}

// MetricsFilterValues is one {field, values} entry of a MetricsFilters result.
type MetricsFilterValues struct {
	Field  string
	Values []string
}

// maxMetricsOutputFilters bounds the GraphQL dropdown-discovery fan-out. A
// legitimate query names only Render's small filter vocabulary; eight leaves
// room for extensions while preventing repeated Kubernetes/Prometheus scans.
const maxMetricsOutputFilters = 8

type filterTarget struct {
	kind       string // "" for App service; DatastoreDatabase | DatastoreKeyValue
	namespace  string
	name       string // CR metadata.name, or a Postgres's CNPG cluster (Prometheus/Loki/K8s selector identity)
	resourceID string // canonical public ID (srv-/dpg-/red-, or fallback)
	tenant     string
	notBefore  time.Time
	app        *appv1alpha1.App
}

// normalizeFilterWindow fills a filter-discovery verb's open bounds
// (defaultWindow) and validates the resulting range.
func (s *Service) normalizeFilterWindow(start, end time.Time) (time.Time, time.Time, error) {
	start, end = defaultWindow(s.Now(), start, end)
	if err := core.ValidateQueryRange(start, end); err != nil {
		return time.Time{}, time.Time{}, err
	}
	return start, end, nil
}

// filterResourceWindow clamps [start, end] against notBefore (App creation)
// and the workspace plan's metrics retention floor. kept is false when the
// requested window ends before creation or falls wholly before retention.
func (s *Service) filterResourceWindow(ctx context.Context, tenant string, notBefore, start, end time.Time) (time.Time, bool, error) {
	if !notBefore.IsZero() {
		if notBefore.After(end) {
			return time.Time{}, false, nil
		}
		if notBefore.After(start) {
			start = notBefore
		}
	}
	return s.withinRetention(ctx, tenant, start, end, 0)
}

// MetricsFilters resolves available values for each requested output filter
// across one or more authorized resources over [Start, End] (w34/m588):
//   - RESOURCE: canonical public IDs of the resolved resources.
//   - INSTANCE: deduplicated union of Prometheus cAdvisor pods observed during
//     [Start, End] and live pods (services excluding static sites, plus
//     Key Value datastores; a Postgres lists none).
//   - STATUS_CODE / HOST: observed HTTP status codes and hosts over [Start, End],
//     with host/statusCode cross-filtering via Loki (503 when cross-filtering
//     with Loki unwired; unfiltered statusCode still works on Prometheus-only
//     servers with honest [] for HOST). Below Pro there is no HOST, and a host
//     filter keeps no status code either (requestFiltersInPlan, w6/527).
func (s *Service) MetricsFilters(ctx context.Context, q MetricsFiltersQuery) ([]MetricsFilterValues, error) {
	resources := savedsearch.NonBlank(q.Resources)
	if len(resources) == 0 && strings.TrimSpace(q.App) != "" {
		resources = []string{q.App}
	}
	if len(resources) == 0 {
		// Authorize before rejecting an empty selection so the reflection
		// authz sweep observes ErrForbidden on a denied caller.
		if err := s.Authorize(ctx, core.RelCanViewActivity); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: at least one resource is required", core.ErrBadRequest)
	}
	if err := checkFanOut(len(resources), 1); err != nil {
		return nil, err
	}

	targets, err := s.authorizeFilterTargets(ctx, resources)
	if err != nil {
		return nil, err
	}
	// Render judges an instance id before the window (w6/336).
	if err := checkInstanceIDs(q.Instances, append(targetResourceIDs(targets), resources...)); err != nil {
		return nil, err
	}
	if q.Start, err = s.capStart(q.Start, q.End); err != nil {
		return nil, err
	}
	needsStatusCode, needsHost, err := checkOutputFilters(q.OutputFilters)
	if err != nil {
		return nil, err
	}
	statusCodes, err := normalizeStatusCodeFilters(q.StatusCodes)
	if err != nil {
		return nil, err
	}
	hosts, err := normalizeHostFilters(q.Hosts)
	if err != nil {
		return nil, err
	}
	hasCrossFilter := len(hosts) > 0 || len(statusCodes) > 0
	needsHTTP := needsStatusCode || needsHost
	services := core.Filter(targets, func(t filterTarget) bool { return t.kind == "" })
	if (needsHTTP || hasCrossFilter) && !q.datastoresAnswerNoHTTP {
		for _, t := range targets {
			if t.kind != "" {
				return nil, fmt.Errorf("%w: HTTP filters apply to services, not %s %s",
					core.ErrBadRequest, datastoreNoun(t.kind), t.resourceID)
			}
		}
	}

	q.Start, q.End, err = s.normalizeFilterWindow(q.Start, q.End)
	if err != nil {
		return nil, err
	}
	if err := s.checkInstanceResources(ctx, q.Instances, targetResourceIDs(targets), targetWorkspaces(targets)...); err != nil {
		return nil, err
	}
	if err := checkInstanceBytes(q.Instances); err != nil {
		return nil, err
	}

	// Precompute HTTP filter values once when STATUS_CODE or HOST is requested
	// so requesting both in one call performs a single Loki scan per resource.
	var httpCodes, httpHosts []string
	if needsHTTP {
		q.Hosts, q.StatusCodes = hosts, statusCodes
		httpCodes, httpHosts, err = s.discoverHTTPFilterValues(ctx, services, q, needsStatusCode, needsHost)
		if err != nil {
			return nil, err
		}
	}

	out := make([]MetricsFilterValues, 0, len(q.OutputFilters))
	for _, field := range q.OutputFilters {
		switch field {
		case filterFieldResource:
			out = append(out, MetricsFilterValues{Field: field, Values: targetResourceIDs(targets)})
		case filterFieldInstance:
			instances, err := s.discoverInstanceFilterValues(ctx, targets, q.Start, q.End, q.Instances)
			if err != nil {
				return nil, err
			}
			out = append(out, MetricsFilterValues{Field: field, Values: instances})
		case filterFieldStatusCode:
			out = append(out, MetricsFilterValues{Field: field, Values: httpCodes})
		case filterFieldHost:
			out = append(out, MetricsFilterValues{Field: field, Values: httpHosts})
		default: // BUILD, PATH — path suggestions live on PathFilterSuggestions
			out = append(out, MetricsFilterValues{Field: field, Values: []string{}})
		}
	}
	return out, nil
}

// checkOutputFilters refuses more than maxMetricsOutputFilters output fields
// or one named twice, and reports whether the HTTP fields are among them.
func checkOutputFilters(fields []string) (needsStatusCode, needsHost bool, err error) {
	if len(fields) > maxMetricsOutputFilters {
		return false, false, fmt.Errorf("%w: outputFilters accepts at most %d entries", core.ErrBadRequest, maxMetricsOutputFilters)
	}
	seen := make(map[string]struct{}, len(fields))
	for i, field := range fields {
		if _, ok := seen[field]; ok {
			return false, false, core.BadEntry("outputFilters", i, "repeats an earlier entry")
		}
		seen[field] = struct{}{}
		switch field {
		case filterFieldStatusCode:
			needsStatusCode = true
		case filterFieldHost:
			needsHost = true
		}
	}
	return needsStatusCode, needsHost, nil
}

// authorizeFilterTargets authorizes the caller on each resource a filter
// discovery reads, each once, whatever regions they name (w10/m1020).
func (s *Service) authorizeFilterTargets(ctx context.Context, resources []string) ([]filterTarget, error) {
	targets := make([]filterTarget, 0, len(resources))
	seen := make(map[string]struct{}, len(resources))
	for _, raw := range resources {
		t, err := s.authorizeFilterTarget(ctx, raw)
		if err != nil {
			return nil, namedNotFound(raw, err)
		}
		key := t.kind + ":" + t.namespace + "/" + t.name
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		targets = append(targets, t)
	}
	return targets, nil
}

// authorizeFilterTarget authorizes the caller on the resource raw names and
// answers it as a filter discovery reads it.
func (s *Service) authorizeFilterTarget(ctx context.Context, raw string) (filterTarget, error) {
	if !core.IsDatastoreResource(raw) {
		app, err := s.AuthorizeApp(ctx, core.RelCanViewActivity, raw)
		if err != nil {
			return filterTarget{}, err
		}
		return filterTarget{
			namespace: app.Namespace, name: app.Name,
			resourceID: appResourceID(app, raw),
			tenant:     app.Labels[core.LabelTenant],
			notBefore:  core.CreatedAt(app),
			app:        app,
		}, nil
	}
	if datastoreKindFor(raw) != DatastoreDatabase {
		kv, err := s.AuthorizeKeyValue(ctx, core.RelCanViewActivity, raw)
		if err != nil {
			return filterTarget{}, err
		}
		if err := core.NotFoundIfDeleting(kv); err != nil {
			return filterTarget{}, err
		}
		return filterTarget{
			kind: DatastoreKeyValue, namespace: kv.Namespace, name: kv.Name,
			resourceID: kv.Name, tenant: kv.Labels[core.LabelTenant],
		}, nil
	}
	db, err := s.AuthorizeDatabase(ctx, core.RelCanViewActivity, postgresName(raw))
	if err != nil {
		return filterTarget{}, err
	}
	pg, err := postgresTargetOf(db, raw)
	if err != nil {
		return filterTarget{}, err
	}
	// name is the CNPG cluster it reads, the Postgres's own or the read
	// replica's (w6/m871), so a Postgres and its replica stay two targets.
	return filterTarget{
		kind: DatastoreDatabase, namespace: db.Namespace, name: pg.cluster,
		resourceID: pg.id, tenant: db.Labels[core.LabelTenant],
	}, nil
}

// targetResourceIDs is the public id of each target.
func targetResourceIDs(targets []filterTarget) []string {
	out := make([]string, len(targets))
	for i, t := range targets {
		out[i] = t.resourceID
	}
	return out
}

// targetWorkspaces is the workspace that holds each target.
func targetWorkspaces(targets []filterTarget) []string {
	out := make([]string, len(targets))
	for i, t := range targets {
		out[i] = t.tenant
	}
	return out
}

// checkInstanceResources answers Render's 404 for an instance whose resource
// the read does not name and the caller cannot read: Render looks up the
// resource each instance id names after the window, on filters/application
// and on cpu and memory (w6/336, w6/342). An instance of a resource the caller
// can read but the read does not name keeps nothing. Once every id's resource
// is found, one of another workspace than workspaces, which hold the resources
// or the project the read names, is refused as resources of two workspaces are
// (errResourcesOfTwoWorkspaces, read live 2026-12-27, w6/429), and then one of
// a Postgres, named or found (checkNoPostgresInstance, w6/371).
func (s *Service) checkInstanceResources(ctx context.Context, instances, named []string, workspaces ...string) error {
	checked := map[string]bool{}
	for _, id := range instances {
		resource, ok := instanceIDResource(id, named)
		if !ok || slices.Contains(named, resource) || checked[resource] {
			continue
		}
		checked[resource] = true
		// A name of other characters is no resource's, so it is not looked up.
		if !core.IDCharacters.MatchString(resource) {
			return core.ErrNotFound
		}
		target, err := s.authorizeFilterTarget(ctx, resource)
		if err != nil {
			if errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrBadRequest) {
				return core.NotFoundSentence("not found: " + resource)
			}
			return err
		}
		workspaces = append(workspaces, target.tenant)
	}
	if _, err := oneWorkspace(workspaces, errResourcesOfTwoWorkspaces); err != nil {
		return err
	}
	return checkNoPostgresInstance(instances)
}

// discoverInstanceFilterValues lists the instances of targets over [start,
// end], or of them only those selectors name (ids.ResolveInstanceSelectors).
func (s *Service) discoverInstanceFilterValues(ctx context.Context, targets []filterTarget, start, end time.Time, selectors []string) ([]string, error) {
	found := map[string]struct{}{}
	for _, t := range targets {
		// One resource's instances are named together, so two whose
		// 5-character ids collide stay apart (w4/m736).
		var pods []string
		var live []ids.InstanceCandidate
		clampedStart, kept, err := s.filterResourceWindow(ctx, t.tenant, t.notBefore, start, end)
		if err != nil {
			return nil, err
		}
		if !kept {
			continue
		}
		switch t.kind {
		case "":
			// A static site has no pods, so this list is honestly empty — the
			// w5/m48 type-gating already drops the instance UI for it. Do not
			// "fix" that by inventing a router-derived instance (w4/m113).
			if t.app.Spec.Type == appv1alpha1.TypeStaticSite {
				continue
			}
			appPods, err := s.OwnAppPods(ctx, t.app)
			if err != nil {
				return nil, err
			}
			for _, p := range appPods {
				pods = append(pods, p.Name)
				live = append(live, ids.InstanceCandidate{Name: p.Name, UID: string(p.UID)})
			}
		case DatastoreDatabase:
			// A Postgres's series name no instance, so it lists none, as
			// Render's filters/application answers [] for one (read live
			// 2026-12-22 and 2026-12-24, w6/336, w6/371).
			continue
		case DatastoreKeyValue:
			kvPods, err := s.KeyValuePods(ctx, t.namespace, t.name)
			if err != nil {
				return nil, err
			}
			pods = appendMatchingInstancePods(pods, kvPods, instancePods(t.name))
		}
		if s.InstanceFilterValuesSource != nil {
			promPods, err := s.InstanceFilterValuesSource(ctx, InstanceFilterValuesRequest{
				Kind:      t.kind,
				Namespace: t.namespace,
				Resource:  t.name,
				Start:     clampedStart,
				End:       end,
			})
			if err != nil {
				return nil, err
			}
			pods = append(pods, promPods...)
		}
		named := ids.ServiceInstanceIDs(t.resourceID, pods)
		if len(selectors) > 0 {
			kept := map[string]string{}
			for _, pod := range ids.ResolveInstanceSelectors(selectors, t.resourceID, instanceCandidates(live, pods)) {
				kept[pod] = named[pod]
			}
			named = kept
		}
		for _, id := range named {
			found[id] = struct{}{}
		}
	}
	return sortedStringSet(found), nil
}

func appendMatchingInstancePods(out []string, pods []corev1.Pod, pattern string) []string {
	re := regexp.MustCompile("^" + pattern + "$")
	for _, p := range pods {
		if p.Name != "" && re.MatchString(p.Name) {
			out = append(out, p.Name)
		}
	}
	return out
}

// discoverHTTPFilterValues is the status codes and hosts of the requests to
// targets that q, its window and filters normalized, keeps, as the workspace's
// plan answers them.
func (s *Service) discoverHTTPFilterValues(ctx context.Context, targets []filterTarget, q MetricsFiltersQuery, needsStatusCode, needsHost bool) ([]string, []string, error) {
	workspace, err := oneWorkspace(targetWorkspaces(targets), errResourcesOfTwoWorkspaces)
	if err != nil {
		return nil, nil, err
	}
	// To the plan, a list of hosts is a breakdown by host.
	requests := MetricQuery{Hosts: q.Hosts, blankHosts: q.blankHosts, restAnswer: true}
	if needsHost {
		requests.GroupBy = groupByHost
	}
	requests, none, err := s.requestFiltersInPlan(ctx, workspace, requests)
	if err != nil || none || q.statusCodeMatchesNone {
		return []string{}, []string{}, err
	}
	needsHost = groupsByHost(requests.GroupBy)
	hasCrossFilter := len(requests.Hosts) > 0 || len(q.StatusCodes) > 0
	if hasCrossFilter && s.HTTPFilterValuesSource == nil {
		return nil, nil, core.ErrLogStoreUnavailable
	}
	useLoki := s.HTTPFilterValuesSource != nil && (hasCrossFilter || needsHost || (needsStatusCode && s.MetricsFilterValuesSource == nil))
	useProm := !hasCrossFilter && needsStatusCode && s.MetricsFilterValuesSource != nil

	codeSet := map[string]struct{}{}
	hostSet := map[string]struct{}{}
	for _, t := range targets {
		clampedStart, kept, err := s.filterResourceWindow(ctx, t.tenant, t.notBefore, q.Start, q.End)
		if err != nil {
			return nil, nil, err
		}
		if !kept {
			continue
		}
		if useProm {
			// t.app.Namespace is the App's per-tenant `<ws>` namespace (ADR043),
			// where its series live — never the shared s.Namespace.
			routers, err := s.routersSince(ctx, t.app, clampedStart)
			if err != nil {
				return nil, nil, err // unclassified on purpose: see requestMetric (w5/112)
			}
			vals, err := s.MetricsFilterValuesSource(ctx, MetricsFilterValuesRequest{
				Namespace: t.namespace,
				App:       t.name,
				Routers:   routers,
				Label:     "code",
				Since:     clampedStart,
				End:       q.End,
			})
			if err != nil {
				return nil, nil, err
			}
			for _, v := range s.ownStatusCodes(ctx, vals, HTTPFilterValuesRequest{
				Namespace: t.namespace, App: t.name, Start: clampedStart, End: q.End, Limit: lokiHTTPFilterValuesLimit,
			}) {
				if v != "" {
					codeSet[v] = struct{}{}
				}
			}
		}
		if useLoki {
			got, err := s.HTTPFilterValuesSource(ctx, HTTPFilterValuesRequest{
				Namespace:   t.namespace,
				App:         t.name,
				Start:       clampedStart,
				End:         q.End,
				Hosts:       requests.Hosts,
				StatusCodes: q.StatusCodes,
				Limit:       lokiHTTPFilterValuesLimit,
			})
			if err != nil {
				return nil, nil, err
			}
			for _, v := range got.StatusCodes {
				if v != "" {
					codeSet[v] = struct{}{}
				}
			}
			for _, v := range got.Hosts {
				if v != "" && needsHost {
					hostSet[v] = struct{}{}
				}
			}
		}
	}
	return sortedStringSet(codeSet), sortedStringSet(hostSet), nil
}

func sortedStringSet(set map[string]struct{}) []string {
	if len(set) == 0 {
		return []string{}
	}
	return slices.Sorted(maps.Keys(set))
}

// Bounds on host/path filter patterns so a caller cannot send unbounded lists
// or pathological wildcard regexes to Loki's RE2 engine (w34/m587).
const (
	maxHostFilters    = 64
	maxHostPatternLen = 512
	maxPathFilters    = 64
	maxPathPatternLen = 512
	maxPathWildcards  = 8
)

func normalizeStringFilters(name string, values []string, maxCount, maxLen int) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	if len(values) > maxCount {
		return nil, fmt.Errorf("%w: at most %d %s values per request", core.ErrBadRequest, maxCount, name)
	}
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, v := range values {
		if v == "" {
			continue
		}
		if len(v) > maxLen {
			return nil, fmt.Errorf("%w: %s filter exceeds %d bytes", core.ErrBadRequest, name, maxLen)
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func normalizeHostFilters(hosts []string) ([]string, error) {
	return normalizeStringFilters("host", hosts, maxHostFilters, maxHostPatternLen)
}

func normalizePathFilters(paths []string) ([]string, error) {
	out, err := normalizeStringFilters("path", paths, maxPathFilters, maxPathPatternLen)
	if err != nil {
		return nil, err
	}
	for _, p := range out {
		if strings.Count(p, "*") > maxPathWildcards {
			return nil, fmt.Errorf("%w: path filter accepts at most %d wildcards", core.ErrBadRequest, maxPathWildcards)
		}
	}
	return out, nil
}

// PathFilterSuggestions derives distinct HTTP path filter suggestions for one
// or more authorized services from the most recent 5,000 matching Traefik
// access-log lines in Loki within each workspace plan's metrics retention
// floor (w34/m587), none below Pro (requestFiltersInPlan, w6/527). Shared by
// REST GET /v1/metrics/filters/path and GraphQL metricsPathFilterSuggestions so
// authz, bounds, and results stay identical.
func (s *Service) PathFilterSuggestions(ctx context.Context, q PathFilterSuggestionsQuery) ([]string, error) {
	apps := savedsearch.NonBlank(q.Apps)
	if len(apps) == 0 {
		// Authorize before rejecting an empty selection so the reflection
		// authz sweep (which invokes every verb with zero-valued args) observes
		// ErrForbidden on a denied caller, while an authorized caller gets 400.
		if err := s.Authorize(ctx, core.RelCanViewActivity); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: at least one resource is required", core.ErrBadRequest)
	}
	if err := checkFanOut(len(apps), 1); err != nil {
		return nil, err
	}
	resolved := make([]*appv1alpha1.App, 0, len(apps))
	workspaces := make([]string, 0, len(apps))
	seenApp := make(map[string]struct{}, len(apps))
	for _, name := range apps {
		app, err := s.AuthorizeApp(ctx, core.RelCanViewActivity, name)
		if err != nil {
			return nil, err
		}
		key := app.Namespace + "/" + app.Name
		if _, dup := seenApp[key]; dup {
			continue
		}
		seenApp[key] = struct{}{}
		resolved = append(resolved, app)
		workspaces = append(workspaces, app.Labels[core.LabelTenant])
	}
	workspace, err := oneWorkspace(workspaces, errPathServicesOfTwoWorkspaces)
	if err != nil {
		return nil, err
	}
	if q.Start, err = s.capStart(q.Start, q.End); err != nil {
		return nil, err
	}
	req, err := pathSuggestionFilters(q)
	if err != nil {
		return nil, err
	}
	q.Start, q.End, err = s.normalizeFilterWindow(q.Start, q.End)
	if err != nil {
		return nil, err
	}
	// To the plan, a list of paths is a filter that keeps every path.
	if _, none, err := s.requestFiltersInPlan(ctx, workspace, MetricQuery{Paths: []string{"*"}, restAnswer: true}); err != nil || none {
		return []string{}, err
	}
	if s.PathFilterSuggestionsSource == nil {
		return nil, core.ErrLogStoreUnavailable
	}
	perApp := make([][]string, 0, len(resolved))
	for _, app := range resolved {
		clampedStart, kept, err := s.filterResourceWindow(ctx, app.Labels[core.LabelTenant], core.CreatedAt(app), q.Start, q.End)
		if err != nil {
			return nil, err
		}
		if !kept {
			continue
		}
		req.Namespace, req.App, req.Start, req.End, req.Limit = app.Namespace, app.Name, clampedStart, q.End, lokiPathSuggestionsLimit
		got, err := s.PathFilterSuggestionsSource(ctx, req)
		if err != nil {
			return nil, err
		}
		if len(got) > 0 {
			perApp = append(perApp, got)
		}
	}
	return mergePathSuggestions(perApp, maxPathFilterSuggestions), nil
}

// pathSuggestionFilters is a request of a path-suggestion query's statusCode,
// host and path filters, or the refusal of a malformed or oversized one.
func pathSuggestionFilters(q PathFilterSuggestionsQuery) (req PathFilterSuggestionsRequest, err error) {
	if q.asText {
		req.StatusCodes, err = normalizeStringFilters("statusCode", q.StatusCodes, maxStatusCodeFilters, maxHostPatternLen)
	} else {
		req.StatusCodes, err = normalizeStatusCodeFilters(q.StatusCodes)
	}
	if err != nil {
		return req, err
	}
	if req.Hosts, err = normalizeHostFilters(q.Hosts); err != nil {
		return req, err
	}
	if req.Paths, err = normalizePathFilters(q.Paths); err != nil || !q.asText {
		return req, err
	}
	for _, f := range []struct {
		name   string
		values []string
	}{{"statusCode", req.StatusCodes}, {"host", req.Hosts}} {
		for _, v := range f.values {
			if err := core.CheckFilterExpression(f.name, v); err != nil {
				return req, err
			}
		}
	}
	return PathFilterSuggestionsRequest{
		StatusPattern: textPattern(req.StatusCodes, textOrExpressionRegex),
		HostPattern:   textPattern(req.Hosts, textOrExpressionRegex),
		PathPattern:   textPattern(req.Paths, wildcardRegex),
	}, nil
}

// textPattern is an RE2 expression of the text any of values keeps, "" when
// there are none. Render's live filters/path compares a request line's code,
// host and path as its log reads compare them (read 2026-12-31, w6/539):
// without case, a literal the whole text and `*` any run of characters.
func textPattern(values []string, regex func(string) string) string {
	if len(values) == 0 {
		return ""
	}
	alternatives := make([]string, len(values))
	for i, v := range values {
		alternatives[i] = regex(v)
	}
	return "(?i)(?:" + strings.Join(alternatives, "|") + ")"
}

// textOrExpressionRegex is wildcardRegex, but for a `/…/` value: an
// expression of the whole text. A path is never one, as `/login/` is a path.
func textOrExpressionRegex(v string) string {
	if body, ok := core.FilterExpression(v); ok {
		return "^(?:" + body + ")$"
	}
	return wildcardRegex(v)
}

// mergePathSuggestions combines per-App ranked suggestion lists into one
// deduplicated slice of at most limit entries. Interleaving by rank keeps a
// single-App result byte-identical to its source order while ensuring no
// resource in a multi-resource query is starved by an earlier one.
func mergePathSuggestions(lists [][]string, limit int) []string {
	if len(lists) == 0 || limit <= 0 {
		return []string{}
	}
	maxLen, total := 0, 0
	for _, l := range lists {
		total += len(l)
		if len(l) > maxLen {
			maxLen = len(l)
		}
	}
	capHint := min(limit, total)
	out := make([]string, 0, capHint)
	seen := make(map[string]struct{}, capHint)
	for rank := 0; rank < maxLen && len(out) < limit; rank++ {
		for _, l := range lists {
			if rank >= len(l) {
				continue
			}
			p := l[rank]
			if p == "" {
				continue
			}
			if _, dup := seen[p]; dup {
				continue
			}
			seen[p] = struct{}{}
			out = append(out, p)
			if len(out) >= limit {
				return out
			}
		}
	}
	return out
}
