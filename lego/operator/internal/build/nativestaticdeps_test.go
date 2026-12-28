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
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
)

// staticDepsPackage is an npm static site whose build script runs a locked
// devDependency, as Eleventy's base blog runs cross-env (sweep358).
const staticDepsPackage = `{
  "name": "bex-static-deps-probe",
  "version": "1.0.0",
  "private": true,
  "scripts": {
    "build": "cross-env BEX_PROBE=built node build.js"
  },
  "devDependencies": {
    "cross-env": "7.0.3"
  }
}
`

// staticDepsBuild is the build script cross-env runs.
const staticDepsBuild = `require("fs").mkdirSync("_site", {recursive: true});
require("fs").writeFileSync("_site/index.html", "<p>" + process.env.BEX_PROBE + "</p>");
`

const staticDepsLock = `{
  "name": "bex-static-deps-probe",
  "version": "1.0.0",
  "lockfileVersion": 3,
  "requires": true,
  "packages": {
    "": {
      "name": "bex-static-deps-probe",
      "version": "1.0.0",
      "devDependencies": {
        "cross-env": "7.0.3"
      }
    },
    "node_modules/cross-env": {
      "version": "7.0.3",
      "resolved": "https://registry.npmjs.org/cross-env/-/cross-env-7.0.3.tgz",
      "integrity": "sha512-+/HKd6EgcQCJGh2PSjZuUitQBQynKor4wrFbRg4DtAgS1aWO+gU52xpH7M9ScGgXSYmAVS9bIJ8EzuaGw0oNAw==",
      "dev": true,
      "license": "MIT",
      "dependencies": {
        "cross-spawn": "^7.0.1"
      },
      "bin": {
        "cross-env": "src/bin/cross-env.js",
        "cross-env-shell": "src/bin/cross-env-shell.js"
      },
      "engines": {
        "node": ">=10.14",
        "npm": ">=6",
        "yarn": ">=1"
      }
    },
    "node_modules/cross-spawn": {
      "version": "7.0.6",
      "resolved": "https://registry.npmjs.org/cross-spawn/-/cross-spawn-7.0.6.tgz",
      "integrity": "sha512-uV2QOWP2nWzsy2aMp8aRibhi9dlzF5Hgh5SHaB9OiTGEyDTiJJyx0uy51QXdyWbtAHNua4XJzUKca3OzKUd3vA==",
      "dev": true,
      "license": "MIT",
      "dependencies": {
        "path-key": "^3.1.0",
        "shebang-command": "^2.0.0",
        "which": "^2.0.1"
      },
      "engines": {
        "node": ">= 8"
      }
    },
    "node_modules/isexe": {
      "version": "2.0.0",
      "resolved": "https://registry.npmjs.org/isexe/-/isexe-2.0.0.tgz",
      "integrity": "sha512-RHxMLp9lnKHGHRng9QFhRCMbYAcVpn69smSGcq3f36xjgVVWThj4qqLbTLlq7Ssj8B+fIQ1EuCEGI2lKsyQeIw==",
      "dev": true,
      "license": "ISC"
    },
    "node_modules/path-key": {
      "version": "3.1.1",
      "resolved": "https://registry.npmjs.org/path-key/-/path-key-3.1.1.tgz",
      "integrity": "sha512-ojmeN0qd+y0jszEtoY48r0Peq5dwMEkIlCOu6Q5f41lfkswXuKtYrhgoTpLnyIcHm24Uhqx+5Tqm2InSwLhE6Q==",
      "dev": true,
      "license": "MIT",
      "engines": {
        "node": ">=8"
      }
    },
    "node_modules/shebang-command": {
      "version": "2.0.0",
      "resolved": "https://registry.npmjs.org/shebang-command/-/shebang-command-2.0.0.tgz",
      "integrity": "sha512-kHxr2zZpYtdmrN1qDjrrX/Z1rR1kG8Dx+gkpK1G4eXmvXswmcE1hTWBWYUzlraYw1/yZp6YuDY77YtvbN0dmDA==",
      "dev": true,
      "license": "MIT",
      "dependencies": {
        "shebang-regex": "^3.0.0"
      },
      "engines": {
        "node": ">=8"
      }
    },
    "node_modules/shebang-regex": {
      "version": "3.0.0",
      "resolved": "https://registry.npmjs.org/shebang-regex/-/shebang-regex-3.0.0.tgz",
      "integrity": "sha512-7++dFhtcx3353uBaq8DDR4NuxBetBzC7ZQOhmTQInHEd6bSrXdiEyzCvG07Z44UYdLShWUyXt5M/yhz8ekcb1A==",
      "dev": true,
      "license": "MIT",
      "engines": {
        "node": ">=8"
      }
    },
    "node_modules/which": {
      "version": "2.0.2",
      "resolved": "https://registry.npmjs.org/which/-/which-2.0.2.tgz",
      "integrity": "sha512-BLI3Tl1TW3Pvl70l3yq3Y64i+awpwXqsGBYWkkqMtnbXgrMD+yj7rhW0kuEDxzJaYXGjEW5ogapKNMEKNMjibA==",
      "dev": true,
      "license": "ISC",
      "dependencies": {
        "isexe": "^2.0.0"
      },
      "bin": {
        "node-which": "bin/node-which"
      },
      "engines": {
        "node": ">= 8"
      }
    }
  }
}
`

// staticYarnLock is staticDepsPackage's Yarn Classic lockfile, pinning
// cross-spawn to 7.0.3 where a fresh resolution of ^7.0.1 takes a later 7.x,
// so a build shows whether the install kept the lockfile's versions (w8/m90).
const staticYarnLock = `# THIS IS AN AUTOGENERATED FILE. DO NOT EDIT THIS FILE DIRECTLY.
# yarn lockfile v1


cross-env@7.0.3:
  version "7.0.3"
  resolved "https://registry.yarnpkg.com/cross-env/-/cross-env-7.0.3.tgz#865264b29677dc015ba8418918965dd232fc54cf"
  integrity sha512-+/HKd6EgcQCJGh2PSjZuUitQBQynKor4wrFbRg4DtAgS1aWO+gU52xpH7M9ScGgXSYmAVS9bIJ8EzuaGw0oNAw==
  dependencies:
    cross-spawn "^7.0.1"

cross-spawn@^7.0.1:
  version "7.0.3"
  resolved "https://registry.yarnpkg.com/cross-spawn/-/cross-spawn-7.0.3.tgz#f73a85b9d5d41d045551c177e2882d4ac85728a6"
  integrity sha512-iRDPJKUPVEND7dHPO8rkbOnPpyDygcDFtWjpeWNCgy8WP2rXcxXL8TskReQl6OrB2G7+UJrags1q15Fudc7G6w==
  dependencies:
    path-key "^3.1.0"
    shebang-command "^2.0.0"
    which "^2.0.1"

isexe@^2.0.0:
  version "2.0.0"
  resolved "https://registry.yarnpkg.com/isexe/-/isexe-2.0.0.tgz#e8fbf374dc556ff8947a10dcb0572d633f2cfa10"
  integrity sha512-RHxMLp9lnKHGHRng9QFhRCMbYAcVpn69smSGcq3f36xjgVVWThj4qqLbTLlq7Ssj8B+fIQ1EuCEGI2lKsyQeIw==

path-key@^3.1.0:
  version "3.1.1"
  resolved "https://registry.yarnpkg.com/path-key/-/path-key-3.1.1.tgz#581f6ade658cbba65a0d3380de7753295054f375"
  integrity sha512-ojmeN0qd+y0jszEtoY48r0Peq5dwMEkIlCOu6Q5f41lfkswXuKtYrhgoTpLnyIcHm24Uhqx+5Tqm2InSwLhE6Q==

shebang-command@^2.0.0:
  version "2.0.0"
  resolved "https://registry.yarnpkg.com/shebang-command/-/shebang-command-2.0.0.tgz#ccd0af4f8835fbdc265b82461aaf0c36663f34ea"
  integrity sha512-kHxr2zZpYtdmrN1qDjrrX/Z1rR1kG8Dx+gkpK1G4eXmvXswmcE1hTWBWYUzlraYw1/yZp6YuDY77YtvbN0dmDA==
  dependencies:
    shebang-regex "^3.0.0"

shebang-regex@^3.0.0:
  version "3.0.0"
  resolved "https://registry.yarnpkg.com/shebang-regex/-/shebang-regex-3.0.0.tgz#ae16f1644d873ecad843b0307b143362d4c42172"
  integrity sha512-7++dFhtcx3353uBaq8DDR4NuxBetBzC7ZQOhmTQInHEd6bSrXdiEyzCvG07Z44UYdLShWUyXt5M/yhz8ekcb1A==

which@^2.0.1:
  version "2.0.2"
  resolved "https://registry.yarnpkg.com/which/-/which-2.0.2.tgz#7c6a8dd0a636a0327e10b59c9286eee93f3f51b1"
  integrity sha512-BLI3Tl1TW3Pvl70l3yq3Y64i+awpwXqsGBYWkkqMtnbXgrMD+yj7rhW0kuEDxzJaYXGjEW5ogapKNMEKNMjibA==
  dependencies:
    isexe "^2.0.0"
`

// staticYarnBuild publishes the cross-spawn version the install left and
// whether yarn.lock is still the committed one.
const staticYarnBuild = `const fs = require("fs");
const kept = fs.readFileSync("yarn.lock", "utf8") === fs.readFileSync("committed.lock", "utf8");
fs.mkdirSync("_site", {recursive: true});
fs.writeFileSync("_site/index.html", "<p>" + process.env.BEX_PROBE + " " + require("cross-spawn/package.json").version + " " + kept + "</p>");
`

// staticPnpmLock is staticDepsPackage's pnpm lockfile, pinning cross-spawn
// to 7.0.3 as staticYarnLock does, so a build shows whether the install kept
// the lockfile's versions (w41/m13).
const staticPnpmLock = `lockfileVersion: '9.0'

settings:
  autoInstallPeers: true
  excludeLinksFromLockfile: false

importers:

  .:
    devDependencies:
      cross-env:
        specifier: 7.0.3
        version: 7.0.3

packages:

  cross-env@7.0.3:
    resolution: {integrity: sha512-+/HKd6EgcQCJGh2PSjZuUitQBQynKor4wrFbRg4DtAgS1aWO+gU52xpH7M9ScGgXSYmAVS9bIJ8EzuaGw0oNAw==}
    engines: {node: '>=10.14', npm: '>=6', yarn: '>=1'}
    hasBin: true

  cross-spawn@7.0.3:
    resolution: {integrity: sha512-iRDPJKUPVEND7dHPO8rkbOnPpyDygcDFtWjpeWNCgy8WP2rXcxXL8TskReQl6OrB2G7+UJrags1q15Fudc7G6w==}
    engines: {node: '>= 8'}

  isexe@2.0.0:
    resolution: {integrity: sha512-RHxMLp9lnKHGHRng9QFhRCMbYAcVpn69smSGcq3f36xjgVVWThj4qqLbTLlq7Ssj8B+fIQ1EuCEGI2lKsyQeIw==}

  path-key@3.1.1:
    resolution: {integrity: sha512-ojmeN0qd+y0jszEtoY48r0Peq5dwMEkIlCOu6Q5f41lfkswXuKtYrhgoTpLnyIcHm24Uhqx+5Tqm2InSwLhE6Q==}
    engines: {node: '>=8'}

  shebang-command@2.0.0:
    resolution: {integrity: sha512-kHxr2zZpYtdmrN1qDjrrX/Z1rR1kG8Dx+gkpK1G4eXmvXswmcE1hTWBWYUzlraYw1/yZp6YuDY77YtvbN0dmDA==}
    engines: {node: '>=8'}

  shebang-regex@3.0.0:
    resolution: {integrity: sha512-7++dFhtcx3353uBaq8DDR4NuxBetBzC7ZQOhmTQInHEd6bSrXdiEyzCvG07Z44UYdLShWUyXt5M/yhz8ekcb1A==}
    engines: {node: '>=8'}

  which@2.0.2:
    resolution: {integrity: sha512-BLI3Tl1TW3Pvl70l3yq3Y64i+awpwXqsGBYWkkqMtnbXgrMD+yj7rhW0kuEDxzJaYXGjEW5ogapKNMEKNMjibA==}
    engines: {node: '>= 8'}
    hasBin: true

snapshots:

  cross-env@7.0.3:
    dependencies:
      cross-spawn: 7.0.3

  cross-spawn@7.0.3:
    dependencies:
      path-key: 3.1.1
      shebang-command: 2.0.0
      which: 2.0.2

  isexe@2.0.0: {}

  path-key@3.1.1: {}

  shebang-command@2.0.0:
    dependencies:
      shebang-regex: 3.0.0

  shebang-regex@3.0.0: {}

  which@2.0.2:
    dependencies:
      isexe: 2.0.0
`

