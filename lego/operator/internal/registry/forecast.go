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
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The registry's size forecast (docs/ADR130 D4, w9/m1171 t002): what Zot will
// hold once every App repository keeps the builds retention keeps of it, so
// the volume is grown from a number before an alert at 70% or 85% asks for it.
//
// Every repository in the catalog is read, through the builder credential
// (the global adminPolicy), and falls into one kind:
//
//   - app_builds: an App's image repository. Its forecast is
//     shared + count × unique / builds, where builds are the distinct images
//     its tags name, unique is the bytes of the blobs only one of those builds
//     uses, shared is the rest, and count is what retention keeps of its
//     builds (keptBuilds: the plan's count plus the serving build, else the
//     catch-all's live count). Below its count the repository grows by its
//     mean new bytes per build, at its count it stays, and above it retention
//     trims it. Later builds share base layers more than this assumes, so it
//     is an upper bound.
//   - build_cache: a <repo>_cache repository (one tag, replaced by each build).
//   - sandbox: everything under the snapshot prefix, which sandboxes write and
//     ADR130 D2's sweep and the meter's reaper delete.
//   - other: the platform builder, legacy -cache repositories, Build Source
//     carriers past their count and anything unowned.
//
// The last three are forecast at what they hold now. A blob's bytes are a
// manifest's config.size and layers[].size (the byte source of ADR023 and
// ADR130 D3), and a blob that several repositories share is split evenly
// between them, so the four kinds sum to what Zot stores once, as its dedupe
// does. Manifests themselves and cosign's signature tags are left out: they
// are a few KiB each.
//
// No repository name goes into a label (ADR060 D4). A round that fails leaves
// the last values in place, and bex_registry_forecast_success_timestamp_seconds
// says when they were read.

// Forecast kinds, the values of bex_registry_forecast_bytes's kind label.
const (
	ForecastAppBuilds  = "app_builds"
	ForecastBuildCache = "build_cache"
	ForecastSandbox    = "sandbox"
	ForecastOther      = "other"
)

// ForecastKinds is every kind, in the order the gauges are written.
var ForecastKinds = []string{ForecastAppBuilds, ForecastBuildCache, ForecastSandbox, ForecastOther}

const (
	// forecastInterval is how often the manifests are read: at most hourly
	// (w9/m1171 t002), since an App's build count moves by one per build.
	forecastInterval = time.Hour
	// forecastRetry is the wait after a failed round.
	forecastRetry = 10 * time.Minute
	// forecastCatalogPage is the catalog page size.
	forecastCatalogPage = 1000
	// forecastMaxRepositories and forecastMaxManifests bound one round: a
	// registry past either is not forecast, and the last values stand.
	// Production held 66 repositories and about 700 tags on 2026-12-15.
	forecastMaxRepositories = 5000
	forecastMaxManifests    = 20000
	// DefaultZotPVC is the Zot StatefulSet's volume claim
	// (deploy/gitops/base/zot.yaml), whose capacity is the forecast's bound.
	DefaultZotPVC = "zot-pvc-zot-0"
	// defaultSnapshotPrefix is the repository prefix sandboxes write under
	// (opensandbox-controller --snapshot-registry, ADR104 D11).
	defaultSnapshotPrefix = "snapshots"
)

var (
	forecastBytesGauge = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "bex_registry_forecast_bytes",
		Help: "Bytes Zot will hold once each App repository keeps its plan's count of builds plus the serving one, by kind " +
			"(app_builds, build_cache, sandbox, other; docs/ADR130 D4). Shared blobs are split between the repositories that use them.",
	}, []string{"kind"})
	capacityBytesGauge = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "bex_registry_capacity_bytes",
		Help: "Capacity of the Zot registry's volume claim, the bound bex_registry_forecast_bytes is compared with.",
	})
	forecastSuccessGauge = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "bex_registry_forecast_success_timestamp_seconds",
		Help: "When the registry forecast was last read in full. A failed round leaves the forecast's last values in place.",
	})
)

func init() {
	ctrlmetrics.Registry.MustRegister(forecastBytesGauge, capacityBytesGauge, forecastSuccessGauge)
}

// cosignTag is a signature, attestation or SBOM cosign stores beside an image
// (<repo>:sha256-<hex>.sig). Each is a few KiB and no build.
var cosignTag = regexp.MustCompile(`^sha256-[0-9a-f]{64}\.(sig|att|sbom)$`)

