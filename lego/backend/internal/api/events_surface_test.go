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
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/webhooks"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// events_surface_test.go is w3/m7's t005/t007: the three adapters over one
// events.Service.List must return the SAME events (ids, types, timestamps,
// details, cursors), and no env-var value may appear on any of them.

// plantedSecret is written into the fixture wherever a value COULD leak if the
// feed ever re-joined a verb's arguments — the audit row's caller, its verb, the
// deploy image. Every surface's raw bytes are then grepped for it. It is not a
// tautology: the fixture's env-var write (secrets.SetEnvVar) is exactly the verb
// whose value this asserts can never surface.
const plantedSecret = "s3cr3t-postgres-password"

// fakeEventStore returns canned composed rows — all three sources' shapes.
type fakeEventStore struct {
	rows              []store.ServiceEventRow
	lookups           map[string]store.ServiceEventLookup
	gotFil            store.ServiceEventFilter
	gotApp            string
	gotEventWorkspace string
}

func (f *fakeEventStore) ListServiceEvents(_ context.Context, appID, _ string, fil store.ServiceEventFilter) ([]store.ServiceEventRow, error) {
	f.gotApp, f.gotFil = appID, fil
	out := f.rows
	// No row is at or after a start that follows the end.
	if !fil.Since.IsZero() && !fil.Until.IsZero() && fil.Since.After(fil.Until) {
		return nil, nil
	}
	if fil.Limit > 0 && len(out) > fil.Limit {
		out = out[:fil.Limit]
	}
	return out, nil
}

// ServiceEventWorkspaces records no routing: these surface tests name the
// workspace or use the caller's default.
func (f *fakeEventStore) ServiceEventWorkspaces(context.Context, string) ([]string, error) {
	return nil, nil
}

// ListDatabaseEvents lists no database's events: this store serves services.
func (*fakeEventStore) ListDatabaseEvents(context.Context, string, string, store.DatabaseEventFilter) ([]store.ServiceEventLookup, error) {
	return nil, nil
}

func (f *fakeEventStore) GetServiceEvent(_ context.Context, workspaceID, eventID string) (store.ServiceEventLookup, error) {
	f.gotEventWorkspace = workspaceID
	if lookup, ok := f.lookups[workspaceID+"\x00"+eventID]; ok {
		return lookup, nil
	}
	for _, row := range f.rows {
		if ids.Derive(ids.Event, row.Key) == eventID && workspaceID == core.DefaultTenant {
			return store.ServiceEventLookup{Event: row, ServiceID: "srv-1"}, nil
		}
	}
	return store.ServiceEventLookup{}, store.ErrNotFound
}

func eventFixture(at time.Time) *fakeEventStore {
	from, to := int32(1), int32(3)
	return &fakeEventStore{rows: []store.ServiceEventRow{
		// An env-var write — the redaction case. The caller is a subject, never a value.
		{Key: "aud-3:", At: at, Source: store.EventSourceAudit, Verb: "secrets.SetEnvVar", Caller: "user-x"},
		{Key: "aud-2:", At: at.Add(-time.Minute), Source: store.EventSourceAudit, Verb: "apps.Suspend", Caller: "user-x"},
		{Key: "dep-1:ended", At: at.Add(-2 * time.Minute), Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-1", Trigger: store.TriggerAPI, Status: store.DeployLive},
		{Key: "dep-1:started", At: at.Add(-3 * time.Minute), Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted, DeployID: "dep-1", Trigger: store.TriggerAPI},
		{Key: "fact:autoscaling-1", At: at.Add(-4 * time.Minute), Source: store.EventSourceFact, FactType: string(store.EventFactAutoscalingStarted), FromCount: &from, ToCount: &to},
	}}
}

// eventsApp is a store-managed App (the app-id label the reconciler stamps).
func eventsApp() *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: "web", Namespace: "default",
			Labels: map[string]string{store.LabelAppID: "srv-1", core.LabelTenant: "tea-a"},
		},
		Spec: appv1alpha1.AppSpec{Image: "web:v1"},
	}
}

type wireEvent struct {
	ID        string         `json:"id"`
	Timestamp string         `json:"timestamp"`
	ServiceID string         `json:"serviceId"`
	Type      string         `json:"type"`
	Details   map[string]any `json:"details"`
}

type restEvent struct {
	Event  wireEvent `json:"event"`
	Cursor string    `json:"cursor"`
}

func TestEventSurfaceParity(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	fixture := eventFixture(at)
	fixture.rows[3].Trigger = store.TriggerSettingsChange
	fixture.rows[3].UpdatedProperty = "Build Command"
	h, srv := serverWith(t, base, Deps{EventStore: fixture})

	// --- REST: Render's bare array of {event, cursor} -------------------------
	res := do(t, h, "GET", "/v1/services/web/events?startTime=2026-07-01T00:00:00Z&includeBexEvents=true", testToken, "")
	if res.Code != 200 {
		t.Fatalf("REST events: %d %s", res.Code, res.Body.String())
	}
	raw := res.Body.String()
	var rest []restEvent
	if err := json.Unmarshal([]byte(raw), &rest); err != nil {
		t.Fatalf("decode REST (want a BARE ARRAY, Render's envelope for this endpoint): %v — %s", err, raw)
	}
	if len(rest) != 5 {
		t.Fatalf("REST events = %d, want 5", len(rest))
	}

	// Composition: each source row became the right event type, newest first.
	wantTypes := []string{events.TypeEnvVarsChanged, events.TypeSuspenderAdded, events.TypeDeployEnded, events.TypeDeployStarted, events.TypeAutoscalingStarted}
	for i, want := range wantTypes {
		if rest[i].Event.Type != want {
			t.Errorf("event %d type = %q, want %q", i, rest[i].Event.Type, want)
		}
		// Listed by name, an event still names the service by its id, as
		// GET /v1/events/{id} does (w8/380).
		if rest[i].Event.ServiceID != "srv-1" {
			t.Errorf("event %d serviceId = %q, want srv-1", i, rest[i].Event.ServiceID)
		}
		// Render marks id/timestamp/serviceId/type/details required — all five present.
		if rest[i].Event.ID == "" || rest[i].Event.Timestamp == "" || rest[i].Event.Details == nil || rest[i].Cursor == "" {
			t.Errorf("event %d missing a required field: %+v", i, rest[i])
		}
		if !strings.HasPrefix(rest[i].Event.ID, "evt-") {
			t.Errorf("event %d id = %q, want Render's evt- prefix", i, rest[i].Event.ID)
		}
	}
	// Ids are DERIVED, not minted: the same source row yields the same id on a
	// second read (a client pages and dedupes on it).
	again := do(t, h, "GET", "/v1/services/web/events?startTime=2026-07-01T00:00:00Z&includeBexEvents=true", testToken, "")
	var rest2 []restEvent
	if err := json.Unmarshal(again.Body.Bytes(), &rest2); err != nil {
		t.Fatal(err)
	}
	for i := range rest {
		if rest[i].Event.ID != rest2[i].Event.ID || rest[i].Cursor != rest2[i].Cursor {
			t.Errorf("event %d id/cursor not stable across reads: %s/%s then %s/%s",
				i, rest[i].Event.ID, rest[i].Cursor, rest2[i].Event.ID, rest2[i].Cursor)
		}
	}
	// Per-type details: deploy_ended carries Render's deployStatus, deploy_started
	// its trigger object, suspender_added its actor.
	if got := rest[2].Event.Details["deployStatus"]; got != "succeeded" {
		t.Errorf("deploy_ended deployStatus = %v, want succeeded", got)
	}
	trigger, ok := rest[3].Event.Details["trigger"].(map[string]any)
	if !ok || trigger["manual"] != false || trigger["firstBuild"] != false ||
		trigger["envUpdated"] != false || trigger["updatedProperty"] != "Build Command" {
		t.Errorf("deploy_started trigger = %v, want Build Command in updatedProperty only", rest[3].Event.Details["trigger"])
	}
	// w4/391: actor is the suspender kind and the human rides in
	// suspendedByUser {id, email}.
	if got := rest[1].Event.Details["actor"]; got != "user" {
		t.Errorf("suspender_added actor = %v, want the kind \"user\"", got)
	}
	if user, ok := rest[1].Event.Details["suspendedByUser"].(map[string]any); !ok || user["id"] != "user-x" {
		t.Errorf("suspender_added suspendedByUser = %v, want id user-x", rest[1].Event.Details["suspendedByUser"])
	}
	// An env-var change says WHAT changed and WHO, and carries no payload at all.
	if len(rest[0].Event.Details) != 0 {
		t.Errorf("env_vars_changed details = %v, want {} (no key, no value)", rest[0].Event.Details)
	}
	if rest[4].Event.Details["fromInstances"] != float64(1) || rest[4].Event.Details["toInstances"] != float64(3) {
		t.Errorf("autoscaling details = %v, want fromInstances=1 toInstances=3", rest[4].Event.Details)
	}
	if _, wrong := rest[4].Event.Details["from"]; wrong {
		t.Errorf("autoscaling details used manual-scale field names: %v", rest[4].Event.Details)
	}

	// --- GraphQL: the same events -------------------------------------------
	gqlData := gql(t, h, `{ serviceEvents(serviceId: "web", startTime: "2026-07-01T00:00:00Z") { id type serviceId timestamp cursor details { deployId deployStatus actor fromInstances toInstances fromCount toCount trigger { manual firstBuild envUpdated updatedProperty } } } }`)
	gqlList, ok := gqlData["serviceEvents"].([]any)
	if !ok || len(gqlList) != 5 {
		t.Fatalf("GraphQL serviceEvents = %v, want 5 events", gqlData["serviceEvents"])
	}
	gqlDetail := gqlList[3].(map[string]any)["details"].(map[string]any)
	if got, ok := gqlDetail["trigger"].(map[string]any); !ok || got["updatedProperty"] != trigger["updatedProperty"] {
		t.Errorf("GraphQL trigger = %v, want updatedProperty %v", got, trigger["updatedProperty"])
	}
	gqlAutoscaling := gqlList[4].(map[string]any)["details"].(map[string]any)
	if gqlAutoscaling["fromInstances"] != float64(1) || gqlAutoscaling["toInstances"] != float64(3) {
		t.Errorf("GraphQL autoscaling details fromInstances/toInstances = %v", gqlAutoscaling)
	}
	if gqlAutoscaling["fromCount"] != float64(1) || gqlAutoscaling["toCount"] != float64(3) {
		t.Errorf("GraphQL autoscaling details legacy fromCount/toCount = %v", gqlAutoscaling)
	}
	for i, r := range rest {
		g := gqlList[i].(map[string]any)
		if r.Event.ID != g["id"] || r.Event.Type != g["type"] ||
			r.Event.Timestamp != g["timestamp"] || r.Event.ServiceID != g["serviceId"] || innerCursor(r.Cursor) != g["cursor"] {
			t.Errorf("event %d diverges REST vs GraphQL: %+v vs %+v", i, r.Event, g)
		}
	}

	// --- MCP: the same events ------------------------------------------------
	mcpEvents := callListServiceEvents(t, srv, map[string]any{"serviceId": "web", "startTime": "2026-07-01T00:00:00Z"})
	if len(mcpEvents) != 5 {
		t.Fatalf("MCP list_service_events = %d events, want 5", len(mcpEvents))
	}
	if got, ok := mcpEvents[3].Event.Details["trigger"].(map[string]any); !ok || got["updatedProperty"] != trigger["updatedProperty"] {
		t.Errorf("MCP trigger = %v, want updatedProperty %v", got, trigger["updatedProperty"])
	}
	for i, r := range rest {
		if m := mcpEvents[i]; r.Event.ID != m.Event.ID || r.Event.Type != m.Event.Type ||
			r.Event.Timestamp != m.Event.Timestamp || innerCursor(r.Cursor) != m.Cursor {
			t.Errorf("event %d diverges REST vs MCP: %+v vs %+v", i, r.Event, m.Event)
		}
	}
}

func TestGetEventSurfaceParity(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	fake := eventFixture(at)
	postgresID := ids.Derive(ids.Event, "aud-postgres-created:")
	fake.lookups = map[string]store.ServiceEventLookup{
		core.DefaultTenant + "\x00" + postgresID: {
			Event:     store.ServiceEventRow{Key: "aud-postgres-created:", At: at.Add(-time.Hour), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresCreated, Caller: "user-x"},
			ServiceID: "dpg-1",
		},
	}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake, Identities: metadataIdentities{}})

	tests := []struct {
		name          string
		id            string
		wantType      string
		wantServiceID string
	}{
		{name: "service deploy", id: ids.Derive(ids.Event, "dep-1:"+store.EventPhaseStarted), wantType: events.TypeDeployStarted, wantServiceID: "srv-1"},
		{name: "typed lifecycle fact", id: ids.Derive(ids.Event, "fact:autoscaling-1"), wantType: events.TypeAutoscalingStarted, wantServiceID: "srv-1"},
		{name: "Postgres audit event", id: postgresID, wantType: events.TypePostgresCreated, wantServiceID: "dpg-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := do(t, h, "GET", "/v1/events/"+tt.id, testToken, "")
			if res.Code != http.StatusOK {
				t.Fatalf("REST get event: %d %s", res.Code, res.Body.String())
			}
			var rest wireEvent
			if err := json.Unmarshal(res.Body.Bytes(), &rest); err != nil {
				t.Fatalf("decode REST event: %v", err)
			}
			if rest.ID != tt.id || rest.Type != tt.wantType || rest.ServiceID != tt.wantServiceID || rest.Timestamp == "" || rest.Details == nil {
				t.Errorf("REST event = %+v, want id=%s type=%s serviceId=%s", rest, tt.id, tt.wantType, tt.wantServiceID)
			}

			query := fmt.Sprintf(`{ serviceEvent(id: %q) { id type serviceId timestamp details { deployId trigger { manual } } } }`, tt.id)
			gqlEvent, ok := gql(t, h, query)["serviceEvent"].(map[string]any)
			if !ok {
				t.Fatalf("GraphQL serviceEvent did not return an object")
			}
			if gqlEvent["id"] != rest.ID || gqlEvent["type"] != rest.Type || gqlEvent["serviceId"] != rest.ServiceID || gqlEvent["timestamp"] != rest.Timestamp {
				t.Errorf("GraphQL event diverges from REST: %v vs %+v", gqlEvent, rest)
			}

			mcpEvent := callGetServiceEvent(t, srv, tt.id)
			if mcpEvent.ID != rest.ID || mcpEvent.Type != rest.Type || mcpEvent.ServiceID != rest.ServiceID || mcpEvent.Timestamp != rest.Timestamp {
				t.Errorf("MCP event diverges from REST: %+v vs %+v", mcpEvent, rest)
			}
		})
	}

	if fake.gotEventWorkspace != core.DefaultTenant {
		t.Errorf("single-event store lookup workspace = %q, want %q", fake.gotEventWorkspace, core.DefaultTenant)
	}
}

