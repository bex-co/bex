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
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	k8sresource "k8s.io/apimachinery/pkg/api/resource"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/types/tiers"
)

// w5/m855 t001: an in-memory Free Key Value reports its 25 MiB (26214400 bytes)
// plan RAM as memory_limit and uses it as the memory percentage denominator on
// REST, GraphQL and MCP — not the 64 MiB container limit kube-state-metrics
// reports. Paid and legacy pre-w4/m726 disk-backed Free stores keep reading
// their container limit, with any historical 64 MiB sample from a mid-window
// free -> starter upgrade translated to 25 MiB.
func TestInMemoryKeyValueMemoryLimitAndPercentageAcrossSurfaces(t *testing.T) {
	const (
		freeID       = "red-free0000000000000001"
		legacyFreeID = "red-legc0000000000000002"
		starterID    = "red-strt0000000000000003"
		ts1          = "2026-12-08T00:00:00Z"
		ts2          = "2026-12-08T00:01:00Z"
		want25MiB    = float64(25 << 20)  // 26214400
		val64MiB     = float64(64 << 20)  // 67108864
		val128MiB    = float64(128 << 20) // 134217728
		val256MiB    = float64(256 << 20) // 268435456
	)

	freeKV := sampleKeyValue(freeID)
	freeKV.Spec.Plan = "free"

	legacyFreeKV := sampleKeyValue(legacyFreeID)
	legacyFreeKV.Spec.Plan = "free"
	legacyFreeKV.Status.AllocatedStorageGB = 1

	starterKV := samplePaidKeyValue(starterID)

	svc := newService(nil, nil, freeKV, legacyFreeKV, starterKV)
	var resourceCalls []DatastoreResourceRequest
	svc.DatastoreResource = func(_ context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
		resourceCalls = append(resourceCalls, req)
		switch req.Resource {
		case freeID:
			return []MetricSeries{{
				Labels: map[string]string{"instance": req.Resource + "-0"},
				Unit:   unitBytes,
				Points: []MetricPoint{{Timestamp: ts1, Value: val64MiB}},
			}}, nil
		case legacyFreeID:
			return []MetricSeries{{
				Labels: map[string]string{"instance": req.Resource + "-0"},
				Unit:   unitBytes,
				Points: []MetricPoint{{Timestamp: ts1, Value: val128MiB}},
			}}, nil
		case starterID:
			// Mixed-timeline upgrade: 64 MiB container while Free at ts1, then 256 MiB Starter at ts2.
			return []MetricSeries{{
				Labels: map[string]string{"instance": req.Resource + "-0"},
				Unit:   unitBytes,
				Points: []MetricPoint{
					{Timestamp: ts1, Value: val64MiB},
					{Timestamp: ts2, Value: val256MiB},
				},
			}}, nil
		default:
			return nil, nil
		}
	}
	svc.KeyValueStats = func(_ context.Context, req KeyValueStatsRequest) ([]MetricSeries, error) {
		switch req.Resource {
		case freeID:
			// Exactly 25 MiB used at ts1 (100%) and 12.5 MiB at ts2 (50%).
			return []MetricSeries{{
				Labels: map[string]string{"instance": req.Resource + "-0"},
				Unit:   unitBytes,
				Points: []MetricPoint{
					{Timestamp: ts1, Value: want25MiB},
					{Timestamp: ts2, Value: want25MiB / 2},
				},
			}}, nil
		case legacyFreeID:
			// 64 MiB used of 128 MiB legacy limit => 50%.
			return []MetricSeries{{
				Labels: map[string]string{"instance": req.Resource + "-0"},
				Unit:   unitBytes,
				Points: []MetricPoint{{Timestamp: ts1, Value: val64MiB}},
			}}, nil
		case starterID:
			// 12.5 MiB at ts1 (50% of 25 MiB Free) and 128 MiB at ts2 (50% of 256 MiB Starter).
			return []MetricSeries{{
				Labels: map[string]string{"instance": req.Resource + "-0"},
				Unit:   unitBytes,
				Points: []MetricPoint{
					{Timestamp: ts1, Value: want25MiB / 2},
					{Timestamp: ts2, Value: val128MiB},
				},
			}}, nil
		default:
			return nil, nil
		}
	}

	// --- In-memory Free: REST, GraphQL and MCP all report 26214400 and 100%/50% without calling DatastoreResource ---
	rec := serveREST(svc, "/v1/metrics/memory-limit?resource="+freeID)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST memory-limit free = %d %s", rec.Code, rec.Body)
	}
	restLimit := seriesFrom(t, rec.Body.Bytes())
	if len(restLimit) != 1 || restLimit[0].Unit != unitBytes || len(restLimit[0].Values) != 1 || restLimit[0].Values[0].Value != want25MiB {
		t.Fatalf("REST memory-limit free = %+v, want 26214400 bytes", restLimit)
	}
	wantInst := ids.ServiceInstanceID(freeID, freeID+"-0")
	if labelValue(restLimit[0].Labels, "instance") != wantInst {
		t.Errorf("REST memory-limit free instance label = %q, want %q", labelValue(restLimit[0].Labels, "instance"), wantInst)
	}
	// Instance selector still matches the config-shaped series.
	if rec := serveREST(svc, "/v1/metrics/memory-limit?resource="+freeID+"&instance="+freeID+"-0"); rec.Code != http.StatusOK || len(seriesFrom(t, rec.Body.Bytes())) != 1 {
		t.Errorf("REST memory-limit free with instance filter = %d %s", rec.Code, rec.Body)
	}

	rec = serveREST(svc, "/v1/metrics/memory?resource="+freeID+"&percentage=true")
	if rec.Code != http.StatusOK {
		t.Fatalf("REST memory pct free = %d %s", rec.Code, rec.Body)
	}
	restPct := seriesFrom(t, rec.Body.Bytes())
	if len(restPct) != 1 || restPct[0].Unit != unitPercentage || len(restPct[0].Values) != 2 ||
		!closeTo(restPct[0].Values[0].Value, 100) || !closeTo(restPct[0].Values[1].Value, 50) {
		t.Fatalf("REST memory pct free = %+v, want [100%%, 50%%]", restPct)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gqlDo := func(q string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: q})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL errors: %v", res.Errors)
		}
		return res.Data.(map[string]any)
	}
	gqlData := gqlDo(`{
		dsLimit: datastoreMetrics(query: {kind: "KEYVALUE", resource: "` + freeID + `", name: "MEMORY_LIMIT"}) { unit values { value } }
		appLimit: metrics(query: {name: "MEMORY_LIMIT", filters: [{field: "RESOURCE", values: ["` + freeID + `"]}]}) { series { unit values { value } } }
		pct: metrics(query: {name: "MEMORY", percentage: true, filters: [{field: "RESOURCE", values: ["` + freeID + `"]}]}) { series { unit values { value } } }
	}`)
	// metrics answers Render's MetricsResult, its series under series (w2/m852).
	series := func(field string) []any {
		if result, ok := gqlData[field].(map[string]any); ok {
			return result["series"].([]any)
		}
		return gqlData[field].([]any)
	}
	for _, field := range []string{"dsLimit", "appLimit"} {
		list := series(field)
		if len(list) != 1 || list[0].(map[string]any)["values"].([]any)[0].(map[string]any)["value"].(float64) != want25MiB {
			t.Fatalf("GraphQL %s free = %+v, want 26214400", field, list)
		}
	}
	gqlPctVals := series("pct")[0].(map[string]any)["values"].([]any)
	if !closeTo(gqlPctVals[0].(map[string]any)["value"].(float64), 100) || !closeTo(gqlPctVals[1].(map[string]any)["value"].(float64), 50) {
		t.Fatalf("GraphQL memory pct free = %+v, want [100, 50]", gqlPctVals)
	}

	cs := mcpSession(t, svc)
	mcpRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_metrics",
		Arguments: map[string]any{
			"resourceId":  freeID,
			"metricTypes": []string{"memory_limit"},
		},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP get_metrics memory_limit free: err=%v isError=%v", err, mcpRes != nil && mcpRes.IsError)
	}
	mcpLimitSeries := decodeGetMetrics(t, mcpRes).series()
	if len(mcpLimitSeries) != 1 || len(mcpLimitSeries[0].Values) != 1 || mcpLimitSeries[0].Values[0].Value != want25MiB {
		t.Fatalf("MCP get_metrics memory_limit free = %+v, want 26214400", mcpLimitSeries)
	}

	mcpPctRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_metrics",
		Arguments: map[string]any{
			"resourceId":  freeID,
			"metricTypes": []string{"memory_usage"},
			"percentage":  true,
		},
	})
	if err != nil || mcpPctRes.IsError {
		t.Fatalf("MCP get_metrics memory_usage pct free: err=%v isError=%v", err, mcpPctRes != nil && mcpPctRes.IsError)
	}
	mcpPctSeries := decodeGetMetrics(t, mcpPctRes).series()
	if len(mcpPctSeries) != 1 || len(mcpPctSeries[0].Values) != 2 || !closeTo(mcpPctSeries[0].Values[0].Value, 100) || !closeTo(mcpPctSeries[0].Values[1].Value, 50) {
		t.Fatalf("MCP get_metrics memory_usage pct free = %+v, want [100%%, 50%%]", mcpPctSeries)
	}

	mcpDSRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_datastore_metrics",
		Arguments: map[string]any{
			"resourceId":  freeID,
			"kind":        DatastoreKeyValue,
			"metricTypes": []string{MetricMemoryLimit},
		},
	})
	if err != nil || mcpDSRes.IsError {
		t.Fatalf("MCP get_datastore_metrics memory_limit free: err=%v isError=%v", err, mcpDSRes != nil && mcpDSRes.IsError)
	}
	var mcpDS datastoreMetricsResult
	rawDS, _ := json.Marshal(mcpDSRes.StructuredContent)
	if err := json.Unmarshal(rawDS, &mcpDS); err != nil {
		t.Fatalf("unmarshal MCP get_datastore_metrics: %v", err)
	}
	if len(mcpDS.Series) != 1 || mcpDS.Series[0].Points[0].Value != want25MiB {
		t.Fatalf("MCP get_datastore_metrics memory_limit free = %+v, want 26214400", mcpDS)
	}

	if len(resourceCalls) != 0 {
		t.Errorf("in-memory Free memory_limit/percentage called DatastoreResource %d times, want 0", len(resourceCalls))
	}

	// Works even when DatastoreResource is nil.
	savedSrc := svc.DatastoreResource
	svc.DatastoreResource = nil
	if got, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: freeID, Metric: MetricMemoryLimit}); err != nil || len(got) != 1 || got[0].Points[0].Value != want25MiB {
		t.Errorf("in-memory Free memory_limit without DatastoreResource = %+v, %v", got, err)
	}
	if got, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: freeID, Metric: MetricMemory, Percentage: true}); err != nil || len(got) != 1 || !closeTo(got[0].Points[0].Value, 100) {
		t.Errorf("in-memory Free memory pct without DatastoreResource = %+v, %v", got, err)
	}
	svc.DatastoreResource = savedSrc

	// --- Legacy disk-backed Free store: container limit (128 MiB) unchanged ---
	legacyLim, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: legacyFreeID, Metric: MetricMemoryLimit})
	if err != nil || len(legacyLim) != 1 || legacyLim[0].Points[0].Value != val128MiB {
		t.Fatalf("legacy disk-backed Free memory_limit = %+v, %v, want 128 MiB", legacyLim, err)
	}
	legacyPct, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: legacyFreeID, Metric: MetricMemory, Percentage: true})
	if err != nil || len(legacyPct) != 1 || !closeTo(legacyPct[0].Points[0].Value, 50) {
		t.Fatalf("legacy disk-backed Free memory pct = %+v, %v, want 50%%", legacyPct, err)
	}

	// --- Paid store upgraded mid-window from Free: 64 MiB -> 25 MiB, 256 MiB untouched ---
	starterLim, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: starterID, Metric: MetricMemoryLimit})
	if err != nil || len(starterLim) != 1 || len(starterLim[0].Points) != 2 ||
		starterLim[0].Points[0].Value != want25MiB || starterLim[0].Points[1].Value != val256MiB {
		t.Fatalf("upgraded starter memory_limit = %+v, %v, want [25 MiB, 256 MiB]", starterLim, err)
	}
	starterPct, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: starterID, Metric: MetricMemory, Percentage: true})
	if err != nil || len(starterPct) != 1 || len(starterPct[0].Points) != 2 ||
		!closeTo(starterPct[0].Points[0].Value, 50) || !closeTo(starterPct[0].Points[1].Value, 50) {
		t.Fatalf("upgraded starter memory pct = %+v, %v, want [50%%, 50%%]", starterPct, err)
	}
}

