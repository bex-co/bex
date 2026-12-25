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

	// Authorization runs before region validation: lister refusal wins over an
	// invalid region.
	deniedLister := stubScopeLister{err: core.ErrForbidden}
	if _, err := ResolveScope(context.Background(), deniedLister, ScopeRequest{Project: "prj-1", Region: "fsn1"}, logsPolicy); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("denied lister + bad region = %v, want ErrForbidden", err)
	}

	// A region filter that names no one region (w6/384) is a region alone
	// without a project, and beside one is refused before the lister.
	unnamed := core.BadRequestSentence("the region filter must name a region")
	if _, err := ResolveScope(context.Background(), lister, ScopeRequest{RegionErr: unnamed, Resources: []string{"srv-web"}}, metricsPolicy); !errors.Is(err, ErrMetricsRegionAlone) {
		t.Fatalf("unnamed region beside a resource = %v, want ErrMetricsRegionAlone", err)
	}
	if _, err := ResolveScope(context.Background(), deniedLister, ScopeRequest{Project: "prj-1", RegionErr: unnamed}, metricsPolicy); !errors.Is(err, unnamed) {
		t.Fatalf("denied lister + unnamed region = %v, want the region's refusal", err)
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
	// It is the first the scope does not hold, in the order named, a blank
	// one included, kept with its id and judged before the region (w6/356).
	for _, tc := range []struct {
		resources    []string
		region, want string
	}{
		{[]string{"dpg-db", "srv-outside", "srv-other"}, "", "srv-outside"},
		{[]string{"", "dpg-db"}, "", ""},
		{[]string{"dpg-db", ""}, "", ""},
		{[]string{"srv-outside"}, "mars", "srv-outside"},
	} {
		_, err := ResolveScope(context.Background(), lister, ScopeRequest{Project: "prj-1", Region: tc.region, Resources: tc.resources}, ScopePolicy{MaxResources: 50})
		var lost *ScopeNotFound
		if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &lost) || lost.Kind != "" || lost.ID != tc.want {
			t.Errorf("%q region=%q = %v, want the 400 of %q outside the scope", tc.resources, tc.region, err, tc.want)
		}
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

// TestResolveScopeRegion (w8/426, w10/m1020): `region` keeps the resources in
// that region, the region each reads back, with an unstamped one in oregon;
// with no region a scope over more than one region is read whole, never
// Render's 400 `multiple_regions`: every resource runs in one data center.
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

	// A resource of the scope named outside the region reads nothing, as
	// Render's metrics and logs read it (w6/356, w6/369), and one the scope
	// does not hold is outside it before the region is judged.
	outside := ScopeRequest{Project: "prj-1", Region: "frankfurt", Resources: []string{"srv-unstamped", "dpg-fra"}}
	if got, err := resolve(outside); err != nil || !slices.Equal(got.IDs, []string{"dpg-fra"}) || got.RegionHoldsNone {
		t.Errorf("oregon and frankfurt resources with region=frankfurt = %+v, %v; want [dpg-fra]", got, err)
	}
	if got, err := resolve(ScopeRequest{Project: "prj-1", Region: "frankfurt", Resources: []string{"srv-unstamped"}}); err != nil || len(got.IDs) != 0 || got.RegionHoldsNone {
		t.Errorf("an oregon resource with region=frankfurt = %+v, %v; want nothing to read", got, err)
	}
	var lost *ScopeNotFound
	for _, region := range []string{"frankfurt", "ohio", "mars"} {
		if _, err := resolve(ScopeRequest{Project: "prj-1", Region: region, Resources: []string{"srv-elsewhere"}}); !errors.As(err, &lost) || lost.ID != "srv-elsewhere" {
			t.Errorf("a resource outside the scope with region=%s = %v, want it outside the scope", region, err)
		}
	}
	// A region none of the scope's resources are in holds none, a resource
	// of the scope named beside it or not, a regionless static site aside.
	withSite := stubScopeLister{workspace: "tea-1", resources: append(slices.Clone(lister.resources), Resource{ID: "srv-site", Type: "static_site"})}
	for _, req := range []ScopeRequest{
		{Project: "prj-1", Region: "ohio"},
		{Project: "prj-1", Region: "ohio", Resources: []string{"srv-fra"}},
		{Project: "prj-1", Region: "ohio", Resources: []string{"srv-site"}},
		{Environment: "evm-staging", Region: "frankfurt"},
	} {
		if got, err := ResolveScope(context.Background(), withSite, req, policy); err != nil || !got.RegionHoldsNone {
			t.Errorf("%+v = %+v, %v; want a region that holds none", req, got, err)
		}
	}
	for _, req := range []ScopeRequest{{Project: "prj-1"}, {Project: "prj-1", Region: "oregon"}, {Project: "prj-1", Region: "oregon", Resources: []string{"srv-site"}}} {
		if got, err := ResolveScope(context.Background(), withSite, req, ScopePolicy{MaxResources: 50}); err != nil || got.RegionHoldsNone {
			t.Errorf("%+v = %+v, %v; want a region that holds some", req, got, err)
		}
	}
	// No region over two regions reads every resource, in order.
	for _, tc := range []struct {
		req  ScopeRequest
		want []string
	}{
		{ScopeRequest{Project: "prj-1"}, []string{"srv-unstamped", "srv-fra", "dpg-fra", "red-ore"}},
		{ScopeRequest{Environment: "evm-prod"}, []string{"srv-unstamped", "srv-fra", "dpg-fra"}},
		{ScopeRequest{Project: "prj-1", Resources: []string{"srv-unstamped", "srv-fra"}}, []string{"srv-unstamped", "srv-fra"}},
	} {
		got, err := ResolveScope(context.Background(), lister, tc.req, ScopePolicy{MaxResources: 50})
		if err != nil || !slices.Equal(got.IDs, tc.want) {
			t.Errorf("%+v = %v, %v; want %v", tc.req, got.IDs, err, tc.want)
		}
	}
	// No region counts every region against the cap.
	_, err := resolve(ScopeRequest{Project: "prj-1"})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != TooManyResourcesCode || coded.Params["resources"] != 4 {
		t.Errorf("4 resources in two regions over a cap of 2 = %v, want %s over 4", err, TooManyResourcesCode)
	}
	// A region still counts against the cap once it narrows.
	many := stubScopeLister{workspace: "tea-1", resources: []Resource{
		{ID: "srv-1", Type: "web_service", Region: "frankfurt"},
		{ID: "srv-2", Type: "web_service", Region: "frankfurt"},
		{ID: "srv-3", Type: "web_service", Region: "frankfurt"},
		{ID: "srv-4", Type: "web_service"},
	}}
	_, err = ResolveScope(context.Background(), many, ScopeRequest{Project: "prj-1", Region: "frankfurt"}, policy)
	if !errors.As(err, &coded) || coded.Code != TooManyResourcesCode {
		t.Errorf("3 frankfurt resources over a cap of 2 = %v, want %s", err, TooManyResourcesCode)
	}
	if got, err := ResolveScope(context.Background(), many, ScopeRequest{Project: "prj-1", Region: "oregon"}, policy); err != nil || !slices.Equal(got.IDs, []string{"srv-4"}) {
		t.Errorf("oregon of the capped project = %v, %v; want [srv-4]", got.IDs, err)
	}
}

