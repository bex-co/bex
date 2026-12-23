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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// between is the part of text from start up to end, both included; "" when
// either is missing.
func between(text, start, end string) string {
	i := strings.Index(text, start)
	if i < 0 {
		return ""
	}
	j := strings.Index(text[i:], end)
	if j < 0 {
		return ""
	}
	return text[i : i+j+len(end)]
}

// A repository of the plugin's own holds what OpenCodeDir's installer reads,
// as Render's render-opencode-plugin does, with an installer that downloads
// the repository's tarball with curl or wget instead of cloning bex-co/bex
// with git (w4/797). Only what names the repository or the fetch changes:
// the installer's header, its source variables, its fetch and its
// requirements, and the README's commands and requirements.
func TestOpenCodePluginOfItsOwn(t *testing.T) {
	for _, layout := range []struct {
		name, source, dir string
		root              []string // the repository's root
		installer         string   // the raw URL the README's commands pipe to bash
	}{{
		name:      "one repository per client",
		source:    "bex-co/bex-opencode-plugin",
		dir:       ".",
		root:      []string{"LICENSE", "README.md", "assets", "install.sh"},
		installer: "https://raw.githubusercontent.com/bex-co/bex-opencode-plugin/main/install.sh",
	}, {
		name:      "one repository shared by the clients",
		source:    "bex-co/bex-plugins",
		dir:       OpenCodeDir,
		root:      []string{"plugins"},
		installer: "https://raw.githubusercontent.com/bex-co/bex-plugins/main/" + OpenCodeDir + "/install.sh",
	}} {
		t.Run(layout.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "repo")
			if err := GenerateOpenCodePlugin(repoRoot, out, layout.source, layout.dir); err != nil {
				t.Fatal(err)
			}
			if got := rootEntries(t, out); !slices.Equal(got, layout.root) {
				t.Errorf("repository root holds %v, want %v", got, layout.root)
			}
			plugin := filepath.Join(out, filepath.FromSlash(layout.dir))
			src := filepath.Join(repoRoot, OpenCodeDir)

			got, err := readFiles(os.DirFS(plugin), ".", ".")
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range openCodeRuntime {
				want, err := readFiles(os.DirFS(src), p, p)
				if err != nil {
					t.Fatal(err)
				}
				if len(want) == 0 {
					t.Fatalf("%s/%s is empty", OpenCodeDir, p)
				}
				for name, data := range want {
					if !bytes.Equal(got[name], data) {
						t.Errorf("%s differs from %s/%s", name, OpenCodeDir, name)
					}
					delete(got, name)
				}
			}
			delete(got, "install.sh")
			delete(got, "README.md")
			for name := range got {
				t.Errorf("%s is not something the installer reads", name)
			}
			if n := skillCount(t, filepath.Join(plugin, "assets", "opencode")); n != 21 {
				t.Errorf("plugin has %d skills, want the pack's 21", n)
			}

			info, err := os.Stat(filepath.Join(plugin, "install.sh"))
			if err != nil || info.Mode()&0o111 == 0 {
				t.Fatalf("install.sh is missing or not executable: %v", err)
			}
			script := readText(t, filepath.Join(plugin, "install.sh"))
			for _, line := range []string{
				"#   curl -fsSL " + layout.installer + " | bash -s -- --enable-mcp\n",
				`REPO_TARBALL_URL="${BEX_OPENCODE_PLUGIN_TARBALL_URL:-https://github.com/` + layout.source + `/archive/refs/heads/main.tar.gz}"` + "\n",
				`PLUGIN_DIR="` + layout.dir + `"` + "\n",
				"Requires Node.js 18+ or Bun, and curl or wget.\n",
				`    curl -fsSL "$REPO_TARBALL_URL" -o "$ARCHIVE"` + "\n",
				`    wget -qO "$ARCHIVE" "$REPO_TARBALL_URL"` + "\n",
				`    echo "Install requires curl or wget." >&2` + "\n",
			} {
				if !strings.Contains(script, line) {
					t.Errorf("install.sh does not contain %q", line)
				}
			}
			if gitCommand.MatchString(script) || strings.Contains(script, "bex-co/bex.git") {
				t.Errorf("install.sh still fetches bex-co/bex with git:\n%s", script)
			}
			// The options, their parsing, the runtime check, and the install
			// itself are OpenCodeDir's, so both installers behave alike.
			own := readText(t, filepath.Join(src, "install.sh"))
			for _, part := range [][2]string{
				{"Usage: install.sh [options]\n", "HELP\n}\n"},
				{"while [[ $# -gt 0 ]]; do\n", "\nfi\n"},
			} {
				if a, b := between(own, part[0], part[1]), between(script, part[0], part[1]); a == "" || a != b {
					t.Errorf("install.sh's %q…%q = %q, want %s/install.sh's %q", part[0], part[1], b, OpenCodeDir, a)
				}
			}
			_, a, _ := strings.Cut(own, "\nif [[ ! -f ")
			if _, b, _ := strings.Cut(script, "\nif [[ ! -f "); a == "" || a != b {
				t.Errorf("install.sh ends %q, want %s/install.sh's %q", b, OpenCodeDir, a)
			}

			text := readText(t, filepath.Join(plugin, "README.md"))
			for _, line := range []string{
				"curl -fsSL " + layout.installer + " | bash\n",
				"curl -fsSL " + layout.installer + " | bash -s -- --enable-mcp\n",
				"curl -fsSL " + layout.installer + " | bash -s -- --force\n",
				"curl -fsSL " + layout.installer + " | bash -s -- --dry-run\n",
				"requires Node.js 18+ or Bun, and curl or wget, with which it downloads `" + layout.source + "`'s tarball.",
				"](" + homepage(OpenCodeDir) + ")",
			} {
				if !strings.Contains(text, line) {
					t.Errorf("README does not contain %q", line)
				}
			}
			if layout.source != openCodeRepository && strings.Contains(text, openCodeRepository) {
				t.Errorf("README still names %s", openCodeRepository)
			}
			// What only bex-co/bex's clone needs, or only its checkout can do.
			for _, monorepo := range []string{"/bex-co/bex/main/", "and git", "sparse", "git clone", "hack/plugins", "npm run verify"} {
				if strings.Contains(text, monorepo) {
					t.Errorf("README still says %q", monorepo)
				}
			}
			readme := readText(t, filepath.Join(src, "README.md"))
			if intro, _, _ := strings.Cut(readme, "\n## "); !strings.HasPrefix(text, intro+"\n## ") {
				t.Errorf("README's introduction differs from %s/README.md's", OpenCodeDir)
			}
			for _, heading := range []string{"What you get", "Setting up the bex CLI", "Using the plugin", "Removing the plugin", "License"} {
				if body := readmeSection(readme, heading); body == "" || readmeSection(text, heading) != body {
					t.Errorf("README section %s differs from %s/README.md's", heading, OpenCodeDir)
				}
			}
		})
	}
}

