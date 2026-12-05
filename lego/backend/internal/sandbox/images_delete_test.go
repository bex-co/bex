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
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w3/m367: Render's delete-sandbox-build. A build a sandbox still runs from is
// kept (409 image_in_use, naming the sandbox); once that sandbox has
// terminated, the delete answers 204, the build leaves every read and the
// create-by-name, its registry image is gone, a repeat answers 204 again, and
// the same image imports as a new build.
func TestDeleteImageAsOnRender(t *testing.T) {
	f := newImageFixture(t)
	f.svc.Images.Reaper = &RegistryReaper{RegistryConfig: RegistryConfig{BaseURL: f.sink.URL, Prefix: DefaultSnapshotRepoPrefix}}
	ref := hostOf(f.source) + "/library/py:3.13"
	pushImage(t, ref, linuxAMD64, 256)
	b := f.mustImport(t, fmt.Sprintf(`{"name":"py","sourceImage":%q}`, ref))
	waitSucceeded(t, f.st, f.ws, f.group.ID, b.ID)
	buildPath := "/v1/sandbox-groups/" + f.group.ID + "/builds/" + b.ID

	code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildId":%q}`, f.ws, f.group.ID, b.ID))
	var sb Sandbox
	if err := json.Unmarshal([]byte(body), &sb); code != http.StatusCreated || err != nil {
		t.Fatalf("create from the build = %d %s", code, body)
	}
	if code, body := f.do(t, http.MethodDelete, buildPath, ""); code != http.StatusConflict || errCode(body) != CodeImageInUse || !strings.Contains(body, sb.ID) {
		t.Fatalf("delete while %s runs = %d %s, want 409 %s naming it", sb.ID, code, body, CodeImageInUse)
	}
	// The refused delete changed nothing: the build reads and starts sandboxes.
	if code, body := f.do(t, http.MethodGet, buildPath, ""); code != http.StatusOK {
		t.Fatalf("get after a refused delete = %d %s, want 200", code, body)
	}
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildName":"py"}`, f.ws, f.group.ID)); code != http.StatusCreated {
		t.Fatalf("create by name after a refused delete = %d %s, want 201", code, body)
	} else {
		var second Sandbox
		_ = json.Unmarshal([]byte(body), &second)
		if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+second.ID+"/terminate?ownerId="+f.ws, ""); code >= 300 {
			t.Fatalf("terminate %s = %d %s", second.ID, code, body)
		}
	}
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/terminate?ownerId="+f.ws, ""); code >= 300 {
		t.Fatalf("terminate = %d %s", code, body)
	}

	if code, body := f.do(t, http.MethodDelete, buildPath, ""); code != http.StatusNoContent || body != "" {
		t.Fatalf("delete = %d %q, want 204 and no body", code, body)
	}
	if code, body := f.do(t, http.MethodGet, buildPath, ""); code != http.StatusNotFound || errCode(body) != CodeBuildNotFound {
		t.Errorf("get after delete = %d %s, want 404 %s", code, body, CodeBuildNotFound)
	}
	if code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups/"+f.group.ID+"/builds", ""); code != http.StatusOK || strings.Contains(body, b.ID) {
		t.Errorf("list after delete = %d %s, want the build gone", code, body)
	}
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildName":"py"}`, f.ws, f.group.ID)); code != http.StatusNotFound || errCode(body) != CodeBuildNotFound {
		t.Errorf("create by name after delete = %d %s, want 404 %s", code, body, CodeBuildNotFound)
	}
	stored, err := name.ParseReference(fmt.Sprintf("%s/snapshots/%s/images/%s:image", hostOf(f.sink), store.SandboxNamespace(f.ws), b.ID), name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := remote.Head(stored); err == nil {
		t.Error("the deleted build's image is still in the registry")
	}
	if code, body := f.do(t, http.MethodDelete, buildPath, ""); code != http.StatusNoContent {
		t.Errorf("repeated delete = %d %s, want 204", code, body)
	}
	if code, body := f.do(t, http.MethodDelete, "/v1/sandbox-groups/"+f.group.ID+"/builds/sbb-00000000000000000000", ""); code != http.StatusNotFound || errCode(body) != CodeBuildNotFound {
		t.Errorf("delete of an unknown build = %d %s, want 404", code, body)
	}
	if again := f.mustImport(t, fmt.Sprintf(`{"name":"py","sourceImage":%q}`, ref)); again.ID == b.ID {
		t.Errorf("re-import after delete returned the deleted build %s", b.ID)
	}
}

