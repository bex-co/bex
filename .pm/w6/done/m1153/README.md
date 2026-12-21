# w6 · m1153 — Render's SDKs at Python 1.15.0 and TypeScript 1.16.0 drive bex unmodified: sandbox errors carry the request id, Retry-After and RateLimit, and a new sandbox answers `connectHost`

**Worker:** worker6 **Goal:** the Render SDK releases of 2026-12-14 (Python `1.15.0`, TypeScript `1.16.0`) work against bex as they work against Render: their new sandbox error fields are filled, their warm-up of the sandbox's connect host runs, and the REST methods they add answer. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Pin the SDKs at Python 1.15.0 and TypeScript 1.16.0, and re-pin Render's OpenAPI of 2026-12-14 (round 14) with each change it makes — **DONE** | 1h15m | w6/297, w6/298, w6/299, w6/300 |
| [t002](done/t002.md) | Every sandbox error response carries `Rndr-Id`, and a refused one `Retry-After` and `RateLimit-*`, as the SDKs now read them — **DONE** | 45m | t001 |
| [t003](done/t003.md) | A sandbox's create and get answer `connectHost`, and that host answers `GET /warmup` — **DONE** | 45m | t001 |
| [t004](done/t004.md) | The REST methods the SDKs add answer on bex — **DONE** | 30m | t001 |
| [t005](done/t005.md) | Walk both SDKs at their new versions on production — **DONE** | 1h | t002, t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

## Definition of done

- `scripts/render-sdk-compat.sh` names Python `1.15.0` and TypeScript `1.16.0` and passes, and `scripts/render-schema-drift.sh` reports no REST operation drift and no SDK release drift.
- On production, in `bex-canary` (disposable sandboxes), both SDKs' walks pass every step, and the record is in t005:
  - a refused sandbox call (a 404 and a 429) gives a non-empty `request_id`/`requestId`, and the 429 gives `retry_after`/`retryAfter` and `rate_limit`/`rateLimit`;
  - `sandboxes.create()` returns a sandbox whose `connectHost` is the host of the URIs bex's connect endpoints return, the SDK's `GET https://<connectHost>/warmup` gets a 2xx, and the first `exec()` succeeds;
  - `link_services_to_build_source`, the seven Postgres metrics methods, `password_encryption` (read and PATCH) and `minor_version` answer.
- REST, GraphQL and MCP agree on `connectHost`, and ADR018 records the new fields and the round-14 pin.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-14 (Render's official clients at their 2026-12-14 releases), item 1. The user had it verified against `origin/main` `20761f1827` and filed it ("verify if they are valid, if yes, then /pm them to w6"). Verification reshaped it; see **Correction** below.
  - **Render:** release notes of `render-oss/sdk` `python/v1.15.0` and `typescript/v1.16.0` (2026-12-14, commits `ed0bc1a` #641, `ede1be7` #806, `cd5fd87` #820, `1f8af44` #826):
    - `ClientError` and `ServerError` have `request_id`, `retry_after` and `rate_limit` (TypeScript `requestId`, `retryAfter`, `rateLimit`), read from `render-request-id` (or `Rndr-ID`), `Retry-After` and `RateLimit-*`;
    - the sandbox detail response has `connectHost`, "The host that the connect endpoints return for future operations" (example `sbx-….oregon.sandbox.onrender.com`). After `create()` the SDKs send `GET https://<connectHost>/warmup` in the background and swallow any failure (`python/render/sandbox/_warmup.py`, `typescript/src/sandboxes/index.ts`). Render's public OpenAPI (read 2026-12-14) does not list `connectHost` yet; only the SDKs' generated models do;
    - generated REST methods: `link_services_to_build_source`, `get_postgres_database_size`, `get_postgres_load`, `get_postgres_replication_slot_active`, `get_postgres_replication_slot_lag`, `get_postgres_replication_slot_retained_wal`, `get_postgres_transaction_id_exhaustion`, `get_postgres_transaction_id_exhaustion_limit`, and `minor_version` and `password_encryption` on `Postgres`.
  - **Render's OpenAPI:** `render-schema-drift.sh` on 2026-12-14 reported four operations added upstream, `GET /sandboxes/{sandboxId}/ports`, and `GET`, `PUT` and `DELETE /sandboxes/{sandboxId}/ports/{port}`, which bex has served since w22/m939. Its "schema drift" on `POST /sandboxes/{sandboxId}/files/{operation}/token` and `…/runs/{operation}/token` is only a `$ref` moved to the new ports path's parameter.
  - **bex at `20761f1827`:** `scripts/render-sdk-compat.sh:83-84` pins `1.14.0` and `1.15.0`. The sandbox read in `lego/backend/internal/sandbox/models.go` has no `connectHost`. `connectStreamURI` (`lego/backend/internal/sandbox/connect.go:191`) builds the connect URI on the public API origin. No route answers `/warmup`. bex-api already has `Rndr-Id` (`api/auth.go:473`), `core.SetRateLimitHeaders` and the Postgres metrics routes (`metrics/rest.go`), and `postgres/password_encryption.go`.
  - **Correction from verification:** the proposal said the first `exec()` might break on a connection opened while the sandbox starts. It cannot: the SDKs warm up only when `connectHost` is present and swallow any failure. With no `connectHost` the warm-up is simply skipped, so the gap is the missing field and route, not a broken exec.
- **Amended 2026-12-14 (`/pm them to w6`, from `/pm-brainstorm one aspect of render parity to w6`, Render's REST contract of 2026-12-14, item 5):** the OpenAPI round 14 is more than the four ports operations and a moved `$ref`. Resolved, 14 of the 22 changed operations change behaviour. [w6/297](../297.md), [w6/298](../298.md), [w6/299](../299.md) and [w6/300](../300.md) match four of them before t001 re-pins. t001 itself answers the disk snapshot list with 200, retires the PostgreSQL 19 allowlist entry and updates w22/096's gate, so its estimate moves from 40m to 1h15m and it depends on the four notes.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR104](../../../../docs/ADR104-sandbox-render-parity.md) ("the unmodified Render SDK drives bex sandboxes"); the `sandboxes-sdk-python` and `sandboxes-sdk-typescript` rows of [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md).
- **Expected outcome:** a developer who upgrades Render's SDK today gets the same error details and the same warm-up on bex as on Render, and bex's SDK compatibility record names the versions people install.
- **Why now:** `pip` and `npm` serve the new versions from 2026-12-14, and the weekly `render-schema` job reports the SDK releases and the OpenAPI operations as drift until they are pinned.
- **Render parity task included (t006):** the work changes the REST, GraphQL and MCP sandbox reads.
