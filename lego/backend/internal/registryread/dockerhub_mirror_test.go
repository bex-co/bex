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

package registryread

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"

	"github.com/bex-co/bex/lego/types/dockerhub"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// dockerHub stands in for Docker Hub, which answers only a token of its own
// token endpoint, and for its mirror, which asks for none. Both serve the
// images pushed to one in-process registry, until a test changes what one of
// them answers. It runs without a socket, so synctest can hold its clock.
type dockerHub struct {
	*fakeRegistry
	// hubAnswer and mirrorAnswer answer in the registry's place when they
	// return true.
	hubAnswer, mirrorAnswer func(http.ResponseWriter, *http.Request) bool
	// seen is every read of an image, as "HEAD hub 1"; mirrorAuth every
	// Authorization header the mirror was sent.
	seen, mirrorAuth []string
}

const hubImage = "acme/app:1"

func newDockerHub(t *testing.T) *dockerHub {
	h := &dockerHub{fakeRegistry: newFakeRegistry(t, false)}
	h.pushIndex(hubImage, linuxARM64, DefaultPlatform)
	return h
}

func (h *dockerHub) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	answer := func(name string, instead func(http.ResponseWriter, *http.Request) bool) {
		if r.URL.Path != "/v2/" {
			h.seen = append(h.seen, r.Method+" "+name+" "+strings.TrimPrefix(r.URL.Path, "/v2/acme/app/"))
			if instead != nil && instead(w, r) {
				return
			}
		}
		h.reg.ServeHTTP(w, r)
	}
	auth := r.Header.Get("Authorization")
	switch r.URL.Host {
	case "auth.docker.io":
		_, _ = fmt.Fprintf(w, `{"token":"for %s"}`, auth)
	case "index.docker.io", "registry-1.docker.io":
		if !strings.HasPrefix(auth, "Bearer for ") {
			w.Header().Set("WWW-Authenticate", `Bearer realm="https://auth.docker.io/token",service="registry.docker.io"`)
			w.WriteHeader(http.StatusUnauthorized)
			break
		}
		answer("hub", h.hubAnswer)
	case dockerhub.MirrorHost:
		h.mirrorAuth = append(h.mirrorAuth, auth)
		answer("mirror", h.mirrorAnswer)
	default:
		return nil, fmt.Errorf("request to an unexpected host: %s", r.URL)
	}
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	resp := w.Result()
	resp.Request = r
	return resp, nil
}

func (h *dockerHub) check(t *testing.T, ref string, cred *Credential) Verdict {
	h.seen, h.mirrorAuth = nil, nil
	return (&Checker{Transport: h}).Check(t.Context(), ref, cred)
}

// hubPulls is how many pulls Docker Hub counted: one for each manifest it sent.
func (h *dockerHub) hubPulls() (n int) {
	for _, request := range h.seen {
		if strings.HasPrefix(request, "GET hub manifests/") {
			n++
		}
	}
	return n
}

// reads names what the last check read, without digests: "GET mirror index",
// "GET mirror manifest", "GET mirror config".
func (h *dockerHub) reads(t *testing.T) []string {
	t.Helper()
	index, manifest, config := h.digests(t)
	names := strings.NewReplacer("manifests/"+index, "index", "manifests/1", "tag", "manifests/"+manifest, "manifest", "blobs/"+config, "config")
	reads := slices.Clone(h.seen)
	for i, request := range reads {
		reads[i] = names.Replace(request)
	}
	return reads
}

// digests are those of hubImage's index, its amd64 manifest and that one's config.
func (h *dockerHub) digests(t *testing.T) (index, manifest, config string) {
	t.Helper()
	get := func(reference string) (string, io.Reader) {
		w := httptest.NewRecorder()
		h.reg.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v2/acme/app/manifests/"+reference, nil))
		return w.Header().Get("Docker-Content-Digest"), w.Body
	}
	index, body := get("1")
	listed, err := v1.ParseIndexManifest(body)
	if err != nil {
		t.Fatal(err)
	}
	child, _ := platformChild(listed, DefaultPlatform)
	manifest, body = get(child.Digest.String())
	parsed, err := v1.ParseManifest(body)
	if err != nil {
		t.Fatal(err)
	}
	return index, manifest, parsed.Config.Digest.String()
}

