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
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/types/renderenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestWithRenderAPIURLKeepsPortLastAndRespectsUserValue(t *testing.T) {
	env := withRenderAPIURL(
		[]corev1.EnvVar{{Name: "A", Value: "1"}, {Name: portEnvName, Value: "10000"}},
		"https://api.bex.co/v1",
	)
	if len(env) != 3 || env[1].Name != renderenv.APIURL || env[1].Value != "https://api.bex.co/v1" || env[2].Name != portEnvName {
		t.Fatalf("env = %+v, want A, RENDER_API_URL, PORT", env)
	}

	// Empty url adds nothing.
	base := []corev1.EnvVar{{Name: "A", Value: "1"}, {Name: portEnvName, Value: "10000"}}
	if got := withRenderAPIURL(base, ""); len(got) != 2 {
		t.Fatalf("empty url must leave env alone, got %+v", got)
	}

	// Existing user RENDER_API_URL wins and is never duplicated.
	own := []corev1.EnvVar{{Name: renderenv.APIURL, Value: "https://custom.example/v1"}, {Name: portEnvName, Value: "10000"}}
	if got := withRenderAPIURL(own, "https://api.bex.co/v1"); len(got) != 2 || got[0].Value != "https://custom.example/v1" {
		t.Fatalf("user RENDER_API_URL must win, got %+v", got)
	}

	// Build helper keeps raw value (no KubernetesLiteral escaping) and respects user value.
	buildGot := withBuildRenderAPIURL([]corev1.EnvVar{{Name: "A", Value: "1"}}, "https://api.bex.co/v1")
	if len(buildGot) != 2 || buildGot[1].Name != renderenv.APIURL || buildGot[1].Value != "https://api.bex.co/v1" {
		t.Fatalf("build env = %+v", buildGot)
	}
	if got := withBuildRenderAPIURL([]corev1.EnvVar{{Name: renderenv.APIURL, Value: ""}}, "https://api.bex.co/v1"); len(got) != 1 || got[0].Value != "" {
		t.Fatalf("explicit empty build RENDER_API_URL must win, got %+v", got)
	}
	if got := withBuildRenderAPIURL(nil, ""); len(got) != 0 {
		t.Fatalf("empty build url must add nothing, got %+v", got)
	}
}

func TestRenderAPIURLDefaultYieldsToUnsetAndUserLiterals(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name      string
		publicURL string
		env       []appv1alpha1.EnvVar
		want      string
	}{
		{"unset operator setting", "", nil, ""},
		{"set operator setting", "https://api.bex.co", nil, "https://api.bex.co/v1"},
		{"trailing slash trimmed", "https://api.bex.co/", nil, "https://api.bex.co/v1"},
		{"user literal wins", "https://api.bex.co", []appv1alpha1.EnvVar{{Name: renderenv.APIURL, Value: "https://custom/v1"}}, ""},
		{"explicit empty user literal wins", "https://api.bex.co", []appv1alpha1.EnvVar{{Name: renderenv.APIURL, Value: ""}}, ""},
	} {
		r := &AppReconciler{APIPublicURL: tc.publicURL}
		app := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Env: tc.env}}
		got, err := r.renderAPIURLDefault(ctx, app)
		if err != nil || got != tc.want {
			t.Errorf("%s: got (%q, %v), want (%q, nil)", tc.name, got, err, tc.want)
		}
	}
}

