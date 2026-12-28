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
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// project.go reads a project's Service Metrics view (w3/m508,
// docs/ADR010-observability.md § Project views): one chart for every resource
// the view's filter document keeps, read in one request. The server resolves
// the scope as a log view's (w3/m505), reads each resource through the same
// Metrics verb a service page reads (so its plan gates, retention floor and
// creation floor apply per resource), and groups the result as Render's
// metrics-view group-by does: one series per resource, per status code, or one
// for the whole scope.

// ProjectResources lists a project's resources to a caller who may view the
// project, and the project's workspace; projects.Service satisfies it, as it
// does for the log views.
type ProjectResources interface {
	ProjectLogResources(ctx context.Context, projectID string) (workspaceID string, resources []savedsearch.Resource, err error)
	ProjectScopeResources(ctx context.Context, projectID, environmentID string) (workspaceID string, resources []savedsearch.Resource, err error)
}

// maxMetricResources is Render's per-request resource cap on every /metrics/*
// endpoint except bandwidth-sources (which caps at 30), enforced with 400
// `too_many_resources` once every resource named is found (w4/m596, w6/418,
// checkResourceCount).
const maxMetricResources = 50

// keepMetricResource reports whether a resource of r's kind applies to metric
// when a metrics query is scoped by project or environment without an explicit
// `resource` filter.
func keepMetricResource(metric string) func(savedsearch.Resource) bool {
	if isPostgresOnlyMetric(metric) {
		return func(r savedsearch.Resource) bool { return r.Type == savedsearch.KindPostgres }
	}
	return func(r savedsearch.Resource) bool {
		switch metric {
		case MetricCPU, MetricMemory, MetricCPULimit, MetricMemoryLimit:
			return r.Type != appv1alpha1.TypeStaticSite
		case MetricCPUTarget, MetricMemoryTarget, MetricInstanceCount:
			return r.Type != appv1alpha1.TypeStaticSite && r.Type != savedsearch.KindPostgres && r.Type != savedsearch.KindKeyValue
		case MetricHTTPRequests, MetricHTTPLatency:
			return r.Type == "" || r.Type == appv1alpha1.TypeWebService || r.Type == appv1alpha1.TypeStaticSite
		case MetricBandwidth:
			return r.Type != savedsearch.KindPostgres && r.Type != savedsearch.KindKeyValue
		case MetricDisk, MetricDiskCapacity:
			return r.Type != appv1alpha1.TypeStaticSite
		case MetricKVMemory, MetricKVConnections:
			return r.Type == savedsearch.KindKeyValue
		case MetricMemoryRSS, MetricMemoryCache:
			return r.Type == savedsearch.KindPostgres || r.Type == savedsearch.KindKeyValue
		case MetricDiskActivity:
			return r.Type != appv1alpha1.TypeStaticSite
		case MetricDiskOperations:
			return r.Type != appv1alpha1.TypeStaticSite && r.Type != savedsearch.KindKeyValue
		default:
			return true
		}
	}
}

func keepActiveConnectionsResource(r savedsearch.Resource) bool {
	return r.Type == savedsearch.KindPostgres || r.Type == savedsearch.KindKeyValue
}

// keepBandwidthService is the scope Render's REST /metrics/bandwidth reads,
// and so MCP's bandwidth_usage, which forwards it: services but cron jobs, as
// Render's environment and project reads leave its running cron jobs out
// (read live 2026-12-22, w6/330). bandwidth-sources and GraphQL keep them.
func keepBandwidthService(r savedsearch.Resource) bool {
	return keepMetricResource(MetricBandwidth)(r) && r.Type != appv1alpha1.TypeCronJob
}

// keepRESTMetricResource is keepMetricResource for Render's REST reads, and so
// for MCP get_metrics, which forwards them: bandwidth's scope
// (keepBandwidthService), and on instance-count a Postgres beside the
// services, as Render's project and environment reads answer the ones they
// hold (read live 2026-12-28, w6/455). GraphQL charts services' alone.
func keepRESTMetricResource(metric string) func(savedsearch.Resource) bool {
	switch metric {
	case MetricBandwidth:
		return keepBandwidthService
	case MetricInstanceCount:
		return func(r savedsearch.Resource) bool { return !instancesNotCounted(r.Type) }
	}
	return keepMetricResource(metric)
}

