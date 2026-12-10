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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

type stubScopeLister struct {
	workspace string
	resources []Resource
	err       error
}

func (s stubScopeLister) ProjectScopeResources(_ context.Context, projectID, envID string) (string, []Resource, error) {
	if s.err != nil {
		return "", nil, s.err
	}
	if projectID == "prj-missing" {
		return "", nil, core.NotFound("project")
	}
	if envID == "evm-missing" {
		return "", nil, core.NotFound("environment")
	}
	if envID == "evm-wrong" && projectID != "" {
		return "", nil, fmt.Errorf("%w: environment does not belong to project", core.ErrBadRequest)
	}
	if envID == "" {
		return s.workspace, s.resources, nil
	}
	var out []Resource
	for _, r := range s.resources {
		if r.EnvironmentID == envID {
			out = append(out, r)
		}
	}
	return s.workspace, out, nil
}

func TestResolveScopeRules(t *testing.T) {
	lister := stubScopeLister{
		workspace: "tea-1",
		resources: []Resource{
			{ID: "srv-web", Name: "web", Type: "web_service", EnvironmentID: "evm-prod"},
			{ID: "srv-static", Name: "docs", Type: "static_site", EnvironmentID: "evm-prod"},
			{ID: "dpg-db", Name: "db", Type: KindPostgres, EnvironmentID: "evm-staging"},
		},
	}
	logsPolicy := ScopePolicy{
		RequireProjectForEnvironment: true,
		MaxResources:                 20,
		Keep:                         func(r Resource) bool { return r.ResourceType() != "" },
	}
	metricsPolicy := ScopePolicy{
		RequireProjectForEnvironment: false,
		MaxResources:                 50,
		Keep:                         func(r Resource) bool { return r.Type != "static_site" },
	}

	// Logs: environment or region without project -> 400.
	if _, err := ResolveScope(context.Background(), lister, ScopeRequest{Environment: "evm-prod"}, logsPolicy); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("logs env without project = %v, want 400", err)
	}
	if _, err := ResolveScope(context.Background(), lister, ScopeRequest{Region: "oregon"}, logsPolicy); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("logs region without project = %v, want 400", err)
	}
	if _, err := ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Region: "fsn1"}, logsPolicy); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("invalid region fsn1 = %v, want 400", err)
	}

	// Logs: project alone skips static site.
	got, err := ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Region: "oregon"}, logsPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Scoped || !slices.Equal(got.IDs, []string{"srv-web", "dpg-db"}) {
		t.Fatalf("logs project scope = %+v", got)
	}

	// Logs: project + environment narrows to evm-prod.
	got, err = ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Environment: "evm-prod"}, logsPolicy)
	if err != nil || !slices.Equal(got.IDs, []string{"srv-web"}) {
		t.Fatalf("logs project+env = %+v, %v", got, err)
	}

	// Logs: project + explicit resource narrows; outside resource is 400.
	got, err = ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Resources: []string{"dpg-db", "dpg-db"}}, logsPolicy)
	if err != nil || !slices.Equal(got.IDs, []string{"dpg-db"}) {
		t.Fatalf("logs project+resource = %+v, %v", got, err)
	}
	if _, err := ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Resources: []string{"srv-outside"}}, logsPolicy); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("outside resource = %v, want 400", err)
	}

	// Metrics: environment alone is allowed, region with environment is allowed.
	got, err = ResolveScope(context.Background(), lister, ScopeRequest{Environment: "evm-staging", Region: "oregon"}, metricsPolicy)
	if err != nil || !slices.Equal(got.IDs, []string{"dpg-db"}) {
		t.Fatalf("metrics env alone = %+v, %v", got, err)
	}
	// Metrics: region without project or environment -> 400.
	if _, err := ResolveScope(context.Background(), lister, ScopeRequest{Region: "frankfurt"}, metricsPolicy); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("metrics region alone = %v, want 400", err)
	}
	// Metrics: unknown project/environment -> 404.
	if _, err := ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-missing"}, metricsPolicy); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing project = %v, want 404", err)
	}
	if _, err := ResolveScope(context.Background(), lister, ScopeRequest{Environment: "evm-missing"}, metricsPolicy); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing env = %v, want 404", err)
	}
	// Metrics: environment outside project -> 400.
	if _, err := ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Environment: "evm-wrong"}, metricsPolicy); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("env outside project = %v, want 400", err)
	}

	// Cap emits structured too_many_resources code.
	many := make([]Resource, 21)
	for i := range many {
		many[i] = Resource{ID: fmt.Sprintf("srv-%02d", i), Type: "web_service"}
	}
	_, err = ResolveScope(context.Background(), stubScopeLister{workspace: "tea-1", resources: many}, ScopeRequest{Project: "prj-1"}, logsPolicy)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != TooManyResourcesCode {
		t.Fatalf("over cap = %v, want coded %s", err, TooManyResourcesCode)
	}
}

