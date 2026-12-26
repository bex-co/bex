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

package deploys

import (
	"context"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Render (render.com/docs/rollbacks § Registry-hosted Docker image, read
// 2026-12-21): "Render pulls the exact same image digest that was pulled for
// the target deploy. This is true even if the target deploy specified its
// image with a tag" (w41/006). Until that rewrite a tag pulled "the latest
// image associated with that tag", which bex matched in w4/m432.

const (
	digestA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	digestB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// goLive closes deploy id live as the reconciler does: ResolvedImage is the
// reference the operator ran and image.sha the digest it recorded ("" when it
// recorded none).
func goLive(t *testing.T, ds *fakeStore, id, resolved, sha string) {
	t.Helper()
	if won, err := ds.CloseDeploy(context.Background(), id, store.DeployLive, resolved); err != nil || !won {
		t.Fatalf("close %s live: %v %v", id, won, err)
	}
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for appID, rows := range ds.byApp {
		for i := range rows {
			if rows[i].ID == id {
				ds.byApp[appID][i].ImageSHA = sha
			}
		}
	}
}

// rollbackImageFixture: the target deploy ran image (as deployed), which the
// operator resolved to resolved and recorded sha for; a later deploy of web:v2
// serves now.
func rollbackImageFixture(t *testing.T, image, resolved, sha string) (*Service, *fakeStore, store.Deploy) {
	t.Helper()
	ctx := context.Background()
	ds := newFakeStore()
	target, _ := ds.CreateDeploy(ctx, "srv-1", "create", image, 1, store.CommitInfo{}, "")
	goLive(t, ds, target.ID, resolved, sha)
	next, _ := ds.CreateDeploy(ctx, "srv-1", "api", "docker.io/acme/web:v2", 2, store.CommitInfo{}, "")
	goLive(t, ds, next.ID, "docker.io/acme/web@"+digestB, digestB)
	app := sampleApp("web", "srv-1")
	app.Generation = 2
	app.Spec.Image = "docker.io/acme/web:v2"
	svc, _ := newService(ds, app)
	recordLiveReleases(t, svc)
	target, _ = ds.GetDeploy(ctx, "srv-1", target.ID)
	return svc, ds, target
}

func TestRollbackRunsTheDigestTheTargetPulled(t *testing.T) {
	const (
		tag    = "docker.io/acme/web:v1"
		pinned = "docker.io/acme/web@" + digestA
		build  = "zot.bex-registry.svc:5000/t/web:gen-1@" + digestA
	)
	for _, tc := range []struct {
		name, image, resolved, sha string
		// run is the selection's image, row the rollback row's image.ref.
		run, row string
	}{
		// A tag runs the digest its target pulled, not what the tag names now;
		// the row names the tag, as the target's did.
		{"tag", tag, pinned, digestA, pinned, tag},
		// The digest read off the target's pod when the operator ran the tag
		// itself (image.sha only).
		{"tag with only its image.sha", tag, tag, digestA, pinned, tag},
		// A target that went live before image.sha keeps its pinned reference.
		{"tag with only its pinned reference", tag, pinned, "", pinned, tag},
		// The repository keeps its host and port; only the tag is dropped.
		{"tag on a registry port", "registry.example.com:5000/acme/web:v1", "registry.example.com:5000/acme/web@" + digestA, digestA,
			"registry.example.com:5000/acme/web@" + digestA, "registry.example.com:5000/acme/web:v1"},
		{"implicit latest", "acme/web", "acme/web@" + digestA, digestA, "acme/web@" + digestA, "acme/web"},
		// A target recorded before bex kept its digest pulls its tag again.
		{"tag with no recorded digest", tag, tag, "", tag, tag},
		// A digest always names the same image.
		{"digest", pinned, pinned, digestA, pinned, pinned},
		{"tag and digest", "docker.io/acme/web:v1@" + digestA, pinned, digestA, "docker.io/acme/web:v1@" + digestA, "docker.io/acme/web:v1@" + digestA},
		// A build bex made from source is its own retained artifact: the exact
		// image the target ran, never its mutable gen-N tag.
		{"repository build", "", build, digestA, build, build},
		{"platform registry reference", "zot.bex-registry.svc:5000/t/web:gen-1", build, digestA, build, build},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, ds, target := rollbackImageFixture(t, tc.image, tc.resolved, tc.sha)
			rolled, err := svc.Rollback(context.Background(), "web", target.ID)
			if err != nil {
				t.Fatalf("Rollback: %v", err)
			}
			selected := getApp(t, svc.Client, "web").Spec.ReleaseConfig
			if selected == nil || selected.Image != tc.run {
				t.Fatalf("selection = %+v, want image %q", selected, tc.run)
			}
			// The view prints the public form of a platform reference.
			if want := store.PublicImageRef(tc.row); rolled.Image != want {
				t.Fatalf("rollback deploy image = %q, want %q", rolled.Image, want)
			}
			row, err := ds.GetDeploy(context.Background(), "srv-1", rolled.ID)
			if err != nil || row.ResolvedImage != tc.run {
				t.Fatalf("rollback row resolved image = %q (err %v), want %q", row.ResolvedImage, err, tc.run)
			}
		})
	}
}

// tagRegistry stands in for a registry whose tags move: what the operator
// pulls for a reference, by tag or by digest.
type tagRegistry map[string]string // tag → digest

func (r tagRegistry) pull(ref string) (resolved, sha string) {
	if _, sha, ok := strings.Cut(ref, "@"); ok {
		return ref, sha
	}
	i := strings.LastIndex(ref, ":")
	return ref[:i] + "@" + r[ref[i+1:]], r[ref[i+1:]]
}

// The item's definition of done (w41/006): a tag deploy, a push of a new image
// to that tag, and a rollback to the first deploy run the first image's
// digest. The rollback row names the tag and reports that digest as its
// image.sha, on REST, GraphQL and MCP alike (one view).
func TestRollbackOfATagRunsTheFirstImageAfterThePushMovedTheTag(t *testing.T) {
	ctx := context.Background()
	const tag = "docker.io/acme/web:v1"
	registry := tagRegistry{"v1": digestA, "v2": digestB}
	ds := newFakeStore()
	first, _ := ds.CreateDeploy(ctx, "srv-1", "create", tag, 1, store.CommitInfo{}, "")
	resolved, sha := registry.pull(tag)
	goLive(t, ds, first.ID, resolved, sha)
	next, _ := ds.CreateDeploy(ctx, "srv-1", "api", "docker.io/acme/web:v2", 2, store.CommitInfo{}, "")
	resolved, sha = registry.pull("docker.io/acme/web:v2")
	goLive(t, ds, next.ID, resolved, sha)

	const digestC = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	registry["v1"] = digestC // a new image pushed to :v1

	app := sampleApp("web", "srv-1")
	app.Generation = 2
	app.Spec.Image = "docker.io/acme/web:v2"
	svc, _ := newService(ds, app)
	recordLiveReleases(t, svc)
	rolled, err := svc.Rollback(ctx, "web", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	selected := getApp(t, svc.Client, "web").Spec.ReleaseConfig
	if selected == nil {
		t.Fatal("rollback selected no release")
	}
	resolved, sha = registry.pull(selected.Image)
	if sha != digestA {
		t.Fatalf("rollback pulls %q (digest %q), want the first deploy's %s", selected.Image, sha, digestA)
	}
	goLive(t, ds, rolled.ID, resolved, sha)
	got, err := svc.Get(ctx, "web", rolled.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Image != tag || got.ImageSHA != digestA {
		t.Fatalf("rollback deploy image = %q sha %q, want %q at %s", got.Image, got.ImageSHA, tag, digestA)
	}

	// Restart reruns exactly what the rollback ran.
	app = getApp(t, svc.Client, "web")
	app.Generation = 3
	if err := svc.Client.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	restarted, err := svc.Restart(ctx, "web")
	if err != nil {
		t.Fatal(err)
	}
	selected = getApp(t, svc.Client, "web").Spec.ReleaseConfig
	if want := "docker.io/acme/web@" + digestA; selected == nil || selected.Image != want || restarted.Image != want {
		t.Fatalf("restart selection = %+v, deploy %q; want the digest the rollback ran", selected, restarted.Image)
	}
}

// A rollback that waits behind a deploy in flight (w4/652) names the tag while
// it waits, and runs the target's digest once it opens.
func TestWaitingRollbackOfATagRunsTheDigestWhenItOpens(t *testing.T) {
	ctx := context.Background()
	const (
		tag    = "docker.io/acme/web:v1"
		pinned = "docker.io/acme/web@" + digestA
	)
	ds := newDeferringStore()
	first, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerCreate, tag, 1, store.CommitInfo{}, "")
	goLive(t, ds.fakeStore, first.ID, pinned, digestA)
	flight, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerAPI, "docker.io/acme/web:v2", 2, store.CommitInfo{}, "")
	ds.set(flight.ID, func(d *store.Deploy) { d.ID, d.Status = "dep-flight", store.DeployUpdateInProgress })
	app := sampleApp("web", "srv-1")
	app.Spec.Image = "docker.io/acme/web:v2"
	app.Generation = 2
	app.Status.ReleaseGeneration = 2
	svc := &Service{Base: &core.Base{Client: generationBumpingClient(app), Namespace: "default", Clock: fixedNow}, Store: ds}

	recordLiveReleases(t, svc)
	d, err := svc.Rollback(ctx, "web", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row := rowOf(t, ds, d.ID); d.Status != store.DeployQueued || d.Image != tag || row.ResolvedImage != pinned {
		t.Fatalf("waiting rollback = %+v (resolved %q), want queued naming %s and running %s", d, row.ResolvedImage, tag, pinned)
	}
	settle(t, ds, svc, "dep-flight")
	if selected := getApp(t, svc.Client, "web").Spec.ReleaseConfig; selected == nil || selected.Image != pinned {
		t.Fatalf("selection = %+v, want %s", selected, pinned)
	}
	if row := rowOf(t, ds, d.ID); row.Status != store.DeployCreated || row.Image != tag || row.ResolvedImage != pinned {
		t.Fatalf("opened rollback row = %+v, want it naming %s and running %s", row, tag, pinned)
	}
}
