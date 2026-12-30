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

package store

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// TestPGMetricsStreamSettingsRoundTrip covers the metrics stream row
// (w6/m1003): one per workspace, replaced in place, an unknown provider
// refused, a service grouping read, and gone with the workspace.
func TestPGMetricsStreamSettingsRoundTrip(t *testing.T) {
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	defer pool.Close()

	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	tenant, err := st.CreateWorkspace(ctx, "metricsstream-"+stamp, PlanPro, "alice-"+stamp)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })

	if _, ok, err := st.GetMetricsStreamSetting(ctx, tenant.ID); err != nil || ok {
		t.Fatalf("an unset stream = (%v, %v)", ok, err)
	}
	in := MetricsStreamSetting{WorkspaceID: tenant.ID, Provider: "CUSTOM", URL: "https://otel.example.com", HasToken: true}
	if _, err := st.PutMetricsStreamSetting(ctx, in); err != nil {
		t.Fatal(err)
	}
	in.Provider, in.HasToken = "DATADOG", false
	if _, err := st.PutMetricsStreamSetting(ctx, in); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := st.GetMetricsStreamSetting(ctx, tenant.ID); err != nil || !ok || got != in {
		t.Fatalf("stream = %+v (%v, %v), want %+v", got, ok, err, in)
	}
	all, err := st.ListAllMetricsStreamSettings(ctx)
	found := false
	for _, r := range all {
		found = found || r == in
	}
	if err != nil || !found {
		t.Fatalf("list all lacks the stream: %v", err)
	}
	if groupings, err := st.ListServiceGroupings(ctx, tenant.ID); err != nil || len(groupings) != 0 {
		t.Fatalf("groupings of a workspace with no projects = %v (%v)", groupings, err)
	}
	if names, err := st.ListPlacementNames(ctx, tenant.ID); err != nil || len(names.Projects) != 0 || len(names.Environments) != 0 {
		t.Fatalf("placement names of a workspace with no projects = %+v (%v)", names, err)
	}
	proj, err := st.CreateProject(ctx, tenant.ID, "shop")
	if err != nil {
		t.Fatal(err)
	}
	env, err := st.CreateEnvironment(ctx, proj.ID, tenant.ID, "prod")
	if err != nil {
		t.Fatal(err)
	}
	names, err := st.ListPlacementNames(ctx, tenant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if g := names.Grouping(proj.ID, env.ID); g != (ServiceGrouping{Project: "shop", Environment: "prod"}) {
		t.Fatalf("grouping = %+v", g)
	}
	if g := names.Grouping("", ""); g != (ServiceGrouping{}) {
		t.Fatalf("an unplaced datastore's grouping = %+v", g)
	}
	if _, err := st.PutMetricsStreamSetting(ctx, MetricsStreamSetting{WorkspaceID: tenant.ID, Provider: "SPLUNK", URL: "https://x"}); err == nil {
		t.Fatal("an unknown provider was stored")
	}
	if err := st.DeleteTenant(ctx, tenant.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.GetMetricsStreamSetting(ctx, tenant.ID); err != nil || ok {
		t.Fatalf("the stream outlived the workspace (%v, %v)", ok, err)
	}
}

// TestPGMetricsStreamCodes covers the requests a stream has counted (w6/529):
// read back as written, written only over the revision they were read at, and
// gone with the service and with the stream.
func TestPGMetricsStreamCodes(t *testing.T) {
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	defer pool.Close()

	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	tenant, err := st.CreateWorkspace(ctx, "streamcodes-"+stamp, PlanPro, "alice-"+stamp)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	if _, err := st.PutMetricsStreamSetting(ctx, MetricsStreamSetting{WorkspaceID: tenant.ID, Provider: "CUSTOM", URL: "https://otel.example.com"}); err != nil {
		t.Fatal(err)
	}
	service := func(name string) string {
		app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: name, Type: "web_service", Image: "nginx:1", Replicas: 1})
		if err != nil {
			t.Fatal(err)
		}
		return app.ID
	}
	web, api := service("web"), service("api")
	get := func(id string) MetricsStreamCodes {
		t.Helper()
		got, err := st.GetMetricsStreamCodes(ctx, tenant.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		got.Through = got.Through.UTC()
		return got
	}
	put := func(id string, in MetricsStreamCodes, want bool) {
		t.Helper()
		if ok, err := st.PutMetricsStreamCodes(ctx, tenant.ID, id, in); err != nil || ok != want {
			t.Fatalf("write at revision %d = %v, %v, want %v", in.Rev, ok, err, want)
		}
	}
	if got := get(web); !got.Through.IsZero() || got.Rev != 0 || got.Totals != nil {
		t.Fatalf("a service with none = %+v", got)
	}
	in := MetricsStreamCodes{Through: time.Unix(1_800_000_000, 0).UTC(), Totals: map[string]map[string]float64{"api.example.com": {"406": 12, "5xx": 3}}, Codes: []string{"520"}, Closed: true}
	put(web, in, true)
	put(web, in, false) // another exporter that also read none
	in.Rev = 1
	if got := get(web); !reflect.DeepEqual(got, in) {
		t.Fatalf("read back %+v, want %+v", got, in)
	}
	in.Through, in.Totals["api.example.com"]["406"] = in.Through.Add(time.Minute), 13
	put(web, in, true)
	put(web, in, false)
	if got := get(web); got.Rev != 2 || got.Totals["api.example.com"]["406"] != 13 {
		t.Fatalf("after a second write = %+v", got)
	}

	put(api, MetricsStreamCodes{Through: in.Through}, true)
	if err := st.DeleteApp(ctx, api); err != nil {
		t.Fatal(err)
	}
	if got := get(api); got.Rev != 0 {
		t.Errorf("a deleted service's counts stay: %+v", got)
	}
	if _, err := st.DeleteMetricsStreamSetting(ctx, tenant.ID); err != nil {
		t.Fatal(err)
	}
	if got := get(web); got.Rev != 0 {
		t.Errorf("a deleted stream's counts stay: %+v", got)
	}
}
