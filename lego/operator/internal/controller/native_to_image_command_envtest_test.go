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
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A native service switched to a prebuilt image runs the image under its saved
// Docker Command. The App keeps its native build settings for a switch back,
// and the release runs the digest its tag resolved to, so an image compared
// with the saved tag alone read as the native build, whose command is baked
// in: the pod ran the image's own program (w1/301).
var _ = Describe("A native service switched to a prebuilt image runs its Docker Command (w1/301)", func() {
	const (
		name   = "native-to-image"
		repo   = "docker.io/library/python"
		native = "node app.js"
		docker = "python3 -m http.server $PORT"
	)
	nn := types.NamespacedName{Name: name, Namespace: "default"}
	var (
		r        *AppReconciler
		registry *movableTagRegistry
	)
	pass := func(n int) {
		GinkgoHelper()
		for range n {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
	}
	// deploy stamps a deploy verb's generation: a standard deploy, or from a
	// release, a Restart or rollback selecting it.
	deploy := func(ref *appv1alpha1.ReleaseConfigReference) int64 {
		GinkgoHelper()
		app := envtestApp(nn)
		gen := app.Generation + 1
		app.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
		if app.Spec.ReleaseConfig = ref; ref != nil {
			ref.Generation = gen
		}
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, fmt.Sprint(gen))
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		pass(3)
		return gen
	}
	serve := func(gen int64) {
		GinkgoHelper()
		markEnvtestDeploymentReady(nn)
		pass(2)
		Expect(envtestApp(nn).Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", gen)))
	}
	expectPod := func(image string, command []string, why string) {
		GinkgoHelper()
		c := findContainer(envtestDeployment(nn).Spec.Template.Spec.Containers, appContainerName)
		Expect(c).NotTo(BeNil())
		Expect(c.Image).To(Equal(image), why)
		Expect(c.Command).To(Equal(command), why)
		Expect(c.Args).To(BeEmpty(), why)
	}
	// switchToImage serves generation 1 from its native build, then saves the
	// image and its command as a PATCH does, without a deploy.
	switchToImage := func() string {
		GinkgoHelper()
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Repo: "https://github.com/bex-co/hello", Branch: "main",
				Runtime: "node", Builder: build.BuilderNative, BuildCommand: "npm ci", StartCommand: native,
				Port: 3000, Replicas: 1, Tier: "starter"},
		})).To(Succeed())
		pass(3)
		completeBuildJob(name, "gen-1")
		pass(2)
		serve(1)
		built := envtestApp(nn).Status.Image
		expectPod(built, nil, "precondition: the native build bakes its command in")

		app := envtestApp(nn)
		app.Spec.Repo, app.Spec.Branch, app.Spec.Image, app.Spec.StartCommand = "", "", repo+":3.12-alpine", docker
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationPendingSourceGeneration, fmt.Sprint(app.Generation+1))
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		pass(2)
		expectPod(built, nil, "the save alone changes nothing that runs")
		return built
	}

	BeforeEach(func() {
		registry = newMovableTagRegistry()
		r = &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, Registry: "zot.test:5000", HTTPClient: registry.client()}
	})
	AfterEach(func() {
		if app := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, app) == nil {
			deleteOwner(ctx, app, func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) })
		}
		background := metav1.DeletePropagationBackground
		_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: build.JobName(name, "gen-1"), Namespace: "default"}},
			&client.DeleteOptions{PropagationPolicy: &background})
	})

	It("through its deploy, a Restart, a moved tag and a rollback to the native release", func() {
		first := repo + "@" + registry.push("3.12-alpine", "A")
		built := switchToImage()

		By("the deploy after the switch")
		switched := deploy(nil)
		expectPod(first, shellCommand(docker), "the image runs the saved Docker Command")
		serve(switched)
		expectPod(first, shellCommand(docker), "and keeps it once it serves")

		By("a Restart")
		serve(deploy(&appv1alpha1.ReleaseConfigReference{SourceGeneration: switched, Image: first, PreserveGroupValues: true}))
		expectPod(first, shellCommand(docker), "a Restart keeps the command")

		By("a deploy after the tag moved")
		second := repo + "@" + registry.push("3.12-alpine", "B")
		serve(deploy(nil))
		expectPod(second, shellCommand(docker), "the new digest runs the command")

		By("a rollback to the native release")
		serve(deploy(&appv1alpha1.ReleaseConfigReference{SourceGeneration: 1, Image: built}))
		expectPod(built, nil, "the native build keeps its own launch")
	})

	It("keeps a release an older operator serves without the command until its next Restart", func() {
		image := repo + "@" + registry.push("3.12-alpine", "A")
		switchToImage()
		switched := deploy(nil)
		serve(switched)

		By("the template and record the older operator left")
		dep := envtestDeployment(nn)
		dep.Spec.Template.Spec.Containers[0].Command = nil
		Expect(k8sClient.Update(ctx, dep)).To(Succeed())
		rec, err := r.readRuntimeConfigRecord(ctx, envtestApp(nn), switched)
		Expect(err).NotTo(HaveOccurred())
		rec.template.Spec.Containers[0].Command = nil
		Expect(r.persistRuntimeConfigRecord(ctx, envtestApp(nn), switched, rec)).To(Succeed())
		pass(2)
		expectPod(image, nil, "the upgrade rolls no running release")

		By("its next Restart")
		serve(deploy(&appv1alpha1.ReleaseConfigReference{SourceGeneration: switched, Image: image, PreserveGroupValues: true}))
		expectPod(image, shellCommand(docker), "the Restart runs the saved command")
	})
})
