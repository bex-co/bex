# w2 · m810 — Atomic, preflighted environment & project membership moves

**Worker:** worker2 **Goal:** eliminate silent service wipes on unknown/foreign IDs, stripped datastore isolation/IP controls on project membership writes, partial multi-field/multi-kind environment moves, and `ENV_GROUP_MOVE_LINKED_SERVICES` swallowing across REST, GraphQL, and MCP. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Validate every `serviceId` belongs to the target workspace before clearing existing members in `projects.Service.SetServices` and `environments.Service.SetServices` (`w31/039`) — **DONE** | 45m | — |
| [t002](done/t002.md) | Preserve `LabelEnvironment`, `LabelNetworkIsolation`, and `EnvironmentIPAllowList` for admitted datastore newcomers in `projects.Service.setResourceMembers`, fix `datastorePlacementRepair` isolation clear, `"Postgress"` typo, and `%q` error reflection (`w31/481`, `w31/482`) — **DONE** | 1h | — |
| [t003](done/t003.md) | Preflight `w1/191` linked-service env-group move guards in `environments.Service.SetEnvGroups` (`changeMembers`) and `ChangeResources` before mutating any group (`w31/498`) — **DONE** | 1h | t001 |
| [t004](done/t004.md) | Add write-role-first authorization and cross-kind preflight to `environments.Service.ChangeResources` so failed mixed-kind requests never transiently patch CRs or emit bogus events/audit rows (`w31/360`) — **DONE** | 1h | t003 |
| [t005](done/t005.md) | Preflight all requested fields in MCP `update_environment` and `update_project` before executing `core.PatchOps` so later failures commit zero partial mutations (`w31/086`, `w31/303`) — **DONE** | 45m | t001, t003 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t002, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 6h**.

## Definition of done

- Sending an unknown or foreign `serviceId` to REST `PUT /v1/projects/{id}/service-links`, REST `PUT /v1/environments/{id}/service-links`, GraphQL `setProjectServices`/`setEnvironmentServices`, or MCP `update_project`/`update_environment` returns `403` and leaves all existing service memberships and environment ACL/isolation labels untouched.
- A mixed-kind `POST`/`DELETE /v1/environments/{id}/resources` or multi-group `SetEnvGroups` call containing an invalid/foreign ID or a `w1/191`-held linked env group fails cleanly (`403` or `400 ENV_GROUP_MOVE_LINKED_SERVICES`) with zero CR patches, zero env-group mutations, zero `service_moved` events, and zero `"status": "success"` audit rows.
- `projects.Service.setResourceMembers` preserves `LabelEnvironment`, `LabelNetworkIsolation`, and `EnvironmentIPAllowList` on datastores already in one of the project's environments (without demanding exit Admin to stay in the same environment), `datastorePlacementRepair.repair` clears `LabelNetworkIsolation` on detached datastores, plural Postgres refusals do not print `"Postgress"`, and error builders do not reflect arbitrary untrusted caller IDs verbatim via `%q`.
- Multi-field MCP `update_project` and `update_environment` calls preflight all requested changes so no earlier rename, ACL, or membership mutation persists when a later field fails.
- `cd lego/backend && go test ./...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-06), verified at `HEAD` `d446abdd13`; promotes and absorbs [w31/039](../../../w31/done/039.md), [w31/086](../../../w31/done/086.md), [w31/303](../../../w31/done/303.md), [w31/360](../../../w31/done/360.md), [w31/481](../../../w31/done/481.md), [w31/482](../../../w31/done/482.md), and [w31/498](../../../w31/done/498.md).
- **Goal linkage:** ADR008 § Render parity first ([docs/ADR018/deployment-sources-iac.md](../../../../docs/ADR018/deployment-sources-iac.md) § Projects & environments) and [docs/ADR032-environments.md](../../../../docs/ADR032-environments.md).
- **Expected outcome:** No project or environment placement write across REST, GraphQL, or MCP can silently wipe services, strip environment network isolation/IP rules, partially mutate unrelated members, or emit phantom `service_moved` events on refused moves.
- **Why now:** `w1/m764` and `w1/191` recently tightened Render project/environment placement invariants; these preflight and label-preservation defects directly violate those guarantees on live production endpoints.
- **Render parity:** included — touches REST, GraphQL, and MCP project/environment membership and move contracts.
