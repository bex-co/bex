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
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bex-co/bex/lego/operator/internal/registry"
)

// OCI manifest annotations stamped on every native build (w35/m1080) so a
// later rollback can identify the exact base image and runtime line without
// changing the generated Dockerfile recipe.
const (
	OCIBaseNameAnnotation   = registry.OCIBaseNameAnnotation
	OCIBaseDigestAnnotation = registry.OCIBaseDigestAnnotation

	NativeRuntimeAnnotation         = "co.bex.native.runtime"
	NativeLineAnnotation            = "co.bex.native.line"
	NativeVersionAnnotation         = "co.bex.native.version"
	NativeExactAnnotation           = "co.bex.native.exact"
	NativePrimaryAnnotation         = "co.bex.native.primary"
	NativePrimaryArtifactAnnotation = "co.bex.native.primary-artifact"

	// NativeBaseAnnotationsFile is where prepare-native-build and
	// resolve-native-runtime leave the manifest annotations for buildkit.
	nativeBaseAnnotationsName = "base-annotations"
	NativeBaseAnnotationsFile = "/native/" + nativeBaseAnnotationsName
)

// nativeAnnotationValuePattern keeps every value safe for BuildKit's
// comma-separated `--output ...,annotation-manifest.k=v` syntax.
var nativeAnnotationValuePattern = regexp.MustCompile(`^[A-Za-z0-9._:/@-]+$`)

// splitPinnedImage splits a digest-pinned image reference into its name (with
// optional tag) and sha256 digest.
func splitPinnedImage(image string) (name, digest string, ok bool) {
	before, after, pinned := strings.Cut(strings.TrimSpace(image), "@")
	if !pinned || before == "" || strings.ContainsAny(before, " \t\r\n") || !registry.IsDigest(after) {
		return "", "", false
	}
	return before, after, true
}

// NativeBaseAnnotations builds the OCI manifest annotation map for a native build.
func NativeBaseAnnotations(runtime, line, version string, exact bool, baseImage, primaryImage, primaryArtifact string) map[string]string {
	baseName, baseDigest, ok := splitPinnedImage(baseImage)
	if !ok {
		return nil
	}
	anns := map[string]string{
		OCIBaseNameAnnotation:   baseName,
		OCIBaseDigestAnnotation: baseDigest,
	}
	if runtime != "" {
		anns[NativeRuntimeAnnotation] = runtime
	}
	if line != "" {
		anns[NativeLineAnnotation] = line
	}
	if version != "" {
		anns[NativeVersionAnnotation] = version
	}
	if exact {
		anns[NativeExactAnnotation] = strconv.FormatBool(exact)
	}
	if primaryImage != "" && primaryImage != baseImage {
		if _, _, pinned := splitPinnedImage(primaryImage); pinned {
			anns[NativePrimaryAnnotation] = primaryImage
		}
	}
	if primaryArtifact != "" && primaryArtifact != baseImage {
		if _, _, pinned := splitPinnedImage(primaryArtifact); pinned {
			anns[NativePrimaryArtifactAnnotation] = primaryArtifact
		}
	}
	return anns
}

// DefaultNativeBaseAnnotations returns the manifest annotations for a native
// build's default toolchain line before the resolve phase runs (used directly
// when NativeResolverImage is unset, and overwritten by native-resolve otherwise).
func DefaultNativeBaseAnnotations(o Options) map[string]string {
	if _, carried := nativeStaticCarrier(o); carried {
		return nil // the image is busybox and the site, on no toolchain base
	}
	runtime := nativeRuntime(o)
	tc, ok := nativeToolchains[runtime]
	if !ok {
		return nil
	}
	line, ok := tc.find(tc.defaultLine)
	if !ok {
		return nil
	}
	return NativeBaseAnnotations(runtime, line.line, line.version, false, line.image, "", "")
}

