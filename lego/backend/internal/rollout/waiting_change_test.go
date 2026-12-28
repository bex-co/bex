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
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// waitingStore is liveStore with PGStore's waiting deploys: waiting is the
// request of the one that waits already, and idle says nothing is in flight.
type waitingStore struct {
	liveStore
	waiting store.DeferredRequest
	idle    bool
	openErr error
	opened  []store.Deploy
	runs    []store.DeferredRequest
	named   []string // each opened deploy's updated property
}

func (s *waitingStore) CreateDeferredDeploy(ctx context.Context, d store.Deploy, req store.DeferredRequest) (store.Deploy, bool, error) {
	if s.idle || s.openErr != nil {
		return store.Deploy{}, false, s.openErr
	}
	d.ID = "dep-waiting"
	s.opened, s.runs, s.named = append(s.opened, d), append(s.runs, req), append(s.named, store.DeployUpdatedProperty(ctx))
	return d, true, nil
}

func (s *waitingStore) CancelDeferredDeploy(context.Context, string, string, store.DeployCanceler) (bool, error) {
	return true, nil
}

func (s *waitingStore) WaitingRequest(context.Context, string) (store.DeferredRequest, error) {
	return s.waiting, nil
}

// rollingBack is the history while the rollback of rolledBackService still
// rolls out over badDeploy.
var rollingBack = []store.Deploy{as(rolledBack, inStatus(store.DeployUpdateInProgress)), as(badDeploy, inStatus(store.DeployLive)), goodDeploy}

