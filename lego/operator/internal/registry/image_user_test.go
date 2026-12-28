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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func buildTarLayer(t *testing.T, compression string, files map[string]string) (mediaType string, blob []byte, digest string) {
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

	var out bytes.Buffer
	switch compression {
	case "gzip":
		gw := gzip.NewWriter(&out)
		if _, err := gw.Write(raw.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err := gw.Close(); err != nil {
			t.Fatal(err)
		}
		mediaType = "application/vnd.oci.image.layer.v1.tar+gzip"
	case "zstd":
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
		mediaType = "application/vnd.oci.image.layer.v1.tar+zstd"
	case "tar":
		out = raw
		mediaType = "application/vnd.oci.image.layer.v1.tar"
	default:
		t.Fatalf("unknown compression %q", compression)
	}
	blob = out.Bytes()
	digest = fmt.Sprintf("sha256:%x", sha256.Sum256(blob))
	return mediaType, blob, digest
}

type testImageLayer struct {
	mediaType string
	blob      []byte
	digest    string
}

type fakeUserRegistry struct {
	server    *httptest.Server
	host      string
	layerGets atomic.Int32
}

func newFakeUserRegistry(t *testing.T, repo, ref, userSpec string, layers []testImageLayer) *fakeUserRegistry {
	t.Helper()
	cfgDoc := map[string]any{
		"os":           "linux",
		"architecture": "amd64",
		"config": map[string]any{
			"User": userSpec,
		},
	}
	cfgBytes, err := json.Marshal(cfgDoc)
	if err != nil {
		t.Fatal(err)
	}
	cfgDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(cfgBytes))

	layerDescriptors := make([]map[string]any, 0, len(layers))
	blobs := map[string][]byte{cfgDigest: cfgBytes}
	for _, l := range layers {
		layerDescriptors = append(layerDescriptors, map[string]any{
			"mediaType": l.mediaType,
			"digest":    l.digest,
			"size":      len(l.blob),
		})
		blobs[l.digest] = l.blob
	}
	manifestBytes, err := json.Marshal(map[string]any{
		"schemaVersion": 2,
		"mediaType":     "application/vnd.oci.image.manifest.v1+json",
		"config":        map[string]any{"digest": cfgDigest, "size": len(cfgBytes)},
		"layers":        layerDescriptors,
	})
	if err != nil {
		t.Fatal(err)
	}
	manifestDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(manifestBytes))

	reg := &fakeUserRegistry{}
	reg.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/" + repo + "/manifests/" + ref, "/v2/" + repo + "/manifests/" + manifestDigest:
			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			_, _ = w.Write(manifestBytes)
		default:
			if d, ok := strings.CutPrefix(r.URL.Path, "/v2/"+repo+"/blobs/"); ok {
				if data, ok := blobs[d]; ok {
					if d != cfgDigest {
						reg.layerGets.Add(1)
					}
					_, _ = w.Write(data)
					return
				}
			}
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(reg.server.Close)
	reg.host = strings.TrimPrefix(reg.server.URL, "http://")
	return reg
}

