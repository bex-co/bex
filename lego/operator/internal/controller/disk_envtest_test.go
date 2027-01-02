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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/operator/internal/disksnapshot"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The CRD's own rules are the first and only line of defence for the disk
// trade-offs: bex-api mirrors them as 400s, but a direct CR write (a Blueprint
// apply, kubectl, a future controller) reaches the API server without passing
// through bex-api at all.
var _ = Describe("Persistent disk admission", func() {
	newDiskApp := func(name string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec: appv1alpha1.AppSpec{
				Image: "nginx:1",
				Tier:  "starter",
				Disk:  &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10},
			},
		}
	}

	It("accepts a disk on an eligible paid single-instance service and defaults its size", func() {
		app := newDiskApp("disk-ok")
		app.Spec.Disk.SizeGB = 0 // omitted by the client
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		stored := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(app), stored)).To(Succeed())
		Expect(stored.Spec.Disk.SizeGB).To(BeEquivalentTo(10), "Render's Blueprint default is 10GB")
	})

	DescribeTable("refuses a disk the platform cannot honestly serve",
		func(mutate func(*appv1alpha1.App), wantMessage string) {
			app := newDiskApp("disk-reject")
			mutate(app)
			err := k8sClient.Create(ctx, app)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring(wantMessage))
		},
		Entry("on a cron job", func(a *appv1alpha1.App) {
			a.Spec.Type = appv1alpha1.TypeCronJob
			a.Spec.Schedule = "0 * * * *"
		}, "spec.disk is supported only on"),
		Entry("on a static site", func(a *appv1alpha1.App) {
			a.Spec.Type = appv1alpha1.TypeStaticSite
		}, "spec.disk is supported only on"),
		Entry("on the free tier", func(a *appv1alpha1.App) {
			a.Spec.Tier = tierFree
		}, "spec.disk requires a paid tier"),
		Entry("with more than one instance", func(a *appv1alpha1.App) {
			a.Spec.Replicas = 2
		}, "cannot run more than one instance"),
		Entry("with autoscaling enabled", func(a *appv1alpha1.App) {
			a.Spec.Autoscaling = &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 3, TargetCPUPercent: new(int32(70)),
			}
		}, "cannot use autoscaling"),
		Entry("mounted at a relative path", func(a *appv1alpha1.App) {
			a.Spec.Disk.MountPath = "data"
		}, "must be an absolute path"),
		Entry("mounted at the root directory", func(a *appv1alpha1.App) {
			a.Spec.Disk.MountPath = "/"
		}, "must not be the root directory"),
		Entry("mounted over the build output", func(a *appv1alpha1.App) {
			a.Spec.Disk.MountPath = "/opt/render/project/src"
		}, "reserved platform path"),
		Entry("mounted over the projected secrets", func(a *appv1alpha1.App) {
			a.Spec.Disk.MountPath = "/etc/secrets"
		}, "reserved platform path"),
		Entry("mounted over the health-probe helper", func(a *appv1alpha1.App) {
			a.Spec.Disk.MountPath = "/bex-health"
		}, "reserved platform path"),
		Entry("mounted with duplicate slashes", func(a *appv1alpha1.App) {
			a.Spec.Disk.MountPath = "/etc//secrets"
		}, "canonical path"),
		Entry("mounted with dot segments", func(a *appv1alpha1.App) {
			a.Spec.Disk.MountPath = "/etc/./secrets"
		}, "canonical path"),
		Entry("mounted with parent traversal to reserved path", func(a *appv1alpha1.App) {
			a.Spec.Disk.MountPath = "/data/../etc/secrets"
		}, "canonical path"),
		Entry("mounted with parent traversal to root", func(a *appv1alpha1.App) {
			a.Spec.Disk.MountPath = "/bex-health/.."
		}, "canonical path"),
		Entry("mounted with trailing dot segment over reserved path", func(a *appv1alpha1.App) {
			a.Spec.Disk.MountPath = "/bex-health/."
		}, "canonical path"),
		Entry("mounted with a colon", func(a *appv1alpha1.App) {
			a.Spec.Disk.MountPath = "/data:bad"
		}, "must not contain ':' or control characters"),
		Entry("mounted with a control character", func(a *appv1alpha1.App) {
			a.Spec.Disk.MountPath = "/data\nfoo"
		}, "must not contain ':' or control characters"),
		Entry("named with a control character", func(a *appv1alpha1.App) {
			a.Spec.Disk.Name = "data\nbad"
		}, "disk.name must not contain control characters"),
		Entry("larger than a Hetzner volume can be", func(a *appv1alpha1.App) {
			a.Spec.Disk.SizeGB = 20000
		}, "should be less than or equal to 10000"),
	)

	It("allows a subdirectory of a reserved path", func() {
		app := newDiskApp("disk-subdir")
		app.Spec.Disk.MountPath = "/opt/render/project/src/uploads"
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		Expect(k8sClient.Delete(ctx, app)).To(Succeed())
	})

	It("allows a subdirectory of /etc/secrets", func() {
		app := newDiskApp("disk-secrets-subdir")
		app.Spec.Disk.MountPath = "/etc/secrets/sub"
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		Expect(k8sClient.Delete(ctx, app)).To(Succeed())
	})

	It("allows a subdirectory of the health-probe mount", func() {
		app := newDiskApp("disk-health-subdir")
		app.Spec.Disk.MountPath = "/bex-health/data"
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		Expect(k8sClient.Delete(ctx, app)).To(Succeed())
	})

	It("lets a disk grow but never shrink", func() {
		app := newDiskApp("disk-resize")
		app.Spec.Disk.SizeGB = 20
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		app.Spec.Disk.SizeGB = 50
		Expect(k8sClient.Update(ctx, app)).To(Succeed())

		app.Spec.Disk.SizeGB = 20
		err := k8sClient.Update(ctx, app)
		Expect(err).To(HaveOccurred(), "shrinking would destroy the filesystem under a running service")
		Expect(err.Error()).To(ContainSubstring("can only grow"))
	})
})

