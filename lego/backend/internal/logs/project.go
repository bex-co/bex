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
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// project.go reads a project's log view (w3/m505, docs/ADR010-observability.md
// § Project views): the scope a view's filter document selects among the
// project's resources, resolved on the server on every read and every tail
// re-resolution, and read like a multi-resource `resource` query.

// ProjectResources lists a project's resources for its log views and Render's
// project-scoped log queries (w3/m505, w4/m596), to a caller who may view the
// project; projects.Service satisfies it. The workspace it answers is the
// project's.
type ProjectResources interface {
	ProjectLogResources(ctx context.Context, projectID string) (workspaceID string, resources []savedsearch.Resource, err error)
	ProjectScopeResources(ctx context.Context, projectID, environmentID string) (workspaceID string, resources []savedsearch.Resource, err error)
}

// AuditVerbQueryLogs is the verb a project view's reads record: each is a
// QueryLogs of one resource.
const AuditVerbQueryLogs = "logs.QueryLogs"

// ErrProjectLogsUnavailable answers a project-scoped read when no project
// listing is wired (no control-plane store).
var ErrProjectLogsUnavailable = core.Unavailable("project log views need the projects store")

// projectLogPageSize is Render's page for a project view (pageSize 50).
const projectLogPageSize = 50

// DefaultProjectRescopeInterval is how often a project tail re-resolves its
// scope, so a resource created in or moved into the project joins it.
const DefaultProjectRescopeInterval = 30 * time.Second

// projectView is a project-scoped read: the view type its log type names, the
// filter document, the project, and the region its Region picker names ("":
// none, which reads every region, w8/427, w10/m1020).
type projectView struct {
	project  string
	region   string
	viewType string
	doc      savedsearch.Document
}

// newProjectView reads a project-scoped query: its log type picks the view
// (app → Application Logs, the default; request → Request Logs), the filter
// document (nil = Render's empty default) is validated for that view, and its
// line filters join q, an IS_NOT one as a negated filter (w3/m523). A filter
// the caller sets beside the same field in the document is refused by name
// rather than silently widened or narrowed, whichever operator the view uses.
// region, Render's `region` beside `project` and `filterDocument` (w8/427),
// is one of Render's regions or "".
func newProjectView(project, region string, rawDoc any, q *LogQuery) (projectView, error) {
	if err := resourcemeta.CheckRequestedRegion(region); err != nil {
		return projectView{}, err
	}
	// A project view reads no sandbox group, so what only a group carries is
	// refused as any other read without one refuses it (w2/m1010).
	if err := q.refuseSandboxFilters(); err != nil {
		return projectView{}, err
	}
	v := projectView{project: project, region: region, viewType: savedsearch.TypeApplicationLogs}
	switch {
	case q.noType:
		// The type names the view, so one that names no view is refused as
		// type=build is.
		return projectView{}, fmt.Errorf("%w: a project log view reads type=%s or type=%s", core.ErrBadRequest, LogTypeApp, LogTypeRequest)
	case len(q.Types) == 0 || slices.Equal(q.Types, []string{LogTypeApp}):
		q.Types = []string{LogTypeApp}
	case slices.Equal(q.Types, []string{LogTypeRequest}):
		v.viewType = savedsearch.TypeRequestLogs
	default:
		return projectView{}, fmt.Errorf("%w: a project log view reads type=%s or type=%s, not %v", core.ErrBadRequest, LogTypeApp, LogTypeRequest, q.Types)
	}
	if len(q.Build) > 0 || q.Deploy != "" {
		return projectView{}, fmt.Errorf("%w: a project log view takes no build or deploy filter", core.ErrBadRequest)
	}
	v.doc = savedsearch.Default()
	if rawDoc != nil {
		doc, err := savedsearch.ParseValue(rawDoc, v.viewType)
		if err != nil {
			return projectView{}, err
		}
		v.doc = doc
	}
	lineFilters := []struct {
		field string
		label string // the filter's name in q.negated
		into  *[]string
	}{
		{savedsearch.FieldLevel, LabelLevel, &q.Level},
		{savedsearch.FieldInstance, LabelInstance, &q.Instance},
		{savedsearch.FieldTextSearch, "", &q.Search}, // Validate takes only CONTAINS on TEXT_SEARCH
		{savedsearch.FieldMethod, LabelMethod, &q.Method},
		{savedsearch.FieldStatusCode, LabelStatusCode, &q.StatusCode},
		{savedsearch.FieldHost, LabelHost, &q.Host},
		{savedsearch.FieldPath, LabelPath, &q.Path},
	}
	for _, f := range lineFilters {
		values, negated := v.doc.Values(f.field)
		if len(values) == 0 {
			continue
		}
		if len(*f.into) > 0 {
			return projectView{}, fmt.Errorf("%w: the view already filters on %s; edit the view instead of adding the filter", core.ErrBadRequest, f.field)
		}
		*f.into = slices.Clone(values)
		if f.field == savedsearch.FieldInstance {
			q.viewInstance = true
		}
		if negated {
			q.negated = append(q.negated, f.label)
		}
	}
	q.projectScope = true
	return v, nil
}

