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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestDatastoreAndFilterMetricsAuthorizeBeforeArgValidation pins the
// metrics authz invariant for the datastore-metrics and filter-values REST
// surfaces: a project/environment/region scope resolves (and authorizes)
// before the time window is judged, like metricQuery and
// bandwidthSources (authz_order_test.go). An unauthorized caller naming a
// bad startTime, endTime or resolutionSeconds reads 403/404, never the
// argument's 400. An authorized caller's 400s are unchanged.
func TestDatastoreAndFilterMetricsAuthorizeBeforeArgValidation(t *testing.T) {
	svc, _ := projectFixture(t)
	svc.Authz = ownWorkspaceOnly("workspace:tea-nobody")
	serveDenied := func(path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
		return rec
	}

	open, _ := projectFixture(t)
	serveOpen := func(path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		open.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	badArgPaths := []string{
		"/v1/metrics/disk-usage?project=prj-x&startTime=bogus",
		"/v1/metrics/disk-usage?project=prj-x&endTime=bogus",
		"/v1/metrics/disk?project=prj-x&resolutionSeconds=1",
		"/v1/metrics/active-connections?project=prj-x&resolutionSeconds=",
		"/v1/metrics/filters/application?project=prj-x&startTime=bogus",
		"/v1/metrics/filters/http?project=prj-x&resolutionSeconds=1",
		"/v1/metrics/filters/path?project=prj-x&statusCode=bogus",
	}

	for _, path := range badArgPaths {
		if rec := serveDenied(path); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
			t.Errorf("denied %s = %d %s, want 403 or 404", path, rec.Code, rec.Body)
		}
	}
	// Control: an authorized caller still reads each argument's 400.
	for _, path := range badArgPaths {
		if rec := serveOpen(path); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized %s = %d %s, want 400", path, rec.Code, rec.Body)
		}
	}
}

// TestGraphQLMetricsFiltersAuthorizesBeforeWindowValidation pins the same
// invariant for GraphQL metricsFilters: the project scope resolves (and
// authorizes) before the start/end window is judged. A denied caller
// naming a bad start reads the authz refusal, never the window's 400; an
// authorized caller's 400 is unchanged.
func TestGraphQLMetricsFiltersAuthorizesBeforeWindowValidation(t *testing.T) {
	denied, _ := projectFixture(t)
	denied.Authz = ownWorkspaceOnly("workspace:tea-nobody")
	open, _ := projectFixture(t)

	query := `{
		metricsFilters(query: {
			filters: [{field: "PROJECT", values: ["prj-x"]}],
			start: "bogus",
			outputFilters: ["INSTANCE"]
		}) { values { field } }
	}`
	exec := func(svc *Service) string {
		t.Helper()
		schema, err := gqlSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		if len(res.Errors) == 0 {
			return ""
		}
		return res.Errors[0].Message
	}

	if msg := exec(denied); msg == "" || strings.Contains(msg, "RFC3339") {
		t.Errorf("denied GraphQL metricsFilters(bad start) = %q, want the authz refusal, not the window's", msg)
	}
	if msg := exec(open); !strings.Contains(msg, "RFC3339") {
		t.Errorf("authorized GraphQL metricsFilters(bad start) = %q, want the window's refusal", msg)
	}
}
