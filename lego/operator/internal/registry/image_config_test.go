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
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	boundedhttp "github.com/bex-co/bex/lego/operator/internal/httpclient"
	"github.com/bex-co/bex/lego/types/imageplatform"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func imageMetadataFixture(t *testing.T) (*http.Client, string, map[string][]byte) {
	t.Helper()
	config := []byte(`{"architecture":"amd64","os":"linux","history":[{"created_by":"# debian.sh --arch 'amd64' out/ 'bookworm' '@1749513600'"}],"config":{"Env":["PYTHON_VERSION=3.14.8","PATH=/usr/local/bin:/usr/bin"],"ExposedPorts":{"9009/tcp":{},"8123/tcp":{},"9000/tcp":{}}}}`)
	configDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(config))
	manifest := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"digest":%q}}`, configDigest))
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(manifest))
	routes := map[string][]byte{
		"/v2/owned/clickhouse/manifests/gen-1":       manifest,
		"/v2/owned/clickhouse/manifests/" + digest:   manifest,
		"/v2/owned/clickhouse/blobs/" + configDigest: config,
	}
	server := imageMetadataClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Basic fixture" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, ok := routes[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(body)
	}))
	return server, digest, routes
}

func TestReadImageConfigPinsManifestAndPrivatePorts(t *testing.T) {
	server, digest, _ := imageMetadataFixture(t)
	for _, reference := range []string{"gen-1", digest} {
		result, err := ReadImageConfig(context.Background(), server, "https://registry.test", "owned/clickhouse", reference, "Basic fixture")
		if err != nil {
			t.Fatal(err)
		}
		if result.Digest != digest || result.PlatformDigest != digest || !reflect.DeepEqual(result.TCPPorts, []int32{8123, 9000, 9009}) {
			t.Fatalf("metadata = %+v", result)
		}
	}
}

func TestReadImageConfigResolvesPlatformIndex(t *testing.T) {
	for _, nested := range []bool{false, true} {
		t.Run(fmt.Sprintf("nested=%v", nested), func(t *testing.T) {
			server, platform, routes := imageMetadataFixture(t)
			index := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"digest":"sha256:unused","platform":{"os":"linux","architecture":"arm64"}},{"digest":%q,"platform":{"os":"linux","architecture":"amd64"}}]}`, platform))
			top := fmt.Sprintf("sha256:%x", sha256.Sum256(index))
			routes["/v2/owned/clickhouse/manifests/"+top] = index
			if nested {
				index = []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"digest":%q,"platform":{"os":"linux","architecture":"amd64"}}]}`, top))
				top = fmt.Sprintf("sha256:%x", sha256.Sum256(index))
				routes["/v2/owned/clickhouse/manifests/"+top] = index
			}
			routes["/v2/owned/clickhouse/manifests/gen-1"] = index
			for _, reference := range []string{"gen-1", top} {
				result, err := ReadImageConfig(t.Context(), server, "https://registry.test", "owned/clickhouse", reference, "Basic fixture")
				if err != nil || result.Digest != top || result.PlatformDigest != platform || !reflect.DeepEqual(result.TCPPorts, []int32{8123, 9000, 9009}) {
					t.Fatalf("reference=%s metadata=%+v err=%v want top=%s platform=%s", reference, result, err, top, platform)
				}
			}
		})
	}
}

// sizedManifest adds a manifest whose layers have sizes to the fixture's
// routes, under tag and its digest, and returns the digest.
func sizedManifest(routes map[string][]byte, tag string, sizes ...int64) string {
	var config struct {
		Config struct {
			Digest string `json:"digest"`
		} `json:"config"`
	}
	_ = json.Unmarshal(routes["/v2/owned/clickhouse/manifests/gen-1"], &config)
	layers := make([]string, len(sizes))
	for i, size := range sizes {
		layers[i] = fmt.Sprintf(`{"mediaType":"application/vnd.oci.image.layer.v1.tar+gzip","digest":"sha256:%x","size":%d}`, sha256.Sum256([]byte(strconv.Itoa(i))), size)
	}
	manifest := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"digest":%q},"layers":[%s]}`,
		config.Config.Digest, strings.Join(layers, ",")))
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(manifest))
	routes["/v2/owned/clickhouse/manifests/"+tag] = manifest
	routes["/v2/owned/clickhouse/manifests/"+digest] = manifest
	return digest
}

