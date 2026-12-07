# w36 · m837 — Blueprint `buildSources` full-lifecycle parity (`render.yaml` validate, plan, sync, detach, suffix, and export)

**Worker:** worker36 **Goal:** Close every remaining parity gap where `render.yaml` Blueprints mishandle `buildSources` relative to Render's Blueprint spec: `git.region`, `sync: false` manual env vars, detachment detection, external renames, `existingResources: create_new` suffixing, create-cap preflighting, and scoped-key enforcement. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                                                           | est | depends_on |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --- | ---------- |
| t001 | Thread `buildSources[].git.region` through `parseBuildSource`, cross-region link validation, apply, and `generate_blueprint` — **DONE**                                         | 45m | —          |
| t002 | Include `buildSources` `sync: false` env vars in `syncFalseVars`, `requiredManualEnvVars`, `validateBlueprintEnvVarValues`, `DeployStack`, and `ApproveBlueprint` — **DONE**     | 50m | —          |
| t003 | Fix Blueprint `build_source` detachment detection (`blueprintDetachments`) and externally renamed build-source reads (`resolveBlueprintResourcesFromIR`) — **DONE**             | 50m | —          |
| t004 | Wire `buildSources` into `suffixBlueprintResources`/`blueprintMatchedResources`, `previewStackCreates`/`previewStackCountCaps`, and scoped-key Blueprint apply checks — **DONE** | 1h  | t001, t002 |
| t005 | Render parity — **DONE**                                                                                                                                                        | 25m | t003, t004 |
| t006 | Simplify — **DONE**                                                                                                                                                             | 20m | t005       |
| t007 | Test coverage — **DONE**                                                                                                                                                        | 35m | t005, t006 |
| t008 | Closeout — **DONE**                                                                                                                                                             | 15m | t007       |

## Definition of done

- A `render.yaml` declaring `buildSources[].git.region: frankfurt` and a linked `services[].region: frankfurt` validates, plans, applies with the build source in `frankfurt`, refuses cross-region mismatches at validate/plan before writing anything, and round-trips `git.region` in `generate_blueprint`.
- `buildSources[].git.envVars` with `sync: false` appear in `plan.syncFalseVars` and `requiredManualEnvVars` (`serviceType: "buildSource"`), are accepted by `validateBlueprintEnvVarValues`, `DeployStack`, and `ApproveBlueprint` (without colliding with a same-named service), and seed into the carrier's env store.
- Removing a `buildSource` from `render.yaml` (even when zero `buildSources` remain) plans and executes a `detach` action; externally renamed build sources report their live display name in `GET /v1/blueprints/{id}`, GraphQL `blueprint`, and MCP `get_blueprint`.
- `existingResources: create_new` suffixes `buildSources` (root, `ungrouped`, `projects[].buildSources`) and rewrites `services[].buildSource`; `preview_blueprint.matchedResources` includes colliding build sources; `validate` / `plan` reject manifests exceeding `BUILD_SOURCE_LIMIT` via `previewStackCreates`/`previewStackCountCaps`; and scoped API keys without `buildsources.manage` / `buildsources.env.set` cannot create/mutate build sources through Blueprint apply.
- `go test ./internal/apps/... ./internal/api/...` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Build Sources Render parity) 2026-12-07; absorbs [`w34-routine/065`](../../../w34-routine/done/065.md), [`284`](../../../w34-routine/done/284.md), [`295`](../../../w34-routine/done/295.md), [`311`](../../../w34-routine/done/311.md), [`314`](../../../w34-routine/done/314.md), [`315`](../../../w34-routine/done/315.md) and the build-source slice of [`w34-routine/312`](../../../w34-routine/312.md).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and Render Blueprint / CLI `ea blueprints` compatibility ([ADR049](../../../../docs/ADR049-render-yaml-parity.md), [ADR097](../../../../docs/ADR097-build-sources.md)).
- **Expected outcome:** `render.yaml` manifests using `buildSources` behave identically to services across regional placement, manual secrets, detachments, `create_new` isolation, quota preflight, scoped keys, and export.
- **Why now:** All seven Blueprint `buildSources` defects are live on `main` and cause silent region drops, failed `sync: false` onboarding, orphaned claims, and `create_new` name collisions.
- **Render parity task:** Included (`t005`) because this milestone changes REST, GraphQL, MCP, CLI `blueprints validate`, and `render.yaml` IaC contracts.
