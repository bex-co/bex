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
	"runtime/debug"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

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
	// maxImageUserReads is how many image-user reads run at once, at most one of
	// them for each workspace, besides the one that reads zstd layers.
	maxImageUserReads = 2
	// zstdLayerLine is the line for AppReconciler.layerDecoder. No workspace's
	// line has its name, which no namespace can have.
	zstdLayerLine = "zstd layers"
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
		imageParam(image),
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
		r.dropImageUserRead(client.ObjectKeyFromObject(app))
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
	reading, err := r.resolveDiskOwnerForNewDisk(ctx, app, image, configUser, hasConfigUser)
	if reading {
		return r.holdImageUserRead(ctx, app, image), true, nil
	}
	if err != nil {
		if registryWaitExpired(app, err, r.registryReads().now()) {
			err = registryUnreachableError(app, image, err)
		}
		if wait, waiting := r.imageRegistryWait(ctx, app, err); waiting {
			return r.holdRegistryWait(ctx, app, wait), true, nil
		}
		res, ferr := r.failBeforeDispatch(ctx, app, imageMetadataFailureReason(err), imageRefusalError(image, err, r.readCredential(ctx, app, image)))
		return res, true, ferr
	}
	return ctrl.Result{}, false, nil
}

// resolveDiskOwnerForNewDisk records on app.Status.Disk.Owner the user that image
// runs as. reading reports that a background read of it (imageUserRead) has not
// ended; the pass its end wakes finds the answer here.
func (r *AppReconciler) resolveDiskOwnerForNewDisk(ctx context.Context, app *appv1alpha1.App, image, configUser string, hasConfigUser bool) (reading bool, err error) {
	if app.Status.Disk != nil && reusableDiskOwner(app, app.Status.Disk.Owner, image) {
		r.dropImageUserRead(client.ObjectKeyFromObject(app))
		return false, nil
	}
	read := r.imageUserReadOf(app, image) // also drops the read of an image app has left
	if hasConfigUser {
		if user, direct, perr := registry.ParseDirectImageUser(configUser); perr != nil {
			return false, diskOwnerError(image, perr)
		} else if direct {
			setDiskOwner(app, image, user)
			return false, nil
		}
	}
	if read == nil {
		readUser, err := r.imageUserReader(ctx, app, image)
		if err != nil || readUser == nil {
			return false, err
		}
		r.startImageUserRead(ctx, app, image, readUser)
		return true, nil
	}
	select {
	case <-read.done:
	default:
		return true, nil
	}
	if read.err != nil {
		// Taken: whether the image is read again is the caller's to decide.
		r.dropImageUserRead(client.ObjectKeyFromObject(app))
		return false, diskOwnerError(image, read.err)
	}
	// The read stays until status holds its answer (above), so a pass that loses
	// its status write does not read the layers again.
	setDiskOwner(app, image, read.user)
	return false, nil
}

// imageUserReader returns the read of image's user, with the registry
// credential app holds for it now, or nil when there is no registry to read:
// tests that construct AppReconciler without HTTPClient stay offline
// (cmd/manager/main.go always wires boundedhttp.Shared), and an image that is
// neither the platform registry's nor external (a unit test fixture's synthetic
// name) leaves ownership nil.
func (r *AppReconciler) imageUserReader(ctx context.Context, app *appv1alpha1.App, image string) (imageUserReadFunc, error) {
	if reference, ok := r.ownImageReference(app, image); ok {
		if r.HTTPClient == nil {
			return nil, nil
		}
		authorization, ready, err := r.registryAuthHeader(ctx, app)
		if err != nil {
			return nil, &clusterReadError{err}
		}
		if !ready {
			return nil, errRegistryCredentialPending
		}
		repo := appIdentity(app).Repo()
		return func(ctx context.Context, decoder *registry.LayerDecoder) (registry.ImageUser, error) {
			return registry.ReadImageUser(ctx, r.HTTPClient, r.Registry, repo, reference, authorization, decoder)
		}, nil
	}
	credentials, external, err := r.externalImageCredentials(ctx, app, image)
	if err != nil {
		return nil, &clusterReadError{err}
	}
	if !external || r.externalRegistryHTTPClient() == nil {
		return nil, nil
	}
	host, repo, _, reference, ok := parseExternalImageReference(image)
	if !ok {
		return nil, fmt.Errorf("image user resolution cannot parse image %q", image)
	}
	authorization, err := r.externalImageAuthHeader(ctx, credentials, host)
	if err != nil {
		return nil, &clusterReadError{err}
	}
	namespace := app.Namespace
	return func(ctx context.Context, decoder *registry.LayerDecoder) (registry.ImageUser, error) {
		return r.readExternalImageUser(ctx, namespace, host, repo, reference, authorization, decoder)
	}, nil
}

// imageUserReadFunc is registry.ReadImageUser for one image: without a decoder,
// an image with zstd layers is registry.ErrNeedsLayerDecoder.
type imageUserReadFunc func(ctx context.Context, decoder *registry.LayerDecoder) (registry.ImageUser, error)