// Forecaster exports the registry's forecast every forecastInterval while the
// manager leads.
type Forecaster struct {
	// Apps lists every App (the manager's cache): their repositories and the
	// builds each keeps.
	Apps client.Reader
	// Client reads PushSecret and the Zot volume claim. It is uncached: both
	// live outside the manager's Secret cache.
	Client client.Client
	// Registry is the registry host (BEX_REGISTRY).
	Registry string
	// PushSecret is the builder's docker config Secret, whose user reads every
	// repository. An empty Name reads anonymously (the dev registry).
	PushSecret client.ObjectKey
	// ZotNamespace and PVC name the registry's volume claim; PVC defaults to
	// DefaultZotPVC.
	ZotNamespace, PVC string
	// SnapshotPrefix is where sandboxes write; it defaults to "snapshots".
	SnapshotPrefix string
	// RetentionCount is the catch-all's pushed window (Creds.RetentionCount).
	RetentionCount int
	HTTPClient     *http.Client

	// Zero values mean the package defaults; tests shrink them.
	Interval, Retry                         time.Duration
	pageSize, maxRepositories, maxManifests int
}

// NeedLeaderElection keeps a standby from reading the registry twice.
func (f *Forecaster) NeedLeaderElection() bool { return true }

// Start implements manager.Runnable: one round now, then one per interval.
func (f *Forecaster) Start(ctx context.Context) error {
	log := logf.Log.WithName("registry-forecast")
	for {
		wait := cmp.Or(f.Interval, forecastInterval)
		if err := f.Export(ctx); err != nil {
			log.Error(err, "registry forecast not updated; the last values stand")
			wait = cmp.Or(f.Retry, forecastRetry)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
}

// Export reads the forecast and the volume's capacity and sets the gauges. A
// capacity that cannot be read leaves its gauge alone without holding back
// the forecast, and a forecast that cannot be read sets nothing.
func (f *Forecaster) Export(ctx context.Context) error {
	var errs []error
	if capacity, err := f.capacity(ctx); err != nil {
		errs = append(errs, err)
	} else {
		capacityBytesGauge.Set(float64(capacity))
	}
	forecast, err := f.Forecast(ctx)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, kind := range ForecastKinds {
		forecastBytesGauge.WithLabelValues(kind).Set(forecast[kind])
	}
	forecastSuccessGauge.SetToCurrentTime()
	return errors.Join(errs...)
}

// capacity is the Zot volume claim's provisioned capacity.
func (f *Forecaster) capacity(ctx context.Context) (int64, error) {
	var pvc corev1.PersistentVolumeClaim
	key := client.ObjectKey{Namespace: f.ZotNamespace, Name: cmp.Or(f.PVC, DefaultZotPVC)}
	if err := f.Client.Get(ctx, key, &pvc); err != nil {
		return 0, fmt.Errorf("read the registry volume claim %s: %w", key, err)
	}
	size, ok := pvc.Status.Capacity[corev1.ResourceStorage]
	if !ok {
		return 0, fmt.Errorf("the registry volume claim %s reports no capacity", key)
	}
	return size.Value(), nil
}

// forecastRepo is one repository as the forecast sees it: its kind, the
// builds retention keeps of it (app_builds only), and the blobs of each of
// its images.
type forecastRepo struct {
	kind   string
	count  int
	images []map[string]int64 // per distinct image: blob digest → size
}

// Forecast reads the catalog and every repository's manifests and returns
// the forecast bytes by kind. Any read that fails, past a tag retention
// removed between the listing and the lookup, fails the whole forecast: a
// partial reading would understate it.
func (f *Forecaster) Forecast(ctx context.Context) (map[string]float64, error) {
	counts, err := f.appRepositories(ctx)
	if err != nil {
		return nil, err
	}
	auth, err := builderAuthorization(ctx, f.Client, f.PushSecret, f.Registry)
	if err != nil {
		return nil, err
	}
	m, err := newManifestRequester(ctx, f.HTTPClient, f.Registry, auth)
	if err != nil {
		return nil, err
	}
	reader := &forecastReader{m: m, budget: cmp.Or(f.maxManifests, forecastMaxManifests)}
	catalog, err := reader.catalog(cmp.Or(f.pageSize, forecastCatalogPage), cmp.Or(f.maxRepositories, forecastMaxRepositories))
	if err != nil {
		return nil, err
	}
	repos := make([]forecastRepo, 0, len(catalog))
	for _, name := range catalog {
		images, err := reader.images(name)
		if err != nil {
			return nil, err
		}
		kind, count := f.classify(name, counts)
		repos = append(repos, forecastRepo{kind: kind, count: count, images: images})
	}
	return forecastBytes(repos), nil
}

// appRepositories maps each App's image repository to the builds retention
// keeps of it. An App being deleted has none: its repository is going.
func (f *Forecaster) appRepositories(ctx context.Context) (map[string]int, error) {
	var apps appv1alpha1.AppList
	if err := f.Apps.List(ctx, &apps, client.UnsafeDisableDeepCopy); err != nil {
		return nil, fmt.Errorf("list Apps: %w", err)
	}
	counts := map[string]int{}
	for i := range apps.Items {
		app := &apps.Items[i]
		if app.DeletionTimestamp != nil {
			continue
		}
		repo := identity.ForApp(app.Name, app.Labels[appv1alpha1.LabelWorkspace]).Repo()
		counts[repo] = max(counts[repo], f.keptBuilds(app))
	}
	return counts, nil
}

// keptBuilds is how many of app's builds Zot retention keeps
// (keptBuildsPolicies, zotStorageFor): its plan's count plus the serving
// build (servingBuild, w41/m5; w41/020), or the catch-all's live count. A
// Build Source's builds are never promoted, so the pushed window, which its
// workspace's policy and the catch-all share, keeps them instead.
func (f *Forecaster) keptBuilds(app *appv1alpha1.App) int {
	if app.Spec.Type == appv1alpha1.TypeBuildSource {
		return cmp.Or(f.RetentionCount, defaultRetentionCount)
	}
	if n, ok := keptBuildsOf(app); ok {
		return n + servingBuild
	}
	return liveRetentionCount
}

// classify is repo's forecast kind, and for an App repository its count.
func (f *Forecaster) classify(repo string, appCounts map[string]int) (string, int) {
	if count, ok := appCounts[repo]; ok {
		return ForecastAppBuilds, count
	}
	if strings.HasSuffix(repo, "_cache") {
		return ForecastBuildCache, 0
	}
	if strings.HasPrefix(repo, cmp.Or(f.SnapshotPrefix, defaultSnapshotPrefix)+"/") {
		return ForecastSandbox, 0
	}
	return ForecastOther, 0
}

// pushConfigKey is where scripts/registry-secrets.sh writes the builder's
// docker config in bex-registry-push, an Opaque Secret BuildKit mounts as a
// file. Its kpack copy is a dockerconfigjson Secret, with that type's own key.
const pushConfigKey = "config.json"

// builderAuthorization is the builder's Basic header on registryHost from the
// push Secret key, or "" for an anonymous registry (an empty Name). Either
// docker config key is read, as the build paths read this Secret.
func builderAuthorization(ctx context.Context, c client.Client, key client.ObjectKey, registryHost string) (string, error) {
	if key.Name == "" {
		return "", nil
	}
	var sec corev1.Secret
	if err := c.Get(ctx, key, &sec); err != nil {
		return "", fmt.Errorf("read the registry push Secret %s: %w", key, err)
	}
	cfg := sec.Data[corev1.DockerConfigJsonKey]
	if len(cfg) == 0 {
		cfg = sec.Data[pushConfigKey]
	}
	user, password, ok := BasicAuthFromDockerConfig(cfg, registryHost)
	if !ok {
		return "", fmt.Errorf("the registry push Secret %s has no credential for %s", key, registryHost)
	}
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password)), nil
}

