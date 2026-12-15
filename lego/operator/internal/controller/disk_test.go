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
	"fmt"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/event"

	"github.com/bex-co/bex/lego/operator/internal/disksnapshot"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func diskApp(name string, disk *appv1alpha1.DiskSpec) *appv1alpha1.App {
	app := &appv1alpha1.App{}
	app.Name = name
	app.Namespace = "default"
	app.Spec.Image = "nginx:1"
	app.Spec.Disk = disk
	return app
}

func projectDisk(app *appv1alpha1.App, dep *appsv1.Deployment) *corev1.Container {
	container := &corev1.Container{Name: "app"}
	applyDiskProjection(dep, container, app, diskMove{})
	return container
}

func TestApplyDiskProjectionMountsTheVolumeAndForcesRecreate(t *testing.T) {
	app := diskApp("blog", &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10})
	dep := &appsv1.Deployment{}

	container := projectDisk(app, dep)

	if dep.Spec.Strategy.Type != appsv1.RecreateDeploymentStrategyType {
		t.Fatalf("strategy = %q, want Recreate: two revisions must never write one volume", dep.Spec.Strategy.Type)
	}
	if got := dep.Spec.Template.Annotations[diskSafeToEvictAnnotation]; got != "false" {
		t.Fatalf("safe-to-evict = %q, want \"false\" so the autoscaler cannot consolidate the node away", got)
	}
	if len(container.VolumeMounts) != 1 || container.VolumeMounts[0].MountPath != "/var/data" {
		t.Fatalf("volume mounts = %+v, want one mount at /var/data", container.VolumeMounts)
	}
	if len(dep.Spec.Template.Spec.Volumes) != 1 {
		t.Fatalf("volumes = %+v, want exactly the disk volume", dep.Spec.Template.Spec.Volumes)
	}
	claim := dep.Spec.Template.Spec.Volumes[0].PersistentVolumeClaim
	if claim == nil || claim.ClaimName != "disk-blog" {
		t.Fatalf("volume source = %+v, want the disk-blog claim", dep.Spec.Template.Spec.Volumes[0].VolumeSource)
	}
}

// A stateless App must reconcile byte-identically to a pre-disk operator, or
// this feature silently rolls the entire fleet.
func TestApplyDiskProjectionLeavesADisklessDeploymentUntouched(t *testing.T) {
	app := diskApp("stateless", nil)
	dep := &appsv1.Deployment{}
	dep.Spec.Strategy = appsv1.DeploymentStrategy{Type: appsv1.RollingUpdateDeploymentStrategyType}

	container := projectDisk(app, dep)

	if dep.Spec.Strategy.Type != appsv1.RollingUpdateDeploymentStrategyType {
		t.Fatalf("strategy = %q, want the stored RollingUpdate left alone", dep.Spec.Strategy.Type)
	}
	if len(container.VolumeMounts) != 0 || len(dep.Spec.Template.Spec.Volumes) != 0 {
		t.Fatalf("disk-less App gained volumes: mounts=%+v volumes=%+v", container.VolumeMounts, dep.Spec.Template.Spec.Volumes)
	}
}

func TestApplyDiskProjectionRestoresRollingDeploysWhenTheDiskIsDetached(t *testing.T) {
	attached := diskApp("blog", &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10})
	params := deploymentParams{image: "nginx:1", port: 3000, replicas: 1}
	dep := &appsv1.Deployment{}
	applyDeploymentSpec(dep, attached, params)

	// Same Deployment object, disk now gone from the spec — the shape the
	// reconciler sees on the pass right after a detach.
	applyDeploymentSpec(dep, diskApp("blog", nil), params)

	if !apiequality.Semantic.DeepEqual(dep.Spec.Strategy, defaultRollingUpdateStrategy()) {
		t.Fatalf("strategy = %+v, want the rolling strategy that keeps every old instance (w6/m633)", dep.Spec.Strategy)
	}
	if _, ok := dep.Spec.Template.Annotations[diskSafeToEvictAnnotation]; ok {
		t.Fatal("safe-to-evict survived detach; the pod would stay pinned against consolidation forever")
	}
	if mounts := appContainerOf(t, dep).VolumeMounts; len(mounts) != 0 {
		t.Fatalf("volume mounts = %+v, want none after detach", mounts)
	}
}