func TestReadImageUserForms(t *testing.T) {
	layer := func(comp string, files map[string]string) testImageLayer {
		mt, b, d := buildTarLayer(t, comp, files)
		return testImageLayer{mediaType: mt, blob: b, digest: d}
	}

	passwd := "root:x:0:0:root:/root:/bin/sh\nsuperadmin:x:0:0:alias:/root:/bin/sh\nwww-data:x:33:33:www-data:/var/www:/usr/sbin/nologin\nnobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin\nrabbitmq:x:999:999::/var/lib/rabbitmq:/bin/sh\nnonroot:x:65532:65532:nonroot:/home/nonroot:/sbin/nologin\n"
	group := "root:x:0:\nwww-data:x:33:\nrabbitmq:x:999:\nnonroot:x:65532:\n"

	for _, tc := range []struct {
		name          string
		userSpec      string
		layers        []testImageLayer
		want          ImageUser
		wantLayerGets int32
		wantUnknown   bool
	}{
		{
			name:          "empty user is root with zero layer reads",
			userSpec:      "",
			layers:        []testImageLayer{layer("gzip", map[string]string{"etc/passwd": passwd})},
			want:          ImageUser{UID: 0, GID: 0},
			wantLayerGets: 0,
		},
		{
			name:          "explicit root user needs zero layer reads",
			userSpec:      "root:root",
			layers:        []testImageLayer{layer("gzip", map[string]string{"etc/passwd": passwd})},
			want:          ImageUser{UID: 0, GID: 0},
			wantLayerGets: 0,
		},
		{
			name:          "named alias resolving to uid 0 treats image as root",
			userSpec:      "superadmin",
			layers:        []testImageLayer{layer("gzip", map[string]string{"etc/passwd": passwd})},
			want:          ImageUser{UID: 0, GID: 0},
			wantLayerGets: 1,
		},
		{
			name:          "numeric uid:gid with gid 0 (elasticsearch) needs zero layer reads",
			userSpec:      "1000:0",
			layers:        []testImageLayer{layer("gzip", map[string]string{"etc/passwd": passwd})},
			want:          ImageUser{UID: 1000, GID: 0},
			wantLayerGets: 0,
		},
		{
			name:          "bare numeric uid (chainguard minio) reads primary gid from passwd",
			userSpec:      "65532",
			layers:        []testImageLayer{layer("gzip", map[string]string{"etc/passwd": passwd})},
			want:          ImageUser{UID: 65532, GID: 65532},
			wantLayerGets: 1,
		},
		{
			name:          "bare numeric uid with no passwd (scratch/distroless) falls back to gid 0",
			userSpec:      "65532",
			layers:        []testImageLayer{layer("gzip", map[string]string{"bin/app": "elf"})},
			want:          ImageUser{UID: 65532, GID: 0},
			wantLayerGets: 1,
		},
		{
			name:     "numeric uid with named group skips lower passwd layer once group is found",
			userSpec: "65532:nonroot",
			layers: []testImageLayer{
				layer("gzip", map[string]string{"etc/passwd": passwd}),
				layer("gzip", map[string]string{"etc/group": group}),
			},
			want:          ImageUser{UID: 65532, GID: 65532},
			wantLayerGets: 1,
		},
		{
			name:     "named user with numeric gid 0 reads passwd only",
			userSpec: "www-data:0",
			layers: []testImageLayer{
				layer("gzip", map[string]string{"etc/group": group}),
				layer("gzip", map[string]string{"etc/passwd": passwd}),
			},
			want:          ImageUser{UID: 33, GID: 0},
			wantLayerGets: 1,
		},
		{
			name:     "named user:group (wordpress www-data:www-data) across gzip layers stops early",
			userSpec: "www-data:www-data",
			layers: []testImageLayer{
				layer("gzip", map[string]string{"should/not/be/read": "base"}),
				layer("gzip", map[string]string{"etc/passwd": passwd, "etc/group": group}),
				layer("gzip", map[string]string{"app/index.php": "hi"}),
			},
			want:          ImageUser{UID: 33, GID: 33},
			wantLayerGets: 2, // top layer + middle layer; bottom layer skipped!
		},
		{
			name:          "named user alone (prometheus nobody) on zstd layer",
			userSpec:      "nobody",
			layers:        []testImageLayer{layer("zstd", map[string]string{"etc/passwd": passwd})},
			want:          ImageUser{UID: 65534, GID: 65534},
			wantLayerGets: 1,
		},
		{
			name:     "named user:group (rabbitmq) on uncompressed tar layer with top layer override",
			userSpec: "rabbitmq:rabbitmq",
			layers: []testImageLayer{
				layer("tar", map[string]string{"etc/passwd": "rabbitmq:x:101:101::/:/bin/sh\n", "etc/group": group}),
				layer("tar", map[string]string{"etc/passwd": passwd}),
			},
			want:          ImageUser{UID: 999, GID: 999},
			wantLayerGets: 2, // top has passwd, bottom has group
		},
		{
			name:     "whiteout hides lower etc/passwd and fails closed",
			userSpec: "nobody",
			layers: []testImageLayer{
				layer("gzip", map[string]string{"etc/passwd": passwd}),
				layer("gzip", map[string]string{"etc/.wh.passwd": ""}),
			},
			wantLayerGets: 1,
			wantUnknown:   true,
		},
		{
			name:          "unknown user name fails closed",
			userSpec:      "ghost",
			layers:        []testImageLayer{layer("gzip", map[string]string{"etc/passwd": passwd})},
			wantLayerGets: 1,
			wantUnknown:   true,
		},
		{
			name:          "unknown group name fails closed",
			userSpec:      "www-data:no-such-group",
			layers:        []testImageLayer{layer("gzip", map[string]string{"etc/passwd": passwd, "etc/group": group})},
			wantLayerGets: 1,
			wantUnknown:   true,
		},
		{
			name:          "negative numeric uid fails closed with zero layer reads",
			userSpec:      "-1:0",
			layers:        []testImageLayer{layer("gzip", map[string]string{"etc/passwd": passwd})},
			wantLayerGets: 0,
			wantUnknown:   true,
		},
		{
			name:          "out-of-range numeric uid fails closed with zero layer reads",
			userSpec:      "4294967296:0",
			layers:        []testImageLayer{layer("gzip", map[string]string{"etc/passwd": passwd})},
			wantLayerGets: 0,
			wantUnknown:   true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reg := newFakeUserRegistry(t, "acme/app", "v1", tc.userSpec, tc.layers)
			got, err := readImageUser(context.Background(), reg.server.Client(), reg.host, "acme/app", "v1", "", DefaultPlatform)
			if tc.wantUnknown {
				if _, ok := errors.AsType[*UnknownImageUserError](err); !ok {
					t.Fatalf("readImageUser err = %v, want *UnknownImageUserError", err)
				}
			} else if err != nil {
				t.Fatalf("readImageUser err = %v", err)
			} else if got != tc.want {
				t.Fatalf("readImageUser = %+v, want %+v", got, tc.want)
			}
			if gets := reg.layerGets.Load(); gets != tc.wantLayerGets {
				t.Errorf("layer GETs = %d, want %d", gets, tc.wantLayerGets)
			}
		})
	}
}

