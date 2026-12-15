# w2 · m1156 — Render contract round 14: re-pin Render's 2026-12-14 OpenAPI and answer its changed operations as it documents them

**Worker:** worker2 **Goal:** bex's pinned OpenAPI is Render's 2026-12-14 document; the four sandbox ports operations are inside the pin with Render's error codes; and the disk snapshot list, bandwidth-sources, a build source build's `queuedServices` and the default sandbox group's environment refusal answer as the new document says, on every surface that serves them. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Re-pin Render's 2026-12-14 OpenAPI and move the sandbox ports operations into the pin](done/t001.md) — **DONE** | 45m | — |
| t002 | [The sandbox ports operations answer Render's error codes](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [A disk's snapshot list answers 200, and bandwidth-sources answers Render's time-series list](done/t003.md) — **DONE** | 1h15m | t001 |
| t004 | [A build source build lists the services whose deploy waits in `queuedServices`](done/t004.md) — **DONE** | 1h | t001 |
| t005 | [The default sandbox group cannot enter an environment: 409 `default_sandbox_group_not_allowed_in_environment`](done/t005.md) — **DONE** | 1h15m | t001 |
| t006 | [Round 14 in the ledgers](done/t006.md) — **DONE** | 30m | t002, t003, t004, t005 |
| t007 | [Render parity](done/t007.md) — **DONE** | 30m | t006 |
| t008 | [Simplify](done/t008.md) — **DONE** | 20m | t007 |
| t009 | [Test coverage](done/t009.md) — **DONE** | 45m | t007 |
| t010 | [Closeout](done/t010.md) — **DONE** | 10m | t008, t009 |

Total: **10 tasks, ~7h30m**.

## Definition of done

1. `bash scripts/render-schema-drift.sh` reports neither REST operation drift nor REST schema drift against Render's OpenAPI as fetched on the day this ships; if Render moved again, the newer document is pinned and its changes have verdicts.
2. The four sandbox ports operations are validated against the pin, and each error code Render documents for them is the code bex answers on REST, GraphQL and MCP.
3. `GET /v1/disks/{diskId}/snapshots` answers 200 and `GET /v1/metrics/bandwidth-sources` answers Render's time-series list; tests validate both against the pin.
4. Under the Wait policy, with a deploy in progress, a build source build lists that service in `queuedServices` and not in `deploys`.
5. Adding the workspace's default sandbox group to an environment is refused 409 `default_sandbox_group_not_allowed_in_environment` on REST, GraphQL, MCP and in the dashboard's Move modal, and production's count of older placements is recorded.
6. `go test ./...` in `lego/backend` and `yarn lint && yarn test` in `dashboard/` pass, and `docs/ADR018/surface-pins-and-corrections.md` records round 14.

## Round 14 verdicts

Pinned: SHA-256 `6643cf7a…`, fetched 2026-12-14 (the filing's `943b8f02…` had moved on; the filing counted 22 changed operations by a `$ref`-resolved diff that set descriptions aside, and the pinned document changes 133 plus one description, 27 of them in more than documented error responses). `bash scripts/render-schema-drift.sh` reports its REST lines clean: 279 operations, 243 served schemas matching.

- **Added (4), already served:** `GET /sandboxes/{sandboxId}/ports`, and `GET`, `PUT`, `DELETE …/ports/{port}`. t002 gives them Render's codes.
- **Changed by this milestone (14):**
  - `GET /disks/{diskId}/snapshots` (200, t003), `GET /metrics/bandwidth-sources` (series array, t003), `POST /build-sources/{id}/builds` (`queuedServices`, t004), `POST /environments/{id}/resources` (the default group's 409, t005; the document adds only the 409 and the new code).
  - `POST /services/{id}/cache/purge` (200), `PUT /services/{id}/secret-files/{name}` and `PUT /build-sources/{id}/secret-files/{name}` (200), `POST /postgres/{id}/credentials` (201, `{}`), `DELETE /postgres/{id}/credentials/{user}` (204), `DELETE /env-groups/{id}/services/{serviceId}` (200 with the group): success statuses Render corrected, which bex had followed.
  - `POST /services/{id}/headers` and `PATCH /services/{id}/routes/{routeId}`: the bare rule, the wrapper gone.
  - `GET /services/{id}/instances`: optional `status` and `ready`.
  - `GET /services/{id}/events`: the `type` enum adds the edge-cache trio, now in REST's default.
- **Already served, field already answered (6):** `GET /env-groups` (`{envGroup, cursor}` since w8; its census exception is gone), `GET /postgres`, `POST /postgres`, `GET`/`PATCH /postgres/{id}`, `POST /postgres/{id}/recovery` (version `19`), `POST /sandboxes` and `GET /sandboxes/{id}` (`exposedPorts`, w22/m939).
- **Audit logs (2):** `GET /owners/{ownerId}/audit-logs` and `GET /organizations/{orgId}/audit-logs`: 15 events join the enum; the five bex maps are in the default list, the ten it records no verb for are [w2/138](../../138.md).
- **Not served, no change (4):** `POST /services/{id}/preview` (200 → 201), `POST /task-runs`, `GET /flow-runs/{id}/steps` and `…/steps/{stepSeq}` (Workflows, a non-goal).
- **`GET /metrics/filters/path`:** drops `startTime`, `endTime` and `resolutionSeconds`; bex keeps accepting them (ADR018 § Metrics), a choice to revisit on a live read.
- **The rest (about 105):** only documented error responses (`400`, `403`, `429`) added or moved, and the six new `errorCode` values in the shared schema. Already served: the gate and the validators accept every documented status and bex's answers did not change. `POST /sandbox-groups` is description-only.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-14), item 1, filed by `/pm them for w2`. `bash scripts/render-schema-drift.sh`, run read-only on 2026-12-14 at `origin/main` `190b0b2e66`, exits 1 with four operations added upstream and 22 changed; the scheduled run of 2026-12-13 21:43Z was green, so Render published this document on 2026-12-14 (sha256 `943b8f02…`).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../../docs/ADR006-bex-api.md) (bex-api is Render-compatible); [ADR018 § API contract](../../../../docs/ADR018/api-contract.md).
- **Expected outcome:** a client generated from Render's current OpenAPI reads these answers from bex unchanged: the snapshot list's 200 branch is filled, bandwidth-sources parses, `queuedServices` is there, and the ports errors carry Render's codes.
- **Why now:** the scheduled `render-schema` job (`.github/workflows/render-schema-drift.yml`, daily at 06:17Z) fails from 2026-12-15 until the pin moves. Render's SDKs regenerate from this document, so their next regeneration parses the new bandwidth and snapshot answers and bex's old ones break their typed reads.
- **Assumption:** no Render API key, so Render's live answers are not measured; bex follows the spec, as rounds 11–13 did (t003 says how to revert if a live read disagrees).
- **Render parity task included** (t007): REST, GraphQL, MCP and the dashboard Move modal change.
- **Not here:** the MCP pin (w2/m1157), the CLI pin (w2/m1158), the SDK pins and `connectHost` (w2/m1159), several shared filesystems per sandbox (w2/m1160).
