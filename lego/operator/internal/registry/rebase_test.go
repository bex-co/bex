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

package registry

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/klauspost/compress/zstd"
)

type fakeRegistry struct {
	mu        sync.Mutex
	manifests map[string]fakeManifest // repo + ":" + ref
	blobs     map[string][]byte       // repo + "@" + digest
	uploads   map[string]*bytes.Buffer
	nextID    int
}

type fakeManifest struct {
	mediaType string
	body      []byte
	digest    string
}

func newFakeRegistry(t *testing.T) (*fakeRegistry, *httptest.Server, string) {
	t.Helper()
	fr := &fakeRegistry{
		manifests: map[string]fakeManifest{},
		blobs:     map[string][]byte{},
		uploads:   map[string]*bytes.Buffer{},
	}
	srv := httptest.NewServer(fr)
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	return fr, srv, host
}

func (f *fakeRegistry) putBlob(repo string, data []byte) string {
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	f.mu.Lock()
	f.blobs[repo+"@"+digest] = slices.Clone(data)
	f.mu.Unlock()
	return digest
}

func (f *fakeRegistry) putManifest(repo, tag, mediaType string, body []byte) string {
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(body))
	f.mu.Lock()
	m := fakeManifest{mediaType: mediaType, body: slices.Clone(body), digest: digest}
	if tag != "" {
		f.manifests[repo+":"+tag] = m
	}
	f.manifests[repo+":"+digest] = m
	f.mu.Unlock()
	return digest
}

