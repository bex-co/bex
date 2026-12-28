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
	"context"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/event"

	"github.com/bex-co/bex/lego/operator/internal/registry"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// layerRegistry is every registry host at once, in process. Each repository
// holds one image, and its layer is not sent until the test lets it go.
type layerRegistry struct {
	blobs    map[string][]byte // the manifest, config and layer, by digest
	manifest string
	layer    string
	refuse   bool // answer the layer with 403

	mu      sync.Mutex
	held    map[string]chan struct{} // repository -> closed once its layer may go
	reading map[string]int           // repository -> layer reads in flight
	reads   map[string]int           // repository -> layer reads so far
	peak    int                      // the most layer reads at once
}

// newLayerRegistry serves an image that runs as the named user app, 1000:1000,
// and holds the layers of the repositories in held until the test ends or
// letGo.
func newLayerRegistry(t testing.TB, held ...string) *layerRegistry {
	t.Helper()
	layer, layerDigest := buildDiskOwnershipTestLayer(t, map[string]string{"etc/passwd": "app:x:1000:1000::/app:/bin/sh\n"})
	manifest, config := diskOwnershipImage(t, "app", "application/vnd.oci.image.layer.v1.tar+gzip", layer)
	reg := &layerRegistry{
		blobs:    map[string][]byte{blobDigest(manifest): manifest, blobDigest(config): config, layerDigest: layer},
		manifest: blobDigest(manifest),
		layer:    layerDigest,
		held:     map[string]chan struct{}{},
		reading:  map[string]int{},
		reads:    map[string]int{},
	}
	for _, repo := range held {
		reg.held[repo] = make(chan struct{})
		t.Cleanup(func() { reg.letGo(repo) })
	}
	return reg
}

func (reg *layerRegistry) letGo(repo string) {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if held := reg.held[repo]; held != nil {
		close(held)
		reg.held[repo] = nil
	}
}

func (reg *layerRegistry) RoundTrip(req *http.Request) (*http.Response, error) {
	repo, digest, isBlob := strings.Cut(strings.TrimPrefix(req.URL.Path, "/v2/"), "/blobs/")
	if !isBlob {
		digest = reg.manifest // by tag or by digest
	}
	status := http.StatusOK
	if digest == reg.layer {
		if reg.refuse {
			status = http.StatusForbidden
		}
		if err := reg.sendLayer(req.Context(), repo); err != nil {
			return nil, err
		}
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/vnd.oci.image.manifest.v1+json"}},
		Body:       io.NopCloser(bytes.NewReader(reg.blobs[digest])),
		Request:    req,
	}, nil
}

func (reg *layerRegistry) sendLayer(ctx context.Context, repo string) error {
	reg.mu.Lock()
	held := reg.held[repo]
	reg.reads[repo]++
	reg.reading[repo]++
	total := 0
	for _, n := range reg.reading {
		total += n
	}
	reg.peak = max(reg.peak, total)
	reg.mu.Unlock()
	defer func() {
		reg.mu.Lock()
		reg.reading[repo]--
		reg.mu.Unlock()
	}()
	if held == nil {
		return nil
	}
	select {
	case <-held:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// isReading reports how many reads of repo's layer are in flight.
func (reg *layerRegistry) isReading(repo string) int {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	return reg.reading[repo]
}

func (reg *layerRegistry) readCount(repo string) int {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	return reg.reads[repo]
}

const testOwnRegistry = "zot.test:5000"

// imageUserReconciler reconciles apps against reg, with a wake channel as
// SetupWithManager makes it.
func imageUserReconciler(reg *layerRegistry, apps ...client.Object) *AppReconciler {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	return &AppReconciler{
		Client: fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&appv1alpha1.App{}).WithObjects(apps...).Build(),
		Scheme: scheme, Mode: ModeKubernetes, Registry: testOwnRegistry, HTTPClient: &http.Client{Transport: reg},
		BackupHelperImage: "ghcr.io/bex-co/bex@sha256:" + strings.Repeat("a", 64),
		appWoken:          make(chan event.GenericEvent, buildSlotWakeBuffer),
	}
}

// newDiskApp is a background worker with a new disk. An empty host makes it one
// whose image bex built.
func newDiskApp(workspace, name, host string) *appv1alpha1.App {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: workspace, Generation: 1, UID: types.UID("uid-" + name),
			Labels: map[string]string{labelWorkspace: workspace},
		},
		Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeBackgroundWorker, Tier: "starter",
			Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 1},
		},
	}
	if host == "" {
		app.Spec.Repo = "https://github.com/acme/" + name
	} else {
		app.Spec.Image = host + "/" + name + ":v1"
	}
	return app
}

