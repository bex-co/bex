# w33 · m1145 — Refresh Blueprint port references only on sync

**Worker:** worker33 **Goal:** A target port edit leaves its consumers running with their last synced configuration until the next Blueprint sync. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Stop port edits from redeploying synced consumers | 40m | — |
| [t002](t002.md) | Resolve the serving port on first apply and each subsequent sync | 35m | t001 |
| [t003](t003.md) | Retire obsolete tracking and update the port reference contract | 30m | t002 |
| [t004](t004.md) | Render parity | 25m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

7 tasks, 3h 05m including verification and closeout.

## Definition of done

- Sync a consumer with `port` and `hostport` set from a target serving on `10000`. Change the target to `8080` without syncing. After the old polling interval, both consumer values and its restart and deploy history remain unchanged. The target’s own address can change normally.
- The next plan identifies an environment update without changing the running consumer. Sync applies both values together, with one deployment for a running consumer. A repeat sync does nothing. A suspended consumer remains suspended.
- Cover a declared target, a target outside the file, first provisioning with an explicit nondefault port, a newly discovered image port, and an older App with reference metadata. Preserve a usable first deployment and never publish an unpromoted candidate. Later promotions alone cannot change an already synced consumer.
- Confirm the result across the available customer surfaces in every workspace. Correct the ADRs and tests that currently promise background updates.

## Source + Goal linkage

- **Source:** The 2026-12-14 w33 Blueprint environment brainstorm, item 2. [Render’s reference timing](https://render.com/docs/blueprint-spec#referencing-service-properties) ties updates to sync. [ADR049](../../../docs/ADR049-render-yaml-parity.md#fromservice-port-references-follow-the-real-port-w6m148-2026-10-20) records the divergence. The [Blueprint row](../../../docs/ADR018/deployment-sources-iac.md) contains no sign-off for it.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and [Blueprint IaC](../../../docs/ADR018/deployment-sources-iac.md). The Render parity task covers user-visible planning, deployment and dashboard behavior.
- **Expected outcome:** A port change alone opens zero consumer deploys. A plan shows the pending change and applying the Blueprint updates both variables once.
- **Why now:** At `583184d0c5`, `TestServiceRefPropagatorFollowsSetPort` passed by observing one deployment without a sync. `cmd/api/main.go` runs this check every 20 seconds. That can restart a dependent service before its owner reviews the new configuration.
- **Scope:** Keep w6/188’s first-deploy behavior and w4/m742’s support for existing services. w33/m804 covers batching copied variable values during a sync. This milestone addresses a separate writer that acts between syncs.
