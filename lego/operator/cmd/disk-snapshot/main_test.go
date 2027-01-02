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
package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/bex-co/bex/lego/operator/internal/disksnapshot"
)

func recipient(t *testing.T) string {
	t.Helper()
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	return id.Recipient().String()
}

// Each way a nightly backup stops is recorded as its own stage, so an owner is
// told what went wrong (w6/m154).
func TestSnapshotNamesTheStageThatFailed(t *testing.T) {
	ctx := t.Context()
	unreachable := disksnapshot.Store{Endpoint: "http://127.0.0.1:1", Bucket: "b"}

	t.Run("no volume mounted is the Job's configuration", func(t *testing.T) {
		t.Setenv("AGE_PUBLIC_KEY", recipient(t))
		t.Setenv("BEX_DISK_MOUNT_PATH", filepath.Join(t.TempDir(), "missing"))
		if stage, err := snapshot(ctx, unreachable, "tea-x/app/"); err == nil || stage != disksnapshot.FailureConfig {
			t.Fatalf("stage=%q err=%v, want config", stage, err)
		}
	})
	t.Run("no encryption key is the Job's configuration", func(t *testing.T) {
		t.Setenv("AGE_PUBLIC_KEY", "")
		t.Setenv("BEX_DISK_MOUNT_PATH", t.TempDir())
		if stage, err := snapshot(ctx, unreachable, "tea-x/app/"); err == nil || stage != disksnapshot.FailureConfig {
			t.Fatalf("stage=%q err=%v, want config", stage, err)
		}
	})
	t.Run("a malformed encryption key is the Job's configuration, not the volume", func(t *testing.T) {
		t.Setenv("AGE_PUBLIC_KEY", "age1notarealkey")
		t.Setenv("BEX_DISK_MOUNT_PATH", t.TempDir())
		if stage, err := snapshot(ctx, unreachable, "tea-x/app/"); err == nil || stage != disksnapshot.FailureConfig {
			t.Fatalf("stage=%q err=%v, want config", stage, err)
		}
	})
	t.Run("an unreachable store is the upload, not the volume", func(t *testing.T) {
		mount := t.TempDir()
		if err := os.WriteFile(filepath.Join(mount, "data.bin"), make([]byte, 1<<20), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("AGE_PUBLIC_KEY", recipient(t))
		t.Setenv("BEX_DISK_MOUNT_PATH", mount)
		t.Setenv("AWS_ACCESS_KEY_ID", "x")
		t.Setenv("AWS_SECRET_ACCESS_KEY", "y")
		if stage, err := snapshot(ctx, unreachable, "tea-x/app/"); err == nil || stage != disksnapshot.FailureUpload {
			t.Fatalf("stage=%q err=%v, want upload", stage, err)
		}
	})
}

// A snapshot names the object it is uploaded as, which is what it restores as.
func TestASnapshotNamesTheObjectItIsUploadedAs(t *testing.T) {
	uploads := make(map[string][]byte)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Method != http.MethodPut {
			t.Errorf("%s %s: %v", r.Method, r.URL, err)
		}
		uploads[strings.TrimPrefix(r.URL.Path, "/b/disks/")] = body
	}))
	defer server.Close()
	key, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGE_PUBLIC_KEY", key.Recipient().String())
	t.Setenv("BEX_DISK_MOUNT_PATH", t.TempDir())
	t.Setenv("AWS_ACCESS_KEY_ID", "x")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "y")
	store := disksnapshot.Store{Endpoint: server.URL, Bucket: "b", Prefix: "disks"}
	if stage, err := snapshot(t.Context(), store, "tea-x/app/"); err != nil {
		t.Fatalf("%s: %v", stage, err)
	}
	if len(uploads) != 1 {
		t.Fatalf("%d uploads, want 1", len(uploads))
	}
	for object, body := range uploads {
		// The upload may frame the body, so the header is found in it.
		start := bytes.Index(body, []byte("age-encryption.org/"))
		if start < 0 {
			t.Fatalf("no age header in the upload of %s", object)
		}
		header, err := age.ExtractHeader(bytes.NewReader(body[start:]))
		if err != nil {
			t.Fatal(err)
		}
		if opened, err := disksnapshot.OpenHeader(header, key.String(), object); err != nil || !opened.Bound {
			t.Errorf("the snapshot at %s: bound = %v, %v", object, opened.Bound, err)
		}
	}
}

