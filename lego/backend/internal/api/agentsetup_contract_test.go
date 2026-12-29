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

package api

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsetup"
)

// The agent setup documents (w4/m632, internal/agentsetup) tell an agent which
// plugin to install, which commands to run, which skills and MCP tools exist
// and which OAuth client ID to sign in with. TestAgentSetupContractsNameWhatBexShips
// fails when any of that drifts from what bex ships; it reads each fact from
// its source of truth rather than from a copy here.

// bexRepository is where every bex plugin and marketplace lives (w4/m631,
// w4/m745), apart from Pi's, Claude Code's and OpenCode's.
const bexRepository = "bex-co/bex"

// piRepository holds only bex's Pi package at its root, as Render's
// render-oss/render-pi-plugin does: .github/workflows/sync-plugins.yml fills
// it from plugins/pi/bex (w4/785).
const piRepository = "bex-co/bex-pi-plugin"

// claudeCodeRepository holds only bex's Claude Code plugin and the
// marketplace that lists it, as Render's render-oss/render-plugin-claude-code
// does: the same workflow fills it from plugins/claude-code/bex (w4/787).
const claudeCodeRepository = "bex-co/bex-plugin-claude-code"

// openCodeInstaller is the install.sh of the repository that holds only bex's
// OpenCode plugin, as Render's render-oss/render-opencode-plugin does: it needs
// curl or wget, where bex-co/bex's own needs git. The same workflow fills the
// repository from plugins/opencode/bex (w4/797).
const openCodeInstaller = "https://raw.githubusercontent.com/bex-co/bex-opencode-plugin/main/install.sh"

// skillsRepository holds only bex's skills, as Render's render-oss/skills
// does, where `npx skills add bex-co/bex` clones the whole monorepo. The same
// workflow fills it from lego/cli/internal/skills/pack (w4/802).
const skillsRepository = "bex-co/skills"

// renderContractFields is each Render setup contract's field list, in order,
// read from render.com/agents/<tool>.md on 2026-12-02. bex's contracts keep
// Render's field names so an agent that has read Render's procedure reads
// bex's.
var renderContractFields = map[string][]string{
	"claude":         {"Preferred setup method", "Preferred setup command", "MCP provided by", "Config file", "Manual OAuth command", "API key fallback command", "OAuth client ID", "API key environment variable", "Skills supported", "Skills command", "Skills fallback command", "Skills directory", "Auth", "Restart required", "Verify", "Fallback reference"},
	"cursor":         {"Preferred setup method", "Preferred setup command", "MCP provided by", "Config file", "Manual OAuth command", "API key fallback config", "OAuth client ID", "API key environment variable", "Skills supported", "Skills command", "Skills fallback command", "Skills directory", "Auth", "Restart required", "Verify", "Fallback reference"},
	"codex":          {"Preferred setup method", "Preferred setup command", "MCP provided by", "Config file", "Manual OAuth command", "API key fallback command", "OAuth client ID", "API key environment variable", "Skills supported", "Skills command", "Skills fallback command", "Skills directory", "Auth", "Restart required", "Verify", "Fallback reference"},
	"opencode":       {"Preferred setup method", "Preferred setup command", "MCP provided by", "Config file", "API key fallback command", "API key fallback config", "API key environment variable", "Skills supported", "Skills command", "Skills fallback command", "Skills directory", "Auth", "Restart required", "Verify", "Fallback reference"},
	"pi":             {"Preferred setup method", "Preferred setup command", "MCP provided by", "Config file", "Manual OAuth command", "API key fallback command", "API key environment variable", "Skills supported", "Skills command", "Skills fallback command", "Skills directory", "Auth", "Restart required", "Verify", "Fallback reference"},
	"claude-desktop": {"Preferred setup method", "Preferred setup command", "MCP provided by", "Config file", "Manual OAuth command", "API key fallback command", "OAuth client ID", "API key environment variable", "Skills supported", "Auth", "Restart required", "Verify", "Fallback reference"},
	"codex-desktop":  {"Preferred setup method", "Preferred setup command", "MCP provided by", "Config file", "Manual OAuth command", "API key fallback command", "OAuth client ID", "API key environment variable", "Skills supported", "Skills command", "Skills fallback command", "Skills directory", "Auth", "Restart required", "Verify", "Fallback reference"},
}

