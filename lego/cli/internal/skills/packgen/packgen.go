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

// Package packgen derives bex's agent skills pack from Render's MIT-licensed
// render-oss/skills (w8/m143). Render's skills teach an agent to operate
// Render: the `render` CLI, mcp.render.com and dashboard.render.com. The pack
// keeps their guidance, which describes behavior bex implements, and points
// every operating step at bex instead.
package packgen

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// UpstreamCommit is the render-oss/skills commit the pack is derived from.
const UpstreamCommit = "89b397b"

// droppedSkills are bex non-goals: Render Workflows (.pm/DO_NOT_DO.md).
var droppedSkills = map[string]bool{"render-workflows": true}

// droppedFiles are references to a bex non-goal in a skill the pack keeps:
// preview environments (.pm/DO_NOT_DO.md, w4/807).
var droppedFiles = map[string]bool{"render-blueprints/references/preview-environments.md": true}

//go:embed overrides
var overrides embed.FS

// sharedBlocks are upstream's marked shared sections, replaced whole by bex's
// text: they carry the access and documentation workflows, where bex differs
// (its own OAuth sign-in, API keys, and CLI and MCP docs).
var sharedBlocks = []string{"bex-access", "documentation-retrieval"}

// fileOverrides replace an upstream file whose content is about operating
// Render's MCP server, which bex authenticates differently.
var fileOverrides = map[string]string{
	"render-mcp/SKILL.md":                      "bex-mcp/SKILL.md",
	"render-mcp/references/troubleshooting.md": "bex-mcp/references/troubleshooting.md",
}