// Against a real S3-compatible server (BEX_TEST_S3_ENDPOINT, see
// internal/disksnapshot/store_integration_test.go): an unreadable volume is
// recorded as a read failure, and the next successful backup clears it.
func TestBackupRecordsThenClearsAFailure(t *testing.T) {
	endpoint := os.Getenv("BEX_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("BEX_TEST_S3_ENDPOINT not set")
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads a mode-000 directory, so the read failure cannot be staged")
	}
	bucket := os.Getenv("BEX_TEST_S3_BUCKET")
	if bucket == "" {
		bucket = "bex-disk-snapshots"
	}
	mount := t.TempDir()
	locked := filepath.Join(mount, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	t.Setenv("BEX_DISK_SNAPSHOT_ENDPOINT", endpoint)
	t.Setenv("BEX_DISK_SNAPSHOT_BUCKET", bucket)
	t.Setenv("BEX_DISK_SNAPSHOT_PREFIX", "cmdtest-"+filepath.Base(mount))
	t.Setenv("BEX_DISK_WORKSPACE", "tea-cmd")
	t.Setenv("BEX_DISK_ID", "app")
	t.Setenv("AGE_PUBLIC_KEY", recipient(t))
	t.Setenv("BEX_DISK_MOUNT_PATH", mount)
	store, prefix, err := storeFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	recorded := func(stage string) bool {
		body, err := store.Get(t.Context(), prefix+disksnapshot.FailureRecordPrefix+stage)
		if err != nil {
			return false
		}
		_ = body.Close()
		return true
	}

	if err := backup(t.Context()); err == nil {
		t.Fatal("a backup of an unreadable volume succeeded")
	}
	if !recorded(disksnapshot.FailureRead) {
		t.Fatal("the read failure was not recorded")
	}

	if err := os.Chmod(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := backup(t.Context()); err != nil {
		t.Fatalf("backup after the fix: %v", err)
	}
	if recorded(disksnapshot.FailureRead) {
		t.Fatal("a successful backup left the failure record behind")
	}
	if _, err := store.PurgeAll(t.Context(), prefix); err != nil {
		t.Fatal(err)
	}
}

// The restore Job holds one snapshot's file key. Without one it stops before it
// looks at the volume, which it would otherwise clear.
func TestRestoreNeedsTheSnapshotsFileKey(t *testing.T) {
	mount := t.TempDir()
	kept := filepath.Join(mount, "kept")
	if err := os.WriteFile(kept, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BEX_DISK_SNAPSHOT_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("BEX_DISK_SNAPSHOT_BUCKET", "b")
	t.Setenv("BEX_DISK_WORKSPACE", "tea-1")
	t.Setenv("BEX_DISK_ID", "disk-a")
	t.Setenv("BEX_DISK_SNAPSHOT_KEY", "tea-1/disk-a/2026-11-14T10:00:00Z.tar.gz.age")
	t.Setenv("BEX_DISK_MOUNT_PATH", mount)
	for _, fileKey := range []string{"", "not base64!", "dG9vIHNob3J0"} {
		t.Setenv("AGE_FILE_KEY", fileKey)
		if err := restore(t.Context()); err == nil || !strings.Contains(err.Error(), "AGE_FILE_KEY") {
			t.Errorf("AGE_FILE_KEY=%q: err = %v, want it named", fileKey, err)
		}
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("the volume was changed: %v", err)
	}
}

// The Job passes the disk's capacity so a large volume's snapshot is uploaded
// in parts big enough to stay under S3's part limit.
func TestStoreFromEnvPlansTheUploadFromTheDiskSize(t *testing.T) {
	t.Setenv("BEX_DISK_SNAPSHOT_ENDPOINT", "https://s3.example")
	t.Setenv("BEX_DISK_SNAPSHOT_BUCKET", "b")
	t.Setenv("BEX_DISK_WORKSPACE", "tea-1")
	t.Setenv("BEX_DISK_ID", "disk-a")

	t.Setenv("BEX_DISK_SIZE_GB", "10000")
	store, _, err := storeFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if want := disksnapshot.PlanUpload(10000); store.Upload != want {
		t.Fatalf("Upload = %+v, want %+v", store.Upload, want)
	}

	t.Setenv("BEX_DISK_SIZE_GB", "")
	store, _, err = storeFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if store.Upload != disksnapshot.PlanUpload(0) {
		t.Fatalf("an unset size must give the defaults, got %+v", store.Upload)
	}
}
