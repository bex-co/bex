# w8-routine · m104 — Supply pg_partman for ordinary partition migrations

**Worker:** worker8 **Goal:** app owners can install and use the documented partition-management extension. **Status:** done (2026-12-04)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Supply pinned SQL-only pg_partman in compatible serving operands](done/t001.md) — **DONE** (carried by w21/m584) | 70m | — |
| t002 | [Audit shared image selection and existing database lifecycles](done/t002.md) — **DONE** | 30m | t001 |
| t003 | [Verify documented Render behavior across database consumers](done/t003.md) — **DONE** | 20m | t002 |
| t004 | [Simplify the changed extension supply](done/t004.md) — **DONE** | 15m | t003 |
| t005 | [Test real extension installation partitions and retained data](done/t005.md) — **DONE** | 45m | t003 |
| t006 | [Accept original native migrations and close the milestone](done/t006.md) — **DONE** | 20m | t004, t005 |

**Total:**6 tasks/200m. [Finding](finding.md) · [complete evidence](evidence/cli-sweep428/README.md).

## Definition of done

Compatible reviewed immutable SQL-only pg_partman supply for PostgreSQL14..18 permits normal app-owner on-demand installation and real partition generation, routing and manual maintenance with the background worker disabled. Maintained real CNPG/image/SQL proof covers supported architecture/base/patch choices, default/custom identities/schemas, controlled existing-parent transition and retained data/extension configuration. PG13 and existing vector/pg_stat_statements, restore/upgrade/reconcile/suspend behavior remain correct. After publication both clients' unchanged permitted Free migrations and actual partition operations pass, exact cleanup preserves baselines/quota and removes own material, and unexercised limits remain explicit. Implementation alone does not close this milestone.

## Source + Goal linkage

- **Source:** Authorized ordinary functional CLI sweep428,2026-10-17: both native SQL clients fail pg_partman installation on a fresh owned Free PostgreSQL18.6, with matching catalogs and healthy extension/partition controls. A separate ordinary-owner localPG17 SQL-only reference works.
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md), [managed PostgreSQL ADR009](../../../../docs/ADR009-postgresql-management.md), [Render parity ADR018](../../../../docs/ADR018-render-parity.md): supported app migrations should work through normal managed database connections.
- **Expected outcome:** Partition-management migrations and maintenance run without server-file workarounds or changed app authority.
- **Why now:** Two original failures and actual missing catalog entry establish a distinct supply gap; no existing pg_partman work was found. Coordinate the shared image rollout with [m92](../m92/README.md); The m92 plan does not establish pg_partman supply in its future candidate images.
- **Render parity:** Included because shared database image supply reaches native/REST/GraphQL/MCP/Blueprint/dashboard consumers. No extension-management product or automatic background-worker service is introduced.

## 解除阻塞复核（2026-10-29，基于 `99ddf393061a`）

- **涉及 ID：** w8-routine/m104；共用 m92/design.md 的供应与上线门槛。
- **结论来源：** 现有 Render parity 规则和官方 postgresql-extensions 表复核。按各 major 支持范围提供扩展、普通 owner 按需 `CREATE EXTENSION` 是既定目标；不能以只提供 PostGIS 或默认全预装作为无签字的替代。
- **工程方案：** 采用 m92/design.md 的 1(b)+2(b)：按 major 维护兼容 CNPG 的共享 operand，受限 allowlist 激活并保留现有权限边界。pg_similarity 仅 13–15、pg_duckdb 16+、pg_partman 14+ 且无后台 worker、TimescaleDB 仅 Apache 功能；每项原真实 SQL/恢复/版本验收保留。
- **真正剩余门槛：** 新 operand / preload 会重启既有数据库，这是需要用户接受的生产影响；待单独讨论全库滚动切换及窗口。w7/m156 已把 CNPG manager 升级为 1.30.1 且原地更新，不应再声称可以顺带等待尚未发生的 m65 升级。
- **worker 下一步：** 用户明确 rollout 后，先在隔离环境验证各 major、扩展权限/备份恢复和数据保留，再分批 rollout 并逐项验收。当前没有新 rollout 授权，继续 blocked；不把推荐写成用户决定。


## 用户决定（2026-10-29，`/unblock w8-routine` 主题 2）