// filePatches correct, after the rewrite, guidance where bex deliberately
// differs from Render (ADR018): bex refuses wildcard custom domains until
// w4/m326's ACME delegation zone exists, offers no preview environments
// (.pm/DO_NOT_DO.md) and connects no GitLab or Bitbucket account. Upstream's
// CAA records for Let's Encrypt and Google Trust Services stay: bex issues
// from both, as Render does (ADR005 § Two certificate authorities, w21/m618).
var filePatches = map[string][]rule{
	"render-domains/SKILL.md": {
		r(`(?s)## Wildcard Domains\n.*?\n## CAA Records`, "## Wildcard Domains\n\n"+noWildcardDomains+"\n\n## CAA Records"),
		r(`- Setting up a \*\*wildcard domain\*\* \(`+"`"+`\*\.example\.com`+"`"+`\)\n`, ""),
		r(`\| Cloudflare proxy \+ wildcard without root domain \|[^\n]*\n`, ""),
		// bex names a CAA refusal and the values to add (w21/m618).
		r(`Without these, TLS certificate issuance fails silently\.`,
			"Without these, no certificate is issued, and the domain's `certificateReason` names the records to add."),
	},
	"render-cli/SKILL.md": {
		// The CI example's Deploy step is upstream's, with the name rules
		// applied: one BEX_API_KEY secret sent as the bearer, as Render's
		// RENDER_API_KEY is (w7/m426). Only the secret holding the service ID
		// needs a bex name.
		r(`secrets\.RENDER_SERVICE_ID\b`, "secrets.BEX_SERVICE_ID"),
		r(`sudo sh /tmp/install-bex-cli\.sh`, "sudo BEX_INSTALL_DIR=/usr/local/bin sh /tmp/install-bex-cli.sh"),
		// install-bex.sh verifies the release signature with cosign >= 2.4.2,
		// which GitHub-hosted runners do not ship (w32/004). Pinned as
		// .github/workflows/cli-release.yml pins it.
		r(`(?m)^      - name: Install bex CLI\n`, "      - name: Install cosign (install-bex.sh verifies the release signature)\n"+
			"        uses: sigstore/cosign-installer@756fe2d284c7292c4e9b62c8a28f1e5629c59532 # v4.1.3\n"+
			"      - name: Install bex CLI\n"),
		r(`Disposable microVMs via`, "Disposable, isolated Linux environments via"),
	},
	// A bex sandbox is a gVisor container, not a microVM (ADR104 D5, D6).
	"render-cli/references/command-cheatsheet.md": {
		r(`For untrusted or standalone isolated microVMs \(`, "For untrusted or standalone isolated Linux environments ("),
	},
	// Render Workflows are a bex non-goal (.pm/DO_NOT_DO.md) whose skill the
	// pack drops.
	"render-deploy/SKILL.md": {
		r(`For disposable isolated Linux microVMs to run`, "For disposable, isolated Linux environments to run"),
		r(" \\(and \\*\\*`bex-workflows`\\*\\* for durable multi-step task/flow orchestration\\)", ""),
		r(`Disposable isolated microVMs for`, "Disposable, isolated Linux environments for"),
		r(`(?m)^- \*\*bex-workflows\*\* — [^\n]*\n`, ""),
	},
	// Render's logical-replication guidance (render.com/docs/postgresql-logical-replication,
	// read 2026-11-20), which upstream's Postgres skill lacks; bex enables it
	// on request the same way, for publishers (w34/m541) and subscribers (w34/m542).
	"render-postgres/SKILL.md": {
		r(`\n## Useful MCP Commands\n`, "\n"+postgresLogicalReplication+"## Useful MCP Commands\n"),
	},
	// Upstream's Quick Workflows table names two tools that neither Render's
	// MCP server nor bex's has; the rest of the skill names them right
	// (w36/042, TestPackNamesOnlyServedTools).
	"render-debug/SKILL.md": {
		// The access workflow the skill sends the agent to already falls back to
		// the CLI, so a missing MCP server is no reason to stop and ask.
		r(`If MCP isn't configured, ask whether to set it up \(preferred\) or continue with CLI\. Then proceed\.`,
			"If MCP isn't configured, continue with the CLI, which reads logs and deploy status. "+
				"Offer to set MCP up when the diagnosis needs metrics or a structured database query."),
		r("`list_postgres`", "`list_postgres_instances`"),
		r("`query_postgres`", "`query_render_postgres`"),
	},
	// Render's CLI takes `--type` app, request or build, and refuses
	// upstream's `--type deploy`. A deploy's rollout lines, from
	// `==> Deploying...` to its verdict, are app lines on Render and on bex
	// alike, so a failed rollout reads with `--type app` (w6/m1166).
	"render-debug/references/log-analysis.md": {
		r(`--type deploy\b`, "--type build"),
		r(`\*\*Get deploy logs \(build/deployment phase\):\*\*`, "**Get build logs (the build phase):**"),
		r(`(?m)^\*\*Get runtime logs \(after service starts\):\*\*$`, rolloutLogs+"\n\n**Get runtime logs (after service starts):**"),
	},
	"render-debug/references/troubleshooting.md": {r(`--type deploy\b`, "--type build")},
	"render-monitor/SKILL.md": {
		r(`--type deploy\b`, "--type build"),
		// Upstream gives CPU, memory and latency two sets of thresholds that
		// disagree. The pack keeps the one table that covers them all.
		r(`(?s)\| Metric \| Healthy \| Warning \| Critical \|\n.*?\n(\n### HTTP Latency\n)`, healthyIndicators+"\n$1"),
		r(`(?s)\| p95 Latency \| Status \|\n.*?\n(\n### Request Count\n)`, healthyIndicators+"\n$1"),
	},
	// Upstream's transfer line, "SCP with SSH or Magic-Wormhole", holds on
	// bex as written: scp and sftp reach a paid service (w6/m996), and every
	// native runtime has wormhole (w6/m549).
	"render-disks/SKILL.md": {
		// Upstream's example has no root directory; with one, the service
		// runs in it, on Render and on bex alike (w6/m558).
		r(`(?m)^Fetch the current disk documentation`, disksRootDirectory+"\n\nFetch the current disk documentation"),
	},
	// Upstream says to enter IAM access keys for ECR, which ECR refuses. What
	// Render's docs and its Add Credential dialog say is right on both
	// (render.com/docs/deploying-an-image, w27/m1136).
	"render-docker/references/registry-setup.md": {
		r(`(?m)^- \*\*Authentication:\*\* IAM user or role access keys[^\n]*\n- \*\*Important:\*\* each \*\*region\*\*[^\n]*$`, ecrCredential),
	},
	// Render Workflows are a bex non-goal (.pm/DO_NOT_DO.md) whose skill the
	// pack drops, so scheduled parallel work is a cron job feeding background
	// workers (w4/799).
	"render-cron-jobs/SKILL.md": {
		r(`how they differ from workers and workflows\.`, "how they differ from background workers."),
		r(`Choosing between \*\*cron\*\*, \*\*background worker\*\*, or \*\*workflow\*\* for`, "Choosing between a **cron job** and a **background worker** for"),
		r(`When choosing between a cron job, worker, and Workflow,`, "When choosing between a cron job and a background worker,"),
		r(`(?m)^## Cron vs Worker vs Workflow$`, "## Cron vs Worker"),
		r(`\| \*\*Cron Job \+ Workflow\*\* \|[^\n]*`,
			"| **Cron Job + Background Worker** | Cron enqueues the work on a schedule; worker instances consume the queue in parallel (bex does not offer Render Workflows) |"),
		r(`- \*\*bex-workflows\*\* — [^\n]*\n`, ""),
		r("Full `render\\.yaml` schema, previews, common mistakes", "Full `render.yaml` schema, common mistakes"),
		r(`\),\n  durable multi-step or on-demand jobs \(use bex-workflows\), or crontab\n  setup`, ")\n  or crontab setup"),
	},
	// Distributed and bursty work that upstream sends to a Workflow runs on
	// background workers, scaled out or autoscaled (w4/803).
	"render-background-workers/SKILL.md": {
		r(`Choosing between a \*\*worker\*\*, \*\*Cron Job\*\*, or \*\*Workflow\*\* for`, "Choosing between a **worker** and a **Cron Job** for"),
		r(`When choosing between a worker, cron job, and Workflow,`, "When choosing between a worker and a cron job,"),
		r(`(?m)^## Worker vs Cron vs Workflow$`, "## Worker vs Cron"),
		r(`\| Distributed parallel compute \| \*\*Workflow\*\* \|[^\n]*`,
			"| Distributed parallel compute | **Background Worker** | Several instances consume one queue in parallel; fan-out patterns |"),
		r(`\| High-volume or bursty jobs \| \*\*Workflow\*\* \|[^\n]*`,
			"| High-volume or bursty jobs | **Background Worker** | Autoscale the instances on CPU or memory (Pro workspace or higher); bex does not offer Render Workflows |"),
		r(`, durable multi-step\n  pipelines or on-demand tasks \(use bex-workflows\), or internal HTTP`, " or internal HTTP"),
	},
	"render-scaling/SKILL.md": {
		r(`\(disks, static sites, cron/workflows, 100-instance cap\)`, "(disks, static sites, cron jobs, 100-instance cap)"),
		r(`\| \*\*Cron jobs & Workflows\*\* \|`, "| **Cron jobs** |"),
		r(" Preview behavior for scaling is detailed in `references/autoscaling-guide\\.md`\\.", ""),
		r(`min/max, mistakes, previews \|`, "min/max, mistakes |"),
	},
	"render-networking/SKILL.md": {
		// bex has no AWS PrivateLink (ADR018 metrics, w7/071).
		r(` or \*\*AWS PrivateLink\*\* for private egress/ingress patterns`, ""),
		r(`Background workers, cron jobs, and workflow runs can initiate`, "Background workers and cron jobs can initiate"),
	},
	"render-sandboxes/SKILL.md":                                 sandboxesSkill,
	"render-sandboxes/references/sdk-python.md":                 sandboxesSDKPython,
	"render-sandboxes/references/sdk-typescript.md":             sandboxesSDKTypeScript,
	"render-sandboxes/references/cli.md":                        sandboxesCLI,
	"render-sandboxes/references/troubleshooting.md":            sandboxesTroubleshooting,
	"render-sandboxes/references/snapshots.md":                  sandboxesSnapshots,
	"render-sandboxes/references/credential-brokering.md":       sandboxesCredentials,
	"render-sandboxes/references/networking-and-security.md":    sandboxesNetworking,
	"render-sandboxes/references/shared-filesystems.md":         sandboxesSharedFilesystems,
	"render-sandboxes/references/plans-and-limits.md":           sandboxesPlans,
	"render-sandboxes/references/custom-images.md":              sandboxesImages,
	"render-sandboxes/fixtures/legacy-python/sandbox_runner.py": sandboxesLegacyPython,
	"render-sandboxes/fixtures/legacy-ts/runner.ts":             sandboxesLegacyTypeScript,
	"render-deploy/references/blueprints.md":                    approvalSyncID,
	"render-blueprints/references/blueprints.md":                approvalSyncID,
	"render-migrate-from-heroku/references/blueprints.md":       approvalSyncID,
	"render-migrate-from-heroku/references/service-mapping.md": {
		r(`- \*\*Heroku Pipelines\*\* → [^\n]*`, "- **Heroku Pipelines** → separate bex services or projects per stage, promoted manually (bex has no preview environments)"),
		r(`- \*\*Review Apps\*\* → [^\n]*`, "- **Review Apps** → no bex equivalent (bex has no pull request previews)"),
		// tiers.Postgres's blueprintStorageGB for basic-1gb (w3-routine/294).
		r(`bex uses a default disk size`, "bex then makes a 15 GB disk"),
	},
	// bex has no preview environments or service previews (.pm/DO_NOT_DO.md)
	// and refuses a Blueprint that turns them on, so the pack offers neither:
	// it says so where an agent would configure them, and keeps the top-level
	// opt-out bex accepts (w4/807).
	"render-blueprints/SKILL.md": {
		r(`Git repository on GitHub, GitLab, or Bitbucket for Blueprint sync\.`, "For Blueprint sync, "+gitRepoHosts+"."),
		r(`configure preview environments, `, ""),
		r(`envVarGroups, previews, projects,`, "envVarGroups, projects,"),
		r(`\*\*projects/environments\*\*, \*\*previews\*\*, `, "**projects/environments**, "),
		r(`- Configures \*\*preview environments\*\* for pull requests\n`, ""),
		r("\\| `previews` \\| Defaults for PR preview environments \\|\n\n", "\n"+blueprintsNoPreviews+"\n\n"),
		r(`(?s)## Preview Environments\n.*?\n(## Immutable Fields)`, "$1"),
		r("; compute-service `previews\\.plan`; Key Value/Postgres `previewPlan` \\|", " |"),
		r(", `autoDeploy` \\(use `autoDeployTrigger`\\), `previewsEnabled`, and `pullRequestPreviewsEnabled`\\. Use the appropriate [^\n]*",
			", and `autoDeploy` (use `autoDeployTrigger`)."),
		r(`projects, previews, scaling,`, "projects, scaling,"),
		r("\\| Branch \\+ previews, `buildFilter`, replicas, duplicates, preview plans, wiring mistakes \\|",
			"| Render settings bex refuses, `buildFilter`, replicas, duplicates, wiring mistakes |"),
		r("\\| `references/preview-environments\\.md` \\|[^\n]*\n", ""),
		// Current models over-apply a rule in capitals, so the pack says these
		// plainly, with the reason (w36/042): here, in render-deploy's two port
		// references and in render-migrate-from-heroku.
		r(`\*\*CRITICAL:\*\* (Some fields cannot change)`, "$1"),
	},
	"render-blueprints/references/field-reference.md": {
		r("Pair with `wiring-patterns\\.md`, `common-mistakes\\.md`, and `preview-environments\\.md`\\.", "Pair with `wiring-patterns.md` and `common-mistakes.md`."),
		r(`(?m)^(- \*\*Required vs optional\*\*[^\n]*\n)`, "${1}"+fieldsNoPreviews+"\n"),
		r("(?m)^\\| `preview(s|Plan|DiskSizeGB)` \\|[^\n]*\n", ""),
		r(`(?s)## previews \(top-level\)\n.*?\n---\n\n`, ""),
		r(`see limitations in preview/group docs\.`, "see limitations in group docs."),
		r(`\n\*\*Previews:\*\* [^\n]*\n`, ""),
	},
	"render-blueprints/references/common-mistakes.md": {
		r("(?s)## 1\\. Setting `branch` while using preview environments\n.*?\n---\n", mistakeTurningPreviewsOn),
		r(`(?s)## 6\. Using the wrong preview-plan field\n.*?\n---\n`, mistakeSizingPreviews),
		r("(?m)^\\| (Top|Service)-level `(pullRequestP|p)reviewsEnabled: true` \\|[^\n]*\n", ""),
		r(`rotation pain, preview breakage\.`, "and rotation pain."),
		r(`(?m)^3\. Diff previews against production wiring before merging\.\n`, ""),
	},
	"render-static-sites/SKILL.md": {
		r(`redirects, custom headers, and PR previews\.`, "redirects, and custom headers."),
		r(`- Setting up \*\*PR preview environments\*\* for a static site\n`, ""),
		r(`(?s)## PR Previews\n.*?\n(## Blueprint Configuration)`, "$1"),
		r(`(?m)^    previews:\n      generation: automatic\n`, ""),
		r("(There is no separate `type: static`\\.)", "$1\n\nbex has no pull request previews or preview environments: leave `previews` out of a static site's Blueprint entry."),
	},
	"render-web-services/SKILL.md": {
		r(`auto-deploy, PR previews, persistent disks`, "auto-deploy, persistent disks"),
		r(`- \*\*Auto-deploy\*\*, \*\*CI-gated deploys\*\*, and \*\*PR preview\*\* generation`, "- **Auto-deploy** and **CI-gated deploys**"),
		r(`(?m)^## Auto-Deploy and PR Previews$`, "## Auto-Deploy"),
		r(`- \*\*PR previews\*\* are configured under [^\n]*`, "- bex has no pull request previews or preview environments: leave a Blueprint's `previews` settings out."),
		r(`- \*\*Wildcard\*\* domains \(e\.g\. `+"`"+`\*\.example\.com`+"`"+`\) are supported when configured and verified\.`, "- "+noWildcardDomains),
		// A service's port is set only through PORT (w1/m1203).
		r(`bex sets it for you; the \*\*default is often `+"`10000`"+`\*\* and you can change the configured value in the service \*\*Settings\*\* in the Dashboard\.`,
			"bex sets it to **`10000`** by default; to serve on another port, set a `PORT` environment variable on the service. A service has no separate port setting: the API and the MCP tools refuse a `port` field, as Render's API has none."),
	},
	"render-web-services/references/custom-domains.md": {
		r(`(?s)(## Wildcard domains\n\n).*?\n(\n## TLS certificates)`, "${1}"+noWildcardDomains+"\n$2"),
	},
	"render-web-services/references/deployments.md": {
		r(`(?m)^- PR previews are configured [^\n]*\n`, ""),
	},
	"render-scaling/references/autoscaling-guide.md": {
		r(`(?s)\n## Preview environments\n.*`, ""),
	},
	"render-deploy/references/configuration-guide.md": {
		r(`(?m)^- Need preview environments\n`, ""),
		r(`Pushed to git remote \(GitHub/GitLab/Bitbucket\)`, "Pushed to git remote ("+gitRepoHosts+")"),
		r("(?m)^\\*\\*CRITICAL:\\*\\* (Web services must bind to `0\\.0\\.0\\.0:\\$PORT`)$", "$1."),
	},
	"render-deploy/references/deployment-details.md": {
		r("\\*\\*CRITICAL:\\*\\* (Web services must bind to `0\\.0\\.0\\.0:\\$PORT`) \\(NOT `localhost`\\)\\.",
			"$1, not `localhost`: health checks and requests cannot reach a server that listens only on `localhost`."),
	},
	// Upstream's create_postgres example names no version, which Render's
	// create refuses and its MCP server relays, `version is required`, as
	// bex's does (w6/424).
	"render-deploy/references/direct-creation.md": {
		r(`(?m)^create_postgres\(\n  name: "myapp-db",\n`, "create_postgres(\n  name: \"myapp-db\",\n  version: 18,\n"),
	},
	"render-env-vars/references/wiring-reference.md": {
		r(`service structure, previews, and validation`, "service structure and validation"),
	},
	// Render's own history: its older instances run Redis 6. Every bex Key Value
	// has run Valkey (keyvalue_types.go DefaultKeyValueVersion, ADR021).
	"render-keyvalue/SKILL.md": {
		r(` Legacy instances \(created before Feb 2025\) run Redis 6\.`, ""),
		r(`memory full, migration from Redis 6 \|`, "memory full |"),
	},
	"render-keyvalue/references/troubleshooting.md": {
		r(`(?s)## Legacy Redis 6 instances\n.*?\n(## Cannot downgrade a compute plan)`, "$1"),
	},
	// bex's own cutoff and rule (web_concurrency.go), not Render's December 2025.
	"render-env-vars/references/platform-variables.md": {
		r("Services created after December 8, 2025 use updated default `WEB_CONCURRENCY` behavior compared with older services\\.",
			"Web and private services created on or after October 21, 2026 (UTC) get a default `WEB_CONCURRENCY` at runtime: the plan's CPU count, rounded up. "+
				"Older services and other service types get none, and a value the service sets always wins."),
	},
	// bex runs a pre-deploy command as Render does, on paid services only
	// (settings_check.go checkPreDeployPlan), so a Heroku release phase has a
	// direct equivalent.
	"render-migrate-from-heroku/references/buildpack-mapping.md": {
		r("(?m)^\\| `release: <cmd>` \\|[^\n]*$",
			"| `release: <cmd>` | Pre-deploy command | `preDeployCommand` on a paid service | not used: see [Release Phase](#release-phase) |"),
		r(`(?s)bex has no direct equivalent\. Options:\n1\. .*?\n(\n## Static Site Detection)`, releasePhase+"\n$1"),
	},
	"render-migrate-from-heroku/SKILL.md": {
		r(`release: \[command\] → Append to build command`, "release: [command] → preDeployCommand on the web service (Free plan: append to build command)"),
		r("`repo`: user-provided GitHub/GitLab URL", "`repo`: the user's repository URL ("+gitRepoHosts+")"),
		r("\\*\\*IMPORTANT: Always use the `projects`/`environments` pattern\\.\\*\\* The YAML must start with a `projects:` key — never use flat top-level `services:` or `databases:` keys\\.",
			"Use the `projects`/`environments` pattern: start the YAML with a `projects:` key, not flat top-level `services:` or `databases:` keys."),
	},
	"render-migrate-from-heroku/references/preflight-checklist.md": {
		r("If Procfile has `release:`, suggest appending to build command", "If Procfile has `release:`, plan it as the web service's `preDeployCommand` (paid plans; on Free, append it to the build command)"),
		r(`guide the user to create a GitHub/GitLab/Bitbucket repo,`, "guide the user to create a repository ("+gitRepoHosts+"),"),
	},
	"render-migrate-from-heroku/references/blueprint-example.md": {
		r("at the root level to disable preview environments by default\\.", "at the root level (bex has no preview environments and accepts this opt-out)."),
	},
}