func TestGetEventHonorsNamedWorkspace(t *testing.T) {
	at := time.Date(2026, 8, 17, 12, 0, 0, 0, time.UTC)
	eventID := ids.Derive(ids.Event, "aud-named-workspace:")
	fake := &fakeEventStore{lookups: map[string]store.ServiceEventLookup{
		"tea-b\x00" + eventID: {
			Event: store.ServiceEventRow{
				Key: "aud-named-workspace:", At: at, Source: store.EventSourceAudit,
				Verb: core.AuditVerbPostgresCreated, Caller: "user-x",
			},
			ServiceID: "dpg-bravo",
		},
	}}
	base := &core.Base{
		Client: fakeClient(eventsApp()), Namespace: "default",
		Authz: &fakeChecker{allow: true}, Workspace: twoWorkspaceResolver{},
	}
	h, _ := serverWith(t, base, Deps{EventStore: fake, Identities: metadataIdentities{}})

	res := do(t, h, http.MethodGet, "/v1/events/"+eventID+"?ownerId=tea-b", testToken, "")
	if res.Code != http.StatusOK {
		t.Fatalf("named-workspace event: %d %s", res.Code, res.Body.String())
	}
	// w4/m379: postgres_created names its creator as Render's {id, email}.
	if want := `"details":{"user":{"id":"user-x","email":"user-x@example.com"}}`; !strings.Contains(res.Body.String(), want) {
		t.Errorf("postgres_created = %s, want %s", res.Body.String(), want)
	}
	if fake.gotEventWorkspace != "tea-b" {
		t.Fatalf("event lookup workspace = %q, want tea-b", fake.gotEventWorkspace)
	}

	// GraphQL's serviceEvent took only an id until w4/128, so the same
	// hydration — the one a webhook subscriber performs on a delivered
	// data.id — resolved the caller's default workspace and answered
	// EVENT_NOT_FOUND for an event owned by tea-b.
	fake.gotEventWorkspace = ""
	query := fmt.Sprintf(`{ serviceEvent(id: %q, ownerId: "tea-b") { id serviceId } }`, eventID)
	gqlEvent, ok := gql(t, h, query)["serviceEvent"].(map[string]any)
	if !ok {
		t.Fatalf("GraphQL serviceEvent(ownerId:) did not return an object")
	}
	if gqlEvent["id"] != eventID || gqlEvent["serviceId"] != "dpg-bravo" {
		t.Errorf("GraphQL named-workspace event = %v, want id=%s serviceId=dpg-bravo", gqlEvent, eventID)
	}
	if fake.gotEventWorkspace != "tea-b" {
		t.Errorf("GraphQL event lookup workspace = %q, want tea-b", fake.gotEventWorkspace)
	}
}

// TestLifecycleFactStatusAcrossSurfaces proves a deploy-lifecycle fact's status
// (w7/m66: build_ended / pre_deploy_ended / job_run_ended) surfaces identically
// on all three adapters as details.status.
func TestLifecycleFactStatusAcrossSurfaces(t *testing.T) {
	at := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	fake := &fakeEventStore{rows: []store.ServiceEventRow{{
		Key: "fact:deploy:dep-0123456789abcdefghij:build_ended", At: at, Source: store.EventSourceFact,
		FactType: string(store.EventFactBuildEnded), FactStatus: "failed", DeployID: "dep-0123456789abcdefghij",
	}}}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})

	res := do(t, h, "GET", "/v1/services/web/events?startTime=2026-07-01T00:00:00Z", testToken, "")
	var rest []restEvent
	if err := json.Unmarshal(res.Body.Bytes(), &rest); err != nil || len(rest) != 1 {
		t.Fatalf("REST events = %s (err %v)", res.Body.String(), err)
	}
	// REST and MCP speak Render's buildStatus, with Render's integer status
	// beside it (3, a failed build, w37/m890) and never the string; GraphQL
	// keeps its own status field.
	if d := rest[0].Event.Details; rest[0].Event.Type != events.TypeBuildEnded || d["buildStatus"] != "failed" || d["status"] != float64(3) {
		t.Errorf("REST build_ended details = %+v, want type=build_ended buildStatus=failed and status 3", rest[0].Event)
	}

	gqlData := gql(t, h, `{ serviceEvents(serviceId: "web", startTime: "2026-07-01T00:00:00Z") { type details { status } } }`)
	gqlList, ok := gqlData["serviceEvents"].([]any)
	if !ok || len(gqlList) != 1 {
		t.Fatalf("GraphQL serviceEvents = %v", gqlData["serviceEvents"])
	}
	if g := gqlList[0].(map[string]any)["details"].(map[string]any); g["status"] != "failed" {
		t.Errorf("GraphQL status = %v, want failed", g["status"])
	}

	mcpEvents := callListServiceEvents(t, srv, map[string]any{"serviceId": "web", "startTime": "2026-07-01T00:00:00Z"})
	if len(mcpEvents) != 1 || mcpEvents[0].Event.Details["buildStatus"] != "failed" || mcpEvents[0].Event.Details["status"] != float64(3) {
		t.Errorf("MCP build_ended details = %+v, want buildStatus=failed and status 3", mcpEvents)
	}
}

// TestTerminalEventStatusReadsAsRendersOnBothReads pins w37/m890: Render's
// build_ended, deploy_ended and pre_deploy_ended carry a deprecated integer
// status beside the named outcome, numbered per type, and the same on
// list-events and retrieve-event (read live 2026-12-26,
// docs/render-artifacts/service-events.md). bex sends that value for each
// recorded outcome on REST's two reads and MCP's two tools; every deploy
// failure kind reads as Render's one failed value, and a deactivated deploy as
// the success it was. serverWith checks each response against the pinned
// members, which require status, so a row that lost it fails there too.
func TestTerminalEventStatusReadsAsRendersOnBothReads(t *testing.T) {
	baseAt := time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC)
	exit1 := int32(1)
	cases := []struct {
		row        store.ServiceEventRow
		wantType   string
		wantNamed  string // buildStatus, deployStatus or preDeployStatus
		wantStatus float64
	}{
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: string(store.EventFactBuildEnded), FactStatus: store.EventStatusSucceeded}, wantType: events.TypeBuildEnded, wantNamed: "succeeded", wantStatus: 2},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: string(store.EventFactBuildEnded), FactStatus: store.EventStatusFailed, FactExitCode: &exit1}, wantType: events.TypeBuildEnded, wantNamed: "failed", wantStatus: 3},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: string(store.EventFactBuildEnded), FactStatus: store.EventStatusCanceled}, wantType: events.TypeBuildEnded, wantNamed: "canceled", wantStatus: 4},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: string(store.EventFactPreDeployEnded), FactStatus: store.EventStatusSucceeded}, wantType: events.TypePreDeployEnded, wantNamed: "succeeded", wantStatus: 1},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: string(store.EventFactPreDeployEnded), FactStatus: store.EventStatusFailed, PreDeployEnd: store.DeployEnd{ExitCode: &exit1}}, wantType: events.TypePreDeployEnded, wantNamed: "failed", wantStatus: 2},
		{row: store.ServiceEventRow{Source: store.EventSourceFact, FactType: string(store.EventFactPreDeployEnded), FactStatus: store.EventStatusCanceled}, wantType: events.TypePreDeployEnded, wantNamed: "canceled", wantStatus: 3},
		{row: store.ServiceEventRow{Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, Status: store.DeployLive}, wantType: events.TypeDeployEnded, wantNamed: "succeeded", wantStatus: 2},
		{row: store.ServiceEventRow{Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, Status: store.DeployDeactivated}, wantType: events.TypeDeployEnded, wantNamed: "succeeded", wantStatus: 2},
		{row: store.ServiceEventRow{Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, Status: store.DeployBuildFailed, End: store.DeployEnd{ExitCode: &exit1}}, wantType: events.TypeDeployEnded, wantNamed: "failed", wantStatus: 4},
		{row: store.ServiceEventRow{Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, Status: store.DeployPreDeployFailed, PreDeployStatus: store.PreDeployFailed, PreDeployEnd: store.DeployEnd{ExitCode: &exit1}}, wantType: events.TypeDeployEnded, wantNamed: "failed", wantStatus: 4},
		{row: store.ServiceEventRow{Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, Status: store.DeployUpdateFailed, End: store.DeployEnd{ExitCode: &exit1}}, wantType: events.TypeDeployEnded, wantNamed: "failed", wantStatus: 4},
		{row: store.ServiceEventRow{Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, Status: store.DeployCanceled}, wantType: events.TypeDeployEnded, wantNamed: "canceled", wantStatus: 5},
	}
	namedKey := map[string]string{events.TypeBuildEnded: "buildStatus", events.TypeDeployEnded: "deployStatus", events.TypePreDeployEnded: "preDeployStatus"}
	rows := make([]store.ServiceEventRow, 0, len(cases))
	for i, tc := range cases {
		row := tc.row
		// Newest first, as the list answers, and one deploy per row.
		row.DeployID = fmt.Sprintf("dep-%020d", i+1)
		row.Key, row.At = fmt.Sprintf("%s:%s:%d", row.Source, tc.wantType, i), baseAt.Add(-time.Duration(i)*time.Minute)
		rows = append(rows, row)
	}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: &fakeEventStore{rows: rows}})

	check := func(label string, i int, ev wireEvent) {
		t.Helper()
		tc := cases[i]
		if ev.Type != tc.wantType || ev.Details[namedKey[tc.wantType]] != tc.wantNamed || ev.Details["status"] != tc.wantStatus {
			t.Errorf("%s[%d] = %s %v, want %s %s=%s status=%v", label, i, ev.Type, ev.Details, tc.wantType, namedKey[tc.wantType], tc.wantNamed, tc.wantStatus)
		}
	}
	const types = "build_ended,deploy_ended,pre_deploy_ended"
	res := do(t, h, "GET", "/v1/services/web/events?type="+types+"&startTime=2026-12-25T00:00:00Z", testToken, "")
	var list []restEvent
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &list) != nil || len(list) != len(cases) {
		t.Fatalf("REST list-events: %d %s", res.Code, res.Body.String())
	}
	mcpList := callListServiceEvents(t, srv, map[string]any{"serviceId": "web", "type": types, "startTime": "2026-12-25T00:00:00Z"})
	if len(mcpList) != len(cases) {
		t.Fatalf("MCP list_service_events = %d events, want %d", len(mcpList), len(cases))
	}
	for i, item := range list {
		check("REST list-events", i, item.Event)
		one := do(t, h, "GET", "/v1/events/"+item.Event.ID, testToken, "")
		var got wireEvent
		if one.Code != http.StatusOK || json.Unmarshal(one.Body.Bytes(), &got) != nil {
			t.Fatalf("REST retrieve-event[%d]: %d %s", i, one.Code, one.Body.String())
		}
		check("REST retrieve-event", i, got)
		check("MCP list_service_events", i, mcpList[i].Event)
		check("MCP get_service_event", i, callGetServiceEvent(t, srv, item.Event.ID))
	}
}

