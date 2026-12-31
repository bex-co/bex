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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/registry"
)

// Exact runtime versions (w8/175). Render installs the exact version a service
// pins (PYTHON_VERSION=3.11.9, NODE_VERSION=18.18.0); the reviewed lines
// (docs/ADR060 D7) pin one patch each. When a service pins another patch of a
// line, the resolve phase looks the official image for that exact tag up and
// pins its digest for this build, so the toolchain is the one the service asked
// for and the digest is the one the build log records. Only the four official
// Docker Hub repositories the lines already use are ever consulted, and only a
// fully qualified version of the requested line; anything else, or any lookup
// failure, keeps the line's reviewed image and says so in the build log.
//
// An exact Erlang/OTP (w8/197) also reads the official erlang repository and
// hexpm's Elixir builds, which are named by Elixir and OTP release; see
// pinErlangVersion.

// ExactImageResolver resolves Docker Hub tags of the reviewed repositories.
// A repo is an official image name ("python", "erlang") or hexpm's
// "hexpm/elixir".
type ExactImageResolver interface {
	// ResolveTag returns the manifest digest ("sha256:…") of
	// docker.io/<repo>:<tag>; ok is false when the tag does not exist, and
	// the error wraps errV1Manifest when its only manifest is one no build
	// can pull.
	ResolveTag(ctx context.Context, repo, tag string) (digest string, ok bool, err error)
	// ListTags returns the repo's tags that begin with prefix.
	ListTags(ctx context.Context, repo, prefix string) ([]string, error)
	// ImageMetadata returns the pinned image's verified hosting-platform (Linux/amd64 in production) environment and build history.
	ImageMetadata(ctx context.Context, image string) (env, history []string, err error)
	// NodeSourceDigest binds an exact EOL Node rebuild to its official source archive.
	NodeSourceDigest(ctx context.Context, version string) (string, error)
}

const (
	// erlangRepo is the official Erlang/OTP images, one tag per release.
	erlangRepo = "erlang"
	// hexpmElixirRepo publishes Elixir built on each Erlang/OTP release.
	hexpmElixirRepo = "hexpm/elixir"
	// hexpmErlangRepo supplies exact OTP builds for the common Bookworm base.
	hexpmErlangRepo = "hexpm/erlang"
	// bunRepo is Bun's official image, which floating tags (latest, canary)
	// and exact releases are resolved from.
	bunRepo = "oven/bun"
)

// exactRepos are the repositories an exact version may name: the official
// toolchain repositories, the official erlang images and hexpm's Elixir.
var exactRepos = map[string]bool{nativePythonRuntime: true, nativeNodeRuntime: true, nativeRubyRuntime: true, nativeElixirRuntime: true,
	erlangRepo: true, hexpmElixirRepo: true, hexpmErlangRepo: true, bunRepo: true}

// repoPath is a repo's Docker Hub path: official images live under library/.
func repoPath(repo string) string {
	if strings.Contains(repo, "/") {
		return repo
	}
	return "library/" + repo
}

var tagPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// DockerHubResolver reads digests from Docker Hub's registry API and tag
// listings from its Hub API, anonymously.
type DockerHubResolver struct {
	Client      *http.Client
	AuthURL     string // token endpoint; defaults to Docker Hub's
	RegistryURL string // registry base; defaults to Docker Hub's
	HubURL      string // Hub API base, for tag listings; defaults to Docker Hub's
	NodeDistURL string // official Node source metadata; tests may use a local server

	// wait is how the reads wait out Docker Hub's rate limit (registryWait).
	wait registryWait

	metadataMu    sync.Mutex
	metadataCache map[dockerHubMetadataKey]dockerHubMetadata
}

type dockerHubMetadataKey struct {
	registry, repo, digest string
}

type dockerHubMetadata struct {
	env, history []string
}

const maxImageMetadataCacheEntries = 64

func (d *DockerHubResolver) NodeSourceDigest(ctx context.Context, version string) (string, error) {
	if !fullVersion.MatchString(version) {
		return "", fmt.Errorf("invalid exact Node source version")
	}
	base := d.NodeDistURL
	if base == "" {
		base = "https://nodejs.org/dist"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v"+version+"/SHASUMS256.txt", nil)
	if err != nil {
		return "", err
	}
	response, err := d.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("node source metadata answered %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxTokenBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxTokenBytes {
		return "", fmt.Errorf("node source metadata exceeds its limit")
	}
	checksum := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[1] != "node-v"+version+".tar.xz" {
			continue
		}
		if checksum != "" || !digestPattern.MatchString("sha256:"+fields[0]) {
			return "", fmt.Errorf("ambiguous or invalid Node source checksum")
		}
		checksum = fields[0]
	}
	if checksum == "" {
		return "", fmt.Errorf("official metadata has no exact Node source archive")
	}
	return checksum, nil
}

