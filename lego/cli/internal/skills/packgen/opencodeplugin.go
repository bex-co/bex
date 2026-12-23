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

package packgen

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Render's OpenCode plugin is a repository of its own,
// render-oss/render-opencode-plugin, whose installer downloads that
// repository's tarball with curl or wget. OpenCodeDir's installer fetches
// OpenCodeDir with a shallow, sparse git clone instead, since the monorepo's
// tarball is about 50 MB (w4/797). GenerateOpenCodePlugin writes the tree a
// repository of the plugin's own holds: the assets the installer copies, the
// LICENSE, the installer switched to the repository's tarball, and a README
// whose commands fetch that installer. The tests stay in OpenCodeDir, where CI
// runs them, and .github/workflows/sync-plugins.yml publishes the tree to
// openCodeRepository.

// openCodeRuntime are OpenCodeDir's paths the installer reads, copied as
// they are.
var openCodeRuntime = []string{"assets", "LICENSE"}

const (
	// openCodeRepository is the published repository, which OpenCodeDir's
	// README installs from.
	openCodeRepository = "bex-co/bex-opencode-plugin"
	// openCodeInstaller is the raw URL of its install.sh, which the README's
	// commands pipe to bash.
	openCodeInstaller = "https://raw.githubusercontent.com/" + openCodeRepository + "/main/install.sh"
)

var (
	// openCodeHeader is install.sh's opening comment, up to its first command.
	openCodeHeader = regexp.MustCompile(`(?s)\A#!/usr/bin/env bash\n.*?\nset -euo pipefail\n`)
	// openCodeOrigin are install.sh's variables naming where the plugin is.
	openCodeOrigin = regexp.MustCompile(`(?m)^REPOSITORY=.*\nPLUGIN_DIR=.*\n`)
	// openCodeFetch is install.sh's git fetch, run unless --source names a
	// checkout.
	openCodeFetch = regexp.MustCompile(`(?s)\nif \[\[ -z "\$SOURCE_DIR" \]\]; then\n.*?\nfi\n`)
	// shellSafePath is a path install.sh can quote as it is.
	shellSafePath = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
	gitCommand    = regexp.MustCompile(`\bgit\b`)
)

// openCodeTarballFetch replaces openCodeFetch: Render's download of its
// repository's tarball, then the plugin's directory in it.
const openCodeTarballFetch = `
if [[ -z "$SOURCE_DIR" ]]; then
  INSTALL_TMP_DIR="$(mktemp -d)"
  trap 'rm -rf "$INSTALL_TMP_DIR"' EXIT
  ARCHIVE="$INSTALL_TMP_DIR/bex-opencode-plugin.tar.gz"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$REPO_TARBALL_URL" -o "$ARCHIVE"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$ARCHIVE" "$REPO_TARBALL_URL"
  else
    echo "Install requires curl or wget." >&2
    exit 1
  fi
  tar -xzf "$ARCHIVE" -C "$INSTALL_TMP_DIR"
  SOURCE_DIR="$(find "$INSTALL_TMP_DIR" -mindepth 1 -maxdepth 1 -type d | head -n 1)/$PLUGIN_DIR"
fi
`

// GenerateOpenCodePlugin writes bex's OpenCode plugin into out as GitHub
// repository source (<owner>/<repo>) holds it, from OpenCodeDir under root.
// dir is where the plugin goes in that repository: "." for a repository of
// the plugin's own, as Render's, or a subdirectory such as OpenCodeDir for
// one shared with other clients' plugins. out must be empty or absent,
// because the tree is written whole, never merged into another.
func GenerateOpenCodePlugin(root, out, source, dir string) error {
	if err := emptyOrAbsent(out); err != nil {
		return err
	}
	if !gitHubRepository.MatchString(source) {
		return fmt.Errorf("opencode source %q is not <owner>/<repo>", source)
	}
	if !fs.ValidPath(dir) || !shellSafePath.MatchString(dir) {
		return fmt.Errorf("plugin directory %q is not a relative path inside the repository", dir)
	}
	installer := "https://raw.githubusercontent.com/" + source + "/main/" + path.Join(dir, "install.sh")
	files := map[string][]byte{}
	for _, p := range openCodeRuntime {
		own, err := readFiles(os.DirFS(root), path.Join(OpenCodeDir, p), path.Join(dir, p))
		if err != nil {
			return err
		}
		maps.Copy(files, own)
	}
	src := filepath.Join(root, filepath.FromSlash(OpenCodeDir))
	script, err := os.ReadFile(filepath.Join(src, "install.sh"))
	if err != nil {
		return err
	}
	if files[path.Join(dir, "install.sh")], err = openCodeTarballInstaller(string(script), installer, source, dir); err != nil {
		return err
	}
	readme, err := os.ReadFile(filepath.Join(src, "README.md"))
	if err != nil {
		return err
	}
	if files[path.Join(dir, "README.md")], err = openCodeReadme(string(readme), installer, source); err != nil {
		return err
	}
	return writeFiles(out, files)
}

