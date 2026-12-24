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

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// alwaysOnWebApp is a paid web service: no auto-sleep window, so only its owner's
// suspension can park it.
func alwaysOnWebApp(namespace string) *appv1alpha1.App {
	app := activeApp(namespace)
	app.Spec.Tier = "starter"
	app.Spec.IdleTTLSeconds = 0
	return app
}

// resumeIntoReleaseThree serves release 1, suspends the service, and opens the
// release a Resume opens (w5/m773): a new image at release 3, marked as the
// resume's, with the App still suspended.
func resumeIntoReleaseThree(t *testing.T, r *AppReconciler, cl client.Client, nn types.NamespacedName) string {
	t.Helper()
	served, _ := serveReleaseOne(t, r, cl, nn)
	setSuspendedAt(t, cl, nn, true, 2)
	reconcileTwice(t, r, nn)
	setDeploymentStatus(t, cl, nn, statusDrained)
	if got := deploymentReplicas(t, cl, nn); got != 0 {
		t.Fatalf("setup: suspended replicas = %d, want 0", got)
	}
	updateApp(t, cl, nn, func(a *appv1alpha1.App) {
		a.Spec.Image = "nginx:3"
		a.Generation = 3
		a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "3"
		a.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = "3"
	})
	return served
}

// TestResumeRollsItsReleaseBehindTheSuspendedAnswer is w5/m773 t004: the
// release a Resume opened rolls out from zero while the App still reads
// suspended. Render's resumed service "is not serving again until that deploy
// is live", so the release it served before the suspension never starts, and
// the public host keeps the suspended answer until bex-api lifts the
// suspension; then the host serves the new release.
func TestResumeRollsItsReleaseBehindTheSuspendedAnswer(t *testing.T) {
	app := alwaysOnWebApp("tea-m773")
	r, cl, nn := lifecycleFixture(t, app)
	served := resumeIntoReleaseThree(t, r, cl, nn)

	reconcileTwice(t, r, nn)
	if got := deploymentTemplateRevision(t, cl, nn); got == served || got == "" {
		t.Fatalf("template revision = %q, want the resume's release, never the served %q started first", got, served)
	}
	if got := deploymentReplicas(t, cl, nn); got != 1 {
		t.Fatalf("replicas while the resume's release rolls = %d, want 1", got)
	}
	if got := ingressBackendName(t, cl, nn); got != activatorAliasName(app.Name) {
		t.Fatalf("backend while the resume's release rolls = %q, want the activator's suspended answer", got)
	}
	if live := liveApp(t, cl, nn); live.Status.Phase == appv1alpha1.PhaseRunning || live.Status.ActiveRevision != served {
		t.Fatalf("before its pods are ready the App reads %q on %q, want the served %q not yet replaced", live.Status.Phase, live.Status.ActiveRevision, served)
	}

	// Its pods are ready: the release is live, which bex-api reads to close
	// the deploy, and the host still answers suspended until the lift.
	setDeploymentStatus(t, cl, nn, statusRolledOut)
	reconcileTwice(t, r, nn)
	live := liveApp(t, cl, nn)
	if live.Status.Phase != appv1alpha1.PhaseRunning || live.Status.ActiveRevision == served || live.Status.ReleaseGeneration != 3 {
		t.Fatalf("after the rollout the App reads %q on %q at release %d, want Running on release 3", live.Status.Phase, live.Status.ActiveRevision, live.Status.ReleaseGeneration)
	}
	if got := ingressBackendName(t, cl, nn); got != activatorAliasName(app.Name) {
		t.Fatalf("backend before the lift = %q, want the suspended answer", got)
	}

	// bex-api lifts the suspension once the deploy is live.
	updateApp(t, cl, nn, func(a *appv1alpha1.App) {
		a.Spec.Suspended = false
		a.Generation = 4
		delete(a.Annotations, appv1alpha1.AnnotationResumeReleaseGeneration)
	})
	reconcileTwice(t, r, nn)
	if got := ingressBackendName(t, cl, nn); got != app.Name {
		t.Fatalf("backend after the lift = %q, want the App's own Service", got)
	}
	if got := deploymentReplicas(t, cl, nn); got != 1 {
		t.Fatalf("replicas after the lift = %d, want 1", got)
	}
}

