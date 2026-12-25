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

package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w2/m359: Render's `sandbox-groups default set` and `sandbox-groups delete`,
// against a real control-plane Postgres.

func (f *groupFixture) listGroups(t *testing.T) []Group {
	t.Helper()
	code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups?ownerId="+f.ws, "")
	var out []GroupEnvelope
	if err := json.Unmarshal([]byte(body), &out); code != http.StatusOK || err != nil {
		t.Fatalf("list groups = %d %s", code, body)
	}
	groups := make([]Group, 0, len(out))
	for _, e := range out {
		groups = append(groups, e.SandboxGroup)
	}
	return groups
}

func TestSetDefaultGroupMovesTheDefault(t *testing.T) {
	f := newGroupFixture(t)
	a := f.createGroup(t, "a")
	b := f.createGroup(t, "b")
	if !a.IsDefault || b.IsDefault {
		t.Fatalf("first group a must be the default: a=%v b=%v", a.IsDefault, b.IsDefault)
	}

	code, body := f.do(t, http.MethodPost, "/v1/sandbox-groups/"+b.ID+"/set-default", "")
	var got Group
	if err := json.Unmarshal([]byte(body), &got); code != http.StatusOK || err != nil || got.ID != b.ID || !got.IsDefault {
		t.Fatalf("set-default b = %d %s", code, body)
	}
	defaults := 0
	for _, g := range f.listGroups(t) {
		if g.IsDefault {
			defaults++
			if g.ID != b.ID {
				t.Fatalf("default is %s, want %s", g.ID, b.ID)
			}
		}
	}
	if defaults != 1 {
		t.Fatalf("%d default groups, want exactly 1", defaults)
	}
	// A create that names no group lands in the new default.
	if sb := f.mustCreate(t, ""); sb.SandboxGroupID != b.ID {
		t.Fatalf("create without a group landed in %s, want %s", sb.SandboxGroupID, b.ID)
	}
	// Setting the default again is a no-op that returns it.
	if code, body := f.do(t, http.MethodPost, "/v1/sandbox-groups/"+b.ID+"/set-default", ""); code != http.StatusOK {
		t.Fatalf("set-default on the default = %d %s", code, body)
	}
	for _, tc := range []struct {
		path   string
		status int
		code   string
	}{
		{"/v1/sandbox-groups/nope/set-default", 400, CodeInvalidSandboxGroupID},
		{"/v1/sandbox-groups/sbg-aaaaaaaaaaaaaaaaaaag/set-default", 404, CodeSandboxGroupNotFound},
	} {
		if code, body := f.do(t, http.MethodPost, tc.path, ""); code != tc.status || errCode(body) != tc.code {
			t.Errorf("%s = %d %s, want %d %s", tc.path, code, body, tc.status, tc.code)
		}
	}
}

