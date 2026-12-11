# 277 — Financial, billing-commitment, and BYOK model-key mutations (`workspaces.Service.{ChangePlan,SetBillingEmail,SetPipelineSpendLimit}`, `billing.Service.SetBillingInfo`, and `agentsessions.Service.UpdateEnvironment`) omit `AuthorizeExportClass` and `OpClassMint`, letting delegated third-party OAuth 2.1 clients (`bex.write`) upgrade paid plans, raise spend caps, redirect Stripe billing details, and replace workspace model API keys

Why: `w34-routine/270` identified that `billing.Service.{Checkout,Portal}` omit `AuthorizeExportClass` and `core.OpClassMint`, letting delegated third-party OAuth 2.1 clients (`bex.write`) mint Stripe Checkout/Portal bearer URLs. Five sibling financial-commitment and workspace-billing/credential mutations have the exact same gap: `workspaces.Service.ChangePlan` (`lego/backend/internal/workspaces/service.go:1522-1547`), `workspaces.Service.SetBillingEmail` (`lego/backend/internal/workspaces/billing_email.go:133-168`), `workspaces.Service.SetPipelineSpendLimit` (`lego/backend/internal/workspaces/pipeline.go:85-106`), `billing.Service.SetBillingInfo` (`lego/backend/internal/billing/billing_info.go:129-150`), and `agentsessions.Service.UpdateEnvironment` (`lego/backend/internal/agentsessions/environment.go:446-560`, which raises or clears `agentModelMonthlySpendCapUsd`, replaces/clears the workspace BYOK `modelApiKey` in OpenBao, and weakens the mandatory `githubCli` policy) all omit `s.AuthorizeExportClass(ctx)` and remain `core.OpClassWrite` in `lego/backend/internal/api/scope_matrix_ops.go:40,217,237,238,259,741,745,746,1011,1180,1181` — letting any delegated third-party OAuth 2.1 app holding only `bex.write` commit the workspace to paid plan upgrades, uncap build/model spend, hijack Stripe invoice emails and tax IDs, or overwrite the workspace's model API key.

### Delegated third-party OAuth 2.1 (`bex.write`) clients pass authorization on workspace plan upgrades, spend-limit overrides, Stripe billing email/info edits, and BYOK model-key / spend-cap updates