// w22/025: Render's image_in_use also names "unexpired snapshots that have
// not failed", "snapshots of sandboxes restored from earlier snapshots of the
// build" included, and so the sandboxes restored from them. Each keeps the
// image on REST, GraphQL and MCP alike until it ends; a failed or expired
// snapshot, and one of a template image, keeps nothing.
func TestSnapshotsKeepTheImageTheyDescendFrom(t *testing.T) {
	f := newSnapshotFixture(t)
	gql := newGQLDriver(t, f.svc)
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	b := f.seedBuild(t, "held", store.SandboxBuildSucceeded)
	buildPath := "/v1/sandbox-groups/" + f.group.ID + "/builds/" + b.ID
	refusedFor := func(dependent, says string) {
		t.Helper()
		code, body := f.do(t, http.MethodDelete, buildPath, "")
		var refusal struct {
			Message string `json:"message"`
			Params  struct {
				Dependents []string `json:"dependents"`
			} `json:"params"`
		}
		_ = json.Unmarshal([]byte(body), &refusal)
		if code != http.StatusConflict || errCode(body) != CodeImageInUse || !slices.Equal(refusal.Params.Dependents, []string{dependent}) ||
			!strings.Contains(refusal.Message, dependent) || !strings.HasPrefix(refusal.Message, says) {
			t.Fatalf("delete = %d %s, want 409 %s naming only %s and saying %q", code, body, CodeImageInUse, dependent, says)
		}
		if out := gql.run("deleteSandboxImage", `mutation($g: String!, $id: String!) { deleteSandboxImage(sandboxGroupId: $g, id: $id) }`,
			map[string]any{"g": f.group.ID, "id": b.ID}); out.Code != CodeImageInUse {
			t.Fatalf("GraphQL delete while %s lives = %+v, want %s", dependent, out, CodeImageInUse)
		}
		if out := mcpd.call("delete_sandbox_image", map[string]any{"sandboxGroupId": f.group.ID, "id": b.ID}); out.Code != CodeImageInUse {
			t.Fatalf("MCP delete while %s lives = %+v, want %s", dependent, out, CodeImageInUse)
		}
	}
	const bySandboxes, bySnapshots = "sandboxes that have not terminated", "snapshots that have not expired"

	source := f.sandbox(t, fmt.Sprintf(`"buildId":%q`, b.ID))
	first, _ := f.available(t, source.ID, `{"kind":"filesystem"}`)
	broken := f.mustCapture(t, source.ID, `{"kind":"filesystem"}`)
	f.os.settleCapture(*f.row(t, broken.ID).RuntimeID, osSnapshotFailed)
	f.sweep(t)
	f.available(t, f.sandbox(t, "").ID, `{"kind":"filesystem"}`)
	f.terminate(t, source.ID)
	refusedFor(first.ID, bySnapshots)

	// A sandbox restored from it keeps the image once the snapshot is deleted.
	code, out := f.restore(t, fmt.Sprintf(`"snapshotId":%q`, first.ID))
	var restored Sandbox
	if err := json.Unmarshal([]byte(out), &restored); code != http.StatusCreated || err != nil {
		t.Fatalf("restore = %d %s", code, out)
	}
	if code, out := f.do(t, http.MethodDelete, "/v1/sandbox-groups/"+f.group.ID+"/snapshots/"+first.ID, ""); code != http.StatusNoContent {
		t.Fatalf("delete %s = %d %s", first.ID, code, out)
	}
	refusedFor(restored.ID, bySandboxes)

	// So does that sandbox's own snapshot once the sandbox has terminated,
	// until it expires.
	second, _ := f.available(t, restored.ID, `{"kind":"filesystem","ttlSeconds":3600}`)
	f.terminate(t, restored.ID)
	refusedFor(second.ID, bySnapshots)
	f.now = f.now.Add(2 * time.Hour)
	if code, out := f.do(t, http.MethodDelete, buildPath, ""); code != http.StatusNoContent {
		t.Fatalf("delete once every snapshot of it expired or failed = %d %s, want 204", code, out)
	}
}

// The refusal says what keeps the image and what to do about it: Render's
// "Terminate the sandboxes and delete the snapshots, or wait for them to
// expire".
func TestImageInUseNamesSandboxesThenSnapshots(t *testing.T) {
	for _, tc := range []struct {
		d    imageDependents
		want string
	}{
		{imageDependents{sandboxes: []string{"sbx-a", "sbx-b"}},
			"sandboxes that have not terminated still depend on this build: sbx-a, sbx-b; terminate them before deleting it"},
		{imageDependents{hidden: 2},
			"sandboxes that have not terminated still depend on this build: 2 of other members; terminate them before deleting it"},
		{imageDependents{snapshots: []string{"snp-a"}},
			"snapshots that have not expired still depend on this build: snp-a; delete them, or wait for them to expire, before deleting it"},
		{imageDependents{sandboxes: []string{"sbx-a"}, hidden: 1, snapshots: []string{"snp-a", "snp-b"}},
			"sandboxes that have not terminated and snapshots that have not expired still depend on this build: sandboxes sbx-a and 1 of other members; " +
				"snapshots snp-a, snp-b; terminate the sandboxes and delete the snapshots, or wait for them to expire, before deleting it"},
	} {
		err := imageInUse("sbb-x", tc.d)
		if err == nil || err.Error() != tc.want {
			t.Errorf("imageInUse(%+v) = %v, want %q", tc.d, err, tc.want)
		}
	}
}

