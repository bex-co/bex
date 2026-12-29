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
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/registryread"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Imported sandbox images (w2/m358, docs/ADR104-sandbox-render-parity.md
// § Images): Render's sandbox builds. An import resolves the caller's OCI
// reference to a digest while the request waits, so the build Render returns
// always names its digest, then copies the linux/amd64 image into the group's
// repository in the sandbox registry in the background and checks it has the
// tools Render requires (image_check.go). A source with no linux/amd64 image,
// or an image the check refuses, is accepted and its build fails with
// Render's code, as Render's conversion fails it after the 201 (w22/m785). A
// sandbox create that names the build (buildId) or its name (buildName)
// starts from that copy.

// Codes. Render's errorCode vocabulary names some of these refusals; the rest
// are bex's, because Render documents a message only.
const (
	// CodeBuildNotFound is Render's `build_not_found`: no such build in the group.
	CodeBuildNotFound = "build_not_found"
	// CodeImageInUse is Render's `image_in_use`: sandboxes or snapshots still
	// depend on the build a delete names.
	CodeImageInUse = "image_in_use"
	// CodeInvalidBuildStatus is Render's `invalid_status` on the build list.
	CodeInvalidBuildStatus = "invalid_status"
	// CodeSandboxImageInvalid refuses a name or source image Render's create
	// would refuse with a message.
	CodeSandboxImageInvalid = "SANDBOX_IMAGE_INVALID"
	// CodeSandboxImageUnavailable refuses a source the registry cannot serve.
	CodeSandboxImageUnavailable = "SANDBOX_IMAGE_UNAVAILABLE"
	// CodeSandboxBuildLimit is the 429 for a group with its limit of imports
	// pending or running.
	CodeSandboxBuildLimit = "SANDBOX_BUILD_LIMIT"
	// CodeSandboxImportCapacity refuses an import that would take every
	// workspace's imported images together past the platform budget (w5/m383).
	CodeSandboxImportCapacity = "SANDBOX_IMPORT_CAPACITY"
	// CodeBuildNotSucceeded is Render's 409 for a create from a build, or a
	// name, with no succeeded import.
	CodeBuildNotSucceeded = "build_not_succeeded"
	// CodeSandboxImagesUnavailable is the 503 of a deployment with no sandbox
	// registry or store to keep imported images in.
	CodeSandboxImagesUnavailable = "SANDBOX_IMAGES_UNAVAILABLE"
)

const (
	// maxImageDependents is how many dependents an image_in_use names, as Render.
	maxImageDependents = 10
	maxImageName       = 255
	// imageTag is the tag an import writes in its build's repository; registry
	// retention reaps untagged manifests, so the copy needs one.
	imageTag = "image"
	// rootImageTag is the image of a build imported before w3-routine/m765
	// with its USER ignored (ignoreStoredUser).
	rootImageTag = "image-root"
	// importTimeout bounds one copy.
	importTimeout = 30 * time.Minute
	// importHeartbeat is how often a running import says it is alive, and
	// importStaleAfter how long one may stay silent before the sweeper fails it.
	importHeartbeat  = 30 * time.Second
	importStaleAfter = 5 * time.Minute
	importSweepEvery = time.Minute
	// defaultImportsInFlight is how many imports of one group may be pending or
	// running at once, and importLimitRetryAfterSeconds the Retry-After of the
	// 429 past it: Render's 2 and 30 (render.com/docs/sandboxes-limits § Image
	// import limits, read 2026-12-10; w8-routine/438).
	defaultImportsInFlight       = 2
	importLimitRetryAfterSeconds = 30
	// defaultImportStorageBytes is Render's temporary storage per image
	// import, 40 GB: "An image import fails if it requires more temporary
	// storage than this limit. An import might require more temporary storage
	// than the image's size." (render.com/docs/sandboxes-limits § Image import
	// limits, read 2026-12-10; w5/214). An import fails when its image is
	// larger compressed, before anything is copied, or when its layers unpack
	// to more (checkImported).
	defaultImportStorageBytes = 40 * store.BytesPerDecimalGB
	// defaultMaxAgentImageBytes caps an agent build's committed image (10 GB,
	// ADR111 D9), which was the imported-image limit too until w5/214.
	defaultMaxAgentImageBytes = 10 * store.BytesPerDecimalGB
	// imagesSegment is the path under a workspace's snapshot namespace that
	// holds its imported images, one repository per build.
	imagesSegment = "/images/"
	// importWorkers is how many copies one bex-api replica runs at once.
	importWorkers = 2
)

var linuxAMD64 = v1.Platform{OS: "linux", Architecture: "amd64"}

var buildStatuses = []string{store.SandboxBuildPending, store.SandboxBuildRunning, store.SandboxBuildSucceeded, store.SandboxBuildFailed}

// Build is Render's sandbox build, the shape of the pinned OpenAPI schema.
type Build struct {
	ID             string      `json:"id"`
	SandboxGroupID string      `json:"sandboxGroupId"`
	Name           string      `json:"name"`
	Source         BuildSource `json:"source"`
	SourceDigest   string      `json:"sourceDigest"`
	Status         string      `json:"status"`
	FailureReason  *string     `json:"failureReason"`
	// FailureCode is Render's machine-readable failureCode: null unless
	// failed (w3/m367).
	FailureCode *string    `json:"failureCode"`
	CreatedAt   time.Time  `json:"createdAt"`
	FinishedAt  *time.Time `json:"finishedAt"`
}

// BuildSource is the image a build converts, split as Render's contract, CLI
// and SDKs read it: the registry and repository path (`docker.io/library`),
// the image's own name (`python`), and the tag or digest the caller named.
type BuildSource struct {
	Repository string `json:"repository"`
	Image      string `json:"image"`
	Reference  string `json:"reference"`
}

// BuildEnvelope wraps a Build for Render's cursor-paginated list.
type BuildEnvelope struct {
	Build  Build  `json:"build"`
	Cursor string `json:"cursor"`
}

// RegistryCredential pulls a private source image. It is used for one import
// and never stored or logged.
type RegistryCredential struct {
	Username string `json:"username" jsonschema:"the registry username"`
	Password string `json:"password" jsonschema:"the registry password or access token"`
}

// ImportImageRequest is the body of Render's create-sandbox-build.
type ImportImageRequest struct {
	Name               string              `json:"name" jsonschema:"the name spawn_sandbox's buildName finds the image by: 1 to 255 characters, with no leading or trailing space, not starting with sbb-. Several imports can share one"`
	SourceImage        string              `json:"sourceImage" jsonschema:"the OCI image to import, by tag or digest (python:3.13); it must have a linux/amd64 version"`
	RegistryCredential *RegistryCredential `json:"registryCredential,omitempty" jsonschema:"the login of a private registry, used for this import only and never stored; omit it for a public image"`
}

// ImageStore is where builds live; *store.PGStore implements it.
type ImageStore interface {
	CreateSandboxBuild(ctx context.Context, in store.NewSandboxBuild, maxInFlight int) (store.SandboxBuild, bool, error)
	SandboxBuild(ctx context.Context, workspaceID, groupID, id string) (store.SandboxBuild, error)
	SandboxBuilds(ctx context.Context, workspaceID, groupID, name string, statuses []string) ([]store.SandboxBuild, error)
	NewestSucceededSandboxBuild(ctx context.Context, workspaceID, groupID, name string) (store.SandboxBuild, error)
	StartSandboxBuild(ctx context.Context, id string) (bool, error)
	TouchSandboxBuild(ctx context.Context, id string) (bool, error)
	SucceedSandboxBuild(ctx context.Context, id, imageDigest string, sizeBytes int64) (bool, error)
	SetSandboxBuildWorkingDir(ctx context.Context, id, workingDir string) error
	IgnoreSandboxBuildUser(ctx context.Context, id, imageDigest string) (bool, error)
	FailSandboxBuild(ctx context.Context, id, code, reason string) error
	LoseSandboxBuildImage(ctx context.Context, id, imageDigest, code, reason string) error
	DeleteSandboxBuild(ctx context.Context, workspaceID, groupID, id string) (bool, error)
	RestoreSandboxBuild(ctx context.Context, workspaceID, groupID, id string) error
	FailStaleSandboxBuilds(ctx context.Context, staleAfter time.Duration, reason string) ([]store.SandboxBuild, error)
	SandboxBuildIDs(ctx context.Context, workspaceID, groupID string) ([]string, error)
	FailGroupSandboxBuilds(ctx context.Context, workspaceID, groupID, reason string) error
}

// ImageDeleter deletes an imported image, or a sandbox's snapshot images,
// from the registry; *RegistryReaper implements it.
type ImageDeleter interface {
	DeleteImportedImage(ctx context.Context, workspaceID, buildID string) error
	DeleteImages(ctx context.Context, workspaceID, ref string) error
}