// resolveProjectView is the view's scope as the caller may read it: the project's
// resources that the document keeps, in the view's region when it names one
// (w8/427) and in every region when it does not (w10/m1020), each one whose
// logs the caller may read. A caller without log access to the workspace
// reads an empty scope, decided by one quiet probe so the denial is not
// audited once per resource; a resource that then refuses or is gone is
// dropped. Neither is ever named. A scope above maxLogResources is refused,
// and Request Logs answers the workspace plan's request-log rule first.
//
// A resource in followed is one a live tail already follows: its follower
// re-checks its access on its own watchdog, so a re-resolution keeps it
// without authorizing it again.
// loadProjectLogResources authorizes a project log-view read via the projects
// store and returns the project's workspace and resource listing.
func (s *Service) loadProjectLogResources(ctx context.Context, project string) (string, []savedsearch.Resource, error) {
	if s.Projects == nil {
		return "", nil, ErrProjectLogsUnavailable
	}
	return s.Projects.ProjectLogResources(ctx, project)
}

func (s *Service) resolveProjectView(ctx context.Context, v projectView, followed map[string]bool) ([]savedsearch.Resource, error) {
	workspace, all, err := s.loadProjectLogResources(ctx, v.project)
	if err != nil {
		return nil, err
	}
	_, resources, err := s.scopeProjectView(ctx, workspace, all, v, followed)
	return resources, err
}

func (s *Service) scopeProjectView(ctx context.Context, workspace string, all []savedsearch.Resource, v projectView, followed map[string]bool) (string, []savedsearch.Resource, error) {
	if v.viewType == savedsearch.TypeRequestLogs {
		wp, err := s.workspacePlanOf(ctx, workspace)
		if err != nil {
			return "", nil, err
		}
		if wp.ok && !core.PlanAllows(wp.plan, core.FeatureRequestLogs) {
			return "", nil, core.NewPlanFeatureError("type", wp.plan, core.FeatureRequestLogs)
		}
	}
	scoped := savedsearch.InRegion(v.doc.Scope(v.viewType, all), v.region)
	if len(scoped) > maxLogResources {
		return "", nil, core.NewBadRequestError(
			savedsearch.TooManyResourcesCode,
			fmt.Sprintf("this view reads %d resources, and one project log query reads at most %d; provide resource or narrow it with an Environment, Resource or Resource Type filter", len(scoped), maxLogResources),
			map[string]any{"resources": len(scoped), "maxResources": maxLogResources},
		)
	}
	readable, err := s.filterReadableLogResources(ctx, workspace, scoped, followed)
	if err != nil {
		return "", nil, err
	}
	return workspace, readable, nil
}

// filterReadableLogResources keeps only the resources in scoped whose logs the
// caller may read (dropping forbidden or vanished ones without naming them).
func (s *Service) filterReadableLogResources(ctx context.Context, workspace string, scoped []savedsearch.Resource, followed map[string]bool) ([]savedsearch.Resource, error) {
	if !s.CanDecisionOn(ctx, core.RelCanViewLogs, core.WorkspaceObject(workspace)).Allowed() {
		return []savedsearch.Resource{}, nil
	}
	// The resources authorize at once, as a page reads them (readEach), each
	// under the verb of the read that asked.
	ctx = core.WithAuditVerb(ctx, core.CurrentVerb(ctx))
	verdicts := make([]error, len(scoped))
	var g errgroup.Group
	g.SetLimit(maxConcurrentLogReads)
	for i, r := range scoped {
		if followed[r.ID] {
			continue
		}
		g.Go(func() error {
			_, verdicts[i] = s.authorizeLogOwner(ctx, r.ID)
			return nil
		})
	}
	_ = g.Wait()
	readable := []savedsearch.Resource{}
	for i, r := range scoped {
		switch err := verdicts[i]; {
		case err == nil:
			readable = append(readable, r)
		case errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrNotFound):
		default:
			return nil, err
		}
	}
	return readable, nil
}

