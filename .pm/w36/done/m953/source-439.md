# 439 — `apps.approvalEnvVarValues` (`BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN`) echoes arbitrary untrusted `serviceType`, `serviceName`, and `key` values verbatim across MCP `approve_blueprint`, REST `POST /v1/blueprints/{id}/approve`, and GraphQL `approveBlueprint`

Why: `apps.approvalEnvVarValues` ([lego/backend/internal/apps/blueprint_onboarding.go:709-714](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L709-L714)) validates caller-supplied `manualEnvVars` entries against the planned sync's required variables and formats unknown entries via `fmt.Sprintf("manualEnvVars names %s %q key %q, which this sync does not require", v.ServiceType, v.ServiceName, v.Key)`. Because `manualEnvVars` carries secret values during Blueprint approval and any misplaced secret placed in `serviceType`, `serviceName`, or `key` bypasses `mcpArgumentValueRedaction`, arbitrary caller strings are echoed verbatim across MCP `approve_blueprint` (a shared Render MCP tool), REST `POST /v1/blueprints/{id}/approve`, and GraphQL `approveBlueprint`.

### Unknown `manualEnvVars` entries echo arbitrary `serviceType`, `serviceName`, and `key` strings verbatim across MCP, REST, and GraphQL

- **Severity:** minor
- **Versions:** deployed pin `6b838aba67fc` (`eacbda817811`, active on production during run; zero diff in `lego/backend/internal/apps/blueprint_onboarding.go` vs `origin/main` `d5e9a3e0f3`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@e67b4a073655e91c6635d77e47c46dff7dfd0bec`
- **Context:** 2026-12-03, endpoints `POST /mcp` (`approve_blueprint`), REST `POST /v1/blueprints/{id}/approve`, and `POST /graphql` (`Mutation.approveBlueprint`) at `https://api.bex.co`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (revoked after run), owned disposable planned Blueprint `qa-20261203-e4b9-bp` (`exs-dc8sd5n2i91s73fap6a0`, created from public `https://github.com/render-examples/express-hello-world` with `existingResources: "create_new"`, `autoSync: false`, disconnected and confirmed `404` after run; never applied). Zero baseline resources modified.
- **Repro:**

  ```sh
  # 1. MCP approve_blueprint (shared Render MCP tool) echoes all three untrusted fields:
  python3 scripts/qa-mcp.py --key-file <key.json> call approve_blueprint \
    '{"blueprintId":"<bp-id>","manualEnvVars":[{"serviceType":"SECRET_TYPE_e4b9","serviceName":"SECRET_SVC_e4b9","key":"SECRET_KEY_e4b9","value":"x"}]}'

  # 2. REST POST /v1/blueprints/{id}/approve echoes all three untrusted fields:
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST \
    '/v1/blueprints/<bp-id>/approve' \
    '{"manualEnvVars":[{"serviceType":"SECRET_TYPE_e4b9","serviceName":"SECRET_SVC_e4b9","key":"SECRET_KEY_e4b9","value":"x"}]}'

  # 3. GraphQL Mutation.approveBlueprint echoes all three untrusted fields:
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'mutation($id:String!,$vars:[BlueprintManualEnvVarInput!]){ approveBlueprint(id:$id, manualEnvVars:$vars){ id state } }' \
    '{"id":"<bp-id>","vars":[{"serviceType":"SECRET_TYPE_e4b9","serviceName":"SECRET_SVC_e4b9","key":"SECRET_KEY_e4b9","value":"x"}]}'
  ```

- **Expected / actual:**
  - **Expected:** Matching `TestMCPArgumentErrorsNeverEchoTheValue` and siblings `w34-routine/424`, `w34-routine/429`, `w34-routine/436`, and `w34-routine/437`, `BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN` should identify the offending entry by index (e.g. `"manualEnvVars[0] is not required by this sync"`) without echoing raw caller-supplied `serviceType`, `serviceName`, or `key` strings.
  - **Actual:** All three surfaces returned `BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN` with `"manualEnvVars names SECRET_TYPE_e4b9 \"SECRET_SVC_e4b9\" key \"SECRET_KEY_e4b9\", which this sync does not require"`, reflecting all three untrusted sentinels verbatim.
- **Wire evidence:**
  - `POST /mcp` `approve_blueprint` (`rndr-id: 5a6fc239-eb7e-f9e8`) → `200`, `isError: true`: `"BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN: manualEnvVars names SECRET_TYPE_e4b9 \"SECRET_SVC_e4b9\" key \"SECRET_KEY_e4b9\", which this sync does not require"`
  - `POST /v1/blueprints/exs-dc8sd5n2i91s73fap6a0/approve` (`rndr-id: 8494389d-f487-7f23`) → `400`: `{"error":"manualEnvVars names SECRET_TYPE_e4b9 \"SECRET_SVC_e4b9\" key \"SECRET_KEY_e4b9\", which this sync does not require","id":"bad_request","message":"manualEnvVars names SECRET_TYPE_e4b9 \"SECRET_SVC_e4b9\" key \"SECRET_KEY_e4b9\", which this sync does not require"}`
  - `POST /graphql` `approveBlueprint` (`rndr-id: 829c1da8-7e6f-6800`) → `200`, `errors[0]`: `{"message":"manualEnvVars names SECRET_TYPE_e4b9 \"SECRET_SVC_e4b9\" key \"SECRET_KEY_e4b9\", which this sync does not require","extensions":{"code":"BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN"}}`
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - [lego/backend/internal/apps/blueprint_onboarding.go:709-714](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L709-L714):
    ```go
    for _, v := range supplied {
        k := id(v)
        if _, ok := want[k]; !ok {
            return nil, core.NewBadRequestError("BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN",
                fmt.Sprintf("manualEnvVars names %s %q key %q, which this sync does not require", v.ServiceType, v.ServiceName, v.Key), nil)
        }
    ```
  - Unlike `:715-717` (which only runs once `k` matched an expected server-side entry in `want`), `:711-714` runs on arbitrary untrusted caller input and echoes all three strings verbatim.
- **Fix:**
  - In [lego/backend/internal/apps/blueprint_onboarding.go:709-714](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L709-L714), index the loop (`for i, v := range supplied`) and return a value-free coded error such as `core.NewBadRequestError("BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN", fmt.Sprintf("manualEnvVars[%d] is not required by this sync", i), map[string]any{"index": i})`.
  - Surface impact: fixes MCP `approve_blueprint`, REST `POST /v1/blueprints/{id}/approve`, and GraphQL `approveBlueprint` through the single shared `approvalEnvVarValues` helper.
- **Blast radius:** `lego/backend/internal/apps/blueprint_onboarding.go` and any unit tests in `lego/backend/internal/apps/` asserting the old `manualEnvVars names ...` wording.
- **Regression checks:**
  - Unit test in `lego/backend/internal/apps/` calling `approvalEnvVarValues` (and MCP `approve_blueprint`, REST `POST /v1/blueprints/{id}/approve`, GraphQL `approveBlueprint`) with sentinel values in `serviceType`, `serviceName`, and `key`, asserting `BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN` with zero reflection of the sentinel strings.
  - `cd lego/backend && go test ./internal/apps/... ./internal/api -run TestMCPArgumentErrorsNeverEchoTheValue` and `cd lego/operator && make lint`.
- **Unverified:** None — all three surfaces (MCP, REST, GraphQL) were reproduced live against the shared `approvalEnvVarValues` helper.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN`, `approvalEnvVarValues`, and `manualEnvVars names`: `w34-routine/284` covers build-source `manualEnvVars` acceptance and `w6/done/193` covered `pgAdmin` slug lowercasing; zero items cover `BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN` echoing arbitrary caller input. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff in `lego/backend/internal/apps/blueprint_onboarding.go` between deployed pin `6b838aba67fc` and `origin/main` `d5e9a3e0f3`).
- **Estimate:** ~15m

## Scope note (2026-12-08)

Commit `e8112ee476` ([`w9-routine/m797`](../../../w9-routine/done/m797/README.md)) added `PropItemEnum` on MCP `approve_blueprint` `manualEnvVars[].serviceType` (`lego/backend/internal/apps/blueprint_onboarding.go:1204-1207`). Remaining open here: `approvalEnvVarValues` (`blueprint_onboarding.go:726-731`) still echoes `serviceName` and `key` on MCP and all three fields on REST and GraphQL.