// noWildcardDomains is what the pack says about wildcard custom domains while
// bex-api refuses them for want of w4/m326's ACME delegation zone. m326's
// closeout drops it with the patches that use it and bex-access's mention, so
// the pack keeps Render's wildcard guidance (w4/811).
const noWildcardDomains = "bex does not support wildcard custom domains (`*.example.com`) yet, and refuses one with " +
	"`CUSTOM_DOMAIN_WILDCARD_UNAVAILABLE`. Add each subdomain as its own custom domain."

// gitRepoHosts is where bex reads a repository from: a public one on GitHub,
// GitLab or Bitbucket, as Render does (w8/344, w8/345), and a private one on
// GitHub alone, since bex connects no GitLab or Bitbucket account
// (.pm/DO_NOT_DO.md, w4/811).
const gitRepoHosts = "a public repository on GitHub, GitLab or Bitbucket, or a private one on GitHub through the workspace's GitHub connection"

// blueprintsNoPreviews is what the pack's Blueprint skill says about
// previews, under its top-level keys (w4/807).
const blueprintsNoPreviews = "bex has no preview environments and refuses a Blueprint that turns them on. " +
	"Leave Render's preview settings out of a Blueprint (`previews`, `previewPlan`, `previewDiskSizeGB`, `previewValue`, " +
	"`previewsEnabled`, `pullRequestPreviewsEnabled`); a top-level `previews: { generation: off }` is accepted and changes nothing. " +
	"In a Blueprint that turns none on, " + previewOnlyAccepted

