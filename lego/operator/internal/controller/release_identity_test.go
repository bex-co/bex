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
	"context"
	"maps"
	"reflect"
	"sort"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/operator/internal/build"
)

func TestAppSpecIdentityClassificationIsExhaustive(t *testing.T) {
	typeOfSpec := reflect.TypeFor[appv1alpha1.AppSpec]()
	want := make(map[string]bool, typeOfSpec.NumField())
	for field := range typeOfSpec.Fields() {
		want[field.Name] = true
	}

	var missing, extra []string
	for field := range want {
		if _, ok := appSpecIdentityClasses[field]; !ok {
			missing = append(missing, field)
		}
	}
	for field := range appSpecIdentityClasses {
		if !want[field] {
			extra = append(extra, field)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 || len(extra) > 0 {
		t.Fatalf("AppSpec identity classification drift: missing=%v extra=%v", missing, extra)
	}
}

func TestEveryAppSpecFieldMatchesItsIdentityClass(t *testing.T) {
	base := appv1alpha1.AppSpec{
		Repo:         "https://github.com/bex-co/bex.git",
		Branch:       "main",
		Runtime:      "go",
		Builder:      "native",
		BuildCommand: "go build -o app .",
		StartCommand: "./app",
		Port:         3000,
	}
	fields := make([]string, 0, len(appSpecIdentityClasses))
	for field := range appSpecIdentityClasses {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	for _, field := range fields {
		class := appSpecIdentityClasses[field]
		t.Run(field, func(t *testing.T) {
			baseline := base
			// An explicit Render runtime owns builder selection; exercise the legacy
			// Builder field in the mode where it is authoritative.
			if field == "Builder" {
				baseline.Runtime = ""
			}
			baseIdentity := desiredAppReleaseIdentity(baseline)
			changed := baseline
			mutateIdentityTestField(reflect.ValueOf(&changed).Elem().FieldByName(field))
			got := desiredAppReleaseIdentity(changed)

			artifactChanged := got.artifact != baseIdentity.artifact
			releaseChanged := got.release != baseIdentity.release
			if artifactChanged != (class&identityArtifact != 0) {
				t.Errorf("artifact changed=%v, class=%d", artifactChanged, class)
			}
			if releaseChanged != (class&(identityArtifact|identityRelease) != 0) {
				t.Errorf("release changed=%v, class=%d", releaseChanged, class)
			}
		})
	}
}

func TestMissingReleaseIdentityForcesCanonicalRelease(t *testing.T) {
	app := &appv1alpha1.App{
		Spec: appv1alpha1.AppSpec{
			Repo: "https://github.com/bex-co/bex.git", Runtime: "go",
			BuildCommand: "go build -o app .", StartCommand: "./app", Replicas: 2,
		},
	}
	app.Generation = 2
	app.Status.Image = "zot.bex-registry.svc:5000/app:gen-1"
	app.Status.ActiveRevision = "rev-1"
	app.Status.ObservedGeneration = 1

	decision := prepareAppReleaseDecision(app, nil)
	if !decision.artifactChanged || !decision.releaseChanged {
		t.Fatalf("decision = %+v, want normal artifact and release reconciliation", decision)
	}
	if app.Status.ReleaseGeneration != 2 {
		t.Fatalf("releaseGeneration = %d, want current generation 2", app.Status.ReleaseGeneration)
	}
	if app.Status.ArtifactFingerprint != "" || app.Status.ReleaseFingerprint == "" {
		t.Fatal("decision must not backfill a missing artifact identity without producing it")
	}
	if app.Status.ArtifactImage != "" {
		t.Fatalf("artifactImage = %q, want a fresh artifact", app.Status.ArtifactImage)
	}
}

func TestResolvedArtifactSurvivesPreDeployReconcile(t *testing.T) {
	spec := appv1alpha1.AppSpec{
		Repo: "https://github.com/bex-co/bex.git", Runtime: "go",
		BuildCommand: "go build -o app .", StartCommand: "./app",
		PreDeployCommand: "echo migrate",
	}
	identity := desiredAppReleaseIdentity(spec)
	app := &appv1alpha1.App{
		Spec: spec,
		Status: appv1alpha1.AppStatus{
			Image:               "registry.example/app:gen-1",
			ArtifactImage:       "registry.example/app:gen-2",
			ArtifactFingerprint: identity.artifact,
			ReleaseFingerprint:  identity.release,
			ReleaseGeneration:   2,
			ActiveRevision:      "rev-1",
			ObservedGeneration:  1,
		},
	}
	app.Generation = 2

	decision := prepareAppReleaseDecision(app, nil)
	image, resolved := reusableArtifactImage(app, decision)
	if !resolved || image != "registry.example/app:gen-2" {
		t.Fatalf("reusable artifact = %q resolved=%v, want candidate gen-2", image, resolved)
	}
	if app.Status.Image != "registry.example/app:gen-1" {
		t.Fatalf("active image changed to %q before pre-deploy", app.Status.Image)
	}
}

func TestReleaseGenerationSurvivesOperationalMutationBeforeReconcile(t *testing.T) {
	previousSpec := appv1alpha1.AppSpec{Image: "example:v1", Port: 3000}
	previous := desiredAppReleaseIdentity(previousSpec)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation:  3,
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2"},
		},
		Spec: appv1alpha1.AppSpec{Image: "example:v2", Port: 3000, Replicas: 2},
		Status: appv1alpha1.AppStatus{
			ArtifactFingerprint: previous.artifact,
			ReleaseFingerprint:  previous.release,
			ReleaseGeneration:   1,
			ActiveRevision:      "rev-1",
		},
	}

	decision := prepareAppReleaseDecision(app, nil)
	if !decision.releaseChanged || app.Status.ReleaseGeneration != 2 {
		t.Fatalf("decision=%+v releaseGeneration=%d, want changed release 2", decision, app.Status.ReleaseGeneration)
	}

	// Once release 2 is active, its annotation is stale and cannot mask a
	// direct release edit made at metadata generation 4.
	app.Status.ArtifactFingerprint = decision.desired.artifact
	app.Status.ReleaseFingerprint = decision.desired.release
	app.Status.ReleaseGeneration = 2
	app.Generation = 4
	app.Spec.Image = "example:v3"
	decision = prepareAppReleaseDecision(app, nil)
	if !decision.releaseChanged || app.Status.ReleaseGeneration != 4 {
		t.Fatalf("stale annotation decision=%+v releaseGeneration=%d, want direct generation 4", decision, app.Status.ReleaseGeneration)
	}
}

func TestPendingSourceWaitsForADeployGeneration(t *testing.T) {
	previousSpec := appv1alpha1.AppSpec{Repo: "https://github.com/acme/old", Branch: "main"}
	previous := desiredAppReleaseIdentity(previousSpec)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation: 2,
			Annotations: map[string]string{
				appv1alpha1.AnnotationPendingSourceGeneration: "2",
				appv1alpha1.AnnotationReleaseGeneration:       "1",
			},
		},
		Spec: appv1alpha1.AppSpec{Image: "nginx:stable"},
		Status: appv1alpha1.AppStatus{
			Image:               "registry.example/acme/old@sha256:active",
			ArtifactImage:       "registry.example/acme/old@sha256:active",
			ArtifactFingerprint: previous.artifact,
			ReleaseFingerprint:  previous.release,
			ReleaseGeneration:   1,
			ActiveRevision:      "rev-1",
		},
	}

	decision := prepareAppReleaseDecision(app, nil)
	image, resolved := reusableArtifactImage(app, decision)
	if !decision.sourcePending || decision.artifactChanged || decision.releaseChanged {
		t.Fatalf("pending source decision = %+v, want no release", decision)
	}
	if !resolved || image != app.Status.Image {
		t.Fatalf("pending source image=%q resolved=%v, want active %q", image, resolved, app.Status.Image)
	}

	// A later operational spec generation must not accidentally consume the
	// pending source; only a deploy-generation annotation does.
	app.Generation = 3
	decision = prepareAppReleaseDecision(app, nil)
	if !decision.sourcePending {
		t.Fatalf("operational generation consumed pending source: %+v", decision)
	}

	app.Generation = 4
	app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "4"
	decision = prepareAppReleaseDecision(app, nil)
	if decision.sourcePending || !decision.artifactChanged || !decision.releaseChanged {
		t.Fatalf("deploy generation did not consume source: %+v", decision)
	}
	image, resolved = reusableArtifactImage(app, decision)
	if !resolved || image != "nginx:stable" {
		t.Fatalf("deployed source image=%q resolved=%v, want nginx:stable", image, resolved)
	}
}