- **Severity:** major
- **Versions:** deployed pin `d708149620` (`9444905dee6d`, active on production during run; zero diff in `lego/backend/internal/workspaces/{service,billing_email,pipeline}.go`, `lego/backend/internal/billing/billing_info.go`, `lego/backend/internal/agentsessions/environment.go`, `lego/backend/internal/api/scope_matrix_overrides.go`, and `lego/backend/internal/api/scope_matrix_ops.go` vs `origin/main` `48571bdd9c`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoints `/mcp` (`update_billing_email`, `update_billing_info`, `update_agent_environment`), REST (`PUT /v1/workspaces/{workspaceId}/billing/{email,info}`, `PATCH /v1/agent-environment`), and `/graphql` (`changeWorkspacePlan`, `setPipelineSpendLimit`, `setWorkspaceBillingEmail`, `setWorkspaceBillingInfo`, `updateAgentEnvironment`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted `All`-permissions API key (revoked after run). Safe non-mutating live controls using intentionally invalid field values after authorization; zero workspace billing or agent-environment state mutated.
- **Repro:**
  ```sh
  WS=tea-daif693dqjvc73e7as3g

  # 1. Safe non-mutating live controls proving all 5 verbs enter post-authz validation
  #    without any AuthorizeExportClass / OpClassMint gate:
  python3 scripts/qa-mcp.py --key-file <key.json> call update_billing_email \
    "{\"workspaceId\":\"${WS}\",\"email\":\"not-an-email\"}"
  # -> 200 isError: "bad request: billing email is invalid"

  python3 scripts/qa-mcp.py --key-file <key.json> call update_billing_info \
    "{\"workspaceId\":\"${WS}\",\"address\":{\"country\":\"INVALID\"}}"
  # -> 200 isError: "BILLING_INFO_INVALID: address.country: must be a two-letter ISO 3166-1 country code"

  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'mutation($id: String!, $plan: String!) { changeWorkspacePlan(id: $id, plan: $plan) { id plan } }' \
    "{\"id\":\"${WS}\",\"plan\":\"not-a-plan\"}"
  # -> 200 errors[0]: "bad request: invalid: plan must be one of hobby|pro|scale|enterprise"

  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'mutation($id: String!) { setPipelineSpendLimit(workspaceId: $id, spendLimitUsd: "-1") { spendLimitUsd } }' \
    "{\"id\":\"${WS}\"}"
  # -> 200 errors[0]: INVALID_SPEND_LIMIT

  python3 scripts/qa-mcp.py --key-file <key.json> call update_agent_environment \
    "{\"workspaceId\":\"${WS}\",\"modelApiKey\":\"dummy\",\"clearModelApiKey\":true}"
  # -> 200 isError: "AGENT_ENVIRONMENT_MODEL_KEY_INVALID: set modelApiKey or clearModelApiKey, not both"

  # 2. Code-level proof of missing AuthorizeExportClass and OpClassMint:
  grep -n "AuthorizeExportClass\|AuthorizeMintClass" \
    lego/backend/internal/workspaces/billing_email.go \
    lego/backend/internal/workspaces/pipeline.go \
    lego/backend/internal/billing/billing_info.go \
    lego/backend/internal/agentsessions/environment.go
  # -> 0 matches (and ChangePlan at workspaces/service.go:1522 omits it too).
  ```
- **Expected / actual:**
  - **Expected:** Matching `w34-routine/270` (`billing.Service.{Checkout,Portal}`), `w34-routine/273` (workspace security policies), and `docs/ADR012-auth.md` §7, financial-commitment and workspace-billing/BYOK-key mutations (`workspaces.Service.{ChangePlan,SetBillingEmail,SetPipelineSpendLimit}`, `billing.Service.SetBillingInfo`, and `agentsessions.Service.UpdateEnvironment`) must enforce `s.AuthorizeExportClass(ctx)` and be classified `core.OpClassMint` in `scope_matrix_overrides.go` — preserving direct human sessions, first-party platform CLI/OAuth clients, and attributed Admin/Billing API keys (holding `workspaces: read_write`), while refusing delegated third-party OAuth 2.1 tokens (`bex.write`) with `403 FORBIDDEN`.
  - **Actual:** All five service verbs omit `s.AuthorizeExportClass(ctx)`, and all 11 MCP/REST/GraphQL operations default to `core.OpClassWrite` in `scope_matrix_ops.go:40,217,237,238,259,741,745,746,1011,1180,1181`. Any delegated third-party OAuth 2.1 app holding only `bex.write` for a workspace Admin/Billing manager can upgrade the workspace's Stripe plan, raise/clear pipeline and Cloud Agent monthly spend limits, redirect Stripe billing email and invoice/tax details, or replace/clear the workspace's BYOK `modelApiKey` and weaken `githubCli` policy.
- **Wire evidence:**
  - `POST https://api.bex.co/mcp` `update_billing_email` (`rndr-id: d9c2eb1d-7dd5-98d8`) → `200`, `isError: true`, `"bad request: billing email is invalid"`.
  - `POST https://api.bex.co/mcp` `update_billing_info` (`rndr-id: dd2fc258-39e5-1a47`) → `200`, `isError: true`, `"BILLING_INFO_INVALID: address.country: must be a two-letter ISO 3166-1 country code"`.
  - `POST https://api.bex.co/graphql` `changeWorkspacePlan` (`rndr-id: 733c327d-8cec-9a20`) → `200`, `"bad request: invalid: plan must be one of hobby|pro|scale|enterprise"`.
  - `POST https://api.bex.co/graphql` `setPipelineSpendLimit` (`rndr-id: 4888715e-1d8b-caad`) → `200`, `INVALID_SPEND_LIMIT`.
  - `POST https://api.bex.co/mcp` `update_agent_environment` (`rndr-id: 9892c7bd-dee9-736d`) → `200`, `isError: true`, `"AGENT_ENVIRONMENT_MODEL_KEY_INVALID: set modelApiKey or clearModelApiKey, not both"`.
- **Attribution:** server (`lego/backend/internal/workspaces`, `lego/backend/internal/billing`, `lego/backend/internal/agentsessions`, `lego/backend/internal/api`)
- **Root cause:**
  - `lego/backend/internal/workspaces/service.go:1522-1536` (`ChangePlan`), `lego/backend/internal/workspaces/billing_email.go:133-143` (`SetBillingEmail`), `lego/backend/internal/workspaces/pipeline.go:85-89` (`SetPipelineSpendLimit`), `lego/backend/internal/billing/billing_info.go:129-136` (`SetBillingInfo`), and `lego/backend/internal/agentsessions/environment.go:446-455` (`UpdateEnvironment`) omit `s.AuthorizeExportClass(ctx)`.
  - `lego/backend/internal/api/scope_matrix_overrides.go` omits all 11 operations (`GQL Mutation.{changeWorkspacePlan,setPipelineSpendLimit,setWorkspaceBillingEmail,setWorkspaceBillingInfo,updateAgentEnvironment}`, `MCP {update_billing_email,update_billing_info,update_agent_environment}`, `REST PUT /v1/workspaces/{workspaceId}/billing/{email,info}`, `REST PATCH /v1/agent-environment`), leaving them at `core.OpClassWrite` in `scope_matrix_ops.go`.
- **Fix:**
  - Add `if err := s.AuthorizeExportClass(ctx); err != nil { return ..., err }` after workspace authorization (coordinating with `w34-routine/121`, `w34-routine/198`, `w34-routine/257`, `w34-routine/264`, and `w34-routine/063` for deferred write audit, `AuthorizeFreshOn`, and scoped API-key grants) in:
    1. `workspaces.Service.ChangePlan` (`workspaces/service.go:1522`),
    2. `workspaces.Service.SetBillingEmail` (`workspaces/billing_email.go:133`),
    3. `workspaces.Service.SetPipelineSpendLimit` (`workspaces/pipeline.go:85`),
    4. `billing.Service.SetBillingInfo` (`billing/billing_info.go:129`),
    5. `agentsessions.Service.UpdateEnvironment` (`agentsessions/environment.go:446`).
  - Add all 11 operations to `scopeClassOverrides` as `core.OpClassMint` in `lego/backend/internal/api/scope_matrix_overrides.go`, regenerate `lego/backend/internal/api/scope_matrix_ops.go`, and pin them in `lego/backend/internal/api/scope_matrix_guard_test.go`.
  - Surface impact: blocks delegated third-party OAuth 2.1 `bex.write` tokens uniformly across MCP, REST, and GraphQL while preserving direct browser sessions, first-party platform CLI/OAuth clients, and attributed Admin/Billing API keys.
- **Blast radius:** `lego/backend/internal/workspaces/{service,billing_email,pipeline}.go`, `lego/backend/internal/billing/billing_info.go`, `lego/backend/internal/agentsessions/environment.go`, `lego/backend/internal/api/{scope_matrix_overrides,scope_matrix_ops,scope_matrix_guard_test}.go`, and tests in those packages.
- **Regression checks:**
  - Unit tests in `lego/backend/internal/{workspaces,billing,agentsessions}/` verifying:
    1. A delegated third-party OAuth 2.1 `bex.write` token (non-platform client) receives `core.ErrForbidden` on all five verbs without touching Postgres, Stripe, or OpenBao.
    2. Direct human sessions, first-party platform OAuth clients, and attributed Admin/Billing API keys continue to succeed; unattributed legacy API keys are refused.
  - Scope-matrix guard test asserting all 11 operations are `core.OpClassMint`.
  - `cd lego/backend && go test ./internal/workspaces/... ./internal/billing/... ./internal/agentsessions/... ./internal/api/...` and `cd lego/operator && make lint` pass.
- **Unverified:** Direct live invocation with a delegated third-party OAuth 2.1 `bex.write` token or valid billing/plan mutations on `bex-canary` was not executed (no paid plan or billing changes on QA workspace); reaching post-authz validation on all five verbs was proved live (`rndr-id: d9c2eb1d-7dd5-98d8`, `dd2fc258-39e5-1a47`, `733c327d-8cec-9a20`, `4888715e-1d8b-caad`, `9892c7bd-dee9-736d`), and third-party OAuth `bex.write` admission is proved directly from `scope_matrix_ops.go` and the five service implementations.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `ChangePlan`, `SetBillingEmail`, `SetPipelineSpendLimit`, `SetBillingInfo`, `UpdateAgentEnvironment`, `UpdateEnvironment`, and `AuthorizeExportClass` — `w34-routine/063` covers scoped API key `agents:read_write` bypassing `workspaces:read_write` on `update_agent_environment`, `w34-routine/121`/`198` cover deferred write audit, `w34-routine/257`/`264` cover `AuthorizeFreshOn`, `w34-routine/270` covers `billing.Service.{Checkout,Portal}` only, and `w34-routine/273` covers org/workspace security-policy mutations only; zero items cover missing `AuthorizeExportClass` / `OpClassMint` on `ChangePlan`, `SetBillingEmail`, `SetPipelineSpendLimit`, `SetBillingInfo`, or `agentsessions.Service.UpdateEnvironment`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff vs deployed pin `9444905dee6d`).
- **Estimate:** ~35m