// w9-routine/178: a layer whose bytes are not what its media type says ends the
// read for good, and one whose download breaks off is read again.
func TestReadImageUserTellsADamagedLayerFromAFailedRead(t *testing.T) {
	files := map[string]string{"etc/passwd": "app:x:1000:1000::/app:/bin/sh\n"}
	for _, compression := range []string{"gzip", "zstd"} {
		mediaType, blob, digest := buildTarLayer(t, compression, files)
		reg := newFakeUserRegistry(t, "acme/app", "v1", "app", []testImageLayer{{mediaType: mediaType, blob: blob, digest: digest}})
		_, err := readImageUser(t.Context(), cutAnswers(reg.server.Client(), "/blobs/"+digest), reg.host, "acme/app", "v1", "", DefaultPlatform)
		if _, ok := errors.AsType[*TransientError](err); !ok {
			t.Errorf("a %s layer cut halfway: err = %#v (%v), want a transient failure", compression, err, err)
		}

		junk := []byte("not a layer")
		reg = newFakeUserRegistry(t, "acme/app", "v1", "app", []testImageLayer{{mediaType: mediaType, blob: junk, digest: fmt.Sprintf("sha256:%x", sha256.Sum256(junk))}})
		_, err = readImageUser(t.Context(), reg.server.Client(), reg.host, "acme/app", "v1", "", DefaultPlatform)
		if unusable, ok := errors.AsType[*UnusableImageError](err); !ok || unusable.Platform != "" {
			t.Errorf("a damaged %s layer: err = %#v (%v), want an unusable image", compression, err, err)
		}
	}
}
