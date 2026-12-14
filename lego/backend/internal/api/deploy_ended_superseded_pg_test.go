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
	"net/url"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w37/024: deploy_ended reads reasonCode "superseded" only when a newer deploy
// superseded it (DeployReasonSupersededByNewer or DeployReasonSupersededBy),
// and carries no reasonCode for every other cancel reason the deploy code
// writes, consistently on REST GET /v1/services/{id}/events, REST
// GET /v1/events/{eventId}, GraphQL serviceEvents / serviceEvent, and MCP
// list_events / list_service_events / get_service_event.
func TestPGDeployEndedSupersededReasonCodeAcrossSurfaces(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	tenant, err := st.CreateWorkspace(ctx, "deploy-superseded-"+uniqueRunSuffix(), store.PlanHobby, "user-x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, tenant.ID)
		_ = st.DeleteTenant(context.Background(), tenant.ID)
	})
	app, err := st.CreateApp(ctx, store.App{
		TenantID: tenant.ID, Name: "web", Image: "nginx:1", Type: "web_service",
		Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Second)

	deployParam := func(id string) appv1alpha1.DeployReasonParam {
		return appv1alpha1.DeployReasonParam{Name: "deploy", Value: id}
	}
	waitParam := appv1alpha1.DeployReasonParam{Name: "wait", Value: "3h0m0s"}

	type cancelCase struct {
		name          string
		reason        string
		wantCode      string
		wantNewDeploy string
	}
	cases := []cancelCase{
		{
			name:     "superseded by newer release",
			reason:   appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonSupersededByNewer),
			wantCode: store.EventReasonSuperseded,
		},
		{
			name:          "superseded by deploy id",
			reason:        appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonSupersededBy, deployParam("dep-00000000000000000001")),
			wantCode:      store.EventReasonSuperseded,
			wantNewDeploy: "dep-00000000000000000001",
		},
		{
			name:   "user cancel",
			reason: "",
		},
		{
			name:   "suspend cancel",
			reason: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonCanceledSuspended),
		},
		{
			name:   "legacy suspend cancel",
			reason: appv1alpha1.LegacyCanceledSuspendedReason,
		},
		{
			name:          "restart cancel",
			reason:        appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonCanceledByRestart, deployParam("dep-00000000000000000002")),
			wantNewDeploy: "dep-00000000000000000002",
		},
		{
			name:   "canceled along with deploy",
			reason: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonCanceledAlongWith, deployParam("dep-00000000000000000003")),
		},
		{
			name:   "canceled along with newer",
			reason: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonCanceledAlongNewer),
		},
		{
			name:   "service gone",
			reason: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonRestartServiceGone),
		},
		{
			name:   "restart wait timed out",
			reason: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonRestartWaitTimedOut, waitParam),
		},
		{
			name:   "deploy wait timed out",
			reason: appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonDeployWaitTimedOut, waitParam),
		},
		{
			name:   "deferred deploy could not run",
			reason: `the deploy could not run: conflict: service "web" is suspended`,
		},
		{
			name:   "deferred restart could not run",
			reason: `the restart could not run: conflict: service "web" is suspended`,
		},
		{
			name:   "deferred rollback could not run",
			reason: `the rollback could not run: conflict: service "web" is suspended`,
		},
		{
			name:   "build trigger failed",
			reason: "the build trigger failed",
		},
		{
			name:   "planned service deleted",
			reason: "the service was deleted",
		},
		{
			name:   "planned service suspended",
			reason: "the service is suspended",
		},
		{
			name:   "planned service unlinked",
			reason: "the service was unlinked from the build source",
		},
		{
			name:   "carrier build canceled",
			reason: "build bld-00000000000000000001 was canceled",
		},
	}

	byDeploy := map[string]cancelCase{}
	eventIDByDeploy := map[string]string{}
	for i, tc := range cases {
		d, err := st.CreateDeploy(ctx, app.ID, store.TriggerAPI, "nginx:1", int64(i+2), store.CommitInfo{}, "user-x")
		if err != nil {
			t.Fatal(err)
		}
		finishedAt := at.Add(-time.Duration(i+1) * time.Minute)
		if _, err := pool.Exec(ctx, `UPDATE deploys SET status = $2, cancel_reason = $3, overlap_pending = false, finished_at = $4 WHERE id = $1`,
			d.ID, store.DeployCanceled, tc.reason, finishedAt); err != nil {
			t.Fatal(err)
		}
		byDeploy[d.ID] = tc
		eventIDByDeploy[d.ID] = ids.Derive(ids.Event, d.ID+":"+store.EventPhaseEnded)
	}

	cr := eventsApp()
	cr.Labels[store.LabelAppID], cr.Labels[core.LabelTenant] = app.ID, tenant.ID
	base := &core.Base{
		Client: fakeClient(cr), Namespace: "default", Authz: &fakeChecker{allow: true},
		Workspace: fakeWorkspace{"client-1": tenant.ID, "user-x": tenant.ID},
		Clock:     func() time.Time { return at },
	}
	h, srv := serverWith(t, base, Deps{EventStore: st})
	cs := mcpSessionAs(t, srv, "user-x")
	start := at.Add(-2 * time.Hour).Format(time.RFC3339)

	checkWire := func(t *testing.T, surface string, ev wireEvent, tc cancelCase) {
		t.Helper()
		if ev.Type != events.TypeDeployEnded {
			t.Fatalf("%s (%s): type = %q, want deploy_ended", surface, tc.name, ev.Type)
		}
		gotCode, hasCode := ev.Details["reasonCode"]
		if tc.wantCode == "" {
			if hasCode {
				t.Errorf("%s (%s): reasonCode = %v, want omitted", surface, tc.name, gotCode)
			}
		} else if !hasCode || gotCode != tc.wantCode {
			t.Errorf("%s (%s): reasonCode = %v (present=%v), want %q", surface, tc.name, gotCode, hasCode, tc.wantCode)
		}
		gotCancel, hasCancel := ev.Details["cancelReason"]
		if tc.reason == "" {
			if hasCancel {
				t.Errorf("%s (%s): cancelReason = %v, want omitted", surface, tc.name, gotCancel)
			}
		} else if !hasCancel || gotCancel != tc.reason {
			t.Errorf("%s (%s): cancelReason = %v (present=%v), want %q", surface, tc.name, gotCancel, hasCancel, tc.reason)
		}
		reasonObj, _ := ev.Details["reason"].(map[string]any)
		var gotNewDeploy string
		if nd, ok := reasonObj["newDeploy"].(map[string]any); ok {
			gotNewDeploy, _ = nd["id"].(string)
		}
		if gotNewDeploy != tc.wantNewDeploy {
			t.Errorf("%s (%s): reason.newDeploy.id = %q, want %q (reason=%v)", surface, tc.name, gotNewDeploy, tc.wantNewDeploy, reasonObj)
		}
	}

	// 1. REST GET /v1/services/{id}/events
	query := url.Values{"type": {events.TypeDeployEnded}, "startTime": {start}, "limit": {"100"}}
	res := do(t, h, http.MethodGet, "/v1/services/web/events?"+query.Encode(), testToken, "")
	if res.Code != http.StatusOK {
		t.Fatalf("REST list = %d: %s", res.Code, res.Body.String())
	}
	var restPage []restEvent
	if err := json.Unmarshal(res.Body.Bytes(), &restPage); err != nil {
		t.Fatal(err)
	}
	seenREST := 0
	for _, item := range restPage {
		deployID, _ := item.Event.Details["deployId"].(string)
		tc, ok := byDeploy[deployID]
		if !ok {
			continue
		}
		seenREST++
		checkWire(t, "REST list", item.Event, tc)
	}
	if seenREST != len(cases) {
		t.Fatalf("REST list saw %d deploy_ended rows, want %d", seenREST, len(cases))
	}

	// 2. REST GET /v1/events/{eventId}
	for deployID, tc := range byDeploy {
		eventID := eventIDByDeploy[deployID]
		got := do(t, h, http.MethodGet, "/v1/events/"+eventID, testToken, "")
		if got.Code != http.StatusOK {
			t.Fatalf("REST get %s (%s) = %d: %s", eventID, tc.name, got.Code, got.Body.String())
		}
		var ev wireEvent
		if err := json.Unmarshal(got.Body.Bytes(), &ev); err != nil {
			t.Fatal(err)
		}
		checkWire(t, "REST get", ev, tc)
	}

	// 3. GraphQL serviceEvents and serviceEvent
	gqlList := gql(t, h, fmt.Sprintf(
		`{serviceEvents(serviceId:"web",type:%q,startTime:%q,limit:100){id type details{deployId deployStatus cancelReason reasonCode reason{newDeploy{id}}}}}`,
		events.TypeDeployEnded, start))
	seenGQL := 0
	for _, raw := range gqlList["serviceEvents"].([]any) {
		row := raw.(map[string]any)
		details := row["details"].(map[string]any)
		deployID, _ := details["deployId"].(string)
		tc, ok := byDeploy[deployID]
		if !ok {
			continue
		}
		seenGQL++
		if got := details["reasonCode"]; got != tc.wantCode {
			t.Errorf("GraphQL serviceEvents (%s): reasonCode = %q, want %q", tc.name, got, tc.wantCode)
		}
		if got := details["cancelReason"]; got != tc.reason {
			t.Errorf("GraphQL serviceEvents (%s): cancelReason = %q, want %q", tc.name, got, tc.reason)
		}
		var gotNewDeploy string
		if reasonObj, ok := details["reason"].(map[string]any); ok {
			if nd, ok := reasonObj["newDeploy"].(map[string]any); ok {
				gotNewDeploy, _ = nd["id"].(string)
			}
		}
		if gotNewDeploy != tc.wantNewDeploy {
			t.Errorf("GraphQL serviceEvents (%s): reason.newDeploy.id = %q, want %q", tc.name, gotNewDeploy, tc.wantNewDeploy)
		}
	}
	if seenGQL != len(cases) {
		t.Fatalf("GraphQL serviceEvents saw %d deploy_ended rows, want %d", seenGQL, len(cases))
	}

	for deployID, tc := range byDeploy {
		eventID := eventIDByDeploy[deployID]
		gqlOne := gql(t, h, fmt.Sprintf(`{serviceEvent(id:%q){id type details{deployId cancelReason reasonCode}}}`, eventID))
		row := gqlOne["serviceEvent"].(map[string]any)
		details := row["details"].(map[string]any)
		if got := details["reasonCode"]; got != tc.wantCode {
			t.Errorf("GraphQL serviceEvent (%s): reasonCode = %q, want %q", tc.name, got, tc.wantCode)
		}
		if got := details["cancelReason"]; got != tc.reason {
			t.Errorf("GraphQL serviceEvent (%s): cancelReason = %q, want %q", tc.name, got, tc.reason)
		}
	}

	// 4. MCP list_events, list_service_events, and get_service_event
	mcpPage, _ := callRenderEvents(t, cs, map[string]any{
		"serviceId": "web", "eventTypes": []string{events.TypeDeployEnded}, "startTime": start, "limit": 100,
	})
	seenMCP := 0
	for _, ev := range mcpPage {
		deployID, _ := ev.Details["deployId"].(string)
		tc, ok := byDeploy[deployID]
		if !ok {
			continue
		}
		seenMCP++
		checkWire(t, "MCP list_events", ev, tc)
	}
	if seenMCP != len(cases) {
		t.Fatalf("MCP list_events saw %d deploy_ended rows, want %d", seenMCP, len(cases))
	}

	legacyMCP := callListServiceEvents(t, srv, map[string]any{
		"serviceId": "web", "type": events.TypeDeployEnded, "startTime": start, "limit": 100,
	})
	seenLegacy := 0
	for _, item := range legacyMCP {
		deployID, _ := item.Event.Details["deployId"].(string)
		tc, ok := byDeploy[deployID]
		if !ok {
			continue
		}
		seenLegacy++
		checkWire(t, "MCP list_service_events", item.Event, tc)
	}
	if seenLegacy != len(cases) {
		t.Fatalf("MCP list_service_events saw %d deploy_ended rows, want %d", seenLegacy, len(cases))
	}

	for deployID, tc := range byDeploy {
		eventID := eventIDByDeploy[deployID]
		checkWire(t, "MCP get_service_event", callGetServiceEvent(t, srv, eventID), tc)
	}
}
