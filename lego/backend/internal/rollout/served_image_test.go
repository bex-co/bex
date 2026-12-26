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

package rollout

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// liveStore answers the deploy-history reads by status, as the store does:
// ServedRelease's live row and DeployInFlight's open ones.
type liveStore struct {
	fakeDeployStore
	live []store.Deploy
	err  error
}

func (l *liveStore) ListDeploys(_ context.Context, _ string, filter store.DeployFilter) ([]store.Deploy, error) {
	var rows []store.Deploy
	for _, d := range l.live {
		if len(filter.Statuses) == 0 || slices.Contains(filter.Statuses, d.Status) {
			rows = append(rows, d)
		}
	}
	return rows, l.err
}

const (
	savedTag     = "docker.io/library/busybox:1.36"
	savedDigest  = "docker.io/library/busybox@sha256:73aaf090"
	overrideTag  = "docker.io/library/busybox:1.37"
	overrideDgst = "docker.io/library/busybox@sha256:a7dbc319"
)

func imageApp() *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Generation: 5, Labels: map[string]string{
			store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-web",
		}},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: savedTag},
	}
}

// w4/m418, w41/014: a configuration-only release of an image-backed service
// reruns the digest it serves, as Render's "Save and deploy" deploys the
// existing build: an imageUrl override's, and the saved tag's own, so an image
// pushed to the tag since the deploy does not replace it. It selects nothing
// when the saved image names that digest, there is no live release, or the
// change is held.
func TestSelectServedImage(t *testing.T) {
	const pulled = "sha256:9b2c0d6e3f4a5b6c7d8e9f00112233445566778899aabbccddeeff0011223344"
	overrideRow := store.Deploy{Status: store.DeployLive, Image: overrideTag, ResolvedImage: overrideDgst}
	savedRow := store.Deploy{Status: store.DeployLive, Image: savedTag, ResolvedImage: savedDigest}
	// A Restart row records the digest it selected as its image.
	restartedSaved := store.Deploy{Status: store.DeployLive, Image: savedDigest, ResolvedImage: savedDigest}
	for _, tc := range []struct {
		name   string
		live   []store.Deploy
		noHist bool
		tweak  func(*appv1alpha1.App)
		want   string
	}{
		{name: "an override is served", live: []store.Deploy{overrideRow}, want: overrideDgst},
		{name: "a Restart of the override is served", live: []store.Deploy{{Status: store.DeployLive, Image: overrideDgst, ResolvedImage: overrideDgst}}, want: overrideDgst},
		{name: "the saved tag's digest is served", live: []store.Deploy{savedRow}, want: savedDigest},
		{name: "a configured-port service serves the tag as written and recorded no digest", live: []store.Deploy{{Status: store.DeployLive, Image: savedTag, ResolvedImage: savedTag}}},
		{name: "a configured-port service serves the tag as written and recorded its digest",
			live: []store.Deploy{{Status: store.DeployLive, Image: savedTag, ResolvedImage: savedTag, ImageSHA: pulled}},
			want: "docker.io/library/busybox@" + pulled},
		// The operator records the tag as the source of the digest a Restart
		// runs; that spelling is no proof the tag still names it.
		{name: "a Restart of the saved tag is served", live: []store.Deploy{restartedSaved}, tweak: func(a *appv1alpha1.App) {
			a.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Image: savedDigest, Source: savedTag}
		}, want: savedDigest},
		{name: "a rollback to an older digest of the saved tag is served", live: []store.Deploy{{Status: store.DeployLive, Trigger: store.TriggerRollback, Image: savedTag, ResolvedImage: earlierDgst}},
			want: earlierDgst},
		{name: "the saved image names the digest served", live: []store.Deploy{savedRow}, tweak: func(a *appv1alpha1.App) { a.Spec.Image = savedDigest }},
		{name: "no live release", live: nil},
		{name: "no deploy history", noHist: true, live: []store.Deploy{overrideRow}},
		{name: "a suspended service", live: []store.Deploy{overrideRow}, tweak: func(a *appv1alpha1.App) { a.Spec.Suspended = true }},
		{name: "a Git-backed service", live: []store.Deploy{overrideRow}, tweak: func(a *appv1alpha1.App) { a.Spec.Repo = "https://github.com/bex-co/bex" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := imageApp()
			if tc.tweak != nil {
				tc.tweak(a)
			}
			tr := &Tracker{Store: &liveStore{live: tc.live}}
			if tc.noHist {
				tr = &Tracker{Store: &fakeDeployStore{}}
			}
			if err := tr.SelectServedImage(context.Background(), a); err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if a.Spec.ReleaseConfig != nil {
					t.Fatalf("selected %+v, want nothing", a.Spec.ReleaseConfig)
				}
				return
			}
			want := appv1alpha1.ReleaseConfigReference{Generation: 6, Image: tc.want}
			if a.Spec.ReleaseConfig == nil || *a.Spec.ReleaseConfig != want {
				t.Fatalf("selected %+v, want %+v", a.Spec.ReleaseConfig, want)
			}
		})
	}
}

