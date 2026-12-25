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

package store

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

func TestPGStoreWebPushSubscriptions(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := NewPGStore(pool)
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	alice := "webpush-alice-" + stamp
	bob := "webpush-bob-" + stamp
	tenant, err := st.CreateWorkspace(ctx, "webpush-test-"+stamp, PlanHobby, alice)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	if err := st.AddMember(ctx, bob, tenant.ID, "viewer"); err != nil {
		t.Fatal(err)
	}

	secret := "https://fcm.googleapis.com/fcm/send/pg-secret-" + stamp
	created, err := st.UpsertWebPushSubscription(ctx, WebPushSubscription{
		TenantID: tenant.ID, Subject: alice, BrowserID: "wp-alice",
		Endpoint: secret, P256dh: "BNpg", Auth: "authsecret16bytes",
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(created)
	if strings.Contains(string(encoded), "pg-secret") || strings.Contains(string(encoded), created.EndpointDigest) {
		t.Fatalf("JSON leaked endpoint material: %s", encoded)
	}
	own, err := st.ListOwnWebPushSubscriptions(ctx, tenant.ID, alice)
	if err != nil || len(own) != 1 || own[0].Endpoint != "" || own[0].P256dh != "" || own[0].Auth != "" {
		t.Fatalf("own list = %+v err=%v", own, err)
	}

	if _, err := st.UpsertWebPushSubscription(ctx, WebPushSubscription{
		TenantID: tenant.ID, Subject: bob, BrowserID: "wp-bob",
		Endpoint: secret, P256dh: "BNpg", Auth: "authsecret16bytes",
	}); err != nil {
		t.Fatal(err)
	}
	aliceOwn, err := st.ListOwnWebPushSubscriptions(ctx, tenant.ID, alice)
	if err != nil || len(aliceOwn) != 0 {
		t.Fatalf("moved endpoint still on alice: %+v", aliceOwn)
	}

	active, err := st.ListActivePushSubscriptions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var saw bool
	for _, d := range active {
		if d.DeviceID == "wp-bob" && d.Provider == "webpush" && d.Token == secret && d.P256dh == "BNpg" {
			saw = true
		}
	}
	if !saw {
		t.Fatal("active destinations missing the webpush row")
	}
	changed, err := st.RevokeWebPushSubscription(ctx, tenant.ID, bob, "wp-bob")
	if err != nil || !changed {
		t.Fatalf("revoke = (%v, %v)", changed, err)
	}
}

// A browser has one endpoint, and its member may register it in several
// workspaces. Another member's registration still takes it from all of them.
func TestPGStoreWebPushBrowserInSeveralWorkspaces(t *testing.T) {
	st, _ := byIDRoutingStore(t)
	ctx := context.Background()
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	alice, bob := "webpush-multi-alice-"+stamp, "webpush-multi-bob-"+stamp
	var workspaces []string
	for _, name := range []string{"a", "b"} {
		tenant, err := st.CreateWorkspace(ctx, "webpush-multi-"+name+"-"+stamp, PlanPro, alice)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
		if err := st.AddMember(ctx, bob, tenant.ID, "viewer"); err != nil {
			t.Fatal(err)
		}
		workspaces = append(workspaces, tenant.ID)
	}
	slices.Sort(workspaces)
	register := func(subject, browser, workspace string) {
		t.Helper()
		if _, err := st.UpsertWebPushSubscription(ctx, WebPushSubscription{
			TenantID: workspace, Subject: subject, BrowserID: browser,
			Endpoint: "https://push.example.com/multi-" + stamp, P256dh: "BNpg", Auth: "authsecret16bytes",
		}); err != nil {
			t.Fatal(err)
		}
	}
	active := func(browser string) []string {
		t.Helper()
		destinations, err := st.ListActivePushSubscriptions(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var in []string
		for _, d := range destinations {
			if d.DeviceID == browser {
				in = append(in, d.TenantID)
			}
		}
		slices.Sort(in)
		return in
	}
	aliceBrowser, bobBrowser := "wp-alice-"+stamp, "wp-bob-"+stamp

	for _, workspace := range workspaces {
		register(alice, aliceBrowser, workspace)
	}
	if got := active(aliceBrowser); !slices.Equal(got, workspaces) {
		t.Fatalf("alice's browser is active in %v, want %v", got, workspaces)
	}

	register(bob, bobBrowser, workspaces[0])
	if got := active(aliceBrowser); len(got) != 0 {
		t.Fatalf("alice's browser is still active in %v after bob took the endpoint", got)
	}
	if got := active(bobBrowser); !slices.Equal(got, workspaces[:1]) {
		t.Fatalf("bob's browser is active in %v", got)
	}

	for _, workspace := range workspaces {
		register(alice, aliceBrowser, workspace)
	}
	if got, err := st.RevokeWebPushBrowser(ctx, bob, aliceBrowser); err != nil || len(got) != 0 {
		t.Fatalf("bob revoked alice's browser in %v, %v", got, err)
	}
	got, err := st.RevokeWebPushBrowser(ctx, alice, aliceBrowser)
	slices.Sort(got)
	if err != nil || !slices.Equal(got, workspaces) {
		t.Fatalf("revoked in %v, %v, want %v", got, err, workspaces)
	}
	if got := active(aliceBrowser); len(got) != 0 {
		t.Fatalf("a revoked browser is still active in %v", got)
	}
}

// Alerts are for what happens while the browser is registered: signing in
// again starts a new stretch, and a refresh keeps the one it has.
func TestPGStoreWebPushRegistrationStretch(t *testing.T) {
	st, _ := byIDRoutingStore(t)
	ctx := context.Background()
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	alice := "webpush-stretch-" + stamp
	tenant, err := st.CreateWorkspace(ctx, "webpush-stretch-"+stamp, PlanHobby, alice)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	register := func() WebPushSubscription {
		t.Helper()
		sub, err := st.UpsertWebPushSubscription(ctx, WebPushSubscription{
			TenantID: tenant.ID, Subject: alice, BrowserID: "wp-alice",
			Endpoint: "https://push.example.com/stretch-" + stamp, P256dh: "BNpg", Auth: "authsecret16bytes",
		})
		if err != nil {
			t.Fatal(err)
		}
		return sub
	}
	first := register()
	if refreshed := register(); !refreshed.CreatedAt.Equal(first.CreatedAt) {
		t.Errorf("a refresh moved created_at from %v to %v", first.CreatedAt, refreshed.CreatedAt)
	}
	if ok, err := st.RevokeWebPushSubscription(ctx, tenant.ID, alice, "wp-alice"); err != nil || !ok {
		t.Fatalf("revoke = %v, %v", ok, err)
	}
	again := register()
	if !again.CreatedAt.After(first.CreatedAt) || !again.CreatedAt.Equal(again.LastRegisteredAt) {
		t.Errorf("registering again: created_at = %v, first %v, registered %v", again.CreatedAt, first.CreatedAt, again.LastRegisteredAt)
	}
}

// A browser's registrations follow the Kratos session they were made under:
// the latest one replaces it, and revoking that session ends them all.
func TestPGStoreWebPushSessions(t *testing.T) {
	st, pool := byIDRoutingStore(t)
	ctx := context.Background()
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	alice := "webpush-session-" + stamp
	var workspaces []string
	for _, name := range []string{"a", "b"} {
		tenant, err := st.CreateWorkspace(ctx, "webpush-session-"+name+"-"+stamp, PlanPro, alice)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
		workspaces = append(workspaces, tenant.ID)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	register := func(workspace, browser, session string) {
		t.Helper()
		sub, err := st.UpsertWebPushSubscription(ctx, WebPushSubscription{
			TenantID: workspace, Subject: alice, BrowserID: browser, SessionID: session,
			Endpoint: "https://push.example.com/" + browser + stamp, P256dh: "BNpg", Auth: "authsecret16bytes",
		})
		if err != nil {
			t.Fatal(err)
		}
		if encoded, _ := json.Marshal(sub); session != "" && strings.Contains(string(encoded), session) {
			t.Errorf("JSON shows the session: %s", encoded)
		}
	}
	// due claims the browser deliveries that are waiting, by browser and event.
	due := func() map[string]DuePushDelivery {
		t.Helper()
		claimed, err := st.ClaimDuePushDeliveries(ctx, now, now.Add(time.Minute), 50)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]DuePushDelivery{}
		for _, d := range claimed {
			out[d.DeviceID+" "+strings.TrimSuffix(d.SourceEventKey, "-"+stamp)] = d
			if released, err := st.ReleasePushDelivery(ctx, d, now); err != nil || !released {
				t.Fatalf("release = %v, %v", released, err)
			}
		}
		return out
	}
	enqueue := func(source string, browsers ...string) {
		t.Helper()
		n := validPushNotificationForTest(workspaces[0], alice, ids.New(ids.Service), now)
		n.SourceEventKey, n.EventID = source, ids.Derive(ids.Event, workspaces[0], alice, source)
		if err := st.EnqueuePushNotifications(ctx, []PushNotificationBatchItem{{Notification: n, DeviceIDs: browsers}}, now, source); err != nil {
			t.Fatal(err)
		}
	}
	claim := func(at time.Time) []WebPushSession {
		t.Helper()
		sessions, err := st.ClaimWebPushSessions(ctx, at, at.Add(-time.Hour), 50)
		if err != nil {
			t.Fatal(err)
		}
		slices.SortFunc(sessions, func(a, b WebPushSession) int { return strings.Compare(a.ID, b.ID) })
		return sessions
	}
	laptop, desk, legacy := "sess-laptop-"+stamp, "sess-desk-"+stamp, ""

	register(workspaces[0], "wp-laptop", "sess-before-"+stamp)
	register(workspaces[0], "wp-laptop", laptop)
	register(workspaces[1], "wp-laptop", laptop)
	register(workspaces[0], "wp-desk", desk)
	register(workspaces[0], "wp-legacy", legacy)

	epoch := time.Unix(0, 0)
	sessions := claim(now)
	if len(sessions) != 2 || sessions[0].ID != desk || sessions[1].ID != laptop || !sessions[0].ExpiresAt.Equal(epoch) {
		t.Fatalf("sessions to ask about = %+v, want the desk's and the laptop's once each", sessions)
	}
	if again := claim(now.Add(time.Minute)); len(again) != 0 {
		t.Errorf("asked again after a minute about %+v", again)
	}
	expiresAt := now.Add(24 * time.Hour)
	if err := st.RecordWebPushSession(ctx, WebPushSession{ID: laptop, ExpiresAt: expiresAt}, now); err != nil {
		t.Fatal(err)
	}
	enqueue("first-"+stamp, "wp-laptop", "wp-desk", "wp-legacy")
	waiting := due()
	if got := waiting["wp-laptop first"].BrowserSession; got.ID != laptop || !got.ExpiresAt.Equal(expiresAt) {
		t.Errorf("the laptop's delivery is under %+v, want %s until %v", got, laptop, expiresAt)
	}
	if got := waiting["wp-legacy first"]; got.DeviceID == "" || got.BrowserSession.ID != "" {
		t.Errorf("the legacy browser's delivery = %+v, want one under no session", got)
	}

	// Turned on in another workspace, the session's expiry is still known there.
	register(workspaces[1], "wp-laptop", laptop)
	if sessions := claim(now.Add(time.Minute)); len(sessions) != 1 || !sessions[0].ExpiresAt.Equal(expiresAt) {
		t.Errorf("sessions to ask about = %+v, want the laptop's until %v", sessions, expiresAt)
	}

	if _, err := st.RevokeWebPushSession(ctx, ""); err == nil {
		t.Error("revoked the browsers that have no session")
	}
	if revoked, err := st.RevokeWebPushSession(ctx, laptop); err != nil || revoked != 2 {
		t.Fatalf("revoked %d registrations, %v, want the laptop's two", revoked, err)
	}
	// Signing in there again brings nothing from before, and the rest go on.
	register(workspaces[0], "wp-laptop", "sess-again-"+stamp)
	enqueue("second-"+stamp, "wp-laptop")
	waiting = due()
	if got, want := slices.Sorted(maps.Keys(waiting)), []string{"wp-desk first", "wp-laptop second", "wp-legacy first"}; !slices.Equal(got, want) {
		t.Errorf("waiting = %v, want %v", got, want)
	}

	// An expired session leaves its browser registered under none.
	if err := st.RecordWebPushSession(ctx, WebPushSession{ID: desk, ExpiresAt: now.Add(-time.Second)}, now); err != nil {
		t.Fatal(err)
	}
	if got := due()["wp-desk first"]; got.DeviceID == "" || got.BrowserSession.ID != "" {
		t.Errorf("the desk's delivery = %+v, want one under no session", got)
	}
	if sessions := claim(now.Add(2 * time.Hour)); len(sessions) != 1 || sessions[0].ID != "sess-again-"+stamp {
		t.Errorf("sessions to ask about = %+v, want the laptop's new one", sessions)
	}

	// Two replicas that claim together ask about each session once.
	for i := range 20 {
		register(workspaces[1], "wp-desk", fmt.Sprintf("sess-many-%s-%d", stamp, i))
		if _, err := pool.Exec(ctx, `UPDATE webpush_subscriptions SET session_checked_at = DEFAULT WHERE subject = $1`, alice); err != nil {
			t.Fatal(err)
		}
		var claimed [2][]WebPushSession
		var wg sync.WaitGroup
		for replica := range claimed {
			wg.Go(func() {
				sessions, err := st.ClaimWebPushSessions(ctx, now, now.Add(-time.Hour), 50)
				if err != nil {
					t.Error(err)
				}
				claimed[replica] = sessions
			})
		}
		wg.Wait()
		if got := len(claimed[0]) + len(claimed[1]); got != 2 {
			t.Fatalf("round %d: two replicas asked about %d sessions, want 2", i, got)
		}
	}
}
