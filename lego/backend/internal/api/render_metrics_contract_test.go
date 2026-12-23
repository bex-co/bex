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
	"net/url"
	"sort"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w1/m155: every path under Render's /metrics, with each of its documented
// query parameters, walked through the composed server and the strict request
// validator. The matrix is generated from the pinned spec, so a new Render
// path or parameter fails here until it has a verdict. At filing time REST
// silently ignored aggregateBy and eight Render /metrics paths were bare 404s.

const (
	metricsParamServed = "served"
)

// renderMetricsParamVerdicts records, per Render /metrics path, what each
// documented query parameter does: served (it changes the read), refused (a
// coded 400/501), or ignored with the reason.
var postgresGaugeParamVerdicts = map[string]string{
	"startTime": metricsParamServed, "endTime": metricsParamServed,
	"resolutionSeconds": metricsParamServed, "resource": metricsParamServed,
}

var renderMetricsParamVerdicts = map[string]map[string]string{
	"/metrics/postgres-database-size":                   postgresGaugeParamVerdicts,
	"/metrics/postgres-load":                            postgresGaugeParamVerdicts,
	"/metrics/postgres-replication-slot-active":         postgresGaugeParamVerdicts,
	"/metrics/postgres-replication-slot-lag":            postgresGaugeParamVerdicts,
	"/metrics/postgres-replication-slot-retained-wal":   postgresGaugeParamVerdicts,
	"/metrics/postgres-transaction-id-exhaustion":       postgresGaugeParamVerdicts,
	"/metrics/postgres-transaction-id-exhaustion-limit": postgresGaugeParamVerdicts,
	"/metrics/active-connections":                       {"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed},
	"/metrics/bandwidth":                                {"startTime": metricsParamServed, "endTime": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed},
	"/metrics/bandwidth-sources": {
		"startTime": "served: hourly points; an earlier start than 2025-03-09 is a 400", "endTime": metricsParamServed,
		"resource": metricsParamServed, "service": metricsParamServed,
		"project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed,
	},
	"/metrics/cpu": {
		"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed,
		"project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed,
		"instance": metricsParamServed, "aggregationMethod": "served: AVG; MAX/MIN refused with a 400 (metrics-server snapshots)",
	},
	"/metrics/cpu-limit": {"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed, "instance": metricsParamServed},
	"/metrics/cpu-target": {
		"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed,
		"project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed,
		"instance": "refused: a target is App configuration with no instance axis",
	},
	"/metrics/disk-capacity": {"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed},
	"/metrics/disk-usage":    {"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed},
	"/metrics/filters/application": {
		"startTime": metricsParamServed, "endTime": metricsParamServed,
		"resolutionSeconds": "ignored: instance filter discovery reads pod label values over the window rather than stepped buckets",
		"resource":          metricsParamServed, "service": metricsParamServed,
		"project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed,
	},
	// Render's live API refuses `resource` here though its document declares
	// it (renderLiveQueryRefusals, w6/327), so the walk names the service.
	"/metrics/filters/http": {
		"startTime": metricsParamServed, "endTime": metricsParamServed,
		"resolutionSeconds": "ignored: HTTP filter discovery reads label values and access-log streams over the window rather than stepped buckets",
		"service":           metricsParamServed,
		"project":           metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed,
		"host": metricsParamServed, "statusCode": metricsParamServed,
	},
	"/metrics/filters/path": {
		"resource": metricsParamServed, "service": metricsParamServed,
		"project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed,
		"host": metricsParamServed, "statusCode": metricsParamServed, "path": metricsParamServed,
	},
	"/metrics/http-latency": {
		"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed,
		"project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed,
		"host": metricsParamServed, "path": metricsParamServed, "quantile": metricsParamServed,
	},
	"/metrics/http-requests": {
		"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed,
		"project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed,
		"host": metricsParamServed, "path": metricsParamServed, "aggregateBy": "served: statusCode; host refused with a 400 (no host axis)",
	},
	"/metrics/instance-count": {"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed},
	"/metrics/memory":         {"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed, "instance": metricsParamServed},
	"/metrics/memory-limit":   {"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed, "instance": metricsParamServed},
	"/metrics/memory-target": {
		"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed,
		"project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed,
		"instance": "refused: a target is App configuration with no instance axis",
	},
	"/metrics/replication-lag": {"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed},
}

var renderMetricsParamSamples = map[string]string{
	"startTime": "2026-09-14T19:00:00Z", "endTime": "2026-09-14T20:00:00Z", "resolutionSeconds": "60",
	"resource": "srv-c185th5c2rvvnhbfiltg", "service": "srv-c185th5c2rvvnhbfiltg",
	"project": "prj-c185th5c2rvvnhbfiltg", "environment": "evm-c185th5c2rvvnhbfiltg", "region": "oregon",
	"instance": "srv-c185th5c2rvvnhbfiltg-abc12", "host": "web.onbex.co", "path": "/qa", "quantile": "0.95",
	"aggregateBy": "statusCode", "aggregationMethod": "AVG", "statusCode": "200",
}

// renderMetricsDatastorePaths take a datastore resource; the rest take a service.
var renderMetricsDatastorePaths = map[string]bool{
	"/metrics/active-connections": true, "/metrics/disk-capacity": true,
	"/metrics/disk-usage": true, "/metrics/replication-lag": true,
	"/metrics/postgres-database-size":                   true,
	"/metrics/postgres-load":                            true,
	"/metrics/postgres-replication-slot-active":         true,
	"/metrics/postgres-replication-slot-lag":            true,
	"/metrics/postgres-replication-slot-retained-wal":   true,
	"/metrics/postgres-transaction-id-exhaustion":       true,
	"/metrics/postgres-transaction-id-exhaustion-limit": true,
}

// renderMetricsScope is the parameter a walk names its sample resource with:
// `resource`, or `service` where the operation takes only that (filters/http,
// renderLiveQueryRefusals).
func renderMetricsScope(item *openapi3.PathItem) string {
	if item.Parameters.GetByInAndName("query", "resource") == nil && item.Get.Parameters.GetByInAndName("query", "resource") == nil {
		return "service"
	}
	return "resource"
}

func TestEveryRenderMetricsPathAndParameterHasAVerdict(t *testing.T) {
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}, Deps{APIKeys: newFakeKeyStore()})

	var paths []string
	for path := range contract.document.Paths.Map() {
		if strings.HasPrefix(path, "/metrics/") {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		t.Fatal("the pinned Render spec has no /metrics paths")
	}

	for _, path := range paths {
		item := contract.document.Paths.Find(path)
		if reason, omitted := renderOperationOmissions[item.Get.OperationID]; omitted {
			t.Logf("%s: recorded omission (%s)", path, reason)
			continue
		}
		verdicts, ok := renderMetricsParamVerdicts[path]
		if !ok {
			t.Errorf("%s: no verdict table — serve it, refuse it with a code, or record it as a non-goal", path)
			continue
		}
		specParams := map[string]bool{}
		for _, ref := range append(item.Parameters, item.Get.Parameters...) {
			if ref.Value != nil && ref.Value.In == "query" {
				specParams[ref.Value.Name] = true
			}
		}
		for name := range specParams {
			verdict, ok := verdicts[name]
			switch {
			case !ok:
				t.Errorf("%s: Render parameter %q has no verdict (served, refused, or ignored with a reason)", path, name)
			case strings.HasPrefix(verdict, "ignored") && !strings.Contains(verdict, ": "):
				t.Errorf("%s: %q is ignored without a reason", path, name)
			}
		}
		for name := range verdicts {
			if !specParams[name] {
				t.Errorf("%s: verdict for %q, which Render's spec does not document", path, name)
			}
		}

		// Through the composed server: the path is never a bare mux 404, and no
		// documented parameter is refused as unknown.
		resource := renderMetricsParamSamples["resource"]
		if renderMetricsDatastorePaths[path] {
			resource = "dpg-c185th5c2rvvnhbfiltg"
		}
		scope := renderMetricsScope(item)
		for name := range specParams {
			q := url.Values{scope: {resource}}
			switch name {
			case "resource", "service":
				q = url.Values{name: {resource}}
			case "project":
				q = url.Values{"project": {renderMetricsParamSamples["project"]}}
			case "environment":
				q = url.Values{"environment": {renderMetricsParamSamples["environment"]}}
			case "region":
				q = url.Values{"project": {renderMetricsParamSamples["project"]}, "region": {renderMetricsParamSamples["region"]}}
			case "startTime", "endTime":
				// One bound alone opens or closes the window at now, which the
				// read judges before the resource (w6/329); the pair is a
				// window the read takes.
				q.Set("startTime", renderMetricsParamSamples["startTime"])
				q.Set("endTime", renderMetricsParamSamples["endTime"])
			default:
				q.Set(name, renderMetricsParamSamples[name])
			}
			target := "/v1" + path + "?" + q.Encode()
			rec := do(t, h, http.MethodGet, target, testToken, "")
			body := rec.Body.String()
			if rec.Code == http.StatusNotFound && strings.HasPrefix(body, "404 page not found") {
				t.Errorf("GET %s = bare 404", target)
			}
			if strings.Contains(body, "is not a valid field") {
				t.Errorf("GET %s refused Render's documented %q as unsupported", target, name)
			}
			// The verdict must match what the server does. The sample resource does
			// not exist, so a served or ignored parameter reaches the verb's 404 —
			// never a 400 or 501 — while a refused one is a 4xx or 501.
			refusal := rec.Code == http.StatusBadRequest || rec.Code == http.StatusNotImplemented
			switch verdict := verdicts[name]; {
			case strings.HasPrefix(verdict, "refused"):
				if rec.Code < 400 || (rec.Code >= 500 && rec.Code != http.StatusNotImplemented) {
					t.Errorf("GET %s = %d, but %q is recorded as refused", target, rec.Code, name)
				}
			case refusal:
				t.Errorf("GET %s = %d %s, but %q is recorded as %q", target, rec.Code, body, name, verdict)
			}
		}
	}
}

// w6/337: Render's live /metrics reads refuse a read that names nothing, and a
// region with no project or environment, in sentences of their own, with no
// "bad request: " lead; filters/path answers both a read that names nothing
// and a region alone with one of its own, and a region beside a resource with
// the shared one (read 2026-12-22 on every path of the pinned document).
// A parameter that does not parse answers first, and an empty window after.
func TestRenderMetricsScopeRefusalsAnswerRendersSentences(t *testing.T) {
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}, Deps{APIKeys: newFakeKeyStore()})
	const (
		missing     = "must specify at least one required filter"
		regionAlone = "filtering metrics by region requires a project or environment filter"
		pathMissing = "at least one serviceID, project, or environment is required"
	)
	message := func(query string) (int, string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1"+query, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message
	}

	read := 0
	for path := range contract.document.Paths.Map() {
		item := contract.document.Paths.Find(path)
		if !strings.HasPrefix(path, "/metrics/") {
			continue
		}
		if _, omitted := renderOperationOmissions[item.Get.OperationID]; omitted {
			continue
		}
		read++
		resource := renderMetricsParamSamples["resource"]
		if renderMetricsDatastorePaths[path] {
			resource = "dpg-c185th5c2rvvnhbfiltg"
		}
		named := renderMetricsScope(item) + "=" + resource
		cases := []struct{ query, want string }{{"", missing}}
		// The Postgres reads whose document declares no region refuse it as
		// undeclared, where Render's live reads take it.
		if item.Get.Parameters.GetByInAndName("query", "region") != nil || item.Parameters.GetByInAndName("query", "region") != nil {
			cases = append(cases,
				struct{ query, want string }{"?region=oregon", regionAlone},
				struct{ query, want string }{"?region=mars", regionAlone},
				struct{ query, want string }{"?" + named + "&region=oregon", regionAlone},
			)
		}
		if path == "/metrics/filters/path" {
			cases[0].want, cases[1].want, cases[2].want = pathMissing, pathMissing, pathMissing
		}
		for _, tc := range cases {
			if status, msg := message(path + tc.query); status != http.StatusBadRequest || msg != tc.want {
				t.Errorf("GET %s%s = %d %q, want 400 %q", path, tc.query, status, msg, tc.want)
			}
		}
	}
	if read < 20 {
		t.Fatalf("read %d /metrics paths, want every one the pinned document lists", read)
	}

	// A parameter that does not parse answers before either refusal, and an
	// empty window after them, as on Render.
	for _, query := range []string{"/metrics/http-latency?quantile=7", "/metrics/http-latency?region=oregon&quantile=7"} {
		if status, msg := message(query); status != http.StatusBadRequest || !strings.Contains(msg, "quantile") {
			t.Errorf("GET %s = %d %q, want quantile's 400", query, status, msg)
		}
	}
	for query, want := range map[string]string{
		"/metrics/cpu?startTime=2026-12-22T10:00:00Z&endTime=2026-12-22T09:00:00Z":               missing,
		"/metrics/cpu?region=oregon&startTime=2026-12-22T10:00:00Z&endTime=2026-12-22T09:00:00Z": regionAlone,
	} {
		if status, msg := message(query); status != http.StatusBadRequest || msg != want {
			t.Errorf("GET %s = %d %q, want 400 %q", query, status, msg, want)
		}
	}
}

// w6/337: Render's live /logs reads refuse a read that names nothing, a
// region with no project and an environment with no project in sentences of
// their own (read 2026-12-22), on /logs, /logs/values and /logs/subscribe.
func TestRenderLogsScopeRefusalsAnswerRendersSentences(t *testing.T) {
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}, Deps{APIKeys: newFakeKeyStore()})
	const srv = "srv-c185th5c2rvvnhbfiltg"
	for _, path := range []string{"/logs?", "/logs/values?label=level&", "/logs/subscribe?"} {
		for query, want := range map[string]string{
			"":                                     "must specify at least one resource in filters",
			"region=oregon":                        "region requires project",
			"resource=" + srv + "&region=oregon":   "region requires project",
			"environment=evm-c185th5c2rvvnhbfiltg": "environment requires project",
			"environment=evm-c185th5c2rvvnhbfiltg&region=oregon": "environment requires project",
		} {
			rec := do(t, h, http.MethodGet, "/v1"+path+query, testToken, "")
			var body struct {
				Message string `json:"message"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if rec.Code != http.StatusBadRequest || body.Message != want {
				t.Errorf("GET %s%s = %d %s, want 400 %q", path, query, rec.Code, rec.Body, want)
			}
		}
	}
}

// w6/327: what Render's live filter reads refuse, read 2026-12-22 on the
// reference account's running web service. filters/path takes no window,
// filters/http takes `service` and not `resource`, and every /metrics read
// answers a parameter it does not take with one sentence naming it.
func TestRenderMetricsFilterReadsRefuseWhatRenderRefuses(t *testing.T) {
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}, Deps{APIKeys: newFakeKeyStore()})
	const srv = "srv-c185th5c2rvvnhbfiltg"
	window := "&startTime=2026-12-22T14:00:00Z&endTime=2026-12-22T15:00:00Z"

	for _, tc := range []struct{ query, named string }{
		{"/metrics/filters/path?resource=" + srv + "&startTime=2026-12-22T14:00:00Z", "startTime"},
		{"/metrics/filters/path?resource=" + srv + "&endTime=2026-12-22T15:00:00Z", "endTime"},
		{"/metrics/filters/path?service=" + srv + "&resolutionSeconds=60", "resolutionSeconds"},
		{"/metrics/filters/http?resource=" + srv, "resource"},
		{"/metrics/filters/http?service=" + srv + "&resource=" + srv, "resource"},
		{"/metrics/filters/http?service=" + srv + "&path=/x", "path"},
		{"/metrics/filters/application?resource=" + srv + "&host=x.example.com", "host"},
		{"/metrics/filters/http?service=" + srv + "&instance=" + srv + "-abc12", "instance"},
		{"/metrics/filters/path?resource=" + srv + "&instance=" + srv + "-abc12", "instance"},
		{"/metrics/cpu?resource=" + srv + "&foo=bar", "foo"},
		// Render names one of several at random; bex names the first in order.
		{"/metrics/filters/path?resource=" + srv + "&zzz=1&foo=bar&aaa=2" + window, "aaa"},
		// A caller's name is escaped, never written raw into the message.
		{"/metrics/cpu?resource=" + srv + "&bad%0Aname=1", `bad\nname`},
	} {
		rec := do(t, h, http.MethodGet, "/v1"+tc.query, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if want := "invalid filter parameter: " + tc.named + " is not a valid field"; rec.Code != http.StatusBadRequest || body.Message != want {
			t.Errorf("GET %s = %d %s, want 400 %q", tc.query, rec.Code, rec.Body, want)
		}
	}

	// What Render takes clears the gate and reaches the read, whose sample
	// service does not exist.
	for _, query := range []string{
		"/metrics/filters/path?resource=" + srv + "&host=web.onbex.co&statusCode=200&path=/qa",
		"/metrics/filters/path?service=" + srv,
		"/metrics/filters/http?service=" + srv + window + "&resolutionSeconds=60&host=web.onbex.co&statusCode=200",
		"/metrics/filters/application?resource=" + srv + window,
		"/metrics/filters/application?service=" + srv,
		"/metrics/filters/application?resource=" + srv + "&instance=" + srv + "-abc12&instance=" + srv + "-abc12",
	} {
		if rec := do(t, h, http.MethodGet, "/v1"+query, testToken, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d %s, want the read's 404", query, rec.Code, rec.Body)
		}
	}

	// filters/application takes Render's undeclared `instance` and refuses an
	// id of no instance's shape in its sentence, before the resource's 404
	// (w6/336, read 2026-12-22).
	for _, instance := range []string{"x", "", srv, srv + "-abc12-x"} {
		query := "/metrics/filters/application?resource=" + srv + "&instance=" + instance
		rec := do(t, h, http.MethodGet, "/v1"+query, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if want := "invalid instance id: " + instance; rec.Code != http.StatusBadRequest || body.Message != want {
			t.Errorf("GET %s = %d %s, want 400 %q", query, rec.Code, rec.Body, want)
		}
	}
}

// w8/351: Render types resolutionSeconds as a number of at least 30 on every
// /metrics path, and its pinned client sends a float32. Through the composed
// server, a decimal or exponent spelling clears the strict validator and the
// handler alike (the sample resource does not exist, so it reaches the verb's
// 404), and a refusal never carries a Go parser message.
func TestRenderMetricsResolutionSecondsIsANumber(t *testing.T) {
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}, Deps{APIKeys: newFakeKeyStore()})

	checked := 0
	for path := range contract.document.Paths.Map() {
		item := contract.document.Paths.Find(path)
		if !strings.HasPrefix(path, "/metrics/") || item.Get == nil {
			continue
		}
		if _, omitted := renderOperationOmissions[item.Get.OperationID]; omitted {
			continue
		}
		if item.Get.Parameters.GetByInAndName("query", "resolutionSeconds") == nil && item.Parameters.GetByInAndName("query", "resolutionSeconds") == nil {
			continue
		}
		checked++
		resource := renderMetricsParamSamples["resource"]
		if renderMetricsDatastorePaths[path] {
			resource = "dpg-c185th5c2rvvnhbfiltg"
		}
		for _, value := range []string{"60.0", "1e2", "90.5", "abc", "29"} {
			target := "/v1" + path + "?" + url.Values{renderMetricsScope(item): {resource}, "resolutionSeconds": {value}}.Encode()
			rec := do(t, h, http.MethodGet, target, testToken, "")
			body := rec.Body.String()
			if strings.Contains(body, "strconv") {
				t.Errorf("GET %s leaked a Go parser message: %s", target, body)
			}
			if refused := rec.Code == http.StatusBadRequest; refused != (value == "abc" || value == "29") {
				t.Errorf("GET %s = %d %s", target, rec.Code, body)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no Render /metrics path declares resolutionSeconds")
	}
}

// TestRenderMetricsDatastoreMultiResourceAndInstanceConformance is w34/m589:
// drives all four multi-resource datastore routes and datastore cpu/memory/
// cpu-limit/memory-limit instance/percentage queries through the composed
// server (with strict OpenAPI request validation AND rendertest response
// validation, zero new Allowlist entries).
func TestRenderMetricsDatastoreMultiResourceAndInstanceConformance(t *testing.T) {
	const (
		pgA  = "dpg-c185th5c2rvvnhbfiltg"
		pgB  = "dpg-c185th5c2rvvnhbfilth"
		kvC  = "red-c185th5c2rvvnhbfilti"
		srvD = "srv-c185th5c2rvvnhbfiltj"
		ts   = "2026-11-23T12:00:00Z"
	)
	dbA := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: pgA, Namespace: "tea-cli", Labels: map[string]string{core.LabelTenant: "tea-cli"}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, HighAvailabilityEnabled: true},
	}
	dbB := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: pgB, Namespace: "tea-cli", Labels: map[string]string{core.LabelTenant: "tea-cli"}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-256mb", ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, HighAvailabilityEnabled: true},
	}
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: kvC, Namespace: "tea-cli", Labels: map[string]string{core.LabelTenant: "tea-cli"}},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", StorageGB: 2},
	}
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: srvD, Namespace: "tea-cli", Labels: map[string]string{core.LabelTenant: "tea-cli", core.LabelAppID: srvD}},
		Spec:       appv1alpha1.AppSpec{Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 5}},
	}

	h, _ := serverWith(t, &core.Base{
		Client:    fakeClient(dbA, dbB, kv, app),
		Namespace: "default",
		Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}, Deps{
		APIKeys: newFakeKeyStore(),
		DiskUsage: func(_ context.Context, req metrics.DiskUsageRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: "bytes", Points: []metrics.MetricPoint{{Timestamp: ts, Value: 1024}}}}, nil
		},
		DBConnections: func(_ context.Context, req metrics.DBConnectionsRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.Cluster + "-1"}, Unit: "count", Points: []metrics.MetricPoint{{Timestamp: ts, Value: 7}}}}, nil
		},
		KeyValueStats: func(_ context.Context, req metrics.KeyValueStatsRequest) ([]metrics.MetricSeries, error) {
			unit, val := "bytes", float64(256<<20)
			if req.Dimension == "connections" {
				unit, val = "count", 9
			}
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.Resource + "-0"}, Unit: unit, Points: []metrics.MetricPoint{{Timestamp: ts, Value: val}}}}, nil
		},
		ReplicationLag: func(_ context.Context, req metrics.ReplicationLagRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.Clusters[0] + "-1"}, Unit: "seconds", Points: []metrics.MetricPoint{{Timestamp: ts, Value: 0.3}}}}, nil
		},
		DatastoreResource: func(_ context.Context, req metrics.DatastoreResourceRequest) ([]metrics.MetricSeries, error) {
			switch req.Metric {
			case metrics.MetricCPU:
				return []metrics.MetricSeries{
					{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: "cpu", Points: []metrics.MetricPoint{{Timestamp: ts, Value: 0.25}}},
					{Labels: map[string]string{"instance": req.Resource + "-2"}, Unit: "cpu", Points: []metrics.MetricPoint{{Timestamp: ts, Value: 0.5}}},
				}, nil
			case metrics.MetricCPULimit:
				return []metrics.MetricSeries{
					{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: "cpu", Points: []metrics.MetricPoint{{Timestamp: ts, Value: 0.5}}},
					{Labels: map[string]string{"instance": req.Resource + "-2"}, Unit: "cpu", Points: []metrics.MetricPoint{{Timestamp: ts, Value: 1.0}}},
				}, nil
			case metrics.MetricMemory:
				return []metrics.MetricSeries{
					{Labels: map[string]string{"instance": req.Resource + "-2"}, Unit: "bytes", Points: []metrics.MetricPoint{{Timestamp: ts, Value: float64(256 << 20)}}},
				}, nil
			case metrics.MetricMemoryLimit:
				inst := req.Resource + "-2"
				if req.Kind == metrics.DatastoreKeyValue {
					inst = req.Resource + "-0"
				}
				return []metrics.MetricSeries{
					{Labels: map[string]string{"instance": inst}, Unit: "bytes", Points: []metrics.MetricPoint{{Timestamp: ts, Value: float64(512 << 20)}}},
				}, nil
			default:
				return nil, nil
			}
		},
	})

	for _, tc := range []struct {
		name      string
		target    string
		wantCount int
	}{
		{"multi disk-usage mixed kinds", "/v1/metrics/disk-usage?resource=" + pgA + "&resource=" + srvD + "&resource=" + kvC, 3},
		{"multi disk-capacity mixed kinds", "/v1/metrics/disk-capacity?resource=" + pgA + "&resource=" + srvD + "&resource=" + kvC, 3},
		{"multi active-connections mixed kinds", "/v1/metrics/active-connections?resource=" + pgA + "&resource=" + kvC, 2},
		{"multi replication-lag", "/v1/metrics/replication-lag?resource=" + pgA + "&resource=" + pgB, 2},
		{"pg cpu instance filter", "/v1/metrics/cpu?resource=" + pgA + "&instance=" + pgA + "-2", 1},
		{"pg cpu percentage + instance", "/v1/metrics/cpu?resource=" + pgA + "&instance=" + pgA + "-2&percentage=true", 1},
		{"pg memory percentage + instance", "/v1/metrics/memory?resource=" + pgA + "&instance=" + pgA + "-2&percentage=true", 1},
		{"kv memory percentage + instance", "/v1/metrics/memory?resource=" + kvC + "&instance=" + kvC + "-0&percentage=true", 1},
		{"pg cpu-limit instance filter", "/v1/metrics/cpu-limit?resource=" + pgA + "&instance=" + pgA + "-2", 1},
		{"pg memory-limit instance filter", "/v1/metrics/memory-limit?resource=" + pgA + "&instance=" + pgA + "-2", 1},
		{"pg cpu unknown instance empty", "/v1/metrics/cpu?resource=" + pgA + "&instance=" + pgA + "-99", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, h, http.MethodGet, tc.target, testToken, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s = %d %s", tc.target, rec.Code, rec.Body)
			}
			var series []json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &series); err != nil {
				t.Fatalf("decode %s: %v", rec.Body, err)
			}
			if len(series) != tc.wantCount {
				t.Errorf("GET %s returned %d series, want %d (%s)", tc.target, len(series), tc.wantCount, rec.Body)
			}
		})
	}
}
