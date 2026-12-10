# 312 — `apps.Service.resolveBlueprintResourcesFromIR` reports stale pre-rename names for externally renamed environment groups and drops externally renamed build sources from `get_blueprint`, `GET /v1/blueprints/{id}`, and GraphQL `blueprint`

Why: `w6/190` (`e8a7d02361`) fixed `resolveBlueprintResourcesFromIR` (`lego/backend/internal/apps/blueprint.go:2683-2695`) so Blueprint-managed services always report their live display name (`core.DisplayedAppName(a)`), even after an external rename, matching `GET /v1/services/{id}`. The two sibling resource arms right below it in the same function still diverge: (1) `BlueprintResourceEnvVarGroup` (`:2660-2671,2714-2719`) merges `BlueprintEnvGroupClaims` into `envGroupByName` so an externally renamed env group still resolves its `evg-` ID, but hardcodes `Name: resource.Name` (the stale pre-rename manifest name) instead of its live name (contradicting `get_env_group`, `GET /v1/env-groups/{id}`, and `blueprintEnvGroupDetachments` at `blueprint_detach.go:161`); and (2) `BlueprintResourceBuildSource` (`:2645-2649,2720-2725`) looks up `buildSourceByName[resource.Name]` where `snap.buildSources` (`blueprint_build_sources.go:196-225`) indexes carriers by mutable `DisplayName`, so renaming a Blueprint-managed build source via `update_build_source` / `PATCH /v1/build-sources/{id}` makes it vanish completely from `blueprint.resources` across MCP, REST, GraphQL, and the dashboard Resources page even while it remains managed by the Blueprint.

### Externally renaming a Blueprint-managed environment group leaves a stale name in `get_blueprint.resources`, and renaming a managed build source makes it disappear from `get_blueprint.resources` across MCP, REST, and GraphQL

- **Severity:** major
- **Versions:** deployed pin `1f9f8125e197` (`5c6ba01912`, active on production during run; zero diff in `lego/backend/internal/apps/blueprint.go` vs `origin/main` `4c95e5e748`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-30, endpoints `POST /mcp` (`sync_blueprint`, `get_blueprint`, `rename_env_group`, `update_build_source`), REST `GET /v1/blueprints/{id}`, and GraphQL `Query.blueprint`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), disposable free fixtures (`exs-dc6f5n0dmphc738qbpbg`, `evg-dc6f5dgdmphc738qbp2g`, `bds-dc6f5dgdmphc738qbp30`, `srv-dc6f5dodmphc738qbp50` — all disconnected/deleted and confirmed `404` after run), run-minted all-permissions API key (revoked after run). Zero baseline resources mutated.
- **Repro:**
  ```sh
  WS=tea-daif693dqjvc73e7as3g
  BP=exs-dc6f5n0dmphc738qbpbg
  EVG=evg-dc6f5dgdmphc738qbp2g
  BDS=bds-dc6f5dgdmphc738qbp30

  # Prerequisite: Blueprint $BP manages $EVG ("qa-20261129-r7m2-dpevg"),
  # $BDS ("qa-20261129-r7m2-dpbds"), and $SRV ("qa-20261129-r7m2-dpweb").
  # Baseline get_blueprint lists all three under their declared names.

  # 1. Externally rename the managed env group and managed build source:
  python3 scripts/qa-mcp.py --key-file <key.json> call rename_env_group \
    "{\"workspaceId\":\"${WS}\",\"id\":\"${EVG}\",\"name\":\"qa-20261129-r7m2-dpevg-ren\"}"
  python3 scripts/qa-mcp.py --key-file <key.json> call update_build_source \
    "{\"workspaceId\":\"${WS}\",\"buildSourceId\":\"${BDS}\",\"name\":\"qa-20261129-r7m2-dpbds-ren\"}"

  # 2. Bug: MCP, REST, and GraphQL all report stale name "qa-20261129-r7m2-dpevg" for $EVG
  #    and completely drop $BDS from resources:
  python3 scripts/qa-mcp.py --key-file <key.json> call get_blueprint \
    "{\"workspaceId\":\"${WS}\",\"blueprintId\":\"${BP}\"}"
  python3 scripts/qa-mcp.py --key-file <key.json> rest GET "/v1/blueprints/${BP}"
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($id:String!,$o:String!){ blueprint(id:$id,ownerId:$o){ resources { id name type } } }' \
    "{\"id\":\"${BP}\",\"o\":\"${WS}\"}"
  ```