// staticPnpmBuild publishes what staticYarnBuild does for a pnpm install,
// whose cross-spawn only cross-env can resolve.
const staticPnpmBuild = `const fs = require("fs");
const spawn = require.resolve("cross-spawn/package.json", {paths: [require.resolve("cross-env")]});
const kept = fs.readFileSync("pnpm-lock.yaml", "utf8") === fs.readFileSync("committed.lock", "utf8");
fs.mkdirSync("_site", {recursive: true});
fs.writeFileSync("_site/index.html", "<p>" + process.env.BEX_PROBE + " " + require(spawn).version + " " + kept + "</p>");
`

// A native Node static build carries the bex install step between the env
// loader and the exact authored command; a compute build, and a static build
// on another runtime, are unchanged (w8/m86).
func TestNativeStaticBuildInstallsDependenciesFirst(t *testing.T) {
	o := nativeOptions()
	o.StaticSite, o.Runtime, o.StartCommand = true, "", ""
	o.BuildCommand = "npm run build"
	df := nativeDockerfile(o)
	copyAt := strings.Index(df, "COPY --chmod=0755 <<'"+nativeStaticInstallEOF+"' "+nativeStaticInstallPath+"\n")
	run := shellJSON(nativeEnvLoaderPrefix + nativeStaticInstallStep + o.BuildCommand)
	if copyAt < 0 || !strings.Contains(df, run) || strings.Index(df, run) < copyAt || !strings.Contains(df, nativeStaticInstallScript) {
		t.Fatalf("static Dockerfile lacks the install step before the authored command:\n%s", df)
	}
	o.StaticPublishPath = "_site"
	if df := nativeDockerfile(o); !strings.Contains(df, shellJSON(nativeEnvLoaderPrefix+nativeStaticInstallStep+nativePublishCheckStep(o)+o.BuildCommand)) {
		t.Fatalf("a site publishing _site lacks the install step:\n%s", df)
	}
	rootPublish := func(p string) Options { r := o; r.StaticPublishPath = p; return r }
	for _, other := range []Options{nativeOptions(), func() Options { p := o; p.Runtime = "python"; return p }(), rootPublish("."), rootPublish("./"), rootPublish("/")} {
		if df := nativeDockerfile(other); strings.Contains(df, nativeStaticInstallPath) {
			t.Errorf("runtime %q static=%v publish %q gained the install step:\n%s", other.Runtime, other.StaticSite, other.StaticPublishPath, df)
		}
	}
}

// declaringManager is staticDepsPackage with a packageManager field.
func declaringManager(t *testing.T, manager string) string {
	t.Helper()
	pkg := strings.Replace(staticDepsPackage, `"private": true,`, `"private": true,`+"\n  \"packageManager\": \""+manager+"\",", 1)
	if pkg == staticDepsPackage {
		t.Fatal("staticDepsPackage no longer has the line packageManager follows")
	}
	return pkg
}

// The install step runs the one manager a project names, Yarn Classic and
// pnpm included (w8/m90, w41/m13), Yarn for an npm lockfile beside yarn.lock
// and frozen when locked (w41/028), pnpm for one beside pnpm-lock.yaml
// (w41/037), and names why it leaves any other project
// to the build command. A failed install, whatever its manager, ends the step
// with its own status (w41/m13, w41/027). It runs the step's
// own bash, with recording npm, yarn, pnpm and bundle first on PATH, so every
// decision is checked without a registry or Docker.
func TestNativeStaticInstallChoosesTheManager(t *testing.T) {
	if exec.Command("bash", "-c", "type mapfile").Run() != nil {
		t.Skip("needs bash 4 or later, as every toolchain image has")
	}
	// The stand-ins sit in the bin of a virtualenv the script is pointed at,
	// as the resolve phase's would hold pip (w41/035); noPython runs the
	// script as written, whose virtualenv this host has not got.
	venv, scripts := t.TempDir(), t.TempDir()
	stubs := filepath.Join(venv, "bin")
	must(t, os.Mkdir(stubs, 0o755))
	for _, tool := range []string{"npm", "yarn", "pnpm", "bundle", "pip"} {
		stub := "#!/bin/sh\necho " + tool + " \"$*\" >> \"$BEX_RAN\"\n[ \"$BEX_FAIL\" != " + tool + " ] || exit 3\n"
		must(t, os.WriteFile(filepath.Join(stubs, tool), []byte(stub), 0o755))
	}
	script, noVenv := filepath.Join(scripts, "install-deps"), filepath.Join(scripts, "install-deps-no-python")
	must(t, os.WriteFile(script, []byte(strings.ReplaceAll(nativeStaticInstallScript, nativePythonVenv, venv)), 0o644))
	must(t, os.WriteFile(noVenv, []byte(nativeStaticInstallScript), 0o644))
	const (
		npm        = "npm install --include=dev"
		yarn       = "yarn install --frozen-lockfile --production=false --non-interactive"
		yarnNoLock = "yarn install --production=false --non-interactive"
		pnpm       = "pnpm install --frozen-lockfile --prod=false"
		pnpmNoLock = "pnpm install --prod=false"
		pip        = "pip install -r requirements.txt"
	)
	berryLock := "# This file is generated by running \"yarn install\" inside your project.\n# Manual changes might be lost - proceed with caution!\n\n__metadata:\n  version: 8\n  cacheKey: 10\n"
	for _, tc := range []struct {
		name     string
		skip     string // SKIP_INSTALL_DEPS, when set
		fail     string // the tool that exits 3, when set
		noPython bool   // the resolve phase made no virtualenv
		files    map[string]string
		ran      string // the install command run, or "" for none
		log      string
		exit     int // the step's status: 3 when a failed install ends the build
	}{
		{name: "no package.json", files: map[string]string{"index.html": ""}},
		{name: "npm without a lockfile", files: map[string]string{"package.json": "{}"}, ran: npm, log: "==> Installing dependencies with npm...\n"},
		{name: "npm declared and locked", files: map[string]string{"package.json": declaringManager(t, "npm@10.9.0"), "package-lock.json": "{}"},
			ran: npm, log: "==> Installing dependencies with npm...\n"},
		{name: "Yarn Classic lockfile", files: map[string]string{"package.json": "{}", "yarn.lock": staticYarnLock}, ran: yarn, log: "==> Installing dependencies with Yarn...\n"},
		{name: "Yarn 1 declared", files: map[string]string{"package.json": declaringManager(t, "yarn@1.22.19"), "yarn.lock": staticYarnLock}, ran: yarn},
		{name: "a bare Yarn 1 major", files: map[string]string{"package.json": declaringManager(t, "yarn@1")}, ran: yarnNoLock},
		{name: "explicit false", skip: "false", files: map[string]string{"package.json": "{}", "yarn.lock": staticYarnLock}, ran: yarn},
		{name: "skip true", skip: "True", files: map[string]string{"package.json": "{}", "yarn.lock": staticYarnLock}, log: "Skipping dependency installation"},
		{name: "a Yarn 2+ lockfile", files: map[string]string{"package.json": "{}", "yarn.lock": berryLock}, log: "this is a Yarn 2+ project (yarn.lock)"},
		{name: "Yarn 2+ declared", files: map[string]string{"package.json": declaringManager(t, "yarn@4.5.0"), "yarn.lock": staticYarnLock},
			log: "this is a Yarn 2+ project (yarn.lock packageManager yarn@4.5.0)"},
		{name: "npm and Yarn lockfiles", files: map[string]string{"package.json": "{}", "package-lock.json": "{}", "yarn.lock": staticYarnLock},
			ran: yarn, log: "==> Installing dependencies with Yarn...\n"},
		{name: "an npm shrinkwrap beside Yarn 1 declared", files: map[string]string{"package.json": declaringManager(t, "yarn@1.22.22"), "npm-shrinkwrap.json": "{}", "yarn.lock": staticYarnLock},
			ran: yarn},
		{name: "a Yarn 2+ lockfile beside an npm lockfile", files: map[string]string{"package.json": "{}", "package-lock.json": "{}", "yarn.lock": berryLock},
			log: "this is a Yarn 2+ project (package-lock.json yarn.lock)"},
		{name: "npm declared against yarn.lock", files: map[string]string{"package.json": declaringManager(t, "npm@10.9.0"), "package-lock.json": "{}", "yarn.lock": staticYarnLock},
			log: "more than one package manager is named (package-lock.json yarn.lock packageManager npm@10.9.0)"},
		{name: "npm, Yarn and pnpm lockfiles", files: map[string]string{"package.json": "{}", "package-lock.json": "{}", "yarn.lock": staticYarnLock, "pnpm-lock.yaml": ""},
			log: "more than one package manager is named (package-lock.json yarn.lock pnpm-lock.yaml)"},
		{name: "Yarn and pnpm lockfiles", files: map[string]string{"package.json": "{}", "yarn.lock": staticYarnLock, "pnpm-lock.yaml": ""},
			log: "more than one package manager is named (yarn.lock pnpm-lock.yaml)"},
		{name: "a lockfile another manager declares against", files: map[string]string{"package.json": declaringManager(t, "pnpm@10.34.7"), "package-lock.json": "{}"},
			log: "more than one package manager is named (package-lock.json packageManager pnpm@10.34.7)"},
		{name: "a pnpm lockfile", files: map[string]string{"package.json": "{}", "pnpm-lock.yaml": ""}, ran: pnpm, log: "==> Installing dependencies with pnpm...\n"},
		{name: "pnpm declared and locked", files: map[string]string{"package.json": declaringManager(t, "pnpm@9.15.9"), "pnpm-lock.yaml": ""}, ran: pnpm},
		{name: "pnpm declared without a lockfile", files: map[string]string{"package.json": declaringManager(t, "pnpm@10.34.9")}, ran: pnpmNoLock},
		{name: "skip true with pnpm", skip: "true", files: map[string]string{"package.json": "{}", "pnpm-lock.yaml": ""}, log: "Skipping dependency installation"},
		{name: "pnpm and npm lockfiles", files: map[string]string{"package.json": "{}", "package-lock.json": "{}", "pnpm-lock.yaml": ""},
			ran: pnpm, log: "==> Installing dependencies with pnpm...\n"},
		{name: "an npm shrinkwrap beside pnpm declared", files: map[string]string{"package.json": declaringManager(t, "pnpm@10.34.7"), "npm-shrinkwrap.json": "{}", "pnpm-lock.yaml": ""},
			ran: pnpm},
		{name: "npm declared against pnpm-lock.yaml", files: map[string]string{"package.json": declaringManager(t, "npm@10.9.0"), "package-lock.json": "{}", "pnpm-lock.yaml": ""},
			log: "more than one package manager is named (package-lock.json pnpm-lock.yaml packageManager npm@10.9.0)"},
		{name: "Bun", files: map[string]string{"package.json": "{}", "bun.lock": ""}, log: "this is a bun project (bun.lock)"},
		{name: "a locked Gemfile", files: map[string]string{"Gemfile": "", "Gemfile.lock": ""}, ran: "bundle install", log: "==> Installing dependencies with bundler...\n"},
		{name: "a Gemfile beside a skipped manager", files: map[string]string{"Gemfile": "", "package.json": "{}", "bun.lock": ""},
			ran: "bundle install", log: "this is a bun project"},
		{name: "a Gemfile beside npm", files: map[string]string{"Gemfile": "", "package.json": "{}"}, ran: npm + "\nbundle install", log: "==> Installing dependencies with npm...\n==> Installing dependencies with bundler...\n"},
		{name: "a Gemfile beside pnpm", files: map[string]string{"Gemfile": "", "package.json": "{}", "pnpm-lock.yaml": ""}, ran: pnpm + "\nbundle install"},
		{name: "skip true with a Gemfile", skip: "true", files: map[string]string{"Gemfile": "", "package.json": "{}"}, log: "Skipping dependency installation"},
		{name: "a failed pnpm install ends the build", fail: "pnpm", files: map[string]string{"Gemfile": "", "package.json": "{}", "pnpm-lock.yaml": ""},
			ran: pnpm, exit: 3},
		{name: "a failed Yarn install ends the build", fail: "yarn", files: map[string]string{"package.json": "{}", "yarn.lock": staticYarnLock}, ran: yarn, exit: 3},
		{name: "a failed npm install ends the build", fail: "npm", files: map[string]string{"Gemfile": "", "package.json": "{}"}, ran: npm, exit: 3},
		{name: "a failed Bundler install ends the build", fail: "bundle", files: map[string]string{"Gemfile": ""}, ran: "bundle install", exit: 3},
		{name: "a failed Bundler install after npm ends the build", fail: "bundle", files: map[string]string{"Gemfile": "", "package.json": "{}"},
			ran: npm + "\nbundle install", log: "==> Installing dependencies with bundler...\n", exit: 3},
		{name: "a requirements.txt", files: map[string]string{"requirements.txt": "mkdocs==1.6.1\n"}, ran: pip,
			log: "==> Installing dependencies from requirements.txt...\n"},
		{name: "a requirements.txt after npm and Bundler", files: map[string]string{"requirements.txt": "", "Gemfile": "", "package.json": "{}"},
			ran: npm + "\nbundle install\n" + pip,
			log: "==> Installing dependencies with npm...\n==> Installing dependencies with bundler...\n==> Installing dependencies from requirements.txt...\n"},
		{name: "a requirements.txt beside a skipped manager", files: map[string]string{"requirements.txt": "", "package.json": "{}", "bun.lock": ""},
			ran: pip, log: "this is a bun project"},
		{name: "skip true with a requirements.txt", skip: "TRUE", files: map[string]string{"requirements.txt": ""}, log: "Skipping dependency installation"},
		{name: "a requirements.txt without Python", noPython: true, files: map[string]string{"requirements.txt": ""},
			log: "==> Not installing requirements.txt dependencies automatically: Python is not available; install them in the build command\n"},
		{name: "a failed pip install ends the build", fail: "pip", files: map[string]string{"requirements.txt": ""}, ran: pip, exit: 3},
		{name: "a failed pip install after npm ends the build", fail: "pip", files: map[string]string{"requirements.txt": "", "package.json": "{}"},
			ran: npm + "\n" + pip, log: "==> Installing dependencies from requirements.txt...\n", exit: 3},
		{name: "a failed npm install leaves requirements.txt alone", fail: "npm", files: map[string]string{"requirements.txt": "", "package.json": "{}"},
			ran: npm, exit: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range tc.files {
				must(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644))
			}
			ranFile := filepath.Join(t.TempDir(), "ran")
			cmd := exec.Command("bash", script)
			if tc.noPython {
				cmd = exec.Command("bash", noVenv)
			}
			cmd.Dir, cmd.Env = dir, []string{"PATH=" + stubs + ":/usr/bin:/bin", "BEX_RAN=" + ranFile, "BEX_FAIL=" + tc.fail}
			if tc.skip != "" {
				cmd.Env = append(cmd.Env, "SKIP_INSTALL_DEPS="+tc.skip)
			}
			out, _ := cmd.CombinedOutput()
			ran, _ := os.ReadFile(ranFile)
			if cmd.ProcessState.ExitCode() != tc.exit || strings.TrimSpace(string(ran)) != tc.ran || !strings.Contains(string(out), tc.log) {
				t.Fatalf("step exited %d, want %d; ran %q, want %q; log lacks %q:\n%s", cmd.ProcessState.ExitCode(), tc.exit, ran, tc.ran, tc.log, out)
			}
			last := nativeStaticInstallDone
			if tc.exit != 0 {
				last = nativeStaticInstallFailed
			}
			if !strings.HasSuffix("\n"+string(out), "\n"+last+"\n") {
				t.Fatalf("a step that exited %d does not end with %q:\n%s", tc.exit, last, out)
			}
		})
	}
}

