# w8-routine · m110 — Make incremental views usable in managed Postgres

**Worker:** worker8 **Goal:** ordinary applications can use documented incremental views on managed PostgreSQL. **Status:** done (2026-12-04)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Supply pinned CNPG-compatible incremental-view packages](done/t001.md) — **DONE** (carried by w21/m584) | 50m | — |
| t002 | [Reconcile preload and normal application activation](done/t002.md) — **DONE** (carried by w21/m584) | 45m | t001 |
| t003 | [Audit lifecycle and incremental-view metadata restoration](done/t003.md) — **DONE** (CloudNativePG patch `0003`, build `bex.4`) | 55m | t002 |
| t004 | [Verify Render capability parity across authoring surfaces](done/t004.md) — **DONE** | 25m | t003 |
| t005 | [Simplify incremental-view delivery](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Test actual immediate maintenance and shared data lifecycles](done/t006.md) — **DONE** | 75m | t004 |
| t007 | [Accept unchanged native migrations and close milestone](done/t007.md) — **DONE** | 20m | t005, t006 |

**Total:**7 tasks/285m.

## Definition of done

On supported managed PostgreSQL13–18, ordinary application connections can run the original native CREATE EXTENSION IF NOT EXISTS pg_ivm command with exit0 and create a real IMMV whose contents update immediately through insert, update and delete. Both unchanged clients produce every independently expected Unicode/signed aggregate snapshot without refresh calls. Reviewed immutable compatible operands supply module/control/SQL/helper files and required preload/application setup. Preserve existing extension catalogs, rows/identity, readiness/parameters and shared backup/export/client/lifecycle behavior. Explicitly validate and document required IMMV metadata handling through restore/import/upgrade. Actual image/CNPG/SQL regressions fail before/pass after, post-publication hosted checks and exact cleanup pass, and actual version/architecture/lifecycle limits are recorded. Local references, configuration strings or catalog presence alone cannot close the milestone.

## Source + Goal linkage

- **Source:** [Native functional CLI sweep447](finding.md), complete evidence (`evidence/cli-sweep447/`, purged from git 2026-11-04): both native enable commands fail1 with missing control file, both ordinary SQL controls and all8 data snapshots pass; a real source-compiled local IMMV reference succeeds.
- **Goal:** [ADR008 usable hosting](../../../../docs/ADR008-vision.md), [ADR009 managed PostgreSQL](../../../../docs/ADR009-postgresql-management.md), [ADR018 Render compatibility](../../../../docs/ADR018-render-parity.md).
- **Expected outcome:** Applications can maintain documented incremental views through their existing managed database and unchanged clients.
- **Why now:** A documented capability is absent from the ordinary operand/configuration. Packaging/preload/activation and metadata restoration require a coordinated repair; a package-presence change alone would leave correctness gaps.
- **Render parity:** Included because the database capability is tenant-visible across REST/GraphQL/MCP/dashboard/Blueprint authoring. Preserve current fields and document Bex's provisioning policy; compose supplier work with m92/m104/m109 without duplicating their distinct consumers.

## 解除阻塞复核（2026-10-29，基于 `99ddf393061a`）

- **涉及 ID：** w8-routine/m110；共用 m92/design.md 的供应与上线门槛。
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

- **Affected IDs:** w8-routine/m110. **Source:** verified evidence, not a user decision.
- **Finding:** w8-routine/m92/t008 was the gate: qualified per-major operand images and the allowlist. [w21/m584](../../../w21/done/m584/README.md) carried it and closed. `pg-operand-image.yml` run `45254127793` gated every major on arm64 and amd64, each extension's owner restore on its own (`deploy/pg-operand/matrix.json`). Production runs the six digests on every managed cluster since pin `f46c44d9ddb1` (2026-11-24). `pg_ivm` is admitted and preloaded on 13–18, and its ordinary-owner restore passed on every major on both architectures (`admittedExtensions`, `lego/operator/internal/controller/database_operand.go`). The ADR092 D4 restart is spent, so using it needs no other restart.
- **Remaining gates:** none outside this milestone.
- **Next:** t001: the package is in the image, so verify and record that rather than build it, then t002–t007, including incremental maintenance after a restore and the hosted acceptance.

## Progress — 2026-12-04 (`/loopx w8-routine`)