func TestDeleteGroupTerminatesItsSandboxesAndDeletesItsImages(t *testing.T) {
	f := newImageFixture(t) // f.group is the workspace's first, so default, group
	f.svc.Images.Reaper = &RegistryReaper{RegistryConfig: RegistryConfig{BaseURL: f.sink.URL, Prefix: DefaultSnapshotRepoPrefix}}
	doomed := f.createGroup(t, "doomed")

	ref := hostOf(f.source) + "/library/py:3.13"
	pushImage(t, ref, linuxAMD64, 256)
	code, body := f.do(t, http.MethodPost, "/v1/sandbox-groups/"+doomed.ID+"/builds", fmt.Sprintf(`{"name":"py","sourceImage":%q}`, ref))
	var b Build
	if err := json.Unmarshal([]byte(body), &b); code != http.StatusCreated || err != nil {
		t.Fatalf("import = %d %s", code, body)
	}
	waitSucceeded(t, f.st, f.ws, doomed.ID, b.ID)
	stored, err := name.ParseReference(fmt.Sprintf("%s/snapshots/%s/images/%s:image", hostOf(f.sink), store.SandboxNamespace(f.ws), b.ID), name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := remote.Head(stored); err != nil {
		t.Fatalf("the image is not stored: %v", err)
	}
	running := f.mustCreate(t, doomed.ID)
	suspended := f.mustCreate(t, doomed.ID)
	f.suspend(t, suspended)
	keep := f.mustCreate(t, "") // in the default group

	if code, body := f.do(t, http.MethodDelete, "/v1/sandbox-groups/"+f.group.ID, ""); code != http.StatusConflict || errCode(body) != CodeDefaultSandboxGroupNotDeletable {
		t.Fatalf("delete the default group = %d %s, want 409 %s", code, body, CodeDefaultSandboxGroupNotDeletable)
	}
	if code, body := f.do(t, http.MethodDelete, "/v1/sandbox-groups/"+doomed.ID, ""); code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", code, body)
	}

	if code, _ := f.do(t, http.MethodGet, "/v1/sandbox-groups/"+doomed.ID, ""); code != http.StatusNotFound {
		t.Fatalf("a deleted group reads %d, want 404", code)
	}
	if slices.ContainsFunc(f.listGroups(t), func(g Group) bool { return g.ID == doomed.ID }) {
		t.Fatal("a deleted group is still listed")
	}
	for _, sb := range []Sandbox{running, suspended} {
		if _, live := f.os.boxes[f.os.idOf(sb.ID)]; live {
			t.Fatalf("sandbox %s of the deleted group was not terminated", sb.ID)
		}
	}
	if _, live := f.os.boxes[f.os.idOf(keep.ID)]; !live {
		t.Fatal("a sandbox of another group was terminated")
	}
	if rows, err := f.st.SandboxBuilds(context.Background(), f.ws, doomed.ID, "", nil); err != nil || len(rows) != 0 {
		t.Fatalf("the deleted group's builds = %d, %v", len(rows), err)
	}
	if _, err := remote.Head(stored); err == nil {
		t.Fatal("the deleted group's image is still in the registry")
	}
	if code, body := f.do(t, http.MethodDelete, "/v1/sandbox-groups/"+doomed.ID, ""); code != http.StatusNotFound {
		t.Fatalf("a second delete = %d %s, want 404", code, body)
	}
	if code, body := f.create(t, doomed.ID); code != http.StatusNotFound || errCode(body) != CodeSandboxGroupNotFound {
		t.Fatalf("a create into the deleted group = %d %s", code, body)
	}
}

// A group delete ends its sandboxes' public URLs with them, running and
// suspended alike: their exposed sets are dropped and the edge resolves
// nothing for them, while another group's sandbox keeps its port (w33/m956).
func TestDeleteGroupEndsItsSandboxesPorts(t *testing.T) {
	f := newGroupFixture(t)
	f.svc.ExposedPorts, f.svc.PortsDomain = f.st, portsTestDomain
	f.svc.Keys = &byIDKeys{keys: map[string]string{f.ws: "key-a"}}
	ctx := context.Background()
	f.createGroup(t, "home") // the first group is the default, which no delete takes
	doomed := f.createGroup(t, "doomed")
	running := f.mustCreate(t, doomed.ID)
	suspended := f.mustCreate(t, doomed.ID)
	keep := f.mustCreate(t, "")
	for _, sb := range []Sandbox{running, suspended, keep} {
		if code, body := f.do(t, http.MethodPut, "/v1/sandboxes/"+sb.ID+"/ports/8080?ownerId="+f.ws, ""); code != http.StatusOK {
			t.Fatalf("expose 8080 of %s = %d %s", sb.ID, code, body)
		}
	}
	f.suspend(t, suspended)

	if code, body := f.do(t, http.MethodDelete, "/v1/sandbox-groups/"+doomed.ID, ""); code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", code, body)
	}
	for _, sb := range []Sandbox{running, suspended} {
		if ports, err := f.st.SandboxExposedPorts(ctx, f.ws, sb.ID); err != nil || len(ports) != 0 {
			t.Fatalf("sandbox %s of the deleted group still exposes %v (%v)", sb.ID, ports, err)
		}
		if _, err := f.svc.resolvePort(ctx, sb.ID, 8080, true); !errors.Is(err, errPortNotExposed) {
			t.Fatalf("the edge still resolves sandbox %s of the deleted group: %v", sb.ID, err)
		}
	}
	if ports, err := f.st.SandboxExposedPorts(ctx, f.ws, keep.ID); err != nil || !slices.Equal(ports, []int{8080}) {
		t.Fatalf("a sandbox of another group exposes %v (%v), want [8080]", ports, err)
	}
}

