# w8-routine · m109 — Make documented DuckDB analytics usable in managed Postgres

**Worker:** worker8 **Goal:** ordinary applications can use the documented PostgreSQL16+ DuckDB capability. **Status:** blocked (2026-12-21) — t002–t006 done; production runs pg_duckdb v1.2.3 (pin `c7652b19a3c4` carries `024a83863d`) and t007's second hosted run passed. Left: t001's superuser reset of the databases 1.1.1 broke, which needs production access, then t007 closes the milestone

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Supply a compatible pinned managed-Postgres DuckDB package](t001.md) — **BLOCKED** (v1.2.3 is adopted and in production; left: the superuser reset of the databases 1.1.1 broke, which needs production access) | 65m | — |
| t002 | [Reconcile DuckDB preload and ordinary application usability](done/t002.md) — **DONE** (carried by w21/m584) | 50m | t001 |
| t003 | [Audit shared database lifecycle and other extension suppliers](done/t003.md) — **DONE** | 40m | t002 |
| t004 | [Verify Render parity across database authoring surfaces](done/t004.md) — **DONE** | 25m | t003 |
| t005 | [Simplify managed DuckDB delivery](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Test real managed analytics and missing-package regressions](done/t006.md) — **DONE** (`8f4a1a6a06`, run 50757758325 green on both architectures) | 75m | t004 |
| t007 | [Accept fresh native analytics and close milestone](t007.md) — hosted runs 2026-12-04 and 2026-12-21; the second passed on 1.2.3; closes after t001's reset | 20m | t005, t006 |

**Total:**7 tasks/290m.

## Definition of done

On supported managed PostgreSQL16–18, an ordinary application connection can execute the unchanged native CREATE EXTENSION IF NOT EXISTS pg_duckdb command with exit0 and use DuckDB for real own-table analytics. Both native clients return independently expected Unicode/signed grouped totals, with actual DuckDB engine-plan evidence. Selected operands contain a reviewed immutable compatible package/dependency closure, required preload/application configuration and appropriate plan resource bounds. Existing vector/pg_stat_statements/normal SQL, data/identity, parameters, backup/export/client and lifecycle behavior are preserved. Actual image/CNPG regressions fail before/pass after; post-publication fresh hosted checks, exact cleanup and required validation pass. Local references, code/config alone and a catalog-presence check cannot close this milestone. Record actual architecture/version/topology/external-feature limits.

## Source + Goal linkage

- **Source:** [Functional native CLI sweep444 finding](finding.md) and complete evidence (`evidence/cli-sweep444`, purged from git): both native enable commands fail1, both ordinary SQL controls pass and four catalogs omit the package; a real local DuckDB reference succeeds.
- **Goal linkage:** [ADR008 AI-native usable hosting](../../../../docs/ADR008-vision.md), [ADR009 managed PostgreSQL](../../../../docs/ADR009-postgresql-management.md), [ADR018 Render compatibility](../../../../docs/ADR018-render-parity.md).
- **Expected outcome:** Applications can use the documented PostgreSQL16+ DuckDB analytics capability through the existing managed database and unchanged clients.
- **Why now:** The standard operand/configuration has no supplier for a documented extension. Packaging alone would leave preload and application use incomplete; explicit lifecycle and shared-export checks prevent the repair from disrupting existing databases.
- **Render parity:** Included because this changes the tenant-visible database capability across REST/GraphQL/MCP/dashboard/Blueprint authoring; preserve existing fields and document any preenabled Bex policy. Coordinate with m92/m104 supplier work while retaining their distinct consumers.

## 解除阻塞复核（2026-10-29，基于 `99ddf393061a`）

- **涉及 ID：** w8-routine/m109；共用 m92/design.md 的供应与上线门槛。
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

## Unblock record — 2026-11-24 (w21/m584 t006)

- **Affected IDs:** w8-routine/m109. **Source:** verified evidence, not a user decision.
- **Finding:** w8-routine/m92/t008 was the gate: qualified per-major operand images and the allowlist. [w21/m584](../../../w21/done/m584/README.md) carried it and closed. `pg-operand-image.yml` run `45254127793` gated every major on arm64 and amd64, each extension's owner restore on its own (`deploy/pg-operand/matrix.json`). Production runs the six digests on every managed cluster since pin `f46c44d9ddb1` (2026-11-24). `pg_duckdb` is admitted and preloaded on 16–18 (`duckdb.enable_external_access` off, `duckdb.max_memory` 32) (`admittedExtensions`, `lego/operator/internal/controller/database_operand.go`). The ADR092 D4 restart is spent, so using it needs no other restart.
- **Remaining gates:** none outside this milestone.
- **Next:** t001: the package is in the image, so verify and record that rather than build it, then t002–t007, including pg_duckdb's own file and network behavior and the hosted acceptance.

## Park record — 2026-12-04 (`/loopx w8-routine`)

