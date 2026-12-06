# w8-routine · m92 — Make PostGIS usable in managed Postgres

**Worker:** worker8 **Goal:** ordinary managed PostgreSQL app connections can complete PostGIS migrations and geospatial queries. **Status:** done (2026-12-04)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t008 | [Build the per-major operand image and extension allowlist (ADR092)](done/t008.md) — **DONE** (carried by w21/m584) | 240m | — |
| t001 | [Supply compatible pinned PostGIS operand images](done/t001.md) — **DONE** (carried by w21/m584) | 70m | t008 |
| t002 | [Reconcile PostGIS in the existing application Database child](done/t002.md) — **DONE** (already met by w21/m584 and w21/m586) | 45m | t001 |
| t003 | [Audit shared image, extension and lifecycle callers](done/t003.md) — **DONE** | 35m | t002 |
| t004 | [Verify Render parity across database consumers](done/t004.md) — **DONE** | 20m | t003 |
| t005 | [Simplify the changed supply and reconciliation code](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Test actual PostGIS supply activation and existing data](done/t006.md) — **DONE** | 45m | t004 |
| t007 | [Accept fresh native migrations and close the milestone](done/t007.md) — **DONE** | 20m | t005, t006 |

**Total:**8 tasks/490m. [Finding](finding.md) · [complete evidence](evidence/cli-sweep403/README.md).

## Definition of done

Reviewed compatible PostGIS operand supply plus retained CNPG application-Database reconciliation makes the original migration and real spatial data/distance/GiST operations work under normal app identities. Maintained real CNPG/image/SQL checks cover supported major/architecture/patch boundaries, default/custom names and a controlled owned pre-fix existing-parent transition without data/extension loss. Vector, pg_stat_statements, hstore, export/restore compatibility, retention, suspension and optional extension-status behavior remain correct. After publication both native clients' fresh permitted Free migrations and spatial queries pass; exact cleanup preserves baselines/quota and removes own connection material. Distinguish integration from hosted acceptance and retain unverified limits. Code alone does not close the milestone.

## Source + Goal linkage

- **Source:** Authorized functional CLI sweep403,2026-10-17: both unchanged native psql clients fail the original PostGIS migration on one fresh Bex-created Free PostgreSQL18.6 database; independent SQL/hstore/point controls pass and four catalogs remain identical.
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md), [managed data ADR009](../../../../docs/ADR009-postgresql-management.md) and [ADR018](../../../../docs/ADR018-render-parity.md): supported geospatial migrations should work through ordinary managed database connections.
- **Expected outcome:** Applications can store/query geospatial data without installing server libraries themselves or changing authority/CLI requests.
- **Why now:** Actual catalog absence and two matching native errors establish this separate gap while vector and ordinary extension/SQL behavior already work. No PostGIS repair is scheduled in the searched board/history.
- **Render parity:** Included because the shared managed database image/extension change reaches REST/GraphQL/MCP/Blueprint/dashboard/native consumers. Core PostGIS activation only; no general extension catalog/API product.

## 解除阻塞复核（2026-10-29，基于 `99ddf393061a`）

- **涉及 ID：** w8-routine/m92；共用 m92/design.md 的供应与上线门槛。
- **结论来源：** 现有 Render parity 规则和官方 postgresql-extensions 表复核。按各 major 支持范围提供扩展、普通 owner 按需 `CREATE EXTENSION` 是既定目标；不能以只提供 PostGIS 或默认全预装作为无签字的替代。
- **工程方案：** 采用 m92/design.md 的 1(b)+2(b)：按 major 维护兼容 CNPG 的共享 operand，受限 allowlist 激活并保留现有权限边界。pg_similarity 仅 13–15、pg_duckdb 16+、pg_partman 14+ 且无后台 worker、TimescaleDB 仅 Apache 功能；每项原真实 SQL/恢复/版本验收保留。
- **真正剩余门槛：** 新 operand / preload 会重启既有数据库，这是需要用户接受的生产影响；待单独讨论全库滚动切换及窗口。w7/m156 已把 CNPG manager 升级为 1.30.1 且原地更新，不应再声称可以顺带等待尚未发生的 m65 升级。
- **worker 下一步：** 用户明确 rollout 后，先在隔离环境验证各 major、扩展权限/备份恢复和数据保留，再分批 rollout 并逐项验收。当前没有新 rollout 授权，继续 blocked；不把推荐写成用户决定。


## 用户决定（2026-10-29，`/unblock w8-routine` 主题 2）