// w5/215: Starter saved through Update Service on a Free service (held at
// generation 2), then the dashboard's move back to Free, whose settings deploy
// stamps release 3. The saved spec is the Free release running, so a release
// with nothing else changed is no release at all: the operator left it
// unadopted and its deploy row waited out the deploy gate. bex-api stamps a
// release over a held save with a restart of its own, which the operator
// adopts as release 3 and rolls.
func TestASettingsDeployThatUndoesAHeldSaveIsAdopted(t *testing.T) {
	running := appv1alpha1.AppSpec{Image: "python:3.12-alpine", StartCommand: "python -m http.server 10000", Port: 10000, Tier: "free"}
	identity := desiredAppReleaseIdentity(running)
	undone := func(restartedAt string) *appv1alpha1.App {
		spec := running
		spec.RestartedAt = restartedAt
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Generation: 3,
				Annotations: map[string]string{
					appv1alpha1.AnnotationPendingSourceGeneration: "2",
					appv1alpha1.AnnotationReleaseGeneration:       "3",
				},
			},
			Spec: spec,
			Status: appv1alpha1.AppStatus{
				Image:               running.Image,
				ArtifactImage:       running.Image,
				ArtifactFingerprint: identity.artifact,
				ReleaseFingerprint:  identity.release,
				ReleaseGeneration:   1,
				ActiveRevision:      "rev-1",
				ObservedGeneration:  3,
			},
		}
	}

	app := undone("2026-12-11T01:45:34.000000001Z")
	decision := prepareAppReleaseDecision(app, nil)
	if decision.sourcePending || !decision.releaseChanged || app.Status.ReleaseGeneration != 3 {
		t.Fatalf("decision=%+v releaseGeneration=%d, want release 3 adopted", decision, app.Status.ReleaseGeneration)
	}
	if image, resolved := reusableArtifactImage(app, decision); !resolved || image != running.Image {
		t.Fatalf("image=%q resolved=%v, want the saved %q", image, resolved, running.Image)
	}

	// Without its restart stamp the release is the running one: nothing to adopt.
	app = undone("")
	decision = prepareAppReleaseDecision(app, nil)
	if decision.releaseChanged || app.Status.ReleaseGeneration != 1 {
		t.Fatalf("decision=%+v releaseGeneration=%d, want the running release 1 kept", decision, app.Status.ReleaseGeneration)
	}
}

// w21/051: create then save is the standard IaC, CLI and agent sequence, and a
// Render-shaped save (PATCH /v1/services/{id}) before the first build starts
// stamps pending-source-generation one past the creation's own deploy stamp.
// With no release served the pending-source hold kept the App from ever
// dispatching it: no build, no phase, the first deploy row left "created". The
// first release consumes a save made before its source is fixed (it is the
// deploy that save was waiting for), and every later state keeps the contract.
func TestFirstReleaseConsumesASaveMadeBeforeItsSourceIsFixed(t *testing.T) {
	// Created (the first deploy stamps release generation 1), then saved at
	// generation 2.
	created := func() *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Generation: 2,
				Annotations: map[string]string{
					appv1alpha1.AnnotationPendingSourceGeneration: "2",
					appv1alpha1.AnnotationReleaseGeneration:       "1",
				},
			},
			Spec: appv1alpha1.AppSpec{Repo: "https://github.com/bex-co/bex", Branch: "main", HealthCheckPath: "/"},
		}
	}

	t.Run("not yet adopted", func(t *testing.T) {
		app := created()
		if sourceUpdatePending(app) {
			t.Fatal("a never-adopted first release held by the save it should consume")
		}
		decision := prepareAppReleaseDecision(app, nil)
		if decision.sourcePending || !decision.releaseChanged || !decision.artifactChanged {
			t.Fatalf("first release decision = %+v, want a release from the saved spec", decision)
		}
		if app.Status.ReleaseGeneration != 1 {
			t.Fatalf("releaseGeneration = %d, want the creation's own deploy generation 1", app.Status.ReleaseGeneration)
		}
	})

	t.Run("adopted, build not started", func(t *testing.T) {
		app := created()
		first := prepareAppReleaseDecision(app, nil)
		app.Status.Phase = appv1alpha1.PhaseBuilding
		app.Status.ArtifactFingerprint = first.desired.artifact
		app.Status.ReleaseFingerprint = first.desired.release
		if sourceUpdatePending(app) {
			t.Fatal("the pass after adoption, before the Job exists, held the first release")
		}
		if decision := prepareAppReleaseDecision(app, nil); decision.sourcePending {
			t.Fatalf("decision = %+v, want the first release to proceed", decision)
		}
	})

	t.Run("build started keeps its own source", func(t *testing.T) {
		app := created()
		first := prepareAppReleaseDecision(app, nil)
		app.Status.Phase = appv1alpha1.PhaseBuilding
		app.Status.ArtifactFingerprint = first.desired.artifact
		app.Status.ReleaseFingerprint = first.desired.release
		app.Status.BuildRun = &appv1alpha1.BuildRunStatus{Generation: 1, StartedAt: "2026-11-11T00:00:00Z"}
		// A later save is the pending slot, not this release's source.
		app.Generation = 3
		app.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] = "3"
		app.Spec.Branch = "feature"
		decision := prepareAppReleaseDecision(app, nil)
		if !decision.pinned {
			t.Fatalf("decision = %+v, want the release in flight pinned to its own source", decision)
		}
	})

	t.Run("a failed first build keeps the hold (w32/003)", func(t *testing.T) {
		app := created()
		app.Status.ReleaseGeneration = 1
		app.Status.Phase = appv1alpha1.PhaseFailed
		app.Status.BuildRun = &appv1alpha1.BuildRunStatus{Generation: 1, StartedAt: "2026-11-11T00:00:00Z", FinishedAt: "2026-11-11T00:01:00Z"}
		if !sourceUpdatePending(app) {
			t.Fatal("a save after a failed first build must still wait for a deploy")
		}
	})

	t.Run("a served release keeps the contract", func(t *testing.T) {
		app := created()
		app.Status.Image = "registry.example/acme/app@sha256:active"
		app.Status.ReleaseGeneration = 1
		app.Status.ActiveRevision = "rev-1"
		if !sourceUpdatePending(app) {
			t.Fatal("a save on a service that has served must wait for the next deploy")
		}
	})

	t.Run("no deploy was ever requested", func(t *testing.T) {
		app := created()
		delete(app.Annotations, appv1alpha1.AnnotationReleaseGeneration)
		if !sourceUpdatePending(app) {
			t.Fatal("with no deploy verb run, Update Source must still wait for one")
		}
	})
}

