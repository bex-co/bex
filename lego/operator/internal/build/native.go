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
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Masterminds/semver/v3"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/types/toolchains"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// NativeEnvNoneRevision is the stable BuildKit cache key when a native build
// has no effective environment. It still appears in the generated Dockerfile so
// introducing the first env value cannot reuse a no-env cached RUN (w7/m87).
const NativeEnvNoneRevision = "none"

// nativeEnvRevisionPattern rejects anything that could break out of the
// quoted no-op shell token we embed in the generated Dockerfile. The revision
// is opaque platform metadata — never a secret value.
var nativeEnvRevisionPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]+$`)

// nativeSecretFilesDir is where a native build command reads the service's
// secret files — the same /etc/secrets path the runtime projection mounts, so a
// script shared by build and start finds them in both (docs/ADR013-secrets.md).
const nativeSecretFilesDir = "/etc/secrets"

// nativeFileNamePattern is the Kubernetes Secret key charset (and bex-api's
// ValidSecretFileName). A name is spliced into a Dockerfile mount flag, a
// buildctl --secret CSV value and the preparer's word-split list, so anything
// outside it — separators, quotes, whitespace, globs, slashes — is refused
// rather than escaped.
var nativeFileNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// validNativeFileName also refuses "." and ".." and the "..data"-style names a
// Secret volume reserves for its own atomic-swap bookkeeping.
func validNativeFileName(name string) bool {
	return nativeFileNamePattern.MatchString(name) && name != "." && !strings.HasPrefix(name, "..")
}

// nativeFileSecretID is the BuildKit secret id carrying the i-th (sorted) file.
// An index rather than the name keeps the id opaque and trivially CSV-safe.
func nativeFileSecretID(i int) string { return fmt.Sprintf("bex-file-%d", i) }

// buildkitMaxSecretSize is the most bytes buildctl hands BuildKit as one
// secret: its session store refuses a larger --secret source as "too big"
// (moby/buildkit session/secrets/secretsprovider MaxSecretSize, 500 KiB), and
// that check runs when buildctl starts, so one such file fails every build. A
// secret file may be 1 MiB (w4/m363), so a native build carries a larger file
// in parts of at most this size (w4/699).
const buildkitMaxSecretSize = 500 * 1024

// nativeFileParts is how many BuildKit secrets carry the named file: one up to
// buildkitMaxSecretSize, else as many parts of that size as its bytes need.
func nativeFileParts(o Options, name string) int {
	return max(1, (o.NativeFileSizes[name]+buildkitMaxSecretSize-1)/buildkitMaxSecretSize)
}

// nativeFileSecretIDs is the BuildKit secret ids carrying the i-th file, one
// per part in order: nativeFileSecretID for a file that fits one secret,
// bex-file-<i>-<part> for a split one.
func nativeFileSecretIDs(o Options, i int, name string) []string {
	parts := nativeFileParts(o, name)
	if parts == 1 {
		return []string{nativeFileSecretID(i)}
	}
	ids := make([]string, parts)
	for p := range ids {
		ids[p] = fmt.Sprintf("bex-file-%d-%d", i, p)
	}
	return ids
}

// nativeFilesSplit reports whether any secret file of the build is carried in
// parts. Only then does the build assemble /etc/secrets itself
// (nativeFileMounts); otherwise each file mounts there directly, as before.
func nativeFilesSplit(o Options) bool {
	for _, name := range o.NativeFiles {
		if nativeFileParts(o, name) > 1 {
			return true
		}
	}
	return false
}

// nativeFilePartsDir is where the preparer cuts a split file into parts
// (/native/file-parts/<name>/<p>), and nativeFilePartsMount where the build RUN
// mounts the parts of the i-th file (<mount>/<i>/<p>).
const (
	nativeFilePartsDir   = "/native/file-parts"
	nativeFilePartsMount = "/run/bex-files"
)

// nativeFileMounts is the build RUN's secret-file mount flags and, for a build
// that carries a file in parts, the loader lines that put each file back
// together. Without a split file, each file rides its own secret mount at
// /etc/secrets/<name>. With one, /etc/secrets is a tmpfs mount for this RUN
// only, every file's secrets mount under nativeFilePartsMount, and the loader
// concatenates each file's parts, in order, into /etc/secrets/<name> before the
// tenant's command runs: the bytes still never reach a layer, the image config
// or the build context (w4/699).
func nativeFileMounts(o Options) (mounts, assemble string) {
	var flags, lines strings.Builder
	split := nativeFilesSplit(o)
	if split {
		flags.WriteString(" --mount=type=tmpfs,target=" + nativeSecretFilesDir)
	}
	for i, name := range o.NativeFiles {
		if !split {
			fmt.Fprintf(&flags, " --mount=type=secret,id=%s,target=%s/%s,required=true",
				nativeFileSecretID(i), nativeSecretFilesDir, name)
			continue
		}
		lines.WriteString("cat")
		for p, id := range nativeFileSecretIDs(o, i, name) {
			target := fmt.Sprintf("%s/%d/%d", nativeFilePartsMount, i, p)
			fmt.Fprintf(&flags, " --mount=type=secret,id=%s,target=%s,required=true", id, target)
			lines.WriteString(" " + target)
		}
		fmt.Fprintf(&lines, " > %s/%s || exit 1\n", nativeSecretFilesDir, name)
	}
	return flags.String(), lines.String()
}

// nativePreparerImage is digest-pinned (codex round-7 F10 / the ADR055 F7
// digest-pinning deferral's highest-value pin): this initContainer mounts and
// reads the ENTIRE runtime-env secret bundle, so a retagged upstream busybox
// would exfiltrate every tenant build secret. The tag is kept readable for
// humans; the digest is the 1.37.0 multi-arch OCI index.
const (
	nativePreparerImage = "ghcr.io/bex-co/bex-cnb-run:busybox-1.37.0-5b0da975d434@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028"
	nativeNodeRuntime   = "node"
	nativePythonRuntime = "python"
	nativeRubyRuntime   = "ruby"
	nativeElixirRuntime = "elixir"
	nativeRustRuntime   = "rust"
	// nativeRubyGems is Render's BUNDLE_PATH and GEM_PATH, beside the source
	// tree.
	nativeRubyGems = "/opt/render/project/.gems"
	// nativeRubyGemHome is the selected Ruby's Gem.default_dir, resolved by
	// the Dockerfile frontend from the image's RUBY_VERSION (nativeBuildDefaults).
	nativeRubyGemHome = "/usr/local/lib/ruby/gems/${RUBY_VERSION%.*}.0"
	// Render's GOPATH, CARGO_HOME and RUSTUP_HOME (nativeBuildDefaults).
	nativeGoPath     = "/opt/render/project/go"
	nativeCargoHome  = "/opt/render/project/.cargo"
	nativeRustupHome = "/opt/render/project/.rustup"
)

// nativeToolchains is the reviewed set of toolchain lines a native build may
// run on (w8/m51, docs/ADR060 D7 addendum). Every image keeps a readable tag
// but pins its multi-arch manifest identity: patch upgrades are deliberate
// reviewed changes, and a registry retag cannot silently alter a privileged
// tenant build environment. Last-reviewed resolution times live in
// toolchain-freshness.json and must move with each digest. A build selects one
// line from the service's own version signal (nativeversion.go); nothing
// outside this table is ever pulled.
var nativeToolchains = map[string]nativeToolchain{
	// Any other Elixir release Elixir's compatibility table covers, from
	// Render's minimum 1.12.0 on, installs from hexpm's build on a compatible
	// Erlang/OTP (elixirOTP, w8/373).
	nativeElixirRuntime: {label: "Elixir", defaultLine: "1.18", anyRelease: nativeElixirAnyRelease, lines: []nativeLine{
		{line: "1.17", version: "1.17.3", otp: "27", image: "elixir:1.17@sha256:230d6d952c8fbae32161c5306f1bb4b20114ead71a2eefef48d27c14665c653a", debian: "bookworm"},
		{line: "1.18", version: "1.18.6", otp: "28", image: "elixir:1.18@sha256:655f4e816c97653eba05f9f87b66c004ea55819854d4924c86bfc5236199cb5e", debian: "trixie"},
		{line: "1.19", version: "1.19.7", otp: "28", image: "elixir:1.19@sha256:e251147697977aba16f633a32c46f9b34c9f473d583c5ba16ee926b77520f1f5", debian: "trixie"},
		{line: "1.20", version: "1.20.5", otp: "29", image: "elixir:1.20@sha256:236299437b11381a951b01fb245507e3cd183e387b06096184aef3ded823b854", debian: "trixie"},
	}},
	// Render offers no Go version selection for native services; neither does
	// bex. Render builds with Go's latest stable release, so this line tracks
	// it (w5/m144): the image sets GOTOOLCHAIN=local, so a go.mod declaring a
	// newer `go` than the line refuses to build. go-line-bump.yml moves the
	// line and its digest to each new stable Go release within hours, as
	// Render does within a day (w4/719). It rewrites this entry, so keep its
	// shape: one line, the default, tagged golang:<line>-bookworm.
	"go": {label: "Go", defaultLine: "1.27", lines: []nativeLine{
		{line: "1.27", image: "golang:1.27-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e"},
	}},
	// Any other Node release installs from its own official image, as Render
	// installs whatever node-version-alias resolves (w8/398, w8/401).
	nativeNodeRuntime: {label: "Node", defaultLine: "24", anyRelease: nativeNodeAnyRelease, released: nodeReleasedLines, lines: []nativeLine{
		{line: "14", version: "14.21.3", image: "node:14-bullseye@sha256:c0bff0d29a742f40650d5f0305dd581351c10954e6cb6676fc96f47590b9666e"},
		{line: "16", version: "16.20.2", image: "node:16-bookworm@sha256:73e677f85fbc56d22c817b4e5d7f72086c5343c0859f3bf8aaadab22aab29ce6"},
		{line: "18", version: "18.20.8", image: "node:18-bookworm@sha256:c6ae79e38498325db67193d391e6ec1d224d96c693a8a4d943498556716d3783"},
		{line: "20", version: "20.20.2", image: "node:20-bookworm@sha256:8f693eaa7e0a8e71560c9a82b55fd54c2ae920a2ba5d2cde28bac7d1c01c9ba5"},
		{line: "22", version: "22.24.0", image: "node:22-bookworm@sha256:9e8b1147e80ab337b0f2f41bfac690fea276ca07260da6131096cee403152d63"},
		{line: "24", version: "24.24.0", image: "node:24-bookworm@sha256:94e2ee3f505eff24c7ce2b866a6df9285f9652c42c9beefd1070ec3effc13e1f"},
		{line: "26", version: "26.15.1", image: "node:26-bookworm@sha256:46b1474ea201f33d5e7e48161021d9951de265d886ec0e638ebfb430ac3e84be"},
	}},
	// Python's table is shared with agent sessions (w4/m544): lego/types/toolchains.
	nativePythonRuntime: nativeToolchainOf(toolchains.Python),
	nativeRubyRuntime: {label: "Ruby", defaultLine: "3.4", lines: []nativeLine{
		{line: "3.0", version: "3.0.7", image: "ruby:3.0-bullseye@sha256:dcb8a8a6ee981f949da505cb9f4f15cde696e7bcb088955bc1f92f23a4cd7a72"},
		{line: "3.1", version: "3.1.7", image: "ruby:3.1-bookworm@sha256:91627f55e8969006aab67d15c92fb930500ff73948803da1330b8a853fecebb5"},
		{line: "3.2", version: "3.2.11", image: "ruby:3.2-bookworm@sha256:bf13a46a498fb4055d0e52495c351a2648c8bc8d41b473ee3f734041a74c7f56"},
		{line: "3.3", version: "3.3.14", image: "ruby:3.3-bookworm@sha256:20ffbb0a184b19ac2023651efbe8e838240a49339645fe7666fade23d644ae89"},
		{line: "3.4", version: "3.4.13", image: "ruby:3.4-bookworm@sha256:be3c89fc9dc7303d785963dee26b0ce14a871bd5e935b97574e7c28e0cdc69b8"},
		{line: "4.0", version: "4.0.10", image: "ruby:4.0-bookworm@sha256:24aa2a6ced93ea15c4aa8ac5b3da69b1858a89fddc8449c4e7e3c229e373aeae"},
		{line: "4.1", version: "4.1.0", image: "ruby:4.1-bookworm@sha256:effdf217300f6c0425982d51ec3ff2c531f26c24904a6a28f0dc0d7eed03b697"},
	}},
	// Rust stays one stable image: rustup inside it applies Render's own
	// RUSTUP_TOOLCHAIN / rust-toolchain signals itself. version is the image's
	// RUST_VERSION, which the default's log line names (w8/327). Render
	// defaults to the latest stable Rust, so rust-line-bump.yml moves version
	// and the digest to each new stable release within hours of the official
	// image carrying it (w3/m638). It rewrites this entry, so keep its shape:
	// one line "1", the default, on rust:1-bookworm.
	nativeRustRuntime: {label: "Rust", defaultLine: "1", lines: []nativeLine{
		{line: "1", version: "1.101.0", image: "rust:1-bookworm@sha256:2c873f08f668851095c2df73442a1a3097ba696d5a3ad46b05b52b69cf6b2e19"},
	}},
}

// nativeBun is the reviewed Bun companion a native build adds beside its
// primary toolchain when the service opts in (BUN_VERSION, .bun-version or a
// Bun lockfile; Render's Bun version contract, w8/m71). Its binary is copied
// out of the pinned image, so build, pre-deploy and start all run with it.
// Any other Bun release a service names exactly is installed from its own
// official image (anyRelease, w8/372). The default line is that of Render's
// current default Bun (w5/m144, w8-routine/480).
var nativeBun = nativeToolchain{label: "Bun", defaultLine: "1.5", floating: []string{nativeBunLatest, nativeBunCanary}, anyRelease: "any other Bun release installs when named exactly (such as 1.1.38)", lines: []nativeLine{
	{line: "1.2", version: "1.2.23", image: "oven/bun:1.2@sha256:6ebf306367da43ad75c4d5119563e24de9b66372929ad4fa31546be053a16f74"},
	{line: "1.3", version: "1.3.14", image: "oven/bun:1.3@sha256:e10577f0db68676a7024391c6e5cb4b879ebd17188ab750cf10024a6d700e5c4"},
	{line: "1.4", version: "1.4.5", image: "oven/bun:1.4@sha256:3aa040e5445efa09d75bb428a64ba50db13e2b3ac9b6b0c7f145615f62b2ee18"},
	{line: "1.5", version: "1.5.0", image: "oven/bun:1.5@sha256:01967713f1169462f5d7a800801b3371a1061262bb44b9425a9049cee5d8eed8"},
}}

// nativeToolchainOf is a shared table's lines (lego/types/toolchains) as the
// native build reads them.
func nativeToolchainOf(t toolchains.Toolchain) nativeToolchain {
	lines := make([]nativeLine, len(t.Lines))
	for i, l := range t.Lines {
		lines[i] = nativeLine{line: l.Line, version: l.Version, image: l.Image}
	}
	return nativeToolchain{label: t.Label, defaultLine: t.DefaultLine, lines: lines}
}

// nativeToolchain is one runtime's reviewed lines, ascending.
type nativeToolchain struct {
	label       string
	defaultLine string
	// floating are upstream tags a service may request that are no reviewed
	// line (Bun's latest and canary): each resolves to the default line's
	// pinned image with Exact set to the tag, which the build then pins to
	// that tag's digest.
	floating []string
	// anyRelease, when set, says what a refusal adds: an exact release on no
	// reviewed line starts on the default line's pinned image, which the
	// resolve phase swaps for that release's own or fails by name (Bun:
	// Render installs any Bun release, w8/372; Elixir: any compatible pair
	// from Render's minimums, w8/373).
	anyRelease string
	// released are the lines upstream published that no reviewed image
	// carries, each at its final release, which a range resolves against
	// beside the reviewed lines (Node's odd lines and the lines before 14,
	// w8/398, w8/401).
	released []nativeLine
	lines    []nativeLine
}

// nativeNodeAnyRelease is what a Node refusal adds (w8/398, w8/401).
const nativeNodeAnyRelease = "any other Node release with an official image installs (such as 25.8.1 or 12.18.3)"

// nodeReleasedLines are the Node lines nodejs.org released that bex reviews no
// image for, at each one's final release (nodejs.org/dist/index.json, read
// 2026-11-22): the odd lines (w8/398), and the lines before 14 back to 0.10,
// the oldest whose releases have official images a build can pull (w8/401).
// Before 4.0, Node's lines were its 0.x minors. Every one has reached its end
// of life, so these releases never move.
var nodeReleasedLines = []nativeLine{
	{line: "0.10", version: "0.10.48"}, {line: "0.12", version: "0.12.18"},
	{line: "4", version: "4.9.1"}, {line: "5", version: "5.12.0"}, {line: "6", version: "6.17.1"}, {line: "7", version: "7.10.1"},
	{line: "8", version: "8.17.0"}, {line: "9", version: "9.11.2"}, {line: "10", version: "10.24.1"}, {line: "11", version: "11.15.0"},
	{line: "12", version: "12.22.12"}, {line: "13", version: "13.14.0"},
	{line: "15", version: "15.14.0"}, {line: "17", version: "17.9.1"}, {line: "19", version: "19.9.0"},
	{line: "21", version: "21.7.3"}, {line: "23", version: "23.11.1"}, {line: "25", version: "25.9.0"},
}

// nativeLine is one pinned toolchain line. version is the exact toolchain the
// pinned image carries — what a version range is matched against; empty for a
// runtime that offers no selection, except Rust's, which only the build log
// names (w8/327). otp is an Elixir line's Erlang/OTP major.
type nativeLine struct {
	line, version, otp, image, debian string
	// upstream retains the reviewed official input when image is a verified
	// platform derivative. Exact-patch lookup must still use the official tag.
	upstream string
}

func (t nativeToolchain) find(line string) (nativeLine, bool) {
	for _, l := range t.lines {
		if l.line == line {
			return l, true
		}
	}
	return nativeLine{}, false
}

// findReleased is a released line no reviewed image carries.
func (t nativeToolchain) findReleased(line string) (nativeLine, bool) {
	i := slices.IndexFunc(t.released, func(l nativeLine) bool { return l.line == line })
	if i < 0 {
		return nativeLine{}, false
	}
	return t.released[i], true
}

// rangeLines are the lines a range resolves against, ascending by release:
// the reviewed ones and the released ones no reviewed image carries.
func (t nativeToolchain) rangeLines() []nativeLine {
	if len(t.released) == 0 {
		return t.lines
	}
	all := slices.Concat(t.lines, t.released)
	slices.SortFunc(all, func(a, b nativeLine) int {
		return semver.MustParse(a.version).Compare(semver.MustParse(b.version))
	})
	return all
}

// defaultImage is the line a build without a version signal runs on.
func (t nativeToolchain) defaultImage() string {
	l, _ := t.find(t.defaultLine)
	return l.image
}

// nativeRuntime resolves the toolchain a native build runs in. A static
// site's build usually declares no runtime — Render's static build
// environment is Node-based, so node is the default toolchain there.
func nativeRuntime(o Options) string {
	if o.StaticSite && o.Runtime == "" {
		return nativeNodeRuntime
	}
	return o.Runtime
}

func validateNativeOptions(o Options) error {
	runtime := nativeRuntime(o)
	if _, ok := nativeToolchains[runtime]; !ok {
		return fmt.Errorf("build: unsupported native runtime %q", runtime)
	}
	// An empty build command runs none, as Render's build does, and the log
	// says so in its place (w6/m782, nativeLogDisplay). A static site's image
	// is only the publish Job's extract source — it is never run, so no start
	// command exists or is required. A build source's image runs only under
	// each linked service's own start command.
	if !o.StaticSite && !o.BuildOnly && strings.TrimSpace(o.StartCommand) == "" {
		return fmt.Errorf("build: native runtime %s requires startCommand", runtime)
	}
	if rev := strings.TrimSpace(o.NativeEnvRevision); rev != "" && !nativeEnvRevisionPattern.MatchString(rev) {
		return fmt.Errorf("build: native env revision %q is not opaque cache metadata", rev)
	}
	if !nativeEnvRevisionPattern.MatchString(nativeReleaseRevision(o)) {
		return fmt.Errorf("build: release revision %q is not opaque cache metadata", o.Revision)
	}
	if err := validateManagedOIDC(o); err != nil {
		return err
	}
	return validateSecretFiles(o)
}

// validateSecretFiles checks the secret-file list a native or Dockerfile build
// mounts: a Secret and a list together, names in the Secret-key charset, and
// strictly ascending, which keeps the build deterministic for one file set and
// rules out duplicates.
func validateSecretFiles(o Options) error {
	if (len(o.NativeFilesSecrets) == 0) != (len(o.NativeFiles) == 0) {
		return fmt.Errorf("build: secret files need both a Secret and a file list")
	}
	for i, name := range o.NativeFiles {
		if !validNativeFileName(name) {
			return fmt.Errorf("build: invalid secret file name %q", name)
		}
		if i > 0 && o.NativeFiles[i-1] >= name {
			return fmt.Errorf("build: secret files must be sorted and unique")
		}
	}
	return nil
}

// BuildLiterals is the literal spec.env a native or Dockerfile build receives,
// sorted by name with Kubernetes' last-duplicate-wins order kept. PORT is
// operator-owned at runtime (appEnv drops a user PORT) and BEX_NATIVE_* names
// are the native preparer's own, so neither is a build input.
func BuildLiterals(env []corev1.EnvVar) []corev1.EnvVar {
	out := make([]corev1.EnvVar, 0, len(env))
	for _, item := range env {
		if item.Name == "" || item.ValueFrom != nil || item.Name == "PORT" || strings.HasPrefix(item.Name, "BEX_NATIVE_") {
			continue
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// indexedLiteralEnv carries literals under private indexed names, never their
// own: a literal PATH (or any other name the shell reads) must reach the build,
// not become the build container's own environment and break its sh (w8/m61).
// It returns those carriers and the newline-joined key list a script walks.
func indexedLiteralEnv(literals []corev1.EnvVar, prefix string) ([]corev1.EnvVar, string) {
	keys := make([]string, 0, len(literals))
	env := make([]corev1.EnvVar, 0, len(literals))
	for i, item := range literals {
		keys = append(keys, item.Name)
		env = append(env, corev1.EnvVar{Name: prefix + strconv.Itoa(i), Value: execution.KubernetesLiteral(item.Value)})
	}
	return env, execution.KubernetesLiteral(strings.Join(keys, "\n"))
}

// nativeEnvRevision returns the opaque BuildKit cache key embedded in the
// generated Dockerfile. Empty Options default to NativeEnvNoneRevision.
func nativeEnvRevision(o Options) string {
	rev := strings.TrimSpace(o.NativeEnvRevision)
	if rev == "" {
		return NativeEnvNoneRevision
	}
	return rev
}

// nativeReleaseRevision is the release's build revision (gen-<release
// generation>) the env loader carries beside the env revision, so every
// release runs its build command, as Render does "with each deploy" (w32/046):
// a redeploy of an unchanged commit and environment (Deploy latest commit, a
// deploy hook rebuilding a site for new CMS content) would otherwise be served
// from the layer cache and keep the previous build's output. A retry of the
// same release keeps its key.
func nativeReleaseRevision(o Options) string {
	return cmp.Or(o.Revision, defaultRevision)
}

// nativeDockerfile translates Render's native runtime contract into a
// reproducible OCI build: select the language toolchain, run the caller's exact
// build command with service env available, and retain the exact start command
// as the image CMD. The generated file is written by an init container and is
// never committed to the tenant repository.
//
// BuildKit secret mounts do not participate in the instruction cache key
// (https://docs.docker.com/build/cache/invalidation/#build-secrets). The opaque
// NativeEnvRevision is therefore written into the env loader the RUN sources,
// so a changed effective environment cannot reuse a layer baked under
// different values (w7/m87). The revision carries no secret material. The
// release's own revision rides beside it (nativeReleaseRevision), so the layer
// cache serves the toolchain and tool layers before the command, never the
// command itself; the command reads the build caches ($XDG_CACHE_HOME, the
// dependency directories) instead, as on Render.
//
// Each secret file rides its own transient secret mount at
// /etc/secrets/<name> (w4/m163): BuildKit mounts it only for this RUN and never
// commits it to a layer, the image config or the build context. The mount flags
// carry file NAMES only; the revision above also covers file bytes, since a
// changed file would otherwise reuse the cached RUN just like a changed env
// value. required=true makes a missing transport fail the build instead of
// silently running without the file. A file over BuildKit's 500 KiB secret
// limit rides in parts and is reassembled on a RUN-only tmpfs instead
// (nativeFileMounts, w4/699). The loader also links each file into the
// working directory before anything else reads the tree (nativeBuildFileLinks,
// w4/m738), so the command finds it in the app's root as on Render.
// The env-decoding loop lives in its own file, written by a COPY heredoc just
// before the RUN, so BuildKit's step line and its "process … did not complete"
// error name only the tenant's command behind one short source line (w8/052)
// instead of bex's plumbing. The loop's sentinel `.` keeps command substitution
// from stripping value newlines. The revision line rides in the helper: a
// changed helper misses the COPY cache and therefore the RUN after it, exactly
// as the RUN-embedded revision did.
const (
	nativeEnvSecretPath   = "/run/secrets/render-env"
	nativeEnvRunMount     = "RUN --mount=type=secret,id=render-env,target=" + nativeEnvSecretPath
	nativeEnvLoaderPath   = "/opt/bex/load-env"
	nativeEnvLoaderEOF    = "BEX_LOAD_ENV"
	nativeEnvLoaderPrefix = ". " + nativeEnvLoaderPath + "\n"
)

// nativeOneStream opens the env loader after its no-op revision lines, so the
// RUN's shell writes its stderr to its stdout before anything else runs
// (w8/356). BuildKit carries a step's two streams apart and prints each in
// batches as they reach it, so a burst of the build command's stderr came out
// ahead of the stdout written between it, and a stdout tail with no newline
// was glued to a later stderr line. One descriptor keeps both in the order the
// command wrote them, as a terminal shows them; the step's exit status is
// still the command's. Nothing reads a build step's stderr apart: the build
// pod's log is one stream. The RUN line itself stays the tenant's command
// behind one source line (w8/052).
const nativeOneStream = "exec 2>&1\n"

// nativeLiteralEnvPrefix names the preparer's carrier for literal i; the
// BEX_NATIVE_ prefix is refused as a user name, so carriers cannot collide.
const nativeLiteralEnvPrefix = "BEX_NATIVE_LITERAL_"

// nativeDockerfileFrontend is docker/dockerfile:1.7, bex's copy of it by
// digest: the frontend every generated Dockerfile is read with. BuildKit asks a
// registry for it before anything else in the file, and used to look its tag up
// on Docker Hub in every build (w8-routine/m1004).
const nativeDockerfileFrontend = "ghcr.io/bex-co/bex-cnb-run:docker-dockerfile-1.7-a57df69d0ea8@sha256:a57df69d0ea827fb7266491f2813635de6f17269be881f696fbfdf2d83dda33e"

func nativeDockerfile(o Options) string {
	fileMounts, assembleFiles := nativeFileMounts(o)
	// The decoder is resolved once, under the image's PATH, into a function a
	// decoded variable cannot overwrite: a decoded PATH is exported mid-loop
	// and must reach the command exactly, not stop the next decode (w8/m61).
	depsMount, depsSeed, depsSave := nativeDepsRecipe(o.depsCache())
	keepOne, keepLast := nativeHomeKeep(o)
	loader := fmt.Sprintf(": bex-native-env-rev=%s\n: bex-native-release=%s\n", nativeEnvRevision(o), nativeReleaseRevision(o)) + nativeOneStream + nativeRootLink + depsSeed + assembleFiles + nativeBuildFileLinks(o) + `decoder="$(command -v base64)" || exit 1