- **涉及 ID：** w8-routine/m92、m104、m109、m110、m111、m112
- **结论来源：** 用户明确决定，补充上一条「当前没有新 rollout 授权」的复核记录。用户先问「Render 是怎么做的」，然后选择方案；之后指出「Render 公开的只是按库 CREATE EXTENSION 这一层契约，背后靠白名单机制放行非 trusted 扩展，需要写 ADR」。
- **结论：** 采用 [ADR092](../../../../docs/ADR092-postgres-extension-supply.md)：每个大版本一个 bex 自建 operand 镜像，内置全部 6 个扩展；owner 按需 `CREATE EXTENSION`；用封闭白名单（supautils 或 pgextwlist，按 ADR 的 5 条性质验证后选定）放行非 trusted 扩展。这与上一条记录的工程方案 1(b)+2(b) 一致。
- **重启已获批准：** 用户批准为采用新镜像对全部托管 Postgres pod **滚动重启一次**。CNPG 1.30.1 已由 w7/m156 原地升级完成，不再与 m65 合并。上一条的「剩余门槛：需要用户接受重启」已解除。
- **剩余门槛：** 无用户门槛。worker 从 [t008](done/t008.md) 开始：先在隔离环境按 ADR092 D3 验证各大版本，再按 D4 低峰滚动并逐项验收。


## Qualification scope correction — 2026-10-31

The historical3f38 ARM64/local-CNPG1.27 results remain useful partial evidence, but do not satisfy the complete ADR092 D3 matrix: the old restore check removed the Timescale fixture and accepted the restored IMMV as an ordinary table; the CNPG fixture did not retain actual Free resources or bind the current1.30.1 manager. The stronger checks preserve the whole dataset, require incremental maintenance after restore, retain ordinary-owner failures, and distinguish platform recovery. No production image is adopted and no complete matrix success is claimed. The initial bounded canonical PG13 build stopped at its disk-allocation guard before SQL; the revised6GiB plan has not run because its required host reserve does not fit. Source refinements and full operator validation are in progress; live/native acceptance remains open.

## Shipped source checkpoint — 2026-10-31

The complete restore/resource gate repair shipped in`fa85c44184ffa59879b8c1a77c991e3ce87fa028`; full operator tests (244envtests) and all-module lint/reachability passed for that slice. [Source evidence](evidence/complete-operand-gate-repair-20261031/README.md) preserves the earlier failures and exact changes. This supersedes the preceding “source refinements … in progress” wording only: whole-data ordinary-owner restore, maintained IMMVs, current CNPG/Free limits, every supported major/both architectures, immutable artifact review and production/hosted adoption remain open. The restore gate deliberately retains any ordinary-owner failure rather than counting the separate platform recovery as success.

## Actual owner-restore gate and bounded consumer — 2026-10-31

[Reviewed restore consumer and complete evidence](evidence/owner-restore-consumer-20261031/README.md) close the missing maintained IMMV-sidecar consumer gap for its explicitly bounded archive scope. Eleven protocol tests, four mutation controls and root's real PostgreSQL15.13 transaction/data/non-superuser/large-object-refusal checks pass; exact local cleanup is recorded. This is partial implementation, not t008 completion.

The actual PG14 arm64 job124586881316 in run41196538568 fails at ordinary-owner timescaledb_pre_restore (`permission denied to set parameter "timescaledb.restoring"`). Matching upstream invoker functions, PGC_SUSET and catalog COPY requirements explain the gap; pgextwlist only elevates extension utility operations. Per ADR092 D3 and t008 step1, stop adoption and park this milestone until a supported upstream raw owner-restore capability satisfies the complete criterion without broad catalog rights or actor substitution. The proposed owner-portable export experiment is unimplemented and does not satisfy that criterion. Current CNPG1.30.1/Free, all-major/both-architecture artifact qualification and original hosted DoD remain open. The single rolling restart is already approved; no repeated user-decision gate is introduced.

## Hosted re-check — 2026-11-01 (`/qa-find-bugs-cli` loop sweep 3093, pin `ea5a901daf6b`)

A fresh Free PG18 (`qa-20261101-3093-pgx`, `dpg-dbjbcjluhrks73c4dong`) still runs the stock operand (`PostgreSQL 18.6 (Debian 18.6-1.pgdg11+2)`, `shared_preload_libraries = pg_stat_statements`): 48 available extensions, `vector` 0.8.6 works, and `CREATE EXTENSION postgis` / `timescaledb` → `extension … is not available`. Consistent with t008's unadopted image (ADR092 D4 rolling restart pending); nothing new to file. Fixture deleted by ID (`GET` 404).

## CI sweep — 2026-11-05 (from w6, `/loopx`-independent)

