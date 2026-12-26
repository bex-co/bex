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
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func sampleBuildSource(id, repo string) *appv1alpha1.App {
	a := sampleApp(id, id)
	a.Spec.Type = appv1alpha1.TypeBuildSource
	if repo != "" {
		a.Spec.Image = ""
		a.Spec.Repo = repo
		a.Spec.Runtime = "node"
	}
	return a
}

func TestTriggerBuildDeploysTheCarrierAndReportsABuild(t *testing.T) {
	ds := newFakeStore()
	ds.mintIDs = true
	svc, _ := newService(ds, sampleBuildSource("bds-git", "https://github.com/acme/web"))
	ctx := context.Background()

	b, err := svc.TriggerBuild(ctx, "bds-git", BuildRequest{})
	if err != nil {
		t.Fatalf("TriggerBuild: %v", err)
	}
	rows := ds.byApp["bds-git"]
	if len(rows) != 1 {
		t.Fatalf("carrier deploy rows = %d, want 1", len(rows))
	}
	if b.ID != store.DeployBuildID(rows[0].ID) || b.BuildSourceID != "bds-git" || b.BuildRun == nil || b.BuildRun.ID != rows[0].ID || b.BuildRun.Status != "created" || b.BuildRun.Runtime != "node" || b.Image != nil {
		t.Fatalf("build = %+v (run %+v), want the derived id of %s, created, node", b, b.BuildRun, rows[0].ID)
	}

	list, err := svc.ListBuilds(ctx, "bds-git", "", core.DefaultPageLimit)
	if err != nil || len(list) != 1 || list[0].ID != b.ID {
		t.Fatalf("ListBuilds = %+v, %v; want [%s]", list, err, b.ID)
	}
	got, err := svc.GetBuild(ctx, "bds-git", b.ID)
	if err != nil || got.ID != b.ID {
		t.Fatalf("GetBuild = %+v, %v", got, err)
	}
}

// ADR097: a build source owns its linked env groups and reads them at build
// time. A link is staged on the carrier until its next build (w2/m254), and
// that build's release carries it: the group's Secret lands in the carrier's
// spec and the staged annotation clears (w9/m180 production check).
func TestTriggerBuildShipsAStagedGroupLink(t *testing.T) {
	ds := newFakeStore()
	ds.mintIDs = true
	carrier := sampleBuildSource("bds-git", "https://github.com/acme/web")
	rollout.StageGroupLink(carrier, "evg-shared-env", "evg-shared-files", true)
	svc, cl := newService(ds, carrier)
	ctx := context.Background()

	if _, err := svc.TriggerBuild(ctx, "bds-git", BuildRequest{}); err != nil {
		t.Fatalf("TriggerBuild: %v", err)
	}
	var got appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(carrier), &got); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got.Spec.EnvFromSecrets, "evg-shared-env") {
		t.Fatalf("carrier envFrom = %v, want the staged group's Secret in the build's release", got.Spec.EnvFromSecrets)
	}
	if got.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != "" {
		t.Fatalf("staged links still pending after the build: %q", got.Annotations[appv1alpha1.AnnotationPendingGroupLinks])
	}
}

func TestBuildRoutesRefuseServicesAndImageSources(t *testing.T) {
	ds := newFakeStore()
	ds.mintIDs = true
	svc, _ := newService(ds, sampleApp("web", "srv-1"), sampleBuildSource("bds-img", ""))
	ctx := context.Background()

	if _, err := svc.TriggerBuild(ctx, "web", BuildRequest{}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("TriggerBuild on a service: want ErrNotFound, got %v", err)
	}
	if _, err := svc.ListBuilds(ctx, "web", "", 20); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("ListBuilds on a service: want ErrNotFound, got %v", err)
	}
	if _, err := svc.TriggerBuild(ctx, "bds-img", BuildRequest{}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("TriggerBuild on an image source: want ErrBadRequest, got %v", err)
	}
	if len(ds.byApp["srv-1"])+len(ds.byApp["bds-img"]) != 0 {
		t.Errorf("a refused build wrote deploy rows: %+v", ds.byApp)
	}
}

func TestGetBuildRefusesIdsThatAreNotItsBuilds(t *testing.T) {
	ds := newFakeStore()
	ds.mintIDs = true
	svc, _ := newService(ds, sampleBuildSource("bds-git", "https://github.com/acme/web"), sampleBuildSource("bds-two", "https://github.com/acme/api"))
	ctx := context.Background()
	other, err := svc.TriggerBuild(ctx, "bds-two", BuildRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{other.ID, other.BuildRun.ID, "bld-nope", ""} {
		if _, err := svc.GetBuild(ctx, "bds-git", id); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("GetBuild(bds-git, %q): want ErrNotFound, got %v", id, err)
		}
	}
}

func TestImageRefIsTheTagOrDigest(t *testing.T) {
	for image, want := range map[string]string{
		"nginx:1.27":                      "1.27",
		"registry.local:5000/acme/web:v2": "v2",
		"registry.local:5000/acme/web":    "",
		"ghcr.io/acme/web@sha256:abc":     "sha256:abc",
		"ghcr.io/acme/web:v1@sha256:abc":  "sha256:abc",
	} {
		if got := imageRef(image); got != want {
			t.Errorf("imageRef(%q) = %q, want %q", image, got, want)
		}
	}
}

// The build verbs authorize through an unexported helper, so the audit
// record names the verb itself, never the helper.
func TestBuildVerbsAuditUnderTheirOwnNames(t *testing.T) {
	ds := newFakeStore()
	ds.mintIDs = true
	svc, _ := newService(ds, sampleBuildSource("bds-git", "https://github.com/acme/web"))
	sink := &deployHookAuditSink{}
	svc.Audit = sink
	if _, err := svc.TriggerBuild(context.Background(), "bds-git", BuildRequest{}); err != nil {
		t.Fatal(err)
	}
	if len(sink.events) == 0 || sink.events[0].Verb != "deploys.TriggerBuild" {
		t.Fatalf("audit events = %+v, want the first named deploys.TriggerBuild", sink.events)
	}
}

func builtCarrier(id, image string) *appv1alpha1.App {
	a := sampleBuildSource(id, "https://github.com/acme/web")
	a.Status.Image, a.Status.ActiveRevision = image, "r1"
	return a
}

func linkedService(name, storeID, carrier, image string, autoDeploy bool) *appv1alpha1.App {
	a := sampleApp(name, storeID)
	a.Spec.Image = ""
	a.Spec.AutoDeploy = autoDeploy
	a.Spec.BuildSource = &appv1alpha1.BuildSourceLink{Name: carrier, Image: image}
	return a
}

// A deploy of a linked service ships the source's current build, recorded in
// the row the projector owns and on the CR together.
func TestTriggerOfALinkedServiceSelectsTheCurrentBuild(t *testing.T) {
	ds := newFakeStore()
	svc, cl := newService(ds, builtCarrier("bds-1", "zot/src@sha256:new"), linkedService("web", "srv-1", "bds-1", "zot/src@sha256:old", false))
	if _, err := svc.Trigger(context.Background(), "web", TriggerParams{}); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.BuildSource; got == nil || got.Image != "zot/src@sha256:new" {
		t.Errorf("spec.buildSource = %+v, want the current build", got)
	}
	if ds.builds["srv-1"] != "zot/src@sha256:new" || len(ds.byApp["srv-1"]) != 1 {
		t.Errorf("row build = %q, deploys = %d; want the current build and one deploy", ds.builds["srv-1"], len(ds.byApp["srv-1"]))
	}
}

