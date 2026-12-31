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

package savedsearch

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TooManyResourcesCode is Render's structured 400 error code when a logs or
// metrics query covers more resources than the endpoint's cap — whether named
// directly via `resource` or expanded from `project` / `environment`.
const TooManyResourcesCode = "too_many_resources"

// Render's sentences for a read that names nothing to read, or a region or an
// environment without the scope it narrows (read live 2026-12-22, w6/337).
// The /metrics reads and the /logs reads word them differently, each without
// a "bad request: " lead.
var (
	ErrMetricsScopeMissing  = core.BadRequestSentence("must specify at least one required filter")
	ErrMetricsRegionAlone   = core.BadRequestSentence("filtering metrics by region requires a project or environment filter")
	ErrLogsScopeMissing     = core.BadRequestSentence("must specify at least one resource in filters")
	ErrLogsRegionAlone      = core.BadRequestSentence("region requires project")
	ErrLogsEnvironmentAlone = core.BadRequestSentence("environment requires project")
)

// LogsRegionHoldsNone is Render's /logs refusal of a region none of the
// scope's resources are in, a resource of the scope named beside it or not,
// worded "project's" beside an environment too (read live 2026-12-24,
// w6/369). region is one of Render's (resourcemeta.CheckRequestedRegion).
func LogsRegionHoldsNone(region string) error {
	return core.BadRequestSentence("none of the project's resources are in region " + region)
}

// RESTUnknownRegion is Render's REST /metrics and /logs answer to a region
// outside its own (resourcemeta.UnknownRegion), 400 `unknown region
// "<region>"`, on every /metrics path and the three log reads alike (read
// live 2026-12-24, w6/370). It repeats the region only when it is made of an
// id's characters (core.IDCharacters, ADR006), where Render repeats any
// value. GraphQL and MCP answer the CLI's sentence the creates answer.
func RESTUnknownRegion(err error) error {
	var unknown *resourcemeta.UnknownRegion
	if !errors.As(err, &unknown) {
		return err
	}
	if core.IDCharacters.MatchString(unknown.Region) {
		return core.BadRequestSentence(`unknown region "` + unknown.Region + `"`)
	}
	return core.BadRequestSentence("unknown region")
}

var scopeMissing = []error{ErrMetricsScopeMissing, ErrMetricsRegionAlone, ErrLogsScopeMissing, ErrLogsRegionAlone, ErrLogsEnvironmentAlone}

// IsScopeMissing reports whether err is one of those refusals. Render judges
// a parameter that does not parse before them.
func IsScopeMissing(err error) bool {
	return slices.ContainsFunc(scopeMissing, func(missing error) bool { return errors.Is(err, missing) })
}

// ScopeNotFound is a read's refusal of the project or environment its scope
// names as one it cannot find: the scope's 404, or an environment outside the
// project the read names. It keeps the kind ("project" or "environment") and
// the id the request gave, which Render's REST /metrics reads repeat as 404
// `not found: project: <id>` (read live 2026-12-23, w6/351). Kind "" is a
// resource the read names beside a project or environment that does not hold
// it (FilterScope), a blank one included, which those reads answer as
// `not found: <id>` (read live 2026-12-23, w6/356). Every other surface
// answers Err as it is.
type ScopeNotFound struct {
	Kind, ID string
	Err      error
}

func (e *ScopeNotFound) Error() string { return e.Err.Error() }
func (e *ScopeNotFound) Unwrap() error { return e.Err }

// ScopeLister resolves the resources of a project or an environment to a caller
// who may view it; projects.Service satisfies it.
type ScopeLister interface {
	ProjectScopeResources(ctx context.Context, projectID, environmentID string) (workspaceID string, resources []Resource, err error)
}

