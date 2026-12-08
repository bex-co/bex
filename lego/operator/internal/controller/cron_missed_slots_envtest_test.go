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

// w22/m846: verify against a real apiserver (envtest) that boundMissedCronSlots
// patches CronJob status.lastScheduleTime and refreshes resourceVersion cleanly
// before CreateOrUpdate writes the spec, leaving exactly one delayed slot.
var _ = Describe("Bounding missed cron slots on a real apiserver", func() {
	It("advances LastScheduleTime without resourceVersion conflict when >50 ticks accumulate", func() {
		name := "cron-bound-envtest"
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		now := time.Date(2026, 12, 8, 3, 0, 20, 0, time.UTC)

		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace},
			Spec: appv1alpha1.AppSpec{
				Type:     appv1alpha1.TypeCronJob,
				Image:    "busybox:1.37",
				Schedule: "* * * * *",
				Command:  "sleep 10800",
			},
		})).To(Succeed())

		r := &AppReconciler{
			Client:   k8sClient,
			Scheme:   k8sClient.Scheme(),
			Mode:     ModeKubernetes,
			Registry: "zot.test:5000",
			cronNow:  func() time.Time { return now },
		}
		for range 3 {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}

		cjKey := types.NamespacedName{Name: appv1alpha1.CronJobName(name), Namespace: nn.Namespace}
		var cj batchv1.CronJob
		Expect(k8sClient.Get(ctx, cjKey, &cj)).To(Succeed())

		// Simulate a scheduled Job that began 3 hours (180 ticks) ago and a
		// simultaneous spec change (e.g. command update) so CreateOrUpdate runs
		// both Status().Patch and Update in the same reconcile.
		started := metav1.NewTime(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
		cj.Status.LastScheduleTime = &started
		Expect(k8sClient.Status().Update(ctx, &cj)).To(Succeed())

		var app appv1alpha1.App
		Expect(k8sClient.Get(ctx, nn, &app)).To(Succeed())
		app.Spec.Command = "sleep 10801"
		Expect(k8sClient.Update(ctx, &app)).To(Succeed())

		res, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.RequeueAfter).To(BeNumerically(">", 0))
		Expect(res.RequeueAfter).To(BeNumerically("<=", time.Minute))

		Expect(k8sClient.Get(ctx, cjKey, &cj)).To(Succeed())
		wantBounded := time.Date(2026, 12, 8, 2, 59, 59, 0, time.UTC)
		Expect(cj.Status.LastScheduleTime).NotTo(BeNil())
		Expect(cj.Status.LastScheduleTime.Time.UTC()).To(Equal(wantBounded))
		Expect(cj.Spec.Suspend).To(HaveValue(BeFalse()))
		Expect(cj.Spec.JobTemplate.Spec.Template.Spec.Containers[0].Command).To(Equal([]string{"sleep", "10801"}))
	})
})