// pluginMCPConfigs is the plugin whose .mcp.json carries the OAuth client ID
// each contract names (Claude Desktop's connector uses Claude Code's id and
// Codex Desktop shares Codex CLI's, as Render's pages say), and where in it.
var pluginMCPConfigs = map[string]struct{ file, clientIDKey, authKey string }{
	"claude":         {"../../../../plugins/claude-code/bex/.mcp.json", "clientId", "oauth"},
	"claude-desktop": {"../../../../plugins/claude-code/bex/.mcp.json", "clientId", "oauth"},
	"codex":          {"../../../../plugins/codex/bex/.mcp.json", "client_id", "oauth"},
	"codex-desktop":  {"../../../../plugins/codex/bex/.mcp.json", "client_id", "oauth"},
	"cursor":         {"../../../../plugins/cursor/bex/.mcp.json", "CLIENT_ID", "auth"},
}

type marketplace struct {
	name    string
	plugins map[string]string // plugin name → its source directory
}

// agentSetupFacts is what bex ships, each read from its source.
type agentSetupFacts struct {
	resource      string            // the RFC 9728 document's resource: the MCP URL
	tools         map[string]bool   // the MCP server's own tools/list
	skills        map[string]bool   // the skills pack (lego/cli/internal/skills/pack/skills)
	clientIDs     map[string]bool   // the agent clients scripts/ops/auth-bootstrap-client.sh provisions
	pluginClients map[string]string // contract → its plugin's MCP OAuth client ID
	pluginURLs    map[string]string // plugin .mcp.json → its MCP URL
	claude        marketplace       // .claude-plugin/marketplace.json
	codex         marketplace       // .agents/plugins/marketplace.json
	cursor        marketplace       // .cursor-plugin/marketplace.json
	piSkills      string            // the Pi package's pi.skills, the dir `pi install` loads
	skillsTools   map[string]bool   // `bex skills install --tool` values
	openCodeMCP   map[string]any    // the MCP server entry OpenCode's installer merges (w4/789)
	// repoFile says whether the repository has a file, given its path from
	// the root.
	repoFile func(path string) bool
}

// openCodeMCPConfig is the server entry OpenCode's installer
// (generated from plugins/opencode/bex) merges into opencode.json as mcp.bex.
const openCodeMCPConfig = "../../../../plugins/opencode/bex/assets/mcp.json"

// rawRepositoryFile is a file of the repository's main branch, as a
// contract's command fetches it.
var rawRepositoryFile = regexp.MustCompile(`https://raw\.githubusercontent\.com/` + regexp.QuoteMeta(bexRepository) + `/main/([\w./-]+)`)

func readRepoJSON(t *testing.T, file string, v any) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
}

func readMarketplace(t *testing.T, file string) marketplace {
	t.Helper()
	var m struct {
		Name    string `json:"name"`
		Plugins []struct {
			Name   string          `json:"name"`
			Source json.RawMessage `json:"source"`
		} `json:"plugins"`
	}
	readRepoJSON(t, file, &m)
	out := marketplace{name: m.Name, plugins: map[string]string{}}
	for _, p := range m.Plugins {
		var src string
		if json.Unmarshal(p.Source, &src) != nil {
			var obj struct {
				Path string `json:"path"`
			}
			if err := json.Unmarshal(p.Source, &obj); err != nil {
				t.Fatalf("%s: plugin %s source: %v", file, p.Name, err)
			}
			src = obj.Path
		}
		out.plugins[p.Name] = path.Clean(src)
	}
	if out.name == "" || len(out.plugins) == 0 {
		t.Fatalf("%s names no marketplace or plugin", file)
	}
	return out
}

