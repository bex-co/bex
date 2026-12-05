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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m775: suspending a cron job cancels its run in progress, as Render's
// suspend does (render-mcp-server #291), instead of pausing the schedule and
// leaving the run going until its 12-hour deadline. The API server has no Job
// controller or garbage collector here, so a stopped Job keeps its
// foreground-deletion finalizer: a deletion timestamp is the stop.
type suspendCancelFixture struct {
	r    *AppReconciler
	nn   types.NamespacedName
	cron batchv1.CronJob
}

func (f suspendCancelFixture) pass() {
	GinkgoHelper()
	_, err := f.r.Reconcile(ctx, reconcile.Request{NamespacedName: f.nn})
	Expect(err).NotTo(HaveOccurred())
}

var _ = Describe("Suspending a cron job with a run in progress", func() {
	type fixture = suspendCancelFixture
	setUp := func(name string) fixture {
		GinkgoHelper()
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Image: "busybox:1.37", Schedule: "* * * * *", Command: "sleep 600"},
		})).To(Succeed())
		f := fixture{r: &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, Registry: "zot.test:5000"}, nn: nn}
		for range 3 {
			f.pass()
		}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(name), Namespace: nn.Namespace}, &f.cron)).To(Succeed())
		return f
	}
	// scheduledJob is a Job the CronJob controller created.
	scheduledJob := func(f fixture, suffix string) *batchv1.Job {
		GinkgoHelper()
		job := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{
				Name: f.nn.Name + "-" + suffix, Namespace: f.nn.Namespace, Labels: map[string]string{labelApp: f.nn.Name},
				OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(&f.cron, batchv1.SchemeGroupVersion.WithKind("CronJob"))},
			},
			Spec: f.cron.Spec.JobTemplate.Spec,
		}
		Expect(k8sClient.Create(ctx, job)).To(Succeed())
		return job
	}
	// scheduledRun is a scheduled Job running since startedAt.
	scheduledRun := func(f fixture, suffix string, startedAt time.Time) *batchv1.Job {
		GinkgoHelper()
		job := scheduledJob(f, suffix)
		started := metav1.NewTime(startedAt)
		job.Status.StartTime = &started
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())
		return job
	}
	// finishedRun is a scheduled Job that succeeded at finishedAt.
	finishedRun := func(f fixture, suffix string, finishedAt time.Time) *batchv1.Job {
		GinkgoHelper()
		job := scheduledJob(f, suffix)
		completeEnvtestJob(job, metav1.NewTime(finishedAt))
		return job
	}
	suspend := func(f fixture, cancel *appv1alpha1.CronRunCancellation) {
		GinkgoHelper()
		app := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, f.nn, app)).To(Succeed())
		app.Spec.Suspended = true
		app.Spec.CancelRun = cancel
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
	}
	stopping := func(job *batchv1.Job) bool {
		GinkgoHelper()
		live := &batchv1.Job{}
		err := k8sClient.Get(ctx, client.ObjectKeyFromObject(job), live)
		if apierrors.IsNotFound(err) {
			return true
		}
		Expect(err).NotTo(HaveOccurred())
		return !live.DeletionTimestamp.IsZero()
	}
	runsOf := func(f fixture) map[string]appv1alpha1.CronRun {
		GinkgoHelper()
		app := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, f.nn, app)).To(Succeed())
		runs := map[string]appv1alpha1.CronRun{}
		for _, run := range app.Status.Runs {
			runs[run.Name] = run
		}
		return runs
	}

	It("stops every active run in one reconcile and records each canceled", func() {
		f := setUp("cron-suspend-cancel")
		finished := finishedRun(f, "29000000", time.Now().Add(-2*time.Minute))
		named := scheduledRun(f, "29000001", time.Now().Add(-time.Minute))
		f.pass()
		// A run that started after the API last read the history: the
		// suspend's own write cannot name it.
		unnamed := scheduledRun(f, "29000002", time.Now())

		requestedAt := time.Now().UTC().Format(time.RFC3339Nano)
		suspend(f, &appv1alpha1.CronRunCancellation{Name: named.Name, RequestedAt: requestedAt})
		f.pass()

		Expect(stopping(named)).To(BeTrue(), "the run the suspend named is still running")
		Expect(stopping(unnamed)).To(BeTrue(), "a run the suspend did not name is still running")
		Expect(stopping(finished)).To(BeFalse(), "a finished run was deleted")
		runs := runsOf(f)
		Expect(runs[named.Name].Status).To(Equal(appv1alpha1.CronRunCanceled))
		Expect(runs[named.Name].FinishedAt).To(Equal(requestedAt), "the named run ends when the API recorded its cancel")
		Expect(runs[unnamed.Name].Status).To(Equal(appv1alpha1.CronRunCanceled))
		Expect(runs[unnamed.Name].FinishedAt).NotTo(BeEmpty())
		Expect(runs[finished.Name].Status).To(Equal(appv1alpha1.CronRunSucceeded))
		var cron batchv1.CronJob
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&f.cron), &cron)).To(Succeed())
		Expect(cron.Spec.Suspend).To(HaveValue(BeTrue()))

		By("keeping each run's record on the next pass")
		f.pass()
		Expect(runsOf(f)).To(Equal(runs))
	})

	It("cancels a platform suspension's manual run, which a resume does not start again", func() {
		f := setUp("cron-suspend-manual")
		app := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, f.nn, app)).To(Succeed())
		app.Spec.RunAt = "2026-09-28T07:00:00Z"
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		f.pass()
		manual := &batchv1.Job{}
		manualKey := types.NamespacedName{Name: appv1alpha1.ManualCronRunJobName(f.nn.Name, app.Spec.RunAt), Namespace: f.nn.Namespace}
		Expect(k8sClient.Get(ctx, manualKey, manual)).To(Succeed())
		started := metav1.Now()
		manual.Status.StartTime = &started
		Expect(k8sClient.Status().Update(ctx, manual)).To(Succeed())

		// A billing suspension writes the row only: no cancel is named.
		suspend(f, nil)
		f.pass()
		Expect(stopping(manual)).To(BeTrue(), "the manual run is still running")
		Expect(runsOf(f)[manual.Name].Status).To(Equal(appv1alpha1.CronRunCanceled))

		By("letting the deletion finish, then resuming")
		Expect(k8sClient.Get(ctx, manualKey, manual)).To(Succeed())
		manual.Finalizers = nil
		Expect(k8sClient.Update(ctx, manual)).To(Succeed())
		Eventually(func() bool { return apierrors.IsNotFound(k8sClient.Get(ctx, manualKey, &batchv1.Job{})) }).Should(BeTrue())
		Expect(k8sClient.Get(ctx, f.nn, app)).To(Succeed())
		app.Spec.Suspended = false
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		f.pass()
		f.pass()
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, manualKey, &batchv1.Job{}))).To(BeTrue(), "the resume ran the canceled manual run again")
		Expect(runsOf(f)[manual.Name].Status).To(Equal(appv1alpha1.CronRunCanceled))
	})

	It("changes nothing but the schedule when no run is active", func() {
		f := setUp("cron-suspend-idle")
		finished := finishedRun(f, "29000000", time.Now().Add(-time.Minute))
		f.pass()
		before := runsOf(f)

		suspend(f, nil)
		f.pass()
		Expect(stopping(finished)).To(BeFalse(), "a finished run was deleted")
		Expect(runsOf(f)).To(Equal(before))
		var cron batchv1.CronJob
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&f.cron), &cron)).To(Succeed())
		Expect(cron.Spec.Suspend).To(HaveValue(BeTrue()))
	})
})
