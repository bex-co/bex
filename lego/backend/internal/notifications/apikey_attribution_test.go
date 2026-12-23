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

package notifications

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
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
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type failingKeyCreators struct{ err error }

func (f failingKeyCreators) APIKeyCreator(context.Context, string) (string, bool, error) {
	return "", false, f.err
}

type trackingRoutingStore struct {
	*fakeStore
	deviceWorkspaceSubjects []string
	inboxWorkspaceSubjects  []string
}

func (s *trackingRoutingStore) DevicePushSubscriptionWorkspaces(ctx context.Context, subject, deviceID string) ([]string, error) {
	s.deviceWorkspaceSubjects = append(s.deviceWorkspaceSubjects, subject)
	return s.fakeStore.DevicePushSubscriptionWorkspaces(ctx, subject, deviceID)
}

func (s *trackingRoutingStore) PushNotificationWorkspaces(ctx context.Context, subject, eventID string) ([]string, error) {
	s.inboxWorkspaceSubjects = append(s.inboxWorkspaceSubjects, subject)
	return s.fakeStore.PushNotificationWorkspaces(ctx, subject, eventID)
}

func apiKeyCtx(clientID string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: clientID, ClientID: clientID, Method: core.MethodOAuth2,
	})
}

func humanSessionCtx(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: subject, Method: core.MethodSession, Human: true,
	})
}

func codedErrorCode(err error) string {
	var coded *core.CodedError
	if errors.As(err, &coded) {
		return coded.Code
	}
	return ""
}

func assertForbiddenCode(t *testing.T, label string, err error, wantCode string) {
	t.Helper()
	if !errors.Is(err, core.ErrForbidden) || codedErrorCode(err) != wantCode {
		t.Fatalf("%s: err = %v (code %q), want ErrForbidden with code %q", label, err, codedErrorCode(err), wantCode)
	}
}

