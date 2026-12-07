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

package controller

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// overlapApp is a repo-backed App whose generation-2 release is in flight in
// phase, with generation 3 saved and requested behind it (w8/m119): the spec
// already carries generation 3's start command, the status still generation
// 2's identity.
func overlapApp(phase appv1alpha1.AppPhase, activeRevision string) *appv1alpha1.App {
	executing := appv1alpha1.AppSpec{
		Repo: "https://github.com/acme/app", Branch: "main", Builder: "dockerfile", Port: 3000,
		StartCommand: "serve A",
	}
	pinned := desiredAppReleaseIdentity(executing)
	newer := executing
	newer.StartCommand = "serve B"
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation:  3,
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"},
		},
		Spec: newer,
		Status: appv1alpha1.AppStatus{
			Phase:                      phase,
			ArtifactFingerprint:        pinned.artifact,
			ReleaseArtifactFingerprint: pinned.artifact,
			ReleaseFingerprint:         pinned.release,
			ReleaseGeneration:          2,
			ActiveRevision:             activeRevision,
			ArtifactImage:              "registry.example/app:gen-2",
			Image:                      "registry.example/app:gen-2",
		},
	}
}

// Render's Wait overlap policy: the deploy in progress finishes, then the most
// recently triggered one proceeds. A repo-backed release stays pinned through
// its rollout until it serves, so the release whose pods take traffic is the
// one status.activeRevision and the deploy history report. It lets the newer
// release proceed as soon as it serves, fails, sleeps or is canceled.
func TestPendingReleaseWaitsUntilTheReleaseInFlightServes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		app    func() *appv1alpha1.App
		pinned bool
	}{
		{"building over a served release", func() *appv1alpha1.App { return overlapApp(appv1alpha1.PhaseBuilding, "rev-1") }, true},
		{"rolling out over a served release", func() *appv1alpha1.App { return overlapApp(appv1alpha1.PhaseDeploying, "rev-1") }, true},
		{"rolling out a first release", func() *appv1alpha1.App { return overlapApp(appv1alpha1.PhaseDeploying, "") }, true},
		{"served", func() *appv1alpha1.App { return overlapApp(appv1alpha1.PhaseRunning, "rev-2") }, false},
		{"rollout failed over the prior release", func() *appv1alpha1.App { return overlapApp(appv1alpha1.PhaseRunning, "rev-1") }, false},
		{"first release failed", func() *appv1alpha1.App { return overlapApp(appv1alpha1.PhaseFailed, "") }, false},
		{"parked asleep", func() *appv1alpha1.App { return overlapApp(appv1alpha1.PhaseHibernated, "rev-1") }, false},
		{"its own deploy canceled", func() *appv1alpha1.App {
			app := overlapApp(appv1alpha1.PhaseDeploying, "rev-1")
			app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "2"
			return app
		}, false},
		{"rolling out a rollback a newer deploy deselected", func() *appv1alpha1.App {
			// A normal deploy clears spec.releaseConfig while the rollback it
			// replaces still rolls out; that release was never a source build.
			app := overlapApp(appv1alpha1.PhaseDeploying, "rev-1")
			app.Status.SelectedReleaseGeneration = 2
			return app
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := tc.app()
			decision := prepareAppReleaseDecision(app, nil)
			if tc.pinned {
				if app.Status.ReleaseGeneration != 2 || app.Status.PendingReleaseGeneration != 3 || decision.releaseChanged {
					t.Fatalf("release=%d pending=%d changed=%v, want release 2 pinned with 3 pending",
						app.Status.ReleaseGeneration, app.Status.PendingReleaseGeneration, decision.releaseChanged)
				}
				return
			}
			if app.Status.ReleaseGeneration != 3 || app.Status.PendingReleaseGeneration != 0 || !decision.releaseChanged {
				t.Fatalf("release=%d pending=%d changed=%v, want release 3 adopted",
					app.Status.ReleaseGeneration, app.Status.PendingReleaseGeneration, decision.releaseChanged)
			}
		})
	}
}