// w4/734: the read sums the platform manifest's compressed layer sizes, the
// image's size as Render's 10 GB limit counts it. Through an index, the sizes
// are the hosting platform's manifest's, never another platform's.
func TestReadImageConfigSumsTheCompressedLayerSizes(t *testing.T) {
	server, _, routes := imageMetadataFixture(t)
	sizedManifest(routes, "sized", 4_000_000_000, 5_900_000_000, 123)
	result, err := ReadImageConfig(t.Context(), server, "https://registry.test", "owned/clickhouse", "sized", "Basic fixture")
	if err != nil || result.CompressedBytes != 9_900_000_123 {
		t.Fatalf("metadata = %+v, err = %v; want 9900000123 compressed bytes", result, err)
	}
	amd64 := sizedManifest(routes, "amd64", 7)
	arm64 := sizedManifest(routes, "arm64", 11_000_000_000)
	index := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"digest":%q,"platform":{"os":"linux","architecture":"arm64"}},{"digest":%q,"platform":{"os":"linux","architecture":"amd64"}}]}`, arm64, amd64))
	routes["/v2/owned/clickhouse/manifests/multi"] = index
	result, err = ReadImageConfig(t.Context(), server, "https://registry.test", "owned/clickhouse", "multi", "Basic fixture")
	if err != nil || result.CompressedBytes != 7 {
		t.Fatalf("index metadata = %+v, err = %v; want the amd64 manifest's 7 bytes", result, err)
	}
	result, err = ReadImageConfig(t.Context(), server, "https://registry.test", "owned/clickhouse", "gen-1", "Basic fixture")
	if err != nil || result.CompressedBytes != 0 {
		t.Fatalf("a manifest with no layers = %+v, err = %v", result, err)
	}
}

// A hostile manifest's negative or overflowing layer sizes fail the read
// rather than summing under the limit.
func TestReadImageConfigRefusesOutOfRangeLayerSizes(t *testing.T) {
	for name, sizes := range map[string][]int64{
		"negative": {11_000_000_000, -2_000_000_000},
		"overflow": {math.MaxInt64, 1},
	} {
		t.Run(name, func(t *testing.T) {
			server, _, routes := imageMetadataFixture(t)
			sizedManifest(routes, "hostile", sizes...)
			if result, err := ReadImageConfig(t.Context(), server, "https://registry.test", "owned/clickhouse", "hostile", "Basic fixture"); err == nil {
				t.Fatalf("metadata = %+v, want an error", result)
			}
		})
	}
}

func TestReadImageConfigIndexStillVerifiesEveryFetchedDigest(t *testing.T) {
	for _, scenario := range []string{"outer index", "child index", "platform manifest", "config"} {
		t.Run(scenario, func(t *testing.T) {
			server, platform, routes := imageMetadataFixture(t)
			child := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"digest":%q,"platform":{"os":"linux","architecture":"amd64"}}]}`, platform))
			childDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(child))
			routes["/v2/owned/clickhouse/manifests/"+childDigest] = child
			outer := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"digest":%q,"platform":{"os":"linux","architecture":"amd64"}}]}`, childDigest))
			top := fmt.Sprintf("sha256:%x", sha256.Sum256(outer))
			routes["/v2/owned/clickhouse/manifests/"+top] = outer
			switch scenario {
			case "outer index":
				routes["/v2/owned/clickhouse/manifests/"+top] = []byte(`{}`)
			case "child index":
				routes["/v2/owned/clickhouse/manifests/"+childDigest] = []byte(`{}`)
			case "platform manifest":
				routes["/v2/owned/clickhouse/manifests/"+platform] = []byte(`{}`)
			case "config":
				for path := range routes {
					if strings.Contains(path, "/blobs/") {
						routes[path] = []byte(`{}`)
					}
				}
			}
			result, err := ReadImageConfig(t.Context(), server, "https://registry.test", "owned/clickhouse", top, "Basic fixture")
			if err == nil || !strings.Contains(err.Error(), "digest mismatch") || !reflect.DeepEqual(result, ImageConfig{}) {
				t.Fatalf("tampering returned partial metadata=%+v err=%v", result, err)
			}
		})
	}
}

func TestReadImageConfigFailsClosed(t *testing.T) {
	for _, scenario := range []string{"unauthorized", "wrong repository", "manifest tamper", "config tamper", "oversize", "invalid reference"} {
		t.Run(scenario, func(t *testing.T) {
			server, digest, routes := imageMetadataFixture(t)
			repo, reference, auth := "owned/clickhouse", digest, "Basic fixture"
			switch scenario {
			case "unauthorized":
				auth = ""
			case "wrong repository":
				repo = "another/clickhouse"
			case "invalid reference":
				reference = "../../blobs/key"
			case "manifest tamper":
				routes["/v2/owned/clickhouse/manifests/"+digest] = []byte(`{}`)
			case "config tamper":
				for path := range routes {
					if strings.Contains(path, "/blobs/") {
						routes[path] = []byte(`{}`)
					}
				}
			case "oversize":
				routes["/v2/owned/clickhouse/manifests/"+digest] = make([]byte, boundedhttp.MaxBodyBytes+1)
			}
			result, err := ReadImageConfig(context.Background(), server, "https://registry.test", repo, reference, auth)
			if err == nil || !reflect.DeepEqual(result, ImageConfig{}) {
				t.Fatalf("failed-open metadata = %+v, %v", result, err)
			}
		})
	}
}

// mirrorRegistry is registry.k8s.io's shape (w32/080): the registry answers
// every manifest read with a 307 to target(path), a mirror on another host,
// and serves blobs itself. The registry asks for want as Authorization (a
// Bearer challenge when it is a token); mirror answers the mirror's reads.
// seen records every Authorization header the mirror host received.
func mirrorRegistry(want string, target func(path string) string, mirror http.HandlerFunc) (*http.Client, *[]string) {
	seen := &[]string{}
	return imageMetadataClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host == "mirror.test" {
			*seen = append(*seen, r.Header.Get("Authorization"))
			mirror(w, r)
			return
		}
		if r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"token":"anonymous-token"}`))
			return
		}
		if r.Header.Get("Authorization") != want {
			w.Header().Set("WWW-Authenticate", `Bearer realm="https://registry.test/token",service="registry.test"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if strings.Contains(r.URL.Path, "/manifests/") {
			http.Redirect(w, r, target(r.URL.Path), http.StatusTemporaryRedirect)
			return
		}
		mirror(w, r)
	})), seen
}

// The mirror path is Artifact Registry's, with the registry's request id.
func artifactRegistryMirror(path string) string {
	return "https://mirror.test/v2/k8s-artifacts-prod/images/" + strings.TrimPrefix(path, "/v2/") + "?rid=fixture"
}

// servesFixture answers a mirror or blob read from the fixture's routes, the
// mirror's paths mapped back to the registry's.
func servesFixture(routes map[string][]byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if rest, ok := strings.CutPrefix(path, "/v2/k8s-artifacts-prod/images/"); ok {
			path = "/v2/" + rest
		}
		body, ok := routes[path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(body)
	}
}

// registry.k8s.io serves every manifest from a regional Artifact Registry
// mirror (w32/080): the read follows the redirect, pins the digest of the
// bytes it read, and never carries the registry's credential to the mirror.
func TestReadImageConfigFollowsManifestMirrorRedirect(t *testing.T) {
	for _, scenario := range []string{"anonymous", "bearer", "credentialed", "index"} {
		t.Run(scenario, func(t *testing.T) {
			_, digest, routes := imageMetadataFixture(t)
			auth, want := "", ""
			switch scenario {
			case "bearer":
				want = "Bearer anonymous-token"
			case "credentialed":
				auth, want = "Basic fixture", "Basic fixture"
			}
			pinned, platform := digest, digest
			if scenario == "index" {
				index := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.docker.distribution.manifest.list.v2+json","manifests":[{"digest":%q,"platform":{"os":"linux","architecture":"amd64"}}]}`, platform))
				pinned = fmt.Sprintf("sha256:%x", sha256.Sum256(index))
				routes["/v2/owned/clickhouse/manifests/gen-1"] = index
			}
			client, seen := mirrorRegistry(want, artifactRegistryMirror, servesFixture(routes))
			result, err := ReadImageConfig(t.Context(), client, "https://registry.test", "owned/clickhouse", "gen-1", auth)
			if err != nil || result.Digest != pinned || result.PlatformDigest != platform || !reflect.DeepEqual(result.TCPPorts, []int32{8123, 9000, 9009}) {
				t.Fatalf("metadata = %+v, %v; want digest %s platform %s", result, err, pinned, platform)
			}
			if len(*seen) == 0 {
				t.Fatal("the read never reached the mirror")
			}
			for _, header := range *seen {
				if header != "" {
					t.Fatalf("the mirror received Authorization %q", header)
				}
			}
		})
	}
}

