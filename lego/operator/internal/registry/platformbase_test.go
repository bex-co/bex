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
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/identity"
)

const testBuilderAuth = "Basic YmV4LWJ1aWxkZXI6czNjcmV0" // bex-builder:s3cret

// countingHandler records every request a fake registry answers.
type countingHandler struct {
	next     http.Handler
	mu       sync.Mutex
	requests []string // "METHOD path"
	auth     []string
}

func (c *countingHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	c.requests = append(c.requests, r.Method+" "+r.URL.Path)
	c.auth = append(c.auth, r.Header.Get("Authorization"))
	c.mu.Unlock()
	c.next.ServeHTTP(w, r)
}

func (c *countingHandler) count(method, pathPart string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, r := range c.requests {
		if strings.HasPrefix(r, method+" ") && strings.Contains(r, pathPart) {
			n++
		}
	}
	return n
}

// pinnedBase publishes a one-platform image index in source's "bex-co/run",
// as ghcr.io serves the common base, and returns its pinned reference.
func pinnedBase(t *testing.T, source *fakeRegistry, host, content string) string {
	t.Helper()
	l1, d1, mt := makeTarLayer(t, map[string]string{"etc/base": content}, nil, false)
	l2, d2, _ := makeTarLayer(t, map[string]string{"usr/bin/tool": content + "-tool"}, nil, false)
	platformDigest := pushFakeImage(t, source, "bex-co/run", "", nil, nil, nil, nil, []builtLayer{
		{data: l1, diffID: d1, mediaType: mt}, {data: l2, diffID: d2, mediaType: mt},
	})
	index, _ := json.Marshal(map[string]any{
		"schemaVersion": 2,
		"mediaType":     "application/vnd.oci.image.index.v1+json",
		"manifests": []map[string]any{{
			"mediaType": ociManifestMediaType, "digest": platformDigest, "size": 1,
			"platform": map[string]string{"os": "linux", "architecture": "amd64"},
		}},
	})
	return host + "/bex-co/run@" + source.putManifest("bex-co/run", "", "application/vnd.oci.image.index.v1+json", index)
}

// newBaseSeeder is a seeder from an anonymous source registry into a
// destination that holds the builder's push Secret.
func newBaseSeeder(t *testing.T) (s *BaseSeeder, source *fakeRegistry, sourceHost string, dest *fakeRegistry, counted *countingHandler) {
	t.Helper()
	source, _, sourceHost = newFakeRegistry(t)
	dest = &fakeRegistry{manifests: map[string]fakeManifest{}, blobs: map[string][]byte{}, uploads: map[string]*bytes.Buffer{}}
	counted = &countingHandler{next: dest}
	srv := httptest.NewServer(counted)
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "http://")
	cfg, _ := json.Marshal(map[string]any{"auths": map[string]any{
		host: map[string]string{"auth": strings.TrimPrefix(testBuilderAuth, "Basic ")},
	}})
	cl := fake.NewClientBuilder().WithScheme(testScheme(t)).WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "bex-build", Name: "bex-registry-push"},
		Data:       map[string][]byte{pushConfigKey: cfg},
	}).Build()
	image := pinnedBase(t, source, sourceHost, "v1")
	return &BaseSeeder{
		Client: cl, Registry: host, PushSecret: client.ObjectKey{Namespace: "bex-build", Name: "bex-registry-push"},
		HTTPClient: srv.Client(), Images: []string{image},
	}, source, sourceHost, dest, counted
}

func TestPlatformBaseTagNamesThePinAndThePlatform(t *testing.T) {
	hex := strings.Repeat("a", 64)
	tag, err := PlatformBaseTag("ghcr.io/bex-co/bex-cnb-run@sha256:"+hex, Platform{OS: "linux", Architecture: "amd64"})
	if err != nil || tag != "linux-amd64-"+hex {
		t.Fatalf("tag = %q, %v; want linux-amd64-<the pin's hex>", tag, err)
	}
	if _, err := PlatformBaseTag("ghcr.io/bex-co/bex-cnb-run:latest", DefaultPlatform); err == nil {
		t.Fatal("a base not pinned by digest has no platform copy")
	}
}

