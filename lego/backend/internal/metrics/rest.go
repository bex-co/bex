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
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// rest.go is the REST metrics adapter — Render metrics-API compatible. It maps
// Render's per-metric endpoints (/v1/metrics/cpu, .../memory, ...) and their
// query string onto the single Metrics verb, and renders the Render
// array-of-time-series shape.

// metricPaths maps Render's endpoint path segment to the bex metric id.
var metricPaths = map[string]string{
	"cpu":            MetricCPU,
	"memory":         MetricMemory,
	"instance-count": MetricInstanceCount,
	"http-requests":  MetricHTTPRequests,
	"http-latency":   MetricHTTPLatency,
	"bandwidth":      MetricBandwidth,
	"cpu-limit":      MetricCPULimit,
	"memory-limit":   MetricMemoryLimit,
	// bex extensions (w3/m10): App-scoped, share the same Metrics verb/query shape.
	"cpu-target":    MetricCPUTarget,
	"memory-target": MetricMemoryTarget,
}

// datastoreMetricPaths maps a bex-extension path segment to the datastore
// metric id (w3/m10) — the Database/KeyValue-scoped sibling of metricPaths.
var datastoreMetricPaths = map[string]string{
	"disk":                  MetricDisk,
	"disk-capacity":         MetricDiskCapacity,
	"db-connections":        MetricDBConnections,
	"replication-lag":       MetricReplicationLag,
	"replication-apply-lag": MetricReplicationApplyLag,
	"kv-memory":             MetricKVMemory,      // key-value only
	"kv-connections":        MetricKVConnections, // key-value only
	// The Memory chart's resident set and page cache beside memory's
	// working set (w6/m871), for a Postgres or Key Value.
	"memory-rss":   MetricMemoryRSS,
	"memory-cache": MetricMemoryCache,
	// Render's database-activity and disk graphs (w7/m430). Render publishes
	// no REST path for them, so these are bex extensions named after the
	// graphs.
	"network-activity":     MetricNetworkActivity,    // Postgres only
	"transaction-volume":   MetricTransactionVolume,  // Postgres only
	"lock-delayed-queries": MetricLockDelayedQueries, // Postgres only
	"lock-delayed-seconds": MetricLockDelayedSeconds, // Postgres only (w2/104)
	"disk-activity":        MetricDiskActivity,       // Postgres, Key Value, a service's disk
	"disk-operations":      MetricDiskOperations,     // Postgres, a service's disk
	// Render's documented Postgres gauges use the same datastore read.
	"postgres-database-size":                   MetricDatabaseSize,
	"postgres-transaction-id-exhaustion":       MetricDatabaseTransactionExhaustion,
	"postgres-transaction-id-exhaustion-limit": MetricDatabaseTransactionExhaustionLimit,
	"postgres-replication-slot-active":         MetricDatabaseReplicationSlotActive,
	"postgres-replication-slot-lag":            MetricDatabaseReplicationSlotLag,
	"postgres-replication-slot-retained-wal":   MetricDatabaseReplicationSlotRetainedWAL,
	"postgres-load":                            MetricDatabaseLoad,
}

// RegisterREST mounts the Render metrics endpoints plus bex's datastore-metric
// extensions.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	for seg, metric := range metricPaths {
		handler := func(w http.ResponseWriter, r *http.Request) {
			s.metricQuery(w, r, metric)
		}
		if metric == MetricBandwidth {
			// Render's hourly MiB (w6/317, bandwidth_sources.go).
			handler = s.bandwidth
		}
		mux.HandleFunc("GET /v1/metrics/"+seg, handler)
	}
	for seg, metric := range datastoreMetricPaths {
		mux.HandleFunc("GET /v1/metrics/"+seg, func(w http.ResponseWriter, r *http.Request) {
			s.datastoreMetricQuery(w, r, metric)
		})
	}
	// Render's own datastore paths (w1/m155). Render's query has no `kind`, so
	// the resource id's prefix names it (datastoreKindFor).
	mux.HandleFunc("GET /v1/metrics/disk-usage", func(w http.ResponseWriter, r *http.Request) {
		s.datastoreMetricQuery(w, r, MetricDisk)
	})
	mux.HandleFunc("GET /v1/metrics/active-connections", s.activeConnectionsQuery)
	mux.HandleFunc("GET /v1/metrics/filters/application", s.applicationFilters)
	mux.HandleFunc("GET /v1/metrics/filters/http", s.httpFilters)
	mux.HandleFunc("GET /v1/metrics/filters/path", s.pathFilters)
	// Render's hourly bandwidth by traffic source (w8/190, bandwidth_sources.go).
	mux.HandleFunc("GET /v1/metrics/bandwidth-sources", s.bandwidthSources)
}

// metricScopeFromQuery is Render's resource/project/environment/region scope,
// with `service` an alias of `resource`, each value trimmed
// (ScopeRequest.Trimmed, w37/m923). A blank resource stays, as "": Render
// reads a present-but-empty `resource=` as a resource that exists nowhere
// and answers 404 `not found: ` (read live 2026-12-23, w6/348), which
// resolveMetricScope answers before any lookup could take the empty id to a
// 500 (w4/370).
func metricScopeFromQuery(v url.Values) savedsearch.ScopeRequest {
	scope := savedsearch.ScopeRequest{
		Project:     v.Get("project"),
		Environment: v.Get("environment"),
		Region:      v.Get("region"),
	}.Trimmed()
	for _, resource := range slices.Concat(v["resource"], v["service"]) {
		scope.Resources = append(scope.Resources, strings.TrimSpace(resource))
	}
	return scope
}

