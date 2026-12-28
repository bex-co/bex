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
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestRenderMCPListEventsRelaysItsRESTListsRefusals is Render's live read of
// its MCP server's list_events (2026-12-27 and 2026-12-28, w6/453) through the
// composed server. The handler joins eventTypes into its REST list's `type` and
// relays that list's 400: an event type it does not know answers `received
// response code 400: event type is invalid: <v>`, after a missing serviceId and
// a bound that does not parse, which the handler refuses itself, and before a
// service that exists nowhere, a cursor and a limit. A cursor no list issued
// and a limit outside 0 to 100 are relayed too, the cursor first. bex repeats a
// value only when it is made of an id's characters (ADR006), and reads its own
// types, which Render's list does not know.
func TestRenderMCPListEventsRelaysItsRESTListsRefusals(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	fake := eventFixture(at)
	base := &core.Base{
		Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true},
		Clock: func() time.Time { return at },
	}
	cs := mcpSessionAs(t, NewServer(base, Deps{EventStore: fake}), "user-1")
	const (
		nowhere = "srv-c0000000000000000000"
		invalid = "received response code 400: event type is invalid"
	)
	badBound := func(field string) string {
		return "invalid " + field + `, expected RFC3339 (e.g. 2024-01-01T12:00:00Z): parsing time "yesterday" as "2006-01-02T15:04:05Z07:00": cannot parse "yesterday" as "2006"`
	}
	types := func(entries ...string) []string { return entries }

	for _, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"unknown", map[string]any{"serviceId": "web", "eventTypes": types("bogus")}, invalid + ": bogus"},
		{"the first of two", map[string]any{"serviceId": "web", "eventTypes": types("deploy_ended", "bogus", "bad2")}, invalid + ": bogus"},
		{"joined in an entry", map[string]any{"serviceId": "web", "eventTypes": types("deploy_ended,bogus")}, invalid + ": bogus"},
		{"blank", map[string]any{"serviceId": "web", "eventTypes": types("")}, invalid + ": "},
		{"stray comma", map[string]any{"serviceId": "web", "eventTypes": types("deploy_ended,")}, invalid + ": "},
		// Render repeats these as sent; no id is made of their characters.
		{"padded", map[string]any{"serviceId": "web", "eventTypes": types(" deploy_ended")}, invalid},
		{"in another case", map[string]any{"serviceId": "web", "eventTypes": types("DEPLOY_ENDED")}, invalid},
		{"markup", map[string]any{"serviceId": "web", "eventTypes": types("a<b")}, invalid},

		// After what the handler refuses itself.
		{"after a missing serviceId", map[string]any{"eventTypes": types("bogus")}, "required parameter not present: serviceId"},
		{"after startTime", map[string]any{"serviceId": "web", "eventTypes": types("bogus"), "startTime": "yesterday"}, badBound("startTime")},
		{"after endTime", map[string]any{"serviceId": "web", "eventTypes": types("bogus"), "endTime": "yesterday"}, badBound("endTime")},

		// Before everything else the REST list judges.
		{"before a service that exists nowhere", map[string]any{"serviceId": nowhere, "eventTypes": types("bogus")}, invalid + ": bogus"},
		{"before limit 0", map[string]any{"serviceId": "web", "eventTypes": types("bogus"), "limit": 0}, invalid + ": bogus"},
		{"before limit 101", map[string]any{"serviceId": "web", "eventTypes": types("bogus"), "limit": 101}, invalid + ": bogus"},
		{"before the cursor", map[string]any{"serviceId": "web", "eventTypes": types("bogus"), "cursor": "zzz"}, invalid + ": bogus"},
		{"before an inverted window", map[string]any{"serviceId": "web", "eventTypes": types("bogus"), "startTime": "2026-07-02T00:00:00Z", "endTime": "2026-07-01T00:00:00Z"}, invalid + ": bogus"},

		{"limit -1", map[string]any{"serviceId": "web", "limit": -1}, relayedNegative},
		{"limit 101", map[string]any{"serviceId": "web", "limit": 101}, relayedTooLarge},
		{"cursor", map[string]any{"serviceId": "web", "cursor": "zzz"}, relayedCursor},
		{"cursor before the limit", map[string]any{"serviceId": "web", "cursor": "zzz", "limit": 101}, relayedCursor},
		// Read as Go's int(v), as list_deploys' is (w6/477).
		{"limit -1.5", map[string]any{"serviceId": "web", "limit": -1.5}, relayedNegative},
		{"limit 101.2", map[string]any{"serviceId": "web", "limit": 101.2}, relayedTooLarge},
		{"limit 1e18", map[string]any{"serviceId": "web", "limit": 1e18}, relayedTooLarge},
		{"limit 1e30, past 64 bits", map[string]any{"serviceId": "web", "limit": 1e30}, relayedNegative},
	} {
		fake.gotFil = store.ServiceEventFilter{}
		if isError, got := callResult(t, cs, "list_events", tc.args); !isError || got != tc.want {
			t.Errorf("%s: list_events %v = %q (isError %v), want %q", tc.name, tc.args, got, isError, tc.want)
		}
		if fake.gotFil.Limit != 0 {
			t.Errorf("%s: the refused call read the store: %+v", tc.name, fake.gotFil)
		}
	}

	// What the list takes, as the store is asked for it.
	ended, everyPhase := []string{store.EventPhaseEnded}, []string{store.EventPhaseStarted, store.EventPhaseEnded}
	for _, tc := range []struct {
		name   string
		args   map[string]any
		phases []string
		builds bool // build_ended, a fact
		envs   bool // env_vars_changed, bex's own type, an audited verb
		limit  int
	}{
		{"two types", map[string]any{"eventTypes": types("deploy_ended", "build_ended")}, ended, true, false, 20},
		{"two types joined in an entry", map[string]any{"eventTypes": types("deploy_ended,build_ended")}, ended, true, false, 20},
		{"bex's own type", map[string]any{"eventTypes": types(events.TypeEnvVarsChanged)}, nil, false, true, 20},
		{"an empty list, every type", map[string]any{"eventTypes": []string{}}, everyPhase, true, true, 20},
		{"limit 0, the first 1000", map[string]any{"limit": 0}, everyPhase, true, true, 1000},
		{"limit 0.5", map[string]any{"limit": 0.5}, everyPhase, true, true, 1000},
		{"limit -0.5", map[string]any{"limit": -0.5}, everyPhase, true, true, 1000},
		{"limit 2.7", map[string]any{"limit": 2.7}, everyPhase, true, true, 2},
		{"limit 100.9", map[string]any{"limit": 100.9}, everyPhase, true, true, 100},
	} {
		fake.gotFil = store.ServiceEventFilter{}
		tc.args["serviceId"] = "web"
		callRenderEvents(t, cs, tc.args)
		got := fake.gotFil
		if !slices.Equal(got.Phases, tc.phases) || slices.Contains(got.FactTypes, events.TypeBuildEnded) != tc.builds ||
			slices.Contains(got.Verbs, "secrets.SetEnvVar") != tc.envs || got.Limit != tc.limit {
			t.Errorf("%s: list_events %v asked the store for %+v", tc.name, tc.args, got)
		}
	}
	inverted := map[string]any{"serviceId": "web", "startTime": "2026-07-02T00:00:00Z", "endTime": "2026-07-01T00:00:00Z"}
	if page, _ := callRenderEvents(t, cs, inverted); len(page) != 0 {
		t.Errorf("an inverted window listed %d events, want none", len(page))
	}
}