func TestAPIKeyDeployNotificationSettingsAttributionAcrossSurfaces(t *testing.T) {
	st := newFakeStore()
	svc := newTestService(st, fakeWorkspace{
		"alice":     "tea-a",
		"key-alice": "tea-a",
	}, nil, nil)
	svc.KeyCreators = coretest.KeyCreators{"key-alice": "alice"}

	aliceCtx := humanSessionCtx("alice")
	keyCtx := apiKeyCtx("key-alice")

	// Human member sets non-default deploy-notification preferences.
	initial := SettingsView{DeployStarted: false, DeploySucceeded: false, DeployFailed: false}
	if got, err := svc.UpdateSettings(aliceCtx, "", initial.DeployStarted, initial.DeploySucceeded, initial.DeployFailed); err != nil || got != initial {
		t.Fatalf("human UpdateSettings = %+v, %v; want %+v", got, err, initial)
	}

	// Attributed API key reads back the creator's exact non-default values via Service, REST, GraphQL, and MCP.
	if got, err := svc.GetSettings(keyCtx, ""); err != nil || got != initial {
		t.Fatalf("API key Service GetSettings = %+v, %v; want %+v", got, err, initial)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	getRec := httptest.NewRecorder()
	mux.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/v1/notification-settings", nil).WithContext(keyCtx))
	var restGot SettingsView
	if getRec.Code != http.StatusOK || json.Unmarshal(getRec.Body.Bytes(), &restGot) != nil || restGot != initial {
		t.Fatalf("API key REST GET = %d %s, want %+v", getRec.Code, getRec.Body, initial)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("GraphQL schema: %v", err)
	}
	gqlGet := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       keyCtx,
		RequestString: `{ notificationSettings { deployStarted deploySucceeded deployFailed } }`,
	})
	if len(gqlGet.Errors) > 0 {
		t.Fatalf("API key GraphQL query errors: %v", gqlGet.Errors)
	}
	rawGQL, _ := json.Marshal(gqlGet.Data)
	var gqlGetResp struct {
		Settings SettingsView `json:"notificationSettings"`
	}
	if err := json.Unmarshal(rawGQL, &gqlGetResp); err != nil || gqlGetResp.Settings != initial {
		t.Fatalf("API key GraphQL query = %s, want %+v", rawGQL, initial)
	}

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(keyCtx, serverT, nil); err != nil {
		t.Fatalf("MCP server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(keyCtx, clientT, nil)
	if err != nil {
		t.Fatalf("MCP client connect: %v", err)
	}
	defer cs.Close()

	mcpGet, err := cs.CallTool(keyCtx, &mcp.CallToolParams{Name: "get_notification_settings", Arguments: map[string]any{}})
	if err != nil || mcpGet.IsError {
		t.Fatalf("API key MCP get_notification_settings: err=%v result=%+v", err, mcpGet)
	}
	rawMCP, _ := json.Marshal(mcpGet.StructuredContent)
	var mcpGot SettingsView
	if err := json.Unmarshal(rawMCP, &mcpGot); err != nil || mcpGot != initial {
		t.Fatalf("API key MCP get = %s, want %+v", rawMCP, initial)
	}

	// Partial REST PATCH via attributed API key preserves creator's existing fields instead of overwriting with defaults.
	patchRec := httptest.NewRecorder()
	mux.ServeHTTP(patchRec, httptest.NewRequest(http.MethodPatch, "/v1/notification-settings", strings.NewReader(`{"deployFailed":true}`)).WithContext(keyCtx))
	wantAfterPatch := SettingsView{DeployStarted: false, DeploySucceeded: false, DeployFailed: true}
	var restPatched SettingsView
	if patchRec.Code != http.StatusOK || json.Unmarshal(patchRec.Body.Bytes(), &restPatched) != nil || restPatched != wantAfterPatch {
		t.Fatalf("API key REST PATCH = %d %s, want %+v", patchRec.Code, patchRec.Body, wantAfterPatch)
	}

	// GraphQL mutation via attributed API key updates creator's row.
	gqlMut := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       keyCtx,
		RequestString: `mutation { updateNotificationSettings(deployStarted: false, deploySucceeded: false, deployFailed: false) { deployStarted deploySucceeded deployFailed } }`,
	})
	if len(gqlMut.Errors) > 0 {
		t.Fatalf("API key GraphQL mutation errors: %v", gqlMut.Errors)
	}

	// MCP update_notification_settings via attributed API key updates creator's row.
	wantFinal := SettingsView{DeployStarted: false, DeploySucceeded: false, DeployFailed: true}
	mcpUpdate, err := cs.CallTool(keyCtx, &mcp.CallToolParams{
		Name: "update_notification_settings",
		Arguments: map[string]any{
			"deployStarted": wantFinal.DeployStarted, "deploySucceeded": wantFinal.DeploySucceeded, "deployFailed": wantFinal.DeployFailed,
		},
	})
	if err != nil || mcpUpdate.IsError {
		t.Fatalf("API key MCP update_notification_settings: err=%v result=%+v", err, mcpUpdate)
	}

	// Human creator reads the updated values, and zero orphan row exists for key-alice.
	if got, err := svc.GetSettings(aliceCtx, ""); err != nil || got != wantFinal {
		t.Fatalf("human GetSettings after API-key updates = %+v, %v; want %+v", got, err, wantFinal)
	}
	if _, orphan := st.rows[[2]string{"tea-a", "key-alice"}]; orphan {
		t.Fatalf("API key wrote an orphan notification_settings row under its client UUID: %+v", st.rows)
	}
	if len(st.rows) != 1 {
		t.Fatalf("notification_settings row count = %d, want 1 (alice only): %+v", len(st.rows), st.rows)
	}

	// Delegated human OAuth token keeps acting on its own subject without consulting KeyCreators.
	svc.KeyCreators = failingKeyCreators{err: errors.New("must not be asked for human token")}
	delegatedCtx := core.WithIdentity(context.Background(), core.Identity{
		Subject: "alice", ClientID: "third-party", Method: core.MethodOAuth2, Human: true,
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	})
	if got, err := svc.GetSettings(delegatedCtx, ""); err != nil || got != wantFinal {
		t.Fatalf("delegated human OAuth GetSettings = %+v, %v; want %+v", got, err, wantFinal)
	}
}

