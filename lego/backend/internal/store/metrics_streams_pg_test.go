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
