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

package oidccsi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	testVolume    = "csi-0123abcd"
	refreshAfter  = 5 * time.Minute
	initialFiles  = "initial"
	podToken      = "pod-sa-token"
	refreshToken  = "pod-sa-token-later"
	errorResponse = "issuer cannot sign yet"
)

// fakeAPI stands in for bex-api's pod-tokens route.
type fakeAPI struct {
	mu     sync.Mutex
	code   int
	files  map[string][]byte
	body   string
	calls  int
	bearer string
}

func (a *fakeAPI) answer(code int, files map[string][]byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.code, a.files, a.body = code, files, ""
}

func (a *fakeAPI) fail(code int, body string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.code, a.files, a.body = code, nil, body
}

func (a *fakeAPI) seen() (calls int, bearer string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.calls, a.bearer
}

func (a *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r.Method != http.MethodPost || r.URL.Path != v1alpha1.ManagedOIDCPodTokensPath {
		http.NotFound(w, r)
		return
	}
	a.calls++
	a.bearer, _ = strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	switch {
	case a.code == http.StatusOK:
		_ = json.NewEncoder(w).Encode(v1alpha1.ManagedOIDCPodTokens{Files: a.files})
	case a.body != "":
		http.Error(w, a.body, a.code)
	default:
		w.WriteHeader(a.code)
	}
}

// fakeMounter records mounts; they outlive a driver, as host mounts do.
type fakeMounter struct {
	mu     sync.Mutex
	mounts map[string]string // target → source
}

func (m *fakeMounter) Mount(source, target string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		return fmt.Errorf("target %s is not a directory: %v", target, err)
	}
	if m.mounts == nil {
		m.mounts = map[string]string{}
	}
	m.mounts[target] = source
	return nil
}

func (m *fakeMounter) Unmount(target string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.mounts, target)
	return nil
}

func (m *fakeMounter) IsMounted(target string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.mounts[target]
	return ok, nil
}

func (m *fakeMounter) source(target string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mounts[target]
}

type clock struct{ now time.Time }

func (c *clock) Now() time.Time           { return c.now }
func (c *clock) advance(by time.Duration) { c.now = c.now.Add(by) }

type harness struct {
	t       *testing.T
	api     *fakeAPI
	mounter *fakeMounter
	clock   *clock
	state   string
	pods    string
	apiURL  string
	driver  *Driver
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	api := &fakeAPI{}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	h := &harness{
		t: t, api: api, mounter: &fakeMounter{},
		clock: &clock{now: time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)},
		state: t.TempDir(), pods: t.TempDir(), apiURL: server.URL,
	}
	h.restart()
	return h
}

// restart builds a new driver over the same state dir, mounts and clock.
func (h *harness) restart() {
	h.driver = New(Config{
		NodeID: "node-a", StateDir: h.state, APIURL: h.apiURL, RefreshAfter: refreshAfter,
		Mounter: h.mounter, Now: h.clock.Now,
	})
}

func (h *harness) target(id string) string { return filepath.Join(h.pods, id, "mount") }

func (h *harness) request(id, token string) *csi.NodePublishVolumeRequest {
	tokens, _ := json.Marshal(map[string]any{
		v1alpha1.ManagedOIDCCSIDriver: map[string]string{"token": token, "expirationTimestamp": "2026-12-23T11:00:00Z"},
	})
	return &csi.NodePublishVolumeRequest{
		VolumeId:   id,
		TargetPath: h.target(id),
		VolumeCapability: &csi.VolumeCapability{
			AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}},
		},
		Readonly: true,
		VolumeContext: map[string]string{
			ephemeralKey:                     "true",
			tokensKey:                        string(tokens),
			podNamespaceKey:                  "ns",
			podNameKey:                       "web-0",
			"csi.storage.k8s.io/pod.uid":     "uid",
			v1alpha1.ManagedOIDCCSIProviders: "aws",
		},
	}
}

func (h *harness) publish(id, token string) error {
	_, err := h.driver.NodePublishVolume(h.t.Context(), h.request(id, token))
	return err
}