// The seed stores the base's platform manifest byte for byte, so the copy's
// layers are the very blobs BuildKit exports into every native image, and it
// seeds a pin once.
func TestBaseSeederCopiesThePinnedBaseOncePerPin(t *testing.T) {
	ctx := context.Background()
	s, source, sourceHost, dest, counted := newBaseSeeder(t)
	image := s.Images[0]
	seeded, err := s.Seed(ctx, image)
	if err != nil || !seeded {
		t.Fatalf("first seed = %v, %v; want a copy", seeded, err)
	}
	tag, _ := PlatformBaseTag(image, DefaultPlatform)
	stored, ok := dest.manifests[PlatformBaseRepository+":"+tag]
	if !ok {
		t.Fatalf("no %s:%s after the seed", PlatformBaseRepository, tag)
	}
	var doc struct {
		Config LayerDescriptor   `json:"config"`
		Layers []LayerDescriptor `json:"layers"`
	}
	if err := json.Unmarshal(stored.body, &doc); err != nil || len(doc.Layers) != 2 {
		t.Fatalf("stored manifest %s: %v", stored.body, err)
	}
	for _, blob := range append(doc.Layers, doc.Config) {
		if !bytes.Equal(dest.blobs[PlatformBaseRepository+"@"+blob.Digest], source.blobs["bex-co/run@"+blob.Digest]) {
			t.Errorf("blob %s was not copied byte for byte", blob.Digest)
		}
	}
	if platform := source.manifests["bex-co/run:"+stored.digest]; !bytes.Equal(platform.body, stored.body) {
		t.Error("the copy is not the base's own linux/amd64 manifest")
	}
	for _, a := range counted.auth {
		if a != testBuilderAuth {
			t.Fatalf("a request carried %q, not the builder's credential", a)
		}
	}

	uploads := counted.count(http.MethodPost, "/blobs/uploads/")
	if seeded, err := s.Seed(ctx, image); err != nil || seeded {
		t.Fatalf("second seed = %v, %v; a seeded pin is left alone", seeded, err)
	}
	if got := counted.count(http.MethodPost, "/blobs/uploads/"); got != uploads {
		t.Fatalf("a seeded pin started %d more uploads", got-uploads)
	}

	moved := pinnedBase(t, source, sourceHost, "v2")
	if seeded, err := s.Seed(ctx, moved); err != nil || !seeded {
		t.Fatalf("seed after the pin moved = %v, %v; want a copy", seeded, err)
	}
	newTag, _ := PlatformBaseTag(moved, DefaultPlatform)
	if _, ok := dest.manifests[PlatformBaseRepository+":"+newTag]; !ok || newTag == tag {
		t.Fatalf("the moved pin has no copy of its own (tag %s)", newTag)
	}
}

func TestBaseSeederNeedsThePushSecret(t *testing.T) {
	s, _, _, _, counted := newBaseSeeder(t)
	s.PushSecret.Name = "missing"
	if _, err := s.Seed(context.Background(), s.Images[0]); err == nil {
		t.Fatal("a missing push Secret must fail the seed, not write anonymously")
	}
	if len(counted.requests) != 0 {
		t.Fatalf("the registry saw %v without a credential", counted.requests)
	}
}