// datastoreKindFor infers a datastore metric's kind from the resource id's
// prefix, for Render's datastore paths, whose query has no `kind`: red- is a
// Key Value, srv- or crn- a service's attached disk, anything else (dpg-, or a
// bare CR name) the Postgres default the bex paths always had.
func datastoreKindFor(resource string) string {
	kind, _ := ids.KindOf(resource)
	switch {
	case kind == ids.KeyValue:
		return DatastoreKeyValue
	case ids.IsServiceKind(kind):
		return DatastoreService
	default:
		return DatastoreDatabase
	}
}

// activeConnectionsMetric is Render's active-connections for a datastore kind:
// Postgres backends, or Key Value clients. A service, a cron job and a static
// site included, has no connections to count: it names no metric, and its
// read answers no series, as Render answers it `[]` (read live 2026-12-22,
// w6/342). The refusal of any other kind names the prefixes the read accepts
// and not the resource sent (w22/m1214); resource stays in the signature
// metricFor shares with the other datastore reads.
func activeConnectionsMetric(kind, _ string) (string, error) {
	switch kind {
	case DatastoreDatabase:
		return MetricDBConnections, nil
	case DatastoreKeyValue:
		return MetricKVConnections, nil
	case DatastoreService:
		return "", nil
	default:
		return "", fmt.Errorf("%w: active connections need a Postgres (dpg-) or Key Value (red-) resource", core.ErrBadRequest)
	}
}

// activeConnections reads Render's active_connections for one resource — the
// MCP get_metrics and GraphQL path, which names Render's metric type rather
// than a REST route. Connection counts have no limit denominator, so
// percentage is refused exactly as DatastoreMetrics refuses it for every
// non cpu/memory metric; instance selection and replica aggregation apply to
// the per-instance series identically to a service's, with unresolved
// selectors narrowing to empty rather than broadening. A service answers no
// series (activeConnectionsMetric).
func (s *Service) activeConnections(ctx context.Context, q MetricQuery, resource string) ([]MetricSeries, error) {
	kind := datastoreKindFor(resource)
	// Authorization before window and kind/percentage validation, so a
	// denied caller leaves its row. get_metrics has already answered a
	// refusal that holds for every resource (argumentsBeforeResource).
	if err := s.authorizeDatastoreResource(ctx, kind, resource); err != nil {
		return nil, err
	}
	if err := core.ValidateQueryRange(q.Start, q.End); err != nil {
		return nil, err
	}
	if err := checkQuantileRange(q); err != nil {
		return nil, err
	}
	metric, err := activeConnectionsMetric(kind, resource)
	if err != nil {
		return nil, err
	}
	q.Metric = renderActiveConnections
	if _, err := checkMetricArgs(q); err != nil {
		return nil, err
	}
	if metric == "" {
		return nil, s.checkEmptyDatastoreRead(DatastoreMetricQuery{Kind: kind, Start: q.Start, End: q.End, Resolution: q.Resolution})
	}
	series, err := s.DatastoreMetrics(ctx, DatastoreMetricQuery{
		Kind: kind, Resource: resource, Metric: metric,
		Start: q.Start, End: q.End, Resolution: q.Resolution,
	})
	if err != nil {
		return nil, err
	}
	q.App, q.Metric = resource, metric
	return applyInstanceSelection(q, series, nil)
}

// datastoreAppMetric answers one of Render's App-metric paths (cpu, memory,
// *-limit, instance-count, http-*, bandwidth) for a datastore id (w8/061,
// w34/m589). Render scopes them to Postgres and Key Value too. DatastoreMetrics
// serves cpu, memory and their limits (w1/m180; Key Value memory is its
// kv_memory series), normalizes percentage requests against each instance's
// limit history from DatastoreResource before public instance-id projection,
// and refuses every other pair by name after authorizing the resource, so it
// is never mistaken for a missing id. Instance filtering and replica
// aggregation apply to its per-instance series identically to a service's.
func (s *Service) datastoreAppMetric(ctx context.Context, q MetricQuery, resource string) ([]MetricSeries, error) {
	return s.datastoreAppMetricRead(ctx, q, resource, true)
}

// datastoreAppMetricInWindow is datastoreAppMetric past the window's check and
// BEX_MAX_QUERY_HOURS cap, as metricsInWindow is Metrics': graphQLBandwidth
// reads a datastore's egress over a window it has already checked and capped.
func (s *Service) datastoreAppMetricInWindow(ctx context.Context, q MetricQuery, resource string) ([]MetricSeries, error) {
	return s.datastoreAppMetricRead(ctx, q, resource, false)
}

