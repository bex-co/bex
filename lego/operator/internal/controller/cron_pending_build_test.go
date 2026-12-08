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
	"reflect"
	"testing"

	. "github.com/onsi/gomega"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestCronControlsOverPendingBuildKeepPriorTemplate(t *testing.T) {
	for _, state := range []string{"failed", "running", "queued"} {
		t.Run(state, func(t *testing.T) {
			g := NewWithT(t)
			ctx := context.Background()
			scheme := wakeScheme()
			app := activeApp("tea-cron-hold")
			app.UID = "cron-hold-uid"
			app.Spec.Type = appv1alpha1.TypeCronJob
			app.Spec.Tier = ""
			app.Spec.Expose = false
			app.Spec.Schedule = "* * * * *"
			app.Spec.Command = "echo prior"
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
				WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
			r := wakeReconciler(cl, scheme)
			r.Registry = "zot.test:5000"
			nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}
			reconcileTwice(t, r, nn)
			var prior batchv1.CronJob
			g.Expect(cl.Get(ctx, nn, &prior)).To(Succeed())
			var live appv1alpha1.App
			g.Expect(cl.Get(ctx, nn, &live)).To(Succeed())
			priorStatus := live.Status.DeepCopy()
			if priorStatus.ActiveRevision == "" {
				t.Fatal("first cron release never became active")
			}

			releaseTwoFromSource(t, cl, nn)
			g.Expect(cl.Get(ctx, nn, &live)).To(Succeed())
			live.Spec.Command = "echo unbuilt"
			live.Spec.Env = []appv1alpha1.EnvVar{{Name: "RELEASE", Value: "unbuilt"}}
			g.Expect(cl.Update(ctx, &live)).To(Succeed())
			switch state {
			case "failed":
				storeReleaseTwoBuildFailure(t, cl, nn, appv1alpha1.ConditionBuild)
			case "queued":
				r.MaxConcurrentBuilds = 1
				g.Expect(cl.Create(ctx, buildSlotTaken(app.Namespace))).To(Succeed())
			}
			reconcileTwice(t, r, nn)

			check := func(suspended bool, schedule string) {
				t.Helper()
				var cron batchv1.CronJob
				g.Expect(cl.Get(ctx, nn, &cron)).To(Succeed())
				if cron.Spec.Suspend == nil || *cron.Spec.Suspend != suspended || cron.Spec.Schedule != schedule {
					t.Fatalf("cron controls = suspend %v schedule %q, want %v %q", cron.Spec.Suspend, cron.Spec.Schedule, suspended, schedule)
				}
				if !reflect.DeepEqual(cron.Spec.JobTemplate, prior.Spec.JobTemplate) {
					t.Fatal("pending release changed the prior cron pod template")
				}
				g.Expect(cl.Get(ctx, nn, &live)).To(Succeed())
				if live.Status.ActiveRevision != priorStatus.ActiveRevision || live.Status.Image != priorStatus.Image || live.Status.ArtifactImage != priorStatus.ArtifactImage {
					t.Fatalf("pending release became active: %+v", live.Status)
				}
				if live.Status.ReleaseGeneration != 2 {
					t.Fatalf("release generation = %d, want 2", live.Status.ReleaseGeneration)
				}
				if state == "failed" {
					condition := meta.FindStatusCondition(live.Status.Conditions, appv1alpha1.ConditionBuild)
					if condition == nil || condition.Status != metav1.ConditionFalse || condition.ObservedGeneration != 2 {
						t.Fatalf("failed build verdict lost: %+v", condition)
					}
					assertNoBuildJobs(t, cl, nn)
				} else if live.Status.Phase != appv1alpha1.PhaseBuilding {
					t.Fatalf("phase = %s, want Building while build is pending", live.Status.Phase)
				}
			}
			setSuspendedAt(t, cl, nn, true, 3)
			reconcileTwice(t, r, nn)
			check(true, "* * * * *")
			if state == "failed" && live.Status.Phase != appv1alpha1.PhaseHibernated {
				t.Fatalf("suspended phase = %s", live.Status.Phase)
			}

			setSuspendedAt(t, cl, nn, false, 4)
			g.Expect(cl.Get(ctx, nn, &live)).To(Succeed())
			live.Spec.Schedule = "*/5 * * * *"
			g.Expect(cl.Update(ctx, &live)).To(Succeed())
			reconcileTwice(t, r, nn)
			check(false, "*/5 * * * *")
			if state == "failed" && live.Status.Phase != appv1alpha1.PhaseRunning {
				t.Fatalf("resumed phase = %s", live.Status.Phase)
			}

			// Manual runs must use the same proven template and pause the schedule.
			live.Spec.RunAt = "2026-09-21T12:00:00Z"
			g.Expect(cl.Update(ctx, &live)).To(Succeed())
			reconcileTwice(t, r, nn)
			check(true, "*/5 * * * *")
			var job batchv1.Job
			key := types.NamespacedName{Namespace: nn.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, live.Spec.RunAt)}
			g.Expect(cl.Get(ctx, key, &job)).To(Succeed())
			if !reflect.DeepEqual(job.Spec.Template, prior.Spec.JobTemplate.Spec.Template) {
				t.Fatal("manual run used the unbuilt release")
			}
			job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
			g.Expect(cl.Status().Update(ctx, &job)).To(Succeed())
			res, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			if err != nil {
				t.Fatal(err)
			}
			check(false, "*/5 * * * *")
			if res.RequeueAfter == 0 {
				t.Fatal("cron run history must keep polling while a failed build is held")
			}
		})
	}
}