// A manifest redirect is followed only within redirectPolicy, and a redirect
// target's own challenge is never exchanged: its realm would receive the
// registry's Basic credential. Each refusal is the registry's definitive answer.
func TestReadImageConfigRefusesUnsafeManifestRedirect(t *testing.T) {
	for _, tc := range []struct {
		name, scenario, auth string
		status               int
	}{
		{"plaintext", "plaintext", "", http.StatusTemporaryRedirect},
		{"loop", "loop", "", http.StatusTemporaryRedirect},
		{"anonymous mirror challenge", "mirror challenge", "", http.StatusUnauthorized},
		{"credentialed mirror challenge", "mirror challenge", "Basic fixture", http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, routes := imageMetadataFixture(t)
			target := artifactRegistryMirror
			switch tc.scenario {
			case "plaintext":
				target = func(path string) string { return "http://mirror.test" + path }
			case "loop":
				target = func(path string) string { return "https://registry.test" + path }
			}
			tokenRequested := false
			client, seen := mirrorRegistry(tc.auth, target, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/token" {
					tokenRequested = true
					_, _ = w.Write([]byte(`{"token":"mirror-token"}`))
					return
				}
				if r.URL.Host == "mirror.test" {
					w.Header().Set("WWW-Authenticate", `Bearer realm="https://mirror.test/token",service="mirror.test"`)
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				servesFixture(routes)(w, r)
			})
			result, err := ReadImageConfig(t.Context(), client, "https://registry.test", "owned/clickhouse", "gen-1", tc.auth)
			var refused *RefusedError
			if !errors.As(err, &refused) || refused.Status != tc.status || result.Digest != "" {
				t.Fatalf("metadata = %+v, %v; want a refusal with status %d", result, err, tc.status)
			}
			if tokenRequested {
				t.Fatal("the read exchanged a credential at the redirect target's realm")
			}
			for _, header := range *seen {
				if header != "" {
					t.Fatalf("the mirror received Authorization %q", header)
				}
			}
		})
	}
}