func TestPendingSourceWithoutImageHaltsBeforeBuildOrStaticPublish(t *testing.T) {
	app := &appv1alpha1.App{
		Spec: appv1alpha1.AppSpec{Repo: "https://example.invalid/new.git"},
	}
	_, _, halted, err := (&AppReconciler{}).resolveDeployImage(
		context.Background(), app, appReleaseDecision{sourcePending: true}, 10000,
	)
	if err != nil || !halted {
		t.Fatalf("pending source resolve: halted=%v err=%v, want halted without error", halted, err)
	}
}

func TestCanceledReleaseKeepsLastSuccessfulGeneration(t *testing.T) {
	previousSpec := appv1alpha1.AppSpec{Repo: "https://example.invalid/repo.git", RestartedAt: "first"}
	previous := desiredAppReleaseIdentity(previousSpec)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation: 2,
			Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration:         "2",
				appv1alpha1.AnnotationCanceledReleaseGeneration: "2",
			},
		},
		Spec: appv1alpha1.AppSpec{Repo: previousSpec.Repo, RestartedAt: "second"},
		Status: appv1alpha1.AppStatus{
			Image:               "registry.example/app@sha256:old",
			ArtifactImage:       "registry.example/app@sha256:old",
			ArtifactFingerprint: previous.artifact,
			ReleaseFingerprint:  previous.release,
			ReleaseGeneration:   2,
			ActiveRevision:      "rev-1",
			ObservedGeneration:  1,
		},
	}

	decision := prepareAppReleaseDecision(app, nil)
	if !decision.canceled {
		t.Fatalf("decision = %+v, want canceled", decision)
	}
	if app.Status.ReleaseGeneration != 1 {
		t.Fatalf("releaseGeneration = %d, want last successful generation 1", app.Status.ReleaseGeneration)
	}
}

// w5/m114: the backend now cancels the release a suspend interrupts, as it
// does on Cancel. Neither the park nor the wake may get past the stamp: both
// passes keep the last served generation, so the holds have no newer release
// to roll after Resume and the canceled release's pre-deploy never starts.
func TestSuspendedCanceledReleaseStaysCanceledThroughResume(t *testing.T) {
	// Release 7 was adopted when it started rolling; 6 is what serves.
	rolling := desiredAppReleaseIdentity(appv1alpha1.AppSpec{Image: "registry.example/app:v7"})
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation: 8, // release 7's spec write, then the suspend's
			Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration:         "7",
				appv1alpha1.AnnotationCanceledReleaseGeneration: "7",
			},
		},
		Spec: appv1alpha1.AppSpec{Image: "registry.example/app:v7", Suspended: true},
		Status: appv1alpha1.AppStatus{
			Phase:               appv1alpha1.PhaseHibernated,
			Image:               "registry.example/app:v6",
			ArtifactFingerprint: rolling.artifact,
			ReleaseFingerprint:  rolling.release,
			ReleaseGeneration:   7,
			ActiveRevision:      "rev-6",
			ObservedGeneration:  7,
		},
	}
	for _, pass := range []string{"suspended", "resumed"} {
		if pass == "resumed" {
			app.Spec.Suspended = false
			app.Generation++
		}
		decision := prepareAppReleaseDecision(app, nil)
		if !decision.canceled || app.Status.ReleaseGeneration != 6 {
			t.Fatalf("%s: decision = %+v releaseGeneration = %d, want canceled on the served generation 6", pass, decision, app.Status.ReleaseGeneration)
		}
		if newerReleaseUnserved(app) {
			t.Fatalf("%s: a canceled release reads as a newer unserved one, which the release plan would roll", pass)
		}
	}
}

// The release stamp names the canceled release only until a later release is
// adopted: a release adopted past the marker through a write that does not
// restamp it (a direct CR edit) is newer than the cancel and keeps rolling.
func TestReleaseAdoptedPastTheCancelIsNotCanceled(t *testing.T) {
	adopted := desiredAppReleaseIdentity(appv1alpha1.AppSpec{Image: "registry.example/app:v8"})
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation: 8,
			Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration:         "7",
				appv1alpha1.AnnotationCanceledReleaseGeneration: "7",
			},
		},
		Spec: appv1alpha1.AppSpec{Image: "registry.example/app:v8"},
		Status: appv1alpha1.AppStatus{
			Image:               "registry.example/app:v6",
			ArtifactFingerprint: adopted.artifact,
			ReleaseFingerprint:  adopted.release,
			ReleaseGeneration:   8,
			ActiveRevision:      "rev-6",
			ObservedGeneration:  8,
		},
	}
	if decision := prepareAppReleaseDecision(app, nil); decision.canceled || app.Status.ReleaseGeneration != 8 {
		t.Fatalf("decision = %+v releaseGeneration = %d, want release 8 kept", decision, app.Status.ReleaseGeneration)
	}
}