// matchesInstancelessAppLines reports whether a managed datastore (Postgres or
// Key Value) or a one-off job can contribute lines to q, in a read of its own
// (datastoreTarget, scopeToJob) or a project-scoped or mixed service+datastore
// read: their lines are process logs only (matching `app` or untyped reads,
// never types that name no line) and carry no request, build, or deploy
// labels, nor an instance (namesNoInstances), so an instance filter selects
// none of their lines while a negated one excludes none (w6/345, w6/365,
// w6/374).
func (q LogQuery) matchesInstancelessAppLines() bool {
	if len(q.requestFilters()) > 0 || len(q.Build) > 0 || q.Deploy != "" {
		return false
	}
	if len(q.Instance) > 0 && !q.negates(LabelInstance) {
		return false
	}
	return !q.noType && (len(q.Types) == 0 || slices.Contains(q.Types, LogTypeApp))
}

// hasMixedLogResources reports whether resources mixes at least one service
// (App) with at least one managed datastore (Postgres or Key Value).
func hasMixedLogResources(resources []string) bool {
	hasApp, hasDatastore := false, false
	for _, id := range resources {
		if core.IsDatastoreResource(id) {
			hasDatastore = true
		} else {
			hasApp = true
		}
		if hasApp && hasDatastore {
			return true
		}
	}
	return false
}

// skipDatastoreForQuery reports whether id is a managed datastore that should
// be authorized and skipped for q in a project-scoped or mixed read.
// Single-datastore and datastore-only reads never skip: the datastore's own
// read answers no line (datastoreTarget).
func (q LogQuery) skipDatastoreForQuery(id string) bool {
	return (q.mixedResources || q.projectScope) && core.IsDatastoreResource(id) && !q.matchesInstancelessAppLines()
}

// skipDatastoreForLabelValues reports whether id is a managed datastore that
// contributes no values for label under q in a project-scoped or mixed read.
// One the read includes lists itself for resource.
func (q LogQuery) skipDatastoreForLabelValues(id, label string) bool {
	if !(q.mixedResources || q.projectScope) || !core.IsDatastoreResource(id) {
		return false
	}
	return !q.matchesInstancelessAppLines() || (label != LabelResource && !slices.Contains(datastoreLogLabels(id), label))
}

// keepLogResourceForQuery filters a project's resources to the kinds that can
// contribute lines to q when no explicit `resource` list is given.
func keepLogResourceForQuery(q LogQuery) func(savedsearch.Resource) bool {
	isDatastore := func(r savedsearch.Resource) bool {
		return r.Type == savedsearch.KindPostgres || r.Type == savedsearch.KindKeyValue
	}
	if len(q.Build) > 0 || q.Deploy != "" {
		return func(r savedsearch.Resource) bool {
			return !isDatastore(r)
		}
	}
	if len(q.requestFilters()) > 0 || slices.Equal(q.Types, []string{LogTypeRequest}) {
		return func(r savedsearch.Resource) bool {
			return r.Type == "" || r.Type == appv1alpha1.TypeWebService
		}
	}
	if len(q.Types) > 0 && !slices.Contains(q.Types, LogTypeApp) {
		return func(r savedsearch.Resource) bool {
			return !isDatastore(r)
		}
	}
	wantBuild := slices.Contains(q.Types, LogTypeBuild)
	return func(r savedsearch.Resource) bool {
		if wantBuild && r.Type == appv1alpha1.TypeStaticSite {
			return true
		}
		return r.ResourceType() != ""
	}
}

