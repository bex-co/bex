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
	"strings"
	"sync"
	"testing"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w6/m888 t003: a shared filesystem's name is unique in its workspace. The
// first ensure creates it with an sfs- id; every later one returns that row
// and writes nothing, an ensure naming another region included (the caller
// refuses that one). Another workspace's name is another filesystem, the list
// is one workspace's, newest first, the database refuses a name outside
// Render's rule and an unknown workspace, and a workspace's rows go with it.
func TestSharedFilesystemsPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sfs").ID
	other := lifecycleTenant(t, st, "sfs-other").ID

	data, created, err := st.EnsureSharedFilesystem(ctx, ws, "oregon", "data")
	if err != nil || !created {
		t.Fatalf("first ensure = %+v created=%v err=%v, want a new row", data, created, err)
	}
	if !ids.Is(ids.SharedFilesystem, data.ID) || data.WorkspaceID != ws || data.Name != "data" || data.Region != "oregon" || data.CreatedAt.IsZero() {
		t.Fatalf("row = %+v, want an sfs- id in %s, data, oregon", data, ws)
	}
	again, created, err := st.EnsureSharedFilesystem(ctx, ws, "oregon", "data")
	if err != nil || created || again != data {
		t.Fatalf("second ensure = %+v created=%v err=%v, want %+v unchanged", again, created, err, data)
	}

	elsewhere, created, err := st.EnsureSharedFilesystem(ctx, ws, "frankfurt", "data")
	if err != nil || created || elsewhere != data {
		t.Fatalf("the name from another region = %+v created=%v err=%v, want %+v as it is", elsewhere, created, err, data)
	}
	theirs, created, err := st.EnsureSharedFilesystem(ctx, other, "oregon", "data")
	if err != nil || !created || theirs.ID == data.ID {
		t.Fatalf("the name in another workspace = %+v created=%v err=%v, want another filesystem", theirs, created, err)
	}
	scratch, _, err := st.EnsureSharedFilesystem(ctx, ws, "oregon", "scratch")
	if err != nil {
		t.Fatal(err)
	}

	list, err := st.SharedFilesystems(ctx, ws)
	if err != nil || len(list) != 2 || list[0] != scratch || list[1] != data {
		t.Fatalf("list = %+v (err %v), want scratch, then %+v, and nothing of %s", list, err, data, other)
	}
	if none, err := st.SharedFilesystems(ctx, lifecycleTenant(t, st, "sfs-none").ID); err != nil || none == nil || len(none) != 0 {
		t.Fatalf("an empty workspace's list = %#v (err %v), want an empty, non-nil list", none, err)
	}

	for _, name := range []string{"", "Data", "-data", "data-", "da_ta", strings.Repeat("a", 64)} {
		if _, _, err := st.EnsureSharedFilesystem(ctx, ws, "oregon", name); !errors.Is(err, ErrInvalid) {
			t.Errorf("name %q = %v, want the database's refusal", name, err)
		}
	}
	if _, _, err := st.EnsureSharedFilesystem(ctx, ws, "oregon", strings.Repeat("a", 63)); err != nil {
		t.Errorf("a 63-character name = %v", err)
	}
	if _, _, err := st.EnsureSharedFilesystem(ctx, ids.New(ids.Workspace), "oregon", "data"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown workspace = %v, want not found", err)
	}

	if err := st.DeleteTenant(ctx, other); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM shared_filesystems WHERE workspace_id = $1`, other).Scan(&left); err != nil || left != 0 {
		t.Fatalf("a deleted workspace kept %d rows (err %v)", left, err)
	}
}

// Concurrent creates of one name, the race two sandboxes mounting a new name
// at once run, all return the one row: exactly one of them created it.
func TestSharedFilesystemConcurrentEnsureReturnsOneIDPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sfs-race").ID
	const callers = 16
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		seen    = map[string]int{}
		creates int
	)
	start := make(chan struct{})
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			fs, created, err := st.EnsureSharedFilesystem(ctx, ws, "oregon", "agent-data")
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Errorf("ensure = %v", err)
				return
			}
			seen[fs.ID]++
			if created {
				creates++
			}
		}()
	}
	close(start)
	wg.Wait()
	if len(seen) != 1 || creates != 1 {
		t.Fatalf("%d concurrent ensures returned ids %v with %d creates, want one id, created once", callers, seen, creates)
	}
}

// w8-routine/m986: a delete removes the workspace's filesystem and frees its
// name at once (an ensure by the name makes a new id); a filesystem the
// workspace does not have, another workspace's included, is not found and
// stays; one that a sandbox that has not ended mounts is refused, whether the
// sandbox's create is in flight, it runs or it is suspended, and a sandbox
// that ended, or whose lifetime deadline passed, no longer holds it.
func TestDeleteSharedFilesystemPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sfs-del").ID
	other := lifecycleTenant(t, st, "sfs-del-other").ID
	now := time.Now().UTC()

	data, _, err := st.EnsureSharedFilesystem(ctx, ws, "oregon", "data")
	if err != nil {
		t.Fatal(err)
	}
	theirs, _, err := st.EnsureSharedFilesystem(ctx, other, "oregon", "theirs")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := st.SharedFilesystemWorkspace(ctx, theirs.ID); err != nil || got != other {
		t.Fatalf("SharedFilesystemWorkspace(%s) = %q, %v; want %s", theirs.ID, got, err, other)
	}
	for _, id := range []string{theirs.ID, ids.New(ids.SharedFilesystem), "sfs-\x00"} {
		if err := st.DeleteSharedFilesystem(ctx, ws, id, now); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete of %q in %s = %v, want not found", id, ws, err)
		}
	}
	if left, _ := st.SharedFilesystems(ctx, other); len(left) != 1 {
		t.Fatalf("another workspace's delete of its id left %+v, want it kept", left)
	}

	// Each record shape a sandbox that has not ended leaves holds the
	// filesystem; each ended one does not.
	hour := time.Hour
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	mount := []SandboxSharedFilesystemMount{{SharedFilesystemID: data.ID, Name: "data", MountPath: "/data"}}
	for _, tc := range []struct {
		name  string
		rec   SandboxRecord
		inUse bool
	}{
		{"creating", SandboxRecord{CreatingUntil: at(hour), ExpiresAt: at(-hour)}, true},
		{"running", SandboxRecord{ExpiresAt: at(hour)}, true},
		{"running with no deadline", SandboxRecord{}, true},
		{"suspended", SandboxRecord{ExpiresAt: at(30 * 24 * hour)}, true},
		{"terminated", SandboxRecord{TerminatedAt: at(-hour)}, false},
		{"past its deadline", SandboxRecord{ExpiresAt: at(-time.Minute)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := tc.rec
			r.WorkspaceID, r.SandboxID, r.Owner, r.View = ws, ids.New(ids.Sandbox), "id-a", []byte(`{}`)
			r.SharedFilesystems = mount
			terminated := r.TerminatedAt
			r.TerminatedAt = nil
			if err := st.RecordSandbox(ctx, r); err != nil {
				t.Fatal(err)
			}
			if terminated != nil {
				if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: r.SandboxID, Owner: "id-a", View: []byte(`{}`), TerminatedAt: terminated}); err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() {
				_, _ = st.Pool.Exec(ctx, `DELETE FROM sandbox_records WHERE workspace_id = $1 AND sandbox_id = $2`, ws, r.SandboxID)
			})
			err := st.DeleteSharedFilesystem(ctx, ws, data.ID, now)
			if tc.inUse {
				if !errors.Is(err, ErrSharedFilesystemInUse) {
					t.Fatalf("delete with a %s sandbox mounting it = %v, want in use", tc.name, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("delete with only a %s sandbox mounting it = %v, want deleted", tc.name, err)
			}
			// Make it again for the next case: the name is free at once, with a
			// new id.
			again, created, err := st.EnsureSharedFilesystem(ctx, ws, "oregon", "data")
			if err != nil || !created || again.ID == data.ID {
				t.Fatalf("an ensure of the deleted name = %+v created=%v err=%v, want a new filesystem", again, created, err)
			}
			data = again
			mount[0].SharedFilesystemID = data.ID
		})
	}

	if err := st.DeleteSharedFilesystem(ctx, ws, data.ID, now); err != nil {
		t.Fatalf("delete of %s = %v", data.ID, err)
	}
	if left, _ := st.SharedFilesystems(ctx, ws); len(left) != 0 {
		t.Fatalf("the workspace lists %+v after the delete, want none", left)
	}
	if err := st.DeleteSharedFilesystem(ctx, ws, data.ID, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a second delete = %v, want not found", err)
	}
	if _, err := st.SharedFilesystemWorkspace(ctx, data.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("SharedFilesystemWorkspace of a deleted filesystem = %v, want not found", err)
	}
}

// w8-routine/m986: a live sandbox record that mounts a filesystem is written
// only while the filesystem exists, and the two race safely: a record write
// waiting on a delete's row lock is refused once the delete commits, and a
// delete waiting on a record write's share lock sees the record and is
// refused. An ending write, which carries no mounts, is never refused.
func TestSandboxRecordAndSharedFilesystemDeleteRacePG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sfs-race-del").ID
	now := time.Now().UTC()
	record := func(fsID string) SandboxRecord {
		return SandboxRecord{
			WorkspaceID: ws, SandboxID: ids.New(ids.Sandbox), Owner: "id-a", View: []byte(`{}`),
			SharedFilesystems: []SandboxSharedFilesystemMount{{SharedFilesystemID: fsID, Name: "data", MountPath: "/data"}},
		}
	}

	gone := record(ids.New(ids.SharedFilesystem))
	if err := st.RecordSandbox(ctx, gone); !errors.Is(err, ErrSharedFilesystemDeleted) {
		t.Fatalf("a record mounting a filesystem that does not exist = %v, want refused", err)
	}
	ended := gone
	ended.TerminatedAt = &now
	if err := st.RecordSandbox(ctx, ended); err != nil {
		t.Fatalf("an ending write = %v, want written whatever it names", err)
	}

	// A delete holds the row; the record waits on it and is refused.
	data, _, err := st.EnsureSharedFilesystem(ctx, ws, "oregon", "data")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := st.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM shared_filesystems WHERE id = $1 FOR UPDATE`, data.ID); err != nil {
		t.Fatal(err)
	}
	waiting := make(chan error, 1)
	go func() { waiting <- st.RecordSandbox(ctx, record(data.ID)) }()
	select {
	case err := <-waiting:
		t.Fatalf("the record write did not wait for the delete's lock: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	if _, err := tx.Exec(ctx, `DELETE FROM shared_filesystems WHERE id = $1`, data.ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-waiting; !errors.Is(err, ErrSharedFilesystemDeleted) {
		t.Fatalf("the record write after the delete committed = %v, want refused", err)
	}

	// A record write holds the share lock; the delete waits on it and sees it.
	data, _, err = st.EnsureSharedFilesystem(ctx, ws, "oregon", "data")
	if err != nil {
		t.Fatal(err)
	}
	r := record(data.ID)
	tx, err = st.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM shared_filesystems WHERE id = $1 FOR SHARE`, data.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO sandbox_records (workspace_id, sandbox_id, owner, view, shared_filesystems) VALUES ($1, $2, 'id-a', '{}', $3)`,
		ws, r.SandboxID, `[{"id":"`+data.ID+`","name":"data","mountPath":"/data"}]`); err != nil {
		t.Fatal(err)
	}
	deleting := make(chan error, 1)
	go func() { deleting <- st.DeleteSharedFilesystem(ctx, ws, data.ID, now) }()
	select {
	case err := <-deleting:
		t.Fatalf("the delete did not wait for the record write's lock: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-deleting; !errors.Is(err, ErrSharedFilesystemInUse) {
		t.Fatalf("the delete after the record committed = %v, want in use", err)
	}
}
