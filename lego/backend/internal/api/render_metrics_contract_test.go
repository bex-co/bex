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
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	"github.com/bex-co/bex/lego/backend/internal/store"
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
		"instance": metricsParamServed, "aggregationMethod": "served: NONE, AVG, MIN and MAX; AVG, MIN and MAX answer one series with no labels (w6/m1168)",
	},
	"/metrics/cpu-limit": {"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed, "instance": metricsParamServed},
	"/metrics/cpu-target": {
		"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed,
		"project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed,
		"instance": "refused: Render's live read answers `invalid filter for query name` (w6/351)",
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
		"host": metricsParamServed, "path": metricsParamServed, "aggregateBy": "served: statusCode and host",
	},
	"/metrics/instance-count": {"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed},
	"/metrics/memory":         {"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed, "instance": metricsParamServed},
	"/metrics/memory-limit":   {"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed, "project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed, "instance": metricsParamServed},
	"/metrics/memory-target": {
		"startTime": metricsParamServed, "endTime": metricsParamServed, "resolutionSeconds": metricsParamServed, "resource": metricsParamServed, "service": metricsParamServed,
		"project": metricsParamServed, "environment": metricsParamServed, "region": metricsParamServed,
		"instance": "refused: Render's live read answers `invalid filter for query name` (w6/351)",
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
			if path == "/metrics/http-latency" {
				// Render's live read requires it (w6/342).
				q.Set("quantile", renderMetricsParamSamples["quantile"])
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
		// The Postgres reads, whose document declares no region, take it as
		// Render's live reads do (w6/348).
		cases := []struct{ query, want string }{
			{"", missing},
			{"?region=oregon", regionAlone},
			{"?region=mars", regionAlone},
			{"?" + named + "&region=oregon", regionAlone},
			{"?" + renderMetricsScope(item) + "=&region=oregon", regionAlone},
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
	for _, path := range []string{"/logs?ownerId=tea-cli&", "/logs/values?ownerId=tea-cli&label=level&", "/logs/subscribe?ownerId=tea-cli&"} {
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

// w6/348: Render's seven live Postgres gauge reads take project, environment,
// service and region, which their document does not declare, and read every
// Postgres a read names or its scope holds, though the document asks for one
// at a time (read 2026-12-23 on the reference account's Postgres and the
// project and environment holding it).
func TestRenderPostgresGaugesTakeAScope(t *testing.T) {
	const (
		ws  = "tea-cli"
		pgA = "dpg-c185th5c2rvvnhbfiltg"
		pgB = "dpg-c185th5c2rvvnhbfilth"
		prj = "prj-c185th5c2rvvnhbfiltg"
		env = "evm-c185th5c2rvvnhbfiltg"
	)
	database := func(name string) *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ws, Labels: map[string]string{core.LabelTenant: ws}},
			Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-256mb"},
			Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady},
		}
	}
	webID := ids.New(ids.Service)
	web := conformApp("web", webID)
	web.Labels[core.LabelTenant] = ws
	var clusters []string
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(database(pgA), database(pgB), web), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": ws},
	}, Deps{
		APIKeys: newFakeKeyStore(),
		PostgresGauges: func(_ context.Context, req metrics.PostgresGaugeRequest) ([]metrics.MetricSeries, error) {
			clusters = append(clusters, req.Cluster)
			labels := map[string]string{}
			if req.Metric == metrics.MetricDatabaseSize {
				labels[metrics.LabelDatabaseName] = "app"
			}
			return []metrics.MetricSeries{{Labels: labels, Unit: "unitless", Points: []metrics.MetricPoint{{Timestamp: "2026-12-23T11:00:00Z", Value: 1}}}}, nil
		},
	})
	srv.Metrics.Projects = &round9Projects{
		workspace: ws,
		byProject: map[string][]savedsearch.Resource{prj: {
			{ID: pgA, Type: savedsearch.KindPostgres, EnvironmentID: env, Region: "oregon"},
			{ID: pgB, Type: savedsearch.KindPostgres, EnvironmentID: env, Region: "oregon"},
			{ID: webID, Type: appv1alpha1.TypeWebService, EnvironmentID: env, Region: "oregon"},
		}},
		envProj: map[string]string{env: prj},
	}

	for _, path := range []string{
		"postgres-load", "postgres-database-size", "postgres-replication-slot-active",
		"postgres-replication-slot-lag", "postgres-replication-slot-retained-wal",
		"postgres-transaction-id-exhaustion", "postgres-transaction-id-exhaustion-limit",
	} {
		for query, want := range map[string][]string{
			"project=" + prj:                       {pgA, pgB},
			"environment=" + env:                   {pgA, pgB},
			"project=" + prj + "&region=oregon":    {pgA, pgB},
			"project=" + prj + "&region=ohio":      nil,
			"service=" + pgA:                       {pgA},
			"resource=" + pgA + "&resource=" + pgB: {pgA, pgB},
		} {
			clusters = nil
			target := "/v1/metrics/" + path + "?" + query
			rec := do(t, h, http.MethodGet, target, testToken, "")
			var series []json.RawMessage
			_ = json.Unmarshal(rec.Body.Bytes(), &series)
			sort.Strings(clusters)
			if rec.Code != http.StatusOK || len(series) != len(want) || strings.Join(clusters, ",") != strings.Join(want, ",") {
				t.Errorf("GET %s = %d %s, read %v; want 200 with a series of each of %v", target, rec.Code, rec.Body, clusters, want)
			}
		}
		if rec := do(t, h, http.MethodGet, "/v1/metrics/"+path+"?project=prj-c185th5c2rvvnhbfiltj", testToken, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s of a project that exists nowhere = %d %s, want 404", path, rec.Code, rec.Body)
		}
	}
}

// w6/348: Render reads a blank `resource` or `service` as a resource that
// exists nowhere, 404 `not found: `, named alone or beside a resource that
// exists, and `not found` on filters/path, after a region alone and a
// parameter that does not parse (read 2026-12-23). Beside a project it is a
// resource the project does not hold, `not found: ` on filters/path too
// (TestRenderMetricsResourceOutsideItsScopeExistsNowhere, w6/356).
func TestRenderMetricsBlankResourceExistsNowhere(t *testing.T) {
	const ws = "tea-cli"
	webID := ids.New(ids.Service)
	web := conformApp("web", webID)
	web.Labels[core.LabelTenant] = ws
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(web), Namespace: "default", Workspace: fakeWorkspace{"client-1": ws},
	}, Deps{APIKeys: newFakeKeyStore()})
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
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
		scope := renderMetricsScope(item)
		want := "not found: "
		if path == "/metrics/filters/path" {
			want = "not found"
		}
		for _, query := range []string{
			scope + "=",
			scope + "=%20",
			scope + "=&" + scope + "=" + webID,
			scope + "=" + webID + "&" + scope + "=",
		} {
			if path == "/metrics/http-latency" {
				query += "&quantile=0.95"
			}
			rec := do(t, h, http.MethodGet, "/v1"+path+"?"+query, testToken, "")
			var body struct {
				Message string `json:"message"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if rec.Code != http.StatusNotFound || body.Message != want {
				t.Errorf("GET %s?%s = %d %s, want 404 %q", path, query, rec.Code, rec.Body, want)
			}
		}
	}
	if read < 20 {
		t.Fatalf("read %d /metrics paths, want every one the pinned document lists", read)
	}
	// A parameter that does not parse answers first.
	if rec := do(t, h, http.MethodGet, "/v1/metrics/cpu?resource=&startTime=garbage", testToken, ""); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "startTime") {
		t.Errorf("GET cpu?resource=&startTime=garbage = %d %s, want startTime's 400", rec.Code, rec.Body)
	}
}

// w6/356: Render reads a resource named beside a project or environment that
// does not hold it as one that exists nowhere, 404 `not found: <id>`, on every
// /metrics path, filters/path and a blank resource included: one of another
// project, one in no project, one that exists nowhere, the first such of
// several in the order named. It answers after a parameter that does not
// parse and before the window, a region outside Render's and a missing
// quantile; one the scope holds in another region reads nothing (read
// 2026-12-23 on the reference account's web service and Postgres, and two of
// its projects).
func TestRenderMetricsResourceOutsideItsScopeExistsNowhere(t *testing.T) {
	const (
		ws      = "tea-cli"
		prjA    = "prj-c185th5c2rvvnhbfiltg"
		prjB    = "prj-c185th5c2rvvnhbfilth"
		envA    = "evm-c185th5c2rvvnhbfiltg"
		missing = "srv-c185th5c2rvvnhbfiltj"
		past    = "&endTime=2020-01-01T00:00:00Z" // an hour back from now ends before it starts
	)
	webA, webB, loose := ids.New(ids.Service), ids.New(ids.Service), ids.New(ids.Service)
	pgA, pgB := ids.New(ids.Postgres), ids.New(ids.Postgres)
	var apps []client.Object
	for name, id := range map[string]string{"web-a": webA, "web-b": webB, "loose": loose} {
		app := conformApp(name, id)
		app.Spec.Type = appv1alpha1.TypeWebService
		app.Labels[core.LabelTenant] = ws
		apps = append(apps, app)
	}
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(apps...), Namespace: "default", Workspace: fakeWorkspace{"client-1": ws},
	}, Deps{APIKeys: newFakeKeyStore()})
	srv.Metrics.Projects = &round9Projects{
		workspace: ws,
		byProject: map[string][]savedsearch.Resource{
			prjA: {
				{ID: webA, Type: appv1alpha1.TypeWebService, EnvironmentID: envA, Region: "oregon"},
				{ID: pgA, Type: savedsearch.KindPostgres, EnvironmentID: envA, Region: "oregon"},
			},
			prjB: {
				{ID: webB, Type: appv1alpha1.TypeWebService, Region: "oregon"},
				{ID: pgB, Type: savedsearch.KindPostgres, Region: "oregon"},
			},
		},
		envProj: map[string]string{envA: prjA},
	}
	read := func(query string) (int, string, string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1"+query, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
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
		in, out := webA, webB
		if renderMetricsDatastorePaths[path] {
			in, out = pgA, pgB
		}
		scope := renderMetricsScope(item) + "="
		for query, want := range map[string]string{
			scope + out + "&project=" + prjA:                       "not found: " + out,
			scope + out + "&environment=" + envA:                   "not found: " + out,
			scope + loose + "&project=" + prjA:                     "not found: " + loose,
			scope + missing + "&project=" + prjA:                   "not found: " + missing,
			scope + in + "&" + scope + out + "&project=" + prjA:    "not found: " + out,
			scope + out + "&" + scope + loose + "&project=" + prjA: "not found: " + out,
			scope + loose + "&" + scope + out + "&project=" + prjA: "not found: " + loose,
			scope + out + "&" + scope + "&project=" + prjA:         "not found: " + out,
			scope + "&" + scope + in + "&project=" + prjA:          "not found: ",
			scope + "&project=" + prjA:                             "not found: ",
			scope + "&environment=" + envA:                         "not found: ",
			scope + out + "&project=" + prjA + "&region=mars":      "not found: " + out,
			scope + out + "&project=" + prjA + "&region=oregon":    "not found: " + out,
			// A value of other characters than an id's is not repeated (ADR006).
			scope + "SRV-UPPER&project=" + prjA: "not found",
		} {
			if status, msg, body := read(path + "?" + query); status != http.StatusNotFound || msg != want {
				t.Errorf("GET %s?%s = %d %s, want 404 %q", path, query, status, body, want)
			}
		}
		// The window answers after it, on a read that takes one.
		if path != "/metrics/filters/path" {
			query := scope + out + "&project=" + prjA + "&startTime=2026-12-22T10:00:00Z" + past
			if status, msg, body := read(path + "?" + query); status != http.StatusNotFound || msg != "not found: "+out {
				t.Errorf("GET %s?%s = %d %s, want 404 %q", path, query, status, body, "not found: "+out)
			}
		}
		// A parameter that does not parse answers first.
		if status, msg, body := read(path + "?" + scope + out + "&project=" + prjA + "&foo=bar"); status != http.StatusBadRequest || !strings.Contains(msg, "foo") {
			t.Errorf("GET %s with an undeclared parameter = %d %s, want its 400", path, status, body)
		}
		// One the scope holds in another region reads nothing.
		query := scope + in + "&project=" + prjA + "&region=frankfurt"
		if path == "/metrics/http-latency" {
			query += "&quantile=0.95"
		}
		if status, _, body := read(path + "?" + query); status != http.StatusOK || body != "[]" {
			t.Errorf("GET %s?%s = %d %s, want 200 []", path, query, status, body)
		}
	}
	if walked < 20 {
		t.Fatalf("walked %d /metrics paths, want every one the pinned document lists", walked)
	}
	for _, query := range []string{
		"/metrics/cpu?resource=" + webB + "&project=" + prjA + "&startTime=bogus",
		"/metrics/cpu?resource=" + webB + "&project=" + prjA + "&resolutionSeconds=10",
	} {
		if status, _, body := read(query); status != http.StatusBadRequest {
			t.Errorf("GET %s = %d %s, want the parameter's 400 first", query, status, body)
		}
	}
	// The instance and the quantile answer after it.
	for _, query := range []string{
		"/metrics/cpu?resource=" + webB + "&project=" + prjA + "&instance=bogus",
		"/metrics/instance-count?resource=" + webB + "&project=" + prjA + "&instance=bogus",
		"/metrics/http-latency?resource=" + webB + "&environment=" + envA,
	} {
		if status, msg, body := read(query); status != http.StatusNotFound || msg != "not found: "+webB {
			t.Errorf("GET %s = %d %s, want 404 %q", query, status, body, "not found: "+webB)
		}
	}
	// A web service named on a Postgres read answers no series, alone or
	// beside its project.
	for _, path := range []string{
		"postgres-load", "postgres-database-size", "postgres-replication-slot-active",
		"postgres-replication-slot-lag", "postgres-replication-slot-retained-wal",
		"postgres-transaction-id-exhaustion", "postgres-transaction-id-exhaustion-limit",
		"replication-lag", "disk-usage",
	} {
		for _, query := range []string{"?resource=" + webA, "?resource=" + webA + "&project=" + prjA} {
			if status, _, body := read("/metrics/" + path + query); status != http.StatusOK || body != "[]" {
				t.Errorf("GET %s%s = %d %s, want 200 []", path, query, status, body)
			}
		}
	}
}

// w6/348: Render's live /logs/values judges `label` before ownerId, the
// filters and the scope, and after a startTime, endTime or limit that does
// not convert and an undeclared parameter: none, or a blank one, answers
// `label is required`, and one it does not take `invalid label: <label>`. It
// reads the last of several, and takes labels its document's enum does not
// list (read 2026-12-23 on the reference account).
func TestRenderLogValuesJudgeTheLabelFirst(t *testing.T) {
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}, Deps{APIKeys: newFakeKeyStore()})
	const (
		required = "label is required"
		bogus    = "invalid label: bogus"
		noScope  = "must specify at least one resource in filters"
	)
	for query, want := range map[string]string{
		"ownerId=tea-cli":              required,
		"":                             required,
		"ownerId=tea-cli&label=":       required,
		"ownerId=tea-cli&label=bogus":  bogus,
		"label=bogus":                  bogus,
		"ownerId=tea-cli&label=region": "invalid label: region",
		"ownerId=tea-cli&label=bogus&direction=sideways": bogus,
		"ownerId=tea-cli&label=bogus&limit=0":            bogus,
		"ownerId=tea-cli&label=bogus&limit=":             bogus,
		// A negative or too large limit does not convert (w6/361).
		"ownerId=tea-cli&label=bogus&limit=-1":            "invalid limit: negative",
		"ownerId=tea-cli&label=bogus&limit=101":           "invalid limit: too large",
		"label=bogus&limit=-1":                            "invalid limit: negative",
		"ownerId=tea-cli&label=bogus&region=oregon":       bogus,
		"ownerId=tea-cli&label=level&label=bogus":         bogus,
		"ownerId=tea-cli&label=bogus&label=level":         noScope,
		"ownerId=tea-cli&label=path":                      noScope,
		"ownerId=tea-cli&label=build":                     noScope,
		"ownerId=tea-cli&label=resource":                  noScope,
		"ownerId=tea-cli&label=taskRun":                   noScope,
		"ownerId=tea-cli&label=bogus&foo=1":               `could not parse filter parameters: schema: invalid path "foo"`,
		"ownerId=tea-cli&label=Level":                     "invalid label",
		"ownerId=tea-cli&label=" + url.QueryEscape("a b"): "invalid label",
	} {
		rec := do(t, h, http.MethodGet, "/v1/logs/values?"+query, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusBadRequest || body.Message != want {
			t.Errorf("GET /logs/values?%s = %d %s, want 400 %q", query, rec.Code, rec.Body, want)
		}
	}
	// A time or limit that does not convert answers before the label.
	for _, query := range []string{"label=bogus&startTime=garbage", "label=bogus&endTime=", "label=bogus&limit=abc", "startTime=garbage"} {
		rec := do(t, h, http.MethodGet, "/v1/logs/values?ownerId=tea-cli&"+query, testToken, "")
		if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "label") {
			t.Errorf("GET /logs/values?%s = %d %s, want the time's or limit's 400", query, rec.Code, rec.Body)
		}
	}
}

// w6/354: Render's three live log reads refuse a read that names no
// workspace, or a blank one, with `ownerId is required`: after an undeclared
// parameter, a startTime, endTime or limit that does not convert and
// /logs/values' label, and before a direction, a zero limit, an instance and
// the scope (read 2026-12-23 on the reference account). bex had read such a
// read as the caller's default workspace. A negative or too large limit does
// not convert, and a blank one is absent (w6/361).
func TestRenderLogReadsRequireAnOwner(t *testing.T) {
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}, Deps{APIKeys: newFakeKeyStore()})
	const (
		required = "ownerId is required"
		noScope  = "must specify at least one resource in filters"
		srv      = "srv-c185th5c2rvvnhbfiltg"
	)
	message := func(t *testing.T, path string) (int, string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, path, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message
	}
	for _, read := range []string{"/v1/logs?", "/v1/logs/values?label=level&", "/v1/logs/subscribe?"} {
		for _, query := range []string{
			"resource=" + srv,
			"resource=" + srv + "&ownerId=",
			"",
			"ownerId=",
			"resource=" + srv + "&direction=sideways",
			"resource=" + srv + "&limit=0",
			"resource=" + srv + "&limit=",
			"resource=" + srv + "&instance=bogus",
			"region=oregon",
			"resource=srv-doesnotexist00000000",
		} {
			if code, got := message(t, read+query); code != http.StatusBadRequest || got != required {
				t.Errorf("GET %s%s = %d %q, want 400 %q", read, query, code, got, required)
			}
		}
		// What does not convert, and a parameter the read does not declare,
		// answer first.
		for _, query := range []string{"resource=" + srv + "&startTime=garbage", "resource=" + srv + "&endTime=garbage"} {
			if code, got := message(t, read+query); code != http.StatusBadRequest || got == "" || got == required {
				t.Errorf("GET %s%s = %d %q, want the parameter's own 400", read, query, code, got)
			}
		}
		// So does a limit Render's parser refuses: one that is no integer, a
		// negative one and one past the read's maximum (w6/361).
		for query, want := range map[string]string{
			"resource=" + srv + "&limit=abc":  `invalid limit: "abc"`,
			"resource=" + srv + "&limit=-1":   "invalid limit: negative",
			"resource=" + srv + "&limit=1001": "invalid limit: too large",
		} {
			if code, got := message(t, read+query); code != http.StatusBadRequest || got != want {
				t.Errorf("GET %s%s = %d %q, want 400 %q", read, query, code, got, want)
			}
		}
		// A read naming its workspace passes the gate to the scope.
		if code, got := message(t, read+"ownerId=tea-cli"); code != http.StatusBadRequest || got != noScope {
			t.Errorf("GET %sownerId=tea-cli = %d %q, want 400 %q", read, code, got, noScope)
		}
	}
	if code, got := message(t, "/v1/logs?resource="+srv+"&foo=1"); code != http.StatusBadRequest || got != `could not parse filter parameters: schema: invalid path "foo"` {
		t.Errorf("GET /v1/logs?foo=1 = %d %q, want the undeclared parameter's 400", code, got)
	}
	// /logs/values judges its label before the workspace.
	for query, want := range map[string]string{
		"/v1/logs/values?resource=" + srv:                  "label is required",
		"/v1/logs/values?resource=" + srv + "&label=":      "label is required",
		"/v1/logs/values?resource=" + srv + "&label=bogus": "invalid label: bogus",
	} {
		if code, got := message(t, query); code != http.StatusBadRequest || got != want {
			t.Errorf("GET %s = %d %q, want 400 %q", query, code, got, want)
		}
	}
}

// w6/353: through the composed server and Render's request gate, the three
// log reads answer an `instance` value of no instance's shape in Render's
// sentence, and take a service's instance id of any slug.
func TestRenderLogReadsRefuseAMalformedInstance(t *testing.T) {
	app := eventsApp()
	loki := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"streams","result":[]}}`))
	}))
	t.Cleanup(loki.Close)
	h, _ := serverWith(t, &core.Base{Client: fakeClient(app), Namespace: "default", Authz: &fakeChecker{allow: true}}, Deps{
		LogHistory: logs.NewLokiSource(loki.URL, loki.Client()),
	})
	resource := app.Labels[store.LabelAppID]
	for _, tc := range []struct{ path, instance, want string }{
		{"/v1/logs", "bogus", "invalid instance ID bogus"},
		{"/v1/logs", "a-b-c", "invalid instance ID a-b-c"},
		{"/v1/logs", "dpg-c185th5c2rvvnhbfiltg-a", "invalid instance ID dpg-c185th5c2rvvnhbfiltg-a"},
		{"/v1/logs/values?label=level", "bogus", "invalid instance ID bogus"},
		{"/v1/logs/subscribe", "bogus", "invalid instance ID bogus"},
	} {
		sep := "?"
		if strings.Contains(tc.path, "?") {
			sep = "&"
		}
		rec := do(t, h, http.MethodGet, tc.path+sep+"ownerId=tea-a&resource="+resource+"&instance="+tc.instance, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusBadRequest || body.Message != tc.want {
			t.Errorf("GET %s instance=%s = %d %s, want 400 %q", tc.path, tc.instance, rec.Code, rec.Body, tc.want)
		}
	}
	for _, instance := range []string{"srv-x-abcde", resource + "-ABCDEF"} {
		if rec := do(t, h, http.MethodGet, "/v1/logs?ownerId=tea-a&resource="+resource+"&instance="+instance, testToken, ""); rec.Code != http.StatusOK {
			t.Errorf("GET /v1/logs instance=%s = %d %s, want 200", instance, rec.Code, rec.Body)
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
			q := url.Values{renderMetricsScope(item): {resource}, "resolutionSeconds": {value}}
			if path == "/metrics/http-latency" {
				q.Set("quantile", renderMetricsParamSamples["quantile"])
			}
			target := "/v1" + path + "?" + q.Encode()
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
		// A Postgres's series name no instance, so its instances are refused
		// (TestRenderMetricsRefuseAPostgresInstanceAsRendersLiveRead, w6/371).
		{"pg cpu percentage", "/v1/metrics/cpu?resource=" + pgA + "&percentage=true", 2},
		{"kv cpu instance filter", "/v1/metrics/cpu?resource=" + kvC + "&instance=" + kvC + "-2", 1},
		{"kv cpu percentage + instance", "/v1/metrics/cpu?resource=" + kvC + "&instance=" + kvC + "-2&percentage=true", 1},
		{"kv memory percentage + instance", "/v1/metrics/memory?resource=" + kvC + "&instance=" + kvC + "-0&percentage=true", 1},
		{"kv cpu-limit instance filter", "/v1/metrics/cpu-limit?resource=" + kvC + "&instance=" + kvC + "-2", 1},
		{"kv memory-limit instance filter", "/v1/metrics/memory-limit?resource=" + kvC + "&instance=" + kvC + "-0", 1},
		{"kv cpu unknown instance empty", "/v1/metrics/cpu?resource=" + kvC + "&instance=" + kvC + "-99", 0},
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

// w6/342: what Render's live /metrics reads answer, read 2026-12-22 on the
// reference account's running web service, through the composed server. The
// HTTP reads take one integer statusCode, which the pinned document does not
// declare; http-latency requires its quantile; cpu and memory refuse an
// instance id of no instance's shape; a service's active connections are [];
// and a resource that exists nowhere answers `not found: <id>`. Each refusal
// that holds for every resource answers before that resource's 404.
func TestRenderMetricsReadsAnswerWhatRendersLiveReadAnswers(t *testing.T) {
	const (
		ws      = "tea-cli"
		missing = "srv-c185th5c2rvvnhbfiltg"
		past    = "&endTime=2020-01-01T00:00:00Z" // an hour back from now ends before it starts
	)
	webID := ids.New(ids.Service)
	web := conformApp("web", webID)
	web.Spec.Type = appv1alpha1.TypeWebService
	web.Labels[core.LabelTenant] = ws
	var statusCodes [][]string
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(web), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": ws}, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		RequestMetrics: func(_ context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
			statusCodes = append(statusCodes, req.StatusCodes)
			return []metrics.MetricSeries{{Labels: map[string]string{}, Unit: "count", Points: []metrics.MetricPoint{{Timestamp: "2026-12-22T21:40:00Z", Value: 7}}}}, nil
		},
		ResourceMetricsRange: func(context.Context, metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": "web-6f7d9c-x2x7k"}, Unit: "cpu", Points: []metrics.MetricPoint{{Timestamp: "2026-12-22T21:40:00Z", Value: 0.2}}}}, nil
		},
	})
	srv.Metrics.Projects = &round9Projects{workspace: ws}
	read := func(query string) (int, string, string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+query, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
	}

	// statusCode reaches the read on both HTTP reads, as one code.
	for _, query := range []string{
		"http-requests?resource=" + webID + "&statusCode=200",
		"http-latency?resource=" + webID + "&quantile=0.95&statusCode=0200",
	} {
		statusCodes = nil
		if status, _, body := read(query); status != http.StatusOK || body == "[]" || len(statusCodes) != 1 || strings.Join(statusCodes[0], ",") != "200" {
			t.Errorf("GET %s = %d %s, read %v; want 200 with the requests answered 200", query, status, body, statusCodes)
		}
	}
	// A code no response carries matches nothing, with no read.
	statusCodes = nil
	if status, _, body := read("http-requests?resource=" + webID + "&statusCode=999"); status != http.StatusOK || body != "[]" || len(statusCodes) != 0 {
		t.Errorf("GET http-requests statusCode=999 = %d %s, read %v; want 200 [] and no read", status, body, statusCodes)
	}

	// The refusals, in Render's words, each before a missing resource's 404
	// and, but a missing quantile and an instance id, a missing project's.
	const (
		badCode     = "invalid filter parameter: could not parse input abc for field statusCode"
		oneCode     = "field statusCode only accepts one value"
		noQuantile  = "required parameter [quantile] not present"
		badInstance = "invalid instance id: bogus"
	)
	for _, tc := range []struct {
		query, want  string
		afterProject bool
	}{
		{"http-requests?%s&statusCode=abc", badCode, false},
		{"http-latency?%s&quantile=0.95&statusCode=abc&quantile=2", badCode, false},
		{"http-requests?%s&statusCode=200&statusCode=404", oneCode, false},
		{"http-requests?%s&statusCode=200,404", oneCode, false},
		{"http-latency?%s&quantile=", "invalid filter parameter: could not parse input  for field quantile", false},
		{"http-latency?%s&quantile=abc", "invalid filter parameter: could not parse input abc for field quantile", false},
		// A value of other characters than an id's is not repeated (ADR006).
		{"http-latency?%s&quantile=Sk-Live", "invalid filter parameter: could not parse input for field quantile", false},
		{"http-requests?%s&statusCode=Sk-Live", "invalid filter parameter: could not parse input for field statusCode", false},
		{"http-latency?%s", noQuantile, true},
		{"http-latency?%s" + past, noQuantile, true},
		{"cpu?%s&instance=bogus", badInstance, true},
		{"memory?%s&instance=bogus" + past, badInstance, true},
		{"cpu-limit?%s&instance=" + webID, "invalid instance id: " + webID, true},
	} {
		for _, scope := range []string{"resource=" + webID, "resource=" + missing, "project=prj-missing"} {
			query := strings.Replace(tc.query, "%s", scope, 1)
			status, msg, body := read(query)
			if scope == "project=prj-missing" && tc.afterProject {
				if status != http.StatusNotFound {
					t.Errorf("GET %s = %d %s, want the project's 404 first", query, status, body)
				}
				continue
			}
			if status != http.StatusBadRequest || msg != tc.want {
				t.Errorf("GET %s = %d %s, want 400 %q", query, status, body, tc.want)
			}
		}
	}

	// An instance id of no instance names nothing; one of a resource that
	// exists nowhere answers that resource's 404 once the window holds.
	for query, want := range map[string]struct {
		status int
		msg    string
	}{
		"cpu?resource=" + webID + "&instance=" + webID + "-abcde": {http.StatusOK, ""},
		"cpu?resource=" + webID + "&instance=a-b-c":               {http.StatusNotFound, "not found: a-b"},
		"cpu?resource=" + webID + "&instance=a-b-c" + past:        {http.StatusBadRequest, "end time must be after start time"},
	} {
		if status, msg, body := read(query); status != want.status || msg != want.msg || (status == http.StatusOK && body != "[]") {
			t.Errorf("GET %s = %d %s, want %d %q", query, status, body, want.status, want.msg)
		}
	}

	// A service has no active connections: [] once it is read and the
	// window holds.
	if status, _, body := read("active-connections?resource=" + webID); status != http.StatusOK || body != "[]" {
		t.Errorf("GET active-connections of a service = %d %s, want 200 []", status, body)
	}
	if status, msg, body := read("active-connections?resource=" + webID + past); status != http.StatusBadRequest || msg != "end time must be after start time" {
		t.Errorf("GET active-connections of a service with an empty window = %d %s, want the window's 400", status, body)
	}

	// A resource that exists nowhere answers `not found: <id>` on every read
	// of the pinned document but filters/path, which answers `not found`, as
	// does one named beside a resource that exists, or by a name.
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
		id := missing
		if renderMetricsDatastorePaths[path] {
			id = "dpg-c185th5c2rvvnhbfiltg"
		}
		query := strings.TrimPrefix(path, "/metrics/") + "?" + renderMetricsScope(item) + "=" + id
		if path == "/metrics/http-latency" {
			query += "&quantile=0.95"
		}
		want := "not found: " + id
		if path == "/metrics/filters/path" {
			want = "not found"
		}
		if status, msg, body := read(query); status != http.StatusNotFound || msg != want {
			t.Errorf("GET %s = %d %s, want 404 %q", query, status, body, want)
		}
	}
	if walked < 20 {
		t.Fatalf("walked %d /metrics paths, want every one the pinned document lists", walked)
	}
	for query, want := range map[string]string{
		"cpu?resource=" + webID + "&resource=" + missing:   "not found: " + missing,
		"cpu?resource=bogus":                               "not found: bogus",
		"active-connections?resource=" + missing:           "not found: " + missing,
		"bandwidth?resource=red-c185th5c2rvvnhbfiltg":      "not found: red-c185th5c2rvvnhbfiltg",
		"cpu?resource=" + url.QueryEscape("Not An Id"):     "not found",
		"filters/application?resource=" + missing + past:   "end time must be after start time",
		"http-latency?resource=" + missing + "&quantile=2": "quantile must be a number between 0 and 1",
	} {
		status, msg, body := read(query)
		wantStatus := http.StatusNotFound
		if !strings.HasPrefix(want, "not found") {
			wantStatus = http.StatusBadRequest
		}
		if status != wantStatus || !strings.HasSuffix(msg, want) {
			t.Errorf("GET %s = %d %s, want %d %q", query, status, body, wantStatus, want)
		}
	}
}

