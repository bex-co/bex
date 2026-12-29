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

// w3/m318: a sandbox record outlives the OpenSandbox object. The first end
// wins and keeps the view written at create, an ended record is never
// rewritten as live, the sweeper ends only old
// absent records, and a record ended more than 30 days ago is deleted, along
// with the execution history it kept.
func TestSandboxRecordsPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-records").ID
	other := lifecycleTenant(t, st, "sandbox-records-other").ID
	stamp := time.Now().UnixNano()
	ended, absent, fresh := fmt.Sprintf("sbx-e%d", stamp), fmt.Sprintf("sbx-a%d", stamp), fmt.Sprintf("sbx-f%d", stamp)
	view := func(v string) []byte { return []byte(`{"id":"` + v + `"}`) }
	for _, id := range []string{ended, absent, fresh} {
		if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: id, Owner: "usr-1", View: view("created")}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.EndedSandbox(ctx, ws, ended, time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a live record read as ended: %v", err)
	}

	first := time.Now().UTC().Truncate(time.Second)
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: ended, Owner: "usr-1", View: view("at-end"), TerminatedAt: &first}); err != nil {
		t.Fatal(err)
	}
	later := first.Add(time.Hour)
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: ended, Owner: "usr-1", View: view("again"), TerminatedAt: &later}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: ended, Owner: "usr-1", View: view("revived")}); err != nil {
		t.Fatal(err)
	}
	got, err := st.EndedSandbox(ctx, ws, ended, time.Now())
	if err != nil || got.TerminatedAt == nil || !got.TerminatedAt.Equal(first) || string(got.View) != `{"id": "created"}` || got.Owner != "usr-1" {
		t.Fatalf("ended record = %+v %s (err %v), want the first end and the view written at create", got, got.View, err)
	}
	if _, err := st.EndedSandbox(ctx, other, ended, time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another workspace read the record: %v", err)
	}
	// A sandbox from before records existed is recorded at its end.
	legacy := fmt.Sprintf("sbx-l%d", stamp)
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: legacy, Owner: "usr-2", View: view("legacy"), TerminatedAt: &first}); err != nil {
		t.Fatal(err)
	}

	// The sweeper ends only absent records older than ten minutes.
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_records SET created_at = now() - interval '1 hour' WHERE workspace_id = $1 AND sandbox_id <> $2`, ws, fresh); err != nil {
		t.Fatal(err)
	}
	swept := first.Add(2 * time.Minute)
	if err := st.EndAbsentSandboxes(ctx, ws, nil, swept); err != nil {
		t.Fatal(err)
	}
	list, err := st.EndedSandboxes(ctx, ws, false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, r := range list {
		listed = append(listed, r.SandboxID)
	}
	if want := []string{absent, ended, legacy}; !slices.Equal(listed, want) {
		t.Fatalf("ended records = %v, want %v newest first and not the fresh %s", listed, want, fresh)
	}
	if workspaces, err := st.RecordedSandboxWorkspaces(ctx, absent, []string{other, ws}); err != nil || !slices.Equal(workspaces, []string{ws}) {
		t.Fatalf("ended workspaces of %s = %v (err %v), want [%s]", absent, workspaces, err, ws)
	}

	// An ended sandbox's executions survive the prune of absent sandboxes.
	if err := st.RecordSandboxExecution(ctx, SandboxExecution{ID: "sbe-" + ended, WorkspaceID: ws, SandboxID: ended, Type: "runs", Operation: "sync", Command: "ls", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_executions SET started_at = now() - interval '1 hour' WHERE workspace_id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	if err := st.PruneSandboxExecutions(ctx, ws, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SandboxExecution(ctx, ws, ended, "sbe-"+ended); err != nil {
		t.Fatalf("an ended sandbox's execution was pruned: %v", err)
	}

	// Thirty days after its end a record is deleted.
	if err := st.ExpireSandboxRecords(ctx, first.Add(SandboxRecordRetention+time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.EndedSandbox(ctx, ws, ended, time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a record ended 30 days ago is still readable: %v", err)
	}
	if _, err := st.EndedSandbox(ctx, ws, absent, time.Now()); err != nil {
		t.Fatalf("a record ended within 30 days expired: %v", err)
	}
}

// w32/017: an absent record past its lifetime deadline ends at that deadline at
// once, however young; a young one before its deadline, or with none, waits
// out the ten-minute create guard; SetSandboxExpiry moves a live deadline and
// leaves an ended record alone.
func TestEndAbsentSandboxesEndsAnExpiredRecordAtItsDeadline(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-expiry").ID
	stamp := time.Now().UnixNano()
	expired, moved, noDeadline := fmt.Sprintf("sbx-x%d", stamp), fmt.Sprintf("sbx-m%d", stamp), fmt.Sprintf("sbx-n%d", stamp)
	now := time.Now().UTC().Truncate(time.Second)
	deadline := now.Add(-30 * time.Second)
	future := now.Add(time.Hour)
	for id, expires := range map[string]*time.Time{expired: &deadline, moved: &deadline, noDeadline: nil} {
		if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: id, Owner: "usr-1", View: []byte(`{}`), ExpiresAt: expires}); err != nil {
			t.Fatal(err)
		}
	}
	// A resume moved this one's deadline past now; a resume of a sandbox with
	// no timeout clears it.
	if err := st.SetSandboxExpiry(ctx, ws, moved, &future); err != nil {
		t.Fatal(err)
	}
	cleared := fmt.Sprintf("sbx-c%d", stamp)
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: cleared, Owner: "usr-1", View: []byte(`{}`), ExpiresAt: &deadline}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSandboxExpiry(ctx, ws, cleared, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.EndAbsentSandboxes(ctx, ws, nil, now); err != nil {
		t.Fatal(err)
	}
	got, err := st.EndedSandbox(ctx, ws, expired, time.Now())
	if err != nil || got.TerminatedAt == nil || !got.TerminatedAt.Equal(deadline) {
		t.Fatalf("expired record = %+v (err %v), want ended at its deadline %s", got, err, deadline)
	}
	for _, id := range []string{moved, noDeadline, cleared} {
		if _, err := st.EndedSandbox(ctx, ws, id, time.Now()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("young record %s ended before its deadline: %v", id, err)
		}
	}
	// Past the guard, both end at the sweep: the one without a deadline, and the
	// one OpenSandbox deleted before its deadline (never a future end).
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_records SET created_at = now() - interval '1 hour' WHERE workspace_id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	if err := st.EndAbsentSandboxes(ctx, ws, nil, now); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{noDeadline, moved} {
		if got, err := st.EndedSandbox(ctx, ws, id, time.Now()); err != nil || got.TerminatedAt == nil || !got.TerminatedAt.Equal(now) {
			t.Fatalf("old absent record %s = %+v (err %v), want ended at the sweep %s", id, got, err, now)
		}
	}
	// An ended record's deadline does not move.
	if err := st.SetSandboxExpiry(ctx, ws, expired, &future); err != nil {
		t.Fatal(err)
	}
	var expires *time.Time
	if err := st.Pool.QueryRow(ctx, `SELECT expires_at FROM sandbox_records WHERE workspace_id = $1 AND sandbox_id = $2`, ws, expired).Scan(&expires); err != nil || expires == nil || !expires.Equal(deadline) {
		t.Fatalf("ended record's deadline = %v (err %v), want unchanged %s", expires, err, deadline)
	}

	// GetSandboxRecord returns live records (TerminatedAt == nil), ended records,
	// and ErrNotFound when absent.
	liveID := fmt.Sprintf("sbx-liveget-%d", time.Now().UnixNano())
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: liveID, Owner: "u", View: []byte(`{"id":"` + liveID + `"}`), ExpiresAt: &future}); err != nil {
		t.Fatal(err)
	}
	gotLive, err := st.GetSandboxRecord(ctx, ws, liveID)
	if err != nil || gotLive.TerminatedAt != nil || gotLive.ExpiresAt == nil || !gotLive.ExpiresAt.Equal(future) {
		t.Fatalf("GetSandboxRecord live = (%+v, %v)", gotLive, err)
	}
	gotEnded, err := st.GetSandboxRecord(ctx, ws, expired)
	if err != nil || gotEnded.TerminatedAt == nil {
		t.Fatalf("GetSandboxRecord ended = (%+v, %v)", gotEnded, err)
	}
	if _, err := st.GetSandboxRecord(ctx, ws, "sbx-nonexistent"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetSandboxRecord missing err = %v, want ErrNotFound", err)
	}
}

// w8-routine/434: before the sweep records it, a settled live record past its
// deadline already reads ended at that deadline on the three ended reads, as
// the sweep then writes it; one before its deadline, without one, or still
// creating does not, and a recorded end wins over the deadline.
func TestEndedReadsAnswerADeadlineBeforeTheSweepPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-deadline-reads").ID
	stamp := time.Now().UnixNano()
	expired, future, noDeadline, creating, ended := fmt.Sprintf("sbx-x%d", stamp), fmt.Sprintf("sbx-u%d", stamp),
		fmt.Sprintf("sbx-n%d", stamp), fmt.Sprintf("sbx-c%d", stamp), fmt.Sprintf("sbx-e%d", stamp)
	now := time.Now().UTC().Truncate(time.Microsecond)
	deadline, later, endedAt := now.Add(-30*time.Second), now.Add(time.Hour), now.Add(-time.Hour)
	until := now.Add(7 * time.Minute)
	for _, r := range []SandboxRecord{
		{SandboxID: expired, ExpiresAt: &deadline},
		{SandboxID: future, ExpiresAt: &later},
		{SandboxID: noDeadline},
		{SandboxID: creating, ExpiresAt: &deadline, CreatingUntil: &until},
		{SandboxID: ended, ExpiresAt: &deadline, TerminatedAt: &endedAt},
	} {
		r.WorkspaceID, r.Owner, r.View = ws, "usr-1", []byte(`{}`)
		if err := st.RecordSandbox(ctx, r); err != nil {
			t.Fatal(err)
		}
	}

	got, err := st.EndedSandbox(ctx, ws, expired, now)
	if err != nil || got.TerminatedAt == nil || !got.TerminatedAt.Equal(deadline) || got.Errored || got.Owner != "usr-1" {
		t.Fatalf("record past its deadline = %+v (err %v), want ended at %s", got, err, deadline)
	}
	if _, err := st.EndedSandbox(ctx, ws, expired, deadline.Add(-time.Second)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("record read a second before its deadline: %v, want not found", err)
	}
	for _, id := range []string{future, noDeadline, creating} {
		if _, err := st.EndedSandbox(ctx, ws, id, now); !errors.Is(err, ErrNotFound) {
			t.Fatalf("record %s read as ended: %v", id, err)
		}
	}
	if got, err := st.EndedSandbox(ctx, ws, ended, now); err != nil || !got.TerminatedAt.Equal(endedAt) {
		t.Fatalf("ended record = %+v (err %v), want its recorded end %s, not its deadline", got, err, endedAt)
	}

	listed := func(erroredOnly bool, at time.Time) []string {
		t.Helper()
		records, err := st.EndedSandboxes(ctx, ws, erroredOnly, at)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range records {
			out = append(out, r.SandboxID)
		}
		return out
	}
	if got, want := listed(false, now), []string{expired, ended}; !slices.Equal(got, want) {
		t.Fatalf("ended records = %v, want %v, most recently ended first", got, want)
	}
	if got := listed(false, deadline.Add(-time.Second)); !slices.Equal(got, []string{ended}) {
		t.Fatalf("ended records before the deadline = %v, want only %s", got, ended)
	}
	if got := listed(true, now); len(got) != 0 {
		t.Fatalf("errored records = %v, want none: a deadline is not a failed create", got)
	}

	// The sweep then writes the end the reads answered.
	if err := st.EndAbsentSandboxes(ctx, ws, []string{future, noDeadline}, now); err != nil {
		t.Fatal(err)
	}
	if r, err := st.GetSandboxRecord(ctx, ws, expired); err != nil || r.TerminatedAt == nil || !r.TerminatedAt.Equal(deadline) {
		t.Fatalf("swept record = %+v (err %v), want ended at the deadline the reads answered, %s", r, err, deadline)
	}
}

// w22/m791: a record whose create is in flight. It is listed as creating and
// routes a by-id verb; exactly one of the settle, the failure and a
// terminate's end claims it; the sweep of absent records leaves it alone; a
// failure reads errored, ended at the failure, in the errored read; a terminate
// during the create keeps the create until it is cleared; and a terminate of
// an errored record turns it terminated.
func TestSandboxRecordCreatesInFlightPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-creates").ID
	stamp := time.Now().UnixNano()
	settled, failed, ended := fmt.Sprintf("sbx-s%d", stamp), fmt.Sprintf("sbx-x%d", stamp), fmt.Sprintf("sbx-t%d", stamp)
	until := time.Now().Add(7 * time.Minute).UTC().Truncate(time.Second)
	for _, id := range []string{settled, failed, ended} {
		if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: id, Owner: "usr-1", View: []byte(`{}`), CreatingUntil: &until}); err != nil {
			t.Fatal(err)
		}
	}
	creating := func() []string {
		t.Helper()
		records, err := st.CreatingSandboxes(ctx, ws)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range records {
			out = append(out, r.SandboxID)
		}
		return out
	}
	if got, want := creating(), []string{ended, settled, failed}; !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))) {
		t.Fatalf("creates in flight = %v, want %v", got, want)
	}
	if workspaces, err := st.RecordedSandboxWorkspaces(ctx, settled, []string{ws}); err != nil || !slices.Equal(workspaces, []string{ws}) {
		t.Fatalf("routing of a create in flight = %v (err %v), want [%s]", workspaces, err, ws)
	}
	// The sweep of absent records leaves a create in flight, however old.
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_records SET created_at = now() - interval '1 hour' WHERE workspace_id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	if err := st.EndAbsentSandboxes(ctx, ws, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.EndedSandbox(ctx, ws, settled, time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the absent-record sweep ended a create in flight: %v", err)
	}

	if ok, err := st.SettleSandboxCreate(ctx, ws, settled); err != nil || !ok {
		t.Fatalf("settle = %v (err %v), want it claimed", ok, err)
	}
	if ok, _ := st.SettleSandboxCreate(ctx, ws, settled); ok {
		t.Fatal("a second settle claimed the create again")
	}
	if ok, _ := st.FailSandboxCreate(ctx, ws, settled, time.Now()); ok {
		t.Fatal("a failure claimed a settled create")
	}
	if ok, err := st.EndSandboxCreate(ctx, ws, settled, time.Now()); err != nil || ok {
		t.Fatalf("end of a settled create = %v (err %v), want it refused: its sandbox runs", ok, err)
	}
	if r, err := st.GetSandboxRecord(ctx, ws, settled); err != nil || r.CreatingUntil != nil || r.TerminatedAt != nil || r.Errored {
		t.Fatalf("settled record = %+v (err %v), want live", r, err)
	}

	at := time.Now().UTC().Truncate(time.Second)
	if ok, err := st.FailSandboxCreate(ctx, ws, failed, at); err != nil || !ok {
		t.Fatalf("fail = %v (err %v), want it claimed", ok, err)
	}
	if ok, _ := st.SettleSandboxCreate(ctx, ws, failed); ok {
		t.Fatal("a settle claimed a failed create")
	}
	if ok, _ := st.EndSandboxCreate(ctx, ws, failed, at.Add(time.Minute)); ok {
		t.Fatal("a terminate's end claimed a failed create")
	}
	if r, err := st.EndedSandbox(ctx, ws, failed, time.Now()); err != nil || !r.Errored || r.TerminatedAt == nil || !r.TerminatedAt.Equal(at) {
		t.Fatalf("failed record = %+v (err %v), want errored, ended at %s", r, err, at)
	}

	if ok, _ := st.EndSandboxCreate(ctx, lifecycleTenant(t, st, "sandbox-creates-other").ID, ended, at); ok {
		t.Fatal("another workspace's end claimed the create")
	}
	if ok, err := st.EndSandboxCreate(ctx, ws, ended, at); err != nil || !ok {
		t.Fatalf("end = %v (err %v), want it claimed", ok, err)
	}
	if ok, _ := st.EndSandboxCreate(ctx, ws, ended, at.Add(time.Minute)); ok {
		t.Fatal("a second end claimed the create again")
	}
	if ok, _ := st.SettleSandboxCreate(ctx, ws, ended); ok {
		t.Fatal("a settle claimed a create a terminate ended")
	}
	if ok, _ := st.FailSandboxCreate(ctx, ws, ended, at); ok {
		t.Fatal("a failure claimed a create a terminate ended")
	}
	if got := creating(); !slices.Equal(got, []string{ended}) {
		t.Fatalf("creates in flight = %v, want only the terminated %s until it is cleared", got, ended)
	}
	if err := st.ClearSandboxCreate(ctx, ws, ended); err != nil {
		t.Fatal(err)
	}
	if got := creating(); len(got) != 0 {
		t.Fatalf("creates in flight after the clear = %v", got)
	}
	if r, err := st.EndedSandbox(ctx, ws, ended, time.Now()); err != nil || r.Errored || !r.TerminatedAt.Equal(at) {
		t.Fatalf("terminated record = %+v (err %v), want terminated at %s, not errored", r, err, at)
	}

	errored, err := st.EndedSandboxes(ctx, ws, true, time.Now())
	if err != nil || len(errored) != 1 || errored[0].SandboxID != failed {
		t.Fatalf("errored records = %+v (err %v), want only %s", errored, err, failed)
	}
	if all, err := st.EndedSandboxes(ctx, ws, false, time.Now()); err != nil || len(all) != 2 {
		t.Fatalf("ended records = %+v (err %v), want the errored and the terminated", all, err)
	}
	later := at.Add(time.Minute)
	if ok, err := st.EndErroredSandbox(ctx, ws, failed, later); err != nil || !ok {
		t.Fatalf("terminate of the errored = %v (err %v)", ok, err)
	}
	if r, err := st.EndedSandbox(ctx, ws, failed, time.Now()); err != nil || r.Errored || !r.TerminatedAt.Equal(later) {
		t.Fatalf("terminated errored record = %+v (err %v), want terminated at %s", r, err, later)
	}
	if ok, _ := st.EndErroredSandbox(ctx, ws, ended, later); ok {
		t.Fatal("a terminated record ended again as errored")
	}
}

// w6/m888 t004: the shared filesystems a sandbox mounts are written with its
// record at create and read back by sandbox id, for a live record and an
// ended one alike: the ending write, which carries none, keeps them. A record
// that mounts none, an id with no record and another workspace's record are
// absent, and the column holds SQL NULL for a sandbox that mounts none.
func TestSandboxSharedFilesystemMountsPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-sfs-mounts").ID
	other := lifecycleTenant(t, st, "sandbox-sfs-mounts-other").ID
	fs, _, err := st.EnsureSharedFilesystem(ctx, ws, SandboxGroupRegion, "agent-data")
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UnixNano()
	mounted, plain, missing := fmt.Sprintf("sbx-m%d", stamp), fmt.Sprintf("sbx-p%d", stamp), fmt.Sprintf("sbx-x%d", stamp)
	mounts := []SandboxSharedFilesystemMount{{SharedFilesystemID: fs.ID, Name: fs.Name, MountPath: "/data"}}
	until := time.Now().Add(time.Hour)
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: mounted, Owner: "usr-1", View: []byte(`{}`), CreatingUntil: &until, SharedFilesystems: mounts}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: plain, Owner: "usr-1", View: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	// The same sandbox id in another workspace, mounting nothing.
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: other, SandboxID: mounted, Owner: "usr-2", View: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}

	read := func(workspaceID string) map[string][]SandboxSharedFilesystemMount {
		t.Helper()
		got, err := st.SandboxSharedFilesystems(ctx, workspaceID, []string{mounted, plain, missing})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := read(ws); len(got) != 1 || !slices.Equal(got[mounted], mounts) {
		t.Fatalf("mounts = %+v, want only %s's %+v", got, mounted, mounts)
	}
	if got := read(other); len(got) != 0 {
		t.Fatalf("another workspace's mounts = %+v, want none", got)
	}
	var isNull bool
	if err := st.Pool.QueryRow(ctx, `SELECT shared_filesystems IS NULL FROM sandbox_records WHERE workspace_id = $1 AND sandbox_id = $2`, ws, plain).Scan(&isNull); err != nil || !isNull {
		t.Fatalf("a record that mounts none holds shared_filesystems IS NULL = %v (err %v), want true", isNull, err)
	}

	ended := time.Now().UTC()
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: mounted, Owner: "usr-1", View: []byte(`{}`), TerminatedAt: &ended}); err != nil {
		t.Fatal(err)
	}
	if got := read(ws); !slices.Equal(got[mounted], mounts) {
		t.Fatalf("mounts after the end = %+v, want the ones written at create %+v", got, mounts)
	}
	if got, err := st.SandboxSharedFilesystems(ctx, ws, nil); err != nil || len(got) != 0 {
		t.Fatalf("mounts of no sandbox = %+v (err %v), want none", got, err)
	}
}

// w6/m888 t006: a workspace's shared filesystems and the mounts its sandboxes'
// records keep go with its tenant row (migrations 0392 and 0224 cascade), so
// a deleted workspace leaves no row naming a filesystem; the store's data is
// the purge's and the orphan sweep's (internal/sandbox).
func TestSharedFilesystemsGoWithTheirWorkspacePG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sfs-cascade").ID
	fs, _, err := st.EnsureSharedFilesystem(ctx, ws, SandboxGroupRegion, "agent-data")
	if err != nil {
		t.Fatal(err)
	}
	sandboxID := fmt.Sprintf("sbx-c%d", time.Now().UnixNano())
	mounts := []SandboxSharedFilesystemMount{{SharedFilesystemID: fs.ID, Name: fs.Name, MountPath: "/data"}}
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: sandboxID, Owner: "usr-1", View: []byte(`{}`), SharedFilesystems: mounts}); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteTenant(ctx, ws); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM shared_filesystems WHERE workspace_id = $1 OR id = $2`, ws, fs.ID).Scan(&left); err != nil || left != 0 {
		t.Fatalf("shared filesystem rows left after the workspace's delete = %d (err %v), want none", left, err)
	}
	if got, err := st.SandboxSharedFilesystems(ctx, ws, []string{sandboxID}); err != nil || len(got) != 0 {
		t.Fatalf("mounts left after the workspace's delete = %+v (err %v), want none", got, err)
	}
}