func loadAgentSetupFacts(t *testing.T, mux http.Handler) agentSetupFacts {
	t.Helper()
	f := agentSetupFacts{
		tools:         map[string]bool{},
		skills:        map[string]bool{},
		clientIDs:     map[string]bool{},
		pluginClients: map[string]string{},
		pluginURLs:    map[string]string{},
		skillsTools:   map[string]bool{},
		repoFile: func(p string) bool {
			info, err := os.Stat(path.Join("../../../..", p))
			return err == nil && info.Mode().IsRegular()
		},
	}

	rec := do(t, mux, http.MethodGet, "/.well-known/oauth-protected-resource", "", "")
	var meta struct {
		Resource string `json:"resource"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &meta); err != nil || meta.Resource == "" {
		t.Fatalf("protected-resource metadata = %d %s", rec.Code, rec.Body.String())
	}
	f.resource = meta.Resource

	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		f.tools[tool.Name] = true
	}

	entries, err := os.ReadDir("../../../cli/internal/skills/pack/skills")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			f.skills[e.Name()] = true
		}
	}
	if len(f.skills) == 0 {
		t.Fatal("the skills pack has no skills; the skill check would be vacuous")
	}

	script, err := os.ReadFile("../../../../scripts/ops/auth-bootstrap-client.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`(?m)^provision_agent_client (\S+) `).FindAllStringSubmatch(string(script), -1) {
		f.clientIDs[m[1]] = true
	}
	if len(f.clientIDs) == 0 {
		t.Fatal("scripts/ops/auth-bootstrap-client.sh provisions no agent client; the client ID check would be vacuous")
	}

	for contract, c := range pluginMCPConfigs {
		var cfg struct {
			MCPServers map[string]map[string]json.RawMessage `json:"mcpServers"`
		}
		readRepoJSON(t, c.file, &cfg)
		server, ok := cfg.MCPServers["bex"]
		if !ok {
			t.Fatalf("%s has no bex MCP server", c.file)
		}
		var u string
		var auth map[string]string
		if err := json.Unmarshal(server["url"], &u); err != nil {
			t.Fatalf("%s url: %v", c.file, err)
		}
		if err := json.Unmarshal(server[c.authKey], &auth); err != nil {
			t.Fatalf("%s %s: %v", c.file, c.authKey, err)
		}
		f.pluginURLs[c.file] = u
		f.pluginClients[contract] = auth[c.clientIDKey]
	}

	readRepoJSON(t, openCodeMCPConfig, &f.openCodeMCP)
	f.pluginURLs[openCodeMCPConfig], _ = f.openCodeMCP["url"].(string)

	f.claude = readMarketplace(t, "../../../../.claude-plugin/marketplace.json")
	f.codex = readMarketplace(t, "../../../../.agents/plugins/marketplace.json")
	f.cursor = readMarketplace(t, "../../../../.cursor-plugin/marketplace.json")

	var pkg struct {
		Pi struct {
			Skills []string `json:"skills"`
		} `json:"pi"`
	}
	readRepoJSON(t, "../../../../plugins/pi/bex/package.json", &pkg)
	if len(pkg.Pi.Skills) != 1 {
		t.Fatalf("plugins/pi/bex/package.json's pi.skills = %v, want one directory", pkg.Pi.Skills)
	}
	f.piSkills = path.Clean(pkg.Pi.Skills[0])

	cli, err := os.ReadFile("../../../cli/internal/skills/skills.go")
	if err != nil {
		t.Fatal(err)
	}
	flag := regexp.MustCompile(`String\("tool", "", "[^"]*\(([^)]*)\)"\)`).FindSubmatch(cli)
	if flag == nil {
		t.Fatal("cannot find the --tool flag's values in lego/cli/internal/skills/skills.go")
	}
	for _, v := range regexp.MustCompile(`[a-z]+`).FindAllString(string(flag[1]), -1) {
		if v != "or" {
			f.skillsTools[v] = true
		}
	}
	return f
}

// parseSetupContract returns a guide's Setup contract fields in order, and
// their values with the wrapping backticks removed.
func parseSetupContract(doc string) ([]string, map[string]string) {
	_, block, _ := strings.Cut(doc, "\n## Setup contract\n")
	block, _, _ = strings.Cut(block, "\n## ")
	var fields []string
	values := map[string]string{}
	for _, line := range strings.Split(block, "\n") {
		name, value, ok := strings.Cut(strings.TrimPrefix(line, "- "), ": ")
		if !ok || !strings.HasPrefix(line, "- ") {
			continue
		}
		fields = append(fields, name)
		values[name] = strings.TrimSuffix(strings.TrimPrefix(value, "`"), "`")
	}
	return fields, values
}

