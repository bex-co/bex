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
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TooManyResourcesCode is Render's structured 400 error code when a logs or
// metrics query covers more resources than the endpoint's cap — whether named
// directly via `resource` or expanded from `project` / `environment`.
const TooManyResourcesCode = "too_many_resources"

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
	// Metrics page sends them (w2/m852). It needs a project or environment.
	Narrow func(Resource) bool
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
	// (`environment` may be given alone).
	RequireProjectForEnvironment bool
	// MaxResources caps the resolved resource count with 400 `too_many_resources`
	// (100 for logs, 50 for metrics, 30 for bandwidth-sources).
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
	Scoped      bool       // true when project or environment scoping was used
}

// ResolveScope validates project/environment/region/resource combinations and
// returns the deduplicated resource IDs to query (w4/m596).
//
// Rules:
//   - `environment` requires `project` when policy.RequireProjectForEnvironment.
//   - `region` requires `project` (or `project`/`environment` when environment
//     is allowed alone) and must be one of Render's five regions (w8/415). It
//     narrows the scope to the resources in that region, the region each reads
//     back (w8/426), so a named `resource` in another region is outside it.
//     Without `region`, the scope is read whole, whatever regions its
//     resources name: every resource runs in bex's one data center, so a
//     region partitions nothing (ADR128, w10/m1020), where Render answers 400
//     `multiple_regions`.
//   - When neither `project` nor `environment` is set, at least one `resource`
//     is required; raw length is checked against MaxResources before deduping.
//     The named resources are returned unread: the read authorizes the caller
//     on each and resolves it to its id (ResolveNamed).
//   - When `project` or `environment` is set, explicit `resource` IDs narrow
//     the scope and every named resource must belong to that scope (else 400).
//     When `resource` is omitted, policy.Keep filters out resource kinds the
//     operation does not apply to.
//   - Exceeding policy.MaxResources returns 400 with code `too_many_resources`.
func ResolveScope(ctx context.Context, lister ScopeLister, req ScopeRequest, policy ScopePolicy) (ResolvedScope, error) {
	if req.Environment != "" && policy.RequireProjectForEnvironment && req.Project == "" {
		return ResolvedScope{}, fmt.Errorf("%w: environment requires project", core.ErrBadRequest)
	}
	if req.Region != "" {
		if req.Project == "" && (policy.RequireProjectForEnvironment || req.Environment == "") {
			if policy.RequireProjectForEnvironment {
				return ResolvedScope{}, fmt.Errorf("%w: region requires project", core.ErrBadRequest)
			}
			return ResolvedScope{}, fmt.Errorf("%w: region requires project or environment", core.ErrBadRequest)
		}
		if err := resourcemeta.CheckRequestedRegion(req.Region); err != nil {
			return ResolvedScope{}, err
		}
	}

	if req.Project == "" && req.Environment == "" {
		if req.Narrow != nil {
			return ResolvedScope{}, fmt.Errorf("%w: narrowing a read by resource type or filter document needs a project or environment", core.ErrBadRequest)
		}
		if len(req.Resources) == 0 {
			if policy.RequireProjectForEnvironment {
				return ResolvedScope{}, fmt.Errorf("%w: resource is required unless project is provided", core.ErrBadRequest)
			}
			return ResolvedScope{}, fmt.Errorf("%w: resource is required unless project or environment is provided", core.ErrBadRequest)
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
	all = InRegion(all, req.Region)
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
				return ResolvedScope{}, fmt.Errorf("%w: resource %q does not belong to the requested scope", core.ErrBadRequest, id)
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
// answer, the first in names' order as a read's is.
//
// They are read whatever regions they name: every resource runs in bex's one
// data center, so a region partitions nothing (ADR128, w10/m1020), where
// Render's logs read "all resources must be in the same region" and its
// metrics answer 400 `multiple_regions` (w8/428).
func ResolveNamed(ctx context.Context, names []string, resolve func(context.Context, string) (string, error)) ([]string, error) {
	ids := make([]string, len(names))
	errs := make([]error, len(names))
	var g errgroup.Group
	g.SetLimit(maxConcurrentNamedReads)
	for i, name := range names {
		g.Go(func() error {
			ids[i], errs[i] = resolve(ctx, name)
			return nil
		})
	}
	_ = g.Wait() // each resource keeps its own error
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return Distinct(ids), nil
}

// Regions lists the regions a project's resources are in, as Render's
// project observability views list and default their Region picker (w8/427,
// read from its dashboard bundle on 2026-12-02): the region holding the most
// resources first, ties in the resources' order, and the first is the one a
// view opens on. Render reads a static site back in its Global region and
// lists that after every other; bex reads a static site back in its own
// region, so a region holding nothing but static sites, which a log view
// never reads, is listed after every region that holds anything else.
func Regions(resources []Resource) []string {
	// A region's place: by how many resources a log view reads it holds, then
	// (for those holding none) by how many static sites.
	type tally struct {
		region        string
		others, sites int
	}
	var tallies []*tally
	byRegion := map[string]*tally{}
	for _, r := range resources {
		if isRegionlessResource(r) {
			continue
		}
		region := resourcemeta.EffectiveRegion(r.Region)
		t := byRegion[region]
		if t == nil {
			t = &tally{region: region}
			byRegion[region] = t
			tallies = append(tallies, t)
		}
		if r.ResourceType() == "" {
			t.sites++
		} else {
			t.others++
		}
	}
	slices.SortStableFunc(tallies, func(a, b *tally) int {
		if c := cmp.Compare(b.others, a.others); c != 0 || a.others > 0 {
			return c
		}
		return cmp.Compare(b.sites, a.sites)
	})
	out := make([]string, len(tallies))
	for i, t := range tallies {
		out[i] = t.region
	}
	return out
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
