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
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/types/dockerhub"
)

// dockerHub stands in for Docker Hub, which answers a Bearer challenge at its
// token endpoint and names a manifest's digest in its header, and for its
// mirror, which asks for nothing. Both serve the owned/clickhouse fixture,
// behind an index, until a test changes what one of them answers.
type dockerHub struct {
	hub, mirror map[string][]byte // path: body
	index       string            // the index's digest, which the tag v1 names
	platform    string            // the amd64 manifest's
	// hubStatus and mirrorAnswer replace every answer of theirs when set.
	hubStatus    int
	mirrorAnswer func(*http.Request) (*http.Response, error)
	// seen is every registry request as "HEAD hub manifests/v1", tokens left
	// out; mirrorAuth every Authorization header the mirror was sent.
	seen, mirrorAuth []string
}

const hubRepoPath = "/v2/owned/clickhouse/"

func newDockerHub(t *testing.T) *dockerHub {
	t.Helper()
	_, platform, routes := imageMetadataFixture(t)
	index := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"digest":%q,"platform":{"os":"linux","architecture":"amd64"}}]}`, platform))
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(index))
	routes[hubRepoPath+"manifests/"+digest] = index
	h := &dockerHub{hub: routes, mirror: maps.Clone(routes), index: digest, platform: platform}
	h.hub[hubRepoPath+"manifests/v1"] = index
	return h
}

func (h *dockerHub) client() *http.Client {
	return &http.Client{Transport: imageMetadataTransport(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		auth, path := r.Header.Get("Authorization"), strings.TrimPrefix(r.URL.Path, hubRepoPath)
		serve := func(routes map[string][]byte) {
			body, ok := routes[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Docker-Content-Digest", fmt.Sprintf("sha256:%x", sha256.Sum256(body)))
			if r.Method != http.MethodHead {
				_, _ = w.Write(body)
			}
		}
		switch r.URL.Host {
		case "auth.docker.io":
			_, _ = fmt.Fprintf(w, `{"token":"for %s"}`, auth)
		case "registry-1.docker.io":
			h.seen = append(h.seen, r.Method+" hub "+path)
			switch {
			case !strings.HasPrefix(auth, "Bearer for "):
				h.seen = h.seen[:len(h.seen)-1]
				w.Header().Set("WWW-Authenticate", `Bearer realm="https://auth.docker.io/token",service="registry.docker.io"`)
				w.WriteHeader(http.StatusUnauthorized)
			case h.hubStatus != 0:
				w.WriteHeader(h.hubStatus)
			default:
				serve(h.hub)
			}
		case "mirror.gcr.io":
			h.seen = append(h.seen, r.Method+" mirror "+path)
			h.mirrorAuth = append(h.mirrorAuth, auth)
			if h.mirrorAnswer != nil {
				return h.mirrorAnswer(r)
			}
			serve(h.mirror)
		default:
			return nil, fmt.Errorf("request to an unexpected host: %s", r.URL)
		}
		return w.Result(), nil
	})}
}

func (h *dockerHub) read(t *testing.T, reference, authorization string) (ImageConfig, error) {
	t.Helper()
	return ReadImageConfig(t.Context(), h.client(), dockerhub.APIHost, "owned/clickhouse", reference, authorization)
}

// askedMirror reports whether any request went to the mirror, hubPulls how many
// manifests Docker Hub counted as pulled.
func (h *dockerHub) askedMirror() bool { return len(h.mirrorAuth) > 0 }

func (h *dockerHub) hubPulls() (n int) {
	for _, request := range h.seen {
		if strings.HasPrefix(request, "GET hub manifests/") {
			n++
		}
	}
	return n
}

func (h *dockerHub) wantImage(t *testing.T, got ImageConfig, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("read: %v (requests %q)", err, h.seen)
	}
	if got.Digest != h.index || got.PlatformDigest != h.platform || !reflect.DeepEqual(got.TCPPorts, []int32{8123, 9000, 9009}) {
		t.Fatalf("metadata = %+v, want index %s, platform %s and ports 8123, 9000, 9009", got, h.index, h.platform)
	}
}

// w4/429: a public Docker Hub image's metadata is read without a pull Docker Hub
// counts. Docker Hub is asked for the digest alone, and the mirror by digest.
func TestDockerHubMetadataComesFromTheMirrorByDigest(t *testing.T) {
	h := newDockerHub(t)
	for _, reference := range []string{"v1", h.index} {
		h.seen = nil
		got, err := h.read(t, reference, "")
		h.wantImage(t, got, err)
		if h.hubPulls() != 0 || h.seen[0] != "HEAD hub manifests/"+reference || h.seen[1] != "GET mirror manifests/"+h.index || len(h.seen) != 4 {
			t.Fatalf("requests for %s = %q, want one HEAD at Docker Hub and three reads of the mirror", reference, h.seen)
		}
	}
	if slices.ContainsFunc(h.mirrorAuth, func(auth string) bool { return auth != "" }) {
		t.Fatalf("the mirror was sent Authorization %q", h.mirrorAuth)
	}
}

// A mirror that has no copy, a changed one or no answer costs the read nothing
// but the pull it makes today: Docker Hub answers.
func TestDockerHubMetadataWithoutTheMirror(t *testing.T) {
	status := func(code int) func(*dockerHub) {
		return func(h *dockerHub) {
			h.mirrorAnswer = func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: code, Header: http.Header{}, Body: http.NoBody}, nil
			}
		}
	}
	changed := func(path func(*dockerHub) string) func(*dockerHub) {
		return func(h *dockerHub) {
			key := hubRepoPath + path(h)
			h.mirror[key] = append(slices.Clone(h.mirror[key]), ' ')
		}
	}
	for name, breaks := range map[string]func(*dockerHub){
		"no such image": status(http.StatusNotFound),
		"refused":       status(http.StatusUnauthorized),
		"rate limited":  status(http.StatusTooManyRequests),
		"server error":  status(http.StatusInternalServerError),
		"unavailable":   status(http.StatusServiceUnavailable),
		"connection error": func(h *dockerHub) {
			h.mirrorAnswer = func(*http.Request) (*http.Response, error) { return nil, errors.New("reset") }
		},
		"another index":     changed(func(h *dockerHub) string { return "manifests/" + h.index }),
		"another manifest":  changed(func(h *dockerHub) string { return "manifests/" + h.platform }),
		"another config":    changed(configPath),
		"no copy of config": func(h *dockerHub) { delete(h.mirror, hubRepoPath+configPath(h)) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newDockerHub(t)
			breaks(h)
			got, err := h.read(t, "v1", "")
			h.wantImage(t, got, err)
			if !h.askedMirror() || h.hubPulls() != 2 {
				t.Fatalf("requests = %q, want the mirror asked and then today's two manifests of Docker Hub's", h.seen)
			}
		})
	}
}

// configPath is the fixture's config blob, as the manifest names it.
func configPath(h *dockerHub) string {
	for path := range h.hub {
		if blob, ok := strings.CutPrefix(path, hubRepoPath+"blobs/"); ok {
			return "blobs/" + blob
		}
	}
	return ""
}

// A mirror that never answers spends its own few seconds, not the budget of the
// read of Docker Hub that follows.
func TestDockerHubMirrorThatStallsLeavesTheReadItsBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newDockerHub(t)
		h.mirrorAnswer = func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		}
		started := time.Now()
		got, err := h.read(t, "v1", "")
		h.wantImage(t, got, err)
		if took := time.Since(started); took != dockerhub.MirrorTimeout {
			t.Fatalf("the read took %s, want the mirror's %s", took, dockerhub.MirrorTimeout)
		}
	})
}

// What Docker Hub refuses, or cannot answer, ends the read as it does without a
// mirror, and is never asked of the mirror: an image that is private, deleted or
// misspelled is not one anyone may read.
func TestDockerHubAnswerDecidesBeforeTheMirror(t *testing.T) {
	for status, transient := range map[int]bool{
		http.StatusUnauthorized: false, http.StatusForbidden: false, http.StatusNotFound: false,
		http.StatusTooManyRequests: true, http.StatusServiceUnavailable: true,
	} {
		h := newDockerHub(t)
		h.hubStatus = status
		_, err := h.read(t, h.index, "")
		refusal, refused := errors.AsType[*RefusedError](err)
		retry, retried := errors.AsType[*TransientError](err)
		if refused == transient || retried != transient || refused && refusal.Status != status || retried && retry.Status != status {
			t.Errorf("status %d: err = %#v (%v)", status, err, err)
		}
		if want := fmt.Sprintf("image metadata request returned status %d", status); err == nil || err.Error() != want {
			t.Errorf("status %d: err = %v, want %q", status, err, want)
		}
		if want := []string{"HEAD hub manifests/" + h.index}; !slices.Equal(h.seen, want) {
			t.Errorf("status %d: requests = %q, want %q", status, h.seen, want)
		}
	}
}

// A customer's credential goes to the registry it is for. A read that carries
// one asks Docker Hub for everything, and the mirror for nothing.
func TestCredentialedDockerHubReadNeverAsksTheMirror(t *testing.T) {
	h := newDockerHub(t)
	got, err := h.read(t, "v1", "Basic customer")
	h.wantImage(t, got, err)
	want := []string{"GET hub manifests/v1", "GET hub manifests/" + h.platform, "GET hub " + configPath(h)}
	if !slices.Equal(h.seen, want) {
		t.Fatalf("requests = %q, want %q", h.seen, want)
	}
}

// The mirror holds Docker Hub's images. Another registry's are never asked of it.
func TestOtherRegistriesNeverAskTheMirror(t *testing.T) {
	_, digest, routes := imageMetadataFixture(t)
	var hosts []string
	client := imageMetadataClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hosts = append(hosts, r.Method+" "+r.URL.Host)
		servesFixture(routes)(w, r)
	}))
	got, err := ReadImageConfig(t.Context(), client, "ghcr.io", "owned/clickhouse", "gen-1", "")
	if err != nil || got.Digest != digest || !slices.Equal(hosts, []string{"GET ghcr.io", "GET ghcr.io"}) {
		t.Fatalf("metadata = %+v, err = %v, requests = %q; want two reads of ghcr.io", got, err, hosts)
	}
}

// The user of an image that names it is in a layer. Layers come from Docker
// Hub, which does not count them, with the token its HEAD was answered for.
func TestDockerHubImageUserReadsLayersFromDockerHub(t *testing.T) {
	mediaType, blob, layer := buildTarLayer(t, "gzip", map[string]string{"etc/passwd": "app:x:1000:1001::/:/bin/sh\n"})
	config := []byte(`{"architecture":"amd64","os":"linux","config":{"User":"app"}}`)
	configDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(config))
	manifest := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"digest":%q},"layers":[{"mediaType":%q,"digest":%q,"size":%d}]}`,
		configDigest, mediaType, layer, len(blob)))
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(manifest))
	metadata := map[string][]byte{
		hubRepoPath + "manifests/" + digest:   manifest,
		hubRepoPath + "blobs/" + configDigest: config,
	}
	h := &dockerHub{hub: maps.Clone(metadata), mirror: metadata}
	h.hub[hubRepoPath+"blobs/"+layer] = blob
	user, err := ReadImageUser(t.Context(), h.client(), dockerhub.APIHost, "owned/clickhouse", digest, "", nil)
	if err != nil || user != (ImageUser{UID: 1000, GID: 1001}) {
		t.Fatalf("user = %+v, %v (requests %q)", user, err, h.seen)
	}
	want := []string{"HEAD hub manifests/" + digest, "GET mirror manifests/" + digest, "GET mirror blobs/" + configDigest, "GET hub blobs/" + layer}
	if !slices.Equal(h.seen, want) {
		t.Fatalf("requests = %q, want %q", h.seen, want)
	}
}
