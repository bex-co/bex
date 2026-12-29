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
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestFirstDeployReadsManualAndNamesNoOne pins w37/070: Render's first deploy
// of a service created through its API reads `trigger: manual` on the deploy,
// and its deploy_started and build_started send `firstBuild: true` with no
// `user` on list-events and retrieve-event, while its later deploys name the
// API key's owner (read live 2026-12-27, docs/render-artifacts/service-events.md).
// bex's REST deploy reads and MCP's get_deploy and list_deploys read manual,
// and none of the first deploy's events names its creator, as `user` or as
// triggeredByUser, on REST's two reads, MCP's list_events and
// get_service_event or GraphQL's serviceEvents, which the dashboard's events
// feed reads. The API deploy beside it still names its caller everywhere.
func TestFirstDeployReadsManualAndNamesNoOne(t *testing.T) {
	at := time.Date(2026, 12, 27, 9, 18, 0, 0, time.UTC)
	const first, later, creator = "dep-first000000000000000", "dep-later000000000000000", "user-x"
	deploys := []store.Deploy{
		{ID: later, AppID: "srv-1", Trigger: store.TriggerAPI, TriggeredBy: creator, Status: store.DeployLive, Image: "web:v1", CreatedAt: at.Add(-time.Minute)},
		{ID: first, AppID: "srv-1", Trigger: store.TriggerCreate, TriggeredBy: creator, Status: store.DeployDeactivated, Image: "web:v1", CreatedAt: at.Add(-10 * time.Minute)},
	}
	started := func(dep, trigger string, at time.Time) store.ServiceEventRow {
		return store.ServiceEventRow{Key: dep + ":started", At: at, Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted,
			DeployID: dep, Trigger: trigger, Caller: creator}
	}
	built := func(dep, trigger string, at time.Time) store.ServiceEventRow {
		return store.ServiceEventRow{Key: "fact:deploy:" + dep + ":build_started", At: at, Source: store.EventSourceFact,
			FactType: string(store.EventFactBuildStarted), DeployID: dep, Trigger: trigger, Caller: creator}
	}
	// Newest first, as the lists answer.
	rows := []store.ServiceEventRow{
		built(later, store.TriggerAPI, at.Add(-50*time.Second)),
		started(later, store.TriggerAPI, at.Add(-time.Minute)),
		{Key: first + ":ended", At: at.Add(-8 * time.Minute), Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: first, Trigger: store.TriggerCreate, Status: store.DeployLive, Caller: creator},
		built(first, store.TriggerCreate, at.Add(-9*time.Minute)),
		started(first, store.TriggerCreate, at.Add(-10*time.Minute)),
	}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{
		EventStore:  &fakeEventStore{rows: rows},
		DeployStore: &conformDeployStore{byApp: map[string][]store.Deploy{"srv-1": deploys}},
		Identities:  metadataIdentities{},
	})

	// The deploy reads: REST's two and MCP's two.
	wantTrigger := map[string]string{first: "manual", later: "api"}
	res := do(t, h, "GET", "/v1/services/web/deploys", testToken, "")
	var restList []struct {
		Deploy struct{ ID, Trigger string } `json:"deploy"`
	}
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &restList) != nil || len(restList) != len(deploys) {
		t.Fatalf("REST list-deploys: %d %s", res.Code, res.Body.String())
	}
	for _, item := range restList {
		if item.Deploy.Trigger != wantTrigger[item.Deploy.ID] {
			t.Errorf("REST list-deploys %s trigger = %q, want %q", item.Deploy.ID, item.Deploy.Trigger, wantTrigger[item.Deploy.ID])
		}
	}
	var restOne struct{ ID, Trigger string }
	if res := do(t, h, "GET", "/v1/services/web/deploys/"+first, testToken, ""); res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &restOne) != nil || restOne.Trigger != "manual" {
		t.Errorf("REST retrieve-deploy %s = %d %s, want trigger manual", first, res.Code, res.Body.String())
	}
	cs := mcpSessionAs(t, srv, creator)
	listed, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_deploys", Arguments: map[string]any{"serviceId": "web"}})
	if err != nil || listed.IsError {
		t.Fatalf("MCP list_deploys = %+v, %v", listed, err)
	}
	var mcpList []struct{ ID, Trigger string }
	rendertest.DecodeMCPListWithCursor(t, listed, &mcpList)
	if len(mcpList) != len(deploys) {
		t.Fatalf("MCP list_deploys = %+v, want %d deploys", mcpList, len(deploys))
	}
	for _, d := range mcpList {
		if d.Trigger != wantTrigger[d.ID] {
			t.Errorf("MCP list_deploys %s trigger = %q, want %q", d.ID, d.Trigger, wantTrigger[d.ID])
		}
	}
	if got := callTool[struct{ ID, Trigger string }](t, cs, "get_deploy", map[string]any{"serviceId": "web", "deployId": first}); got.Trigger != "manual" {
		t.Errorf("MCP get_deploy %s trigger = %q, want manual", first, got.Trigger)
	}

	// The events: REST's two reads and MCP's two tools.
	named := map[string]any{"id": creator, "email": creator + "@example.com"}
	check := func(label string, ev wireEvent) {
		t.Helper()
		dep, _ := ev.Details["deployId"].(string)
		if dep == first {
			if who, ok := ev.Details["triggeredByUser"]; ok {
				t.Errorf("%s first deploy's %s triggeredByUser = %v, want none", label, ev.Type, who)
			}
		}
		if ev.Type == events.TypeDeployEnded {
			return
		}
		trigger, ok := ev.Details["trigger"].(map[string]any)
		if !ok {
			t.Fatalf("%s %s %s details = %v, want a trigger", label, dep, ev.Type, ev.Details)
		}
		user, hasUser := trigger["user"]
		switch dep {
		case first:
			if trigger["firstBuild"] != true || hasUser {
				t.Errorf("%s first deploy's %s trigger = %v, want firstBuild true and no user", label, ev.Type, trigger)
			}
		case later:
			if trigger["firstBuild"] != false || !reflect.DeepEqual(user, named) {
				t.Errorf("%s API deploy's %s trigger = %v, want firstBuild false and user %v", label, ev.Type, trigger, named)
			}
		}
	}
	const types = "deploy_started,build_started,deploy_ended"
	const since = "2026-12-27T00:00:00Z"
	res = do(t, h, "GET", "/v1/services/web/events?type="+types+"&startTime="+since, testToken, "")
	var list []restEvent
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &list) != nil || len(list) != len(rows) {
		t.Fatalf("REST list-events: %d %s", res.Code, res.Body.String())
	}
	mcpEvents := callListEvents(t, srv, map[string]any{"serviceId": "web", "startTime": since})
	if len(mcpEvents) != len(rows) {
		t.Fatalf("MCP list_events = %d events, want %d", len(mcpEvents), len(rows))
	}
	for i, item := range list {
		check("REST list-events", item.Event)
		one := do(t, h, "GET", "/v1/events/"+item.Event.ID, testToken, "")
		var got wireEvent
		if one.Code != http.StatusOK || json.Unmarshal(one.Body.Bytes(), &got) != nil {
			t.Fatalf("REST retrieve-event[%d]: %d %s", i, one.Code, one.Body.String())
		}
		check("REST retrieve-event", got)
		check("MCP list_events", mcpEvents[i])
		check("MCP get_service_event", callGetServiceEvent(t, srv, item.Event.ID))
	}

	// GraphQL: the trigger's user and triggeredByUser the dashboard's events
	// feed names a row's actor from.
	gqlData := gql(t, h, `{ serviceEvents(serviceId: "web", startTime: "`+since+`") { type details { deployId triggeredByUser trigger { firstBuild user { id } } } } }`)
	gqlList, ok := gqlData["serviceEvents"].([]any)
	if !ok || len(gqlList) != len(rows) {
		t.Fatalf("GraphQL serviceEvents = %v", gqlData["serviceEvents"])
	}
	for i, item := range gqlList {
		ev := item.(map[string]any)
		d, _ := ev["details"].(map[string]any)
		trigger, _ := d["trigger"].(map[string]any)
		switch d["deployId"] {
		case first:
			if d["triggeredByUser"] != "" || (trigger != nil && trigger["user"] != nil) {
				t.Errorf("GraphQL[%d] first deploy's %v = %v, want no triggeredByUser and no trigger user", i, ev["type"], d)
			}
		case later:
			// build_started is a fact, which names its deploy's opener in
			// its trigger alone.
			if (ev["type"] == events.TypeDeployStarted && d["triggeredByUser"] == "") || !reflect.DeepEqual(trigger["user"], map[string]any{"id": creator}) {
				t.Errorf("GraphQL[%d] API deploy's %v = %v, want its caller named", i, ev["type"], d)
			}
		}
	}
}
