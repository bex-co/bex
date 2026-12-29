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
	"slices"
	"strings"
	"testing"
	"time"
)

// w2/m358: an import of a name and digest the group already has returns that
// build unless it failed, the in-flight limit counts only pending and running
// builds, name resolution picks the newest succeeded build, a stale import is
// failed, and succeeded images count toward the storage cap.
func TestSandboxBuildsPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-builds").ID
	group, err := st.EnsureDefaultSandboxGroup(ctx, ws, 10)
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.CreateSandboxGroup(ctx, ws, "other", SandboxGroupRegion, "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	in := func(groupID, name, digest string) NewSandboxBuild {
		return NewSandboxBuild{WorkspaceID: ws, SandboxGroupID: groupID, Name: name,
			SourceRepository: "docker.io", SourceImage: "library/python", SourceReference: "3.13", SourceDigest: digest}
	}

	first, created, err := st.CreateSandboxBuild(ctx, in(group.ID, "py", "sha256:aa"), 2)
	if err != nil || !created || first.Status != SandboxBuildPending || !strings.HasPrefix(first.ID, "sbb-") {
		t.Fatalf("first import = %+v, created %v, %v", first, created, err)
	}
	again, created, err := st.CreateSandboxBuild(ctx, in(group.ID, "py", "sha256:aa"), 2)
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("same name and digest = %s (created %v), %v; want %s again", again.ID, created, err, first.ID)
	}
	if _, created, err := st.CreateSandboxBuild(ctx, in(group.ID, "py", "sha256:bb"), 2); err != nil || !created {
		t.Fatalf("a moved tag (new digest) = created %v, %v; want a new build", created, err)
	}
	if _, _, err := st.CreateSandboxBuild(ctx, in(group.ID, "node", "sha256:cc"), 2); !errors.Is(err, ErrSandboxBuildLimit) {
		t.Fatalf("third in-flight import = %v, want ErrSandboxBuildLimit", err)
	}
	// Another group has its own limit and its own builds.
	if _, created, err := st.CreateSandboxBuild(ctx, in(other.ID, "py", "sha256:aa"), 2); err != nil || !created {
		t.Fatalf("the same image in another group = created %v, %v", created, err)
	}

	if live, err := st.TouchSandboxBuild(ctx, first.ID); err != nil || !live {
		t.Fatalf("touch a pending build = %v, %v; a queued import stays fresh", live, err)
	}
	if ok, err := st.StartSandboxBuild(ctx, first.ID); err != nil || !ok {
		t.Fatalf("start = %v, %v", ok, err)
	}
	if ok, _ := st.StartSandboxBuild(ctx, first.ID); ok {
		t.Fatal("a running build started twice")
	}
	if ok, err := st.SucceedSandboxBuild(ctx, first.ID, "sha256:stored", 1500); err != nil || !ok {
		t.Fatalf("succeed = %v, %v", ok, err)
	}
	if ok, err := st.SucceedSandboxBuild(ctx, first.ID, "sha256:other", 1); err != nil || ok {
		t.Fatalf("succeeding a settled build = %v, %v; want false so its import deletes the orphan", ok, err)
	}
	if live, err := st.TouchSandboxBuild(ctx, first.ID); err != nil || live {
		t.Fatalf("touch a settled build = %v, %v; want false so its import stops", live, err)
	}
	newest, err := st.NewestSucceededSandboxBuild(ctx, ws, group.ID, "py")
	if err != nil || newest.ID != first.ID || newest.ImageDigest == nil || *newest.ImageDigest != "sha256:stored" || newest.FinishedAt == nil {
		t.Fatalf("newest succeeded py = %+v, %v", newest, err)
	}
	if _, err := st.NewestSucceededSandboxBuild(ctx, ws, other.ID, "py"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other group's py has not succeeded, got %v", err)
	}
	if _, err := st.SandboxBuild(ctx, ws, other.ID, first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a build read under another group = %v, want ErrNotFound", err)
	}

	// A failed build frees the name and digest and its in-flight slot.
	pending, err := st.SandboxBuilds(ctx, ws, group.ID, "py", []string{SandboxBuildPending})
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending py builds = %+v, %v", pending, err)
	}
	if err := st.FailSandboxBuild(ctx, pending[0].ID, "internal_error", "boom"); err != nil {
		t.Fatal(err)
	}
	retry, created, err := st.CreateSandboxBuild(ctx, in(group.ID, "py", "sha256:bb"), 2)
	if err != nil || !created || retry.ID == pending[0].ID {
		t.Fatalf("retry after failure = %+v (created %v), %v; want a new build", retry, created, err)
	}

	// A build no replica advances is failed by the sweep and returned for
	// best-effort registry cleanup; a fresh one is not.
	stale, err := st.FailStaleSandboxBuilds(ctx, -time.Minute, "interrupted") // everything is stale
	if err != nil || len(stale) < 2 {
		t.Fatalf("stale sweep failed %d, %v; want the retry and the other group's build", len(stale), err)
	}
	if !slices.ContainsFunc(stale, func(b SandboxBuild) bool {
		return b.ID == retry.ID && b.WorkspaceID == ws && b.Status == SandboxBuildFailed
	}) {
		t.Fatalf("stale sweep returned %+v, missing failed retry %s", stale, retry.ID)
	}
	got, _ := st.SandboxBuild(ctx, ws, group.ID, retry.ID)
	if got.Status != SandboxBuildFailed || got.FailureReason == nil || *got.FailureReason != "interrupted" {
		t.Fatalf("swept build = %+v", got)
	}
	if stale, err := st.FailStaleSandboxBuilds(ctx, time.Hour, "interrupted"); err != nil || len(stale) != 0 {
		t.Fatalf("a sweep with nothing stale failed %d, %v", len(stale), err)
	}
	// SandboxBuildIDs includes failed builds (whether failed via
	// FailSandboxBuild, FailStaleSandboxBuilds, or FailGroupSandboxBuilds) so
	// group and workspace deletes sweep any orphaned registry tag.
	groupIDs, err := st.SandboxBuildIDs(ctx, ws, group.ID)
	if err != nil {
		t.Fatalf("SandboxBuildIDs(group) = %v", err)
	}
	for _, want := range []string{first.ID, pending[0].ID, retry.ID} {
		if !slices.Contains(groupIDs, want) {
			t.Errorf("SandboxBuildIDs(group) = %v, missing %s", groupIDs, want)
		}
	}
	wsIDs, err := st.SandboxBuildIDs(ctx, ws, "")
	if err != nil {
		t.Fatalf("SandboxBuildIDs(workspace) = %v", err)
	}
	if !slices.Contains(wsIDs, retry.ID) || !slices.Contains(wsIDs, pending[0].ID) {
		t.Errorf("SandboxBuildIDs(workspace) = %v, missing failed builds %s / %s", wsIDs, pending[0].ID, retry.ID)
	}
	// FailGroupSandboxBuilds transitions pending/running builds to failed,
	// and SandboxBuildIDs still returns them immediately afterwards.
	inFlight, created, err := st.CreateSandboxBuild(ctx, in(other.ID, "node", "sha256:ee"), 2)
	if err != nil || !created {
		t.Fatalf("in-flight build in other group = %+v, %v", inFlight, err)
	}
	if err := st.FailGroupSandboxBuilds(ctx, ws, other.ID, "its sandbox group was deleted"); err != nil {
		t.Fatalf("FailGroupSandboxBuilds = %v", err)
	}
	otherIDs, err := st.SandboxBuildIDs(ctx, ws, other.ID)
	if err != nil || !slices.Contains(otherIDs, inFlight.ID) {
		t.Errorf("SandboxBuildIDs(other) after FailGroupSandboxBuilds = %v, %v; missing %s", otherIDs, err, inFlight.ID)
	}

	all, err := st.SandboxBuilds(ctx, ws, group.ID, "", nil)
	if err != nil || len(all) != 3 || all[0].ID != retry.ID {
		t.Fatalf("all builds newest first = %d builds (first %v), %v", len(all), all, err)
	}

	// Succeeded images count toward the storage cap; failed ones do not.
	bytes, err := st.SandboxStorageBytes(ctx, ws)
	if err != nil || bytes != 1500 {
		t.Fatalf("storage bytes = %d, %v; want the one succeeded image's 1500", bytes, err)
	}

	// A group's builds go with the group.
	if _, err := st.Pool.Exec(ctx, `DELETE FROM sandbox_groups WHERE id = $1`, other.ID); err != nil {
		t.Fatal(err)
	}
	if rows, err := st.SandboxBuilds(ctx, ws, other.ID, "", nil); err != nil || len(rows) != 0 {
		t.Fatalf("a deleted group's builds = %d, %v", len(rows), err)
	}
	if _, _, err := st.CreateSandboxBuild(ctx, in(other.ID, "py", "sha256:dd"), 2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an import into a deleted group = %v, want ErrNotFound", err)
	}
}