// metricResourcePredicate reports whether a resource in a project or
// environment scope applies to metricType (Render MCP or internal spelling).
func metricResourcePredicate(metricType string) func(savedsearch.Resource) bool {
	if metricType == renderActiveConnections {
		return keepActiveConnectionsResource
	}
	return keepMetricResource(metricIDFor(metricType))
}

// mcpMetricResourcePredicate is metricResourcePredicate for get_metrics, which
// reads REST's scopes (keepRESTMetricResource).
func mcpMetricResourcePredicate(metricType string) func(savedsearch.Resource) bool {
	if metricType == renderActiveConnections {
		return keepActiveConnectionsResource
	}
	return keepRESTMetricResource(metricIDFor(metricType))
}

func isMCPMetricType(metricType string) bool {
	return metricType == renderActiveConnections || isAppMetric(metricIDFor(metricType))
}

// unionMetricResourcePredicate retains a project/environment resource if any
// known metricType in metricTypes applies to it.
func unionMetricResourcePredicate(metricTypes []string) func(savedsearch.Resource) bool {
	preds := make([]func(savedsearch.Resource) bool, 0, len(metricTypes))
	for _, mt := range metricTypes {
		if isMCPMetricType(mt) {
			preds = append(preds, mcpMetricResourcePredicate(mt))
		}
	}
	return func(r savedsearch.Resource) bool {
		for _, p := range preds {
			if p(r) {
				return true
			}
		}
		return false
	}
}

// hasPaths reports whether Render's REST filters/path finds a resource of r's
// type: it answers a Postgres and a cron job, running or suspended, as an id
// that exists nowhere, named alone, and as one the project or environment
// does not hold beside it, held or not (read live 2026-12-27 and 2026-12-28,
// w6/455). A Key Value, which the account read has none of, answers as the
// Postgres does.
func hasPaths(r savedsearch.Resource) bool {
	switch r.Type {
	case appv1alpha1.TypeCronJob, savedsearch.KindPostgres, savedsearch.KindKeyValue:
		return false
	}
	return true
}

func keepFilterResource(httpOnly bool) func(savedsearch.Resource) bool {
	if httpOnly {
		return func(r savedsearch.Resource) bool {
			return r.Type == "" || r.Type == appv1alpha1.TypeWebService || r.Type == appv1alpha1.TypeStaticSite
		}
	}
	return func(r savedsearch.Resource) bool {
		return r.Type != appv1alpha1.TypeStaticSite
	}
}

// loadMetricScopeResources authorizes a project or environment metrics scope
// before any region, filter document, or query option is judged.
func (s *Service) loadMetricScopeResources(ctx context.Context, projectID, environmentID string) (string, []savedsearch.Resource, error) {
	if s.Projects == nil {
		return "", nil, ErrProjectMetricsUnavailable
	}
	workspace, all, err := s.Projects.ProjectScopeResources(ctx, projectID, environmentID)
	if err != nil {
		return "", nil, s.unresolvedScope(ctx, err)
	}
	if err := s.authorizeScopeActivity(ctx, workspace); err != nil {
		return "", nil, err
	}
	return workspace, all, nil
}

// errBlankResource answers a REST read naming a blank `resource` or
// `service` alone (metricScopeFromQuery) as Render answers it, a resource
// that exists nowhere (read live 2026-12-23, w6/348): 404 `not found: ` from
// restNotFound, and `not found` on filters/path, which names no resource in
// its 404. Every scope check before the lookup holds first, a region alone
// included. Beside a project or environment a blank one is a resource the
// scope does not hold (savedsearch.FilterScope), `not found: ` on every read,
// filters/path included (read live 2026-12-23, w6/356).
var errBlankResource = namedNotFound("", core.NotFoundSentence("not found"))