- **Affected IDs:** w8-routine/m109, with the same gate as w8-routine/236. **Source:** verified evidence, not a user decision.
- **Finding.** The supply m584 put in the image works for ordinary owners on 16–18 (t001, t002). The finding's command exits 0 through both native clients on production, and DuckDB itself computes the grouped totals (t007). The file, network and extension-install refusals hold, and lifecycle steps keep it (t003).
- **The break.** pg_duckdb 1.1.1 records its internal scan in `pg_stat_statements` with freed text under bex's `track = all` (duckdb/pg_duckdb#1150). After one DuckDB query, every read of the statement texts fails, and Top Queries answers 503 for that database. The owner cannot reset it. Reproduced on all three pinned digests, on upstream's own `18-v1.1.1` and on a production Free 18. Production has exposed it to every 16–18 owner since 2026-11-24.
- **Where it is fixed.** Upstream main's #1153 (`ec90a4e31f`) fixes it. No release carries it yet (v1.2.2 is the newest).
- **Done:** t002–t005. **Shipped:** t006's regression (`9a1284ae82`), without the statement-text read. **Recorded:** t007's first hosted run.
- **Gate:** an upstream pg_duckdb release containing `ec90a4e31f`, or the user's decision (`/unblock w8-routine`). Either carry a build of an unreleased upstream commit or a patched 1.1.1, or set `pg_stat_statements.track = top` on 16–18 until a release lands. t001 has the next steps.

## Unblock record — 2026-12-20 (`/loopx w8-routine`, the release gate cleared)

- **Affected IDs:** w8-routine/m109, which waited on the same release as w8-routine/236. **Source:** verified evidence, not a user decision.
- **Finding: a pg_duckdb release carries the fix, and 16–18 are built on it.** pg_duckdb v1.2.3 was released 2026-12-14. `gh api repos/duckdb/pg_duckdb/compare/v1.2.3...ec90a4e31f` answers `status: behind`, `ahead_by: 0`, `behind_by: 26`, so the tag contains #1153. w8-routine/236 moved 16–18's recipe to it (`f52e1cb7cf`), with `check.sh` running under `pg_stat_statements.track = all` and reading every statement text after each DuckDB scan, and `pg-operand-image.yml` run 50735910875 gated and published them on both architectures. `024a83863d` adopts those digests in `bexOperandImages`. That is t001's pin, `check.sh` and adoption steps; ADR092 D1's "upstream objects copied as built" holds, so no user decision is left on the build.
- **Remaining gates.** Production's pin is `0d34442c686a`, which carries `f52e1cb7cf` but not `024a83863d`, so 16–18 still serve 1.1.1. Once it carries `024a83863d`: t007's hosted run, then t001's superuser reset, which needs production access.
- **Next:** t006's statement-text read in `verifyDuckdb` (this run), then t007 and t001's reset once the pin carries `024a83863d`.

## Park record — 2026-12-20 (`/loopx w8-routine`)

- **Affected IDs:** w8-routine/m109. **Source:** verified evidence, not a user decision.
- **Shipped:** `8f4a1a6a06`, t006's statement-text read in `verifyDuckdb`. t006 closes when that commit's `cnpg-operator-qualify` run (50757758325) passes on both architectures. At park it was still queued behind the Actions backlog (57 queued runs), so the worker that resumes this item checks it first.
- **Gate:** production's pin must carry `024a83863d`. Then:
  - t007, as the QA user in `bex-canary`: both unchanged clients' fresh Free runs again on pg_duckdb 1.2.3, with every statement text read and Top Queries answering 200 after the DuckDB scans; each database deleted and checked 404.
  - t001: a superuser `pg_stat_statements_reset()` on each 16–18 instance whose texts 1.1.1 left unreadable (t001 has the commands). That needs production access, which waits on the user as for w8-routine/236: `bash scripts/ops/fetch-app-kubeconfig.sh` stops at `HCLOUD_TOKEN is required`. If the token is still missing when the pin gate clears, record t007 and park on the token alone.

## Unblock record — 2026-12-21 (`/loopx w8-routine`, the pin gate cleared)

- **Affected IDs:** w8-routine/m109. **Source:** verified evidence, not a user decision.
- **Finding.** Production's pin `c7652b19a3c4` carries `024a83863d` (`git merge-base --is-ancestor 024a83863d c7652b19a3c4`), so 16–18 serve the `f52e1cb7cf` digests: fresh Free 16 and 18 databases read `pg_duckdb` 1.2.3.
- **t006 done.** `cnpg-operator-qualify.yml` run 50757758325 passed on arm64 and amd64 at `8f4a1a6a06`, with `verifyDuckdb`'s statement-text read on the adopted 18 operand.
- **t007's second hosted run passed.** As the QA user in `bex-canary`, both unchanged clients (bex v0.9.0, Render CLI v2.44.0) ran the finding's command and the analytics on a custom-names 16 upgraded to 18 and a default-names 18. Every statement text read and Top Queries answered 200 after each client's DuckDB scans, the 200,000-group scan included. Both databases were deleted and answered 404.

## Park record — 2026-12-21 (`/loopx w8-routine`)

- **Affected IDs:** w8-routine/m109. **Source:** verified evidence, not a user decision.
- **Gate: production access, which needs the user** (`/unblock w8-routine`), as for w5/m988. In this checkout `bash scripts/ops/fetch-app-kubeconfig.sh` stops at `HCLOUD_TOKEN is required`, and w5/m988 records that the restored token alone is not enough: the control planes refuse `~/.ssh/bex`, so the rebuild's SSH key and host-key pin are needed too.
- **Next:** t001's superuser reset (the loop in t001: read every text on each 16–18 instance, standbys included, and reset only where the read fails; record the counts, not the names; a second pass resets none). Then t007 closes the milestone, since its hosted acceptance already holds.

