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
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/types/datacenters"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Two operator releases: every helper a tenant pod runs from bex's own image
// moves from operatorImageA to operatorImageB between them, while the code
// those helpers run stays the same.
const (
	operatorImageA = "ghcr.io/bex-co/bex-operator@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	operatorImageB = "ghcr.io/bex-co/bex-operator@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	// operatorImageC is a later release whose Key Value proxy binary differs.
	operatorImageC = "ghcr.io/bex-co/bex-operator@sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
)

// Render restarts a service's instances, and empties its edge cache, on the
// customer's own deploys, restarts, settings changes and purges, never on a
// release of Render's platform. bex's platform releases move the operator's
// own image several times a day, and tenant pods run helpers from it: the
// health-probe installer, the edge-cache tier's proxy, the Key Value proxy.
// So a new operator image alone must change no long-lived tenant pod
// template, of any kind the operator writes: a changed template rolls every
// instance, and a changed tier empties the cache (w6/m484, after w8/m133,
// w6/m469 and w3/m489). Every App passes through the whole reconciler, and
// every Deployment and StatefulSet in its namespace is compared, so the next
// field or workload that takes the operator's image fails here, wherever it
// is wired.
func TestANewOperatorImageChangesNoLongLivedTenantPodTemplate(t *testing.T) {
	tier := "Deployment " + edgeCacheTierName("web")
	// helpers are the containers of each workload that run the operator's
	// image: the guard must see them, or it guards nothing. A paid disk
	// service has no drain, and so no health-probe helper of its own, but
	// carries bex's helpers for SSH's ssh-helper (w6/m996).
	helpers := map[string]map[string][]string{
		"an edge-cached web service with a health check": {"Deployment web": {healthProbeInitName}, tier: {edgeCacheContainerName}},
		"an edge-cached web service with a disk":         {"Deployment web": {healthProbeInitName}, tier: {edgeCacheContainerName}},
		"a web service":                                  {"Deployment web": {healthProbeInitName}},
		"a free web service":                             {"Deployment web": {healthProbeInitName}},
		"a private service":                              {"Deployment web": {healthProbeInitName}},
		"a background worker":                            {},
		"a paid background worker":                       {"Deployment web": {healthProbeInitName}},
	}
	for name, newApp := range longLivedServices {
		t.Run(name, func(t *testing.T) {
			r, cl, nn := lifecycleFixture(t, newApp())
			r.BackupHelperImage = operatorImageA
			serveReleaseOne(t, r, cl, nn)
			before := tenantPodTemplates(t, cl, nn.Namespace)
			if got := containersRunningPerWorkload(before, operatorImageA); !maps.EqualFunc(got, helpers[name], slices.Equal) {
				t.Fatalf("setup: the containers running the operator's image are %v, want %v", got, helpers[name])
			}

			r.BackupHelperImage = operatorImageB
			reconcileTwice(t, r, nn)
			assertNoTemplateMoved(t, before, tenantPodTemplates(t, cl, nn.Namespace))
		})
	}

	t.Run("a Key Value store and its proxy", func(t *testing.T) {
		kv := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: "red-m484", Namespace: "tea-m484", Labels: map[string]string{labelWorkspace: "tea-m484"}},
			Spec:       appv1alpha1.KeyValueSpec{Name: "cache", Plan: "starter"},
		}
		cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(kv).
			WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
		release := func(image string) map[string]corev1.PodTemplateSpec {
			t.Helper()
			r := &KeyValueReconciler{Client: cl, Scheme: cl.Scheme(), InternalProxyImage: image, BackupHelperImage: image}
			for range 3 {
				if _, err := r.Reconcile(t.Context(), reconcile.Request{NamespacedName: client.ObjectKeyFromObject(kv)}); err != nil {
					t.Fatalf("reconcile: %v", err)
				}
			}
			return tenantPodTemplates(t, cl, kv.Namespace)
		}
		before := release(operatorImageA)
		if _, ok := before["StatefulSet "+kv.Name]; !ok {
			t.Fatalf("setup: no StatefulSet for the store among %v", slices.Collect(maps.Keys(before)))
		}
		want := map[string][]string{"Deployment " + keyValueInternalProxyName(kv): {kvInternalProxyContainer}}
		if got := containersRunningPerWorkload(before, operatorImageA); !maps.EqualFunc(got, want, slices.Equal) {
			t.Fatalf("setup: the containers running the operator's image are %v, want %v", got, want)
		}
		assertNoTemplateMoved(t, before, release(operatorImageB))

		// A release that changes the proxy's code and adds a field to its
		// rendering moves no template either: the proxy keeps the one it runs
		// until the store's own change rolls it (w6/m517). The stored template
		// stands for the older rendering, without the field.
		proxy := &appsv1.Deployment{}
		if err := cl.Get(t.Context(), client.ObjectKey{Name: keyValueInternalProxyName(kv), Namespace: kv.Namespace}, proxy); err != nil {
			t.Fatal(err)
		}
		c := &proxy.Spec.Template.Spec.Containers[0]
		c.Env = slices.DeleteFunc(c.Env, func(e corev1.EnvVar) bool { return e.Name == "BEX_KV_DRAIN_SECONDS" })
		if err := cl.Update(t.Context(), proxy); err != nil {
			t.Fatal(err)
		}
		before = tenantPodTemplates(t, cl, kv.Namespace)
		assertNoTemplateMoved(t, before, release(operatorImageC))
	})
}