func TestNewReleaseSupersedesCanceledGeneration(t *testing.T) {
	previous := desiredAppReleaseIdentity(appv1alpha1.AppSpec{Repo: "https://example.invalid/repo.git", RestartedAt: "first"})
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation: 3,
			Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration:         "3",
				appv1alpha1.AnnotationCanceledReleaseGeneration: "2",
			},
		},
		Spec: appv1alpha1.AppSpec{Repo: "https://example.invalid/repo.git", RestartedAt: "third"},
		Status: appv1alpha1.AppStatus{
			Image:               "registry.example/app@sha256:old",
			ArtifactFingerprint: previous.artifact,
			ReleaseFingerprint:  previous.release,
			ReleaseGeneration:   1,
			ActiveRevision:      "rev-1",
		},
	}

	decision := prepareAppReleaseDecision(app, nil)
	if decision.canceled || !decision.releaseChanged || app.Status.ReleaseGeneration != 3 {
		t.Fatalf("decision=%+v releaseGeneration=%d, want normal release 3", decision, app.Status.ReleaseGeneration)
	}
}

func mutateIdentityTestField(value reflect.Value) {
	switch value.Kind() {
	case reflect.String:
		value.SetString(value.String() + "changed")
	case reflect.Bool:
		value.SetBool(!value.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		value.SetInt(value.Int() + 1)
	case reflect.Pointer:
		if value.IsNil() {
			value.Set(reflect.New(value.Type().Elem()))
		}
		mutateIdentityTestField(value.Elem())
	case reflect.Slice:
		slice := reflect.MakeSlice(value.Type(), 1, 1)
		mutateIdentityTestField(slice.Index(0))
		value.Set(slice)
	case reflect.Map:
		m := reflect.MakeMap(value.Type())
		key := reflect.New(value.Type().Key()).Elem()
		val := reflect.New(value.Type().Elem()).Elem()
		mutateIdentityTestField(key)
		mutateIdentityTestField(val)
		m.SetMapIndex(key, val)
		value.Set(m)
	case reflect.Struct:
		for _, field := range value.Fields() {
			if field.CanSet() {
				mutateIdentityTestField(field)
				return
			}
		}
	default:
		panic("unsupported AppSpec test field kind: " + value.Kind().String())
	}
}

// TestSpecRollsReleaseMatchesReleaseFingerprint is the cross-plane guard for
// w6/m51: bex-api decides whether a spec patch owes the user a deploy-history
// row by calling appv1alpha1.SpecRollsRelease, while the operator decides
// whether to actually roll by comparing release fingerprints. If those two ever
// disagree, a real rollout goes unrecorded (the original bug) or a no-op patch
// mints a phantom deploy. Assert they agree field by field.
func TestSpecRollsReleaseMatchesReleaseFingerprint(t *testing.T) {
	base := appv1alpha1.AppSpec{
		Repo:         "https://github.com/bex-co/bex.git",
		Branch:       "main",
		Runtime:      "go",
		Builder:      "native",
		BuildCommand: "go build -o app .",
		StartCommand: "./app",
		Port:         3000,
	}
	fields := make([]string, 0, len(appSpecIdentityClasses))
	for field := range appSpecIdentityClasses {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	for _, field := range fields {
		t.Run(field, func(t *testing.T) {
			baseline := base
			if field == "Builder" {
				baseline.Runtime = ""
			}
			changed := baseline
			mutateIdentityTestField(reflect.ValueOf(&changed).Elem().FieldByName(field))

			operatorRolls := desiredAppReleaseIdentity(changed).release != desiredAppReleaseIdentity(baseline).release
			backendRolls := appv1alpha1.SpecRollsRelease(baseline, changed)
			if operatorRolls != backendRolls {
				t.Fatalf("operator rolls=%v but SpecRollsRelease=%v for %s", operatorRolls, backendRolls, field)
			}
		})
	}
}

// TestSpecRollsReleaseIgnoresNoOpChanges pins the two cases a naive field-wise
// comparison gets wrong: an unchanged spec, and a list rewritten from nil to
// empty (what removing the last linked env group produces).
func TestSpecRollsReleaseIgnoresNoOpChanges(t *testing.T) {
	spec := appv1alpha1.AppSpec{Repo: "https://github.com/bex-co/bex.git", StartCommand: "./app"}
	if appv1alpha1.SpecRollsRelease(spec, spec) {
		t.Fatal("an unchanged spec must not roll a release")
	}
	emptied := spec
	emptied.EnvFromSecrets = []string{}
	emptied.FilesFromSecrets = []string{}
	if appv1alpha1.SpecRollsRelease(spec, emptied) {
		t.Fatal("nil -> empty list must not roll a release")
	}
	grown := spec
	grown.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 10}
	resized := spec
	resized.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 20}
	if !appv1alpha1.SpecRollsRelease(spec, grown) {
		t.Fatal("attaching a disk must roll a release")
	}
	if appv1alpha1.SpecRollsRelease(grown, resized) {
		t.Fatal("growing a disk online must not roll a release")
	}
}

