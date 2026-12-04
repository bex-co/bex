# w5 · m774 — MCP `suspend_service` and `resume_service` answer Render's #291 contract, and the pin captures feature-gated tools

**Worker:** worker5 **Goal:** bex's MCP `suspend_service` and `resume_service` take Render's arguments and return Render's `{serviceId, name, type, status, suspenders?, message}` with its four statuses, refusals, descriptions and behavior hints, and the Render MCP pin records upstream's feature-gated tools so the drift job checks them. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Capture upstream's feature-gated tools and re-pin the Render MCP contract at the newest upstream main | 1h | — |
| [t002](t002.md) | `suspend_service` and `resume_service` return Render's result with its four statuses | 1h | t001 |
| [t003](t003.md) | Render's refusals: datastore ids, a blank `serviceId`, and a resume the suspenders would not let through | 45m | t002 |
| [t004](t004.md) | Pin the result shape in `render-mcp-results.json`; the suspended-cron-job refusal names `resume_service` | 30m | t003 |
| [t005](t005.md) | Live MCP client run against production `/mcp` | 30m | t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006, t007 |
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
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and bex's AI-native MCP surface ([ADR008](../../../docs/ADR008-vision.md)).
- **Expected outcome:** an agent written against Render's MCP server suspends and resumes bex services and reads the same statuses and refusals; drift in gated tools turns the drift job red.
- **Why now:** Render merged the tools on 2026-12-03 behind a flag; once it turns them on, agents call bex's same-named tools and get a different shape. The re-pin also absorbs the ungated `list_blueprints` (#245), which turns the `render-mcp` drift job red at its next run.
- **Recommendations recorded (not user decisions):** `confirm` stays an optional bex argument, so the tools are Superset rather than 1:1; Render's messages are used with bex's product names. Both rest on ADR008 Render parity first.
- **Render parity:** included (t006): MCP surface, checked against REST and GraphQL.
