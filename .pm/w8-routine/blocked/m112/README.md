# w8-routine · m112 — Make documented time-series tables usable in managed Postgres

**Worker:** worker8 **Goal:** ordinary applications can use documented Apache-compatible TimescaleDB hypertables and time bucketing. **Status:** blocked — `timescaledb` is in production's image and preload but out of the allowlist (w21/m584, 2026-11-24); needs a captured Render restore of a TimescaleDB export, or the user's decision

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Supply compatible pinned TimescaleDB operands per supported major](t001.md) | 50m | — |
| t002 | [Configure Apache-mode loading and appropriate plan resource bounds](t002.md) | 40m | t001 |
| t003 | [Make normal migrations and own-table time-series SQL usable](t003.md) | 30m | t002 |
| t004 | [Audit data lifecycles and shared serving/export consumers](t004.md) | 45m | t003 |
| t005 | [Verify documented Render parity across authoring surfaces](t005.md) | 25m | t004 |
| t006 | [Simplify time-series operand and configuration delivery](t006.md) | 15m | t005 |
| t007 | [Test real hypertables, UTC bucketing and shared lifecycles](t007.md) | 75m | t005 |
| t008 | [Accept both native migrations and close milestone](t008.md) | 20m | t006, t007 |

**Total:**8 tasks/300m.

## Definition of done

On existing supported managed PostgreSQL13–18, with compatible extension releases reviewed per major, ordinary applications can run both unchanged native CREATE EXTENSION IF NOT EXISTS timescaledb commands with exit0 and use real basic hypertables/time bucketing. Actual physical partition and independent UTC/Unicode/signed data-change results agree. Reviewed immutable CNPG-compatible packages and required loading preserve pg_stat_statements, existing extensions, data, readiness, parameters and appropriate plan bounds. Keep Render's Community-feature exclusion explicit. Verify and document existing-parent, suspend/resume, backup/export/import/restore and compatible-upgrade behavior, including actual hypertable metadata and continued writes. Actual selected-operand/CNPG SQL regressions fail before/pass after; fresh hosted acceptance, required checks and exact cleanup pass. A diagnostic image, source/config strings or catalog presence alone cannot close the work. Record actual version/architecture/lifecycle limits.

## Source + Goal linkage

- **Source:** [Functional native CLI sweep453](finding.md), [complete evidence](evidence/cli-sweep453/README.md): both migrations fail1 with package/control-file unavailability while both ordinary SQL controls and a real Apache-mode hypertable reference pass.
- **Goal linkage:** [ADR008 usable hosting](../../../../docs/ADR008-vision.md), [ADR009 managed PostgreSQL](../../../../docs/ADR009-postgresql-management.md), [ADR018 Render compatibility](../../../../docs/ADR018-render-parity.md).
- **Expected outcome:** Applications can use documented basic time-series tables and hourly analytics through their existing managed database and unchanged clients.
- **Why now:** A documented module is absent at the normal application boundary. Packaging, loading, plan bounds and metadata-aware lifecycle procedures need coordinated repair rather than a presence-only supplier patch.
- **Render parity:** Included because the capability is tenant-visible across REST/GraphQL/MCP/dashboard/Blueprint database authoring. Preserve current fields/errors/selectors, the closed13–18 set and the Community-feature exclusion. Coordinate common suppliers with m92/m104/m109/m110/m111 without duplicating their distinct consumers.

## 解除阻塞复核（2026-10-29，基于 `99ddf393061a`）

- **涉及 ID：** w8-routine/m112；共用 m92/design.md 的供应与上线门槛。
- **结论来源：** 现有 Render parity 规则和官方 postgresql-extensions 表复核。按各 major 支持范围提供扩展、普通 owner 按需 `CREATE EXTENSION` 是既定目标；不能以只提供 PostGIS 或默认全预装作为无签字的替代。
- **工程方案：** 采用 m92/design.md 的 1(b)+2(b)：按 major 维护兼容 CNPG 的共享 operand，受限 allowlist 激活并保留现有权限边界。pg_similarity 仅 13–15、pg_duckdb 16+、pg_partman 14+ 且无后台 worker、TimescaleDB 仅 Apache 功能；每项原真实 SQL/恢复/版本验收保留。
- **真正剩余门槛：** 新 operand / preload 会重启既有数据库，这是需要用户接受的生产影响；待单独讨论全库滚动切换及窗口。w7/m156 已把 CNPG manager 升级为 1.30.1 且原地更新，不应再声称可以顺带等待尚未发生的 m65 升级。
- **worker 下一步：** 用户明确 rollout 后，先在隔离环境验证各 major、扩展权限/备份恢复和数据保留，再分批 rollout 并逐项验收。当前没有新 rollout 授权，继续 blocked；不把推荐写成用户决定。


