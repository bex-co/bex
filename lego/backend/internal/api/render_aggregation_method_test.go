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
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// renderAggregationMethods is what Render's live /metrics reads take as
// aggregationMethod and the metric their refusal names (read live 2026-12-24
// on the reference account, w6/m1168). http-latency takes any one value and
// reads it as none; the filter reads take none at all.
var renderAggregationMethods = map[string]struct {
	metric  string
	methods []string
}{
	"/metrics/cpu":                                      {"CPU", []string{"NONE", "AVG", "MIN", "MAX"}},
	"/metrics/memory":                                   {"MEMORY", []string{"NONE", "AVG", "MIN", "MAX"}},
	"/metrics/cpu-limit":                                {"CPU_LIMIT", []string{"NONE"}},
	"/metrics/cpu-target":                               {"CPU_TARGET", []string{"NONE"}},
	"/metrics/memory-limit":                             {"MEMORY_LIMIT", []string{"NONE"}},
	"/metrics/memory-target":                            {"MEMORY_TARGET", []string{"NONE"}},
	"/metrics/instance-count":                           {"INSTANCES", []string{"NONE"}},
	"/metrics/http-requests":                            {"HTTP_REQUESTS", []string{"SUM"}},
	"/metrics/http-latency":                             {"HTTP_LATENCY", nil},
	"/metrics/bandwidth":                                {"BANDWIDTH", []string{"NONE"}},
	"/metrics/bandwidth-sources":                        {"BANDWIDTH_SOURCES", []string{"NONE"}},
	"/metrics/disk-usage":                               {"DISK_USAGE", []string{"NONE", "AVG", "MIN", "MAX"}},
	"/metrics/disk-capacity":                            {"DISK_CAPACITY", []string{"NONE", "AVG", "MIN", "MAX"}},
	"/metrics/active-connections":                       {"ACTIVE_CONNECTIONS", []string{"NONE"}},
	"/metrics/replication-lag":                          {"REPLICATION_LAG", []string{"NONE", "AVG"}},
	"/metrics/postgres-load":                            {"DATABASE_LOAD", []string{"NONE"}},
	"/metrics/postgres-database-size":                   {"DATABASE_SIZE", []string{"NONE", "AVG", "MIN", "MAX"}},
	"/metrics/postgres-replication-slot-active":         {"DATABASE_REPLICATION_SLOT_ACTIVE", []string{"NONE"}},
	"/metrics/postgres-replication-slot-lag":            {"DATABASE_REPLICATION_SLOT_LAG", []string{"NONE"}},
	"/metrics/postgres-replication-slot-retained-wal":   {"DATABASE_REPLICATION_SLOT_RETAINED_WAL", []string{"NONE"}},
	"/metrics/postgres-transaction-id-exhaustion":       {"DATABASE_TRANSACTION_EXHAUSTION", []string{"NONE"}},
	"/metrics/postgres-transaction-id-exhaustion-limit": {"DATABASE_TRANSACTION_EXHAUSTION_LIMIT", []string{"NONE"}},
}

// renderInstanceReads are the /metrics reads that take an instance; every
// other refuses one (w6/351, w6/358).
var renderInstanceReads = map[string]bool{
	"/metrics/cpu": true, "/metrics/memory": true, "/metrics/cpu-limit": true, "/metrics/memory-limit": true,
	"/metrics/disk-usage": true, "/metrics/disk-capacity": true, "/metrics/active-connections": true,
}

