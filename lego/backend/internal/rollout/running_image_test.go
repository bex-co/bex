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
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// runningStore adds the bulk read of live deploys to liveStore's history.
type runningStore struct{ liveStore }

func (s *runningStore) LatestDeploysByApp(ctx context.Context, appIDs []string, statuses ...string) (map[string]store.Deploy, error) {
	rows, err := s.ListDeploys(ctx, appIDs[0], store.DeployFilter{Statuses: statuses})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return map[string]store.Deploy{appIDs[0]: rows[0]}, nil
}

// w34-routine/648: the image bex says a service runs is its live deploy's, and
// the one a standard deploy replaces is that one or the one the deploy in
// progress is putting live. Neither is the selection a canceled or failed
// deploy left on the App. TestPGServingImageNamesWhatRuns walks the ordinary
// cases on every surface; these are the ones it cannot set up.
func TestTheImageAServiceRuns(t *testing.T) {
	const (
		sha      = "sha256:9b2c0d6e3f4a5b6c7d8e9f00112233445566778899aabbccddeeff0011223344"
		digest   = "docker.io/library/busybox@" + sha
		earlier  = "docker.io/library/busybox:1.35"
		platform = "zot.bex-registry.svc:5000/tea-1/srv-web:gen-3@" + sha
	)
	live := func(d store.Deploy) store.Deploy {
		d.Generation, d.Status, d.ResolvedImage = 3, store.DeployLive, cmp.Or(d.ResolvedImage, d.Image)
		return d
	}
	ahead := func(status string) store.Deploy {
		return store.Deploy{Generation: 4, Trigger: store.TriggerAPI, Status: status, Image: overrideTag}
	}
	failed, rolling := ahead(store.DeployUpdateFailed), ahead(store.DeployUpdateInProgress)
	selected := &appv1alpha1.ReleaseConfigReference{Generation: 4, Image: overrideTag}
	standard := live(store.Deploy{Trigger: store.TriggerAPI, Image: savedTag, ResolvedImage: digest})
	restart := live(store.Deploy{Trigger: store.TriggerRestart, Image: digest, ResolvedImage: digest})
	pulledSaved := store.Deploy{Generation: 2, Status: store.DeployDeactivated, Image: savedTag, ResolvedImage: savedTag, ImageSHA: sha}
	repulled := store.Deploy{ID: "dep-2", Generation: 2, Status: store.DeployDeactivated, Image: savedTag, ResolvedImage: "docker.io/library/busybox@" + strings.Replace(sha, "9b2c", "7a1d", 1)}
	repulledLive := live(repulled)
	pullsEarlier := live(store.Deploy{ID: "dep-3", Trigger: store.TriggerRollback, RollbackOf: "dep-1", Image: savedTag, ResolvedImage: digest})
	for _, tc := range []struct {
		name     string
		ref      *appv1alpha1.ReleaseConfigReference
		rows     []store.Deploy
		tweak    func(*appv1alpha1.App)
		runs     string // "" for the saved image
		replaces string // what runs unless given
		rolling  bool
	}{
		{name: "a failed image deploy over the saved image", ref: selected, rows: []store.Deploy{failed, standard}},
		{name: "an image deploy in progress", ref: selected, rows: []store.Deploy{rolling, standard}, replaces: overrideTag, rolling: true},
		{name: "one the Override policy lets a new deploy end", ref: selected, rows: []store.Deploy{rolling, live(store.Deploy{Image: earlier})}, runs: earlier,
			tweak: func(a *appv1alpha1.App) {
				a.Labels[appv1alpha1.LabelOverlappingDeployPolicy] = appv1alpha1.OverlappingDeployPolicyOverride
			}},
		{name: "a deploy that only waits", ref: selected, rows: []store.Deploy{{Status: store.DeployQueued, OverlapPending: true, Image: overrideTag}, standard}},
		{name: "a Restart of the saved tag's digest", ref: selected, rows: []store.Deploy{failed, restart, pulledSaved}},
		{name: "a Restart of an image deploy that sent the digest the saved tag had", ref: selected, runs: digest,
			rows: []store.Deploy{failed, restart, {Generation: 2, Status: store.DeployDeactivated, Trigger: store.TriggerAPI, Image: digest, ResolvedImage: digest}, pulledSaved}},
		{name: "a digest an image deploy sent, which the saved tag had", ref: selected, runs: digest,
			rows: []store.Deploy{failed, live(store.Deploy{Trigger: store.TriggerAPI, Image: digest}), pulledSaved}},
		{name: "a Restart of another image's digest", ref: selected, rows: []store.Deploy{failed, restart}, runs: digest},
		{name: "a rollback to another tag", ref: selected, runs: "docker.io/library/busybox@" + sha,
			rows: []store.Deploy{failed, live(store.Deploy{Trigger: store.TriggerRollback, RollbackOf: "dep-1", Image: earlier, ResolvedImage: earlier, ImageSHA: sha})}},
		{name: "a rollback to an older digest of the saved tag", ref: selected,
			rows: []store.Deploy{failed, live(store.Deploy{Trigger: store.TriggerRollback, RollbackOf: "dep-1", Image: savedTag, ResolvedImage: digest})}},
		{name: "a rollback to an earlier pull of the saved tag", ref: selected, replaces: digest,
			rows: []store.Deploy{failed, pullsEarlier, repulled, pulledSaved}},
		{name: "a rollback to an earlier pull that is rolling out", ref: selected, replaces: digest, rolling: true,
			rows: []store.Deploy{{ID: "dep-4", Generation: 4, Trigger: store.TriggerRollback, RollbackOf: "dep-1", Status: store.DeployUpdateInProgress, Image: savedTag, ResolvedImage: digest}, repulledLive, pulledSaved}},
		{name: "a Restart of that rollback that is rolling out", ref: selected, replaces: digest, rolling: true,
			rows: []store.Deploy{{ID: "dep-4", Generation: 4, Trigger: store.TriggerRestart, Status: store.DeployUpdateInProgress, Image: digest}, pullsEarlier, repulled, pulledSaved}},
		{name: "a rollback to the last pull of the saved tag", ref: selected,
			rows: []store.Deploy{failed, pullsEarlier, {Generation: 2, Status: store.DeployDeactivated, Trigger: store.TriggerAPI, Image: earlier, ResolvedImage: earlier}, pulledSaved, repulled}},
		{name: "a Restart of an earlier pull, before the tag is pulled again", ref: selected, rows: []store.Deploy{failed, restart, pulledSaved, repulled}},
		{name: "a failed standard deploy over an image deploy", rows: []store.Deploy{{Generation: 4, Status: store.DeployUpdateFailed, Image: savedTag}, live(store.Deploy{Image: overrideTag})}, runs: overrideTag},
		{name: "a build from before the service ran an image", rows: []store.Deploy{failed, live(store.Deploy{Image: platform, ResolvedImage: platform})}, ref: selected},
		{name: "nothing is live", ref: selected, rows: []store.Deploy{failed}, tweak: func(a *appv1alpha1.App) { a.Status.ActiveRevision = "" }},
		{name: "an image saved since the live deploy", rows: []store.Deploy{live(store.Deploy{Image: earlier})}, runs: earlier, tweak: func(a *appv1alpha1.App) {
			a.Status.ActiveRevision = "rev-4"
			a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] = "5"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, a := selectedImageFixture(t, tc.ref, 3, tc.tweak)
			ctx, tr := context.Background(), &Tracker{Store: &runningStore{liveStore{live: tc.rows}}}
			runs, ok := ServingImage(a)
			if !ok {
				images, err := tr.RunningImages(ctx, []*appv1alpha1.App{a})
				if err != nil {
					t.Fatal(err)
				}
				runs = images["srv-web"]
			}
			if runs != tc.runs {
				t.Errorf("it runs %q, want %q", runs, tc.runs)
			}
			want := tc.replaces
			if want == "" {
				want = tc.runs
			}
			if image, rolling, err := tr.ReplacedImage(ctx, a); err != nil || image != want || rolling != tc.rolling {
				t.Errorf("ReplacedImage = %q, %v, %v; want %q, %v", image, rolling, err, want, tc.rolling)
			}
		})
	}

	_, a := selectedImageFixture(t, selected, 3, nil)
	boom := errors.New("db down")
	broken := &Tracker{Store: &runningStore{liveStore{err: boom}}}
	if _, err := broken.RunningImages(context.Background(), []*appv1alpha1.App{a}); !errors.Is(err, boom) {
		t.Errorf("RunningImages: err = %v, want %v", err, boom)
	}
	if _, _, err := broken.ReplacedImage(context.Background(), a); !errors.Is(err, boom) {
		t.Errorf("ReplacedImage: err = %v, want %v", err, boom)
	}
}