// NewDockerHubResolver is the production resolver.
func NewDockerHubResolver() *DockerHubResolver {
	return &DockerHubResolver{
		Client:      &http.Client{Timeout: 10 * time.Second},
		AuthURL:     "https://auth.docker.io/token",
		RegistryURL: "https://registry-1.docker.io",
		HubURL:      "https://hub.docker.com",
	}
}

// WaitAsOneBuild has the resolver say in log when its wait for Docker Hub
// begins, and leave in file when it ends, for the build's later phases.
func (d *DockerHubResolver) WaitAsOneBuild(file string, log io.Writer) {
	d.wait.file, d.wait.say = file, log
}

const maxTokenBytes = 64 << 10

// ResolveTag implements ExactImageResolver. It asks Docker Hub only for a tag
// bex pins no digest of (shippedDigest).
func (d *DockerHubResolver) ResolveTag(ctx context.Context, repo, tag string) (string, bool, error) {
	if !exactRepos[repo] || !tagPattern.MatchString(tag) {
		return "", false, fmt.Errorf("%s:%s is not a reviewed runtime image tag", repo, tag)
	}
	if digest := shippedDigest(repo, tag); digest != "" {
		return digest, true, nil
	}
	digest, found := "", false
	err := d.wait.read(ctx, repo+":"+tag, func() (err error) {
		digest, found, err = d.tagDigest(ctx, repo, tag)
		return err
	})
	return digest, found, err
}

// tagDigest asks the registry once for the digest repo:tag has now.
func (d *DockerHubResolver) tagDigest(ctx context.Context, repo, tag string) (string, bool, error) {
	token, err := d.token(ctx, repo)
	if err != nil {
		return "", false, err
	}
	u := fmt.Sprintf("%s/v2/%s/manifests/%s", d.RegistryURL, repoPath(repo), tag)
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u, nil)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json")
	resp, err := d.Client.Do(req)
	if err != nil {
		return "", false, registry.NewTransientError(err, 0)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		if strings.HasPrefix(resp.Header.Get("Content-Type"), schema1MediaType) {
			return "", false, fmt.Errorf("%s:%s: %w", repo, tag, errV1Manifest)
		}
		digest := resp.Header.Get("Docker-Content-Digest")
		if !digestPattern.MatchString(digest) {
			return "", false, errors.New("registry answered without a content digest")
		}
		return digest, true, nil
	case http.StatusNotFound:
		return "", false, nil
	default:
		return "", false, registry.StatusFailure("the registry", resp.StatusCode, resp.Header)
	}
}

var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// schema1MediaType prefixes Docker's retired v1 manifest types (signed or
// not), which some official images from before 2017 still have as their only
// form (node:6.0.0-wheezy). Docker Hub answers with one whatever Accept asks
// for, and BuildKit no longer pulls it (w8/401).
const schema1MediaType = "application/vnd.docker.distribution.manifest.v1+"

// errV1Manifest is ResolveTag's answer for a tag whose only manifest is in
// Docker's retired v1 format: the image exists, but no build can pull it.
var errV1Manifest = errors.New("the image is in Docker's retired v1 manifest format, which the builder cannot pull")