var _ = Describe("Persistent disk reconcile", func() {
	var reconciler *AppReconciler

	BeforeEach(func() {
		reconciler = &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
	})

	newApp := func(name string) *appv1alpha1.App {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec: appv1alpha1.AppSpec{
				Image: "nginx:1", Tier: "starter",
				Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		return app
	}

	getPVC := func(app *appv1alpha1.App) (*corev1.PersistentVolumeClaim, error) {
		pvc := &corev1.PersistentVolumeClaim{}
		key := client.ObjectKey{Namespace: app.Namespace, Name: diskPVCName(app.Name)}
		return pvc, k8sClient.Get(ctx, key, pvc)
	}

	It("provisions a claim and a passphrase the App owns", func() {
		app := newApp("disk-provision")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())

		pvc, err := getPVC(app)
		Expect(err).NotTo(HaveOccurred())
		Expect(pvc.Spec.AccessModes).To(Equal([]corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}))
		Expect(pvc.Spec.Resources.Requests.Storage().String()).To(Equal("10Gi"))
		Expect(metav1.GetControllerOf(pvc)).NotTo(BeNil(), "the claim must be garbage-collected with its App")
		Expect(metav1.GetControllerOf(pvc).Name).To(Equal(app.Name))

		secret := &corev1.Secret{}
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: diskLUKSSecretName(app.Name)}, secret)).To(Succeed())
		Expect(secret.Data).To(HaveKey(luksPassphraseKey))
		Expect(metav1.GetControllerOf(secret)).NotTo(BeNil())

		Expect(app.Status.Disk).NotTo(BeNil())
		Expect(app.Status.Disk.AllocatedSizeGB).To(BeEquivalentTo(10))
	})

	// Rewriting the passphrase would lock the tenant out of their own volume,
	// so the mint has to be strictly once-only across every later pass.
	It("never rewrites an existing passphrase", func() {
		app := newApp("disk-passphrase")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
		secret := &corev1.Secret{}
		key := client.ObjectKey{Namespace: app.Namespace, Name: diskLUKSSecretName(app.Name)}
		Expect(k8sClient.Get(ctx, key, secret)).To(Succeed())
		first := string(secret.Data[luksPassphraseKey])

		for range 3 {
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
		}
		Expect(k8sClient.Get(ctx, key, secret)).To(Succeed())
		Expect(string(secret.Data[luksPassphraseKey])).To(Equal(first))
	})

	It("keeps the volume while the App is suspended", func() {
		app := newApp("disk-suspend")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())

		app.Spec.Suspended = true
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())

		_, err := getPVC(app)
		Expect(err).NotTo(HaveOccurred(), "suspend parks a service; it does not discard its data")
	})

	It("removes the volume and passphrase when the disk is detached", func() {
		app := newApp("disk-detach")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())

		app.Spec.Disk = nil
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())

		// Gone, or at least on its way out: envtest runs the API server's
		// StorageObjectInUseProtection admission plugin, which stamps every PVC
		// with a pvc-protection finalizer, but not the controller-manager that
		// would clear it — so a deleted claim lingers here in Terminating.
		// What the operator controls, and what must hold, is that the delete
		// was issued; otherwise a detached disk keeps billing.
		pvc, err := getPVC(app)
		if err == nil {
			Expect(pvc.DeletionTimestamp).NotTo(BeNil(), "detaching a disk must not orphan a billable volume")
		} else {
			Expect(apierrors.IsNotFound(err)).To(BeTrue())
		}
		secret := &corev1.Secret{}
		err = k8sClient.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: diskLUKSSecretName(app.Name)}, secret)
		if err == nil {
			Expect(secret.DeletionTimestamp).NotTo(BeNil())
		} else {
			Expect(apierrors.IsNotFound(err)).To(BeTrue())
		}
		Expect(app.Annotations).NotTo(HaveKey(annotDiskProvisioned))
		Expect(app.Status.Disk).To(BeNil())
		Expect(meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)).To(BeNil())
	})

	It("costs a stateless App nothing", func() {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "disk-none", Namespace: "default"},
			Spec:       appv1alpha1.AppSpec{Image: "nginx:1"},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
		Expect(app.Status.Disk).To(BeNil())
		Expect(app.Status.Conditions).To(BeEmpty())
	})

	Context("when the class supports expansion", func() {
		const className = "disk-expandable"

		BeforeEach(func() {
			sc := &storagev1.StorageClass{
				ObjectMeta:           metav1.ObjectMeta{Name: className},
				Provisioner:          "example.com/mock",
				AllowVolumeExpansion: new(true),
			}
			if err := k8sClient.Create(ctx, sc); err != nil {
				Expect(apierrors.IsAlreadyExists(err)).To(BeTrue())
			}
			reconciler.DiskStorageClass = className
		})

		bind := func(app *appv1alpha1.App, capacity string) {
			pvc, err := getPVC(app)
			Expect(err).NotTo(HaveOccurred())
			pvc.Status.Phase = corev1.ClaimBound
			pvc.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(capacity)}
			Expect(k8sClient.Status().Update(ctx, pvc)).To(Succeed())
		}

		// w8/215: Hetzner's smallest volume is 10 GB, so a 1 GB claim binds a
		// 10 GiB volume. The allocation stays the requested size (the physical
		// floor never becomes the disk's size), a grow the volume already holds
		// is ready at once, and only a request past the volume expands it.
		It("records a small disk at its requested size on a larger provider volume", func() {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "disk-small", Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Image: "nginx:1", Tier: "starter",
					Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 1},
				},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
			bind(app, "10Gi")
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())

			pvc, err := getPVC(app)
			Expect(err).NotTo(HaveOccurred())
			Expect(pvc.Spec.Resources.Requests.Storage().String()).To(Equal("1Gi"))
			Expect(app.Status.Disk.AllocatedSizeGB).To(BeEquivalentTo(1))
			Expect(app.Status.Disk.CapacityGB).To(BeEquivalentTo(10))
			condition := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
			Expect(condition.Status).To(Equal(metav1.ConditionTrue))
			Expect(condition.Message).To(HavePrefix("1GB disk mounted"))

			// 1 → 5: inside the 10 GB volume, so nothing is pending.
			app.Spec.Disk.SizeGB = 5
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
			pvc, err = getPVC(app)
			Expect(err).NotTo(HaveOccurred())
			Expect(pvc.Spec.Resources.Requests.Storage().String()).To(Equal("5Gi"))
			Expect(app.Status.Disk.AllocatedSizeGB).To(BeEquivalentTo(5))
			condition = meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
			Expect(condition.Status).To(Equal(metav1.ConditionTrue))

			// 5 → 20: past the volume, so the claim grows and the filesystem
			// catches up online.
			app.Spec.Disk.SizeGB = 20
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
			pvc, err = getPVC(app)
			Expect(err).NotTo(HaveOccurred())
			Expect(pvc.Spec.Resources.Requests.Storage().String()).To(Equal("20Gi"))
			condition = meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
			Expect(condition.Reason).To(Equal("DiskResizePending"))
		})

		It("grows the claim and reports the filesystem catching up", func() {
			app := newApp("disk-grow")
			defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
			bind(app, "10Gi")

			app.Spec.Disk.SizeGB = 25
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())

			pvc, err := getPVC(app)
			Expect(err).NotTo(HaveOccurred())
			Expect(pvc.Spec.Resources.Requests.Storage().String()).To(Equal("25Gi"))
			Expect(app.Status.Disk.AllocatedSizeGB).To(BeEquivalentTo(25))

			// The volume is 25GB but the filesystem still reports 10GB: the
			// honest state while a grow finishes, not a healthy disk. It grows
			// online, so nothing promises a restart (w6/m557).
			condition := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
			Expect(condition).NotTo(BeNil())
			Expect(condition.Reason).To(Equal("DiskResizePending"))
			Expect(condition.Status).To(Equal(metav1.ConditionFalse))
			Expect(condition.Message).To(Equal("growing the disk online to 25GB; the filesystem reports 10GB so far"))
		})

		// w6/157: after the volume grew, the claim sat in NodeResizePending until
		// the kubelet's next sync of the pod, up to a minute. One pod update
		// starts that sync, so the operator stamps each running instance once
		// per size (w6/m557).
		It("asks the node to grow the filesystem once per size, through the running instance only", func() {
			app := newApp("disk-nudge")
			defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
			bind(app, "10Gi")

			rs := metav1.OwnerReference{APIVersion: "apps/v1", Kind: kindReplicaSet, Name: app.Name + "-abc", UID: "rs-uid", Controller: new(true)}
			pod := func(name string, owner *metav1.OwnerReference, claim string, phase corev1.PodPhase) *corev1.Pod {
				p := &corev1.Pod{
					ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace, Labels: map[string]string{labelApp: app.Name}},
					Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Image: "nginx:1"}}},
				}
				if owner != nil {
					p.OwnerReferences = []metav1.OwnerReference{*owner}
				}
				if claim != "" {
					p.Spec.Volumes = []corev1.Volume{{Name: diskVolumeName, VolumeSource: corev1.VolumeSource{
						PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: claim}}}}
				}
				Expect(k8sClient.Create(ctx, p)).To(Succeed())
				DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, p))).To(Succeed()) })
				p.Status.Phase = phase
				Expect(k8sClient.Status().Update(ctx, p)).To(Succeed())
				return p
			}
			serving := pod(app.Name+"-abc-1", &rs, diskPVCName(app.Name), corev1.PodRunning)
			starting := pod(app.Name+"-abc-2", &rs, diskPVCName(app.Name), corev1.PodPending)
			job := &metav1.OwnerReference{APIVersion: "batch/v1", Kind: "Job", Name: "dskbak-" + app.Name, UID: "job-uid", Controller: new(true)}
			backup := pod("dskbak-"+app.Name+"-1", job, diskPVCName(app.Name), corev1.PodRunning)
			unmounted := pod(app.Name+"-abc-3", &rs, "", corev1.PodRunning)
			annotation := func(p *corev1.Pod) (string, string) {
				got := &corev1.Pod{}
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(p), got)).To(Succeed())
				return got.Annotations[annotDiskResizeRequested], got.ResourceVersion
			}

			app.Spec.Disk.SizeGB = 11
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
			value, _ := annotation(serving)
			Expect(value).To(BeEmpty(), "the volume itself has not grown yet, so the node has nothing to do")

			// The controller step is done: the volume holds 11GB, the node owes
			// the filesystem.
			waitForNode := func(allocated string) {
				pvc, err := getPVC(app)
				Expect(err).NotTo(HaveOccurred())
				pvc.Status.AllocatedResources = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(allocated)}
				pvc.Status.AllocatedResourceStatuses = map[corev1.ResourceName]corev1.ClaimResourceStatus{
					corev1.ResourceStorage: corev1.PersistentVolumeClaimNodeResizePending}
				Expect(k8sClient.Status().Update(ctx, pvc)).To(Succeed())
			}
			waitForNode("11Gi")
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
			value, version := annotation(serving)
			Expect(value).To(Equal("11"))
			for _, other := range []*corev1.Pod{starting, backup, unmounted} {
				value, _ := annotation(other)
				Expect(value).To(BeEmpty(), other.Name)
			}
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
			_, again := annotation(serving)
			Expect(again).To(Equal(version), "a second pass must not patch the pod again")

			// A grow asked for while the node still owes 11GB: the stamp follows
			// the volume, so 12GB is handed over only once the volume holds it.
			app.Spec.Disk.SizeGB = 12
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
			value, _ = annotation(serving)
			Expect(value).To(Equal("11"))
			waitForNode("12Gi")
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
			value, _ = annotation(serving)
			Expect(value).To(Equal("12"))

			condition := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
			Expect(condition.Reason).To(Equal("DiskResizePending"))
			Expect(condition.Message).NotTo(ContainSubstring("restart"))
		})

		// The restart stays the fallback, and the only time it is mentioned:
		// a node that reports it could not grow the mounted filesystem.
		It("leaves the grow to a restart only when the node reports it failed", func() {
			app := newApp("disk-node-failed")
			defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
			bind(app, "10Gi")
			app.Spec.Disk.SizeGB = 11
			Expect(k8sClient.Update(ctx, app)).To(Succeed())
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())

			for name, fail := range map[string]func(*corev1.PersistentVolumeClaim){
				"NodeResizeError condition": func(pvc *corev1.PersistentVolumeClaim) {
					pvc.Status.AllocatedResourceStatuses = nil
					pvc.Status.Conditions = []corev1.PersistentVolumeClaimCondition{{
						Type: corev1.PersistentVolumeClaimNodeResizeError, Status: corev1.ConditionTrue}}
				},
				"NodeResizeInfeasible status": func(pvc *corev1.PersistentVolumeClaim) {
					pvc.Status.Conditions = nil
					pvc.Status.AllocatedResourceStatuses = map[corev1.ResourceName]corev1.ClaimResourceStatus{
						corev1.ResourceStorage: corev1.PersistentVolumeClaimNodeResizeInfeasible}
				},
			} {
				pvc, err := getPVC(app)
				Expect(err).NotTo(HaveOccurred())
				fail(pvc)
				Expect(k8sClient.Status().Update(ctx, pvc)).To(Succeed())
				Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
				condition := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
				Expect(condition.Reason).To(Equal("DiskResizePending"), name)
				Expect(condition.Message).To(Equal("the node could not grow the filesystem online past 10GB; it reaches 11GB on the next restart"), name)
			}
		})

		It("reports a ready disk once the filesystem has caught up", func() {
			app := newApp("disk-ready")
			defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())
			bind(app, "10Gi")

			Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())

			condition := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
			Expect(condition).NotTo(BeNil())
			Expect(condition.Status).To(Equal(metav1.ConditionTrue))
			Expect(app.Status.Disk.CapacityGB).To(BeEquivalentTo(10))
		})
	})

	It("explains itself instead of failing when the class cannot expand", func() {
		const className = "disk-fixed"
		sc := &storagev1.StorageClass{
			ObjectMeta:           metav1.ObjectMeta{Name: className},
			Provisioner:          "example.com/mock",
			AllowVolumeExpansion: new(false),
		}
		if err := k8sClient.Create(ctx, sc); err != nil {
			Expect(apierrors.IsAlreadyExists(err)).To(BeTrue())
		}
		reconciler.DiskStorageClass = className

		app := newApp("disk-fixed-class")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())

		pvc, err := getPVC(app)
		Expect(err).NotTo(HaveOccurred())
		pvc.Status.Phase = corev1.ClaimBound
		pvc.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("10Gi")}
		Expect(k8sClient.Status().Update(ctx, pvc)).To(Succeed())

		app.Spec.Disk.SizeGB = 25
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		// A local-path style class is a configuration limit, not a fault: the
		// running service keeps its volume and the reconcile stays green.
		Expect(reconciler.reconcileDisk(ctx, app)).To(Succeed())

		condition := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Reason).To(Equal("StorageClassNotExpandable"))
		pvc, err = getPVC(app)
		Expect(err).NotTo(HaveOccurred())
		Expect(pvc.Spec.Resources.Requests.Storage().String()).To(Equal("10Gi"))
	})
})