func (h *harness) mustPublish(id, token string) {
	h.t.Helper()
	if err := h.publish(id, token); err != nil {
		h.t.Fatalf("publish %s: %v", id, err)
	}
}

func (h *harness) unpublish(id string) error {
	_, err := h.driver.NodeUnpublishVolume(h.t.Context(),
		&csi.NodeUnpublishVolumeRequest{VolumeId: id, TargetPath: h.target(id)})
	return err
}

func (h *harness) data() string { return h.driver.volume(testVolume).data() }

// files reads testVolume's data/ whole, so a stray temp or metadata file
// shows up.
func (h *harness) files() map[string]string {
	h.t.Helper()
	entries, err := os.ReadDir(h.data())
	if err != nil {
		h.t.Fatalf("read data dir: %v", err)
	}
	out := map[string]string{}
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(h.data(), entry.Name()))
		if err != nil {
			h.t.Fatalf("read %s: %v", entry.Name(), err)
		}
		out[entry.Name()] = string(raw)
	}
	return out
}

func (h *harness) stamp() (string, time.Time) {
	h.t.Helper()
	kind, at, err := readStamp(h.driver.volume(testVolume))
	if err != nil {
		h.t.Fatalf("read stamp: %v", err)
	}
	return kind, at
}

func (h *harness) metric(name string) float64 {
	h.t.Helper()
	registry := prometheus.NewRegistry()
	registry.MustRegister(NewCollector(h.driver))
	families, err := registry.Gather()
	if err != nil {
		h.t.Fatalf("gather: %v", err)
	}
	for _, family := range families {
		if family.GetName() != name {
			continue
		}
		m := family.GetMetric()[0]
		if c := m.GetCounter(); c != nil {
			return c.GetValue()
		}
		return m.GetGauge().GetValue()
	}
	h.t.Fatalf("no metric %s", name)
	return 0
}

func tokenFiles(content string) map[string][]byte {
	return map[string][]byte{
		"aws-web-identity-token": []byte("aws-" + content),
		"render-oidc-token":      []byte("render-" + content),
	}
}

func wantFiles(t *testing.T, got map[string]string, want map[string][]byte) {
	t.Helper()
	if !slices.Equal(slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want))) {
		t.Fatalf("data/ holds %v, want exactly %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}
	for name, content := range want {
		if got[name] != string(content) {
			t.Fatalf("%s = %q, want %q", name, got[name], content)
		}
	}
}

func wantCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	if status.Code(err) != want {
		t.Fatalf("err = %v, want code %s", err, want)
	}
}

func TestFirstPublishWritesTheFilesAndMountsThem(t *testing.T) {
	h := newHarness(t)
	h.api.answer(http.StatusOK, tokenFiles(initialFiles))

	h.mustPublish(testVolume, podToken)

	calls, bearer := h.api.seen()
	if calls != 1 || bearer != podToken {
		t.Fatalf("bex-api saw %d calls with bearer %q, want 1 with the pod's token", calls, bearer)
	}
	wantFiles(t, h.files(), tokenFiles(initialFiles))
	if got := h.mounter.source(h.target(testVolume)); got != h.data() {
		t.Fatalf("target mounts %q, want %q", got, h.data())
	}
	if info, err := os.Stat(filepath.Join(h.data(), "render-oidc-token")); err != nil ||
		info.Mode().Perm() != 0o644 {
		t.Fatalf("token file mode = %v (%v), want 0644", info.Mode(), err)
	}
	if kind, _ := h.stamp(); kind != answerTokens {
		t.Fatalf("stamp = %q, want %q", kind, answerTokens)
	}

	// Already mounted with fresh files: a publish changes nothing.
	h.mustPublish(testVolume, podToken)
	if calls, _ := h.api.seen(); calls != 1 {
		t.Fatalf("an idempotent publish fetched again (%d calls)", calls)
	}
}

