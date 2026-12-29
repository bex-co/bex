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
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w3-routine/313: a build whose image the sandbox registry has lost, as in a
// rebuild without the registry's volume, is failed so its image can be
// imported again. Nothing undoes that, so only the registry's own answer that
// it does not know the image does it. These run against a real control-plane
// Postgres, a source registry and the sandbox registry.

// rebuiltRegistry gives the fixture a new, empty sandbox registry, as a
// rebuild without the old one's volume does.
func (f *imageFixture) rebuiltRegistry(t *testing.T) {
	t.Helper()
	f.sink = httptest.NewServer(registry.New())
	t.Cleanup(f.sink.Close)
	f.svc.Images.Registry.BaseURL = f.sink.URL
}

// loseManifest deletes the image the build names from the sandbox registry,
// which keeps the build's repository.
func (f *imageFixture) loseManifest(t *testing.T, buildID string) {
	t.Helper()
	repo, err := f.svc.Images.imageRepository(f.ws, buildID)
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Delete(repo.Digest(*f.buildRow(t, buildID).ImageDigest), importerAuth); err != nil {
		t.Fatal(err)
	}
}

// createFrom asks for a sandbox from selector, a buildId or buildName member.
func (f *imageFixture) createFrom(t *testing.T, selector string) (int, string) {
	t.Helper()
	return f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,%s}`, f.ws, f.group.ID, selector))
}

// importBody imports what the source registry holds at acme/<imageName>:1.
func (f *imageFixture) importBody(imageName string) string {
	return fmt.Sprintf(`{"name":%q,"sourceImage":%q}`, imageName, hostOf(f.source)+"/acme/"+imageName+":1")
}

// importedBeforeFromSource is importedBefore for an image the source registry
// still serves, so the same name and digest can be imported again.
func (f *imageFixture) importedBeforeFromSource(t *testing.T, imageName string) store.SandboxBuild {
	t.Helper()
	source := userImage(t, "app")
	b, digest := f.importedBefore(t, imageName, source)
	if got := pushTo(t, fmt.Sprintf("%s/acme/%s:1", hostOf(f.source), imageName), source); got != digest {
		t.Fatalf("the source serves %s, the build records %s", got, digest)
	}
	return b
}

// refusedAsLost fails unless a create from the build answers Render's 409 for
// a build that did not succeed, says to import the image again, and starts
// nothing, and the build reads failed on the API with the same reason.
func (f *imageFixture) refusedAsLost(t *testing.T, buildID string) {
	t.Helper()
	started := len(f.os.boxes)
	code, body := f.createFrom(t, fmt.Sprintf(`"buildId":%q`, buildID))
	if code != http.StatusConflict || errCode(body) != CodeBuildNotSucceeded || !strings.Contains(body, lostImageReason) ||
		!strings.Contains(body, `"status":"failed"`) || strings.Contains(body, hostOf(f.sink)) {
		t.Fatalf("create = %d %s, want 409 %s saying to import the image again and no registry address", code, body, CodeBuildNotSucceeded)
	}
	if len(f.os.boxes) != started {
		t.Fatalf("the create started %d sandboxes, want none", len(f.os.boxes)-started)
	}
	code, body = f.do(t, http.MethodGet, "/v1/sandbox-groups/"+f.group.ID+"/builds/"+buildID, "")
	var b Build
	if err := json.Unmarshal([]byte(body), &b); code != http.StatusOK || err != nil {
		t.Fatalf("read = %d %s", code, body)
	}
	if b.Status != store.SandboxBuildFailed || deref(b.FailureCode) != buildFailedInternal || deref(b.FailureReason) != lostImageReason {
		t.Fatalf("build = %s (code %s, reason %s), want failed %s with the reason", b.Status, deref(b.FailureCode), deref(b.FailureReason), buildFailedInternal)
	}
}

func TestACreateFailsABuildWhoseImageTheRegistryLost(t *testing.T) {
	for _, tc := range []struct {
		name string
		lose func(t *testing.T, f *imageFixture, b store.SandboxBuild)
	}{
		{"its repository, with the registry's volume", func(t *testing.T, f *imageFixture, _ store.SandboxBuild) { f.rebuiltRegistry(t) }},
		{"its manifest", func(t *testing.T, f *imageFixture, b store.SandboxBuild) { f.loseManifest(t, b.ID) }},
		{"the image of a build that only lacks its working directory", func(t *testing.T, f *imageFixture, b store.SandboxBuild) {
			if _, err := f.st.Pool.Exec(context.Background(), `UPDATE sandbox_builds SET user_ignored = true, working_dir = NULL WHERE id = $1`, b.ID); err != nil {
				t.Fatal(err)
			}
			f.rebuiltRegistry(t)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newImageFixture(t)
			before := f.importedBeforeFromSource(t, "legacy-gone")
			tc.lose(t, f, before)
			f.refusedAsLost(t, before.ID)
			f.refusedAsLost(t, before.ID) // the build's own state now, whatever the registry says

			// The same name and digest is a new import, which works.
			again := f.mustImport(t, f.importBody("legacy-gone"))
			if again.ID == before.ID || again.SourceDigest != before.SourceDigest {
				t.Fatalf("import = %+v, want a new build of %s", again, before.SourceDigest)
			}
			if done := f.waitBuild(t, again.ID); done.Status != store.SandboxBuildSucceeded {
				t.Fatalf("import = %+v (reason %s)", done, deref(done.FailureReason))
			}
			f.startedFrom(t, again.ID)
			if code, body := f.createFrom(t, `"buildName":"legacy-gone"`); code != http.StatusCreated {
				t.Fatalf("create by name = %d %s, want the new build's sandbox", code, body)
			}
		})
	}
}

// A name is its newest build that succeeded, as on Render, so a create by name
// passes over a newer build whose image is lost; with none left it is the 409.
func TestACreateByNamePassesOverALostBuild(t *testing.T) {
	f := newImageFixture(t)
	older := f.importedBeforeFromSource(t, "app")
	newer := f.importedBeforeFromSource(t, "app")
	f.loseManifest(t, newer.ID)
	code, body := f.createFrom(t, `"buildName":"app"`)
	var sb Sandbox
	if err := json.Unmarshal([]byte(body), &sb); code != http.StatusCreated || err != nil || sb.Image != older.ID {
		t.Fatalf("create by name = %d %s, want a sandbox from the older build %s", code, body, older.ID)
	}
	if got := f.buildRow(t, newer.ID); got.Status != store.SandboxBuildFailed {
		t.Fatalf("the newer build = %+v, want it failed", got)
	}

	// The older build's sandbox marked it as needing nothing of the registry,
	// so it is put back as a build from before to lose its image too.
	if _, err := f.st.Pool.Exec(context.Background(), `UPDATE sandbox_builds SET user_ignored = false WHERE id = $1`, older.ID); err != nil {
		t.Fatal(err)
	}
	f.loseManifest(t, older.ID)
	code, body = f.createFrom(t, `"buildName":"app"`)
	if code != http.StatusConflict || errCode(body) != CodeBuildNotSucceeded || !strings.Contains(body, lostImageReason) || !strings.Contains(body, newer.ID) {
		t.Fatalf("create by name = %d %s, want 409 %s naming the newest build %s and its reason", code, body, CodeBuildNotSucceeded, newer.ID)
	}
}

// Importing an image again repairs a build whose image is lost without a
// create having found it out, also one from today's import, whose creates ask
// the registry nothing.
func TestAnImportReplacesABuildWhoseImageTheRegistryLost(t *testing.T) {
	f := newImageFixture(t)
	pushTo(t, hostOf(f.source)+"/acme/app:1", userImage(t, "app"))
	first := f.waitBuild(t, f.mustImport(t, f.importBody("app")).ID)
	if first.Status != store.SandboxBuildSucceeded || !f.buildRow(t, first.ID).UserIgnored {
		t.Fatalf("import = %+v", first)
	}
	f.rebuiltRegistry(t)
	second := f.mustImport(t, f.importBody("app"))
	if second.ID == first.ID || second.SourceDigest != first.SourceDigest {
		t.Fatalf("import = %+v, want a new build of the same image as %s", second, first.ID)
	}
	if done := f.waitBuild(t, second.ID); done.Status != store.SandboxBuildSucceeded {
		t.Fatalf("import = %+v (reason %s)", done, deref(done.FailureReason))
	}
	f.refusedAsLost(t, first.ID)
	f.startedFrom(t, second.ID)
	if third := f.mustImport(t, f.importBody("app")); third.ID != second.ID {
		t.Fatalf("import = %s, want the build whose image the registry holds, %s", third.ID, second.ID)
	}
}

// Every other answer keeps the build and the 503 the caller can retry: the
// image may well be there. Once the registry answers again, the build works.
func TestARegistryThatDoesNotSayTheImageIsUnknownFailsNoBuild(t *testing.T) {
	f := newImageFixture(t)
	const unknown = `{"errors":[{"code":"MANIFEST_UNKNOWN","message":"manifest unknown"}]}`
	answer := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
	}
	cases := []struct {
		name   string
		answer http.HandlerFunc
	}{
		{"starting, or out of its storage for now", answer(http.StatusServiceUnavailable, "")},
		{"failing to sync, as Zot says it", answer(http.StatusServiceUnavailable, unknown)},
		{"failing", answer(http.StatusInternalServerError, "")},
		{"behind a gateway that fails", answer(http.StatusBadGateway, unknown)},
		{"refusing the credentials", answer(http.StatusUnauthorized, `{"errors":[{"code":"UNAUTHORIZED","message":"authentication required"}]}`)},
		{"denying the repository", answer(http.StatusForbidden, `{"errors":[{"code":"DENIED","message":"requested access to the resource is denied"}]}`)},
		{"limiting reads", answer(http.StatusTooManyRequests, `{"errors":[{"code":"TOOMANYREQUESTS","message":"too many requests"}]}`)},
		{"a 404 that names no reason", answer(http.StatusNotFound, "")},
		{"a 404 from something else", answer(http.StatusNotFound, "<html>404 page not found</html>")},
		{"a 404 for another reason", answer(http.StatusNotFound, `{"errors":[{"code":"BLOB_UNKNOWN","message":"blob unknown to registry"}]}`)},
		{"a 404 for two reasons", answer(http.StatusNotFound, `{"errors":[{"code":"MANIFEST_UNKNOWN"},{"code":"DENIED"}]}`)},
		{"an answer that is no manifest", answer(http.StatusOK, "{")},
		{"hanging up", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }},
	}
	builds := make([]store.SandboxBuild, len(cases))
	var mu sync.Mutex
	faults := map[string]http.HandlerFunc{} // by build id
	for n, tc := range cases {
		builds[n] = f.importedBeforeFromSource(t, fmt.Sprintf("legacy-%d", n))
		faults[builds[n].ID] = tc.answer
	}
	down := f.importedBeforeFromSource(t, "legacy-down")
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var fault http.HandlerFunc
		if _, rest, ok := strings.Cut(r.URL.Path, imagesSegment); ok && strings.Contains(rest, "/manifests/") {
			id, _, _ := strings.Cut(rest, "/")
			mu.Lock()
			fault = faults[id]
			mu.Unlock()
		}
		if fault != nil {
			fault(w, r)
			return
		}
		f.sink.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(front.Close)
	f.svc.Images.Registry.BaseURL = front.URL

	keeps := func(t *testing.T, b store.SandboxBuild) {
		t.Helper()
		code, body := f.createFrom(t, fmt.Sprintf(`"buildId":%q`, b.ID))
		if code != http.StatusServiceUnavailable || errCode(body) != CodeSandboxImagesUnavailable || strings.Contains(body, hostOf(front)) {
			t.Fatalf("create = %d %s, want 503 %s and no registry address", code, body, CodeSandboxImagesUnavailable)
		}
		if again := f.mustImport(t, f.importBody(b.Name)); again.ID != b.ID {
			t.Fatalf("import = %+v, want the build the group has, %s", again, b.ID)
		}
		if row := f.buildRow(t, b.ID); row.Status != store.SandboxBuildSucceeded || row.UserIgnored || *row.ImageDigest != *b.ImageDigest || row.FailureReason != nil {
			t.Fatalf("row = %+v, want it as it was", row)
		}
	}
	// The registry client retries some answers for seconds, so the cases run
	// side by side.
	t.Run("answers", func(t *testing.T) {
		for n, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				keeps(t, builds[n])
			})
		}
	})
	t.Run("down", func(t *testing.T) {
		f.svc.Images.Registry.BaseURL = "http://127.0.0.1:1" // nothing listens
		keeps(t, down)
		f.svc.Images.Registry.BaseURL = front.URL
	})
	if len(f.os.boxes) != 0 {
		t.Fatalf("%d sandboxes started, want none", len(f.os.boxes))
	}

	mu.Lock()
	clear(faults)
	mu.Unlock()
	for _, b := range append(builds, down) {
		f.startedFrom(t, b.ID)
	}
}
