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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w3/m643, w5/m773: Render's resume brings a service back through a new deploy
// (render-oss/render-mcp-server@e293e857, resume_service): one of the latest
// commit on its branch for a service built from a Git repo, recorded as
// service_resumed, which the service serves again only once it is live.

// resumeChange counts the resume's own App change, which rides the deploy's
// release write, and records the platform hold it lifts once live as
// apps.markResumeLifts does.
type resumeChange struct{ calls int }

func (c *resumeChange) apply(a *appv1alpha1.App) {
	c.calls++
	a.Annotations[appv1alpha1.AnnotationResumeLifts] = core.AnnotCrashLoopSuspended
}

// suspendedWithLiveDeploy is app, suspended, whose deploy dep-live serves.
func suspendedWithLiveDeploy(app *appv1alpha1.App) (*Service, *fakeStore) {
	ds := newFakeStore()
	seedDeploys(ds, store.Deploy{ID: "dep-live", Status: store.DeployLive, Image: app.Spec.Image, ResolvedImage: "web@sha256:live", Commit: "c-old", Generation: 1})
	app.Spec.Suspended = true
	if app.Annotations == nil {
		app.Annotations = map[string]string{}
	}
	app.Annotations[core.AnnotCrashLoopSuspended] = "true"
	svc, _ := newService(ds, app)
	return svc, ds
}

// assertResumeRolls checks the App a resume deploy left: still suspended,
// rolling the release its row opened, with the resume's change applied.
func assertResumeRolls(t *testing.T, svc *Service, name string, row store.Deploy, change *resumeChange) *appv1alpha1.App {
	t.Helper()
	got := getApp(t, svc.Client, name)
	release, _ := appv1alpha1.GenerationAnnotation(got, appv1alpha1.AnnotationReleaseGeneration)
	marked, _ := appv1alpha1.GenerationAnnotation(got, appv1alpha1.AnnotationResumeReleaseGeneration)
	if !got.Spec.Suspended || !got.ResumeRolling() || release != row.Generation || marked != row.Generation {
		t.Errorf("App = suspended %v, release %d, resume mark %d; want still suspended, rolling the resume's release %d",
			got.Spec.Suspended, release, marked, row.Generation)
	}
	if change.calls == 0 || got.Annotations[appv1alpha1.AnnotationResumeLifts] != core.AnnotCrashLoopSuspended || got.Annotations[core.AnnotCrashLoopSuspended] == "" {
		t.Errorf("the resume's App change ran %d times, annotations %v: it must ride the release write", change.calls, got.Annotations)
	}
	if got.Spec.ReleaseConfig != nil {
		t.Errorf("release selection = %+v, want none: a resume deploys the saved configuration, not the serving release", got.Spec.ReleaseConfig)
	}
	return got
}

// A service built from a Git repo comes back through a deploy of the latest
// commit on its branch, so a commit pushed while it was suspended ships.
func TestResumeBuildsTheBranchHead(t *testing.T) {
	for _, kind := range []string{appv1alpha1.TypeWebService, appv1alpha1.TypeCronJob, appv1alpha1.TypeStaticSite} {
		t.Run(kind, func(t *testing.T) {
			app := repoApp("web", "srv-1", "main")
			app.Spec.Type = kind
			svc, ds := suspendedWithLiveDeploy(app)
			resolver := &fakeResolver{commit: store.CommitInfo{Hash: "c-head", Message: "pushed while suspended"}, ok: true}
			svc.Commits = resolver
			change := &resumeChange{}

			id, opened, err := svc.ResumeDeploy(context.Background(), "web", app, change.apply)
			if err != nil || !opened || id == "" {
				t.Fatalf("ResumeDeploy = %q opened %v, %v; want a new deploy", id, opened, err)
			}
			row, err := ds.GetDeploy(context.Background(), "srv-1", id)
			if err != nil {
				t.Fatal(err)
			}
			if row.Trigger != store.TriggerServiceResumed || row.Commit != "c-head" || row.Image != "" || !store.IsOpenDeployStatus(row.Status) {
				t.Errorf("deploy = trigger %q commit %q image %q status %q, want an open service_resumed build of c-head",
					row.Trigger, row.Commit, row.Image, row.Status)
			}
			if got := renderTrigger(row.Trigger); got != "service_resumed" {
				t.Errorf("REST trigger = %q, want Render's service_resumed", got)
			}
			if resolver.gotRef != "main" {
				t.Errorf("resolved ref %q, want the branch", resolver.gotRef)
			}
			if got := assertResumeRolls(t, svc, "web", row, change); got.Spec.BuildCommit != "c-head" {
				t.Errorf("spec.buildCommit = %q, want the branch head the build checks out", got.Spec.BuildCommit)
			}
		})
	}
}

