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

package apps

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A sync reads its file from Git, past every request check, so the compiler is
// what stops a "\0" there (w27/m1142). It is refused in validate's words, which
// api's TestBlueprintWithANULIsRefusedAlikeOnEverySurface pins for the other
// surfaces, and the sync's record keeps them.
func TestSyncRefusesANULInTheFileFromGit(t *testing.T) {
	const want = "invalid value of services[0].startCommand on line 6: text must be valid UTF-8 and must not contain NUL"
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Name: "app", Repo: "https://github.com/a/app", Branch: "main",
		Path: CanonicalBlueprintFilename, Manifest: stackManifest, Status: "active", AutoSync: true,
	})
	client := fakeClient()
	svc := &Service{
		Base:       &core.Base{Client: client, Namespace: "default", Workspace: fakeWorkspace{"user-a": "tea-a"}},
		Blueprints: fs,
		GitFetcher: fakeBlueprintFetcher{contents: `services:
  - name: app
    type: web
    runtime: node
    buildCommand: make
    startCommand: "tr '\0' '\n' < in | ./serve"
`},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	_, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", "", "", nil)
	if !errors.Is(err, core.ErrBadRequest) || publicSyncError(err) != "bad request: "+want {
		t.Fatalf("manual sync = %v, want 400 %q", err, want)
	}
	pushTriggeredSync(context.Background(), svc, "tea-a", "blp-1")

	if len(fs.syncs) != 2 {
		t.Fatalf("recorded %d syncs, want the manual and the pushed one", len(fs.syncs))
	}
	for id, sync := range fs.syncs {
		if sync.ErrorMessage == nil || *sync.ErrorMessage != "bad request: "+want {
			t.Errorf("sync %s recorded %+v, want error %q", id, sync, want)
		}
	}
	if stored := fs.blueprints["blp-1"]; stored.Manifest != stackManifest {
		t.Errorf("a refused file replaced the stored manifest: %q", stored.Manifest)
	}
	var stored appv1alpha1.AppList
	if err := client.List(ctx, &stored); err != nil {
		t.Fatal(err)
	}
	if len(stored.Items) != 0 {
		t.Errorf("a refused sync stored %d Apps", len(stored.Items))
	}
}
