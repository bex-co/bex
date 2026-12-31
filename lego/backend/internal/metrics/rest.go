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
	"cmp"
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
	// Every route is a read, and its lookups of a service share the Lists
	// in flight and list it once for the whole read (core.AppLookups). Each
	// answers a region outside Render's, and a plan gate, in Render's words.
	handle := func(path string, read func(*http.Request) (any, error)) {
		mux.HandleFunc("GET /v1/metrics/"+path, core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
			res, err := read(r.WithContext(core.WithAppLookups(r.Context(), &s.appLookups)))
			err = core.RESTPlanRefusal(restInstancesTooLong(err), hobbyRefusal)
			return res, savedsearch.RESTUnknownRegion(err)
		}))
	}
	for seg, metric := range metricPaths {
		agg := restAggregations[seg]
		read := func(r *http.Request) (any, error) { return s.metricQuery(r, metric, agg) }
		if metric == MetricBandwidth {
			// Render's hourly MiB (w6/317, bandwidth_sources.go).
			read = s.bandwidth
		}
		handle(seg, read)
	}
	for seg, metric := range datastoreMetricPaths {
		instance := instanceUnread
		switch {
		case seg == "disk-capacity":
			instance = instanceTaken
		case serviceHasNoSeriesOf(metric):
			instance = instanceRefused
		}
		// bex's own paths take no aggregationMethod (the zero restAggregation).
		agg := restAggregations[seg]
		handle(seg, func(r *http.Request) (any, error) { return s.datastoreMetricQuery(r, metric, instance, agg) })
	}
	// Render's own datastore paths (w1/m155). Render's query has no `kind`, so
	// the resource id's prefix names it (datastoreKindFor).
	handle("disk-usage", func(r *http.Request) (any, error) {
		return s.datastoreMetricQuery(r, MetricDisk, instanceTaken, restAggregations["disk-usage"])
	})
	handle("active-connections", func(r *http.Request) (any, error) {
		return s.serveDatastoreResources(r, keepActiveConnectionsResource, activeConnectionsMetric, instanceTaken, restAggregations["active-connections"])
	})
	handle("filters/application", s.applicationFilters)
	handle("filters/http", s.httpFilters)
	handle("filters/path", s.pathFilters)
	// Render's hourly bandwidth by traffic source (w8/190, bandwidth_sources.go).
	handle("bandwidth-sources", s.bandwidthSources)
}

// hobbyRefusal is Render's REST refusal of http-latency below Pro, which is on
// Hobby (read live 2026-12-30, w6/502).
const hobbyRefusal = "query is not allowed for plan: Hobby"

// restListParameters are the /metrics parameters Render's filter parser splits
// at their commas, as it does repeated ones (read live 2026-12-31, w6/539). The
// readers of the others split their own.
var restListParameters = []string{"resource", "service", "project", "environment", "region", "host", "path", "instance"}

// restQuery is a REST /metrics read's query with a value for each piece of its
// restListParameters.
func restQuery(r *http.Request) url.Values {
	v := r.URL.Query()
	for _, name := range restListParameters {
		if v.Has(name) {
			v[name] = core.ListedValues(v, name)
		}
	}
	return v
}

// metricScopeFromQuery is Render's resource/project/environment/region scope,
// with `service` an alias of `resource` (namedByBoth is what a read of both
// answers), each id trimmed (ScopeRequest.Trimmed, w37/m923) and the region as
// restMetricRegion reads it. A blank resource stays, as "": Render reads a
// present-but-empty `resource=` as a resource that exists nowhere and answers
// 404 `not found: ` (read live 2026-12-23, w6/348), which openMetricRead
// answers before any lookup could take the empty id to a 500 (w4/370).
func metricScopeFromQuery(v url.Values) savedsearch.ScopeRequest {
	scope := savedsearch.ScopeRequest{
		Project:     v.Get("project"),
		Environment: v.Get("environment"),
	}.Trimmed()
	scope.Region, scope.RegionErr = restMetricRegion(v["region"])
	scope.Refusal = restScopeRefusal(v, scope.RegionErr)
	for _, resource := range slices.Concat(v["resource"], v["service"]) {
		scope.Resources = append(scope.Resources, strings.TrimSpace(resource))
	}
	return scope
}

// namedByBoth is resolved, every resource of which is found, as Render's REST
// /metrics reads answer one named by both `resource` and `service`. Named
// alone, the two narrow each other: the read is of what both name, `[]` when
// nothing is. Beside a project or environment they add up, as
// metricScopeFromQuery joins them (read live 2026-12-29, w6/482). bandwidth and
// bandwidth-sources (bandwidthAnswer) and pathFilters keep rules of their own.
func namedByBoth(resolved savedsearch.ResolvedScope, v url.Values) savedsearch.ResolvedScope {
	if !bothNamedAlone(resolved, v) {
		return resolved
	}
	return keepNamed(keepNamed(resolved, v["resource"]), v["service"])
}

