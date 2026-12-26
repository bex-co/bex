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
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// events_multitype_test.go is w1/m165's cross-surface contract for Render's
// multi-type event filter and its list_events MCP tool.
//
// Render's REST `type` parameter declares one enum value, but the API takes a
// comma-separated list — which is how Render's own MCP server's list_events
// drives it (render-mcp-server pkg/event/tools.go). bex's filter held one type,
// and its strict Render gate 400'd the comma form. Now every surface asks the
// store for the same union.

// assertMultiTypePushDown checks what `deploy_ended,server_failed,suspender_added`
// pushes down: one of each source kind, so a surface dropping any member shows.
// suspender_added reads both arms: the user's apps.Suspend audit row and a
// platform hold's fact (w5/m776).
func assertMultiTypePushDown(t *testing.T, surface string, got store.ServiceEventFilter) {
	t.Helper()
	facts := []string{events.TypeServerFailed, events.TypeSuspenderAdded}
	if !slices.Equal(got.Phases, []string{store.EventPhaseEnded}) ||
		!slices.Equal(got.FactTypes, facts) ||
		!slices.Equal(got.Verbs, []string{"apps.Suspend"}) {
		t.Errorf("%s pushed down verbs=%v phases=%v facts=%v, want the union [apps.Suspend] [%s] %v",
			surface, got.Verbs, got.Phases, got.FactTypes, store.EventPhaseEnded, facts)
	}
}

func TestEventsMultiTypeFilterAgreesAcrossSurfaces(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	fake := eventFixture(at)
	// The fake answers every row whatever the filter, and REST lists only
	// Render's types (w22/m984): drop the fixture's env_vars_changed, which
	// the real store would not return for this filter.
	fake.rows = slices.DeleteFunc(fake.rows, func(r store.ServiceEventRow) bool { return r.Verb == "secrets.SetEnvVar" })
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})
	const list = "deploy_ended,server_failed,suspender_added"

	res := do(t, h, "GET", "/v1/services/web/events?startTime=2026-07-01T00:00:00Z&type="+list, testToken, "")
	if res.Code != http.StatusOK {
		t.Fatalf("REST ?type=%s = %d %s, want 200 — Render's API accepts a comma list", list, res.Code, res.Body.String())
	}
	assertMultiTypePushDown(t, "REST", fake.gotFil)

	fake.gotFil = store.ServiceEventFilter{}
	gql(t, h, `{ serviceEvents(serviceId: "web", type: "`+list+`", startTime: "2026-07-01T00:00:00Z") { id } }`)
	assertMultiTypePushDown(t, "GraphQL", fake.gotFil)

	fake.gotFil = store.ServiceEventFilter{}
	cs := mcpSessionAs(t, srv, "user-x")
	callRenderEvents(t, cs, map[string]any{
		"serviceId": "web", "startTime": "2026-07-01T00:00:00Z",
		"eventTypes": []string{"deploy_ended", "server_failed", "suspender_added"},
	})
	assertMultiTypePushDown(t, "MCP list_events", fake.gotFil)

	// The alias reads its single `type` string in the same comma wire.
	fake.gotFil = store.ServiceEventFilter{}
	callTool[map[string]any](t, cs, "list_service_events", map[string]any{
		"serviceId": "web", "startTime": "2026-07-01T00:00:00Z", "type": list,
	})
	assertMultiTypePushDown(t, "MCP list_service_events", fake.gotFil)
}

// TestEventsMultiTypeRESTStillValidatesEveryType keeps the single-type rule for
// each element: a bex-named or misspelled type is refused with Render's 400
// naming the first such type (w6/422), even when it hides inside a list.
func TestEventsMultiTypeRESTStillValidatesEveryType(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	fake := eventFixture(at)
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, _ := serverWith(t, base, Deps{EventStore: fake})

	for bad, want := range map[string]string{
		// bex-named, outside Render's enum: the feed's own, so repeated
		"deploy_ended," + events.TypeEnvVarsChanged: "event type is invalid: " + events.TypeEnvVarsChanged,
		// misspelled, outside an id's characters
		"deploy_ended,deploy_endd": "event type is invalid",
		// position does not matter
		events.TypeServiceMoved + ",deploy_ended": "event type is invalid: " + events.TypeServiceMoved,
	} {
		fake.gotFil = store.ServiceEventFilter{}
		res := do(t, h, "GET", "/v1/services/web/events?type="+bad, testToken, "")
		if res.Code != http.StatusBadRequest {
			t.Errorf("?type=%s = %d, want 400 from the pinned Render enum", bad, res.Code)
			continue
		}
		if !strings.Contains(res.Body.String(), `"message":"`+want+`"`) {
			t.Errorf("?type=%s body = %s, want %q", bad, res.Body.String(), want)
		}
		if fake.gotFil.Limit != 0 {
			t.Errorf("?type=%s reached the store: %+v", bad, fake.gotFil)
		}
	}
}

