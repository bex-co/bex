# 245 — `apps.Service.GetBlueprintSync` (`Query.blueprintSync`) reports superseded and expired (>24h) unapproved planned syncs as active `state: "created"` with `requiredManualEnvVars`, causing the dashboard sync page to poll forever and offer a broken Approve form

Why: Under Render's Blueprint contract (`w32/075`, `store/blueprint_plans.go:36-42`), a planned sync awaiting approval (`state = 'created'`) is valid only while it is the Blueprint's newest planning attempt and within the 24-hour `BlueprintPlanApprovalWindow`. `LatestBlueprintPlan` (`store/blueprint_plans.go:178-183`), `waitingPlan` (`apps/blueprint_onboarding.go:506-518`), `Query.blueprintPlannedSync`, `Query.blueprintSyncs`, and `ApproveBlueprint` all enforce that rule — hiding superseded or >24h-expired `created` rows and rejecting approval of a superseded plan with `409 BLUEPRINT_PLAN_CHANGED`. However, `apps.Service.GetBlueprintSync` (`lego/backend/internal/apps/blueprint_sync_page.go:119-175`) reads any row matching `WHERE blueprint_id = $1 AND id = $2` (`store/blueprint_plans.go:238-240`) with no superseded, expiry, or connection-epoch check. Opening the `dashboardUrl` handed out by `create_blueprint` or an earlier `plan_blueprint` after a re-plan (or >24h before the deletion sweep runs) still returns `state: "created"`, `actionStates: [{"state": "created"}]`, and `requiredManualEnvVars` — causing `BlueprintSyncPage` (`dashboard/src/features/blueprints/pages/blueprint-sync-page.tsx:152-158`) and `useBlueprintSync` (`hooks/use-blueprint-sync.ts:70-75`) to poll indefinitely (because `isSettledSyncState("created")` is `false`) and ask the user to fill secret env vars and click Approve on a plan that cannot be approved.

### `Query.blueprintSync` still serves superseded and un-swept >24h-expired `created` plans as active (`state: "created"`), contradicting `blueprintSyncs`, `blueprintPlannedSync`, and `approve_blueprint`

