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
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Exercise the composed HTTP handler: fragment-only GraphQL tests bypass the
// sanitizer that used to turn these caller errors into "internal error".
func assertQueryError(t *testing.T, h http.Handler, query, want string) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"query": query})
	if err != nil {
		t.Fatal(err)
	}
	rec := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
	var result struct {
		Errors []struct{ Message string } `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Message, want) {
		t.Fatalf("query error = %d %s, want %q", rec.Code, rec.Body, want)
	}
}

func TestMetricsValidationMessagesSurviveGraphQLSanitization(t *testing.T) {
	h, _ := serverWith(t, &core.Base{Client: fakeClient(sampleApp("web"), ownedDB("pg", ""), ownedKV("kv", "")), Namespace: "default"}, Deps{})
	for _, tc := range []struct{ input, message string }{
		{`metrics(query: {name: "FOO_METRIC", filters: [{field: "RESOURCE", values: ["web"]}]})`, "name must be one of ACTIVE_CONNECTIONS|BANDWIDTH|"},
		{`metrics(query: {name: "MEMORY", filters: []})`, "filters must include a RESOURCE, PROJECT, or ENVIRONMENT entry"},
		{`datastoreMetrics(query: {resource: "pg", name: "FOO_METRIC"})`, "name must be one of BANDWIDTH|CONNECTIONS|"},
		{`datastoreMetrics(query: {resource: "", name: "DISK"})`, "resource is required"},
		{`datastoreMetrics(query: {resource: "pg", name: "DISK", kind: "bogus"})`, "kind must be one of database|keyvalue|service"},
		{`datastoreMetrics(query: {resource: "pg", name: "CONNECTIONS"})`, `metric "kv_connections" is key-value-only`},
		{`datastoreMetrics(query: {resource: "kv", name: "DB_CONNECTIONS", kind: "keyvalue"})`, `metric "db_connections" is Postgres-only`},
		{`datastoreMetrics(query: {resource: "web", name: "DB_CONNECTIONS", kind: "service"})`, `metric "db_connections" is not valid for a service resource`},
	} {
		t.Run(tc.input, func(t *testing.T) {
			selection := "{ unit }"
			if strings.HasPrefix(tc.input, "metrics(") {
				selection = "{ series { unit } }" // Render's MetricsResult (w2/m852)
			}
			assertQueryError(t, h, "{ "+tc.input+" "+selection+" }", "bad request: "+tc.message)
		})
	}
}

func TestInvalidQueryRangesAcrossSurfaces(t *testing.T) {
	base := &core.Base{Client: fakeClient(sampleApp("web"), ownedDB("pg", ""),
		ownedDB("dpg-c185th5c2rvvnhbfiltg", ""), ownedKV("red-c185th5c2rvvnhbfiltg", "")), Namespace: "default"}
	h, srv := serverWith(t, base, Deps{
		LogHistory: func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) {
			t.Error("invalid range reached Loki")
			return nil, nil
		},
		LogLabelValues: func(context.Context, string, string, logs.LogQuery) ([]string, error) {
			t.Error("invalid range reached Loki label values")
			return nil, nil
		},
		ResourceMetricsRange: func(context.Context, metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			t.Error("invalid range reached Prometheus")
			return nil, nil
		},
		DiskUsage: func(context.Context, metrics.DiskUsageRequest) ([]metrics.MetricSeries, error) {
			t.Error("invalid datastore range reached Prometheus")
			return nil, nil
		},
	})
	cs := mcpSession(t, srv)
	start := "2026-09-07T06:00:00Z"
	for _, end := range []string{"2026-09-07T00:00:00Z", start} {
		t.Run(end, func(t *testing.T) {
			// Metrics answer Render's /metrics sentence (w6/316), and Render's
			// logs reads and tail theirs, an empty window included (w6/328,
			// w6/338). The other log reads keep the inclusive [t, t] window
			// (w8/043) and refuse only an inverted one, in their own words.
			const metricsMessage, logsMessage, inclusiveMessage = "end time must be after start time",
				"start time must be before end time", "startTime must be before or equal to endTime"
			window := `start: "` + start + `", end: "` + end + `"`
			assertQueryError(t, h, `{ metrics(query: {name: "MEMORY", filters: [{field: "RESOURCE", values: ["web"]}], `+window+`}) { series { unit } } }`, metricsMessage)
			assertQueryError(t, h, `{ datastoreMetrics(query: {resource: "pg", name: "DISK", `+window+`}) { unit } }`, metricsMessage)
			assertQueryError(t, h, `{ logs(resource: "web", startTime: "`+start+`", endTime: "`+end+`") { logs { timestamp } } }`, logsMessage)
			// w4/056: an inverted or empty range must never reach Loki as
			// "internal error".
			assertQueryError(t, h, `{ logLabelValues(resource: "web", label: "level", startTime: "`+start+`", endTime: "`+end+`") }`, logsMessage)
			inverted := end != start
			if inverted {
				assertQueryError(t, h, `{ databaseLogs(id: "dpg-c185th5c2rvvnhbfiltg", startTime: "`+start+`", endTime: "`+end+`") { timestamp } }`, inclusiveMessage)
				assertQueryError(t, h, `{ keyValueLogs(id: "red-c185th5c2rvvnhbfiltg", startTime: "`+start+`", endTime: "`+end+`") { timestamp } }`, inclusiveMessage)
			}
			for _, path := range []string{"/v1/metrics/memory?resource=web", "/v1/metrics/disk?resource=pg", "/v1/logs?ownerId=tea-a&resource=web", "/v1/logs/values?ownerId=tea-a&resource=web&label=level", "/v1/logs/subscribe?ownerId=tea-a&resource=web"} {
				message := metricsMessage
				if strings.HasPrefix(path, "/v1/logs") {
					message = logsMessage
				}
				rec := do(t, h, http.MethodGet, path+"&startTime="+start+"&endTime="+end, testToken, "")
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), message) {
					t.Errorf("%s = %d %s, want bad request with range message", path, rec.Code, rec.Body)
				}
			}
			for _, tc := range []struct {
				tool string
				args map[string]any
				logs bool
			}{
				{"get_metrics", map[string]any{"resource": []string{"web"}, "metricTypes": []string{"memory"}}, false},
				{"get_datastore_metrics", map[string]any{"resource": "pg", "metricTypes": []string{"disk"}}, false},
				{"list_logs", map[string]any{"resource": []string{"web"}}, true},
				{"list_log_label_values", map[string]any{"resource": []string{"web"}, "label": "level"}, true},
			} {
				tc.args["startTime"], tc.args["endTime"] = start, end
				result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
				if err != nil {
					t.Fatal(err)
				}
				message := metricsMessage
				if tc.logs {
					message = logsMessage
				}
				payload, _ := json.Marshal(result.Content)
				if !result.IsError || !strings.Contains(string(payload), message) {
					t.Errorf("%s = %s, want range error", tc.tool, payload)
				}
			}
			// Direct service calls, including datastore log paths and label-value
			// discovery, must refuse the same input even when no adapter checks
			// the window first.
			from, _ := time.Parse(time.RFC3339, start)
			to, _ := time.Parse(time.RFC3339, end)
			for _, resource := range []string{"web", "dpg-c185th5c2rvvnhbfiltg", "red-c185th5c2rvvnhbfiltg"} {
				if !inverted {
					break
				}
				if _, err := srv.Logs.QueryLogs(context.Background(), logs.LogQuery{App: resource, Since: from, End: to}); !errors.Is(err, core.ErrBadRequest) {
					t.Errorf("QueryLogs(%s) = %v, want bad request", resource, err)
				}
				if _, err := srv.Logs.LogLabelValues(context.Background(), logs.LabelLevel, logs.LogQuery{App: resource, Since: from, End: to}); !errors.Is(err, core.ErrBadRequest) {
					t.Errorf("LogLabelValues(%s) = %v, want bad request", resource, err)
				}
			}
		})
	}
}

// w6/339: the composed server answers Render's floor on Render's logs
// surfaces, REST's reads and tail and MCP's tools: a startTime more than 30
// days and an hour back is refused before the store is asked. GraphQL's
// logs, the dashboard's read, clamps it and reads.
func TestRenderLogFloorAcrossSurfaces(t *testing.T) {
	var asked atomic.Int64 // one read can ask the store several times at once
	h, srv := serverWith(t, &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{
		LogHistory: func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) {
			asked.Add(1)
			return nil, nil
		},
		LogLabelValues: func(context.Context, string, string, logs.LogQuery) ([]string, error) {
			asked.Add(1)
			return nil, nil
		},
	})
	cs := mcpSession(t, srv)
	const message = "start time must not be before 30 days ago"
	start := time.Now().UTC().Add(-31 * 24 * time.Hour).Format(time.RFC3339)
	for _, path := range []string{"/v1/logs?ownerId=tea-a&resource=web", "/v1/logs/values?ownerId=tea-a&resource=web&label=level", "/v1/logs/subscribe?ownerId=tea-a&resource=web"} {
		rec := do(t, h, http.MethodGet, path+"&startTime="+start, testToken, "")
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), message) {
			t.Errorf("%s from 31 days back = %d %s, want 400 %q", path, rec.Code, rec.Body, message)
		}
	}
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"list_logs", map[string]any{"resource": []string{"web"}}},
		{"list_log_label_values", map[string]any{"resource": []string{"web"}, "label": "level"}},
	} {
		tc.args["startTime"] = start
		result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil {
			t.Fatal(err)
		}
		payload, _ := json.Marshal(result.Content)
		if !result.IsError || !strings.Contains(string(payload), message) {
			t.Errorf("%s from 31 days back = %s, want %q", tc.tool, payload, message)
		}
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("the store was asked %d times for a refused window", n)
	}
	gql(t, h, `{ logs(resource: "web", startTime: "`+start+`") { logs { timestamp } } }`)
	gql(t, h, `{ logLabelValues(resource: "web", label: "level", startTime: "`+start+`") }`)
	if asked.Load() == 0 {
		t.Error("GraphQL's reads from 31 days back never asked the store, want them read")
	}
}

func TestQueryUpstreamFailuresRemainRedacted(t *testing.T) {
	upstream := errors.New("upstream failed: private-host/internal-token")
	h, _ := serverWith(t, &core.Base{Client: fakeClient(sampleApp("web"), ownedDB("pg", "")), Namespace: "default"}, Deps{
		LogHistory: func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) { return nil, upstream },
		ResourceMetricsRange: func(context.Context, metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			return nil, upstream
		},
		DiskUsage: func(context.Context, metrics.DiskUsageRequest) ([]metrics.MetricSeries, error) { return nil, upstream },
	})
	for _, query := range []string{
		`{ metrics(query: {name: "MEMORY", filters: [{field: "RESOURCE", values: ["web"]}]}) { series { unit } } }`,
		`{ datastoreMetrics(query: {resource: "pg", name: "DISK"}) { unit } }`,
		`{ logs(resource: "web") { logs { timestamp } } }`,
	} {
		assertQueryError(t, h, query, "internal error")
	}
	for _, path := range []string{"/v1/metrics/memory?resource=web", "/v1/metrics/disk?resource=pg", "/v1/logs?ownerId=tea-a&resource=web"} {
		rec := do(t, h, http.MethodGet, path, testToken, "")
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "internal error") || strings.Contains(rec.Body.String(), "private-host") {
			t.Errorf("%s = %d %s, want redacted server error", path, rec.Code, rec.Body)
		}
	}
}

func TestMalformedServiceIDsAcrossSurfaces(t *testing.T) {
	h, srv := serverWith(t, deadIDBase(), Deps{})
	cs := mcpSession(t, srv)
	for _, name := range []string{"srv-", "srv-!!", "srv- x", "srv-100%"} {
		t.Run(name, func(t *testing.T) {
			for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
				body := ""
				if method == http.MethodPatch {
					body = `{ "name": "new-name" }`
				}
				rec := do(t, h, method, "/v1/services/"+url.PathEscape(name), testToken, body)
				if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "not_found") {
					t.Errorf("%s %q = %d %s, want not found", method, name, rec.Code, rec.Body)
				}
			}
			assertQueryError(t, h, `{ service(id: "`+name+`") { id } }`, "not found")
			assertQueryError(t, h, `{ logs(resource: "`+name+`") { logs { timestamp } } }`, "not found")
			result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_service", Arguments: map[string]any{"serviceId": name}})
			if err != nil {
				t.Fatal(err)
			}
			payload, _ := json.Marshal(result.Content)
			if !result.IsError || !strings.Contains(string(payload), "not found") {
				t.Errorf("MCP get_service = %s, want not found", payload)
			}
		})
	}
}