// TestEventsRESTTypeAdmitsBexTypesOnlyWhenAsked is w22/m984's request gate:
// includeBexEvents=true lets `type` name bex's own types, which the feed then
// filters by, while a type the feed does not know (a datastore type, a
// retired spelling, a typo) still answers Render's enum refusal, flagged or
// not, and a flag that is neither true nor false is a 400 naming it.
func TestEventsRESTTypeAdmitsBexTypesOnlyWhenAsked(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	fake := eventFixture(at)
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, _ := serverWith(t, base, Deps{EventStore: fake})
	get := func(query string) *httptest.ResponseRecorder {
		t.Helper()
		fake.gotFil = store.ServiceEventFilter{}
		return do(t, h, "GET", "/v1/services/web/events?startTime=2026-07-01T00:00:00Z&"+query, testToken, "")
	}

	for _, types := range []string{events.TypeEnvVarsChanged, "deploy_ended," + events.TypeServiceWoken} {
		if res := get("type=" + types); res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "event type is invalid: ") {
			t.Errorf("?type=%s = %d %s, want Render's refusal of the bex type", types, res.Code, res.Body.String())
		}
		res := get("includeBexEvents=true&type=" + types)
		if res.Code != http.StatusOK || fake.gotFil.Limit == 0 {
			t.Errorf("?includeBexEvents=true&type=%s = %d %s, want it filtered by the feed", types, res.Code, res.Body.String())
		}
	}
	for _, unknown := range []string{events.TypePostgresCreated, "disk_restored", events.TypeEnvVarsChanged + ",deploy_endd"} {
		for _, flag := range []string{"", "includeBexEvents=true&"} {
			if res := get(flag + "type=" + unknown); res.Code != http.StatusBadRequest || fake.gotFil.Limit != 0 {
				t.Errorf("?%stype=%s = %d %s, want 400 before the store", flag, unknown, res.Code, res.Body.String())
			}
		}
	}
	if res := get("includeBexEvents=yes"); res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "includeBexEvents must be true or false") {
		t.Errorf("?includeBexEvents=yes = %d %s, want a 400 naming the parameter", res.Code, res.Body.String())
	}
}