// Images imports sandbox images into the sandbox registry. nil on the Service
// answers every image verb 503.
type Images struct {
	Store ImageStore
	// Registry is the sandbox registry and the importer's credential, which may
	// write a workspace's snapshot repositories.
	Registry RegistryConfig
	// ImportStorageBytes is the temporary storage an import may need, its
	// image's compressed size and the bytes its layers unpack to each (0:
	// defaultImportStorageBytes). Tests shrink it.
	ImportStorageBytes int64
	// MaxAgentImageBytes caps an agent build's committed image (0:
	// defaultMaxAgentImageBytes).
	MaxAgentImageBytes int64
	// PlatformBudgetBytes bounds the imported bytes of every workspace
	// together, below the shared registry's volume
	// (BEX_SANDBOX_IMPORT_PLATFORM_BUDGET_GB; 0: none, w5/m383).
	PlatformBudgetBytes int64
	// WorkspaceShareBytes bounds one workspace's imported bytes within that
	// budget (0: a quarter of it), so one workspace cannot hold the whole
	// budget against everyone else.
	WorkspaceShareBytes int64
	// MaxInFlight caps a group's pending and running imports (0:
	// defaultImportsInFlight).
	MaxInFlight int
	// SourceTransport reaches source registries; nil is the SSRF-guarded default
	// (no private, loopback, link-local or metadata destination, no ambient
	// proxy). Tests override it.
	SourceTransport http.RoundTripper
	// Reaper deletes a deleted group's images from the registry (w2/m359);
	// nil leaves them, as a deployment without the reaper credential does.
	Reaper ImageDeleter

	// uploadChunk is the most one request writes to the sandbox registry (0:
	// defaultUploadChunk). Tests shrink it.
	uploadChunk int
	// checkTimeout bounds checkImported inside importTimeout (0:
	// defaultImportCheckTimeout). Tests shrink it.
	checkTimeout time.Duration
	// inspectCaps overrides readFiles's entry/metadata/stream caps (zero
	// fields fall back to their defaults). Tests shrink them.
	inspectCaps inspectLimits

	workersOnce sync.Once
	workers     chan struct{}
	tenants     workspaceSlots
}

// slots bounds the copies one replica runs at once.
func (im *Images) slots() chan struct{} {
	im.workersOnce.Do(func() { im.workers = make(chan struct{}, importWorkers) })
	return im.workers
}

// workspaceSlots gives each workspace one import slot per replica (w5/m383).
// An import takes its workspace's slot before a shared one, so a workspace
// with a slow source queues behind itself and never holds more than one of
// the replica's shared slots; other workspaces keep the rest.
type workspaceSlots struct {
	mu sync.Mutex
	m  map[string]*workspaceSlot
}

type workspaceSlot struct {
	held  chan struct{}
	users int // imports holding or waiting for it; the entry goes at zero
}

// acquire waits for workspace's slot until ctx is done, and returns its
// release.
func (w *workspaceSlots) acquire(ctx context.Context, workspace string) (func(), bool) {
	w.mu.Lock()
	if w.m == nil {
		w.m = map[string]*workspaceSlot{}
	}
	slot := w.m[workspace]
	if slot == nil {
		slot = &workspaceSlot{held: make(chan struct{}, 1)}
		w.m[workspace] = slot
	}
	slot.users++
	w.mu.Unlock()
	leave := func() {
		w.mu.Lock()
		if slot.users--; slot.users == 0 {
			delete(w.m, workspace)
		}
		w.mu.Unlock()
	}
	select {
	case slot.held <- struct{}{}:
		return func() { <-slot.held; leave() }, true
	case <-ctx.Done():
		leave()
		return nil, false
	}
}

func (im *Images) importStorage() int64 {
	return cmp.Or(im.ImportStorageBytes, defaultImportStorageBytes)
}

func (im *Images) maxAgentImageBytes() int64 {
	return cmp.Or(im.MaxAgentImageBytes, defaultMaxAgentImageBytes)
}

func (im *Images) workspaceShare() int64 {
	if im.WorkspaceShareBytes > 0 {
		return im.WorkspaceShareBytes
	}
	return im.PlatformBudgetBytes / 4
}

func (im *Images) maxInFlight() int {
	if im.MaxInFlight > 0 {
		return im.MaxInFlight
	}
	return defaultImportsInFlight
}

func (im *Images) sourceTransport() http.RoundTripper {
	if im.SourceTransport != nil {
		return im.SourceTransport
	}
	return registryread.GuardedTransport
}

// sameRegistryHost reports whether a source registry is the sandbox
// registry: the same host, ignoring case, on the same port or with either
// port left implicit.
func sameRegistryHost(source, sink string) bool {
	split := func(h string) (host, port string) {
		if hp, p, err := net.SplitHostPort(h); err == nil {
			h, port = hp, p
		}
		return strings.ToLower(strings.TrimSuffix(h, ".")), port
	}
	sourceHost, sourcePort := split(source)
	sinkHost, sinkPort := split(sink)
	return sourceHost == sinkHost && (sourcePort == sinkPort || sourcePort == "" || sinkPort == "")
}

// foreignBlob names the first blob of img the sandbox registry would not hold
// on its own (w5/m383): one with download URLs, which containerd on the
// sandbox node tries first, over the host network; or a non-distributable
// layer, which the write leaves out of the registry while the manifest still
// names it. "" when there is none.
func foreignBlob(img v1.Image) (string, error) {
	manifest, err := img.Manifest()
	if err != nil {
		return "", err
	}
	if len(manifest.Config.URLs) > 0 {
		return manifest.Config.Digest.String(), nil
	}
	for _, l := range manifest.Layers {
		if len(l.URLs) > 0 || !l.MediaType.IsDistributable() {
			return l.Digest.String(), nil
		}
	}
	return "", nil
}

// registryHost is the sandbox registry's host and whether it speaks plain HTTP.
func (im *Images) registryHost() (string, bool, error) {
	u, err := url.Parse(im.Registry.BaseURL)
	if err != nil || u.Host == "" {
		return "", false, fmt.Errorf("sandbox registry URL %q has no host", im.Registry.BaseURL)
	}
	return u.Host, u.Scheme == "http", nil
}

// imageRepository is a build's repository in the sandbox registry, inside the
// workspace's snapshot namespace so its pods pull it with the namespace's own
// read-only credential.
func (im *Images) imageRepository(workspace, buildID string) (name.Repository, error) {
	return im.repository(im.Registry.importedRepository(workspace, buildID))
}

// repository is a repository path's name in the sandbox registry.
func (im *Images) repository(path string) (name.Repository, error) {
	host, insecure, err := im.registryHost()
	if err != nil {
		return name.Repository{}, err
	}
	var opts []name.Option
	if insecure {
		opts = append(opts, name.Insecure)
	}
	return name.NewRepository(host+"/"+path, opts...)
}

// requireImages is the 503 of a deployment that cannot keep imported images.
func (s *Service) requireImages() error {
	if s.Images == nil || s.Groups == nil {
		return core.NewUnavailableError(CodeSandboxImagesUnavailable,
			"sandbox images are not available on this deployment: they need the control-plane store and the sandbox registry", nil)
	}
	return nil
}

func validateImageName(n string) error {
	if !labelOK(n, maxImageName) {
		return core.NewBadRequestError(CodeSandboxImageInvalid,
			fmt.Sprintf("name must be 1 to %d characters, with no leading or trailing space and no control characters", maxImageName),
			map[string]any{"field": "name", "maxLength": maxImageName})
	}
	// Render's 2026-11-16 create: a name "can't start with `sbb-`, the prefix
	// reserved for build IDs" (w8/m442), so a name never reads as a build's id.
	// Render names no code for it, only a message.
	if prefix := ids.SandboxBuild.Prefix() + "-"; strings.HasPrefix(n, prefix) {
		return core.NewBadRequestError(CodeSandboxImageInvalid,
			fmt.Sprintf("name can't start with %q, the prefix reserved for build IDs", prefix),
			map[string]any{"field": "name", "reservedPrefix": prefix})
	}
	return nil
}

// validateBuildID refuses an id without an `sbb-` id's shape or whose xid
// does not decode, as Render decodes it (w6/410).
func validateBuildID(id string) error {
	if ids.Is(ids.SandboxBuild, id) {
		return nil
	}
	return core.NewBadRequestError(CodeSandboxImageInvalid,
		fmt.Sprintf("invalid build ID; they look like %s-…", ids.SandboxBuild.Prefix()),
		map[string]any{"field": "buildId"})
}

func buildNotFound(id string) error {
	return core.NewNotFoundError(CodeBuildNotFound, "sandbox image not found in this sandbox group", idParams(ids.SandboxBuild, id))
}

func buildView(b store.SandboxBuild) Build {
	return Build{
		ID: b.ID, SandboxGroupID: b.SandboxGroupID, Name: b.Name,
		Source:       buildSource(b.SourceRepository, b.SourceImage, b.SourceReference),
		SourceDigest: b.SourceDigest, Status: b.Status, FailureReason: b.FailureReason, FailureCode: failureCode(b),
		CreatedAt: b.CreatedAt, FinishedAt: b.FinishedAt,
	}
}

// buildSource is a stored source in Render's split (w8-routine/482). The store
// keeps the registry and the image's whole path in it (`docker.io`,
// `library/python`); everything before the path's last element joins the
// registry as the repository, and that element is the image. Splitting on read
// gives builds imported before the split the same answer, and a path of one
// element keeps the registry alone (`registry.example.com`, `agent`).
func buildSource(registry, path, reference string) BuildSource {
	if i := strings.LastIndex(path, "/"); i >= 0 {
		registry, path = registry+"/"+path[:i], path[i+1:]
	}
	return BuildSource{Repository: registry, Image: path, Reference: reference}
}

// failureCode is a failed build's recorded code, or internal_error for one
// that failed before codes were recorded; null for any other status.
func failureCode(b store.SandboxBuild) *string {
	if b.Status != store.SandboxBuildFailed {
		return nil
	}
	if b.FailureCode != nil {
		return b.FailureCode
	}
	code := buildFailedInternal
	return &code
}

