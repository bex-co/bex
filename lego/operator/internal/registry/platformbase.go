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
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	boundedhttp "github.com/bex-co/bex/lego/operator/internal/httpclient"
)

// The platform's copy of the native common base (w8-routine/m985, ADR060 D4).
//
// Every native image starts with the pinned common base's own blobs: BuildKit
// exports a pulled base's layers as they are. A new App's repository holds
// none of them, and Zot answers a push's HEAD from that repository alone
// (hydrateBlobOnRead stays off, ADR107 S-4), so a first push sent the whole
// 799 MB base again though the registry stored it for every other App.
//
// So the operator keeps one copy of the base in PlatformBaseRepository
// (BaseSeeder), and links its layers into an App's own repository, with the
// builder credential, once it has created that App's native build Job
// (LinkPlatformBase). A static site's carrier is built on the pinned busybox
// instead (w37/m1138), which the repository holds beside the common base
// under its own tag, and its build links that (w37/m1139). The push's HEADs then find them, and it sends only the
// layers the build made. Only the builder reads or writes the repository: no
// App's grant names it, so the "**" rule and the adminPolicy cover it. What a
// link puts in an App's repository is what the platform's own manifest names,
// the public base the App's build pulled anyway, and never another App's blob.
// Neither step is on a build's path: whatever they leave undone, the push
// uploads.
const (
	// PlatformBaseRepository holds the platform's copy of each pinned native
	// base. No App can own it: an App's repository is a Kubernetes name, or one
	// under its workspace, and neither holds a "_"; a build cache's ends in
	// "_cache" (identity.CacheRepo).
	PlatformBaseRepository = "bex_native-base"

	// baseSeedInterval is how often BaseSeeder checks the copy is still there
	// (one HEAD), and baseSeedRetry the wait after a failed seed.
	baseSeedInterval = time.Hour
	baseSeedRetry    = 10 * time.Minute

	// linkMountTimeout bounds each of a link's mounts (LinkPlatformBase).
	linkMountTimeout = 30 * time.Second
)

// PlatformBaseTag is the tag the platform's copy of image, a digest-pinned
// reference, carries for platform: one per pin, so a moved pin seeds again.
func PlatformBaseTag(image string, platform Platform) (string, error) {
	_, _, _, digest, ok := ParseImageRef(image)
	if !ok || !IsDigest(digest) {
		return "", fmt.Errorf("native base %q is not pinned by digest", image)
	}
	tag := platform.OS + "-" + platform.Architecture + "-" + strings.TrimPrefix(digest, "sha256:")
	if !imageTagPattern.MatchString(tag) {
		return "", fmt.Errorf("native base platform %s makes no tag", platform)
	}
	return tag, nil
}

// SeedPlatformBase copies image's manifest for the hosting platform, with its
// config and layers, byte for byte into PlatformBaseRepository under
// PlatformBaseTag, unless that tag is already there, and reports whether it
// copied. source reads image's registry anonymously (the base is public);
// authorization is the builder's on registryHost.
func SeedPlatformBase(ctx context.Context, source *http.Client, image string, httpClient *http.Client, registryHost, authorization string) (bool, error) {
	tag, err := PlatformBaseTag(image, hostingPlatform)
	if err != nil {
		return false, err
	}
	dst, err := newManifestRequester(ctx, httpClient, registryHost, authorization)
	if err != nil {
		return false, err
	}
	resp, err := dst.do(http.MethodHead, "/v2/"+PlatformBaseRepository+"/manifests/"+tag, "", nil)
	if err != nil {
		return false, fmt.Errorf("look for the platform base: %w", err)
	}
	switch resp.status {
	case http.StatusOK:
		return false, nil
	case http.StatusNotFound:
	default:
		return false, copyStatusError(resp.status, resp.header, fmt.Errorf("look for the platform base: status %d", resp.status))
	}

	host, repo, _, digest, _ := ParseImageRef(image)
	detail, err := ReadImageDetailForPlatform(ctx, source, host, repo, digest, "", hostingPlatform)
	if err != nil {
		return false, fmt.Errorf("read native base: %w", err)
	}
	src := ImageSource{HTTPClient: source, RegistryHost: host, Repo: repo, Reference: detail.PlatformDigest}
	manifest, err := readManifestBytes(ctx, src)
	if err != nil {
		return false, fmt.Errorf("read native base manifest: %w", err)
	}
	var doc struct {
		Config LayerDescriptor   `json:"config"`
		Layers []LayerDescriptor `json:"layers"`
	}
	if err := json.Unmarshal(manifest, &doc); err != nil {
		return false, fmt.Errorf("decode native base manifest: %w", err)
	}
	dstBase, err := baseFor(registryHost, authorization)
	if err != nil {
		return false, err
	}
	blobs := append([]LayerDescriptor{doc.Config}, doc.Layers...)
	if err := ensureLayersInDest(ctx, src, blobs, dst, dstBase, registryHost, PlatformBaseRepository, authorization, httpClient); err != nil {
		return false, err
	}
	if err := dst.putManifest(PlatformBaseRepository, tag, detail.ManifestMediaType, manifest); err != nil {
		return false, err
	}
	return true, nil
}