- **Severity:** major
- **Versions:** deployed pin `2882f094d0` (`c5cb561bc52c`, active on production during run; zero diff in `lego/backend/internal/apps/blueprint_sync_page.go` and `lego/backend/internal/store/blueprint_plans.go` vs `origin/main` `30ce76c1c0`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-28, endpoints `/mcp` (`create_blueprint`, `plan_blueprint`, `approve_blueprint`) and GraphQL (`Query.blueprintSyncs`, `Query.blueprintPlannedSync`, `Query.blueprintSync`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), disposable Blueprint `exs-dc5la96386as73dhd7qg` (never approved, 0 child resources created, deleted and verified `404` after run), run-minted all-permissions API key (revoked after run). Zero baseline resources mutated.
- **Repro:**
  ```sh
  WS=tea-daif693dqjvc73e7as3g

  # 1. Create a planned Blueprint (mints plan #1, e.g. exe-...1, state="created"):
  python3 scripts/qa-mcp.py --key-file <key.json> call create_blueprint \
    "{\"workspaceId\":\"${WS}\",\"name\":\"qa-bp-repro\",\"repo\":\"https://github.com/bex-co/bex\",\"branch\":\"main\",\"path\":\"examples/hello-go/render.yaml\"}"

  # 2. Re-plan the Blueprint (mints plan #2, e.g. exe-...2, superseding plan #1):
  python3 scripts/qa-mcp.py --key-file <key.json> call plan_blueprint \
    "{\"workspaceId\":\"${WS}\",\"blueprintId\":\"<exs-id>\"}"

  # 3. Controls: blueprintSyncs, blueprintPlannedSync, and approve_blueprint all treat plan #1 as gone/superseded:
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($id:String!){ blueprintSyncs(id:$id,limit:10){ id state } }' \
    '{"id":"<exs-id>"}'
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($id:String!){ blueprintPlannedSync(id:$id){ id state dashboardUrl } }' \
    '{"id":"<exs-id>"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call approve_blueprint \
    "{\"workspaceId\":\"${WS}\",\"blueprintId\":\"<exs-id>\",\"syncId\":\"<plan-1-id>\"}"

  # 4. Bug: Query.blueprintSync for superseded plan #1 still returns state="created" and actionStates=[{"state":"created"}]:
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($id:String!,$sid:String!){ blueprintSync(id:$id,syncId:$sid){ id state actionStates { state } requiredManualEnvVars { serviceName key } dashboardUrl } }' \
    '{"id":"<exs-id>","sid":"<plan-1-id>"}'
  ```
- **Expected / actual:**
  - **Expected:** Once a `state = 'created'` planned sync is superseded by a newer planning attempt (or exceeds `BlueprintPlanApprovalWindow` = 24 hours, or predates the current Blueprint connection), it is no longer awaiting approval and matches Render's deleted-plan contract (`404 not_found` on `Query.blueprintSync`, so `BlueprintSyncPage` renders `blueprints.syncNotFound` with a link to `/blueprints/$blueprintId/syncs` instead of polling forever and rendering `<ApproveSync>`).
  - **Actual:** After `plan_blueprint` minted `exe-dc5laf6386as73dhd7u0`, `Query.blueprintSyncs` listed only `exe-dc5laf6386as73dhd7u0`, `Query.blueprintPlannedSync` returned only `exe-dc5laf6386as73dhd7u0`, and `MCP approve_blueprint` rejected `exe-dc5la96386as73dhd7rg` with `BLUEPRINT_PLAN_CHANGED`. Yet `Query.blueprintSync(id: "exs-dc5la96386as73dhd7qg", syncId: "exe-dc5la96386as73dhd7rg")` still returned `200` with `state: "created"` and `actionStates: [{"state": "created"}]`, indistinguishable from the active plan #2.
- **Wire evidence:**
  - Control 1 `POST /graphql` `blueprintSyncs(id: "exs-dc5la96386as73dhd7qg")` (`rndr-id: 1dee51f6-8455-39cb`) → `200`, returned only `exe-dc5laf6386as73dhd7u0` (`state: "created"`), omitting superseded `exe-dc5la96386as73dhd7rg`.
  - Control 2 `POST /graphql` `blueprintPlannedSync(id: "exs-dc5la96386as73dhd7qg")` (`rndr-id: dc23cf67-3b85-7578`) → `200`, returned `id: "exe-dc5laf6386as73dhd7u0"`, `state: "created"`.
  - Control 3 `POST /mcp` `approve_blueprint` with `syncId: "exe-dc5la96386as73dhd7rg"` (`rndr-id: e33f3118-9ffd-5247`) → `isError: true`: `"BLUEPRINT_PLAN_CHANGED: sync exe-dc5la96386as73dhd7rg is no longer this Blueprint's newest plan (exe-dc5laf6386as73dhd7u0 is); review the newest plan, then approve it"`.
  - Control 4 `POST /graphql` `blueprintSync(id: "exs-dc5la96386as73dhd7qg", syncId: "exe-dc5laf6386as73dhd7u0")` (`rndr-id: 1da8fb32-18b5-e274`) → `200`, `state: "created"`, `actionStates: [{"state": "created"}]`.
  - Bug `POST /graphql` `blueprintSync(id: "exs-dc5la96386as73dhd7qg", syncId: "exe-dc5la96386as73dhd7rg")` (`rndr-id: e5c89cc6-27f0-db05`) → `200`, `state: "created"`, `actionStates: [{"state": "created"}]` (same active-plan response for the superseded plan).
- **Attribution:** server (`lego/backend/internal/apps/blueprint_sync_page.go`, `lego/backend/internal/store/blueprint_plans.go`)
- **Root cause:**
  - `lego/backend/internal/store/blueprint_plans.go:142-166` (`InsertPlannedBlueprintSync`): inserts each new `state = 'created'` row without deleting or retiring prior unapproved `state = 'created'` rows for the same Blueprint.
  - `lego/backend/internal/store/blueprint_plans.go:238-240` (`BlueprintPlannedSync`): executes `WHERE blueprint_id = $1 AND id = $2` with no `BlueprintPlanApprovalWindow` (24h) expiry guard and no `created_at >= b.created_at` guard (unlike `LatestBlueprintPlan` at `:178-183`).
  - `lego/backend/internal/apps/blueprint_sync_page.go:136-140` (`GetBlueprintSync`): returns `s.blueprintSyncDetail(b, p)` directly without verifying that a `p.State == store.BlueprintSyncStateCreated` row is still the Blueprint's active `waitingPlan(ctx, plans, b.ID, s.Now())`.
  - Downstream dashboard impact: `dashboard/src/features/blueprints/hooks/use-blueprint-sync.ts:70-75` polls continuously whenever `!isSettledSyncState(sync.state)` (so `state === "created"` polls forever), and `dashboard/src/features/blueprints/pages/blueprint-sync-page.tsx:152-158` renders `<ApproveSync required={sync.requiredManualEnvVars} ... />` whenever `sync.state === "created"`.
- **Fix:**
  - In `apps.Service.GetBlueprintSync` (`lego/backend/internal/apps/blueprint_sync_page.go:136-140`), when `p.State == store.BlueprintSyncStateCreated`, check `waiting, err := waitingPlan(ctx, plans, b.ID, s.Now())`; if `err != nil` return it, and if `waiting == nil || waiting.ID != p.ID`, return `core.NotFound("blueprint sync")` (covering superseded plans, >24h un-swept expired plans, and pre-reconnection `created` rows in one consistent check — matching `LatestBlueprintPlan`, `waitingBlueprintPlan`, and Render's 24h auto-delete contract).
  - Verify `dashboard/src/features/blueprints/pages/blueprint-sync-page.tsx:205-222` (`isNotFoundError(error)` → renders `blueprints.syncNotFound` + link to Syncs) handles the `NOT_FOUND` GraphQL response cleanly when a user opens an old plan's URL or when another tab re-plans while the page is polling (`useBlueprintSync` stops polling once `sync` clears or `NOT_FOUND` arrives — verify Apollo `errorPolicy: "all"` clears stale `data.blueprintSync` on `NOT_FOUND` rather than keeping the cached `created` object!).
  - Optionally (defense-in-depth), consider whether `DeleteExpiredBlueprintPlans` or `InsertPlannedBlueprintSync` should also prune superseded `state = 'created'` rows; note `apps/blueprint_sync_public_id_test.go:154-160` tests that a superseded `created` row is hidden from history, while `ApproveBlueprint` with `syncId: <old-plan>` still returns `409 BLUEPRINT_PLAN_CHANGED` regardless because it checks `latest.ID != ids.BlueprintSyncStorageID(planned)` without needing the old row to exist.
- **Blast radius:** `lego/backend/internal/apps/blueprint_sync_page.go`, `lego/backend/internal/apps/blueprint_sync_page_pg_test.go`, and `dashboard/src/features/blueprints/hooks/use-blueprint-sync.ts` (verify cached-data clearing on `NOT_FOUND` during polling). Settled syncs (`success`, `error`) and running syncs (`pending`, `running`) are unaffected because the check applies only when `p.State == store.BlueprintSyncStateCreated`.
- **Regression checks:**
  - Add PG/unit tests in `lego/backend/internal/apps/blueprint_sync_page_pg_test.go` covering:
    1. Creating plan #1 and then plan #2 (`PlanBlueprint`): `GetBlueprintSync(bp, plan1)` returns `ErrNotFound`, while `GetBlueprintSync(bp, plan2)` returns `state: "created"`.
    2. Creating plan #1 and advancing `svc.Now` past `store.BlueprintPlanApprovalWindow` (24h) without running `DeleteExpiredBlueprintPlans`: `GetBlueprintSync(bp, plan1)` returns `ErrNotFound`.
    3. Creating plan #1 followed by a failed plan (`state: "error"`): `GetBlueprintSync(bp, plan1)` returns `ErrNotFound` while `GetBlueprintSync(bp, failedPlan)` still returns the failed plan's errors.
    4. Approving plan #2 (`state: "success"`): `GetBlueprintSync(bp, plan2)` continues to return the settled sync detail.
  - `cd lego/backend && go test ./internal/apps -run 'Test.*BlueprintSync|TestBlueprintPlanned'` passes.
  - Post-deploy live check: create a disposable Blueprint, call `plan_blueprint` once, verify `Query.blueprintSync` returns `NOT_FOUND` for plan #1 and `state: "created"` for plan #2, then delete the Blueprint.
- **Unverified:** The 24h un-swept expiry and pre-reconnection branches were verified from source (`store/blueprint_plans.go:178-183,238-240`, `apps/blueprint_sync_page.go:136-140`); the superseded-plan branch was reproduced live against `api.bex.co` with `blueprintSyncs`, `blueprintPlannedSync`, and `approve_blueprint` controls.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `blueprintSync`, `BlueprintPlannedSync`, `GetBlueprintSync`, `BlueprintPlanApprovalWindow`, and `BLUEPRINT_PLAN_CHANGED` — `w3-routine/136` and `w3-routine/137` cover per-action failure state and UI copy/inline errors, and `w34-routine/157` covers `list_blueprint_syncs` pagination cursor scoping; zero open or closed items cover `GetBlueprintSync` returning superseded or expired `created` plans. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff vs deployed pin `c5cb561bc52c`).
- **Estimate:** ~25m
