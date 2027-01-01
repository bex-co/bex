# w33 · m960 — Dropping an env var from `render.yaml` stops the Blueprint managing it

**Worker:** worker33 **Goal:** a variable removed from a service's `envVars` in the file stays on the service with its value, as on Render, and from the next sync on is an ordinary variable: not Blueprint-managed on any surface, editable and removable. **Status:** done (2026-12-31)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A declared env-var set that shrank plans an update instead of `no_changes` — **DONE** | 45m | — |
| [t002](done/t002.md) | The sync rewrites the declared set and keeps the value on the service — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Reads and writes treat the dropped variable as unmanaged — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Replay the definition of done on production — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 10m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Eight tasks, 190m (3h10m).

## Definition of done

A Blueprint-managed service declares `KEEP` and `DROP`; the file then drops `DROP`:

- The plan is not `no_changes`: it names the service and its `envVars`.
- After the sync, `DROP` keeps its value on the service; `bex.co/blueprint-env` lists `KEEP` only; REST, GraphQL and MCP list `DROP` without `managedBy: blueprint`, and a single-variable edit, a whole-set write and a delete of `DROP` behave as for any unmanaged variable.
- The same file then plans `no_changes`.
- Replayed on production in `bex-canary` with a disposable Blueprint.

## Source + Goal linkage

- **Source:** [QA finding w34-routine/548](source.md), transferred by `/pm-brainstorm one aspect of render parity to w33` (what a Blueprint manages), item 3, 2026-12-10, re-verified on `origin/main` `d3d1bc4c3e` with a throwaway test on the onboarding harness: after the file drops `DROP`, the plan reads `no_changes` and the service still carries `bex.co/blueprint-env: "DROP,KEEP"`, so `secrets.declaredByBlueprint` keeps reporting `DROP` as `managedBy: blueprint`. The finding's `409 ENV_VAR_MANIFEST_MANAGED` lock no longer exists (env-var writes were reworked by w33/m803 and w33/016); the stale ownership record remains.
  - Cause: `PlanBlueprintResource` (`lego/backend/internal/apps/blueprint_state_plan.go`) asks only whether applying the spec changes `App.Spec`, and `mergeBlueprintEnv` deliberately keeps undeclared literals, so a shrinking declared set is never a change.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Render ([infrastructure-as-code](https://render.com/docs/infrastructure-as-code), read 2026-12-10): removing a definition from the file leaves "the now-unmanaged resource" in place, and an adopted resource "retains any existing environment variable values that aren't overwritten by the Blueprint". The [ADR018 row](../../../../docs/ADR018/deployment-sources-iac.md) "Blueprint / `render.yaml` IaC".
- **Expected outcome:** a variable the file no longer mentions behaves like any variable the customer set by hand.
- **Why now:** today it stays Blueprint-owned for good: every surface keeps reporting it as managed, and the whole-set write's Blueprint rules keep treating it as the file's.
- **Render parity:** included, because env-var reads and writes on REST, GraphQL, MCP and the dashboard change.
- **Left in w34-routine:** 404's remaining half (a legacy Blueprint-managed service without `bex.co/blueprint-env`, and `SetEnvVar` disagreeing with `SetEnvVars`); its ad-hoc `deploy` half went with w36/m950.

## 解阻记录 2026-12-30（复核证据，`/unblock w33`）

- **条件早已满足：** 生产当前的 pin 带着 `9c29d1dc96`（`git merge-base --is-ancestor`）。它没有自动恢复，推断是因为 `/loopx` 对同一个条件只派发一次，本机记录显示它已被派发过，而 board 自 2026-12-10 起没有任何结果。
- **worker 下一步：** t004，在 `bex-canary` 用一次性 Blueprint 重放完成条件，记录各界面的回答，删除并确认 `404`，再做 t008。

## Results (2026-12-31)

**Production, `bex-canary`** at `6a7307d2dd9f`, which carries `9c29d1dc96` and the later changes to the Blueprint write path. The Blueprint read [`examples/retained-env/render.yaml`](../../../../examples/retained-env/render.yaml) (five variables) and then [`dropped.yaml`](../../../../examples/retained-env/dropped.yaml) beside it, which drops `CLICKME`, `EXTRA` and `MESSAGE`, so nothing was pushed.

- **The drop, seven times:** planned and approved over REST, MCP (`update_blueprint`, `plan_blueprint`, `approve_blueprint`), GraphQL and the dashboard's **Manual sync** and **Approve**; applied at once by the REST, GraphQL and MCP sync. In between, the fuller file declared all five again.
  - Each plan was `planned`: one `update` of the service, `envVars` with `released: [CLICKME, EXTRA, MESSAGE]`, "stops managing environment variables CLICKME, EXTRA, MESSAGE, kept on the service". The sync's page lists the three as no longer managed and kept.
  - After each, `bex.co/blueprint-env` read `KEEPME,WHOAMI_PORT_NUMBER`. The three kept their values.
  - No drop opened a deploy. The service's 14 deploys are its first, six re-declares and seven edits.
  - The same file then planned `no_changes` on REST, GraphQL and MCP. Syncing it again opened no deploy.
- **Reads:** REST (list and single), GraphQL `envVars` and MCP (`list_env_vars`, `get_env_var`) gave the three without `managedBy`, and the two kept ones with `managedBy: blueprint`. The Environment tab shows its Blueprint badge on those two only.
- **Writes to the dropped variables:** a single edit, a delete, and a whole-set write that leaves one out behaved as for any variable on REST, GraphQL and MCP; the dashboard's editor changed one and deleted another in one save. The record did not move, and the file still planned `no_changes`. A later sync left an edited value alone.
- **Tests:** with the plan's check or the reads' use of the record taken out, `TestADroppedEnvVarPlansAnUpdateAndTheSyncStopsManagingIt`, `TestBlueprintEnvRecordChange` and `TestARetainedLiteralListsAsAnOrdinaryVariable` still fail.
- **Fixtures**, Free, $0, 8 minutes: `srv-dcrl9kj7ookc73f01gc0` and the Blueprint `exs-dcrl9k72ad5s73f2f9l0` (disposable). Both were deleted and answered `404`; the file makes no project or group, and none was left.