// w3/m367: Render's delete-sandbox-build. A deleted build leaves reads, name
// resolution, the storage gauge and the dedupe (the same name and digest
// imports again as a new build); a repeated delete is not an error; a build
// of another group is not found. A failed build keeps its failureCode.
func TestSandboxBuildDeletePG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-build-delete").ID
	group, err := st.EnsureDefaultSandboxGroup(ctx, ws, 10)
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.CreateSandboxGroup(ctx, ws, "other", SandboxGroupRegion, "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	in := NewSandboxBuild{WorkspaceID: ws, SandboxGroupID: group.ID, Name: "py",
		SourceRepository: "docker.io", SourceImage: "library/python", SourceReference: "3.13", SourceDigest: "sha256:aa"}
	b, _, err := st.CreateSandboxBuild(ctx, in, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := st.StartSandboxBuild(ctx, b.ID); err != nil || !ok {
		t.Fatalf("start = %v, %v", ok, err)
	}
	if ok, err := st.SucceedSandboxBuild(ctx, b.ID, "sha256:img", 4096); err != nil || !ok {
		t.Fatalf("succeed = %v, %v", ok, err)
	}

	if _, err := st.DeleteSandboxBuild(ctx, ws, other.ID, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete from another group = %v, want ErrNotFound", err)
	}
	if _, err := st.DeleteSandboxBuild(ctx, ws, group.ID, "sbb-00000000000000000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete of an unknown build = %v, want ErrNotFound", err)
	}
	before, _ := st.SandboxStorageBytes(ctx, ws)
	if deleted, err := st.DeleteSandboxBuild(ctx, ws, group.ID, b.ID); err != nil || !deleted {
		t.Fatalf("delete = %v, %v; want deleted", deleted, err)
	}
	if deleted, err := st.DeleteSandboxBuild(ctx, ws, group.ID, b.ID); err != nil || deleted {
		t.Fatalf("repeated delete = %v, %v; want no error and nothing newly deleted", deleted, err)
	}
	if _, err := st.SandboxBuild(ctx, ws, group.ID, b.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get of a deleted build = %v, want ErrNotFound", err)
	}
	if list, err := st.SandboxBuilds(ctx, ws, group.ID, "", nil); err != nil || len(list) != 0 {
		t.Errorf("list = %+v, %v; want the deleted build gone", list, err)
	}
	if _, err := st.NewestSucceededSandboxBuild(ctx, ws, group.ID, "py"); !errors.Is(err, ErrNotFound) {
		t.Errorf("by-name resolution = %v, want ErrNotFound", err)
	}
	// A group or workspace delete still sweeps its image, in case the build's
	// own registry delete failed.
	if ids, err := st.SandboxBuildIDs(ctx, ws, group.ID); err != nil || len(ids) != 1 || ids[0] != b.ID {
		t.Errorf("group image ids = %v, %v; want the deleted build's", ids, err)
	}
	if after, _ := st.SandboxStorageBytes(ctx, ws); after != before-4096 {
		t.Errorf("storage = %d after delete, want %d", after, before-4096)
	}
	// A refused delete is undone.
	if err := st.RestoreSandboxBuild(ctx, ws, group.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SandboxBuild(ctx, ws, group.ID, b.ID); err != nil {
		t.Fatalf("restored build = %v", err)
	}
	if deleted, err := st.DeleteSandboxBuild(ctx, ws, group.ID, b.ID); err != nil || !deleted {
		t.Fatalf("re-delete = %v, %v", deleted, err)
	}
	again, created, err := st.CreateSandboxBuild(ctx, in, 0)
	if err != nil || !created || again.ID == b.ID {
		t.Fatalf("re-import after delete = %s (created %v), %v; want a new build", again.ID, created, err)
	}

	// A running import of a deleted build stops: it cannot be touched or
	// succeeded, so its image is deleted as orphaned.
	if deleted, err := st.DeleteSandboxBuild(ctx, ws, group.ID, again.ID); err != nil || !deleted {
		t.Fatalf("delete pending = %v, %v", deleted, err)
	}
	if ok, _ := st.TouchSandboxBuild(ctx, again.ID); ok {
		t.Error("a deleted import was still touched alive")
	}
	if ok, _ := st.SucceedSandboxBuild(ctx, again.ID, "sha256:img", 1); ok {
		t.Error("a deleted import still succeeded")
	}

	// failureCode is recorded with the failure.
	failed, _, err := st.CreateSandboxBuild(ctx, NewSandboxBuild{WorkspaceID: ws, SandboxGroupID: group.ID, Name: "bad",
		SourceRepository: "docker.io", SourceImage: "library/nope", SourceReference: "1", SourceDigest: "sha256:ff"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FailSandboxBuild(ctx, failed.ID, "image_not_found", "the image could not be copied: 404"); err != nil {
		t.Fatal(err)
	}
	got, err := st.SandboxBuild(ctx, ws, group.ID, failed.ID)
	if err != nil || got.FailureCode == nil || *got.FailureCode != "image_not_found" || got.Status != SandboxBuildFailed {
		t.Fatalf("failed build = %+v, %v", got, err)
	}
}

// w3-routine/m828: sandbox_builds persists the imported image's OCI
// Config.WorkingDir across nil (pre-migration / failed before config parse),
// "" (no WORKDIR), "/", and "/app", and returns it on every read path.
func TestSandboxBuildWorkingDirPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-build-workdir").ID
	group, err := st.EnsureDefaultSandboxGroup(ctx, ws, 10)
	if err != nil {
		t.Fatal(err)
	}
	strPtr := func(s string) *string { return &s }
	samePtr := func(a, b *string) bool {
		if a == nil || b == nil {
			return a == b
		}
		return *a == *b
	}
	for _, tc := range []struct {
		name, digest string
		wd           *string
	}{
		{"legacy-nil", "sha256:01", nil},
		{"no-workdir", "sha256:02", strPtr("")},
		{"root-workdir", "sha256:03", strPtr("/")},
		{"app-workdir", "sha256:04", strPtr("/app")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, created, err := st.CreateSandboxBuild(ctx, NewSandboxBuild{
				WorkspaceID: ws, SandboxGroupID: group.ID, Name: tc.name,
				SourceRepository: "docker.io", SourceImage: "library/" + tc.name, SourceReference: "1",
				SourceDigest: tc.digest, WorkingDir: tc.wd,
			}, 0)
			if err != nil || !created {
				t.Fatalf("create = %+v, created %v, %v", b, created, err)
			}
			if !samePtr(b.WorkingDir, tc.wd) {
				t.Fatalf("created WorkingDir = %v, want %v", b.WorkingDir, tc.wd)
			}
			// Dedupe returns the same row with its saved working_dir intact.
			again, created, err := st.CreateSandboxBuild(ctx, NewSandboxBuild{
				WorkspaceID: ws, SandboxGroupID: group.ID, Name: tc.name,
				SourceRepository: "docker.io", SourceImage: "library/" + tc.name, SourceReference: "1",
				SourceDigest: tc.digest, WorkingDir: strPtr("/ignored"),
			}, 0)
			if err != nil || created || again.ID != b.ID || !samePtr(again.WorkingDir, tc.wd) {
				t.Fatalf("dedupe = %+v (created %v), %v; want %s with %v", again, created, err, b.ID, tc.wd)
			}
			got, err := st.SandboxBuild(ctx, ws, group.ID, b.ID)
			if err != nil || !samePtr(got.WorkingDir, tc.wd) {
				t.Fatalf("SandboxBuild WorkingDir = %v, %v; want %v", got.WorkingDir, err, tc.wd)
			}
			list, err := st.SandboxBuilds(ctx, ws, group.ID, tc.name, nil)
			if err != nil || len(list) != 1 || !samePtr(list[0].WorkingDir, tc.wd) {
				t.Fatalf("SandboxBuilds = %+v, %v; want WorkingDir %v", list, err, tc.wd)
			}
			if ok, err := st.StartSandboxBuild(ctx, b.ID); err != nil || !ok {
				t.Fatalf("start = %v, %v", ok, err)
			}
			if ok, err := st.SucceedSandboxBuild(ctx, b.ID, tc.digest, 128); err != nil || !ok {
				t.Fatalf("succeed = %v, %v", ok, err)
			}
			newest, err := st.NewestSucceededSandboxBuild(ctx, ws, group.ID, tc.name)
			if err != nil || !samePtr(newest.WorkingDir, tc.wd) {
				t.Fatalf("NewestSucceededSandboxBuild WorkingDir = %v, %v; want %v", newest.WorkingDir, err, tc.wd)
			}
			// SetSandboxBuildWorkingDir backfills NULL once and never overwrites a saved value.
			if err := st.SetSandboxBuildWorkingDir(ctx, b.ID, "/backfilled"); err != nil {
				t.Fatalf("SetSandboxBuildWorkingDir = %v", err)
			}
			after, err := st.SandboxBuild(ctx, ws, group.ID, b.ID)
			if err != nil {
				t.Fatalf("SandboxBuild after backfill = %v", err)
			}
			wantAfter := tc.wd
			if wantAfter == nil {
				wantAfter = strPtr("/backfilled")
			}
			if !samePtr(after.WorkingDir, wantAfter) {
				t.Fatalf("after backfill WorkingDir = %v, want %v", after.WorkingDir, wantAfter)
			}
		})
	}
}