// resolveLogScope resolves Render's resource/project/environment/region target
// for GET /v1/logs, GET /v1/logs/values, GET /v1/logs/subscribe, GraphQL, and
// MCP (w4/m596). When project-scoped, it checks the request-log plan gate and
// drops resources the caller cannot read logs for. A resource named twice
// counts once against maxLogResources, as Render's API admits a repeated one.
// Resources named with no project are read as resolveNamedResources reads
// them, byOwnWorkspace included, and the workspace it answers is the scope's.
func (s *Service) resolveLogScope(ctx context.Context, req savedsearch.ScopeRequest, q *LogQuery, followed map[string]bool, byOwnWorkspace bool) (savedsearch.ResolvedScope, error) {
	req.Resources = savedsearch.Distinct(req.Resources)
	resolved, err := savedsearch.ResolveScope(ctx, s.Projects, req, savedsearch.ScopePolicy{
		RequireProjectForEnvironment: true,
		MaxResources:                 maxLogResources,
		Keep:                         keepLogResourceForQuery(*q),
		Unavailable:                  ErrProjectLogsUnavailable,
	})
	if err != nil {
		return savedsearch.ResolvedScope{}, err
	}
	if !resolved.Scoped {
		if resolved.IDs, resolved.WorkspaceID, err = s.resolveNamedResources(ctx, resolved.IDs, byOwnWorkspace); err != nil {
			return savedsearch.ResolvedScope{}, err
		}
		q.mixedResources = hasMixedLogResources(resolved.IDs)
		return resolved, nil
	}
	q.projectScope = len(req.Resources) == 0
	q.mixedResources = hasMixedLogResources(resolved.IDs)
	if slices.Contains(q.Types, LogTypeRequest) {
		wp, err := s.workspacePlanOf(ctx, resolved.WorkspaceID)
		if err != nil {
			return savedsearch.ResolvedScope{}, err
		}
		if wp.ok && !core.PlanAllows(wp.plan, core.FeatureRequestLogs) {
			return savedsearch.ResolvedScope{}, core.NewPlanFeatureError("type", wp.plan, core.FeatureRequestLogs)
		}
	}
	readable, err := s.filterReadableLogResources(ctx, resolved.WorkspaceID, resolved.Resources, followed)
	if err != nil {
		return savedsearch.ResolvedScope{}, err
	}
	resolved.Resources = readable
	resolved.IDs = resourceIDs(readable)
	return resolved, nil
}

// namedResourceNotFound is a read's refusal of a resource it names with no
// project as one it cannot find: absent, deleting, or held by a workspace
// the caller may not read, which read alike. It keeps the value as sent,
// which REST's log reads answer in Render's words (restNamedRefusal); every
// other surface answers err as it is.
type namedResourceNotFound struct {
	resource string
	err      error
}

func (e *namedResourceNotFound) Error() string { return e.err.Error() }
func (e *namedResourceNotFound) Unwrap() error { return e.err }

// errResourcesOfTwoWorkspaces is Render's refusal of a log read naming
// resources of two workspaces (read live 2026-12-25, w6/398).
var errResourcesOfTwoWorkspaces = core.BadRequestSentence("resources queried must all belong to a single owner")

// authorizeNamed authorizes one resource a read names with no project, and
// answers it and the workspace it is in: a sandbox group through Sandboxes,
// which answers a group the caller cannot reach as one that does not exist,
// and any other through its owner (authorizeLogOwner). A not-found keeps the
// resource (namedResourceNotFound).
func (s *Service) authorizeNamed(ctx context.Context, resource string) (client.Object, string, error) {
	var (
		owner     client.Object
		workspace string
		err       error
	)
	if isSandboxGroupResource(resource) {
		// Without a sandbox service the read answers ErrSandboxesUnavailable
		// once it opens the group (sandboxTarget).
		if s.Sandboxes != nil {
			var scope SandboxLogScope
			scope, err = s.Sandboxes.SandboxLogWorkspace(ctx, resource)
			workspace = scope.Workspace
		}
	} else if owner, err = s.authorizeLogOwner(ctx, resource); err == nil {
		workspace = owner.GetLabels()[core.LabelTenant]
	}
	if errors.Is(err, core.ErrNotFound) {
		return nil, "", &namedResourceNotFound{resource: resource, err: err}
	}
	return owner, workspace, err
}

