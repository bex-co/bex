# w6 · m772 — A start command that exits reads as Render's: Application exited early, and Instance restarted

**Worker:** worker6 **Goal:** a start command that exits with status 0 during a deploy logs Render's `==> Application exited early` and the troubleshooting line instead of `==> Exited with status 0`, and each restart the platform makes of a crashed instance during a deploy logs Render's `==> Instance <instance id> restarted`, in the order Render's logs show. **Status:** blocked (t001–t005, t008, t009 done and shipped in `5cf069193f`; t006, t007 and t010 wait for production to run it: pin must carry `5cf069193f`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Pin Render's exit-0 and restart lines from public deploy logs — **DONE** | 40m | — |
| [t002](done/t002.md) | A start command that exits 0 logs `Application exited early` — **DONE** | 45m | t001 |
| [t003](done/t003.md) | The operator records each restart's instance with its start — **DONE** | 1h | t001 |
| [t004](done/t004.md) | The narrator writes `Instance <id> restarted` for each restart — **DONE** | 45m | t003 |
| [t005](done/t005.md) | ADR018 records both lines — **DONE** | 15m | t002, t004 |
| [t006](t006.md) | Ship it and read both lines on production on every surface | 40m | t005 |
| [t007](t007.md) | Render parity | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

Total: **10 tasks, about 5h20m**.

## Definition of done

1. On production, a disposable image service in `bex-canary` whose start command exits 0 has a deploy log that reads `==> Application exited early` followed by the troubleshooting line, and no `Exited with status 0`, on REST `GET /v1/logs`, GraphQL `logs`, MCP `list_logs`, the dashboard's deploy log and `bex logs`.
2. A disposable service whose start command exits 1 logs `==> Instance <instance id> restarted` for each restart during the deploy, with the instance id bex shows elsewhere for that instance, in the order t001 pinned; `Exited with status 1` and the troubleshooting line keep their w32/m591 places.
3. Pre-deploy commands, cron jobs and one-off jobs keep their current exit lines.
4. The Build logs row of `docs/ADR018/logs.md` records both lines with their evidence and guard tests.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-12-04 (build and deploy log narration lines), item 2, proposed at `c1abc041de`, re-verified at `a37e8aebd5` and filed by `/pmx`.
- **Render evidence:** `==> Application exited early` has 124 hits in public GitHub issues, for example [danchik1407/dan4Bot#50](https://github.com/danchik1407/dan4Bot/issues/50) (2026-11-17, `pip install` entered as the start command) and [alessandroledda-del/Ebook-creator#7](https://github.com/alessandroledda-del/Ebook-creator/issues/7) (with timestamps). `==> Instance <id> restarted` appears in 7 logs, among them [render-examples/workflow-agents-workshop-ts#1](https://github.com/render-examples/workflow-agents-workshop-ts/issues/1) and [BirkeHealth/moc#15](https://github.com/BirkeHealth/moc/issues/15). Render's troubleshooting docs name the start command that exits as a common mistake (the `earlyExit` failure reason).
- **bex today:**
  - `exitedLineFormat = "==> Exited with status %d"` (`lego/backend/internal/logs/progress.go:1124`) is written for every first exit (860) and at the close (1221, 1231), status 0 included.
  - `ReleaseRolloutStatus.AppStarts` (`lego/types/v1alpha1/app_types.go:2032-2040`) records up to 10 starts, one per restart, but not which instance restarted; the narrator writes `==> Running '<cmd>'` for each (`progress.go:879`) and nothing for the restart itself.
  - w8/383 shipped the structured `earlyExit` reason and w8/393 `Exited with status N`; neither wrote these two lines.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); [ADR018 § Logs](../../../../docs/ADR018/logs.md) Build logs row.
- **Expected outcome:** a person or agent who reads a bex deploy log with a start command that exits, or an instance that crash-loops, sees Render's words, so Render's troubleshooting docs and skills apply directly.
- **Why now:** these are the two gaps left on the line w8/383, w8/393 and w32/m591 drew, and nothing on the board owns them.
- **Recommendation, not a user decision** (ADR008 Render parity first): status 0 replaces `Exited with status 0` rather than adding a line beside it, as Render's logs show one line, not two.
- **Render parity task:** included (t007). The lines are tenant-facing on REST, GraphQL, MCP, the dashboard and the CLI.
