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
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// rebaseFixture is a registry holding two agent images, the older one's
// build image as the commit writes it (the agent image's layers, then the
// builder's own), and the lifecycle over it.
type rebaseFixture struct {
	host               string
	oldBase, newBase   string
	otherBase          string
	buildDigest        string
	buildLayer         v1.Layer
	lifecycle          *AgentSessionLifecycle
	reaper             *RegistryReaper
	build, workspaceID string
}

// pushRandomImage pushes a random image of layers layers to repo:tag and
// returns it by digest.
func pushRandomImage(t *testing.T, repo, tag string, layers int) (v1.Image, string) {
	t.Helper()
	img, err := random.Image(256, int64(layers))
	if err != nil {
		t.Fatal(err)
	}
	return img, repo + "@" + pushTo(t, repo+":"+tag, img)
}

func newRebaseFixture(t *testing.T) *rebaseFixture {
	t.Helper()
	sink := httptest.NewServer(registry.New())
	t.Cleanup(sink.Close)
	f := &rebaseFixture{host: strings.TrimPrefix(sink.URL, "http://"), build: "arb-0123456789abcdefghij", workspaceID: "tea-a"}
	agentRepo := f.host + "/bex-agent-sandbox"
	older, oldBase := pushRandomImage(t, agentRepo, "old", 3)
	newer, err := mutate.AppendLayers(older, mustLayer(t))
	if err != nil {
		t.Fatal(err)
	}
	_, otherBase := pushRandomImage(t, agentRepo, "other", 2)
	f.oldBase, f.newBase, f.otherBase = oldBase, agentRepo+"@"+pushTo(t, agentRepo+":new", newer), otherBase
	f.buildLayer = mustLayer(t)
	built, err := mutate.AppendLayers(older, f.buildLayer)
	if err != nil {
		t.Fatal(err)
	}
	f.buildDigest = pushTo(t, f.host+"/snapshots/tea-a-sandbox/images/"+f.build+":"+imageTag, built)
	config := RegistryConfig{BaseURL: sink.URL, Prefix: DefaultSnapshotRepoPrefix}
	f.reaper = &RegistryReaper{RegistryConfig: config}
	f.lifecycle = NewAgentSessionLifecycle(&Service{Base: &core.Base{}, Images: &Images{Registry: config, Reaper: f.reaper}})
	return f
}

func mustLayer(t *testing.T) v1.Layer {
	t.Helper()
	layer, err := random.Layer(512, "application/vnd.oci.image.layer.v1.tar+gzip")
	if err != nil {
		t.Fatal(err)
	}
	return layer
}

// ADR111 D4: a clone-only build's image re-based onto a newer agent image is
// that image's layers and config, then the build's own layer, under a tag of
// its own in the build's repository; the build's own image stays as it was.
func TestRebaseAgentBuildImageKeepsTheBuildsLayerOverTheNewAgentImage(t *testing.T) {
	f := newRebaseFixture(t)
	ctx := context.Background()
	digest, err := f.lifecycle.RebaseAgentBuildImage(ctx, f.workspaceID, f.build, f.buildDigest, f.oldBase, f.newBase)
	if err != nil {
		t.Fatal(err)
	}
	repo := f.host + "/snapshots/tea-a-sandbox/images/" + f.build
	tagged, err := name.ParseReference(repo + ":" + rebasedTag(f.newBase))
	if err != nil {
		t.Fatal(err)
	}
	img, err := remote.Image(tagged)
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := img.Digest(); d.String() != digest {
		t.Fatalf("the tag names %s, the rebase reported %s", d, digest)
	}
	newRef, _ := name.ParseReference(f.newBase)
	newBase, err := remote.Image(newRef)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := newBase.Layers()
	got, _ := img.Layers()
	if len(got) != len(want)+1 {
		t.Fatalf("the re-based image has %d layers, want the new agent image's %d and the build's", len(got), len(want))
	}
	for i, layer := range want {
		w, _ := layer.Digest()
		g, _ := got[i].Digest()
		if w != g {
			t.Fatalf("layer %d = %s, want the new agent image's %s", i, g, w)
		}
	}
	own, _ := f.buildLayer.Digest()
	if last, _ := got[len(got)-1].Digest(); last != own {
		t.Fatalf("the top layer = %s, want the build's %s", last, own)
	}
	gotConfig, _ := img.ConfigFile()
	wantConfig, _ := newBase.ConfigFile()
	if len(gotConfig.RootFS.DiffIDs) != len(wantConfig.RootFS.DiffIDs)+1 || gotConfig.Config.Cmd == nil && wantConfig.Config.Cmd != nil {
		t.Fatalf("the re-based config = %+v, want the new agent image's with one more layer", gotConfig.RootFS)
	}
	if !headOK(t, repo+"@"+f.buildDigest) {
		t.Fatal("the build's own image is gone")
	}
	// The purge deletes the build's image and every re-based one.
	if err := f.reaper.DeleteImportedImage(ctx, f.workspaceID, f.build); err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{imageTag, rebasedTag(f.newBase)} {
		if headOK(t, repo+":"+tag) {
			t.Fatalf("tag %s survived the purge", tag)
		}
	}
}

// An image that does not start with the agent image its builder ran is not
// re-based: its own layers cannot be told apart.
func TestRebaseAgentBuildImageRefusesAnotherBase(t *testing.T) {
	f := newRebaseFixture(t)
	for _, from := range []string{f.otherBase, f.newBase} {
		if _, err := f.lifecycle.RebaseAgentBuildImage(context.Background(), f.workspaceID, f.build, f.buildDigest, from, f.newBase); err == nil {
			t.Fatalf("an image re-based from %s, an agent image it was not built on", from)
		}
	}
	if _, err := f.lifecycle.RebaseAgentBuildImage(context.Background(), f.workspaceID, "ags-not-a-build", f.buildDigest, f.oldBase, f.newBase); err == nil {
		t.Fatal("a session id was re-based as a build")
	}
}