// forecastBytes is the forecast by kind (see the package comment above
// Forecaster): each blob's size split evenly between the repositories that
// use it, and each App repository's builds brought to its count.
func forecastBytes(repos []forecastRepo) map[string]float64 {
	users := map[string]int{}
	for _, repo := range repos {
		for digest := range repo.blobs() {
			users[digest]++
		}
	}
	out := make(map[string]float64, len(ForecastKinds))
	for _, kind := range ForecastKinds {
		out[kind] = 0
	}
	for _, repo := range repos {
		used := map[string]int{}
		for _, image := range repo.images {
			for digest := range image {
				used[digest]++
			}
		}
		var held, unique float64
		for digest, size := range repo.blobs() {
			share := float64(size) / float64(users[digest])
			held += share
			if used[digest] == 1 {
				unique += share
			}
		}
		builds := len(repo.images)
		if repo.kind != ForecastAppBuilds || builds == 0 {
			out[repo.kind] += held
			continue
		}
		out[repo.kind] += held - unique + float64(repo.count)*unique/float64(builds)
	}
	return out
}

// blobs is every blob of repo's images, each once.
func (r forecastRepo) blobs() map[string]int64 {
	all := map[string]int64{}
	for _, image := range r.images {
		maps.Copy(all, image)
	}
	return all
}

