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
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/operator/internal/registry"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type mockOCIRegistry struct {
	mu          sync.Mutex
	manifests   map[string]mockManifest
	blobs       map[string][]byte
	uploads     map[string]*bytes.Buffer
	nextID      int
	putCount    int
	failGetPath string
}

type mockManifest struct {
	mediaType string
	body      []byte
	digest    string
}

func newMockOCIRegistry(t *testing.T) (*mockOCIRegistry, *httptest.Server, string) {
	t.Helper()
	m := &mockOCIRegistry{
		manifests: map[string]mockManifest{},
		blobs:     map[string][]byte{},
		uploads:   map[string]*bytes.Buffer{},
	}
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	return m, srv, strings.TrimPrefix(srv.URL, "http://")
}

func (m *mockOCIRegistry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	failPath := m.failGetPath
	m.mu.Unlock()
	if failPath != "" && strings.Contains(r.URL.Path, failPath) {
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/v2/")
	if path == "" {
		w.WriteHeader(http.StatusOK)
		return
	}
	if idx := strings.Index(path, "/manifests/"); idx > 0 {
		repo, ref := path[:idx], path[idx+len("/manifests/"):]
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			m.mu.Lock()
			entry, ok := m.manifests[repo+":"+ref]
			m.mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", entry.mediaType)
			w.Header().Set("Docker-Content-Digest", entry.digest)
			if r.Method == http.MethodGet {
				_, _ = w.Write(entry.body)
			}
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			digest := fmt.Sprintf("sha256:%x", sha256.Sum256(body))
			entry := mockManifest{mediaType: r.Header.Get("Content-Type"), body: body, digest: digest}
			m.mu.Lock()
			m.manifests[repo+":"+ref] = entry
			m.manifests[repo+":"+digest] = entry
			m.putCount++
			m.mu.Unlock()
			w.Header().Set("Docker-Content-Digest", digest)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
		return
	}
	if idx := strings.Index(path, "/blobs/uploads/"); idx > 0 {
		repo := path[:idx]
		tail := path[idx+len("/blobs/uploads/"):]
		switch r.Method {
		case http.MethodPost:
			m.mu.Lock()
			m.nextID++
			id := fmt.Sprintf("u-%d", m.nextID)
			m.uploads[id] = &bytes.Buffer{}
			m.mu.Unlock()
			w.Header().Set("Location", "/v2/"+repo+"/blobs/uploads/"+id)
			w.WriteHeader(http.StatusAccepted)
		case http.MethodPatch:
			chunk, _ := io.ReadAll(r.Body)
			m.mu.Lock()
			buf, ok := m.uploads[tail]
			if ok {
				_, _ = buf.Write(chunk)
			}
			m.mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Location", "/v2/"+repo+"/blobs/uploads/"+tail)
			w.WriteHeader(http.StatusAccepted)
		case http.MethodPut:
			chunk, _ := io.ReadAll(r.Body)
			m.mu.Lock()
			buf, ok := m.uploads[tail]
			if !ok {
				m.mu.Unlock()
				http.NotFound(w, r)
				return
			}
			_, _ = buf.Write(chunk)
			data := slices.Clone(buf.Bytes())
			digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
			if want := r.URL.Query().Get("digest"); want != "" && want != digest {
				m.mu.Unlock()
				http.Error(w, "digest mismatch", http.StatusBadRequest)
				return
			}
			m.blobs[repo+"@"+digest] = data
			delete(m.uploads, tail)
			m.mu.Unlock()
			w.Header().Set("Docker-Content-Digest", digest)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
		return
	}
	if idx := strings.Index(path, "/blobs/"); idx > 0 {
		repo, digest := path[:idx], path[idx+len("/blobs/"):]
		m.mu.Lock()
		data, ok := m.blobs[repo+"@"+digest]
		m.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Docker-Content-Digest", digest)
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
		return
	}
	http.NotFound(w, r)
}

type mockLayer struct {
	gzipData  []byte
	diffID    string
	createdBy string
}

func newMockLayer(t *testing.T, createdBy string, files map[string]string) mockLayer {
	t.Helper()
	var raw bytes.Buffer
	tw := tar.NewWriter(&raw)
	names := make([]string, 0, len(files))
	for k := range files {
		names = append(names, k)
	}
	slices.Sort(names)
	for _, name := range names {
		body := files[name]
		if err := tw.WriteHeader(&tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	diffID := fmt.Sprintf("sha256:%x", sha256.Sum256(raw.Bytes()))
	var gz bytes.Buffer
	gw := gzip.NewWriter(&gz)
	if _, err := gw.Write(raw.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return mockLayer{gzipData: gz.Bytes(), diffID: diffID, createdBy: createdBy}
}

func (m *mockOCIRegistry) pushImage(t *testing.T, repo, tag string, env []string, anns map[string]string, layers []mockLayer, extraHist ...registry.HistoryEntry) string {
	t.Helper()
	const ociManifestMT = "application/vnd.oci.image.manifest.v1+json"
	const ociConfigMT = "application/vnd.oci.image.config.v1+json"
	const ociLayerMT = "application/vnd.oci.image.layer.v1.tar+gzip"
	descs := make([]registry.LayerDescriptor, 0, len(layers))
	diffIDs := make([]string, 0, len(layers))
	history := make([]registry.HistoryEntry, 0, len(layers)+len(extraHist))
	for _, l := range layers {
		d := fmt.Sprintf("sha256:%x", sha256.Sum256(l.gzipData))
		m.mu.Lock()
		m.blobs[repo+"@"+d] = slices.Clone(l.gzipData)
		m.mu.Unlock()
		descs = append(descs, registry.LayerDescriptor{MediaType: ociLayerMT, Digest: d, Size: int64(len(l.gzipData))})
		diffIDs = append(diffIDs, l.diffID)
		history = append(history, registry.HistoryEntry{CreatedBy: l.createdBy})
	}
	history = append(history, extraHist...)
	cfg := map[string]any{
		"os":           "linux",
		"architecture": "amd64",
		"config":       map[string]any{"Env": env, "Cmd": []string{"/bin/bash", "-c", "node app.js"}},
		"rootfs":       map[string]any{"type": "layers", "diff_ids": diffIDs},
		"history":      history,
	}
	cfgBytes, _ := json.Marshal(cfg)
	cfgDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(cfgBytes))
	m.mu.Lock()
	m.blobs[repo+"@"+cfgDigest] = cfgBytes
	m.mu.Unlock()
	man := map[string]any{
		"schemaVersion": 2,
		"mediaType":     ociManifestMT,
		"config":        map[string]any{"mediaType": ociConfigMT, "digest": cfgDigest, "size": len(cfgBytes)},
		"layers":        descs,
	}
	if len(anns) > 0 {
		man["annotations"] = anns
	}
	manBytes, _ := json.Marshal(man)
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(manBytes))
	entry := mockManifest{mediaType: ociManifestMT, body: manBytes, digest: digest}
	m.mu.Lock()
	if tag != "" {
		m.manifests[repo+":"+tag] = entry
	}
	m.manifests[repo+":"+digest] = entry
	m.mu.Unlock()
	return digest
}

func saveRestoreNativeCatalog(t *testing.T) {
	t.Helper()
	origCommon := nativeCommonBase
	origArtifacts := maps.Clone(nativeRuntimeArtifacts)
	origNode := nativeToolchains[nativeNodeRuntime]
	origNodeLines := slices.Clone(origNode.lines)
	t.Cleanup(func() {
		nativeCommonBase = origCommon
		nativeRuntimeArtifacts = origArtifacts
		origNode.lines = origNodeLines
		nativeToolchains[nativeNodeRuntime] = origNode
	})
}

func setNode24LineImage(image string) {
	tc := nativeToolchains[nativeNodeRuntime]
	lines := slices.Clone(tc.lines)
	for i := range lines {
		if lines[i].line == "24" {
			lines[i].version = "24.22.3"
			lines[i].image = image
		}
	}
	tc.lines = lines
	nativeToolchains[nativeNodeRuntime] = tc
}

func TestNativeRollbackRebaseCommonBaseAndPrimaryUpdate(t *testing.T) {
	saveRestoreNativeCatalog(t)
	reg, srv, host := newMockOCIRegistry(t)
	platform := registry.Platform{OS: "linux", Architecture: "amd64"}

	commonV1Layer := newMockLayer(t, "common v1", map[string]string{"etc/bex-base": "v1"})
	commonV2Layer := newMockLayer(t, "common v2", map[string]string{"etc/bex-base": "v2"})
	nodeV1Layer := newMockLayer(t, "COPY --link --from=old /usr/local/ /usr/local/", map[string]string{"usr/local/bin/node": "node-24.21.0"})
	nodeV2Layer := newMockLayer(t, "node v2", map[string]string{"usr/local/bin/node": "node-24.22.3"})
	appLayer := newMockLayer(t, "COPY . .", map[string]string{"opt/render/project/src/app.js": "deploy-1"})

	commonV1Digest := reg.pushImage(t, "bases/common", "v1", []string{"OS_PATCH=1"}, nil, []mockLayer{commonV1Layer})
	commonV2Digest := reg.pushImage(t, "bases/common", "v2", []string{"OS_PATCH=2"}, nil, []mockLayer{commonV2Layer})
	nodeV1Digest := reg.pushImage(t, "bases/node", "24.21", []string{"NODE_VERSION=24.21.0"}, nil, []mockLayer{nodeV1Layer})
	nodeV2Digest := reg.pushImage(t, "bases/node", "24.22", []string{"NODE_VERSION=24.22.3"}, nil, []mockLayer{nodeV2Layer})

	commonV1Ref := host + "/bases/common@" + commonV1Digest
	commonV2Ref := host + "/bases/common@" + commonV2Digest
	nodeV1Ref := host + "/bases/node@" + nodeV1Digest
	nodeV2Ref := host + "/bases/node@" + nodeV2Digest

	// Deploy 1 was built on commonV1 + nodeV1.
	deploy1Anns := NativeBaseAnnotations("node", "24", "24.21.0", false, commonV1Ref, nodeV1Ref, nodeV1Ref)
	deploy1Digest := reg.pushImage(t, "tea-w1/app", "gen-1",
		[]string{"OS_PATCH=1", "NODE_VERSION=24.21.0", "APP_ENV=prod"},
		deploy1Anns,
		[]mockLayer{
			commonV1Layer,
			newMockLayer(t, "COPY --link --from="+nodeV1Ref+" /usr/lib/os-release /opt/bex-primary-os-release", map[string]string{"opt/bex-primary-os-release": "bookworm"}),
			nodeV1Layer,
			appLayer,
		},
	)
	targetRef := host + "/tea-w1/app:gen-1@" + deploy1Digest

	// Platform now ships commonV2 + nodeV2 for Node 24.
	nativeCommonBase = commonV2Ref
	nativeRuntimeArtifacts = map[string]string{}
	setNode24LineImage(nodeV2Ref)

	res := NativeRollbackRebase(context.Background(), RebaseNativeOptions{
		TargetImage:        targetRef,
		DestTag:            "gen-3",
		PlatformHTTPClient: srv.Client(),
		ExternalHTTPClient: srv.Client(),
		Platform:           &platform,
	})
	if !res.Applied || res.Reason != RebaseReasonRebased {
		t.Fatalf("expected rebased outcome, got %+v", res)
	}
	if res.Digest == deploy1Digest || !strings.Contains(res.Image, ":gen-3@"+res.Digest) {
		t.Fatalf("unexpected rebased image ref: %+v", res)
	}
	if res.Note != "Using current Node 24.22.3 runtime base for rollback" {
		t.Fatalf("unexpected deploy log note: %q", res.Note)
	}

	rebased, err := registry.ReadImageDetailForPlatform(context.Background(), srv.Client(), host, "tea-w1/app", res.Digest, "", platform)
	if err != nil {
		t.Fatalf("ReadImageDetail rebased: %v", err)
	}
	if rebased.DiffIDs[0] != commonV2Layer.diffID {
		t.Fatalf("expected common base layer swapped to v2: got %s, want %s", rebased.DiffIDs[0], commonV2Layer.diffID)
	}
	if rebased.DiffIDs[3] != appLayer.diffID {
		t.Fatalf("expected app layer preserved verbatim")
	}
	if rebased.Annotations[OCIBaseDigestAnnotation] != commonV2Digest || rebased.Annotations[NativePrimaryAnnotation] != nodeV2Ref {
		t.Fatalf("expected annotations updated to v2: %#v", rebased.Annotations)
	}
	if !slices.Contains(rebased.Env, "OS_PATCH=2") || !slices.Contains(rebased.Env, "NODE_VERSION=24.22.3") || !slices.Contains(rebased.Env, "APP_ENV=prod") {
		t.Fatalf("unexpected rebased env: %v", rebased.Env)
	}
	// The image is from before the home moved to /opt/render: it names no HOME,
	// so the service keeps root's, with what its build put there
	// (w8-routine/m1008).
	if slices.ContainsFunc(rebased.Env, func(e string) bool { return strings.HasPrefix(e, "HOME=") }) {
		t.Fatalf("a rollback moved the service's home: %v", rebased.Env)
	}

	// Rolling back AGAIN to that already-current rebased image must report already_current with no push!
	putsBefore := reg.putCount
	res2 := NativeRollbackRebase(context.Background(), RebaseNativeOptions{
		TargetImage:        res.Image,
		DestTag:            "gen-4",
		PlatformHTTPClient: srv.Client(),
		ExternalHTTPClient: srv.Client(),
		Platform:           &platform,
	})
	if res2.Applied || res2.Reason != RebaseReasonAlreadyCurrent || res2.Image != res.Image {
		t.Fatalf("expected already_current, got %+v", res2)
	}
	if res2.Note != "Running rollback on target's Node 24.22.3 runtime base (already current)" {
		t.Fatalf("unexpected already_current note: %q", res2.Note)
	}
	if reg.putCount != putsBefore {
		t.Fatalf("already_current must not push any manifest")
	}

	// Target deploy 1 remains untouched.
	gen1After, err := registry.ReadImageDetailForPlatform(context.Background(), srv.Client(), host, "tea-w1/app", "gen-1", "", platform)
	if err != nil || gen1After.Digest != deploy1Digest {
		t.Fatalf("deploy 1 was modified: err=%v digest=%s want=%s", err, gen1After.Digest, deploy1Digest)
	}
}

// A rollback reads today's runtime from bex's copy, as a build pulls it, not
// from Docker Hub, whose quota it would spend (w8-routine/m1004). The target
// is known by its upstream name, as every image built before the copies is.
func TestNativeRollbackRebaseReadsTheRuntimeFromItsCopy(t *testing.T) {
	saveRestoreNativeCatalog(t)
	reg, srv, host := newMockOCIRegistry(t)
	platform := registry.Platform{OS: "linux", Architecture: "amd64"}
	common := newMockLayer(t, "common", map[string]string{"etc/bex-base": "v1"})
	commonRef := host + "/bases/common@" + reg.pushImage(t, "bases/common", "v1", []string{"OS_PATCH=1"}, nil, []mockLayer{common})
	nativeCommonBase, nativeRuntimeArtifacts = commonRef, map[string]string{}
	old := "node:24-bookworm@" + exactDigest
	target := reg.pushImage(t, "tea-w1/app", "gen-1", []string{"NODE_VERSION=24.21.0"},
		NativeBaseAnnotations("node", "24", "24.21.0", false, commonRef, old, old), []mockLayer{common,
			newMockLayer(t, "COPY /usr/lib/os-release /opt/bex-primary-os-release", map[string]string{"opt/bex-primary-os-release": "bookworm"}),
			newMockLayer(t, "COPY /usr/local/ /usr/local/", map[string]string{"usr/local/bin/node": "24.21.0"}),
			newMockLayer(t, "COPY . .", map[string]string{"opt/render/project/src/app.js": "1"})})
	var asked []string
	external := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.Host+r.URL.Path)
		return nil, errors.New("not in this test")
	})}
	res := NativeRollbackRebase(t.Context(), RebaseNativeOptions{TargetImage: host + "/tea-w1/app:gen-1@" + target, DestTag: "gen-2",
		PlatformHTTPClient: srv.Client(), ExternalHTTPClient: external, Platform: &platform})
	line, _ := nativeToolchains[nativeNodeRuntime].find("24")
	_, digest, _ := strings.Cut(line.image, "@")
	if want := "ghcr.io/v2/bex-co/bex-cnb-run/manifests/" + digest; res.Applied || len(asked) == 0 || slices.ContainsFunc(asked, func(a string) bool { return a != want }) {
		t.Fatalf("asked %v, want only %s (%+v)", asked, want, res)
	}
}

