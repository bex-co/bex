# 445 — `PlanBlueprintIR` short-circuits on the first resource error from `PlanBlueprintResource`, silently dropping all subsequent per-resource validation errors across MCP, REST, and GraphQL

Why: `PlanBlueprintIR` ([lego/backend/internal/apps/blueprint_ir.go:353-391](../../../../lego/backend/internal/apps/blueprint_ir.go#L353-L391)) immediately returns on the first error returned by `actionResolver.PlanBlueprintResource(...)` (`:359-362`), instead of accumulating `blueprintResourceErrors` across every resource in `ir.Resources`. Because `blueprintValidationWithSuffix` ([lego/backend/internal/apps/blueprint.go:951-957](../../../../lego/backend/internal/apps/blueprint.go#L951-L957)) expands `errors.As(planErr, &refused)` into the response's `errors` list, any Blueprint with two or more current-state plan refusals (e.g., a second Free Postgres `FREE_INSTANCE_LIMIT` alongside a Free Key Value `KEY_VALUE_FREE_IN_MEMORY`, a paused plan, a service plan gate, or a second Free Key Value) returns only the first resource's error and silently hides every remaining error across MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, and GraphQL `Query.validateBlueprint`, violating ADR049's multi-error validation contract ([lego/backend/internal/apps/deploy.go:2415-2423](../../../../lego/backend/internal/apps/deploy.go#L2415-L2423)).

### `PlanBlueprintIR` drops all per-resource plan errors after the first across MCP, REST, and GraphQL

- **Severity:** major
- **Versions:** deployed pin `818bc30a9576` (`d5e9a3e0f38caac74023c9f68bfd103227c15797` active on production during run; zero diff in `lego/backend/internal/apps/{blueprint_ir,blueprint_state_plan,blueprint}.go` vs `origin/main` `37a81eadde`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@e67b4a073655e91c6635d77e47c46dff7dfd0bec`
- **Context:** 2026-12-03, endpoints `/mcp` (`https://api.bex.co/mcp`), REST `/v1/blueprints/validate`, and GraphQL `/graphql` (`Query.validateBlueprint`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), against disposable Free Postgres `qa-20261203-ad4e2d1b-pg` (`dpg-dc8tpivsch0s73918fs0`) and disposable Free in-memory Key Value `qa-20261203-ad4e2d1b-kv` (`red-dc8tshvsch0s73918g6g`); all 10 disposable run fixtures deleted and verified `404` after the run; both run-minted API keys (`b31e53a1-…`, `d6af9bf6-…`) revoked and Kratos session logged out. Zero baseline resources touched.
- **Repro:**
  ```sh
  # Prerequisites in workspace tea-daif693dqjvc73e7as3g:
  # - one existing Free Postgres (qa-20261203-ad4e2d1b-pg)
  # - one existing Free in-memory Key Value (qa-20261203-ad4e2d1b-kv)
  cat <<'YAML' > /tmp/two-plan-errors.yaml
  databases:
    - name: qa-20261203-ad4e2d1b-fresh-pg
      plan: free
  services:
    - type: keyvalue
      name: qa-20261203-ad4e2d1b-kv
      plan: free
      persistenceMode: snapshot
      ipAllowList: []
  YAML

  # 1. MCP validate_bex_yml -> returns ONLY databases[0].plan (FREE_INSTANCE_LIMIT),
  #    silently dropping services[0].persistenceMode (KEY_VALUE_FREE_IN_MEMORY):
  python3 scripts/qa-mcp.py --key-file <key.json> call validate_bex_yml \
    "$(jq -Rs --arg w tea-daif693dqjvc73e7as3g '{workspaceId:$w, bexYaml:.}' /tmp/two-plan-errors.yaml)"

  # 2. REST POST /v1/blueprints/validate -> identical 1-error truncation:
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST /v1/blueprints/validate \
    "$(jq -Rs --arg w tea-daif693dqjvc73e7as3g '{ownerId:$w, bexYaml:.}' /tmp/two-plan-errors.yaml)"

  # 3. GraphQL Query.validateBlueprint -> identical 1-error truncation:
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($y: String!) { validateBlueprint(bexYaml: $y) { valid errors errorDetails { code path line column error } } }' \
    "$(jq -Rs '{y:.}' /tmp/two-plan-errors.yaml)"

  # 4. Working control: remove the databases: block and re-run validate_bex_yml ->
  #    services[0].persistenceMode (KEY_VALUE_FREE_IN_MEMORY) immediately appears.
  ```
- **Expected / actual:**
  - **Expected:** `validate_bex_yml`, `POST /v1/blueprints/validate`, and `Query.validateBlueprint` return **both** independent per-resource plan errors in `errors` / `errorDetails`: `databases[0].plan` (`FREE_INSTANCE_LIMIT`) and `services[0].persistenceMode` (`KEY_VALUE_FREE_IN_MEMORY`), matching how earlier validation stages (`parseCompiledStack`, `validateBlueprintServices`, `validateBlueprintBuildSources`, `previewStackCreates`) aggregate every independent per-resource refusal (`ADR049`, `blueprint_validate_aggregate_test.go`).
  - **Actual:** All three surfaces returned only 1 error (`databases[0].plan`, `FREE_INSTANCE_LIMIT`) and silently dropped `services[0].persistenceMode` (`KEY_VALUE_FREE_IN_MEMORY`). The same truncation also occurred when pairing a second Free Postgres with a second Free Key Value (`qa-20261203-ad4e2d1b-fresh-kv`, `plan: free`): only `databases[0].plan` was reported until `databases:` was removed, at which point `services[0].plan` (`FREE_INSTANCE_LIMIT`) appeared.
- **Wire evidence:**
  - Repro (both errors together):
    - `POST /mcp` `validate_bex_yml` (`rndr-id: e4625263-edb3-3f32`) → `200`, `valid: false`, `errors` length `1`: `[{"code":"FREE_INSTANCE_LIMIT","path":"databases[0].plan","line":3,"column":11,...}]` (missing `services[0].persistenceMode`).
    - `POST /v1/blueprints/validate` (`rndr-id: bc456386-7f57-a754`) → `200`, `valid: false`, `errors` length `1`: `[{"code":"FREE_INSTANCE_LIMIT","path":"databases[0].plan","line":3,"column":11,...}]`.
    - `POST /graphql` `Query.validateBlueprint` (`rndr-id: c5b6e46d-dc6f-f25d`) → `200`, `valid: false`, `errorDetails` length `1`: `[{"code":"FREE_INSTANCE_LIMIT","path":"databases[0].plan","line":3,"column":11,...}]`.
  - Working control (same `services[0]` entry alone, `databases:` removed):
    - `POST /mcp` `validate_bex_yml` (`rndr-id: d3da2d9d-ae7e-fb6b`) → `200`, `valid: false`, `errors` length `1`: `[{"code":"KEY_VALUE_FREE_IN_MEMORY","path":"services[0].persistenceMode","line":5,"column":22,...}]`.
  - Second independent pair (2nd Free Postgres + 2nd Free Key Value):
    - Together: `POST /mcp` `validate_bex_yml` (`rndr-id: 206c127e-4433-fb77`) → `200`, `errors` length `1` (`databases[0].plan` only).
    - Key Value alone: `POST /mcp` `validate_bex_yml` (`rndr-id: 88497a51-feaa-0dbf`) → `200`, `errors` length `1` (`services[0].plan` `FREE_INSTANCE_LIMIT`).
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - In `PlanBlueprintIR` ([lego/backend/internal/apps/blueprint_ir.go:353-391](../../../../lego/backend/internal/apps/blueprint_ir.go#L353-L391)), the loop over `resources` calls `actionResolver.PlanBlueprintResource(ctx, resource, current, exists)` (`:359`) and immediately returns on any non-nil `err` (`:360-362`: `return BlueprintPlan{}, fmt.Errorf("plan %s %q: %w", resource.Kind, resource.Name, err)`).
  - Every per-resource plan refusal in `PlanBlueprintResource` ([lego/backend/internal/apps/blueprint_state_plan.go:321-600](../../../../lego/backend/internal/apps/blueprint_state_plan.go#L321-L600)) is already returned as a `blueprintResourceErrors` slice specifically designed to accumulate independent per-resource refusals (`deploy.go:2415-2423`: `Error()`/`Unwrap()` expose the first entry for single-error apply callers, while `ValidateBlueprint` expands the whole slice via `errors.As(planErr, &refused)` at [lego/backend/internal/apps/blueprint.go:955-957](../../../../lego/backend/internal/apps/blueprint.go#L955-L957)).
  - Because `PlanBlueprintIR` aborts on the first `blueprintResourceErrors` instead of appending it and continuing the loop, every later resource in `resources` (ordered by `blueprintResourceRank`: env groups → build sources → databases → key values → services) is never planned or checked once an earlier resource refuses.
  - Note also: in `blueprintValidationWithSuffix` ([lego/backend/internal/apps/blueprint.go:952-957](../../../../lego/backend/internal/apps/blueprint.go#L952-L957)), check `errors.As(planErr, &refused)` before `!errors.Is(planErr, core.ErrBadRequest)` (matching `:985-990`) so a `blueprintResourceErrors` whose first entry carries a `core.ErrConflict` sentinel (e.g. a Postgres admission conflict or host conflict) is still surfaced as located validation errors rather than leaking out as a raw HTTP 409 error!
- **Fix:**
  - In `PlanBlueprintIR` ([lego/backend/internal/apps/blueprint_ir.go:352-391](../../../../lego/backend/internal/apps/blueprint_ir.go#L352-L391)), maintain `var refused blueprintResourceErrors`: when `PlanBlueprintResource` returns an error matching `var more blueprintResourceErrors; errors.As(err, &more)`, append `refused = append(refused, more...)` and `continue` to the remaining resources; return non-`blueprintResourceErrors` (fatal store/cluster errors) immediately as today. After the loop, if `len(refused) > 0`, return `BlueprintPlan{}, refused`.
  - Because `blueprintResourceErrors.Error()` and `Unwrap()` return `e[0]` ([lego/backend/internal/apps/deploy.go:2422-2423](../../../../lego/backend/internal/apps/deploy.go#L2422-L2423)), single-error callers (`DeployStack`, `CreateBlueprint`, `SyncBlueprint`) retain identical first-error reporting while `ValidateBlueprint` expands every collected refusal.
  - In `blueprintValidationWithSuffix` ([lego/backend/internal/apps/blueprint.go:951-959](../../../../lego/backend/internal/apps/blueprint.go#L951-L959)), check `if errors.As(planErr, &refused)` before `if !errors.Is(planErr, core.ErrBadRequest)` (matching `:985-989`), so `409`-class per-resource refusals from `PlanBlueprintResource` (such as `blueprintDatabaseAdmissionConflict`) always locate cleanly into `BlueprintValidation.Errors` even when they appear first in `refused`.
  - Surface impact: fixing `PlanBlueprintIR` in `apps` fixes MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, and GraphQL `Query.validateBlueprint` from one shared layer.
- **Blast radius:** `lego/backend/internal/apps/blueprint_ir.go`, `lego/backend/internal/apps/blueprint.go`, `lego/backend/internal/apps/blueprint_ir_test.go`, and `lego/backend/internal/apps/blueprint_validate_aggregate_test.go`. Check whether any existing test asserts the `"plan <kind> \"<name>\": "` prefix from `PlanBlueprintIR` (`blueprint_ir.go:361`) on `blueprintResourceErrors` — if needed, keep wrapping only non-`blueprintResourceErrors` errors (since `blueprintValidationMessage` and per-resource errors already carry the resource kind/name/location).
- **Regression checks:**
  - Add tests in `lego/backend/internal/apps/blueprint_validate_aggregate_test.go` covering MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, and GraphQL `Query.validateBlueprint` on a manifest with multiple current-state plan refusals (e.g., 2nd Free Postgres `FREE_INSTANCE_LIMIT` + existing Free Key Value `persistenceMode: snapshot` `KEY_VALUE_FREE_IN_MEMORY` + 2nd Free Key Value `FREE_INSTANCE_LIMIT`), asserting all located errors are returned together with exact `code`, `path`, `line`, and `column`.
  - Add a test in `lego/backend/internal/apps/blueprint_ir_test.go` verifying `PlanBlueprintIR` aggregates `blueprintResourceErrors` across resources while still short-circuiting on fatal non-`blueprintResourceErrors` errors.
  - `cd lego/backend && go test ./internal/apps/...` passes.
  - Post-deploy live check: replay the two-error manifest against MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, and GraphQL `validateBlueprint` and confirm all three return both `databases[0].plan` (`FREE_INSTANCE_LIMIT`) and `services[0].persistenceMode` (`KEY_VALUE_FREE_IN_MEMORY`).
- **Unverified:** Fatal-error short-circuit behavior and `core.ErrConflict`-first ordering in `blueprintValidationWithSuffix` were verified by code inspection ([lego/backend/internal/apps/blueprint.go:952-957](../../../../lego/backend/internal/apps/blueprint.go#L952-L957)); the multi-error truncation itself was reproduced live across MCP, REST, and GraphQL for two independent error pairs.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `PlanBlueprintIR`, `blueprintResourceErrors`, and `FREE_INSTANCE_LIMIT` — zero duplicate items (`w8-routine/done/019` and `w8-routine/done/365` added aggregation for schema/service parsing in `blueprint_validate_aggregate_test.go`, leaving `PlanBlueprintIR` unaggregated; `w34-routine/400` is the unrelated paid-to-Free downgrade ordering check). Not in `.pm/DO_NOT_DO.md`. Not deploy lag (zero diff in `lego/backend/internal/apps/{blueprint_ir,blueprint_state_plan,blueprint}.go` between deployed pin `818bc30a9576` and `origin/main` `37a81eadde`).
- **Estimate:** ~25m
