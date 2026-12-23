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
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// bex's agent plugins are what Render's are for Render, one per client:
// Claude Code's (w4/m631), Codex's, Cursor's and Pi's (w4/m745), and
// OpenCode's (w4/789). Each carries the pack's skills, copied file for file,
// and the bex MCP server, signed in with the client's Render client id
// (w4/m743) or, for OpenCode, with an API key as Render's is; the rest is
// bex's adaptation of that client's MIT-licensed Render plugin, kept under
// plugin/ (Claude Code), codex/, cursor/ and assets/. Pi's package and
// OpenCode's installer are TypeScript and JavaScript that their own tests
// check, so only their skills and LICENSE, and the repository's root
// package.json for Pi, are generated.
const (
	// ClaudeCodeDir and its siblings are the plugins, relative to the
	// repository root. Subdirectories, never the root: the root's .mcp.json
	// and .claude/skills are the maintainers' own.
	ClaudeCodeDir = "plugins/claude-code/bex"
	CodexDir      = "plugins/codex/bex"
	CursorDir     = "plugins/cursor/bex"
	PiDir         = "plugins/pi/bex"
	OpenCodeDir   = "plugins/opencode/bex"
	// ClaudeCodeMarketplace and its siblings list the plugins where each
	// client looks for a repository's marketplace. Codex reads
	// .agents/plugins/ before .claude-plugin/ and .cursor-plugin/, so it
	// offers its own plugin.
	ClaudeCodeMarketplace = ".claude-plugin/marketplace.json"
	CodexMarketplace      = ".agents/plugins/marketplace.json"
	CursorMarketplace     = ".cursor-plugin/marketplace.json"
	// PiPackage is the repository's root package.json: Pi installs a git
	// source whole and reads only its root manifest, so this one points into
	// PiDir.
	PiPackage = "package.json"
	// MCPURL is the bex MCP server every plugin configures.
	MCPURL = "https://api.bex.co/mcp"
)

//go:embed all:plugin all:codex all:cursor assets
var pluginFiles embed.FS

// A target is one client's plugin.
type target struct {
	client  string // the client, as the plugin's LICENSE names it
	dir     string
	render  string // the render-oss repository the plugin adapts, at its commit
	adapted string // the parts adapted from it
	// files are the embedded trees copied into the plugin: from (a directory
	// of pluginFiles) → to (a directory of the plugin).
	files    [][2]string
	manifest string // the manifest, relative to dir
	// write returns the manifest and the index; nil for a plugin whose
	// sources are its own, beside which GeneratePlugins writes only its
	// skills and LICENSE.
	write func(t target, version string) (manifest any, index any)
	index string // the repository file that lists the plugin
	// skills is where the plugin keeps the pack's skills, relative to dir.
	skills string
	// rootManifest, for a plugin whose sources are its own, writes the
	// repository file that points its client at it (Pi's package.json).
	rootManifest func(root string) error
}