// bothNamedAlone reports whether a read names resources by both `resource` and
// `service`, and no project or environment.
func bothNamedAlone(resolved savedsearch.ResolvedScope, v url.Values) bool {
	return !resolved.Scoped && v.Has("resource") && v.Has("service")
}

// keepNamed is resolved, a read of resources named alone, with those that
// names, the values of one parameter, name.
func keepNamed(resolved savedsearch.ResolvedScope, names []string) savedsearch.ResolvedScope {
	named := make(map[string]bool, len(names))
	for _, name := range names {
		named[resolved.Named[strings.TrimSpace(name)]] = true
	}
	resolved.IDs = slices.DeleteFunc(slices.Clone(resolved.IDs), func(id string) bool { return !named[id] })
	return resolved
}

// instanceScope is scope as a REST read that takes `instance` reads it: one
// that names no resource, project or environment reads the resources its
// instances name, as if it named each, since Render takes an instance id as
// naming its resource (read live 2026-12-24, w6/387). Every answer is then
// the named read's, its 404 and region-alone refusal in their places. An id
// of no instance's shape names none and is refused as before
// (instanceArgument), and a Postgres's once its Postgres is found
// (checkInstanceResources). Instances of more bytes than bex takes are
// refused as beside their resources, once the read holds (checkInstanceBytes,
// w6/406).
func instanceScope(scope savedsearch.ScopeRequest, instances []string) savedsearch.ScopeRequest {
	if len(scope.Resources) > 0 || scope.Project != "" || scope.Environment != "" {
		return scope
	}
	var named []string
	for _, id := range instances {
		if resource, ok := instanceIDResource(id, nil); ok {
			named = append(named, resource)
		}
	}
	if len(named) > 0 {
		scope.Resources = savedsearch.Distinct(named)
	}
	return scope
}

// errInvalidQuerySyntax is Render's REST answer to instances its metrics
// backend cannot take, on every read that takes `instance` and reads series
// of them (read live 2026-12-25, w6/406).
var errInvalidQuerySyntax = core.BadRequestSentence("invalid query syntax")

// restInstancesTooLong answers instances of more bytes than bex takes
// (checkInstanceBytes) in Render's words, and any other error as it is.
func restInstancesTooLong(err error) error {
	if errors.Is(err, errInstancesTooLong) {
		return errInvalidQuerySyntax
	}
	return err
}

// Render's REST /metrics refusals of a region filter that names no one
// region (read live 2026-12-24, w6/384).
var (
	errRegionBlank    = core.BadRequestSentence("the region filter must name a region")
	errRegionMultiple = core.BadRequestSentence("querying metrics for multiple regions is not supported")
)

// Render's REST /metrics refusals of a scope that names no one project or
// environment (read live 2026-12-31, w6/539).
var (
	errProjectMultiple     = core.BadRequestSentence("querying metrics for multiple projects is not supported")
	errEnvironmentMultiple = core.BadRequestSentence("querying metrics for multiple environments is not supported")
	errScopeBlank          = core.BadRequestSentence("a project or environment is required")
)

// restScopeRefusal refuses a scope of two projects, or else two environments,
// the same one twice included, before its region, and a blank project or
// environment beside no other once a region that names no one region has
// answered, whatever resource it names. filters/path reads a blank one as
// absent.
func restScopeRefusal(v url.Values, regionErr error) error {
	switch {
	case len(v["project"]) > 1:
		return errProjectMultiple
	case len(v["environment"]) > 1:
		return errEnvironmentMultiple
	case (v.Has("project") || v.Has("environment")) && v.Get("project") == "" && v.Get("environment") == "":
		return cmp.Or(regionErr, errScopeBlank)
	}
	return nil
}

