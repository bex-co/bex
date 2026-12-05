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