// tenantPodTemplates is every long-lived workload's pod template in
// namespace, keyed by kind and name: each Deployment and StatefulSet the
// reconciler wrote, so a workload it starts writing later is guarded too.
func tenantPodTemplates(t *testing.T, cl client.Client, namespace string) map[string]corev1.PodTemplateSpec {
	t.Helper()
	templates := map[string]corev1.PodTemplateSpec{}
	for _, w := range tenantWorkloads(t, cl, namespace) {
		switch w := w.(type) {
		case *appsv1.Deployment:
			templates["Deployment "+w.Name] = w.Spec.Template
		case *appsv1.StatefulSet:
			templates["StatefulSet "+w.Name] = w.Spec.Template
		}
	}
	return templates
}

// tenantWorkloads is every Deployment and StatefulSet in namespace.
func tenantWorkloads(t *testing.T, cl client.Client, namespace string) []client.Object {
	t.Helper()
	var deployments appsv1.DeploymentList
	var statefulSets appsv1.StatefulSetList
	if err := cl.List(t.Context(), &deployments, client.InNamespace(namespace)); err != nil {
		t.Fatal(err)
	}
	if err := cl.List(t.Context(), &statefulSets, client.InNamespace(namespace)); err != nil {
		t.Fatal(err)
	}
	workloads := make([]client.Object, 0, len(deployments.Items)+len(statefulSets.Items))
	for i := range deployments.Items {
		workloads = append(workloads, &deployments.Items[i])
	}
	for i := range statefulSets.Items {
		workloads = append(workloads, &statefulSets.Items[i])
	}
	return workloads
}

// assertNoTemplateMoved fails for each workload in before whose pod template
// after changed or lost.
func assertNoTemplateMoved(t *testing.T, before, after map[string]corev1.PodTemplateSpec) {
	t.Helper()
	for workload, tmpl := range before {
		now, ok := after[workload]
		if !ok {
			t.Errorf("the pass removed %s", workload)
			continue
		}
		if diff := podTemplateDiff(tmpl, now); diff != "" {
			t.Errorf("the pass rolled %s: %s", workload, diff)
		}
	}
}

// paidWebApp is a serving web service on a paid plan, which never sleeps.
func paidWebApp(mutate ...func(*appv1alpha1.App)) *appv1alpha1.App {
	app := activeApp("tea-m484")
	app.Spec.Tier, app.Spec.IdleTTLSeconds = "pro", 0
	for _, m := range mutate {
		m(app)
	}
	return app
}