// An OpenSandbox outage during the delete still hides the group at once; the
// sweeper finishes the teardown once OpenSandbox answers again.
func TestInterruptedGroupDeleteIsFinishedBySweeper(t *testing.T) {
	f := newGroupFixture(t)
	f.createGroup(t, "default")
	doomed := f.createGroup(t, "doomed")
	sb := f.mustCreate(t, doomed.ID)

	f.os.mu.Lock()
	f.os.terminateStatus = http.StatusServiceUnavailable
	f.os.mu.Unlock()
	if code, body := f.do(t, http.MethodDelete, "/v1/sandbox-groups/"+doomed.ID, ""); code != http.StatusNoContent {
		t.Fatalf("delete during an outage = %d %s", code, body)
	}
	if code, _ := f.do(t, http.MethodGet, "/v1/sandbox-groups/"+doomed.ID, ""); code != http.StatusNotFound {
		t.Fatalf("a group being deleted reads %d, want 404", code)
	}
	if _, live := f.os.boxes[f.os.idOf(sb.ID)]; !live {
		t.Fatal("the outage should have kept the sandbox")
	}

	f.os.mu.Lock()
	f.os.terminateStatus = 0
	f.os.mu.Unlock()
	if err := f.svc.sweepGroupDeletes(context.Background(), -time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, live := f.os.boxes[f.os.idOf(sb.ID)]; live {
		t.Fatal("the sweeper did not terminate the deleted group's sandbox")
	}
	var rows int
	if err := f.st.Pool.QueryRow(context.Background(), `SELECT count(*) FROM sandbox_groups WHERE id = $1`, doomed.ID).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("the sweeper left %d group rows, %v", rows, err)
	}
	// The deleted group's name is free at once.
	if g := f.createGroup(t, "doomed"); g.ID == doomed.ID {
		t.Fatal("re-creating the name returned the deleted group")
	}
}

