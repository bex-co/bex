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
	"testing"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// Account cleanup moves an automation's recorded app and its consent marker to
// the same deleted marker, so the two still match, and rolling migration 0435
// back keeps an app_disconnected automation paused.
func TestAgentAutomationAppCleanupAndMigrationPG(t *testing.T) {
	s := newReplayTestStore(t)
	ctx := context.Background()
	tenant, err := s.CreateTenant(ctx, "automation-app", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteTenant(ctx, tenant.ID) })
	// Authorized a second before the marker is bumped: the marker is Postgres's
	// clock_timestamp(), and a Docker VM's clock can trail the host's by
	// milliseconds, which made a host time.Now() read as after the revocation.
	app := AutomationApp{Subject: "app-member", ClientID: "app-cleanup", AuthorizedAt: time.Now().Add(-time.Second).UTC().Truncate(time.Microsecond)}
	a, err := s.CreateAgentAutomation(ctx, AgentAutomation{ID: ids.New(ids.AgentAutomation), WorkspaceID: tenant.ID,
		Name: "nightly", Enabled: true, CreatedBy: "someone-else", App: &app})
	if err != nil || a.App == nil || a.App.Subject != app.Subject || a.App.ClientID != app.ClientID || !a.App.AuthorizedAt.Equal(app.AuthorizedAt) {
		t.Fatalf("created = %+v, %v", a, err)
	}
	if err := s.BumpOAuthRevocation(ctx, app.Subject, app.ClientID); err != nil {
		t.Fatal(err)
	}
	const marker = "deleted-app-member"
	t.Cleanup(func() { _, _ = s.Pool.Exec(ctx, `DELETE FROM oauth_revocations WHERE client_id=$1`, app.ClientID) })
	if err := s.CleanupAccountSubject(ctx, app.Subject, marker); err != nil {
		t.Fatal(err)
	}
	if a, err = s.GetAgentAutomation(ctx, a.ID); err != nil || a.App.Subject != marker || a.CreatedBy != "someone-else" {
		t.Fatalf("after cleanup = %+v, %v", a, err)
	}
	if at, revoked, err := s.OAuthRevokedAt(ctx, a.App.Subject, a.App.ClientID); err != nil || !revoked || at.Before(app.AuthorizedAt) {
		t.Fatalf("consent marker after cleanup = %v %v %v", at, revoked, err)
	}

	if _, err := s.SetAgentAutomationPaused(ctx, a.ID, true, AutomationPausedAppDisconnected); err != nil {
		t.Fatal(err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, step := range []string{"down", "up"} {
		sql, err := migrationsFS.ReadFile("migrations/0435_agent_automation_app." + step + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		var enabled bool
		var reason string
		if err := tx.QueryRow(ctx, `SELECT enabled, paused_reason FROM agent_automations WHERE id=$1`, a.ID).Scan(&enabled, &reason); err != nil ||
			enabled || reason != AutomationPausedTemplateInvalid {
			t.Fatalf("after %s: enabled=%v reason=%q %v", step, enabled, reason, err)
		}
	}
}
