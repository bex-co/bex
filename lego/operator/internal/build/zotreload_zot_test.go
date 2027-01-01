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
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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

// A new App's ACL is a write to Zot's config.json, and Zot v2.1.22 restarted
// GC, the dedupe pass and scrub on every reload, whatever changed: the App's
// first push then waited in Zot's handlers behind the pass its own grant had
// started, 32.0 s of the 34.9 s a 30-byte static site's push took on
// production (w37/m1139). bex's Zot (deploy/zot) restarts them only when a
// setting they are built from moved (w37/m1146).
//
// The store holds a hundred Apps' builds on the same eight base layers, as
// production's Apps share the common base and busybox. With `dedupe: true`
// each dedupe step for a shared layer holds the store's lock while it goes
// through every repository's copy, and every blob check and upload of a push
// takes that lock too. Once Zot's start-up pass is over, the operator grants
// one more App, the grant reaches Zot as the kubelet projects a Secret (a new
// payload directory and a `..data` swap), and the App pushes a static carrier
// to its new repository. BEX_TEST_ZOT_IMAGE runs the same test on another Zot
// image: on the upstream release it fails and names the tasks each held
// request waited behind.
func TestAFirstPushAfterAnACLWriteWaitsOnNoBackgroundTask(t *testing.T) {
	if os.Getenv("BEX_TEST_ZOT") != "1" {
		t.Skip("set BEX_TEST_ZOT=1 to push to the pinned Zot with the pinned skopeo in Docker")
	}
	dir := t.TempDir()
	z := startReloadingZot(t, dir, cmp.Or(os.Getenv("BEX_TEST_ZOT_IMAGE"), testZotImage), 100, 8)
	z.waitForIdle(t)

	z.grant(t, "site-new")
	narration := z.push(t, dir, "site-new", ociImage(t, randomLayer(t, "busybox"), randomLayer(t, "workdir"), randomLayer(t, "out")))
	uploaded := uploadedIn.FindStringSubmatch(narration)
	if uploaded == nil {
		t.Fatalf("the push's narration has no `Uploaded in`:\n%s", narration)
	}
	took, err := time.ParseDuration(uploaded[1] + "s")
	if err != nil {
		t.Fatal(err)
	}

	lines := z.log(t)
	requests := zotRequests(lines, "/v2/"+z.repo("site-new")+"/")
	if len(requests) == 0 {
		t.Fatal("Zot logged no request of the push")
	}
	var held []string
	longest := time.Duration(0)
	for _, r := range requests {
		longest = max(longest, r.handler)
		if r.handler > 500*time.Millisecond {
			held = append(held, fmt.Sprintf("%s %s %s behind %s", r.method, r.path, r.handler.Round(time.Millisecond), tasksDuring(lines, r)))
		}
	}
	t.Logf("the first push after the grant: `Uploaded in %ss`, %d requests, the longest %s in Zot's handler",
		uploaded[1], len(requests), longest.Round(time.Millisecond))
	if took > 3*time.Second || len(held) > 0 {
		t.Errorf("the first push after the App's grant read `Uploaded in %ss`; requests held over 0.5 s in Zot's handler:\n  %s",
			uploaded[1], strings.Join(held, "\n  "))
	}
}

// uploadedIn reads the push narration's `Uploaded in <seconds>s`.
var uploadedIn = regexp.MustCompile(`Uploaded in ([0-9]+(?:\.[0-9]+)?)s`)

// reloadingZot is the pinned Zot under the operator's config, with its config
// and htpasswd mounted as the kubelet mounts Secret volumes, and its store a
// directory of the test's.
type reloadingZot struct {
	operatorZot
	creds    *registry.Creds
	cl       client.Client
	etc      string // the config volume
	secret   string // the htpasswd volume
	store    string
	payloads int
	seeded   []string // the repositories the store started with
}

const reloadingZotRegistry = "zot.bex-registry.svc:5000"