var _ = Describe("Persistent disk snapshots", func() {
	store := DiskSnapshotStore{
		Endpoint: "https://s3.example.invalid", Bucket: "bex-disk-snapshots",
		Prefix: "disks", S3Secret: "bex-disk-snapshot-s3",
		AgePublicKey: "age1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqsxfa9d",
		AgeSecret:    "bex-disk-snapshot-age",
	}

	newSnapshotApp := func(name string) (*AppReconciler, *appv1alpha1.App) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: "default",
				Labels:      map[string]string{"app.bex.co/workspace": "tea-snap"},
				Annotations: map[string]string{annotDiskProvisioned: diskProvisionedMarker},
			},
			Spec: appv1alpha1.AppSpec{
				Image: "nginx:1", Tier: "starter",
				Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		return &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			DiskSnapshots: store, BackupHelperImage: "ghcr.io/bex-co/bex:test",
		}, app
	}

	getCronJob := func(app *appv1alpha1.App) (*batchv1.CronJob, error) {
		cron := &batchv1.CronJob{}
		key := client.ObjectKey{Namespace: app.Namespace, Name: diskBackupName(app.Name)}
		return cron, k8sClient.Get(ctx, key, cron)
	}

	It("schedules a nightly encrypted snapshot of the volume", func() {
		reconciler, app := newSnapshotApp("snap-schedule")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		Expect(reconciler.reconcileDiskBackup(ctx, app)).To(Succeed())

		cron, err := getCronJob(app)
		Expect(err).NotTo(HaveOccurred())
		Expect(cron.Spec.Schedule).To(MatchRegexp(`^\d+ 2 \* \* \*$`), "nightly, in the disk window")
		Expect(cron.Spec.ConcurrencyPolicy).To(Equal(batchv1.ForbidConcurrent))
		Expect(metav1.GetControllerOf(cron)).NotTo(BeNil(), "the schedule must die with its App")

		pod := cron.Spec.JobTemplate.Spec.Template.Spec
		Expect(pod.Containers).To(HaveLen(1))
		container := pod.Containers[0]
		Expect(container.Command).To(Equal([]string{"/disk-snapshot"}))
		Expect(container.Args).To(Equal([]string{"backup"}))

		// The CONTAINER's bind is read-only — a backup must not be able to
		// modify the data it is copying — but the claim SOURCE must not be:
		// a read-only source makes the CSI node-publish ro, and on the LUKS
		// class that direct ro mapper mount is refused (EBUSY) while the
		// service's own pod holds the device rw, so a running app could never
		// be backed up (w2/m86 prod drill).
		Expect(container.VolumeMounts).To(HaveLen(1))
		Expect(container.VolumeMounts[0].ReadOnly).To(BeTrue())
		Expect(pod.Volumes[0].PersistentVolumeClaim.ClaimName).To(Equal(diskPVCName(app.Name)))
		Expect(pod.Volumes[0].PersistentVolumeClaim.ReadOnly).To(BeFalse(),
			"a ro claim source cannot node-publish beside the app's rw LUKS mount")

		// Root + DAC bypass, or the backup cannot read a real ext4 volume
		// (root-owned lost+found, arbitrary tenant uids) — the operator image
		// itself is USER 65532.
		Expect(container.SecurityContext.RunAsUser).To(HaveValue(BeEquivalentTo(0)))
		Expect(container.SecurityContext.Capabilities.Add).To(ConsistOf(
			corev1.Capability("DAC_OVERRIDE"), corev1.Capability("CHOWN"), corev1.Capability("FOWNER")))

		// Encryption is not optional: the recipient must reach the Job, and the
		// DECRYPT half must not.
		env := map[string]string{}
		for _, e := range container.Env {
			env[e.Name] = e.Value
		}
		Expect(env).To(HaveKeyWithValue("AGE_PUBLIC_KEY", store.AgePublicKey))
		Expect(env).NotTo(HaveKey("AGE_PRIVATE_KEY"))
		Expect(env).To(HaveKeyWithValue("BEX_DISK_WORKSPACE", "tea-snap"))
		Expect(env).To(HaveKeyWithValue("BEX_DISK_SNAPSHOT_RETAIN", "7"), "Render keeps at least seven days")

		// The ReadWriteOnce volume can only be co-mounted on the node that has
		// it attached, so a running service's snapshot pod must sit there.
		Expect(pod.Affinity).NotTo(BeNil())
		Expect(pod.Affinity.PodAffinity.RequiredDuringSchedulingIgnoredDuringExecution).To(HaveLen(1))
	})

	It("schedules backup CronJob and restore Job on Status.ServedTier serving pool across save-only plan changes", func() {
		reconciler, app := newSnapshotApp("snap-save-only-pool")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		bucket := newSnapshotBucket(GinkgoTB())
		reconciler.DiskSnapshots = bucket.store()
		reconciler.DiskSnapshots.S3Secret, reconciler.DiskSnapshots.AgeSecret = app.Name+"-s3", app.Name+"-age"
		reconciler.DiskSnapshots.AgeNamespace = app.Namespace
		bucket.installFor(GinkgoTB(), k8sClient, reconciler.DiskSnapshots, app.Namespace)

		// Running on pro-plus (xl pool) with a save-only Spec.Tier change to pro (default pool).
		app.Spec.Tier = "pro"
		app.Labels = nil // a restore is of an App whose workspace is its namespace
		app.Spec.Disk.RestoreSnapshot = bucket.put(GinkgoTB(), app.Namespace, app.Name)
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		app.Status.ServedTier = "pro-plus"
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())

		Expect(reconciler.reconcileDiskBackup(ctx, app)).To(Succeed())
		cron, err := getCronJob(app)
		Expect(err).NotTo(HaveOccurred())
		wantTol := []corev1.Toleration{{
			Key:      execution.ServingPoolKey,
			Operator: corev1.TolerationOpEqual,
			Value:    tiers.Compute.ServingPool("pro-plus"),
			Effect:   corev1.TaintEffectNoSchedule,
		}}
		Expect(cron.Spec.JobTemplate.Spec.Template.Spec.Tolerations).To(Equal(wantTol))

		restoring, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(restoring).To(BeTrue())
		job := &batchv1.Job{}
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: diskRestoreName(app.Name)}, job)).To(Succeed())
		Expect(job.Spec.Template.Spec.Tolerations).To(Equal(wantTol))
	})

	It("takes no snapshot at all when the store is not configured", func() {
		_, app := newSnapshotApp("snap-unconfigured")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		bare := &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}

		Expect(bare.reconcileDiskBackup(ctx, app)).To(Succeed())

		_, err := getCronJob(app)
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "a half-configured store must not produce a Job")
	})

	// An unencrypted snapshot in a third-party bucket is worse than none, and
	// indistinguishable from a good one once written.
	It("refuses to take snapshots without a recipient key", func() {
		noKey := store
		noKey.AgePublicKey = ""
		Expect(noKey.configured()).To(BeFalse())
		Expect(store.configured()).To(BeTrue())
		// Restore additionally needs the decrypt half.
		noIdentity := store
		noIdentity.AgeSecret = ""
		Expect(noIdentity.restorable()).To(BeFalse())
		Expect(store.restorable()).To(BeTrue())
	})

	It("removes the schedule when the disk is detached", func() {
		reconciler, app := newSnapshotApp("snap-detach")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		Expect(reconciler.reconcileDiskBackup(ctx, app)).To(Succeed())
		Expect(getCronJob(app)).Error().NotTo(HaveOccurred())

		app.Spec.Disk = nil
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		Expect(reconciler.reconcileDiskBackup(ctx, app)).To(Succeed())

		cron, err := getCronJob(app)
		if err == nil {
			Expect(cron.DeletionTimestamp).NotTo(BeNil())
		} else {
			Expect(apierrors.IsNotFound(err)).To(BeTrue())
		}
	})

	// A deleted disk's snapshots are a full copy of tenant data in a bucket;
	// leaving them behind keeps billing storage and keeps the data reachable.
	It("purges the snapshots when the disk is deleted", func() {
		reconciler, app := newSnapshotApp("snap-purge")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		app.Labels[labelWorkspace] = app.Namespace
		Expect(k8sClient.Update(ctx, app)).To(Succeed())

		Expect(k8sClient.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
			Name: store.S3Secret, Namespace: app.Namespace,
		}, Data: map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("test"), "AWS_SECRET_ACCESS_KEY": []byte("test-secret")}})).To(Succeed())
		defer func() {
			Expect(k8sClient.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: store.S3Secret, Namespace: app.Namespace}})).To(Succeed())
		}()
		done, err := reconciler.reconcileDiskSnapshotCleanup(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(done).To(BeFalse())

		job := &batchv1.Job{}
		key := client.ObjectKey{Namespace: app.Namespace, Name: diskPurgeName(app)}
		Expect(k8sClient.Get(ctx, key, job)).To(Succeed())
		Expect(job.Spec.Template.Spec.Containers[0].Args).To(Equal([]string{"purge"}))
		// Purge touches only the object store, so it must not mount the volume.
		Expect(job.Spec.Template.Spec.Volumes).To(BeEmpty())
	})

	It("gives each disk its own snapshot prefix", func() {
		a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
			Name: "one", Namespace: "default", Labels: map[string]string{"app.bex.co/workspace": "tea-a"}}}
		b := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
			Name: "two", Namespace: "default", Labels: map[string]string{"app.bex.co/workspace": "tea-a"}}}
		Expect(disksnapshot.DiskPrefix(diskSnapshotWorkspace(a), a.Name)).NotTo(Equal(disksnapshot.DiskPrefix(diskSnapshotWorkspace(b), b.Name)))
		// Falls back to the namespace, which is still a per-tenant scope.
		c := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "one", Namespace: "tea-b"}}
		Expect(disksnapshot.DiskPrefix(diskSnapshotWorkspace(c), c.Name)).To(HavePrefix("tea-b/"))
	})
})