// ImageMetadata implements ExactImageResolver. It asks Docker Hub only for an
// image the binary does not know (shippedImage).
func (d *DockerHubResolver) ImageMetadata(ctx context.Context, image string) (env, history []string, err error) {
	ref, digest, pinned := strings.Cut(image, "@")
	repo, _, tagged := strings.Cut(ref, ":")
	// Go and Rust have reviewed pinned lines, without exact-version tag lookup.
	metadataRepo := exactRepos[repo] || repo == "golang" || repo == "rust"
	if !pinned || !tagged || !metadataRepo || !digestPattern.MatchString(digest) {
		return nil, nil, fmt.Errorf("%s is not a pinned reviewed runtime image", image)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if known, ok := shippedImage(digest); ok {
		return slices.Clone(known.Env), slices.Clone(known.History), nil
	}
	// Only this resolver's verified immutable metadata is reused. The endpoint
	// is part of the key so a custom registry cannot borrow another's result.
	endpoint := d.RegistryURL
	key := dockerHubMetadataKey{endpoint, repoPath(repo), digest}
	d.metadataMu.Lock()
	cached, found := d.metadataCache[key]
	d.metadataMu.Unlock()
	if found {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		return slices.Clone(cached.env), slices.Clone(cached.history), nil
	}
	err = d.wait.read(ctx, ref, func() (err error) {
		env, history, err = registry.ReadImageRuntimeMetadata(ctx, d.Client, endpoint, repoPath(repo), digest, "")
		return err
	})
	if err == nil && len(env) == 0 {
		return nil, nil, fmt.Errorf("pinned runtime image %s has no environment", image)
	}
	if err == nil {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		d.metadataMu.Lock()
		if d.metadataCache == nil || len(d.metadataCache) >= maxImageMetadataCacheEntries {
			d.metadataCache = make(map[dockerHubMetadataKey]dockerHubMetadata)
		}
		d.metadataCache[key] = dockerHubMetadata{env, history}
		d.metadataMu.Unlock()
		return slices.Clone(env), slices.Clone(history), nil
	}
	return env, history, err
}

const (
	// tagPageSize is the Hub API's largest page; maxTagPages bounds a listing.
	// An Elixir and OTP minor (1.16.3-erlang-26.2.) names over 3,000 hexpm
	// builds across every OS and build date, so pinErlangVersion lists the
	// official erlang releases (a few hundred tags a major) and one release's
	// Debian builds at a time (w8/373).
	tagPageSize  = 100
	maxTagPages  = 30
	maxPageBytes = 4 << 20
)

// ListTags implements ExactImageResolver through the Hub API's tag search,
// which answers in about a second where the registry's own sorted listing
// takes tens of seconds to seek into a repository as large as hexpm/elixir.
// The search matches a substring, so only the tags that begin with prefix
// are kept.
func (d *DockerHubResolver) ListTags(ctx context.Context, repo, prefix string) ([]string, error) {
	if !exactRepos[repo] || !tagPattern.MatchString(prefix) {
		return nil, fmt.Errorf("%s:%s is not a reviewed runtime image tag prefix", repo, prefix)
	}
	if tags := shippedBuilds(repo, prefix); tags != nil {
		return tags, nil
	}
	path := repoPath(repo)
	var tags []string
	for page := 1; page <= maxTagPages; page++ {
		q := url.Values{"name": {prefix}, "page_size": {strconv.Itoa(tagPageSize)}, "page": {strconv.Itoa(page)}}
		var names []string
		var more bool
		err := d.wait.read(ctx, "the tags of "+repo, func() (err error) {
			names, more, err = d.tagPage(ctx, fmt.Sprintf("%s/v2/repositories/%s/tags?%s", d.HubURL, path, q.Encode()))
			return err
		})
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if strings.HasPrefix(name, prefix) {
				tags = append(tags, name)
			}
		}
		if !more {
			return tags, nil
		}
	}
	return nil, fmt.Errorf("%s has more than %d tags matching %s", repo, maxTagPages*tagPageSize, prefix)
}

// tagPage reads one page of a Hub tag search; more says another page follows.
func (d *DockerHubResolver) tagPage(ctx context.Context, u string) (names []string, more bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, false, err
	}
	resp, err := d.Client.Do(req)
	if err != nil {
		return nil, false, registry.NewTransientError(err, 0)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, false, registry.StatusFailure("the tag listing "+u, resp.StatusCode, resp.Header)
	}
	var body struct {
		Next    *string `json:"next"`
		Results []struct {
			Name string `json:"name"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxPageBytes)).Decode(&body); err != nil {
		return nil, false, fmt.Errorf("tag listing: %w", err)
	}
	for _, r := range body.Results {
		names = append(names, r.Name)
	}
	return names, body.Next != nil && *body.Next != "" && len(body.Results) > 0, nil
}

func (d *DockerHubResolver) token(ctx context.Context, repo string) (string, error) {
	q := url.Values{"service": {"registry.docker.io"}, "scope": {"repository:" + repoPath(repo) + ":pull"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.AuthURL+"?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	resp, err := d.Client.Do(req)
	if err != nil {
		return "", registry.NewTransientError(err, 0)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", registry.StatusFailure("the registry token endpoint", resp.StatusCode, resp.Header)
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxTokenBytes)).Decode(&body); err != nil || body.Token == "" {
		return "", errors.New("registry token endpoint answered without a token")
	}
	return body.Token, nil
}