// w4/m185 audit, w4/m342: cron pods carry the App's environment id like
// Deployment pods, or an isolated cron could not reach its own environment's
// services (the environment boundary admits peers by it); an isolation toggle
// leaves the CronJob's template alone.
func TestIsolatedCronPodsCarryTheEnvironmentLabel(t *testing.T) {
	g := NewWithT(t)
	ctx := context.Background()
	scheme := wakeScheme()
	app := activeApp("tea-cron-isolated")
	app.UID = "cron-isolated-uid"
	app.Spec.Type = appv1alpha1.TypeCronJob
	app.Spec.Tier = ""
	app.Spec.Expose = false
	app.Spec.Schedule = "* * * * *"
	app.Spec.Command = "echo isolated"
	app.Labels[labelEnvironment] = "evm-a"
	app.Labels[labelNetworkIsolation] = "evm-a"
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
	r := wakeReconciler(cl, scheme)
	nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}
	reconcileTwice(t, r, nn)
	var cron batchv1.CronJob
	g.Expect(cl.Get(ctx, nn, &cron)).To(Succeed())
	g.Expect(cron.Spec.JobTemplate.Spec.Template.Labels).To(HaveKeyWithValue(labelEnvironment, "evm-a"))
	g.Expect(cron.Spec.JobTemplate.Spec.Template.Labels).NotTo(HaveKey(labelNetworkIsolation))
	template := cron.Spec.JobTemplate.Spec.Template.DeepCopy()

	var live appv1alpha1.App
	g.Expect(cl.Get(ctx, nn, &live)).To(Succeed())
	delete(live.Labels, labelNetworkIsolation)
	g.Expect(cl.Update(ctx, &live)).To(Succeed())
	reconcileTwice(t, r, nn)
	g.Expect(cl.Get(ctx, nn, &cron)).To(Succeed())
	g.Expect(cron.Spec.JobTemplate.Spec.Template.Labels).To(Equal(template.Labels), "an isolation toggle must not touch the cron template")
}