// fieldsNoPreviews is the field reference's convention for preview fields.
const fieldsNoPreviews = "- **Previews:** bex has no preview environments and refuses a Blueprint that turns them on. " +
	"Leave out `previews`, `previewPlan` and `previewDiskSizeGB`; a top-level `previews: { generation: off }` is accepted and changes nothing. " +
	"In a Blueprint that turns none on, " + previewOnlyAccepted

// previewOnlyAccepted is what bex does with Render's preview-only fields in a
// Blueprint that turns no previews on, where Render applies them nowhere
// (w32/032, w4/810).
const previewOnlyAccepted = "`previewValue`, `previewPlan`, `previewDiskSizeGB`, `previews.plan` and `previews.numInstances` " +
	"are accepted with a warning at their line and change nothing."

// mistakeTurningPreviewsOn and mistakeSizingPreviews replace upstream's two
// preview mistakes with what a Blueprint written for Render meets on bex: a
// refusal, or for a preview size in a file that turns no previews on, a
// warning (w4/810).
const (
	mistakeTurningPreviewsOn = "## 1. Turning previews on — bex has no preview environments\n\n" +
		"**Mistake:** Keeping a Render Blueprint's `previews.generation: manual` or `automatic`, `previewsEnabled: true` or " +
		"`pullRequestPreviewsEnabled: true`, though bex has no preview environments.\n\n" +
		"**Effect:** bex refuses the Blueprint and names the field.\n\n" +
		"**Fix:** Remove the setting. A top-level `previews: { generation: off }` is accepted and changes nothing.\n\n---\n"
	mistakeSizingPreviews = "## 6. Sizing previews — bex has no preview environments\n\n" +
		"**Mistake:** Keeping a Render Blueprint's `previews.plan`, `previews.numInstances`, `previewPlan` or `previewDiskSizeGB`, " +
		"though bex has no preview environments.\n\n" +
		"**Effect:** bex has no preview environments, so in a Blueprint that turns none on it accepts the field, " +
		"warns at its line and changes nothing; beside a setting that turns previews on, bex refuses the Blueprint and names the field.\n\n" +
		"**Fix:** Remove the field.\n\n---\n"
)

