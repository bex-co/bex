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
// SDKs and the CLI's `sandboxes` and `sandbox-groups` commands work against
// it (ADR104, walked on production with the unmodified SDKs and CLI). These
// patches correct, after the rewrite, what differs: the SDKs call Render
// unless constructed with bex's API, bex captures filesystem snapshots only
// until w2/m322 and without `/tmp` (a tmpfs under gVisor, measured on
// production 2026-12-06), a suspension keeps files but not memory (ADR104
// D5), a restore keeps the source's network policy (ADR104 D3, as Render's
// docs say, though upstream's skill says it does not), and bex serves
// Render's alpha credential brokering (ADR122).

// pythonClient and typescriptClient are Render's SDK clients pointed at bex:
// their base URL defaults to api.render.com and their key to RENDER_API_KEY.
const (
	pythonClient     = `RenderAsync(base_url="https://api.bex.co", token=os.environ["BEX_API_KEY"])`
	typescriptClient = `new Render({ baseUrl: "https://api.bex.co", token: process.env.BEX_API_KEY })`
)

// sdkClients construct the Python examples' client with pythonClient.
var sdkClients = []rule{
	r(`(?m)^import asyncio\nimport sys\n`, "import asyncio\nimport os\nimport sys\n"),
	r(`RenderAsync\(\)\.sandboxes`, pythonClient+".sandboxes"),
}

// cliVersion is the pinned Render CLI release upstream's text names, which
// reads as a bex CLI version (w8/233).
var cliVersion = r(`\bCLI 2\.32\.0\b`, "the bex CLI")

// cliSourceLink drops a link to the Render CLI's source at upstream's
// release, which is not the release the bex CLI runs.
var cliSourceLink = r(`, \[[^\]]+\]\(https://github\.com/render-oss/cli/[^)]*\)`, "")

// restorePolicy is how a bex restore treats the network policy: it keeps
// the source's unless it names another (ADR104 D3).
const restorePolicy = "On bex a restore keeps the source's network policy, allow-list rules included, unless it passes another; pass the intended policy explicitly anyway."

