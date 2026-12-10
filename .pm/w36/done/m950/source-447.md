# 447 — `planBlueprintSync` (`SettleNoChangesPlan`) settles a `created` Blueprint to `in_sync`/`paused` on `no_changes` without claiming ownership or stamping `bex.co/blueprint-id` / `bex.co/blueprint-env`, leaving `resources: []` and allowing multiple Blueprints to adopt the same resource

Why: When a user connects a Blueprint with `existingResources: "adopt"` (the REST default and an explicit option on MCP `create_blueprint` / GraphQL `createPlannedBlueprint`) whose declared resources already exist unmanaged in the workspace and already match the file (for example, reconnecting a Blueprint after disconnecting it, or adopting any matching service/database/key-value store), `apps.Service.planBlueprintSync` ([lego/backend/internal/apps/blueprint_onboarding.go:331-347](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L331-L347)) calls `plans.SettleNoChangesPlan` ([lego/backend/internal/store/blueprint_plans.go:218-238](../../../../lego/backend/internal/store/blueprint_plans.go#L218-L238)). `SettleNoChangesPlan` transitions the Blueprint out of `created` to `in_sync` or `paused`, writes `manifest`, and stamps `last_sync_at` — **without** calling `stampBlueprintOwnership` ([lego/backend/internal/apps/blueprint_ownership.go:348-455](../../../../lego/backend/internal/apps/blueprint_ownership.go#L348-L455)). Consequently, no `blueprint_resource_claims` or `blueprint_env_group_claims` rows are written and neither `core.LabelBlueprint` (`bex.co/blueprint-id`) nor `core.AnnotationBlueprintEnv` (`bex.co/blueprint-env`) is patched onto the live resources: `get_blueprint` returns `"resources": []` despite `status: "paused"`/`"in_sync"`, `service.blueprintId` stays `null`, manifest env vars lack `managedBy: "blueprint"`, **multiple** Blueprints simultaneously settle on the exact same live resource with zero `BLUEPRINT_RESOURCE_CONFLICT`, and later removing the resource from `render.yaml` plans zero `detach` actions.

### Adopting already-matching unmanaged resources settles a `created` Blueprint as `in_sync`/`paused` on `no_changes` without claiming ownership, leaving `resources: []` and breaking single-Blueprint ownership enforcement

- **Severity:** major
- **Versions:** deployed pin `d5e9a3e0f3` (image SHA `818bc30a9576`, active on production during run; zero diff in `lego/backend/internal/apps/blueprint_onboarding.go`, `lego/backend/internal/apps/blueprint_ownership.go`, and `lego/backend/internal/store/blueprint_plans.go` vs `origin/main` `85eaa44789`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@e67b4a073655e91c6635d77e47c46dff7dfd0bec`
- **Context:** 2026-12-03, endpoints `POST /mcp` (`create_blueprint`, `get_blueprint`, `plan_blueprint`, `list_env_vars`, `disconnect_blueprint`), REST `POST /v1/blueprints` and `POST /v1/blueprints/{id}/sync`, and `POST /graphql` (`Query.service`) at `https://api.bex.co`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (revoked after run). Disposable fixtures created and deleted (`404` verified) after run: service `srv-dc8vh9avhsas73d4fdm0` (`retained-env`, free `traefik/whoami`) and Blueprints `exs-dc8vha2vhsas73d4fdng` (`qa-20261203-a7f3c9-adopt-a`), `exs-dc8vhavsch0s73918o7g` (`qa-20261203-a7f3c9-adopt-b`), `exs-dc8vhjivhsas73d4fdr0` (`qa-20261203-a7f3c9-adopt-c`), and `exs-dc8vhkvsch0s73918oc0` (`qa-20261203-a7f3c9-adopt-d`). Zero baseline resources modified.
- **Repro:**

  ```sh
  # 1. Produce an unmanaged live service whose spec already matches examples/retained-env/dropped.yaml
  #    (e.g., create -> adopt/approve BP A -> disconnect BP A, which clears ownership while leaving the service intact):
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST /v1/services \
    '{"type":"web_service","name":"retained-env","ownerId":"tea-daif693dqjvc73e7as3g","image":{"ownerId":"tea-daif693dqjvc73e7as3g","imagePath":"traefik/whoami"},"serviceDetails":{"plan":"free","runtime":"image"},"envVars":[{"key":"WHOAMI_PORT_NUMBER","value":"10000"},{"key":"KEEPME","value":"1"}]}'
  python3 scripts/qa-mcp.py --key-file <key.json> call create_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","name":"qa-adopt-a","repoUrl":"https://github.com/bex-co/bex","branch":"main","path":"examples/retained-env/dropped.yaml","autoSync":false,"existingResources":"adopt"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call approve_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","blueprintId":"<bpa-id>","syncId":"<bpa-sync-id>"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call disconnect_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","id":"<bpa-id>"}'

  # 2. Reconnect BP C with existingResources: "adopt" (MCP) -> settles as paused with planningOutcome: "no_changes":
  python3 scripts/qa-mcp.py --key-file <key.json> call create_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","name":"qa-adopt-c","repoUrl":"https://github.com/bex-co/bex","branch":"main","path":"examples/retained-env/dropped.yaml","autoSync":false,"existingResources":"adopt"}'

  # 3. Inspect BP C, the service, and its env vars:
  python3 scripts/qa-mcp.py --key-file <key.json> call get_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","blueprintId":"<bpc-id>"}'
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($id:String!){service(id:$id){id name blueprintId}}' '{"id":"<srv-id>"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call list_env_vars \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","serviceId":"<srv-id>"}'

  # 4. Connect a second Blueprint BP D via REST (or plan an existing created Blueprint BP B via MCP) on the SAME file:
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST /v1/blueprints \
    '{"name":"qa-adopt-d","ownerId":"tea-daif693dqjvc73e7as3g","source":{"repo":"https://github.com/bex-co/bex","branch":"main","path":"examples/retained-env/dropped.yaml"},"autoSync":false,"existingResources":"adopt"}'

  # 5. Control — legacy POST /v1/blueprints/<bpc-id>/sync stamps ownership immediately and blocks BP B:
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST '/v1/blueprints/<bpc-id>/sync?ownerId=tea-daif693dqjvc73e7as3g' '{}'
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($id:String!){service(id:$id){id name blueprintId}}' '{"id":"<srv-id>"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call plan_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","blueprintId":"<bpb-id>"}'
  ```

- **Expected / actual:**
  - **Expected:** When a `created` Blueprint with `existingResources: "adopt"` settles via `no_changes` into an approved/active status (`in_sync` or `paused`), it must claim durable ownership of its adopted resources (`blueprint_resource_claims` / `blueprint_env_group_claims`) and stamp `bex.co/blueprint-id` and `bex.co/blueprint-env` just as `approve_blueprint` and `POST /v1/blueprints/{id}/sync` do: `get_blueprint` lists `retained-env` in `resources[]`, `service.blueprintId` equals `<bpc-id>`, `list_env_vars` marks `KEEPME` and `WHOAMI_PORT_NUMBER` as `managedBy: "blueprint"`, and a second Blueprint targeting `retained-env` is refused with `BLUEPRINT_RESOURCE_CONFLICT`.
  - **Actual:**
    - MCP `create_blueprint` (BP C), MCP `plan_blueprint` (BP B), and REST `POST /v1/blueprints` (BP D) all settled to `status: "paused"` with `planningOutcome: "no_changes"`, `sync: null`, and `manifest` populated.
    - `get_blueprint` on BP C and BP B both returned `"resources": []` despite `status: "paused"` and the stored `manifest` declaring `retained-env`.
    - GraphQL `Query.service` returned `"blueprintId": null` and MCP `list_env_vars` omitted `"managedBy": "blueprint"` on both `KEEPME` and `WHOAMI_PORT_NUMBER`.
    - Three concurrent approved Blueprints (`exs-dc8vhavsch0s73918o7g`, `exs-dc8vhjivhsas73d4fdr0`, `exs-dc8vhkvsch0s73918oc0`) simultaneously settled as `paused` on the exact same `retained-env` service with zero `BLUEPRINT_RESOURCE_CONFLICT`.
    - Control: running `POST /v1/blueprints/exs-dc8vhjivhsas73d4fdr0/sync` immediately stamped ownership (`service.blueprintId: "exs-dc8vhjivhsas73d4fdr0"`, `managedBy: "blueprint"` on both env vars), and the very next `plan_blueprint` on BP B failed with `planningOutcome: "failed"` (`service "retained-env" is managed by blueprint exs-dc8vhjivhsas73d4fdr0 ...`).
- **Wire evidence:**
  - `POST /mcp` `create_blueprint` BP C (`rndr-id: 4af925c0-b779-9257`) → `200`: `{"blueprint":{"id":"exs-dc8vhjivhsas73d4fdr0","lastSync":"2026-12-03T23:18:38Z","status":"paused",...},"notices":[],"planningOutcome":"no_changes","sync":null}`
  - `POST /mcp` `get_blueprint` BP C (`rndr-id: 5664d26f-2d84-669f`) → `200`: `"status":"paused"`, `"manifest":"...name: retained-env..."`, `"resources":[]`
  - `POST /graphql` `Query.service` (`rndr-id: 1e3f09cb-436a-d7b6`) → `200`: `{"data":{"service":{"blueprintId":null,"id":"srv-dc8vh9avhsas73d4fdm0","name":"retained-env"}}}`
  - `POST /mcp` `list_env_vars` (`rndr-id: 35e3c24f-962c-9084`) → `200`: `[{"key":"KEEPME","revision":"evr1_AAAAAAAAAEM","value":"1"},{"key":"WHOAMI_PORT_NUMBER","revision":"evr1_AAAAAAAAAEM","value":"10000"}]` (no `managedBy`)
  - `POST /mcp` `plan_blueprint` BP B (`rndr-id: d6052054-1c18-e4d2`) → `200`: `{"notices":[],"planningOutcome":"no_changes","sync":null}`; `get_blueprint` BP B (`rndr-id: 3300c7c5-ac33-ddad`) → `"status":"paused"`, `"resources":[]`
  - `POST /v1/blueprints` BP D (`rndr-id: bc00c907-34c6-0ae7`) → `201`: `{"blueprint":{"id":"exs-dc8vhkvsch0s73918oc0","status":"paused","lastSync":"2026-12-03T23:18:43Z",...},"planningOutcome":"no_changes","notices":[],"sync":null}`
  - Control `POST /v1/blueprints/exs-dc8vhjivhsas73d4fdr0/sync` (`rndr-id: fff6d2f9-1888-1baa`) → `200`; `Query.service` (`rndr-id: bce8df95-5a4f-5692`) → `"blueprintId":"exs-dc8vhjivhsas73d4fdr0"`; `list_env_vars` (`rndr-id: f7a6cbd3-ffc2-937b`) → both vars carry `"managedBy":"blueprint"`; `plan_blueprint` BP B (`rndr-id: 726314e7-e651-4ab7`) → `planningOutcome: "failed"`, notice `"service \"retained-env\" is managed by blueprint exs-dc8vhjivhsas73d4fdr0 (\"qa-20261203-a7f3c9-adopt-c\")..."`.
- **Attribution:** server (`lego/backend/internal/apps`, `lego/backend/internal/store`)
- **Root cause:**
  - [lego/backend/internal/apps/blueprint_onboarding.go:331-347](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L331-L347): when `!planChangesAnything(actions)` on a `created` Blueprint, `planBlueprintSync` checks `BlueprintNameTaken` and calls `plans.SettleNoChangesPlan(ctx, b.ID, b.TenantID, manifest)` without ever running `stampBlueprintOwnership`.
  - [lego/backend/internal/store/blueprint_plans.go:218-238](../../../../lego/backend/internal/store/blueprint_plans.go#L218-L238): `SettleNoChangesPlan` updates only `blueprints.{no_changes_planned_at, status, manifest, last_sync_at, updated_at}`; it writes no `blueprint_resource_claims` or `blueprint_env_group_claims` rows.
  - [lego/backend/internal/apps/blueprint.go:2686-2740](../../../../lego/backend/internal/apps/blueprint.go#L2686-L2740) (`resolveBlueprintResourcesFromIR`) and [lego/backend/internal/apps/blueprint_detach.go:44-88](../../../../lego/backend/internal/apps/blueprint_detach.go#L44-L88) (`blueprintDetachments`) intentionally rely on durable claims / `core.LabelBlueprint` (`w8-routine/m40`), so an adopted resource that settled via `SettleNoChangesPlan` is invisible in `resources[]`, invisible to `blueprintOwnershipConflicts` ([lego/backend/internal/apps/blueprint_ownership.go:111-120](../../../../lego/backend/internal/apps/blueprint_ownership.go#L111-L120)), and invisible to `blueprintDetachments`.
- **Fix:**
  - In `apps.Service.planBlueprintSync` ([lego/backend/internal/apps/blueprint_onboarding.go:331-347](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L331-L347)), when `!planChangesAnything(actions)` transitions a `created` Blueprint out of `created` (preserving `planningOutcome: "no_changes"` for Render parity):
    1. Compile `st` (or reuse the compiled `parsedStack` from `blueprintValidationFor`) and call `s.stampBlueprintOwnership(ctx, b.ID, b.ExecutionGeneration, "", st, snap)` to take the durable `blueprint_resource_claims` and `blueprint_env_group_claims` and patch `core.LabelBlueprint` (on App/Database/KeyValue/BuildSource CRs) and `core.AnnotationBlueprintEnv` (on App CRs).
    2. Handle concurrent adoption races cleanly: if `stampBlueprintOwnership` returns a `BLUEPRINT_RESOURCE_CONFLICT` (another Blueprint claimed a resource between validation and settle), do **not** transition the Blueprint out of `created` — record a failed plan (or return the conflict so `CreatePlannedBlueprint` runs `UndoPlannedBlueprintCreate`); if `SettleNoChangesPlan` subsequently fails, roll back any claims/labels stamped for `b.ID` via `clearBlueprintOwnership`.
  - Verify whether `PlanBlueprint` (`plan_blueprint`, annotated `NonDestructiveAnnotations(false, true)`) should share the exact same transition behavior when settling a `created` Blueprint (or whether settling a `created` Blueprint with an existing waiting plan per `w32/073` needs a guard).
  - Surface impact: fixes MCP (`create_blueprint`, `plan_blueprint`, `update_blueprint`), REST (`POST /v1/blueprints`, `POST /v1/blueprints/{id}/syncs`), and GraphQL (`createPlannedBlueprint`, `planBlueprintSync`) through the single shared `planBlueprintSync` helper.
- **Blast radius:** `lego/backend/internal/apps/blueprint_onboarding.go` (and `blueprintValidationFor` if returning the compiled `parsedStack`/`workspaceSnapshot` to avoid double-reading the cluster). Check `lego/backend/internal/apps/blueprint_onboarding_test.go` and `blueprint_ownership_test.go` where fake stores implement `blueprintPlanStore` without `ClaimBlueprintResource`.
- **Regression checks:**
  - Real-Postgres / fake-client tests in `lego/backend/internal/apps/blueprint_onboarding_test.go` and `lego/backend/internal/apps/blueprint_ownership_test.go`:
    1. Existing unmanaged service (and database / key-value / env group) matching `render.yaml` → `CreatePlannedBlueprint` (`existingResources: "adopt"`) returns `planningOutcome: "no_changes"`, `status: "paused"`/`"in_sync"`, `GetBlueprintByID` lists the resource in `resources[]`, CR carries `bex.co/blueprint-id` and `bex.co/blueprint-env`, `blueprint_resource_claims` holds the row, and a second `CreatePlannedBlueprint` (`existingResources: "adopt"`) on the same file fails planning with `BLUEPRINT_RESOURCE_CONFLICT`.
    2. Removing the resource from `render.yaml` after a `no_changes` adopt plans a `detach` action (not `no_changes`).
    3. Concurrent `no_changes` adopts of the same unmanaged resource allow at most one Blueprint to claim and settle.
  - `cd lego/backend && go test ./internal/apps/... ./internal/store/... ./internal/api -run 'TestBlueprint|TestOnboarding'` and `cd lego/operator && make lint`.
- **Unverified:** GraphQL `Mutation.createPlannedBlueprint` / `Mutation.planBlueprintSync` invoke the exact same `Service.CreatePlannedBlueprint` / `Service.PlanBlueprint` → `planBlueprintSync` path (verified by code inspection at `blueprint_onboarding.go:841-878`); MCP `create_blueprint`, MCP `plan_blueprint`, and REST `POST /v1/blueprints` were reproduced live with a `POST /v1/blueprints/{id}/sync` control.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `SettleNoChangesPlan`, `stampBlueprintOwnership`, and `blueprint_resource_claims`. `w34-routine/548` covers an **already-managed** Blueprint dropping env vars and planning `no_changes` (leaving stale `bex.co/blueprint-env`); `w32/done/069`, `071`, `073` covered `paused` status, `no_changes_planned_at`, and preserving waiting plans. Zero items cover `SettleNoChangesPlan` transitioning a `created` Blueprint to `in_sync`/`paused` on `no_changes` without claiming resource ownership or stamping `bex.co/blueprint-id` / `bex.co/blueprint-env`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff in the affected files between deployed pin `818bc30a9576` and `origin/main` `85eaa44789`).
- **Estimate:** ~45m
