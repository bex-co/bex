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
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/notifications"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// slackStore adds the Slack destination's tables to the owner-policy fake.
type slackStore struct {
	*ownerPolicyStore
	smu  sync.Mutex
	conn map[string]store.NotificationSlackConnection
	txns map[string]store.SlackConnectTransaction
}

func (s *slackStore) GetNotificationSlackConnection(_ context.Context, ws string) (store.NotificationSlackConnection, error) {
	s.smu.Lock()
	defer s.smu.Unlock()
	if c, ok := s.conn[ws]; ok {
		return c, nil
	}
	return store.NotificationSlackConnection{}, store.ErrNotFound
}
func (s *slackStore) UpsertNotificationSlackConnection(_ context.Context, c store.NotificationSlackConnection) error {
	s.smu.Lock()
	defer s.smu.Unlock()
	s.conn[c.WorkspaceID] = c
	return nil
}
func (s *slackStore) DeleteNotificationSlackConnection(_ context.Context, ws string) (bool, error) {
	s.smu.Lock()
	defer s.smu.Unlock()
	_, ok := s.conn[ws]
	delete(s.conn, ws)
	return ok, nil
}
func (s *slackStore) CreateSlackConnectTransaction(_ context.Context, t store.SlackConnectTransaction) error {
	s.smu.Lock()
	defer s.smu.Unlock()
	s.txns[t.Nonce] = t
	return nil
}
func (s *slackStore) ConsumeSlackConnectTransaction(_ context.Context, n string) (store.SlackConnectTransaction, error) {
	s.smu.Lock()
	defer s.smu.Unlock()
	t, ok := s.txns[n]
	delete(s.txns, n)
	if !ok {
		return store.SlackConnectTransaction{}, store.ErrNotFound
	}
	return t, nil
}

