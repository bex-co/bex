# 344 — `api.objectStorageAdmin.SetBucketPublic` omits `AuthorizeExportClass` and `OpClassMint`, allowing delegated third-party OAuth 2.1 clients (`bex.write`, zero `bex.sensitive`) to expose private customer buckets to the unauthenticated public internet

Why: `lego/backend/internal/api/scope_matrix_overrides.go:111-114` classifies `REST GET /v1/objects/{ownerId}/{region}/{key...}` as `core.OpClassSensitive` (`bex.sensitive`) because presigned object downloads hand over customer bytes, and `:54-57` classifies S3 access-key creation and revocation as `core.OpClassMint`. Yet `api.objectStorageAdmin.SetBucketPublic` (`lego/backend/internal/api/object_storage_admin.go:317-333`) calls only `AuthorizeWorkspaceTargetAs(..., core.RelCanManage, ...)` (`:321`) with neither `AuthorizeExportClass` nor `RelCanViewSensitive`, and `lego/backend/internal/api/scope_matrix_ops.go:214,1170` leaves both `GQL Mutation.setObjectBucketPublic` and `REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public` at `core.OpClassWrite` (`bex.write`) — allowing a delegated third-party OAuth 2.1 token holding only `bex.write` (explicitly denied `bex.sensitive` and `OpClassMint`) consented by a workspace Admin to flip any private workspace bucket to `public: true`, download every object anonymously over HTTPS at `https://pub-<bucket-id>.onbex.co/<key>`, and optionally flip it back to private.

### Delegated third-party OAuth 2.1 (`bex.write`, zero `bex.sensitive`) clients can publish private Object Storage buckets to the public internet and bypass `OpClassSensitive` object-read gating across REST and GraphQL

