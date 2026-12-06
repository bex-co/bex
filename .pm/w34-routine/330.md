# 330 — `apps.errMsgPtr` and `blueprintSyncActionTracker.{fail,failEnvironment,finish}` persist raw unredacted `err.Error()` into `blueprint_syncs.error_message` and `action_states` without `core.IsPublicError`, leaking internal errors to every workspace Viewer across MCP, REST, and GraphQL

Why: Every synchronous API surface redacts unclassified internal errors (Kubernetes API errors, pgx/SQL constraint and connection errors, OpenBao/network failures) to `"internal error"` via `core.IsPublicError(err)` (`lego/backend/internal/core/http.go:371,429`, `core/errors.go:371`, `api/server.go:2413`, and `secrets/batch.go:152-158` for persisted/batch error messages). Although `apps.Service.failSync` explicitly documents that failures *"terminate in sync history with their sanitized reason"* (`lego/backend/internal/apps/blueprint.go:1883-1885`), `errMsgPtr` (`blueprint.go:2918-2924`) — called by `completeAdmittedSync` (`:1732`), `failSync` (`:1897`), and `settleStage` (`:2075`) — and `blueprintSyncActionTracker.{fail,failEnvironment,finish}` (`lego/backend/internal/apps/blueprint_sync_page.go:216,265,306`) write raw `err.Error()` verbatim into `blueprint_syncs.error_message` and `blueprint_syncs.action_states` without checking `core.IsPublicError(err)`. Any workspace Viewer reading sync history via MCP `list_blueprint_syncs`, REST `GET /v1/blueprints/{id}/syncs`, or GraphQL `Query.{blueprintSyncs,blueprintSync}` then receives the raw internal failure text (cluster object paths, SQL/pgx details, upstream URLs) that the synchronous API call itself redacted.

### Blueprint sync history persists and serves raw unclassified internal error text to workspace Viewers