// longLivedServices makes a fresh App of each kind of service that runs
// long-lived pods: web (edge-cached, with a disk, free), private and
// background workers.
var longLivedServices = map[string]func() *appv1alpha1.App{
	"an edge-cached web service with a health check": func() *appv1alpha1.App {
		return paidWebApp(func(a *appv1alpha1.App) {
			a.Spec.CacheProfile = appv1alpha1.CacheProfileStatic
			a.Spec.HealthCheckPath = "/healthz"
		})
	},
	"an edge-cached web service with a disk": func() *appv1alpha1.App {
		return paidWebApp(func(a *appv1alpha1.App) {
			a.Spec.CacheProfile = appv1alpha1.CacheProfileAll
			a.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}
		})
	},
	"a web service":      func() *appv1alpha1.App { return paidWebApp() },
	"a free web service": func() *appv1alpha1.App { return activeApp("tea-m484") },
	"a private service": func() *appv1alpha1.App {
		return paidWebApp(func(a *appv1alpha1.App) {
			a.Spec.Type, a.Spec.Expose = appv1alpha1.TypePrivateService, false
			a.Spec.HealthCheckPath = "/healthz"
		})
	},
	"a background worker": func() *appv1alpha1.App { return heldWorkerApp("tea-m484") },
	"a paid background worker": func() *appv1alpha1.App {
		return paidWebApp(func(a *appv1alpha1.App) { a.Spec.Type, a.Spec.Expose = appv1alpha1.TypeBackgroundWorker, false })
	},
}

// containersRunningPerWorkload names, for each workload in templates that
// runs image, its init and app containers that do, in pod order.
func containersRunningPerWorkload(templates map[string]corev1.PodTemplateSpec, image string) map[string][]string {
	running := map[string][]string{}
	for workload, tmpl := range templates {
		for _, c := range slices.Concat(tmpl.Spec.InitContainers, tmpl.Spec.Containers) {
			if c.Image == image {
				running[workload] = append(running[workload], c.Name)
			}
		}
	}
	return running
}

// inPlaceWrite is a write bex makes to a running service's or Key Value's
// metadata that its pods take in place, if at all, and so rolls none of them.
type inPlaceWrite struct {
	// backfill names the bex-api backfill that makes this write to App CRs,
	// "" for none (TestEveryAppBackfillIsReconciledBeforeAndAfter).
	backfill string
	write    func(metav1.Object)
	// keyValue is whether bex makes it to a Key Value too.
	keyValue bool
	// want is the in-place labels every running pod carries after it.
	want map[string]string
}

var inPlaceWrites = map[string]inPlaceWrite{
	"a region stamp": {
		backfill: "BackfillRegionsAndDataCenters",
		write: func(obj metav1.Object) {
			regionAnnotated(obj, "virginia")
			obj.GetAnnotations()[appv1alpha1.AnnotationDataCenter] = datacenters.ForRegion("virginia").ID
		},
		keyValue: true,
		want:     map[string]string{labelRegion: "virginia"},
	},
	// environments.Service's move: the environment labels, and on an App the
	// environment's IP allow-list layer, a spec change.
	"an environment move": {
		write: func(obj metav1.Object) {
			obj.GetLabels()[labelEnvironment] = "evm-m1180-to"
			obj.GetLabels()[labelNetworkIsolation] = "evm-m1180-to"
			if app, ok := obj.(*appv1alpha1.App); ok {
				app.Spec.EnvironmentIPAllowList = []string{"203.0.113.0/24"}
				app.Generation++
			}
		},
		keyValue: true,
		want:     map[string]string{labelEnvironment: "evm-m1180-to", labelNetworkIsolation: "evm-m1180-to"},
	},
	// deploys.DeployHookTokenDigestLabel, which no pod carries.
	"a deploy-hook token index": {
		backfill: "BackfillDeployHookTokenDigests",
		write:    func(obj metav1.Object) { obj.GetLabels()["bex.co/deploy-hook-token-digest"] = "m1180" },
	},
}