- **Expected / actual:**
  - **Expected:** `get_blueprint`, `GET /v1/blueprints/{id}`, and GraphQL `blueprint.resources` agree with each resource's live detail read (`get_env_group`, `get_build_source`, `get_service`), listing `evg-dc6f5dgdmphc738qbp2g` under its live name `"qa-20261129-r7m2-dpevg-ren"` and keeping `bds-dc6f5dgdmphc738qbp30` listed under its live name `"qa-20261129-r7m2-dpbds-ren"` (matching `w6/190` for renamed services and `w3-routine/152` for renamed env groups in detachments).
  - **Actual:**
    - Baseline `get_blueprint` (`rndr-id: d0f58cbb-9a4f-7c57`) listed all three: `evg-dc6f5dgdmphc738qbp2g` (`qa-20261129-r7m2-dpevg`), `bds-dc6f5dgdmphc738qbp30` (`qa-20261129-r7m2-dpbds`), and `srv-dc6f5dodmphc738qbp50` (`qa-20261129-r7m2-dpweb`).
    - After renaming `evg-dc6f5dgdmphc738qbp2g` → `qa-20261129-r7m2-dpevg-ren` (`rndr-id: b5d2f885-4487-2139`) and `bds-dc6f5dgdmphc738qbp30` → `qa-20261129-r7m2-dpbds-ren` (`rndr-id: 6a91671f-dec0-85f0`), MCP `get_blueprint` (`rndr-id: bc5da443-aca1-551b`), REST `GET /v1/blueprints/exs-dc6f5n0dmphc738qbpbg` (`rndr-id: 2d0806cf-6739-bde9`), and GraphQL `Query.blueprint` (`rndr-id: 7671537a-6a8b-5ba4`) all returned only two items:
      1. `{"id":"evg-dc6f5dgdmphc738qbp2g","name":"qa-20261129-r7m2-dpevg","type":"environment_group"}` (stale pre-rename name), and
      2. `{"id":"srv-dc6f5dodmphc738qbp50","name":"qa-20261129-r7m2-dpweb","type":"web_service"}` — `bds-dc6f5dgdmphc738qbp30` vanished completely.
- **Wire evidence:**
  - Baseline: `POST /mcp` `get_blueprint` (`rndr-id: d0f58cbb-9a4f-7c57`) → `resources` contains `evg-dc6f5dgdmphc738qbp2g`, `bds-dc6f5dgdmphc738qbp30`, `srv-dc6f5dodmphc738qbp50`.
  - Renames: `rename_env_group` (`rndr-id: b5d2f885-4487-2139`) → `"name": "qa-20261129-r7m2-dpevg-ren"`; `update_build_source` (`rndr-id: 6a91671f-dec0-85f0`) → `"name": "qa-20261129-r7m2-dpbds-ren"`.
  - After renames: MCP `get_blueprint` (`rndr-id: bc5da443-aca1-551b`), REST `GET /v1/blueprints/exs-dc6f5n0dmphc738qbpbg` (`rndr-id: 2d0806cf-6739-bde9`), and GraphQL `Query.blueprint` (`rndr-id: 7671537a-6a8b-5ba4`) → all `200`, all emit stale `"name": "qa-20261129-r7m2-dpevg"` for `evg-dc6f5dgdmphc738qbp2g` and omit `bds-dc6f5dgdmphc738qbp30`.
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  1. `lego/backend/internal/apps/blueprint.go:2659-2671,2714-2719` (`resolveBlueprintResourcesFromIR`): `groups` from `s.EnvGroups.GroupIDsByName(ctx)` carries the live `liveName -> groupID` mapping, and `claims` from `s.Blueprints.BlueprintEnvGroupClaims(ctx, tenantID, b.ID)` carries `declaredName -> groupID`. The code copies both into `envGroupByName` without building a `liveNameByID` inverse map (compare `blueprint_detach.go:138-141`), and line `:2719` emits `Name: resource.Name` instead of `cmp.Or(liveNameByID[groupID], resource.Name)`.
  2. `lego/backend/internal/apps/blueprint.go:2645-2649,2720-2725`: `snap.buildSources(ctx)` (`lego/backend/internal/apps/blueprint_build_sources.go:196-225`) indexes carriers by `buildSourceName(a)` (`cmp.Or(a.Spec.DisplayName, core.AppPublicName(a))`). Unlike regular services (whose `snap.services` key `core.AppPublicName(a)` is immutable across `SetDisplayName`), `UpdateBuildSource` mutates `Spec.DisplayName` directly, so `buildSourceByName[resource.Name]` misses after any external rename — and `:2725` also emits `resource.Name` instead of `buildSourceName(carrier)`.