var targets = []target{{
	client:   "Claude Code plugin",
	dir:      ClaudeCodeDir,
	render:   "render-plugin-claude-code at commit 2df0bc0",
	adapted:  "agent, commands, hook and MCP configuration",
	files:    [][2]string{{"plugin", "."}},
	manifest: ".claude-plugin/plugin.json",
	index:    ClaudeCodeMarketplace,
	skills:   "skills",
	write: func(t target, version string) (any, any) {
		return claudeManifest{
			Name: "bex",
			Description: pluginDescription + ". Includes skills, an agent, slash commands, a render.yaml validation hook, " +
				"and the bex MCP server preconfigured over OAuth.",
			Version:          version,
			Author:           bexAuthor,
			Homepage:         homepage(t.dir),
			Repository:       repository,
			License:          "MIT",
			PrivacyPolicyURL: "https://bex.co/privacy",
			Keywords:         keywords,
		}, claudeMarketplace{
			Name:        marketplaceName,
			Description: "bex plugins for Claude Code",
			Owner:       bexAuthor,
			Plugins: []claudeMarketplaceItem{{
				Name:        "bex",
				Description: pluginDescription,
				Author:      bexAuthor,
				Source:      "./" + t.dir,
				Category:    "developer-tools",
			}},
		}
	},
}, {
	client:   "Codex plugin",
	dir:      CodexDir,
	render:   "render-codex-plugin at commit a490bc3",
	adapted:  "manifest, MCP configuration and validation script",
	files:    [][2]string{{"codex", "."}, {"assets", "assets"}},
	manifest: ".codex-plugin/plugin.json",
	index:    CodexMarketplace,
	skills:   "skills",
	write: func(t target, version string) (any, any) {
		return codexManifest{
			Name:        "bex",
			Version:     version,
			Description: "Skills for deploying, debugging, monitoring, and migrating apps on bex.",
			Author:      bexContact,
			Homepage:    homepage(t.dir),
			Repository:  repository,
			License:     "MIT",
			Keywords:    keywords,
			Skills:      "./skills/",
			MCPServers:  "./.mcp.json",
			Interface: codexInterface{
				DisplayName:      "bex",
				ShortDescription: "Deploy and manage bex apps",
				LongDescription: "Provides skills for deploying apps with Blueprints, debugging failed deploys, " +
					"monitoring service health and metrics, and migrating from Heroku, with the bex MCP server signed in over OAuth.",
				DeveloperName:     "bex",
				Category:          "Developer Tools",
				Capabilities:      []string{"Interactive", "Write"},
				WebsiteURL:        "https://bex.co/",
				SupportURL:        repository + "/issues",
				PrivacyPolicyURL:  "https://bex.co/privacy-policy",
				TermsOfServiceURL: "https://bex.co/terms-of-service",
				BrandColor:        "#000000",
				DefaultPrompt: []string{
					"How are my bex services doing?",
					"Help me validate my render.yaml for bex.",
					"Debug a failed bex deployment.",
				},
				ComposerIcon: "./" + logo,
				Logo:         "./" + logo,
			},
		}, codexMarketplace{
			Name:      marketplaceName,
			Interface: codexDisplay{DisplayName: "bex"},
			Plugins: []codexMarketplaceItem{{
				Name:     "bex",
				Source:   codexSource{Source: "local", Path: "./" + t.dir},
				Policy:   codexPolicy{Installation: "AVAILABLE", Authentication: "ON_INSTALL"},
				Category: "Developer Tools",
			}},
		}
	},
}, {
	client:  "Cursor plugin",
	dir:     CursorDir,
	render:  "render-cursor-plugin at commit a4cad87",
	adapted: "rules, agent, commands, hook and MCP configuration",
	// The agent and commands are the Claude Code plugin's: Cursor reads the
	// same format.
	files:    [][2]string{{"cursor", "."}, {"plugin/agents", "agents"}, {"plugin/commands", "commands"}, {"assets", "assets"}},
	manifest: ".cursor-plugin/plugin.json",
	index:    CursorMarketplace,
	skills:   "skills",
	write: func(t target, version string) (any, any) {
		return cursorManifest{
			Name:        "bex",
			DisplayName: "bex",
			Version:     version,
			Description: pluginDescription + ". Includes skills, rules, commands, an agent, MCP config, and hooks for the full bex workflow.",
			Author:      bexContact,
			License:     "MIT",
			Keywords:    []string{"bex", "render", "deploy", "cloud", "blueprint", "mcp", "monitoring", "debugging"},
			Logo:        logo,
			Skills:      "skills",
			Rules:       "rules",
			Agents:      "agents",
			Commands:    "commands",
			Hooks:       "hooks/hooks.json",
			MCPServers:  ".mcp.json",
		}, cursorMarketplace{
			Name:  marketplaceName,
			Owner: bexContact,
			Metadata: cursorMarketplaceMetadata{
				Description: "Cursor plugins for deploying, debugging, and monitoring applications on bex",
				Version:     version,
			},
			Plugins: []cursorMarketplaceItem{{
				Name:        "bex",
				Source:      t.dir,
				Description: pluginDescription,
				Category:    "infrastructure",
			}},
		}
	},
}, {
	client:       "Pi package",
	dir:          PiDir,
	render:       "render-pi-plugin at commit 570cdd6",
	adapted:      "extension, MCP configuration and tests",
	skills:       "skills",
	rootManifest: writePiManifest,
}, {
	// OpenCode reads skills from its config directory, so the installer
	// copies them there from assets/opencode/, as Render's does.
	client:  "OpenCode plugin",
	dir:     OpenCodeDir,
	render:  "render-opencode-plugin at commit 99c82d0",
	adapted: "installer, plugin, agent, commands and tests",
	skills:  "assets/opencode/skills",
}}

const (
	marketplaceName   = "bex-plugins"
	pluginDescription = "Deploy, debug, and monitor applications on bex"
	repository        = "https://github.com/bex-co/bex"
	logo              = "assets/logo.svg"
)

var (
	bexAuthor  = author{Name: "bex", URL: "https://bex.co"}
	bexContact = author{Name: "bex", Email: "hello@bex.co", URL: "https://bex.co"}
	keywords   = []string{"bex", "render", "deploy", "cloud", "blueprint", "monitoring", "debugging"}
)

func homepage(dir string) string { return repository + "/tree/main/" + dir }

type author struct {
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	URL   string `json:"url"`
}

// claudeManifest is the Claude Code plugin's .claude-plugin/plugin.json.
type claudeManifest struct {
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	Version          string   `json:"version"`
	Author           author   `json:"author"`
	Homepage         string   `json:"homepage"`
	Repository       string   `json:"repository"`
	License          string   `json:"license"`
	PrivacyPolicyURL string   `json:"privacyPolicyUrl"`
	Keywords         []string `json:"keywords"`
}