// forecastReader reads the catalog and manifests within one round's budget
// of requests.
type forecastReader struct {
	m            *manifestRequester
	budget, used int
}

// get reads path, counting it against the budget. found is false for a 404.
func (r *forecastReader) get(path string, dst any) (found bool, digest string, err error) {
	if r.used >= r.budget {
		return false, "", fmt.Errorf("the registry needs more than %d reads for one forecast", r.budget)
	}
	r.used++
	resp, err := r.m.do(http.MethodGet, path, "", nil)
	if err != nil {
		return false, "", fmt.Errorf("GET %s: %w", path, err)
	}
	if resp.status == http.StatusNotFound {
		return false, "", nil
	}
	if resp.status != http.StatusOK {
		return false, "", fmt.Errorf("GET %s: status %d", path, resp.status)
	}
	if err := json.Unmarshal(resp.body, dst); err != nil {
		return false, "", fmt.Errorf("GET %s: %w", path, err)
	}
	return true, resp.header.Get("Docker-Content-Digest"), nil
}

// catalog is every repository, page by page.
func (r *forecastReader) catalog(pageSize, maxRepositories int) ([]string, error) {
	var all []string
	last := ""
	for {
		query := url.Values{"n": {strconv.Itoa(pageSize)}}
		if last != "" {
			query.Set("last", last)
		}
		var page struct {
			Repositories []string `json:"repositories"`
		}
		if _, _, err := r.get("/v2/_catalog?"+query.Encode(), &page); err != nil {
			return nil, err
		}
		all = append(all, page.Repositories...)
		if len(all) > maxRepositories {
			return nil, fmt.Errorf("the registry holds more than %d repositories", maxRepositories)
		}
		if len(page.Repositories) < pageSize {
			return all, nil
		}
		last = page.Repositories[len(page.Repositories)-1]
	}
}

// ociManifest is the part of an image manifest or index the forecast reads.
type ociManifest struct {
	Config struct {
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	} `json:"config"`
	Layers []struct {
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	} `json:"layers"`
	Manifests []struct {
		Digest string `json:"digest"`
	} `json:"manifests"`
}

// images is the blobs of each distinct image repo's tags name. A repository
// or tag gone since the listing holds nothing.
func (r *forecastReader) images(repo string) ([]map[string]int64, error) {
	var list struct {
		Tags []string `json:"tags"`
	}
	if _, _, err := r.get("/v2/"+repo+"/tags/list", &list); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var images []map[string]int64
	for _, tag := range list.Tags {
		if cosignTag.MatchString(tag) {
			continue
		}
		blobs := map[string]int64{}
		digest, found, err := r.image(repo, tag, blobs, true)
		if err != nil {
			return nil, err
		}
		if !found || seen[digest] {
			continue
		}
		seen[digest] = true
		images = append(images, blobs)
	}
	return images, nil
}

// image adds the config and layers of repo's manifest at ref to blobs, and
// for an index those of each manifest it lists. digest identifies the image:
// the registry's Docker-Content-Digest, or the ref itself.
func (r *forecastReader) image(repo, ref string, blobs map[string]int64, top bool) (digest string, found bool, err error) {
	var manifest ociManifest
	found, digest, err = r.get("/v2/"+repo+"/manifests/"+ref, &manifest)
	if err != nil || !found {
		return "", found, err
	}
	digest = cmp.Or(digest, ref)
	if len(manifest.Manifests) > 0 {
		if !top {
			return "", false, fmt.Errorf("manifest %s of %s nests an index", ref, repo)
		}
		for _, child := range manifest.Manifests {
			if _, _, err := r.image(repo, child.Digest, blobs, false); err != nil {
				return "", false, err
			}
		}
		return digest, true, nil
	}
	if manifest.Config.Size < 0 {
		return "", false, fmt.Errorf("manifest %s of %s has a negative blob size", ref, repo)
	}
	if manifest.Config.Digest != "" {
		blobs[manifest.Config.Digest] = manifest.Config.Size
	}
	for _, layer := range manifest.Layers {
		if layer.Size < 0 || layer.Digest == "" {
			return "", false, fmt.Errorf("manifest %s of %s has a layer with no digest or a negative size", ref, repo)
		}
		blobs[layer.Digest] = layer.Size
	}
	return digest, true, nil
}