// A write bex makes to a running service's metadata (the region bex-api
// stamps, the environment a move gives it) reaches its pods in place and
// rolls none of them. It must not roll them on a pass that also meets a
// stored template behind on values the operator adopts lazily
// (keepStoredTemplate, holdDatastorePriority): on 2026-12-12 bex-api's region
// backfill rolled 27 production services whose templates lagged the
// health-probe image, and on 2026-12-05 an environment move rolled two
// (w10/m1180). Each case writes its templates under an older operator
// (operatorImageA, no RENDER_API_URL, a Key Value without the datastore
// priority class), then meets a newer one and the write in one pass: every
// long-lived template stays as it was, and every running pod, a cron run's
// included, keeps running and carries the new labels.
func TestAnInPlaceWriteOverAnOlderOperatorsTemplateRollsNothing(t *testing.T) {
	apps := maps.Clone(longLivedServices)
	apps["a cron job"] = func() *appv1alpha1.App {
		return paidWebApp(func(a *appv1alpha1.App) {
			a.Spec.Type, a.Spec.Expose = appv1alpha1.TypeCronJob, false
			a.Spec.Schedule, a.Spec.Command = "* * * * *", "echo m1180"
		})
	}
	for change, c := range inPlaceWrites {
		for kind, newApp := range apps {
			t.Run(kind+" meets "+change, func(t *testing.T) {
				app := newApp()
				app.Labels[labelEnvironment] = "evm-m1180-from"
				r, cl, nn := lifecycleFixture(t, app)
				r.BackupHelperImage = operatorImageA
				if app.Spec.Type == appv1alpha1.TypeCronJob {
					reconcileTwice(t, r, nn)
				} else {
					serveReleaseOne(t, r, cl, nn)
				}
				before := settleTenantWorkloads(t, cl, nn.Namespace)
				pods := runTenantPods(t, cl, nn.Namespace, before)
				if app.Spec.Type == appv1alpha1.TypeCronJob {
					pods = append(pods, runCronRun(t, cl, liveApp(t, cl, nn)))
				}

				r.BackupHelperImage, r.APIPublicURL = operatorImageB, "https://api.bex.co"
				updateApp(t, cl, nn, func(a *appv1alpha1.App) { c.write(a) })
				reconcileTwice(t, r, nn)

				assertNoTemplateMoved(t, before, tenantPodTemplates(t, cl, nn.Namespace))
				assertRelabelledInPlace(t, cl, pods, c.want)
			})
		}
		if !c.keyValue {
			continue
		}
		t.Run("a Key Value store and its proxy meets "+change, func(t *testing.T) {
			kv := &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: "red-m1180", Namespace: "tea-m484", Labels: map[string]string{
					labelWorkspace: "tea-m484", labelEnvironment: "evm-m1180-from",
				}},
				Spec: appv1alpha1.KeyValueSpec{Name: "cache", Plan: "starter"},
			}
			cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(kv).
				WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
			r := &KeyValueReconciler{Client: cl, Scheme: cl.Scheme(), InternalProxyImage: operatorImageA, BackupHelperImage: operatorImageA}
			reconcile := func() {
				t.Helper()
				for range 3 {
					if _, err := r.Reconcile(t.Context(), reconcile.Request{NamespacedName: client.ObjectKeyFromObject(kv)}); err != nil {
						t.Fatalf("reconcile: %v", err)
					}
				}
			}
			reconcile()
			// A store from before the datastore priority class keeps running
			// without it until its own change rolls it.
			sts := &appsv1.StatefulSet{}
			if err := cl.Get(t.Context(), client.ObjectKeyFromObject(kv), sts); err != nil {
				t.Fatal(err)
			}
			sts.Spec.Template.Spec.PriorityClassName = ""
			if err := cl.Update(t.Context(), sts); err != nil {
				t.Fatal(err)
			}
			before := settleTenantWorkloads(t, cl, kv.Namespace)
			pods := runTenantPods(t, cl, kv.Namespace, before)

			r.InternalProxyImage, r.BackupHelperImage = operatorImageB, operatorImageB
			live := &appv1alpha1.KeyValue{}
			if err := cl.Get(t.Context(), client.ObjectKeyFromObject(kv), live); err != nil {
				t.Fatal(err)
			}
			c.write(live)
			if err := cl.Update(t.Context(), live); err != nil {
				t.Fatal(err)
			}
			reconcile()

			assertNoTemplateMoved(t, before, tenantPodTemplates(t, cl, kv.Namespace))
			assertRelabelledInPlace(t, cl, pods, c.want)
		})
	}
}

