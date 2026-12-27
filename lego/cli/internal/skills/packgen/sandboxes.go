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

// The sandboxes skill (w4/791). bex serves Render's sandbox API, so Render's
// SDKs and the CLI's `sandboxes`, `sandbox-groups` and `shared-filesystems`
// commands work against it (ADR104, walked on production with the unmodified
// SDKs and CLI). These patches correct, after the rewrite, what differs: the
// SDKs call Render unless constructed with bex's API, bex captures filesystem
// snapshots only until w2/m322, a suspension keeps files (`/tmp` included
// since w4/m819, ADR104 D4) but not memory (ADR104 D5). Shared filesystems
// are mounted since w6/m888, up to four per sandbox since w2/m1160, with file
// locks that reach across sandboxes since the pool runs gVisor
// release-20261102.0-bex.1 (walked by w6/m888/t008), and exposed public ports
// are served since w22/m939, so the skill teaches all of them as Render's
// does, less the CLI floors (w9/154, w6/291). The pinned Render CLI's version
// floors read as bex CLI versions (w8/233), and the bex CLI that installs
// this pack runs a Render CLI newer than all of them (`bex --version`), so the
// prose states none.

// pythonClient and typescriptClient are Render's SDK clients pointed at bex:
// their base URL defaults to api.render.com and their key to RENDER_API_KEY.
const (
	pythonClient     = `RenderAsync(base_url="https://api.bex.co", token=os.environ["BEX_API_KEY"])`
	typescriptClient = `new Render({ baseUrl: "https://api.bex.co", token: process.env.BEX_API_KEY })`
)

// dockerInSandbox is how the skill tells an agent to run Docker (ADR104 D6
// "How a customer uses Docker"). Render's skill says nothing of it; the steps
// are bex's, and so is the last limit (w9-routine/177 and w9-routine/179
// remove it).
const dockerInSandbox = "## Docker inside a sandbox\n\n" +
	"Docker, `docker build` and Docker Compose run inside every bex sandbox, with no option at creation. The default image has no Docker: install it and start the daemon as root, since a sandbox has no service manager.\n\n" +
	"```bash\ncurl -fsSL https://get.docker.com | sh\nnohup dockerd >/var/log/dockerd.log 2>&1 &\ntimeout 30 sh -c 'until docker info >/dev/null 2>&1; do sleep 1; done' || tail /var/log/dockerd.log\ndocker run --rm hello-world\n```\n\n" +
	"- **Suspension and snapshots:** images, containers and volumes are kept in both, as every other file is. After a resume or a restore, start `dockerd` again, then the containers (`docker compose up -d`): no process survives a suspension. A sandbox created before 2026-12-27 does not keep them.\n" +
	"- **Allow-list:** a pull needs the registry's hosts. For Docker Hub allow `registry-1.docker.io`, `auth.docker.io` and `production.cloudfront.docker.com`.\n" +
	"- **An imported image** with Docker in it starts with plain `dockerd` too. `dockerd` exits with an `iptables` error in two cases: the image has an `/etc/docker/daemon.json` that leaves out the settings a sandbox needs, or it had no Docker and you installed it in the sandbox. Run `/opt/opensandbox/bex-dockerd` in place of `dockerd`: it adds those settings and keeps what the file sets. A sandbox created before 2026-12-27 lacks that program: create a new one."

// sdkOnBex is how the skill tells an agent to point Render's SDKs at bex.
const sdkOnBex = "Render's SDKs work against bex unchanged once constructed with bex's API and key: Python `" + pythonClient + "`, " +
	"TypeScript `" + typescriptClient + "`; without the base URL the SDK calls Render. " +
	"Set `RENDER_WORKSPACE_ID` to the bex workspace ID (`tea-…`, from `bex workspace current --output json`), or pass `owner_id` (`ownerId`)."

// The SDK clients the skill constructs, pointed at bex. The rewrite renames
// the TypeScript SDK's Render class with the platform.
var (
	pythonSandbox     = r(`RenderAsync\(\)\.sandboxes`, pythonClient+".sandboxes")
	pythonSFS         = r(`RenderAsync\(\)\.shared_filesystems`, pythonClient+".shared_filesystems")
	typescriptImport  = r(`import \{ bex \} from "@renderinc/sdk";`, `import { Render } from "@renderinc/sdk";`)
	typescriptSandbox = r(`new bex\(\)\.sandboxes`, typescriptClient+".sandboxes")
	typescriptSFS     = r(`new bex\(\)\.sharedFilesystems`, typescriptClient+".sharedFilesystems")
)

// cliVersion is the pinned Render CLI release upstream's text names, which
// reads as a bex CLI version (w8/233).
var cliVersion = r(`\b(bex )?CLI 2\.42\.0\b`, "the bex CLI")

