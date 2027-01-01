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
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/operator/internal/registry"
)

// RebaseReason constants classify the outcome of a native rollback base check.
const (
	RebaseReasonRebased        = "rebased"
	RebaseReasonAlreadyCurrent = "already_current"
	RebaseReasonUnknownBase    = "unknown_base"
	RebaseReasonNoCurrentBase  = "no_current_base"
	RebaseReasonFallbackError  = "fallback_error"
)

// CurrentNativeTarget describes the current native runtime base that an
// identified native build should run on during a rollback.
type CurrentNativeTarget struct {
	RuntimeLabel     string
	BaseImage        string // current FROM base (nativeCommonBase or direct toolchain image)
	PrimaryImage     string // current primary upstream image (common-base builds)
	PrimaryArtifact  string // current primary donor or upstream image (common-base builds)
	Version          string // current version on this line
	BaseChanged      bool
	PrimaryChanged   bool
	CanSwapPrimary   bool
	CannotSwapReason string
}

// CurrentNativeBase resolves today's native base for id within the same
// language version/line. Exact-pinned builds keep their exact runtime version
// (updating only the common OS base or a patched donor for that exact upstream
// identity); reviewed lines follow their line's current pinned image.
// ok is false when bex no longer ships a current base for id's runtime/version,
// in which case reason is a tenant-safe explanation.
func CurrentNativeBase(id IdentifiedNativeBase) (target CurrentNativeTarget, reason string, ok bool) {
	tc, hasRuntime := nativeToolchains[id.Runtime]
	if !hasRuntime {
		label := cmp.Or(id.Runtime, "this runtime")
		return CurrentNativeTarget{}, "no current runtime base for " + label, false
	}
	if id.CommonBase {
		if nativeCommonBase == "" {
			return CurrentNativeTarget{}, "no current common runtime base is configured", false
		}
		target.BaseImage = nativeCommonBase
		target.BaseChanged = id.BaseRef() != nativeCommonBase

		if id.Exact {
			target.Version = cmp.Or(id.Version, id.Line)
			target.RuntimeLabel = nativeRuntimeLabel(id.Runtime, target.Version, id.Line)
			target.PrimaryImage = id.Primary
			currentPrimary := cmp.Or(id.PrimaryArtifact, id.Primary)
			if donor, hasDonor := nativeRuntimeArtifacts[id.Primary]; hasDonor {
				target.PrimaryArtifact = donor
				if currentPrimary != "" && currentPrimary != donor {
					target.PrimaryChanged = true
					target.CanSwapPrimary = id.PrimaryLayerIdx >= 0
					if !target.CanSwapPrimary {
						target.CannotSwapReason = "could not locate primary runtime layer"
					}
				}
			} else {
				target.PrimaryArtifact = currentPrimary
			}
			return target, "", true
		}

		line, hasLine := tc.find(id.Line)
		if !hasLine {
			return CurrentNativeTarget{}, "no current runtime base for " + nativeRuntimeLabel(id.Runtime, id.Version, id.Line), false
		}
		target.Version = cmp.Or(line.version, line.line)
		target.RuntimeLabel = nativeRuntimeLabel(id.Runtime, target.Version, line.line)
		target.PrimaryImage = line.image
		target.PrimaryArtifact = cmp.Or(nativeRuntimeArtifacts[line.image], line.image)

		currentPrimary := cmp.Or(id.PrimaryArtifact, id.Primary)
		// An Elixir build's /usr/local/ is not its official image's: it is an
		// Erlang compiled for the common base, by bex or in the build itself,
		// with Elixir copied onto it. The official image it was built from says
		// whether it is current, and swapping /usr/local/ is unsafe. A Bookworm
		// line's build took that image whole until w8-routine/634, and names it
		// as its artifact too.
		compiledErlang := id.Runtime == nativeElixirRuntime && (line.debian != commonDebian || id.PrimaryArtifact != id.Primary)
		if compiledErlang {
			currentPrimary = id.Primary
		}
		if currentPrimary != "" && currentPrimary != target.PrimaryArtifact {
			target.PrimaryChanged = true
			if compiledErlang {
				target.CanSwapPrimary = false
				target.CannotSwapReason = fmt.Sprintf("%s runtime update requires a fresh build", target.RuntimeLabel)
			} else if id.PrimaryLayerIdx < 0 {
				target.CanSwapPrimary = false
				target.CannotSwapReason = "could not locate primary runtime layer"
			} else {
				target.CanSwapPrimary = true
			}
		}
		return target, "", true
	}

	// Direct-FROM (non-common-base) build.
	if id.Exact {
		target.Version = cmp.Or(id.Version, id.Line)
		target.RuntimeLabel = nativeRuntimeLabel(id.Runtime, target.Version, id.Line)
		target.BaseImage = id.BaseRef()
		target.BaseChanged = false
		return target, "", true
	}
	line, hasLine := tc.find(id.Line)
	if !hasLine {
		return CurrentNativeTarget{}, "no current runtime base for " + nativeRuntimeLabel(id.Runtime, id.Version, id.Line), false
	}
	target.Version = cmp.Or(line.version, line.line)
	target.RuntimeLabel = nativeRuntimeLabel(id.Runtime, target.Version, line.line)
	target.BaseImage = line.image
	target.BaseChanged = id.BaseRef() != line.image
	return target, "", true
}