eval "bex_decode() { '$decoder' -d; }"
while IFS= read -r record; do
  [ -n "$record" ] || continue
  key=${record%%=*}
  encoded=${record#*=}
  value="$(printf '%s' "$encoded" | bex_decode 2>/dev/null && printf '.')" || exit 1
  case $key in ''|[0-9]*|*[!A-Za-z0-9_]*) continue ;; esac # a dotted name reaches the container, not the shell
  export "$key=${value%.}"
` + keepOne + `done < ` + nativeEnvSecretPath + "\n" + keepLast + nativeOIDCExports(o) + nativeLockedBundlerStep(o)
	installLines, installStep := nativeStaticInstall(o)
	run := shellJSON(nativeEnvLoaderPrefix + installStep + nativePublishCheckStep(o) + o.BuildCommand)
	hugo := nativeStaticTools(o)
	from := nativeToolchains[nativeRuntime(o)].defaultImage()
	carrier, carried := nativeStaticCarrier(o)
	if carried {
		from += nativeStaticBuildAlias
	}
	base := fmt.Sprintf(`# syntax=`+nativeDockerfileFrontend+`
FROM %s
%s%sCOPY <<'%s' %s
%s%s
%sARG RENDER_GIT_COMMIT
%s%s%s %s
%s`, from, nativeNodeTools(o)+nativeMediaTools+hugo+nativeBuildDefaults(o)+nativeXDGCacheDir, nativeSourceCopy(o), nativeEnvLoaderEOF, nativeEnvLoaderPath, loader, nativeEnvLoaderEOF,
		installLines, nativeHomeEnv+nativeNpmConfig+nativeTarOptions, nativeEnvRunMount, fileMounts+nativeOIDCMounts(o)+nativeXDGCacheMount+depsMount, run, depsSave+nativeHomeSave(o))
	if o.StaticSite {
		// No PORT/CMD: the image only carries the built site for the publish
		// Job's extract initContainer (ADR029) and never runs as a workload.
		return base + nativeSecretFileUnlinks(o) + carrier
	}
	base += nativeSecretFileLinks(o)
	// nativeEntrypoint replaces the toolchain image's ENTRYPOINT (w8/m61).
	runtime := fmt.Sprintf("%sENV PORT=10000\n%s", nativeRuntimeDefaults(o), nativeEntrypoint(o))
	if o.BuildOnly {
		return base + runtime
	}
	return base + runtime + "CMD " + shellJSON(o.StartCommand) + "\n"
}

// nativeSecretFileLinks is the step that puts each secret file in the service
// root as well as /etc/secrets, where Render has it: "For non-Docker services,
// the file is also available in your service's root directory" (w8/m154). The
// service root is the image's WORKDIR, the root directory, whether the image
// holds the whole repository or the root directory alone (nativeSourceCopy).
//
// Each file is a link to its /etc/secrets path, so the image carries names
// only, never a secret's bytes; the link resolves in every workload that runs
// this image with the files mounted (the service, its cron runs and its
// pre-deploy command). The build command already had the same links
// (nativeBuildFileLinks); this step puts back any the command removed, as a
// build that deletes its .npmrc after installing does. A repository file of
// the same name gives way to the secret file; a directory of that name is left
// alone, and the file is then at /etc/secrets only. Names are in the
// Secret-key charset (validNativeFileName), so they need no quoting. No files,
// no step.
//
// A deploy that reruns this image with other files (a group linked or
// unlinked, a file added to a linked group: w8/348) mounts names the image has
// no link for. native-init, the image's entrypoint, links what is mounted at
// every start and drops a link to a file no longer mounted (cmd/native-init).
// Every workload of the image starts under it, a cron's own command and the
// pre-deploy command included (w8/350); this step still covers an image whose
// entrypoint is not native-init (a build without the resolve phase).
func nativeSecretFileLinks(o Options) string {
	if len(o.NativeFiles) == 0 {
		return ""
	}
	// set -e: a link that cannot be made fails the build, whichever name it is.
	return "RUN set -e; " + nativeRootFileLoop(o, nativeRootFileLink) + "\n"
}

// nativeBuildFileLinks is the env loader's line that links each secret file
// into the build's working directory, the root directory, before the install
// step and the build command run: Render's Secret Files card has them "during
// builds and at runtime from your app's root, or from /etc/secrets/<filename>"
// (docs/render-artifacts/docker-build-env.md, w4/m738), so an `npm install`
// reading a secret .npmrc or a Vite build reading a secret .env works
// unchanged. The rules are the runtime step's (a repository file gives way, a
// repository directory is left alone), and so is the link: it carries the
// name only, so no byte reaches a layer, and the link stays for the runtime
// step to keep. A link is read-only like its target. It runs before the
// environment is exported, so a tenant PATH cannot hide ln. No files, no line.
func nativeBuildFileLinks(o Options) string {
	if len(o.NativeFiles) == 0 {
		return ""
	}
	return nativeRootFileLoop(o, nativeRootFileLink+" || exit 1") + "\n"
}

// The static carrier (w37/m1138): a static site's image is only the publish
// Job's extract source, so its build runs in a stage of its own, named
// nativeStaticBuildStage, and the image is a last stage of nativePreparerImage
// holding the publish directory alone, at the path extract reads it from. The
// publish Job then pulls a few megabytes and the site, not the toolchain, the
// installed dependencies and the checkout, and the build pushes as little.
// The stage's name has no bex- prefix: platformFetchFailure reads such a
// stage as a helper naming its tool, and this one is the build's own.
const (
	nativeStaticBuildStage = "static-build"
	nativeStaticBuildAlias = " AS " + nativeStaticBuildStage
	// nativeStaticOutDir is where the build stage stages the publish
	// directory, under the path extract reads it from.
	nativeStaticOutDir = "/opt/bex/static-out"
)

// nativeStaticCarrier is the end of a static site's recipe when its image is
// the carrier: the step that stages the publish directory after the secret
// files are taken out (nativeSecretFileUnlinks), and the last stage. carried
// is false for a site whose publish directory does not resolve under
// NativeWorkdir (an absolute path elsewhere, a ".." above it), or whose path
// passes through a directory outside it: its image stays the build's whole
// filesystem, where extract reads it as before.
//
// The last stage takes NativeWorkdir alone from the build, so everything else
// in the image, its shell and cp included, is nativePreparerImage's. The
// publish Job relies on that: it runs extract beside the upload for a carrier
// only (BuiltStaticCarrier).
//
// The step stages what extract would copy: the contents of the publish path
// as the image's working directory resolves it, a top-level symlink followed
// and every link inside kept (cp -a), into the same lexical path under
// nativeStaticOutDir. Each directory the path names on the way is made too,
// so a "sub/../dist" still resolves in the carrier, where every directory is
// real and ".." is lexical. A publish directory that does not exist stages
// an empty NativeWorkdir, so extract still fails in Render's sentence for it.
// The path rides in an exec-form RUN, so no character of it reaches the
// Dockerfile parser.
//
// A socket in the staged copy becomes a FIFO of the same name
// (nativeStaticSocketsAsFIFOs, w8-routine/497): BuildKit's COPY --from writes
// a socket as an empty regular file, which the upload would publish, and
// keeps a FIFO, which the upload leaves out and names as not a regular file,
// as it does the socket.
//
// No .git is staged, at any depth (w41/m11): the build's source carries the
// checkout's, which a site publishing its root directory would otherwise
// carry, and a command may copy it into its output. Git metadata is never
// part of a site (w4/565), and the publish Job's extract leaves it out of
// every other image the same way.
func nativeStaticCarrier(o Options) (end string, carried bool) {
	dirs, ok := nativeStaticCarriedDirs(o)
	if !ok {
		return "", false
	}
	src := o.StaticPublishPath
	if !strings.HasPrefix(src, "/") {
		src = "./" + src // a path cannot read as an option
	}
	made := make([]string, len(dirs))
	for i, dir := range dirs {
		made[i] = shellSingleQuote(nativeStaticOutDir + dir)
	}
	script := "mkdir -p " + nativeStaticOutDir + NativeWorkdir + " && if [ -d " + shellSingleQuote(src) + " ]; then mkdir -p " +
		strings.Join(made, " ") + " && cp -a " + shellSingleQuote(src+"/.") + " " + made[len(made)-1] + "/ && " + nativeStaticSocketsAsFIFOs +
		" && " + execution.PruneGitMetadata(nativeStaticOutDir) + "; fi"
	return "RUN " + shellJSON(script) + "\n" +
		"FROM " + nativePreparerImage + "\n" +
		"WORKDIR " + nativeSourceDir(o) + "\n" +
		"COPY --from=" + nativeStaticBuildStage + " " + nativeStaticOutDir + NativeWorkdir + "/ " + NativeWorkdir + "/\n", true
}

// nativeStaticSocketsAsFIFOs replaces each socket under nativeStaticOutDir
// with a FIFO of the same name. find passes every path whole, so no name is
// split or read as an option.
const nativeStaticSocketsAsFIFOs = "find " + nativeStaticOutDir + ` -type s -exec sh -c 'for f do rm -f "$f" && mkfifo "$f" || exit; done' bex-sockets {} +`

// nativeStaticCarriedDirs is every directory a static site's publish path
// names from the image's working directory, as a lexical walk where ".."
// stops at "/", the publish directory last; ok is false when that directory
// is not NativeWorkdir or under it, when one on the way is neither that nor
// above it, or when no publish path is set.
func nativeStaticCarriedDirs(o Options) (dirs []string, ok bool) {
	publishPath := o.StaticPublishPath
	if !o.StaticSite || strings.TrimSpace(publishPath) == "" {
		return nil, false
	}
	dir := nativeSourceDir(o)
	if strings.HasPrefix(publishPath, "/") {
		dir = "/"
	}
	for part := range strings.SplitSeq(publishPath, "/") {
		switch part {
		case "", ".":
		case "..":
			dir = path.Dir(dir)
		default:
			dir = path.Join(dir, part)
			if !inNativeWorkdir(dir) && !strings.HasPrefix(NativeWorkdir, dir+"/") {
				return nil, false
			}
			dirs = append(dirs, dir)
		}
	}
	if !inNativeWorkdir(dir) {
		return nil, false
	}
	if len(dirs) == 0 || dirs[len(dirs)-1] != dir {
		dirs = append(dirs, dir)
	}
	return dirs, true
}

// inNativeWorkdir reports whether dir, a clean absolute path, is NativeWorkdir
// or under it.
func inNativeWorkdir(dir string) bool {
	return dir == NativeWorkdir || strings.HasPrefix(dir, NativeWorkdir+"/")
}

// carriesStaticSite reports whether a generated Dockerfile builds the static
// carrier (nativeStaticCarrier), whose image is not on the toolchain's base.
func carriesStaticSite(dockerfile string) bool {
	return strings.Contains(dockerfile, nativeStaticBuildAlias+"\n")
}

// nativeSecretFileUnlinks is a static site's step after its build that takes
// each secret file's name out of the root directory again, whatever the build
// left there: the link, or a copy the command made through it. The image is
// only the publish Job's extract source, so a site published from its root
// directory never serves a secret file (w4/m738). A directory of that name is
// left alone, as at link time. No files, no step.
func nativeSecretFileUnlinks(o Options) string {
	if len(o.NativeFiles) == 0 {
		return ""
	}
	return "RUN set -e; " + nativeRootFileLoop(o, `rm -f "./$name"`) + "\n"
}

// nativeRootFileLink links one secret file, $name, from the working directory.
const nativeRootFileLink = `ln -sfn "` + nativeSecretFilesDir + `/$name" "./$name"`

// nativeRootFileLoop runs action for each of o's secret files in the working
// directory, except a name a real directory holds there (w8/m154).
func nativeRootFileLoop(o Options, action string) string {
	return `for name in ` + strings.Join(o.NativeFiles, " ") + `; do [ -d "./$name" ] && [ ! -L "./$name" ] || ` + action + `; done`
}

// nativeXDGCacheHome is Render's build cache directory, $XDG_CACHE_HOME on
// every native runtime (w9/m493): what a build leaves there is there for the
// service's next build, a "Clear build cache & deploy" empties it, and the
// running service never carries it. pip, uv, Poetry, Go's build cache,
// Corepack, node-gyp and Playwright keep their caches under it by default, and
// npm by nativeNpmConfig.
const nativeXDGCacheHome = "/opt/render/.cache"

// nativeXDGCacheID names the BuildKit cache mount the build command writes
// $XDG_CACHE_HOME into. The id is the mount's identity across the solves of
// one build pod's daemon (xdgcache.go), and that daemon is the pod's own, so
// no two builds ever share it.
const nativeXDGCacheID = "bex-xdg-cache"

// nativeXDGCacheDir sets $XDG_CACHE_HOME for the build and the running
// service alike, as on Render, and makes the directory, so the service finds
// it writable and empty (Render keeps nothing written there at runtime).
//
// UV_LINK_MODE=copy is for the build alone (an ARG, which the image does not
// keep, and which a service's own value replaces). The cache mount is a
// filesystem of its own, so uv cannot hardlink a package from its cache into
// the virtualenv: it copies instead, as it would be told to here, but first
// prints a three-line warning into every uv build's log, which Render's
// single-disk build never shows.
const nativeXDGCacheDir = "ENV XDG_CACHE_HOME=" + nativeXDGCacheHome + "\n" +
	"ARG UV_LINK_MODE=copy\n" +
	"RUN mkdir -p " + nativeXDGCacheHome + "\n"

// nativeTarOptions has the build command's GNU tar leave out the owners an
// archive records. A build runs as root of a pod user namespace, whose root
// cannot give a file an id the namespace does not hold: tar, which restores
// owners as root, then ends with "Cannot change ownership to uid 397546, gid
// 5000: Invalid argument" and exit 2, as Flutter's first web build did. Render's
// native builds unpack the same archive (w8-routine/m1001,
// docs/render-artifacts/container-privileges.md). Without the owner every file
// is root's, which is who runs the build and the service.
//
// It is an ARG, for the build alone: the image does not keep it, and a
// service's own TAR_OPTIONS, an empty one included, replaces it (the env
// loader's export). It follows the source copy, so the steps before it, which
// the build nodes' ready copy holds (NativeReadyFiles), do not change.
//
// Build nodes made since w8-routine/m1001 give a pod 1,048,576 ids instead of
// 65,536. Whether this then goes, or stays for an owner above that (OpenShift's
// 1000660000), is settled when the older nodes are gone (w8-routine/m1001/t004).
const nativeTarOptions = "ARG TAR_OPTIONS=--no-same-owner\n"

// nativeXDGCacheMount is the build command's mount of $XDG_CACHE_HOME: a cache
// mount, so the files it holds never reach a layer of the image, which is a
// single stage with no runtime stage to leave them out of.
const nativeXDGCacheMount = " --mount=type=cache,id=" + nativeXDGCacheID + ",target=" + nativeXDGCacheHome + ",sharing=locked"

// nativePythonVenv is where Render keeps a Python service's virtualenv
// (VENV_ROOT, render.com/docs/environment-variables). It stays there when the
// service has a root directory, outside the directory the service runs in: a
// Render service with root directory backend ran /opt/render/project/src/
// backend/server.py from /opt/render/project/src/.venv/lib/python3.12/
// site-packages (w6/m558).
const nativePythonVenv = NativeWorkdir + "/.venv"

// nativePythonVenvEnv activates nativePythonVenv for every later step, as
// Render's Python environment has it: VIRTUAL_ENV and VENV_ROOT name it and
// its bin comes first on PATH.
const nativePythonVenvEnv = "ENV VIRTUAL_ENV=" + nativePythonVenv + " VENV_ROOT=" + nativePythonVenv + "\n" +
	"ENV PATH=" + nativePythonVenv + "/bin:$PATH\n"

// nativeNodeBin is the project's local Node binary directory on Render's PATH
// for native Node services (build and runtime, even with a root directory) and
// static sites (measured live on render.com 2026-11-29, w6/187), so bare
// package binaries like `blitz` or `gatsby` resolve in build, pre-deploy and
// start commands without a package-manager wrapper.
const nativeNodeBin = NativeWorkdir + "/node_modules/.bin"

// NativeWorkdir is where Render keeps a native service's source
// (render.com/docs/disks): every runtime but Go works in it, or in the root
// directory under it.
const NativeWorkdir = "/opt/render/project/src"

// nativeSourceDir is o's working directory: the source is copied into it, and
// the start command, the pre-deploy command, a cron run and a Shell or SSH
// session all start in it, since no workload of the image sets a working
// directory of its own. A static site's build runs in it too, and its publish
// directory is read from it. NativeSourceDir decides it for a service; a
// static site, whatever toolchain builds it, works in its root directory under
// NativeWorkdir, as a Node service does: Render's static sites have no
// runtime of their own.
func nativeSourceDir(o Options) string {
	if o.StaticSite {
		return nativeRootDir(o.RootDir)
	}
	return NativeSourceDir(nativeRuntime(o), o.Repo, o.RootDir)
}

// NativeSourceDir is the working directory of a native image of runtime built
// from repo's rootDir. Render's table of source paths (render.com/docs/disks,
// read 2026-11-20) gives every native runtime NativeWorkdir but Go, whose
// source sits in its GOPATH at /opt/render/project/go/src/github.com/<owner>/<repo>,
// with the documented example disk at that directory's data (w6/m546). Render
// runs every command from the service's root directory under it
// ("Render runs commands and interacts with files relative to your service's
// root directory", render.com/docs/monorepo-support): a Node service with root
// directory backend runs /opt/render/project/src/backend/server.js (w6/m558).
func NativeSourceDir(runtime, repo, rootDir string) string {
	if runtime != "go" {
		return nativeRootDir(rootDir)
	}
	if dir, ok := nativeGoSourceDir(repo, rootDir); ok {
		return dir
	}
	return NativeWorkdir
}

// nativeRootDir is rootDir under NativeWorkdir, or NativeWorkdir itself for
// no root directory or one with a part outside nativeSourceSegment.
func nativeRootDir(rootDir string) string {
	rel := repoRelative(rootDir)
	if rel == "" {
		return NativeWorkdir
	}
	parts := strings.Split(rel, "/")
	if !nativeSourceParts(parts) {
		return NativeWorkdir
	}
	return NativeWorkdir + "/" + rel
}

// nativeRepoDir is where a native image keeps its whole repository: the
// directory its root directory is under. Render's native runtimes read every
// file of the repository, not only their root directory's ("Services on a
// native runtime can access files outside their root directory",
// render.com/docs/monorepo-support, read 2026-11-25; w4/m650), so a Go module
// whose go.mod sits above cmd/api, or a pnpm workspace's apps/web, builds and
// runs with the rest of the repository beside it. That is NativeWorkdir, or
// Go's source directory with no root directory under it (nativeGoSourceDir).
// whole is false when the root directory has no place under it, a root
// directory nativeSourceDir could not use as is: that image keeps holding
// the root directory alone, in a Dockerfile byte-identical to before.
func nativeRepoDir(o Options) (dir string, whole bool) {
	dir = NativeWorkdir
	if !o.StaticSite && nativeRuntime(o) == "go" {
		if goDir, ok := nativeGoSourceDir(o.Repo, ""); ok {
			dir = goDir
		}
	}
	rel := repoRelative(o.RootDir)
	return dir, rel == "" || nativeSourceDir(o) == dir+"/"+rel
}

// nativeSourceCopy is the recipe's copy of the build context and the working
// directory it leaves the image in. A build reading the whole repository
// copies it into nativeRepoDir and then works in the root directory under it,
// which therefore exists: the clone step refused a root directory that is no
// directory of the checkout. Without a root directory, or without the whole
// repository, both are one directory and the lines are those from before
// w4/m650. The first `COPY . .` stays the line the dependency directories'
// key is cut at (xdgSeed).
func nativeSourceCopy(o Options) string {
	dir := nativeSourceDir(o)
	repo, whole := nativeRepoDir(o)
	if !whole || repo == dir {
		return "WORKDIR " + dir + "\n" + nativeSourceLink(dir) + nativeSourceCopyLine + "\n"
	}
	return "WORKDIR " + repo + "\n" + nativeSourceCopyLine + "\nWORKDIR " + dir + "\n" + nativeSourceLink(dir)
}

// nativeContextDir is the checkout directory a native build reads as its
// context: the whole checkout, unless the root directory has no place in the
// image's copy of it (nativeRepoDir), when it is the root directory alone, as
// before w4/m650. A Docker context is a Dockerfile build's setting, never a
// native build's.
func nativeContextDir(o Options) string {
	if _, whole := nativeRepoDir(o); whole {
		return sourceMount
	}
	return boundedSourceDir(o.RootDir)
}

// nativeDockerignore is the ignore file of the generated Dockerfile, which
// BuildKit reads instead of a .dockerignore in the context: a native build
// on Render is no Docker build, so a .dockerignore of the repository's, kept
// for its Docker services, takes nothing out of a native service's image, and
// the root directory of one is never left out by a pattern written for
// another.
//
// The checkout's .git is copied with the source (w41/m11), as the clone step
// left it (checkoutGit): Render's build runs in a depth-1 clone, so the build
// command, and the service after it, can run git against the deployed
// commit. A real directory, not a mount, because a mount point cannot be
// removed, and Render's own debugging guide has a build command `rm -rf .git`
// to save disk space (render-oss/skills, render-debug's error patterns),
// which must keep working. A submodule's .git stays out: it is a file naming
// a repository the clone step removed, and no other .git can be committed.
const nativeDockerignore = "**/.git\n!.git\n"

// nativeSourceLink keeps NativeWorkdir resolving in an image whose source is
// outside it, a Go service's: a link to it, so an absolute path and a disk
// mounted under /opt/render/project/src before w6/m546 still land in the
// service's own tree (the container runtime resolves a mount path's links
// inside the image). The link is made after WORKDIR has made its target; ""
// when dir is NativeWorkdir or under it, which then holds the source itself.
func nativeSourceLink(dir string) string {
	if dir == NativeWorkdir || strings.HasPrefix(dir, NativeWorkdir+"/") {
		return ""
	}
	return "RUN ln -s " + dir + " " + NativeWorkdir + "\n"
}

// nativeSourceSegment is a part of a source directory used as is: the image's
// WORKDIR expands $ and \, and the link step and the publish check are shell
// lines. It is the character set of a GitHub owner and repository name.
var nativeSourceSegment = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// nativeSourceParts reports whether every part of a source directory can be
// used as is: none is "." or "..", and each is in nativeSourceSegment.
func nativeSourceParts(parts []string) bool {
	for _, part := range parts {
		if part == "." || part == ".." || !nativeSourceSegment.MatchString(part) {
			return false
		}
	}
	return true
}

// nativeGoSourceDir is Render's directory for a Go service built from repo:
// GOPATH's src/<host>/<owner>/<repo>, with the service's root directory under
// it, since Render runs every command from the root directory
// (render.com/docs/monorepo-support). The host is lowercased; the owner and
// the repository keep the URL's case, as RENDER_GIT_REPO_SLUG does, and a
// trailing .git goes. Render documents GitHub's form only: a GitLab or
// Bitbucket repository gets its own host and full path the same way, which is
// unverified against Render. ok is false when repo names no host and
// owner/repo, or when a part fails nativeSourceParts; the service then keeps
// NativeWorkdir.
func nativeGoSourceDir(repo, rootDir string) (string, bool) {
	host, repoPath, ok := gitHostPath(repo)
	parts := strings.Split(repoPath, "/")
	if !ok || len(parts) < 2 {
		return "", false
	}
	if rel := repoRelative(rootDir); rel != "" {
		parts = append(parts, strings.Split(rel, "/")...)
	}
	if !nativeSourceParts(append([]string{host}, parts...)) {
		return "", false
	}
	return nativeGoPath + "/src/" + host + "/" + strings.Join(parts, "/"), true
}

// gitHostPath splits a repository URL in a form the App accepts (https://,
// ssh://, or git@host:path) into its lowercased host and its path, without
// the surrounding slashes or a trailing .git.
func gitHostPath(repo string) (host, repoPath string, ok bool) {
	s := strings.TrimSpace(repo)
	if rest, scp := strings.CutPrefix(s, "git@"); scp {
		host, repoPath, ok = strings.Cut(rest, ":")
	} else if u, err := url.Parse(s); err == nil && (u.Scheme == "https" || u.Scheme == "ssh") {
		host, repoPath, ok = u.Hostname(), u.Path, true
	}
	repoPath = strings.TrimSuffix(strings.Trim(repoPath, "/"), ".git")
	return strings.ToLower(host), repoPath, ok && host != "" && repoPath != ""
}

// nativeBuildDefaults is the environment Render gives a native runtime at
// build and runtime alike, as image ENV before the build RUN: the env loader
// exports the service's own values over it for the build, and the container's
// configured values override it at runtime, an explicit empty one included in
// either phase. An explicit Elixir, Python or Ruby static build gets it for
// its build.
//
// Elixir builds and runs with MIX_ENV=prod (w8/112), so a Phoenix app's
// production dependencies and config are the ones compiled and started.
// Ruby does the same with RAILS_ENV=production (w8/114): in development
// `rails server` binds localhost only, which no readiness probe or request
// reaches; in production it binds every interface on PORT. It also gets
// Render's Bundler settings (w8/117): deployment mode, so a missing lock or
// one that no longer matches its Gemfile fails the build instead of being
// re-resolved, and Render's gem directory outside the source tree with
// binstubs first on PATH — deployment mode alone would install into the
// app's vendor/bundle, where a static site publishing its root or a Jekyll
// build would pick the gems up, and a bare `puma` would no longer resolve.
// Python gets Render's Gunicorn flags, preloading the app, writing access
// lines to stdout (w8/113) and binding Render's port (w32/m424): Gunicorn
// reads the variable after gunicorn.conf.py and before the command line, so
// its --bind replaces a bind in the config file, as on Render, while a -b on
// the start command still wins. It also gets
// Render's FORWARDED_ALLOW_IPS=* (w8/116): requests arrive from the ingress,
// never loopback, so without it Gunicorn (and Uvicorn, which reads the same
// variable) ignores X-Forwarded-Proto and an HTTPS request reaches the app
// as http. The ingress replaces the client's forwarding headers with its own,
// and only it and the platform's namespaces reach a pod from outside its
// workspace.
//
// Render's remaining documented per-runtime defaults (render.com/docs/
// environment-variables, read 2026-11-11; w8/256):
//   - Python: PIPENV_YES=true, and CI=true at build time only. CI is an ARG,
//     which a build RUN sees and the image does not keep.
//   - Go: GO111MODULE=on and GOPATH=/opt/render/project/go, with its bin
//     first on PATH so a `go install`ed tool still resolves.
//   - Rust: ROCKET_ENV=prod, and CARGO_HOME and RUSTUP_HOME at Render's
//     paths. Those are links to where the toolchain image keeps them: the
//     paths exist and hold the toolchain, and nothing is copied.
//
// Render pins each runtime's own port variable to its default port 10000
// (NativeServingPortEnv). Python's GUNICORN_CMD_ARGS and Ruby's
// PASSENGER_PORT are image defaults at that port, as on Render, and the
// operator replaces them on a web or private service's pod with the port it
// is routed on (servingPortDefault, w32/m424). ROCKET_PORT is set on the pod
// only, as Render sets it at runtime only (w8/273). Elixir gets
// RELEASE_DISTRIBUTION=name (w8/272): a release starts
// its node with a long name, which needs a hostname with a domain, so the
// operator gives an Elixir service's pods one (elixirNodeSubdomain). Python
// gets Render's virtualenv (w8/274): one at /opt/render/project/src/.venv,
// made with the selected interpreter before the source is copied, activated
// (VIRTUAL_ENV, its bin first on PATH) for the build, the pre-deploy step and
// the started service, and named by VENV_ROOT. pip, Pipenv, Poetry and uv
// install into an active virtualenv, so a build command's packages land there
// and its commands resolve from there. A build that keeps its dependency
// directories also records the virtualenv as made (nativeDepsRecord), so the
// next build's seed can put the kept one in its place (w9/127). Node puts
// /opt/render/project/src/node_modules/.bin on PATH for build, pre-deploy and
// start commands (and default static-site builds, whose nativeRuntime is node),
// matching Render's measured PATH (w6/187). One is left out, with its own
// follow-up: NODE_MODULES_CACHE (would have to turn the dependency cache off
// when false).
func nativeBuildDefaults(o Options) string {
	switch nativeRuntime(o) {
	case nativeNodeRuntime:
		return "ENV PATH=" + nativeNodeBin + ":$PATH\n"
	case "elixir":
		return "ENV MIX_ENV=prod\nENV RELEASE_DISTRIBUTION=name\n"
	case "go":
		return "ENV GO111MODULE=on GOPATH=" + nativeGoPath + "\n" +
			"ENV PATH=" + nativeGoPath + "/bin:$PATH\n"
	case nativeRustRuntime:
		return `RUN mkdir -p /opt/render/project && ln -s "$CARGO_HOME" ` + nativeCargoHome + ` && ln -s "$RUSTUP_HOME" ` + nativeRustupHome + "\n" +
			"ENV CARGO_HOME=" + nativeCargoHome + " RUSTUP_HOME=" + nativeRustupHome + " ROCKET_ENV=prod\n"
	case nativePythonRuntime:
		venv := "RUN python3 -m venv " + nativePythonVenv
		if slices.Contains(o.depsCache(), nativePythonVenv) {
			venv += " && " + nativeDepsRecord(nativePythonVenv)
		}
		return venv + "\n" + nativePythonVenvEnv +
			nativeServingPortDefault(nativePythonRuntime) +
			`ENV FORWARDED_ALLOW_IPS="*"` + "\n" +
			"ENV PIPENV_YES=true\n" +
			"ARG CI=true\n"
	case nativeRubyRuntime:
		// Render's Ruby defaults, build and runtime alike (w5/162): Rails
		// serves its own assets and logs to stdout only when told to, so
		// without these a migrated app 404s its CSS/JS and its log lines
		// never reach the Logs tab. PASSENGER_PORT makes Passenger Standalone
		// bind the platform's port instead of its own 3000 (w32/m424).
		//
		// GEM_PATH is Render's too (w32/m424). Set alone it would hide the
		// gems Ruby ships (rake, minitest): RubyGems searches GEM_PATH plus
		// GEM_HOME only, and the docker-library images set GEM_HOME to
		// /usr/local/bundle, away from Ruby's own directory. So GEM_HOME is
		// Ruby's Gem.default_dir, /usr/local/lib/ruby/gems/<major.minor>.0
		// (RUBY_VERSION is every reviewed image's full x.y.z), which is what
		// RubyGems uses when GEM_HOME is unset, as on Render. Measured on the
		// 3.0, 3.4 and 4.0 lines: `require "minitest"`, `require "rake"` and
		// the image's own rake work outside the bundle as they did before, and
		// `gem install` lands in Ruby's directory, on Gem.path. Inside
		// `bundle exec` Bundler sets both itself, from BUNDLE_PATH.
		return "ENV RAILS_ENV=production RAILS_SERVE_STATIC_FILES=true RAILS_LOG_TO_STDOUT=true\n" +
			"ENV MALLOC_ARENA_MAX=2 PIDFILE=/tmp/puma-server.pid\n" +
			"ENV PASSENGER_ENGINE=builtin PASSENGER_ENVIRONMENT=production\n" +
			nativeServingPortDefault(nativeRubyRuntime) +
			"ENV BUNDLE_DEPLOYMENT=true BUNDLE_PATH=" + nativeRubyGems + " BUNDLE_BIN=" + nativeRubyGems + "/bin" +
			" BUNDLE_APP_CONFIG=" + nativeRubyGems + "\n" +
			"ENV GEM_PATH=" + nativeRubyGems + " GEM_HOME=" + nativeRubyGemHome + "\n" +
			"ENV PATH=" + nativeRubyGems + "/bin:$PATH\n"
	}
	return ""
}

// NativeServingPortEnv is the variable through which a native runtime's usual
// server learns the port to bind, and its value for port; "" for a runtime
// with none. Render sets it to 10000 (render.com/docs/environment-variables,
// read 2026-11-16): Gunicorn's flags with --bind=0.0.0.0:10000 for Python,
// Passenger Standalone's PASSENGER_PORT for Ruby (its own default is 3000),
// and Rocket's ROCKET_PORT for Rust (w8/273). On bex the port a service is
// routed on can be a configured or a detected one, so the operator gives a
// web or private service's pod the value for that port, which is Render's
// wherever the port is the default (w32/m424).
func NativeServingPortEnv(runtime string, port int) (name, value string) {
	p := strconv.Itoa(port)
	switch runtime {
	case nativePythonRuntime:
		return "GUNICORN_CMD_ARGS", "--preload --access-logfile - --bind=0.0.0.0:" + p
	case nativeRubyRuntime:
		return "PASSENGER_PORT", p
	case nativeRustRuntime:
		return "ROCKET_PORT", p
	}
	return "", ""
}

// nativeServingPortDefault is runtime's NativeServingPortEnv at Render's
// default port as an image ENV line, its value quoted for the spaces in
// Gunicorn's flags.
func nativeServingPortDefault(runtime string) string {
	name, value := NativeServingPortEnv(runtime, appv1alpha1.DefaultPort)
	return fmt.Sprintf("ENV %s=%q\n", name, value)
}

// nativeRuntimeDefaults is the environment Render gives a native runtime's
// running service by default, as image ENV after the build RUN: the build does
// not see it, and as image configuration it yields to every value the service
// configures — a literal, a linked group, an explicit empty one. Node runs
// with NODE_ENV=production at runtime only (w8/111), so Express and its peers
// leave development mode.
func nativeRuntimeDefaults(o Options) string {
	if nativeRuntime(o) == nativeNodeRuntime {
		return "ENV NODE_ENV=production\n"
	}
	return ""
}

// NativeStartArgv is how a native image runs a Render command: its CMD, and
// the arguments a service linked to a native build source passes to the same
// entrypoint (w2/m254 t017).
func NativeStartArgv(command string) []string {
	return []string{"/bin/bash", "-c", command}
}

// shellJSON wraps a Render build/start command in a NON-login bash so the
// toolchain image's own PATH survives. A login shell (`-lc`) sources Debian's
// /etc/profile, which unconditionally overwrites PATH with the fixed system
// default — dropping the toolchain directories the official images add via ENV
// (golang's /usr/local/go/bin, rust's /usr/local/cargo/bin), so `go`/`cargo`
// resolved to "command not found". Interpreted runtimes only appeared to work
// because their binaries happen to live in /usr/local/bin, which is on that
// default. `-c` keeps the image ENV PATH exactly as the runtime image declares.
func shellJSON(command string) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(NativeStartArgv(command))
	return strings.TrimSpace(out.String())
}

// nativeFilePartsList is "<name> <parts>" for each file the build carries in
// more than one part, space-separated for the preparer's word split (names are
// in the Secret-key charset). Empty when every file fits one secret.
func nativeFilePartsList(o Options) string {
	var fields []string
	for _, name := range o.NativeFiles {
		if parts := nativeFileParts(o, name); parts > 1 {
			fields = append(fields, name, strconv.Itoa(parts))
		}
	}
	return strings.Join(fields, " ")
}

// nativeBuildPreparer materializes the generated Dockerfile and a base64 env
// bundle into an EmptyDir shared with buildkit. The env bundle enters BuildKit
// through a secret mount, so neither literal nor OpenBao-backed values appear in
// image metadata or the generated Dockerfile. Secret files are copied byte for
// byte from the App-owned files Secret into /native/files at the same moment, so
// one build reads one consistent snapshot of both inputs even if a later
// reconcile rewrites the projection mid-build; a declared file that is absent
// fails the preparer rather than the tenant's command.
func nativeBuildPreparer(o Options) corev1.Container {
	env, keys := indexedLiteralEnv(BuildLiterals(o.BuildEnv), nativeLiteralEnvPrefix)
	baseAnnotations, _ := FormatNativeBaseAnnotations(DefaultNativeBaseAnnotations(o))
	env = append(env,
		corev1.EnvVar{Name: "BEX_NATIVE_DOCKERFILE", Value: execution.KubernetesLiteral(nativeDockerfile(o))},
		corev1.EnvVar{Name: "BEX_NATIVE_DOCKERIGNORE", Value: execution.KubernetesLiteral(nativeDockerignore)},
		corev1.EnvVar{Name: "BEX_NATIVE_BASE_ANNOTATIONS", Value: execution.KubernetesLiteral(baseAnnotations)},
		corev1.EnvVar{Name: "BEX_NATIVE_LITERAL_KEYS", Value: keys},
		corev1.EnvVar{Name: "BEX_NATIVE_FILES", Value: execution.KubernetesLiteral(strings.Join(o.NativeFiles, "\n"))},
	)
	if parts := nativeFilePartsList(o); parts != "" {
		env = append(env, corev1.EnvVar{Name: "BEX_NATIVE_FILE_PARTS", Value: execution.KubernetesLiteral(parts)})
	}

	mounts := []corev1.VolumeMount{{Name: "native-build", MountPath: "/native"}}
	if o.RuntimeEnvSecret != "" {
		mounts = append(mounts, corev1.VolumeMount{Name: runtimeEnvVolume, MountPath: "/runtime-env", ReadOnly: true})
	}
	if len(o.NativeFilesSecrets) > 0 {
		mounts = append(mounts, corev1.VolumeMount{Name: secretFilesVolume, MountPath: "/native-files", ReadOnly: true})
	}
	prep := corev1.Container{
		Name:    "prepare-native-build",
		Image:   nativePreparerImage,
		Command: []string{"sh", "-eu", "-c"},
		Args: []string{`umask 077