// imageUserRead is one read of a new disk's image user, run off the reconcile
// worker: finding a named user streams the image's layers, for up to 90 s. user
// and err are set before done closes.
type imageUserRead struct {
	uid             types.UID
	image, revision string
	stop            context.CancelFunc
	done            chan struct{}
	user            registry.ImageUser
	err             error
}

// imageUserReadOf is app's read of image for its current release, running or
// ended, or nil. A read of another image, release or App of that name is
// dropped.
func (r *AppReconciler) imageUserReadOf(app *appv1alpha1.App, image string) *imageUserRead {
	key := client.ObjectKeyFromObject(app)
	v, ok := r.imageUserReads.Load(key)
	if !ok {
		return nil
	}
	read := v.(*imageUserRead)
	if read.uid != app.UID || read.image != image || read.revision != releaseRevision(app) {
		r.dropImageUserRead(key)
		return nil
	}
	return read
}

// dropImageUserRead forgets an App's read, stopping it if it still runs.
func (r *AppReconciler) dropImageUserRead(app client.ObjectKey) {
	if v, ok := r.imageUserReads.LoadAndDelete(app); ok {
		v.(*imageUserRead).stop()
	}
}

// startImageUserRead runs readUser in the background and wakes app when it ends.
func (r *AppReconciler) startImageUserRead(ctx context.Context, app *appv1alpha1.App, image string, readUser imageUserReadFunc) {
	ctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	read := &imageUserRead{uid: app.UID, image: image, revision: releaseRevision(app), stop: stop, done: make(chan struct{})}
	key := client.ObjectKeyFromObject(app)
	r.imageUserReads.Store(key, read)
	go func() {
		defer stop()
		read.user, read.err = r.readImageUserInTurn(ctx, key.Namespace, readUser)
		close(read.done) // before the wake, so the woken pass finds the answer
		r.wakeApp(key)
	}()
}

// readImageUserInTurn runs readUser once the workspace has no other image-user
// read running, of an external image or of one bex built, and fewer than
// maxImageUserReads run in all. An image with zstd layers leaves that place for
// the line of the one decoder that reads them, so a read that waits for the
// decoder holds up none that does not need it. A workspace waits for its own turn
// first, so it never holds more than one place in the lines all workspaces share.
func (r *AppReconciler) readImageUserInTurn(ctx context.Context, workspace string, readUser imageUserReadFunc) (registry.ImageUser, error) {
	leaveWorkspace, err := r.enterImageUserLine(ctx, workspace, 1)
	if err != nil {
		return registry.ImageUser{}, err
	}
	defer leaveWorkspace()
	user, err := r.readImageUserInLine(ctx, "", maxImageUserReads, readUser, nil)
	if errors.Is(err, registry.ErrNeedsLayerDecoder) {
		return r.readImageUserInLine(ctx, zstdLayerLine, 1, readUser, &r.layerDecoder)
	}
	return user, err
}

// readImageUserInLine runs readUser with decoder in one of the places of line.
func (r *AppReconciler) readImageUserInLine(ctx context.Context, line string, places int, readUser imageUserReadFunc, decoder *registry.LayerDecoder) (user registry.ImageUser, err error) {
	leave, err := r.enterImageUserLine(ctx, line, places)
	if err != nil {
		return registry.ImageUser{}, err
	}
	defer leave()
	// A panic here is outside the controller's own recovery and would end the
	// manager.
	defer func() {
		if p := recover(); p != nil {
			logf.FromContext(ctx).Error(fmt.Errorf("%v", p), "image user read panicked", "stack", string(debug.Stack()))
			err = errors.New("an internal error stopped the read of the image's user")
			if decoder != nil {
				*decoder = registry.LayerDecoder{} // its state is unknown
			}
		}
	}()
	return readUser(ctx, decoder)
}

// enterImageUserLine waits for one of the places of a line: a workspace's, or one
// that all workspaces share ("" and zstdLayerLine). Those who wait enter in the
// order they came.
func (r *AppReconciler) enterImageUserLine(ctx context.Context, line string, places int) (leave func(), err error) {
	v, _ := r.imageUserLines.LoadOrStore(line, make(chan struct{}, places))
	entered := v.(chan struct{})
	select {
	case entered <- struct{}{}:
		return func() { <-entered }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// holdImageUserRead keeps the deploy open while its image's user is read, as a
// registry wait does (holdRegistryWait), without starting one: the read's end
// wakes the App, and the requeue only stands in for a lost wake. It is no
// sooner than the longest retry a failed read asks for, because the queue keeps
// the earlier of two requeues.
func (r *AppReconciler) holdImageUserRead(ctx context.Context, app *appv1alpha1.App, image string) ctrl.Result {
	reason, msg := "Deploying", "Reconciling Deployment for "+image
	if ready := registryWaitReady(app); ready != nil {
		reason, msg = ready.Reason, ready.Message // a retry: the wait stands until the registry answers
	}
	r.setPhaseWith(ctx, app, appv1alpha1.PhaseDeploying, reason, msg, true)
	return r.holdRegistryWait(ctx, app, ctrl.Result{RequeueAfter: imageRegistryRetryMax})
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
