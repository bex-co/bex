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
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Migration 0482 takes a person off the refused rows of a workspace they were
// never in. Everyone who was in it, or may have been, and every caller that is
// not a person keeps their rows as they are.
func TestRefusedCallersMigrationPG(t *testing.T) {
	ctx := t.Context()
	db, m := databaseAt(t, ctx, 481)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const (
		// home has recorded every join; unrecorded has an accepted invite with
		// no row. The log begins between the two organizations.
		home, unrecorded, oldOrgs, newOrgs, elsewhere = "tea-home", "tea-unrecorded", "tea-old-org", "tea-new-org", "tea-elsewhere"
		oldOrg, newOrg, unlisted                      = "org-old", "org-new", "tea-deleted"
		stranger                                      = "stranger"
		session, oauth2                               = core.MethodSession, core.MethodOAuth2
	)
	logBegins := time.Now().UTC().AddDate(0, 0, -30)
	for _, id := range []string{home, unrecorded, oldOrgs, newOrgs, elsewhere} {
		exec(`INSERT INTO tenants (id, name, plan) VALUES ($1, $1, 'scale')`, id)
	}
	exec(`UPDATE tenants SET owner_identity_id = 'founder' WHERE id = $1`, home)
	exec(`INSERT INTO organizations (id, name, primary_workspace_id, created_at) VALUES ($1, $1, $2, $3), ($4, $4, $5, $6)`,
		oldOrg, oldOrgs, logBegins.Add(-time.Hour), newOrg, newOrgs, logBegins.Add(time.Hour))
	exec(`UPDATE tenants t SET organization_id = o.id FROM organizations o WHERE o.primary_workspace_id = t.id`)
	exec(`INSERT INTO tenant_members (tenant_id, subject, role, kind, created_by) VALUES
		($1, 'member', 'viewer', 'user', NULL), ($1, 'own-key', 'developer', 'machine', 'key-maker')`, home)
	exec(`INSERT INTO tenant_invites (id, tenant_id, email, role, token_hash, expires_at, accepted_at) VALUES
		('inv-recorded', $1, 'left@example.com', 'viewer', 'a', $3, $3), ('inv-waiting', $1, 'invited@example.com', 'viewer', 'b', $3, NULL),
		('inv-unrecorded', $2, 'before@example.com', 'viewer', 'c', $3, $3)`, home, unrecorded, logBegins)

	record := func(id, log, caller, method, verb, target string, outcome core.AuditOutcome) {
		t.Helper()
		exec(`INSERT INTO audit_events (id, workspace_id, caller, caller_method, verb, resource, target, outcome, at, relation, source_ip, user_agent)
			VALUES ($1, $2, $3, $4, $5, 'workspace:' || $2, $6, $7, $8, 'can_operate', '198.51.100.23', 'Mozilla/5.0')`,
			id, log, caller, method, verb, target, string(outcome), logBegins)
	}
	record("joined", home, "left", session, core.AuditVerbInviteAccepted, core.InviteTarget("inv-recorded"), core.AuditAllowed)
	record("removed", home, "admin", session, core.AuditVerbMemberRemoved, core.MemberTarget("removed"), core.AuditAllowed)
	record("own", elsewhere, stranger, session, "apps.Suspend", "service:web", core.AuditAllowed)

	cases := []struct {
		name, log, caller, method string
		app, ownTarget, cleared   bool
	}{
		{name: "a stranger", log: home, caller: stranger, method: session, cleared: true},
		{name: "a stranger, through an app", log: home, caller: stranger, method: oauth2, app: true, cleared: true},
		{name: "a stranger, over SSH", log: home, caller: "ssh-stranger", method: core.MethodSSH, cleared: true},
		{name: "a stranger who is their own target", log: home, caller: stranger, method: session, ownTarget: true, cleared: true},
		{name: "a stranger, in an organization the log saw begin", log: newOrgs, caller: stranger, method: session, cleared: true},

		{name: "a member", log: home, caller: "member", method: session},
		{name: "a former member the log saw join", log: home, caller: "left", method: session},
		{name: "a former member the log saw removed", log: home, caller: "removed", method: session},
		{name: "a former member whose API key is still bound", log: home, caller: "key-maker", method: session},
		{name: "the person the workspace was made for", log: home, caller: "founder", method: session},
		{name: "the workspace's API key", log: home, caller: "own-key", method: oauth2},
		{name: "an API key bound nowhere", log: home, caller: "revoked-key", method: oauth2},
		{name: "an S3 key", log: home, caller: "s3-key", method: core.MethodS3Key},
		{name: "a sandbox", log: home, caller: "sandbox", method: "sandbox"},
		{name: "a deleted account", log: home, caller: "deleted:own-1", method: session},
		{name: "anybody, where a join left no row", log: unrecorded, caller: stranger, method: session},
		{name: "anybody, in an organization older than the log", log: oldOrgs, caller: stranger, method: session},
		{name: "a person in an organization's log", log: newOrg, caller: stranger, method: session},
		{name: "a person in the log of a deleted workspace", log: unlisted, caller: stranger, method: session},
	}
	for _, tc := range cases {
		target := "service:web"
		if tc.ownTarget {
			target = core.MemberTarget(tc.caller)
		}
		record(tc.name, tc.log, tc.caller, tc.method, "apps.Suspend", target, core.AuditDenied)
		if tc.app {
			exec(`UPDATE audit_events SET oauth_client_id = 'app', oauth_audience = 'https://api.example.com', oauth_scopes = '{bex.read}' WHERE id = $1`, tc.name)
		}
	}
	rows := func() map[string]map[string]any {
		t.Helper()
		found, err := db.Query(ctx, `SELECT to_jsonb(e) FROM audit_events e`)
		if err != nil {
			t.Fatal(err)
		}
		list, err := pgx.CollectRows(found, pgx.RowTo[map[string]any])
		if err != nil {
			t.Fatal(err)
		}
		byID := map[string]map[string]any{}
		for _, row := range list {
			byID[row["id"].(string)] = row
		}
		return byID
	}
	want := rows()
	for _, tc := range cases {
		if !tc.cleared {
			continue
		}
		row := want[tc.name]
		row["caller"] = ""
		for _, column := range []string{"source_ip", "user_agent", "oauth_client_id", "oauth_audience", "oauth_scopes"} {
			row[column] = nil
		}
		if tc.ownTarget {
			row["target"] = ""
		}
	}

	raw, err := migrationsFS.ReadFile("migrations/0482_audit_refused_callers.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	// The log takes rows while the migration's transaction is open.
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, string(raw)); err != nil {
		t.Fatal(err)
	}
	waits, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := db.Exec(waits, `INSERT INTO audit_events (id, workspace_id, verb, resource, outcome, at) VALUES ('meanwhile', $1, 'apps.Suspend', '', 'denied', now())`, home); err != nil {
		t.Errorf("a row written while the migration runs: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	exec(`DELETE FROM audit_events WHERE id = 'meanwhile'`)

	if err := m.Migrate(482); err != nil {
		t.Fatal(err)
	}
	got := rows()
	for id, row := range want {
		if !reflect.DeepEqual(got[id], row) {
			t.Errorf("%s: the row is %v, want %v", id, got[id], row)
		}
	}
	again, err := db.Exec(ctx, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if again.RowsAffected() != 0 {
		t.Errorf("a second run changed %d rows, want none", again.RowsAffected())
	}
}
