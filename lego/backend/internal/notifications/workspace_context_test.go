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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/graphql-go/graphql"
)

func TestNotificationGraphQLSelectedWorkspace(t *testing.T) {
	svc, st, ctx, defaultID, _ := inboxFixture(t)
	svc.Base.Workspace = coretest.Members{"alice": {"tea-a", "tea-b"}, "bob": {"tea-b"}}
	selectedID := ids.Derive(ids.Event, "selected-workspace")
	row := st.push[[2]string{"tea-a", "alice"}][0]
	row.TenantID, row.EventID = "tea-b", selectedID
	st.push[[2]string{"tea-b", "alice"}] = []store.PushNotification{row}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	run := func(c context.Context, query string) map[string]any {
		t.Helper()
		result := graphql.Do(graphql.Params{Schema: schema, Context: c, RequestString: query})
		if len(result.Errors) > 0 {
			t.Fatalf("query failed: %v", result.Errors)
		}
		return result.Data.(map[string]any)
	}
	data := run(ctx, `{ selected: notificationInbox(ownerId:"tea-b") { id } defaultInbox: notificationInbox { id } unreadPushNotificationCount(ownerId:"tea-b") }`)
	selected := data["selected"].([]any)
	if len(selected) != 1 || selected[0].(map[string]any)["id"] != selectedID {
		t.Fatalf("wrong selected inbox: %v", selected)
	}
	if len(data["defaultInbox"].([]any)) != 2 || data["unreadPushNotificationCount"] != 1 {
		t.Fatalf("default or count drift: %v", data)
	}
	if run(ctx, fmt.Sprintf(`mutation { markPushNotificationRead(ownerId:"tea-b", id:%q) }`, defaultID))["markPushNotificationRead"] != false {
		t.Fatal("changed default workspace item through selected context")
	}
	if run(ctx, fmt.Sprintf(`mutation { markPushNotificationRead(ownerId:"tea-b", id:%q) }`, selectedID))["markPushNotificationRead"] != true {
		t.Fatal("selected item not marked read")
	}
	if run(ctx, `{ unreadPushNotificationCount(ownerId:"tea-b") }`)["unreadPushNotificationCount"] != 0 {
		t.Fatal("selected badge did not update")
	}
	if run(ctx, `{ unreadPushNotificationCount }`)["unreadPushNotificationCount"] != 1 {
		t.Fatal("selected mark-read changed default badge")
	}
	bob := core.WithIdentity(context.Background(), core.Identity{Subject: "bob", Method: core.MethodSession, Human: true})
	if run(bob, fmt.Sprintf(`mutation { markPushNotificationRead(ownerId:"tea-b", id:%q) }`, selectedID))["markPushNotificationRead"] != false {
		t.Fatal("caller boundary crossed")
	}
	run(ctx, `mutation { registerNotificationDeviceSubscription(ownerId:"tea-b", deviceId:"phone-b", sessionId:"session", provider:"expo", platform:"ios", token:"ExponentPushToken[synthetic]") { deviceId } }`)
	data = run(ctx, `{ selected: notificationDeviceSubscriptions(ownerId:"tea-b") { deviceId } defaultDevices: notificationDeviceSubscriptions { deviceId } pushNotificationsAvailable(ownerId:"tea-b") }`)
	if len(data["selected"].([]any)) != 1 || len(data["defaultDevices"].([]any)) != 0 {
		t.Fatalf("device workspace mismatch: %v", data)
	}
	if run(ctx, `mutation { unregisterNotificationDeviceSubscription(ownerId:"tea-a", deviceId:"phone-b") }`)["unregisterNotificationDeviceSubscription"] != false {
		t.Fatal("an explicit other workspace changed the tea-b registration")
	}
	// No ownerId: the device's own workspace (w5/m115).
	if run(ctx, `mutation { unregisterNotificationDeviceSubscription(deviceId:"phone-b") }`)["unregisterNotificationDeviceSubscription"] != true {
		t.Fatal("unregister without ownerId did not reach the tea-b registration")
	}
	run(ctx, fmt.Sprintf(`mutation { updatePushNotificationSettings(ownerId:"tea-b", %s) { timeZone } }`, gqlPushSettingsArg))
	data = run(ctx, `{ selected: pushNotificationSettings(ownerId:"tea-b") { timeZone } defaultSettings: pushNotificationSettings { timeZone } }`)
	if data["selected"].(map[string]any)["timeZone"] != "Asia/Tokyo" || data["defaultSettings"].(map[string]any)["timeZone"] != "UTC" {
		t.Fatalf("push settings workspace mismatch: %v", data)
	}
	browser := testBrowser(t)
	registerBrowser := fmt.Sprintf(`mutation { registerNotificationWebPushSubscription(ownerId:%%q, browserId:%q, endpoint:%q, p256dh:%q, auth:%q) { browserId } }`,
		browser.BrowserID, browser.Endpoint, browser.P256dh, browser.Auth)
	run(ctx, fmt.Sprintf(registerBrowser, "tea-b"))
	data = run(ctx, `{ selected: notificationWebPushSubscriptions(ownerId:"tea-b") { browserId } defaultBrowsers: notificationWebPushSubscriptions { browserId } }`)
	if len(data["selected"].([]any)) != 1 || len(data["defaultBrowsers"].([]any)) != 0 {
		t.Fatalf("browser workspace mismatch: %v", data)
	}
	if run(ctx, `mutation { unregisterNotificationWebPushSubscription(ownerId:"tea-a", browserId:"browser-b") }`)["unregisterNotificationWebPushSubscription"] != false {
		t.Fatal("an explicit other workspace changed the tea-b browser")
	}
	if run(ctx, `mutation { unregisterNotificationWebPushSubscription(browserId:"browser-b") }`)["unregisterNotificationWebPushSubscription"] != true {
		t.Fatal("unregister without ownerId did not reach the tea-b browser")
	}
	// Registered in both, one can go alone, and no ownerId is both.
	browsers := `{ a: notificationWebPushSubscriptions(ownerId:"tea-a") { browserId } b: notificationWebPushSubscriptions(ownerId:"tea-b") { browserId } }`
	for _, tt := range []struct {
		unregister string
		a, b       int
	}{
		{`mutation { unregisterNotificationWebPushSubscription(ownerId:"tea-b", browserId:"browser-b") }`, 1, 0},
		{`mutation { unregisterNotificationWebPushSubscription(browserId:"browser-b") }`, 0, 0},
	} {
		run(ctx, fmt.Sprintf(registerBrowser, "tea-a"))
		run(ctx, fmt.Sprintf(registerBrowser, "tea-b"))
		if data = run(ctx, browsers); len(data["a"].([]any)) != 1 || len(data["b"].([]any)) != 1 {
			t.Fatalf("one browser in two workspaces = %v", data)
		}
		if run(ctx, tt.unregister)["unregisterNotificationWebPushSubscription"] != true {
			t.Fatalf("%s revoked nothing", tt.unregister)
		}
		if data = run(ctx, browsers); len(data["a"].([]any)) != tt.a || len(data["b"].([]any)) != tt.b {
			t.Fatalf("after %s: %v", tt.unregister, data)
		}
	}
	for _, query := range []string{
		`{ pushNotificationSettings(ownerId:%q) { timeZone } }`,
		`{ notificationWebPushSubscriptions(ownerId:%q) { browserId } }`,
		`mutation { updatePushNotificationSettings(ownerId:%q, ` + gqlPushSettingsArg + `) { timeZone } }`,
		registerBrowser,
		`mutation { unregisterNotificationWebPushSubscription(ownerId:%q, browserId:"browser-b") }`,
		`{ pushNotificationsAvailable(ownerId:%q) }`,
		`{ webPushAvailable(ownerId:%q) }`,
		`{ webPushVapidPublicKey(ownerId:%q) }`,
		`mutation { revokeNotificationDeviceSubscriptions(ownerId:%q) }`,
		`{ notificationDeviceSubscriptions(ownerId:%q) { deviceId } }`,
		`{ notificationInbox(ownerId:%q) { id } }`,
		`{ unreadPushNotificationCount(ownerId:%q) }`,
		fmt.Sprintf(`mutation { markPushNotificationRead(ownerId:%%q,id:%q) }`, selectedID),
		`mutation { unregisterNotificationDeviceSubscription(ownerId:%q,deviceId:"phone-b") }`,
		`mutation { registerNotificationDeviceSubscription(ownerId:%q,deviceId:"phone-b",sessionId:"session",provider:"expo",platform:"ios",token:"ExponentPushToken[synthetic]") {deviceId} }`,
	} {
		result := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: fmt.Sprintf(query, "tea-foreign")})
		if len(result.Errors) == 0 || !strings.Contains(strings.ToLower(result.Errors[0].Message), "forbidden") {
			t.Fatalf("nonmember workspace must be forbidden: %s: %v", query, result.Errors)
		}
	}
}

