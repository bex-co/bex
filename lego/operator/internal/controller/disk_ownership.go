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
	"errors"
	"fmt"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/registry"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Non-root disk mount-root ownership (docs/ADR082-persistent-disks.md § D3,
// w6/m716). A fresh ext4 PVC root is owned by root:root (0755), which causes
// non-root images (numeric uid, uid:gid, or named user/group) to fail on their
// first write. For claims created after this change (marked by
// annotDiskOwnership), the operator resolves the image's runtime UID/GID and
// runs a tiny non-recursive init container holding only CAP_CHOWN to chown the
// mount root when the volume is still fresh. Root images and pre-existing
// claims get no init container and keep byte-identical pod templates.
const (
	diskChownInitName  = "bex-disk-chown"
	diskChownMountPath = "/disk"
)

// diskOwnership is the non-root numeric owner a newly created disk's mount
// root should be chowned to before the service container starts.
type diskOwnership struct {
	uid int64
	gid int64
}

// diskChownInitContainer runs /disk-chown from bex's own helper image so any
// non-root tenant image (including Chainguard/distroless/scratch with no
// shell) can write to a newly created disk from its first start. It uses the
// app container's CPU (matching healthProbeInstallResources, w6/170) so pod
// CPU requests, QoS class and workspace quota are unchanged and runc starts it
// in ~0.1 s.
func diskChownInitContainer(image string, owner diskOwnership, appResources corev1.ResourceRequirements) corev1.Container {
	return corev1.Container{
		Name:            diskChownInitName,
		Image:           image,
		ImagePullPolicy: corev1.PullIfNotPresent,
		Command: []string{
			"/disk-chown",
			"--uid", strconv.FormatInt(owner.uid, 10),
			"--gid", strconv.FormatInt(owner.gid, 10),
			diskChownMountPath,
		},
		Resources: healthProbeInstallResources(appResources),
		VolumeMounts: []corev1.VolumeMount{{
			Name:      diskVolumeName,
			MountPath: diskChownMountPath,
		}},
		SecurityContext: &corev1.SecurityContext{
			RunAsUser:                new(int64(0)),
			RunAsGroup:               new(int64(0)),
			ReadOnlyRootFilesystem:   new(true),
			AllowPrivilegeEscalation: new(false),
			Capabilities: &corev1.Capabilities{
				Drop: []corev1.Capability{"ALL"},
				Add:  []corev1.Capability{"CHOWN"},
			},
			SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		},
	}
}

// storedDiskChownContainer is the bex-disk-chown init container a stored pod
// spec carries, or nil if absent.
func storedDiskChownContainer(spec corev1.PodSpec) *corev1.Container {
	for i := range spec.InitContainers {
		if spec.InitContainers[i].Name == diskChownInitName {
			return &spec.InitContainers[i]
		}
	}
	return nil
}

// storedDiskChownImage is the helper image a stored pod spec's bex-disk-chown
// init container runs, or "" if the pod has none.
func storedDiskChownImage(spec corev1.PodSpec) string {
	if c := storedDiskChownContainer(spec); c != nil {
		return c.Image
	}
	return ""
}

// diskNeedsOwnershipInit reports whether app's disk was created after
// non-root mount-root initialization shipped (or has no claim yet, so
// createDiskPVC is about to stamp annotDiskOwnership). A claim created before
// lacks the annotation and returns false so its files and pod template are
// never touched.
func (r *AppReconciler) diskNeedsOwnershipInit(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	if app.Spec.Disk == nil {
		return false, nil
	}
	var pvc corev1.PersistentVolumeClaim
	switch err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: diskPVCName(app.Name)}, &pvc); {
	case apierrors.IsNotFound(err):
		return true, nil
	case err != nil:
		return false, fmt.Errorf("read the disk claim: %w", err)
	}
	return pvc.Annotations[annotDiskOwnership] == diskOwnershipRootChown, nil
}

// imagePinnedByDigest reports whether image names a content sha256 digest.
func imagePinnedByDigest(image string) bool {
	_, digest, ok := strings.Cut(image, "@")
	return ok && registry.IsDigest(digest)
}

// reusableDiskOwner reports whether cached answers image for app's current
// release without another registry read. Digest-pinned images are immutable
// across releases; mutable tags re-resolve once per release revision.
func reusableDiskOwner(app *appv1alpha1.App, cached *appv1alpha1.DiskOwnerStatus, image string) bool {
	if cached == nil || cached.Image != image {
		return false
	}
	return imagePinnedByDigest(image) || cached.Revision == releaseRevision(app)
}

// setDiskOwner caches the resolved runtime identity on app.Status.Disk.Owner.
func setDiskOwner(app *appv1alpha1.App, image string, user registry.ImageUser) {
	if app.Status.Disk == nil {
		app.Status.Disk = &appv1alpha1.DiskStatus{}
	}
	app.Status.Disk.Owner = &appv1alpha1.DiskOwnerStatus{
		Image:    image,
		Revision: releaseRevision(app),
		UID:      user.UID,
		GID:      user.GID,
	}
}

// diskOwnerError turns an UnknownImageUserError into a Render-style deploy
// failure message while passing registry refusals and transient errors through
// unchanged for the shared retry/refusal handling.
func diskOwnerError(image string, err error) error {
	unknown, ok := errors.AsType[*registry.UnknownImageUserError](err)
	if !ok {
		return err
	}
	return errors.New(appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageUserUnknown,
		appv1alpha1.DeployReasonParam{Name: "image", Value: image},
		appv1alpha1.DeployReasonParam{Name: "user", Value: unknown.Spec},
	))
}