// A deploy of a linked service whose source has not built yet is refused
// rather than opening a deploy that can never finish; a restart keeps the
// build the service is serving.
func TestLinkedTriggerRefusesAnUnbuiltSourceAndRestartKeepsTheBuild(t *testing.T) {
	ds := newFakeStore()
	svc, cl := newService(ds, sampleBuildSource("bds-new", "https://github.com/acme/web"), builtCarrier("bds-1", "zot/src@sha256:new"),
		linkedService("waiting", "srv-1", "bds-new", "", false),
		linkedService("web", "srv-2", "bds-1", "zot/src@sha256:old", false))
	ctx := context.Background()
	if _, err := svc.Trigger(ctx, "waiting", TriggerParams{}); !errors.Is(err, core.ErrConflict) {
		t.Errorf("deploy from an unbuilt source: want ErrConflict, got %v", err)
	}
	if _, err := svc.triggerFetched(ctx, "web", getApp(t, cl, "web"), TriggerParams{restart: true}, store.TriggerRestart); err != nil {
		t.Fatalf("restart: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.BuildSource.Image; got != "zot/src@sha256:old" || ds.builds["srv-2"] != "" {
		t.Errorf("restart moved the build to %q (row %q); it re-runs the serving build", got, ds.builds["srv-2"])
	}
}

// A succeeded build deploys each linked auto-deploy service once, completes
// the first deploy of a service waiting on the source, and leaves
// auto-deploy-off, suspended, already-current and other sources' services
// alone.
func TestBuildSucceededDeploysLinkedAutoDeployServices(t *testing.T) {
	const tenant, built = "tea-a", "zot/src@sha256:new"
	cr := func(name string) string { return store.CRName(tenant, name) }
	ds := newFakeStore()
	suspended := linkedService(cr("paused"), "srv-4", "bds-1", "zot/src@sha256:old", true)
	suspended.Spec.Suspended = true
	ds.links = []store.App{
		{ID: "srv-1", TenantID: tenant, Name: "web", BuildSourceID: "bds-1", BuildSourceImage: "zot/src@sha256:old"},
		{ID: "srv-2", TenantID: tenant, Name: "manual", BuildSourceID: "bds-1", BuildSourceImage: "zot/src@sha256:old"},
		{ID: "srv-3", TenantID: tenant, Name: "other", BuildSourceID: "bds-2", BuildSourceImage: "zot/b@sha256:old"},
		{ID: "srv-4", TenantID: tenant, Name: "paused", BuildSourceID: "bds-1", BuildSourceImage: "zot/src@sha256:old"},
		{ID: "srv-5", TenantID: tenant, Name: "current", BuildSourceID: "bds-1", BuildSourceImage: built},
		{ID: "srv-6", TenantID: tenant, Name: "first", BuildSourceID: "bds-1"},
	}
	svc, cl := newService(ds, builtCarrier("bds-1", built), builtCarrier("bds-2", "zot/b@sha256:x"),
		linkedService(cr("web"), "srv-1", "bds-1", "zot/src@sha256:old", true),
		linkedService(cr("manual"), "srv-2", "bds-1", "zot/src@sha256:old", false),
		linkedService(cr("other"), "srv-3", "bds-2", "zot/b@sha256:old", true),
		suspended,
		linkedService(cr("current"), "srv-5", "bds-1", built, true),
		linkedService(cr("first"), "srv-6", "bds-1", "", false))

	ds.mintIDs = true
	built1, err := ds.CreateDeploy(context.Background(), "bds-1", store.TriggerAPI, "", 1, store.CommitInfo{Hash: "abc1234", Message: "ship the monorepo"}, "")
	if err != nil {
		t.Fatal(err)
	}
	carrierDeploy := built1.ID
	svc.BuildSucceeded(context.Background(), store.BuiltSource{TenantID: tenant, CarrierID: "bds-1", DeployID: carrierDeploy, Commit: built1.CommitInfo(), Namespace: "default", Carrier: "bds-1", Image: built})

	for _, id := range []string{"srv-1", "srv-6"} {
		if n := len(ds.byApp[id]); n != 1 || ds.byApp[id][0].Trigger != store.TriggerNewCommit {
			t.Fatalf("%s deploys = %+v, want one new_commit deploy", id, ds.byApp[id])
		}
		if ds.builds[id] != built || ds.byApp[id][0].BuildID != store.DeployBuildID(carrierDeploy) {
			t.Errorf("%s row build = %q, deploy buildId %q; want %s from %s", id, ds.builds[id], ds.byApp[id][0].BuildID, built, store.DeployBuildID(carrierDeploy))
		}
		// w2/m262 t005: the deploy reports the build's commit, as Render's does.
		if d := ds.byApp[id][0]; d.Commit != "abc1234" || d.CommitMessage != "ship the monorepo" {
			t.Errorf("%s fan-out deploy commit = %q %q, want the build's", id, d.Commit, d.CommitMessage)
		}
	}
	if got := getApp(t, cl, cr("web")).Spec.BuildSource.Image; got != built {
		t.Errorf("web build = %q, want the new build", got)
	}
	for _, id := range []string{"srv-2", "srv-3", "srv-4", "srv-5"} {
		if len(ds.byApp[id]) != 0 {
			t.Errorf("%s was deployed: %+v", id, ds.byApp[id])
		}
	}
}

func codeOf(err error) string {
	var coded *core.CodedError
	if errors.As(err, &coded) {
		return coded.Code
	}
	return ""
}

// A deploy of a linked service records the build it ships (Render's
// deploy.buildId); buildId deploys an older succeeded build, and refuses an
// unknown or unsucceeded one with Render's codes.
func TestLinkedDeploysCarryAndAcceptABuildID(t *testing.T) {
	ds := newFakeStore()
	ds.mintIDs = true
	ctx := context.Background()
	old, _ := ds.CreateDeploy(ctx, "bds-1", store.TriggerAPI, "", 1, store.CommitInfo{}, "")
	failed, _ := ds.CreateDeploy(ctx, "bds-1", store.TriggerAPI, "", 2, store.CommitInfo{}, "")
	live, _ := ds.CreateDeploy(ctx, "bds-1", store.TriggerAPI, "", 3, store.CommitInfo{}, "")
	for i, row := range ds.byApp["bds-1"] {
		switch row.ID {
		case old.ID:
			row.Status, row.ResolvedImage = store.DeployDeactivated, "zot/src@sha256:old"
		case failed.ID:
			row.Status = store.DeployBuildFailed
		case live.ID:
			row.Status, row.ResolvedImage = store.DeployLive, "zot/src@sha256:new"
		}
		ds.byApp["bds-1"][i] = row
	}
	svc, cl := newService(ds, builtCarrier("bds-1", "zot/src@sha256:new"), linkedService("web", "srv-1", "bds-1", "", false), sampleApp("api", "srv-2"))

	d, err := svc.Trigger(ctx, "web", TriggerParams{})
	if err != nil || d.BuildID != store.DeployBuildID(live.ID) || ds.byApp["srv-1"][0].BuildID != store.DeployBuildID(live.ID) {
		t.Fatalf("deploy = %+v, %v; want buildId %s on the view and the row", d, err, store.DeployBuildID(live.ID))
	}
	d, err = svc.Trigger(ctx, "web", TriggerParams{BuildID: store.DeployBuildID(old.ID)})
	if err != nil || d.BuildID != store.DeployBuildID(old.ID) || getApp(t, cl, "web").Spec.BuildSource.Image != "zot/src@sha256:old" {
		t.Fatalf("deploy of the older build = %+v, %v (image %s)", d, err, getApp(t, cl, "web").Spec.BuildSource.Image)
	}

	for _, tc := range []struct {
		name, service string
		p             TriggerParams
		code          string
		sentinel      error
	}{
		{"unknown build", "web", TriggerParams{BuildID: store.DeployBuildID(ids.New(ids.Deploy))}, buildNotFoundCode, core.ErrNotFound},
		{"not a build id", "web", TriggerParams{BuildID: old.ID}, buildNotFoundCode, core.ErrNotFound},
		{"failed build", "web", TriggerParams{BuildID: store.DeployBuildID(failed.ID)}, buildNotSucceededCode, core.ErrConflict},
		{"with commitId", "web", TriggerParams{BuildID: store.DeployBuildID(old.ID), CommitID: "abc"}, "", core.ErrBadRequest},
		{"with deployMode", "web", TriggerParams{BuildID: store.DeployBuildID(old.ID), DeployMode: "build_and_deploy"}, "", core.ErrBadRequest},
		{"unlinked service", "api", TriggerParams{BuildID: store.DeployBuildID(old.ID)}, "", core.ErrBadRequest},
	} {
		_, err := svc.Trigger(ctx, tc.service, tc.p)
		if !errors.Is(err, tc.sentinel) || codeOf(err) != tc.code {
			t.Errorf("%s: err = %v (code %q), want %v with code %q", tc.name, err, codeOf(err), tc.sentinel, tc.code)
		}
	}
	if n := len(ds.byApp["srv-1"]); n != 2 {
		t.Errorf("web deploys = %d, want 2 (refusals open none)", n)
	}
}

// w34-routine/616: an image source's saved image is its current build before
// the operator has recorded it, so a deploy right after an edit ships the new
// image under its own build id, never the image before or its id. An older
// image stays deployable by its id while the source keeps its repository.
func TestLinkedDeployShipsTheImageItsSourceWasLastSavedWith(t *testing.T) {
	const before, saved = "docker.io/acme/web:v1", "docker.io/acme/web:v2"
	ctx := context.Background()
	ds := newFakeStore()
	ds.mintIDs = true
	source := builtCarrier("bds-1", before)
	source.Spec.Repo, source.Spec.Image = "", saved
	first, _ := ds.CreateDeploy(ctx, "bds-1", store.TriggerCreate, before, 1, store.CommitInfo{}, "")
	elsewhere, _ := ds.CreateDeploy(ctx, "bds-1", store.TriggerAPI, "ghcr.io/acme/web:v1", 2, store.CommitInfo{}, "")
	for i, row := range ds.byApp["bds-1"] {
		row.Status, row.ResolvedImage = store.DeployDeactivated, row.Image
		ds.byApp["bds-1"][i] = row
	}
	svc, cl := newService(ds, source, linkedService("web", "srv-1", "bds-1", before, false))
	deploy := func(p TriggerParams, image, buildID string) {
		t.Helper()
		d, err := svc.Trigger(ctx, "web", p)
		if err != nil {
			t.Fatalf("Trigger %+v: %v", p, err)
		}
		if got := getApp(t, cl, "web").Spec.BuildSource.Image; got != image || ds.builds["srv-1"] != image || d.BuildID != buildID {
			t.Fatalf("deploy %+v ships %s (row %s) as build %q, want %s as %q", p, got, ds.builds["srv-1"], d.BuildID, image, buildID)
		}
	}

	// No row recorded the image yet: it ships without an id, not as another's.
	deploy(TriggerParams{}, saved, "")
	recorded, _ := ds.CreateDeploy(ctx, "bds-1", store.TriggerAPI, saved, 3, store.CommitInfo{}, "")
	deploy(TriggerParams{}, saved, store.DeployBuildID(recorded.ID))
	deploy(TriggerParams{BuildID: store.DeployBuildID(first.ID)}, before, store.DeployBuildID(first.ID))

	if _, err := svc.Trigger(ctx, "web", TriggerParams{BuildID: store.DeployBuildID(elsewhere.ID)}); codeOf(err) != buildNotSucceededCode {
		t.Fatalf("deploy of an image in another repository = %v, want %s", err, buildNotSucceededCode)
	}
}

// recordsLater is a store that records an image source's edit, as the build
// of image at generation 2, only on the third read of the source's builds;
// never when image is "".
type recordsLater struct {
	*fakeStore
	image string
	reads int
}

func (s *recordsLater) ListDeploys(ctx context.Context, appID string, filter store.DeployFilter) ([]store.Deploy, error) {
	if appID == "bds-1" {
		if s.reads++; s.reads == 3 && s.image != "" {
			if _, err := s.CreateDeploy(ctx, appID, store.TriggerAPI, s.image, 2, store.CommitInfo{}, ""); err != nil {
				return nil, err
			}
		}
	}
	return s.fakeStore.ListDeploys(ctx, appID, filter)
}

// w34-routine/639: a deploy that reads an image source between an edit's save
// and its record waits for the record, so it names the build it ships. An edit
// that is never recorded holds it only so long.
func TestLinkedDeployNamesTheBuildOfAnEditBeingRecorded(t *testing.T) {
	const before, saved = "docker.io/acme/web:v1", "docker.io/acme/web:v2"
	for name, recorded := range map[string]string{"recorded": saved, "never recorded": ""} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := context.Background()
				ds := &recordsLater{fakeStore: newFakeStore(), image: recorded}
				ds.mintIDs = true
				if _, err := ds.CreateDeploy(ctx, "bds-1", store.TriggerCreate, before, 1, store.CommitInfo{}, ""); err != nil {
					t.Fatal(err)
				}
				source := builtCarrier("bds-1", before)
				source.Spec.Repo, source.Spec.Image = "", saved
				resourcemeta.StampRelease(source, 2, time.Now())
				svc, _ := newService(ds.fakeStore, source, linkedService("web", "srv-1", "bds-1", before, false))
				svc.Store = ds

				start := time.Now()
				d, err := svc.Trigger(ctx, "web", TriggerParams{})
				if err != nil {
					t.Fatal(err)
				}
				want := ""
				if recorded != "" {
					want = store.DeployBuildID(ds.byApp["bds-1"][0].ID)
				}
				if waited := time.Since(start); d.BuildID != want || waited > imageBuildRecordWait+imageBuildRecordPoll {
					t.Fatalf("the deploy names build %q after %s, want %q within %s", d.BuildID, waited, want, imageBuildRecordWait)
				}
			})
		})
	}
}