// FormatNativeBaseAnnotations encodes anns as sorted key=value lines suitable
// for NativeBaseAnnotationsFile. Invalid keys or values are refused rather than
// spliced into BuildKit's comma-separated --output option.
func FormatNativeBaseAnnotations(anns map[string]string) (string, error) {
	if len(anns) == 0 {
		return "", nil
	}
	keys := make([]string, 0, len(anns))
	for k := range anns {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	for _, k := range keys {
		v := anns[k]
		if !nativeAnnotationValuePattern.MatchString(k) || !nativeAnnotationValuePattern.MatchString(v) {
			return "", fmt.Errorf("invalid native base annotation %q=%q", k, v)
		}
		fmt.Fprintf(&b, "%s=%s\n", k, v)
	}
	return b.String(), nil
}

// writeNativeBaseAnnotations persists the resolved base annotations alongside
// dockerfilePath so buildkit stamps them on the exported OCI manifest. A
// static carrier's image is on no toolchain base, so it names none.
func writeNativeBaseAnnotations(dockerfilePath, runtime string, reviewed, choice NativeChoice, carrier bool) error {
	dest := filepath.Join(filepath.Dir(dockerfilePath), nativeBaseAnnotationsName)
	if carrier {
		return os.WriteFile(dest, nil, 0o600)
	}
	baseImage := choice.Image
	primary, primaryArtifact := "", ""
	if nativeCommonBase != "" {
		baseImage = nativeCommonBase
		primary = choice.Image
		primaryArtifact = cmp.Or(choice.primaryImage, choice.Image)
	}
	version := cmp.Or(choice.Exact, choice.lineVersion, choice.Line)
	exact := choice.Exact != "" || choice.unreviewed
	anns := NativeBaseAnnotations(runtime, reviewed.Line, version, exact, baseImage, primary, primaryArtifact)
	content, err := FormatNativeBaseAnnotations(anns)
	if err != nil {
		return err
	}
	return os.WriteFile(dest, []byte(content), 0o600)
}

// NativeBaseRef is one known native base image in bex's catalog.
type NativeBaseRef struct {
	Runtime  string
	Line     string
	Version  string
	Exact    bool
	Common   bool
	Image    string // pinned reference (<name>@sha256:...)
	Upstream string // upstream official ref when Image is a nativeRuntimeArtifacts donor
}

// KnownNativeBases returns every native base image this build package knows:
// the common Bookworm base, every reviewed toolchain line, and every patched
// runtime donor (plus its upstream key) in nativeRuntimeArtifacts.
func KnownNativeBases() []NativeBaseRef {
	var out []NativeBaseRef
	seen := map[string]bool{}
	add := func(ref NativeBaseRef) {
		if ref.Image == "" || seen[ref.Image] {
			return
		}
		seen[ref.Image] = true
		out = append(out, ref)
	}
	if nativeCommonBase != "" {
		add(NativeBaseRef{Common: true, Image: nativeCommonBase})
	}
	runtimes := make([]string, 0, len(nativeToolchains))
	for r := range nativeToolchains {
		runtimes = append(runtimes, r)
	}
	slices.Sort(runtimes)
	for _, rt := range runtimes {
		tc := nativeToolchains[rt]
		for _, l := range tc.lines {
			add(NativeBaseRef{
				Runtime: rt,
				Line:    l.line,
				Version: l.version,
				Image:   l.image,
			})
			if donor, ok := nativeRuntimeArtifacts[l.image]; ok {
				add(NativeBaseRef{
					Runtime:  rt,
					Line:     l.line,
					Version:  l.version,
					Image:    donor,
					Upstream: l.image,
				})
			}
		}
	}
	// Exact-version donors (such as Node 24.14.1 and 24.21.0) that are not a
	// reviewed line's current image.
	keys := make([]string, 0, len(nativeRuntimeArtifacts))
	for k := range nativeRuntimeArtifacts {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, upstream := range keys {
		rt, line, ver := inferRuntimeFromImageRef(upstream)
		add(NativeBaseRef{
			Runtime: rt,
			Line:    line,
			Version: ver,
			Exact:   true,
			Image:   upstream,
		})
		add(NativeBaseRef{
			Runtime:  rt,
			Line:     line,
			Version:  ver,
			Exact:    true,
			Image:    nativeRuntimeArtifacts[upstream],
			Upstream: upstream,
		})
	}
	return out
}

// IdentifiedNativeBase describes the base image and layer boundaries of an
// existing native build image, identified either from its OCI manifest
// annotations or by matching bottom layers against known native bases.
type IdentifiedNativeBase struct {
	Runtime         string
	Line            string
	Version         string
	Exact           bool
	CommonBase      bool
	BaseName        string
	BaseDigest      string
	Primary         string
	PrimaryArtifact string
	BaseLayerCount  int
	BaseHistoryLen  int
	AppLayerStart   int
	PrimaryLayerIdx int
	BrotliLayerIdx  int
	IdentifiedBy    string // "annotation" or "layer-match"
}

// BaseRef returns the pinned base image reference (<name>@<digest>).
func (b IdentifiedNativeBase) BaseRef() string {
	if b.BaseName == "" || b.BaseDigest == "" {
		return ""
	}
	return b.BaseName + "@" + b.BaseDigest
}

// IdentifyNativeBase identifies the base image and layer boundary of target.
// New builds are identified from their OCI manifest annotations and boundary
// label; older builds are identified by matching their bottom layers against
// knownBaseDetails (keyed by pinned image ref or digest), only when the image
// carries a bex native-build signature so Docker builds return false.
func IdentifyNativeBase(target registry.ImageDetail, knownBaseDetails map[string]registry.ImageDetail, extraKnown ...NativeBaseRef) (IdentifiedNativeBase, bool) {
	if id, ok := identifyFromAnnotations(target, knownBaseDetails); ok {
		return id, true
	}
	return identifyByBottomLayers(target, knownBaseDetails, extraKnown)
}

func identifyFromAnnotations(target registry.ImageDetail, knownBaseDetails map[string]registry.ImageDetail) (IdentifiedNativeBase, bool) {
	baseName := strings.TrimSpace(target.Annotations[OCIBaseNameAnnotation])
	baseDigest := strings.TrimSpace(target.Annotations[OCIBaseDigestAnnotation])
	runtime := strings.TrimSpace(target.Annotations[NativeRuntimeAnnotation])
	if baseName == "" || !registry.IsDigest(baseDigest) || runtime == "" {
		return IdentifiedNativeBase{}, false
	}
	baseRef := baseName + "@" + baseDigest
	id := IdentifiedNativeBase{
		Runtime:         runtime,
		Line:            strings.TrimSpace(target.Annotations[NativeLineAnnotation]),
		Version:         strings.TrimSpace(target.Annotations[NativeVersionAnnotation]),
		Exact:           func() bool { v, _ := strconv.ParseBool(target.Annotations[NativeExactAnnotation]); return v }(),
		BaseName:        baseName,
		BaseDigest:      baseDigest,
		Primary:         strings.TrimSpace(target.Annotations[NativePrimaryAnnotation]),
		PrimaryArtifact: strings.TrimSpace(target.Annotations[NativePrimaryArtifactAnnotation]),
		AppLayerStart:   -1,
		PrimaryLayerIdx: -1,
		BrotliLayerIdx:  -1,
		IdentifiedBy:    "annotation",
	}
	if commonName, _, ok := splitPinnedImage(nativeCommonBase); ok && baseName == commonName {
		id.CommonBase = true
	} else if id.Primary != "" || id.PrimaryArtifact != "" {
		id.CommonBase = true
	}
	if baseDetail, ok := lookupBaseDetail(knownBaseDetails, baseRef, baseDigest); ok && matchesBottomLayers(target, baseDetail) {
		id.BaseLayerCount = len(baseDetail.Layers)
		id.BaseHistoryLen = baseHistoryLength(target.History, len(baseDetail.Layers), len(baseDetail.History))
	} else if layers, histLen, found := nativePostBaseBoundary(target.History, id.CommonBase); found && layers > 0 && layers <= len(target.Layers) {
		id.BaseLayerCount = layers
		id.BaseHistoryLen = histLen
	} else {
		return IdentifiedNativeBase{}, false
	}
	populateLayerIndices(&id, target.History)
	return id, true
}

func identifyByBottomLayers(target registry.ImageDetail, knownBaseDetails map[string]registry.ImageDetail, extraKnown []NativeBaseRef) (IdentifiedNativeBase, bool) {
	if !hasNativeBuildSignature(target) {
		return IdentifiedNativeBase{}, false
	}
	catalog := append(KnownNativeBases(), extraKnown...)
	var (
		bestRef    NativeBaseRef
		bestDetail registry.ImageDetail
		bestLayers int
	)
	for _, ref := range catalog {
		_, digest, ok := splitPinnedImage(ref.Image)
		if !ok {
			continue
		}
		baseDetail, ok := lookupBaseDetail(knownBaseDetails, ref.Image, digest)
		if !ok || len(baseDetail.Layers) == 0 || len(baseDetail.Layers) <= bestLayers {
			continue
		}
		if matchesBottomLayers(target, baseDetail) {
			bestRef = ref
			bestDetail = baseDetail
			bestLayers = len(baseDetail.Layers)
		}
	}
	if bestLayers == 0 {
		return IdentifiedNativeBase{}, false
	}
	baseName, baseDigest, _ := splitPinnedImage(bestRef.Image)
	histLen := baseHistoryLength(target.History, bestLayers, len(bestDetail.History))
	id := IdentifiedNativeBase{
		Runtime:         bestRef.Runtime,
		Line:            bestRef.Line,
		Version:         bestRef.Version,
		Exact:           bestRef.Exact,
		CommonBase:      bestRef.Common,
		BaseName:        baseName,
		BaseDigest:      baseDigest,
		BaseLayerCount:  bestLayers,
		BaseHistoryLen:  histLen,
		AppLayerStart:   bestLayers,
		PrimaryLayerIdx: -1,
		BrotliLayerIdx:  -1,
		IdentifiedBy:    "layer-match",
	}
	populateLayerIndices(&id, target.History)
	if id.CommonBase {
		primaryFromHistory := extractCommonPrimaryRef(target.History, histLen)
		if primaryFromHistory != "" {
			id.PrimaryArtifact = primaryFromHistory
			id.Primary = upstreamForArtifact(primaryFromHistory)
		}
		inferRuntimeInto(&id, target.Env)
	} else if bestRef.Upstream != "" {
		id.Primary = bestRef.Upstream
		id.PrimaryArtifact = bestRef.Image
	}
	return id, true
}

func populateLayerIndices(id *IdentifiedNativeBase, history []registry.HistoryEntry) {
	if copyIdx := findHistoryLayerIndex(history, id.BaseHistoryLen, func(createdBy string) bool {
		return strings.Contains(createdBy, nativeSourceCopyLine) || strings.Contains(createdBy, nativeSourceAddLine)
	}); copyIdx >= id.BaseLayerCount {
		id.AppLayerStart = copyIdx
	} else {
		id.AppLayerStart = id.BaseLayerCount
	}
	if id.CommonBase {
		id.PrimaryLayerIdx, id.BrotliLayerIdx = findCommonPrimaryLayers(history, id.BaseHistoryLen, id.AppLayerStart)
	}
}

// hasNativeBuildSignature distinguishes a bex-generated native image from a
// customer Dockerfile image (even one that also starts FROM node:24-bookworm).
func hasNativeBuildSignature(target registry.ImageDetail) bool {
	if v, _ := strconv.ParseBool(target.Labels[NativeInitAnnouncesLabel]); v {
		return true
	}
	if len(target.Entrypoint) == 1 && target.Entrypoint[0] == nativeInitPath {
		return true
	}
	for _, h := range target.History {
		if strings.Contains(h.CreatedBy, nativeEnvLoaderPath) ||
			strings.Contains(h.CreatedBy, "bex-native-env-rev=") ||
			strings.Contains(h.CreatedBy, "/opt/bex-primary-os-release") {
			return true
		}
	}
	return false
}

func lookupBaseDetail(known map[string]registry.ImageDetail, ref, digest string) (registry.ImageDetail, bool) {
	if len(known) == 0 {
		return registry.ImageDetail{}, false
	}
	if d, ok := known[ref]; ok {
		return d, true
	}
	if d, ok := known[digest]; ok {
		return d, true
	}
	return registry.ImageDetail{}, false
}

// matchesBottomLayers reports whether target's bottom layers equal base's
// layers. DiffIDs are preferred because they survive gzip/zstd recompression;
// compressed layer digests serve as fallback when DiffIDs are absent.
func matchesBottomLayers(target, base registry.ImageDetail) bool {
	if len(base.Layers) == 0 || len(target.Layers) < len(base.Layers) {
		return false
	}
	if len(base.DiffIDs) == len(base.Layers) && len(target.DiffIDs) >= len(base.DiffIDs) {
		return slices.Equal(target.DiffIDs[:len(base.DiffIDs)], base.DiffIDs)
	}
	for i, bl := range base.Layers {
		if target.Layers[i].Digest != bl.Digest {
			return false
		}
	}
	return true
}

// nativePostBaseBoundary finds the first bex-generated Dockerfile instruction
// after FROM in config.History so an annotated native build still knows its
// exact base layer count even when the old base manifest is no longer reachable.
func nativePostBaseBoundary(history []registry.HistoryEntry, commonBase bool) (layers, histIdx int, found bool) {
	for i, h := range history {
		if isNativePostBaseInstruction(h.CreatedBy, commonBase) {
			return layers, i, true
		}
		if !h.EmptyLayer {
			layers++
		}
	}
	return 0, 0, false
}

func isNativePostBaseInstruction(createdBy string, commonBase bool) bool {
	if strings.Contains(createdBy, "/opt/bex-primary-os-release") {
		return true
	}
	if commonBase {
		// On common-base images the very first post-FROM step is always
		// nativeCommonSourceGuard (/opt/bex-primary-os-release). Fall back to
		// primary /usr/local/ copy or app-level bex markers if a test builds a
		// trimmed common-base fixture.
		if strings.Contains(createdBy, "COPY") && strings.Contains(createdBy, "/usr/local/") {
			return true
		}
	}
	for _, marker := range []string{
		"mwader/static-ffmpeg",
		"/opt/bex/",
		"/opt/render/",
		nativeYarnDir,
		nativeInitPath,
		"COPY --link --from=oven/bun:",
		"COPY --link --from=ghcr.io/bex-co/hugo",
		"COPY --link --from=node:",
		"COPY --link --from=ruby:",
		"ENV GUNICORN_CMD_ARGS=",
		"ENV RAILS_ENV=production",
		"ENV MIX_ENV=prod",
		"ENV GO111MODULE=on",
		nativeSourceCopyLine,
		nativeSourceAddLine,
	} {
		if strings.Contains(createdBy, marker) {
			return true
		}
	}
	return false
}

// baseHistoryLength finds the history index separating baseLayerCount base
// layers from post-base instructions. When target's history starts with at
// least baseHistoryCount entries covering exactly baseLayerCount non-empty
// layers, baseHistoryCount is returned directly so trailing base ENV/CMD
// empty-layer entries stay with the base.
func baseHistoryLength(history []registry.HistoryEntry, baseLayerCount, baseHistoryCount int) int {
	if baseHistoryCount > 0 && baseHistoryCount <= len(history) {
		nonEmpty := 0
		for _, h := range history[:baseHistoryCount] {
			if !h.EmptyLayer {
				nonEmpty++
			}
		}
		if nonEmpty == baseLayerCount {
			return baseHistoryCount
		}
	}
	nonEmpty := 0
	for i, h := range history {
		if !h.EmptyLayer {
			nonEmpty++
			if nonEmpty == baseLayerCount {
				return i + 1
			}
		}
	}
	return len(history)
}

func findHistoryLayerIndex(history []registry.HistoryEntry, startHistIdx int, match func(string) bool) int {
	layerIdx := 0
	for i, h := range history {
		if h.EmptyLayer {
			continue
		}
		if i >= startHistIdx && match(h.CreatedBy) {
			return layerIdx
		}
		layerIdx++
	}
	return -1
}

// findCommonPrimaryLayers locates the `/usr/local/` COPY --link layer and the
// optional `/usr/share/bex-node-brotli` COPY --link layer inserted by
// applyNativeCommonBase between the common base and app layers.
func findCommonPrimaryLayers(history []registry.HistoryEntry, startHistIdx, appLayerStart int) (primaryIdx, brotliIdx int) {
	primaryIdx, brotliIdx = -1, -1
	layerIdx := 0
	for i, h := range history {
		if h.EmptyLayer {
			continue
		}
		if i >= startHistIdx && (appLayerStart < 0 || layerIdx < appLayerStart) {
			if primaryIdx < 0 && strings.Contains(h.CreatedBy, "COPY") && strings.Contains(h.CreatedBy, "/usr/local/") {
				primaryIdx = layerIdx
			}
			if brotliIdx < 0 && strings.Contains(h.CreatedBy, "COPY") && strings.Contains(h.CreatedBy, "/usr/share/bex-node-brotli") {
				brotliIdx = layerIdx
			}
		}
		layerIdx++
	}
	return primaryIdx, brotliIdx
}

var copyFromRefPattern = regexp.MustCompile(`--from=(\S+)\s+/usr/local/\s+/usr/local/`)

func extractCommonPrimaryRef(history []registry.HistoryEntry, startHistIdx int) string {
	for i := startHistIdx; i < len(history); i++ {
		if m := copyFromRefPattern.FindStringSubmatch(history[i].CreatedBy); m != nil {
			if _, _, pinned := splitPinnedImage(m[1]); pinned {
				return m[1]
			}
		}
	}
	return ""
}

func upstreamForArtifact(artifact string) string {
	for upstream, donor := range nativeRuntimeArtifacts {
		if donor == artifact {
			return upstream
		}
	}
	return artifact
}

func inferRuntimeFromImageRef(image string) (runtime, line, version string) {
	ref, _, _ := strings.Cut(image, "@")
	repo, tag, ok := strings.Cut(ref, ":")
	if !ok {
		return "", "", ""
	}
	repo = strings.TrimPrefix(repo, "library/")
	switch repo {
	case "node":
		runtime = nativeNodeRuntime
	case "python":
		runtime = nativePythonRuntime
	case "ruby":
		runtime = nativeRubyRuntime
	case "golang":
		runtime = "go"
	case "rust":
		runtime = nativeRustRuntime
	case "elixir":
		runtime = nativeElixirRuntime
	default:
		return "", "", ""
	}
	ver, _, _ := strings.Cut(tag, "-")
	parts := strings.Split(ver, ".")
	if len(parts) == 3 {
		version = ver
		line = lineFromVersion(runtime, ver)
	} else {
		line = ver
	}
	return runtime, line, version
}

func lineFromVersion(runtime, version string) string {
	parts := strings.Split(version, ".")
	switch runtime {
	case nativeNodeRuntime, nativeRustRuntime:
		return parts[0]
	default:
		if len(parts) >= 2 {
			return parts[0] + "." + parts[1]
		}
		return ""
	}
}

func inferRuntimeInto(id *IdentifiedNativeBase, env []string) {
	if id.Primary != "" && id.Runtime == "" {
		rt, line, ver := inferRuntimeFromImageRef(id.Primary)
		id.Runtime, id.Line, id.Version = rt, line, ver
		if ver != "" {
			if tc, ok := nativeToolchains[rt]; ok {
				if l, ok := tc.find(line); !ok || l.version != ver {
					id.Exact = true
				}
			}
		}
	}
	if id.Runtime == "" {
		envMap := make(map[string]string, len(env))
		for _, e := range env {
			if k, v, ok := strings.Cut(e, "="); ok {
				envMap[k] = v
			}
		}
		switch {
		case envMap["NODE_VERSION"] != "":
			id.Runtime, id.Version = nativeNodeRuntime, envMap["NODE_VERSION"]
		case envMap["PYTHON_VERSION"] != "":
			id.Runtime, id.Version = nativePythonRuntime, envMap["PYTHON_VERSION"]
		case envMap["RUBY_VERSION"] != "":
			id.Runtime, id.Version = nativeRubyRuntime, envMap["RUBY_VERSION"]
		case envMap["GOLANG_VERSION"] != "":
			id.Runtime, id.Version = "go", envMap["GOLANG_VERSION"]
		case envMap["RUST_VERSION"] != "":
			id.Runtime, id.Version = nativeRustRuntime, envMap["RUST_VERSION"]
		case envMap["ELIXIR_VERSION"] != "":
			id.Runtime, id.Version = nativeElixirRuntime, strings.TrimPrefix(envMap["ELIXIR_VERSION"], "v")
		}
	}
	if id.Line == "" && id.Version != "" {
		id.Line = lineFromVersion(id.Runtime, id.Version)
	}
}