// imageGroup scopes a group verb, authorizes rel there and loads the group.
func (s *Service) imageGroup(ctx context.Context, groupID, rel string) (context.Context, store.SandboxGroup, error) {
	return s.imageGroupAs(ctx, groupID, rel, core.CurrentVerb(ctx))
}

// imageGroupAs is imageGroup with the audit verb named by the caller, for a
// list adapter that authorizes before judging its arguments: the verb the
// ListImages call recorded (sandbox.ListImages), not the closure's frame.
func (s *Service) imageGroupAs(ctx context.Context, groupID, rel, verb string) (context.Context, store.SandboxGroup, error) {
	ctx, err := s.scopeGroup(ctx, groupID)
	if err != nil {
		return ctx, store.SandboxGroup{}, err
	}
	err = s.AuthorizeAs(ctx, verb, rel)
	if err != nil {
		return ctx, store.SandboxGroup{}, err
	}
	if err := s.requireImages(); err != nil {
		return ctx, store.SandboxGroup{}, err
	}
	g, err := s.storedGroup(ctx, groupID)
	return ctx, g, err
}

// imageBytes is an image's compressed size from its manifest, refusing the
// negative or overflowing sizes a hostile manifest could carry.
func imageBytes(img v1.Image) (int64, error) {
	raw, err := img.RawManifest()
	if err != nil {
		return 0, err
	}
	m, err := parseManifest(raw)
	if err != nil {
		return 0, err
	}
	return m.bytes()
}

// resolvedSource is a source reference resolved to the digest an import
// copies, pinned so a tag that moves during the copy does not change it.
type resolvedSource struct {
	source     BuildSource // as the store keeps it: the registry and the image's whole path (buildSource)
	ref        name.Digest // repository@digest (an index's digest, when it is one)
	image      v1.Hash     // the linux/amd64 image checked here, which the copy must write
	size       int64       // the linux/amd64 image's compressed size, as its manifest declares
	workingDir *string     // OCI Config.WorkingDir parsed here; nil when failed before config parse
	// failed is how a source Render accepts and then fails to convert
	// settles, right after its 201 and with nothing copied: no linux/amd64
	// image (unsupported_platform), a config that is not an image's
	// (invalid_image), or more than an import's temporary storage
	// (internal_error, w5/214). The build carries Render's code, as an SDK's
	// waitUntilReady reads it (w22/m785).
	failed *buildFailure
}

// parseSource is resolveSource's half that the reference alone decides, so an
// import judges it before its billing gates and contacts no registry for it
// (w22/160).
func (im *Images) parseSource(ref string) (name.Reference, error) {
	parsed, err := name.ParseReference(strings.TrimSpace(ref))
	if err != nil {
		// The parser's error quotes its input, which may be a secret pasted
		// into the wrong field; the refusal states the rule instead (ADR006,
		// w22/m1214).
		return nil, core.NewBadRequestError(CodeSandboxImageInvalid,
			"sourceImage is not an image reference; name one as REGISTRY/REPOSITORY[:TAG|@DIGEST], such as docker.io/library/python:3.12",
			map[string]any{"field": "sourceImage"})
	}
	// Never the sandbox registry itself (w5/m383): for a source on the sink's
	// host the write mounts blobs across repositories with the importer's
	// credential. The in-cluster registry is also behind the source dial
	// guard; this names the refusal wherever the registry is reachable.
	// (Zot's dedupe linking a mounted digest across repositories is closed
	// by uploadOnly, w5/192.)
	if sink, _, err := im.registryHost(); err == nil && sameRegistryHost(parsed.Context().RegistryStr(), sink) {
		return nil, core.NewBadRequestError(CodeSandboxImageInvalid,
			"sourceImage is in the sandbox registry itself; import it from the registry it was published to",
			map[string]any{"field": "sourceImage"})
	}
	return parsed, nil
}

// resolveSource resolves ref to its digest and checks the image it names can
// be copied, with every blob bex would hold. A source with no linux/amd64
// image, whose config is not an image's, or larger compressed than an
// import's temporary storage resolves too, to a build that fails with
// Render's code (resolvedSource.failed).
func (im *Images) resolveSource(ctx context.Context, ref string, cred *RegistryCredential) (resolvedSource, error) {
	parsed, err := im.parseSource(ref)
	if err != nil {
		return resolvedSource{}, err
	}
	// A refusal names sourceImage and what failed by kind, never the
	// reference or the registry client's text, which quotes its URL: the
	// reference may be a secret pasted into the wrong field (ADR006,
	// w22/m1215). The whole error is logged.
	unavailable := func(err error) error {
		log.Printf("sandbox images: the registry could not serve a sourceImage: %v", err)
		return core.NewBadRequestError(CodeSandboxImageUnavailable,
			"the registry could not serve sourceImage: "+registryread.FailureText(err), map[string]any{"field": "sourceImage"})
	}
	unreadable := func(what string, err error) error {
		log.Printf("sandbox images: sourceImage %s: %v", what, err)
		return core.NewBadRequestError(CodeSandboxImageInvalid, "sourceImage "+what, map[string]any{"field": "sourceImage"})
	}
	opts := im.sourceOptions(ctx, cred)
	desc, err := remote.Get(parsed, opts...)
	if err != nil {
		return resolvedSource{}, unavailable(err)
	}
	registry := parsed.Context().RegistryStr()
	if registry == name.DefaultRegistry {
		registry = "docker.io" // the name people write; the API host is index.docker.io
	}
	src := resolvedSource{
		source: BuildSource{Repository: registry, Image: parsed.Context().RepositoryStr(), Reference: parsed.Identifier()},
		ref:    parsed.Context().Digest(desc.Digest.String()),
	}
	failed := func(code, reason string) (resolvedSource, error) {
		src.failed = &buildFailure{code: code, reason: reason}
		return src, nil
	}
	img, err := desc.Image() // an index picks its linux/amd64 child (WithPlatform)
	if err != nil {
		if platforms, ok := indexWithoutLinuxAMD64(desc); ok {
			return failed(buildFailedPlatform, unsupportedPlatform(platforms))
		}
		return resolvedSource{}, unreadable("could not be read as an image", err)
	}
	manifest, err := img.Manifest()
	if err != nil {
		return resolvedSource{}, unreadable("has an unreadable manifest", err)
	}
	if err := registryread.CheckManifestConfigSize(manifest); err != nil {
		return resolvedSource{}, core.NewBadRequestError(CodeSandboxImageInvalid,
			"sourceImage: "+err.Error(), map[string]any{"field": "sourceImage"})
	}
	if mt := manifest.Config.MediaType; mt != "" && mt != types.OCIConfigJSON && mt != types.DockerConfigJSON {
		return failed(buildFailedInvalid, fmt.Sprintf("source image is not a container image: its config is %s, not an image config", mt))
	}
	raw, err := img.RawConfigFile()
	if err != nil {
		return resolvedSource{}, unavailable(err)
	}
	cfg, err := v1.ParseConfigFile(bytes.NewReader(raw))
	if err != nil {
		return failed(buildFailedInvalid, fmt.Sprintf("source image config is not an image config: %v", err))
	}
	wd := cfg.Config.WorkingDir
	src.workingDir = &wd
	if cfg.OS != linuxAMD64.OS || cfg.Architecture != linuxAMD64.Architecture {
		return failed(buildFailedPlatform, unsupportedPlatform(platformName(v1.Platform{OS: cfg.OS, Architecture: cfg.Architecture, Variant: cfg.Variant})))
	}
	size, err := imageBytes(img)
	if err != nil {
		return resolvedSource{}, unreadable("has an unreadable manifest", err)
	}
	blob, err := foreignBlob(img)
	if err != nil {
		return resolvedSource{}, unreadable("has an unreadable manifest", err)
	}
	if blob != "" {
		// The blob's digest is the registry's, not the caller's.
		return resolvedSource{}, core.NewBadRequestError(CodeSandboxImageInvalid,
			fmt.Sprintf("sourceImage has a blob bex would not hold (%s carries download URLs or is non-distributable); sandbox images must hold every layer", blob),
			map[string]any{"field": "sourceImage", "layer": blob})
	}
	checked, err := img.Digest()
	if err != nil {
		return resolvedSource{}, unavailable(err)
	}
	if limit := im.importStorage(); size > limit {
		// An import needs at least its image's size (Render's words).
		return failed(buildFailedInternal, importStorageExceeded(limit, fmt.Sprintf("the image is %s compressed", formatGB(size))))
	}
	src.image, src.size = checked, size
	return src, nil
}

// importStorageExceeded is the failureReason of an import that needs more
// than limit of temporary storage, Render's 40 GB, for the reason why. Render
// documents no failureCode for it, so the build carries internal_error, its
// SDK enum's catch-all; Render's own code is unverified (w5/214).
func importStorageExceeded(limit int64, why string) string {
	return fmt.Sprintf("image import requires more than the %s of temporary storage an image import may use: %s", formatGB(limit), why)
}

// unsupportedPlatform is the failureReason of a source of another platform,
// in the words of Render's own, which its dashboard (and bex's,
// imageFailureKey) rewords from the text: "source image is linux/arm64; only
// linux/amd64 is supported" (Render's dashboard bundle, recorded by w1/m658).
func unsupportedPlatform(platforms string) string {
	return fmt.Sprintf("source image is %s; only linux/amd64 is supported", platforms)
}

