# w9-routine · m177 — Cloud Agents from the terminal and the editor: `bex agent` and bex desktop MCP preconfig

**Worker:** worker9 **Goal:** `bex agent run/wait/get/list/send/logs/files/cancel` drives cloud agents from CI and scripts, and bex desktop ships with `/mcp/cloud-agents` preconfigured for its signed-in user. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | `bex agent` commands in the CLI launcher — **DONE** | 120m | — |
| t002 | bex desktop preconfigures /mcp/cloud-agents — **DONE** | 60m | — |
| t003 | Docs and release — **DONE** | 30m | t001, t002 |
| t004 | Render parity (Devin reference for agent surfaces) — **DONE** | 25m | t003 |
| t005 | Simplify — **DONE** | 15m | t004 |
| t006 | Test coverage — **DONE** | 45m | t004, t005 |
| t007 | Closeout — **DONE** | 10m | t006 |

## Definition of done

- From a CI job, `bex agent run --attach f --wait -o json` returns the outcome (PR, files, result) with correct exit codes; bex desktop shows cloud-agent tools for a signed-in user.

## Source + Goal linkage

- **Source:** user request 2026-11-05 ("把 w21 以及需要跟进这些问题移动到 w9-routine 然后你统一跟进解决", `/pm them all`), from the ADR094/ADR095 recap next-steps list.
- **Goal linkage:** ADR094 (Cloud Agents MCP) extended to CLI and desktop clients; ADR008 AI-native surfaces.
- **Expected outcome:** customers delegate agent work from pipelines and from the editor, not only the dashboard.
- **Why now:** ADR094/095 contracts are complete; clients are the remaining reach gap.
- **Parity:** included — Devin reference (Devin has API + CLI + IDE).

## Parked (2026-11-06)

Implementation is done:

- t001 `bex agent`, and t004–t006 parity, simplify and tests, all shipped. The CLI flags include `--skill`, `--approval-mode`, `--bypass-approval` and `answer`.
- t002 bex-desktop `bex-cloud-agents` context server: bex-desktop `8058754ec2`, plus the platform-client registry fix in bex `09bd35564`.
- t003 docs.

Two gates remain, both the user's:

1. **Desktop live check (t002):** on a machine with a current bex-desktop build signed in to bex, confirm the `bex-cloud-agents` context server lists the `/mcp/cloud-agents` tools. This needs a GUI sign-in the worker cannot do.
2. **CLI release (t003):** authorize `/release cli`. Every backend the new commands call is live on production (pins 24a9203ee→669e6115c). The previous release authorization covered v0.4.0 only.

After both, the worker runs the release and closes t007.

## Unblocked 2026-12-23 (`/unblock w9-routine`)

- **CLI gate: cleared** ([t003](done/t003.md)).
- **Desktop gate: handed to the worker.** Asked to look at the tool list in a signed-in build, the user answered "你帮我看" (check it for me). So the worker builds bex-desktop, signs in and checks.
- **Why a build is needed:** the newest published desktop release, `bex-v1.20.0-bex.7` (2026-10-05), and both copies installed on the user's Mac predate `8058754ec2` (2026-11-05). No customer has the preconfigured server yet.
- **Next:**
  1. Build bex-desktop's current `main` on this Mac as a separate app, with its own data directory. Leave the installed Bex.app, Bex Dev.app and their settings alone.
  2. Sign in as the QA user (`scripts/qa-login.sh`), not as the user. The sign-in opens a browser page, which Playwright can complete.
  3. Confirm that `bex-cloud-agents` is running and lists the `/mcp/cloud-agents` tools, and that signing out removes it. Record text evidence with no token.
  4. If macOS will not let the worker drive the app, park with that exact blocker and leave the built app ready for a two-minute look by the user.
- **Not authorized:** publishing a desktop release. Ask for that once the check passes.
- **Reference:** Devin offers its agent from the editor as well as from the API and CLI.

## Closed (2026-12-23)

A signed-in build of bex-desktop `main` runs `bex-cloud-agents` and lists its 41 tools, and signing out removes it ([t002](done/t002.md)). The released CLI returns a cloud agent's files and structured result to a CI-style shell with the documented exit codes ([t007](done/t007.md)). Publishing a desktop release, which customers need before they get the server, waits for the user as w9-routine/166.