// ScopeRequest is the Render-shaped resource/project/environment/region
// targeting shared by logs and metrics reads (w4/m596).
type ScopeRequest struct {
	Project     string
	Environment string
	Region      string
	Resources   []string
	// Narrow, when set, keeps only the project's or environment's resources it
	// accepts, before Resources must belong to the scope: GraphQL metrics'
	// RESOURCE_TYPE filter and filterDocument, as Render's project Service
	// Metrics page sends them (w2/m852), and the types REST filters/path finds
	// (w6/455). It needs a project or environment.
	Narrow func(Resource) bool
	// RegionErr refuses a region filter that names no one region, a blank
	// one or several, as Render's REST /metrics reads do (w6/384); Region is
	// "" beside it. Such a read still names a region: alone it is refused as
	// a region alone, and beside a project or environment RegionErr answers
	// before the scope is looked up.
	RegionErr error
	// Refusal refuses the project and environment a read names before either
	// is looked up, two of one or a blank one alone, as Render's REST
	// /metrics reads do (w6/539).
	Refusal error
}

// Trimmed is r as a read takes it (w37/m923): each value without the spaces
// around it, and no resource that is only spaces, so a padded id names its
// resource and a blank project, environment or region is absent, as the MCP
// tools' own checks for a call that names nothing already read them (w9/m801).
func (r ScopeRequest) Trimmed() ScopeRequest {
	r.Project = strings.TrimSpace(r.Project)
	r.Environment = strings.TrimSpace(r.Environment)
	r.Region = strings.TrimSpace(r.Region)
	r.Resources = NonBlank(r.Resources)
	return r
}