// The restore sequence is forced by the volume: a ReadWriteOnce disk cannot be
// rewritten under a running service, and a half-restored filesystem must never
// be served. These pin that order, and pin that a failure leaves the service
// DOWN with the request still pending rather than serving partial data.
var _ = Describe("Persistent disk restore", func() {
	// The snapshot the App of newRestoreApp asks for, and the bucket it is in.
	var (
		snapshot string
		bucket   *snapshotBucket
		store    DiskSnapshotStore
	)

	newRestoreApp := func(name string) (*AppReconciler, *appv1alpha1.App) {
		bucket = newSnapshotBucket(GinkgoTB())
		snapshot = bucket.put(GinkgoTB(), "default", name)
		store = bucket.store()
		store.S3Secret, store.AgeSecret, store.AgeNamespace = name+"-s3", name+"-age", "default"
		bucket.installFor(GinkgoTB(), k8sClient, store, "default")
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec: appv1alpha1.AppSpec{
				Image: "nginx:1", Tier: "starter",
				Disk: &appv1alpha1.DiskSpec{
					Name: "data", MountPath: "/var/data", SizeGB: 10, RestoreSnapshot: snapshot,
				},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		return &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			DiskSnapshots: store, BackupHelperImage: "ghcr.io/bex-co/bex:test",
		}, app
	}

	getRestoreJob := func(app *appv1alpha1.App) (*batchv1.Job, error) {
		job := &batchv1.Job{}
		key := client.ObjectKey{Namespace: app.Namespace, Name: diskRestoreName(app.Name)}
		return job, k8sClient.Get(ctx, key, job)
	}

	It("stops the service, then restores the freed volume", func() {
		reconciler, app := newRestoreApp("restore-flow")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		restoring, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(restoring).To(BeTrue(), "the rest of the reconcile must not run during a restore")

		job, err := getRestoreJob(app)
		Expect(err).NotTo(HaveOccurred())
		container := job.Spec.Template.Spec.Containers[0]
		Expect(container.Args).To(Equal([]string{"restore"}))

		env := map[string]string{}
		for _, e := range container.Env {
			env[e.Name] = e.Value
		}
		Expect(env).To(HaveKeyWithValue("BEX_DISK_SNAPSHOT_KEY", snapshot))

		// The snapshot's own key reaches the Job by reference, never as a value on
		// the pod spec, from a Secret that goes when the Job does. The private key
		// does not reach it at all.
		var fileKey *corev1.EnvVarSource
		for _, e := range container.Env {
			Expect(e.Name).NotTo(Equal("AGE_PRIVATE_KEY"))
			if e.Name == "AGE_FILE_KEY" {
				fileKey = e.ValueFrom
			}
		}
		Expect(fileKey).NotTo(BeNil(), "restore needs the snapshot's key")
		Expect(jobReadsSecret(job, store.AgeSecret)).To(BeFalse())
		held := &corev1.Secret{}
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: fileKey.SecretKeyRef.Name}, held)).To(Succeed())
		Expect(metav1.IsControlledBy(held, job)).To(BeTrue())
		Expect(held.Labels).To(HaveKeyWithValue(appv1alpha1.LabelProtectedFromTenantMount, appv1alpha1.ProtectedFromTenantMount))
		Expect(string(held.Data[fileKey.SecretKeyRef.Key])).To(Equal(bucket.fileKey(GinkgoTB(), snapshot)))

		// The volume is mounted WRITABLE here — unlike a backup, this rewrites it.
		Expect(container.VolumeMounts).To(HaveLen(1))
		Expect(container.VolumeMounts[0].ReadOnly).To(BeFalse())
		// Root + CHOWN/FOWNER/DAC_OVERRIDE: the wipe removes root-owned
		// entries and the extract re-creates archived ownership — impossible
		// at the image's own uid 65532 (w2/m86 drill).
		Expect(container.SecurityContext.RunAsUser).To(HaveValue(BeEquivalentTo(0)))
		Expect(container.SecurityContext.Capabilities.Add).To(ConsistOf(
			corev1.Capability("DAC_OVERRIDE"), corev1.Capability("CHOWN"), corev1.Capability("FOWNER")))
		// One attempt: re-running a destructive restore automatically would
		// repeat the wipe.
		Expect(*job.Spec.BackoffLimit).To(BeEquivalentTo(0))
	})

	It("keeps the service down and the request pending when a restore fails", func() {
		reconciler, app := newRestoreApp("restore-failed")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		_, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())

		job, err := getRestoreJob(app)
		Expect(err).NotTo(HaveOccurred())
		job.Status.Failed = 1
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())

		restoring, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(restoring).To(BeTrue(), "a failed restore must not bring the service back on partial data")
		Expect(app.Annotations).NotTo(HaveKey(annotDiskRestored), "the request must stay pending")

		condition := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Reason).To(Equal("DiskRestoreFailed"))
	})

	It("records the snapshot and releases the service once the restore succeeds", func() {
		reconciler, app := newRestoreApp("restore-done")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		_, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())

		job, err := getRestoreJob(app)
		Expect(err).NotTo(HaveOccurred())
		job.Status.Succeeded = 1
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())

		restoring, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(restoring).To(BeFalse(), "the service may come back on the restored volume")
		Expect(app.Annotations).To(HaveKeyWithValue(annotDiskRestored, snapshot))

		// Edge-triggered: the same request must not restore again on the next pass.
		restoring, err = reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(restoring).To(BeFalse())
	})

	// w6/089: a failed restore, and a second restore of the same snapshot,
	// are new requests to the operator once bex-api stamps the request time.
	requestAgain := func(app *appv1alpha1.App, at string) {
		base := app.DeepCopy()
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.DiskRestoreRequestedAtAnnotation, at)
		Expect(k8sClient.Patch(ctx, app, client.MergeFrom(base))).To(Succeed())
	}
	finishRestoreJob := func(app *appv1alpha1.App, succeeded bool) {
		job, err := getRestoreJob(app)
		Expect(err).NotTo(HaveOccurred())
		if succeeded {
			job.Status.Succeeded = 1
		} else {
			job.Status.Failed = 1
		}
		Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())
	}

	It("retries a failed restore when the owner asks again", func() {
		reconciler, app := newRestoreApp("restore-retry")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		requestAgain(app, "2026-10-24T22:45:40Z")
		_, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		finishRestoreJob(app, false)

		// The same request stays failed: one attempt per ask.
		restoring, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(restoring).To(BeTrue())
		job, err := getRestoreJob(app)
		Expect(err).NotTo(HaveOccurred())
		Expect(job.Status.Failed).To(BeEquivalentTo(1))

		// Asking again clears the failed Job, then runs a fresh one for it.
		requestAgain(app, "2026-10-25T00:40:00Z")
		restoring, err = reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(restoring).To(BeTrue(), "the service stays down between the two restores")
		Eventually(func() bool {
			_, err := getRestoreJob(app)
			return apierrors.IsNotFound(err)
		}).Should(BeTrue())
		_, err = reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		job, err = getRestoreJob(app)
		Expect(err).NotTo(HaveOccurred())
		Expect(job.Status.Failed).To(BeZero())
		Expect(job.Annotations).To(HaveKeyWithValue(annotDiskRestoreRequest, snapshot+"@2026-10-25T00:40:00Z"))
	})

	It("restores the same snapshot again on a new request", func() {
		reconciler, app := newRestoreApp("restore-twice")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		requestAgain(app, "2026-10-24T01:00:00Z")
		_, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		finishRestoreJob(app, true)
		restoring, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(restoring).To(BeFalse())
		Expect(app.Annotations).To(HaveKeyWithValue(annotDiskRestored, snapshot+"@2026-10-24T01:00:00Z"))

		requestAgain(app, "2026-10-25T01:00:00Z")
		restoring, err = reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(restoring).To(BeTrue(), "a second request for the same snapshot runs again")
	})

	It("never re-runs a restore served before requests were stamped", func() {
		reconciler, app := newRestoreApp("restore-legacy")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		_, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		job, err := getRestoreJob(app)
		Expect(err).NotTo(HaveOccurred())
		// A Job from before this change carries no request annotation.
		delete(job.Annotations, annotDiskRestoreRequest)
		Expect(k8sClient.Update(ctx, job)).To(Succeed())
		finishRestoreJob(app, false)

		restoring, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(restoring).To(BeTrue())
		job, err = getRestoreJob(app)
		Expect(err).NotTo(HaveOccurred(), "a legacy failed Job for the same snapshot is not replaced")
		Expect(job.Status.Failed).To(BeEquivalentTo(1))
	})

	// Found by the w1/m85 cluster drill: the snapshot Jobs' pods carry the same
	// app label as the service's own, and a completed backup pod lingers for
	// history — so a "are the pods gone?" check by label reported the service as
	// still running forever, and the restore never started.
	It("is not blocked by a finished backup pod wearing the app's label", func() {
		reconciler, app := newRestoreApp("restore-jobpod")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		leftover := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: "dskbak-" + app.Name + "-leftover", Namespace: app.Namespace,
				Labels: diskBackupLabels(app),
			},
			Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyNever,
				Containers:    []corev1.Container{{Name: "snapshot", Image: "bex:test"}},
			},
		}
		Expect(k8sClient.Create(ctx, leftover)).To(Succeed())
		defer func() { Expect(k8sClient.Delete(ctx, leftover)).To(Succeed()) }()

		_, free, err := reconciler.diskServiceStopped(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(free).To(BeTrue(), "a finished snapshot pod must not count as the service holding its volume")

		_, err = reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		_, err = getRestoreJob(app)
		Expect(err).NotTo(HaveOccurred(), "the restore must start")
	})

	It("waits while the service still has pods", func() {
		reconciler, app := newRestoreApp("restore-waits")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		dep := &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace},
			Spec: appsv1.DeploymentSpec{
				Selector: &metav1.LabelSelector{MatchLabels: map[string]string{labelApp: app.Name}},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelApp: app.Name}},
					Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "nginx:1"}}},
				},
			},
		}
		Expect(k8sClient.Create(ctx, dep)).To(Succeed())
		defer func() { Expect(k8sClient.Delete(ctx, dep)).To(Succeed()) }()
		dep.Status.Replicas = 1
		Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())

		_, free, err := reconciler.diskServiceStopped(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(free).To(BeFalse(), "the volume is still attached to a running service")
	})

	It("does nothing when no restore is requested", func() {
		reconciler, app := newRestoreApp("restore-none")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		app.Spec.Disk.RestoreSnapshot = ""

		restoring, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(restoring).To(BeFalse())
		_, err = getRestoreJob(app)
		Expect(apierrors.IsNotFound(err)).To(BeTrue())
	})

	// Without a decrypt key the Job could only fail after wiping the volume, so
	// the restore must never start.
	It("refuses to start a restore it cannot decrypt", func() {
		reconciler, app := newRestoreApp("restore-nokey")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()
		reconciler.DiskSnapshots.AgeSecret = ""

		restoring, err := reconciler.reconcileDiskRestore(ctx, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(restoring).To(BeFalse())
		_, err = getRestoreJob(app)
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "no Job may exist that would wipe the volume and then fail")

		condition := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Reason).To(Equal("SnapshotStoreUnavailable"))
	})
})

