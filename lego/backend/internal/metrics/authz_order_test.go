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

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestRESTMetricsAuthorizesBeforeArgValidation pins the metrics authz
// invariant for the REST app-metrics surface: a project/environment/region
// scope resolves (and authorizes) before semantic argument validation, like
// MCP get_metrics and every per-resource read (activeConnections, diskUsage,
// datastoreAppMetricInWindow). An unauthorized caller naming a bad
// aggregateBy, aggregationMethod, quantile, or aggregateAllMethod reads
// 403/404, never the argument's 400 — otherwise the 400/403 split tells an
// unauthorized caller which argument was wrong.
//
// Explicit-resource reads keep validation before the per-resource reads by
// design: scope resolution cannot authorize without a lookup, and MCP orders
// them the same way (resolve, judge arguments, read each resource), so only
// project/environment/region scopes are pinned here.
func TestRESTMetricsAuthorizesBeforeArgValidation(t *testing.T) {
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
		"/v1/metrics/cpu?project=prj-x&quantile=abc",
		"/v1/metrics/cpu?project=prj-x&quantile=2",
		"/v1/metrics/http-requests?project=prj-x&aggregateBy=bogus",
		"/v1/metrics/cpu?project=prj-x&aggregationMethod=bogus",
		"/v1/metrics/cpu?project=prj-x&aggregateAllMethod=bogus",
		"/v1/metrics/bandwidth-sources?project=prj-x&quantile=abc",
	}

	// A denied caller is refused before any argument is judged, whatever it
	// holds — on metricQuery and on bandwidth-sources, which share
	// parseMetricParams.
	for _, path := range badArgPaths {
		if rec := serveDenied(path); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
			t.Errorf("denied %s = %d %s, want 403 or 404", path, rec.Code, rec.Body)
		}
	}
	// Control: the same caller with valid arguments is still refused.
	if rec := serveDenied("/v1/metrics/cpu?project=prj-x"); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("denied valid cpu read = %d %s, want 403 or 404", rec.Code, rec.Body)
	}

	// Control: an authorized caller still reads each argument's 400 — the
	// reorder changes nothing past authorization.
	for _, path := range badArgPaths {
		if rec := serveOpen(path); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized %s = %d %s, want 400", path, rec.Code, rec.Body)
		}
	}
	if body := serveOpen("/v1/metrics/cpu?project=prj-x&quantile=abc").Body.String(); !strings.Contains(body, "quantile must be a number between 0 and 1") {
		t.Errorf("authorized bad quantile body = %q, want the quantile refusal", body)
	}
}
