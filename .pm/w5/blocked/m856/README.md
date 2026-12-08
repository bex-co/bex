# w5 · m856 — A Key Value in a Blueprint exports, plans and syncs as Render's `render.yaml` does

**Worker:** worker5 **Goal:** `type: keyvalue` round-trips through Blueprint generate, validate, plan and sync on every plan: generated files use Render's plan spellings, a Free create Render would not accept is refused before any write, and a move to a smaller plan reads Render's downgrade refusal. **Status:** blocked (t001–t006 done and shipped in `a27dd21e1f`; t007 closeout waits for a production pin carrying `a27dd21e1f` — on 2026-12-08 the newest pin, `9ec74c2746af`, does not — to run DoD #5's production check in `bex-canary` with disposable stores, close `w34-routine/285`, `400` and `444`, and close out with t007)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Generate Blueprint writes Render's `pro plus` / `pro max` / `pro ultra` Key Value plan spellings — **DONE** | 45m | — |
| [t002](done/t002.md) | A Free Key Value create that declares durable persistence is refused in the plan, before any sibling resource is written — **DONE** | 1h | — |
| [t003](done/t003.md) | A Blueprint moving a paid Key Value to `free` reads the downgrade refusal, never the free-slot one — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t001, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, about 4h**.

## Definition of done

1. `generate_blueprint`, `POST /v1/blueprints/generate` and GraphQL `generateBlueprint` succeed for Key Values on every plan, `pro_plus`/`pro_max`/`pro_ultra` included, and the file validates and plans as `noop`.
2. Deploy, create and sync of a Blueprint declaring a new Free Key Value with `persistenceMode: snapshot` or `journal_snapshot` fail validation/plan with `KEY_VALUE_FREE_IN_MEMORY` and write no sibling resource.
3. Validate and plan of a Blueprint moving a paid Key Value to `free` report `KEY_VALUE_PLAN_DOWNGRADE_UNSUPPORTED`, whatever Free stores the workspace or file holds.
4. ADR018's Blueprint row records it; `w34-routine/285`, `400` and `444` are closed.
5. Checked on production in `bex-canary` with disposable stores.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-07, round 15, Managed Key Value, item 3). Render: the Blueprint spec's `keyValuePlan` enum spells `pro plus`, `pro max`, `pro ultra` (`lego/backend/internal/apps/schema/render.yaml.json`); "It is not currently possible to downgrade a Key Value instance" ([render.com/docs/key-value](https://render.com/docs/key-value)); a Free Key Value has no persistence ([render.com/docs/free](https://render.com/docs/free)). bex: `generateKeyValueEntry` (`blueprint_generate.go`) writes `kv.Spec.Plan` verbatim; `PlanBlueprintResource` (`blueprint_state_plan.go`) runs `settleBlueprintKeyValue` only on updates; `blueprintFreeKeyValueRefusals` (`blueprint_free_slot.go`) counts a paid→Free move as a free-slot claim and is checked before `keyvalue.ErrPlanDowngrade`. Absorbs [w34-routine/285](../../../w34-routine/285.md), [w34-routine/400](../../../w34-routine/400.md), [w34-routine/444](../../../w34-routine/444.md).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 deployment-sources-iac](../../../../docs/ADR018/deployment-sources-iac.md) Blueprint rows.
- **Expected outcome:** exporting any Key Value works, and a Key Value Blueprint never half-applies or gives the wrong refusal.
- **Why now:** exporting a `pro_plus`/`pro_max`/`pro_ultra` store fails outright (503), and an invalid Free create strands sibling resources on production today (w34-routine/444 reproduced it).
- **Render parity:** included (t004): REST, GraphQL, MCP and the dashboard's Blueprint pages.

## Progress

- **Triage 2026-12-08 (/loopx w5): work.** `generateKeyValueEntry` (`lego/backend/internal/apps/blueprint_generate.go`) wrote `kv.Spec.Plan` verbatim (`pro_plus`/`pro_max`/`pro_ultra`), failing `CompileBlueprintIR` with `503 BLUEPRINT_GENERATE_FAILED`; `PlanBlueprintResource` (`blueprint_state_plan.go`) omitted `settleBlueprintKeyValue` on Key Value creates and its clientless fallback omitted Key Value create checks; `blueprintFreeKeyValueRefusals` (`blueprint_free_slot.go`) counted paid→Free Key Value downgrades as free-slot claims and `PlanBlueprintResource` checked `freeKeyValueRefusals` ahead of `keyvalue.ErrPlanDowngrade`.
- **t001 (plan spellings).** Extended `blueprintPlanSpelling` with a precompiled `-`/`_` → space replacer and routed `generateKeyValueEntry` through `tiers.Valkey.CanonicalID` + `blueprintPlanSpelling`. Every Valkey tier (`free` through `50g`, including `pro_plus`, `pro_max`, `pro_ultra`) exports valid `render.yaml` and round-trips to `noop` across REST, GraphQL and MCP (`TestGenerateBlueprintKeyValueEveryPlanRoundTripsNoop`).
- **t002 (Free durable create preflight).** Extracted `checkNewKeyValue` (`keyvalue.ErrPausedPlan` + `settleBlueprintKeyValue`) and `checkBlueprintKeyValueCreates` in `blueprint_plan.go`, wired into `PlanBlueprintResource`'s create branch and `blueprintActionPlan`'s clientless fallback. `ValidateBlueprint`, `DeployStack`, `CreateBlueprint` and `SyncBlueprint` refuse `persistenceMode: snapshot` and `journal-snapshot` on a new Free Key Value with `KEY_VALUE_FREE_IN_MEMORY` before writing any sibling env group, database, service or Blueprint row (`TestBlueprintPlanRefusesDurableFreeKeyValueCreateBeforeWrites`).
- **t003 (downgrade before free-slot).** Added `blueprintKeyValueClaimsFreeSlot` in `blueprint_free_slot.go` to exclude moves refused by `keyvalue.ErrPlanDowngrade` from free-slot claims, and moved `r.freeKeyValueRefusals` after `keyvalue.ErrPlanDowngrade` (and `ErrPausedPlan` / `settleBlueprintKeyValue`) in `PlanBlueprintResource`'s update branch. Both `w34-routine/400` cases (existing Free store in workspace, and new Free create + paid→Free downgrade in either file order) report `KEY_VALUE_PLAN_DOWNGRADE_UNSUPPORTED` across REST, GraphQL and MCP (`TestBlueprintKeyValuePaidToFreeDowngradeNeverReadsFreeSlotLimit`).
- **t004–t006.** Confirmed REST, GraphQL, MCP and dashboard Blueprint pages all share `apps.Service`; recorded in [ADR018 deployment-sources-iac](../../../../docs/ADR018/deployment-sources-iac.md). `/simplify` extracted `blueprintKeyValueClaimsFreeSlot` and `wireTestEnvGroups`. `apps`, `keyvalue` suites and `make lint` pass. Shipped in `a27dd21e1f`.