// TestPreDeployEventsNameTheirRunAsRendersOnBothReads pins w37/057: Render's
// pre_deploy_started names its deploy and a dce- run of its own, and its
// pre_deploy_ended names neither, sending deployId and
// deployCommandExecutionId as "" whatever the outcome, the same on
// list-events and retrieve-event (read live 2026-12-26,
// docs/render-artifacts/service-events.md). bex sends that on REST's two
// reads and MCP's list_events, list_service_events and get_service_event, its
// run id the deploy's re-kinded. GraphQL's deployId keeps the deploy the
// dashboard links to, and its deployCommandExecutionId reads as REST's.
// serverWith checks each REST answer against the pinned members, which
// require both keys.
func TestPreDeployEventsNameTheirRunAsRendersOnBothReads(t *testing.T) {
	baseAt := time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC)
	exit1 := int32(1)
	type want struct{ typ, deployID, execID, gqlDeployID string }
	var rows []store.ServiceEventRow
	var wants []want
	for i, ended := range []store.ServiceEventRow{
		{FactStatus: store.EventStatusSucceeded},
		{FactStatus: store.EventStatusFailed, PreDeployEnd: store.DeployEnd{ExitCode: &exit1}},
		{FactStatus: store.EventStatusCanceled},
	} {
		dep := ids.New(ids.Deploy)
		dce := "dce-" + strings.TrimPrefix(dep, "dep-")
		// Newest first, as the lists answer: each run's end above its start.
		at := baseAt.Add(-time.Duration(2*i) * time.Minute)
		ended.Key, ended.At, ended.Source = "fact:deploy:"+dep+":pre_deploy_ended", at, store.EventSourceFact
		ended.FactType, ended.DeployID = events.TypePreDeployEnded, dep
		started := store.ServiceEventRow{Key: "fact:deploy:" + dep + ":pre_deploy_started", At: at.Add(-time.Minute), Source: store.EventSourceFact,
			FactType: events.TypePreDeployStarted, DeployID: dep}
		rows = append(rows, ended, started)
		wants = append(wants, want{events.TypePreDeployEnded, "", "", dep}, want{events.TypePreDeployStarted, dep, dce, dep})
	}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: &fakeEventStore{rows: rows}})

	check := func(label string, i int, ev wireEvent) {
		t.Helper()
		w := wants[i]
		if ev.Type != w.typ {
			t.Errorf("%s[%d] type = %s, want %s", label, i, ev.Type, w.typ)
		}
		for key, value := range map[string]string{"deployId": w.deployID, "deployCommandExecutionId": w.execID} {
			if got, ok := ev.Details[key]; !ok || got != value {
				t.Errorf("%s[%d] %s details.%s = %v (present %v), want %q", label, i, ev.Type, key, got, ok, value)
			}
		}
	}
	const types = "pre_deploy_started,pre_deploy_ended"
	const since = "2026-12-25T00:00:00Z"
	res := do(t, h, "GET", "/v1/services/web/events?type="+types+"&startTime="+since, testToken, "")
	var list []restEvent
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &list) != nil || len(list) != len(wants) {
		t.Fatalf("REST list-events: %d %s", res.Code, res.Body.String())
	}
	cs := mcpSessionAs(t, srv, "user-x")
	mcpList, _ := callRenderEvents(t, cs, map[string]any{"serviceId": "web", "eventTypes": strings.Split(types, ","), "startTime": since})
	mcpAlias := callListServiceEvents(t, srv, map[string]any{"serviceId": "web", "type": types, "startTime": since})
	if len(mcpList) != len(wants) || len(mcpAlias) != len(wants) {
		t.Fatalf("MCP list_events = %d events, list_service_events = %d, want %d", len(mcpList), len(mcpAlias), len(wants))
	}
	for i, item := range list {
		check("REST list-events", i, item.Event)
		one := do(t, h, "GET", "/v1/events/"+item.Event.ID, testToken, "")
		var got wireEvent
		if one.Code != http.StatusOK || json.Unmarshal(one.Body.Bytes(), &got) != nil {
			t.Fatalf("REST retrieve-event[%d]: %d %s", i, one.Code, one.Body.String())
		}
		check("REST retrieve-event", i, got)
		check("MCP list_events", i, mcpList[i])
		check("MCP list_service_events", i, mcpAlias[i].Event)
		check("MCP get_service_event", i, callGetServiceEvent(t, srv, item.Event.ID))
	}

	gqlData := gql(t, h, `{ serviceEvents(serviceId: "web", type: "`+types+`", startTime: "`+since+`") { type details { deployId deployCommandExecutionId } } }`)
	gqlList, ok := gqlData["serviceEvents"].([]any)
	if !ok || len(gqlList) != len(wants) {
		t.Fatalf("GraphQL serviceEvents = %v", gqlData["serviceEvents"])
	}
	for i, item := range gqlList {
		w, ev := wants[i], item.(map[string]any)
		d, _ := ev["details"].(map[string]any)
		if ev["type"] != w.typ || d["deployId"] != w.gqlDeployID || d["deployCommandExecutionId"] != w.execID {
			t.Errorf("GraphQL[%d] = %v, want %s deployId=%s deployCommandExecutionId=%q", i, ev, w.typ, w.gqlDeployID, w.execID)
		}
	}
}

// TestFailedDeployDetailsAcrossSurfaces proves a failed deploy's own status
// and reason (w1/m138: fullDeployStatus + failureReason) surface identically
// on all three adapters as deploy_ended details, while a succeeded or
// canceled deploy carries neither extra.
func TestFailedDeployDetailsAcrossSurfaces(t *testing.T) {
	at := time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)
	fake := &fakeEventStore{rows: []store.ServiceEventRow{
		{Key: "dep-b:ended", At: at, Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-b", Status: store.DeployBuildFailed, FailureReason: "image pull failed"},
		{Key: "dep-p:ended", At: at.Add(-time.Minute), Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-p", Status: store.DeployPreDeployFailed, PreDeployStatus: store.PreDeployFailed, FailureReason: "migration exited 1"},
		{Key: "dep-u:ended", At: at.Add(-2 * time.Minute), Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-u", Status: store.DeployUpdateFailed, FailureReason: "health gate timed out"},
		{Key: "dep-c:ended", At: at.Add(-3 * time.Minute), Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-c", Status: store.DeployCanceled},
		{Key: "dep-l:ended", At: at.Add(-4 * time.Minute), Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-l", Status: store.DeployLive},
	}}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})

	want := map[string]map[string]any{
		"dep-b": {"deployStatus": "failed", "fullDeployStatus": "build_failed", "failureReason": "image pull failed"},
		"dep-p": {"deployStatus": "failed", "fullDeployStatus": "pre_deploy_failed", "failureReason": "migration exited 1"},
		"dep-u": {"deployStatus": "failed", "fullDeployStatus": "update_failed", "failureReason": "health gate timed out"},
		"dep-c": {"deployStatus": "canceled"},
		"dep-l": {"deployStatus": "succeeded"},
	}

	res := do(t, h, "GET", "/v1/services/web/events?startTime=2026-07-01T00:00:00Z", testToken, "")
	var rest []restEvent
	if err := json.Unmarshal(res.Body.Bytes(), &rest); err != nil || len(rest) != 5 {
		t.Fatalf("REST events = %s (err %v), want 5", res.Body.String(), err)
	}
	for _, r := range rest {
		w := want[r.Event.Details["deployId"].(string)]
		for k, v := range w {
			if r.Event.Details[k] != v {
				t.Errorf("REST %s details[%q] = %v, want %v (all: %v)", r.Event.Details["deployId"], k, r.Event.Details[k], v, r.Event.Details)
			}
		}
		for _, extra := range []string{"fullDeployStatus", "failureReason"} {
			if _, isExtra := w[extra]; !isExtra {
				if _, present := r.Event.Details[extra]; present {
					t.Errorf("REST %s details[%q] present = %v, want absent", r.Event.Details["deployId"], extra, r.Event.Details[extra])
				}
			}
		}
	}

	gqlData := gql(t, h, `{ serviceEvents(serviceId: "web", startTime: "2026-07-01T00:00:00Z") { details { deployId deployStatus fullDeployStatus failureReason } } }`)
	gqlList, ok := gqlData["serviceEvents"].([]any)
	if !ok || len(gqlList) != 5 {
		t.Fatalf("GraphQL serviceEvents = %v, want 5 events", gqlData["serviceEvents"])
	}
	for _, item := range gqlList {
		g := item.(map[string]any)["details"].(map[string]any)
		w := want[g["deployId"].(string)]
		for k, v := range w {
			if g[k] != v {
				t.Errorf("GraphQL %s details[%q] = %v, want %v", g["deployId"], k, g[k], v)
			}
		}
	}

	mcpEvents := callListServiceEvents(t, srv, map[string]any{"serviceId": "web", "startTime": "2026-07-01T00:00:00Z"})
	if len(mcpEvents) != 5 {
		t.Fatalf("MCP list_service_events = %d events, want 5", len(mcpEvents))
	}
	for _, m := range mcpEvents {
		w := want[m.Event.Details["deployId"].(string)]
		for k, v := range w {
			if m.Event.Details[k] != v {
				t.Errorf("MCP %s details[%q] = %v, want %v", m.Event.Details["deployId"], k, m.Event.Details[k], v)
			}
		}
	}
}

// TestEventsNeverCarryValues is the DoD's redaction clause: a planted secret
// value cannot appear on ANY surface.
//
// The plants are deliberate. Every source column an event's projection actually
// READS is either mapped through a closed vocabulary (a verb → an event type; a
// deploy status → succeeded/failed; a trigger → six booleans) or is a resource
// name. So even a row whose free-text columns hold a secret — which the real
// store cannot produce, since audit rows never carry verb arguments — cannot
// serialize one: the projection has nowhere to put it. That is the property
// under test, and it is what makes the guarantee structural rather than a filter
// somebody has to remember to apply.
func TestEventsNeverCarryValues(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	fake := eventFixture(at)
	fake.rows[0].Verb = plantedSecret    // an unmapped verb: yields no type, never echoed
	fake.rows[2].Status = plantedSecret  // not "live" ⇒ renders as "failed", never echoed
	fake.rows[3].Trigger = plantedSecret // not "create"/"api" ⇒ six false booleans
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})
	// The planted unmapped verb serializes with an empty type, outside Render's
	// event enum; TestEveryTargetedVerbIsNamedOrExcused keeps the real store
	// from producing one, so REST is probed past the response validator.
	unvalidated, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}

	rest := do(t, unvalidated, "GET", "/v1/services/web/events?startTime=2026-07-01T00:00:00Z&includeBexEvents=true", testToken, "").Body.String()
	if strings.Contains(rest, plantedSecret) {
		t.Errorf("REST events leaked a value:\n%s", rest)
	}
	gqlRaw, _ := json.Marshal(gql(t, h, `{ serviceEvents(serviceId: "web", startTime: "2026-07-01T00:00:00Z") { id type details { deployId deployStatus actor triggeredByUser trigger { manual } } } }`))
	if strings.Contains(string(gqlRaw), plantedSecret) {
		t.Errorf("GraphQL serviceEvents leaked a value:\n%s", gqlRaw)
	}
	mcpRaw, _ := json.Marshal(callListServiceEvents(t, srv, map[string]any{"serviceId": "web", "startTime": "2026-07-01T00:00:00Z"}))
	if strings.Contains(string(mcpRaw), plantedSecret) {
		t.Errorf("MCP list_service_events leaked a value:\n%s", mcpRaw)
	}
}

// TestEventsAuthMatrix is the DoD's error surface: unknown service 404,
// non-member 403, store-less 503 — omitted, never faked.
func TestEventsAuthMatrix(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)

	t.Run("unknown service => 404", func(t *testing.T) {
		base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
		h, _ := serverWith(t, base, Deps{EventStore: eventFixture(at)})
		if code := do(t, h, "GET", "/v1/services/nope/events", testToken, "").Code; code != 404 {
			t.Errorf("unknown service => 404, got %d", code)
		}
	})

	t.Run("non-member => 403", func(t *testing.T) {
		base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: false}}
		h, _ := serverWith(t, base, Deps{EventStore: eventFixture(at)})
		if code := do(t, h, "GET", "/v1/services/web/events", testToken, "").Code; code != 403 {
			t.Errorf("non-member => 403, got %d", code)
		}
	})

	t.Run("store-less => 503", func(t *testing.T) {
		base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
		h, _ := serverWith(t, base, Deps{EventStore: nil})
		if code := do(t, h, "GET", "/v1/services/web/events", testToken, "").Code; code != 503 {
			t.Errorf("store-less => 503, got %d", code)
		}
	})

	t.Run("malformed cursor => 400", func(t *testing.T) {
		base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
		h, _ := serverWith(t, base, Deps{EventStore: eventFixture(at)})
		// A well-formed cursor whose key carries a NUL or invalid UTF-8 was
		// never one of ours, and Postgres cannot bind its key: 400 too.
		for _, cursor := range []string{"not-a-cursor", core.EncodeKeysetCursor(at, "\x00"), core.EncodeKeysetCursor(at, "evt-\xff")} {
			if code := do(t, h, "GET", "/v1/services/web/events?cursor="+cursor, testToken, "").Code; code != 400 {
				t.Errorf("malformed cursor %q => 400, got %d", cursor, code)
			}
		}
	})

	// Render looks any id up and answers one that is not an event's as an
	// event not found (w6/409).
	t.Run("malformed event id => 404", func(t *testing.T) {
		base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
		h, _ := serverWith(t, base, Deps{EventStore: eventFixture(at)})
		for id, want := range map[string]string{"not-an-event": "not found: event: not-an-event", "EVT_X": "not found: event"} {
			res := do(t, h, "GET", "/v1/events/"+id, testToken, "")
			if res.Code != http.StatusNotFound || !strings.Contains(res.Body.String(), `"message":"`+want+`"`) {
				t.Errorf("malformed event id %q => %d %s, want 404 %q", id, res.Code, res.Body, want)
			}
		}
	})

	t.Run("missing event => 404", func(t *testing.T) {
		base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
		h, _ := serverWith(t, base, Deps{EventStore: eventFixture(at)})
		missingID := ids.Derive(ids.Event, "missing-event:")
		if code := do(t, h, "GET", "/v1/events/"+missingID, testToken, "").Code; code != http.StatusNotFound {
			t.Errorf("missing event => 404, got %d", code)
		}
	})

	t.Run("foreign event is indistinguishable from missing => 404", func(t *testing.T) {
		foreignID := ids.Derive(ids.Event, "foreign-event:")
		fake := eventFixture(at)
		fake.lookups = map[string]store.ServiceEventLookup{
			"tea-foreign\x00" + foreignID: {
				Event:     store.ServiceEventRow{Key: "foreign-event:", At: at, Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresCreated},
				ServiceID: "dpg-foreign",
			},
		}
		base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
		h, _ := serverWith(t, base, Deps{EventStore: fake})
		if code := do(t, h, "GET", "/v1/events/"+foreignID, testToken, "").Code; code != http.StatusNotFound {
			t.Errorf("foreign event => 404, got %d", code)
		}
	})

	t.Run("single event non-member => 403", func(t *testing.T) {
		base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: false}}
		h, _ := serverWith(t, base, Deps{EventStore: eventFixture(at)})
		eventID := ids.Derive(ids.Event, "dep-1:"+store.EventPhaseStarted)
		if code := do(t, h, "GET", "/v1/events/"+eventID, testToken, "").Code; code != http.StatusForbidden {
			t.Errorf("single event non-member => 403, got %d", code)
		}
	})

	t.Run("single event store-less => 503", func(t *testing.T) {
		base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
		h, _ := serverWith(t, base, Deps{EventStore: nil})
		eventID := ids.Derive(ids.Event, "dep-1:"+store.EventPhaseStarted)
		if code := do(t, h, "GET", "/v1/events/"+eventID, testToken, "").Code; code != http.StatusServiceUnavailable {
			t.Errorf("single event store-less => 503, got %d", code)
		}
	})
}

