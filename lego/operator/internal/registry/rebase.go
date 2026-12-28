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
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	boundedhttp "github.com/bex-co/bex/lego/operator/internal/httpclient"
)

// OCI image manifest annotations recording the base image an image was built from.
const (
	OCIBaseNameAnnotation   = "org.opencontainers.image.base.name"
	OCIBaseDigestAnnotation = "org.opencontainers.image.base.digest"

	ociManifestMediaType     = "application/vnd.oci.image.manifest.v1+json"
	ociConfigMediaType       = "application/vnd.oci.image.config.v1+json"
	ociLayerTarMediaType     = "application/vnd.oci.image.layer.v1.tar"
	ociLayerGzipMediaType    = "application/vnd.oci.image.layer.v1.tar+gzip"
	ociLayerZstdMediaType    = "application/vnd.oci.image.layer.v1.tar+zstd"
	dockerLayerTarMediaType  = "application/vnd.docker.image.rootfs.diff.tar"
	dockerLayerGzipMediaType = "application/vnd.docker.image.rootfs.diff.tar.gzip"

	// rebaseBlobTimeout bounds each individual layer blob stream during a rebase.
	rebaseBlobTimeout = 2 * time.Minute
	// maxRebaseLayerBytes caps any single compressed layer streamed during a rebase.
	maxRebaseLayerBytes = 4 << 30
	// maxSubtreeEntryBytes caps a single file copied into a synthesized subtree layer.
	maxSubtreeEntryBytes = 512 << 20
	// maxSubtreeEntries caps total paths tracked while extracting a subtree layer,
	// keeping memory bounded well within the manager pod's 256 MiB limit.
	maxSubtreeEntries = 200_000
)