func TestNotificationRESTSelectedWorkspace(t *testing.T) {
	svc, st, ctx, defaultID, _ := inboxFixture(t)
	svc.Base.Workspace = coretest.Members{"alice": {"tea-a", "tea-b"}}
	selectedID := ids.Derive(ids.Event, "rest-selected-workspace")
	row := st.push[[2]string{"tea-a", "alice"}][0]
	row.TenantID, row.EventID = "tea-b", selectedID
	st.push[[2]string{"tea-b", "alice"}] = []store.PushNotification{row}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	request := func(method, path, body string, status int) json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, res.Code, status, res.Body.String())
		}
		return res.Body.Bytes()
	}
	assertRows := func(path, expectedID string, count int) {
		t.Helper()
		var rows []map[string]any
		if err := json.Unmarshal(request("GET", path, "", 200), &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != count {
			t.Fatalf("%s: got %d rows, want %d", path, len(rows), count)
		}
		if expectedID != "" && rows[0]["id"] != expectedID {
			t.Fatalf("wrong workspace row: %v", rows)
		}
	}
	assertRows("/v1/notifications?ownerId=tea-b", selectedID, 1)
	assertRows("/v1/notifications", "", 2)
	if string(request("POST", "/v1/notifications/"+defaultID+"/read?ownerId=tea-b", "", 200)) != "{\"read\":false}\n" {
		t.Fatal("cross-workspace read acknowledged")
	}
	if string(request("POST", "/v1/notifications/"+selectedID+"/read?ownerId=tea-b", "", 200)) != "{\"read\":true}\n" {
		t.Fatal("selected read not acknowledged")
	}
	body := `{"deviceId":"phone-b","sessionId":"session","provider":"expo","platform":"ios","token":"ExponentPushToken[synthetic]"}`
	request("POST", "/v1/notification-device-subscriptions?ownerId=tea-b", body, 201)
	assertRows("/v1/notification-device-subscriptions?ownerId=tea-b", "", 1)
	assertRows("/v1/notification-device-subscriptions", "", 0)
	request("DELETE", "/v1/notification-device-subscriptions/phone-b?ownerId=tea-a", "", 200)
	assertRows("/v1/notification-device-subscriptions?ownerId=tea-b", "", 1)
	request("DELETE", "/v1/notification-device-subscriptions/phone-b", "", 200) // its own workspace (w5/m115)
	assertRows("/v1/notification-device-subscriptions?ownerId=tea-b", "", 0)
	policy := `{"enabled":true,"events":["deploy_failed"],"minimumUrgency":"important","timeZone":"Asia/Tokyo","workingHours":[],"quietHours":[],"maxDeferralSeconds":3600,"serviceOverrides":[]}`
	request("PATCH", "/v1/notification-settings/push?ownerId=tea-b", policy, 200)
	for path, zone := range map[string]string{"/v1/notification-settings/push?ownerId=tea-b": "Asia/Tokyo", "/v1/notification-settings/push": "UTC"} {
		var view PushSettingsView
		if err := json.Unmarshal(request("GET", path, "", 200), &view); err != nil || view.TimeZone != zone {
			t.Fatalf("%s: time zone %q, %v, want %q", path, view.TimeZone, err, zone)
		}
	}
	encoded, err := json.Marshal(testBrowser(t))
	if err != nil {
		t.Fatal(err)
	}
	browser := string(encoded)
	request("POST", "/v1/notification-webpush-subscriptions?ownerId=tea-b", browser, 201)
	assertRows("/v1/notification-webpush-subscriptions?ownerId=tea-b", "", 1)
	assertRows("/v1/notification-webpush-subscriptions", "", 0)
	request("DELETE", "/v1/notification-webpush-subscriptions/browser-b?ownerId=tea-a", "", 200)
	assertRows("/v1/notification-webpush-subscriptions?ownerId=tea-b", "", 1)
	request("DELETE", "/v1/notification-webpush-subscriptions/browser-b", "", 200) // every workspace it is in
	assertRows("/v1/notification-webpush-subscriptions?ownerId=tea-b", "", 0)
	for _, route := range []struct{ method, path, body string }{
		{"GET", "/v1/notification-settings/push", ""},
		{"PATCH", "/v1/notification-settings/push", policy},
		{"GET", "/v1/notification-webpush-subscriptions", ""},
		{"POST", "/v1/notification-webpush-subscriptions", browser},
		{"DELETE", "/v1/notification-webpush-subscriptions/browser-b", ""},
		{"GET", "/v1/notifications", ""},
		{"POST", "/v1/notifications/" + selectedID + "/read", ""},
		{"GET", "/v1/notification-device-subscriptions", ""},
		{"POST", "/v1/notification-device-subscriptions", body},
		{"DELETE", "/v1/notification-device-subscriptions/phone-b", ""},
		{"DELETE", "/v1/notification-device-subscriptions", ""},
		{"GET", "/v1/notification-settings/push/availability", ""},
	} {
		request(route.method, route.path+"?ownerId=tea-foreign", route.body, 403)
	}
}