// w34-routine/649: a change saved while a rollback rolls out is saved, and its
// deploy waits: which build it runs is decided by how the rollback ends. The
// waiting deploy records what it has to do then, with what the deploy it
// replaces had to. Any other change releases at once.
func TestASavedChangeWaitsForTheRollbackAhead(t *testing.T) {
	const released = store.SavedChange("released")
	pending := func(generation string) func(*appv1alpha1.App) {
		return func(a *appv1alpha1.App) { a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] = generation }
	}
	for _, tc := range []struct {
		name    string
		rows    []store.Deploy // rollingBack when nil
		tweak   func(*appv1alpha1.App)
		trigger string // settings_change when empty
		save    string // the savedSettings row, a shutdown delay when empty
		waiting store.DeferredRequest
		want    store.SavedChange
	}{
		{name: "a setting that builds nothing", want: store.SavedChangeReruns},
		{name: "a start command", save: "start command", want: store.SavedChangeStarts},
		{name: "a build command", save: "build command", want: store.SavedChangeBuilds},
		{name: "a start command with a build command", save: "both commands", want: store.SavedChangeBuilds},
		{name: "a variable a native build bakes in", trigger: store.TriggerConfigChange, save: "variable", want: store.SavedChangeBuilds},
		{name: "a static site's build command", tweak: func(a *appv1alpha1.App) { staticSite(a); a.Spec.ReleaseConfig.StaticPrefix = "ws/web/rev-1/" }, save: "build command", want: store.SavedChangeBuilds},
		{name: "a rollback the operator has not adopted", want: store.SavedChangeReruns,
			tweak: func(a *appv1alpha1.App) { a.Status.ReleaseGeneration, a.Status.SelectedReleaseGeneration = 3, 0 }},

		{name: "over a build command saved for the next deploy", want: store.SavedChangeBuilds,
			tweak: holding(func(s *appv1alpha1.AppSpec) { s.BuildCommand = "npm run build" })},
		{name: "in place of a setting that waits", tweak: pending("5"), waiting: store.DeferredRequest{ServedBuild: true, HeldAt: 5}, want: store.SavedChangeReruns},
		{name: "in place of a start command that waits", tweak: pending("5"), want: store.SavedChangeStarts,
			waiting: store.DeferredRequest{ServedBuild: true, SavedChange: store.SavedChangeStarts, HeldAt: 5}},
		{name: "in place of a build command that waits", tweak: pending("5"), save: "start command", want: store.SavedChangeBuilds,
			waiting: store.DeferredRequest{ServedBuild: true, SavedChange: store.SavedChangeBuilds, HeldAt: 5}},
		{name: "in place of a setting that waits, over a later one saved for the next deploy", tweak: pending("5"), want: store.SavedChangeBuilds,
			waiting: store.DeferredRequest{ServedBuild: true, HeldAt: 4}},

		{name: "an environment save, which waits by itself", trigger: store.TriggerConfigChange, save: "environment", want: released},
		{name: "behind a Restart", want: released,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployUpdateInProgress), func(d *store.Deploy) { d.Trigger, d.RollbackOf = store.TriggerRestart, "" }), rollingBack[1]}},
		{name: "behind a rollback to the build that is live", want: released,
			tweak: func(a *appv1alpha1.App) { a.Spec.ReleaseConfig.Image = badImage }},
		{name: "after the rollback went live", rows: []store.Deploy{rolledBack, badDeploy, goodDeploy}, want: released},
		{name: "after the rollback failed", rows: []store.Deploy{as(rolledBack, inStatus(store.DeployUpdateFailed)), rollingBack[1]}, want: released},
		{name: "behind a release that waits for the rollback", want: released,
			rows:  append([]store.Deploy{{ID: "dep-next", Status: store.DeployQueued, Generation: 5, OverlapPending: true}}, rollingBack...),
			tweak: func(a *appv1alpha1.App) { a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "5" }},
		{name: "over a branch saved for the next deploy", save: "build command", want: released,
			tweak: holding(func(s *appv1alpha1.AppSpec) { s.Branch, s.BuildCommit = "next", "" })},
		{name: "under the Override policy", want: released,
			tweak: func(a *appv1alpha1.App) {
				a.Labels[appv1alpha1.LabelOverlappingDeployPolicy] = appv1alpha1.OverlappingDeployPolicyOverride
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl, a := rolledBackService(t, tc.tweak)
			stamped := a.Annotations[appv1alpha1.AnnotationReleaseGeneration]
			rows := tc.rows
			if rows == nil {
				rows = rollingBack
			}
			ds := &waitingStore{liveStore: liveStore{live: rows}, waiting: tc.waiting}
			ctx, opened := WithOpenedDeploy(context.Background())
			save, trigger := cmp.Or(tc.save, "shutdown delay"), cmp.Or(tc.trigger, store.TriggerSettingsChange)
			if err := (&Tracker{Store: ds, AdoptionWait: -1}).PatchLocked(ctx, cl, a, trigger, savedSettings[save]); err != nil {
				t.Fatal(err)
			}
			stored := &appv1alpha1.App{}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(a), stored); err != nil {
				t.Fatal(err)
			}
			if tc.want == released {
				if len(ds.opened) != 0 || len(ds.created) != 1 || stored.Annotations[appv1alpha1.AnnotationReleaseGeneration] != "6" {
					t.Fatalf("waiting deploys %+v, releases %+v; want one release", ds.opened, ds.created)
				}
				return
			}
			if len(ds.created) != 0 || len(ds.opened) != 1 || ds.opened[0].Trigger != trigger || opened().ID != "dep-waiting" {
				t.Fatalf("waiting deploys %+v, releases %+v; want one waiting", ds.opened, ds.created)
			}
			if got, want := ds.runs[0], (store.DeferredRequest{ServedBuild: true, SavedChange: tc.want, HeldAt: 6}); got != want {
				t.Errorf("it runs %+v, want %+v", got, want)
			}
			// The change is saved, and nothing released it.
			if stored.Annotations[appv1alpha1.AnnotationReleaseGeneration] != stamped || !holdsSave(stored, nil) ||
				stored.Spec.BuildCommit != badCommit || stored.Spec.ReleaseConfig.Generation != 4 {
				t.Errorf("the App carries %v and %+v, want the change held", stored.Annotations, stored.Spec.ReleaseConfig)
			}
			unadopted := a.Status.ReleaseGeneration < 4
			if rec, err := appv1alpha1.RequestedReleaseOf(stored); err != nil || (rec != nil) != unadopted {
				t.Errorf("the rollback's own spec is recorded: %+v, %v; want %v", rec, err, unadopted)
			}
			if name := map[bool]string{true: "Max shutdown delay"}[save == "shutdown delay"]; name != "" && ds.named[0] != name {
				t.Errorf("the deploy names %q, want %q", ds.named[0], name)
			}
		})
	}
}