// TestInRegion (w8/427, w10/m1020): a project view reads a named region's
// resources in order, and all of them when it names none, whatever regions
// they are in.
func TestInRegion(t *testing.T) {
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
		{resources, "", []string{"srv-unstamped", "srv-fra", "dpg-ore"}},
		{resources[:1], "", []string{"srv-unstamped"}},
		{resources[1:2], "", []string{"srv-fra"}},
		{nil, "", []string{}},
	} {
		if got := InRegion(tc.resources, tc.region); !slices.Equal(ids(got), tc.want) {
			t.Errorf("InRegion(%v, %q) = %v; want %v", ids(tc.resources), tc.region, ids(got), tc.want)
		}
	}
	if len(resources) != 3 || resources[1].ID != "srv-fra" {
		t.Fatalf("InRegion changed its input: %v", resources)
	}
}

// TestResolveNamed (w8/428, w37/m923, w10/m1020): resources named with no
// project are read each once by the id it resolves to, whatever regions they
// are in. Each is authorized: the first refusal in the list's order is the
// answer.
func TestResolveNamed(t *testing.T) {
	// A service's name resolves to its id, as AuthorizeApp resolves it.
	aliases := map[string]string{"web-fra": "srv-fra", "web-ore": "srv-ore"}
	refused := map[string]error{"srv-hidden": core.NotFound("service"), "srv-forbidden": core.ErrForbidden}
	var mu sync.Mutex
	var read []string
	resolve := func(_ context.Context, name string) (string, error) {
		mu.Lock()
		read = append(read, name)
		mu.Unlock()
		if err := refused[name]; err != nil {
			return "", err
		}
		return cmp.Or(aliases[name], name), nil
	}
	resolveNamed := func(names ...string) ([]string, error) {
		read = nil
		return ResolveNamed(context.Background(), names, resolve)
	}

	for _, tc := range []struct {
		names, want []string
	}{
		{[]string{"srv-unstamped", "srv-ore"}, []string{"srv-unstamped", "srv-ore"}},
		{[]string{"srv-fra", "dpg-fra", "srv-fra"}, []string{"srv-fra", "dpg-fra"}},
		// A service named by its id and its name is one resource, in the
		// place it was first named, under its id.
		{[]string{"srv-fra", "web-fra"}, []string{"srv-fra"}},
		{[]string{"web-fra", "dpg-fra", "srv-fra"}, []string{"srv-fra", "dpg-fra"}},
		{[]string{"web-ore"}, []string{"srv-ore"}},
		// An unstamped (oregon) resource and a frankfurt one, and a
		// frankfurt id beside an oregon name, read together.
		{[]string{"srv-unstamped", "dpg-fra"}, []string{"srv-unstamped", "dpg-fra"}},
		{[]string{"srv-fra", "web-ore", "srv-ore"}, []string{"srv-fra", "srv-ore"}},
	} {
		got, err := resolveNamed(tc.names...)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("ResolveNamed(%v) = %v, %v; want %v", tc.names, got, err, tc.want)
		}
		if len(read) != len(Distinct(tc.names)) {
			t.Errorf("ResolveNamed(%v) authorized %v, want every name once", tc.names, read)
		}
	}

	for _, tc := range []struct {
		ids  []string
		want error
	}{
		{[]string{"srv-fra", "srv-hidden", "srv-ore"}, core.ErrNotFound},
		{[]string{"srv-ore", "srv-forbidden", "srv-hidden"}, core.ErrForbidden},
		{[]string{"srv-hidden", "srv-forbidden"}, core.ErrNotFound},
		{[]string{"srv-fra", "web-fra", "srv-forbidden"}, core.ErrForbidden},
	} {
		if _, err := resolveNamed(tc.ids...); !errors.Is(err, tc.want) {
			t.Errorf("%v = %v, want the first refusal %v", tc.ids, err, tc.want)
		}
	}

	// A long list is looked up no further than its first refusal, and a
	// name repeated is looked up once (w6/418).
	long := []string{"srv-hidden"}
	for i := range 1000 {
		long = append(long, fmt.Sprintf("srv-%04d", i), "srv-hidden")
	}
	if _, err := resolveNamed(long...); !errors.Is(err, core.ErrNotFound) || len(read) > maxConcurrentNamedReads {
		t.Errorf("1,001 names after a refused one = %v after %d lookups, want ErrNotFound after at most %d", err, len(read), maxConcurrentNamedReads)
	}
	if got, err := resolveNamed(slices.Repeat([]string{"web-ore", "srv-ore"}, 500)...); err != nil || !slices.Equal(got, []string{"srv-ore"}) || len(read) != 2 {
		t.Errorf("one service named 1,000 times = %v, %v after %v, want srv-ore after 2 lookups", got, err, read)
	}
}

