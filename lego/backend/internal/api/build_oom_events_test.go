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
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w33/m590: a build that ran out of its memory ends with Render's
// build_ended reason.failure.oomKilled.memoryLimit, the same on REST, GraphQL
// and MCP, listed and by id. Every failed build names itself by its bld- id in
// reason.buildFailed.id beside its failure, as Render's does (w6/m1167).
func TestBuildEndedOutOfMemoryReadsTheSameOnEverySurface(t *testing.T) {
	at := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	oom := store.ServiceEventRow{Key: "fact:deploy:dep-oom00000000000000000:build_ended", At: at, Source: store.EventSourceFact,
		FactType: events.TypeBuildEnded, DeployID: "dep-oom00000000000000000", FactStatus: store.EventStatusFailed,
		ReasonCode: store.EventReasonOOMKilled, BuildMemoryLimit: "8G"}
	failed := store.ServiceEventRow{Key: "fact:deploy:dep-crash000000000000000:build_ended", At: at.Add(-time.Hour), Source: store.EventSourceFact,
		FactType: events.TypeBuildEnded, DeployID: "dep-crash000000000000000", FactStatus: store.EventStatusFailed}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: &fakeEventStore{rows: []store.ServiceEventRow{oom, failed}}})

	want := map[string]any{"buildFailed": map[string]any{"id": "bld-oom00000000000000000"},
		"failure": map[string]any{"evicted": false, "oomKilled": map[string]any{"memoryLimit": "8G"}}}
	buildFailed := map[string]any{"buildFailed": map[string]any{"id": "bld-crash000000000000000"}, "failure": map[string]any{"evicted": false}}

	res := do(t, h, http.MethodGet, "/v1/services/web/events?startTime=2026-11-01T00:00:00Z", testToken, "")
	var rest []restEvent
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &rest) != nil || len(rest) != 2 {
		t.Fatalf("REST events: %d %s", res.Code, res.Body.String())
	}
	for i, wantReason := range []map[string]any{want, buildFailed} {
		d := rest[i].Event.Details
		if d["buildStatus"] != "failed" || !reflect.DeepEqual(d["reason"], wantReason) {
			t.Errorf("REST build_ended %d details = %v, want buildStatus failed and reason %v", i, d, wantReason)
		}
		if _, ok := d["reasonCode"]; ok {
			t.Errorf("REST build_ended %d carries bex's reasonCode: %v", i, d)
		}
	}

	// The by-id read, which a webhook receiver makes, through the core REST's
	// GET /v1/events/{id} shares with GraphQL and MCP.
	id := ids.Derive(ids.Event, oom.Key)
	query := fmt.Sprintf(`{ serviceEvent(id: %q) { type details { reasonCode memoryLimit reason { buildFailed { id } failure { evicted oomKilled { memoryLimit } } } } } }`, id)
	gqlEvent, _ := gql(t, h, query)["serviceEvent"].(map[string]any)
	gqlDetails, _ := gqlEvent["details"].(map[string]any)
	if gqlDetails["reasonCode"] != store.EventReasonOOMKilled || gqlDetails["memoryLimit"] != "8G" || !reflect.DeepEqual(gqlDetails["reason"], want) {
		t.Errorf("GraphQL details = %v, want reasonCode oom_killed, memoryLimit 8G and reason %v", gqlDetails, want)
	}

	mcpEvents := callListServiceEvents(t, srv, map[string]any{"serviceId": "web", "startTime": "2026-11-01T00:00:00Z"})
	if len(mcpEvents) != 2 || !reflect.DeepEqual(mcpEvents[0].Event.Details["reason"], want) || !reflect.DeepEqual(mcpEvents[1].Event.Details["reason"], buildFailed) {
		t.Errorf("MCP list_service_events = %+v, want REST's reasons", mcpEvents)
	}
	if got := callGetServiceEvent(t, srv, id); !reflect.DeepEqual(got.Details["reason"], want) {
		t.Errorf("MCP get_service_event details = %v, want reason %v", got.Details, want)
	}
}