// The projection helper is only correct if the real Deployment builder actually
// calls it, and calls it after the container exists — so assert through
// applyDeploymentSpec, the entry point the reconciler uses.
func TestDeploymentSpecCarriesTheDiskAlongsideSecretFiles(t *testing.T) {
	app := diskApp("blog", &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10})
	app.Spec.FilesFromSecrets = []string{"blog-files"}
	dep := &appsv1.Deployment{}

	applyDeploymentSpec(dep, app, deploymentParams{image: "nginx:1", port: 3000, replicas: 1})

	if dep.Spec.Strategy.Type != appsv1.RecreateDeploymentStrategyType {
		t.Fatalf("strategy = %q, want Recreate", dep.Spec.Strategy.Type)
	}
	if len(dep.Spec.Template.Spec.Containers) != 1 {
		t.Fatalf("containers = %d, want 1", len(dep.Spec.Template.Spec.Containers))
	}
	// The secret-files mount must survive beside the disk: the disk projection
	// appends, and an earlier version of this code overwrote instead.
	containerMounts := dep.Spec.Template.Spec.Containers[0].VolumeMounts
	mounts := make([]string, 0, len(containerMounts))
	for _, m := range containerMounts {
		mounts = append(mounts, m.MountPath)
	}
	if len(mounts) != 2 {
		t.Fatalf("volume mounts = %v, want both the secrets mount and the disk", mounts)
	}
	if len(dep.Spec.Template.Spec.Volumes) != 2 {
		t.Fatalf("volumes = %d, want the projected secrets volume and the disk claim", len(dep.Spec.Template.Spec.Volumes))
	}
}

func TestDiskChildNamesStayWithinKubernetesLimits(t *testing.T) {
	long := strings.Repeat("a", 63)
	for _, name := range []string{"blog", long} {
		pvc, secret := diskPVCName(name), diskLUKSSecretName(name)
		if len(pvc) > 63 {
			t.Fatalf("claim name too long for %q: pvc=%d", name, len(pvc))
		}
		// Secrets are DNS-1123 subdomains, not labels.
		if len(secret) > 253 {
			t.Fatalf("passphrase Secret name too long for %q: secret=%d", name, len(secret))
		}
		// Load-bearing correspondence: the encrypted StorageClass mounts the
		// node-publish secret as `${pvc.name}-luks`, so the kubelet fetches
		// exactly claim+suffix. Any other derivation (the original code
		// truncated with the suffix inside the budget, shifting the cut point
		// for names ≥54 chars) makes every long-named App's disk fail to
		// mount once encryption is on — silently, as a missing-Secret mount
		// error the tenant cannot see past.
		if want := pvc + "-luks"; secret != want {
			t.Fatalf("passphrase Secret for %q is %q, want the claim name plus -luks (%q) — the CSI class template depends on it", name, secret, want)
		}
	}
	// Two long names sharing a prefix must not collide onto one volume.
	a := diskPVCName(strings.Repeat("a", 60) + "one")
	b := diskPVCName(strings.Repeat("a", 60) + "two")
	if a == b {
		t.Fatalf("distinct long App names collided onto one claim: %q", a)
	}
}

// Release identity is what decides whether a change rolls the pod. Growing a
// disk is applied online, so it must not; remounting or attaching one rewrites
// the pod template, so it must.
func TestDiskGrowIsNotARelease(t *testing.T) {
	base := appv1alpha1.AppSpec{
		Image: "nginx:1", Port: 3000,
		Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10},
	}
	grown := base
	grown.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 50}

	if desiredAppReleaseIdentity(base).release != desiredAppReleaseIdentity(grown).release {
		t.Fatal("growing a disk changed the release identity; an online resize would redeploy the service")
	}
}