// w7/m1097: a change saved while a deploy of code waits takes that one's place at
// the row level, where the store hands it the code, whatever is ahead and under
// either policy. A release of its own would cancel the code. A change of
// repository or branch builds another source, so it releases at once, and a
// Blueprint sync brings the branch's latest commit itself.
func TestASavedChangeTakesThePlaceOfWaitingCode(t *testing.T) {
	behind := []store.Deploy{{ID: "dep-ahead", Status: store.DeployUpdateInProgress, Generation: 4}, goodDeploy}
	for _, tc := range []struct {
		name, trigger string
		waiting       store.DeferredRequest
		tweak         func(*appv1alpha1.App)
		mutate        func(*appv1alpha1.App) error
		waits         bool
	}{
		{name: "a setting", waiting: store.DeferredRequest{ShipsCode: true}, waits: true},
		{name: "a group's change", trigger: store.TriggerConfigChange, waiting: store.DeferredRequest{ShipsCode: true}, waits: true},
		{name: "a setting under the Override policy", waiting: store.DeferredRequest{ShipsCode: true}, waits: true, tweak: func(a *appv1alpha1.App) {
			a.Labels[appv1alpha1.LabelOverlappingDeployPolicy] = appv1alpha1.OverlappingDeployPolicyOverride
		}},
		{name: "behind a Restart that waits"},
		{name: "a branch", waiting: store.DeferredRequest{ShipsCode: true}, mutate: func(a *appv1alpha1.App) error {
			a.Spec.Branch, a.Spec.BuildCommit = "next", ""
			return nil
		}},
		{name: "a Blueprint sync", trigger: store.TriggerBlueprintSync, waiting: store.DeferredRequest{ShipsCode: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl, a := rolledBackService(t, func(a *appv1alpha1.App) {
				a.Spec.ReleaseConfig = nil
				if tc.tweak != nil {
					tc.tweak(a)
				}
			})
			mutate := tc.mutate
			if mutate == nil {
				mutate = savedSettings["shutdown delay"]
			}
			ds := &waitingStore{liveStore: liveStore{live: behind}, waiting: tc.waiting}
			if err := (&Tracker{Store: ds, AdoptionWait: -1}).PatchLocked(context.Background(), cl, a, cmp.Or(tc.trigger, store.TriggerSettingsChange), mutate); err != nil {
				t.Fatal(err)
			}
			if waits := len(ds.opened) == 1 && len(ds.created) == 0 && holdsSave(a, nil); waits != tc.waits || len(ds.opened)+len(ds.created) != 1 {
				t.Fatalf("waiting deploys %+v, releases %+v; want it waiting: %v", ds.opened, ds.created, tc.waits)
			}
		})
	}
}

// w7/118: a setting saved while a deploy that selected nothing is in progress
// waits for it too, and its deploy ships that one's code if it fails. It
// releases at once where no other build could run, or none is left open.
func TestASettingWaitsForTheStandardDeployAhead(t *testing.T) {
	push := store.Deploy{ID: "dep-push", Status: store.DeployUpdateInProgress, Generation: 4, Commit: badCommit}
	live := as(goodDeploy, inStatus(store.DeployLive))
	for _, tc := range []struct {
		name  string
		rows  []store.Deploy
		tweak func(*appv1alpha1.App)
		waits bool
	}{
		{name: "behind a push", rows: []store.Deploy{push, live}, waits: true},
		{name: "behind a service's first deploy", rows: []store.Deploy{push}},
		{name: "behind nothing", rows: []store.Deploy{live}},
		{name: "in place of a release that waits for the push", rows: []store.Deploy{{ID: "dep-next", Status: store.DeployQueued, Generation: 5, OverlapPending: true}, push, live}},
		{name: "under the Override policy", rows: []store.Deploy{push, live}, tweak: func(a *appv1alpha1.App) {
			a.Labels[appv1alpha1.LabelOverlappingDeployPolicy] = appv1alpha1.OverlappingDeployPolicyOverride
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl, a := rolledBackService(t, func(a *appv1alpha1.App) {
				a.Spec.ReleaseConfig = nil
				if tc.tweak != nil {
					tc.tweak(a)
				}
			})
			ds := &waitingStore{liveStore: liveStore{live: tc.rows}}
			if err := (&Tracker{Store: ds, AdoptionWait: -1}).PatchLocked(context.Background(), cl, a, store.TriggerSettingsChange, savedSettings["shutdown delay"]); err != nil {
				t.Fatal(err)
			}
			if waits := len(ds.opened) == 1; waits != tc.waits || len(ds.opened)+len(ds.created) != 1 {
				t.Fatalf("waiting deploys %+v, releases %+v; want it waiting: %v", ds.opened, ds.created, tc.waits)
			}
			if tc.waits && !ds.runs[0].ShipsFailed {
				t.Errorf("it runs %+v, want the push's code if that fails", ds.runs[0])
			}
		})
	}
}