// A buildId that names a succeeded build whose image the registry no longer
// holds is refused at once, like a rollback to an unstored build (w8/m156):
// the deploy would otherwise be accepted and fail at the pull minutes later,
// mid-rollout. A succeeded build that is still stored still deploys.
func TestTriggerBuildIDRefusesABuildThatIsNoLongerStored(t *testing.T) {
	ds := newFakeStore()
	ds.mintIDs = true
	ctx := context.Background()
	old, _ := ds.CreateDeploy(ctx, "bds-1", store.TriggerAPI, "", 1, store.CommitInfo{}, "")
	prev, _ := ds.CreateDeploy(ctx, "bds-1", store.TriggerAPI, "", 2, store.CommitInfo{}, "")
	live, _ := ds.CreateDeploy(ctx, "bds-1", store.TriggerAPI, "", 3, store.CommitInfo{}, "")
	for i, row := range ds.byApp["bds-1"] {
		switch row.ID {
		case old.ID:
			row.Status, row.ResolvedImage = store.DeployDeactivated, clusterRepo+":gen-1@"+digestOld
		case prev.ID:
			row.Status, row.ResolvedImage = store.DeployDeactivated, clusterRepo+":gen-2@"+digestPrev
		case live.ID:
			row.Status, row.ResolvedImage = store.DeployLive, clusterRepo+":gen-3@"+digestLive
		}
		ds.byApp["bds-1"][i] = row
	}
	carrier := builtCarrier("bds-1", clusterRepo+":gen-3@"+digestLive)
	carrier.Status.ImageDigest = &appv1alpha1.ImageDigestStatus{Generation: 3, Digest: digestLive}
	carrier.Status.StoredImages = &appv1alpha1.StoredImagesStatus{Generation: 3, Digests: []string{digestPrev, digestLive}}
	svc, _ := newService(ds, carrier, linkedService("web", "srv-1", "bds-1", "", false))

	// A succeeded build the registry still holds still deploys.
	if _, err := svc.Trigger(ctx, "web", TriggerParams{BuildID: store.DeployBuildID(prev.ID)}); err != nil {
		t.Fatalf("deploy of a stored build: %v", err)
	}

	before, _ := ds.ListDeploys(ctx, "srv-1", store.DeployFilter{Limit: 50})
	_, err := svc.Trigger(ctx, "web", TriggerParams{BuildID: store.DeployBuildID(old.ID)})
	if !errors.Is(err, core.ErrConflict) || codeOf(err) != buildNotSucceededCode {
		t.Fatalf("deploy of a pruned build = %v (code %q), want a build_not_succeeded conflict", err, codeOf(err))
	}
	// It names the build and what to do, without the registry's
	// cluster-internal host.
	for _, want := range []string{store.DeployBuildID(old.ID), "no longer stored", "trigger a new build"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q does not say %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "zot.bex-registry.svc") {
		t.Errorf("refusal prints the registry's cluster-internal host: %q", err)
	}
	if after, _ := ds.ListDeploys(ctx, "srv-1", store.DeployFilter{Limit: 50}); len(after) != len(before) {
		t.Fatalf("the refused deploy added a deploy row: %d, was %d", len(after), len(before))
	}
}

