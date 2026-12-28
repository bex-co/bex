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
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
)

// denyActivity refuses one subject can_view_activity everywhere, as the
// Billing role does, and allows everything else.
type denyActivity struct{ subject string }

func (d denyActivity) Check(_ context.Context, subject, relation, _ string) (bool, error) {
	return subject != "user:"+d.subject || relation != core.RelCanViewActivity, nil
}

// missingServiceServer has two workspaces, each with a service, and the second
// a datastore of each kind. "person" is in both; "solo" and "billing", who may
// not read a service's activity, in the first alone, which also runs a service
// named red-panda.
func missingServiceServer(t *testing.T) (srv *Server, first string) {
	t.Helper()
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	st := newFakeWSStore()
	a := mustCreate(t, st, "first", "hobby", "person")
	b := mustCreate(t, st, "second", "hobby", "person")
	st.addMember(a.ID, "solo", "admin")
	st.addMember(a.ID, "billing", "billing")
	base := &core.Base{
		Client: fakeClient(
			appWithID("first-web", a.ID, firstServiceID),
			appWithID("red-panda", a.ID, "srv-d4r3dpanda0000000000"),
			appWithID("second-web", b.ID, secondServiceID),
			ownedDB(secondPostgresID, b.ID),
			ownedKV(secondKeyValueID, b.ID),
		),
		Namespace: "default", Workspace: &apiFakeResolver{store: st}, Authz: denyActivity{subject: "billing"},
		Clock: func() time.Time { return at },
	}
	return NewServer(base, Deps{WorkspaceStore: st, EventStore: eventFixture(at), DeployStore: &deployFilterStore{}}), a.ID
}

const (
	relayedMissing = "received response code 404: not found: service"
	isPostgres     = " is a Postgres database; events are only available for services. Use get_postgres for its current status"
	isKeyValue     = " is a Key Value instance; events are only available for services. Use get_key_value for its current status"
)

// TestRenderMCPServiceListsAnswerAMissingService is Render's live read of its
// MCP server's list_events and list_deploys (2026-12-28, w6/477) through the
// composed server: each relays its REST list's 404 for a service it cannot
// find, list_events' with a colon after "service" and list_deploys' without,
// and list_events' handler refuses a datastore's id itself. A service the
// caller may not see answers as one that exists nowhere, and a datastore of
// another workspace as one of none. With no workspace selected a caller with
// several reads the same as one with a single one and as one that names it.
func TestRenderMCPServiceListsAnswerAMissingService(t *testing.T) {
	srv, first := missingServiceServer(t)
	const nowhere = "srv-c0000000000000000000"
	for _, caller := range []struct {
		name, subject, workspaceID string
		hidden                     string // a service this caller may not see
	}{
		{"in several workspaces", "person", "", ""},
		{"naming one of them", "person", first, ""},
		{"in one workspace", "solo", "", secondServiceID},
		{"naming it", "solo", first, secondServiceID},
	} {
		cs := mcpSelectingSession(t, srv, core.Identity{Subject: caller.subject, Method: "session", Human: true})
		for _, tc := range []struct{ name, id, events, deploys string }{
			{"nowhere", nowhere, relayedMissing + ": " + nowhere, relayedMissing + " " + nowhere},
			{"a cron job nowhere", "crn-c0000000000000000000", relayedMissing + ": crn-c0000000000000000000", relayedMissing + " crn-c0000000000000000000"},
			{"a build source", "bds-c0000000000000000000", relayedMissing + ": bds-c0000000000000000000", relayedMissing + " bds-c0000000000000000000"},
			{"hidden", caller.hidden, relayedMissing + ": " + caller.hidden, relayedMissing + " " + caller.hidden},
			{"a name", "no-such-service", relayedMissing + ": no-such-service", relayedMissing + " no-such-service"},
			{"blank", "", relayedMissing + ": ", relayedMissing + " "},
			// Render repeats these as sent; no id is made of their characters.
			{"markup", "srv-A<b", relayedMissing, relayedMissing},
			{"padded", " " + nowhere, relayedMissing, relayedMissing},
			{"a padded Postgres id", " " + secondPostgresID, relayedMissing, relayedMissing},

			{"another workspace's Postgres", secondPostgresID, secondPostgresID + isPostgres, relayedMissing + " " + secondPostgresID},
			{"a Postgres nowhere", "dpg-c0000000000000000000", "dpg-c0000000000000000000" + isPostgres, relayedMissing + " dpg-c0000000000000000000"},
			{"a bare prefix", "dpg-", "dpg-" + isPostgres, relayedMissing + " dpg-"},
			{"another workspace's Key Value", secondKeyValueID, secondKeyValueID + isKeyValue, relayedMissing + " " + secondKeyValueID},
			{"a Key Value nowhere", "red-c0000000000000000000", "red-c0000000000000000000" + isKeyValue, relayedMissing + " red-c0000000000000000000"},
			{"markup after a prefix", "dpg-A<b", "serviceId" + isPostgres, relayedMissing},
		} {
			if tc.name == "hidden" && tc.id == "" {
				continue
			}
			args := map[string]any{"serviceId": tc.id}
			if caller.workspaceID != "" {
				args["workspaceId"] = caller.workspaceID
			}
			for tool, want := range map[string]string{"list_events": tc.events, "list_deploys": tc.deploys} {
				if isError, got := callResult(t, cs, tool, args); !isError || got != want {
					t.Errorf("a caller %s: %s of %s %v = %q (isError %v), want %q", caller.name, tool, tc.name, args, got, isError, want)
				}
			}
		}
		// A service of either of the caller's workspaces lists with none
		// selected, by id, and one bex lets be named as a Key Value's id by name.
		found := []string{firstServiceID, "red-panda"}
		if caller.subject == "person" && caller.workspaceID == "" {
			found = append(found, secondServiceID)
		}
		for _, id := range found {
			for _, tool := range []string{"list_events", "list_deploys"} {
				if isError, got := callResult(t, cs, tool, map[string]any{"serviceId": id}); isError {
					t.Errorf("a caller %s: %s of %s = %q, want its list", caller.name, tool, id, got)
				}
			}
		}
	}
}