func (f *fakeRegistry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v2/")
	if path == "" {
		w.WriteHeader(http.StatusOK)
		return
	}
	if idx := strings.Index(path, "/manifests/"); idx > 0 {
		repo, ref := path[:idx], path[idx+len("/manifests/"):]
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			m, ok := f.manifests[repo+":"+ref]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", m.mediaType)
			w.Header().Set("Docker-Content-Digest", m.digest)
			if r.Method == http.MethodGet {
				_, _ = w.Write(m.body)
			}
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			digest := fmt.Sprintf("sha256:%x", sha256.Sum256(body))
			m := fakeManifest{mediaType: r.Header.Get("Content-Type"), body: body, digest: digest}
			f.manifests[repo+":"+ref] = m
			f.manifests[repo+":"+digest] = m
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
			f.mu.Lock()
			f.nextID++
			id := fmt.Sprintf("up-%d", f.nextID)
			f.uploads[id] = &bytes.Buffer{}
			f.mu.Unlock()
			w.Header().Set("Location", "/v2/"+repo+"/blobs/uploads/"+id)
			w.WriteHeader(http.StatusAccepted)
		case http.MethodPatch:
			chunk, _ := io.ReadAll(r.Body)
			f.mu.Lock()
			buf, ok := f.uploads[tail]
			if ok {
				_, _ = buf.Write(chunk)
			}
			f.mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Location", "/v2/"+repo+"/blobs/uploads/"+tail)
			w.WriteHeader(http.StatusAccepted)
		case http.MethodPut:
			chunk, _ := io.ReadAll(r.Body)
			f.mu.Lock()
			buf, ok := f.uploads[tail]
			if !ok {
				f.mu.Unlock()
				http.NotFound(w, r)
				return
			}
			_, _ = buf.Write(chunk)
			data := slices.Clone(buf.Bytes())
			digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
			if want := r.URL.Query().Get("digest"); want != "" && want != digest {
				f.mu.Unlock()
				http.Error(w, "digest mismatch", http.StatusBadRequest)
				return
			}
			f.blobs[repo+"@"+digest] = data
			delete(f.uploads, tail)
			f.mu.Unlock()
			w.Header().Set("Docker-Content-Digest", digest)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
		return
	}
	if idx := strings.Index(path, "/blobs/"); idx > 0 {
		repo, digest := path[:idx], path[idx+len("/blobs/"):]
		f.mu.Lock()
		defer f.mu.Unlock()
		data, ok := f.blobs[repo+"@"+digest]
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

func makeTarLayer(t *testing.T, files map[string]string, symlinks map[string]string, useZstd bool) (compressed []byte, diffID string, mediaType string) {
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
	linkNames := make([]string, 0, len(symlinks))
	for k := range symlinks {
		linkNames = append(linkNames, k)
	}
	slices.Sort(linkNames)
	for _, name := range linkNames {
		if err := tw.WriteHeader(&tar.Header{
			Name:     name,
			Mode:     0o777,
			Typeflag: tar.TypeSymlink,
			Linkname: symlinks[name],
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	diffID = fmt.Sprintf("sha256:%x", sha256.Sum256(raw.Bytes()))
	var out bytes.Buffer
	if useZstd {
		zw, err := zstd.NewWriter(&out)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := zw.Write(raw.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return out.Bytes(), diffID, ociLayerZstdMediaType
	}
	gw := gzip.NewWriter(&out)
	if _, err := gw.Write(raw.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes(), diffID, ociLayerGzipMediaType
}

type builtLayer struct {
	data      []byte
	diffID    string
	mediaType string
	createdBy string
}

func pushFakeImage(t *testing.T, fr *fakeRegistry, repo, tag string, env []string, labels map[string]string, cmd []string, annotations map[string]string, layers []builtLayer) string {
	t.Helper()
	layerDescs := make([]LayerDescriptor, 0, len(layers))
	diffIDs := make([]string, 0, len(layers))
	history := make([]HistoryEntry, 0, len(layers))
	for _, l := range layers {
		d := fr.putBlob(repo, l.data)
		layerDescs = append(layerDescs, LayerDescriptor{
			MediaType: l.mediaType,
			Digest:    d,
			Size:      int64(len(l.data)),
		})
		diffIDs = append(diffIDs, l.diffID)
		history = append(history, HistoryEntry{CreatedBy: l.createdBy})
	}
	cfg := map[string]any{
		"os":           "linux",
		"architecture": "amd64",
		"config": map[string]any{
			"Env":    env,
			"Labels": labels,
			"Cmd":    cmd,
		},
		"rootfs": map[string]any{
			"type":     "layers",
			"diff_ids": diffIDs,
		},
		"history": history,
	}
	cfgBytes, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	cfgDigest := fr.putBlob(repo, cfgBytes)
	manifest := map[string]any{
		"schemaVersion": 2,
		"mediaType":     ociManifestMediaType,
		"config": map[string]any{
			"mediaType": ociConfigMediaType,
			"digest":    cfgDigest,
			"size":      len(cfgBytes),
		},
		"layers": layerDescs,
	}
	if len(annotations) > 0 {
		manifest["annotations"] = annotations
	}
	manifestBytes, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	return fr.putManifest(repo, tag, ociManifestMediaType, manifestBytes)
}

func readTarEntries(t *testing.T, blob []byte, mediaType string) (files map[string]string, symlinks map[string]string) {
	t.Helper()
	var r io.Reader
	if strings.Contains(mediaType, "zstd") {
		zr, err := zstd.NewReader(bytes.NewReader(blob))
		if err != nil {
			t.Fatal(err)
		}
		defer zr.Close()
		r = zr
	} else {
		gr, err := gzip.NewReader(bytes.NewReader(blob))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = gr.Close() }()
		r = gr
	}
	files = map[string]string{}
	symlinks = map[string]string{}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return files, symlinks
		}
		if err != nil {
			t.Fatal(err)
		}
		switch hdr.Typeflag {
		case tar.TypeReg:
			body, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			files[hdr.Name] = string(body)
		case tar.TypeSymlink:
			symlinks[hdr.Name] = hdr.Linkname
		}
	}
}

func TestParseImageRef(t *testing.T) {
	d := "sha256:" + strings.Repeat("a", 64)
	for _, tc := range []struct {
		ref      string
		host     string
		repo     string
		tag      string
		digest   string
		expected bool
	}{
		{"node:24-bookworm@" + d, "registry-1.docker.io", "library/node", "24-bookworm", d, true},
		{"ghcr.io/bex-co/bex-cnb-run@" + d, "ghcr.io", "bex-co/bex-cnb-run", "", d, true},
		{"localhost:5000/tea-w1/app:gen-1@" + d, "localhost:5000", "tea-w1/app", "gen-1", d, true},
		{"docker.io/oven/bun:1.4@" + d, "registry-1.docker.io", "oven/bun", "1.4", d, true},
		{"not-a-ref", "", "", "", "", false},
		{"bad ref:1", "", "", "", "", false},
	} {
		host, repo, tag, digest, ok := ParseImageRef(tc.ref)
		if ok != tc.expected || host != tc.host || repo != tc.repo || tag != tc.tag || digest != tc.digest {
			t.Errorf("ParseImageRef(%q) = (%q,%q,%q,%q,%v), want (%q,%q,%q,%q,%v)",
				tc.ref, host, repo, tag, digest, ok, tc.host, tc.repo, tc.tag, tc.digest, tc.expected)
		}
	}
}

func TestRebaseImageSwapsBaseAndPreservesAppAndTarget(t *testing.T) {
	fr, srv, host := newFakeRegistry(t)
	client := srv.Client()
	platform := Platform{OS: "linux", Architecture: "amd64"}

	oldBaseData, oldBaseDiff, oldBaseMT := makeTarLayer(t, map[string]string{"etc/os-patch": "v1"}, nil, false)
	newBaseData, newBaseDiff, newBaseMT := makeTarLayer(t, map[string]string{"etc/os-patch": "v2"}, nil, false)
	appData, appDiff, appMT := makeTarLayer(t, map[string]string{"opt/render/project/src/app.js": "console.log('deploy-1')"}, nil, true)

	oldBaseDigest := pushFakeImage(t, fr, "bases/node", "v1",
		[]string{"NODE_VERSION=24.10.0", "SHARED=old"},
		nil, nil, nil,
		[]builtLayer{{data: oldBaseData, diffID: oldBaseDiff, mediaType: oldBaseMT, createdBy: "base v1"}},
	)
	newBaseDigest := pushFakeImage(t, fr, "bases/node", "v2",
		[]string{"NODE_VERSION=24.22.3", "SHARED=new", "NEW_BASE_VAR=yes"},
		nil, nil, nil,
		[]builtLayer{{data: newBaseData, diffID: newBaseDiff, mediaType: newBaseMT, createdBy: "base v2"}},
	)
	targetDigest := pushFakeImage(t, fr, "tea-w1/app", "gen-1",
		[]string{"NODE_VERSION=24.10.0", "SHARED=app-override", "APP_ENV=prod"},
		map[string]string{"org.opencontainers.image.revision": "commit-1"},
		[]string{"/bin/bash", "-c", "node app.js"},
		map[string]string{
			OCIBaseNameAnnotation:   host + "/bases/node:v1",
			OCIBaseDigestAnnotation: oldBaseDigest,
		},
		[]builtLayer{
			{data: oldBaseData, diffID: oldBaseDiff, mediaType: oldBaseMT, createdBy: "base v1"},
			{data: appData, diffID: appDiff, mediaType: appMT, createdBy: "COPY . ."},
		},
	)

	targetDetail, err := ReadImageDetailForPlatform(context.Background(), client, host, "tea-w1/app", targetDigest, "", platform)
	if err != nil {
		t.Fatalf("ReadImageDetail target: %v", err)
	}
	newBaseDetail, err := ReadImageDetailForPlatform(context.Background(), client, host, "bases/node", newBaseDigest, "", platform)
	if err != nil {
		t.Fatalf("ReadImageDetail newBase: %v", err)
	}

	rebasedDigest, err := RebaseImage(context.Background(), RebaseOptions{
		Target:         targetDetail,
		SwapBase:       true,
		BaseLayerCount: 1,
		BaseHistoryLen: 1,
		OldBaseEnv:     []string{"NODE_VERSION=24.10.0", "SHARED=old"},
		NewBase:        ImageSource{HTTPClient: client, RegistryHost: host, Repo: "bases/node", Reference: newBaseDigest},
		NewBaseDetail:  newBaseDetail,
		DestHTTPClient: client,
		DestRegistry:   host,
		DestRepo:       "tea-w1/app",
		DestTag:        "gen-3",
		Annotations: map[string]string{
			OCIBaseNameAnnotation:   host + "/bases/node:v2",
			OCIBaseDigestAnnotation: newBaseDigest,
		},
	})
	if err != nil {
		t.Fatalf("RebaseImage: %v", err)
	}
	if rebasedDigest == targetDigest {
		t.Fatalf("rebased digest must differ from target digest %s", targetDigest)
	}

	rebased, err := ReadImageDetailForPlatform(context.Background(), client, host, "tea-w1/app", "gen-3", "", platform)
	if err != nil {
		t.Fatalf("ReadImageDetail rebased: %v", err)
	}
	if rebased.Digest != rebasedDigest {
		t.Fatalf("gen-3 digest = %s, want %s", rebased.Digest, rebasedDigest)
	}
	if len(rebased.Layers) != 2 {
		t.Fatalf("expected 2 layers, got %d", len(rebased.Layers))
	}
	if rebased.DiffIDs[0] != newBaseDiff || rebased.DiffIDs[1] != appDiff {
		t.Fatalf("unexpected DiffIDs: %v", rebased.DiffIDs)
	}
	if rebased.Layers[1].Digest != targetDetail.Layers[1].Digest {
		t.Fatalf("app layer digest changed: got %s, want %s", rebased.Layers[1].Digest, targetDetail.Layers[1].Digest)
	}
	envMap := map[string]string{}
	for _, e := range rebased.Env {
		k, v, _ := strings.Cut(e, "=")
		envMap[k] = v
	}
	if envMap["NODE_VERSION"] != "24.22.3" || envMap["SHARED"] != "app-override" || envMap["APP_ENV"] != "prod" || envMap["NEW_BASE_VAR"] != "yes" {
		t.Fatalf("unexpected merged env: %#v", envMap)
	}
	if rebased.Annotations[OCIBaseDigestAnnotation] != newBaseDigest {
		t.Fatalf("rebased annotations missing new base digest: %#v", rebased.Annotations)
	}
	if rebased.Labels["org.opencontainers.image.revision"] != "commit-1" || !slices.Equal(rebased.Cmd, []string{"/bin/bash", "-c", "node app.js"}) {
		t.Fatalf("app config not preserved: labels=%v cmd=%v", rebased.Labels, rebased.Cmd)
	}

	// Target deploy 1's stored artifact must remain untouched.
	gen1After, err := ReadImageDetailForPlatform(context.Background(), client, host, "tea-w1/app", "gen-1", "", platform)
	if err != nil {
		t.Fatalf("ReadImageDetail gen-1 after rebase: %v", err)
	}
	if gen1After.Digest != targetDigest {
		t.Fatalf("target deploy gen-1 was modified: got %s, want %s", gen1After.Digest, targetDigest)
	}
}

func TestRebaseImagePrimarySwapExtractsSubtreeWithWhiteouts(t *testing.T) {
	fr, srv, host := newFakeRegistry(t)
	client := srv.Client()
	platform := Platform{OS: "linux", Architecture: "amd64"}

	commonData, commonDiff, commonMT := makeTarLayer(t, map[string]string{"etc/debian_version": "12.9"}, nil, false)
	oldPrimaryData, oldPrimaryDiff, oldPrimaryMT := makeTarLayer(t, map[string]string{
		"usr/local/bin/node": "node-24.14.1",
	}, nil, true)
	oldBrotliData, oldBrotliDiff, oldBrotliMT := makeTarLayer(t, map[string]string{
		"usr/share/bex-node-brotli/version": "old-patch",
	}, nil, true)
	appData, appDiff, appMT := makeTarLayer(t, map[string]string{
		"opt/render/project/src/server.js": "deploy-1-code",
	}, nil, true)

	// New donor image has two layers: layer 1 has stale files + unrelated /etc,
	// layer 2 deletes one file via whiteout, replaces bin/node, adds a symlink,
	// and updates /usr/share/bex-node-brotli.
	donorL1, donorD1, donorMT1 := makeTarLayer(t, map[string]string{
		"etc/ignore-me":                     "not-in-usr-local",
		"usr/local/bin/node":                "stale-node",
		"usr/local/bin/removed-tool":        "gone",
		"usr/local/lib/kept.txt":            "kept",
		"usr/share/bex-node-brotli/version": "new-patch",
	}, nil, false)
	donorL2, donorD2, donorMT2 := makeTarLayer(t, map[string]string{
		"usr/local/bin/node":             "node-24.22.3",
		"usr/local/bin/.wh.removed-tool": "",
	}, map[string]string{
		"usr/local/bin/npm": "../lib/npm.js",
	}, false)

	donorDigest := pushFakeImage(t, fr, "bases/donor", "v2",
		[]string{"NODE_VERSION=24.22.3"},
		nil, nil, nil,
		[]builtLayer{
			{data: donorL1, diffID: donorD1, mediaType: donorMT1, createdBy: "donor l1"},
			{data: donorL2, diffID: donorD2, mediaType: donorMT2, createdBy: "donor l2"},
		},
	)
	targetDigest := pushFakeImage(t, fr, "tea-w1/app", "gen-1",
		[]string{"NODE_VERSION=24.14.1", "PORT=10000"},
		nil, []string{"/bin/bash", "-c", "node server.js"}, nil,
		[]builtLayer{
			{data: commonData, diffID: commonDiff, mediaType: commonMT, createdBy: "common base"},
			{data: oldPrimaryData, diffID: oldPrimaryDiff, mediaType: oldPrimaryMT, createdBy: "COPY --link --from=old /usr/local/ /usr/local/"},
			{data: oldBrotliData, diffID: oldBrotliDiff, mediaType: oldBrotliMT, createdBy: "COPY --link --from=old /usr/share/bex-node-brotli /usr/share/bex-node-brotli"},
			{data: appData, diffID: appDiff, mediaType: appMT, createdBy: "COPY . ."},
		},
	)

	targetDetail, err := ReadImageDetailForPlatform(context.Background(), client, host, "tea-w1/app", targetDigest, "", platform)
	if err != nil {
		t.Fatal(err)
	}
	donorDetail, err := ReadImageDetailForPlatform(context.Background(), client, host, "bases/donor", donorDigest, "", platform)
	if err != nil {
		t.Fatal(err)
	}

	rebasedDigest, err := RebaseImage(context.Background(), RebaseOptions{
		Target:         targetDetail,
		SwapBase:       false,
		BaseLayerCount: 1,
		BaseHistoryLen: 1,
		PrimarySwap: &PrimaryLayerSwap{
			LayerIndex:       1,
			BrotliLayerIndex: 2,
			NewPrimary:       ImageSource{HTTPClient: client, RegistryHost: host, Repo: "bases/donor", Reference: donorDigest},
			NewPrimaryDetail: donorDetail,
		},
		UpdateEnvKeys:  []string{"NODE_VERSION"},
		DestHTTPClient: client,
		DestRegistry:   host,
		DestRepo:       "tea-w1/app",
		DestTag:        "gen-4",
	})
	if err != nil {
		t.Fatalf("RebaseImage primary swap: %v", err)
	}

	rebased, err := ReadImageDetailForPlatform(context.Background(), client, host, "tea-w1/app", rebasedDigest, "", platform)
	if err != nil {
		t.Fatal(err)
	}
	if len(rebased.Layers) != 4 {
		t.Fatalf("expected 4 layers, got %d", len(rebased.Layers))
	}
	// Common base layer 0 and app layer 3 stayed untouched.
	if rebased.Layers[0].Digest != targetDetail.Layers[0].Digest {
		t.Fatalf("common base layer should be untouched")
	}
	if rebased.Layers[3].Digest != targetDetail.Layers[3].Digest {
		t.Fatalf("app layer should be untouched")
	}

	// Verify synthesized /usr/local/ layer contents (whiteout applied, /etc excluded, symlink kept).
	fr.mu.Lock()
	primaryBlob := fr.blobs["tea-w1/app@"+rebased.Layers[1].Digest]
	brotliBlob := fr.blobs["tea-w1/app@"+rebased.Layers[2].Digest]
	fr.mu.Unlock()
	files, symlinks := readTarEntries(t, primaryBlob, rebased.Layers[1].MediaType)
	if files["usr/local/bin/node"] != "node-24.22.3" || files["usr/local/lib/kept.txt"] != "kept" {
		t.Fatalf("unexpected primary files: %#v", files)
	}
	if _, exists := files["usr/local/bin/removed-tool"]; exists {
		t.Fatalf("whiteout file survived extraction: %#v", files)
	}
	if _, exists := files["etc/ignore-me"]; exists {
		t.Fatalf("non-/usr/local file leaked into primary layer: %#v", files)
	}
	if symlinks["usr/local/bin/npm"] != "../lib/npm.js" {
		t.Fatalf("missing symlink in primary layer: %#v", symlinks)
	}
	brotliFiles, _ := readTarEntries(t, brotliBlob, rebased.Layers[2].MediaType)
	if brotliFiles["usr/share/bex-node-brotli/version"] != "new-patch" {
		t.Fatalf("unexpected brotli layer files: %#v", brotliFiles)
	}
	if !slices.Contains(rebased.Env, "NODE_VERSION=24.22.3") || !slices.Contains(rebased.Env, "PORT=10000") {
		t.Fatalf("expected updated NODE_VERSION and preserved PORT in env: %v", rebased.Env)
	}
}