// Every hop of a redirect still dials through the shared transport's address
// guard: a registry cannot redirect the operator to the metadata endpoint.
func TestReadImageConfigRedirectKeepsTheDialGuard(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://169.254.169.254/latest/meta-data/", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	client := boundedhttp.New(boundedhttp.RequestTimeout)
	client.Transport.(*http.Transport).TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	_, err := ReadImageConfig(t.Context(), client, srv.URL, "owned/clickhouse", "gen-1", "")
	if err == nil || !strings.Contains(err.Error(), "blocked address") {
		t.Fatalf("redirect to the metadata endpoint: %v, want the dial guard's refusal", err)
	}
}

// Docker Hub, GHCR, ECR and GCR serve config blobs through a redirect to
// storage (w8/201): follow it over https, without the registry credential.
func TestReadImageConfigFollowsBlobStorageRedirect(t *testing.T) {
	for _, scenario := range []string{"storage", "anonymous", "bearer", "plaintext", "loop", "tampered"} {
		t.Run(scenario, func(t *testing.T) {
			_, digest, routes := imageMetadataFixture(t)
			auth := "Basic fixture"
			want := auth
			switch scenario {
			case "anonymous":
				auth, want = "", ""
			case "bearer":
				auth, want = "", "Bearer anonymous-token"
			}
			leaked := false
			client := imageMetadataClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Host == "storage.test" {
					leaked = leaked || r.Header.Get("Authorization") != ""
					body := routes["/v2/owned/clickhouse/blobs/"+strings.TrimPrefix(r.URL.Path, "/")]
					if scenario == "tampered" {
						body = []byte(`{"architecture":"amd64","os":"linux"}`)
					}
					_, _ = w.Write(body)
					return
				}
				if r.URL.Path == "/token" {
					_, _ = w.Write([]byte(`{"token":"anonymous-token"}`))
					return
				}
				if r.Header.Get("Authorization") != want {
					w.Header().Set("WWW-Authenticate", `Bearer realm="https://registry.test/token",service="registry.test"`)
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				if blob, ok := strings.CutPrefix(r.URL.Path, "/v2/owned/clickhouse/blobs/"); ok {
					target := "https://storage.test/" + blob + "?X-Amz-Signature=fixture"
					switch scenario {
					case "plaintext":
						target = "http://storage.test/" + blob
					case "loop":
						target = r.URL.String()
					}
					http.Redirect(w, r, target, http.StatusTemporaryRedirect)
					return
				}
				body, ok := routes[r.URL.Path]
				if !ok {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				_, _ = w.Write(body)
			}))
			result, err := ReadImageConfig(context.Background(), client, "https://registry.test", "owned/clickhouse", "gen-1", auth)
			if leaked {
				t.Fatal("registry credential followed the storage redirect")
			}
			switch scenario {
			case "storage", "anonymous", "bearer":
				if err != nil || result.Digest != digest || !reflect.DeepEqual(result.TCPPorts, []int32{8123, 9000, 9009}) {
					t.Fatalf("metadata = %+v, %v", result, err)
				}
			case "plaintext", "loop":
				// Definitive, since a retry meets the same redirect: a refused
				// hop, or the registry's 401 to a hop without its credential.
				var refused *RefusedError
				if !errors.As(err, &refused) || result.Digest != "" {
					t.Fatalf("failed-open metadata = %+v, %v; want a refusal", result, err)
				}
			default:
				if err == nil || result.Digest != "" {
					t.Fatalf("failed-open metadata = %+v, %v", result, err)
				}
			}
		})
	}
}

// Exercise real HTTP request/response and redirect handling without opening a
// listener. A transport seam also keeps metadata tests independent of DNS.
type imageMetadataTransport func(*http.Request) (*http.Response, error)

func (f imageMetadataTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func imageMetadataClient(handler http.Handler) *http.Client {
	return &http.Client{Transport: imageMetadataTransport(func(r *http.Request) (*http.Response, error) {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, r)
		return response.Result(), nil
	})}
}

