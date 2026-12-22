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
	"net/url"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m869: every metric the plan retains can be read back. A window longer
// than BEX_MAX_QUERY_HOURS is clamped to the cap, never refused (t002), and a
// bandwidth read that names no step picks one that fits its window (t001).

const longPG = "dpg-d0000000000000000869"

// longWindowService is retentionService's service on plan with the default
// 720-hour cap, a Postgres in its workspace and a project holding the
// service. starts records where every store read began.
func longWindowService(t *testing.T, plan string) (*Service, *[]ResourceMetricsRangeRequest, *[]time.Time) {
	t.Helper()
	db := sampleDatabase(longPG, false)
	db.Labels = map[string]string{core.LabelTenant: retentionTea}
	svc, _, cpu := retentionService(plan, db)
	svc.MaxQueryHours = 720
	starts := &[]time.Time{}
	svc.DBConnections = func(_ context.Context, req DBConnectionsRequest) ([]MetricSeries, error) {
		*starts = append(*starts, req.Start)
		return []MetricSeries{{Labels: map[string]string{"instance": longPG + "-1"}, Points: []MetricPoint{{Timestamp: rfc(retentionNow), Value: 1}}}}, nil
	}
	svc.Projects = fakeProjects{workspace: retentionTea, resources: []savedsearch.Resource{
		{ID: "web", Name: "web", Type: appv1alpha1.TypeWebService},
	}}
	return svc, cpu, starts
}

func gqlOK(t *testing.T, svc *Service, query string) {
	t.Helper()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	if res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: query}); len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
}

func mcpOK(t *testing.T, svc *Service, tool string, args map[string]any) {
	t.Helper()
	res, err := mcpSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("%s: err %v, result %+v", tool, err, res)
	}
}

func restOK(t *testing.T, svc *Service, path string) {
	t.Helper()
	if rec := serveREST(svc, path); rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", path, rec.Code, rec.Body.String())
	}
}

// A start further back than the cap, with no end, answers what the plan
// keeps on every surface, for a service, a Postgres and a project: Scale's
// `now - 30 days`, which reaches a moment past 720 hours by the time the
// server reads its clock, reads 30 days, and Hobby's `now - 60 days` reads
// the last 7. Both used to be "query range exceeds 720 hours".
func TestWindowPastTheCapReadsThePlanWindow(t *testing.T) {
	for _, tc := range []struct {
		plan       string
		start      time.Time
		wantFirst  time.Time
		wantWindow string
	}{
		{"scale", retentionNow.Add(-30*retentionDay - 2*time.Second), retentionNow.Add(-720 * time.Hour), "30 days"},
		{"hobby", retentionNow.Add(-60 * retentionDay), retentionNow.Add(-7 * retentionDay), "7 days"},
	} {
		start := rfc(tc.start)
		rest := url.Values{"startTime": {start}, "resolutionSeconds": {"3600"}}.Encode()
		gqlWindow := `start: "` + start + `", resolution: 3600`
		mcpWindow := func(args map[string]any) map[string]any {
			args["startTime"], args["resolution"] = start, 3600
			return args
		}
		cpu := map[string]func(*testing.T, *Service){
			"REST service": func(t *testing.T, svc *Service) {
				restOK(t, svc, "/v1/metrics/cpu?resource=web&"+rest)
			},
			"GraphQL service": func(t *testing.T, svc *Service) {
				gqlOK(t, svc, `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "CPU", `+gqlWindow+`}) { series { unit } } }`)
			},
			"MCP service": func(t *testing.T, svc *Service) {
				mcpOK(t, svc, "get_metrics", mcpWindow(map[string]any{"resourceId": "web", "metricTypes": []string{"cpu"}}))
			},
			"REST project": func(t *testing.T, svc *Service) {
				restOK(t, svc, "/v1/metrics/cpu?project=prj-x&"+rest)
			},
			"GraphQL project": func(t *testing.T, svc *Service) {
				gqlOK(t, svc, `{ projectMetrics(query: {project: "prj-x", name: "CPU", `+gqlWindow+`}) { series { unit } } }`)
			},
			"MCP project": func(t *testing.T, svc *Service) {
				mcpOK(t, svc, "get_metrics", mcpWindow(map[string]any{"project": "prj-x", "metricTypes": []string{"cpu"}}))
			},
		}
		for name, read := range cpu {
			t.Run(tc.plan+"/"+name, func(t *testing.T) {
				svc, got, _ := longWindowService(t, tc.plan)
				read(t, svc)
				if len(*got) != 1 || !(*got)[0].Start.Equal(tc.wantFirst) || !(*got)[0].End.Equal(retentionNow) {
					t.Fatalf("store read %+v, want the last %s: one read of [%s, %s]", *got, tc.wantWindow, rfc(tc.wantFirst), rfc(retentionNow))
				}
			})
		}
		datastore := map[string]func(*testing.T, *Service){
			"REST Postgres": func(t *testing.T, svc *Service) {
				restOK(t, svc, "/v1/metrics/active-connections?resource="+longPG+"&"+rest)
			},
			"GraphQL Postgres": func(t *testing.T, svc *Service) {
				gqlOK(t, svc, `{ datastoreMetrics(query: {kind: "DATABASE", resource: "`+longPG+`", name: "DB_CONNECTIONS", `+gqlWindow+`}) { unit } }`)
			},
			"MCP Postgres": func(t *testing.T, svc *Service) {
				mcpOK(t, svc, "get_datastore_metrics", mcpWindow(map[string]any{"resource": longPG, "kind": DatastoreDatabase, "metricTypes": []string{MetricDBConnections}}))
			},
		}
		for name, read := range datastore {
			t.Run(tc.plan+"/"+name, func(t *testing.T) {
				svc, _, starts := longWindowService(t, tc.plan)
				read(t, svc)
				if len(*starts) != 1 || !(*starts)[0].Equal(tc.wantFirst) {
					t.Fatalf("store read from %v, want the last %s: one read from %s", *starts, tc.wantWindow, rfc(tc.wantFirst))
				}
			})
		}
	}
}