// ecrCredential is what to enter for a private ECR image. A token's 12 hours
// are AWS's (docs.aws.amazon.com/AmazonECR/latest/APIReference/API_GetAuthorizationToken.html).
const ecrCredential = "- **Username:** the AWS account ID that owns the repository.\n" +
	"- **Personal Access Token:** the output of `aws ecr get-login-password`, run as an IAM user or role with " +
	"`ecr:GetAuthorizationToken` and pull permissions on the repository. ECR refuses an IAM access key ID and secret here.\n" +
	"- **Expiry:** ECR's tokens last 12 hours. Save a new one in the credential before a later deploy pulls the image.\n" +
	"- **Region:** the credential names no host, so one serves every account and region its token can read; " +
	"the image URL must match the region where the image lives."

// referencePatches correct a reference that upstream copies into several
// skills, keyed by its path inside the skill: every copy gets the same rules.
// Render Workflows are a bex non-goal (.pm/DO_NOT_DO.md), so the references
// name no Workflow and send distributed or bursty work to background workers
// (w4/803).
var referencePatches = map[string][]rule{
	"references/service-types.md": {
		r(`(?s)bex provides six public service types(.*?\n)- \*\*Workflow:\*\* [^\n]*\n`, "bex provides five public service types$1"),
		r(`bex Sandboxes are disposable Linux microVMs`, "bex Sandboxes are disposable, isolated Linux environments"),
		r(`instead of running untrusted code inside a service or workflow\.`, "instead of running untrusted code inside a service."),
		r(` On-demand or distributed tasks for which bex should manage queuing and per-run compute belong in a workflow\.`,
			" On-demand, distributed or bursty tasks belong on background workers too: enqueue them, and scale the worker out or autoscale it. "+
				"bex does not offer Render Workflows, which the fetched reference lists as a sixth type."),
		r(`Cron jobs and Workflows use invocation-based execution models\.`, "Cron jobs use an invocation-based execution model."),
	},
	"references/compute-plans.md": {
		r(`(?m)^- Workflow tasks select a compute plan [^\n]*\n`, ""),
	},
	"references/private-networking.md": {
		r(`(?m)^AWS PrivateLink is a separate Pro-or-higher feature [^\n]*$`,
			"bex does not offer AWS PrivateLink, which Render's networking documentation describes. Do not propose it."),
		r(`Workflows, background workers, and cron jobs can initiate`, "Background workers and cron jobs can initiate"),
	},
	"references/deployments.md": {
		r(`(?s)A workflow deployment has a different completion model\..*?\(https://render\.com/docs/workflows\)\.\n\n`, ""),
		r(`confirm a cron job or workflow invocation completes`, "confirm a cron job run completes"),
	},
	// bex has no preview environments (w4/807).
	"references/environment-variables.md": {
		r(`is not included in preview environments, `, ""),
	},
}

