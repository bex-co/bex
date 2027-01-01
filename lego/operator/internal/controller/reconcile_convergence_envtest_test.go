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
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The convergence invariant (w7/m84): a reconcile that changes nothing writes
// nothing.
//
// Every owned object in this package is authored through
// controllerutil.CreateOrUpdate, which PUTs unless the projection DeepEquals
// what it fetched. Because the API server defaults a long list of optional
// pod-template fields on write, a projection that rebuilds a container or a
// PodSpec without them can never equal the stored object, and every reconcile
// of an unchanged App/KeyValue/Database re-issues the same PUT forever — once
// per object, per pass, per tenant. w9/m57 fixed one instance of exactly this
// (a Service's Protocol) in July; nothing generalized the check, and the
// Deployment instance survived until w7/m84. This is the generalization.
//
// The oracle is the client itself, not resourceVersion. The API server
// re-defaults an incoming object, finds the result identical to what is stored,
// and skips etcd — so a redundant PUT leaves resourceVersion untouched and
// fires no watch event. An RV-only assertion would therefore pass against the
// very bug this file exists to catch. writeRecorder counts the requests instead,
// which is the OperationResultNone the definition of done asks for; the RV
// snapshot is kept alongside it as the second, independent half.
//
// Status writes are counted for the App and datastore fixtures below. No kubelet
// runs here, so a web or worker fixture is a rollout whose pods never start: its
// passes must leave what the status says of it alone (w3-routine/371).
// Ready and suspended datastores are explicitly constructed to cover both
// status convergence and real lifecycle transitions (w7/033).
//
// Known limits, so the green is read correctly:
//   - Built-in resources use real schema defaults. Third-party CRDs remain
//     stubs without webhooks; the Database case injects representative live
//     CNPG defaults and asserts zero subsequent writes. Unit request-count
//     tests cover the other shared unstructured projections and ObjectStore.
//     These test ownership preservation, not upstream admission validation.
//   - The build namespace's per-App execution-egress policy, whose per-pass
//     projection w7/032 noted, is no longer written or read by a pass
//     (w22/m1132); only the App finalizer deletes an owned one.
//   - Objects no shape below reaches (kpack, build Jobs, the static publish
//     path) are Create-once rather than CreateOrUpdate-per-pass, so they cannot
//     churn the way this invariant tests for.

// writeRecorder wraps a client.Client and records every mutating call made
// through it.
type writeRecorder struct {
	client.Client
	writes       []string
	recordStatus bool
}

// Status recording is opt-in for fixtures that have a stable lifecycle state.
func (w *writeRecorder) Status() client.SubResourceWriter {
	return &statusWriteRecorder{SubResourceWriter: w.Client.Status(), owner: w}
}

type statusWriteRecorder struct {
	client.SubResourceWriter
	owner *writeRecorder
}

func (w *statusWriteRecorder) Update(ctx context.Context, obj client.Object, opts ...client.SubResourceUpdateOption) error {
	if w.owner.recordStatus {
		w.owner.record("status update", obj)
	}
	return w.SubResourceWriter.Update(ctx, obj, opts...)
}

func (w *statusWriteRecorder) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
	if w.owner.recordStatus {
		w.owner.record("status patch", obj)
	}
	return w.SubResourceWriter.Patch(ctx, obj, patch, opts...)
}

func (w *writeRecorder) record(verb string, obj client.Object) {
	kind := fmt.Sprintf("%T", obj)
	if gvk, err := apiutil.GVKForObject(obj, w.Scheme()); err == nil {
		kind = gvk.Kind
	}
	w.writes = append(w.writes, fmt.Sprintf("%s %s/%s", verb, kind, obj.GetName()))
}

func (w *writeRecorder) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	w.record("create", obj)
	return w.Client.Create(ctx, obj, opts...)
}

func (w *writeRecorder) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	w.record("update", obj)
	return w.Client.Update(ctx, obj, opts...)
}

func (w *writeRecorder) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	w.record("patch", obj)
	return w.Client.Patch(ctx, obj, patch, opts...)
}

func (w *writeRecorder) Delete(ctx context.Context, obj client.Object, opts ...client.DeleteOption) error {
	w.record("delete", obj)
	return w.Client.Delete(ctx, obj, opts...)
}

