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
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// forecast_test.go is w9/m1171 t002 (docs/ADR130 D4): the registry's size
// forecast, read from a fake registry and checked against sums worked by hand.

// fakeImage is an image manifest: its config and layers as digest → size.
type fakeImage struct {
	config string
	layers []string
}

// forecastRegistry is a distribution API over named blobs (blob name → size).
// Tags name manifests by key; a manifest key that is not in manifests is a
// tag retention removed after the listing (404).
type forecastRegistry struct {
	t         *testing.T
	auth      string // required Authorization value; "" accepts any
	blobs     map[string]int64
	manifests map[string]fakeImage         // manifest key → image
	indexes   map[string][]string          // index key → child manifest keys
	repos     map[string]map[string]string // repo → tag → manifest key
	failRepo  string                       // manifest reads in this repository answer 500

	mu    sync.Mutex
	reads int
}

func blobDigest(name string) string {
	sum := sha256.Sum256([]byte(name))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (f *forecastRegistry) manifestBody(key string) ([]byte, bool) {
	if children, ok := f.indexes[key]; ok {
		type entry struct {
			Digest string `json:"digest"`
		}
		idx := struct {
			Manifests []entry `json:"manifests"`
		}{}
		for _, child := range children {
			idx.Manifests = append(idx.Manifests, entry{Digest: blobDigest(child)})
		}
		body, _ := json.Marshal(idx)
		return body, true
	}
	img, ok := f.manifests[key]
	if !ok {
		return nil, false
	}
	type desc struct {
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	}
	m := struct {
		Config desc   `json:"config"`
		Layers []desc `json:"layers"`
	}{Config: desc{blobDigest(img.config), f.blobs[img.config]}}
	for _, l := range img.layers {
		m.Layers = append(m.Layers, desc{blobDigest(l), f.blobs[l]})
	}
	body, _ := json.Marshal(m)
	return body, true
}

func (f *forecastRegistry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.reads++
	f.mu.Unlock()
	if f.auth != "" && r.Header.Get("Authorization") != f.auth {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/v2/")
	switch {
	case path == "_catalog":
		names := make([]string, 0, len(f.repos))
		for name := range f.repos {
			names = append(names, name)
		}
		slices.Sort(names)
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		last := r.URL.Query().Get("last")
		page := []string{}
		for _, name := range names {
			if name > last && len(page) < n {
				page = append(page, name)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string][]string{"repositories": page})
	case strings.HasSuffix(path, "/tags/list"):
		repo := strings.TrimSuffix(path, "/tags/list")
		tags, ok := f.repos[repo]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		list := make([]string, 0, len(tags))
		for tag := range tags {
			list = append(list, tag)
		}
		slices.Sort(list)
		_ = json.NewEncoder(w).Encode(map[string]any{"name": repo, "tags": list})
	case strings.Contains(path, "/manifests/"):
		repo, ref, _ := strings.Cut(path, "/manifests/")
		if repo == f.failRepo {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		key, ok := f.repos[repo][ref]
		if !ok { // a child of an index, by digest
			for k := range f.manifests {
				if blobDigest(k) == ref {
					key, ok = k, true
				}
			}
		}
		body, found := f.manifestBody(key)
		if !ok || !found {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Docker-Content-Digest", blobDigest(key))
		_, _ = w.Write(body)
	default:
		f.t.Errorf("unexpected request %s", r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

// forecastFixture is a registry whose forecast is worked by hand below.
//
//   - tea-a/tea-a-below's plan keeps 5, so it keeps 6 builds with the serving
//     one (servingBuild), and holds 2 (gen-1/live-1 one image, gen-2 the
//     other, and a cosign signature that is no build). base (100) is shared
//     with tea-a/tea-a-below_cache, so each repository holds 50 of it.
//     Held 1+50+10+1+30 = 92, unique 1+10+1+30 = 42: 50 + 6×42/2 = 176.
//   - tea-a/tea-a-at's plan keeps 1, 2 with the serving build, and it holds
//     2: 40 shared, 20 unique, 40 + 2×20/2 = 60.
//   - tea-a/tea-a-above keeps 2 the same way and holds 3: 60 shared,
//     30 unique, 60 + 2×30/3 = 80.
//   - tea-a/tea-a-plain has no plan label, so the catch-all keeps 10 live
//     builds: 1 build of 10, 10×10/1 = 100.
//   - tea-a/tea-a-src is a Build Source, kept by the pushed window (5):
//     1 build of 2, 5×2 = 10. Its gen-9 tag was removed by retention after the
//     listing and holds nothing.
//
// app_builds = 176+60+80+100+10 = 426. build_cache: 4 + 50 = 54. sandbox: an
// index of two images, 1+500 + 1+600 = 1102. other: the builder, 3+200 = 203,
// and the repository of an App being deleted, 7.
func forecastFixture(t *testing.T) *forecastRegistry {
	sig := "sha256-" + strings.Repeat("ab", 32) + ".sig"
	return &forecastRegistry{
		t: t,
		blobs: map[string]int64{
			"c1": 1, "base": 100, "u1": 10, "c2": 1, "u2": 30,
			"c3": 2, "base2": 40, "u3": 8, "c4": 2, "u4": 8,
			"c5": 1, "base3": 60, "u5": 9, "c6": 1, "u6": 9, "c7": 1, "u7": 9,
			"c8": 4, "c9": 1, "l9": 500, "c10": 1, "l10": 600,
			"c11": 3, "l11": 200, "c12": 1, "l12": 9, "c13": 1, "l13": 1,
			"csig": 1, "lsig": 1000, "c14": 2, "l14": 5,
		},
		manifests: map[string]fakeImage{
			"img1": {"c1", []string{"base", "u1"}}, "img2": {"c2", []string{"base", "u2"}},
			"sig":  {"csig", []string{"lsig"}},
			"img3": {"c3", []string{"base2", "u3"}}, "img4": {"c4", []string{"base2", "u4"}},
			"img5": {"c5", []string{"base3", "u5"}}, "img6": {"c6", []string{"base3", "u6"}},
			"img7":       {"c7", []string{"base3", "u7"}},
			"cache":      {"c8", []string{"base"}},
			"snap-amd64": {"c9", []string{"l9"}}, "snap-arm64": {"c10", []string{"l10"}},
			"builder": {"c11", []string{"l11"}},
			"img12":   {"c12", []string{"l12"}}, "img13": {"c13", []string{"l13"}},
			"img14": {"c14", []string{"l14"}},
		},
		indexes: map[string][]string{"snap-index": {"snap-amd64", "snap-arm64"}},
		repos: map[string]map[string]string{
			"tea-a/tea-a-below":                   {"gen-1": "img1", "live-1": "img1", "gen-2": "img2", sig: "sig"},
			"tea-a/tea-a-below_cache":             {"buildcache": "cache"},
			"tea-a/tea-a-at":                      {"live-1": "img3", "live-2": "img4"},
			"tea-a/tea-a-above":                   {"live-1": "img5", "live-2": "img6", "live-3": "img7"},
			"tea-a/tea-a-plain":                   {"gen-1": "img12"},
			"tea-a/tea-a-src":                     {"gen-8": "img13", "gen-9": "gone"},
			"tea-a/tea-a-leaving":                 {"gen-1": "img14"},
			"snapshots/tea-a-sandbox/abc-sandbox": {"snap-gen1": "snap-index"},
			"bex-cnb-builder":                     {"latest": "builder"},
		},
	}
}

// forecastApps are the Apps of forecastFixture's repositories.
func forecastApps() []client.Object {
	// An App's name carries its workspace, and its repository is <ws>/<name>.
	app := func(name, kept string) *appv1alpha1.App { return keptApp("tea-a", "tea-a-"+name, kept) }
	src := app("src", "")
	src.Spec.Type = appv1alpha1.TypeBuildSource
	leaving := app("leaving", "30")
	leaving.Finalizers = []string{"app.bex.co/finalizer"}
	leaving.DeletionTimestamp = &metav1.Time{Time: metav1.Now().Time}
	return []client.Object{app("below", "5"), app("at", "1"), app("above", "1"), app("plain", ""), src, leaving}
}

func newForecaster(t *testing.T, reg *forecastRegistry, objs ...client.Object) *Forecaster {
	t.Helper()
	srv := httptest.NewServer(reg)
	t.Cleanup(srv.Close)
	scheme := testScheme(t)
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(append(forecastApps(), objs...)...).Build()
	return &Forecaster{
		Apps: cl, Client: cl, Registry: strings.TrimPrefix(srv.URL, "http://"),
		ZotNamespace: "bex-registry", HTTPClient: srv.Client(), pageSize: 2,
	}
}

func assertForecast(t *testing.T, got map[string]float64, want map[string]float64) {
	t.Helper()
	for _, kind := range ForecastKinds {
		if math.Abs(got[kind]-want[kind]) > 1e-9 {
			t.Errorf("%s = %v, want %v (all: %v)", kind, got[kind], want[kind], got)
		}
	}
}

func TestForecastMatchesTheHandSum(t *testing.T) {
	f := newForecaster(t, forecastFixture(t))
	got, err := f.Forecast(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	assertForecast(t, got, map[string]float64{
		ForecastAppBuilds: 426, ForecastBuildCache: 54, ForecastSandbox: 1102, ForecastOther: 210,
	})
}

// Each repository on its own, so a wrong term names the shape it broke.
func TestForecastBelowAtAndAboveTheCount(t *testing.T) {
	for _, tc := range []struct {
		repo string
		want float64
	}{
		// Alone, base is the repository's own: 100 + 6×42/2.
		{"tea-a/tea-a-below", 226},
		{"tea-a/tea-a-at", 60},
		{"tea-a/tea-a-above", 80},
	} {
		t.Run(tc.repo, func(t *testing.T) {
			reg := forecastFixture(t)
			reg.repos = map[string]map[string]string{tc.repo: reg.repos[tc.repo]}
			got, err := newForecaster(t, reg).Forecast(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			assertForecast(t, got, map[string]float64{ForecastAppBuilds: tc.want})
		})
	}
}

// The forecast counts the builds retention keeps, read from the retention
// config itself (w41/020): a plan's 5, 15 or 30 plus the serving build
// (w41/m5), the catch-all's live window for an App with no plan label, and
// the pushed window for a Build Source, whose builds are never promoted. The
// forecast read the plan's count alone and fell one build short of what each
// labelled repository holds.
func TestForecastCountsWhatRetentionKeeps(t *testing.T) {
	const pushed = 7
	f := &Forecaster{RetentionCount: pushed}
	for _, kept := range []string{"5", "15", "30"} {
		app := keptApp("tea-a", "web", kept)
		policies := keptBuildsPolicies([]appv1alpha1.App{*app}, pushed)
		if len(policies) != 1 {
			t.Fatalf("plan %s: %d retention policies, want 1", kept, len(policies))
		}
		if got, want := f.keptBuilds(app), policies[0].KeepTags[0].MostRecentlyPushedCount; got != want {
			t.Errorf("plan %s: the forecast counts %d builds, retention keeps %d", kept, got, want)
		}
	}

	catchAll := zotStorageFor(pushed, nil).Retention.Policies[0].KeepTags
	if got, want := f.keptBuilds(keptApp("tea-a", "web", "")), catchAll[0].MostRecentlyPushedCount; got != want {
		t.Errorf("no plan label: the forecast counts %d builds, the catch-all keeps %d", got, want)
	}
	src := keptApp("tea-a", "src", "30")
	src.Spec.Type = appv1alpha1.TypeBuildSource
	if got, want := f.keptBuilds(src), catchAll[len(catchAll)-1].MostRecentlyPushedCount; got != want {
		t.Errorf("Build Source: the forecast counts %d builds, the pushed window keeps %d", got, want)
	}
}

// Production's push Secret is Opaque with the key config.json
// (scripts/registry-secrets.sh); its kpack copy is a dockerconfigjson Secret.
// The forecast read only the second and never ran on production.
func TestForecastReadsWithTheBuilderCredential(t *testing.T) {
	const credential = "bex-builder:s3cret"
	basic := base64.StdEncoding.EncodeToString([]byte(credential))
	for _, key := range []string{"config.json", corev1.DockerConfigJsonKey} {
		t.Run(key, func(t *testing.T) {
			reg := forecastFixture(t)
			reg.auth = "Basic " + basic
			f := newForecaster(t, reg)
			cfg, _ := json.Marshal(map[string]any{"auths": map[string]any{
				f.Registry: map[string]string{"auth": basic},
			}})
			f.PushSecret = client.ObjectKey{Namespace: "bex-build", Name: "bex-registry-push"}
			if err := f.Client.Create(context.Background(), &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Namespace: f.PushSecret.Namespace, Name: f.PushSecret.Name},
				Data:       map[string][]byte{key: cfg},
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := f.Forecast(context.Background()); err != nil {
				t.Fatalf("forecast with the builder credential: %v", err)
			}

			f.PushSecret.Name = "missing"
			if _, err := f.Forecast(context.Background()); err == nil {
				t.Fatal("a missing push Secret must fail the forecast, not read anonymously")
			}
		})
	}
}

func TestForecastBoundsOneRound(t *testing.T) {
	reg := forecastFixture(t)
	f := newForecaster(t, reg)
	f.maxManifests = 5
	if _, err := f.Forecast(context.Background()); err == nil || !strings.Contains(err.Error(), "more than 5 reads") {
		t.Fatalf("err = %v, want the read budget named", err)
	}
	if reg.reads > 5 {
		t.Fatalf("%d reads past a budget of 5", reg.reads)
	}

	f = newForecaster(t, forecastFixture(t))
	f.maxRepositories = 3
	if _, err := f.Forecast(context.Background()); err == nil || !strings.Contains(err.Error(), "more than 3 repositories") {
		t.Fatalf("err = %v, want the repository bound named", err)
	}
}

// A round that fails leaves the last values: a forecast of zero would read as
// an empty registry, and the over-capacity alert would clear.
func TestExportKeepsTheLastValuesWhenARoundFails(t *testing.T) {
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Namespace: "bex-registry", Name: DefaultZotPVC},
		Status: corev1.PersistentVolumeClaimStatus{
			Capacity: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("200Gi")},
		},
	}
	reg := forecastFixture(t)
	f := newForecaster(t, reg, pvc)
	if err := f.Export(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := testutil.ToFloat64(capacityBytesGauge); got != 200*(1<<30) {
		t.Fatalf("capacity = %v, want 200 GiB", got)
	}
	if got := testutil.ToFloat64(forecastBytesGauge.WithLabelValues(ForecastSandbox)); got != 1102 {
		t.Fatalf("sandbox = %v, want 1102", got)
	}
	stamp := testutil.ToFloat64(forecastSuccessGauge)

	reg.failRepo = "tea-a/tea-a-at"
	if err := f.Export(context.Background()); err == nil {
		t.Fatal("a manifest read that fails must fail the round")
	}
	if got := testutil.ToFloat64(forecastBytesGauge.WithLabelValues(ForecastAppBuilds)); got != 426 {
		t.Fatalf("app_builds = %v after a failed round, want the last value 426", got)
	}
	if got := testutil.ToFloat64(forecastSuccessGauge); got != stamp {
		t.Fatalf("success timestamp moved on a failed round: %v → %v", stamp, got)
	}

	// A capacity that cannot be read keeps its last value and does not hold
	// back the forecast.
	reg.failRepo = ""
	if err := f.Client.Delete(context.Background(), pvc); err != nil {
		t.Fatal(err)
	}
	if err := f.Export(context.Background()); err == nil {
		t.Fatal("an unreadable volume claim must be reported")
	}
	if got := testutil.ToFloat64(capacityBytesGauge); got != 200*(1<<30) {
		t.Fatalf("capacity = %v after a failed read, want the last value", got)
	}
}

func TestForecastBytesSplitsSharedBlobs(t *testing.T) {
	// Two repositories share a 90-byte blob: each holds 45 of it.
	got := forecastBytes([]forecastRepo{
		{kind: ForecastOther, images: []map[string]int64{{"x": 90, "a": 10}}},
		{kind: ForecastSandbox, images: []map[string]int64{{"x": 90}}},
		// An App repository with no build yet forecasts what it holds: nothing.
		{kind: ForecastAppBuilds, count: 30},
	})
	assertForecast(t, got, map[string]float64{ForecastOther: 55, ForecastSandbox: 45})
	if len(got) != len(ForecastKinds) {
		t.Fatalf("every kind is reported, got %v", got)
	}
}