// diskAppImage is the pinned image of app that a deploy resolves the user of,
// and its repository.
func diskAppImage(reg *layerRegistry, app *appv1alpha1.App) (image, repo string) {
	if app.Spec.Image == "" {
		repo = appIdentity(app).Repo()
		return testOwnRegistry + "/" + repo + "@" + reg.manifest, repo
	}
	host, rest, _ := strings.Cut(strings.TrimSuffix(app.Spec.Image, ":v1"), "/")
	return host + "/" + rest + "@" + reg.manifest, rest
}

// resolveDiskOwnerPass is one pass's resolution of app's disk owner.
func resolveDiskOwnerPass(t *testing.T, r *AppReconciler, app *appv1alpha1.App, image string) (held bool) {
	t.Helper()
	_, held, err := r.reconcileDiskOwnerBeforeDispatch(t.Context(), app, image, "", false)
	if err != nil {
		t.Errorf("%s: %v", app.Name, err)
	}
	return held
}

func runningImageUserRead(t *testing.T, r *AppReconciler, app *appv1alpha1.App) *imageUserRead {
	t.Helper()
	v, ok := r.imageUserReads.Load(client.ObjectKeyFromObject(app))
	if !ok {
		t.Fatalf("%s has no read of its image's user", app.Name)
	}
	return v.(*imageUserRead)
}

// Both App workers stay free while two reads of an image's user last, whoever
// the images belong to and whether bex built them.
func TestImageUserReadsLeaveTheWorkersFree(t *testing.T) {
	for name, apps := range map[string][]*appv1alpha1.App{
		"one workspace, images bex built":  {newDiskApp("tea-a", "one", ""), newDiskApp("tea-a", "two", "")},
		"two workspaces, external images":  {newDiskApp("tea-a", "one", "one.example"), newDiskApp("tea-b", "two", "two.example")},
		"one workspace, one image of each": {newDiskApp("tea-a", "one", "one.example"), newDiskApp("tea-a", "two", "")},
	} {
		t.Run(name, func(t *testing.T) {
			other := newDiskApp("tea-c", "other", "other.example")
			other.Spec.Disk = nil
			var repos []string
			for _, app := range apps {
				_, repo := diskAppImage(&layerRegistry{}, app)
				repos = append(repos, repo)
			}
			var workers sync.WaitGroup
			t.Cleanup(workers.Wait) // once the registry's own cleanup has let the layers go
			reg := newLayerRegistry(t, repos...)
			r := imageUserReconciler(reg, apps[0], apps[1], other)

			passes := make(chan func(), 3)
			for _, app := range apps {
				image, _ := diskAppImage(reg, app)
				passes <- func() {
					if !resolveDiskOwnerPass(t, r, app, image) {
						t.Errorf("%s's deploy went on without its image's user", app.Name)
					}
				}
			}
			done := make(chan error, 1)
			passes <- func() {
				_, err := r.Reconcile(t.Context(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(other)})
				done <- err
			}
			close(passes)
			for range 2 {
				workers.Go(func() {
					for pass := range passes {
						pass()
					}
				})
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("another App waited for the reads to end")
			}
		})
	}
}