func TestNativeRollbackRebaseDirectFromLegacyAndExactPin(t *testing.T) {
	saveRestoreNativeCatalog(t)
	reg, srv, host := newMockOCIRegistry(t)
	platform := registry.Platform{OS: "linux", Architecture: "amd64"}

	oldBaseLayer := newMockLayer(t, "node 24 old", map[string]string{"usr/local/bin/node": "24.10.0"})
	newBaseLayer := newMockLayer(t, "node 24 new", map[string]string{"usr/local/bin/node": "24.22.3"})
	appLayer := newMockLayer(t, "COPY . .", map[string]string{"opt/render/project/src/app.js": "legacy-app"})

	oldBaseDigest := reg.pushImage(t, "bases/node24", "old", []string{"NODE_VERSION=24.10.0"}, nil, []mockLayer{oldBaseLayer})
	newBaseDigest := reg.pushImage(t, "bases/node24", "new", []string{"NODE_VERSION=24.22.3"}, nil, []mockLayer{newBaseLayer})
	oldBaseRef := host + "/bases/node24@" + oldBaseDigest
	newBaseRef := host + "/bases/node24@" + newBaseDigest

	nativeCommonBase = ""
	nativeRuntimeArtifacts = map[string]string{}
	setNode24LineImage(newBaseRef)

	t.Run("legacy unannotated direct-FROM build matches bottom layers and rebases", func(t *testing.T) {
		targetDigest := reg.pushImage(t, "tea-w1/legacy", "gen-1",
			[]string{"NODE_VERSION=24.10.0"},
			nil, // no OCI annotations
			[]mockLayer{oldBaseLayer, appLayer},
			registry.HistoryEntry{CreatedBy: "COPY /opt/bex/load-env", EmptyLayer: true},
		)
		res := NativeRollbackRebase(context.Background(), RebaseNativeOptions{
			TargetImage:        host + "/tea-w1/legacy:gen-1@" + targetDigest,
			DestTag:            "gen-2",
			PlatformHTTPClient: srv.Client(),
			ExternalHTTPClient: srv.Client(),
			Platform:           &platform,
			ExtraKnownBases:    []NativeBaseRef{{Runtime: "node", Line: "24", Version: "24.10.0", Image: oldBaseRef}},
		})
		if !res.Applied || res.Reason != RebaseReasonRebased {
			t.Fatalf("expected legacy direct-FROM build to rebase, got %+v", res)
		}
		rebased, err := registry.ReadImageDetailForPlatform(context.Background(), srv.Client(), host, "tea-w1/legacy", res.Digest, "", platform)
		if err != nil {
			t.Fatal(err)
		}
		if rebased.DiffIDs[0] != newBaseLayer.diffID || rebased.DiffIDs[1] != appLayer.diffID {
			t.Fatalf("unexpected rebased diff IDs: %v", rebased.DiffIDs)
		}
	})

	t.Run("exact-pinned version is never silently upgraded to a newer patch", func(t *testing.T) {
		exactAnns := NativeBaseAnnotations("node", "24", "24.10.0", true, oldBaseRef, "", "")
		targetDigest := reg.pushImage(t, "tea-w1/exact", "gen-1",
			[]string{"NODE_VERSION=24.10.0"},
			exactAnns,
			[]mockLayer{oldBaseLayer, appLayer},
		)
		res := NativeRollbackRebase(context.Background(), RebaseNativeOptions{
			TargetImage:        host + "/tea-w1/exact:gen-1@" + targetDigest,
			DestTag:            "gen-2",
			PlatformHTTPClient: srv.Client(),
			ExternalHTTPClient: srv.Client(),
			Platform:           &platform,
		})
		if res.Applied || res.Reason != RebaseReasonAlreadyCurrent {
			t.Fatalf("exact-pinned direct-FROM build must stay on 24.10.0, got %+v", res)
		}
		if res.Note != "Running rollback on target's Node 24.10.0 runtime base (already current)" {
			t.Fatalf("unexpected note: %q", res.Note)
		}
	})
}

