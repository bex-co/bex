# w8 · m783 — Render CLI v2.41.1: adopt it, with a 60-second sandbox idle timeout accepted and `shared-filesystems create` refused by name

**Worker:** worker8 **Goal:** the `bex` launcher runs Render CLI v2.41.1. A sandbox created with `--idle-timeout 60` runs on bex and suspends a minute after its last command, as on Render; the alpha `shared-filesystems create` says plainly that bex does not offer shared filesystems; and the scheduled schema-drift job is green again. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Move the pin to Render CLI v2.41.1 (`3b196c74…`): `go.mod`, the values in `UPSTREAM_RENDER_CLI.md`, the validate script, the toolchain | 30m | — |
| [t002](t002.md) | Re-diff the seams in "Updating the pin" steps 2–9 for v2.41.0 and v2.41.1: help tree, wire transport, telemetry, skills, branding | 50m | t001 |
| [t003](t003.md) | `shared-filesystems create --name` (v2.41.0, alpha): `POST /v1/shared-filesystems` refused by name, with contract tests on both sides | 40m | t002 |
| [t004](t004.md) | Lower the sandbox idle-timeout floor to 60 s on REST, GraphQL and MCP, after re-reading Render's four sources | 45m | t001 |
| [t005](t005.md) | Docs: the checklist rows for both releases, ADR018's pin record and omissions, ADR014/ADR104, round 10's follow-up | 30m | t003, t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006, t007 |
| [t009](t009.md) | Production walk: a 60 s sandbox suspends a minute after its last exec, 59 is refused, `sfs create` is refused by name | 30m | t008 |
| [t010](t010.md) | Closeout | 10m | t009 |

Total: **10 tasks, about 5h10m**.

## Definition of done

1. `bex --version` names v2.41.1. `lego/cli/go.mod`, `lego/cli/UPSTREAM_RENDER_CLI.md` and `scripts/bex-cli-validate.sh` pin commit `3b196c743abfc16e1894d0cf776a20dcbe08a725`, and `lego/cli/README.md` names v2.41.1. `cd lego/cli && go test ./...` and `bash scripts/bex-cli-validate.sh` pass.
2. `bash scripts/render-schema-drift.sh` exits 0.
3. `bex sandboxes create --idle-timeout 60` succeeds against bex, and the sandbox reads `idleTimeoutSeconds: 60` on REST, GraphQL and MCP. `idleTimeoutSeconds: 59` is refused with `400 SANDBOX_IDLE_TIMEOUT_INVALID` on REST, GraphQL `createSandbox` and MCP `spawn_sandbox` (the pinned CLI refuses 59 itself before it sends anything). On production, that sandbox goes `suspending` about a minute after its last exec, and the next exec resumes it.
4. `bex shared-filesystems create --name <name>` and `bex sfs create --name <name>` print a refusal naming the feature with `SHARED_FILESYSTEMS_UNSUPPORTED` and exit non-zero, never a bare 404. A contract test drives the pinned command, and another replays the request against bex-api's composed server.
5. `docs/cli-compatibility-checklist.md` has a row for every command and flag v2.41.0 and v2.41.1 added or changed. ADR018's `idleTimeoutSeconds` row says 60–86400 and names the sources read, ADR018 § Render operation omissions names the shared-filesystem create, and `docs/ADR018/surface-pins-and-corrections.md` records the bump.

## Source + Goal linkage

