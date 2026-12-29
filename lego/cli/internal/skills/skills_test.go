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

package skills

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	upstreamcmd "github.com/render-oss/cli/cmd"
	"github.com/render-oss/cli/pkg/command"
	upstream "github.com/render-oss/cli/pkg/skills"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"
)

// userDirecting matches a reference that would send an agent to operate
// Render instead of bex (w8/m143 definition of done). Render's docs stay
// linked as the behavior reference, so render.com/docs itself is allowed.
var userDirecting = regexp.MustCompile(`mcp\.render\.com|dashboard\.render\.com|api\.render\.com|onrender\.com|render\.com/(pricing|contact)|status\.render\.com|renderdns\.com|render\.com/docs/(cli|cli-reference|mcp-server)\b|RENDER_API_KEY|~/\.render/|brew install render\b|(^|[\s\x60$(|;&"'/])render (blueprints|deploys|docs|ea|environments|help|jobs|keyvalues|kv-cli|login|logout|logs|pgcli|postgres|projects|psql|restart|resume|services|skills|ssh|suspend|whoami|workspaces?|workflows|sandbox-groups|sandboxes|sfs|shared-filesystems|--version)\b|\brender-[a-z]+|bex-oss`)

// renderSDKSource is Render's SDK repository, whose source the sandboxes
// skill cites: bex serves those SDKs unchanged (w4/791), so it is the
// client's reference, not a Render platform to operate.
var renderSDKSource = regexp.MustCompile(`render-oss/(skills|sdk)\b`)

// renderVersionFloor is the pinned Render CLI's version line (v2.x), which
// reads as "your bex v0.x is too old" to an agent (w8/233).
var renderVersionFloor = regexp.MustCompile(`\bv2\.\d+\.\d+`)

// sessionWorkspace matches Render's session workspace-selection tools. bex
// serves them for clients that rely on session state (w37/m946), but Render
// deprecates them and every bex MCP tool takes workspaceId, so the pack never
// sends an agent to them (w4/m630).
var sessionWorkspace = regexp.MustCompile(`\b(get_)?select(ed)?_workspace\b`)

// tokenExchange matches the client_credentials recipe the pack carried while
// a bex API key could not be sent as a bearer. A key is now one string in
// BEX_API_KEY, as RENDER_API_KEY is for Render (w7/m426).
var tokenExchange = regexp.MustCompile(`oauth2/token|client_credentials|grant_type|access_token|BEX_KEY_(ID|SECRET)|BEX_ACCESS_TOKEN`)

// renderWorkflow matches text that offers a Render Workflow: the type bolded
// as a choice, its skill or documentation, its own nouns (a Workflow service,
// task, run, deploy or invocation), or a workflow named beside cron jobs and
// workers as another way to run code. A workflow that is a procedure ("the
// documentation-retrieval workflow", "## Debugging Workflow") is not one.
var renderWorkflow = regexp.MustCompile(`(?i)\*\*workflows?:?\*\*|bex-workflows|render\.com/docs/workflows|` +
	`\bworkflows?[ -](services?|tasks?|runs?|deploy(ment)?s?|invocations?)\b|` +
	`\b(cron|workers?)\b[^.\n]{0,40}\bworkflows?\b|\bworkflows?\b[^.\n]{0,40}\b(cron|workers?)\b|\bin a workflow\b`)

// renderPreview matches a mention of previews, which bex does not have
// (.pm/DO_NOT_DO.md): it refuses a Blueprint that turns preview environments
// or service previews on. A tool name (preview_blueprint) is not one.
var renderPreview = regexp.MustCompile(`(?i)\bpreview(s|ed)?\b|preview(Plan|DiskSizeGB|Value|sEnabled|sExpireAfterDays)\b`)

// previewSizesAccepted is the pack's statement that a Blueprint that turns no
// previews on accepts the preview sizes, with a warning (w4/810).
var previewSizesAccepted = regexp.MustCompile(`(?i)in a Blueprint that turns none on,? [^\n]*\baccept[^\n]*\bwarn`)

// noPreviews is the pack's statement that bex has no previews.
var noPreviews = regexp.MustCompile(`\bbex has no (preview environments|pull request previews)\b`)

// previewExempt is the pack's preview text that offers none: a line saying
// bex has none, bex-access's list of what bex does not offer, the top-level
// opt-out bex accepts (inline or as a YAML block), and the sandboxes skill's
// dry runs and its denial of a preview URL.
var previewExempt = regexp.MustCompile("(?m)^.*" + noPreviews.String() + ".*$|" +
	"bex does not offer [^.;\\n]*\\bpreview environments\\b|" +
	"previews:\\s*\\{?\\s*generation: off\\b\\s*\\}?|`stop` without `--confirm` only previews;|previews without `--confirm`|or a preview URL\\.")

// previewLines returns text's lines with previewExempt's text removed, so a
// line renderPreview still matches offers a preview.
func previewLines(text string) []string {
	return strings.Split(previewExempt.ReplaceAllStringFunc(text, func(m string) string {
		return strings.Repeat("\n", strings.Count(m, "\n"))
	}), "\n")
}

// wildcardDomain matches a mention of a wildcard custom domain. bex-api
// refuses one as CUSTOM_DOMAIN_WILDCARD_UNAVAILABLE until w4/m326's ACME
// delegation zone exists, so the pack names one only to say so (w4/811).
var wildcardDomain = regexp.MustCompile(`(?i)\bwildcard\b|\*\.example\.com`)

// noWildcardDomains is the pack's statement that bex refuses them.
var noWildcardDomains = regexp.MustCompile("\\bbex does not support wildcard custom domains\\b[^\\n]*`CUSTOM_DOMAIN_WILDCARD_UNAVAILABLE`")