// w6/396: a failed build's exit status reads as Render's
// reason.failure.nonZeroExit on its build_ended and on its deploy's
// deploy_ended, and that deploy_ended names the exit in words in
// buildFailed.id ("Cause of failure could not be determined" when the build
// recorded none), the same on REST, GraphQL and MCP, listed and by id.
func TestFailedBuildsExitReadsTheSameOnEverySurface(t *testing.T) {
	at := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	exit := int32(2)
	buildEnded := store.ServiceEventRow{Key: "fact:deploy:dep-c0de0000000000000000:build_ended", At: at, Source: store.EventSourceFact,
		FactType: events.TypeBuildEnded, DeployID: "dep-c0de0000000000000000", FactStatus: store.EventStatusFailed, FactExitCode: &exit}
	deployEnded := store.ServiceEventRow{Key: "dep-c0de0000000000000000:ended", At: at.Add(-time.Minute), Source: store.EventSourceDeploy,
		Phase: store.EventPhaseEnded, DeployID: "dep-c0de0000000000000000", Status: store.DeployBuildFailed, End: store.DeployEnd{ExitCode: &exit}}
	unknown := store.ServiceEventRow{Key: "dep-none0000000000000000:ended", At: at.Add(-time.Hour), Source: store.EventSourceDeploy,
		Phase: store.EventPhaseEnded, DeployID: "dep-none0000000000000000", Status: store.DeployBuildFailed}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: &fakeEventStore{rows: []store.ServiceEventRow{buildEnded, deployEnded, unknown}}})

	failure := map[string]any{"evicted": false, "nonZeroExit": float64(2)}
	want := []map[string]any{
		{"buildFailed": map[string]any{"id": "bld-c0de0000000000000000"}, "failure": failure},
		{"buildFailed": map[string]any{"id": "Exited with status 2"}, "failure": failure},
		{"buildFailed": map[string]any{"id": "Cause of failure could not be determined"}, "failure": map[string]any{"evicted": false}},
	}

	res := do(t, h, http.MethodGet, "/v1/services/web/events?startTime=2026-12-01T00:00:00Z", testToken, "")
	var rest []restEvent
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &rest) != nil || len(rest) != len(want) {
		t.Fatalf("REST events: %d %s", res.Code, res.Body.String())
	}
	mcpEvents := callListServiceEvents(t, srv, map[string]any{"serviceId": "web", "startTime": "2026-12-01T00:00:00Z"})
	if len(mcpEvents) != len(want) {
		t.Fatalf("MCP list_service_events = %+v, want %d events", mcpEvents, len(want))
	}
	for i, row := range []store.ServiceEventRow{buildEnded, deployEnded, unknown} {
		if got := rest[i].Event.Details["reason"]; !reflect.DeepEqual(got, want[i]) {
			t.Errorf("REST %s reason = %v, want %v", rest[i].Event.Type, got, want[i])
		}
		if got := mcpEvents[i].Event.Details["reason"]; !reflect.DeepEqual(got, want[i]) {
			t.Errorf("MCP list_service_events %s reason = %v, want %v", mcpEvents[i].Event.Type, got, want[i])
		}
		id := ids.Derive(ids.Event, row.Key)
		if got := callGetServiceEvent(t, srv, id); !reflect.DeepEqual(got.Details["reason"], want[i]) {
			t.Errorf("MCP get_service_event %s reason = %v, want %v", got.Type, got.Details["reason"], want[i])
		}
		query := fmt.Sprintf(`{ serviceEvent(id: %q) { type details { reason { buildFailed { id } failure { evicted nonZeroExit } } } } }`, id)
		gqlEvent, _ := gql(t, h, query)["serviceEvent"].(map[string]any)
		gqlDetails, _ := gqlEvent["details"].(map[string]any)
		gqlReason, _ := gqlDetails["reason"].(map[string]any)
		if f, _ := gqlReason["failure"].(map[string]any); f != nil && f["nonZeroExit"] == nil {
			delete(f, "nonZeroExit") // GraphQL selects the member, null when unset
		}
		if !reflect.DeepEqual(gqlReason, want[i]) {
			t.Errorf("GraphQL %v reason = %v, want %v", gqlEvent["type"], gqlReason, want[i])
		}
	}
}