// w6/m1168: every /metrics read of Render's but the filter reads takes
// aggregationMethod through the composed server, the gate included, as
// Render's live reads do: the methods each takes, one value only, and any
// other refused in Render's sentence and place.
func TestRenderMetricsReadsTakeAggregationMethodAsRendersDo(t *testing.T) {
	const (
		ws          = "tea-cli"
		noPrj       = "prj-c185th5c2rvvnhbfiltj"
		oneValue    = "field aggregationMethod only accepts one value"
		missing     = "must specify at least one required filter"
		regionAlone = "filtering metrics by region requires a project or environment filter"
		blankRegion = "the region filter must name a region"
		notAFilter  = "invalid filter for query name"
	)
	now := currentHour()
	start := now.Add(-time.Hour).Format(time.RFC3339)
	end := now.Format(time.RFC3339)
	inverted := "&startTime=" + end + "&endTime=" + start
	prjA, prjB, empty := ids.New(ids.Project), ids.New(ids.Project), ids.New(ids.Project)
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
	h, _ := serverWith(t, &core.Base{
		Client:    fakeClient(app("web-a", webA), app("web-b", webB)),
		Namespace: "default", Workspace: fakeWorkspace{"client-1": ws},
		Clock: func() time.Time { return now }, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		ProjectsStore: w6369Projects{
			projects: []store.Project{{ID: prjA, TenantID: ws, Name: "shop"}, {ID: prjB, TenantID: ws, Name: "blog"}, {ID: empty, TenantID: ws, Name: "empty"}},
			services: map[string][]store.ProjectService{
				prjA: {{ID: webA, Name: "web-a", Type: appv1alpha1.TypeWebService}},
				prjB: {{ID: webB, Name: "web-b", Type: appv1alpha1.TypeWebService}},
			},
		},
	})
	read := func(path string) (int, string, string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+testToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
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
	// answersFirst fails unless the read answers its own 400, not want.
	answersFirst := func(path, query, want string) {
		t.Helper()
		if got, msg, body := read(path + query); got != http.StatusBadRequest || msg == want {
			t.Errorf("GET %s%s = %d %s, want the other parameter's 400 before %q", path, query, got, body, want)
		}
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
		metric := "/v1" + path + "?"
		if strings.HasPrefix(path, "/metrics/filters/") {
			// The filter reads take no aggregationMethod, whatever its value.
			scope := renderMetricsScope(item) + "=" + webA
			for _, value := range []string{"MAX", "NONE", "bogus"} {
				refuses(metric, scope+"&aggregationMethod="+value, http.StatusBadRequest, "invalid filter parameter: aggregationMethod is not a valid field")
			}
			continue
		}
		walked++
		want, ok := renderAggregationMethods[path]
		if !ok {
			t.Errorf("%s: no record of what Render's read takes as aggregationMethod", path)
			continue
		}
		takes := func(method string) bool {
			if want.methods == nil {
				return true
			}
			for _, m := range want.methods {
				if m == method {
					return true
				}
			}
			return false
		}
		resource := webA
		if renderMetricsDatastorePaths[path] {
			resource = "dpg-c185th5c2rvvnhbfiltg"
		}
		nowhere := "srv-c185th5c2rvvnhbfiltg"
		if renderMetricsDatastorePaths[path] {
			nowhere = "dpg-c185th5c2rvvnhbfilug"
		}
		// The read's other required arguments.
		extra := ""
		if path == "/metrics/http-latency" {
			extra = "&quantile=0.5"
		}
		onEmpty := "project=" + empty + extra

		// Each method it takes answers, a lower-case one and a blank one
		// included; an empty project reads nothing.
		for _, method := range []string{"NONE", "AVG", "MIN", "MAX", "SUM", "max", "", "bogus"} {
			status, _, body := read(metric + onEmpty + "&aggregationMethod=" + method)
			upper := strings.ToUpper(method)
			switch {
			case method == "" || takes(upper):
				if status != http.StatusOK || body != "[]" {
					t.Errorf("GET %s aggregationMethod=%q = %d %s, want 200 []", path, method, status, body)
				}
			default:
				if wantMsg := want.metric + " does not support aggregation method " + upper; status != http.StatusBadRequest || !strings.Contains(body, wantMsg) {
					t.Errorf("GET %s aggregationMethod=%q = %d %s, want 400 %q", path, method, status, body, wantMsg)
				}
			}
		}
		if path == "/metrics/http-latency" {
			// Any one value reads as none, refused only when it is two.
			refuses(metric, onEmpty+"&aggregationMethod=MAX&aggregationMethod=MIN", http.StatusBadRequest, oneValue)
			continue
		}

		// A value it does not take, in Render's sentence: the value sent,
		// upper-cased, repeated only when it is made of an id's characters
		// in one case.
		bad, sentence := "bogus", want.metric+" does not support aggregation method BOGUS"
		bare := want.metric + " does not support aggregation method"
		for value, msg := range map[string]string{
			"bogus": sentence, "BOGUS": sentence, "max%20": bare, "%20max": bare, "a%20b": bare, "%3Cx%3E": bare, "srv-abc_1": bare, "MaX": bare,
		} {
			if value == "MaX" && takes("MAX") {
				continue
			}
			refuses(metric, onEmpty+"&aggregationMethod="+value, http.StatusBadRequest, msg)
		}

		// Its place: after a parameter that does not parse, the scope's
		// refusals, the region and the instance.
		with := "&aggregationMethod=" + bad
		answersFirst(metric, onEmpty+with+"&foo=1", sentence)
		answersFirst(metric, onEmpty+with+"&startTime=zz", sentence)
		if item.Get.Parameters.GetByInAndName("query", "resolutionSeconds") != nil {
			answersFirst(metric, onEmpty+with+"&resolutionSeconds=10", sentence)
		}
		refuses(metric, "aggregationMethod="+bad+extra, http.StatusBadRequest, missing)
		refuses(metric, "region=oregon"+with+extra, http.StatusBadRequest, regionAlone)
		refuses(metric, "project="+noPrj+with+extra, http.StatusNotFound, "not found: project: "+noPrj)
		refuses(metric, "project="+prjA+"&resource="+webB+with+extra, http.StatusNotFound, "not found: "+webB)
		refuses(metric, "project="+prjA+"&region=mars"+with+extra, http.StatusBadRequest, `unknown region "mars"`)
		refuses(metric, "project="+prjA+"&region="+with+extra, http.StatusBadRequest, blankRegion)
		if renderInstanceReads[path] {
			refuses(metric, onEmpty+with+"&instance=bogus", http.StatusBadRequest, "invalid instance id: bogus")
			refuses(metric, "resource="+nowhere+with+extra+"&instance=bogus", http.StatusBadRequest, "invalid instance id: bogus")
		} else {
			refuses(metric, onEmpty+with+"&instance=bogus", http.StatusBadRequest, notAFilter)
			refuses(metric, "resource="+nowhere+with+extra+"&instance=bogus", http.StatusBadRequest, notAFilter)
		}
		// Before a resource alone's 404 and an inverted window, on a project
		// that exists too.
		refuses(metric, "resource="+nowhere+with+extra, http.StatusBadRequest, sentence)
		refuses(metric, "resource="+nowhere+with+extra+inverted, http.StatusBadRequest, sentence)
		refuses(metric, onEmpty+with+inverted, http.StatusBadRequest, sentence)
		if resource != webA {
			refuses(metric, "resource="+resource+with+extra, http.StatusBadRequest, sentence)
		}

		// One value only: two, repeated or comma-separated, a blank one beside
		// another included, as a parameter that does not parse.
		for _, two := range []string{"aggregationMethod=MAX&aggregationMethod=MIN", "aggregationMethod=NONE&aggregationMethod=NONE", "aggregationMethod=MAX&aggregationMethod=", "aggregationMethod=max,min"} {
			refuses(metric, onEmpty+"&"+two, http.StatusBadRequest, oneValue)
			refuses(metric, two+extra, http.StatusBadRequest, oneValue)
			refuses(metric, "project="+noPrj+"&"+two+extra, http.StatusBadRequest, oneValue)
			refuses(metric, onEmpty+"&"+two+"&instance=bogus", http.StatusBadRequest, oneValue)
			answersFirst(metric, onEmpty+"&"+two+"&foo=1", oneValue)
			answersFirst(metric, onEmpty+"&"+two+"&startTime=zz", oneValue)
			if item.Get.Parameters.GetByInAndName("query", "resolutionSeconds") != nil {
				answersFirst(metric, onEmpty+"&"+two+"&resolutionSeconds=10", oneValue)
			}
		}
	}
	if walked < 20 {
		t.Fatalf("walked %d /metrics reads, want every one the pinned document lists", walked)
	}
	// statusCode's own one value answers before it.
	refuses("/v1/metrics/", "http-requests?project="+empty+"&aggregationMethod=a&aggregationMethod=b&statusCode=200&statusCode=500", http.StatusBadRequest, "field statusCode only accepts one value")
	// A value it takes still reaches the read, which this server cannot make.
	if status, _, body := read("/v1/metrics/memory?project=" + prjA + "&aggregationMethod=MAX&startTime=" + start + "&endTime=" + end); status != http.StatusServiceUnavailable {
		t.Errorf("GET /metrics/memory with MAX = %d %s, want the read's 503", status, body)
	}
}

// w6/m1168/t006: through the composed server, REST's aggregationMethod and
// MCP's cpuUsageAggregationMethod answer one series with no labels for an
// accepted method, alike, as Render's MCP server sends the method to REST's
// cpu read; GraphQL's aggregationMethod keeps reducing each resource's
// instances, Render's dashboard's (w2/m852).
func TestRenderMetricsAggregationMethodAnswersAlikeOnRESTAndMCP(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	at := func(i int) string { return now.Add(time.Duration(i-3) * time.Minute).Format(time.RFC3339) }
	h, srv := serverWith(t, &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{
		APIKeys: newFakeKeyStore(),
		ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			unit := "cpu"
			if req.Metric == metrics.MetricMemory {
				unit = "bytes"
			}
			return []metrics.MetricSeries{
				{Labels: map[string]string{"instance": "web-1"}, Unit: unit, Points: []metrics.MetricPoint{{Timestamp: at(0), Value: 0.2}, {Timestamp: at(1), Value: 0.6}}},
				{Labels: map[string]string{"instance": "web-2"}, Unit: unit, Points: []metrics.MetricPoint{{Timestamp: at(0), Value: 0.4}, {Timestamp: at(1), Value: 0.2}}},
			}, nil
		},
	})
	type series struct {
		Labels []struct{ Field, Value string } `json:"labels"`
		Unit   string                          `json:"unit"`
		Values []struct {
			Timestamp string  `json:"timestamp"`
			Value     float64 `json:"value"`
		} `json:"values"`
	}
	rest := func(path string) []series {
		t.Helper()
		rec := do(t, h, http.MethodGet, path, testToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
		}
		var out []series
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, metric := range []string{"cpu", "memory"} {
		got := rest("/v1/metrics/" + metric + "?resource=web&aggregationMethod=MAX")
		if len(got) != 1 || len(got[0].Labels) != 0 || len(got[0].Values) != 2 || got[0].Values[0].Value != 0.4 || got[0].Values[1].Value != 0.6 {
			t.Errorf("REST %s MAX = %+v, want one series with no labels reading 0.4 and 0.6", metric, got)
		}
		if got := rest("/v1/metrics/" + metric + "?resource=web&aggregationMethod=NONE"); len(got) != 2 {
			t.Errorf("REST %s NONE = %+v, want both instances' series", metric, got)
		}
	}

	res, err := mcpSessionAs(t, srv, "dana").CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": "web", "metricTypes": []string{"cpu_usage", "memory_usage"}, "cpuUsageAggregationMethod": "MAX",
	}})
	if err != nil || res.IsError {
		t.Fatalf("MCP get_metrics: %v %+v", err, res)
	}
	var answer struct {
		Metrics []struct {
			Type string   `json:"type"`
			Data []series `json:"data"`
		} `json:"metrics"`
	}
	rendertest.DecodeMCPText(t, res, &answer)
	if len(answer.Metrics) != 2 {
		t.Fatalf("MCP get_metrics = %+v, want cpu_usage and memory_usage", answer)
	}
	if want := rest("/v1/metrics/cpu?resource=web&aggregationMethod=MAX"); !reflect.DeepEqual(answer.Metrics[0].Data, want) {
		t.Errorf("MCP cpu_usage MAX = %+v, want REST's %+v", answer.Metrics[0].Data, want)
	}
	if len(answer.Metrics[1].Data) != 2 {
		t.Errorf("MCP memory_usage beside cpu MAX = %+v, want both instances' series", answer.Metrics[1].Data)
	}

	rec := do(t, h, http.MethodPost, "/graphql", testToken,
		`{"query":"{ metrics(query: {filters: [{field: \"RESOURCE\", values: [\"web\"]}], name: \"CPU\", aggregationMethod: \"MAX\"}) { series { labels { field value } } } }"}`)
	if body := rec.Body.String(); rec.Code != http.StatusOK || strings.Contains(body, `"errors"`) || !strings.Contains(body, `"field":"aggregate","value":"MAX"`) || !strings.Contains(body, `"field":"RESOURCE"`) {
		t.Errorf("GraphQL CPU MAX = %d %s, want the resource's instances reduced, labelled with it", rec.Code, body)
	}
}