var _ = Describe("RENDER_API_URL default (w6/m720)", func() {
	ctx := context.Background()
	var r *AppReconciler
	BeforeEach(func() {
		r = &AppReconciler{
			Client:       k8sClient,
			Scheme:       k8sClient.Scheme(),
			Mode:         ModeKubernetes,
			BaseDomain:   "onbex.test",
			APIPublicURL: "https://api.bex.co",
		}
	})
	reconcileN := func(rec *AppReconciler, nn types.NamespacedName) {
		for range 3 {
			_, err := rec.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
	}
	create := func(rec *AppReconciler, name string, mutate func(*appv1alpha1.App)) types.NamespacedName {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       appv1alpha1.AppSpec{Image: "traefik/whoami", Port: 3000, Tier: "starter", Expose: true},
		}
		if mutate != nil {
			mutate(app)
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		DeferCleanup(func() {
			if got := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, got) == nil {
				Expect(k8sClient.Delete(ctx, got)).To(Succeed())
				reconcileN(rec, nn)
			}
		})
		reconcileN(rec, nn)
		return nn
	}

	It("injects RENDER_API_URL on web, private and worker Deployments and keeps PORT last", func() {
		for _, tc := range []struct{ name, typ string }{
			{"apiurl-web", appv1alpha1.TypeWebService},
			{"apiurl-pserv", appv1alpha1.TypePrivateService},
			{"apiurl-worker", appv1alpha1.TypeBackgroundWorker},
		} {
			nn := create(r, tc.name, func(a *appv1alpha1.App) { a.Spec.Type = tc.typ })
			dep := &appsv1.Deployment{}
			Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
			c := dep.Spec.Template.Spec.Containers[0]
			Expect(envMap(c.Env)).To(HaveKeyWithValue(renderenv.APIURL, "https://api.bex.co/v1"), tc.name)
			Expect(c.Env[len(c.Env)-1].Name).To(Equal(portEnvName), tc.name)

			// Initial deploy hook inherits the serving instance's env.
			app := &appv1alpha1.App{}
			Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
			opts, ok := r.hookJobOptions(app, dep, app.Spec.Image, "echo hi", 1)
			Expect(ok).To(BeTrue())
			Expect(envMap(opts.Env)).To(HaveKeyWithValue(renderenv.APIURL, "https://api.bex.co/v1"))
		}
	})

	It("adds nothing when BEX_API_PUBLIC_URL is unset", func() {
		unset := &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, BaseDomain: "onbex.test"}
		nn := create(unset, "apiurl-unset", nil)
		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(envMap(dep.Spec.Template.Spec.Containers[0].Env)).NotTo(HaveKey(renderenv.APIURL))
	})

	It("lets a service's own literal, empty literal, env Secret, or linked env group win", func() {
		litNN := create(r, "apiurl-own-lit", func(a *appv1alpha1.App) {
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: renderenv.APIURL, Value: "https://custom.example/v1"}}
		})
		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, litNN, dep)).To(Succeed())
		Expect(envMap(dep.Spec.Template.Spec.Containers[0].Env)).To(HaveKeyWithValue(renderenv.APIURL, "https://custom.example/v1"))

		emptyNN := create(r, "apiurl-own-empty", func(a *appv1alpha1.App) {
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: renderenv.APIURL, Value: ""}}
		})
		Expect(k8sClient.Get(ctx, emptyNN, dep)).To(Succeed())
		Expect(envMap(dep.Spec.Template.Spec.Containers[0].Env)).To(HaveKeyWithValue(renderenv.APIURL, ""))

		for _, tc := range []struct{ name, secret string }{
			{"apiurl-own-sec", "apiurl-own-sec-env"},
			{"apiurl-grp-sec", "evg-apiurl-grp-env"},
		} {
			sec := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: tc.secret, Namespace: "default"},
				Data:       map[string][]byte{renderenv.APIURL: []byte("https://override.example/v1")},
			}
			Expect(k8sClient.Create(ctx, sec)).To(Succeed())
			DeferCleanup(func() { _ = k8sClient.Delete(ctx, sec) })
			nn := create(r, tc.name, func(a *appv1alpha1.App) {
				if tc.name == "apiurl-own-sec" {
					a.Spec.EnvFromSecret = tc.secret
				} else {
					a.Spec.EnvFromSecrets = []string{tc.secret}
				}
			})
			Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
			Expect(envMap(dep.Spec.Template.Spec.Containers[0].Env)).NotTo(HaveKey(renderenv.APIURL),
				"%s: container env must not shadow the Secret's RENDER_API_URL", tc.name)
		}
	})

	It("does not roll an existing Deployment when BEX_API_PUBLIC_URL turns on, and picks it up on the next deploy", func() {
		before := &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, BaseDomain: "onbex.test"}
		nn := create(before, "apiurl-lazy", nil)
		dep := &appsv1.Deployment{}
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(envMap(dep.Spec.Template.Spec.Containers[0].Env)).NotTo(HaveKey(renderenv.APIURL))
		storedRV := dep.ResourceVersion

		// Operator upgrades with BEX_API_PUBLIC_URL set: existing pod template stays unchanged.
		reconcileN(r, nn)
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(dep.ResourceVersion).To(Equal(storedRV), "operator upgrade alone must not rewrite the stored Deployment")
		Expect(envMap(dep.Spec.Template.Spec.Containers[0].Env)).NotTo(HaveKey(renderenv.APIURL))

		// Next deploy/restart rolls the template and adopts RENDER_API_URL.
		serveEnvtestRelease(nn, func() { reconcileN(r, nn) })
		app := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Spec.RestartedAt = "2026-11-29T00:00:00Z"
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		reconcileN(r, nn)
		Expect(k8sClient.Get(ctx, nn, dep)).To(Succeed())
		Expect(envMap(dep.Spec.Template.Spec.Containers[0].Env)).To(HaveKeyWithValue(renderenv.APIURL, "https://api.bex.co/v1"))
	})

	It("injects RENDER_API_URL on CronJobs and yields to the cron's own value", func() {
		nn := create(r, "apiurl-cron", func(a *appv1alpha1.App) {
			a.Spec.Type = appv1alpha1.TypeCronJob
			a.Spec.Schedule = "*/5 * * * *"
			a.Spec.StartCommand = "true"
		})
		cj := &batchv1.CronJob{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(nn.Name), Namespace: "default"}, cj)).To(Succeed())
		Expect(envMap(cj.Spec.JobTemplate.Spec.Template.Spec.Containers[0].Env)).To(HaveKeyWithValue(renderenv.APIURL, "https://api.bex.co/v1"))

		sec := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "apiurl-cron-own-env", Namespace: "default"},
			Data:       map[string][]byte{renderenv.APIURL: []byte("https://cron-custom/v1")},
		}
		Expect(k8sClient.Create(ctx, sec)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, sec) })
		ownNN := create(r, "apiurl-cron-own", func(a *appv1alpha1.App) {
			a.Spec.Type = appv1alpha1.TypeCronJob
			a.Spec.Schedule = "*/5 * * * *"
			a.Spec.StartCommand = "true"
			a.Spec.EnvFromSecret = sec.Name
		})
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: appv1alpha1.CronJobName(ownNN.Name), Namespace: "default"}, cj)).To(Succeed())
		Expect(envMap(cj.Spec.JobTemplate.Spec.Template.Spec.Containers[0].Env)).NotTo(HaveKey(renderenv.APIURL))
	})

	It("injects RENDER_API_URL on pre-deploy Jobs and yields to the service's own value", func() {
		runPreDeploy := func(name, envSecret string) *batchv1.Job {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Image: "busybox", Port: 3000, PreDeployCommand: "echo migrate", EnvFromSecret: envSecret},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			nn := types.NamespacedName{Name: app.Name, Namespace: "default"}
			DeferCleanup(func() {
				if got := (&appv1alpha1.App{}); k8sClient.Get(ctx, nn, got) == nil {
					Expect(k8sClient.Delete(ctx, got)).To(Succeed())
					reconcileN(r, nn)
				}
			})
			for range 2 {
				_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				Expect(err).NotTo(HaveOccurred())
			}
			jobs := &batchv1.JobList{}
			Expect(k8sClient.List(ctx, jobs)).To(Succeed())
			for i := range jobs.Items {
				if jobs.Items[i].Labels[labelApp] == app.Name {
					return &jobs.Items[i]
				}
			}
			return nil
		}

		job := runPreDeploy("apiurl-predeploy", "")
		Expect(job).NotTo(BeNil(), "expected pre-deploy Job")
		Expect(envMap(job.Spec.Template.Spec.Containers[0].Env)).To(HaveKeyWithValue(renderenv.APIURL, "https://api.bex.co/v1"))

		// Secret override suppresses the default on pre-deploy Jobs too.
		sec := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "apiurl-predeploy-own-env", Namespace: "default"},
			Data:       map[string][]byte{renderenv.APIURL: []byte("https://predeploy-custom/v1")},
		}
		Expect(k8sClient.Create(ctx, sec)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, sec) })

		ownJob := runPreDeploy("apiurl-predeploy-own", sec.Name)
		Expect(ownJob).NotTo(BeNil(), "expected pre-deploy Job for override app")
		Expect(envMap(ownJob.Spec.Template.Spec.Containers[0].Env)).NotTo(HaveKey(renderenv.APIURL))
	})

	It("injects RENDER_API_URL into native, Dockerfile and static-site builds and yields to user values", func() {
		for _, tc := range []struct {
			name, typ, builder string
		}{
			{"apiurl-bld-native", appv1alpha1.TypeWebService, build.BuilderNative},
			{"apiurl-bld-docker", appv1alpha1.TypeWebService, build.BuilderDockerfile},
			{"apiurl-bld-static", appv1alpha1.TypeStaticSite, build.BuilderNative},
		} {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: tc.name, Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Type: tc.typ, Repo: "https://github.com/acme/app", BuildCommand: "echo build"},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			DeferCleanup(func() { _ = k8sClient.Delete(ctx, app) })

			lits, _, wait, err := r.prepareSourceBuildEnv(ctx, app, "default", tc.builder)
			Expect(err).NotTo(HaveOccurred())
			Expect(wait).To(BeEmpty())
			Expect(envMap(lits)).To(HaveKeyWithValue(renderenv.APIURL, "https://api.bex.co/v1"), tc.name)

			// Unset operator setting adds nothing.
			unset := &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), BaseDomain: "onbex.test"}
			litsUnset, _, _, err := unset.prepareSourceBuildEnv(ctx, app, "default", tc.builder)
			Expect(err).NotTo(HaveOccurred())
			Expect(envMap(litsUnset)).NotTo(HaveKey(renderenv.APIURL), tc.name)
		}

		// Secret-backed RENDER_API_URL suppresses the build literal so Secret wins.
		sec := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "apiurl-bld-sec-env", Namespace: "default"},
			Data:       map[string][]byte{renderenv.APIURL: []byte("https://build-override/v1")},
		}
		Expect(k8sClient.Create(ctx, sec)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, sec) })
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "apiurl-bld-sec", Namespace: "default"},
			Spec:       appv1alpha1.AppSpec{Repo: "https://github.com/acme/app", BuildCommand: "echo build", EnvFromSecret: sec.Name},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, app) })

		lits, _, _, err := r.prepareSourceBuildEnv(ctx, app, "default", build.BuilderNative)
		Expect(err).NotTo(HaveOccurred())
		Expect(envMap(lits)).NotTo(HaveKey(renderenv.APIURL))
	})
})