// The claim watch wakes the App for the claim's status alone (w6/m557): that is
// where a grow advances. The operator's own spec and metadata writes to the
// claim must not wake it a second time.
func TestDiskClaimWatchPassesOnlyStatusChanges(t *testing.T) {
	claim := &corev1.PersistentVolumeClaim{}
	claim.Name = "disk-web"
	claim.Spec.Resources.Requests = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("10Gi")}
	claim.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("10Gi")}
	for name, tc := range map[string]struct {
		change func(*corev1.PersistentVolumeClaim)
		want   bool
	}{
		"capacity": {func(c *corev1.PersistentVolumeClaim) {
			c.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("11Gi")}
		}, true},
		"waits for the node": {func(c *corev1.PersistentVolumeClaim) {
			c.Status.AllocatedResourceStatuses = map[corev1.ResourceName]corev1.ClaimResourceStatus{
				corev1.ResourceStorage: corev1.PersistentVolumeClaimNodeResizePending}
		}, true},
		"condition": {func(c *corev1.PersistentVolumeClaim) {
			c.Status.Conditions = []corev1.PersistentVolumeClaimCondition{{
				Type: corev1.PersistentVolumeClaimNodeResizeError, Status: corev1.ConditionTrue}}
		}, true},
		"request": {func(c *corev1.PersistentVolumeClaim) {
			c.Spec.Resources.Requests = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("11Gi")}
		}, false},
		"label": {func(c *corev1.PersistentVolumeClaim) { c.Labels = map[string]string{"x": "y"} }, false},
	} {
		after := claim.DeepCopy()
		tc.change(after)
		if got := diskClaimStatusChanged.Update(event.UpdateEvent{ObjectOld: claim, ObjectNew: after}); got != tc.want {
			t.Errorf("%s: passed=%v, want %v", name, got, tc.want)
		}
	}
}

func TestDiskAttachAndRemountAreReleases(t *testing.T) {
	stateless := appv1alpha1.AppSpec{Image: "nginx:1", Port: 3000}
	attached := stateless
	attached.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}
	remounted := stateless
	remounted.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/srv/data", SizeGB: 10}

	statelessID := desiredAppReleaseIdentity(stateless).release
	attachedID := desiredAppReleaseIdentity(attached).release
	remountedID := desiredAppReleaseIdentity(remounted).release

	if statelessID == attachedID {
		t.Fatal("attaching a disk did not change the release identity; the pod would never gain the volume")
	}
	if attachedID == remountedID {
		t.Fatal("changing mountPath did not change the release identity; the pod would keep the old mount")
	}
}

// namespaceScopedClient models the manager's real cache: every kind is watched
// cluster-wide EXCEPT Secrets, whose informer covers exactly one namespace
// (NamespacedSecretCacheOptions). A Secret operation outside that namespace
// fails the way controller-runtime fails it. Restricting every kind would be a
// stricter fake than production and would prove the wrong thing.
type namespaceScopedClient struct {
	client.Client
	allowed string
}

func (c namespaceScopedClient) reject(obj client.Object, ns string) error {
	if _, isSecret := obj.(*corev1.Secret); !isSecret {
		return nil
	}
	if ns != c.allowed {
		return fmt.Errorf("unable to get: %s because of unknown namespace for the cache", ns)
	}
	return nil
}

func (c namespaceScopedClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if err := c.reject(obj, key.Namespace); err != nil {
		return err
	}
	return c.Client.Get(ctx, key, obj, opts...)
}

func (c namespaceScopedClient) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	if err := c.reject(obj, obj.GetNamespace()); err != nil {
		return err
	}
	return c.Client.Create(ctx, obj, opts...)
}

func (c namespaceScopedClient) Delete(ctx context.Context, obj client.Object, opts ...client.DeleteOption) error {
	if err := c.reject(obj, obj.GetNamespace()); err != nil {
		return err
	}
	return c.Client.Delete(ctx, obj, opts...)
}

// A tenant App lives in its workspace's own namespace (ADR043 D8), which the
// manager's single-namespace Secret informer does not cover. Reading the disk's
// LUKS passphrase through the CACHED client there fails outright — the App
// never converges and the disk never provisions.
//
// This is a real bug the w1/m86 cluster drill caught in shipped m83 code:
// "unable to get: tea-…/disk-…-luks because of unknown namespace for the
// cache". No existing test could see it, because envtest runs its Apps in
// `default` — the one namespace the cache does cover — so both clients behaved
// identically. The fake below is what makes them behave differently.
func TestDiskPassphraseUsesTheUncachedClientInATenantNamespace(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	const tenantNS = "tea-abc123"
	app := diskApp("tea-abc123-web", &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 1})
	app.Namespace = tenantNS

	real := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	r := &AppReconciler{
		// Cached: scoped to the apps namespace, exactly like production.
		Client: namespaceScopedClient{Client: real, allowed: "default"},
		// Uncached: no namespace restriction, exactly like production.
		BuildClient: real,
		Scheme:      scheme,
	}

	if err := r.ensureDiskPassphrase(context.Background(), app); err != nil {
		t.Fatalf("minting a disk passphrase in a tenant namespace: %v", err)
	}

	secret := &corev1.Secret{}
	key := client.ObjectKey{Namespace: tenantNS, Name: diskLUKSSecretName(app.Name)}
	if err := real.Get(context.Background(), key, secret); err != nil {
		t.Fatalf("passphrase Secret should exist in the tenant namespace: %v", err)
	}
	if len(secret.Data[luksPassphraseKey]) == 0 && secret.StringData[luksPassphraseKey] == "" {
		t.Error("passphrase Secret carries no passphrase")
	}

	// Second pass must find the existing Secret rather than mint a new one:
	// the passphrase is the only thing that can unlock the volume.
	before := secret.StringData[luksPassphraseKey]
	if err := r.ensureDiskPassphrase(context.Background(), app); err != nil {
		t.Fatalf("second pass: %v", err)
	}
	after := &corev1.Secret{}
	if err := real.Get(context.Background(), key, after); err != nil {
		t.Fatal(err)
	}
	if after.StringData[luksPassphraseKey] != before {
		t.Error("passphrase was rewritten on a later reconcile; that locks the tenant out of their own data")
	}
}