// platformCopy is a registry holding the platform's copy of a base with
// layers l1 and l2.
func platformCopy(t *testing.T) (*fakeCopyRegistry, *httptest.Server, string, string) {
	t.Helper()
	image := "ghcr.io/bex-co/bex-cnb-run@sha256:" + strings.Repeat("b", 64)
	tag, _ := PlatformBaseTag(image, DefaultPlatform)
	l1, l2, cfg := "sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("2", 64), "sha256:"+strings.Repeat("c", 64)
	reg := &fakeCopyRegistry{
		manifests: map[string]string{PlatformBaseRepository + "@" + tag: `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json",` +
			`"config":{"digest":"` + cfg + `"},"layers":[{"digest":"` + l1 + `"},{"digest":"` + l2 + `"}]}`},
		blobs:    map[string]bool{PlatformBaseRepository + "@" + l1: true, PlatformBaseRepository + "@" + l2: true, PlatformBaseRepository + "@" + cfg: true},
		declined: map[string]bool{},
	}
	srv := httptest.NewServer(reg)
	t.Cleanup(srv.Close)
	return reg, srv, image, l1
}

func TestLinkPlatformBaseLinksTheBaseLayersIntoTheAppRepository(t *testing.T) {
	reg, srv, image, l1 := platformCopy(t)
	l2 := "sha256:" + strings.Repeat("2", 64)
	linked, err := LinkPlatformBase(context.Background(), srv.Client(), strings.TrimPrefix(srv.URL, "http://"), testBuilderAuth, image, "tea-a/web")
	if err != nil || linked != 2 {
		t.Fatalf("linked %d, %v; want both layers", linked, err)
	}
	if !reg.blobs["tea-a/web@"+l1] || !reg.blobs["tea-a/web@"+l2] {
		t.Fatalf("the App's repository holds %v", reg.blobs)
	}
	if reg.blobs["tea-a/web@sha256:"+strings.Repeat("c", 64)] {
		t.Error("the base's config was linked; the App's image has its own")
	}
	for _, a := range reg.auth {
		if a != testBuilderAuth {
			t.Fatalf("a request carried %q, not the builder's credential", a)
		}
	}
}

func TestLinkPlatformBaseWithoutAPlatformCopyLinksNothing(t *testing.T) {
	reg, srv, _, _ := platformCopy(t)
	other := "ghcr.io/bex-co/bex-cnb-run@sha256:" + strings.Repeat("d", 64)
	linked, err := LinkPlatformBase(context.Background(), srv.Client(), strings.TrimPrefix(srv.URL, "http://"), testBuilderAuth, other, "tea-a/web")
	var refused *RefusedError
	if linked != 0 || !errors.As(err, &refused) || refused.Status != http.StatusNotFound {
		t.Fatalf("linked %d, %v; want the missing copy's 404", linked, err)
	}
	for key := range reg.blobs {
		if strings.HasPrefix(key, "tea-a/web@") {
			t.Fatalf("linked %s with no copy of this pin", key)
		}
	}
}

// A refused mount leaves its layer for the push and closes the upload session
// it opened; the link goes on to the next layer.
func TestLinkPlatformBaseGoesOnPastARefusedMountAndClosesItsSession(t *testing.T) {
	reg, srv, image, l1 := platformCopy(t)
	l2 := "sha256:" + strings.Repeat("2", 64)
	reg.declined[l1] = true
	linked, err := LinkPlatformBase(context.Background(), srv.Client(), strings.TrimPrefix(srv.URL, "http://"), testBuilderAuth, image, "tea-a/web")
	if err == nil || !strings.Contains(err.Error(), l1) || linked != 1 {
		t.Fatalf("linked %d, %v; want the second layer linked and the first's refusal", linked, err)
	}
	if reg.blobs["tea-a/web@"+l1] || !reg.blobs["tea-a/web@"+l2] {
		t.Fatalf("the App's repository holds %v; want only the layer whose mount was not refused", reg.blobs)
	}
	if len(reg.abandoned) != 1 {
		t.Fatalf("abandoned sessions %v; the upload a refused mount opens must be closed", reg.abandoned)
	}
}

