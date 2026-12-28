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
	"strconv"
	"strings"
)

// nativePnpm is the reviewed pnpm every native Node build carries (w8/m73).
// Render's native Node environment has pnpm at build and runtime with no
// opt-in, but the official node images ship none: Node 22/24 bundle a Corepack
// without an enabled pnpm launcher and Node 25+ bundle no Corepack at all. The
// pinned npm tarball is pure JavaScript (no dependencies, no install scripts,
// engines node>=18.12), so one checksum covers every reviewed Node line and
// architecture. The checksum is the tarball's sha256, inventoried in
// toolchain-freshness.json; changing the pin changes the generated Dockerfile
// and therefore BuildKit's cache key for the pnpm layers.
var nativePnpm = struct{ version, checksum string }{
	version:  "10.34.10",
	checksum: "sha256:e1e379211d52c551571212c14ec5def5de6634ca3833e522088ae0ef9b796bc9",
}

// nativeNodeTools is the generated layers that complete a primary Node
// toolchain image, right after its FROM and before the source and the authored
// build, so the build, the pre-deploy step and the started service all find
// them: Yarn 1 from the reviewed Yarn source (Node 26's official image ships
// none, w4/320; on 22/24 it lays down the same 1.22.22 the image carries) and
// the pinned pnpm, unpacked into npm's global prefix in the official node
// images — exactly where `npm install -g pnpm` would put it, on the image PATH
// beside node and npm. Other runtimes get nothing here. ADD --checksum verifies
// the tarball before anything runs; --link keeps these layers cached when the
// primary Node line changes. The RUNs are bex's own, under the image's PATH,
// never the tenant's env.
func nativeNodeTools(o Options) string {
	if nativeRuntime(o) != nativeNodeRuntime {
		return ""
	}
	return nativeYarnInstall() + nativePnpmInstall()
}

// nativePnpmInstall is the pnpm layer pair itself, shared by primary Node
// builds and the JavaScript companion of Ruby and Python builds (w8/m77).
func nativePnpmInstall() string {
	return "ADD --link --checksum=" + nativePnpm.checksum + " https://registry.npmjs.org/pnpm/-/pnpm-" + nativePnpm.version + ".tgz /opt/bex/pnpm.tgz\n" +
		"RUN mkdir -p /usr/local/lib/node_modules/pnpm" +
		" && tar -xzf /opt/bex/pnpm.tgz -C /usr/local/lib/node_modules/pnpm --strip-components=1 --no-same-owner && rm /opt/bex/pnpm.tgz" +
		" && ln -sf ../lib/node_modules/pnpm/bin/pnpm.cjs /usr/local/bin/pnpm && ln -sf ../lib/node_modules/pnpm/bin/pnpx.cjs /usr/local/bin/pnpx\n"
}

// nativeLegacyPnpm is the same pnpm release as pnpm's official standalone
// Linux build (@pnpm/linux-x64, @pnpm/linux-arm64), for the Node lines its
// JavaScript entrypoint refuses (w8/226): pnpm 10 needs Node >= 18.12 to run,
// so on Node 14 and 16 the package above exits 1 before doing anything. The
// standalone carries its own Node, so these lines keep pnpm 10 rather than a
// silent downgrade to an older major. Each checksum is that architecture's
// tarball sha256, inventoried in toolchain-freshness.json.
var nativeLegacyPnpm = struct{ amd64, arm64 string }{
	amd64: "sha256:5a4df078a3e3661859f3ead85c30d8d782dfa5a026cf33266b36c15af5eb1864",
	arm64: "sha256:353dd59429f99417354b50b69738394053bc3e80789cfe45a431a8707c9503a0",
}

// nativeLegacyPnpmLine reports whether a Node line (major or full version)
// needs the standalone pnpm.
func nativeLegacyPnpmLine(line string) bool {
	major, _, _ := strings.Cut(line, ".")
	return major == "14" || major == "16"
}

// nativeLegacyPnpmRelease reports whether a Node line or exact release needs
// the legacy standalone pnpm: every release before Node 18.12, which pnpm 10
// refuses: lines 14 and 16, Node 15 and 17 (w8/398), every release before 14
// (w8/401), and Node 18 before 18.12 (an exact release copied onto its line,
// w8/309).
func nativeLegacyPnpmRelease(version string) bool {
	major, rest, _ := strings.Cut(version, ".")
	minor, _, _ := strings.Cut(rest, ".")
	m, err := strconv.Atoi(major)
	n, minorErr := strconv.Atoi(minor)
	return err == nil && (m < 18 || (m == 18 && minorErr == nil && n < 12))
}

