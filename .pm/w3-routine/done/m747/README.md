# w3-routine · m747 — Render CLI v2.40.0: adopt it, with `sandboxes suspend` working and the alpha ports and shared-filesystem commands refused by name

**Worker:** worker3 **Goal:** the `bex` launcher runs Render CLI v2.40.0: its `sandboxes suspend [--wait]` works against bex, its alpha ports and shared-filesystem commands say plainly that bex does not offer them, no help text names Render at any terminal width, and the scheduled schema-drift job's CLI check passes. **Status:** done (2026-12-03: the pin is v2.40.0, `sandboxes suspend` was walked on production on four surfaces, and the ports and shared-filesystem requests are refused by name; `w3-routine/185` owns suspends that outlast `--wait`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Move the pin to Render CLI v2.40.0 (`ef8c8b9e…`): `go.mod`, the values in `UPSTREAM_RENDER_CLI.md`, the toolchain — **DONE** | 30m | — |
| [t002](done/t002.md) | Re-diff the seams in "Updating the pin" steps 2–9: help tree and `ea` names, wire transport, telemetry, skills, branding — **DONE** | 60m | t001 |
| [t003](done/t003.md) | `sandboxes suspend [--wait]` (v2.39.0) against bex's `POST /v1/sandboxes/{id}/suspend`, with contract tests on both sides — **DONE** | 45m | t002 |
| [t004](done/t004.md) | `sandboxes ports expose|hide|list` and `create --expose-ports` (v2.40.0, alpha on Render): a refusal that names the feature, and a watch row — **DONE** | 45m | t002 |
| [t005](done/t005.md) | `--shared-filesystem` and `shared-filesystems list` (v2.40.0, alpha): refused by name; the checklist walked for both releases — **DONE** | 40m | t003, t004 |
| [t006](done/t006.md) | Render parity — the new CLI commands against REST, and the refusals against Render's contract — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t007, t008 |

## Definition of done

1. `bex --version` names v2.40.0, and `lego/cli/UPSTREAM_RENDER_CLI.md` records the release, commit `ef8c8b9e…` and date.
2. `bex sandboxes suspend <id>` and `--wait` end with the sandbox `suspended` on bex; the running, already-suspended and not-running cases are pinned by contract tests on both sides, and the measured `--wait` timings are in the checklist.
3. `bex sandboxes ports expose|hide|list`, `sandboxes create --expose-ports`, `sandboxes create --shared-filesystem` and `shared-filesystems list` each print a refusal naming the feature and exit non-zero; none answers a bare 404 and no flag is ignored.
4. `docs/cli-compatibility-checklist.md` has a row for every command and flag v2.39.0 and v2.40.0 added.
5. `bash scripts/render-schema-drift.sh` reports no CLI release drift; `cd lego/cli && go test ./...` and `bash scripts/ops/bex-cli-validate.sh` pass.

## Outcome (2026-12-03)

**Triage:** work. `lego/cli/go.mod` pinned v2.38.0, and `render-oss/cli`'s newest release on 2026-12-03 was still v2.40.0 (`ef8c8b9e5287284fbd40a48d133b3a2c90b9ca81`, 2026-12-01), so nothing newer had to be taken in.

**One premise was wrong, and the plan stands on another.** This milestone was filed on the reading that Render's SDK changelog labels every ports method alpha. Read on 2026-12-03, neither the v1.12.0 release notes nor `typescript/CHANGELOG.md` and `python/CHANGELOG.md` at the v1.12.0 tags carry such a label, and neither does the CLI's help or changelog for the ports commands (only shared filesystems are called alpha there). What does hold: render.com/docs/sandboxes § Beta limitations still says "Sandboxes do not yet provide public URLs for accessing applications running inside them", with early access on request; Render's public OpenAPI has no ports operation; and the CLI's generated type calls a sandbox's `exposedPorts` "present when the workspace can use sandbox ingress". That is early access by workspace, which ADR104 § Out of scope keeps outside the parity bar, so ports are refused by name as planned. ADR104, ADR018 and the checklist record this reading and not the alpha label. Whether bex builds sandbox ports before Render's docs or OpenAPI carry them is the user's call, as the note under "Notes / risks" says.

**t001: the pin** is v2.40.0 (module `v1.1.3-0.20261201014134-ef8c8b9e5287`) in `go.mod`, `UPSTREAM_RENDER_CLI.md`, `scripts/ops/bex-cli-build.sh` and `scripts/ops/bex-cli-validate.sh`. Upstream kept Go 1.27.4, so `lego/go.work` did not move. `golang.org/x/net` v0.63.0 came with it. `go mod tidy` added `golang.org/x/crypto/openpgp v0.1.0-deprecated`: `golang.org/x/crypto` v0.59.0, which the last bump brought, moved its `openpgp` package into that module, and a test of `sigstore/rekor` imports it. It is in the module graph and not in the binary.