// A bex-api backfill writes to every App at once, on bex's schedule rather
// than the customer's, so the write must roll no service: the region
// backfill's did (w10/m1180). Each backfill in bex-api that lists App CRs must
// name the write it makes in inPlaceWrites, which reconciles every service
// kind before and after it; bex-api's own test of each backfill pins that it
// writes no more than that (resourcemeta's TestBackfillRegionsAndDataCenters,
// deploys' TestDeployHookDigestBackfillIndexesExistingTokens).
func TestEveryAppBackfillIsReconciledBeforeAndAfter(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range inPlaceWrites {
		if c.backfill != "" {
			covered[c.backfill] = true
		}
	}
	root := filepath.Join("..", "..", "..", "backend")
	found := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil || !bytes.Contains(src, []byte("ackfill")) || !bytes.Contains(src, []byte("AppList")) {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !strings.HasPrefix(strings.ToLower(fn.Name.Name), "backfill") {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "AppList" {
					found[fn.Name.Name] = true
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) == 0 {
		t.Fatalf("found no App backfill under %s: the scan no longer sees bex-api", root)
	}
	for name := range found {
		if !covered[name] {
			t.Errorf("bex-api's %s writes App CRs: add the write it makes to inPlaceWrites, so the services it reaches are reconciled before and after it", name)
		}
	}
	for name := range covered {
		if !found[name] {
			t.Errorf("inPlaceWrites names %s, which no longer lists App CRs in bex-api: drop it or rename it", name)
		}
	}
}

// settleTenantWorkloads stamps each Deployment and StatefulSet in namespace
// with the creation time the API server gives it and the fake client does
// not, which tells the label holds a workload already runs, and returns their
// pod templates.
func settleTenantWorkloads(t *testing.T, cl client.Client, namespace string) map[string]corev1.PodTemplateSpec {
	t.Helper()
	for _, w := range tenantWorkloads(t, cl, namespace) {
		if created := w.GetCreationTimestamp(); created.IsZero() {
			w.SetCreationTimestamp(metav1.Now())
			if err := cl.Update(t.Context(), w); err != nil {
				t.Fatal(err)
			}
		}
	}
	return tenantPodTemplates(t, cl, namespace)
}

// runTenantPods starts one running pod of each workload's template, owned as
// the workload's controller would own it, and returns them.
func runTenantPods(t *testing.T, cl client.Client, namespace string, templates map[string]corev1.PodTemplateSpec) []*corev1.Pod {
	t.Helper()
	pods := make([]*corev1.Pod, 0, len(templates))
	for workload, tmpl := range templates {
		kind, name, _ := strings.Cut(workload, " ")
		owner := metav1.OwnerReference{APIVersion: "apps/v1", Kind: kindReplicaSet, Name: name + "-rs", UID: types.UID(name + "-rs"), Controller: new(true)}
		if kind == "StatefulSet" {
			owner.Kind, owner.Name, owner.UID = kind, name, types.UID(name)
		}
		pods = append(pods, startPod(t, cl, corev1.Pod{ObjectMeta: metav1.ObjectMeta{
			Name: name + "-running", Namespace: namespace, Labels: maps.Clone(tmpl.Labels),
			OwnerReferences: []metav1.OwnerReference{owner},
		}, Spec: tmpl.Spec}))
	}
	return pods
}

// runCronRun starts a run of app's cron job: its Job's pod, from the
// CronJob's template.
func runCronRun(t *testing.T, cl client.Client, app appv1alpha1.App) *corev1.Pod {
	t.Helper()
	cron := &batchv1.CronJob{}
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(&app), cron); err != nil {
		t.Fatal(err)
	}
	tmpl := cron.Spec.JobTemplate.Spec.Template
	return startPod(t, cl, corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: app.Name + "-run", Namespace: app.Namespace, Labels: maps.Clone(tmpl.Labels),
		OwnerReferences: []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "Job", Name: app.Name + "-run", UID: "cron-run", Controller: new(true)}},
	}, Spec: tmpl.Spec})
}

func startPod(t *testing.T, cl client.Client, pod corev1.Pod) *corev1.Pod {
	t.Helper()
	pod.UID = types.UID(pod.Name)
	if err := cl.Create(t.Context(), &pod); err != nil {
		t.Fatal(err)
	}
	return &pod
}

// assertRelabelledInPlace fails for each pod that is gone, was replaced, or
// does not carry want.
func assertRelabelledInPlace(t *testing.T, cl client.Client, pods []*corev1.Pod, want map[string]string) {
	t.Helper()
	for _, pod := range pods {
		now := &corev1.Pod{}
		if err := cl.Get(t.Context(), client.ObjectKeyFromObject(pod), now); err != nil {
			t.Errorf("pod %s: %v", pod.Name, err)
			continue
		}
		if now.UID != pod.UID {
			t.Errorf("pod %s was replaced", pod.Name)
		}
		for key, value := range want {
			if now.Labels[key] != value {
				t.Errorf("pod %s: %s = %q, want %q in place", pod.Name, key, now.Labels[key], value)
			}
		}
	}
}