// nativePnpmFor is the pnpm layers for the selected Node line or release.
func nativePnpmFor(line string) string {
	if nativeLegacyPnpmRelease(line) {
		return nativeLegacyPnpmInstall()
	}
	return nativePnpmInstall()
}

// nativeLegacyPnpmStages fetches the standalone per architecture: each
// architecture's tarball is an ADD --checksum (fetched by
// BuildKit, so it needs no network inside the build and is stored once), only
// the build platform's (TARGETARCH) is reached, and the pinned busybox unpacks
// just the executable. Builders are amd64 or arm64 only; another TARGETARCH
// names no stage and fails the build.
func nativeLegacyPnpmStages() string {
	tarball := func(arch string) string {
		return "https://registry.npmjs.org/@pnpm/linux-" + arch + "/-/linux-" + arch + "-" + nativePnpm.version + ".tgz"
	}
	return "FROM scratch AS bex-pnpm-amd64\n" +
		"ADD --checksum=" + nativeLegacyPnpm.amd64 + " " + tarball("x64") + " /pnpm.tgz\n" +
		"FROM scratch AS bex-pnpm-arm64\n" +
		"ADD --checksum=" + nativeLegacyPnpm.arm64 + " " + tarball("arm64") + " /pnpm.tgz\n" +
		"FROM bex-pnpm-${TARGETARCH} AS bex-pnpm-tarball\n" +
		"FROM " + nativePreparerImage + " AS bex-pnpm\n" +
		"RUN --mount=type=bind,from=bex-pnpm-tarball,target=/in mkdir /out && tar -xzof /in/pnpm.tgz -C /out package/pnpm\n"
}

// nativeLegacyPnpmInstall copies the standalone (nativeLegacyPnpmStages) to
// /opt/bex/pnpm and fronts it with launchers on the image PATH where the
// package would link pnpm and pnpx. Two things the JavaScript package does on
// its own the launcher restores for the standalone:
//
//   - Lifecycle scripts get NODE and npm_node_execpath from pnpm's own
//     executable unless NODE is set, which would point them at the pnpm
//     binary; the launcher sets NODE to the app's node when the caller has
//     not set it.
//   - pnpm puts its bundled node-gyp on a lifecycle script's PATH, but the
//     standalone's copy lives inside the executable where sh cannot run it,
//     so `node-gyp rebuild` (every gypfile package's default install) is not
//     found. The launcher prepends a node-gyp shim that honours an explicit
//     npm_config_node_gyp naming a real file and otherwise runs the node-gyp
//     the app's own npm bundles, with the app's node.
func nativeLegacyPnpmInstall() string {
	return "COPY --link --from=bex-pnpm /out/package/pnpm /opt/bex/pnpm/bin/pnpm\n" +
		"COPY --chmod=755 <<'BEX_PNPM' /usr/local/bin/pnpm\n" +
		"#!/bin/sh\n" +
		"if [ -z \"${NODE+x}\" ] && node=$(command -v node); then export NODE=\"$node\"; fi\n" +
		"PATH=\"/opt/bex/pnpm/node-gyp-bin:$PATH\" exec /opt/bex/pnpm/bin/pnpm \"$@\"\n" +
		"BEX_PNPM\n" +
		"COPY --chmod=755 <<'BEX_PNPX' /usr/local/bin/pnpx\n" +
		"#!/bin/sh\n" +
		"exec /usr/local/bin/pnpm dlx \"$@\"\n" +
		"BEX_PNPX\n" +
		"COPY --chmod=755 <<'BEX_NODE_GYP' /opt/bex/pnpm/node-gyp-bin/node-gyp\n" +
		"#!/bin/sh\n" +
		"if [ -n \"$npm_config_node_gyp\" ] && [ -f \"$npm_config_node_gyp\" ]; then exec \"$npm_config_node_gyp\" \"$@\"; fi\n" +
		"exec node /usr/local/lib/node_modules/npm/node_modules/node-gyp/bin/node-gyp.js \"$@\"\n" +
		"BEX_NODE_GYP\n"
}
