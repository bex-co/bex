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
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/twofactor"
)

// The Slack destination (w6/m1034): Connect Slack's start, callback and
// disconnect, with a fake Slack and in-memory stores.

type memSlackStore struct {
	mu    sync.Mutex
	conns map[string]store.NotificationSlackConnection
	txns  map[string]store.SlackConnectTransaction
}

func newMemSlackStore() *memSlackStore {
	return &memSlackStore{conns: map[string]store.NotificationSlackConnection{}, txns: map[string]store.SlackConnectTransaction{}}
}

func (m *memSlackStore) GetNotificationSlackConnection(_ context.Context, ws string) (store.NotificationSlackConnection, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.conns[ws]
	if !ok {
		return store.NotificationSlackConnection{}, store.ErrNotFound
	}
	return c, nil
}

func (m *memSlackStore) UpsertNotificationSlackConnection(_ context.Context, c store.NotificationSlackConnection) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.conns[c.WorkspaceID] = c
	return nil
}

func (m *memSlackStore) DeleteNotificationSlackConnection(_ context.Context, ws string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.conns[ws]
	delete(m.conns, ws)
	return ok, nil
}

func (m *memSlackStore) CreateSlackConnectTransaction(_ context.Context, t store.SlackConnectTransaction) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.txns[t.Nonce] = t
	return nil
}

func (m *memSlackStore) ConsumeSlackConnectTransaction(_ context.Context, nonce string) (store.SlackConnectTransaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.txns[nonce]
	delete(m.txns, nonce)
	if !ok || !t.ExpiresAt.After(time.Now()) {
		return store.SlackConnectTransaction{}, store.ErrNotFound
	}
	return t, nil
}

type memSecrets struct {
	mu   sync.Mutex
	data map[string]map[string]string
}

func (m *memSecrets) Get(_ context.Context, p string) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.data[p], nil
}
func (m *memSecrets) Put(_ context.Context, p string, d map[string]string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[p] = d
	return nil
}
func (m *memSecrets) Delete(_ context.Context, p string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, p)
	return nil
}
func (m *memSecrets) List(context.Context, string) ([]string, error) { return nil, nil }

// fakeSlack answers oauth.v2.access with whatever webhook URL it is given.
type fakeSlack struct {
	srv     *httptest.Server
	webhook string
	ok      bool
	calls   int
}

func newFakeSlack(t *testing.T, webhook string) *fakeSlack {
	f := &fakeSlack{webhook: webhook, ok: true}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		_ = r.ParseForm()
		if r.URL.Path != "/api/oauth.v2.access" || r.Form.Get("code") == "" || r.Form.Get("client_secret") != "shh" {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		out := map[string]any{"ok": f.ok, "team": map[string]any{"id": "T1", "name": "Acme"},
			"incoming_webhook": map[string]any{"url": f.webhook, "channel": "#deploys", "channel_id": "C1"}}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

const goodWebhook = "https://hooks.slack.com/services/T1/B1/secrettoken"

func slackService(t *testing.T, f *fakeSlack) (*Service, *memSlackStore, *memSecrets) {
	svc := ownerSettingsService(newFakeStore())
	ss, secrets := newMemSlackStore(), &memSecrets{data: map[string]map[string]string{}}
	svc.SlackStore, svc.Secret = ss, secrets
	svc.SlackApp = SlackApp{ClientID: "cid", ClientSecret: "shh", CallbackURL: "https://api.test" + SlackCallbackPath, OAuthBaseURL: f.srv.URL}
	svc.DashboardBaseURL = "https://dash.test"
	return svc, ss, secrets
}

// browser is who's signed-in browser session, as the auth gate attaches it
// from the Kratos cookie: the only caller that starts or finishes a connect.
func browser(who string) context.Context { return browserSignedIn(who, core.SignInPassword) }

// browserSignedIn is browser for a session signed in with signIn.
func browserSignedIn(who string, signIn core.SignIn) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: who, Method: core.MethodSession, Human: true, SignIn: signIn})
}

// apiKey is an API key: an OAuth client with no person behind it.
func apiKey(client string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: client, ClientID: client, Method: core.MethodOAuth2})
}

// bearer is who's OAuth token from a third-party client, granted scopes.
func bearer(who, scopes string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: who, ClientID: "third-party-app", Method: core.MethodOAuth2, Human: true, CanonicalScopes: scopes})
}