// authorizeScopeActivity refuses a project-wide metrics read to a caller
// without can_view_activity on the project's workspace (w9/m621), before any
// per-resource read can turn the refusal into an empty answer.
func (s *Service) authorizeScopeActivity(ctx context.Context, workspace string) error {
	return s.AuthorizeOnOwner(core.WithAuditVerb(ctx, AuditVerbMetrics), core.RelCanViewActivity, workspace, "project")
}

// unresolvedScope is the answer to a project or environment scope that did not
// load, for loadErr. One that exists nowhere has no workspace for
// authorizeScopeActivity to judge, so the caller needs can_view_activity in
// the workspace they act in before they read its not-found. One outside a
// workspace the request names keeps ADR072's not-found: the projects read has
// already recorded that denial.
func (s *Service) unresolvedScope(ctx context.Context, loadErr error) error {
	if errors.Is(loadErr, core.ErrNotFound) && !errors.Is(loadErr, core.ErrNotInNamedWorkspace) {
		if err := s.AuthorizeAs(ctx, AuditVerbMetrics, core.RelCanViewActivity); err != nil {
			return err
		}
	}
	return loadErr
}

// readableMetricResourceIDs drops resources in a project/environment scope that
// are unreadable or deleted so filter endpoints never fail or leak them.
func (s *Service) readableMetricResourceIDs(ctx context.Context, resources []savedsearch.Resource) ([]string, error) {
	if len(resources) == 0 {
		return nil, nil
	}
	ctx = core.WithAuditVerb(ctx, AuditVerbMetrics)
	verdicts := make([]error, len(resources))
	var g errgroup.Group
	g.SetLimit(maxConcurrentProjectReads)
	for i, r := range resources {
		g.Go(func() error {
			_, _, verdicts[i] = s.authorizeProjectResource(ctx, r)
			return nil
		})
	}
	_ = g.Wait()
	out := make([]string, 0, len(resources))
	for i, err := range verdicts {
		switch {
		case err == nil:
			out = append(out, resources[i].ID)
		case unreadable(err):
		default:
			return nil, err
		}
	}
	return out, nil
}

// ErrProjectMetricsUnavailable answers a project read when no project listing
// is wired (no control-plane store).
var ErrProjectMetricsUnavailable = core.Unavailable("project metrics views need the projects store")

// maxProjectMetricResources bounds the resources one view charts: a log
// view's cap until w4/m886 raised that to Render's 100. Render's own value for
// its project metrics view is unverified.
const maxProjectMetricResources = 20

// ProjectViewTooLargeCode is the coded refusal of a view past
// maxProjectMetricResources: params {resources, limit}, so a client names both.
const ProjectViewTooLargeCode = "PROJECT_VIEW_TOO_LARGE"

// maxConcurrentProjectReads bounds the resources read at once.
const maxConcurrentProjectReads = 8

// Render's metrics-view group-by (its dashboard bundle's enum).
const (
	ProjectGroupByNone       = "NONE"
	ProjectGroupByResource   = "RESOURCE"
	ProjectGroupByStatusCode = "STATUS_CODE"
)

// What a project read did with each resource in its scope.
const (
	// ProjectResourceCharted: read; its series (none when it had no data in
	// the window) are in the answer.
	ProjectResourceCharted = "CHARTED"
	// ProjectResourceNotCharted: the metric has no series for the resource's
	// type (a static site's CPU, a worker's requests, a datastore's instances).
	ProjectResourceNotCharted = "NOT_CHARTED"
	// ProjectResourceFailed: its read failed. It contributes nothing to the
	// series, never a zero.
	ProjectResourceFailed = "FAILED"
)

// ProjectMetricQuery is one chart of a project's Service Metrics view.
type ProjectMetricQuery struct {
	Project string
	// FilterDocument is the view's filter document as decoded JSON; nil is
	// Render's empty default (every resource of the project).
	FilterDocument any
	// Region is the region the view's Region picker names (w8/427), Render's
	// REGION filter beside PROJECT; "" reads every region (w10/m1020).
	Region     string
	Metric     string
	Start, End time.Time
	Resolution time.Duration
	// Quantiles are the http_latency percentiles (empty: the default).
	Quantiles []float64
	// GroupBy is a ProjectGroupBy* value; "" is RESOURCE.
	GroupBy string
}

