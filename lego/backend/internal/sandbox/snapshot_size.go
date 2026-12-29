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

package sandbox

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/v1/remote/transport"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// SnapshotSizer reads the stored size of a suspended sandbox's retained image
// for the storage meter (ADR023 § Sandbox snapshot storage).
type SnapshotSizer interface {
	// SnapshotBytes returns the compressed bytes of the image the sandbox whose
	// substrate id is ref was suspended to. A sandbox reads suspended while that
	// image is still uploading (w3/m807), and until then the newest one the
	// registry holds may be an earlier suspension's. ranSince, when set, is when
	// the sandbox last began to run: an image committed before it is refused with
	// errSnapshotNotReady.
	SnapshotBytes(ctx context.Context, workspaceID, ref string, ranSince time.Time) (int64, error)
}

// Defaults of the OpenSandbox controller's snapshot repository layout.
const (
	DefaultSnapshotRepoPrefix = "snapshots"
	DefaultSnapshotContainer  = "sandbox"
)

// RegistryConfig reaches the registry that holds suspended sandboxes' images.
// The repository is `<Prefix>/<ws>-sandbox/<ref>-<Container>` and the tag
// `snap-gen<N>`, as the pinned OpenSandbox controller writes them
// (deploy/opensandbox/patches/controller-snapshot-job-namespace.patch); the
// newest N is the image a resume would pull. The credential is scoped to
// `<Prefix>/**`.
type RegistryConfig struct {
	BaseURL   string // e.g. http://zot.bex-registry.svc:5000
	Prefix    string // the controller's --snapshot-registry path; default DefaultSnapshotRepoPrefix
	Container string // the sandbox container's name in the pod; default DefaultSnapshotContainer
	User      string
	Password  string
	// Credentials, when set, supplies the user and password for each call in
	// place of User and Password, so a credential rotated in a Secret is picked up
	// without a restart.
	Credentials func(context.Context) (user, password string, err error)
	HTTP        *http.Client
}

// RegistrySizer sizes a snapshot from its OCI image manifest in the registry:
// config.size plus the sum of layers[].size, the compressed blob bytes the
// registry stores. The OpenSandbox SandboxSnapshot status carries the image URI
// and digest and no size, and Zot's search extension (which would report one)
// is not enabled by the operator's config, so the distribution API is the
// source: it needs no change to either. It reads through a read-only credential.
type RegistrySizer struct {
	RegistryConfig
}

const (
	manifestAccept = "application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"
	// A manifest or tag list is a few KiB; anything past this is not one.
	maxRegistryBody = 1 << 20
)

// snapshotTag is the controller's tag for a sandbox-owned snapshot.
var snapshotTag = regexp.MustCompile(`^snap-gen([0-9]{1,18})$`)

// pendingTagPrefix precedes snapshotTag or publicCommitTag on an image whose
// layer of Docker's data has not been added yet (ADR104 D6,
// deploy/opensandbox/image-committer/dockersave.go). The save deletes the tag
// itself and leaves it behind only when it fails. No image is read by one.
const pendingTagPrefix = "pending-"

