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
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// TestSandboxRegistryOwnersPG (ADR130 D1, w9/m1170 t006): each kind of row
// that owns a registry object claims it, the same row once it no longer holds
// the image does not, and another workspace's rows own nothing.
func TestSandboxRegistryOwnersPG(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)
	mine, err := s.CreateTenant(ctx, "registry-owners", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := s.CreateTenant(ctx, "registry-owners-other", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	ws, other := mine.ID, theirs.ID
	now := time.Date(2026, 12, 15, 4, 0, 0, 0, time.UTC)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	storage := func(workspace, ref string, ended, reap bool) {
		var endedAt *time.Time
		if ended {
			endedAt = &now
		}
		exec(`INSERT INTO sandbox_storage_objects (workspace_id, object_id, kind, ref, started_at, accrued_through, ended_at, reap_pending)
			VALUES ($1, $2, 'rootfs', $3, $4, $4, $5, $6)`, workspace, "sbx-"+ref, ref, now.Add(-time.Hour), endedAt, reap)
	}
	storage(ws, "os-open", false, false)  // suspended now
	storage(ws, "os-reap", true, true)    // gone, queued for the reaper
	storage(ws, "os-closed", true, false) // resumed (OpenSandbox lists it) or reaped already
	storage(other, "os-elsewhere", false, false)
	exec(`INSERT INTO agent_sessions (id, workspace_id, repo, branch, sandbox_id) VALUES ('ses-a', $1, 'r', 'b', 'os-session')`, ws)
	exec(`INSERT INTO agent_sessions (id, workspace_id, repo, branch, editor_sandbox_id) VALUES ('ses-b', $1, 'r', 'b', 'os-editor')`, ws)
	exec(`INSERT INTO agent_session_sandboxes (workspace_id, sandbox_id, session_id, turn) VALUES ($1, 'os-turn', 'ses-a', 1)`, ws)

	exec(`INSERT INTO sandbox_groups (id, workspace_id, name, concurrency_limit) VALUES ('sbg-1', $1, 'default', 10)`, ws)
	snapshot := func(id string, deleted, reaped bool) {
		var deletedAt, reapedAt *time.Time
		if deleted {
			deletedAt = &now
		}
		if reaped {
			reapedAt = &now
		}
		exec(`INSERT INTO sandbox_snapshots (id, workspace_id, sandbox_group_id, source_sandbox_id, source_ref, plan, network_policy,
			timeout_seconds, idle_timeout_seconds, ttl_seconds, deleted_at, reaped_at)
			VALUES ($1, $2, 'sbg-1', 'sbx-src', 'os-src', 'starter', '{}', 0, 0, 0, $3, $4)`, id, ws, deletedAt, reapedAt)
	}
	snapshot("snp-live", false, false)
	snapshot("snp-deleting", true, false) // deleted, its image not reaped yet
	snapshot("snp-reaped", true, true)
	build := func(id string, deleted bool) {
		var deletedAt *time.Time
		if deleted {
			deletedAt = &now
		}
		exec(`INSERT INTO sandbox_builds (id, workspace_id, sandbox_group_id, name, source_repository, source_image, source_reference, source_digest, deleted_at)
			VALUES ($1, $2, 'sbg-1', $1, 'r', 'i', 'latest', 'sha256:x', $3)`, id, ws, deletedAt)
	}
	build("sbb-live", false)
	build("sbb-deleted", true)
	environment := func(id string, retired, inRegistry bool, purgeAttempts int) {
		var retiredAt *time.Time
		if retired {
			retiredAt = &now
		}
		exec(`INSERT INTO agent_repo_environment_builds (id, workspace_id, repo, version, trigger, status, image_deleted_at, image_digest, purge_attempts)
			VALUES ($1, $2, 'org/repo', 1, 'manual', 'success', $3, CASE WHEN $4 THEN 'sha256:x' END, $5)`, id, ws, retiredAt, inRegistry, purgeAttempts)
	}
	environment("are-live", false, true, 0)
	environment("are-building", false, false, 0) // its image reaches the registry before its row says so
	environment("are-retired", true, true, 0)    // waiting for its purge
	environment("are-stuck", true, true, 5)      // its purge keeps failing
	environment("are-gone", true, false, 1)
	retained := func(id, state string) {
		exec(`INSERT INTO agent_session_retained_images (id, session_id, workspace_id, turn, state, save_deadline,
			image_digest, retained_until, released_at)
			VALUES ($1, 'ses-a', $2, 1, $3, $4, 'sha256:x', $4, CASE WHEN $3 = 'released' THEN $4::timestamptz END)`, id, ws, state, now)
	}
	retained("ari-kept", RetainedImageKept)
	retained("ari-released", RetainedImageReleased)

	owned, err := s.SandboxRegistryOwners(ctx, ws, SandboxRegistryObjects{
		Rootfs:    []string{"os-open", "os-reap", "os-closed", "os-elsewhere", "os-session", "os-editor", "os-turn", "os-none"},
		Snapshots: []string{"snp-live", "snp-deleting", "snp-reaped", "snp-none"},
		Images:    []string{"sbb-live", "sbb-deleted", "are-live", "are-building", "are-retired", "are-stuck", "are-gone", "ari-kept", "ari-released", "sbb-none"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		kind      string
		got, want []string
	}{
		{"rootfs", owned.Rootfs, []string{"os-editor", "os-open", "os-reap", "os-session", "os-turn"}},
		{"snapshots", owned.Snapshots, []string{"snp-deleting", "snp-live"}},
		{"images", owned.Images, []string{"are-building", "are-live", "are-retired", "ari-kept", "sbb-live"}},
	} {
		slices.Sort(c.got)
		if !slices.Equal(c.got, c.want) {
			t.Errorf("owned %s = %v, want %v", c.kind, c.got, c.want)
		}
	}
	// The other workspace's open object owns its ref there, and nothing here.
	if theirsOwned, err := s.SandboxRegistryOwners(ctx, other, SandboxRegistryObjects{Rootfs: []string{"os-elsewhere", "os-open"}}); err != nil ||
		!slices.Equal(theirsOwned.Rootfs, []string{"os-elsewhere"}) {
		t.Errorf("other workspace owns %v err=%v, want only os-elsewhere", theirsOwned.Rootfs, err)
	}
	if none, err := s.SandboxRegistryOwners(ctx, ws, SandboxRegistryObjects{}); err != nil || len(none.Rootfs)+len(none.Snapshots)+len(none.Images) != 0 {
		t.Errorf("no objects = %+v err=%v", none, err)
	}
}