func TestNativeRollbackRebaseFallbacks(t *testing.T) {
	saveRestoreNativeCatalog(t)
	reg, srv, host := newMockOCIRegistry(t)
	platform := registry.Platform{OS: "linux", Architecture: "amd64"}

	baseLayer := newMockLayer(t, "base", map[string]string{"etc/os": "1"})
	appLayer := newMockLayer(t, "COPY . .", map[string]string{"opt/render/project/src/app.js": "1"})

	t.Run("unknown base falls back cleanly", func(t *testing.T) {
		d := reg.pushImage(t, "tea-w1/unknown", "gen-1", nil, nil, []mockLayer{baseLayer, appLayer})
		target := host + "/tea-w1/unknown:gen-1@" + d
		res := NativeRollbackRebase(context.Background(), RebaseNativeOptions{
			TargetImage:        target,
			DestTag:            "gen-2",
			PlatformHTTPClient: srv.Client(),
			ExternalHTTPClient: srv.Client(),
			Platform:           &platform,
		})
		if res.Applied || res.Reason != RebaseReasonUnknownBase || res.Image != target {
			t.Fatalf("expected unknown_base fallback, got %+v", res)
		}
		if !strings.Contains(res.Note, "Keeping target deploy's original image for rollback") {
			t.Fatalf("unexpected note: %q", res.Note)
		}
	})

	t.Run("missing current base for removed runtime version falls back cleanly", func(t *testing.T) {
		oldDigest := reg.pushImage(t, "bases/node12", "v1", []string{"NODE_VERSION=12.22.12"}, nil, []mockLayer{baseLayer})
		oldRef := host + "/bases/node12@" + oldDigest
		anns := NativeBaseAnnotations("node", "12", "12.22.12", false, oldRef, "", "")
		d := reg.pushImage(t, "tea-w1/eol", "gen-1", []string{"NODE_VERSION=12.22.12"}, anns, []mockLayer{baseLayer, appLayer})
		target := host + "/tea-w1/eol:gen-1@" + d

		res := NativeRollbackRebase(context.Background(), RebaseNativeOptions{
			TargetImage:        target,
			DestTag:            "gen-2",
			PlatformHTTPClient: srv.Client(),
			ExternalHTTPClient: srv.Client(),
			Platform:           &platform,
		})
		if res.Applied || res.Reason != RebaseReasonNoCurrentBase || res.Image != target {
			t.Fatalf("expected no_current_base fallback, got %+v", res)
		}
		if !strings.Contains(res.Note, "no current runtime base for Node 12.22.12") {
			t.Fatalf("unexpected note: %q", res.Note)
		}
	})

	t.Run("unreachable current base falls back with tenant-safe note", func(t *testing.T) {
		oldDigest := reg.pushImage(t, "bases/node24", "old", []string{"NODE_VERSION=24.10.0"}, nil, []mockLayer{baseLayer})
		newDigest := "sha256:" + strings.Repeat("e", 64)
		oldRef := host + "/bases/node24@" + oldDigest
		newRef := host + "/bases/unreachable@" + newDigest
		nativeCommonBase = ""
		setNode24LineImage(newRef)
		reg.mu.Lock()
		reg.failGetPath = "/bases/unreachable/"
		reg.mu.Unlock()
		defer func() {
			reg.mu.Lock()
			reg.failGetPath = ""
			reg.mu.Unlock()
		}()

		anns := NativeBaseAnnotations("node", "24", "24.10.0", false, oldRef, "", "")
		d := reg.pushImage(t, "tea-w1/neterr", "gen-1", []string{"NODE_VERSION=24.10.0"}, anns, []mockLayer{baseLayer, appLayer})
		target := host + "/tea-w1/neterr:gen-1@" + d

		res := NativeRollbackRebase(context.Background(), RebaseNativeOptions{
			TargetImage:        target,
			DestTag:            "gen-2",
			PlatformHTTPClient: srv.Client(),
			ExternalHTTPClient: srv.Client(),
			Platform:           &platform,
		})
		if res.Applied || res.Reason != RebaseReasonFallbackError || res.Image != target || res.Err == nil {
			t.Fatalf("expected fallback_error, got %+v", res)
		}
		// Note must never leak registry hostnames or raw internal URLs.
		if strings.Contains(res.Note, host) || strings.Contains(res.Note, "http") || strings.Contains(res.Note, "tea-w1") {
			t.Fatalf("tenant note leaked internal details: %q", res.Note)
		}
	})
}

