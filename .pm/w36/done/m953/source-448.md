# 448 — `apps.Service.ApproveBlueprint` (`BLUEPRINT_PLAN_CHANGED`) echoes arbitrary untrusted `syncId` values verbatim in the error message and `params.reviewedSyncId` across MCP, REST, and GraphQL (missed sibling of `w34-routine/439`)

Why: `apps.Service.ApproveBlueprint` ([lego/backend/internal/apps/blueprint_onboarding.go:629-634](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L629-L634)) checks whether the caller-supplied `syncId` (`planned`) matches the Blueprint's newest waiting plan, passes it through `ids.BlueprintSyncPublicID(planned)` (which returns any non-`bsr-` string verbatim), and interpolates the raw untrusted string into both the error message (`fmt.Sprintf("sync %s is no longer this Blueprint's newest plan (%s is)...", reviewed, syncID)`) and `params["reviewedSyncId"]` (REST `params.reviewedSyncId`, GraphQL `extensions.reviewedSyncId`). Because `approve_blueprint` also carries secret `manualEnvVars`, an agent or caller that misplaces a secret, token, or prompt-injection string into `syncId` gets that arbitrary untrusted value echoed verbatim across MCP `approve_blueprint` (a shared Render MCP tool), REST `POST /v1/blueprints/{id}/approve`, and GraphQL `Mutation.approveBlueprint` — violating the same non-echo invariant `TestMCPArgumentErrorsNeverEchoTheValue` enforces and missed by sibling `w34-routine/439` (which covered `BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN` in the same function/file).

### `ApproveBlueprint` (`BLUEPRINT_PLAN_CHANGED`) echoes arbitrary untrusted `syncId` strings verbatim across MCP, REST, and GraphQL