// imageOverlapApp is a saved-image App whose generation-2 deploy is in flight
// in phase, with a redeploy of the same image (generation 3) requested behind
// it: only spec.restartedAt differs, as on every API, hook or dashboard
// trigger of an image-backed service.
func imageOverlapApp(phase appv1alpha1.AppPhase, activeRevision string) *appv1alpha1.App {
	executing := appv1alpha1.AppSpec{Image: "docker.io/library/busybox:1.37", Port: 8080, RestartedAt: "2026-11-13T11:47:30Z"}
	pinned := desiredAppReleaseIdentity(executing)
	newer := executing
	newer.RestartedAt = "2026-11-13T11:47:40Z"
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation:  3,
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"},
		},
		Spec: newer,
		Status: appv1alpha1.AppStatus{
			Phase:                      phase,
			ArtifactFingerprint:        pinned.artifact,
			ReleaseArtifactFingerprint: pinned.artifact,
			ReleaseFingerprint:         pinned.release,
			ReleaseGeneration:          2,
			ActiveRevision:             activeRevision,
			Image:                      executing.Image,
		},
	}
}

// Render's Wait overlap policy covers every runtime (w4/635): a prebuilt
// image's deploy that is already rolling out finishes before the newer one
// starts, where it used to be replaced and its row canceled. A deploy the newer
// trigger reaches before the operator adopted it never started, so it is still
// replaced, and a selected release (Rollback, Restart, an image override) still
// replaces or is replaced as before.
func TestImageReleaseRollingOutWaitsForTheNewerTrigger(t *testing.T) {
	for _, tc := range []struct {
		name   string
		app    func() *appv1alpha1.App
		pinned bool
	}{
		{"rolling out over a served release", func() *appv1alpha1.App { return imageOverlapApp(appv1alpha1.PhaseDeploying, "rev-1") }, true},
		{"rolling out a first release", func() *appv1alpha1.App { return imageOverlapApp(appv1alpha1.PhaseDeploying, "") }, true},
		{"served", func() *appv1alpha1.App { return imageOverlapApp(appv1alpha1.PhaseRunning, "rev-2") }, false},
		{"rollout failed", func() *appv1alpha1.App { return imageOverlapApp(appv1alpha1.PhaseFailed, "rev-1") }, false},
		{"not adopted before the newer trigger", func() *appv1alpha1.App {
			app := imageOverlapApp(appv1alpha1.PhaseRunning, "rev-1")
			app.Status.ReleaseGeneration = 1
			return app
		}, false},
		{"its own deploy canceled", func() *appv1alpha1.App {
			app := imageOverlapApp(appv1alpha1.PhaseDeploying, "rev-1")
			app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "2"
			return app
		}, false},
		{"rolling out a selected release", func() *appv1alpha1.App {
			app := imageOverlapApp(appv1alpha1.PhaseDeploying, "rev-1")
			app.Status.SelectedReleaseGeneration = 2
			return app
		}, false},
		{"the newer trigger overrides the image", func() *appv1alpha1.App {
			app := imageOverlapApp(appv1alpha1.PhaseDeploying, "rev-1")
			app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 3, Image: "docker.io/library/busybox:1.36"}
			return app
		}, false},
		{"suspended", func() *appv1alpha1.App {
			app := imageOverlapApp(appv1alpha1.PhaseDeploying, "rev-1")
			app.Spec.Suspended = true
			return app
		}, false},
		{"the workspace policy is Override", func() *appv1alpha1.App {
			app := imageOverlapApp(appv1alpha1.PhaseDeploying, "rev-1")
			app.Labels = map[string]string{appv1alpha1.LabelOverlappingDeployPolicy: appv1alpha1.OverlappingDeployPolicyOverride}
			return app
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := tc.app()
			decision := prepareAppReleaseDecision(app, nil)
			if tc.pinned {
				if app.Status.ReleaseGeneration != 2 || app.Status.PendingReleaseGeneration != 3 || decision.releaseChanged || !decision.pinned {
					t.Fatalf("release=%d pending=%d changed=%v pinned=%v, want release 2 pinned with 3 pending",
						app.Status.ReleaseGeneration, app.Status.PendingReleaseGeneration, decision.releaseChanged, decision.pinned)
				}
				return
			}
			if app.Status.ReleaseGeneration != 3 || app.Status.PendingReleaseGeneration != 0 || !decision.releaseChanged {
				t.Fatalf("release=%d pending=%d changed=%v, want release 3 adopted",
					app.Status.ReleaseGeneration, app.Status.PendingReleaseGeneration, decision.releaseChanged)
			}
		})
	}
}

