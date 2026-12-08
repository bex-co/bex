# w5 · m856 — A Key Value in a Blueprint exports, plans and syncs as Render's `render.yaml` does

**Worker:** worker5 **Goal:** `type: keyvalue` round-trips through Blueprint generate, validate, plan and sync on every plan: generated files use Render's plan spellings, a Free create Render would not accept is refused before any write, and a move to a smaller plan reads Render's downgrade refusal. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Generate Blueprint writes Render's `pro plus` / `pro max` / `pro ultra` Key Value plan spellings | 45m | — |
| [t002](t002.md) | A Free Key Value create that declares durable persistence is refused in the plan, before any sibling resource is written | 1h | — |
| [t003](t003.md) | A Blueprint moving a paid Key Value to `free` reads the downgrade refusal, never the free-slot one | 1h | t002 |
| [t004](t004.md) | Render parity | 20m | t001, t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004, t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, about 4h**.

## Definition of done

1. `generate_blueprint`, `POST /v1/blueprints/generate` and GraphQL `generateBlueprint` succeed for Key Values on every plan, `pro_plus`/`pro_max`/`pro_ultra` included, and the file validates and plans as `noop`.
2. Deploy, create and sync of a Blueprint declaring a new Free Key Value with `persistenceMode: snapshot` or `journal_snapshot` fail validation/plan with `KEY_VALUE_FREE_IN_MEMORY` and write no sibling resource.
3. Validate and plan of a Blueprint moving a paid Key Value to `free` report `KEY_VALUE_PLAN_DOWNGRADE_UNSUPPORTED`, whatever Free stores the workspace or file holds.
4. ADR018's Blueprint row records it; `w34-routine/285`, `400` and `444` are closed.
5. Checked on production in `bex-canary` with disposable stores.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-07, round 15, Managed Key Value, item 3). Render: the Blueprint spec's `keyValuePlan` enum spells `pro plus`, `pro max`, `pro ultra` (`lego/backend/internal/apps/schema/render.yaml.json`); "It is not currently possible to downgrade a Key Value instance" ([render.com/docs/key-value](https://render.com/docs/key-value)); a Free Key Value has no persistence ([render.com/docs/free](https://render.com/docs/free)). bex: `generateKeyValueEntry` (`blueprint_generate.go`) writes `kv.Spec.Plan` verbatim; `PlanBlueprintResource` (`blueprint_state_plan.go`) runs `settleBlueprintKeyValue` only on updates; `blueprintFreeKeyValueRefusals` (`blueprint_free_slot.go`) counts a paid→Free move as a free-slot claim and is checked before `keyvalue.ErrPlanDowngrade`. Absorbs [w34-routine/285](../../w34-routine/285.md), [w34-routine/400](../../w34-routine/400.md), [w34-routine/444](../../w34-routine/444.md).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR018 deployment-sources-iac](../../../docs/ADR018/deployment-sources-iac.md) Blueprint rows.
- **Expected outcome:** exporting any Key Value works, and a Key Value Blueprint never half-applies or gives the wrong refusal.
- **Why now:** exporting a `pro_plus`/`pro_max`/`pro_ultra` store fails outright (503), and an invalid Free create strands sibling resources on production today (w34-routine/444 reproduced it).
- **Render parity:** included (t004): REST, GraphQL, MCP and the dashboard's Blueprint pages.