// A failed history read is not "nothing serving": the caller must not roll
// the saved tag on a guess.
func TestSelectServedImageReportsAFailedRead(t *testing.T) {
	boom := errors.New("db down")
	tr := &Tracker{Store: &liveStore{err: boom}}
	if err := tr.SelectServedImage(context.Background(), imageApp()); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}

const servedBuild = "zot.bex-registry.svc:5000/t/web:gen-2@sha256:4d8c"

func sourceApp() *appv1alpha1.App {
	a := imageApp()
	a.Spec.Image, a.Spec.Repo = "", "https://github.com/bex-co/bex"
	return a
}

// w4/m180, w4/708: a configuration-only release reruns the build a
// source-built service serves; a prebuilt image keeps SelectServedImage's
// rule. A static site, unknown history and a held (suspended) change select
// nothing, and a source-built service with no live build has nothing to rerun.
func TestSelectServedBuild(t *testing.T) {
	built := store.Deploy{Status: store.DeployLive, ResolvedImage: servedBuild, Commit: "936b61bab203"}
	overrideRow := store.Deploy{Status: store.DeployLive, Image: overrideTag, ResolvedImage: overrideDgst}
	for _, tc := range []struct {
		name    string
		app     func() *appv1alpha1.App
		live    []store.Deploy
		noHist  bool
		tweak   func(*appv1alpha1.App)
		want    string
		wantErr error
	}{
		{name: "a source-built service reruns its served build", app: sourceApp, live: []store.Deploy{built}, want: servedBuild},
		{name: "a source-built service with no live build", app: sourceApp, wantErr: ErrNoLiveBuild},
		{name: "a static site rebuilds", app: sourceApp, live: []store.Deploy{built}, tweak: func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeStaticSite }},
		{name: "a suspended source-built service", app: sourceApp, live: []store.Deploy{built}, tweak: func(a *appv1alpha1.App) { a.Spec.Suspended = true }},
		{name: "unknown history", app: sourceApp, noHist: true},
		{name: "an image service reruns its override", app: imageApp, live: []store.Deploy{overrideRow}, want: overrideDgst},
		{name: "an image service with no live release deploys its saved tag", app: imageApp},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := tc.app()
			if tc.tweak != nil {
				tc.tweak(a)
			}
			tr := &Tracker{Store: &liveStore{live: tc.live}}
			if tc.noHist {
				tr = &Tracker{Store: &fakeDeployStore{}}
			}
			if err := tr.SelectServedBuild(context.Background(), a); !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.want == "" {
				if a.Spec.ReleaseConfig != nil {
					t.Fatalf("selected %+v, want nothing", a.Spec.ReleaseConfig)
				}
				return
			}
			want := appv1alpha1.ReleaseConfigReference{Generation: 6, Image: tc.want}
			if a.Spec.ReleaseConfig == nil || *a.Spec.ReleaseConfig != want {
				t.Fatalf("selected %+v, want %+v", a.Spec.ReleaseConfig, want)
			}
		})
	}
}