// TestResolveScopeCountsEachResourceOnce (w4/m886): a resource named twice
// counts once against MaxResources on every surface sharing ResolveScope —
// Render's API admits a repeated `resource` (a read-only GET /v1/logs naming
// nine services admitted 101 `resource` values). Logs pre-dedupes in
// resolveLogScope, but metrics and bandwidth-sources call ResolveScope
// directly, so the dedupe belongs here, not in each caller.
func TestResolveScopeCountsEachResourceOnce(t *testing.T) {
	lister := stubScopeLister{
		workspace: "tea-1",
		resources: []Resource{
			{ID: "srv-a", Type: "web_service", EnvironmentID: "evm-prod"},
			{ID: "srv-b", Type: "web_service", EnvironmentID: "evm-prod"},
			{ID: "srv-c", Type: "web_service", EnvironmentID: "evm-prod"},
		},
	}
	policy := ScopePolicy{MaxResources: 2}
	repeated := []string{"srv-a", "srv-a", "srv-a"}

	// A named resource repeated past the raw count still reads.
	got, err := ResolveScope(context.Background(), lister, ScopeRequest{Resources: repeated}, policy)
	if err != nil || !slices.Equal(got.IDs, []string{"srv-a"}) {
		t.Errorf("unscoped repeats = %+v, %v; want [srv-a]", got, err)
	}
	got, err = ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Resources: repeated}, policy)
	if err != nil || !got.Scoped || !slices.Equal(got.IDs, []string{"srv-a"}) {
		t.Errorf("scoped repeats = %+v, %v; want scoped [srv-a]", got, err)
	}

	// The boundary counts distinct resources: exactly the cap reads, one
	// more distinct resource is refused with the coded 400.
	got, err = ResolveScope(context.Background(), lister, ScopeRequest{Resources: []string{"srv-a", "srv-b"}}, policy)
	if err != nil || !slices.Equal(got.IDs, []string{"srv-a", "srv-b"}) {
		t.Errorf("at-cap distinct = %+v, %v; want [srv-a srv-b]", got, err)
	}
	for _, req := range []ScopeRequest{
		{Resources: []string{"srv-a", "srv-b", "srv-c"}},
		{Resources: []string{"srv-a", "srv-b", "srv-b", "srv-c"}},
		{Project: "prj-1", Resources: []string{"srv-a", "srv-b", "srv-c"}},
	} {
		_, err := ResolveScope(context.Background(), lister, req, policy)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != TooManyResourcesCode {
			t.Errorf("%+v = %v, want 400 %s", req, err, TooManyResourcesCode)
		}
	}
}