// w3-routine/m765: an import stores its image with the USER ignored and says
// so. A build from before does not, whichever release settled it, until a
// create records the image it wrote; a build that is not there to use records
// nothing.
func TestSandboxBuildUserIgnoredPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-build-user").ID
	group, err := st.EnsureDefaultSandboxGroup(ctx, ws, 10)
	if err != nil {
		t.Fatal(err)
	}
	running := func(name string) SandboxBuild {
		t.Helper()
		b, created, err := st.CreateSandboxBuild(ctx, NewSandboxBuild{
			WorkspaceID: ws, SandboxGroupID: group.ID, Name: name,
			SourceRepository: "docker.io", SourceImage: "library/" + name, SourceReference: "1", SourceDigest: "sha256:" + name,
		}, 0)
		if err != nil || !created || b.UserIgnored {
			t.Fatalf("create = %+v, created %v, %v; want a new build that ignores nothing yet", b, created, err)
		}
		if ok, err := st.StartSandboxBuild(ctx, b.ID); err != nil || !ok {
			t.Fatalf("start = %v, %v", ok, err)
		}
		return b
	}
	read := func(id string) SandboxBuild {
		t.Helper()
		b, err := st.SandboxBuild(ctx, ws, group.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	b := running("imported")
	if ok, err := st.IgnoreSandboxBuildUser(ctx, b.ID, "sha256:early"); err != nil || ok {
		t.Fatalf("ignore on a running build = %v, %v; want nothing recorded", ok, err)
	}
	if ok, err := st.SucceedSandboxBuild(ctx, b.ID, "sha256:stored", 128); err != nil || !ok {
		t.Fatalf("succeed = %v, %v", ok, err)
	}
	if got := read(b.ID); !got.UserIgnored || *got.ImageDigest != "sha256:stored" {
		t.Fatalf("imported build = %+v, want its USER ignored", got)
	}

	// What a replica of the release before settles names no such column.
	old := running("before")
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_builds SET status = 'succeeded', image_digest = 'sha256:source', size_bytes = 128,
		updated_at = now(), finished_at = now() WHERE id = $1`, old.ID); err != nil {
		t.Fatal(err)
	}
	was := read(old.ID)
	if was.UserIgnored {
		t.Fatalf("a build from before = %+v, want its USER still to be ignored", was)
	}
	if ok, err := st.IgnoreSandboxBuildUser(ctx, old.ID, "sha256:rooted"); err != nil || !ok {
		t.Fatalf("ignore = %v, %v", ok, err)
	}
	got := read(old.ID)
	if !got.UserIgnored || *got.ImageDigest != "sha256:rooted" || got.SourceDigest != was.SourceDigest || *got.SizeBytes != 128 || !got.FinishedAt.Equal(*was.FinishedAt) {
		t.Fatalf("after = %+v, want the new image and the rest as it was: %+v", got, was)
	}
	if newest, err := st.NewestSucceededSandboxBuild(ctx, ws, group.ID, "before"); err != nil || !newest.UserIgnored {
		t.Fatalf("by name = %+v, %v; want the same row", newest, err)
	}

	if ok, err := st.DeleteSandboxBuild(ctx, ws, group.ID, old.ID); err != nil || !ok {
		t.Fatalf("delete = %v, %v", ok, err)
	}
	if ok, err := st.IgnoreSandboxBuildUser(ctx, old.ID, "sha256:late"); err != nil || ok {
		t.Fatalf("ignore on a deleted build = %v, %v; want nothing recorded", ok, err)
	}
}

// w3-routine/313: a succeeded build whose image the registry lost is failed,
// so its name and digest make a new build and its size stops counting. Only
// the image that was found lost counts: a build that names another one by
// then, still imports or is deleted keeps its state.
func TestLoseSandboxBuildImagePG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-build-lost").ID
	group, err := st.EnsureDefaultSandboxGroup(ctx, ws, 10)
	if err != nil {
		t.Fatal(err)
	}
	in := NewSandboxBuild{
		WorkspaceID: ws, SandboxGroupID: group.ID, Name: "app", SizeBytes: 128,
		SourceRepository: "docker.io", SourceImage: "library/app", SourceReference: "1", SourceDigest: "sha256:app",
	}
	create := func(wantNew bool) SandboxBuild {
		t.Helper()
		b, created, err := st.CreateSandboxBuild(ctx, in, 0)
		if err != nil || created != wantNew {
			t.Fatalf("create = %+v, created %v, %v; want created %v", b, created, err, wantNew)
		}
		return b
	}
	lose := func(id, digest string) SandboxBuild {
		t.Helper()
		if err := st.LoseSandboxBuildImage(ctx, id, digest, "internal_error", "import it again"); err != nil {
			t.Fatal(err)
		}
		b, err := scanSandboxBuild(st.Pool.QueryRow(ctx, `SELECT `+sandboxBuildColumns+` FROM sandbox_builds WHERE id = $1`, id))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	stored := func(want int64) {
		t.Helper()
		if got, err := st.SandboxStorageBytes(ctx, ws); err != nil || got != want {
			t.Fatalf("stored bytes = %d, %v; want %d", got, err, want)
		}
	}

	b := create(true)
	if got := lose(b.ID, "sha256:stored"); got.Status != SandboxBuildPending {
		t.Fatalf("a build still importing = %+v, want it left alone", got)
	}
	if ok, err := st.SucceedSandboxBuild(ctx, b.ID, "sha256:stored", 128); err != nil || !ok {
		t.Fatalf("succeed = %v, %v", ok, err)
	}
	was := lose(b.ID, "sha256:another")
	if was.Status != SandboxBuildSucceeded || create(false).ID != b.ID {
		t.Fatalf("a build that names another image = %+v, want it left alone", was)
	}
	stored(128)

	got := lose(b.ID, "sha256:stored")
	if got.Status != SandboxBuildFailed || got.FailureCode == nil || *got.FailureCode != "internal_error" ||
		got.FailureReason == nil || *got.FailureReason != "import it again" || got.SizeBytes != nil || !got.FinishedAt.Equal(*was.FinishedAt) {
		t.Fatalf("lost build = %+v, want it failed with the reason, no size, and the import's own finish time", got)
	}
	stored(0)
	if _, err := st.NewestSucceededSandboxBuild(ctx, ws, group.ID, "app"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("by name = %v, want ErrNotFound", err)
	}

	again := create(true)
	if ok, err := st.SucceedSandboxBuild(ctx, again.ID, "sha256:stored", 128); err != nil || !ok {
		t.Fatalf("succeed = %v, %v", ok, err)
	}
	if ok, err := st.DeleteSandboxBuild(ctx, ws, group.ID, again.ID); err != nil || !ok {
		t.Fatalf("delete = %v, %v", ok, err)
	}
	if got := lose(again.ID, "sha256:stored"); got.Status != SandboxBuildSucceeded {
		t.Fatalf("a deleted build = %+v, want it left alone", got)
	}
}

// w5/214: a build records the compressed size its manifest declares past
// 2^31 bytes. The insert's NULLIF($9, 0) typed the size int4, so every import
// of an image over about 2.1 GB compressed answered 500 before it started.
func TestSandboxBuildRecordsASizePastInt4PG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-build-size").ID
	group, err := st.EnsureDefaultSandboxGroup(ctx, ws, 10)
	if err != nil {
		t.Fatal(err)
	}
	const size = 39 * BytesPerDecimalGB
	b, created, err := st.CreateSandboxBuild(ctx, NewSandboxBuild{WorkspaceID: ws, SandboxGroupID: group.ID, Name: "big",
		SourceRepository: "docker.io", SourceImage: "library/big", SourceReference: "1", SourceDigest: "sha256:big", SizeBytes: size,
		WorkspaceShareBytes: 2 * size}, 0)
	if err != nil || !created || b.SizeBytes == nil || *b.SizeBytes != size {
		t.Fatalf("create a %d-byte build = %+v (created %v), %v; want it recorded at its size", size, b, created, err)
	}
}
