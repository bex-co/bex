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
	"strings"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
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
// carries the webhook URL, and every surface's disconnect undoes it.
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
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, srv := serverWith(t, base, Deps{NotificationsStore: st, Secrets: kv, SlackApp: notifications.SlackApp{
		ClientID: "cid", ClientSecret: "shh", CallbackURL: "https://api.test" + notifications.SlackCallbackPath, OAuthBaseURL: slack.URL,
	}})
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

	// Connect: GraphQL starts it, Slack's redirect finishes it.
	data := gql(t, h, `mutation { slackAuth(ownerId: "tea-cli") { authorizeUrl } }`)
	u, err := url.Parse(data["slackAuth"].(map[string]any)["authorizeUrl"].(string))
	if err != nil || !strings.HasPrefix(u.String(), slack.URL+"/oauth/v2/authorize") {
		t.Fatalf("slackAuth = %v", data)
	}
	w := do(t, h, http.MethodGet, notifications.SlackCallbackPath+"?code=c&state="+url.QueryEscape(u.Query().Get("state")), testToken, "")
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
	w = do(t, h, http.MethodGet, notifications.SlackCallbackPath+"?code=c&state="+url.QueryEscape(u.Query().Get("state")), testToken, "")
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