// indexWithoutLinuxAMD64 reports an index none of whose children is a
// linux/amd64 image, with the platforms it does name, comma-separated with no
// space so the text reads as one platform field; false for an image, or
// an index whose linux/amd64 child failed to load for another reason. A child
// with no platform counts as linux/amd64, as the pick in desc.Image does, and
// attestations (unknown/unknown) are left out of the list.
func indexWithoutLinuxAMD64(desc *remote.Descriptor) (string, bool) {
	if !desc.MediaType.IsIndex() {
		return "", false
	}
	idx, err := desc.ImageIndex()
	if err != nil {
		return "", false
	}
	manifest, err := idx.IndexManifest()
	if err != nil {
		return "", false
	}
	var platforms []string
	for _, child := range manifest.Manifests {
		if child.Platform == nil || child.Platform.Satisfies(linuxAMD64) {
			return "", false
		}
		if p := platformName(*child.Platform); p != "unknown/unknown" && !slices.Contains(platforms, p) {
			platforms = append(platforms, p)
		}
	}
	if len(platforms) == 0 {
		return "unknown/unknown", true
	}
	return strings.Join(platforms, ","), true
}

// platformName is a platform as people write it: os/architecture[/variant].
func platformName(p v1.Platform) string {
	name := cmp.Or(p.OS, "unknown") + "/" + cmp.Or(p.Architecture, "unknown")
	if p.Variant != "" {
		name += "/" + p.Variant
	}
	return name
}

func (im *Images) sourceOptions(ctx context.Context, cred *RegistryCredential) []remote.Option {
	auth := authn.Anonymous
	if cred != nil && (cred.Username != "" || cred.Password != "") {
		auth = authn.FromConfig(authn.AuthConfig{Username: cred.Username, Password: cred.Password})
	}
	return []remote.Option{
		remote.WithContext(ctx), remote.WithAuth(auth), remote.WithPlatform(linuxAMD64),
		remote.WithTransport(registryread.CapManifests{Next: im.sourceTransport()}),
	}
}

// ImportImage starts importing an image into a group and returns its build. A
// name and digest the group already has, or is importing, returns that build.
// It takes the export class (ADR012 §7): Render's keys import images and its
// OAuth apps have no sandbox tool, so an app a person connected imports none.
func (s *Service) ImportImage(ctx context.Context, groupID string, req ImportImageRequest) (Build, error) {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return Build{}, err
	}
	ctx, group, err := s.imageGroup(ctx, groupID, core.RelCanCreate)
	if err != nil {
		return Build{}, err
	}
	if err := validateImageName(req.Name); err != nil {
		return Build{}, err
	}
	if strings.TrimSpace(req.SourceImage) == "" {
		return Build{}, core.NewBadRequestError(CodeSandboxImageInvalid, "sourceImage is required", map[string]any{"field": "sourceImage"})
	}
	if _, err := s.Images.parseSource(req.SourceImage); err != nil {
		return Build{}, err
	}
	// An import stores its image in the platform registry, so it takes the
	// billing gates a sandbox create takes (round 24, S-3).
	if err := s.RequireBillingFor(ctx, group.WorkspaceID, true); err != nil {
		return Build{}, err
	}
	src, err := s.Images.resolveSource(ctx, req.SourceImage, req.RegistryCredential)
	if err != nil {
		return Build{}, err
	}
	// The store counts imports still copying at their declared size and checks
	// this one's against the cap under a workspace-wide lock (round 24, S-3).
	in := store.NewSandboxBuild{
		WorkspaceID: group.WorkspaceID, SandboxGroupID: group.ID, Name: req.Name,
		SourceRepository: src.source.Repository, SourceImage: src.source.Image, SourceReference: src.source.Reference,
		SourceDigest: src.ref.DigestStr(), SizeBytes: src.size, MaxStorageBytes: s.MaxStorageBytes,
		PlatformBudgetBytes: s.Images.PlatformBudgetBytes, WorkspaceShareBytes: s.Images.workspaceShare(),
		WorkingDir: src.workingDir,
	}
	b, created, err := s.Images.Store.CreateSandboxBuild(ctx, in, s.Images.maxInFlight())
	if err == nil && !created {
		// The build the group has is no answer once its image is lost: it is
		// failed, and the import makes a new one, as it does for any other
		// failed build (w3-routine/313).
		if lost := s.Images.lostImage(ctx, b); lost != nil {
			if err = s.Images.failLost(ctx, b, lost); err == nil {
				b, created, err = s.Images.Store.CreateSandboxBuild(ctx, in, s.Images.maxInFlight())
			}
		}
	}
	var limit *store.SandboxStorageLimitError
	switch {
	case errors.As(err, &limit):
		return Build{}, s.storageLimitError(limit.UsedBytes, src.size, "import")
	case errors.Is(err, store.ErrSandboxImportBudget):
		// Counted: a registry near its platform budget is what operators most
		// need to see. The platform's used bytes cover other tenants, so the
		// refusal names only this image's size.
		s.Metrics.observeRefusal("platform", "import")
		return Build{}, core.NewTooManyRequestsError(CodeSandboxImportCapacity,
			"the sandbox registry has no room for this image right now; try again later, or delete images you no longer need",
			map[string]any{"sizeBytes": src.size})
	case errors.Is(err, store.ErrSandboxImportShare):
		s.Metrics.observeRefusal("platform", "import")
		share := s.Images.workspaceShare()
		return Build{}, core.NewTooManyRequestsError(CodeSandboxImportCapacity,
			fmt.Sprintf("this workspace's imported images already hold its %s share of the sandbox registry; delete images you no longer need, then import again", formatGB(share)),
			map[string]any{"sizeBytes": src.size, "limitBytes": share})
	case errors.Is(err, store.ErrSandboxBuildLimit):
		return Build{}, core.NewTooManyRequestsError(CodeSandboxBuildLimit,
			fmt.Sprintf("this sandbox group already has %d images importing, its limit; wait for one to finish, then import again", s.Images.maxInFlight()),
			map[string]any{"limit": s.Images.maxInFlight(), "retryAfterSeconds": importLimitRetryAfterSeconds})
	case errors.Is(err, store.ErrNotFound):
		return Build{}, core.SandboxGroupNotFound(groupID)
	case err != nil:
		return Build{}, store.MapError(err)
	}
	if created {
		// The request's context ends with the response, so the copy fetches the
		// pinned digest again on its own; the credential travels in memory only.
		go s.Images.run(b, src, req.RegistryCredential)
	}
	return buildView(b), nil
}

// GetImage returns one build of a group.
func (s *Service) GetImage(ctx context.Context, groupID, buildID string) (Build, error) {
	ctx, group, err := s.imageGroup(ctx, groupID, core.RelCanView)
	if err != nil {
		return Build{}, err
	}
	if err := validateBuildID(buildID); err != nil {
		return Build{}, err
	}
	b, err := s.Images.Store.SandboxBuild(ctx, group.WorkspaceID, group.ID, buildID)
	if errors.Is(err, store.ErrNotFound) {
		return Build{}, buildNotFound(buildID)
	}
	if err != nil {
		return Build{}, store.MapError(err)
	}
	return buildView(b), nil
}

// DeleteImage deletes one build of a group, as Render's delete-sandbox-build
// (w3/m367): it leaves lists and reads, a create can no longer start from it
// by id or name, its registry image goes, and a repeated delete succeeds.
// What descends from it keeps it: 409 image_in_use, naming up to ten
// sandboxes still running or suspended and snapshots that have neither expired
// nor failed, as Render's (w22/025).
func (s *Service) DeleteImage(ctx context.Context, groupID, buildID string) error {
	ctx, group, err := s.imageGroup(ctx, groupID, core.RelCanCreate)
	if err != nil {
		return err
	}
	if err := validateBuildID(buildID); err != nil {
		return err
	}
	// Mark first, so no create can start from the build while its dependents
	// are read, and undo the mark if one is found.
	deleted, err := s.Images.Store.DeleteSandboxBuild(ctx, group.WorkspaceID, group.ID, buildID)
	if errors.Is(err, store.ErrNotFound) {
		return buildNotFound(buildID)
	}
	if err != nil {
		return store.MapError(err)
	}
	if !deleted {
		return nil // already deleted: Render answers 204 again
	}
	dependents, err := s.buildDependents(ctx, group.WorkspaceID, buildID)
	if err == nil && dependents.count() > 0 {
		err = imageInUse(buildID, dependents)
	}
	if err != nil {
		if rerr := s.Images.Store.RestoreSandboxBuild(ctx, group.WorkspaceID, group.ID, buildID); rerr != nil {
			return errors.Join(err, store.MapError(rerr))
		}
		return err
	}
	// A failure here is retried by the group's or workspace's delete, which
	// still lists the deleted build's image (SandboxBuildIDs).
	if err := s.Images.deleteImported(ctx, group.WorkspaceID, []string{buildID}); err != nil {
		log.Printf("sandbox images: delete the image of %s: %v", buildID, err)
	}
	return nil
}

// imageDependents are what keeps a build from being deleted, as many as an
// image_in_use names: the sandboxes the caller may see, a count of other
// members' sandboxes, and snapshots, which every member of the group sees.
type imageDependents struct {
	sandboxes []string
	hidden    int
	snapshots []string
}

func (d imageDependents) count() int { return len(d.sandboxes) + d.hidden + len(d.snapshots) }

