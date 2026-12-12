# w6 · m1001 — A cron job's Shell page opens a temporary instance of it, as Render's does

**Worker:** worker6 **Goal:** opening a cron job's **Shell** in the dashboard starts a temporary instance with the cron job's latest build and configuration, without running its command, and attaches the in-browser terminal to it. Closing the shell deletes the instance, as [render.com/docs/ssh](https://render.com/docs/ssh) describes. SSH to a cron job stays unsupported, as on Render. **Status:** done (walked on production 2026-12-12, pin `09b9f37289bc`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A cron job's Web Shell session starts a temporary instance and deletes it when the shell closes](done/t001.md) — **DONE** | 1h30m | w6/m1000/t003 |
| t002 | [The cron job's Shell page opens that terminal](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [Walk on dev-6 and production, then the ledgers say what shipped](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Render parity](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 10m | t005, t006 |

## Definition of done

- On production, in a disposable workspace with a paid cron job, the cron job's Shell page opens a terminal.
  - In it, the cron job's env vars are set and its command has not run (no new run in Runs).
  - After the page closes, the instance's pod is gone within a minute, and the session's duration appears in usage at the cron plan's rate.
- `ssh crn-…@ssh.bex.co` is still refused, and a cron job's header still has no Connect.
- `docs/render-artifacts/cron-dashboard.md` and ADR018's cron job row no longer call cron shells a non-goal.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-10, item 4, filed by the user's `/pm them to w6`.
  - **Render ([render.com/docs/ssh](https://render.com/docs/ssh)):**
    - "When you connect to a cron job from the dashboard shell, Render spins up a new, temporary instance of the service";
    - "This instance includes your cron job's latest build and configuration";
    - "It does _not_ automatically execute the cron job's command";
    - "After you close the shell session, Render deprovisions the instance";
    - cron jobs are not supported over SSH.

    Render's cron sidebar has Manage › Environment, Shell, One-Off Jobs ([cron-dashboard.md](../../../docs/render-artifacts/cron-dashboard.md)).
  - **bex at `a2b515b56a`:** the cron sidebar has Shell, but cron shells are a `.pm/DO_NOT_DO.md` non-goal (`cron-dashboard.md`: "cron shells are a `.pm/DO_NOT_DO.md` non-goal"). `sshTypeHasInstances` (`lego/backend/internal/apps/service.go:1589`) leaves cron jobs out, so `CreateShellSession` (`:2349`) has no instance to attach to.
- **User decision:** w1/204 B (2026-12-10). See [m998](../done/m998/README.md#source--goal-linkage).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a cron job's environment can be inspected or its command tried by hand from the dashboard, as on Render.
- **Why now:** [m1000](../../done/m1000/README.md)'s ephemeral instance is the mechanism, so this is its last, small use.
- **Render parity task included (t004):** the change is customer-facing in the dashboard and the shell session API.

## Unblocked 2026-12-12

Verified: production's newest pin `09b9f37289bc` carries `9416c5668a` (`git merge-base --is-ancestor`). Next: t003's walk on production in `bex-canary` (the QA user's `createWorkspace` answers `PAYMENT_REQUIRED`, as in m1000 t005), then the ledgers and t007. dev-6 cannot be walked (as m1000: its operator predates the `shell` AppJob kind).
