# w37 · m1145 — Platform logs say only what failed

**Worker:** worker37 **Goal:** bex-api's and the operator's error lines are real failures: an endless recovery retry, a library's errors for answers bex handles, a dropped logger and a replica write conflict no longer fill them. **Status:** blocked (t001–t003, t006 and t007 done in `7eb3c0e1b4`, t004 already met by w22/124's `54424d59a3`; t005 waits for 24 hours of production on a pin that carries `7eb3c0e1b4`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Dispatch recovery treats a workspace with no sandbox tenant key as nothing to clean — **DONE** | 40m | — |
| [t002](done/t002.md) | stripe-go logs through bex and stays quiet on refusals bex already handles — **DONE** | 25m | — |
| [t003](done/t003.md) | bex-api sets controller-runtime's logger, so rollback and env-group lines print — **DONE** | 25m | — |
| [t004](done/t004.md) | A read replica's Cluster write stops conflicting with CNPG's — **DONE** | 45m | — |
| [t005](t005.md) | Production check: 24 hours with none of the four messages | 20m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t001, t002, t003, t004 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t001, t002, t003, t004 |
| [t008](t008.md) | Closeout | 10m | t005, t006, t007 |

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
