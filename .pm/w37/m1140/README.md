# w37 · m1140 — `gitops-validate.sh` runs its alert-rule tests in minutes, not 20, without losing an assertion

**Worker:** worker37 **Goal:** the GitOps gate's `promtool test rules` phase stops taking 97% of a 20-minute step. The rule-test files run side by side, the three files that take 77% of the time are cut to size, and a per-file budget keeps any file from growing back, with every alert assertion still running. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Run each rule-test file in its own `promtool test rules`, side by side](t001.md) | 45m | — |
| t002 | [Split `alerts_test.yml` and cut the three slowest files' samples, keeping every assertion](t002.md) | 2h | — |
| t003 | [A per-file time budget fails `gitops-validate.sh` when one rule-test file runs too long](t003.md) | 30m | w37/m1140/t001, w37/m1140/t002 |
| t004 | [Simplify](t004.md) | 20m | w37/m1140/t003 |
| t005 | [Test coverage](t005.md) | 30m | w37/m1140/t003 |
| t006 | [Closeout](t006.md) | 15m | w37/m1140/t004, w37/m1140/t005 |

Total: **6 tasks, about 4h20m**.

## Definition of done

1. On `main`, the gitops.yml `render` job's `validate` step finishes in at most 6 minutes, against 20m15s on run 51237578371 (2026-12-23T03:37Z). Locally, `bash scripts/gitops-validate.sh` runs its `promtool` phase in at most a third of the time it took before (both timings recorded in this README).
2. No assertion is lost. Across `deploy/gitops/base/rules/*_test.yml`, the inventory of `(alertname, eval_time, expected alert labels)` is the same before and after, except where t002 records a moved `eval_time` with its reason. A script makes the comparison, and its output is in this README.
3. A failing assertion in any one file still fails `gitops-validate.sh` and names that file. A rule-test file over its budget fails it too, with the file and its time.
4. `bash scripts/gitops-validate.sh` passes locally and in CI, and `bash scripts/ship-gates.sh origin/main` passes.

## Source + Goal linkage

- **Source:** `/recap-fix-by-the-way` of `/loopx w37`, 2026-12-22, item 3. During that run the workers on w37/m1134, w37/m1135 and w37/m1136 met a 15–40 minute local `gitops-validate.sh`. Two of them ran it with the rule tests skipped (`promtool` absent or too slow), so alert rules shipped without their tests run locally.
- **Evidence** (`origin/main` `fef08ada02`; gitops.yml run 51237578371, job `render`, 2026-12-23):
  - The `validate` step (`bash scripts/gitops-validate.sh`) ran 03:37:41→03:57:56, 20m15s. Its `==> promtool check + test rules` phase ran 03:38:07→03:57:42, 19m35s, about 97% of the step. Every other phase together took under a minute.
  - The phase is one serial call, `promtool test rules *_test.yml` (`scripts/gitops-checks/rule-panel-matches-histogram-bucket-integer.sh:36`), over 36 files (680 KB) in `deploy/gitops/base/rules/`.
  - Three files took 906 of its 1,175 seconds (77%): `alerts_test.yml` 471.5 s (3,354 lines, 139 test groups, 261 `eval_time`s, input series up to 12,960 one-minute samples, that is nine days), `object_storage_egress_alerts_test.yml` 265.9 s, and `cli_telemetry_alerts_test.yml` 169.0 s. Next were `sandbox_registry_alerts_test.yml` (66.4 s) and `object_storage_sweep_alerts_test.yml` (38.3 s). Per-file times were matched from the order of `promtool`'s `SUCCESS` lines to the sorted file list.
  - `promtool` 3.13.5 is the pinned version (`.github/workflows/gitops.yml:170-181`). Running the files side by side alone would cap the phase at the slowest file, about 8 minutes, which is why t002 exists.
- **Goal linkage:** reliable, fast verification gates (`AGENTS.md`: conventions are carried by checks; `scripts/ship-gates.sh`), and the alerting rules of [ADR010](../../../docs/ADR010-observability.md) and [ADR088 §6](../../../docs/ADR088-platform-observability-ui.md) staying tested.
- **Expected outcome:** a change under `deploy/` gets its GitOps verdict in about 5 minutes in CI instead of 20, and locally fast enough that workers run the rule tests instead of skipping them.
- **Why now:** each `deploy/` push waits 20 minutes for gitops.yml, and the push races on `origin/main` that w35/m1118 eased for the backend gate still hit GitOps changes. Every new alert's test file adds to the serial sum. The static-server milestones (w37/m1133–m1138) each added rules and tests this month.
- **Render parity:** omitted. This changes only CI and local validation tooling and test files, with no REST, GraphQL, MCP or dashboard surface.
- **Decision state:** the per-file budget (t003) is this filing's recommendation, set from the measured times. It is no user decision, and t003 records the number it picks and why.