// TestEventsWindowAndPaging pins the two params a Render client's behavior
// depends on: the default window (now-1h, Render's own) and the OpenAPI limit
// range enforced before the event store runs.
func TestEventsWindowAndPaging(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return at }
	fake := eventFixture(at)
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}, Clock: now}
	h, _ := serverWith(t, base, Deps{EventStore: fake})

	// No startTime ⇒ Render's default: the last hour, not all of history.
	do(t, h, "GET", "/v1/services/web/events?includeBexEvents=true", testToken, "")
	if want := at.Add(-events.DefaultWindow); !fake.gotFil.Since.Equal(want) {
		t.Errorf("default window Since = %s, want %s (Render's now-1h)", fake.gotFil.Since, want)
	}
	if fake.gotFil.Limit != core.DefaultPageLimit {
		t.Errorf("default limit = %d, want %d", fake.gotFil.Limit, core.DefaultPageLimit)
	}
	if fake.gotApp != "srv-1" {
		t.Errorf("store keyed on appID=%q", fake.gotApp)
	}

	// An out-of-contract limit is rejected before the handler/store rather than
	// silently normalized to Render's maximum.
	badLimit := do(t, h, "GET", "/v1/services/web/events?limit=9999", testToken, "")
	if badLimit.Code != http.StatusBadRequest {
		t.Fatalf("limit=9999 = %d, want 400", badLimit.Code)
	}
	if fake.gotFil.Limit != core.DefaultPageLimit {
		t.Errorf("rejected limit reached the store: got %d, want prior %d", fake.gotFil.Limit, core.DefaultPageLimit)
	}

	// A page's last cursor round-trips into the next page's resume position.
	res := do(t, h, "GET", "/v1/services/web/events?limit=2&startTime=2026-07-01T00:00:00Z&includeBexEvents=true", testToken, "")
	var page []restEvent
	if err := json.Unmarshal(res.Body.Bytes(), &page); err != nil || len(page) != 2 {
		t.Fatalf("page = %+v (err %v), want 2", page, err)
	}
	do(t, h, "GET", "/v1/services/web/events?limit=2&startTime=2026-07-01T00:00:00Z&includeBexEvents=true&cursor="+page[1].Cursor, testToken, "")
	if fake.gotFil.AfterKey != "aud-2:" || !fake.gotFil.AfterAt.Equal(at.Add(-time.Minute)) {
		t.Errorf("cursor resumed at key=%q at=%s, want the keyset of the last item of page 1", fake.gotFil.AfterKey, fake.gotFil.AfterAt)
	}
}

// callListServiceEvents drives the MCP tool over an in-memory transport — the
// third surface, exercised as a client would.
func callListServiceEvents(t *testing.T, srv *Server, args map[string]any) []restEvent {
	t.Helper()
	out := callTool[struct {
		Events []restEvent `json:"events"`
	}](t, mcpSessionAs(t, srv, "user-x"), "list_service_events", args)
	return out.Events
}

func callGetServiceEvent(t *testing.T, srv *Server, eventID string) wireEvent {
	t.Helper()
	out := callTool[struct {
		Event wireEvent `json:"event"`
	}](t, mcpSessionAs(t, srv, "user-x"), "get_service_event", map[string]any{"id": eventID})
	return out.Event
}

// TestServiceEventSurfaceCarriesDiskAndBexNamedTypes probes the three API
// surfaces with the types w6/m122 found missing from the DASHBOARD catalog, and
// asserts the Render-shaped ?type= filter accepts the renamed disk vocabulary
// (w8/m34) while still refusing genuine bex-named extensions.
func TestServiceEventSurfaceCarriesDiskAndBexNamedTypes(t *testing.T) {
	at := time.Date(2026, 8, 27, 11, 54, 7, 0, time.UTC)
	snapshotAt := at.Add(-time.Hour)
	fake := &fakeEventStore{rows: []store.ServiceEventRow{
		{Key: "aud-domain-verified:", At: at, Source: store.EventSourceAudit, Verb: "apps.VerifyDomain", Caller: "user-x"},
		{Key: "aud-disk-created:", At: at.Add(-time.Minute), Source: store.EventSourceAudit, Verb: "apps.AddDisk", Caller: "user-x", DiskID: new("dsk-0123456789abcdefghij"), DiskSizeGB: new(int32(10))},
		{Key: "aud-disk-deleted:", At: at.Add(-2 * time.Minute), Source: store.EventSourceAudit, Verb: "apps.DeleteDisk", Caller: "user-x", DiskID: new("dsk-0123456789abcdefghij")},
		{Key: "aud-disk-restored:", At: at.Add(-3 * time.Minute), Source: store.EventSourceAudit, Verb: "apps.RestoreDiskSnapshot", Caller: "user-x", DiskID: new("dsk-0123456789abcdefghij"), AuditChanges: store.AuditChanges{DiskSnapshotCreatedAt: &snapshotAt}},
		// A restore recorded before audit rows carried disk_snapshot_created_at (w33/m753).
		{Key: "aud-disk-restored-old:", At: at.Add(-4 * time.Minute), Source: store.EventSourceAudit, Verb: "apps.RestoreDiskSnapshot", Caller: "user-x", DiskID: new("dsk-0123456789abcdefghij")},
		// A restore recorded before audit rows carried disk_id (w2/064).
		{Key: "aud-disk-restored-before-disk-id:", At: at.Add(-5 * time.Minute), Source: store.EventSourceAudit, Verb: "apps.RestoreDiskSnapshot", Caller: "user-x"},
	}}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})

	wantTypes := []string{
		events.TypeCustomDomainVerified,
		events.TypeDiskCreated,
		events.TypeDiskDeleted,
		events.TypeDiskSnapshotRestored,
		events.TypeDiskSnapshotRestored,
		events.TypeDiskSnapshotRestored,
	}

	res := do(t, h, "GET", "/v1/services/web/events?startTime=2026-08-01T00:00:00Z&includeBexEvents=true", testToken, "")
	if res.Code != 200 {
		t.Fatalf("REST events: %d %s", res.Code, res.Body.String())
	}
	var rest []restEvent
	if err := json.Unmarshal(res.Body.Bytes(), &rest); err != nil {
		t.Fatalf("decode REST: %v", err)
	}
	if len(rest) != len(wantTypes) {
		t.Fatalf("REST events = %d, want %d", len(rest), len(wantTypes))
	}
	for i, want := range wantTypes {
		if rest[i].Event.Type != want {
			t.Errorf("REST event %d type = %q, want %q", i, rest[i].Event.Type, want)
		}
	}

	gqlData := gql(t, h, `{ serviceEvents(serviceId: "web", startTime: "2026-08-01T00:00:00Z") { id type serviceId timestamp cursor details { diskId sizeGB triggeredByUser instanceId snapshotCreatedAt } } }`)
	gqlList, ok := gqlData["serviceEvents"].([]any)
	if !ok || len(gqlList) != len(wantTypes) {
		t.Fatalf("GraphQL serviceEvents = %v, want %d events", gqlData["serviceEvents"], len(wantTypes))
	}

	mcpEvents := callListServiceEvents(t, srv, map[string]any{"serviceId": "web", "startTime": "2026-08-01T00:00:00Z"})
	if len(mcpEvents) != len(wantTypes) {
		t.Fatalf("MCP list_service_events = %d events, want %d", len(mcpEvents), len(wantTypes))
	}
	for i, r := range rest {
		g := gqlList[i].(map[string]any)
		if r.Event.Type != g["type"] || r.Event.ID != g["id"] {
			t.Errorf("event %d diverges REST vs GraphQL: %+v vs %+v", i, r.Event, g)
		}
		if m := mcpEvents[i]; r.Event.Type != m.Event.Type || r.Event.ID != m.Event.ID {
			t.Errorf("event %d diverges REST vs MCP: %+v vs %+v", i, r.Event, m.Event)
		}
	}

	// Render's Disk Created and Disk Deleted details (w3/m317).
	if d := rest[1].Event.Details; d["diskId"] != "dsk-0123456789abcdefghij" || d["sizeGB"] != float64(10) {
		t.Errorf("disk_created details = %+v, want diskId dsk-0123456789abcdefghij sizeGB 10", d)
	}
	if d := rest[2].Event.Details; d["diskId"] != "dsk-0123456789abcdefghij" || d["sizeGB"] != nil {
		t.Errorf("disk_deleted details = %+v, want diskId dsk-0123456789abcdefghij alone", d)
	}
	if d := gqlList[1].(map[string]any)["details"].(map[string]any); d["diskId"] != "dsk-0123456789abcdefghij" || d["sizeGB"] != float64(10) {
		t.Errorf("GraphQL disk_created details = %+v, want the REST diskId and sizeGB", d)
	}
	if d := mcpEvents[1].Event.Details; d["diskId"] != "dsk-0123456789abcdefghij" || d["sizeGB"] != float64(10) {
		t.Errorf("MCP disk_created details = %+v, want the REST diskId and sizeGB", d)
	}
	checkRestore := func(surface string, details map[string]any, serviceID string, legacy bool) {
		t.Helper()
		const diskID = "dsk-0123456789abcdefghij"
		var createdAt any
		if !legacy {
			createdAt = snapshotAt.Format(time.RFC3339)
		}
		if details["diskId"] != diskID || details["triggeredByUser"] != "user-x" ||
			details["instanceId"] != serviceID || details["snapshotCreatedAt"] != createdAt {
			t.Errorf("%s restore details = %+v, want disk %v and timestamp %v for %s", surface, details, diskID, createdAt, serviceID)
		}
		if _, ok := details["instanceID"]; ok {
			t.Errorf("%s used server_failed's instanceID spelling", surface)
		}
		if legacy && surface != "GraphQL list" && surface != "GraphQL get" {
			if _, ok := details["snapshotCreatedAt"]; ok {
				t.Errorf("%s included snapshotCreatedAt on a legacy restore", surface)
			}
		}
	}
	for _, i := range []int{3, 4} {
		listed := rest[i].Event
		legacy := i == 4
		checkRestore("REST list", listed.Details, listed.ServiceID, legacy)
		checkRestore("MCP list", mcpEvents[i].Event.Details, listed.ServiceID, legacy)
		checkRestore("GraphQL list", gqlList[i].(map[string]any)["details"].(map[string]any), listed.ServiceID, legacy)

		res := do(t, h, "GET", "/v1/events/"+listed.ID, testToken, "")
		if res.Code != http.StatusOK {
			t.Fatalf("REST retrieve: %d %s", res.Code, res.Body.String())
		}
		var event wireEvent
		if err := json.Unmarshal(res.Body.Bytes(), &event); err != nil {
			t.Fatal(err)
		}
		checkRestore("REST get", event.Details, "srv-1", legacy)
		checkRestore("MCP get", callGetServiceEvent(t, srv, listed.ID).Details, "srv-1", legacy)
		query := fmt.Sprintf(`{ serviceEvent(id: %q) { details { diskId triggeredByUser instanceId snapshotCreatedAt } } }`, listed.ID)
		one := gql(t, h, query)["serviceEvent"].(map[string]any)
		checkRestore("GraphQL get", one["details"].(map[string]any), "srv-1", legacy)
	}

	// Render's pinned enum accepts disk_created/disk_deleted/disk_updated; the
	// handler must push the matching verb filter into the store query. The fake
	// store does not narrow rows, so we assert the push-down rather than the
	// response body shape (real-Postgres coverage lives in store tests).
	for _, diskType := range []string{events.TypeDiskCreated, events.TypeDiskDeleted, events.TypeDiskUpdated, events.TypeDiskSnapshotRestored} {
		fake.gotFil = store.ServiceEventFilter{}
		filtered := do(t, h, "GET", "/v1/services/web/events?startTime=2026-08-01T00:00:00Z&includeBexEvents=true&type="+diskType, testToken, "")
		if filtered.Code != 200 {
			t.Fatalf("REST events?type=%s: %d %s", diskType, filtered.Code, filtered.Body.String())
		}
		if len(fake.gotFil.Verbs) == 0 {
			t.Errorf("REST events?type=%s did not push verb filters: %+v", diskType, fake.gotFil)
		}
	}

	// bex-named types stay unfilterable via the Render enum unless
	// includeBexEvents=true opts into them (w22/m984), and then they push
	// their verbs down as Render's do. The legacy bex spellings stay refused
	// either way, so a regression to disk_attached or disk_restored cannot
	// silently return.
	for _, bexNamed := range []string{
		events.TypeCustomDomainVerified,
		events.TypeCustomDomainAdded,
		events.TypeEnvVarsChanged,
		events.TypeServiceMoved,
	} {
		refused := do(t, h, "GET", "/v1/services/web/events?startTime=2026-08-01T00:00:00Z&type="+bexNamed, testToken, "")
		if refused.Code != http.StatusBadRequest {
			t.Errorf("REST events?type=%s = %d, want 400 from the pinned Render enum", bexNamed, refused.Code)
		}
		fake.gotFil = store.ServiceEventFilter{}
		flagged := do(t, h, "GET", "/v1/services/web/events?startTime=2026-08-01T00:00:00Z&includeBexEvents=true&type="+bexNamed, testToken, "")
		if flagged.Code != http.StatusOK || len(fake.gotFil.Verbs) == 0 {
			t.Errorf("REST events?includeBexEvents=true&type=%s = %d %s with verbs %v, want 200 and its verbs pushed down",
				bexNamed, flagged.Code, flagged.Body.String(), fake.gotFil.Verbs)
		}
	}
	for _, legacy := range []string{"disk_restored", "disk_attached", "disk_detached"} {
		for _, flag := range []string{"", "&includeBexEvents=true"} {
			refused := do(t, h, "GET", "/v1/services/web/events?startTime=2026-08-01T00:00:00Z&type="+legacy+flag, testToken, "")
			if refused.Code != http.StatusBadRequest {
				t.Errorf("REST events?type=%s%s = %d, want 400", legacy, flag, refused.Code)
			}
		}
	}
}

