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

package build

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/registry"
)

// The native push against the pinned Zot and skopeo, under the operator's own
// registry configuration (w8-routine/m985/t003): its htpasswd, the per-App
// ACL from EnsureCredsFor, and hydrateBlobOnRead off. Docker runs both.
//
// One synthetic base layer stands for the common base. The operator seeds the
// platform's copy of it from an upstream registry, links it into an App's
// repository after that App's build is created, and the push phase's own
// script then copies the image as the App. Zot's log says which blobs each
// push uploaded.
func TestNativePushSendsOnlyItsOwnLayersOnceThePlatformBaseIsLinked(t *testing.T) {
	if os.Getenv("BEX_TEST_ZOT") != "1" {
		t.Skip("set BEX_TEST_ZOT=1 to push to the pinned Zot with the pinned skopeo in Docker")
	}
	ctx := context.Background()
	dir := t.TempDir()
	zot := startOperatorZot(t, dir, "web-a", "web-b", "web-c")

	base := randomLayer(t, "base")
	shared := randomLayer(t, "shared") // in the images of A and B, only ever pushed by them
	upstream := serveUpstream(t, ociImage(t, base))
	if seeded, err := registry.SeedPlatformBase(ctx, http.DefaultClient, upstream, http.DefaultClient, zot.host, zot.builderAuth); err != nil || !seeded {
		t.Fatalf("seed the platform base = %v, %v", seeded, err)
	}

	link := func(app, image string) (int, error) {
		return registry.LinkPlatformBase(ctx, http.DefaultClient, zot.host, zot.builderAuth, image, zot.repo(app))
	}
	if n, err := link("web-a", upstream); err != nil || n != 1 {
		t.Fatalf("link into web-a = %d, %v", n, err)
	}
	imageA := ociImage(t, base, shared, randomLayer(t, "a"))
	zot.push(t, dir, "web-a", imageA)

	if n, err := link("web-b", upstream); err != nil || n != 1 {
		t.Fatalf("link into web-b = %d, %v", n, err)
	}
	imageB := ociImage(t, base, shared, randomLayer(t, "b"))
	zot.push(t, dir, "web-b", imageB)

	// The fallback: no platform copy of this pin, so nothing is linked and the
	// push uploads the base itself.
	other := upstream[:len(upstream)-64] + strings.Repeat("0", 64)
	if n, err := link("web-c", other); err == nil || n != 0 {
		t.Fatalf("link without a platform copy = %d, %v; want an error and nothing linked", n, err)
	}
	imageC := ociImage(t, base, randomLayer(t, "c"))
	zot.push(t, dir, "web-c", imageC)

	uploads := zot.uploads(t)
	if got, want := uploads[zot.repo("web-b")], imageB.ownBlobs(); !maps.Equal(got, want) {
		t.Errorf("web-b's first push uploaded %v, want only its own layers and config %v", got, want)
	}
	if !uploads[zot.repo("web-b")][shared.digest] {
		t.Error("web-b's push linked a layer only web-a's repository held; it must upload it")
	}
	if got, want := uploads[zot.repo("web-a")], imageA.ownBlobs(); !maps.Equal(got, want) {
		t.Errorf("web-a's first push uploaded %v, want %v", got, want)
	}
	if got, want := uploads[zot.repo("web-c")], imageC.allBlobs(); !maps.Equal(got, want) {
		t.Errorf("web-c's push without a platform copy uploaded %v, want every blob %v", got, want)
	}

	// Only the builder reads the platform's copy.
	tag, _ := registry.PlatformBaseTag(upstream, registry.DefaultPlatform)
	req, _ := http.NewRequest(http.MethodGet, "http://"+zot.host+"/v2/"+registry.PlatformBaseRepository+"/manifests/"+tag, nil)
	req.Header.Set("Authorization", zot.appAuth["web-b"])
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("an App's credential on the platform's copy of the base answered %d, want 403", resp.StatusCode)
	}
}