// imageInUse is Render's 409 image_in_use, naming the dependents the caller
// may see and counting the rest, as a list would hide them.
func imageInUse(buildID string, d imageDependents) error {
	sandboxes := strings.Join(d.sandboxes, ", ")
	switch {
	case d.hidden == 0:
	case sandboxes == "":
		sandboxes = fmt.Sprintf("%d of other members", d.hidden)
	default:
		sandboxes += fmt.Sprintf(" and %d of other members", d.hidden)
	}
	snapshots := strings.Join(d.snapshots, ", ")
	var message string
	switch {
	case snapshots == "":
		message = fmt.Sprintf("sandboxes that have not terminated still depend on this build: %s; terminate them before deleting it", sandboxes)
	case sandboxes == "":
		message = fmt.Sprintf("snapshots that have not expired still depend on this build: %s; delete them, or wait for them to expire, before deleting it", snapshots)
	default:
		message = fmt.Sprintf("sandboxes that have not terminated and snapshots that have not expired still depend on this build: sandboxes %s; snapshots %s; "+
			"terminate the sandboxes and delete the snapshots, or wait for them to expire, before deleting it", sandboxes, snapshots)
	}
	return core.NewConflictError(CodeImageInUse, message,
		map[string]any{"id": buildID, "dependents": append(slices.Clone(d.sandboxes), d.snapshots...)})
}

// buildDependents are up to maxImageDependents of what descends from the
// build, as Render's image_in_use names them (w22/025): the workspace's
// sandboxes, every member's, that started from it, or from a snapshot that
// descends from it, and have not terminated or errored, suspended ones
// included; then its snapshots that have neither expired nor failed, a
// snapshot of a sandbox restored from an earlier one included. OpenSandbox's
// own list is the authority on sandboxes, not the best-effort records, so a
// missed record write cannot let a delete pull the image from under a live
// sandbox.
func (s *Service) buildDependents(ctx context.Context, ws, buildID string) (imageDependents, error) {
	var d imageDependents
	var held []string
	origins := map[string]bool{buildID: true} // what a dependent sandbox's image shows
	if s.Snapshots != nil {
		snaps, err := s.Snapshots.Store.SandboxBuildSnapshots(ctx, ws, buildID, s.Now())
		if err != nil {
			return d, store.MapError(err)
		}
		for _, sn := range snaps {
			origins[sn.ID] = true
			if sn.Holds {
				held = append(held, sn.ID)
			}
		}
	}
	visible := s.ownerCheck(ctx, ws)
	addSandbox := func(id, owner string) error {
		ok, err := visible(owner)
		if err != nil {
			return err
		}
		if ok {
			d.sandboxes = append(d.sandboxes, id)
		} else {
			d.hidden++
		}
		return nil
	}
	seen := map[string]bool{}
	if s.enabled() {
		key, err := s.workspaceKey(ctx)
		if err != nil {
			return d, err
		}
		raw, err := s.Client.List(ctx, key)
		if err != nil {
			return d, err
		}
		// Pre-fix sandboxes suspended and resumed before metadataSourceImage /
		// metadataSourceBuild existed have raw.Image.URI overwritten to
		// `snap-gen<N>`; batch-read their create-time image from sandbox_records.
		var needRecordIDs []string
		if s.Records != nil {
			for _, r := range raw {
				if !validOwnedSandbox(r, ws) || endedLive(r) {
					continue
				}
				if metadataSourceBuildID(r) == "" && needsRecordedOriginImage(r) {
					needRecordIDs = append(needRecordIDs, canonicalID(r))
				}
			}
		}
		var recImages map[string]string
		if len(needRecordIDs) > 0 {
			recImages, err = s.recordedImages(ctx, ws, needRecordIDs)
			if err != nil {
				return d, store.MapError(err)
			}
		}
		for _, r := range raw {
			if d.count() == maxImageDependents {
				break
			}
			if !validOwnedSandbox(r, ws) {
				continue
			}
			id := canonicalID(r)
			seen[id] = true
			if endedLive(r) {
				continue
			}
			depends := metadataSourceBuildID(r) == buildID || origins[displayImageFor(r)]
			if !depends && len(recImages) > 0 {
				depends = origins[displayImage(recImages[id])]
			}
			if !depends {
				continue
			}
			if err := addSandbox(id, r.Metadata[metadataOwner]); err != nil {
				return d, err
			}
		}
	}
	// Include in-flight async creates (w22/m791) that OpenSandbox does not list
	// yet so delete-sandbox-build cannot remove the registry image mid-pull.
	if d.count() < maxImageDependents && s.Records != nil {
		creating, err := s.Records.CreatingSandboxes(ctx, ws)
		if err != nil {
			return d, store.MapError(err)
		}
		for _, r := range creating {
			if d.count() == maxImageDependents {
				break
			}
			if r.TerminatedAt != nil || seen[r.SandboxID] {
				continue
			}
			box, err := s.recordView(r)
			if err != nil {
				return d, err
			}
			if !origins[box.Image] {
				continue
			}
			if err := addSandbox(r.SandboxID, r.Owner); err != nil {
				return d, err
			}
		}
	}
	d.snapshots = held[:min(len(held), maxImageDependents-d.count())]
	return d, nil
}

// ListImages lists a group's builds newest first, filtered by name and status,
// one page after the cursor, and the cursor of the next page (empty on the
// last).
func (s *Service) ListImages(ctx context.Context, groupID, imageName string, statuses []string, after string, limit int) ([]Build, string, error) {
	ctx, group, err := s.imageGroup(ctx, groupID, core.RelCanView)
	if err != nil {
		return nil, "", err
	}
	return s.listImagesFetched(ctx, group, imageName, statuses, after, limit)
}

// listImagesFetched is ListImages past its group resolution: the GraphQL and
// MCP adapters resolve the group first (naming the sandbox.ListImages verb)
// so a denied caller reads the refusal, never the limit's 400.
func (s *Service) listImagesFetched(ctx context.Context, group store.SandboxGroup, imageName string, statuses []string, after string, limit int) ([]Build, string, error) {
	if err := checkListCursor(after, ids.SandboxBuild); err != nil {
		return nil, "", err
	}
	if err := CheckBuildStatuses(statuses); err != nil {
		return nil, "", err
	}
	rows, err := s.Images.Store.SandboxBuilds(ctx, group.WorkspaceID, group.ID, imageName, statuses)
	if err != nil {
		return nil, "", store.MapError(err)
	}
	out := make([]Build, 0, len(rows))
	for _, b := range rows {
		out = append(out, buildView(b))
	}
	page, next := core.PageNext(out, after, core.PageLimitOrDefault(limit), func(b Build) string { return b.ID })
	return page, next, nil
}

// validateCreateImage is the pure part of a create's image selection: the
// deployment can keep images at all, the create names its image by buildId
// or by buildName but not both, and a named buildId is well-formed. Create
// judges it with its other pure validation, before the payment and billing
// gates; the lookup in createImage (resolving the group, reading the build)
// runs only after those gates pass, so a refused create answers the gate
// refusal and ensures no default group on its way there.
func (s *Service) validateCreateImage(buildID, buildName string) error {
	if buildID == "" && buildName == "" {
		return nil
	}
	if err := s.requireImages(); err != nil {
		return err
	}
	if buildID != "" && buildName != "" {
		return core.NewBadRequestError(CodeSandboxImageInvalid, "name an image by buildId or by buildName, not both",
			map[string]any{"fields": []string{"buildId", "buildName"}})
	}
	if buildID != "" {
		return validateBuildID(buildID)
	}
	return nil
}

// createImage resolves a create's buildId or buildName, in the group the
// sandbox is created in, to the stored image the sandbox starts from and the
// image config's saved WorkingDir (nil for pre-migration builds). A name is
// the group's newest succeeded build of it, as on Render.
func (s *Service) createImage(ctx context.Context, workspace, groupID, buildID, buildName string) (string, *string, error) {
	if buildID == "" && buildName == "" {
		return "", nil, nil
	}
	if err := s.validateCreateImage(buildID, buildName); err != nil {
		return "", nil, err
	}
	// The lookup resolves the group read-only: ensuring the default group
	// here created it on the way to refusing an unknown build, and a
	// workspace with no default group yet holds no build to name.
	group, found, err := s.lookupGroup(ctx, workspace, groupID)
	if err != nil {
		return "", nil, err
	}
	if !found {
		if buildID != "" {
			return "", nil, buildNotFound(buildID)
		}
		return "", nil, core.NewNotFoundError(CodeBuildNotFound,
			"the default sandbox group has no image with that buildName",
			map[string]any{"field": "buildName"})
	}
	for {
		b, err := s.succeededBuild(ctx, workspace, group.ID, buildID, buildName)
		if err != nil {
			return "", nil, err
		}
		ref, workingDir, err := s.Images.startImage(ctx, b)
		if !errors.Is(err, errImageUnknown) {
			return ref, workingDir, err
		}
		// The registry answered that it does not hold the build's image, so no
		// create from it can succeed. The build is failed and the selection
		// made again: an id now names a failed build, and a name its newest
		// build that still succeeded, as on Render.
		if err := s.Images.failLost(ctx, b, err); err != nil {
			return "", nil, store.MapError(err)
		}
	}
}