// ProjectMetricResource is one readable resource of the view (its id, shown
// name, type and environment, as savedsearch.Resource) and what the read did
// with it.
type ProjectMetricResource struct {
	ID            string
	Name          string
	Type          string
	EnvironmentID string
	Status        string
}

// ProjectMetrics is a project chart: its series, grouped, and every resource
// of the view the caller may read, in the project's order. A resource the
// caller may not read is absent, never named.
type ProjectMetrics struct {
	Series    []QuantileSeries
	Resources []ProjectMetricResource
}

// projectMetricIDs are the charts a Service Metrics view draws.
var projectMetricIDs = []string{MetricCPU, MetricMemory, MetricInstanceCount, MetricHTTPRequests, MetricHTTPLatency, MetricBandwidth}

// chartsResource reports whether metric has series for r's type: CPU and
// memory for everything with a process (a datastore's own container
// included), instances for services that run them, requests and response
// times for what the public edge serves, bandwidth for every service.
func chartsResource(metric string, r savedsearch.Resource) bool {
	switch r.Type {
	case savedsearch.KindPostgres, savedsearch.KindKeyValue:
		return metric == MetricCPU || metric == MetricMemory
	case appv1alpha1.TypeStaticSite:
		return metric == MetricHTTPRequests || metric == MetricHTTPLatency || metric == MetricBandwidth
	case "", appv1alpha1.TypeWebService:
		return true
	default: // private services, background workers and cron jobs
		return metric != MetricHTTPRequests && metric != MetricHTTPLatency
	}
}

// AuditVerbMetrics is the verb a project chart's reads record: each is a
// Metrics read of one resource, and the project's own listing authorizes as
// projects.ProjectLogResources. bandwidthSources' hourly reads record it too.
const (
	AuditVerbMetrics               = "metrics.Metrics"
	AuditVerbMetricsFilters        = "metrics.MetricsFilters"
	AuditVerbPathFilterSuggestions = "metrics.PathFilterSuggestions"
)

// loadProjectMetricsResources authorizes a project Service Metrics view read
// before any metric name, window, groupBy, region, or filterDocument is judged.
func (s *Service) loadProjectMetricsResources(ctx context.Context, project string) (string, []savedsearch.Resource, error) {
	if s.Projects == nil {
		return "", nil, ErrProjectMetricsUnavailable
	}
	workspace, all, err := s.Projects.ProjectLogResources(ctx, project)
	if err != nil {
		return "", nil, s.unresolvedScope(ctx, err)
	}
	if err := s.authorizeScopeActivity(ctx, workspace); err != nil {
		return "", nil, err
	}
	return workspace, all, nil
}

// projectMetrics answers GraphQL projectMetrics: one chart of q.Project's
// Service Metrics view, bandwidth in MB. parseErr is the refusal of a query
// that did not parse. The project resolves (and authorizes) before parseErr,
// the metric, groupBy, window, region or filter document is judged, like the
// REST project-scope reads: an unauthorized caller reads the scope's refusal,
// never an argument's 400 naming which argument was wrong.
func (s *Service) projectMetrics(ctx context.Context, q ProjectMetricQuery, parseErr error) (ProjectMetrics, error) {
	ctx = core.WithRequestMemo(core.WithAuditVerb(ctx, AuditVerbMetrics))
	resolved, err := s.openMetricRead(ctx, metricRead{
		scope:      savedsearch.ScopeRequest{Project: q.Project},
		view:       true,
		parseErr:   parseErr,
		scopeFirst: true,
	})
	if err != nil {
		return ProjectMetrics{}, err
	}
	result, err := s.runProjectMetrics(ctx, resolved.WorkspaceID, resolved.Resources, q)
	if err == nil && q.Metric == MetricBandwidth {
		for i := range result.Series {
			bandwidthInMB(&result.Series[i].MetricSeries)
		}
	}
	return result, err
}

