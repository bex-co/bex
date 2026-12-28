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
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func buildDiskOwnershipTestLayer(t testing.TB, files map[string]string) ([]byte, string) {
	t.Helper()
	var raw bytes.Buffer
	tw := tar.NewWriter(&raw)
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(content)),
			Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	var gz bytes.Buffer
	gw := gzip.NewWriter(&gz)
	if _, err := gw.Write(raw.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return gz.Bytes(), blobDigest(gz.Bytes())
}

func startDiskOwnershipRegistry(t *testing.T, repo, ref, userSpec string, files map[string]string) (host, manifestDigest string, layerHits *atomic.Int32) {
	t.Helper()
	layerBlob, _ := buildDiskOwnershipTestLayer(t, files)
	return startDiskOwnershipRegistryWithLayer(t, repo, ref, userSpec, "application/vnd.oci.image.layer.v1.tar+gzip", layerBlob)
}

func blobDigest(blob []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(blob)) }

// diskOwnershipImage is the manifest and config of an image of one layer,
// layerBlob of mediaType, whose config sets userSpec.
func diskOwnershipImage(t testing.TB, userSpec, mediaType string, layerBlob []byte) (manifest, config []byte) {
	t.Helper()
	config, err := json.Marshal(map[string]any{
		"os":           "linux",
		"architecture": "amd64",
		"config": map[string]any{
			"User":         userSpec,
			"ExposedPorts": map[string]any{"9000/tcp": map[string]any{}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	manifest, err = json.Marshal(map[string]any{
		"schemaVersion": 2,
		"mediaType":     "application/vnd.oci.image.manifest.v1+json",
		"config":        map[string]any{"digest": blobDigest(config), "size": len(config)},
		"layers": []map[string]any{{
			"mediaType": mediaType,
			"digest":    blobDigest(layerBlob),
			"size":      len(layerBlob),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return manifest, config
}

// startDiskOwnershipRegistryWithLayer serves an image of one layer, layerBlob
// of mediaType, whose config sets userSpec.
func startDiskOwnershipRegistryWithLayer(t *testing.T, repo, ref, userSpec, mediaType string, layerBlob []byte) (host, manifestDigest string, layerHits *atomic.Int32) {
	t.Helper()
	manifestBytes, cfgBytes := diskOwnershipImage(t, userSpec, mediaType, layerBlob)
	manifestDigest = blobDigest(manifestBytes)
	cfgDigest, layerDigest := blobDigest(cfgBytes), blobDigest(layerBlob)
	layerHits = &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/" + repo + "/manifests/" + ref, "/v2/" + repo + "/manifests/" + manifestDigest:
			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			_, _ = w.Write(manifestBytes)
		case "/v2/" + repo + "/blobs/" + cfgDigest:
			_, _ = w.Write(cfgBytes)
		case "/v2/" + repo + "/blobs/" + layerDigest:
			layerHits.Add(1)
			_, _ = w.Write(layerBlob)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://"), manifestDigest, layerHits
}

// awaitImageUserRead waits for a background read of an image's user to end.
func awaitImageUserRead(t *testing.T, read *imageUserRead) {
	t.Helper()
	select {
	case <-read.done:
	case <-time.After(30 * time.Second):
		t.Fatalf("the read of %s's user never ended", read.image)
	}
}

// passThroughRead runs pass and, if it started a background read of app's image
// user, the pass that the read's end wakes.
func passThroughRead(t *testing.T, r *AppReconciler, app client.ObjectKey, pass func()) {
	t.Helper()
	before, _ := r.imageUserReads.Load(app)
	pass()
	if started, ok := r.imageUserReads.Load(app); ok && started != before {
		awaitImageUserRead(t, started.(*imageUserRead))
		pass()
	}
}

// resolveDiskOwnerPasses is reconcileDiskOwnerBeforeDispatch over the passes a
// background read spans, the last of which must let the deploy go on.
func resolveDiskOwnerPasses(t *testing.T, r *AppReconciler, app *appv1alpha1.App, image, configUser string, hasConfigUser bool) {
	t.Helper()
	var held bool
	var err error
	passThroughRead(t, r, client.ObjectKeyFromObject(app), func() {
		_, held, err = r.reconcileDiskOwnerBeforeDispatch(t.Context(), app, image, configUser, hasConfigUser)
	})
	if err != nil || held {
		t.Fatalf("reconcileDiskOwnerBeforeDispatch held = %v, err = %v", held, err)
	}
}

// reconcilePasses reconciles app passes times, each through the read it starts.
func reconcilePasses(t *testing.T, r *AppReconciler, app client.Object, passes int) {
	t.Helper()
	key := client.ObjectKeyFromObject(app)
	for range passes {
		passThroughRead(t, r, key, func() {
			if _, err := r.Reconcile(t.Context(), ctrl.Request{NamespacedName: key}); err != nil {
				t.Fatalf("Reconcile err = %v", err)
			}
		})
	}
}

func assertDiskChownInitContainer(t *testing.T, dep *appsv1.Deployment, helper string, wantCmd []string, userNamespaces bool) {
	t.Helper()
	if userNamespaces && (dep.Spec.Template.Spec.HostUsers == nil || *dep.Spec.Template.Spec.HostUsers) {
		t.Fatalf("HostUsers = %v, want false", dep.Spec.Template.Spec.HostUsers)
	}
	if !userNamespaces && dep.Spec.Template.Spec.HostUsers != nil {
		t.Fatalf("HostUsers = %v, want nil", dep.Spec.Template.Spec.HostUsers)
	}
	init := storedDiskChownContainer(dep.Spec.Template.Spec)
	if init == nil {
		t.Fatalf("expected %s init container, got %+v", diskChownInitName, dep.Spec.Template.Spec.InitContainers)
	}
	if init.Image != helper || init.ImagePullPolicy != corev1.PullIfNotPresent {
		t.Errorf("image = %q (%s), want %q (IfNotPresent)", init.Image, init.ImagePullPolicy, helper)
	}
	if !slices.Equal(init.Command, wantCmd) {
		t.Errorf("command = %v, want %v", init.Command, wantCmd)
	}
	if len(init.VolumeMounts) != 1 || init.VolumeMounts[0].Name != diskVolumeName || init.VolumeMounts[0].MountPath != diskChownMountPath || init.VolumeMounts[0].ReadOnly {
		t.Errorf("mounts = %+v, want single rw disk mount at %s", init.VolumeMounts, diskChownMountPath)
	}
	sec := init.SecurityContext
	if sec == nil || sec.RunAsUser == nil || *sec.RunAsUser != 0 || sec.RunAsGroup == nil || *sec.RunAsGroup != 0 {
		t.Fatalf("SecurityContext user = %+v, want 0:0", sec)
	}
	if sec.ReadOnlyRootFilesystem == nil || !*sec.ReadOnlyRootFilesystem || sec.AllowPrivilegeEscalation == nil || *sec.AllowPrivilegeEscalation {
		t.Errorf("SecurityContext hardening = %+v, want ro rootfs + no escalation", sec)
	}
	if sec.Capabilities == nil || !slices.Equal(sec.Capabilities.Drop, []corev1.Capability{"ALL"}) ||
		!slices.Equal(sec.Capabilities.Add, []corev1.Capability{"CHOWN"}) {
		t.Errorf("Capabilities = %+v, want drop ALL + add CHOWN only", sec.Capabilities)
	}
	if sec.SeccompProfile == nil || sec.SeccompProfile.Type != corev1.SeccompProfileTypeRuntimeDefault {
		t.Errorf("SeccompProfile = %+v, want RuntimeDefault", sec.SeccompProfile)
	}
}

func TestDiskOwnershipProjectionForUserFormsAndUserNamespaces(t *testing.T) {
	const helper = "ghcr.io/bex-co/bex@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	for _, userNamespaces := range []bool{false, true} {
		mode := "plain"
		if userNamespaces {
			mode = "userns"
		}
		t.Run(mode, func(t *testing.T) {
			app := diskProjectionApp(func(a *appv1alpha1.App) {
				a.Spec.ContainerPolicy = appv1alpha1.ContainerPolicyRenderV1
			})

			// Root image: pod template must be byte-identical to a template
			// projected with no disk ownership at all.
			baseParams := diskParams("")
			baseParams.userNamespaces = userNamespaces
			baseParams.diskChownImage = helper
			withoutOwner := project(app, baseParams)

			rootParams := baseParams
			rootParams.diskOwner = &diskOwnership{uid: 0, gid: 0}
			rootDep := project(app, rootParams)
			if !equalPodTemplate(rootDep.Spec.Template, withoutOwner.Spec.Template) {
				t.Fatalf("root image pod template changed: initContainers=%+v", rootDep.Spec.Template.Spec.InitContainers)
			}

			// Non-root images: numeric uid, uid:gid with gid 0, named user/group.
			for _, tc := range []struct {
				name    string
				uid     int64
				gid     int64
				wantCmd []string
			}{
				{"chainguard minio numeric uid", 65532, 65532, []string{"/disk-chown", "--uid", "65532", "--gid", "65532", "/disk"}},
				{"elasticsearch uid:0", 1000, 0, []string{"/disk-chown", "--uid", "1000", "--gid", "0", "/disk"}},
				{"wordpress www-data:www-data", 33, 33, []string{"/disk-chown", "--uid", "33", "--gid", "33", "/disk"}},
				{"prometheus nobody", 65534, 65534, []string{"/disk-chown", "--uid", "65534", "--gid", "65534", "/disk"}},
				{"rabbitmq", 999, 999, []string{"/disk-chown", "--uid", "999", "--gid", "999", "/disk"}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					p := baseParams
					p.diskOwner = &diskOwnership{uid: tc.uid, gid: tc.gid}
					assertDiskChownInitContainer(t, project(app, p), helper, tc.wantCmd, userNamespaces)
				})
			}
		})
	}
}

func TestExistingDiskKeepsPodTemplateAndHelperUpgradeDoesNotRestart(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appsv1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)

	const helperV1 = "ghcr.io/bex-co/bex@sha256:1111111111111111111111111111111111111111111111111111111111111111"
	const helperV2 = "ghcr.io/bex-co/bex@sha256:2222222222222222222222222222222222222222222222222222222222222222"

	t.Run("pre-existing PVC without annotDiskOwnership gets no init container", func(t *testing.T) {
		app := diskProjectionApp()
		app.Namespace = "default"
		app.Status.Disk = &appv1alpha1.DiskStatus{
			Owner: &appv1alpha1.DiskOwnerStatus{Image: "nginx:1", UID: 65532, GID: 65532},
		}
		legacyPVC := &corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{
				Name:      diskPVCName(app.Name),
				Namespace: app.Namespace,
			},
			Spec: corev1.PersistentVolumeClaimSpec{
				AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				Resources: corev1.VolumeResourceRequirements{
					Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("10Gi")},
				},
			},
		}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(legacyPVC).Build()
		r := &AppReconciler{Client: cl, Scheme: scheme, BackupHelperImage: helperV1}

		needs, err := r.diskNeedsOwnershipInit(context.Background(), app)
		if err != nil || needs {
			t.Fatalf("diskNeedsOwnershipInit = %v, %v; want false, nil for pre-existing claim", needs, err)
		}
		owner, err := r.diskOwnershipFor(context.Background(), app, app, "nginx:1")
		if err != nil || owner != nil {
			t.Fatalf("diskOwnershipFor = %+v, %v; want nil, nil for pre-existing claim", owner, err)
		}

		// Reconciling a Deployment for a pre-existing disk keeps its stored template byte-identical.
		p := diskParams("")
		stored := project(app, p)
		upgraded := stored.DeepCopy()
		p.diskChownImage = helperV1
		p.diskOwner = owner
		applyDeploymentSpec(upgraded, app, p)
		if !equalPodTemplate(upgraded.Spec.Template, stored.Spec.Template) {
			t.Fatal("pre-existing disk pod template changed on operator upgrade")
		}
	})

	t.Run("operator helper image upgrade does not roll running non-root disk service", func(t *testing.T) {
		app := diskProjectionApp()
		p := diskParams("")
		p.diskChownImage = helperV1
		p.diskOwner = &diskOwnership{uid: 65532, gid: 65532}
		stored := project(app, p)

		// Operator upgrades to helperV2 with no app change: template must stay identical.
		upgraded := stored.DeepCopy()
		p.diskChownImage = helperV2
		applyDeploymentSpec(upgraded, app, p)
		if !equalPodTemplate(upgraded.Spec.Template, stored.Spec.Template) {
			t.Fatal("non-root disk service pod template rolled on operator helper upgrade")
		}
		if got := storedDiskChownImage(upgraded.Spec.Template.Spec); got != helperV1 {
			t.Errorf("kept helper image = %q, want %q", got, helperV1)
		}

		// A real restart rolls the pod and adopts helperV2.
		rolled := stored.DeepCopy()
		applyDeploymentSpec(rolled, diskProjectionApp(restartedAt("2026-11-29T12:00:00Z")), p)
		if got := storedDiskChownImage(rolled.Spec.Template.Spec); got != helperV2 {
			t.Errorf("rolled helper image = %q, want %q", got, helperV2)
		}
	})
}

func assertResolvedDiskOwner(t *testing.T, app *appv1alpha1.App, wantUID, wantGID int64) {
	t.Helper()
	if app.Status.Disk == nil || app.Status.Disk.Owner == nil || app.Status.Disk.Owner.UID != wantUID || app.Status.Disk.Owner.GID != wantGID {
		t.Fatalf("status.disk.owner = %+v, want %d:%d", app.Status.Disk, wantUID, wantGID)
	}
}

func TestResolveDiskOwnerBuiltAndPrebuilt(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appsv1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)

	const helper = "ghcr.io/bex-co/bex@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	passwd := "root:x:0:0:root:/root:/bin/sh\nwww-data:x:33:33:www-data:/var/www:/usr/sbin/nologin\nnobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin\nnonroot:x:65532:65532:nonroot:/home/nonroot:/sbin/nologin\n"
	group := "root:x:0:\nwww-data:x:33:\nnonroot:x:65532:\n"

	t.Run("prebuilt Chainguard image (numeric uid 65532) and caching", func(t *testing.T) {
		host, digest, layerHits := startDiskOwnershipRegistry(t, "chainguard/minio", "latest", "65532", map[string]string{
			"etc/passwd": passwd,
		})
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "minio", Namespace: "default", Generation: 1},
			Spec: appv1alpha1.AppSpec{
				Type:  appv1alpha1.TypeWebService,
				Tier:  "starter",
				Image: host + "/chainguard/minio:latest",
				Disk:  &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 10},
			},
		}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
		r := &AppReconciler{Client: cl, Scheme: scheme, BackupHelperImage: helper, HTTPClient: http.DefaultClient}
		pinned := host + "/chainguard/minio@" + digest

		resolveDiskOwnerPasses(t, r, app, pinned, "65532", true)
		assertResolvedDiskOwner(t, app, 65532, 65532)
		if got := layerHits.Load(); got != 1 {
			t.Errorf("layer hits = %d, want 1", got)
		}
		resolveDiskOwnerPasses(t, r, app, pinned, "", false)
		if got := layerHits.Load(); got != 1 {
			t.Errorf("layer hits after cache = %d, want 1", got)
		}
	})

	t.Run("built Docker image (named www-data:www-data) from platform registry", func(t *testing.T) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "wp", Namespace: "default", Generation: 1},
			Spec: appv1alpha1.AppSpec{
				Type:    appv1alpha1.TypeWebService,
				Tier:    "standard",
				Repo:    "https://github.com/render-examples/wordpress",
				Runtime: "docker",
				Disk:    &appv1alpha1.DiskSpec{Name: "wordpress", MountPath: "/var/www/html", SizeGB: 20},
			},
		}
		repo := appIdentity(app).Repo()
		host, digest, layerHits := startDiskOwnershipRegistry(t, repo, "gen-1", "www-data:www-data", map[string]string{
			"etc/passwd": passwd,
			"etc/group":  group,
		})
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
		r := &AppReconciler{
			Client:            cl,
			Scheme:            scheme,
			Registry:          host,
			BackupHelperImage: helper,
			HTTPClient:        http.DefaultClient,
		}
		builtImage := host + "/" + repo + "@" + digest

		resolveDiskOwnerPasses(t, r, app, builtImage, "www-data:www-data", true)
		assertResolvedDiskOwner(t, app, 33, 33)
		if got := layerHits.Load(); got != 1 {
			t.Errorf("layer hits = %d, want 1", got)
		}
	})

	t.Run("background worker with numeric uid:0 (elasticsearch) resolves with zero layer reads", func(t *testing.T) {
		host, digest, layerHits := startDiskOwnershipRegistry(t, "acme/worker", "v1", "1000:0", map[string]string{
			"etc/passwd": passwd,
		})
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "es-worker", Namespace: "default", Generation: 1},
			Spec: appv1alpha1.AppSpec{
				Type:  appv1alpha1.TypeBackgroundWorker,
				Tier:  "standard",
				Image: host + "/acme/worker:v1",
				Disk:  &appv1alpha1.DiskSpec{Name: "esdata", MountPath: "/usr/share/elasticsearch/data", SizeGB: 10},
			},
		}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
		r := &AppReconciler{Client: cl, Scheme: scheme, BackupHelperImage: helper, HTTPClient: http.DefaultClient}

		resolveDiskOwnerPasses(t, r, app, host+"/acme/worker@"+digest, "", false)
		assertResolvedDiskOwner(t, app, 1000, 0)
		if got := layerHits.Load(); got != 0 {
			t.Errorf("layer hits = %d, want 0 for numeric uid:gid", got)
		}
	})
}