func (w *writeRecorder) reset() { w.writes = nil }

func (w *writeRecorder) sorted() []string {
	out := append([]string(nil), w.writes...)
	sort.Strings(out)
	return out
}

// convergenceKinds is every namespaced kind the three controllers own. Listed
// as unstructured so the CNPG/cert-manager/Traefik CRDs need no Go types, and
// so a kind a projection starts authoring is picked up by name alone.
var convergenceKinds = []schema.GroupVersionKind{
	{Group: "apps", Version: "v1", Kind: "Deployment"},
	{Group: "apps", Version: "v1", Kind: "StatefulSet"},
	{Group: "", Version: "v1", Kind: "Service"},
	{Group: "", Version: "v1", Kind: "Secret"},
	{Group: "", Version: "v1", Kind: "ConfigMap"},
	{Group: "", Version: "v1", Kind: "ServiceAccount"},
	{Group: "batch", Version: "v1", Kind: "Job"},
	{Group: "batch", Version: "v1", Kind: "CronJob"},
	{Group: "networking.k8s.io", Version: "v1", Kind: "Ingress"},
	{Group: "networking.k8s.io", Version: "v1", Kind: "NetworkPolicy"},
	{Group: "postgresql.cnpg.io", Version: "v1", Kind: "Cluster"},
	{Group: "cert-manager.io", Version: "v1", Kind: "Certificate"},
	{Group: "traefik.io", Version: "v1alpha1", Kind: "Middleware"},
}

// convergenceDiskSnapshots is a configured snapshot store, so a disk-bearing
// App reconciles its nightly backup CronJob.
var convergenceDiskSnapshots = DiskSnapshotStore{
	Endpoint: "https://s3.example.invalid", Bucket: "bex-disk-snapshots", Prefix: "disks",
	S3Secret: "bex-disk-snapshot-s3", AgePublicKey: "age1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqsxfa9d",
}

// ownedResourceVersions maps "Kind/name" to resourceVersion for every object in
// ns that owner controls.
func ownedResourceVersions(ctx context.Context, owner client.Object, ns string) map[string]string {
	out := map[string]string{}
	for _, gvk := range convergenceKinds {
		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(gvk.GroupVersion().WithKind(gvk.Kind + "List"))
		if err := k8sClient.List(ctx, list, client.InNamespace(ns)); err != nil {
			continue // the CRD is absent from this envtest; nothing of that kind exists
		}
		for i := range list.Items {
			item := &list.Items[i]
			if !metav1.IsControlledBy(item, owner) {
				continue
			}
			out[gvk.Kind+"/"+item.GetName()] = item.GetResourceVersion()
		}
	}
	return out
}

// changedObjects diffs two ownedResourceVersions snapshots.
func changedObjects(before, after map[string]string) []string {
	var out []string
	for key, rv := range after {
		if prev, ok := before[key]; !ok {
			out = append(out, "appeared "+key)
		} else if prev != rv {
			out = append(out, "changed "+key)
		}
	}
	for key := range before {
		if _, ok := after[key]; !ok {
			out = append(out, "disappeared "+key)
		}
	}
	sort.Strings(out)
	return out
}

// reconcileToFixedPoint runs five passes — more than the longest settle in this
// package (finalizer → credentials → workload → status), so the pass the caller
// measures afterwards is genuinely redundant.
func reconcileToFixedPoint(run func() (ctrl.Result, error)) {
	GinkgoHelper()
	for range 5 {
		_, err := run()
		Expect(err).NotTo(HaveOccurred())
	}
}

// divergence settles the reconciler, then reports everything one further,
// entirely redundant pass did that it should not have: each write it issued,
// and each owned object whose resourceVersion moved.
//
// wantKinds names the objects the shape is supposed to have produced. Asserting
// them is what keeps the invariant from passing vacuously: an owner that owns
// nothing writes nothing on the next pass too.
func divergence(
	ctx context.Context,
	rec *writeRecorder,
	run func() (ctrl.Result, error),
	owner client.Object,
	wantKinds ...string,
) []string {
	GinkgoHelper()
	ns := owner.GetNamespace()
	reconcileToFixedPoint(run)
	before := ownedResourceVersions(ctx, owner, ns)
	owned := make([]string, 0, len(before))
	for key := range before {
		owned = append(owned, strings.SplitN(key, "/", 2)[0])
	}
	Expect(owned).To(ContainElements(wantKinds), "%s must own every kind its shape produces", owner.GetName())
	rec.reset()
	_, err := run()
	Expect(err).NotTo(HaveOccurred())
	return append(rec.sorted(), changedObjects(before, ownedResourceVersions(ctx, owner, ns))...)
}

