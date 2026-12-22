# w2 · m1037 — MCP arguments take `null` only where a tool declares it, so `create_key_value(public: null)` cannot publish a store, and `create_postgres` refuses a free plan's disk size as Render's server does

**Worker:** worker2 **Goal:** Every pointer-typed MCP argument is non-null in its JSON Schema unless its tool declares it nullable, so the class w9-routine/m797 fixed by hand cannot come back one argument at a time. `create_key_value` with `public: null` and the datastore log and metric tools with a `null` limit or resolution answer a type error. `create_postgres` refuses `diskSizeGb` on `free`, and a size neither 1 nor a multiple of 5, with Render's sentences. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Re-check w34-routine/536 and 512 against current code — **DONE** | 15m | — |
| [t002](done/t002.md) | Pointer arguments are non-null unless the tool declares them nullable — **DONE** | 60m | t001, w2/m1036/t004 |
| [t003](done/t003.md) | create_key_value public: null and the datastore log and metric nulls are refused — **DONE** | 25m | t002 |
| [t004](done/t004.md) | A schema test over every MCP tool, and shared tools' argument types against the Render pin — **DONE** | 45m | t002 |
| [t005](done/t005.md) | create_postgres refuses a free plan's disk size and an off-step size in Render's words — **DONE** | 40m | t001 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, ~4h35m**.

## Definition of done

1. On dev-2, `tools/list` on `/mcp` and `/mcp/cloud-agents` shows no property typed `["null", T]` except those a tool declares nullable (the env-var `value` and w2/m1036's `secretFiles[].content`).
2. `create_key_value` with `{"name": "kv", "public": null, "ipAllowList": [...]}` answers a type error and creates nothing; `get_postgres_logs` and `get_key_value_logs` with `limit: null`, and `get_datastore_metrics` and `get_metrics` with `resolution: null`, answer a type error. Omitting each keeps today's behavior.
3. `create_postgres` with `plan: "free", diskSizeGb: 1` and a paid plan with `diskSizeGb: 3` answer Render's sentences as `render-oss/render-mcp-server` HEAD words them, before admission, and create nothing; a paid plan with `diskSizeGb: 5` still creates.
4. A test over every registered tool fails on an undeclared nullable property, and compares each argument of a tool sharing Render's name with `render-mcp-tools.json`.
5. `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-12), item 2, filed by `/pm them to w2`. Absorbs [w34-routine/536](../../w34-routine/536.md) and [512](../../w34-routine/512.md); each carries a 2026-12-12 scope note.
- **Verified in code (origin/main `7fe1164001`):** `keyvalue/mcp.go:91` `Public *bool`, `postgres/mcp.go:241` and `keyvalue/mcp.go:272` `Limit *int`, and `metrics/mcp.go:50-51,527-528` `Resolution`/`ResolutionSeconds *float64` are named in no `mcputil.NonNullProps` call (`mcputil/schema.go:57`), which about 35 registrations call one by one; `create_postgres` (`postgres/mcp.go:152`) passes `diskSizeGb` to admission, which checks only the free maximum.
- **Render:** the tools pin types every shared argument without `null`; `render-oss/render-mcp-server@b9c331b` `pkg/postgres/tools.go:178-190` and `pkg/validate/params.go:170-179` refuse a free plan's disk size and an off-step size.
- **ADR018 rows:** the MCP pin's types and hints in [surface pins and corrections](../../../docs/ADR018/surface-pins-and-corrections.md); Postgres create in [Managed Postgres](../../../docs/ADR018/managed-postgres.md).
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../docs/ADR006-bex-api.md), one Core and three adapters.
- **Expected outcome:** a `null` that an LLM or a generated client sends is a type error, never a silent choice, and never a public datastore.
- **Why now:** `public: null` beside an allowlist publishes a Key Value store; w9-routine/m798 and w9-routine/m799 brought the class back in the two commits after w9-routine/m797 fixed it, which shows an opt-in list does not hold.
- **Decision state:** `public` is a bex extension (Render's `create_key_value` has no such argument); refusing `null` leaves omission's meaning unchanged.
- **Render parity task:** included (t006). MCP schemas and `create_postgres` change.