func TestResolveDiskOwnerUnknownUserFailsClosedBeforeDispatch(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appsv1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)

	const helper = "ghcr.io/bex-co/bex@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	host, _, layerHits := startDiskOwnershipRegistry(t, "acme/baduser", "v1", "nonexistent", map[string]string{
		"etc/passwd": "root:x:0:0:root:/root:/bin/sh\n",
	})
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "bad-user",
			Namespace:  "default",
			Generation: 1,
		},
		Spec: appv1alpha1.AppSpec{
			Type:  appv1alpha1.TypeBackgroundWorker,
			Tier:  "starter",
			Image: host + "/acme/baduser:v1",
			Disk:  &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 1},
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(app).WithObjects(app).Build()
	r := &AppReconciler{
		Client:            cl,
		Scheme:            scheme,
		Mode:              ModeKubernetes,
		BackupHelperImage: helper,
		HTTPClient:        http.DefaultClient,
	}

	// The failure is the release's verdict: the image is not read again for it
	// (w9-routine/178).
	reconcilePasses(t, r, app, 3)
	if got := layerHits.Load(); got != 1 {
		t.Errorf("layer hits = %d, want the image's files read once", got)
	}
	var updated appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(app), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Status.Phase != appv1alpha1.PhaseFailed {
		t.Fatalf("Phase = %q, want Failed", updated.Status.Phase)
	}
	ready := meta.FindStatusCondition(updated.Status.Conditions, appv1alpha1.ConditionReady)
	if ready == nil || ready.Status != metav1.ConditionFalse {
		t.Fatalf("Ready condition = %+v, want False", ready)
	}
	code, params, ok := appv1alpha1.ParseDeployReason(ready.Message)
	if !ok || code != appv1alpha1.DeployReasonImageUserUnknown {
		t.Fatalf("Ready.Message = %q (parsed=%v code=%q), want %q", ready.Message, ok, code, appv1alpha1.DeployReasonImageUserUnknown)
	}
	if !slices.Contains(params, appv1alpha1.DeployReasonParam{Name: "user", Value: "nonexistent"}) {
		t.Errorf("params = %+v, want user=nonexistent", params)
	}
	// Must fail closed before creating any Deployment.
	var dep appsv1.Deployment
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(app), &dep); err == nil {
		t.Fatal("Deployment was created despite unresolvable image user")
	}
}

