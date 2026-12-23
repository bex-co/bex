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
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/notifications"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// TestAPIKeyNotificationSettingsAttributionE2E (w34-routine/045) exercises
// personal notification settings and push endpoints against real Postgres and
// real OpenFGA across REST, GraphQL, and MCP:
//
//   - An attributed API key (scoped with workspaces:read_write or All) reads
//     and updates its human creator's real (tenant_id, creator_subject) row,
//     so both the human's next read and ListNotifyRecipients /
//     ListAlertEmailRecipientsFor observe the updated preferences with zero
//     orphan rows under the key's client UUID.
//   - An attributed API key bound to one workspace cannot read or update its
//     creator's settings in another workspace.
//   - An unattributed machine credential without a human creator is refused
//     with NOTIFICATION_SETTINGS_PERSON_REQUIRED and writes zero orphan rows.
//   - An All-permissions API key is refused on push settings, device/web-push
//     subscriptions, and push inbox with PUSH_NOTIFICATIONS_PERSON_REQUIRED,
//     and registering a device with core.ErrAPIKeyRefused, and leaves zero
//     rows under its client UUID.
//   - Defense in depth: ListActivePushSubscriptions ignores any machine row
//     (kind = 'machine') in device_push_subscriptions.
func TestAPIKeyNotificationSettingsAttributionE2E(t *testing.T) {
	run := uniqueRunSuffix()
	keys := &creatorKeys{run: run, keys: map[string]apikeys.APIKey{}}

	e := newOrgE2E(t, func(base *core.Base, deps *Deps) {
		base.KeyCreators = keys
		base.KeyGrants = base.Workspace.(core.KeyGrantResolver)
		deps.APIKeys = keys
		deps.KeyBinder = base.Workspace.(apikeys.KeyBinder)
		deps.NotificationsStore = deps.WorkspaceStore.(*store.PGStore)
	})
	ctx := context.Background()
	mux := e.srv.restHandler()
	gatedREST := e.srv.withScopeClassREST(mux, mux)

	alice := e.person("alice")
	bob := e.person("bob")

	acme, err := e.st.CreateWorkspace(ctx, "notif-key-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), acme.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, acme.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	if err := e.st.AddMember(ctx, bob.Subject, acme.ID, "developer"); err != nil {
		t.Fatal(err)
	}
	if err := e.fga.(members.RoleGranter).GrantWorkspaceRole(ctx, acme.ID, "user:"+bob.Subject, "developer"); err != nil {
		t.Fatal(err)
	}

	otherWS, err := e.st.CreateWorkspace(ctx, "notif-other-"+e.stamp, store.PlanHobby, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), otherWS.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, otherWS.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}

	restCall := func(id core.Identity, method, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		var req *http.Request
		if body == "" {
			req = httptest.NewRequest(method, target, nil)
		} else {
			req = httptest.NewRequest(method, target, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		gatedREST.ServeHTTP(rec, req.WithContext(core.WithIdentity(ctx, id)))
		return rec
	}

	mintKey := func(creator core.Identity, body string) core.Identity {
		t.Helper()
		rec := restCall(creator, http.MethodPost, "/v1/api-keys", body)
		var key apikeys.APIKey
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &key) != nil {
			t.Fatalf("mint key: %d %s", rec.Code, rec.Body)
		}
		return core.Identity{Subject: key.ID, ClientID: key.ID, Method: core.MethodOAuth2}
	}

	// Mint a scoped key with workspaces:read_write (grants workspace.notifications.view/manage)
	// and an All-permissions key, both created by alice in acme.
	scopedKey := mintKey(alice, fmt.Sprintf(`{"name":"notif-scoped","ownerId":%q,"permissions":{"grants":[{"permission":"workspaces","level":"read_write"}]}}`, acme.ID))
	allKey := mintKey(alice, fmt.Sprintf(`{"name":"notif-all","ownerId":%q}`, acme.ID))

	// Bind an unattributed legacy API key (no creator recorded) directly to acme.
	legacyID := "legacy-notif-" + run
	keys.mu.Lock()
	keys.keys[legacyID] = apikeys.APIKey{ID: legacyID, Name: "legacy", CreatedBy: ""}
	keys.mu.Unlock()
	if err := e.tenants.BindKey(ctx, legacyID, acme.ID, ""); err != nil {
		t.Fatalf("BindKey legacy: %v", err)
	}
	legacyKey := core.Identity{Subject: legacyID, ClientID: legacyID, Method: core.MethodOAuth2}

	// 1. Human member sets non-default preferences in acme.
	initial := notifications.SettingsView{DeployStarted: false, DeploySucceeded: false, DeployFailed: false}
	rec := restCall(alice, http.MethodPatch, "/v1/notification-settings?ownerId="+acme.ID,
		`{"deployStarted":false,"deploySucceeded":false,"deployFailed":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("human PATCH = %d %s", rec.Code, rec.Body)
	}

	// 2. Scoped API key reads back alice's non-default values across REST, GraphQL, and MCP.
	restGet := restCall(scopedKey, http.MethodGet, "/v1/notification-settings?ownerId="+acme.ID, "")
	var gotREST notifications.SettingsView
	if restGet.Code != http.StatusOK || json.Unmarshal(restGet.Body.Bytes(), &gotREST) != nil || gotREST != initial {
		t.Fatalf("scopedKey REST GET = %d %s, want %+v", restGet.Code, restGet.Body, initial)
	}

	gqlGet := e.ok(scopedKey, fmt.Sprintf(`query { notificationSettings(ownerId: %q) { deployStarted deploySucceeded deployFailed } }`, acme.ID))
	rawGQL, _ := json.Marshal(gqlGet["notificationSettings"])
	var gotGQL notifications.SettingsView
	if err := json.Unmarshal(rawGQL, &gotGQL); err != nil || gotGQL != initial {
		t.Fatalf("scopedKey GraphQL query = %s, want %+v", rawGQL, initial)
	}

	mcpGet := mcpCall(t, e.srv, scopedKey, "get_notification_settings", map[string]any{"workspaceId": acme.ID})
	if mcpGet.IsError {
		t.Fatalf("scopedKey MCP get_notification_settings error: %s", mcpText(mcpGet))
	}
	rawMCP, _ := json.Marshal(mcpGet.StructuredContent)
	var gotMCP notifications.SettingsView
	if err := json.Unmarshal(rawMCP, &gotMCP); err != nil || gotMCP != initial {
		t.Fatalf("scopedKey MCP get = %s, want %+v", rawMCP, initial)
	}

	// 3. Scoped API key updates preferences via partial REST PATCH, GraphQL, and MCP.
	partial := restCall(scopedKey, http.MethodPatch, "/v1/notification-settings?ownerId="+acme.ID, `{"deployFailed":true}`)
	var gotPartial notifications.SettingsView
	if partial.Code != http.StatusOK || json.Unmarshal(partial.Body.Bytes(), &gotPartial) != nil ||
		gotPartial != (notifications.SettingsView{DeployStarted: false, DeploySucceeded: false, DeployFailed: true}) {
		t.Fatalf("scopedKey partial PATCH = %d %s, want deployFailed true", partial.Code, partial.Body)
	}

	_ = e.ok(scopedKey, fmt.Sprintf(`mutation { updateNotificationSettings(ownerId: %q, deployStarted: false, deploySucceeded: false, deployFailed: false) { deployStarted deploySucceeded deployFailed } }`, acme.ID))

	wantFinal := notifications.SettingsView{DeployStarted: false, DeploySucceeded: false, DeployFailed: false}
	mcpUpdate := mcpCall(t, e.srv, scopedKey, "update_notification_settings", map[string]any{
		"workspaceId": acme.ID, "deployStarted": wantFinal.DeployStarted, "deploySucceeded": wantFinal.DeploySucceeded, "deployFailed": wantFinal.DeployFailed,
	})
	if mcpUpdate.IsError {
		t.Fatalf("scopedKey MCP update_notification_settings error: %s", mcpText(mcpUpdate))
	}

	// 4. Human's next read, ListNotifyRecipients, and ListAlertEmailRecipientsFor all reflect the updated row;
	//    zero orphan rows exist under any API key client UUID.
	aliceCheck := restCall(alice, http.MethodGet, "/v1/notification-settings?ownerId="+acme.ID, "")
	var aliceGot notifications.SettingsView
	if aliceCheck.Code != http.StatusOK || json.Unmarshal(aliceCheck.Body.Bytes(), &aliceGot) != nil || aliceGot != wantFinal {
		t.Fatalf("alice GET after key updates = %d %s, want %+v", aliceCheck.Code, aliceCheck.Body, wantFinal)
	}

	recipients, err := e.st.ListNotifyRecipients(ctx, acme.ID)
	if err != nil {
		t.Fatalf("ListNotifyRecipients: %v", err)
	}
	bySubject := map[string]store.NotifyRecipient{}
	for _, r := range recipients {
		bySubject[r.Subject] = r
	}
	aliceRec, ok := bySubject[alice.Subject]
	if !ok || aliceRec.DeployStarted != wantFinal.DeployStarted || aliceRec.DeploySucceeded != wantFinal.DeploySucceeded || aliceRec.DeployFailed != wantFinal.DeployFailed {
		t.Fatalf("ListNotifyRecipients alice = %+v (present=%v), want %+v", aliceRec, ok, wantFinal)
	}
	if _, leaked := bySubject[scopedKey.Subject]; leaked {
		t.Fatalf("ListNotifyRecipients unexpectedly included API key %s", scopedKey.Subject)
	}

	alerts, err := e.st.ListAlertEmailRecipientsFor(ctx, acme.ID)
	if err != nil {
		t.Fatalf("ListAlertEmailRecipientsFor: %v", err)
	}
	for _, a := range alerts {
		if a.Subject == alice.Subject && a.DeployFailed != wantFinal.DeployFailed {
			t.Fatalf("ListAlertEmailRecipientsFor alice deployFailed = %v, want %v", a.DeployFailed, wantFinal.DeployFailed)
		}
	}

	var orphanCount int
	if err := e.st.Pool.QueryRow(ctx,
		`SELECT count(*) FROM notification_settings WHERE tenant_id = $1 AND subject = ANY($2)`,
		acme.ID, []string{scopedKey.Subject, allKey.Subject, legacyKey.Subject},
	).Scan(&orphanCount); err != nil {
		t.Fatal(err)
	}
	if orphanCount != 0 {
		t.Fatalf("orphan notification_settings rows for API keys = %d, want 0", orphanCount)
	}

	// 5. Cross-workspace boundary: acme's key cannot touch alice's settings in otherWS.
	if cross := restCall(scopedKey, http.MethodGet, "/v1/notification-settings?ownerId="+otherWS.ID, ""); cross.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace REST GET = %d %s, want 403", cross.Code, cross.Body)
	}
	e.refused(scopedKey, fmt.Sprintf(`query { notificationSettings(ownerId: %q) { deployFailed } }`, otherWS.ID), "FORBIDDEN")
	if crossMCP := mcpCall(t, e.srv, scopedKey, "get_notification_settings", map[string]any{"workspaceId": otherWS.ID}); !crossMCP.IsError {
		t.Fatalf("cross-workspace MCP get_notification_settings succeeded: %s", mcpText(crossMCP))
	}

	// 6. Unattributed legacy API key is refused across REST, GraphQL, and MCP and writes zero rows.
	for _, tc := range []struct{ method, body string }{
		{http.MethodGet, ""},
		{http.MethodPatch, `{"deployStarted":true}`},
	} {
		rec := restCall(legacyKey, tc.method, "/v1/notification-settings?ownerId="+acme.ID, tc.body)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "NOTIFICATION_SETTINGS_PERSON_REQUIRED") {
			t.Fatalf("legacyKey REST %s = %d %s, want 403 NOTIFICATION_SETTINGS_PERSON_REQUIRED", tc.method, rec.Code, rec.Body)
		}
	}
	e.refused(legacyKey, fmt.Sprintf(`query { notificationSettings(ownerId: %q) { deployFailed } }`, acme.ID), "NOTIFICATION_SETTINGS_PERSON_REQUIRED")
	e.refused(legacyKey, fmt.Sprintf(`mutation { updateNotificationSettings(ownerId: %q, deployStarted: true, deploySucceeded: false, deployFailed: true) { deployFailed } }`, acme.ID), "NOTIFICATION_SETTINGS_PERSON_REQUIRED")
	if res := mcpCall(t, e.srv, legacyKey, "get_notification_settings", map[string]any{"workspaceId": acme.ID}); !res.IsError || !strings.Contains(mcpText(res), "signed-in person") {
		t.Fatalf("legacyKey MCP get = %+v (%s), want refusal", res.IsError, mcpText(res))
	}
	if res := mcpCall(t, e.srv, legacyKey, "update_notification_settings", map[string]any{"workspaceId": acme.ID, "deployStarted": true, "deploySucceeded": false, "deployFailed": true}); !res.IsError || !strings.Contains(mcpText(res), "signed-in person") {
		t.Fatalf("legacyKey MCP update = %+v (%s), want refusal", res.IsError, mcpText(res))
	}

	// 7. All-permissions API key is refused on native-push policy, device/web-push subscriptions, and inbox.
	eventID := ids.Derive(ids.Event, "e2e-push-refusal-"+run)
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/notification-settings/push", ""},
		{http.MethodGet, "/v1/notification-device-subscriptions?ownerId=" + acme.ID, ""},
		{http.MethodDelete, "/v1/notification-device-subscriptions?ownerId=" + acme.ID, ""},
		{http.MethodGet, "/v1/notification-webpush-subscriptions", ""},
		{http.MethodGet, "/v1/notifications?ownerId=" + acme.ID, ""},
		{http.MethodPost, "/v1/notifications/" + eventID + "/read?ownerId=" + acme.ID, ""},
	} {
		rec := restCall(allKey, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "PUSH_NOTIFICATIONS_PERSON_REQUIRED") {
			t.Fatalf("allKey REST %s %s = %d %s, want 403 PUSH_NOTIFICATIONS_PERSON_REQUIRED", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
	if rec := restCall(allKey, http.MethodPost, "/v1/notification-device-subscriptions?ownerId="+acme.ID,
		`{"deviceId":"dev-key","sessionId":"sess-key","provider":"expo","platform":"ios","token":"ExponentPushToken[key-e2e]"}`); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), core.ErrAPIKeyRefused.Error()) {
		t.Fatalf("allKey REST device registration = %d %s, want 403 %q", rec.Code, rec.Body, core.ErrAPIKeyRefused)
	}
	for _, q := range []string{
		`query { pushNotificationSettings { enabled } }`,
		fmt.Sprintf(`query { notificationDeviceSubscriptions(ownerId: %q) { deviceId } }`, acme.ID),
		`query { notificationWebPushSubscriptions { browserId } }`,
		fmt.Sprintf(`query { notificationInbox(ownerId: %q, limit: 10) { id } }`, acme.ID),
		fmt.Sprintf(`query { unreadPushNotificationCount(ownerId: %q) }`, acme.ID),
		fmt.Sprintf(`mutation { markPushNotificationRead(ownerId: %q, id: %q) }`, acme.ID, eventID),
	} {
		e.refused(allKey, q, "PUSH_NOTIFICATIONS_PERSON_REQUIRED")
	}

	// Verify zero rows written under any API key client UUID across all notification tables.
	for _, table := range []string{"notification_settings", "device_push_subscriptions", "webpush_subscriptions", "push_notifications"} {
		var n int
		if err := e.st.Pool.QueryRow(ctx,
			fmt.Sprintf(`SELECT count(*) FROM %s WHERE tenant_id = $1 AND subject = ANY($2)`, table),
			acme.ID, []string{scopedKey.Subject, allKey.Subject, legacyKey.Subject},
		).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if n != 0 {
			t.Fatalf("%s has %d orphan rows for API key subjects, want 0", table, n)
		}
	}

	// 8. Defense in depth: even if a legacy machine row existed in device_push_subscriptions,
	//    ListActivePushSubscriptions excludes kind = 'machine' members.
	if _, err := e.st.UpsertDevicePushSubscription(ctx, store.DevicePushSubscription{
		TenantID: acme.ID, Subject: legacyKey.Subject, DeviceID: "legacy-machine-dev",
		SessionID: "legacy-sess", Provider: "expo", Platform: "ios", Token: "ExponentPushToken[machine-" + run + "]",
	}); err != nil {
		t.Fatalf("seed legacy machine push row: %v", err)
	}
	active, err := e.st.ListActivePushSubscriptions(ctx)
	if err != nil {
		t.Fatalf("ListActivePushSubscriptions: %v", err)
	}
	for _, dest := range active {
		if dest.Subject == legacyKey.Subject {
			t.Fatalf("ListActivePushSubscriptions returned machine binding %+v", dest)
		}
	}
}