// Reads run maxImageUserReads at a time and one for each workspace, so a
// workspace with many of them never holds every place. The rest wait in line.
func TestImageUserReadsShareTheirPlaces(t *testing.T) {
	apps := []*appv1alpha1.App{
		newDiskApp("tea-a", "a1", ""), newDiskApp("tea-a", "a2", ""), newDiskApp("tea-a", "a3", "a.example"),
		newDiskApp("tea-b", "b1", ""), newDiskApp("tea-c", "c1", "c.example"),
	}
	repos := map[string]string{}
	for _, app := range apps {
		_, repos[app.Name] = diskAppImage(&layerRegistry{}, app)
	}
	reg := newLayerRegistry(t, slices.Collect(maps.Values(repos))...)
	r := imageUserReconciler(reg)
	g := NewWithT(t)
	start := func(app *appv1alpha1.App) {
		image, _ := diskAppImage(reg, app)
		if !resolveDiskOwnerPass(t, r, app, image) {
			t.Fatalf("%s's deploy went on without its image's user", app.Name)
		}
	}
	reading := func(name string) func() int { return func() int { return reg.isReading(repos[name]) } }

	start(apps[0])
	g.Eventually(reading("a1"), 5*time.Second).Should(Equal(1))
	start(apps[1])
	start(apps[2])
	start(apps[3])
	g.Eventually(reading("b1"), 5*time.Second).Should(Equal(1), "another workspace's read waited behind the first one's")
	start(apps[4])
	g.Consistently(func() int {
		return reg.isReading(repos["a2"]) + reg.isReading(repos["a3"]) + reg.isReading(repos["c1"])
	}, 200*time.Millisecond).
		Should(BeZero(), "more reads ran than there are places")

	reg.letGo(repos["a1"])
	g.Eventually(reading("c1"), 5*time.Second).Should(Equal(1), "the read next in line did not start")
	for _, app := range apps {
		reg.letGo(repos[app.Name])
	}
	for _, app := range apps {
		awaitImageUserRead(t, runningImageUserRead(t, r, app))
		image, _ := diskAppImage(reg, app)
		if resolveDiskOwnerPass(t, r, app, image) {
			t.Fatalf("%s is still held after its read ended", app.Name)
		}
		assertResolvedDiskOwner(t, app, 1000, 1000)
	}
	if reg.peak != maxImageUserReads {
		t.Errorf("%d layer reads ran at once, want %d", reg.peak, maxImageUserReads)
	}
}