// LayerDescriptor is one layer entry in an OCI/Docker image manifest.
type LayerDescriptor struct {
	MediaType   string            `json:"mediaType"`
	Digest      string            `json:"digest"`
	Size        int64             `json:"size"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

// HistoryEntry is one entry in an OCI/Docker image config history array.
type HistoryEntry struct {
	Created    string `json:"created,omitempty"`
	Author     string `json:"author,omitempty"`
	CreatedBy  string `json:"created_by,omitempty"`
	Comment    string `json:"comment,omitempty"`
	EmptyLayer bool   `json:"empty_layer,omitempty"`
}

// ImageDetail is the verified manifest and config metadata for one platform image.
type ImageDetail struct {
	Digest            string
	PlatformDigest    string
	ManifestMediaType string
	ConfigMediaType   string
	Annotations       map[string]string
	Layers            []LayerDescriptor
	OS                string
	Architecture      string
	Variant           string
	Env               []string
	Labels            map[string]string
	Entrypoint        []string
	Cmd               []string
	DiffIDs           []string
	History           []HistoryEntry
	HistoryRaw        []json.RawMessage
	ConfigRaw         map[string]json.RawMessage
	ConfigInnerRaw    map[string]json.RawMessage
}

// ImageSource locates an image in an OCI registry.
type ImageSource struct {
	HTTPClient    *http.Client
	RegistryHost  string
	Repo          string
	Reference     string
	Authorization string
}

// ParseImageRef splits an OCI image reference into its normalized registry host,
// repository path, optional tag, and optional sha256 digest. Docker Hub short
// names normalize to registry-1.docker.io and library/<name>.
func ParseImageRef(image string) (host, repo, tag, digest string, ok bool) {
	ref := strings.TrimSpace(image)
	if ref == "" || strings.ContainsAny(ref, " \t\r\n") {
		return "", "", "", "", false
	}
	if before, after, hasDigest := strings.Cut(ref, "@"); hasDigest {
		if !IsDigest(after) {
			return "", "", "", "", false
		}
		ref, digest = before, after
	}
	if slash := strings.LastIndexByte(ref, '/'); strings.LastIndexByte(ref, ':') > slash {
		colon := strings.LastIndexByte(ref, ':')
		tag = ref[colon+1:]
		ref = ref[:colon]
		if !imageTagPattern.MatchString(tag) {
			return "", "", "", "", false
		}
	}
	host = "registry-1.docker.io"
	repo = ref
	if first, rest, hasSlash := strings.Cut(ref, "/"); hasSlash && (strings.ContainsAny(first, ".:") || first == "localhost") {
		host = strings.ToLower(first)
		repo = rest
	}
	switch host {
	case "docker.io", "index.docker.io", "registry-1.docker.io":
		host = "registry-1.docker.io"
		if !strings.Contains(repo, "/") {
			repo = "library/" + repo
		}
	}
	if !imageRepoPattern.MatchString(repo) || (tag == "" && digest == "") {
		return "", "", "", "", false
	}
	return host, repo, tag, digest, true
}

// ReadImageDetail reads and digest-verifies the hosting-platform manifest and
// config of repo@reference without downloading any layer blobs.
func ReadImageDetail(ctx context.Context, httpClient *http.Client, registryHost, repo, reference, authorization string) (ImageDetail, error) {
	return ReadImageDetailForPlatform(ctx, httpClient, registryHost, repo, reference, authorization, hostingPlatform)
}

// ReadImageDetailForPlatform is ReadImageDetail for an explicit target platform.
func ReadImageDetailForPlatform(ctx context.Context, httpClient *http.Client, registryHost, repo, reference, authorization string, platform Platform) (ImageDetail, error) {
	base, err := imageRepoBase(registryHost, repo, reference, authorization)
	if err != nil {
		return ImageDetail{}, err
	}
	ctx, cancel := boundedhttp.WithTimeout(ctx)
	defer cancel()
	session := newRepoSession(httpClient, base, authorization)
	fetch := func(subpath, expectedDigest string) ([]byte, string, error) {
		data, err := session.do(ctx, http.MethodGet, subpath)
		if err != nil {
			return nil, "", err
		}
		digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
		if expectedDigest != "" && digest != expectedDigest {
			return nil, "", fmt.Errorf("image metadata digest mismatch")
		}
		return data, digest, nil
	}

	requestedDigest := ""
	var outerAnnotations map[string]string
	for range 3 {
		expected := ""
		if IsDigest(reference) {
			expected = reference
		}
		body, digest, err := fetch("manifests/"+reference, expected)
		if err != nil {
			return ImageDetail{}, err
		}
		requestedDigest = cmp.Or(requestedDigest, digest)
		var manifest struct {
			SchemaVersion int               `json:"schemaVersion"`
			MediaType     string            `json:"mediaType"`
			Annotations   map[string]string `json:"annotations"`
			Config        struct {
				MediaType string `json:"mediaType"`
				Digest    string `json:"digest"`
			} `json:"config"`
			Layers    []LayerDescriptor `json:"layers"`
			Manifests []struct {
				Digest   string `json:"digest"`
				Platform struct {
					OS           string `json:"os"`
					Architecture string `json:"architecture"`
					Variant      string `json:"variant"`
				} `json:"platform"`
			} `json:"manifests"`
		}
		if err := json.Unmarshal(body, &manifest); err != nil {
			return ImageDetail{}, fmt.Errorf("decode image manifest: %w", err)
		}
		if manifest.SchemaVersion != 2 {
			return ImageDetail{}, fmt.Errorf("unsupported image manifest schema")
		}
		switch manifest.MediaType {
		case "application/vnd.oci.image.index.v1+json", "application/vnd.docker.distribution.manifest.list.v2+json":
			if len(manifest.Annotations) > 0 {
				if outerAnnotations == nil {
					outerAnnotations = map[string]string{}
				}
				maps.Copy(outerAnnotations, manifest.Annotations)
			}
			reference = ""
			for _, child := range manifest.Manifests {
				if child.Platform.OS == platform.OS && child.Platform.Architecture == platform.Architecture {
					if !IsDigest(child.Digest) {
						return ImageDetail{}, fmt.Errorf("invalid image manifest digest")
					}
					reference = child.Digest
					break
				}
			}
			if reference == "" {
				return ImageDetail{}, fmt.Errorf("image has no %s manifest", platform)
			}
			continue
		case ociManifestMediaType, "application/vnd.docker.distribution.manifest.v2+json":
		default:
			return ImageDetail{}, fmt.Errorf("unsupported image manifest media type %q", manifest.MediaType)
		}
		if !IsDigest(manifest.Config.Digest) {
			return ImageDetail{}, fmt.Errorf("invalid image config digest")
		}
		configBytes, _, err := fetch("blobs/"+manifest.Config.Digest, manifest.Config.Digest)
		if err != nil {
			return ImageDetail{}, err
		}
		detail, err := parseImageConfigDetail(configBytes)
		if err != nil {
			return ImageDetail{}, err
		}
		if detail.OS != platform.OS || detail.Architecture != platform.Architecture {
			return ImageDetail{}, fmt.Errorf("image config is %s/%s, want %s", detail.OS, detail.Architecture, platform)
		}
		detail.Digest = requestedDigest
		detail.PlatformDigest = digest
		detail.ManifestMediaType = manifest.MediaType
		detail.ConfigMediaType = cmp.Or(manifest.Config.MediaType, ociConfigMediaType)
		if len(outerAnnotations) > 0 || len(manifest.Annotations) > 0 {
			merged := maps.Clone(outerAnnotations)
			if merged == nil {
				merged = map[string]string{}
			}
			maps.Copy(merged, manifest.Annotations)
			detail.Annotations = merged
		}
		detail.Layers = manifest.Layers
		return detail, nil
	}
	return ImageDetail{}, fmt.Errorf("image index nesting exceeds the supported limit")
}

func parseImageConfigDetail(configBytes []byte) (ImageDetail, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(configBytes, &raw); err != nil {
		return ImageDetail{}, fmt.Errorf("decode image config: %w", err)
	}
	var parsed struct {
		OS           string            `json:"os"`
		Architecture string            `json:"architecture"`
		Variant      string            `json:"variant"`
		History      []json.RawMessage `json:"history"`
		RootFS       struct {
			Type    string   `json:"type"`
			DiffIDs []string `json:"diff_ids"`
		} `json:"rootfs"`
		Config struct {
			Env        []string          `json:"Env"`
			Labels     map[string]string `json:"Labels"`
			Entrypoint []string          `json:"Entrypoint"`
			Cmd        []string          `json:"Cmd"`
		} `json:"config"`
	}
	if err := json.Unmarshal(configBytes, &parsed); err != nil {
		return ImageDetail{}, fmt.Errorf("decode image config fields: %w", err)
	}
	var innerRaw map[string]json.RawMessage
	if len(raw["config"]) > 0 && string(bytes.TrimSpace(raw["config"])) != "null" {
		if err := json.Unmarshal(raw["config"], &innerRaw); err != nil {
			return ImageDetail{}, fmt.Errorf("decode image inner config: %w", err)
		}
	}
	if innerRaw == nil {
		innerRaw = map[string]json.RawMessage{}
	}
	history := make([]HistoryEntry, len(parsed.History))
	for i, h := range parsed.History {
		if err := json.Unmarshal(h, &history[i]); err != nil {
			return ImageDetail{}, fmt.Errorf("decode image history[%d]: %w", i, err)
		}
	}
	return ImageDetail{
		OS:             parsed.OS,
		Architecture:   parsed.Architecture,
		Variant:        parsed.Variant,
		Env:            parsed.Config.Env,
		Labels:         parsed.Config.Labels,
		Entrypoint:     parsed.Config.Entrypoint,
		Cmd:            parsed.Config.Cmd,
		DiffIDs:        parsed.RootFS.DiffIDs,
		History:        history,
		HistoryRaw:     parsed.History,
		ConfigRaw:      raw,
		ConfigInnerRaw: innerRaw,
	}, nil
}

// PrimaryLayerSwap replaces a common-base build's `/usr/local/` runtime layer
// and optional `/usr/share/bex-node-brotli` provenance layer with fresh layers
// extracted from NewPrimary.
type PrimaryLayerSwap struct {
	LayerIndex       int
	BrotliLayerIndex int // -1 when absent
	NewPrimary       ImageSource
	NewPrimaryDetail ImageDetail
}

// RebaseOptions describes an OCI image rebase pushed to a platform repository.
type RebaseOptions struct {
	Target         ImageDetail
	SwapBase       bool
	BaseLayerCount int
	BaseHistoryLen int
	OldBaseEnv     []string
	NewBase        ImageSource
	NewBaseDetail  ImageDetail
	PrimarySwap    *PrimaryLayerSwap
	DestHTTPClient *http.Client
	DestRegistry   string
	DestRepo       string
	DestTag        string
	DestAuth       string
	Annotations    map[string]string
	UpdateEnvKeys  []string // fallback keys updated when OldBaseEnv is empty
}

var errSubtreeEmpty = errors.New("subtree has no matching entries")

// RebaseImage produces a new OCI image in DestRegistry/DestRepo:DestTag by
// replacing the bottom base layers (when SwapBase is true) and/or swapping the
// common-base primary runtime layer (when PrimarySwap is set), leaving all
// remaining app layers untouched in DestRepo. No layers are buffered in memory.
func RebaseImage(ctx context.Context, o RebaseOptions) (string, error) {
	if !imageRepoPattern.MatchString(o.DestRepo) || !imageTagPattern.MatchString(o.DestTag) {
		return "", fmt.Errorf("invalid rebase destination %s:%s", o.DestRepo, o.DestTag)
	}
	if !o.SwapBase && o.PrimarySwap == nil {
		return "", errors.New("rebase requested with neither base swap nor primary swap")
	}
	if len(o.Target.Layers) != len(o.Target.DiffIDs) {
		return "", fmt.Errorf("target image layer count (%d) disagrees with diff_ids (%d)", len(o.Target.Layers), len(o.Target.DiffIDs))
	}

	dstBase, err := baseFor(o.DestRegistry, o.DestAuth)
	if err != nil {
		return "", err
	}
	dstReq, err := newManifestRequester(ctx, o.DestHTTPClient, o.DestRegistry, o.DestAuth)
	if err != nil {
		return "", err
	}

	var (
		layers     = slices.Clone(o.Target.Layers)
		diffIDs    = slices.Clone(o.Target.DiffIDs)
		historyRaw = o.Target.HistoryRaw
		env        = o.Target.Env
		layerShift int
	)

	if o.SwapBase {
		var err error
		layers, diffIDs, historyRaw, env, layerShift, err = applyBaseSwap(ctx, o, dstReq, dstBase)
		if err != nil {
			return "", err
		}
	}
	if o.PrimarySwap != nil {
		var err error
		env, err = applyPrimarySwap(ctx, o, dstBase, layers, diffIDs, env, layerShift)
		if err != nil {
			return "", err
		}
	}

	configBytes, err := marshalRebasedConfig(o.Target, diffIDs, historyRaw, env)
	if err != nil {
		return "", err
	}
	configDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(configBytes))
	if err := uploadBlobBytes(ctx, dstReq, o.DestHTTPClient, dstBase, o.DestRepo, o.DestAuth, configDigest, configBytes); err != nil {
		return "", fmt.Errorf("upload rebased config: %w", err)
	}

	annotations := maps.Clone(o.Target.Annotations)
	if annotations == nil {
		annotations = map[string]string{}
	}
	maps.Copy(annotations, o.Annotations)

	manifestDoc := struct {
		SchemaVersion int               `json:"schemaVersion"`
		MediaType     string            `json:"mediaType"`
		Config        LayerDescriptor   `json:"config"`
		Layers        []LayerDescriptor `json:"layers"`
		Annotations   map[string]string `json:"annotations,omitempty"`
	}{
		SchemaVersion: 2,
		MediaType:     ociManifestMediaType,
		Config: LayerDescriptor{
			MediaType: ociConfigMediaType,
			Digest:    configDigest,
			Size:      int64(len(configBytes)),
		},
		Layers:      layers,
		Annotations: annotations,
	}
	manifestBytes, err := json.Marshal(manifestDoc)
	if err != nil {
		return "", fmt.Errorf("encode rebased manifest: %w", err)
	}
	newDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(manifestBytes))
	if err := dstReq.putManifest(o.DestRepo, o.DestTag, ociManifestMediaType, manifestBytes); err != nil {
		return "", fmt.Errorf("push rebased manifest %s:%s: %w", o.DestRepo, o.DestTag, err)
	}
	return newDigest, nil
}

func applyBaseSwap(ctx context.Context, o RebaseOptions, dstReq *manifestRequester, dstBase string) ([]LayerDescriptor, []string, []json.RawMessage, []string, int, error) {
	if len(o.NewBaseDetail.Layers) != len(o.NewBaseDetail.DiffIDs) {
		return nil, nil, nil, nil, 0, fmt.Errorf("new base layer count (%d) disagrees with diff_ids (%d)", len(o.NewBaseDetail.Layers), len(o.NewBaseDetail.DiffIDs))
	}
	if o.Target.OS != o.NewBaseDetail.OS || o.Target.Architecture != o.NewBaseDetail.Architecture {
		return nil, nil, nil, nil, 0, fmt.Errorf("new base platform %s/%s does not match target %s/%s",
			o.NewBaseDetail.OS, o.NewBaseDetail.Architecture, o.Target.OS, o.Target.Architecture)
	}
	if o.BaseLayerCount <= 0 || o.BaseLayerCount > len(o.Target.Layers) {
		return nil, nil, nil, nil, 0, fmt.Errorf("invalid base layer count %d for target with %d layers", o.BaseLayerCount, len(o.Target.Layers))
	}
	if o.BaseHistoryLen < 0 || o.BaseHistoryLen > len(o.Target.HistoryRaw) {
		return nil, nil, nil, nil, 0, fmt.Errorf("invalid base history length %d for target with %d history entries", o.BaseHistoryLen, len(o.Target.HistoryRaw))
	}
	if err := ensureLayersInDest(ctx, o.NewBase, o.NewBaseDetail.Layers, dstReq, dstBase, o.DestRegistry, o.DestRepo, o.DestAuth, o.DestHTTPClient); err != nil {
		return nil, nil, nil, nil, 0, fmt.Errorf("copy new base layers: %w", err)
	}
	layerShift := len(o.NewBaseDetail.Layers) - o.BaseLayerCount
	layers := slices.Concat(o.NewBaseDetail.Layers, o.Target.Layers[o.BaseLayerCount:])
	diffIDs := slices.Concat(o.NewBaseDetail.DiffIDs, o.Target.DiffIDs[o.BaseLayerCount:])
	historyRaw := slices.Concat(o.NewBaseDetail.HistoryRaw, o.Target.HistoryRaw[o.BaseHistoryLen:])
	env := mergeRebasedEnv(o.Target.Env, o.OldBaseEnv, o.NewBaseDetail.Env, o.UpdateEnvKeys)
	return layers, diffIDs, historyRaw, env, layerShift, nil
}

func applyPrimarySwap(ctx context.Context, o RebaseOptions, dstBase string, layers []LayerDescriptor, diffIDs, env []string, layerShift int) ([]string, error) {
	ps := o.PrimarySwap
	if o.Target.OS != ps.NewPrimaryDetail.OS || o.Target.Architecture != ps.NewPrimaryDetail.Architecture {
		return nil, fmt.Errorf("new primary platform %s/%s does not match target %s/%s",
			ps.NewPrimaryDetail.OS, ps.NewPrimaryDetail.Architecture, o.Target.OS, o.Target.Architecture)
	}
	idx := ps.LayerIndex + layerShift
	if idx < 0 || idx >= len(layers) {
		return nil, fmt.Errorf("primary runtime layer index %d out of range (%d layers)", idx, len(layers))
	}
	newLayer, newDiffID, err := synthesizeSubtreeLayer(ctx, ps.NewPrimary, ps.NewPrimaryDetail.Layers, "usr/local", dstBase, o.DestRepo, o.DestAuth, o.DestHTTPClient)
	if err != nil {
		return nil, fmt.Errorf("extract updated runtime tree: %w", err)
	}
	layers[idx] = newLayer
	diffIDs[idx] = newDiffID
	if ps.BrotliLayerIndex >= 0 {
		bidx := ps.BrotliLayerIndex + layerShift
		if bidx >= 0 && bidx < len(layers) {
			brotliLayer, brotliDiffID, berr := synthesizeSubtreeLayer(ctx, ps.NewPrimary, ps.NewPrimaryDetail.Layers, "usr/share/bex-node-brotli", dstBase, o.DestRepo, o.DestAuth, o.DestHTTPClient)
			if berr != nil && !errors.Is(berr, errSubtreeEmpty) {
				return nil, fmt.Errorf("extract updated brotli provenance tree: %w", berr)
			}
			if berr == nil {
				layers[bidx] = brotliLayer
				diffIDs[bidx] = brotliDiffID
			}
		}
	}
	return mergeRebasedEnv(env, nil, ps.NewPrimaryDetail.Env, o.UpdateEnvKeys), nil
}

func marshalRebasedConfig(target ImageDetail, diffIDs []string, historyRaw []json.RawMessage, env []string) ([]byte, error) {
	cfg := make(map[string]json.RawMessage, len(target.ConfigRaw)+2)
	maps.Copy(cfg, target.ConfigRaw)

	inner := make(map[string]json.RawMessage, len(target.ConfigInnerRaw)+1)
	maps.Copy(inner, target.ConfigInnerRaw)
	envJSON, err := json.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("encode rebased env: %w", err)
	}
	inner["Env"] = envJSON
	innerJSON, err := json.Marshal(inner)
	if err != nil {
		return nil, fmt.Errorf("encode rebased inner config: %w", err)
	}
	cfg["config"] = innerJSON

	rootfsJSON, err := json.Marshal(struct {
		Type    string   `json:"type"`
		DiffIDs []string `json:"diff_ids"`
	}{Type: "layers", DiffIDs: diffIDs})
	if err != nil {
		return nil, fmt.Errorf("encode rebased rootfs: %w", err)
	}
	cfg["rootfs"] = rootfsJSON

	historyJSON, err := json.Marshal(historyRaw)
	if err != nil {
		return nil, fmt.Errorf("encode rebased history: %w", err)
	}
	cfg["history"] = historyJSON
	return json.Marshal(cfg)
}

// mergeRebasedEnv updates base-owned environment entries while preserving every
// variable customized by build or app layers (such as PATH prepends, PORT,
// NODE_ENV, VIRTUAL_ENV, XDG_CACHE_HOME).
func mergeRebasedEnv(targetEnv, oldBaseEnv, newBaseEnv, fallbackKeys []string) []string {
	if len(newBaseEnv) == 0 {
		return slices.Clone(targetEnv)
	}
	oldMap := envSliceToMap(oldBaseEnv)
	newMap := envSliceToMap(newBaseEnv)
	fallback := make(map[string]bool, len(fallbackKeys))
	for _, k := range fallbackKeys {
		fallback[k] = true
	}
	seen := make(map[string]bool, len(targetEnv))
	out := make([]string, 0, len(targetEnv)+len(newBaseEnv))
	for _, entry := range targetEnv {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			out = append(out, entry)
			continue
		}
		seen[k] = true
		if newVal, inNew := newMap[k]; inNew {
			if oldVal, inOld := oldMap[k]; inOld && v == oldVal {
				out = append(out, k+"="+newVal)
				continue
			}
			if len(oldMap) == 0 && fallback[k] {
				out = append(out, k+"="+newVal)
				continue
			}
		}
		out = append(out, entry)
	}
	for _, entry := range newBaseEnv {
		k, _, ok := strings.Cut(entry, "=")
		if ok && !seen[k] {
			seen[k] = true
			out = append(out, entry)
		}
	}
	return out
}

func envSliceToMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, e := range env {
		if k, v, ok := strings.Cut(e, "="); ok {
			m[k] = v
		}
	}
	return m
}

// ensureLayersInDest ensures every layer blob of src exists in dstRepo: skips
// blobs already present, mounts same-registry blobs server-side, and streams
// cross-registry blobs with constant memory and digest verification.
func ensureLayersInDest(ctx context.Context, src ImageSource, layers []LayerDescriptor, dstReq *manifestRequester, dstBase, dstRegistry, dstRepo, dstAuth string, dstClient *http.Client) error {
	srcBase, err := imageRepoBase(src.RegistryHost, src.Repo, cmp.Or(src.Reference, "latest"), src.Authorization)
	if err != nil {
		return err
	}
	srcStreamClient := streamingHTTPClient(src.HTTPClient)
	dstStreamClient := streamingHTTPClient(dstClient)
	srcSession := newRepoSession(srcStreamClient, srcBase, src.Authorization)
	sameRegistry := strings.EqualFold(NormalizeBase(src.RegistryHost), NormalizeBase(dstRegistry))

	for _, layer := range layers {
		if !IsDigest(layer.Digest) || layer.Size < 0 || layer.Size > maxRebaseLayerBytes {
			return fmt.Errorf("layer %q size %d is out of bounds", layer.Digest, layer.Size)
		}
		if sameRegistry && src.Repo != dstRepo {
			if err := dstReq.mountBlob(src.Repo, dstRepo, layer.Digest); err == nil {
				continue
			}
		}
		exists, err := blobExists(dstReq, dstRepo, layer.Digest)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if err := streamCopyBlob(ctx, srcSession, dstStreamClient, dstBase, dstRepo, dstAuth, layer); err != nil {
			return fmt.Errorf("copy layer %s: %w", layer.Digest, err)
		}
	}
	return nil
}

func streamingHTTPClient(base *http.Client) *http.Client {
	if base == nil {
		base = defaultHTTPClient
	}
	c := *base
	c.Timeout = rebaseBlobTimeout
	return &c
}

func blobExists(dstReq *manifestRequester, repo, digest string) (bool, error) {
	resp, err := dstReq.do(http.MethodHead, fmt.Sprintf("/v2/%s/blobs/%s", repo, digest), "", nil)
	if err != nil {
		return false, err
	}
	switch resp.status {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		return false, copyStatusError(resp.status, resp.header, fmt.Errorf("head blob %s: status %d", digest, resp.status))
	}
}

func streamCopyBlob(ctx context.Context, srcSession *repoSession, dstClient *http.Client, dstBase, dstRepo, dstAuth string, layer LayerDescriptor) error {
	blobCtx, cancel := context.WithTimeout(ctx, rebaseBlobTimeout)
	defer cancel()
	resp, err := srcSession.doStream(blobCtx, http.MethodGet, "blobs/"+layer.Digest)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	hasher := sha256.New()
	reader := io.TeeReader(io.LimitReader(resp.Body, layer.Size+1), hasher)
	return uploadBlobStream(blobCtx, dstClient, dstBase, dstRepo, dstAuth, layer.Size, func(w io.Writer) (string, error) {
		n, copyErr := io.Copy(w, reader)
		if copyErr != nil {
			return "", copyErr
		}
		if n != layer.Size {
			return "", fmt.Errorf("layer %s byte count %d != expected %d", layer.Digest, n, layer.Size)
		}
		got := "sha256:" + hex.EncodeToString(hasher.Sum(nil))
		if got != layer.Digest {
			return "", fmt.Errorf("layer digest mismatch: got %s, want %s", got, layer.Digest)
		}
		return got, nil
	})
}

func uploadBlobBytes(ctx context.Context, dstReq *manifestRequester, httpClient *http.Client, dstBase, repo, auth, digest string, data []byte) error {
	if exists, err := blobExists(dstReq, repo, digest); err != nil {
		return err
	} else if exists {
		return nil
	}
	streamClient := streamingHTTPClient(httpClient)
	return uploadBlobStream(ctx, streamClient, dstBase, repo, auth, int64(len(data)), func(w io.Writer) (string, error) {
		if _, err := w.Write(data); err != nil {
			return "", err
		}
		return digest, nil
	})
}

// uploadBlobStream runs an OCI Distribution blob upload (POST -> PATCH -> PUT?digest=...).
// When knownSize >= 0 it sends Content-Length on PATCH if feasible; otherwise it streams
// via io.Pipe with chunked transfer encoding and finalizes the digest on PUT.
func uploadBlobStream(ctx context.Context, client *http.Client, dstBase, dstRepo, dstAuth string, knownSize int64, writeBody func(w io.Writer) (string, error)) error {
	noRedirect := *client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	startURL := dstBase + "/v2/" + dstRepo + "/blobs/uploads/"
	startReq, err := http.NewRequestWithContext(ctx, http.MethodPost, startURL, nil)
	if err != nil {
		return err
	}
	if dstAuth != "" {
		startReq.Header.Set("Authorization", dstAuth)
	}
	startResp, err := noRedirect.Do(startReq)
	if err != nil {
		return &TransientError{err: err}
	}
	startBody, _ := boundedhttp.ReadAll(startResp.Body)
	_ = startResp.Body.Close()
	if startResp.StatusCode != http.StatusAccepted {
		return copyStatusError(startResp.StatusCode, startResp.Header, fmt.Errorf("start blob upload: status %d: %s", startResp.StatusCode, startBody))
	}
	uploadURL, err := resolveUploadLocation(dstBase, startResp.Header.Get("Location"))
	if err != nil {
		return err
	}
	cancelUpload := func(loc string) {
		if loc == "" {
			return
		}
		delCtx, cancel := boundedhttp.WithTimeout(context.Background())
		defer cancel()
		if req, err := http.NewRequestWithContext(delCtx, http.MethodDelete, loc, nil); err == nil {
			if dstAuth != "" {
				req.Header.Set("Authorization", dstAuth)
			}
			if resp, err := noRedirect.Do(req); err == nil {
				_ = resp.Body.Close()
			}
		}
	}

	pr, pw := io.Pipe()
	var (
		digest   string
		writeErr error
		done     = make(chan struct{})
	)
	go func() {
		defer close(done)
		digest, writeErr = writeBody(pw)
		_ = pw.CloseWithError(writeErr)
	}()

	patchReq, err := http.NewRequestWithContext(ctx, http.MethodPatch, uploadURL, pr)
	if err != nil {
		_ = pr.CloseWithError(err)
		<-done
		cancelUpload(uploadURL)
		return err
	}
	patchReq.Header.Set("Content-Type", "application/octet-stream")
	if knownSize >= 0 {
		patchReq.ContentLength = knownSize
	}
	if dstAuth != "" {
		patchReq.Header.Set("Authorization", dstAuth)
	}
	patchResp, patchErr := noRedirect.Do(patchReq)
	_ = pr.Close()
	<-done
	if writeErr != nil {
		if patchResp != nil {
			_ = patchResp.Body.Close()
		}
		cancelUpload(uploadURL)
		return writeErr
	}
	if patchErr != nil {
		cancelUpload(uploadURL)
		return &TransientError{err: patchErr}
	}
	patchBody, _ := boundedhttp.ReadAll(patchResp.Body)
	_ = patchResp.Body.Close()
	if patchResp.StatusCode != http.StatusAccepted {
		cancelUpload(uploadURL)
		return copyStatusError(patchResp.StatusCode, patchResp.Header, fmt.Errorf("patch blob upload: status %d: %s", patchResp.StatusCode, patchBody))
	}
	if next := patchResp.Header.Get("Location"); next != "" {
		nextURL, err := resolveUploadLocation(dstBase, next)
		if err != nil {
			cancelUpload(uploadURL)
			return err
		}
		uploadURL = nextURL
	}
	if !IsDigest(digest) {
		cancelUpload(uploadURL)
		return fmt.Errorf("blob upload produced invalid digest %q", digest)
	}

	commitURL, err := appendDigestQuery(uploadURL, digest)
	if err != nil {
		cancelUpload(uploadURL)
		return err
	}
	putReq, err := http.NewRequestWithContext(ctx, http.MethodPut, commitURL, nil)
	if err != nil {
		cancelUpload(uploadURL)
		return err
	}
	putReq.Header.Set("Content-Type", "application/octet-stream")
	putReq.ContentLength = 0
	if dstAuth != "" {
		putReq.Header.Set("Authorization", dstAuth)
	}
	putResp, err := noRedirect.Do(putReq)
	if err != nil {
		return &TransientError{err: err}
	}
	putBody, _ := boundedhttp.ReadAll(putResp.Body)
	_ = putResp.Body.Close()
	if putResp.StatusCode != http.StatusCreated && putResp.StatusCode != http.StatusOK {
		return copyStatusError(putResp.StatusCode, putResp.Header, fmt.Errorf("commit blob upload %s: status %d: %s", digest, putResp.StatusCode, putBody))
	}
	return nil
}

func resolveUploadLocation(dstBase, location string) (string, error) {
	if location == "" {
		return "", errors.New("registry blob upload response missing Location header")
	}
	baseURL, err := url.Parse(dstBase)
	if err != nil {
		return "", err
	}
	locURL, err := url.Parse(location)
	if err != nil {
		return "", fmt.Errorf("invalid upload Location %q: %w", location, err)
	}
	resolved := baseURL.ResolveReference(locURL)
	if !strings.EqualFold(resolved.Scheme, baseURL.Scheme) || !strings.EqualFold(resolved.Host, baseURL.Host) {
		return "", fmt.Errorf("refusing cross-origin upload Location %q", location)
	}
	return resolved.String(), nil
}

func appendDigestQuery(uploadURL, digest string) (string, error) {
	u, err := url.Parse(uploadURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("digest", digest)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// synthesizeSubtreeLayer streams src's layers newest-to-oldest, extracts the
// effective filesystem subtree under prefix (e.g. "usr/local"), and uploads it
// as a fresh gzip-compressed OCI tar layer to dstRepo. Only path names under
// prefix are held in memory.
func synthesizeSubtreeLayer(ctx context.Context, src ImageSource, srcLayers []LayerDescriptor, prefix, dstBase, dstRepo, dstAuth string, dstClient *http.Client) (LayerDescriptor, string, error) {
	prefix = strings.Trim(prefix, "/")
	if prefix == "" {
		return LayerDescriptor{}, "", errors.New("empty subtree prefix")
	}
	srcBase, err := imageRepoBase(src.RegistryHost, src.Repo, cmp.Or(src.Reference, "latest"), src.Authorization)
	if err != nil {
		return LayerDescriptor{}, "", err
	}
	srcStreamClient := streamingHTTPClient(src.HTTPClient)
	dstStreamClient := streamingHTTPClient(dstClient)
	srcSession := newRepoSession(srcStreamClient, srcBase, src.Authorization)

	var (
		compressedSize int64
		diffID         string
		blobDigest     string
		emittedCount   int
	)

	err = uploadBlobStream(ctx, dstStreamClient, dstBase, dstRepo, dstAuth, -1, func(w io.Writer) (string, error) {
		compHash := sha256.New()
		counting := &countingWriter{w: io.MultiWriter(w, compHash)}
		gz := gzip.NewWriter(counting)
		uncompHash := sha256.New()
		tw := tar.NewWriter(io.MultiWriter(gz, uncompHash))

		seen := map[string]struct{}{}
		opaque := map[string]struct{}{}
		deleted := map[string]struct{}{}
		var decoder LayerDecoder

		// Walk layers from top (newest) to bottom (oldest) so the newest version
		// of every file under prefix wins without buffering layer contents.
		for _, layer := range slices.Backward(srcLayers) {
			if _, del := deleted[prefix]; del {
				break
			}
			if _, opq := opaque[prefix]; opq {
				if _, hasDir := seen[prefix]; hasDir {
					break
				}
			}
			if !IsDigest(layer.Digest) || layer.Size < 0 || layer.Size > maxRebaseLayerBytes {
				return "", fmt.Errorf("source layer %q size %d is out of bounds", layer.Digest, layer.Size)
			}
			if layer.Size == 0 {
				continue
			}
			layerCtx, cancel := context.WithTimeout(ctx, rebaseBlobTimeout)
			resp, err := srcSession.doStream(layerCtx, http.MethodGet, "blobs/"+layer.Digest)
			if err != nil {
				cancel()
				return "", fmt.Errorf("fetch primary layer %s: %w", layer.Digest, err)
			}
			layerOpaque, layerDeleted, count, copyErr := copyMatchingTarEntries(resp.Body, layer, &decoder, prefix, seen, opaque, deleted, tw)
			_ = resp.Body.Close()
			cancel()
			if copyErr != nil {
				return "", fmt.Errorf("read primary layer %s: %w", layer.Digest, copyErr)
			}
			emittedCount += count
			maps.Copy(opaque, layerOpaque)
			maps.Copy(deleted, layerDeleted)
		}
		if emittedCount == 0 {
			return "", fmt.Errorf("%w: /%s", errSubtreeEmpty, prefix)
		}
		if err := tw.Close(); err != nil {
			return "", err
		}
		if err := gz.Close(); err != nil {
			return "", err
		}
		compressedSize = counting.n
		diffID = "sha256:" + hex.EncodeToString(uncompHash.Sum(nil))
		blobDigest = "sha256:" + hex.EncodeToString(compHash.Sum(nil))
		return blobDigest, nil
	})
	if err != nil {
		return LayerDescriptor{}, "", err
	}
	return LayerDescriptor{
		MediaType: ociLayerGzipMediaType,
		Digest:    blobDigest,
		Size:      compressedSize,
	}, diffID, nil
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// openLayerTarReader reads the tar in body, a layer of mediaType. A zstd layer
// is read through decoder, and the returned func, which ends the read, frees it
// for the next one.
func openLayerTarReader(body io.Reader, mediaType string, decoder *LayerDecoder) (io.Reader, func(), error) {
	switch mediaType {
	case ociLayerGzipMediaType, dockerLayerGzipMediaType:
		gz, err := gzip.NewReader(body)
		if err != nil {
			return nil, nil, err
		}
		return gz, func() { _ = gz.Close() }, nil
	case ociLayerZstdMediaType:
		return decoder.open(body)
	case ociLayerTarMediaType, dockerLayerTarMediaType:
		return body, func() {}, nil
	default:
		return nil, nil, fmt.Errorf("unsupported layer media type %q", mediaType)
	}
}

func copyMatchingTarEntries(
	body io.Reader,
	layer LayerDescriptor,
	decoder *LayerDecoder,
	prefix string,
	seen, opaque, deleted map[string]struct{},
	tw *tar.Writer,
) (layerOpaque, layerDeleted map[string]struct{}, emitted int, err error) {
	compHash := sha256.New()
	stream := io.TeeReader(io.LimitReader(body, layer.Size+1), compHash)
	tarStream, closeDec, err := openLayerTarReader(stream, layer.MediaType, decoder)
	if err != nil {
		return nil, nil, 0, err
	}
	defer closeDec()

	tr := tar.NewReader(tarStream)
	totalTracked := func() int {
		return len(seen) + len(opaque) + len(deleted) + len(layerOpaque) + len(layerDeleted)
	}
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, 0, err
		}
		clean := cleanTarEntryPath(hdr.Name)
		if clean == "" || !withinPrefix(clean, prefix) {
			continue
		}
		base := path.Base(clean)
		dir := path.Dir(clean)
		if base == ".wh..wh..opq" {
			if withinPrefix(dir, prefix) {
				if totalTracked() >= maxSubtreeEntries {
					return nil, nil, 0, fmt.Errorf("subtree /%s exceeds %d entries", prefix, maxSubtreeEntries)
				}
				if layerOpaque == nil {
					layerOpaque = map[string]struct{}{}
				}
				layerOpaque[dir] = struct{}{}
			}
			continue
		}
		if rest, isWh := strings.CutPrefix(base, ".wh."); isWh {
			target := path.Join(dir, rest)
			if withinPrefix(target, prefix) {
				if totalTracked() >= maxSubtreeEntries {
					return nil, nil, 0, fmt.Errorf("subtree /%s exceeds %d entries", prefix, maxSubtreeEntries)
				}
				if layerDeleted == nil {
					layerDeleted = map[string]struct{}{}
				}
				layerDeleted[target] = struct{}{}
			}
			continue
		}
		if isMaskedByOverlay(clean, seen, opaque, deleted) {
			continue
		}
		if totalTracked() >= maxSubtreeEntries {
			return nil, nil, 0, fmt.Errorf("subtree /%s exceeds %d entries", prefix, maxSubtreeEntries)
		}
		if hdr.Size > maxSubtreeEntryBytes {
			return nil, nil, 0, fmt.Errorf("entry %s exceeds %d bytes", clean, maxSubtreeEntryBytes)
		}
		seen[clean] = struct{}{}
		outHdr := *hdr
		outHdr.Format = tar.FormatUnknown
		outHdr.Name = clean
		if hdr.Typeflag == tar.TypeDir && !strings.HasSuffix(outHdr.Name, "/") {
			outHdr.Name += "/"
		}
		if hdr.Typeflag == tar.TypeLink {
			outHdr.Linkname = cleanTarEntryPath(hdr.Linkname)
		}
		if err := tw.WriteHeader(&outHdr); err != nil {
			return nil, nil, 0, err
		}
		if hdr.Size > 0 {
			if _, err := io.Copy(tw, io.LimitReader(tr, hdr.Size)); err != nil {
				return nil, nil, 0, err
			}
		}
		emitted++
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		return nil, nil, 0, err
	}
	if got := "sha256:" + hex.EncodeToString(compHash.Sum(nil)); got != layer.Digest {
		return nil, nil, 0, fmt.Errorf("source layer digest mismatch: got %s, want %s", got, layer.Digest)
	}
	return layerOpaque, layerDeleted, emitted, nil
}

func cleanTarEntryPath(name string) string {
	p := path.Clean("/" + strings.TrimSpace(name))
	p = strings.TrimPrefix(p, "/")
	if p == "." {
		return ""
	}
	return p
}

func withinPrefix(p, prefix string) bool {
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

func isMaskedByOverlay(p string, seen, opaque, deleted map[string]struct{}) bool {
	if _, ok := seen[p]; ok {
		return true
	}
	if _, ok := deleted[p]; ok {
		return true
	}
	cur := path.Dir(p)
	for cur != "." && cur != "/" && cur != "" {
		if _, ok := opaque[cur]; ok {
			return true
		}
		if _, ok := deleted[cur]; ok {
			return true
		}
		next := path.Dir(cur)
		if next == cur {
			break
		}
		cur = next
	}
	return false
}