// TestThePodsTokenComesFromTheSecretsField: with the CSIDriver's
// serviceAccountTokenInSecrets the kubelet passes the pod's token in the
// request's secrets, which nothing logs, and none in the volume context; that
// token is the one bex-api sees, and it wins over a volume context's.
func TestThePodsTokenComesFromTheSecretsField(t *testing.T) {
	h := newHarness(t)
	h.api.answer(http.StatusOK, tokenFiles(initialFiles))
	req := h.request(testVolume, "a-volume-context-token")
	secret, _ := json.Marshal(map[string]any{
		v1alpha1.ManagedOIDCCSIDriver: map[string]string{"token": podToken, "expirationTimestamp": "2026-12-23T11:00:00Z"},
	})
	req.Secrets = map[string]string{tokensKey: string(secret)}
	if _, err := h.driver.NodePublishVolume(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if _, bearer := h.api.seen(); bearer != podToken {
		t.Fatalf("bex-api saw bearer %q, want the token from the secrets field", bearer)
	}
	delete(req.VolumeContext, tokensKey)
	h.clock.advance(refreshAfter)
	if _, err := h.driver.NodePublishVolume(t.Context(), req); err != nil {
		t.Fatalf("a republish whose token is in the secrets field alone: %v", err)
	}
	if calls, _ := h.api.seen(); calls != 2 {
		t.Fatalf("bex-api saw %d calls, want the refresh too", calls)
	}
}

func TestRepublishRefreshesOnlyPastTheCadence(t *testing.T) {
	h := newHarness(t)
	h.api.answer(http.StatusOK, tokenFiles(initialFiles))
	h.mustPublish(testVolume, podToken)

	h.clock.advance(refreshAfter - time.Second)
	h.mustPublish(testVolume, refreshToken)
	if calls, _ := h.api.seen(); calls != 1 {
		t.Fatalf("a republish inside the cadence fetched (%d calls)", calls)
	}

	h.clock.advance(time.Second)
	later := map[string][]byte{"render-oidc-token": []byte("render-later")}
	h.api.answer(http.StatusOK, later)
	h.mustPublish(testVolume, refreshToken)

	calls, bearer := h.api.seen()
	if calls != 2 || bearer != refreshToken {
		t.Fatalf("bex-api saw %d calls with bearer %q, want 2 with the republish's token", calls, bearer)
	}
	// The file the answer dropped is gone, and no temp file reached data/.
	wantFiles(t, h.files(), later)
	if _, at := h.stamp(); !at.Equal(h.clock.now) {
		t.Fatalf("stamp at %s, want %s", at, h.clock.now)
	}
}

func TestFailedFirstFetchFailsThePublishAndLeavesNothing(t *testing.T) {
	for _, code := range []int{http.StatusServiceUnavailable, http.StatusUnauthorized} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			h := newHarness(t)
			h.api.fail(code, errorResponse)

			err := h.publish(testVolume, podToken)

			wantCode(t, err, codes.Unavailable)
			if msg := status.Convert(err).Message(); !strings.Contains(msg, fmt.Sprint(code)) ||
				!strings.Contains(msg, errorResponse) {
				t.Fatalf("message %q names neither the status nor the body", msg)
			}
			if _, err := os.Stat(h.driver.volume(testVolume).dir); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("the volume's state exists after a failed publish: %v", err)
			}
			if mounted, _ := h.mounter.IsMounted(h.target(testVolume)); mounted {
				t.Fatal("a failed publish mounted the target")
			}
			if got := h.metric("bex_managed_oidc_csi_refresh_failures_total"); got != 1 {
				t.Fatalf("refresh failures = %v, want 1", got)
			}
		})
	}
}