// w5/m855 t002: an in-memory Free Key Value has no PVC; disk, disk_capacity and
// disk_activity answer empty on REST, GraphQL and MCP without calling
// DiskUsage or DatastoreActivity (even when those sources are nil). Paid and
// legacy disk-backed Free stores keep querying Prometheus.
func TestInMemoryKeyValueDiskMetricsAnswerEmptyWithoutPrometheus(t *testing.T) {
	const (
		freeID       = "red-free0000000000000011"
		legacyFreeID = "red-legc0000000000000012"
		starterID    = "red-strt0000000000000013"
	)
	freeKV := sampleKeyValue(freeID)
	freeKV.Spec.Plan = "free"

	legacyFreeKV := sampleKeyValue(legacyFreeID)
	legacyFreeKV.Spec.Plan = "free"
	legacyFreeKV.Status.AllocatedStorageGB = 1

	starterKV := samplePaidKeyValue(starterID)

	svc := newService(nil, nil, freeKV, legacyFreeKV, starterKV)
	diskCalls := 0
	activityCalls := 0
	svc.DiskUsage = func(_ context.Context, req DiskUsageRequest) ([]MetricSeries, error) {
		diskCalls++
		return []MetricSeries{{Labels: map[string]string{"instance": req.Resource + "-0"}, Unit: unitBytes, Points: []MetricPoint{{Value: 1024}}}}, nil
	}
	svc.DatastoreActivity = func(_ context.Context, req DatastoreActivityRequest) ([]MetricSeries, error) {
		activityCalls++
		return []MetricSeries{{Labels: map[string]string{"instance": req.Resource + "-0", LabelDirection: directionRead}, Unit: unitBytes, Points: []MetricPoint{{Value: 512}}}}, nil
	}

	// Core verb: all three disk metrics answer nil with zero source calls.
	for _, metric := range []string{MetricDisk, MetricDiskCapacity, MetricDiskActivity} {
		series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: freeID, Metric: metric})
		if err != nil || series != nil {
			t.Fatalf("in-memory Free %s = %+v, %v, want (nil, nil)", metric, series, err)
		}
	}
	// REST /v1/metrics/{disk,disk-usage,disk-capacity,disk-activity}: all 200 [].
	for _, path := range []string{
		"/v1/metrics/disk?resource=" + freeID + "&kind=keyvalue",
		"/v1/metrics/disk-usage?resource=" + freeID,
		"/v1/metrics/disk-capacity?resource=" + freeID,
		"/v1/metrics/disk-activity?resource=" + freeID + "&kind=keyvalue",
	} {
		rec := serveREST(svc, path)
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
			t.Errorf("REST %s = %d %q, want 200 []", path, rec.Code, rec.Body.String())
		}
	}
	// GraphQL datastoreMetrics: all [].
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for _, gqlName := range []string{"DISK", "DISK_CAPACITY", "DISK_ACTIVITY"} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       context.Background(),
			RequestString: `{ datastoreMetrics(query: {kind: "KEYVALUE", resource: "` + freeID + `", name: "` + gqlName + `"}) { unit values { value } } }`,
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s errors: %v", gqlName, res.Errors)
		}
		if got := res.Data.(map[string]any)["datastoreMetrics"].([]any); len(got) != 0 {
			t.Errorf("GraphQL %s = %+v, want []", gqlName, got)
		}
	}
	// MCP get_datastore_metrics: empty series, no error.
	cs := mcpSession(t, svc)
	mcpRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_datastore_metrics",
		Arguments: map[string]any{
			"resourceId":  freeID,
			"kind":        DatastoreKeyValue,
			"metricTypes": []string{MetricDisk, MetricDiskCapacity, MetricDiskActivity},
		},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP get_datastore_metrics disk free: err=%v isError=%v", err, mcpRes != nil && mcpRes.IsError)
	}
	var mcpOut datastoreMetricsResult
	raw, _ := json.Marshal(mcpRes.StructuredContent)
	if err := json.Unmarshal(raw, &mcpOut); err != nil {
		t.Fatalf("unmarshal MCP: %v", err)
	}
	if len(mcpOut.Series) != 0 {
		t.Errorf("MCP disk free = %+v, want empty", mcpOut.Series)
	}
	if diskCalls != 0 || activityCalls != 0 {
		t.Fatalf("in-memory Free disk reads reached sources: disk=%d activity=%d, want 0", diskCalls, activityCalls)
	}

	// Even with unwired (nil) sources, an in-memory Free store returns empty, not ErrMetricsUnavailable.
	nilSvc := newService(nil, nil, freeKV)
	for _, metric := range []string{MetricDisk, MetricDiskCapacity, MetricDiskActivity} {
		series, err := nilSvc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: freeID, Metric: metric})
		if err != nil || series != nil {
			t.Errorf("nil-source in-memory Free %s = %+v, %v, want (nil, nil)", metric, series, err)
		}
	}

	// Legacy disk-backed Free and paid Starter stores still query Prometheus and return logical capacity.
	for _, id := range []string{legacyFreeID, starterID} {
		diskBefore, actBefore := diskCalls, activityCalls
		if s, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: id, Metric: MetricDisk}); err != nil || len(s) != 1 {
			t.Errorf("%s disk = %+v, %v, want 1 series", id, s, err)
		}
		if s, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: id, Metric: MetricDiskCapacity}); err != nil || len(s) != 1 || s[0].Points[0].Value != float64(bytesPerGiB) {
			t.Errorf("%s disk_capacity = %+v, %v, want 1 GiB", id, s, err)
		}
		if s, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: id, Metric: MetricDiskActivity}); err != nil || len(s) != 1 {
			t.Errorf("%s disk_activity = %+v, %v, want 1 series", id, s, err)
		}
		if diskCalls != diskBefore+1 || activityCalls != actBefore+1 {
			t.Errorf("%s source calls: disk +%d activity +%d, want +1 each", id, diskCalls-diskBefore, activityCalls-actBefore)
		}
	}
}

// Guard test (w34-routine/378): normalizeKeyValueMemoryLimits relies on each
// tier's ContainerMemory not colliding with any tier's Memory or
// WithVolume.Memory, so sample-level translation never mis-maps another tier.
func TestValkeyContainerMemoryDoesNotCollideWithTierMemory(t *testing.T) {
	tierMemory := make(map[int64]string)
	for _, id := range tiers.Valkey.IDs() {
		tier := tiers.Valkey.Resolve(id)
		mq := k8sresource.MustParse(tier.Memory)
		tierMemory[mq.Value()] = id + ".memory"
		if tier.WithVolume != nil {
			wq := k8sresource.MustParse(tier.WithVolume.Memory)
			tierMemory[wq.Value()] = id + ".withVolume.memory"
		}
	}
	for _, id := range tiers.Valkey.IDs() {
		tier := tiers.Valkey.Resolve(id)
		if tier.ContainerMemory == "" || tier.ContainerMemory == tier.Memory {
			continue
		}
		cq := k8sresource.MustParse(tier.ContainerMemory)
		if clash, ok := tierMemory[cq.Value()]; ok {
			t.Errorf("Valkey tier %q containerMemory %s collides with %s", id, tier.ContainerMemory, clash)
		}
	}
}