// w8-routine/468: a static site's log names its build command after the
// automatic install and its output, as Render's does, and before the
// command's own output: the install step's real output, run with a stand-in
// Yarn, through the log filter. A skipped install, a cached step and a failed
// command name it exactly once, the install's last line never reaches the log
// or the failure reason, and a service's step (no install) names it at once.
func TestNativeStaticBuildAnnouncesItsCommandAfterTheInstall(t *testing.T) {
	if exec.Command("bash", "-c", "type mapfile").Run() != nil {
		t.Skip("needs bash 4 or later, as every toolchain image has")
	}
	stubs, script, src := t.TempDir(), filepath.Join(t.TempDir(), "install-deps"), t.TempDir()
	must(t, os.WriteFile(filepath.Join(stubs, "yarn"), []byte("#!/bin/sh\necho 'yarn install v1.22.22'\necho 'Done in 1.03s.'\n"), 0o755))
	must(t, os.WriteFile(script, []byte(nativeStaticInstallScript), 0o644))
	must(t, os.WriteFile(filepath.Join(src, "package.json"), []byte("{}"), 0o644))
	must(t, os.WriteFile(filepath.Join(src, "yarn.lock"), []byte(staticYarnLock), 0o644))
	installOutput := func(skip string) []string {
		t.Helper()
		cmd := exec.Command("bash", script)
		cmd.Dir, cmd.Env = src, []string{"PATH=" + stubs + ":/usr/bin:/bin", "SKIP_INSTALL_DEPS=" + skip}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("install step: %v\n%s", err, out)
		}
		lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
		if lines[len(lines)-1] != nativeStaticInstallDone {
			t.Fatalf("the install step's last line is not %q:\n%s", nativeStaticInstallDone, out)
		}
		return lines
	}

	o := publishCheckOptions("out")
	o.BuildCommand = "yarn build"
	named := rendersShellLine("Running build command 'yarn build'...") + "\n"
	uploading := rendersRuntimeLine("Uploading build...") + "\n"
	installed := "==> Installing dependencies with Yarn...\nyarn install v1.22.22\nDone in 1.03s.\n"
	for _, tc := range []struct {
		name, skip, end, want string
		exit                  int
	}{
		{name: "install, then the command", end: "DONE", want: installed + named + "built\n" + uploading},
		{name: "SKIP_INSTALL_DEPS=true", skip: "true", end: "DONE",
			want: "==> Skipping dependency installation (SKIP_INSTALL_DEPS=true)\n" + named + "built\n" + uploading},
		{name: "cached", end: "CACHED",
			want: named + "==> Reusing the cached result: nothing the build command reads has changed since an earlier build\n" + uploading},
		{name: "the command fails", end: "3", exit: 1,
			want: installed + named + "built\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := append(installOutput(tc.skip), "built")
			log, message, exit := runBuildkit(t, o, nativeRunTranscript(o, output, tc.end), tc.exit)
			if log != tc.want {
				t.Fatalf("exit %d, log:\n%q\nwant:\n%q", exit, log, tc.want)
			}
			if tc.exit == 0 {
				return
			}
			obs := failedBuildkit(t, o, exit, message)
			if obs.FailedStep != nativeBuildCommandStep ||
				!strings.HasSuffix(obs.Tail, "Done in 1.03s.\nbuilt\nerror: build command 'yarn build' exited with code 3") {
				t.Errorf("FailedStep, Tail = %q, %q; want the build command's step and output alone", obs.FailedStep, obs.Tail)
			}
		})
	}

	service := nativeLogOptions("npm run build")
	log, _, _ := runBuildkit(t, service, nativeRunTranscript(service, []string{"built"}, "DONE"), 0)
	if want := rendersShellLine("Running build command 'npm run build'...") + "\nbuilt\n" + uploading; log != want {
		t.Errorf("a service's log:\n%q\nwant:\n%q", log, want)
	}
}