func nativeRuntimeLabel(runtime, version, line string) string {
	label := runtime
	if tc, ok := nativeToolchains[runtime]; ok && tc.label != "" {
		label = tc.label
	}
	ver := cmp.Or(version, line)
	if ver == "" {
		return label
	}
	if label == "" {
		return ver
	}
	return label + " " + ver
}

func runtimeVersionEnvKeys(runtime string) []string {
	switch runtime {
	case nativeNodeRuntime:
		return []string{"NODE_VERSION", "YARN_VERSION"}
	case nativePythonRuntime:
		return []string{"PYTHON_VERSION", "PYTHON_SHA256"}
	case nativeRubyRuntime:
		return []string{"RUBY_VERSION", "RUBY_DOWNLOAD_SHA256"}
	case "go":
		return []string{"GOLANG_VERSION"}
	case nativeRustRuntime:
		return []string{"RUST_VERSION"}
	case nativeElixirRuntime:
		return []string{"ELIXIR_VERSION", "OTP_VERSION"}
	default:
		return nil
	}
}

// RebaseNativeOptions configures NativeRollbackRebase.
type RebaseNativeOptions struct {
	TargetImage        string
	DestTag            string
	PlatformHTTPClient *http.Client
	PlatformAuth       string
	ExternalHTTPClient *http.Client
	ExternalAuthFor    func(host string) string
	Platform           *registry.Platform
	ExtraKnownBases    []NativeBaseRef
}

// RebaseNativeResult is the outcome of attempting to rebase a native rollback
// target onto bex's current native runtime base. Image is always a runnable
// image reference (either the newly pushed rebased image or TargetImage on
// fallback).
type RebaseNativeResult struct {
	Image   string
	Digest  string
	Applied bool
	Reason  string
	Note    string
	Err     error // non-nil only for operator logging when falling back on error
}