**t002: the seams of "Updating the pin", steps 2 to 9.**

- 2: `RootCmd` is exported. v2.40.0 adds a root command, `shared-filesystems` (alias `sfs`); neither is a Bex-native name. The record's list of native names was missing `agent` and `s3` and now has them.
- 3: `isRootVersionRequest`, `pkg/client/version`, `internal/updatenotice` and `cmd/execution.go` are unchanged; no new caller of `cfg.RepoURL`.
- 4: the help template keeps both strings the overlay replaces. v2.39.0 wraps flag descriptions to the terminal width, as it already wrapped DETAILS. The task expected a wrap to split a phrase the overlay matches. It cannot: the overlay rewrites `Long`, `Example` and each flag's `Usage` before upstream wraps them. `TestHelpNamesBexAtNarrowWidths` draws the root's page and the nine pages the two releases added at 80 and 40 columns. All 221 help pages were walked once at both widths: 38 lines mention Render at each (`render.yaml`, `RENDER_*` names, `ea objects`' `.render/objects/`, bex's own `s3` and `skills remove` help, Workflows pages) and none is a `render <command>` reference.
- 5: `pkg/sandbox/sse.go` is unchanged. `repo.go` adds the suspend request and decodes `sandboxDetailResponse` on create and read; the new operation paths are ports, shared filesystems, suspend, hosted repositories and flow-run signals. The log read's `resource` became optional.
- 6, 7: `pkg/analytics`, `internal/analyticsnotice`, the telemetry input, `pkg/skills` and `cmd/skills*.go` are unchanged.
- 8: `bash scripts/ops/bex-cli-validate.sh` and `cd lego/cli && go test ./...` pass. `scripts/ops/bex-cli-auth-e2e.sh` could not run on dev-3, whose device page is the dashboard (not started); the device login ran on production in the walk below.
- 9: the `ea` tree is unchanged. Both inventory greps were run: three new hits, all help text the overlay rewrites.

**t003: suspend.** No server change: bex-api has served `suspend-sandbox` since round 9. `lego/cli/testdata/sandbox-suspend-contract.json` records its answer for a sandbox in each status (running, suspending, suspended, creating, resuming, errored, missing). `TestPinnedSandboxSuspendSendsTheContractAndPrintsTheSandbox`, `…WaitReadsUntilSuspended` and `…PrintsBexRefusals` drive the pinned command against it, and `TestPinnedCLISuspendReadsBexAnswers` replays it against bex-api. The not-running code is Render's `sandbox_not_running`. dev-3 has no sandbox runtime (dev-9 holds the cluster's), so the timings are production's, where the suspend route already was: 12.5 s for a new sandbox, 47.6 s with 1 GiB written, and with 4 GiB the command exited 1 at 60.8 s and the suspension completed about 117 s after it began. Filed as `w3-routine/185`; the checklist row is `[~]` for it.

**t004, t005: the refusals.** `sandbox.NotOfferedRoutes` answers the four ports routes and `GET /v1/shared-filesystems` with a named 404 (`SANDBOX_PORTS_UNSUPPORTED`, `SHARED_FILESYSTEMS_UNSUPPORTED`), mounted by the composition root as the sandbox-credential refusals were until w2/m532. A create carrying `exposedPorts` or `sharedFilesystems` answers a 400 naming the feature, the field and the flag; before, the routes answered a bare "not found" and the create `unknown field`. Deviations from the task text:

