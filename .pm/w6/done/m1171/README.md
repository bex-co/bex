# w6 · m1171 — A push that breaks a script check or a fast script test is stopped before it is pushed

**Worker:** worker6 **Goal:** `scripts/ship-gates.sh` runs the static checks of `scripts.yml` and the fast script tests a push can break, so the workflow stops being the one most often red on main. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The gate runs `scripts.yml`'s static checks](done/t001.md) — **DONE** | 30m | — |
| t002 | [The gate runs the fast script tests a push can break](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [Replay the red runs and record what the gate stops and costs](done/t003.md) — **DONE** | 30m | t002 |
| t004 | [Simplify](done/t004.md) — **DONE** | 15m | t001, t002, t003 |
| t005 | [Test coverage](done/t005.md) — **DONE** | 20m | t001, t002, t003 |
| t006 | [Closeout](done/t006.md) — **DONE** | 10m | t004, t005 |

Total: **6 tasks, ~2h30m** of a worker's time, tests included, waits for a deploy left out.

## Definition of done

1. In the replay, 9 of the 12 causes are refused at their own commit and not at its parent. The three misses are listed with their reasons.
2. A push that does not trigger `scripts.yml` starts no new check.
3. Over 100 pushes that do, on this Mac, the added wall time is at most 30 s at p50 and 120 s at p90, with the load recorded. These are targets set from estimates; if t003 measures more, the selection is cut, not the target.
4. A failure the base has, one only macOS has, or one that does not repeat warns and never refuses.
5. `scripts.yml` still runs everything.

## Replay and cost (t003, 2026-12-26)

Gate 32 (`scripts/scripts_gate.py`) ran as each push would meet it: from a sparse checkout of the commit, as `scripts.yml` checks out, with `BASE` its parent and the changed paths its diff. Each commit's own checks ran; its image pin guard got this milestone's `--changed` patched in, exemptions untouched. The replay scripts stayed in a temp dir.

| cause | what turned `scripts (test)` red | at its commit | at its parent |
| --- | --- | --- | --- |
| `37cfabb3a2` | two scripts in `manual-scripts.txt` that something now runs | refused: Every script has a caller | no `scripts.yml` path |
| `5a8cbc4521` | the same, for `verify-sandbox-pause-resume-live.sh` | refused: Every script has a caller | passed |
| `2cf196da8d` | a `FROM docker-wrapper` the pin guard could not place | refused: Image digest-pin guard | refused for `fed3983028`'s own cause, not the pin |
| `fed3983028` | `bex-cli-release-notes.test.sh` pipes a variable into `grep -q` | refused: Script tests (the tables) and `test_run_tests.py` | passed |
| `308c2b1ae3` | a workflow fetches `admin.conf` without the host-key pin | refused: GitHub Actions guard | no `scripts.yml` path |
| `450de76068` | three verify scripts deleted under `verify-bootstrap-secret.test.sh` | refused: `verify-bootstrap-secret.test.sh` | passed |
| `53360ad543` | a new test that fails | refused: `test_envtest_procs.py` | passed |
| `5a4154e67e` | `fetch-app-kubeconfig.sh` broke the test that runs it | refused: `ops/ssh-hostkey.test.sh` | passed |
| `689f845d4c` | a new script needs bash 4 without saying so | refused: `test_require_bash.py` | no `scripts.yml` path |
| `bd437245f1` | `clusterapi-validate.test.sh`, about 150 s | missed: one of the slowest, and its script did not change | passed |
| `ea954ee353` | `ship-gates.test.sh` | missed: the slowest; the gate named it and its command | passed |
| `44b1bcb436` | `render-version-drift.test.sh`, through a Go test | missed: the test's script did not change | passed |

Nine of the twelve are refused at their own commit and not at their parent; the three misses are the ones the milestone left to CI.

The cost: gate 32's own wall time on the newest 100 first-parent commits on `main` that run `scripts.yml` (`4edf759dc5` to `242ce443b1`, 2026-12-26), one at a time. That is an upper bound on what it adds, since it runs beside the other suites. 26 of the 100 change `.github/` or `scripts/`.

- **p50 7.8 s, p90 32.1 s**, mean 15.4 s, longest 97.5 s (`168ba6f3f4`), against the targets of 30 s and 120 s.
- The load: this Mac's 28 cores at a 1-minute load average of 75 to 130 (median 106) at the runs' starts and ends, from other sessions' gates and from this milestone's own test runs, which ran beside much of the timing and can only have slowed it.
- Slowest jobs: `github-actions-validate.sh`, 3 to 13 s on a hosted runner and 15 to 130 s here under that load, then a changed script's own test.
- 99 passed. One was refused: `168ba6f3f4` broke `sandbox-docker-spike.test.sh`, which `73f5f2bd53` fixed afterwards as `fix(ci)`. No push was refused for a failure it did not cause.
- A refusal costs more: the rerun alone, a sparse checkout of the merge base (about 9 s at this load) and the run there. The replays above took 40 s to 8 minutes, the longest a whole-tree pin scan at a base older than `--changed`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 2, checked and reshaped by an independent agent at `1e0283472c`, and filed at the user's request (`/pm to w6`).
- **Evidence:** `scripts (test)` failed 37 of the newest 200 failed runs on main, more than any other workflow (references 21, gitops 20). In 26.7 hours it went red 6 times, 86 minutes in all. Three streaks on 2026-12-25 and 12-26 were a script left in, or missing from, `scripts/manual-scripts.txt`, which gate 25 reads only for scripts a push adds.
- **Not urgent, and said so:** a red main blocks no push, and `deploy.yml` does not call this workflow. The cost is about two fix commits a day.
- **Limits:** the user retired gate 23 on 2026-12-23 because it stopped work, so the time targets are part of the definition of done.
- **w37/m1143** (parked) measures `scripts (test)` on 2026-12-28 and 12-29 UTC. This milestone does not change that workflow.
- **Goal linkage:** conventions are carried by checks, not prose (the root [`AGENTS.md`](../../../AGENTS.md)).
- **Expected outcome:** about 70% fewer deterministic red runs of `scripts (test)`: 20 of the 28 since 2026-12-21 would not have happened.
- **Why now:** it is the workflow most often red on main, and the gate already covers the backend, operator, dashboard, CLI and mobile suites the same way.
- **Render parity:** omitted: scripts and the ship gate only, with no REST, GraphQL, MCP or dashboard surface.