// w34-routine/581: a blank event type listed every type on GraphQL, on MCP and
// on REST with includeBexEvents=true, where a plain `?type=` is refused. Each
// refuses it now, and the store is not read; leaving it out lists every type.
func TestABlankEventTypeIsRefusedOnEverySurface(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	fake := eventFixture(at)
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{EventStore: fake})
	cs := mcpSessionAs(t, srv, "user-x")

	rest := func(query string) string {
		return do(t, h, "GET", "/v1/services/web/events?"+query, testToken, "").Body.String()
	}
	graphQL := func(document string) string {
		body, _ := json.Marshal(map[string]any{"query": document, "variables": map[string]any{"null": nil}})
		return do(t, h, "POST", "/graphql", testToken, string(body)).Body.String()
	}
	mcpTool := func(tool string, args map[string]any) string {
		args["serviceId"] = "web"
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return rendertest.MCPText(t, res)
	}
	// Render's sentence repeats a blank type, and no padded one, which is
	// outside an id's characters (w6/422).
	const (
		blank  = `"event type is invalid: "`
		padded = `"event type is invalid"`
	)
	for name, tc := range map[string]struct {
		call func() string
		want string
	}{
		"REST type=":           {func() string { return rest("type=") }, blank},
		"REST bex type=":       {func() string { return rest("includeBexEvents=true&type=") }, blank},
		"REST bex type=%20":    {func() string { return rest("includeBexEvents=true&type=%20") }, padded},
		"REST bex stray comma": {func() string { return rest("includeBexEvents=true&type=deploy_ended,") }, blank},
		`GraphQL type ""`:      {func() string { return graphQL(`{ serviceEvents(serviceId: "web", type: "") { id } }`) }, blank},
		`GraphQL type "  "`:    {func() string { return graphQL(`{ serviceEvents(serviceId: "web", type: "  ") { id } }`) }, padded},
		`GraphQL include [""]`: {func() string { return graphQL(`{ serviceEvents(serviceId: "web", include: [""]) { id } }`) }, "include[0] must be one of"},
		`MCP list_events [""]`: {func() string { return mcpTool("list_events", map[string]any{"eventTypes": []string{""}}) }, "eventTypes[0] must be one of"},
		`MCP list_events [type, ""]`: {func() string {
			return mcpTool("list_events", map[string]any{"eventTypes": []string{"deploy_ended", ""}})
		}, "eventTypes[1] must be one of"},
		`MCP list_service_events type ""`:  {func() string { return mcpTool("list_service_events", map[string]any{"type": ""}) }, "event type is invalid: "},
		`MCP list_service_events type " "`: {func() string { return mcpTool("list_service_events", map[string]any{"type": " "}) }, "event type is invalid"},
	} {
		fake.gotFil = store.ServiceEventFilter{}
		if got := tc.call(); !strings.Contains(got, tc.want) {
			t.Errorf("%s = %.120s, want %q", name, got, tc.want)
		}
		if fake.gotFil.Limit != 0 {
			t.Errorf("%s reached the store: %+v", name, fake.gotFil)
		}
	}
	for name, call := range map[string]func() string{
		"GraphQL": func() string { return graphQL(`{ serviceEvents(serviceId: "web") { id } }`) },
		"GraphQL null": func() string {
			return graphQL(`query($null: String) { serviceEvents(serviceId: "web", type: $null) { id } }`)
		},
		"MCP list_events":         func() string { return mcpTool("list_events", map[string]any{}) },
		"MCP list_service_events": func() string { return mcpTool("list_service_events", map[string]any{}) },
	} {
		fake.gotFil = store.ServiceEventFilter{}
		if got := call(); fake.gotFil.Limit == 0 || strings.Contains(got, "must be one of") {
			t.Errorf("%s with no type = %.120s, want every type listed", name, got)
		}
	}
}

// TestListEventsWindowFollowsUpstream: list_events defaults to Render's MCP
// lookback (7 days), while the list_service_events alias keeps REST's now-1h —
// retiring or changing the alias would break its existing callers.
func TestListEventsWindowFollowsUpstream(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	fake := eventFixture(at)
	base := &core.Base{
		Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true},
		Clock: func() time.Time { return at },
	}
	srv := NewServer(base, Deps{EventStore: fake})
	cs := mcpSessionAs(t, srv, "user-x")

	callRenderEvents(t, cs, map[string]any{"serviceId": "web"})
	if want := at.Add(-7 * 24 * time.Hour); !fake.gotFil.Since.Equal(want) {
		t.Errorf("list_events default Since = %s, want %s (upstream's 7-day lookback)", fake.gotFil.Since, want)
	}

	callRenderEvents(t, cs, map[string]any{"serviceId": "web", "startTime": "2026-07-01T00:00:00Z"})
	if want := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC); !fake.gotFil.Since.Equal(want) {
		t.Errorf("list_events explicit Since = %s, want %s", fake.gotFil.Since, want)
	}

	callTool[map[string]any](t, cs, "list_service_events", map[string]any{"serviceId": "web"})
	if want := at.Add(-events.DefaultWindow); !fake.gotFil.Since.Equal(want) {
		t.Errorf("list_service_events default Since = %s, want %s (unchanged alias)", fake.gotFil.Since, want)
	}

	// serviceId is required, as upstream declares it.
	callToolError(t, cs, "list_events", map[string]any{"eventTypes": []string{"deploy_ended"}})

	// Render applies its default only on the first page. An explicit bound
	// still applies when paging, and the legacy tool retains its old default.
	cursor := core.EncodeKeysetCursor(at.Add(-8*24*time.Hour), "older-event:")
	callRenderEvents(t, cs, map[string]any{"serviceId": "web", "cursor": cursor})
	if !fake.gotFil.Since.IsZero() || fake.gotFil.AfterKey != "older-event:" {
		t.Errorf("cursor-only filter = %+v, want no lower bound and the decoded cursor", fake.gotFil)
	}
	callRenderEvents(t, cs, map[string]any{
		"serviceId": "web", "cursor": cursor, "startTime": "2026-07-01T00:00:00Z",
	})
	if want := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC); !fake.gotFil.Since.Equal(want) {
		t.Errorf("explicit cursor-page Since = %s, want %s", fake.gotFil.Since, want)
	}
	callTool[map[string]any](t, cs, "list_service_events", map[string]any{"serviceId": "web", "cursor": cursor})
	if want := at.Add(-events.DefaultWindow); !fake.gotFil.Since.Equal(want) {
		t.Errorf("legacy cursor-page Since = %s, want unchanged %s", fake.gotFil.Since, want)
	}

	// Omitting startTime on a continuation must not bypass the deployment's
	// query cap. An explicit end anchors that cap in the historical window.
	srv.Events.MaxQueryHours = 30 * 24
	callRenderEvents(t, cs, map[string]any{"serviceId": "web", "cursor": cursor})
	if want := at.Add(-30 * 24 * time.Hour); !fake.gotFil.Since.Equal(want) || !fake.gotFil.Until.Equal(at) {
		t.Errorf("cursor-only capped window = %s..%s, want %s..%s", fake.gotFil.Since, fake.gotFil.Until, want, at)
	}
	for _, until := range []time.Time{at, at.Add(-15 * 24 * time.Hour)} {
		callRenderEvents(t, cs, map[string]any{
			"serviceId": "web", "cursor": cursor, "endTime": until.Format(time.RFC3339),
		})
		if want := until.Add(-30 * 24 * time.Hour); !fake.gotFil.Since.Equal(want) || !fake.gotFil.Until.Equal(until) {
			t.Errorf("capped cursor window = %s..%s, want %s..%s", fake.gotFil.Since, fake.gotFil.Until, want, until)
		}
	}
	// An explicit start further back than the cap reads the cap's latest
	// hours, as a log window does (w2/m1008), instead of a 400.
	callRenderEvents(t, cs, map[string]any{
		"serviceId": "web", "cursor": cursor, "startTime": at.Add(-31 * 24 * time.Hour).Format(time.RFC3339),
	})
	if want := at.Add(-30 * 24 * time.Hour); !fake.gotFil.Since.Equal(want) {
		t.Errorf("explicit window over the cap reads from %s, want the cap's start %s", fake.gotFil.Since, want)
	}
}