// healthyIndicators points at the monitor skill's one table of thresholds.
const healthyIndicators = "Compare the result with [Healthy Service Indicators](#healthy-service-indicators)."

// releasePhase is where a Heroku release command goes on bex.
const releasePhase = "On bex that is the pre-deploy command: set `preDeployCommand` to the release command on one service, normally the web service. " +
	"It runs after the build and before the new version takes traffic, and a failure stops the deploy and leaves the previous version live.\n\n" +
	"It needs a paid web service, private service or background worker. On a Free web service, append the command to the build command instead, " +
	"and tell the user that it then runs during the build, before the new version is known to start."

// approvalSyncID names bex's optional approve_blueprint syncId (w5/m384) in
// upstream's shared Blueprint lifecycle: approval still applies the newest
// plan, as on Render, and the reviewed plan's id only guards it.
var approvalSyncID = []rule{
	r(`Approval targets the Blueprint's newest saved sync, not a caller-specified sync ID\.`,
		"${0} bex's `approve_blueprint` also accepts the reviewed plan's `sync.id` as an optional `syncId` (a bex extension): "+
			"pass it, and bex refuses the approval when a newer plan has replaced the one the user reviewed."),
}

// postgresLogicalReplication is the pack's Logical Replication section.
const postgresLogicalReplication = "## Logical Replication\n\n" +
	"Logical replication is **off by default** and enabled on request, as on Render:\n\n" +
	"- Requires a **Pro** workspace or higher and at least **10 GB** of storage.\n" +
	"- To enable it, contact bex support with the database ID (`dpg-…`), the credential subscribers connect as (Render recommends a dedicated read-only user, not the default one), the schemas they read, and whether to publish all tables.\n" +
	"- `CREATE PUBLICATION … FOR ALL TABLES` needs a superuser, so support creates it as `bex_all_tables`. Create `CREATE PUBLICATION … FOR TABLE …` publications yourself as the database's user.\n" +
	"- Subscribers connect to the **external** URL over TLS, never the pooled URL (PgBouncer cannot carry replication). Create the subscriber's tables first: logical replication does not copy DDL.\n" +
	"- A bex Postgres can also be a **subscriber**, copying another database (on Render, bex or anywhere else) and following it until cutover. Ask support the same way, naming the credential that will create subscriptions (use the database's own user: it owns the tables the subscription writes). Then create the tables and run `CREATE SUBSCRIPTION … CONNECTION '…password=…' PUBLICATION …` as that user; sequences are not replicated, so copy them at cutover. A subscriber needs PostgreSQL 16 or later: upgrade a 13–15 database in place before you ask.\n" +
	"- **Through failovers, upgrades and recovery:** on a publisher with high availability running PostgreSQL 17 or later, create each subscription `WITH (failover = true)` (from a 17+ subscriber) so it keeps its place through a failover; on 13–16 every subscription keeps its place with no option (leave `failover` off, which a 13–16 publisher refuses), and turning logical replication on restarts the database once. A major-version upgrade is refused (`POSTGRES_UPGRADE_LOGICAL_SLOTS_BEHIND`, naming the slots) until every subscriber has caught up; from 13–16 it is accepted but drops the slots, which the answer's `upgradeNotice` names. A subscriber with high availability has an asynchronous standby, as on Render: an automatic failover can lose the changes it applied in its last seconds, which its publisher does not send again (a failover you request on a healthy primary loses nothing), so re-create a subscription over emptied tables after one when they must match the publisher exactly. A database recovered to a point in time starts with logical replication off.\n\n"