func TestAPIKeyDeployNotificationSettingsRefusesUnattributedAndOutage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		keys     core.KeyCreatorResolver
		clientID string
		wantErr  error
		wantCode string
	}{
		{
			name:     "unattributed legacy API key",
			keys:     coretest.KeyCreators{"key-legacy": ""},
			clientID: "key-legacy",
			wantErr:  core.ErrForbidden,
			wantCode: "NOTIFICATION_SETTINGS_PERSON_REQUIRED",
		},
		{
			name:     "operator-provisioned machine client",
			keys:     coretest.KeyCreators{"key-other": "alice"},
			clientID: "machine-client",
			wantErr:  core.ErrForbidden,
			wantCode: "NOTIFICATION_SETTINGS_PERSON_REQUIRED",
		},
		{
			name:     "API key without KeyCreators wired",
			keys:     nil,
			clientID: "key-unwired",
			wantErr:  core.ErrForbidden,
			wantCode: "NOTIFICATION_SETTINGS_PERSON_REQUIRED",
		},
		{
			name:     "key-registry outage fails closed",
			keys:     failingKeyCreators{err: errors.New("hydra unavailable")},
			clientID: "key-alice",
			wantErr:  core.ErrAuthzUnavailable,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newFakeStore()
			svc := newTestService(st, fakeWorkspace{tc.clientID: "tea-a"}, nil, nil)
			svc.KeyCreators = tc.keys
			ctx := apiKeyCtx(tc.clientID)

			_, getErr := svc.GetSettings(ctx, "")
			_, updErr := svc.UpdateSettings(ctx, "", true, false, false)
			for label, err := range map[string]error{"GetSettings": getErr, "UpdateSettings": updErr} {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("%s err = %v, want %v", label, err, tc.wantErr)
				}
				if tc.wantCode != "" && codedErrorCode(err) != tc.wantCode {
					t.Fatalf("%s code = %q, want %q", label, codedErrorCode(err), tc.wantCode)
				}
			}

			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			wantStatus := http.StatusForbidden
			if errors.Is(tc.wantErr, core.ErrAuthzUnavailable) {
				wantStatus = http.StatusServiceUnavailable
			}
			for _, req := range []*http.Request{
				httptest.NewRequest(http.MethodGet, "/v1/notification-settings", nil).WithContext(ctx),
				httptest.NewRequest(http.MethodPatch, "/v1/notification-settings", strings.NewReader(`{}`)).WithContext(ctx),
				httptest.NewRequest(http.MethodPatch, "/v1/notification-settings", strings.NewReader(`{"deployStarted":true}`)).WithContext(ctx),
			} {
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				if rec.Code != wantStatus {
					t.Fatalf("%s %s status = %d %s, want %d", req.Method, req.URL.Path, rec.Code, rec.Body, wantStatus)
				}
			}

			if len(st.rows) != 0 {
				t.Fatalf("refused caller wrote orphan notification_settings rows: %+v", st.rows)
			}
		})
	}
}