// w7/118: when the push it waited for failed, a setting reruns the build the
// push made, and builds its commit only when it made none.
func TestAWaitingSettingShipsTheFailedPush(t *testing.T) {
	const pushImage = "registry.test/web@sha256:3333"
	push := store.Deploy{ID: "dep-push", Status: store.DeployUpdateFailed, Generation: 4, Commit: badCommit}
	live := as(goodDeploy, inStatus(store.DeployLive))
	for _, tc := range []struct {
		name, status, artifact string
		reruns                 string
		commit                 string
	}{
		{name: "its rollout failed", status: store.DeployUpdateFailed, artifact: "push", reruns: pushImage, commit: badCommit},
		{name: "its build failed", status: store.DeployBuildFailed, artifact: "live", commit: badCommit},
		{name: "it was canceled", status: store.DeployCanceled, artifact: "push", reruns: goodImage, commit: goodCommit},
		{name: "it went live", status: store.DeployLive, artifact: "push", reruns: pushImage, commit: badCommit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl, a := rolledBackService(t, func(a *appv1alpha1.App) {
				holding(func(*appv1alpha1.AppSpec) {})(a)
				a.Spec.ReleaseConfig = nil
				a.Status.ReleaseGeneration, a.Status.ReleaseArtifactFingerprint = 4, "push"
				a.Status.ArtifactFingerprint, a.Status.ArtifactImage = tc.artifact, pushImage
			})
			ahead := as(push, inStatus(tc.status))
			if tc.status == store.DeployLive {
				ahead.ResolvedImage = pushImage
			}
			ds := &waitingStore{liveStore: liveStore{live: []store.Deploy{ahead, live}, fakeDeployStore: fakeDeployStore{prior: store.CommitInfo{Hash: badCommit}}}}
			req := store.DeferredRequest{ServedBuild: true, ShipsFailed: true, HeldAt: 5}
			if err := (&Tracker{Store: ds, AdoptionWait: -1}).DeploySavedChange(context.Background(), cl, a, store.TriggerSettingsChange, req); err != nil {
				t.Fatal(err)
			}
			selected := ""
			if ref := a.Spec.ReleaseConfig; ref != nil {
				selected = ref.Image
			}
			if selected != tc.reruns || len(ds.created) != 1 || ds.created[0].Commit != tc.commit || a.Spec.BuildCommit != badCommit {
				t.Errorf("it selects %q, pins %q and opens %+v; want %q naming %s", selected, a.Spec.BuildCommit, ds.created, tc.reruns, tc.commit)
			}
		})
	}
}