// TestResolveScopeRegion (w8/426): `region` keeps the resources in that region,
// the region each reads back, with an unstamped one in oregon; with no region
// a scope over more than one region is Render's 400 `multiple_regions`.
func TestResolveScopeRegion(t *testing.T) {
	lister := stubScopeLister{
		workspace: "tea-1",
		resources: []Resource{
			{ID: "srv-unstamped", Type: "web_service", EnvironmentID: "evm-prod"},
			{ID: "srv-fra", Type: "web_service", EnvironmentID: "evm-prod", Region: "frankfurt"},
			{ID: "dpg-fra", Type: KindPostgres, EnvironmentID: "evm-prod", Region: "frankfurt"},
			{ID: "red-ore", Type: KindKeyValue, EnvironmentID: "evm-staging", Region: "oregon"},
		},
	}
	policy := ScopePolicy{MaxResources: 2}
	resolve := func(req ScopeRequest) (ResolvedScope, error) {
		return ResolveScope(context.Background(), lister, req, policy)
	}
	for _, tc := range []struct {
		name string
		req  ScopeRequest
		want []string
	}{
		{"frankfurt keeps its own", ScopeRequest{Project: "prj-1", Region: "frankfurt"}, []string{"srv-fra", "dpg-fra"}},
		{"an unstamped resource is in oregon", ScopeRequest{Project: "prj-1", Region: "oregon"}, []string{"srv-unstamped", "red-ore"}},
		{"a region with none of them is empty", ScopeRequest{Project: "prj-1", Region: "ohio"}, []string{}},
		{"environment and region narrow together", ScopeRequest{Environment: "evm-prod", Region: "oregon"}, []string{"srv-unstamped"}},
		{"one region needs no region", ScopeRequest{Environment: "evm-staging"}, []string{"red-ore"}},
		{"named resources in one region need no region", ScopeRequest{Project: "prj-1", Resources: []string{"srv-fra", "dpg-fra"}}, []string{"srv-fra", "dpg-fra"}},
		{"region narrows to a named resource in it", ScopeRequest{Project: "prj-1", Region: "frankfurt", Resources: []string{"dpg-fra"}}, []string{"dpg-fra"}},
	} {
		got, err := resolve(tc.req)
		if err != nil || !slices.Equal(got.IDs, tc.want) {
			t.Errorf("%s: %+v = %v, %v; want %v", tc.name, tc.req, got.IDs, err, tc.want)
		}
	}

	// A resource named outside the region is outside the scope.
	if _, err := resolve(ScopeRequest{Project: "prj-1", Region: "frankfurt", Resources: []string{"srv-unstamped"}}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("oregon resource with region=frankfurt = %v, want 400", err)
	}
	// No region over two regions is multiple_regions, ahead of the cap the
	// region would have brought the scope under, and names both regions.
	for _, req := range []ScopeRequest{
		{Project: "prj-1"},
		{Environment: "evm-prod"},
		{Project: "prj-1", Resources: []string{"srv-unstamped", "srv-fra"}},
	} {
		_, err := resolve(req)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != MultipleRegionsCode || !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%+v = %v, want 400 %s", req, err, MultipleRegionsCode)
			continue
		}
		if regions, _ := coded.Params["regions"].([]string); !slices.Equal(regions, []string{"frankfurt", "oregon"}) {
			t.Errorf("%+v regions = %v, want [frankfurt oregon]", req, coded.Params["regions"])
		}
	}
	// A region still counts against the cap once it narrows.
	many := stubScopeLister{workspace: "tea-1", resources: []Resource{
		{ID: "srv-1", Type: "web_service", Region: "frankfurt"},
		{ID: "srv-2", Type: "web_service", Region: "frankfurt"},
		{ID: "srv-3", Type: "web_service", Region: "frankfurt"},
		{ID: "srv-4", Type: "web_service"},
	}}
	_, err := ResolveScope(context.Background(), many, ScopeRequest{Project: "prj-1", Region: "frankfurt"}, policy)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != TooManyResourcesCode {
		t.Errorf("3 frankfurt resources over a cap of 2 = %v, want %s", err, TooManyResourcesCode)
	}
	if got, err := ResolveScope(context.Background(), many, ScopeRequest{Project: "prj-1", Region: "oregon"}, policy); err != nil || !slices.Equal(got.IDs, []string{"srv-4"}) {
		t.Errorf("oregon of the capped project = %v, %v; want [srv-4]", got.IDs, err)
	}
}