func TestAPIKeyRefusedOnPushSettingsSubscriptionsAndInbox(t *testing.T) {
	baseStore := newFakeStore()
	st := &trackingRoutingStore{fakeStore: baseStore}
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	eventID := ids.Derive(ids.Event, "alice-unread")
	st.push[[2]string{"tea-a", "alice"}] = []store.PushNotification{{
		TenantID: "tea-a", Subject: "alice", SourceEventKey: "evt-1", EventID: eventID,
		EventType: string(DeliveryEventDeployFailed), Title: "Deploy failed", Body: "Check logs",
		Urgency: string(DeliveryUrgencyCritical), ResourceKind: "service", ResourceID: testPushServiceID,
		DeepLink: "bex://services/" + testPushServiceID, OccurredAt: now, DeliverAt: now, CreatedAt: now,
	}}
	svc := newTestService(st, fakeWorkspace{
		"alice":      "tea-a",
		"key-alice":  "tea-a",
		"key-legacy": "tea-a",
	}, nil, nil)
	svc.Clock = func() time.Time { return now }
	svc.KeyCreators = coretest.KeyCreators{"key-alice": "alice", "key-legacy": ""}

	// Seed a human push policy, device subscription, and web-push subscription for alice.
	aliceCtx := humanSessionCtx("alice")
	alicePolicy := clonePushSettings(defaultPushSettings)
	alicePolicy.Enabled = false
	if _, err := svc.UpdatePushSettings(aliceCtx, alicePolicy); err != nil {
		t.Fatalf("seed alice push policy: %v", err)
	}
	if _, err := svc.RegisterDeviceSubscription(aliceCtx, RegisterDeviceInput{
		DeviceID: "phone-1", SessionID: "sess-1", Provider: "expo", Platform: "ios", Token: "ExponentPushToken[alice-tok]",
	}); err != nil {
		t.Fatalf("seed alice device: %v", err)
	}
	ua, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p256dh := base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes())
	auth := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 16))
	webPushIn := RegisterWebPushInput{
		BrowserID: "browser-1", Endpoint: "https://fcm.googleapis.com/fcm/send/tok-1", P256dh: p256dh, Auth: auth,
	}
	if _, err := svc.RegisterWebPushSubscription(aliceCtx, webPushIn); err != nil {
		t.Fatalf("seed alice webpush: %v", err)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("GraphQL schema: %v", err)
	}

	for _, keyID := range []string{"key-alice", "key-legacy"} {
		t.Run(keyID, func(t *testing.T) {
			ctx := apiKeyCtx(keyID)

			_, err := svc.GetPushSettings(ctx)
			assertForbiddenCode(t, "GetPushSettings", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.UpdatePushSettings(ctx, clonePushSettings(defaultPushSettings))
			assertForbiddenCode(t, "UpdatePushSettings", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.RegisterDeviceSubscription(ctx, RegisterDeviceInput{
				DeviceID: "phone-key", SessionID: "sess-key", Provider: "expo", Platform: "ios", Token: "ExponentPushToken[key-tok]",
			})
			assertForbiddenCode(t, "RegisterDeviceSubscription", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.ListDeviceSubscriptions(ctx)
			assertForbiddenCode(t, "ListDeviceSubscriptions", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.UnregisterDeviceSubscription(ctx, "phone-1")
			assertForbiddenCode(t, "UnregisterDeviceSubscription", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.RevokeDeviceSession(ctx, "phone-1", "session-1")
			assertForbiddenCode(t, "RevokeDeviceSession", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.RevokeDeviceSubscriptions(ctx)
			assertForbiddenCode(t, "RevokeDeviceSubscriptions", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.RegisterWebPushSubscription(ctx, webPushIn)
			assertForbiddenCode(t, "RegisterWebPushSubscription", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.ListWebPushSubscriptions(ctx)
			assertForbiddenCode(t, "ListWebPushSubscriptions", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.UnregisterWebPushSubscription(ctx, "browser-1")
			assertForbiddenCode(t, "UnregisterWebPushSubscription", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.ListNotificationInbox(ctx, 10)
			assertForbiddenCode(t, "ListNotificationInbox", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.ListNotificationInbox(ctx, 0)
			assertForbiddenCode(t, "ListNotificationInbox(limit=0)", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.UnreadPushNotificationCount(ctx)
			assertForbiddenCode(t, "UnreadPushNotificationCount", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.MarkPushNotificationRead(ctx, eventID)
			assertForbiddenCode(t, "MarkPushNotificationRead", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			_, err = svc.MarkPushNotificationRead(ctx, "evt-not-canonical")
			assertForbiddenCode(t, "MarkPushNotificationRead(invalid)", err, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")

			// REST endpoints return 403 PUSH_NOTIFICATIONS_PERSON_REQUIRED.
			for _, req := range []*http.Request{
				httptest.NewRequest(http.MethodGet, "/v1/notification-settings/push", nil).WithContext(ctx),
				httptest.NewRequest(http.MethodGet, "/v1/notification-device-subscriptions", nil).WithContext(ctx),
				httptest.NewRequest(http.MethodDelete, "/v1/notification-device-subscriptions/phone-1", nil).WithContext(ctx),
				httptest.NewRequest(http.MethodGet, "/v1/notification-webpush-subscriptions", nil).WithContext(ctx),
				httptest.NewRequest(http.MethodGet, "/v1/notifications", nil).WithContext(ctx),
				httptest.NewRequest(http.MethodPost, "/v1/notifications/"+eventID+"/read", nil).WithContext(ctx),
			} {
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "PUSH_NOTIFICATIONS_PERSON_REQUIRED") {
					t.Fatalf("REST %s %s = %d %s, want 403 PUSH_NOTIFICATIONS_PERSON_REQUIRED", req.Method, req.URL.Path, rec.Code, rec.Body)
				}
			}

			// GraphQL endpoints return PUSH_NOTIFICATIONS_PERSON_REQUIRED.
			for _, q := range []string{
				`{ pushNotificationSettings { enabled } }`,
				`{ notificationDeviceSubscriptions { deviceId } }`,
				`{ notificationWebPushSubscriptions { browserId } }`,
				`{ notificationInbox(limit: 10) { id } }`,
				`{ unreadPushNotificationCount }`,
				`mutation { markPushNotificationRead(id: "` + eventID + `") }`,
			} {
				res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
				if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Error(), "signed-in person") {
					t.Fatalf("GraphQL %s = errors %v, want PUSH_NOTIFICATIONS_PERSON_REQUIRED", q, res.Errors)
				}
			}
		})
	}

	// Routing reads never queried with any API key's client UUID.
	if len(st.deviceWorkspaceSubjects) != 0 || len(st.inboxWorkspaceSubjects) != 0 {
		t.Fatalf("routing reads queried under API key subjects: device=%v inbox=%v", st.deviceWorkspaceSubjects, st.inboxWorkspaceSubjects)
	}
	// Alice's push settings, device, webpush subscription, and unread inbox item remain untouched; zero rows under any key UUID.
	if len(st.rows) != 1 || len(st.devices) != 1 || len(st.browsers) != 1 {
		t.Fatalf("unexpected rows written by API keys: rows=%d devices=%d browsers=%d", len(st.rows), len(st.devices), len(st.browsers))
	}
	if unread, err := svc.UnreadPushNotificationCount(aliceCtx); err != nil || unread != 1 {
		t.Fatalf("alice unread count = %d, %v; want 1", unread, err)
	}
}
