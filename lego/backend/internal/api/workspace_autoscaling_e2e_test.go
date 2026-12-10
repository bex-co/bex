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
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestWorkspaceDowngradeDisablesAutoscaling(t *testing.T) {
	for _, tc := range []struct {
		name         string
		organization bool
		active       []string
		failFirstFor string
	}{
		{name: "standalone", active: []string{"api", "worker"}, failFirstFor: "worker"},
		{name: "organization", organization: true, active: []string{"api"}},
		{name: "no active policies"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			failFor := tc.failFirstFor
			patches := map[string]int{}
			e := newOrgE2E(t, func(base *core.Base, deps *Deps) {
				st := deps.WorkspaceStore.(*store.PGStore)
				base.Plans = st
				deps.EventStore = st
				base.Client = fake.NewClientBuilder().WithScheme(testScheme()).WithInterceptorFuncs(interceptor.Funcs{
					Create: rendertest.StampOnCreate.Create,
					Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
						name := obj.GetLabels()[core.LabelServiceName]
						patches[name]++
						if name == failFor && name != "" {
							return errors.New("temporary test App patch failure")
						}
						return c.Patch(ctx, obj, p, opts...)
					},
				}).Build()
			})
			ctx := t.Context()
			owner := e.person("autoscaling-owner")
			workspace, err := e.st.CreateWorkspace(ctx, "autoscale-"+e.stamp, store.PlanPro, owner.Subject)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), workspace.ID) })
			if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, workspace.ID, "user:"+owner.Subject); err != nil {
				t.Fatal(err)
			}
			planMutation := func(plan string) string {
				return fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: %q) { plan organization { id } } }`, workspace.ID, plan)
			}
			if tc.organization {
				if got := e.ok(owner, planMutation("scale"))["changeWorkspacePlan"].(map[string]any)["organization"]; got == nil {
					t.Fatal("Scale upgrade did not create an organization")
				}
			}

			cl := e.srv.Apps.Client
			addApp := func(workspaceID, name string, enabled bool) *appv1alpha1.App {
				t.Helper()
				a := sampleApp(core.CRName(workspaceID, name))
				a.Namespace = e.srv.Apps.AppNamespace(workspaceID)
				a.UID = types.UID(a.Name)
				a.Labels = core.TenantLabels(workspaceID)
				a.Labels[core.LabelAppID] = ids.New(ids.Service)
				a.Labels[core.LabelServiceName] = name
				a.Spec.DisplayName = name
				a.Spec.Type = appv1alpha1.TypeWebService
				a.Spec.Tier = "starter"
				a.Spec.Autoscaling = &appv1alpha1.AutoscalingSpec{
					Enabled: enabled, MinReplicas: 1, MaxReplicas: 5,
					TargetCPUPercent: new(int32(60)), TargetMemoryPercent: new(int32(70)),
				}
				if workspaceID == workspace.ID {
					row, err := e.st.CreateApp(ctx, store.App{
						TenantID: workspaceID, Name: name, Type: "web_service", Image: a.Spec.Image,
						Port: 80, Replicas: a.Spec.Replicas, Tier: a.Spec.Tier,
					})
					if err != nil {
						t.Fatal(err)
					}
					a.Labels[core.LabelAppID] = row.ID
				}
				if err := cl.Create(ctx, a); err != nil {
					t.Fatal(err)
				}
				return a
			}
			apps := make([]*appv1alpha1.App, 0, len(tc.active))
			for _, name := range tc.active {
				apps = append(apps, addApp(workspace.ID, name, true))
			}
			disabled := addApp(workspace.ID, "already-off", false)
			outside := addApp("tea-autoscale-other", "out-of-scope", true)
			checkStored := func(before *appv1alpha1.App, enabled bool) {
				t.Helper()
				var after appv1alpha1.App
				if err := cl.Get(ctx, client.ObjectKeyFromObject(before), &after); err != nil {
					t.Fatal(err)
				}
				want := before.Spec.DeepCopy()
				want.Autoscaling.Enabled = enabled
				if !reflect.DeepEqual(after.Spec, *want) {
					t.Fatalf("%s settings after plan change: %+v, want %+v", core.AppPublicName(before), after.Spec.Autoscaling, want.Autoscaling)
				}
			}

			effects := e.ok(owner, fmt.Sprintf(`{ workspacePlanChangeEffects(id: %q, plan: "hobby") { kind items } }`, workspace.ID))
			var affected []string
			for _, raw := range effects["workspacePlanChangeEffects"].([]any) {
				effect := raw.(map[string]any)
				if effect["kind"] == workspaces.EffectAutoscaling {
					for _, name := range effect["items"].([]any) {
						affected = append(affected, name.(string))
					}
				}
			}
			if !slices.Equal(affected, tc.active) {
				t.Fatalf("downgrade confirmation names %v, want %v", affected, tc.active)
			}
			if failFor != "" {
				e.refused(owner, planMutation("hobby"), "WORKSPACE_AUTOSCALING_CLEANUP_INCOMPLETE")
				committed, err := e.st.GetTenant(ctx, workspace.ID)
				if err != nil || committed.Plan != store.PlanHobby {
					t.Fatalf("plan after partial cleanup: %q, %v", committed.Plan, err)
				}
				for _, a := range apps {
					checkStored(a, core.AppPublicName(a) == failFor)
				}
				failFor = ""
			}

			got := e.ok(owner, planMutation("hobby"))["changeWorkspacePlan"].(map[string]any)
			if got["plan"] != "hobby" || got["organization"] != nil {
				t.Fatalf("downgraded workspace: %v", got)
			}
			e.ok(owner, planMutation("hobby")) // Repeat without another patch or event.
			checkStored(disabled, false)
			checkStored(outside, true)
			if patches["already-off"] != 0 || patches["out-of-scope"] != 0 {
				t.Fatalf("downgrade patched an unaffected service: %v", patches)
			}

			audits, err := e.st.ListAuditEvents(ctx, workspace.ID, store.AuditFilter{Limit: 100})
			if err != nil {
				t.Fatal(err)
			}
			var targets []string
			for _, event := range audits {
				if event.Verb == core.AuditVerbDeleteAutoscaling {
					if event.Caller != owner.Subject || event.Outcome != "allowed" {
						t.Fatalf("unexpected disable event attribution: %+v", event)
					}
					targets = append(targets, event.Target)
				}
			}
			var wantTargets []string
			for _, a := range apps {
				checkStored(a, false)
				wantTargets = append(wantTargets, core.ServiceTarget(core.AppPublicID(a)))
				verifyDowngradeAutoscalingReads(t, e, owner, workspace.ID, core.AppPublicID(a))
			}
			slices.Sort(targets)
			slices.Sort(wantTargets)
			if !slices.Equal(targets, wantTargets) {
				t.Fatalf("audited services %v, want exactly %v", targets, wantTargets)
			}
			webhookRows, err := e.st.ListWebhookEvents(ctx, time.Time{}, "", time.Now().Add(time.Minute),
				[]string{core.AuditVerbDeleteAutoscaling}, []string{workspace.ID}, 100)
			if err != nil {
				t.Fatal(err)
			}
			var webhookTargets []string
			for _, row := range webhookRows {
				if row.Verb == core.AuditVerbDeleteAutoscaling {
					webhookTargets = append(webhookTargets, core.ServiceTarget(row.AppID))
				}
			}
			slices.Sort(webhookTargets)
			if !slices.Equal(webhookTargets, wantTargets) {
				t.Fatalf("webhook autoscaling services = %v, want %v", webhookTargets, wantTargets)
			}
			if len(apps) > 0 {
				serviceID := core.AppPublicID(apps[0])
				reenable := fmt.Sprintf(`mutation { setAutoscaling(id: %q, minInstances: 1, maxInstances: 5, targetCPUPercent: 60, targetMemoryPercent: 70) { enabled } }`, serviceID)
				e.refused(owner, reenable, core.PlanFeatureRequiredCode)
				e.ok(owner, planMutation("pro"))
				if got := e.ok(owner, reenable)["setAutoscaling"].(map[string]any)["enabled"]; got != true {
					t.Fatalf("enabled after upgrade = %v", got)
				}
				checkStored(apps[0], true)
			}
		})
	}
}

func verifyDowngradeAutoscalingReads(t *testing.T, e *orgE2E, owner core.Identity, workspaceID, serviceID string) {
	t.Helper()
	path := "/v1/services/" + serviceID
	status, service := restDo(t, e.srv, owner, http.MethodGet, path)
	details, _ := service["serviceDetails"].(map[string]any)
	if status != http.StatusOK || details == nil || details["autoscaling"] != nil {
		t.Fatalf("service read retained enabled autoscaling: %d %v", status, service)
	}
	status, rest := restDo(t, e.srv, owner, http.MethodGet, path+"/autoscaling")
	if status != http.StatusOK || rest["enabled"] != false || rest["min"] != float64(1) || rest["max"] != float64(5) {
		t.Fatalf("REST autoscaling = %d %v", status, rest)
	}
	want := map[string]any{
		"enabled": false, "minInstances": float64(1), "maxInstances": float64(5),
		"targetCPUPercent": float64(60), "targetMemoryPercent": float64(70),
	}
	query := fmt.Sprintf(`{ autoscalingConfig(id: %q) { enabled minInstances maxInstances targetCPUPercent targetMemoryPercent } }`, serviceID)
	if got := e.ok(owner, query)["autoscalingConfig"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("GraphQL autoscaling = %v", got)
	}
	var mcp map[string]any
	// The owner belongs to several workspaces, so MCP calls name this one (w37/m943).
	res := mcpCall(t, e.srv, owner, "get_autoscaling", map[string]any{"serviceId": serviceID, "workspaceId": workspaceID})
	if res.IsError || json.Unmarshal([]byte(mcpText(res)), &mcp) != nil || !reflect.DeepEqual(mcp, want) {
		t.Fatalf("MCP autoscaling = %q", mcpText(res))
	}
	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	eventType := events.TypeAutoscalingConfigChanged
	status, raw := restRaw(t, e.srv, owner, http.MethodGet, path+"/events?startTime="+start+"&type="+eventType)
	var restEvents []restEvent
	if status != http.StatusOK || json.Unmarshal(raw, &restEvents) != nil || len(restEvents) != 1 ||
		restEvents[0].Event.Type != events.TypeAutoscalingConfigChanged {
		t.Fatalf("REST service events = %d %s", status, raw)
	}
	query = fmt.Sprintf(`{ serviceEvents(serviceId: %q, startTime: %q, type: %q) { id type } }`, serviceID, start, eventType)
	wantEvent := map[string]any{"id": restEvents[0].Event.ID, "type": events.TypeAutoscalingConfigChanged}
	gqlEvents := e.ok(owner, query)["serviceEvents"]
	if !reflect.DeepEqual(gqlEvents, []any{wantEvent}) {
		t.Fatalf("GraphQL service events = %v, want %v", gqlEvents, wantEvent)
	}
	mcpList := callTool[struct {
		Events []restEvent `json:"events"`
	}](t, mcpSessionIdentity(t, e.srv, owner), "list_service_events", map[string]any{"serviceId": serviceID, "workspaceId": workspaceID, "startTime": start, "type": eventType})
	if !reflect.DeepEqual(mcpList.Events, restEvents) {
		t.Fatalf("MCP service events = %+v, want %+v", mcpList.Events, restEvents)
	}
}
