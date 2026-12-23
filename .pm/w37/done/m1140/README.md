# w37 · m1140 — `gitops-validate.sh` runs its alert-rule tests in minutes, not 20, without losing an assertion

**Worker:** worker37 **Goal:** the GitOps gate's `promtool test rules` phase stops taking 97% of a 20-minute step. The rule-test files run side by side, the three files that take 77% of the time are cut to size, and a per-file budget keeps any file from growing back, with every alert assertion still running. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Run each rule-test file in its own `promtool test rules`, side by side](done/t001.md) — **DONE** | 45m | — |
| t002 | [Split `alerts_test.yml` and cut the three slowest files' samples, keeping every assertion](done/t002.md) — **DONE** | 2h | — |
| t003 | [A per-file time budget fails `gitops-validate.sh` when one rule-test file runs too long](done/t003.md) — **DONE** | 30m | w37/m1140/t001, w37/m1140/t002 |
| t004 | [Simplify](done/t004.md) — **DONE** | 20m | w37/m1140/t003 |
| t005 | [Test coverage](done/t005.md) — **DONE** | 30m | w37/m1140/t003 |
| t006 | [Closeout](done/t006.md) — **DONE** | 15m | w37/m1140/t004, w37/m1140/t005 |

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
- **Goal linkage:** reliable, fast verification gates (`AGENTS.md`: conventions are carried by checks; `scripts/ship-gates.sh`), and the alerting rules of [ADR010](../../../../docs/ADR010-observability.md) and [ADR088 §6](../../../../docs/ADR088-platform-observability-ui.md) staying tested.
- **Expected outcome:** a change under `deploy/` gets its GitOps verdict in about 5 minutes in CI instead of 20, and locally fast enough that workers run the rule tests instead of skipping them.
- **Why now:** each `deploy/` push waits 20 minutes for gitops.yml, and the push races on `origin/main` that w35/m1118 eased for the backend gate still hit GitOps changes. Every new alert's test file adds to the serial sum. The static-server milestones (w37/m1133–m1138) each added rules and tests this month.
- **Render parity:** omitted. This changes only CI and local validation tooling and test files, with no REST, GraphQL, MCP or dashboard surface.
- **Decision state:** the per-file budget (t003) is this filing's recommendation, set from the measured times. It is no user decision, and t003 records the number it picks and why.

## Work record (2026-12-22)

**Where the time goes.** promtool evaluates all 212 rules of `alerting_rules.yml` at every `evaluation_interval` step from 0 to a group's last `eval_time`. A group therefore costs its steps, not its samples: run 51237578371 spent 1,175 s on 106,542 steps, about 11 ms a step. Samples are loaded lazily up to each step, so a series that runs past its last `eval_time` costs nothing. t002 cut steps instead of samples.

**The ten slowest groups** (t002 step 2), each timed alone with `promtool test rules --run` at its file's 1m `evaluation_interval` on the dev host, six at a time:

| group | file | input interval, samples | steps | seconds |
| --- | --- | --- | --- | --- |
| a large but flat sandbox registry stays silent | `alerts_test.yml` | 1m, 12,961 | 12,960 | 231.9 |
| the planned scale, 8.6 GB a month, stays quiet | `object_storage_egress_alerts_test.yml` | 1h, 241 | 12,000 | 215.8 |
| sandbox registry bytes above 100 GB and up half in a week warn | `alerts_test.yml` | 1m, 11,581 | 11,520 | 199.6 |
| a sweep reading 20 MB an hour passes 1 GB in three days and warns | `object_storage_egress_alerts_test.yml` | 1h, 121 | 6,000 | 90.3 |
| the replica that holds the lock changes and the counters restart from zero | `object_storage_egress_alerts_test.yml` | 1h, 124 | 6,000 | 89.9 |
| webhook silence fires only past the observed delivery gap, never on a fresh pod | `alerts_test.yml` | 1m, 4,801 | 4,800 | 73.7 |
| one event from any client in the day stays quiet | `cli_telemetry_alerts_test.yml` | 1m, 1,802 | 1,790 | 37.3 |
| Render CLI requests and a quiet bex launcher stay quiet | `cli_telemetry_alerts_test.yml` | 1m, 1,802 | 1,790 | 34.0 |
| an image that closed unsized warns once, a steady count does not | `alerts_test.yml` | 1h, 31 | 1,800 | 30.0 |
| a usage hour unmetered for a day pages before it can no longer be metered | `alerts_test.yml` | 1m, 1,862 | 1,830 | 29.1 |

A group of 241 hourly samples costs as much as one of 12,961 one-minute samples when their steps match.

**Moves** (each group whole, comments included; no `eval_time` moved, no series or rule changed):

- `alerts_test.yml` (138 groups) is gone. Its groups are now in `agent_session`, `backup_staleness`, `bex_api_origin`, `billing`, `billing_webhook`, `billing_webhook_silence`, `build`, `certificate`, `control_plane` (OpenBao and etcd), `egress_meter`, `kratos`, `node_disk_pressure`, `node_lifecycle` (node fence, drain guard, control-plane prune), `platform_model_credit`, `platform_pod`, `push_delivery`, `sandbox`, `sandbox_storage`, `sandbox_storage_growth`, `traefik`, `usage_metering`, `volume` (PersistentVolume and Zot) and `webhook_delivery`, each `<area>_alerts_test.yml`. Every non-blank line of the old file is in exactly one of them.
- `cli_telemetry_alerts_test.yml`'s five `CLIExecutionErrorShareHigh` groups moved to `cli_execution_error_alerts_test.yml`, so each half is about 7,500 steps. At four files at a time CI ran each half in about 128 s, over the budget (run 51259023211). `2dcf2527bf` moved two silence cases to `cli_telemetry_silence_alerts_test.yml` and three floor cases to `cli_execution_error_floor_alerts_test.yml`. `8cfb1f87b4` moved `sandbox_registry_alerts_test.yml`'s two summing cases (91.6 s in CI) to `sandbox_registry_sum_alerts_test.yml`.
- `object_storage_egress_alerts_test.yml`'s three `ObjectStorageSweepListingHigh` groups moved to `object_storage_sweep_listing_alerts_test.yml`.
- **Coarser evaluation** (a deviation from step 4, which proposed coarsening the input `interval`): two files evaluate less often, and their input samples are unchanged. `sandbox_storage_growth_alerts_test.yml` runs at `evaluation_interval: 15m`, so `SandboxStorageGrowth`'s `for: 1h` spans four evaluations, and its 72h, 192h and 216h are on steps (24,480 steps become 1,632). `object_storage_sweep_listing_alerts_test.yml` runs at 5m, so `ObjectStorageSweepListingHigh`'s `for: 30m` spans six evaluations, and 24h, 100h and 200h are on steps (24,000 become 4,800). Both alerts read their raw series only, with no recorded series and no `ALERTS`. Each file still fails under every mutation tried. For growth: a 1.6 ratio, `offset 1d`, a 150 GB floor, the growth clause removed, `for: 25h`. For listing: a 1.5 GB threshold, a `[1d]` window, `max` for `sum`, `for: 60h`.
- Readers of the old names follow them: `scripts/alerts-verify.sh` runs every file, and ADR010, ADR088, ADR093, ADR112 and ADR113 name the new files.

**Inventory (definition of done 2):** `python3 scripts/rule_test_inventory.py --against f96fc186b5` printed `identical to f96fc186b5: 992 assertions (904 alert, 88 promql), 0 dropped, 0 added`. `f96fc186b5` is the `main` this was built on, which still had `alerts_test.yml`.

**Timings (definition of done 1):**

| | before | after |
| --- | --- | --- |
| CI, gitops.yml `validate` step | 20m15s, its promtool phase 19m35s (run 51237578371) | 5m01s, its promtool phase 261 s, 63 files four at a time (run 51266620369 on `9e0f4cea8e` (2026-12-23)) |
| local promtool phase | 2,155 s (35m55s): each of the 36 files run alone, one after another, on the dev host at load 25 to 50 | 186 s wall for 60 files, 8 at a time, at load 13 to 30: 11.6 times faster |

The slowest files locally were `cli_execution_error_alerts_test.yml` (138.9 s), `cli_telemetry_alerts_test.yml` (138.5 s) and `sandbox_registry_alerts_test.yml` (106.2 s). The two CLI files warned over the 120 s budget, as a loaded host is meant to. A second run at a higher load took 305 s.

**Failures are named (definition of done 3):** with a `kratos_alerts_test.yml` assertion expecting `critical` and `BexApiOriginHighErrorRate`'s 0.05 raised to 0.5, the phase failed with `FAIL bex_api_origin_alerts_test.yml`, `FAIL kratos_alerts_test.yml`, each with promtool's output under it, and closed with `FAIL: alerting rules do not test clean in bex_api_origin_alerts_test.yml kratos_alerts_test.yml (deploy/gitops/base/rules/)`. The other 58 files reported `PASS`.

**In CI (closeout):** on run 51266620369 on `9e0f4cea8e` (2026-12-23) the slowest files were `object_storage_sweep_listing_alerts_test.yml` 74.8 s, `cli_execution_error_floor_alerts_test.yml` 73.8 s, `billing_webhook_silence_alerts_test.yml` 73.6 s and `cli_telemetry_alerts_test.yml` 63.8 s. All 63 passed under the 120 s budget, and about 1,000 CPU-seconds in all is what holds the phase at four and a half minutes on four CPUs. Four files at a time cost about 17 ms a step, against 11 ms for one file alone.