// TestScopeRequestTrimmed (w37/m923, w34-routine/541): a padded value names
// what it pads, and a blank one is absent.
func TestScopeRequestTrimmed(t *testing.T) {
	got := ScopeRequest{Project: " prj-1 ", Environment: "   ", Region: "\toregon\n", Resources: []string{" srv-x ", "  ", "", "dpg-y"}}.Trimmed()
	want := ScopeRequest{Project: "prj-1", Region: "oregon", Resources: []string{"srv-x", "dpg-y"}}
	if got.Project != want.Project || got.Environment != want.Environment || got.Region != want.Region || !slices.Equal(got.Resources, want.Resources) {
		t.Errorf("Trimmed() = %+v, want %+v", got, want)
	}
	if got := (ScopeRequest{Resources: []string{" "}}).Trimmed(); len(got.Resources) != 0 {
		t.Errorf("Trimmed() of a blank resource = %q, want none", got.Resources)
	}
}

// TestRegionlessStaticSiteScopeAndRegions pins w9/m800/t003 (w31/494, w31/501):
// unstamped global static sites stay in scope when narrowing a project by
// region; a scope or
// named list holding them beside services in two regions is read whole
// (w10/m1020), and ResolveNamed keeps authorization error ordering.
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

	// Static site + two regional services reads all three.
	multi := stubScopeLister{
		workspace: "tea-global",
		resources: []Resource{
			{ID: "srv-site", Type: "static_site"},
			{ID: "srv-ore", Type: "web_service", Region: "oregon"},
			{ID: "srv-fra", Type: "web_service", Region: "frankfurt"},
		},
	}
	if res, err := ResolveScope(context.Background(), multi, ScopeRequest{Project: "prj-1"}, ScopePolicy{MaxResources: 50}); err != nil || !slices.Equal(res.IDs, []string{"srv-site", "srv-ore", "srv-fra"}) {
		t.Errorf("ResolveScope(static_site + oregon + frankfurt) = %v, %v; want all three", res.IDs, err)
	}

	// ResolveNamed: regionless + frankfurt and regionless + oregon + frankfurt read; authz error wins.
	lookup := func(_ context.Context, id string) (string, error) {
		switch id {
		case "srv-site", "bds-img", "srv-fra", "srv-ore":
			return id, nil
		default:
			return "", core.ErrForbidden
		}
	}
	for _, names := range [][]string{{"srv-site", "srv-fra"}, {"bds-img", "srv-fra"}, {"srv-site", "srv-ore", "srv-fra"}} {
		if got, err := ResolveNamed(context.Background(), names, lookup); err != nil || !slices.Equal(got, names) {
			t.Errorf("ResolveNamed(%v) = %v, %v; want every one", names, got, err)
		}
	}
	if _, err := ResolveNamed(context.Background(), []string{"srv-site", "srv-forbidden"}, lookup); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("ResolveNamed(site, forbidden) = %v, want ErrForbidden", err)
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
