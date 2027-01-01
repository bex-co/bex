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
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestRewrite(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Run `render deploys create` then render logs -r x", "Run `bex deploys create` then bex logs -r x"},
		{"pg_dump/render psql required", "pg_dump/bex psql required"},
		{"render --version", "bex --version"},
		{"We render the page", "We render the page"},
		{"https://mcp.render.com/mcp", "https://api.bex.co/mcp"},
		{"https://dashboard.render.com/u/settings", "https://dashboard.bex.co/u/settings"},
		{"https://myapp.onrender.com/", "https://myapp.onbex.co/"},
		{"[docs](https://render.com/docs/cli.md)", "[docs](https://bex.co/docs/cli)"},
		{"[spec](https://render.com/docs/blueprint-spec)", "[spec](https://render.com/docs/blueprint-spec)"},
		{"See render-deploy and references/render-access.md", "See bex-deploy and references/bex-access.md"},
		{"Use the Render Dashboard. Render's CLI", "Use the bex dashboard. bex's CLI"},
		{"edit render.yaml from render-oss/skills", "edit render.yaml from render-oss/skills"},
		{"https://raw.githubusercontent.com/render-oss/cli/refs/heads/main/bin/install.sh", "https://raw.githubusercontent.com/bex-co/bex/main/scripts/install-bex.sh"},
		{"see github.com/render-oss/cli", "see github.com/render-oss/cli"},
		{"export RENDER_API_KEY; RENDER_EXTERNAL_HOSTNAME", "export BEX_API_KEY; RENDER_EXTERNAL_HOSTNAME"},
		// The sandboxes skill's commands (w4/791); the SDK reads its own
		// RENDER_WORKSPACE_ID.
		{"`render sandbox-groups list` and `render sandboxes exec`; the SDK's `RENDER_WORKSPACE_ID`",
			"`bex sandbox-groups list` and `bex sandboxes exec`; the SDK's `RENDER_WORKSPACE_ID`"},
		// The Render CLI's version floors are not bex's (w8/233).
		{"compatibility: Render CLI v2.7.0+ (Homebrew, Linux/macOS)", "compatibility: bex CLI (Homebrew, Linux/macOS)"},
		{"Blueprint sync. Render CLI\n  v2.7.0+ recommended for `render blueprints validate`.", "Blueprint sync. bex CLI\n  recommended for `bex blueprints validate`."},
		{"When Render CLI v2.7.0 or later is available, validate the finished file:", "When the bex CLI is available, validate the finished file:"},
		{"1. `render blueprints validate` (CLI v2.7.0+).", "1. `bex blueprints validate`."},
		{"Requires Heroku CLI v10.8.1+ and image ghcr.io/org/app:v1.2.3", "Requires Heroku CLI v10.8.1+ and image ghcr.io/org/app:v1.2.3"},
		// #81's Blueprint-operation floors (w4/m630).
		{"compatibility: Render CLI v2.7.0+ for validation; v2.35.0+ for public-alpha Blueprint operations. Inspect installed help.",
			"compatibility: bex CLI for validation and public-alpha Blueprint operations. Inspect installed help."},
		{"The CLI introduced create, plan, approve, and update in v2.35.0 under `render ea blueprints`.",
			"The CLI offers create, plan, approve, and update under `bex ea blueprints`."},
		// Render's MCP source is not bex's tool contract (w4/m630).
		{"inspect the current [MCP tool definitions](https://github.com/render-oss/render-mcp-server/blob/main/pkg/blueprint/tools.go) and",
			"inspect the current MCP tool definitions (`tools/list` on https://api.bex.co/mcp) and"},
	} {
		if got := rewriteText(tc.in); got != tc.want {
			t.Errorf("rewriteText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRewriteDropsNonGoalsAndRenamesPaths(t *testing.T) {
	if _, _, keep, _ := Rewrite("render-workflows/SKILL.md", nil); keep {
		t.Error("render-workflows kept")
	}
	// bex has no preview environments (w4/807).
	if _, _, keep, _ := Rewrite("render-blueprints/references/preview-environments.md", nil); keep {
		t.Error("render-blueprints' preview-environments reference kept")
	}
	// bex serves Render's sandbox API, groups and snapshots (w4/791).
	if path, _, keep, err := Rewrite("render-sandboxes/fixtures/legacy-python/pyproject.toml", []byte("x\n")); err != nil || !keep || path != "bex-sandboxes/fixtures/legacy-python/pyproject.toml" {
		t.Errorf("Rewrite(render-sandboxes) = %q, %v, %v", path, keep, err)
	}
	path, out, keep, err := Rewrite("render-cli/references/render-access.md", []byte("x\n<!-- shared:render-access -->\nold\n<!-- /shared:render-access -->\n"))
	if err != nil || !keep || path != "bex-cli/references/bex-access.md" {
		t.Fatalf("Rewrite = %q, %v, %v", path, keep, err)
	}
	if strings.Contains(string(out), "old") || !strings.Contains(string(out), "https://api.bex.co/mcp") {
		t.Errorf("shared block not replaced with bex's text:\n%s", out)
	}
}

// A patch that no longer matches upstream fails generation instead of
// silently shipping Render's guidance.
func TestStalePatchFailsGeneration(t *testing.T) {
	if _, _, _, err := Rewrite("render-domains/SKILL.md", []byte("no wildcard section here")); err == nil {
		t.Error("stale patch passed")
	}
}

// hack/sync-skills.sh hands the generator a checkout of plain files, whatever
// the pinned commit holds. It runs here on a local repository, with a go that
// prints the skill it is given.
func TestSyncChecksOutPlainFiles(t *testing.T) {
	script, err := os.ReadFile("../../../hack/sync-skills.sh")
	if err != nil {
		t.Fatal(err)
	}
	top := t.TempDir()
	write := func(path, content string) string {
		t.Helper()
		path = filepath.Join(top, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	outside := write("outside", "not upstream's text")
	upstream := filepath.Dir(write("upstream/README.md", ""))
	write("bin/go", "#!/bin/sh\n[ \"$2\" != ./hack/skillspack ] || cat \"$3/skills/a/SKILL.md\"\n")
	run := func(name string, args ...string) string {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Env = append(os.Environ(), "HOME="+top, "PATH="+filepath.Join(top, "bin")+":"+os.Getenv("PATH"),
			"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=url."+upstream+".insteadOf",
			"GIT_CONFIG_VALUE_0=https://github.com/render-oss/skills.git")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return string(out)
	}
	git := func(args ...string) string {
		t.Helper()
		return run("git", append([]string{"-C", upstream, "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
	}
	git("init", "--quiet")
	skill := filepath.Join(upstream, "skills/a/SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skill), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, skill); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "--quiet", "--message=pinned")
	pin := strings.TrimSpace(git("rev-parse", "HEAD"))
	// The pin is behind the default branch, as it is upstream.
	git("rm", "--quiet", "-r", "skills")
	git("commit", "--quiet", "--message=newer")

	write("cli/internal/skills/packgen/packgen.go", "const UpstreamCommit = \""+pin+"\"\n")
	if got := run("bash", write("cli/hack/sync-skills.sh", string(script))); got != outside {
		t.Errorf("the generator read %q, want the link's own text %q", got, outside)
	}
}

// upstreamCIExample is the GitHub Actions example of render-oss/skills'
// render-cli/SKILL.md at UpstreamCommit.
const upstreamCIExample = "```yaml\n" + `name: Deploy to Render
on:
  push:
    branches: [main]
jobs:
  deploy:
    runs-on: ubuntu-latest
    steps:
      - name: Install Render CLI
        run: |
          curl --fail-with-body --silent --show-error --location \
            https://raw.githubusercontent.com/render-oss/cli/refs/heads/main/bin/install.sh \
            --output /tmp/install-render-cli.sh
          sudo sh /tmp/install-render-cli.sh
          render --version
      - name: Deploy
        env:
          RENDER_API_KEY: ${{ secrets.RENDER_API_KEY }}
        run: render deploys create ${{ secrets.RENDER_SERVICE_ID }} --wait --confirm -o json
` + "```\n"

// tokenExchange is the vocabulary of the client_credentials recipe the pack
// carried while a bex API key could not be sent as a bearer.
var tokenExchange = []string{"oauth2/token", "client_credentials", "BEX_KEY_ID", "BEX_KEY_SECRET", "BEX_ACCESS_TOKEN", "access_token"}

// w7/m426: a bex API key is sent as the bearer, as a Render API key is, so
// the CI example keeps Render's one-variable Deploy step.
func TestCIExampleDeploysWithAnAPIKey(t *testing.T) {
	// The file's Related Skills line, which another of its patches needs.
	const relatedSandboxes = "- **render-sandboxes** — Disposable microVMs via `render sandboxes`\n\n"
	_, out, keep, err := Rewrite("render-cli/SKILL.md", []byte(relatedSandboxes+upstreamCIExample))
	if err != nil || !keep {
		t.Fatalf("Rewrite = %v, %v", keep, err)
	}
	const deploy = `      - name: Deploy
        env:
          BEX_API_KEY: ${{ secrets.BEX_API_KEY }}
        run: bex deploys create ${{ secrets.BEX_SERVICE_ID }} --wait --confirm -o json
` + "```\n"
	if !strings.HasSuffix(string(out), deploy) {
		t.Errorf("the Deploy step is not Render's with bex's names:\n%s", out)
	}
	for _, word := range append(tokenExchange, "RENDER_", "curl -fsS", "jq ") {
		if strings.Contains(string(out), word) {
			t.Errorf("the CI example contains %q:\n%s", word, out)
		}
	}
	// The file's other patches still apply.
	for _, want := range []string{"sigstore/cosign-installer@", "sudo BEX_INSTALL_DIR=/usr/local/bin sh /tmp/install-bex-cli.sh", "Disposable, isolated Linux environments via"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("the CI example lost %q:\n%s", want, out)
		}
	}
}

// bex's own text (the shared access block and the MCP skill) tells an agent
// to send the API key itself, never to exchange it for a token first.
func TestBexTextSendsTheAPIKeyAsTheBearer(t *testing.T) {
	for path, want := range map[string]string{
		"render-cli/references/render-access.md":   "use a securely stored API key in `BEX_API_KEY`",
		"render-mcp/SKILL.md":                      `--header "Authorization: Bearer ${BEX_API_KEY}"`,
		"render-mcp/references/troubleshooting.md": "revoked API key",
	} {
		_, out, keep, err := Rewrite(path, []byte("<!-- shared:render-access -->\n<!-- /shared:render-access -->\n"))
		if err != nil || !keep {
			t.Fatalf("Rewrite(%s) = %v, %v", path, keep, err)
		}
		if !strings.Contains(string(out), want) {
			t.Errorf("%s does not say %q:\n%s", path, want, out)
		}
		for _, word := range tokenExchange {
			if strings.Contains(string(out), word) {
				t.Errorf("%s contains %q", path, word)
			}
		}
	}
}

// The bex-mcp skill signs Claude Code in with Render's public client id
// `claude`, which bex seeds (w4/m743): without `--client-id` Claude Code
// tries dynamic registration, which production does not offer. It also names
// the plugin's server, because with bex's plugin `claude mcp login bex`
// answers "No MCP server named "bex"" (Claude Code 2.1.322, w4/m631 t005).
func TestMCPSkillSignsClaudeCodeInAsClaude(t *testing.T) {
	add := regexp.MustCompile(`(?m)^claude mcp add .*https://api\.bex\.co/mcp.*$`)
	for path, oauthAdds := range map[string]int{"render-mcp/SKILL.md": 1, "render-mcp/references/troubleshooting.md": 0} {
		_, out, keep, err := Rewrite(path, []byte("<!-- shared:render-access -->\n<!-- /shared:render-access -->\n"))
		if err != nil || !keep {
			t.Fatalf("Rewrite(%s) = %v, %v", path, keep, err)
		}
		if !strings.Contains(string(out), "`claude mcp login plugin:bex:bex`") {
			t.Errorf("%s does not name the plugin's server for claude mcp login", path)
		}
		oauth := 0
		for _, line := range add.FindAllString(string(out), -1) {
			if strings.Contains(line, "--header") {
				continue
			}
			oauth++
			if !strings.Contains(line, "--client-id claude") {
				t.Errorf("%s: %q signs in without Render's client id claude", path, line)
			}
		}
		if oauth != oauthAdds {
			t.Errorf("%s has %d OAuth claude mcp add commands, want %d", path, oauth, oauthAdds)
		}
	}
}

// The bex-mcp skill signs Cursor in with Render's public client id `cursor`
// (w4/m743), with the same server bex's Cursor plugin configures, and keeps
// the API-key header only as the headless alternative, as
// render.com/agents/cursor.md does (w4/790).
func TestMCPSkillSignsCursorInAsCursor(t *testing.T) {
	_, out, keep, err := Rewrite("render-mcp/SKILL.md", []byte("<!-- shared:render-access -->\n<!-- /shared:render-access -->\n"))
	if err != nil || !keep {
		t.Fatalf("Rewrite = %v, %v", keep, err)
	}
	_, section, ok := strings.Cut(string(out), "\n### Cursor\n")
	if !ok {
		t.Fatalf("the skill has no Cursor section:\n%s", out)
	}
	section, _, _ = strings.Cut(section, "\n### ")
	plugin, err := os.ReadFile("cursor/.mcp.json")
	if err != nil {
		t.Fatal(err)
	}
	var want, headless map[string]any
	if err := json.Unmarshal(plugin, &want); err != nil {
		t.Fatal(err)
	}
	oauth := 0
	for _, block := range regexp.MustCompile("(?s)```json\n(.*?)```").FindAllStringSubmatch(section, -1) {
		var got map[string]any
		if err := json.Unmarshal([]byte(block[1]), &got); err != nil {
			t.Fatalf("the Cursor section's JSON does not parse: %v\n%s", err, block[1])
		}
		if strings.Contains(block[1], `"headers"`) {
			headless = got
			continue
		}
		oauth++
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the Cursor section's OAuth config is %s, want the plugin's .mcp.json:\n%s", block[1], plugin)
		}
	}
	if oauth != 1 {
		t.Errorf("the Cursor section has %d OAuth configs, want 1:\n%s", oauth, section)
	}
	servers, _ := headless["mcpServers"].(map[string]any)
	server, _ := servers["bex"].(map[string]any)
	if headers, _ := server["headers"].(map[string]any); headers["Authorization"] != "Bearer ${env:BEX_API_KEY}" {
		t.Errorf("the Cursor section lost its headless API-key config:\n%s", section)
	}
	if !strings.Contains(section, "`cursor-agent mcp login bex`") {
		t.Errorf("the Cursor section does not say how to sign in from the CLI:\n%s", section)
	}
}

// The bex-mcp skill signs Codex in with Render's public client id `codex`
// (w4/m743), the same id bex's Codex plugin configures: without a client id
// Codex stops at "Dynamic client registration not supported" (docs/ADR025),
// so the generic bex-access.md deferral the section used to carry could not
// sign a plugin-less Codex in, as w4/790 found for Cursor.
func TestMCPSkillSignsCodexInAsCodex(t *testing.T) {
	_, out, keep, err := Rewrite("render-mcp/SKILL.md", []byte("<!-- shared:render-access -->\n<!-- /shared:render-access -->\n"))
	if err != nil || !keep {
		t.Fatalf("Rewrite = %v, %v", keep, err)
	}
	_, section, ok := strings.Cut(string(out), "\n### Codex\n")
	if !ok {
		t.Fatalf("the skill has no Codex section:\n%s", out)
	}
	section, _, _ = strings.Cut(section, "\n### ")
	adds := regexp.MustCompile(`(?m)^codex mcp add .*https://api\.bex\.co/mcp.*$`).FindAllString(section, -1)
	oauth, headless := 0, false
	for _, add := range adds {
		if strings.Contains(add, "--bearer-token-env-var") {
			headless = true
			continue
		}
		oauth++
		if !strings.Contains(add, "--oauth-client-id codex") {
			t.Errorf("%q signs in without Render's client id codex", add)
		}
	}
	if oauth != 1 {
		t.Errorf("the Codex section has %d OAuth adds, want 1:\n%s", oauth, section)
	}
	if !headless {
		t.Errorf("the Codex section lost its headless API-key add:\n%s", section)
	}
	if !strings.Contains(section, "`codex mcp login bex`") {
		t.Errorf("the Codex section does not say how to sign in:\n%s", section)
	}
}

// Every client id the skill tells an agent host to sign in with is seeded by
// scripts/ops/auth-bootstrap-client.sh: Hydra refuses unknown ids, so an id the
// seed does not hold cannot sign in. The skill names every seeded agent id but
// pi, which bex's Pi package sets (its agentsetup contract names the id).
func TestMCPSkillClientIDsAreSeeded(t *testing.T) {
	script, err := os.ReadFile("../../../../../scripts/ops/auth-bootstrap-client.sh")
	if err != nil {
		t.Fatal(err)
	}
	seeded := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^provision_agent_client ([a-z0-9-]+)`).FindAllStringSubmatch(string(script), -1) {
		seeded[m[1]] = true
	}
	for _, want := range []string{"claude", "codex", "cursor", "pi", "vscode", "zed"} {
		if !seeded[want] {
			t.Errorf("seed script no longer provisions agent client %q (found %v)", want, seeded)
		}
	}
	if len(seeded) != 6 {
		t.Errorf("seed script provisions %d agent clients, want 6 %v: review the skill's OAuth sections", len(seeded), seeded)
	}
	_, out, keep, err := Rewrite("render-mcp/SKILL.md", []byte("<!-- shared:render-access -->\n<!-- /shared:render-access -->\n"))
	if err != nil || !keep {
		t.Fatalf("Rewrite = %v, %v", keep, err)
	}
	skill := string(out)
	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^.*--client-id ([a-z]+).*$`).FindAllStringSubmatch(skill, -1) {
		if line := string(m[0]); !strings.Contains(line, "--header") {
			used[m[1]] = true
		}
	}
	for _, m := range regexp.MustCompile(`--oauth-client-id ([a-z]+)`).FindAllStringSubmatch(skill, -1) {
		used[m[1]] = true
	}
	for _, m := range regexp.MustCompile(`(?i)"client_?id": "([a-z]+)"`).FindAllStringSubmatch(skill, -1) {
		used[m[1]] = true
	}
	for id := range seeded {
		if id != "pi" && !used[id] {
			t.Errorf("the skill signs no host in as the seeded id %q", id)
		}
	}
	for id := range used {
		if !seeded[id] {
			t.Errorf("the skill signs a host in as %q, which the seed script does not provision: Hydra will refuse it", id)
		}
	}
}

// Zed 1.33.0 opens no browser for a client id whose client_secret key is
// missing (w4/m629), so the skill's Zed setup carries it, empty.
func TestMCPSkillGivesZedAnEmptyClientSecret(t *testing.T) {
	_, out, keep, err := Rewrite("render-mcp/SKILL.md", []byte("<!-- shared:render-access -->\n<!-- /shared:render-access -->\n"))
	if err != nil || !keep {
		t.Fatalf("Rewrite = %v, %v", keep, err)
	}
	if !regexp.MustCompile(`"client_id": "zed",\s+"client_secret": ""`).Match(out) {
		t.Errorf("the skill's Zed setup has no empty client_secret:\n%s", out)
	}
}

// bex's Logical Replication section rides a patch on upstream's Postgres
// skill, so regenerating the pack keeps it, and the checked-in pack carries
// the same text (w34/m541).
func TestPostgresSkillKeepsLogicalReplication(t *testing.T) {
	upstream := "## Read Replicas\n\n- Up to **5 read replicas** per database.\n\n## Useful MCP Commands\n\nUse the Render MCP tools.\n"
	_, out, keep, err := Rewrite("render-postgres/SKILL.md", []byte(upstream))
	if err != nil || !keep {
		t.Fatalf("Rewrite = %v, %v", keep, err)
	}
	if !strings.Contains(string(out), "\n"+postgresLogicalReplication+"## Useful MCP Commands\n") {
		t.Fatalf("the Logical Replication section is not before Useful MCP Commands:\n%s", out)
	}
	pack, err := os.ReadFile("../pack/skills/bex-postgres/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pack), postgresLogicalReplication) {
		t.Error("the checked-in bex-postgres skill lacks the generated Logical Replication section")
	}
}

// disksUpstream carries the upstream disk skill's lines its patches rewrite
// (a patch that no longer matches fails the generation) and its transfer
// sentence, which the pack keeps.
const disksUpstream = "```\n\nFetch the current disk documentation and Blueprint specification through `references/persistent-disks.md`.\n\n" +
	disksTransfer + " Snapshot restores replace the entire disk.\n"

// disksTransfer is upstream's transfer sentence, which holds on bex as
// written: scp and sftp reach a paid service (w6/m996), and every native
// runtime has Magic-Wormhole (w6/m549).
const disksTransfer = "Move backup files off the service with a currently supported transfer method such as SCP with SSH or Magic-Wormhole."

// The disk skill moves files with SCP over SSH or Magic-Wormhole, as
// upstream's does, and the checked-in pack says so: no bex patch takes SCP
// away again (w6/m996).
func TestDisksSkillMovesFilesWithSCPOrWormhole(t *testing.T) {
	_, out, keep, err := Rewrite("render-disks/SKILL.md", []byte(disksUpstream))
	if err != nil || !keep {
		t.Fatalf("Rewrite = %v, %v", keep, err)
	}
	if !strings.Contains(string(out), disksTransfer+" Snapshot") {
		t.Fatalf("the disk skill lost upstream's SCP and Magic-Wormhole transfer:\n%s", out)
	}
	pack, err := os.ReadFile("../pack/skills/bex-disks/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pack), disksTransfer) {
		t.Error("the checked-in bex-disks skill does not offer SCP with SSH")
	}
}

// A service with a root directory runs from it (w6/m558), so the disk skill
// says where its disk goes, after upstream's example, which has none.
func TestDisksSkillPlacesARootDirectorysDisk(t *testing.T) {
	_, out, keep, err := Rewrite("render-disks/SKILL.md", []byte(disksUpstream))
	if err != nil || !keep {
		t.Fatalf("Rewrite = %v, %v", keep, err)
	}
	if !strings.Contains(string(out), "```\n\n"+disksRootDirectory+"\n\nFetch the current disk documentation") {
		t.Fatalf("the root-directory placement is not after the example:\n%s", out)
	}
	pack, err := os.ReadFile("../pack/skills/bex-disks/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pack), disksRootDirectory) {
		t.Error("the checked-in bex-disks skill lacks the generated root-directory placement")
	}
}

// upstreamApproval is the sentence of render-oss/skills' shared Blueprint
// reference that bex's approvalSyncID patch extends.
const upstreamApproval = "Approval targets the Blueprint's newest saved sync, not a caller-specified sync ID. A failed attempt can leave an older plan.\n"

// Every copy of the shared Blueprint reference names bex's optional syncId
// guard on approve_blueprint (w5/m384) beside upstream's newest-sync rule, and
// the checked-in pack carries it (w4/m630).
func TestBlueprintReferenceNamesTheSyncIDGuard(t *testing.T) {
	const guard = "optional `syncId` (a bex extension)"
	for _, skill := range []string{"render-deploy", "render-blueprints", "render-migrate-from-heroku"} {
		path := skill + "/references/blueprints.md"
		newPath, out, keep, err := Rewrite(path, []byte(upstreamApproval))
		if err != nil || !keep {
			t.Fatalf("Rewrite(%s) = %v, %v", path, keep, err)
		}
		if !strings.Contains(string(out), "newest saved sync, not a caller-specified sync ID. bex's `approve_blueprint` also accepts") ||
			!strings.Contains(string(out), guard) {
			t.Errorf("%s does not name the syncId guard after the newest-sync rule:\n%s", path, out)
		}
		pack, err := os.ReadFile("../pack/skills/" + newPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(pack), guard) {
			t.Errorf("the checked-in %s lacks the syncId guard", newPath)
		}
	}
	if _, _, _, err := Rewrite("render-deploy/references/blueprints.md", []byte("Approval applies the newest sync.\n")); err == nil {
		t.Error("the syncId patch passed on text without upstream's approval sentence")
	}
}

// notTools are the words a skill writes that begin as a tool name does and
// name something else.
var notTools = map[string][]string{
	"": {
		"build_failed", "update_failed", // deploy statuses
		"create_engine", // SQLAlchemy
		"create_new",    // a Blueprint's existingResources value
		"query_start",   // a pg_stat_activity column
		"sandbox_id",    // a shell variable
	},
	// Heroku's MCP server, which the migration reads from.
	"bex-migrate-from-heroku": {"get_app_info", "list_addons", "list_apps"},
}

// w36/042: upstream's render-debug names `query_postgres` and `list_postgres`,
// which no server has. Every word in the pack that begins with the verb of a
// tool bex serves is such a tool, or is in notTools.
func TestPackNamesOnlyServedTools(t *testing.T) {
	// apiActions lists every tool bex-api registers: its own guard,
	// TestEveryOperationHasAnAction, fails on a missing or a stale one.
	table, err := os.ReadFile("../../../../backend/internal/api/api_actions.go")
	if err != nil {
		t.Fatal(err)
	}
	served, verbs := map[string]bool{}, map[string]bool{}
	for _, m := range regexp.MustCompile(`"MCP (([a-z]+)[a-z0-9_]*)"`).FindAllStringSubmatch(string(table), -1) {
		served[m[1]] = true
		if m[1] != m[2] {
			verbs[m[2]] = true
		}
	}
	if !served["list_postgres_instances"] || !served["query_render_postgres"] {
		t.Fatalf("api_actions.go lists %d MCP tools without the two Postgres reads: has the table moved?", len(served))
	}

	named, met := 0, map[string]bool{}
	word := regexp.MustCompile(`\b([a-z]+)_[a-z0-9_]*[a-z0-9]\b`)
	pack := os.DirFS("../pack/skills")
	err = fs.WalkDir(pack, ".", func(path string, d fs.DirEntry, err error) error {
		// The sandboxes skill teaches Render's SDKs, whose methods read like
		// tools (`get_group`), and names none of bex's.
		if path == "bex-sandboxes" {
			return fs.SkipDir
		}
		if err != nil || d.IsDir() {
			return err
		}
		text, err := fs.ReadFile(pack, path)
		if err != nil {
			return err
		}
		skill, _, _ := strings.Cut(path, "/")
		for i, line := range strings.Split(string(text), "\n") {
			for _, m := range word.FindAllStringSubmatch(line, -1) {
				switch name := m[0]; {
				case served[name]:
					named++
				case !verbs[m[1]]:
				case slices.Contains(notTools[""], name) || slices.Contains(notTools[skill], name):
					met[name] = true
				default:
					t.Errorf("%s:%d names %s, which /mcp does not serve: patch it in filePatches, or add it to notTools if it is no tool", path, i+1, name)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if named == 0 {
		t.Error("the pack names no bex tool: the check reads nothing")
	}
	for _, names := range notTools {
		for _, name := range names {
			if !met[name] {
				t.Errorf("no skill writes %s any more: drop it from notTools", name)
			}
		}
	}
}

// The monitor skill gives one set of thresholds: upstream has a second one for
// CPU, memory and latency that calls other values critical.
func TestMonitorSkillGivesOneSetOfThresholds(t *testing.T) {
	skill, err := os.ReadFile("../pack/skills/bex-monitor/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(skill), "| Healthy | Warning | Critical |"); n != 1 {
		t.Errorf("%d threshold tables, want the one under Healthy Service Indicators", n)
	}
	if n := strings.Count(string(skill), healthyIndicators); n != 2 {
		t.Errorf("%d references to the table, want one for CPU and memory and one for latency", n)
	}
	if !strings.Contains(string(skill), "### Healthy Service Indicators\n") {
		t.Error("the section the references link to is gone")
	}
}
