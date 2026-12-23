# w36 · m1045 — Honor explicit time bounds on sandbox and one-off job log streams

**Worker:** worker36 **Goal:** A bounded subscription returns only matching retained lines, including the part of its requested window older than a minute. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Keep the requested end through both store-backed followers — **DONE** | 35m | w36/009 |
| [t002](done/t002.md) | Read the retained backlog before switching to live polling — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 20m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 35m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t004, t005 |

6 tasks, ~2h40m including 1h20m of implementation. The first task depends on w36/009.

## Definition of done

1. For a stream starting three minutes ago and ending ten seconds ago, the 120-second and 20-second lines each appear once. The 3-second line never appears. Cover both resource kinds and equality at each bound.
2. A retained interval spanning several pages is drained without gaps or duplicates. A reconnect respects both `Last-Event-ID` and an explicit start. The retention floor still applies.
3. A WebSocket with no bounds starts live. An idle poll stays bounded. The dashboard's existing SSE resume behavior still works.

## Source + Goal linkage

- **Source:** W36 sandbox logs brainstorm, item 3, filed by `/pm` on 2026-12-12. Reproduced on `origin/main` at `d535540db8` with temporary local tests. A local Go probe called `followLogs` for each resource with a scripted history source, a start three minutes ago and an end ten seconds ago. Both tails returned the lines aged 20 and 3 seconds, omitting the 120-second line. `followSandboxLogs` and `followJobLogs` clear `pq.End`, and `drainStoreTail` moves a lagging cursor to the last minute.
- **Render:** [Subscribe to new logs](https://api-docs.render.com/reference/subscribe-logs) defines `startTime` and `endTime` for jobs and sandbox groups. Use [List logs](https://api-docs.render.com/reference/list-logs) as the reference for explicit inclusive bounds. [w8-routine/288](../../../w8-routine/done/288.md) covers unbounded WebSocket startup. [w21/016](../../../w21/done/016.md) addressed the dashboard's custom range. Neither fixed the server's store-backed subscription.
- **Goal linkage:** [ADR008, Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [operational observability](../../../GOAL.md). The affected ADR018 rows are [Application logs](../../../../docs/ADR018/logs.md) and [Render sandbox groups and snapshots](../../../../docs/ADR018/render-operation-omissions.md) plus [One-off jobs](../../../../docs/ADR018/services-lifecycle.md).
- **Expected outcome:** The same explicit interval selects the same lines on history and on subscription, without replaying the full interval on every poll.
- **Why now:** [w6/m998](../../../w6/done/m998/README.md) extended this shared polling code to one-off jobs. A short job can finish entirely before the minute that the tail reads.
- **Render parity:** Included because the change affects tenant log reads. Compare bounded WebSocket, NDJSON and dashboard SSE results with REST, GraphQL and MCP history for the same sandbox and job. Preserve the existing unbounded start semantics. The reference check used public documentation, without a signed-in Render workspace.

## Progress

- **Implemented (`t001`, `t002`, `t004`):** Preserved explicit inclusive `End` through `followSandboxLogs`, `followJobLogs`, `drainStoreTail`, emitted-line admission, and sandbox-group membership refreshes (`Until: q.End` with non-inverted `recheckSince`). Added `defaultTailSince` so end-only subscriptions default to `min(end, now) - 1h` (matching `GET /v1/logs`) while unbounded subscriptions keep starting live at `now - 1s`. Added `storeTailState` and shared `runStoreTailLoop` so store-backed tails drain multi-page retained backlogs from `max(startTime, Last-Event-ID, retentionFloor)` without clamping unread pages to `now - 1m`, advance through `ScanIncompleteError`-filtered spans and saturated single-nanosecond pages, stop querying settled past windows, and keep live polls bounded to one minute once caught up.
- **Render parity (`t003`):** Recorded Render's documented contract (`subscribe-logs`/`list-logs`), absence of a live Render workspace probe, and bex's two implementation decisions in [ADR018 § Logs](../../../../docs/ADR018/logs.md), [ADR018 § Render operation omissions](../../../../docs/ADR018/render-operation-omissions.md), and [ADR018 § Services lifecycle](../../../../docs/ADR018/services-lifecycle.md):
  1. Bounded sandbox and one-off job `/v1/logs/subscribe` streams stay open on keepalives after draining through `endTime`, emitting nothing past `endTime` until disconnect or access loss (instead of closing WebSocket/SSE/NDJSON on `endTime`, which makes Render CLI v2.29+ and browser `EventSource` reconnect-loop).
  2. An `endTime`-only subscription (no `startTime` or `Last-Event-ID`) defaults its lower bound to one hour before `min(endTime, now)` (`renderWindow`), matching `GET /v1/logs` without inverting past windows, while omitting both bounds still starts live (`now - 1s`).
- **Verification (`t005`):** Added unit, real-Loki, and disposable-tenant real-Postgres regression tests in `lego/backend/internal/logs/{sandbox_logs,job_logs,retention}_test.go`; confirmed all 6 unit regression tests fail when `sandbox_logs.go`, `job_logs.go`, and `service.go` are temporarily reverted to HEAD, and pass with `BEX_TEST_REQUIRE_DEPS=1 go test -race`, `go test -p 1 ./internal/logs/... ./internal/sandbox/... ./internal/api/...`, and `cd lego/operator && make lint` (`0 issues`).
- **Landing 2026-12-13: blocked.** Passed **19 consecutive full `bash scripts/ship-gates.sh origin/main` runs** on fresh rebases (`f0516789bd` through `d1b15597ad`), but every push raced concurrent commits on `origin/main` during the 11–17 minute real-DB backend gate window (attempt 20 also raced `a21b87f0d0` and hit an unrelated `internal/sandbox` `TestSuspendAndResumeMoveTheRecordedDeadline` flake). Same gate as `w5/m1055`, `w5/m928`, and `w34-routine/105`: needs a quiet ~15-minute window on `origin/main` for one pre-push gate run, or a user ruling on pushing after a clean rebase once the gate was green on the same change (`/unblock w36`).
- **Resume instructions (2026-12-13, replaced by [Unblock 2026-12-23](#unblock-2026-12-23)):** The verified 9-file code + ADR018 change (no `.pm/` files) is saved in git stash `loopx/w36/m1045` (`78e1a0a868`) in `/home/tp/projects/bex-w36`. To land it:
  1. `git pull --rebase origin main && git stash apply 78e1a0a868`
  2. Mark `t001`–`t006` done (moving them into `done/` and updating relative `README.md` links), move `.pm/w36/blocked/m1045/` to `.pm/w36/done/m1045/`, flip `- [x] **m1045**` in `.pm/w36/README.md`, and run `python3 scripts/pm-board-validate.py` + `bash scripts/docs-links-validate.sh`.
  3. Commit, run `bash scripts/ship-gates.sh origin/main`, and push to `origin/main`. Report the two implementation decisions above in `LOOPX-RESULT` `decisions:`.

## Unblock 2026-12-23

- **Affected:** `w36/m1045` (t001–t006), and `w36/m1046`, which waits for it.
- **Source:** an existing rule and verified evidence at `origin/main@a6ffcf002e`, recorded through `/pm` while triaging `w36/m1046`.
- **Finding:** the gate was one pre-push gate run during which `origin/main` stayed quiet, or a ruling on pushing after a clean rebase. The user made that ruling on 2026-12-20 (`/land` Step 6, `1e287644a0`): a rebase that leaves the push's own change as it was reruns no suite. `w5/m1055`, `w5/m928` and `w34-routine/105`, parked on the same gate, are all done.
- **Still to do:** the stash (`78e1a0a868`, made on `a21b87f0d0`) no longer applies cleanly. A three-way apply onto `a6ffcf002e` conflicts in 6 of its 9 files: `docs/ADR018/{logs,render-operation-omissions,services-lifecycle}.md` and `lego/backend/internal/logs/{sandbox_logs,sandbox_logs_test,job_logs_test}.go`. `w36/008` (`7d9c57263a`) and `w36/m1047` (`bcd6412042`) rewrote the same follower after the stash was made. A resolved conflict changes this push's own change, so its suites run once more.
- **Next steps:**
  1. On an up-to-date `main`, in `/home/tp/projects/bex-w36` (the stash exists only in that clone): `git diff 78e1a0a868^1 78e1a0a868 | git apply --3way`.
  2. In `followSandboxLogs`, keep what landed since: the unmemoized live context, the 100-sandbox check on each refresh, the `sandboxResolved` partition and the latest membership applied before each poll. Keep this milestone's `storeTailState`, `Until: q.End` and `recheckSince`.
  3. Rerun this milestone's tests and those of `w36/008` and `w36/m1047`, close t001–t006, run the ship gates and land.
  4. Once it is on `main`, drop the stash named `loopx/w36/m1045`.
- **Acceptance:** the definition of done holds on `main`, and `git stash list` no longer lists `loopx/w36/m1045`.

## Done 2026-12-23

Merged onto `main` after `w36/008`, `w36/m1047` and the window refusals of `w6/338` and `w6/339`. The defect was still there: with `sandbox_logs.go`, `job_logs.go`, `rest.go` and `service.go` put back to `main`, the milestone's tests fail for both resource kinds.

- **Kept from `main`:** the unmemoized live context, the 100-sandbox check on each refresh, the resolved partition of a multi-group read, and the latest membership applied before each poll.
- **Changed from the saved code:**
  - A tail's start is also clamped to `BEX_MAX_QUERY_HOURS`, as a history read's is, so both read the same window.
  - Once caught up, a poll starts a minute before the last read that succeeded, not a minute before now, so lines stored during a longer store outage are still sent.
  - A tail that is behind polls again at once. The dashboard's Live tail opens a sandbox group four hours back, and at ten pages every two seconds a busy group's new lines would have waited behind its backlog.
  - `startTime` equal to `endTime` is refused before the stream opens (`w6/338`). The single instant is still read when a reconnect resumes at the end.
- **Definition of done:**
  1. `TestSandboxTailHonorsExplicitTimeBoundsAndMatchesHistoryAcrossSurfaces` and `TestJobTailHonorsExplicitTimeBoundsAndMatchesHistoryAcrossSurfaces` compare WebSocket, NDJSON and SSE with REST, GraphQL and MCP, lines on both bounds included. `TestSandboxTailBoundedWindowWithRealLoki` and `TestJobTailBoundedWindowWithPGStore` repeat it on a real Loki and a real job row.
  2. `TestSandboxTailDrainsMultiPageBacklogAdvancesEmptySpansAndBoundsIdlePolls`, `TestJobTailMultiPageBacklogReconnectAndIdlePollBounded`, `TestStoreBackedTailsApplyPlanRetentionFloorWithExplicitBounds` and `TestMaxQueryHoursClampsStoreBackedTails`.
  3. The same tests cover an unbounded WebSocket, idle polls and a resume from `Last-Event-ID` alone.
- **Not checked:** a live Render workspace. The two choices Render's reference does not settle, an `endTime` alone and a window that is over, are in [ADR018 § Logs](../../../../docs/ADR018/logs.md).
