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
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/signins"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const testPushToken = "ExponentPushToken[secret-device-capability]"

type auditRecorder struct {
	mu     sync.Mutex
	events []core.AuditEvent
}

func (r *auditRecorder) Record(_ context.Context, ev core.AuditEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, ev)
	return nil
}

func subscriptionService(st NotificationsStore, ws core.WorkspaceResolver, audit core.AuditSink) *Service {
	return &Service{Base: &core.Base{Workspace: ws, Audit: audit, PlatformClients: coretest.PlatformClients{"bex-mobile": true}}, Store: st}
}

func identity(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: subject, Method: "oauth2", Human: true, ClientID: "bex-mobile", PlatformClient: true,
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite + " " + core.ScopeSensitive,
	})
}

func TestDeviceSubscriptionRegisterReplaceAndLogoutRevocation(t *testing.T) {
	st := newFakeStore()
	audit := &auditRecorder{}
	svc := subscriptionService(st, fakeWorkspace{"alice": "tea-a"}, audit)
	ctx := identity("alice")

	created, err := svc.RegisterDeviceSubscription(ctx, RegisterDeviceInput{
		DeviceID: " device-ios ", SessionID: " session-a ", Provider: " EXPO ", Platform: " IOS ", Token: " " + testPushToken + " ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.DeviceID != "device-ios" || created.Provider != "expo" || created.Platform != "ios" {
		t.Fatalf("normalized subscription = %+v", created)
	}
	encoded, _ := json.Marshal(created)
	if strings.Contains(string(encoded), "secret-device-capability") || strings.Contains(string(encoded), "token") {
		t.Fatalf("public subscription leaked token material: %s", encoded)
	}

	replaced, err := svc.RegisterDeviceSubscription(ctx, RegisterDeviceInput{
		DeviceID: "device-ios", SessionID: "session-a", Provider: "expo", Platform: "ios", Token: "ExponentPushToken[rotated]",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !replaced.CreatedAt.Equal(created.CreatedAt) || replaced.LastRegisteredAt.Before(created.LastRegisteredAt) {
		t.Fatalf("replacement timestamps created=%s/%s registered=%s/%s", created.CreatedAt, replaced.CreatedAt, created.LastRegisteredAt, replaced.LastRegisteredAt)
	}
	listed, err := svc.ListDeviceSubscriptions(ctx)
	if err != nil || len(listed) != 1 || listed[0].DeviceID != "device-ios" {
		t.Fatalf("own devices = %+v err=%v", listed, err)
	}

	count, err := svc.RevokeDeviceSubscriptions(ctx)
	if err != nil || count != 1 {
		t.Fatalf("logout revoke = %d err=%v", count, err)
	}
	if count, err = svc.RevokeDeviceSubscriptions(ctx); err != nil || count != 0 {
		t.Fatalf("idempotent logout revoke = %d err=%v", count, err)
	}
	listed, _ = svc.ListDeviceSubscriptions(ctx)
	if len(listed) != 0 {
		t.Fatalf("devices after logout = %+v", listed)
	}
	for _, ev := range audit.events {
		if strings.Contains(ev.Verb+ev.Resource+ev.Target, "ExponentPushToken") || strings.Contains(ev.Verb+ev.Resource+ev.Target, "rotated") {
			t.Fatalf("audit leaked token: %+v", ev)
		}
	}
}

func TestDeviceSubscriptionsIsolateSubjectAndWorkspace(t *testing.T) {
	st := newFakeStore()
	ws := coretest.Members{"alice": {"tea-a", "tea-b"}, "bob": {"tea-a"}}
	svc := subscriptionService(st, ws, nil)
	alice := identity("alice")
	bob := identity("bob")

	register := func(ctx context.Context, deviceID, token string) {
		t.Helper()
		if _, err := svc.RegisterDeviceSubscription(ctx, RegisterDeviceInput{
			DeviceID: deviceID, SessionID: "session-a", Provider: "expo", Platform: "android", Token: token,
		}); err != nil {
			t.Fatal(err)
		}
	}
	register(alice, "alice-a", "ExponentPushToken[alice-a]")
	register(core.WithWorkspace(alice, "tea-b"), "alice-b", "ExponentPushToken[alice-b]")
	register(bob, "bob-a", "ExponentPushToken[bob-a]")

	assertDevices := func(ctx context.Context, want string) {
		t.Helper()
		got, err := svc.ListDeviceSubscriptions(ctx)
		if err != nil || len(got) != 1 || got[0].DeviceID != want {
			t.Fatalf("devices for %s = %+v err=%v", want, got, err)
		}
	}
	assertDevices(alice, "alice-a")
	assertDevices(core.WithWorkspace(alice, "tea-b"), "alice-b")
	assertDevices(bob, "bob-a")

	// Bob cannot probe/revoke Alice's device even inside the shared workspace.
	changed, err := svc.UnregisterDeviceSubscription(bob, "alice-a")
	if err != nil || changed {
		t.Fatalf("cross-subject revoke changed=%v err=%v", changed, err)
	}
	assertDevices(alice, "alice-a")
}

// w5/m115: unregistering by device id with no ownerId reaches the device the
// caller registered in a workspace other than their default, instead of
// answering false and leaving it active. Another subject's device stays out of
// reach either way.
func TestUnregisterDeviceRoutesToTheDevicesOwnWorkspace(t *testing.T) {
	st := newFakeStore()
	svc := subscriptionService(st, coretest.Members{"alice": {"tea-a", "tea-b"}, "bob": {"tea-b"}}, nil)
	alice := identity("alice") // default tea-a
	if _, err := svc.RegisterDeviceSubscription(core.WithWorkspace(alice, "tea-b"), RegisterDeviceInput{
		DeviceID: "alice-phone", SessionID: "session-a", Provider: "expo", Platform: "ios", Token: "ExponentPushToken[alice-phone]",
	}); err != nil {
		t.Fatal(err)
	}
	if changed, err := svc.UnregisterDeviceSubscription(identity("bob"), "alice-phone"); err != nil || changed {
		t.Fatalf("another subject's unregister = %v, %v; want false", changed, err)
	}
	if changed, err := svc.UnregisterDeviceSubscription(alice, "alice-phone"); err != nil || !changed {
		t.Fatalf("unregister without ownerId = %v, %v; want the tea-b device revoked", changed, err)
	}
	if got, _ := svc.ListDeviceSubscriptions(core.WithWorkspace(alice, "tea-b")); len(got) != 0 {
		t.Fatalf("tea-b devices after unregister = %+v", got)
	}
}

// w5/m1156: sign-out ends what one phone registered during one login session,
// in every workspace, and nothing else.
func TestRevokeDeviceSessionReachesEveryWorkspaceOfThatSessionOnly(t *testing.T) {
	audit := &auditRecorder{}
	svc := subscriptionService(newFakeStore(), coretest.Members{"alice": {"tea-a", "tea-b", "tea-c"}, "bob": {"tea-a"}}, audit)
	alice, bob := identity("alice"), identity("bob")
	tokens := 0
	register := func(ctx context.Context, workspace, device, session string) {
		t.Helper()
		tokens++ // one token is active in one row only
		if _, err := svc.RegisterDeviceSubscription(core.WithWorkspace(ctx, workspace), RegisterDeviceInput{
			DeviceID: device, SessionID: session, Provider: "expo", Platform: "ios",
			Token: fmt.Sprintf("ExponentPushToken[%d]", tokens),
		}); err != nil {
			t.Fatal(err)
		}
	}
	register(alice, "tea-a", "phone", "old")
	register(alice, "tea-b", "phone", "old")
	register(alice, "tea-c", "phone", "new") // signed in again before the late call
	register(alice, "tea-a", "tablet", "old")
	register(bob, "tea-a", "phone", "old")
	audit.events = nil

	if n, err := svc.RevokeDeviceSession(alice, " phone ", " old "); err != nil || n != 2 {
		t.Fatalf("revoke = %d, %v; want both workspaces", n, err)
	}
	var audited []string
	for _, ev := range audit.events {
		if ev.Verb != auditRevokeSession || ev.Target != "notification-device:phone" {
			t.Errorf("audit event = %+v", ev)
		}
		audited = append(audited, ev.Resource)
	}
	if want := []string{core.WorkspaceObject("tea-a"), core.WorkspaceObject("tea-b")}; !slices.Equal(audited, want) {
		t.Errorf("audited workspaces = %v, want %v", audited, want)
	}
	for _, left := range []struct {
		who       context.Context
		workspace string
		devices   int
	}{{alice, "tea-a", 1}, {alice, "tea-b", 0}, {alice, "tea-c", 1}, {bob, "tea-a", 1}} {
		got, err := svc.ListDeviceSubscriptions(core.WithWorkspace(left.who, left.workspace))
		if err != nil || len(got) != left.devices {
			t.Errorf("%s devices = %+v, %v; want %d", left.workspace, got, err, left.devices)
		}
	}
	if n, err := svc.RevokeDeviceSession(alice, "phone", "old"); err != nil || n != 0 {
		t.Errorf("a repeated revoke = %d, %v; want 0", n, err)
	}
}

func TestRevokeDeviceSessionReachesAWorkspaceTheCallerLeft(t *testing.T) {
	st := newFakeStore()
	in := RegisterDeviceInput{DeviceID: "phone", SessionID: "session", Provider: "expo", Platform: "ios", Token: testPushToken}
	member := subscriptionService(st, fakeWorkspace{"alice": "tea-a"}, nil)
	if _, err := member.RegisterDeviceSubscription(identity("alice"), in); err != nil {
		t.Fatal(err)
	}
	left := subscriptionService(st, fakeWorkspace{"alice": "tea-b"}, nil)
	if n, err := left.RevokeDeviceSession(identity("alice"), "phone", "session"); err != nil || n != 1 {
		t.Fatalf("revoke after leaving = %d, %v; want 1", n, err)
	}
}

func TestRevokeDeviceSessionRefusals(t *testing.T) {
	svc := subscriptionService(newFakeStore(), fakeWorkspace{"alice": "tea-a"}, nil)
	narrowed := core.WithIdentity(context.Background(), core.Identity{
		Subject: "alice", Method: core.MethodOAuth2, Human: true, ClientID: "bex-mobile", CanonicalScopes: "openid",
	})
	for name, test := range map[string]struct {
		ctx             context.Context
		device, session string
		want            error
	}{
		"no identity":      {context.Background(), "phone", "session", core.ErrForbidden},
		"no capability":    {narrowed, "phone", "session", core.ErrForbidden},
		"malformed device": {identity("alice"), "bad id", "session", core.ErrBadRequest},
		"malformed login":  {identity("alice"), "phone", "", core.ErrBadRequest},
	} {
		if _, err := svc.RevokeDeviceSession(test.ctx, test.device, test.session); !errors.Is(err, test.want) {
			t.Errorf("%s: error = %v, want %v", name, err, test.want)
		}
	}
}

func TestDeviceTokenAccountSwitchRevokesPriorOwner(t *testing.T) {
	st := newFakeStore()
	svc := subscriptionService(st, fakeWorkspace{"alice": "tea-a", "bob": "tea-a"}, nil)
	input := RegisterDeviceInput{DeviceID: "shared-device", SessionID: "session-a", Provider: "expo", Platform: "ios", Token: testPushToken}
	if _, err := svc.RegisterDeviceSubscription(identity("alice"), input); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterDeviceSubscription(identity("bob"), input); err != nil {
		t.Fatal(err)
	}
	alice, _ := svc.ListDeviceSubscriptions(identity("alice"))
	bob, _ := svc.ListDeviceSubscriptions(identity("bob"))
	if len(alice) != 0 || len(bob) != 1 {
		t.Fatalf("account switch devices alice=%+v bob=%+v", alice, bob)
	}
}

func TestDeviceRegistrationValidationIsBoundedAndRedacted(t *testing.T) {
	svc := subscriptionService(newFakeStore(), fakeWorkspace{"alice": "tea-a"}, nil)
	ctx := identity("alice")
	for name, input := range map[string]RegisterDeviceInput{
		"device":         {DeviceID: strings.Repeat("d", maxDeviceIDBytes+1), SessionID: "session-a", Provider: "expo", Platform: "ios", Token: testPushToken},
		"device control": {DeviceID: "device\ninjected", SessionID: "session-a", Provider: "expo", Platform: "ios", Token: testPushToken},
		"session":        {DeviceID: "device", SessionID: "bad session", Provider: "expo", Platform: "ios", Token: testPushToken},
		"provider":       {DeviceID: "device", SessionID: "session-a", Provider: "apns", Platform: "ios", Token: testPushToken},
		"platform":       {DeviceID: "device", SessionID: "session-a", Provider: "expo", Platform: "web", Token: testPushToken},
		"token":          {DeviceID: "device", SessionID: "session-a", Provider: "expo", Platform: "ios", Token: strings.Repeat("s", maxPushTokenBytes+1)},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svc.RegisterDeviceSubscription(ctx, input)
			if !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("error = %v, want bad request", err)
			}
			if strings.Contains(err.Error(), input.Token) && len(input.Token) > 0 {
				t.Fatalf("error leaked token: %v", err)
			}
		})
	}
}