- The refusal does not read the sandbox. It is the same for every id, so it tells nobody whether one exists, which is what the step's authorization was for. The scope and API-key gates still apply (a key needs the sandbox view permission to list and manage to expose or hide), and a caller with no credential gets 401.
- The refused routes are not sandbox operations in the rate table (Render's table has no row for them), so a refusal spends the general budget.
- The client sends `protocol: "tcp"`, lower case.
- The checklist has no header counts to update.

`lego/cli/testdata/sandbox-not-offered-contract.json` ties both sides: `TestPinnedPortsAndSharedFilesystemCommandsPrintBexRefusals` (the pinned commands) and `TestPinnedCLIPortsAndSharedFilesystemsAreRefusedByName` (bex-api's composed server). Walked with the real binaries on dev-3; its bex-api mounts no sandbox route without a runtime, so the two create flags were walked against a second bex-api from the same binary with a runtime URL nothing listens on. The lines are in the checklist. Production gets them with its next deploy.

**t006: Render parity.** On production, a suspend of a running sandbox answered alike on the CLI, REST (202), GraphQL `suspendSandbox` (`true`) and MCP `suspend_sandbox` (`{"suspended":true}`), each reading `suspending` and then `suspended` 10 to 11 s later; an already suspended one succeeded on all four, and a terminated one was refused on all four with `sandbox_not_running` and one message. The refusals read the same on REST and through the CLI, and GraphQL and MCP have no verb or argument for ports or shared filesystems. ADR018's operation omissions name both features with the date and sources. The one drift is `w3-routine/185`.

**t007: simplify.** The width test reuses the prompt tests' pseudo-terminal helper, which now takes a width; `runBex` and the width test share one hermetic command; both launcher contract tests share one refusal type and printed line and the existing request comparer; the api contract test uses the package's `do`.

**t008: test coverage.** Each mutation was applied alone and reverted:

| Mutation | Failed by |
| --- | --- |
| A ports route is not mounted | `TestPinnedCLIPortsAndSharedFilesystemsAreRefusedByName` |
| The create stops refusing the two fields | `TestCreateRefusesPortsAndSharedFilesystemsAndTakesAnEmptyList`, `TestPinnedCLIPortsAndSharedFilesystemsAreRefusedByName` |
| An empty `exposedPorts` list is refused too | `TestCreateRefusesPortsAndSharedFilesystemsAndTakesAnEmptyList` |
| The refusal's sentence changes | both of the above |
| The not-running refusal changes its words, or loses Render's code | `TestPinnedCLISuspendReadsBexAnswers` (creating, resuming, errored) |
| A pausing runtime reads as `running` | `TestPinnedCLISuspendReadsBexAnswers` (running, suspending) |
| The contract's suspend query, read statuses or a ports request differ from what the client sends | the three `TestPinnedSandboxSuspend…` tests, `TestPinnedPortsAndSharedFilesystemCommandsPrintBexRefusals` |
| The overlay stops rewriting a quoted command reference | `TestHelpNamesBexAtNarrowWidths` (four pages) |

Letting the service pass a `creating` sandbox on to the runtime changes nothing a test can see: the runtime's own conflict is mapped to the same refusal.

**t009: the definition of done.**

1. `bex --version` from the tree prints `compatible with Render CLI v2.40.0`; `UPSTREAM_RENDER_CLI.md` has the release, commit and module version.
2. `bex sandboxes suspend <id>` and `--wait` ended `suspended` on production; the running, already-suspended and not-running cases are pinned on both sides; the timings are in the checklist.
3. The six commands and flags print a refusal naming the feature and exit 1, on dev-3 with the real binaries and in the two-sided contract.
4. The checklist's v2.38.0 → v2.40.0 section and command rows cover every command and flag the two releases added.
5. `bash scripts/render-schema-drift.sh` ends "Render CLI pin v2.40.0 is the latest upstream release"; `cd lego/cli && go test ./...` and `bash scripts/ops/bex-cli-validate.sh` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3-routine`, 2026-12-02, item 2, filed by `/pmx 1,2,3,4 to w3-routine`. Evidence: `render-oss/cli` releases v2.39.0 (2026-11-24) and v2.40.0 (2026-12-01) and the drift script's failure. Precedent: `w22/m604` (v2.38.0).
- **Goal linkage:** `.pm/DO_NOT_DO.md`: bex builds no CLI of its own; Render's official CLI, unmodified, is the fifth parity surface and `docs/cli-compatibility-checklist.md` grades it ([ADR018 § A fifth surface](../../../../docs/ADR018-render-parity.md)).
- **Expected outcome:** a `bex` user can suspend a sandbox from the terminal, and the drift job's `render-schema` job is green once `w3-routine/m746` has also landed.
- **Why now:** the pin is two releases behind, and after `w3-routine/m746` it is the only red line left in the scheduled job.
- **Render parity task included:** the launcher is a user-facing surface, and t004 and t005 add REST refusals.

## Notes / risks

- **Recorded as the proposal's recommendation, not a user decision:** sandbox ports and shared filesystems are refused by name and not built, because Render labels both alpha (SDK v1.12.0 changelog; `cmd/sharedfilesystems.go`) and ADR104 keeps early-access sandbox features outside the parity bar. bex did serve one alpha contract before, sandbox credentials (ADR122), on an explicit user decision; the same decision would reopen ports.
- v2.39.0 wraps help paragraphs to the terminal width, which can split a phrase the branding rewrites match. t002 tests narrow widths.
- The dev cluster's sandbox leg may be held by another `dev-N` (see `w3-routine/m405`'s gate). t003 then measures on production after the pin carries the change.
- Releasing a new `bex-cli/v*` is `/release`, not this milestone.