// callRenderEvents reads the upstream text contract rather than bex's legacy
// structured envelope. Parsing the published shape also catches an accidental
// return to {events:[{event,cursor}]} even if the selected rows are correct.
func callRenderEvents(t *testing.T, cs *mcp.ClientSession, args map[string]any) ([]wireEvent, string) {
	t.Helper()
	result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_events", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Content) != 1 {
		t.Fatalf("list_events result = %+v, want one successful text block", result)
	}
	content, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("list_events content = %T, want text", result.Content[0])
	}
	if result.IsError {
		t.Fatalf("list_events error: %s", content.Text)
	}
	rendertest.AssertRenderMCPResult(t, "list_events", result)
	array, cursor, ok := strings.Cut(content.Text, "\n\n cursor: ")
	if !ok {
		t.Fatalf("list_events text lacks Render's cursor suffix: %s", content.Text)
	}
	var page []wireEvent
	if err := json.Unmarshal([]byte(array), &page); err != nil || page == nil {
		t.Fatalf("list_events JSON = %s (error %v), want an event array", array, err)
	}
	if len(page) == 0 && cursor != `""` {
		t.Fatalf("empty list_events cursor = %q, want a quoted empty string", cursor)
	}
	if cursor == `""` {
		cursor = ""
	}
	if (len(page) == 0) != (cursor == "") {
		t.Fatalf("list_events page has %d events and cursor %q", len(page), cursor)
	}
	return page, cursor
}

// TestListEventsRejectsInvalidTimesBeforeReading: a present bound that is
// not RFC3339, "" included, is refused before the store is read, on
// list_events in Render's handler sentence (pkg/event/tools.go
// optionalTimeParam) and on the list_service_events alias in REST's, Render's
// filter parser's (w2/m1008, w6/417; the alias used to read it as omitted).
func TestListEventsRejectsInvalidTimesBeforeReading(t *testing.T) {
	fake := eventFixture(time.Now())
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	cs := mcpSessionAs(t, NewServer(base, Deps{EventStore: fake}), "user-x")
	for _, field := range []string{"startTime", "endTime"} {
		for value, render := range map[string]string{
			"not-a-time": `parsing time "not-a-time" as "2006-01-02T15:04:05Z07:00": cannot parse "not-a-time" as "2006"`,
			"":           `parsing time "" as "2006-01-02T15:04:05Z07:00": cannot parse "" as "2006"`,
		} {
			t.Run(field+"/"+value, func(t *testing.T) {
				for tool, want := range map[string]string{
					"list_events":         "invalid " + field + ", expected RFC3339 (e.g. 2024-01-01T12:00:00Z): " + render,
					"list_service_events": "invalid filter parameter: could not parse input " + value + " for field " + field,
				} {
					fake.gotFil = store.ServiceEventFilter{}
					res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: map[string]any{"serviceId": "web", field: value}})
					if err != nil || !res.IsError {
						t.Fatalf("%s(%s=%q) = %+v, %v; want a refusal", tool, field, value, res, err)
					}
					if got := rendertest.MCPText(t, res); got != want {
						t.Errorf("%s(%s=%q) = %q, want %q", tool, field, value, got, want)
					}
					if fake.gotFil.Limit != 0 {
						t.Fatalf("%s: invalid %s reached the store: %+v", tool, field, fake.gotFil)
					}
				}
			})
		}
	}
}