// A build built for another runtime than the carrier's current one is not a
// succeeded build a linked service may ship, exactly as the rollback verb
// refuses it (restoreRefusal, w41/m5) — even while the registry still holds it.
func TestABuildBuiltForAnotherRuntimeCannotBeChosen(t *testing.T) {
	ds := newFakeStore()
	ds.mintIDs = true
	ctx := context.Background()
	nodeCtx := store.WithDeployRuntime(ctx, "node")
	node, err := ds.CreateDeploy(nodeCtx, "bds-1", store.TriggerAPI, "", 1, store.CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if won, err := ds.CloseDeploy(ctx, node.ID, store.DeployLive, clusterRepo+":gen-1@"+digestOld); err != nil || !won {
		t.Fatalf("close node build live: won=%v err=%v", won, err)
	}
	dockerCtx := store.WithDeployRuntime(ctx, "docker")
	live, err := ds.CreateDeploy(dockerCtx, "bds-1", store.TriggerAPI, "", 2, store.CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if won, err := ds.CloseDeploy(ctx, live.ID, store.DeployLive, clusterRepo+":gen-2@"+digestLive); err != nil || !won {
		t.Fatalf("close docker build live: won=%v err=%v", won, err)
	}
	carrier := builtCarrier("bds-1", clusterRepo+":gen-2@"+digestLive)
	carrier.Spec.Runtime = "docker"
	carrier.Status.ImageDigest = &appv1alpha1.ImageDigestStatus{Generation: 2, Digest: digestLive}
	svc, _ := newService(ds, carrier, linkedService("web", "srv-1", "bds-1", "", false))

	before, _ := ds.ListDeploys(ctx, "srv-1", store.DeployFilter{Limit: 50})
	_, err = svc.Trigger(ctx, "web", TriggerParams{BuildID: store.DeployBuildID(node.ID)})
	if !errors.Is(err, core.ErrConflict) || codeOf(err) != buildNotSucceededCode {
		t.Fatalf("deploy of another runtime's build = %v (code %q), want a build_not_succeeded conflict", err, codeOf(err))
	}
	for _, want := range []string{store.DeployBuildID(node.ID), "built for Node", "runtime is now Docker"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q does not say %q", err, want)
		}
	}
	if after, _ := ds.ListDeploys(ctx, "srv-1", store.DeployFilter{Limit: 50}); len(after) != len(before) {
		t.Fatalf("the refused deploy added a deploy row: %d, was %d", len(after), len(before))
	}
}

// A rollback to a deploy that shipped a build reports that build too.
func TestRollbackCarriesTheRestoredBuildID(t *testing.T) {
	ds := newFakeStore()
	ctx := context.Background()
	first, _ := ds.CreateDeploy(ctx, "srv-1", "create", "web:v1", 1, store.CommitInfo{}, "")
	if won, err := ds.CloseDeploy(ctx, first.ID, store.DeployLive, "web:v1"); err != nil || !won {
		t.Fatalf("close first live: won=%v err=%v", won, err)
	}
	buildID := store.DeployBuildID(ids.New(ids.Deploy))
	ds.byApp["srv-1"][0].BuildID = buildID
	bad, _ := ds.CreateDeploy(ctx, "srv-1", "api", "web:bad", 2, store.CommitInfo{}, "")
	if won, err := ds.CloseDeploy(ctx, bad.ID, store.DeployUpdateFailed, ""); err != nil || !won {
		t.Fatalf("close bad failed: won=%v err=%v", won, err)
	}
	app := sampleApp("web", "srv-1")
	app.Spec.Image = "web:bad"
	svc, _ := newService(ds, app)

	recordLiveReleases(t, svc)
	rolled, err := svc.Rollback(ctx, "web", first.ID)
	if err != nil || rolled.BuildID != buildID || ds.byApp["srv-1"][0].BuildID != buildID {
		t.Fatalf("rollback = %+v, %v; want buildId %s on the view and the row", rolled, err, buildID)
	}
}

// GraphQL triggerBuild/builds/build and the MCP build tools reach the same
// verbs as REST.
func TestBuildGraphQLAndMCP(t *testing.T) {
	ds := newFakeStore()
	ds.mintIDs = true
	svc, _ := newService(ds, sampleBuildSource("bds-git", "https://github.com/acme/web"))
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `mutation { triggerBuild(buildSourceId:"bds-git") { id buildSourceId buildRun { id status runtime } image { imageUrl } } }`})
	if res.HasErrors() {
		t.Fatal(res.Errors)
	}
	built := res.Data.(map[string]any)["triggerBuild"].(map[string]any)
	run, _ := built["buildRun"].(map[string]any)
	if built["buildSourceId"] != "bds-git" || run["status"] != store.BuildRunCreated || run["runtime"] != "node" || built["image"] != nil {
		t.Fatalf("triggerBuild = %+v", built)
	}
	id := built["id"].(string)
	res = graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ builds(buildSourceId:"bds-git") { id cursor } build(buildSourceId:"bds-git", id:"` + id + `") { id } }`})
	if res.HasErrors() {
		t.Fatal(res.Errors)
	}
	data := res.Data.(map[string]any)
	builds, _ := data["builds"].([]any)
	if len(builds) != 1 || builds[0].(map[string]any)["cursor"] != run["id"] || data["build"].(map[string]any)["id"] != id {
		t.Fatalf("builds = %+v, build = %+v", builds, data["build"])
	}

	session := newMCPSession(t, svc)
	got, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_build_source_builds", Arguments: map[string]any{"buildSourceId": "bds-git"}})
	if err != nil || got.IsError {
		t.Fatalf("list_build_source_builds = %+v, %v", got, err)
	}
	encoded, _ := json.Marshal(got.StructuredContent)
	if !strings.Contains(string(encoded), id) {
		t.Fatalf("list_build_source_builds = %s, want %s", encoded, id)
	}
	got, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "trigger_build_source_build", Arguments: map[string]any{"buildSourceId": "web"}})
	if err != nil || !got.IsError {
		t.Fatalf("trigger_build_source_build on a non-source = %+v, %v; want a tool error", got, err)
	}
}

// w4/472: Render's buildRun carries commitUrl next to commitId.
func TestBuildViewCarriesTheCommitURL(t *testing.T) {
	carrier := sampleBuildSource("bds-git", "https://github.com/acme/web.git")
	got := buildView(carrier, "bds-git", DeployView{ID: "dep-1", CommitID: "abc123"})
	if got.BuildRun == nil || got.BuildRun.CommitURL != "https://github.com/acme/web/commit/abc123" {
		t.Fatalf("buildRun = %+v, want commitUrl https://github.com/acme/web/commit/abc123", got.BuildRun)
	}
	none := buildView(carrier, "bds-git", DeployView{ID: "dep-2"})
	if none.BuildRun.CommitURL != "" {
		t.Fatalf("a build with no commit has commitUrl %q", none.BuildRun.CommitURL)
	}
	image := buildView(sampleBuildSource("bds-img", ""), "bds-img", DeployView{ID: "dep-3", Image: "docker.io/library/nginx:1"})
	if image.BuildRun != nil || image.Image == nil {
		t.Fatalf("an image-source build must render image and no buildRun: %+v", image)
	}
}

// w9/m180: two fan-outs of one build (a resync overlapping a slow first run
// whose lease expired) race for the same services. The build is selected
// under each service's trigger lock, so between them every linked auto-deploy
// service gets exactly one deploy.
func TestConcurrentFanoutsOfOneBuildDeployEachServiceOnce(t *testing.T) {
	const tenant, built = "tea-a", "zot/src@sha256:new"
	cr := func(name string) string { return store.CRName(tenant, name) }
	ds := newFakeStore()
	ds.links = []store.App{
		{ID: "srv-1", TenantID: tenant, Name: "web", BuildSourceID: "bds-1", BuildSourceImage: "zot/src@sha256:old"},
		{ID: "srv-2", TenantID: tenant, Name: "api", BuildSourceID: "bds-1", BuildSourceImage: "zot/src@sha256:old"},
	}
	svc, _ := newService(ds, builtCarrier("bds-1", built),
		linkedService(cr("web"), "srv-1", "bds-1", "zot/src@sha256:old", true),
		linkedService(cr("api"), "srv-2", "bds-1", "zot/src@sha256:old", true))
	b := store.BuiltSource{TenantID: tenant, CarrierID: "bds-1", DeployID: "dep-carrier", Namespace: "default", Carrier: "bds-1", Image: built}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- svc.BuildSucceeded(context.Background(), b)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("fan-out: %v", err)
		}
	}
	for _, id := range []string{"srv-1", "srv-2"} {
		if n := len(ds.byApp[id]); n != 1 {
			t.Errorf("%s got %d deploys from two fan-outs of one build, want 1", id, n)
		}
	}
}

// w9/m180: a refusal a retry would meet again completes the fan-out instead
// of failing it (which the reconciler would re-run every lease period): a
// linked service whose CR is gone, and a workspace under billing enforcement.
func TestFanoutCompletesPastPermanentRefusals(t *testing.T) {
	const tenant, built = "tea-a", "zot/src@sha256:new"
	cr := func(name string) string { return store.CRName(tenant, name) }
	ds := newFakeStore()
	ds.links = []store.App{
		{ID: "srv-1", TenantID: tenant, Name: "web", BuildSourceID: "bds-1", BuildSourceImage: "zot/src@sha256:old"},
		{ID: "srv-9", TenantID: tenant, Name: "gone", BuildSourceID: "bds-1", BuildSourceImage: "zot/src@sha256:old"},
	}
	svc, _ := newService(ds, builtCarrier("bds-1", built), linkedService(cr("web"), "srv-1", "bds-1", "zot/src@sha256:old", true))
	b := store.BuiltSource{TenantID: tenant, CarrierID: "bds-1", DeployID: "dep-carrier", Namespace: "default", Carrier: "bds-1", Image: built}
	if err := svc.BuildSucceeded(context.Background(), b); err != nil {
		t.Fatalf("a missing linked service failed the fan-out: %v", err)
	}
	if len(ds.byApp["srv-1"]) != 1 {
		t.Fatalf("web deploys = %d, want 1 beside the missing service", len(ds.byApp["srv-1"]))
	}
	if !permanentFanoutError(core.NewBillingEnforcedError()) || permanentFanoutError(errors.New("connection reset")) {
		t.Fatal("billing enforcement must complete the fan-out and a transport error must retry it")
	}
}

// Render's trigger-build-source-build takes an optional clearCache (round 7,
// w3/m367): "clear" builds the carrier as a service deploy with clearCache
// does, the default keeps the cache, and anything else is a 400, on REST too.
func TestTriggerBuildHonorsClearCache(t *testing.T) {
	ds := newFakeStore()
	ds.mintIDs = true
	svc, cl := newService(ds, sampleBuildSource("bds-git", "https://github.com/acme/web"))
	ctx := context.Background()

	if _, err := svc.TriggerBuild(ctx, "bds-git", BuildRequest{ClearCache: "clear"}); err != nil {
		t.Fatalf("TriggerBuild clear: %v", err)
	}
	if rows := ds.byApp["bds-git"]; len(rows) != 1 || !rows[0].ClearCache {
		t.Fatalf("carrier deploy rows = %+v, want one clearing the cache", rows)
	}
	var carrier appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "bds-git"}, &carrier); err != nil {
		t.Fatal(err)
	}
	if carrier.Annotations[appv1alpha1.AnnotationClearCacheReleaseGeneration] == "" {
		t.Errorf("carrier annotations = %v, want the release-scoped cache reset", carrier.Annotations)
	}
	kept, err := svc.TriggerBuild(ctx, "bds-git", BuildRequest{ClearCache: "do_not_clear"})
	if err != nil {
		t.Fatalf("TriggerBuild do_not_clear: %v", err)
	}
	for _, row := range ds.byApp["bds-git"] {
		if row.ID == kept.BuildRun.ID && row.ClearCache {
			t.Fatalf("do_not_clear build = %+v, want the cache kept", row)
		}
	}
	if _, err := svc.TriggerBuild(ctx, "bds-git", BuildRequest{ClearCache: "sometimes"}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("unknown clearCache = %v, want a bad request", err)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for body, want := range map[string]int{`{"clearCache":"clear"}`: http.StatusCreated, ``: http.StatusCreated, `{"clearCache":"maybe"}`: http.StatusBadRequest} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/build-sources/bds-git/builds", strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		mux.ServeHTTP(rr, req)
		if rr.Code != want {
			t.Errorf("REST trigger with %q = %d %s, want %d", body, rr.Code, rr.Body.String(), want)
		}
	}
}

// w36/m834 t001: a service linked to a build source rejects imageUrl and
// commitId across REST, GraphQL, MCP, and deploy hooks (its deploy_only is the
// deploy it already makes, w4/m991),
// sameImageRepository fails closed on an empty configured image, and Rollback
// and Restart still succeed.
func TestBuildSourceLinkedServiceRefusesInvalidTriggerParams(t *testing.T) {
	if err := sameImageRepository("", "traefik/whoami:v1.10"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("sameImageRepository(\"\", ...) = %v, want core.ErrBadRequest", err)
	}

	ctx := context.Background()
	ds := newFakeStore()
	ds.mintIDs = true
	bds := builtCarrier("bds-1", "docker.io/library/nginx:1.27")
	bds.Spec.Image = "docker.io/library/nginx:1.27"
	bds.Spec.Repo = ""
	web := linkedService("web", "srv-1", "bds-1", "docker.io/library/nginx:1.27", false)
	svc, cl := newService(ds, bds, web)
	svc.DeployHookLimiter = NewDeployHookRateLimiter(6000, 10)
	hookInfo, err := svc.GetDeployHook(ctx, "web")
	if err != nil {
		t.Fatal(err)
	}
	hookToken := deployHookTokenFromURL(t, hookInfo.URL)

	cases := []struct {
		name string
		args map[string]string
		want string
	}{
		{"imageUrl", map[string]string{"imageUrl": "traefik/whoami:v1.10"}, "use buildId instead"},
		{"commitId", map[string]string{"commitId": "deadbeef"}, "build the commit on the build source"},
	}
	for _, tc := range cases {
		for _, adapter := range []string{"REST", "GraphQL", "MCP"} {
			t.Run(tc.name+"/"+adapter, func(t *testing.T) {
				ok, msg := triggerVia(t, svc, adapter, tc.args)
				if ok || !strings.Contains(msg, tc.want) {
					t.Fatalf("%s/%s: ok=%v msg=%q, want refusal containing %q", tc.name, adapter, ok, msg, tc.want)
				}
			})
		}
	}

	hook := svc.DeployHookHandler()
	for _, tc := range []struct {
		name, query, want string
	}{
		{"imgURL", "imgURL=traefik/whoami:v1.10", "imgURL is not supported for services linked to a build source"},
		{"ref", "ref=deadbeef", "ref is not supported for services linked to a build source"},
	} {
		t.Run("hook/"+tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/deploy-hooks?key="+url.QueryEscape(hookToken)+"&"+tc.query, nil)
			hook.ServeHTTP(rr, req)
			if rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), tc.want) {
				t.Fatalf("hook %s = %d %s, want 400 containing %q", tc.name, rr.Code, rr.Body.String(), tc.want)
			}
		})
	}
	if len(ds.byApp["srv-1"]) != 0 {
		t.Fatalf("refused triggers opened %d deploys", len(ds.byApp["srv-1"]))
	}
	if got := getApp(t, cl, "web").Spec.ReleaseConfig; got != nil {
		t.Fatalf("refused triggers wrote ReleaseConfig %+v", got)
	}

	// Positive controls: Restart and Rollback still work on a build-source-linked service.
	live, err := ds.CreateDeploy(ctx, "srv-1", store.TriggerAPI, "docker.io/library/nginx:1.27", 1, store.CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if won, err := ds.CloseDeploy(ctx, live.ID, store.DeployLive, "docker.io/library/nginx@sha256:"+strings.Repeat("a", 64)); err != nil || !won {
		t.Fatalf("close live: won=%v err=%v", won, err)
	}
	if _, err := svc.Restart(ctx, "web"); err != nil {
		t.Fatalf("Restart on build-source-linked service failed: %v", err)
	}
	failed, err := ds.CreateDeploy(ctx, "srv-1", store.TriggerAPI, "docker.io/library/nginx:1.28", 3, store.CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if won, err := ds.CloseDeploy(ctx, failed.ID, store.DeployUpdateFailed, ""); err != nil || !won {
		t.Fatalf("close failed: won=%v err=%v", won, err)
	}
	recordLiveReleases(t, svc)
	if _, err := svc.Rollback(ctx, "web", live.ID); err != nil {
		t.Fatalf("Rollback on build-source-linked service failed: %v", err)
	}
}

// w36/m834 t003: a deferred TriggerBuild preserves deploy.serviceScope ("none",
// "custom", "autodeploy_only") across CreateDeferredDeploy, runDeferredDeploy,
// and BuildSucceeded: "none" triggers zero deploys, and "custom" /
// "autodeploy_only" promote only their planned awaiting_build rows without
// stranding them or triggering duplicate deploys.
func TestDeferredTriggerBuildPreservesBuildDeployScope(t *testing.T) {
	const tenant = "tea-defer"
	cr := func(name string) string { return store.CRName(tenant, name) }
	ctx := context.Background()

	newFixture := func() (*Service, deferringStore, string, string, string) {
		ds := newDeferringStore()
		ds.mintIDs = true
		bdsID := ids.New(ids.BuildSource)
		autoID := ids.New(ids.Service)
		manualID := ids.New(ids.Service)
		carrier := sampleBuildSource(bdsID, "https://github.com/acme/mono")
		auto := linkedService(cr("auto"), autoID, bdsID, "registry.local/mono:old", true)
		manual := linkedService(cr("manual"), manualID, bdsID, "registry.local/mono:old", false)
		ds.links = []store.App{
			{ID: autoID, TenantID: tenant, Name: "auto", BuildSourceID: bdsID, BuildSourceImage: "registry.local/mono:old"},
			{ID: manualID, TenantID: tenant, Name: "manual", BuildSourceID: bdsID, BuildSourceImage: "registry.local/mono:old"},
		}
		svc, _ := newService(ds, carrier, auto, manual)
		// Open an unadopted carrier build ahead so the next TriggerBuild takes CreateDeferredDeploy.
		ahead, err := svc.TriggerBuild(ctx, bdsID, BuildRequest{Deploy: &BuildDeployScope{ServiceScope: BuildDeployScopeNone}})
		if err != nil {
			t.Fatalf("ahead TriggerBuild: %v", err)
		}
		if ahead.BuildRun == nil {
			t.Fatalf("ahead build missing BuildRun: %+v", ahead)
		}
		return svc, ds, bdsID, autoID, manualID
	}

	closeAheadAndRunDeferred := func(t *testing.T, svc *Service, ds deferringStore, bdsID, deferredDeployID string) store.Deploy {
		t.Helper()
		for _, row := range ds.byApp[bdsID] {
			if row.ID != deferredDeployID && store.IsOpenDeployStatus(row.Status) {
				if won, err := ds.CloseDeploy(ctx, row.ID, store.DeployLive, "registry.local/mono:ahead"); err != nil || !won {
					t.Fatalf("close ahead %s: won=%v err=%v", row.ID, won, err)
				}
			}
		}
		waiting, err := ds.ListDeferredDeploys(ctx, 10)
		if err != nil || len(waiting) != 1 || waiting[0].ID != deferredDeployID || !waiting[0].Ready {
			t.Fatalf("ListDeferredDeploys = %+v, %v; want %s ready", waiting, err, deferredDeployID)
		}
		svc.runDeferredDeploy(ctx, ds, waiting[0])
		promoted, err := ds.GetDeploy(ctx, bdsID, deferredDeployID)
		if err != nil {
			t.Fatalf("GetDeploy promoted %s: %v", deferredDeployID, err)
		}
		if promoted.Deferred || promoted.Status != store.DeployCreated {
			t.Fatalf("promoted deploy = %+v, want non-deferred created", promoted)
		}
		return promoted
	}

	t.Run("none", func(t *testing.T) {
		svc, ds, bdsID, autoID, manualID := newFixture()
		res, err := svc.TriggerBuild(ctx, bdsID, BuildRequest{Deploy: &BuildDeployScope{ServiceScope: BuildDeployScopeNone}})
		if err != nil {
			t.Fatalf("deferred TriggerBuild none: %v", err)
		}
		promoted := closeAheadAndRunDeferred(t, svc, ds, bdsID, res.BuildRun.ID)
		if promoted.BuildDeployScope != store.BuildDeployScopeNone {
			t.Fatalf("promoted BuildDeployScope = %q, want %q", promoted.BuildDeployScope, store.BuildDeployScopeNone)
		}
		if err := svc.BuildSucceeded(ctx, store.BuiltSource{
			TenantID: tenant, CarrierID: bdsID, DeployID: promoted.ID,
			Namespace: "default", Carrier: bdsID, Image: "registry.local/mono:sha-none",
			BuildDeployScope: promoted.BuildDeployScope,
		}); err != nil {
			t.Fatalf("BuildSucceeded: %v", err)
		}
		if len(ds.byApp[autoID]) != 0 || len(ds.byApp[manualID]) != 0 {
			t.Fatalf("scope=none deployed auto=%d manual=%d, want 0/0", len(ds.byApp[autoID]), len(ds.byApp[manualID]))
		}
	})

	t.Run("custom", func(t *testing.T) {
		svc, ds, bdsID, autoID, manualID := newFixture()
		customIDs := []string{manualID}
		res, err := svc.TriggerBuild(ctx, bdsID, BuildRequest{Deploy: &BuildDeployScope{ServiceScope: BuildDeployScopeCustom, ServiceIDs: &customIDs}})
		if err != nil {
			t.Fatalf("deferred TriggerBuild custom: %v", err)
		}
		if len(res.Deploys) != 1 || res.Deploys[0].ServiceID != manualID {
			t.Fatalf("custom deploys = %+v, want [%s]", res.Deploys, manualID)
		}
		promoted := closeAheadAndRunDeferred(t, svc, ds, bdsID, res.BuildRun.ID)
		if promoted.BuildDeployScope != store.BuildDeployScopeCustom {
			t.Fatalf("promoted BuildDeployScope = %q, want %q", promoted.BuildDeployScope, store.BuildDeployScopeCustom)
		}
		if err := svc.BuildSucceeded(ctx, store.BuiltSource{
			TenantID: tenant, CarrierID: bdsID, DeployID: promoted.ID,
			Namespace: "default", Carrier: bdsID, Image: "registry.local/mono:sha-custom",
			BuildDeployScope: promoted.BuildDeployScope,
		}); err != nil {
			t.Fatalf("BuildSucceeded: %v", err)
		}
		if len(ds.byApp[autoID]) != 0 {
			t.Fatalf("scope=custom unexpectedly deployed autoID (%d deploys)", len(ds.byApp[autoID]))
		}
		planned, err := ds.GetDeploy(ctx, manualID, res.Deploys[0].DeployID)
		if err != nil || planned.AwaitingBuild || planned.BuildID != res.ID {
			t.Fatalf("planned manual deploy = %+v, %v; want promoted (awaiting_build=false)", planned, err)
		}
	})

	t.Run("autodeploy_only", func(t *testing.T) {
		svc, ds, bdsID, autoID, manualID := newFixture()
		res, err := svc.TriggerBuild(ctx, bdsID, BuildRequest{Deploy: &BuildDeployScope{ServiceScope: BuildDeployScopeAutoDeployOnly}})
		if err != nil {
			t.Fatalf("deferred TriggerBuild autodeploy_only: %v", err)
		}
		if len(res.Deploys) != 1 || res.Deploys[0].ServiceID != autoID {
			t.Fatalf("autodeploy_only deploys = %+v, want [%s]", res.Deploys, autoID)
		}
		promoted := closeAheadAndRunDeferred(t, svc, ds, bdsID, res.BuildRun.ID)
		if promoted.BuildDeployScope != store.BuildDeployScopeAutoDeployOnly {
			t.Fatalf("promoted BuildDeployScope = %q, want %q", promoted.BuildDeployScope, store.BuildDeployScopeAutoDeployOnly)
		}
		if err := svc.BuildSucceeded(ctx, store.BuiltSource{
			TenantID: tenant, CarrierID: bdsID, DeployID: promoted.ID,
			Namespace: "default", Carrier: bdsID, Image: "registry.local/mono:sha-auto",
			BuildDeployScope: promoted.BuildDeployScope,
		}); err != nil {
			t.Fatalf("BuildSucceeded: %v", err)
		}
		if len(ds.byApp[autoID]) != 1 || len(ds.byApp[manualID]) != 0 {
			t.Fatalf("scope=autodeploy_only deploys auto=%d manual=%d, want 1/0 (no duplicates)", len(ds.byApp[autoID]), len(ds.byApp[manualID]))
		}
		planned, err := ds.GetDeploy(ctx, autoID, res.Deploys[0].DeployID)
		if err != nil || planned.AwaitingBuild || planned.BuildID != res.ID {
			t.Fatalf("planned auto deploy = %+v, %v; want promoted (awaiting_build=false)", planned, err)
		}
	})
}

// w36/m834 t004: historical build-source builds are classified from immutable
// deploy-row provenance rather than the carrier's mutable current Spec across
// image -> git, git.runtime, git.repoUrl, and git -> image transitions on REST,
// GraphQL, and MCP.
func TestBuildSourceHistoricalProvenanceAcrossSourceSwitches(t *testing.T) {
	ctx := context.Background()
	ds := newFakeStore()
	ds.mintIDs = true

	// Start as an image build source, record an image build row, then mutate
	// the carrier to Git (runtime=node, then runtime=python, then a new repoUrl).
	carrier := sampleBuildSource("bds-prov", "")
	carrier.Spec.Image = "docker.io/traefik/whoami:v1.10"
	imgDep, err := ds.CreateDeploy(ctx, "bds-prov", store.TriggerCreate, "docker.io/traefik/whoami:v1.10", 1, store.CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	imgDep.Status = store.DeployLive
	imgDep.ImageSHA = "sha256:" + strings.Repeat("1", 64)
	ds.byApp["bds-prov"][0] = imgDep

	// Switch carrier to Git (node, repo A) and record a Git build row.
	carrier.Spec.Image = ""
	carrier.Spec.Repo = "https://github.com/acme/repo-a"
	carrier.Spec.Branch = "main"
	carrier.Spec.Runtime = "node"
	gitDep, err := ds.CreateDeploy(store.WithDeployRuntime(ctx, "node"), "bds-prov", store.TriggerAPI, "", 2, store.CommitInfo{Hash: "1111111"}, "")
	if err != nil {
		t.Fatal(err)
	}
	gitDep.Repo = "https://github.com/acme/repo-a"
	gitDep.Status = store.DeployBuildFailed
	ds.byApp["bds-prov"][0] = gitDep

	// Now mutate carrier git.runtime -> python and git.repoUrl -> repo-b.
	carrier.Spec.Runtime = "python"
	carrier.Spec.Repo = "https://github.com/acme/repo-b"
	svc, cl := newService(ds, carrier)

	imgBuildID := store.DeployBuildID(imgDep.ID)
	gitBuildID := store.DeployBuildID(gitDep.ID)

	assertViews := func(t *testing.T, label string) {
		t.Helper()
		list, err := svc.ListBuilds(ctx, "bds-prov", "", 10)
		if err != nil || len(list) != 2 {
			t.Fatalf("%s: ListBuilds = %+v, %v", label, list, err)
		}
		byID := map[string]BuildView{}
		for _, b := range list {
			byID[b.ID] = b
		}
		imgGot := byID[imgBuildID]
		if imgGot.Image == nil || imgGot.BuildRun != nil || imgGot.Image.ImageURL != "docker.io/traefik/whoami:v1.10" || imgGot.Image.Ref != "v1.10" || imgGot.Image.SHA != imgDep.ImageSHA {
			t.Fatalf("%s: historical image build corrupted: %+v", label, imgGot)
		}
		gitGot := byID[gitBuildID]
		if gitGot.BuildRun == nil || gitGot.Image != nil || gitGot.BuildRun.Status != store.BuildRunFailed || gitGot.BuildRun.Runtime != "node" || gitGot.BuildRun.CommitURL != "https://github.com/acme/repo-a/commit/1111111" {
			t.Fatalf("%s: historical git build corrupted: %+v", label, gitGot)
		}
		// REST check for GetBuild.
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/build-sources/bds-prov/builds/"+imgBuildID, nil))
		if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"imageUrl":"docker.io/traefik/whoami:v1.10"`) || strings.Contains(rr.Body.String(), `"buildRun"`) {
			t.Fatalf("%s: REST GetBuild(image) = %d %s", label, rr.Code, rr.Body.String())
		}
		rr = httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/build-sources/bds-prov/builds/"+gitBuildID, nil))
		if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"runtime":"node"`) || !strings.Contains(rr.Body.String(), `https://github.com/acme/repo-a/commit/1111111`) {
			t.Fatalf("%s: REST GetBuild(git) = %d %s", label, rr.Code, rr.Body.String())
		}
		// GraphQL check for Query.build.
		schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
		if err != nil {
			t.Fatal(err)
		}
		gqlRes := graphql.Do(graphql.Params{
			Schema: schema, Context: ctx,
			RequestString: `query { img: build(buildSourceId:"bds-prov", id:"` + imgBuildID + `") { id image { imageUrl ref sha } buildRun { id } } git: build(buildSourceId:"bds-prov", id:"` + gitBuildID + `") { id image { imageUrl } buildRun { id status runtime commitUrl } } }`,
		})
		rawGQL, _ := json.Marshal(gqlRes)
		if len(gqlRes.Errors) > 0 || !strings.Contains(string(rawGQL), `"imageUrl":"docker.io/traefik/whoami:v1.10"`) || !strings.Contains(string(rawGQL), `"runtime":"node"`) || !strings.Contains(string(rawGQL), `https://github.com/acme/repo-a/commit/1111111`) {
			t.Fatalf("%s: GraphQL build query = %s", label, rawGQL)
		}
		// MCP check for get_build_source_build.
		mcpSrv := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
		svc.RegisterMCP(mcpSrv)
		t1, t2 := mcp.NewInMemoryTransports()
		go func() { _ = mcpSrv.Run(ctx, t1) }()
		session, err := mcp.NewClient(&mcp.Implementation{Name: "client"}, nil).Connect(ctx, t2, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		mcpImg, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_build_source_build", Arguments: map[string]any{"buildSourceId": "bds-prov", "buildId": imgBuildID}})
		if err != nil || mcpImg.IsError {
			t.Fatalf("%s: MCP get_build_source_build(image) = %+v, %v", label, mcpImg, err)
		}
		rawMCPImg, _ := json.Marshal(mcpImg.Content)
		if !strings.Contains(string(rawMCPImg), `docker.io/traefik/whoami:v1.10`) || strings.Contains(string(rawMCPImg), `buildRun`) {
			t.Fatalf("%s: MCP image build corrupted: %s", label, rawMCPImg)
		}
		mcpGit, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_build_source_build", Arguments: map[string]any{"buildSourceId": "bds-prov", "buildId": gitBuildID}})
		if err != nil || mcpGit.IsError {
			t.Fatalf("%s: MCP get_build_source_build(git) = %+v, %v", label, mcpGit, err)
		}
		rawMCPGit, _ := json.Marshal(mcpGit.Content)
		if !strings.Contains(string(rawMCPGit), `\"runtime\":\"node\"`) || !strings.Contains(string(rawMCPGit), `https://github.com/acme/repo-a/commit/1111111`) {
			t.Fatalf("%s: MCP git build corrupted: %s", label, rawMCPGit)
		}
	}

	assertViews(t, "after image->git and runtime/repoUrl edits")

	// Switch carrier back git -> image and verify historical git build still
	// stays a failed buildRun with original runtime and commitUrl.
	var updated appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "bds-prov"}, &updated); err != nil {
		t.Fatal(err)
	}
	updated.Spec.Repo = ""
	updated.Spec.Runtime = ""
	updated.Spec.Image = "nginx:1.27-alpine"
	if err := cl.Update(ctx, &updated); err != nil {
		t.Fatal(err)
	}
	assertViews(t, "after git->image switch")
}

