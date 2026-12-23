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

package webhooks

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

func webhookPGService(t *testing.T) (*Service, *store.PGStore, string) {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := store.Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := store.NewPGStore(pool)
	ten, err := st.CreateTenant(ctx, fmt.Sprintf("wh-adapters-%d", time.Now().UnixNano()%1e9), store.PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ten.ID) })
	// The delivery tests register loopback httptest receivers.
	svc := &Service{Base: &core.Base{Namespace: "default", Workspace: coretest.Workspaces{ten.ID}}, Store: st, checkHost: admitAnyHost}
	return svc, st, ten.ID
}

func checkWebhookIntervals(t *testing.T, st *store.PGStore, id string, wantOpen, wantTotal int) {
	t.Helper()
	var open, total int
	if err := st.Pool.QueryRow(t.Context(),
		`SELECT count(*) FILTER (WHERE disabled_at IS NULL), count(*)
		   FROM webhook_endpoint_eligibility WHERE endpoint_id = $1`, id).Scan(&open, &total); err != nil {
		t.Fatal(err)
	}
	if open != wantOpen || total != wantTotal {
		t.Fatalf("intervals: open=%d total=%d, want open=%d total=%d", open, total, wantOpen, wantTotal)
	}
}

// TestEveryEnabledStateAdapterShapesTheSameEligibility (w4/m212 t004): REST
// create(enabled:false) and PATCH, GraphQL setWebhookEndpointEnabled and
// updateWebhookEndpoint, and MCP update_webhook_endpoint all change an
// endpoint's eligibility history through the one store rule — over real
// Postgres, so the trigger behind every writer is what is exercised. A save
// that omits enabled, and a toggle the caller is refused, leave it unchanged.
func TestEveryEnabledStateAdapterShapesTheSameEligibility(t *testing.T) {
	svc, st, tenantID := webhookPGService(t)
	ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user-1", Method: "session"})
	rest := func(svc *Service, method, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		return webhookRESTAs(t, ctx, svc, method, target, body, nil)
	}

	created := rest(svc, http.MethodPost, "/v1/webhooks",
		`{"ownerId":"`+tenantID+`","name":"m212","url":"https://hooks.example.com/m212","enabled":false,"eventFilter":["deploy_ended"]}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("REST create = %d %s", created.Code, created.Body.String())
	}
	id := decodeObject(t, created)["id"].(string)
	checkWebhookIntervals(t, st, id, 0, 0)

	gql := webhookGraphQLAs(t, ctx, svc)
	gql(`mutation { setWebhookEndpointEnabled(id:"` + id + `", enabled:true) { id enabled } }`)
	checkWebhookIntervals(t, st, id, 1, 1)

	if rr := rest(svc, http.MethodPatch, "/v1/webhooks/"+id, `{"enabled":false}`); rr.Code != http.StatusOK {
		t.Fatalf("REST disable = %d %s", rr.Code, rr.Body.String())
	}
	checkWebhookIntervals(t, st, id, 0, 1)
	if rr := rest(svc, http.MethodPatch, "/v1/webhooks/"+id, `{"name":"m212-renamed"}`); rr.Code != http.StatusOK {
		t.Fatalf("REST rename = %d %s", rr.Code, rr.Body.String())
	}
	checkWebhookIntervals(t, st, id, 0, 1)

	client := webhookMCPClient(t, ctx, svc)
	if res, err := client.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_webhook_endpoint", Arguments: map[string]any{"id": id, "enabled": true},
	}); err != nil || res.IsError {
		t.Fatalf("MCP enable: %v %+v", err, res)
	}
	checkWebhookIntervals(t, st, id, 1, 2)

	gql(`mutation { updateWebhookEndpoint(id:"` + id + `", enabled:false) { id enabled } }`)
	checkWebhookIntervals(t, st, id, 0, 2)

	outsider := &Service{Base: &core.Base{Namespace: "default", Workspace: coretest.Workspaces{"tea-elsewhere"}}, Store: st}
	if rr := rest(outsider, http.MethodPatch, "/v1/webhooks/"+id, `{"enabled":true}`); rr.Code < 400 {
		t.Fatalf("outsider enable = %d %s, want a refusal", rr.Code, rr.Body.String())
	}
	checkWebhookIntervals(t, st, id, 0, 2)
}

func webhookGraphQLAs(t *testing.T, ctx context.Context, svc *Service) func(string) map[string]any {
	t.Helper()
	schema := webhookGraphQLSchema(t, svc)
	return func(query string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s: %v", query, res.Errors)
		}
		return res.Data.(map[string]any)
	}
}

// Commit a second write on the real store after the first request has done
// its reads and authorization, before its UPDATE reaches PostgreSQL.
type pausedWebhookUpdate struct {
	EndpointStore
	before func()
}

func (p pausedWebhookUpdate) UpdateWebhookEndpoint(ctx context.Context, tenantID, id string, patch store.WebhookEndpointPatch) (store.WebhookEndpoint, error) {
	p.before()
	return p.EndpointStore.UpdateWebhookEndpoint(ctx, tenantID, id, patch)
}

func webhookResponse(t *testing.T, ctx context.Context, svc *Service, id, body string) endpointWire {
	t.Helper()
	method := http.MethodPatch
	if body == "" {
		method = http.MethodGet
	}
	rr := webhookRESTAs(t, ctx, svc, method, "/v1/webhooks/"+id, body, nil)
	var ep endpointWire
	if rr.Code != http.StatusOK || json.Unmarshal(rr.Body.Bytes(), &ep) != nil {
		t.Fatalf("%s %s = %d %s", method, body, rr.Code, rr.Body.String())
	}
	return ep
}

func TestWebhookPatchPreservesConcurrentSettings(t *testing.T) {
	const rename = `{"name":"renamed"}`
	const repoint = `{"url":"https://new.example/destination","eventFilter":["deploy_ended"],"enabled":false}`
	for _, order := range []struct{ name, first, last string }{
		{"rename_last", repoint, rename},
		{"rename_first", rename, repoint},
	} {
		t.Run(order.name, func(t *testing.T) {
			svc, st, _ := webhookPGService(t)
			svc.Authz = manageChecker{admin: "user-1"}
			ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user-1", Method: "session"})
			ep, err := svc.Create(ctx, CreateRequest{Name: "old", URL: "https://old.example/hook", Enabled: true})
			if err != nil {
				t.Fatal(err)
			}
			paused := *svc
			paused.Store = pausedWebhookUpdate{st, func() {
				webhookResponse(t, ctx, svc, ep.ID, order.first)
			}}
			want := endpointWire{ID: ep.ID, Name: "renamed", URL: "https://new.example/destination",
				EventFilter: []string{TypeDeployEnded}, Enabled: false, Secret: ep.Secret}
			updated := webhookResponse(t, ctx, &paused, ep.ID, order.last)
			read := webhookResponse(t, ctx, svc, ep.ID, "")
			if !reflect.DeepEqual(updated, want) || !reflect.DeepEqual(read, want) {
				t.Errorf("PATCH and GET after concurrent changes: name=%q/%q url=%q/%q filter=%v/%v enabled=%t/%t",
					updated.Name, read.Name, updated.URL, read.URL, updated.EventFilter, read.EventFilter, updated.Enabled, read.Enabled)
			}
		})
	}
}

func TestWebhookPatchPreservesAutomaticDisable(t *testing.T) {
	svc, st, _ := webhookPGService(t)
	ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user-1", Method: "session"})
	ep, err := svc.Create(ctx, CreateRequest{Name: "old", URL: "https://old.example/hook", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	notice := func(want bool) {
		t.Helper()
		if got, err := st.ClaimWebhookFailureNotice(ctx, ep.ID, now, now.Add(-emailSuppression)); err != nil || got != want {
			t.Errorf("claim failure notice = %t, %v, want %t", got, err, want)
		}
	}
	notice(true)
	webhookResponse(t, ctx, svc, ep.ID, `{"eventFilter":["deploy_started"]}`)
	notice(false)
	webhookResponse(t, ctx, svc, ep.ID, `{"enabled":true}`)
	notice(false)
	if _, err := svc.SetEnabled(ctx, "", ep.ID, true); err != nil {
		t.Fatal(err)
	}
	notice(false)

	paused := *svc
	paused.Store = pausedWebhookUpdate{st, func() {
		d := store.WebhookDelivery{ID: ids.New(ids.WebhookDelivery), EndpointID: ep.ID,
			EventID: ids.New(ids.Event), EventType: TypeDeployStarted, Payload: "{}", NextAttemptAt: now}
		if _, err := st.EnqueueWebhookDeliveries(ctx, []store.WebhookDelivery{d}, now, "disable", 0); err != nil {
			t.Fatal(err)
		}
		if done, err := st.CompleteWebhookAttempt(ctx, store.WebhookAttemptCompletion{
			AttemptID: d.ID, StatusCode: 503, CompletedAt: now, NextAttemptAt: now,
			Exhausted: true, DisableReason: disabledReason,
		}); err != nil || !done {
			t.Fatalf("exhaust = %v, %v", done, err)
		}
	}}
	rename := webhookResponse(t, ctx, &paused, ep.ID, `{"name":"renamed"}`)
	if rename.Enabled || rename.Name != "renamed" {
		t.Errorf("rename = %+v, want disabled", rename)
	}
	check := func(enabled bool, reason string, wantOpen int) {
		t.Helper()
		got, err := svc.Get(ctx, "", ep.ID)
		if err != nil || got.Enabled != enabled || got.DisabledReason != reason || got.LatestStatus != DeliveryFailed {
			t.Errorf("read = %+v, %v, want enabled=%t, reason %q and latest failure", got, err, enabled, reason)
		}
		checkWebhookIntervals(t, st, ep.ID, wantOpen, wantOpen+1)
	}
	check(false, disabledReason, 0)
	notice(false)
	webhookResponse(t, ctx, svc, ep.ID, `{"enabled":true}`)
	check(true, "", 1)
	notice(true)
}

func TestWebhookPatchChecksDestinationAtWrite(t *testing.T) {
	svc, st, tenantID := webhookPGService(t)
	svc.Workspace = coretest.Workspaces{tenantID, "tea-elsewhere"}
	svc.Authz = manageChecker{admin: "user-1"}
	session := core.WithIdentity(t.Context(), core.Identity{Subject: "user-1", Method: "session"})
	delegated := core.WithIdentity(t.Context(), core.Identity{Subject: "user-1", Method: "oauth2",
		ClientID: "third-party", Human: true, CanonicalScopes: core.ScopeWrite})
	ep, err := svc.Create(session, CreateRequest{Name: "old", URL: "https://old.example/hook", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	const sameURL = `{"name":"same","url":"https://old.example/hook"}`
	got := webhookResponse(t, delegated, svc, ep.ID, sameURL)
	if got.Name != "same" || got.URL != RedactedURL(ep.URL) || got.Secret != "" {
		t.Fatalf("unchanged URL should allow a redacted rename: %+v", got)
	}
	paused := *svc
	paused.Store = pausedWebhookUpdate{st, func() {
		webhookResponse(t, session, svc, ep.ID, `{"url":"https://new.example/destination"}`)
	}}
	rr := webhookRESTAs(t, delegated, &paused, http.MethodPatch, "/v1/webhooks/"+ep.ID,
		`{"name":"refused","url":"https://old.example/hook"}`, nil)
	if rr.Code != http.StatusForbidden {
		t.Errorf("stale repoint = %d %s, want 403", rr.Code, rr.Body.String())
	}
	read := webhookResponse(t, session, svc, ep.ID, "")
	if read.Name != "same" || read.URL != "https://new.example/destination" {
		t.Errorf("denied patch changed name or destination: %q, %q", read.Name, read.URL)
	}
	rr = webhookRESTAs(t, delegated, svc, http.MethodPatch, "/v1/webhooks/"+ep.ID+"?ownerId=tea-elsewhere", sameURL, nil)
	if rr.Code != http.StatusNotFound {
		t.Errorf("repoint in the wrong workspace = %d, want 404", rr.Code)
	}
}

func TestWebhookPatchFiltersAcrossAdapters(t *testing.T) {
	svc, _, _ := webhookPGService(t)
	ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user-1", Method: "session"})
	ep, err := svc.Create(ctx, CreateRequest{Name: "filtered", URL: "https://hooks.example/start", Enabled: true, EventTypes: []string{TypeDeployStarted}})
	if err != nil {
		t.Fatal(err)
	}
	gql := webhookGraphQLAs(t, ctx, svc)
	client := webhookMCPClient(t, ctx, svc)
	mcpUpdate := func(fields map[string]any) {
		t.Helper()
		fields["id"] = ep.ID
		if res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "update_webhook_endpoint", Arguments: fields}); err != nil || res.IsError {
			t.Fatalf("MCP update: %v %+v", err, res)
		}
	}
	check := func(want ...string) {
		t.Helper()
		got := webhookResponse(t, ctx, svc, ep.ID, "")
		if got.Enabled || got.EventFilter == nil || !slices.Equal(got.EventFilter, want) {
			t.Fatalf("enabled=%t filter=%#v, want disabled with %v", got.Enabled, got.EventFilter, want)
		}
	}

	mcpUpdate(map[string]any{"enabled": false})
	check(TypeDeployStarted)
	gql(`mutation { updateWebhookEndpoint(id:"` + ep.ID + `", eventTypes:[]) { id } }`)
	check()
	webhookResponse(t, ctx, svc, ep.ID, `{"eventFilter":["deploy_ended"]}`)
	gql(`mutation { updateWebhookEndpoint(id:"` + ep.ID + `", name:"edited") { id } }`)
	check(TypeDeployEnded)
	mcpUpdate(map[string]any{"eventTypes": []string{}})
	check()
	for _, filter := range []string{"null", "[]"} {
		webhookResponse(t, ctx, svc, ep.ID, `{"eventFilter":["deploy_started"]}`)
		webhookResponse(t, ctx, svc, ep.ID, `{"eventFilter":`+filter+`}`)
		check()
	}

	other, err := svc.Create(ctx, CreateRequest{Name: "other", URL: "https://hooks.example/other"})
	if err != nil {
		t.Fatal(err)
	}
	rr := webhookRESTAs(t, ctx, svc, http.MethodPatch, "/v1/webhooks/"+other.ID, `{"name":"EDITED"}`, nil)
	if rr.Code != http.StatusConflict || decodeObject(t, rr)["code"] != WebhookNameConflictCode {
		t.Errorf("duplicate name = %d %s", rr.Code, rr.Body.String())
	}
}
