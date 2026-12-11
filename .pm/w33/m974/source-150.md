# 150 — Scoped `objects: read_write` API keys bypass `workspaces: read_write` on Admin-only `SetBucketPublic` (REST & GraphQL), and `SetBucketPublic` records `"status": "success"` audit rows on `404 BUCKET_NOT_FOUND`

Why: `objectStorageAdmin.SetBucketPublic` (`lego/backend/internal/api/object_storage_admin.go:317-333`) enforces Admin-only `core.RelCanManage` because publishing private customer data to the public internet requires a workspace Admin, yet `lego/backend/internal/api/key_permission_ops.go:55,63` maps both REST `PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public` and GraphQL `Mutation.setObjectBucketPublic` solely to Developer-level `core.KeyObjectsManage` (`objects: read_write`, `"Upload and delete objects"`) — and `SetBucketPublic` calls `AuthorizeWorkspaceTargetAs` without `core.WithDeferredAllowedWriteAudit`, writing bogus `"status": "success"` audit rows even on `404 BUCKET_NOT_FOUND`.

### Scoped `objects: read_write` API keys bypass Admin key-permission gates on `SetBucketPublic` and emit false `"success"` audit logs on 404

- **Severity:** blocker
- **Versions:** deployed pin `9c76d4ae72` (`6ba91ca5b72f`, active on production during run; only unrelated database-upgrade lines changed in `key_permission_ops.go` and zero diff in `object_storage_admin.go` vs `origin/main` `f511677827`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-27, endpoints REST `PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public` and GraphQL `Mutation.setObjectBucketPublic` (verified alongside MCP `update_billing_info` control and `GET /v1/owners/{ownerId}/audit-logs`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted scoped API key holding **only** `objects: read_write` (zero `workspaces` grant; revoked after run). Zero buckets created or modified.
- **Repro:**

  ```sh
  # 1. Mint a scoped API key with ONLY objects: read_write (no workspaces grant).
  # Control: confirm workspace-admin writes are denied:
  python3 scripts/qa-mcp.py --key-file <objects-rw-key.json> call update_billing_info \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","companyName":"ShouldFail"}'
  # -> isError: true ("api_key_permission_denied: ... Update workspace settings, plan, and billing")

  # 2. Call REST SetBucketPublic with the objects: read_write-only key:
  python3 scripts/qa-mcp.py --key-file <objects-rw-key.json> rest PUT \
    '/v1/object-storage/tea-daif693dqjvc73e7as3g/buckets/qa-nonexistent/public' \
    '{"enabled":true}'
  # -> 404 BUCKET_NOT_FOUND (bypassed key-permission & Admin gates!)

  # 3. Call GraphQL setObjectBucketPublic with the same key:
  python3 scripts/qa-mcp.py --key-file <objects-rw-key.json> graphql \
    'mutation($o:String!,$n:String!){ setObjectBucketPublic(ownerId:$o,name:$n,enabled:true){ name public } }' \
    '{"o":"tea-daif693dqjvc73e7as3g","n":"qa-nonexistent"}'
  # -> BUCKET_NOT_FOUND (bypassed key-permission & Admin gates!)

  # 4. Inspect workspace audit logs:
  python3 scripts/qa-mcp.py --key-file <all-key.json> rest GET \
    '/v1/owners/tea-daif693dqjvc73e7as3g/audit-logs?limit=10'
  # -> both failed 404 calls recorded event="objectstorage.SetBucketPublic" with status="success"
  ```

- **Expected / actual:**
  - **Expected:**
    1. `PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public` and `Mutation.setObjectBucketPublic` must require Admin-level `core.KeyWorkspaceSettingsManage` (`workspaces: read_write`, matching `RelCanManage`) — an `objects: read_write`-only key (`"Upload and delete objects"`, Developer role) must fail before hitting the service with `403 api_key_permission_denied`.
    2. When `SetBucketPublic` fails (`404 BUCKET_NOT_FOUND` or `SetPublic` error), it must NOT write an `"objectstorage.SetBucketPublic"` audit row with `"status": "success"`.
  - **Actual:**
    1. Both REST and GraphQL pass the API-key permission check on an admin-minted `objects: read_write`-only key and inherit the creator's `RelCanManage` via OpenFGA, allowing an object-upload/delete key to flip any private customer bucket to public read on the internet (on a nonexistent bucket, both reach `BUCKET_NOT_FOUND` instead of `api_key_permission_denied`).
    2. Both `404 BUCKET_NOT_FOUND` failures write `"event": "objectstorage.SetBucketPublic", "status": "success"` rows into the workspace audit log.
- **Wire evidence:**
  - Control: `POST /mcp` `update_billing_info` (`rndr-id: 77055207-2e2d-7fee`) → `200`, `isError: true`, `"api_key_permission_denied: this API key is not granted the permission this request needs: Update workspace settings, plan, and billing"`.
  - REST bypass: `PUT /v1/object-storage/tea-daif693dqjvc73e7as3g/buckets/qa-2ecca4-nope/public` `{"enabled":true}` (`rndr-id: b9bd21a0-e68f-f4f2`) → `404` `{"code":"BUCKET_NOT_FOUND","message":"bucket not found"}` → recorded audit entry `aud-dc4jgnq3u9qc73carlsg` (`"event": "objectstorage.SetBucketPublic"`, `"status": "success"`, `"target": "qa-2ecca4-nope"`).
  - GraphQL bypass: `POST /graphql` `setObjectBucketPublic(ownerId: "tea-daif693dqjvc73e7as3g", name: "qa-2ecca4-nope", enabled: true)` (`rndr-id: 0f2e7deb-7e1b-e7f8`) → GraphQL error `BUCKET_NOT_FOUND` → recorded audit entry `aud-dc4jgnuiskfc73d4gt30` (`"event": "objectstorage.SetBucketPublic"`, `"status": "success"`, `"target": "qa-2ecca4-nope"`).
- **Attribution:** server (`lego/backend/internal/api/key_permission_ops.go` + `lego/backend/internal/api/object_storage_admin.go`)
- **Root cause:**
  - `lego/backend/internal/api/object_storage_admin.go:321` explicitly guards `SetBucketPublic` with `core.RelCanManage` (comment: *"Publishing customer data needs the workspace's admin (can_manage)"*).
  - Yet `lego/backend/internal/api/key_permission_ops.go:55` (`GQL Mutation.setObjectBucketPublic`) and `:63` (`REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public`) require only `{core.KeyObjectsManage}`, which `lego/backend/internal/core/keygrant.go:229,347` defines as `"Upload and delete objects"` under Developer-level `objects: read_write` (`rels(RelCanViewSensitive, RelCanCreate)`).
  - Furthermore, `object_storage_admin.go:321` invokes `a.base.AuthorizeWorkspaceTargetAs` without `core.WithDeferredAllowedWriteAudit(ctx)`, so `AuthorizeWorkspaceTargetAs` commits an `"status": "success"` audit row before `a.svc.GetBucket` (`:325`) or `a.svc.SetPublic` (`:329`) runs.
- **Fix:**
  - Change `lego/backend/internal/api/key_permission_ops.go:55,63` to require `core.KeyWorkspaceSettingsManage` (either `{core.KeyObjectsManage, core.KeyWorkspaceSettingsManage}` or `{core.KeyWorkspaceSettingsManage}`, matching other workspace-Admin mutations).
  - In `lego/backend/internal/api/object_storage_admin.go:317-333`, wrap `ctx` with `core.WithDeferredAllowedWriteAudit(ctx)` before `AuthorizeWorkspaceTargetAs` and call `a.base.RecordAllowedWrite(...)` only after `a.svc.SetPublic` succeeds. (Audit sibling write methods in `object_storage_admin.go`, e.g. `RevokeAccessKey` at `:262`, for the same missing deferred-audit pattern while in the file.)
- **Blast radius:** `lego/backend/internal/api/key_permission_ops.go`, `lego/backend/internal/api/object_storage_admin.go`, and scoped-key / object-storage admin tests in `lego/backend/internal/api/`.
- **Regression checks:**
  - Unit/integration test: an admin-minted `objects: read_write`-only key receives `403 api_key_permission_denied` on both `PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public` and GraphQL `setObjectBucketPublic`, and writes zero `objectstorage.SetBucketPublic` `"success"` audit rows.
  - Unit/integration test: calling `SetBucketPublic` on a nonexistent bucket with an authorized key returns `BUCKET_NOT_FOUND` and writes zero `"status": "success"` audit rows.
  - `cd lego/backend && go test ./internal/api/...` passes.
  - Post-deploy live check: repeat the `objects: read_write`-only key call on REST and GraphQL and confirm `api_key_permission_denied`.
- **Unverified:** Tested against a nonexistent bucket name (`qa-2ecca4-nope`) rather than publishing a live bucket, which is sufficient to prove both the key-permission/Admin gate bypass (request reached `a.svc.GetBucket` → `404 BUCKET_NOT_FOUND` instead of `403 api_key_permission_denied`) and the bogus `"status": "success"` audit log entries (`aud-dc4jgnq3u9qc73carlsg`, `aud-dc4jgnuiskfc73d4gt30`).
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `SetBucketPublic`, `setObjectBucketPublic`, and `KeyObjectsManage` — zero hits. Not in `.pm/DO_NOT_DO.md`. Not deploy lag (`6ba91ca5b72f..f511677827` touched only unrelated Postgres upgrade lines in `key_permission_ops.go` and zero lines in `object_storage_admin.go`).
- **Estimate:** ~30m

## Scope note (2026-12-10)

The audit-log slice of this note (an allowed-write row recorded as `"status": "success"` before a guard that can still refuse the write, or recorded twice or for a read) is now owned by [`w37/m947`](../../w37/blocked/m947/README.md). That milestone holds every allowed-write row until its write lands, on every surface, by construction (`lego/backend/internal/core/base.go:1073`), with a guard test over every affected verb. Remaining open here: the scoped `objects: read_write` key bypassing `workspaces: read_write` on `SetBucketPublic`.

**Audit-log slice shipped 2026-12-10 in `70f21bdb8f` ([`w37/m947`](../../w37/blocked/m947/README.md)):** this note's refused writes leave no `success` row on any surface (`core.HeldWrites`). The rest stays open here, as the 2026-12-10 scope note says.
