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
	"net/http"
	"sync/atomic"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/registry"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The build package proves the cache phases are shaped correctly; this proves
// the operator actually asks for them. BEX_BUILD_CACHE reaching the Job spec is
// the one seam whose failure is completely silent — an unwired gate produces
// builds that work, cost nothing extra, and never cache, which is
// indistinguishable from a cache that is merely not hitting yet.
//
// It also submits the cached Job to a REAL API server, which the unit tests
// structurally cannot: two containers in a Job template and a second emptyDir
// are schema-visible changes, and a spec the server prunes or rejects would
// stop every build from dispatching.
var _ = Describe("build cache dispatch", func() {
	// Canonical ADR043 placement: namespace == workspace label (a labeled App
	// in the shared namespace is refused since codex-security 2026-08 F11).
	const ns = "tea-w1"

	type dispatchOpts struct {
		cache, clearCache bool
		store             build.CacheStore
		buildSource       bool
		// workspace places the App in a workspace of its own; keys makes
		// builds hold their workspace's own key.
		workspace string
		keys      *BuildCacheCredentials
		// users are per-App registry users, whose credential the push then
		// holds in place of the shared one.
		users *registry.Creds
	}
	dispatchWith := func(name string, o dispatchOpts) *batchv1.Job {
		ctx := context.Background()
		ns := ns
		if o.workspace != "" {
			ns = o.workspace
		}
		_ = k8sClient.Create(ctx, &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{Name: ns},
		}) // AlreadyExists is fine across specs
		anns := map[string]string{}
		if o.clearCache {
			anns[appv1alpha1.AnnotationClearCacheReleaseGeneration] = "1"
		}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: ns,
				Labels:      map[string]string{labelWorkspace: ns},
				Annotations: anns,
			},
			Spec: appv1alpha1.AppSpec{
				Repo: "https://github.com/bex-co/hello", Branch: "main",
				Builder: "dockerfile", Port: 3000,
			},
		}
		if o.buildSource {
			app.Spec.Type = appv1alpha1.TypeBuildSource
			app.Spec.Port = 0
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, app) })

		// bex's own image runs an S3 store's cache-save; without one, such a
		// build runs uncached.
		r := &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes,
			Registry: "zot.test:5000", BuildCache: o.cache, BuildCacheStore: o.store,
			BuildCacheKeys: o.keys, BackupHelperImage: "ghcr.io/bex-co/bex:test",
			PerAppRegistry: o.users,
		}
		nn := types.NamespacedName{Name: name, Namespace: ns}
		// Several passes: the build is only dispatched once the App has settled
		// through its earlier reconcile steps. The last error is kept so a
		// reconcile that fails every pass reports its reason instead of surfacing
		// as an unexplained Eventually timeout.
		var lastErr error
		for range 5 {
			if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
				lastErr = err
			}
		}
		var job batchv1.Job
		jobNN := types.NamespacedName{Name: build.JobName(name, "gen-1"), Namespace: ns}
		Eventually(func() error {
			return k8sClient.Get(ctx, jobNN, &job)
		}, "30s", "250ms").Should(Succeed(),
			"the reconcile never dispatched a build Job; last reconcile error: %v", lastErr)
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, &job) })
		return &job
	}
	dispatch := func(name string, cache bool, clearCache bool) *batchv1.Job {
		return dispatchWith(name, dispatchOpts{cache: cache, clearCache: clearCache})
	}
	s3Store := build.CacheStore{
		Endpoint: "https://s3.example", Bucket: "bex-build-cache", Region: "eu-central-2", Secret: "bex-build-cache-s3",
	}
	phase := func(spec corev1.PodSpec, name string) *corev1.Container {
		for _, cs := range [][]corev1.Container{spec.InitContainers, spec.Containers} {
			for i := range cs {
				if cs[i].Name == name {
					return &cs[i]
				}
			}
		}
		return nil
	}
	envOf := func(c *corev1.Container, name string) string {
		for _, e := range c.Env {
			if e.Name == name {
				return e.Value
			}
		}
		return ""
	}

	names := func(cs []corev1.Container) []string {
		out := make([]string, 0, len(cs))
		for _, c := range cs {
			out = append(out, c.Name)
		}
		return out
	}

	It("dispatches the cache phases when BEX_BUILD_CACHE is on, and the API server keeps them", func() {
		job := dispatch("cache-on-app", true, false)
		spec := job.Spec.Template.Spec
		Expect(names(spec.InitContainers)).To(ContainElement("cache-restore"))
		Expect(names(spec.Containers)).To(ContainElement("cache-save"))

		volumes := make([]string, 0, len(spec.Volumes))
		for _, v := range spec.Volumes {
			volumes = append(volumes, v.Name)
		}
		Expect(volumes).To(ContainElements("cache-in", "cache-out"))

		// The cache must address this App's OWN repository column.
		var restore *corev1.Container
		for i := range spec.InitContainers {
			if spec.InitContainers[i].Name == "cache-restore" {
				restore = &spec.InitContainers[i]
			}
		}
		Expect(restore).NotTo(BeNil())
		Expect(restore.Args).To(ContainElement(ContainSubstring("tea-w1/cache-on-app_cache:cache")))
	})

	It("skips restore and purges on a clear-cache release when the gate is on", func() {
		job := dispatch("cache-clear-app", true, true)
		spec := job.Spec.Template.Spec
		Expect(names(spec.InitContainers)).NotTo(ContainElement("cache-restore"))
		Expect(names(spec.InitContainers)).To(ContainElement("cache-purge"))
		Expect(names(spec.Containers)).To(ContainElement("cache-save"))
		volumes := make([]string, 0, len(spec.Volumes))
		for _, v := range spec.Volumes {
			volumes = append(volumes, v.Name)
		}
		Expect(volumes).To(ContainElement("cache-out"))
		Expect(volumes).NotTo(ContainElement("cache-in"))
	})

	It("dispatches an unchanged build Job when the gate is off", func() {
		job := dispatch("cache-off-app", false, false)
		spec := job.Spec.Template.Spec
		Expect(names(spec.InitContainers)).NotTo(ContainElement("cache-restore"))
		Expect(names(spec.InitContainers)).NotTo(ContainElement("cache-purge"))
		// The push alone: this reconciler pushes with the shared credential, so
		// BuildKit runs whole before it (w22/m1174).
		Expect(names(spec.Containers)).To(Equal([]string{"push"}))
		Expect(names(spec.InitContainers)).To(ContainElement("buildkit"))
		for _, v := range spec.Volumes {
			Expect(v.Name).NotTo(Or(Equal("cache-in"), Equal("cache-out")))
		}
	})

	It("dispatches S3 cache phases under BEX_BUILD_CACHE=s3, and the API server keeps their optional credential", func() {
		job := dispatchWith("cache-s3-app", dispatchOpts{cache: true, store: s3Store})
		spec := job.Spec.Template.Spec
		check, restore, save := phase(spec, "cache-check"), phase(spec, "cache-restore"), phase(spec, "cache-save")
		Expect(check).NotTo(BeNil())
		Expect(restore).NotTo(BeNil())
		Expect(save).NotTo(BeNil())
		initNames := names(spec.InitContainers)
		Expect(initNames).To(ContainElements("cache-check", "clone", "cache-restore"))
		var app appv1alpha1.App
		Expect(k8sClient.Get(context.Background(), types.NamespacedName{Name: "cache-s3-app", Namespace: ns}, &app)).To(Succeed())
		// The App lifetime's own prefix, in its workspace's column.
		for _, c := range []*corev1.Container{check, restore, save} {
			Expect(envOf(c, "BEX_CACHE_URI")).To(Equal("s3://bex-build-cache/bc-tea-w1/" + string(app.UID) + "/layer-cache/"))
			Expect(c.EnvFrom).To(HaveLen(1))
			Expect(c.EnvFrom[0].SecretRef.Name).To(Equal("bex-build-cache-s3"))
			Expect(c.EnvFrom[0].SecretRef.Optional).NotTo(BeNil())
			Expect(*c.EnvFrom[0].SecretRef.Optional).To(BeTrue())
		}
		Expect(phase(spec, "buildkit").EnvFrom).To(BeEmpty())
	})

	It("gives each workspace's build its own key, and builds a workspace without one uncached", func() {
		const keyed, keyless = "tea-0000000000000000000k", "tea-0000000000000000000l"
		ctx := context.Background()
		Expect(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: keyed}})).To(Succeed())
		key := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: BuildCacheSecretName(keyed), Namespace: keyed},
			Data:       map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("ws-access"), "AWS_SECRET_ACCESS_KEY": []byte("ws-secret")},
		}
		Expect(k8sClient.Create(ctx, key)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, key) })

		// The bucket-wide Secret is still named, as during a switch-over: no
		// build may hold it once workspaces hold their own keys.
		keys := &BuildCacheCredentials{}
		job := dispatchWith("cache-key-app", dispatchOpts{cache: true, store: s3Store, workspace: keyed, keys: keys})
		spec := job.Spec.Template.Spec
		var app appv1alpha1.App
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "cache-key-app", Namespace: keyed}, &app)).To(Succeed())
		for _, name := range []string{"cache-check", "cache-restore", "cache-save"} {
			c := phase(spec, name)
			Expect(c).NotTo(BeNil(), name)
			Expect(envOf(c, "BEX_CACHE_URI")).To(Equal("s3://bex-build-cache/bc-" + keyed + "/" + string(app.UID) + "/layer-cache/"))
			Expect(c.EnvFrom).To(HaveLen(1))
			Expect(c.EnvFrom[0].SecretRef.Name).To(Equal(BuildCacheSecretName(keyed)))
		}
		for _, cs := range [][]corev1.Container{spec.InitContainers, spec.Containers} {
			for _, c := range cs {
				for _, from := range c.EnvFrom {
					if from.SecretRef != nil {
						Expect(from.SecretRef.Name).NotTo(Equal("bex-build-cache-s3"), c.Name)
					}
				}
			}
		}

		uncached := dispatchWith("cache-keyless-app", dispatchOpts{cache: true, store: s3Store, workspace: keyless, keys: keys})
		spec = uncached.Spec.Template.Spec
		for _, name := range []string{"cache-check", "cache-restore", "cache-purge", "cache-save"} {
			Expect(phase(spec, name)).To(BeNil(), name)
		}
		Expect(keys.kickQueue()).To(Receive(Equal(keyless)))
	})

	// Production's builds push with their App's own credential, so the cache's
	// key alone says where BuildKit runs.
	It("starts cache-save after BuildKit under the bucket-wide key, and beside it under the workspace's own", func() {
		const workspace = "tea-0000000000000000000m"
		ctx := context.Background()
		for _, ns := range []string{workspace, "zot-cache-order"} {
			Expect(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}})).To(Succeed())
		}
		for _, secret := range []*corev1.Secret{
			{ObjectMeta: metav1.ObjectMeta{Name: "zot-htpasswd", Namespace: "zot-cache-order"}, Data: map[string][]byte{"htpasswd": {}}},
			{ObjectMeta: metav1.ObjectMeta{Name: BuildCacheSecretName(workspace), Namespace: workspace},
				Data: map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("ws-access"), "AWS_SECRET_ACCESS_KEY": []byte("ws-secret")}},
		} {
			Expect(k8sClient.Create(ctx, secret)).To(Succeed())
			DeferCleanup(func() { _ = k8sClient.Delete(ctx, secret) })
		}
		accepted := &atomic.Int32{}
		accepted.Store(http.StatusOK)
		users := &registry.Creds{
			Client: k8sClient, ZotNamespace: "zot-cache-order", HTPasswdName: "zot-htpasswd", ConfigName: "zot-config",
			Registry: "zot.test:5000", HTTPClient: &http.Client{Transport: staticStatusTransport{status: accepted}},
		}

		bucketWide := dispatchWith("cache-order-shared", dispatchOpts{cache: true, store: s3Store, workspace: workspace, users: users}).Spec.Template.Spec
		Expect(phase(bucketWide, "cache-save").EnvFrom[0].SecretRef.Name).To(Equal(s3Store.Secret))
		Expect(names(bucketWide.Containers)).To(Equal([]string{"push", "cache-save"}))
		Expect(names(bucketWide.InitContainers)).To(HaveExactElements("cache-check", "clone", "cache-restore", "buildkit"))

		own := dispatchWith("cache-order-own", dispatchOpts{cache: true, store: s3Store, workspace: workspace, keys: &BuildCacheCredentials{}, users: users}).Spec.Template.Spec
		Expect(phase(own, "cache-save").EnvFrom[0].SecretRef.Name).To(Equal(BuildCacheSecretName(workspace)))
		Expect(names(own.Containers)).To(Equal([]string{"buildkit", "push", "cache-save"}))
	})

	It("gives a Build Source carrier the same S3 phases and purges them on a clear-cache release", func() {
		warm := dispatchWith("cache-s3-src", dispatchOpts{cache: true, store: s3Store, buildSource: true})
		Expect(phase(warm.Spec.Template.Spec, "cache-check")).NotTo(BeNil())
		Expect(phase(warm.Spec.Template.Spec, "cache-restore")).NotTo(BeNil())
		Expect(phase(warm.Spec.Template.Spec, "cache-save")).NotTo(BeNil())

		clear := dispatchWith("cache-s3-src-clear", dispatchOpts{cache: true, clearCache: true, store: s3Store, buildSource: true})
		spec := clear.Spec.Template.Spec
		Expect(phase(spec, "cache-check")).To(BeNil())
		Expect(phase(spec, "cache-restore")).To(BeNil())
		purge := phase(spec, "cache-purge")
		Expect(purge).NotTo(BeNil())
		Expect(envOf(purge, "BEX_CACHE_URI")).To(HaveSuffix("/layer-cache/"))
		Expect(phase(spec, "cache-save")).NotTo(BeNil())
	})
})