- **涉及 ID：** w8-routine/m92、m104、m109、m110、m111、m112
- **结论来源：** 用户明确决定，补充上一条「当前没有新 rollout 授权」的复核记录。用户先问「Render 是怎么做的」，然后选择方案；之后指出「Render 公开的只是按库 CREATE EXTENSION 这一层契约，背后靠白名单机制放行非 trusted 扩展，需要写 ADR」。
- **结论：** 采用 [ADR092](../../../../docs/ADR092-postgres-extension-supply.md)：每个大版本一个 bex 自建 operand 镜像，内置全部 6 个扩展；owner 按需 `CREATE EXTENSION`；用封闭白名单（supautils 或 pgextwlist，按 ADR 的 5 条性质验证后选定）放行非 trusted 扩展。这与上一条记录的工程方案 1(b)+2(b) 一致。
- **重启已获批准：** 用户批准为采用新镜像对全部托管 Postgres pod **滚动重启一次**。CNPG 1.30.1 已由 w7/m156 原地升级完成，不再与 m65 合并。上一条的「剩余门槛：需要用户接受重启」已解除。
- **剩余门槛：** 无用户门槛。本项等 [w8-routine/m92/t008](../m92/done/t008.md) 的共享镜像和白名单落地（上游依赖），之后恢复，完成本扩展的回归和线上验收。

## Shared operand qualification checkpoint — 2026-10-31

The corrected shared operand/restore source and maintained tests shipped in `fa85c4418`. Historical SQL results remain partial evidence: the renewed complete ordinary-owner restore and original IMMV maintenance checks, actual CNPG 1.30.1 with Free resources, every supported major on both architectures, published-artifact review/adoption and this milestone's original hosted SQL acceptance remain open. The dependency is qualified [w8-routine/m92/t008](../m92/done/t008.md) output, not another product or restart decision. Preserve the existing ADR092 D4 single rolling-restart approval, every original DoD and all prior evidence.

## Unblock record — 2026-11-24 (w21/m584 t006)

- **Affected IDs:** w8-routine/m104. **Source:** verified evidence, not a user decision.
- **Finding:** w8-routine/m92/t008 was the gate: qualified per-major operand images and the allowlist. [w21/m584](../../../w21/done/m584/README.md) carried it and closed. `pg-operand-image.yml` run `45254127793` gated every major on arm64 and amd64, each extension's owner restore on its own (`deploy/pg-operand/matrix.json`). Production runs the six digests on every managed cluster since pin `f46c44d9ddb1` (2026-11-24). `pg_partman` is admitted on 14–18 (`admittedExtensions`, `lego/operator/internal/controller/database_operand.go`). The ADR092 D4 restart is spent, so using it needs no other restart.
- **Remaining gates:** none outside this milestone.
- **Next:** t001: what it supplies (SQL-only `pg_partman`, no background worker) is in the image, so verify and record that rather than build it, then t002–t006 and the hosted acceptance.

## Closed — 2026-12-04 (`/loopx w8-routine`)

- **t001:** already met, carried by w21/m584, w3-routine/m702 and w3-routine/m748. Every pinned operand from 14 carries PGDG's pg_partman (5.5.0 on 14 and 15, 5.5.1 on 16–19), with the worker's library never preloaded and not loadable by the owner. 13 carries none. The allowlist admits it on 14–19, and the after-create script grants the owner `part_config` in the schema the owner chose.
- **t002, t003:** every create, restore, export, upgrade, replica, suspend and status path reaches the serving operand, pg_partman needs no preload, and no API shape changed. Render's "Database must have been created after February 5, 2026" has no bex counterpart, because every bex database is newer. The one gap was a maintained real-CloudNativePG check of pg_partman on a database that existed before the move.
- **t004, t005:** `TestAnExistingDatabaseMovesOntoTheOperandOnCNPG` (`6531e2a6be`) fills that gap. It runs the original migration, id- and time-range partitions, routing, the owner's maintenance and retention, and checks that no worker runs. It also proves that pg_partman is missing from the upstream image. `cnpg-operator-qualify.yml` run 47408697115 passed it on arm64 and amd64.
- **t006:** at production pin `3c628aa47aea`, both native clients ran the original migration and real partitions in `bex-canary` (both disposable). A Free 15 with custom names kept everything across suspend, resume and an upgrade to 18 (5.5.0 → 5.5.1). A Free 18 used default names, and its owner dropped pg_partman and created it again.
- **Filed:** [w8-routine/421](../421.md). A plain `CREATE EXTENSION IF NOT EXISTS pg_partman` (or `postgis`) fails once the extension lives in another schema, because pgextwlist runs the after-create script even when the create was skipped.

