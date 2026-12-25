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

package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/370: Render's REST /metrics reads and its three log reads refuse a
// region outside its own with 400 `unknown region "<region>"` (read live
// 2026-12-24 with the reference account's Render CLI login, on the project
// holding its running web service and that project's environment):
//
//   - on every /metrics path and on /logs, /logs/values and /logs/subscribe,
//     beside a project, an environment or both; a region alone, or beside
//     resources alone, answers the scope's own sentence (w6/337), and a
//     region beside an environment alone does on the log reads;
//   - case counts: `Oregon` is a region Render does not know;
//   - after a parameter that does not parse and the 404 of a project, an
//     environment or a resource the read cannot find (w6/356, w6/369), and
//     before the window, a zero limit, an instance, a missing quantile, a
//     host and the log filters.
//
// Render repeats any value; bex repeats one only when it is made of an id's
// characters (ADR006). GraphQL and MCP keep the pinned Render CLI's
// sentence, which GraphQL's creates answer too.
func TestRenderMetricsAndLogReadsAnswerAnUnknownRegionInRendersWords(t *testing.T) {
	const (
		ws    = "tea-cli"
		noPrj = "prj-c185th5c2rvvnhbfiltj"
		mars  = `unknown region "mars"`
		cli   = "region must be one of: frankfurt, ohio, oregon, singapore, virginia"
	)
	now := currentHour()
	start := now.Add(-time.Hour).Format(time.RFC3339)
	end := now.Format(time.RFC3339)
	inverted := "&startTime=" + end + "&endTime=" + start
	prjA, prjB := ids.New(ids.Project), ids.New(ids.Project)
	envA, envB := ids.New(ids.Environment), ids.New(ids.Environment)
	webA, webB := ids.New(ids.Service), ids.New(ids.Service)
	app := func(name, id string) *appv1alpha1.App {
		a := conformApp(name, id)
		a.Namespace = ws
		a.Labels[core.LabelTenant] = ws
		a.Spec.Type = appv1alpha1.TypeWebService
		a.Spec.Tier = "starter"
		a.Annotations = map[string]string{appv1alpha1.AnnotationRegion: "oregon"}
		return a
	}
	h, srv := serverWith(t, &core.Base{
		Client:    fakeClient(app("web-a", webA), app("web-b", webB)),
		Namespace: "default", Workspace: fakeWorkspace{"client-1": ws},
		Clock: func() time.Time { return now }, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		ProjectsStore: w6369Projects{
			projects: []store.Project{{ID: prjA, TenantID: ws, Name: "shop"}, {ID: prjB, TenantID: ws, Name: "blog"}},
			envs: []store.Environment{
				{ID: ids.EnvironmentStorageID(envA), ProjectID: prjA, TenantID: ws},
				{ID: ids.EnvironmentStorageID(envB), ProjectID: prjB, TenantID: ws},
			},
			services: map[string][]store.ProjectService{
				prjA: {{ID: webA, Name: "web-a", Type: appv1alpha1.TypeWebService, EnvironmentID: envA}},
				prjB: {{ID: webB, Name: "web-b", Type: appv1alpha1.TypeWebService, EnvironmentID: envB}},
			},
		},
		Region:       "fsn1",
		DashboardURL: "https://dashboard.bex.co",
	})
	read := func(path string) (int, string, string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, path, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
	}
	refuses := func(path, query string, status int, want string) {
		t.Helper()
		if got, msg, body := read(path + query); got != status || msg != want {
			t.Errorf("GET %s%s = %d %s, want %d %q", path, query, got, body, status, want)
		}
	}
	// The region's sentence, whatever else the scope names.
	unknown := map[string]string{
		"project=" + prjA + "&region=mars":                          mars,
		"environment=" + envA + "&region=mars":                      mars,
		"project=" + prjA + "&environment=" + envA + "&region=mars": mars,
		"project=" + prjA + "&region=Oregon":                        "unknown region",
		"project=" + prjA + "&region=fsn1":                          `unknown region "fsn1"`,
		"project=" + prjA + "&region=" + url.QueryEscape("<x>"):     "unknown region",
		"project=" + prjA + "&region=a%20b":                         "unknown region",
	}

	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	walked := 0
	for path := range contract.document.Paths.Map() {
		item := contract.document.Paths.Find(path)
		if !strings.HasPrefix(path, "/metrics/") {
			continue
		}
		if _, omitted := renderOperationOmissions[item.Get.OperationID]; omitted {
			continue
		}
		walked++
		metric := "/v1" + path + "?"
		// A metrics read takes an environment alone.
		for query, want := range unknown {
			refuses(metric, query, http.StatusBadRequest, want)
		}
		// A project or an environment it cannot find answers first.
		refuses(metric, "project="+noPrj+"&region=mars", http.StatusNotFound, "not found: project: "+noPrj)
		refuses(metric, "project="+prjA+"&environment="+envB+"&region=mars", http.StatusNotFound, "not found: environment: "+envB)
		// So does a parameter that does not parse.
		if status, msg, body := read(metric + "project=" + prjA + "&region=mars&foo=bar"); status != http.StatusBadRequest || !strings.Contains(msg, "foo") {
			t.Errorf("GET %s with region=mars and an undeclared parameter = %d %s, want its 400", path, status, body)
		}
		// The window answers after it, on a read that takes one.
		if path != "/metrics/filters/path" {
			refuses(metric, "project="+prjA+"&region=mars"+inverted, http.StatusBadRequest, mars)
		}
	}
	if walked < 20 {
		t.Fatalf("walked %d /metrics paths, want every one the pinned document lists", walked)
	}
	for _, query := range []string{
		"cpu?project=" + prjA + "&region=mars&startTime=garbage",
		"cpu?project=" + prjA + "&region=mars&resolutionSeconds=10",
		"http-requests?project=" + prjA + "&region=mars&statusCode=bogus",
	} {
		if status, msg, body := read("/v1/metrics/" + query); status != http.StatusBadRequest || msg == mars {
			t.Errorf("GET %s = %d %s, want the parameter's 400 first", query, status, body)
		}
	}
	// The instance, a missing quantile and a host answer after it.
	for _, query := range []string{
		"cpu?project=" + prjA + "&region=mars&instance=bogus",
		"http-latency?project=" + prjA + "&region=mars",
		"http-requests?project=" + prjA + "&region=mars&host=web.onbex.co",
	} {
		refuses("/v1/metrics/", query, http.StatusBadRequest, mars)
	}

	for _, path := range []string{"/v1/logs?", "/v1/logs/values?label=instance&", "/v1/logs/subscribe?"} {
		path += "ownerId=" + ws + "&"
		for query, want := range unknown {
			if strings.HasPrefix(query, "environment=") {
				// A log read refuses an environment alone first.
				refuses(path, query, http.StatusBadRequest, "environment requires project")
				continue
			}
			refuses(path, query, http.StatusBadRequest, want)
		}
		refuses(path, "region=mars", http.StatusBadRequest, "region requires project")
		refuses(path, "resource="+webA+"&region=mars", http.StatusBadRequest, "region requires project")
		// What it cannot find answers first.
		refuses(path, "project="+noPrj+"&region=mars", http.StatusNotFound, "not found: project "+noPrj+" not found")
		refuses(path, "project="+prjA+"&environment="+envB+"&region=mars", http.StatusNotFound, "not found: environment: "+envB)
		refuses(path, "project="+prjA+"&resource="+webB+"&region=mars", http.StatusNotFound, "not found: "+webB)
		// So does a parameter that does not parse.
		for _, arg := range []string{"&startTime=garbage", "&limit=abc", "&foo=bar"} {
			if status, msg, body := read(path + "project=" + prjA + "&region=mars" + arg); status != http.StatusBadRequest || msg == mars {
				t.Errorf("GET %sproject=%s&region=mars%s = %d %s, want the parameter's 400 first", path, prjA, arg, status, body)
			}
		}
		// The window, a zero limit, the instance and the filters after it.
		for _, arg := range []string{
			inverted, "&startTime=" + now.Add(time.Hour).Format(time.RFC3339), "&startTime=2020-01-01T00:00:00Z",
			"&limit=0", "&instance=bogus", "&level=bogus", "&statusCode=bogus", "&type=bogus", "&direction=bogus",
		} {
			refuses(path, "project="+prjA+"&region=mars"+arg, http.StatusBadRequest, mars)
		}
	}
	// A project view's tail, bex's own, answers it too.
	refuses("/v1/logs/subscribe?", "ownerId="+ws+"&project="+prjA+"&filterDocument="+url.QueryEscape(`{"version":1,"filters":[]}`)+"&region=mars", http.StatusBadRequest, mars)

	// GraphQL and MCP keep the CLI's sentence.
	rec := do(t, h, http.MethodPost, "/graphql", testToken, `{"query":"{ logs(project:\"`+prjA+`\", region:\"mars\"){ logs { message } } }"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), cli) {
		t.Errorf("GraphQL logs region=mars = %d %s, want %q", rec.Code, rec.Body, cli)
	}
	caller := core.Identity{Subject: "client-1", Method: "api_key"}
	if res := mcpCall(t, srv, caller, "list_logs", map[string]any{"project": prjA, "region": "mars"}); !res.IsError || !strings.Contains(mcpText(res), cli) {
		t.Errorf("MCP list_logs region=mars = %s, want %q", mcpText(res), cli)
	}
}