// w34-routine/644: a standard deploy, such as a Blueprint sync's, moves a
// linked service off the build it runs, or the deploy in progress is putting
// live, so the sync's plan names that build and the link's. A Restart of the
// link's build moves nothing, and neither does a rollback that failed.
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
		rolls bool   // it is still rolling out
	}{
		{name: "a rollback serves", ref: selects(ran1), rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployLive, ran1, "bld-1")}, want: "bld-1"},
		{name: "a rollback is still rolling out", ref: selects(ran1), rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployUpdateInProgress, "", "bld-1"), before}, want: "bld-1", rolls: true},
		{name: "a rollback failed", ref: selects(ran1), rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployUpdateFailed, "", "bld-1"), before}},
		{name: "a rollback whose deploy names no build", ref: selects(ran1), rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployLive, ran1, "")}, want: "bld-1"},
		{name: "a rollback to an image no build made", ref: selects("zot/own@sha256:9"), rows: []store.Deploy{row(4, store.TriggerRollback, store.DeployLive, "zot/own@sha256:9", "")}},
		{name: "a Restart serves", ref: selects(ran2), rows: []store.Deploy{row(4, store.TriggerRestart, store.DeployLive, ran2, "bld-2")}},
		{name: "a standard deploy serves", rows: []store.Deploy{row(4, store.TriggerAPI, store.DeployLive, ran2, "bld-2")}},
		{name: "a standard deploy failed over a rollback", want: "bld-1",
			rows: []store.Deploy{row(4, store.TriggerAPI, store.DeployUpdateFailed, "", "bld-2"), row(3, store.TriggerRollback, store.DeployLive, ran1, "bld-1")}},
		{name: "a standard deploy rolls out over a rollback",
			rows: []store.Deploy{row(4, store.TriggerAPI, store.DeployUpdateInProgress, "", "bld-2"), row(3, store.TriggerRollback, store.DeployLive, ran1, "bld-1")}},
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
			if from, to, rolling, err := tr.ReplacedBuild(context.Background(), a); err != nil || from != tc.want || to != linked || rolling != tc.rolls {
				t.Fatalf("ReplacedBuild = %q, %q, %v, %v; want %q, %q, %v", from, to, rolling, err, tc.want, linked, tc.rolls)
			}
		})
	}

	_, a := selectedImageFixture(t, selects(ran1), 4, func(a *appv1alpha1.App) {
		a.Spec.Image, a.Spec.BuildSource = "", &appv1alpha1.BuildSourceLink{Image: link}
	})
	boom := errors.New("db down")
	if _, _, _, err := (&Tracker{Store: &liveStore{err: boom}}).ReplacedBuild(context.Background(), a); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	if from, to, _, err := (*Tracker)(nil).ReplacedBuild(context.Background(), a); from != "" || to != "" || err != nil {
		t.Fatalf("no deploy history: ReplacedBuild = %q, %q, %v; want nothing", from, to, err)
	}
}