type registrationErrorStore struct {
	NotificationsStore
	err error
}

func (s registrationErrorStore) UpsertDevicePushSubscription(context.Context, store.DevicePushSubscription) (store.DevicePushSubscription, error) {
	return store.DevicePushSubscription{}, s.err
}

func TestDeviceRegistrationMapsQuotaErrors(t *testing.T) {
	for _, test := range []struct {
		err  error
		code string
	}{
		{store.ErrPushDeviceSubjectLimit, "PUSH_DEVICE_SUBJECT_LIMIT"},
		{store.ErrPushDeviceWorkspaceLimit, "PUSH_DEVICE_WORKSPACE_LIMIT"},
	} {
		base := newFakeStore()
		svc := subscriptionService(registrationErrorStore{NotificationsStore: base, err: test.err}, fakeWorkspace{"alice": "tea-a"}, nil)
		_, err := svc.RegisterDeviceSubscription(identity("alice"), RegisterDeviceInput{
			DeviceID: "device", SessionID: "session-a", Provider: "expo", Platform: "ios", Token: testPushToken,
		})
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != test.code || !errors.Is(err, core.ErrConflict) {
			t.Fatalf("quota error = %#v, want conflict code %s", err, test.code)
		}
	}
}

func TestPushAvailabilityDisablesRegistrationButNotCleanup(t *testing.T) {
	available := false
	st := newFakeStore()
	svc := subscriptionService(st, fakeWorkspace{"alice": "tea-a"}, nil)
	svc.PushAvailable = &available
	ctx := identity("alice")

	got, err := svc.IsPushAvailable(ctx)
	if err != nil || got {
		t.Fatalf("IsPushAvailable() = (%v, %v), want false", got, err)
	}
	_, err = svc.RegisterDeviceSubscription(ctx, RegisterDeviceInput{
		DeviceID: "device", SessionID: "session-a", Provider: "expo", Platform: "ios", Token: testPushToken,
	})
	if !errors.Is(err, core.ErrPushUnavailable) {
		t.Fatalf("RegisterDeviceSubscription() error = %v, want push unavailable", err)
	}
	if count, cleanupErr := svc.RevokeDeviceSubscriptions(ctx); cleanupErr != nil || count != 0 {
		t.Fatalf("cleanup while disabled = (%d, %v)", count, cleanupErr)
	}
}

