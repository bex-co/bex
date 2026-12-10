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