// A layer whose zstd window is over the cap ends the deploy on its first read,
// with a reason that names the image and what to change.
func TestResolveDiskOwnerZstdWindowOverTheCapFailsTheDeployOnce(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appsv1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)

	var layerTar bytes.Buffer
	tw := tar.NewWriter(&layerTar)
	passwd := "app:x:1000:1000::/app:/bin/sh\n"
	if err := tw.WriteHeader(&tar.Header{Name: "etc/passwd", Mode: 0o644, Size: int64(len(passwd)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(passwd)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	// One zstd frame whose Window_Descriptor (0x98) declares 512 MiB, with the
	// tar in one raw last block.
	block := layerTar.Len()<<3 | 1
	frame := append([]byte{0x28, 0xb5, 0x2f, 0xfd, 0, 0x98, byte(block), byte(block >> 8), byte(block >> 16)}, layerTar.Bytes()...)

	const helper = "ghcr.io/bex-co/bex@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	host, _, layerHits := startDiskOwnershipRegistryWithLayer(t, "acme/wide", "v1", "app", "application/vnd.oci.image.layer.v1.tar+zstd", frame)
	image := host + "/acme/wide:v1"
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "wide-window", Namespace: "default", Generation: 1},
		Spec: appv1alpha1.AppSpec{
			Type:  appv1alpha1.TypeBackgroundWorker,
			Tier:  "starter",
			Image: image,
			Disk:  &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 1},
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(app).WithObjects(app).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes, BackupHelperImage: helper, HTTPClient: http.DefaultClient}

	reconcilePasses(t, r, app, 3)
	if got := layerHits.Load(); got != 1 {
		t.Errorf("layer hits = %d, want the layer read once", got)
	}
	values := wantImageReadFailure(t, liveApp(t, cl, client.ObjectKeyFromObject(app)), appv1alpha1.DeployReasonImageUnreadable)
	if !strings.HasPrefix(values["image"], host+"/acme/wide") {
		t.Errorf("the reason names image %q, want %s's repository", values["image"], image)
	}
	for _, want := range []string{"zstd window is over 32 MiB", "recompress it", "numeric uid:gid"} {
		if !strings.Contains(values["cause"], want) {
			t.Errorf("the reason's cause %q does not say %q", values["cause"], want)
		}
	}
	var dep appsv1.Deployment
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(app), &dep); err == nil {
		t.Fatal("a Deployment was created for an image whose user could not be read")
	}
}