func TestWebPushRegistrationIsSecretFreeAndIndependentOfExpo(t *testing.T) {
	st := newFakeStore()
	audit := &auditRecorder{}
	svc := subscriptionService(st, fakeWorkspace{"alice": "tea-a"}, audit)
	ctx := identity("alice")
	webOn := true
	expoOff := false
	svc.WebPushAvailable = &webOn
	svc.PushAvailable = &expoOff

	ua, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p256dh := base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes())
	auth := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{3}, 16))
	endpoint := "https://fcm.googleapis.com/fcm/send/secret-endpoint"

	created, err := svc.RegisterWebPushSubscription(ctx, RegisterWebPushInput{
		BrowserID: "wp-browser", Endpoint: endpoint, P256dh: p256dh, Auth: auth,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(created)
	if strings.Contains(string(raw), "secret-endpoint") || strings.Contains(string(raw), p256dh) || strings.Contains(string(raw), `"auth"`) {
		t.Fatalf("webpush view leaked capability: %s", raw)
	}
	listed, err := svc.ListWebPushSubscriptions(ctx)
	if err != nil || len(listed) != 1 || listed[0].BrowserID != "wp-browser" {
		t.Fatalf("list = %+v err=%v", listed, err)
	}
	changed, err := svc.UnregisterWebPushSubscription(ctx, "wp-browser")
	if err != nil || !changed {
		t.Fatalf("unregister = (%v, %v)", changed, err)
	}
}

// A browser's registration keeps the Kratos session of its latest request, and
// shows it to nobody. A caller without one registers all the same.
func TestWebPushRegistrationKeepsItsSession(t *testing.T) {
	st := newFakeStore()
	audit := &auditRecorder{}
	svc := subscriptionService(st, fakeWorkspace{"alice": "tea-a"}, audit)
	webOn := true
	svc.WebPushAvailable = &webOn
	browser := testBrowser(t)
	for _, session := range []string{"sess-one", "sess-two", ""} {
		ctx := identity("alice")
		if session != "" {
			ctx = signins.WithSessionID(ctx, session)
		}
		view, err := svc.RegisterWebPushSubscription(ctx, browser)
		if err != nil {
			t.Fatal(err)
		}
		row := st.browsers[[3]string{"tea-a", "alice", browser.BrowserID}]
		if row.SessionID != session || len(st.browsers) != 1 {
			t.Errorf("stored session %q in %d rows, want %q in one", row.SessionID, len(st.browsers), session)
		}
		listed, err := svc.ListWebPushSubscriptions(ctx)
		if err != nil {
			t.Fatal(err)
		}
		shown, _ := json.Marshal([]any{view, listed, row, audit.events})
		if bytes.Contains(shown, []byte("sess-")) {
			t.Errorf("the session is shown: %s", shown)
		}
	}
}

func TestWebPushAvailabilityDisablesRegistrationIndependently(t *testing.T) {
	off := false
	svc := subscriptionService(newFakeStore(), fakeWorkspace{"alice": "tea-a"}, nil)
	svc.WebPushAvailable = &off
	ctx := identity("alice")
	got, err := svc.IsWebPushAvailable(ctx)
	if err != nil || got {
		t.Fatalf("IsWebPushAvailable = (%v, %v)", got, err)
	}
	_, err = svc.RegisterWebPushSubscription(ctx, RegisterWebPushInput{
		BrowserID: "wp-browser", Endpoint: "https://fcm.googleapis.com/fcm/send/x",
		P256dh: "BNxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
		Auth:   "dGVzdGF1dGhzZWNyZXQxNg",
	})
	if !errors.Is(err, core.ErrWebPushUnavailable) {
		t.Fatalf("register error = %v, want webpush unavailable", err)
	}
}

// A push-subscription write leaves one audit row naming the acting credential
// and its OAuth grant; an unregister or revoke that found nothing leaves none.
func TestPushSubscriptionAuditRecordsOnlyLandedWrites(t *testing.T) {
	audit := &auditRecorder{}
	svc := subscriptionService(newFakeStore(), fakeWorkspace{"alice": "tea-a"}, audit)
	const audience = "https://api.example.test"
	ctx := core.WithIdentity(context.Background(), core.Identity{
		Subject: "alice", AuditSubject: "alice-credential", Method: core.MethodOAuth2, Human: true,
		ClientID: "bex-mobile", PlatformClient: true, AcceptedAudience: audience,
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite + " " + core.ScopeSensitive,
	})

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	registerDevice := func() (any, error) {
		_, err := svc.RegisterDeviceSubscription(ctx, RegisterDeviceInput{
			DeviceID: "phone", SessionID: "session-a", Provider: "expo", Platform: "ios", Token: testPushToken,
		})
		return nil, err
	}
	unregisterDevice := func() (any, error) { return svc.UnregisterDeviceSubscription(ctx, "phone") }
	revokeDevices := func() (any, error) { return svc.RevokeDeviceSubscriptions(ctx) }
	registerBrowser := func() (any, error) {
		_, err := svc.RegisterWebPushSubscription(ctx, RegisterWebPushInput{
			BrowserID: "browser", Endpoint: "https://fcm.googleapis.com/fcm/send/x",
			P256dh: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
			Auth:   base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{3}, 16)),
		})
		return nil, err
	}
	unregisterBrowser := func() (any, error) { return svc.UnregisterWebPushSubscription(ctx, "browser") }

	for _, step := range []struct {
		name         string
		call         func() (any, error)
		want         any
		verb, target string // both "" when no row is expected
	}{
		{"unregister unknown device", unregisterDevice, false, "", ""},
		{"revoke no devices", revokeDevices, int64(0), "", ""},
		{"unregister unknown browser", unregisterBrowser, false, "", ""},
		{"register device", registerDevice, nil, auditRegisterDevice, "notification-device:phone"},
		{"unregister device", unregisterDevice, true, auditUnregisterDevice, "notification-device:phone"},
		{"unregister device again", unregisterDevice, false, "", ""},
		{"register device again", registerDevice, nil, auditRegisterDevice, "notification-device:phone"},
		{"revoke devices", revokeDevices, int64(1), auditRevokeDevices, "notification-device:all"},
		{"revoke devices again", revokeDevices, int64(0), "", ""},
		{"register browser", registerBrowser, nil, auditRegisterWebPush, "notification-device:browser"},
		{"unregister browser", unregisterBrowser, true, auditUnregisterWebPush, "notification-device:browser"},
		{"unregister browser again", unregisterBrowser, false, "", ""},
	} {
		audit.events = nil
		if got, err := step.call(); err != nil || got != step.want {
			t.Fatalf("%s = (%v, %v), want %v", step.name, got, err, step.want)
		}
		if step.verb == "" {
			if len(audit.events) != 0 {
				t.Errorf("%s: recorded %+v, want no row", step.name, audit.events)
			}
			continue
		}
		if len(audit.events) != 1 {
			t.Fatalf("%s: recorded %d rows, want 1: %+v", step.name, len(audit.events), audit.events)
		}
		ev := audit.events[0]
		if ev.Verb != step.verb || ev.Target != step.target || ev.Resource != core.WorkspaceObject("tea-a") ||
			ev.Outcome != core.AuditAllowed || ev.Relation != core.RelCanView || ev.At.IsZero() {
			t.Errorf("%s: event = %+v", step.name, ev)
		}
		if ev.Caller != "alice-credential" || ev.CallerMethod != core.MethodOAuth2 {
			t.Errorf("%s: actor = %q via %q", step.name, ev.Caller, ev.CallerMethod)
		}
		if ev.OAuthClientID != "bex-mobile" || ev.OAuthAudience != audience ||
			!slices.Equal(ev.OAuthScopes, []string{core.ScopeRead, core.ScopeWrite, core.ScopeSensitive}) {
			t.Errorf("%s: OAuth provenance = %q %q %q", step.name, ev.OAuthClientID, ev.OAuthAudience, ev.OAuthScopes)
		}
	}
}