type claudeMarketplace struct {
	Name        string                  `json:"name"`
	Description string                  `json:"description"`
	Owner       author                  `json:"owner"`
	Plugins     []claudeMarketplaceItem `json:"plugins"`
}

type claudeMarketplaceItem struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Author      author `json:"author"`
	Source      string `json:"source"`
	Category    string `json:"category"`
}

// codexManifest is the Codex plugin's .codex-plugin/plugin.json, with
// Render's fields less its ChatGPT app (`apps`): bex registers none.
type codexManifest struct {
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	Description string         `json:"description"`
	Author      author         `json:"author"`
	Homepage    string         `json:"homepage"`
	Repository  string         `json:"repository"`
	License     string         `json:"license"`
	Keywords    []string       `json:"keywords"`
	Skills      string         `json:"skills"`
	MCPServers  string         `json:"mcpServers"`
	Interface   codexInterface `json:"interface"`
}

type codexInterface struct {
	DisplayName       string   `json:"displayName"`
	ShortDescription  string   `json:"shortDescription"`
	LongDescription   string   `json:"longDescription"`
	DeveloperName     string   `json:"developerName"`
	Category          string   `json:"category"`
	Capabilities      []string `json:"capabilities"`
	WebsiteURL        string   `json:"websiteURL"`
	SupportURL        string   `json:"supportURL"`
	PrivacyPolicyURL  string   `json:"privacyPolicyURL"`
	TermsOfServiceURL string   `json:"termsOfServiceURL"`
	BrandColor        string   `json:"brandColor"`
	DefaultPrompt     []string `json:"defaultPrompt"`
	ComposerIcon      string   `json:"composerIcon"`
	Logo              string   `json:"logo"`
}

type codexMarketplace struct {
	Name      string                 `json:"name"`
	Interface codexDisplay           `json:"interface"`
	Plugins   []codexMarketplaceItem `json:"plugins"`
}

type codexDisplay struct {
	DisplayName string `json:"displayName"`
}

type codexMarketplaceItem struct {
	Name     string      `json:"name"`
	Source   codexSource `json:"source"`
	Policy   codexPolicy `json:"policy"`
	Category string      `json:"category"`
}

type codexSource struct {
	Source string `json:"source"`
	Path   string `json:"path"`
}

type codexPolicy struct {
	Installation   string `json:"installation"`
	Authentication string `json:"authentication"`
}

