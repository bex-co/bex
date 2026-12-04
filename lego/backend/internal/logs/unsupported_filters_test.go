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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// A Render list-logs filter bex cannot honor is refused by name on every logs
// route, never ignored: ignoring task, taskRun and sandbox widened a filtered
// read to the service's whole log (w8/132). Since w1/m757 `sandbox` reads a
// sandbox group, and beside a service it is a 400 of its own
// (TestTheSandboxFilterBesideAServiceIsRefusedByName).
func TestUnsupportedLogFiltersAreRefusedByName(t *testing.T) {
	svc := newService(map[string][]string{"web-1": {"2026-07-05T00:00:01Z first boot ok"}}, sampleApp("web"), podFor("web", "web-1"))
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=web"); rec.Code != http.StatusOK {
		t.Fatalf("control: unfiltered logs = %d %s", rec.Code, rec.Body.String())
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	reasons := map[string]string{}
	for _, f := range unsupportedLogFilters {
		reasons[f.name] = f.reason
	}
	for _, name := range []string{"task", "taskRun"} {
		for _, route := range []string{"/v1/logs?", "/v1/logs/values?label=instance&", "/v1/logs/subscribe?"} {
			// A subscribe that is not refused streams until its deadline.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route+"resource=web&"+name+"=bogus-w8-132", nil).WithContext(ctx))
			cancel()
			var body struct{ Message string }
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if rec.Code != http.StatusBadRequest || reasons[name] == "" || !strings.Contains(body.Message, strconv.Quote(name)) ||
				!strings.Contains(body.Message, reasons[name]) {
				t.Errorf("%s%s = %d %s, want a 400 naming the filter and its reason", route, name, rec.Code, rec.Body.String())
			}
		}
	}
	// Several unsupported names refuse the same one every time.
	for range 5 {
		rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=web&sandbox=a&taskRun=b&task=c")
		var body struct{ Message string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if !strings.Contains(body.Message, strconv.Quote("task")+" is not supported") {
			t.Fatalf("multi-filter refusal = %d %s, want the first declared filter (task)", rec.Code, rec.Body.String())
		}
	}
}

// Render's `sandbox` filter narrows a sandbox group; on a service it would
// select nothing, so every logs route refuses it by name rather than answer
// the service's whole log (w1/m757), and the sandbox type likewise.
func TestTheSandboxFilterBesideAServiceIsRefusedByName(t *testing.T) {
	svc := newService(map[string][]string{"web-1": {"2026-07-05T00:00:01Z first boot ok"}}, sampleApp("web"), podFor("web", "web-1"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for _, filter := range []string{"sandbox=sbx-d4b2c0j5lhkc73a1b2e0", "type=sandbox"} {
		for _, route := range []string{"/v1/logs?", "/v1/logs/values?label=level&", "/v1/logs/subscribe?"} {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route+"resource=web&"+filter, nil).WithContext(ctx))
			cancel()
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "sandbox group resource (sbg-)") {
				t.Errorf("%s%s = %d %s, want a 400 naming the sandbox group", route, filter, rec.Code, rec.Body.String())
			}
		}
	}
}

// Every query name the pinned Render OpenAPI declares for the logs routes is
// either read into the query or refused: none can pass the strict-query gate
// and then vanish between the gate and the parser (w8/132).
func TestEveryDeclaredLogFilterIsParsedOrRefused(t *testing.T) {
	raw, err := os.ReadFile("../api/openapi/render-public-api-1.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec any
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	// Read by the handlers themselves, not the shared parser.
	handlerLevel := map[string]bool{"ownerId": true, "label": true}
	baseReq := httptest.NewRequest(http.MethodGet, "/v1/logs?resource=web", nil)
	baseResources, baseQuery, err := parseLogParams(baseReq)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/logs", "/logs/values", "/logs/subscribe"} {
		names := declaredQueryNames(t, spec, path)
		if len(names) == 0 {
			t.Fatalf("%s declares no query parameters; the spec path moved", path)
		}
		for _, name := range names {
			if handlerLevel[name] {
				continue
			}
			req := httptest.NewRequest(http.MethodGet, "/v1/logs?resource=web&"+name+"=bex-guard-value", nil)
			resources, query, err := parseLogParams(req)
			if err == nil && reflect.DeepEqual(resources, baseResources) && reflect.DeepEqual(query, baseQuery) {
				t.Errorf("%s declares %q, but the parser neither reads nor refuses it", path, name)
			}
		}
	}
}

