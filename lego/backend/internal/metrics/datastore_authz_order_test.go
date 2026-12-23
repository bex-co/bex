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

// TestDatastoreAndFilterMetricsRefuseAnUnparsedParameterBeforeTheScope pins
// the datastore-metrics and filter-values REST order on a project scope, as
// metricQuery's (TestRESTMetricsRefuseAnUnparsedParameterBeforeTheScope): the
// scope resolves and authorizes first, so a denied caller leaves its denied
// row, and a bad startTime, endTime or resolutionSeconds is then refused before
// the scope's 403 or 404, as Render refuses it (w6/329). filters/path judges
// its filters after the resource, as Render's does, so a denied caller reads
// 403 or 404 there.
func TestDatastoreAndFilterMetricsRefuseAnUnparsedParameterBeforeTheScope(t *testing.T) {
	serveDenied := func(path string) (*httptest.ResponseRecorder, int) {
		svc, _ := projectFixture(t)
		svc.Authz = ownWorkspaceOnly("workspace:tea-nobody")
		rows := &metricsAuditRows{}
		svc.Audit = rows
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
		return rec, rows.count()
	}

	open, _ := projectFixture(t)
	serveOpen := func(path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		open.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	for _, path := range []string{
		"/v1/metrics/disk-usage?project=prj-x&startTime=bogus",
		"/v1/metrics/disk-usage?project=prj-x&endTime=bogus",
		"/v1/metrics/disk?project=prj-x&resolutionSeconds=1",
		"/v1/metrics/active-connections?project=prj-x&resolutionSeconds=",
		"/v1/metrics/filters/application?project=prj-x&startTime=bogus",
		"/v1/metrics/filters/http?project=prj-x&resolutionSeconds=1",
	} {
		denied, rows := serveDenied(path)
		authorized := serveOpen(path)
		if denied.Code != http.StatusBadRequest || denied.Body.String() != authorized.Body.String() {
			t.Errorf("denied %s = %d %s, want the authorized caller's %d %s", path, denied.Code, denied.Body, authorized.Code, authorized.Body)
		}
		if rows == 0 {
			t.Errorf("denied %s recorded no denied row", path)
		}
	}

	const pathFilter = "/v1/metrics/filters/path?project=prj-x&statusCode=bogus"
	if rec, _ := serveDenied(pathFilter); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("denied %s = %d %s, want 403 or 404", pathFilter, rec.Code, rec.Body)
	}
	if rec := serveOpen(pathFilter); rec.Code != http.StatusBadRequest {
		t.Errorf("authorized %s = %d %s, want 400", pathFilter, rec.Code, rec.Body)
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