// logs returns what is logged until the test ends.
func logs(t *testing.T) *bytes.Buffer {
	var out bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	return &out
}

// w4/892: the check of a public Docker Hub image is no pull of Docker Hub's.
// Docker Hub is asked for the digest alone, and the mirror by that digest.
func TestCheckReadsDockerHubImagesFromTheMirrorByDigest(t *testing.T) {
	h := newDockerHub(t)
	index, manifest, _ := h.digests(t)
	fromIndex := []string{"GET mirror index", "GET mirror manifest", "GET mirror config"}
	for ref, want := range map[string][]string{
		"acme/app:1":                              append([]string{"HEAD hub tag"}, fromIndex...),
		"docker.io/acme/app:1":                    append([]string{"HEAD hub tag"}, fromIndex...),
		"index.docker.io/acme/app:1":              append([]string{"HEAD hub tag"}, fromIndex...),
		"registry-1.docker.io/acme/app:1":         append([]string{"HEAD hub tag"}, fromIndex...),
		"acme/app@" + index:                       append([]string{"HEAD hub index"}, fromIndex...),
		"acme/app:1@" + index:                     append([]string{"HEAD hub index"}, fromIndex...),
		"docker.io/acme/app:untagged@" + manifest: {"HEAD hub manifest", "GET mirror manifest", "GET mirror config"},
	} {
		log := logs(t)
		if got := h.check(t, ref, nil); got != (Verdict{Deployable: true}) {
			t.Errorf("%s: verdict = %+v, want deployable", ref, got)
		}
		if got := h.reads(t); !slices.Equal(got, want) {
			t.Errorf("%s: requests = %q, want %q", ref, got, want)
		}
		if slices.ContainsFunc(h.mirrorAuth, func(auth string) bool { return auth != "" }) {
			t.Errorf("%s: the mirror was sent Authorization %q", ref, h.mirrorAuth)
		}
		if got := log.String(); !strings.Contains(got, "read the image's metadata from the Docker Hub mirror") || strings.Contains(got, "acme") {
			t.Errorf("%s: log = %q, want the mirror's read and not the image's name", ref, got)
		}
	}
}