// TestSpecRollsReleaseIgnoresDefaultSpellings pins the spellings the release
// fingerprint normalizes but a raw field comparison does not: a repository
// service's branch left empty and set to the default branch name the same
// (artifactIdentityOf), a port left unset and set to the default port the
// same (EffectivePort), and a type left empty and set to web_service the
// same (releaseFingerprintOf). Writers store the caller's spelling (a
// create that omits the branch, a sync that names it), so comparing raw
// minted a phantom deploy row for a patch that changed no fingerprint.
func TestSpecRollsReleaseIgnoresDefaultSpellings(t *testing.T) {
	repo := "https://github.com/bex-co/bex.git"
	noRoll := []struct {
		name   string
		before appv1alpha1.AppSpec
		after  appv1alpha1.AppSpec
	}{
		{"branch omitted then named", appv1alpha1.AppSpec{Repo: repo}, appv1alpha1.AppSpec{Repo: repo, Branch: appv1alpha1.DefaultBranch}},
		{"branch named then omitted", appv1alpha1.AppSpec{Repo: repo, Branch: appv1alpha1.DefaultBranch}, appv1alpha1.AppSpec{Repo: repo}},
		{"port unset then default", appv1alpha1.AppSpec{Repo: repo}, appv1alpha1.AppSpec{Repo: repo, Port: appv1alpha1.DefaultPort}},
		{"type omitted then web_service", appv1alpha1.AppSpec{Repo: repo}, appv1alpha1.AppSpec{Repo: repo, Type: appv1alpha1.TypeWebService}},
	}
	for _, tc := range noRoll {
		if appv1alpha1.SpecRollsRelease(tc.before, tc.after) {
			t.Errorf("%s: SpecRollsRelease = true, want false", tc.name)
		}
		if desiredAppReleaseIdentity(tc.before) != desiredAppReleaseIdentity(tc.after) {
			t.Errorf("%s: release identities differ, so this case does not pin a no-op", tc.name)
		}
	}
	// The normalizations are gated exactly as the fingerprint gates them:
	// without a repository the branch is fingerprinted verbatim, and a
	// non-default port or type is a real change.
	rolls := []struct {
		name   string
		before appv1alpha1.AppSpec
		after  appv1alpha1.AppSpec
	}{
		{"branch named on a repo-less spec", appv1alpha1.AppSpec{}, appv1alpha1.AppSpec{Branch: appv1alpha1.DefaultBranch}},
		{"port unset then non-default", appv1alpha1.AppSpec{Repo: repo}, appv1alpha1.AppSpec{Repo: repo, Port: 3000}},
		{"type omitted then static site", appv1alpha1.AppSpec{Repo: repo}, appv1alpha1.AppSpec{Repo: repo, Type: appv1alpha1.TypeStaticSite}},
	}
	for _, tc := range rolls {
		if !appv1alpha1.SpecRollsRelease(tc.before, tc.after) {
			t.Errorf("%s: SpecRollsRelease = false, want true", tc.name)
		}
	}
}

func TestClearCacheAppliesOnlyMatchingRelease(t *testing.T) {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Generation: 3,
			Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration:           "3",
				appv1alpha1.AnnotationClearCacheReleaseGeneration: "3",
			},
		},
	}
	if !clearCacheApplies(app) {
		t.Fatal("matching clear-cache generation must apply")
	}
	app.Annotations[appv1alpha1.AnnotationClearCacheReleaseGeneration] = "2"
	if clearCacheApplies(app) {
		t.Fatal("stale clear-cache marker must not apply to a newer release")
	}
	delete(app.Annotations, appv1alpha1.AnnotationClearCacheReleaseGeneration)
	if clearCacheApplies(app) {
		t.Fatal("absent clear-cache marker must not apply")
	}
	app.Annotations[appv1alpha1.AnnotationClearCacheReleaseGeneration] = "not-a-number"
	if clearCacheApplies(app) {
		t.Fatal("garbage clear-cache marker must not apply")
	}
}

// TestSettingsCommandEditsDemandAFreshArtifact is w4/m110 t001's contract
// pinned against a real production App.
//
// Live on 2026-09-17, a native-runtime web service created from a Public Git
// URL took three Settings saves (env var, start command, build command). Each
// opened a Config Change deploy that went live in 13-30s on the rev-1 image,
// with no Build events and pods still running the previously baked command,
// while a deploy-hook trigger of the same spec rebuilt and picked the edits up.
//
// The spec below is `qa-20260919-p13-web`'s, read verbatim from the Hetzner app
// cluster (`tea-d98210cbbpdc73dcrkvg`) while it served. Its artifact
// fingerprint below is the one that App's status carried, so this test also
// proves the operator binary in production computes identity from exactly this
// code: if the constant stops matching, the identity inputs moved and the
// deployed fingerprints can no longer be reasoned about from this file.
func TestSettingsCommandEditsDemandAFreshArtifact(t *testing.T) {
	const (
		liveArtifact = "artifact-v1:737b9bce64c8652cae5f0d19239c6f471a82f7ea5174a9f09e68c9a42476e5e0"
		liveImage    = "zot.bex-registry.svc:5000/tea-d98210cbbpdc73dcrkvg/" +
			"tea-d98210cbbpdc73dcrkvg-qa-20260919-p13-web:gen-1@sha256:8ec7ee9d98f2d1960abf21bafea50f1c8402978ca49ee92048b5002d0abcf73c"
	)
	live := appv1alpha1.AppSpec{
		AutoDeploy: true, Branch: "main", BuildCommand: "npm install", Builder: "native",
		Port: 3000, Repo: "https://github.com/render-examples/express-hello-world",
		Runtime: "node", StartCommand: "npm start", Subdomain: "qa-20260919-p13-web",
		Tier: "free", Type: "web_service",
	}
	if got := desiredAppReleaseIdentity(live); got.artifact != liveArtifact {
		t.Fatalf("artifact identity of the live prod spec = %q, want the fingerprint that App's status carried", got.artifact)
	}
	liveRelease := desiredAppReleaseIdentity(live).release

	// The two Settings edits, each applied to the live spec on its own.
	for _, tc := range []struct {
		name string
		edit func(*appv1alpha1.AppSpec)
	}{
		{"start command", func(s *appv1alpha1.AppSpec) {
			s.StartCommand = `sh -c "echo QAENV:$QA_TEST_VAR && npm start"`
		}},
		{"build command", func(s *appv1alpha1.AppSpec) {
			s.BuildCommand = "npm install && echo QA_BUILD_MARKER"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{Spec: *live.DeepCopy()}
			app.Generation = 6
			app.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "6"}
			app.Status.ArtifactFingerprint = liveArtifact
			app.Status.ReleaseFingerprint = liveRelease
			app.Status.ArtifactImage = liveImage
			app.Status.Image = liveImage
			app.Status.ActiveRevision = "rev-1"
			app.Status.ReleaseGeneration = 1
			app.Status.ObservedGeneration = 1
			app.Status.Phase = appv1alpha1.PhaseRunning
			tc.edit(&app.Spec)

			decision := prepareAppReleaseDecision(app, nil)
			if !decision.artifactChanged {
				t.Fatalf("%s edit left the artifact unchanged — the deploy would roll the stale image", tc.name)
			}
			if !decision.releaseChanged {
				t.Fatalf("%s edit left the release unchanged", tc.name)
			}
			// The reuse gate is what actually decides "build or roll the old
			// image", so assert it directly rather than only the fingerprints.
			if image, resolved := reusableArtifactImage(app, decision); resolved || image != "" {
				t.Fatalf("%s edit reused %q (resolved=%v); a rebuild is owed", tc.name, image, resolved)
			}
			if app.Status.ReleaseGeneration != 6 {
				t.Fatalf("releaseGeneration = %d, want the requested generation 6 (a fresh gen-N build tag)",
					app.Status.ReleaseGeneration)
			}
		})
	}
}

