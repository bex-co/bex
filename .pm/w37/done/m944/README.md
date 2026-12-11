# w37 · m944 — `query_render_postgres` honors the database's IP allowlist, as Render's does

**Worker:** worker37 **Goal:** MCP `query_render_postgres` refuses a database its owner closed to external connections, and names the addresses an allowlist misses, in Render's words. **Status:** done (t001–t003, t005–t007 on 2026-12-10; t004's live check on production pin `74e0dd66cd07` on 2026-12-11)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's allowlist behaviour for query_render_postgres](done/t001.md) — **DONE** | 30m | — |
| t002 | [Refuse a database whose allowlist is empty](done/t002.md) — **DONE** | 60m | t001 |
| t003 | [Name the egress addresses the allowlist misses](done/t003.md) — **DONE** | 75m | t002 |
| t004 | [Live check on production](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 15m | t007 |

## Definition of done

1. On production, `query_render_postgres` on a private database (served `ipAllowList: []`) answers Render's refusal and runs no SQL; on a database whose allowlist holds `0.0.0.0/0` it answers rows. Amended 2026-12-10: dev-37 cannot exist (`scripts/dev-env.sh` takes N from 1 to 10, and the worker host has no kind, kubectl or helm), so the walk runs on production, as w37/m943's does; the same three answers already pass against a real PostgreSQL (`TestMCPQueryAllowlistIntegration`).
2. With `BEX_MCP_EGRESS_IPS` set, an allowlist that misses a listed address is refused with Render's connection-failure text naming the missing blocks; a malformed value stops startup.
3. The ADR018 Read-only SQL query row records Render's behaviour at `ac41a6c` and any residual with its trigger; `go test ./...` passes in `lego/backend`.

## Unblock (2026-12-11, verified finding)

- **Affected:** t004, t008. **Source:** verified evidence, `/loopx w37` worker.
- **Finding:** the gate cleared by itself. The newest pin on `origin/main`, `74e0dd66cd07` (`0e35b5e5bf`), carries `7416104012` (`git merge-base --is-ancestor 7416104012 74e0dd66cd07` succeeds), and production's `bex-api` (2/2) runs that pin's image digest. Since the pin, `main` has changed `lego/backend/internal/postgres` only in `bf34fb3ac4` (the private `psql` command's host), not the allowlist check, so t004 checks what `main` does now.
- **Next:** t004's live check on production as the QA user, then close. Nothing is needed from the user.

## Live check (t004, 2026-12-11, production pin `74e0dd66cd07`)

On `https://api.bex.co`, in `bex-canary`, with an API key bound to it, minted for the run and revoked afterwards, on a free Postgres the run created for the purpose, `qa-20261211-m944-pg` (`dpg-dcdsalbigkoc73cbdq2g`, (disposable)).

- **Open by default:** created with the served allowlist `0.0.0.0/0, ::/0`, `query_render_postgres` `SELECT 1` answers `[{"?column?":1}]`.
- **Private:** `update_postgres` with `ipAllowList: []` serves `public: false`, and `get_postgres_ip_allow_list` reads `{"cidrs":[],"entries":[]}`. `query_render_postgres` `SELECT 1` then answers `200` with `isError: true` and the text "This database blocks all external connections because its IP allowlist is empty, so this tool can't reach it. To query it, add the IP address this MCP server connects from to the allowlist in the Access control section of the database's page in the bex Dashboard. If the MCP server runs on your own machine, that is your public IP address.": `mcpExternalAccessBlocked` plus the unknown-address advice, as `query_allowlist.go` writes them and the ADR018 Read-only SQL query row records against Render's `ac41a6c`.
- **No SQL runs:** `SELECT pg_sleep(5)` on the private database gets the same refusal in 297 ms. Open, `SELECT pg_sleep(2)` takes 3.1 s.
- **SQL console still queries it while private:** the dashboard's `executeDatabaseQuery` mutation, sent to `https://api.bex.co/graphql` with the QA user's Kratos session and the dashboard's `Origin`, answers `columns: ["?column?"]`, `rows: [{values: ["1"]}]`. So does the same mutation with the key, and REST `POST /v1/postgres/{id}/query` (`200`, `rows: [[1]]`). The browser itself was not driven: the Playwright MCP server did not start on the worker host (no `npx` on its PATH).
- **`0.0.0.0/0`:** `update_postgres` with `ipAllowList: [{cidrBlock: "0.0.0.0/0"}]` serves `public: true` and that one entry, and `query_render_postgres` `SELECT 1` answers `[{"?column?":1}]` again.
- **Not reachable on production:** the missed-address answer (DoD 2). Production leaves `BEX_MCP_EGRESS_IPS` unset (t003), so it is pinned by `query_allowlist_test.go` (Render's egress cases, the MCP wire and `TestMCPQueryAllowlistIntegration` on a real PostgreSQL), `mcp_query_allowlist_test.go` (the composed `/mcp` handler) and `cmd/api/config_test.go` (a malformed value stops startup). Those and the `internal/api` and `cmd/api` packages pass locally on `main` at `6b34ca1da2` (the integration test skips there without its database), and `test (backend)` passed on `main` at `d1012d94a2`, which carries `7416104012`.
- **Cleanup:** the database was deleted through REST (`204`); `GET /v1/postgres/{id}` answers `404`, `list_postgres_instances` answers `No Postgres instances found`, and production holds no Database, CNPG Cluster, pod, PVC, PV, Service or Secret naming it. The key is revoked and the session logged out.

## Source + Goal linkage

- **Source:** /pm-brainstorm one aspect of render parity for w37 (the MCP server's workspace and access contract), 2026-12-09, item 2. `render-oss/render-mcp-server` #301 (`ac41a6c`, 2026-12-08): `pkg/postgres/egress.go`, `pkg/postgres/tools.go`; bex's internal connection (`lego/backend/internal/postgres/query.go:143`).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters; the MCP adapter tracks Render's official server) and the MCP column of [ADR018](../../../../docs/ADR018-render-parity.md); `query_render_postgres` is one of Render's tools that bex serves under its own name.
- **Expected outcome:** an agent cannot read a database through bex's MCP that its owner closed to external connections, as on Render, and is told what to allow when it needs to.
- **Why now:** Render changed this tool on 2026-12-08, unseen by the `render-mcp` drift job (red since 2026-12-09, w6/251, and it compares only tool arguments). Today bex bypasses the allowlist, which the owner set expecting Render's behaviour.
- **Render parity:** included (MCP).
- **Behaviour change:** MCP queries on private databases start failing. Keeping bex's current behaviour would be a divergence that stands only with the user's sign-off recorded in `docs/ADR018/managed-postgres.md`.