// A deploy stays open while its image's user is read, starts no second read,
// and goes on in the pass that the read's end wakes.
func TestADeployWaitsForItsImageUserRead(t *testing.T) {
	app := newDiskApp("tea-a", "waits", "one.example")
	key := client.ObjectKeyFromObject(app)
	reg := newLayerRegistry(t, "waits")
	r := imageUserReconciler(reg, app)
	pass := func() ctrl.Result {
		t.Helper()
		res, err := r.Reconcile(t.Context(), ctrl.Request{NamespacedName: key})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	var res ctrl.Result
	for range 4 {
		res = pass()
	}
	live := liveApp(t, r.Client, key)
	ready := meta.FindStatusCondition(live.Status.Conditions, appv1alpha1.ConditionReady)
	if live.Status.Phase != appv1alpha1.PhaseDeploying || ready == nil || ready.Reason != "Deploying" || live.Status.RegistryWait != nil {
		t.Fatalf("during the read: phase %q Ready %+v registryWait %+v, want an ordinary Deploying", live.Status.Phase, ready, live.Status.RegistryWait)
	}
	if res.RequeueAfter < imageRegistryRetryMax {
		t.Errorf("requeue after %v, want none before a failed read's longest retry (%v)", res.RequeueAfter, imageRegistryRetryMax)
	}
	NewWithT(t).Eventually(func() int { return reg.isReading("waits") }, 5*time.Second).Should(Equal(1))

	reg.letGo("waits")
	select {
	case wake := <-r.appWoken:
		if client.ObjectKeyFromObject(wake.Object) != key {
			t.Fatalf("woke %s, want %s", client.ObjectKeyFromObject(wake.Object), key)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the read's end did not wake its App")
	}
	pass()
	var dep appsv1.Deployment
	if err := r.Get(t.Context(), key, &dep); err != nil {
		t.Fatalf("the woken pass did not dispatch: %v", err)
	}
	assertDiskChownInitContainer(t, &dep, r.BackupHelperImage, []string{"/disk-chown", "--uid", "1000", "--gid", "1000", "/disk"}, false)
	if got := reg.readCount("waits"); got != 1 {
		t.Errorf("the layer was read %d times, want once", got)
	}
}

// A pass that cannot store the answer leaves it for the next one.
func TestAnImageUserReadIsKeptUntilStatusHoldsIt(t *testing.T) {
	app := newDiskApp("tea-a", "kept", "one.example")
	reg := newLayerRegistry(t)
	r := imageUserReconciler(reg)
	image, repo := diskAppImage(reg, app)
	resolveDiskOwnerPasses(t, r, app.DeepCopy(), image, "", false)
	resolveDiskOwnerPasses(t, r, app, image, "", false)
	assertResolvedDiskOwner(t, app, 1000, 1000)
	if got := reg.readCount(repo); got != 1 {
		t.Errorf("the layer was read %d times, want once", got)
	}
	resolveDiskOwnerPasses(t, r, app, image, "", false)
	if _, kept := r.imageUserReads.Load(client.ObjectKeyFromObject(app)); kept {
		t.Error("the read was kept after status held its answer")
	}
}

// A read that no longer answers for its App is stopped, which frees its place,
// and its answer is not used.
func TestAnOutrunImageUserReadIsStopped(t *testing.T) {
	for name, outrun := range map[string]func(t *testing.T, r *AppReconciler, reg *layerRegistry, app *appv1alpha1.App){
		"the App deploys another image": func(t *testing.T, r *AppReconciler, reg *layerRegistry, app *appv1alpha1.App) {
			app.Spec.Image = "one.example/newer:v1"
			app.Generation++
			image, _ := diskAppImage(reg, app)
			resolveDiskOwnerPasses(t, r, app, image, "", false)
			if got := app.Status.Disk.Owner.Image; got != image {
				t.Errorf("the owner is %s's, want %s's", got, image)
			}
		},
		"the App deploys an image that needs no read": func(t *testing.T, r *AppReconciler, reg *layerRegistry, app *appv1alpha1.App) {
			app.Spec.Image = "one.example/numeric:v1"
			app.Generation++
			image, _ := diskAppImage(reg, app)
			if _, held, err := r.reconcileDiskOwnerBeforeDispatch(t.Context(), app, image, "1001:1001", true); err != nil || held {
				t.Fatalf("held = %v, err = %v", held, err)
			}
			assertResolvedDiskOwner(t, app, 1001, 1001)
		},
		"the release's tag names another image now": func(t *testing.T, r *AppReconciler, _ *layerRegistry, app *appv1alpha1.App) {
			moved := "one.example/outrun@sha256:" + strings.Repeat("b", 64)
			if !resolveDiskOwnerPass(t, r, app, moved) {
				t.Error("the release went on with the read of another image still running")
			}
		},
		"the App deploys the image again": func(t *testing.T, r *AppReconciler, reg *layerRegistry, app *appv1alpha1.App) {
			app.Generation++
			image, _ := diskAppImage(reg, app)
			if !resolveDiskOwnerPass(t, r, app, image) {
				t.Error("the new release went on with the old one's read still running")
			}
		},
		"the App is suspended": func(t *testing.T, r *AppReconciler, reg *layerRegistry, app *appv1alpha1.App) {
			app.Spec.Suspended = true
			image, _ := diskAppImage(reg, app)
			if resolveDiskOwnerPass(t, r, app, image) {
				t.Error("a suspended App waits for a read")
			}
		},
		"the App is gone": func(t *testing.T, r *AppReconciler, _ *layerRegistry, app *appv1alpha1.App) {
			if _, err := r.Reconcile(t.Context(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(app)}); err != nil {
				t.Fatal(err)
			}
		},
		"another App takes its name": func(t *testing.T, r *AppReconciler, reg *layerRegistry, app *appv1alpha1.App) {
			app.UID = "uid-another"
			image, _ := diskAppImage(reg, app)
			if !resolveDiskOwnerPass(t, r, app, image) {
				t.Error("the new App went on with the old one's read still running")
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			app := newDiskApp("tea-a", "outrun", "one.example")
			reg := newLayerRegistry(t, "outrun")
			r := imageUserReconciler(reg)
			image, _ := diskAppImage(reg, app)
			resolveDiskOwnerPass(t, r, app, image)
			read := runningImageUserRead(t, r, app)
			NewWithT(t).Eventually(func() int { return reg.isReading("outrun") }, 5*time.Second).Should(Equal(1))

			outrun(t, r, reg, app)
			awaitImageUserRead(t, read)
			if v, ok := r.imageUserReads.Load(client.ObjectKeyFromObject(app)); ok && v == read {
				t.Error("the outrun read is still the App's")
			}
		})
	}
}

// A manager that restarts during a read starts it again and finishes the deploy.
func TestAnImageUserReadStartsAgainAfterARestart(t *testing.T) {
	app := newDiskApp("tea-a", "restarted", "one.example")
	key := client.ObjectKeyFromObject(app)
	reg := newLayerRegistry(t, "restarted")
	before := imageUserReconciler(reg, app)
	for range 3 {
		if _, err := before.Reconcile(t.Context(), ctrl.Request{NamespacedName: key}); err != nil {
			t.Fatal(err)
		}
	}
	runningImageUserRead(t, before, app)

	reg.letGo("restarted")
	after := imageUserReconciler(reg)
	after.Client = before.Client
	reconcilePasses(t, after, app, 1)
	var dep appsv1.Deployment
	if err := after.Get(t.Context(), key, &dep); err != nil {
		t.Fatalf("the deploy did not go on: %v", err)
	}
	assertDiskChownInitContainer(t, &dep, after.BackupHelperImage, []string{"/disk-chown", "--uid", "1000", "--gid", "1000", "/disk"}, false)
}

// A registry that refuses the layer ends the deploy on that one read.
func TestARefusedImageUserReadFailsTheDeployOnce(t *testing.T) {
	app := newDiskApp("tea-a", "refused", "one.example")
	reg := newLayerRegistry(t)
	reg.refuse = true
	r := imageUserReconciler(reg, app)
	reconcilePasses(t, r, app, 4)
	live := liveApp(t, r.Client, client.ObjectKeyFromObject(app))
	ready := meta.FindStatusCondition(live.Status.Conditions, appv1alpha1.ConditionReady)
	if live.Status.Phase != appv1alpha1.PhaseFailed || ready == nil || ready.Reason != appv1alpha1.ReasonImagePullFailed {
		t.Fatalf("phase %q Ready %+v, want Failed under %s", live.Status.Phase, ready, appv1alpha1.ReasonImagePullFailed)
	}
	if got := reg.readCount("refused"); got != 1 {
		t.Errorf("the layer was read %d times, want once", got)
	}
}

// A read that panics fails like any other and gives its places back.
func TestAPanickingImageUserReadIsAFailedRead(t *testing.T) {
	r := &AppReconciler{}
	for range maxImageUserReads + 1 {
		if _, err := r.readImageUserInTurn(t.Context(), "tea-a", func(context.Context) (registry.ImageUser, error) { panic("bad layer") }); err == nil {
			t.Fatal("the read did not fail")
		}
	}
}