func TestSuccessfulReleaseGenerationLegacyBoundary(t *testing.T) {
	for _, tc := range []struct {
		name                                       string
		active, release, artifact, releaseArtifact string
		want                                       int64
	}{
		{name: "legacy image", want: 4},
		{name: "modern release attempt", release: "release", want: 0},
		{name: "modern artifact attempt", artifact: "artifact", want: 0},
		{name: "modern release artifact", releaseArtifact: "artifact", want: 0},
		{name: "legacy revision name", active: "old-revision", release: "release", want: 4},
		{name: "served revision wins", active: "rev-2", release: "release", want: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{
				Image: "image", ObservedGeneration: 4, ActiveRevision: tc.active,
				ReleaseFingerprint: tc.release, ArtifactFingerprint: tc.artifact,
				ReleaseArtifactFingerprint: tc.releaseArtifact,
			}}
			if got := successfulReleaseGeneration(app); got != tc.want {
				t.Fatalf("successful generation = %d, want %d", got, tc.want)
			}
		})
	}
}

// w4/m163: a manual deploy coalesced into the pending slot while a static
// site's release built stayed queued forever, because the published site
// never reconciled again. The settled release must report the slot as owed.
func TestPendingReleaseOwedAfterTheCurrentReleaseSettles(t *testing.T) {
	for _, tc := range []struct {
		release, pending int64
		want             bool
	}{
		{5, 6, true},
		{5, 0, false},
		{6, 6, false},
	} {
		app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{ReleaseGeneration: tc.release, PendingReleaseGeneration: tc.pending}}
		if got := pendingReleaseOwed(app); got != tc.want {
			t.Errorf("release %d pending %d: owed = %v, want %v", tc.release, tc.pending, got, tc.want)
		}
	}
}

// requestedReleaseCase is a service that serves release 2, with release 3
// stamped and not adopted and a save pending at generation 4 (w22/m787):
// served is release 2's spec, requested release 3's and saved the spec after
// the save. record writes the record bex-api keeps of release gen's spec.
type requestedReleaseCase struct {
	served, requested, saved appv1alpha1.AppSpec
}

func newRequestedReleaseCase() requestedReleaseCase {
	c := requestedReleaseCase{served: appv1alpha1.AppSpec{Repo: "https://github.com/acme/web", Branch: "main", HealthCheckPath: "/", RestartedAt: "t2"}}
	c.requested = c.served
	c.requested.RestartedAt, c.requested.MaxShutdownDelaySeconds = "t3", new(int32(300))
	c.saved = c.requested
	c.saved.Branch, c.saved.MaxShutdownDelaySeconds = "next", new(int32(120))
	return c
}

func (c requestedReleaseCase) record(t *testing.T, gen int64) string {
	t.Helper()
	app := &appv1alpha1.App{}
	if err := appv1alpha1.SetRequestedRelease(app, gen, c.requested); err != nil {
		t.Fatal(err)
	}
	return app.Annotations[appv1alpha1.AnnotationRequestedRelease]
}

// app is the service with rec as its record ("" for none).
func (c requestedReleaseCase) app(rec string) *appv1alpha1.App {
	id := desiredAppReleaseIdentity(c.served)
	a := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Generation: 4, Annotations: map[string]string{
			appv1alpha1.AnnotationReleaseGeneration:       "3",
			appv1alpha1.AnnotationPendingSourceGeneration: "4",
		}},
		Spec: c.saved,
		Status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseRunning, Image: "registry.example/acme/web@sha256:two", ActiveRevision: "rev-2",
			ReleaseGeneration: 2, ArtifactFingerprint: id.artifact, ReleaseArtifactFingerprint: id.artifact, ReleaseFingerprint: id.release,
		},
	}
	if rec != "" {
		a.Annotations[appv1alpha1.AnnotationRequestedRelease] = rec
	}
	return a
}

// w22/m787: a deploy stamped before a save held for the next deploy, which the
// operator had not adopted when the save landed, runs on the spec bex-api
// recorded it was requested with, and the save still reads as not deployed.
func TestARequestedReleaseRunsOnTheSpecItWasRequestedWith(t *testing.T) {
	c := newRequestedReleaseCase()
	view := releaseView(c.saved, c.requested)
	want := desiredAppReleaseIdentity(view)
	a := c.app(c.record(t, 3))
	decision := prepareAppReleaseDecision(a, nil)
	if decision.requested == nil || !decision.releaseChanged || decision.sourcePending {
		t.Fatalf("decision = %+v, want release 3 adopted on its requested spec", decision)
	}
	if decision.requested.Branch != "main" || *decision.requested.MaxShutdownDelaySeconds != 300 {
		t.Fatalf("the pass runs branch %q, delay %d; want the requested main and 300", decision.requested.Branch, *decision.requested.MaxShutdownDelaySeconds)
	}
	if a.Status.ReleaseGeneration != 3 || a.Status.ReleaseFingerprint != want.release || a.Status.ReleaseArtifactFingerprint != want.artifact ||
		decision.desired != want || !decision.artifactChanged {
		t.Fatalf("status %+v, decision %+v; want release 3 with its requested identity %+v", a.Status, decision, want)
	}
	if a.Status.ReleaseSettingsFingerprint != releaseSettingsFingerprint(view) || a.Status.ReleaseSettingsFingerprint == releaseSettingsFingerprint(c.saved) {
		t.Fatal("the release's settings must be its requested ones, so the save still reads as not deployed")
	}
	if a.Spec.Branch != "next" {
		t.Fatal("the decision must not write the saved spec")
	}
}