// NonBlank is values without the spaces around each and without the blank
// ones, in order.
func NonBlank(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// ScopePolicy parametrizes ResolveScope for logs vs metrics vs bandwidth-sources.
type ScopePolicy struct {
	// RequireProjectForEnvironment is true for Render's logs endpoints
	// (`environment` requires `project`) and false for metrics endpoints
	// (`environment` may be given alone). It also picks which of Render's
	// sentences refuses a scope that names too little (ErrLogsScopeMissing or
	// ErrMetricsScopeMissing, and their region refusals).
	RequireProjectForEnvironment bool
	// MaxResources caps the resolved resource count with 400 `too_many_resources`
	// (100 for logs). The metrics reads cap nothing here: they count once each
	// resource named is found (metrics.checkResourceCount, w6/418).
	MaxResources int
	// Keep filters project/environment resources to the kinds applicable to
	// the operation when no explicit `resource` list was provided. Nil keeps all.
	Keep func(Resource) bool
	// Unavailable is the error returned when project/environment scoping is
	// requested but no ScopeLister is wired.
	Unavailable error
}

// ResolvedScope is the outcome of ResolveScope.
type ResolvedScope struct {
	WorkspaceID string
	Resources   []Resource // populated only when Scoped is true
	IDs         []string   // deduplicated resource ids to read
	// Named is the id each resource a metrics read names alone resolved to, by
	// the value that named it (metrics.openMetricRead); nil on any other read.
	Named  map[string]string
	Scoped bool // true when project or environment scoping was used
	// RegionHoldsNone reports a region none of the scope's resources are in
	// (InRegion's regionless static sites aside), which the logs reads refuse
	// (LogsRegionHoldsNone) and the metrics reads read as nothing.
	RegionHoldsNone bool
}

// ResolveScope validates project/environment/region/resource combinations and
// returns the deduplicated resource IDs to query (w4/m596).
//
// Rules:
//   - `environment` requires `project` when policy.RequireProjectForEnvironment.
//   - `region` requires `project` (or `project`/`environment` when environment
//     is allowed alone) and must be one of Render's five regions (w8/415). It
//     narrows the scope to the resources in that region, the region each reads
//     back (w8/426), so a named `resource` of the scope in another region
//     reads nothing, as Render's metrics read it (w6/356). A region none of
//     the scope's resources are in is RegionHoldsNone.
//     Without `region`, the scope is read whole, whatever regions its
//     resources name: every resource runs in bex's one data center, so a
//     region partitions nothing (ADR128, w10/m1020), where Render answers 400
//     `multiple_regions`. A region filter that names no one region
//     (RegionErr) is refused as a region alone, then before the scope is
//     looked up.
//   - When neither `project` nor `environment` is set, at least one `resource`
//     is required; raw length is checked against MaxResources before deduping.
//     The named resources are returned unread: the read authorizes the caller
//     on each and resolves it to its id (ResolveNamed).
//   - When `project` or `environment` is set, explicit `resource` IDs narrow
//     the scope and every named resource must belong to that scope, else the
//     first that does not is a ScopeNotFound of kind "" (its Err a 400 naming
//     the entry's index). When `resource` is omitted, policy.Keep filters out
//     resource kinds the operation does not apply to.
//   - Exceeding policy.MaxResources returns 400 with code `too_many_resources`.
func ResolveScope(ctx context.Context, lister ScopeLister, req ScopeRequest, policy ScopePolicy) (ResolvedScope, error) {
	if req.Environment != "" && policy.RequireProjectForEnvironment && req.Project == "" {
		return ResolvedScope{}, ErrLogsEnvironmentAlone
	}
	if (req.Region != "" || req.RegionErr != nil) && req.Project == "" && (policy.RequireProjectForEnvironment || req.Environment == "") {
		if policy.RequireProjectForEnvironment {
			return ResolvedScope{}, ErrLogsRegionAlone
		}
		return ResolvedScope{}, ErrMetricsRegionAlone
	}
	if req.RegionErr != nil {
		return ResolvedScope{}, req.RegionErr
	}

	if req.Project == "" && req.Environment == "" {
		if req.Narrow != nil {
			return ResolvedScope{}, fmt.Errorf("%w: narrowing a read by resource type or filter document needs a project or environment", core.ErrBadRequest)
		}
		if len(req.Resources) == 0 {
			if policy.RequireProjectForEnvironment {
				return ResolvedScope{}, ErrLogsScopeMissing
			}
			return ResolvedScope{}, ErrMetricsScopeMissing
		}
		if policy.MaxResources > 0 && len(req.Resources) > policy.MaxResources {
			return ResolvedScope{}, tooManyResourcesError(len(req.Resources), policy.MaxResources)
		}
		return ResolvedScope{IDs: Distinct(req.Resources)}, nil
	}

	if lister == nil {
		if policy.Unavailable != nil {
			return ResolvedScope{}, policy.Unavailable
		}
		return ResolvedScope{}, core.Unavailable("project scope listing needs the projects store")
	}

	workspace, all, err := lister.ProjectScopeResources(ctx, req.Project, req.Environment)
	if err != nil {
		return ResolvedScope{}, err
	}
	return FilterScope(workspace, all, req, policy)
}

// FilterScope applies narrowing, explicit resource membership checks,
// policy.Keep, region validation and narrowing, and policy.MaxResources to an
// already authorized project or environment resource listing. A named
// resource the scope does not hold answers before the region is judged, and
// one it holds in another region reads nothing, as Render's REST /metrics
// reads answer them (read live 2026-12-23, w6/356) and its /logs reads a
// static site of the scope beside a region (read live 2026-12-24, w6/369).
func FilterScope(workspace string, all []Resource, req ScopeRequest, policy ScopePolicy) (ResolvedScope, error) {
	if req.Narrow != nil {
		all = slices.DeleteFunc(slices.Clone(all), func(r Resource) bool { return !req.Narrow(r) })
	}

	var selected []Resource
	if len(req.Resources) > 0 {
		if policy.MaxResources > 0 && len(req.Resources) > policy.MaxResources {
			return ResolvedScope{}, tooManyResourcesError(len(req.Resources), policy.MaxResources)
		}
		byID := make(map[string]Resource, len(all))
		for _, r := range all {
			byID[r.ID] = r
		}
		want := Distinct(req.Resources)
		selected = make([]Resource, 0, len(want))
		for _, id := range want {
			r, ok := byID[id]
			if !ok {
				// Err names the entry's index, never the id: an id that
				// names nothing in scope may be anything pasted into the
				// list (w34-routine/438). REST /metrics repeats the id
				// only when it is made of an id's characters.
				return ResolvedScope{}, &ScopeNotFound{ID: id, Err: core.BadEntry("resource", slices.Index(req.Resources, id), "does not belong to the requested scope")}
			}
			selected = append(selected, r)
		}
	} else {
		selected = make([]Resource, 0, len(all))
		for _, r := range all {
			if policy.Keep != nil && !policy.Keep(r) {
				continue
			}
			selected = append(selected, r)
		}
	}
	if err := resourcemeta.CheckRequestedRegion(req.Region); err != nil {
		return ResolvedScope{}, err
	}
	selected = InRegion(selected, req.Region)

	if policy.MaxResources > 0 && len(selected) > policy.MaxResources {
		return ResolvedScope{}, tooManyResourcesError(len(selected), policy.MaxResources)
	}
	ids := make([]string, len(selected))
	for i, r := range selected {
		ids[i] = r.ID
	}
	return ResolvedScope{
		WorkspaceID: workspace,
		Resources:   selected,
		IDs:         ids,
		Scoped:      true,
		RegionHoldsNone: req.Region != "" && !slices.ContainsFunc(all, func(r Resource) bool {
			return !isRegionlessResource(r) && resourcemeta.EffectiveRegion(r.Region) == req.Region
		}),
	}, nil
}

func tooManyResourcesError(count, limit int) error {
	return core.NewBadRequestError(
		TooManyResourcesCode,
		fmt.Sprintf("query covers %d resources; at most %d resources are allowed (limit %d) — provide resource to narrow the query", count, limit, limit),
		map[string]any{"resources": count, "maxResources": limit},
	)
}

// isRegionlessResource reports whether r is a global resource that has no
// Render region (an unstamped static site). A fixture that explicitly sets
// r.Region on a static site keeps that region.
func isRegionlessResource(r Resource) bool {
	return r.Type == appv1alpha1.TypeStaticSite && r.Region == ""
}

// InRegion keeps the resources in region, the region each reads back
// (resourcemeta.EffectiveRegion, so an unstamped regional one is in oregon),
// plus regionless resources (global static sites), in their order; "" keeps
// every one, whatever regions they name (w8/426, w9/m800, w10/m1020). A
// project view reads what it keeps (w8/427).
func InRegion(resources []Resource, region string) []Resource {
	if region == "" {
		return resources
	}
	return slices.DeleteFunc(slices.Clone(resources), func(r Resource) bool {
		if isRegionlessResource(r) {
			return false
		}
		return resourcemeta.EffectiveRegion(r.Region) != region
	})
}

// maxConcurrentNamedReads bounds how many resources ResolveNamed authorizes
// at once, as a logs page reads them.
const maxConcurrentNamedReads = 8

// ResolveNamed is the resources a read names with `resource` and no `project`
// or `environment`, as the read is to read them. resolve authorizes the caller
// on one as its read would and answers the id it resolves to, whichever form
// the caller named it by (a service's srv- id or its name).
//
// Each resource is answered once, by its id, in the order first named
// (w37/m923): a service named by its id and by its name is one resource, so
// its lines and series are read once and a `limit` holds. A refusal is the
// answer, the first in names' order as a read's is. A name named twice is
// looked up once, and names are looked up maxConcurrentNamedReads at a time,
// in order, so none past the window of the first refused is looked up,
// however long the list (w6/418).
//
// They are read whatever regions they name: every resource runs in bex's one
// data center, so a region partitions nothing (ADR128, w10/m1020), where
// Render's logs read "all resources must be in the same region" and its
// metrics answer 400 `multiple_regions` (w8/428).
func ResolveNamed(ctx context.Context, names []string, resolve func(context.Context, string) (string, error)) ([]string, error) {
	names = Distinct(names)
	ids := make([]string, len(names))
	for start := 0; start < len(names); start += maxConcurrentNamedReads {
		window := names[start:min(start+maxConcurrentNamedReads, len(names))]
		errs := make([]error, len(window))
		var wg sync.WaitGroup
		for i, name := range window {
			wg.Go(func() { ids[start+i], errs[i] = resolve(ctx, name) })
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				return nil, err
			}
		}
	}
	return Distinct(ids), nil
}

// Distinct is in without repeats, in first-seen order. It is linear, so a
// caller may count a long list's distinct values before capping it.
func Distinct(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, s := range in {
		if _, dup := seen[s]; !dup {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}