// A static site's carrier is the pinned busybox's layer under the site
// (w37/m1138), and the platform repository keeps busybox beside the common
// base, so the carrier's first push sends only the layers its build made
// (w37/m1139). Which base is linked is NativeImageBase's choice for the
// site's own options; the synthetic upstreams stand for the two pins.
func TestStaticCarrierPushSendsOnlyItsOwnLayersOnceBusyboxIsLinked(t *testing.T) {
	if os.Getenv("BEX_TEST_ZOT") != "1" {
		t.Skip("set BEX_TEST_ZOT=1 to push to the pinned Zot with the pinned skopeo in Docker")
	}
	ctx := context.Background()
	dir := t.TempDir()
	zot := startOperatorZot(t, dir, "site-a", "site-b", "site-c")

	busybox := randomLayer(t, "busybox")
	pins := map[string]string{
		nativeCommonBase:    serveUpstream(t, ociImage(t, randomLayer(t, "common"))),
		nativePreparerImage: serveUpstream(t, ociImage(t, busybox)),
	}
	for _, image := range NativeImageBases() {
		if seeded, err := registry.SeedPlatformBase(ctx, http.DefaultClient, pins[image], http.DefaultClient, zot.host, zot.builderAuth); err != nil || !seeded {
			t.Fatalf("seed the platform copy of %s = %v, %v", image, seeded, err)
		}
	}
	base := pins[NativeImageBase(carrierOptions("dist"))]
	carrier := func(site string) testImage {
		return ociImage(t, busybox, randomLayer(t, site+"-workdir"), randomLayer(t, site+"-out"))
	}

	if n, err := registry.LinkPlatformBase(ctx, http.DefaultClient, zot.host, zot.builderAuth, base, zot.repo("site-a")); err != nil || n != 1 {
		t.Fatalf("link into site-a = %d, %v", n, err)
	}
	imageA := carrier("site-a")
	start := time.Now()
	zot.push(t, dir, "site-a", imageA)
	t.Logf("site-a's first push, busybox linked: %s", time.Since(start).Round(time.Millisecond))

	// No platform copy of this pin: nothing is linked, and the push uploads
	// busybox itself.
	other := base[:len(base)-64] + strings.Repeat("0", 64)
	if n, err := registry.LinkPlatformBase(ctx, http.DefaultClient, zot.host, zot.builderAuth, other, zot.repo("site-b")); err == nil || n != 0 {
		t.Fatalf("link without a platform copy = %d, %v; want an error and nothing linked", n, err)
	}
	imageB := carrier("site-b")
	zot.push(t, dir, "site-b", imageB)

	// A refused mount: an App's own credential cannot read the platform's
	// copy, so Zot links nothing, and the push uploads busybox and succeeds.
	if n, err := registry.LinkPlatformBase(ctx, http.DefaultClient, zot.host, zot.appAuth["site-c"], base, zot.repo("site-c")); err == nil || n != 0 {
		t.Fatalf("a link with the App's own credential = %d, %v; want it refused", n, err)
	}
	imageC := carrier("site-c")
	zot.push(t, dir, "site-c", imageC)

	uploads := zot.uploads(t)
	if got, want := uploads[zot.repo("site-a")], imageA.ownBlobs(); !maps.Equal(got, want) {
		t.Errorf("site-a's first push uploaded %v, want only the layers its build made and its config %v", got, want)
	}
	if got, want := uploads[zot.repo("site-b")], imageB.allBlobs(); !maps.Equal(got, want) {
		t.Errorf("site-b's push without a platform copy uploaded %v, want every blob %v", got, want)
	}
	if got, want := uploads[zot.repo("site-c")], imageC.allBlobs(); !maps.Equal(got, want) {
		t.Errorf("site-c's push after a refused mount uploaded %v, want every blob %v", got, want)
	}
}

// The snapshot commit Jobs' user does on every sandbox's snapshot repository
// what a save does (upload blobs, tag, retag, delete its pending tag), in a
// workspace with a pattern of its own and in one without, and writes nowhere
// else: not an App's image or build cache, nor the platform's own images.
func TestSnapshotCommitterActsOnSnapshotRepositoriesOnly(t *testing.T) {
	if os.Getenv("BEX_TEST_ZOT") != "1" {
		t.Skip("set BEX_TEST_ZOT=1 to push to the pinned Zot with the pinned skopeo in Docker")
	}
	zot := startOperatorZot(t, t.TempDir(), "web")
	image := ociImage(t, randomLayer(t, "disk"))

	zot.expect(t, zot.committerAuth, http.MethodGet, "/v2/", "", nil, http.StatusOK) // nerdctl login
	for _, repo := range []string{
		"snapshots/" + zot.workspace + "-sandbox/sbx-1-sandbox",    // the workspace has its own pattern
		"snapshots/tea-d4m985zot00000000001-sandbox/sbx-2-sandbox", // snapshots/** alone matches
	} {
		zot.save(t, zot.committerAuth, repo, image, "pending-snap-gen1", "snap-gen1", "snap-gen1")
		zot.expect(t, zot.committerAuth, http.MethodGet, "/v2/"+repo+"/manifests/pending-snap-gen1", "", nil, http.StatusOK)
		zot.expect(t, zot.committerAuth, http.MethodDelete, "/v2/"+repo+"/manifests/pending-snap-gen1", "", nil, http.StatusAccepted)
		zot.expect(t, zot.committerAuth, http.MethodGet, "/v2/"+repo+"/manifests/snap-gen1", "", nil, http.StatusOK)
	}

	app := identity.ForApp("web", zot.workspace)
	for _, repo := range []string{app.Repo(), app.CacheRepo(), registry.PlatformBaseRepository, "bex-cnb-builder"} {
		zot.save(t, zot.builderAuth, repo, image, "rev-1")
		if repo != "bex-cnb-builder" { // every authenticated user reads the shared builder
			zot.refusesReads(t, zot.committerAuth, repo, "rev-1")
		}
		zot.refusesWrites(t, zot.committerAuth, repo, image, "rev-1")
	}
}

