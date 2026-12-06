# w8-routine · m63 — Keep completed initial hooks out of later deploys

**Worker:** worker8 **Goal:** a completed one-time Blueprint hook cannot be selected again by a later native manual deployment; regular pre-deploy commands keep their intended per-deploy behavior. **Status:** done (2026-10-29)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | Preserve regular-command and initial-hook roles — **DONE 2026-10-13** | 40m | — |
| t002 | Complete initial hooks at the lifecycle boundary — **DONE 2026-10-13** | 45m | t001 |
| t003 | Render parity — **DONE 2026-10-13** | 30m | t002 |
| t004 | Simplify — **DONE 2026-10-13** | 15m | t003 |
| t005 | Test coverage — **DONE 2026-10-13** | 35m | t003, t004 |
| t006 | Closeout — **DONE 2026-10-29** | 15m | t005 |

## Definition of done

An owned local or otherwise authorized Free web fixture with distinct harmless initial/regular markers reaches its first Live deploy. Without another Blueprint sync, published/current Bex and equivalent pinned Render native `deploys create <owned-id> --confirm -o json --wait` cause no new initial-hook execution and do run the intended regular command. A second later deploy and a Blueprint re-sync retain those counts; empty regular command causes no regular job, and equal initial/regular command text retains the per-deploy regular role. Pending/failed hook retries, legacy state migration and saved/history configuration neighbors are tested without losing regular command intent. Actual Job and runtime marker receipts are required before closeout; source/fake-client evidence alone does not close this milestone. Preserve upstream request/response shape, all supported callers and whole w2/m45 guarantees. Delete exact owned fixture/children, confirm detail/list/runtime/quota teardown and baseline preservation. All implementation/standing tasks are done only when this observable state holds.

## Source + Goal linkage

- **Source:** functional CLI sweep206, 2026-10-13 UTC. [Researched finding](finding.md), [native production admission plus current local native/API/operator proof](evidence/cli-sweep206/README.md). The first Live/hook completion is modeled; hosted execution is untested. Addresses the remaining no-rerun guarantee in [w2/done/m45](../../w2/done/m45/README.md).
- **Goal linkage:** ADR008 reliable hosting and ADR049 Blueprint intent: initialization stays one-time while normal deployment keeps regular commands.
- **Expected outcome:** native manual deploy after completed initialization selects the regular command, independently of whether the Blueprint was re-synced.
- **Why now:** both pinned native clients drive the current handler into a new release that the actual current operator schedules with the old initial command; re-sync controls isolate the missing lifecycle completion transition.
- **Sizing:** two implementation tasks plus required closing work, 3h total. Persisted roles, backend/operator completion and legacy/sibling validation exceed a sub-hour inbox fix.
- **Render parity:** included because command selection and field intent are tenant-facing across API, Blueprint and dashboard deployment flows. Record the existing pre-deploy-mechanism timing difference honestly; do not silently claim exact post-deploy timing or expand product scope.

No implementation or ship authorization is supplied by this QA filing. Live revisions remain unknown; no production fixture is created by sweep206.

## Literal and later-native checks — sweep229

[Three literal build/runtime controls and two native same-commit manual deploys](../../evidence/hook-literal-sweep229/README.md) pass. Both clients validate all three declarations; inline API setup reaches Live/HTTP200 with exact literal PATH and Unicode/newline values. Published Bex and pinned Render each complete --wait on the distinct-command fixture and produce the regular marker in that deployment's log readback. First-hook events report success, but absent post-rollout initial output does not establish its total execution count. Empty/equal later-deploy, reapply and current-build manual controls remain unexercised; a separate runtime counter is planned. No full milestone closeout or new bug from missing logs alone. All three services/five deploy records are deleted; baseline6/quota6/term0. No QA source fix or ship.

## Measured runtime hooks and discovered persistence blocker — sweep230