// w41/m13, w41/027, w41/035: a failed install ends a static site's build
// where Render's does, before its command, whatever the manager: the log
// keeps the manager's own error as its last line, as Render's does before
// `==> Build failed 😞`, and never names the command. The failure reason names the
// dependency installation step, its exit and SKIP_INSTALL_DEPS=true, with
// the manager's status as the build's exit. A build with no command reads
// the same. The install step's real output, run with a stand-in manager,
// goes through the log filter.
func TestNativeStaticInstallFailureEndsTheBuild(t *testing.T) {
	if exec.Command("bash", "-c", "type mapfile").Run() != nil {
		t.Skip("needs bash 4 or later, as every toolchain image has")
	}
	verdict := "dependency installation exited with code 1. Set SKIP_INSTALL_DEPS=true to install dependencies in the build command instead"
	for _, tc := range []struct {
		manager, tool, refusal, command string
		files                           []string
	}{
		{manager: "with pnpm", tool: "pnpm", command: "pnpm build", files: []string{"package.json", "pnpm-lock.yaml"},
			refusal: ` ERR_PNPM_OUTDATED_LOCKFILE  Cannot install with "frozen-lockfile" because pnpm-lock.yaml is not up to date with <ROOT>/package.json`},
		// Render's own npm failure, a static site's E404 (Render community
		// forum topic 16343, 2023-10-22).
		{manager: "with npm", tool: "npm", command: "npm run build", files: []string{"package.json", "package-lock.json"},
			refusal: "npm ERR! 404 Not Found - GET https://registry.npmjs.org/bex-no-such-package - Not found"},
		{manager: "with bundler", tool: "bundle", command: "bundle exec jekyll build", files: []string{"Gemfile"},
			refusal: "Could not find gem 'bex-no-such-gem' in rubygems repository https://rubygems.org/ or installed locally."},
		// Render's pip install ended a static site's build before its npm ci
		// (franciszver/ElevareAI#18, 2026-07-17).
		{manager: "from requirements.txt", tool: "pip", command: "mkdocs build", files: []string{"requirements.txt"},
			refusal: "ERROR: No matching distribution found for bex-no-such-package==1.0"},
	} {
		// The stand-in sits in the bin of the virtualenv the step is pointed
		// at, where the resolve phase's pip would be (w41/035).
		src, venv, script := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "install-deps")
		stubs := filepath.Join(venv, "bin")
		must(t, os.Mkdir(stubs, 0o755))
		must(t, os.WriteFile(script, []byte(strings.ReplaceAll(nativeStaticInstallScript, nativePythonVenv, venv)), 0o644))
		must(t, os.WriteFile(filepath.Join(stubs, tc.tool), []byte("#!/bin/sh\ncat \"$0.out\"\nexit 1\n"), 0o755))
		must(t, os.WriteFile(filepath.Join(stubs, tc.tool+".out"), []byte(tc.refusal+"\n"), 0o644))
		for _, name := range tc.files {
			must(t, os.WriteFile(filepath.Join(src, name), []byte("{}"), 0o644))
		}
		cmd := exec.Command("bash", script)
		cmd.Dir, cmd.Env = src, []string{"PATH=" + stubs + ":/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		if code := cmd.ProcessState.ExitCode(); code != 1 {
			t.Fatalf("%s: install step = %v, exit %d, want the manager's 1:\n%s", tc.manager, err, code, out)
		}
		output := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
		installed := "==> Installing dependencies " + tc.manager + "...\n" + tc.refusal
		for _, command := range []string{tc.command, ""} {
			o := publishCheckOptions("dist")
			o.Runtime, o.BuildCommand = "node", command
			log, message, exit := runBuildkit(t, o, nativeRunTranscript(o, output, "1"), 1)
			if want := installed + "\n"; exit == 0 || log != want {
				t.Fatalf("%s, command %q: exit %d, log:\n%q\nwant:\n%q", tc.manager, command, exit, log, want)
			}
			obs := failedBuildkit(t, o, exit, message)
			if obs.FailedStep != nativeInstallStep || obs.Tail != installed+"\nerror: "+verdict ||
				obs.ExitCode == nil || *obs.ExitCode != 1 {
				t.Errorf("%s, command %q: FailedStep, Tail, ExitCode = %q, %q, %v; want the install's step, the manager's output and its status", tc.manager, command, obs.FailedStep, obs.Tail, obs.ExitCode)
			}
		}
	}
	// The command's own failure after an install that went through is still
	// the command's.
	o := publishCheckOptions("dist")
	o.Runtime, o.BuildCommand = "node", "pnpm build"
	ran := []string{"==> Installing dependencies with pnpm...", "Done in 1s", nativeStaticInstallDone, "boom"}
	_, message, exit := runBuildkit(t, o, nativeRunTranscript(o, ran, "1"), 1)
	if obs := failedBuildkit(t, o, exit, message); obs.FailedStep != nativeBuildCommandStep || !strings.HasSuffix(obs.Tail, "boom\nerror: build command 'pnpm build' exited with code 1") {
		t.Errorf("FailedStep, Tail = %q, %q; want the build command's", obs.FailedStep, obs.Tail)
	}
}

// w41/033: a phase writes the tail of its output that fits its share of the
// pod's termination messages (classifyPrelude), 1,536 bytes in a static
// site's build pod of eight phases. BuildKit prints the step's whole process,
// bex's env loader, install step and publish check around the command, in its
// ERROR line, its summary's header and its verdict, so the cut falls inside
// one of them. The failure reason still reads like the build log: the output
// as printed, then the verdict, without bex's script, the install step's
// marker, BuildKit's stamps or its `------`. That holds for an install that
// failed and for a build command that failed after one, at 1.5 KiB and
// wherever else the cut falls before the output; a cut inside the output
// keeps the lines it left whole.
func TestAStaticSiteFailureReasonSurvivesACutTranscript(t *testing.T) {
	o := publishCheckOptions("dist")
	o.Runtime, o.BuildCommand = "node", "pnpm build"
	cache := s3CacheOpts()
	o.BuildCache, o.CacheStore, o.CacheSaveImage, o.NativeResolverImage = true, cache.CacheStore, cache.CacheSaveImage, "bex:resolver"
	if spec := BuildJob(o, o.ImageRef()).Spec.Template.Spec; len(spec.InitContainers)+len(spec.Containers) != 8 {
		t.Fatalf("the static site's build pod has %d phases, want production's 8", len(spec.InitContainers)+len(spec.Containers))
	}
	reason := func(message string) Observation {
		return failureDetail(o, []corev1.Pod{{Status: corev1.PodStatus{InitContainerStatuses: []corev1.ContainerStatus{{
			Name: buildkitPhase, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: ExitTenantError, Message: message}},
		}}}}})
	}
	for _, tc := range []struct {
		failed, step, verdict string
		output                []string
	}{
		{"an install", nativeInstallStep, fmt.Sprintf(nativeStaticInstallVerdict, "1"), []string{
			"==> Installing dependencies with pnpm...",
			` ERR_PNPM_OUTDATED_LOCKFILE  Cannot install with "frozen-lockfile" because pnpm-lock.yaml is not up to date with <ROOT>/package.json`,
			"",
			`Note that in CI environments this setting is true by default. If you still need to run install in such cases, use "pnpm install --no-frozen-lockfile"`,
			"",
			"  Failure reason:",
			`  specifiers in the lockfile ({"@vitejs/plugin-react":"^4.3.1","react":"^18.3.1","vite":"^5.4.0"}) don't match specs in package.json ({"@vitejs/plugin-react":"^4.3.1","react":"^18.3.1","react-dom":"^18.3.1","vite":"^5.4.0"})`,
			nativeStaticInstallFailed,
		}},
		{"a build command", nativeBuildCommandStep, "build command 'pnpm build' exited with code 1", []string{
			nativeStaticInstallDone,
			"> site@0.1.0 build /opt/render/project/src",
			"> vite build",
			"",
			"vite v5.4.0 building for production...",
			"✓ 3 modules transformed.",
			"x Build failed in 41ms",
			"error during build:",
			`[vite]: Rollup failed to resolve import "./missing" from "/opt/render/project/src/src/main.ts".`,
			"This is most likely unintended because it can break your application at runtime.",
			"    at viteWarn (file:///opt/render/project/src/node_modules/vite/dist/node/chunks/dep-BWSbWtLw.js:65839:17)",
			"    at onRollupWarning (file:///opt/render/project/src/node_modules/vite/dist/node/chunks/dep-BWSbWtLw.js:65871:5)",
			" ELIFECYCLE  Command failed with exit code 1.",
		}},
	} {
		// What the log shows of the output from line k on, then the verdict.
		printedFrom := func(k int) string {
			printed := slices.DeleteFunc(slices.Clone(tc.output[k:]), func(l string) bool {
				return l == nativeStaticInstallDone || l == nativeStaticInstallFailed
			})
			return strings.TrimSpace(strings.Join(append(printed, "error: "+tc.verdict), "\n"))
		}
		transcript := nativeRunTranscript(o, tc.output, "1")
		header := strings.Index(transcript, "\n------\n > [") + len("\n------\n")
		body := header + strings.IndexByte(transcript[header:], '\n') + 1
		last := strings.LastIndex(transcript[:strings.LastIndex(transcript, "\n------\n")], "\n") + 1
		_, message, exit := runBuildkit(t, o, transcript, 1)
		if start := len(transcript) - len(strings.TrimPrefix(message, phaseExitMarker+"1\n")); len(message) != podTerminationMessageBytes/8 || start <= header || start >= body-1 {
			t.Fatalf("%s: the phase kept %d bytes from byte %d, want 1,536 from inside the step's header (bytes %d to %d):\n%s", tc.failed, len(message), start, header, body, transcript)
		}
		obs := failedBuildkit(t, o, exit, message)
		if obs.FailedStep != tc.step || obs.Tail != printedFrom(0) || obs.ExitCode == nil || *obs.ExitCode != 1 {
			t.Errorf("%s: FailedStep, Tail, ExitCode = %q, %q, %v; want %q, %q, 1", tc.failed, obs.FailedStep, obs.Tail, obs.ExitCode, tc.step, printedFrom(0))
		}
		for start := 0; start <= last; start++ {
			want := printedFrom(0)
			if start >= body {
				split := strings.Count(transcript[body:start], "\n")
				if transcript[start-1] != '\n' {
					split++
				}
				want = printedFrom(split)
			}
			if obs := reason(phaseExitMarker + "1\n" + transcript[start:]); obs.FailedStep != tc.step || obs.Tail != want {
				t.Fatalf("%s, cut at byte %d of %d: FailedStep, Tail = %q, %q; want %q, %q", tc.failed, start, len(transcript), obs.FailedStep, obs.Tail, tc.step, want)
			}
		}
	}
}

// TestNativeStaticInstallReportsAuditAndFunding proves w6/230 against real
// npm and a local mock registry (no network, no Docker): the automatic npm
// install prints npm's audit and funding summaries, those lines pass through
// nativeLogDisplay into the build log untouched, and a failed audit endpoint
// leaves the install's outcome alone.
func TestNativeStaticInstallReportsAuditAndFunding(t *testing.T) {
	if exec.Command("bash", "-c", "type mapfile").Run() != nil {
		t.Skip("needs bash 4 or later, as every toolchain image has")
	}
	npmPath, err := exec.LookPath("npm")
	if err != nil {
		t.Skip("needs npm on PATH")
	}
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs node on PATH")
	}
	pkgJSON := `{"name":"bex-audit-probe","version":"1.0.0","funding":"https://example.com/sponsor"}` + "\n"
	var tgz bytes.Buffer
	gz := gzip.NewWriter(&tgz)
	tw := tar.NewWriter(gz)
	must(t, tw.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o644, Size: int64(len(pkgJSON))}))
	_, err = tw.Write([]byte(pkgJSON))
	must(t, err)
	must(t, tw.Close())
	must(t, gz.Close())
	tarball := tgz.Bytes()
	sum := sha512.Sum512(tarball)
	integrity := "sha512-" + base64.StdEncoding.EncodeToString(sum[:])

	script := filepath.Join(t.TempDir(), "install-deps")
	must(t, os.WriteFile(script, []byte(nativeStaticInstallScript), 0o644))
	pathEnv := filepath.Dir(npmPath)
	if nodeDir := filepath.Dir(nodePath); nodeDir != pathEnv {
		pathEnv += ":" + nodeDir
	}
	pathEnv += ":/usr/bin:/bin"

	for _, tc := range []struct {
		name      string
		auditFail bool
		wantLog   []string
		absentLog []string
	}{
		{
			name: "prints audit and funding summaries",
			wantLog: []string{
				"==> Installing dependencies with npm...",
				"added 1 package, and audited 2 packages in",
				"1 package is looking for funding",
				"  run `npm fund` for details",
				"1 high severity vulnerability",
				"npm audit",
			},
			absentLog: []string{"Automatic dependency installation failed"},
		},
		{
			name:      "failed audit request leaves the install alone",
			auditFail: true,
			wantLog: []string{
				"==> Installing dependencies with npm...",
				"added 1 package in",
				"1 package is looking for funding",
				"  run `npm fund` for details",
			},
			absentLog: []string{
				"audited",
				"Automatic dependency installation failed",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var auditHits atomic.Int32
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/bex-audit-probe":
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(map[string]any{
						"name":      "bex-audit-probe",
						"dist-tags": map[string]string{"latest": "1.0.0"},
						"versions": map[string]any{
							"1.0.0": map[string]any{
								"name":    "bex-audit-probe",
								"version": "1.0.0",
								"funding": "https://example.com/sponsor",
								"dist": map[string]string{
									"tarball":   srv.URL + "/bex-audit-probe/-/bex-audit-probe-1.0.0.tgz",
									"integrity": integrity,
								},
							},
						},
					})
				case "/bex-audit-probe/-/bex-audit-probe-1.0.0.tgz":
					w.Header().Set("Content-Type", "application/octet-stream")
					_, _ = w.Write(tarball)
				case "/-/npm/v1/security/advisories/bulk":
					auditHits.Add(1)
					if tc.auditFail {
						http.Error(w, "audit unavailable", http.StatusInternalServerError)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"bex-audit-probe":[{"id":1000001,"url":"https://github.com/advisories/GHSA-0000-0000-0000","title":"Test advisory","severity":"high","vulnerable_versions":">=1.0.0"}]}`))
				case "/-/npm/v1/security/audits/quick":
					auditHits.Add(1)
					http.Error(w, "audit unavailable", http.StatusInternalServerError)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			dir := t.TempDir()
			must(t, os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"site","version":"1.0.0","private":true,"dependencies":{"bex-audit-probe":"1.0.0"}}`+"\n"), 0o644))
			cmd := exec.Command("bash", script)
			cmd.Dir = dir
			cmd.Env = []string{
				"PATH=" + pathEnv,
				"HOME=" + t.TempDir(),
				"npm_config_registry=" + srv.URL,
				"npm_config_cache=" + filepath.Join(t.TempDir(), "cache"),
				"npm_config_update_notifier=false",
			}
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("install step failed: %v\n%s", err, out)
			}
			if auditHits.Load() == 0 {
				t.Fatalf("expected npm to query the audit endpoint, got 0 requests:\n%s", out)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "node_modules", "bex-audit-probe", "package.json")); statErr != nil {
				t.Fatalf("package not installed: %v\n%s", statErr, out)
			}
			text := string(out)
			for _, want := range tc.wantLog {
				if !strings.Contains(text, want) {
					t.Errorf("install output lacks %q:\n%s", want, text)
				}
			}
			for _, absent := range tc.absentLog {
				if strings.Contains(text, absent) {
					t.Errorf("install output unexpectedly carries %q:\n%s", absent, text)
				}
			}
			// Build log rendering (nativeLogDisplay) preserves every line of npm's output.
			o := publishCheckOptions("dist")
			o.Runtime, o.BuildCommand = "node", ""
			lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
			buildLog, _, exit := runBuildkit(t, o, nativeRunTranscript(o, lines, "DONE"), 0)
			if exit != 0 {
				t.Fatalf("buildkit log display exited %d:\n%s", exit, buildLog)
			}
			for _, want := range tc.wantLog {
				if !strings.Contains(buildLog, want) {
					t.Errorf("build log lacks %q:\n%s", want, buildLog)
				}
			}
		})
	}
}