printf '%s' "$BEX_NATIVE_DOCKERFILE" > /native/Dockerfile
printf '%s' "$BEX_NATIVE_DOCKERIGNORE" > /native/Dockerfile.dockerignore
printf '%s' "$BEX_NATIVE_BASE_ANNOTATIONS" > ` + NativeBaseAnnotationsFile + `
: > /native/render-env
if [ -d /runtime-env ]; then
  for path in /runtime-env/*; do
    [ -f "$path" ] || continue
    key="$(basename "$path")"
    encoded="$(base64 < "$path" | tr -d '\n')"
    printf '%s=%s\n' "$key" "$encoded" >> /native/render-env
  done
fi
i=0
for key in $BEX_NATIVE_LITERAL_KEYS; do
  # The sentinel guards value newlines through command substitution; %?. then
  # drops it together with printenv's own final terminator, nothing else.
  value="$(printenv "` + nativeLiteralEnvPrefix + `$i"; printf '.')"
  i=$((i + 1))
  encoded="$(printf '%s' "${value%?.}" | base64 | tr -d '\n')"
  printf '%s=%s\n' "$key" "$encoded" >> /native/render-env
done
mkdir /native/files
# Names are validated to the Secret-key charset, so word splitting is exact.
for name in $BEX_NATIVE_FILES; do
  cp "/native-files/$name" "/native/files/$name"
done
# A file over BuildKit's secret limit is cut into the parts the build mounts
# (w4/699). Its part count was fixed when the Job was made, so a file that has
# since grown past it fails here, by name, rather than inside BuildKit.
set -- ${BEX_NATIVE_FILE_PARTS:-}
while [ $# -gt 0 ]; do
  name=$1 parts=$2
  shift 2
  if [ "$(wc -c < "/native/files/$name")" -gt $((parts * ` + fmt.Sprint(buildkitMaxSecretSize) + `)) ]; then
    echo "secret file $name changed after this build started; deploy again" >&2
    exit 1
  fi
  mkdir -p "` + nativeFilePartsDir + `/$name"
  p=0
  while [ $p -lt $parts ]; do
    dd if="/native/files/$name" of="` + nativeFilePartsDir + `/$name/$p" bs=` + fmt.Sprint(buildkitMaxSecretSize) + ` skip=$p count=1 2>/dev/null
    p=$((p + 1))
  done
done`},
		Env:          env,
		VolumeMounts: mounts,
		SecurityContext: &corev1.SecurityContext{
			RunAsUser:                new(int64(65532)),
			RunAsGroup:               new(int64(65532)),
			RunAsNonRoot:             new(true),
			AllowPrivilegeEscalation: new(false),
			Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
		},
		Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("10m"),
				corev1.ResourceMemory: resource.MustParse("16Mi"),
			},
			Limits: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("100m"),
				corev1.ResourceMemory: resource.MustParse("64Mi"),
			},
		},
	}
	if files := managedOIDCFiles(o); len(files) > 0 {
		mountBuildOIDC(&prep, files)
		prep.Args[0] += snapshotBuildOIDC(nativeOIDCDir)
	}
	return prep
}