// A mirror with no copy, a changed one or no answer costs the check nothing but
// the pulls it made without a mirror: Docker Hub answers.
func TestCheckDockerHubImageWithoutTheMirror(t *testing.T) {
	status := func(code int) func(*testing.T, *dockerHub) {
		return func(_ *testing.T, h *dockerHub) {
			h.mirrorAnswer = func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(code); return true }
		}
	}
	// edited changes the mirror's answer for one of the image's three documents.
	edited := func(which int, edit func(header http.Header, body []byte) []byte) func(*testing.T, *dockerHub) {
		return func(t *testing.T, h *dockerHub) {
			index, manifest, config := h.digests(t)
			path := []string{"/manifests/" + index, "/manifests/" + manifest, "/blobs/" + config}[which]
			h.mirrorAnswer = func(w http.ResponseWriter, r *http.Request) bool {
				if !strings.HasSuffix(r.URL.Path, path) {
					return false
				}
				original := httptest.NewRecorder()
				h.reg.ServeHTTP(original, r)
				body := edit(original.Header(), original.Body.Bytes())
				for key, values := range original.Header() {
					w.Header()[key] = values
				}
				w.Header().Set("Content-Length", fmt.Sprint(len(body)))
				_, _ = w.Write(body)
				return true
			}
		}
	}
	changed := func(_ http.Header, body []byte) []byte { return append(body, ' ') }
	// A registry client believes the digest beside a signed schema 1 manifest.
	signed := func(header http.Header, body []byte) []byte {
		header.Set("Content-Type", "application/vnd.docker.distribution.manifest.v1+prettyjws")
		return append(body, ' ')
	}
	retyped := func(header http.Header, body []byte) []byte {
		header.Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
		return body
	}
	for name, breaks := range map[string]func(*testing.T, *dockerHub){
		"refused":                 status(http.StatusUnauthorized),
		"no such image":           status(http.StatusNotFound),
		"rate limited":            status(http.StatusTooManyRequests),
		"server error":            status(http.StatusInternalServerError),
		"unavailable":             status(http.StatusServiceUnavailable),
		"another index":           edited(0, changed),
		"another signed index":    edited(0, signed),
		"an index typed an image": edited(0, retyped),
		"another manifest":        edited(1, changed),
		"another signed manifest": edited(1, signed),
		"another config":          edited(2, changed),
	} {
		t.Run(name, func(t *testing.T) {
			h, log := newDockerHub(t), logs(t)
			breaks(t, h)
			if got := h.check(t, hubImage, nil); got != (Verdict{Deployable: true}) {
				t.Errorf("verdict = %+v, want Docker Hub's deployable", got)
			}
			if len(h.mirrorAuth) == 0 || h.hubPulls() != 2 {
				t.Errorf("requests = %q, want the mirror asked and then two manifests of Docker Hub's", h.reads(t))
			}
			if got := log.String(); !strings.Contains(got, "the Docker Hub mirror did not serve the image") || strings.Contains(got, "acme") {
				t.Errorf("log = %q, want the mirror's failure and not the image's name", got)
			}
		})
	}
}

// A mirror that never answers spends its own few seconds, not the time of the
// read of Docker Hub that follows.
func TestCheckGivesUpOnAStalledMirror(t *testing.T) {
	h := newDockerHub(t)
	h.mirrorAnswer = func(_ http.ResponseWriter, r *http.Request) bool { <-r.Context().Done(); return true }
	h.hubAnswer = func(_ http.ResponseWriter, r *http.Request) bool {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/manifests/1") {
			time.Sleep(defaultTimeout - time.Second)
		}
		return false
	}
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		got := h.check(t, hubImage, nil)
		if took := time.Since(started); got != (Verdict{Deployable: true}) || took != dockerhub.MirrorTimeout+defaultTimeout-time.Second {
			t.Fatalf("verdict = %+v after %s, want deployable after the mirror's %s and Docker Hub's 9s", got, took, dockerhub.MirrorTimeout)
		}
	})
}

// What Docker Hub refuses, or cannot answer, is the check's answer, and is
// never asked of the mirror: an image that is private, deleted or misspelled is
// not one anyone may read.
func TestCheckDockerHubAnswerDecidesBeforeTheMirror(t *testing.T) {
	for status, want := range map[int]Verdict{
		http.StatusUnauthorized:       {Code: FailureDoesNotExist, Reason: "the registry refused an anonymous read"},
		http.StatusForbidden:          {Code: FailureDoesNotExist, Reason: "the registry refused an anonymous read"},
		http.StatusNotFound:           {Code: FailureDoesNotExist, Reason: "the registry has no such image"},
		http.StatusTooManyRequests:    {Reason: "the registry is limiting reads; try again later"},
		http.StatusServiceUnavailable: {Reason: "the registry answered HTTP 503"},
	} {
		h := newDockerHub(t)
		h.hubAnswer = func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(status); return true }
		if got := h.check(t, hubImage, nil); got != want {
			t.Errorf("status %d: verdict = %+v, want %+v", status, got, want)
		}
		if reads := h.reads(t); !slices.Equal(reads, []string{"HEAD hub tag"}) {
			t.Errorf("status %d: requests = %q, want one HEAD", status, reads)
		}
	}

	t.Run("no answer", func(t *testing.T) {
		h := newDockerHub(t)
		h.hubAnswer = func(_ http.ResponseWriter, r *http.Request) bool { <-r.Context().Done(); return true }
		synctest.Test(t, func(t *testing.T) {
			want, started := Verdict{Reason: "the registry did not answer within 10s"}, time.Now()
			got := h.check(t, hubImage, nil)
			if took := time.Since(started); got != want || took != defaultTimeout || len(h.mirrorAuth) != 0 {
				t.Errorf("verdict = %+v after %s, requests %q; want %+v after %s and no read of the mirror", got, took, h.reads(t), want, defaultTimeout)
			}
		})
	})
}

