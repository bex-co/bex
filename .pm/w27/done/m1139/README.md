# w27 · m1139 — An API action's OAuth scope and key permission are declared once, for REST, GraphQL and MCP

**Worker:** worker27 **Goal:** one row per action says which token and which API key may use it on all three surfaces, so adding an action is one line and the surfaces cannot drift apart unnoticed. **Status:** done (2026-12-24)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record today's authorization as a baseline, and list where the three surfaces differ — **DONE** | 1h | — |
| [t002](done/t002.md) | One table: a row per action, with its class, its key actions and its names on the three surfaces — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Move every operation to the new table — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Delete the two old tables, the inferred default class and its generator — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~6h30m**.

## Definition of done

1. Every operation of t001's baseline requires exactly what it did before, and `lego/backend/internal/api/testdata/token_reach.txt` is unchanged by the milestone.
2. An operation without a row fails a test that names it. At runtime it is held to `write` for a token and refused for a scoped key.
3. An action whose REST, GraphQL and MCP forms require different things has a written reason in the table, and one without a reason fails a test.
4. `scope_matrix_ops.go`, the old key table, the inferred default class, its overrides and `GENERATE_SCOPE_MATRIX` are gone.

## Outcome (2026-12-24)

`lego/backend/internal/api/api_actions.go` holds one row per action: its OAuth class, what a scoped API key needs, and the REST, GraphQL and MCP operations that do it. The 1,256 operations are 428 rows, where two tables had 1,256 rows each.

1. Dumps of the old and the new build are byte-identical: the whole table, and 417,705 gate decisions with their refusal words. In 157,049 real calls on the three surfaces, no refusal and no permission check changed (t005). `testdata/token_reach.txt` is unchanged.
2. Dropping a row fails `TestEveryOperationHasAnAction` with `no row of apiActions (api_actions.go) lists REST GET /v1/key-value`. At runtime such an operation needs `bex.write` of a token and refuses a scoped key.
3. Ten rows say why they differ from another surface, and t001 lists them. Deleting one reason fails `TestActionFormsThatDifferSayWhy`, as does weakening one surface's form.
4. The two old tables, the inferred class, its overrides and the generator are gone. The change removes about 2,100 lines more than it adds.

**To add an action:** write one row, or add the operation to the row of the same action. A failing test says which.

## Source + Goal linkage

- **Source:** `/pm-brainstorm biggest opportunities for simplification` (2026-12-24), item 3.
- **Evidence:** two tables of 1,256 rows each have the same keys and only 101 different values. In the 60 days before, 182 commits changed one of them and 75 changed both. Declaring each surface on its own has shipped real faults: [w34-routine/050](../../../w34-routine/done/050.md) (a key with only project permissions could change environment variables), [w34-routine/177](../../../w34-routine/done/177.md) (the GraphQL database query asked for a weaker scope than REST and MCP) and [w34-routine/043](../../../w34-routine/done/043.md) (12 operations named the wrong permission).
- **Goal linkage:** Render's scoped API keys on every surface ([ADR024](../../../../docs/ADR024-members.md), [ADR006](../../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** a new action is one row, and a reviewer sees its three surfaces side by side.
- **Why now:** [w36/031](../../../w36/done/031.md) shipped on 2026-12-23, so a check now fails when any operation opens to more callers. It protects this move.
- **Boundary:** the same gates read the same facts. No new authorization mechanism, and nothing in Kratos, Hydra or OpenFGA changes ([`#AUTH-UPSTREAM`](../../../DO_NOT_DO.md)).
- **Render parity applies:** it proves that the three surfaces answer as before.