// A deploy executing, or waiting with its release written to the App, is in
// flight. A live or finished one is not, nor one that only waits at the row
// level or for its build source's build, and with no history nothing is known
// to be. Only a written release behind another deploy waits (ReleaseWaits).
func TestDeployInFlight(t *testing.T) {
	live := store.Deploy{Status: store.DeployLive, ResolvedImage: servedBuild}
	building := store.Deploy{Status: store.DeployBuildInProgress, Generation: 4}
	written := store.Deploy{Status: store.DeployQueued, OverlapPending: true, Generation: 5}
	row := store.Deploy{Status: store.DeployQueued, OverlapPending: true, Deferred: true}
	for _, tc := range []struct {
		name string
		rows []store.Deploy
		want bool
		// waits is ReleaseWaits' answer.
		waits bool
	}{
		{name: "only a live deploy", rows: []store.Deploy{live, {Status: store.DeployCanceled}}},
		{name: "a build in progress", rows: []store.Deploy{live, building}, want: true},
		{name: "a queued deploy", rows: []store.Deploy{live, {Status: store.DeployQueued}}, want: true},
		{name: "a release waiting behind it", rows: []store.Deploy{live, written, building}, want: true, waits: true},
		{name: "that release, next once it ended", rows: []store.Deploy{live, written}, want: true},
		{name: "a row waiting behind it", rows: []store.Deploy{live, row, building}, want: true},
		{name: "that row, next once it ended", rows: []store.Deploy{live, row}},
		{name: "a deploy awaiting its source's build", rows: []store.Deploy{live, {Status: store.DeployQueued, AwaitingBuild: true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := &Tracker{Store: &liveStore{live: tc.rows}}
			if got, err := tr.DeployInFlight(context.Background(), sourceApp()); err != nil || got != tc.want {
				t.Fatalf("DeployInFlight = %v, %v; want %v", got, err, tc.want)
			}
			if got, err := tr.ReleaseWaits(context.Background(), sourceApp()); err != nil || got != tc.waits {
				t.Fatalf("ReleaseWaits = %v, %v; want %v", got, err, tc.waits)
			}
		})
	}
	if got, err := (&Tracker{Store: &fakeDeployStore{}}).DeployInFlight(context.Background(), sourceApp()); err != nil || got {
		t.Fatalf("no history: DeployInFlight = %v, %v; want false", got, err)
	}
	boom := errors.New("db down")
	if _, err := (&Tracker{Store: &liveStore{err: boom}}).DeployInFlight(context.Background(), sourceApp()); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}

const (
	heldTag     = "docker.io/library/busybox:1.38"
	earlierDgst = "docker.io/library/busybox@sha256:0b5ea12d"
)

// selectedImageFixture is a prebuilt-image App on the API server whose
// release 4 is the one in force: selected by ref (nil when it ran the saved
// image) and serving from revision rev-<serving>.
func selectedImageFixture(t *testing.T, ref *appv1alpha1.ReleaseConfigReference, serving int64, tweak func(*appv1alpha1.App)) (client.Client, *appv1alpha1.App) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	a := imageApp()
	a.Namespace = "default"
	a.Spec.Tier = "starter"
	a.Spec.ReleaseConfig = ref
	a.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "4"}
	a.Status = appv1alpha1.AppStatus{ReleaseGeneration: 4, SelectedReleaseGeneration: 4, ActiveRevision: fmt.Sprintf("rev-%d", serving)}
	if ref == nil {
		a.Status.SelectedReleaseGeneration = 0
	}
	if tweak != nil {
		tweak(a)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(a).Build()
	read := &appv1alpha1.App{}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(a), read); err != nil {
		t.Fatal(err)
	}
	return cl, read
}