// succeededBuild is the build a create's buildId or buildName names in the
// group, once it has succeeded: Render's 404 or 409 otherwise.
func (s *Service) succeededBuild(ctx context.Context, workspace, groupID, buildID, buildName string) (store.SandboxBuild, error) {
	var b store.SandboxBuild
	var err error
	if buildID != "" {
		b, err = s.Images.Store.SandboxBuild(ctx, workspace, groupID, buildID)
		if errors.Is(err, store.ErrNotFound) {
			return b, buildNotFound(buildID)
		}
	} else {
		b, err = s.Images.Store.NewestSucceededSandboxBuild(ctx, workspace, groupID, buildName)
		if errors.Is(err, store.ErrNotFound) {
			return b, s.noSucceededBuild(ctx, workspace, groupID, buildName)
		}
	}
	if err != nil {
		return b, store.MapError(err)
	}
	if b.Status != store.SandboxBuildSucceeded || b.ImageDigest == nil {
		message := fmt.Sprintf("image %s is %s; a sandbox can start from it once it has succeeded", b.ID, b.Status)
		if b.Status == store.SandboxBuildFailed {
			message = fmt.Sprintf("image %s has failed%s", b.ID, failedBecause(b))
		}
		return b, core.NewConflictError(CodeBuildNotSucceeded, message, map[string]any{"buildId": b.ID, "status": b.Status})
	}
	return b, nil
}

// failedBecause is a failed build's reason as the end of a refusal, empty for
// a build that has none.
func failedBecause(b store.SandboxBuild) string {
	if b.Status != store.SandboxBuildFailed || b.FailureReason == nil {
		return ""
	}
	return ": " + *b.FailureReason
}

// startImage is the stored image a sandbox from b starts from, with its saved
// WorkingDir. It asks the registry only about a build whose USER or WorkingDir
// is not recorded yet, and is errImageUnknown when the registry does not hold
// that build's image.
func (im *Images) startImage(ctx context.Context, b store.SandboxBuild) (string, *string, error) {
	repo, err := im.imageRepository(b.WorkspaceID, b.ID)
	if err != nil {
		return "", nil, err
	}
	digest := *b.ImageDigest
	if !b.UserIgnored {
		if digest, err = im.ignoreStoredUser(ctx, b, repo); err != nil {
			return "", nil, err
		}
	}
	ref := repo.Digest(digest)
	workingDir := b.WorkingDir
	// Pre-m828 builds have working_dir IS NULL. Because the patched
	// opensandbox-server forces the main container's workingDir to "/",
	// inspect the mirrored image once and backfill working_dir (including ""
	// for images with no WORKDIR) so legacy builds keep their WORKDIR.
	if workingDir == nil {
		inspectCtx, cancel := context.WithTimeout(ctx, storedReadTimeout)
		wd, ierr := im.readImportedWorkingDir(inspectCtx, ref)
		cancel()
		if errors.Is(ierr, errImageUnknown) {
			return "", nil, ierr
		}
		if ierr != nil {
			log.Printf("sandbox images: inspect legacy working_dir for %s: %v", b.ID, ierr)
		} else {
			workingDir = &wd
			if berr := im.Store.SetSandboxBuildWorkingDir(ctx, b.ID, wd); berr != nil {
				log.Printf("sandbox images: backfill working_dir for %s: %v", b.ID, berr)
			}
		}
	}
	return ref.String(), workingDir, nil
}

// errImageUnknown is the sandbox registry's own answer that it does not hold
// an image (imageUnknown). It fails a succeeded build for good (failLost), so
// no other failure to read an image may carry it.
var errImageUnknown = errors.New("the sandbox registry does not know the image")

// imageUnknown reports whether err, from reading an image's manifest, is the
// registry's definite answer that it does not know the image: a 404 that says
// so in the distribution API's words. A bare 404 may come from something other
// than the registry, and Zot also sends MANIFEST_UNKNOWN with a 503, when a sync
// from another registry failed (v2.1.22, routes.go), so neither half is enough
// alone. A storage Zot cannot read is a 503 or a 500 there, never a 404.
func imageUnknown(err error) bool {
	var terr *transport.Error
	if !errors.As(err, &terr) || terr.StatusCode != http.StatusNotFound || len(terr.Errors) == 0 {
		return false
	}
	for _, d := range terr.Errors {
		if d.Code != transport.NameUnknownErrorCode && d.Code != transport.ManifestUnknownErrorCode {
			return false
		}
	}
	return true
}

// lostImageReason is the failureReason of a build whose stored image is gone,
// as after a rebuild without the registry's volume
// (docs/runbooks/control-plane-restore.md gives the same one).
const lostImageReason = "the stored image was lost because of an error on bex's side; import it again"

// failLost fails a succeeded build whose image the registry does not know, for
// the reason unknown (errImageUnknown). Its name and digest can then be
// imported again, and its size no longer counts as stored. A build that changed
// since it was read is left alone.
func (im *Images) failLost(ctx context.Context, b store.SandboxBuild, unknown error) error {
	log.Printf("sandbox images: build %s lost its image: %v", b.ID, unknown)
	return im.Store.LoseSandboxBuildImage(ctx, b.ID, *b.ImageDigest, buildFailedInternal, lostImageReason)
}

// lostImage asks the registry for a succeeded build's image and returns its
// errImageUnknown when it does not hold it; nil for every other answer, and for
// a build with no stored image yet.
func (im *Images) lostImage(ctx context.Context, b store.SandboxBuild) error {
	if b.Status != store.SandboxBuildSucceeded || b.ImageDigest == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, storedReadTimeout)
	defer cancel()
	repo, err := im.imageRepository(b.WorkspaceID, b.ID)
	if err != nil {
		return nil
	}
	if _, err = im.readStoredImage(ctx, repo.Digest(*b.ImageDigest)); errors.Is(err, errImageUnknown) {
		return err
	}
	return nil
}

// asRoot is img with its config's User emptied, and whether it named one.
// Render: "An image's USER instruction is ignored. All commands you execute
// in a sandbox start as root" (render.com/docs/sandboxes-creating § Image
// runtime behavior, read 2026-12-29). Nothing sets a sandbox Pod's user, so
// the container runtime takes the image's, and the one place a Pod's could be
// set, the BatchSandbox template, also serves agent sessions, whose image
// must keep its own (w3-routine/m765). So the image a sandbox starts from is
// stored without one. Only its config and the manifest naming that config
// change; the layers are the source's.
func asRoot(img v1.Image) (v1.Image, bool, error) {
	cfg, err := img.ConfigFile()
	if err != nil {
		return nil, false, err
	}
	if cfg.Config.User == "" {
		return img, false, nil
	}
	cfg = cfg.DeepCopy()
	cfg.Config.User = ""
	rooted, err := mutate.ConfigFile(img, cfg)
	return rooted, true, err
}

// ignoreUserTimeout bounds what ignoreStoredUser asks of the sandbox registry:
// two small reads and two small writes, inside the create's own response time.
const ignoreUserTimeout = 15 * time.Second

// storedReadTimeout bounds one look at a stored image that its caller can do
// without: a legacy build's WORKDIR, and whether an import's build still has
// its image.
const storedReadTimeout = 5 * time.Second

// ignoreStoredUser returns the digest a sandbox starts from for a build
// imported before w3-routine/m765, whose stored image may still name a USER.
// The first create from such a build pays for it, once: the config and the
// manifest are written again under a tag of their own (rootImageTag), beside
// the layers already there, and the build then names that image. The image as
// it was imported keeps its own tag, so a rewrite that was never recorded
// loses nothing: the next create writes it again. Two creates at once write
// the same bytes.
func (im *Images) ignoreStoredUser(ctx context.Context, b store.SandboxBuild, repo name.Repository) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, ignoreUserTimeout)
	defer cancel()
	digest, err := im.writeAsRoot(ctx, repo, *b.ImageDigest)
	if errors.Is(err, errImageUnknown) {
		return "", err
	}
	if err != nil {
		log.Printf("sandbox images: ignore the USER of %s: %v", b.ID, err)
		return "", core.NewUnavailableError(CodeSandboxImagesUnavailable,
			fmt.Sprintf("image %s could not be read from the sandbox registry; try again", b.ID), map[string]any{"buildId": b.ID})
	}
	recorded, err := im.Store.IgnoreSandboxBuildUser(ctx, b.ID, digest)
	if err != nil {
		return "", store.MapError(err)
	}
	if !recorded {
		// The build was deleted while its image was rewritten, so what was
		// just written is named by nothing.
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := im.deleteImported(cleanup, b.WorkspaceID, []string{b.ID}); err != nil {
			log.Printf("sandbox images: delete the orphaned image of %s: %v", b.ID, err)
		}
		return "", buildNotFound(b.ID)
	}
	return digest, nil
}

// writeAsRoot returns the digest of the image repo holds at digest with its
// USER ignored, which it writes under rootImageTag; digest itself when the
// image names none.
func (im *Images) writeAsRoot(ctx context.Context, repo name.Repository, digest string) (string, error) {
	img, err := im.readStoredImage(ctx, repo.Digest(digest))
	if err != nil {
		return "", err
	}
	rooted, named, err := asRoot(img)
	if err != nil || !named {
		return digest, err
	}
	opts, err := im.registryOptions(ctx)
	if err != nil {
		return "", err
	}
	if err := remote.Write(repo.Tag(rootImageTag), uploadOnly{rooted}, opts...); err != nil {
		return "", err
	}
	stored, err := rooted.Digest()
	return stored.String(), err
}