func (s *Service) datastoreAppMetricRead(ctx context.Context, q MetricQuery, resource string, capWindow bool) ([]MetricSeries, error) {
	kind := datastoreKindFor(resource)
	// Authorization before window and filter validation, like Metrics
	// authorizes the App before judging its window or filters, so a denied
	// caller leaves its row. The REST and MCP reads have already answered a
	// refusal that holds for every resource (argumentsBeforeResource).
	if err := s.authorizeDatastoreResource(ctx, kind, resource); err != nil {
		return nil, err
	}
	if capWindow {
		var err error
		if q.Start, err = s.capStart(q.Start, q.End); err != nil {
			return nil, err
		}
	}
	if err := checkQuantileRange(q); err != nil {
		return nil, err
	}
	if !isAppMetric(q.Metric) {
		return nil, unknownMetricError{}
	}
	// No datastore metric has a per-request status axis, so any statusCode
	// filter is refused before any store — like the service read's refusal.
	// Validation lives here (not in DatastoreMetrics) because StatusCodes are
	// dropped when building the DatastoreMetricQuery below. Host/path and
	// aggregateBy are judged here too, for the same reason: a refused
	// filter must never cost a backend read or mask into a backend error.
	statusCodes, err := normalizeStatusCodeFilters(q.StatusCodes)
	if err != nil {
		return nil, err
	}
	if len(statusCodes) > 0 || q.statusCodeMatchesNone {
		return nil, fmt.Errorf("%w: statusCode filters apply only to http_requests and http_latency", core.ErrBadRequest)
	}
	if len(q.Hosts) > 0 || len(q.Paths) > 0 {
		return nil, fmt.Errorf("%w: host/path filters apply only to http_requests and http_latency", core.ErrBadRequest)
	}
	if err := checkCPUAggregation(q.Metric, q.CPUAggregation); err != nil {
		return nil, err
	}
	if err := checkGroupBy(q.Metric, q.GroupBy); err != nil {
		return nil, err
	}
	if err := checkInstanceFilter(q.Metric, q.Instances); err != nil {
		return nil, err
	}
	series, err := s.datastoreMetricsInWindow(ctx, DatastoreMetricQuery{
		Kind: kind, Resource: resource, Metric: q.Metric,
		Start: q.Start, End: q.End, Resolution: q.Resolution,
		CPUAggregation: q.CPUAggregation,
		Percentage:     q.Percentage,
	})
	if err != nil {
		return nil, err
	}
	q.App = resource
	return applyInstanceSelection(q, series, nil)
}

func (s *Service) activeConnectionsQuery(w http.ResponseWriter, r *http.Request) {
	s.serveDatastoreResources(w, r, "", keepActiveConnectionsResource, activeConnectionsMetric)
}

// renderFilterValues is one entry of Render's filters/application and
// filters/http responses.
type renderFilterValues struct {
	Filter string   `json:"filter"`
	Values []string `json:"values"`
}

// renderFilters is Render's answer to a filter read: an entry, named by the
// matching name, for each filter that has a value, and `[]` when none has.
// Render answers a service with no host `[{"filter":"statusCode",…}]` alone,
// and a suspended service or a filter that matches nothing `[]` (read live
// 2026-12-22, w6/336).
func renderFilters(values []MetricsFilterValues, names ...string) []renderFilterValues {
	out := make([]renderFilterValues, 0, len(values))
	for i, v := range values {
		if len(v.Values) > 0 {
			out = append(out, renderFilterValues{Filter: names[i], Values: v.Values})
		}
	}
	return out
}

// filterValues reads the filter fields q asks for through the same verb GraphQL
// metricsFilters uses, so the surfaces cannot disagree about what is queryable.
func (s *Service) filterValues(w http.ResponseWriter, r *http.Request, httpOnly bool, q MetricsFiltersQuery) ([]MetricsFilterValues, bool) {
	v := r.URL.Query()
	// The scope resolves (and authorizes) first, and a resource the caller
	// cannot read gives way to the arguments' refusal, like metricQuery.
	scopeReq := metricScopeFromQuery(v)
	resolved, err := s.resolveMetricScope(r.Context(), scopeReq, maxMetricResources, keepFilterResource(httpOnly))
	if err == nil && !resolved.Scoped {
		_, err = s.authorizeFilterTargets(core.WithAuditVerb(r.Context(), AuditVerbMetricsFilters), resolved.IDs)
	}
	start, end, _, parseErr := parseTimeWindow(v)
	if parseErr != nil {
		parseErr = core.BadRequestSentence(parseErr.Error())
	}
	q.Start, q.End = start, end
	if refusal := argumentsBeforeResource(err, scopeReq, parseErr, func() error {
		named := q
		named.Resources = scopeReq.Resources
		return s.checkEmptyMetricsFilters(named)
	}); refusal != nil {
		core.WriteErr(w, restNotFound(refusal))
		return nil, false
	}
	q.Resources = resolved.IDs
	if resolved.Scoped && len(scopeReq.Resources) == 0 {
		if q.Resources, err = s.readableMetricResourceIDs(r.Context(), resolved.Resources); err != nil {
			core.WriteErr(w, err)
			return nil, false
		}
	}
	if len(q.Resources) == 0 {
		if err := s.checkEmptyMetricsFilters(q); err != nil {
			core.WriteErr(w, err)
			return nil, false
		}
		return nil, true
	}
	values, err := s.MetricsFilters(r.Context(), q)
	if err != nil {
		core.WriteErr(w, err)
		return nil, false
	}
	return values, true
}

