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

// Command plugins regenerates bex's agent plugins (Claude Code, Codex,
// Cursor, Pi, OpenCode) and the repository files that list them from the
// skills pack (w4/m631, w4/m745, w4/789). Run it from lego/cli after
// changing the pack or a plugin's files under internal/skills/packgen: go run
// ./hack/plugins.
//
// With -pi-package DIR -pi-source SOURCE it regenerates nothing and writes
// the checkout's Pi package into DIR as a source of its own holds it, a
// repository or an npm package that `pi install SOURCE` fetches (w4/785).
// .github/workflows/sync-plugins.yml publishes it to bex-co/bex-pi-plugin.
//
// With -claude-code-marketplace DIR -claude-code-source OWNER/REPO it writes
// the checkout's Claude Code plugin and marketplace into DIR as that GitHub
// repository holds them, for `/plugin marketplace add OWNER/REPO` (w4/787):
// the plugin at the root, or under -claude-code-dir in a repository shared
// with other clients' plugins. sync-plugins.yml publishes the first form to
// bex-co/bex-plugin-claude-code.
//
// With -opencode-plugin DIR -opencode-source OWNER/REPO it writes the
// checkout's OpenCode plugin into DIR as that GitHub repository holds it,
// its installer downloading the repository's tarball with curl or wget
// (w4/797): at the root, or under -opencode-dir in a shared repository.
// sync-plugins.yml publishes the first form to bex-co/bex-opencode-plugin.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/bex-co/bex/lego/cli/internal/skills/packgen"
)

func main() {
	piPackage := flag.String("pi-package", "", "write the Pi package into this empty directory instead of regenerating")
	piSource := flag.String("pi-source", "", "with -pi-package, what pi install takes: https://github.com/<owner>/<repo> or npm:<name>")
	ccMarketplace := flag.String("claude-code-marketplace", "", "write the Claude Code plugin and marketplace into this empty directory instead of regenerating")
	ccSource := flag.String("claude-code-source", "", "with -claude-code-marketplace, what /plugin marketplace add takes: <owner>/<repo>")
	ccDir := flag.String("claude-code-dir", ".", "with -claude-code-marketplace, the plugin's directory in that repository")
	ocPlugin := flag.String("opencode-plugin", "", "write the OpenCode plugin into this empty directory instead of regenerating")
	ocSource := flag.String("opencode-source", "", "with -opencode-plugin, the GitHub repository its installer downloads: <owner>/<repo>")
	ocDir := flag.String("opencode-dir", ".", "with -opencode-plugin, the plugin's directory in that repository")
	flag.Parse()
	trees := 0
	for _, out := range []string{*piPackage, *ccMarketplace, *ocPlugin} {
		if out != "" {
			trees++
		}
	}
	var err error
	switch {
	case trees > 1:
		err = errors.New("-pi-package, -claude-code-marketplace and -opencode-plugin write one tree each; run them apart")
	case *piPackage != "":
		err = packgen.GeneratePiPackage("../..", *piPackage, *piSource)
	case *ccMarketplace != "":
		err = packgen.GenerateClaudeCodeMarketplace("../..", *ccMarketplace, *ccSource, *ccDir)
	case *ocPlugin != "":
		err = packgen.GenerateOpenCodePlugin("../..", *ocPlugin, *ocSource, *ocDir)
	case *piSource != "":
		err = errors.New("-pi-source needs -pi-package")
	case *ccSource != "" || *ccDir != ".":
		err = errors.New("-claude-code-source and -claude-code-dir need -claude-code-marketplace")
	case *ocSource != "" || *ocDir != ".":
		err = errors.New("-opencode-source and -opencode-dir need -opencode-plugin")
	default:
		err = packgen.GeneratePlugins("internal/skills/pack", "../..")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "plugins:", err)
		os.Exit(1)
	}
}