// An image-backed service comes back through a deploy of its saved image
// reference, so a moved tag resolves again, as a manual deploy's does: the
// row records the reference, never the digest that served before.
func TestResumeDeploysTheSavedImageReference(t *testing.T) {
	for _, kind := range []string{appv1alpha1.TypeWebService, appv1alpha1.TypeBackgroundWorker, appv1alpha1.TypeCronJob} {
		t.Run(kind, func(t *testing.T) {
			app := sampleApp("web", "srv-1")
			app.Spec.Type = kind
			svc, ds := suspendedWithLiveDeploy(app)
			change := &resumeChange{}
			id, opened, err := svc.ResumeDeploy(context.Background(), "web", app, change.apply)
			if err != nil || !opened || id == "" {
				t.Fatalf("ResumeDeploy = %q opened %v, %v; want a new deploy", id, opened, err)
			}
			row, err := ds.GetDeploy(context.Background(), "srv-1", id)
			if err != nil {
				t.Fatal(err)
			}
			if row.Trigger != store.TriggerServiceResumed || row.Image != "web:v1" {
				t.Errorf("deploy = trigger %q image %q, want service_resumed of the saved web:v1", row.Trigger, row.Image)
			}
			assertResumeRolls(t, svc, "web", row, change)
		})
	}
}

// A Resume repeated while its own deploy is in flight answers that deploy and
// writes nothing; a hand-applied App has no deploy history, so the caller
// resumes it at once.
func TestResumeOpensNothingWhileItsOwnDeployIsInFlight(t *testing.T) {
	rows := []store.Deploy{
		{ID: "dep-resume", Trigger: store.TriggerServiceResumed, Status: store.DeployBuildInProgress, Generation: 2},
		{ID: "dep-live", Status: store.DeployLive, Generation: 1},
	}
	ds := newFakeStore()
	seedDeploys(ds, rows...)
	app := sampleApp("web", "srv-1")
	app.Spec.Suspended = true
	app.Annotations = map[string]string{
		appv1alpha1.AnnotationReleaseGeneration:       "2",
		appv1alpha1.AnnotationResumeReleaseGeneration: "2",
	}
	svc, cl := newService(ds, app)
	change := &resumeChange{}
	id, opened, err := svc.ResumeDeploy(context.Background(), "web", app, change.apply)
	if err != nil || opened || id != "dep-resume" {
		t.Fatalf("ResumeDeploy = %q opened %v, %v; want dep-resume, nothing opened", id, opened, err)
	}
	if change.calls != 0 || len(ds.byApp["srv-1"]) != len(rows) {
		t.Errorf("the resume was written: %d App changes, %d rows", change.calls, len(ds.byApp["srv-1"]))
	}
	if got := getApp(t, cl, "web"); !got.Spec.Suspended || got.Generation != app.Generation {
		t.Errorf("the App changed: suspended %v, generation %d", got.Spec.Suspended, got.Generation)
	}

	app = sampleApp("web", "")
	app.Spec.Suspended = true
	svc, _ = newService(newFakeStore(), app)
	if id, opened, err := svc.ResumeDeploy(context.Background(), "web", app, (&resumeChange{}).apply); err != nil || opened || id != "" {
		t.Errorf("ResumeDeploy of an unmanaged App = %q opened %v, %v; want nothing", id, opened, err)
	}
}

