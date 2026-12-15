# w33 · m1145 — Refresh Blueprint port references only on sync

**Worker:** worker33 **Goal:** A target port edit leaves its consumers running with their last synced configuration until the next Blueprint sync. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Stop port edits from redeploying synced consumers — **DONE** | 40m | — |
| [t002](done/t002.md) | Resolve the serving port on first apply and each subsequent sync — **DONE** | 35m | t001 |
| [t003](done/t003.md) | Retire obsolete tracking and update the port reference contract — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

7 tasks, 3h 05m including verification and closeout.

## Definition of done

- Sync a consumer with `port` and `hostport` set from a target serving on `10000`. Change the target to `8080` without syncing. After the old polling interval, both consumer values and its restart and deploy history remain unchanged. The target’s own address can change normally.
- The next plan identifies an environment update without changing the running consumer. Sync applies both values together, with one deployment for a running consumer. A repeat sync does nothing. A suspended consumer remains suspended.
- Cover a declared target, a target outside the file, first provisioning with an explicit nondefault port, a newly discovered image port, and an older App with reference metadata. Preserve a usable first deployment and never publish an unpromoted candidate. Later promotions alone cannot change an already synced consumer.
- Confirm the result across the available customer surfaces in every workspace. Correct the ADRs and tests that currently promise background updates.

## Source + Goal linkage

- **Source:** The 2026-12-14 w33 Blueprint environment brainstorm, item 2. [Render’s reference timing](https://render.com/docs/blueprint-spec#referencing-service-properties) ties updates to sync. [ADR049](../../../../docs/ADR049-render-yaml-parity.md#fromservice-port-references-follow-the-real-port-w6m148-2026-10-20) records the divergence. The [Blueprint row](../../../../docs/ADR018/deployment-sources-iac.md) contains no sign-off for it.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [Blueprint IaC](../../../../docs/ADR018/deployment-sources-iac.md). The Render parity task covers user-visible planning, deployment and dashboard behavior.
- **Expected outcome:** A port change alone opens zero consumer deploys. A plan shows the pending change and applying the Blueprint updates both variables once.
- **Why now:** At `583184d0c5`, `TestServiceRefPropagatorFollowsSetPort` passed by observing one deployment without a sync. `cmd/api/main.go` runs this check every 20 seconds. That can restart a dependent service before its owner reviews the new configuration.
- **Scope:** Keep w6/188’s first-deploy behavior and w4/m742’s support for existing services. w33/m804 covers batching copied variable values during a sync. This milestone addresses a separate writer that acts between syncs.

## Verification on 2026-12-14

- **t001.** The former `TestServiceRefPropagatorFollowsSetPort` reproduced a deployment without a sync. Before the change, four regression cases caught writes to declared, external and legacy consumers, including a suspended one. Now changing the target from `10000` to `8080` changes its internal address while the consumer retains both literals, its restart timestamp, resource version and deployment history. A separate local run exercised the actual worker for 21 seconds with a legacy record. The committed tests drive two ticks directly.
- **t002.** Forward and mutual references get a usable address on the first write. An explicit `PORT=6379` resolves immediately. With no configured image port, the consumer starts with `10000`. The tests with first promotions to `10000` and `8123` both failed on a later promotion before this change. Now only the first serving network can complete discovery. A candidate alone and a linked group's early `PORT` leave the consumer alone. A later promotion to `7000` appears in the next plan and applies on sync.
- **t003.** The old label and annotation are inert. Only unresolved first image ports have records. A confirmed default, a missing or replaced target, removal from the file and disconnect all retire the corresponding record. Disconnect also drops old metadata. The capability registry points at `TestBlueprintPortReferencesFollowAnEditedTargetPort`. ADR013, ADR041 D3, ADR049, ADR089 D4 and the [Blueprint row](../../../../docs/ADR018/deployment-sources-iac.md) reflect this lifecycle.
- **t004.** [Render documents refresh on sync](https://render.com/docs/blueprint-spec#referencing-service-properties). The provisional port and one-time correction are bex's first-deployment behavior. REST, GraphQL and MCP validation returned a read-only `envVars` update. Applying the same file twice through each surface opened one Blueprint deployment in total. A suspended consumer saved both values without resuming. The dashboard's Blueprint plan and sync components already display the changed field and consume the shared API. All 216 Blueprint tests passed. These checks used local handlers, test Apps, a recording deployment store and dashboard component tests. No hosted replay was performed.
- **t005 and t006.** The three simplify reviews led to shared plan assertions, cached lookups per pass, one consistent target snapshot, and a regression for `PORT` appearing before image promotion. Tests also cover stale replicas, edits and key removal during discovery. The full backend suite (including `cmd/api`, `internal/api` and `internal/apps`) and operator `make lint` passed.
- **t007.** All seven tasks are complete. The board, ADR registry and documentation links were checked.