// startReloadingZot seeds the store with an image for each of apps Apps,
// granted as EnsureCredsFor grants them, each built on the same shared base
// layers, then starts image.
func startReloadingZot(t *testing.T, dir, image string, apps, shared int) *reloadingZot {
	t.Helper()
	builderPassword := "builder-" + randomHex(t, 8)
	hash, err := bcrypt.GenerateFromPassword([]byte(builderPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "bex-registry", Name: "zot-htpasswd"},
		Data:       map[string][]byte{"htpasswd": []byte("bex-builder:" + string(hash) + "\n")},
	}).Build()
	z := &reloadingZot{
		operatorZot: operatorZot{
			name:        fmt.Sprintf("bex-m1146-zot-%d", time.Now().UnixNano()),
			builderAuth: basicAuth("bex-builder", builderPassword),
			appAuth:     map[string]string{},
			workspace:   "tea-d4m1146zot0000000000",
		},
		creds: &registry.Creds{Client: cl, ZotNamespace: "bex-registry", HTPasswdName: "zot-htpasswd",
			ConfigName: "zot-config", Registry: reloadingZotRegistry},
		cl:     cl,
		etc:    filepath.Join(dir, "etc"),
		secret: filepath.Join(dir, "secret"),
		store:  filepath.Join(dir, "store"),
	}
	for _, d := range []string{z.etc, z.secret, z.store} {
		if err := os.MkdirAll(d, 0o777); err != nil {
			t.Fatal(err)
		}
	}
	base := make([]testBlob, shared)
	for i := range base {
		base[i] = smallLayer(t, fmt.Sprintf("base-%d", i))
	}
	for i := range apps {
		app := fmt.Sprintf("site-%d", i)
		z.ensureCreds(t, app)
		repo := z.repo(app)
		z.seeded = append(z.seeded, repo)
		writeOCILayout(t, filepath.Join(z.store, repo), ociImage(t, append(slices.Clone(base), smallLayer(t, app))...), "live-1")
	}
	z.project(t)

	// As the caller, so that the test's directory can be removed.
	if out, err := exec.Command("docker", "pull", "-q", defaultPushImage).CombinedOutput(); err != nil {
		t.Fatalf("pull %s: %v\n%s", defaultPushImage, err, out)
	}
	if out, err := exec.Command("docker", "run", "-d", "--name", z.name, "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
		"-p", "127.0.0.1::5000",
		"-v", z.etc+":/etc/zot:ro", "-v", z.secret+":/secret:ro", "-v", z.store+":/var/lib/registry",
		image).CombinedOutput(); err != nil {
		t.Fatalf("start zot: %v\n%s", err, out)
	}
	t.Cleanup(func() {
		if t.Failed() {
			logs, _ := exec.Command("docker", "logs", "--tail", "40", z.name).CombinedOutput()
			t.Logf("Zot's log, last lines:\n%s", logs)
		}
		_ = exec.Command("docker", "rm", "-f", z.name).Run()
	})
	port, err := exec.Command("docker", "port", z.name, "5000/tcp").Output()
	if err != nil {
		t.Fatal(err)
	}
	first := strings.TrimSpace(strings.Split(string(port), "\n")[0])
	z.host = "localhost:" + first[strings.LastIndex(first, ":")+1:]
	for range 100 {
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

// ensureCreds mints app's credential as the App controller does.
func (z *reloadingZot) ensureCreds(t *testing.T, app string) {
	t.Helper()
	ctx := context.Background()
	id := identity.ForApp(app, z.workspace)
	if err := z.creds.EnsureCredsFor(ctx, id, "apps"); err != nil {
		t.Fatalf("EnsureCredsFor %s: %v", app, err)
	}
	var pull corev1.Secret
	if err := z.cl.Get(ctx, client.ObjectKey{Namespace: "apps", Name: id.PullSecretName()}, &pull); err != nil {
		t.Fatal(err)
	}
	user, password, ok := registry.BasicAuthFromDockerConfig(pull.Data[corev1.DockerConfigJsonKey], reloadingZotRegistry)
	if !ok {
		t.Fatalf("no credential for %s", app)
	}
	z.appAuth[app] = basicAuth(user, password)
}

// project writes both Secrets into their volumes as the kubelet's
// AtomicWriter does: each into a new payload directory, then an atomic swap
// of ..data, then the old payload's removal. The files themselves are never
// written in place.
func (z *reloadingZot) project(t *testing.T) {
	t.Helper()
	z.payloads++
	for volume, secret := range map[string][2]string{z.etc: {"zot-config", "config.json"}, z.secret: {"zot-htpasswd", "htpasswd"}} {
		var sec corev1.Secret
		if err := z.cl.Get(context.Background(), client.ObjectKey{Namespace: "bex-registry", Name: secret[0]}, &sec); err != nil {
			t.Fatal(err)
		}
		payload := fmt.Sprintf("..2026_12_23_00_00_%02d.%d", z.payloads, z.payloads)
		if err := os.Mkdir(filepath.Join(volume, payload), 0o755); err != nil {
			t.Fatal(err)
		}
		data := sec.Data[secret[1]]
		if secret[0] == "zot-config" {
			data = withQuickGC(t, data)
		}
		if err := os.WriteFile(filepath.Join(volume, payload, secret[1]), data, 0o644); err != nil {
			t.Fatal(err)
		}
		old, _ := os.Readlink(filepath.Join(volume, "..data"))
		if err := os.Symlink(payload, filepath.Join(volume, "..data_tmp")); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(volume, "..data_tmp"), filepath.Join(volume, "..data")); err != nil {
			t.Fatal(err)
		}
		if old == "" {
			if err := os.Symlink(filepath.Join("..data", secret[1]), filepath.Join(volume, secret[1])); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.RemoveAll(filepath.Join(volume, old)); err != nil {
			t.Fatal(err)
		}
	}
}

// withQuickGC is the operator's config without GC's random wait before each
// repository (30 s at most, so a pass over a hundred repositories takes
// about 25 minutes): under 1ns the only wait Zot can draw is none. A wait of
// milliseconds lets Zot v2.1.22 lose its GC. Its scheduler reads a waiting
// generator's state twice as it sets it aside, and one whose wait ends between
// the two reads is kept in no list, so GC stops for good without a log line:
// at 10ms twice in 41,403 repositories here, and in operator run 53129653885.
// Zot v2.1.24 reads the state once. Zot reads the setting at start only, so it
// is the same in every projection and no reload is about it.
func withQuickGC(t *testing.T, config []byte) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(config, &doc); err != nil {
		t.Fatal(err)
	}
	doc["storage"].(map[string]any)["gcMaxSchedulerDelay"] = "1ns"
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// grant mints app's credential and projects it, then waits until Zot has
// reloaded both its config and its htpasswd.
func (z *reloadingZot) grant(t *testing.T, app string) {
	t.Helper()
	lines := z.log(t)
	reloads, users := countIn(lines, "loaded new configuration settings"), countIn(lines, "loaded htpasswd file")
	z.ensureCreds(t, app)
	z.project(t)
	for range 100 {
		lines = z.log(t)
		if countIn(lines, "loaded new configuration settings") > reloads && countIn(lines, "loaded htpasswd file") > users {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("Zot did not reload the grant")
}

// waitForIdle waits for Zot's start-up pass to end: the dedupe pass, and the
// GC and scrub of every repository the store started with.
func (z *reloadingZot) waitForIdle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	var lines []zotLogLine
	var left []string
	for time.Now().Before(deadline) {
		lines = z.log(t)
		if left = startUpPassLeft(lines, z.seeded); len(left) == 0 {
			return
		}
		time.Sleep(time.Second)
	}
	var failed []string
	for _, line := range lines {
		if line.Level == "error" || strings.Contains(line.Message, "unsuccessfully") {
			failed = append(failed, strings.TrimSpace(line.Message+" "+line.Error))
		}
	}
	t.Fatalf("Zot's start-up pass did not end within 3 minutes: %d of its tasks left (%s); Zot logged %d errors: %s",
		len(left), strings.Join(left[:min(len(left), 5)], ", "), len(failed), strings.Join(failed[:min(len(failed), 5)], "; "))
}

// startUpPassLeft is what Zot's start-up pass has yet to do by lines: the
// dedupe pass, and the GC and scrub of each of the seeded repositories. A GC
// or scrub that failed has ended too, as Zot logs it (`gc unsuccessfully
// completed for …`): the test waits for the pass to be over, not for it to
// succeed (w6/m1172).
func startUpPassLeft(lines []zotLogLine, seeded []string) []string {
	ended := map[string]bool{}
	for _, line := range lines {
		ended[line.Message] = true
	}
	var left []string
	if !ended["no digests left, finished"] {
		left = append(left, "the dedupe pass")
	}
	for _, repo := range seeded {
		for _, task := range []string{"gc", "scrub"} {
			at := " completed for /var/lib/registry/" + repo
			if !ended[task+" successfully"+at] && !ended[task+" unsuccessfully"+at] {
				left = append(left, task+" of "+repo)
			}
		}
	}
	return left
}

// The start-up pass is over once each of its tasks has ended, one that failed
// too, and a repository's lines are its own: site-10's do not end site-1's.
func TestZotStartUpPassEndsOnceEveryTaskHasEndedFailedOrNot(t *testing.T) {
	const at = " completed for /var/lib/registry/"
	logged := func(messages ...string) []zotLogLine {
		lines := make([]zotLogLine, len(messages))
		for i, m := range messages {
			lines[i] = zotLogLine{Message: m}
		}
		return lines
	}
	seeded := []string{"w/site-1", "w/site-10"}
	for _, c := range []struct {
		name  string
		lines []zotLogLine
		left  []string
	}{
		{"every task ended, a GC failed", logged("no digests left, finished",
			"gc unsuccessfully"+at+"w/site-1", "scrub successfully"+at+"w/site-1",
			"gc successfully"+at+"w/site-10", "scrub successfully"+at+"w/site-10"), nil},
		{"site-10's scrub is not site-1's", logged("no digests left, finished",
			"gc successfully"+at+"w/site-1", "gc successfully"+at+"w/site-10", "scrub successfully"+at+"w/site-10"),
			[]string{"scrub of w/site-1"}},
		{"nothing yet", nil, []string{"the dedupe pass", "gc of w/site-1", "scrub of w/site-1", "gc of w/site-10", "scrub of w/site-10"}},
	} {
		if left := startUpPassLeft(c.lines, seeded); !slices.Equal(left, c.left) {
			t.Errorf("%s: left %q, want %q", c.name, left, c.left)
		}
	}
}

// zotLogLine is one line of Zot's JSON log.
type zotLogLine struct {
	Time      time.Time `json:"time"`
	Level     string    `json:"level"`
	Error     string    `json:"error"`
	Message   string    `json:"message"`
	Method    string    `json:"method"`
	Path      string    `json:"path"`
	Goroutine int       `json:"goroutine"`
}

func (z *reloadingZot) log(t *testing.T) []zotLogLine {
	t.Helper()
	logs, err := exec.Command("docker", "logs", z.name).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	var out []zotLogLine
	scanner := bufio.NewScanner(bytes.NewReader(logs))
	scanner.Buffer(make([]byte, 1<<20), 1<<22)
	for scanner.Scan() {
		var line zotLogLine
		if json.Unmarshal(scanner.Bytes(), &line) == nil {
			out = append(out, line)
		}
	}
	return out
}

// countIn is how many of lines have a message starting with prefix.
func countIn(lines []zotLogLine, prefix string) int {
	n := 0
	for _, line := range lines {
		if strings.HasPrefix(line.Message, prefix) {
			n++
		}
	}
	return n
}

// zotRequest is one request Zot answered and the time its handler took, from
// the request's authentication to its answer. Zot logs both on the request's
// goroutine; its own `latency` field is in whole seconds.
type zotRequest struct {
	method, path string
	authed, end  time.Time
	handler      time.Duration
}

// zotRequests is every request of lines whose path starts with prefix.
func zotRequests(lines []zotLogLine, prefix string) []zotRequest {
	authed := map[int]time.Time{}
	var out []zotRequest
	for _, line := range lines {
		switch {
		case line.Message == "user profile successfully set":
			authed[line.Goroutine] = line.Time
		case line.Message == "HTTP API" && strings.HasPrefix(line.Path, prefix):
			start := authed[line.Goroutine]
			out = append(out, zotRequest{method: line.Method, path: line.Path, authed: start, end: line.Time, handler: line.Time.Sub(start)})
		}
	}
	return out
}

// tasksDuring names the background tasks lines show a step of while r was in
// its handler: GC, retention, the dedupe pass and scrub.
func tasksDuring(lines []zotLogLine, r zotRequest) string {
	steps := map[string]int{}
	for _, line := range lines {
		if line.Time.Before(r.authed) || line.Time.After(r.end) {
			continue
		}
		switch {
		case strings.HasPrefix(line.Message, "deduping blobs for digest"):
			steps["dedupe"]++
		case strings.HasPrefix(line.Message, "executing gc of orphaned blobs for"):
			steps["gc"]++
		case line.Message == "applied policy":
			steps["retention"]++
		case strings.HasPrefix(line.Message, "executing scrub"):
			steps["scrub"]++
		}
	}
	if len(steps) == 0 {
		return "no task Zot logged"
	}
	named := make([]string, 0, len(steps))
	for _, task := range slices.Sorted(maps.Keys(steps)) {
		named = append(named, fmt.Sprintf("%s (%d steps)", task, steps[task]))
	}
	return strings.Join(named, ", ")
}

// smallLayer is a gzipped tar of one file of 64 random bytes.
func smallLayer(t *testing.T, name string) testBlob {
	t.Helper()
	var raw bytes.Buffer
	tw := tar.NewWriter(&raw)
	content := []byte(randomHex(t, 32))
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

// writeOCILayout writes image into an OCI image layout at dir, tagged tag, as
// Zot's local store keeps a repository.
func writeOCILayout(t *testing.T, dir string, image testImage, tag string) {
	t.Helper()
	blobs := filepath.Join(dir, "blobs", "sha256")
	if err := os.MkdirAll(blobs, 0o777); err != nil {
		t.Fatal(err)
	}
	for _, b := range append([]testBlob{image.manifest, image.config}, image.layers...) {
		if err := os.WriteFile(filepath.Join(blobs, strings.TrimPrefix(b.digest, "sha256:")), b.data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	index, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": "application/vnd.oci.image.index.v1+json",
		"manifests": []map[string]any{{
			"mediaType": "application/vnd.oci.image.manifest.v1+json", "digest": image.manifest.digest,
			"size": len(image.manifest.data), "annotations": map[string]string{"org.opencontainers.image.ref.name": tag},
		}},
	})
	if err := os.WriteFile(filepath.Join(dir, "index.json"), index, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "oci-layout"), []byte(`{"imageLayoutVersion":"1.0.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}
