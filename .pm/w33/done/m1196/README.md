# w33 · m1196 — Show which Postgres read replicas a Blueprint sync removes and adds

**Worker:** worker33 **Goal:** Before approval, a reviewer can name every replica that will disappear or be created. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Compute replica additions and removals by name — **DONE** | 40m | — |
| [t002](done/t002.md) | Keep named changes in the saved plan and existing plan reads — **DONE** | 40m | t001 |
| [t003](done/t003.md) | List removed and added replicas under their database action — **DONE** | 40m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 35m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

7 tasks, about 3h25m including 2h of implementation.

## Definition of done

- For an existing database with replicas `east` and `west`, a plan specifying `west` and `reporting` shows removal of `east` followed by addition of `reporting`. A rename produces the same remove and add pair.
- `readReplicas: []` lists every removal. Omission preserves the existing set. Reordering alone never produces a removal or addition.
- The same names appear on the review page and in the saved sync after apply, even though the live database has changed. One database action still owns the state and any failure reason. Older records remain readable.
- The shared plan detail agrees across the dashboard, GraphQL and the REST and MCP responses that expose actions. Existing apply, billing and replica lifecycle semantics stay intact.

## Source + Goal linkage

- **Source:** Blueprint sync review, item 1, 2026-12-14. Independently checked against bex `29aeec6e94` and [Render’s public dashboard](https://dashboard.render.com/) bundle `index-DIMk472h.js` (SHA-256 prefix `05b1d24956d26063`). [Render’s Blueprint reference](https://render.com/docs/blueprint-spec#database-replicas) specifies the consequences of replacement, omission and an empty list. The [captured dashboard](../../../../docs/render-artifacts/blueprint-pages.md#L127) and `UpdateDatabaseReadReplicas` (`uP`) in the current bundle compare names, then list removals in the old order and additions in the new order under one action.
- **Current behavior:** `ApplyBlueprintDatabaseSpec` in `lego/backend/internal/apps/blueprint_plan.go` replaces a present list. `blueprint_state_plan.go` passes both specifications to `enrichDatabaseFieldChanges`, but `blueprint_plan_values.go` supplies no replica names. `blueprint-sync-actions.tsx` falls back to the field label. w3-routine/m719 added field sentences. w5/m1058 covers replica cleanup and billing, and w5/m1055 covers addressing replicas by ID. Neither owns these review details.
- **Goal linkage:** [ADR008, Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR018, Blueprint / `render.yaml` IaC](../../../../docs/ADR018/deployment-sources-iac.md#L23) and [Managed Postgres, HA · failover · read replicas](../../../../docs/ADR018/managed-postgres.md#L38).
- **Expected outcome:** A person and an agent can distinguish a destructive replacement from a pure addition using the plan alone.
- **Why now:** Approval already applies removals. A generic update can conceal the loss of a read endpoint, even when the number of replicas stays constant.
- **Scope:** Keep the stored action array aligned with its state array. The replica list is a single changed field.
- **Render parity:** Included because reviewers and API clients receive more precise plan information.

## Verification, 2026-12-15

- The [public client comparison](../../../../docs/render-artifacts/blueprint-pages.md#postgres-read-replica-changes) records the matching Render bundle and Blueprint rules. No signed-in Render sync or hosted bex database was used.
- `TestBlueprintReplicaChanges` used the planner on an approved database with a simultaneous disk increase. The original code failed replacement, rename, replace-all, clear and add. It now preserves both list orders and excludes unchanged names. Reordering generates no member changes. Omitting or keeping the same list leaves only the disk field in the update.
- `TestBlueprintReplicaChangesSurviveApprovalPG` used local PostgreSQL 17 for the plan and history, with a fake cluster. REST and MCP returned matching `rawPlan.actions` for replacement and clear-all. The GraphQL sync-page read kept the same single database action and member changes as its state moved from created to success. We checked the applied database spec after each approval. All three validation adapters refused an ineligible free database. Earlier path-only records still decode.
- Loaded the four GraphQL action and state results in the production review and sync components in local Chromium at 1280 × 844 and 390 × 844. Names, ordering and parent links agreed across approval, with no horizontal overflow. A simulated failure kept one reason beside a disk and replica change. A historical field retained its generic label. The six initial failing dashboard cases pass. The sentences are localized in all eight dashboard languages.
- Simplify review consolidated the GraphQL action selection and tightened the field and state assertions. All 222 Blueprint dashboard tests passed. The backend suite, Go lint, dashboard lint and all 17,893 dashboard tests passed. No apply, replica lifecycle, billing or approval behavior changed.
