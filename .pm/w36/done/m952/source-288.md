# 288 — MCP `update_blueprint` returns stale pre-plan `blueprint` (`status: "created"`, `lastSync` omitted) when a `branch` or `path` change settles a `no_changes` plan

Why: `apps.Service.updateBlueprintTool` (`lego/backend/internal/apps/blueprint_onboarding.go:1049-1064`) assigns `out.Blueprint = toRenderBlueprint(updated)` at `:1054` *before* calling `s.PlanBlueprint(ctx, in.BlueprintID, owner)` at `:1056`. When `PlanBlueprint` → `planBlueprintSync` (`:331-346`) finds `!planChangesAnything(actions)` on a `created` Blueprint, `plans.SettleNoChangesPlan` (`lego/backend/internal/store/blueprint_plans.go:218-238`) transitions the persisted row from `created` to `in_sync` (or `paused` when `autoSync` is `false`), writes `manifest`, and stamps `last_sync_at` and `updated_at`, updating only `PlanBlueprint`'s local `b` copy while returning `Blueprint: nil` — so MCP `update_blueprint` answers callers with a stale `"status": "created"` Blueprint (and no `lastSync`) even though `get_blueprint` and REST `GET /v1/blueprints/{id}` immediately report `"status": "paused"` / `"in_sync"`.

### MCP `update_blueprint` returns `"planningOutcome": "no_changes"` alongside stale `"blueprint.status": "created"` (no `lastSync`) while `get_blueprint` immediately returns `"status": "paused"`