func TestFailedRefreshKeepsTheFilesAndRetries(t *testing.T) {
	h := newHarness(t)
	h.api.answer(http.StatusOK, tokenFiles(initialFiles))
	h.mustPublish(testVolume, podToken)
	_, stampedAt := h.stamp()

	h.clock.advance(refreshAfter)
	h.api.fail(http.StatusServiceUnavailable, errorResponse)
	h.mustPublish(testVolume, refreshToken)

	wantFiles(t, h.files(), tokenFiles(initialFiles))
	if _, at := h.stamp(); !at.Equal(stampedAt) {
		t.Fatalf("a failed refresh moved the stamp to %s", at)
	}
	if got := h.metric("bex_managed_oidc_csi_refresh_failures_total"); got != 1 {
		t.Fatalf("refresh failures = %v, want 1", got)
	}

	h.api.answer(http.StatusOK, tokenFiles("retried"))
	h.mustPublish(testVolume, refreshToken)
	if calls, _ := h.api.seen(); calls != 3 {
		t.Fatalf("the next republish did not retry (%d calls)", calls)
	}
	wantFiles(t, h.files(), tokenFiles("retried"))
}

func TestWithheldAnswers(t *testing.T) {
	t.Run("first publish mounts an empty directory", func(t *testing.T) {
		h := newHarness(t)
		h.api.answer(http.StatusNoContent, nil)

		h.mustPublish(testVolume, podToken)

		wantFiles(t, h.files(), nil)
		if got := h.mounter.source(h.target(testVolume)); got != h.data() {
			t.Fatalf("target mounts %q, want %q", got, h.data())
		}
		if kind, _ := h.stamp(); kind != answerWithheld {
			t.Fatalf("stamp = %q, want %q", kind, answerWithheld)
		}
	})
	t.Run("refresh keeps the files", func(t *testing.T) {
		h := newHarness(t)
		h.api.answer(http.StatusOK, tokenFiles(initialFiles))
		h.mustPublish(testVolume, podToken)

		h.clock.advance(refreshAfter)
		h.api.answer(http.StatusNoContent, nil)
		h.mustPublish(testVolume, refreshToken)

		wantFiles(t, h.files(), tokenFiles(initialFiles))
		if kind, at := h.stamp(); kind != answerWithheld || !at.Equal(h.clock.now) {
			t.Fatalf("stamp = %q at %s, want %q now", kind, at, answerWithheld)
		}
	})
}

func TestUnpublishRemovesEverything(t *testing.T) {
	h := newHarness(t)
	h.api.answer(http.StatusOK, tokenFiles(initialFiles))
	h.mustPublish(testVolume, podToken)

	if err := h.unpublish(testVolume); err != nil {
		t.Fatalf("unpublish: %v", err)
	}
	if mounted, _ := h.mounter.IsMounted(h.target(testVolume)); mounted {
		t.Fatal("the target is still mounted")
	}
	for _, path := range []string{h.target(testVolume), h.driver.volume(testVolume).dir} {
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s survives the unpublish: %v", path, err)
		}
	}
	if err := h.unpublish(testVolume); err != nil {
		t.Fatalf("a second unpublish: %v", err)
	}
}

func TestRestartKeepsPublishedVolumes(t *testing.T) {
	h := newHarness(t)
	h.api.answer(http.StatusOK, tokenFiles(initialFiles))
	h.mustPublish(testVolume, podToken)

	h.restart()
	h.clock.advance(refreshAfter / 2)
	h.mustPublish(testVolume, refreshToken)

	if calls, _ := h.api.seen(); calls != 1 {
		t.Fatalf("a restarted driver fetched inside the cadence (%d calls)", calls)
	}
	wantFiles(t, h.files(), tokenFiles(initialFiles))
	if got := h.metric("bex_managed_oidc_csi_volumes"); got != 1 {
		t.Fatalf("volumes = %v, want 1", got)
	}
}