// TestASaveBesideAResumeWaitsForTheNextDeploy is w36/030: a save made while a
// Resume's release is on its way waits for the next deploy, as one behind any
// deploy does. Whether the operator had adopted that release or not, it rolls
// out on the spec the Resume requested, and the save starts nothing once the
// suspension lifts.
func TestASaveBesideAResumeWaitsForTheNextDeploy(t *testing.T) {
	for name, adopted := range map[string]bool{"before the adoption": false, "after the adoption": true} {
		t.Run(name, func(t *testing.T) {
			app := alwaysOnWebApp("tea-w36030")
			r, cl, nn := lifecycleFixture(t, app)
			served := resumeIntoReleaseThree(t, r, cl, nn)
			if adopted {
				reconcileTwice(t, r, nn)
				live := liveApp(t, cl, nn)
				if spec, err := r.adoptedReleaseSpec(t.Context(), &live, 3); err != nil || spec == nil || spec.Image != "nginx:3" {
					t.Fatalf("adopted spec of release 3 = %+v, %v; want it recorded, for the release to run once the saved spec moves on", spec, err)
				}
			}
			updateApp(t, cl, nn, func(a *appv1alpha1.App) {
				if !adopted {
					if err := appv1alpha1.SetRequestedRelease(a, 3, a.Spec); err != nil {
						t.Fatal(err)
					}
				}
				a.Spec.Image, a.Spec.HealthCheckPath = "nginx:4", "/saved"
				a.Generation = 4
				a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] = "4"
			})
			assertRelease := func(when string) {
				t.Helper()
				var dep appsv1.Deployment
				if err := cl.Get(t.Context(), nn, &dep); err != nil {
					t.Fatal(err)
				}
				c := dep.Spec.Template.Spec.Containers[0]
				if rev := deploymentTemplateRevision(t, cl, nn); rev == served || c.Image != "nginx:3" || ptr.Deref(probedHealthCheckPath(c), "") == "/saved" {
					t.Fatalf("%s the template is %q running %q probed at %q, want the Resume's release on nginx:3", when, rev, c.Image, ptr.Deref(probedHealthCheckPath(c), ""))
				}
				if got := liveApp(t, cl, nn).Status.ReleaseGeneration; got != 3 {
					t.Fatalf("%s release = %d, want the Resume's 3", when, got)
				}
			}
			reconcileTwice(t, r, nn)
			assertRelease("while it rolls")
			setDeploymentStatus(t, cl, nn, statusRolledOut)
			reconcileTwice(t, r, nn)
			if live := liveApp(t, cl, nn); live.Status.Phase != appv1alpha1.PhaseRunning || live.Status.ActiveRevision == served {
				t.Fatalf("after the rollout the App reads %q on %q, want Running on the Resume's release", live.Status.Phase, live.Status.ActiveRevision)
			}
			updateApp(t, cl, nn, func(a *appv1alpha1.App) {
				a.Spec.Suspended = false
				a.Generation = 5
				a.EndResume()
			})
			reconcileTwice(t, r, nn)
			assertRelease("after the lift")
		})
	}
}

// TestFailedResumeParksTheServedReleaseAgain: a resume deploy that fails drops
// its marker (bex-api), and the App, still suspended, parks at zero with the
// release it served before back on its template, as a suspend mid-rollout does
// (w1/m172). Nothing served ever started (w5/m773).
func TestFailedResumeParksTheServedReleaseAgain(t *testing.T) {
	app := alwaysOnWebApp("tea-m773")
	r, cl, nn := lifecycleFixture(t, app)
	served := resumeIntoReleaseThree(t, r, cl, nn)
	reconcileTwice(t, r, nn)
	if got := deploymentReplicas(t, cl, nn); got != 1 {
		t.Fatalf("setup: replicas while the resume's release rolls = %d, want 1", got)
	}

	updateApp(t, cl, nn, func(a *appv1alpha1.App) {
		delete(a.Annotations, appv1alpha1.AnnotationResumeReleaseGeneration)
	})
	reconcileTwice(t, r, nn)
	if got := deploymentReplicas(t, cl, nn); got != 0 {
		t.Fatalf("replicas after the failed resume = %d, want 0", got)
	}
	if got := deploymentTemplateRevision(t, cl, nn); got != served {
		t.Fatalf("template after the failed resume = %q, want the served %q back", got, served)
	}
	if got := ingressBackendName(t, cl, nn); got != activatorAliasName(app.Name) {
		t.Fatalf("backend after the failed resume = %q, want the suspended answer", got)
	}
	if got := appPhase(t, cl, nn); got != appv1alpha1.PhaseHibernated {
		t.Fatalf("phase after the failed resume = %q, want Hibernated", got)
	}
}