// w34-routine/650, w34-routine/651: a standard deploy of a service built from
// its own repository takes a rollback, or a commit someone chose, out of
// service, so a sync's plan names the commit it runs.
// TestPGABlueprintPlanNamesTheCommitItMovesOff walks the ordinary cases; these
// are the ones it cannot set up, or that name nothing.
func TestReplacedCommit(t *testing.T) {
	ids := 1
	row := func(trigger, status, commit string) store.Deploy {
		ids++
		d := store.Deploy{ID: fmt.Sprint("dep-", ids), Generation: 3, Trigger: trigger, Status: status, Commit: commit, ResolvedImage: "zot/web@sha256:" + commit}
		switch trigger {
		case store.TriggerRollback:
			d.RollbackOf = "dep-1"
		case store.TriggerRestart:
		default:
			d.Repo = "https://github.com/acme/web"
		}
		return d
	}
	chosen := func(status, commit string) store.Deploy {
		d := row(store.TriggerAPI, status, commit)
		d.CommitChosen = true
		return d
	}
	// deploy_only: an API deploy of a stored build.
	stored := func(status, commit string) store.Deploy {
		d := row(store.TriggerAPI, status, commit)
		d.Repo, d.Image = "", d.ResolvedImage
		return d
	}
	live, gone, rolling, failed := store.DeployLive, store.DeployDeactivated, store.DeployUpdateInProgress, store.DeployUpdateFailed
	built := row(store.TriggerAPI, gone, "b")
	first := row(store.TriggerAPI, gone, "a")
	override := func(a *appv1alpha1.App) {
		a.Labels[appv1alpha1.LabelOverlappingDeployPolicy] = appv1alpha1.OverlappingDeployPolicyOverride
	}
	for _, tc := range []struct {
		name  string
		rows  []store.Deploy // the newest first
		tweak func(*appv1alpha1.App)
		want  string // the commit replaced; "" for none
		rolls bool
	}{
		{name: "a rollback serves", rows: []store.Deploy{row(store.TriggerRollback, live, "a"), built, first}, want: "a"},
		{name: "a second rollback serves", rows: []store.Deploy{row(store.TriggerRollback, live, "a"), row(store.TriggerRollback, gone, "0"), built, first}, want: "a"},
		{name: "a rollback that undid another", rows: []store.Deploy{row(store.TriggerRollback, live, "b"), row(store.TriggerRollback, gone, "a"), built, first}},
		{name: "a rollback to an earlier deploy of the same commit", rows: []store.Deploy{row(store.TriggerRollback, live, "b"), built, row(store.TriggerAPI, gone, "b")}},
		{name: "a rollback to a prebuilt image", rows: []store.Deploy{row(store.TriggerRollback, live, ""), built}},
		{name: "a rollback the Override policy lets the deploy end", rows: []store.Deploy{row(store.TriggerRollback, rolling, "a"), row(store.TriggerAPI, live, "b"), first}, tweak: override},
		{name: "a deploy over it was canceled", rows: []store.Deploy{row(store.TriggerAPI, store.DeployCanceled, "c"), row(store.TriggerRollback, live, "a"), built, first}, want: "a"},
		{name: "one that is live under that policy", rows: []store.Deploy{row(store.TriggerAPI, rolling, "c"), row(store.TriggerRollback, live, "a"), built, first}, tweak: override, want: "a"},
		{name: "a saved change rolls out over a rollback", rows: []store.Deploy{row(store.TriggerSettingsChange, rolling, "a"), row(store.TriggerRollback, live, "a"), built, first}, want: "a", rolls: true},
		{name: "a saved change that shipped a failed deploy's commit over a rollback",
			rows: []store.Deploy{row(store.TriggerSettingsChange, live, "c"), row(store.TriggerAPI, failed, "c"), row(store.TriggerRollback, gone, "a"), built, first}},
		{name: "a saved change after a rollback that a deploy ended", rows: []store.Deploy{row(store.TriggerConfigChange, live, "b"), row(store.TriggerAPI, gone, "b"), row(store.TriggerRollback, gone, "a"), built, first}},
		{name: "a deploy of an earlier commit", rows: []store.Deploy{row(store.TriggerAPI, live, "a"), built, first}},
		{name: "nothing is live", rows: []store.Deploy{row(store.TriggerAPI, failed, "a")}},
		{name: "a chosen commit serves", rows: []store.Deploy{chosen(live, "a"), built, first}, want: "a"},
		{name: "a chosen commit the service never built before", rows: []store.Deploy{chosen(live, "c"), built, first}, want: "c"},
		{name: "a chosen commit rolls out", rows: []store.Deploy{chosen(rolling, "a"), row(store.TriggerAPI, live, "b"), first}, want: "a", rolls: true},
		{name: "a chosen commit that failed", rows: []store.Deploy{chosen(failed, "a"), row(store.TriggerAPI, live, "b"), first}},
		{name: "a chosen commit that was canceled", rows: []store.Deploy{chosen(store.DeployCanceled, "a"), row(store.TriggerAPI, live, "b"), first}},
		{name: "a chosen commit that only waits", rows: []store.Deploy{{Status: store.DeployQueued, OverlapPending: true, Deferred: true, CommitChosen: true}, row(store.TriggerNewCommit, rolling, "c"), built}},
		{name: "a chosen commit behind a deploy that ends it", rows: []store.Deploy{row(store.TriggerAPI, rolling, "c"), chosen(live, "a"), built}},
		{name: "the commit the service built last, chosen", rows: []store.Deploy{chosen(live, "b"), built, first}},
		{name: "a second chosen commit", rows: []store.Deploy{chosen(live, "a"), chosen(gone, "0"), built, first}, want: "a"},
		{name: "a Restart of a chosen commit", rows: []store.Deploy{row(store.TriggerRestart, live, "a"), chosen(gone, "a"), built}, want: "a"},
		{name: "a saved change over a chosen commit", rows: []store.Deploy{row(store.TriggerSettingsChange, rolling, "a"), chosen(live, "a"), built}, want: "a", rolls: true},
		{name: "a saved change that shipped a failed deploy's chosen commit", rows: []store.Deploy{row(store.TriggerSettingsChange, live, "a"), chosen(failed, "a"), row(store.TriggerAPI, gone, "b")}, want: "a"},
		{name: "a saved change after a chosen commit that failed", rows: []store.Deploy{row(store.TriggerConfigChange, live, "b"), chosen(failed, "a"), row(store.TriggerAPI, gone, "b")}},
		{name: "a rollback over a saved change that shipped a push whose place it took",
			rows: []store.Deploy{row(store.TriggerRollback, live, "b"), row(store.TriggerConfigChange, gone, "c"), row(store.TriggerNewCommit, store.DeployCanceled, ""), built}, want: "b"},
		{name: "a rollback over a saved change that shipped a failed push",
			rows: []store.Deploy{row(store.TriggerRollback, live, "b"), row(store.TriggerSettingsChange, gone, "c"), row(store.TriggerNewCommit, failed, "c"), built}, want: "b"},
		{name: "a saved change that shipped a push whose place it took", rows: []store.Deploy{row(store.TriggerConfigChange, live, "c"), built}},
		{name: "a stored build of a rollback", rows: []store.Deploy{stored(live, "a"), row(store.TriggerRollback, gone, "a"), built, first}, want: "a"},
		{name: "a stored build of a chosen commit", rows: []store.Deploy{stored(rolling, "a"), chosen(live, "a"), built}, want: "a", rolls: true},
		{name: "a stored build of the branch", rows: []store.Deploy{stored(live, "b"), built, first}},
		{name: "the platform's rebuild of a rollback", rows: []store.Deploy{row(store.TriggerDeployedByRender, live, "a"), row(store.TriggerRollback, gone, "a"), built, first}, want: "a"},
		{name: "the platform's rebuild of a chosen commit", rows: []store.Deploy{row(store.TriggerDeployedByRender, live, "a"), chosen(gone, "a"), built}, want: "a"},
		{name: "the platform's rebuild of the branch", rows: []store.Deploy{row(store.TriggerDeployedByRender, live, "b"), built, first}},
		{name: "a prebuilt image", rows: []store.Deploy{row(store.TriggerRollback, live, "a"), built, first}, tweak: func(a *appv1alpha1.App) { a.Spec.Image, a.Spec.Repo = savedTag, "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, a := selectedImageFixture(t, nil, 3, func(a *appv1alpha1.App) {
				a.Spec.Image, a.Spec.Repo = "", "https://github.com/acme/web"
				if tc.tweak != nil {
					tc.tweak(a)
				}
			})
			if commit, rolls, err := (&Tracker{Store: &liveStore{live: tc.rows}}).ReplacedCommit(context.Background(), a); err != nil || commit != tc.want || rolls != tc.rolls {
				t.Fatalf("ReplacedCommit = %q, %v, %v; want %q, %v", commit, rolls, err, tc.want, tc.rolls)
			}
		})
	}

	_, a := selectedImageFixture(t, nil, 3, func(a *appv1alpha1.App) { a.Spec.Image, a.Spec.Repo = "", "https://github.com/acme/web" })
	boom := errors.New("db down")
	if _, _, err := (&Tracker{Store: &liveStore{err: boom}}).ReplacedCommit(context.Background(), a); !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
	}
	if commit, _, err := (*Tracker)(nil).ReplacedCommit(context.Background(), a); commit != "" || err != nil {
		t.Errorf("no deploy history: ReplacedCommit = %q, %v; want nothing", commit, err)
	}
}