// kpack's controller publishes the shared builder image as its own user: it
// pushes the image, moves its tag and nothing more, an App's build reads it,
// and no other repository answers that user.
func TestKpackBuilderUserPushesTheSharedBuilderOnly(t *testing.T) {
	if os.Getenv("BEX_TEST_ZOT") != "1" {
		t.Skip("set BEX_TEST_ZOT=1 to push to the pinned Zot with the pinned skopeo in Docker")
	}
	zot := startOperatorZot(t, t.TempDir(), "web")
	const builder = "bex-cnb-builder"
	first, second := ociImage(t, randomLayer(t, "builder-1")), ociImage(t, randomLayer(t, "builder-2"))

	zot.save(t, zot.kpackAuth, builder, first, "latest")
	zot.save(t, zot.kpackAuth, builder, second, "latest")
	zot.expect(t, zot.kpackAuth, http.MethodGet, "/v2/"+builder+"/manifests/latest", "", nil, http.StatusOK)
	zot.expect(t, zot.kpackAuth, http.MethodDelete, "/v2/"+builder+"/manifests/"+second.manifest.digest, "", nil, http.StatusForbidden)
	zot.expect(t, zot.appAuth["web"], http.MethodGet, "/v2/"+builder+"/manifests/latest", "", nil, http.StatusOK)
	zot.refusesWrites(t, zot.appAuth["web"], builder, second, "latest")

	app := identity.ForApp("web", zot.workspace)
	for _, repo := range []string{app.Repo(), app.CacheRepo(), registry.PlatformBaseRepository, "snapshots/" + zot.workspace + "-sandbox/sbx-1-sandbox"} {
		zot.save(t, zot.builderAuth, repo, first, "rev-1")
		zot.refusesReads(t, zot.kpackAuth, repo, "rev-1")
		zot.refusesWrites(t, zot.kpackAuth, repo, first, "rev-1")
	}
}

type operatorZot struct {
	name, host    string
	builderAuth   string
	committerAuth string            // the snapshot commit Jobs' user
	kpackAuth     string            // kpack's controller
	appAuth       map[string]string // App → Basic header
	workspace     string
}

func (z *operatorZot) repo(app string) string { return identity.ForApp(app, z.workspace).Repo() }

const ociManifestType = "application/vnd.oci.image.manifest.v1+json"

// send answers a request's status and Location as auth's user.
func (z *operatorZot) send(t *testing.T, auth, method, target, contentType string, body []byte) (int, string) {
	t.Helper()
	if strings.HasPrefix(target, "/") {
		target = "http://" + z.host + target
	}
	req, err := http.NewRequest(method, target, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", auth)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location")
}

func (z *operatorZot) expect(t *testing.T, auth, method, path, contentType string, body []byte, want int) {
	t.Helper()
	if got, _ := z.send(t, auth, method, path, contentType, body); got != want {
		t.Errorf("%s %s = %d, want %d", method, path, got, want)
	}
}