// googleLoginSetting is a workspace's Google-login requirement as the login
// gate reads it, off until a test turns it on.
type googleLoginSetting struct{ on atomic.Bool }

func (s *googleLoginSetting) LoginRequirements(context.Context, string) (core.LoginRequirements, error) {
	return core.LoginRequirements{GoogleLogin: s.on.Load()}, nil
}

func (s *googleLoginSetting) OrganizationLoginRequirements(context.Context, string) (core.LoginRequirements, error) {
	return core.LoginRequirements{}, nil
}

// linkedGoogle says every member has linked the Google account of their own
// email, so only how a caller signed in can fail the requirement.
type linkedGoogle struct{}

func (linkedGoogle) GoogleAccountMatches(context.Context, string) (bool, bool, error) {
	return true, true, nil
}

// stateOf starts a connect as who and returns the signed state in the URL.
func stateOf(t *testing.T, svc *Service, who, ws string) string {
	t.Helper()
	auth, err := svc.StartSlackConnect(browser(who), ws)
	if err != nil {
		t.Fatalf("%s start: %v", who, err)
	}
	u, err := url.Parse(auth.AuthorizeURL)
	if err != nil || u.Query().Get("scope") != "incoming-webhook" || u.Query().Get("client_id") != "cid" {
		t.Fatalf("authorize URL %q has the wrong scope or client", auth.AuthorizeURL)
	}
	return u.Query().Get("state")
}

func TestSlackConnectStoresTheWebhookInOpenBaoAndNamesInPostgres(t *testing.T) {
	f := newFakeSlack(t, goodWebhook)
	svc, ss, secrets := slackService(t, f)

	if err := svc.connectSlackFromCallback(browser("admin"), stateOf(t, svc, "admin", "tea-a"), "code"); err != nil {
		t.Fatalf("connect: %v", err)
	}
	if got := secrets.data[SlackSecretPath("tea-a")][SlackSecretKey]; got != goodWebhook {
		t.Fatalf("OpenBao holds %q, want the webhook", got)
	}
	c := ss.conns["tea-a"]
	if c.TeamName != "Acme" || c.ChannelName != "deploys" || c.CreatedBy != "admin" {
		t.Fatalf("connection = %+v", c)
	}
	if strings.Contains(strings.Join([]string{c.TeamID, c.TeamName, c.ChannelID, c.ChannelName, c.CreatedBy}, " "), "secrettoken") {
		t.Fatal("the webhook URL reached Postgres")
	}

	for _, who := range []string{"admin", "dev", "viewer"} {
		v, err := svc.GetOwnerSettings(as(who), "tea-a")
		if err != nil || !v.SlackEnabled {
			t.Fatalf("%s reads %+v (%v), want slackEnabled", who, v, err)
		}
		raw, _ := json.Marshal(v)
		if strings.Contains(string(raw), "hooks.slack.com") {
			t.Fatalf("settings carry the URL: %s", raw)
		}
	}
	both, err := svc.getOwnerSettingsWithSlack(as("viewer"), "tea-a")
	if err != nil || !both.Connected || both.TeamName != "Acme" || both.ChannelName != "deploys" || !both.Available {
		t.Fatalf("with names = %+v (%v)", both, err)
	}
}

