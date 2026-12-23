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
	"strings"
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

// TestAPIKeyWebhookCreatedByAndFailureNoticesPG (w34-routine/095): real-DB
// proof against PostgreSQL's SubjectIsWorkspaceAdmin (`AND kind = 'user'`):
//  1. Creating a webhook with an attributed Admin API key via MCP, REST, and
//     GraphQL persists the human Admin's Kratos subject in created_by,
//     matching a human-session create.
//  2. Even after the API key is revoked (removed from tenant_members and
//     KeyCreators), driving 3 consecutive failures and retry exhaustion sends
//     both the 3rd-failure warning and final auto-disable email to the human
//     Admin.
//  3. Once that human Admin is demoted to developer, further failing
//     deliveries skip emailing (preserving round-14 #6).
func TestAPIKeyWebhookCreatedByAndFailureNoticesPG(t *testing.T) {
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

	run := time.Now().UnixNano() % 1e9
	adminSub := fmt.Sprintf("11111111-1111-4111-8111-%012d", run)
	otherAdminSub := fmt.Sprintf("22222222-2222-4222-8222-%012d", run)
	keyUUID := fmt.Sprintf("33333333-3333-4333-8333-%012d", run)

	ws, err := st.CreateWorkspace(ctx, fmt.Sprintf("wh-apikey-attr-%d", run), store.PlanScale, adminSub)
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ws.ID) })
	if err := st.AddMember(ctx, otherAdminSub, ws.ID, "admin"); err != nil {
		t.Fatalf("AddMember(otherAdmin): %v", err)
	}
	if role, err := st.BindClientForCreator(ctx, keyUUID, ws.ID, adminSub); err != nil || role != "admin" {
		t.Fatalf("BindClientForCreator(key) = (%q, %v), want (\"admin\", nil)", role, err)
	}

	// Confirm the precondition in real Postgres: the human Admin passes
	// SubjectIsWorkspaceAdmin (`kind = 'user'`), while the API key machine row
	// does not.
	if ok, err := st.SubjectIsWorkspaceAdmin(ctx, ws.ID, adminSub); err != nil || !ok {
		t.Fatalf("SubjectIsWorkspaceAdmin(human) = (%v, %v), want (true, nil)", ok, err)
	}
	if ok, err := st.SubjectIsWorkspaceAdmin(ctx, ws.ID, keyUUID); err != nil || ok {
		t.Fatalf("SubjectIsWorkspaceAdmin(key) = (%v, %v), want (false, nil)", ok, err)
	}

	failingDest := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(failingDest.Close)

	svc := &Service{
		Base: &core.Base{
			Namespace:   "default",
			Workspace:   coretest.Workspaces{ws.ID},
			Authz:       adminsChecker{adminSub: true, keyUUID: true},
			KeyCreators: coretest.KeyCreators{keyUUID: adminSub},
		},
		Store:     st,
		UserIDs:   st,
		checkHost: admitAnyHost,
	}
	// The members list mints the Admin's user id; createdBy then reads it.
	adminOwn, err := st.OwnerIDForSubject(ctx, adminSub)
	if err != nil {
		t.Fatalf("OwnerIDForSubject: %v", err)
	}
	adminUsr := ids.UserPublicID(adminOwn)
	humanCtx := core.WithIdentity(ctx, core.Identity{Subject: adminSub, Method: core.MethodSession, Human: true})
	keyCtx := core.WithIdentity(ctx, core.Identity{Subject: keyUUID, ClientID: keyUUID, Method: core.MethodOAuth2})
	schema := webhookGraphQLSchema(t, svc)

	// Create webhooks with the API key via MCP, REST, and GraphQL, plus a human
	// control via REST.
	mcpClient := webhookMCPClient(t, keyCtx, svc)
	mcpRes, err := mcpClient.CallTool(keyCtx, &mcp.CallToolParams{
		Name: "create_webhook_endpoint",
		Arguments: map[string]any{
			"name": "pg-mcp-key", "url": failingDest.URL,
			"eventTypes": []string{TypeDeployStarted}, "enabled": true,
		},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP create_webhook_endpoint: err=%v res=%+v", err, mcpRes)
	}
	rawMCP, _ := json.Marshal(mcpRes.StructuredContent)
	var mcpWire endpointWire
	if err := json.Unmarshal(rawMCP, &mcpWire); err != nil {
		t.Fatal(err)
	}

	restRec := webhookRESTAs(t, keyCtx, svc, http.MethodPost, "/v1/webhooks",
		`{"ownerId":"`+ws.ID+`","name":"pg-rest-key","url":"`+failingDest.URL+`","enabled":false,"eventFilter":["deploy_started"]}`, nil)
	if restRec.Code != http.StatusCreated {
		t.Fatalf("REST API-key create = %d %s", restRec.Code, restRec.Body.String())
	}
	restID := decodeObject(t, restRec)["id"].(string)

	gqlRes := graphql.Do(graphql.Params{
		Schema: schema, Context: keyCtx,
		RequestString: `mutation { createWebhookEndpoint(ownerId: "` + ws.ID + `", name: "pg-gql-key", url: "` + failingDest.URL + `", eventTypes: ["deploy_started"], enabled: false) { id createdBy } }`,
	})
	if len(gqlRes.Errors) > 0 {
		t.Fatalf("GraphQL API-key create: %v", gqlRes.Errors)
	}
	gqlID := gqlRes.Data.(map[string]any)["createWebhookEndpoint"].(map[string]any)["id"].(string)

	humanRec := webhookRESTAs(t, humanCtx, svc, http.MethodPost, "/v1/webhooks",
		`{"ownerId":"`+ws.ID+`","name":"pg-human","url":"`+failingDest.URL+`","enabled":false,"eventFilter":["deploy_started"]}`, nil)
	if humanRec.Code != http.StatusCreated {
		t.Fatalf("REST human create = %d %s", humanRec.Code, humanRec.Body.String())
	}
	humanID := decodeObject(t, humanRec)["id"].(string)

	for label, id := range map[string]string{
		"MCP": mcpWire.ID, "REST": restID, "GraphQL": gqlID, "human": humanID,
	} {
		ep, err := st.GetWebhookEndpoint(ctx, ws.ID, id)
		if err != nil {
			t.Fatalf("%s GetWebhookEndpoint: %v", label, err)
		}
		if ep.CreatedBy != adminSub {
			t.Fatalf("%s Postgres created_by = %q, want %q", label, ep.CreatedBy, adminSub)
		}
		q := graphql.Do(graphql.Params{
			Schema: schema, Context: humanCtx,
			RequestString: `query { webhookEndpoint(id: "` + id + `") { id createdBy } }`,
		})
		if len(q.Errors) > 0 {
			t.Fatalf("%s GraphQL webhookEndpoint: %v", label, q.Errors)
		}
		if got := q.Data.(map[string]any)["webhookEndpoint"].(map[string]any)["createdBy"].(string); got != adminUsr {
			t.Fatalf("%s GraphQL createdBy = %q, want the Admin's usr- id %q", label, got, adminUsr)
		}
	}

	// Revoke the API key before delivery failures occur.
	if err := st.UnbindClient(ctx, keyUUID); err != nil {
		t.Fatalf("UnbindClient(key): %v", err)
	}

	// Drive 4 failing attempts (3rd-failure warning + final auto-disable) on
	// the MCP API-key-created endpoint using real Postgres SubjectIsWorkspaceAdmin.
	baseNow := time.Now().UTC().Truncate(time.Second)
	now := baseNow
	if _, err := st.EnqueueWebhookDeliveries(ctx, []store.WebhookDelivery{{
		ID: ids.New(ids.WebhookDelivery), EndpointID: mcpWire.ID,
		EventID: ids.Derive(ids.Event, fmt.Sprintf("w34-095-%d-1", run)), EventType: TypeDeployStarted,
		ServiceID: "srv-test", Payload: `{"type":"deploy_started","data":{}}`, NextAttemptAt: now.Add(-time.Second),
	}}, now, fmt.Sprintf("w34-095-%d-1", run), 0); err != nil {
		t.Fatalf("EnqueueWebhookDeliveries #1: %v", err)
	}

	mailer := &fakeMailer{}
	w := &Worker{
		Store:   st,
		Mailer:  mailer,
		Emails:  fakeEmails{adminSub: "admin@example.com"},
		Backoff: []time.Duration{time.Second, time.Second, time.Second},
		Clock:   func() time.Time { return now },
		Client:  failingDest.Client(),
	}
	for i := range 4 {
		if err := w.send(ctx); err != nil {
			t.Fatalf("worker send %d: %v", i, err)
		}
		now = now.Add(2 * time.Second)
	}
	if got := mailer.count(); got != 2 {
		t.Fatalf("emails after revoked-key failures = %d (%v), want 2", got, mailer.sends)
	}
	if !strings.Contains(mailer.sends[0], "admin@example.com") || !strings.Contains(mailer.sends[0], "failing to deliver") {
		t.Errorf("first email = %q, want 3rd-failure warning to admin@example.com", mailer.sends[0])
	}
	if !strings.Contains(mailer.sends[1], "admin@example.com") || !strings.Contains(mailer.sends[1], "was disabled") {
		t.Errorf("second email = %q, want auto-disable notice to admin@example.com", mailer.sends[1])
	}
	epAfter, err := st.GetWebhookEndpoint(ctx, ws.ID, mcpWire.ID)
	if err != nil {
		t.Fatalf("GetWebhookEndpoint after exhaustion: %v", err)
	}
	if epAfter.Enabled {
		t.Fatal("endpoint should be auto-disabled after retry exhaustion")
	}

	// Re-enable the endpoint, demote the human Admin to developer, and verify
	// that further failures send ZERO emails (round-14 #6).
	if _, err := st.SetWebhookEndpointEnabled(ctx, ws.ID, mcpWire.ID, true, ""); err != nil {
		t.Fatalf("re-enable endpoint: %v", err)
	}
	if err := st.UpdateMemberRole(ctx, ws.ID, adminSub, "developer"); err != nil {
		t.Fatalf("UpdateMemberRole(demote): %v", err)
	}
	if _, err := st.EnqueueWebhookDeliveries(ctx, []store.WebhookDelivery{{
		ID: ids.New(ids.WebhookDelivery), EndpointID: mcpWire.ID,
		EventID: ids.Derive(ids.Event, fmt.Sprintf("w34-095-%d-2", run)), EventType: TypeDeployStarted,
		ServiceID: "srv-test", Payload: `{"type":"deploy_started","data":{}}`, NextAttemptAt: now.Add(-time.Second),
	}}, now, fmt.Sprintf("w34-095-%d-2", run), 0); err != nil {
		t.Fatalf("EnqueueWebhookDeliveries #2: %v", err)
	}
	beforeDemote := mailer.count()
	for i := range 4 {
		if err := w.send(ctx); err != nil {
			t.Fatalf("post-demote worker send %d: %v", i, err)
		}
		now = now.Add(2 * time.Second)
	}
	if got := mailer.count(); got != beforeDemote {
		t.Fatalf("post-demote emails = %d (%v), want 0 new notices", got-beforeDemote, mailer.sends[beforeDemote:])
	}
}
