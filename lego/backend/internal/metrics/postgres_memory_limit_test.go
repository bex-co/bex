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
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	k8sresource "k8s.io/apimachinery/pkg/api/resource"

	"github.com/bex-co/bex/lego/types/tiers"
)

// w6/m1156 t003: a 256 MB Postgres's container runs 512Mi, so it holds the
// plan's 100 connections beside bex's own overhead, yet its memory_limit reads
// the plan's 256 MiB on REST, GraphQL and MCP, as Render's API reads
// 268,435,460 bytes for its basic_256mb, and the memory percentage divides by
// that. Usage stays the container's own reading, so a database holding many
// sessions can read above 100 %. A plan whose container is its RAM reads the
// container's limit unchanged.
func TestPostgresMemoryLimitReadsThePlansRAM(t *testing.T) {
	const (
		smallID   = "dpg-small000000000000001"
		largeID   = "dpg-large000000000000002"
		ts1       = "2026-12-21T00:00:00Z"
		ts2       = "2026-12-21T00:01:00Z"
		val256MiB = float64(256 << 20)
		val512MiB = float64(512 << 20)
		val1GiB   = float64(1 << 30)
	)
	small := sampleDatabase(smallID, false)
	small.Spec.Plan = "basic-256mb"
	large := sampleDatabase(largeID, false)
	large.Spec.Plan = "basic-1gb"
	svc := newService(nil, nil, small, large)
	svc.DatastoreResource = func(_ context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
		limit := val512MiB
		if req.Resource == largeID {
			limit = val1GiB
		}
		var values []float64
		switch req.Metric {
		case MetricMemoryLimit:
			values = []float64{limit, limit}
		case MetricMemory, MetricMemoryRSS:
			// 128 MiB, then the container's whole 512 MiB in use.
			values = []float64{128 << 20, val512MiB}
		default:
			return nil, nil
		}
		return []MetricSeries{{
			Labels: map[string]string{"instance": req.Resource + "-1"},
			Unit:   unitBytes,
			Points: []MetricPoint{{Timestamp: ts1, Value: values[0]}, {Timestamp: ts2, Value: values[1]}},
		}}, nil
	}
	ctx := context.Background()

	// The service verb every surface reads.
	for _, tc := range []struct {
		id   string
		want float64
	}{{smallID, val256MiB}, {largeID, val1GiB}} {
		got, err := svc.DatastoreMetrics(ctx, DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: tc.id, Metric: MetricMemoryLimit})
		if err != nil || len(got) != 1 || len(got[0].Points) != 2 || got[0].Points[0].Value != tc.want || got[0].Points[1].Value != tc.want {
			t.Fatalf("%s memory_limit = %+v, %v, want %v bytes", tc.id, got, err, tc.want)
		}
	}
	// Usage is the container's own, never rewritten, though it equals the
	// container's limit.
	for _, metric := range []string{MetricMemory, MetricMemoryRSS} {
		got, err := svc.DatastoreMetrics(ctx, DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: smallID, Metric: metric})
		if err != nil || len(got) != 1 || got[0].Points[1].Value != val512MiB {
			t.Fatalf("%s = %+v, %v, want the container's 512 MiB reading", metric, got, err)
		}
	}
	// The percentage divides by the plan's RAM: 50 %, then 200 %.
	pct, err := svc.DatastoreMetrics(ctx, DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: smallID, Metric: MetricMemory, Percentage: true})
	if err != nil || len(pct) != 1 || !closeTo(pct[0].Points[0].Value, 50) || !closeTo(pct[0].Points[1].Value, 200) {
		t.Fatalf("memory percentage = %+v, %v, want [50, 200] of the plan's 256 MiB", pct, err)
	}
	largePct, err := svc.DatastoreMetrics(ctx, DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: largeID, Metric: MetricMemory, Percentage: true})
	if err != nil || len(largePct) != 1 || !closeTo(largePct[0].Points[0].Value, 12.5) || !closeTo(largePct[0].Points[1].Value, 50) {
		t.Fatalf("basic-1gb memory percentage = %+v, %v, want [12.5, 50] of its 1 GiB", largePct, err)
	}

	// REST /v1/metrics/memory-limit.
	rec := serveREST(svc, "/v1/metrics/memory-limit?resource="+smallID)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST memory-limit = %d %s", rec.Code, rec.Body)
	}
	if rest := seriesFrom(t, rec.Body.Bytes()); len(rest) != 1 || rest[0].Unit != unitBytes || len(rest[0].Values) != 2 || rest[0].Values[1].Value != val256MiB {
		t.Fatalf("REST memory-limit = %+v, want 268435456 bytes", rest)
	}

	// GraphQL: datastoreMetrics and Render's metrics query.
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{
		ds: datastoreMetrics(query: {kind: "database", resource: "` + smallID + `", name: "MEMORY_LIMIT"}) { values { value } }
		app: metrics(query: {name: "MEMORY_LIMIT", filters: [{field: "RESOURCE", values: ["` + smallID + `"]}]}) { series { values { value } } }
	}`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL errors: %v", res.Errors)
	}
	data := res.Data.(map[string]any)
	for field, list := range map[string][]any{
		"datastoreMetrics": data["ds"].([]any),
		"metrics":          data["app"].(map[string]any)["series"].([]any),
	} {
		if len(list) != 1 {
			t.Fatalf("GraphQL %s = %+v, want one series", field, list)
		}
		for _, v := range list[0].(map[string]any)["values"].([]any) {
			if got := v.(map[string]any)["value"].(float64); got != val256MiB {
				t.Errorf("GraphQL %s MEMORY_LIMIT = %v, want 268435456", field, got)
			}
		}
	}

	// MCP get_metrics memory_limit.
	out, err := mcpSession(t, svc).CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_metrics",
		Arguments: map[string]any{"resourceId": smallID, "metricTypes": []string{"memory_limit"}},
	})
	if err != nil || out.IsError {
		t.Fatalf("MCP get_metrics memory_limit: err=%v isError=%v", err, out != nil && out.IsError)
	}
	if series := decodeGetMetrics(t, out).series(); len(series) != 1 || len(series[0].Values) != 2 || series[0].Values[1].Value != val256MiB {
		t.Fatalf("MCP get_metrics memory_limit = %+v, want 268435456", series)
	}
}

// Guard test: normalizeMemoryLimits rewrites a Postgres limit by its value,
// so no plan's container memory may equal another plan's RAM, or that plan's
// real limit would read as the smaller plan's.
func TestPostgresContainerMemoryDoesNotCollideWithPlanMemory(t *testing.T) {
	planMemory := make(map[int64]string)
	for _, id := range tiers.Postgres.IDs() {
		q := k8sresource.MustParse(tiers.Postgres.Resolve(id).Memory)
		planMemory[q.Value()] = id
	}
	mapped := 0
	for _, id := range tiers.Postgres.IDs() {
		tier := tiers.Postgres.Resolve(id)
		if tier.ServerMemory() == tier.Memory {
			continue
		}
		mapped++
		q := k8sresource.MustParse(tier.ServerMemory())
		if clash, ok := planMemory[q.Value()]; ok {
			t.Errorf("Postgres tier %q container %s is plan %q's RAM", id, tier.ServerMemory(), clash)
		}
	}
	if mapped == 0 || len(postgresContainerToPlanMemory) == 0 {
		t.Error("no Postgres plan runs a container above its RAM, so this guard checks nothing")
	}
}
