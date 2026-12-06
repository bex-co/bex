# w6 · m772 — A start command that exits reads as Render's: Application exited early, and Instance restarted

**Worker:** worker6 **Goal:** a start command that exits with status 0 during a deploy logs Render's `==> Application exited early` and the troubleshooting line instead of `==> Exited with status 0`, and each restart the platform makes of a crashed instance during a deploy logs Render's `==> Instance <instance id> restarted`, in the order Render's logs show. **Status:** done (t001–t005, t008, t009 shipped in `5cf069193f`; t006, t007 and t010 walked and closed on production pin `34931b9411e2` 2026-12-05)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Pin Render's exit-0 and restart lines from public deploy logs — **DONE** | 40m | — |
| [t002](done/t002.md) | A start command that exits 0 logs `Application exited early` — **DONE** | 45m | t001 |
| [t003](done/t003.md) | The operator records each restart's instance with its start — **DONE** | 1h | t001 |
| [t004](done/t004.md) | The narrator writes `Instance <id> restarted` for each restart — **DONE** | 45m | t003 |
| [t005](done/t005.md) | ADR018 records both lines — **DONE** | 15m | t002, t004 |
| [t006](done/t006.md) | Ship it and read both lines on production on every surface — **DONE** | 40m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, about 5h20m**.

## Definition of done

1. On production, a disposable image service in `bex-canary` whose start command exits 0 has a deploy log that reads `==> Application exited early` followed by the troubleshooting line, and no `Exited with status 0`, on REST `GET /v1/logs`, GraphQL `logs`, MCP `list_logs`, the dashboard's deploy log and `bex logs`.
2. A disposable service whose start command exits 1 logs `==> Instance <instance id> restarted` for each restart during the deploy, with the instance id bex shows elsewhere for that instance, in the order t001 pinned; `Exited with status 1` and the troubleshooting line keep their w32/m591 places.
3. Pre-deploy commands, cron jobs and one-off jobs keep their current exit lines.
4. The Build logs row of `docs/ADR018/logs.md` records both lines with their evidence and guard tests.


## Production check (2026-12-05, t006, pin `34931b9411e2`)

Pin `34931b9411e2` (`d5946b6034`, carries `5cf069193f`; its `deploy.yml` run 47475877868 succeeded): `bex-api`, the controller and the activator ran `bex-operator@sha256:3e23c632f84b…` and the dashboard `bex-dashboard@sha256:fb25de853354…`. Walked 06:02–06:09 UTC as the QA user (`scripts/qa-login.sh`) with a run-minted key (`scripts/qa-mcp.py`) in `bex-canary`, on two Free image web services created for it over REST from `docker.io/library/busybox:1.36` with `autoDeploy: no` (both disposable):

- `qa-20261205-m772-exit0` (`srv-dc9qhvg8a4ks738emftg`, Docker Command `sh -c 'echo m772 run; exit 0'`), first deploy `dep-dc9qhvg8a4ks738emfu0`, `update_failed` at 06:03:06.88.
- `qa-20261205-m772-exit1` (`srv-dc9qhvo8a4ks738emfvg`, Docker Command `sh -c 'echo m772 run; exit 1'`), first deploy `dep-dc9qhvo8a4ks738emg00`, `update_failed` at 06:03:13.51.