// w37/m977: another deploy in flight does not bring a suspended service back.
// The suspension ended its rollout (a Suspend during a deploy, or one that
// ended an earlier Resume's), or ends it on the control plane's next pass, so
// a Resume opens its own deploy beside it, which the service stays suspended
// behind until it is live.
func TestResumeOpensItsOwnDeployBesideAnotherInFlight(t *testing.T) {
	for _, tc := range []struct {
		name string
		open store.Deploy
		// mark is the resume mark a Suspend dropped: an earlier Resume's
		// release, which no longer rolls.
		release string
	}{
		{"a deploy building when the service was suspended", store.Deploy{ID: "dep-building", Status: store.DeployBuildInProgress, Generation: 2}, "2"},
		{"a deploy queued when the service was suspended", store.Deploy{ID: "dep-queued", Status: store.DeployQueued, Generation: 2}, "2"},
		{"an earlier Resume's deploy a Suspend ended", store.Deploy{ID: "dep-resume", Trigger: store.TriggerServiceResumed, Status: store.DeployBuildInProgress, Generation: 2}, "2"},
		{"an earlier Resume's deploy whose release was canceled", store.Deploy{ID: "dep-resume", Trigger: store.TriggerServiceResumed, Status: store.DeployBuildInProgress, Generation: 2}, "canceled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := newFakeStore()
			seedDeploys(ds, tc.open, store.Deploy{ID: "dep-live", Status: store.DeployLive, Image: "web:v1", Generation: 1})
			app := sampleApp("web", "srv-1")
			app.Generation = 2
			app.Spec.Suspended = true
			app.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2", core.AnnotCrashLoopSuspended: "true"}
			if tc.release == "canceled" {
				app.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = "2"
				app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "2"
			}
			svc, _ := newService(ds, app)
			change := &resumeChange{}
			id, opened, err := svc.ResumeDeploy(context.Background(), "web", app, change.apply)
			if err != nil || !opened || id == "" || id == tc.open.ID {
				t.Fatalf("ResumeDeploy = %q opened %v, %v; want a deploy of its own beside %s", id, opened, err, tc.open.ID)
			}
			row, err := ds.GetDeploy(context.Background(), "srv-1", id)
			if err != nil {
				t.Fatal(err)
			}
			if row.Trigger != store.TriggerServiceResumed || row.Generation <= tc.open.Generation {
				t.Errorf("deploy = trigger %q generation %d, want service_resumed on a release past %d", row.Trigger, row.Generation, tc.open.Generation)
			}
			assertResumeRolls(t, svc, "web", row, change)
		})
	}
}

// w37/m977: two Resumes racing both read the service before either wrote its
// release, so each opens a deploy. The later release is the one the App
// rolls, and the service stays suspended behind it: the earlier deploy's
// release no longer rolls, so the control plane cancels it and its settle
// lifts nothing (store.Reconciler.settleResume).
func TestTwoResumesRacingLeaveOneRolling(t *testing.T) {
	ds := newFakeStore()
	seedDeploys(ds, store.Deploy{ID: "dep-live", Status: store.DeployLive, Image: "web:v1", Generation: 1})
	app := sampleApp("web", "srv-1")
	app.Generation = 1
	app.Spec.Suspended = true
	app.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1", core.AnnotCrashLoopSuspended: "true"}
	svc, cl := newService(ds, app)
	stale := app.DeepCopy()

	first, opened, err := svc.ResumeDeploy(context.Background(), "web", app, (&resumeChange{}).apply)
	if err != nil || !opened {
		t.Fatalf("the first Resume = %q opened %v, %v", first, opened, err)
	}
	// The apiserver bumps metadata.generation on the release write; the fake
	// client does not.
	got := getApp(t, cl, "web")
	got.Generation = 2
	if err := cl.Update(context.Background(), got); err != nil {
		t.Fatal(err)
	}
	second, opened, err := svc.ResumeDeploy(context.Background(), "web", stale, (&resumeChange{}).apply)
	if err != nil || !opened || second == first {
		t.Fatalf("the second Resume = %q opened %v, %v; want its own deploy", second, opened, err)
	}
	firstRow, err := ds.GetDeploy(context.Background(), "srv-1", first)
	if err != nil {
		t.Fatal(err)
	}
	secondRow, err := ds.GetDeploy(context.Background(), "srv-1", second)
	if err != nil {
		t.Fatal(err)
	}
	if secondRow.Generation <= firstRow.Generation {
		t.Fatalf("releases %d then %d, want the second newer", firstRow.Generation, secondRow.Generation)
	}
	got = getApp(t, cl, "web")
	if pending, ok := got.ResumeRollingRelease(); !ok || pending != secondRow.Generation || !got.Spec.Suspended {
		t.Fatalf("App rolls %d (%v), suspended %v; want the second resume's release %d behind the suspension", pending, ok, got.Spec.Suspended, secondRow.Generation)
	}
	if store.IsResumeDeploy(firstRow, got) {
		t.Error("the first resume's deploy still reads as the resume rolling")
	}
}