// w22/m845: a stale spec.runAt already on an unserved cron CR (stamped before
// the backend guard rolled out or via direct CR edit) must be acknowledged
// safely rather than firing an unsolicited manual Job or recording a fake run
// when the first deploy eventually goes live. A fresh spec.runAt stamped after
// the first release serves must execute normally.
func TestStalePreReleaseCronRunAtNeverFiresOnFirstDeploy(t *testing.T) {
	const (
		staleRunAt = "2026-12-07T10:00:00Z"
		freshRunAt = "2026-12-07T10:05:00Z"
	)

	t.Run("repo build pending then succeeds", func(t *testing.T) {
		g := NewWithT(t)
		ctx := context.Background()
		scheme := wakeScheme()
		app := activeApp("tea-cron-prerelease-repo")
		app.UID = "cron-prerelease-repo-uid"
		app.Spec.Type = appv1alpha1.TypeCronJob
		app.Spec.Tier = ""
		app.Spec.Expose = false
		app.Spec.Image = ""
		app.Spec.Repo = "https://github.com/example/cron"
		app.Spec.Branch = "main"
		app.Spec.Schedule = "*/5 * * * *"
		app.Spec.Command = "echo hello"
		app.Spec.RunAt = staleRunAt

		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
			WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
		r := wakeReconciler(cl, scheme)
		r.Registry = "zot.test:5000"
		r.BuildNamespace = "bex-builds"
		nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}

		// Reconcile while first build is running: holdPendingCronArtifact acknowledges
		// the stale runAt without creating a CronJob, manual Job, or fake run.
		reconcileTwice(t, r, nn)

		var live appv1alpha1.App
		g.Expect(cl.Get(ctx, nn, &live)).To(Succeed())
		if live.Status.ActiveRevision != "" {
			t.Fatalf("expected unserved app while build runs, got ActiveRevision=%q", live.Status.ActiveRevision)
		}
		if live.Status.ManualRunHandledAt != staleRunAt {
			t.Fatalf("ManualRunHandledAt = %q while unserved, want %q", live.Status.ManualRunHandledAt, staleRunAt)
		}
		if len(live.Status.Runs) != 0 {
			t.Fatalf("unserved status.runs = %+v, want empty", live.Status.Runs)
		}
		staleJobKey := types.NamespacedName{Namespace: nn.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, staleRunAt)}
		if err := cl.Get(ctx, staleJobKey, &batchv1.Job{}); !apierrors.IsNotFound(err) {
			t.Fatalf("stale manual Job while unserved: err=%v, want NotFound", err)
		}
		if err := cl.Get(ctx, nn, &batchv1.CronJob{}); !apierrors.IsNotFound(err) {
			t.Fatalf("CronJob created before first build succeeded: err=%v, want NotFound", err)
		}

		// Complete the build Job so the first release promotes.
		var jobs batchv1.JobList
		g.Expect(cl.List(ctx, &jobs)).To(Succeed())
		if len(jobs.Items) != 1 {
			t.Fatalf("expected 1 build job, got %d", len(jobs.Items))
		}
		buildJob := jobs.Items[0]
		buildJob.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
		g.Expect(cl.Status().Update(ctx, &buildJob)).To(Succeed())

		reconcileTwice(t, r, nn)

		g.Expect(cl.Get(ctx, nn, &live)).To(Succeed())
		if live.Status.ActiveRevision == "" || live.Status.Phase != appv1alpha1.PhaseRunning {
			t.Fatalf("after first build: phase=%q activeRevision=%q, want Running and non-empty", live.Status.Phase, live.Status.ActiveRevision)
		}
		g.Expect(cl.Get(ctx, nn, &batchv1.CronJob{})).To(Succeed())
		if err := cl.Get(ctx, staleJobKey, &batchv1.Job{}); !apierrors.IsNotFound(err) {
			t.Fatalf("stale pre-release runAt fired on first deploy: err=%v, want NotFound", err)
		}
		if len(live.Status.Runs) != 0 {
			t.Fatalf("stale pre-release runAt recorded runs: %+v, want empty", live.Status.Runs)
		}

		// A fresh manual trigger after first release serves executes normally.
		live.Spec.RunAt = freshRunAt
		g.Expect(cl.Update(ctx, &live)).To(Succeed())
		reconcileTwice(t, r, nn)
		freshJobKey := types.NamespacedName{Namespace: nn.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, freshRunAt)}
		g.Expect(cl.Get(ctx, freshJobKey, &batchv1.Job{})).To(Succeed())
	})

	t.Run("direct first serve discards stale runAt even without prior hold pass", func(t *testing.T) {
		for _, suspended := range []bool{false, true} {
			name := "running"
			if suspended {
				name = "suspended"
			}
			t.Run(name, func(t *testing.T) {
				g := NewWithT(t)
				ctx := context.Background()
				scheme := wakeScheme()
				app := activeApp("tea-cron-prerelease-img-" + name)
				app.UID = types.UID("cron-prerelease-img-uid-" + name)
				app.Spec.Type = appv1alpha1.TypeCronJob
				app.Spec.Tier = ""
				app.Spec.Expose = false
				app.Spec.Schedule = "*/5 * * * *"
				app.Spec.Command = "echo hello"
				app.Spec.Suspended = suspended
				app.Spec.RunAt = staleRunAt

				cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
					WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
				r := wakeReconciler(cl, scheme)
				nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}

				reconcileTwice(t, r, nn)

				var live appv1alpha1.App
				g.Expect(cl.Get(ctx, nn, &live)).To(Succeed())
				if live.Status.ActiveRevision == "" {
					t.Fatalf("expected served app after first reconcile, got empty ActiveRevision")
				}
				if live.Status.ManualRunHandledAt != staleRunAt {
					t.Fatalf("ManualRunHandledAt = %q, want %q", live.Status.ManualRunHandledAt, staleRunAt)
				}
				if len(live.Status.Runs) != 0 {
					t.Fatalf("stale runAt recorded fake runs: %+v, want empty", live.Status.Runs)
				}
				staleJobKey := types.NamespacedName{Namespace: nn.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, staleRunAt)}
				if err := cl.Get(ctx, staleJobKey, &batchv1.Job{}); !apierrors.IsNotFound(err) {
					t.Fatalf("stale pre-release runAt fired on first serve: err=%v, want NotFound", err)
				}

				if !suspended {
					live.Spec.RunAt = freshRunAt
					g.Expect(cl.Update(ctx, &live)).To(Succeed())
					reconcileTwice(t, r, nn)
					freshJobKey := types.NamespacedName{Namespace: nn.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, freshRunAt)}
					g.Expect(cl.Get(ctx, freshJobKey, &batchv1.Job{})).To(Succeed())
				}
			})
		}
	})
}
