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
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m715 t006: REST GET /v1/usage, GraphQL usage, and MCP get_usage return
// identical totals, units, rates, and costs for cron_instance_seconds beside
// pre-cutover instance_seconds and cron_minimum_microusd.
func TestCronInstanceAcrossAdapters(t *testing.T) {
	cutover := pricing.Default.CronBilledFrom()
	if cutover.IsZero() {
		t.Fatal("the price sheet has no cronJob.billedFrom")
	}
	st := newMemUsageStore()
	put := func(id, kind, tier string, at time.Time, quantity int64) {
		t.Helper()
		if err := st.UpsertUsageHourly(context.Background(), store.HourlyRow{
			WorkspaceID: "tea-cron", ServiceID: id, ResourceKind: store.ResourceKindService,
			Kind: kind, Tier: tier, WindowStart: at, Quantity: quantity,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Transition-style month with pre-cutover instance_seconds, post-cutover
	// cron_instance_seconds, and a cron_minimum_microusd top-up row.
	put("crn-nightly", store.UsageKindInstanceSeconds, "standard", cutover, 3600)                    // 1.00 hr × $0.02397/hr = $0.02
	put("crn-nightly", store.UsageKindCronInstanceSeconds, "standard", cutover.Add(time.Hour), 6000) // 100.00 min × $0.000406/min = $0.04
	put("crn-nightly", store.UsageKindCronMinimumMicroUSD, "", cutover.Add(2*time.Hour), 635_427)    // $0.64 top-up

	svc := svcWithTenant(st, "tea-cron")
	svc.Base.Clock = clockAt(cutover.Add(12 * time.Hour))
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user:alice"})

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/v1/usage", nil).WithContext(ctx))
	if w.Code != http.StatusOK {
		t.Fatalf("REST: status %d: %s", w.Code, w.Body.String())
	}
	var rest usageResponse
	if err := json.NewDecoder(w.Body).Decode(&rest); err != nil {
		t.Fatal(err)
	}
	type line struct{ kind, tier, unit, rate, quantity, cost string }
	wantLines := []line{
		{store.UsageKindCronInstanceSeconds, "standard", "min", "0.000406", "100.00", "0.04"},
		{store.UsageKindCronMinimumMicroUSD, "", "USD", "1.00", "0.635", "0.64"},
		{store.UsageKindInstanceSeconds, "standard", "hr", "0.02397", "1.00", "0.02"},
	}
	var restLines []line
	for _, r := range rest.EstimatedCost.Resources {
		for _, c := range r.Charges {
			restLines = append(restLines, line{c.Kind, c.Tier, c.Unit, c.RateUSD, c.Quantity, c.CostUSD})
		}
	}
	if !reflect.DeepEqual(restLines, wantLines) {
		t.Fatalf("REST charge lines = %+v, want %+v", restLines, wantLines)
	}
	if rest.EstimatedCost.TotalUSD != "0.70" {
		t.Errorf("REST total = %s, want 0.70", rest.EstimatedCost.TotalUSD)
	}

	schema, err := buildTestSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ usage {
		estimatedCost { totalUsd resources { serviceId charges { kind tier unit rateUsd quantity costUsd } } } } }`})
	if len(gql.Errors) > 0 {
		t.Fatalf("GraphQL errors: %v", gql.Errors)
	}
	est := gql.Data.(map[string]any)["usage"].(map[string]any)["estimatedCost"].(map[string]any)
	if est["totalUsd"] != rest.EstimatedCost.TotalUSD {
		t.Errorf("GraphQL totalUsd = %v, want %s", est["totalUsd"], rest.EstimatedCost.TotalUSD)
	}
	var gqlLines []line
	for _, rawRes := range est["resources"].([]any) {
		r := rawRes.(map[string]any)
		for _, raw := range r["charges"].([]any) {
			c := raw.(map[string]any)
			gqlLines = append(gqlLines, line{c["kind"].(string), c["tier"].(string), c["unit"].(string),
				c["rateUsd"].(string), c["quantity"].(string), c["costUsd"].(string)})
		}
	}
	if !reflect.DeepEqual(gqlLines, wantLines) {
		t.Errorf("GraphQL charge lines = %+v, want REST's %+v", gqlLines, wantLines)
	}

	srv := mcp.NewServer(&mcp.Implementation{Name: "usage-test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "usage-test-client", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_usage"})
	if err != nil || result.IsError {
		t.Fatalf("MCP get_usage: err=%v result=%+v", err, result)
	}
	rawMCP, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var viaMCP usageResponse
	if err := json.Unmarshal(rawMCP, &viaMCP); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(viaMCP.EstimatedCost, rest.EstimatedCost) || !reflect.DeepEqual(viaMCP.Services, rest.Services) {
		t.Errorf("MCP differs from REST:\nREST: %+v %+v\nMCP: %+v %+v", rest.Services, rest.EstimatedCost, viaMCP.Services, viaMCP.EstimatedCost)
	}
}

// w35/m934 t003: cron run metering counts from ContainerStartedAt (excluding
// node provisioning and image-pull waits), bills 0 when the container never
// started (pull-failed, waiting, canceled while waiting), preserves hour
// clipping and in-flight handling, and falls back to Job start for historical
// pre-w35/m934 runs.
func TestCronInstanceSecondsMetersFromContainerStart(t *testing.T) {
	window := pricing.Default.CronBilledFrom().Add(2 * time.Hour)
	at := func(d time.Duration) time.Time { return window.Add(d) }
	rfc := func(d time.Duration) string { return at(d).Format(time.RFC3339) }

	cases := []struct {
		name     string
		recorded []store.CronRunRecord
		status   []appv1alpha1.CronRun
		window   time.Time
		want     int64
	}{
		{
			name: "run that waited 3m for a node and ran 1m bills 60s",
			status: []appv1alpha1.CronRun{{
				Name:                  "tea-h-job-wait-1",
				StartedAt:             rfc(10 * time.Minute),
				ContainerStartedAt:    rfc(13 * time.Minute),
				ContainerStartTracked: true,
				FinishedAt:            rfc(14 * time.Minute),
				Status:                appv1alpha1.CronRunSucceeded,
			}},
			want: 60,
		},
		{
			name: "pull-failed run bills 0",
			status: []appv1alpha1.CronRun{{
				Name:                  "tea-h-job-pull-1",
				StartedAt:             rfc(10 * time.Minute),
				ContainerStartTracked: true,
				FinishedAt:            rfc(11*time.Minute + 30*time.Second),
				Status:                appv1alpha1.CronRunFailed,
				FailureReason:         appv1alpha1.CronRunReasonImagePullFailed,
			}},
			want: 0,
		},
		{
			name: "in-flight run still waiting for a node bills 0",
			status: []appv1alpha1.CronRun{{
				Name:                  "tea-h-job-pending-node",
				StartedAt:             rfc(55 * time.Minute),
				ContainerStartTracked: true,
				Status:                appv1alpha1.CronRunRunning,
			}},
			want: 0,
		},
		{
			name: "in-flight run executing across hour end meters from container start to window end",
			status: []appv1alpha1.CronRun{{
				Name:                  "tea-h-job-inflight",
				StartedAt:             rfc(56 * time.Minute),
				ContainerStartedAt:    rfc(59 * time.Minute),
				ContainerStartTracked: true,
				Status:                appv1alpha1.CronRunRunning,
			}},
			want: 60,
		},
		{
			name: "run crossing hour boundary: hour 1 excludes pending wait and bills 30s",
			status: []appv1alpha1.CronRun{{
				Name:                  "tea-h-job-cross",
				StartedAt:             rfc(-5 * time.Minute),
				ContainerStartedAt:    rfc(-30 * time.Second),
				ContainerStartTracked: true,
				FinishedAt:            rfc(30 * time.Second),
				Status:                appv1alpha1.CronRunSucceeded,
			}},
			window: window.Add(-time.Hour),
			want:   30,
		},
		{
			name: "run crossing hour boundary: hour 2 bills remaining 30s",
			status: []appv1alpha1.CronRun{{
				Name:                  "tea-h-job-cross",
				StartedAt:             rfc(-5 * time.Minute),
				ContainerStartedAt:    rfc(-30 * time.Second),
				ContainerStartTracked: true,
				FinishedAt:            rfc(30 * time.Second),
				Status:                appv1alpha1.CronRunSucceeded,
			}},
			window: window,
			want:   30,
		},
		{
			name: "run whose Job started in hour 1 but container waited until hour 2 bills 0 in hour 1",
			status: []appv1alpha1.CronRun{{
				Name:                  "tea-h-job-wait-cross",
				StartedAt:             rfc(-2 * time.Minute),
				ContainerStartedAt:    rfc(1 * time.Minute),
				ContainerStartTracked: true,
				FinishedAt:            rfc(2 * time.Minute),
				Status:                appv1alpha1.CronRunSucceeded,
			}},
			window: window.Add(-time.Hour),
			want:   0,
		},
		{
			name: "canceled while waiting for node bills 0; canceled after container start bills execution only",
			status: []appv1alpha1.CronRun{
				{
					Name:                  "tea-h-job-cancel-wait",
					StartedAt:             rfc(10 * time.Minute),
					ContainerStartTracked: true,
					FinishedAt:            rfc(12 * time.Minute),
					Status:                appv1alpha1.CronRunCanceled,
				},
				{
					Name:                  "tea-h-job-cancel-exec",
					StartedAt:             rfc(20 * time.Minute),
					ContainerStartedAt:    rfc(23 * time.Minute),
					ContainerStartTracked: true,
					FinishedAt:            rfc(23*time.Minute + 45*time.Second),
					Status:                appv1alpha1.CronRunCanceled,
				},
			},
			want: 45,
		},
		{
			name: "historical pre-m934 run falls back to Job start",
			status: []appv1alpha1.CronRun{{
				Name:       "tea-h-job-legacy",
				StartedAt:  rfc(20 * time.Minute),
				FinishedAt: rfc(21 * time.Minute),
				Status:     appv1alpha1.CronRunSucceeded,
			}},
			want: 60,
		},
		{
			name: "evicted run from facts uses container start and ignores zero-start records",
			recorded: []store.CronRunRecord{
				{Name: "tea-h-job-evicted-ran", StartedAt: at(13 * time.Minute), FinishedAt: at(14 * time.Minute), Status: store.EventStatusSucceeded},
				{Name: "tea-h-job-evicted-pull", FinishedAt: at(21*time.Minute + 30*time.Second), Status: store.EventStatusFailed},
			},
			want: 60,
		},
	}

	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := tc.window
			if w.IsZero() {
				w = window
			}
			app := store.App{ID: "srv-c", TenantID: "tea-h", Name: "job", Tier: "standard", Type: appv1alpha1.TypeCronJob}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(&appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "tea-h-job", Namespace: "tea-h", Labels: map[string]string{store.LabelAppID: app.ID}},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Replicas: 1},
				Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, ActiveRevision: "rev-1", Runs: tc.status},
			}).Build()
			st := newMemUsageStore()
			st.cronRuns = map[string][]store.CronRunRecord{app.ID: tc.recorded}
			svc := NewService(&core.Base{Client: cl, Namespace: "default"}, st, "", nil)
			if got := svc.processAppMeterWindowResult(context.Background(), app, store.UsageKindInstanceSeconds, w); got != appMeterWindowSuccess {
				t.Fatalf("processAppMeterWindowResult = %v, want success", got)
			}
			st.mu.Lock()
			row, ok := st.rows[usageKey{store.ResourceKindService, app.ID, store.UsageKindCronInstanceSeconds, "standard", w}]
			st.mu.Unlock()
			if !ok {
				t.Fatal("no cron_instance_seconds row written")
			}
			if row.Quantity != tc.want {
				t.Errorf("cron_instance_seconds = %d, want %d", row.Quantity, tc.want)
			}
		})
	}
}

// w35/m934 t003: end-to-end replay proving REST GET /v1/usage, GraphQL usage,
// and MCP get_usage all reflect the container-start metering basis (1.00 min
// for a run that waited 3m and ran 1m; 0 for a pull-failed run and a waiting
// run).
func TestCronContainerStartEstimateMatchesAcrossRESTGraphQLAndMCP(t *testing.T) {
	window := pricing.Default.CronBilledFrom().Add(time.Hour)
	rfc := func(d time.Duration) string { return window.Add(d).Format(time.RFC3339) }

	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	app := store.App{ID: "srv-nightly", TenantID: "tea-cron", Name: "nightly", Tier: "standard", Type: appv1alpha1.TypeCronJob}
	cr := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "tea-cron-nightly", Namespace: "tea-cron", Labels: map[string]string{store.LabelAppID: app.ID}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Replicas: 1},
		Status: appv1alpha1.AppStatus{
			Phase:          appv1alpha1.PhaseRunning,
			ActiveRevision: "rev-1",
			Runs: []appv1alpha1.CronRun{
				// Waited 3m for a node, ran 1m -> bills 60s (1.00 min).
				{
					Name: "tea-cron-nightly-1", StartedAt: rfc(10 * time.Minute),
					ContainerStartedAt: rfc(13 * time.Minute), ContainerStartTracked: true,
					FinishedAt: rfc(14 * time.Minute), Status: appv1alpha1.CronRunSucceeded,
				},
				// Pull-failed after 90s -> bills 0s.
				{
					Name: "tea-cron-nightly-2", StartedAt: rfc(20 * time.Minute),
					ContainerStartTracked: true, FinishedAt: rfc(21*time.Minute + 30*time.Second),
					Status: appv1alpha1.CronRunFailed, FailureReason: appv1alpha1.CronRunReasonImagePullFailed,
				},
				// In-flight waiting for node -> bills 0s.
				{
					Name: "tea-cron-nightly-3", StartedAt: rfc(50 * time.Minute),
					ContainerStartTracked: true, Status: appv1alpha1.CronRunRunning,
				},
			},
		},
	}

	st := newMemUsageStore()
	svc := svcWithTenant(st, "tea-cron")
	svc.Base.Client = fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(cr).Build()
	svc.Base.Clock = clockAt(window.Add(2 * time.Hour))
	if got := svc.processAppMeterWindowResult(context.Background(), app, store.UsageKindInstanceSeconds, window); got != appMeterWindowSuccess {
		t.Fatalf("meter window = %v, want success", got)
	}

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user:alice"})

	// REST GET /v1/usage
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/v1/usage", nil).WithContext(ctx))
	if w.Code != http.StatusOK {
		t.Fatalf("REST status %d: %s", w.Code, w.Body.String())
	}
	var rest usageResponse
	if err := json.NewDecoder(w.Body).Decode(&rest); err != nil {
		t.Fatal(err)
	}
	if len(rest.EstimatedCost.Resources) != 1 || len(rest.EstimatedCost.Resources[0].Charges) != 1 {
		t.Fatalf("REST estimatedCost = %+v, want 1 cron_instance_seconds charge", rest.EstimatedCost)
	}
	charge := rest.EstimatedCost.Resources[0].Charges[0]
	if charge.Kind != store.UsageKindCronInstanceSeconds || charge.Unit != "min" || charge.Quantity != "1.00" {
		t.Fatalf("REST cron charge = %+v, want cron_instance_seconds 1.00 min (60s)", charge)
	}

	// GraphQL usage
	schema, err := buildTestSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{
		Schema: schema, Context: ctx,
		RequestString: `{ usage { estimatedCost { totalUsd resources { serviceId charges { kind tier unit quantity rateUsd costUsd } } } } }`,
	})
	if len(gql.Errors) > 0 {
		t.Fatalf("GraphQL errors: %v", gql.Errors)
	}
	gqlEst := gql.Data.(map[string]any)["usage"].(map[string]any)["estimatedCost"].(map[string]any)
	gqlCharge := gqlEst["resources"].([]any)[0].(map[string]any)["charges"].([]any)[0].(map[string]any)
	if gqlCharge["kind"] != store.UsageKindCronInstanceSeconds || gqlCharge["quantity"] != "1.00" || gqlCharge["costUsd"] != charge.CostUSD {
		t.Fatalf("GraphQL cron charge = %+v, want kind=%s quantity=1.00 costUsd=%s", gqlCharge, store.UsageKindCronInstanceSeconds, charge.CostUSD)
	}

	// MCP get_usage
	srv := mcp.NewServer(&mcp.Implementation{Name: "usage-test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "usage-test-client", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_usage", Arguments: map[string]any{"includeZeroCostDeleted": true}})
	if err != nil || result.IsError {
		t.Fatalf("MCP get_usage: err=%v result=%+v", err, result)
	}
	rawMCP, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var viaMCP usageResponse
	if err := json.Unmarshal(rawMCP, &viaMCP); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(viaMCP.EstimatedCost, rest.EstimatedCost) || !reflect.DeepEqual(viaMCP.Services, rest.Services) {
		t.Fatalf("MCP usage differs from REST:\nREST: %+v\nMCP:  %+v", rest.EstimatedCost, viaMCP.EstimatedCost)
	}
}