// The Job runs bex's own image, resolved from the operator's Pod. When that
// cannot be resolved the CronJob would be rejected on every pass — an error
// loop that never says snapshots are not running. Found by the w1/m85 drill on
// a cluster whose operator Deployment predates POD_NAME.
var _ = Describe("Persistent disk snapshots without a resolvable image", func() {
	It("says snapshots are not scheduled instead of looping on an invalid CronJob", func() {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: "snap-noimage", Namespace: "default",
				Labels:      map[string]string{"app.bex.co/workspace": "tea-snap"},
				Annotations: map[string]string{annotDiskProvisioned: diskProvisionedMarker},
			},
			Spec: appv1alpha1.AppSpec{
				Image: "nginx:1", Tier: "starter",
				Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		reconciler := &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			DiskSnapshots: DiskSnapshotStore{
				Endpoint: "https://s3.example.invalid", Bucket: "b", S3Secret: "s",
				AgePublicKey: "age1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqsxfa9d",
			},
			BackupHelperImage: "", // unresolvable
		}
		Expect(reconciler.reconcileDiskBackup(ctx, app)).To(Succeed())

		err := k8sClient.Get(ctx, client.ObjectKey{
			Namespace: app.Namespace, Name: diskBackupName(app.Name),
		}, &batchv1.CronJob{})
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "an imageless CronJob would be rejected forever")

		condition := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Reason).To(Equal("SnapshotImageUnresolved"))
	})
})

