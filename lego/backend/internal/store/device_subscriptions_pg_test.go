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
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

func TestPGStoreDevicePushSubscriptions(t *testing.T) {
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
	alice := "push-alice-" + stamp
	bob := "push-bob-" + stamp
	tenant, err := st.CreateWorkspace(ctx, "push-test-"+stamp, PlanHobby, alice)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	if err := st.AddMember(ctx, bob, tenant.ID, "viewer"); err != nil {
		t.Fatal(err)
	}
	settings, err := st.UpsertNotificationSettings(ctx, tenant.ID, alice, false, false, true)
	if err != nil {
		t.Fatal(err)
	}

	secret := "ExponentPushToken[pg-secret-" + stamp + "]"
	created, err := st.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
		TenantID: tenant.ID, Subject: alice, DeviceID: "alice-ios", SessionID: "session-alice",
		Provider: "expo", Platform: "ios", Token: secret,
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.PreferenceID != settings.ID || created.CreatedAt.IsZero() || created.LastRegisteredAt.IsZero() {
		t.Fatalf("created subscription = %+v", created)
	}
	encoded, _ := json.Marshal(created)
	if strings.Contains(string(encoded), secret) || strings.Contains(string(encoded), created.TokenDigest) {
		t.Fatalf("JSON leaked token material: %s", encoded)
	}
	aliceOwn, err := st.ListOwnDevicePushSubscriptions(ctx, tenant.ID, alice)
	if err != nil || len(aliceOwn) != 1 || aliceOwn[0].Token != "" || aliceOwn[0].TokenDigest != "" {
		t.Fatalf("alice own list = %+v err=%v", aliceOwn, err)
	}
	bobOwn, err := st.ListOwnDevicePushSubscriptions(ctx, tenant.ID, bob)
	if err != nil || len(bobOwn) != 0 {
		t.Fatalf("bob saw alice devices = %+v err=%v", bobOwn, err)
	}

	// Moving one opaque capability to Bob (account switch on the same phone)
	// atomically revokes Alice's old destination.
	if _, err := st.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
		TenantID: tenant.ID, Subject: bob, DeviceID: "bob-ios", SessionID: "session-bob",
		Provider: "expo", Platform: "ios", Token: secret,
	}); err != nil {
		t.Fatal(err)
	}
	aliceOwn, _ = st.ListOwnDevicePushSubscriptions(ctx, tenant.ID, alice)
	bobOwn, _ = st.ListOwnDevicePushSubscriptions(ctx, tenant.ID, bob)
	if len(aliceOwn) != 0 || len(bobOwn) != 1 {
		t.Fatalf("account replacement alice=%+v bob=%+v", aliceOwn, bobOwn)
	}

	// Concurrent rotations for one device converge to one active row. Which
	// token wins is ordering-dependent; duplicate active destinations are not.
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, errs[i] = st.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
				TenantID: tenant.ID, Subject: bob, DeviceID: "bob-ios", SessionID: "session-bob",
				Provider: "expo", Platform: "ios", Token: fmt.Sprintf("ExponentPushToken[race-%s-%d]", stamp, i),
			})
		}(i)
	}
	close(start)
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("rotation race errors = %v", errs)
	}
	bobOwn, err = st.ListOwnDevicePushSubscriptions(ctx, tenant.ID, bob)
	if err != nil || len(bobOwn) != 1 || bobOwn[0].DeviceID != "bob-ios" {
		t.Fatalf("rotation race result = %+v err=%v", bobOwn, err)
	}

	// w5/m115: unregister's routing read finds only the subject's own active
	// device, and forgets it once revoked.
	if got, err := st.DevicePushSubscriptionWorkspaces(ctx, bob, "bob-ios"); err != nil || len(got) != 1 || got[0] != tenant.ID {
		t.Fatalf("bob's device workspaces = %v err=%v, want [%s]", got, err, tenant.ID)
	}
	if got, err := st.DevicePushSubscriptionWorkspaces(ctx, alice, "bob-ios"); err != nil || len(got) != 0 {
		t.Fatalf("another subject's device workspaces = %v err=%v, want none", got, err)
	}

	changed, err := st.RevokeDevicePushSubscription(ctx, tenant.ID, alice, "bob-ios")
	if err != nil || changed {
		t.Fatalf("cross-subject revoke changed=%v err=%v", changed, err)
	}
	changed, err = st.RevokeDevicePushSubscription(ctx, tenant.ID, bob, "bob-ios")
	if err != nil || !changed {
		t.Fatalf("owner revoke changed=%v err=%v", changed, err)
	}
	changed, err = st.RevokeDevicePushSubscription(ctx, tenant.ID, bob, "bob-ios")
	if err != nil || changed {
		t.Fatalf("idempotent revoke changed=%v err=%v", changed, err)
	}
	if got, err := st.DevicePushSubscriptionWorkspaces(ctx, bob, "bob-ios"); err != nil || len(got) != 0 {
		t.Fatalf("revoked device workspaces = %v err=%v, want none", got, err)
	}

	// A phone that registers under a new device id is alerted once: its token
	// moves to the new row.
	for _, deviceID := range []string{"phone-earlier-id", "phone-new-id"} {
		if _, err := st.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
			TenantID: tenant.ID, Subject: bob, DeviceID: deviceID, SessionID: "session-bob",
			Provider: "expo", Platform: "ios", Token: "ExponentPushToken[renamed-" + stamp + "]",
		}); err != nil {
			t.Fatal(err)
		}
	}
	bobOwn, err = st.ListOwnDevicePushSubscriptions(ctx, tenant.ID, bob)
	if err != nil || len(bobOwn) != 1 || bobOwn[0].DeviceID != "phone-new-id" {
		t.Fatalf("a new device id left %+v err=%v, want only its own row", bobOwn, err)
	}
	if _, err := st.RevokeDevicePushSubscription(ctx, tenant.ID, bob, "phone-new-id"); err != nil {
		t.Fatal(err)
	}

	if _, err := st.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
		TenantID: tenant.ID, Subject: bob, DeviceID: "bob-a", SessionID: "session-bob",
		Provider: "expo", Platform: "android", Token: "ExponentPushToken[all-a-" + stamp + "]",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
		TenantID: tenant.ID, Subject: bob, DeviceID: "bob-b", SessionID: "session-bob",
		Provider: "expo", Platform: "android", Token: "ExponentPushToken[all-b-" + stamp + "]",
	}); err != nil {
		t.Fatal(err)
	}
	// w5/m1156: one login session's rows for one device, in every workspace.
	second, err := st.CreateWorkspace(ctx, "push-test-2-"+stamp, PlanHobby, bob)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), second.ID) })
	for i, row := range []DevicePushSubscription{
		{TenantID: tenant.ID, Subject: bob, DeviceID: "phone", SessionID: "old"},
		{TenantID: second.ID, Subject: bob, DeviceID: "phone", SessionID: "old"},
		{TenantID: tenant.ID, Subject: alice, DeviceID: "phone", SessionID: "old"},
		{TenantID: second.ID, Subject: bob, DeviceID: "tablet", SessionID: "old"},
	} {
		row.Provider, row.Platform = "expo", "ios"
		row.Token = fmt.Sprintf("ExponentPushToken[session-%s-%d]", stamp, i)
		if _, err := st.UpsertDevicePushSubscription(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := st.RevokeDevicePushSession(ctx, bob, "phone", "newer"); err != nil || len(got) != 0 {
		t.Fatalf("another session's revoke = %v err=%v, want none", got, err)
	}
	ended, err := st.RevokeDevicePushSession(ctx, bob, "phone", "old")
	slices.Sort(ended)
	want := []string{tenant.ID, second.ID}
	slices.Sort(want)
	if err != nil || !slices.Equal(ended, want) {
		t.Fatalf("session revoke = %v err=%v, want %v", ended, err, want)
	}
	if got, _ := st.DevicePushSubscriptionWorkspaces(ctx, alice, "phone"); len(got) != 1 {
		t.Fatalf("another member's phone = %v, want it kept", got)
	}
	if got, _ := st.DevicePushSubscriptionWorkspaces(ctx, bob, "tablet"); len(got) != 1 {
		t.Fatalf("the member's other device = %v, want it kept", got)
	}

	count, err := st.RevokeAllDevicePushSubscriptions(ctx, tenant.ID, bob)
	if err != nil || count != 2 {
		t.Fatalf("logout revoke count=%d err=%v", count, err)
	}
	if count, err = st.RevokeAllDevicePushSubscriptions(ctx, tenant.ID, bob); err != nil || count != 0 {
		t.Fatalf("idempotent logout revoke count=%d err=%v", count, err)
	}

	// Nine registrations plus two concurrent final attempts may create only ten
	// active devices. The workspace advisory lock serializes the count-and-write
	// boundary, so exactly one racer is refused instead of both slipping through.
	for i := 0; i < MaxActivePushDevicesPerSubject-1; i++ {
		if _, err := st.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
			TenantID: tenant.ID, Subject: bob, DeviceID: fmt.Sprintf("quota-%d", i), SessionID: "session-bob",
			Provider: "expo", Platform: "android", Token: fmt.Sprintf("ExponentPushToken[quota-%s-%d]", stamp, i),
		}); err != nil {
			t.Fatalf("seed quota device %d: %v", i, err)
		}
	}
	start = make(chan struct{})
	errs = make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, errs[i] = st.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
				TenantID: tenant.ID, Subject: bob, DeviceID: fmt.Sprintf("quota-race-%d", i), SessionID: "session-bob",
				Provider: "expo", Platform: "android", Token: fmt.Sprintf("ExponentPushToken[quota-race-%s-%d]", stamp, i),
			})
		}(i)
	}
	close(start)
	wg.Wait()
	refused := 0
	for _, err := range errs {
		if errors.Is(err, ErrPushDeviceSubjectLimit) {
			refused++
		} else if err != nil {
			t.Fatalf("quota race unexpected error: %v", err)
		}
	}
	if refused != 1 {
		t.Fatalf("quota race errors = %v, want exactly one subject-limit refusal", errs)
	}
}