// The patches of each file of the skill, listed in filePatches.
var (
	sandboxesSkill = append([]rule{
		r(`bex Sandboxes is in \*\*beta\*\*\. Each sandbox is a disposable Linux microVM:`,
			"bex Sandboxes follow Render Sandboxes, which are in **beta**. Each sandbox is a disposable, isolated Linux environment:"),
		// Render Workflows are a bex non-goal (.pm/DO_NOT_DO.md).
		r("Use `bex-workflows` to orchestrate long-running jobs and",
			"bex does not offer Render Workflows: run long-running jobs as a background worker (`bex-background-workers`), and use"),
		r(`Its continuous runtime limit resets after suspension/resume\.`,
			"${0} On bex a suspended sandbox keeps its files but not its memory or running processes, and `/tmp` is empty after it resumes: restart what the work needs."),
		r(`\*\*Runtime snapshots are the default and recommended for faster restores\*\*; use filesystem snapshots when you specifically need files only or a different compute plan\.`,
			"bex captures **filesystem snapshots** only for now: pass `kind=\"filesystem\"` (`--kind filesystem`) on every capture, because a runtime capture, Render's default, answers `400 SANDBOX_SNAPSHOT_RUNTIME_UNSUPPORTED`. A bex snapshot does not keep `/tmp`: put files you want to reuse elsewhere, such as the home directory."),
		r("Use SDK \\*\\*1\\.5\\.0\\*\\* \\(Python or TypeScript\\) or CLI \\*\\*2\\.32\\.0\\*\\*, matching the project's installed version\\. The SDK caller needs `BEX_API_KEY` and `RENDER_WORKSPACE_ID`;",
			"Use Render's SDK **1.5.0** (Python or TypeScript), pointed at bex, or the bex CLI, matching the project's installed version. "+
				"Render's SDKs work against bex unchanged once constructed with bex's API and key: Python `"+pythonClient+"`, "+
				"TypeScript `"+typescriptClient+"`; without the base URL the SDK calls Render. "+
				"The SDK reads the workspace from `RENDER_WORKSPACE_ID`: set it to the bex workspace ID (`tea-…`, from `bex workspace current --output json`), or pass `owner_id` (`ownerId`);"),
	}, sdkClients...)
	sandboxesSDKPatterns = append([]rule{
		r(`Python 1\.5\.0 requires Python 3\.10 or newer \(below 4\)\.`,
			"${0} Construct the client with bex's API and key, as the examples do: without `base_url` (`baseUrl`) the SDK calls Render's API."),
		// The rewrite renames the SDK's Render class with the platform.
		r(`import \{ bex \} from "@renderinc/sdk";`, `import { Render } from "@renderinc/sdk";`),
		r(`new bex\(\)\.sandboxes`, typescriptClient+".sandboxes"),
	}, sdkClients...)
	sandboxesCLI = []rule{
		r("These examples target bex CLI 2\\.32\\.0, where commands are `bex sandboxes` and `bex sandbox-groups` \\(the `ea` prefix is removed\\)\\. Check the installed version and `--help`",
			"These examples target the bex CLI, which runs the Render CLI's `sandboxes` and `sandbox-groups` commands unchanged (`bex --version` names the Render CLI release). Check `--help`"),
		r("2\\.32\\.0 has no sandbox `get` subcommand", "The CLI has no sandbox `get` subcommand"),
		r(`(?s)For the recommended runtime snapshot, capture with .*?Restore only after capture is available\.`,
			"bex captures filesystem snapshots only for now (a runtime capture, the CLI's default, answers `400 SANDBOX_SNAPSHOT_RUNTIME_UNSUPPORTED`), "+
				"so capture with `bex sandboxes snapshots create \"$$SANDBOX_ID\" --kind filesystem --name NAME --wait`. "+
				"An offline restore, on the source's plan unless `--plan` names another, uses:\n\n"+
				"```bash\nbex sandboxes create --from NAME --sandbox-group \"$$GROUP_ID\" --timeout 600 --network-policy deny-all --wait\n```\n\n"+
				"Restore only after capture is available."),
		// The bex CLI runs a Render CLI release that renamed builds to
		// images; `builds` still works but prints a deprecation notice.
		r("Build an image with `bex sandbox-groups builds create python:3\\.13 --name python --group \"\\$GROUP_ID\" --output json`\\. Record the returned ID and poll `bex sandbox-groups builds get \"\\$BUILD_ID\" --group \"\\$GROUP_ID\" --output json`",
			"Import an image with `bex sandbox-groups images import python:3.13 --name python --group \"$$GROUP_ID\" --output json` (`builds create`, its older name, prints a deprecation notice). "+
				"Record the returned ID and poll `bex sandbox-groups images get \"$$IMAGE_ID\" --group \"$$GROUP_ID\" --output json`"),
		r("`bex sandboxes create --build \"\\$BUILD_ID\"", "`bex sandboxes create --image \"$$IMAGE_ID\""),
		// The bex CLI runs a Render CLI release with `sandboxes suspend`,
		// which bex serves (w4/m596).
		r(`There are no suspend, resume, or credential subcommands\.`,
			"`bex sandboxes suspend \"$$SANDBOX_ID\" --wait` suspends a running sandbox; there is no resume subcommand (the next `exec` or `copy` resumes it), and brokered credentials are under `bex sandbox-groups credentials`."),
		r(`(?m)^Sources: \[2\.32\.0 commands\].*$`,
			"Sources: the installed `bex sandboxes --help` and `bex sandbox-groups --help`, which list the commands and flags the bex CLI runs."),
	}
	sandboxesTroubleshooting = []rule{
		// No plan caps the runtime timeout (ADR104 D2).
		r(`Its maximum is 30 days, or 24 hours on Hobby workspaces\.`, "Its maximum is 30 days on every plan."),
		cliVersion,
		r(`Once running, verify the preserved files before resuming work\.`,
			"Once running, verify the preserved files before resuming work; on bex, memory, running processes and `/tmp` do not survive a suspension, so restart what the work needs."),
		r("There are no explicit suspend or resume methods or CLI commands; `suspending` and `resuming` are states, not APIs\\.",
			"SDK 1.5.0 has no suspend or resume method and the CLI no resume command; `bex sandboxes suspend` suspends a running sandbox, and `resuming` is a state, not an API."),
		cliSourceLink,
	}
	sandboxesSnapshots = []rule{
		cliVersion,
		r("Always set `kind` explicitly: `kind=\"filesystem\"` for file-only capture\\.",
			"${0} bex captures filesystem snapshots only for now: a `runtime` capture, and one that omits `kind`, answers `400 SANDBOX_SNAPSHOT_RUNTIME_UNSUPPORTED`, so pass `kind=\"filesystem\"` (`--kind filesystem`)."),
		r("Recommend `runtime` for reusable environments: it is the default and restores faster\\. Choose `filesystem` when the user specifically needs files without process memory/CPU state, or wants to restore onto a different plan\\.",
			"On bex, use `filesystem` for reusable environments: it is the kind bex serves, and it restores onto any plan. Install dependencies and write files before the capture, outside `/tmp`, which a bex snapshot does not keep; processes do not survive it."),
		r(`The examples below use the recommended runtime capture and restore on its original plan\. For file-only capture or a plan change, select `+"`filesystem`"+` explicitly and choose the desired restore plan\.`,
			"The examples below capture a filesystem snapshot, the kind bex serves, and restore it on the source's plan; pass `plan` to choose another."),
		r(`kind="runtime"`, `kind="filesystem"`),
		r(`kind: "runtime"`, `kind: "filesystem"`),
		r(` plan=current\.plan,`, ""),
		r(` plan: current\.plan,`, ""),
		r("Restore creation sets the network policy anew; omitting it defaults to `allow-all`, so pass the intended policy explicitly\\.", restorePolicy),
		cliSourceLink,
	}
	sandboxesEnvironment = []rule{
		cliVersion,
		r(`Restores don't inherit the source's policy; pass it again\.`, restorePolicy),
		r("(?s)Credential brokering is \\*\\*not available at beta launch\\*\\*\\..*?Passing the token through `env` does not meet that requirement\\.",
			"bex serves sandbox group **credential brokering**, which Render marks alpha: a credential stored on a group (`bex sandbox-groups credentials create`; see `bex sandbox-groups credentials --help`) "+
				"is added to matching outbound HTTPS requests by bex's broker, so guest code never reads the value. "+
				"It reaches clients that honor the sandbox's `HTTPS_PROXY` (`curl`, `wget`, Python, Node and Go do); a client that ignores it or pins certificates gets no credential. "+
				"The contract is alpha, so check installed help before relying on a flag. Passing the token through `env` does not keep it from guest code."),
		cliSourceLink,
	}
)