// declaredQueryNames resolves a GET operation's query parameter names,
// following the spec's local $refs.
func declaredQueryNames(t *testing.T, spec any, path string) []string {
	t.Helper()
	resolve := func(node any) map[string]any {
		for {
			m, _ := node.(map[string]any)
			ref, ok := m["$ref"].(string)
			if !ok {
				return m
			}
			node = spec
			for _, key := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
				key = strings.NewReplacer("~1", "/", "~0", "~").Replace(key)
				switch n := node.(type) {
				case map[string]any:
					node = n[key]
				case []any:
					i, err := strconv.Atoi(key)
					if err != nil || i >= len(n) {
						t.Fatalf("bad $ref %s", ref)
					}
					node = n[i]
				}
			}
		}
	}
	paths := resolve(spec)["paths"].(map[string]any)
	op := resolve(resolve(paths[path])["get"])
	var names []string
	params, _ := op["parameters"].([]any)
	for _, p := range params {
		if param := resolve(p); param["in"] == "query" {
			names = append(names, param["name"].(string))
		}
	}
	return names
}

// w5/m580 t002: REST logs endpoints honor ownerId instead of ignoring it:
// a foreign workspace answers 403, a resource in another workspace answers 404,
// and an explicit ownerId disambiguates same-named services across workspaces.
func TestLogsRESTHonorsOwnerID(t *testing.T) {
	appA := sampleApp(core.CRName("tea-a", "web"))
	appA.Namespace = "tea-a"
	appA.Labels = map[string]string{core.LabelTenant: "tea-a", core.LabelAppID: "srv-a", core.LabelServiceName: "web"}
	appB := sampleApp(core.CRName("tea-b", "web"))
	appB.Namespace = "tea-b"
	appB.Labels = map[string]string{core.LabelTenant: "tea-b", core.LabelAppID: "srv-b", core.LabelServiceName: "web"}
	podA := podFor(appA.Name, "web-a-1")
	podA.Namespace = "tea-a"
	podB := podFor(appB.Name, "web-b-1")
	podB.Namespace = "tea-b"

	svc := newService(map[string][]string{
		"web-a-1": {"2026-07-05T00:00:01Z alpha-line"},
		"web-b-1": {"2026-07-05T00:00:01Z beta-line"},
	}, appA, appB, podA, podB)
	svc.Base.Workspace = coretest.Workspaces{"tea-a", "tea-b"}
	svc.LabelValues = func(_ context.Context, app, _ string, _ LogQuery) ([]string, error) {
		return []string{app}, nil
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	caller := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: "session"})
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(caller))
		return rec
	}

	// Non-member ownerId refuses with 403 on all three REST log routes.
	for _, path := range []string{
		"/v1/logs?ownerId=tea-foreign&resource=srv-a&startTime=" + fixtureDay,
		"/v1/logs/values?ownerId=tea-foreign&resource=srv-a&label=instance&startTime=" + fixtureDay,
		"/v1/logs/subscribe?ownerId=tea-foreign&resource=srv-a",
	} {
		if rec := get(path); rec.Code != http.StatusForbidden {
			t.Errorf("GET %s = %d %s, want 403", path, rec.Code, rec.Body.String())
		}
	}

	// Mismatched member ownerId refuses srv-a (which lives in tea-a) with 404.
	for _, path := range []string{
		"/v1/logs?ownerId=tea-b&resource=srv-a&startTime=" + fixtureDay,
		"/v1/logs/values?ownerId=tea-b&resource=srv-a&label=instance&startTime=" + fixtureDay,
		"/v1/logs/subscribe?ownerId=tea-b&resource=srv-a",
	} {
		if rec := get(path); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d %s, want 404", path, rec.Code, rec.Body.String())
		}
	}

	// Explicit ownerId disambiguates the same displayed name "web" in tea-b.
	rec := get("/v1/logs?ownerId=tea-b&resource=web&startTime=" + fixtureDay)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "beta-line") || strings.Contains(rec.Body.String(), "alpha-line") {
		t.Fatalf("GET /v1/logs?ownerId=tea-b&resource=web = %d %s, want beta-line only", rec.Code, rec.Body.String())
	}
	rec = get("/v1/logs/values?ownerId=tea-b&resource=web&label=instance&startTime=" + fixtureDay)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "srv-b") || strings.Contains(rec.Body.String(), "srv-a") {
		t.Fatalf("GET /v1/logs/values?ownerId=tea-b&resource=web = %d %s, want srv-b only", rec.Code, rec.Body.String())
	}
}
