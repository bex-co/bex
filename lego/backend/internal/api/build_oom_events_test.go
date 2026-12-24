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