// readManifestBytes reads src's manifest at its digest Reference, verified, so
// it can be stored unchanged.
func readManifestBytes(ctx context.Context, src ImageSource) ([]byte, error) {
	base, err := imageRepoBase(src.RegistryHost, src.Repo, src.Reference, src.Authorization)
	if err != nil {
		return nil, err
	}
	ctx, cancel := boundedhttp.WithTimeout(ctx)
	defer cancel()
	data, _, err := newRepoSession(src.HTTPClient, base, src.Authorization).do(ctx, http.MethodGet, "manifests/"+src.Reference)
	if err != nil {
		return nil, err
	}
	if got := fmt.Sprintf("sha256:%x", sha256.Sum256(data)); got != src.Reference {
		return nil, fmt.Errorf("manifest digest mismatch")
	}
	return data, nil
}

// LinkPlatformBase links each layer of the platform's copy of image into repo,
// an App's image repository, and reports how many it linked. authorization is
// the builder's. It links only what the platform's own manifest names, the
// public base, so repo gains no other repository's blob. A mount that fails
// leaves that layer for the push to upload, and the link goes on to the next
// until ctx ends; the error names every layer it left.
//
// Each mount may wait up to linkMountTimeout. Zot answers it only once it
// holds its store's lock, which its background tasks hold for seconds at a
// time for minutes after each config reload, and a new App's ACL is a
// config reload just before its first build: on production the shared
// transport's 3 s wait for response headers ended the sixth mount of every
// such link, and the link stopped there (w8-routine/m985/t009, w37/m1139).
func LinkPlatformBase(ctx context.Context, httpClient *http.Client, registryHost, authorization, image, repo string) (int, error) {
	tag, err := PlatformBaseTag(image, hostingPlatform)
	if err != nil {
		return 0, err
	}
	if !imageRepoPattern.MatchString(repo) || repo == PlatformBaseRepository {
		return 0, fmt.Errorf("invalid repository %q to link the platform base into", repo)
	}
	m, err := newManifestRequester(ctx, httpClient, registryHost, authorization)
	if err != nil {
		return 0, err
	}
	defer m.patient(linkMountTimeout)()
	manifest, _, err := m.getManifest(PlatformBaseRepository, tag)
	if err != nil {
		return 0, err
	}
	var refs manifestRefs
	if err := json.Unmarshal(manifest, &refs); err != nil || len(refs.Manifests) > 0 {
		return 0, fmt.Errorf("the platform base %s is not an image manifest", tag)
	}
	linked := 0
	var errs []error
	for _, layer := range refs.Layers {
		if ctx.Err() != nil {
			errs = append(errs, ctx.Err())
			break
		}
		if !IsDigest(layer.Digest) {
			errs = append(errs, fmt.Errorf("the platform base %s names an invalid layer digest", tag))
			continue
		}
		if err := m.mountBlob(PlatformBaseRepository, repo, layer.Digest); err != nil {
			errs = append(errs, err)
			continue
		}
		linked++
	}
	return linked, errors.Join(errs...)
}

// BaseSeeder keeps the platform's copy of each of Images in
// PlatformBaseRepository while the manager leads: a seed now, a check every
// Interval, and a retry after Retry when a seed fails. No build waits for it.
type BaseSeeder struct {
	// Client reads PushSecret. It is uncached: the Secret lives outside the
	// manager's Secret cache.
	Client client.Client
	// Registry is the registry host (BEX_REGISTRY).
	Registry string
	// PushSecret is the builder's docker config Secret. An empty Name writes
	// anonymously (the dev registry).
	PushSecret client.ObjectKey
	// HTTPClient reaches Registry, and SourceHTTPClient the Images' registries.
	HTTPClient, SourceHTTPClient *http.Client
	// Images are the pinned native bases (build.NativeImageBases): the common
	// base and a static site's carrier base.
	Images []string

	// Zero values mean the package defaults; tests shrink them.
	Interval, Retry time.Duration
}

// NeedLeaderElection keeps a standby from copying the bases too.
func (s *BaseSeeder) NeedLeaderElection() bool { return true }

// Start implements manager.Runnable.
func (s *BaseSeeder) Start(ctx context.Context) error {
	log := logf.Log.WithName("native-base-seed")
	for {
		wait := cmp.Or(s.Interval, baseSeedInterval)
		for _, image := range s.Images {
			seeded, err := s.Seed(ctx, image)
			switch {
			case err != nil:
				log.Error(err, "the platform's copy of a native base is not seeded; first native pushes send it whole until it is", "image", image)
				wait = cmp.Or(s.Retry, baseSeedRetry)
			case seeded:
				log.Info("seeded the platform's copy of a native base", "image", image, "repository", PlatformBaseRepository)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
}

// Seed is one SeedPlatformBase of image with the builder's credential.
func (s *BaseSeeder) Seed(ctx context.Context, image string) (bool, error) {
	auth, err := builderAuthorization(ctx, s.Client, s.PushSecret, s.Registry)
	if err != nil {
		return false, err
	}
	return SeedPlatformBase(ctx, s.SourceHTTPClient, image, s.HTTPClient, s.Registry, auth)
}