var (
	backtickToken   = regexp.MustCompile("`([^`\n]+)`")
	mcpToolToken    = regexp.MustCompile(`^[a-z]+(_[a-z0-9]+)+$`)
	skillToken      = regexp.MustCompile(`^bex-[a-z0-9-]+$`)
	anyURL          = regexp.MustCompile(`https?://[A-Za-z0-9.:-]+[^\s"'\x60)<>,]*`)
	claudeInstall   = regexp.MustCompile(`plugin install ([\w.-]+)@([\w.-]+)`)
	codexInstall    = regexp.MustCompile(`codex plugin add ([\w.-]+)@([\w.-]+)`)
	marketplaceAdd  = regexp.MustCompile(`(codex |/|claude )plugin marketplace add ([\w./-]+)`)
	cursorPluginDir = regexp.MustCompile(`plugins/cursor/[\w.-]+`)
	rawInstaller    = regexp.MustCompile(`https://raw\.githubusercontent\.com/[\w./-]+/install\.sh`)
	piInstall       = regexp.MustCompile(`pi install ([\w./:-]+)`)
	skillsAdd       = regexp.MustCompile(`npx skills add ([\w./:-]+)`)
	skillsInstall   = regexp.MustCompile(`bex skills install --tool[ =]([\w-]+)`)
)

// renderOnlyNames are Render's own names in its pages: in bex's documents they
// would send an agent to Render instead of bex.
var renderOnlyNames = []string{"RENDER_API_KEY", "mcp.render.com", "dashboard.render.com", "render-oss", "render.com/agents", "@render", "/plugin install render", "`render`"}