// readsByID reports whether resource names one by its id, which no two
// workspaces share, where a name is looked up in the workspace the read
// names: a service's or cron job's, a Postgres's (a read replica's too), a
// Key Value's, a one-off job's, a build source's or a sandbox group's.
func readsByID(resource string) bool {
	return ids.IsServiceID(resource) || isPostgresResource(resource) || isKeyValueResource(resource) ||
		isJobResource(resource) || isBuildSourceResource(resource) || isSandboxGroupResource(resource)
}

// inOwnWorkspace is ctx for reading resource in its own workspace, whatever
// workspace ctx names, when resource is an id (readsByID): the workspace that
// holds it when the caller belongs to it, and otherwise the caller's own,
// where it reads as one that exists nowhere (core.ScopeActionTarget). A
// sandbox group is routed so by the sandbox service (sandbox.scopeGroup). A
// name stays in the workspace ctx names.
func (s *Service) inOwnWorkspace(ctx context.Context, resource string) (context.Context, error) {
	if !readsByID(resource) {
		return ctx, nil
	}
	ctx = core.WithoutWorkspace(ctx)
	if isSandboxGroupResource(resource) {
		return ctx, nil
	}
	return s.ScopeActionTarget(ctx, resource, s.resourceWorkspace)
}

// resourceWorkspace reads the workspace holding the resource id names,
// unscoped: a routing read, after which the read still authorizes it there.
func (s *Service) resourceWorkspace(ctx context.Context, id string) (string, error) {
	switch {
	case isPostgresResource(id):
		return s.DatabaseWorkspace(ctx, id)
	case isKeyValueResource(id):
		return s.KeyValueWorkspace(ctx, id)
	case isJobResource(id):
		return s.jobWorkspace(ctx, id)
	}
	return s.ServiceWorkspace(logResourceCtx(ctx, id), id)
}

// resolveNamedResources authorizes the resources a read names with no project
// before any adapter validates caller-supplied filters or time bounds, and
// deduplicates multi-resource reads by canonical id (savedsearch.ResolveNamed)
// so a service named by its srv- id and by its name is read once, its tail
// takes one slot, and a `limit` holds (w37/m923). A single non-sandbox
// resource is authorized in place and kept as named. A read naming a sandbox
// group enforces the sandbox key grant (and any explicit named workspace)
// first, then authorizes each resource in the order named without listing a
// group's sandboxes, so a group it cannot find answers before the read's
// filters, as Render's /logs reads answer it (read live 2026-12-24, w6/382).
//
// byOwnWorkspace is Render's REST reads' rule (read live 2026-12-25, w6/398):
// a resource named by its id is read in its own workspace whatever ownerId
// names (inOwnWorkspace), and once every resource is found, resources of two
// workspaces are refused (errResourcesOfTwoWorkspaces). It answers the
// workspace they are in, for the read to name; "" otherwise.
func (s *Service) resolveNamedResources(ctx context.Context, resources []string, byOwnWorkspace bool) ([]string, string, error) {
	if len(resources) == 0 {
		return resources, "", nil
	}
	if core.CurrentVerb(ctx) == "" {
		ctx = core.WithAuditVerb(ctx, AuditVerbQueryLogs)
	}
	// With the store off there is one workspace, and nothing to read a
	// resource in but it.
	byOwnWorkspace = byOwnWorkspace && s.Workspace != nil
	var (
		mu         sync.Mutex
		workspaces []string
	)
	authorize := func(ctx context.Context, resource string) (client.Object, error) {
		if !byOwnWorkspace {
			owner, _, err := s.authorizeNamed(ctx, resource)
			return owner, err
		}
		ctx, err := s.inOwnWorkspace(ctx, resource)
		if err != nil {
			return nil, err
		}
		owner, workspace, err := s.authorizeNamed(ctx, resource)
		if err == nil && workspace != "" {
			mu.Lock()
			if !slices.Contains(workspaces, workspace) {
				workspaces = append(workspaces, workspace)
			}
			mu.Unlock()
		}
		return owner, err
	}
	resolved, err := s.authorizeEachNamed(ctx, resources, authorize, byOwnWorkspace)
	switch {
	case err != nil:
		return nil, "", err
	case len(workspaces) == 0:
		return resolved, "", nil
	case len(workspaces) > 1:
		return nil, "", errResourcesOfTwoWorkspaces
	}
	return resolved, workspaces[0], nil
}