// Zot answers a mount only once it holds its store's lock, which its
// background tasks hold for seconds after each config reload, and a new App's
// first build follows its own ACL's reload. A transport that gives up on
// response headers sooner (the shared one waits 3 s) must not end the link:
// on production it ended every new App's at its sixth layer (w37/m1139).
func TestLinkPlatformBaseWaitsOutARegistryHeldBehindItsStoreLock(t *testing.T) {
	reg, _, image, l1 := platformCopy(t)
	l2 := "sha256:" + strings.Repeat("2", 64)
	const hold = 300 * time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			time.Sleep(hold)
		}
		reg.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	impatient := srv.Client()
	impatient.Transport.(*http.Transport).ResponseHeaderTimeout = hold / 3
	impatient.Timeout = hold / 2

	linked, err := LinkPlatformBase(context.Background(), impatient, strings.TrimPrefix(srv.URL, "http://"), testBuilderAuth, image, "tea-a/web")
	if err != nil || linked != 2 {
		t.Fatalf("linked %d, %v; want both layers, each mount answered after %s", linked, err, hold)
	}
	if !reg.blobs["tea-a/web@"+l1] || !reg.blobs["tea-a/web@"+l2] {
		t.Fatalf("the App's repository holds %v", reg.blobs)
	}
	if got := impatient.Transport.(*http.Transport).ResponseHeaderTimeout; got != hold/3 {
		t.Fatalf("the caller's transport now waits %s for headers; the link must not change a shared client", got)
	}
}

// The link stops once its context ends, leaving the rest to the push.
func TestLinkPlatformBaseStopsWhenItsContextEnds(t *testing.T) {
	reg, _, image, _ := platformCopy(t)
	ctx, cancel := context.WithCancel(context.Background())
	var mounts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			mounts.Add(1)
			cancel()
			<-r.Context().Done()
			return
		}
		reg.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	linked, err := LinkPlatformBase(ctx, srv.Client(), strings.TrimPrefix(srv.URL, "http://"), testBuilderAuth, image, "tea-a/web")
	if linked != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("linked %d, %v; want nothing linked and the context's end", linked, err)
	}
	if got := mounts.Load(); got != 1 {
		t.Fatalf("the registry saw %d mounts; the link must stop at the one its context ended in", got)
	}
}

func TestLinkPlatformBaseRefusesThePlatformRepositoryAsATarget(t *testing.T) {
	_, srv, image, _ := platformCopy(t)
	for _, repo := range []string{PlatformBaseRepository, "../x", ""} {
		if _, err := LinkPlatformBase(context.Background(), srv.Client(), strings.TrimPrefix(srv.URL, "http://"), testBuilderAuth, image, repo); err == nil {
			t.Errorf("linked into %q", repo)
		}
	}
}

// No App identity can name the platform's repository, so no App's grant
// ever reaches it and the canonical "**" rule leaves it to the builder.
func TestNoAppOwnsThePlatformBaseRepository(t *testing.T) {
	c := newTestCreds(t, htpasswdSecret())
	ctx := context.Background()
	for _, name := range []string{"bex", "bex-native-base", "native-base"} {
		for _, ws := range []string{"", "tea-a"} {
			id := identity.ForApp(name, ws)
			if id.Repo() == PlatformBaseRepository || id.CacheRepo() == PlatformBaseRepository || id.PriorCacheRepo() == PlatformBaseRepository {
				t.Fatalf("%+v names the platform base repository", id)
			}
			if err := c.EnsureCredsFor(ctx, id, "apps"); err != nil {
				t.Fatal(err)
			}
		}
	}
	data := storedConfig(t, c)
	if zotHasRepo(data, PlatformBaseRepository) {
		t.Fatalf("the zot config names %s: %v", PlatformBaseRepository, zotRepos(data)[PlatformBaseRepository])
	}
	if !zotRepoGrantsWith(data, "**", zotBuilderUser, zotReadWriteActions, nil) {
		t.Fatal("the catch-all no longer leaves unclaimed repositories to the builder alone")
	}
}