[Runtime counters and exact-owned cleanup](../../evidence/hook-runtime-sweep230/README.md) verify the primary hook lifecycle: stable interval distinct initial1/regular4, empty initial1/regular0, equal combined4; ten native --wait passes across published Bex, pinned Render and labeled unchanged checkout build; three unchanged inline reapplies preserve counts. Seven existing focused parent tests pass, including failed-next-release and legacy/pending source models. The counter restart is explicitly separated into a new measurement interval; no total-count claim spans that gap.

Actual owned persistent provided-manifest syncs reveal [m66](../../m66/README.md): source declarations return200, then canonical projection restores old repo/branch and their deploys cancel. Native retries succeed against the restored old source. Complete persistent declared-source acceptance remains blocked on m66; no complete m63 closeout from the primary passes alone. Four own services/twenty deploy records and one own Blueprint are fully cleaned, baseline6/quota6/term0 and the existing Blueprint preserved. No QA source fix or ship.


## 解除阻塞记录（2026-10-29，`/unblock w8-routine`）

- **涉及 ID：** w8-routine/m63
- **结论来源：** 本次复核证据 + 现有规则（loopx：线上验收由 worker 用 `scripts/qa-login.sh` / `bex` CLI 自行完成）。
- **复核结果：** 原卡点「发布流水线部署后再做线上 QA」已不成立。生产当前运行 pin `b33dd43c4428`（2026-10-29 06:51 UTC 由 deploy.yml + Argo 自动发布），本条目在 main 上已合入的修复都包含在内。线上验收不需要用户操作。
- **剩余工作：** 只剩线上验收（待验证，未完成）。部署不等于验收通过。
- **worker 下一步：** loopx 按原 DoD 和上方 BLOCKED 记录里的检查清单在生产执行线上验收：通过则按 done 规则关闭；不通过则修复后复验。fixture 按 ID 删除并留 404 证据。
- **用户门槛：** 无。

## Closeout — 2026-10-29 (`/loopx w8-routine`)

Hosted acceptance on production (pin `b33dd43c4428`), workspace bex-canary, human device-login QA grant. The Free plan correctly refuses a pre-deploy command (`pre-deploy command is available only for paid web services…`, Render parity), so under the user's D4 decision (short-lived paid fixtures in bex-canary, recorded on w8-routine/048 and m69) one Starter image web service was applied through `POST /v1/blueprints/deploy` with `initialDeployHook: echo LX8A-INITIAL-ONCE` and `preDeployCommand: echo LX8A-REGULAR`: `srv-dbhfqla5st6s73et8ds0` (`qa-20261029-lx8a-m63`). Build-log `predeploy` lines per deploy:

| Step | Deploy | Pre-deploy output |
| --- | --- | --- |
| Blueprint create, first Live | `dep-dbhfqla5st6s73et8dsg` | `LX8A-INITIAL-ONCE` (once) |
| Released Bex v0.3.3 `deploys create --wait`, no re-sync | `dep-dbhfrje6aklc73atklkg` live, exit 0 | `LX8A-REGULAR` |
| Pinned Render v2.27.0 against Bex `deploys create --wait` | `dep-dbhfrvu6aklc73atklmg` live, exit 0 | `LX8A-REGULAR` |
| Unchanged Blueprint re-sync (no deploy), then Bex deploy | `dep-dbhfsddlp6pc7389fiv0` | `LX8A-REGULAR` |
| Re-sync with `preDeployCommand` removed (field reads null), then Bex deploy | `dep-dbhfslh0dc0c73d48m00` | none (no pre-deploy job) |
| Re-sync with regular text equal to the hook, then Bex deploy | `dep-dbhfstp0dc0c73d48m30` | `LX8A-INITIAL-ONCE` on each deploy (regular role kept) |

The initial hook never ran again after the first Live. Pending/failed hook retries and legacy state migration are covered by the t005 regressions, not re-run live. Cleanup: deleted by ID; `GET /v1/services/srv-dbhfqla5st6s73et8ds0` → 404, absent from list; no Blueprint record remains for the fixture.