func (s *Service) runProjectMetrics(ctx context.Context, workspace string, all []savedsearch.Resource, q ProjectMetricQuery) (ProjectMetrics, error) {
	ctx = core.WithAuditVerb(ctx, AuditVerbMetrics)
	var err error
	if !slices.Contains(projectMetricIDs, q.Metric) {
		return ProjectMetrics{}, fmt.Errorf("%w: a project metrics view's metric must be one of %s", core.ErrBadRequest, strings.Join(projectMetricIDs, "|"))
	}
	groupBy, err := projectGroupBy(q.GroupBy, q.Metric)
	if err != nil {
		return ProjectMetrics{}, err
	}
	if err := core.ValidateQueryRange(q.Start, q.End); err != nil {
		return ProjectMetrics{}, err
	}
	if err := resourcemeta.CheckRequestedRegion(q.Region); err != nil {
		return ProjectMetrics{}, err
	}
	doc := savedsearch.Default()
	if q.FilterDocument != nil {
		if doc, err = savedsearch.ParseValue(q.FilterDocument, savedsearch.TypeMetrics); err != nil {
			return ProjectMetrics{}, err
		}
	}
	// Every region the view keeps, or only the one its Region picker names
	// (w8/427): every resource runs in bex's one data center, so a view whose
	// resources name several regions is read whole (ADR128, w10/m1020), where
	// Render's docs say a project's services "must be in the same region to
	// appear".
	scoped := savedsearch.InRegion(doc.Scope(savedsearch.TypeMetrics, all), q.Region)
	if len(scoped) > maxProjectMetricResources {
		return ProjectMetrics{}, core.NewBadRequestError(ProjectViewTooLargeCode,
			fmt.Sprintf("%s: this view charts %d resources, and one project metrics query reads at most %d; narrow it with an Environment, Resource or Resource Type filter", core.ErrBadRequest, len(scoped), maxProjectMetricResources),
			map[string]any{"resources": len(scoped), "limit": maxProjectMetricResources})
	}
	if err := checkQuantileRange(MetricQuery{Quantiles: q.Quantiles}); err != nil {
		return ProjectMetrics{}, err
	}
	charted := 0
	for _, r := range scoped {
		if chartsResource(q.Metric, r) {
			charted++
		}
	}
	// One window for every resource, so each one's series share the grid the
	// groups add up on. Validate capStart + checkReadWindow once up front so an
	// empty scope (or one with zero charted resources) refuses invalid windows
	// identically to a populated one (w34-routine/033).
	start, err := s.capStart(q.Start, q.End)
	if err != nil {
		return ProjectMetrics{}, err
	}
	mq := MetricQuery{Metric: q.Metric, Start: start, End: q.End, Resolution: q.Resolution, Quantiles: q.Quantiles, reads: charted}.normalized(s.Now())
	if _, err := checkMetricWindow(mq); err != nil {
		return ProjectMetrics{}, err
	}
	// Response times are a Pro-and-higher feature (w8/m138): the workspace's
	// refusal, once, even when no resource of the scope serves requests —
	// judged after every pure validation above, so an invalid view answers
	// its own 400 on any plan, as a service read's does.
	if q.Metric == MetricHTTPLatency {
		if err := s.RequirePlanFeature(ctx, workspace, core.FeatureLatencyMetrics); err != nil {
			return ProjectMetrics{}, err
		}
	}
	if groupBy == ProjectGroupByStatusCode {
		mq.GroupBy = groupByStatus
	}
	reads := make([]projectRead, len(scoped))
	var g errgroup.Group
	g.SetLimit(maxConcurrentProjectReads)
	for i, r := range scoped {
		g.Go(func() error {
			reads[i] = s.readProjectResource(ctx, mq, r)
			return nil
		})
	}
	_ = g.Wait()

	out := ProjectMetrics{Series: []QuantileSeries{}, Resources: []ProjectMetricResource{}}
	var firstFailure error
	read := make([]projectRead, 0, len(reads))
	for i, rd := range reads {
		status := ProjectResourceCharted
		switch err := rd.err; {
		case err == nil && !rd.charted:
			status = ProjectResourceNotCharted
		case err == nil:
			read = append(read, rd)
		case unreadable(err):
			continue // unreadable or gone: never named
		case errors.Is(err, core.ErrBadRequest) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
			return ProjectMetrics{}, err // the request's own fault, the same for every resource
		default:
			status = ProjectResourceFailed
			if firstFailure == nil {
				firstFailure = err
			}
			if !errors.Is(err, core.ErrUnavailable) { // a backend not wired is no news
				log.Printf("metrics: project %s %s read of %s failed: %v", q.Project, q.Metric, scoped[i].ID, err)
			}
		}
		r := scoped[i]
		out.Resources = append(out.Resources, ProjectMetricResource{ID: r.ID, Name: r.Name, Type: r.Type, EnvironmentID: r.EnvironmentID, Status: status})
	}
	// Nothing read and something failed: the read failed, with that failure's
	// own error (no metrics backend, throttled), as a service page's would.
	if len(read) == 0 && firstFailure != nil {
		return ProjectMetrics{}, firstFailure
	}
	out.Series = groupProjectSeries(groupBy, read)
	return out, nil
}