func readText(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// A source the installer could not download as a GitHub repository, a plugin
// directory outside the repository, and a directory that already holds files
// are refused: the tree is written whole, never over a checkout.
func TestOpenCodePluginOfItsOwnRefuses(t *testing.T) {
	const source = "bex-co/bex-opencode-plugin"
	for _, bad := range []string{
		"",
		"bex-co",
		"https://github.com/bex-co/bex-opencode-plugin",
		"bex-co/bex-opencode-plugin/plugins",
		"bex-co/bex-opencode-plugin#main",
		`bex-co/x"; rm -rf ~; "`,
	} {
		if err := GenerateOpenCodePlugin(repoRoot, filepath.Join(t.TempDir(), "repo"), bad, "."); err == nil {
			t.Errorf("source %q accepted", bad)
		}
	}
	for _, bad := range []string{"", "/plugins", "../plugins", "plugins/", "./plugins", "plugins/$(id)", `plugins/"bex"`} {
		if err := GenerateOpenCodePlugin(repoRoot, filepath.Join(t.TempDir(), "repo"), source, bad); err == nil {
			t.Errorf("plugin directory %q accepted", bad)
		}
	}
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "keep.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := GenerateOpenCodePlugin(repoRoot, out, source, "."); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Errorf("non-empty directory: err = %v, want a refusal", err)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 1 {
		t.Errorf("a refused write left %d entries", len(entries))
	}
}

// An installer or README that changed where the generator rewrites it fails,
// rather than ship an installer that still clones bex-co/bex with git, or
// a README that installs from another repository.
func TestOpenCodePluginNeedsItsText(t *testing.T) {
	for _, c := range []struct {
		file, old, new, err string
	}{
		{"install.sh", "\nset -euo pipefail\n", "\n", "opening comment"},
		{"install.sh", "\nREPOSITORY=", "\nORIGIN=", "REPOSITORY and PLUGIN_DIR"},
		{"install.sh", "\nif [[ -z \"$SOURCE_DIR\" ]]; then\n", "\nif [[ -z \"$SOURCE_DIR\" && -z \"${CI:-}\" ]]; then\n", "git fetch"},
		{"install.sh", "Bun, and git.", "Bun, and git 2.25+.", "requirements"},
		{"install.sh", "\n\"$RUNTIME\" ", "\ngit --version >/dev/null\n\"$RUNTIME\" ", "still needs git"},
		{"README.md", openCodeInstaller, "https://bex.co/opencode/install.sh", "never runs"},
		{"README.md", "with which it downloads", "to download", "installer requirements"},
		{"README.md", "\n## Maintainers\n", "\n## Contributing\n", "## Maintainers"},
	} {
		root := t.TempDir()
		dir := filepath.Join(root, filepath.FromSlash(OpenCodeDir))
		if err := os.CopyFS(filepath.Join(dir, "assets"), os.DirFS(filepath.Join(repoRoot, OpenCodeDir, "assets"))); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"LICENSE", "README.md", "install.sh"} {
			data, err := os.ReadFile(filepath.Join(repoRoot, OpenCodeDir, name))
			if err != nil {
				t.Fatal(err)
			}
			if name == c.file {
				if !bytes.Contains(data, []byte(c.old)) {
					t.Fatalf("%s/%s has no %q", OpenCodeDir, name, c.old)
				}
				data = bytes.ReplaceAll(data, []byte(c.old), []byte(c.new))
			}
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		out := filepath.Join(t.TempDir(), "repo")
		if err := GenerateOpenCodePlugin(root, out, "bex-co/bex-opencode-plugin", "."); err == nil || !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s with %q for %q: err = %v, want one naming %s", c.file, c.new, c.old, err, c.err)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("a refused write created %s", out)
		}
	}
}