- **Severity:** blocker
- **Versions:** deployed pin `91246ed09d` (`9765d92f31df`, active on production during run; zero diff in `lego/backend/internal/api/object_storage_admin.go`, `scope_matrix_overrides.go`, and `scope_matrix_ops.go` vs `origin/main` `91246ed09d`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-12-01, endpoints `REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public` and `GraphQL Mutation.setObjectBucketPublic` (with read-only controls on `GET /v1/object-storage/{ownerId}/buckets/{bucket}{,/public}` and `GraphQL Query.objectBucket`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (revoked after run). Zero buckets created or modified.
- **Repro:**
  ```sh
  WS=tea-daif693dqjvc73e7as3g

  # 1. Read-only live controls confirming Object Storage and public bucket hosting
  #    are live in production on bex-canary (bucket currently private):
  python3 scripts/qa-mcp.py --key-file <key.json> rest GET \
    "/v1/object-storage/${WS}/buckets/render-oregon"
  python3 scripts/qa-mcp.py --key-file <key.json> rest GET \
    "/v1/object-storage/${WS}/buckets/render-oregon/public"
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($o:String!,$n:String!){ objectBucket(ownerId:$o, name:$n){ id name region public publicHost } }' \
    "{\"o\":\"${WS}\",\"n\":\"render-oregon\"}"

  # 2. Inspect scope_matrix_ops.go, scope_matrix_overrides.go, and object_storage_admin.go:
  grep -n "setObjectBucketPublic\|/buckets/{bucket}/public\|/v1/objects/" \
    lego/backend/internal/api/scope_matrix_ops.go \
    lego/backend/internal/api/scope_matrix_overrides.go
  sed -n '314,334p' lego/backend/internal/api/object_storage_admin.go

  # 3. With a delegated third-party OAuth 2.1 token holding ONLY bex.write (no bex.sensitive):
  #    - Control: GET /v1/objects/<ws>/oregon/<key>
  #      -> refused at requireScopeClass (OpClassSensitive -> 403 insufficient_scope).
  #    - Bypass: PUT /v1/object-storage/<ws>/buckets/render-oregon/public {"enabled": true}
  #              or GraphQL Mutation.setObjectBucketPublic(ownerId: <ws>, name: "render-oregon", enabled: true)
  #      -> PASSES requireScopeClass (classifiedOps maps both to OpClassWrite -> bex.write)
  #      -> PASSES SetBucketPublic (AuthorizeWorkspaceTargetAs checks RelCanManage -> ScopeWrite,
  #         with zero AuthorizeExportClass check)
  #      -> exposes every object in the private bucket at https://pub-<bucket-id>.onbex.co/<key>
  #         for unauthenticated HTTPS download (complete bex.sensitive bypass).
  ```
- **Expected / actual:**
  - **Expected:** Matching `webhooks.Service.Create` / repoint (`AuthorizeExportClass` + `OpClassMint`, durable external export of workspace data), `objectStorageAdmin.{CreateAccessKey,RevokeAccessKey}` (`scope_matrix_overrides.go:54-57`, `OpClassMint`), `w34-routine/275` (`sandbox` credential domain repoint), and `docs/ADR112` D4/D6, publishing or unpublishing a workspace Object Storage bucket (`SetBucketPublic`) must enforce `a.base.AuthorizeExportClass(ctx)` and be classified `core.OpClassMint` in `scope_matrix_overrides.go` / `scope_matrix_ops.go` (preserving direct human sessions, first-party platform CLI/OAuth clients, and attributed Admin API keys with the required grant, while refusing delegated third-party OAuth 2.1 `bex.write` tokens with `403 FORBIDDEN`).
  - **Actual:** `objectStorageAdmin.SetBucketPublic` (`lego/backend/internal/api/object_storage_admin.go:317-333`) never calls `AuthorizeExportClass`, and `lego/backend/internal/api/scope_matrix_ops.go:214,1170` classifies both `GQL Mutation.setObjectBucketPublic` and `REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public` as `core.OpClassWrite` (omitted from `scope_matrix_overrides.go`). Any delegated third-party OAuth 2.1 client consented only for `bex.write` by a workspace Admin can make any private bucket public on the internet, read all customer objects anonymously via `publicHost`, and completely bypass `OpClassSensitive` (`bex.sensitive`) on `GET /v1/objects/{ownerId}/{region}/{key...}`.
- **Wire evidence:**
  - Live read-only controls on deployed pin `9765d92f31df` in `bex-canary` (`tea-daif693dqjvc73e7as3g`):
    - `GET https://api.bex.co/v1/object-storage/tea-daif693dqjvc73e7as3g/buckets/render-oregon` (`rndr-id: 5329f1d2-df84-b78f`) → `200`, `{"id":"obk-dbt5vmdp70ac73bdmv30","name":"render-oregon","region":"oregon","system":true,"public":false,"publicHost":"pub-dbt5vmdp70ac73bdmv30.onbex.co","objects":0,"bytes":0,...}`.
    - `GET https://api.bex.co/v1/object-storage/tea-daif693dqjvc73e7as3g/buckets/render-oregon/public` (`rndr-id: e9efda1d-3b24-5304`) → `200`, `{"public":false,"host":"pub-dbt5vmdp70ac73bdmv30.onbex.co"}`.
    - `POST https://api.bex.co/graphql` `Query.objectBucket` (`rndr-id: 0b73ead3-98dd-5cff`) → `200`, `{"data":{"objectBucket":{"id":"obk-dbt5vmdp70ac73bdmv30","name":"render-oregon","public":false,"publicHost":"pub-dbt5vmdp70ac73bdmv30.onbex.co","region":"oregon"}}}`.
    - `GET https://api.bex.co/v1/object-storage/tea-daif693dqjvc73e7as3g/buckets/nonexistent-qa-bucket` (`rndr-id: ab2dc74c-2c68-2c53`) → `404`, `{"code":"BUCKET_NOT_FOUND","id":"not_found","message":"bucket not found"}`.
- **Attribution:** server (`lego/backend/internal/api`)
- **Root cause:**
  - `lego/backend/internal/api/object_storage_admin.go:317-333` (`SetBucketPublic`): authorizes via `a.base.AuthorizeWorkspaceTargetAs(ctx, objectstorage.AuditVerbSetBucketPublic, core.RelCanManage, ownerID, core.BucketTarget(name))` (`:321`) and calls `a.svc.SetPublic` (`:329`) without ever calling `a.base.AuthorizeExportClass(ctx)`.
  - `lego/backend/internal/api/scope_matrix_overrides.go:54-57`: overrides `createObjectAccessKey` and `revokeObjectAccessKey` (REST and GraphQL) to `core.OpClassMint`, but omits `"REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public"` and `"GQL Mutation.setObjectBucketPublic"`, leaving both at `core.OpClassWrite` in `lego/backend/internal/api/scope_matrix_ops.go:214,1170`.
- **Fix:**
  - In `lego/backend/internal/api/object_storage_admin.go:317-333` (`SetBucketPublic`), add `if err := a.base.AuthorizeExportClass(ctx); err != nil { return bucketPublicWire{}, err }` (coordinating with `w34-routine/150` for `WithDeferredAllowedWriteAudit` + `KeyWorkspaceSettingsManage` and `w34-routine/214` for `AuthorizeFreshOn`).
  - Add both operations to `scopeClassOverrides` in `lego/backend/internal/api/scope_matrix_overrides.go` as `core.OpClassMint`, regenerate `lego/backend/internal/api/scope_matrix_ops.go`, and pin them in `lego/backend/internal/api/scope_matrix_guard_test.go`:
    - `"REST PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public": core.OpClassMint`
    - `"GQL Mutation.setObjectBucketPublic": core.OpClassMint`
  - Surface impact: protects both REST (`PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public`) and GraphQL (`Mutation.setObjectBucketPublic`) uniformly, preserving direct browser sessions, first-party platform CLI/OAuth clients (`bex s3`), and attributed Admin API keys while refusing delegated third-party OAuth 2.1 `bex.write` tokens.
- **Blast radius:** `lego/backend/internal/api/object_storage_admin.go`, `lego/backend/internal/api/scope_matrix_overrides.go`, `lego/backend/internal/api/scope_matrix_ops.go`, `lego/backend/internal/api/scope_matrix_guard_test.go`, and tests in `lego/backend/internal/api/object_storage_admin_test.go` / `scope_matrix_enforcement_test.go`.
- **Regression checks:**
  - Unit tests in `lego/backend/internal/api/object_storage_admin_test.go` and `scope_matrix_enforcement_test.go` verifying:
    1. A delegated third-party OAuth 2.1 `bex.write` (or even `bex.write bex.sensitive`) non-platform token is refused with `403 FORBIDDEN` on both `PUT /v1/object-storage/{ownerId}/buckets/{bucket}/public` and `GQL Mutation.setObjectBucketPublic` without mutating bucket publicity.
    2. Direct human sessions, first-party platform CLI/OAuth clients, and attributed Admin API keys continue to succeed; unattributed legacy API keys are refused.
  - Scope-matrix guard test asserting both operations are `core.OpClassMint`.
  - `cd lego/backend && go test ./internal/api/... ./internal/objectstorage/...` and `cd lego/operator && make lint` pass.
- **Unverified:** Direct live replay with a delegated third-party OAuth 2.1 `bex.write` token was not executed because `qa-mcp.py` uses API keys and Hydra DCR is currently broken (`w34-routine/543`), and `render-oregon` was not mutated to `public: true` on `bex-canary`; live read-only REST and GraphQL controls proved Object Storage and `pub-<bucket-id>.onbex.co` public bucket hosting are active in production, and the missing `AuthorizeExportClass` and `OpClassMint` gates are verified directly in `object_storage_admin.go:317-333`, `scope_matrix_overrides.go`, and `scope_matrix_ops.go:214,1170`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `SetBucketPublic`, `setObjectBucketPublic`, `objectStorageAdmin`, `AuthorizeExportClass`, and `OpClassMint` — `w34-routine/150` covers scoped API-key `KeyObjectsManage` vs `KeyWorkspaceSettingsManage` and missing `WithDeferredAllowedWriteAudit`, `w34-routine/214` covers missing `AuthorizeFreshOn`, and `w34-routine/270`–`277` cover other packages without touching object storage; zero open or closed items cover missing `AuthorizeExportClass` / `OpClassMint` on `SetBucketPublic`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff between deployed pin `9765d92f31df` and `origin/main` `91246ed09d`).
- **Estimate:** ~25m