// TestNativeStaticBuildRunsTheInstallStep is the static install step's
// execution gate: the generated static image installs an npm (w8/m86), Yarn
// Classic (w8/m90) or pnpm (w41/m13) project's dependencies, devDependencies
// included whatever NODE_ENV, and a Gemfile project's gems with the Ruby it
// selects (w8/m105), before the unchanged build command — Render's Jekyll
// quickstart included; pnpm runs the version packageManager names and
// refuses a stale lockfile, as Yarn does beside an npm lockfile too (w41/028)
// and pnpm installs beside one (w41/037),
// and a failed install ends the build before its command, whatever the
// manager; SKIP_INSTALL_DEPS=true leaves installing to the build command; a
// project with no package.json keeps its former behavior. A requirements.txt
// is pip-installed (w41/035), and the command runs Poetry and uv on the
// site's Python (w41/m16), also at Render's own directories (w41/042).
// Opt-in: needs Docker and network for npm, RubyGems and PyPI.
func TestNativeStaticBuildRunsTheInstallStep(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build the generated image")
	}
	withLock := map[string]string{"package.json": staticDepsPackage, "package-lock.json": staticDepsLock, "build.js": staticDepsBuild}
	withYarnLock := map[string]string{"package.json": staticDepsPackage, "yarn.lock": staticYarnLock, "committed.lock": staticYarnLock, "build.js": staticYarnBuild}
	const yarnBuilt = "<p>built 7.0.3 true</p>"
	withPnpm := func(manager string) map[string]string {
		src := map[string]string{"package.json": staticDepsPackage, "pnpm-lock.yaml": staticPnpmLock, "committed.lock": staticPnpmLock, "build.js": staticPnpmBuild}
		if manager != "" {
			src["package.json"] = declaringManager(t, manager)
		}
		return src
	}
	stalePackage := strings.Replace(staticDepsPackage, `"cross-env": "7.0.3"`, `"cross-env": "7.0.3",`+"\n    \"is-number\": \"7.0.0\"", 1)
	stalePnpm := withPnpm("")
	stalePnpm["package.json"] = stalePackage
	// Render's Yarn install beside an npm lockfile (w41/028): the lockfiles
	// pin different cross-spawn versions, so the published one names the
	// manager that installed.
	yarnBesideNpm := maps.Clone(withYarnLock)
	yarnBesideNpm["package-lock.json"] = staticDepsLock
	staleYarnBesideNpm := maps.Clone(yarnBesideNpm)
	staleYarnBesideNpm["package.json"] = stalePackage
	const pnpmBuilt = "<p>built 7.0.3 true</p>"
	// Render's pnpm install beside an npm lockfile (w41/037): npm's lockfile
	// pins cross-spawn 7.0.6 and pnpm's 7.0.3, and the stale case runs
	// Roman-De-Las-Heras/Portfolio's build command, which never starts.
	pnpmBesideNpm := withPnpm("")
	pnpmBesideNpm["package-lock.json"] = staticDepsLock
	stalePnpmBesideNpm := maps.Clone(pnpmBesideNpm)
	stalePnpmBesideNpm["package.json"] = stalePackage
	gems := map[string]string{"Gemfile": staticGemfile, "Gemfile.lock": staticGemfileLock, "committed.lock": staticGemfileLock,
		"build.rb": staticGemBuild, ".ruby-version": "3.3.5\n"}
	// The exact release .ruby-version names (w8/m91).
	gemsBuilt := "<p>13.2.1 3.1.8 0.3 UTF-8 3.3.5 true</p>"
	rubyDefault, _ := nativeToolchains[nativeRubyRuntime].find(nativeToolchains[nativeRubyRuntime].defaultLine)
	gemsDefault := maps.Clone(gems)
	delete(gemsDefault, ".ruby-version")
	gemsDefaultBuilt := "<p>13.2.1 3.1.8 0.3 UTF-8 " + rubyDefault.version + " true</p>"
	gemsWithNpm := maps.Clone(withLock)
	maps.Copy(gemsWithNpm, gems)
	jekyll := sourceTree(t, "testdata/render-jekyll")
	// A requirements.txt pinning Markdown, whose console script the command
	// runs from the virtualenv, publishing what pip installed and with which
	// Python (w41/035).
	pythonDefault, _ := nativeToolchains[nativePythonRuntime].find(nativeToolchains[nativePythonRuntime].defaultLine)
	python312, _ := nativeToolchains[nativePythonRuntime].find("3.12")
	pipSite := map[string]string{"requirements.txt": "Markdown==3.7\n", "index.md": "# pip\n"}
	const pipBuild = `mkdir -p _site && python -c 'import markdown, sys; print(markdown.__version__, sys.version.split()[0], sys.prefix)' > _site/index.html && markdown_py index.md >> _site/index.html`
	pipBuilt := func(python string) string { return "3.7 " + python + " " + nativePythonVenv + "\n<h1>pip</h1>" }
	pipWithNpm := maps.Clone(withLock)
	maps.Copy(pipWithNpm, pipSite)
	// A Poetry project and a uv project in the root, each installed by the
	// command with the tool the resolve phase added, into the site's
	// virtualenv on its Python, and a site whose only Python signal is
	// PYTHON_VERSION, whose command runs pip itself (w41/m16).
	poetrySite := map[string]string{"pyproject.toml": staticPyproject + "\n[tool.poetry]\npackage-mode = false\n", "index.md": "# poetry\n"}
	const poetryBuild = `poetry install --no-root && mkdir -p _site && poetry --version > _site/index.html && poetry run python -c 'import markdown, sys; print(markdown.__version__, sys.version.split()[0], sys.prefix)' >> _site/index.html && poetry run markdown_py index.md >> _site/index.html`
	poetryBuilt := func(poetry string) string {
		return "Poetry (version " + poetry + ")\n3.7 " + pythonDefault.version + " " + nativePythonVenv + "\n<h1>poetry</h1>"
	}
	uvSite := map[string]string{"pyproject.toml": staticPyproject, "uv.lock": staticUVLock, "index.md": "# uv\n"}
	const uvBuild = `uv sync --locked && mkdir -p _site && uv --version | cut -d' ' -f1-2 > _site/index.html && uv run python -c 'import markdown, os, sys; print(markdown.__version__, sys.version.split()[0], sys.prefix, os.environ["UV_NO_MANAGED_PYTHON"])' >> _site/index.html && uv run markdown_py index.md >> _site/index.html`
	uvBuilt := "uv " + uvDefault(time.Time{}) + "\n3.7 " + pythonDefault.version + " " + nativePythonVenv + " 1\n<h1>uv</h1>"
	// A command written against Render's own directories, as a 2024 build
	// script put Poetry's first on PATH, runs both tools there and still the
	// site's Python (w41/042).
	const renderDirsBuild = `export PATH="/opt/render/project/poetry/bin:$PATH" && poetry install --no-root && mkdir -p _site && /opt/render/project/poetry/bin/poetry --version > _site/index.html && /opt/render/project/uv/bin/uv --version | cut -d' ' -f1-2 >> _site/index.html && command -v python >> _site/index.html && poetry run markdown_py index.md >> _site/index.html`
	// The same projects in docs/, whose only Python signal is the command
	// that changes into it (w41/041). uv syncs docs/.venv, on the site's
	// Python.
	inDocs := func(src map[string]string) map[string]string {
		docs := map[string]string{}
		for name, content := range src {
			docs["docs/"+name] = content
		}
		return docs
	}
	docsBuild := func(build string) string {
		return "cd docs && " + strings.ReplaceAll(build, "_site", "../_site")
	}
	uvDocsBuilt := strings.Replace(uvBuilt, nativePythonVenv, NativeWorkdir+"/docs/.venv", 1)
	for i, tc := range []struct {
		name, command, publish string
		env, src               map[string]string
		want                   string // the published index, or "" when the build must fail
		wantIn                 string // instead, a string the published index carries
		log                    string // a line the build log must carry
		fails                  string // a failing build's own error, when not cross-env's 127
		installFails           bool   // the install ended the build before its command
	}{
		{name: "locked npm project", command: "npm run build", src: withLock, want: "<p>built</p>", log: "audited 8 packages"},
		{name: "NODE_ENV production keeps build tools", command: "npm run build", env: map[string]string{"NODE_ENV": "production"}, src: withLock, want: "<p>built</p>"},
		{name: "manifest without a lockfile", command: "npm run build", src: map[string]string{"package.json": staticDepsPackage, "build.js": staticDepsBuild}, want: "<p>built</p>"},
		{name: "explicit false installs", command: "npm run build", env: map[string]string{"SKIP_INSTALL_DEPS": "false"}, src: withLock, want: "<p>built</p>"},
		{name: "skip leaves the build command to install", command: "npm run build", env: map[string]string{"SKIP_INSTALL_DEPS": "true"}, src: withLock},
		{name: "skip with the build command installing", command: "npm ci --no-audit --no-fund && npm run build", env: map[string]string{"SKIP_INSTALL_DEPS": "TRUE"}, src: withLock, want: "<p>built</p>"},
		{name: "Yarn installs beside an npm lockfile", command: "npm run build", src: yarnBesideNpm, want: yarnBuilt, log: "warning package-lock.json found."},
		{name: "a stale yarn.lock beside an npm lockfile is refused", command: "npm ci && npm run build", src: staleYarnBesideNpm,
			fails: "Your lockfile needs to be updated, but yarn was run with `--frozen-lockfile`.", installFails: true},
		{name: "locked Yarn Classic project", command: "yarn build", src: withYarnLock, want: yarnBuilt, log: "==> Installing dependencies with Yarn...\n"},
		{name: "Yarn under NODE_ENV production keeps build tools", command: "yarn build", env: map[string]string{"NODE_ENV": "production", "SKIP_INSTALL_DEPS": ""}, src: withYarnLock, want: yarnBuilt},
		{name: "Yarn 1 packageManager without a lockfile", command: "yarn build",
			src:  map[string]string{"package.json": declaringManager(t, "yarn@1.22.22"), "build.js": staticDepsBuild},
			want: "<p>built</p>", log: "==> Installing dependencies with Yarn...\n"},
		{name: "skip with the build command running Yarn", command: "yarn install --frozen-lockfile --non-interactive && yarn build",
			env: map[string]string{"SKIP_INSTALL_DEPS": "true"}, src: withYarnLock, want: yarnBuilt},
		{name: "locked Gemfile project", command: "bundle exec ruby build.rb", publish: "_site", src: gems, want: gemsBuilt,
			log: "==> Installing dependencies with bundler...\n"},
		{name: "Gemfile on the default Ruby line", command: "bundle exec ruby build.rb", publish: "_site", src: gemsDefault, want: gemsDefaultBuilt},
		{name: "Gemfile beside a locked npm project", command: "npm run build && bundle exec ruby build.rb", publish: "_site", src: gemsWithNpm, want: gemsBuilt},
		{name: "skip leaves Bundler to the build command", command: "bundle exec ruby build.rb", publish: "_site",
			env: map[string]string{"SKIP_INSTALL_DEPS": "true"}, src: gems, fails: "Could not find rake-13.2.1"},
		{name: "Render's Jekyll quickstart", command: "bundle exec jekyll build", publish: "_site", src: jekyll,
			wantIn: `<meta name="generator" content="Jekyll v4.3.3" />`, log: "==> Installing dependencies with bundler...\n"},
		{name: "requirements.txt installs before the command", command: pipBuild, publish: "_site", src: pipSite, want: pipBuilt(pythonDefault.version),
			log: "==> Installing dependencies from requirements.txt...\n"},
		{name: "requirements.txt on the Python PYTHON_VERSION names", command: pipBuild, publish: "_site", src: pipSite,
			env: map[string]string{"PYTHON_VERSION": python312.version}, want: pipBuilt(python312.version)},
		{name: "requirements.txt beside a locked npm project", command: "npm run build && " + pipBuild, publish: "_site", src: pipWithNpm,
			want: pipBuilt(pythonDefault.version), log: "==> Installing dependencies with npm...\n"},
		{name: "skip leaves pip to the build command", command: pipBuild, publish: "_site", env: map[string]string{"SKIP_INSTALL_DEPS": "true"}, src: pipSite,
			fails: "No module named 'markdown'"},
		{name: "a failed pip install ends the build", command: "mkdir -p _site && printf ok > _site/index.html", publish: "_site",
			src:   map[string]string{"requirements.txt": "bex-no-such-package-w41-035==1.0\n"},
			fails: "No matching distribution found for bex-no-such-package-w41-035", installFails: true},
		{name: "Poetry installs a pyproject.toml project in the command", command: poetryBuild, publish: "_site", src: poetrySite,
			want: poetryBuilt(defaultPoetryVersion)},
		{name: "Poetry on the release POETRY_VERSION names", command: poetryBuild, publish: "_site", src: poetrySite,
			env: map[string]string{"POETRY_VERSION": "2.0.1"}, want: poetryBuilt("2.0.1")},
		{name: "uv syncs a uv.lock project on the site's Python", command: uvBuild, publish: "_site", src: uvSite, want: uvBuilt},
		{name: "PYTHON_VERSION alone gives the command pip", command: "pip install Markdown==3.7 && " + pipBuild, publish: "_site",
			src: map[string]string{"index.md": "# pip\n"}, env: map[string]string{"PYTHON_VERSION": python312.version}, want: pipBuilt(python312.version)},
		{name: "a command running Poetry in docs gets it", command: docsBuild(poetryBuild), publish: "_site", src: inDocs(poetrySite),
			want: poetryBuilt(defaultPoetryVersion)},
		{name: "a command running uv in docs gets it", command: docsBuild(uvBuild), publish: "_site", src: inDocs(uvSite), want: uvDocsBuilt},
		// The command names a script, and only the package.json script that one
		// runs names Poetry.
		{name: "a Poetry project a script's npm script installs", command: "sh build.sh", publish: "_site",
			src: map[string]string{"build.sh": "#!/bin/sh\nset -e\ncd docs\nnpm run site\n",
				"docs/package.json":   `{"name":"docs","version":"1.0.0","scripts":{"site":"sh site.sh"}}`,
				"docs/site.sh":        docsBuild(poetryBuild)[len("cd docs && "):] + "\n",
				"docs/pyproject.toml": poetrySite["pyproject.toml"], "docs/index.md": poetrySite["index.md"]},
			want: poetryBuilt(defaultPoetryVersion)},
		{name: "Render's Poetry and uv directories answer the command", command: renderDirsBuild, publish: "_site", src: poetrySite,
			want: "Poetry (version " + defaultPoetryVersion + ")\nuv " + uvDefault(time.Time{}) + "\n" + nativePythonVenv + "/bin/python\n<h1>poetry</h1>"},
		{name: "no package.json publishes raw files", command: "mkdir -p _site && printf raw > _site/index.html", src: map[string]string{"index.html": "x"}, want: "raw"},
		{name: "a failed npm install ends the build", command: "mkdir -p _site && printf ok > _site/index.html",
			src:   map[string]string{"package.json": `{"name":"x","version":"1.0.0","dependencies":{"bex-no-such-package-m86":"1.0.0"}}`},
			fails: "bex-no-such-package-m86", installFails: true},
		{name: "a failed Bundler install ends the build", command: "mkdir -p _site && printf ok > _site/index.html", publish: "_site",
			src:   map[string]string{"Gemfile": "source \"https://rubygems.org\"\ngem \"bex-no-such-gem-w41-027\"\n"},
			fails: "bex-no-such-gem-w41-027", installFails: true},
		{name: "a failed Yarn install ends the build", command: "mkdir -p _site && printf ok > _site/index.html",
			src:   map[string]string{"package.json": `{"name":"x","version":"1.0.0","dependencies":{"bex-no-such-package-m86":"1.0.0"}}`, "yarn.lock": "# yarn lockfile v1\n"},
			fails: "bex-no-such-package-m86", installFails: true},
		{name: "a root publish path skips the install", command: "npm run build", publish: ".", src: withLock},
		{name: "locked pnpm project", command: "pnpm build", src: withPnpm(""), want: pnpmBuilt, log: "==> Installing dependencies with pnpm...\n"},
		{name: "pnpm 9 under NODE_ENV production keeps build tools", command: "pnpm build", env: map[string]string{"NODE_ENV": "production"},
			src: withPnpm("pnpm@9.15.9"), want: pnpmBuilt, log: "using pnpm v9.15.9"},
		{name: "pnpm 11 named in packageManager", command: "pnpm build", src: withPnpm("pnpm@11.29.1"), want: pnpmBuilt, log: "using pnpm v11.29.1"},
		// pnpm 12 records itself in the lockfile it writes, so this site has
		// none to keep.
		{name: "a current pnpm 12 named in packageManager", command: "pnpm build",
			src:  map[string]string{"package.json": declaringManager(t, "pnpm@12.30.1"), "build.js": staticDepsBuild},
			want: "<p>built</p>", log: "using pnpm v12.30.1"},
		{name: "pnpm 12.0 refuses Render's flag", command: "pnpm build", src: withPnpm("pnpm@12.0.0"),
			fails: "unexpected value 'false' for '--prod' found", installFails: true},
		{name: "a stale pnpm lockfile is refused", command: "pnpm build", src: stalePnpm,
			fails: `Cannot install with "frozen-lockfile" because pnpm-lock.yaml is not up to date`, installFails: true},
		{name: "pnpm installs beside an npm lockfile", command: "npm run build", src: pnpmBesideNpm, want: pnpmBuilt,
			log: "==> Installing dependencies with pnpm...\n"},
		{name: "a stale pnpm lockfile beside an npm lockfile is refused", command: "npm install; npm run build", src: stalePnpmBesideNpm,
			fails: `Cannot install with "frozen-lockfile" because pnpm-lock.yaml is not up to date`, installFails: true},
		{name: "skip leaves pnpm to the build command", command: "pnpm build", env: map[string]string{"SKIP_INSTALL_DEPS": "true"}, src: withPnpm(""),
			fails: "cross-env: not found"},
		{name: "a narrow PATH still installs with pnpm", command: "/bin/mkdir -p _site && echo installed > _site/index.html",
			env:  map[string]string{"PATH": "/nonexistent"},
			src:  map[string]string{"package.json": `{"name":"x","version":"1.0.0","packageManager":"pnpm@10.34.7"}`},
			want: "installed", log: "using pnpm v10.34.7"},
		{name: "a narrow PATH still installs Yarn", command: `/usr/local/bin/node -e 'process.env.BEX_PROBE = "built"; require("./build.js")'`,
			env: map[string]string{"PATH": "/nonexistent"}, src: withYarnLock, want: yarnBuilt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := nativeOptions()
			o.StaticSite, o.Runtime, o.StartCommand, o.BuildEnv = true, "", "", nil
			o.BuildCommand, o.StaticPublishPath = tc.command, tc.publish
			// Each case's environment is its own revision, as the operator
			// stamps one per env change: the env is a secret, not a cache key.
			o.NativeEnvRevision = fmt.Sprintf("it-%d-%d", i, os.Getpid())
			tag := fmt.Sprintf("bex-native-static-deps-it-%d-%d", i, os.Getpid())
			out, err := dockerBuildResolved(t, o, tc.env, tc.src, tag)
			if tc.fails != "" {
				if err == nil || !strings.Contains(string(out), tc.fails) {
					t.Fatalf("build = %v, want it to fail with %q:\n%s", err, tc.fails, out)
				}
				if _, step := nativeCommandFailure(string(out)); tc.installFails != (step == nativeInstallStep) ||
					tc.installFails && strings.Contains(string(out), nativeStaticInstallDone) {
					t.Fatalf("failed step %q, want the install's: %v, and its command never run:\n%s", step, tc.installFails, out)
				}
				return
			}
			if tc.want == "" && tc.wantIn == "" {
				if err == nil || !strings.Contains(string(out), "cross-env: not found") {
					t.Fatalf("build = %v, want the build script's own 127 on missing cross-env:\n%s", err, out)
				}
				// The tenant's failure summary names their command alone.
				summary, _ := nativeCommandFailure(string(out))
				if strings.Contains(summary, "install-deps || exit") || !strings.Contains(summary, "RUN build command '"+tc.command+"'") ||
					!strings.Contains(summary, "build command '"+tc.command+"' exited with code 127") {
					t.Fatalf("failure summary names bex's step or not the command:\n%s", summary)
				}
				return
			}
			if err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			if !strings.Contains(string(out), tc.log) {
				t.Fatalf("build log lacks %q:\n%s", tc.log, out)
			}
			index, err := exec.Command("docker", "run", "--rm", "--entrypoint", "/bin/cat", tag, "/opt/render/project/src/_site/index.html").CombinedOutput()
			if err != nil || (tc.wantIn == "" && strings.TrimSpace(string(index)) != tc.want) || !strings.Contains(string(index), tc.wantIn) {
				t.Fatalf("published index = %v %q, want %q%q", err, index, tc.want, tc.wantIn)
			}
		})
	}
}