// w6/159: a settings release (a plan change) of a prebuilt-image service
// whose release in force runs a selected image — an imageUrl override, a
// Restart of one, a rollback (w41/014) — keeps running it: the live deploy's
// digest once it serves, the selected image while it is still rolling. A
// standard deploy in force selects nothing, so a held saved image ships with
// the plan change (w8/m135), and nothing is selected for a write that changes
// the image, holds its change, does not roll, or comes from another writer.
func TestASettingsReleaseKeepsTheSelectedImage(t *testing.T) {
	override := &appv1alpha1.ReleaseConfigReference{Generation: 4, Image: overrideTag}
	restart := &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 3, Image: overrideDgst, PreserveGroupValues: true}
	liveOverride := store.Deploy{Status: store.DeployLive, Generation: 4, Image: overrideTag, ResolvedImage: overrideDgst}
	liveSaved3 := store.Deploy{Status: store.DeployLive, Generation: 3, Image: savedTag, ResolvedImage: savedDigest}
	// w41/006: a rollback's row names its target's tag and runs the older
	// digest that deploy pulled.
	rollback := &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 2, Image: earlierDgst}
	liveRollback := store.Deploy{Status: store.DeployLive, Trigger: store.TriggerRollback, Generation: 4, Image: savedTag, ResolvedImage: earlierDgst}
	plan := func(a *appv1alpha1.App) error { a.Spec.Tier = "standard"; return nil }
	for _, tc := range []struct {
		name    string
		ref     *appv1alpha1.ReleaseConfigReference
		serving int64
		rows    []store.Deploy
		tweak   func(*appv1alpha1.App)
		ctx     func(context.Context) context.Context
		trigger string
		mutate  func(*appv1alpha1.App) error
		want    string // the selected image; "" selects nothing
		wantRow string // the deploy row's image; "" opens none
	}{
		{name: "an imageUrl override serves", ref: override, serving: 4, rows: []store.Deploy{liveOverride}, want: overrideDgst, wantRow: overrideDgst},
		{name: "a Restart of the override serves", ref: restart, serving: 4,
			rows: []store.Deploy{{Status: store.DeployLive, Generation: 4, Image: overrideDgst, ResolvedImage: overrideDgst}},
			want: overrideDgst, wantRow: overrideDgst},
		{name: "an override is still rolling", ref: override, serving: 3,
			rows: []store.Deploy{{Status: store.DeployUpdateInProgress, Generation: 4, Image: overrideTag}, liveSaved3},
			want: overrideTag, wantRow: overrideTag},
		{name: "an override that failed leaves the earlier override serving", ref: override, serving: 3,
			rows: []store.Deploy{{Status: store.DeployUpdateFailed, Generation: 4, Image: overrideTag},
				{Status: store.DeployLive, Generation: 3, Image: "docker.io/library/busybox:1.35", ResolvedImage: earlierDgst}},
			want: earlierDgst, wantRow: earlierDgst},
		{name: "an override that failed leaves the saved tag's digest serving", ref: override, serving: 3,
			rows: []store.Deploy{{Status: store.DeployUpdateFailed, Generation: 4, Image: overrideTag}, liveSaved3}, want: savedDigest, wantRow: savedDigest},
		{name: "a deploy of the saved image that failed leaves the override serving", ref: &appv1alpha1.ReleaseConfigReference{Generation: 4, Image: savedTag}, serving: 3,
			rows: []store.Deploy{{Status: store.DeployUpdateFailed, Generation: 4, Image: savedTag},
				{Status: store.DeployLive, Generation: 3, Image: overrideTag, ResolvedImage: overrideDgst}},
			want: overrideDgst, wantRow: overrideDgst},
		{name: "a deploy of the saved image serves", ref: &appv1alpha1.ReleaseConfigReference{Generation: 4, Image: savedTag}, serving: 4,
			rows: []store.Deploy{{Status: store.DeployLive, Generation: 4, Image: savedTag, ResolvedImage: savedDigest}}, wantRow: savedTag},
		{name: "a sync's release waits behind the override", ref: override, serving: 3,
			rows: []store.Deploy{{Status: store.DeployUpdateInProgress, Generation: 4, Image: overrideTag}, liveSaved3},
			tweak: func(a *appv1alpha1.App) {
				a.Spec.Image = heldTag
				a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "5"
			}, wantRow: heldTag},
		{name: "a rollback to an older digest of the saved tag serves", ref: rollback, serving: 4,
			rows: []store.Deploy{liveRollback}, want: earlierDgst, wantRow: earlierDgst},
		{name: "a rollback is still rolling", ref: rollback, serving: 3,
			rows: []store.Deploy{{Status: store.DeployUpdateInProgress, Trigger: store.TriggerRollback, Generation: 4, Image: savedTag}, liveSaved3},
			tweak: func(a *appv1alpha1.App) {
				a.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: earlierDgst, Source: savedTag}
			}, want: earlierDgst, wantRow: earlierDgst},
		{name: "a standard deploy serves the saved tag", serving: 4,
			rows: []store.Deploy{{Status: store.DeployLive, Generation: 4, Image: savedTag, ResolvedImage: savedDigest}}, wantRow: savedTag},
		{name: "a held image ships with the plan change", serving: 4,
			rows:  []store.Deploy{{Status: store.DeployLive, Generation: 4, Image: savedTag, ResolvedImage: savedDigest}},
			tweak: func(a *appv1alpha1.App) { a.Spec.Image = heldTag }, wantRow: heldTag},
		{name: "a write that changes the image", ref: override, serving: 4, rows: []store.Deploy{liveOverride},
			mutate: func(a *appv1alpha1.App) error { a.Spec.Tier, a.Spec.Image = "standard", heldTag; return nil }, wantRow: heldTag},
		{name: "a save-only write", ref: override, serving: 4, rows: []store.Deploy{liveOverride}, ctx: WithSaveOnly},
		{name: "an operational write", ref: override, serving: 4, rows: []store.Deploy{liveOverride},
			mutate: func(a *appv1alpha1.App) error { a.Spec.Replicas = 3; return nil }},
		{name: "a suspended service", ref: override, serving: 4, rows: []store.Deploy{liveOverride},
			tweak: func(a *appv1alpha1.App) { a.Spec.Suspended = true }},
		{name: "an environment write selects its own", ref: override, serving: 4, rows: []store.Deploy{liveOverride},
			trigger: store.TriggerConfigChange, wantRow: savedTag},
	} {
		for name, patch := range map[string]func(*Tracker, context.Context, client.Client, *appv1alpha1.App, string, func(*appv1alpha1.App) error) error{
			"Patch": (*Tracker).Patch, "PatchLocked": (*Tracker).PatchLocked,
		} {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				cl, a := selectedImageFixture(t, tc.ref, tc.serving, tc.tweak)
				ds := &liveStore{live: tc.rows}
				tr := &Tracker{Store: ds, AdoptionWait: -1}
				ctx, trigger, mutate := context.Background(), store.TriggerSettingsChange, plan
				if tc.ctx != nil {
					ctx = tc.ctx(ctx)
				}
				if tc.trigger != "" {
					trigger = tc.trigger
				}
				if tc.mutate != nil {
					mutate = tc.mutate
				}
				if err := patch(tr, ctx, cl, a, trigger, mutate); err != nil {
					t.Fatal(err)
				}
				live := &appv1alpha1.App{}
				if err := cl.Get(ctx, client.ObjectKeyFromObject(a), live); err != nil {
					t.Fatal(err)
				}
				got := live.Spec.ReleaseConfig
				if tc.want == "" {
					if got != nil && got.Generation == 6 {
						t.Fatalf("selected %+v, want nothing", got)
					}
				} else if want := (appv1alpha1.ReleaseConfigReference{Generation: 6, Image: tc.want}); got == nil || *got != want {
					t.Fatalf("selected %+v, want %+v", got, want)
				}
				switch {
				case tc.wantRow == "" && len(ds.created) != 0:
					t.Fatalf("deploy rows %+v, want none", ds.created)
				case tc.wantRow != "" && (len(ds.created) != 1 || ds.created[0].Image != tc.wantRow):
					t.Fatalf("deploy rows %+v, want one recording %s", ds.created, tc.wantRow)
				}
			})
		}
	}
}