// wildcardExempt is the pack's wildcard text that offers none: a line saying
// bex refuses them, bex-access's list of what bex does not offer, a heading,
// the bex-domains description's trigger terms (which route a wildcard request
// to the skill that says bex refuses it), and a sandbox egress rule's
// wildcard host.
var wildcardExempt = regexp.MustCompile(`^.*` + noWildcardDomains.String() + `.*$|` +
	`bex does not offer [^.;\n]*\bwildcard custom domains\b|^#+ Wildcard [Dd]omains$|` +
	`apex domains?, wildcard domains?,|, or add a wildcard domain\.$|a wildcard works only as the leftmost label`)

// deniesServed matches a claim that bex lacks sandbox groups or Render's
// SDKs, which it serves since w4/791 (w4/811).
var deniesServed = regexp.MustCompile(`(?i)\bbex (does not|doesn't|cannot|can't) (offer|support|serve|have|run)\b[^.;\n]*\b(sandbox groups?|SDKs?)\b|` +
	`\bbex has no\b[^.;\n]*\b(sandbox groups?|SDKs?)\b`)

// otherGitHost matches GitLab or Bitbucket named as a repository host, once
// gitHostName has taken out a host name in an example remote. bex reads a
// public repository there, as Render does (w8/344, w8/345), but connects no
// GitLab or Bitbucket account (.pm/DO_NOT_DO.md), so a line naming one says
// public (w4/811).
var (
	otherGitHost = regexp.MustCompile(`(?i)\b(gitlab|bitbucket)\b`)
	gitHostName  = regexp.MustCompile(`(?i)\b(gitlab\.com|bitbucket\.org)\b`)
)

// renderOnlyFact matches what upstream says of Render's own platform and
// history that does not hold on bex: AWS PrivateLink, Key Value instances on
// Redis 6, Render's WEB_CONCURRENCY cutoff, and that a Heroku release command
// belongs in the build because there is no pre-deploy command.
var renderOnlyFact = regexp.MustCompile(`\bPrivateLink\b|\bRedis 6\b|\bDecember 8, 2025\b|\bbex has no direct equivalent\b|` +
	`(?i)\brelease\b.*\b(append(ing)? to|as) build command\b`)

// renderOnlyExempt is the pack's text that says bex differs.
var renderOnlyExempt = regexp.MustCompile(`\bbex does not offer AWS PrivateLink\b|\(Free plan: append to build command\)`)

// claimProblem names what line claims that bex does not bear out: a wildcard
// custom domain, a lack of sandbox groups or the SDK, a GitLab or Bitbucket
// repository that is not public (w4/811), or a fact of Render's own.
func claimProblem(line string) string {
	if m := renderOnlyFact.FindString(renderOnlyExempt.ReplaceAllString(line, "")); m != "" {
		return "states " + m + ", which holds on Render and not on bex"
	}
	if m := wildcardDomain.FindString(wildcardExempt.ReplaceAllString(line, "")); m != "" {
		return "names a wildcard custom domain (" + m + ") other than to say bex refuses one"
	}
	if m := deniesServed.FindString(line); m != "" {
		return "says bex lacks sandbox groups or the SDK (" + m + "), which bex serves"
	}
	if m := otherGitHost.FindString(gitHostName.ReplaceAllString(line, "")); m != "" && !strings.Contains(line, "public") {
		return "names " + m + " without saying the repository must be public; bex connects GitHub alone"
	}
	return ""
}

// skillWord matches a bex-* word. It names a skill unless it is part of a
// longer word, path or file name (install-bex-cli.sh, bex-co/bex,
// references/bex-access.md, a "bex-sandbox-" prefix).
var skillWord = regexp.MustCompile(`bex-[a-z]+(-[a-z]+)*`)

// notSkills are the pack's bex-* compound words that name no skill.
var notSkills = map[string]bool{"bex-hosted": true, "bex-injected": true, "bex-provided": true, "bex-specific": true}

// namedSkills returns the bex-* skill names line refers to.
func namedSkills(line string) []string {
	partOfWord := func(c byte) bool {
		return c == '-' || c == '_' || c == '/' || c == ':' || c == '.' ||
			'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
	}
	var names []string
	for _, m := range skillWord.FindAllStringIndex(line, -1) {
		if m[0] > 0 && partOfWord(line[m[0]-1]) {
			continue
		}
		// A sentence's full stop ends a name; a file extension does not.
		if rest := line[m[1]:]; rest != "" && partOfWord(rest[0]) && (rest[0] != '.' || len(rest) > 1 && partOfWord(rest[1])) {
			continue
		}
		if name := line[m[0]:m[1]]; !notSkills[name] {
			names = append(names, name)
		}
	}
	return names
}