// TestServiceMovedEventCarriesPlacementDetails is w6/m134's cross-surface
// contract: both move verbs project onto ONE service_moved type, the typed
// placement pair reaches REST/GraphQL/MCP under the same spelling, and an
// absent placement side is OMITTED (assign shows only *To, unassign only
// *From) rather than serialized as an empty string.
func TestServiceMovedEventCarriesPlacementDetails(t *testing.T) {
	at := time.Date(2026, 8, 28, 9, 0, 0, 0, time.UTC)
	prjFrom, prjTo := "prj-old", "prj-new"
	envFrom, envTo := "env-old", "env-new"
	fake := &fakeEventStore{rows: []store.ServiceEventRow{
		// A full move through the environments funnel: both dimensions change.
		{Key: "aud-move:", At: at, Source: store.EventSourceAudit, Verb: core.AuditVerbEnvironmentServiceMoved, Caller: "user-x",
			ProjectFrom: &prjFrom, ProjectTo: &prjTo, EnvironmentFrom: &envFrom, EnvironmentTo: &envTo},
		// An unassign through the projects funnel: only the from side exists.
		{Key: "aud-unassign:", At: at.Add(-time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbProjectServiceMoved, Caller: "user-x",
			ProjectFrom: &prjFrom, EnvironmentFrom: &envFrom},
	}}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})

	res := do(t, h, "GET", "/v1/services/web/events?startTime=2026-08-01T00:00:00Z&includeBexEvents=true", testToken, "")
	if res.Code != 200 {
		t.Fatalf("REST events: %d %s", res.Code, res.Body.String())
	}
	var rest []restEvent
	if err := json.Unmarshal(res.Body.Bytes(), &rest); err != nil {
		t.Fatalf("decode REST: %v", err)
	}
	if len(rest) != 2 {
		t.Fatalf("REST events = %d, want 2", len(rest))
	}
	for i, r := range rest {
		if r.Event.Type != events.TypeServiceMoved {
			t.Fatalf("REST event %d type = %q, want %q (both funnels' verbs map to one type)", i, r.Event.Type, events.TypeServiceMoved)
		}
	}
	move, unassign := rest[0].Event.Details, rest[1].Event.Details
	if move["projectFrom"] != prjFrom || move["projectTo"] != prjTo ||
		move["environmentFrom"] != envFrom || move["environmentTo"] != envTo {
		t.Errorf("move details = %v, want the full placement pair", move)
	}
	if unassign["projectFrom"] != prjFrom || unassign["environmentFrom"] != envFrom {
		t.Errorf("unassign details = %v, want the from side", unassign)
	}
	for _, absent := range []string{"projectTo", "environmentTo"} {
		if _, ok := unassign[absent]; ok {
			t.Errorf("unassign details carry %q = %v, want the absent side omitted", absent, unassign[absent])
		}
	}

	gqlData := gql(t, h, `{ serviceEvents(serviceId: "web", startTime: "2026-08-01T00:00:00Z") { id type details { projectFrom projectTo environmentFrom environmentTo } } }`)
	gqlList, ok := gqlData["serviceEvents"].([]any)
	if !ok || len(gqlList) != 2 {
		t.Fatalf("GraphQL serviceEvents = %v, want 2 events", gqlData["serviceEvents"])
	}
	gqlMove := gqlList[0].(map[string]any)["details"].(map[string]any)
	if gqlMove["projectFrom"] != prjFrom || gqlMove["projectTo"] != prjTo ||
		gqlMove["environmentFrom"] != envFrom || gqlMove["environmentTo"] != envTo {
		t.Errorf("GraphQL move details = %v, want the full placement pair", gqlMove)
	}
	gqlUnassign := gqlList[1].(map[string]any)["details"].(map[string]any)
	if gqlUnassign["projectFrom"] != prjFrom || gqlUnassign["projectTo"] != nil {
		t.Errorf("GraphQL unassign details = %v, want from side only (absent = null)", gqlUnassign)
	}

	mcpEvents := callListServiceEvents(t, srv, map[string]any{"serviceId": "web", "startTime": "2026-08-01T00:00:00Z"})
	if len(mcpEvents) != 2 {
		t.Fatalf("MCP list_service_events = %d events, want 2", len(mcpEvents))
	}
	for i, r := range rest {
		m := mcpEvents[i]
		if m.Event.ID != r.Event.ID || m.Event.Type != r.Event.Type ||
			m.Event.Details["projectFrom"] != r.Event.Details["projectFrom"] ||
			m.Event.Details["environmentTo"] != r.Event.Details["environmentTo"] {
			t.Errorf("event %d diverges REST vs MCP: %+v vs %+v", i, r.Event, m.Event)
		}
	}
}

// TestZeroDowntimeRedeploySurfaceParity pins w4/m504: both drain-guard handover
// types read identically across REST list (including type= filter), REST
// retrieve, GraphQL serviceEvents/serviceEvent (details.redeployTrigger) and
// MCP list_events/get_service_event.
func TestZeroDowntimeRedeploySurfaceParity(t *testing.T) {
	at := time.Date(2026, 11, 19, 1, 0, 0, 0, time.UTC)
	startedRow := store.ServiceEventRow{
		Key: "zdr:web:node-a-2:started", At: at.Add(-time.Minute),
		Source: store.EventSourceFact, FactType: string(store.EventFactZeroDowntimeRedeployStarted),
		ReasonCode: store.EventReasonNodeReplacement,
	}
	endedRow := store.ServiceEventRow{
		Key: "zdr:web:node-a-2:ended", At: at,
		Source: store.EventSourceFact, FactType: string(store.EventFactZeroDowntimeRedeployEnded),
	}
	fake := &fakeEventStore{rows: []store.ServiceEventRow{endedRow, startedRow}}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})

	// REST list with type= filter (validates Render's enum accepts both).
	res := do(t, h, "GET",
		"/v1/services/web/events?type=zero_downtime_redeploy_started,zero_downtime_redeploy_ended&startTime=2026-11-01T00:00:00Z",
		testToken, "")
	if res.Code != http.StatusOK {
		t.Fatalf("REST list: %d %s", res.Code, res.Body.String())
	}
	var rest []restEvent
	if err := json.Unmarshal(res.Body.Bytes(), &rest); err != nil {
		t.Fatalf("decode REST list: %v", err)
	}
	if len(rest) != 2 {
		t.Fatalf("REST list = %d events, want 2", len(rest))
	}
	if rest[0].Event.Type != events.TypeZeroDowntimeRedeployEnded || len(rest[0].Event.Details) != 0 {
		t.Errorf("REST ended = %+v, want type=%s details={}", rest[0].Event, events.TypeZeroDowntimeRedeployEnded)
	}
	if rest[1].Event.Type != events.TypeZeroDowntimeRedeployStarted ||
		rest[1].Event.Details["trigger"] != store.EventReasonNodeReplacement ||
		len(rest[1].Event.Details) != 1 {
		t.Errorf("REST started = %+v, want type=%s details={trigger:node_replacement}", rest[1].Event, events.TypeZeroDowntimeRedeployStarted)
	}

	// REST single retrieve by ID.
	for _, r := range rest {
		got := do(t, h, "GET", "/v1/events/"+r.Event.ID, testToken, "")
		if got.Code != http.StatusOK {
			t.Fatalf("REST get %s: %d %s", r.Event.ID, got.Code, got.Body.String())
		}
		var one wireEvent
		if err := json.Unmarshal(got.Body.Bytes(), &one); err != nil {
			t.Fatal(err)
		}
		if one.ID != r.Event.ID || one.Type != r.Event.Type || one.Details["trigger"] != r.Event.Details["trigger"] {
			t.Errorf("REST retrieve = %+v, want %+v", one, r.Event)
		}
	}

	// GraphQL list and single retrieve.
	gqlList := gql(t, h, `{ serviceEvents(serviceId: "web", type: "zero_downtime_redeploy_started,zero_downtime_redeploy_ended", startTime: "2026-11-01T00:00:00Z") { id type timestamp details { redeployTrigger } } }`)["serviceEvents"].([]any)
	if len(gqlList) != 2 {
		t.Fatalf("GraphQL list = %d, want 2", len(gqlList))
	}
	gqlEnded := gqlList[0].(map[string]any)
	gqlStarted := gqlList[1].(map[string]any)
	if gqlEnded["id"] != rest[0].Event.ID || gqlEnded["details"].(map[string]any)["redeployTrigger"] != "" {
		t.Errorf("GraphQL ended = %v", gqlEnded)
	}
	if gqlStarted["id"] != rest[1].Event.ID || gqlStarted["details"].(map[string]any)["redeployTrigger"] != store.EventReasonNodeReplacement {
		t.Errorf("GraphQL started = %v", gqlStarted)
	}
	gqlOne := gql(t, h, fmt.Sprintf(`{ serviceEvent(id: %q) { id type details { redeployTrigger } } }`, rest[1].Event.ID))["serviceEvent"].(map[string]any)
	if gqlOne["id"] != rest[1].Event.ID || gqlOne["details"].(map[string]any)["redeployTrigger"] != store.EventReasonNodeReplacement {
		t.Errorf("GraphQL serviceEvent = %v", gqlOne)
	}

	// MCP list_events (Render text format: bare JSON array + "\n\n cursor: …")
	// and get_service_event.
	mcpRes, err := mcpSessionAs(t, srv, "user-x").CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_events",
		Arguments: map[string]any{
			"serviceId":  "web",
			"eventTypes": []string{events.TypeZeroDowntimeRedeployStarted, events.TypeZeroDowntimeRedeployEnded},
			"startTime":  "2026-11-01T00:00:00Z",
		},
	})
	if err != nil || mcpRes.IsError || len(mcpRes.Content) == 0 {
		t.Fatalf("MCP list_events: res=%+v err=%v", mcpRes, err)
	}
	arrayPart, _, _ := strings.Cut(mcpRes.Content[0].(*mcp.TextContent).Text, "\n\n")
	var mcpList []wireEvent
	if err := json.Unmarshal([]byte(arrayPart), &mcpList); err != nil {
		t.Fatalf("decode MCP list_events %q: %v", arrayPart, err)
	}
	if len(mcpList) != 2 || mcpList[0].ID != rest[0].Event.ID || mcpList[1].ID != rest[1].Event.ID ||
		mcpList[1].Details["trigger"] != store.EventReasonNodeReplacement {
		t.Errorf("MCP list_events = %+v, want match REST %+v", mcpList, rest)
	}
	mcpOne := callGetServiceEvent(t, srv, rest[1].Event.ID)
	if mcpOne.ID != rest[1].Event.ID || mcpOne.Type != events.TypeZeroDowntimeRedeployStarted ||
		mcpOne.Details["trigger"] != store.EventReasonNodeReplacement {
		t.Errorf("MCP get_service_event = %+v, want match REST %+v", mcpOne, rest[1].Event)
	}
}