// save pushes image to repo under each of tags as auth's user.
func (z *operatorZot) save(t *testing.T, auth, repo string, image testImage, tags ...string) {
	t.Helper()
	for _, blob := range append([]testBlob{image.config}, image.layers...) {
		status, upload := z.send(t, auth, http.MethodPost, "/v2/"+repo+"/blobs/uploads/", "", nil)
		if status != http.StatusAccepted {
			t.Fatalf("start an upload to %s = %d, want 202", repo, status)
		}
		if status, _ = z.send(t, auth, http.MethodPut, upload+"?digest="+url.QueryEscape(blob.digest), "application/octet-stream", blob.data); status != http.StatusCreated {
			t.Fatalf("upload to %s = %d, want 201", repo, status)
		}
	}
	for _, tag := range tags {
		z.expect(t, auth, http.MethodPut, "/v2/"+repo+"/manifests/"+tag, ociManifestType, image.manifest.data, http.StatusCreated)
	}
}

func (z *operatorZot) refusesReads(t *testing.T, auth, repo, tag string) {
	t.Helper()
	z.expect(t, auth, http.MethodGet, "/v2/"+repo+"/manifests/"+tag, "", nil, http.StatusForbidden)
	z.expect(t, auth, http.MethodGet, "/v2/"+repo+"/tags/list", "", nil, http.StatusForbidden)
}

// refusesWrites tries to upload to repo, move tag and delete image, which repo
// holds under tag.
func (z *operatorZot) refusesWrites(t *testing.T, auth, repo string, image testImage, tag string) {
	t.Helper()
	z.expect(t, auth, http.MethodPost, "/v2/"+repo+"/blobs/uploads/", "", nil, http.StatusForbidden)
	z.expect(t, auth, http.MethodPut, "/v2/"+repo+"/manifests/"+tag, ociManifestType, image.manifest.data, http.StatusForbidden)
	z.expect(t, auth, http.MethodDelete, "/v2/"+repo+"/manifests/"+image.manifest.digest, "", nil, http.StatusForbidden)
}