// TestRegionsOrdersRendersRegionPicker (w8/427): a project view's Region
// picker lists the regions its resources are in as Render's bundle does
// (project-metrics-config, 2026-12-02): the region holding the most resources
// first, ties in the resources' order, with an unstamped resource in oregon.
// Render reads static sites back in Global, listed last; a bex region holding
// only static sites is listed after every other the same way, while a static
// site beside other resources is just another resource of its region.
func TestRegionsOrdersRendersRegionPicker(t *testing.T) {
	for _, tc := range []struct {
		name      string
		resources []Resource
		want      []string
	}{
		{"no resources, no regions", nil, []string{}},
		{"one region", []Resource{{ID: "srv-1", Type: "web_service"}, {ID: "dpg-1", Type: KindPostgres, Region: "oregon"}}, []string{"oregon"}},
		{"most resources first", []Resource{
			{ID: "srv-1", Type: "web_service"},
			{ID: "srv-2", Type: "background_worker", Region: "frankfurt"},
			{ID: "dpg-1", Type: KindPostgres, Region: "frankfurt"},
		}, []string{"frankfurt", "oregon"}},
		{"ties keep the resources' order", []Resource{
			{ID: "srv-1", Type: "web_service", Region: "virginia"},
			{ID: "red-1", Type: KindKeyValue, Region: "ohio"},
			{ID: "srv-2", Type: "cron_job", Region: "ohio"},
			{ID: "srv-3", Type: "web_service", Region: "virginia"},
			{ID: "dpg-1", Type: KindPostgres, Region: "singapore"},
		}, []string{"virginia", "ohio", "singapore"}},
		{"static sites alone go last, however many", []Resource{
			{ID: "srv-s1", Type: "static_site", Region: "frankfurt"},
			{ID: "srv-s2", Type: "static_site", Region: "frankfurt"},
			{ID: "srv-s3", Type: "static_site", Region: "ohio"},
			{ID: "srv-1", Type: "web_service"},
		}, []string{"oregon", "frankfurt", "ohio"}},
		{"a static site beside others counts with them", []Resource{
			{ID: "srv-1", Type: "web_service", Region: "frankfurt"},
			{ID: "srv-s1", Type: "static_site", Region: "oregon"},
			{ID: "srv-2", Type: "web_service", Region: "oregon"},
		}, []string{"frankfurt", "oregon"}},
	} {
		if got := Regions(tc.resources); !slices.Equal(got, tc.want) {
			t.Errorf("%s: Regions = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestOneRegion (w8/427): a project view reads a named region's resources in
// order, all of them while they are in one region, and refuses a read over
// two regions with Render's multiple_regions naming both.
func TestOneRegion(t *testing.T) {
	resources := []Resource{
		{ID: "srv-unstamped", Type: "web_service"},
		{ID: "srv-fra", Type: "web_service", Region: "frankfurt"},
		{ID: "dpg-ore", Type: KindPostgres, Region: "oregon"},
	}
	ids := func(rs []Resource) []string {
		out := []string{}
		for _, r := range rs {
			out = append(out, r.ID)
		}
		return out
	}
	for _, tc := range []struct {
		resources []Resource
		region    string
		want      []string
	}{
		{resources, "oregon", []string{"srv-unstamped", "dpg-ore"}},
		{resources, "frankfurt", []string{"srv-fra"}},
		{resources, "virginia", []string{}},
		{resources[:1], "", []string{"srv-unstamped"}},
		{resources[1:2], "", []string{"srv-fra"}},
		{nil, "", []string{}},
	} {
		got, err := OneRegion(tc.resources, tc.region)
		if err != nil || !slices.Equal(ids(got), tc.want) {
			t.Errorf("OneRegion(%v, %q) = %v, %v; want %v", ids(tc.resources), tc.region, ids(got), err, tc.want)
		}
	}
	if len(resources) != 3 || resources[1].ID != "srv-fra" {
		t.Fatalf("OneRegion changed its input: %v", resources)
	}
	var coded *core.CodedError
	if _, err := OneRegion(resources, ""); !errors.As(err, &coded) || coded.Code != MultipleRegionsCode || !slices.Equal(coded.Params["regions"].([]string), []string{"frankfurt", "oregon"}) {
		t.Errorf("OneRegion over two regions = %v, want %s naming frankfurt and oregon", err, MultipleRegionsCode)
	}
}

// TestCheckRegions (w8/428): resources named with no project are read in one
// region. Each is authorized before its region counts: the first refusal in
// the list's order is the answer, never a 400 naming a region.
func TestCheckRegions(t *testing.T) {
	regions := map[string]string{"srv-unstamped": "", "srv-ore": "oregon", "srv-fra": "frankfurt", "dpg-fra": "frankfurt"}
	refused := map[string]error{"srv-hidden": core.NotFound("service"), "srv-forbidden": core.ErrForbidden}
	var mu sync.Mutex
	var read []string
	regionOf := func(_ context.Context, id string) (string, error) {
		mu.Lock()
		read = append(read, id)
		mu.Unlock()
		if err := refused[id]; err != nil {
			return "", err
		}
		return regions[id], nil
	}
	check := func(ids ...string) error {
		read = nil
		return CheckRegions(context.Background(), ids, regionOf)
	}

	for _, ids := range [][]string{
		{"srv-unstamped", "srv-ore"},
		{"srv-fra", "dpg-fra", "srv-fra"},
	} {
		if err := check(ids...); err != nil {
			t.Errorf("%v in one region = %v", ids, err)
		}
	}
	// One resource reads nothing: its read authorizes it.
	if err := check("srv-hidden"); err != nil || len(read) != 0 {
		t.Errorf("one resource = %v after reading %v, want no read", err, read)
	}

	err := check("srv-unstamped", "dpg-fra")
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != MultipleRegionsCode || !errors.Is(err, core.ErrBadRequest) ||
		!slices.Equal(coded.Params["regions"].([]string), []string{"frankfurt", "oregon"}) {
		t.Errorf("an unstamped and a frankfurt resource = %v, want 400 %s naming frankfurt and oregon", err, MultipleRegionsCode)
	}

	for _, tc := range []struct {
		ids  []string
		want error
	}{
		{[]string{"srv-fra", "srv-hidden", "srv-ore"}, core.ErrNotFound},
		{[]string{"srv-ore", "srv-forbidden", "srv-hidden"}, core.ErrForbidden},
		{[]string{"srv-hidden", "srv-forbidden"}, core.ErrNotFound},
	} {
		if err := check(tc.ids...); !errors.Is(err, tc.want) {
			t.Errorf("%v = %v, want the first refusal %v", tc.ids, err, tc.want)
		}
	}

	if err := SameRegion([]string{"oregon", ""}); err != nil {
		t.Errorf("SameRegion(oregon, unstamped) = %v", err)
	}
	if err := SameRegion([]string{"ohio", "frankfurt"}); !errors.As(err, &coded) || coded.Code != MultipleRegionsCode {
		t.Errorf("SameRegion(ohio, frankfurt) = %v, want %s", err, MultipleRegionsCode)
	}
}

// TestRegionlessStaticSiteScopeAndRegions pins w9/m800/t003 (w31/494, w31/501):
// unstamped global static sites never trigger multiple_regions or synthesize an
// oregon region in Regions(), stay in scope when narrowing a project by region,
// and CheckResourceRegions ignores regional=false entries while preserving
// authorization error ordering and genuine multi-region refusals.
func TestRegionlessStaticSiteScopeAndRegions(t *testing.T) {
	lister := stubScopeLister{
		workspace: "tea-global",
		resources: []Resource{
			{ID: "srv-site", Type: "static_site"},
			{ID: "srv-fra", Type: "web_service", Region: "frankfurt"},
		},
	}
	res, err := ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1"}, ScopePolicy{MaxResources: 50})
	if err != nil {
		t.Fatalf("ResolveScope(static_site + frankfurt, no region) = %v, want nil", err)
	}
	if !slices.Equal(res.IDs, []string{"srv-site", "srv-fra"}) {
		t.Errorf("IDs = %v, want [srv-site srv-fra]", res.IDs)
	}

	// Narrowing by region=frankfurt keeps the global static site alongside frankfurt.
	res, err = ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Region: "frankfurt"}, ScopePolicy{MaxResources: 50})
	if err != nil || !slices.Equal(res.IDs, []string{"srv-site", "srv-fra"}) {
		t.Fatalf("ResolveScope(region=frankfurt) = %v, %v; want [srv-site srv-fra]", res.IDs, err)
	}
	res, err = ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Region: "frankfurt", Resources: []string{"srv-site"}}, ScopePolicy{MaxResources: 50})
	if err != nil || !slices.Equal(res.IDs, []string{"srv-site"}) {
		t.Fatalf("ResolveScope(region=frankfurt, resource=srv-site) = %v, %v; want [srv-site]", res.IDs, err)
	}

	// Regions() omits unstamped static sites so no phantom oregon appears.
	if got := Regions(lister.resources); !slices.Equal(got, []string{"frankfurt"}) {
		t.Errorf("Regions(static_site + frankfurt) = %v, want [frankfurt]", got)
	}

	// Static site + two regional services still fails multiple_regions naming only those two regions.
	multi := stubScopeLister{
		workspace: "tea-global",
		resources: []Resource{
			{ID: "srv-site", Type: "static_site"},
			{ID: "srv-ore", Type: "web_service", Region: "oregon"},
			{ID: "srv-fra", Type: "web_service", Region: "frankfurt"},
		},
	}
	var coded *core.CodedError
	if _, err := ResolveScope(context.Background(), multi, ScopeRequest{Project: "prj-1"}, ScopePolicy{MaxResources: 50}); !errors.As(err, &coded) || coded.Code != MultipleRegionsCode || !slices.Equal(coded.Params["regions"].([]string), []string{"frankfurt", "oregon"}) {
		t.Errorf("ResolveScope(static_site + oregon + frankfurt) = %v, want %s(frankfurt, oregon)", err, MultipleRegionsCode)
	}

	// CheckResourceRegions: regionless + frankfurt succeeds; regionless + oregon + frankfurt fails; authz error wins.
	lookup := func(_ context.Context, id string) (string, bool, error) {
		switch id {
		case "srv-site", "bds-img":
			return "", false, nil
		case "srv-fra":
			return "frankfurt", true, nil
		case "srv-ore":
			return "oregon", true, nil
		default:
			return "", false, core.ErrForbidden
		}
	}
	if err := CheckResourceRegions(context.Background(), []string{"srv-site", "srv-fra"}, lookup); err != nil {
		t.Errorf("CheckResourceRegions(site, fra) = %v, want nil", err)
	}
	if err := CheckResourceRegions(context.Background(), []string{"bds-img", "srv-fra"}, lookup); err != nil {
		t.Errorf("CheckResourceRegions(bds-img, fra) = %v, want nil", err)
	}
	if err := CheckResourceRegions(context.Background(), []string{"srv-site", "srv-ore", "srv-fra"}, lookup); !errors.As(err, &coded) || coded.Code != MultipleRegionsCode {
		t.Errorf("CheckResourceRegions(site, ore, fra) = %v, want %s", err, MultipleRegionsCode)
	}
	if err := CheckResourceRegions(context.Background(), []string{"srv-site", "srv-forbidden"}, lookup); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("CheckResourceRegions(site, forbidden) = %v, want ErrForbidden", err)
	}
}