// No EXPOSE declaration fails the read, as none fails a deploy on Render
// (w6/181): a reserved port, a non-TCP protocol (SCTP included) and a
// malformed key are left out, a key with no protocol is TCP (OCI image spec),
// and more than 75 ports all come back for the network to cap.
func TestPrivateTCPPortsSkipWhatTheyCannotPublish(t *testing.T) {
	declare := func(keys ...string) map[string]json.RawMessage {
		exposed := map[string]json.RawMessage{}
		for _, key := range keys {
			exposed[key] = json.RawMessage(`{}`)
		}
		return exposed
	}
	for _, key := range []string{"0/tcp", "65536/tcp", "18012/tcp", "18013/tcp", "19099/tcp", "bad/tcp", "8123/sctp", "8123/udp", "8000-8100/tcp", ""} {
		if got := privateTCPPorts(declare(key, "9000/tcp")); !reflect.DeepEqual(got, []int32{9000}) {
			t.Errorf("%q beside 9000/tcp = %v, want [9000]", key, got)
		}
	}
	if got := privateTCPPorts(declare("8123", "9000/TCP", "9000/tcp", "8123/udp")); !reflect.DeepEqual(got, []int32{8123, 9000}) {
		t.Errorf("bare and upper-case TCP keys = %v, want [8123 9000]", got)
	}
	if got := privateTCPPorts(declare("19099/tcp")); len(got) != 0 {
		t.Errorf("a reserved port alone = %v, want no port", got)
	}
	keys := []string{"19099/tcp"}
	for port := 8100; port >= 8000; port-- {
		keys = append(keys, fmt.Sprintf("%d/tcp", port))
	}
	got := privateTCPPorts(declare(keys...))
	if len(got) != 101 || got[0] != 8000 || got[100] != 8100 || !slices.IsSorted(got) {
		t.Fatalf("EXPOSE 19099 8000-8100 = %d ports %v…, want 8000-8100 ascending", len(got), got[:min(3, len(got))])
	}
}

// A generated EXPOSE map exercises every declaration shape at once: the
// discovery read keeps exactly the usable TCP ports — a bare number reads as
// TCP, any case of "tcp" counts, and a reserved, UDP, SCTP, malformed or
// out-of-range key never publishes — ascending and deduplicated (w6/181).
func TestPrivateTCPPortsPropertySweep(t *testing.T) {
	rng := rand.New(rand.NewSource(20261126))
	numbers := []string{"1", "80", "3000", "080", "8000", "10000", "18012", "18013", "19099", "65535", "0", "65536", "-1", "9999999999999999999999", "bad", "", "80 ", " 80", "0x50", "8000-8100", "1.5"}
	protocols := []string{"", "tcp", "TCP", "Tcp", "tCp", "udp", "UDP", "sctp", "SCTP", "http", "tcp/extra", "/"}
	for i := range 2000 {
		exposed := map[string]json.RawMessage{}
		for range 1 + rng.Intn(12) {
			key := numbers[rng.Intn(len(numbers))] + "/" + protocols[rng.Intn(len(protocols))]
			if rng.Intn(4) == 0 {
				key = numbers[rng.Intn(len(numbers))]
			}
			exposed[key] = json.RawMessage(`{}`)
		}
		got := privateTCPPorts(exposed)
		want := map[int32]bool{}
		for key := range exposed {
			number, protocol, _ := strings.Cut(key, "/")
			port, err := strconv.ParseInt(number, 10, 32)
			if err != nil || port < 1 || port > 65535 || protocol != "" && !strings.EqualFold(protocol, "tcp") {
				continue
			}
			if appv1alpha1.IsReservedImagePort(int32(port)) {
				continue
			}
			want[int32(port)] = true
		}
		expected := make([]int32, 0, len(want))
		for p := range want {
			expected = append(expected, p)
		}
		slices.Sort(expected)
		if !reflect.DeepEqual(got, expected) {
			t.Fatalf("case %d: privateTCPPorts(%v) = %v, want %v", i, exposed, got, expected)
		}
		if !slices.IsSorted(got) || len(got) > len(exposed) {
			t.Fatalf("case %d: %v is not ascending or larger than its input", i, got)
		}
	}
}