// projectGroupBy validates a group-by against the metric: a status code
// groups requests only, and percentiles do not add up across resources.
func projectGroupBy(groupBy, metric string) (string, error) {
	switch groupBy {
	case "", ProjectGroupByResource:
		return ProjectGroupByResource, nil
	case ProjectGroupByNone:
		if metric == MetricHTTPLatency {
			return "", fmt.Errorf("%w: groupBy %s does not apply to %s: response time percentiles do not add up across resources; group by %s", core.ErrBadRequest, ProjectGroupByNone, metric, ProjectGroupByResource)
		}
		return groupBy, nil
	case ProjectGroupByStatusCode:
		if metric != MetricHTTPRequests {
			return "", fmt.Errorf("%w: groupBy %s applies only to %s", core.ErrBadRequest, ProjectGroupByStatusCode, MetricHTTPRequests)
		}
		return groupBy, nil
	}
	return "", fmt.Errorf("%w: groupBy must be one of %s|%s|%s", core.ErrBadRequest, ProjectGroupByNone, ProjectGroupByResource, ProjectGroupByStatusCode)
}

// projectRead is one resource's part of a project read.
type projectRead struct {
	id      string
	charted bool
	series  []QuantileSeries
	err     error
}

// readProjectResource reads r's series through the verb its own page reads,
// or, for a type the metric does not chart, only checks the caller may read
// it, so the answer names it without reading anything.
func (s *Service) readProjectResource(ctx context.Context, q MetricQuery, r savedsearch.Resource) projectRead {
	out := projectRead{id: r.ID, charted: chartsResource(q.Metric, r)}
	if !out.charted {
		_, _, out.err = s.authorizeProjectResource(ctx, r)
		return out
	}
	q.App = r.ID
	if core.IsDatastoreResource(r.ID) {
		series, err := s.datastoreAppMetric(ctx, q, r.ID)
		for _, ser := range series {
			out.series = append(out.series, QuantileSeries{MetricSeries: ser})
		}
		out.err = err
		return out
	}
	out.series, out.err = s.MetricsWithQuantiles(ctx, q)
	return out
}

// authorizeProjectResource is the view check a read of r would make, and
// answers the id r resolves to (a service's own, whichever form of its name
// r.ID is) and the workspace that holds it.
func (s *Service) authorizeProjectResource(ctx context.Context, r savedsearch.Resource) (id, workspace string, err error) {
	switch r.Type {
	case savedsearch.KindPostgres:
		db, err := s.AuthorizeDatabase(ctx, core.RelCanViewActivity, postgresName(r.ID))
		if err != nil {
			return "", "", err
		}
		_, err = postgresTargetOf(db, r.ID)
		return r.ID, db.Labels[core.LabelTenant], err
	case savedsearch.KindKeyValue:
		kv, err := s.AuthorizeKeyValue(ctx, core.RelCanViewActivity, r.ID)
		if err != nil {
			return "", "", err
		}
		return r.ID, kv.Labels[core.LabelTenant], core.NotFoundIfDeleting(kv)
	default:
		app, err := s.AuthorizeApp(ctx, core.RelCanViewActivity, r.ID)
		if err != nil {
			return "", "", err
		}
		return core.AppPublicID(app), app.Labels[core.LabelTenant], nil
	}
}