// cliSourceLink drops a link to the Render CLI's source at upstream's
// release, which is not the release the bex CLI runs.
var cliSourceLink = r(`, \[[^\]]+\]\(https://github\.com/render-oss/cli/[^)]*\)`, "")

// The patches of each file of the skill, listed in filePatches.
var (
	sandboxesSkill = []rule{
		r(`bex Sandboxes is in \*\*beta\*\*\. Each sandbox is a disposable Linux microVM:`,
			"bex Sandboxes follow Render Sandboxes, which are in **beta**. Each sandbox is a disposable, isolated Linux environment:"),
		// Render Workflows are a bex non-goal (.pm/DO_NOT_DO.md).
		r("Use `bex-workflows` to orchestrate long-running jobs and",
			"bex does not offer Render Workflows: run long-running jobs as a background worker (`bex-background-workers`), and use"),
		r(`application code or durable pipelines \(use bex-workflows\)`, "application code or durable jobs (use bex-background-workers)"),
		r(`Continuous runtime resets after suspension/resume\.`,
			"${0} On bex a suspended sandbox keeps its files but not its memory or running processes: restart what the work needs."),
		r(`\*\*Runtime snapshots are the default and recommended for faster restores\*\*; use filesystem snapshots only for file-only capture or a plan change\.`,
			"bex captures **filesystem snapshots** only for now: pass `kind=\"filesystem\"` (`--kind filesystem`) on every capture, because a runtime capture, Render's default, answers `400 SANDBOX_SNAPSHOT_RUNTIME_UNSUPPORTED`."),
		r(`or bex CLI 2\.42\.0 \(>=2\.34\.0\)\.`, "or the bex CLI."),
		r(`TypeScript 1\.14\.0, CLI 2\.42\.0\)`, "TypeScript 1.14.0, Render CLI 2.42.0)"),
		r("\\| Capability \\| Python SDK \\| TypeScript SDK \\| bex CLI \\|",
			"| Capability | Python SDK | TypeScript SDK | Render CLI release (`bex --version` names the one the bex CLI runs) |"),
		r(`\| Custom OCI images \(`+"`images`"+`\), private registries, and ephemeral storage \|`,
			"| Custom OCI images (`images`), private registries, Docker inside a sandbox, and ephemeral storage |"),
		r(`in the bex dashboard\)\. Confirm workspace and sandbox group`, "in the bex dashboard). "+sdkOnBex+" Confirm workspace and sandbox group"),
	}
	sandboxesSDKPython = []rule{
		r("(Baseline: \\*\\*`render` 1\\.13\\.0\\*\\* \\(checked 2026-12-08\\)\\.)",
			"${1} Construct the client with bex's API and key, as the examples do: without `base_url` the SDK calls Render's API."),
		r(`(?m)^import asyncio\nimport sys\n`, "import asyncio\nimport os\nimport sys\n"),
		pythonSandbox,
		pythonSFS,
	}
	sandboxesSDKTypeScript = []rule{
		r("(Baseline: \\*\\*`@renderinc/sdk` 1\\.14\\.0\\*\\* \\(checked 2026-12-08\\)\\.)",
			"${1} Construct the client with bex's API and key, as the example does: without `baseUrl` the SDK calls Render's API."),
		typescriptImport,
		typescriptSandbox,
		typescriptSFS,
	}
	sandboxesCLI = []rule{
		r("These examples target bex CLI 2\\.42\\.0, where commands are `bex sandboxes` and `bex sandbox-groups` \\(the `ea` prefix is removed\\)\\. Check the installed version and `--help`",
			"These examples target the bex CLI, which runs the Render CLI's `sandboxes` and `sandbox-groups` commands unchanged (`bex --version` names the Render CLI release). Check `--help`"),
		r("CLI 2\\.42\\.0 still has no sandbox `get` subcommand", "The CLI has no sandbox `get` subcommand"),
		r("In CLI 2\\.37\\.0\\+, (`bex sandboxes list`)", "${1}"),
		r(` \(2\.39\.0\+\)`, ""),
		r(` in CLI 2\.41\.0\+`, ""),
		r(`(?s)\*\*Snapshots:\*\* For the recommended runtime snapshot, capture with .*?Restore only after capture is available\.`,
			"**Snapshots:** bex captures filesystem snapshots only for now (a runtime capture, the CLI's default, answers `400 SANDBOX_SNAPSHOT_RUNTIME_UNSUPPORTED`), "+
				"so capture with `bex sandboxes snapshots create \"$$SANDBOX_ID\" --kind filesystem --name NAME --wait`. "+
				"An offline restore, on the source's plan unless `--plan` names another, uses:\n\n"+
				"```bash\nbex sandboxes create --from NAME --group \"$$GROUP_ID\" --timeout 600 --network-policy deny-all --wait\n```\n\n"+
				"Restore only after capture is available."),
		r(`\*\*Custom images \(2\.34\.0\+ / 2\.37\.0\+\):\*\*`, "**Custom images:**"),
		r(`\*\*Exposed public ports \(2\.40\.0\+\):\*\*`, "**Exposed public ports:**"),
		r(`\*\*Brokered credentials \(2\.36\.0\+\):\*\*`, "**Brokered credentials:**"),
		r(`\*\*Sandbox groups \(2\.36\.0\+–2\.38\.0\+\):\*\*`, "**Sandbox groups:**"),
		r(`In CLI 2\.40\.0\+, list workspace filesystems`, "List workspace filesystems"),
		r(`In CLI 2\.44\.0\+, repeat`, "Repeat"),
		r("Standalone creation with (`bex sfs create --name agent-data`) requires CLI 2\\.41\\.0\\+\\.", "Create one on its own with ${1}."),
		r(`(?m)^Sources: \[2\.42\.0 commands\].*$`,
			"Sources: the installed `bex sandboxes --help`, `bex sandbox-groups --help` and `bex shared-filesystems --help`, which list the commands and flags the bex CLI runs."),
	}
	sandboxesTroubleshooting = []rule{
		r(`Once running, verify the preserved files before resuming work\.`,
			"Once running, verify the preserved files before resuming work; on bex, memory and running processes do not survive a suspension, so restart what the work needs."),
		r(`CLI 2\.38\.0\+ surfaces the API error message\.`, "The CLI surfaces the API error message."),
		r(`CLI 2\.41\.0\+ accepts`, "The CLI accepts"),
		r(` \(CLI 2\.39\.0\+\)`, ""),
		cliSourceLink,
	}
	sandboxesSnapshots = []rule{
		r("CLI 2\\.42\\.0 (`bex sandboxes snapshots create`) does not yet expose", "The CLI's ${1} does not expose"),
		cliVersion,
		r("Always set `kind` explicitly: `kind=\"filesystem\"` for file-only capture\\.",
			"${0} bex captures filesystem snapshots only for now: a `runtime` capture, and one that omits `kind`, answers `400 SANDBOX_SNAPSHOT_RUNTIME_UNSUPPORTED`, so pass `kind=\"filesystem\"` (`--kind filesystem`)."),
		r("Recommend `runtime` for reusable environments: it is the default and restores faster\\. Choose `filesystem` when the user specifically needs files without process memory/CPU state, or wants to restore onto a different plan\\.",
			"On bex, use `filesystem` for reusable environments: it is the kind bex serves, and it restores onto any plan. Install dependencies and write files before the capture; processes do not survive it."),
		r(`The examples below use the recommended runtime capture and restore on its original plan\. For file-only capture or a plan change, select `+"`filesystem`"+` explicitly and choose the desired restore plan\.`,
			"The examples below capture a filesystem snapshot, the kind bex serves, and restore it on the source's plan; pass `plan` to choose another."),
		r(`kind="runtime"`, `kind="filesystem"`),
		r(`kind: "runtime"`, `kind: "filesystem"`),
		r(` plan=current\.plan,`, ""),
		r(` plan: current\.plan,`, ""),
		cliSourceLink,
	}
	sandboxesCredentials = []rule{
		r("and bex CLI `2\\.42\\.0` \\(`>=2\\.36\\.0`\\),", "and the bex CLI,"),
		r(" \\(CLI `2\\.36\\.0\\+`\\)", ""),
		r("(?m)^### bex CLI \\(`>=2\\.36\\.0`\\)$", "### bex CLI"),
		cliSourceLink,
	}
	sandboxesNetworking = []rule{
		cliVersion,
		r("(\\*\\*Exposed public ports \\(GA in SDK `1\\.12\\.0\\+`), CLI `2\\.40\\.0\\+`\\)", "${1})"),
		cliSourceLink,
	}
	sandboxesSharedFilesystems = []rule{
		cliVersion,
		r("bex CLI 2\\.44\\.0\\+ accepts (`--shared-filesystem`) more than once; earlier versions accept the flag more than once but mount only the last one\\.",
			"The bex CLI accepts ${1} more than once."),
		r(`\| 2\.4[01]\.0\+ · `, "| "),
		pythonSFS,
		typescriptSFS,
		cliSourceLink,
	}
	sandboxesPlans  = []rule{cliVersion}
	sandboxesImages = []rule{
		cliVersion,
		r("and CLI `2\\.34\\.0\\+` manage", "and the bex CLI manage"),
		r("interfaces from `1\\.5\\.0` / `2\\.32\\.0`\\)", "interfaces of SDK `1.5.0` and older CLI releases)"),
		r(`(?m)^## Ephemeral storage$`, dockerInSandbox+"\n\n${0}"),
		cliSourceLink,
	}
	// Upstream's eval fixtures: legacy client code for the skill to upgrade.
	sandboxesLegacyPython     = []rule{pythonSandbox}
	sandboxesLegacyTypeScript = []rule{typescriptImport, typescriptSandbox}
)