// NativeRollbackRebase inspects TargetImage in the platform registry, checks
// whether bex ships a newer base for its native runtime version, and if so
// rebases the target's post-base/app layers onto that current base without
// running a build Job or modifying the target deploy's stored artifact.
// When the swap cannot apply (unknown base, already current, missing current
// base, or transient/rebase error), it returns TargetImage unchanged with a
// tenant-safe deploy-log Note explaining what ran.
func NativeRollbackRebase(ctx context.Context, opts RebaseNativeOptions) RebaseNativeResult {
	targetHost, targetRepo, targetTag, targetDigest, ok := registry.ParseImageRef(opts.TargetImage)
	fallback := func(reason, note string, err error) RebaseNativeResult {
		return RebaseNativeResult{
			Image:   opts.TargetImage,
			Digest:  targetDigest,
			Applied: false,
			Reason:  reason,
			Note:    note,
			Err:     err,
		}
	}
	if !ok {
		return fallback(RebaseReasonFallbackError,
			"Keeping target deploy's original image for rollback: could not update native runtime base",
			fmt.Errorf("parse target image %q", opts.TargetImage))
	}
	targetRef := cmp.Or(targetDigest, targetTag)

	var (
		targetDetail registry.ImageDetail
		err          error
	)
	if opts.Platform != nil {
		targetDetail, err = registry.ReadImageDetailForPlatform(ctx, opts.PlatformHTTPClient, targetHost, targetRepo, targetRef, opts.PlatformAuth, *opts.Platform)
	} else {
		targetDetail, err = registry.ReadImageDetail(ctx, opts.PlatformHTTPClient, targetHost, targetRepo, targetRef, opts.PlatformAuth)
	}
	if err != nil {
		return fallback(RebaseReasonFallbackError,
			"Keeping target deploy's original image for rollback: could not update native runtime base",
			fmt.Errorf("read target image detail: %w", err))
	}
	targetPlatform := registry.Platform{OS: targetDetail.OS, Architecture: targetDetail.Architecture}

	extClientFor := func(host string) (*http.Client, string) {
		if strings.EqualFold(registry.NormalizeBase(host), registry.NormalizeBase(targetHost)) {
			return opts.PlatformHTTPClient, opts.PlatformAuth
		}
		auth := ""
		if opts.ExternalAuthFor != nil {
			auth = opts.ExternalAuthFor(host)
		}
		return cmp.Or(opts.ExternalHTTPClient, opts.PlatformHTTPClient), auth
	}

	readExternal := func(imageRef string) (registry.ImageSource, registry.ImageDetail, error) {
		host, repo, tag, digest, parsed := registry.ParseImageRef(copyOfImage(imageRef))
		if !parsed {
			return registry.ImageSource{}, registry.ImageDetail{}, fmt.Errorf("invalid base image ref %q", imageRef)
		}
		ref := cmp.Or(digest, tag)
		client, auth := extClientFor(host)
		detail, err := registry.ReadImageDetailForPlatform(ctx, client, host, repo, ref, auth, targetPlatform)
		if err != nil {
			return registry.ImageSource{}, registry.ImageDetail{}, err
		}
		return registry.ImageSource{
			HTTPClient:    client,
			RegistryHost:  host,
			Repo:          repo,
			Reference:     ref,
			Authorization: auth,
		}, detail, nil
	}

	knownDetails := map[string]registry.ImageDetail{}
	id, identified := identifyRollbackBase(targetDetail, knownDetails, opts.ExtraKnownBases, readExternal)
	if !identified {
		return fallback(RebaseReasonUnknownBase,
			"Keeping target deploy's original image for rollback: native runtime base could not be identified",
			nil)
	}

	current, noCurrentReason, hasCurrent := CurrentNativeBase(id)
	if !hasCurrent {
		return fallback(RebaseReasonNoCurrentBase,
			"Keeping target deploy's original image for rollback: "+noCurrentReason,
			nil)
	}
	if !current.BaseChanged && !current.PrimaryChanged {
		return RebaseNativeResult{
			Image:   opts.TargetImage,
			Digest:  cmp.Or(targetDigest, targetDetail.Digest),
			Applied: false,
			Reason:  RebaseReasonAlreadyCurrent,
			Note:    fmt.Sprintf("Running rollback on target's %s runtime base (already current)", current.RuntimeLabel),
		}
	}
	if current.PrimaryChanged && !current.CanSwapPrimary {
		return fallback(RebaseReasonNoCurrentBase,
			"Keeping target deploy's original image for rollback: "+cmp.Or(current.CannotSwapReason, "primary runtime layer could not be updated"),
			nil)
	}

	rebaseOpts, err := buildNativeRebaseOptions(opts, targetHost, targetRepo, targetDetail, knownDetails, id, current, readExternal)
	if err != nil {
		return fallback(RebaseReasonFallbackError,
			"Keeping target deploy's original image for rollback: could not update native runtime base",
			err)
	}

	newDigest, err := registry.RebaseImage(ctx, rebaseOpts)
	if err != nil {
		return fallback(RebaseReasonFallbackError,
			"Keeping target deploy's original image for rollback: could not update native runtime base",
			fmt.Errorf("rebase image: %w", err))
	}

	rebasedRef := fmt.Sprintf("%s/%s:%s@%s", targetHost, targetRepo, opts.DestTag, newDigest)
	return RebaseNativeResult{
		Image:   rebasedRef,
		Digest:  newDigest,
		Applied: true,
		Reason:  RebaseReasonRebased,
		Note:    fmt.Sprintf("Using current %s runtime base for rollback", current.RuntimeLabel),
	}
}

type externalImageReader func(imageRef string) (registry.ImageSource, registry.ImageDetail, error)

func identifyRollbackBase(
	targetDetail registry.ImageDetail,
	knownDetails map[string]registry.ImageDetail,
	extraKnown []NativeBaseRef,
	readExternal externalImageReader,
) (IdentifiedNativeBase, bool) {
	// Identify from manifest annotations + history boundary first without
	// making any upstream registry call, so already-current and unsupported-line
	// rollbacks pay zero external round-trips.
	if id, ok := IdentifyNativeBase(targetDetail, knownDetails, extraKnown...); ok {
		return id, true
	}
	if baseName, baseDigest := strings.TrimSpace(targetDetail.Annotations[OCIBaseNameAnnotation]), strings.TrimSpace(targetDetail.Annotations[OCIBaseDigestAnnotation]); baseName != "" && registry.IsDigest(baseDigest) {
		oldRef := baseName + "@" + baseDigest
		if _, detail, err := readExternal(oldRef); err == nil {
			knownDetails[oldRef] = detail
			if id, ok := IdentifyNativeBase(targetDetail, knownDetails, extraKnown...); ok {
				return id, true
			}
		}
	}
	if !hasNativeBuildSignature(targetDetail) {
		return IdentifiedNativeBase{}, false
	}
	for _, candidate := range candidateLegacyBases(targetDetail, extraKnown) {
		if _, already := knownDetails[candidate.Image]; already {
			continue
		}
		_, detail, err := readExternal(candidate.Image)
		if err != nil || !matchesBottomLayers(targetDetail, detail) {
			continue
		}
		knownDetails[candidate.Image] = detail
		if id, ok := identifyByBottomLayers(targetDetail, knownDetails, extraKnown); ok {
			return id, true
		}
	}
	return IdentifiedNativeBase{}, false
}

