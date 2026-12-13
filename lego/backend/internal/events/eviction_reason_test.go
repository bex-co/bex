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

// TestServerFailedEvictionAgreesOnEverySurface is w10/m780: one server_failed
// event of an instance the kubelet evicted reads as Render's
// failureReason {evicted: true, evictionReason} on REST and MCP, and as
// reasonCode evicted with evictionReason on GraphQL, never as a failed health
// check.
func TestServerFailedEvictionAgreesOnEverySurface(t *testing.T) {
	const reason = "Size of ephemeral filesystem exceeded the limit of 1GB."
	row := store.ServiceEventRow{
		Key: "fact:evict:app-1:web-7d9f5c-abcde:1", At: now, Source: store.EventSourceFact, FactType: TypeServerFailed,
		ReasonCode: store.EventReasonEvicted, InstanceID: "web-7d9f5c-abcde", ServerFailedMessage: reason,
	}
	eventID := ids.Derive(ids.Event, row.Key)
	newSvc := func() *Service {
		svc := newService(&hydrationStore{fakeStore: &fakeStore{lookup: store.ServiceEventLookup{Event: row, ServiceID: ids.New(ids.Service)}}})
		svc.Workspace = hydrationWorkspaces{}
		return svc
	}
	ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user", Method: "session"})
	const want = `{"evicted":true,"evictionReason":"` + reason + `"}`
	type event struct {
		Details struct {
			Reason json.RawMessage `json:"reason"`
		} `json:"details"`
	}

	mux := http.NewServeMux()
	newSvc().RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+eventID, nil).WithContext(ctx))
	var rest event
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("REST status %d: %s (%v)", rec.Code, rec.Body, err)
	}
	if string(rest.Details.Reason) != want {
		t.Errorf("REST reason = %s, want %s", rest.Details.Reason, want)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: newSvc().GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	result := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: fmt.Sprintf(`{serviceEvent(id:%q){details{reasonCode evictionReason unhealthy}}}`, eventID)})
	if len(result.Errors) > 0 {
		t.Fatal(result.Errors)
	}
	details := result.Data.(map[string]any)["serviceEvent"].(map[string]any)["details"].(map[string]any)
	if details["evictionReason"] != reason || details["reasonCode"] != store.EventReasonEvicted || details["unhealthy"] != nil {
		t.Errorf("GraphQL details = %v, want reasonCode evicted with evictionReason %q and no unhealthy", details, reason)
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
	if err := json.Unmarshal(payload, &out); err != nil || string(out.Event.Details.Reason) != want {
		t.Errorf("MCP = %s (%v), want reason %s", payload, err, want)
	}
}

// A cron run's evicted pod keeps Render's bare {evicted: true}: the run
// records no reason, and none is made up.
func TestCronRunEvictionCarriesNoReason(t *testing.T) {
	got := toFailureReason(TypeCronJobRunEnded, Details{ReasonCode: store.EventReasonEvicted})
	if got == nil || !got.Evicted || got.EvictionReason != "" {
		t.Fatalf("cron eviction = %+v, want evicted with no reason", got)
	}
	if got := toFailureReason(TypeServerFailed, Details{ReasonCode: store.EventReasonTimedOut}); got != nil {
		t.Fatalf("server_failed timed_out = %+v, want nil", got)
	}
}
