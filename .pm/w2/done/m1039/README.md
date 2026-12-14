# w2 · m1039 — bex's own REST routes refuse an unknown field, invalid text and an empty query value, as its Render-covered routes, GraphQL and MCP already do

**Worker:** worker2 **Goal:** An authenticated REST write outside Render's OpenAPI decodes strictly, as the routes `renderRequestValidator` covers do, so a misspelled field is a 400 instead of an empty value that wipes what was stored. No handler throws away a decode error. A NUL or invalid UTF-8 string in a REST body is `400 INVALID_TEXT`, as on GraphQL and MCP. An explicit empty `?limit=` or `?resolutionSeconds=` on bex's datastore log and metric routes is a 400, as on Render's covered routes. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Re-check w34-routine/180, 184, 190, 194, 196, 473 and 537 against current code — **DONE** | 20m | — |
| [t002](done/t002.md) | Strict JSON is the default for authenticated REST writes, with a named opt-out list for signed public hooks — **DONE** | 60m | t001 |
| [t003](done/t003.md) | No REST handler discards a decode error — **DONE** | 30m | t002 |
| [t004](done/t004.md) | REST JSON bodies pass the invalid-text guard GraphQL and MCP have — **DONE** | 40m | t002 |
| [t005](done/t005.md) | An explicit empty ?limit= or ?resolutionSeconds= is refused on bex's datastore log and metric routes — **DONE** | 25m | t001 |
| [t006](done/t006.md) | A census proves every REST write refuses an unknown field, invalid text and trailing JSON without changing state — **DONE** | 60m | t003, t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t009 |

Total: **10 tasks, ~5h25m**.

## Definition of done

1. On dev-2, `PATCH /v1/api-keys/{id}` with `{"permissions": {"grant": []}}` answers 400 naming the unknown field and the key's grants read back unchanged; `PUT /v1/workspaces/{id}/billing/info` with `{"company": "Acme"}` answers 400 and the stored billing details are untouched; every route w34-routine/184, 190 and 194 list answers 400 to an unknown field.
2. `POST /v1/blueprints/{id}/sync` and `POST /v1/sandboxes/{id}/exec` with malformed JSON answer the invalid-JSON 400, and `PATCH /v1/api-keys/{id}` with malformed JSON reports the decode error, not `permissions: required`.
3. A REST body string holding a NUL answers `400 INVALID_TEXT` on every authenticated REST write; `POST /v1/cli-telemetry-events` with a NUL no longer answers 500.
4. `GET /v1/postgres/{id}/logs?limit=`, `GET /v1/key-value/{id}/logs?limit=` and `GET /v1/metrics/disk?resolutionSeconds=` (and the datastore metric siblings) answer 400; omitting them keeps the default.
5. A census test sends an unknown field, a NUL string and trailing JSON to every REST route that takes a body, outside a named opt-out list of signed public hooks (each with its reason), and fails on any that answers 2xx or changes state.
6. `go test ./...` in `lego/backend` passes, and the dashboard's and mobile app's tests for their REST callers pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-12), item 4, filed by `/pm them to w2`. Absorbs [w34-routine/180](../../../w34-routine/180.md), [184](../../../w34-routine/184.md), [190](../../../w34-routine/190.md), [194](../../../w34-routine/194.md), the strict-decoding half of [196](../../../w34-routine/done/196.md) (its audit half stays in w34-routine), [473](../../../w34-routine/473.md) and [537](../../../w34-routine/537.md); each carries a 2026-12-12 scope note.
- **Verified in code (origin/main `7fe1164001`):** `core.DecodeJSON` (`core/http.go:58`) is lenient unless `core.WithStrictJSONDecoding` (`:44`) is set, which only `renderRequestValidator` does (`api/render_openapi.go:1075`); `apikeys/rest.go:39,94` use the lenient path; `apps/rest.go:1947` and `sandbox/rest.go:174` discard decode errors; `api/text_guard.go` guards GraphQL, MCP and REST query text but no REST body; `core.QueryLimitRange64` (`core/pagination.go:603`) and `metrics.parseTimeWindow` (`metrics/rest.go:567`) read an empty value as omitted; `store/clitelemetry.go:59` returns the raw pgx error.
- **Parity basis:** ADR006's one Core and three adapters: the same verbs' MCP tools and GraphQL fields already refuse unknown fields and invalid text, and Render-covered REST routes refuse unknown fields and empty query values (w7/m49). The ledger records bex's unknown-field refusal on Render's routes as a bex strengthening, "not a claim about render.com's live unknown-field policy" ([surface pins and corrections](../../../../docs/ADR018/surface-pins-and-corrections.md) § Strict Render REST input contract). This milestone extends bex's rule to bex's own routes, leaves Render-covered routes as they are and claims no Render behavior.
- **ADR018 rows:** [API contract](../../../../docs/ADR018/api-contract.md); the Strict Render REST input contract entry in [surface pins and corrections](../../../../docs/ADR018/surface-pins-and-corrections.md).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../../docs/ADR006-bex-api.md), one Core and three adapters.
- **Expected outcome:** a typo is a 400, not a wiped API key or billing profile; a NUL is a 400, not a 500.
- **Why now:** a one-character typo on `PATCH /v1/api-keys/{id}` silently strips every permission from a live key, and on the full-replace billing info it erases the company name and tax id held at Stripe.
- **Risk:** a client that sends extra fields to a bex-extension route starts getting 400s; t002 checks the dashboard's and mobile app's REST callers first.
- **Render parity task:** included (t007). REST changes; MCP and GraphQL are the comparison.