// The label read shares ReadImageConfig's verified fetch: an image declaring
// an invalid port reports its provenance (w5/m148) and what its native-init
// does (w32/m575), and its port read leaves that port out (w6/181).
func TestReadImageLabelsReadsTheLabelsBesideAnInvalidPort(t *testing.T) {
	config := []byte(`{"architecture":"amd64","os":"linux","config":{"ExposedPorts":{"70000/tcp":{}},"Labels":{"org.opencontainers.image.revision":"0123456789abcdef0123456789abcdef01234567","co.bex.native-init.announces":"true"}}}`)
	configDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(config))
	manifest := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"digest":%q}}`, configDigest))
	routes := map[string][]byte{
		"/v2/owned/web/manifests/gen-1":       manifest,
		"/v2/owned/web/blobs/" + configDigest: config,
	}
	server := imageMetadataClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(body)
	}))
	ctx := context.Background()
	if metadata, err := ReadImageConfig(ctx, server, "https://registry.test", "owned/web", "gen-1", ""); err != nil || len(metadata.TCPPorts) != 0 {
		t.Fatalf("ReadImageConfig = %+v, %v; want the out-of-range port left out, not a failed read", metadata, err)
	}
	got, err := ReadImageLabels(ctx, server, "https://registry.test", "owned/web", "gen-1", "")
	if err != nil || got[RevisionLabel] != "0123456789abcdef0123456789abcdef01234567" || got["co.bex.native-init.announces"] != "true" || len(got) != 2 {
		t.Fatalf("ReadImageLabels = %v, %v", got, err)
	}
	routes["/v2/owned/web/blobs/"+configDigest] = []byte("tampered")
	if _, err := ReadImageLabels(ctx, server, "https://registry.test", "owned/web", "gen-1", ""); err == nil {
		t.Fatal("a config blob that does not match its digest must be refused")
	}
}

// A 401 is exchanged for a token only when the registry asks for one: the
// Bearer challenge is found wherever the registry puts it and however it spells
// it, and a registry that asks for a password instead has refused the read.
func TestExchangesForBearer(t *testing.T) {
	const (
		bearer = `Bearer realm="https://auth.test/token",service="registry.test",scope="repository:owned/web:pull,push"`
		basic  = `Basic realm="Registry, private"`
		cred   = "Basic Ym90OnB3"
	)
	for name, tc := range map[string]struct {
		authorization string
		challenges    []string
		want          bool
	}{
		"anonymous, Bearer":                         {"", []string{bearer}, true},
		"anonymous, bearer in lower case":           {"", []string{strings.Replace(bearer, "Bearer realm", "bearer Realm", 1)}, true},
		"anonymous, spaces around the parameters":   {"", []string{`Bearer  realm = "https://auth.test/token" , service="registry.test",, scope="repository:owned/web:pull,push"`}, true},
		"anonymous, Basic":                          {"", []string{basic}, false},
		"anonymous, Basic then Bearer, two headers": {"", []string{basic, bearer}, true},
		"anonymous, Bearer then Basic, two headers": {"", []string{bearer, basic}, true},
		"anonymous, Basic then Bearer, one header":  {"", []string{basic + ", " + bearer}, true},
		"anonymous, Bearer then Basic, one header":  {"", []string{bearer + ", " + basic}, true},
		"anonymous, a scheme alone then Bearer":     {"", []string{"Negotiate, " + bearer}, true},
		"anonymous, no challenge":                   {"", nil, false},
		"anonymous, an empty challenge":             {"", []string{""}, false},
		"anonymous, Bearer without a realm":         {"", []string{`Bearer service="registry.test"`}, false},
		"anonymous, a Basic realm that says Bearer": {"", []string{`Basic realm="x, Bearer realm=https://auth.test/token"`}, false},
		"credential, Bearer":                        {cred, []string{bearer}, true},
		"credential, Basic then Bearer":             {cred, []string{basic, bearer}, true},
		"credential, Basic":                         {cred, []string{basic}, false},
		"credential, no challenge":                  {cred, nil, false},
		"a token already, Bearer":                   {"Bearer tok", []string{bearer}, false},
	} {
		t.Run(name, func(t *testing.T) {
			params, ok := exchangesForBearer(tc.authorization, http.Header{"Www-Authenticate": tc.challenges})
			if ok != tc.want {
				t.Fatalf("exchanges = %v (%v), want %v", ok, params, tc.want)
			}
			want := map[string]string{"realm": "https://auth.test/token", "service": "registry.test", "scope": "repository:owned/web:pull,push"}
			if ok && !reflect.DeepEqual(params, want) {
				t.Fatalf("challenge = %v, want %v", params, want)
			}
		})
	}
}

func TestReadImageRuntimeMetadataVerifiesTheConfig(t *testing.T) {
	client, digest, routes := imageMetadataFixture(t)
	env, history, err := ReadImageRuntimeMetadata(t.Context(), client, "https://registry.test", "owned/clickhouse", digest, "Basic fixture")
	if err != nil || !reflect.DeepEqual(env, []string{"PYTHON_VERSION=3.14.8", "PATH=/usr/local/bin:/usr/bin"}) || len(history) != 1 || history[0] != "# debian.sh --arch 'amd64' out/ 'bookworm' '@1749513600'" {
		t.Fatalf("environment = %v, %v", env, err)
	}
	for path, body := range routes {
		if strings.Contains(path, "/blobs/") {
			routes[path] = []byte(strings.ReplaceAll(string(body), "3.14.8", "3.14.9"))
		}
	}
	if env, _, err := ReadImageRuntimeMetadata(t.Context(), client, "https://registry.test", "owned/clickhouse", digest, "Basic fixture"); err == nil || env != nil {
		t.Fatalf("accepted tampered image environment: %v, %v", env, err)
	}
}

// archFixture serves one single-platform image whose config declares arch,
// tagged "single", and an index tagged "index" that lists it under arch. An
// arm64 index lists an unresolvable amd64 entry first, so selection must skip
// it; an amd64 index is amd64-only.
func archFixture(t *testing.T, arch string) (*http.Client, string) {
	t.Helper()
	config := []byte(fmt.Sprintf(`{"architecture":%q,"os":"linux","config":{"ExposedPorts":{"8080/tcp":{}}}}`, arch))
	configDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(config))
	manifest := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"digest":%q}}`, configDigest))
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(manifest))
	entries := fmt.Sprintf(`{"digest":%q,"platform":{"os":"linux","architecture":%q}}`, digest, arch)
	if arch == "arm64" {
		entries = `{"digest":"sha256:` + strings.Repeat("0", 64) + `","platform":{"os":"linux","architecture":"amd64"}},` + entries
	}
	routes := map[string][]byte{
		"/v2/owned/app/manifests/single":      manifest,
		"/v2/owned/app/manifests/" + digest:   manifest,
		"/v2/owned/app/manifests/index":       []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[` + entries + `]}`),
		"/v2/owned/app/blobs/" + configDigest: config,
	}
	return imageMetadataClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(body)
	})), digest
}

// w2/m293 t007: a non-default hosting platform resolves and verifies its own
// architecture, and refuses another with a message naming the expected one.
func TestReadImageConfigHonorsTheHostingPlatform(t *testing.T) {
	arm64 := Platform{OS: "linux", Architecture: "arm64"}
	arm, armDigest := archFixture(t, "arm64")
	for _, reference := range []string{"single", "index"} {
		result, err := readImageConfig(t.Context(), arm, "https://registry.test", "owned/app", reference, "", arm64)
		if err != nil || result.PlatformDigest != armDigest || !reflect.DeepEqual(result.TCPPorts, []int32{8080}) {
			t.Fatalf("arm64 %s: metadata=%+v err=%v", reference, result, err)
		}
	}
	amd, _ := archFixture(t, "amd64")
	for reference, want := range map[string]string{"single": "image config is not Linux/arm64", "index": "image has no Linux/arm64 manifest"} {
		result, err := readImageConfig(t.Context(), amd, "https://registry.test", "owned/app", reference, "", arm64)
		if err == nil || err.Error() != want || !reflect.DeepEqual(result, ImageConfig{}) {
			t.Fatalf("amd64-only %s under arm64: metadata=%+v err=%v want %q", reference, result, err, want)
		}
	}
	// The default platform still refuses the arm64 image, naming Linux/amd64,
	// and the package default is production's.
	if _, err := readImageConfig(t.Context(), arm, "https://registry.test", "owned/app", "single", "", DefaultPlatform); err == nil || err.Error() != "image config is not Linux/amd64" {
		t.Fatalf("default platform accepted arm64: %v", err)
	}
	if hostingPlatform != DefaultPlatform || DefaultPlatform != (Platform{OS: "linux", Architecture: "amd64"}) {
		t.Fatalf("hosting platform default = %+v", hostingPlatform)
	}
}

// TestParsePlatformDelegatesToSharedRule pins the re-export to the shared
// parser's own function by identity: a future re-fork (a local body shadowing
// lego/types/imageplatform — how the pre-unification copies drifted) changes
// the function pointer and fails here instead of waiting for the backend
// admission check and the operator read to disagree on a platform. The
// accepted set itself is table-tested in the shared package.
func TestParsePlatformDelegatesToSharedRule(t *testing.T) {
	if reflect.ValueOf(ParsePlatform).Pointer() != reflect.ValueOf(imageplatform.ParsePlatform).Pointer() {
		t.Error("ParsePlatform no longer delegates to types/imageplatform")
	}
	if DefaultPlatform != imageplatform.DefaultPlatform {
		t.Errorf("DefaultPlatform = %+v; want the shared default %+v", DefaultPlatform, imageplatform.DefaultPlatform)
	}
}

// A 401 that names no token service is the registry's refusal, for every kind
// of read: a plain registry behind a password asks for Basic, and some answer
// 401 with no challenge at all (w9-routine/171). The refusal quotes nothing the
// challenge said. A registry that offers both schemes is read with a token, and
// neither the token nor a credential reaches any host but the registry and the
// realm it named.
func TestAnAnonymousReadOfARegistryThatAsksForAPassword(t *testing.T) {
	const (
		basic  = `Basic realm="secret-realm.example"`
		bearer = `Bearer realm="https://auth.test/token",service="registry.test"`
	)
	for name, tc := range map[string]struct {
		challenges []string
		served     bool
	}{
		"Basic":                     {[]string{basic}, false},
		"no challenge":              {nil, false},
		"Bearer without a realm":    {[]string{`Bearer service="secret-realm.example"`}, false},
		"both, in two headers":      {[]string{basic, bearer}, true},
		"both, in one header":       {[]string{basic + "," + bearer}, true},
		"Bearer (Docker Hub, GHCR)": {[]string{bearer}, true},
	} {
		for _, credential := range []string{"", "Basic Ym90OnMzY3JldA=="} {
			t.Run(name+"/credential="+strconv.FormatBool(credential != ""), func(t *testing.T) {
				_, digest, routes := imageMetadataFixture(t)
				var asked []string
				client := imageMetadataClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					authorization := r.Header.Get("Authorization")
					switch r.URL.Host {
					case "auth.test":
						asked = append(asked, authorization)
						_, _ = w.Write([]byte(`{"token":"tok"}`))
						return
					case "registry.test":
					default:
						t.Errorf("a request reached %s", r.URL.Host)
					}
					if body, ok := routes[r.URL.Path]; ok && authorization == "Bearer tok" {
						_, _ = w.Write(body)
						return
					}
					w.Header()["Www-Authenticate"] = tc.challenges
					w.WriteHeader(http.StatusUnauthorized)
				}))
				config, err := ReadImageConfig(t.Context(), client, "https://registry.test", "owned/clickhouse", digest, credential)
				checkErr := CheckImageManifest(t.Context(), client, "https://registry.test", "owned/clickhouse", digest, credential)
				if tc.served {
					if err != nil || checkErr != nil || config.Digest != digest {
						t.Fatalf("read = %+v, %v; check = %v; want the image", config, err, checkErr)
					}
					if len(asked) != 2 || asked[0] != credential || asked[1] != credential {
						t.Fatalf("the token service was asked with %q, want this read's credential once per read", asked)
					}
					return
				}
				for _, err := range []error{err, checkErr} {
					refused, ok := errors.AsType[*RefusedError](err)
					if !ok || refused.Status != http.StatusUnauthorized {
						t.Fatalf("err = %v, want a 401 refusal", err)
					}
					if strings.Contains(err.Error(), "secret-realm") || strings.Contains(err.Error(), "Ym90") {
						t.Fatalf("the refusal quotes the challenge or the credential: %v", err)
					}
				}
				if len(asked) != 0 {
					t.Fatalf("a token was asked for with no Bearer challenge to answer: %q", asked)
				}
			})
		}
	}
}

// w9-routine/178: what a failed read says decides whether the deploy that asked
// for it ends. An image the registry served and bex cannot run is final, and
// one without the hosting platform names that platform; an answer that breaks
// off says nothing about the image, so it is read again.
func TestReadImageConfigTellsAnUnusableImageFromAFailedRead(t *testing.T) {
	arm, _ := archFixture(t, "arm64")
	served := func(status int, header http.Header, body string) *http.Client {
		return imageMetadataClient(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			maps.Copy(w.Header(), header)
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
	}
	challenge := func(realm string) http.Header {
		return http.Header{"Www-Authenticate": {`Bearer realm="` + realm + `"`}}
	}
	for name, tc := range map[string]struct {
		client    *http.Client
		reference string
		platform  string
	}{
		"a single image for another platform": {arm, "single", "linux/amd64"},
		"an index for other platforms": {served(200, nil,
			`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"digest":"sha256:`+strings.Repeat("0", 64)+`","platform":{"os":"linux","architecture":"arm64"}}]}`),
			"index", "linux/amd64"},
		"a manifest that is not JSON":     {served(200, nil, "<html>"), "v1", ""},
		"a manifest of another schema":    {served(200, nil, `{"schemaVersion":1}`), "v1", ""},
		"a manifest of another kind":      {served(200, nil, `{"schemaVersion":2,"mediaType":"application/vnd.example"}`), "v1", ""},
		"a manifest over the size limit":  {served(200, nil, strings.Repeat(" ", boundedhttp.MaxBodyBytes+1)), "v1", ""},
		"a token realm that is not https": {served(401, challenge("http://auth.test/token"), ""), "v1", ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ReadImageConfig(t.Context(), tc.client, "https://registry.test", "owned/app", tc.reference, "")
			unusable, ok := errors.AsType[*UnusableImageError](err)
			if !ok || unusable.Platform != tc.platform {
				t.Fatalf("err = %#v (%v), want an unusable image with platform %q", err, err, tc.platform)
			}
		})
	}

	for _, cut := range []string{"/manifests/", "/blobs/"} {
		t.Run("an answer from "+cut+" that breaks off", func(t *testing.T) {
			served, digest, _ := imageMetadataFixture(t)
			_, err := ReadImageConfig(t.Context(), cutAnswers(served, cut), "https://registry.test", "owned/clickhouse", digest, "Basic fixture")
			if _, ok := errors.AsType[*TransientError](err); !ok {
				t.Fatalf("err = %#v (%v), want a transient failure", err, err)
			}
		})
	}
}

// cutAnswers is client with a connection that resets halfway through the body of
// each answer whose path contains path.
func cutAnswers(client *http.Client, path string) *http.Client {
	base := cmp.Or(client.Transport, http.DefaultTransport)
	return &http.Client{Transport: imageMetadataTransport(func(r *http.Request) (*http.Response, error) {
		response, err := base.RoundTrip(r)
		if err != nil || !strings.Contains(r.URL.Path, path) {
			return response, err
		}
		body, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		response.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body[:len(body)/2]), iotest.ErrReader(errors.New("connection reset by peer"))))
		return response, err
	})}
}