// restMetricRegion is the region a REST /metrics read names, as sent: Render
// refuses a blank one (errRegionBlank) and more than one, the same one twice
// or two blank ones included (errRegionMultiple), and reads a padded one as a
// region it does not know, `unknown region " oregon"` (read live 2026-12-24,
// w6/384), so it is not trimmed as an id is.
func restMetricRegion(regions []string) (string, error) {
	switch {
	case len(regions) > 1:
		return "", errRegionMultiple
	case len(regions) == 0:
		return "", nil
	case regions[0] == "":
		return "", errRegionBlank
	}
	return regions[0], nil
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

// restFilterValues opens a filters/application or filters/http read and reads
// the filter fields q asks for (Service.filterValues). The scope resolves (and
// authorizes) first, and a resource the caller cannot read gives way to the
// arguments' refusal, like metricQuery.
func (s *Service) restFilterValues(r *http.Request, httpOnly bool, q MetricsFiltersQuery) ([]MetricsFilterValues, error) {
	v := restQuery(r)
	scopeReq := instanceScope(metricScopeFromQuery(v), q.Instances)
	start, end, _, parseErr := parseTimeWindow(v)
	q.Start, q.End = start, end
	if httpOnly {
		codes, none, err := parseRESTStatusCode(v)
		q.StatusCodes, q.statusCodeMatchesNone = codes, none
		parseErr = cmp.Or(err, parseErr)
	}
	read := metricRead{
		scope:        scopeReq,
		maxResources: maxMetricResources,
		keep:         keepFilterResource(httpOnly),
		named:        s.namedFilterTargets,
		parseErr:     parseErr,
		judge: func() error {
			named := q
			named.Resources = scopeReq.Resources
			return s.checkEmptyMetricsFilters(named)
		},
	}
	if !httpOnly {
		// filters/application judges its instances where cpu does, so an id
		// of no instance's shape on a read that names nothing else is
		// refused as one (read live 2026-12-24, w6/387).
		read.arguments = instanceArguments(parseErr, true, v, scopeReq)
	}
	resolved, err := s.openMetricRead(r.Context(), read)
	if err != nil {
		return nil, restNotFound(err)
	}
	return s.filterValues(r.Context(), q, scopeReq, namedByBoth(resolved, v))
}

// applicationFilters is Render's "List queryable instance values". It takes
// Render's `instance`, which its document does not declare (read live
// 2026-12-22, w6/336): the instances it names, an id of no instance's shape
// refused in Render's sentence.
func (s *Service) applicationFilters(r *http.Request) (any, error) {
	values, err := s.restFilterValues(r, false, MetricsFiltersQuery{
		Instances:     restQuery(r)["instance"],
		OutputFilters: []string{filterFieldInstance},
	})
	if err != nil {
		return nil, err
	}
	return renderFilters(values, "instance"), nil
}

// httpFilters is Render's "List queryable status codes and host values",
// honoring repeatable service, project/environment/region, startTime/endTime,
// and host/statusCode cross-filtering (w34/m588, w4/m596). Render's live API
// refuses `resource` here, and so does the REST gate (renderLiveQueryRefusals,
// w6/327). Render lists the two filters in either order from one request to
// the next; bex always answers statusCode first.
func (s *Service) httpFilters(r *http.Request) (any, error) {
	v := restQuery(r)
	hosts := nonEmptyValues(v["host"])
	values, err := s.restFilterValues(r, true, MetricsFiltersQuery{
		Hosts:                  hosts,
		blankHosts:             len(v["host"]) - len(hosts),
		OutputFilters:          []string{filterFieldStatusCode, filterFieldHost},
		datastoresAnswerNoHTTP: true,
	})
	if err != nil {
		return nil, err
	}
	return renderFilters(values, "statusCode", "host"), nil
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
func (s *Service) pathFilters(r *http.Request) (any, error) {
	v := restQuery(r)
	// The scope resolves (and authorizes) before the filters are judged: an
	// unauthorized caller reads 403/404, as Render's filters/path answers a
	// missing resource before a bad filter (read live 2026-12-22, w6/329).
	// A region that names no one region answers before the scope is judged
	// at all, here alone among the /metrics reads (read live 2026-12-24,
	// w6/384).
	//
	// Of `resource` and `service`, Render reads one alone here, beside a
	// project too: 117 of 129 reads answered the one the query starts to name
	// later, and the rest the other (read live 2026-12-29, w6/482). bex always
	// reads the later. The other is not looked up, so one of nothing, or of a
	// workspace the caller is not in, changes no answer (w6/455).
	if order := core.NamesInQueryOrder(r.URL.RawQuery, []string{"resource", "service"}); len(order) == 2 {
		v.Del(order[0])
	}
	scopeReq := metricScopeFromQuery(v)
	if scopeReq.Refusal == errScopeBlank {
		scopeReq.Refusal = nil
	}
	if err := cmp.Or(scopeReq.Refusal, scopeReq.RegionErr); err != nil {
		return nil, err
	}
	if len(scopeReq.Resources) == 0 && scopeReq.Project == "" && scopeReq.Environment == "" {
		return nil, errPathFiltersScopeMissing
	}
	if scopeReq.Project != "" || scopeReq.Environment != "" {
		scopeReq.Narrow = hasPaths
	}
	resolved, err := s.openMetricRead(r.Context(), metricRead{
		scope:        scopeReq,
		maxResources: maxMetricResources,
		keep:         keepFilterResource(true),
		named:        s.namedPathFilterTargets(hasPaths),
	})
	if err != nil {
		return nil, restScopeNotFound(err)
	}
	// A blank path is `/`, and a blank host or statusCode counts for nothing
	// (read live 2026-12-31, w6/539).
	paths := v["path"]
	for i, path := range paths {
		paths[i] = slashedPath(path)
	}
	return s.pathFilterValues(r.Context(), PathFilterSuggestionsQuery{
		Hosts:       nonEmptyValues(v["host"]),
		StatusCodes: nonEmptyValues(core.ListedValues(v, "statusCode")),
		Paths:       paths,
		asText:      true,
	}, scopeReq, resolved)
}

// metricQuery serves one Render metrics endpoint but bandwidth's, whose
// aggregationMethod agg names. Render's `resource` (or
// `project`/`environment`/`region`) resolves to a bounded set of resources;
// bex merges each resource's series into one response.
func (s *Service) metricQuery(r *http.Request, metric string, agg restAggregation) (any, error) {
	// The scope resolves (and authorizes) first, so a denied caller leaves
	// its denied row, and a resource it cannot read then gives way to the
	// arguments' refusal, as Render's does (argumentsBeforeResource).
	v := restQuery(r)
	scopeReq := metricScopeFromQuery(v)
	if instanceFilterSupported(metric) {
		scopeReq = instanceScope(scopeReq, v["instance"])
	}
	_, q, parseErr := parseMetricParams(r)
	q.Metric = metric
	resolved, err := s.openMetricRead(r.Context(), metricRead{
		scope:        scopeReq,
		maxResources: maxMetricResources,
		keep:         keepRESTMetricResource(metric),
		named:        s.namedResources,
		arguments:    instanceArguments(parseErr, instanceFilterSupported(metric), v, scopeReq),
		judge: func() error {
			if err := checkRESTMetricArgs(q, agg, scopeReq.Resources); err != nil {
				return err
			}
			return s.checkMetricNonPlanArgs(q)
		},
	})
	if err != nil {
		return nil, restNotFound(err)
	}
	series, err := s.metricSeries(r.Context(), q, agg, scopeReq, namedByBoth(resolved, v))
	if err != nil {
		return nil, err
	}
	return toRenderMetrics(series), nil
}

// datastoreMetricQuery serves one datastore-metric endpoint (disk-usage/
// disk-capacity/replication-lag/db-connections/...), honoring repeatable
// `resource` (and `service`) and Render's `project`/`environment`/`region`
// query parameters (w34/m589, w4/m596), and aggregationMethod as agg names it.
func (s *Service) datastoreMetricQuery(r *http.Request, metric string, instance datastoreInstance, agg restAggregation) (any, error) {
	return s.serveDatastoreResources(r, keepMetricResource(metric), func(kind, _ string) (string, error) {
		if kind == DatastoreService && serviceHasNoSeriesOf(metric) {
			return "", nil
		}
		return metric, nil
	}, instance, agg)
}

// datastoreInstance is how a REST datastore read answers `instance`, which
// Render's document declares on none of them (read live 2026-12-24, w6/358).
type datastoreInstance uint8

const (
	// instanceUnread: bex's own datastore paths read no instance.
	instanceUnread datastoreInstance = iota
	// instanceRefused: Render's replication-lag and Postgres gauges refuse
	// any instance (instanceArgument).
	instanceRefused
	// instanceTaken: Render's disk-usage, disk-capacity and
	// active-connections take it as cpu does: an id of no instance's shape is
	// refused, the resource each names is looked up once the window holds,
	// and the read keeps the series of the instances named, none of a
	// Postgres's or Key Value's on Render, whose ids name no instance.
	instanceTaken
)

// serviceHasNoSeriesOf reports whether metric is one of Render's Postgres
// reads, replication-lag and the seven gauges, which answer a web service, a
// cron job or a static site with 200 `[]`, named alone, beside its project or
// beside a Postgres (read live 2026-12-23, w6/356), as active-connections
// does (activeConnectionsMetric). bex's own datastore paths keep refusing a
// service (datastoreKindMetric).
func serviceHasNoSeriesOf(metric string) bool {
	return metric == MetricReplicationLag || isPostgresGaugeMetric(metric)
}

// emptyDatastoreRead is base as a read of no resource judges it. metricFor
// names the route's metric; active connections' depends on a kind the request
// may leave to each resource, and reads as "".
func emptyDatastoreRead(base DatastoreMetricQuery, metricFor func(kind, resource string) (string, error)) DatastoreMetricQuery {
	base.Metric, _ = metricFor(base.Kind, "")
	return base
}

func (s *Service) serveDatastoreResources(r *http.Request, keep func(savedsearch.Resource) bool, metricFor func(kind, resource string) (string, error), instance datastoreInstance, agg restAggregation) (any, error) {
	// The scope resolves (and authorizes) first, and a resource the caller
	// cannot read gives way to the arguments' refusal, like metricQuery.
	// Render's document asks for one Postgres at a time on the gauges whose
	// series name no resource (unlabeledPostgresGauge), but its live reads
	// take several and answer each one's series (read 2026-12-23, w6/348).
	v := restQuery(r)
	scopeReq := metricScopeFromQuery(v)
	_, base, parseErr := parseDatastoreMetricParams(r, agg)
	var instances []string
	if instance == instanceTaken {
		instances = v["instance"]
		scopeReq = instanceScope(scopeReq, instances)
	}
	read := metricRead{
		scope:        scopeReq,
		maxResources: maxMetricResources,
		keep:         keep,
		named:        s.namedDatastores(v.Get("kind")),
		parseErr:     parseErr,
		judge: func() error {
			if err := agg.refuse(base.AggregationMethod); err != nil {
				return err
			}
			return s.checkEmptyDatastoreRead(emptyDatastoreRead(base, metricFor))
		},
	}
	if instance != instanceUnread {
		read.arguments = instanceArguments(parseErr, instance == instanceTaken, v, scopeReq)
	}
	resolved, err := s.openMetricRead(r.Context(), read)
	if err != nil {
		return nil, restNotFound(err)
	}
	series, err := s.datastoreSeries(r.Context(), base, agg, scopeReq, namedByBoth(resolved, v), metricFor, instances)
	if err != nil {
		return nil, err
	}
	return toRenderMetrics(series), nil
}

// parseTimeWindow parses the startTime/endTime/resolutionSeconds query params
// shared by every metrics REST endpoint (App-scoped and datastore-scoped
// alike) into a MetricQuery's window fields.
func parseTimeWindow(v url.Values) (start, end time.Time, resolution time.Duration, err error) {
	if start, end, err = parseRESTWindow(v); err != nil {
		return time.Time{}, time.Time{}, 0, err
	}
	if resolution, err = parseRESTResolution(v); err != nil {
		return time.Time{}, time.Time{}, 0, err
	}
	return start, end, resolution, nil
}

// parseRESTWindow reads startTime and endTime as Render's live /metrics reads
// do, every one of the 26 that take a window alike (read 2026-12-25, w6/407):
// one value each (core.FilterSingleValue), and a UTC time as Go's time.Parse
// reads it in core.FilterTimeLayout, so a blank one, a date alone, a time with no
// zone or one with an offset, `+00:00` and `-01:00` included (read
// 2026-12-26, w6/419), or a day the month does not have does not parse
// (core.UnparsedFilterInput). An absent bound is open.
func parseRESTWindow(v url.Values) (start, end time.Time, err error) {
	if start, err = parseRESTTime(v, "startTime"); err != nil {
		return time.Time{}, time.Time{}, err
	}
	if end, err = parseRESTTime(v, "endTime"); err != nil {
		return time.Time{}, time.Time{}, err
	}
	return start, end, nil
}

func parseRESTTime(v url.Values, field string) (time.Time, error) {
	value, ok, err := core.FilterSingleValue(v, field)
	if !ok || err != nil {
		return time.Time{}, err
	}
	t, err := time.Parse(core.FilterTimeLayout, value)
	if err != nil {
		return time.Time{}, core.UnparsedFilterInput(field, value)
	}
	return t, nil
}

// CheckRESTWindow refuses the startTime and endTime of a REST /metrics read
// as parseRESTWindow does, which the REST gate judges in Render's place.
func CheckRESTWindow(v url.Values) error {
	_, _, err := parseRESTWindow(v)
	return err
}

// Render's REST refusal of a resolutionSeconds under 30 (read live
// 2026-12-24, w6/388).
var errResolutionUnder30 = core.BadRequestSentence("resolutionSeconds must be >= 30")

// parseRESTResolution reads resolutionSeconds as Render's live /metrics reads
// do, bandwidth's and bandwidth-sources' included (read 2026-12-24, w6/388):
// one value (core.FilterSingleValue), and a base-10 integer of 64 bits, so a
// blank one, a decimal point (60.0), an exponent (1e2) or a space, which is
// what `%2B` reads as (the gate's decodeFilterQuery), does not parse
// (core.UnparsedFilterInput), while `+30`, sent as `%252B30`, reads (read
// 2026-12-26, w6/419). Render makes the step a 64-bit
// count of nanoseconds, which wraps past about 292 years, and refuses one
// under 30 seconds (errResolutionUnder30): -1 and 9223372036854775807 alike,
// while 18446744104 wraps to 30.29 seconds and reads. Go's multiplication wraps as
// Render's does. A step is clamped to maxResolutionSeconds and rounded to
// whole seconds (stepSeconds). It answers 0, the read's default, when the
// read names none.
func parseRESTResolution(v url.Values) (time.Duration, error) {
	value, ok, err := core.FilterSingleValue(v, "resolutionSeconds")
	if !ok || err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, core.UnparsedFilterInput("resolutionSeconds", value)
	}
	step := time.Duration(n) * time.Second
	if step < minResolutionSeconds*time.Second {
		return 0, errResolutionUnder30
	}
	return min(step, maxResolutionSeconds*time.Second).Round(time.Second), nil
}

// CheckRESTResolution refuses the resolutionSeconds of a REST /metrics read as
// parseRESTResolution does, which the REST gate judges in Render's place.
func CheckRESTResolution(v url.Values) error {
	_, err := parseRESTResolution(v)
	return err
}

// RESTResolutionParses reports whether a REST /metrics read's resolutionSeconds
// parses, one under 30 included: Render judges an aggregateBy after one that
// does not and before one under 30 (read live 2026-12-24, w6/358, w6/388).
func RESTResolutionParses(v url.Values) bool {
	err := CheckRESTResolution(v)
	return err == nil || err == errResolutionUnder30
}

// parseResolutionSeconds validates a caller-supplied step in seconds against
// minSeconds (30 on MCP; 1 on GraphQL so dashboard 15 s and custom-range
// presets keep working; REST reads Render's integer, parseRESTResolution),
// rejects NaN and ±Inf, rounds
// fractional values to the nearest whole second, and clamps to
// maxResolutionSeconds so converting to time.Duration cannot overflow int64.
func parseResolutionSeconds(param string, v, minSeconds float64) (time.Duration, error) {
	// !(v >= minSeconds) also refuses NaN, which compares false with everything.
	if !(v >= minSeconds) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%w: %s must be a number of at least %g", core.ErrBadRequest, param, minSeconds)
	}
	return time.Duration(math.Round(min(v, maxResolutionSeconds))) * time.Second, nil
}

