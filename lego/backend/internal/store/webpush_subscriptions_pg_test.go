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
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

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