// Detaching a disk in a tenant namespace must delete the Secret through the
// same uncached client that created it, or the passphrase outlives the volume.
func TestDiskCleanupDeletesTheSecretInATenantNamespace(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := batchv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	const tenantNS = "tea-abc123"
	app := diskApp("tea-abc123-web", nil)
	app.Namespace = tenantNS
	app.Annotations = map[string]string{annotDiskProvisioned: diskProvisionedMarker}
	leftover := &corev1.Secret{}
	leftover.Name = diskLUKSSecretName(app.Name)
	leftover.Namespace = tenantNS

	real := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, leftover).Build()
	r := &AppReconciler{
		Client:      namespaceScopedClient{Client: real, allowed: "default"},
		BuildClient: real,
		Scheme:      scheme,
	}

	if err := r.cleanupDisk(context.Background(), app); err != nil {
		t.Fatalf("detaching a disk in a tenant namespace: %v", err)
	}
	err := real.Get(context.Background(), client.ObjectKeyFromObject(leftover), &corev1.Secret{})
	if !apierrors.IsNotFound(err) {
		t.Errorf("passphrase Secret should be gone after a detach, got %v", err)
	}
}

func TestDiskFilesystemIntentGrowsWithoutRotatingPassphrase(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	app := diskApp("bounded", &appv1alpha1.DiskSpec{SizeGB: 1})
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme}
	ctx := context.Background()
	if err := r.reconcileDisk(ctx, app); err != nil {
		t.Fatal(err)
	}
	key := client.ObjectKey{Namespace: app.Namespace, Name: diskLUKSSecretName(app.Name)}
	initial := &corev1.Secret{}
	if err := cl.Get(ctx, key, initial); err != nil {
		t.Fatal(err)
	}
	passphrase := initial.StringData[luksPassphraseKey]
	if string(initial.Data[filesystemBytesKey]) != "1073741824" {
		t.Fatalf("initial capacity=%q", initial.Data[filesystemBytesKey])
	}
	// Admission has accepted a 5Gi request; node intent may now rise to it.
	if err := r.syncDiskFilesystemIntent(ctx, app, 5); err != nil {
		t.Fatal(err)
	}
	grown := &corev1.Secret{}
	if err := cl.Get(ctx, key, grown); err != nil {
		t.Fatal(err)
	}
	if string(grown.Data[filesystemBytesKey]) != "5368709120" || grown.StringData[luksPassphraseKey] != passphrase {
		t.Fatal("grow failed to retain passphrase and raise logical capacity")
	}
	// A stale admitted-PVC read cannot lower a previously accepted bound.
	if err := r.syncDiskFilesystemIntent(ctx, app, 1); err != nil {
		t.Fatal(err)
	}
	after := &corev1.Secret{}
	if err := cl.Get(ctx, key, after); err != nil {
		t.Fatal(err)
	}
	if string(after.Data[filesystemBytesKey]) != "5368709120" || after.ResourceVersion != grown.ResourceVersion {
		t.Fatal("stale reconcile lowered or rewrote converged intent")
	}
}