## 用户决定（2026-10-29，`/unblock w8-routine` 主题 2）

- **涉及 ID：** w8-routine/m92、m104、m109、m110、m111、m112
- **结论来源：** 用户明确决定，补充上一条「当前没有新 rollout 授权」的复核记录。用户先问「Render 是怎么做的」，然后选择方案；之后指出「Render 公开的只是按库 CREATE EXTENSION 这一层契约，背后靠白名单机制放行非 trusted 扩展，需要写 ADR」。
- **结论：** 采用 [ADR092](../../../../docs/ADR092-postgres-extension-supply.md)：每个大版本一个 bex 自建 operand 镜像，内置全部 6 个扩展；owner 按需 `CREATE EXTENSION`；用封闭白名单（supautils 或 pgextwlist，按 ADR 的 5 条性质验证后选定）放行非 trusted 扩展。这与上一条记录的工程方案 1(b)+2(b) 一致。
- **重启已获批准：** 用户批准为采用新镜像对全部托管 Postgres pod **滚动重启一次**。CNPG 1.30.1 已由 w7/m156 原地升级完成，不再与 m65 合并。上一条的「剩余门槛：需要用户接受重启」已解除。
- **剩余门槛：** 无用户门槛。本项等 [w8-routine/m92/t008](../../done/m92/done/t008.md) 的共享镜像和白名单落地（上游依赖），之后恢复，完成本扩展的回归和线上验收。

## Shared operand qualification checkpoint — 2026-10-31

The corrected shared operand/restore source and maintained tests shipped in `fa85c4418`. Historical SQL results remain partial evidence: the renewed complete ordinary-owner restore and original IMMV maintenance checks, actual CNPG 1.30.1 with Free resources, every supported major on both architectures, published-artifact review/adoption and this milestone's original hosted SQL acceptance remain open. The dependency is qualified [w8-routine/m92/t008](../../done/m92/done/t008.md) output, not another product or restart decision. Preserve the existing ADR092 D4 single rolling-restart approval, every original DoD and all prior evidence.

## The gate that remains after the image — 2026-11-23 (`/pmx what are verified to w21`)

- **Affected IDs:** w8-routine/m112.
- **Source:** verified evidence and the plan's recommendation, not a user decision.
  - The image this milestone waited on moves to [w21/m584](../../../w21/done/m584/README.md), which admits each extension on its own gate. TimescaleDB fails its ordinary-owner restore on every major (run `45019148603`, `check.sh:193`), so m584 ships with `timescaledb` in the image and its preload but out of the allowlist; admitting it later is a reload.
  - A `SECURITY DEFINER` wrapper around `timescaledb_pre_restore()` was considered and **rejected**: that function only sets `timescaledb.restoring` (`sql/maintenance_utils.sql:5-17` upstream), and `pg_restore` then writes `_timescaledb_catalog` and `_timescaledb_config`, which ADR092 deliberately never grants because `bgw_job` names the role a job runs as; a grant there lets the owner schedule a job as the superuser.
  - Render's restore guide ([postgresql-backups](https://render.com/docs/postgresql-backups), read 2026-11-23) runs a plain `pg_restore --no-owner --no-privileges` as the database user and says nothing about TimescaleDB, so whether a Render user can restore a TimescaleDB export is unknown.
- **Recommendation:** capture Render's answer: on a Render PostgreSQL 16 database, as the default user, `CREATE EXTENSION timescaledb`, a hypertable with rows, `pg_dump -Fd`, then `pg_restore --no-owner --no-privileges` into a second database with and without `timescaledb_pre_restore()`.
  - If Render fails too, the owner-restore criterion is stricter than Render: under ADR008, admit `timescaledb` (a reload), record the shared limitation in ADR018, and file the stricter restore as a follow-up.
  - If Render succeeds, read how (catalog ownership, `\dp _timescaledb_catalog.*`, the role's attributes) and match it.
- **Remaining gate:** w21/m584 closes, and a captured Render restore of a TimescaleDB export (needs the user's Render workspace or API key), or the user's decision without it.

## Gate record — 2026-11-24 (w21/m584 t006)

- **Affected IDs:** w8-routine/m112. **Source:** verified evidence.
- **Finding:** [w21/m584](../../../w21/done/m584/README.md) closed. Production runs the bex image on every managed cluster since pin `f46c44d9ddb1`, with `timescaledb` in `shared_preload_libraries` (Apache license) and out of `extwlist.extensions`. As the default user on a new database per major 13–18, `CREATE EXTENSION timescaledb` answers `42501 permission denied to create extension "timescaledb"` / `Must be superuser to create this extension`.
- **Remaining gate:** a captured Render restore of a TimescaleDB export (needs the user's Render workspace or API key), or the user's decision without it. Admitting it afterwards is a reload of `extwlist.extensions`, not a restart.