// TestSlackDestinationOnEverySurface (w6/m1034): Connect Slack through the
// callback shows up as slackEnabled on REST, GraphQL and MCP, none of them
// carries the webhook URL, and every surface's disconnect undoes it. Only a
// browser session connects; a bearer still reads and disconnects.
func TestSlackDestinationOnEverySurface(t *testing.T) {
	const webhook = "https://hooks.slack.com/services/T1/B1/topsecrettoken"
	slack := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "team": map[string]any{"id": "T1", "name": "Acme"},
			"incoming_webhook": map[string]any{"url": webhook, "channel": "#deploys", "channel_id": "C1"}})
	}))
	defer slack.Close()
	st := &slackStore{ownerPolicyStore: &ownerPolicyStore{rows: map[string]store.NotificationOwnerPolicy{}},
		conn: map[string]store.NotificationSlackConnection{}, txns: map[string]store.SlackConnectTransaction{}}
	kv := newMemSecretStore()
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli", "identity-1": "tea-cli"}}
	srv := NewServer(base, Deps{NotificationsStore: st, Secrets: kv, SlackApp: notifications.SlackApp{
		ClientID: "cid", ClientSecret: "shh", CallbackURL: "https://api.test" + notifications.SlackCallbackPath, OAuthBaseURL: slack.URL,
	}})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.KratosURL = fakeKratos(t).URL // the dashboard's session: identity-1
	h := buildHandler(t, srv)
	const session = "ory_kratos_session=live"
	callback := func(state, cookie, token string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, notifications.SlackCallbackPath+"?code=c&state="+url.QueryEscape(state), nil)
		if cookie != "" {
			r.Header.Set("Cookie", cookie)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	cs := mcpSessionAs(t, srv, "client-1")
	path := "/v1/notification-settings/owners/tea-cli"

	// Every read: none shows the URL.
	reads := func() (rest, gqlOut, mcpOut map[string]any, all string) {
		t.Helper()
		w := do(t, h, http.MethodGet, path, testToken, "")
		rest = map[string]any{}
		_ = json.Unmarshal(w.Body.Bytes(), &rest)
		gqlOut = gql(t, h, `{ ownerNotificationSettings(ownerId: "tea-cli") { slackEnabled slackConnected slackAvailable slackTeamName slackChannelName } }`)["ownerNotificationSettings"].(map[string]any)
		mcpOut = callTool[map[string]any](t, cs, "get_owner_notification_settings", map[string]any{"workspaceId": "tea-cli"})
		raw, _ := json.Marshal([]any{rest, gqlOut, mcpOut})
		return rest, gqlOut, mcpOut, string(raw)
	}
	rest, g, m, _ := reads()
	if rest["slackEnabled"] != false || g["slackEnabled"] != false || m["slackEnabled"] != false || g["slackAvailable"] != true {
		t.Fatalf("before connecting: %v %v %v", rest, g, m)
	}

	// A bearer cannot start a connect on either surface.
	body, _ := json.Marshal(map[string]string{"query": `mutation { slackAuth(ownerId: "tea-cli") { authorizeUrl } }`})
	if w := do(t, h, http.MethodPost, "/graphql", testToken, string(body)); !strings.Contains(w.Body.String(), notifications.CodeSlackSessionRequired) {
		t.Fatalf("bearer slackAuth = %d %s", w.Code, w.Body)
	}
	if w := do(t, h, http.MethodPost, path+"/slack", testToken, ""); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), notifications.CodeSlackSessionRequired) {
		t.Fatalf("bearer REST connect = %d %s", w.Code, w.Body)
	}
	if len(st.txns) != 0 {
		t.Fatalf("a bearer recorded %d connect attempts", len(st.txns))
	}

	// Connect: the dashboard's session starts it on GraphQL, Slack's redirect
	// back to that browser finishes it.
	code, data, raw := gqlSession(t, h, session, `mutation { slackAuth(ownerId: "tea-cli") { authorizeUrl } }`)
	authorize, _ := data["slackAuth"].(map[string]any)["authorizeUrl"].(string)
	u, err := url.Parse(authorize)
	if code != http.StatusOK || err != nil || !strings.HasPrefix(u.String(), slack.URL+"/oauth/v2/authorize") {
		t.Fatalf("slackAuth = %d %s", code, raw)
	}
	if w := callback(u.Query().Get("state"), "", testToken); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "login_required") {
		t.Fatalf("bearer callback = %d %s", w.Code, w.Body)
	}
	w := callback(u.Query().Get("state"), session, "")
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "hooks.slack.com") {
		t.Fatalf("callback = %d %s", w.Code, w.Body)
	}
	rest, g, m, all := reads()
	if rest["slackEnabled"] != true || g["slackEnabled"] != true || m["slackEnabled"] != true ||
		g["slackConnected"] != true || g["slackTeamName"] != "Acme" || g["slackChannelName"] != "deploys" ||
		m["slackTeamName"] != "Acme" || m["slackChannelName"] != "deploys" {
		t.Fatalf("after connecting: %v %v %v", rest, g, m)
	}
	if strings.Contains(all, "hooks.slack.com") || strings.Contains(all, "topsecrettoken") {
		t.Fatalf("a read carries the webhook URL: %s", all)
	}
	if got := kv.data("notification-slack/tea-cli")["url"]; got != webhook {
		t.Fatalf("OpenBao holds %q", got)
	}
	// The same state cannot be replayed.
	w = callback(u.Query().Get("state"), session, "")
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "expired_state") {
		t.Fatalf("replay = %d %s", w.Code, w.Body)
	}

	// Disconnect on each surface.
	disconnect := map[string]func(){
		"REST": func() {
			if w := do(t, h, http.MethodDelete, path+"/slack", testToken, ""); w.Code != http.StatusOK {
				t.Fatalf("REST disconnect = %d %s", w.Code, w.Body)
			}
		},
		"GraphQL": func() { gql(t, h, `mutation { removeSlackAuth(ownerId: "tea-cli") }`) },
		"MCP": func() {
			callTool[map[string]any](t, cs, "disconnect_slack_notifications", map[string]any{"workspaceId": "tea-cli"})
		},
	}
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		kv.seed("notification-slack/tea-cli", map[string]string{"url": webhook})
		st.conn["tea-cli"] = store.NotificationSlackConnection{WorkspaceID: "tea-cli", TeamName: "Acme", ChannelName: "deploys"}
		disconnect[surface]()
		rest, g, m, _ = reads()
		if rest["slackEnabled"] != false || g["slackEnabled"] != false || g["slackConnected"] != false || m["slackEnabled"] != false {
			t.Fatalf("after %s disconnect: %v %v %v", surface, rest, g, m)
		}
		if kv.data("notification-slack/tea-cli") != nil {
			t.Fatalf("%s disconnect left the OpenBao entry", surface)
		}
	}
}