type roleAuthzChecker struct {
	// allowed maps subject ("user:billing", "user:viewer", "user:key-billing") -> set of relations.
	allowed map[string]map[string]bool
}

func (c roleAuthzChecker) Check(_ context.Context, user, relation, _ string) (bool, error) {
	return c.allowed[user][relation], nil
}

// TestBuildSourceBuildsRequireViewActivity pins w36/m835 t004
// (w34-routine/297): callers without core.RelCanViewActivity (Render's Billing
// role, or a Billing-minted API key via creator ceiling) receive 403 FORBIDDEN
// on ListBuilds and GetBuild across REST, GraphQL, and MCP, while Viewer and
// higher roles keep full build-history access.
func TestBuildSourceBuildsRequireViewActivity(t *testing.T) {
	carrier := sampleBuildSource("bds-act", "https://github.com/acme/repo")
	carrier.Labels[core.LabelTenant] = "tea-a"
	ds := newFakeStore()
	dep := store.Deploy{
		ID:        "dep-0123456789abcdefghij",
		AppID:     "bds-act",
		Status:    store.DeployLive,
		Commit:    "1111111",
		Repo:      "https://github.com/acme/repo",
		Runtime:   "docker",
		Trigger:   store.TriggerAPI,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	ds.byApp["bds-act"] = []store.Deploy{dep}
	buildID := store.DeployBuildID(dep.ID)

	authz := roleAuthzChecker{
		allowed: map[string]map[string]bool{
			"user:billing":     {core.RelCanView: true},
			"user:key-billing": {core.RelCanView: true, core.RelCanViewActivity: true},
			"user:viewer":      {core.RelCanView: true, core.RelCanViewActivity: true},
		},
	}
	svc := &Service{
		Base: &core.Base{
			Client:      fakeClient(carrier),
			Namespace:   "default",
			Authz:       authz,
			KeyCreators: coretest.KeyCreators{"key-billing": "billing"},
		},
		Store: ds,
	}

	billingCtx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "billing", Method: core.MethodSession}), "tea-a")
	billingKeyCtx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "key-billing", ClientID: "key-billing", Method: core.MethodOAuth2}), "tea-a")
	viewerCtx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "viewer", Method: core.MethodSession}), "tea-a")

	// 1. Billing and Billing-minted API key are refused 403 on ListBuilds and GetBuild.
	for name, ctx := range map[string]context.Context{"billing": billingCtx, "billing-key": billingKeyCtx} {
		if _, err := svc.ListBuilds(ctx, "bds-act", "", 20); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s ListBuilds = %v, want ErrForbidden", name, err)
		}
		if _, err := svc.GetBuild(ctx, "bds-act", buildID); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s GetBuild = %v, want ErrForbidden", name, err)
		}
	}

	// 2. REST returns 403 for Billing and 200 for Viewer.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for _, path := range []string{"/v1/build-sources/bds-act/builds", "/v1/build-sources/bds-act/builds/" + buildID} {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil).WithContext(billingCtx))
		if rr.Code != http.StatusForbidden {
			t.Errorf("Billing REST GET %s = %d %s, want 403", path, rr.Code, rr.Body.String())
		}
		rr = httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil).WithContext(viewerCtx))
		if rr.Code != http.StatusOK {
			t.Errorf("Viewer REST GET %s = %d %s, want 200", path, rr.Code, rr.Body.String())
		}
	}

	// 3. GraphQL Query.builds / Query.build return FORBIDDEN for Billing and succeed for Viewer.
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`query { builds(buildSourceId:"bds-act") { id } }`,
		`query { build(buildSourceId:"bds-act", id:"` + buildID + `") { id } }`,
	} {
		if res := graphql.Do(graphql.Params{Schema: schema, Context: billingCtx, RequestString: q}); !res.HasErrors() || !strings.Contains(res.Errors[0].Message, "forbidden") {
			t.Errorf("Billing GQL %s = %+v, want forbidden", q, res.Errors)
		}
		if res := graphql.Do(graphql.Params{Schema: schema, Context: viewerCtx, RequestString: q}); res.HasErrors() {
			t.Errorf("Viewer GQL %s = %+v, want no error", q, res.Errors)
		}
	}

	// 4. MCP list_build_source_builds / get_build_source_build return FORBIDDEN for Billing and succeed for Viewer.
	callMCP := func(ctx context.Context, tool string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		mcpSrv := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
		svc.RegisterMCP(mcpSrv)
		t1, t2 := mcp.NewInMemoryTransports()
		go func() { _ = mcpSrv.Run(ctx, t1) }()
		session, err := mcp.NewClient(&mcp.Implementation{Name: "client"}, nil).Connect(ctx, t2, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("MCP %s: %v", tool, err)
		}
		return res
	}
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"list_build_source_builds", map[string]any{"buildSourceId": "bds-act"}},
		{"get_build_source_build", map[string]any{"buildSourceId": "bds-act", "buildId": buildID}},
	} {
		res := callMCP(billingCtx, tc.tool, tc.args)
		raw, _ := json.Marshal(res.Content)
		if !res.IsError || !strings.Contains(string(raw), "FORBIDDEN") {
			t.Errorf("Billing MCP %s = isError=%v %s, want FORBIDDEN", tc.tool, res.IsError, raw)
		}
		resV := callMCP(viewerCtx, tc.tool, tc.args)
		if resV.IsError {
			rawV, _ := json.Marshal(resV.Content)
			t.Errorf("Viewer MCP %s = isError=true %s, want success", tc.tool, rawV)
		}
	}
}

