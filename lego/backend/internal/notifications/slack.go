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
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The Slack notification destination (w6/m1034, docs/ADR052-notifications.md
// § Slack destination): Render's Connect Slack. An Admin runs Slack's OAuth v2
// install for bex's Slack app with the incoming-webhook scope and picks one
// channel; the webhook URL goes to OpenBao and is never read back, the team and
// channel names go to Postgres.

// Audit verbs for the Slack destination, one per operation.
const (
	AuditVerbSlackStart      = "notifications.StartSlackConnect"
	AuditVerbSlackConnect    = "notifications.ConnectSlack"
	AuditVerbSlackDisconnect = "notifications.DisconnectSlack"
)

const (
	slackScope        = "incoming-webhook"
	slackHookHost     = "hooks.slack.com"
	slackStateTTL     = 15 * time.Minute
	slackStateVersion = 1
	slackStateMaxLen  = 1024
	slackBodyMax      = 1 << 20
	// SlackSecretKey is the key of the webhook URL inside its OpenBao entry.
	SlackSecretKey = "url"
	// SlackDefaultOAuthBase is Slack's own origin; only a dev control plane
	// may point the app elsewhere (cmd/api/config.go).
	SlackDefaultOAuthBase = "https://slack.com"
	// SlackCallbackPath is where Slack returns the browser.
	SlackCallbackPath = "/v1/notification-settings/slack/callback"
)

// SlackSecretPath is where a workspace's webhook URL is kept in OpenBao.
func SlackSecretPath(workspaceID string) string { return "notification-slack/" + workspaceID }

// SlackConnectionStore is the slice of the control-plane store the Slack
// destination reads and writes; *store.PGStore satisfies it.
type SlackConnectionStore interface {
	GetNotificationSlackConnection(ctx context.Context, workspaceID string) (store.NotificationSlackConnection, error)
	UpsertNotificationSlackConnection(ctx context.Context, c store.NotificationSlackConnection) error
	DeleteNotificationSlackConnection(ctx context.Context, workspaceID string) (bool, error)
	CreateSlackConnectTransaction(ctx context.Context, t store.SlackConnectTransaction) error
	ConsumeSlackConnectTransaction(ctx context.Context, nonce string) (store.SlackConnectTransaction, error)
}

// SlackApp is bex's Slack app as the API is configured with it. Zero value:
// Slack is unavailable and nothing else changes.
type SlackApp struct {
	ClientID     string
	ClientSecret string
	// CallbackURL is the absolute URL of SlackCallbackPath on the API.
	CallbackURL string
	// OAuthBaseURL is Slack's origin; empty is SlackDefaultOAuthBase.
	OAuthBaseURL string
	// HTTP performs the code exchange; nil is a client with a 10s timeout.
	HTTP *http.Client
}

// Configured reports whether the app can start and finish an install.
func (a SlackApp) Configured() bool {
	return a.ClientID != "" && a.ClientSecret != "" && a.CallbackURL != ""
}

func (a SlackApp) base() string {
	if a.OAuthBaseURL != "" {
		return strings.TrimRight(a.OAuthBaseURL, "/")
	}
	return SlackDefaultOAuthBase
}

func (a SlackApp) client() *http.Client {
	if a.HTTP != nil {
		return a.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// stateKey derives the HMAC key from the client secret: high-entropy, out of
// band and identical on every API replica.
func (a SlackApp) stateKey() []byte {
	sum := sha256.Sum256([]byte("bex-slack-connect-state:" + a.ClientSecret))
	return sum[:]
}

// SlackAuthorization is the start of a connect: where to send the browser.
type SlackAuthorization struct {
	AuthorizeURL string `json:"authorizeUrl"`
}

// OwnerSettingsWithSlack is the owner settings object GraphQL and MCP serve:
// Render's fields plus who the Slack destination posts to. REST keeps Render's
// bare object.
type OwnerSettingsWithSlack struct {
	OwnerID                     string `json:"ownerId"`
	SlackEnabled                bool   `json:"slackEnabled"`
	EmailEnabled                bool   `json:"emailEnabled"`
	PreviewNotificationsEnabled bool   `json:"previewNotificationsEnabled"`
	NotificationsToSend         string `json:"notificationsToSend"`
	// Available says the platform has a Slack app configured.
	Available bool `json:"slackAvailable"`
	// Connected says a connection exists, working or broken.
	Connected   bool   `json:"slackConnected"`
	Broken      bool   `json:"slackBroken,omitempty"`
	TeamName    string `json:"slackTeamName,omitempty"`
	ChannelName string `json:"slackChannelName,omitempty"`
}

func (s *Service) slackConfigured() bool {
	return s.SlackStore != nil && s.Secret != nil && s.SlackApp.Configured()
}

// slackConnection reads the workspace's connection; ok is false when it has
// none or the destination is not wired.
func (s *Service) slackConnection(ctx context.Context, workspaceID string) (store.NotificationSlackConnection, bool, error) {
	if s.SlackStore == nil {
		return store.NotificationSlackConnection{}, false, nil
	}
	c, err := s.SlackStore.GetNotificationSlackConnection(ctx, workspaceID)
	if errors.Is(err, store.ErrNotFound) {
		return store.NotificationSlackConnection{}, false, nil
	}
	if err != nil {
		return store.NotificationSlackConnection{}, false, err
	}
	return c, true, nil
}

// withSlackEnabled sets slackEnabled on a view: true while the workspace has a
// working connection.
func (s *Service) withSlackEnabled(ctx context.Context, v OwnerSettingsView) (OwnerSettingsView, error) {
	c, ok, err := s.slackConnection(ctx, v.OwnerID)
	if err != nil {
		return OwnerSettingsView{}, err
	}
	v.SlackEnabled = ok && c.BrokenAt == nil
	return v, nil
}

// getOwnerSettingsWithSlack is GetOwnerSettings plus the connected team and
// channel, for GraphQL and MCP.
func (s *Service) getOwnerSettingsWithSlack(ctx context.Context, ownerID string) (OwnerSettingsWithSlack, error) {
	v, err := s.GetOwnerSettings(ctx, ownerID)
	if err != nil {
		return OwnerSettingsWithSlack{}, err
	}
	return s.attachSlackNames(ctx, v)
}

func (s *Service) attachSlackNames(ctx context.Context, v OwnerSettingsView) (OwnerSettingsWithSlack, error) {
	out := OwnerSettingsWithSlack{
		OwnerID: v.OwnerID, SlackEnabled: v.SlackEnabled, EmailEnabled: v.EmailEnabled,
		PreviewNotificationsEnabled: v.PreviewNotificationsEnabled, NotificationsToSend: v.NotificationsToSend,
		Available: s.slackConfigured(),
	}
	c, ok, err := s.slackConnection(ctx, v.OwnerID)
	if err != nil {
		return OwnerSettingsWithSlack{}, err
	}
	if ok {
		out.Connected, out.Broken = true, c.BrokenAt != nil
		out.TeamName, out.ChannelName = c.TeamName, c.ChannelName
	}
	return out, nil
}

// updateOwnerSettingsWithSlack is UpdateOwnerSettings with the names attached.
func (s *Service) updateOwnerSettingsWithSlack(ctx context.Context, ownerID string, in OwnerSettingsInput) (OwnerSettingsWithSlack, error) {
	v, err := s.UpdateOwnerSettings(ctx, ownerID, in)
	if err != nil {
		return OwnerSettingsWithSlack{}, err
	}
	return s.attachSlackNames(ctx, v)
}

func slackUnavailable() error {
	return core.Unavailable("Slack notifications are not configured on this platform")
}

// slackState is the payload of the signed state: only an opaque nonce.
type slackState struct {
	Version   int    `json:"v"`
	Nonce     string `json:"nonce"`
	ExpiresAt int64  `json:"expiresAt"`
}

// CodeSlackSessionRequired is the coded 403 of a Slack connect started or
// finished by anything but a signed-in browser session (an API key, an OAuth
// token): Slack returns the browser to the callback with only the session
// cookie, so only the person who started the connect can finish it.
const CodeSlackSessionRequired = "SLACK_SESSION_REQUIRED"

// StartSlackConnect is Connect Slack: Admin only, in a signed-in browser
// session. It records the attempt and returns Slack's authorize URL carrying
// the signed state.
func (s *Service) StartSlackConnect(ctx context.Context, ownerID string) (SlackAuthorization, error) {
	ws, err := s.AuthorizeWorkspaceAs(ctx, AuditVerbSlackStart, core.RelCanManage, ownerID)
	if err != nil {
		return SlackAuthorization{}, err
	}
	identity, err := core.RequireBrowserSession(ctx, CodeSlackSessionRequired, "connecting Slack requires a signed-in browser session")
	if err != nil {
		return SlackAuthorization{}, err
	}
	if !s.slackConfigured() {
		return SlackAuthorization{}, slackUnavailable()
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return SlackAuthorization{}, err
	}
	nonce := base64.RawURLEncoding.EncodeToString(raw[:])
	expires := s.Now().Add(slackStateTTL)
	if err := s.SlackStore.CreateSlackConnectTransaction(ctx, store.SlackConnectTransaction{
		Nonce: nonce, TenantID: ws, Subject: identity.Subject, ExpiresAt: expires,
	}); err != nil {
		return SlackAuthorization{}, err
	}
	payload, err := json.Marshal(slackState{Version: slackStateVersion, Nonce: nonce, ExpiresAt: expires.Unix()})
	if err != nil {
		return SlackAuthorization{}, err
	}
	mac := hmac.New(sha256.New, s.SlackApp.stateKey())
	_, _ = mac.Write(payload)
	token := base64.RawURLEncoding.EncodeToString(append(payload, mac.Sum(nil)...))
	q := url.Values{}
	q.Set("client_id", s.SlackApp.ClientID)
	q.Set("scope", slackScope)
	q.Set("redirect_uri", s.SlackApp.CallbackURL)
	q.Set("state", token)
	return SlackAuthorization{AuthorizeURL: s.SlackApp.base() + "/oauth/v2/authorize?" + q.Encode()}, nil
}

// Refusals the callback maps to fixed codes for the page.
var (
	errSlackStateInvalid = errors.New("slack connect state is invalid")
	errSlackStateExpired = errors.New("slack connect state has expired")
	errSlackWrongUser    = errors.New("slack connect was started by a different user")
	errSlackExchange     = errors.New("slack did not complete the authorization")
	errSlackBadWebhook   = errors.New("slack returned an unusable webhook")
)

func (s *Service) verifySlackState(token string) (string, error) {
	if token == "" || len(token) > slackStateMaxLen {
		return "", errSlackStateInvalid
	}
	signed, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(signed) <= sha256.Size {
		return "", errSlackStateInvalid
	}
	payload, signature := signed[:len(signed)-sha256.Size], signed[len(signed)-sha256.Size:]
	mac := hmac.New(sha256.New, s.SlackApp.stateKey())
	_, _ = mac.Write(payload)
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return "", errSlackStateInvalid
	}
	var st slackState
	if err := json.Unmarshal(payload, &st); err != nil || st.Version != slackStateVersion || st.Nonce == "" || st.ExpiresAt <= 0 {
		return "", errSlackStateInvalid
	}
	if !s.Now().Before(time.Unix(st.ExpiresAt, 0)) {
		return "", errSlackStateExpired
	}
	return st.Nonce, nil
}

// slackAccess is the part of oauth.v2.access the callback keeps.
type slackAccess struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
	Team  struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"team"`
	IncomingWebhook struct {
		URL       string `json:"url"`
		Channel   string `json:"channel"`
		ChannelID string `json:"channel_id"`
	} `json:"incoming_webhook"`
}

func (s *Service) exchangeSlackCode(ctx context.Context, code string) (slackAccess, error) {
	form := url.Values{}
	form.Set("client_id", s.SlackApp.ClientID)
	form.Set("client_secret", s.SlackApp.ClientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", s.SlackApp.CallbackURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.SlackApp.base()+"/api/oauth.v2.access", strings.NewReader(form.Encode()))
	if err != nil {
		return slackAccess{}, errSlackExchange
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.SlackApp.client().Do(req)
	if err != nil {
		return slackAccess{}, errSlackExchange
	}
	defer func() { _ = resp.Body.Close() }()
	var out slackAccess
	if err := json.NewDecoder(io.LimitReader(resp.Body, slackBodyMax)).Decode(&out); err != nil || resp.StatusCode != http.StatusOK || !out.OK {
		return slackAccess{}, errSlackExchange
	}
	return out, nil
}

// checkSlackWebhook accepts only an https URL on hooks.slack.com.
func checkSlackWebhook(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != slackHookHost || u.User != nil || u.Port() != "" {
		return errSlackBadWebhook
	}
	return nil
}

// connectSlackFromCallback finishes a connect. The caller is the signed-in
// browser session ctx carries. The attempt is consumed first, so a replay
// finds nothing; the caller must be who started it, and is decided again as
// it is now: still an Admin and meeting the workspace's login requirements. A
// webhook not under https://hooks.slack.com/ stores nothing. The URL is never
// in an error.
func (s *Service) connectSlackFromCallback(ctx context.Context, stateToken, code string) error {
	if !s.slackConfigured() {
		return slackUnavailable()
	}
	nonce, err := s.verifySlackState(stateToken)
	if err != nil {
		return err
	}
	caller, err := core.RequireBrowserSession(ctx, CodeSlackSessionRequired, "sign in to bex before completing the Slack connection")
	if err != nil {
		return err
	}
	txn, err := s.SlackStore.ConsumeSlackConnectTransaction(ctx, nonce)
	if errors.Is(err, store.ErrNotFound) {
		return errSlackStateExpired
	}
	if err != nil {
		return err
	}
	if txn.Subject != caller.Subject {
		return errSlackWrongUser
	}
	if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(txn.TenantID)); err != nil {
		return err
	}
	if strings.TrimSpace(code) == "" {
		return errSlackExchange
	}
	access, err := s.exchangeSlackCode(ctx, code)
	if err != nil {
		return err
	}
	if err := checkSlackWebhook(access.IncomingWebhook.URL); err != nil {
		return err
	}
	if access.Team.ID == "" || access.IncomingWebhook.ChannelID == "" {
		return errSlackBadWebhook
	}
	if err := s.Secret.Put(ctx, SlackSecretPath(txn.TenantID), map[string]string{SlackSecretKey: access.IncomingWebhook.URL}); err != nil {
		return errors.New("could not store the Slack connection")
	}
	return s.SlackStore.UpsertNotificationSlackConnection(ctx, store.NotificationSlackConnection{
		WorkspaceID: txn.TenantID, TeamID: access.Team.ID, TeamName: access.Team.Name,
		ChannelID: access.IncomingWebhook.ChannelID, ChannelName: strings.TrimPrefix(access.IncomingWebhook.Channel, "#"),
		CreatedBy: txn.Subject,
	})
}

// slackCallbackCode maps a callback refusal to the fixed code the page shows.
func slackCallbackCode(err error) string {
	var coded *core.CodedError
	switch {
	// Signing in again, with a method the workspace allows, is the remedy for
	// both: matched before the generic forbidden below.
	case errors.As(err, &coded) && coded.Code == CodeSlackSessionRequired, core.IsLoginRefusal(err):
		return "login_required"
	case errors.Is(err, errSlackStateInvalid):
		return "invalid_state"
	case errors.Is(err, errSlackStateExpired):
		return "expired_state"
	case errors.Is(err, errSlackWrongUser):
		return "wrong_user"
	case errors.Is(err, errSlackBadWebhook):
		return "bad_webhook"
	case errors.Is(err, errSlackExchange):
		return "slack_error"
	case errors.Is(err, core.ErrForbidden):
		return "not_admin"
	case errors.Is(err, core.ErrUnavailable):
		return "unavailable"
	}
	return "failed"
}

// DisconnectSlack removes the workspace's Slack destination: Admin only. The
// OpenBao entry goes first, then the row. Disconnecting a workspace with no
// connection succeeds.
func (s *Service) DisconnectSlack(ctx context.Context, ownerID string) error {
	ws, err := s.AuthorizeWorkspaceAs(ctx, AuditVerbSlackDisconnect, core.RelCanManage, ownerID)
	if err != nil {
		return err
	}
	if s.SlackStore == nil || s.Secret == nil {
		return slackUnavailable()
	}
	if err := s.Secret.Delete(ctx, SlackSecretPath(ws)); err != nil {
		return errors.New("could not remove the Slack connection")
	}
	_, err = s.SlackStore.DeleteNotificationSlackConnection(ctx, ws)
	return err
}

// SlackPurger removes a workspace's Slack webhook from OpenBao before its row
// is deleted; the database cascade removes the connection.
type SlackPurger struct{ Secret core.SecretKV }

// PurgeWorkspace is an internal operation without caller authorization. It is
// idempotent: deleting an absent path succeeds.
func (p *SlackPurger) PurgeWorkspace(ctx context.Context, tenantID string) error {
	if p == nil || p.Secret == nil {
		return nil
	}
	if err := p.Secret.Delete(ctx, SlackSecretPath(tenantID)); err != nil {
		return fmt.Errorf("delete slack webhook: %w", err)
	}
	return nil
}

// RegisterSlackREST mounts the Slack callback, the only REST route Slack
// itself calls, plus the Admin connect and disconnect bex extensions.
func (s *Service) RegisterSlackREST(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/notification-settings/owners/{ownerId}/slack", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.StartSlackConnect(r.Context(), r.PathValue("ownerId"))
	}))
	mux.HandleFunc("DELETE /v1/notification-settings/owners/{ownerId}/slack", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return map[string]bool{"disconnected": true}, s.DisconnectSlack(r.Context(), r.PathValue("ownerId"))
	}))
	mux.HandleFunc("GET "+SlackCallbackPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var err error
		if q.Get("error") != "" {
			err = errSlackExchange
		} else {
			err = s.connectSlackFromCallback(r.Context(), q.Get("state"), q.Get("code"))
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		code := ""
		if err != nil {
			code = slackCallbackCode(err)
		}
		if location := s.slackReturnURL(code); location != "" {
			http.Redirect(w, r, location, http.StatusFound)
			return
		}
		if err != nil {
			core.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": "Slack was not connected", "message": "Slack was not connected", "id": "bad_request", "code": code})
			return
		}
		core.WriteJSON(w, http.StatusOK, map[string]bool{"connected": true})
	})
}

// slackReturnURL is the Workspace Settings → Notifications card the callback
// sends the browser back to, carrying one fixed result flag: slack=connected or
// slack_error=<code>.
func (s *Service) slackReturnURL(errCode string) string {
	if s.DashboardBaseURL == "" {
		return ""
	}
	u, err := url.Parse(strings.TrimRight(s.DashboardBaseURL, "/") + "/workspace/settings")
	if err != nil {
		return ""
	}
	u.Fragment = "notifications"
	q := u.Query()
	if errCode == "" {
		q.Set("slack", "connected")
	} else {
		q.Set("slack_error", errCode)
	}
	u.RawQuery = q.Encode()
	return u.String()
}