// w22/025: the delete gate reads the sandbox's live substrate state, not its
// record, and a snapshot's status at the delete. A suspended sandbox still
// holds its image, terminated and errored ones release it, and a snapshot
// still being captured holds it too: it is unexpired and has not failed.
func TestImageDeleteAgreesWithSandboxLifecycle(t *testing.T) {
	buildPath := func(f *snapshotFixture, buildID string) string {
		return "/v1/sandbox-groups/" + f.group.ID + "/builds/" + buildID
	}
	tryDelete := func(t *testing.T, f *snapshotFixture, buildID string) (int, string) {
		t.Helper()
		return f.do(t, http.MethodDelete, buildPath(f, buildID), "")
	}
	tryGet := func(t *testing.T, f *snapshotFixture, buildID string) (int, string) {
		t.Helper()
		return f.do(t, http.MethodGet, buildPath(f, buildID), "")
	}
	refusalMessage := func(t *testing.T, body string) string {
		t.Helper()
		var refusal struct {
			Message string `json:"message"`
		}
		if err := json.Unmarshal([]byte(body), &refusal); err != nil {
			t.Fatalf("refusal is not JSON: %v: %s", err, body)
		}
		return refusal.Message
	}

	t.Run("suspended holds", func(t *testing.T) {
		f := newSnapshotFixture(t)
		b := f.seedBuild(t, "lifecycle", store.SandboxBuildSucceeded)
		sb := f.sandbox(t, fmt.Sprintf(`"buildId":%q`, b.ID))
		f.suspend(t, sb)
		code, body := tryDelete(t, f, b.ID)
		if code != http.StatusConflict || errCode(body) != CodeImageInUse || !strings.Contains(body, sb.ID) {
			t.Fatalf("delete with %s suspended = %d %s, want 409 %s naming it", sb.ID, code, body, CodeImageInUse)
		}
		if code, body := tryGet(t, f, b.ID); code != http.StatusOK {
			t.Errorf("get after the refused delete = %d %s, want 200", code, body)
		}
	})
	t.Run("errored releases", func(t *testing.T) {
		f := newSnapshotFixture(t)
		b := f.seedBuild(t, "lifecycle", store.SandboxBuildSucceeded)
		sb := f.sandbox(t, fmt.Sprintf(`"buildId":%q`, b.ID))
		f.os.set(f.os.idOf(sb.ID), func(b *fakeBox) { b.state = "Error" })
		code, body := tryDelete(t, f, b.ID)
		if code != http.StatusNoContent || body != "" {
			t.Fatalf("delete with %s errored = %d %q, want 204 and no body", sb.ID, code, body)
		}
		if code, body := tryGet(t, f, b.ID); code != http.StatusNotFound || errCode(body) != CodeBuildNotFound {
			t.Errorf("get after delete = %d %s, want 404 %s", code, body, CodeBuildNotFound)
		}
	})
	t.Run("terminated releases", func(t *testing.T) {
		f := newSnapshotFixture(t)
		b := f.seedBuild(t, "lifecycle", store.SandboxBuildSucceeded)
		sb := f.sandbox(t, fmt.Sprintf(`"buildId":%q`, b.ID))
		f.terminate(t, sb.ID)
		code, body := tryDelete(t, f, b.ID)
		if code != http.StatusNoContent || body != "" {
			t.Fatalf("delete with %s terminated = %d %q, want 204 and no body", sb.ID, code, body)
		}
		if code, body := tryGet(t, f, b.ID); code != http.StatusNotFound || errCode(body) != CodeBuildNotFound {
			t.Errorf("get after delete = %d %s, want 404 %s", code, body, CodeBuildNotFound)
		}
	})
	t.Run("capturing holds", func(t *testing.T) {
		f := newSnapshotFixture(t)
		b := f.seedBuild(t, "lifecycle", store.SandboxBuildSucceeded)
		sb := f.sandbox(t, fmt.Sprintf(`"buildId":%q`, b.ID))
		snap := f.mustCapture(t, sb.ID, `{"kind":"filesystem"}`)
		// The running source and its capturing snapshot each hold the
		// image, so the refusal names both.
		code, body := tryDelete(t, f, b.ID)
		if code != http.StatusConflict || errCode(body) != CodeImageInUse || !strings.Contains(body, snap.ID) ||
			!strings.Contains(body, sb.ID) || !strings.HasPrefix(refusalMessage(t, body),
			"sandboxes that have not terminated and snapshots that have not expired") {
			t.Fatalf("delete while %s is capturing = %d %s, want 409 %s naming it and %s", snap.ID, code, body, CodeImageInUse, sb.ID)
		}
		// Once the source has terminated, the capturing snapshot alone
		// still holds it.
		f.terminate(t, sb.ID)
		code, body = tryDelete(t, f, b.ID)
		if code != http.StatusConflict || errCode(body) != CodeImageInUse || !strings.Contains(body, snap.ID) ||
			strings.Contains(body, sb.ID) || !strings.HasPrefix(refusalMessage(t, body), "snapshots that have not expired") {
			t.Fatalf("delete after the source terminated = %d %s, want 409 %s naming only %s", code, body, CodeImageInUse, snap.ID)
		}
		if code, body := tryGet(t, f, b.ID); code != http.StatusOK {
			t.Errorf("get after the refused delete = %d %s, want 200", code, body)
		}
	})
}