- **Source:** inbox note [w8/423](../done/423.md), filed by `/loopx w8` while closing w8/m442 on 2026-12-05, and promoted by `/loopx w8` the same day.
- **Triage evidence (2026-12-05, `34931b9411`):**
  - **The pin is behind.** `lego/cli/UPSTREAM_RENDER_CLI.md:5` and `scripts/bex-cli-validate.sh:9-11` name v2.40.0 (`ef8c8b9e…`). `render-oss/cli`'s newest release is v2.41.1 (`3b196c743abfc16e1894d0cf776a20dcbe08a725`, published 2026-12-03 23:30 UTC); v2.41.0 came out 2026-12-03 21:57 UTC.
  - **v2.41.0** adds alpha `render shared-filesystems create` (alias `sfs create`), which takes `--name` and no argument (`cmd/sharedfilesystemscreate.go`, `Args: cobra.NoArgs`), and sends `POST /shared-filesystems` (`pkg/client/client_gen.go` `NewCreateSharedFilesystemRequest`). Render's create is idempotent by name, 201 then 200 (`pkg/sharedfilesystem/repo.go`). bex routes only `GET /v1/shared-filesystems` to `SHARED_FILESYSTEMS_UNSUPPORTED` (`lego/backend/internal/sandbox/notoffered.go:54`), so the create meets the router's bare 404.
  - **v2.41.0** changes `render sandboxes create --idle-timeout` to accept 60 through 86400 (`cmd/sandboxcreate.go:59` at `v2.41.1`: "invalid idle timeout %d: use 0 to disable, or 60 to 86400 seconds"). bex keeps `minIdleTimeout = 300` (`lego/backend/internal/sandbox/idle.go:42`), so a create the pinned CLI now allows is refused by bex. Round 10 ([openapi-rebaseline-round10.md § 3](../../../docs/render-artifacts/openapi-rebaseline-round10.md)) and ADR018's `idleTimeoutSeconds` row recorded that "a second source or a live answer saying 60 lowers the floor"; the OpenAPI already said 60, and the CLI is the second source.
  - **v2.41.0** also adds `--manifest` on `render workflows versions release` and two workflow-release fixes; **v2.41.1** makes `render workflows dev` validate request hosts and origins. Workflows are off the roadmap (`.pm/DO_NOT_DO.md`, "Workflows & tasks"), so these need only the launcher's existing treatment of the workflows tree and `[-]` checklist rows.
  - **The dashboard has no sandbox create form with an idle timeout.** It only shows `idleTimeoutSeconds` (`dashboard/src/features/sandbox-group-pages/components/sandbox-drawer.tsx:589`). The agent environment's idle timeout (`dashboard/src/features/agent-environment/components/idle-timeout-section.tsx`) is Devin's 5–120 minute setting, and `dashboard/src/features/services/lib/idle-timeout.ts` is a service's auto-sleep window; neither is this floor. t006 confirms nothing in the dashboard repeats the 300.
  - **Sizing:** a pin move and its seam walk, a new refusal with contract tests on both sides, the floor on three API surfaces, five documents, the closing tasks and a production walk after a pin move. About 5h across 10 tasks, more than one sitting.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). The `bex` CLI is Render's CLI at a pin ([lego/cli/UPSTREAM_RENDER_CLI.md](../../../lego/cli/UPSTREAM_RENDER_CLI.md)), so a command upstream now allows must work on bex or be refused by name. Sandbox idle timeouts follow [ADR014 D4](../../../docs/ADR014-sandboxes.md#d4--idle-hibernate--gateway-observed-autopause) and [ADR104](../../../docs/ADR104-sandbox-render-parity.md).
- **Expected outcome:** a customer copying `render sandboxes create --idle-timeout 60` from Render's CLI gets a sandbox that suspends after a minute idle on bex too. `bex sfs create` explains that shared filesystems are not offered instead of printing a bare not-found. The schema-drift job is green, so the next upstream change turns it red on its own.
- **Why now:** the drift job is red on this release alone. While it stays red, a new upstream CLI release or OpenAPI change lands without anyone being told.
- **Render parity task:** included. The floor changes a value REST, GraphQL and MCP accept and the CLI sends, and the refusal is a new answer on REST; both are compared with Render's contract and with each other.

## Notes / risks

- The note's done-when wrote `bex shared-filesystems create <name>`. Upstream takes `--name` and refuses a positional argument, so the check is `--name`.
- Render's docs page and SDK reference pages said 300 on 2026-12-03 (round 10). t004 re-reads them. If they still say 300, the floor still drops to 60: the OpenAPI and the CLI that bex ships both say 60, which is the condition round 10 set, and a customer's own `bex` sends 60 without warning. The ADR018 row records which sources say what on the date read.
