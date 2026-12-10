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

// MultipleRegionsCode is Render's structured 400 error code when a project or
// environment query names no `region` and its resources are in more than one
// (pinned OpenAPI, list-logs and 400MetricsBadRequest: "provide `region` to
// query one"), or the resources a query names are (CheckRegions).
const MultipleRegionsCode = "multiple_regions"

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
//     Without `region`, a scope whose resources are in more than one region is
//     400 `multiple_regions`, as on Render.
//   - When neither `project` nor `environment` is set, at least one `resource`
//     is required; each distinct resource counts once against MaxResources,
//     as Render's API admits a repeated one. The named resources are returned
//     unread: their regions are checked by the read, once it has authorized
//     the caller on each (CheckRegions).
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

	// A resource named twice counts once against MaxResources on every
	// surface sharing ResolveScope (logs, metrics, bandwidth-sources), as
	// Render's API admits a repeated `resource`.
	req.Resources = Distinct(req.Resources)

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
		return ResolvedScope{IDs: req.Resources}, nil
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
	all = inRegion(all, req.Region)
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
		want := req.Resources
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

	if req.Region == "" {
		if err := checkOneRegion(selected); err != nil {
			return ResolvedScope{}, err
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

// inRegion keeps the resources in region, the region each reads back
// (resourcemeta.EffectiveRegion, so an unstamped regional one is in oregon),
// plus regionless resources (global static sites), in their order; "" keeps
// every one (w8/426, w9/m800).
func inRegion(resources []Resource, region string) []Resource {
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

// OneRegion is what a project view reads of resources (w8/427): those in
// region when it names one (inRegion), else all of them while they are in one
// region, and Render's `multiple_regions` when they are not.
func OneRegion(resources []Resource, region string) ([]Resource, error) {
	if region != "" {
		return inRegion(resources, region), nil
	}
	return resources, checkOneRegion(resources)
}

// maxConcurrentRegionReads bounds how many resources CheckRegions authorizes
// at once, as a logs page reads them.
const maxConcurrentRegionReads = 8

// CheckRegions is Render's 400 `multiple_regions` for a read of resources
// named with `resource` and no `project` or `environment` that are in more
// than one region (w8/428): Render's logs read "all resources must be in the
// same region", and its metrics answer `multiple_regions` when "the queried
// resources span more than one region". regionOf authorizes the caller on one
// resource as its read would and answers the region it reads back. A refusal
// is the answer, the first in ids' order as a read's is, so the 400 never
// names the region of a resource the caller may not read. Fewer than two ids
// read nothing.
func CheckRegions(ctx context.Context, ids []string, regionOf func(context.Context, string) (string, error)) error {
	return CheckResourceRegions(ctx, ids, func(ctx context.Context, id string) (string, bool, error) {
		r, err := regionOf(ctx, id)
		return r, true, err
	})
}

// CheckResourceRegions is CheckRegions for callers whose named resources may
// include regionless ones (global static sites, image-backed Build Sources).
// regionOf authorizes each resource and returns regional=false for regionless
// resources so they never contribute a synthetic default region to
// multiple_regions, while preserving empty-string unstamped regional semantics
// in CheckRegions and SameRegion (w9/m800).
func CheckResourceRegions(ctx context.Context, ids []string, regionOf func(context.Context, string) (region string, regional bool, err error)) error {
	if len(ids) < 2 {
		return nil
	}
	type result struct {
		region   string
		regional bool
		err      error
	}
	results := make([]result, len(ids))
	var g errgroup.Group
	g.SetLimit(maxConcurrentRegionReads)
	for i, id := range ids {
		g.Go(func() error {
			r, ok, err := regionOf(ctx, id)
			results[i] = result{region: r, regional: ok, err: err}
			return nil
		})
	}
	_ = g.Wait() // each resource keeps its own error
	regions := make([]string, 0, len(ids))
	for _, res := range results {
		if res.err != nil {
			return res.err
		}
		if res.regional {
			regions = append(regions, res.region)
		}
	}
	return SameRegion(regions)
}

// SameRegion is CheckRegions over the regions of named resources a read has
// already authorized.
func SameRegion(regions []string) error {
	return oneRegion(regions, "name resources in one region")
}

// checkOneRegion is Render's 400 `multiple_regions` for a scope whose
// resources are in more than one region and that names no region to read
// (w8/426). Regionless resources (global static sites) do not contribute a
// region (w9/m800).
func checkOneRegion(resources []Resource) error {
	regions := make([]string, 0, len(resources))
	for _, r := range resources {
		if isRegionlessResource(r) {
			continue
		}
		regions = append(regions, r.Region)
	}
	return oneRegion(regions, "provide region to query one")
}

// oneRegion is Render's 400 `multiple_regions` when regions, each read back
// as resourcemeta.EffectiveRegion does (an unstamped one is in oregon), hold
// more than one, naming them in its params and, after them, hint: how to
// read one.
func oneRegion(regions []string, hint string) error {
	effective := make([]string, len(regions))
	for i, r := range regions {
		effective[i] = resourcemeta.EffectiveRegion(r)
	}
	slices.Sort(effective)
	effective = slices.Compact(effective)
	if len(effective) < 2 {
		return nil
	}
	return core.NewBadRequestError(
		MultipleRegionsCode,
		fmt.Sprintf("the queried resources are in more than one region (%s) — %s", strings.Join(effective, ", "), hint),
		map[string]any{"regions": effective},
	)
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