// readStoredImage is an image the sandbox registry holds, once its config is
// known to be small enough to read; errImageUnknown when the registry answers
// that it does not hold it.
func (im *Images) readStoredImage(ctx context.Context, ref name.Digest) (v1.Image, error) {
	opts, err := im.registryOptions(ctx)
	if err != nil {
		return nil, err
	}
	img, err := remote.Image(ref, opts...)
	if imageUnknown(err) {
		return nil, fmt.Errorf("%w: %w", errImageUnknown, err)
	}
	if err != nil {
		return nil, err
	}
	return img, registryread.CheckConfigSize(img)
}

// readImportedWorkingDir reads OCI Config.WorkingDir from a build already
// stored in the sandbox registry (for pre-m828 rows whose working_dir is NULL).
func (im *Images) readImportedWorkingDir(ctx context.Context, ref name.Digest) (string, error) {
	img, err := im.readStoredImage(ctx, ref)
	if err != nil {
		return "", err
	}
	raw, err := img.RawConfigFile()
	if err != nil {
		return "", err
	}
	cfg, err := v1.ParseConfigFile(bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	return cfg.Config.WorkingDir, nil
}

// noSucceededBuild is Render's answer for a buildName with no succeeded build:
// 409 build_not_succeeded when the group has builds of that name, and 404
// build_not_found only when it has none (w8/314).
func (s *Service) noSucceededBuild(ctx context.Context, workspace, groupID, name string) error {
	builds, err := s.Images.Store.SandboxBuilds(ctx, workspace, groupID, name, nil)
	if err != nil {
		return store.MapError(err)
	}
	if len(builds) == 0 {
		// The name names nothing, so it is not repeated (ADR006, w22/m1214).
		return core.NewNotFoundError(CodeBuildNotFound, fmt.Sprintf("sandbox group %s has no image with that buildName", groupID),
			map[string]any{"field": "buildName", "sandboxGroupId": groupID})
	}
	newest := builds[0]
	return core.NewConflictError(CodeBuildNotSucceeded,
		fmt.Sprintf("no image named %q in sandbox group %s has succeeded; the newest, %s, is %s%s", name, groupID, newest.ID, newest.Status, failedBecause(newest)),
		map[string]any{"buildName": name, "sandboxGroupId": groupID, "buildId": newest.ID, "status": newest.Status})
}

// importedImage matches the image a sandbox started from an import runs, so a
// read and a charge show the build's id instead of the sandbox registry's
// internal address.
var importedImage = regexp.MustCompile(regexp.QuoteMeta(imagesSegment) + `(sbb-[0-9a-v]{20})@sha256:[0-9a-f]{64}$`)

// suspendSnapshotImage matches the rootfs snapshot tag OpenSandbox's
// controller commits on suspend/resume (`…:snap-gen<N>`, with an optional
// digest), replacing raw.Image.URI.
var suspendSnapshotImage = regexp.MustCompile(`:snap-gen[0-9]{1,18}(?:@sha256:[0-9a-f]{64})?$`)

func importedBuildID(uri string) string {
	if m := importedImage.FindStringSubmatch(uri); m != nil {
		return m[1]
	}
	return ""
}

// isInternalImageURI reports whether uri is a platform-internal registry
// reference (an OpenSandbox suspend/resume `snap-gen<N>` commit or a
// cluster-internal `.svc` / `.cluster.local` registry address) that must
// never be returned verbatim as a tenant-facing Sandbox.image.
func isInternalImageURI(uri string) bool {
	if uri == "" {
		return false
	}
	if suspendSnapshotImage.MatchString(uri) {
		return true
	}
	host, _, ok := strings.Cut(uri, "/")
	if !ok {
		return false
	}
	if h, _, hasPort := strings.Cut(host, ":"); hasPort {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return strings.HasSuffix(host, ".svc") || strings.HasSuffix(host, ".cluster.local")
}

// metadataDisplayImage returns the immutable origin identifier stamped on raw
// at create (`sbb-…` or `snp-…`), if present and valid.
func metadataDisplayImage(raw osSandbox) string {
	src := raw.Metadata[metadataSourceImage]
	if ids.Is(ids.SandboxBuild, src) || ids.Is(ids.SandboxSnapshot, src) {
		return src
	}
	return ""
}

// metadataSourceBuildID returns the immutable imported build id (`sbb-…`)
// stamped on raw at create, if present and valid.
func metadataSourceBuildID(raw osSandbox) string {
	id := raw.Metadata[metadataSourceBuild]
	if ids.Is(ids.SandboxBuild, id) {
		return id
	}
	return ""
}

// displayImageFor resolves the tenant-facing display image of raw from its
// immutable create metadata and live image URI, without database lookups.
func displayImageFor(raw osSandbox) string {
	if src := metadataDisplayImage(raw); src != "" {
		return src
	}
	return displayImage(raw.Image.URI)
}

// needsRecordedOriginImage reports whether raw's origin image cannot be read
// from metadata or raw.Image.URI alone because OpenSandbox overwrote the URI
// with an internal snapshot commit (`snap-gen<N>`) and no source-image label
// is stamped.
func needsRecordedOriginImage(raw osSandbox) bool {
	return displayImageFor(raw) == "" && isInternalImageURI(raw.Image.URI)
}

// displayImage is the image a sandbox reports from an image URI: an import's
// build id, the id of the snapshot it was restored from, empty for an internal
// suspend/resume or cluster-registry URI that must not be leaked, or the
// template image as it was started.
func displayImage(uri string) string {
	if id := importedBuildID(uri); id != "" {
		return id
	}
	if m := restoredImage.FindStringSubmatch(uri); m != nil {
		return m[1]
	}
	if isInternalImageURI(uri) {
		return ""
	}
	return uri
}

// run copies one build's image into the sandbox registry and settles it. A
// burst of imports queues, as pending, for its workspace's slot and then a
// worker slot; the heartbeat keeps a queued or running build fresh for the
// sweeper, and stops the import when the sweeper (or anything else) has
// settled the build already.
func (im *Images) run(b store.SandboxBuild, src resolvedSource, cred *RegistryCredential) {
	if src.failed != nil {
		// Render accepts the import and fails its build: nothing to copy.
		settle, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		im.failBuild(settle, b.ID, src.failed)
		return
	}
	alive, stop := context.WithCancel(context.Background())
	defer stop()
	go core.Heartbeat(alive, "sandbox images "+b.ID, importHeartbeat, stop, func(ctx context.Context) (bool, error) {
		return im.Store.TouchSandboxBuild(ctx, b.ID)
	})
	release, ok := im.tenants.acquire(alive, b.WorkspaceID)
	if !ok {
		return
	}
	defer release()
	select {
	case im.slots() <- struct{}{}:
		defer func() { <-im.slots() }()
	case <-alive.Done():
		return
	}
	ctx, cancel := context.WithTimeout(alive, importTimeout)
	defer cancel()
	if started, err := im.Store.StartSandboxBuild(ctx, b.ID); err != nil || !started {
		if err != nil {
			log.Printf("sandbox images: start %s: %v", b.ID, err)
		}
		return
	}
	digest, size, err := im.copy(ctx, b, src.ref, src.image, cred)
	written := err == nil
	if written {
		err = im.checkImported(ctx, b, digest)
	}
	// The settle must land even when the copy used up the import's deadline.
	settle, done := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer done()
	if err != nil {
		if written {
			// The check refused what the copy wrote: remove the tag before
			// settling so polling callers see it gone whenever the registry
			// answers, bounded so a stuck registry cannot starve failBuild.
			// Transient errors are retried on group/workspace delete
			// (SandboxBuildIDs includes failed builds).
			delCtx, delCancel := context.WithTimeout(settle, 15*time.Second)
			if derr := im.deleteImported(delCtx, b.WorkspaceID, []string{b.ID}); derr != nil {
				log.Printf("sandbox images: delete the refused image of %s: %v", b.ID, derr)
			}
			delCancel()
		}
		im.failBuild(settle, b.ID, err)
		return
	}
	settled, err := im.Store.SucceedSandboxBuild(settle, b.ID, digest, size)
	if err != nil {
		log.Printf("sandbox images: succeed %s: %v", b.ID, err)
		return
	}
	if !settled {
		// The build was failed or its group deleted while the copy ran: the
		// image it just wrote is named by nothing, so it goes too.
		if err := im.deleteImported(settle, b.WorkspaceID, []string{b.ID}); err != nil {
			log.Printf("sandbox images: delete the orphaned image of %s: %v", b.ID, err)
		}
	}
}

// deleteImported deletes imported images from the registry, every one it can;
// without a reaper it leaves them, as a deployment without the reaper
// credential does.
func (im *Images) deleteImported(ctx context.Context, workspace string, buildIDs []string) error {
	if im.Reaper == nil {
		return nil
	}
	var errs []error
	for _, id := range buildIDs {
		if err := im.Reaper.DeleteImportedImage(ctx, workspace, id); err != nil {
			errs = append(errs, fmt.Errorf("delete image %s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// failBuild settles a build as failed with the code and reason of err.
func (im *Images) failBuild(ctx context.Context, id string, err error) {
	code, reason := buildFailureOf(err)
	log.Printf("sandbox images: build %s failed: %v", id, err)
	if ferr := im.Store.FailSandboxBuild(ctx, id, code, reason); ferr != nil {
		log.Printf("sandbox images: fail %s: %v", id, ferr)
	}
}

// Render's sandboxBuildFailureCode values: every one of its SDK's enum
// (2026-11-13), which bex records.
const (
	buildFailedDeadline     = "deadline_exceeded"
	buildFailedAccessDenied = "image_access_denied"
	buildFailedNotFound     = "image_not_found"
	buildFailedPull         = "image_pull_failed"
	buildFailedInternal     = "internal_error"
	buildFailedInvalid      = "invalid_image"
	buildFailedBootTools    = "missing_boot_tools"
	buildFailedPlatform     = "unsupported_platform"
)

// buildFailure is an image Render accepts and then fails to convert into a
// sandbox image: the build fails with Render's code and this reason, which
// names the problem (w22/m785).
type buildFailure struct{ code, reason string }

func (e *buildFailure) Error() string { return e.reason }

// sourceError is a failure reading the source image, as opposed to writing the
// sandbox registry: the source's fault, which Render names by kind.
type sourceError struct{ err error }

func (e sourceError) Error() string { return e.err.Error() }
func (e sourceError) Unwrap() error { return e.err }

// fromOtherHost reports a registry error for a request to a host other than
// host, the sandbox registry's: the source registry's refusal.
func fromOtherHost(err error, host string) bool {
	var terr *transport.Error
	return errors.As(err, &terr) && terr.Request != nil && terr.Request.URL != nil && terr.Request.URL.Host != host
}

// buildFailureOf is the failureCode and failureReason an import failure
// reads: the image's own (a buildFailure) as it names them, the deadline, a
// source registry's refusal by kind, and anything on bex's side as
// internal_error. Blob problems are refused before the import starts, so
// they never reach here.
func buildFailureOf(err error) (code, reason string) {
	var refused *buildFailure
	if errors.As(err, &refused) {
		return refused.code, refused.reason
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return buildFailedDeadline, fmt.Sprintf("the import did not finish within %s", importTimeout)
	}
	var src sourceError
	if !errors.As(err, &src) {
		// Its text can still name the source's URL (a layer read during the
		// write), so the reason names only whose fault it is; failBuild logs
		// the text.
		if errors.As(err, new(registryReadError)) {
			return buildFailedInternal, "the image could not be imported: reading it back from the sandbox registry failed; try again"
		}
		return buildFailedInternal, "the image could not be imported because of an error on bex's side; try again"
	}
	// The source registry's text quotes the reference's URL; the reason
	// names its kind instead (ADR006, w22/m1215), and failBuild logs it.
	reason = "the image could not be imported: " + registryread.FailureText(err)
	var terr *transport.Error
	if errors.As(err, &terr) {
		switch terr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return buildFailedAccessDenied, reason
		case http.StatusNotFound:
			return buildFailedNotFound, reason
		}
	}
	return buildFailedPull, reason
}

// copy writes the linux/amd64 image at ref to the build's repository under
// imageTag, with its USER ignored (asRoot), and returns the stored manifest's
// digest and its compressed size. It writes only image, the one resolveSource
// checked: a registry labels a manifest by header, so the same bytes could
// read as an image then and as an index now and pick another child (w5/m383).
// The check is on the source's own image, before its config changes.
func (im *Images) copy(ctx context.Context, b store.SandboxBuild, ref name.Digest, image v1.Hash, cred *RegistryCredential) (string, int64, error) {
	repo, err := im.imageRepository(b.WorkspaceID, b.ID)
	if err != nil {
		return "", 0, err
	}
	desc, err := remote.Get(ref, im.sourceOptions(ctx, cred)...)
	if err != nil {
		return "", 0, sourceError{err}
	}
	img, err := desc.Image()
	if err != nil {
		return "", 0, sourceError{err}
	}
	if got, err := img.Digest(); err != nil || got != image {
		return "", 0, sourceError{fmt.Errorf("the source served image %s, not the %s it was checked as", got, image)}
	}
	if img, _, err = asRoot(img); err != nil {
		return "", 0, sourceError{err}
	}
	opts, err := im.registryOptions(ctx)
	if err != nil {
		return "", 0, err
	}
	if err := remote.Write(repo.Tag(imageTag), uploadOnly{img}, opts...); err != nil {
		// The source image is lazy: its layers are read during the write, so
		// a refusal from the source registry surfaces here too.
		if sink, _, herr := im.registryHost(); herr == nil && fromOtherHost(err, sink) {
			return "", 0, sourceError{err}
		}
		return "", 0, err
	}
	digest, err := img.Digest()
	if err != nil {
		return "", 0, err
	}
	size, err := imageBytes(img)
	return digest.String(), size, err
}

// registryOptions reach the sandbox registry with the importer's credential,
// and write each blob in chunks no Zot read deadline cuts (chunkedUploads).
func (im *Images) registryOptions(ctx context.Context) ([]remote.Option, error) {
	user, password, err := im.Registry.credentials(ctx)
	if err != nil {
		return nil, fmt.Errorf("the sandbox registry credential is unavailable: %w", err)
	}
	base := remote.DefaultTransport
	if im.Registry.HTTP != nil && im.Registry.HTTP.Transport != nil {
		base = im.Registry.HTTP.Transport
	}
	return []remote.Option{
		remote.WithContext(ctx),
		remote.WithAuth(authn.FromConfig(authn.AuthConfig{Username: user, Password: password})),
		remote.WithTransport(chunkedUploads{next: base, chunk: cmp.Or(im.uploadChunk, defaultUploadChunk)}),
	}, nil
}

// snapshotImage is the newest image a paused sandbox committed, and its
// compressed size.
func (im *Images) snapshotImage(ctx context.Context, workspaceID, sandboxRef string) (v1.Image, int64, error) {
	path, tag, err := im.Registry.newestSnapshot(ctx, workspaceID, sandboxRef)
	if err != nil {
		return nil, 0, fmt.Errorf("find the builder's snapshot: %w", err)
	}
	repo, err := im.repository(path)
	if err != nil {
		return nil, 0, err
	}
	opts, err := im.registryOptions(ctx)
	if err != nil {
		return nil, 0, err
	}
	img, err := remote.Image(repo.Tag(tag), opts...)
	if err != nil {
		return nil, 0, fmt.Errorf("read the builder's snapshot: %w", err)
	}
	size, err := imageBytes(img)
	if err != nil {
		return nil, 0, fmt.Errorf("size the builder's snapshot: %w", err)
	}
	return img, size, nil
}

// pushAgentImage writes a builder's committed image to its build's repository
// under imageTag (ADR111 D1) and returns its digest. Its layers are mounted,
// not uploaded again: unlike an import's, they are the ones the controller's
// commit Job wrote into this workspace's own snapshot repository, so no
// digest here names another workspace's blob.
func (im *Images) pushAgentImage(ctx context.Context, workspaceID, buildID string, img v1.Image) (string, error) {
	repo, err := im.imageRepository(workspaceID, buildID)
	if err != nil {
		return "", err
	}
	opts, err := im.registryOptions(ctx)
	if err != nil {
		return "", err
	}
	if err := remote.Write(repo.Tag(imageTag), img, opts...); err != nil {
		return "", fmt.Errorf("copy the builder's snapshot: %w", err)
	}
	digest, err := img.Digest()
	return digest.String(), err
}

// uploadOnly is an image whose layers the write uploads, never mounts
// (w5/192). go-containerregistry asks the sink to mount every layer it read
// from a source (?mount=<digest>&from=…&origin=…), whatever the source
// registry, and Zot links a mounted digest from any repository the pusher can
// read, whatever the from (verified against v2.1.22; the importer reads every
// workspace's). An untrusted source could then name another workspace's layer
// digest and have it linked into its own image. A plain layer is uploaded
// from the bytes the source actually served. (A HEAD links nothing while
// storage.hydrateBlobOnRead stays off, which the operator pins.) The cost: a
// layer the registry already holds is sent again rather than linked.
type uploadOnly struct{ v1.Image }

func (i uploadOnly) Layers() ([]v1.Layer, error) {
	layers, err := i.Image.Layers()
	if err != nil {
		return nil, err
	}
	out := make([]v1.Layer, len(layers))
	for n, l := range layers {
		if mountable, ok := l.(*remote.MountableLayer); ok {
			l = mountable.Layer
		}
		out[n] = l
	}
	return out, nil
}

// RunImageSweeper fails, every minute, the imports whose bex-api replica
// stopped advancing them: the credential a private one used is gone with it,
// so the caller imports again. Any registry tag an interrupted import wrote is
// deleted best-effort.
func (s *Service) RunImageSweeper(ctx context.Context) {
	if s.Images == nil {
		return
	}
	core.Poll(ctx, "sandbox-images", importSweepEvery, func(ctx context.Context) error {
		return s.sweepStaleImages(ctx, importStaleAfter)
	})
}

func (s *Service) sweepStaleImages(ctx context.Context, staleAfter time.Duration) error {
	stale, err := s.Images.Store.FailStaleSandboxBuilds(ctx, staleAfter,
		"the import was interrupted; import the image again")
	if err != nil {
		return err
	}
	if len(stale) == 0 {
		return nil
	}
	log.Printf("sandbox images: failed %d interrupted imports", len(stale))
	for _, b := range stale {
		if derr := s.Images.deleteImported(ctx, b.WorkspaceID, []string{b.ID}); derr != nil {
			log.Printf("sandbox images: delete the interrupted image of %s: %v", b.ID, derr)
		}
	}
	return nil
}

// NewImages returns an importer writing to registry.
func NewImages(st ImageStore, registry RegistryConfig) *Images {
	return &Images{Store: st, Registry: registry}
}