// staticOverlapApp is a no-build static site whose generation-2 publish is in
// flight in phase, with a deploy of a newer commit (generation 3) requested
// behind it.
func staticOverlapApp(phase appv1alpha1.AppPhase, activeRevision string) *appv1alpha1.App {
	executing := appv1alpha1.AppSpec{
		Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/bex", Branch: "main",
		RootDir: "examples/static-site", PublishPath: ".", BuildCommit: "1ca0898f8d", RestartedAt: "2026-11-22T06:43:36Z",
	}
	pinned := desiredAppReleaseIdentity(executing)
	newer := executing
	newer.BuildCommit, newer.RestartedAt = "42c50892e2", "2026-11-22T06:43:46Z"
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation:  3,
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"},
		},
		Spec: newer,
		Status: appv1alpha1.AppStatus{
			Phase:                      phase,
			ArtifactFingerprint:        pinned.artifact,
			ReleaseArtifactFingerprint: pinned.artifact,
			ReleaseFingerprint:         pinned.release,
			ReleaseGeneration:          2,
			ActiveRevision:             activeRevision,
		},
	}
}

// Render's Wait covers a static site with no build command too (w8/392): its
// publish, a clone and an upload, finishes before a newer deploy starts. It
// was never pinned, so a deploy written once the operator had adopted it
// replaced it, and its row closed "Superseded by". Override still replaces it.
func TestDirectStaticPublishInFlightWaitsForTheNewerDeploy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		app    func() *appv1alpha1.App
		pinned bool
	}{
		{"cloning over a served release", func() *appv1alpha1.App { return staticOverlapApp(appv1alpha1.PhaseBuilding, "rev-1") }, true},
		{"uploading over a served release", func() *appv1alpha1.App { return staticOverlapApp(appv1alpha1.PhaseDeploying, "rev-1") }, true},
		{"cloning a first release", func() *appv1alpha1.App { return staticOverlapApp(appv1alpha1.PhaseBuilding, "") }, true},
		{"served", func() *appv1alpha1.App { return staticOverlapApp(appv1alpha1.PhaseRunning, "rev-2") }, false},
		{"publish failed over the prior release", func() *appv1alpha1.App { return staticOverlapApp(appv1alpha1.PhaseRunning, "rev-1") }, false},
		{"its own deploy canceled", func() *appv1alpha1.App {
			app := staticOverlapApp(appv1alpha1.PhaseBuilding, "rev-1")
			app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "2"
			return app
		}, false},
		{"suspended", func() *appv1alpha1.App {
			app := staticOverlapApp(appv1alpha1.PhaseBuilding, "rev-1")
			app.Spec.Suspended = true
			return app
		}, false},
		{"the workspace policy is Override", func() *appv1alpha1.App {
			app := staticOverlapApp(appv1alpha1.PhaseBuilding, "rev-1")
			app.Labels = map[string]string{appv1alpha1.LabelOverlappingDeployPolicy: appv1alpha1.OverlappingDeployPolicyOverride}
			return app
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := tc.app()
			if !directStaticPublish(app) {
				t.Fatal("precondition: the fixture is a no-build static site")
			}
			decision := prepareAppReleaseDecision(app, nil)
			if tc.pinned {
				if app.Status.ReleaseGeneration != 2 || app.Status.PendingReleaseGeneration != 3 || decision.releaseChanged || !decision.pinned {
					t.Fatalf("release=%d pending=%d changed=%v pinned=%v, want release 2 pinned with 3 pending",
						app.Status.ReleaseGeneration, app.Status.PendingReleaseGeneration, decision.releaseChanged, decision.pinned)
				}
				return
			}
			if app.Status.ReleaseGeneration != 3 || app.Status.PendingReleaseGeneration != 0 || !decision.releaseChanged {
				t.Fatalf("release=%d pending=%d changed=%v, want release 3 adopted",
					app.Status.ReleaseGeneration, app.Status.PendingReleaseGeneration, decision.releaseChanged)
			}
		})
	}
}

// rollbackOverlapApp is a saved-image App whose generation-2 Rollback (a
// release spec.releaseConfig selected) is in flight in phase, with a newer
// deploy requested behind it that cleared the selection, as a git push, a
// Blueprint sync or a build-source fan-out does. view is the Rollback's
// adopted view.
func rollbackOverlapApp(phase appv1alpha1.AppPhase) (app *appv1alpha1.App, view appv1alpha1.AppSpec) {
	executing := appv1alpha1.AppSpec{Image: "docker.io/library/busybox:1.37", Port: 8080, RestartedAt: "2026-11-14T10:00:00Z",
		ReleaseConfig: &appv1alpha1.ReleaseConfigReference{Generation: 2, SourceGeneration: 1, Image: "docker.io/library/busybox@sha256:old"}}
	pinned := desiredAppReleaseIdentity(executing)
	newer := executing
	newer.ReleaseConfig, newer.RestartedAt = nil, "2026-11-14T10:00:10Z"
	app = &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation:  3,
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"},
		},
		Spec: newer,
		Status: appv1alpha1.AppStatus{
			Phase:                      phase,
			ArtifactFingerprint:        pinned.artifact,
			ReleaseArtifactFingerprint: pinned.artifact,
			ReleaseFingerprint:         pinned.release,
			ReleaseGeneration:          2,
			SelectedReleaseGeneration:  2,
			ActiveRevision:             "rev-1",
			Image:                      executing.Image,
		},
	}
	return app, releaseView(newer, executing)
}

