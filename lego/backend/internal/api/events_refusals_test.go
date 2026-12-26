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
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestServiceEventListsRefuseWhatTheRESTGateRefuses is w2/m1008 through the
// composed stack: each service-events input REST refuses (its request gate,
// or the Core for an inverted window), GraphQL serviceEvents and MCP
// list_events and list_service_events refuse too, in the same sentence, and
// none reads the store. Before, GraphQL and MCP answered an empty list or the
// default window. list_events answers a malformed bound in Render's handler
// sentence instead (TestListEventsRejectsInvalidTimesBeforeReading), as a
// tool sharing Render's name must. An unknown type is refused under the name
// the call sent it as: `type` in Render's sentence (w6/422), or the entry of
// list_events' eventTypes and of GraphQL's include (w34-routine/582).
func TestServiceEventListsRefuseWhatTheRESTGateRefuses(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	fake := eventFixture(at)
	base := &core.Base{
		Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true},
		Clock: func() time.Time { return at },
	}
	h, srv := serverWith(t, base, Deps{EventStore: fake})
	cs := mcpSessionAs(t, srv, "user-1")

	// sentence is a refusal without the "bad request: " some surfaces lead with.
	sentence := func(message string) string { return strings.TrimPrefix(message, "bad request: ") }
	rest := func(t *testing.T, query url.Values) string {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/services/web/events?"+query.Encode(), testToken, "")
		var refusal struct {
			ID      string `json:"id"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil || rec.Code != http.StatusBadRequest || refusal.ID != "bad_request" {
			t.Fatalf("GET events?%s = %d %s, want a 400 bad_request", query.Encode(), rec.Code, rec.Body)
		}
		return sentence(refusal.Message)
	}
	graphQL := func(t *testing.T, args string) string {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"query": `{ serviceEvents(serviceId: "web"` + args + `) { id } }`})
		rec := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
		var out struct {
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Errors) != 1 {
			t.Fatalf("serviceEvents(%s) = %d %s, want one error", args, rec.Code, rec.Body)
		}
		return sentence(out.Errors[0].Message)
	}
	callMCP := func(t *testing.T, tool string, args map[string]any) string {
		t.Helper()
		args["serviceId"] = "web"
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || !res.IsError {
			t.Fatalf("%s(%v) = %v, err %v, want a refusal", tool, args, res, err)
		}
		return sentence(rendertest.MCPText(t, res))
	}

	const (
		// Render's sentences for a limit outside 0 to 100 (w6/361); a zero is
		// the first 1000 events (w6/m1164).
		negative = "invalid limit: negative"
		tooLarge = "invalid limit: too large"
		// Render's filter parser's sentence for a bound that does not parse
		// (w6/417).
		start    = "invalid filter parameter: could not parse input yesterday for field startTime"
		blank    = "invalid filter parameter: could not parse input  for field startTime"
		end      = "invalid filter parameter: could not parse input tomorrow for field endTime"
		inverted = "startTime must be before or equal to endTime"
		// Render's sentence for a type it does not know, which repeats
		// not_a_type no more than any value outside an id's characters.
		unknownType = "event type is invalid"
	)
	// A list argument's entry is refused with Render's types in the pinned
	// OpenAPI's order.
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	var renderTypes []string
	for _, v := range contract.document.Components.Parameters["eventTypeParam"].Value.Schema.Value.AnyOf[0].Value.Enum {
		renderTypes = append(renderTypes, v.(string))
	}
	entryRule := " must be one of " + strings.Join(renderTypes, "|")
	early, late := "2026-07-01T00:00:00Z", "2026-07-10T00:00:00Z"
	for _, tc := range []struct {
		name  string
		query url.Values
		gql   string
		// events is list_events' arguments; nil when it answers in Render's
		// own sentence, which TestListEventsRejectsInvalidTimesBeforeReading
		// pins.
		events, alias map[string]any
		want          string
		// entry is where the refused type sits in a list argument.
		entry string
	}{
		{"unknown type", url.Values{"type": {"not_a_type"}}, `, type: "not_a_type"`,
			map[string]any{"eventTypes": []string{"not_a_type"}}, map[string]any{"type": "not_a_type"}, unknownType, "[0]"},
		{"unknown type in a list", url.Values{"type": {"deploy_ended,not_a_type"}}, `, type: "deploy_ended,not_a_type"`,
			map[string]any{"eventTypes": []string{"deploy_ended", "not_a_type"}}, map[string]any{"type": "deploy_ended,not_a_type"}, unknownType, "[1]"},
		{"unknown type joined in an entry", url.Values{"type": {"deploy_ended,not_a_type"}}, `, type: "deploy_ended,not_a_type"`,
			map[string]any{"eventTypes": []string{"deploy_ended", "deploy_started", "deploy_ended,not_a_type"}}, map[string]any{"type": "deploy_ended,not_a_type"}, unknownType, "[2]"},
		{"malformed startTime", url.Values{"startTime": {"yesterday"}}, `, startTime: "yesterday"`,
			nil, map[string]any{"startTime": "yesterday"}, start, ""},
		{"empty startTime", url.Values{"startTime": {""}}, `, startTime: ""`,
			nil, map[string]any{"startTime": ""}, blank, ""},
		{"malformed endTime", url.Values{"endTime": {"tomorrow"}}, `, endTime: "tomorrow"`,
			nil, map[string]any{"endTime": "tomorrow"}, end, ""},
		{"inverted window", url.Values{"startTime": {late}, "endTime": {early}}, `, startTime: "` + late + `", endTime: "` + early + `"`,
			map[string]any{"startTime": late, "endTime": early}, map[string]any{"startTime": late, "endTime": early}, inverted, ""},
		{"limit -1", url.Values{"limit": {"-1"}}, `, limit: -1`, map[string]any{"limit": -1}, map[string]any{"limit": -1}, negative, ""},
		{"limit 101", url.Values{"limit": {"101"}}, `, limit: 101`, map[string]any{"limit": 101}, map[string]any{"limit": 101}, tooLarge, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake.gotFil = store.ServiceEventFilter{}
			want := rest(t, tc.query)
			if want != tc.want {
				t.Errorf("REST = %q, want %q", want, tc.want)
			}
			if got := graphQL(t, tc.gql); got != want {
				t.Errorf("GraphQL = %q, want REST's %q", got, want)
			}
			if tc.events != nil {
				listed := want
				if tc.entry != "" {
					listed = "eventTypes" + tc.entry + entryRule
					include, _ := json.Marshal(tc.events["eventTypes"])
					if got, want := graphQL(t, ", include: "+string(include)), "include"+tc.entry+entryRule; got != want {
						t.Errorf("GraphQL include = %q, want %q", got, want)
					}
				}
				if got := callMCP(t, "list_events", tc.events); got != listed {
					t.Errorf("list_events = %q, want %q", got, listed)
				}
			}
			if got := callMCP(t, "list_service_events", tc.alias); got != want {
				t.Errorf("list_service_events = %q, want REST's %q", got, want)
			}
			if fake.gotFil.Limit != 0 {
				t.Errorf("a refused call read the store: %+v", fake.gotFil)
			}
		})
	}

	// A type bex serves that Render's enum lacks, which the dashboard's
	// edge-cache panel asks for, stays filterable where the gate is not in
	// front; a Render type bex does not emit reads an honest empty page.
	for _, eventType := range []string{"edge_cache_enabled", "maintenance_started"} {
		gql(t, h, `{ serviceEvents(serviceId: "web", type: "`+eventType+`") { id } }`)
		callRenderEvents(t, cs, map[string]any{"serviceId": "web", "eventTypes": []string{eventType}})
	}
}

// TestServiceEventListsClampALongWindow is w2/m1008 DoD 2: a start 60 days
// back with no end answers 200 on REST, GraphQL and both MCP tools, reading
// the latest BEX_MAX_QUERY_HOURS as GET /v1/logs does, where all four used to
// answer `query range exceeds 720 hours`. REST's read asks for bex's types
// too, as the other surfaces list them (w22/m984): the fixture holds one.
func TestServiceEventListsClampALongWindow(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	fake := eventFixture(at)
	base := &core.Base{
		Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true},
		Clock: func() time.Time { return at },
	}
	h, srv := serverWith(t, base, Deps{EventStore: fake})
	srv.Events.MaxQueryHours = 720
	cs := mcpSessionAs(t, srv, "user-1")
	start := at.Add(-60 * 24 * time.Hour).Format(time.RFC3339)
	want := at.Add(-720 * time.Hour)
	read := func(t *testing.T, surface string, call func()) {
		t.Helper()
		fake.gotFil = store.ServiceEventFilter{}
		call()
		if !fake.gotFil.Since.Equal(want) || !fake.gotFil.Until.IsZero() {
			t.Errorf("%s read %s..%s, want %s..now", surface, fake.gotFil.Since, fake.gotFil.Until, want)
		}
	}
	read(t, "REST", func() {
		if rec := do(t, h, http.MethodGet, "/v1/services/web/events?includeBexEvents=true&startTime="+start, testToken, ""); rec.Code != http.StatusOK {
			t.Fatalf("REST = %d %s, want 200", rec.Code, rec.Body)
		}
	})
	read(t, "GraphQL", func() { gql(t, h, `{ serviceEvents(serviceId: "web", startTime: "`+start+`") { id } }`) })
	read(t, "list_events", func() { callRenderEvents(t, cs, map[string]any{"serviceId": "web", "startTime": start}) })
	read(t, "list_service_events", func() {
		callTool[map[string]any](t, cs, "list_service_events", map[string]any{"serviceId": "web", "startTime": start})
	})
}
