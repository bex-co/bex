# 528 — MCP `approve_blueprint` leaves `manualEnvVars[i].serviceName == ""`, `key == ""`, and duplicate `(serviceType, serviceName, key)` entries unvalidated (dead code in `e8112ee476` `renderManualEnvVarsRefusal`), falling through to `BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN` / `bad request` instead of pinned Render MCP's value-free sentences

Why: Commit `e8112ee476` (`w9-routine/m797`) added `suppliedManualEnvVar` ([lego/backend/internal/apps/blueprint_onboarding.go:934-939](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L934-L939)) and `renderManualEnvVarsRefusal` ([lego/backend/internal/api/mcp_argument_refusal.go:301-344](../../../../lego/backend/internal/api/mcp_argument_refusal.go#L301-L344)) to align `approve_blueprint.manualEnvVars` with pinned `render-oss/render-mcp-server@b9c331b45b8308b59f291b6f1188bc3708677dc9` (`pkg/blueprint/approve.go:39-67`), even writing `if field != "value" && s == ""` at [mcp_argument_refusal.go:332-334](../../../../lego/backend/internal/api/mcp_argument_refusal.go#L332-L334). However, `suppliedManualEnvVar` places no `minLength: 1` constraint on `serviceName` or `key` and the `approve_blueprint` MCP handler ([blueprint_onboarding.go:1151-1167](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L1151-L1167)) performs no emptiness or duplicate check: (1) empty `serviceName: ""` and `key: ""` pass JSON Schema `"type": "string"` validation so `renderManualEnvVarsRefusal` is never invoked (making line 332–334 dead code for `serviceName` and `key` unless another field fails SDK validation), and (2) duplicate `(serviceType, serviceName, key)` entries are checked nowhere in the MCP layer. Both classes fall straight through to `ApproveBlueprint` → `approvalEnvVarValues` ([blueprint_onboarding.go:709-718](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L709-L718)), returning `BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN` (echoing caller strings), `bad request: manualEnvVars repeats …` (echoing caller strings), or `NOT_FOUND` instead of Render's value-free, index-based sentences `manualEnvVars[i].serviceName cannot be empty`, `manualEnvVars[i].key cannot be empty`, and `manualEnvVars[i] duplicates manualEnvVars[j] for the same resource and key`.

### MCP `approve_blueprint` misses Render's `manualEnvVars` empty `serviceName`/`key` and duplicate-entry refusals

- **Severity:** minor
- **Versions:** deployed pin `4fe8b6138cc7` (`06af5b7515`, live on production during run); `origin/main` `09f6ddd409` (carrying `w9-routine/m797` commit `e8112ee476` — bug persists on `HEAD` because `e8112ee476` left `serviceName`/`key` without `minLength` or handler checks and omitted duplicate validation entirely); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@b9c331b45b8308b59f291b6f1188bc3708677dc9`
- **Context:** 2026-12-06, endpoints `POST /mcp` (`https://api.bex.co/mcp`), `POST /v1/blueprints/{id}/approve`, and `POST /graphql` (`Mutation.approveBlueprint`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions and read-only API keys (all revoked `204` and verified `401` after run; Kratos session logged out), probed against disposable plan-only Blueprint `exs-dcaj10pqd5rc73fpa58g` (created from `https://github.com/render-examples/express-hello-world`, `autoSync: false`, never applied; deleted `204` and verified `404` after run)
- **Repro:**

  ```sh
  BP=<disposable-exs-blueprint-id>

  # 1. Empty serviceName (valid serviceType/key/value) — bypasses SDK validation on both deployed pin and HEAD e8112ee476:
  python3 scripts/qa-mcp.py --key-file <key.json> call approve_blueprint \
    "{\"blueprintId\":\"${BP}\",\"manualEnvVars\":[{\"serviceType\":\"web\",\"serviceName\":\"\",\"key\":\"K\",\"value\":\"v\"}]}"

  # 2. Empty key (valid serviceType/serviceName/value) — same bypass:
  python3 scripts/qa-mcp.py --key-file <key.json> call approve_blueprint \
    "{\"blueprintId\":\"${BP}\",\"manualEnvVars\":[{\"serviceType\":\"web\",\"serviceName\":\"s\",\"key\":\"\",\"value\":\"v\"}]}"

  # 3. Duplicate (serviceType, serviceName, key) entries — unchecked in both renderManualEnvVarsRefusal and approve_blueprint handler:
  python3 scripts/qa-mcp.py --key-file <key.json> call approve_blueprint \
    "{\"blueprintId\":\"${BP}\",\"manualEnvVars\":[{\"serviceType\":\"web\",\"serviceName\":\"s\",\"key\":\"K\",\"value\":\"v1\"},{\"serviceType\":\"web\",\"serviceName\":\"s\",\"key\":\"K\",\"value\":\"v2\"}]}"

  # 4. Read-only key control (must remain api_key_permission_denied before any manualEnvVars check):
  python3 scripts/qa-mcp.py --key-file <ro-key.json> call approve_blueprint \
    "{\"blueprintId\":\"${BP}\",\"manualEnvVars\":[{\"serviceType\":\"web\",\"serviceName\":\"\",\"key\":\"K\",\"value\":\"v\"}]}"

  # 5. Cross-surface controls (REST and GraphQL delegate straight to approvalEnvVarValues):
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST "/v1/blueprints/${BP}/approve" \
    '{"manualEnvVars":[{"serviceType":"web","serviceName":"","key":"K","value":"v"}]}'
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'mutation($id:String!,$mv:[BlueprintManualEnvVarInput]){ approveBlueprint(id:$id, manualEnvVars:$mv){ id } }' \
    "{\"id\":\"${BP}\",\"mv\":[{\"serviceType\":\"web\",\"serviceName\":\"\",\"key\":\"K\",\"value\":\"v\"}]}"
  ```

- **Expected / actual:**
  - **Expected:** Per pinned upstream `render-oss/render-mcp-server@b9c331b45b8308b59f291b6f1188bc3708677dc9` (`pkg/blueprint/approve.go:53-66`) and `w9-routine/m797`'s own `renderManualEnvVarsRefusal` contract:
    1. `manualEnvVars` with `serviceName: ""` returns `isError: true` with exact bare value-free sentence `manualEnvVars[0].serviceName cannot be empty` (while `value: ""` remains allowed).
    2. `manualEnvVars` with `key: ""` returns `isError: true` with exact bare value-free sentence `manualEnvVars[0].key cannot be empty`.
    3. `manualEnvVars` repeating `(serviceType, serviceName, key)` at index `i` after earlier index `j` returns `isError: true` with exact bare value-free sentence `manualEnvVars[1] duplicates manualEnvVars[0] for the same resource and key` (without echoing caller strings, and regardless of whether the target is in `requiredManualEnvVars`).
    4. Read-only / under-scoped API keys continue to fail first at `mcpWorkspaceMiddleware` (`api_key_permission_denied`).
  - **Actual:**
    - Empty `serviceName` (`""`), empty `key` (`""`), and duplicate `(web, "s", "K")` entries all pass MCP schema validation (both on deployed pin `4fe8b6138cc7` and on `HEAD` `09f6ddd409` after `e8112ee476`) and fall through to `ApproveBlueprint` → `approvalEnvVarValues`:
      - On owned planned Blueprint `exs-dcaj10pqd5rc73fpa58g`, all three return `BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN: manualEnvVars names web "…" key "…", which this sync does not require` (echoing caller strings; and for a required duplicate target, [blueprint_onboarding.go:715-717](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L715-L717) returns `bad request: manualEnvVars repeats web "…" key "…"`).
      - On nonexistent/foreign `exs-00000000000000000000`, both empty `serviceName` and duplicate entries fall through to `NOT_FOUND: blueprint not found`.
    - On `HEAD` `09f6ddd409`, `renderManualEnvVarsRefusal` ([mcp_argument_refusal.go:332-334](../../../../lego/backend/internal/api/mcp_argument_refusal.go#L332-L334)) only fires `manualEnvVars[0].serviceName cannot be empty` accidentally when a *later* item triggers SDK schema rejection (e.g. `manualEnvVars[1].serviceType: "bogus"`), proving the empty check was intended for `serviceName` and `key` but left unreachable on its own.
- **Wire evidence:**
  - `POST https://api.bex.co/mcp` `approve_blueprint` (`serviceName: ""`, `rndr-id: 57987e21-15be-166d`) → `200`, `isError: true`, `"BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN: manualEnvVars names web \"\" key \"K\", which this sync does not require"`.
  - `POST https://api.bex.co/mcp` `approve_blueprint` (`key: ""`, `rndr-id: 482cce19-0d5d-b565`) → `200`, `isError: true`, `"BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN: manualEnvVars names web \"s\" key \"\", which this sync does not require"`.
  - `POST https://api.bex.co/mcp` `approve_blueprint` (duplicate `(web, "s", "K")`, `rndr-id: 4a8e0d75-19ea-0613`) → `200`, `isError: true`, `"BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN: manualEnvVars names web \"s\" key \"K\", which this sync does not require"`.
  - `POST https://api.bex.co/mcp` `approve_blueprint` (`exs-00000000000000000000`, `serviceName: ""` `rndr-id: dd588dcd-4461-3382`; duplicate `rndr-id: ef44a92b-8241-7f56`) → `200`, `isError: true`, `"NOT_FOUND: blueprint not found"`.
  - Read-only key control `POST https://api.bex.co/mcp` `approve_blueprint` (`serviceName: ""`, `rndr-id: 43a61b36-ea25-4916`) → `200`, `isError: true`, `"api_key_permission_denied: …"`.
  - REST controls `POST https://api.bex.co/v1/blueprints/exs-dcaj10pqd5rc73fpa58g/approve` (`serviceName: ""` `rndr-id: b3b1915b-5f7f-2a98`; duplicate `rndr-id: 7b34b7b5-7327-a832`) → `400`, `"manualEnvVars names …"`.
  - GraphQL controls `POST https://api.bex.co/graphql` `approveBlueprint` (`serviceName: ""` `rndr-id: 50dbe848-0e0a-940a`; duplicate `rndr-id: c0f2d5ad-8b74-afd4`) → `200`, `extensions.code: "BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN"`.
- **Attribution:** server (`lego/backend/internal/apps`, `lego/backend/internal/api`)
- **Root cause:**
  - `suppliedManualEnvVar` ([lego/backend/internal/apps/blueprint_onboarding.go:934-939](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L934-L939)) and `registerOnboardingMCP` ([blueprint_onboarding.go:1147-1150](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L1147-L1150)) only attach `PropItemEnum("manualEnvVars", "serviceType", …)` and `NonNullProps("manualEnvVars")`, with no `minLength: 1` on `serviceName`/`key`. Consequently, `""` satisfies `"type": "string"` in the SDK validator and skips `mcpArgumentRefusal` / `renderManualEnvVarsRefusal` ([lego/backend/internal/api/mcp_argument_refusal.go:301-344](../../../../lego/backend/internal/api/mcp_argument_refusal.go#L301-L344)).
  - Neither `renderManualEnvVarsRefusal` nor the `approve_blueprint` MCP handler ([blueprint_onboarding.go:1151-1167](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L1151-L1167)) validates non-empty `serviceName`/`key` or duplicate `(serviceType, serviceName, key)` entries before calling `s.ApproveBlueprint`.
- **Fix:**
  1. In `approve_blueprint`'s MCP handler ([lego/backend/internal/apps/blueprint_onboarding.go:1151-1167](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L1151-L1167)) — right after any `blueprintId` check (coordinating with `w9-routine/m801`'s `parseMCPBlueprintID` / `w31/516` so `blueprintId` is checked first, matching `pkg/blueprint/approve.go:25-68`) — validate `in.ManualEnvVars` with a small helper matching pinned upstream `pkg/blueprint/approve.go:53-66`:
     - For each entry `i`, if `v.ServiceName == ""`, return `core.BadRequestSentence(fmt.Sprintf("manualEnvVars[%d].serviceName cannot be empty", i))`; if `v.Key == ""`, return `core.BadRequestSentence(fmt.Sprintf("manualEnvVars[%d].key cannot be empty", i))` (keep `v.Value == ""` allowed).
     - Track `seen[manualEnvVarTarget{v.ServiceType, v.ServiceName, v.Key}] = i`; on collision, return `core.BadRequestSentence(fmt.Sprintf("manualEnvVars[%d] duplicates manualEnvVars[%d] for the same resource and key", i, prev))`.
  2. Mirror the same duplicate check in `renderManualEnvVarsRefusal` ([lego/backend/internal/api/mcp_argument_refusal.go:314-342](../../../../lego/backend/internal/api/mcp_argument_refusal.go#L314-L342)) so if an earlier pair duplicates while a later item triggers SDK schema rejection (e.g. an unsupported field at index `2`), Render's exact sequential validation order (`i = 0, 1, …`) still answers `manualEnvVars[1] duplicates manualEnvVars[0] for the same resource and key`.
  3. Keep `suppliedManualEnvVar`'s advertised JSON Schema free of unpinned extra keywords unless desired (handler validation works without changing `tools/list` schema parity), and verify `mcpWorkspaceMiddleware` still rejects read-only / under-scoped API keys before the handler runs.
  4. Surface impact: aligns MCP `approve_blueprint` completely with `render-oss/render-mcp-server@b9c331b` `pkg/blueprint/approve.go:39-67` without altering REST or GraphQL `ApproveBlueprint` contracts (`w34-routine/439` separately tracks `approvalEnvVarValues` echoing across REST/GraphQL).
- **Blast radius:** `lego/backend/internal/apps/blueprint_onboarding.go`, `lego/backend/internal/api/mcp_argument_refusal.go`, plus unit tests in `lego/backend/internal/apps/blueprint_render_mcp_test.go` and `lego/backend/internal/api/mcp_argument_refusal_test.go`. Valid `approve_blueprint` calls (including empty `value: ""`) are unaffected.
- **Regression checks:**
  - In `lego/backend/internal/api/mcp_argument_refusal_test.go` (composed server) and `lego/backend/internal/apps/blueprint_render_mcp_test.go`:
    1. `approve_blueprint` with `serviceName: ""` returns exact `manualEnvVars[0].serviceName cannot be empty` (never `BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN` or `NOT_FOUND`).
    2. `approve_blueprint` with `key: ""` returns exact `manualEnvVars[0].key cannot be empty`.
    3. `approve_blueprint` with duplicate `(serviceType, serviceName, key)` at indices `0` and `1` returns exact `manualEnvVars[1] duplicates manualEnvVars[0] for the same resource and key` (without echoing `serviceName`/`key`).
    4. `approve_blueprint` with `value: ""` on a required manual env var still succeeds.
    5. `approve_blueprint` on a read-only / under-scoped API key with empty `serviceName` or duplicates still returns `api_key_permission_denied`.
  - `cd lego/backend && go test ./internal/apps -run 'Test.*Blueprint.*MCP|TestApproveBlueprint' && go test ./internal/api -run 'TestMCP|TestRender'` and `cd lego/operator && make lint` pass.
  - Post-deploy live check: replay the three `qa-mcp.py call approve_blueprint` repro commands above on `https://api.bex.co/mcp` and confirm Render's exact value-free sentences.
- **Unverified:** None — live MCP, REST, GraphQL, and read-only boundary controls were all reproduced on production, and `HEAD` `09f6ddd409` (including `e8112ee476`) was verified directly in source (`lego/backend/internal/apps/blueprint_onboarding.go:934-939,1147-1167` and `lego/backend/internal/api/mcp_argument_refusal.go:301-344`).
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `renderManualEnvVarsRefusal`, `duplicates manualEnvVars`, `manualEnvVars[0].serviceName`, `manualEnvVars[0].key`, and `suppliedManualEnvVar` — `w31/done/505` / `w9-routine/blocked/m797` (`e8112ee476`) fixed `manualEnvVars` schema, unsupported fields, missing/non-string fields, and `serviceType` enum/empty refusals while leaving `serviceName: ""`, `key: ""`, and duplicate entries unvalidated on `HEAD`; `w31/done/516` / `w9-routine/m801` covers `blueprintId` trimming/prefix; `w34-routine/439` covers `approvalEnvVarValues` echoing arbitrary caller strings on REST/GraphQL/MCP. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (present on both deployed pin `4fe8b6138cc7` and `origin/main` `09f6ddd409` after `e8112ee476`).
- **Estimate:** ~20m