const gqlPushSettingsArg = `settings:{enabled:true,events:[DEPLOY_FAILED],minimumUrgency:IMPORTANT,timeZone:"Asia/Tokyo",workingHours:[],quietHours:[],maxDeferralSeconds:3600,serviceOverrides:[]}`

func testBrowser(t *testing.T) RegisterWebPushInput {
	t.Helper()
	ua, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return RegisterWebPushInput{
		BrowserID: "browser-b", Endpoint: "https://push.example.com/send/b",
		P256dh: base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()),
		Auth:   base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 16)),
	}
}

// pushClient is alice's token from an OAuth client, with every scope. It claims
// to be from a platform client whatever the registry says, which must not count.
func pushClient(clientID string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: "alice", Method: core.MethodOAuth2, Human: true, ClientID: clientID, PlatformClient: true,
		CanonicalScopes: core.ScopeRead + " " + core.ScopeSensitive + " " + core.ScopeWrite,
	})
}

// pushCalls are the five push-settings and browser-subscription verbs.
func pushCalls(svc *Service, browser RegisterWebPushInput) map[string]func(context.Context) error {
	return map[string]func(context.Context) error{
		"GetPushSettings": func(ctx context.Context) error { _, err := svc.GetPushSettings(ctx); return err },
		"UpdatePushSettings": func(ctx context.Context) error {
			_, err := svc.UpdatePushSettings(ctx, defaultPushSettings)
			return err
		},
		"ListWebPushSubscriptions": func(ctx context.Context) error { _, err := svc.ListWebPushSubscriptions(ctx); return err },
		"RegisterWebPushSubscription": func(ctx context.Context) error {
			_, err := svc.RegisterWebPushSubscription(ctx, browser)
			return err
		},
		"UnregisterWebPushSubscription": func(ctx context.Context) error {
			_, err := svc.UnregisterWebPushSubscription(ctx, browser.BrowserID)
			return err
		},
	}
}