func TestNamedSkills(t *testing.T) {
	for line, want := range map[string][]string{
		"Action skills (bex-deploy, bex-debug, bex-monitor) use MCP": {"bex-deploy", "bex-debug", "bex-monitor"},
		"- **bex-workflows** — Orchestrated and parallel jobs":       {"bex-workflows"},
		"Use `bex-debug` for deeper analysis, or bex-monitor.":       {"bex-debug", "bex-monitor"},
		"read [bex-access.md](references/bex-access.md)":             nil,
		"<!-- shared:bex-access -->":                                 nil,
		"brew install bex-co/tap/bex; sh /tmp/install-bex-cli.sh":    nil,
		`mkdtemp(prefix="bex-sandbox-")`:                             nil,
		"Use the bex-provided IP for bex-hosted apps (bex-specific)": nil,
	} {
		if got := namedSkills(line); !slices.Equal(got, want) {
			t.Errorf("namedSkills(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestPackOperatesBexOnly(t *testing.T) {
	entries, err := fs.ReadDir(pack, "pack/skills")
	if err != nil {
		t.Fatal(err)
	}
	shipped := map[string]bool{}
	for _, e := range entries {
		shipped[e.Name()] = true
	}
	skills := 0
	err = fs.WalkDir(pack, "pack/skills", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(path, "pack/skills/")
		dir, _, _ := strings.Cut(rel, "/")
		if !strings.HasPrefix(dir, prefix) {
			t.Errorf("%s: skill directory is not %s*", rel, prefix)
		}
		data, err := pack.ReadFile(path)
		if err != nil {
			return err
		}
		previews := previewLines(string(data))
		for n, line := range strings.Split(string(data), "\n") {
			if m := userDirecting.FindString(renderSDKSource.ReplaceAllString(line, "")); m != "" {
				t.Errorf("%s:%d: user-directing Render reference %q", rel, n+1, m)
			}
			if m := renderVersionFloor.FindString(line); m != "" {
				t.Errorf("%s:%d: Render CLI version floor %q in the bex pack", rel, n+1, m)
			}
			if m := sessionWorkspace.FindString(line); m != "" {
				t.Errorf("%s:%d: session workspace tool %q, which bex does not serve; pass workspaceId", rel, n+1, m)
			}
			if m := tokenExchange.FindString(line); m != "" {
				t.Errorf("%s:%d: token-exchange step %q; an API key is sent as the bearer", rel, n+1, m)
			}
			// Render Workflows are a bex non-goal: the pack names them only
			// to say bex does not offer them (w4/799, w4/803).
			if m := renderWorkflow.FindString(strings.ReplaceAll(line, "bex does not offer Render Workflows", "")); m != "" {
				t.Errorf("%s:%d: %q offers a Render Workflow", rel, n+1, m)
			}
			// bex has no preview environments: the pack names previews only
			// to say so, or in the opt-out bex accepts (w4/807).
			if m := renderPreview.FindString(previews[n]); m != "" {
				t.Errorf("%s:%d: %q offers a preview, which bex does not have", rel, n+1, m)
			}
			// The pack claims nothing bex does not bear out about wildcard
			// domains, sandbox groups, the SDK or Git hosts (w4/811).
			if problem := claimProblem(line); problem != "" {
				t.Errorf("%s:%d: %s", rel, n+1, problem)
			}
			// packgen renames every render-* skill a skill names, including
			// the skills it drops (w4/799).
			for _, name := range namedSkills(line) {
				if !shipped[name] {
					t.Errorf("%s:%d: names skill %q, which the pack does not ship", rel, n+1, name)
				}
			}
		}
		if strings.HasSuffix(rel, "/SKILL.md") {
			skills++
			if !strings.Contains(string(data), "\nname: "+dir+"\n") {
				t.Errorf("%s: frontmatter name is not %s", rel, dir)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if skills != 21 {
		t.Errorf("pack has %d skills, want 21 (render-oss/skills minus workflows)", skills)
	}
	if _, err := fs.Stat(pack, "pack/skills/bex-workflows"); err == nil {
		t.Error("bex-workflows ships, but Render Workflows are a bex non-goal")
	}
	// Where an agent would configure previews, the pack says bex has none
	// (w4/807).
	for _, file := range []string{"bex-blueprints/SKILL.md", "bex-blueprints/references/field-reference.md",
		"bex-blueprints/references/common-mistakes.md", "bex-static-sites/SKILL.md", "bex-web-services/SKILL.md"} {
		if data, err := pack.ReadFile("pack/skills/" + file); err != nil || !noPreviews.Match(data) {
			t.Errorf("%s does not say bex has no preview environments: %v", file, err)
		}
	}
	// Every skill that tells an agent about wildcard custom domains says bex
	// refuses them, as production does until w4/m326 (w4/811).
	for _, file := range []string{"bex-domains/SKILL.md", "bex-web-services/SKILL.md", "bex-web-services/references/custom-domains.md"} {
		if data, err := pack.ReadFile("pack/skills/" + file); err != nil || !noWildcardDomains.Match(data) {
			t.Errorf("%s does not say bex refuses wildcard custom domains: %v", file, err)
		}
	}
	// A Blueprint that turns no previews on accepts Render's preview-only
	// fields with a warning, as Render applies them nowhere there: the pack
	// says so where it names them (w4/810).
	for _, file := range []string{"bex-blueprints/SKILL.md", "bex-blueprints/references/field-reference.md",
		"bex-blueprints/references/common-mistakes.md"} {
		if data, err := pack.ReadFile("pack/skills/" + file); err != nil || !previewSizesAccepted.Match(data) {
			t.Errorf("%s does not say a Blueprint that turns no previews on accepts preview sizes: %v", file, err)
		}
	}
	mcp, err := pack.ReadFile("pack/skills/bex-mcp/SKILL.md")
	if err != nil || !strings.Contains(string(mcp), "https://api.bex.co/mcp") {
		t.Errorf("bex-mcp does not point at https://api.bex.co/mcp: %v", err)
	}
	const deploy = `      - name: Deploy
        env:
          BEX_API_KEY: ${{ secrets.BEX_API_KEY }}
        run: bex deploys create ${{ secrets.BEX_SERVICE_ID }} --wait --confirm -o json
`
	if cli, err := pack.ReadFile("pack/skills/bex-cli/SKILL.md"); err != nil || !strings.Contains(string(cli), deploy) {
		t.Errorf("bex-cli's CI example does not deploy with one BEX_API_KEY secret: %v", err)
	}
	if license, err := pack.ReadFile("pack/LICENSE"); err != nil || !strings.Contains(string(license), "Copyright (c) 2026 Render") {
		t.Errorf("pack LICENSE lacks Render's MIT attribution: %v", err)
	}
}

func TestRenderWorkflow(t *testing.T) {
	for _, line := range []string{
		"- **Workflow:** A collection of on-demand tasks",
		"Choosing between a **worker**, **Cron Job**, or **Workflow** for",
		"Cron jobs and Workflows use invocation-based execution models.",
		"Workflow tasks select a compute plan in application code",
		"Background workers, cron jobs, and workflow runs can initiate",
		"confirm a cron job or workflow invocation completes",
		"On-demand or distributed tasks belong in a workflow.",
	} {
		if !renderWorkflow.MatchString(line) {
			t.Errorf("%q offers a Workflow, but renderWorkflow does not match it", line)
		}
	}
	for _, line := range []string{
		"Using the documentation-retrieval workflow in the root `SKILL.md`",
		"## Debugging Workflow",
		"| Scenario | Workflow |",
		"Consult **bex-blueprints** for the complete Blueprint workflow.",
		"curl https://github.com/bex-co/bex/actions/workflows/deploy.yml",
		"A background worker consumes the queue. Choose the narrow workflow.",
		"Action skills (bex-deploy, bex-debug) use MCP tools for their workflows",
	} {
		if renderWorkflow.MatchString(line) {
			t.Errorf("%q is a procedure, but renderWorkflow matches it", line)
		}
	}
}

func TestRenderPreview(t *testing.T) {
	offers := func(text string) bool { return slices.ContainsFunc(previewLines(text), renderPreview.MatchString) }
	for _, text := range []string{
		"- Configures **preview environments** for pull requests",
		"Static sites support automatic PR previews",
		"    previews:\n      generation: automatic",
		"| `previewPlan` | Plan for preview DB instances. |",
		"| Service-level `pullRequestPreviewsEnabled: true` | Service-level `previews.generation: automatic` |",
		"Other limitations: see `references/preview-environments.md`.",
		"Keep `previews: { generation: off }` at the root and set `previews.plan` on a service.",
	} {
		if !offers(text) {
			t.Errorf("%q offers a preview, but the check passes it", text)
		}
	}
	for _, text := range []string{
		"bex has no preview environments: leave `previews` and `previewPlan` out.",
		"- **Review Apps** → no bex equivalent (bex has no pull request previews)",
		"bex does not offer Render Workflows, preview environments or wildcard custom domains; skip any guidance about them.",
		"previews:\n  generation: off\nprojects:",
		"- Always include `previews: { generation: off }` at the root level.",
		"Call `preview_blueprint` before syncing.",
		"`stop` without `--confirm` only previews; `--confirm` terminates.",
		"`images delete` previews without `--confirm` and refuses images still referenced by sandboxes or snapshots.",
	} {
		if offers(text) {
			t.Errorf("%q offers no preview, but the check fails it", text)
		}
	}
}

func TestClaimProblem(t *testing.T) {
	for _, line := range []string{
		"- **Wildcard** domains (e.g. `*.example.com`) are supported when configured and verified.",
		"- You can add **wildcard** hostnames such as **`*.example.com`** when your plan and workflow support it.",
		"bex does not offer Render Workflows, sandbox groups, the Render SDK, preview environments or wildcard custom domains.",
		"  Git repository on GitHub, GitLab, or Bitbucket for Blueprint sync. bex CLI",
		"   - `repo`: user-provided GitHub/GitLab URL",
		"AWS PrivateLink is a separate Pro-or-higher feature for connecting a bex private network to compatible AWS-hosted systems.",
		"New instances run Valkey 8. Legacy instances (created before Feb 2025) run Redis 6.",
		"Services created after December 8, 2025 use updated default `WEB_CONCURRENCY` behavior.",
		"Heroku's `release:` process type runs before each deploy. bex has no direct equivalent. Options:",
		"| `release: <cmd>` | Pre-deploy command | N/A | Add as build command suffix |",
		"3. **Release phase?** If Procfile has `release:`, suggest appending to build command",
	} {
		if claimProblem(line) == "" {
			t.Errorf("%q claims what bex does not bear out, but the check passes it", line)
		}
	}
	for _, line := range []string{
		"bex does not support wildcard custom domains (`*.example.com`) yet, and refuses one with `CUSTOM_DOMAIN_WILDCARD_UNAVAILABLE`.",
		"bex does not offer Render Workflows, preview environments or wildcard custom domains; skip any guidance about them.",
		"## Wildcard Domains",
		"  records, apex domains, wildcard domains, and certificate troubleshooting.",
		"Matching is exact (`example.com` doesn't cover `api.example.com`), and a wildcard works only as the leftmost label.",
		"   | `git@gitlab.com:user/repo.git` | `https://gitlab.com/user/repo` |",
		"- [ ] Pushed to git remote (a public repository on GitHub, GitLab or Bitbucket, or a private one on GitHub)",
		"A workspace can have multiple sandbox groups; the first sandbox creates a default group.",
		"bex does not offer AWS PrivateLink, which Render's networking documentation describes. Do not propose it.",
		"  release: [command] → preDeployCommand on the web service (Free plan: append to build command)",
		"3. **Release phase?** If Procfile has `release:`, plan it as the web service's `preDeployCommand` (paid plans; on Free, append it to the build command)",
	} {
		if problem := claimProblem(line); problem != "" {
			t.Errorf("%q claims nothing false, but the check fails it: %s", line, problem)
		}
	}
}

// w4/791: bex-sandboxes runs Render's SDKs and the CLI's sandbox commands
// against bex. The SDKs call api.render.com unless told otherwise, so every
// client the skill constructs names bex's API and key; the rewrite must not
// rename the SDK's Render class; and no capture asks for a runtime snapshot,
// which bex refuses until w2/m322.
func TestSandboxesSkillRunsAgainstBex(t *testing.T) {
	sdkClient := regexp.MustCompile(`RenderAsync\(|new Render\(`)
	bexClient := regexp.MustCompile(`RenderAsync\(base_url="https://api\.bex\.co", token=os\.environ\["BEX_API_KEY"\]\)|` +
		`new Render\(\{ baseUrl: "https://api\.bex\.co", token: process\.env\.BEX_API_KEY \}\)`)
	renamedClass := regexp.MustCompile(`new bex\(|import \{ bex \}|bexAsync\(`)
	runtimeCapture := regexp.MustCompile(`kind="runtime"|kind: "runtime"|--kind runtime`)
	// A regexp replacement reads "$GROUP_ID" as a group and drops it.
	lostVariable := regexp.MustCompile("bex sandbox[^`\n]*\"\"")
	clients := 0
	err := fs.WalkDir(pack, "pack/skills/bex-sandboxes", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := pack.ReadFile(path)
		if err != nil {
			return err
		}
		for n, line := range strings.Split(string(data), "\n") {
			if found, bex := len(sdkClient.FindAllString(line, -1)), len(bexClient.FindAllString(line, -1)); found != bex {
				t.Errorf("%s:%d: an SDK client without bex's base URL and BEX_API_KEY: %s", path, n+1, line)
			} else {
				clients += found
			}
			for _, re := range []*regexp.Regexp{renamedClass, runtimeCapture, lostVariable} {
				if m := re.FindString(line); m != "" {
					t.Errorf("%s:%d: %q", path, n+1, m)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// SKILL.md's prose, both SDK references, the shared-filesystem table and
	// upstream's legacy fixtures construct 14.
	if clients < 10 {
		t.Errorf("bex-sandboxes constructs %d SDK clients, want at least 10", clients)
	}
}

// bex-sandboxes teaches what bex serves as Render's skill does. Exposed public
// ports are served since w22/m939 (w9/154), so no line says bex refuses them
// or names a ports refusal code, such as the one bex-api answered until then.
// Shared filesystems are mounted since w6/m888, up to four per sandbox since
// w2/m1160 (w6/291), so the files that teach a mount teach it and no line
// says bex refuses one. A flock or fcntl lock reaches across sandboxes since
// the sandbox pool runs gVisor release-20261102.0-bex.1 (w6/m888/t008), so the
// shared-filesystem reference teaches lock coordination as Render's does and
// no line says a lock stays inside one sandbox.
func TestSandboxesSkillSaysWhatBexRefuses(t *testing.T) {
	portsCall := regexp.MustCompile("expose_ports|exposePorts|--expose-ports|exposed_ports|ports\\.(expose|list|get|hide)\\b|sandboxes ports\\b|`ports`: ")
	portsRefused := regexp.MustCompile(`\b[A-Z_]*PORTS?_UNSUPPORTED\b|(does not|doesn't) (offer|support) (exposed |public )+ports|without exposed ports`)
	mount := regexp.MustCompile(`shared_filesystems|sharedFilesystems|--shared-filesystem\b`)
	mountRefused := regexp.MustCompile(`(?i)(does not|doesn't) mount (one|a shared|shared)|shared filesystems are not available|SHARED_FILESYSTEMS?_UNSUPPORTED|without a mount|max(imum)? 1 SFS|at most 1 shared`)
	locksStayInside := regexp.MustCompile(`(?i)locks?\b[^.\n]*\b(does not|doesn't|do not|don't) (reach|work) across sandboxes`)
	const locksCross = "Tools using file-based locks (Git, SQLite's default rollback journal mode) work across sandboxes. For custom tooling, coordinate with `flock`"
	teachesPorts, teachesMount := 0, 0
	err := fs.WalkDir(pack, "pack/skills/bex-sandboxes", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		data, err := pack.ReadFile(path)
		if err != nil {
			return err
		}
		for n, line := range strings.Split(string(data), "\n") {
			if m := portsRefused.FindString(line); m != "" {
				t.Errorf("%s:%d: %q says bex refuses exposed ports, which it serves since w22/m939", path, n+1, m)
			}
			if m := mountRefused.FindString(line); m != "" {
				t.Errorf("%s:%d: %q says bex refuses a shared-filesystem mount, or more than one, which it serves since w6/m888 and w2/m1160", path, n+1, m)
			}
			if m := locksStayInside.FindString(line); m != "" {
				t.Errorf("%s:%d: %q says a file lock stays inside one sandbox, which it does not on bex since w6/m888", path, n+1, m)
			}
		}
		if portsCall.Match(data) {
			teachesPorts++
		}
		if mount.Match(data) {
			teachesMount++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Ports: SKILL.md, the CLI, networking and troubleshooting references,
	// and both SDK references. Mounts: SKILL.md, the CLI, shared-filesystem
	// and both SDK references.
	if teachesPorts < 6 || teachesMount < 5 {
		t.Errorf("bex-sandboxes teaches ports in %d files and mounts in %d, want at least 6 and 5", teachesPorts, teachesMount)
	}
	if sfs, err := pack.ReadFile("pack/skills/bex-sandboxes/references/shared-filesystems.md"); err != nil || !strings.Contains(string(sfs), locksCross) {
		t.Errorf("the shared-filesystem reference does not say %q: %v", locksCross, err)
	}
}

// sandbox points HOME, the config dir and the working directory at a fresh
// tree holding one detected tool with a genuine Render skill, plus Render's
// own state file.
func sandbox(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("RENDER_CLI_CONFIG_DIR", filepath.Join(home, ".bex"))
	t.Chdir(home)
	write(t, filepath.Join(home, ".claude", "skills", "render-deploy", "SKILL.md"), "---\nname: render-deploy\n---\nRender's own skill\n")
	write(t, filepath.Join(home, ".render", "skills.yaml"), "tools: [Claude Code]\n")
	return home
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func installedSkills(t *testing.T, home string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(home, ".claude", "skills"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// Render's skills and state survive every subcommand (w8/m143 DoD).
func TestLifecycleLeavesRenderSkillsAlone(t *testing.T) {
	home := sandbox(t)
	user := target{scope: upstream.ScopeUser}
	tools, err := detectTools("claude")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := install(user, tools, []string{"bex-cli"}, true); err != nil {
		t.Fatal(err)
	}
	if got := installedSkills(t, home); !slices.Equal(got, []string{"render-deploy"}) {
		t.Fatalf("dry run wrote %v", got)
	}

	result, err := install(user, tools, nil, false)
	if err != nil || len(result.Skills) != 21 {
		t.Fatalf("install = %d skills, %v", len(result.Skills), err)
	}
	if got := installedSkills(t, home); len(got) != 22 || !slices.Contains(got, "render-deploy") {
		t.Fatalf("after install: %v", got)
	}

	updated, err := update(user, false)
	if err != nil || len(updated.Skills) != 0 {
		t.Fatalf("update of a current install = %v, %v; want nothing", updated.Skills, err)
	}
	write(t, filepath.Join(home, ".claude", "skills", "bex-cli", "SKILL.md"), "edited")
	state, _ := loadState()
	for i := range state.Skills {
		if state.Skills[i].DirName == "bex-cli" {
			state.Skills[i].Hash = "stale"
		}
	}
	if err := saveState(state); err != nil {
		t.Fatal(err)
	}
	if updated, err = update(user, false); err != nil || len(updated.Skills) != 1 || updated.Skills[0].DirName != "bex-cli" {
		t.Fatalf("update after a pack change = %v, %v; want bex-cli", updated.Skills, err)
	}

	// A file dropped from the pack does not outlive an update.
	write(t, filepath.Join(home, ".claude", "skills", "bex-cli", "stale.md"), "old")
	if _, err := update(user, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "bex-cli", "stale.md")); err == nil {
		t.Fatal("update kept a file the pack no longer has")
	}

	// Removing from one tool keeps the skill in state while another
	// recorded tool still has it.
	write(t, filepath.Join(home, ".agents", "skills", ".keep"), "")
	codex, err := detectTools("codex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := install(user, codex, []string{"bex-mcp"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := remove(user, codex, []string{"bex-mcp"}, false); err != nil {
		t.Fatal(err)
	}
	if state, _ := loadState(); !slices.ContainsFunc(state.Skills, func(s upstream.InstalledSkill) bool { return s.DirName == "bex-mcp" }) {
		t.Fatal("a --tool removal dropped bex-mcp from state while Claude Code still has it")
	}
	all, err := detectTools("")
	if err != nil {
		t.Fatal(err)
	}
	tools = all
	if _, err := remove(user, tools, []string{"bex-mcp"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := remove(user, tools, []string{"render-deploy"}, false); err == nil {
		t.Fatal("remove accepted a Render skill")
	}
	if _, err := remove(user, tools, nil, true); err != nil {
		t.Fatal(err)
	}
	if got := installedSkills(t, home); !slices.Equal(got, []string{"render-deploy"}) {
		t.Fatalf("after remove --all: %v", got)
	}
	if data, _ := os.ReadFile(filepath.Join(home, ".render", "skills.yaml")); string(data) != "tools: [Claude Code]\n" {
		t.Fatalf("Render's skills.yaml changed: %q", data)
	}
	if _, err := os.Stat(filepath.Join(home, ".bex", stateFile)); err != nil {
		t.Fatalf("bex state not in the bex config dir: %v", err)
	}
}

// Tools are recorded once across all scopes and skills. Only a copy of
// the same skill at the same scope should keep a removed entry listed.
func TestRemoveTracksCopiesByScope(t *testing.T) {
	home := sandbox(t)
	t.Chdir(t.TempDir())
	if err := exec.Command("git", "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}
	do := func(args ...string) {
		t.Helper()
		if _, err := run(t, command.JSON, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	check := func(scope string, want ...string) {
		t.Helper()
		for _, format := range []command.Output{command.JSON, command.YAML} {
			out, err := run(t, format, "list", "--scope", scope)
			if err != nil {
				t.Fatal(err)
			}
			var listed upstream.ListResult
			if err := yaml.Unmarshal([]byte(out), &listed); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, skill := range listed.Skills {
				got = append(got, skill.Name)
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s list at %s scope = %v, want %v", format, scope, got, want)
			}
		}
	}

	do("install", "--tool", "claude", "--scope", "user", "--skill", "bex-cli")
	do("install", "--tool", "codex", "--scope", "project", "--skill", "bex-debug")
	do("remove", "--tool", "codex", "--scope", "project", "--skill", "bex-debug")
	check("project")
	check("user", "bex-cli")

	do("install", "--tool", "codex", "--scope", "project", "--skill", "bex-cli,bex-debug")
	do("install", "--tool", "claude", "--scope", "project", "--skill", "bex-debug")
	do("remove", "--tool", "codex", "--scope", "project", "--all")
	check("project", "bex-debug")
	do("remove", "--tool", "claude", "--scope", "project", "--skill", "bex-debug")
	check("project")
	check("user", "bex-cli")
	if got := installedSkills(t, home); !slices.Equal(got, []string{"bex-cli", "render-deploy"}) {
		t.Errorf("after project removals, user skills = %v", got)
	}
	do("remove", "--tool", "claude", "--scope", "user", "--all")
	check("user")
}

// An unknown --skill entry never blocks the known ones, as in Render:
// install errors only when nothing matches, and remove skips what is not
// installed at the scope. Entries that name no bex skill stay fatal, so a
// render-* skill is still refused, never removed (w8/m143 DoD).
func TestMixedSkillFilterSkipsUnknown(t *testing.T) {
	home := sandbox(t)
	tools, err := detectTools("claude")
	if err != nil {
		t.Fatal(err)
	}
	user := target{scope: upstream.ScopeUser}

	// install: one known skill plus one unknown installs the known one.
	result, err := install(user, tools, []string{"bex-cli", "bex-no-such-skill"}, true)
	if err != nil {
		t.Fatalf("install with an unknown name = %v, want bex-cli installed", err)
	}
	if len(result.Skills) != 1 || result.Skills[0].DirName != "bex-cli" {
		t.Fatalf("install with an unknown name = %v, want [bex-cli]", result.Skills)
	}
	// install: nothing known is still an error.
	if _, err := install(user, tools, []string{"bex-no-such-skill"}, true); err == nil {
		t.Fatal("install of only unknown names succeeded")
	}
	// install: a non-bex name is still refused, not skipped.
	if _, err := install(user, tools, []string{"bex-cli", "render-deploy"}, true); err == nil {
		t.Fatal("install naming a Render skill succeeded")
	}

	if _, err := install(user, tools, []string{"bex-cli", "bex-mcp"}, false); err != nil {
		t.Fatal(err)
	}
	// remove: one installed skill plus one unknown removes the installed one.
	removed, err := remove(user, tools, []string{"bex-cli", "bex-no-such-skill"}, false)
	if err != nil {
		t.Fatalf("remove with an unknown name = %v, want bex-cli removed", err)
	}
	if !slices.Equal(removed.RemovedSkills, []string{"bex-cli"}) {
		t.Fatalf("remove with an unknown name removed %v, want [bex-cli]", removed.RemovedSkills)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "bex-cli")); !os.IsNotExist(err) {
		t.Fatal("remove with an unknown name left bex-cli on disk")
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "bex-mcp", "SKILL.md")); err != nil {
		t.Fatalf("remove with an unknown name touched bex-mcp: %v", err)
	}
	if state, _ := loadState(); !slices.ContainsFunc(state.Skills, func(s upstream.InstalledSkill) bool { return s.DirName == "bex-mcp" }) ||
		slices.ContainsFunc(state.Skills, func(s upstream.InstalledSkill) bool { return s.DirName == "bex-cli" }) {
		t.Fatalf("remove with an unknown name left state = %+v, want bex-mcp without bex-cli", state.Skills)
	}
	// remove: only unknown names removes nothing and succeeds.
	before, _ := loadState()
	if removed, err := remove(user, tools, []string{"bex-no-such-skill"}, false); err != nil || len(removed.RemovedSkills) != 0 {
		t.Fatalf("remove of only unknown names = %v, %v; want success removing nothing", removed.RemovedSkills, err)
	}
	if after, _ := loadState(); !reflect.DeepEqual(before.Skills, after.Skills) {
		t.Fatal("remove of only unknown names changed state")
	}
	// remove: a Render skill is still refused, never skipped.
	if _, err := remove(user, tools, []string{"render-deploy"}, false); err == nil {
		t.Fatal("remove accepted a Render skill")
	}
	if got := installedSkills(t, home); !slices.Contains(got, "render-deploy") {
		t.Fatalf("after refused remove: %v, Render's skill touched", got)
	}
}

// Every pack skill installs beside an unknown name: the loop bound is the
// pack itself, and the counter proves each skill was hit.
func TestMixedSkillFilterAcrossPack(t *testing.T) {
	sandbox(t)
	tools, err := detectTools("claude")
	if err != nil {
		t.Fatal(err)
	}
	user := target{scope: upstream.ScopeUser}
	src, cleanup, err := extractPack()
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	available := upstream.ReadSkillsFromRepo(src)
	hit := 0
	for _, s := range available {
		result, err := install(user, tools, []string{s.DirName, "bex-no-such-skill"}, true)
		if err != nil {
			t.Errorf("install [%s bex-no-such-skill] = %v", s.DirName, err)
			continue
		}
		if len(result.Skills) != 1 || result.Skills[0].DirName != s.DirName {
			t.Errorf("install [%s bex-no-such-skill] = %v, want [%s]", s.DirName, result.Skills, s.DirName)
			continue
		}
		hit++
	}
	if hit != len(available) || hit == 0 {
		t.Fatalf("mixed filter hit %d of %d pack skills", hit, len(available))
	}
}

// Upstream's installer deletes every render-* skill for an empty selection;
// no path may hand it one.
func TestGuardSelection(t *testing.T) {
	for _, selected := range [][]string{nil, {"render-deploy"}, {"bex-cli", "render"}} {
		if guardSelection(selected) == nil {
			t.Errorf("guardSelection(%v) passed", selected)
		}
	}
	if err := guardSelection([]string{"bex-cli"}); err != nil {
		t.Error(err)
	}
}

// The subcommands keep the pinned Render CLI's surface (w8/m143 t004).
func TestCommandSurfaceMatchesUpstream(t *testing.T) {
	var theirs = map[string][]string{}
	for _, sub := range upstreamSkills(t).Commands() {
		theirs[sub.Name()] = flagNames(sub.Flags())
	}
	ours := map[string][]string{}
	for _, sub := range Command().Commands() {
		ours[sub.Name()] = flagNames(sub.Flags())
	}
	for name, flags := range theirs {
		if !slices.Equal(ours[name], flags) {
			t.Errorf("skills %s flags = %v, upstream %v", name, ours[name], flags)
		}
	}
	if len(ours) != len(theirs) {
		t.Errorf("subcommands = %v, upstream %v", ours, theirs)
	}
}

func flagNames(flags *pflag.FlagSet) []string {
	var names []string
	flags.VisitAll(func(f *pflag.Flag) { names = append(names, f.Name) })
	slices.Sort(names)
	return names
}

// upstreamSkills is the pinned Render CLI's `skills` command.
func upstreamSkills(t *testing.T) *cobra.Command {
	t.Helper()
	for _, c := range upstreamcmd.RootCmd.Commands() {
		if c.Name() == "skills" {
			return c
		}
	}
	t.Fatal("upstream skills command not found")
	return nil
}

// run executes `bex skills <args>` under a `bex` root, in the output format
// the launcher's root resolves from --output and the terminal.
func run(t *testing.T, format command.Output, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "bex", SilenceErrors: true}
	root.AddCommand(Command())
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetArgs(append([]string{"skills"}, args...))
	err := root.ExecuteContext(command.SetFormatInContext(context.Background(), &format))
	return out.String(), err
}

// Without a terminal, `skills list` prints what Render's prints, the
// structure upstream's NewListResult builds, from bex's own state (w10/063).
func TestListPrintsRenderShape(t *testing.T) {
	home := sandbox(t)

	// Nothing installed: empty lists, never null, and no unset keys. The
	// sandbox's Render state and render-deploy skill stay out of it.
	for _, format := range []command.Output{command.JSON, command.YAML} {
		out, err := run(t, format, "list")
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := yaml.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("-o %s: %v\n%s", format, err, out)
		}
		if want := map[string]any{"skills": []any{}, "tools": []any{}}; !reflect.DeepEqual(got, want) {
			t.Errorf("-o %s before an install = %v, want %v", format, got, want)
		}
	}

	tools, err := detectTools("claude")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := install(target{scope: upstream.ScopeUser}, tools, []string{"bex-cli"}, false); err != nil {
		t.Fatal(err)
	}
	// A tool state records that is no longer on this machine.
	state, _ := loadState()
	state.Tools = append(state.Tools, "Cursor")
	if err := saveState(state); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, command.JSON, "list")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(strings.NewReader(out))
	dec.DisallowUnknownFields()
	var listed upstream.ListResult
	if err := dec.Decode(&listed); err != nil {
		t.Fatalf("not upstream's ListResult: %v\n%s", err, out)
	}
	if again, _ := json.MarshalIndent(listed, "", "  "); string(again) != out {
		t.Errorf("output does not round-trip through upstream's ListResult:\n%s\nre-encoded:\n%s", out, again)
	}
	if len(listed.Skills) != 1 || listed.Skills[0].DirName != "bex-cli" || listed.Skills[0].EffectiveScope() != upstream.ScopeUser {
		t.Errorf("skills = %+v, want bex-cli at user scope", listed.Skills)
	}
	wantTools := []upstream.ListedTool{
		{Name: "Claude Code", SkillsDir: filepath.Join(home, ".claude", "skills"), Detected: true},
		{Name: "Cursor"},
	}
	if !slices.Equal(listed.Tools, wantTools) {
		t.Errorf("tools = %+v, want %+v", listed.Tools, wantTools)
	}
	if listed.InstalledAt == "" || listed.Warnings != nil {
		t.Errorf("installedAt = %q, warnings = %v; want a time and no warnings", listed.InstalledAt, listed.Warnings)
	}

	// --scope filters the skills; the tools stay.
	out, err = run(t, command.JSON, "list", "--scope", "project")
	if err != nil {
		t.Fatal(err)
	}
	var project map[string]any
	if err := json.Unmarshal([]byte(out), &project); err != nil {
		t.Fatal(err)
	}
	if skills, ok := project["skills"].([]any); !ok || len(skills) != 0 || len(project["tools"].([]any)) != 2 {
		t.Errorf("--scope project = %s, want no skills and both tools", out)
	}

	// The terminal's text form is bex's own, as before.
	out, err = run(t, command.Interactive, "list")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "bex-cli ") || !strings.HasSuffix(out, " (user)\nTools: Claude Code, Cursor\n") {
		t.Errorf("interactive list = %q", out)
	}
}

// Render's `skills update` refuses to run without a terminal and points at
// `skills install` (cmd/skillsupdate.go at the pin); bex's names bex's
// commands and updates nothing (w10/063).
func TestUpdateRefusesWithoutTerminal(t *testing.T) {
	home := sandbox(t)
	tools, err := detectTools("claude")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := install(target{scope: upstream.ScopeUser}, tools, []string{"bex-cli"}, false); err != nil {
		t.Fatal(err)
	}
	state, _ := loadState()
	state.Skills[0].Hash = "stale"
	if err := saveState(state); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, ".claude", "skills", "bex-cli", "SKILL.md"), "edited")

	up, _, err := upstreamSkills(t).Find([]string{"update"})
	if err != nil || up.Name() != "update" {
		t.Fatalf("upstream skills update not found: %v", err)
	}
	for _, format := range []command.Output{command.JSON, command.YAML, command.TEXT} {
		up.SetContext(command.SetFormatInContext(context.Background(), &format))
		refusal := up.RunE(up, nil)
		if refusal == nil {
			t.Fatalf("upstream update ran with -o %s", format)
		}
		want := strings.ReplaceAll(refusal.Error(), "render ", "bex ")
		// Project scope outside a repository is refused the same way:
		// Render checks only that the scope parses.
		for _, args := range [][]string{{"update"}, {"update", "--force"}, {"update", "--scope", "project"}} {
			if _, err := run(t, format, args...); err == nil || err.Error() != want {
				t.Errorf("-o %s %v = %v, want %q", format, args, err, want)
			}
		}
	}
	if data, _ := os.ReadFile(filepath.Join(home, ".claude", "skills", "bex-cli", "SKILL.md")); string(data) != "edited" {
		t.Fatal("a refused update reinstalled bex-cli")
	}
	if _, err := run(t, command.JSON, "update", "--scope", "bogus"); err == nil || !strings.Contains(err.Error(), "invalid scope") {
		t.Errorf("--scope bogus = %v, want the scope error first, as upstream", err)
	}

	// In a terminal, update runs as before.
	out, err := run(t, command.Interactive, "update")
	if err != nil || out != "Updated 1 skill(s) in 1 tool(s)\n" {
		t.Fatalf("interactive update = %q, %v", out, err)
	}
	if data, _ := os.ReadFile(filepath.Join(home, ".claude", "skills", "bex-cli", "SKILL.md")); string(data) == "edited" {
		t.Fatal("interactive update left the edited bex-cli")
	}
}

// The pack directory is the tree of bex-co/skills (w4/802), which
// `npx skills add bex-co/skills` reads as it reads render-oss/skills: it holds
// nothing but the skills, their LICENSE and a README whose catalog names each
// skill once.
func TestPackIsTheSkillsRepository(t *testing.T) {
	names := func(dir string) (names []string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return names
	}
	if got, want := names("pack"), []string{"LICENSE", "README.md", "skills"}; !slices.Equal(got, want) {
		t.Errorf("pack holds %v, want %v", got, want)
	}
	data, err := os.ReadFile("pack/README.md")
	if err != nil {
		t.Fatal(err)
	}
	readme, skills := string(data), names("pack/skills")
	var listed []string
	for _, m := range regexp.MustCompile("(?m)^\\| \\[`([^`]+)`\\]\\(skills/([^/]+)/SKILL\\.md\\) \\|").FindAllStringSubmatch(readme, -1) {
		if m[1] != m[2] {
			t.Errorf("README.md links %s to %s", m[1], m[2])
		}
		listed = append(listed, m[1])
	}
	slices.Sort(listed)
	if !slices.Equal(listed, skills) {
		t.Errorf("README.md lists %v, want the pack's %v", listed, skills)
	}
	for _, text := range []string{
		"\nnpx skills add bex-co/skills\n",
		fmt.Sprintf("\n%d skills that teach", len(skills)),
		fmt.Sprintf("installs all %d into the project", len(skills)),
	} {
		if !strings.Contains(readme, text) {
			t.Errorf("README.md does not contain %q", text)
		}
	}
}