// applicationFilters is Render's "List queryable instance values". It takes
// Render's `instance`, which its document does not declare (read live
// 2026-12-22, w6/336): the instances it names, an id of no instance's shape
// refused in Render's sentence.
func (s *Service) applicationFilters(w http.ResponseWriter, r *http.Request) {
	values, ok := s.filterValues(w, r, false, MetricsFiltersQuery{
		Instances:     r.URL.Query()["instance"],
		OutputFilters: []string{filterFieldInstance},
	})
	if !ok {
		return
	}
	core.WriteJSON(w, http.StatusOK, renderFilters(values, "instance"))
}

// httpFilters is Render's "List queryable status codes and host values",
// honoring repeatable service, project/environment/region, startTime/endTime,
// and host/statusCode cross-filtering (w34/m588, w4/m596). Render's live API
// refuses `resource` here, and so does the REST gate (renderLiveQueryRefusals,
// w6/327). Render lists the two filters in either order from one request to
// the next; bex always answers statusCode first.
func (s *Service) httpFilters(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	values, ok := s.filterValues(w, r, true, MetricsFiltersQuery{
		Hosts:         nonEmptyValues(v["host"]),
		StatusCodes:   nonEmptyValues(v["statusCode"]),
		OutputFilters: []string{filterFieldStatusCode, filterFieldHost},
	})
	if !ok {
		return
	}
	core.WriteJSON(w, http.StatusOK, renderFilters(values, "statusCode", "host"))
}

// errPathFiltersScopeMissing is Render's filters/path refusal of a read that
// names no resource, project or environment, a region alone included: its own
// sentence, judged before the region one the other /metrics reads share
// (read live 2026-12-22, w6/337).
var errPathFiltersScopeMissing = core.BadRequestSentence("at least one serviceID, project, or environment is required")

// pathFilters is Render's "List queryable paths" (GET /v1/metrics/filters/path):
// returns deduplicated, bounded path suggestions derived from the most recent
// 5,000 matching Traefik access-log lines in Loki across one or more
// authorized resources or a project/environment scope (w34/m587, w4/m596).
// Empty results always serialize as []. It takes no window: Render's live API
// refuses startTime, endTime and resolutionSeconds here, and so does the REST
// gate (w6/327), so the read covers the default hour before now.
func (s *Service) pathFilters(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	// The scope resolves (and authorizes) before the filters are judged: an
	// unauthorized caller reads 403/404, as Render's filters/path answers a
	// missing resource before a bad filter (read live 2026-12-22, w6/329).
	scopeReq := metricScopeFromQuery(v)
	if len(scopeReq.Resources) == 0 && scopeReq.Project == "" && scopeReq.Environment == "" {
		core.WriteErr(w, errPathFiltersScopeMissing)
		return
	}
	resolved, err := s.resolveMetricScope(r.Context(), scopeReq, maxMetricResources, keepFilterResource(true))
	if err != nil {
		core.WriteErr(w, restScopeNotFound(err))
		return
	}
	if !resolved.Scoped {
		for _, id := range resolved.IDs {
			if _, err := s.AuthorizeAppAs(r.Context(), AuditVerbPathFilterSuggestions, core.RelCanViewActivity, id); err != nil {
				core.WriteErr(w, err)
				return
			}
		}
	}
	resources := resolved.IDs
	if resolved.Scoped && len(scopeReq.Resources) == 0 {
		if resources, err = s.readableMetricResourceIDs(r.Context(), resolved.Resources); err != nil {
			core.WriteErr(w, err)
			return
		}
	}
	q := PathFilterSuggestionsQuery{
		Apps:        resources,
		Hosts:       nonEmptyValues(v["host"]),
		StatusCodes: nonEmptyValues(v["statusCode"]),
		Paths:       nonEmptyValues(v["path"]),
	}
	if len(resources) == 0 {
		if err := s.checkEmptyPathFilterSuggestions(q); err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, []string{})
		return
	}
	paths, err := s.PathFilterSuggestions(r.Context(), q)
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, paths)
}