- **Fix:**
  1. In `resolveBlueprintResourcesFromIR` (`lego/backend/internal/apps/blueprint.go:2659-2671,2714-2719`): build `liveEnvGroupNameByID := map[string]string{}` from `s.EnvGroups.GroupIDsByName(ctx)` before merging `claims`, and emit `Name: cmp.Or(liveEnvGroupNameByID[groupID], resource.Name)` (skipping any claimed group ID absent from `liveEnvGroupNameByID` if deleted).
  2. For `BlueprintResourceBuildSource` (`:2645-2649,2720-2725`): when `buildSourceByName[resource.Name]` misses (or alongside it), also index/resolve carriers carrying `carrier.Labels[core.LabelBlueprint] == b.ID` (or store/record the build source ID in a durable claim or immutable name/annotation, matching how `blueprint_env_group_claims` tracks env groups by ID across renames in `w8-routine/382`), and emit `Name: buildSourceName(carrier)`. Check whether `blueprint.go`'s `resolveBlueprintResourcesFromIR` for Postgres/Key Value (if `update_postgres`/`update_key_value` can rename `Spec.Name`) has the same gap and note or fix alongside.
  3. Surface impact: fixes MCP `get_blueprint`, REST `GET /v1/blueprints/{id}`, GraphQL `Query.blueprint`, and the dashboard Blueprint Resources page from one shared projection.
- **Blast radius:** `lego/backend/internal/apps/blueprint.go` and `lego/backend/internal/apps/blueprint_names_test.go` (plus `blueprint_ownership.go` / `build_sources.go` if build-source rename tracking is extended to `blueprintDetachments` and `blueprintActionPlan`).
- **Regression checks:**
  - Unit tests in `lego/backend/internal/apps/blueprint_names_test.go` (extending `TestBlueprintResourcesReportServiceDisplayNamesAcrossSurfaces`) verifying:
    1. After renaming a Blueprint-managed env group outside the file, MCP `get_blueprint`, REST `GET /v1/blueprints/{id}`, and GraphQL `blueprint` report its live name (matching `GET /v1/env-groups/{id}`).
    2. After renaming a Blueprint-managed build source outside the file, MCP `get_blueprint`, REST `GET /v1/blueprints/{id}`, and GraphQL `blueprint` still include it under its live name (matching `GET /v1/build-sources/{id}`).
    3. `cd lego/backend && go test ./internal/apps/...` passes.
  - Post-deploy live check: replay the external rename repro on a disposable Blueprint and confirm `get_blueprint` across MCP, REST, and GraphQL returns both live renamed names.
- **Unverified:** External rename behavior of Blueprint-managed Postgres (`update_postgres` `name`) and Key Value (`update_key_value` `name`) in `resolveBlueprintResourcesFromIR` was not tested live (both lookup `dbByName[resource.Name]` / `keyValueByName[resource.Name]` by mutable `Spec.Name` at `blueprint.go:2641,2654` and should be audited alongside build sources during implementation).
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `resolveBlueprintResourcesFromIR`, `w6/190`, `rename_env_group`, and `buildSourceByName`: `w6/done/190` (`e8a7d02361`) fixed service display names in `resolveBlueprintResourcesFromIR` and `blueprintDetachments` only; `w3-routine/done/152` (`868e8374bb`) fixed live env-group names in `blueprintDetachments` only; `w34-routine/305` covers `prepareSyncManifest`/`runSync` passing `""` to `blueprintActionPlan` for renamed env groups. Zero items cover stale env-group names or vanishing renamed build sources in `resolveBlueprintResourcesFromIR` (`get_blueprint`). Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff between deployed pin `1f9f8125e197` and `origin/main` `4c95e5e748`).
- **Estimate:** ~30m

## Scope note (2026-12-07)

The externally renamed build-source arm in `resolveBlueprintResourcesFromIR` is now owned by [`w36/m837`](../done/m837/README.md) (`t003`). The externally renamed environment-group arm remains open here.