// waitSucceeded polls the store until a build settles succeeded.
func waitSucceeded(t *testing.T, st *store.PGStore, ws, groupID, id string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		b, err := st.SandboxBuild(context.Background(), ws, groupID, id)
		if err != nil {
			t.Fatal(err)
		}
		switch b.Status {
		case store.SandboxBuildSucceeded:
			return
		case store.SandboxBuildFailed:
			t.Fatalf("build %s failed: %v", id, *b.FailureReason)
		}
		if time.Now().After(deadline) {
			t.Fatalf("build %s still %s", id, b.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A workspace delete removes the workspace's imported images from the
// registry before its rows cascade away.
func TestWorkspacePurgeDeletesImportedImages(t *testing.T) {
	f := newImageFixture(t)
	f.svc.Images.Reaper = &RegistryReaper{RegistryConfig: RegistryConfig{BaseURL: f.sink.URL, Prefix: DefaultSnapshotRepoPrefix}}
	ref := hostOf(f.source) + "/library/py:3.13"
	pushImage(t, ref, linuxAMD64, 256)
	b := f.mustImport(t, fmt.Sprintf(`{"name":"py","sourceImage":%q}`, ref))
	waitSucceeded(t, f.st, f.ws, f.group.ID, b.ID)
	stored, err := name.ParseReference(fmt.Sprintf("%s/snapshots/%s/images/%s:image", hostOf(f.sink), store.SandboxNamespace(f.ws), b.ID), name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	if err := (&WorkspacePurger{Images: f.svc.Images}).PurgeWorkspace(context.Background(), f.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := remote.Head(stored); err == nil {
		t.Fatal("the deleted workspace's image is still in the registry")
	}
}

// w33/m1062: SandboxBuildIDs includes status = 'failed' builds, so group
// delete and workspace purge delete registry tags orphaned by transient
// post-copy cleanup failures or in-flight builds flipped to failed by
// FailGroupSandboxBuilds immediately before SandboxBuildIDs.
func TestDeleteGroupAndWorkspacePurgeDeleteFailedBuildImages(t *testing.T) {
	f := newImageFixture(t)
	reaper := &RegistryReaper{RegistryConfig: RegistryConfig{BaseURL: f.sink.URL, Prefix: DefaultSnapshotRepoPrefix}}
	doomed := f.createGroup(t, "doomed")
	ctx := context.Background()

	storedRef := func(t *testing.T, buildID string) name.Reference {
		t.Helper()
		ref, err := name.ParseReference(fmt.Sprintf("%s/snapshots/%s/images/%s:%s", hostOf(f.sink), store.SandboxNamespace(f.ws), buildID, imageTag), name.Insecure)
		if err != nil {
			t.Fatal(err)
		}
		return ref
	}

	// 1. A post-copy boot-tool failure whose immediate deleteImported could
	// not run (simulating a transient Zot outage or nil reaper) leaves a tag
	// on a failed build; group delete still removes it once the reaper works.
	f.svc.Images.Reaper = nil
	distrolessRef := hostOf(f.source) + "/acme/distroless:1"
	pushTo(t, distrolessRef, imageOf(t, tarLayer(t, file("etc/passwd"))))
	code, body := f.do(t, http.MethodPost, "/v1/sandbox-groups/"+doomed.ID+"/builds", fmt.Sprintf(`{"name":"distroless","sourceImage":%q}`, distrolessRef))
	var failedBuild Build
	if err := json.Unmarshal([]byte(body), &failedBuild); code != http.StatusCreated || err != nil {
		t.Fatalf("import distroless = %d %s", code, body)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		row, err := f.st.SandboxBuild(ctx, f.ws, doomed.ID, failedBuild.ID)
		if err != nil {
			t.Fatal(err)
		}
		if row.Status == store.SandboxBuildFailed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("distroless build %s still %s", failedBuild.ID, row.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
	failedStored := storedRef(t, failedBuild.ID)
	if _, err := remote.Head(failedStored); err != nil {
		t.Fatalf("expected orphaned failed build tag in sink before group delete: %v", err)
	}

	// 2. An in-flight running build that already wrote to the sink when group
	// delete runs is flipped to failed by FailGroupSandboxBuilds right before
	// SandboxBuildIDs; its tag must still be deleted.
	inFlight, _, err := f.st.CreateSandboxBuild(ctx, store.NewSandboxBuild{
		WorkspaceID: f.ws, SandboxGroupID: doomed.ID, Name: "inflight",
		SourceRepository: "docker.io", SourceImage: "acme/inflight", SourceReference: "1",
		SourceDigest: "sha256:" + "1111111111111111111111111111111111111111111111111111111111111111",
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := f.st.StartSandboxBuild(ctx, inFlight.ID); err != nil || !ok {
		t.Fatalf("start in-flight = %v, %v", ok, err)
	}
	inFlightStored := storedRef(t, inFlight.ID)
	pushTo(t, inFlightStored.String(), imageOf(t, bootToolsLayer(t)))
	if _, err := remote.Head(inFlightStored); err != nil {
		t.Fatalf("in-flight tag not stored: %v", err)
	}

	f.svc.Images.Reaper = reaper
	if code, body := f.do(t, http.MethodDelete, "/v1/sandbox-groups/"+doomed.ID, ""); code != http.StatusNoContent {
		t.Fatalf("delete group = %d %s", code, body)
	}
	if _, err := remote.Head(failedStored); err == nil {
		t.Error("group delete left orphaned tag of failed post-copy build in registry")
	}
	if _, err := remote.Head(inFlightStored); err == nil {
		t.Error("group delete left tag of in-flight build marked failed by FailGroupSandboxBuilds in registry")
	}

	// 3. Workspace purge also sweeps tags belonging to failed builds.
	wsFailed, _, err := f.st.CreateSandboxBuild(ctx, store.NewSandboxBuild{
		WorkspaceID: f.ws, SandboxGroupID: f.group.ID, Name: "ws-failed",
		SourceRepository: "docker.io", SourceImage: "acme/ws-failed", SourceReference: "1",
		SourceDigest: "sha256:" + "2222222222222222222222222222222222222222222222222222222222222222",
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.FailSandboxBuild(ctx, wsFailed.ID, buildFailedBootTools, "missing tools"); err != nil {
		t.Fatal(err)
	}
	wsFailedStored := storedRef(t, wsFailed.ID)
	pushTo(t, wsFailedStored.String(), imageOf(t, bootToolsLayer(t)))
	if _, err := remote.Head(wsFailedStored); err != nil {
		t.Fatalf("ws-failed tag not stored: %v", err)
	}
	if err := (&WorkspacePurger{Images: f.svc.Images}).PurgeWorkspace(ctx, f.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := remote.Head(wsFailedStored); err == nil {
		t.Error("workspace purge left orphaned tag of failed build in registry")
	}
}