// Alerts are for what happens while the phone is registered: registering it
// again after a sign-out or a workspace switch starts a new stretch, and a
// refresh, with a rotated token too, keeps the one it has.
func TestPGStoreDevicePushRegistrationStretch(t *testing.T) {
	st, _ := byIDRoutingStore(t)
	ctx := context.Background()
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	alice := "push-stretch-" + stamp
	var workspaces []string
	for _, name := range []string{"a", "b"} {
		tenant, err := st.CreateWorkspace(ctx, "push-stretch-"+name+"-"+stamp, PlanHobby, alice)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
		workspaces = append(workspaces, tenant.ID)
	}
	register := func(workspace, token string) DevicePushSubscription {
		t.Helper()
		sub, err := st.UpsertDevicePushSubscription(ctx, DevicePushSubscription{
			TenantID: workspace, Subject: alice, DeviceID: "phone", SessionID: "session",
			Provider: "expo", Platform: "ios", Token: "ExponentPushToken[" + token + "-" + stamp + "]",
		})
		if err != nil {
			t.Fatal(err)
		}
		return sub
	}
	restarted := func(after string, again, before DevicePushSubscription) {
		t.Helper()
		if !again.CreatedAt.After(before.CreatedAt) || !again.CreatedAt.Equal(again.LastRegisteredAt) {
			t.Errorf("registering again after %s: created_at = %v, before %v, registered %v",
				after, again.CreatedAt, before.CreatedAt, again.LastRegisteredAt)
		}
	}

	first := register(workspaces[0], "one")
	for _, token := range []string{"one", "rotated"} {
		if refreshed := register(workspaces[0], token); !refreshed.CreatedAt.Equal(first.CreatedAt) {
			t.Errorf("a refresh with token %q moved created_at from %v to %v", token, first.CreatedAt, refreshed.CreatedAt)
		}
	}

	if ended, err := st.RevokeDevicePushSession(ctx, alice, "phone", "session"); err != nil || len(ended) != 1 {
		t.Fatalf("sign-out revoked %v, %v", ended, err)
	}
	signedIn := register(workspaces[0], "rotated")
	restarted("a sign-out", signedIn, first)

	// One phone has one token, so the other workspace's registration takes it.
	register(workspaces[1], "rotated")
	restarted("a workspace switch", register(workspaces[0], "rotated"), signedIn)
}
