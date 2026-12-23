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
	"bytes"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// rootEntries lists the names at dir's root.
func rootEntries(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// A repository of the plugin's own holds what bex-co/bex's ClaudeCodeDir and
// ClaudeCodeMarketplace hold, as Render's render-plugin-claude-code holds its
// plugin and the marketplace that lists it (w4/787). Only what names the
// repository changes: the manifest's homepage and repository, the
// marketplace's path to the plugin, and the README's install commands. The
// plugin keeps its version, so a user moving to the repository gets the same
// plugin.
func TestClaudeCodeMarketplaceOfItsOwn(t *testing.T) {
	for _, layout := range []struct {
		name, source, dir string
		root              []string // the repository's root
		pluginSource      string   // the marketplace's path to the plugin
		homepage          string
	}{{
		name:         "one repository per client",
		source:       "bex-co/bex-plugin-claude-code",
		dir:          ".",
		root:         []string{".claude-plugin", ".mcp.json", "LICENSE", "README.md", "agents", "commands", "hooks", "scripts", "skills"},
		pluginSource: "./",
		homepage:     "https://github.com/bex-co/bex-plugin-claude-code",
	}, {
		name:         "one repository shared by the clients",
		source:       "bex-co/bex-plugins",
		dir:          ClaudeCodeDir,
		root:         []string{".claude-plugin", "plugins"},
		pluginSource: "./" + ClaudeCodeDir,
		homepage:     "https://github.com/bex-co/bex-plugins/tree/main/" + ClaudeCodeDir,
	}} {
		t.Run(layout.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "repo")
			if err := GenerateClaudeCodeMarketplace(repoRoot, out, layout.source, layout.dir); err != nil {
				t.Fatal(err)
			}
			if got := rootEntries(t, out); !slices.Equal(got, layout.root) {
				t.Errorf("repository root holds %v, want %v", got, layout.root)
			}
			plugin := filepath.Join(out, filepath.FromSlash(layout.dir))

			want, err := readFiles(os.DirFS(repoRoot), ClaudeCodeDir, ".")
			if err != nil {
				t.Fatal(err)
			}
			got, err := readFiles(os.DirFS(plugin), ".", ".")
			if err != nil {
				t.Fatal(err)
			}
			manifest, readme := ".claude-plugin/plugin.json", "README.md"
			if layout.dir == "." {
				delete(got, ClaudeCodeMarketplace) // the marketplace shares the plugin's root
			}
			for name, data := range want {
				if name == manifest || name == readme {
					continue
				}
				if !bytes.Equal(got[name], data) {
					t.Errorf("%s differs from %s/%s", name, ClaudeCodeDir, name)
				}
			}
			for name := range got {
				if _, ok := want[name]; !ok {
					t.Errorf("%s is not in %s", name, ClaudeCodeDir)
				}
			}
			if n := skillCount(t, plugin); n != 21 {
				t.Errorf("plugin has %d skills, want the pack's 21", n)
			}
			if info, err := os.Stat(filepath.Join(plugin, "scripts", "validate-render-yaml-hook.sh")); err != nil || info.Mode()&0o111 == 0 {
				t.Errorf("the hook script is missing or not executable: %v", err)
			}

			var own, src map[string]any
			readJSON(t, filepath.Join(plugin, filepath.FromSlash(manifest)), &own)
			readJSON(t, filepath.Join(repoRoot, ClaudeCodeDir, filepath.FromSlash(manifest)), &src)
			if own["homepage"] != layout.homepage || own["repository"] != "https://github.com/"+layout.source {
				t.Errorf("homepage, repository = %v, %v; want %s, https://github.com/%s", own["homepage"], own["repository"], layout.homepage, layout.source)
			}
			delete(own, "homepage")
			delete(own, "repository")
			delete(src, "homepage")
			delete(src, "repository")
			if a, b := mustJSON(t, src), mustJSON(t, own); a != b {
				t.Errorf("plugin.json = %s\nwant %s/.claude-plugin/plugin.json's %s", b, ClaudeCodeDir, a)
			}

			var index, srcIndex claudeMarketplace
			readJSON(t, filepath.Join(out, ClaudeCodeMarketplace), &index)
			readJSON(t, filepath.Join(repoRoot, ClaudeCodeMarketplace), &srcIndex)
			if len(index.Plugins) != 1 || index.Plugins[0].Source != layout.pluginSource {
				t.Fatalf("marketplace lists %+v, want bex at %s", index.Plugins, layout.pluginSource)
			}
			if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(path.Join(index.Plugins[0].Source, manifest)))); err != nil {
				t.Errorf("the marketplace's plugin path holds no plugin: %v", err)
			}
			index.Plugins[0].Source = srcIndex.Plugins[0].Source
			if a, b := mustJSON(t, srcIndex), mustJSON(t, index); a != b {
				t.Errorf("marketplace = %s\nwant %s's %s", b, ClaudeCodeMarketplace, a)
			}

			data, err := os.ReadFile(filepath.Join(plugin, readme))
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			for _, line := range []string{
				"/plugin marketplace add " + layout.source + "\n/plugin install bex@bex-plugins\n",
				"claude plugin marketplace add " + layout.source + "\nclaude plugin install bex@bex-plugins\n",
				"](" + homepage(ClaudeCodeDir) + ")",
				"`claude plugin marketplace remove bex-plugins` first",
			} {
				if !strings.Contains(text, line) {
					t.Errorf("README does not contain %q", line)
				}
			}
			// What only bex-co/bex's clone needs, or only its checkout can do.
			for _, monorepo := range []string{"marketplace add bex-co/bex\n", "marketplace add bex-co/bex ", "--sparse", "large repository", "hack/plugins"} {
				if strings.Contains(text, monorepo) {
					t.Errorf("README still says %q", monorepo)
				}
			}
			source := string(want[readme])
			if intro, _, _ := strings.Cut(source, "\n## "); !strings.HasPrefix(text, intro+"\n## ") {
				t.Errorf("README's introduction differs from %s/README.md's", ClaudeCodeDir)
			}
			if body := readmeSection(source, "Requirements"); body == "" || readmeSection(text, "Requirements") != body {
				t.Errorf("README section Requirements differs from %s/README.md's", ClaudeCodeDir)
			}
		})
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// A source /plugin marketplace add would not read as a GitHub repository, a
// plugin directory outside the repository, and a directory that already
// holds files are refused: the tree is written whole, never over a checkout.
func TestClaudeCodeMarketplaceOfItsOwnRefuses(t *testing.T) {
	const source = "bex-co/bex-plugin-claude-code"
	for _, bad := range []string{
		"",
		"bex-co",
		"https://github.com/bex-co/bex-plugin-claude-code",
		"github.com/bex-co/bex-plugin-claude-code",
		"bex-co/bex-plugin-claude-code/plugins",
		"bex-co/bex-plugin-claude-code#main",
	} {
		if err := GenerateClaudeCodeMarketplace(repoRoot, filepath.Join(t.TempDir(), "repo"), bad, "."); err == nil {
			t.Errorf("source %q accepted", bad)
		}
	}
	for _, bad := range []string{"", "/plugins", "../plugins", "plugins/../..", "plugins/", "./plugins"} {
		if err := GenerateClaudeCodeMarketplace(repoRoot, filepath.Join(t.TempDir(), "repo"), source, bad); err == nil {
			t.Errorf("plugin directory %q accepted", bad)
		}
	}
	out := t.TempDir()
	keep := filepath.Join(out, "keep.txt")
	if err := os.WriteFile(keep, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := GenerateClaudeCodeMarketplace(repoRoot, out, source, "."); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Errorf("non-empty directory: err = %v, want a refusal", err)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 1 {
		t.Errorf("a refused write left %d entries", len(entries))
	}
}

// A plugin README that lost a section the repository rewrites fails, rather
// than ship bex-co/bex's install steps to the repository's users.
func TestClaudeCodeMarketplaceNeedsReadmeSections(t *testing.T) {
	for _, missing := range []string{"Install", "Maintainers"} {
		root := t.TempDir()
		for _, p := range []string{ClaudeCodeDir, ".claude-plugin"} {
			if err := os.CopyFS(filepath.Join(root, p), os.DirFS(filepath.Join(repoRoot, p))); err != nil {
				t.Fatal(err)
			}
		}
		file := filepath.Join(root, ClaudeCodeDir, "README.md")
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, bytes.Replace(data, []byte("\n## "+missing+"\n"), []byte("\n## Other\n"), 1), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(t.TempDir(), "repo")
		if err := GenerateClaudeCodeMarketplace(root, out, "bex-co/bex-plugin-claude-code", "."); err == nil || !strings.Contains(err.Error(), "## "+missing) {
			t.Errorf("README without %s: err = %v", missing, err)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("a refused write created %s", out)
		}
	}
}