// w36/018: a save that lands beside a deploy is written as bex-api decides it
// on the live App: pending a generation above the deploy's, with the spec the
// deploy was requested with on record. Whether the operator adopts the deploy
// before the save or after it, the deploy builds and runs once, on that spec,
// and the saved source starts nothing when it settles. So does the deploy a
// Resume opened, while the App still reads suspended (w36/030).
func TestASaveBesideADeployStartsNoReleaseOfItsOwn(t *testing.T) {
	for name, tc := range map[string]struct{ adoptedFirst, resume bool }{
		"the save lands before the adoption":                     {},
		"the save lands while the deploy builds":                 {adoptedFirst: true},
		"the save lands before a Resume's deploy is adopted":     {resume: true},
		"the save lands while the deploy a Resume opened builds": {adoptedFirst: true, resume: true},
	} {
		t.Run(name, func(t *testing.T) {
			c := newRequestedReleaseCase()
			c.served.Suspended, c.requested.Suspended, c.saved.Suspended = tc.resume, tc.resume, tc.resume
			a := c.app(c.record(t, 3))
			if tc.resume {
				a.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = "3"
			}
			view := releaseView(c.saved, c.requested)
			want := desiredAppReleaseIdentity(view)
			if tc.adoptedFirst {
				beside := *a
				beside.Annotations = maps.Clone(a.Annotations)
				delete(beside.Annotations, appv1alpha1.AnnotationPendingSourceGeneration)
				delete(beside.Annotations, appv1alpha1.AnnotationRequestedRelease)
				beside.Generation, beside.Spec = 3, c.requested
				prepareAppReleaseDecision(&beside, nil)
				a.Status = beside.Status
			} else if decision := prepareAppReleaseDecision(a, nil); decision.requested == nil || decision.desired != want {
				t.Fatalf("decision = %+v; want release 3 adopted on the spec it was requested with", decision)
			}

			a.Status.Phase = appv1alpha1.PhaseBuilding
			decision := prepareAppReleaseDecision(a, &view)
			if a.Status.ReleaseGeneration != 3 || !decision.pinned || decision.desired != want || a.Status.ReleaseFingerprint != want.release {
				t.Fatalf("decision = %+v, release %d; want release 3 building the spec it was requested with", decision, a.Status.ReleaseGeneration)
			}
			if image, _ := reusableArtifactImage(a, decision); image != "" {
				t.Fatalf("release 3 reuses %q, want its own build", image)
			}

			a.Status.Phase, a.Status.ActiveRevision = appv1alpha1.PhaseRunning, "rev-3"
			a.Status.ArtifactFingerprint = a.Status.ReleaseArtifactFingerprint
			decision = prepareAppReleaseDecision(a, nil)
			if !decision.sourcePending || decision.releaseChanged || decision.artifactChanged ||
				a.Status.ReleaseGeneration != 3 || a.Status.PendingReleaseGeneration != 0 || a.Status.ReleaseFingerprint != want.release {
				t.Fatalf("decision = %+v, release %d pending %d; want the live release 3 kept and the save waiting",
					decision, a.Status.ReleaseGeneration, a.Status.PendingReleaseGeneration)
			}
		})
	}
}

// w37/m977: a suspend ends the release in flight, and a Resume's release
// replaces it: the operator adopts the Resume's at once rather than after it.
func TestAResumesReleaseReplacesTheOneItsSuspendEnded(t *testing.T) {
	c := newRequestedReleaseCase()
	c.saved = c.requested
	a := c.app("")
	delete(a.Annotations, appv1alpha1.AnnotationPendingSourceGeneration)
	a.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = "3"
	a.Spec.Suspended = true
	a.Status.Phase, a.Status.ActiveRevision = appv1alpha1.PhaseBuilding, "rev-1"
	view := c.served
	view.Suspended = true
	if decision := prepareAppReleaseDecision(a, &view); decision.pinned || !decision.releaseChanged || a.Status.ReleaseGeneration != 3 {
		t.Fatalf("decision = %+v, release %d; want the Resume's release 3 adopted over release 2", decision, a.Status.ReleaseGeneration)
	}
}

// w22/m787: only a record of the stamped release counts. One for an older
// stamp, an unreadable one or none keeps today's hold: the release is held
// with the save and owed nothing.
func TestARequestedReleaseWithoutItsRecordIsHeldWithTheSave(t *testing.T) {
	c := newRequestedReleaseCase()
	for name, rec := range map[string]string{
		"a record of an older release": c.record(t, 2),
		"an unreadable record":         "{",
		"no record":                    "",
	} {
		t.Run(name, func(t *testing.T) {
			a := c.app(rec)
			decision := prepareAppReleaseDecision(a, nil)
			if decision.requested != nil || !decision.sourcePending || a.Status.ReleaseGeneration != 2 || a.Status.PendingReleaseGeneration != 0 {
				t.Fatalf("decision = %+v, release %d pending %d; want release 3 held with the save", decision, a.Status.ReleaseGeneration, a.Status.PendingReleaseGeneration)
			}
		})
	}
}

// w22/m787: a record never overrides a canceled request, a suspended service
// or a first release, which reads the saved source (w21/051).
func TestARequestedReleaseYieldsToACancelASuspendAndAFirstRelease(t *testing.T) {
	c := newRequestedReleaseCase()
	t.Run("a canceled request", func(t *testing.T) {
		a := c.app(c.record(t, 3))
		a.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "3"
		if decision := prepareAppReleaseDecision(a, nil); decision.requested != nil || !decision.canceled || a.Status.ReleaseGeneration != 2 {
			t.Fatalf("decision = %+v, release %d; want the cancel to keep release 2", decision, a.Status.ReleaseGeneration)
		}
	})
	t.Run("a suspended service", func(t *testing.T) {
		a := c.app(c.record(t, 3))
		a.Spec.Suspended = true
		if decision := prepareAppReleaseDecision(a, nil); decision.requested != nil || a.Status.ReleaseGeneration != 2 {
			t.Fatalf("decision = %+v, release %d; want nothing adopted while suspended", decision, a.Status.ReleaseGeneration)
		}
	})
	t.Run("a first release reads the saved source", func(t *testing.T) {
		a := c.app(c.record(t, 1))
		a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "1"
		a.Status = appv1alpha1.AppStatus{}
		decision := prepareAppReleaseDecision(a, nil)
		if decision.requested != nil || decision.desired != desiredAppReleaseIdentity(c.saved) || a.Status.ReleaseGeneration != 1 {
			t.Fatalf("decision = %+v, release %d; want release 1 from the saved spec (w21/051)", decision, a.Status.ReleaseGeneration)
		}
	})
}

// w22/m787: behind a release in flight the requested release waits in the
// latest-pending slot, owed, so the pass that settles the release in flight
// comes back for it. Without a record it is owed nothing, as before.
func TestARequestedReleaseIsOwedBehindAReleaseInFlight(t *testing.T) {
	c := newRequestedReleaseCase()
	for rec, owed := range map[string]int64{c.record(t, 3): 3, "": 0} {
		a := c.app(rec)
		a.Status.Phase = appv1alpha1.PhaseDeploying
		a.Status.ActiveRevision = "rev-1"
		heldView := c.served
		decision := prepareAppReleaseDecision(a, &heldView)
		if !decision.pinned || decision.requested != nil || a.Status.ReleaseGeneration != 2 || a.Status.PendingReleaseGeneration != owed {
			t.Fatalf("recorded %v: decision = %+v, release %d pending %d; want release 2 pinned with %d owed",
				rec != "", decision, a.Status.ReleaseGeneration, a.Status.PendingReleaseGeneration, owed)
		}
	}
}

