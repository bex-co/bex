# w36 · m841 — Managed Postgres SQL query engine type fidelity, parameter overrides, and introspection hygiene parity

**Worker:** worker36 **Goal:** Eliminate `500` crashes and type corruption in Managed Postgres SQL queries across MCP, REST, and GraphQL, remove false `transaction_read_only = "on"` leaks from `ParameterOverrides`, and stop `DatabaseExtensions` from polluting `pg_stat_statements`. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                                                                            | est | depends_on       |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --- | ---------------- |
| t001 | Normalize `pgtype.Range[any]`, `pgtype.Multirange[pgtype.Range[any]]`, and 6 geometric types (`Box`, `Circle`, `Line`, `Lseg`, `Path`, `Polygon`) in `normalizeQueryValue` — **DONE**            | 40m | —                |
| t002 | Register a query-local `xml`/`_xml` text codec, normalize `net.HardwareAddr`, `pgtype.Time`, `pgtype.Interval`, `pgtype.Bits`, `pgtype.TSVector`, `pgtype.TID`, and unquote GraphQL `inet`/`cidr` — **DONE** | 45m | t001             |
| t003 | Filter probe-injected `transaction_read_only = "on"` (`source = 'session'`) out of `ParameterOverrides` across MCP, REST, and GraphQL — **DONE**                                                 | 20m | —                |
| t004 | Tag `installedExtensionsSQL` with `tagInsight` (`/* bex:insights */`) and enforce uncached `AuthorizeDatabaseFresh` in `postgres.Service.DatabaseExtensions` — **DONE**                          | 30m | —                |
| t005 | Render parity — **DONE**                                                                                                                                                                         | 25m | t002, t003, t004 |
| t006 | Simplify — **DONE**                                                                                                                                                                              | 20m | t005             |
| t007 | Test coverage — **DONE**                                                                                                                                                                         | 35m | t005, t006       |
| t008 | Closeout — **DONE**                                                                                                                                                                              | 15m | t007             |

## Definition of done

- `query_render_postgres` (MCP), `POST /v1/postgres/{id}/query` (REST), and `executeDatabaseQuery` (GraphQL) return valid, non-`500`, truthful JSON/cell values for expanded-year and `±infinity` `daterange`/`tsrange`/`tstzrange`/multiranges, `NaN`/`±Inf` geometric types (`box`/`circle`/`line`/`lseg`/`path`/`polygon`), `macaddr`/`macaddr8`, `xml`/`_xml` (leaving `bytea` untouched), `time`, `interval`, `bit`/`varbit`, `tsvector`, `tid`, and unquoted GraphQL `inet`/`cidr` — including inside `ARRAY[…]` and `ROW(…)`.
- `list_postgres_parameter_overrides`, `GET /v1/postgres/{id}/parameter-overrides`, and `databaseParameterOverrides` never report `transaction_read_only = "on"` (`source: "session"`) on a writable database.
- `DatabaseExtensions` tags its SQL with `tagInsight` (excluded from `list_postgres_top_queries` / `pg_stat_statements`) and re-authorizes via `AuthorizeDatabaseFresh`.
- Hermetic and real-Postgres tests in `cd lego/backend && go test ./internal/postgres/...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Managed Postgres Render parity) 2026-12-07; absorbs [`w34-routine/147`](../../../w34-routine/done/147.md), [`156`](../../../w34-routine/done/156.md), [`166`](../../../w34-routine/done/166.md), and [`205`](../../../w34-routine/done/205.md).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) and MCP/SQL console truthfulness (`query_render_postgres` is a Render `Parity1to1` MCP tool).
- **Expected outcome:** Agents and users querying tables with standard PostgreSQL types no longer hit `500 internal error` or corrupted base64/Go-struct output, and Postgres introspection never falsely reports a writable instance as read-only or pollutes Top Queries.
- **Why now:** All four defects were reproduced live against production and verified on `origin/main` (`3c3d96bc3d`), breaking core MCP `query_render_postgres` and Insights surfaces.
- **Render parity task:** Included (`t005`) because this milestone changes MCP `query_render_postgres`, REST `/query`, GraphQL `executeDatabaseQuery`, `ParameterOverrides`, and `databaseExtensions`.