// w6351Projects is one project holding a web service, with one environment,
// and a second project with an environment of its own, served to the real
// projects feature.
type w6351Projects struct {
	sweepProjectStore
	project, other store.Project
	env, otherEnv  store.Environment
	web            store.ProjectService
}

func (p w6351Projects) GetProject(_ context.Context, id string) (store.Project, error) {
	for _, project := range []store.Project{p.project, p.other} {
		if id == project.ID {
			return project, nil
		}
	}
	return store.Project{}, fmt.Errorf("project: %w", store.ErrNotFound)
}

func (p w6351Projects) GetEnvironment(_ context.Context, id string) (store.Environment, error) {
	for _, env := range []store.Environment{p.env, p.otherEnv} {
		if ids.EnvironmentStorageID(id) == env.ID {
			return env, nil
		}
	}
	return store.Environment{}, fmt.Errorf("environment: %w", store.ErrNotFound)
}

func (p w6351Projects) ListProjectServices(_ context.Context, projectID string) ([]store.ProjectService, error) {
	if projectID == p.project.ID {
		return []store.ProjectService{p.web}, nil
	}
	return nil, nil
}

// w6/351: what Render's live /metrics reads answered beyond w6/342 (read
// 2026-12-23 with the reference account's Render CLI login): a project or
// environment it cannot find is `not found: project: <id>`, `instance` on a
// read whose series have no instance is `invalid filter for query name`,
// http-latency takes aggregateBy, an aggregateBy it does not take is `field
// aggregateBy has invalid value: <v>`, and a statusCode that does not parse
// answers before every other parameter.
func TestRenderMetricsScopeInstanceAndBreakdownAnswerRendersLiveRead(t *testing.T) {
	const (
		ws      = "tea-cli"
		missing = "srv-c185th5c2rvvnhbfiltg"
		noPrj   = "prj-c185th5c2rvvnhbfiltg"
		noEnv   = "evm-c185th5c2rvvnhbfiltg"
		past    = "&endTime=2020-01-01T00:00:00Z" // an hour back from now ends before it starts
	)
	webID := ids.New(ids.Service)
	web := conformApp("web", webID)
	web.Spec.Type = appv1alpha1.TypeWebService
	web.Labels[core.LabelTenant] = ws
	prjID, otherPrjID := ids.New(ids.Project), ids.New(ids.Project)
	envID, otherEnvID := ids.New(ids.Environment), ids.New(ids.Environment)
	var groups []string
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(web), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": ws}, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		ProjectsStore: w6351Projects{
			project:  store.Project{ID: prjID, TenantID: ws, Name: "shop"},
			other:    store.Project{ID: otherPrjID, TenantID: ws, Name: "blog"},
			env:      store.Environment{ID: ids.EnvironmentStorageID(envID), ProjectID: prjID, TenantID: ws},
			otherEnv: store.Environment{ID: ids.EnvironmentStorageID(otherEnvID), ProjectID: otherPrjID, TenantID: ws},
			web:      store.ProjectService{ID: webID, Name: "web", Type: appv1alpha1.TypeWebService, EnvironmentID: envID},
		},
		RequestLogMetrics: func(_ context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
			groups = append(groups, req.GroupBy)
			labels := map[string]string{}
			switch req.GroupBy {
			case "host":
				labels["host"] = "web.onbex.co"
			case "status":
				labels["code"] = "200"
			}
			return []metrics.MetricSeries{{Labels: labels, Unit: "seconds", Points: []metrics.MetricPoint{{Timestamp: "2026-12-23T21:30:00Z", Value: 0.04}}}}, nil
		},
		ResourceMetricsRange: func(context.Context, metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": "web-6f7d9c-x2x7k"}, Unit: "cpu", Points: []metrics.MetricPoint{{Timestamp: "2026-12-23T21:30:00Z", Value: 0.2}}}}, nil
		},
	})
	read := func(query string) (int, string, string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+query, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
	}
	expect := func(query string, status int, msg string) {
		t.Helper()
		got, gotMsg, body := read(query)
		if got != status || (msg != "-" && gotMsg != msg) {
			t.Errorf("GET %s = %d %s, want %d %q", query, got, body, status, msg)
		}
	}

	// A project that exists nowhere is `not found: project: <id>` on every
	// read of the pinned document, filters/path included.
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	walked := 0
	for path := range contract.document.Paths.Map() {
		if !strings.HasPrefix(path, "/metrics/") {
			continue
		}
		if _, omitted := renderOperationOmissions[contract.document.Paths.Find(path).Get.OperationID]; omitted {
			continue
		}
		walked++
		expect(strings.TrimPrefix(path, "/metrics/")+"?project="+noPrj, http.StatusNotFound, "not found: project: "+noPrj)
	}
	if walked < 20 {
		t.Fatalf("walked %d /metrics paths, want every one the pinned document lists", walked)
	}
	for query, want := range map[string]string{
		"cpu?environment=" + noEnv:                                      "not found: environment: " + noEnv,
		"disk-usage?environment=" + noEnv:                               "not found: environment: " + noEnv,
		"filters/path?environment=" + noEnv:                             "not found: environment: " + noEnv,
		"cpu?project=" + prjID + "&environment=" + noEnv:                "not found: environment: " + noEnv,
		"cpu?project=" + noPrj + "&environment=" + noEnv:                "not found: project: " + noPrj,
		"cpu?project=" + noPrj + "&resource=" + webID:                   "not found: project: " + noPrj,
		"cpu?project=" + noPrj + "&region=mars":                         "not found: project: " + noPrj,
		"cpu?project=" + noPrj + past:                                   "not found: project: " + noPrj,
		"cpu?project=" + noPrj + "&aggregationMethod=AVG&instance=bogu": "not found: project: " + noPrj,
		"cpu?environment=" + noEnv + "&region=oregon":                   "not found: environment: " + noEnv,
		"http-latency?project=" + noPrj:                                 "not found: project: " + noPrj,
		// An environment of another project reads as one that exists
		// nowhere, as Render's does.
		"cpu?project=" + prjID + "&environment=" + otherEnvID:          "not found: environment: " + otherEnvID,
		"filters/path?project=" + prjID + "&environment=" + otherEnvID: "not found: environment: " + otherEnvID,
		// A value of other characters than an id's is not repeated (ADR006).
		"cpu?project=PRJ-UPPER":         "not found: project",
		"cpu?environment=Sk-Live-Token": "not found: environment",
	} {
		expect(query, http.StatusNotFound, want)
	}
	// A parameter that does not parse answers before the project's 404.
	expect("cpu?project="+noPrj+"&startTime=bogus", http.StatusBadRequest, "-")
	// The project and environment that exist read.
	expect("cpu?project="+prjID+"&environment="+envID, http.StatusOK, "-")

	// `instance` on a read whose series have no instance, a well-formed or an
	// empty one included, is `invalid filter for query name`: after a
	// parameter that does not parse, a region alone or outside Render's and
	// the project's 404, before a read that names nothing, a resource's 404,
	// the window and a missing quantile.
	const notAFilter = "invalid filter for query name"
	for _, path := range []string{"instance-count?", "cpu-target?", "memory-target?", "http-requests?", "http-latency?quantile=0.95&", "http-latency?"} {
		for _, args := range []string{
			"resource=" + webID + "&instance=bogus",
			"resource=" + webID + "&instance=" + webID + "-abcde",
			"resource=" + webID + "&instance=",
			"resource=" + webID + "&instance=a&instance=b",
			"instance=bogus",
			"resource=" + missing + "&instance=bogus",
			"resource=" + webID + "&resource=" + missing + "&instance=bogus",
			"resource=&instance=bogus",
			"project=" + prjID + "&instance=bogus",
			"project=" + prjID + "&region=oregon&instance=bogus",
			"resource=" + webID + "&instance=bogus" + past,
		} {
			expect(path+args, http.StatusBadRequest, notAFilter)
		}
		expect(path+"project="+noPrj+"&instance=bogus", http.StatusNotFound, "not found: project: "+noPrj)
		expect(path+"project="+prjID+"&resource=&instance=bogus", http.StatusNotFound, "not found: ")
		expect(path+"region=oregon&instance=bogus", http.StatusBadRequest, "filtering metrics by region requires a project or environment filter")
		expect(path+"resource="+webID+"&region=oregon&instance=bogus", http.StatusBadRequest, "filtering metrics by region requires a project or environment filter")
		for _, args := range []string{"project=" + prjID + "&region=mars", "resource=" + webID + "&startTime=bogus", "resource=" + webID + "&resolutionSeconds=10"} {
			if status, msg, body := read(path + args + "&instance=bogus"); status != http.StatusBadRequest || msg == notAFilter {
				t.Errorf("GET %s&instance=bogus = %d %s, want its own 400 first", path+args, status, body)
			}
		}
	}
	expect("http-requests?resource="+webID+"&instance=bogus&statusCode=abc", http.StatusBadRequest, "invalid filter parameter: could not parse input abc for field statusCode")
	expect("http-requests?resource="+webID+"&instance=bogus&aggregateBy=bogus", http.StatusBadRequest, "field aggregateBy has invalid value: bogus")
	expect("http-latency?resource="+webID+"&instance=bogus&quantile=abc", http.StatusBadRequest, "invalid filter parameter: could not parse input abc for field quantile")
	// The reads that take instances keep their own answer.
	expect("cpu?resource="+webID+"&instance=bogus", http.StatusBadRequest, "invalid instance id: bogus")
	expect("memory-limit?resource="+webID+"&instance="+webID+"-abcde", http.StatusOK, "-")

	// http-latency breaks down by host or status code, as http-requests does.
	for by, group := range map[string]string{"host": "host", "statusCode": "status"} {
		for _, path := range []string{"http-latency?quantile=0.95&", "http-requests?"} {
			groups = nil
			query := path + "resource=" + webID + "&aggregateBy=" + by
			status, _, body := read(query)
			if status != http.StatusOK || len(groups) != 1 || groups[0] != group || !strings.Contains(body, `"field":"`+by+`"`) {
				t.Errorf("GET %s = %d %s, read %v; want 200 with a series per %s", query, status, body, groups, by)
			}
		}
	}
	expect("http-latency?resource="+webID+"&aggregateBy=host", http.StatusBadRequest, "required parameter [quantile] not present")
	for _, path := range []string{"http-latency?quantile=0.95&", "http-requests?"} {
		for value, want := range map[string]string{
			"bogus": "field aggregateBy has invalid value: bogus",
			"":      "field aggregateBy has invalid value: ",
			// A value of other characters than an id's is not repeated (ADR006).
			"HOST": "field aggregateBy has invalid value",
		} {
			expect(path+"resource="+webID+"&aggregateBy="+value, http.StatusBadRequest, want)
			expect(path+"resource="+missing+"&aggregateBy="+value, http.StatusBadRequest, want)
		}
	}

	// A statusCode that does not parse answers before every other parameter,
	// one the document does not declare included.
	const badCode = "invalid filter parameter: could not parse input abc for field statusCode"
	for _, path := range []string{"http-latency?", "http-requests?"} {
		for _, args := range []string{
			"aggregateBy=bogus", "resolutionSeconds=10", "resolutionSeconds=abc", "quantile=abc",
			"foo=1", "startTime=bogus", "endTime=bogus", "percentage=true", "region=oregon", "instance=bogus",
		} {
			expect(path+"resource="+webID+"&statusCode=abc&"+args, http.StatusBadRequest, badCode)
		}
		expect(path+"resource="+webID+"&statusCode=1&statusCode=2&aggregateBy=bogus&foo=1", http.StatusBadRequest, "field statusCode only accepts one value")
	}
}