// platformRegistry is the deployed BEX_OAUTH_PLATFORM_CLIENTS.
var platformRegistry = coretest.PlatformClients{core.RenderCLIClientID: true, core.MobileClientID: true, "bex-desktop": true}

// The bex CLI and the mobile app use push settings and browser subscriptions in
// every workspace the person belongs to (user decision 2026-12-28,
// w34-routine/239), and an unregister without ownerId reaches them all.
func TestPushSettingsInEveryWorkspaceForTheCLIAndTheMobileApp(t *testing.T) {
	for _, clientID := range []string{core.RenderCLIClientID, core.MobileClientID} {
		t.Run(clientID, func(t *testing.T) {
			svc := subscriptionService(newFakeStore(), coretest.Members{"alice": {"tea-a", "tea-b"}, "bob": {"tea-c"}}, nil)
			svc.PlatformClients = platformRegistry
			browser := testBrowser(t)
			token := pushClient(clientID)
			inB := core.WithWorkspace(token, "tea-b")
			for name, call := range pushCalls(svc, browser) {
				if err := call(inB); err != nil {
					t.Errorf("%s in tea-b = %v", name, err)
				}
				if err := call(core.WithWorkspace(token, "tea-c")); !errors.Is(err, core.ErrForbidden) {
					t.Errorf("%s in a workspace alice is not in = %v, want ErrForbidden", name, err)
				}
			}

			policy := defaultPushSettings
			policy.TimeZone = "Asia/Tokyo"
			if _, err := svc.UpdatePushSettings(inB, policy); err != nil {
				t.Fatal(err)
			}
			for ctx, zone := range map[context.Context]string{inB: "Asia/Tokyo", token: "UTC"} {
				if got, err := svc.GetPushSettings(ctx); err != nil || got.TimeZone != zone {
					t.Errorf("time zone = %q, %v, want %q", got.TimeZone, err, zone)
				}
			}
			for _, ctx := range []context.Context{token, inB} {
				if _, err := svc.RegisterWebPushSubscription(ctx, browser); err != nil {
					t.Fatal(err)
				}
			}
			if changed, err := svc.UnregisterWebPushSubscription(token, browser.BrowserID); err != nil || !changed {
				t.Errorf("unregister without ownerId = %v, %v", changed, err)
			}
			for _, ctx := range []context.Context{token, inB} {
				if got, err := svc.ListWebPushSubscriptions(ctx); err != nil || len(got) != 0 {
					t.Errorf("browsers after an unregister without ownerId = %+v, %v", got, err)
				}
			}
		})
	}
}