| Service | Deploy log after the rollout lines (REST `GET /v1/logs?type=build&type=app`, forward) | Verdict |
| --- | --- | --- |
| exit 0 | `m772 run` 06:02:45.036 (instance `srv-dc9qhvg8a4ks738emftg-5t1lj`), `==> Application exited early` (plain) and the troubleshooting line (the platform's blue step form) at 06:02:45.999999999, `==> Instance srv-dc9qhvg8a4ks738emftg-5t1lj restarted` 06:02:47, `m772 run` 06:02:47.624, the restart line again 06:03:03, `m772 run` 06:03:03.402 | holds: no `Exited with status 0` on any surface |
| exit 1 | `m772 run` 06:02:47.443 (instance `srv-dc9qhvo8a4ks738emfvg-p9gn7`), red `==> Exited with status 1` and the troubleshooting line at 06:02:47.999999999, `==> Instance srv-dc9qhvo8a4ks738emfvg-p9gn7 restarted` 06:02:50, `m772 run` 06:02:50.854, the restart line again 06:03:07, `m772 run` 06:03:07.418 | holds: one line per restart during the deploy, verdict pair in its w32/m591 place |

- **Order:** verdict pair, then each restart line, then that run's output, as t001 pinned. Each service ran once more after its deploy closed (06:03:25.70 and 06:03:39.44) with no restart line, since a restart after the close is not the deploy's. The first restart came 2 s and 3 s after the first exit, so the same-second case w34-routine/490 traces in `rolloutLinesWith` (a restart in the first exit's own second) did not occur here; w34-routine/490 owns it.
- **Instance ids:** the exit-1 restart lines name `srv-dc9qhvo8a4ks738emfvg-p9gn7`, the id `GET /v1/services/{id}/instances` listed for the service and the `instance` label of its own output; the exit-0 lines name `srv-dc9qhvg8a4ks738emftg-5t1lj`, its output's `instance` label and the dashboard's `[5t1lj]` chip (its instance list was already empty when read, the Deployment scaled to 0 after the failed deploy).
- **Surfaces:** the same lines, order and bytes on REST `GET /v1/logs` (forward), GraphQL `logs` (`type: "build"` with and without `deployId`, and `type: "app"`, forward), MCP `list_logs` (`type: ["build", "app"]`, forward), `bex` v0.9.0 (the signed release, checksum checked; `logs -r <id> --type build --type app --direction forward -o text`, raw bytes to a file) and the dashboard's deploy page (headless Chrome: the lines to the deploy's close, `Application exited early` and both restart lines in the plain text colour `oklch(0.15 0.008 260)`, `Exited with status 1` red `oklch(0.505 0.213 27.518)` and bold, the troubleshooting `==>` blue `oklch(0.488 0.243 264.376)`).
- **Pre-deploy commands, cron jobs and one-off jobs (DoD 3):** not walked live, since a pre-deploy command needs a paid plan (`errPreDeployCommandFreePlan`, the cost w32/m572 is parked on). In the code at `260acbc4ac`, `appExitLine` is reached only from the start command's first-exit verdict (`rolloutLinesWith`) and an `update_failed` row's close (`rendersVerdict`); a `pre_deploy_failed` row keeps `Exited with status N` (`rendersVerdict`, `TestPreDeployLinesFollowRendersLogByOutcomeLaunchAndServiceType`), and cron and one-off job runs never reach the deploy narration. `go test ./internal/logs/ -run 'TestPreDeployLines|TestRestartLine|TestFirstExitVerdict|TestClosingLines|TestBuildTailSendsTheRestartLine'` passes there.

**Cleanup:** both services were deleted by id (`DELETE` 204 at 06:08:35–36, by-id `GET` 404), and within a minute the tenant namespace held no App, Deployment or Pod of them. The run's key was revoked, both QA sessions were logged out, and their jars, the storage state and the kubeconfig were deleted.

## Render parity (2026-12-05, t007)

Every surface reads the same lines in the same order and bytes, as above, and they match Render's as t001 pinned them: `==> Application exited early` with the troubleshooting line in the same instant and no `Exited with status 0`, then the command running again; `==> Instance <id> restarted` with the instance id in Render's `srv-<20>-<5>` form, one per restart, after the verdict pair and before the restarted run's output. Drift, each filed with its evidence:

- **w6/227:** Render stamps the restart line when its platform notices the restart, up to half a second after the run starts (aulak11238-eng/meovv#1: .605 against the run's first output at .151); bex stamps it at the run's start in whole seconds, before the run's output (06:02:50 against .854 above).
- **w6/228:** both lines are plain because no capture of Render's log API shows their codes (a `gh search code` on 2026-12-05 found none); the note searches again and parks on w32/085's gate if none turns up.

`docs/ADR018/logs.md` (Build logs) and `docs/render-artifacts/live-deploy-following.md` § A start command that exits, and an instance that restarts record the production check and name the follow-ups. Related, filed elsewhere before this walk: w34-routine/490 (three orders `rolloutLinesWith` gets wrong: a restart in the first exit's own second, restarts past the tenth start, and a second instance's first start before the exit).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-12-04 (build and deploy log narration lines), item 2, proposed at `c1abc041de`, re-verified at `a37e8aebd5` and filed by `/pmx`.
- **Render evidence:** `==> Application exited early` has 124 hits in public GitHub issues, for example [danchik1407/dan4Bot#50](https://github.com/danchik1407/dan4Bot/issues/50) (2026-11-17, `pip install` entered as the start command) and [alessandroledda-del/Ebook-creator#7](https://github.com/alessandroledda-del/Ebook-creator/issues/7) (with timestamps). `==> Instance <id> restarted` appears in 7 logs, among them [render-examples/workflow-agents-workshop-ts#1](https://github.com/render-examples/workflow-agents-workshop-ts/issues/1) and [BirkeHealth/moc#15](https://github.com/BirkeHealth/moc/issues/15). Render's troubleshooting docs name the start command that exits as a common mistake (the `earlyExit` failure reason).
- **bex today:**
  - `exitedLineFormat = "==> Exited with status %d"` (`lego/backend/internal/logs/progress.go:1124`) is written for every first exit (860) and at the close (1221, 1231), status 0 included.
  - `ReleaseRolloutStatus.AppStarts` (`lego/types/v1alpha1/app_types.go:2032-2040`) records up to 10 starts, one per restart, but not which instance restarted; the narrator writes `==> Running '<cmd>'` for each (`progress.go:879`) and nothing for the restart itself.
  - w8-routine/383 shipped the structured `earlyExit` reason and w8-routine/393 `Exited with status N`; neither wrote these two lines.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); [ADR018 § Logs](../../../../docs/ADR018/logs.md) Build logs row.
- **Expected outcome:** a person or agent who reads a bex deploy log with a start command that exits, or an instance that crash-loops, sees Render's words, so Render's troubleshooting docs and skills apply directly.
- **Why now:** these are the two gaps left on the line w8-routine/383, w8-routine/393 and w32/m591 drew, and nothing on the board owns them.
- **Recommendation, not a user decision** (ADR008 Render parity first): status 0 replaces `Exited with status 0` rather than adding a line beside it, as Render's logs show one line, not two.
- **Render parity task:** included (t007). The lines are tenant-facing on REST, GraphQL, MCP, the dashboard and the CLI.

## Decisions

- **2026-12-05, `/loopx w6` (verified evidence, no user decision):** the gate, pin must carry `5cf069193f`, holds. The newest pin on `origin/main` is `d5946b6034` `chore(deploy): pin platform images to 34931b9411e2`, `git merge-base --is-ancestor 5cf069193f 34931b9411e2` exits 0, that commit's `deploy.yml` run (47475877868) succeeded, and `bex-api`, the controller and the activator run `bex-operator@sha256:3e23c632f84b…`, the image w6/m771's walk recorded for this pin. Affects t006, t007 and t010. Next: t006 deploys two disposable image services in `bex-canary` whose start commands run `exit 0` and `exit 1`, reads both deploy logs on REST, GraphQL, MCP, the dashboard and `bex logs`, and deletes both by id; t007 compares the surfaces with Render's logs and files the known drift; t010 closes the milestone if every point of the definition of done holds. No gate remains.
- **2026-12-05, `/loopx w6`, closed:** t006's production check held on pin `34931b9411e2` (§ Production check): an image service whose start command exits 0 read `==> Application exited early` and the troubleshooting line with no `Exited with status 0`, and one that exits 1 read `==> Instance <id> restarted` before each restarted run with the id bex shows for the instance, on all five surfaces. DoD 3 rests on the code paths and their tests, as a pre-deploy command needs a paid plan. t007 filed w6/227 and w6/228, and t010 moved the milestone to `done/`.