// agentSetupProblems is every way docs (served path → body) name something
// bex does not ship.
func agentSetupProblems(docs map[string]string, f agentSetupFacts) []string {
	var problems []string
	report := func(doc, format string, args ...any) {
		problems = append(problems, doc+": "+fmt.Sprintf(format, args...))
	}
	u, _ := url.Parse(f.resource)
	origin := u.Scheme + "://" + u.Host

	paths := make([]string, 0, len(docs))
	for p := range docs {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		doc := docs[p]
		for _, m := range backtickToken.FindAllStringSubmatch(doc, -1) {
			switch token := m[1]; {
			case mcpToolToken.MatchString(token) && !f.tools[token]:
				report(p, "names MCP tool %s, which bex's MCP server does not register", token)
			case skillToken.MatchString(token) && !f.skills[token]:
				report(p, "names skill %s, which the skills pack does not have", token)
			}
		}
		for _, link := range anyURL.FindAllString(doc, -1) {
			if strings.HasSuffix(link, "/mcp") && link != f.resource {
				report(p, "names MCP URL %s, not the server's resource %s", link, f.resource)
			}
			if strings.HasPrefix(link, origin+"/") && link != f.resource {
				if rest := strings.TrimPrefix(link, origin); docs[rest] == "" {
					report(p, "links %s, which bex-api does not serve", link)
				}
			}
		}
		for _, m := range claudeInstall.FindAllStringSubmatch(doc, -1) {
			if m[2] != f.claude.name || f.claude.plugins[m[1]] == "" {
				report(p, "installs %s@%s, which .claude-plugin/marketplace.json (%s) does not list", m[1], m[2], f.claude.name)
			}
		}
		for _, m := range codexInstall.FindAllStringSubmatch(doc, -1) {
			if m[2] != f.codex.name || f.codex.plugins[m[1]] == "" {
				report(p, "installs %s@%s, which .agents/plugins/marketplace.json (%s) does not list", m[1], m[2], f.codex.name)
			}
		}
		for _, m := range marketplaceAdd.FindAllStringSubmatch(doc, -1) {
			want := claudeCodeRepository
			if m[1] == "codex " {
				want = bexRepository
			}
			if m[2] != want {
				report(p, "adds marketplace %s, not %s", m[2], want)
			}
		}
		for _, dir := range cursorPluginDir.FindAllString(doc, -1) {
			if !slices.Contains(slices.Collect(maps.Values(f.cursor.plugins)), dir) {
				report(p, "copies %s, which .cursor-plugin/marketplace.json does not list", dir)
			}
		}
		for _, m := range piInstall.FindAllStringSubmatch(doc, -1) {
			if m[1] != "https://github.com/"+piRepository {
				report(p, "installs Pi package %s, not https://github.com/%s", m[1], piRepository)
			}
		}
		for _, installer := range rawInstaller.FindAllString(doc, -1) {
			if installer != openCodeInstaller {
				report(p, "runs installer %s, not %s", installer, openCodeInstaller)
			}
		}
		for _, m := range skillsAdd.FindAllStringSubmatch(doc, -1) {
			if m[1] != skillsRepository {
				report(p, "installs skills from %s, not %s", m[1], skillsRepository)
			}
		}
		for _, m := range rawRepositoryFile.FindAllStringSubmatch(doc, -1) {
			if !f.repoFile(m[1]) {
				report(p, "fetches %s, which %s does not have", m[0], bexRepository)
			}
		}
		for _, m := range skillsInstall.FindAllStringSubmatch(doc, -1) {
			if !f.skillsTools[m[1]] {
				report(p, "runs bex skills install --tool %s, which the bex CLI does not accept", m[1])
			}
		}
		for _, name := range renderOnlyNames {
			if strings.Contains(doc, name) {
				report(p, "names Render's %s", name)
			}
		}
	}

	if !strings.Contains(docs["/agents.md"], "the URL is `"+f.resource+"`") {
		report("/agents.md", "does not give the MCP URL %s", f.resource)
	}
	for _, tool := range agentsetup.Tools {
		p := "/agents/" + tool + ".md"
		fields, values := parseSetupContract(docs[p])
		if want := renderContractFields[tool]; !slices.Equal(fields, want) {
			report(p, "has Setup contract fields %q, want Render's %q", fields, want)
		}
		if v := values["Verify"]; v != "list_workspaces" {
			report(p, "verifies with %q, want list_workspaces", v)
		}
		if v := values["API key environment variable"]; v != "BEX_API_KEY" {
			report(p, "names API key variable %q, want BEX_API_KEY", v)
		}
		if id, ok := values["OAuth client ID"]; ok {
			if !f.clientIDs[id] {
				report(p, "names OAuth client ID %q, which scripts/ops/auth-bootstrap-client.sh does not provision", id)
			}
			if plugin, ok := f.pluginClients[tool]; ok && plugin != id {
				report(p, "names OAuth client ID %q, but its plugin signs in as %q", id, plugin)
			}
			if !strings.Contains(values["Manual OAuth command"], id) {
				report(p, "Manual OAuth command %q does not use client ID %q", values["Manual OAuth command"], id)
			}
		}
	}
	// OpenCode's installer is the MCP setup: its preferred command asks for
	// the server, and the fallback config is the entry it writes, which names
	// production's URL as every plugin does (checked apart) where the served
	// documents name the install's.
	_, openCode := parseSetupContract(docs["/agents/opencode.md"])
	if !strings.HasSuffix(openCode["Preferred setup command"], " --enable-mcp") {
		report("/agents/opencode.md", "Preferred setup command %q does not pass --enable-mcp, so the installer adds no MCP server", openCode["Preferred setup command"])
	}
	var fallback struct {
		MCP map[string]any `json:"mcp"`
	}
	installer := maps.Clone(f.openCodeMCP)
	installer["url"] = f.resource
	if err := json.Unmarshal([]byte(openCode["API key fallback config"]), &fallback); err != nil {
		report("/agents/opencode.md", "API key fallback config is not JSON: %v", err)
	} else if !reflect.DeepEqual(fallback.MCP, map[string]any{"bex": installer}) {
		report("/agents/opencode.md", "API key fallback config's mcp %v differs from the installer's mcp.bex %v (plugins/opencode/bex/assets/mcp.json)", fallback.MCP, f.openCodeMCP)
	}
	_, pi := parseSetupContract(docs["/agents/pi.md"])
	if want := "~/.pi/agent/git/github.com/" + piRepository + "/" + f.piSkills + "/"; pi["Skills directory"] != want {
		report("/agents/pi.md", "Skills directory %q, but `pi install` loads skills from %s", pi["Skills directory"], want)
	}
	// What the server answers a call that names no workspace, from a caller
	// with several: it refuses, and never picks a default one.
	refusal, _, _ := strings.Cut(errNoWorkspace.Error(), ".")
	for _, p := range []string{"/agents.md", "/agents/tasks.md"} {
		if !strings.Contains(docs[p], "`"+refusal+"`") {
			report(p, "does not say that a call without workspaceId can answer `%s`", refusal)
		}
		if strings.Contains(docs[p], "default workspace") {
			report(p, "names a default workspace, which the MCP server does not have for a caller with several")
		}
	}
	return problems
}