// The cap is the same on every plan: it is applied to the window as
// requested, before the plan floor, so a step that puts too many points in
// the capped window is refused on Hobby as on Scale, and a Hobby read is a
// Scale read with the older points left out.
func TestCapDoesNotDependOnThePlan(t *testing.T) {
	q := MetricQuery{App: "web", Metric: MetricCPU, Start: retentionNow.Add(-60 * retentionDay), Resolution: time.Minute}
	for _, plan := range []string{"hobby", "scale"} {
		svc, _, got := longWindowService(t, plan)
		if _, err := svc.Metrics(context.Background(), q); err == nil || len(*got) != 0 {
			t.Fatalf("%s: 720 hours at one minute = %v with %d store reads, want the point budget's 400 and none", plan, err, len(*got))
		}
	}
	q.Resolution = 10 * time.Minute
	firsts := map[string]time.Time{}
	for _, plan := range []string{"hobby", "scale"} {
		svc, got, _ := longWindowService(t, plan)
		if _, err := svc.Metrics(context.Background(), q); err != nil || len(*got) != 1 {
			t.Fatalf("%s: err %v, store reads %+v", plan, err, *got)
		}
		firsts[plan] = (*got)[0].Start
	}
	if capped := retentionNow.Add(-720 * time.Hour); !firsts["scale"].Equal(capped) || firsts["hobby"].Sub(capped)%q.Resolution != 0 {
		t.Fatalf("scale from %s, hobby from %s: want scale at the cap %s and hobby on its grid", rfc(firsts["scale"]), rfc(firsts["hobby"]), rfc(capped))
	}
}

// bandwidthReads is a service whose request source records each bandwidth
// read, in a workspace on plan.
func bandwidthReads(t *testing.T, plan string) (*Service, *[]RequestMetricsRequest) {
	t.Helper()
	svc, _, _ := longWindowService(t, plan)
	got := &[]RequestMetricsRequest{}
	svc.RequestMetrics = func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		*got = append(*got, req)
		return []MetricSeries{{Unit: unitBytes, Points: []MetricPoint{{Timestamp: rfc(req.End), Value: 1}}}}, nil
	}
	return svc, got
}