// TestTriggerBuildSourceBuildClearCacheSchemaRejectsInvalidType pins
// w34-routine/546 (w36/m836 t004): trigger_build_source_build.clearCache
// advertises JSON Schema type ["boolean", "string"], so an integer argument is
// rejected by MCP SDK schema validation before reaching the handler.
func TestTriggerBuildSourceBuildClearCacheSchemaRejectsInvalidType(t *testing.T) {
	ctx := context.Background()
	carrier := sampleBuildSource("bds-cc", "https://github.com/acme/repo")
	ds := newFakeStore()
	ds.mintIDs = true
	svc, _ := newService(ds, carrier)

	mcpSrv := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	svc.RegisterMCP(mcpSrv)
	t1, t2 := mcp.NewInMemoryTransports()
	if _, err := mcpSrv.Connect(ctx, t1, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "client"}, nil).Connect(ctx, t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	// Integer clearCache must fail at MCP SDK schema validation.
	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "trigger_build_source_build",
		Arguments: map[string]any{"buildSourceId": "bds-cc", "clearCache": 12345},
	})
	if err == nil && (res == nil || !res.IsError) {
		t.Fatalf("clearCache=12345 unexpectedly succeeded: %+v", res)
	}
	errText := ""
	if err != nil {
		errText = err.Error()
	} else {
		raw, _ := json.Marshal(res.Content)
		errText = string(raw)
	}
	if !strings.Contains(errText, "clearCache") || !strings.Contains(errText, "boolean") {
		t.Fatalf("clearCache=12345 error = %q, want SDK schema validation error mentioning clearCache/boolean", errText)
	}

	// Boolean and REST string clearCache continue to pass SDK schema validation.
	for _, val := range []any{true, "clear"} {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "trigger_build_source_build",
			Arguments: map[string]any{"buildSourceId": "bds-cc", "clearCache": val, "deploy": map[string]any{"serviceScope": "none"}},
		})
		if err != nil || res.IsError {
			t.Fatalf("clearCache=%v failed: res=%+v err=%v", val, res, err)
		}
	}
}

