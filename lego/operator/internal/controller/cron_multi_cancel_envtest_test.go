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
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w22/m847: real-apiserver envtest proving that Trigger(M1)-while-S-active
// followed by Cancel(M1) before any operator reconcile foreground-deletes S,
// records both S and M1 Canceled with their requested finish timestamps, never
// creates M1's Job, never replays M1 after subsequent cancels (w4/m114), and
// keeps legacy spec.cancelRun-only CRs backwards-compatible.
var _ = Describe("Multi-cancellation cron run intents (w22/m847)", func() {
	setUp := func(name string) suspendCancelFixture {
		GinkgoHelper()
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Image: "busybox:1.37", Schedule: "* * * * *", Command: "sleep 600"},
		})).To(Succeed())
		f := suspendCancelFixture{r: &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, Registry: "zot.test:5000"}, nn: nn}
		for range 3 {
			f.pass()
		}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(name), Namespace: nn.Namespace}, &f.cron)).To(Succeed())
		return f
	}

	scheduledRun := func(f suspendCancelFixture, suffix string, startedAt time.Time) *batchv1.Job {
		GinkgoHelper()
		job := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{
				Name: f.nn.Name + "-" + suffix, Namespace: f.nn.Namespace, Labels: map[string]string{labelApp: f.nn.Name},
				OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(&f.cron, batchv1.SchemeGroupVersion.WithKind("CronJob"))},
			},
			Spec: f.cron.Spec.JobTemplate.Spec,
		}
		Expect(k8sClient.Create(ctx, job)).To(Succeed())
		started := metav1.NewTime(startedAt)
		job.Status.StartTime = &started
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())
		return job
	}

	It("cancels both active S and immediately-canceled M1 before reconcile and never replays M1", func() {
		f := setUp("cron-multi-cancel-race")
		activeS := scheduledRun(f, "29010001", time.Now().Add(-time.Minute))
		f.pass()

		// Simulate backend Trigger(M1) while S active -> Cancel(M1) before any reconcile.
		tTrigger := time.Now().Add(-30 * time.Second).UTC().Format(time.RFC3339Nano)
		tCancelM1 := time.Now().Add(-29 * time.Second).UTC().Format(time.RFC3339Nano)
		m1Name := appv1alpha1.ManualCronRunJobName(f.nn.Name, tTrigger)

		app := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, f.nn, app)).To(Succeed())
		app.Spec.RunAt = tTrigger
		app.Spec.CancelRuns = []appv1alpha1.CronRunCancellation{
			{Name: activeS.Name, RequestedAt: tTrigger, Unmaterialized: false},
			{Name: m1Name, RequestedAt: tCancelM1, Unmaterialized: true},
		}
		app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: m1Name, RequestedAt: tCancelM1, Unmaterialized: true}
		Expect(k8sClient.Update(ctx, app)).To(Succeed())

		// Reconcile: S must be foreground-deleted without an update the workload
		// policy refuses on a CronJob-controlled Job (w3-routine/243), schedule paused,
		// M1 never created, and both S and M1 recorded Canceled with requested timestamps.
		res, err := f.r.Reconcile(ctx, reconcile.Request{NamespacedName: f.nn})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.RequeueAfter).To(Equal(time.Second))

		var liveS batchv1.Job
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(activeS), &liveS)).To(Succeed())
		Expect(ptr.Deref(liveS.Spec.Suspend, false)).To(BeFalse(), "a scheduled run's Job was updated before its delete")
		Expect(liveS.DeletionTimestamp.IsZero()).To(BeFalse(), "active run S was orphaned instead of foreground-deleted")

		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, types.NamespacedName{Name: m1Name, Namespace: f.nn.Namespace}, &batchv1.Job{}))).To(BeTrue(), "canceled M1 unexpectedly created a Job")

		var cron batchv1.CronJob
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&f.cron), &cron)).To(Succeed())
		Expect(cron.Spec.Suspend).To(HaveValue(BeTrue()), "schedule resumed while S was still foreground-deleting")

		Expect(k8sClient.Get(ctx, f.nn, app)).To(Succeed())
		Expect(app.Status.ManualRunHandledAt).To(Equal(tTrigger))
		Expect(appv1alpha1.CronRunCancelRecorded(app.Status, app.Spec.CancelRuns[1])).To(BeTrue())
		runsByName := map[string]appv1alpha1.CronRun{}
		for _, r := range app.Status.Runs {
			runsByName[r.Name] = r
		}
		Expect(runsByName[activeS.Name].Status).To(Equal(appv1alpha1.CronRunCanceled))
		Expect(runsByName[activeS.Name].FinishedAt).To(Equal(tTrigger))
		Expect(runsByName[m1Name].Status).To(Equal(appv1alpha1.CronRunCanceled))
		Expect(runsByName[m1Name].FinishedAt).To(Equal(tCancelM1))

		// Finish S's foreground deletion: schedule resumes, M1 stays absent.
		liveS.Finalizers = nil
		Expect(k8sClient.Update(ctx, &liveS)).To(Succeed())
		Eventually(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(activeS), &batchv1.Job{}))
		}).Should(BeTrue())
		f.pass()
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&f.cron), &cron)).To(Succeed())
		Expect(cron.Spec.Suspend).To(HaveValue(BeFalse()))

		// Overwrite cancellation slots with a later cancel (w4/m114 replay test):
		// M1 must still never start.
		Expect(k8sClient.Get(ctx, f.nn, app)).To(Succeed())
		later := appv1alpha1.CronRunCancellation{Name: f.nn.Name + "-other", RequestedAt: time.Now().UTC().Format(time.RFC3339Nano)}
		app.Spec.CancelRuns = []appv1alpha1.CronRunCancellation{later}
		app.Spec.CancelRun = &later
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		f.pass()
		f.pass()
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, types.NamespacedName{Name: m1Name, Namespace: f.nn.Namespace}, &batchv1.Job{}))).To(BeTrue(), "M1 replayed after a later cancel")
	})

	It("keeps legacy spec.cancelRun-only CRs backwards-compatible during rolling upgrades", func() {
		f := setUp("cron-legacy-cancel-only")
		activeS := scheduledRun(f, "29010002", time.Now().Add(-time.Minute))
		f.pass()

		requestedAt := time.Now().UTC().Format(time.RFC3339Nano)
		app := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, f.nn, app)).To(Succeed())
		app.Spec.CancelRuns = nil
		app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: activeS.Name, RequestedAt: requestedAt}
		Expect(k8sClient.Update(ctx, app)).To(Succeed())

		f.pass()
		var liveS batchv1.Job
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(activeS), &liveS)).To(Succeed())
		Expect(ptr.Deref(liveS.Spec.Suspend, false)).To(BeFalse(), "a scheduled run's Job was updated before its delete")
		Expect(liveS.DeletionTimestamp.IsZero()).To(BeFalse())

		Expect(k8sClient.Get(ctx, f.nn, app)).To(Succeed())
		found := false
		for _, r := range app.Status.Runs {
			if r.Name == activeS.Name {
				found = true
				Expect(r.Status).To(Equal(appv1alpha1.CronRunCanceled))
				Expect(r.FinishedAt).To(Equal(requestedAt))
			}
		}
		Expect(found).To(BeTrue(), "legacy spec.cancelRun-only cancellation was not recorded in status.runs")
	})
})