// w33/m1059: SandboxRecordImages batch-reads create-time view->>'image' scoped
// to one workspace, omitting missing/empty images, and CreatingSandboxes
// returns AgentSessionID.
func TestSandboxRecordImagesAndCreatingAgentSessionPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "rec-img-a").ID
	other := lifecycleTenant(t, st, "rec-img-b").ID
	stamp := time.Now().UnixNano()
	withImg := fmt.Sprintf("sbx-img-%d", stamp)
	noImg := fmt.Sprintf("sbx-noimg-%d", stamp)
	missing := fmt.Sprintf("sbx-miss-%d", stamp)
	until := time.Now().UTC().Add(7 * time.Minute)

	if err := st.RecordSandbox(ctx, SandboxRecord{
		WorkspaceID: ws, SandboxID: withImg, Owner: "usr-1",
		View: []byte(`{"id":"` + withImg + `","image":"sbb-00000000000000000000"}`), CreatingUntil: &until, AgentSessionID: "ags-123",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordSandbox(ctx, SandboxRecord{
		WorkspaceID: ws, SandboxID: noImg, Owner: "usr-1", View: []byte(`{"id":"` + noImg + `"}`),
	}); err != nil {
		t.Fatal(err)
	}
	got, err := st.SandboxRecordImages(ctx, ws, []string{withImg, noImg, missing})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[withImg] != "sbb-00000000000000000000" {
		t.Fatalf("SandboxRecordImages(%s) = %v, want only %s", ws, got, withImg)
	}
	if foreign, err := st.SandboxRecordImages(ctx, other, []string{withImg}); err != nil || len(foreign) != 0 {
		t.Fatalf("SandboxRecordImages(other) = %v (%v), want empty", foreign, err)
	}
	if empty, err := st.SandboxRecordImages(ctx, ws, nil); err != nil || len(empty) != 0 {
		t.Fatalf("SandboxRecordImages(nil) = %v (%v), want empty", empty, err)
	}
	creating, err := st.CreatingSandboxes(ctx, ws)
	if err != nil || len(creating) != 1 || creating[0].SandboxID != withImg || creating[0].AgentSessionID != "ags-123" {
		t.Fatalf("CreatingSandboxes = %+v (%v), want %s with AgentSessionID ags-123", creating, err, withImg)
	}
}

// The routing read finds a record in any state, live and settled included
// (w6/483), in the workspaces it is asked about and in no other.
func TestRecordedSandboxWorkspacesReadsOnlyTheWorkspacesAskedPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws, other := lifecycleTenant(t, st, "sandbox-routing").ID, lifecycleTenant(t, st, "sandbox-routing-other").ID
	stamp := time.Now().UnixNano()
	past, future := time.Now().Add(-time.Minute), time.Now().Add(time.Hour)
	for name, r := range map[string]SandboxRecord{
		"creating":          {CreatingUntil: &future},
		"settled":           {},
		"settled, expiring": {ExpiresAt: &future},
		"past its deadline": {ExpiresAt: &past},
		"ended":             {TerminatedAt: &past},
	} {
		r.WorkspaceID, r.Owner, r.View = ws, "usr-1", []byte(`{}`)
		r.SandboxID = fmt.Sprintf("sbx-%d-%s", stamp, name)
		if err := st.RecordSandbox(ctx, r); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ asked, want []string }{
			{[]string{other, ws}, []string{ws}},
			{[]string{other}, nil},
			{nil, nil},
		} {
			if got, err := st.RecordedSandboxWorkspaces(ctx, r.SandboxID, tc.asked); err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("%s: holders among %v = %v (err %v), want %v", name, tc.asked, got, err, tc.want)
			}
		}
	}
}
