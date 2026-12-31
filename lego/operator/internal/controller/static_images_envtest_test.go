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
	"strconv"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/m1003: a deploy goes live on its publish alone, and the pass over
// the images the publish left follows it, against a real API server.
var _ = Describe("a static site's image pass (w8-routine/m1003)", func() {
	const ns = "default"
	nn := types.NamespacedName{Name: "site-image-pass", Namespace: ns}

	reconcileSite := func(rounds int) {
		r := &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			Mode: ModeKubernetes, BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
			StaticStore:         publish.Store{Bucket: "bex-static", Endpoint: "https://s3.example.com", Secret: "static-s3-images"},
			StaticServerService: "bex-static-server", StaticServerPort: 8080, BackupHelperImage: "ghcr.io/bex-co/bex:test",
		}
		for range rounds {
			_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		}
	}
	passes := func() []string {
		GinkgoHelper()
		var jobs batchv1.JobList
		Expect(k8sClient.List(ctx, &jobs, client.InNamespace(ns), client.MatchingLabels{"app.bex.co/component": publish.ImagesComponent, "app.bex.co/app": nn.Name})).To(Succeed())
		names := []string{}
		for i := range jobs.Items {
			if jobs.Items[i].DeletionTimestamp.IsZero() {
				names = append(names, jobs.Items[i].Name)
			}
		}
		return names
	}
	// finishPublish has the current release's publish end as the kubelet
	// reports it, its variants step having said said.
	finishPublish := func(said string) {
		GinkgoHelper()
		var job batchv1.Job
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: publish.JobName(nn.Name, releaseRevision(envtestApp(nn))), Namespace: ns}, &job)).To(Succeed())
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: job.Name + "-abcde", Namespace: ns, Labels: map[string]string{"job-name": job.Name},
				OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(&job, batchv1.SchemeGroupVersion.WithKind("Job"))}},
			Spec: corev1.PodSpec{NodeName: "node-a", Containers: []corev1.Container{{Name: "variants", Image: "x"}, {Name: "upload", Image: "x"}}},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, pod) })
		for name, message := range map[string]string{"variants": said, "upload": ""} {
			pod.Status.ContainerStatuses = append(pod.Status.ContainerStatuses, corev1.ContainerStatus{Name: name,
				State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: message, FinishedAt: metav1.Now()}}})
		}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
	}
	deploy := func(commit string) {
		GinkgoHelper()
		app := envtestApp(nn)
		app.Spec.BuildCommit, app.Spec.RestartedAt = commit, time.Now().UTC().Format(time.RFC3339Nano)
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, strconv.FormatInt(app.Generation+1, 10))
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
	}

	It("follows a revision that went live, once, and gives way to the next one's", func() {
		credential := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "static-s3-images", Namespace: ns},
			Data: map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("a"), "AWS_SECRET_ACCESS_KEY": []byte("s")}}
		Expect(k8sClient.Create(ctx, credential)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, credential) })
		app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: ns}, Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/bex", PublishPath: "examples/static-site", Expose: true}}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, app) })

		reconcileSite(3)
		Expect(passes()).To(BeEmpty(), "the publish still runs")
		finishPublish(identity.ImagesLeftReport(3))
		reconcileSite(3)
		live := envtestApp(nn)
		first := live.Status.ActiveRevision
		Expect(live.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(first).To(Equal(releaseRevision(live)))
		Expect(passes()).To(ConsistOf(publish.ImagesJobName(nn.Name, first)))
		Expect(live.Annotations).NotTo(HaveKey(annotStaticImagesLeft))

		By("leaving the App as it was when the pass fails, and starting no other once its Job is gone")
		var pass batchv1.Job
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: publish.ImagesJobName(nn.Name, first), Namespace: ns}, &pass)).To(Succeed())
		failEnvtestJob(&pass, "DeadlineExceeded", "")
		reconcileSite(2)
		Expect(k8sClient.Delete(ctx, &pass, client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
		reconcileSite(2)
		Expect(passes()).To(BeEmpty())
		after := envtestApp(nn)
		Expect(after.Status.Phase).To(Equal(appv1alpha1.PhaseRunning))
		Expect(meta.IsStatusConditionTrue(after.Status.Conditions, appv1alpha1.ConditionReady)).To(BeTrue())
		Expect(after.Status.Conditions).To(Equal(live.Status.Conditions))

		By("following the next deploy, and stopping when the one after leaves no image")
		deploy("1111111111111111111111111111111111111111")
		reconcileSite(3)
		Expect(passes()).To(BeEmpty(), "the second publish still runs")
		finishPublish(identity.ImagesLeftReport(1))
		reconcileSite(3)
		second := envtestApp(nn).Status.ActiveRevision
		Expect(second).NotTo(Equal(first))
		Expect(passes()).To(ConsistOf(publish.ImagesJobName(nn.Name, second)))
		deploy("2222222222222222222222222222222222222222")
		reconcileSite(3)
		Expect(passes()).To(ConsistOf(publish.ImagesJobName(nn.Name, second)), "the second revision still serves")
		finishPublish("")
		reconcileSite(3)
		Expect(envtestApp(nn).Status.ActiveRevision).NotTo(Equal(second))
		Expect(passes()).To(BeEmpty())
	})
})
