# w38 · m1053 — Fix cron job dashboard shell startup timeout, failure reconnect storm, and leaked sandbox/SSH copy

**Worker:** worker38 **Goal:** give cron job dashboard shells their own 90-second startup ceiling and non-sandbox failure wording, stop failed cron shell starts from auto-re-minting 6 billed `AppJob` pods in a loop, and remove SSH-access promises from unreleased cron job Shell headers. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Distinguish ephemeral/cron shell startup failure from `instance_gone` in `apps.resolveEphemeralShell`, and give `t.shell` a 90s startup ceiling + service-shell end message in `sshgateway/webshell`](done/t001.md) — **DONE** | 1h | — |
| t002 | [Stop `ReconnectingShellTerminal` / `WebShellTerminal` from auto-re-minting temporary cron shell pods on startup failure or timeout, preserving manual "Start a new shell"](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [Fix unreleased cron job Shell header copy in `service-shell-page.tsx` across all 8 locales (no SSH promise on cron jobs) and add gateway + React tests](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Render parity — verify cron dashboard shell failure, timeout, reconnect, and header copy against Render's SSH/Shell docs and bundle](done/t004.md) — **DONE** | 25m | t001, t002, t003 |
| t005 | [Simplify — run `/simplify` over changed apps, webshell, and dashboard shell code](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage — verify cron shell startup failure, 90s timeout, single-attempt stop, and locale copy tests fail pre-fix and pass all suites](done/t006.md) — **DONE** | 25m | t005 |
| t007 | [Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links](done/t007.md) — **DONE** | 15m | t006 |

## Definition of done

- A cron job dashboard shell whose `AppJob` fails to start or exceeds the 90-second readiness ceiling terminates cleanly in 1 attempt (1 `AppJob`, never 6), displays service-shell failure copy with zero mention of `"sandbox"`, and lets the user retry explicitly via "Start a new shell".
- Regular web/private/worker Web Shells keep Render's 5-attempt automatic reconnect behavior unchanged.
- An unreleased cron job's Shell header never mentions enabling SSH access across all 8 locales.
- `cd lego/backend && go test ./internal/apps/... ./internal/sshgateway/...` and `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w38` (2026-12-12, item 3), code audit of `w6/m1001` at `origin/main` `dcfaac9296` against `render.com/docs/ssh` and [shell-page.md](../../../../docs/render-artifacts/shell-page.md).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [ADR035](../../../../docs/ADR035-ssh.md) — hardens the cron dashboard shell slice of **SSH into a running instance** ([services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md#L63)).
- **Expected outcome:** Broken cron images or slow scheduling no longer stall users for 16 minutes, leak agent-sandbox terminology, or multiply failed billed `AppJob` pods 6× in the background.
- **Why now:** `w6/m1001` reused the agent-session wake loop and `ReconnectingShellTerminal` unchanged; fixing these lifecycle mismatches now prevents noisy billing and pod storms on cron shell failures.
- **Render parity closing task:** Included (`t004`) because this milestone changes customer-facing WebSocket shell end reasons, startup timing, and dashboard Cron Job Shell UI/copy.