// deleteOwner removes the CR and drives its reconciler through the deletion
// path, so the next spec starts from a clean namespace (envtest runs no GC).
// A teardown error stops the drain rather than failing the spec that already
// passed; the leftover object is named after its spec, so a later collision is
// traceable.
func deleteOwner(ctx context.Context, owner client.Object, run func() (ctrl.Result, error)) {
	GinkgoHelper()
	Expect(k8sClient.Delete(ctx, owner)).To(Succeed())
	for range 3 {
		if _, err := run(); err != nil {
			return
		}
	}
}

var _ = Describe("Reconcile convergence (w7/m84)", func() {
	const namespace = "default"
	ctx := context.Background()

	It("writes nothing on a redundant App reconcile, for every workload shape", func() {
		for _, tc := range []struct {
			name      string
			spec      appv1alpha1.AppSpec
			owns      []string
			snapshots bool
		}{
			{name: "converge-web", owns: []string{"Deployment", "Service"}, spec: appv1alpha1.AppSpec{
				Image: "ghcr.io/example/web:v1", Port: 3000, HealthCheckPath: "/healthz",
			}},
			{name: "converge-tcp", owns: []string{"Deployment", "Service"}, spec: appv1alpha1.AppSpec{
				// No healthCheckPath: the probes are TCPSocket rather than HTTPGet,
				// which is a different set of defaulted probe fields.
				Image: "ghcr.io/example/tcp:v1", Port: 3000,
			}},
			{name: "converge-routed", owns: []string{"Deployment", "Service", "Ingress", "Middleware"}, spec: appv1alpha1.AppSpec{
				// Ingress + all three ipAllowList middlewares (service,
				// environment, workspace) + the websocket meter middleware + a
				// projected secret-files volume, so the Traefik middleware
				// projection and the volume defaults are covered too.
				Image: "ghcr.io/example/routed:v1", Port: 8080, Expose: true,
				Hosts:                  []string{"routed.example.test"},
				IPAllowList:            []string{"10.0.0.0/8"},
				EnvironmentIPAllowList: []string{"192.168.0.0/16"},
				WorkspaceIPAllowList:   []string{"198.51.100.0/24"},
				FilesFromSecrets:       []string{"routed-files"},
			}},
			{name: "converge-worker", owns: []string{"Deployment"}, spec: appv1alpha1.AppSpec{
				Image: "ghcr.io/example/worker:v1", Type: appv1alpha1.TypeBackgroundWorker,
			}},
			{name: "converge-cron", owns: []string{"CronJob"}, spec: appv1alpha1.AppSpec{
				Image: "ghcr.io/example/cron:v1", Type: appv1alpha1.TypeCronJob,
				Schedule: "*/5 * * * *",
			}},
			// A suspended cron settles Hibernated: its poll must not stamp
			// Deploying and then restore Hibernated (w5/074).
			{name: "converge-cron-suspended", owns: []string{"CronJob"}, spec: appv1alpha1.AppSpec{
				Image: "ghcr.io/example/cron:v1", Type: appv1alpha1.TypeCronJob,
				Schedule: "*/5 * * * *", Suspended: true,
			}},
			// A disk brings its nightly snapshot CronJob, whose spec once left
			// Suspend for the API server to default (w37/076).
			{name: "converge-disk", owns: []string{"Deployment", "Service", "CronJob"}, snapshots: true, spec: appv1alpha1.AppSpec{
				Image: "ghcr.io/example/disk:v1", Port: 3000, Tier: "starter",
				Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10},
			}},
		} {
			rec := &writeRecorder{Client: k8sClient, recordStatus: true}
			r := &AppReconciler{
				Client: rec, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes,
				BaseDomain: "example.test", ClusterIssuer: "letsencrypt-staging",
			}
			if tc.snapshots {
				r.DiskSnapshots, r.BackupHelperImage = convergenceDiskSnapshots, "ghcr.io/bex-co/bex:test"
			}
			nn := types.NamespacedName{Name: tc.name, Namespace: namespace}
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: tc.name, Namespace: namespace},
				Spec:       tc.spec,
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			run := func() (ctrl.Result, error) {
				return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			}
			Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
			Expect(divergence(ctx, rec, run, app, tc.owns...)).To(BeEmpty(),
				"%s: a converged App reconcile must write nothing and change no owned object", tc.name)

			Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
			deleteOwner(ctx, app, run)
		}
	})

	// The skipped write must never hide a real change (w37/076): each change
	// below rewrites the disk's backup CronJob on the next pass, and the pass
	// after that writes nothing again.
	It("rewrites a disk's backup CronJob on each real change, and only then", func() {
		const name = "converge-disk-changes"
		owns := []string{"Deployment", "Service", "CronJob"}
		rec := &writeRecorder{Client: k8sClient}
		r := &AppReconciler{
			Client: rec, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes,
			DiskSnapshots: convergenceDiskSnapshots, BackupHelperImage: "ghcr.io/bex-co/bex:test",
		}
		nn := types.NamespacedName{Name: name, Namespace: namespace}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec: appv1alpha1.AppSpec{
				Image: "ghcr.io/example/disk:v1", Port: 3000, Tier: "starter",
				Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		run := func() (ctrl.Result, error) {
			return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		}
		cronKey := types.NamespacedName{Name: diskBackupName(name), Namespace: namespace}
		stored := func() *batchv1.CronJob {
			GinkgoHelper()
			cron := &batchv1.CronJob{}
			Expect(k8sClient.Get(ctx, cronKey, cron)).To(Succeed())
			return cron
		}
		snapshot := func(cron *batchv1.CronJob) *corev1.Container {
			return &cron.Spec.JobTemplate.Spec.Template.Spec.Containers[0]
		}
		env := func(cron *batchv1.CronJob, key string) string {
			for _, e := range snapshot(cron).Env {
				if e.Name == key {
					return e.Value
				}
			}
			return ""
		}
		// drift edits the stored CronJob the way a person or another controller
		// would; editApp is the owner changing the service.
		drift := func(edit func(*batchv1.CronJob)) func() {
			return func() {
				cron := stored()
				edit(cron)
				Expect(k8sClient.Update(ctx, cron)).To(Succeed())
			}
		}
		editApp := func(edit func(*appv1alpha1.App)) func() {
			return func() {
				Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
				edit(app)
				Expect(k8sClient.Update(ctx, app)).To(Succeed())
			}
		}
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(divergence(ctx, rec, run, app, owns...)).To(BeEmpty())
		schedule := stored().Spec.Schedule

		for _, tc := range []struct {
			change string
			apply  func()
			check  func(*batchv1.CronJob)
		}{
			{"the backup image", func() { r.BackupHelperImage = "ghcr.io/bex-co/bex:next" }, func(cron *batchv1.CronJob) {
				Expect(snapshot(cron).Image).To(Equal("ghcr.io/bex-co/bex:next"))
			}},
			{"the disk's size", editApp(func(app *appv1alpha1.App) { app.Spec.Disk.SizeGB = 20 }), func(cron *batchv1.CronJob) {
				Expect(env(cron, "BEX_DISK_SIZE_GB")).To(Equal("20"))
			}},
			{"the service suspended", editApp(func(app *appv1alpha1.App) { app.Spec.Suspended = true }), func(cron *batchv1.CronJob) {
				// No pod to sit beside: the snapshot only prefers its node.
				affinity := cron.Spec.JobTemplate.Spec.Template.Spec.Affinity.PodAffinity
				Expect(affinity.RequiredDuringSchedulingIgnoredDuringExecution).To(BeEmpty())
				Expect(affinity.PreferredDuringSchedulingIgnoredDuringExecution).To(HaveLen(1))
				Expect(cron.Spec.Suspend).To(HaveValue(BeFalse()), "a suspended service keeps its nightly snapshot")
			}},
			{"a schedule edited in place", drift(func(cron *batchv1.CronJob) { cron.Spec.Schedule = "0 0 * * *" }), func(cron *batchv1.CronJob) {
				Expect(cron.Spec.Schedule).To(Equal(schedule))
			}},
			{"a retention edited in place", drift(func(cron *batchv1.CronJob) {
				vars := snapshot(cron).Env
				for i := range vars {
					if vars[i].Name == "BEX_DISK_SNAPSHOT_RETAIN" {
						vars[i].Value = "1"
					}
				}
			}), func(cron *batchv1.CronJob) {
				Expect(env(cron, "BEX_DISK_SNAPSHOT_RETAIN")).To(Equal("7"))
			}},
			{"a CronJob suspended in place", drift(func(cron *batchv1.CronJob) { cron.Spec.Suspend = new(true) }), func(cron *batchv1.CronJob) {
				Expect(cron.Spec.Suspend).To(HaveValue(BeFalse()))
			}},
		} {
			tc.apply()
			rec.reset()
			_, err := run()
			Expect(err).NotTo(HaveOccurred())
			Expect(rec.sorted()).To(ContainElement("update CronJob/"+cronKey.Name), "%s must rewrite the backup CronJob", tc.change)
			tc.check(stored())
			Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
			Expect(divergence(ctx, rec, run, app, owns...)).To(BeEmpty(), "after %s, a repeat pass must write nothing", tc.change)
		}

		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		deleteOwner(ctx, app, run)
	})

	It("writes nothing on a redundant KeyValue reconcile, with and without backups", func() {
		for _, tc := range []struct {
			name   string
			owns   []string
			backup BackupStore
		}{
			{name: "converge-kv", owns: []string{"StatefulSet", "Service", "Secret", "NetworkPolicy"}},
			{name: "converge-kv-backed", owns: []string{"StatefulSet", "Service", "Secret", "NetworkPolicy", "CronJob"}, backup: BackupStore{
				DestinationPath: "s3://bex-tfstate/keyvalue",
				EndpointURL:     "https://s3.example.test",
				S3Secret:        "bex-kv-backup-s3",
			}},
		} {
			rec := &writeRecorder{Client: k8sClient, recordStatus: true}
			r := &KeyValueReconciler{Client: rec, Scheme: k8sClient.Scheme(), Backup: tc.backup}
			nn := types.NamespacedName{Name: tc.name, Namespace: namespace}
			kv := &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: tc.name, Namespace: namespace},
				Spec:       appv1alpha1.KeyValueSpec{Name: tc.name, Plan: "standard"},
			}
			Expect(k8sClient.Create(ctx, kv)).To(Succeed())
			run := func() (ctrl.Result, error) {
				return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			}
			Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
			Expect(divergence(ctx, rec, run, kv, tc.owns...)).To(BeEmpty(),
				"%s: a converged KeyValue reconcile must write nothing and change no owned object", tc.name)

			// Supply the StatefulSet-controller observation absent in envtest.
			sts := &appsv1.StatefulSet{}
			Expect(k8sClient.Get(ctx, nn, sts)).To(Succeed())
			pvc := sts.Spec.VolumeClaimTemplates[0].DeepCopy()
			pvc.ObjectMeta = metav1.ObjectMeta{Name: keyValuePVCName(kv.Name), Namespace: namespace}
			pvc.Spec.VolumeName = "pv-" + kv.Name
			Expect(k8sClient.Create(ctx, pvc)).To(Succeed())
			DeferCleanup(func() { Expect(k8sClient.Delete(ctx, pvc)).To(Succeed()) })
			pvc.Status.Phase = corev1.ClaimBound
			pvc.Status.Capacity = pvc.Spec.Resources.Requests.DeepCopy()
			Expect(k8sClient.Status().Update(ctx, pvc)).To(Succeed())
			sts.Status = appsv1.StatefulSetStatus{
				ObservedGeneration: sts.Generation, Replicas: 1, CurrentReplicas: 1,
				UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1,
				CurrentRevision: "ready", UpdateRevision: "ready",
			}
			Expect(k8sClient.Status().Update(ctx, sts)).To(Succeed())
			Expect(divergence(ctx, rec, run, kv, tc.owns...)).To(BeEmpty())
			Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
			Expect(kv.Status.Phase).To(Equal(appv1alpha1.KVPhaseReady))

			kv.Spec.Suspended = true
			Expect(k8sClient.Update(ctx, kv)).To(Succeed())
			Expect(divergence(ctx, rec, run, kv, tc.owns...)).To(BeEmpty())
			Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
			Expect(kv.Status.Phase).To(Equal(appv1alpha1.KVPhaseReady))
			Expect(kv.Status.Conditions).To(ContainElement(HaveField("Reason", reasonSuspended)))
			deleteOwner(ctx, kv, run)
		}
	})

	// w4/m330: a real API server defaults the StatefulSet it stores; the held
	// policy must still compare equal, or a policy change would roll the pod.
	It("keeps a KeyValue's StatefulSet unchanged across a maxmemory policy change", func() {
		const name = "converge-kv-policy"
		rec := &writeRecorder{Client: k8sClient, recordStatus: true}
		r := &KeyValueReconciler{Client: rec, Scheme: k8sClient.Scheme()}
		nn := types.NamespacedName{Name: name, Namespace: namespace}
		kv := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec:       appv1alpha1.KeyValueSpec{Name: name, Plan: "standard", MaxmemoryPolicy: "allkeys-lru"},
		}
		Expect(k8sClient.Create(ctx, kv)).To(Succeed())
		run := func() (ctrl.Result, error) {
			return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		}
		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
		Expect(divergence(ctx, rec, run, kv, "StatefulSet")).To(BeEmpty())
		before := &appsv1.StatefulSet{}
		Expect(k8sClient.Get(ctx, nn, before)).To(Succeed())

		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
		kv.Spec.MaxmemoryPolicy = "volatile-lru"
		Expect(k8sClient.Update(ctx, kv)).To(Succeed())
		for range 2 {
			_, err := run()
			Expect(err).NotTo(HaveOccurred())
		}
		after := &appsv1.StatefulSet{}
		Expect(k8sClient.Get(ctx, nn, after)).To(Succeed())
		Expect(after.Generation).To(Equal(before.Generation), "the policy change rolled the StatefulSet")
		Expect(apiequality.Semantic.DeepEqual(after.Spec.Template, before.Spec.Template)).To(BeTrue())
		Expect(valkeyArgsMaxmemoryPolicy(after.Spec.Template.Spec.Containers)).To(Equal("allkeys-lru"))

		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
		deleteOwner(ctx, kv, run)
	})

	It("writes nothing on a redundant Database reconcile", func() {
		const name = "dpg-converge"
		rec := &writeRecorder{Client: k8sClient, recordStatus: true}
		r := &DatabaseReconciler{Client: rec, Scheme: k8sClient.Scheme()}
		nn := types.NamespacedName{Name: name, Namespace: namespace}
		db := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec:       appv1alpha1.DatabaseSpec{Name: "converge", Plan: "basic-1gb"},
		}
		Expect(k8sClient.Create(ctx, db)).To(Succeed())
		run := func() (ctrl.Result, error) {
			return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		}
		Expect(k8sClient.Get(ctx, nn, db)).To(Succeed())
		Expect(divergence(ctx, rec, run, db, "Cluster")).To(BeEmpty(),
			"a converged Database reconcile must write nothing and change no owned object")

		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(cnpgClusterGVK)
		Expect(k8sClient.Get(ctx, nn, cluster)).To(Succeed())
		// A single-instance Cluster is projected with enablePDB false (w7/m90),
		// so the CNPG webhook has nothing to default there; only the other
		// admission defaults are simulated below.
		pdb, found, err := unstructured.NestedBool(cluster.Object, "spec", "enablePDB")
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue(), "single-instance Cluster must carry an explicit enablePDB")
		Expect(pdb).To(BeFalse(), "single-instance Cluster must not install a zero-disruption PDB")
		// Simulate the live CNPG webhook defaults absent from the stub CRD.
		Expect(unstructured.SetNestedField(cluster.Object, "logical", "spec", "postgresql", "parameters", "wal_level")).To(Succeed())
		Expect(unstructured.SetNestedField(cluster.Object, "UTF8", "spec", "bootstrap", "initdb", "encoding")).To(Succeed())
		admitCNPGCluster(cluster)
		Expect(k8sClient.Update(ctx, cluster)).To(Succeed())
		rec.reset()
		_, err = run()
		Expect(err).NotTo(HaveOccurred())
		Expect(rec.sorted()).To(BeEmpty(), "webhook-defaulted Cluster must cause zero update requests")
		Expect(unstructured.SetNestedField(cluster.Object, int64(1), "status", "readyInstances")).To(Succeed())
		Expect(k8sClient.Status().Update(ctx, cluster)).To(Succeed())
		Expect(divergence(ctx, rec, run, db, "Cluster")).To(BeEmpty())
		Expect(k8sClient.Get(ctx, nn, db)).To(Succeed())
		Expect(db.Status.Phase).To(Equal(appv1alpha1.DBPhaseReady))
		Expect(db.Status.Provisioned).To(BeTrue(), "first Ready records status.provisioned (w4/m137)")

		// A Cluster projected before w7/m90 carries no enablePDB in its recorded
		// projection and CNPG defaulted it to true. One reconcile must write the
		// false, then converge again — this is how the live single-instance
		// estate reaches enablePDB false without a one-shot.
		Expect(k8sClient.Get(ctx, nn, cluster)).To(Succeed())
		annotations := cluster.GetAnnotations()
		var previous map[string]any
		Expect(json.Unmarshal([]byte(annotations[annotationProjectedSpec]), &previous)).To(Succeed())
		delete(previous, "enablePDB")
		encoded, err := json.Marshal(previous)
		Expect(err).NotTo(HaveOccurred())
		annotations[annotationProjectedSpec] = string(encoded)
		cluster.SetAnnotations(annotations)
		Expect(unstructured.SetNestedField(cluster.Object, true, "spec", "enablePDB")).To(Succeed())
		Expect(k8sClient.Update(ctx, cluster)).To(Succeed())
		rec.reset()
		_, err = run()
		Expect(err).NotTo(HaveOccurred())
		Expect(rec.sorted()).To(ContainElement(ContainSubstring("Cluster")), "a pre-m90 single-instance Cluster must be updated to enablePDB false")
		Expect(k8sClient.Get(ctx, nn, cluster)).To(Succeed())
		pdb, _, err = unstructured.NestedBool(cluster.Object, "spec", "enablePDB")
		Expect(err).NotTo(HaveOccurred())
		Expect(pdb).To(BeFalse())
		wal, _, _ := unstructured.NestedString(cluster.Object, "spec", "postgresql", "parameters", "wal_level")
		Expect(wal).To(Equal("logical"), "flipping enablePDB must not wipe unrelated CNPG defaults")
		Expect(divergence(ctx, rec, run, db, "Cluster")).To(BeEmpty())
		deleteOwner(ctx, db, run)
	})

	It("keeps CNPG's default PDB on an HA Database", func() {
		const name = "dpg-converge-ha"
		rec := &writeRecorder{Client: k8sClient, recordStatus: true}
		r := &DatabaseReconciler{Client: rec, Scheme: k8sClient.Scheme()}
		nn := types.NamespacedName{Name: name, Namespace: namespace}
		db := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec:       appv1alpha1.DatabaseSpec{Name: "converge-ha", Plan: "1c-2g", HighAvailability: true},
		}
		Expect(k8sClient.Create(ctx, db)).To(Succeed())
		run := func() (ctrl.Result, error) {
			return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		}
		reconcileToFixedPoint(run)
		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(cnpgClusterGVK)
		Expect(k8sClient.Get(ctx, nn, cluster)).To(Succeed())
		instances, _, _ := unstructured.NestedInt64(cluster.Object, "spec", "instances")
		Expect(instances).To(BeNumerically(">=", 2))
		// Primary and standby must never share a node (w2/m171): CNPG's default
		// "preferred" anti-affinity would let the scheduler co-locate them.
		antiAffinity, _, _ := unstructured.NestedString(cluster.Object, "spec", "affinity", "podAntiAffinityType")
		Expect(antiAffinity).To(Equal("required"))
		_, found, err := unstructured.NestedFieldNoCopy(cluster.Object, "spec", "enablePDB")
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeFalse(), "an HA Cluster must leave enablePDB to CNPG's default so a standby survives a drain")
		// The live webhook default (true) must be preserved, not fought.
		Expect(unstructured.SetNestedField(cluster.Object, true, "spec", "enablePDB")).To(Succeed())
		Expect(k8sClient.Update(ctx, cluster)).To(Succeed())
		rec.reset()
		_, err = run()
		Expect(err).NotTo(HaveOccurred())
		Expect(rec.sorted()).To(BeEmpty(), "webhook-defaulted enablePDB on an HA Cluster must cause zero update requests")
		Expect(k8sClient.Get(ctx, nn, db)).To(Succeed())
		deleteOwner(ctx, db, run)
	})

	// Anti-tautology: the invariant above is only worth its green if it goes red
	// on the regression it exists to prevent. Re-run the reconciler's own
	// Deployment CreateOrUpdate with the pre-w7/m84 projection — the same mutate,
	// minus the server defaults — and prove the recorder sees the PUT.
	It("turns red when a projection stops writing the server defaults", func() {
		const name = "converge-regression"
		rec := &writeRecorder{Client: k8sClient}
		r := &AppReconciler{Client: rec, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes}
		nn := types.NamespacedName{Name: name, Namespace: namespace}
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec: appv1alpha1.AppSpec{
				Image: "ghcr.io/example/regress:v1", Port: 3000, HealthCheckPath: "/healthz",
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		run := func() (ctrl.Result, error) {
			return r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		}
		reconcileToFixedPoint(run)
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())

		webConcurrency, err := r.webConcurrency(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		params := deploymentParams{image: app.Spec.Image, port: 3000, replicas: 1, webConcurrency: webConcurrency}

		// The control: the shipped projection, through the very call the
		// reconciler makes. OperationResultNone in so many words.
		dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
		op, err := controllerutil.CreateOrUpdate(ctx, rec, dep, func() error {
			applyDeploymentSpec(dep, app, params)
			return controllerutil.SetControllerReference(app, dep, r.Scheme)
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(op).To(Equal(controllerutil.OperationResultNone))

		for _, tc := range []struct {
			field   string
			regress func(*corev1.PodSpec)
		}{
			{"pod terminationGracePeriodSeconds", func(s *corev1.PodSpec) {
				// The 60 s drain would make a nil grace period invalid (Kubernetes
				// defaults it to 30), so the regression drops the drain with it.
				s.TerminationGracePeriodSeconds = nil
				s.Containers[0].Lifecycle = nil
			}},
			{"container terminationMessagePath/Policy", func(s *corev1.PodSpec) {
				s.Containers[0].TerminationMessagePath = ""
				s.Containers[0].TerminationMessagePolicy = ""
			}},
			{"container port protocol", func(s *corev1.PodSpec) {
				s.Containers[0].Ports[0].Protocol = ""
			}},
			{"probe successThreshold", func(s *corev1.PodSpec) {
				s.Containers[0].ReadinessProbe.SuccessThreshold = 0
			}},
			{"readiness periodSeconds/failureThreshold", func(s *corev1.PodSpec) {
				s.Containers[0].ReadinessProbe.PeriodSeconds = 0
				s.Containers[0].ReadinessProbe.FailureThreshold = 0
			}},
			{"httpGet scheme", func(s *corev1.PodSpec) {
				s.Containers[0].ReadinessProbe.HTTPGet.Scheme = ""
			}},
		} {
			rec.reset()
			regressed := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
			_, err := controllerutil.CreateOrUpdate(ctx, rec, regressed, func() error {
				applyDeploymentSpec(regressed, app, params)
				tc.regress(&regressed.Spec.Template.Spec)
				return controllerutil.SetControllerReference(app, regressed, r.Scheme)
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(rec.sorted()).To(ContainElement("update Deployment/"+name),
				"dropping the %s default must make CreateOrUpdate PUT again — otherwise the invariant proves nothing", tc.field)
		}

		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		deleteOwner(ctx, app, run)
	})
})