func TestListEventsCannotReadForeignWorkspace(t *testing.T) {
	foreign := eventsApp()
	foreign.Name = "foreign"
	foreign.Labels[core.LabelTenant] = "tea-b"
	foreign.Labels[store.LabelAppID] = "srv-foreign"
	fake := eventFixture(time.Now())
	base := &core.Base{
		Client: fakeClient(eventsApp(), foreign), Namespace: "default",
		Authz: allowOwnChecker{}, Workspace: nonMemberResolver{},
	}
	cs := mcpSessionAs(t, NewServer(base, Deps{EventStore: fake}), "user-x")
	// Prove this identity can read its own resource with an explicit selector.
	callRenderEvents(t, cs, map[string]any{"serviceId": "srv-1", "workspaceId": "tea-a"})
	for _, tool := range []string{"list_events", "list_service_events"} {
		for _, args := range []map[string]any{
			{"serviceId": "srv-foreign"},
			{"serviceId": "srv-foreign", "workspaceId": "tea-a"},
			{"serviceId": "srv-foreign", "workspaceId": "tea-b"},
			{"serviceId": "srv-1", "workspaceId": "tea-b"},
		} {
			fake.gotFil = store.ServiceEventFilter{}
			callToolError(t, cs, tool, args)
			if fake.gotFil.Limit != 0 {
				t.Fatalf("%s %v reached the store: %+v", tool, args, fake.gotFil)
			}
		}
	}
	denied := &fakeChecker{allow: false}
	base.Authz = denied
	fake.gotFil = store.ServiceEventFilter{}
	callToolError(t, cs, "list_events", map[string]any{"serviceId": "srv-1", "workspaceId": "tea-a"})
	if fake.gotFil.Limit != 0 {
		t.Fatal("denied same-workspace read reached the store")
	}
}

// TestListEventsCommaListIsOperationScoped: the comma-list concession is made
// on list-events' own copy of the parameter. The pinned component stays the
// single-value schema Render publishes, so no other operation inherits it.
func TestListEventsCommaListIsOperationScoped(t *testing.T) {
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(renderCommaListQueryCompatibility["list-events"], "type") {
		t.Fatal("list-events `type` is not declared a comma list — Render's multi-type wire would 400 at the gate")
	}
	for operationID, names := range renderCommaListQueryCompatibility {
		item, operation := findRenderOperation(t, contract.document, operationID)
		for _, name := range names {
			found := false
			for _, ref := range append(append(openapi3.Parameters{}, item.Parameters...), operation.Parameters...) {
				if ref.Value == nil || ref.Value.Name != name {
					continue
				}
				found = true
				p := ref.Value
				if p.Style != "form" || p.Explode == nil || *p.Explode || p.Schema == nil ||
					p.Schema.Value == nil || !p.Schema.Value.Type.Is("array") || p.Schema.Value.Items == nil ||
					len(p.Schema.Value.Items.Value.Enum) == 0 {
					t.Errorf("%s %s is not a form/explode=false array of the enum: %+v", operationID, name, p)
				}
				if ref.Ref != "" {
					t.Errorf("%s %s still points at the shared component %s", operationID, name, ref.Ref)
				}
			}
			if !found {
				t.Errorf("%s compatibility parameter %s is absent", operationID, name)
			}
		}
	}
	shared := contract.document.Components.Parameters["eventTypeParam"]
	if shared == nil || shared.Value.Style != "" || shared.Value.Explode != nil ||
		shared.Value.Schema.Value.Items != nil || len(shared.Value.Schema.Value.AnyOf) != 1 {
		t.Errorf("the shared eventTypeParam component was mutated: %+v", shared)
	}
}