- **Severity:** minor
- **Versions:** deployed pin `d5e9a3e0f3` (image SHA `818bc30a9576`, active on production during run; zero diff in `lego/backend/internal/apps/blueprint_onboarding.go` vs `origin/main` `85eaa44789`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@e67b4a073655e91c6635d77e47c46dff7dfd0bec`
- **Context:** 2026-12-03, endpoints `POST /mcp` (`approve_blueprint`), REST `POST /v1/blueprints/{id}/approve`, and `POST /graphql` (`Mutation.approveBlueprint`) at `https://api.bex.co`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (revoked after run), disposable planned Blueprint `exs-dc8vetqvhsas73d4fd6g` (`qa-20261203-a7f3c9-bp`, created from `examples/hello-go/render.yaml` with `existingResources: "create_new"`, `autoSync: false`, newest plan `exe-dc8vfbfsch0s73918ns0`, never applied; disconnected and verified `404` after run). Zero baseline resources modified.
- **Repro:**

  ```sh
  # 1. MCP approve_blueprint echoes arbitrary syncId verbatim:
  python3 scripts/qa-mcp.py --key-file <key.json> call approve_blueprint \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","blueprintId":"<bp-id>","syncId":"SECRET_SYNC_SENTINEL"}'

  # 2. REST POST /v1/blueprints/{id}/approve echoes arbitrary syncId in error, message, and params.reviewedSyncId:
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST \
    '/v1/blueprints/<bp-id>/approve?ownerId=tea-daif693dqjvc73e7as3g' \
    '{"syncId":"SECRET_SYNC_SENTINEL"}'

  # 3. GraphQL Mutation.approveBlueprint echoes arbitrary syncId in message and extensions.reviewedSyncId:
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'mutation($id:String!,$ownerId:String,$syncId:String){approveBlueprint(id:$id,ownerId:$ownerId,syncId:$syncId){id state}}' \
    '{"id":"<bp-id>","ownerId":"tea-daif693dqjvc73e7as3g","syncId":"SECRET_SYNC_SENTINEL"}'
  ```

- **Expected / actual:**
  - **Expected:** Matching `TestMCPArgumentErrorsNeverEchoTheValue` and siblings `w34-routine/439` and `w34-routine/446`, `BLUEPRINT_PLAN_CHANGED` should report the server-owned newest plan ID (`syncId`) without echoing an arbitrary unvalidated caller `syncId` string in the error message or `params` (or only include `reviewedSyncId` if it matches a valid sync ID format / stored sync ID belonging to the Blueprint).
  - **Actual:** All three surfaces returned `BLUEPRINT_PLAN_CHANGED` echoing `"SECRET_SYNC_SENTINEL"` verbatim in the error message, and REST/GraphQL also echoed it verbatim in `params.reviewedSyncId` / `extensions.reviewedSyncId`.
- **Wire evidence:**
  - `POST /mcp` `approve_blueprint` (`rndr-id: 37239530-ccd0-3d45`) → `200`, `isError: true`: `"BLUEPRINT_PLAN_CHANGED: sync SECRET_SYNC_SENTINEL is no longer this Blueprint's newest plan (exe-dc8vfbfsch0s73918ns0 is); review the newest plan, then approve it"`
  - `POST /v1/blueprints/exs-dc8vetqvhsas73d4fd6g/approve?ownerId=tea-daif693dqjvc73e7as3g` (`rndr-id: 71804938-8a1d-2293`) → `409`: `{"error":"sync SECRET_SYNC_SENTINEL is no longer this Blueprint's newest plan (exe-dc8vfbfsch0s73918ns0 is); review the newest plan, then approve it","id":"conflict","message":"...","params":{"reviewedSyncId":"SECRET_SYNC_SENTINEL","syncId":"exe-dc8vfbfsch0s73918ns0"}}`
  - `POST /graphql` `Mutation.approveBlueprint` (`rndr-id: 4bf497eb-3def-57a8`) → `200`, `errors[0]`: `{"message":"sync SECRET_SYNC_SENTINEL is no longer this Blueprint's newest plan (exe-dc8vfbfsch0s73918ns0 is); review the newest plan, then approve it","extensions":{"code":"BLUEPRINT_PLAN_CHANGED","reviewedSyncId":"SECRET_SYNC_SENTINEL","syncId":"exe-dc8vfbfsch0s73918ns0"}}`
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - [lego/backend/internal/apps/blueprint_onboarding.go:629-634](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L629-L634):
    ```go
    if planned = strings.TrimSpace(planned); planned != "" && ids.BlueprintSyncStorageID(planned) != latest.ID {
        reviewed := ids.BlueprintSyncPublicID(planned)
        return ApprovedSync{}, core.NewConflictError("BLUEPRINT_PLAN_CHANGED",
            fmt.Sprintf("sync %s is no longer this Blueprint's newest plan (%s is); review the newest plan, then approve it", reviewed, syncID),
            map[string]any{"syncId": syncID, "reviewedSyncId": reviewed})
    }
    ```
  - `ids.BlueprintSyncPublicID` only rewrites a `bsr-` prefix to `exe-` and passes any other arbitrary string through unchanged, so untrusted caller input flows straight into both the message and `params["reviewedSyncId"]`.
- **Fix:**
  - In [lego/backend/internal/apps/blueprint_onboarding.go:629-634](../../../../lego/backend/internal/apps/blueprint_onboarding.go#L629-L634), keep `syncId` (the server-owned newest waiting plan ID) and drop raw caller-input reflection — e.g.:
    - Return `core.NewConflictError("BLUEPRINT_PLAN_CHANGED", fmt.Sprintf("the reviewed sync is no longer this Blueprint's newest plan (%s is); review the newest plan, then approve it", syncID), map[string]any{"syncId": syncID})` (or if dashboard/CLI callers read `reviewedSyncId` for legitimate superseded sync IDs, validate `planned` against a strict `ids.BlueprintSync` / stored sync check first and omit `reviewedSyncId` / use a value-free message whenever it is not a real sync ID of this Blueprint).
  - Check whether any dashboard or CLI consumer reads `params.reviewedSyncId` (`git grep reviewedSyncId`).
  - Surface impact: fixes MCP `approve_blueprint`, REST `POST /v1/blueprints/{id}/approve`, and GraphQL `Mutation.approveBlueprint` through the single shared `Service.ApproveBlueprint`.
- **Blast radius:** `lego/backend/internal/apps/blueprint_onboarding.go` and tests in `lego/backend/internal/apps/` asserting `BLUEPRINT_PLAN_CHANGED` wording or `reviewedSyncId`.
- **Regression checks:**
  - Unit tests in `lego/backend/internal/apps/` passing `"SECRET_SYNC_CANARY"` as `syncId` to `ApproveBlueprint` (and through MCP `approve_blueprint`, REST `/approve`, GraphQL `approveBlueprint`), asserting `409 BLUEPRINT_PLAN_CHANGED`, `params["syncId"] == latestSyncID`, and zero occurrence of `"SECRET_SYNC_CANARY"` in the error message or `params`/`extensions`.
  - `cd lego/backend && go test ./internal/apps/... ./internal/api -run TestMCPArgumentErrorsNeverEchoTheValue` and `cd lego/operator && make lint`.
- **Unverified:** None — all three surfaces (MCP, REST, GraphQL) were reproduced live against the shared `Service.ApproveBlueprint`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `BLUEPRINT_PLAN_CHANGED`, `reviewedSyncId`, and `BlueprintSyncPublicID`: `w34-routine/439` covers only `BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN` (`approvalEnvVarValues`) in the same file, and `w34-routine/245` covers `GetBlueprintSync` showing superseded/expired `created` rows; zero items cover `BLUEPRINT_PLAN_CHANGED` echoing arbitrary `syncId`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff in `lego/backend/internal/apps/blueprint_onboarding.go` between deployed pin `818bc30a9576` and `origin/main` `85eaa44789`).
- **Estimate:** ~15m
