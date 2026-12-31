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
	"encoding/json"
	"fmt"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/653: Render offers a rollback for as long as its target's build
// can be retrieved, however many deploys lie between, and runs the target's
// command, variables and secret files (render.com/docs/rollbacks). Those were
// deleted 20 releases behind the newest, so an older target ran today's. An
// environment group's values are the current ones, so its old copies go.
var _ = Describe("A rollback far back runs its target's configuration (w34-routine/653)", func() {
	DescribeTable("25 and 40 generations back",
		func(name string, spec appv1alpha1.AppSpec) {
			nn := types.NamespacedName{Name: name, Namespace: "default"}
			r := &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes}
			run := func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
			pass := func(n int) {
				GinkgoHelper()
				for range n {
					_, err := run()
					Expect(err).NotTo(HaveOccurred())
				}
			}
			cron := spec.Type == appv1alpha1.TypeCronJob
			group := "evg-" + name + "-env"
			// save writes what release gen runs: its command, and in the service's
			// variables, its files and a linked group's variables its number.
			save := func(gen int, s *appv1alpha1.AppSpec) {
				GinkgoHelper()
				s.Command = fmt.Sprintf("run-v%d", gen)
				if !cron {
					s.StartCommand, s.Command = s.Command, ""
				}
				for source, key := range map[string]string{name + "-env": "QA_M", name + "-files": "settings.json", group: "SHARED"} {
					saved := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: source, Namespace: nn.Namespace}}
					data := map[string][]byte{key: fmt.Appendf(nil, "v%d", gen)}
					if gen == 1 {
						saved.Data = data
						Expect(k8sClient.Create(ctx, saved)).To(Succeed())
						continue
					}
					Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(saved), saved)).To(Succeed())
					saved.Data = data
					Expect(k8sClient.Update(ctx, saved)).To(Succeed())
				}
			}
			serve := func() {
				GinkgoHelper()
				if cron {
					pass(2)
				} else {
					pass(2)
					markEnvtestDeploymentReady(nn)
					pass(2)
				}
				app := envtestApp(nn)
				Expect(app.Status.ActiveRevision).To(Equal("rev-" + app.Annotations[appv1alpha1.AnnotationReleaseGeneration]))
			}

			spec.EnvFromSecret, spec.FilesFromSecrets, spec.EnvFromSecrets = name+"-env", []string{name + "-files"}, []string{group}
			spec.Tier = "starter"
			save(1, &spec)
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}}, Spec: spec}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			DeferCleanup(func() {
				deleteOwner(ctx, envtestApp(nn), run)
				background := metav1.DeletePropagationBackground
				_ = k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: build.JobName(name, "gen-1"), Namespace: nn.Namespace}},
					&client.DeleteOptions{PropagationPolicy: &background})
				for _, source := range []string{name + "-env", name + "-files", group} {
					_ = k8sClient.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: source, Namespace: nn.Namespace}})
				}
			})
			if spec.Repo != "" {
				pass(3)
				completeBuildJob(name, "gen-1")
			}
			serve()
			// The generations between are scales, which move it and release
			// nothing: the window counts them too.
			for gen := 2; gen <= 43; gen++ {
				app := envtestApp(nn)
				if gen != 3 && gen != 18 && gen != 30 && gen != 43 {
					app.Spec.Replicas = int32(1 + gen%2)
					Expect(k8sClient.Update(ctx, app)).To(Succeed())
					continue
				}
				save(gen, &app.Spec)
				app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = fmt.Sprint(gen)
				Expect(k8sClient.Update(ctx, app)).To(Succeed())
				serve()
			}

			template := func() corev1.PodTemplateSpec {
				GinkgoHelper()
				if !cron {
					return envtestDeployment(nn).Spec.Template
				}
				cj := &batchv1.CronJob{}
				Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(name), Namespace: nn.Namespace}, cj)).To(Succeed())
				return cj.Spec.JobTemplate.Spec.Template
			}
			value := func(secret, key string) string {
				GinkgoHelper()
				s := &corev1.Secret{}
				Expect(k8sClient.Get(ctx, types.NamespacedName{Name: secret, Namespace: nn.Namespace}, s)).To(Succeed())
				return string(s.Data[key])
			}
			expectRuns := func(version, when string) {
				GinkgoHelper()
				pod := template().Spec
				var c corev1.Container
				for _, each := range pod.Containers {
					if each.Name == appContainerName {
						c = each
					}
				}
				Expect(strings.Join(append(c.Command, c.Args...), " ")).To(ContainSubstring("run-"+version), "%s: the command", when)
				Expect(c.EnvFrom).To(HaveLen(2), when)
				Expect(value(c.EnvFrom[0].SecretRef.Name, "SHARED")).To(Equal("v43"), "%s: the group's current variable", when)
				Expect(value(c.EnvFrom[1].SecretRef.Name, "QA_M")).To(Equal(version), "%s: the variable", when)
				for _, volume := range pod.Volumes {
					if volume.Name == secretFilesVolumeName {
						Expect(value(volume.Projected.Sources[0].Secret.Name, "settings.json")).To(Equal(version), "%s: the secret file", when)
						return
					}
				}
				Fail(when + ": no secret files volume")
			}
			expectRuns("v43", "before a rollback")
			copyOf := func(source string, gen int64) error {
				return k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.AppReleaseSnapshotName(name, source, gen), Namespace: nn.Namespace}, &corev1.Secret{})
			}
			Expect(copyOf(name+"-env", 3)).To(Succeed(), "a rollback reads the service's own variables")
			Expect(apierrors.IsNotFound(copyOf(group, 3))).To(BeTrue(), "no rollback reads a group's old variables, so they are not kept")
			Expect(copyOf(group, 30)).To(Succeed(), "a release inside the window keeps all it ran with")

			// The selection bex-api's targetReleaseConfig makes.
			rollBack := func(to int64) {
				GinkgoHelper()
				rec, err := r.readRuntimeConfigRecord(ctx, envtestApp(nn), to)
				Expect(err).NotTo(HaveOccurred(), "release %d keeps its record", to)
				app := envtestApp(nn)
				gen := app.Generation + 1
				app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: gen, SourceGeneration: to,
					Image: strings.TrimPrefix(appContainerImage(rec.template), "/"), Runtime: rec.spec.Runtime}
				app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = fmt.Sprint(gen)
				Expect(k8sClient.Update(ctx, app)).To(Succeed())
				serve()
			}
			rollBack(18)
			expectRuns("v18", "a rollback 25 generations back")
			rollBack(3)
			expectRuns("v3", "a rollback 40 generations back, and one more")
		},
		Entry("a Dockerfile service", "rollback-far-docker", appv1alpha1.AppSpec{Repo: "https://github.com/bex-co/hello", Branch: "main",
			Runtime: "docker", Builder: build.BuilderDockerfile, Port: 3000, Replicas: 1}),
		Entry("a prebuilt image", "rollback-far-image", appv1alpha1.AppSpec{Image: "docker.io/example/app:v1", Port: 3000, Replicas: 1}),
		Entry("a cron job", "rollback-far-cron", appv1alpha1.AppSpec{Image: "docker.io/example/app:v1", Type: appv1alpha1.TypeCronJob, Schedule: "0 3 * * *"}),
	)

	// w34-routine/654: a static site keeps the publications of the builds its
	// plan keeps besides the live one, five on Hobby, from the pass that takes
	// the next one live. The files are the store's until the site is deleted.
	It("restores the fifth replaced build of a static site on Hobby, and lets the sixth go", func() {
		const name = "rollback-far-static"
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		credential := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "static-s3-far", Namespace: nn.Namespace},
			Data: map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("a"), "AWS_SECRET_ACCESS_KEY": []byte("s")}}
		Expect(k8sClient.Create(ctx, credential)).To(Succeed())
		r := &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, BuildNamespace: nn.Namespace,
			BaseDomain: "onbex.co", StaticServerService: "bex-static-server", StaticServerPort: 8080,
			StaticStore: publish.Store{Bucket: "bex-static", Endpoint: "https://s3.example.com", Secret: credential.Name}}
		run := func() (ctrl.Result, error) { return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}) }
		pass := func(n int) {
			GinkgoHelper()
			for range n {
				_, err := run()
				Expect(err).NotTo(HaveOccurred())
			}
		}
		app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace, Labels: map[string]string{appv1alpha1.LabelKeptBuilds: "5"},
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}},
			Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/site", PublishPath: ".", Expose: true}}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		background := &client.DeleteOptions{PropagationPolicy: new(metav1.DeletePropagationBackground)}
		publishJob := func(gen int64) *batchv1.Job {
			return &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: publish.JobName(name, fmt.Sprintf("rev-%d", gen)), Namespace: nn.Namespace}}
		}
		// purge is the one Job that deletes a site's files, as the site goes.
		purge, err := publish.PurgeJob(name, string(envtestApp(nn).UID), "", nn.Namespace, r.StaticStore, nn.Namespace, "", "")
		Expect(err).NotTo(HaveOccurred())
		var last int64
		DeferCleanup(func() {
			deleteOwner(ctx, envtestApp(nn), run)
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(purge), purge)).To(Succeed())
			completeEnvtestJob(purge, metav1.Now())
			pass(3)
			Expect(apierrors.IsNotFound(k8sClient.Get(ctx, nn, &appv1alpha1.App{}))).To(BeTrue())
			for gen := int64(1); gen <= last; gen++ {
				_ = k8sClient.Delete(ctx, publishJob(gen), background)
			}
			_ = k8sClient.Delete(ctx, credential)
		})
		// release takes the App's requested generation live and returns its Job.
		release := func(gen int64) *batchv1.Job {
			GinkgoHelper()
			last = gen
			pass(3)
			job := publishJob(gen)
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), job)).To(Succeed())
			completeEnvtestJob(job, metav1.Now())
			pass(1)
			Expect(envtestApp(nn).Status.ActiveRevision).To(Equal(fmt.Sprintf("rev-%d", gen)))
			return job
		}
		request := func(change func(gen int64, s *appv1alpha1.AppSpec)) int64 {
			GinkgoHelper()
			app := envtestApp(nn)
			gen := app.Generation + 1
			change(gen, &app.Spec)
			app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = fmt.Sprint(gen)
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			return gen
		}
		recorded := func(gen int64) *corev1.Secret {
			GinkgoHelper()
			rec := &corev1.Secret{}
			err := k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.StaticPublicationRecordName(name, gen), Namespace: nn.Namespace}, rec)
			if apierrors.IsNotFound(err) {
				return nil
			}
			Expect(err).NotTo(HaveOccurred())
			return rec
		}

		release(1)
		for n := 2; n <= 7; n++ {
			Expect(recorded(1)).NotTo(BeNil(), "before deploy %d, release 1 is among the five replaced", n)
			release(request(func(gen int64, s *appv1alpha1.AppSpec) { s.RestartedAt = fmt.Sprintf("2026-12-26T00:00:%02dZ", gen) }))
		}
		Expect(recorded(1)).To(BeNil(), "the sixth replaced build is let go as the seventh release goes live")
		target := recorded(2)
		Expect(target).NotTo(BeNil(), "the fifth replaced build is a rollback target")

		// The selection bex-api's staticReleaseSelection makes.
		prefix := string(target.Data[appv1alpha1.StaticPublicationPrefixKey])
		rolled := request(func(gen int64, s *appv1alpha1.AppSpec) {
			s.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: gen, StaticPrefix: prefix}
		})
		restored, err := json.Marshal(release(rolled).Spec.Template.Spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(restored)).To(ContainSubstring(prefix), "the rollback copies the target's files")
		Expect(recorded(3)).NotTo(BeNil(), "the rollback copied a build, so it pushes none out")
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(purge), purge))).To(BeTrue(), "no file is deleted while the site is there")
	})
})