// w3/m643 follow-up: a service_resumed deploy row is a first-class release
// row. Restarting while it serves re-releases its recorded configuration, and
// rolling back to it runs its recorded image — exactly as for a restart row:
// no selection reads the row's trigger. The serving-row trigger matrix for
// the settled window lives here; the unprojected window is covered by
// TestRestartSelectsTheServingReleaseBeforeItsRowIsLive.
func TestRestartFromServingServiceResumedRereleasesIt(t *testing.T) {
	svc, cl, ds := servingFixture(t, store.TriggerServiceResumed, nil)
	d, err := svc.Restart(context.Background(), "web")
	if err != nil {
		t.Fatalf("Restart from a serving service_resumed deploy: %v", err)
	}
	assertRestartedGeneration(t, cl, ds, d, 2, "b")
	// The new row's trigger is a per-verb constant (selectedOpening.rowTrigger),
	// never the serving row's: the fake records restart rows as "api", so the
	// spelling itself is pinned at the rollback level above and by PGStore.
}

// Rolling back to a service_resumed deploy runs its recorded image with its
// recorded configuration, exactly as rolling back to a restart row does.
func TestRollbackToAServiceResumedDeployRunsItsRecordedImage(t *testing.T) {
	for _, trigger := range []string{store.TriggerRestart, store.TriggerServiceResumed} {
		t.Run(trigger, func(t *testing.T) {
			ctx := context.Background()
			ds := newFakeStore()
			seedDeploys(ds,
				store.Deploy{ID: "dep-target", Trigger: trigger, Status: store.DeployLive, Image: "web:v1", ResolvedImage: "web:v1", Generation: 1, Commit: "c1"},
				store.Deploy{ID: "dep-live", Trigger: store.TriggerAPI, Status: store.DeployLive, Image: "web:v2", ResolvedImage: "web:v2", Generation: 2, Commit: "c2"},
			)
			app := sampleApp("web", "srv-1")
			app.Spec.Image = "web:v2"
			app.Spec.StartCommand = "./server --v2"
			app.Spec.Tier = "standard"
			svc, cl := newService(ds, app, releaseRecord("web", 1, appv1alpha1.ReleaseRecordSpec{StartCommand: "./server --v1", Runtime: &appv1alpha1.ReleaseRuntimeSettings{}}))
			rolled, err := svc.Rollback(ctx, "web", "dep-target")
			if err != nil {
				t.Fatalf("Rollback to a %s deploy: %v", trigger, err)
			}
			row, err := ds.GetDeploy(ctx, "srv-1", rolled.ID)
			if err != nil {
				t.Fatal(err)
			}
			if row.Trigger != store.TriggerRollback || row.Image != "web:v1" || row.RollbackOf != "dep-target" {
				t.Errorf("rollback row = trigger %q image %q rollbackOf %q, want rollback of web:v1 naming dep-target",
					row.Trigger, row.Image, row.RollbackOf)
			}
			got := getApp(t, cl, "web")
			sel := got.Spec.ReleaseConfig
			if sel == nil || sel.SourceGeneration != 1 || sel.Image != "web:v1" {
				t.Fatalf("rollback selection = %+v, want the target's recorded image from generation 1", sel)
			}
			// The record generation 1 names carries the target's start command;
			// the operator restores it from there (no selection reads the
			// row's trigger).
			if got.Spec.Image != "web:v2" || got.Spec.StartCommand != "./server --v2" {
				t.Errorf("rollback rewrote saved settings: %+v", got.Spec)
			}
		})
	}
}

// rollbackImage depends only on the row's image fields, never its trigger: a
// tag runs the digest it pulled (w41/006), a digest (what a resume records)
// and a platform image run pinned, and an empty image runs the resolved one.
func TestRollbackImageIgnoresTheRowsTrigger(t *testing.T) {
	for _, tc := range []struct {
		name, image, resolved, want string
	}{
		{"registry tag", "registry.example.com/app:v3", "registry.example.com/app@" + digestA, "registry.example.com/app@" + digestA},
		{"digest", "registry.example.com/app@" + digestA, "registry.example.com/app@" + digestA, "registry.example.com/app@" + digestA},
		{"platform image", "zot.svc.cluster.local/app:v1", "zot.svc.cluster.local/app@" + digestB, "zot.svc.cluster.local/app@" + digestB},
		{"empty image", "", "registry.example.com/app@" + digestB, "registry.example.com/app@" + digestB},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, trigger := range []string{store.TriggerRestart, store.TriggerServiceResumed} {
				got = append(got, rollbackImage(store.Deploy{Trigger: trigger, Image: tc.image, ResolvedImage: tc.resolved}))
			}
			if got[0] != tc.want || got[1] != tc.want {
				t.Errorf("rollbackImage = %q (restart) %q (service_resumed), want %q for both", got[0], got[1], tc.want)
			}
		})
	}
}