- **Severity:** major
- **Versions:** deployed pin `48571bdd9c` (`2b53f15d5bfa`, active on production during run; only unrelated commit `58fab17393` touched `blueprint_onboarding.go`/`blueprint_plans.go` through `origin/main` `1be1414916`, leaving `:1049-1064` and `SettleNoChangesPlan` unchanged); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoint `/mcp` (`https://api.bex.co/mcp`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (revoked after run), disposable fixtures (`exs-dc66u1qjpkps739diuk0`, `exs-dc66u2gleehs73a0k1og`, `srv-dc66u20leehs73a0k1ng` — all disconnected/deleted and confirmed `404`).
- **Repro:**
  ```sh
  # 1. Seed a disposable free service matching examples/retained-env/render.yaml via an adopted Blueprint, then disconnect the Blueprint so the service remains in workspace:
  python3 scripts/qa-mcp.py --key-file <key.json> call create_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","name":"qa-bp1","repoUrl":"https://github.com/bex-co/bex","branch":"main","path":"examples/retained-env/render.yaml","autoSync":false,"existingResources":"adopt"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call approve_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","blueprintId":"<bp1-id>"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call disconnect_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","id":"<bp1-id>"}'

  # 2. Create a second Blueprint in status "created" pointing at a different path (autoSync: false, existingResources: "adopt"):
  python3 scripts/qa-mcp.py --key-file <key.json> call create_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","name":"qa-bp2","repoUrl":"https://github.com/bex-co/bex","branch":"main","path":"examples/static-site/render.yaml","autoSync":false,"existingResources":"adopt"}'

  # 3. Point bp2 at examples/retained-env/render.yaml (matches existing service -> planningOutcome: "no_changes"):
  python3 scripts/qa-mcp.py --key-file <key.json> call update_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","blueprintId":"<bp2-id>","path":"examples/retained-env/render.yaml"}'

  # 4. Immediately read the same Blueprint back via get_blueprint:
  python3 scripts/qa-mcp.py --key-file <key.json> call get_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","blueprintId":"<bp2-id>"}'
  ```
- **Expected / actual:**
  - **Expected:** Matching `CreatePlannedBlueprint` (`lego/backend/internal/apps/blueprint_onboarding.go:245-258`) and `render-oss/render-mcp-server`'s `UpdateBlueprintResponse`, when `update_blueprint` triggers planning on a `branch` or `path` change and `SettleNoChangesPlan` settles the Blueprint out of `created`, the returned `blueprint` object must reflect the post-plan persisted Blueprint (`status: "paused"` when `autoSync: false` or `status: "in_sync"` when `autoSync: true`, plus the settled `lastSync` timestamp).
  - **Actual:** `update_blueprint` returned `"planningOutcome": "no_changes"` and `"sync": null` with stale `"blueprint": {..., "status": "created"}` (and `lastSync` omitted), contradicting the database state that `get_blueprint` immediately returned (`"status": "paused"`, `"manifest"` populated, `"updatedAt": "2026-11-29T18:29:31.507308Z"`). An agent checking `blueprint.status` after `update_blueprint` sees a Blueprint that still looks unapproved (`created`).
- **Wire evidence:**
  - `POST https://api.bex.co/mcp` (`update_blueprint` on `exs-dc66u2gleehs73a0k1og`, `path: "examples/retained-env/render.yaml"`, `rndr-id: d2bd8a12-7b7e-7779`) → `200`: `{"blueprint":{"autoSync":false,"branch":"main","id":"exs-dc66u2gleehs73a0k1og","name":"qa-20261129-126c70-bp2b","ownerId":"tea-daif693dqjvc73e7as3g","path":"examples/retained-env/render.yaml","repo":"https://github.com/bex-co/bex","status":"created"},"error":null,"notices":[],"planningOutcome":"no_changes","sync":null}`.
  - Immediate follow-up `POST https://api.bex.co/mcp` (`get_blueprint` on `exs-dc66u2gleehs73a0k1og`) → `200`: `{"autoSync":false,"branch":"main","id":"exs-dc66u2gleehs73a0k1og",...,"manifest":"# render.yaml — ...","status":"paused","updatedAt":"2026-11-29T18:29:31.507308Z"}`.
  - Control: `CreatePlannedBlueprint` (`blueprint_onboarding.go:245-258`) builds `toRenderBlueprint(toBlueprintView(b))` *after* `planBlueprintSync` mutates `&b`, so `create_blueprint` returns the settled status (`in_sync` / `paused`) and `lastSync` on `no_changes`.
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - `lego/backend/internal/apps/blueprint_onboarding.go:1049-1064` (`updateBlueprintTool`): populates `out.Blueprint = toRenderBlueprint(updated)` at `:1054` from `s.UpdateBlueprint`'s pre-plan view, then calls `s.PlanBlueprint(ctx, in.BlueprintID, owner)` at `:1056` and only copies `plan.PlanningOutcome`, `plan.Sync`, and `plan.Notices` at `:1062`.
  - `lego/backend/internal/apps/blueprint_onboarding.go:296,341-346` (`PlanBlueprint` → `planBlueprintSync`): `plans.SettleNoChangesPlan` transitions `status` from `'created'` to `'in_sync'`/`'paused'` and stamps `last_sync_at = now()`, storing the refreshed row into `PlanBlueprint`'s local `b`, but `planBlueprintSync` returns `BlueprintPlanResult{PlanningOutcome: PlanningNoChanges, Notices: ...}` with `Blueprint == nil`, so `updateBlueprintTool` never observes the post-plan row.
- **Fix:**
  - In `updateBlueprintTool` (`lego/backend/internal/apps/blueprint_onboarding.go:1055-1064`), refresh `out.Blueprint` after `s.PlanBlueprint` settles a `no_changes` plan (or whenever `PlanBlueprint` returns a refreshed `Blueprint`, e.g., by having an internal helper / `planBlueprint` return the mutated `store.Blueprint` or re-reading `s.Blueprints.GetBlueprint` after `plan.PlanningOutcome == PlanningNoChanges` while keeping REST `POST /v1/blueprints/{id}/syncs` `Blueprint: nil` so Render's `CreateBlueprintSyncResponse` wire shape stays unchanged).
  - Note: REST `PATCH /v1/blueprints/{id}` and GraphQL `updateBlueprint` do not plan a sync on update, so only MCP `update_blueprint` is affected.
- **Blast radius:** `lego/backend/internal/apps/blueprint_onboarding.go` and `lego/backend/internal/apps/blueprint_render_mcp_test.go`. Preserves `rendertest.AssertRenderMCPResult` (`UpdateBlueprintResponse` and `CreateBlueprintSyncResponse` contracts unchanged).
- **Regression checks:**
  - Add a unit test in `lego/backend/internal/apps/blueprint_render_mcp_test.go` exercising `update_blueprint` changing `path` (and `branch`) on a `created` Blueprint whose new target produces `planningOutcome: "no_changes"`, for both `autoSync: true` (`status: "in_sync"`) and `autoSync: false` (`status: "paused"`), asserting `out.Blueprint.Status` matches the settled DB row, `out.Blueprint.LastSync` is non-empty when stamped, and `rendertest.AssertRenderMCPResult` passes.
  - `cd lego/backend && go test ./internal/apps/... -run 'TestBlueprint|TestUpdateBlueprint'` passes.
  - Post-deploy live check: replay the repro above on `bex-canary` and confirm `update_blueprint` returns `"status": "paused"` matching immediate `get_blueprint`.
- **Unverified:** The `autoSync: true` (`status: "created"` → `"in_sync"`) branch was verified by code inspection (`lego/backend/internal/store/blueprint_plans.go:229`: `CASE WHEN auto_sync THEN 'in_sync' ELSE 'paused' END`) alongside live reproduction of the `autoSync: false` (`"created"` → `"paused"`) branch; `branch`-change triggering `no_changes` shares the exact `if branchChanged || pathChanged` block at `:1055`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `updateBlueprintTool`, `update_blueprint`, and `SettleNoChangesPlan` — `w34-routine/049` covers trimmed `name` no-op comparison, `w34-routine/120` and `w34-routine/187` cover audit/pre-authz ordering, and `w2/done/m256/done/t014` added `SettleNoChangesPlan` for `create_blueprint`; zero items cover `update_blueprint` returning stale pre-plan `blueprint.status`/`lastSync`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (`blueprint_onboarding.go:1049-1064` and `SettleNoChangesPlan` are unchanged between deployed pin `2b53f15d5bfa` and `origin/main` `1be1414916`).
- **Estimate:** ~25m
