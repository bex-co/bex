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

package diskchown

import (
	"os"
	"path/filepath"
	"testing"
)

func fakeOwner(uid, gid uint32) func(os.FileInfo) (uint32, uint32, error) {
	return func(os.FileInfo) (uint32, uint32, error) { return uid, gid, nil }
}

func TestEnsureFreshRootOwnerChownsFreshEmptyAndLostAndFound(t *testing.T) {
	t.Run("fresh empty root", func(t *testing.T) {
		dir := t.TempDir()
		var gotPath string
		var gotUID, gotGID, count int
		changed, err := ensureFreshRootOwner(dir, 65532, 65532, fakeOwner(0, 0), func(path string, uid, gid int) error {
			gotPath, gotUID, gotGID = path, uid, gid
			count++
			return nil
		})
		if err != nil || !changed {
			t.Fatalf("ensureFreshRootOwner = %v, %v; want true, nil", changed, err)
		}
		if count != 1 || gotPath != dir || gotUID != 65532 || gotGID != 65532 {
			t.Fatalf("chown = (%s %d:%d count=%d), want (%s 65532:65532 count=1)", gotPath, gotUID, gotGID, count, dir)
		}
	})

	t.Run("fresh ext4 root with lost+found and gid 0", func(t *testing.T) {
		dir := t.TempDir()
		lf := filepath.Join(dir, "lost+found")
		if err := os.Mkdir(lf, 0o700); err != nil {
			t.Fatal(err)
		}
		var chowned []string
		var gotUID, gotGID int
		changed, err := ensureFreshRootOwner(dir, 1000, 0, fakeOwner(0, 0), func(path string, uid, gid int) error {
			chowned = append(chowned, path)
			gotUID, gotGID = uid, gid
			return nil
		})
		if err != nil || !changed {
			t.Fatalf("ensureFreshRootOwner = %v, %v; want true, nil", changed, err)
		}
		if len(chowned) != 1 || chowned[0] != dir || gotUID != 1000 || gotGID != 0 {
			t.Fatalf("chown = %v (%d:%d), want [%s] (1000:0)", chowned, gotUID, gotGID, dir)
		}
		info, err := os.Lstat(lf)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("lost+found perm = %o, want 0700", info.Mode().Perm())
		}
	})
}