// TestSlackConnectIsBrowserOnlyAndCallbacksAreWrites holds Connect Slack to
// GitHub's connect rules (TestGitHubBrowserCeremonyKeyGrantsAndSessionEnforcement):
// no scoped key's grant covers starting or finishing it, an All key is refused
// by the verb with nothing recorded, keys still disconnect, and both OAuth
// callbacks are writes, which a bex.read token does not reach.
func TestSlackConnectIsBrowserOnlyAndCallbacksAreWrites(t *testing.T) {
	for _, op := range []string{
		"GQL Mutation.slackAuth",
		"REST POST /v1/notification-settings/owners/{ownerId}/slack",
		"REST GET /v1/notification-settings/slack/callback",
	} {
		if got := keyPermissionOps[op]; !slices.Equal(got, []core.KeyAction{core.KeyNoGrant}) {
			t.Errorf("keyPermissionOps[%q] = %v, want [%s]", op, got, core.KeyNoGrant)
		}
	}
	for _, op := range []string{
		"GQL Mutation.removeSlackAuth",
		"REST DELETE /v1/notification-settings/owners/{ownerId}/slack",
		"MCP disconnect_slack_notifications",
	} {
		if got := keyPermissionOps[op]; !slices.Equal(got, []core.KeyAction{core.KeyWorkspaceNotificationsManage}) {
			t.Errorf("keyPermissionOps[%q] = %v, want [%s]", op, got, core.KeyWorkspaceNotificationsManage)
		}
	}
	callbacks := []string{"REST GET /v1/git/callback", "REST GET /v1/notification-settings/slack/callback"}
	for _, op := range callbacks {
		if classifiedOps[op] != core.OpClassWrite || scopeClassOverrides[op] != core.OpClassWrite {
			t.Errorf("%s is classified %q (override %q), want %q", op, classifiedOps[op], scopeClassOverrides[op], core.OpClassWrite)
		}
	}

	const ws = "tea-a"
	st := &slackStore{ownerPolicyStore: &ownerPolicyStore{rows: map[string]store.NotificationOwnerPolicy{}},
		conn: map[string]store.NotificationSlackConnection{}, txns: map[string]store.SlackConnectTransaction{}}
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	sink := &lockedAuditSink{}
	base := &core.Base{
		Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: true}, Audit: sink,
		Workspace:   coretest.Workspaces{ws},
		KeyCreators: coretest.KeyCreators{"key-workspaces-rw": "human-admin", "key-all": "human-admin"},
		KeyGrants:   grants,
	}
	srv := NewServer(base, Deps{NotificationsStore: st, Secrets: newMemSecretStore(), SlackApp: notifications.SlackApp{
		ClientID: "cid", ClientSecret: "shh", CallbackURL: "https://api.test" + notifications.SlackCallbackPath,
	}})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	restMux := srv.restHandler()
	restHandler := withHeldAuditRows(srv.withScopeClassREST(restMux, restMux))
	rest := func(id core.Identity, method, path string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, nil).WithContext(core.WithIdentity(context.Background(), id))
		rec := httptest.NewRecorder()
		restHandler.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	start := "/v1/notification-settings/owners/" + ws + "/slack"
	callback := notifications.SlackCallbackPath + "?code=c&state=s"
	slackAuth := `mutation { slackAuth(ownerId: "` + ws + `") { authorizeUrl } }`

	scoped := keyOf("key-workspaces-rw")
	grants.set(scoped.Subject, grantOf("workspaces:read_write"))
	all := keyOf("key-all")
	grants.set(all.Subject, core.AllKeyGrant())

	t.Run("a workspaces:read_write key holds no permission that connects", func(t *testing.T) {
		for _, c := range []struct{ method, path string }{{http.MethodPost, start}, {http.MethodGet, callback}} {
			status, body := rest(scoped, c.method, c.path)
			if !grantRefused(status, body) || !slices.Equal(restRequiredGrants(body), []string{string(core.KeyNoGrant)}) {
				t.Errorf("REST %s %s = %d %v, want 403 %s requiring %s", c.method, c.path, status, body, core.KeyPermissionDeniedCode, core.KeyNoGrant)
			}
		}
		if code := graphqlCode(graphqlDo(t, srv, scoped, slackAuth)); code != core.KeyPermissionDeniedCode {
			t.Errorf("GraphQL slackAuth code = %q, want %q", code, core.KeyPermissionDeniedCode)
		}
		// Disconnecting stays a workspace-settings write any such key may make.
		if status, body := rest(scoped, http.MethodDelete, start); status != http.StatusOK {
			t.Errorf("REST disconnect = %d %v", status, body)
		}
		if out := graphqlDo(t, srv, scoped, `mutation { removeSlackAuth(ownerId: "`+ws+`") }`); out["errors"] != nil {
			t.Errorf("GraphQL removeSlackAuth errors = %v", out["errors"])
		}
		sink.take()
	})

	t.Run("an All key is refused by the verb and records nothing", func(t *testing.T) {
		if status, body := rest(all, http.MethodPost, start); status != http.StatusForbidden || body["code"] != notifications.CodeSlackSessionRequired {
			t.Errorf("All key REST connect = %d %v, want 403 %s", status, body, notifications.CodeSlackSessionRequired)
		}
		if code := graphqlCode(graphqlDo(t, srv, all, slackAuth)); code != notifications.CodeSlackSessionRequired {
			t.Errorf("All key GraphQL slackAuth code = %q, want %q", code, notifications.CodeSlackSessionRequired)
		}
		if len(st.txns) != 0 {
			t.Errorf("All key recorded %d connect attempts, want 0", len(st.txns))
		}
		if allowed := allowedVerbs(sink.take()); len(allowed) != 0 {
			t.Errorf("refused All key left allowed audit rows: %v", allowed)
		}
	})

	t.Run("a bex.read token reaches neither callback", func(t *testing.T) {
		readOnly := core.Identity{Subject: "human-admin", ClientID: "third-party-app", Method: core.MethodOAuth2, Human: true, CanonicalScopes: core.ScopeRead}
		ctx := core.WithIdentity(context.Background(), readOnly)
		for _, op := range callbacks {
			if err := srv.requireScopeClass(ctx, op); !core.IsInsufficientScope(err) {
				t.Errorf("bex.read on %s = %v, want insufficient scope", op, err)
			}
		}
		if status, body := rest(readOnly, http.MethodGet, callback); status != http.StatusForbidden || body["code"] != core.InsufficientScopeCode {
			t.Errorf("bex.read Slack callback = %d %v, want 403 %s", status, body, core.InsufficientScopeCode)
		}
	})
}
