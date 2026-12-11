# w2 · m910 — Render contract round 11: re-pin Render's 2026-12-09 OpenAPI, give every new operation an owner, and label replica lag `host` as Render's REST does

**Worker:** worker2 **Goal:** bex's pinned Render contract is Render's 2026-12-09 OpenAPI; every operation, enum value and error code it added is served, owned or refused by name; and REST and MCP `replication-lag` label each read replica as Render now documents. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Re-pin the OpenAPI and `renderOpenAPISHA256`; record the eight added operations in `renderOperationOmissions` and the omissions ledger, each with its owner — **DONE** | 45m | — |
| [t002](done/t002.md) | Account for the four sandbox credential audit events and the webhook enum's `workflow_version_ended` — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Classify the three new error codes and record the sandbox operations' in-schema changes against their owners — **DONE** | 30m | t001 |
| [t004](done/t004.md) | REST and MCP `replication-lag` series carry Render's `host` label, the read replica's ID — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Round 11 entry and ledger; the drift script's OpenAPI checks pass — **DONE** | 30m | t002, t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, ~4h45m**.

## Definition of done

1. The pinned `render-public-api-1.json` is Render's 2026-12-09 spec (275 operations, sha256 `909eb0a01beb3e70aacc937759a388a9bdf3634507adc373923cc8892f1c5be9`), or a later one if Render moved again, with the difference recorded; `renderOpenAPISHA256` matches it.
2. `bash scripts/render-schema-drift.sh` reports no REST operation drift, no in-operation schema drift, no webhook enum drift and no client-only operation. Any line it still reports comes from a source this milestone does not own (for example a newer CLI release) and is named in the Outcome.
3. `go test ./...` in `lego/backend` passes, including `TestEveryRenderOperationMountedOrDocumented`, `TestEveryPinnedRenderErrorCodeIsClassified`, `TestRenderEventNamesAreInThePinnedEnum` and the webhook vocabulary test.
4. On `dev-2`, `GET /v1/metrics/replication-lag?resource=<primary>` for a Postgres with two read replicas answers two series, each labeled `host` with that replica's ID; MCP `get_datastore_metrics` labels them the same.
5. `docs/ADR018/surface-pins-and-corrections.md` carries the round 11 entry, newest first.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-09, item 1), filed by `/pmx them all to w2`. Evidence: Render's live OpenAPI (`https://api-docs.render.com/openapi/render-public-api-1.json`, re-fetched 2026-12-09: sha256 `909eb0a01beb…`, 275 operations) against bex's round-10 pin (`lego/backend/internal/api/openapi/render-public-api-1.json`, sha256 `8965bb50…`, 267 operations), and `bash scripts/render-schema-drift.sh` run on `origin/main@b1ad143f65` the same evening. The script reports:
  - 8 added operations: seven `GET /metrics/postgres-*` and `POST /build-sources/{buildSourceId}/services`.
  - 7 served operations changed inside their schemas: `GET /events/{eventId}`, `GET /metrics/replication-lag`, both audit-log lists, `GET /sandboxes/{sandboxId}/execs/{execId}`, `POST /sandboxes` and `POST /sandboxes/{sandboxId}/runs/{operation}/token`.
  - The webhook event enum's new `workflow_version_ended`.
  - The seven Postgres metric operations as client-only operations, because render-oss/cli v2.43.0, bex's pin, already sends them.
  - `errorCode` gained `invalid_idle_timeout_seconds`, `snapshot_mount_mismatch` and `repo_in_use`, and `auditLog.event` gained `Create/Update/Delete/RestoreSandboxCredentialEvent`.
- **Board state at filing:**
  - The four audit events are mapped by [w22/m903](../../../w22/done/m903/README.md) t002. It was filed while Render's live spec still had 267 operations, so it planned an `sdkOnlyEvents` exception; a note on that task records that the published enum now carries them.
  - The `session` run operation is [w22/053](../../../w22/done/053.md)'s. Its trigger, Render documenting the operation, has fired: `connect-sandbox-run` now describes `session`. A note on 053 records it.
  - `snapshot_mount_mismatch` is emitted once [w6/m888](../../../w6/blocked/m888/README.md)'s create path lands.
  - The eight new operations are owned by w2/m911 (database size, transaction ID exhaustion and its limit; dropped 2026-12-10 as a duplicate of w7/m905), w2/m912 (replication slots; dropped 2026-12-10 as a duplicate of w7/m906), w2/m913 (Postgres load; dropped 2026-12-10 as a duplicate of w7/m907) and [w2/m914](../../m914/README.md) (link services).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); ADR006's Render-compatible REST; [ADR018 § Render operation omissions](../../../../docs/ADR018/render-operation-omissions.md) and [§ Surface pins and corrections](../../../../docs/ADR018/surface-pins-and-corrections.md); the [Metrics](../../../../docs/ADR018/metrics.md) row "Extended metrics … replication-lag".
- **Expected outcome:** the weekly `render-schema-drift.yml` run on 2026-12-14 passes the OpenAPI checks, and a Render client reading replica lag finds each replica's ID where Render puts it.
- **Why now:** the drift job runs on Mondays (`17 6 * * 1`) and will fail on these changes. Until the re-pin lands, `TestEveryRenderOperationMountedOrDocumented` cannot see the eight operations, and w2/m911–m914 have no pinned contract to mount against.
- **Decision state:** t004 adds Render's `host` label and keeps bex's `replica` and `instance` labels as additive extensions. That is this proposal's recommendation under ADR008: Render's documented label is present, and nothing a Render client reads is removed. It is not a user decision. The parity task records whether Render's own answer carries other labels.
- **Render parity task:** included (t006), because t004 changes REST and MCP `replication-lag`.

## Outcome

Closed 2026-12-10 with its Definition of done met on `origin/main` ([t009](done/t009.md)), almost all of it through other items that landed the same round while this milestone was in its ship gates: w7/m905 the re-pin, omissions, error codes, audit and webhook dispositions and the round 11 entry (`6262a8f0c7`, identical pin bytes), w7/m906 and w7/m907 the slot and load metrics, and w7/099 the `host` label (`4f06624131`). This milestone's own versions of those gave way on rebase. What is left of its own work, an HA replica-lag test, the bulk-linking omission test, a REST webhook gate case and a stale `sandbox.CodeInvalidIdleTimeoutSeconds` comment, did not land: it passed the real-DB backend gate repeatedly on 2026-12-10, and each time main had moved before the push. It is kept in the local stash `loopx/w2/m910` of the shared checkout, as test-only additions nothing depends on. Render moved again at 2026-12-10T14:23Z (`passwordEncryption` on Postgres); that round is [w2/106](../../106.md). The ownership on main differs from this README's filing: w7/m905–m907 own the Postgres metrics that w2/m911–m913 were filed for, and w7/099 dropped the `replica` label that t004 would have kept.