// Render's Wait holds a Rollback, Restart or image-override deploy in progress
// like any other (w4/661): adopted and rolling out, it keeps its own selection
// on its view while the newer deploy waits, and goes live first. Without its
// view it cannot render its selection and is replaced, as is one the newer
// deploy reached before it was adopted, one that served, and any under the
// Override policy (w4/653).
func TestSelectedReleaseRollingOutWaitsForTheNewerDeploy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		app    func() (*appv1alpha1.App, *appv1alpha1.AppSpec)
		pinned bool
	}{
		{"rolling out on its view", func() (*appv1alpha1.App, *appv1alpha1.AppSpec) {
			app, view := rollbackOverlapApp(appv1alpha1.PhaseDeploying)
			return app, &view
		}, true},
		{"with no recorded view", func() (*appv1alpha1.App, *appv1alpha1.AppSpec) {
			app, _ := rollbackOverlapApp(appv1alpha1.PhaseDeploying)
			return app, nil
		}, false},
		{"served", func() (*appv1alpha1.App, *appv1alpha1.AppSpec) {
			app, view := rollbackOverlapApp(appv1alpha1.PhaseRunning)
			app.Status.ActiveRevision = "rev-2"
			return app, &view
		}, false},
		{"not adopted before the newer deploy", func() (*appv1alpha1.App, *appv1alpha1.AppSpec) {
			app, _ := rollbackOverlapApp(appv1alpha1.PhaseRunning)
			app.Status.ReleaseGeneration, app.Status.SelectedReleaseGeneration = 1, 0
			return app, nil
		}, false},
		{"the workspace policy is Override", func() (*appv1alpha1.App, *appv1alpha1.AppSpec) {
			app, view := rollbackOverlapApp(appv1alpha1.PhaseDeploying)
			app.Labels = map[string]string{appv1alpha1.LabelOverlappingDeployPolicy: appv1alpha1.OverlappingDeployPolicyOverride}
			return app, &view
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, view := tc.app()
			decision := prepareAppReleaseDecision(app, view)
			if tc.pinned {
				if app.Status.ReleaseGeneration != 2 || app.Status.PendingReleaseGeneration != 3 || decision.releaseChanged || !decision.pinned {
					t.Fatalf("release=%d pending=%d changed=%v pinned=%v, want the rollback pinned with 3 pending",
						app.Status.ReleaseGeneration, app.Status.PendingReleaseGeneration, decision.releaseChanged, decision.pinned)
				}
				viewed := *app
				viewed.Spec = *view
				if ref := viewed.ActiveReleaseConfig(); ref == nil || ref.Image != "docker.io/library/busybox@sha256:old" {
					t.Fatalf("the pinned rollback's view selects %+v, want its own image", ref)
				}
				return
			}
			if app.Status.ReleaseGeneration != 3 || app.Status.PendingReleaseGeneration != 0 || !decision.releaseChanged {
				t.Fatalf("release=%d pending=%d changed=%v, want release 3 adopted",
					app.Status.ReleaseGeneration, app.Status.PendingReleaseGeneration, decision.releaseChanged)
			}
			if app.ActiveReleaseConfig() != nil {
				t.Fatal("the newer deploy kept the replaced selection")
			}
		})
	}
}

