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

package usage

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// callGetUsage returns get_usage's structured answer and its size as JSON.
func callGetUsage(t *testing.T, svc *Service, args map[string]any) (mcpUsageResponse, int) {
	t.Helper()
	ctx := withIdentity(context.Background())
	srv := mcp.NewServer(&mcp.Implementation{Name: "usage-test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, serverT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "usage-client", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_usage", Arguments: args})
	if err != nil || result.IsError {
		t.Fatalf("get_usage: err=%v result=%+v", err, result)
	}
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var resp mcpUsageResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("decode: %v (%s)", err, raw)
	}
	return resp, len(raw)
}

func rowTotals(resp mcpUsageResponse) map[usageRow]int64 {
	totals := map[usageRow]int64{}
	add := func(rows []usageRow) {
		for _, row := range rows {
			total := row.Total
			row.Total = 0
			totals[row] += total
		}
	}
	for _, svc := range resp.Services {
		add(svc.Rows)
	}
	if resp.OmittedDeletedResources != nil {
		add(resp.OmittedDeletedResources.Rows)
	}
	return totals
}

// A workspace that creates and deletes resources all month gets an answer the
// size of what it still runs or pays for, with every total unchanged.
func TestGetUsageSumsUpZeroCostDeletedResources(t *testing.T) {
	const tenant, churned = "tea-001", 2500
	st := newMemUsageStore(
		store.App{ID: "srv-live-free", TenantID: tenant, Name: "idle"},
		store.App{ID: "srv-live-paid", TenantID: tenant, Name: "web"},
	)
	put := func(id, kind, meter, tier string, quantity int64) {
		t.Helper()
		if err := st.UpsertUsageHourly(context.Background(), store.HourlyRow{
			WorkspaceID: tenant, ServiceID: id, ResourceKind: kind, Kind: meter, Tier: tier, Quantity: quantity,
			WindowStart: time.Date(2026, 7, 10, 8, 0, 0, 0, time.UTC),
		}); err != nil {
			t.Fatal(err)
		}
	}
	put("srv-live-free", store.ResourceKindService, store.UsageKindInstanceSeconds, "free", 60)
	put("srv-live-paid", store.ResourceKindService, store.UsageKindInstanceSeconds, "starter", 360_000)
	put("srv-gone-paid", store.ResourceKindService, store.UsageKindInstanceSeconds, "starter", 720_000)
	for i := range churned {
		id := fmt.Sprintf("srv-gone-%04d", i)
		put(id, store.ResourceKindService, store.UsageKindInstanceSeconds, "free", 60)
		put(id, store.ResourceKindService, store.UsageKindEgressBytes, "", 1000)
	}
	// Metered but never priced, so it has no line in the estimate at all.
	put("srv-gone-unpriced", store.ResourceKindService, "meter_of_the_future", "", 7)
	svc := svcWithTenant(st, tenant)

	short, size := callGetUsage(t, svc, nil)
	full, _ := callGetUsage(t, svc, map[string]any{"includeZeroCostDeleted": true})

	if len(full.Services) != churned+4 || full.OmittedDeletedResources != nil {
		t.Fatalf("includeZeroCostDeleted lists %d resources and omits %+v, want all %d", len(full.Services), full.OmittedDeletedResources, churned+4)
	}
	if size > 16<<10 {
		t.Errorf("answer = %d bytes, want it bounded by the live and charged resources", size)
	}
	want := map[string]bool{"srv-live-free": false, "srv-live-paid": false, "srv-gone-paid": true}
	services, estimates := map[string]bool{}, map[string]bool{}
	for _, s := range short.Services {
		services[s.ServiceID] = s.Deleted
	}
	for _, r := range short.EstimatedCost.Resources {
		estimates[r.ServiceID] = r.Deleted
	}
	if !reflect.DeepEqual(services, want) || !reflect.DeepEqual(estimates, want) {
		t.Errorf("services = %v, estimate = %v, want %v", services, estimates, want)
	}
	if o := short.OmittedDeletedResources; o == nil || o.Count != churned+1 {
		t.Fatalf("omitted = %+v, want %d resources", o, churned+1)
	}
	if got, want := rowTotals(short), rowTotals(full); !reflect.DeepEqual(got, want) {
		t.Errorf("rows add up to %v, want %v", got, want)
	}
	if full.EstimatedCost.TotalUSD == zeroUSD {
		t.Fatal("the fixture costs nothing, so it cannot show the total is kept")
	}

	// Everything beyond the two lists reads the same either way.
	short.Services, short.EstimatedCost.Resources, short.OmittedDeletedResources = nil, nil, nil
	full.Services, full.EstimatedCost.Resources = nil, nil
	if !reflect.DeepEqual(short, full) {
		t.Errorf("summary = %+v, want %+v", short, full)
	}
}

// An answer that left nothing out does not say it did.
func TestGetUsageOmitsNothingFromAWorkspaceWithoutDeletedResources(t *testing.T) {
	st := meteredStore(t, "tea-001", []store.ResourceDisplayName{{Kind: store.ResourceKindService, ID: "srv-live"}},
		store.App{ID: "srv-live", TenantID: "tea-001", Name: "web"})
	resp, _ := callGetUsage(t, svcWithTenant(st, "tea-001"), nil)
	if len(resp.Services) != 1 || resp.OmittedDeletedResources != nil {
		t.Errorf("services = %+v, omitted = %+v; want the one live service and no omission", resp.Services, resp.OmittedDeletedResources)
	}
}