// REST's get-bandwidth takes no step, as Render's pinned spec declares none,
// so the one-minute default made every window past about seven and a half
// days a 400 that told the caller to raise a parameter it cannot send. A
// bandwidth read that names no step now reads at the finest step dividing an
// hour that fits the point budget, on every surface, for a service and, on
// GraphQL, a Postgres alike; a step the caller names is read as named.
func TestBandwidthPicksItsStepServerSide(t *testing.T) {
	window := func(span time.Duration) string {
		return url.Values{"startTime": {rfc(retentionNow.Add(-span))}, "endTime": {rfc(retentionNow)}}.Encode()
	}
	gqlWindow := func(resource string, span time.Duration, extra string) string {
		return `{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + resource + `"]}], name: "BANDWIDTH", start: "` + rfc(retentionNow.Add(-span)) + `", end: "` + rfc(retentionNow) + `"` + extra + `}) { series { unit } } }`
	}
	mcpWindow := func(span time.Duration, step int) map[string]any {
		args := map[string]any{"resourceId": "web", "metricTypes": []string{"bandwidth_usage"}, "startTime": rfc(retentionNow.Add(-span)), "endTime": rfc(retentionNow)}
		if step > 0 {
			args["resolution"] = step
		}
		return args
	}
	for _, tc := range []struct {
		name  string
		plan  string
		read  func(*testing.T, *Service)
		first time.Time
		step  time.Duration
	}{
		{"REST default hour", "hobby", func(t *testing.T, svc *Service) {
			restOK(t, svc, "/v1/metrics/bandwidth?resource=web")
		}, retentionNow.Add(-time.Hour), time.Minute},
		{"REST 7 days", "hobby", func(t *testing.T, svc *Service) {
			restOK(t, svc, "/v1/metrics/bandwidth?resource=web&"+window(7*retentionDay))
		}, retentionNow.Add(-7 * retentionDay), time.Minute},
		{"REST 14 days on Pro", "pro", func(t *testing.T, svc *Service) {
			restOK(t, svc, "/v1/metrics/bandwidth?resource=web&"+window(14*retentionDay))
		}, retentionNow.Add(-14 * retentionDay), 2 * time.Minute},
		{"REST 30 days on Scale", "scale", func(t *testing.T, svc *Service) {
			restOK(t, svc, "/v1/metrics/bandwidth?resource=web&"+window(30*retentionDay))
		}, retentionNow.Add(-30 * retentionDay), 4 * time.Minute},
		{"GraphQL Postgres 30 days on Scale", "scale", func(t *testing.T, svc *Service) {
			gqlOK(t, svc, gqlWindow(longPG, 30*retentionDay, ""))
		}, retentionNow.Add(-30 * retentionDay), 4 * time.Minute},
		// The step comes from the capped window, not the plan's, so Hobby's
		// 7 days sit on Scale's grid.
		{"REST 60 days on Hobby", "hobby", func(t *testing.T, svc *Service) {
			restOK(t, svc, "/v1/metrics/bandwidth?resource=web&"+window(60*retentionDay))
		}, retentionNow.Add(-7 * retentionDay), 4 * time.Minute},
		{"GraphQL 30 days on Scale", "scale", func(t *testing.T, svc *Service) {
			gqlOK(t, svc, gqlWindow("web", 30*retentionDay, ""))
		}, retentionNow.Add(-30 * retentionDay), 4 * time.Minute},
		{"GraphQL named step", "pro", func(t *testing.T, svc *Service) {
			gqlOK(t, svc, gqlWindow("web", 14*retentionDay, ", resolution: 600"))
		}, retentionNow.Add(-14 * retentionDay), 10 * time.Minute},
		{"MCP 14 days on Pro", "pro", func(t *testing.T, svc *Service) {
			mcpOK(t, svc, "get_metrics", mcpWindow(14*retentionDay, 0))
		}, retentionNow.Add(-14 * retentionDay), 2 * time.Minute},
		{"MCP delegates named step", "pro", func(t *testing.T, svc *Service) {
			mcpOK(t, svc, "get_metrics", mcpWindow(14*retentionDay, 300))
		}, retentionNow.Add(-14 * retentionDay), 2 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, got := bandwidthReads(t, tc.plan)
			tc.read(t, svc)
			if len(*got) != 1 {
				t.Fatalf("bandwidth reads %+v, want one", *got)
			}
			if req := (*got)[0]; !req.Start.Equal(tc.first) || !req.End.Equal(retentionNow) || req.Resolution != tc.step {
				t.Fatalf("read %s–%s every %s, want %s–%s every %s", rfc(req.Start), rfc(req.End), req.Resolution, rfc(tc.first), rfc(retentionNow), tc.step)
			}
		})
	}
}

func TestBandwidthStepIsTheFinestWithinTheBudget(t *testing.T) {
	for _, tc := range []struct {
		span time.Duration
		want time.Duration
	}{
		{time.Minute, time.Minute},
		{time.Duration(maxPointsPerSeries) * time.Minute, time.Minute},
		{time.Duration(maxPointsPerSeries)*time.Minute + time.Minute, 2 * time.Minute},
		{14 * retentionDay, 2 * time.Minute},
		{720 * time.Hour, 4 * time.Minute},
		{721 * time.Hour, 4 * time.Minute},
		{10 * 365 * retentionDay, time.Hour},
	} {
		if got := bandwidthStep(retentionNow.Add(-tc.span), retentionNow); got != tc.want {
			t.Errorf("bandwidthStep(%s) = %s, want %s", tc.span, got, tc.want)
		}
	}
}