// A cancel ends one deploy (w4/666): canceling the deploy waiting behind a
// Rollback in flight, which bex-api names as the release it leaves running,
// keeps the Rollback pinned on its view to go live. Without its view the saved
// spec would roll in its name, so the cancel ends it too, as does a cancel that
// names no survivor.
func TestCancelOfTheDeployBehindASelectedReleaseLeavesItRunning(t *testing.T) {
	for _, tc := range []struct {
		name     string
		survivor string
		withView bool
		pinned   bool
	}{
		{"named, on its view", "2", true, true},
		{"named, with no recorded view", "2", false, false},
		{"not named", "", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, view := rollbackOverlapApp(appv1alpha1.PhaseDeploying)
			app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "3"
			if tc.survivor != "" {
				app.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration] = tc.survivor
			}
			var held *appv1alpha1.AppSpec
			if tc.withView {
				held = &view
			}
			decision := prepareAppReleaseDecision(app, held)
			if tc.pinned {
				if !decision.pinned || decision.canceled || decision.releaseChanged || app.Status.ReleaseGeneration != 2 {
					t.Fatalf("pinned=%v canceled=%v changed=%v release=%d, want the rollback pinned at 2",
						decision.pinned, decision.canceled, decision.releaseChanged, app.Status.ReleaseGeneration)
				}
				return
			}
			if !decision.canceled || app.Status.ReleaseGeneration != 1 {
				t.Fatalf("canceled=%v release=%d, want the cancel settled on served release 1", decision.canceled, app.Status.ReleaseGeneration)
			}
		})
	}
}

// Render's Override policy (w4/653): a source build in flight is replaced by
// the newer release at once, where Wait pins it.
func TestOverridePolicyReplacesTheBuildInFlight(t *testing.T) {
	waiting := overlapApp(appv1alpha1.PhaseBuilding, "rev-1")
	if decision := prepareAppReleaseDecision(waiting, nil); !decision.pinned || waiting.Status.ReleaseGeneration != 2 {
		t.Fatalf("Wait: pinned=%v release=%d, want release 2 pinned", decision.pinned, waiting.Status.ReleaseGeneration)
	}
	override := overlapApp(appv1alpha1.PhaseBuilding, "rev-1")
	override.Labels = map[string]string{appv1alpha1.LabelOverlappingDeployPolicy: appv1alpha1.OverlappingDeployPolicyOverride}
	decision := prepareAppReleaseDecision(override, nil)
	if decision.pinned || !decision.releaseChanged || override.Status.ReleaseGeneration != 3 || override.Status.PendingReleaseGeneration != 0 {
		t.Fatalf("Override: pinned=%v changed=%v release=%d pending=%d, want release 3 adopted at once",
			decision.pinned, decision.releaseChanged, override.Status.ReleaseGeneration, override.Status.PendingReleaseGeneration)
	}
}

// Adopting a release that spec.releaseConfig selects records it, so a later
// deploy that clears the selection cannot make it read as a source build.
func TestAdoptingASelectedReleaseRecordsIt(t *testing.T) {
	app := overlapApp(appv1alpha1.PhaseRunning, "rev-2")
	app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 3, SourceGeneration: 1, Image: "registry.example/app:gen-1"}
	prepareAppReleaseDecision(app, nil)
	if app.Status.ReleaseGeneration != 3 || app.Status.SelectedReleaseGeneration != 3 {
		t.Fatalf("release=%d selected=%d, want rollback release 3 recorded as selected",
			app.Status.ReleaseGeneration, app.Status.SelectedReleaseGeneration)
	}
	plain := overlapApp(appv1alpha1.PhaseRunning, "rev-2")
	prepareAppReleaseDecision(plain, nil)
	if plain.Status.SelectedReleaseGeneration != 0 {
		t.Fatalf("a source release recorded selected=%d", plain.Status.SelectedReleaseGeneration)
	}
}