// TestResumeRollsAWorker: a background worker's resume runs its release and
// reports it Running while the App still reads suspended, so the deploy can go
// live (w5/m773).
func TestResumeRollsAWorker(t *testing.T) {
	app := heldWorkerApp("tea-m773")
	r, cl, nn := lifecycleFixture(t, app)
	served := resumeIntoReleaseThree(t, r, cl, nn)
	reconcileTwice(t, r, nn)
	if got := deploymentTemplateRevision(t, cl, nn); got == served {
		t.Fatalf("worker template = %q, want the resume's release", got)
	}
	if got := deploymentReplicas(t, cl, nn); got != 1 {
		t.Fatalf("worker replicas while the resume's release rolls = %d, want 1", got)
	}
	setDeploymentStatus(t, cl, nn, statusRolledOut)
	reconcileTwice(t, r, nn)
	if live := liveApp(t, cl, nn); live.Status.Phase != appv1alpha1.PhaseRunning || live.Status.ActiveRevision == served {
		t.Fatalf("worker after the rollout reads %q on %q, want Running on the resume's release", live.Status.Phase, live.Status.ActiveRevision)
	}
}

// TestSuspendedAppBuildsOnlyTheResumeRelease: a suspended App reuses the image
// it served instead of building a newer release, unless that release is the
// one its Resume opened (w5/m773).
func TestSuspendedAppBuildsOnlyTheResumeRelease(t *testing.T) {
	app := &appv1alpha1.App{}
	app.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"}
	app.Spec.Repo = "https://github.com/bex-co/hello"
	app.Spec.Suspended = true
	app.Status.Image = "registry.example/app:gen-1"
	decision := appReleaseDecision{artifactChanged: true}
	if image, resolved := reusableArtifactImage(app, decision); resolved || image != app.Status.Image {
		t.Fatalf("suspended: reusable = %q resolved %v, want the served image unresolved", image, resolved)
	}
	app.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = "3"
	if image, resolved := reusableArtifactImage(app, decision); resolved || image != "" {
		t.Fatalf("resume: reusable = %q resolved %v, want nothing, so the release builds", image, resolved)
	}
}

// TestResumeRollsACronJobsRelease: a cron job's resume deploy puts its release
// on the schedule while the schedule stays suspended, and reports it on
// Hibernated, which bex-api reads as the deploy going live; once the suspension
// lifts, the schedule runs that release (w5/m773).
func TestResumeRollsACronJobsRelease(t *testing.T) {
	app := heldWorkerApp("tea-m773")
	app.Spec.Type = appv1alpha1.TypeCronJob
	app.Spec.Schedule = "0 9 * * 1-5"
	app.Spec.Tier = "starter"
	r, cl, nn := lifecycleFixture(t, app)
	reconcileTwice(t, r, nn)
	setSuspendedAt(t, cl, nn, true, 2)
	reconcileTwice(t, r, nn)
	if got := liveApp(t, cl, nn); got.Status.Phase != appv1alpha1.PhaseHibernated {
		t.Fatalf("setup: suspended cron job reads %q, want Hibernated", got.Status.Phase)
	}
	updateApp(t, cl, nn, func(a *appv1alpha1.App) {
		a.Spec.Image = "nginx:3"
		a.Generation = 3
		a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "3"
		a.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = "3"
	})
	reconcileTwice(t, r, nn)

	cron := cronJobOf(t, cl, nn)
	if got := cron.Spec.JobTemplate.Spec.Template.Spec.Containers[0].Image; got != "nginx:3" {
		t.Fatalf("schedule image while the resume rolls = %q, want the resume's nginx:3", got)
	}
	if cron.Spec.Suspend == nil || !*cron.Spec.Suspend {
		t.Fatal("the schedule runs before the suspension lifts")
	}
	if live := liveApp(t, cl, nn); live.Status.Phase != appv1alpha1.PhaseHibernated || live.Status.ReleaseGeneration != 3 ||
		live.Status.ActiveRevision != releaseRevision(&live) {
		t.Fatalf("cron job reads %q on %q at release %d, want Hibernated on release 3", live.Status.Phase, live.Status.ActiveRevision, live.Status.ReleaseGeneration)
	}

	updateApp(t, cl, nn, func(a *appv1alpha1.App) {
		a.Spec.Suspended = false
		a.Generation = 4
		delete(a.Annotations, appv1alpha1.AnnotationResumeReleaseGeneration)
	})
	reconcileTwice(t, r, nn)
	cron = cronJobOf(t, cl, nn)
	if cron.Spec.Suspend != nil && *cron.Spec.Suspend || cron.Spec.JobTemplate.Spec.Template.Spec.Containers[0].Image != "nginx:3" {
		t.Fatalf("after the lift the schedule is suspended %v on %q, want running nginx:3", cron.Spec.Suspend, cron.Spec.JobTemplate.Spec.Template.Spec.Containers[0].Image)
	}
}

func cronJobOf(t *testing.T, cl client.Client, nn types.NamespacedName) batchv1.CronJob {
	t.Helper()
	var cron batchv1.CronJob
	if err := cl.Get(t.Context(), types.NamespacedName{Namespace: nn.Namespace, Name: appv1alpha1.CronJobName(nn.Name)}, &cron); err != nil {
		t.Fatal(err)
	}
	return cron
}