// TestArtifactEventsSurfaceParity pins w4/m510: artifact_source_changed
// (attach, switch, detach with absent side omitted) and artifact_fetch_failed
// (buildId + message) read identically across REST list (with type= filter),
// REST retrieve, GraphQL serviceEvents/serviceEvent and MCP list_events /
// get_service_event.
func TestArtifactEventsSurfaceParity(t *testing.T) {
	at := time.Date(2026, 11, 19, 2, 0, 0, 0, time.UTC)
	fetchRow := store.ServiceEventRow{
		Key: "fact:deploy:dep-bs:artifact_fetch_failed", At: at,
		Source: store.EventSourceFact, FactType: string(store.EventFactArtifactFetchFailed),
		DeployID: "dep-bs", ArtifactBuildID: "bld-0123456789abcdefghij",
		ArtifactMessage: "image pull failed: manifest unknown",
		ReasonCode:      store.EventReasonImagePullBackoff,
	}
	detachRow := store.ServiceEventRow{
		Key: "aud-detach:", At: at.Add(-time.Minute),
		Source: store.EventSourceAudit, Verb: core.AuditVerbLinkBuildSource, Caller: "user-x",
		AuditChanges: store.AuditChanges{BuildSourceFrom: new("bds-two")},
	}
	relinkRow := store.ServiceEventRow{
		Key: "aud-relink:", At: at.Add(-2 * time.Minute),
		Source: store.EventSourceAudit, Verb: core.AuditVerbLinkBuildSource, Caller: "user-x",
		AuditChanges: store.AuditChanges{BuildSourceFrom: new("bds-one"), BuildSourceTo: new("bds-two")},
	}
	attachRow := store.ServiceEventRow{
		Key: "aud-attach:", At: at.Add(-3 * time.Minute),
		Source: store.EventSourceAudit, Verb: core.AuditVerbLinkBuildSource, Caller: "user-x",
		AuditChanges: store.AuditChanges{BuildSourceTo: new("bds-one")},
	}
	fake := &fakeEventStore{rows: []store.ServiceEventRow{fetchRow, detachRow, relinkRow, attachRow}}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})

	// REST list with type= filter (Render's enum accepts both).
	res := do(t, h, "GET",
		"/v1/services/web/events?type=artifact_source_changed,artifact_fetch_failed&startTime=2026-11-01T00:00:00Z",
		testToken, "")
	if res.Code != http.StatusOK {
		t.Fatalf("REST list: %d %s", res.Code, res.Body.String())
	}
	var rest []restEvent
	if err := json.Unmarshal(res.Body.Bytes(), &rest); err != nil {
		t.Fatalf("decode REST list: %v", err)
	}
	if len(rest) != 4 {
		t.Fatalf("REST list = %d events, want 4", len(rest))
	}
	// artifact_fetch_failed carries buildId + message and no deployId/image/reasonCode.
	if rest[0].Event.Type != events.TypeArtifactFetchFailed ||
		rest[0].Event.Details["buildId"] != "bld-0123456789abcdefghij" ||
		rest[0].Event.Details["message"] != "image pull failed: manifest unknown" ||
		len(rest[0].Event.Details) != 2 {
		t.Errorf("REST artifact_fetch_failed = %+v, want {buildId, message}", rest[0].Event)
	}
	// Detach omits toBuildSourceId; relink carries both; attach omits fromBuildSourceId.
	if _, hasTo := rest[1].Event.Details["toBuildSourceId"]; hasTo || rest[1].Event.Details["fromBuildSourceId"] != "bds-two" {
		t.Errorf("REST detach = %+v, want only fromBuildSourceId=bds-two", rest[1].Event)
	}
	if rest[2].Event.Details["fromBuildSourceId"] != "bds-one" || rest[2].Event.Details["toBuildSourceId"] != "bds-two" {
		t.Errorf("REST relink = %+v, want from=bds-one to=bds-two", rest[2].Event)
	}
	if _, hasFrom := rest[3].Event.Details["fromBuildSourceId"]; hasFrom || rest[3].Event.Details["toBuildSourceId"] != "bds-one" {
		t.Errorf("REST attach = %+v, want only toBuildSourceId=bds-one", rest[3].Event)
	}

	// REST retrieve by ID agrees with list.
	for _, r := range rest {
		got := do(t, h, "GET", "/v1/events/"+r.Event.ID, testToken, "")
		if got.Code != http.StatusOK {
			t.Fatalf("REST get %s: %d %s", r.Event.ID, got.Code, got.Body.String())
		}
		var one wireEvent
		if err := json.Unmarshal(got.Body.Bytes(), &one); err != nil {
			t.Fatal(err)
		}
		if one.ID != r.Event.ID || one.Type != r.Event.Type || fmt.Sprint(one.Details) != fmt.Sprint(r.Event.Details) {
			t.Errorf("REST retrieve = %+v, want %+v", one, r.Event)
		}
	}

	// GraphQL list and single retrieve.
	gqlList := gql(t, h, `{ serviceEvents(serviceId: "web", type: "artifact_source_changed,artifact_fetch_failed", startTime: "2026-11-01T00:00:00Z") { id type details { deployId buildId message fromBuildSourceId toBuildSourceId } } }`)["serviceEvents"].([]any)
	if len(gqlList) != 4 {
		t.Fatalf("GraphQL list = %d, want 4", len(gqlList))
	}
	gqlFetch := gqlList[0].(map[string]any)["details"].(map[string]any)
	if gqlFetch["buildId"] != "bld-0123456789abcdefghij" || gqlFetch["message"] != "image pull failed: manifest unknown" || gqlFetch["deployId"] != "dep-bs" {
		t.Errorf("GraphQL artifact_fetch_failed = %v", gqlFetch)
	}
	gqlRelink := gqlList[2].(map[string]any)["details"].(map[string]any)
	if gqlRelink["fromBuildSourceId"] != "bds-one" || gqlRelink["toBuildSourceId"] != "bds-two" {
		t.Errorf("GraphQL relink = %v", gqlRelink)
	}
	gqlOne := gql(t, h, fmt.Sprintf(`{ serviceEvent(id: %q) { id type details { buildId message } } }`, rest[0].Event.ID))["serviceEvent"].(map[string]any)
	if gqlOne["id"] != rest[0].Event.ID || gqlOne["details"].(map[string]any)["buildId"] != "bld-0123456789abcdefghij" {
		t.Errorf("GraphQL serviceEvent = %v", gqlOne)
	}

	// MCP list_events and get_service_event agree with REST.
	mcpRes, err := mcpSessionAs(t, srv, "user-x").CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_events",
		Arguments: map[string]any{
			"serviceId":  "web",
			"eventTypes": []string{events.TypeArtifactSourceChanged, events.TypeArtifactFetchFailed},
			"startTime":  "2026-11-01T00:00:00Z",
		},
	})
	if err != nil || mcpRes.IsError || len(mcpRes.Content) == 0 {
		t.Fatalf("MCP list_events: res=%+v err=%v", mcpRes, err)
	}
	arrayPart, _, _ := strings.Cut(mcpRes.Content[0].(*mcp.TextContent).Text, "\n\n")
	var mcpList []wireEvent
	if err := json.Unmarshal([]byte(arrayPart), &mcpList); err != nil {
		t.Fatalf("decode MCP list_events %q: %v", arrayPart, err)
	}
	if len(mcpList) != 4 || mcpList[0].ID != rest[0].Event.ID ||
		mcpList[0].Details["buildId"] != "bld-0123456789abcdefghij" ||
		mcpList[2].Details["fromBuildSourceId"] != "bds-one" ||
		mcpList[2].Details["toBuildSourceId"] != "bds-two" {
		t.Errorf("MCP list_events = %+v, want match REST %+v", mcpList, rest)
	}
	mcpOne := callGetServiceEvent(t, srv, rest[2].Event.ID)
	if mcpOne.ID != rest[2].Event.ID || mcpOne.Type != events.TypeArtifactSourceChanged ||
		mcpOne.Details["fromBuildSourceId"] != "bds-one" || mcpOne.Details["toBuildSourceId"] != "bds-two" {
		t.Errorf("MCP get_service_event = %+v, want match REST %+v", mcpOne, rest[2].Event)
	}
}

// TestImagePullFailedSurfaceParity pins w4/m669: image_pull_failed answers the
// cause its deploy failed with, one of Render's four, as details.message
// beside imageURL (Render's schema requires both), identically on REST list
// and retrieve, GraphQL (with the sentence by code for the dashboard) and MCP
// list_events / get_service_event. A fact recorded before the cause was kept
// still answers the old sentence.
func TestImagePullFailedSurfaceParity(t *testing.T) {
	at := time.Date(2026, 11, 26, 2, 0, 0, 0, time.UTC)
	const (
		image = "docker.io/library/nginx:does-not-exist-7f3a"
		cause = "The image " + image + " was not found in its registry: the repository or tag does not exist. Check the image URL and tag, or deploy a digest that exists"
	)
	named := store.ServiceEventRow{
		Key: "fact:deploy:dep-new:image_pull_failed", At: at,
		Source: store.EventSourceFact, FactType: string(store.EventFactImagePullFailed),
		DeployID: "dep-new", Image: image, ImagePullMessage: cause, ReasonCode: store.EventReasonImagePullBackoff,
	}
	older := store.ServiceEventRow{
		Key: "fact:deploy:dep-old:image_pull_failed", At: at.Add(-time.Hour),
		Source: store.EventSourceFact, FactType: string(store.EventFactImagePullFailed),
		DeployID: "dep-old", Image: image, ReasonCode: store.EventReasonImagePullBackoff,
	}
	fake := &fakeEventStore{rows: []store.ServiceEventRow{named, older}}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})
	want := []string{cause, "The image could not be pulled"}

	res := do(t, h, "GET", "/v1/services/web/events?type=image_pull_failed&startTime=2026-11-01T00:00:00Z", testToken, "")
	if res.Code != http.StatusOK {
		t.Fatalf("REST list: %d %s", res.Code, res.Body.String())
	}
	var rest []restEvent
	if err := json.Unmarshal(res.Body.Bytes(), &rest); err != nil {
		t.Fatalf("decode REST list: %v", err)
	}
	if len(rest) != 2 {
		t.Fatalf("REST list = %d events, want 2", len(rest))
	}
	for i, r := range rest {
		if r.Event.Type != events.TypeImagePullFailed || r.Event.Details["imageURL"] != image || r.Event.Details["message"] != want[i] {
			t.Errorf("REST image_pull_failed %d = %+v, want imageURL %q and message %q", i, r.Event, image, want[i])
		}
		got := do(t, h, "GET", "/v1/events/"+r.Event.ID, testToken, "")
		var one wireEvent
		if err := json.Unmarshal(got.Body.Bytes(), &one); err != nil || got.Code != http.StatusOK {
			t.Fatalf("REST get %s: %d %s", r.Event.ID, got.Code, got.Body.String())
		}
		if fmt.Sprint(one.Details) != fmt.Sprint(r.Event.Details) {
			t.Errorf("REST retrieve = %+v, want %+v", one.Details, r.Event.Details)
		}
	}

	gqlList := gql(t, h, `{ serviceEvents(serviceId: "web", type: "image_pull_failed", startTime: "2026-11-01T00:00:00Z") { id details { message messageTemplate { code params { name value } } } } }`)["serviceEvents"].([]any)
	if len(gqlList) != 2 {
		t.Fatalf("GraphQL list = %d, want 2", len(gqlList))
	}
	first := gqlList[0].(map[string]any)["details"].(map[string]any)
	template, _ := first["messageTemplate"].(map[string]any)
	if first["message"] != cause || template == nil || template["code"] != appv1alpha1.DeployReasonImageNotFound {
		t.Errorf("GraphQL image_pull_failed = %v, want message %q worded by code %q", first, cause, appv1alpha1.DeployReasonImageNotFound)
	}
	second := gqlList[1].(map[string]any)["details"].(map[string]any)
	if second["message"] != want[1] || second["messageTemplate"] != nil {
		t.Errorf("GraphQL older image_pull_failed = %v, want the old sentence and no template", second)
	}

	mcpRes, err := mcpSessionAs(t, srv, "user-x").CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_events",
		Arguments: map[string]any{
			"serviceId":  "web",
			"eventTypes": []string{events.TypeImagePullFailed},
			"startTime":  "2026-11-01T00:00:00Z",
		},
	})
	if err != nil || mcpRes.IsError || len(mcpRes.Content) == 0 {
		t.Fatalf("MCP list_events: res=%+v err=%v", mcpRes, err)
	}
	arrayPart, _, _ := strings.Cut(mcpRes.Content[0].(*mcp.TextContent).Text, "\n\n")
	var mcpList []wireEvent
	if err := json.Unmarshal([]byte(arrayPart), &mcpList); err != nil {
		t.Fatalf("decode MCP list_events %q: %v", arrayPart, err)
	}
	if len(mcpList) != 2 || mcpList[0].Details["message"] != cause || mcpList[1].Details["message"] != want[1] {
		t.Errorf("MCP list_events = %+v, want match REST %+v", mcpList, rest)
	}
	if one := callGetServiceEvent(t, srv, rest[0].Event.ID); one.Details["message"] != cause || one.Details["imageURL"] != image {
		t.Errorf("MCP get_service_event = %+v, want message %q", one, cause)
	}
}

// TestImageUnavailableSurfaceParity pins w4/m671: the image availability
// check's image_pull_failed has no deploy, and its details.message names the
// cause and says the running instances are unaffected, identically on REST
// list and retrieve (what a webhook receiver reads by data.id), GraphQL (with
// the cause worded by code as the sentence's part) and MCP.
func TestImageUnavailableSurfaceParity(t *testing.T) {
	at := time.Date(2026, 11, 26, 20, 0, 0, 0, time.UTC)
	const image = "ttl.sh/m671-walk@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cause := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageNotFound, appv1alpha1.DeployReasonParam{Name: "image", Value: image})
	message := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageUnavailableServing, appv1alpha1.DeployReasonParam{Name: "cause", Value: cause})
	row := store.ServiceEventRow{
		Key: "fact:" + store.ImageAvailabilitySourceKey("web", at), At: at,
		Source: store.EventSourceFact, FactType: string(store.EventFactImagePullFailed),
		Image: image, ImagePullMessage: message, ReasonCode: store.EventReasonImagePullBackoff,
	}
	fake := &fakeEventStore{rows: []store.ServiceEventRow{row}}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})

	res := do(t, h, "GET", "/v1/services/web/events?type=image_pull_failed&startTime=2026-11-01T00:00:00Z", testToken, "")
	var rest []restEvent
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &rest) != nil || len(rest) != 1 {
		t.Fatalf("REST list: %d %s", res.Code, res.Body.String())
	}
	details := rest[0].Event.Details
	if details["message"] != message || details["imageURL"] != image || details["deployId"] != nil {
		t.Fatalf("REST image_pull_failed = %+v, want message %q, imageURL %q and no deploy", details, message, image)
	}
	if !strings.Contains(message, "Running instances are unaffected") || !strings.HasPrefix(message, cause) {
		t.Fatalf("message %q does not name the cause and the running instances", message)
	}
	got := do(t, h, "GET", "/v1/events/"+rest[0].Event.ID, testToken, "")
	var one wireEvent
	if err := json.Unmarshal(got.Body.Bytes(), &one); err != nil || got.Code != http.StatusOK || fmt.Sprint(one.Details) != fmt.Sprint(details) {
		t.Fatalf("REST retrieve = %d %s, want %+v", got.Code, got.Body.String(), details)
	}

	gqlList := gql(t, h, `{ serviceEvents(serviceId: "web", type: "image_pull_failed", startTime: "2026-11-01T00:00:00Z") { details { deployId message messageTemplate { code parts { code params { name value } } } } } }`)["serviceEvents"].([]any)
	if len(gqlList) != 1 {
		t.Fatalf("GraphQL list = %d, want 1", len(gqlList))
	}
	gqlDetails := gqlList[0].(map[string]any)["details"].(map[string]any)
	template, _ := gqlDetails["messageTemplate"].(map[string]any)
	parts, _ := template["parts"].([]any)
	if gqlDetails["message"] != message || (gqlDetails["deployId"] != nil && gqlDetails["deployId"] != "") || template["code"] != appv1alpha1.DeployReasonImageUnavailableServing ||
		len(parts) != 1 || parts[0].(map[string]any)["code"] != appv1alpha1.DeployReasonImageNotFound {
		t.Errorf("GraphQL image_pull_failed = %v, want message %q worded as %s with its cause as a part", gqlDetails, message, appv1alpha1.DeployReasonImageUnavailableServing)
	}

	mcpRes, err := mcpSessionAs(t, srv, "user-x").CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "list_events",
		Arguments: map[string]any{"serviceId": "web", "eventTypes": []string{events.TypeImagePullFailed}, "startTime": "2026-11-01T00:00:00Z"},
	})
	if err != nil || mcpRes.IsError || len(mcpRes.Content) == 0 {
		t.Fatalf("MCP list_events: res=%+v err=%v", mcpRes, err)
	}
	arrayPart, _, _ := strings.Cut(mcpRes.Content[0].(*mcp.TextContent).Text, "\n\n")
	var mcpList []wireEvent
	if err := json.Unmarshal([]byte(arrayPart), &mcpList); err != nil || len(mcpList) != 1 || fmt.Sprint(mcpList[0].Details) != fmt.Sprint(details) {
		t.Errorf("MCP list_events = %+v (%v), want %+v", mcpList, err, details)
	}
	if one := callGetServiceEvent(t, srv, rest[0].Event.ID); fmt.Sprint(one.Details) != fmt.Sprint(details) {
		t.Errorf("MCP get_service_event = %+v, want %+v", one.Details, details)
	}
}