// staticPyproject is a Python project needing Markdown, and staticUVLock its
// uv.lock, written by uv 0.9.5's `uv lock` (w41/m16).
const (
	staticPyproject = "[project]\nname = \"site\"\nversion = \"0\"\nrequires-python = \">=3.10\"\ndependencies = [\"Markdown==3.7\"]\n"
	staticUVLock    = `version = 1
revision = 3
requires-python = ">=3.10"

[[package]]
name = "markdown"
version = "3.7"
source = { registry = "https://pypi.org/simple" }
sdist = { url = "https://files.pythonhosted.org/packages/54/28/3af612670f82f4c056911fbbbb42760255801b3068c48de792d354ff4472/markdown-3.7.tar.gz", hash = "sha256:2ae2471477cfd02dbbf038d5d9bc226d40def84b4fe2986e49b59b6b472bbed2", size = 357086, upload-time = "2024-08-16T15:55:17.812Z" }
wheels = [
    { url = "https://files.pythonhosted.org/packages/3f/08/83871f3c50fc983b88547c196d11cf8c3340e37c32d2e9d6152abe2c61f7/Markdown-3.7-py3-none-any.whl", hash = "sha256:7eb6df5690b81a1d7942992c97fad2938e956e79df20cbc6186e9c3a77b1c803", size = 106349, upload-time = "2024-08-16T15:55:16.176Z" },
]

[[package]]
name = "site"
version = "0"
source = { virtual = "." }
dependencies = [
    { name = "markdown" },
]

[package.metadata]
requires-dist = [{ name = "markdown", specifier = "==3.7" }]
`
)