// failingBlobTransport answers one blob with 503 while down, and sends every
// other read on.
type failingBlobTransport struct {
	digest string
	down   bool
}

func (tp *failingBlobTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if tp.down && strings.HasSuffix(req.URL.Path, "/blobs/"+tp.digest) {
		return &http.Response{StatusCode: http.StatusServiceUnavailable, Header: http.Header{}, Body: http.NoBody, Request: req}, nil
	}
	return http.DefaultTransport.RoundTrip(req)
}

// A new disk's deploy reads the image twice: its metadata, which the first pass
// verifies and later passes reuse, then the layers that name its user. The first
// read's answer does not restart the wait of the second, so an outage of the
// layers fails the deploy at the bound of every registry wait, and one that ends
// sooner lets it through.
func TestDiskOwnerReadWaitEndsAtTheRolloutBudget(t *testing.T) {
	files := map[string]string{"etc/passwd": "node:x:1000:1000::/home/node:/bin/sh\n"}
	_, layerDigest := buildDiskOwnershipTestLayer(t, files)
	for _, tc := range []struct {
		name      string
		recovers  time.Duration // 0: the registry stays down
		wantPhase appv1alpha1.AppPhase
	}{
		{name: "the registry stays down", wantPhase: appv1alpha1.PhaseFailed},
		{name: "the registry recovers", recovers: registryWaitBound / 2, wantPhase: appv1alpha1.PhaseDeploying},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scheme := runtime.NewScheme()
			_ = clientgoscheme.AddToScheme(scheme)
			_ = appv1alpha1.AddToScheme(scheme)
			host, _, _ := startDiskOwnershipRegistry(t, "acme/worker", "v1", "node", files)
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "layer-down", Namespace: "default", Generation: 1},
				Spec: appv1alpha1.AppSpec{
					Type:  appv1alpha1.TypeBackgroundWorker,
					Tier:  "starter",
					Image: host + "/acme/worker:v1",
					Disk:  &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 1},
				},
			}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(app).WithObjects(app).Build()
			layers := &failingBlobTransport{digest: layerDigest, down: true}
			r := &AppReconciler{
				Client: cl, Scheme: scheme, Mode: ModeKubernetes, HTTPClient: &http.Client{Transport: layers},
				BackupHelperImage: "ghcr.io/bex-co/bex@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			}
			clock := &fakeClock{now: time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)}
			r.registryReads().now = clock.Now
			key := client.ObjectKeyFromObject(app)

			start, live, dispatched := clock.now, appv1alpha1.App{}, false
			for !dispatched && live.Status.Phase != appv1alpha1.PhaseFailed && clock.now.Sub(start) < 2*registryWaitBound {
				layers.down = tc.recovers == 0 || clock.now.Sub(start) < tc.recovers
				var res ctrl.Result
				var err error
				passThroughRead(t, r, key, func() { res, err = r.Reconcile(t.Context(), ctrl.Request{NamespacedName: key}) })
				if err != nil && layers.down {
					t.Fatalf("after %v: %v", clock.now.Sub(start), err)
				}
				live = appv1alpha1.App{}
				if err := cl.Get(t.Context(), key, &live); err != nil {
					t.Fatal(err)
				}
				dispatched = cl.Get(t.Context(), key, &appsv1.Deployment{}) == nil
				clock.Advance(max(res.RequeueAfter, time.Second))
			}
			took := clock.now.Sub(start)
			if live.Status.Phase != tc.wantPhase || dispatched != (tc.recovers != 0) || live.Status.RegistryWait != nil {
				t.Fatalf("after %v: phase %q dispatched %v registryWait %+v, want phase %q", took, live.Status.Phase, dispatched, live.Status.RegistryWait, tc.wantPhase)
			}
			if tc.recovers != 0 {
				return
			}
			if ready := meta.FindStatusCondition(live.Status.Conditions, appv1alpha1.ConditionReady); ready == nil || ready.Reason != appv1alpha1.ReasonImagePullFailed {
				t.Fatalf("Ready = %+v, want reason %s", ready, appv1alpha1.ReasonImagePullFailed)
			}
			if took < registryWaitBound || took > registryWaitBound+time.Minute {
				t.Fatalf("the deploy failed after %v, want about %v", took, registryWaitBound)
			}
		})
	}
}