func TestDiskPassphraseRefusesMissingKeyInsteadOfProvisioningPlaintext(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	app := diskApp("missing-key", &appv1alpha1.DiskSpec{SizeGB: 1})
	broken := &corev1.Secret{}
	broken.Name = diskLUKSSecretName(app.Name)
	broken.Namespace = app.Namespace
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, broken).Build()
	r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme}
	if err := r.ensureDiskPassphrase(context.Background(), app); err == nil {
		t.Fatal("accepted disk Secret without LUKS key")
	}
	after := &corev1.Secret{}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(broken), after); err != nil {
		t.Fatal(err)
	}
	if len(after.Data) != 0 || len(after.StringData) != 0 {
		t.Fatal("damaged Secret was overwritten")
	}
}

func TestDiskFilesystemIntentUsesOnlyAdmittedPVCGrowth(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		expandable, quotaDenied bool
		wantGB                  int32
		wantReason              string
	}{
		{name: "quota refusal", expandable: true, quotaDenied: true, wantGB: 1, wantReason: "StorageBlockedByQuota"},
		{name: "nonexpandable class", wantGB: 1, wantReason: "StorageClassNotExpandable"},
		{name: "accepted grow inside provider floor", expandable: true, wantGB: 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			scheme := runtime.NewScheme()
			if err := corev1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			if err := storagev1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			if err := appv1alpha1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			app := diskApp("admitted-grow", &appv1alpha1.DiskSpec{SizeGB: 1, MountPath: "/var/data"})
			class := &storagev1.StorageClass{}
			class.Name = "bounded"
			class.AllowVolumeExpansion = new(tc.expandable)
			pvc := &corev1.PersistentVolumeClaim{}
			pvc.Name = diskPVCName(app.Name)
			pvc.Namespace = app.Namespace
			pvc.Spec.StorageClassName = new(class.Name)
			pvc.Spec.Resources.Requests = corev1.ResourceList{corev1.ResourceStorage: diskQuantity(1)}
			pvc.Status.Phase = corev1.ClaimBound
			pvc.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: diskQuantity(10)}
			admittedGrow := false
			patchAttempts := 0
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, class, pvc).WithStatusSubresource(app, pvc).WithInterceptorFuncs(interceptor.Funcs{
				Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
					if claim, ok := obj.(*corev1.PersistentVolumeClaim); ok {
						patchAttempts++
						if pvcRequestedStorageGB(claim) != 5 {
							t.Fatalf("expander did not request 5Gi: %+v", claim.Spec.Resources)
						}
						if tc.quotaDenied {
							return apierrors.NewForbidden(schema.GroupResource{Resource: "persistentvolumeclaims"}, claim.Name, fmt.Errorf("exceeded quota: tenant-quota"))
						}
						if err := c.Patch(ctx, obj, patch, opts...); err != nil {
							return err
						}
						admittedGrow = true
						return nil
					}
					return c.Patch(ctx, obj, patch, opts...)
				},
				Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
					if secret, ok := obj.(*corev1.Secret); ok && string(secret.Data[filesystemBytesKey]) == "5368709120" && !admittedGrow {
						t.Fatal("authorized node growth before PVC admission")
					}
					return c.Update(ctx, obj, opts...)
				},
			}).Build()
			r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme}
			if err := r.reconcileDisk(ctx, app); err != nil {
				t.Fatal(err)
			}
			app.Spec.Disk.SizeGB = 5
			if err := cl.Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			if err := r.reconcileDisk(ctx, app); err != nil {
				t.Fatal(err)
			}
			if tc.wantReason != "" {
				assertDiskGrowthBlocked(t, app, tc.wantReason)
			}
			if tc.quotaDenied && patchAttempts != 1 {
				t.Fatalf("quota fixture did not exercise failed mutated-PVC patch: %d", patchAttempts)
			}
			if !tc.expandable && patchAttempts != 0 {
				t.Fatalf("nonexpandable class reached patch: %d", patchAttempts)
			}
			stored := &corev1.PersistentVolumeClaim{}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(pvc), stored); err != nil {
				t.Fatal(err)
			}
			if pvcRequestedStorageGB(stored) != tc.wantGB {
				t.Fatalf("persisted PVC request=%d want %d", pvcRequestedStorageGB(stored), tc.wantGB)
			}
			// A later remount/reconcile sees the same rejected App desired/status,
			// but the CSI node's Secret still authorizes only the admitted request.
			if err := cl.Status().Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			fresh := &appv1alpha1.App{}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), fresh); err != nil {
				t.Fatal(err)
			}
			if err := r.reconcileDisk(ctx, fresh); err != nil {
				t.Fatal(err)
			}
			secret := &corev1.Secret{}
			if err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: diskLUKSSecretName(app.Name)}, secret); err != nil {
				t.Fatal(err)
			}
			wantBytes := fmt.Sprint(int64(tc.wantGB) << 30)
			if got := string(secret.Data[filesystemBytesKey]); got != wantBytes {
				t.Fatalf("subsequent remount authorized %s bytes, want admitted %s", got, wantBytes)
			}
		})
	}
}

