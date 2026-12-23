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
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type failingAfterKeyCreators struct {
	creators  map[string]string
	failAfter int
	failErr   error
	calls     int
}

func (f *failingAfterKeyCreators) APIKeyCreator(_ context.Context, clientID string) (string, bool, error) {
	f.calls++
	if f.failErr != nil && f.calls > f.failAfter {
		return "", false, f.failErr
	}
	creator, ok := f.creators[clientID]
	return creator, ok, nil
}

// TestAPIKeyWebhookCreateAttributesHumanCreatorAcrossSurfaces (w34-routine/095):
// creating a webhook endpoint with an attributed Admin API key via MCP, REST,
// or GraphQL must persist the human Admin's Kratos subject in created_by
// (matching a human session create) while audit rows keep recording the
// calling API key identity. A key-registry outage fails closed without writing
// an endpoint row.
func TestAPIKeyWebhookCreateAttributesHumanCreatorAcrossSurfaces(t *testing.T) {
	const (
		adminSub = "11111111-1111-4111-8111-111111111111"
		keyUUID  = "33333333-3333-4333-8333-333333333333"
		wsID     = "tea-default"
		adminOwn = "own-a1a2b3c4d5e6f7g8h9i0"
		adminUsr = "usr-a1a2b3c4d5e6f7g8h9i0"
	)
	st := newFakeEndpointStore()
	sink := &auditSink{}
	creators := &failingAfterKeyCreators{creators: map[string]string{keyUUID: adminSub}}
	svc := &Service{
		Base: &core.Base{
			Namespace:   "default",
			Workspace:   coretest.Workspaces{wsID},
			Authz:       adminsChecker{adminSub: true, keyUUID: true},
			KeyCreators: creators,
			Audit:       sink,
		},
		Store:   st,
		UserIDs: coretest.UserIDs{adminSub: adminOwn},
	}

	humanCtx := core.WithIdentity(context.Background(), core.Identity{
		Subject: adminSub, Method: core.MethodSession, Human: true,
	})
	keyCtx := core.WithIdentity(context.Background(), core.Identity{
		Subject: keyUUID, ClientID: keyUUID, Method: core.MethodOAuth2,
	})
	schema := webhookGraphQLSchema(t, svc)

	gqlCreatedBy := func(ctx context.Context, id string) string {
		t.Helper()
		res := graphql.Do(graphql.Params{
			Schema: schema, Context: ctx,
			RequestString: `query { webhookEndpoint(id: "` + id + `") { id createdBy } }`,
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL webhookEndpoint(%s): %v", id, res.Errors)
		}
		coretest.AssertNoIdentityLeak(t, "GraphQL webhookEndpoint", res.Data, adminSub, keyUUID, adminOwn)
		data := res.Data.(map[string]any)["webhookEndpoint"].(map[string]any)
		return data["createdBy"].(string)
	}

	// Control: human Kratos session create via REST.
	humanRec := webhookRESTAs(t, humanCtx, svc, http.MethodPost, "/v1/webhooks",
		`{"ownerId":"`+wsID+`","name":"human-hook","url":"https://example.com/hook","enabled":false,"eventFilter":["deploy_ended"]}`, nil)
	if humanRec.Code != http.StatusCreated {
		t.Fatalf("human REST create = %d %s", humanRec.Code, humanRec.Body.String())
	}
	coretest.AssertNoIdentityLeak(t, "REST create (session)", json.RawMessage(humanRec.Body.Bytes()), adminSub, keyUUID, adminOwn)
	humanID := decodeObject(t, humanRec)["id"].(string)
	if got := gqlCreatedBy(humanCtx, humanID); got != adminUsr {
		t.Fatalf("human REST createdBy = %q, want %q", got, adminUsr)
	}

	// 1. MCP create_webhook_endpoint with API key.
	mcpClient := webhookMCPClient(t, keyCtx, svc)
	mcpRes, err := mcpClient.CallTool(keyCtx, &mcp.CallToolParams{
		Name: "create_webhook_endpoint",
		Arguments: map[string]any{
			"name": "mcp-key-hook", "url": "https://example.com/hook",
			"eventTypes": []string{TypeDeployEnded}, "enabled": false,
		},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP create_webhook_endpoint: err=%v res=%+v", err, mcpRes)
	}
	rawMCP, _ := json.Marshal(mcpRes.StructuredContent)
	coretest.AssertNoIdentityLeak(t, "MCP create_webhook_endpoint", json.RawMessage(rawMCP), adminSub, keyUUID, adminOwn)
	var mcpWire endpointWire
	if err := json.Unmarshal(rawMCP, &mcpWire); err != nil {
		t.Fatal(err)
	}

	// 2. REST POST /v1/webhooks with API key.
	restRec := webhookRESTAs(t, keyCtx, svc, http.MethodPost, "/v1/webhooks",
		`{"ownerId":"`+wsID+`","name":"rest-key-hook","url":"https://example.com/hook","enabled":false,"eventFilter":["deploy_ended"]}`, nil)
	if restRec.Code != http.StatusCreated {
		t.Fatalf("API-key REST create = %d %s", restRec.Code, restRec.Body.String())
	}
	coretest.AssertNoIdentityLeak(t, "REST create (key)", json.RawMessage(restRec.Body.Bytes()), adminSub, keyUUID, adminOwn)
	restID := decodeObject(t, restRec)["id"].(string)

	// 3. GraphQL createWebhookEndpoint with API key.
	gqlCreate := graphql.Do(graphql.Params{
		Schema: schema, Context: keyCtx,
		RequestString: `mutation { createWebhookEndpoint(ownerId: "` + wsID + `", name: "gql-key-hook", url: "https://example.com/hook", eventTypes: ["deploy_ended"], enabled: false) { id createdBy } }`,
	})
	if len(gqlCreate.Errors) > 0 {
		t.Fatalf("API-key GraphQL createWebhookEndpoint: %v", gqlCreate.Errors)
	}
	coretest.AssertNoIdentityLeak(t, "GraphQL createWebhookEndpoint", gqlCreate.Data, adminSub, keyUUID, adminOwn)
	gqlCreated := gqlCreate.Data.(map[string]any)["createWebhookEndpoint"].(map[string]any)
	gqlID := gqlCreated["id"].(string)
	if got := gqlCreated["createdBy"].(string); got != adminUsr {
		t.Fatalf("GraphQL createWebhookEndpoint.createdBy = %q, want %q", got, adminUsr)
	}

	for surface, id := range map[string]string{"MCP": mcpWire.ID, "REST": restID, "GraphQL": gqlID} {
		row := st.rows[id]
		if row.CreatedBy != adminSub {
			t.Errorf("%s stored created_by = %q, want human creator %q", surface, row.CreatedBy, adminSub)
		}
		if got := gqlCreatedBy(keyCtx, id); got != adminUsr {
			t.Errorf("%s GraphQL webhookEndpoint.createdBy = %q, want %q", surface, got, adminUsr)
		}
	}

	// Audit rows must continue recording the actual calling key identity from ctx.
	rows := sink.allowed("webhooks.Create")
	if len(rows) != 4 {
		t.Fatalf("allowed webhooks.Create audit rows = %d, want 4", len(rows))
	}
	if rows[0].Caller != adminSub {
		t.Errorf("human create audit caller = %q, want %q", rows[0].Caller, adminSub)
	}
	for i := 1; i < len(rows); i++ {
		if rows[i].Caller != keyUUID {
			t.Errorf("API-key create audit[%d] caller = %q, want key %q", i, rows[i].Caller, keyUUID)
		}
	}

	// 4. Key-registry outage after Authorize + AuthorizeExportClass must fail
	// closed with ErrAuthzUnavailable rather than persisting the Hydra UUID.
	creators.calls = 0
	creators.failAfter = 2 // 1: keyCeiling in Authorize, 2: AuthorizeExportClass, 3: actorSubject
	creators.failErr = errors.New("hydra unavailable")
	if _, err := svc.Create(keyCtx, CreateRequest{
		OwnerID: wsID, Name: "outage-hook", URL: "https://example.com/hook", EventTypes: []string{TypeDeployEnded}, Enabled: false,
	}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("Create on key-registry outage => %v, want ErrAuthzUnavailable", err)
	}
	if len(st.rows) != 4 {
		t.Fatalf("outage Create wrote a row: have %d rows, want 4", len(st.rows))
	}
}

// TestAPIKeyWebhookResendAttributesHumanCreator (w34-routine/095): manual
// resends triggered by an attributed Admin API key attribute requested_by to
// the human creator (for account-cleanup anonymization), keep the calling API
// key in audit_events, and fail closed on key-registry lookup errors.
func TestAPIKeyWebhookResendAttributesHumanCreator(t *testing.T) {
	const (
		adminSub = "11111111-1111-4111-8111-111111111111"
		keyUUID  = "33333333-3333-4333-8333-333333333333"
		wsID     = "tea-default"
	)
	st := newFakeEndpointStore()
	sink := &auditSink{}
	creators := &failingAfterKeyCreators{creators: map[string]string{keyUUID: adminSub}}
	svc := &Service{
		Base: &core.Base{
			Namespace:   "default",
			Workspace:   coretest.Workspaces{wsID},
			Authz:       adminsChecker{adminSub: true, keyUUID: true},
			KeyCreators: creators,
			Audit:       sink,
		},
		Store: st,
	}
	keyCtx := core.WithIdentity(context.Background(), core.Identity{
		Subject: keyUUID, ClientID: keyUUID, Method: core.MethodOAuth2,
	})
	ep, err := svc.Create(keyCtx, CreateRequest{
		OwnerID: wsID, Name: "resend-hook", URL: "https://example.com/hook", EventTypes: []string{TypeDeployEnded}, Enabled: true,
	})
	if err != nil {
		t.Fatalf("seed create: %v", err)
	}
	sentAt := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	st.deliveries[ep.ID] = []store.WebhookAttempt{{
		ID: "whd-src-1", NotificationID: "whd-src-1", EndpointID: ep.ID,
		EventID: "evt-1", EventType: TypeDeployEnded, Status: DeliveryFailed,
		AttemptNumber: 1, SentAt: &sentAt, Origin: store.WebhookAttemptAutomatic,
	}}

	if _, err := svc.Resend(keyCtx, wsID, ep.ID, "whd-src-1", "apikey-resend-0001"); err != nil {
		t.Fatalf("Resend with API key: %v", err)
	}
	manual := st.deliveries[ep.ID][len(st.deliveries[ep.ID])-1]
	if manual.RequestedBy != adminSub {
		t.Fatalf("manual resend requested_by = %q, want human creator %q", manual.RequestedBy, adminSub)
	}
	resendAudit := sink.allowed("webhooks.Resend")
	if len(resendAudit) != 1 || resendAudit[0].Caller != keyUUID {
		t.Fatalf("resend audit = %+v, want caller %q", resendAudit, keyUUID)
	}

	// Outage on actorSubject fails closed before queueing a resend.
	creators.calls = 0
	creators.failAfter = 1 // 1: keyCeiling in AuthorizeTarget, 2: actorSubject
	creators.failErr = errors.New("hydra unavailable")
	if _, err := svc.Resend(keyCtx, wsID, ep.ID, "whd-src-1", "apikey-resend-0002"); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("Resend on key-registry outage => %v, want ErrAuthzUnavailable", err)
	}
	if len(st.deliveries[ep.ID]) != 2 {
		t.Fatalf("outage Resend queued an attempt: have %d attempts, want 2", len(st.deliveries[ep.ID]))
	}
}

// TestAPIKeyWebhookFailureAndAutoDisableNotices (w34-routine/095): proves the
// full Create -> Worker delivery failure -> 3rd-failure warning + auto-disable
// email chain for an API-key-created webhook, including key revocation while
// the human remains an Admin and round-14 #6 suppression after human demotion.
func TestAPIKeyWebhookFailureAndAutoDisableNotices(t *testing.T) {
	const (
		adminSub = "11111111-1111-4111-8111-111111111111"
		keyUUID  = "33333333-3333-4333-8333-333333333333"
		wsID     = "tea-a"
	)

	failingDest := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(failingDest.Close)

	createAPIKeyWebhook := func(t *testing.T) store.WebhookEndpoint {
		t.Helper()
		epStore := newFakeEndpointStore()
		svc := &Service{
			Base: &core.Base{
				Namespace:   "default",
				Workspace:   coretest.Workspaces{wsID},
				Authz:       adminsChecker{adminSub: true, keyUUID: true},
				KeyCreators: coretest.KeyCreators{keyUUID: adminSub},
			},
			Store:     epStore,
			checkHost: admitAnyHost,
		}
		keyCtx := core.WithIdentity(context.Background(), core.Identity{
			Subject: keyUUID, ClientID: keyUUID, Method: core.MethodOAuth2,
		})
		created, err := svc.Create(keyCtx, CreateRequest{
			OwnerID: wsID, Name: "api-key-hook", URL: failingDest.URL, EventTypes: []string{TypeDeployStarted}, Enabled: true,
		})
		if err != nil {
			t.Fatalf("Create with API key: %v", err)
		}
		return epStore.rows[created.ID]
	}

	driveFailures := func(t *testing.T, ep store.WebhookEndpoint, nonAdmins map[string]bool) (*fakeWorkerStore, *fakeMailer) {
		t.Helper()
		wst := newFakeWorkerStore()
		wst.nonAdmins = nonAdmins
		wst.endpoints = []store.WebhookEndpoint{ep}
		now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
		wst.queue["whd-1"] = &store.WebhookDelivery{
			ID: "whd-1", EndpointID: ep.ID, EventID: "evt-1", EventType: TypeDeployStarted,
			Payload: `{}`, NextAttemptAt: now.Add(-time.Second),
		}
		wst.queueOrder = []string{"whd-1"}
		mailer := &fakeMailer{}
		// Note: KeyCreators is intentionally nil here — once Create records the
		// human subject, revoking the API key cannot silence notices while the
		// human remains a workspace Admin.
		w := &Worker{
			Store:   wst,
			Mailer:  mailer,
			Emails:  fakeEmails{adminSub: "admin@example.com"},
			Backoff: []time.Duration{time.Second, time.Second, time.Second},
			Clock:   func() time.Time { return now },
			Client:  failingDest.Client(),
		}
		ctx := context.Background()
		for i := range 4 {
			if err := w.send(ctx); err != nil {
				t.Fatalf("send %d: %v", i, err)
			}
			now = now.Add(2 * time.Second)
		}
		return wst, mailer
	}

	t.Run("active human admin receives 3rd-failure warning and auto-disable even after key revocation", func(t *testing.T) {
		ep := createAPIKeyWebhook(t)
		// Mirror Postgres SubjectIsWorkspaceAdmin (`AND kind = 'user'`): the
		// API key UUID is NEVER a user admin.
		wst, mailer := driveFailures(t, ep, map[string]bool{keyUUID: true})
		if got := mailer.count(); got != 2 {
			t.Fatalf("emails = %d (%v), want 2 (3rd-failure warning + final auto-disable)", got, mailer.sends)
		}
		if !strings.HasPrefix(mailer.sends[0], "admin@example.com: ") || !strings.Contains(mailer.sends[0], "failing to deliver") {
			t.Errorf("first email = %q, want 3rd-failure warning to admin@example.com", mailer.sends[0])
		}
		if !strings.HasPrefix(mailer.sends[1], "admin@example.com: ") || !strings.Contains(mailer.sends[1], "was disabled") {
			t.Errorf("second email = %q, want auto-disable notice to admin@example.com", mailer.sends[1])
		}
		if wst.disabled[ep.ID] == "" {
			t.Error("endpoint was not auto-disabled after retry exhaustion")
		}
	})

	t.Run("demoted or removed human creator receives neither notice (round-14 #6)", func(t *testing.T) {
		ep := createAPIKeyWebhook(t)
		_, mailer := driveFailures(t, ep, map[string]bool{keyUUID: true, adminSub: true})
		if got := mailer.count(); got != 0 {
			t.Fatalf("emails = %d (%v), want 0 after human creator demotion/removal", got, mailer.sends)
		}
	})
}

// TestLegacyAPIKeyWebhookCreatedByWorkerFallback (w34-routine/095): legacy
// webhook_endpoints rows created before this fix still hold a live API key's
// Hydra UUID in created_by. Worker.notifyFailure resolves live keys through
// KeyCreators and re-verifies SubjectIsWorkspaceAdmin on the human creator,
// failing closed on key-registry errors, revoked keys, or demoted creators.
func TestLegacyAPIKeyWebhookCreatedByWorkerFallback(t *testing.T) {
	const (
		adminSub = "11111111-1111-4111-8111-111111111111"
		keyUUID  = "33333333-3333-4333-8333-333333333333"
		wsID     = "tea-a"
	)

	failingDest := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(failingDest.Close)

	runLegacy := func(t *testing.T, nonAdmins map[string]bool, kc core.KeyCreatorResolver) (*fakeWorkerStore, *fakeMailer) {
		t.Helper()
		wst := newFakeWorkerStore()
		wst.nonAdmins = nonAdmins
		secret, _ := NewSecret()
		ep := endpoint("whk-legacy", wsID, failingDest.URL, secret, TypeDeployStarted)
		ep.CreatedBy = keyUUID
		wst.endpoints = []store.WebhookEndpoint{ep}
		now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
		wst.queue["whd-1"] = &store.WebhookDelivery{
			ID: "whd-1", EndpointID: ep.ID, EventID: "evt-1", EventType: TypeDeployStarted,
			Payload: `{}`, NextAttemptAt: now.Add(-time.Second),
		}
		wst.queueOrder = []string{"whd-1"}
		mailer := &fakeMailer{}
		w := &Worker{
			Store:       wst,
			Mailer:      mailer,
			Emails:      fakeEmails{adminSub: "admin@example.com"},
			KeyCreators: kc,
			Backoff:     []time.Duration{time.Second, time.Second, time.Second},
			Clock:       func() time.Time { return now },
			Client:      failingDest.Client(),
		}
		ctx := context.Background()
		for i := range 4 {
			if err := w.send(ctx); err != nil {
				t.Fatalf("send %d: %v", i, err)
			}
			now = now.Add(2 * time.Second)
		}
		return wst, mailer
	}

	t.Run("live legacy key whose creator is still admin receives both notices", func(t *testing.T) {
		_, mailer := runLegacy(t, map[string]bool{keyUUID: true}, coretest.KeyCreators{keyUUID: adminSub})
		if got := mailer.count(); got != 2 {
			t.Fatalf("emails = %d (%v), want 2", got, mailer.sends)
		}
	})

	t.Run("live legacy key whose creator was demoted receives neither notice", func(t *testing.T) {
		_, mailer := runLegacy(t, map[string]bool{keyUUID: true, adminSub: true}, coretest.KeyCreators{keyUUID: adminSub})
		if got := mailer.count(); got != 0 {
			t.Fatalf("emails = %d (%v), want 0", got, mailer.sends)
		}
	})

	t.Run("key-registry outage fails closed without consuming suppression claim", func(t *testing.T) {
		kc := &failingAfterKeyCreators{failAfter: 0, failErr: errors.New("hydra down")}
		wst, mailer := runLegacy(t, map[string]bool{keyUUID: true}, kc)
		if got := mailer.count(); got != 0 {
			t.Fatalf("emails = %d (%v), want 0 on lookup failure", got, mailer.sends)
		}
		if _, claimed := wst.notifiedAt["whk-legacy"]; claimed {
			t.Error("failed lookup must not consume the failure-notice suppression claim")
		}
	})

	t.Run("revoked legacy key fails closed", func(t *testing.T) {
		_, mailer := runLegacy(t, map[string]bool{keyUUID: true}, coretest.KeyCreators{})
		if got := mailer.count(); got != 0 {
			t.Fatalf("emails = %d (%v), want 0 for revoked legacy key", got, mailer.sends)
		}
	})
}
