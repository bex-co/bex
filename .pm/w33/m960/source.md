# 548 — Blueprint plan (`update_blueprint` / `plan_blueprint` / `POST /v1/blueprints/{id}/syncs`) returns `no_changes` when `render.yaml` drops env vars, leaving them permanently locked as `managedBy: blueprint`

Why: `PlanBlueprintResource` (`lego/backend/internal/apps/blueprint_state_plan.go:385-428`) checks only whether `ApplyBlueprintServiceSpec` mutates `App.Spec` (where `mergeBlueprintEnv` deliberately keeps undeclared literals for Render parity) and never checks whether the manifest's declared env-var set (`core.AnnotationBlueprintEnv`, `bex.co/blueprint-env`) shrank — so dropping env vars from `render.yaml` through the Render-parity plan→approve workflow returns `planningOutcome: "no_changes"`, leaves `blueprints.manifest` stale, and leaves every dropped variable permanently locked (`409 ENV_VAR_MANIFEST_MANAGED`).

### Dropping env vars from `render.yaml` plans as `no_changes`, so `bex.co/blueprint-env` never shrinks and dropped variables stay locked (`409 ENV_VAR_MANIFEST_MANAGED`)

- **Severity:** major
- **Versions:** deployed pin `4b533337ab` (`7b046987bcd8`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-25, endpoint `/mcp` (`https://api.bex.co/mcp`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (revoked); disposable Blueprint `exs-dc3aq49a7e1c7381dpg0` (`qa-20261125-r7k9m2-bp`) and service `srv-dc3aqepa7e1c7381dpl0` (`retained-env-ik68`, free `traefik/whoami`) created from `examples/retained-env/render.yaml` and deleted (`204`, confirmed `404`) after reproduction
- **Repro:**
  ```sh
  # 1. Create and approve a Blueprint from the repo's own retained-env fixture (5 manifest-managed vars):
  python3 scripts/qa-mcp.py --key-file <key.json> call create_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","name":"qa-bp","repoUrl":"https://github.com/bex-co/bex","branch":"main","path":"examples/retained-env/render.yaml","autoSync":false}'
  python3 scripts/qa-mcp.py --key-file <key.json> call approve_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","blueprintId":"<exs-id>","syncId":"<exe-id>"}'

  # 2. Point the Blueprint at examples/retained-env/dropped.yaml (drops CLICKME, EXTRA, MESSAGE):
  python3 scripts/qa-mcp.py --key-file <key.json> call update_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","blueprintId":"<exs-id>","path":"examples/retained-env/dropped.yaml"}'
  # Also reproduces on REST plan:
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST '/v1/blueprints/<exs-id>/syncs' '{}'

  # 3. Inspect Blueprint manifest, env vars, and try deleting dropped CLICKME:
  python3 scripts/qa-mcp.py --key-file <key.json> call get_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","blueprintId":"<exs-id>"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call list_env_vars \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","serviceId":"<srv-id>"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call delete_env_var \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","serviceId":"<srv-id>","key":"CLICKME"}'

  # 4. Control — legacy direct sync releases CLICKME/EXTRA/MESSAGE immediately:
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST '/v1/blueprints/<exs-id>/sync' '{}'
  python3 scripts/qa-mcp.py --key-file <key.json> call list_env_vars \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","serviceId":"<srv-id>"}'
  ```
- **Expected / actual:**
  - **Expected:** Per Render's Blueprint spec ("Render preserves existing environment variables, even if you omit them from the Blueprint file"), `examples/retained-env/render.yaml` / `dropped.yaml`, and `w21/m421` (`w21/103`), switching the Blueprint to `dropped.yaml` and syncing through the Render-parity plan→approve workflow (`update_blueprint` / `plan_blueprint` / `approve_blueprint`, REST `POST /v1/blueprints/{id}/syncs` → `/approve`, GraphQL `planBlueprintSync` → `approveBlueprintSync`) must update the Blueprint's stored `manifest` and release `CLICKME`, `EXTRA`, and `MESSAGE` from `managedBy: "blueprint"` so they retain their values and can be edited or deleted as ordinary variables (while `KEEPME` and `WHOAMI_PORT_NUMBER` stay `managedBy: "blueprint"`).
  - **Actual:**
    - MCP `update_blueprint` (`path: "examples/retained-env/dropped.yaml"`) returns `planningOutcome: "no_changes"`, `sync: null` — leaving nothing to approve with `approve_blueprint`.
    - REST `POST /v1/blueprints/exs-dc3aq49a7e1c7381dpg0/syncs` also returns `200` `{"planningOutcome":"no_changes","notices":[],"sync":null}`.
    - `get_blueprint` still returns the old `render.yaml` text in `manifest` even though `path` is `examples/retained-env/dropped.yaml`.
    - `list_env_vars` still marks `CLICKME`, `EXTRA`, and `MESSAGE` as `"managedBy": "blueprint"`, and `delete_env_var` on `CLICKME` fails with `ENV_VAR_MANIFEST_MANAGED: CLICKME is declared in this service's render.yaml manifest, which owns its value — edit the manifest and sync the blueprint, or declare the variable with sync: false so the dashboard owns it instead`.
    - Calling the legacy direct sync control `POST /v1/blueprints/exs-dc3aq49a7e1c7381dpg0/sync` immediately updated `manifest` to `dropped.yaml` and cleared `managedBy` on `CLICKME`, `EXTRA`, and `MESSAGE` (while keeping `KEEPME` and `WHOAMI_PORT_NUMBER` as `managedBy: "blueprint"`).
- **Wire evidence:**
  - `POST https://api.bex.co/mcp` (`update_blueprint`, `path: "examples/retained-env/dropped.yaml"`) → `200` (`rndr-id: 55d7b1c1-918f-fdf8`): `{"blueprint":{...,"path":"examples/retained-env/dropped.yaml","status":"paused"},"error":null,"notices":[],"planningOutcome":"no_changes","sync":null}`
  - `POST https://api.bex.co/v1/blueprints/exs-dc3aq49a7e1c7381dpg0/syncs` → `200` (`rndr-id: 9e0b9e29-e6ab-c5bd`): `{"planningOutcome":"no_changes","notices":[],"sync":null}`
  - `POST https://api.bex.co/mcp` (`get_blueprint`) → `200` (`rndr-id: 155d49cb-c74e-e2d3`): `"path":"examples/retained-env/dropped.yaml"` alongside `"manifest":"# render.yaml — the first of two manifests ... CLICKME ..."`
  - `POST https://api.bex.co/mcp` (`delete_env_var`, `key: "CLICKME"`) → `200`, `isError: true` (`rndr-id: 48e7e165-8b1d-c3d3`): `ENV_VAR_MANIFEST_MANAGED: CLICKME is declared in this service's render.yaml manifest, which owns its value ...`
  - Control `POST https://api.bex.co/v1/blueprints/exs-dc3aq49a7e1c7381dpg0/sync` → `200` (`rndr-id: 7885b6c0-536e-3241`), followed by `list_env_vars` (`rndr-id: dcb7a463-5f4a-210d`): `CLICKME`, `EXTRA`, `MESSAGE` returned with no `managedBy` field while `KEEPME` and `WHOAMI_PORT_NUMBER` keep `"managedBy":"blueprint"`.
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - `lego/backend/internal/apps/blueprint_state_plan.go:385-428` (`PlanBlueprintResource`, `BlueprintResourceService` case): computes `changed` from `ApplyBlueprintServiceSpec(&probe, want, svc.fields)`, which calls `mergeBlueprintEnv(dst.Env, want.Env)` (`lego/backend/internal/apps/blueprint_plan.go:339,525-560`). Because `mergeBlueprintEnv` intentionally preserves existing `spec.Env` literals omitted from `want.Env`, dropping variables from `render.yaml` leaves `probe` equal to `served` (`changed == false`).
  - `PlanBlueprintResource` never checks whether the live App's `core.AnnotationBlueprintEnv` (`bex.co/blueprint-env`, stamped by `stampBlueprintEnv` at `lego/backend/internal/apps/blueprint_ownership.go:324-335`) differs from `strings.Join(svc.ownedEnvNames(), ",")` (or is absent on a pre-`w21/m421` App carrying literals).
  - Therefore `action.Operation` remains `noop`, `planChangesAnything(actions)` (`lego/backend/internal/apps/blueprint_onboarding.go:331,406-410`) returns `false`, and `planBlueprintSync` calls `plans.SettleNoChangesPlan` (`lego/backend/internal/store/blueprint_plans.go:210-230`), which updates `manifest` only when `status = 'created'` and never patches `bex.co/blueprint-env`.
- **Fix:**
  - In `PlanBlueprintResource` (`lego/backend/internal/apps/blueprint_state_plan.go:385-428`), detect when `stampBlueprintEnv` would change `core.AnnotationBlueprintEnv` on `current` — i.e., when `have, ok := current.GetAnnotations()[core.AnnotationBlueprintEnv]; !ok || have != strings.Join(svc.ownedEnvNames(), ",")` (check whether an App with no `spec.Env` literals and no `ownedEnvNames()` should avoid spurious updates when `!ok` and `len(current.Spec.Env) == 0`). When ownership changes (e.g. manifest dropped one or more declared env vars), record `action.Operation = BlueprintPlanUpdate` with `addChangedFields(&action, "envVars")` so `planBlueprintSync` emits `planningOutcome: "planned"` and `ApproveBlueprint` runs `stampBlueprintOwnership` → `stampBlueprintEnv` and updates `blueprints.manifest` — without rolling pods unnecessarily (note `rolls` at `:414` stays `false` when `probe == current.Spec`).
  - Verify whether `SettleNoChangesPlan` should also handle comment-only manifest edits or if planning an `envVars` ownership update suffices for dropped vars across MCP (`update_blueprint` / `plan_blueprint` / `approve_blueprint`), REST (`POST /v1/blueprints/{id}/syncs` / `/approve`), GraphQL (`planBlueprintSync` / `approveBlueprintSync`), and the dashboard Blueprint UI.
- **Blast radius:** `lego/backend/internal/apps/blueprint_state_plan.go` (shared by `ValidateBlueprint`, `preview_blueprint`, `PlanBlueprint`, `CreatePlannedBlueprint`, `update_blueprint`, REST `/syncs`, GraphQL `planBlueprintSync`, and dashboard Blueprint preview/plan). Verify `preview_blueprint` / `ValidateBlueprint` on existing services that have never been stamped with `bex.co/blueprint-env` (e.g., adopted non-Blueprint services with empty `spec.Env`) so an identical re-plan does not regress into a spurious `update` (`TestBlueprintPlan*` / `blueprint_plan_property_test.go`).
- **Regression checks:**
  - End-to-end test in `lego/backend/internal/apps/blueprint_render_mcp_test.go` (and/or `blueprint_onboarding_test.go`): `create_blueprint` + `approve_blueprint` on `examples/retained-env/render.yaml` → `update_blueprint` (and `plan_blueprint` / REST `POST /v1/blueprints/{id}/syncs`) pointing to `examples/retained-env/dropped.yaml` → returns `planningOutcome: "planned"` with `envVars` changed → `approve_blueprint` updates `manifest`, clears `managedBy` on `CLICKME`/`EXTRA`/`MESSAGE` (keeping values and allowing `DeleteEnvVar`/`SetEnvVar`), keeps `KEEPME`/`WHOAMI_PORT_NUMBER` as `managedBy: "blueprint"`, and opens no spurious rollout deploy; a subsequent `plan_blueprint` returns `no_changes`.
  - `cd lego/backend && go test ./internal/apps ./internal/secrets ./internal/api -run 'TestBlueprint|TestRetained'` passes.
  - Post-deploy live check: replay the `qa-mcp.py` commands above on a disposable Blueprint and confirm `update_blueprint` → `approve_blueprint` frees `CLICKME` for `delete_env_var`.
- **Unverified:** Auto-sync (`BlueprintAutoSyncWorker` → `runSync`) and legacy `POST /v1/blueprints/{id}/sync` both bypass `planBlueprintSync` and call `stampBlueprintOwnership` directly (`POST /sync` confirmed working as control above); GraphQL `planBlueprintSync` shares `Service.PlanBlueprint` so it is affected identically but was not separately invoked live.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open and done) and `docs/` for `SettleNoChangesPlan`, `dropped.yaml`, `AnnotationBlueprintEnv`, and `bex.co/blueprint-env`. `w21/done/m421` (`w21/103`) added `bex.co/blueprint-env` and tested direct sync / unit fixtures; `w8-routine/done/381.md` fixed `DisconnectBlueprint` (`clearBlueprintOwnership`). Neither covered `PlanBlueprint` / `update_blueprint` returning `no_changes` on dropped env vars. Not in `.pm/DO_NOT_DO.md`. Not deploy lag (`lego/backend/internal/apps/` has zero diff between deployed pin `7b046987bcd8` and `HEAD` `51258162df`).
- **Estimate:** ~45m
- **w4/m741 changes the fix (2026-12-02):** no env-var write answers `409 ENV_VAR_MANIFEST_MANAGED` any longer, declared or not: a write moves the variable off `spec.Env` into the store, and the next sync writes a declared variable's file value back. So a dropped variable is no longer locked. What this note still describes is the stale record: `no_changes` leaves `bex.co/blueprint-env` naming the dropped variables, so they keep listing `managedBy: "blueprint"` (and the dashboard's note that the next sync sets them back, which it will not do), and `blueprints.manifest` stays stale. The fix above (plan the record's change as an `envVars` update) still applies; its regression check should assert the `managedBy` flag and the stored manifest, not a freed `delete_env_var`.