// An Elixir service's Erlang is never its official image's (w8-routine/m1007):
// bex compiled it for the common base, or its own build did. So the official
// image the build was made from says whether a rollback's runtime is current. A
// 1.17 build from before w8-routine/634 has that image's own, which can be
// swapped for a later one's.
func TestCompiledErlangIsCurrentWithItsOfficialImage(t *testing.T) {
	image := func(line string) string {
		found, _ := nativeToolchains[nativeElixirRuntime].find(line)
		return found.image
	}
	for name, tc := range map[string]struct {
		line, primary, artifact string
		changed, swap           bool
	}{
		"bex compiled it":                     {"1.18", image("1.18"), shippedErlang("28.5.0.11"), false, false},
		"its own build did":                   {"1.18", image("1.18"), "", false, false},
		"an older official image":             {"1.18", "elixir:1.18@" + exactDigest, shippedErlang("28.5.0.11"), true, false},
		"older, compiled by build":            {"1.18", "elixir:1.18@" + exactDigest, "", true, false},
		"1.17, bex compiled it":               {"1.17", image("1.17"), shippedErlang("27.3.4.21"), false, false},
		"1.17, an older official image":       {"1.17", "elixir:1.17@" + exactDigest, shippedErlang("27.3.4.21"), true, false},
		"1.17, the official image's own":      {"1.17", image("1.17"), image("1.17"), false, false},
		"1.17, an older official image's own": {"1.17", "elixir:1.17@" + exactDigest, "elixir:1.17@" + exactDigest, true, true},
	} {
		target, reason, ok := CurrentNativeBase(IdentifiedNativeBase{Runtime: nativeElixirRuntime, Line: tc.line, CommonBase: true,
			Primary: tc.primary, PrimaryArtifact: tc.artifact, PrimaryLayerIdx: 2})
		if !ok || target.PrimaryChanged != tc.changed || target.CanSwapPrimary != tc.swap {
			t.Errorf("%s: %+v %q %v, want changed %v and swap %v", name, target, reason, ok, tc.changed, tc.swap)
		}
	}
}
