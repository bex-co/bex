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
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// repoRoot is the repository root, seen from this package.
const repoRoot = "../../../../.."

// generate runs GeneratePlugins from the pack at pack into a new root, which
// holds the repository's Pi package.json as its only input.
func generate(t *testing.T, pack string) string {
	t.Helper()
	root := t.TempDir()
	pkg, err := os.ReadFile(filepath.Join(repoRoot, PiDir, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFile(filepath.Join(root, PiDir, "package.json"), pkg); err != nil {
		t.Fatal(err)
	}
	if err := GeneratePlugins(pack, root); err != nil {
		t.Fatal(err)
	}
	return root
}

// Generated lists every path under the repository root that GeneratePlugins
// writes, so a test can compare them with what it generates.
func Generated() []string {
	paths := []string{PiPackage}
	for _, t := range targets {
		if t.write == nil {
			paths = append(paths, t.dir+"/"+t.skills, t.dir+"/LICENSE")
		} else {
			paths = append(paths, t.dir, t.index)
		}
	}
	return paths
}

// The plugins in the repository are exactly what the pack and packgen's
// trees generate (w4/m631, w4/m745): a skill changed in the pack but not in a
// plugin, a hand edit to a generated file, or a stale version fails here.
func TestPluginsMatchPack(t *testing.T) {
	for _, problem := range diffTrees(t, generate(t, "../pack"), repoRoot, Generated()...) {
		t.Error(problem)
	}
	if t.Failed() {
		t.Log("regenerate with `go run ./hack/plugins` from lego/cli")
	}
}

func TestGeneratedCoversEveryPluginAndIndex(t *testing.T) {
	want := []string{
		ClaudeCodeDir, ClaudeCodeMarketplace, CodexDir, CodexMarketplace, CursorDir, CursorMarketplace,
		PiDir + "/skills", PiDir + "/LICENSE", PiPackage,
		OpenCodeDir + "/assets/opencode/skills", OpenCodeDir + "/LICENSE",
	}
	got := Generated()
	for _, p := range want {
		if !slices.Contains(got, p) {
			t.Errorf("Generated() = %v, missing %s", got, p)
		}
	}
	// Pi's and OpenCode's own sources and tests are not generated, so the
	// drift test leaves them alone.
	for _, dir := range []string{PiDir, OpenCodeDir} {
		if slices.Contains(got, dir) {
			t.Errorf("Generated() names all of %s; only its skills and LICENSE are generated", dir)
		}
	}
}

func TestPluginDiffNamesEveryDrift(t *testing.T) {
	want, got := generate(t, "../pack"), generate(t, "../pack")
	for _, drift := range []struct{ path, content string }{
		{ClaudeCodeDir + "/skills/bex-deploy/SKILL.md", "stale"},
		{CodexDir + "/extra.md", ""},
		{PiDir + "/skills/bex-debug/SKILL.md", "stale"},
		{PiPackage, "{}"},
		{OpenCodeDir + "/assets/opencode/skills/bex-monitor/SKILL.md", "stale"},
	} {
		if err := os.WriteFile(filepath.Join(got, drift.path), []byte(drift.content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(got, CursorDir, "agents", "bex-assistant.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(got, CursorDir, "scripts", "validate-render-yaml-hook.sh"), 0o644); err != nil {
		t.Fatal(err)
	}
	problems := strings.Join(diffTrees(t, want, got, Generated()...), "\n")
	for _, drift := range []string{
		ClaudeCodeDir + "/skills/bex-deploy/SKILL.md differs",
		CodexDir + "/extra.md is not generated",
		CursorDir + "/agents/bex-assistant.md is missing",
		CursorDir + "/scripts/validate-render-yaml-hook.sh is not executable",
		PiDir + "/skills/bex-debug/SKILL.md differs",
		PiPackage + " differs",
		OpenCodeDir + "/assets/opencode/skills/bex-monitor/SKILL.md differs",
	} {
		if !strings.Contains(problems, drift) {
			t.Errorf("drift %q not reported in:\n%s", drift, problems)
		}
	}
}

// diffTrees compares the generated paths under want with those under got.
func diffTrees(t *testing.T, want, got string, paths ...string) []string {
	t.Helper()
	read := func(root string) map[string]os.FileMode {
		files := map[string]os.FileMode{}
		for _, p := range paths {
			err := filepath.WalkDir(filepath.Join(root, p), func(file string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				info, err := d.Info()
				if err != nil {
					return err
				}
				rel, err := filepath.Rel(root, file)
				files[filepath.ToSlash(rel)] = info.Mode()
				return err
			})
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
		return files
	}
	wantFiles, gotFiles := read(want), read(got)
	var problems []string
	for name, mode := range wantFiles {
		gotMode, ok := gotFiles[name]
		if !ok {
			problems = append(problems, name+" is missing")
			continue
		}
		a, errA := os.ReadFile(filepath.Join(want, name))
		b, errB := os.ReadFile(filepath.Join(got, name))
		if errA != nil || errB != nil {
			t.Fatal(errA, errB)
		}
		if !bytes.Equal(a, b) {
			problems = append(problems, name+" differs from what packgen generates")
		}
		if mode&0o111 != 0 && gotMode&0o111 == 0 {
			problems = append(problems, name+" is not executable")
		}
	}
	for name := range gotFiles {
		if _, ok := wantFiles[name]; !ok {
			problems = append(problems, name+" is not generated")
		}
	}
	return problems
}

func readJSON(t *testing.T, file string, v any) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
}

// mcpServer reads a plugin's .mcp.json and returns its one server, bex.
func mcpServer(t *testing.T, plugin string) map[string]any {
	t.Helper()
	var mcp struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	readJSON(t, filepath.Join(plugin, ".mcp.json"), &mcp)
	server := mcp.MCPServers["bex"]
	if len(mcp.MCPServers) != 1 || server["url"] != MCPURL {
		t.Errorf("%s/.mcp.json = %v, want one server bex at %s", plugin, mcp.MCPServers, MCPURL)
	}
	return server
}

// skillCount is the number of the pack's skills a plugin carries.
func skillCount(t *testing.T, plugin string) int {
	t.Helper()
	skills, err := filepath.Glob(filepath.Join(plugin, "skills", "*", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	return len(skills)
}

// versions generates the plugins from the pack and from the pack with one
// skill changed, and returns the version manifest reads from each.
func versions(t *testing.T, manifest string) (before, after string) {
	t.Helper()
	var m struct {
		Version string `json:"version"`
	}
	readJSON(t, filepath.Join(generate(t, "../pack"), manifest), &m)
	before = m.Version
	pack := t.TempDir()
	if err := os.CopyFS(pack, os.DirFS("../pack")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pack, "skills", "bex-deploy", "SKILL.md"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	readJSON(t, filepath.Join(generate(t, pack), manifest), &m)
	return before, m.Version
}

// The Claude Code plugin carries the pack's 21 skills, bex's agent and
// commands, the MCP server with Render's client id `claude`, and a version
// that follows its contents.
func TestClaudeCodePluginContents(t *testing.T) {
	root := generate(t, "../pack")
	plugin := filepath.Join(root, ClaudeCodeDir)
	if n := skillCount(t, plugin); n != 21 {
		t.Errorf("plugin has %d skills, want the pack's 21", n)
	}
	for _, file := range []string{"agents/bex-assistant.md", "commands/deploy-to-bex.md", "commands/check-bex-status.md", "hooks/hooks.json", "README.md"} {
		if _, err := os.Stat(filepath.Join(plugin, file)); err != nil {
			t.Error(err)
		}
	}
	server := mcpServer(t, plugin)
	// Render's plugin signs in with its fixed public client id `claude`, and
	// bex seeds the same one (w4/m743, scripts/ops/auth-bootstrap-client.sh).
	if oauth, _ := server["oauth"].(map[string]any); server["type"] != "http" || len(oauth) != 1 || oauth["clientId"] != "claude" {
		t.Errorf("server bex = %v, want type http and exactly oauth {clientId: claude}, as Render's plugin", server)
	}
	var index claudeMarketplace
	readJSON(t, filepath.Join(root, ClaudeCodeMarketplace), &index)
	if index.Name != "bex-plugins" || len(index.Plugins) != 1 || index.Plugins[0].Name != "bex" || index.Plugins[0].Source != "./"+ClaudeCodeDir {
		t.Errorf("marketplace = %+v, want bex-plugins listing bex at ./%s", index, ClaudeCodeDir)
	}
	before, after := versions(t, ClaudeCodeDir+"/.claude-plugin/plugin.json")
	if !strings.HasPrefix(before, "1.0.0+") || after == before {
		t.Errorf("version %q → %q after a skill changed; want bex's 1.0.0+<digest>, changing with the contents", before, after)
	}
}

// The Claude Code plugin carries the icon Anthropic's plugin directory lists
// it with (w4/786). The directory reads .claude-plugin/icon.png, a square PNG
// of 512 to 2048 px under 2 MB, only the first time the plugin is saved or
// submitted in its portal, so the icon has to be in place before that.
func TestClaudeCodePluginHasDirectoryIcon(t *testing.T) {
	root := generate(t, "../pack")
	file := filepath.Join(root, ClaudeCodeDir, ".claude-plugin", "icon.png")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("%s: %v; want a PNG", file, err)
	}
	if cfg.Width != cfg.Height || cfg.Width < 512 || cfg.Width > 2048 || len(data) >= 2<<20 {
		t.Errorf("icon is %dx%d px, %d bytes; want square, 512 to 2048 px, under 2 MB", cfg.Width, cfg.Height, len(data))
	}
}

// The Codex plugin is Render's render-codex-plugin with bex's values: the
// skills, the MCP server with Render's client id `codex`, the validation
// helper and the interface block, with no ChatGPT app (bex registers none).
// The repository's .agents/plugins/marketplace.json lists it, which Codex
// reads before the Claude Code and Cursor marketplaces.
func TestCodexPluginContents(t *testing.T) {
	root := generate(t, "../pack")
	plugin := filepath.Join(root, CodexDir)
	if n := skillCount(t, plugin); n != 21 {
		t.Errorf("plugin has %d skills, want the pack's 21", n)
	}
	server := mcpServer(t, plugin)
	if oauth, _ := server["oauth"].(map[string]any); server["type"] != "http" || len(oauth) != 1 || oauth["client_id"] != "codex" {
		t.Errorf("server bex = %v, want type http and exactly oauth {client_id: codex}, as Render's plugin", server)
	}
	var manifest map[string]any
	readJSON(t, filepath.Join(plugin, ".codex-plugin", "plugin.json"), &manifest)
	if _, ok := manifest["apps"]; ok {
		t.Error("manifest names a ChatGPT app; bex registers none")
	}
	if manifest["name"] != "bex" || manifest["skills"] != "./skills/" || manifest["mcpServers"] != "./.mcp.json" {
		t.Errorf("manifest = %v, want bex with ./skills/ and ./.mcp.json", manifest)
	}
	ui, _ := manifest["interface"].(map[string]any)
	for _, key := range []string{"composerIcon", "logo"} {
		rel, _ := ui[key].(string)
		if !strings.HasPrefix(rel, "./") {
			t.Errorf("interface.%s = %q, want a ./ path, as Codex requires", key, rel)
		} else if _, err := os.Stat(filepath.Join(plugin, rel)); err != nil {
			t.Errorf("interface.%s: %v", key, err)
		}
	}
	if prompts, _ := ui["defaultPrompt"].([]any); ui["displayName"] != "bex" || len(prompts) != 3 {
		t.Errorf("interface = %v, want displayName bex and three default prompts (Codex keeps at most three)", ui)
	}
	for _, url := range []string{"websiteURL", "privacyPolicyURL", "termsOfServiceURL"} {
		if v, _ := ui[url].(string); !strings.HasPrefix(v, "https://bex.co/") {
			t.Errorf("interface.%s = %q, want a bex.co page", url, v)
		}
	}
	if info, err := os.Stat(filepath.Join(plugin, "scripts", "validate-render-yaml.sh")); err != nil || info.Mode()&0o111 == 0 {
		t.Errorf("scripts/validate-render-yaml.sh is missing or not executable: %v", err)
	}

	var index map[string]any
	readJSON(t, filepath.Join(root, CodexMarketplace), &index)
	want := `{"interface":{"displayName":"bex"},"name":"bex-plugins","plugins":[{"category":"Developer Tools","name":"bex",` +
		`"policy":{"authentication":"ON_INSTALL","installation":"AVAILABLE"},"source":{"path":"./plugins/codex/bex","source":"local"}}]}`
	if got, _ := json.Marshal(index); string(got) != want {
		t.Errorf("Codex marketplace = %s\nwant %s", got, want)
	}
	before, after := versions(t, CodexDir+"/.codex-plugin/plugin.json")
	if !strings.HasPrefix(before, "1.0.0+") || after == before {
		t.Errorf("version %q → %q after a skill changed; want 1.0.0+<digest>, changing with the contents", before, after)
	}
}

// frontmatter returns the keys of a markdown file's YAML frontmatter.
func frontmatter(t *testing.T, file string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	body, ok := strings.CutPrefix(string(data), "---\n")
	block, _, closed := strings.Cut(body, "\n---\n")
	if !ok || !closed {
		t.Errorf("%s has no frontmatter", file)
		return nil
	}
	keys := map[string]string{}
	for _, line := range strings.Split(block, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && !strings.HasPrefix(line, " ") {
			keys[k] = strings.TrimSpace(v)
		}
	}
	return keys
}

// The Cursor plugin is Render's render-cursor-plugin plugins/render/ with
// bex's names: skills, rules, the agent, the two commands, the render.yaml
// hook, and the MCP server with Render's client id `cursor`. Every
// component keeps the frontmatter Cursor's submission checklist asks for,
// and every manifest path exists, as Cursor's template validator checks.
func TestCursorPluginContents(t *testing.T) {
	root := generate(t, "../pack")
	plugin := filepath.Join(root, CursorDir)
	if n := skillCount(t, plugin); n != 21 {
		t.Errorf("plugin has %d skills, want the pack's 21", n)
	}
	server := mcpServer(t, plugin)
	if auth, _ := server["auth"].(map[string]any); len(server) != 2 || len(auth) != 1 || auth["CLIENT_ID"] != "cursor" {
		t.Errorf("server bex = %v, want url and exactly auth {CLIENT_ID: cursor}, as Render's plugin", server)
	}
	var manifest cursorManifest
	readJSON(t, filepath.Join(plugin, ".cursor-plugin", "plugin.json"), &manifest)
	for field, rel := range map[string]string{
		"logo": manifest.Logo, "skills": manifest.Skills, "rules": manifest.Rules, "agents": manifest.Agents,
		"commands": manifest.Commands, "hooks": manifest.Hooks, "mcpServers": manifest.MCPServers,
	} {
		if _, err := os.Stat(filepath.Join(plugin, rel)); rel == "" || err != nil {
			t.Errorf("manifest %s = %q: %v", field, rel, err)
		}
	}
	required := map[string][]string{"rules": {"description"}, "agents": {"name", "description"}, "commands": {"name", "description"}}
	for dir, keys := range required {
		files, _ := filepath.Glob(filepath.Join(plugin, dir, "*.md*"))
		if len(files) == 0 {
			t.Errorf("no %s", dir)
		}
		for _, file := range files {
			fm := frontmatter(t, file)
			for _, key := range keys {
				if fm[key] == "" {
					t.Errorf("%s: frontmatter has no %s", file, key)
				}
			}
		}
	}
	if rules, _ := filepath.Glob(filepath.Join(plugin, "rules", "*.mdc")); len(rules) != 2 {
		t.Errorf("rules = %v, want Render's two: the platform rule and the render.yaml checklist", rules)
	}
	var hooks struct {
		Version int `json:"version"`
		Hooks   map[string][]struct {
			Command string `json:"command"`
			Matcher string `json:"matcher"`
		} `json:"hooks"`
	}
	readJSON(t, filepath.Join(plugin, "hooks", "hooks.json"), &hooks)
	if post := hooks.Hooks["postToolUse"]; hooks.Version != 1 || len(hooks.Hooks) != 1 || len(post) != 1 ||
		post[0].Matcher != "Write" || post[0].Command != "./scripts/validate-render-yaml-hook.sh" {
		t.Errorf("hooks.json = %+v, want version 1 and one postToolUse hook on Write running the script", hooks)
	}

	var index cursorMarketplace
	readJSON(t, filepath.Join(root, CursorMarketplace), &index)
	if index.Name != "bex-plugins" || index.Owner.Name != "bex" || len(index.Plugins) != 1 || index.Plugins[0].Name != manifest.Name ||
		index.Plugins[0].Source != CursorDir || index.Metadata.Version != manifest.Version {
		t.Errorf("Cursor marketplace = %+v, want bex-plugins listing bex at %s with the plugin's version", index, CursorDir)
	}
	before, after := versions(t, CursorDir+"/.cursor-plugin/plugin.json")
	if !strings.HasPrefix(before, "1.0.0+") || after == before {
		t.Errorf("version %q → %q after a skill changed; want 1.0.0+<digest>, changing with the contents", before, after)
	}
}

// Pi installs a git source whole and reads only its root package.json, so
// the root manifest points Pi at PiDir's extension and skills and installs
// its runtime dependencies, copied from PiDir/package.json; the skills and
// LICENSE are generated beside Pi's own sources, which stay untouched.
func TestPiPackage(t *testing.T) {
	root := generate(t, "../pack")
	if n := skillCount(t, filepath.Join(root, PiDir)); n != 21 {
		t.Errorf("Pi package has %d skills, want the pack's 21", n)
	}
	var pkg, rootPkg map[string]any
	readJSON(t, filepath.Join(repoRoot, PiDir, "package.json"), &pkg)
	readJSON(t, filepath.Join(root, PiPackage), &rootPkg)
	pi, _ := json.Marshal(rootPkg["pi"])
	if string(pi) != `{"extensions":["./plugins/pi/bex/src/index.ts"],"skills":["./plugins/pi/bex/skills"]}` {
		t.Errorf("root pi = %s, want PiDir's extension and skills", pi)
	}
	for _, key := range []string{"name", "version", "license", "keywords", "dependencies", "peerDependencies"} {
		a, _ := json.Marshal(pkg[key])
		b, _ := json.Marshal(rootPkg[key])
		if !bytes.Equal(a, b) || string(a) == "null" {
			t.Errorf("root %s = %s, want Pi's %s", key, b, a)
		}
	}
	for _, key := range []string{"type", "scripts", "devDependencies", "engines"} {
		if _, ok := rootPkg[key]; ok {
			t.Errorf("root package.json sets %s; it would apply to the whole repository", key)
		}
	}
	if rootPkg["private"] != true {
		t.Error("root package.json is not private")
	}
	license, err := os.ReadFile(filepath.Join(root, PiDir, "LICENSE"))
	if err != nil || !bytes.Contains(license, []byte("https://github.com/render-oss/render-pi-plugin at commit 570cdd6")) ||
		!bytes.Contains(license, []byte("MIT License")) {
		t.Errorf("Pi LICENSE = %q (%v), want Render's attribution and the MIT license", license, err)
	}
	// A skill the pack drops leaves Pi's copy too.
	stale := filepath.Join(root, PiDir, "skills", "bex-gone", "SKILL.md")
	if err := writeFile(stale, []byte("gone")); err != nil {
		t.Fatal(err)
	}
	if err := GeneratePlugins("../pack", root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("a skill the pack does not have survived regeneration: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, PiDir, "package.json")); err != nil {
		t.Errorf("regeneration removed Pi's own package.json: %v", err)
	}
}

// OpenCode's installer copies the skills from assets/opencode/skills into
// OpenCode's config directory, so the pack's 21 skills are generated there,
// with Render's attribution in LICENSE; regeneration replaces them and
// leaves the installer, plugin and tests alone (w4/789).
func TestOpenCodePlugin(t *testing.T) {
	root := generate(t, "../pack")
	own := filepath.Join(root, OpenCodeDir, "install.sh")
	if err := writeFile(own, []byte("#!/usr/bin/env bash\n")); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(root, OpenCodeDir, "assets", "opencode", "skills", "bex-gone", "SKILL.md")
	if err := writeFile(stale, []byte("gone")); err != nil {
		t.Fatal(err)
	}
	if err := GeneratePlugins("../pack", root); err != nil {
		t.Fatal(err)
	}
	if n := skillCount(t, filepath.Join(root, OpenCodeDir, "assets", "opencode")); n != 21 {
		t.Errorf("OpenCode plugin has %d skills, want the pack's 21", n)
	}
	if n := skillCount(t, filepath.Join(root, OpenCodeDir)); n != 0 {
		t.Errorf("OpenCode plugin has %d skills outside assets/opencode, which the installer never copies", n)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("a skill the pack does not have survived regeneration: %v", err)
	}
	if _, err := os.Stat(own); err != nil {
		t.Errorf("regeneration removed OpenCode's own install.sh: %v", err)
	}
	license, err := os.ReadFile(filepath.Join(root, OpenCodeDir, "LICENSE"))
	if err != nil || !bytes.Contains(license, []byte("https://github.com/render-oss/render-opencode-plugin at commit 99c82d0")) ||
		!bytes.Contains(license, []byte("MIT License")) {
		t.Errorf("OpenCode LICENSE = %q (%v), want Render's attribution and the MIT license", license, err)
	}
}

// Every skill OpenCode's commands and agent name is one the installer copies
// beside them, and each command runs in the agent the installer installs.
func TestOpenCodeSkillReferencesResolve(t *testing.T) {
	assets := filepath.Join(repoRoot, OpenCodeDir, "assets", "opencode")
	named := regexp.MustCompile("`(bex-[a-z-]+)`")
	files, err := filepath.Glob(filepath.Join(assets, "*", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range named.FindAllSubmatch(data, -1) {
			found++
			if _, err := os.Stat(filepath.Join(assets, "skills", string(m[1]), "SKILL.md")); err != nil {
				t.Errorf("%s names skill %s, which the plugin does not carry", file, m[1])
			}
		}
		if filepath.Base(filepath.Dir(file)) == "commands" && !bytes.Contains(data, []byte("\nagent: bex\n")) {
			t.Errorf("%s does not run in the bex agent", file)
		}
	}
	if _, err := os.Stat(filepath.Join(assets, "agents", "bex.md")); err != nil {
		t.Errorf("the bex agent the commands run in: %v", err)
	}
	if found < 2 {
		t.Errorf("OpenCode's commands name %d skills, want /deploy-to-bex and /check-bex-status naming theirs", found)
	}
}

// Every plugin's MCP server and hook script names bex only: a Render URL or
// command left in a template would send users to Render. OpenCode's sources
// are its own, so they are read from the repository.
func TestPluginsPointAtBexOnly(t *testing.T) {
	root := generate(t, "../pack")
	dirs := []string{filepath.Join(root, ClaudeCodeDir), filepath.Join(root, CodexDir), filepath.Join(root, CursorDir), filepath.Join(repoRoot, OpenCodeDir)}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() && d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			if err != nil || d.IsDir() || strings.Contains(file, string(filepath.Separator)+"skills"+string(filepath.Separator)) ||
				filepath.Base(file) == "LICENSE" || filepath.Base(file) == "package-lock.json" {
				return err
			}
			data, err := os.ReadFile(file)
			for _, render := range []string{"mcp.render.com", "dashboard.render.com", "render blueprints", "RENDER_API_KEY"} {
				if bytes.Contains(data, []byte(render)) {
					t.Errorf("%s names %q", file, render)
				}
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// Every skill a command, the agent or a rule tells the client to follow is one
// the same plugin carries. In Claude Code 2.1.322, /deploy-to-bex loaded
// bex:bex-deploy this way (w4/m631 t005), so a skill renamed in the pack would
// leave the command naming nothing.
func TestPluginSkillReferencesResolve(t *testing.T) {
	named := regexp.MustCompile(`\*\*(bex-[a-z-]+)\*\*`)
	root := generate(t, "../pack")
	for _, dir := range []string{ClaudeCodeDir, CursorDir} {
		plugin := filepath.Join(root, dir)
		found := 0
		for _, sub := range []string{"commands", "agents", "rules"} {
			files, err := filepath.Glob(filepath.Join(plugin, sub, "*"))
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range files {
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				for _, m := range named.FindAllSubmatch(data, -1) {
					found++
					if _, err := os.Stat(filepath.Join(plugin, "skills", string(m[1]), "SKILL.md")); err != nil {
						t.Errorf("%s/%s/%s names skill %s, which the plugin does not carry", dir, sub, filepath.Base(file), m[1])
					}
				}
			}
		}
		if found == 0 {
			t.Errorf("%s: no command, agent or rule names a skill, want /deploy-to-bex naming bex-deploy at least", dir)
		}
	}
}

// Each plugin's hook command runs an executable script inside the plugin:
// Claude Code runs "${CLAUDE_PLUGIN_ROOT}"/scripts/…, Cursor runs ./scripts/…
// from the plugin's root. A missing or non-executable script makes the hook
// fail after every edit instead of suggesting validation, which Claude Code
// 2.1.322 showed working in w4/m631 t005. The repository's copies are
// checked too, since git keeps the executable bit apart from the contents.
func TestPluginHookCommandsResolve(t *testing.T) {
	root := generate(t, "../pack")
	for dir, prefix := range map[string]string{ClaudeCodeDir: `"${CLAUDE_PLUGIN_ROOT}"/`, CursorDir: "./"} {
		var config any
		readJSON(t, filepath.Join(root, dir, "hooks", "hooks.json"), &config)
		commands := hookCommands(config)
		if len(commands) == 0 {
			t.Errorf("%s/hooks/hooks.json runs no command", dir)
		}
		for _, command := range commands {
			script, ok := strings.CutPrefix(command, prefix)
			if !ok {
				t.Errorf("%s hook command %q does not start at the plugin root (%s)", dir, command, prefix)
				continue
			}
			for _, base := range []string{root, repoRoot} {
				info, err := os.Stat(filepath.Join(base, dir, filepath.FromSlash(script)))
				if err != nil {
					t.Errorf("%s hook command %q: %v", dir, command, err)
				} else if info.Mode().Perm()&0o111 == 0 {
					t.Errorf("%s hook script %s in %s is not executable (%v)", dir, script, base, info.Mode())
				}
			}
		}
	}
}

// hookCommands returns every "command" string in a decoded hooks.json.
func hookCommands(v any) []string {
	var commands []string
	switch v := v.(type) {
	case map[string]any:
		for key, value := range v {
			if s, ok := value.(string); ok && key == "command" {
				commands = append(commands, s)
			} else {
				commands = append(commands, hookCommands(value)...)
			}
		}
	case []any:
		for _, value := range v {
			commands = append(commands, hookCommands(value)...)
		}
	}
	return commands
}

// A hookCase is a payload naming a Blueprint, the path the suggestion names
// and that path quoted for the shell.
type hookCase struct{ payload, path, quoted string }

// A hook is one plugin's render.yaml hook script, how to read the suggestion
// it prints, and the payload shapes only its client sends.
type hook struct {
	script string
	// context returns the suggestion a hook's output carries, and false
	// when the output is not the client's shape.
	context func(stdout string) (string, bool)
	own     []hookCase
}

var hooks = map[string]hook{
	"claude-code": {"plugin/scripts/validate-render-yaml-hook.sh", func(stdout string) (string, bool) {
		var out struct {
			HookSpecificOutput struct {
				HookEventName     string `json:"hookEventName"`
				AdditionalContext string `json:"additionalContext"`
			} `json:"hookSpecificOutput"`
		}
		err := json.Unmarshal([]byte(stdout), &out)
		return out.HookSpecificOutput.AdditionalContext, err == nil && out.HookSpecificOutput.HookEventName == "PostToolUse"
	}, []hookCase{
		{`{"tool_input":{"filePath":"C:\\repo\\render.yaml"}}`, `C:\repo\render.yaml`, `'C:\repo\render.yaml'`},
	}},
	// Cursor's postToolUse output: additional_context reaches the agent.
	"cursor": {"cursor/scripts/validate-render-yaml-hook.sh", func(stdout string) (string, bool) {
		var out map[string]string
		err := json.Unmarshal([]byte(stdout), &out)
		return out["additional_context"], err == nil && len(out) == 1
	}, []hookCase{
		// Cursor's afterFileEdit payload names the file at the top.
		{`{"hook_event_name":"afterFileEdit","file_path":"/repo/render.yaml","edits":[]}`, "/repo/render.yaml", "'/repo/render.yaml'"},
	}},
}

// runHook runs a render.yaml hook with only the commands in bin on PATH.
func runHook(t *testing.T, script, bin, payload string) (stdout, stderr string) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	script, err = filepath.Abs(script)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash, script)
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"PATH=" + bin}
	cmd.Stdin = strings.NewReader(payload)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("hook exited %v (stderr %q); it must always exit 0", err, errOut.String())
	}
	if entries, _ := os.ReadDir(cmd.Dir); len(entries) != 0 {
		t.Errorf("hook created %v in its working directory", entries)
	}
	return out.String(), errOut.String()
}

// jqOnly is a PATH whose one real tool is a jq that logs each run to log.
// bex and render are stubs that log their arguments there too and succeed, so
// a hook that ran either is caught even when it silences the command.
func jqOnly(t *testing.T) (bin, log string) {
	t.Helper()
	jq, err := exec.LookPath("jq")
	if err != nil {
		t.Skip("no jq")
	}
	bin = t.TempDir()
	log = filepath.Join(t.TempDir(), "runs")
	shims := map[string]string{
		"jq":     "#!/bin/sh\necho jq >> '" + log + "'\nexec '" + jq + "' \"$@\"\n",
		"bex":    "#!/bin/sh\necho bex \"$@\" >> '" + log + "'\n",
		"render": "#!/bin/sh\necho render \"$@\" >> '" + log + "'\n",
	}
	for name, shim := range shims {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(shim), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin, log
}

// Each hook only suggests `bex blueprints validate` for a Blueprint, as
// Render's Claude Code hook suggests `render blueprints validate` (w4/m631
// t002, w4/m745 t002). It runs jq once per edit and nothing else: neither bex
// nor render, and no other command, which would fail on this PATH.
func TestRenderYAMLHookSuggestsValidation(t *testing.T) {
	shared := []hookCase{
		// Claude Code's PostToolUse, and Cursor's postToolUse on Write.
		{`{"tool_name":"Edit","tool_input":{"file_path":"/repo/render.yaml"}}`, "/repo/render.yaml", "'/repo/render.yaml'"},
		{`{"tool_name":"Write","tool_input":{"file_path":"/repo/svc/render.yml","content":"services: []"}}`, "/repo/svc/render.yml", "'/repo/svc/render.yml'"},
		{`{"tool_name":"MultiEdit","tool_input":{"file_path":"bex.yml"}}`, "bex.yml", "'bex.yml'"},
		// Odd characters stay data: the suggestion quotes the path for the
		// shell, and the hook itself never evaluates it.
		{`{"tool_input":{"file_path":"/a b/$(touch pwned)/it's \"x\"\n/render.yaml"}}`,
			"/a b/$(touch pwned)/it's \"x\"\n/render.yaml", `'/a b/$(touch pwned)/it'\''s "x"` + "\n" + `/render.yaml'`},
	}
	for name, h := range hooks {
		t.Run(name, func(t *testing.T) {
			cases := append(slices.Clone(shared), h.own...)
			bin, log := jqOnly(t)
			for _, tc := range cases {
				stdout, stderr := runHook(t, h.script, bin, tc.payload)
				ctx, ok := h.context(stdout)
				if !ok {
					t.Errorf("%s: output %q is not the client's hook output (stderr %q)", tc.payload, stdout, stderr)
					continue
				}
				if !strings.HasPrefix(ctx, "[bex plugin] "+tc.path+" changed.") ||
					!strings.Contains(ctx, "`bex blueprints validate "+tc.quoted+"`") ||
					!strings.Contains(ctx, "https://bex.co/docs/cli#install-bex") {
					t.Errorf("%s: context %q", tc.payload, ctx)
				}
				if stderr != "" {
					t.Errorf("%s: stderr %q", tc.payload, stderr)
				}
			}
			runs, err := os.ReadFile(log)
			if err != nil || string(runs) != strings.Repeat("jq\n", len(cases)) {
				t.Errorf("the hook ran %q, want jq once per edit and nothing else: %v", runs, err)
			}
		})
	}
}

func TestRenderYAMLHookIgnoresOtherInput(t *testing.T) {
	for name, h := range hooks {
		t.Run(name, func(t *testing.T) {
			bin, log := jqOnly(t)
			payloads := []string{
				`{"tool_input":{"file_path":"/repo/main.go"}}`,
				`{"tool_input":{"file_path":"/repo/render.yaml.bak"}}`,
				`{"tool_input":{"file_path":"/repo/myrender.yaml"}}`,
				`{"tool_input":{"file_path":"/repo/render.yaml/notes.md"}}`,
				`{"tool_input":{"file_path":"/repo/Render.yaml"}}`,
				// bex.yaml is no Blueprint name; deploy/gitops/base/bex.yaml is a
				// platform manifest (ADR049 D1).
				`{"tool_input":{"file_path":"/repo/deploy/gitops/base/bex.yaml"}}`,
				`{"file_path":"/repo/deploy/gitops/base/bex.yaml"}`,
				`{"tool_input":{"file_path":42}}`,
				`{"tool_input":"render.yaml"}`,
				`{"tool_name":"Edit"}`,
				`[{"tool_input":{"file_path":"render.yaml"}}]`,
				`not json`,
				``,
			}
			for _, payload := range payloads {
				if stdout, stderr := runHook(t, h.script, bin, payload); stdout != "" || stderr != "" {
					t.Errorf("%q: stdout %q, stderr %q; want nothing", payload, stdout, stderr)
				}
			}
			if runs, err := os.ReadFile(log); err != nil || string(runs) != strings.Repeat("jq\n", len(payloads)) {
				t.Errorf("the hook ran %q, want jq once per payload and nothing else: %v", runs, err)
			}
		})
	}
}

// Without jq a hook stays silent and never blocks the edit.
func TestRenderYAMLHookWithoutJQ(t *testing.T) {
	for name, h := range hooks {
		stdout, stderr := runHook(t, h.script, t.TempDir(), `{"tool_input":{"file_path":"/repo/render.yaml"}}`)
		if stdout != "" || stderr != "" {
			t.Errorf("%s: stdout %q, stderr %q; want nothing", name, stdout, stderr)
		}
	}
}

// Codex's validation helper runs `bex blueprints validate` with the caller's
// arguments, or says how to install bex when it is missing, and never fails.
func TestCodexValidateHelper(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	run := func(bin string, args ...string) string {
		t.Helper()
		cmd := exec.Command(bash, append([]string{"codex/scripts/validate-render-yaml.sh"}, args...)...)
		cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("helper exited %v: %s", err, out)
		}
		return string(out)
	}
	if out := run(t.TempDir()); !strings.Contains(out, "bex CLI not found") || !strings.Contains(out, "https://bex.co/docs/cli#install-bex") {
		t.Errorf("without bex: %q", out)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "bex"), []byte("#!/bin/sh\necho \"bex $*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out := run(bin, "svc/render.yaml"); out != "bex blueprints validate svc/render.yaml\n" {
		t.Errorf("with bex: %q, want bex blueprints validate svc/render.yaml", out)
	}
	if out := run(bin); out != "bex blueprints validate\n" {
		t.Errorf("with bex and no argument: %q", out)
	}
}
