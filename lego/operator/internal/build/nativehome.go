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
	"regexp"
	"slices"
	"strings"
	"time"
)

// A native build's and service's home directory (w8-routine/m1008, docs/ADR060
// D3). Render's is /opt/render, which build scripts rely on: the one many
// repositories copy to install Chrome returns to the source with
// `cd $HOME/project/src`, under errexit.
//
// A native image had root's own home, /root, until then, and services were
// written against it: a start command that names /root/.local/bin/uv, a build
// that writes ~/.ssh for ssh to read. ssh, like libpq before PostgreSQL 15 and
// Java, asks the password file and not $HOME. So /root is the same directory as
// the home, in the build (nativeRootLink) and in the service, where native-init
// makes the link at each start (cmd/native-init, linkRootHome). The image itself
// has no /root, because a container runtime follows a link when it mounts a
// volume: a disk at /root would cover /opt/render, the source with it.
//
// An image built before this names no HOME and carries its own native-init, so a
// restart of it, or a rollback to it, keeps /root.
const (
	nativeHome     = "/opt/render"
	nativeRootHome = "/root"

	// nativeHomeEnv follows the source copy, as nativeTarOptions does and for
	// its reason: the build nodes' ready copy and the key the dependency
	// directories are kept under (xdgSeed) are both made of the steps before
	// it.
	nativeHomeEnv = "ENV HOME=" + nativeHome + "\n"

	// nativeNpmConfig gives npm Render's cache directory,
	// /opt/render/.cache/_cacache: npm alone does not follow $XDG_CACHE_HOME,
	// and ~/.npm would ship its downloads in the image. It is npm's global
	// file and not a variable, which would override a repository's .npmrc. npm
	// reads it beside the Node it runs on, which every native image has in
	// /usr/local.
	nativeNpmConfig = "COPY <<'" + nativeNpmConfigEOF + "' /usr/local/etc/npmrc\n" +
		"cache=" + nativeXDGCacheHome + "\n" + nativeNpmConfigEOF + "\n"
	nativeNpmConfigEOF = "BEX_NPMRC"
)

// nativeRootLink is the env loader's first step: it moves what the image has in
// /root, a stock .bashrc and .profile and an empty .ssh, into the home and
// leaves a link in its place. It runs only where $HOME is the image's, so
// nowhere but in a native build.
const nativeRootLink = `if [ "$HOME" = ` + nativeHome + ` ] && [ -d ` + nativeRootHome + ` ] && [ ! -L ` + nativeRootHome + ` ]; then
  find ` + nativeRootHome + ` -mindepth 1 -maxdepth 1 -exec mv -n -t ` + nativeHome + ` {} +
  rm -rf ` + nativeRootHome + ` && ln -s ` + nativeHome + ` ` + nativeRootHome + `
fi >/dev/null 2>&1
`

// What a build leaves in ~/.cache stays in the build cache and does not reach
// the service, as on Render. While the home was /root that held only for a
// program that follows $XDG_CACHE_HOME, so what the others left shipped, and a
// service may read it. Two kinds are therefore moved from the build cache into
// the image after the command (nativeHomeSave), and downloaded by every build,
// as before:
//
//   - what a service's own settings name under /root/.cache, a path no service
//     has on Render: PLAYWRIGHT_BROWSERS_PATH=/root/.cache/ms-playwright;
//   - Puppeteer's browser, for a service created before nativePuppeteerMoved
//     that gives Puppeteer no directory of its own. It worked there by default,
//     and would be missing only when a visitor's request starts it. A later
//     service gets Render's behavior and Puppeteer's message for it.
const (
	nativeRootCache = nativeRootHome + "/.cache"
	// nativeHomeKeepFile lists the names under ~/.cache to move, one to a line.
	// It is in the cache mount, so no layer holds what a variable named.
	nativeHomeKeepFile = ".bex-keep"
	// nativeHomeCacheDir is where the step after the build command mounts
	// $XDG_CACHE_HOME, beside the image's own directory of that name.
	nativeHomeCacheDir = "/opt/bex/home-cache"
	nativeHomeSaveEOF  = "BEX_HOME_SAVE"
)

// nativePuppeteerMoved is after every service that ran on an older recipe.
var nativePuppeteerMoved = time.Date(2027, time.January, 8, 0, 0, 0, 0, time.UTC)

// nativeRootCacheName is a name under /root/.cache in a command's text.
var nativeRootCacheName = regexp.MustCompile(regexp.QuoteMeta(nativeRootCache) + `/([A-Za-z0-9_-][A-Za-z0-9._-]*)`)

// nativeHomeKeep is the env loader's part of the list: each is the loader's own
// shell alone, since the service's PATH is in force by then. one runs for every
// variable, whose value is in $value with the loop's sentinel; last runs after
// the loop. A static site's image is never run, so its build keeps nothing.
func nativeHomeKeep(o Options) (one, last string) {
	if o.StaticSite {
		return "", ""
	}
	const keep = ` >> ` + nativeXDGCacheHome + `/` + nativeHomeKeepFile + `; } 2>/dev/null`
	one = `  case $value in ` + nativeRootCache + `.|` + nativeRootCache + `/*) bex_name=${value#` + nativeRootCache + `} bex_name=${bex_name%.} bex_name=${bex_name#/}; { printf '%s\n' "./${bex_name%%/*}"` + keep + ` ;; esac
`
	if o.ServiceCreatedAt.Before(nativePuppeteerMoved) {
		last = `[ -n "${PUPPETEER_CACHE_DIR:-}" ] || { echo ./puppeteer` + keep + " || :\n"
	}
	return one, last
}

// nativeHomeSave is the step after a service's build command: it moves the
// listed names, and those the service's commands spell out, from the build cache
// into the image, and takes the link at /root out of the image when native-init
// will make it. It writes nothing into the log and never fails the build.
func nativeHomeSave(o Options) string {
	if o.StaticSite {
		return ""
	}
	var named []string
	for _, match := range nativeRootCacheName.FindAllStringSubmatch(o.BuildCommand+"\n"+o.StartCommand, -1) {
		named = append(named, shellSingleQuote("./"+match[1]))
	}
	slices.Sort(named)
	unlink := ""
	if nativeServingInit(o) {
		unlink = "[ ! -L " + nativeRootHome + " ] || rm -f " + nativeRootHome + "\n"
	}
	return "RUN --network=none --mount=type=cache,id=" + nativeXDGCacheID + ",target=" + nativeHomeCacheDir + ",sharing=locked <<'" + nativeHomeSaveEOF + `'
{
` + unlink + `cd ` + nativeHomeCacheDir + ` || exit 0
set -- ` + strings.Join(slices.Compact(named), " ") + `
while read -r bex_name; do set -- "$@" "$bex_name"; done < ` + nativeHomeKeepFile + `
rm -f ` + nativeHomeKeepFile + `
for bex_name in "$@"; do
  case ${bex_name#./} in ..|*/*) continue ;; esac
  [ -e "$bex_name" ] && cp -a "$bex_name" ` + nativeXDGCacheHome + `/ && rm -rf "$bex_name"
done
} >/dev/null 2>&1
exit 0
` + nativeHomeSaveEOF + "\n"
}