// TestStampReleaseStart pins w4/449's dispatch record: a forward move of the
// release generation stamps that generation's start, while a cancel's revert,
// a survivor's redispatch, an unchanged generation and a re-stamp of an
// already-recorded generation keep the record they had.
func TestStampReleaseStart(t *testing.T) {
	now := time.Date(2026, 11, 1, 2, 13, 59, 0, time.UTC)
	prior := &appv1alpha1.ReleaseStart{Generation: 4, StartedAt: "2026-10-31T00:00:00Z"}
	for _, tc := range []struct {
		name          string
		before, after int64
		record        *appv1alpha1.ReleaseStart
		want          *appv1alpha1.ReleaseStart
	}{
		{name: "first dispatch", before: 0, after: 1, want: &appv1alpha1.ReleaseStart{Generation: 1, StartedAt: "2026-11-01T02:13:59Z"}},
		{name: "forward move", before: 4, after: 6, record: prior, want: &appv1alpha1.ReleaseStart{Generation: 6, StartedAt: "2026-11-01T02:13:59Z"}},
		{name: "unchanged generation", before: 4, after: 4, record: prior, want: prior},
		{name: "cancel revert", before: 6, after: 4, record: prior, want: prior},
		{name: "already recorded", before: 3, after: 4, record: prior, want: prior},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{}
			app.Status.ReleaseGeneration = tc.after
			app.Status.ReleaseStart = tc.record
			stampReleaseStart(app, tc.before, now)
			if !reflect.DeepEqual(app.Status.ReleaseStart, tc.want) {
				t.Fatalf("releaseStart = %+v, want %+v", app.Status.ReleaseStart, tc.want)
			}
		})
	}
}

// TestStampReadersAgreeWithTheBackend pins the cross-module contract on the
// release-generation stamps: a generation that is absent, unparsable, or not
// positive reads as absent on every stamp. The backend's store package parses
// the same annotations with that rule, so an operator reader that accepted
// "0" would see a release the backend does not (and a cancel it recorded
// would not settle the same way here).
func TestStampReadersAgreeWithTheBackend(t *testing.T) {
	readers := map[string]func(*appv1alpha1.App) (int64, bool){
		"CanceledReleaseGeneration": func(app *appv1alpha1.App) (int64, bool) {
			return canceledReleaseGeneration(app)
		},
		"SurvivingReleaseGeneration": func(app *appv1alpha1.App) (int64, bool) {
			return survivingReleaseGeneration(app)
		},
		"StampedReleaseGeneration": func(app *appv1alpha1.App) (int64, bool) {
			return stampedReleaseGeneration(app)
		},
	}
	keys := map[string]string{
		"CanceledReleaseGeneration":  appv1alpha1.AnnotationCanceledReleaseGeneration,
		"SurvivingReleaseGeneration": appv1alpha1.AnnotationSurvivingReleaseGeneration,
		"StampedReleaseGeneration":   appv1alpha1.AnnotationReleaseGeneration,
	}
	names := []string{"CanceledReleaseGeneration", "SurvivingReleaseGeneration", "StampedReleaseGeneration"}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			read := readers[name]
			key := keys[name]
			for _, raw := range []string{"0", "-2", "not-a-generation", ""} {
				app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{key: raw}}}
				if generation, ok := read(app); ok {
					t.Fatalf("%s %q = (%d, true), want ok=false", key, raw, generation)
				}
			}
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{key: "7"}}}
			if generation, ok := read(app); !ok || generation != 7 {
				t.Fatalf("%s \"7\" = (%d, %v), want (7, true)", key, generation, ok)
			}
		})
	}
}

// TestSpecBuildsMatchesTheArtifactFingerprint is the same guard for the build
// (w34-routine/642): bex-api asks appv1alpha1.SpecBuilds whether a saved change
// builds, and SpecChangesBuildSettings whether only a build can apply it, while
// the operator decides by its artifact fingerprint and records its build
// settings one. A field the two sides read apart would build the wrong commit,
// or force a build no setting asked for.
func TestSpecBuildsMatchesTheArtifactFingerprint(t *testing.T) {
	base := appv1alpha1.AppSpec{
		Repo: "https://github.com/bex-co/bex.git", Branch: "main", RootDir: "web", BuildCommand: "make", StartCommand: "./app", Port: 3000,
	}
	builders := map[string]func(*appv1alpha1.AppSpec){
		"native":      func(s *appv1alpha1.AppSpec) { s.Runtime = "go" },
		"dockerfile":  func(s *appv1alpha1.AppSpec) { s.Runtime = "docker" },
		"auto":        func(s *appv1alpha1.AppSpec) { s.Builder = build.BuilderAuto },
		"buildpack":   func(s *appv1alpha1.AppSpec) { s.Builder = build.BuilderBuildpack },
		"static site": func(s *appv1alpha1.AppSpec) { s.Type = appv1alpha1.TypeStaticSite },
	}
	changes := map[string]func(*appv1alpha1.AppSpec){
		"nothing":             func(*appv1alpha1.AppSpec) {},
		"the default branch":  func(s *appv1alpha1.AppSpec) { s.Branch = "" },
		"a literal variable":  func(s *appv1alpha1.AppSpec) { s.Env = []appv1alpha1.EnvVar{{Name: "MODE", Value: "a"}} },
		"a buildpack setting": func(s *appv1alpha1.AppSpec) { s.Env = []appv1alpha1.EnvVar{{Name: "BP_NODE_VERSION", Value: "24"}} },
		"a variable from a Secret": func(s *appv1alpha1.AppSpec) {
			s.Env = []appv1alpha1.EnvVar{{Name: "URL", ValueFrom: &appv1alpha1.EnvVarSource{SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "db", Key: "uri"}}}}
		},
	}
	for field := range appSpecIdentityClasses {
		changes[field] = func(s *appv1alpha1.AppSpec) {
			mutateIdentityTestField(reflect.ValueOf(s).Elem().FieldByName(field))
		}
	}
	for kind, builtBy := range builders {
		before := base
		builtBy(&before)
		for name, change := range changes {
			after := before
			change(&after)
			if got, want := appv1alpha1.SpecBuilds(before, after),
				desiredAppReleaseIdentity(after).artifact != desiredAppReleaseIdentity(before).artifact; got != want {
				t.Errorf("%s, %s: SpecBuilds = %v, the artifact fingerprint changed = %v", kind, name, got, want)
			}
			if got, want := appv1alpha1.SpecChangesBuildSettings(before, after),
				buildSettingsFingerprint(after) != buildSettingsFingerprint(before); got != want {
				t.Errorf("%s, %s: SpecChangesBuildSettings = %v, the build settings fingerprint changed = %v", kind, name, got, want)
			}
		}
	}
}