// A source update saved while a release is still in flight is not a deploy:
// the release keeps resolving and rolling its own artifact, never the
// previous release's image under its own revision (w8/124).
func TestSourceUpdateDuringAReleaseInFlightKeepsItsOwnArtifact(t *testing.T) {
	prior := appv1alpha1.AppSpec{Repo: "https://github.com/acme/app", Branch: "main", Builder: "dockerfile", Port: 3000, StartCommand: "serve 1"}
	inFlight := prior
	inFlight.StartCommand, inFlight.BuildCommand = "serve 2", "make"
	priorID, inFlightID := desiredAppReleaseIdentity(prior), desiredAppReleaseIdentity(inFlight)
	saved := inFlight
	saved.Repo = "https://github.com/acme/fork"
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Generation: 3, Annotations: map[string]string{
			appv1alpha1.AnnotationReleaseGeneration:       "2",
			appv1alpha1.AnnotationPendingSourceGeneration: "3",
		}},
		Spec: saved,
		Status: appv1alpha1.AppStatus{
			Phase:                      appv1alpha1.PhaseBuilding,
			ArtifactFingerprint:        priorID.artifact,
			ReleaseArtifactFingerprint: inFlightID.artifact,
			ReleaseFingerprint:         inFlightID.release,
			ReleaseGeneration:          2,
			ActiveRevision:             "rev-1",
			ArtifactImage:              "registry.example/app:gen-1",
			Image:                      "registry.example/app:gen-1",
		},
	}
	// Not dispatched yet: a build would read the saved source, so the pending
	// source keeps deciding (w8/126).
	if decision := prepareAppReleaseDecision(app, nil); !decision.sourcePending {
		t.Fatalf("undispatched build: decision = %+v, want the pending source to decide", decision)
	}

	app.Status.BuildRun = &appv1alpha1.BuildRunStatus{Generation: 2, StartedAt: "2026-10-19T06:00:00Z"}
	decision := prepareAppReleaseDecision(app, nil)
	if decision.sourcePending || !decision.artifactChanged || decision.desired.artifact != inFlightID.artifact {
		t.Fatalf("building: decision = %+v, want release 2's own artifact still to build", decision)
	}
	if image, resolved := reusableArtifactImage(app, decision); resolved {
		t.Fatalf("building: reused %q, want release 2's artifact built, not the prior image", image)
	}

	app.Status.Phase = appv1alpha1.PhaseDeploying
	app.Status.ArtifactFingerprint, app.Status.ArtifactImage = inFlightID.artifact, "registry.example/app:gen-2"
	decision = prepareAppReleaseDecision(app, nil)
	if image, _ := reusableArtifactImage(app, decision); decision.sourcePending || image != "registry.example/app:gen-2" {
		t.Fatalf("rolling out: decision = %+v image %q, want release 2's own image", decision, image)
	}
}

// staticRestoreOverlapApp is a static site (no-build when image is empty, built
// otherwise) whose generation-2 Restart or Rollback copy Job is in flight
// (PhaseDeploying) over served rev-1, with its adopted view.
func staticRestoreOverlapApp(image string, phase appv1alpha1.AppPhase) (app *appv1alpha1.App, view appv1alpha1.AppSpec) {
	executing := appv1alpha1.AppSpec{
		Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/bex", Branch: "main",
		RootDir: "examples/static-site", PublishPath: ".", RestartedAt: "2026-11-23T19:46:35Z",
		ReleaseConfig: &appv1alpha1.ReleaseConfigReference{
			Generation: 2, Image: image, StaticPrefix: "site/rev-1/",
		},
	}
	if image != "" {
		executing.BuildCommand = "mkdir -p dist && echo v1 > dist/index.html"
		executing.PublishPath = "dist"
	}
	pinned := desiredAppReleaseIdentity(executing)
	saved := executing
	saved.PublishPath = "public"
	saved.RestartedAt = "2026-11-23T19:46:37Z"
	app = &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation: 3,
			Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration:       "2",
				appv1alpha1.AnnotationPendingSourceGeneration: "3",
			},
		},
		Spec: saved,
		Status: appv1alpha1.AppStatus{
			Phase:                      phase,
			ArtifactFingerprint:        pinned.artifact,
			ReleaseArtifactFingerprint: pinned.artifact,
			ReleaseFingerprint:         pinned.release,
			ReleaseGeneration:          2,
			SelectedReleaseGeneration:  2,
			ActiveRevision:             "rev-1",
			StaticPrefix:               "site/rev-1/",
			ArtifactImage:              image,
			Image:                      image,
		},
	}
	return app, releaseView(saved, executing)
}