// w37/031: a service created while its build source's first build is running
// starts with its create deploy awaiting that build. When the build succeeds,
// BuildSucceeded promotes that create deploy in place (one deploy, trigger
// create, never deferred even if an unadopted row sits ahead) and skips any
// link whose creation is still pending so it is never dropped before its CR
// lands.
func TestBuildSucceededPromotesAwaitingCreateDeployAndSkipsCreationPending(t *testing.T) {
	const tenant, built = "tea-a", "zot/src@sha256:first"
	cr := func(name string) string { return store.CRName(tenant, name) }
	ctx := context.Background()
	ds := newDeferringStore()
	ds.mintIDs = true

	bdsID := ids.New(ids.BuildSource)
	svcID := ids.New(ids.Service)
	pendingID := ids.New(ids.Service)

	carrier := builtCarrier(bdsID, built)
	carrier.Name = cr(bdsID)
	web := linkedService(cr("web"), svcID, carrier.Name, "", false)
	web.Labels[core.LabelTenant] = tenant
	web.Generation = 1

	carrierDeploy, err := ds.CreateDeploy(ctx, bdsID, store.TriggerCreate, "", 1, store.CommitInfo{Hash: "1111111", Message: "init"}, "")
	if err != nil {
		t.Fatal(err)
	}
	buildID := store.DeployBuildID(carrierDeploy.ID)
	createDeploy, err := ds.CreateAwaitingBuildDeploy(ctx, svcID, store.TriggerCreate, buildID, carrierDeploy.CommitInfo(), "user-creator")
	if err != nil {
		t.Fatal(err)
	}
	// An unadopted row ahead (e.g. a setting save while the first build ran)
	// must not defer the create deploy once the first build succeeds.
	unadoptedAhead, err := ds.CreateDeploy(ctx, svcID, store.TriggerSettingsChange, "", 2, store.CommitInfo{}, "user-creator")
	if err != nil {
		t.Fatal(err)
	}
	ds.links = []store.App{
		{ID: svcID, TenantID: tenant, Name: "web", BuildSourceID: bdsID},
		{ID: pendingID, TenantID: tenant, Name: "pending", BuildSourceID: bdsID, CreationPending: true},
	}

	svc := &Service{Base: &core.Base{Client: generationBumpingClient(carrier, web), Namespace: "default", Clock: time.Now}, Store: ds}
	if err := svc.BuildSucceeded(ctx, store.BuiltSource{
		TenantID: tenant, CarrierID: bdsID, DeployID: carrierDeploy.ID,
		Commit: carrierDeploy.CommitInfo(), Namespace: "default", Carrier: carrier.Name, Image: built,
	}); err != nil {
		t.Fatalf("BuildSucceeded: %v", err)
	}

	got, err := ds.GetDeploy(ctx, svcID, createDeploy.ID)
	if err != nil {
		t.Fatalf("GetDeploy createDeploy: %v", err)
	}
	if got.AwaitingBuild || got.Deferred || got.Trigger != store.TriggerCreate || got.BuildID != buildID || got.Commit != "1111111" {
		t.Fatalf("promoted create deploy = %+v, want non-awaiting non-deferred create deploy for %s at 1111111", got, buildID)
	}
	for _, d := range ds.byApp[svcID] {
		if d.ID != createDeploy.ID && d.ID != unadoptedAhead.ID {
			t.Fatalf("BuildSucceeded opened an extra deploy %+v beside create deploy %s", d, createDeploy.ID)
		}
	}
	if got := getApp(t, svc.Client, cr("web")).Spec.BuildSource; got == nil || got.Image != built {
		t.Fatalf("web CR buildSource = %+v, want %s", got, built)
	}
	if len(ds.byApp[pendingID]) != 0 {
		t.Fatalf("creation_pending link received deploys %+v, want none", ds.byApp[pendingID])
	}
}