// startOperatorZot runs the pinned Zot with the config and htpasswd the
// operator writes for apps (EnsureCredsFor) and for sandbox snapshots, the
// workspace's own included, beside the two entries scripts/registry-secrets.sh
// writes.
func startOperatorZot(t *testing.T, dir string, apps ...string) *operatorZot {
	t.Helper()
	ctx := context.Background()
	builderPassword, kpackPassword := "builder-"+randomHex(t, 8), "kpack-"+randomHex(t, 8)
	var htpasswd strings.Builder
	for _, entry := range [][2]string{{"bex-builder", builderPassword}, {"bex-kpack-builder", kpackPassword}} {
		hash, err := bcrypt.GenerateFromPassword([]byte(entry[1]), bcrypt.MinCost)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&htpasswd, "%s:%s\n", entry[0], hash)
	}
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "bex-registry", Name: "zot-htpasswd"},
		Data:       map[string][]byte{"htpasswd": []byte(htpasswd.String())},
	}).Build()
	const registryHost = "zot.bex-registry.svc:5000"
	creds := &registry.Creds{Client: cl, ZotNamespace: "bex-registry", HTPasswdName: "zot-htpasswd", ConfigName: "zot-config", Registry: registryHost}
	z := &operatorZot{
		name:        fmt.Sprintf("bex-m985-zot-%d", time.Now().UnixNano()),
		builderAuth: basicAuth("bex-builder", builderPassword),
		kpackAuth:   basicAuth("bex-kpack-builder", kpackPassword),
		appAuth:     map[string]string{},
		workspace:   "tea-d4m985zot00000000000",
	}
	for _, app := range apps {
		id := identity.ForApp(app, z.workspace)
		if err := creds.EnsureCredsFor(ctx, id, "apps"); err != nil {
			t.Fatalf("EnsureCredsFor %s: %v", app, err)
		}
		var pull corev1.Secret
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "apps", Name: id.PullSecretName()}, &pull); err != nil {
			t.Fatal(err)
		}
		user, password, ok := registry.BasicAuthFromDockerConfig(pull.Data[corev1.DockerConfigJsonKey], registryHost)
		if !ok {
			t.Fatalf("no credential for %s", app)
		}
		z.appAuth[app] = basicAuth(user, password)
	}
	creds.SandboxMeterUsers = true
	if err := creds.EnsureSnapshotCreds(ctx, z.workspace+"-sandbox"); err != nil {
		t.Fatal(err)
	}
	if err := creds.EnsureSandboxMeterCreds(ctx); err != nil {
		t.Fatal(err)
	}
	var sandbox corev1.Secret
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "bex-registry", Name: registry.SandboxMeterSecretName}, &sandbox); err != nil {
		t.Fatal(err)
	}
	z.committerAuth = basicAuth(string(sandbox.Data[registry.SandboxCommitterUserKey]), string(sandbox.Data[registry.SandboxCommitterPasswordKey]))
	for name, key := range map[string]string{"zot-config": "config.json", "zot-htpasswd": "htpasswd"} {
		var sec corev1.Secret
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "bex-registry", Name: name}, &sec); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, key), sec.Data[key], 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// docker run prints its pull progress, digests included, into the output
	// push reads: pull the push image here, and push runs it with --pull never.
	if out, err := exec.Command("docker", "pull", "-q", defaultPushImage).CombinedOutput(); err != nil {
		t.Fatalf("pull %s: %v\n%s", defaultPushImage, err, out)
	}
	if out, err := exec.Command("docker", "run", "-d", "--rm", "--name", z.name, "-p", "127.0.0.1::5000",
		"-v", filepath.Join(dir, "config.json")+":/etc/zot/config.json:ro",
		"-v", filepath.Join(dir, "htpasswd")+":/secret/htpasswd:ro",
		testZotImage).CombinedOutput(); err != nil {
		t.Fatalf("start zot: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", z.name).Run() })
	port, err := exec.Command("docker", "port", z.name, "5000/tcp").Output()
	if err != nil {
		t.Fatal(err)
	}
	first := strings.TrimSpace(strings.Split(string(port), "\n")[0])
	z.host = "localhost:" + first[strings.LastIndex(first, ":")+1:]
	for range 50 {
		if resp, err := http.Get("http://" + z.host + "/v2/"); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusUnauthorized {
				return z
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("zot at %s did not come up", z.host)
	return nil
}

// push runs the native build's push phase (nativePushNarration, the pinned
// skopeo, the Job's arguments) for app's image, with app's own credential,
// and returns its narration.
func (z *operatorZot) push(t *testing.T, dir, app string, image testImage) string {
	t.Helper()
	work := filepath.Join(dir, app)
	out, state, auth := filepath.Join(work, "output"), filepath.Join(work, "state"), filepath.Join(work, "auth")
	for _, d := range []string{out, state, auth} {
		if err := os.MkdirAll(d, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(d, 0o777); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(out, "image.tar"), image.archive, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, filepath.Base(imageReadyFile)), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, _ := json.Marshal(map[string]any{"auths": map[string]any{
		z.host: map[string]string{"auth": strings.TrimPrefix(z.appAuth[app], "Basic ")},
	}})
	if err := os.WriteFile(filepath.Join(auth, "config.json"), cfg, 0o644); err != nil {
		t.Fatal(err)
	}
	o := Options{Registry: z.host, Name: app, Workspace: z.workspace, Revision: "rev-1", PushSecret: "reg-pull"}
	args := append([]string{"run", "--rm", "--pull", "never", "--network", "host",
		"-v", out + ":" + outputMount + ":ro", "-v", state + ":" + pushStateMount, "-v", auth + ":" + dockerConfigMount + ":ro",
		"-e", "DOCKER_CONFIG=" + dockerConfigMount, "--entrypoint", "sh", defaultPushImage,
		"-c", nativePushNarration, pushContainer,
	}, skopeoCopyArgs(o, "oci-archive:"+outputMount+"/image.tar", "docker://"+o.ImageRef(), "--retry-times", "3")...)
	got, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil || !strings.Contains(string(got), "Uploaded in") {
		t.Fatalf("push of %s: %v\n%s", app, err, got)
	}
	if strings.Contains(string(got), z.host) || strings.Contains(string(got), "sha256:") {
		t.Errorf("the push's log names the registry or a digest:\n%s", got)
	}
	return string(got)
}

// uploads reads Zot's log: the digests each repository's blob uploads
// finished with.
func (z *operatorZot) uploads(t *testing.T) map[string]map[string]bool {
	t.Helper()
	logs, err := exec.Command("docker", "logs", z.name).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]bool{}
	scanner := bufio.NewScanner(bytes.NewReader(logs))
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		var line struct {
			Message    string `json:"message"`
			Method     string `json:"method"`
			Path       string `json:"path"`
			StatusCode int    `json:"statusCode"`
		}
		if json.Unmarshal(scanner.Bytes(), &line) != nil || line.Message != "HTTP API" || line.Method != http.MethodPut || line.StatusCode != http.StatusCreated {
			continue
		}
		u, err := url.Parse(line.Path)
		if err != nil {
			continue
		}
		repo, _, isUpload := strings.Cut(strings.TrimPrefix(u.Path, "/v2/"), "/blobs/uploads/")
		if !isUpload || u.Query().Get("digest") == "" {
			continue
		}
		if out[repo] == nil {
			out[repo] = map[string]bool{}
		}
		out[repo][u.Query().Get("digest")] = true
	}
	if len(out) == 0 {
		t.Fatalf("Zot logged no blob upload:\n%s", logs)
	}
	return out
}

