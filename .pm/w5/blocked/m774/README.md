# w5 · m774 — MCP `suspend_service` and `resume_service` answer Render's #291 contract, and the pin captures feature-gated tools

**Worker:** worker5 **Goal:** bex's MCP `suspend_service` and `resume_service` take Render's arguments and return Render's `{serviceId, name, type, status, suspenders?, message}` with its four statuses, refusals, descriptions and behavior hints, and the Render MCP pin records upstream's feature-gated tools so the drift job checks them. **Status:** blocked (t001–t004, t007 and t008 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Capture upstream's feature-gated tools and re-pin the Render MCP contract at the newest upstream main — **DONE** | 1h | — |
| [t002](done/t002.md) | `suspend_service` and `resume_service` return Render's result with its four statuses — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Render's refusals: datastore ids, a blank `serviceId`, and a resume the suspenders would not let through — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Pin the result shape in `render-mcp-results.json`; the suspended-cron-job refusal names `resume_service` — **DONE** | 30m | t003 |
| [t005](t005.md) | Live MCP client run against production `/mcp` | 30m | t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, about 5h**.

## Definition of done

1. `render-mcp-tools.json` is pinned at upstream main past `e293e857`, lists `suspend_service` and `resume_service` with their gating feature, and `scripts/render-mcp-drift.sh` is green.
2. On production `/mcp`, the two tools return Render's result with `suspended`, `already_suspended` (with `suspenders`), `resume_started` and `not_suspended`, and refuse datastore ids, a blank id and a resume that `user` does not hold.
3. `render-mcp-results.json` pins both results and the conformance suite checks them.
4. `run_cron_job` on a suspended cron job names `resume_service`.
5. `cd lego/backend && go test ./...` and `make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-04, item 2), verified the same day against `render-oss/render-mcp-server@e293e857` (#291, 2026-12-03) (`pkg/service/repo.go`, `pkg/service/tools.go`, `cmd/features.go`) and `42dcd75` (#245). bex: `lego/backend/internal/apps/mcp.go:944-955` returns the whole service and calls the tools bex extensions; `scripts/render-mcp-capture.py:86` sets no `FEATURES_ENABLED`, so the pin cannot see gated tools and `mcp_parity.go`, which derives each tool's class from the pin, never flags them.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and bex's AI-native MCP surface ([ADR008](../../../../docs/ADR008-vision.md)).
- **Expected outcome:** an agent written against Render's MCP server suspends and resumes bex services and reads the same statuses and refusals; drift in gated tools turns the drift job red.
- **Why now:** Render merged the tools on 2026-12-03 behind a flag; once it turns them on, agents call bex's same-named tools and get a different shape. The re-pin also absorbs the ungated `list_blueprints` (#245), which turns the `render-mcp` drift job red at its next run.
- **Recommendations recorded (not user decisions):** `confirm` stays an optional bex argument, so the tools are Superset rather than 1:1; Render's messages are used with bex's product names. Both rest on ADR008 Render parity first.
- **Render parity:** included (t006): MCP surface, checked against REST and GraphQL.

## Results (2026-12-04)

- **t001:** `scripts/render-mcp-capture.py` reads `knownFeatures` from upstream's `cmd/features.go`, starts the server once per feature (declining `durability-2.1`, Workflows) and records a tool only a feature registers with that `feature`; a feature that changes or drops an ungated tool stops the capture. `render-mcp-drift.sh` compares `feature` too. The pin is `main@aad66ef1` (54 tools; `suspend_service`/`resume_service` gated by `service-suspend`); `render-mcp-drift.sh` is green against it. The newest upstream main had also moved past `42dcd75`: `list_blueprints` (#245) now takes `limit`/`cursor` and answers upstream's array and cursor, leaving out `created` Blueprints, and `update_environment_variables` takes #293's `deploy` (false saves only, with upstream's sentence). REST `GET /v1/blueprints` still lists `created` Blueprints: filed as [w5/202](../../202.md). Inventory 18 / 13 / 1 / 263.
- **t002–t004:** `apps/mcp_suspension.go` answers Render's `SuspensionResult` with the four statuses, writes nothing on the two no-ops, refuses a blank id and a `dpg-`/`red-` id, and refuses a resume no user holds, or one a user holds beside a billing or unknown hold, with what lifts each. A suspend while an m773 resume deploy rolls suspends (ending it). `render-mcp-results.json` pins `SuspensionResult`; `TestMCPResultConformance` covers all 32 shared tools. MCP `run_cron_job` on a suspended cron job answers #291's text naming `resume_service`; REST and GraphQL keep `CRON_SUSPENDED`'s shared text.
- **Left:** t005, the production MCP run, once production's pin carries this milestone's commit; then t006 flips ADR018's Suspend / Resume row from ◐.