// metricQuery serves one Render metrics endpoint but bandwidth's. Render's
// `resource` (or `project`/`environment`/`region`) resolves to a bounded set
// of resources; bex merges each resource's series into one response.
func (s *Service) metricQuery(w http.ResponseWriter, r *http.Request, metric string) {
	// The scope resolves (and authorizes) first, so a denied caller leaves
	// its denied row, and a resource it cannot read then gives way to the
	// arguments' refusal, as Render's does (argumentsBeforeResource).
	scopeReq := metricScopeFromQuery(r.URL.Query())
	resolved, err := s.resolveMetricScope(r.Context(), scopeReq, maxMetricResources, keepMetricResource(metric))
	if err == nil {
		resolved.IDs, err = s.namedResources(r.Context(), resolved)
	}
	_, q, parseErr := parseMetricParams(r)
	q.Metric = metric
	if parseErr == nil {
		parseErr = instanceRefusal(metric, r.URL.Query(), err, scopeReq)
	}
	if refusal := argumentsBeforeResource(err, scopeReq, parseErr, func() error {
		if err := checkRESTMetricArgs(q, scopeReq.Resources); err != nil {
			return err
		}
		return s.checkMetricNonPlanArgs(q)
	}); refusal != nil {
		core.WriteErr(w, restNotFound(refusal))
		return
	}
	if err := checkRESTMetricArgs(q, slices.Concat(scopeReq.Resources, resolved.IDs)); err != nil {
		core.WriteErr(w, err)
		return
	}
	// Render looks up the resource an instance id names once the window
	// holds, on a read that names its resources, and answers 404 when it does
	// not exist (read live 2026-12-22, w6/342), as filters/application does
	// (w6/336).
	if len(q.Instances) > 0 && instanceFilterSupported(metric) && !resolved.Scoped {
		if err := s.checkMetricNonPlanArgs(q); err != nil {
			core.WriteErr(w, err)
			return
		}
		if err := s.checkInstanceResources(core.WithAuditVerb(r.Context(), AuditVerbMetrics), q.Instances, resolved.IDs); err != nil {
			core.WriteErr(w, err)
			return
		}
	}
	// The window cap lives in the shared service (Metrics); only the
	// resource-array fan-out is adapter-shaped, so it is checked here.
	if err := checkFanOut(max(len(scopeReq.Resources), len(resolved.IDs)), 1, latencyFan(metric, q.Quantiles)); err != nil {
		core.WriteErr(w, err)
		return
	}
	if len(resolved.IDs) == 0 {
		if err := s.checkEmptyMetricRead(r.Context(), resolved.WorkspaceID, q); err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toRenderMetrics(nil))
		return
	}

	skipUnreadable := resolved.Scoped && len(scopeReq.Resources) == 0
	var all []MetricSeries
	for _, res := range resolved.IDs {
		if core.IsDatastoreResource(res) {
			series, err := s.datastoreAppMetric(r.Context(), q, res)
			if err != nil {
				if skipUnreadable && (errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden)) {
					continue
				}
				core.WriteErr(w, err)
				return
			}
			all = append(all, series...)
			continue
		}
		q.App = res
		series, err := s.MetricsWithQuantiles(r.Context(), q)
		if err != nil {
			if skipUnreadable && (errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden)) {
				continue
			}
			core.WriteErr(w, err)
			return
		}
		for _, ser := range series {
			all = append(all, restStatusCode(ser.MetricSeries, q.GroupBy))
		}
	}
	core.WriteJSON(w, http.StatusOK, toRenderMetrics(all))
}

// datastoreMetricQuery serves one datastore-metric endpoint (disk-usage/
// disk-capacity/replication-lag/db-connections/...), honoring repeatable
// `resource` (and `service`) and Render's `project`/`environment`/`region`
// query parameters (w34/m589, w4/m596).
func (s *Service) datastoreMetricQuery(w http.ResponseWriter, r *http.Request, metric string) {
	s.serveDatastoreResources(w, r, metric, keepMetricResource(metric), func(_, _ string) (string, error) { return metric, nil })
}

// emptyDatastoreRead is base as a read of no resource judges it. metricFor
// names the route's metric; active connections' depends on a kind the request
// may leave to each resource, and reads as "".
func emptyDatastoreRead(base DatastoreMetricQuery, metricFor func(kind, resource string) (string, error)) DatastoreMetricQuery {
	base.Metric, _ = metricFor(base.Kind, "")
	return base
}

func (s *Service) serveDatastoreResources(w http.ResponseWriter, r *http.Request, metric string, keep func(savedsearch.Resource) bool, metricFor func(kind, resource string) (string, error)) {
	// The scope resolves (and authorizes) first, and a resource the caller
	// cannot read gives way to the arguments' refusal, like metricQuery.
	// Render's document asks for one Postgres at a time on the gauges whose
	// series name no resource (unlabeledPostgresGauge), but its live reads
	// take several and answer each one's series (read 2026-12-23, w6/348).
	v := r.URL.Query()
	scopeReq := metricScopeFromQuery(v)
	resolved, err := s.resolveMetricScope(r.Context(), scopeReq, maxMetricResources, keep)
	if err == nil {
		resolved.IDs, err = s.namedDatastoreResources(r.Context(), resolved, v.Get("kind"))
	}
	_, base, parseErr := parseDatastoreMetricParams(r)
	if refusal := argumentsBeforeResource(err, scopeReq, parseErr, func() error {
		return s.checkEmptyDatastoreRead(emptyDatastoreRead(base, metricFor))
	}); refusal != nil {
		core.WriteErr(w, restNotFound(refusal))
		return
	}
	if err := checkFanOut(len(resolved.IDs), 1, 1); err != nil {
		core.WriteErr(w, err)
		return
	}
	if len(resolved.IDs) == 0 {
		if err := s.checkEmptyDatastoreRead(emptyDatastoreRead(base, metricFor)); err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toRenderMetrics(nil))
		return
	}
	if !resolved.Scoped {
		if err := core.ValidateQueryRange(base.Start, base.End); err != nil {
			core.WriteErr(w, err)
			return
		}
		for _, res := range resolved.IDs {
			kind := base.Kind
			if kind == "" {
				kind = datastoreKindFor(res)
			}
			if metricFor != nil {
				if _, err := metricFor(kind, res); err != nil {
					core.WriteErr(w, err)
					return
				}
			}
			switch kind {
			case DatastoreDatabase, DatastoreKeyValue, DatastoreService:
			default:
				core.WriteErr(w, errUnknownDatastoreKind)
				return
			}
		}
	}
	skipUnreadable := resolved.Scoped && len(scopeReq.Resources) == 0
	var all []MetricSeries
	for _, res := range resolved.IDs {
		q := base
		q.Resource = res
		if q.Kind == "" {
			q.Kind = datastoreKindFor(res)
		}
		if q.Metric, err = metricFor(q.Kind, res); err != nil {
			if aerr := s.authorizeDatastoreResource(r.Context(), q.Kind, res); aerr != nil {
				if skipUnreadable && (errors.Is(aerr, core.ErrNotFound) || errors.Is(aerr, core.ErrForbidden)) {
					continue
				}
				core.WriteErr(w, aerr)
				return
			}
			if werr := core.ValidateQueryRange(q.Start, q.End); werr != nil {
				core.WriteErr(w, werr)
				return
			}
			core.WriteErr(w, err)
			return
		}
		if q.Metric == "" {
			// A resource with no series to read (a service's active
			// connections): named, so authorized above, it answers none
			// once the read holds.
			if err := s.checkEmptyDatastoreRead(q); err != nil {
				core.WriteErr(w, err)
				return
			}
			continue
		}
		series, err := s.DatastoreMetrics(r.Context(), q)
		if err != nil {
			if skipUnreadable && (errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden)) {
				continue
			}
			core.WriteErr(w, err)
			return
		}
		projectPublicReplicaLagLabels(q.Metric, series)
		all = append(all, series...)
	}
	core.WriteJSON(w, http.StatusOK, toRenderMetrics(all))
}