func TestReconcileDiskOwnershipEndToEnd(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)

	const helper = "ghcr.io/bex-co/bex@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	passwd := "root:x:0:0:root:/root:/bin/sh\nnonroot:x:65532:65532:nonroot:/home/nonroot:/sbin/nologin\n"

	t.Run("no-shell distroless prebuilt image creates annotated PVC and projects helper init container", func(t *testing.T) {
		// Layer carries only the ELF binary (no /bin/sh, no /etc/passwd):
		// falls back to gid 0 and runs /disk-chown from helper, not app image.
		host, _, layerHits := startDiskOwnershipRegistry(t, "chainguard/noshell", "v1", "65532", map[string]string{
			"app/server": "elf-binary",
		})
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "noshell", Namespace: "default", Generation: 1},
			Spec: appv1alpha1.AppSpec{
				Type:  appv1alpha1.TypeWebService,
				Tier:  "starter",
				Image: host + "/chainguard/noshell:v1",
				Disk:  &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 10},
			},
		}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(app).WithObjects(app).Build()
		r := &AppReconciler{
			Client:            cl,
			Scheme:            scheme,
			Mode:              ModeKubernetes,
			BackupHelperImage: helper,
			HTTPClient:        http.DefaultClient,
		}

		reconcilePasses(t, r, app, 3)

		var pvc corev1.PersistentVolumeClaim
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: app.Namespace, Name: diskPVCName(app.Name)}, &pvc); err != nil {
			t.Fatalf("get PVC: %v", err)
		}
		if got := pvc.Annotations[annotDiskOwnership]; got != diskOwnershipRootChown {
			t.Fatalf("PVC annotation %s = %q, want %q", annotDiskOwnership, got, diskOwnershipRootChown)
		}

		var dep appsv1.Deployment
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(app), &dep); err != nil {
			t.Fatalf("get Deployment: %v", err)
		}
		assertDiskChownInitContainer(t, &dep, helper, []string{"/disk-chown", "--uid", "65532", "--gid", "0", "/disk"}, false)
		if init := storedDiskChownContainer(dep.Spec.Template.Spec); init.Image == app.Spec.Image {
			t.Fatalf("init container must run from helper image, not no-shell app image")
		}
		if got := layerHits.Load(); got != 1 {
			t.Errorf("layer hits = %d, want 1", got)
		}
	})

	t.Run("private service with numeric uid:0 (elasticsearch) projects init container with zero layer reads", func(t *testing.T) {
		host, _, layerHits := startDiskOwnershipRegistry(t, "acme/elasticsearch", "v1", "1000:0", map[string]string{
			"etc/passwd": passwd,
		})
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "es-pserv", Namespace: "default", Generation: 1},
			Spec: appv1alpha1.AppSpec{
				Type:  appv1alpha1.TypePrivateService,
				Tier:  "standard",
				Image: host + "/acme/elasticsearch:v1",
				Disk:  &appv1alpha1.DiskSpec{Name: "esdata", MountPath: "/usr/share/elasticsearch/data", SizeGB: 10},
			},
		}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(app).WithObjects(app).Build()
		r := &AppReconciler{
			Client:            cl,
			Scheme:            scheme,
			Mode:              ModeKubernetes,
			BackupHelperImage: helper,
			HTTPClient:        http.DefaultClient,
		}

		reconcilePasses(t, r, app, 3)

		var dep appsv1.Deployment
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(app), &dep); err != nil {
			t.Fatalf("get Deployment: %v", err)
		}
		assertDiskChownInitContainer(t, &dep, helper, []string{"/disk-chown", "--uid", "1000", "--gid", "0", "/disk"}, false)
		if got := layerHits.Load(); got != 0 {
			t.Errorf("layer hits = %d, want 0", got)
		}
	})

	t.Run("root image keeps pod template without bex-disk-chown and zero layer reads", func(t *testing.T) {
		host, _, layerHits := startDiskOwnershipRegistry(t, "acme/rootapp", "v1", "", map[string]string{
			"etc/passwd": passwd,
		})
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "rootapp", Namespace: "default", Generation: 1},
			Spec: appv1alpha1.AppSpec{
				Type:  appv1alpha1.TypeWebService,
				Tier:  "starter",
				Image: host + "/acme/rootapp:v1",
				Disk:  &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 10},
			},
		}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(app).WithObjects(app).Build()
		r := &AppReconciler{
			Client:            cl,
			Scheme:            scheme,
			Mode:              ModeKubernetes,
			BackupHelperImage: helper,
			HTTPClient:        http.DefaultClient,
		}

		reconcilePasses(t, r, app, 3)

		var dep appsv1.Deployment
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(app), &dep); err != nil {
			t.Fatalf("get Deployment: %v", err)
		}
		if init := storedDiskChownContainer(dep.Spec.Template.Spec); init != nil {
			t.Fatalf("root image should not get %s init container, got %+v", diskChownInitName, init)
		}
		if got := layerHits.Load(); got != 0 {
			t.Errorf("layer hits = %d, want 0", got)
		}
	})

	t.Run("pre-existing PVC never gains bex-disk-chown across deploy and restart", func(t *testing.T) {
		host, _, layerHits := startDiskOwnershipRegistry(t, "acme/legacy", "v1", "65532", map[string]string{
			"etc/passwd": passwd,
		})
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "legacy", Namespace: "default", Generation: 1},
			Spec: appv1alpha1.AppSpec{
				Type:  appv1alpha1.TypeWebService,
				Tier:  "starter",
				Image: host + "/acme/legacy:v1",
				Disk:  &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 10},
			},
		}
		legacyPVC := &corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{
				Name:      diskPVCName(app.Name),
				Namespace: app.Namespace,
			},
			Spec: corev1.PersistentVolumeClaimSpec{
				AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				Resources: corev1.VolumeResourceRequirements{
					Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("10Gi")},
				},
			},
		}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(app).WithObjects(app, legacyPVC).Build()
		r := &AppReconciler{
			Client:            cl,
			Scheme:            scheme,
			Mode:              ModeKubernetes,
			BackupHelperImage: helper,
			HTTPClient:        http.DefaultClient,
		}

		reconcilePasses(t, r, app, 3)
		// Trigger a restart and a subsequent deploy generation.
		var cur appv1alpha1.App
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(app), &cur); err != nil {
			t.Fatal(err)
		}
		cur.Spec.RestartedAt = "2026-11-29T15:00:00Z"
		cur.Generation++
		if err := cl.Update(context.Background(), &cur); err != nil {
			t.Fatal(err)
		}
		reconcilePasses(t, r, app, 2)

		var dep appsv1.Deployment
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(app), &dep); err != nil {
			t.Fatalf("get Deployment: %v", err)
		}
		if init := storedDiskChownContainer(dep.Spec.Template.Spec); init != nil {
			t.Fatalf("pre-existing PVC gained %s init container across deploy/restart: %+v", diskChownInitName, init)
		}
		if got := layerHits.Load(); got != 0 {
			t.Errorf("layer hits = %d, want 0 for pre-existing PVC", got)
		}
	})

	t.Run("mutable tag re-resolves on new release revision while digest pin reuses cache", func(t *testing.T) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "cache-app", Namespace: "default", Generation: 1},
		}
		digestImg := "registry.example/acme/app@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		cachedDigest := &appv1alpha1.DiskOwnerStatus{Image: digestImg, Revision: "gen-1", UID: 1000, GID: 1000}
		app.Generation = 2
		if !reusableDiskOwner(app, cachedDigest, digestImg) {
			t.Error("digest-pinned image should stay cached across release revisions")
		}

		tagImg := "registry.example/acme/app:latest"
		cachedTag := &appv1alpha1.DiskOwnerStatus{Image: tagImg, Revision: "gen-1", UID: 1000, GID: 1000}
		if reusableDiskOwner(app, cachedTag, tagImg) {
			t.Error("mutable tag should re-resolve when release revision advances")
		}
	})
}

func TestResolveDiskOwnerNilHTTPClientStaysOffline(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	const helper = "ghcr.io/bex-co/bex@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	for _, tc := range []struct {
		name     string
		registry string
		image    string
	}{
		{name: "external image", image: "127.0.0.1:1/acme/app:v1"},
		{name: "platform image", registry: "127.0.0.1:1", image: "127.0.0.1:1/default/offline-app:gen-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "offline-app", Namespace: "default", Generation: 1},
				Spec: appv1alpha1.AppSpec{
					Type:  appv1alpha1.TypeWebService,
					Tier:  "pro",
					Image: tc.image,
					Disk:  &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10},
				},
			}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
			r := &AppReconciler{
				Client:            cl,
				Scheme:            scheme,
				Registry:          tc.registry,
				BackupHelperImage: helper,
			}
			resolveDiskOwnerPasses(t, r, app, tc.image, "", false)
			if app.Status.Disk != nil && app.Status.Disk.Owner != nil {
				t.Fatalf("expected nil disk owner when HTTPClient is nil, got %+v", app.Status.Disk.Owner)
			}
		})
	}
}