// Narrow keeps only what it accepts of a project or environment, before named
// resources must belong to the scope, leaves the lister's listing alone, and
// needs a project or environment (w2/m852).
func TestResolveScopeNarrow(t *testing.T) {
	resources := []Resource{
		{ID: "srv-web", Type: "web_service", EnvironmentID: "evm-prod"},
		{ID: "dpg-db", Type: KindPostgres, EnvironmentID: "evm-prod"},
		{ID: "dpg-other", Type: KindPostgres, EnvironmentID: "evm-prod", Region: "frankfurt"},
	}
	lister := stubScopeLister{workspace: "tea-1", resources: resources}
	postgres := func(r Resource) bool { return r.Type == KindPostgres }
	policy := ScopePolicy{MaxResources: 50}

	got, err := ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Region: "oregon", Narrow: postgres}, policy)
	if err != nil || !slices.Equal(got.IDs, []string{"dpg-db"}) {
		t.Fatalf("narrowed scope = %+v, %v; want the oregon Postgres", got, err)
	}
	if len(lister.resources) != 3 || lister.resources[0].ID != "srv-web" {
		t.Errorf("narrowing changed the lister's listing: %+v", lister.resources)
	}
	// Narrowed to one region's Postgres, the scope is in one region.
	narrow := func(r Resource) bool { return r.ID == "srv-web" || r.ID == "dpg-db" }
	if _, err := ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Narrow: narrow}, policy); err != nil {
		t.Errorf("a narrowed scope in one region = %v", err)
	}
	if _, err := ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Resources: []string{"srv-web"}, Narrow: postgres}, policy); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "does not belong") {
		t.Errorf("a named resource the narrowing leaves out = %v, want 400", err)
	}
	if _, err := ResolveScope(context.Background(), lister, ScopeRequest{Resources: []string{"dpg-db"}, Narrow: postgres}, policy); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "needs a project or environment") {
		t.Errorf("narrowing named resources alone = %v, want 400", err)
	}
}
