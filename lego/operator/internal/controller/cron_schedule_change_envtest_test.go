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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w3-routine/335: the CronJob controller starts the newest slot the schedule
// names after status.lastScheduleTime, so a schedule change moves that time to
// the change, and nothing else an owner saves moves it: a slot that waits
// behind a run still runs.
var _ = Describe("Changing a cron job's schedule (w3-routine/335)", func() {
	const runAt = "2026-11-11T10:00:00Z"
	lastRun := time.Date(2026, 12, 30, 13, 15, 0, 0, time.UTC)

	setUp := func(name, schedule string) (save func(now time.Time, edit func(*appv1alpha1.AppSpec)) batchv1.CronJob) {
		GinkgoHelper()
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		cjKey := types.NamespacedName{Name: appv1alpha1.CronJobName(name), Namespace: nn.Namespace}
		// Each save meets a reconciler with no memory, as after an operator upgrade.
		pass := func(now time.Time) {
			GinkgoHelper()
			r := &AppReconciler{
				Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, Registry: "zot.test:5000",
				cronNow: func() time.Time { return now },
			}
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Image: "busybox:1.37", Schedule: schedule, Command: "echo before"},
		})).To(Succeed())
		for range 3 {
			pass(lastRun)
		}
		var cj batchv1.CronJob
		Expect(k8sClient.Get(ctx, cjKey, &cj)).To(Succeed())
		Expect(cj.Status.LastScheduleTime).To(BeNil(), "a new cron job was given a last schedule time")
		cj.Status.LastScheduleTime = new(metav1.NewTime(lastRun))
		Expect(k8sClient.Status().Update(ctx, &cj)).To(Succeed())

		return func(now time.Time, edit func(*appv1alpha1.AppSpec)) batchv1.CronJob {
			GinkgoHelper()
			var app appv1alpha1.App
			Expect(k8sClient.Get(ctx, nn, &app)).To(Succeed())
			edit(&app.Spec)
			Expect(k8sClient.Update(ctx, &app)).To(Succeed())
			pass(now)
			var cj batchv1.CronJob
			Expect(k8sClient.Get(ctx, cjKey, &cj)).To(Succeed())
			return cj
		}
	}

	It("moves the last schedule time to the change, and a later Command save leaves it there", func() {
		save := setUp("cron-reschedule", "*/15 * * * *")

		// 13:17 is after the last run and two minutes past.
		changed := lastRun.Add(4*time.Minute + 4*time.Second)
		cj := save(changed, func(spec *appv1alpha1.AppSpec) { spec.Schedule = "17 13 * * *" })
		Expect(cj.Spec.Schedule).To(Equal("17 13 * * *"))
		Expect(cj.Status.LastScheduleTime.UTC()).To(Equal(changed))

		cj = save(changed.Add(41*time.Second), func(spec *appv1alpha1.AppSpec) { spec.Command = "echo after" })
		Expect(cj.Spec.JobTemplate.Spec.Template.Spec.Containers[0].Command).To(Equal([]string{"echo", "after"}))
		Expect(cj.Status.LastScheduleTime.UTC()).To(Equal(changed))
	})

	It("keeps a waiting slot through a Command change, a deploy and a manual run", func() {
		save := setUp("cron-waiting-slot", "* * * * *")

		// The 13:16 and 13:17 slots wait behind the run the 13:15 slot started.
		now := lastRun.Add(2*time.Minute + 30*time.Second)
		cj := save(now, func(spec *appv1alpha1.AppSpec) { spec.Command = "echo after" })
		Expect(cj.Spec.JobTemplate.Spec.Template.Spec.Containers[0].Command).To(Equal([]string{"echo", "after"}))
		Expect(cj.Status.LastScheduleTime.UTC()).To(Equal(lastRun))

		cj = save(now, func(spec *appv1alpha1.AppSpec) { spec.Image = "busybox:1.36" })
		Expect(cj.Spec.JobTemplate.Spec.Template.Spec.Containers[0].Image).To(ContainSubstring("busybox:1.36"))
		Expect(cj.Status.LastScheduleTime.UTC()).To(Equal(lastRun))

		cj = save(now, func(spec *appv1alpha1.AppSpec) { spec.RunAt = runAt })
		Expect(cj.Spec.Suspend).To(HaveValue(BeTrue()), "the manual run did not pause the schedule")
		Expect(cj.Status.LastScheduleTime.UTC()).To(Equal(lastRun))
	})
})