// assertDiskGrowthBlocked checks both the refusal and the deliberately larger
// desired status used by the subsequent-remount regression.
func assertDiskGrowthBlocked(t *testing.T, app *appv1alpha1.App, reason string) {
	t.Helper()
	condition := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
	if condition == nil || condition.Reason != reason {
		t.Fatalf("blocked condition=%+v, want %s", app.Status.Conditions, reason)
	}
	if app.Status.Disk == nil || app.Status.Disk.AllocatedSizeGB != 5 {
		t.Fatal("regression fixture must retain desired status even after refusal")
	}
}

func TestDiskCreateRefusedByQuotaPublishesNoFilesystemIntent(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	app := diskApp("quota-create", &appv1alpha1.DiskSpec{SizeGB: 5})
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).WithInterceptorFuncs(interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if _, ok := obj.(*corev1.PersistentVolumeClaim); ok {
				return apierrors.NewForbidden(schema.GroupResource{Resource: "persistentvolumeclaims"}, obj.GetName(), fmt.Errorf("exceeded quota: tenant-quota"))
			}
			return c.Create(ctx, obj, opts...)
		},
	}).Build()
	r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme}
	if err := r.reconcileDisk(ctx, app); err != nil {
		t.Fatal(err)
	}
	secret := &corev1.Secret{}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: diskLUKSSecretName(app.Name)}, secret); err != nil {
		t.Fatal(err)
	}
	if len(secret.Data[filesystemBytesKey]) != 0 || len(secret.Data[filesystemModeKey]) != 0 {
		t.Fatal("unadmitted disk create authorized a node filesystem")
	}
}

// A running service holds its ReadWriteOnce volume on one node, so a backup
// scheduled anywhere else can only fail with Multi-Attach: there it must be
// required beside the service. A suspended service's volume attaches anywhere,
// and restore runs after the service is scaled down, so those only prefer it.
func TestDiskSnapshotAffinityRequiresTheServiceNodeOnlyWhileItRuns(t *testing.T) {
	r := &AppReconciler{BackupHelperImage: "test-operator"}
	for _, tc := range []struct {
		name      string
		command   string
		suspended bool
		replicas  int32
		required  bool
	}{
		{name: "running backup", command: "backup", replicas: 1, required: true},
		// An omitted replica count means one instance, not zero.
		{name: "running backup with defaulted replicas", command: "backup", replicas: 0, required: true},
		{name: "suspended backup", command: "backup", suspended: true, replicas: 1},
		{name: "restore", command: "restore", replicas: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := diskApp("svc", &appv1alpha1.DiskSpec{})
			app.Spec.Suspended = tc.suspended
			app.Spec.Replicas = tc.replicas
			pod := r.diskSnapshotJobSpec(app, nil, tc.command, nil).Template.Spec
			affinity := pod.Affinity.PodAffinity
			required, preferred := affinity.RequiredDuringSchedulingIgnoredDuringExecution, affinity.PreferredDuringSchedulingIgnoredDuringExecution
			if tc.required {
				if len(required) != 1 || len(preferred) != 0 {
					t.Fatalf("want one required term and no preference, got required=%v preferred=%v", required, preferred)
				}
				if got := required[0].LabelSelector.MatchLabels[labelApp]; got != app.Name || required[0].TopologyKey != "kubernetes.io/hostname" {
					t.Fatalf("required term must pin to the service's node, got %+v", required[0])
				}
				return
			}
			if len(required) != 0 || len(preferred) != 1 {
				t.Fatalf("want only a preference, got required=%v preferred=%v", required, preferred)
			}
		})
	}
}