func TestSlackConnectRefusals(t *testing.T) {
	f := newFakeSlack(t, goodWebhook)
	svc, ss, secrets := slackService(t, f)

	t.Run("replayed state", func(t *testing.T) {
		state := stateOf(t, svc, "admin", "tea-a")
		if err := svc.connectSlackFromCallback(browser("admin"), state, "code"); err != nil {
			t.Fatal(err)
		}
		_ = svc.DisconnectSlack(as("admin"), "tea-a")
		if err := svc.connectSlackFromCallback(browser("admin"), state, "code"); !errors.Is(err, errSlackStateExpired) {
			t.Fatalf("replay = %v, want expired", err)
		}
		if len(ss.conns) != 0 || len(secrets.data) != 0 {
			t.Fatal("a replay stored something")
		}
	})
	t.Run("expired state", func(t *testing.T) {
		state := stateOf(t, svc, "admin", "tea-a")
		svc.Base.Clock = func() time.Time { return time.Now().Add(slackStateTTL + time.Minute) }
		defer func() { svc.Base.Clock = nil }()
		if err := svc.connectSlackFromCallback(browser("admin"), state, "code"); !errors.Is(err, errSlackStateExpired) {
			t.Fatalf("expired = %v", err)
		}
	})
	t.Run("forged or unsigned state", func(t *testing.T) {
		for _, bad := range []string{"", "x", "AAAA" + strings.Repeat("A", 80), strings.Repeat("a", 2000)} {
			if err := svc.connectSlackFromCallback(browser("admin"), bad, "code"); !errors.Is(err, errSlackStateInvalid) {
				t.Fatalf("state %.10q = %v, want invalid", bad, err)
			}
		}
	})
	t.Run("another user completes the flow", func(t *testing.T) {
		state := stateOf(t, svc, "admin", "tea-a")
		if err := svc.connectSlackFromCallback(browser("dev"), state, "code"); !errors.Is(err, errSlackWrongUser) {
			t.Fatalf("other user = %v", err)
		}
		if err := svc.connectSlackFromCallback(browser("admin"), state, "code"); !errors.Is(err, errSlackStateExpired) {
			t.Fatalf("the attempt must be spent: %v", err)
		}
	})
	t.Run("demoted since start", func(t *testing.T) {
		state := stateOf(t, svc, "admin", "tea-a")
		svc.Base.Authz = ownerRoleChecker{workspace: "tea-a", roles: map[string]string{"admin": "developer"}}
		defer func() {
			svc.Base.Authz = ownerRoleChecker{workspace: "tea-a", roles: map[string]string{"admin": "admin", "dev": "developer", "viewer": "viewer"}}
		}()
		if err := svc.connectSlackFromCallback(browser("admin"), state, "code"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("demoted = %v, want forbidden", err)
		}
	})
	t.Run("no signed-in caller", func(t *testing.T) {
		state := stateOf(t, svc, "admin", "tea-a")
		if err := svc.connectSlackFromCallback(context.Background(), state, "code"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("anonymous = %v", err)
		}
	})
	t.Run("api key cannot start", func(t *testing.T) {
		// The key carries its Admin creator's role, so only the session rule refuses it.
		svc.Base.Authz = ownerRoleChecker{workspace: "tea-a", roles: map[string]string{"admin": "admin", "key-admin": "admin"}}
		defer func() {
			svc.Base.Authz = ownerRoleChecker{workspace: "tea-a", roles: map[string]string{"admin": "admin", "dev": "developer", "viewer": "viewer"}}
		}()
		before := len(ss.txns)
		_, err := svc.StartSlackConnect(apiKey("key-admin"), "tea-a")
		if !errors.Is(err, core.ErrForbidden) || codeOf(err) != CodeSlackSessionRequired {
			t.Fatalf("API key start = %v, want 403 %s", err, CodeSlackSessionRequired)
		}
		if len(ss.txns) != before {
			t.Fatal("an API key recorded a connect attempt")
		}
	})
	t.Run("oauth bearer cannot complete", func(t *testing.T) {
		state := stateOf(t, svc, "admin", "tea-a")
		err := svc.connectSlackFromCallback(bearer("admin", core.ScopeRead+" "+core.ScopeWrite), state, "code")
		if !errors.Is(err, core.ErrForbidden) || codeOf(err) != CodeSlackSessionRequired || slackCallbackCode(err) != "login_required" {
			t.Fatalf("bearer callback = %v (%s), want 403 %s read as login_required", err, slackCallbackCode(err), CodeSlackSessionRequired)
		}
		if len(ss.conns) != 0 || len(secrets.data) != 0 {
			t.Fatal("a bearer's callback stored something")
		}
		// Refused before the attempt is spent: the browser that started it finishes it.
		if err := svc.connectSlackFromCallback(browser("admin"), state, "code"); err != nil {
			t.Fatalf("the starter's browser after a refused bearer = %v", err)
		}
		if err := svc.DisconnectSlack(as("admin"), "tea-a"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("bex.read bearer refused", func(t *testing.T) {
		readOnly := bearer("admin", core.ScopeRead)
		if _, err := svc.StartSlackConnect(readOnly, "tea-a"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("bex.read start = %v, want forbidden", err)
		}
		if err := svc.connectSlackFromCallback(readOnly, stateOf(t, svc, "admin", "tea-a"), "code"); codeOf(err) != CodeSlackSessionRequired {
			t.Fatalf("bex.read callback = %v, want %s", err, CodeSlackSessionRequired)
		}
		if len(ss.conns) != 0 || len(secrets.data) != 0 {
			t.Fatal("a bex.read bearer stored something")
		}
	})
	t.Run("Google-only enabled since start → login_required", func(t *testing.T) {
		setting := &googleLoginSetting{}
		gate := twofactor.New(twofactor.Config{Settings: setting, Google: linkedGoogle{}})
		svc.Base.TwoFactor = gate
		defer func() { svc.Base.TwoFactor = nil }()

		state := stateOf(t, svc, "admin", "tea-a") // signed in with a password, nothing required yet
		setting.on.Store(true)
		gate.Invalidate("tea-a")
		err := svc.connectSlackFromCallback(browser("admin"), state, "code")
		if codeOf(err) != core.CodeWorkspaceGoogleLoginRequired || slackCallbackCode(err) != "login_required" {
			t.Fatalf("password session after Google-only = %v (%s), want %s read as login_required", err, slackCallbackCode(err), core.CodeWorkspaceGoogleLoginRequired)
		}
		if len(ss.conns) != 0 || len(secrets.data) != 0 {
			t.Fatal("a refused sign-in stored something")
		}

		google := browserSignedIn("admin", core.SignInGoogle)
		auth, err := svc.StartSlackConnect(google, "tea-a")
		if err != nil {
			t.Fatalf("Google session start = %v", err)
		}
		u, _ := url.Parse(auth.AuthorizeURL)
		if err := svc.connectSlackFromCallback(google, u.Query().Get("state"), "code"); err != nil {
			t.Fatalf("Google session callback = %v", err)
		}
		if err := svc.DisconnectSlack(google, "tea-a"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("other-workspace admin cannot start", func(t *testing.T) {
		if _, err := svc.StartSlackConnect(browser("admin"), "tea-other"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("start on another workspace = %v", err)
		}
	})
	for _, bad := range []string{
		"http://hooks.slack.com/services/x",
		"https://hooks.slack.com.evil.test/services/x",
		"https://evil.test/hooks.slack.com/services/x",
		"https://user@hooks.slack.com/services/x",
		"https://hooks.slack.com:8443/services/x",
		"https://127.0.0.1/services/x",
		"",
	} {
		t.Run("webhook "+bad, func(t *testing.T) {
			f.webhook = bad
			defer func() { f.webhook = goodWebhook }()
			err := svc.connectSlackFromCallback(browser("admin"), stateOf(t, svc, "admin", "tea-a"), "code")
			if !errors.Is(err, errSlackBadWebhook) {
				t.Fatalf("webhook %q = %v, want refused", bad, err)
			}
			if strings.Contains(err.Error(), bad) && bad != "" {
				t.Fatalf("the refusal repeats the URL: %v", err)
			}
			if len(ss.conns) != 0 || len(secrets.data) != 0 {
				t.Fatal("a refused webhook stored something")
			}
		})
	}
	t.Run("slack refuses the code", func(t *testing.T) {
		f.ok = false
		defer func() { f.ok = true }()
		if err := svc.connectSlackFromCallback(browser("admin"), stateOf(t, svc, "admin", "tea-a"), "code"); !errors.Is(err, errSlackExchange) {
			t.Fatalf("exchange = %v", err)
		}
	})
}

func TestSlackReconnectReplacesTheSecretAndDisconnectRemovesIt(t *testing.T) {
	f := newFakeSlack(t, goodWebhook)
	svc, ss, secrets := slackService(t, f)
	connect := func() {
		t.Helper()
		if err := svc.connectSlackFromCallback(browser("admin"), stateOf(t, svc, "admin", "tea-a"), "code"); err != nil {
			t.Fatal(err)
		}
	}
	connect()
	f.webhook = "https://hooks.slack.com/services/T1/B2/replaced"
	ss.conns["tea-a"] = withBroken(ss.conns["tea-a"])
	if v, _ := svc.GetOwnerSettings(as("admin"), "tea-a"); v.SlackEnabled {
		t.Fatal("a broken connection reads slackEnabled")
	}
	connect()
	if got := secrets.data[SlackSecretPath("tea-a")][SlackSecretKey]; !strings.HasSuffix(got, "replaced") {
		t.Fatalf("reconnect kept %q", got)
	}
	if v, _ := svc.GetOwnerSettings(as("admin"), "tea-a"); !v.SlackEnabled {
		t.Fatal("a reconnect left the connection broken")
	}

	for _, who := range []string{"dev", "viewer"} {
		if err := svc.DisconnectSlack(as(who), "tea-a"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("%s disconnect = %v, want forbidden", who, err)
		}
		if _, err := svc.StartSlackConnect(browser(who), "tea-a"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("%s start = %v, want forbidden", who, err)
		}
	}
	if len(ss.conns) != 1 || len(secrets.data) != 1 {
		t.Fatal("a refused disconnect removed something")
	}
	if err := svc.DisconnectSlack(as("admin"), "tea-a"); err != nil {
		t.Fatal(err)
	}
	if len(ss.conns) != 0 || len(secrets.data) != 0 {
		t.Fatalf("disconnect left %v / %v", ss.conns, secrets.data)
	}
	if v, _ := svc.GetOwnerSettings(as("admin"), "tea-a"); v.SlackEnabled {
		t.Fatal("slackEnabled stayed true after disconnect")
	}
	if err := svc.DisconnectSlack(as("admin"), "tea-a"); err != nil {
		t.Fatalf("disconnecting twice = %v", err)
	}
}

func withBroken(c store.NotificationSlackConnection) store.NotificationSlackConnection {
	now := time.Now()
	c.BrokenAt = &now
	return c
}

func TestSlackUnavailableWithoutAClientID(t *testing.T) {
	svc := ownerSettingsService(newFakeStore())
	if _, err := svc.StartSlackConnect(browser("admin"), "tea-a"); !errors.Is(err, core.ErrUnavailable) {
		t.Fatalf("start = %v, want unavailable", err)
	}
	v, err := svc.getOwnerSettingsWithSlack(as("admin"), "tea-a")
	if err != nil || v.Available || v.Connected || v.SlackEnabled || !v.EmailEnabled {
		t.Fatalf("settings = %+v (%v)", v, err)
	}
	if err := svc.DisconnectSlack(as("admin"), "tea-a"); !errors.Is(err, core.ErrUnavailable) {
		t.Fatalf("disconnect = %v", err)
	}
}

func TestSlackCallbackRouteRedirectsWithAFixedFlag(t *testing.T) {
	f := newFakeSlack(t, goodWebhook)
	svc, _, _ := slackService(t, f)
	mux := http.NewServeMux()
	svc.RegisterSlackREST(mux)

	// The route reads the caller from the request identity, as the auth
	// middleware sets it for a session cookie.
	do := func(who, query string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, SlackCallbackPath+"?"+query, nil).WithContext(browser(who))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	ok := do("admin", "code=c&state="+url.QueryEscape(stateOf(t, svc, "admin", "tea-a")))
	if ok.Code != http.StatusFound || ok.Header().Get("Location") != "https://dash.test/workspace/settings?slack=connected#notifications" || ok.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("success = %d %v", ok.Code, ok.Header())
	}
	bad := do("admin", "code=c&state=garbage")
	if loc := bad.Header().Get("Location"); bad.Code != http.StatusFound || loc != "https://dash.test/workspace/settings?slack_error=invalid_state#notifications" {
		t.Fatalf("bad state = %d %q", bad.Code, loc)
	}
	denied := do("admin", "error=access_denied&state=x")
	if loc := denied.Header().Get("Location"); loc != "https://dash.test/workspace/settings?slack_error=slack_error#notifications" {
		t.Fatalf("Slack error = %q", loc)
	}
	other := do("dev", "code=c&state="+url.QueryEscape(stateOf(t, svc, "admin", "tea-a")))
	if loc := other.Header().Get("Location"); loc != "https://dash.test/workspace/settings?slack_error=wrong_user#notifications" {
		t.Fatalf("other user = %q", loc)
	}
	// An API key presenting the state, even the right Admin's, is not the browser
	// session that started it.
	r := httptest.NewRequest(http.MethodGet, SlackCallbackPath+"?code=c&state="+url.QueryEscape(stateOf(t, svc, "admin", "tea-a")), nil).WithContext(apiKey("key-admin"))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if loc := w.Header().Get("Location"); loc != "https://dash.test/workspace/settings?slack_error=login_required#notifications" {
		t.Fatalf("API key callback = %q", loc)
	}
}

func TestSlackPurgerDeletesTheWebhook(t *testing.T) {
	secrets := &memSecrets{data: map[string]map[string]string{SlackSecretPath("tea-a"): {SlackSecretKey: goodWebhook}}}
	p := &SlackPurger{Secret: secrets}
	for range 2 { // idempotent
		if err := p.PurgeWorkspace(context.Background(), "tea-a"); err != nil {
			t.Fatal(err)
		}
	}
	if len(secrets.data) != 0 {
		t.Fatal("the webhook survived the purge")
	}
}