// A build reads Render's failureCode: null while it runs or once it has
// succeeded, and the kind of failure once it failed. The classifier names
// source-registry refusals by kind and anything bex's own side did as
// internal_error.
func TestBuildFailureCode(t *testing.T) {
	f := newImageFixture(t)
	ref := hostOf(f.source) + "/library/py:3.13"
	pushImage(t, ref, linuxAMD64, 128)
	ok := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"py","sourceImage":%q}`, ref)).ID)
	if ok.Status != store.SandboxBuildSucceeded || ok.FailureCode != nil {
		t.Fatalf("succeeded build = %+v, want a null failureCode", ok)
	}

	for _, tc := range []struct {
		err  error
		want string
	}{
		{sourceError{&transport.Error{StatusCode: http.StatusUnauthorized}}, "image_access_denied"},
		{sourceError{&transport.Error{StatusCode: http.StatusForbidden}}, "image_access_denied"},
		{sourceError{&transport.Error{StatusCode: http.StatusNotFound}}, "image_not_found"},
		{sourceError{&transport.Error{StatusCode: http.StatusBadGateway}}, "image_pull_failed"},
		{sourceError{errors.New("connection reset")}, "image_pull_failed"},
		{fmt.Errorf("copy: %w", context.DeadlineExceeded), "deadline_exceeded"},
		{&transport.Error{StatusCode: http.StatusNotFound}, "internal_error"}, // the sandbox registry's own 404
		// The image's own failure keeps Render's code, however it is wrapped (w22/m785).
		{fmt.Errorf("check: %w", &buildFailure{code: buildFailedBootTools, reason: "image lacks cat"}), "missing_boot_tools"},
		{&buildFailure{code: buildFailedPlatform, reason: "source image is linux/arm64"}, "unsupported_platform"},
		{fmt.Errorf("read the imported image's layers: %w", registryReadError{errors.New("unexpected EOF")}), "internal_error"},
		{errors.New("the sandbox registry credential is unavailable"), "internal_error"},
	} {
		if got, _ := buildFailureOf(tc.err); got != tc.want {
			t.Errorf("buildFailureOf(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
	// A source layer read inside the write (the source image is lazy) is the
	// source's refusal; the sandbox registry's own error is not.
	src, _ := http.NewRequest(http.MethodGet, "https://registry.example/v2/library/py/blobs/sha256:aa", nil)
	sink, _ := http.NewRequest(http.MethodPut, "https://sink.example/v2/x/manifests/image", nil)
	if !fromOtherHost(fmt.Errorf("write: %w", &transport.Error{StatusCode: http.StatusForbidden, Request: src}), "sink.example") {
		t.Error("a source blob refusal during the write was not read as the source's")
	}
	if fromOtherHost(&transport.Error{StatusCode: http.StatusForbidden, Request: sink}, "sink.example") || fromOtherHost(errors.New("boom"), "sink.example") {
		t.Error("the sandbox registry's own error was read as the source's")
	}
	// A build that failed before codes were recorded reads internal_error.
	if got := failureCode(store.SandboxBuild{Status: store.SandboxBuildFailed}); got == nil || *got != "internal_error" {
		t.Errorf("legacy failed build failureCode = %v, want internal_error", got)
	}
}
