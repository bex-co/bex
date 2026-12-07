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
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestServerFailedHealthCheckRestartAgreesOnEverySurface is w5/m816 t003: one
// server_failed of an instance the platform restarted for its failing health
// check reads as Render's failureReason {evicted: false, unhealthy,
// nonZeroExit} with the instance's id on REST and MCP, and as reasonCode
// health_check_restart with unhealthy, exitCode and instanceId on GraphQL. A
// webhook's receiver reads the same event by id, through the same lookup. A
// process that answered the restart with 0 has no nonZeroExit.
func TestServerFailedHealthCheckRestartAgreesOnEverySurface(t *testing.T) {
	const result = "HTTP health check failed: dial tcp 10.0.0.7:10000: connect: connection refused"
	instance := ids.ServiceInstanceID("srv-d0cjkelq67qs70c2pugg", "web-7d9f5c-abcde")
	sigkill := int32(137)
	for _, tc := range []struct {
		name    string
		exit    *int32
		message string
		want    string
	}{
		{"exit 137 with the check's result", &sigkill, result,
			`{"evicted":false,"nonZeroExit":137,"unhealthy":"` + result + `"}`},
		{"exit 0, no result recorded", nil, "",
			`{"evicted":false,"unhealthy":"` + unhealthyMessage + `"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := store.ServiceEventRow{
				Key: "fact:unhealthy:app-1:web-7d9f5c-abcde:1", At: now, Source: store.EventSourceFact, FactType: TypeServerFailed,
				ReasonCode: store.EventReasonHealthCheckRestart, InstanceID: instance, FactExitCode: tc.exit, ServerFailedMessage: tc.message,
			}
			eventID := ids.Derive(ids.Event, row.Key)
			newSvc := func() *Service {
				svc := newService(&hydrationStore{fakeStore: &fakeStore{lookup: store.ServiceEventLookup{Event: row, ServiceID: ids.New(ids.Service)}}})
				svc.Workspace = hydrationWorkspaces{}
				return svc
			}
			ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user", Method: "session"})
			type event struct {
				Type    string `json:"type"`
				Details struct {
					InstanceID string          `json:"instanceID"`
					Reason     json.RawMessage `json:"reason"`
				} `json:"details"`
			}
			check := func(surface string, got event) {
				t.Helper()
				if got.Type != TypeServerFailed || got.Details.InstanceID != instance || string(got.Details.Reason) != tc.want {
					t.Errorf("%s = %+v (reason %s), want server_failed of %s with reason %s", surface, got, got.Details.Reason, instance, tc.want)
				}
			}

			mux := http.NewServeMux()
			newSvc().RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+eventID, nil).WithContext(ctx))
			var rest event
			if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("REST status %d: %s (%v)", rec.Code, rec.Body, err)
			}
			check("REST", rest)

			schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: newSvc().GraphQLQuery()})})
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
				RequestString: fmt.Sprintf(`{serviceEvent(id:%q){type details{reasonCode instanceId unhealthy exitCode evictionReason}}}`, eventID)})
			if len(res.Errors) > 0 {
				t.Fatal(res.Errors)
			}
			ev := res.Data.(map[string]any)["serviceEvent"].(map[string]any)
			details := ev["details"].(map[string]any)
			wantExit := "<nil>"
			if tc.exit != nil {
				wantExit = fmt.Sprint(*tc.exit)
			}
			var wantUnhealthy any = unhealthyMessage
			if tc.message != "" {
				wantUnhealthy = tc.message
			}
			if ev["type"] != TypeServerFailed || details["reasonCode"] != store.EventReasonHealthCheckRestart || details["instanceId"] != instance ||
				details["unhealthy"] != wantUnhealthy || fmt.Sprint(details["exitCode"]) != wantExit || details["evictionReason"] != "" {
				t.Errorf("GraphQL = %v, want reasonCode %s, instanceId %s, unhealthy %v, exitCode %v", ev, store.EventReasonHealthCheckRestart, instance, wantUnhealthy, wantExit)
			}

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
			called, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_service_event", Arguments: map[string]any{"id": eventID}})
			if err != nil || called.IsError {
				t.Fatalf("MCP call: %v %+v", err, called)
			}
			payload, _ := json.Marshal(called.StructuredContent)
			var out struct {
				Event event `json:"event"`
			}
			if err := json.Unmarshal(payload, &out); err != nil {
				t.Fatalf("MCP = %s: %v", payload, err)
			}
			check("MCP", out.Event)
		})
	}
}