// A waiting change chooses its build when it runs, from what the deploy ahead
// left: the rollback's when it went live, else the one still live, and a build
// of that one's commit when it has to build.
func TestAWaitingChangeRunsWhatTheRollbackLeft(t *testing.T) {
	own := store.Deploy{ID: "dep-waiting", Status: store.DeployQueued, Trigger: store.TriggerSettingsChange, OverlapPending: true, Deferred: true}
	wentLive := []store.Deploy{own, rolledBack, badDeploy, goodDeploy}
	canceled := []store.Deploy{own, as(rolledBack, inStatus(store.DeployCanceled)), as(badDeploy, inStatus(store.DeployLive)), goodDeploy}
	failed := []store.Deploy{own, as(rolledBack, inStatus(store.DeployUpdateFailed)), as(badDeploy, inStatus(store.DeployLive)), goodDeploy}
	unnamed := []store.Deploy{own, as(rolledBack, inStatus(store.DeployCanceled)), as(badDeploy, inStatus(store.DeployLive), func(d *store.Deploy) { d.Commit = "" }), goodDeploy}
	// The change waited at generation 5, which holds it.
	unchanged := holding(func(*appv1alpha1.AppSpec) {})
	for _, tc := range []struct {
		name   string
		rows   []store.Deploy
		tweak  func(*appv1alpha1.App)
		change store.SavedChange
		heldAt int64 // 5 when zero
		reruns string
		pin    string
		row    string
	}{
		{name: "a setting, after it went live", rows: wentLive, reruns: goodImage, pin: badCommit, row: goodCommit},
		{name: "a setting, after it was canceled", rows: canceled, reruns: badImage, pin: badCommit, row: badCommit},
		{name: "a setting, after it failed", rows: failed, reruns: badImage, pin: badCommit, row: badCommit},
		{name: "a setting, on a live build that names no commit", rows: unnamed, reruns: badImage, pin: badCommit, row: noCommit},
		{name: "a start command, after it went live", rows: wentLive, change: store.SavedChangeStarts, reruns: goodImage, pin: badCommit, row: goodCommit},
		{name: "a start command, after it was canceled", rows: canceled, change: store.SavedChangeStarts, reruns: badImage, pin: badCommit, row: badCommit},
		{name: "a start command with another runtime", rows: canceled, change: store.SavedChangeStarts, pin: badCommit, row: badCommit,
			tweak: holding(func(s *appv1alpha1.AppSpec) { s.Runtime = "python" })},
		{name: "a build, after it went live", rows: wentLive, change: store.SavedChangeBuilds, pin: goodCommit, row: goodCommit},
		{name: "a build, after it was canceled", rows: canceled, change: store.SavedChangeBuilds, pin: badCommit, row: badCommit},
		{name: "a build, after it failed", rows: failed, change: store.SavedChangeBuilds, pin: badCommit, row: badCommit},
		{name: "a build, with a branch saved while it waited", rows: canceled, change: store.SavedChangeBuilds, heldAt: 4, pin: "", row: noCommit,
			tweak: holding(func(s *appv1alpha1.AppSpec) { s.Branch, s.BuildCommit = "next", "" })},
		{name: "a build of a service that pinned no commit", rows: wentLive, change: store.SavedChangeBuilds, pin: goodCommit, row: goodCommit,
			tweak: holding(func(s *appv1alpha1.AppSpec) { s.BuildCommit = "" })},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tweak := tc.tweak
			if tweak == nil {
				tweak = unchanged
			}
			cl, a := rolledBackService(t, tweak)
			ds := &waitingStore{liveStore: liveStore{live: tc.rows, fakeDeployStore: fakeDeployStore{prior: store.CommitInfo{Hash: goodCommit}}}}
			req := store.DeferredRequest{ServedBuild: true, SavedChange: tc.change, HeldAt: cmp.Or(tc.heldAt, 5)}
			if err := (&Tracker{Store: ds, AdoptionWait: -1}).DeploySavedChange(context.Background(), cl, a, store.TriggerSettingsChange, req); err != nil {
				t.Fatal(err)
			}
			selected := ""
			if ref := a.Spec.ReleaseConfig; ref.Generation == 6 {
				selected = ref.Image
			}
			if selected != tc.reruns || a.Spec.BuildCommit != tc.pin {
				t.Errorf("it selects %q and pins %q, want %q and %q", selected, a.Spec.BuildCommit, tc.reruns, tc.pin)
			}
			if len(ds.opened) != 0 || len(ds.created) != 1 || cmp.Or(ds.created[0].Commit, noCommit) != tc.row || ds.created[0].Image != tc.reruns {
				t.Errorf("deploy rows %+v (waiting %+v), want one naming commit %s and image %q", ds.created, ds.opened, tc.row, tc.reruns)
			}
			if holdsSave(a, nil) {
				t.Error("the change is still held")
			}
		})
	}

	for name, tc := range map[string]struct {
		rows  []store.Deploy
		tweak func(*appv1alpha1.App)
	}{
		"a suspended service":         {canceled, func(a *appv1alpha1.App) { a.Spec.Suspended = true }},
		"a service with nothing live": {[]store.Deploy{own}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			cl, a := rolledBackService(t, tc.tweak)
			ds := &waitingStore{liveStore: liveStore{live: tc.rows}}
			err := (&Tracker{Store: ds}).DeploySavedChange(context.Background(), cl, a, store.TriggerSettingsChange, store.DeferredRequest{ServedBuild: true})
			if !errors.Is(err, core.ErrConflict) || len(ds.created) != 0 {
				t.Fatalf("DeploySavedChange = %v with deploys %+v, want a conflict and none", err, ds.created)
			}
		})
	}
}