// servedAgentSetupDocs fetches every agent setup document through the mux, as
// an agent would, without a credential.
func servedAgentSetupDocs(t *testing.T, mux http.Handler) map[string]string {
	t.Helper()
	docs := map[string]string{}
	paths := []string{"/agents.md", "/agents/tasks.md"}
	for _, tool := range agentsetup.Tools {
		paths = append(paths, "/agents/"+tool+".md")
	}
	for _, p := range paths {
		rec := do(t, mux, http.MethodGet, p, "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("unauthenticated GET %s = %d, want 200", p, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != "text/markdown; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q", p, got)
		}
		docs[p] = rec.Body.String()
	}
	return docs
}

func TestAgentSetupContractsNameWhatBexShips(t *testing.T) {
	mux := fullyMountedRootMux(t)
	docs := servedAgentSetupDocs(t, mux)
	facts := loadAgentSetupFacts(t, mux)
	for _, p := range agentSetupProblems(docs, facts) {
		t.Error(p)
	}
	// Each plugin hardcodes production's MCP URL, which the documents name on
	// production.
	for file, u := range facts.pluginURLs {
		if u != agentsetup.ProductionMCPURL {
			t.Errorf("%s's MCP URL %s is not the documents' production URL %s", file, u, agentsetup.ProductionMCPURL)
		}
	}
	if rec := do(t, mux, http.MethodGet, "/agents/windsurf.md", "", ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET /agents/windsurf.md = %d, want 404 for an agent with no contract", rec.Code)
	}
}

// The check is not vacuous: each kind of drift it guards is caught.
func TestAgentSetupContractCheckCatchesDrift(t *testing.T) {
	mux := fullyMountedRootMux(t)
	real := servedAgentSetupDocs(t, mux)
	facts := loadAgentSetupFacts(t, mux)
	if p := agentSetupProblems(real, facts); len(p) != 0 {
		t.Fatalf("the real documents have problems: %v", p)
	}
	cases := []struct {
		name, doc, old, new, want string
	}{
		{"unknown MCP tool", "/agents/tasks.md", "`list_deploys`", "`list_deploy_history`", "names MCP tool list_deploy_history"},
		{"unknown skill", "/agents/tasks.md", "`bex-debug`", "`bex-debugger`", "names skill bex-debugger"},
		{"wrong Claude Code marketplace", "/agents/claude.md", "/plugin install bex@bex-plugins", "/plugin install bex@bex-marketplace", "installs bex@bex-marketplace"},
		{"wrong Codex plugin", "/agents/codex.md", "codex plugin add bex@bex-plugins", "codex plugin add bexx@bex-plugins", "installs bexx@bex-plugins"},
		{"the monorepo as Claude Code's marketplace", "/agents/claude.md", "In Claude Code: /plugin marketplace add bex-co/bex-plugin-claude-code", "In Claude Code: /plugin marketplace add bex-co/bex", "adds marketplace bex-co/bex, not"},
		{"the monorepo in Claude Code's shell form", "/agents/claude.md", "claude plugin marketplace add bex-co/bex-plugin-claude-code", "claude plugin marketplace add bex-co/bex --sparse .claude-plugin plugins", "adds marketplace bex-co/bex, not"},
		{"wrong marketplace repository", "/agents/codex.md", "codex plugin marketplace add bex-co/bex", "codex plugin marketplace add bex-co/plugins", "adds marketplace bex-co/plugins"},
		{"wrong Cursor plugin directory", "/agents/cursor.md", "plugins/cursor/bex ", "plugins/cursor/bex-cursor ", "copies plugins/cursor/bex-cursor"},
		{"wrong Pi source", "/agents/pi.md", "pi install https://github.com/bex-co/bex-pi-plugin", "pi install https://github.com/bex-co/bex", "installs Pi package https://github.com/bex-co/bex, not"},
		{"wrong Pi skills directory", "/agents/pi.md", "/bex-pi-plugin/skills/", "/bex/plugins/pi/bex/skills/", "Skills directory"},
		{"the monorepo as the skills source", "/agents/claude.md", "npx skills add bex-co/skills", "npx skills add bex-co/bex", "installs skills from bex-co/bex, not"},
		{"unaccepted --tool", "/agents.md", "Use `bex skills install` only", "Use `bex skills install --tool pi` only", "--tool pi"},
		{"client ID the plugin does not use", "/agents/cursor.md", "OAuth client ID: `cursor`", "OAuth client ID: `codex`", "its plugin signs in as \"cursor\""},
		{"client ID bex does not provision", "/agents/claude-desktop.md", "OAuth client ID: `claude`", "OAuth client ID: `claude-desktop`", "does not provision"},
		{"another MCP URL", "/agents/codex.md", "--url https://api.example/mcp --oauth", "--url https://mcp.example/mcp --oauth", "names MCP URL https://mcp.example/mcp"},
		{"a link bex-api does not serve", "/agents.md", "https://api.example/agents/tasks.md", "https://api.example/agents/routing.md", "links https://api.example/agents/routing.md"},
		{"a field Render does not have", "/agents/opencode.md", "- Auth: API key\n", "- Auth: API key\n- Login: none\n", "Setup contract fields"},
		{"a missing field", "/agents/opencode.md", "- Restart required: Yes\n", "", "Setup contract fields"},
		{"another verification", "/agents/pi.md", "- Verify: `list_workspaces`", "- Verify: `list_services`", "verifies with \"list_services\""},
		{"Render's API key", "/agents/codex.md", "--bearer-token-env-var BEX_API_KEY", "--bearer-token-env-var RENDER_API_KEY", "names Render's RENDER_API_KEY"},
		{"Render's MCP server", "/agents.md", "The server name is `bex`", "The server name is `render`", "names Render's `render`"},
		{"the monorepo's OpenCode installer, which needs git", "/agents/opencode.md", "/bex-co/bex-opencode-plugin/main/install.sh | bash -s", "/bex-co/bex/main/plugins/opencode/bex/install.sh | bash -s", "runs installer https://raw.githubusercontent.com/bex-co/bex/main/plugins/opencode/bex/install.sh, not"},
		{"a file the repository lacks", "/agents/opencode.md", "/main/docs/ADR025-connect-an-agent.md", "/main/docs/connect-an-agent.md", "docs/connect-an-agent.md, which bex-co/bex does not have"},
		{"a fallback config the installer does not write", "/agents/opencode.md", `"oauth":false`, `"oauth":true`, "differs from the installer's mcp.bex"},
		{"an installer run without the MCP server", "/agents/opencode.md", "bash -s -- --enable-mcp`\n- MCP provided by", "bash`\n- MCP provided by", "does not pass --enable-mcp"},
		{"another workspace refusal", "/agents.md", "`no workspace selected`", "`workspace required`", "does not say that a call without workspaceId"},
		{"a default workspace", "/agents/tasks.md", "a call without it runs only for an account with a single workspace", "a call without it runs in the account's default workspace", "names a default workspace"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			docs := map[string]string{}
			for p, b := range real {
				docs[p] = b
			}
			if !strings.Contains(docs[c.doc], c.old) {
				t.Fatalf("%s does not contain %q; update the case", c.doc, c.old)
			}
			docs[c.doc] = strings.Replace(docs[c.doc], c.old, c.new, 1)
			problems := agentSetupProblems(docs, facts)
			if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, c.want) }) {
				t.Errorf("drift not caught: want a problem containing %q, got %v", c.want, problems)
			}
		})
	}
}