// w6/355: Render's `/logs/values` lists values for the seven labels it takes
// beyond its document's six, as its log store labels its lines (read live
// 2026-12-23 on the reference account's web services, a cron job, a static
// site and a suspended service): resource lists the resources with a line in
// the read, build the builds of its build lines (none for type=app or
// type=request), and path, text, task, taskRun and sandbox list nothing, on a
// web service with request lines too. GraphQL's read of one resource answers
// the same, and an unknown label in REST's sentence. MCP list_log_label_values
// answers the same too, and an unknown label in the sentence Render's handler
// relays from REST (w6/368).
func TestRenderLogValuesListTheSevenLabels(t *testing.T) {
	at := currentHour()
	const ws, web, quiet, dep, failed = "tea-a", "srv-1", "srv-2", "dep-built000000000000000", "dep-failed00000000000000"
	// Each deploy's build is a bld- id of its own (w6/m1167).
	const bld, bldFailed = "bld-built000000000000000", "bld-failed00000000000000"
	webApp := eventsApp()
	quietApp := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "quiet", Namespace: "default",
			Labels: map[string]string{store.LabelAppID: quiet, core.LabelTenant: ws}},
		Spec: appv1alpha1.AppSpec{Image: "quiet:v1"},
	}
	// dep's build pod wrote a line; failed's build failed before its pod
	// wrote one, so only its platform lines carry it.
	built, finished := at.Add(-6*time.Minute), at.Add(-5*time.Minute)
	retried, failedAt := at.Add(-3*time.Minute), at.Add(-2*time.Minute)
	deploys := &builtConformDeployStore{
		conformDeployStore: conformDeployStore{byApp: map[string][]store.Deploy{web: {{
			ID: failed, AppID: web, Generation: 2, Status: store.DeployBuildFailed, Commit: "2222222bbbb",
			FailureReason: "build timed out", CreatedAt: retried.Add(-5 * time.Second), StartedAt: &retried, FinishedAt: &failedAt,
		}, {
			ID: dep, AppID: web, Generation: 1, Status: store.DeployLive, Commit: "1111111aaaa",
			CreatedAt: built.Add(-5 * time.Second), StartedAt: &built, FinishedAt: &finished,
		}}}},
		built: map[string]bool{dep: true, failed: true},
	}
	buildJob := appv1alpha1.BuildJobName(webApp.Name, appv1alpha1.BuildRevision(1))
	buildPod := buildJob + "-x7k2p"
	var asked []string // the labels the store was asked for
	var mu sync.Mutex
	stream := func(typ, pod, container, msg string) string {
		return fmt.Sprintf(`{"stream":{"type":%q,"pod":%q,"app":"web","container":%q},"values":[[%q,%q]]}`,
			typ, pod, container, fmt.Sprint(built.Add(20*time.Second).UnixNano()), msg)
	}
	loki := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		query := r.URL.Query().Get("query")
		isWeb, isBuild := strings.Contains(query, `app="web"`), strings.Contains(query, `type="build"`)
		if label, ok := strings.CutPrefix(r.URL.Path, "/loki/api/v1/label/"); ok {
			label = strings.TrimSuffix(label, "/values")
			mu.Lock()
			asked = append(asked, label)
			mu.Unlock()
			values := "[]"
			switch {
			case !isWeb:
			case label == "pod" && isBuild:
				// A build filter selects its builds' Job pods, or no pod for
				// a build it does not know (includeJobsMatcher).
				if !strings.Contains(query, "pod=") || strings.Contains(query, buildJob) {
					values = fmt.Sprintf("[%q]", buildPod)
				}
			case label == "pod":
				values = `["web-6d4f9-abcde"]`
			case label == "type":
				values = `["app"]`
			}
			_, _ = fmt.Fprintf(w, `{"status":"success","data":%s}`, values)
			return
		}
		var streams []string
		switch {
		case !isWeb || strings.Contains(query, `type="request"`):
		case isBuild:
			streams = append(streams, stream("build", buildPod, "build", "building web"))
		default:
			streams = append(streams, stream("app", "web-6d4f9-abcde", "app", "listening on 8080"))
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"streams","result":[%s]}}`, strings.Join(streams, ","))
	}))
	t.Cleanup(loki.Close)
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(webApp, quietApp), Namespace: "default", Authz: &fakeChecker{allow: true},
	}, Deps{
		DeployStore:    deploys,
		LogHistory:     logs.NewLokiSource(loki.URL, loki.Client()),
		LogLabelValues: logs.NewLokiLabelValuesSource(loki.URL, loki.Client()),
	})
	window := url.Values{"startTime": {at.Add(-10 * time.Minute).Format(time.RFC3339)}, "endTime": {at.Format(time.RFC3339)}}
	cs := mcpSessionAs(t, srv, "alice")
	// tools/list advertises Render's six, and listing them first leaves
	// the calls below free to name any label.
	listed, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(listed.Tools, func(tool *mcp.Tool) bool { return tool.Name == "list_log_label_values" })
	if i < 0 {
		t.Fatal("tools/list has no list_log_label_values")
	}
	raw, _ := json.Marshal(listed.Tools[i].InputSchema)
	if want := `"enum":["host","instance","level","method","statusCode","type"]`; !strings.Contains(string(raw), want) {
		t.Errorf("tools/list list_log_label_values schema = %s, want label %s", raw, want)
	}
	labelValues := func(args map[string]any) *mcp.CallToolResult {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_log_label_values", Arguments: args})
		if err != nil {
			t.Fatalf("MCP list_log_label_values %v: %v", args, err)
		}
		return res
	}

	for _, tc := range []struct {
		label, filters string
		resources      []string
		want           []string
	}{
		{"resource", "", []string{web}, []string{web}},
		{"resource", "", []string{quiet}, []string{}},
		{"resource", "", []string{quiet, web}, []string{web}},
		{"resource", "type=request", []string{web}, []string{}},
		{"resource", "type=build", []string{web}, []string{web}},
		{"build", "", []string{web}, []string{bld, bldFailed}},
		{"build", "type=build&build=" + bld, []string{web}, []string{bld}},
		{"build", "build=" + bldFailed, []string{web}, []string{bldFailed}},
		// A deploy's own id names no build, as on Render.
		{"build", "build=" + dep, []string{web}, []string{}},
		// A level filter keeps a build's own lines and drops the platform's.
		{"build", "level=info", []string{web}, []string{bld}},
		{"build", "type=app", []string{web}, []string{}},
		{"build", "type=request", []string{web}, []string{}},
		{"build", "", []string{quiet, web}, []string{bld, bldFailed}},
		{"path", "", []string{web}, []string{}},
		{"text", "", []string{web}, []string{}},
		{"task", "", []string{web}, []string{}},
		{"taskRun", "", []string{web}, []string{}},
		{"sandbox", "", []string{web}, []string{}},
	} {
		q, _ := url.ParseQuery(tc.filters)
		for k, v := range window {
			q[k] = v
		}
		q.Set("ownerId", ws)
		q.Set("label", tc.label)
		q["resource"] = tc.resources
		rec := do(t, h, http.MethodGet, "/v1/logs/values?"+q.Encode(), testToken, "")
		var got []string
		if err := json.Unmarshal(rec.Body.Bytes(), &got); rec.Code != http.StatusOK || err != nil || got == nil || !slices.Equal(got, tc.want) {
			t.Errorf("REST label=%s %s %v = %d %s, want %q", tc.label, tc.filters, tc.resources, rec.Code, rec.Body, tc.want)
		}
		// Render's tool advertises six labels and forwards any other to this
		// read, so it answers the same values.
		mcpArgs := map[string]any{"label": tc.label, "resource": tc.resources, "startTime": window.Get("startTime"), "endTime": window.Get("endTime")}
		for _, filter := range []string{"type", "build", "level"} {
			if v := q.Get(filter); v != "" {
				mcpArgs[filter] = []string{v}
			}
		}
		res := labelValues(mcpArgs)
		var mcpGot []string
		if text := rendertest.MCPText(t, res); res.IsError || json.Unmarshal([]byte(text), &mcpGot) != nil || mcpGot == nil || !slices.Equal(mcpGot, tc.want) {
			t.Errorf("MCP label=%s %s %v = %s, want %q", tc.label, tc.filters, tc.resources, text, tc.want)
		}
		if len(tc.resources) > 1 {
			continue // GraphQL logLabelValues names one resource.
		}
		args := fmt.Sprintf(`resource: %q, label: %q, startTime: %q, endTime: %q`, tc.resources[0], tc.label, window.Get("startTime"), window.Get("endTime"))
		if typ := q.Get("type"); typ != "" {
			args += fmt.Sprintf(`, type: %q`, typ)
		}
		for _, filter := range []string{"build", "level"} {
			if v := q.Get(filter); v != "" {
				args += fmt.Sprintf(`, %s: [%q]`, filter, v)
			}
		}
		body, _ := json.Marshal(map[string]string{"query": "{ logLabelValues(" + args + ") }"})
		var gql struct {
			Data   struct{ LogLabelValues []string }
			Errors []struct{ Message string }
		}
		gqlRec := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
		if err := json.Unmarshal(gqlRec.Body.Bytes(), &gql); err != nil || len(gql.Errors) > 0 || gql.Data.LogLabelValues == nil || !slices.Equal(gql.Data.LogLabelValues, tc.want) {
			t.Errorf("GraphQL label=%s %s %v = %s, want %q", tc.label, tc.filters, tc.resources, gqlRec.Body, tc.want)
		}
	}
	for _, label := range []string{"path", "text", "task", "taskRun", "sandbox"} {
		if slices.Contains(asked, label) {
			t.Errorf("the store was asked for %s's values (%v): no line carries one", label, asked)
		}
	}

	body, _ := json.Marshal(map[string]string{"query": fmt.Sprintf(`{ logLabelValues(resource: %q, label: "bogus") }`, web)})
	rec := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
	if !strings.Contains(rec.Body.String(), `"message":"invalid label: bogus"`) {
		t.Errorf("GraphQL label=bogus = %s, want REST's invalid label: bogus", rec.Body)
	}

	// Render's MCP handler relays REST's refusal of a label it does not
	// take, after its own time parsing and direction check and before the
	// scope and the window (read live 2026-12-24 on the reference account's
	// web service, w6/368). A label of other characters than an id's is not
	// repeated, as on REST (ADR006).
	const relayed = "received response code 400: "
	parseRefusal := `parsing time "yesterday" as "2006-01-02T15:04:05Z07:00": cannot parse "yesterday" as "2006"`
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"label": "bogus"}, relayed + "invalid label: bogus"},
		{map[string]any{"label": "region"}, relayed + "invalid label: region"},
		{map[string]any{"label": ""}, relayed + "label is required"},
		{map[string]any{"label": "Level"}, relayed + "invalid label"},
		{map[string]any{"label": "bogus", "resource": []string{"srv-missing"}}, relayed + "invalid label: bogus"},
		{map[string]any{"label": "bogus", "startTime": at.AddDate(0, 0, -40).Format(time.RFC3339)}, relayed + "invalid label: bogus"},
		{map[string]any{"label": "bogus", "startTime": "yesterday"}, parseRefusal},
		{map[string]any{"label": "bogus", "resource": []string{"srv-missing"}, "startTime": "yesterday"}, parseRefusal},
		{map[string]any{"label": "bogus", "direction": "sideways"}, `invalid direction "sideways": must be one of: backward, forward`},
	} {
		if _, named := tc.args["resource"]; !named {
			tc.args["resource"] = []string{web}
		}
		if res := labelValues(tc.args); !res.IsError || rendertest.MCPText(t, res) != tc.want {
			t.Errorf("MCP %v = isError %v %q, want %q", tc.args, res.IsError, rendertest.MCPText(t, res), tc.want)
		}
	}
}
