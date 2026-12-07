# w8-routine · m111 — Make documented text similarity usable in managed Postgres

**Worker:** worker8 **Goal:** ordinary applications can use documented PostgreSQL13–15 text-similarity functions and operators. **Status:** done (2026-12-04)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Supply pinned pg_similarity for the documented PostgreSQL majors](done/t001.md) — **DONE** (carried by w21/m584) | 40m | — |
| t002 | [Make text matching usable through normal application connections](done/t002.md) — **DONE** (carried by w21/m584) | 35m | t001 |
| t003 | [Audit the shared supplier and database lifecycles](done/t003.md) — **DONE** (Blueprint gap filed as w8-routine/422) | 35m | t002 |
| t004 | [Verify Render parity across database authoring surfaces](done/t004.md) — **DONE** | 20m | t003 |
| t005 | [Simplify managed text-matching delivery](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Test actual similarity functions, operators and lifecycle neighbors](done/t006.md) — **DONE** | 55m | t004 |
| t007 | [Accept both native migrations and close milestone](done/t007.md) — **DONE** | 20m | t005, t006 |

**Total:**7 tasks/220m.

## Definition of done

On the documented managed PostgreSQL13–15 operands, both unchanged native clients' original CREATE EXTENSION IF NOT EXISTS pg_similarity commands exit0 and normal applications execute real similarity functions/operators with independently expected results. Reviewed immutable CNPG-compatible packages and managed activation preserve existing vector, pg_stat_statements, data, readiness and shared export/backup/client behavior. Preserve the13–15 contract boundary and explicitly verify/document existing-parent, restore/import/export/upgrade and major-transition constraints. Actual image/CNPG/SQL regressions fail before/pass after; fresh hosted acceptance, required checks and exact cleanup pass. Record actual version/architecture/lifecycle limits. Local compilation or catalog presence alone does not meet this definition.

## Source + Goal linkage

- **Source:** [Functional native CLI sweep450 finding](finding.md), complete evidence (`evidence/cli-sweep450/`, purged from git 2026-11-04): both migrations exit1 with missing package/control file, both ordinary SQL controls and a real source-compiled local function/operator reference pass.
- **Goal linkage:** [ADR008 usable hosting](../../../../docs/ADR008-vision.md), [ADR009 managed PostgreSQL](../../../../docs/ADR009-postgresql-management.md), [ADR018 Render compatibility](../../../../docs/ADR018-render-parity.md).
- **Expected outcome:** Applications can use documented text-similarity migrations and SQL through their existing database and unchanged clients.
- **Why now:** Both native consumers connect and execute ordinary SQL, but the documented module is absent. Package delivery, normal usability and lifecycle/major compatibility require coordinated work.
- **Render parity:** Included because the database capability is tenant-visible across REST/GraphQL/MCP/dashboard/Blueprint authoring. Preserve fields/errors/selectors and coordinate the existing shared supplier work from m92/m104/m109/m110; those separate modules do not provide this consumer.

## 解除阻塞复核（2026-10-29，基于 `99ddf393061a`）

- **涉及 ID：** w8-routine/m111；共用 m92/design.md 的供应与上线门槛。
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

- **Affected IDs:** w8-routine/m111. **Source:** verified evidence, not a user decision.
- **Finding:** w8-routine/m92/t008 was the gate: qualified per-major operand images and the allowlist. [w21/m584](../../../w21/done/m584/README.md) carried it and closed. `pg-operand-image.yml` run `45254127793` gated every major on arm64 and amd64, each extension's owner restore on its own (`deploy/pg-operand/matrix.json`). Production runs the six digests on every managed cluster since pin `f46c44d9ddb1` (2026-11-24). `pg_similarity` is admitted on 13–15 (`admittedExtensions`, `lego/operator/internal/controller/database_operand.go`). The ADR092 D4 restart is spent, so using it needs no other restart.
- **Remaining gates:** none outside this milestone.
- **Next:** t001: the package is in the image, so verify and record that rather than build it, then t002–t007 and the hosted acceptance.

## Progress — 2026-12-04 (`/loopx w8-routine`)

- **t001, t002: already met** by w21/m584. The pinned 13, 14 and 15 operands carry PGDG's `postgresql-<major>-similarity` `1.0-9.pgdg12+2`, and the allowlist admits it there. On each digest, under the operator's Free projection, an ordinary owner's original `CREATE EXTENSION IF NOT EXISTS pg_similarity;` exits 0. The finding's Levenshtein cases equal an independent byte-level model. CloudNativePG's upstream 15 image fails with the finding's missing control file ([done/t001.md](done/t001.md), [done/t002.md](done/t002.md)).
- **t003: the 13–15 → 16+ upgrade needs nothing new.** No operand from 16 carries pg_similarity, and `pg_upgrade` refuses a cluster that references its library. w3-routine/m676 already refuses that upgrade before any downtime on REST, GraphQL and MCP (409 `POSTGRES_UPGRADE_EXTENSIONS_BLOCKED`), and `databaseExtensions` marks it blocking. The owner drops it first, and `CASCADE` keeps the rows. pg_similarity has no metadata to carry, unlike m110's IMMVs. One path skips the check: a Blueprint's `postgresMajorVersion` move, filed as [w8-routine/422](../422.md). Documented in [ADR009 § pg_similarity](../../../../docs/ADR009-postgresql-management.md#pg_similarity-text-similarity-on-postgresql-1315-w8m111) ([done/t003.md](done/t003.md)).
- **t004:** consistent with Render. Render's table now lists pg_similarity on 13+ with no 16+ note, which [w3-routine/183](../../../w3-routine/done/183.md) owns ([done/t004.md](done/t004.md)).
- **t005:** `/simplify` ([done/t005.md](done/t005.md)).
- **t006:** `TestAnExistingDatabaseMovesOntoTheOperandOnCNPG` now runs the finding's command and cases in the moved database on 13–15, after checking that the upstream image lacks pg_similarity. `cnpg-operator-qualify.yml` gains a `major` input. Run 47438262260 (`major` 15) and the push run 47438255591 (18) passed on arm64 and amd64 ([done/t006.md](done/t006.md)).
- **t007:** accepted on production through both native clients, on 15 (custom names), 14 and 13 (default names), including the upgrade refusal on every surface and a 15 → 18 upgrade after the drop ([done/t007.md](done/t007.md)).

