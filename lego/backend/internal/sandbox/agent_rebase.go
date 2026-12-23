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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
)

// A clone-only build's image re-based onto a newer agent image (ADR111 D4).
// The controller's commit writes the agent image's own layers, as they are,
// followed by the layer the builder wrote, which for a clone-only build holds
// the checkout. Re-basing writes that layer over the newer agent image's
// layers, with the newer image's config, into the build's own repository, so
// the sandboxes of a newer driver boot the same checkout.

// rebasedTagPattern matches the tags RebaseAgentBuildImage writes: one per
// agent image a build was re-based onto.
var rebasedTagPattern = regexp.MustCompile(`^agent-[0-9a-f]{16}$`)

// rebasedTag is the tag of a build's image re-based onto base.
func rebasedTag(base string) string {
	sum := sha256.Sum256([]byte(base))
	return "agent-" + hex.EncodeToString(sum[:8])
}

// RebaseAgentBuildImage writes the build's image, digest, re-based from the
// agent image fromBase its builder ran onto toBase, under a tag of its own in
// the build's repository, and returns the new image's digest. It refuses an
// image whose first layers are not fromBase's: then the build's own layers
// cannot be told apart from the agent image's.
func (l *AgentSessionLifecycle) RebaseAgentBuildImage(ctx context.Context, workspaceID, buildID, digest, fromBase, toBase string) (string, error) {
	if !agentsession.IsBuildPrincipal(buildID) || !imageDigestPattern.MatchString(digest) {
		return "", fmt.Errorf("%w: invalid build image %q@%q", core.ErrBadRequest, buildID, digest)
	}
	if l.service.Images == nil {
		return "", errAgentImagesUnavailable()
	}
	return l.service.Images.rebaseAgentImage(ctx, workspaceID, buildID, digest, fromBase, toBase)
}

func (im *Images) rebaseAgentImage(ctx context.Context, workspaceID, buildID, digest, fromBase, toBase string) (string, error) {
	repo, err := im.imageRepository(workspaceID, buildID)
	if err != nil {
		return "", err
	}
	opts, err := im.registryOptions(ctx)
	if err != nil {
		return "", err
	}
	built, err := remote.Image(repo.Digest(digest), opts...)
	if err != nil {
		return "", fmt.Errorf("read the build's image: %w", err)
	}
	config, err := built.ConfigFile()
	if err != nil {
		return "", fmt.Errorf("read the build's image config: %w", err)
	}
	platform := v1.Platform{OS: config.OS, Architecture: config.Architecture, Variant: config.Variant}
	oldBase, err := im.agentBaseImage(ctx, fromBase, platform, opts)
	if err != nil {
		return "", fmt.Errorf("read the agent image the build ran: %w", err)
	}
	newBase, err := im.agentBaseImage(ctx, toBase, platform, opts)
	if err != nil {
		return "", fmt.Errorf("read the agent image to re-base onto: %w", err)
	}
	own, err := buildOwnLayers(built, oldBase)
	if err != nil {
		return "", err
	}
	baseManifest, err := newBase.Manifest()
	if err != nil {
		return "", fmt.Errorf("read the agent image's manifest: %w", err)
	}
	img := newBase
	for _, layer := range own {
		mediaType, err := layer.MediaType()
		if err != nil {
			return "", err
		}
		img, err = mutate.Append(img, mutate.Addendum{Layer: layer, MediaType: layerMediaTypeFor(baseManifest.MediaType, mediaType),
			History: v1.History{CreatedBy: "bex repository snapshot " + buildID}})
		if err != nil {
			return "", fmt.Errorf("re-base the build's layer: %w", err)
		}
	}
	if err := remote.Write(repo.Tag(rebasedTag(toBase)), img, opts...); err != nil {
		return "", fmt.Errorf("write the re-based image: %w", err)
	}
	out, err := img.Digest()
	if err != nil {
		return "", err
	}
	return out.String(), nil
}

// agentBaseImage reads an agent template image for platform: from the
// sandbox registry with its options (registry), or anonymously from a public
// one (the agent image is bex's own, ghcr.io/bex-co/bex-agent-sandbox).
func (im *Images) agentBaseImage(ctx context.Context, ref string, platform v1.Platform, registry []remote.Option) (v1.Image, error) {
	parsed, err := name.ParseReference(ref)
	if err != nil {
		return nil, fmt.Errorf("agent image %q: %w", ref, err)
	}
	opts := []remote.Option{remote.WithContext(ctx)}
	if host, _, err := im.registryHost(); err == nil && sameRegistryHost(parsed.Context().RegistryStr(), host) {
		opts = registry
	}
	return remote.Image(parsed, append(slices.Clip(opts), remote.WithPlatform(platform))...)
}

// buildOwnLayers is the layers a build's image adds to the agent image its
// builder ran: everything after that image's own layers, which the image must
// start with, by digest.
func buildOwnLayers(built, base v1.Image) ([]v1.Layer, error) {
	layers, err := built.Layers()
	if err != nil {
		return nil, fmt.Errorf("read the build's layers: %w", err)
	}
	baseLayers, err := base.Layers()
	if err != nil {
		return nil, fmt.Errorf("read the agent image's layers: %w", err)
	}
	if len(layers) <= len(baseLayers) {
		return nil, fmt.Errorf("the build's image has %d layers, no more than the agent image's %d", len(layers), len(baseLayers))
	}
	for i, baseLayer := range baseLayers {
		want, err := baseLayer.Digest()
		if err != nil {
			return nil, err
		}
		got, err := layers[i].Digest()
		if err != nil {
			return nil, err
		}
		if got != want {
			return nil, fmt.Errorf("the build's layer %d is %s, not the agent image's %s", i, got, want)
		}
	}
	return layers[len(baseLayers):], nil
}

// layerMediaTypeFor names a layer as the manifest it joins names its own: an
// OCI manifest's gzip layers are OCI layers, a Docker one's Docker layers.
// The blob is the same gzip tar either way.
func layerMediaTypeFor(manifest, layer types.MediaType) types.MediaType {
	switch {
	case manifest == types.OCIManifestSchema1 && layer == types.DockerLayer:
		return types.OCILayer
	case manifest == types.DockerManifestSchema2 && layer == types.OCILayer:
		return types.DockerLayer
	}
	return layer
}
