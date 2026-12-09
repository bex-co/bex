# w4 · m885 — Deploy, cron deploy, build and build-source logs download as a file, as Render's Download logs does

**Worker:** worker4 **Goal:** A deploy's, cron deploy's, build's or build-source build's logs save as a `.log` file from the Options menu, with Render's window, file name, 200,000-line cap, four states and expiry rule. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A deploy's or build's logs save as a `.log` file in Render's window, name and cap | 1h30m | — |
| [t002](t002.md) | Download logs in the Options menu of deploy, cron deploy, build and build-source build logs | 1h30m | t001 |
| [t003](t003.md) | The ledgers say what ships | 15m | t002 |
| [t004](t004.md) | Render parity | 20m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004, t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, about 4h30m**.

## Definition of done

- On a service deploy page, a cron deploy page, a build page and a build-source build, Download logs saves a `.log` file named as Render names it, holding the deploy's or build's window.
- No lines reads "No logs to download"; past retention the item is disabled with "Logs expire after N days"; over 200,000 lines the first 200,000 are saved with Render's warning.
- ADR018 and the deploy-page artifact describe it.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w4`, 2026-12-08 (the aspect: logs, as `render.com/docs/logging`, Render's logs API and MCP tools, and its dashboard bundle show). Three parallel read-only research agents, each claim re-checked by hand; verified non-duplicate against `origin/main` `06153aaa61` before filing with `/pm`. Item 3 of 5.
- **Evidence:** Render's `useDownloadLogs-*.js` (states, cap `E=w*T`, file name builder, expiry tooltip) and its four callers; no download anywhere in bex's logs, deploys or build-source features on 2026-12-08.
- **Goal linkage:** ADR008 Render parity first (dashboard surface).
- **Expected outcome:** a failed build or deploy log can be handed to a teammate or an agent as a file, as on Render.
- **Why now:** sharing a failed build's log is a basic troubleshooting step, and today it means selecting and copying lines by hand.
- **Render parity:** included (dashboard).