// Render's document types resolutionSeconds as a number of at least 30, and
// MCP takes one so, 60.0, 1e2 and 90.5 included (w8/351); Render's live REST
// reads take an integer alone (parseRESTResolution, w6/388). Prometheus and
// Loki take the step in whole seconds (stepSeconds), so a fractional value is
// rounded to the nearest second once, here. Render's spec sets no maximum;
// maxResolutionSeconds (about 31 years, longer than any retention, so a
// longer step selects no other samples) only keeps the conversion to
// time.Duration from overflowing.
const (
	minResolutionSeconds = 30
	maxResolutionSeconds = 1e9
)

// parseDatastoreMetricParams maps a datastore-metric query string onto a
// ScopeRequest plus a base DatastoreMetricQuery, reading aggregationMethod as
// agg does once the window parses. `kind` is a bex extension; when empty,
// each resource's id prefix decides (datastoreKindFor) so mixed resource
// lists work on Render's disk-usage, disk-capacity, and active-connections
// endpoints (w34/m589, w4/m596).
func parseDatastoreMetricParams(r *http.Request, agg restAggregation) (savedsearch.ScopeRequest, DatastoreMetricQuery, error) {
	v := restQuery(r)
	start, end, resolution, err := parseTimeWindow(v)
	if err != nil {
		return savedsearch.ScopeRequest{}, DatastoreMetricQuery{}, err
	}
	method, err := agg.parse(v)
	if err != nil {
		return savedsearch.ScopeRequest{}, DatastoreMetricQuery{}, err
	}
	return metricScopeFromQuery(v), DatastoreMetricQuery{
		Kind:  v.Get("kind"),
		Start: start, End: end, Resolution: resolution,
		Percentage:        v.Get("percentage") == "true",
		AggregationMethod: method,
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

// errQuantileRequired is Render's REST http-latency refusal of a read with no
// quantile (read live 2026-12-22, w6/342). MCP get_metrics reads 0.95 when its
// httpLatencyQuantile is omitted, as Render's MCP server sends it
// (pkg/metrics/repo.go), and GraphQL keeps that default.
var errQuantileRequired = core.BadRequestSentence("required parameter [quantile] not present")

// parseRESTStatusCode reads statusCode as Render's live http-requests,
// http-latency and filters/http take it (read 2026-12-22 and 2026-12-31,
// w6/342, w6/539): one value, a base-10 integer, which bex judges before any
// other parameter: `+200`, sent as `%252B200`, reads (read 2026-12-26,
// w6/419). A code outside 100-599, which no response carries, matches nothing
// (none).
func parseRESTStatusCode(v url.Values) (codes []string, none bool, err error) {
	value, ok, err := core.FilterSingleValue(v, "statusCode")
	if !ok || err != nil {
		return nil, false, err
	}
	code, parseErr := strconv.ParseInt(value, 10, 64)
	if parseErr != nil {
		return nil, false, core.UnparsedFilterInput("statusCode", value)
	}
	if code < 100 || code > 599 {
		return nil, true, nil
	}
	return []string{strconv.FormatInt(code, 10)}, false, nil
}

// CheckRESTStatusCode refuses the statusCode of a REST http-requests,
// http-latency or filters/http read as parseRESTStatusCode does. Render judges
// it before the scope, and in no fixed order beside another parameter it
// refuses, one its document does not declare included (read live 2026-12-31,
// w6/539), so the REST gate calls it first.
func CheckRESTStatusCode(v url.Values) error {
	_, _, err := parseRESTStatusCode(v)
	return err
}

// invalidValue is Render's REST refusal of a /metrics parameter whose value
// is not one it takes, `field <name> has invalid value: <v>` (read live
// 2026-12-23, w6/351). It repeats the value only when it is made of an id's
// characters (core.IDCharacters, ADR006).
func invalidValue(field, value string) error {
	msg := "field " + field + " has invalid value"
	if core.IDCharacters.MatchString(value) {
		msg += ": " + value
	}
	return core.BadRequestSentence(msg)
}

// parseRESTGroupBy reads aggregateBy as Render's live http-requests and
// http-latency take it (read 2026-12-23 and 2026-12-24, w6/351, w6/358):
// `statusCode` or `host`, spelled so, each value repeated or
// comma-separated, and the two together one breakdown by both. Any other, an
// empty one or `HOST` included, is refused as invalidValue naming it.
func parseRESTGroupBy(v url.Values) (string, error) {
	var status, host bool
	for _, value := range v["aggregateBy"] {
		for _, by := range strings.Split(value, ",") {
			switch by {
			case "statusCode":
				status = true
			case "host":
				host = true
			default:
				return "", invalidValue("aggregateBy", by)
			}
		}
	}
	switch {
	case status && host:
		return groupByStatusHost, nil
	case status:
		return groupByStatus, nil
	case host:
		return groupByHost, nil
	}
	return "", nil
}

// CheckRESTGroupBy refuses the aggregateBy of a REST http-requests or
// http-latency read as parseRESTGroupBy does, which the REST gate judges in
// Render's place.
func CheckRESTGroupBy(v url.Values) error {
	_, err := parseRESTGroupBy(v)
	return err
}

// parseRESTQuantiles reads http-latency's `quantile` as Render's live read
// does, in the query's order: each value repeated or comma-separated, a
// repeated one read again (read 2026-12-26, w6/419). A piece
// strconv.ParseFloat does not parse, a blank one included, is refused in
// Render's sentence (w6/342), before one outside 0 to 1, both included,
// which Render refuses in its own (read live 2026-12-25, w6/407): Inf, -Inf
// and infinity among them, while -0 and 0x1p-1 read. NaN, in any case, reads
// as a percentile no series has (MetricQuery.nanQuantilesOnly).
func parseRESTQuantiles(v url.Values) ([]float64, error) {
	if err := CheckRESTQuantilesParse(v); err != nil {
		return nil, err
	}
	var quantiles []float64
	for _, piece := range core.ListedValues(v, "quantile") {
		f, _ := strconv.ParseFloat(piece, 64)
		if !(f >= 0 && f <= 1) && !math.IsNaN(f) {
			return nil, errQuantileOutOfRange
		}
		quantiles = append(quantiles, f)
	}
	return quantiles, nil
}

// errQuantileOutOfRange answers before the scope, the resources' 404, the
// instance, the aggregationMethod and the window's order, as Render's does.
var errQuantileOutOfRange = core.BadRequestSentence("quantile must be between 0 and 1")

// CheckRESTQuantilesParse refuses a REST http-latency quantile that does not
// parse, as parseRESTQuantiles does, and leaves its range to the read: the
// REST gate judges it in the document's place, after the window.
func CheckRESTQuantilesParse(v url.Values) error {
	for _, piece := range core.ListedValues(v, "quantile") {
		if _, err := strconv.ParseFloat(piece, 64); err != nil {
			return core.UnparsedFilterInput("quantile", piece)
		}
	}
	return nil
}

// CheckRESTQuantiles refuses the quantile of a REST http-latency read as
// parseRESTQuantiles does: the REST gate judges an aggregateBy after it.
func CheckRESTQuantiles(v url.Values) error {
	_, err := parseRESTQuantiles(v)
	return err
}

// errInstanceNotAFilter is Render's REST refusal of `instance` on a read
// whose series have no instance: instance-count, cpu-target, memory-target,
// http-requests, http-latency, bandwidth, bandwidth-sources, replication-lag
// and the seven Postgres gauges answer any instance, a well-formed or an
// empty one included, with it (read live 2026-12-23 and 2026-12-24, w6/351,
// w6/358).
var errInstanceNotAFilter = core.BadRequestSentence("invalid filter for query name")

// instanceArgument is how a REST read that names an instance judges it among
// its arguments, given scopeErr from resolving its scope, where Render's live
// reads judge it: after a parameter that does not parse, a region alone or
// beside resources alone, and the 404 of a project or environment, and before
// a read that names nothing, a resource's 404 and the window (read live
// 2026-12-23 and 2026-12-24, w6/351, w6/358). A read that takes instances
// refuses an id of no instance's shape (checkInstanceIDs), here only when the
// scope did not resolve: a resolved read judges it beside the resources it
// resolved (checkRESTMetricArgs, datastoreSeries). Any other read refuses
// every instance (errInstanceNotAFilter). It is nil where the scope's refusal
// answers first, and argumentsBeforeResource orders it among the rest as a
// parameter that does not parse.
func instanceArgument(takes bool, v url.Values, scopeErr error, scope savedsearch.ScopeRequest) error {
	if !v.Has("instance") {
		return nil
	}
	if scopeErr != nil && (scope.Project != "" || scope.Environment != "" || scope.Refusal != nil || errors.Is(scopeErr, savedsearch.ErrMetricsRegionAlone)) {
		return nil
	}
	if !takes {
		return errInstanceNotAFilter
	}
	if scopeErr == nil {
		return nil
	}
	return checkInstanceIDs(v["instance"], scope.Resources)
}

// instanceArguments judges a REST read's arguments for metricRead: a
// parameter that does not parse, then its instance (instanceArgument).
func instanceArguments(parseErr error, takes bool, v url.Values, scope savedsearch.ScopeRequest) func(error) error {
	return func(scopeErr error) error {
		if parseErr != nil {
			return parseErr
		}
		return instanceArgument(takes, v, scopeErr, scope)
	}
}

// checkRESTMetricArgs refuses what Render's REST read judges once its
// parameters parse and before its window (read live 2026-12-22, w6/342): an
// instance id of no instance's shape, on a read that takes instances, an
// aggregationMethod the read does not take (agg, read live 2026-12-24,
// w6/m1168), and an http-latency read with no quantile. A read naming
// resources alone judges them before the resources' 404, and one naming a
// project or environment after the scope's (argumentsBeforeResource).
func checkRESTMetricArgs(q MetricQuery, agg restAggregation, resources []string) error {
	if instanceFilterSupported(q.Metric) {
		if err := checkInstanceIDs(q.Instances, resources); err != nil {
			return err
		}
	}
	if err := agg.refuse(q.AggregationMethod); err != nil {
		return err
	}
	if q.Metric == MetricHTTPLatency && len(q.restQuantiles) == 0 {
		return errQuantileRequired
	}
	return nil
}

// notFoundNamed is the 404 of a resource a /metrics read names, kept with the
// name the read gave it. REST answers it in Render's sentence (restNotFound),
// and so does MCP get_metrics for its resourceId (renderMetricNotFound).
// GraphQL answers the 404 as it is.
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
	if !errors.As(err, &named) {
		return err
	}
	if !core.IDCharacters.MatchString(named.name) {
		return core.ErrNotFound
	}
	return core.NotFoundSentence("not found: " + named.name)
}

// restScopeNotFound is Render's REST answer to a project or environment a
// /metrics read names that it cannot find, on every read, filters/path
// included: 404 `not found: project: <id>` or `not found: environment: <id>`,
// for one that exists nowhere and for an environment outside the project the
// read names alike (read live 2026-12-23, w6/351); and to a resource it names
// beside a project or environment that does not hold it, `not found: <id>`,
// whether it exists in another project, outside any or nowhere (read live
// 2026-12-23, w6/356). Every such refusal reads alike, so the sentence tells
// a caller nothing the status did not, and a scope the caller may not view
// still answers 403. It repeats the id only when it is made of an id's
// characters (core.IDCharacters, ADR006).
func restScopeNotFound(err error) error {
	var scope *savedsearch.ScopeNotFound
	if !errors.As(err, &scope) {
		return err
	}
	msg := "not found"
	if scope.Kind != "" {
		msg += ": " + scope.Kind
	}
	if core.IDCharacters.MatchString(scope.ID) {
		msg += ": " + scope.ID
	}
	return core.NotFoundSentence(msg)
}

// parseMetricParams maps Render's metrics query string onto a ScopeRequest + a
// MetricQuery.
func parseMetricParams(r *http.Request) (savedsearch.ScopeRequest, MetricQuery, error) {
	v := restQuery(r)
	statusCodes, statusNone, err := parseRESTStatusCode(v)
	if err != nil {
		return savedsearch.ScopeRequest{}, MetricQuery{}, err
	}

	hosts, paths := nonEmptyValues(v["host"]), nonEmptyValues(v["path"])
	q := MetricQuery{
		StatusCodes:           statusCodes,
		statusCodeMatchesNone: statusNone,
		Hosts:                 hosts,
		Paths:                 paths,
		blankHosts:            len(v["host"]) - len(hosts),
		blankPaths:            len(v["path"]) - len(paths),
		Percentage:            v.Get("percentage") == "true",
		Instances:             v["instance"],
	}

	start, end, resolution, err := parseTimeWindow(v)
	if err != nil {
		return savedsearch.ScopeRequest{}, MetricQuery{}, err
	}
	q.Start, q.End, q.Resolution = start, end, resolution
	// Once the window parses, as Render's reads judge it (read live
	// 2026-12-24, w6/m1168).
	if q.AggregationMethod, err = parseAggregationMethod(v); err != nil {
		return savedsearch.ScopeRequest{}, MetricQuery{}, err
	}

	if q.restQuantiles, err = parseRESTQuantiles(v); err != nil {
		return savedsearch.ScopeRequest{}, MetricQuery{}, err
	}
	if q.restQuantiles != nil {
		q.Quantiles = normalizeQuantiles(q.restQuantiles)
	}
	if len(q.Quantiles) == 1 {
		q.Quantile = q.Quantiles[0]
		q.QuantileSet = true
	}
	// After the quantile, as Render's http-latency judges it (read live
	// 2026-12-24, w6/358).
	if q.GroupBy, err = parseRESTGroupBy(v); err != nil {
		return savedsearch.ScopeRequest{}, MetricQuery{}, err
	}
	if method := v.Get("aggregateAllMethod"); method != "" {
		replica, parseErr := parseReplicaAggregate(method)
		if parseErr != nil {
			return savedsearch.ScopeRequest{}, MetricQuery{}, parseErr
		}
		q.ReplicaAggregate = replica
	}

	return metricScopeFromQuery(v), q, nil
}