func TestEnsureFreshRootOwnerLeavesExistingDataUntouched(t *testing.T) {
	t.Run("already owned by non-root user", func(t *testing.T) {
		dir := t.TempDir()
		called := false
		changed, err := ensureFreshRootOwner(dir, 1000, 1000, fakeOwner(65532, 65532), func(string, int, int) error {
			called = true
			return nil
		})
		if err != nil || changed || called {
			t.Fatalf("ensureFreshRootOwner = %v, %v, called=%v; want false, nil, false", changed, err, called)
		}
	})

	t.Run("populated volume with files of several owners and modes survives rollout, deploy and restart", func(t *testing.T) {
		dir := t.TempDir()
		mustMkdir(t, filepath.Join(dir, "lost+found"), 0o700)
		rootSecret := filepath.Join(dir, "root-secret.key")
		mustWrite(t, rootSecret, "root-owned", 0o600)
		wwwDir := filepath.Join(dir, "uploads")
		mustMkdir(t, wwwDir, 0o750)
		wwwFile := filepath.Join(wwwDir, "avatar.png")
		mustWrite(t, wwwFile, "www-owned", 0o640)
		dbFile := filepath.Join(dir, "pg.conf")
		mustWrite(t, dbFile, "db-owned", 0o600)

		type owner struct{ uid, gid uint32 }
		owners := map[string]owner{
			dir:        {0, 0},
			rootSecret: {0, 0},
			wwwDir:     {33, 33},
			wwwFile:    {33, 33},
			dbFile:     {999, 999},
		}
		recordChown := func(path string, uid, gid int) error {
			owners[path] = owner{uint32(uid), uint32(gid)}
			t.Errorf("unexpected chown(%s, %d, %d) on populated volume", path, uid, gid)
			return nil
		}

		// Simulate rollout, subsequent deploy with a new user, and restart.
		for _, target := range [][2]int64{{33, 33}, {65532, 65532}, {1000, 0}} {
			changed, err := ensureFreshRootOwner(dir, target[0], target[1], func(os.FileInfo) (uint32, uint32, error) {
				o := owners[dir]
				return o.uid, o.gid, nil
			}, recordChown)
			if err != nil || changed {
				t.Fatalf("target %v: ensureFreshRootOwner = %v, %v; want false, nil", target, changed, err)
			}
		}

		for path, want := range map[string]struct {
			owner owner
			perm  os.FileMode
		}{
			rootSecret: {owner{0, 0}, 0o600},
			wwwDir:     {owner{33, 33}, 0o750},
			wwwFile:    {owner{33, 33}, 0o640},
			dbFile:     {owner{999, 999}, 0o600},
		} {
			if got := owners[path]; got != want.owner {
				t.Errorf("%s owner = %+v, want %+v", path, got, want.owner)
			}
			info, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != want.perm {
				t.Errorf("%s perm = %o, want %o", path, info.Mode().Perm(), want.perm)
			}
		}
	})

	t.Run("fresh disk chowns mount root once then stays untouched across deploy and restart", func(t *testing.T) {
		dir := t.TempDir()
		mustMkdir(t, filepath.Join(dir, "lost+found"), 0o700)
		var rootUID, rootGID uint32
		chownCalls := 0
		chownFn := func(path string, uid, gid int) error {
			if path != dir {
				t.Fatalf("chown touched non-root path %s", path)
			}
			chownCalls++
			rootUID, rootGID = uint32(uid), uint32(gid)
			return nil
		}
		statFn := func(os.FileInfo) (uint32, uint32, error) { return rootUID, rootGID, nil }

		// First deploy on a fresh volume chowns the mount root once.
		changed, err := ensureFreshRootOwner(dir, 65532, 65532, statFn, chownFn)
		if err != nil || !changed || chownCalls != 1 || rootUID != 65532 || rootGID != 65532 {
			t.Fatalf("first start = (%v, %v, calls=%d, owner=%d:%d)", changed, err, chownCalls, rootUID, rootGID)
		}
		// App writes data; subsequent deploys and restarts must not chown again.
		mustWrite(t, filepath.Join(dir, "data.bin"), "payload", 0o600)
		for _, target := range [][2]int64{{65532, 65532}, {1000, 0}} {
			changed, err = ensureFreshRootOwner(dir, target[0], target[1], statFn, chownFn)
			if err != nil || changed || chownCalls != 1 {
				t.Fatalf("subsequent start %v = (%v, %v, calls=%d); want false, nil, 1", target, changed, err, chownCalls)
			}
		}
	})
}

func TestEnsureFreshRootOwnerRejectsInvalidInputs(t *testing.T) {
	t.Run("symlink mount path", func(t *testing.T) {
		base := t.TempDir()
		target := filepath.Join(base, "real")
		mustMkdir(t, target, 0o755)
		link := filepath.Join(base, "link")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := ensureFreshRootOwner(link, 1000, 1000, fakeOwner(0, 0), func(string, int, int) error {
			t.Fatal("must not chown symlink")
			return nil
		}); err == nil {
			t.Fatal("expected error for symlink mount path")
		}
	})

	t.Run("root or negative target owner", func(t *testing.T) {
		dir := t.TempDir()
		for _, tc := range [][2]int64{{0, 0}, {0, 1000}, {-1, 0}, {1000, -1}} {
			if _, err := ensureFreshRootOwner(dir, tc[0], tc[1], fakeOwner(0, 0), func(string, int, int) error {
				t.Fatalf("must not chown for %v", tc)
				return nil
			}); err == nil {
				t.Errorf("expected error for %v", tc)
			}
		}
	})
}

func mustMkdir(t *testing.T, path string, perm os.FileMode) {
	t.Helper()
	if err := os.Mkdir(path, perm); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, body string, perm os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), perm); err != nil {
		t.Fatal(err)
	}
}
