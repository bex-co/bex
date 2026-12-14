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
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestPGEventsRESTListsRenderVocabularyUnlessAsked is w22/m984 over real SQL.
// Render's SDKs parse a listed event's type as a closed enum, so REST's list
// answers only Render's types: bex's env_vars_changed, service_woken,
// service_hibernated, a legacy auto_deploy_changed and edge_cache_enabled sit
// between Render's events here, and the default pages step over them with
// every page full while more exist, through the conformance-checked server.
// includeBexEvents=true pages every row, and GraphQL and both MCP tools list
// every row as they did before.
func TestPGEventsRESTListsRenderVocabularyUnlessAsked(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	tenant, err := st.CreateWorkspace(ctx, "event-vocab-"+uniqueRunSuffix(), store.PlanHobby, "user-x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, tenant.ID)
		_ = st.DeleteTenant(context.Background(), tenant.ID)
	})
	app, err := st.CreateApp(ctx, store.App{
		TenantID: tenant.ID, Name: "web", Image: "nginx:1", Type: "web_service",
		Branch: "main", Port: 80, Replicas: 1, Tier: "free",
	})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Second)
	ago := func(minutes int) time.Time { return at.Add(-time.Duration(minutes) * time.Minute) }
	if _, err := pool.Exec(ctx, `UPDATE apps SET created_at = $2 WHERE id = $1`, app.ID, at.Add(-30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	// deploy_started is the row's created_at, deploy_ended its finished_at.
	if _, err := pool.Exec(ctx, `UPDATE deploys SET created_at = $2, started_at = $2, finished_at = $3, status = 'live' WHERE id = $1`,
		app.FirstDeployID, ago(9), ago(7)); err != nil {
		t.Fatal(err)
	}
	fact := func(factType store.ServiceEventFactType, minutes int) string {
		t.Helper()
		key := string(factType) + ":" + app.ID
		if _, err := st.InsertServiceEventFact(ctx, store.ServiceEventFact{SourceKey: key, AppID: app.ID, Type: factType, At: ago(minutes)}); err != nil {
			t.Fatal(err)
		}
		return "fact:" + key
	}
	audit := func(verb string, minutes int, edgeCacheTo *bool) string {
		t.Helper()
		auditID := ids.New(ids.Audit)
		if _, err := pool.Exec(ctx, `
			INSERT INTO audit_events (id, workspace_id, resource, target, verb, caller, outcome, at, edge_cache_enabled_to)
			VALUES ($1, $2, $3, $4, $5, 'user-x', 'allowed', $6, $7)`,
			auditID, tenant.ID, core.WorkspaceObject(tenant.ID), core.ServiceTarget(app.ID), verb, ago(minutes), edgeCacheTo); err != nil {
			t.Fatal(err)
		}
		return auditID + ":"
	}
	type row struct{ key, eventType string }
	// Newest first, Render's types interleaved with bex's.
	all := []row{
		{audit("secrets.SetEnvVar", 1, nil), events.TypeEnvVarsChanged},
		{audit("apps.Suspend", 2, nil), events.TypeSuspenderAdded},
		{fact(store.EventFactServiceWoken, 3), events.TypeServiceWoken},
		{fact(store.EventFactServiceHibernated, 4), events.TypeServiceHibernated},
		{fact(store.EventFactServerFailed, 5), events.TypeServerFailed},
		{audit(core.AuditVerbSetAutoDeploy, 6, nil), events.TypeAutoDeployChanged},
		{app.FirstDeployID + ":ended", events.TypeDeployEnded},
		{audit(core.AuditVerbSetCacheProfile, 8, new(true)), events.TypeEdgeCacheEnabled},
		{app.FirstDeployID + ":started", events.TypeDeployStarted},
	}
	var everyID, everyType, renderIDs, renderTypes []string
	for _, r := range all {
		id := ids.Derive(ids.Event, r.key)
		everyID, everyType = append(everyID, id), append(everyType, r.eventType)
		if r.eventType != events.TypeEnvVarsChanged && r.eventType != events.TypeServiceWoken && r.eventType != events.TypeServiceHibernated &&
			r.eventType != events.TypeAutoDeployChanged && r.eventType != events.TypeEdgeCacheEnabled {
			renderIDs, renderTypes = append(renderIDs, id), append(renderTypes, r.eventType)
		}
	}

	cr := eventsApp()
	cr.Labels[store.LabelAppID], cr.Labels[core.LabelTenant] = app.ID, tenant.ID
	base := &core.Base{
		Client: fakeClient(cr), Namespace: "default", Authz: &fakeChecker{allow: true},
		Clock: func() time.Time { return at },
	}
	h, srv := serverWith(t, base, Deps{EventStore: st})
	cs := mcpSessionAs(t, srv, "user-x")
	start := ago(30).Format(time.RFC3339)

	rest := func(extra url.Values) func(t *testing.T, cursor string) ([]wireEvent, string) {
		return func(t *testing.T, cursor string) ([]wireEvent, string) {
			query := url.Values{"startTime": {start}, "limit": {"2"}, "cursor": {cursor}}
			for k, v := range extra {
				query[k] = v
			}
			res := do(t, h, http.MethodGet, "/v1/services/web/events?"+query.Encode(), testToken, "")
			if res.Code != http.StatusOK {
				t.Fatalf("REST = %d: %s", res.Code, res.Body.String())
			}
			var page []restEvent
			if err := json.Unmarshal(res.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			out, last := make([]wireEvent, 0, len(page)), ""
			for _, item := range page {
				out, last = append(out, item.Event), item.Cursor
			}
			return out, last
		}
	}
	for _, reader := range []struct {
		name       string
		read       func(t *testing.T, cursor string) ([]wireEvent, string)
		ids, types []string
	}{
		{"REST", rest(nil), renderIDs, renderTypes},
		{"REST includeBexEvents=false", rest(url.Values{"includeBexEvents": {"false"}}), renderIDs, renderTypes},
		{"REST includeBexEvents=true", rest(url.Values{"includeBexEvents": {"true"}}), everyID, everyType},
		{"GraphQL", func(t *testing.T, cursor string) ([]wireEvent, string) {
			result := gql(t, h, fmt.Sprintf(`{serviceEvents(serviceId:"web",startTime:%q,limit:2,cursor:%q){id type cursor}}`, start, cursor))
			var page []wireEvent
			last := ""
			for _, raw := range result["serviceEvents"].([]any) {
				row := raw.(map[string]any)
				page = append(page, wireEvent{ID: row["id"].(string), Type: row["type"].(string)})
				last = row["cursor"].(string)
			}
			return page, last
		}, everyID, everyType},
		{"list_events", func(t *testing.T, cursor string) ([]wireEvent, string) {
			return callRenderEvents(t, cs, map[string]any{"serviceId": "web", "startTime": start, "limit": 2, "cursor": cursor})
		}, everyID, everyType},
		{"list_service_events", func(t *testing.T, cursor string) ([]wireEvent, string) {
			out := callTool[struct{ Events []restEvent }](t, cs, "list_service_events", map[string]any{
				"serviceId": "web", "startTime": start, "limit": 2, "cursor": cursor,
			})
			page, last := make([]wireEvent, 0, len(out.Events)), ""
			for _, item := range out.Events {
				page, last = append(page, item.Event), item.Cursor
			}
			return page, last
		}, everyID, everyType},
	} {
		t.Run(reader.name, func(t *testing.T) {
			cursor := ""
			var gotIDs, gotTypes []string
			for range len(reader.ids) + 1 {
				page, next := reader.read(t, cursor)
				// Every page is full while more events remain, however many
				// hidden rows sit between them.
				if want := min(2, len(reader.ids)-len(gotIDs)); len(page) != want {
					t.Fatalf("page after %q has %d events, want %d: %+v", cursor, len(page), want, page)
				}
				for _, event := range page {
					gotIDs, gotTypes = append(gotIDs, event.ID), append(gotTypes, event.Type)
				}
				if len(page) == 0 {
					if next != "" {
						t.Fatalf("an empty page carries cursor %q", next)
					}
					break
				}
				if next == "" || next == cursor {
					t.Fatalf("page cursor did not advance: %q -> %q", cursor, next)
				}
				cursor = next
			}
			if !slices.Equal(gotIDs, reader.ids) || !slices.Equal(gotTypes, reader.types) {
				t.Fatalf("pages = %v %v, want %v %v", gotIDs, gotTypes, reader.ids, reader.types)
			}
		})
	}

	// A bex type filters only with the flag; without it Render's enum refuses it.
	byType := func(query string) *http.Response {
		res := do(t, h, http.MethodGet, "/v1/services/web/events?startTime="+url.QueryEscape(start)+"&"+query, testToken, "")
		return res.Result()
	}
	if res := byType("type=service_woken"); res.StatusCode != http.StatusBadRequest {
		t.Errorf("?type=service_woken = %d, want 400", res.StatusCode)
	}
	res := byType("includeBexEvents=true&type=service_woken,server_failed")
	var page []restEvent
	if err := json.NewDecoder(res.Body).Decode(&page); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("?includeBexEvents=true&type=service_woken,server_failed = %d (%v)", res.StatusCode, err)
	}
	var got []string
	for _, item := range page {
		got = append(got, item.Event.Type)
	}
	if want := []string{events.TypeServiceWoken, events.TypeServerFailed}; !slices.Equal(got, want) {
		t.Errorf("?includeBexEvents=true&type=service_woken,server_failed = %v, want %v", got, want)
	}
}
