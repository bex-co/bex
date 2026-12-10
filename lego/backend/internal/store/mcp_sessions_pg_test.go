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
)

// An MCP session's selected workspace (w37/m946): read back only for the
// session and caller that selected it, replaced by the next selection, alive
// for MCPSessionTTL after it was last set or read, deleted once expired by the
// next selection, and by account cleanup.
func TestMCPSessionWorkspacePG(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	const (
		session = "mcp-session-00000000-0000-4000-8000-000000000946"
		other   = "mcp-session-00000000-0000-4000-8000-000000000947"
		subject = "identity-mcp-session-a"
	)
	if _, err := st.Pool.Exec(ctx, `DELETE FROM mcp_session_workspaces WHERE subject IN ($1, 'identity-mcp-session-b')`, subject); err != nil {
		t.Fatal(err)
	}
	read := func(session, subject string, at time.Time) string {
		t.Helper()
		got, err := st.MCPSessionWorkspace(ctx, session, subject, at)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	if got := read(session, subject, now); got != "" {
		t.Fatalf("never selected = %q, want none", got)
	}
	if err := st.SetMCPSessionWorkspace(ctx, session, subject, "tea-first", now); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMCPSessionWorkspace(ctx, session, subject, "tea-second", now); err != nil {
		t.Fatal(err)
	}
	if got := read(session, subject, now); got != "tea-second" {
		t.Fatalf("selected = %q, want the last selection tea-second", got)
	}
	if got := read(other, subject, now); got != "" {
		t.Fatalf("another session = %q, want none", got)
	}
	if got := read(session, "identity-mcp-session-b", now); got != "" {
		t.Fatalf("another caller in the same session = %q, want none", got)
	}

	// Each read slides the expiry: three reads a minute short of it apart.
	for range 3 {
		now = now.Add(MCPSessionTTL - time.Minute)
		if got := read(session, subject, now); got != "tea-second" {
			t.Fatalf("read %s after the last = %q, want tea-second", MCPSessionTTL-time.Minute, got)
		}
	}
	now = now.Add(MCPSessionTTL)
	if got := read(session, subject, now); got != "" {
		t.Fatalf("read %s after the last = %q, want it expired", MCPSessionTTL, got)
	}

	// The next selection, by anyone, deletes the expired row.
	if err := st.SetMCPSessionWorkspace(ctx, other, "identity-mcp-session-b", "tea-first", now); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM mcp_session_workspaces WHERE session_id = $1`, session).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("expired rows = %d, %v; want them deleted", rows, err)
	}

	if err := st.SetMCPSessionWorkspace(ctx, session, subject, "tea-first", now); err != nil {
		t.Fatal(err)
	}
	if err := st.CleanupAccountSubject(ctx, subject, "deleted-user-mcp"); err != nil {
		t.Fatal(err)
	}
	if got := read(session, subject, now); got != "" {
		t.Fatalf("after account cleanup = %q, want none", got)
	}
	if got := read(other, "identity-mcp-session-b", now); got != "tea-first" {
		t.Fatalf("another account's selection after cleanup = %q, want it kept", got)
	}
}