// w34-routine/643: a settings release of a service linked to a build source
// keeps the build its release in force selected, and its row names that build:
// the operator runs it, while the link still names the one a rollback undid.
// The row reads the deploy whose image was kept, since an image source records
// its builds by tag, which no digest finds. A standard deploy in force selects
// nothing, and a link saved for the next deploy ships, whatever is in force.
func TestASettingsReleaseKeepsTheLinkedBuild(t *testing.T) {
	const (
		link    = "docker.io/acme/web:v2"
		ran1    = "docker.io/acme/web@sha256:1111"
		ran2    = "docker.io/acme/web@sha256:2222"
		relink  = "docker.io/acme/web:v3"
		ownCopy = "zot/ws/web@sha256:9999"
	)
	first := store.CommitInfo{Hash: "aaa", BuildID: "bld-1"}
	second := store.CommitInfo{Hash: "bbb", BuildID: "bld-2"}
	third := store.CommitInfo{Hash: "ccc", BuildID: "bld-3"}
	selects := func(image string) *appv1alpha1.ReleaseConfigReference {
		return &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 2, Image: image}
	}
	row := func(generation int64, trigger, status, image string, ships store.CommitInfo) store.Deploy {
		return store.Deploy{Generation: generation, Trigger: trigger, Status: status, ResolvedImage: image, Commit: ships.Hash, BuildID: ships.BuildID}
	}
	deployed := row(3, store.TriggerAPI, store.DeployDeactivated, ran2, second)
	rolledBack := row(4, store.TriggerRollback, store.DeployLive, ran1, first)
	hold := func(a *appv1alpha1.App) { a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] = "5" }
	holdLink := func(a *appv1alpha1.App) { hold(a); a.Spec.BuildSource.Image = relink }
	for _, tc := range []struct {
		name  string
		ref   *appv1alpha1.ReleaseConfigReference
		rows  []store.Deploy
		tweak func(*appv1alpha1.App)
		plan  func(*appv1alpha1.App)
		want  string // the selected image; "" selects nothing
		ships store.CommitInfo
	}{
		{name: "a rollback serves", ref: selects(ran1), rows: []store.Deploy{rolledBack, deployed}, want: ran1, ships: first},
		{name: "a settings change that kept the rollback's build serves", ref: &appv1alpha1.ReleaseConfigReference{Generation: 4, Image: ran1},
			rows: []store.Deploy{row(4, store.TriggerSettingsChange, store.DeployLive, ran1, first), deployed}, want: ran1, ships: first},
		{name: "a rollback is still rolling out", ref: selects(ran1),
			rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployUpdateInProgress, "", first), row(3, store.TriggerAPI, store.DeployLive, ran2, second)}, want: ran1, ships: first},
		{name: "a rollback failed", ref: selects(ran1),
			rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployUpdateFailed, "", first), row(3, store.TriggerAPI, store.DeployLive, ran2, second)}, want: ran2, ships: second},
		{name: "a rollback to the service's own build from before the link", ref: selects(ownCopy),
			rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployLive, ownCopy, store.CommitInfo{Hash: "own"}), deployed}, want: ownCopy, ships: store.CommitInfo{Hash: "own"}},
		{name: "a standard deploy serves", rows: []store.Deploy{row(4, store.TriggerAPI, store.DeployLive, ran2, second), deployed}, ships: second},
		{name: "another setting saved for the next deploy", ref: selects(ran1), rows: []store.Deploy{rolledBack, deployed}, tweak: hold, want: ran1, ships: first},
		{name: "a link saved for the next deploy", ref: selects(ran1), rows: []store.Deploy{rolledBack, deployed}, tweak: holdLink, ships: third},
		{name: "a link saved back to a build from before the last deploy", ref: selects(ran1),
			rows:  []store.Deploy{rolledBack, deployed, row(2, store.TriggerAPI, store.DeployDeactivated, "docker.io/acme/web@sha256:3333", third)},
			tweak: holdLink, ships: third},
		{name: "a write that changes the link", ref: selects(ran1), rows: []store.Deploy{rolledBack, deployed},
			plan: func(a *appv1alpha1.App) { a.Spec.BuildSource.Image = relink }, ships: third},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl, a := selectedImageFixture(t, tc.ref, 4, func(a *appv1alpha1.App) {
				a.Labels[core.LabelTenant] = "tea-1"
				a.Spec.Image, a.Spec.BuildSource = "", &appv1alpha1.BuildSourceLink{Name: "tea-1-bds-src", Image: link}
				if tc.tweak != nil {
					tc.tweak(a)
				}
			})
			ds := &linkedStore{liveStore: liveStore{live: tc.rows}, builds: map[string]store.CommitInfo{link: second, relink: third}}
			tr := &Tracker{Store: ds, AdoptionWait: -1}
			if err := tr.PatchLocked(context.Background(), cl, a, store.TriggerSettingsChange, func(a *appv1alpha1.App) error {
				a.Spec.Tier = "standard"
				if tc.plan != nil {
					tc.plan(a)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			selected := ""
			if ref := a.Spec.ReleaseConfig; ref != nil && ref.Generation == 6 {
				selected = ref.Image
			}
			if selected != tc.want {
				t.Errorf("selected %q, want %q", selected, tc.want)
			}
			if len(ds.created) != 1 {
				t.Fatalf("deploy rows %+v, want one", ds.created)
			}
			if got := (store.CommitInfo{Hash: ds.created[0].Commit, BuildID: ds.created[0].BuildID}); got != tc.ships || ds.created[0].Image != tc.want {
				t.Errorf("the row names %+v of image %q, want %+v of %q", got, ds.created[0].Image, tc.ships, tc.want)
			}
		})
	}
}