// TestInitialDeployHookEventsSurfaceParity pins w33/m750: REST list-events and
// retrieve-event, GraphQL serviceEvents and serviceEvent, and MCP list_events
// and get_service_event all project initial_deploy_hook_started and
// initial_deploy_hook_ended with Render's required details.deployId (and zero
// extra REST/MCP keys), while webhooks.EventTypes continues to exclude both.
func TestInitialDeployHookEventsSurfaceParity(t *testing.T) {
	startedAt := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	endedAt := startedAt.Add(15 * time.Second)
	const deployID = "dep-0123456789abcdefghij"

	fake := &fakeEventStore{rows: []store.ServiceEventRow{
		{
			Key: "fact:deploy:" + deployID + ":initial_deploy_hook_ended", At: endedAt,
			Source: store.EventSourceFact, FactType: string(store.EventFactInitialDeployHookEnded),
			DeployID: deployID, FactStatus: store.EventStatusSucceeded,
		},
		{
			Key: "fact:deploy:" + deployID + ":initial_deploy_hook_started", At: startedAt,
			Source: store.EventSourceFact, FactType: string(store.EventFactInitialDeployHookStarted),
			DeployID: deployID,
		},
	}}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})

	// --- REST list-events & retrieve-event ------------------------------------
	res := do(t, h, "GET", "/v1/services/web/events?type=initial_deploy_hook_started,initial_deploy_hook_ended&startTime=2026-12-01T00:00:00Z", testToken, "")
	var rest []restEvent
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &rest) != nil || len(rest) != 2 {
		t.Fatalf("REST list: %d %s", res.Code, res.Body.String())
	}
	wantTypes := []string{events.TypeInitialDeployHookEnded, events.TypeInitialDeployHookStarted}
	wantTimes := []string{endedAt.Format(time.RFC3339), startedAt.Format(time.RFC3339)}
	for i, wantType := range wantTypes {
		ev := rest[i].Event
		if ev.Type != wantType || ev.Timestamp != wantTimes[i] || ev.ServiceID != "srv-1" {
			t.Errorf("REST[%d] = %+v, want type=%s ts=%s serviceId=srv-1", i, ev, wantType, wantTimes[i])
		}
		if len(ev.Details) != 1 || ev.Details["deployId"] != deployID {
			t.Errorf("REST[%d] details = %+v, want strictly {deployId:%q}", i, ev.Details, deployID)
		}
		got := do(t, h, "GET", "/v1/events/"+ev.ID, testToken, "")
		var one wireEvent
		if got.Code != http.StatusOK || json.Unmarshal(got.Body.Bytes(), &one) != nil {
			t.Fatalf("REST retrieve[%d]: %d %s", i, got.Code, got.Body.String())
		}
		if one.ID != ev.ID || one.Type != ev.Type || one.Timestamp != ev.Timestamp || one.ServiceID != ev.ServiceID || len(one.Details) != 1 || one.Details["deployId"] != deployID {
			t.Errorf("REST retrieve[%d] = %+v, want %+v", i, one, ev)
		}
	}

	// --- GraphQL serviceEvents & serviceEvent ---------------------------------
	gqlList := gql(t, h, `{ serviceEvents(serviceId: "web", type: "initial_deploy_hook_started,initial_deploy_hook_ended", startTime: "2026-12-01T00:00:00Z") { id type timestamp serviceId details { deployId status } } }`)["serviceEvents"].([]any)
	if len(gqlList) != 2 {
		t.Fatalf("GraphQL list = %d, want 2", len(gqlList))
	}
	wantStatuses := []any{store.EventStatusSucceeded, ""}
	for i, raw := range gqlList {
		item := raw.(map[string]any)
		det := item["details"].(map[string]any)
		if item["id"] != rest[i].Event.ID || item["type"] != rest[i].Event.Type || item["timestamp"] != rest[i].Event.Timestamp || item["serviceId"] != rest[i].Event.ServiceID {
			t.Errorf("GraphQL list[%d] = %+v, want match REST %+v", i, item, rest[i].Event)
		}
		if det["deployId"] != deployID || (det["status"] != wantStatuses[i] && !(wantStatuses[i] == "" && det["status"] == nil)) {
			t.Errorf("GraphQL list[%d] details = %+v, want deployId=%q status=%v", i, det, deployID, wantStatuses[i])
		}
		gqlOne := gql(t, h, fmt.Sprintf(`{ serviceEvent(id: %q) { id type timestamp serviceId details { deployId status } } }`, rest[i].Event.ID))["serviceEvent"].(map[string]any)
		gqlOneDet := gqlOne["details"].(map[string]any)
		if gqlOne["id"] != rest[i].Event.ID || gqlOne["type"] != rest[i].Event.Type || gqlOneDet["deployId"] != deployID {
			t.Errorf("GraphQL serviceEvent[%d] = %+v, want match REST %+v", i, gqlOne, rest[i].Event)
		}
	}

	// --- MCP list_events & get_service_event ----------------------------------
	mcpRes, err := mcpSessionAs(t, srv, "user-x").CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_events",
		Arguments: map[string]any{
			"serviceId":  "web",
			"eventTypes": []string{events.TypeInitialDeployHookStarted, events.TypeInitialDeployHookEnded},
			"startTime":  "2026-12-01T00:00:00Z",
		},
	})
	if err != nil || mcpRes.IsError || len(mcpRes.Content) == 0 {
		t.Fatalf("MCP list_events: res=%+v err=%v", mcpRes, err)
	}
	arrayPart, _, _ := strings.Cut(mcpRes.Content[0].(*mcp.TextContent).Text, "\n\n")
	var mcpList []wireEvent
	if err := json.Unmarshal([]byte(arrayPart), &mcpList); err != nil || len(mcpList) != 2 {
		t.Fatalf("decode MCP list_events %q: %v", arrayPart, err)
	}
	for i := range rest {
		if mcpList[i].ID != rest[i].Event.ID || mcpList[i].Type != rest[i].Event.Type || mcpList[i].Timestamp != rest[i].Event.Timestamp ||
			mcpList[i].ServiceID != rest[i].Event.ServiceID || len(mcpList[i].Details) != 1 || mcpList[i].Details["deployId"] != deployID {
			t.Errorf("MCP list_events[%d] = %+v, want match REST %+v", i, mcpList[i], rest[i].Event)
		}
		one := callGetServiceEvent(t, srv, rest[i].Event.ID)
		if one.ID != rest[i].Event.ID || one.Type != rest[i].Event.Type || len(one.Details) != 1 || one.Details["deployId"] != deployID {
			t.Errorf("MCP get_service_event[%d] = %+v, want match REST %+v", i, one, rest[i].Event)
		}
	}

	// Render's 68-value webhook eventFilter enum excludes both hook event types.
	for _, excluded := range []string{events.TypeInitialDeployHookStarted, events.TypeInitialDeployHookEnded} {
		for _, wt := range webhooks.EventTypes {
			if wt == excluded {
				t.Errorf("webhooks.EventTypes must exclude %q (matches Render's webhook enum)", excluded)
			}
		}
	}
}

// TestPreDeployEndedAndDeployEndedReasonsSurfaceParity pins w33/m751: REST
// list-events and retrieve-event, GraphQL serviceEvents and serviceEvent, and
// MCP list_events and get_service_event all emit identical structured reasons
// (nonZeroExit, oomKilled.memoryLimit resolved from the service's tier,
// timedOutSeconds, newDeploy) for pre_deploy_ended and pre_deploy_failed
// deploy_ended events, beside build_failed's buildFailed and failure (w6/396)
// and legacy pre-0332 rows' empty reason. An update_failed rollout reads as
// Render's (read live, w37/058, docs/render-artifacts/service-events.md): a
// start command that exited 1 names its status with no earlyExit, one that
// exited 0 is earlyExit alone, and a release killed for memory is oomKilled
// alone.
func TestPreDeployEndedAndDeployEndedReasonsSurfaceParity(t *testing.T) {
	baseAt := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	exit0, exit1, exit137 := int32(0), int32(1), int32(137)

	app := eventsApp()
	app.Spec.Tier = "standard" // 2Gi memory limit

	fake := &fakeEventStore{rows: []store.ServiceEventRow{
		{
			Key: "fact:deploy:dep-exit:pre_deploy_ended", At: baseAt,
			Source: store.EventSourceFact, FactType: string(store.EventFactPreDeployEnded),
			DeployID: "dep-exit", FactStatus: store.EventStatusFailed,
			PreDeployEnd: store.DeployEnd{ExitCode: &exit1},
		},
		{
			Key: "fact:deploy:dep-oom:pre_deploy_ended", At: baseAt.Add(-time.Minute),
			Source: store.EventSourceFact, FactType: string(store.EventFactPreDeployEnded),
			DeployID: "dep-oom", FactStatus: store.EventStatusFailed,
			PreDeployEnd: store.DeployEnd{ExitCode: &exit137, OOMKilled: true},
		},
		{
			Key: "fact:deploy:dep-timeout:pre_deploy_ended", At: baseAt.Add(-2 * time.Minute),
			Source: store.EventSourceFact, FactType: string(store.EventFactPreDeployEnded),
			DeployID: "dep-timeout", FactStatus: store.EventStatusFailed,
			PreDeployEnd: store.DeployEnd{TimedOutSeconds: 1800},
		},
		{
			Key: "fact:deploy:dep-cancel:pre_deploy_ended", At: baseAt.Add(-3 * time.Minute),
			Source: store.EventSourceFact, FactType: string(store.EventFactPreDeployEnded),
			DeployID: "dep-cancel", FactStatus: store.EventStatusCanceled,
			CancelReason: "Superseded by dep-next",
		},
		{
			Key: "fact:deploy:dep-legacy:pre_deploy_ended", At: baseAt.Add(-4 * time.Minute),
			Source: store.EventSourceFact, FactType: string(store.EventFactPreDeployEnded),
			DeployID: "dep-legacy", FactStatus: store.EventStatusFailed,
		},
		{
			Key: "dep-exit:ended", At: baseAt.Add(-5 * time.Minute),
			Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: "dep-exit", Status: store.DeployPreDeployFailed, PreDeployStatus: store.PreDeployFailed,
			PreDeployEnd: store.DeployEnd{ExitCode: &exit1},
		},
		{
			Key: "dep-oom:ended", At: baseAt.Add(-6 * time.Minute),
			Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: "dep-oom", Status: store.DeployPreDeployFailed, PreDeployStatus: store.PreDeployFailed,
			PreDeployEnd: store.DeployEnd{ExitCode: &exit137, OOMKilled: true},
		},
		{
			Key: "dep-timeout:ended", At: baseAt.Add(-7 * time.Minute),
			Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: "dep-timeout", Status: store.DeployPreDeployFailed, PreDeployStatus: store.PreDeployFailed,
			PreDeployEnd: store.DeployEnd{TimedOutSeconds: 1800},
		},
		{
			Key: "dep-build000000000000000:ended", At: baseAt.Add(-8 * time.Minute),
			Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: "dep-build000000000000000", Status: store.DeployBuildFailed,
			End: store.DeployEnd{ExitCode: &exit1},
		},
		{
			Key: "dep-crash:ended", At: baseAt.Add(-9 * time.Minute),
			Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: "dep-crash", Status: store.DeployUpdateFailed,
			End: store.DeployEnd{ExitCode: &exit1},
		},
		{
			Key: "dep-clean:ended", At: baseAt.Add(-10 * time.Minute),
			Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: "dep-clean", Status: store.DeployUpdateFailed,
			End: store.DeployEnd{ExitCode: &exit0},
		},
		{
			Key: "dep-memory:ended", At: baseAt.Add(-11 * time.Minute),
			Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
			DeployID: "dep-memory", Status: store.DeployUpdateFailed,
			End: store.DeployEnd{ExitCode: &exit137, OOMKilled: true},
		},
	}}
	base := &core.Base{Client: fakeClient(app), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})

	wantRESTReason := []string{
		`{"failure":{"evicted":false,"nonZeroExit":1}}`,
		`{"failure":{"evicted":false,"nonZeroExit":137,"oomKilled":{"memoryLimit":"2Gi"}}}`,
		`{"failure":{"evicted":false,"timedOutSeconds":1800}}`,
		`{"newDeploy":{"id":"dep-next"}}`,
		`{}`,
		`{"failure":{"evicted":false,"nonZeroExit":1}}`,
		`{"failure":{"evicted":false,"nonZeroExit":137,"oomKilled":{"memoryLimit":"2Gi"}}}`,
		`{"failure":{"evicted":false,"timedOutSeconds":1800}}`,
		// The failed build's exit, in words beside its failure (w6/396).
		`{"buildFailed":{"id":"Exited with status 1"},"failure":{"evicted":false,"nonZeroExit":1}}`,
		// The rollouts (w37/058).
		`{"failure":{"evicted":false,"nonZeroExit":1}}`,
		`{"failure":{"earlyExit":true,"evicted":false}}`,
		`{"failure":{"evicted":false,"oomKilled":{"memoryLimit":"2Gi"}}}`,
	}

	mustMarshal := func(v any) string {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	// --- REST list-events & retrieve-event ------------------------------------
	res := do(t, h, "GET", "/v1/services/web/events?type=pre_deploy_ended,deploy_ended&startTime=2026-12-01T00:00:00Z", testToken, "")
	var rest []restEvent
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &rest) != nil || len(rest) != len(wantRESTReason) {
		t.Fatalf("REST list: %d %s", res.Code, res.Body.String())
	}
	for i, want := range wantRESTReason {
		if got := mustMarshal(rest[i].Event.Details["reason"]); got != want {
			t.Errorf("REST list[%d] (%s) reason = %s, want %s", i, rest[i].Event.Type, got, want)
		}
		got := do(t, h, "GET", "/v1/events/"+rest[i].Event.ID, testToken, "")
		var one wireEvent
		if got.Code != http.StatusOK || json.Unmarshal(got.Body.Bytes(), &one) != nil {
			t.Fatalf("REST retrieve[%d]: %d %s", i, got.Code, got.Body.String())
		}
		if gotReason := mustMarshal(one.Details["reason"]); gotReason != want {
			t.Errorf("REST retrieve[%d] (%s) reason = %s, want %s", i, one.Type, gotReason, want)
		}
	}

	// --- GraphQL serviceEvents & serviceEvent ---------------------------------
	const reasonFields = `{ buildFailed { id } newDeploy { id } failure { earlyExit evicted nonZeroExit timedOutSeconds oomKilled { memoryLimit } } }`
	gqlList := gql(t, h, `{ serviceEvents(serviceId: "web", type: "pre_deploy_ended,deploy_ended", startTime: "2026-12-01T00:00:00Z") { id type details { reason `+reasonFields+` } } }`)["serviceEvents"].([]any)
	if len(gqlList) != len(wantRESTReason) {
		t.Fatalf("GraphQL list = %d, want %d", len(gqlList), len(wantRESTReason))
	}
	checkGQLReason := func(label string, i int, reason map[string]any) {
		t.Helper()
		var want map[string]any
		if err := json.Unmarshal([]byte(wantRESTReason[i]), &want); err != nil {
			t.Fatal(err)
		}
		wantFail, _ := want["failure"].(map[string]any)
		gotFail, _ := reason["failure"].(map[string]any)
		if (wantFail == nil) != (gotFail == nil) {
			t.Errorf("%s[%d] failure = %v, want %v", label, i, gotFail, wantFail)
		} else if wantFail != nil {
			if gotFail["earlyExit"] != wantFail["earlyExit"] {
				t.Errorf("%s[%d] failure.earlyExit = %v, want %v", label, i, gotFail["earlyExit"], wantFail["earlyExit"])
			}
			if gotFail["nonZeroExit"] != wantFail["nonZeroExit"] || gotFail["timedOutSeconds"] != wantFail["timedOutSeconds"] {
				t.Errorf("%s[%d] failure = %v, want %v", label, i, gotFail, wantFail)
			}
			wantOOM, _ := wantFail["oomKilled"].(map[string]any)
			gotOOM, _ := gotFail["oomKilled"].(map[string]any)
			if (wantOOM == nil) != (gotOOM == nil) || (wantOOM != nil && gotOOM["memoryLimit"] != wantOOM["memoryLimit"]) {
				t.Errorf("%s[%d] failure.oomKilled = %v, want %v", label, i, gotOOM, wantOOM)
			}
		}
		for _, idKey := range []string{"newDeploy", "buildFailed"} {
			wantObj, _ := want[idKey].(map[string]any)
			gotObj, _ := reason[idKey].(map[string]any)
			if (wantObj == nil) != (gotObj == nil) || (wantObj != nil && gotObj["id"] != wantObj["id"]) {
				t.Errorf("%s[%d] %s = %v, want %v", label, i, idKey, gotObj, wantObj)
			}
		}
	}
	for i, raw := range gqlList {
		det := raw.(map[string]any)["details"].(map[string]any)
		checkGQLReason("GraphQL list", i, det["reason"].(map[string]any))

		gqlOne := gql(t, h, fmt.Sprintf(`{ serviceEvent(id: %q) { details { reason %s } } }`, rest[i].Event.ID, reasonFields))["serviceEvent"].(map[string]any)
		checkGQLReason("GraphQL serviceEvent", i, gqlOne["details"].(map[string]any)["reason"].(map[string]any))
	}

	// --- MCP list_events & get_service_event ----------------------------------
	mcpRes, err := mcpSessionAs(t, srv, "user-x").CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_events",
		Arguments: map[string]any{
			"serviceId":  "web",
			"eventTypes": []string{events.TypePreDeployEnded, events.TypeDeployEnded},
			"startTime":  "2026-12-01T00:00:00Z",
		},
	})
	if err != nil || mcpRes.IsError || len(mcpRes.Content) == 0 {
		t.Fatalf("MCP list_events: res=%+v err=%v", mcpRes, err)
	}
	arrayPart, _, _ := strings.Cut(mcpRes.Content[0].(*mcp.TextContent).Text, "\n\n")
	var mcpList []wireEvent
	if err := json.Unmarshal([]byte(arrayPart), &mcpList); err != nil || len(mcpList) != len(wantRESTReason) {
		t.Fatalf("decode MCP list_events %q: %v", arrayPart, err)
	}
	for i, want := range wantRESTReason {
		if got := mustMarshal(mcpList[i].Details["reason"]); got != want {
			t.Errorf("MCP list_events[%d] reason = %s, want %s", i, got, want)
		}
		one := callGetServiceEvent(t, srv, rest[i].Event.ID)
		if got := mustMarshal(one.Details["reason"]); got != want {
			t.Errorf("MCP get_service_event[%d] reason = %s, want %s", i, got, want)
		}
	}
}