// authorizeEachNamed is resolveNamedResources' walk of the resources, each
// authorized by authorize. A read that names a workspace for its resources'
// sake has a sandbox group's workspace checked first; one taking each
// resource by its own (byOwnWorkspace) does not.
func (s *Service) authorizeEachNamed(ctx context.Context, resources []string, authorize func(context.Context, string) (client.Object, error), byOwnWorkspace bool) ([]string, error) {
	if slices.ContainsFunc(resources, isSandboxGroupResource) {
		if err := s.requireSandboxLogsGrant(ctx); err != nil {
			return nil, err
		}
		if _, named := core.WorkspaceFrom(ctx); named && !byOwnWorkspace {
			if err := s.AuthorizeAs(ctx, core.CurrentVerb(ctx), core.RelCanViewLogs); err != nil {
				return nil, err
			}
		}
		for _, resource := range savedsearch.Distinct(resources) {
			if _, err := authorize(ctx, resource); err != nil {
				return nil, err
			}
		}
		return resources, nil
	}
	if len(resources) == 1 {
		if _, err := authorize(ctx, resources[0]); err != nil {
			return nil, err
		}
		return resources, nil
	}
	return savedsearch.ResolveNamed(ctx, resources, func(ctx context.Context, id string) (string, error) {
		owner, err := authorize(ctx, id)
		if err != nil {
			return "", err
		}
		if app, ok := owner.(*appv1alpha1.App); ok {
			if isJobResource(id) {
				// A job is its own resource.
				return id, nil
			}
			return core.AppPublicID(app), nil
		}
		return id, nil
	})
}

// forResource is q pointed at one resource. In a multi-group named-sandbox
// read, q.sandboxPartition pins this resource to its own matched sandbox subset
// (empty when none matched, distinct from an omitted filter). In a
// project-scoped or mixed service+datastore read, a datastore's process log
// matches `app` (or untyped) reads, but a Key Value's own contract refuses a
// type filter, so q.Types is cleared only when the query actually includes
// datastores.
func (q LogQuery) forResource(id string) LogQuery {
	q.App = id
	if q.sandboxPartition != nil {
		sc := q.sandboxPartition[id]
		q.Sandbox = slices.Clone(sc.Sandboxes)
		q.sandboxScope = sc
		q.sandboxResolved = true
	}
	if (q.projectScope || q.mixedResources) && core.IsDatastoreResource(id) && q.matchesInstancelessAppLines() {
		q.Types = nil
	}
	return q
}

// queryLogLabelValues discovers the values of label across resolved's
// resources, merged day by day (orderedValues), shared by REST
// /v1/logs/values and MCP list_log_label_values so sandbox partitioning,
// datastore skipping, and scope-error handling stay identical on both
// surfaces.
func (s *Service) queryLogLabelValues(ctx context.Context, resolved savedsearch.ResolvedScope, label string, q LogQuery) ([]string, error) {
	if err := s.checkSandboxShape(ctx, resolved.IDs, q); err != nil {
		return nil, err
	}
	if resolved.Scoped {
		if err := checkLabel(label); err != nil {
			return nil, err
		}
		if err := q.validate(); err != nil {
			return nil, err
		}
	}
	resources, q, err := s.resolveSandboxSelection(ctx, resolved.IDs, q)
	if err != nil {
		return nil, err
	}
	var all []labelValue
	for _, res := range resources {
		if q.skipDatastoreForLabelValues(res, label) {
			if !resolved.Scoped {
				if _, err := s.authorizeLogOwner(ctx, res); err != nil {
					return nil, err
				}
			}
			continue
		}
		values, err := s.labelValues(ctx, label, q.forResource(res), DiscoverableLabels)
		if err != nil {
			if resolved.Scoped && (errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrNotFound)) {
				continue
			}
			return nil, err
		}
		all = append(all, values...)
	}
	return orderedValues(label, all), nil
}

