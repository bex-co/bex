# w8-routine · m783 — Render CLI v2.41.1: adopt it, with a 60-second sandbox idle timeout accepted and `shared-filesystems create` refused by name

**Worker:** worker8 **Goal:** the `bex` launcher runs Render CLI v2.41.1. A sandbox created with `--idle-timeout 60` runs on bex and suspends a minute after its last command, as on Render; the alpha `shared-filesystems create` says plainly that bex does not offer shared filesystems; and the scheduled schema-drift job is green again. **Status:** done (2026-12-05; production walk on pin `5d12d65a8c7e`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Move the pin to Render CLI v2.41.1 (`3b196c74…`): `go.mod`, the values in `UPSTREAM_RENDER_CLI.md`, the validate script, the toolchain — **DONE** | 30m | — |
| [t002](done/t002.md) | Re-diff the seams in "Updating the pin" steps 2–9 for v2.41.0 and v2.41.1: help tree, wire transport, telemetry, skills, branding — **DONE** | 50m | t001 |
| [t003](done/t003.md) | `shared-filesystems create --name` (v2.41.0, alpha): `POST /v1/shared-filesystems` refused by name, with contract tests on both sides — **DONE** | 40m | t002 |
| [t004](done/t004.md) | Lower the sandbox idle-timeout floor to 60 s on REST, GraphQL and MCP, after re-reading Render's four sources — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Docs: the checklist rows for both releases, ADR018's pin record and omissions, ADR014/ADR104, round 10's follow-up — **DONE** | 30m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Production walk: a 60 s sandbox suspends a minute after its last exec, 59 is refused, `sfs create` is refused by name — **DONE** | 30m | t008 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t009 |

Total: **10 tasks, about 5h10m**.

## Definition of done

1. `bex --version` names v2.41.1. `lego/cli/go.mod`, `lego/cli/UPSTREAM_RENDER_CLI.md` and `scripts/ops/bex-cli-validate.sh` pin commit `3b196c743abfc16e1894d0cf776a20dcbe08a725`, and `lego/cli/README.md` names v2.41.1. `cd lego/cli && go test ./...` and `bash scripts/ops/bex-cli-validate.sh` pass.
2. `bash scripts/render-schema-drift.sh` exits 0.
3. `bex sandboxes create --idle-timeout 60` succeeds against bex, and the sandbox reads `idleTimeoutSeconds: 60` on REST, GraphQL and MCP. `idleTimeoutSeconds: 59` is refused: `400` with the range in its message and `minimumNonZero: 60` on REST, and Render's `invalid_idle_timeout_seconds` on GraphQL `createSandbox` and MCP `spawn_sandbox` (the pinned CLI refuses 59 itself before it sends anything). The code was `SANDBOX_IDLE_TIMEOUT_INVALID` until w8-routine/424 (`f3dc598d1e`); REST carries no code while Render's public OpenAPI pin lacks it (w8-routine/411). On production, that sandbox goes `suspending` about a minute after its last exec, and the next exec resumes it.
4. `bex shared-filesystems create --name <name>` and `bex sfs create --name <name>` print a refusal naming the feature with `SHARED_FILESYSTEMS_UNSUPPORTED` and exit non-zero, never a bare 404. A contract test drives the pinned command, and another replays the request against bex-api's composed server.
5. `docs/cli-compatibility-checklist.md` has a row for every command and flag v2.41.0 and v2.41.1 added or changed. ADR018's `idleTimeoutSeconds` row says 60–86400 and names the sources read, ADR018 § Render operation omissions names the shared-filesystem create, and `docs/ADR018/surface-pins-and-corrections.md` records the bump.

## Outcome (2026-12-05)

**Triage:** work. On `71f771d8c1` the premise held: `render-oss/cli`'s newest release was still v2.41.1 (`3b196c743abf`), the pin was v2.40.0 (`lego/cli/go.mod:16`), `minIdleTimeout` was 300 (`lego/backend/internal/sandbox/idle.go:42`), and `NotOfferedRoutes` had no `POST /v1/shared-filesystems` (`notoffered.go:54`).

**t001: the pin** is v2.41.1 (module `v1.1.3-0.20261203231557-3b196c743abf`) in `go.mod`, `UPSTREAM_RENDER_CLI.md`, `README.md`, `scripts/ops/bex-cli-build.sh` (the embedded `cfg.Version`, which the task's file list missed) and `scripts/ops/bex-cli-validate.sh`. Upstream kept Go 1.27.4 and its `go.mod` did not change, so `lego/go.work` stayed, and `go mod tidy` moved nothing else. The pin move alone turned `TestHelpNamesBexAtNarrowWidths/shared-filesystems` red (t002).

**t002: the seams of "Updating the pin", steps 2 to 9** (`git diff v2.40.0 v2.41.1`, 14 commits, 39 files):

- 2: `RootCmd` is exported. No new root command: `create` joins `shared-filesystems` (`cmd/root.go`). No Bex-native name collides.
- 3, 6, 7: `isRootVersionRequest`, `pkg/client/version`, `internal/updatenotice`, `cmd/execution.go`, `pkg/analytics`, `internal/analyticsnotice`, `pkg/skills`, `cmd/skills*.go`, `pkg/command` and `pkg/config` are unchanged; no new caller of `cfg.RepoURL`.
- 4: the help template is unchanged. The `shared-filesystems` page now names its create mid-sentence ("Create a shared filesystem with render shared-filesystems create --name NAME"), which no overlay rule reached, so the page named Render at both widths. The overlay gained `with render ` → `with bex ` (`branding.go`, `TestRewriteTextBrandingPhrases`), and the width test draws the `shared-filesystems create` page too. `workflows versions release` is not drawn: its DETAILS say "Render:", as every Workflows page does, a recorded residual. The create's help has no `render.com/docs` link, no `~/.render/` path and no `RENDER_CLI_CONFIG_DIR` advice.
- 5: `pkg/sandbox/repo.go` and `sse.go` are unchanged. New operations: `POST /sandboxes/{id}/execs/{execId}/stop`, which bex-api serves (w3-routine/m749) and no command sends, and `POST /shared-filesystems` (t003). The Workflows client reads `POST /workflowversions` as a 201 and a version's `commitId`.
- 8, 9: `bash scripts/ops/bex-cli-validate.sh` and `cd lego/cli && go test ./...` pass. The `ea` tree is unchanged. The three inventory greps of `docs/bex-cli.md` yield the same hits as at v2.40.0 (two moved line numbers, neither cited). `scripts/ops/bex-cli-auth-e2e.sh` did not run: there is no dev environment (below).

**t003: `shared-filesystems create`.** The pinned command takes no argument and requires `--name`; it sends `POST /v1/shared-filesystems` with `{"ownerId", "name"}`. bex-api answered it with the router's `405 method not allowed`, not the bare 404 the note expected. `NotOfferedRoutes` now answers it `404 SHARED_FILESYSTEMS_UNSUPPORTED`, and the scope table (`OpClassWrite`) and key table (`KeySandboxesManage`) have its rows. The contract file has a `shared-filesystems create` entry; `TestPinnedPortsAndSharedFilesystemCommandsPrintBexRefusals` drives the pinned command against it (`Error: received response code 404 (SHARED_FILESYSTEMS_UNSUPPORTED): shared filesystems are not available on bex yet`, exit 1) and `TestPinnedCLIPortsAndSharedFilesystemsAreRefusedByName` replays it through the composed server (401 with no credential). `TestNotOfferedSharedFilesystemCreateNeedsSandboxManage` holds the 403 for a key with sandbox view only. With the route removed, the composed-server test fails on the count and, with the count adjusted, on `405`.

**t004: the floor.** Re-read 2026-12-05: the OpenAPI (re-fetched, still sha256 `8965bb50…`) says 60; Render CLI v2.41.0 says 60 (`afbc565`); `render-oss/sdk` `main`'s generated clients say 60; render.com/docs/sandboxes-creating and both SDK reference pages still say 300. `minIdleTimeout` is 60, so 60–86400 is honored on REST, GraphQL and MCP and 1–59 refused with `SANDBOX_IDLE_TIMEOUT_INVALID` and `minimumNonZero: 60`. No description on the three surfaces repeated the range. One deviation from the task: the open-stream heartbeat was one minute, "well under the 300 s minimum". With a 60 s window a sweep could find a long file transfer's last touch a window old and suspend under it (an exec is also held by the command registry, a transfer is not), so the heartbeat is 20 s (`TestHeartbeatKeepsAnOpenStreamInsideTheShortestIdleWindow`). The sweeper test has a 60 s sandbox untouched for 61 s (suspended) and one touched 59 s ago (not).

**t005: docs.** The checklist has a v2.40.0 → v2.41.1 section with a row for every command and flag the two releases added or changed, and its `--idle-timeout`, `shared-filesystems` and `workflows versions` rows moved. ADR018's `idleTimeoutSeconds` row reads 60–86400 and names each source and its reading, the shared-filesystem omission names the create, and `surface-pins-and-corrections.md` records the bump. ADR014 (contract and heartbeat), ADR104 (row, D10, Out of scope, the diagram's pin), round 10 § 3, `docs/bex-cli.md` and the pin record's step text follow. No document gives 300 as bex's floor except as dated history.

**t006: Render parity.**

| Surface | `idleTimeoutSeconds: 60` | `idleTimeoutSeconds: 59` | `shared-filesystems create` |
| --- | --- | --- | --- |
| Pinned CLI v2.41.1 | sends it | refused by the client: `invalid idle timeout 59: use 0 to disable, or 60 to 86400 seconds`, no request | `404 (SHARED_FILESYSTEMS_UNSUPPORTED): shared filesystems are not available on bex yet`, exit 1 |
| REST | 201, reads 60 | 400 `bad_request`, the range in the message, `params.minimumNonZero: 60`, no `code` (not in Render's errorCode vocabulary, w8-routine/411) | `POST /v1/shared-filesystems` the same 404 and code |
| GraphQL `createSandbox` | reads 60 | `SANDBOX_IDLE_TIMEOUT_INVALID`, `minimumNonZero: 60` | no verb |
| MCP `spawn_sandbox` | reads 60 | `SANDBOX_IDLE_TIMEOUT_INVALID: …` | no tool |
| Dashboard | the drawer formats 60 as `1m` (`formatSeconds`, `sandbox-view.ts:176`) | no create form | none |
| Render | OpenAPI, CLI and SDK clients 60; docs and SDK reference pages 300 | Render's SDK schema names `invalid_idle_timeout_seconds` | alpha, 201/200 by name |

The REST 400 for 59 is the DoD's `SANDBOX_IDLE_TIMEOUT_INVALID` in its message and params, without the code, as for every create-sandbox refusal outside Render's vocabulary. `grep -rn "300" dashboard/src | grep -i idle` finds only a service's auto-sleep presets. One drift is filed: **w8-routine/424**, Render's `invalid_idle_timeout_seconds`.

**t007: simplify.** The changes were already small; one REST row that repeated the resolve test's 300 was dropped. A heartbeat derived from each sandbox's own window would spare a store write every 20 s per open stream on long windows; it was not taken, since the write is one upsert and the fixed interval is simpler.

**t008: test coverage.** Each mutation was applied alone and reverted:

| Mutation | Failed by |
| --- | --- |
| The floor back at 300 | `TestIdleTimeout`, `TestIdleTimeoutAgreesAcrossGraphQLAndMCP`, `TestResolveIdleTimeout` |
| The floor at 59 | the three above and `TestSandboxCLIv235FlagsReachNamedAnswersThroughTheComposedServer` |
| The heartbeat back at one minute | `TestHeartbeatKeepsAnOpenStreamInsideTheShortestIdleWindow` |
| The create route removed from `NotOfferedRoutes` | `TestPinnedCLIPortsAndSharedFilesystemsAreRefusedByName` (count; with the count adjusted, `405`) |
| The create's key row at sandbox view | `TestNotOfferedSharedFilesystemCreateNeedsSandboxManage`, `TestKeyPermissionWritesNeedAWriteAction` |
| The contract's create body says `title` | `TestPinnedPortsAndSharedFilesystemCommandsPrintBexRefusals` |
| The `with render ` overlay rule removed | `TestRewriteTextBrandingPhrases`, `TestHelpNamesBexAtNarrowWidths/shared-filesystems` |
| The create page dropped from the width test's list | nothing else: that entry is the only test drawing the page at both widths, and the parent page's entry still checks the create's examples |

**No dev environment.** `bash scripts/dev-env.sh 8 status` finds nothing up, and it cannot come up on this host: `kind`, `kubectl` and `helm` are not installed and `fs.inotify.max_user_instances` is 128 (the AGENTS.md floor is 512, the same gate as w8-routine/m160 and w8-routine/m161). The two-sided contract stands in for t003's dev walk, and t009 walks production.

**t009: production walk** (2026-12-05 12:00–12:09 UTC, pin `5d12d65a8c7e`, unchanged through the walk; QA user in `bex-canary`, `bex` built from `main` at `dc6b0f8b44`, `bex vdev`, "compatible with Render CLI v2.41.1"). One sandbox, `sbx-dc9vptddeenc73d9r2b0` (`m783-idle60`, default plan `1c-2g`, the workspace's default group, `--timeout 3600` as a safety net), terminated at the end.

| Check | Result |
| --- | --- |
| `bex sandboxes create --idle-timeout 60 --wait` | `running` in 7 s, `idleTimeoutSeconds: 60`; REST `GET /v1/sandboxes/{id}`, GraphQL `sandbox(id:)` and MCP `list_sandboxes` all read 60 |
| Idle suspend after the first exec | exec ended 12:01:16; the sweeper's `Suspended` event 12:02:23 and REST `suspending` at +67 s, `suspended` at +77 s |
| Resume | the next `bex sandboxes exec` ran and exited 0 in 5.0 s (`Resuming` event, then the command) |
| Idle suspend after a resumed exec (two more cycles) | the sweeper suspended 64 s and 68 s after the exec, inside the window, but both suspends were lost and the sandbox stayed `running`; the next sweep's suspend took, so `suspending` came at +96 s and +116 s. That is the open w3-routine/194 (a suspend of a resumed sandbox is accepted and lost), not the floor: the timeline (GraphQL `sandboxEvents`) shows each lost `Suspended` event and the retry 30 s and 47 s later |
| `idleTimeoutSeconds: 59` | the pinned CLI refuses it itself (`invalid idle timeout 59: use 0 to disable, or 60 to 86400 seconds`, exit 1); REST `400 bad_request` with the range and `params.minimumNonZero: 60`, no code; GraphQL `createSandbox` `invalid_idle_timeout_seconds` with `minimumNonZero: 60`; MCP `spawn_sandbox` `invalid_idle_timeout_seconds: …`. REST, GraphQL and MCP lists then held only the 60 s sandbox |
| `bex sfs create --name m783-probe`, `bex shared-filesystems create --name m783-probe` | both `Error: received response code 404 (SHARED_FILESYSTEMS_UNSUPPORTED): shared filesystems are not available on bex yet`, exit 1, in json and text output; REST `POST /v1/shared-filesystems` the same 404 and code |
| Cleanup | `bex sandboxes stop` exit 0; REST and GraphQL read `terminated` at 12:08:40. `bex logout` revoked the CLI's device grant, the Kratos session was logged out, and the jars and config were deleted |

**t010: closeout.** On 2026-12-05: `bash scripts/render-schema-drift.sh` exits 0, `cd lego/cli && go test ./...` and `bash scripts/ops/bex-cli-validate.sh` pass, the pin files name `3b196c743abf…`, and the documents of the definition of done's item 5 carry the bump.

## Unblock (2026-12-05, verified evidence, not a user decision)

- **Affected:** t009, then t010; the definition of done's item 3.
- **Finding:** the gate `pin must carry ab308ca84c` holds. The newest pin on `origin/main` is `85273133c8` (`chore(deploy): pin platform images to 5d12d65a8c7e`, 2026-12-05 11:00Z), and `git merge-base --is-ancestor ab308ca84c 5d12d65a8c7e` succeeds. The same pin carries w8-routine/424's `f3dc598d1e`.
- **Expectation amended:** w8-routine/424 ([done/424.md](../424.md)) moved the GraphQL and MCP refusal of an out-of-range idle timeout to Render's `invalid_idle_timeout_seconds` (Render's SDK schema names it for a value outside 60–86400). The definition of done's item 3 and t009's step 3 now expect that code on GraphQL and MCP, and on REST the codeless `400` with the range and `minimumNonZero: 60`, which is what w8-routine/424 shipped. The refusal itself is unchanged.
- **Status:** pending verification. A deployed pin is not proof that the definition of done holds on production.
- **Remaining gates:** none. **Next:** t009 as the QA user in `bex-canary` (default plan, terminate the sandbox, log out), then t010.

## Source + Goal linkage

- **Source:** inbox note [w8-routine/423](../423.md), filed by `/loopx w8-routine` while closing w8-routine/m442 on 2026-12-05, and promoted by `/loopx w8-routine` the same day.
- **Triage evidence (2026-12-05, `34931b9411`):**
  - **The pin is behind.** `lego/cli/UPSTREAM_RENDER_CLI.md:5` and `scripts/ops/bex-cli-validate.sh:9-11` name v2.40.0 (`ef8c8b9e…`). `render-oss/cli`'s newest release is v2.41.1 (`3b196c743abfc16e1894d0cf776a20dcbe08a725`, published 2026-12-03 23:30 UTC); v2.41.0 came out 2026-12-03 21:57 UTC.
  - **v2.41.0** adds alpha `render shared-filesystems create` (alias `sfs create`), which takes `--name` and no argument (`cmd/sharedfilesystemscreate.go`, `Args: cobra.NoArgs`), and sends `POST /shared-filesystems` (`pkg/client/client_gen.go` `NewCreateSharedFilesystemRequest`). Render's create is idempotent by name, 201 then 200 (`pkg/sharedfilesystem/repo.go`). bex routes only `GET /v1/shared-filesystems` to `SHARED_FILESYSTEMS_UNSUPPORTED` (`lego/backend/internal/sandbox/notoffered.go:54`), so the create meets the router's bare 404.
  - **v2.41.0** changes `render sandboxes create --idle-timeout` to accept 60 through 86400 (`cmd/sandboxcreate.go:59` at `v2.41.1`: "invalid idle timeout %d: use 0 to disable, or 60 to 86400 seconds"). bex keeps `minIdleTimeout = 300` (`lego/backend/internal/sandbox/idle.go:42`), so a create the pinned CLI now allows is refused by bex. Round 10 ([openapi-rebaseline-round10.md § 3](../../../../docs/render-artifacts/openapi-rebaseline-round10.md)) and ADR018's `idleTimeoutSeconds` row recorded that "a second source or a live answer saying 60 lowers the floor"; the OpenAPI already said 60, and the CLI is the second source.
  - **v2.41.0** also adds `--manifest` on `render workflows versions release` and two workflow-release fixes; **v2.41.1** makes `render workflows dev` validate request hosts and origins. Workflows are off the roadmap (`.pm/DO_NOT_DO.md`, "Workflows & tasks"), so these need only the launcher's existing treatment of the workflows tree and `[-]` checklist rows.
  - **The dashboard has no sandbox create form with an idle timeout.** It only shows `idleTimeoutSeconds` (`dashboard/src/features/sandbox-group-pages/components/sandbox-drawer.tsx:589`). The agent environment's idle timeout (`dashboard/src/features/agent-environment/components/idle-timeout-section.tsx`) is Devin's 5–120 minute setting, and `dashboard/src/features/services/lib/idle-timeout.ts` is a service's auto-sleep window; neither is this floor. t006 confirms nothing in the dashboard repeats the 300.
  - **Sizing:** a pin move and its seam walk, a new refusal with contract tests on both sides, the floor on three API surfaces, five documents, the closing tasks and a production walk after a pin move. About 5h across 10 tasks, more than one sitting.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). The `bex` CLI is Render's CLI at a pin ([lego/cli/UPSTREAM_RENDER_CLI.md](../../../../lego/cli/UPSTREAM_RENDER_CLI.md)), so a command upstream now allows must work on bex or be refused by name. Sandbox idle timeouts follow [ADR014 D4](../../../../docs/ADR014-sandboxes.md#d4--idle-hibernate--gateway-observed-autopause) and [ADR104](../../../../docs/ADR104-sandbox-render-parity.md).
- **Expected outcome:** a customer copying `render sandboxes create --idle-timeout 60` from Render's CLI gets a sandbox that suspends after a minute idle on bex too. `bex sfs create` explains that shared filesystems are not offered instead of printing a bare not-found. The schema-drift job is green, so the next upstream change turns it red on its own.
- **Why now:** the drift job is red on this release alone. While it stays red, a new upstream CLI release or OpenAPI change lands without anyone being told.
- **Render parity task:** included. The floor changes a value REST, GraphQL and MCP accept and the CLI sends, and the refusal is a new answer on REST; both are compared with Render's contract and with each other.

## Notes / risks

- The note's done-when wrote `bex shared-filesystems create <name>`. Upstream takes `--name` and refuses a positional argument, so the check is `--name`.
- Render's docs page and SDK reference pages said 300 on 2026-12-03 (round 10). t004 re-reads them. If they still say 300, the floor still drops to 60: the OpenAPI and the CLI that bex ships both say 60, which is the condition round 10 set, and a customer's own `bex` sends 60 without warning. The ADR018 row records which sources say what on the date read.