// Through the whole handler (security headers, gzip, CORS), an agent reads the
// documents without a credential, a cache may keep them, and an install with
// no MCP URL serves none.
func TestAgentSetupThroughTheFullHandler(t *testing.T) {
	srv := matrixServer(t)
	srv.OAuthResource = "https://api.example/mcp"
	srv.DashboardURL = "https://dash.example"
	h, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := do(t, h, method, "/agents/claude.md", "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("unauthenticated %s /agents/claude.md = %d, want 200", method, rec.Code)
		}
		for header, want := range map[string]string{
			"Content-Type":           "text/markdown; charset=utf-8",
			"Cache-Control":          "public, max-age=300",
			"X-Content-Type-Options": "nosniff",
		} {
			if got := rec.Header().Get(header); got != want {
				t.Errorf("%s /agents/claude.md %s = %q, want %q", method, header, got, want)
			}
		}
	}
	if body := do(t, h, http.MethodGet, "/agents.md", "", "").Body.String(); !strings.Contains(body, "https://dash.example/settings#api-keys") {
		t.Error("/agents.md does not send the human to the install's dashboard for an API key")
	}
	if rec := do(t, h, http.MethodPost, "/agents.md", "", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /agents.md = %d, want 405", rec.Code)
	}

	srv = matrixServer(t)
	if h, err = srv.Handler(); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, http.MethodGet, "/agents.md", "", ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET /agents.md with no BEX_OAUTH_RESOURCE = %d, want 404", rec.Code)
	}
}
