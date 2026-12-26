# w37 · m1145 — Platform logs say only what failed

**Worker:** worker37 **Goal:** bex-api's and the operator's error lines are real failures: an endless recovery retry, a library's errors for answers bex handles, a dropped logger and a replica write conflict no longer fill them. **Status:** done (t001–t003, t006 and t007 done in `7eb3c0e1b4`, t004 already met by w22/124's `54424d59a3`, t005 read on production on 2026-12-26)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Dispatch recovery treats a workspace with no sandbox tenant key as nothing to clean — **DONE** | 40m | — |
| [t002](done/t002.md) | stripe-go logs through bex and stays quiet on refusals bex already handles — **DONE** | 25m | — |
| [t003](done/t003.md) | bex-api sets controller-runtime's logger, so rollback and env-group lines print — **DONE** | 25m | — |
| [t004](done/t004.md) | A read replica's Cluster write stops conflicting with CNPG's — **DONE** | 45m | — |
| [t005](done/t005.md) | Production check: 24 hours with none of the four messages — **DONE** | 20m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t001, t002, t003, t004 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t001, t002, t003, t004 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t005, t006, t007 |

Total: **8 tasks, about 3h30m**.

## Definition of done

1. A dispatch whose workspace has no sandbox tenant key is cleaned once instead of retried every minute, and a real cleanup failure is still retried.
2. A duplicate meter event Stripe refuses leaves no `[ERROR]` line, and an unexpected Stripe error is still logged.
3. The lines `deploys/rollback_config.go` and `envgroups/service.go` write appear in bex-api's log, and the `SetLogger` stack dump does not.
4. An envtest shows a read replica booting with no conflict error, and a spec change still reaching its `Cluster`. (2026-12-24: met by w22/124's `54424d59a3` and its fake-client test, whose updates check resourceVersions; see t004.)
5. For 24 hours of production after the pin carries t001–t004, none of the four messages appears (`## Evidence`).

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality and performance improvement for w37`, 2026-12-23, item 5, filed with `/pm them to w37`.
- **Evidence** (production pin `ef22e67e8d9f`, bex-api's two replicas from 2026-12-22 22:39Z to 2026-12-23 04:27Z, 869 lines):
  - 318 lines: the dispatch recovery's cleanup failure for one customer workspace (t001).
  - 116 lines: stripe-go's `[ERROR]` for duplicate meter events bex treats as accepted (t002).
  - 119 lines: controller-runtime's `SetLogger` stack dump, after which its lines are dropped (t003).
  - Together, 553 of 869 lines (64%). The operator logged 159 replica conflicts in about 100 seconds (t004), most of its 183 error lines in 6 hours.
- **Goal linkage:** operability of the platform. The `alert-triage` routine and `/rt-fix-prod-crashes` read these logs, and the recovery tick spends its 10-second budget on a cleanup that cannot succeed.
- **Expected outcome:** an error line in bex-api's log is something to act on, and rollback and env-group events are visible when they are needed.
- **Why now:** measured on the current pin. Each fix is small and makes the next production read cheaper.
- **Render parity omitted:** logging and an operator write path only, with no REST, GraphQL, MCP or dashboard surface.

## Evidence

Read on 2026-12-26 by the `/loopx w37` worker, from Loki in `bex-system` (bex-api's replicas and the operator's), with production on pin `86912a58e32f`.

- **When production first ran the fix.** Pin `9041f9a5e17a` (pin commit `6e416172ed`, 2026-12-24T10:56Z) is the first that carries `7eb3c0e1b4`. Its deploy job (run `51564720219`) rolled it from 10:55Z to 11:04Z, and every later pin descends from it. The dispatch named `46118435a76a` (2026-12-25T07:51Z) as the first, but Loki agrees with the pin history: the last recovery cleanup failure is at 2026-12-24T11:02:13Z, from a pod the roll replaced, and the last duplicate-meter `[ERROR]` falls in the hour to 11:00Z. So the 24 hours ran from 2026-12-24T11:05Z to 2026-12-25T11:05Z. The read also covers the 16 hours after them, to 2026-12-26T03:20Z.
- **Counts:**

  | Lines | 24 h before, to 2026-12-24T10:55Z | 24 h after, to 2026-12-25T11:05Z | 40.25 h after, to 2026-12-26T03:20Z |
  | --- | --: | --: | --: |
  | `dispatch recovery: cleanup failed` (t001) | 1305 | 0 | 0 |
  | `An event already exists with identifier` (t002) | 1347 | 0 | 0 |
  | `log.SetLogger(...) was never called` (t003) | 4 | 0 | 0 |
  | `Operation cannot be fulfilled on clusters.postgresql.cnpg.io` naming `read replica` (t004) | 257 | 0 | 0 |
  | bex-api `[ERROR]` lines | 1351 | 0 | 0 |
  | bex-api lines containing `error` | 1464 | 32 | 60 |
  | bex-api lines | 6352 (266.5 an hour) | 2636 (109.8 an hour) | 4716 (117.2 an hour) |

  The filing's figure was 150 lines an hour (869 in 5.8 hours). The 257 replica conflicts before all fall in the hour to 2026-12-23T13:00Z, as t004 recorded.

- **The dump.** bex-api started 22 times in the 24 hours (44 in the 40), and no start printed it. No `controller-runtime:` line came either, and no rollback or env-group link refusal ran, so nothing called the logger that used to dump. That it prints those lines without one stands on t003's tests.
- **Read replicas (t005 step 3).** None was created in the window: neither bex-api nor the operator logged a line naming a read replica, and production holds no replica Cluster now. t004 stands on w22/124's test and production check.
- **Still in the logs.** These are outside the four messages:
  - The operator logged 19 Cluster conflicts on two `bex-canary` primary Clusters: 2 at 2026-12-24T20:24:07Z and 17 between 2026-12-25T05:14:52Z and 05:14:59Z. Each burst converged within 7 s. t004 recorded this shape and left it out of scope.
  - bex-api logged three lines in 40 hours that name no failure to act on: 35 `bex-api graphql: internal error: context canceled`, 16 `controlplane: record observed service state …` refused by the `service_event_checkpoints_app_id_fkey` foreign key, and 8 `billing: stripe-go: Request failed with error: … context canceled`. They are filed as w37/055.
- **Rerun.** `kubectl -n monitoring port-forward svc/loki 3100:3100`, then `sum(count_over_time({namespace="bex-system", pod=~"bex-api-.*|bex-controller-manager-.*"} |= "<message>" [24h]))` at 2026-12-25T11:05Z, and the same with no filter and `pod=~"bex-api-.*"` for the line total.