// A workspace namespace minted after `disk-snapshot-secret.sh install` ran used
// to hold no snapshot credential, so its first backup Job died in
// CreateContainerConfigError until an operator re-ran the script (w2/033). The
// reconciler now projects the canonical one from the apps namespace, the way
// the datastore reconcilers project their backup credential.
var _ = Describe("Disk snapshot credential projection", func() {
	const srcNS = "snapproj-src"
	store := DiskSnapshotStore{
		Endpoint: "https://s3.example.invalid", Bucket: "bex-disk-snapshots",
		Prefix: "disks", S3Secret: "bex-disk-snapshot",
		AgePublicKey:    "age1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqsxfa9d",
		AgeSecret:       "bex-disk-snapshot-age",
		SourceNamespace: srcNS,
	}

	ensureNamespace := func(name string) {
		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}
		err := k8sClient.Create(ctx, ns)
		if err != nil {
			Expect(apierrors.IsAlreadyExists(err)).To(BeTrue())
		}
	}

	seedSource := func(data string) {
		ensureNamespace(srcNS)
		for _, name := range []string{store.S3Secret, store.AgeSecret} {
			secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: srcNS}}
			_, err := controllerutil.CreateOrUpdate(ctx, k8sClient, secret, func() error {
				// scripts/disk-snapshot-secret.sh labels the source as well.
				metav1.SetMetaDataLabel(&secret.ObjectMeta, appv1alpha1.LabelProtectedFromTenantMount, appv1alpha1.ProtectedFromTenantMount)
				secret.Data = map[string][]byte{"AWS_ACCESS_KEY_ID": []byte(data)}
				return nil
			})
			Expect(err).NotTo(HaveOccurred())
		}
	}

	newProjectionApp := func(name, ns string) (*AppReconciler, *appv1alpha1.App) {
		ensureNamespace(ns)
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: ns,
				Labels:      map[string]string{"app.bex.co/workspace": "tea-snapproj"},
				Annotations: map[string]string{annotDiskProvisioned: diskProvisionedMarker},
			},
			Spec: appv1alpha1.AppSpec{
				Image: "nginx:1", Tier: "starter",
				Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		return &AppReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			DiskSnapshots: store, BackupHelperImage: "ghcr.io/bex-co/bex:test",
		}, app
	}

	It("projects the S3 credential alone into the App's namespace and refreshes drift", func() {
		seedSource("first")
		reconciler, app := newProjectionApp("snapproj-app", "tea-snapproj-a")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		Expect(reconciler.reconcileDiskBackup(ctx, app)).To(Succeed())

		projected := &corev1.Secret{}
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: store.S3Secret}, projected)).To(Succeed())
		Expect(projected.Data).To(HaveKeyWithValue("AWS_ACCESS_KEY_ID", []byte("first")))
		// The copy must never be wireable into a tenant pod spec.
		Expect(projected.Labels).To(HaveKeyWithValue(
			appv1alpha1.LabelProtectedFromTenantMount, appv1alpha1.ProtectedFromTenantMount))
		// The private key stays where the operator reads it.
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: store.AgeSecret}, &corev1.Secret{}))).To(BeTrue())
		Expect(k8sClient.Get(ctx, client.ObjectKey{
			Namespace: app.Namespace, Name: diskBackupName(app.Name),
		}, &batchv1.CronJob{})).To(Succeed(), "the CronJob rides the projected credential")

		// A rotation in the source namespace reaches every projected copy on
		// the next reconcile — the drift the run-time-only script could not fix.
		seedSource("rotated")
		Expect(reconciler.reconcileDiskBackup(ctx, app)).To(Succeed())
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: store.S3Secret}, projected)).To(Succeed())
		Expect(projected.Data).To(HaveKeyWithValue("AWS_ACCESS_KEY_ID", []byte("rotated")))
	})

	It("names the missing canonical credential instead of scheduling a doomed CronJob", func() {
		seedSource("seed")
		// Remove the canonical pair to model a cluster whose apps namespace was
		// never seeded (pre-w2/033 provision runs).
		for _, name := range []string{store.S3Secret, store.AgeSecret} {
			secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: srcNS}}
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, secret))).To(Succeed())
		}
		reconciler, app := newProjectionApp("snapproj-missing", "tea-snapproj-b")
		defer func() { Expect(k8sClient.Delete(ctx, app)).To(Succeed()) }()

		Expect(reconciler.reconcileDiskBackup(ctx, app)).To(Succeed())

		err := k8sClient.Get(ctx, client.ObjectKey{
			Namespace: app.Namespace, Name: diskBackupName(app.Name),
		}, &batchv1.CronJob{})
		Expect(apierrors.IsNotFound(err)).To(BeTrue(),
			"a CronJob without its credential only produces CreateContainerConfigError pods")
		condition := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Reason).To(Equal("SnapshotCredentialUnavailable"))
	})
})