type testBlob struct {
	digest string
	data   []byte
}

func randomLayer(t *testing.T, name string) testBlob {
	t.Helper()
	var raw bytes.Buffer
	tw := tar.NewWriter(&raw)
	content := make([]byte, 256<<10)
	if _, err := rand.Read(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content))}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write(content)
	_ = tw.Close()
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(raw.Bytes())
	_ = zw.Close()
	return blobOf(gz.Bytes())
}

func blobOf(data []byte) testBlob {
	return testBlob{digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data)), data: data}
}

// testImage is a linux/amd64 OCI image: its layers, config and manifest, and
// the OCI archive the buildkit phase would leave for the push.
type testImage struct {
	layers           []testBlob
	config, manifest testBlob
	archive          []byte
}

func ociImage(t *testing.T, layers ...testBlob) testImage {
	t.Helper()
	img := testImage{layers: layers}
	descriptors := make([]map[string]any, 0, len(layers))
	diffIDs := make([]string, 0, len(layers))
	for _, l := range layers {
		descriptors = append(descriptors, map[string]any{"mediaType": "application/vnd.oci.image.layer.v1.tar+gzip", "digest": l.digest, "size": len(l.data)})
		zr, err := gzip.NewReader(bytes.NewReader(l.data))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(zr)
		if err != nil {
			t.Fatal(err)
		}
		diffIDs = append(diffIDs, fmt.Sprintf("sha256:%x", sha256.Sum256(raw)))
	}
	config, _ := json.Marshal(map[string]any{
		"os": "linux", "architecture": "amd64", "config": map[string]any{},
		"rootfs": map[string]any{"type": "layers", "diff_ids": diffIDs},
	})
	img.config = blobOf(config)
	manifest, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": "application/vnd.oci.image.manifest.v1+json",
		"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": img.config.digest, "size": len(config)},
		"layers": descriptors,
	})
	img.manifest = blobOf(manifest)
	index, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": "application/vnd.oci.image.index.v1+json",
		"manifests": []map[string]any{{"mediaType": "application/vnd.oci.image.manifest.v1+json", "digest": img.manifest.digest, "size": len(manifest)}},
	})
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	add := func(name string, data []byte) {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data))}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(data)
	}
	add("oci-layout", []byte(`{"imageLayoutVersion":"1.0.0"}`))
	add("index.json", index)
	for _, b := range append([]testBlob{img.manifest, img.config}, layers...) {
		add("blobs/sha256/"+strings.TrimPrefix(b.digest, "sha256:"), b.data)
	}
	_ = tw.Close()
	img.archive = archive.Bytes()
	return img
}

// ownBlobs are what a push sends when the base, the image's first layer, is
// already in the repository: the other layers and the config.
func (i testImage) ownBlobs() map[string]bool {
	out := map[string]bool{i.config.digest: true}
	for _, l := range i.layers[1:] {
		out[l.digest] = true
	}
	return out
}

func (i testImage) allBlobs() map[string]bool {
	out := i.ownBlobs()
	out[i.layers[0].digest] = true
	return out
}

// serveUpstream serves image anonymously, as ghcr.io serves the common base,
// and returns its pinned reference.
func serveUpstream(t *testing.T, image testImage) string {
	t.Helper()
	const repo = "bex-co/bex-cnb-run"
	blobs := map[string][]byte{image.config.digest: image.config.data}
	for _, l := range image.layers {
		blobs[l.digest] = l.data
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v2/":
		case r.URL.Path == "/v2/"+repo+"/manifests/"+image.manifest.digest:
			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			_, _ = w.Write(image.manifest.data)
		case strings.HasPrefix(r.URL.Path, "/v2/"+repo+"/blobs/") && blobs[strings.TrimPrefix(r.URL.Path, "/v2/"+repo+"/blobs/")] != nil:
			_, _ = w.Write(blobs[strings.TrimPrefix(r.URL.Path, "/v2/"+repo+"/blobs/")])
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://") + "/" + repo + "@" + image.manifest.digest
}

func basicAuth(user, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
}

func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", b)
}