// namedResources authorizes every explicit resource a read names with no
// project or environment before any adapter judges caller-supplied windows or
// filter arguments, and answers the canonical id each resolves to, by which
// openMetricRead reads a service named by its srv- id and by its name once,
// whatever regions they name (w10/m1020). A single typed resource id is
// authorized in place and kept as named. It answers the workspace that holds
// them all (resolveNamed). A scope is authorized as it is listed.
func (s *Service) namedResources(ctx context.Context, resolved savedsearch.ResolvedScope) ([]string, string, error) {
	if resolved.Scoped || len(resolved.IDs) == 0 {
		return resolved.IDs, resolved.WorkspaceID, nil
	}
	ctx = core.WithAuditVerb(ctx, AuditVerbMetrics)
	resourceForID := func(id string) savedsearch.Resource {
		r := savedsearch.Resource{ID: id}
		switch kind, _ := ids.KindOf(id); {
		case kind == ids.KeyValue:
			r.Type = savedsearch.KindKeyValue
		case core.IsDatastoreResource(id): // a Postgres or one of its read replicas
			r.Type = savedsearch.KindPostgres
		}
		return r
	}
	if len(resolved.IDs) == 1 && !namesAService(resolved.IDs[0]) {
		_, workspace, err := s.authorizeProjectResource(ctx, resourceForID(resolved.IDs[0]))
		if err != nil {
			return nil, "", namedNotFound(resolved.IDs[0], err)
		}
		return resolved.IDs, workspace, nil
	}
	return resolveNamed(ctx, resolved.IDs, func(ctx context.Context, id string) (string, string, error) {
		return s.authorizeProjectResource(ctx, resourceForID(id))
	})
}

// resolveNamed is savedsearch.ResolveNamed for a metrics read: the id each of
// names, no two alike, resolves to, in their order, each authorized as
// authorize does, and the workspace that holds them all. Once every one is
// found, and before they are counted, resources of two workspaces are refused
// (errResourcesOfTwoWorkspaces).
func resolveNamed(ctx context.Context, names []string, authorize func(context.Context, string) (id, workspace string, err error)) ([]string, string, error) {
	var (
		mu         sync.Mutex
		workspaces []string
		byName     = make(map[string]string, len(names))
	)
	if _, err := savedsearch.ResolveNamed(ctx, names, func(ctx context.Context, name string) (string, error) {
		id, workspace, err := authorize(ctx, name)
		if err != nil {
			return "", namedNotFound(name, err)
		}
		mu.Lock()
		defer mu.Unlock()
		workspaces = append(workspaces, workspace)
		byName[name] = id
		return id, nil
	}); err != nil {
		return nil, "", err
	}
	resolved := make([]string, len(names))
	for i, name := range names {
		resolved[i] = byName[name]
	}
	workspace, err := oneWorkspace(workspaces, errResourcesOfTwoWorkspaces)
	return resolved, workspace, err
}

// namesAService reports whether resource names a service by its name rather
// than by an id.
func namesAService(resource string) bool {
	_, isID := ids.KindOf(resource)
	return !isID && !core.IsDatastoreResource(resource)
}

// namedDatastoreResources is namedResources for a datastore read
// (w9/m800/t004): every explicit resource is authorized under
// cmp.Or(baseKind, datastoreKindFor(id)) before its time window or filter
// arguments are judged. Kind/metric compatibility checks run afterwards in
// datastoreSeries, so a caller who may not read a resource never reads a
// refusal tied to it (argumentsBeforeResource answers only those that hold
// for every resource).
func (s *Service) namedDatastoreResources(ctx context.Context, resolved savedsearch.ResolvedScope, baseKind string) ([]string, string, error) {
	if resolved.Scoped || len(resolved.IDs) == 0 {
		return resolved.IDs, resolved.WorkspaceID, nil
	}
	authorize := func(ctx context.Context, id string) (string, string, error) {
		return s.authorizeDatastoreResourceID(ctx, cmp.Or(baseKind, datastoreKindFor(id)), id)
	}
	if len(resolved.IDs) == 1 {
		_, workspace, err := authorize(ctx, resolved.IDs[0])
		if err != nil {
			return nil, "", namedNotFound(resolved.IDs[0], err)
		}
		return resolved.IDs, workspace, nil
	}
	return resolveNamed(ctx, resolved.IDs, authorize)
}

