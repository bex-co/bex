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
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
)

// Claude Code clones a GitHub marketplace's repository whole, so
// `/plugin marketplace add bex-co/bex` fetches all of bex-co/bex (299 MB) to
// reach ClaudeCodeDir, where Render's plugin is a repository of its own that
// lists itself, render-oss/render-plugin-claude-code (w4/787).
// GenerateClaudeCodeMarketplace writes the tree such a repository holds: the
// checkout's plugin, and the marketplace that lists it, with the manifest and
// the README naming that repository. The tests stay in bex-co/bex, where CI
// runs them, and .github/workflows/sync-plugins.yml publishes the tree to
// bex-co/bex-plugin-claude-code.

// gitHubRepository is a GitHub repository as `/plugin marketplace add` takes
// it, <owner>/<repo>, as Render's `render-oss/render-plugin-claude-code`.
var gitHubRepository = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)

// GenerateClaudeCodeMarketplace writes bex's Claude Code plugin and its
// marketplace into out as GitHub repository source holds them, from the
// checkout at root (ClaudeCodeDir and ClaudeCodeMarketplace). dir is where
// the plugin goes in that repository: "." for a repository of the plugin's
// own, as Render's, or a subdirectory such as ClaudeCodeDir for one shared
// with other clients' plugins. The marketplace is always
// ClaudeCodeMarketplace, where Claude Code looks for it. out must be empty
// or absent, because the tree is written whole, never merged into another.
func GenerateClaudeCodeMarketplace(root, out, source, dir string) error {
	if err := emptyOrAbsent(out); err != nil {
		return err
	}
	if !gitHubRepository.MatchString(source) {
		return fmt.Errorf("claude code source %q is not <owner>/<repo>", source)
	}
	// "." or a clean relative path inside the repository.
	if !fs.ValidPath(dir) {
		return fmt.Errorf("plugin directory %q is not a relative path inside the repository", dir)
	}
	files, err := readFiles(os.DirFS(root), ClaudeCodeDir, dir)
	if err != nil {
		return err
	}
	repo := "https://github.com/" + source
	home := repo
	if dir != "." {
		home += "/tree/main/" + dir
	}

	manifest := path.Join(dir, ".claude-plugin", "plugin.json")
	var plugin claudeManifest
	if err := json.Unmarshal(files[manifest], &plugin); err != nil {
		return fmt.Errorf("%s/.claude-plugin/plugin.json: %w", ClaudeCodeDir, err)
	}
	plugin.Homepage, plugin.Repository = home, repo
	if files[manifest], err = marshal(plugin); err != nil {
		return err
	}

	readme := path.Join(dir, "README.md")
	shell := "claude plugin marketplace add " + source + "\nclaude plugin install bex@" + marketplaceName + "\n"
	body, err := replaceSections(string(files[readme]), ClaudeCodeDir, map[string]string{
		"Install": "In Claude Code:\n\n```text\n/plugin marketplace add " + source + "\n/plugin install bex@" + marketplaceName + "\n```\n\n" +
			"Or from a shell:\n\n```sh\n" + shell + "```\n\n" +
			"If you already added `" + marketplaceName + "` from `bex-co/bex`, run `claude plugin marketplace remove " + marketplaceName + "` first, " +
			"which also uninstalls the plugin: Claude Code keeps one source per marketplace name.\n",
		"Maintainers": "This plugin is generated from [`" + ClaudeCodeDir + "`](" + homepage(ClaudeCodeDir) + ") in bex's repository, " +
			"where its tests run. Open issues and pull requests there.\n",
	})
	if err != nil {
		return err
	}
	files[readme] = []byte(body)

	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ClaudeCodeMarketplace)))
	if err != nil {
		return err
	}
	var index claudeMarketplace
	if err := json.Unmarshal(data, &index); err != nil {
		return fmt.Errorf("%s: %w", ClaudeCodeMarketplace, err)
	}
	if len(index.Plugins) != 1 || index.Plugins[0].Name != plugin.Name {
		return fmt.Errorf("%s lists %d plugins, want %s alone", ClaudeCodeMarketplace, len(index.Plugins), plugin.Name)
	}
	// A path in the marketplace's own clone, so Claude Code fetches the
	// repository once; Render's names its own repository and is cloned twice.
	index.Plugins[0].Source = "./" + dir
	if dir == "." {
		index.Plugins[0].Source = "./"
	}
	if files[ClaudeCodeMarketplace], err = marshal(index); err != nil {
		return err
	}
	return writeFiles(out, files)
}