- `pg-operand-image` has never passed on main. `acde09993` fixed the gate's extension order (`timescaledb` before `pg_duckdb`, duckdb/pg_duckdb#934), so PG 16/17/18 no longer fail on `time_bucket`.
- Run 42019084199: PG 13/14/15 stop at the fatal ordinary-owner restore check as intended (this milestone's upstream gate, left fatal on purpose); PG 16/17/18 now crash the server right after creating all extensions — filed as [w8-routine/234](../234.md).
- The images are still unreferenced (`bexOperandImages` is empty), so production Postgres is unaffected.

## Re-homed adoption — 2026-11-23 (`/pmx what are verified to w21`)

- **Affected IDs:** w8-routine/m92 (t008, t001); shared with m104, m109, m110, m111, m112.
- **Source:** verified evidence, not a user decision. `pg-operand-image.yml` run `45019148603` (2026-11-22) failed on all six majors at one step only, the ordinary-owner restore at `deploy/pg-operand/check.sh:193` (`permission denied to set parameter "timescaledb.restoring"`); every allowlisted extension had been created and used before it, and the platform restore after it passed. The loop at `.github/workflows/pg-operand-image.yml:168` runs arm64 first under `bash -e`, so the amd64 leg has never run. 12 runs since 2026-11-04 failed; nothing was published.
- **Chosen behavior (the plan's recommendation under ADR008 § Render parity first and AGENTS.md "Never park parity work on an optional decision"):** gate each extension on its own; one that fails ADR092 D3 property 5 stays out of the allowlist instead of holding back the image. No allowlisted extension loses property 5, so D3's rule against weakening a property holds. The user's 2026-10-29 decision (image, on-demand activation, one approved rolling restart) is unchanged.
- **Where the work goes:** [w21/m584](../../../w21/done/m584/README.md) carries t008's remaining qualification and publication and t001's adoption. This milestone keeps t002–t007 (PostGIS reconciliation and acceptance).
- **Remaining gate:** w21/m584 closes. Its t006 then closes t008 and t001 here as carried by m584 and resumes t002.

## Unblock record — 2026-11-24 (w21/m584 t006)

- **Affected IDs:** w8-routine/m92 t008, t001 (done, carried by [w21/m584](../../../w21/done/m584/README.md)), t002–t007 (todo). **Source:** verified evidence, not a user decision.
- **Finding:** w21/m584 closed. The six gated digests run on every managed cluster in production since pin `f46c44d9ddb1` (2026-11-24). As the default user over the external URL, this milestone's original migration returns srid 4326, `POINT(0 0)` and 111319.491 m. The databases were new Free ones on 15 and 16, the existing `qa-m584-existing-pg18`, and a new database per major 13–18, all disposable. `CREATE EXTENSION postgis` commits as the owner, and a GiST-indexed `geography` table answers the same distance ([ADR092 § D4](../../../../docs/ADR092-postgres-extension-supply.md#d4--rollout-one-rolling-restart-approved)). The approved restart is spent.
- **Remaining gates:** none outside this milestone.
- **Next:** t002, the PostGIS reconciliation in the existing application Database child. Then t003–t007, including the hosted acceptance through both native clients that the definition of done names (m584 used `psql` 18.6 only).

## Closed — 2026-12-04 (`/loopx w8-routine`)

- **t002:** already met. w21/m584 and w21/m586 made PostGIS (and `vector`) the owner's own `CREATE EXTENSION` on every major, with no application Database child on an operand cluster; nothing was left to reconcile.
- **t003, t004:** every create, restore, export, upgrade, replica, suspend and status path reaches the serving operand through one projection, and no API shape changed; the one gap was a maintained real-CloudNativePG check of an existing database's move.
- **t005, t006:** `TestAnExistingDatabaseMovesOntoTheOperandOnCNPG` (`b8496a0f81`) fills that gap. It proves that a database made on the upstream image keeps its rows and its `vector`, `hstore` and `pg_stat_statements` through the move, with one restart, and its owner then runs PostGIS. It also proves that PostGIS fails without the binary or without the allowlist. `cnpg-operator-qualify.yml` run 47321649784 passed it on arm64 and amd64.
- **t007:** at production pin `5eeb1d06dec8`, both native clients ran the original migration and a GiST-indexed spatial table, with the expected values, on a Free 15 with custom names and a Free 18 with default names in `bex-canary` (both disposable). The 15 kept its data and answers across suspend, resume and an upgrade to 18 (PostGIS 3.6.4 → 3.7.0) ([ADR092 § D4](../../../../docs/ADR092-postgres-extension-supply.md#d4--rollout-one-rolling-restart-approved)).
- **Moved out:** `pg_failover_slots` for 13–16 HA publishers, which w34-routine/m543 had assigned here as the operand's owner, is now [w8-routine/420](../420.md).