// staticGemfile pins a newer rake than the Ruby images carry and a bigdecimal
// that compiles a native extension, so a build shows whether Bundler installed
// the locked gems (w8/m105).
const (
	staticGemfile     = "source \"https://rubygems.org\"\n\ngem \"rake\", \"13.2.1\"\ngem \"bigdecimal\", \"3.1.8\"\n"
	staticGemfileLock = `GEM
  remote: https://rubygems.org/
  specs:
    bigdecimal (3.1.8)
    rake (13.2.1)

PLATFORMS
  aarch64-linux
  ruby
  x86_64-linux

DEPENDENCIES
  bigdecimal (= 3.1.8)
  rake (= 13.2.1)

BUNDLED WITH
   2.5.22
`
	// staticGemBuild publishes the gem versions it loaded, a BigDecimal sum,
	// the source encoding, the Ruby and whether Gemfile.lock is unchanged.
	staticGemBuild = `require "bigdecimal"
require "rake"
Dir.mkdir("_site") unless Dir.exist?("_site")
kept = File.read("Gemfile.lock") == File.read("committed.lock")
File.write("_site/index.html", "<p>#{Rake::VERSION} #{BigDecimal::VERSION} #{(BigDecimal("0.1") + BigDecimal("0.2")).to_s("F")} #{Encoding.default_external} #{RUBY_VERSION} #{kept}</p>")
`
)

// A static Node build whose root has a Gemfile gets the Ruby the Gemfile's
// project asks for, chosen with a Ruby service's precedence, and the narration
// says so; one without a Gemfile, a compute Node service and a static site
// publishing its root (no install step) do not (w8/m105).
func TestNativeStaticGemfileAddsRuby(t *testing.T) {
	static := nativeOptions()
	static.StaticSite, static.Runtime, static.StartCommand, static.StaticPublishPath = true, "", "", "_site"
	ruby33, _ := nativeToolchains[nativeRubyRuntime].find("3.3")
	gemfile := map[string]string{"Gemfile": staticGemfile, ".ruby-version": "3.3.5\n"}
	df, choices := resolveFixture(t, static, nil, gemfile)
	if !strings.Contains(df, nativeRubyToolLines(ruby33.image)) || len(choices) != 2 || choices[1].Image != ruby33.image {
		t.Fatalf("a Gemfile static build lacks Ruby %s (choices %+v):\n%s", ruby33.version, choices, df)
	}
	rootPublish := static
	rootPublish.StaticPublishPath = "."
	compute := nativeOptions()
	compute.Runtime = nativeNodeRuntime
	for name, c := range map[string]struct {
		o     Options
		files map[string]string
	}{
		"no Gemfile":      {static, map[string]string{".ruby-version": "3.3.5\n"}},
		"a compute build": {compute, gemfile},
		"a root publish":  {rootPublish, gemfile},
	} {
		if df, choices := resolveFixture(t, c.o, nil, c.files); strings.Contains(df, "/usr/local/lib/ruby") || len(choices) != 1 {
			t.Errorf("%s gained Ruby (choices %+v):\n%s", name, choices, df)
		}
	}
	// A Ruby no line serves (a CocoaPods Gemfile's, say) leaves Ruby out and
	// says so, rather than failing a site that may never run Ruby.
	df, choices = resolveFixture(t, static, nil, map[string]string{"Gemfile": staticGemfile, ".ruby-version": "2.7.8\n"})
	if strings.Contains(df, "/usr/local/lib/ruby") || len(choices) != 2 || !strings.HasPrefix(shown(choices[1].Narration()), "==> Not adding Ruby: ") {
		t.Fatalf("Ruby 2.7 choices %+v, want Ruby declined and absent:\n%s", choices, df)
	}
}

// staticPythonOptions is a native Node static site that installs its
// dependencies, publishing site.
func staticPythonOptions() Options {
	o := nativeOptions()
	o.StaticSite, o.Runtime, o.StartCommand, o.StaticPublishPath = true, "", "", "site"
	return o
}

// staticPythonAdded reports whether choices[i:] are Python on line, then
// Poetry, then uv when uv is set, each narrated apart (NativeChoice.pip), and
// df installs them in that order after the Python tree and its one
// virtualenv, with UV_NO_MANAGED_PYTHON last.
func staticPythonAdded(df string, choices []NativeChoice, i int, line nativeLine, poetry, uv string) bool {
	want := i + 2
	if uv != "" {
		want++
	}
	if len(choices) != want {
		return false
	}
	python, gotPoetry := choices[i], choices[i+1]
	tree := strings.Index(df, "\nCOPY --link --from="+python.Image+" /usr/local/ /usr/local/\n")
	venv := strings.Index(df, nativeStaticPythonVenv)
	poetryAt := strings.Index(df, nativePythonToolInstall("/usr/local/bin/python", "poetry", poetry, "poetry"))
	env := strings.Index(df, nativeStaticUVEnv)
	ok := python.Label == nativeToolchains[nativePythonRuntime].label && python.Line == line.line && python.pip &&
		strings.HasPrefix(python.Image, "python:") && strings.Count(df, "-m venv "+nativePythonVenv) == 1 &&
		gotPoetry.Label == "Poetry" && gotPoetry.Line == poetry && gotPoetry.pip &&
		tree >= 0 && tree < venv && venv < poetryAt && poetryAt < env && strings.Count(df, nativeStaticUVEnv) == 1
	if uv == "" {
		return ok && !strings.Contains(df, "/opt/bex/uv")
	}
	uvAt := strings.Index(df, nativeUVInstall(uv))
	return ok && choices[i+2].Label == "uv" && choices[i+2].Line == uv && choices[i+2].pip && poetryAt < uvAt && uvAt < env
}

// staticPythonNarrated reports whether the narration names Python's version,
// then Poetry's, then uv's when uv is set, all apart from the other versions.
func staticPythonNarrated(choices []NativeChoice, python, poetry, uv string) bool {
	narration, pip := NarrateNativeChoices(choices, NativeWorkdir, time.Time{}, false)
	poetryAt, uvAt := strings.Index(pip, "\n==> Using Poetry version "+poetry+" "), strings.Index(pip, "\n==> Using uv ")
	if !strings.HasPrefix(pip, "==> Using Python version "+python) || poetryAt < 0 || strings.Contains(narration, "Python") {
		return false
	}
	if uv == "" {
		return uvAt < 0
	}
	return uvAt > poetryAt && strings.Contains(pip[uvAt:], " "+uv+" ")
}

// A static Node build whose project asks for Python — a requirements.txt,
// pyproject.toml, poetry.lock, uv.lock or .python-version in its root, or a
// PYTHON_VERSION or POETRY_VERSION (w41/m16) — gets the Python a Python
// service's precedence picks (PYTHON_VERSION, then .python-version, then the
// default) and a virtualenv made with it, after any Gemfile's Ruby (w41/035),
// then that service's Poetry, its uv for a uv.lock, and Render's
// UV_NO_MANAGED_PYTHON, and the narration names each.
func TestNativeStaticRequirementsAddsPython(t *testing.T) {
	static := staticPythonOptions()
	python312, _ := nativeToolchains[nativePythonRuntime].find("3.12")
	python313, _ := nativeToolchains[nativePythonRuntime].find("3.13")
	requirements := map[string]string{"requirements.txt": "mkdocs==1.6.1\n"}
	for name, c := range map[string]struct {
		env, files map[string]string
		line       nativeLine
		poetry, uv string
	}{
		"the default":           {nil, requirements, python313, defaultPoetryVersion, ""},
		"PYTHON_VERSION":        {map[string]string{"PYTHON_VERSION": python312.version}, requirements, python312, defaultPoetryVersion, ""},
		".python-version":       {nil, map[string]string{"requirements.txt": "", ".python-version": "3.12\n"}, python312, defaultPoetryVersion, ""},
		"PYTHON_VERSION wins":   {map[string]string{"PYTHON_VERSION": python312.version}, map[string]string{"requirements.txt": "", ".python-version": "3.13\n"}, python312, defaultPoetryVersion, ""},
		"POETRY_VERSION":        {map[string]string{"POETRY_VERSION": "1.8.3"}, requirements, python313, "1.8.3", ""},
		"a pyproject.toml":      {nil, map[string]string{"pyproject.toml": "[project]\n"}, python313, defaultPoetryVersion, ""},
		"a poetry.lock":         {nil, map[string]string{"poetry.lock": ""}, python313, defaultPoetryVersion, ""},
		"a uv.lock":             {nil, map[string]string{"uv.lock": ""}, python313, defaultPoetryVersion, uvDefault(time.Time{})},
		"UV_VERSION":            {map[string]string{"UV_VERSION": "0.13.10"}, map[string]string{"uv.lock": "", "pyproject.toml": ""}, python313, defaultPoetryVersion, "0.13.10"},
		".python-version alone": {nil, map[string]string{".python-version": "3.12\n"}, python312, defaultPoetryVersion, ""},
		"PYTHON_VERSION alone":  {map[string]string{"PYTHON_VERSION": python312.version}, nil, python312, defaultPoetryVersion, ""},
		"POETRY_VERSION alone":  {map[string]string{"POETRY_VERSION": "2.1.3"}, nil, python313, "2.1.3", ""},
	} {
		df, choices := resolveFixture(t, static, c.env, c.files)
		if !staticPythonAdded(df, choices, 1, c.line, c.poetry, c.uv) {
			t.Errorf("%s: the static build lacks Python %s, Poetry %s and uv %q (choices %+v):\n%s", name, c.line.version, c.poetry, c.uv, choices, df)
		} else if !staticPythonNarrated(choices, c.line.version, c.poetry, c.uv) {
			t.Errorf("%s: Python, Poetry and uv are not narrated apart, in that order: %+v", name, choices)
		}
	}
	// Ruby for the Gemfile, then Python for requirements.txt.
	both := map[string]string{"requirements.txt": "", "Gemfile": staticGemfile, ".ruby-version": "3.3.5\n"}
	if df, choices := resolveFixture(t, static, nil, both); len(choices) < 2 || choices[1].Label != nativeToolchains[nativeRubyRuntime].label ||
		!staticPythonAdded(df, choices, 2, python313, defaultPoetryVersion, "") {
		t.Errorf("a Gemfile and a requirements.txt: choices %+v:\n%s", choices, df)
	}
	// Without the common base, the selected image's tree is copied as it is.
	original := nativeCommonBase
	t.Cleanup(func() { nativeCommonBase = original })
	nativeCommonBase = ""
	if df, choices := resolveFixture(t, static, nil, requirements); !staticPythonAdded(df, choices, 1, python313, defaultPoetryVersion, "") ||
		!strings.Contains(df, nativeStaticPythonToolLines(choices[1].Image, "")) {
		t.Errorf("without the common base, choices %+v:\n%s", choices, df)
	}
}

