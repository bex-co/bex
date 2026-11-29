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

	t.Run("root-owned volume with mixed-mode files", func(t *testing.T) {
		dir := t.TempDir()
		mustMkdir(t, filepath.Join(dir, "lost+found"), 0o700)
		secret := filepath.Join(dir, "secret.key")
		mustWrite(t, secret, "keep", 0o600)
		subdir := filepath.Join(dir, "nested")
		mustMkdir(t, subdir, 0o700)
		nestedFile := filepath.Join(subdir, "data")
		mustWrite(t, nestedFile, "nested", 0o640)

		called := false
		changed, err := ensureFreshRootOwner(dir, 33, 33, fakeOwner(0, 0), func(string, int, int) error {
			called = true
			return nil
		})
		if err != nil || changed || called {
			t.Fatalf("ensureFreshRootOwner = %v, %v, called=%v; want false, nil, false", changed, err, called)
		}
		for path, wantPerm := range map[string]os.FileMode{
			secret:     0o600,
			subdir:     0o700,
			nestedFile: 0o640,
		} {
			info, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != wantPerm {
				t.Errorf("%s perm = %o, want %o", path, info.Mode().Perm(), wantPerm)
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