- **Severity:** major
- **Versions:** deployed pin `b2be89d550` (`ffa14bb9328e`, active on production during run; `origin/main` `c3cd2bed2d` has zero diff in `errMsgPtr` / `blueprintSyncActionTracker` / `blueprintSyncErrors`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-30, shared Blueprint sync persistence in `lego/backend/internal/apps/blueprint.go` and `lego/backend/internal/apps/blueprint_sync_page.go`, surfaced via MCP `list_blueprint_syncs`, REST `GET /v1/blueprints/{id}/syncs`, and GraphQL `Query.blueprintSyncs` / `Query.blueprintSync`. Read-only live control `list_blueprints` ran on `bex-canary` (`tea-daif693dqjvc73e7as3g`) with a run-minted API key (revoked after run); injecting a real Kubernetes/PostgreSQL/OpenBao internal fault into production is outside safe QA bounds.
- **Repro:**

  ```sh
  # In a unit test in lego/backend/internal/apps/ (e.g. blueprint_sync_page_test.go):
  # 1. Configure a Blueprint sync whose apply step returns an unclassified internal error,
  #    e.g. errors.New("Post \"http://openbao.bex-system.svc:8200/v1/secret/data/tea-1/foo\": dial tcp 10.96.0.42:8200: connect: connection refused")
  #    or a raw pgx/Kubernetes StatusError.
  # 2. Run SyncBlueprint / ApproveBlueprint (or failSync / settleStage / tracker.fail).
  #    - Synchronous response through core.WriteErr / core.MCPError / GraphQL returns "internal error".
  # 3. Call ListBlueprintSyncs (MCP list_blueprint_syncs / REST GET /v1/blueprints/{id}/syncs / GQL blueprintSyncs)
  #    and GetBlueprintSync (GQL blueprintSync) as any workspace Viewer.
  #    - Both errorMessage, actionStates[i].message, and errors[0].message return the raw internal URL/IP verbatim.
  ```

- **Expected / actual:**
  - **Expected:** Matching `core.WriteErr` (`core/http.go:371`), `core.MCPError` (`core/errors.go:371`), GraphQL error redaction (`api/server.go:2413`), `secrets/batch.go:152-158`, and `failSync`'s own contract comment (`blueprint.go:1883-1885`), every error string persisted to `blueprint_syncs.error_message` or `blueprint_syncs.action_states` must check `core.IsPublicError(err)`: public domain refusals (`ErrBadRequest`, `ErrConflict`, `ErrForbidden`, `ErrNotFound`, `*core.CodedError`, etc.) keep their message, while unclassified internal errors log their full cause server-side and persist `"internal error"` (or `"request timed out"` for deadline/timeout errors).
  - **Actual:**
    - `errMsgPtr(err)` (`blueprint.go:2918-2924`) returns `err.Error()` unconditionally for every error, persisting raw internal errors in `blueprint_syncs.error_message` on `completeAdmittedSync` (`:1732`), `failSync` (`:1897`), and `settleStage` (`:2075`).
    - `blueprintSyncActionTracker.fail` (`blueprint_sync_page.go:216`), `failEnvironment` (`:265`), and `finish` (`:306`) write raw `err.Error()` unconditionally into `t.states[i].Message`, persisted to `blueprint_syncs.action_states`.
    - `GetBlueprintSync` (`blueprint_sync_page.go:392,407,414,471-473`) and `ListBlueprintSyncs` serve both `errorMessage` and `actionStates[].message` (and project `errorMessage` into `errors[0].message` at `:471-473`) verbatim to any `RelCanView` caller.
- **Wire evidence:**
  - Live read-only control: `POST /mcp` `list_blueprints` on `bex-canary` (`rndr-id: 2a61447f-91e7-5e1e`) → `200`, confirming the deployed Blueprint service is active on pin `b2be89d550`. Fault injection of an internal OpenBao/pgx/Kubernetes failure is not performed against production; defect verified directly at `blueprint.go:1732,1897,2075,2918-2924` and `blueprint_sync_page.go:208-218,252-274,292-313,471-473`.
- **Attribution:** server (`lego/backend/internal/apps/blueprint.go`, `lego/backend/internal/apps/blueprint_sync_page.go`)
- **Root cause:**
  - `lego/backend/internal/apps/blueprint.go:2918-2924`: `errMsgPtr(err)` assigns `msg := err.Error()` without gating on `core.IsPublicError(err)`.
  - `lego/backend/internal/apps/blueprint_sync_page.go:216,265,306`: `blueprintSyncActionTracker.{fail,failEnvironment,finish}` likewise assign `Message: err.Error()` without gating on `core.IsPublicError(err)`.
  - Note: even when an internal helper wraps a public refusal or non-public cause, `core.IsPublicError(err)` is the single shared redaction boundary used by REST, GraphQL, MCP, and `secrets/batch.go:152-158`.
- **Fix:**
  - Introduce a single helper `publicBlueprintErrorMessage(err error) string` (used by `errMsgPtr` in `blueprint.go:2918` and by `blueprintSyncActionTracker.{fail,failEnvironment,finish}` in `blueprint_sync_page.go:216,265,306`):
    - If `err == nil`, return `""`.
    - If `core.IsPublicError(err)`, return `err.Error()` (preserving all validation, conflict, plan-limit, forbidden, and coded Blueprint messages).
    - Otherwise, log the real cause server-side (if not `context.Canceled`) and return `"internal error"` (or `core.RequestTimedOutMessage` when `errors.Is(err, context.DeadlineExceeded)`).
  - Keep `errMsgPtr` returning `nil` for `err == nil` and `&msg` from `publicBlueprintErrorMessage(err)` otherwise.
  - Surface impact: protects MCP `list_blueprint_syncs`, REST `GET /v1/blueprints/{id}/syncs`, and GraphQL `Query.blueprintSyncs` / `Query.blueprintSync` (`errorMessage`, `actionStates[].message`, and `errors[].message`) uniformly without changing any public validation or domain-refusal message.
- **Blast radius:** `lego/backend/internal/apps/blueprint.go`, `lego/backend/internal/apps/blueprint_sync_page.go`, and unit tests in `lego/backend/internal/apps/blueprint*_test.go`.
- **Regression checks:**
  - Unit tests verifying:
    1. Public refusals (`core.ErrBadRequest`, `core.ErrConflict`, `*core.CodedError`, `core.ErrForbidden`) continue to persist and surface their full message in `errorMessage`, `actionStates[].message`, and `errors[].message`.
    2. Unclassified internal errors (e.g., raw Kubernetes/pgx/OpenBao/network errors with internal hostnames/IPs/paths) persist `"internal error"` in `errorMessage`, `actionStates[].message`, and `errors[].message` across `completeAdmittedSync`, `failSync`, `settleStage`, and `blueprintSyncActionTracker.{fail,failEnvironment,finish}`, with zero internal string leakage.
  - `cd lego/backend && go test ./internal/apps/...` passes.
- **Unverified:** Not triggered live on production because provoking an unclassified internal OpenBao/pgx/Kubernetes error during a live Blueprint sync requires fault injection; verified directly in `blueprint.go:1732,1883-1899,2073-2077,2918-2924` and `blueprint_sync_page.go:208-218,252-274,292-313,377-475`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `errMsgPtr`, `IsPublicError`, `blueprintSyncActionTracker`, `action_states`, `actionStates`, and `CompleteBlueprintSync` — `w34-routine/245` covers stale `created` state in `GetBlueprintSync`, `w34-routine/250` covers raw UTF-8 byte slicing in `yamlSyntaxReason` / `truncateRunError`, and `w34-routine/305` covers `blueprintActionPlan` env-group diffing; zero open or closed items cover raw unredacted internal error text persisted in `blueprint_syncs.error_message` or `action_states`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff in `errMsgPtr` or `blueprintSyncActionTracker` between deployed pin `b2be89d550` / `ffa14bb9328e` and `origin/main` `c3cd2bed2d`).
- **Estimate:** ~25m
