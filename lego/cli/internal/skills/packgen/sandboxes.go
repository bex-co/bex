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
// since w4/m819, ADR104 D4) but not memory (ADR104 D5), bex's credential
// broker reaches clients that honor `HTTPS_PROXY` (ADR122), and bex refuses
// a shared-filesystem mount (notoffered.go in lego/backend/internal/sandbox)
// until w6/m888 serves it. Exposed public ports are served since w22/m939, so
// the skill teaches them as Render's does, less the CLI floors (w9/154). The
// pinned Render CLI's version floors read as bex CLI versions (w8/233), and
// the bex CLI that installs this pack runs a Render CLI newer than all of them
// (`bex --version`), so the prose states none.

// pythonClient and typescriptClient are Render's SDK clients pointed at bex:
// their base URL defaults to api.render.com and their key to RENDER_API_KEY.
const (
	pythonClient     = `RenderAsync(base_url="https://api.bex.co", token=os.environ["BEX_API_KEY"])`
	typescriptClient = `new Render({ baseUrl: "https://api.bex.co", token: process.env.BEX_API_KEY })`
)

// noSharedFilesystemMount is what the pack says about shared filesystems
// while bex-api serves their list and create (w6/m888 t003) and refuses a
// sandbox create that mounts one. m888's closeout deletes this and the
// patches that use it.
const noSharedFilesystemMount = "bex lists and creates shared filesystems but does not mount one in a sandbox yet: a create that mounts one " +
	"(`shared_filesystems`, `sharedFilesystems`, `--shared-filesystem`) is refused with a 400 saying shared filesystems are not available on bex yet. " +
	"Create the sandbox without a mount."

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
		r(`Continuous runtime resets after suspension/resume\.`,
			"${0} On bex a suspended sandbox keeps its files but not its memory or running processes: restart what the work needs."),
		r(`\*\*Runtime snapshots are the default and recommended for faster restores\*\*; use filesystem snapshots only for file-only capture or a plan change\.`,
			"bex captures **filesystem snapshots** only for now: pass `kind=\"filesystem\"` (`--kind filesystem`) on every capture, because a runtime capture, Render's default, answers `400 SANDBOX_SNAPSHOT_RUNTIME_UNSUPPORTED`."),
		r(`or bex CLI 2\.42\.0 \(>=2\.34\.0\)\.`, "or the bex CLI."),
		r(`TypeScript 1\.14\.0, CLI 2\.42\.0\)`, "TypeScript 1.14.0, Render CLI 2.42.0)"),
		r("\\| Capability \\| Python SDK \\| TypeScript SDK \\| bex CLI \\|",
			"| Capability | Python SDK | TypeScript SDK | Render CLI release (`bex --version` names the one the bex CLI runs) |"),
		r(`\| Shared filesystems \(public alpha\) \|`, "| Shared filesystems (public alpha); bex does not mount one in a sandbox yet |"),
		r(`in the bex dashboard\)\. Confirm workspace and sandbox group`, "in the bex dashboard). "+sdkOnBex+" Confirm workspace and sandbox group"),
		r("Optionally set `name`, expose up to 10 TCP ports \\(`expose_ports`/`exposePorts`/`--expose-ports`\\), or mount at most 1 shared filesystem at creation \\(`shared_filesystems`/`sharedFilesystems`/`--shared-filesystem`, public alpha\\)\\.",
			"Optionally set `name` or expose up to 10 TCP ports (`expose_ports`/`exposePorts`/`--expose-ports`). "+noSharedFilesystemMount),
	}
	sandboxesSDKPython = []rule{
		r("(Baseline: \\*\\*`render` 1\\.13\\.0\\*\\* \\(checked 2026-12-08\\)\\.)",
			"${1} Construct the client with bex's API and key, as the examples do: without `base_url` the SDK calls Render's API."),
		r("(`shared_filesystems` \\(`\\[SharedFilesystemMount\\(name=\\.\\.\\., mount_path=\\.\\.\\.\\)\\]`, max 1, public alpha)\\)",
			"${1}; refused: bex does not mount one in a sandbox yet)"),
		r(`(?m)^import asyncio\nimport sys\n`, "import asyncio\nimport os\nimport sys\n"),
		pythonSandbox,
		pythonSFS,
	}
	sandboxesSDKTypeScript = []rule{
		r("(Baseline: \\*\\*`@renderinc/sdk` 1\\.14\\.0\\*\\* \\(checked 2026-12-08\\)\\.)",
			"${1} Construct the client with bex's API and key, as the example does: without `baseUrl` the SDK calls Render's API."),
		typescriptImport,
		typescriptSandbox,
		r("(`sharedFilesystems` \\(`\\[\\{ name, mountPath \\}\\]`, max 1, public alpha)\\)",
			"${1}; refused: bex does not mount one in a sandbox yet)"),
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
		r(`\*\*Shared filesystems \(public alpha\)\.\*\*[^\n]*`,
			"**Shared filesystems (public alpha).** List the workspace's filesystems with `bex sfs list --output json` and create one with `bex sfs create --name agent-data` "+
				"(`sfs` is an alias for `shared-filesystems`). "+noSharedFilesystemMount+" See [shared filesystems](shared-filesystems.md)."),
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
		r(`Guest code never sees the secret, and the bex API never returns stored secret values\.`,
			"${0} bex's broker reaches clients that honor the sandbox's `HTTPS_PROXY` (`curl`, `wget`, Python, Node and Go do); a client that ignores it or pins certificates gets no credential."),
		cliSourceLink,
	}
	sandboxesNetworking = []rule{
		cliVersion,
		r("(\\*\\*Exposed public ports \\(GA in SDK `1\\.12\\.0\\+`), CLI `2\\.40\\.0\\+`\\)", "${1})"),
		cliSourceLink,
	}
	sandboxesSharedFilesystems = []rule{
		r(`Shared filesystems are in \*\*public alpha\*\* for bex Sandboxes and available to all workspaces\.`, "${0} "+noSharedFilesystemMount),
		cliVersion,
		r(" Mounting an unknown name on `sandboxes\\.create` auto-creates it\\.", ""),
		r(`\| Mount on create \|`, "| Mount on create (refused: bex does not mount one in a sandbox yet) |"),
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
		r(`For persistent storage shared across multiple sandboxes, use \[shared filesystems \(public alpha\)\]\(shared-filesystems\.md\)\.`,
			"For persistent storage shared across multiple sandboxes, Render offers [shared filesystems (public alpha)](shared-filesystems.md); bex lists and creates them but does not mount one in a sandbox yet."),
		cliSourceLink,
	}
	// Upstream's eval fixtures: legacy client code for the skill to upgrade.
	sandboxesLegacyPython     = []rule{pythonSandbox}
	sandboxesLegacyTypeScript = []rule{typescriptImport, typescriptSandbox}
)
