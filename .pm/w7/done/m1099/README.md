# w7 · m1099 — A push that breaks a GitOps check is stopped before it lands

**Worker:** worker7 **Goal:** a broken manifest, dashboard or alert rule is refused on the machine that wrote it, instead of turning `gitops (render)` red. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A missing tool warns instead of failing — **DONE** | 10m | — |
| [t002](done/t002.md) | Rule tests can be picked by the files a push changes — **DONE** | 10m | — |
| [t003](done/t003.md) | The ship gate runs the GitOps checks — **DONE** | 15m | t001, t002 |
| [t004](done/t004.md) | Replay the nine past breaks and time the gate — **DONE** | 40m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 15m | t001, t002, t003, t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, ~1h55m**, estimated.

## Definition of done

1. At least 7 of the 9 past breaks are refused, and their parents pass.
2. The gate takes at most 60 s at p50 and 120 s at p90 over 30 triggering pushes.
3. A missing tool, a network failure or a failure already on main warns and never refuses.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-27, item 3 of the revised proposal, checked and reshaped by an independent agent at `fda4fb7bb6`, filed by `/pmx` to w7 2026-12-27.
- **Evidence:** in the last 100 runs on main `gitops (render)` failed 9 times, from three deterministic causes and no flake: the overflow pool (4), `prometheus-backup` missing from test data (3), a scrape keep-list (2).
- **The nine to replay** (breaking commit, fixed by): `a3c9a90efe` (`28b66b80e4`), `830aed4255` (`7b141efd90`), `f536beefbe` (`fea6157444`), `51cf430007` (`77a462572f`), `2b5c499580` (`9fee7b9d4a`), `7813fc8e7a` (`d4c04fdc9c`), `016fc7a73a` (`af3ed068e0`, rule test only), `138b5afdcb` (`899f9b1d18`, random test order, missed), `bbddb2d681` (`2dcf2527bf`, a CI-only time budget, cannot be caught).
- **Goal linkage:** a green main, which every parity milestone deploys from.
- **Expected outcome:** fewer red `gitops (render)` runs and `fix(ci)` commits on GitOps files.
- **Why now:** 9 `fix(ci)` commits in 21 days repaired GitOps breaks that no local gate reads, while [w6/m1171](../../../w6/done/m1171/README.md) already did this for the scripts.
- **Render parity:** omitted: a ship gate, with no change to an API or a page.

## Results (2026-12-28)

`scripts/gitops_gate.py` is ship gate 34. It ran on a worker's Mac at a load of 5 to 13, without fga and amtool (the nine breaks also without PyYAML), each commit against its parent and with this milestone's rule-test selection laid over both.

- **Replay:** 7 of the 9 breaks are refused with the failing check's message: `a3c9a90efe`, `830aed4255`, `f536beefbe`, `51cf430007`, `2b5c499580` and `7813fc8e7a` by `gitops-validate.sh`, `016fc7a73a` by `gitops_alerts_test.yml`. `138b5afdcb` and `bbddb2d681` pass, as filed. All 9 parents pass.
- **Time over 30 triggering pushes** (`ddddea3b19` to `1327ec508f`): p50 34 s, p90 45 s, longest 66 s. 29 pass, and the 30th is the break `7813fc8e7a`. A refusal took 58 to 129 s, as it runs the merge base too.
- **Selection:** the 27 newest rule commits that carry the split rule tests select 3 test files or fewer.

What holds each point of the definition of done:

1. The replay above; `scripts/test_gitops_gate.py` (a broken check, a crash and a failing rule test refuse with their message), `scripts/ship-gates.checks.test.sh` (gate 34) and `scripts/gitops-alert-rules.test.sh` (which change selects which tests).
2. The 30 timed pushes above. The gate runs beside the suites.
3. `scripts/toolchains-path.test.sh` (a missing tool, PyYAML and a failed download warn, and fail in CI), `scripts/ops/helm-artifact.test.sh` (a network failure exits 75, a chart the repository lacks 1) and `scripts/test_gitops_gate.py` (a failure the merge base has warns and hides no new one; a timeout or missing tools warn).

Left to CI: the checks' self-tests, the plugins' tests and the Docker cases, and a change outside the GitOps trees to a file a check only finds by searching a whole tree.
