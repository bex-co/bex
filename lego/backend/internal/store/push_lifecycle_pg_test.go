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

package store_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/notifications"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The full chain behind ADR052 gap item 1 (w3/m78): observed lifecycle edges
// recorded through the checkpoint diff must reach a policy-enabled member's
// durable push inbox — one logical row per edge, including recovery and
// suspend/resume, not just server_failed. Runs against real Postgres because
// the dispatch path (feed tail, watermark, policy, DB CHECK vocabulary,
// enqueue) is SQL-shaped. It lives in package store_test so it can import the
// notifications PushWorker without a cycle AND shares the store test binary —
// running serially with TestPGStore's `TRUNCATE tenants CASCADE` instead of
// racing it from another package's concurrently-executing binary.
func TestPushWorkerEnqueuesObservedLifecycleFacts(t *testing.T) {
	st, pool := migratedStore(t)
	ctx := context.Background()

	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	alice := "push-lifecycle-alice-" + stamp
	tenant, err := st.CreateWorkspace(ctx, "push-lifecycle-"+stamp, store.PlanHobby, alice)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	app, err := st.CreateApp(ctx, store.App{
		TenantID: tenant.ID, Name: "web-" + stamp, Image: "traefik/whoami",
		Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}

	policy := notifications.PushSettingsView{
		Enabled: true,
		Events: []notifications.DeliveryEvent{
			notifications.DeliveryEventServerFailed, notifications.DeliveryEventServerAvailable,
			notifications.DeliveryEventServiceSuspended, notifications.DeliveryEventServiceResumed,
		},
		MinimumUrgency:     notifications.DeliveryUrgencyRoutine,
		TimeZone:           "UTC",
		MaxDeferralSeconds: 3600,
	}
	encoded, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertNotificationPushPolicy(ctx, tenant.ID, alice, encoded); err != nil {
		t.Fatalf("upsert push policy: %v", err)
	}
	if _, err := st.UpsertDevicePushSubscription(ctx, store.DevicePushSubscription{
		TenantID: tenant.ID, Subject: alice, DeviceID: "ios-" + stamp, SessionID: "session-alice",
		Provider: "expo", Platform: "ios", Token: "ExponentPushToken[m78-" + stamp + "]",
	}); err != nil {
		t.Fatalf("register device: %v", err)
	}
	// The push watermark is a global singleton seeded at first dispatch; pin it
	// behind this test's facts so a previous run's cursor cannot skip them.
	if _, err := pool.Exec(ctx,
		`INSERT INTO push_watermark (id, at, key) VALUES (true, $1, '')
		 ON CONFLICT (id) DO UPDATE SET at = $1, key = ''`, time.Now().Add(-time.Hour)); err != nil {
		t.Fatalf("pin push watermark: %v", err)
	}

	// Running → crashed → recovered → suspended → resumed, each state observed
	// repeatedly: the checkpoint diff must yield exactly one fact per edge.
	//
	// Suspended: true on the Hibernated leg is what makes it a USER suspension
	// rather than free-tier idle sleep (w6/m47). Both observe the same
	// Hibernated phase, but only the user-driven pair is push-worthy — an
	// auto-sleep emits service_hibernated, which is deliberately not in the
	// push vocabulary, so leaving this false would enqueue nothing here.
	base := time.Now().UTC()
	running := store.ObservedServiceState{ServicePhase: string(appv1alpha1.PhaseRunning), Availability: "healthy", AvailabilityObserved: true}
	states := []store.ObservedServiceState{
		running,
		{ServicePhase: string(appv1alpha1.PhaseDeploying), Availability: "unhealthy", AvailabilityObserved: true, ReasonCode: store.EventReasonReadinessFailed},
		running,
		{ServicePhase: string(appv1alpha1.PhaseHibernated), AvailabilityObserved: true, Suspended: true},
		running,
	}
	tick := 0
	for _, state := range states {
		for i := 0; i < 2; i++ {
			obs := state
			obs.AppID = app.ID
			obs.At = base.Add(time.Duration(tick) * time.Second)
			tick++
			if _, err := st.RecordObservedServiceState(ctx, obs); err != nil {
				t.Fatalf("record observed state: %v", err)
			}
		}
	}

	// No Sender/Receipts: dispatch enqueues durably, nothing is sent (the
	// transport-off default) — exactly what this test should prove.
	worker := &notifications.PushWorker{Store: st, Clock: func() time.Time { return time.Now().Add(30 * time.Second) }}
	if err := worker.RunOnce(ctx); err != nil {
		t.Fatalf("run once: %v", err)
	}

	inbox, err := st.ListOwnPushNotifications(ctx, tenant.ID, alice, 50, nil)
	if err != nil {
		t.Fatalf("list inbox: %v", err)
	}
	counts := map[string]int{}
	for _, n := range inbox {
		counts[n.EventType]++
		if n.DeepLink != "/services/"+app.ID {
			t.Fatalf("deep link = %q, want %q", n.DeepLink, "/services/"+app.ID)
		}
	}
	for _, event := range policy.Events {
		if counts[string(event)] != 1 {
			t.Fatalf("inbox counts = %v, want exactly one %q", counts, event)
		}
	}
}

// A member with no phone and no browser registered gets the inbox row of a
// failed deploy and of an agent session that ended, once, and it leaves with
// the retention sweep although the server has no push transport
// (w42-routine/066).
func TestPushWorkerFillsTheInboxOfAMemberWithoutADevice(t *testing.T) {
	st, pool := migratedStore(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	alice := "inbox-alice-" + stamp
	tenant, err := st.CreateWorkspace(ctx, "inbox-"+stamp, store.PlanHobby, alice)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	exec(`UPDATE tenant_members SET created_at = now() - interval '30 days' WHERE tenant_id = $1`, tenant.ID)
	exec(`INSERT INTO push_watermark (id, at, key) VALUES (true, now() - interval '1 hour', '')
	      ON CONFLICT (id) DO UPDATE SET at = EXCLUDED.at, key = ''`)

	app, err := st.CreateApp(ctx, store.App{
		TenantID: tenant.ID, Name: "web-" + stamp, Image: "traefik/whoami",
		Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Creating the service opened its first deploy.
	var deployID string
	if err := pool.QueryRow(ctx, `SELECT id FROM deploys WHERE app_id = $1`, app.ID).Scan(&deployID); err != nil {
		t.Fatal(err)
	}
	if closed, err := st.CloseDeploy(ctx, deployID, store.DeployUpdateFailed, ""); err != nil || !closed {
		t.Fatalf("close deploy: closed=%v err=%v", closed, err)
	}
	fail := func() string {
		t.Helper()
		session, err := st.CreateAgentSession(ctx, store.AgentSession{WorkspaceID: tenant.ID, CreatedBy: alice})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.SetAgentSessionLifecycle(ctx, session.ID, "", "failed", "failed", false); err != nil {
			t.Fatal(err)
		}
		return session.ID
	}
	failed, longEnded := fail(), fail()
	// It ended two days ago and is archived now, which is no news.
	exec(`UPDATE agent_session_turn_events SET recorded_at = now() - interval '2 days' WHERE session_id = $1`, longEnded)
	if _, err := st.SetAgentSessionArchived(ctx, longEnded, true); err != nil {
		t.Fatal(err)
	}

	// Each run is a new process: it reads the durable cursor again.
	inbox := func() map[string]int {
		t.Helper()
		worker := &notifications.PushWorker{Store: st, Clock: func() time.Time { return time.Now().Add(30 * time.Second) }}
		if err := worker.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
		rows, err := st.ListOwnPushNotifications(ctx, tenant.ID, alice, 50, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int{}
		for _, n := range rows {
			got[n.EventType+" "+n.ResourceID]++
		}
		return got
	}
	want := map[string]int{"deploy_failed " + app.ID: 1, "agent_failed " + failed: 1}
	for range 2 {
		if got := inbox(); !maps.Equal(got, want) {
			t.Fatalf("inbox = %v, want %v", got, want)
		}
	}

	exec(`UPDATE push_notifications SET created_at = now() - interval '91 days' WHERE tenant_id = $1 AND event_type = 'deploy_failed'`, tenant.ID)
	delete(want, "deploy_failed "+app.ID)
	if got := inbox(); !maps.Equal(got, want) {
		t.Fatalf("inbox after the retention sweep = %v, want %v", got, want)
	}
}
