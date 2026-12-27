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
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestPGEventTimestampKeepsTheFraction reads events recorded at fractional
// seconds over real SQL (w37/059). Render's events carry their time to the
// microsecond, trimmed as RFC3339Nano trims it (…T05:05:03.536704Z,
// …T05:06:49.5293Z, …T05:06:08Z; read live 2026-12-26, w37/m890), so each
// event reads its stored fraction, and a time recorded to the whole second
// none, on REST's list-events and retrieve-event, GraphQL's serviceEvents and
// serviceEvent, and MCP's list_events, list_service_events and
// get_service_event. Two events in the same second then read in their order,
// a cursor still pages through them, and an event's own timestamp, sent back
// as startTime and endTime, still selects that event.
func TestPGEventTimestampKeepsTheFraction(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	tenant, err := st.CreateWorkspace(ctx, "event-fraction-"+uniqueRunSuffix(), store.PlanHobby, "user-x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	app, err := st.CreateApp(ctx, store.App{
		TenantID: tenant.ID, Name: "web", Image: "nginx:1", Type: "web_service",
		Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Second)
	if _, err := pool.Exec(ctx, `UPDATE apps SET created_at = $2 WHERE id = $1`, app.ID, at.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	// second is the whole second t falls in, as the wire writes it.
	second := func(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05") }
	opened, ended := at.Add(-10*time.Minute), at.Add(-6*time.Minute)
	if _, err := pool.Exec(ctx, `UPDATE deploys SET created_at = $2, started_at = $2, finished_at = $3, status = 'live' WHERE id = $1`,
		app.FirstDeployID, opened.Add(536704*time.Microsecond), ended.Add(529300*time.Microsecond)); err != nil {
		t.Fatal(err)
	}
	failed, whole := at.Add(-4*time.Minute), at.Add(-3*time.Minute)
	fact := func(key string, when time.Time) string {
		t.Helper()
		if _, err := st.InsertServiceEventFact(ctx, store.ServiceEventFact{
			SourceKey: key + ":" + app.ID, AppID: app.ID, Type: store.EventFactServerFailed, At: when,
		}); err != nil {
			t.Fatal(err)
		}
		return ids.Derive(ids.Event, "fact:"+key+":"+app.ID)
	}
	type want struct{ id, timestamp string }
	// Newest first, as every list reads; the two failures share a second.
	wants := []want{
		{fact("whole", whole), second(whole) + "Z"},
		{fact("later", failed.Add(750125*time.Microsecond)), second(failed) + ".750125Z"},
		{fact("earlier", failed.Add(250*time.Millisecond)), second(failed) + ".25Z"},
		{ids.Derive(ids.Event, app.FirstDeployID+":"+store.EventPhaseEnded), second(ended) + ".5293Z"},
		{ids.Derive(ids.Event, app.FirstDeployID+":"+store.EventPhaseStarted), second(opened) + ".536704Z"},
	}
	later, earlier := wants[1], wants[2]

	cr := eventsApp()
	cr.Labels[store.LabelAppID], cr.Labels[core.LabelTenant] = app.ID, tenant.ID
	base := &core.Base{
		Client: fakeClient(cr), Namespace: "default", Authz: &fakeChecker{allow: true},
		Workspace: fakeWorkspace{"client-1": tenant.ID, "user-x": tenant.ID},
		Clock:     func() time.Time { return at },
	}
	h, srv := serverWith(t, base, Deps{EventStore: st})
	cs := mcpSessionAs(t, srv, "user-x")
	types := []string{events.TypeDeployStarted, events.TypeDeployEnded, events.TypeServerFailed}

	type window struct {
		start, end string
		limit      int
		cursor     string
	}
	unwrap := func(page []restEvent) ([]wireEvent, string) {
		out, cursor := make([]wireEvent, 0, len(page)), ""
		for _, item := range page {
			out, cursor = append(out, item.Event), item.Cursor
		}
		return out, cursor
	}
	readers := []struct {
		name string
		read func(t *testing.T, w window) ([]wireEvent, string)
	}{
		{"REST list-events", func(t *testing.T, w window) ([]wireEvent, string) {
			query := url.Values{"type": {strings.Join(types, ",")}, "startTime": {w.start}, "endTime": {w.end}, "limit": {fmt.Sprint(w.limit)}, "cursor": {w.cursor}}
			res := do(t, h, http.MethodGet, "/v1/services/web/events?"+query.Encode(), testToken, "")
			if res.Code != http.StatusOK {
				t.Fatalf("REST = %d: %s", res.Code, res.Body.String())
			}
			var page []restEvent
			if err := json.Unmarshal(res.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			return unwrap(page)
		}},
		{"GraphQL serviceEvents", func(t *testing.T, w window) ([]wireEvent, string) {
			result := gql(t, h, fmt.Sprintf(`{serviceEvents(serviceId:"web",type:%q,startTime:%q,endTime:%q,limit:%d,cursor:%q){id type timestamp cursor}}`,
				strings.Join(types, ","), w.start, w.end, w.limit, w.cursor))
			var page []wireEvent
			last := ""
			for _, raw := range result["serviceEvents"].([]any) {
				row := raw.(map[string]any)
				page = append(page, wireEvent{ID: row["id"].(string), Type: row["type"].(string), Timestamp: row["timestamp"].(string)})
				last = row["cursor"].(string)
			}
			return page, last
		}},
		{"MCP list_events", func(t *testing.T, w window) ([]wireEvent, string) {
			return callRenderEvents(t, cs, map[string]any{"serviceId": "web", "eventTypes": types, "startTime": w.start, "endTime": w.end, "limit": w.limit, "cursor": w.cursor})
		}},
		{"MCP list_service_events", func(t *testing.T, w window) ([]wireEvent, string) {
			return unwrap(callListServiceEvents(t, srv, map[string]any{
				"serviceId": "web", "type": strings.Join(types, ","), "startTime": w.start, "endTime": w.end, "limit": w.limit, "cursor": w.cursor,
			}))
		}},
	}
	stamps := func(page []wireEvent) []want {
		out := make([]want, 0, len(page))
		for _, ev := range page {
			out = append(out, want{ev.ID, ev.Timestamp})
		}
		return out
	}
	start, end := at.Add(-15*time.Minute).Format(time.RFC3339), at.Add(-time.Minute).Format(time.RFC3339)
	for _, reader := range readers {
		t.Run(reader.name, func(t *testing.T) {
			page, _ := reader.read(t, window{start: start, end: end, limit: 100})
			if got := stamps(page); !slices.Equal(got, wants) {
				t.Fatalf("events = %v, want %v", got, wants)
			}
			// A page of one at a time reads the same events in the same order,
			// the two of one second included.
			var paged []want
			cursor := ""
			for range len(wants) + 1 {
				page, next := reader.read(t, window{start: start, end: end, limit: 1, cursor: cursor})
				if len(page) == 0 {
					break
				}
				paged, cursor = append(paged, stamps(page)...), next
			}
			if !slices.Equal(paged, wants) {
				t.Fatalf("paged one at a time = %v, want %v", paged, wants)
			}
			// An event's own timestamp is an exact bound: as both bounds it
			// selects that event alone, and the two of one second bound the pair.
			page, _ = reader.read(t, window{start: later.timestamp, end: later.timestamp, limit: 100})
			if got := stamps(page); !slices.Equal(got, []want{later}) {
				t.Fatalf("startTime = endTime = %s: events = %v, want %v", later.timestamp, got, []want{later})
			}
			page, _ = reader.read(t, window{start: earlier.timestamp, end: later.timestamp, limit: 100})
			if got := stamps(page); !slices.Equal(got, []want{later, earlier}) {
				t.Fatalf("startTime %s, endTime %s: events = %v, want %v", earlier.timestamp, later.timestamp, got, []want{later, earlier})
			}
		})
	}

	for _, w := range wants {
		res := do(t, h, http.MethodGet, "/v1/events/"+w.id, testToken, "")
		if res.Code != http.StatusOK {
			t.Fatalf("REST retrieve-event %s = %d: %s", w.id, res.Code, res.Body.String())
		}
		var ev wireEvent
		if err := json.Unmarshal(res.Body.Bytes(), &ev); err != nil {
			t.Fatal(err)
		}
		if ev.Timestamp != w.timestamp {
			t.Errorf("REST retrieve-event %s timestamp = %q, want %q", w.id, ev.Timestamp, w.timestamp)
		}
		one := gql(t, h, fmt.Sprintf(`{serviceEvent(id:%q){timestamp}}`, w.id))["serviceEvent"].(map[string]any)
		if got := one["timestamp"]; got != w.timestamp {
			t.Errorf("GraphQL serviceEvent %s timestamp = %v, want %q", w.id, got, w.timestamp)
		}
		if got := callGetServiceEvent(t, srv, w.id).Timestamp; got != w.timestamp {
			t.Errorf("MCP get_service_event %s timestamp = %q, want %q", w.id, got, w.timestamp)
		}
	}
}