// w32/101: a static site's retained-publication Restart or Rollback runs an
// asynchronous copy Job in PhaseDeploying. selectedRelease and releaseInFlight
// must hold it on its adopted view across concurrent settings saves and newer
// deploys under Wait, for both no-build and built static sites, and release it
// once active, canceled, suspended, or under Override.
func TestStaticRestoreInFlightHeldAcrossSavesAndDeploys(t *testing.T) {
	for _, variant := range []struct {
		name  string
		image string
	}{
		{"no-build", ""},
		{"built", "zot/site:gen-1@sha256:aa"},
	} {
		t.Run(variant.name, func(t *testing.T) {
			for _, tc := range []struct {
				name              string
				mutate            func(*appv1alpha1.App, *appv1alpha1.AppSpec)
				withView          bool
				wantSelected      bool
				wantInFlight      bool
				wantPinned        bool
				wantSourcePending bool
			}{
				{
					name:         "copying with concurrent save-only update (Wait)",
					withView:     true,
					wantSelected: true,
					wantInFlight: true,
					wantPinned:   true,
				},
				{
					name: "copying with concurrent save-only update (no view, PhaseDeploying)",
					// Even before an adopted view exists, PhaseDeploying fixes the release
					// and a save-only PATCH leaves Spec.ReleaseConfig intact.
					withView:     false,
					wantSelected: true,
					wantInFlight: true,
					wantPinned:   true,
				},
				{
					name: "copying with newer deploy queued (Wait)",
					mutate: func(a *appv1alpha1.App, _ *appv1alpha1.AppSpec) {
						delete(a.Annotations, appv1alpha1.AnnotationPendingSourceGeneration)
						a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "3"
						a.Spec.ReleaseConfig = nil
					},
					withView:     true,
					wantSelected: true,
					wantInFlight: true,
					wantPinned:   true,
				},
				{
					name: "served (ActiveRevision == rev-2)",
					mutate: func(a *appv1alpha1.App, _ *appv1alpha1.AppSpec) {
						a.Status.ActiveRevision = "rev-2"
						a.Status.Phase = appv1alpha1.PhaseRunning
					},
					withView:          true,
					wantSelected:      true,
					wantInFlight:      false,
					wantSourcePending: true,
				},
				{
					name: "copying under Override policy with concurrent save",
					mutate: func(a *appv1alpha1.App, _ *appv1alpha1.AppSpec) {
						a.Labels = map[string]string{appv1alpha1.LabelOverlappingDeployPolicy: appv1alpha1.OverlappingDeployPolicyOverride}
					},
					withView:          true,
					wantSelected:      true,
					wantInFlight:      false,
					wantSourcePending: true,
				},
				{
					name: "copying under Override policy with newer deploy",
					mutate: func(a *appv1alpha1.App, _ *appv1alpha1.AppSpec) {
						delete(a.Annotations, appv1alpha1.AnnotationPendingSourceGeneration)
						a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "3"
						a.Spec.ReleaseConfig = nil
						a.Labels = map[string]string{appv1alpha1.LabelOverlappingDeployPolicy: appv1alpha1.OverlappingDeployPolicyOverride}
					},
					withView:     true,
					wantSelected: true,
					wantInFlight: false,
				},
				{
					name: "suspended while copying",
					mutate: func(a *appv1alpha1.App, v *appv1alpha1.AppSpec) {
						a.Spec.Suspended = true
						v.Suspended = true
					},
					withView:          true,
					wantSelected:      false,
					wantInFlight:      false,
					wantSourcePending: true,
				},
			} {
				t.Run(tc.name, func(t *testing.T) {
					app, view := staticRestoreOverlapApp(variant.image, appv1alpha1.PhaseDeploying)
					if tc.mutate != nil {
						tc.mutate(app, &view)
					}
					held := app
					var passedView *appv1alpha1.AppSpec
					if tc.withView {
						viewed := *app
						viewed.Spec = view
						held = &viewed
						passedView = &view
					}
					if got := selectedRelease(held); got != tc.wantSelected {
						t.Fatalf("selectedRelease = %v, want %v", got, tc.wantSelected)
					}
					if got := releaseInFlight(held); got != tc.wantInFlight {
						t.Fatalf("releaseInFlight = %v, want %v", got, tc.wantInFlight)
					}
					decision := prepareAppReleaseDecision(app, passedView)
					if decision.pinned != tc.wantPinned || decision.sourcePending != tc.wantSourcePending {
						t.Fatalf("decision = %+v, want pinned=%v sourcePending=%v", decision, tc.wantPinned, tc.wantSourcePending)
					}
				})
			}
		})
	}
}

// buildSourceOverlapApp is a build-source-linked App whose generation-2 deploy
// is in flight in phase, with a newer rolling write (generation 3) requested
// behind it (w36/m834 t002).
func buildSourceOverlapApp(phase appv1alpha1.AppPhase, activeRevision string) *appv1alpha1.App {
	executing := appv1alpha1.AppSpec{
		Type:         appv1alpha1.TypeWebService,
		BuildSource:  &appv1alpha1.BuildSourceLink{Name: "src", Image: "docker.io/library/nginx:1.27"},
		Port:         10000,
		StartCommand: "/http-echo -listen=:9999 -text=slow",
	}
	pinned := desiredAppReleaseIdentity(executing)
	newer := executing
	newer.StartCommand = "/http-echo -listen=:10000 -text=v3"
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation:  3,
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"},
		},
		Spec: newer,
		Status: appv1alpha1.AppStatus{
			Phase:                      phase,
			ArtifactFingerprint:        pinned.artifact,
			ReleaseArtifactFingerprint: pinned.artifact,
			ReleaseFingerprint:         pinned.release,
			ReleaseGeneration:          2,
			ActiveRevision:             activeRevision,
			ArtifactImage:              "docker.io/library/nginx:1.27",
			Image:                      "docker.io/library/nginx:1.27",
		},
	}
}