// A static site whose project does not ask for Python, a compute Node service
// and a static site publishing its root (no install step) get no Python,
// Poetry or uv (w41/035, w41/m16).
func TestNativeStaticSiteWithoutAPythonSignalGetsNoPython(t *testing.T) {
	static := staticPythonOptions()
	rootPublish := static
	rootPublish.StaticPublishPath = "."
	compute := nativeOptions()
	compute.Runtime = nativeNodeRuntime
	requirements := map[string]string{"requirements.txt": "mkdocs==1.6.1\n"}
	for name, c := range map[string]struct {
		o          Options
		files, env map[string]string
	}{
		"no Python signal":             {static, map[string]string{"package.json": "{}", "docs/pyproject.toml": ""}, map[string]string{"PYTHON_VERSION": " "}},
		"UV_VERSION alone":             {static, map[string]string{"package.json": "{}"}, map[string]string{"UV_VERSION": "0.13.7"}},
		"a requirements.txt directory": {static, map[string]string{"requirements.txt/x": ""}, nil},
		"a compute build":              {compute, requirements, map[string]string{"POETRY_VERSION": "2.1.3"}},
		"a root publish":               {rootPublish, requirements, map[string]string{"PYTHON_VERSION": "3.12"}},
	} {
		df, choices := resolveFixture(t, c.o, c.env, c.files)
		if strings.Contains(df, "-m venv ") || strings.Contains(df, nativeStaticUVEnv) || len(choices) != 1 {
			t.Errorf("%s gained Python (choices %+v):\n%s", name, choices, df)
		}
		if name == "no Python signal" && !strings.Contains(df, nativeStaticInstallCopy) {
			t.Errorf("the site with no Python signal lost its install step:\n%s", df)
		}
	}
	// A pyproject.toml that is a symbolic link is not a regular file in the
	// root, as w41/035 reads a requirements.txt.
	link := filepath.Join(t.TempDir(), "pyproject.toml")
	writeFile(t, link, "")
	bundle, dockerfile, src := writeResolveFixture(t, static, nil, nil)
	must(t, os.Symlink(link, filepath.Join(src, "pyproject.toml")))
	if _, err := resolveNativeBuildOf(static, bundle, dockerfile, src); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(dockerfile); err != nil || strings.Contains(string(raw), "-m venv ") {
		t.Errorf("a symlinked pyproject.toml added Python (%v):\n%s", err, raw)
	}
}

// A static site whose only Python signal is its build command, one of whose
// words runs python, python3, pip, pip3, poetry, uv or uvx, gets Python and
// Poetry, and for uv or uvx uv too, on UV_VERSION's release or the dated
// default, as Render's static image sets each up when the command first runs
// it (w41/041), and so does one that runs them only from a shell script or a
// package.json script. A command that runs none of them gets none, and so do a
// compute service and a root publish.
func TestNativeStaticBuildCommandAsksForPython(t *testing.T) {
	static := staticPythonOptions()
	python313, _ := nativeToolchains[nativePythonRuntime].find("3.13")
	docs := map[string]string{
		"docs/pyproject.toml": "[project]\n", "docs/uv.lock": "", "build.sh": "poetry install\n",
		"package.json": `{"scripts":{"build":"node build.js","site":"npm run docs:html","docs:html":"bash docs/html.sh","predocs":"pip install mkdocs","docs":"mkdocs build","all":"yarn all"}}`,
		"docs/html.sh": "#!/bin/sh\ncd docs\n./uv-site\n", "docs/uv-site": "#!/usr/bin/env bash\nuv run mkdocs build\n",
		"docs/package.json": `{"scripts":{"build":"python3 -m mkdocs build"}}`,
		"gen":               "#!/usr/bin/env python3\nprint('ok')\n",
		"plain.sh":          "#!/bin/sh\n# python3 is not needed here\nnode build.js\n",
		"notes.md":          "Run python3 or uv.\n",
	}
	uv := uvDefault(time.Time{})
	for command, c := range map[string]struct {
		env map[string]string
		uv  string
	}{
		"cd docs && poetry install --no-root && poetry run mkdocs build":          {},
		"pip install -r docs/requirements.txt && mkdocs build -f docs/mkdocs.yml": {},
		"npm ci;python3 -m mkdocs build":                                          {},
		`bash -c "pip3 install mkdocs&&mkdocs build"`:                             {},
		"test -x .venv/bin/python || exit 1":                                      {},
		"echo $(python --version)":                                                {},
		"cd docs && uv sync && uv run mkdocs build":                               {uv: uv},
		"uvx --from mkdocs mkdocs build":                                          {uv: uv},
		"cd docs && uv sync --locked":                                             {env: map[string]string{"UV_VERSION": "0.13.10"}, uv: "0.13.10"},
		"./build.sh":                                                              {},
		"bash build.sh && mkdocs build":                                           {},
		"./gen > index.html":                                                      {},
		"npm run docs":                                                            {},
		"cd docs && npm run build":                                                {},
		"npm ci && npm run site":                                                  {uv: uv},
		"cd docs; ./uv-site":                                                      {uv: uv},
	} {
		o := static
		o.BuildCommand = command
		df, choices := resolveFixture(t, o, c.env, docs)
		if !staticPythonAdded(df, choices, 1, python313, defaultPoetryVersion, c.uv) {
			t.Errorf("%q: the static build lacks Python %s, Poetry and uv %q (choices %+v):\n%s", command, python313.version, c.uv, choices, df)
		} else if !staticPythonNarrated(choices, python313.version, defaultPoetryVersion, c.uv) {
			t.Errorf("%q: Python, Poetry and uv are not narrated apart, in that order: %+v", command, choices)
		}
	}
	// uv's default reads in Render's words, as for a uv.lock.
	o := static
	o.BuildCommand = "cd docs && uv sync"
	if _, choices := resolveFixture(t, o, nil, docs); len(choices) != 4 || !strings.HasPrefix(shown(choices[3].Narration()), "==> Using uv version "+uv+" (default)\n==> Docs on specifying a uv version") {
		t.Errorf("uv's line for a command that runs it: %+v", choices)
	}
	// A UV_VERSION bex cannot install is left out with a line.
	if df, choices := resolveFixture(t, o, map[string]string{"UV_VERSION": "0.13"}, docs); len(choices) != 4 || strings.Contains(df, "/opt/bex/uv") ||
		!strings.HasPrefix(shown(choices[3].Narration()), "==> Not adding uv: UV_VERSION=0.13 is not a supported uv version") {
		t.Errorf("an unsupported uv for a command that runs it: choices %+v:\n%s", choices, df)
	}
	rootPublish := static
	rootPublish.StaticPublishPath = "."
	compute := nativeOptions()
	compute.Runtime = nativeNodeRuntime
	for _, c := range []struct {
		o       Options
		command string
	}{
		{static, "npm run build"},
		{static, "yarn all"},
		{static, "sh plain.sh && cp notes.md public/"},
		{static, "cd docs && ./build.sh"},
		{static, "pipx run mkdocs build"},
		{static, "npm run uv:docs -- --python=3.12"},
		{compute, "cd docs && poetry install"},
		{rootPublish, "cd docs && uv sync"},
	} {
		c.o.BuildCommand = c.command
		if df, choices := resolveFixture(t, c.o, nil, docs); strings.Contains(df, "-m venv ") || strings.Contains(df, nativeStaticUVEnv) || len(choices) != 1 {
			t.Errorf("%q gained Python (choices %+v):\n%s", c.command, choices, df)
		}
	}
}

// The scan reads the tenant's repository, so it stays in it: no symbolic
// link, nothing above the root directory, no script over the limit, and a
// chain of scripts that never ends stops.
func TestNativeStaticCommandTextStaysInTheRepository(t *testing.T) {
	outside := t.TempDir()
	dir := filepath.Join(outside, "src")
	for name, body := range map[string]string{
		"../outside.sh": "python3 outside\n",
		"big.sh":        strings.Repeat("true\n", nativeStaticScriptBytes/5+1) + "python3 big\n",
		"loop.sh":       "./loop.sh; sh other.sh\n",
		"other.sh":      "./loop.sh\n",
	} {
		writeFile(t, filepath.Join(dir, name), body)
	}
	must(t, os.Symlink("../outside.sh", filepath.Join(dir, "link.sh")))
	must(t, os.Symlink("..", filepath.Join(dir, "up")))
	const command = "../outside.sh; ./link.sh; sh up/outside.sh; ./big.sh; ./loop.sh; cd .. && ./outside.sh"
	if got, want := nativeStaticCommandText(dir, command), command+"\n./loop.sh; sh other.sh\n\n./loop.sh\n\n"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
	if got := nativeStaticCommandText(filepath.Join(dir, "absent"), command); got != command {
		t.Errorf("without the root directory, text = %q, want the command", got)
	}
	chain := 2 * nativeStaticScripts
	for i := range chain {
		writeFile(t, filepath.Join(dir, fmt.Sprintf("s%d.sh", i)), fmt.Sprintf("./s%d.sh\n", i+1))
	}
	if got := strings.Count(nativeStaticCommandText(dir, "./s0.sh"), "./s"); got != nativeStaticScripts+1 {
		t.Errorf("followed %d scripts of %d, want %d", got-1, chain, nativeStaticScripts)
	}
}

// A Python, Poetry or uv release bex cannot install is left out of a static
// site with a line saying so, and the site builds with the rest: a backend's
// pin in the same repository need not be the site's (w41/035, w41/m16).
func TestNativeStaticPythonDeclinesWhatItCannotInstall(t *testing.T) {
	static := staticPythonOptions()
	requirements := map[string]string{"requirements.txt": "mkdocs==1.6.1\n"}
	df, choices := resolveFixture(t, static, map[string]string{"PYTHON_VERSION": "2.7.18"}, requirements)
	if strings.Contains(df, "-m venv ") || strings.Contains(df, "/opt/bex/poetry") || len(choices) != 2 ||
		!strings.HasPrefix(shown(choices[1].Narration()), "==> Not adding Python: ") {
		t.Fatalf("Python 2.7 choices %+v, want Python and its tools declined and absent:\n%s", choices, df)
	}
	df, choices = resolveFixture(t, static, map[string]string{"POETRY_VERSION": "latest", "UV_VERSION": "0.13"}, map[string]string{"uv.lock": ""})
	if len(choices) != 4 || !strings.Contains(df, nativeStaticPythonVenv) || strings.Contains(df, "/opt/bex/poetry") || strings.Contains(df, "/opt/bex/uv") ||
		!strings.Contains(df, nativeStaticUVEnv) || !choices[2].pip || !choices[3].pip ||
		!strings.HasPrefix(shown(choices[2].Narration()), "==> Not adding Poetry: POETRY_VERSION=latest is not a supported Poetry version") ||
		!strings.HasPrefix(shown(choices[3].Narration()), "==> Not adding uv: UV_VERSION=0.13 is not a supported uv version") {
		t.Fatalf("an unsupported Poetry and uv: choices %+v:\n%s", choices, df)
	}
}
