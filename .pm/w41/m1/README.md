# w41 · m1 — Render contract round 15: re-pin Render's 2026-12-21 OpenAPI and give every change a verdict

**Worker:** worker41 **Goal:** bex's pinned OpenAPI is Render's document as fetched the day this ships; each of the eight operations Render changed after the 2026-12-14 pin, the five new `errorCode` values and the client-vocabulary findings has a written verdict; and the schema and pricing drift jobs report no contract drift. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Re-pin Render's current OpenAPI | 45m | — |
| [t002](t002.md) | Verdicts for the eight changed operations | 45m | t001 |
| [t003](t003.md) | Verdicts for the five new `errorCode` values | 30m | t001 |
| [t004](t004.md) | Client vocabulary rows | 30m | t001 |
| [t005](t005.md) | Re-capture the pricing fixtures the Workflows column rename broke | 30m | — |
| [t006](t006.md) | Round 15 in the ledgers | 30m | t002, t003, t004, t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, ~4h15m**.

## Definition of done

1. `bash scripts/render-schema-drift.sh` reports no REST operation drift, no REST schema drift and no `Render client vocabulary` error against Render's OpenAPI as fetched the day this ships. Its CLI release line belongs to [w6/307](../../w6/307.md) and its TypeScript SDK pin line to [w2/m1159](../../w2/blocked/m1159/README.md). If Render moved again, the newer document is pinned and its changes have verdicts.
2. `bash scripts/render-pricing-drift.sh` exits 0.
3. `docs/render-artifacts/openapi-rebaseline-history.md` and `docs/ADR018/surface-pins-and-corrections.md` record round 15, with a verdict for each changed operation and each new `errorCode` value.
4. A REST `POST /v1/build-sources/{id}/builds` body carrying `commitId` is still refused (400) after the re-pin, never accepted and ignored, until [w41/m2](../m2/README.md) serves it.
5. `go test ./...` in `lego/backend` passes.

## What Render changed (read 2026-12-21)

Render's live document (`https://api-docs.render.com/openapi/render-public-api-1.json`, sha256 `a5782bb1d3b0…`, 279 operations) against the pin (`6643cf7a…`, 2026-12-14, [w2/m1156](../../w2/done/m1156/README.md)):

- **`PATCH /environments/{environmentId}`:** "Enabling environment protection or network isolation requires Pro or higher (Professional or higher on legacy pricing). Requests that fail this plan check return `403`." ([w41/m3](../m3/README.md)). Its `ipAllowList` reads "Available to Enterprise and Scale workspaces", as do `POST /environments` and `POST /projects`.
- **`POST /build-sources/{buildSourceId}/builds`:** a `commitId` body field that "Requires `deploy.serviceScope` to be `none` or `custom`" and turns auto-deploy off "for each service that receives a deploy from this build" when it is not the branch head ([w41/m2](../m2/README.md)).
- **`POST /build-sources`:** linked services now leave out PR previews.
- **`POST /sandbox-groups/{sandboxGroupId}/builds`:** "Render preserves the source image's package repository configuration", with advice on `https://` apt sources under an allow-list policy.
- **`POST /sandboxes`:** the plan enum adds `16c-32g`, `32c-64g` and `32c-128g` ([w41/001](../001.md)).
- **`POST /sandboxes/{sandboxId}/snapshots`:** named by the drift job; a `$ref`-resolved diff of the operation itself showed no change, so the moved schema is a shared one.
- **`errorCode`:** adds `logical_replication_unavailable`, `replication_slot_limit_reached`, `logical_replication_operation_in_progress`, `maintenance_in_progress` and `shared_filesystem_in_use`.
- **Workflows:** a `scheduleWithCursor` schema, `404` on `GET /metrics/task-runs-queued` and `GET /metrics/task-runs-completed`, and a `workflowId` filter (a non-goal).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w41` (2026-12-21), item 1, filed by `/pmx them all to w41`. `bash scripts/render-schema-drift.sh` exits 1 at `origin/main` `83f2c5dd57` and again at `a86545a736`, with the same eight changed operations and five vocabulary errors. `bash scripts/render-pricing-drift.sh` exits 1: "render.com/pricing.md > Compute > Workflows's columns are now ['Compute', 'Price', 'RAM', 'Memory price', 'Plan ID'], were ['Compute', 'Price', 'RAM', 'Column 4', 'Plan ID']".
- **Verified by the platform owner (2026-12-21, at `a86545a736`):** a probe test (deleted afterwards) sent `{"commitId":"abc1234","deploy":{"serviceScope":"none"}}` through `newRenderRequestValidator`: 400 `request body contains unknown field "commitId"`. Without the validator's strict decoding, the handler (`lego/backend/internal/deploys/build_sources.go`, `registerBuildSourceRoutes`) dropped the field and built the branch head (201). DoD 4 keeps the first answer until w41/m2. The `/metrics/filters/path` parameters `startTime`, `endTime` and `resolutionSeconds` that Render CLI v2.44.0 sends are already accepted through `renderQueryExtensions` (`lego/backend/internal/api/render_openapi.go`, round 14), so t004 only writes their row.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../docs/ADR006-bex-api.md) (bex-api is Render-compatible); [ADR018 § API contract](../../../docs/ADR018/api-contract.md).
- **Expected outcome:** the daily `render-schema` job (`.github/workflows/render-schema-drift.yml`) is green on its contract lines, and Render's next change lands against the current pin instead of a week-old one.
- **Why now:** both drift jobs are red, and [w41/m2](../m2/README.md) and [w41/m3](../m3/README.md) validate their requests and answers against this pin (their first tasks depend on t001).
- **Render parity task omitted:** this milestone changes no REST, GraphQL, MCP or dashboard answer. It pins a document and records verdicts; the answers that change are w41/m2's, w41/m3's and w41/001's. A changed answer t002 finds is filed with `/pm add`, not changed here.
- **Not here:** Render CLI v2.45.0 ([w6/307](../../w6/307.md)); the TypeScript SDK pin at 1.17.0, whose release notes change no sandbox call, belongs with [w2/m1159](../../w2/blocked/m1159/README.md)'s production run; the skills pack shipped in `3f8253b700` (w6/291).