// TestRenderMCPServiceListsJudgeTheirArgumentsBeforeTheService is the order
// Render's two tools judge in (read live 2026-12-28, w6/477): list_events'
// bounds, a datastore's id, the types, the cursor, the limit, then the service;
// list_deploys' cursor, its limit, then the service, a datastore's id included.
// A refusal of the arguments is the same whatever service is named: one the
// caller reads, one they may not see, one that exists nowhere, and one whose
// activity their role does not read.
func TestRenderMCPServiceListsJudgeTheirArgumentsBeforeTheService(t *testing.T) {
	srv, _ := missingServiceServer(t)
	const (
		nowhere   = "srv-c0000000000000000000"
		badType   = "received response code 400: event type is invalid: bogus"
		badBound  = `invalid endTime, expected RFC3339 (e.g. 2024-01-01T12:00:00Z): parsing time "yesterday" as "2006-01-02T15:04:05Z07:00": cannot parse "yesterday" as "2006"`
		forbidden = "FORBIDDEN: forbidden"
	)
	type args = map[string]any
	solo := mcpSessionAs(t, srv, "solo")
	billing := mcpSessionAs(t, srv, "billing")
	for _, tc := range []struct {
		tool string
		args args
		want string
	}{
		{"list_events", args{"endTime": "yesterday", "eventTypes": []string{"bogus"}, "cursor": "zzz", "limit": -1}, badBound},
		{"list_events", args{"eventTypes": []string{"bogus"}, "cursor": "zzz", "limit": -1}, badType},
		{"list_events", args{"cursor": "zzz", "limit": -1}, relayedCursor},
		{"list_events", args{"limit": -1}, relayedNegative},
		{"list_events", args{"limit": 101}, relayedTooLarge},
		{"list_deploys", args{"cursor": "zzz", "limit": -1}, relayedCursor},
		{"list_deploys", args{"limit": -1}, relayedNegative},
		{"list_deploys", args{"limit": 101}, relayedTooLarge},
	} {
		for _, id := range []string{firstServiceID, secondServiceID, nowhere} {
			tc.args["serviceId"] = id
			if isError, got := callResult(t, solo, tc.tool, tc.args); !isError || got != tc.want {
				t.Errorf("%s %v = %q (isError %v), want %q", tc.tool, tc.args, got, isError, tc.want)
			}
		}
		tc.args["serviceId"] = firstServiceID
		if isError, got := callResult(t, billing, tc.tool, tc.args); !isError || got != tc.want {
			t.Errorf("a Billing member's %s %v = %q (isError %v), want %q", tc.tool, tc.args, got, isError, tc.want)
		}
	}
	for _, tc := range []struct {
		name, tool string
		args       args
		want       string
	}{
		{"a bound before a datastore's id", "list_events", args{"serviceId": secondPostgresID, "endTime": "yesterday"}, badBound},
		{"a datastore's id before a type", "list_events", args{"serviceId": secondPostgresID, "eventTypes": []string{"bogus"}}, secondPostgresID + isPostgres},
		{"a datastore's id before a cursor", "list_events", args{"serviceId": secondKeyValueID, "cursor": "zzz"}, secondKeyValueID + isKeyValue},
		{"a datastore's id before an inverted window", "list_events", args{"serviceId": secondPostgresID, "startTime": "2026-07-02T00:00:00Z", "endTime": "2026-07-01T00:00:00Z"}, secondPostgresID + isPostgres},
		{"a service before an inverted window", "list_events", args{"serviceId": nowhere, "startTime": "2026-07-02T00:00:00Z", "endTime": "2026-07-01T00:00:00Z"}, relayedMissing + ": " + nowhere},
		{"a fractional limit", "list_events", args{"serviceId": nowhere, "limit": 2.7}, relayedMissing + ": " + nowhere},
		{"a cursor before a datastore's id", "list_deploys", args{"serviceId": secondPostgresID, "cursor": "zzz"}, relayedCursor},
		{"a fractional limit", "list_deploys", args{"serviceId": nowhere, "limit": 2.7}, relayedMissing + " " + nowhere},
		// bex's own arguments wait for the service.
		{"a service before a status", "list_deploys", args{"serviceId": nowhere, "status": []string{"bogus"}}, relayedMissing + " " + nowhere},
		{"a service before a time", "list_deploys", args{"serviceId": secondServiceID, "createdAfter": "yesterday"}, relayedMissing + " " + secondServiceID},
	} {
		if isError, got := callResult(t, solo, tc.tool, tc.args); !isError || got != tc.want {
			t.Errorf("%s: %s %v = %q (isError %v), want %q", tc.name, tc.tool, tc.args, got, isError, tc.want)
		}
	}
	// A role that does not read a service's activity is refused the service it
	// sees, and reads the same of one it does not and of one that exists nowhere.
	for _, tool := range []string{"list_events", "list_deploys"} {
		for _, id := range []string{firstServiceID, secondServiceID, nowhere} {
			if isError, got := callResult(t, billing, tool, args{"serviceId": id}); !isError || got != forbidden {
				t.Errorf("a Billing member's %s of %s = %q (isError %v), want %q", tool, id, got, isError, forbidden)
			}
		}
	}
	if isError, got := callResult(t, billing, "list_events", args{"serviceId": secondPostgresID}); !isError || got != secondPostgresID+isPostgres {
		t.Errorf("a Billing member's list_events of a Postgres = %q (isError %v), want the datastore's sentence", got, isError)
	}
}