// queryLoadedProjectLogPage reads one page of a project view, and the
// resources it read: what LogList.resources names. all is every resource the
// project lists for one, loaded and authorized in workspace
// (loadProjectLogResources).
func (s *Service) queryLoadedProjectLogPage(ctx context.Context, workspace string, all []savedsearch.Resource, project, region string, rawDoc any, q LogQuery) (logPage, []savedsearch.Resource, error) {
	v, err := newProjectView(project, region, rawDoc, &q)
	if err != nil {
		return logPage{}, nil, err
	}
	if q.Limit == 0 {
		q.Limit = projectLogPageSize
	}
	if err := q.validate(); err != nil {
		return logPage{}, nil, err
	}
	_, resources, err := s.scopeProjectView(ctx, workspace, all, v, nil)
	if err != nil {
		return logPage{}, nil, err
	}
	if len(resources) == 0 {
		n := q.normalized()
		page := logPage{Entries: []LogEntry{}}
		page.NextStartTime, page.NextEndTime = pageCursors(nil, n.Since, n.End, n.Direction)
		return page, resources, nil
	}
	page, err := s.queryLogPage(ctx, resourceIDs(resources), q)
	return page, resources, err
}

// AuditVerbLogLabelValues is the verb a project view's value discovery
// records: each read is a LogLabelValues of one resource.
const AuditVerbLogLabelValues = "logs.LogLabelValues"

// queryLoadedProjectLabelValues lists the values one label takes across a
// project view's resources (w3/079): Render's logValues(input: {label, logQuery:
// {project, region, …}}), which feeds its Edit view's value pickers with the
// region the view's picker names (w8/427). The scope is the
// view's, resolved and authorized as a page read resolves it, so it reads at
// most maxLogResources resources and names none the caller may not
// read. Each resource then answers its own LogLabelValues, eight at a time,
// so an instance keeps its resource's id as its prefix. It lists Render's
// six labels and `path` (w3/084), which a web service's request lines carry,
// from the lines, and the other labels as REST does (labelValues).
// A datastore, whose lines carry only an instance, a level and a Postgres's
// type, adds nothing to another label, and a resource that refuses or is gone
// by its read adds nothing either. The resources' values merge day by day
// (orderedValues).
func (s *Service) queryLoadedProjectLabelValues(ctx context.Context, workspace string, all []savedsearch.Resource, project, region string, rawDoc any, label string, q LogQuery) ([]string, error) {
	ctx = core.WithAuditVerb(ctx, AuditVerbLogLabelValues)
	if err := checkLabel(label); err != nil {
		return nil, err
	}
	v, err := newProjectView(project, region, rawDoc, &q)
	if err != nil {
		return nil, err
	}
	if err := q.validate(); err != nil {
		return nil, err
	}
	_, resources, err := s.scopeProjectView(ctx, workspace, all, v, nil)
	if err != nil {
		return nil, err
	}
	reads := make([][]labelValue, len(resources))
	errs := make([]error, len(resources))
	var g errgroup.Group
	g.SetLimit(maxConcurrentLogReads)
	for i, r := range resources {
		if q.skipDatastoreForLabelValues(r.ID, label) {
			continue
		}
		g.Go(func() error {
			reads[i], errs[i] = s.labelValues(ctx, label, q.forResource(r.ID), projectDiscoverableLabels)
			return nil
		})
	}
	_ = g.Wait()
	var values []labelValue
	for i, err := range errs {
		switch {
		case err == nil:
			values = append(values, reads[i]...)
		case errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrNotFound):
		default:
			return nil, err
		}
	}
	return orderedValues(label, values), nil
}

func resourceIDs(rs []savedsearch.Resource) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.ID
	}
	return out
}

func (s *Service) projectRescopeInterval() time.Duration {
	if s.ProjectRescopeInterval > 0 {
		return s.ProjectRescopeInterval
	}
	return DefaultProjectRescopeInterval
}

// projectFollower is one resource's tail inside a project tail; its identity
// tells a stopped follower's late result from its successor's.
type projectFollower struct {
	id     string
	cancel context.CancelFunc
}

type projectFollowEnd struct {
	f   *projectFollower
	err error
}