// disksRootDirectory is where the pack's disk skill puts a disk for a
// service with a root directory.
// rolloutLogs is how a deploy's rollout reads (render-debug's log analysis).
const rolloutLogs = "**Get a deploy's rollout and its verdict** (`==> Deploying...` through `==> Your service is live 🎉`, " +
	"or `==> Exited with status 1` and `==> Timed Out` for one that failed), which are app logs:\n" +
	"```bash\nbex logs -r <service-id> --type app -o json\n```\n\n" +
	"With no `--type`, a read carries the build's lines and the rollout's together."

const disksRootDirectory = "A service with a root directory (`rootDir`) runs from it: with `rootDir: backend`, mount the disk at " +
	"`/opt/render/project/src/backend/uploads` to keep what the app writes to `uploads/`. " +
	"A path under `/opt/render/project/src` outside the root directory is outside the service's own files."

// cliCommands are the CLI's top-level commands a skill names; only these turn
// `render <command>` into `bex <command>`, so prose ("render the page") stays.
const cliCommands = `blueprints|deploys|docs|ea|environments|help|jobs|keyvalues|kv-cli|login|logout|logs|pgcli|postgres|projects|psql|restart|resume|sandbox-groups|sandboxes|services|sfs|shared-filesystems|skills|ssh|suspend|whoami|workspace|workspaces`

type rule struct {
	re   *regexp.Regexp
	with string
}

func r(pattern, with string) rule { return rule{regexp.MustCompile(pattern), with} }

// endpointRules run first, in order, over every kept file.
var endpointRules = []rule{
	r(`https://mcp\.render\.com/mcp`, "https://api.bex.co/mcp"),
	r(`mcp\.render\.com(/mcp)?`, "api.bex.co/mcp"),
	r(`dashboard\.render\.com`, "dashboard.bex.co"),
	r(`api\.render\.com`, "api.bex.co"),
	r(`onrender\.com`, "onbex.co"),
	r(`https://raw\.githubusercontent\.com/render-oss/cli/(refs/heads/)?main/bin/install\.sh`, "https://raw.githubusercontent.com/bex-co/bex/main/scripts/install-bex.sh"),
	// Docs that tell the agent how to operate the platform are bex's own.
	// bex's CLI page names its install section install-bex.
	r(`https://render\.com/docs/cli(\.md)?#1-install-or-upgrade`, "https://bex.co/docs/cli#install-bex"),
	r(`https://render\.com/docs/(cli-reference|cli)(\.md)?`, "https://bex.co/docs/cli"),
	r(`https://render\.com/docs/mcp-server(\.md)?`, "https://bex.co/docs/mcp-server"),
	r(`https://render\.com/(pricing|docs/compute-plans(\.md)?)(#[a-z0-9-]+)?`, "https://bex.co/pricing"),
	r(`\[contact Render( support)?\]\(https://render\.com/contact\)`, "[contact bex support](https://bex.co)"),
	r(`- https://status\.render\.com`, "- the service's **Events** in the bex dashboard; report a suspected platform-wide issue to bex support (https://bex.co)"),
	// Render's MCP server source is Render's tool contract; bex's is the
	// tools/list its own server answers, which carries workspaceId and bex's
	// extensions.
	r(`\[([^\]]+)\]\(https://github\.com/render-oss/render-mcp-server[^)]*\)`, "$1 (`tools/list` on https://api.bex.co/mcp)"),
}