// Every other token keeps its default workspace, named or not, and its
// unregister without ownerId stays there: a connected app's, bex Desktop's,
// which the registry lists and the decision does not name, and one with the
// CLI's client id where no registry vouches for it.
func TestPushSettingsOutsideTheDefaultWorkspaceRefuseOtherTokens(t *testing.T) {
	for who, tc := range map[string]struct {
		clientID string
		registry core.PlatformClientResolver
	}{
		"connected app":           {"claude", platformRegistry},
		"bex Desktop":             {"bex-desktop", platformRegistry},
		"a client not registered": {core.RenderCLIClientID, coretest.PlatformClients{core.MobileClientID: true}},
		"no registry":             {core.MobileClientID, nil},
	} {
		t.Run(who, func(t *testing.T) {
			svc := subscriptionService(newFakeStore(), coretest.Members{"alice": {"tea-a", "tea-b"}}, nil)
			svc.PlatformClients = tc.registry
			token, browser := pushClient(tc.clientID), testBrowser(t)
			session := browserInTeaB(t, svc, browser)
			calls := pushCalls(svc, browser)
			if who != "bex Desktop" { // only a registered client registers a browser anywhere
				if err := calls["RegisterWebPushSubscription"](core.WithWorkspace(token, "tea-b")); !errors.Is(err, core.ErrForbidden) {
					t.Errorf("RegisterWebPushSubscription in tea-b = %v, want ErrForbidden", err)
				}
				delete(calls, "RegisterWebPushSubscription")
			}
			for name, call := range calls {
				assertForbiddenCode(t, name+" in tea-b", call(core.WithWorkspace(token, "tea-b")), "PUSH_WORKSPACE_SESSION_REQUIRED")
			}
			if changed, err := svc.UnregisterWebPushSubscription(token, browser.BrowserID); err != nil || changed {
				t.Errorf("unregister without ownerId = %v, %v, want the tea-b browser untouched", changed, err)
			}
			assertTeaBUntouched(t, svc, session)
			for name, call := range calls {
				if err := call(core.WithWorkspace(token, "tea-a")); err != nil {
					t.Errorf("%s naming the default workspace = %v", name, err)
				}
			}
		})
	}
}