// followProject tails a project view: one follower per resource in scope,
// merged onto one stream, with the scope re-resolved every
// projectRescopeInterval so a resource that joins starts streaming and one
// that leaves stops. Past tailPaceUnit resources the followers take turns
// polling, so the tail costs the cluster and the store what 20 did. A
// follower whose resource refuses or is gone ends quietly (the next
// resolution decides whether it is back); any other
// follower error, and a resolution that fails (the project gone, access
// revoked, the scope past the cap), ends the whole tail with that error.
func (s *Service) followProject(ctx context.Context, v projectView, q LogQuery, initial []savedsearch.Resource, emit func(LogEntry) error, heartbeat func() error) error {
	return s.followDynamicScope(ctx, q, initial, func(ctx context.Context, followed map[string]bool) ([]savedsearch.Resource, error) {
		return s.resolveProjectView(ctx, v, followed)
	}, emit, heartbeat)
}

func (s *Service) followProjectScope(ctx context.Context, req savedsearch.ScopeRequest, q LogQuery, initial []savedsearch.Resource, emit func(LogEntry) error, heartbeat func() error) error {
	return s.followDynamicScope(ctx, q, initial, func(ctx context.Context, followed map[string]bool) ([]savedsearch.Resource, error) {
		resolved, _, err := s.openLogRead(ctx, logRead{scope: req, filters: q, followed: followed})
		return resolved.Resources, err
	}, emit, heartbeat)
}

func (s *Service) followDynamicScope(ctx context.Context, q LogQuery, initial []savedsearch.Resource, rescopeFn func(context.Context, map[string]bool) ([]savedsearch.Resource, error), emit func(LogEntry) error, heartbeat func() error) error {
	ctx = core.WithAuditVerb(ctx, AuditVerbFollowLogs)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// The tail writes its connection's keepalive itself: one from each follower
	// would be up to maxLogResources of them an interval.
	out := &tailWriter{cancel: cancel}
	stopKeepalive := out.keepAlive(ctx, s.tailHeartbeatInterval(), heartbeat)
	defer stopKeepalive()
	followerEmit := func(e LogEntry) error {
		return out.do(func() error { return emit(e) })
	}
	done := make(chan projectFollowEnd)
	active := map[string]*projectFollower{}
	running, started := 0, 0
	// start follows id as one of a scope of size resources, on its turn of
	// the tail's polling (tailPace).
	start := func(id string, size int) {
		fctx, fcancel := context.WithCancel(ctx)
		f := &projectFollower{id: id, cancel: fcancel}
		active[id] = f
		running++
		fq := q.forResource(id)
		fq.pace = newTailPace(size, started)
		started++
		go func() {
			done <- projectFollowEnd{f: f, err: s.followLogs(fctx, fq, followerEmit, nil)}
		}()
	}
	stopAll := func() {
		cancel()
		for ; running > 0; running-- {
			<-done
		}
	}
	defer stopAll()
	first := slices.DeleteFunc(resourceIDs(initial), q.skipDatastoreForQuery)
	for _, id := range first {
		start(id, len(first))
	}
	// A resource a rescope adds may be back after its earlier follower here
	// ended, so it does not replay that one's request lines, and it begins
	// when it joins rather than where the tail's backlog ended.
	q.noReplay, q.requestsFrom, q.liveFrom = true, time.Time{}, time.Time{}
	rescope := time.NewTicker(s.projectRescopeInterval())
	defer rescope.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case end := <-done:
			running--
			end.f.cancel()
			if ctx.Err() != nil {
				return nil // the tail itself ended; its followers only followed
			}
			if active[end.f.id] != end.f {
				continue // stopped by a rescope; its successor, if any, runs on
			}
			delete(active, end.f.id)
			if end.err == nil || errors.Is(end.err, context.Canceled) || errors.Is(end.err, core.ErrForbidden) || errors.Is(end.err, core.ErrNotFound) {
				continue
			}
			return end.err
		case <-rescope.C:
			followed := make(map[string]bool, len(active))
			for id := range active {
				followed[id] = true
			}
			next, err := rescopeFn(ctx, followed)
			if err != nil {
				return err
			}
			nextIDs := slices.DeleteFunc(resourceIDs(next), q.skipDatastoreForQuery)
			want := map[string]bool{}
			for _, id := range nextIDs {
				want[id] = true
				if active[id] == nil {
					if _, err := q.forResource(id).liveSubscribable(); err == nil {
						start(id, len(nextIDs))
					}
				}
			}
			for id, f := range active {
				if !want[id] {
					f.cancel()
					delete(active, id)
				}
			}
		}
	}
}
