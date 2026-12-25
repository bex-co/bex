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
	"maps"
	"slices"
	"testing"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// Turning alerts off on a phone or in a browser, by signing out there or not,
// closes what was still to be sent to it (quiet hours, a retry), so none of it
// arrives when the person turns them on there again. Another destination's
// copy waits on, and so does one whose phone only switched workspace.
func TestPGStorePushRevokeClosesWhatWaits(t *testing.T) {
	ctx := context.Background()
	phone, browser, both := []string{"phone"}, []string{"browser"}, []string{"browser", "phone"}
	for name, c := range map[string]struct {
		still  []string
		revoke func(st *PGStore, workspace, subject string) error
	}{
		"phone sign-out": {browser, func(st *PGStore, _, subject string) error {
			_, err := st.RevokeDevicePushSession(ctx, subject, "phone", "session")
			return err
		}},
		"phone off": {browser, func(st *PGStore, workspace, subject string) error {
			_, err := st.RevokeDevicePushSubscription(ctx, workspace, subject, "phone")
			return err
		}},
		"browser sign-out": {phone, func(st *PGStore, _, subject string) error {
			_, err := st.RevokeWebPushBrowser(ctx, subject, "browser")
			return err
		}},
		"browser off": {phone, func(st *PGStore, workspace, subject string) error {
			_, err := st.RevokeWebPushSubscription(ctx, workspace, subject, "browser")
			return err
		}},
		"every phone": {browser, func(st *PGStore, workspace, subject string) error {
			_, err := st.RevokeAllDevicePushSubscriptions(ctx, workspace, subject)
			return err
		}},
		"every browser": {phone, func(st *PGStore, workspace, subject string) error {
			_, err := st.RevokeAllWebPushSubscriptions(ctx, workspace, subject)
			return err
		}},
		"workspace switch": {both, func(st *PGStore, workspace, subject string) error {
			other, err := st.CreateWorkspace(ctx, "push-revoke-other-"+subject, PlanHobby, subject)
			if err != nil {
				return err
			}
			t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), other.ID) })
			return registerPushPhoneForTest(st, other.ID, subject)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			st, _ := byIDRoutingStore(t)
			alice := fmt.Sprintf("push-revoke-%d", time.Now().UnixNano())
			tenant, err := st.CreateWorkspace(ctx, alice, PlanHobby, alice)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
			register := func() {
				t.Helper()
				if err := registerPushPhoneForTest(st, tenant.ID, alice); err != nil {
					t.Fatal(err)
				}
				if _, err := st.UpsertWebPushSubscription(ctx, WebPushSubscription{
					TenantID: tenant.ID, Subject: alice, BrowserID: "browser", SessionID: "sess-" + alice,
					Endpoint: "https://push.example.com/" + alice, P256dh: "BNpg", Auth: "authsecret16bytes",
				}); err != nil {
					t.Fatal(err)
				}
			}
			register()
			now := time.Now().UTC().Truncate(time.Microsecond)
			n := validPushNotificationForTest(tenant.ID, alice, ids.New(ids.Service), now)
			n.SourceEventKey, n.EventID = alice, ids.Derive(ids.Event, tenant.ID, alice, alice)
			if err := st.EnqueuePushNotifications(ctx, []PushNotificationBatchItem{
				{Notification: n, DeviceIDs: []string{"phone", "browser"}},
			}, now, alice); err != nil {
				t.Fatal(err)
			}

			if err := c.revoke(st, tenant.ID, alice); err != nil {
				t.Fatal(err)
			}
			register()

			claimed, err := st.ClaimDuePushDeliveries(ctx, now, now.Add(time.Minute), 50)
			if err != nil {
				t.Fatal(err)
			}
			waiting := map[string]bool{}
			for _, d := range claimed {
				if d.Subject == alice {
					waiting[d.DeviceID] = true
				}
			}
			if got := slices.Sorted(maps.Keys(waiting)); !slices.Equal(got, c.still) {
				t.Errorf("still to be sent to %v, want %v", got, c.still)
			}
		})
	}
}

func registerPushPhoneForTest(st *PGStore, workspace, subject string) error {
	_, err := st.UpsertDevicePushSubscription(context.Background(), DevicePushSubscription{
		TenantID: workspace, Subject: subject, DeviceID: "phone", SessionID: "session",
		Provider: "expo", Platform: "ios", Token: "ExponentPushToken[" + subject + "]",
	})
	return err
}