// An answer to the HEAD that names no digest leaves nothing to ask the mirror
// for, so Docker Hub is read as it was without one.
func TestCheckDockerHubThatNamesNoDigest(t *testing.T) {
	h := newDockerHub(t)
	h.hubAnswer = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Type", "application/vnd.oci.image.index.v1+json")
			w.Header().Set("Content-Length", "100")
		}
		return r.Method == http.MethodHead
	}
	if got := h.check(t, hubImage, nil); got != (Verdict{Deployable: true}) {
		t.Errorf("verdict = %+v, want deployable", got)
	}
	if want, got := []string{"HEAD hub tag", "GET hub tag", "GET hub manifest", "GET hub config"}, h.reads(t); !slices.Equal(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}
}

// A customer's credential goes to the registry it is for: a check that carries
// one asks Docker Hub for everything, and the mirror for nothing.
func TestCredentialedCheckNeverAsksTheMirror(t *testing.T) {
	h := newDockerHub(t)
	if got := h.check(t, hubImage, &Credential{Username: user, Password: password}); got != (Verdict{Deployable: true}) {
		t.Errorf("verdict = %+v, want deployable", got)
	}
	if want, got := []string{"GET hub tag", "GET hub manifest", "GET hub config"}, h.reads(t); !slices.Equal(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}
}

// The mirror's copy gets the verdict Docker Hub's would, in the same words.
func TestCheckJudgesTheMirrorsCopyAsDockerHubs(t *testing.T) {
	h := newDockerHub(t)
	h.pushIndex("acme/app:armonly", linuxARM64)
	h.pushImage("acme/app:arm", linuxARM64)
	h.pushSized("acme/app:huge", appv1alpha1.MaxImageCompressedBytes+1)
	h.pushEdited("acme/app:noconfig", func(m *v1.Manifest) { m.Config.Size = 0 })
	for tag, code := range map[string]string{
		"armonly": FailureUnsupportedPlatform, "arm": FailureUnsupportedPlatform, "huge": FailureImageTooLarge, "noconfig": "",
	} {
		h.mirrorAnswer = nil
		mirrored := h.check(t, "acme/app:"+tag, nil)
		if h.hubPulls() != 0 {
			t.Errorf("%s: requests = %q, want no manifest of Docker Hub's", tag, h.seen)
		}
		h.mirrorAnswer = func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(http.StatusNotFound); return true }
		if direct := h.check(t, "acme/app:"+tag, nil); mirrored != direct || direct.Code != code || direct.Reason == "" {
			t.Errorf("%s: the mirror's copy gives %+v and Docker Hub's %+v; want both the same, with code %q", tag, mirrored, direct, code)
		}
	}
}

// The mirror holds Docker Hub's images. Another registry's are never asked of it.
func TestCheckOfAnotherRegistryNeverAsksTheMirror(t *testing.T) {
	f := newFakeRegistry(t, false)
	f.pushImage(hubImage, DefaultPlatform)
	var asked []string
	c := &Checker{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.Method+" "+r.URL.Host)
		if r.URL.Host != registryHost {
			return nil, fmt.Errorf("request to an unexpected host: %s", r.URL)
		}
		return routes{registryHost: f.srv}.RoundTrip(r)
	})}
	wantVerdict(t, c.Check(t.Context(), ref(hubImage), nil), true, "")
	// The version check, the manifest and the config.
	if want := slices.Repeat([]string{"GET " + registryHost}, 3); !slices.Equal(asked, want) {
		t.Errorf("requests = %q, want %q", asked, want)
	}
}