// registryRef limits the substrate id interpolated into a repository path.
var registryRef = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]{0,200}[a-z0-9])?$`)

func (r *RegistryConfig) client() *http.Client {
	if r.HTTP != nil {
		return r.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// namespacePath is the workspace's snapshot namespace in the registry, under
// which its suspended sandboxes' and imported images' repositories live.
func (r *RegistryConfig) namespacePath(workspaceID string) string {
	prefix := r.Prefix
	if prefix == "" {
		prefix = DefaultSnapshotRepoPrefix
	}
	return prefix + "/" + store.SandboxNamespace(workspaceID)
}

func (r *RegistryConfig) repository(workspaceID, ref string) (string, error) {
	if !registryRef.MatchString(ref) {
		return "", fmt.Errorf("sandbox storage: %q is not a registry-safe sandbox id", ref)
	}
	return r.namespacePath(workspaceID) + "/" + ref + "-" + r.container(), nil
}

// container is the sandbox container's name, the suffix of a sandbox's
// repository.
func (r *RegistryConfig) container() string {
	return cmp.Or(r.Container, DefaultSnapshotContainer)
}

// credentials is the user and password a registry call sends: the Secret's
// when Credentials is set, else User and Password.
func (r *RegistryConfig) credentials(ctx context.Context) (string, string, error) {
	if r.Credentials == nil {
		return r.User, r.Password, nil
	}
	user, password, err := r.Credentials(ctx)
	if err != nil {
		return "", "", fmt.Errorf("registry credentials: %w", err)
	}
	return user, password, nil
}

// registryError is a registry answer that was not a success.
type registryError struct {
	path   string
	status int
}

func (e *registryError) Error() string {
	return fmt.Sprintf("registry %s: status %d", e.path, e.status)
}

// request sends one registry call and returns the body of a 2xx answer; any
// other status is a *registryError.
func (r *RegistryConfig) request(ctx context.Context, method, path, accept string) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(r.BaseURL, "/")+path, nil)
	if err != nil {
		return nil, nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	user, password, err := r.credentials(ctx)
	if err != nil {
		return nil, nil, err
	}
	if user != "" {
		req.SetBasicAuth(user, password)
	}
	resp, err := r.client().Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("registry %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRegistryBody+1))
	if err != nil {
		return nil, nil, fmt.Errorf("registry %s: %w", path, err)
	}
	if len(body) > maxRegistryBody {
		return nil, nil, fmt.Errorf("registry %s: response too large", path)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, nil, &registryError{path: path, status: resp.StatusCode}
	}
	return body, resp.Header, nil
}

func (r *RegistryConfig) get(ctx context.Context, path, accept string) ([]byte, http.Header, error) {
	return r.request(ctx, http.MethodGet, path, accept)
}

// listTags returns a repository's tags; a repository the registry does not have
// is a *registryError with status 404.
func (r *RegistryConfig) listTags(ctx context.Context, escapedRepo, repo string) ([]string, error) {
	body, _, err := r.get(ctx, "/v2/"+escapedRepo+"/tags/list", "")
	if err != nil {
		return nil, err
	}
	var tags struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal(body, &tags); err != nil {
		return nil, fmt.Errorf("registry tags of %s: bad response", repo)
	}
	return tags.Tags, nil
}

// errSnapshotNotReady marks a snapshot repository that exists in the registry
// with no snap-gen<N> tag yet (for example while a freeze-first commit/push is
// still uploading, w3/m807).
var errSnapshotNotReady = errors.New("registry: no snapshot image yet")

// isSnapshotPending reports whether err keeps a freeze-first snapshot wait
// polling (w3/m807): the snapshot image has not landed in the registry yet,
// or the registry could not answer whether it has. A 404 repository, a
// repository with no snap-gen<N> tag yet, a throttled registry (429), a
// failing one (5xx) and a transport-level failure all may clear while the
// commit Job is still pushing, so the wait rides them out within its bound,
// as the sibling registry reads do. Definitive refusals (any other 4xx, bad
// credentials, malformed answers, a listed tag whose manifest is gone) fail
// fast instead.
func isSnapshotPending(err error) bool {
	if errors.Is(err, errSnapshotNotReady) {
		return true
	}
	var re *registryError
	if errors.As(err, &re) {
		return re.status == http.StatusNotFound ||
			re.status == http.StatusTooManyRequests ||
			re.status >= 500
	}
	// Past the tag listing the snapshot is read through go-containerregistry:
	// a throttled or failing manifest read waits like a throttled or failing
	// listing, while a manifest missing under its listed tag is an
	// inconsistency that fails fast.
	var terr *transport.Error
	if errors.As(err, &terr) {
		return terr.StatusCode == http.StatusTooManyRequests || terr.StatusCode >= 500
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

// newestSnapshot is the repository of the sandbox whose substrate id is ref
// and the tag of the newest image it committed.
func (r *RegistryConfig) newestSnapshot(ctx context.Context, workspaceID, ref string) (string, string, error) {
	repo, err := r.repository(workspaceID, ref)
	if err != nil {
		return "", "", err
	}
	tags, err := r.listTags(ctx, escapeRepository(repo), repo)
	if err != nil {
		return "", "", err
	}
	tag, ok := newestSnapshotTag(tags)
	if !ok {
		return "", "", fmt.Errorf("%w in %s", errSnapshotNotReady, repo)
	}
	return repo, tag, nil
}

// sizeClockSkew is how far a sandbox node's clock, which dates an image, may run
// behind bex-api's, which dates a sandbox's start. It stays under the time from
// a commit to the start that follows it (the push, then a new pod), so an
// earlier suspension's image never passes for this one's.
const sizeClockSkew = 2 * time.Second

// SnapshotBytes implements SnapshotSizer.
func (r *RegistrySizer) SnapshotBytes(ctx context.Context, workspaceID, ref string, ranSince time.Time) (int64, error) {
	repo, tag, err := r.newestSnapshot(ctx, workspaceID, ref)
	if err != nil {
		return 0, err
	}
	manifest, err := r.manifest(ctx, repo, tag)
	if err != nil {
		return 0, err
	}
	size, err := manifest.bytes()
	if err != nil {
		return 0, fmt.Errorf("registry manifest %s:%s: %w", repo, tag, err)
	}
	if ranSince.IsZero() {
		return size, nil
	}
	committed, err := r.imageCreated(ctx, repo, manifest.Config.Digest)
	if err != nil {
		return 0, err
	}
	// An image that does not say when it was committed is taken for this one's.
	if !committed.IsZero() && committed.Before(ranSince.Add(-sizeClockSkew)) {
		return 0, fmt.Errorf("%w in %s since the sandbox last ran", errSnapshotNotReady, repo)
	}
	return size, nil
}

// imageManifest is what sizing an image reads of its manifest.
type imageManifest struct {
	Config    manifestBlob      `json:"config"`
	Layers    []manifestBlob    `json:"layers"`
	Manifests []json.RawMessage `json:"manifests"` // an index's
}

type manifestBlob struct {
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

func (r *RegistryConfig) manifest(ctx context.Context, repo, tag string) (imageManifest, error) {
	body, _, err := r.get(ctx, "/v2/"+escapeRepository(repo)+"/manifests/"+url.PathEscape(tag), manifestAccept)
	if err != nil {
		return imageManifest{}, err
	}
	m, err := parseManifest(body)
	if err != nil {
		return m, fmt.Errorf("registry manifest %s:%s: %w", repo, tag, err)
	}
	return m, nil
}

func parseManifest(body []byte) (m imageManifest, err error) {
	if json.Unmarshal(body, &m) != nil {
		return m, errors.New("bad manifest")
	}
	return m, nil
}

// imageCreated is when repo's image with the config blob digest was committed,
// or the zero time when its config does not say.
func (r *RegistryConfig) imageCreated(ctx context.Context, repo, digest string) (time.Time, error) {
	body, _, err := r.get(ctx, "/v2/"+escapeRepository(repo)+"/blobs/"+url.PathEscape(digest), "")
	if err != nil {
		return time.Time{}, err
	}
	var config struct {
		Created time.Time `json:"created"`
	}
	if json.Unmarshal(body, &config) != nil {
		return time.Time{}, nil
	}
	return config.Created, nil
}

func escapeRepository(repo string) string {
	parts := strings.Split(repo, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// newestSnapshotTag picks the highest snap-gen<N>.
func newestSnapshotTag(tags []string) (string, bool) {
	best, bestN, found := "", int64(-1), false
	for _, t := range tags {
		m := snapshotTag.FindStringSubmatch(t)
		if m == nil {
			continue
		}
		n, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			continue
		}
		if n > bestN {
			best, bestN, found = t, n, true
		}
	}
	return best, found
}

// bytes is config.size + sum(layers[].size). An index (a multi-platform image)
// is refused: the commit job pushes one image.
func (m imageManifest) bytes() (int64, error) {
	if len(m.Manifests) > 0 || len(m.Layers) == 0 {
		return 0, fmt.Errorf("not a single-image manifest")
	}
	total := m.Config.Size
	if total < 0 {
		return 0, fmt.Errorf("negative blob size")
	}
	for _, l := range m.Layers {
		if l.Size < 0 || total > store.MaxStorageObjectBytes-l.Size {
			return 0, fmt.Errorf("blob sizes out of range")
		}
		total += l.Size
	}
	return total, nil
}

// repositoryUsage is what a repository holds, for the orphan sweep's
// attribution (ADR130 D3): its tags' manifests' config and layer bytes, each
// blob counted once, the newest creation time its images' configs state (zero
// when none does), and whether it lists a tag at all (Zot keeps an emptied
// repository in its catalog). A repository or tag gone between reads holds
// nothing, and a tag that is not a single image (an index) adds nothing.
func (r *RegistryConfig) repositoryUsage(ctx context.Context, repo string) (bytes int64, newest time.Time, tagged bool, err error) {
	tags, err := r.listTags(ctx, escapeRepository(repo), repo)
	if isRegistryNotFound(err) || (err == nil && len(tags) == 0) {
		return 0, newest, false, nil
	}
	if err != nil {
		return 0, newest, false, err
	}
	blobs := map[string]int64{}
	for _, tag := range tags {
		m, err := r.manifest(ctx, repo, tag)
		if isRegistryNotFound(err) {
			continue
		}
		if err != nil {
			return 0, newest, false, err
		}
		if m.Config.Digest == "" {
			continue
		}
		blobs[m.Config.Digest] = max(m.Config.Size, 0)
		for _, l := range m.Layers {
			blobs[l.Digest] = max(l.Size, 0)
		}
		created, err := r.imageCreated(ctx, repo, m.Config.Digest)
		if isRegistryNotFound(err) {
			continue
		}
		if err != nil {
			return 0, newest, false, err
		}
		if created.After(newest) {
			newest = created
		}
	}
	for _, size := range blobs {
		bytes += size
	}
	return bytes, newest, true, nil
}

func isRegistryNotFound(err error) bool {
	var re *registryError
	return errors.As(err, &re) && re.status == http.StatusNotFound
}

// ImageReaper deletes the images of a sandbox that is gone from the registry.
type ImageReaper interface {
	// DeleteImages removes every snapshot image the registry holds for the
	// sandbox whose substrate id is ref. A repository that does not exist is
	// success.
	DeleteImages(ctx context.Context, workspaceID, ref string) error
}

// RegistryReaper deletes a gone sandbox's images through the distribution API:
// each of its `snap-gen<N>` tags, pending ones included, by tag, never by
// digest (a digest delete removes every tag that points at the manifest,
// including one the controller did not write). Zot then sees untagged manifests and its retention
// (`deleteUntagged`) and blob garbage collection reclaim them after their delay.
// Zot's retention keeps a repository's five newest tags forever, so a
// terminated sandbox's images would otherwise stay. It needs a credential with
// the delete action on `<Prefix>/**`, separate from the sizer's read-only one.
// Checked against a local Zot v2.1.22 on 2026-11-10: a tag delete answers 202,
// removes that tag only, and an emptied repository then answers 404.
type RegistryReaper struct {
	RegistryConfig
}

// DeleteImages implements ImageReaper.
func (r *RegistryReaper) DeleteImages(ctx context.Context, workspaceID, ref string) error {
	repo, err := r.repository(workspaceID, ref)
	if err != nil {
		return err
	}
	_, err = r.deleteTags(ctx, repo, func(tag string) bool {
		return snapshotTag.MatchString(strings.TrimPrefix(tag, pendingTagPrefix))
	})
	return err
}

// deleteTags deletes, by tag, every tag of repo that owns accepts, and reports
// how many. A repository the registry does not have is success: nothing to
// delete.
func (r *RegistryReaper) deleteTags(ctx context.Context, repo string, owns func(tag string) bool) (int, error) {
	escaped := escapeRepository(repo)
	tags, err := r.listTags(ctx, escaped, repo)
	if isRegistryNotFound(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	deleted := 0
	for _, tag := range tags {
		if !owns(tag) {
			continue // never delete what the controller did not write
		}
		if err := r.deleteTag(ctx, escaped, tag); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}

// DeleteImportedImage deletes an imported image (w2/m358) once its group is
// deleted (w2/m359), a repository environment build's image (ADR111 D8) or a
// stopped agent turn's retained image (ADR047 D12): the tag the import or the
// commit wrote, an import's image rewritten to run as root (rootImageTag), and
// a build's images re-based onto newer agent images (ADR111 D4). An image
// already gone is not an error.
func (r *RegistryReaper) DeleteImportedImage(ctx context.Context, workspaceID, buildID string) error {
	imported := !agentsession.IsAgentImage(buildID)
	if imported {
		if err := validateBuildID(buildID); err != nil {
			return err
		}
	}
	repo := r.importedRepository(workspaceID, buildID)
	if imported {
		if err := r.deleteTag(ctx, escapeRepository(repo), rootImageTag); err != nil {
			return err
		}
	}
	if agentsession.IsBuildPrincipal(buildID) {
		if _, err := r.deleteTags(ctx, repo, rebasedTagPattern.MatchString); err != nil {
			return err
		}
	}
	return r.deleteTag(ctx, escapeRepository(repo), imageTag)
}

// DeleteSnapshotImage deletes a sandbox snapshot's image (w32/m285): the one
// tag its repository holds. An image already gone is not an error.
func (r *RegistryReaper) DeleteSnapshotImage(ctx context.Context, workspaceID, snapshotID string) error {
	if err := validateSnapshotID(snapshotID); err != nil {
		return err
	}
	return r.deleteTag(ctx, escapeRepository(r.snapshotRepository(workspaceID, snapshotID)), snapshotImageTag)
}

// DeleteCommitTag deletes the tag a snapshot capture's commit pushed into its
// source sandbox's repository, once the snapshot's own copy exists or the
// capture failed. It deletes nothing but a capture's tag.
func (r *RegistryReaper) DeleteCommitTag(ctx context.Context, workspaceID, ref, tag string) error {
	if !publicCommitTag.MatchString(tag) {
		return fmt.Errorf("sandbox storage: %q is not a snapshot capture's tag", tag)
	}
	repo, err := r.repository(workspaceID, ref)
	if err != nil {
		return err
	}
	escaped := escapeRepository(repo)
	return errors.Join(r.deleteTag(ctx, escaped, tag), r.deleteTag(ctx, escaped, pendingTagPrefix+tag))
}

// importedRepository is an imported image's repository path in the registry.
func (r *RegistryConfig) importedRepository(workspaceID, buildID string) string {
	return r.namespacePath(workspaceID) + imagesSegment + buildID
}

// deleteTag deletes one tag of an escaped repository; a tag already gone is
// not an error.
func (r *RegistryReaper) deleteTag(ctx context.Context, escapedRepo, tag string) error {
	_, _, err := r.request(ctx, http.MethodDelete, "/v2/"+escapedRepo+"/manifests/"+url.PathEscape(tag), "")
	if isRegistryNotFound(err) {
		return nil
	}
	return err
}