// TestRenderMCPListEventsListsTheTypesItTakes holds tools/list's eventTypes to
// Render's: its server lists an enum on the argument's items, 44 of the 47
// types its OpenAPI names in the same order (the edge-cache three are not
// there), and leaves a type outside it to its REST list's refusal (read live
// 2026-12-28, w6/477). bex lists those 47, then its own, and takes every type
// it lists.
func TestRenderMCPListEventsListsTheTypesItTakes(t *testing.T) {
	const renderTypes = 47
	srv, _ := missingServiceServer(t)
	cs := mcpSessionAs(t, srv, "solo")
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(res.Tools, func(tool *mcp.Tool) bool { return tool.Name == "list_events" })
	raw, err := json.Marshal(res.Tools[i].InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			EventTypes struct {
				Type  string
				Enum  []string
				Items struct {
					Type string
					Enum []string
				}
			} `json:"eventTypes"`
		}
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	list := schema.Properties.EventTypes
	if list.Type != "array" || list.Enum != nil || list.Items.Type != "string" || len(list.Items.Enum) <= renderTypes {
		t.Fatalf("eventTypes = %+v, want an array whose string items list more than Render's %d types", list, renderTypes)
	}
	types := list.Items.Enum
	if render := types[:renderTypes]; render[0] != events.TypeArtifactFetchFailed || slices.ContainsFunc(render, func(v string) bool { return !events.RenderEventType(v) }) {
		t.Errorf("the first %d listed types are %v, want Render's", renderTypes, render)
	}
	if own := types[renderTypes:]; !slices.IsSorted(own) || !slices.Contains(own, events.TypeEnvVarsChanged) || slices.ContainsFunc(own, events.RenderEventType) {
		t.Errorf("the rest are %v, want bex's own, by name", own)
	}
	if isError, got := callResult(t, cs, "list_events", map[string]any{"serviceId": firstServiceID, "eventTypes": types}); isError {
		t.Errorf("list_events of every listed type = %q, want its list", got)
	}
}