// w33/m752, w37/034: REST (list-events & retrieve-event webhook hydration),
// GraphQL (serviceEvents & serviceEvent), and MCP (list_events &
// get_service_event) agree on autoscaling_started currentCPU/targetCPU/
// currentMemory/targetMemory integers (including 0%) and omit all four on
// autoscaling_ended and legacy rows, while GraphQL exposes Render's typed
// autoscalingReason { direction resource } on both autoscaling_started and
// autoscaling_ended without altering Render's REST/MCP Autoscaling Ended schema.
func TestAutoscalingStartedMetricsSurfaceParity(t *testing.T) {
	baseAt := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	one, two, three := int32(1), int32(2), int32(3)

	fake := &fakeEventStore{rows: []store.ServiceEventRow{
		{
			Key: "fact:autoscaling:srv:t1:started", At: baseAt,
			Source: store.EventSourceFact, FactType: string(store.EventFactAutoscalingStarted),
			FromCount: &one, ToCount: &three,
			CurrentCPU: new(int32(85)), TargetCPU: new(int32(70)),
			CurrentMemory: new(int32(92)), TargetMemory: new(int32(80)),
		},
		{
			Key: "fact:autoscaling:srv:t2:started", At: baseAt.Add(-time.Minute),
			Source: store.EventSourceFact, FactType: string(store.EventFactAutoscalingStarted),
			FromCount: &three, ToCount: &one,
			CurrentCPU: new(int32(0)), TargetCPU: new(int32(70)),
		},
		{
			Key: "fact:autoscaling:srv:t3:started", At: baseAt.Add(-2 * time.Minute),
			Source: store.EventSourceFact, FactType: string(store.EventFactAutoscalingStarted),
			FromCount: &one, ToCount: &two,
			CurrentMemory: new(int32(88)), TargetMemory: new(int32(60)),
		},
		{
			Key: "fact:autoscaling:srv:t4:started", At: baseAt.Add(-3 * time.Minute),
			Source: store.EventSourceFact, FactType: string(store.EventFactAutoscalingStarted),
			FromCount: &one, ToCount: &two,
		},
		{
			Key: "fact:autoscaling:srv:t1:ended", At: baseAt.Add(-4 * time.Minute),
			Source: store.EventSourceFact, FactType: string(store.EventFactAutoscalingEnded),
			FromCount: &one, ToCount: &three,
			CurrentCPU: new(int32(85)), TargetCPU: new(int32(70)),
		},
		{
			Key: "fact:autoscaling:srv:t2:ended", At: baseAt.Add(-5 * time.Minute),
			Source: store.EventSourceFact, FactType: string(store.EventFactAutoscalingEnded),
			FromCount: &three, ToCount: &one,
			CurrentCPU: new(int32(0)), TargetCPU: new(int32(70)),
		},
		{
			Key: "fact:autoscaling:srv:t3:ended", At: baseAt.Add(-6 * time.Minute),
			Source: store.EventSourceFact, FactType: string(store.EventFactAutoscalingEnded),
			FromCount: &one, ToCount: &two,
			CurrentMemory: new(int32(88)), TargetMemory: new(int32(60)),
		},
		{
			Key: "fact:autoscaling:srv:t4:ended", At: baseAt.Add(-7 * time.Minute),
			Source: store.EventSourceFact, FactType: string(store.EventFactAutoscalingEnded),
			FromCount: &one, ToCount: &two,
		},
	}}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})

	wantDetails := []map[string]any{
		{"fromInstances": float64(1), "toInstances": float64(3), "currentCPU": float64(85), "targetCPU": float64(70), "currentMemory": float64(92), "targetMemory": float64(80)},
		{"fromInstances": float64(3), "toInstances": float64(1), "currentCPU": float64(0), "targetCPU": float64(70)},
		{"fromInstances": float64(1), "toInstances": float64(2), "currentMemory": float64(88), "targetMemory": float64(60)},
		{"fromInstances": float64(1), "toInstances": float64(2)},
		{"fromInstances": float64(1), "toInstances": float64(3)},
		{"fromInstances": float64(3), "toInstances": float64(1)},
		{"fromInstances": float64(1), "toInstances": float64(2)},
		{"fromInstances": float64(1), "toInstances": float64(2)},
	}
	wantReasons := []map[string]any{
		{"direction": events.AutoscalingDirectionAboveTarget, "resource": events.AutoscalingResourceCPU},
		{"direction": events.AutoscalingDirectionBelowTarget, "resource": events.AutoscalingResourceAllMetrics},
		{"direction": events.AutoscalingDirectionAboveTarget, "resource": events.AutoscalingResourceMemory},
		nil,
		{"direction": events.AutoscalingDirectionAboveTarget, "resource": events.AutoscalingResourceCPU},
		{"direction": events.AutoscalingDirectionBelowTarget, "resource": events.AutoscalingResourceAllMetrics},
		{"direction": events.AutoscalingDirectionAboveTarget, "resource": events.AutoscalingResourceMemory},
		nil,
	}

	checkWire := func(label string, i int, got map[string]any) {
		t.Helper()
		want := wantDetails[i]
		if len(got) != len(want) {
			t.Errorf("%s[%d] details = %v, want %v", label, i, got, want)
			return
		}
		for k, wv := range want {
			if gv, ok := got[k]; !ok || gv != wv {
				t.Errorf("%s[%d] details[%q] = %v (present=%v), want %v", label, i, k, gv, ok, wv)
			}
		}
	}

	// --- REST list-events & retrieve-event (webhook hydration) ----------------
	res := do(t, h, "GET", "/v1/services/web/events?type=autoscaling_started,autoscaling_ended&startTime=2026-12-01T00:00:00Z", testToken, "")
	var rest []restEvent
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &rest) != nil || len(rest) != len(wantDetails) {
		t.Fatalf("REST list: %d %s", res.Code, res.Body.String())
	}
	for i := range wantDetails {
		checkWire("REST list", i, rest[i].Event.Details)
		got := do(t, h, "GET", "/v1/events/"+rest[i].Event.ID, testToken, "")
		var oneEv wireEvent
		if got.Code != http.StatusOK || json.Unmarshal(got.Body.Bytes(), &oneEv) != nil {
			t.Fatalf("REST retrieve[%d]: %d %s", i, got.Code, got.Body.String())
		}
		checkWire("REST retrieve", i, oneEv.Details)
	}

	// --- GraphQL serviceEvents & serviceEvent ---------------------------------
	const fields = `{ fromCount toCount currentCPU targetCPU currentMemory targetMemory autoscalingReason { direction resource } }`
	gqlList := gql(t, h, `{ serviceEvents(serviceId: "web", type: "autoscaling_started,autoscaling_ended", startTime: "2026-12-01T00:00:00Z") { id type details `+fields+` } }`)["serviceEvents"].([]any)
	if len(gqlList) != len(wantDetails) {
		t.Fatalf("GraphQL list = %d, want %d", len(gqlList), len(wantDetails))
	}
	checkGQL := func(label string, i int, det map[string]any) {
		t.Helper()
		want := wantDetails[i]
		if det["fromCount"] != want["fromInstances"] || det["toCount"] != want["toInstances"] {
			t.Errorf("%s[%d] counts = (%v, %v), want (%v, %v)", label, i, det["fromCount"], det["toCount"], want["fromInstances"], want["toInstances"])
		}
		for _, key := range []string{"currentCPU", "targetCPU", "currentMemory", "targetMemory"} {
			if det[key] != want[key] {
				t.Errorf("%s[%d] %s = %v, want %v", label, i, key, det[key], want[key])
			}
		}
		wantReason := wantReasons[i]
		gotReason := det["autoscalingReason"]
		if wantReason == nil {
			if gotReason != nil {
				t.Errorf("%s[%d] autoscalingReason = %v, want nil", label, i, gotReason)
			}
		} else {
			gotMap, ok := gotReason.(map[string]any)
			if !ok || gotMap["direction"] != wantReason["direction"] || gotMap["resource"] != wantReason["resource"] {
				t.Errorf("%s[%d] autoscalingReason = %v, want %v", label, i, gotReason, wantReason)
			}
		}
	}
	for i, raw := range gqlList {
		checkGQL("GraphQL list", i, raw.(map[string]any)["details"].(map[string]any))
		gqlOne := gql(t, h, fmt.Sprintf(`{ serviceEvent(id: %q) { details %s } }`, rest[i].Event.ID, fields))["serviceEvent"].(map[string]any)
		checkGQL("GraphQL serviceEvent", i, gqlOne["details"].(map[string]any))
	}

	// --- MCP list_events & get_service_event ----------------------------------
	mcpRes, err := mcpSessionAs(t, srv, "user-x").CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_events",
		Arguments: map[string]any{
			"serviceId":  "web",
			"eventTypes": []string{events.TypeAutoscalingStarted, events.TypeAutoscalingEnded},
			"startTime":  "2026-12-01T00:00:00Z",
		},
	})
	if err != nil || mcpRes.IsError || len(mcpRes.Content) == 0 {
		t.Fatalf("MCP list_events: res=%+v err=%v", mcpRes, err)
	}
	arrayPart, _, _ := strings.Cut(mcpRes.Content[0].(*mcp.TextContent).Text, "\n\n")
	var mcpList []wireEvent
	if err := json.Unmarshal([]byte(arrayPart), &mcpList); err != nil || len(mcpList) != len(wantDetails) {
		t.Fatalf("decode MCP list_events %q: %v", arrayPart, err)
	}
	for i := range wantDetails {
		checkWire("MCP list_events", i, mcpList[i].Details)
		oneEv := callGetServiceEvent(t, srv, rest[i].Event.ID)
		checkWire("MCP get_service_event", i, oneEv.Details)
	}
}