func TestPublishRefusals(t *testing.T) {
	h := newHarness(t)
	h.api.answer(http.StatusOK, tokenFiles(initialFiles))
	for name, tc := range map[string]struct {
		edit func(*csi.NodePublishVolumeRequest)
	}{
		"persistent volume": {func(r *csi.NodePublishVolumeRequest) { delete(r.VolumeContext, ephemeralKey) }},
		"block capability": {func(r *csi.NodePublishVolumeRequest) {
			r.VolumeCapability.AccessType = &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}}
		}},
		"volume id with a slash":  {func(r *csi.NodePublishVolumeRequest) { r.VolumeId = "a/b" }},
		"volume id dot-dot":       {func(r *csi.NodePublishVolumeRequest) { r.VolumeId = ".." }},
		"empty volume id":         {func(r *csi.NodePublishVolumeRequest) { r.VolumeId = "" }},
		"no target path":          {func(r *csi.NodePublishVolumeRequest) { r.TargetPath = "" }},
		"no ServiceAccount token": {func(r *csi.NodePublishVolumeRequest) { delete(r.VolumeContext, tokensKey) }},
		"token for another audience": {func(r *csi.NodePublishVolumeRequest) {
			r.VolumeContext[tokensKey] = `{"vault":{"token":"x","expirationTimestamp":"2026-12-23T11:00:00Z"}}`
		}},
	} {
		t.Run(name, func(t *testing.T) {
			req := h.request(testVolume, podToken)
			tc.edit(req)
			_, err := h.driver.NodePublishVolume(t.Context(), req)
			wantCode(t, err, codes.InvalidArgument)
			if strings.Contains(err.Error(), podToken) {
				t.Fatalf("the refusal quotes the pod's token: %v", err)
			}
		})
	}
	if calls, _ := h.api.seen(); calls != 0 {
		t.Fatalf("a refused publish reached bex-api (%d calls)", calls)
	}
	_, err := h.driver.NodeUnpublishVolume(t.Context(),
		&csi.NodeUnpublishVolumeRequest{VolumeId: "..", TargetPath: h.target("x")})
	wantCode(t, err, codes.InvalidArgument)

	for _, name := range []string{"../x", ".hidden", "a/b", "."} {
		t.Run("file name "+name, func(t *testing.T) {
			h.api.answer(http.StatusOK, map[string][]byte{"render-oidc-token": []byte("t"), name: []byte("x")})
			err := h.publish(testVolume, podToken)
			wantCode(t, err, codes.Unavailable)
			if _, err := os.Stat(h.driver.volume(testVolume).dir); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("a refused answer left state behind: %v", err)
			}
			if mounted, _ := h.mounter.IsMounted(h.target(testVolume)); mounted {
				t.Fatal("a refused answer was mounted")
			}
		})
	}
}

func TestOldestAgeCountsOnlyVolumesHoldingTokens(t *testing.T) {
	h := newHarness(t)
	if got := h.metric("bex_managed_oidc_csi_oldest_token_age_seconds"); got != 0 {
		t.Fatalf("oldest age with no volume = %v, want 0", got)
	}
	h.api.answer(http.StatusNoContent, nil)
	h.mustPublish("csi-withheld", podToken)

	h.clock.advance(2 * time.Minute)
	h.api.answer(http.StatusOK, tokenFiles(initialFiles))
	h.mustPublish("csi-tokens", podToken)
	h.clock.advance(time.Minute)

	if got := h.metric("bex_managed_oidc_csi_oldest_token_age_seconds"); got != 60 {
		t.Fatalf("oldest age = %v, want 60 (the withheld volume's 180 ignored)", got)
	}
	if got := h.metric("bex_managed_oidc_csi_volumes"); got != 2 {
		t.Fatalf("volumes = %v, want 2", got)
	}
}

func TestMountinfoUnescapesMountPoints(t *testing.T) {
	const mountinfo = `22 1 0:21 / /run rw,nosuid shared:5 - tmpfs tmpfs rw
36 22 0:21 /bex-oidc-csi/v/data /var/lib/kubelet/pods/p/volumes/kubernetes.io~csi/my\040vol/mount ro - tmpfs tmpfs rw
`
	for target, want := range map[string]bool{
		"/var/lib/kubelet/pods/p/volumes/kubernetes.io~csi/my vol/mount":  true,
		"/var/lib/kubelet/pods/p/volumes/kubernetes.io~csi/my vol/mount/": true,
		"/run":     true,
		"/run/bex": false,
	} {
		got, err := mountedAt(strings.NewReader(mountinfo), target)
		if err != nil || got != want {
			t.Fatalf("mountedAt(%q) = %v, %v; want %v", target, got, err, want)
		}
	}
}