func buildNativeRebaseOptions(
	opts RebaseNativeOptions,
	targetHost, targetRepo string,
	targetDetail registry.ImageDetail,
	knownDetails map[string]registry.ImageDetail,
	id IdentifiedNativeBase,
	current CurrentNativeTarget,
	readExternal externalImageReader,
) (registry.RebaseOptions, error) {
	// Only fetch the old base manifest when swapping base layers (and not
	// already loaded) so OldBaseEnv and bottom-layer counts are verified.
	if current.BaseChanged {
		if oldRef := id.BaseRef(); oldRef != "" {
			if _, loaded := lookupBaseDetail(knownDetails, oldRef, id.BaseDigest); !loaded {
				if _, detail, err := readExternal(oldRef); err == nil {
					knownDetails[oldRef] = detail
					if verified, ok := IdentifyNativeBase(targetDetail, knownDetails, opts.ExtraKnownBases...); ok {
						id = verified
					}
				}
			}
		}
	}

	rebaseOpts := registry.RebaseOptions{
		Target:         targetDetail,
		SwapBase:       current.BaseChanged,
		BaseLayerCount: id.BaseLayerCount,
		BaseHistoryLen: id.BaseHistoryLen,
		DestHTTPClient: opts.PlatformHTTPClient,
		DestRegistry:   targetHost,
		DestRepo:       targetRepo,
		DestTag:        opts.DestTag,
		DestAuth:       opts.PlatformAuth,
		UpdateEnvKeys:  runtimeVersionEnvKeys(id.Runtime),
		Annotations: NativeBaseAnnotations(
			id.Runtime, id.Line, current.Version, id.Exact,
			current.BaseImage, current.PrimaryImage, current.PrimaryArtifact,
		),
	}
	if oldBase, ok := lookupBaseDetail(knownDetails, id.BaseRef(), id.BaseDigest); ok {
		rebaseOpts.OldBaseEnv = oldBase.Env
	}
	if current.BaseChanged {
		src, detail, err := readExternal(current.BaseImage)
		if err != nil {
			return registry.RebaseOptions{}, fmt.Errorf("read current base %s: %w", current.BaseImage, err)
		}
		rebaseOpts.NewBase = src
		rebaseOpts.NewBaseDetail = detail
	}
	if current.PrimaryChanged {
		src, detail, err := readExternal(current.PrimaryArtifact)
		if err != nil {
			return registry.RebaseOptions{}, fmt.Errorf("read current primary %s: %w", current.PrimaryArtifact, err)
		}
		rebaseOpts.PrimarySwap = &registry.PrimaryLayerSwap{
			LayerIndex:       id.PrimaryLayerIdx,
			BrotliLayerIndex: id.BrotliLayerIdx,
			NewPrimary:       src,
			NewPrimaryDetail: detail,
		}
	}
	return rebaseOpts, nil
}

// candidateLegacyBases orders the minimal set of known native bases likely to
// match an unannotated legacy native build.
func candidateLegacyBases(target registry.ImageDetail, extra []NativeBaseRef) []NativeBaseRef {
	all := append(KnownNativeBases(), extra...)
	usesCommon := slices.ContainsFunc(target.History, func(h registry.HistoryEntry) bool {
		return strings.Contains(h.CreatedBy, "/opt/bex-primary-os-release")
	})
	var hinted IdentifiedNativeBase
	inferRuntimeInto(&hinted, target.Env)

	var exactMatch, lineMatch, fallback []NativeBaseRef
	for _, ref := range all {
		if usesCommon {
			if ref.Common {
				exactMatch = append(exactMatch, ref)
			}
			continue
		}
		// Scratch runtime donors are only copied onto nativeCommonBase, never
		// used as direct-FROM base images.
		if ref.Common || ref.Upstream != "" {
			continue
		}
		if hinted.Runtime != "" && ref.Runtime != hinted.Runtime {
			continue
		}
		switch {
		case hinted.Version != "" && ref.Version == hinted.Version:
			exactMatch = append(exactMatch, ref)
		case hinted.Line != "" && ref.Line == hinted.Line:
			lineMatch = append(lineMatch, ref)
		default:
			fallback = append(fallback, ref)
		}
	}
	return slices.Concat(exactMatch, lineMatch, fallback)
}