// openCodeTarballInstaller turns OpenCodeDir's install.sh into one that
// downloads source's tarball with curl or wget and installs dir from it, and
// refuses one that would still need git.
func openCodeTarballInstaller(script, installer, source, dir string) ([]byte, error) {
	var err error
	for _, r := range []struct {
		what string
		re   *regexp.Regexp
		with string
	}{{
		what: "opening comment",
		re:   openCodeHeader,
		with: "#!/usr/bin/env bash\n# Install or upgrade bex's OpenCode plugin:\n" +
			"#   curl -fsSL " + installer + " | bash -s -- --enable-mcp\n" +
			"# Adapted from Render's install.sh (render-oss/render-opencode-plugin, MIT).\n" +
			"# Generated from " + OpenCodeDir + " in bex-co/bex, where its tests run.\n" +
			"set -euo pipefail\n",
	}, {
		what: "REPOSITORY and PLUGIN_DIR",
		re:   openCodeOrigin,
		with: `REPO_TARBALL_URL="${BEX_OPENCODE_PLUGIN_TARBALL_URL:-https://github.com/` + source + `/archive/refs/heads/main.tar.gz}"` + "\n" +
			`PLUGIN_DIR="` + dir + `"` + "\n",
	}, {
		what: "git fetch",
		re:   openCodeFetch,
		with: openCodeTarballFetch,
	}, {
		what: "requirements",
		re:   regexp.MustCompile(`Requires Node\.js 18\+ or Bun, and git\.`),
		with: "Requires Node.js 18+ or Bun, and curl or wget.",
	}} {
		if script, err = replaceOnce(script, r.re, r.with, OpenCodeDir+"/install.sh's "+r.what); err != nil {
			return nil, err
		}
	}
	if gitCommand.MatchString(script) {
		return nil, fmt.Errorf("%s/install.sh still needs git after its fetch is replaced", OpenCodeDir)
	}
	return []byte(script), nil
}

// openCodeReadme turns OpenCodeDir's README into the one source carries: its
// commands and requirements name source instead of openCodeRepository, and
// Maintainers sends changes back to OpenCodeDir.
func openCodeReadme(readme, installer, source string) ([]byte, error) {
	if !strings.Contains(readme, openCodeInstaller) {
		return nil, fmt.Errorf("%s/README.md never runs %s", OpenCodeDir, openCodeInstaller)
	}
	readme = strings.ReplaceAll(readme, openCodeInstaller, installer)
	readme, err := replaceOnce(readme,
		regexp.MustCompile("and curl or wget, with which it downloads `"+regexp.QuoteMeta(openCodeRepository)+"`'s tarball\\."),
		"and curl or wget, with which it downloads `"+source+"`'s tarball.",
		OpenCodeDir+"/README.md's installer requirements")
	if err != nil {
		return nil, err
	}
	readme, err = replaceSections(readme, OpenCodeDir, map[string]string{
		"Maintainers": "This plugin is generated from [`" + OpenCodeDir + "`](" + homepage(OpenCodeDir) + ") in bex's repository, " +
			"where its tests run. Open issues and pull requests there.\n",
	})
	return []byte(readme), err
}

// replaceOnce replaces re's one match in text, and fails when re matches
// none or several, rather than write a file that kept what it should not.
func replaceOnce(text string, re *regexp.Regexp, with, what string) (string, error) {
	if n := len(re.FindAllStringIndex(text, -1)); n != 1 {
		return "", fmt.Errorf("%s: found %d times, want once", what, n)
	}
	return re.ReplaceAllLiteralString(text, with), nil
}