// parseTimeWindow parses the startTime/endTime/resolutionSeconds query params
// shared by every metrics REST endpoint (App-scoped and datastore-scoped
// alike) into a MetricQuery's window fields.
func parseTimeWindow(v url.Values) (start, end time.Time, resolution time.Duration, err error) {
	if start, err = core.QueryTime(v, "startTime"); err != nil {
		return time.Time{}, time.Time{}, 0, err
	}
	if end, err = core.QueryTime(v, "endTime"); err != nil {
		return time.Time{}, time.Time{}, 0, err
	}
	// A present but empty resolutionSeconds is refused, not read as omitted.
	if rs := v.Get("resolutionSeconds"); v.Has("resolutionSeconds") {
		f, parseErr := strconv.ParseFloat(rs, 64)
		if parseErr != nil {
			f = math.NaN()
		}
		if resolution, err = parseResolutionSeconds("resolutionSeconds", f, minResolutionSeconds); err != nil {
			return time.Time{}, time.Time{}, 0, err
		}
	}
	return start, end, resolution, nil
}

// parseResolutionSeconds validates a caller-supplied step in seconds against
// minSeconds (30 on Render's REST and MCP surfaces; 1 on GraphQL so dashboard
// 15 s and custom-range presets keep working), rejects NaN and ±Inf, rounds
// fractional values to the nearest whole second, and clamps to
// maxResolutionSeconds so converting to time.Duration cannot overflow int64.
func parseResolutionSeconds(param string, v, minSeconds float64) (time.Duration, error) {
	// !(v >= minSeconds) also refuses NaN, which compares false with everything.
	if !(v >= minSeconds) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%w: %s must be a number of at least %g", core.ErrBadRequest, param, minSeconds)
	}
	return time.Duration(math.Round(min(v, maxResolutionSeconds))) * time.Second, nil
}

// Render types resolutionSeconds as a number of at least 30 on every metrics
// path, and its pinned client sends a float32, so 60.0, 1e2 and 90.5 are all
// valid (w8/351). Prometheus and Loki take the step in whole seconds
// (stepSeconds), so a fractional value is rounded to the nearest second once,
// here. Render's spec sets no maximum; maxResolutionSeconds (about 31 years,
// longer than any retention, so a longer step selects no other samples) only
// keeps the conversion to time.Duration from overflowing.
const (
	minResolutionSeconds = 30
	maxResolutionSeconds = 1e9
)

// parseDatastoreMetricParams maps a datastore-metric query string onto a
// ScopeRequest plus a base DatastoreMetricQuery. `kind` is a bex extension;
// when empty, each resource's id prefix decides (datastoreKindFor) so mixed
// resource lists work on Render's disk-usage, disk-capacity, and
// active-connections endpoints (w34/m589, w4/m596).
func parseDatastoreMetricParams(r *http.Request) (savedsearch.ScopeRequest, DatastoreMetricQuery, error) {
	v := r.URL.Query()
	start, end, resolution, err := parseTimeWindow(v)
	if err != nil {
		return savedsearch.ScopeRequest{}, DatastoreMetricQuery{}, err
	}
	return metricScopeFromQuery(v), DatastoreMetricQuery{
		Kind:  v.Get("kind"),
		Start: start, End: end, Resolution: resolution,
		Percentage: v.Get("percentage") == "true",
	}, nil
}

