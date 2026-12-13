# ADR108 — Muse Code as a Cloud Agent profile (`muse`)

**Status:** accepted (2026-11-13, w7/m390). The model route and billing are w7/m391; admin enablement is w7/m392. D8 (workflows off) added 2026-11-16 by w6/129. D4, D5 and Consequences amended 2026-12-12: `muse` moved from `muse-spark-1.3-contributor` to `muse-ember-1.1` (Standard mode only), and `muse-spark-1.3-contributor` was removed.

## Context

Meta's Muse Code is a coding agent CLI (`muse`, [docs](https://dev.meta.ai/docs/muse-code/)). The bex-co organization maintains an unofficial Agent Client Protocol adapter for it, [`@bex-co/muse-code-acp`](https://github.com/bex-co/muse-code-acp) (Apache-2.0, derived from claude-agent-acp). [ADR047](ADR047-cloud-coding-agent-sessions.md) D7 makes an agent a reviewed profile in `lego/backend/internal/agentsession/agent-profiles.json`: an executable, its arguments and bootstrap environment, and how the driver points it at the gateway model proxy ([ADR062](ADR062-sandbox-credential-vault.md)).

User decisions, 2026-11-13: Muse sessions use **Meta's official API** (`api.meta.ai`), not OpenRouter, and **only Muse Spark 1.3 on the contributor tier** (`muse-spark-1.3-contributor`). Meta's [pricing page](https://dev.meta.ai/docs/pricing-rate-limits) lists that model at $0.10 input, $0.002 cached input and $0.20 output per million tokens, 150 requests and 3,000,000 tokens per minute per key, and states that on this tier Meta may use "the prompts, code, files, and context you send, plus the model responses" to train future models.

### Probe (2026-11-13)

Muse 1.4.14-R7309.1 (`muse-aarch64-linux`, SHA-256 checked against Meta's release manifest) and adapter 0.11.0 ran in a `node:22.23.4-bookworm-slim` container as uid 10001, the agent image's base and user, driven over ACP by a probe client. A stub Meta Responses server stood in for the model.

| Question | Result |
| --- | --- |
| Model traffic | With `MUSE_CODE_ACP_GATEWAY_URL=<proxy>/v1` and `MUSE_CODE_ACP_GATEWAY_KEY=<placeholder>`, every model request was `POST /v1/responses` (`application/json`, `stream: true`, `store: false`) with `Authorization: Bearer <placeholder>`. No other path was requested. |
| Model id | `model` in `~/.config/muse/settings.json` is honored: all requests asked for `muse-spark-1.3-contributor`. Without it Muse asks for `muse-spark-1.2`. |
| Requests per turn | A one-line reply took 5–7 requests: the answer plus Muse's built-in "goal" and "verify" reminder checks. |
| Startup | `initialize` 0.4–1.6 s, `session/new` < 0.1 s, a stub turn 1.7–3.5 s. |
| Muse's own sandbox | With the default (`sandbox: enabled`) every shell call failed: `bwrap: Can't mount proc on /newroot/proc: Operation not permitted`. With `sandbox: disabled` (needs `MUSE_CODE_ACP_ALLOW_YOLO=1`), `nativeApprovalPolicy: allowAll` and mode `bypassApprovals`, shell calls ran and no permission request reached the client. |
| Other hosts | Muse also opens a connection to `api.meta.ai` directly, outside the configured endpoint. With no network, or with `api.meta.ai` resolving to a black-holed address, the turn completed with no added latency. |
| Session state | `~/.local/share/muse/` (sessions, `session-index.db`, local tracing) and `~/.local/share/muse-code-acp/sessions`; settings in `~/.config/muse/`. |
| ACP surface | `loadSession`, `session/list`/`close`/`resume`/`fork`, stdio and HTTP MCP, images. No `sessionCapabilities.systemPrompt`. One auth method, `meta-api-key`; the client never has to call `authenticate` when the gateway pair is set. |

The real contributor model was not called: no Meta key was available. Requests and tokens per real turn are measured in w7/m391 t005.

## Decision

### D1 — Profile

`muse` runs `/usr/local/bin/muse-code-acp` from `@bex-co/muse-code-acp@0.11.0`. Its environment sets `MUSE_CODE_EXECUTABLE` to the pinned binary and `MUSE_CODE_ACP_ALLOW_YOLO=1`. The model proxy route is `MUSE_CODE_ACP_GATEWAY_URL` (suffix `/v1`) and `MUSE_CODE_ACP_GATEWAY_KEY`; the registered endpoint is `https://api.meta.ai/v1`. The label is "Muse Code".

### D2 — Binary supply

Meta ships `muse` as a static native binary, not an npm package, so the manifest gains an optional `nativeBinary {version, path, artifacts: {amd64|arm64: {url, sha256}}}`. The image's `native-binaries` stage downloads the artifact for the target architecture (production builds `linux/amd64`; local dev builds are `arm64`) and refuses it unless the SHA-256 matches; `install-profiles` checks the installed file again, that it is root-owned, and that `<path> --version` reports `version`. It lives read-only at `/opt/muse/muse`: the sandbox runs as uid 10001 and cannot replace it. The pin is 1.4.14-R7309.1, the newest host the adapter's CI verifies, with checksums from Meta's release manifest. It adds about 415 MB to the image. Trivy finds no package inventory in the binary, so the image CVE gate neither covers nor blocks it; the pin and checksum are the control, and a version bump is a reviewed manifest change.

### D3 — Muse's sandbox is off; bex's is the boundary

The agent already runs inside bex's gVisor sandbox with session egress policy, and every profile runs under `sandbox-auto-approve` (DO_NOT_DO `#APPROVAL-MODE`: no approval prompts reach people). Muse's bwrap sandbox cannot start in a container anyway. After `session/new` and `session/load` the driver sets the ACP session config options `sandbox=disabled`, `nativeApprovalPolicy=allowAll` and `mode=bypassApprovals`, declared in the profile as `sessionConfig`. `allowAll` also skips Muse's approval-review model calls.

### D4 — Model

_Amended 2026-12-12 (user decision):_ The profile now declares `model: muse-ember-1.1`, the only model Muse sessions use, and `muse-spark-1.3-contributor` is removed from the profile manifest and `pricing.yaml`. On Meta's [pricing and rate-limits page](https://dev.meta.ai/docs/pricing-rate-limits) (read 2026-12-12), `muse-ember-1.1` runs in **Standard mode only** (Meta does not train on Standard-mode content; Contributor mode is not available for Muse Ember), at $0.07 input, $0.002 cached input and $0.35 output per million tokens with no long-context surcharge across its 1M context window (introductory $0 promotional window Dec 8–15, 2026; regular rates apply after and are held in `pricing.yaml`), and 150 requests / 3,000,000 tokens per minute per team. Because Standard mode does not train on customer data, `requiresDataUseAcknowledgement` is removed from the `muse` profile.

The driver writes `model` to `~/.config/muse/settings.json` before the adapter starts, and the gateway pins the same id (`muse-ember-1.1`) and refuses every other model with 403. A 2026-12-12 probe of the pinned binary (`1.4.14-R7309.1`, `muse-aarch64-linux`) under `@bex-co/muse-code-acp@0.11.0` against a loopback stub Responses server confirmed that all six `POST /v1/responses` calls in a bash-tool turn carried `model: "muse-ember-1.1"` with `Authorization: Bearer <placeholder>`, executed the shell tool call, and omitted `muse.workflow`.

Previously (2026-11-13 to 2026-12-12), the profile declared `muse-spark-1.3-contributor`.

### D5 — Platform route only

_Amended 2026-11-15 by [ADR114](ADR114-deepseek-harness-agent.md) D4: a platform-only profile runs on the bex-owned key of its endpoint's provider, so one on OpenRouter runs on the platform OpenRouter route's key._

The profile is `platformOnly`: it never runs on a workspace's own model key. Until a bex-owned route serves it in a workspace, `muse` is absent from that workspace's capabilities and a create is refused with `AGENT_SESSION_AGENT_UNAVAILABLE`, and the model credential mint refuses it rather than reading the workspace key.

The route (w7/m391) is bex-api's `BEX_AGENT_PLATFORM_META_KEY`, a bex-owned Meta Model API key from Secret `bex-agent-platform-model`/`meta-api-key`, serving every workspace (the `BEX_AGENT_PLATFORM_MODEL_WORKSPACES` allowlist was removed on 2026-11-16). The mint hands the gateway that key for `api.meta.ai`, Bearer, pinned to the profile's model (`muse-ember-1.1` since 2026-12-12; previously `muse-spark-1.3-contributor`); the gateway refuses any other model, sends no OpenRouter provider object, and meters the Responses usage. Muse sessions are priced, capped, charged and counted toward the trust tier like the OpenRouter route ([ADR091](ADR091-agent-model-pricing.md) D8a), whether or not the workspace set a key of its own. `BEX_AGENT_META_ROUTE_MAX_SESSIONS` (default 6, from the opening burst measured on production on 2026-11-15: 23 requests and 414k tokens in a session's first minute) caps live Muse sessions across all workspaces on the one key within Meta's 150 RPM / 3M TPM limit; past it create, steer and resume answer `409 AGENT_SESSION_AGENT_AT_CAPACITY`.

### D6 — Egress

Only the gateway model proxy carries Muse's model traffic. `api.meta.ai` stays out of the tenant pod's egress: the direct connection Muse makes on its own is not needed for a turn. The proxy admits only `POST /v1/responses` for `api.meta.ai`.

### D7 — Instructions

The adapter has no `systemPrompt` capability, so the bex overlay goes in the first-prompt preamble, as for Gemini. If live turns show Muse ignoring the delivery contract that way, the fix is an adapter release that advertises `systemPrompt`.

### D8 — Muse's Workflow tool is off (2026-11-16, w6/129)

On production from 2026-11-15 22:41 to 2026-11-16 12:30 UTC, three of 19 Muse sessions called `workflow`. Each ended its turn 2 to 3 s later and was recorded as completed with its work undone: three `rt-*` routine runs opened no pull request. Every Muse session that never called it finished its work.

Muse's Workflow tool only runs in the background. Its launch result tells the model that "the workflow runs in the background and its completion is delivered to this conversation", and that "the result is delivered automatically and wakes you even after you end the turn". No Muse setting makes the tool wait for its result.

muse-code-acp 0.11.0 answers ACP `session/prompt` as soon as the launching turn ends. It goes on reporting the workflow's cards only while it keeps the Muse host, which is 60 seconds after the prompt. It never streams the turn Muse starts to deliver the result, and it refuses an ordinary prompt while that turn runs (the adapter's `docs/async-tasks.md` and `docs/goal-extension.md`). The driver ends a turn when its prompt is answered. So no wait on the driver side can bring a workflow's result into a turn.

The driver therefore writes `run.workflow_trigger_mode: "off"` into `~/.config/muse/settings.json` together with the model, before the adapter starts. Other keys are kept. Muse then offers no Workflow tool, and its prompt tells the model that "Workflows are disabled for this run". A Devin session keeps working until its work is done; with the tool off, a Muse session does all its work inside the turn the driver waits on, except a command Muse's `bash` moves to the background (below).

The 2026-11-16 probe ran Muse 1.4.14-R7309.1 (`muse-aarch64-linux`, the pinned SHA-256) under muse-code-acp 0.11.0, in `node:22-bookworm-slim` as uid 10001. It set the profile's session config over ACP and pointed the model at a stub Responses endpoint. By default, the first model request offered 26 tools, including `muse.workflow`. With the setting it offered 25 and no `muse.workflow`.

**Production check, 2026-11-17 (w6/129).** After the deploy that carried this (pin `db48cde2bae9`), none of the 12 Muse routine runs called `workflow`, and each of the seven `rt-*` runs opened its pull request or reported that it had nothing to change. One other routine ended its turn the same way without a workflow: Muse's `bash` moved `yarn test` to the background, saying its output "wakes you even after you end the turn", the agent ended its turn to wait, and the adapter recorded the command's outcome as unknown (`beancount-rt-flaky-test-fixer`, session `ags-dbu5g38gt2jc73djdk80`). The setting cannot prevent that; the adapter hold below does.

Workflows can come back once the adapter holds the prompt until background work, and the turn that reports it, have finished ([w6/m434](../.pm/w6/blocked/m434/README.md)).

## Consequences

- _Amended 2026-12-12:_ On `muse-ember-1.1` (Standard mode only), Meta does not train on session data, so `requiresDataUseAcknowledgement` is removed from the `muse` profile (the underlying workspace acknowledgement mechanism stays for any future contributor-tier profile). Previously (2026-11-13 to 2026-12-12 on `muse-spark-1.3-contributor`), Meta trained on session data, w7/m391 amended [ADR091](ADR091-agent-model-pricing.md) D8 and the privacy policy, and w7/m392 kept Muse off until an admin acknowledged it.
- One bex key carries every workspace's Muse traffic within 150 requests and 3M tokens per minute; w7/m391 caps concurrent Muse sessions.
- **Open:** Meta's terms for running Muse Code on behalf of other people's code in a hosted service were not found. This needs a check before Muse is enabled outside first-party workspaces. Also update the Muse Code sentence in `bex-co/eden-cms-v2` `pages/privacy-policy.md` Section 5 once `muse-ember-1.1` is deployed.