// w36/m834 t002: build-source-linked services follow Render's Wait overlap
// policy, held-release tracking, and cancel-survivor preservation just like
// repo-backed and saved-image services.
func TestBuildSourceLinkedReleasePinsUnderWaitAndPreservesSurvivor(t *testing.T) {
	inFlight := buildSourceOverlapApp(appv1alpha1.PhaseDeploying, "rev-1")
	if !buildSourceRelease(inFlight) || !pinnableRelease(inFlight) || !releaseInFlight(inFlight) || !heldRelease(inFlight) {
		t.Fatalf("in-flight build-source release flags: buildSource=%v pinnable=%v inFlight=%v held=%v, want all true",
			buildSourceRelease(inFlight), pinnableRelease(inFlight), releaseInFlight(inFlight), heldRelease(inFlight))
	}
	decision := prepareAppReleaseDecision(inFlight, nil)
	if !decision.pinned || decision.releaseChanged || inFlight.Status.ReleaseGeneration != 2 || inFlight.Status.PendingReleaseGeneration != 3 {
		t.Fatalf("Wait decision = %+v release=%d pending=%d, want release 2 pinned with 3 pending",
			decision, inFlight.Status.ReleaseGeneration, inFlight.Status.PendingReleaseGeneration)
	}
	firstRollout := buildSourceOverlapApp(appv1alpha1.PhaseDeploying, "")
	if dec := prepareAppReleaseDecision(firstRollout, nil); !dec.pinned || firstRollout.Status.PendingReleaseGeneration != 3 {
		t.Fatalf("first-release Wait decision = %+v pending=%d, want release 2 pinned with 3 pending", dec, firstRollout.Status.PendingReleaseGeneration)
	}

	// Override policy and Suspended never pin.
	override := buildSourceOverlapApp(appv1alpha1.PhaseDeploying, "rev-1")
	override.Labels = map[string]string{appv1alpha1.LabelOverlappingDeployPolicy: appv1alpha1.OverlappingDeployPolicyOverride}
	if releaseInFlight(override) {
		t.Fatal("Override policy pinned a build-source release")
	}
	if dec := prepareAppReleaseDecision(override, nil); dec.pinned || override.Status.ReleaseGeneration != 3 {
		t.Fatalf("Override decision = %+v release=%d, want release 3 adopted", dec, override.Status.ReleaseGeneration)
	}

	suspended := buildSourceOverlapApp(appv1alpha1.PhaseDeploying, "rev-1")
	suspended.Spec.Suspended = true
	if buildSourceRelease(suspended) || pinnableRelease(suspended) || releaseInFlight(suspended) {
		t.Fatal("suspended build-source release must not be pinnable or in flight")
	}

	// Cancel of a pending deploy behind an in-flight build-source deploy keeps
	// the survivor pinned, and redispatches it if the canceled deploy replaced
	// it before adoption.
	surviving := buildSourceOverlapApp(appv1alpha1.PhaseDeploying, "rev-1")
	surviving.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "3"
	surviving.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration] = "2"
	if !survivorInFlight(surviving) {
		t.Fatal("survivorInFlight = false for build-source survivor, want true")
	}
	if dec := prepareAppReleaseDecision(surviving, nil); !dec.pinned || dec.canceled || surviving.Status.ReleaseGeneration != 2 {
		t.Fatalf("surviving decision = %+v release=%d, want release 2 pinned", dec, surviving.Status.ReleaseGeneration)
	}

	unadoptedSurvivor := buildSourceOverlapApp(appv1alpha1.PhaseRunning, "rev-1")
	unadoptedSurvivor.Status.ReleaseGeneration = 1
	unadoptedSurvivor.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "3"
	unadoptedSurvivor.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration] = "2"
	if !survivorInFlight(unadoptedSurvivor) {
		t.Fatal("survivorInFlight = false for unadopted build-source survivor, want true")
	}
	if dec := prepareAppReleaseDecision(unadoptedSurvivor, nil); dec.canceled || !dec.releaseChanged || unadoptedSurvivor.Status.ReleaseGeneration != 2 {
		t.Fatalf("unadopted survivor decision = %+v release=%d, want redispatch of generation 2", dec, unadoptedSurvivor.Status.ReleaseGeneration)
	}
}