// nonEmptyValues drops empty repeated-parameter values, preserving order.
func nonEmptyValues(values []string) []string {
	out := values[:0]
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// errStatusCodeOneValue is Render's REST refusal of more than one statusCode,
// repeated or comma-separated (read live 2026-12-22, w6/342).
var errStatusCodeOneValue = core.BadRequestSentence("field statusCode only accepts one value")

// errQuantileRequired is Render's REST http-latency refusal of a read with no
// quantile (read live 2026-12-22, w6/342). MCP get_metrics reads 0.95 when its
// httpLatencyQuantile is omitted, as Render's MCP server sends it
// (pkg/metrics/repo.go), and GraphQL keeps that default.
var errQuantileRequired = core.BadRequestSentence("required parameter [quantile] not present")

// UnparsedInput is Render's REST refusal of a /metrics parameter whose value
// does not parse (read live 2026-12-22, w6/342). It repeats the value only
// when it is made of an id's characters (core.IDCharacters, ADR006).
func UnparsedInput(field, value string) error {
	input := "input"
	if core.IDCharacters.MatchString(value) {
		input += " " + value
	}
	return core.BadRequestSentence("invalid filter parameter: could not parse " + input + " for field " + field)
}

// parseRESTStatusCode reads statusCode as Render's live http-requests and
// http-latency take it (read 2026-12-22, w6/342): one value, a base-10
// integer, which Render judges before any other parameter. A code outside
// 100-599, which no response carries, matches nothing (none).
func parseRESTStatusCode(v url.Values) (codes []string, none bool, err error) {
	values, ok := v["statusCode"]
	if !ok {
		return nil, false, nil
	}
	if len(values) > 1 || strings.Contains(values[0], ",") {
		return nil, false, errStatusCodeOneValue
	}
	code, parseErr := strconv.ParseInt(values[0], 10, 64)
	if parseErr != nil || strings.HasPrefix(values[0], "+") {
		return nil, false, UnparsedInput("statusCode", values[0])
	}
	if code < 100 || code > 599 {
		return nil, true, nil
	}
	return []string{strconv.FormatInt(code, 10)}, false, nil
}

// CheckRESTStatusCode refuses the statusCode of a REST http-requests or
// http-latency read as parseRESTStatusCode does. Render judges it before every
// other parameter, one its document does not declare included (read live
// 2026-12-23, w6/351), so the REST gate calls it first.
func CheckRESTStatusCode(v url.Values) error {
	_, _, err := parseRESTStatusCode(v)
	return err
}

// InvalidValue is Render's REST refusal of a /metrics parameter whose value
// is not one it takes, `field <name> has invalid value: <v>` (read live
// 2026-12-23, w6/351). It repeats the value only when it is made of an id's
// characters (core.IDCharacters, ADR006).
func InvalidValue(field, value string) error {
	msg := "field " + field + " has invalid value"
	if core.IDCharacters.MatchString(value) {
		msg += ": " + value
	}
	return core.BadRequestSentence(msg)
}

// parseRESTGroupBy reads aggregateBy as Render's live http-requests and
// http-latency take it (read 2026-12-23, w6/351): `statusCode` or `host`,
// spelled so, and anything else, an empty value or `HOST` included, refused
// as InvalidValue. Render reads two values as one breakdown by both; bex
// reads the first.
func parseRESTGroupBy(v url.Values) (string, error) {
	var groupBy string
	for i, by := range v["aggregateBy"] {
		group, ok := restGroupBys[by]
		if !ok {
			return "", InvalidValue("aggregateBy", by)
		}
		if i == 0 {
			groupBy = group
		}
	}
	return groupBy, nil
}

// restGroupBys are the aggregateBy values REST takes, and the breakdown each
// names.
var restGroupBys = map[string]string{"statusCode": groupByStatus, "host": groupByHost}

// errInstanceNotAFilter is Render's REST refusal of `instance` on a read
// whose series have no instance: instance-count, cpu-target, memory-target,
// http-requests and http-latency answer any instance, a well-formed or an
// empty one included, with it (read live 2026-12-23, w6/351).
var errInstanceNotAFilter = core.BadRequestSentence("invalid filter for query name")

// instanceRefusal is errInstanceNotAFilter for a read of metric that names an
// instance, given scopeErr from resolving its scope, where Render judges it:
// after a parameter that does not parse, a region alone or outside Render's,
// and the 404 of a project or environment, and before a read that names
// nothing, a resource's 404 and every other argument (read live 2026-12-23,
// w6/351). It is nil where the scope's refusal answers first, and
// argumentsBeforeResource orders it among the rest as a parameter that does
// not parse.
func instanceRefusal(metric string, v url.Values, scopeErr error, scope savedsearch.ScopeRequest) error {
	if !v.Has("instance") || instanceFilterSupported(metric) {
		return nil
	}
	if scopeErr != nil && (scope.Project != "" || scope.Environment != "" || errors.Is(scopeErr, savedsearch.ErrMetricsRegionAlone)) {
		return nil
	}
	return errInstanceNotAFilter
}

// checkRESTMetricArgs refuses what Render's REST read judges once its
// parameters parse and before its window (read live 2026-12-22, w6/342): an
// instance id of no instance's shape, on a read that takes instances, and an
// http-latency read with no quantile. A read naming resources alone judges
// them before the resources' 404, and one naming a project or environment
// after the scope's (argumentsBeforeResource).
func checkRESTMetricArgs(q MetricQuery, resources []string) error {
	if instanceFilterSupported(q.Metric) {
		if err := checkInstanceIDs(q.Instances, resources); err != nil {
			return err
		}
	}
	if q.Metric == MetricHTTPLatency && len(q.Quantiles) == 0 {
		return errQuantileRequired
	}
	return nil
}

// notFoundNamed is the 404 of a resource a /metrics read names, kept with the
// name the read gave it. GraphQL and MCP answer the 404 as it is, and REST in
// Render's sentence (restNotFound).
type notFoundNamed struct {
	name string
	err  error
}

func (e *notFoundNamed) Error() string { return e.err.Error() }
func (e *notFoundNamed) Unwrap() error { return e.err }

// namedNotFound keeps name with err when err is a 404. GraphQL still finds a
// wrapped CodedError's code (sanitizeGraphQLErrors, w5/m118).
func namedNotFound(name string, err error) error {
	if !errors.Is(err, core.ErrNotFound) {
		return err
	}
	return &notFoundNamed{name: name, err: err}
}

// restNotFound is Render's REST answer to a resource a /metrics read names
// that does not exist, 404 `not found: <id>`, on every read but filters/path,
// which answers `not found` (read live 2026-12-22, w6/330, w6/342). Every 404
// a named resource answers reads alike, one in no workspace and one a
// workspace the request names does not hold, so the sentence tells a caller
// nothing the status did not. It repeats the name only when it is made of an
// id's characters (core.IDCharacters, ADR006).
func restNotFound(err error) error {
	if errors.As(err, new(*savedsearch.ScopeNotFound)) {
		return restScopeNotFound(err)
	}
	var named *notFoundNamed
	if errors.As(err, &named) && core.IDCharacters.MatchString(named.name) {
		return core.NotFoundSentence("not found: " + named.name)
	}
	return err
}

// restScopeNotFound is Render's REST answer to a project or environment a
// /metrics read names that it cannot find, on every read, filters/path
// included: 404 `not found: project: <id>` or `not found: environment: <id>`,
// for one that exists nowhere and for an environment outside the project the
// read names alike (read live 2026-12-23, w6/351). Every such refusal reads
// alike, so the sentence tells a caller nothing the status did not, and a
// scope the caller may not view still answers 403. It repeats the id only
// when it is made of an id's characters (core.IDCharacters, ADR006).
func restScopeNotFound(err error) error {
	var scope *savedsearch.ScopeNotFound
	if !errors.As(err, &scope) {
		return err
	}
	msg := "not found: " + scope.Kind
	if core.IDCharacters.MatchString(scope.ID) {
		msg += ": " + scope.ID
	}
	return core.NotFoundSentence(msg)
}

// parseMetricParams maps Render's metrics query string onto a ScopeRequest + a
// MetricQuery.
func parseMetricParams(r *http.Request) (savedsearch.ScopeRequest, MetricQuery, error) {
	v := r.URL.Query()
	statusCodes, statusNone, err := parseRESTStatusCode(v)
	if err != nil {
		return savedsearch.ScopeRequest{}, MetricQuery{}, err
	}
	groupBy, err := parseRESTGroupBy(v)
	if err != nil {
		return savedsearch.ScopeRequest{}, MetricQuery{}, err
	}
	cpuAgg, err := parseCPUAggregation("aggregationMethod", v.Get("aggregationMethod"))
	if err != nil {
		return savedsearch.ScopeRequest{}, MetricQuery{}, err
	}

	q := MetricQuery{
		CPUAggregation:        cpuAgg,
		StatusCodes:           statusCodes,
		statusCodeMatchesNone: statusNone,
		// host/path are parsed only so Metrics can refuse them (see MetricQuery.Hosts).
		Hosts:      nonEmptyValues(v["host"]),
		Paths:      nonEmptyValues(v["path"]),
		GroupBy:    groupBy,
		Percentage: v.Get("percentage") == "true",
		Instances:  v["instance"],
	}

	start, end, resolution, err := parseTimeWindow(v)
	if err != nil {
		return savedsearch.ScopeRequest{}, MetricQuery{}, err
	}
	q.Start, q.End, q.Resolution = start, end, resolution

	// `quantile` may repeat: one value is the ordinary percentile pick, several
	// are the percentile "All" overlay (w5/m56) — returned as one series per
	// quantile, each carrying a `quantile` label. A lone value keeps the
	// single-quantile path byte-identical. A value that does not parse, an
	// empty one included, is refused in Render's sentence (w6/342).
	for _, ql := range v["quantile"] {
		f, err := strconv.ParseFloat(ql, 64)
		if err != nil {
			return savedsearch.ScopeRequest{}, MetricQuery{}, UnparsedInput("quantile", ql)
		}
		// The negated range also refuses NaN.
		if !(f >= 0 && f <= 1) {
			return savedsearch.ScopeRequest{}, MetricQuery{}, fmt.Errorf("%w: quantile must be a number between 0 and 1", core.ErrBadRequest)
		}
		q.Quantiles = append(q.Quantiles, f)
	}
	if len(q.Quantiles) == 1 {
		q.Quantile = q.Quantiles[0]
		q.QuantileSet = true
	}
	if method := v.Get("aggregateAllMethod"); method != "" {
		replica, aggMax, parseErr := parseReplicaAggregate(method)
		if parseErr != nil {
			return savedsearch.ScopeRequest{}, MetricQuery{}, parseErr
		}
		q.ReplicaAggregate, q.AggregateMax = replica, aggMax
	}

	return metricScopeFromQuery(v), q, nil
}
