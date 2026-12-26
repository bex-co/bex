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
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// Revoking the mobile app ends the alerts of all the member's phones, in every
// workspace; revoking another client, or signing one phone out, ends none.
func TestRevokeOAuthClientsEndsTheMobileAppsAlerts(t *testing.T) {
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
	alice, bob := "revoke-alice-"+stamp, "revoke-bob-"+stamp
	var tenants []string
	for i := range 2 {
		tenant, err := st.CreateWorkspace(ctx, fmt.Sprintf("revoke-test-%d-%s", i, stamp), PlanHobby, alice)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
		tenants = append(tenants, tenant.ID)
	}
	if err := st.AddMember(ctx, bob, tenants[0], "viewer"); err != nil {
		t.Fatal(err)
	}
	phones := []DevicePushSubscription{
		{TenantID: tenants[0], Subject: alice, DeviceID: "phone"},
		{TenantID: tenants[1], Subject: alice, DeviceID: "tablet"},
		{TenantID: tenants[0], Subject: bob, DeviceID: "phone"},
	}
	for i, phone := range phones {
		phone.SessionID, phone.Provider, phone.Platform = "session", "expo", "ios"
		phone.Token = fmt.Sprintf("ExponentPushToken[revoke-%s-%d]", stamp, i)
		if _, err := st.UpsertDevicePushSubscription(ctx, phone); err != nil {
			t.Fatal(err)
		}
	}
	active := func(phone DevicePushSubscription) bool {
		t.Helper()
		rows, err := st.DevicePushSubscriptionWorkspaces(ctx, phone.Subject, phone.DeviceID)
		if err != nil {
			t.Fatal(err)
		}
		return len(rows) == 1
	}

	if err := st.RevokeOAuthClients(ctx, alice, "dcr-claude", "dcr-codex"); err != nil {
		t.Fatal(err)
	}
	if err := st.BumpOAuthRevocation(ctx, alice, core.MobileClientID); err != nil {
		t.Fatal(err)
	}
	for _, phone := range phones {
		if !active(phone) {
			t.Fatalf("%s's %s lost its alerts to another revocation", phone.Subject, phone.DeviceID)
		}
	}
	before, _, err := st.OAuthRevokedAt(ctx, alice, core.MobileClientID)
	if err != nil {
		t.Fatal(err)
	}

	// Named twice, as a listing that holds it and Disconnect all both do.
	if err := st.RevokeOAuthClients(ctx, alice, core.MobileClientID, "dcr-claude", core.MobileClientID); err != nil {
		t.Fatal(err)
	}
	if active(phones[0]) || active(phones[1]) {
		t.Fatal("a phone still gets alerts after its app was revoked")
	}
	if !active(phones[2]) {
		t.Fatal("another member's phone lost its alerts")
	}
	if at, ok, err := st.OAuthRevokedAt(ctx, alice, core.MobileClientID); err != nil || !ok || !at.After(before) {
		t.Fatalf("marker = %v %v %v, want it after %v", at, ok, err, before)
	}
	for _, client := range []string{"dcr-claude", "dcr-codex"} {
		if _, ok, err := st.OAuthRevokedAt(ctx, alice, client); err != nil || !ok {
			t.Errorf("%s's marker = %v %v, want it set", client, ok, err)
		}
		if _, ok, err := st.OAuthRevokedAt(ctx, bob, client); err != nil || ok {
			t.Errorf("another member's %s marker = %v %v, want none", client, ok, err)
		}
	}
}
