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
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

// w32/m298: Render's execution history lists newest first, pages by
// execution id, stops a record once, and is pruned with its sandbox.
func TestSandboxExecutionsPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-execs").ID
	other := lifecycleTenant(t, st, "sandbox-execs-other").ID
	stamp := time.Now().UnixNano()
	box, gone := fmt.Sprintf("sbx-x%d", stamp), fmt.Sprintf("sbx-y%d", stamp)
	base := time.Now().Add(-time.Minute).UTC().Truncate(time.Microsecond)
	ids := make([]string, 3)
	for i := range ids {
		ids[i] = fmt.Sprintf("exe-%d-%d", stamp, i)
		e := SandboxExecution{ID: ids[i], WorkspaceID: ws, SandboxID: box, Type: "runs", Operation: "stream",
			Command: fmt.Sprintf("echo %d", i), Subject: "subject-a", StartedAt: base.Add(time.Duration(i) * time.Second)}
		if err := st.RecordSandboxExecution(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.RecordSandboxExecution(ctx, SandboxExecution{ID: fmt.Sprintf("exe-%d-o", stamp), WorkspaceID: other, SandboxID: box,
		Type: "files", Operation: "upload", Command: "/a", Subject: "s", StartedAt: base}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordSandboxExecution(ctx, SandboxExecution{ID: fmt.Sprintf("exe-%d-bad", stamp), WorkspaceID: ws, SandboxID: box,
		Type: "jobs", Operation: "stream", Subject: "s", StartedAt: base}); err == nil {
		t.Error("an execution type outside Render's runs|files was stored")
	}

	page, err := st.SandboxExecutions(ctx, ws, box, "", 2)
	if err != nil || len(page) != 2 || page[0].ID != ids[2] || page[1].ID != ids[1] {
		t.Fatalf("first page = %+v (err %v), want the two newest, newest first", page, err)
	}
	page, err = st.SandboxExecutions(ctx, ws, box, page[1].ID, 2)
	if err != nil || len(page) != 1 || page[0].ID != ids[0] {
		t.Fatalf("second page = %+v (err %v), want the oldest only", page, err)
	}
	if page, _ = st.SandboxExecutions(ctx, ws, box, "exe-unknown", 10); len(page) != 0 {
		t.Errorf("an unknown cursor returned %d rows", len(page))
	}

	three := 3
	if err := st.StopSandboxExecution(ctx, ws, ids[2], base.Add(time.Hour), &three); err != nil {
		t.Fatal(err)
	}
	// A later stop (the sandbox's finalization) leaves the first one standing.
	if err := st.StopOpenSandboxExecutions(ctx, ws, box, base.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := st.SandboxExecution(ctx, ws, box, ids[2])
	if err != nil || got.ExitCode == nil || *got.ExitCode != 3 || !got.StoppedAt.Equal(base.Add(time.Hour)) {
		t.Fatalf("stopped record = %+v (err %v), want exit 3 at the first stop", got, err)
	}
	if got, _ = st.SandboxExecution(ctx, ws, box, ids[0]); got.StoppedAt == nil || got.ExitCode != nil {
		t.Fatalf("finalized record = %+v, want stopped with no exit code", got)
	}
	if _, err := st.SandboxExecution(ctx, other, box, ids[0]); !errors.Is(err, ErrNotFound) {
		t.Errorf("another workspace read the execution: %v", err)
	}

	// Pruned with its sandbox, and only once the rows are not fresh.
	if err := st.RecordSandboxExecution(ctx, SandboxExecution{ID: fmt.Sprintf("exe-%d-g", stamp), WorkspaceID: ws, SandboxID: gone,
		Type: "runs", Operation: "sync", Subject: "s", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := st.PruneSandboxExecutions(ctx, ws, []string{box}); err != nil {
		t.Fatal(err)
	}
	if page, _ = st.SandboxExecutions(ctx, ws, gone, "", 10); len(page) != 1 {
		t.Fatalf("a fresh row of an unlisted sandbox was pruned")
	}
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_executions SET started_at = now() - interval '1 hour' WHERE workspace_id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	if err := st.PruneSandboxExecutions(ctx, ws, []string{box}); err != nil {
		t.Fatal(err)
	}
	if page, _ = st.SandboxExecutions(ctx, ws, gone, "", 10); len(page) != 0 {
		t.Errorf("a gone sandbox kept %d executions", len(page))
	}
	if page, _ = st.SandboxExecutions(ctx, ws, box, "", 10); len(page) != 3 {
		t.Errorf("a live sandbox lost executions: %d left", len(page))
	}
	// Past the retention, even a live sandbox's oldest record goes.
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_executions SET started_at = now() - interval '31 days' WHERE id = $1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := st.PruneSandboxExecutions(ctx, ws, []string{box}); err != nil {
		t.Fatal(err)
	}
	if page, _ = st.SandboxExecutions(ctx, ws, box, "", 10); len(page) != 2 || slices.ContainsFunc(page, func(e SandboxExecution) bool { return e.ID == ids[0] }) {
		t.Errorf("after the retention prune = %+v, want the two recent records", page)
	}
}

// w22/m1208: a sandbox run session is recorded with operation `session`, and
// its signal death's exit code -1 with it, so its execution reads like any
// other. An operation outside Render's run and file operations is refused.
func TestSandboxExecutionRecordsASessionPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-execs-session").ID
	stamp := time.Now().UnixNano()
	box, id := fmt.Sprintf("sbx-s%d", stamp), fmt.Sprintf("exe-%d-s", stamp)
	start := time.Now().Add(-time.Minute).UTC().Truncate(time.Microsecond)
	if err := st.RecordSandboxExecution(ctx, SandboxExecution{ID: id, WorkspaceID: ws, SandboxID: box, Type: "runs",
		Operation: "session", Command: "sleep 600", Subject: "s", StartedAt: start}); err != nil {
		t.Fatalf("a session's record was refused: %v", err)
	}
	signaled := -1
	if err := st.StopSandboxExecution(ctx, ws, id, start.Add(time.Second), &signaled); err != nil {
		t.Fatal(err)
	}
	got, err := st.SandboxExecution(ctx, ws, box, id)
	if err != nil || got.Operation != "session" || got.Command != "sleep 600" || got.ExitCode == nil || *got.ExitCode != -1 {
		t.Fatalf("session record = %+v (err %v), want operation session, its command and exit code -1", got, err)
	}
	if err := st.RecordSandboxExecution(ctx, SandboxExecution{ID: id + "-x", WorkspaceID: ws, SandboxID: box, Type: "runs",
		Operation: "exec", Subject: "s", StartedAt: start}); err == nil {
		t.Error("an operation outside Render's sync|stream|session|upload|download was stored")
	}
}

// w8/m151: an open execution refreshed by its stream stays open; one whose
// stream went away is stopped at its last heartbeat, or at its start when it
// was never seen; a stopped record is left alone.
func TestSandboxExecutionHeartbeatPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-exec-heartbeat").ID
	stamp := time.Now().UnixNano()
	box := fmt.Sprintf("sbx-h%d", stamp)
	start := time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
	live, seen, never := fmt.Sprintf("exe-%d-live", stamp), fmt.Sprintf("exe-%d-seen", stamp), fmt.Sprintf("exe-%d-never", stamp)
	for _, id := range []string{live, seen, never} {
		if err := st.RecordSandboxExecution(ctx, SandboxExecution{ID: id, WorkspaceID: ws, SandboxID: box, Type: "runs", Operation: "stream", Subject: "s", StartedAt: start}); err != nil {
			t.Fatal(err)
		}
	}
	now := start.Add(time.Hour)
	if err := st.TouchSandboxExecution(ctx, ws, live, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.TouchSandboxExecution(ctx, ws, seen, start.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	// A read says when each was last seen, and that one never was.
	direct := fmt.Sprintf("exe-%d-direct", stamp)
	if err := st.RecordSandboxExecution(ctx, SandboxExecution{ID: direct, WorkspaceID: ws, SandboxID: box, Type: "runs", Operation: "sync", Subject: "s", StartedAt: now, SeenAt: &now}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]*time.Time{live: ptrTime(now.Add(-time.Minute)), never: nil, direct: &now} {
		e, err := st.SandboxExecution(ctx, ws, box, id)
		if err != nil {
			t.Fatal(err)
		}
		if (e.SeenAt == nil) != (want == nil) || (want != nil && !e.SeenAt.Equal(*want)) {
			t.Errorf("%s: seen at %v, want %v", id, e.SeenAt, want)
		}
	}
	if err := st.StopStaleSandboxExecutions(ctx, ws, box, now.Add(-5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]*time.Time{live: nil, seen: ptrTime(start.Add(10 * time.Minute)), never: ptrTime(start)} {
		e, err := st.SandboxExecution(ctx, ws, box, id)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case want == nil && e.StoppedAt != nil:
			t.Errorf("%s: stopped at %v, want open (refreshed a minute ago)", id, e.StoppedAt)
		case want != nil && (e.StoppedAt == nil || !e.StoppedAt.Equal(*want)):
			t.Errorf("%s: stopped at %v, want %v", id, e.StoppedAt, *want)
		}
	}
	// A touch after a stop changes nothing, and a stopped record keeps its end.
	if err := st.TouchSandboxExecution(ctx, ws, never, now); err != nil {
		t.Fatal(err)
	}
	if err := st.StopStaleSandboxExecutions(ctx, ws, box, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if e, _ := st.SandboxExecution(ctx, ws, box, never); e.StoppedAt == nil || !e.StoppedAt.Equal(start) {
		t.Errorf("a stopped record moved: %v, want %v", e.StoppedAt, start)
	}
}

// w3/065: an execution minted without a command gets the one its stream ran,
// once; a recorded command, or another workspace's execution, is untouched.
func TestSetSandboxExecutionCommandPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-exec-command").ID
	other := lifecycleTenant(t, st, "sandbox-exec-command-other").ID
	stamp := time.Now().UnixNano()
	box := fmt.Sprintf("sbx-c%d", stamp)
	at := time.Now().UTC().Truncate(time.Microsecond)
	unbound, bound := fmt.Sprintf("exe-%d-u", stamp), fmt.Sprintf("exe-%d-b", stamp)
	for _, e := range []SandboxExecution{
		{ID: unbound, WorkspaceID: ws, SandboxID: box, Type: "runs", Operation: "stream", Subject: "s", StartedAt: at},
		{ID: bound, WorkspaceID: ws, SandboxID: box, Type: "runs", Operation: "stream", Command: "echo bound", Subject: "s", StartedAt: at},
	} {
		if err := st.RecordSandboxExecution(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SetSandboxExecutionCommand(ctx, other, unbound, "from another workspace"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ id, command string }{{unbound, "echo ran"}, {unbound, "echo again"}, {bound, "echo replaced"}} {
		if err := st.SetSandboxExecutionCommand(ctx, ws, step.id, step.command); err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[string]string{unbound: "echo ran", bound: "echo bound"} {
		got, err := st.SandboxExecution(ctx, ws, box, id)
		if err != nil || got.Command != want {
			t.Errorf("%s command = %q (%v), want %q", id, got.Command, err, want)
		}
	}
}

// w32/m381: the open command records of a sandbox that a probe asks about,
// newest first, with when each was last seen: never a stopped one, a
// transfer, another sandbox's or another workspace's, nor one seen since
// seenBefore, and at most limit of them. A stop before its record's start is
// held to the start.
func TestOpenSandboxExecutionsPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-open-execs").ID
	other := lifecycleTenant(t, st, "sandbox-open-execs-other").ID
	stamp := time.Now().UnixNano()
	box := fmt.Sprintf("sbx-o%d", stamp)
	base := time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
	record := func(id, workspace, sandbox, kind string, started time.Time) string {
		t.Helper()
		id = fmt.Sprintf("exe-%d-%s", stamp, id)
		if err := st.RecordSandboxExecution(ctx, SandboxExecution{ID: id, WorkspaceID: workspace, SandboxID: sandbox,
			Type: kind, Operation: "stream", Subject: "s", StartedAt: started}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	older := record("older", ws, box, "runs", base)
	newer := record("newer", ws, box, "runs", base.Add(time.Minute))
	stopped := record("stopped", ws, box, "runs", base)
	fresh := record("fresh", ws, box, "runs", base)
	record("transfer", ws, box, "files", base)
	record("elsewhere", ws, box+"-2", "runs", base)
	record("foreign", other, box, "runs", base)
	if err := st.StopSandboxExecution(ctx, ws, stopped, base.Add(time.Minute), nil); err != nil {
		t.Fatal(err)
	}
	if err := st.TouchSandboxExecution(ctx, ws, fresh, base.Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	open, err := st.OpenSandboxExecutions(ctx, ws, box, base.Add(10*time.Minute), 10)
	want := []OpenSandboxExecution{{ID: newer, SeenAt: base.Add(time.Minute)}, {ID: older, SeenAt: base}}
	if err != nil || len(open) != 2 || open[0].ID != want[0].ID || !open[0].SeenAt.Equal(want[0].SeenAt) ||
		open[1].ID != want[1].ID || !open[1].SeenAt.Equal(want[1].SeenAt) {
		t.Fatalf("open = %+v (err %v), want %+v", open, err, want)
	}
	if open, err = st.OpenSandboxExecutions(ctx, ws, box, base.Add(10*time.Minute), 1); err != nil || len(open) != 1 || open[0].ID != newer {
		t.Fatalf("open limit 1 = %+v (err %v), want the newest", open, err)
	}
	if err := st.StopSandboxExecution(ctx, ws, older, base.Add(-time.Hour), nil); err != nil {
		t.Fatal(err)
	}
	if got, err := st.SandboxExecution(ctx, ws, box, older); err != nil || got.StoppedAt == nil || !got.StoppedAt.Equal(base) {
		t.Fatalf("stopped before its start = %+v (err %v), want stopped at its start", got, err)
	}
}
