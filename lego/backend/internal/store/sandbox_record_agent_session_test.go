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

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w33/m974 t006: a sandbox record keeps the agent session its sandbox was
// bound to, so an ended agent session's sandbox stays hidden from a key
// without the agents permissions. Every read the ended verbs make answers it;
// an ending write fills a record that has none and never replaces one.
func TestSandboxRecordKeepsItsAgentSessionPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-record-session").ID
	stamp := time.Now().UnixNano()
	session, render, filled, kept, expired := fmt.Sprintf("os-s%d", stamp), fmt.Sprintf("sbx-r%d", stamp),
		fmt.Sprintf("os-f%d", stamp), fmt.Sprintf("os-k%d", stamp), fmt.Sprintf("os-x%d", stamp)
	now := time.Now().UTC().Truncate(time.Second)
	ended := now.Add(-time.Minute)
	deadline := now.Add(-30 * time.Second)
	write := func(id, agentSession string, terminatedAt, expiresAt *time.Time) {
		t.Helper()
		if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: id, Owner: "usr-1", View: []byte(`{"id":"` + id + `"}`),
			TerminatedAt: terminatedAt, ExpiresAt: expiresAt, AgentSessionID: agentSession}); err != nil {
			t.Fatal(err)
		}
	}
	write(session, "ags-one", &ended, nil)
	write(render, "", &ended, nil)
	// Recorded live without the session, then ended with it.
	write(filled, "", nil, nil)
	write(filled, "ags-filled", &ended, nil)
	// Recorded live with the session; an end that names none keeps it.
	write(kept, "ags-kept", nil, nil)
	write(kept, "", &ended, nil)
	// Live past its lifetime deadline: the ended reads answer it ended.
	write(expired, "ags-expired", nil, &deadline)

	want := map[string]string{session: "ags-one", render: "", filled: "ags-filled", kept: "ags-kept", expired: "ags-expired"}
	for id, wantSession := range want {
		if r, err := st.EndedSandbox(ctx, ws, id, now); err != nil || r.AgentSessionID != wantSession {
			t.Errorf("EndedSandbox %s = %q (err %v), want %q", id, r.AgentSessionID, err, wantSession)
		}
		if r, err := st.GetSandboxRecord(ctx, ws, id); err != nil || r.AgentSessionID != wantSession {
			t.Errorf("GetSandboxRecord %s = %q (err %v), want %q", id, r.AgentSessionID, err, wantSession)
		}
	}
	list, err := st.EndedSandboxes(ctx, ws, false, now)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range list {
		got[r.SandboxID] = r.AgentSessionID
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("EndedSandboxes sessions = %v, want %v", got, want)
	}
	// An ended record is never rewritten, its session included.
	write(session, "ags-other", &now, nil)
	if r, err := st.EndedSandbox(ctx, ws, session, now); err != nil || r.AgentSessionID != "ags-one" {
		t.Errorf("a second end rewrote the session: %q (err %v)", r.AgentSessionID, err)
	}
}

// Migration 0402 gives the records written before it the session or build
// their sandbox was bound to: from the sandbox -> session map, a dispatch's
// previous sandbox, or a build's sandbox, within the workspace. A Render
// sandbox's record, and one in a workspace nothing binds it in, keep none.
func TestSandboxRecordAgentSessionMigrationBackfills(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	migration := func(path string) {
		t.Helper()
		sql, err := migrationsFS.ReadFile("migrations/" + path)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}
	exec(`CREATE SCHEMA migration_0402_sandbox_record_agent_session;
 SET LOCAL search_path TO migration_0402_sandbox_record_agent_session;
 CREATE TABLE sandbox_records (workspace_id text, sandbox_id text, PRIMARY KEY (workspace_id, sandbox_id));
 CREATE TABLE agent_session_sandboxes (workspace_id text, sandbox_id text, session_id text, PRIMARY KEY (workspace_id, sandbox_id));
 CREATE TABLE agent_session_dispatches (session_id text, turn int, workspace_id text, previous_sandbox_id text NOT NULL DEFAULT '', PRIMARY KEY (session_id, turn));
 CREATE TABLE agent_repo_environment_builds (id text PRIMARY KEY, workspace_id text, sandbox_id text);`)
	for _, r := range [][2]string{
		{"tea-a", "os-bound"}, {"tea-a", "os-reaped"}, {"tea-a", "os-build"}, {"tea-a", "sbx-render"},
		{"tea-b", "os-bound"}, {"tea-a", "os-unbound"},
	} {
		exec(`INSERT INTO sandbox_records VALUES ($1, $2)`, r[0], r[1])
	}
	exec(`INSERT INTO agent_session_sandboxes VALUES ('tea-a', 'os-bound', 'ags-bound')`)
	exec(`INSERT INTO agent_session_dispatches VALUES ('ags-reaped', 2, 'tea-a', 'os-reaped'), ('ags-fresh', 1, 'tea-a', '')`)
	exec(`INSERT INTO agent_repo_environment_builds VALUES ('aeb-build', 'tea-a', 'os-build'), ('aeb-queued', 'tea-a', NULL)`)
	migration("0402_sandbox_record_agent_session.up.sql")

	for key, want := range map[[2]string]string{
		{"tea-a", "os-bound"}:   "ags-bound",
		{"tea-a", "os-reaped"}:  "ags-reaped",
		{"tea-a", "os-build"}:   "aeb-build",
		{"tea-a", "sbx-render"}: "",
		{"tea-a", "os-unbound"}: "",
		// The same substrate id in another workspace is another sandbox.
		{"tea-b", "os-bound"}: "",
	} {
		var got string
		if err := tx.QueryRow(ctx, `SELECT agent_session_id FROM sandbox_records WHERE workspace_id = $1 AND sandbox_id = $2`, key[0], key[1]).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s/%s agent session = %q, want %q", key[0], key[1], got, want)
		}
	}
	// Idempotent, and its rollback removes the column.
	migration("0402_sandbox_record_agent_session.up.sql")
	migration("0402_sandbox_record_agent_session.down.sql")
	var columns int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'migration_0402_sandbox_record_agent_session' AND table_name = 'sandbox_records' AND column_name = 'agent_session_id'`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	if columns != 0 {
		t.Error("the down migration left agent_session_id")
	}
}