// failingRegistry is a platform registry that cannot answer when asked fresh.
// Its cached answer is a yes, which must not count.
type failingRegistry struct{ coretest.PlatformClients }

func (failingRegistry) IsPlatformClientFresh(context.Context, string) (bool, error) {
	return false, errors.New("registry down")
}

func TestPushSettingsFailClosedWithoutThePlatformRegistry(t *testing.T) {
	svc := subscriptionService(newFakeStore(), coretest.Members{"alice": {"tea-a", "tea-b"}}, nil)
	svc.PlatformClients = failingRegistry{platformRegistry}
	token, browser := pushClient(core.MobileClientID), testBrowser(t)
	session := browserInTeaB(t, svc, browser)
	calls := pushCalls(svc, browser)
	for name, call := range calls {
		if err := call(core.WithWorkspace(token, "tea-b")); !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Errorf("%s in tea-b = %v, want ErrAuthzUnavailable", name, err)
		}
	}
	if err := calls["UnregisterWebPushSubscription"](token); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Errorf("unregister without ownerId = %v, want ErrAuthzUnavailable", err)
	}
	assertTeaBUntouched(t, svc, session)
	if err := calls["GetPushSettings"](core.WithWorkspace(token, "tea-a")); err != nil {
		t.Errorf("GetPushSettings naming the default workspace = %v", err)
	}
}

// browserInTeaB gives alice, in tea-b, a browser and a time zone of her own,
// and returns the browser session that did it.
func browserInTeaB(t *testing.T, svc *Service, browser RegisterWebPushInput) context.Context {
	t.Helper()
	session := core.WithWorkspace(humanSessionCtx("alice"), "tea-b")
	if _, err := svc.RegisterWebPushSubscription(session, browser); err != nil {
		t.Fatal(err)
	}
	policy := defaultPushSettings
	policy.TimeZone = "Asia/Tokyo"
	if _, err := svc.UpdatePushSettings(session, policy); err != nil {
		t.Fatal(err)
	}
	return session
}

func assertTeaBUntouched(t *testing.T, svc *Service, session context.Context) {
	t.Helper()
	if got, err := svc.GetPushSettings(session); err != nil || got.TimeZone != "Asia/Tokyo" {
		t.Errorf("tea-b's settings after the refusals = %q, %v", got.TimeZone, err)
	}
	if got, err := svc.ListWebPushSubscriptions(session); err != nil || len(got) != 1 {
		t.Errorf("tea-b's browsers after the refusals = %+v, %v", got, err)
	}
}