// groupProjectSeries groups the resources' series as groupBy asks. RESOURCE
// is one series per resource (its instances added up; response times one per
// percentile), STATUS_CODE one per status code across every resource, NONE
// one for the whole scope. A resource with no data adds nothing.
func groupProjectSeries(groupBy string, reads []projectRead) []QuantileSeries {
	out := []QuantileSeries{}
	switch groupBy {
	case ProjectGroupByNone:
		var all []MetricSeries
		for _, rd := range reads {
			for _, ser := range rd.series {
				all = append(all, ser.MetricSeries)
			}
		}
		if sum, ok := sumSeries(map[string]string{}, all); ok {
			out = append(out, QuantileSeries{MetricSeries: sum})
		}
	case ProjectGroupByStatusCode:
		var all []QuantileSeries
		for _, rd := range reads {
			all = append(all, rd.series...)
		}
		out = append(out, sumByLabel(sourceStatusCodeLabel, all)...)
	default: // RESOURCE
		for _, rd := range reads {
			if len(rd.series) > 0 && rd.series[0].HasQuantile {
				// A percentile is the resource's own: one series per quantile.
				for _, ser := range rd.series {
					labels := map[string]string{LabelResource: rd.id}
					if quant, ok := ser.Labels["quantile"]; ok {
						labels["quantile"] = quant
					}
					ser.MetricSeries = MetricSeries{Labels: labels, Unit: ser.Unit, Points: ser.Points}
					out = append(out, ser)
				}
				continue
			}
			series := make([]MetricSeries, 0, len(rd.series))
			for _, ser := range rd.series {
				series = append(series, ser.MetricSeries)
			}
			if sum, ok := sumSeries(map[string]string{LabelResource: rd.id}, series); ok {
				out = append(out, QuantileSeries{MetricSeries: sum})
			}
		}
	}
	return out
}

// sumByLabel adds series up point by point per value of label, one series per
// value labelled with it alone, in the values' order.
func sumByLabel(label string, series []QuantileSeries) []QuantileSeries {
	byValue := map[string][]MetricSeries{}
	for _, ser := range series {
		v := ser.Labels[label]
		byValue[v] = append(byValue[v], ser.MetricSeries)
	}
	values := slices.Sorted(maps.Keys(byValue))
	out := make([]QuantileSeries, 0, len(values))
	for _, v := range values {
		if sum, ok := sumSeries(map[string]string{label: v}, byValue[v]); ok {
			out = append(out, QuantileSeries{MetricSeries: sum})
		}
	}
	return out
}

// sumSeries adds series point by point at each timestamp into one series
// labeled labels: a resource's instances, or several resources. A timestamp
// only some series have adds only theirs. false when there is no point.
func sumSeries(labels map[string]string, series []MetricSeries) (MetricSeries, bool) {
	byTS := map[string]float64{}
	unit := ""
	for _, ser := range series {
		if unit == "" {
			unit = ser.Unit
		}
		for _, p := range ser.Points {
			byTS[p.Timestamp] += p.Value
		}
	}
	if len(byTS) == 0 {
		return MetricSeries{}, false
	}
	timestamps := make([]string, 0, len(byTS))
	for ts := range byTS {
		timestamps = append(timestamps, ts)
	}
	sort.Strings(timestamps)
	points := make([]MetricPoint, 0, len(timestamps))
	for _, ts := range timestamps {
		points = append(points, MetricPoint{Timestamp: ts, Value: byTS[ts]})
	}
	return MetricSeries{Labels: labels, Unit: unit, Points: points}, true
}