// nameRules run next, in order, with keepAsIs protected.
var nameRules = []rule{
	// The CLI and its configuration.
	r("(^|[\\s`$(|;&\"'/])render ("+cliCommands+`|--version|--help)\b`, "${1}bex $2"),
	r(`\brender CLI\b`, "bex CLI"),
	r(`brew install render\b`, "brew install bex-co/tap/bex"),
	r(`~/\.render/cli\.yaml`, "~/.bex/cli.yaml"),
	// A bex API key is sent as the bearer, as a Render API key is (w7/m426).
	r(`RENDER_API_KEY`, "BEX_API_KEY"),
	r(`RENDER_CLI_CONFIG_(PATH|DIR)`, "BEX_CLI_CONFIG_$1"),
	r(`\bRENDER_WORKSPACE\b`, "BEX_WORKSPACE"),
	// Skill identities.
	r(`\brender-([a-z]+(-[a-z]+)*)\b`, "bex-$1"),
	// The platform's name. Render's docs stay linked as the reference for
	// the behavior bex implements, under their own name.
	r(`\bRender Dashboard\b`, "bex dashboard"),
	r(`\bRender(’|')s Dashboard\b`, "the bex dashboard"),
	r(`\bRender(’|')s\b`, "bex${1}s"),
	r(`\bRender\b`, "bex"),
	// The pinned Render CLI's version floors (v2.x) read as "your bex v0.x is
	// too old" to an agent. Every released bex CLI has the commands they
	// guard, so the pack states no minimum (w8/233).
	r(`When bex CLI v\d+\.\d+\.\d+ or later is available`, "When the bex CLI is available"),
	r(`(bex CLI\s+)v\d+\.\d+\.\d+\+ `, "$1"),
	r(` \(CLI v\d+\.\d+\.\d+\+\)`, ""),
	r(`; v\d+\.\d+\.\d+\+ for ([^.;]+)`, " and $1"),
	r(`(The CLI) introduced ([^.]+?) in v\d+\.\d+\.\d+ `, "$1 offers $2 "),
}

// keepAsIs protects names that must survive the identity rules.
var keepAsIs = []string{"render-oss/", "render.yaml", "render.com/docs", "render.com/schema", "Render's documentation", "Render’s documentation"}

// Rewrite maps one upstream file (path relative to the upstream skills/
// directory) to its pack path and content. keep is false for a dropped skill
// or file.
func Rewrite(path string, content []byte) (newPath string, out []byte, keep bool, err error) {
	skill, inSkill, _ := strings.Cut(path, "/")
	if droppedSkills[skill] || droppedFiles[path] {
		return "", nil, false, nil
	}
	newPath = renameSkillPath(path)
	override, overridden := fileOverrides[path]
	if overridden {
		if content, err = overrides.ReadFile("overrides/" + override); err != nil {
			return "", nil, false, err
		}
	}
	text := string(content)
	if !overridden {
		text = rewriteText(text)
	}
	for _, rl := range slices.Concat(filePatches[path], referencePatches[inSkill]) {
		if !rl.re.MatchString(text) {
			return "", nil, false, fmt.Errorf("%s: patch %q no longer matches upstream", path, rl.re)
		}
		text = rl.re.ReplaceAllString(text, rl.with)
	}
	// Shared blocks are bex's own text, so they go in after the rewrite.
	for _, block := range sharedBlocks {
		if text, err = replaceShared(text, block); err != nil {
			return "", nil, false, fmt.Errorf("%s: %w", path, err)
		}
	}
	return newPath, []byte(text), true, nil
}

func renameSkillPath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if part == "render-access.md" {
			parts[i] = "bex-access.md"
		} else if rest, ok := strings.CutPrefix(part, "render-"); ok && i == 0 {
			parts[i] = "bex-" + rest
		}
	}
	return strings.Join(parts, "/")
}

func replaceShared(text, block string) (string, error) {
	start, end := "<!-- shared:"+block+" -->", "<!-- /shared:"+block+" -->"
	i := strings.Index(text, start)
	if i < 0 {
		return text, nil
	}
	j := strings.Index(text[i:], end)
	if j < 0 {
		return "", fmt.Errorf("unterminated shared block %s", block)
	}
	j += i
	body, err := overrides.ReadFile("overrides/shared/" + block + ".md")
	if err != nil {
		return "", err
	}
	return text[:i] + start + "\n" + string(body) + end + text[j+len(end):], nil
}

func rewriteText(text string) string {
	for _, rl := range endpointRules {
		text = rl.re.ReplaceAllString(text, rl.with)
	}
	placeholders := make([]string, len(keepAsIs))
	for i, keep := range keepAsIs {
		placeholders[i] = fmt.Sprintf("\x00keep%d\x00", i)
		text = strings.ReplaceAll(text, keep, placeholders[i])
	}
	for _, rl := range nameRules {
		text = rl.re.ReplaceAllString(text, rl.with)
	}
	for i, keep := range keepAsIs {
		text = strings.ReplaceAll(text, placeholders[i], keep)
	}
	return text
}

// Generate writes the pack derived from the upstream checkout at src into
// dst, replacing dst/skills. The license and provenance travel with it.
func Generate(src, dst string) error {
	skillsSrc := filepath.Join(src, "skills")
	if err := os.RemoveAll(filepath.Join(dst, "skills")); err != nil {
		return err
	}
	var paths []string
	err := filepath.WalkDir(skillsSrc, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(skillsSrc, p)
		if err != nil {
			return err
		}
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(paths)
	for _, rel := range paths {
		content, err := os.ReadFile(filepath.Join(skillsSrc, rel))
		if err != nil {
			return err
		}
		newPath, out, keep, err := Rewrite(rel, content)
		if err != nil {
			return err
		}
		if !keep {
			continue
		}
		target := filepath.Join(dst, "skills", filepath.FromSlash(newPath))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, out, 0o644); err != nil {
			return err
		}
	}
	license, err := os.ReadFile(filepath.Join(src, "LICENSE"))
	if err != nil {
		return err
	}
	notice := "This pack is derived from https://github.com/render-oss/skills at commit " + UpstreamCommit +
		" (MIT License, reproduced below), rewritten to operate bex.\n" +
		"Regenerate it with lego/cli/hack/sync-skills.sh.\n\n" + string(license)
	return os.WriteFile(filepath.Join(dst, "LICENSE"), []byte(notice), 0o644)
}
