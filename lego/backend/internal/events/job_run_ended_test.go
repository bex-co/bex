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

package events

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A job_run_ended feed event names the finished job: the feed stores the
// jobs service's fact (source key JobRunEndedKey) with a "fact:" prefix, and
// the projection must read the id back through that prefix. REST and MCP
// share toRenderEvent, so this pins both surfaces' jobId.
func TestJobRunEndedCarriesTheFinishedJob(t *testing.T) {
	// Built by the real writer, not a hand-written string: the projection
	// must agree with the verb that recorded the fact.
	feedKey := "fact:" + store.JobRunEndedKey("job-1")
	for _, tc := range []struct {
		name string
		key  string
		want string
	}{
		{"recorded fact", feedKey, "job-1"},
		{"empty id manufactures nothing", "fact:job::run_ended", ""},
		{"another fact shape manufactures nothing", "fact:cron:srv-1:nightly-1:ended", ""},
		{"unprefixed source key still reads", "job:job-2:run_ended", "job-2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := store.ServiceEventRow{
				Key: tc.key, At: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
				Source: store.EventSourceFact, FactType: TypeJobRunEnded,
				FactStatus: store.EventStatusSucceeded,
			}
			ev := view(row, "srv-1")
			if ev.Type != TypeJobRunEnded {
				t.Fatalf("type = %q, want %q", ev.Type, TypeJobRunEnded)
			}
			if ev.Details.JobID != tc.want {
				t.Errorf("Details.JobID = %q, want %q", ev.Details.JobID, tc.want)
			}
			if got := toRenderEvent(ev).Details.JobID; got != tc.want {
				t.Errorf("render jobId = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestJobRunEndedFailureReasonAcrossSurfaces pins w38/m1052: failed
// job_run_ended events expose Render's structured FailureReason (nonZeroExit,
// oomKilled.memoryLimit, evicted/evictionReason, timedOutSeconds: 2592000)
// identically across REST list, GET /v1/events/{eventId} (webhook hydration),
// MCP (list_events, list_service_events, get_service_event), and GraphQL
// (serviceEvents, serviceEvent), without leaking internal reasonCode on REST/MCP,
// while legacy/succeeded/canceled rows omit reason.
func TestJobRunEndedFailureReasonAcrossSurfaces(t *testing.T) {
	exit7 := int32(7)
	exit137 := int32(137)
	const evictReason = "Size of ephemeral filesystem exceeded the limit of 1GB."
	for _, tc := range []struct {
		name              string
		status            string
		reasonCode        string
		exitCode          *int32
		memoryLimit       string
		evictionReason    string
		wantReason        string
		wantGQLReasonCode string
		wantGQLExit       any
		wantGQLMemory     string
		wantGQLEvict      string
	}{
		{
			name:              "non-zero exit",
			status:            store.EventStatusFailed,
			reasonCode:        store.EventReasonNonZeroExit,
			exitCode:          &exit7,
			memoryLimit:       "512Mi", // ignored on non-OOM
			wantReason:        `{"evicted":false,"nonZeroExit":7}`,
			wantGQLReasonCode: store.EventReasonNonZeroExit,
			wantGQLExit:       7,
		},
		{
			name:              "oom killed with recorded memory limit",
			status:            store.EventStatusFailed,
			reasonCode:        store.EventReasonOOMKilled,
			exitCode:          &exit137,
			memoryLimit:       "2Gi",
			wantReason:        `{"evicted":false,"oomKilled":{"memoryLimit":"2Gi"}}`,
			wantGQLReasonCode: store.EventReasonOOMKilled,
			wantGQLExit:       137,
			wantGQLMemory:     "2Gi",
		},
		{
			name:              "oom killed without recorded limit",
			status:            store.EventStatusFailed,
			reasonCode:        store.EventReasonOOMKilled,
			exitCode:          &exit137,
			wantReason:        `{"evicted":false,"oomKilled":{"memoryLimit":""}}`,
			wantGQLReasonCode: store.EventReasonOOMKilled,
			wantGQLExit:       137,
		},
		{
			name:              "evicted with reason",
			status:            store.EventStatusFailed,
			reasonCode:        store.EventReasonEvicted,
			evictionReason:    evictReason,
			wantReason:        `{"evicted":true,"evictionReason":"` + evictReason + `"}`,
			wantGQLReasonCode: store.EventReasonEvicted,
			wantGQLEvict:      evictReason,
		},
		{
			name:              "evicted without reason",
			status:            store.EventStatusFailed,
			reasonCode:        store.EventReasonEvicted,
			wantReason:        `{"evicted":true}`,
			wantGQLReasonCode: store.EventReasonEvicted,
		},
		{
			name:              "30-day timeout uses AppJobDeadlineSeconds",
			status:            store.EventStatusFailed,
			reasonCode:        store.EventReasonTimedOut,
			wantReason:        `{"evicted":false,"timedOutSeconds":2592000}`,
			wantGQLReasonCode: store.EventReasonTimedOut,
		},
		{
			name:   "legacy failed without cause omits reason",
			status: store.EventStatusFailed,
		},
		{
			name:        "succeeded omits reason even with stray failure columns",
			status:      store.EventStatusSucceeded,
			reasonCode:  store.EventReasonOOMKilled,
			exitCode:    &exit137,
			memoryLimit: "2Gi",
		},
		{
			name:       "canceled omits reason even with stray failure columns",
			status:     store.EventStatusCanceled,
			reasonCode: store.EventReasonTimedOut,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := sampleApp("web", "srv-web", "tea-a")
			// Service resized to pro (4Gi): must never rewrite recorded OOM limit.
			app.Spec.Tier = "pro"
			row := store.ServiceEventRow{
				Key:               "fact:" + store.JobRunEndedKey("job-0123456789abcdefghij"),
				At:                now,
				Source:            store.EventSourceFact,
				FactType:          TypeJobRunEnded,
				FactStatus:        tc.status,
				ReasonCode:        tc.reasonCode,
				FactExitCode:      tc.exitCode,
				FactMemoryLimit:   tc.memoryLimit,
				JobEvictionReason: tc.evictionReason,
			}
			eventID := ids.Derive(ids.Event, row.Key)
			newSvc := func() *Service {
				st := &hydrationStore{fakeStore: &fakeStore{
					rows:   []store.ServiceEventRow{row},
					lookup: store.ServiceEventLookup{Event: row, ServiceID: "srv-web"},
				}}
				svc := newService(st, app)
				svc.Workspace = hydrationWorkspaces{}
				return svc
			}
			ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user", Method: "session"})
			type wireEvent struct {
				Details struct {
					JobID      string          `json:"jobId"`
					Status     string          `json:"status"`
					Reason     json.RawMessage `json:"reason"`
					ReasonCode string          `json:"reasonCode"`
				} `json:"details"`
			}
			checkWire := func(surface string, w wireEvent) {
				t.Helper()
				if w.Details.JobID != "job-0123456789abcdefghij" || w.Details.Status != tc.status {
					t.Errorf("%s details = %+v, want jobId and status %q", surface, w.Details, tc.status)
				}
				if w.Details.ReasonCode != "" {
					t.Errorf("%s leaked internal reasonCode %q", surface, w.Details.ReasonCode)
				}
				if string(w.Details.Reason) != tc.wantReason {
					t.Errorf("%s reason = %s, want %s", surface, w.Details.Reason, tc.wantReason)
				}
			}

			// 1. REST list: GET /v1/services/{id}/events
			mux := http.NewServeMux()
			newSvc().RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/srv-web/events", nil).WithContext(ctx))
			var restList []struct {
				Event wireEvent `json:"event"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &restList); err != nil || rec.Code != http.StatusOK || len(restList) != 1 {
				t.Fatalf("REST list status %d: %s (%v)", rec.Code, rec.Body, err)
			}
			checkWire("REST list", restList[0].Event)

			// 2. REST single-event hydration: GET /v1/events/{eventId}
			rec = httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+eventID, nil).WithContext(ctx))
			var restOne wireEvent
			if err := json.Unmarshal(rec.Body.Bytes(), &restOne); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("REST get status %d: %s (%v)", rec.Code, rec.Body, err)
			}
			checkWire("REST get", restOne)

			// 3. GraphQL serviceEvents + serviceEvent
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: newSvc().GraphQLQuery()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			checkGQL := func(surface string, details map[string]any) {
				t.Helper()
				if details["status"] != tc.status || details["reasonCode"] != tc.wantGQLReasonCode ||
					details["memoryLimit"] != tc.wantGQLMemory || details["evictionReason"] != tc.wantGQLEvict ||
					details["exitCode"] != tc.wantGQLExit {
					t.Errorf("%s details = %v, want status=%q reasonCode=%q exit=%v mem=%q evict=%q",
						surface, details, tc.status, tc.wantGQLReasonCode, tc.wantGQLExit, tc.wantGQLMemory, tc.wantGQLEvict)
				}
			}
			listRes := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       ctx,
				RequestString: `{serviceEvents(serviceId:"srv-web"){details{status reasonCode exitCode memoryLimit evictionReason}}}`,
			})
			if len(listRes.Errors) > 0 {
				t.Fatal(listRes.Errors)
			}
			checkGQL("GraphQL serviceEvents", listRes.Data.(map[string]any)["serviceEvents"].([]any)[0].(map[string]any)["details"].(map[string]any))

			oneRes := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       ctx,
				RequestString: fmt.Sprintf(`{serviceEvent(id:%q){details{status reasonCode exitCode memoryLimit evictionReason}}}`, eventID),
			})
			if len(oneRes.Errors) > 0 {
				t.Fatal(oneRes.Errors)
			}
			checkGQL("GraphQL serviceEvent", oneRes.Data.(map[string]any)["serviceEvent"].(map[string]any)["details"].(map[string]any))

			// 4. MCP list_events, list_service_events, and get_service_event
			server := mcp.NewServer(&mcp.Implementation{Name: "events", Version: "0"}, nil)
			newSvc().RegisterMCP(server)
			a, b := mcp.NewInMemoryTransports()
			if _, err := server.Connect(ctx, a, nil); err != nil {
				t.Fatal(err)
			}
			session, err := mcp.NewClient(&mcp.Implementation{Name: "events", Version: "0"}, nil).Connect(ctx, b, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = session.Close() })

			called, err := session.CallTool(ctx, &mcp.CallToolParams{
				Name:      "list_events",
				Arguments: map[string]any{"serviceId": "srv-web"},
			})
			if err != nil || called.IsError {
				t.Fatalf("MCP list_events: %v %+v", err, called)
			}
			text, ok := called.Content[0].(*mcp.TextContent)
			if !ok {
				t.Fatalf("MCP list_events content[0] = %T", called.Content[0])
			}
			var mcpEvents []wireEvent
			if err := json.NewDecoder(strings.NewReader(text.Text)).Decode(&mcpEvents); err != nil || len(mcpEvents) != 1 {
				t.Fatalf("MCP list_events = %s (%v)", text.Text, err)
			}
			checkWire("MCP list_events", mcpEvents[0])

			called, err = session.CallTool(ctx, &mcp.CallToolParams{
				Name:      "list_service_events",
				Arguments: map[string]any{"serviceId": "srv-web"},
			})
			if err != nil || called.IsError {
				t.Fatalf("MCP list_service_events: %v %+v", err, called)
			}
			payload, _ := json.Marshal(called.StructuredContent)
			var mcpList struct {
				Events []struct {
					Event wireEvent `json:"event"`
				} `json:"events"`
			}
			if err := json.Unmarshal(payload, &mcpList); err != nil || len(mcpList.Events) != 1 {
				t.Fatalf("MCP list_service_events = %s (%v)", payload, err)
			}
			checkWire("MCP list_service_events", mcpList.Events[0].Event)

			called, err = session.CallTool(ctx, &mcp.CallToolParams{
				Name:      "get_service_event",
				Arguments: map[string]any{"id": eventID},
			})
			if err != nil || called.IsError {
				t.Fatalf("MCP get_service_event: %v %+v", err, called)
			}
			payload, _ = json.Marshal(called.StructuredContent)
			var mcpOne struct {
				Event wireEvent `json:"event"`
			}
			if err := json.Unmarshal(payload, &mcpOne); err != nil {
				t.Fatalf("MCP get_service_event = %s (%v)", payload, err)
			}
			checkWire("MCP get_service_event", mcpOne.Event)

			// 5. Webhook hydration still returns recorded details after service deletion.
			deletedMux := http.NewServeMux()
			deletedSvc := newService(&hydrationStore{fakeStore: &fakeStore{
				lookup: store.ServiceEventLookup{Event: row, ServiceID: "srv-web"},
			}})
			deletedSvc.Workspace = hydrationWorkspaces{}
			deletedSvc.RegisterREST(deletedMux)
			rec = httptest.NewRecorder()
			deletedMux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+eventID, nil).WithContext(ctx))
			var deletedOne wireEvent
			if err := json.Unmarshal(rec.Body.Bytes(), &deletedOne); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("REST get (deleted service) status %d: %s (%v)", rec.Code, rec.Body, err)
			}
			checkWire("REST get (deleted service)", deletedOne)
		})
	}
}