// cursorManifest is the Cursor plugin's .cursor-plugin/plugin.json.
type cursorManifest struct {
	Name        string   `json:"name"`
	DisplayName string   `json:"displayName"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Author      author   `json:"author"`
	License     string   `json:"license"`
	Keywords    []string `json:"keywords"`
	Logo        string   `json:"logo"`
	Skills      string   `json:"skills"`
	Rules       string   `json:"rules"`
	Agents      string   `json:"agents"`
	Commands    string   `json:"commands"`
	Hooks       string   `json:"hooks"`
	MCPServers  string   `json:"mcpServers"`
}

type cursorMarketplace struct {
	Name     string                    `json:"name"`
	Owner    author                    `json:"owner"`
	Metadata cursorMarketplaceMetadata `json:"metadata"`
	Plugins  []cursorMarketplaceItem   `json:"plugins"`
}

type cursorMarketplaceMetadata struct {
	Description string `json:"description"`
	Version     string `json:"version"`
}

type cursorMarketplaceItem struct {
	Name        string `json:"name"`
	Source      string `json:"source"`
	Description string `json:"description"`
	Category    string `json:"category"`
}

// piPackage holds the fields of Pi's package.json that the root manifest and
// a package of its own (GeneratePiPackage) copy. Its pi paths are relative to
// PiDir, the root's to the repository root. The root manifest leaves out
// where the package lives and what would apply to the whole repository
// (type, engines).
type piPackage struct {
	Name             string            `json:"name"`
	Version          string            `json:"version"`
	Private          bool              `json:"private,omitempty"`
	Description      string            `json:"description"`
	Keywords         []string          `json:"keywords"`
	License          string            `json:"license"`
	Repository       *piRepository     `json:"repository,omitempty"`
	Homepage         string            `json:"homepage,omitempty"`
	Type             string            `json:"type,omitempty"`
	Engines          map[string]string `json:"engines,omitempty"`
	Pi               piResources       `json:"pi"`
	Dependencies     map[string]string `json:"dependencies"`
	PeerDependencies map[string]string `json:"peerDependencies"`
}

type piRepository struct {
	Type      string `json:"type"`
	URL       string `json:"url"`
	Directory string `json:"directory,omitempty"`
}

type piResources struct {
	Extensions []string `json:"extensions"`
	Skills     []string `json:"skills"`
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

// GeneratePlugins writes every client's plugin and the files that list them
// under the repository root, from the pack at pack (the directory Generate
// writes). It replaces each generated plugin whole, and Pi's and OpenCode's
// skills; Pi's root manifest follows PiDir/package.json, which it reads.
func GeneratePlugins(pack, root string) error {
	license, err := os.ReadFile(filepath.Join(pack, "LICENSE"))
	if err != nil {
		return err
	}
	for _, t := range targets {
		skills, err := readFiles(os.DirFS(pack), "skills", t.skills)
		if err != nil {
			return err
		}
		files := map[string][]byte{}
		for _, tree := range t.files {
			own, err := readFiles(pluginFiles, tree[0], tree[1])
			if err != nil {
				return err
			}
			for name, data := range own {
				files[name] = data
			}
		}
		for name, data := range skills {
			files[name] = data
		}
		files["LICENSE"] = append([]byte("bex's "+t.client+". Its "+t.adapted+" are adapted from https://github.com/render-oss/"+t.render+
			" (MIT License, Copyright (c) 2026 Render, the license reproduced below). Its skills are bex's skills pack:\n\n"), license...)
		if t.write == nil {
			if err := writeOwn(root, t, files); err != nil {
				return err
			}
			continue
		}
		manifest, index := t.write(t, "1.0.0+"+digest(files))
		if files[t.manifest], err = marshal(manifest); err != nil {
			return err
		}
		if err := writeTree(filepath.Join(root, filepath.FromSlash(t.dir)), files); err != nil {
			return err
		}
		data, err := marshal(index)
		if err != nil {
			return err
		}
		if err := writeFile(filepath.Join(root, filepath.FromSlash(t.index)), data); err != nil {
			return err
		}
	}
	return nil
}

// writeOwn writes a plugin's skills and LICENSE beside its own sources,
// replacing the skills it had, and its root manifest if it has one.
func writeOwn(root string, t target, files map[string][]byte) error {
	dir := filepath.Join(root, filepath.FromSlash(t.dir))
	if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(t.skills))); err != nil {
		return err
	}
	for name, data := range files {
		if err := writeFile(filepath.Join(dir, filepath.FromSlash(name)), data); err != nil {
			return err
		}
	}
	if t.rootManifest == nil {
		return nil
	}
	return t.rootManifest(root)
}

// writePiManifest writes the root manifest that points pi install at PiDir.
func writePiManifest(root string) error {
	dir := filepath.Join(root, filepath.FromSlash(PiDir))
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return err
	}
	var pkg piPackage
	if err := json.Unmarshal(data, &pkg); err != nil {
		return err
	}
	pkg.Private = true
	pkg.Repository, pkg.Homepage, pkg.Type, pkg.Engines = nil, "", "", nil
	pkg.Description = "bex for the Pi coding agent, for installs from " + repository + ": it loads " + PiDir +
		". Install it from " + piSourceURL + ", which holds only the package."
	for _, list := range []*[]string{&pkg.Pi.Extensions, &pkg.Pi.Skills} {
		for i, p := range *list {
			(*list)[i] = "./" + path.Join(PiDir, p)
		}
	}
	if data, err = marshal(pkg); err != nil {
		return err
	}
	return writeFile(filepath.Join(root, PiPackage), data)
}

// readFiles reads every file under dir of fsys, keyed by its path with dir
// replaced by to.
func readFiles(fsys fs.FS, dir, to string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		rel := p // dir "." prefixes nothing, not the dot of .mcp.json
		if dir != "." {
			rel, _ = strings.CutPrefix(p, dir)
		}
		files[path.Join(to, rel)] = data
		return err
	})
	return files, err
}

// digest is a short hash of the plugin's files, names and contents. A
// manifest's version carries it, so a change to any file reaches users on
// their next update with no bump to remember, and an unchanged plugin never
// re-downloads.
func digest(files map[string][]byte) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, name := range names {
		h.Write([]byte(name + "\x00"))
		h.Write(files[name])
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// marshal writes JSON as npm and the clients' own tools do, with `>` and `&`
// left as they are: Pi's engines range reads `>=22.19.0`, not `\u003e=22.19.0`.
func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(v)
	return buf.Bytes(), err
}

// writeTree replaces dir with files.
func writeTree(dir string, files map[string][]byte) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	for name, data := range files {
		if err := writeFile(filepath.Join(dir, filepath.FromSlash(name)), data); err != nil {
			return err
		}
	}
	return nil
}

// writeFile writes one plugin file; scripts are executable, as the clients
// run hooks by path.
func writeFile(target string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if strings.HasSuffix(target, ".sh") {
		mode = 0o755
	}
	return os.WriteFile(target, data, mode)
}