// reconcileDiskOwnerBeforeDispatch resolves the runtime UID/GID for an
// eligible new-disk service before dispatching its Deployment, handling
// registry backoff and failing closed on an unresolvable user.
func (r *AppReconciler) reconcileDiskOwnerBeforeDispatch(
	ctx context.Context,
	app *appv1alpha1.App,
	image, configUser string,
	hasConfigUser bool,
) (ctrl.Result, bool, error) {
	if app.Spec.Disk == nil || r.BackupHelperImage == "" || image == "" || parkedBySuspend(app) || !app.RollsDeployment() {
		return ctrl.Result{}, false, nil
	}
	needsOwner, err := r.diskNeedsOwnershipInit(ctx, app)
	if err != nil {
		return ctrl.Result{}, true, err
	}
	if !needsOwner {
		return ctrl.Result{}, false, nil
	}
	if imageReadFailureRecorded(app) {
		if held, res, err := r.holdPendingArtifact(ctx, app, ctrl.Result{}); held {
			return res, true, err
		}
	}
	if err := r.resolveDiskOwnerForNewDisk(ctx, app, image, configUser, hasConfigUser); err != nil {
		if registryWaitExpired(app, err, r.registryReads().now()) {
			err = registryUnreachableError(app, image, err)
		}
		if wait, waiting := r.imageRegistryWait(ctx, app, err); waiting {
			return r.holdRegistryWait(ctx, app, wait), true, nil
		}
		res, ferr := r.failBeforeDispatch(ctx, app, imageMetadataFailureReason(err), imageRefusalError(image, err, app.ReleasePullSecret() != ""))
		return res, true, ferr
	}
	return ctrl.Result{}, false, nil
}

// resolveDiskOwner resolves and caches the runtime UID/GID of image for an
// eligible new-disk service (web, private, or background worker). When
// hasConfigUser is true, configUser came from the image config already read by
// resolveImageNetwork, avoiding a second config GET for root and numeric
// uid:gid images.
func (r *AppReconciler) resolveDiskOwner(ctx context.Context, app *appv1alpha1.App, image, configUser string, hasConfigUser bool) error {
	if app.Spec.Disk == nil || r.BackupHelperImage == "" || image == "" || parkedBySuspend(app) || !app.RollsDeployment() {
		return nil
	}
	needs, err := r.diskNeedsOwnershipInit(ctx, app)
	if err != nil || !needs {
		return err
	}
	return r.resolveDiskOwnerForNewDisk(ctx, app, image, configUser, hasConfigUser)
}

func (r *AppReconciler) resolveDiskOwnerForNewDisk(ctx context.Context, app *appv1alpha1.App, image, configUser string, hasConfigUser bool) error {
	if app.Status.Disk != nil && reusableDiskOwner(app, app.Status.Disk.Owner, image) {
		return nil
	}
	if hasConfigUser {
		if user, direct, perr := registry.ParseDirectImageUser(configUser); perr != nil {
			return diskOwnerError(image, perr)
		} else if direct {
			setDiskOwner(app, image, user)
			return nil
		}
	}

	var user registry.ImageUser
	var err error
	if reference, ok := r.ownImageReference(app, image); ok {
		if r.HTTPClient == nil {
			// Tests that construct AppReconciler without HTTPClient stay
			// offline; cmd/manager/main.go always wires boundedhttp.Shared.
			return nil
		}
		authorization, ready, authErr := r.registryAuthHeader(ctx, app)
		if authErr != nil {
			return authErr
		}
		if !ready {
			return errRegistryCredentialPending
		}
		user, err = registry.ReadImageUser(ctx, r.HTTPClient, r.Registry, appIdentity(app).Repo(), reference, authorization)
	} else if credentials, external, extErr := r.externalImageCredentials(ctx, app, image); extErr != nil {
		return extErr
	} else if external {
		if r.externalRegistryHTTPClient() == nil {
			// Tests that construct AppReconciler without HTTPClient stay
			// offline; cmd/manager/main.go always wires boundedhttp.Shared.
			return nil
		}
		host, repo, _, reference, ok := parseExternalImageReference(image)
		if !ok {
			return fmt.Errorf("image user resolution cannot parse image %q", image)
		}
		authorization, authErr := r.externalImageAuthHeader(ctx, credentials, host)
		if authErr != nil {
			return authErr
		}
		user, err = r.readExternalImageUser(ctx, app.Namespace, host, repo, reference, authorization)
	} else {
		// No configured platform registry and not an external image (e.g. a
		// unit test fixture with a synthetic image name): leave ownership nil.
		return nil
	}
	if err != nil {
		return diskOwnerError(image, err)
	}
	setDiskOwner(app, image, user)
	return nil
}

// diskOwnershipFor returns the non-root owner to project onto the Deployment
// for runtime's disk, or nil for root images, pre-existing disks, or diskless
// services.
func (r *AppReconciler) diskOwnershipFor(ctx context.Context, app, runtime *appv1alpha1.App, image string) (*diskOwnership, error) {
	if runtime.Spec.Disk == nil || r.BackupHelperImage == "" {
		return nil, nil
	}
	needs, err := r.diskNeedsOwnershipInit(ctx, runtime)
	if err != nil || !needs {
		return nil, err
	}
	if app.Status.Disk == nil || app.Status.Disk.Owner == nil {
		return nil, nil
	}
	owner := app.Status.Disk.Owner
	if owner.Image != image || owner.UID <= 0 {
		return nil, nil
	}
	return &diskOwnership{uid: owner.UID, gid: owner.GID}, nil
}