- **t001, t002: already met** by w21/m584 (the 13–18 operands), w3-routine/m702 and w3-routine/m748 (19). Every pinned digest carries pg_ivm 1.17 with its helper `pg_ivm_dump_metadata`. An ordinary owner's `CREATE EXTENSION IF NOT EXISTS pg_ivm` exits 0 on each one. The finding's IMMV returns every snapshot its independent model expects, through insert, update and delete with no refresh, and is maintained from sessions that never ran `CREATE EXTENSION`. The evidence is in [done/t001.md](done/t001.md) and [done/t002.md](done/t002.md).
- **t003: one lifecycle gap, an in-place major upgrade.** CloudNativePG's major upgrade (a `PATCH` of `version`) runs `pg_upgrade --link`. That carries the IMMV's rows and its `pgivm.pg_ivm_immv` row, but not its internal triggers, and the row's stored query tree is unreadable on the new major. On the pinned 16 and 18 operands, after `pg_upgrade`, the view stopped following its tables, accepted direct writes, and `pgivm.get_immv_def` failed with `unrecognized token: "TARGETENTRY"`. pg_ivm documents the fix: read the views before `pg_upgrade`, and run `pgivm.restore_immv` after it.
  - bex's CloudNativePG build now does that, with patch `0003` (`deploy/cnpg-operator`, `BEX_REVISION=3`).
    - The major-upgrade Job starts the old server privately, reads each view's definition (`pgivm.get_immv_def`) and whether it is populated, stops the server, and records them in `$PGDATA/pg_ivm_restore.json` before `pg_upgrade` runs.
    - The upgraded primary restores each view in its own transaction, keeps one refreshed `WITH NO DATA` unpopulated, and logs each result under `extension-upgrade`. A view that cannot be restored keeps its rows, and the log gives the exact `DROP TABLE …; SELECT pgivm.create_immv(…)` to recreate it.
    - A capture failure fails the Job before `pg_upgrade` touches the data, as any other pre-upgrade failure does.
  - Run on the real pinned 16 and 18 operands with the patch's own Go code, both views came back correct: the populated one is maintained with 8 triggers, and the unpopulated one stays unpopulated. The record was consumed.
  - The other lifecycle paths need no new code.
    - A logical export: `deploy/pg-operand/export.sh` writes the `pg_ivm_restore.sql` sidecar, and `bex-postgres-restore` applies it. `check.sh` gates this per major on both architectures.
    - Point-in-time recovery and replicas copy physical files, so the triggers come with them.
    - A suspend and resume, and a move onto the operand: a database created before the move never had pg_ivm.
  - `/simplify` (t005) moved the Job's database listing onto CloudNativePG's own `GetAllAccessibleDatabases`, so the build that carries patch `0003` is `bex.4`. `bex.3` (`f6e6954e02`) is never pinned.
  - Qualified on real CloudNativePG, both architectures: `bex.2` failed the new upgrade check (run 47424785241, the IMMV still held its pre-upgrade rows), and `bex.4` passed all three tests (run 47428428060). [done/t006.md](done/t006.md) has the detail.
- **t004:** consistent with Render. Render documents pg_ivm on 13+ through `CREATE EXTENSION` and nothing else, its API and MCP have no extension operation, and no surface changed ([done/t004.md](done/t004.md)).
- **t005:** `/simplify` (`8465e401ab`, [done/t005.md](done/t005.md)).
- **Pinned:** `deploy/gitops/base/cnpg-operator.yaml` names `cnpg-1.30.1-bex.4-8465e401ab…@sha256:76731a8c2bc9…`, which Argo CD syncs from `main` as an in-place manager update with no PostgreSQL restart. t007 checks it on production, then runs the hosted acceptance.

## Closed — 2026-12-04 (`/loopx w8-routine`)

Every definition-of-done clause holds:

- **Supply.** On 13–19, an ordinary owner's original `CREATE EXTENSION IF NOT EXISTS pg_ivm` exits 0, with the module, control file, SQL scripts and helper from the pinned, gated operands, and the preload and allowlist they need (t001 and t002, already met by w21/m584, w3-routine/m702 and w3-routine/m748).
- **Maintenance.** A real IMMV follows insert, update and delete with no refresh. Both unchanged clients produce every independently expected Unicode and signed snapshot (t006, t007).
- **Metadata.** It survives an export and restore (the `pg_ivm_restore.sql` sidecar, gated per major) and an in-place major upgrade. That needed CloudNativePG patch `0003` (build `bex.4`, pinned by `46c1e4d4ff`), documented in ADR009 § pg_ivm, ADR092 § The CloudNativePG build and ADR018 (t003).
- **Tests.** The real-CloudNativePG tests failed before on `bex.2` (run 47424785241) and passed after on `bex.4` (run 47428428060), on both architectures. The major-upgrade test joined the default qualification set (t006).
- **Production.** Accepted with default and custom names, across suspend, resume and a 16 → 18 upgrade, and cleaned up exactly. Version, architecture and lifecycle limits are recorded in [done/t007.md](done/t007.md).