// The pod must fit beside the service on a bin-packed node whose CPU and
// memory are fully requested (three backups sat Pending on a node 99.4% memory
// requested until their deadline, w10/m1179), so no container of it reserves
// either, while the limits still let the stream run at speed. Every snapshot
// Job shares the one helper, so a restore and a purge reserve nothing too.
func TestDiskSnapshotReservesNoCPUOrMemoryButKeepsItsLimits(t *testing.T) {
	r := &AppReconciler{BackupHelperImage: "test-operator"}
	for _, command := range []string{"backup", "restore", "purge"} {
		t.Run(command, func(t *testing.T) {
			pod := r.diskSnapshotJobSpec(diskApp("svc", &appv1alpha1.DiskSpec{}), nil, command, nil).Template.Spec
			for _, c := range slices.Concat(pod.InitContainers, pod.Containers) {
				for _, name := range []corev1.ResourceName{corev1.ResourceCPU, corev1.ResourceMemory} {
					if q, ok := c.Resources.Requests[name]; !ok || !q.IsZero() {
						t.Fatalf("%s %s request = %s (present=%v), want an explicit 0 so no LimitRange default replaces it", c.Name, name, q.String(), ok)
					}
				}
			}
			res := pod.Containers[0].Resources
			if got := res.Limits.Cpu().String(); got != "100m" {
				t.Fatalf("cpu limit = %s, want 100m", got)
			}
			if got := res.Limits.Memory().String(); got != "256Mi" {
				t.Fatalf("memory limit = %s, want 256Mi", got)
			}
		})
	}
}

// The snapshot Job is told the volume's capacity, which bounds the stream it
// uploads, so a large disk's parts stay under S3's part limit
// (disksnapshot.PlanUpload). The larger of what was requested, what the claim
// was allocated and what the filesystem reports is used: the volume only grows.
func TestDiskSnapshotJobCarriesTheDisksCapacity(t *testing.T) {
	r := &AppReconciler{BackupHelperImage: "test-operator"}
	envOf := func(app *appv1alpha1.App) string {
		for _, e := range r.diskSnapshotJobSpec(app, nil, "backup", nil).Template.Spec.Containers[0].Env {
			if e.Name == "BEX_DISK_SIZE_GB" {
				return e.Value
			}
		}
		return "(unset)"
	}

	app := diskApp("svc", &appv1alpha1.DiskSpec{SizeGB: 500})
	if got := envOf(app); got != "500" {
		t.Fatalf("BEX_DISK_SIZE_GB = %s, want 500", got)
	}
	app.Status.Disk = &appv1alpha1.DiskStatus{AllocatedSizeGB: 800, CapacityGB: 10}
	if got := envOf(app); got != "800" {
		t.Fatalf("BEX_DISK_SIZE_GB = %s, want the larger allocated size 800", got)
	}
	app = diskApp("svc", &appv1alpha1.DiskSpec{SizeGB: 1})
	app.Status.Disk = &appv1alpha1.DiskStatus{AllocatedSizeGB: 1, CapacityGB: 10}
	if got := envOf(app); got != "10" {
		t.Fatalf("BEX_DISK_SIZE_GB = %s, want the volume's 10 GB (a 1 GB disk sits on a 10 GB volume)", got)
	}
}

// The uploader buffers its parts in memory, so the limit has to cover them: a
// 10,000 GB disk's parts are over a GiB. A disk that is already fine keeps the
// limit it has, and a restore, which uploads nothing, never gets the extra.
func TestDiskSnapshotMemoryLimitCoversTheUploadBuffers(t *testing.T) {
	r := &AppReconciler{BackupHelperImage: "test-operator"}
	limit := func(sizeGB int32, command string) int64 {
		app := diskApp("svc", &appv1alpha1.DiskSpec{SizeGB: sizeGB})
		return r.diskSnapshotJobSpec(app, nil, command, nil).Template.Spec.Containers[0].Resources.Limits.Memory().Value()
	}
	const mi = int64(1) << 20

	if got := limit(10, "backup"); got != 256*mi {
		t.Fatalf("10 GB limit = %d MiB, want the unchanged 256", got/mi)
	}
	plan := disksnapshot.PlanUpload(10000)
	if got := limit(10000, "backup"); got < 256*mi || got < plan.BufferBytes() {
		t.Fatalf("10000 GB limit = %d MiB does not cover the %d MiB the uploader buffers", got/mi, plan.BufferBytes()/mi)
	}
	if got := limit(10000, "restore"); got != 256*mi {
		t.Fatalf("restore limit = %d MiB, want 256: it uploads nothing", got/mi)
	}
}