// The rollback can end while the change is being written: nothing is left to
// wait for, and the change deploys at once under its own setting's name. A
// waiting deploy that cannot be recorded fails the save, which keeps the
// change for the next deploy.
func TestAChangeDeploysAtOnceWhenTheRollbackHasEnded(t *testing.T) {
	cl, a := rolledBackService(t, nil)
	ds := &waitingStore{liveStore: liveStore{live: rollingBack}, idle: true}
	if err := (&Tracker{Store: ds, AdoptionWait: -1}).PatchLocked(context.Background(), cl, a, store.TriggerSettingsChange, savedSettings["shutdown delay"]); err != nil {
		t.Fatal(err)
	}
	if len(ds.created) != 1 || ds.created[0].Image != badImage || ds.updatedProperties[0] != "Max shutdown delay" || holdsSave(a, nil) {
		t.Fatalf("deploys %+v naming %v, want one of the live build naming the setting", ds.created, ds.updatedProperties)
	}

	cl, a = rolledBackService(t, nil)
	down := errors.New("db down")
	ds = &waitingStore{liveStore: liveStore{live: rollingBack}, openErr: down}
	if err := (&Tracker{Store: ds}).PatchLocked(context.Background(), cl, a, store.TriggerSettingsChange, savedSettings["shutdown delay"]); !errors.Is(err, down) {
		t.Fatalf("err = %v, want %v", err, down)
	}
	if len(ds.created) != 0 || !holdsSave(a, nil) || a.Spec.MaxShutdownDelaySeconds == nil {
		t.Fatalf("deploys %+v, delay %v; want the change saved and none opened", ds.created, a.Spec.MaxShutdownDelaySeconds)
	}
}

// A group's deploy in place of a saved change's that waits does what that one
// had to do. An environment "Save and deploy" reruns the live build, and leaves
// a build setting saved for the next deploy.
func TestAServedBuildDeployInPlaceOfAWaitingChange(t *testing.T) {
	builds := store.DeferredRequest{ServedBuild: true, SavedChange: store.SavedChangeBuilds, HeldAt: 5}
	reruns := store.DeferredRequest{ServedBuild: true, HeldAt: 5}
	behindPush := store.DeferredRequest{ServedBuild: true, SavedChange: store.SavedChangeBuilds, ShipsFailed: true, HeldAt: 5}
	for _, tc := range []struct {
		name          string
		waiting, want store.DeferredRequest
		keeps         bool
	}{
		{name: "a group's, over a build setting", waiting: builds, keeps: true, want: builds},
		{name: "a group's, over nothing", keeps: true, want: store.DeferredRequest{ServedBuild: true}},
		{name: "an environment save's, over a build setting", waiting: builds, want: store.DeferredRequest{ServedBuild: true}},
		{name: "an environment save's, over a build setting behind a push", waiting: behindPush, want: behindPush},
		{name: "an environment save's, over a setting that builds nothing", waiting: reruns, want: reruns},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, a := rolledBackService(t, nil)
			ds := &waitingStore{liveStore: liveStore{live: rollingBack}, waiting: tc.waiting}
			id, err := (&Tracker{Store: ds}).DeferServedBuild(context.Background(), a, store.TriggerConfigChange, tc.keeps)
			if err != nil || id != "dep-waiting" || ds.runs[0] != tc.want {
				t.Fatalf("DeferServedBuild = %q, %v, running %+v; want %+v", id, err, ds.runs, tc.want)
			}
		})
	}
}