// A failed history read is not "nothing selected": the settings write fails
// rather than rolling the saved tag on a guess.
func TestASettingsReleaseReportsAFailedHistoryRead(t *testing.T) {
	cl, a := selectedImageFixture(t, &appv1alpha1.ReleaseConfigReference{Generation: 4, Image: overrideTag}, 4, nil)
	boom := errors.New("db down")
	tr := &Tracker{Store: &liveStore{err: boom}, AdoptionWait: -1}
	err := tr.Patch(context.Background(), cl, a, store.TriggerSettingsChange, func(a *appv1alpha1.App) error {
		a.Spec.Tier = "standard"
		return nil
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}

// w41/014: a service saved at a tag, rolled back to the older digest of that
// tag its first deploy pulled (w41/006), keeps running that digest through an
// environment "Save and deploy", as Render's deploys the existing build and
// only a standard deploy uses the saved reference again
// (render.com/docs/rollbacks). Before, the rollback's row named the saved tag,
// so the save selected nothing and the release pulled the tag again: the image
// pushed to it since.
func TestSaveAndDeployAfterARollbackKeepsTheRollbacksDigest(t *testing.T) {
	const (
		first  = earlierDgst // what the saved tag named at the first deploy
		pushed = savedDigest // what it names since an image was pushed to it
	)
	rows := []store.Deploy{
		{ID: "dep-rollback", Status: store.DeployLive, Trigger: store.TriggerRollback, Generation: 4, Image: savedTag, ResolvedImage: first, RollbackOf: "dep-first"},
		{ID: "dep-second", Status: store.DeployDeactivated, Generation: 3, Image: savedTag, ResolvedImage: pushed},
		{ID: "dep-first", Status: store.DeployDeactivated, Generation: 2, Image: savedTag, ResolvedImage: first},
	}
	rollback := &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 2, Image: first}
	cl, a := selectedImageFixture(t, rollback, 4, func(a *appv1alpha1.App) {
		// The operator records the tag as the source of the digest the
		// rollback runs; it is no proof the tag still names that digest.
		a.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{Image: first, Source: savedTag}
	})
	ds := &liveStore{live: rows}
	tr := &Tracker{Store: ds, AdoptionWait: -1}
	ctx := context.Background()
	if err := tr.PatchLocked(ctx, cl, a, store.TriggerConfigChange, func(a *appv1alpha1.App) error {
		a.Spec.Env = append(a.Spec.Env, appv1alpha1.EnvVar{Name: "FEATURE_FLAG", Value: "on"})
		return tr.SelectServedBuild(ctx, a)
	}); err != nil {
		t.Fatal(err)
	}
	live := &appv1alpha1.App{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(a), live); err != nil {
		t.Fatal(err)
	}
	if want := (appv1alpha1.ReleaseConfigReference{Generation: 6, Image: first}); live.Spec.ReleaseConfig == nil || *live.Spec.ReleaseConfig != want {
		t.Fatalf("selected %+v, want %+v", live.Spec.ReleaseConfig, want)
	}
	if len(ds.created) != 1 || ds.created[0].Image != first || ds.created[0].Trigger != store.TriggerConfigChange {
		t.Fatalf("deploy rows %+v, want one config_change row recording %s", ds.created, first)
	}
}

// w34-routine/644: a standard deploy, such as a Blueprint sync's, moves a
// linked service off the build its release in force selected, so the sync's plan
// names that build and the link's. A Restart of the link's build moves nothing,
// and neither does a rollback that failed.
func TestReplacedBuild(t *testing.T) {
	const (
		link = "docker.io/acme/web:v2"
		ran1 = "docker.io/acme/web@sha256:1111"
		ran2 = "docker.io/acme/web@sha256:2222"
	)
	selects := func(image string) *appv1alpha1.ReleaseConfigReference {
		return &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 2, Image: image}
	}
	row := func(generation int64, trigger, status, image, build string) store.Deploy {
		return store.Deploy{Generation: generation, Trigger: trigger, Status: status, ResolvedImage: image, BuildID: build}
	}
	before := row(3, store.TriggerAPI, store.DeployLive, ran2, "bld-2")
	for _, tc := range []struct {
		name  string
		ref   *appv1alpha1.ReleaseConfigReference
		rows  []store.Deploy
		tweak func(*appv1alpha1.App)
		want  string // the build replaced; "" for none
	}{
		{name: "a rollback serves", ref: selects(ran1), rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployLive, ran1, "bld-1")}, want: "bld-1"},
		{name: "a rollback is still rolling out", ref: selects(ran1), rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployUpdateInProgress, "", "bld-1"), before}, want: "bld-1"},
		{name: "a rollback failed", ref: selects(ran1), rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployUpdateFailed, "", "bld-1"), before}},
		{name: "a rollback whose deploy names no build", ref: selects(ran1), rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployLive, ran1, "")}, want: "bld-1"},
		{name: "a rollback to an image no build made", ref: selects("zot/own@sha256:9"), rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployLive, "zot/own@sha256:9", "")}},
		{name: "a Restart serves", ref: selects(ran2), rows: []store.Deploy{row(4, store.TriggerRestart, store.DeployLive, ran2, "bld-2")}},
		{name: "a standard deploy serves", rows: []store.Deploy{row(4, store.TriggerAPI, store.DeployLive, ran1, "bld-1")}},
		{name: "nothing is live", ref: selects(ran1)},
		{name: "a prebuilt image", ref: selects(ran1), rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployLive, ran1, "bld-1")},
			tweak: func(a *appv1alpha1.App) { a.Spec.Image, a.Spec.BuildSource = link, nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, a := selectedImageFixture(t, tc.ref, 4, func(a *appv1alpha1.App) {
				a.Labels[core.LabelTenant] = "tea-1"
				a.Spec.Image, a.Spec.BuildSource = "", &appv1alpha1.BuildSourceLink{Name: "tea-1-bds-src", Image: link}
				if tc.tweak != nil {
					tc.tweak(a)
				}
			})
			builds := map[string]store.CommitInfo{link: {BuildID: "bld-2"}, ran1: {BuildID: "bld-1"}}
			tr := &Tracker{Store: &linkedStore{liveStore: liveStore{live: tc.rows}, builds: builds}}
			linked := ""
			if tc.want != "" {
				linked = "bld-2"
			}
			if from, to, err := tr.ReplacedBuild(context.Background(), a); err != nil || from != tc.want || to != linked {
				t.Fatalf("ReplacedBuild = %q, %q, %v; want %q, %q", from, to, err, tc.want, linked)
			}
		})
	}

	_, a := selectedImageFixture(t, selects(ran1), 4, func(a *appv1alpha1.App) {
		a.Spec.Image, a.Spec.BuildSource = "", &appv1alpha1.BuildSourceLink{Image: link}
	})
	boom := errors.New("db down")
	if _, _, err := (&Tracker{Store: &liveStore{err: boom}}).ReplacedBuild(context.Background(), a); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	if from, to, err := (*Tracker)(nil).ReplacedBuild(context.Background(), a); from != "" || to != "" || err != nil {
		t.Fatalf("no deploy history: ReplacedBuild = %q, %q, %v; want nothing", from, to, err)
	}
}
