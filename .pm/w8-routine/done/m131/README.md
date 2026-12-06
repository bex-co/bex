# w8-routine · m131 — The pre-deploy command is a paid-plan feature, as on Render

**Worker:** worker8 **Goal:** Setting a pre-deploy command on a free web service is refused on every surface with Render's rule ("The pre-deploy command is available for paid web services, private services, and background workers"), and a free downgrade is refused while one is set, the way maintenance mode already is. **Status:** done (2026-10-29)

## Tasks (in order)

| id   | title                                                                   | est | depends_on                 |
| ---- | ----------------------------------------------------------------------- | --- | -------------------------- |
| t001 — **DONE** | Admission: refuse a pre-deploy command on Free (create, update, clone)   | 45m | —                          |
| t002 — **DONE** | Blueprint: `preDeployCommand` on a free service fails validate and apply | 30m | w8-routine/m131/t001               |
| t003 — **DONE** | Plan change: refuse a free downgrade while a pre-deploy command is set  | 30m | w8-routine/m131/t001               |
| t004 — **DONE** | Existing free services that already carry one                           | 30m | w8-routine/m131/t001               |
| t005 — **DONE** | Dashboard: the pre-deploy field on a free service                       | 30m | w8-routine/m131/t001               |
| t006 — **DONE** | Render parity: REST/GraphQL/MCP/dashboard and ADR018 agree              | 20m | w8-routine/m131/t002, w8-routine/m131/t003, w8-routine/m131/t004, w8-routine/m131/t005 |
| t007 — **DONE** | Simplify the changed code                                               | 15m | w8-routine/m131/t006               |
| t008 — **DONE** | Test coverage: free vs paid, every writer, downgrade, Blueprint         | 30m | w8-routine/m131/t006               |
| t009 | Close out the milestone — **DONE 2026-10-29** | 30m | w8-routine/m131/t007, w8-routine/m131/t008 |

## Definition of done

Live on production after the release pipeline deploys bex-api and the dashboard, with owned fixtures deleted by ID with 404 proofs:

- `bex services update <free web srv-id> --pre-deploy-command "echo x" --confirm -o json` exits 1 with `received response code 400: … pre-deploy command is available only for paid …`, and the service's `preDeployCommand` is unchanged.
- `bex services create --type web_service --plan free --image docker.io/ealen/echo-server:0.9.2 --pre-deploy-command "echo x" …` exits 1 and creates nothing (list unchanged).
- The same commands with `--plan starter` are accepted by validation (checked with `dryRun`/Blueprint validate, no paid fixture bought).
- `bex blueprints validate` on a free service with `preDeployCommand` exits 1 with the same sentence at `services[0].preDeployCommand`.
- GraphQL and MCP refuse the same way; the dashboard shows the field disabled on Free with the paid-plan hint.

## Source + Goal linkage

- **Source:** `/qa-find-bugs-cli` loop sweep 8004, 2026-10-22/23 UTC: bex v0.3.3, pin Render CLI v2.27.0 `a764810a7682`, `https://api.bex.co/v1/`, `bex-canary` (`tea-daif693dqjvc73e7as3g`), human device login, non-TTY JSON. Evidence below.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). [render.com/docs/deploys](https://render.com/docs/deploys): "The pre-deploy command is available for paid web services, private services, and background workers." [ADR018](../../../../docs/ADR018-render-parity.md)'s Pre-Deploy Command row (line 88) records no free-plan divergence. w8-routine/172 noted "Render documents pre-deploy as paid-only" but filed nothing. bex already refuses Free maintenance mode and edge caching the same way.
- **Expected outcome:** the free tier offers what Render's does, and every writer gives one message.
- **Why now:** major. Customer-visible parity divergence on the free tier (a migration Job per deploy on free compute). Many recent board items exercise pre-deploy on Free fixtures, so the gap keeps spreading into tests and docs. Render parity task included: REST/GraphQL/MCP/dashboard surfaces change.

## Evidence (sweep 8004)

Owned fixture `srv-dbdb7ui8ohec73f9fu70` (`qa-20261022-8004-env2`, free web service, `docker.io/ealen/echo-server:0.9.2`), deleted at the end of the sweep.

```text
$ bex services update srv-dbdb7ui8ohec73f9fu70 --pre-deploy-command "echo predeploy-8004" --confirm -o json
exit 0
→ data.serviceDetails.plan = "free", data.serviceDetails.preDeployCommand = "echo predeploy-8004"
$ bex deploys create srv-dbdb7ui8ohec73f9fu70 --wait --confirm -o text
Deploy dep-dbdbea7vlr1c73fj1ah0 succeeded for service srv-dbdb7ui8ohec73f9fu70
$ bex logs -r srv-dbdb7ui8ohec73f9fu70 --limit 100 -o text --text predeploy-8004
2026-10-23 01:23:54  predeploy-8004
2026-10-23 01:21:34  predeploy-8004
```

Blueprint control: validating a manifest with one `type: web`, `runtime: image`, `plan: free` service carrying `preDeployCommand: echo migrate` returns `{"plan":{…},"valid":true}`, exit 0.

Controls that already follow Render on Free: `bex services update <free> --maintenance-mode` → 400 `maintenanceMode requires a paid web service plan`; `PATCH /v1/services/<free>` `{"serviceDetails":{"cache":{"profile":"origin-controlled"}}}` → 400 `edge caching is not available for free web services; choose a paid plan first`.

## Root cause

- `lego/backend/internal/apps/settings_check.go:58` `preDeployCommandApplies` checks only the service type (not cron, not static). `checkPreDeployCommand` (`settings_check.go:190`) adds the protected-environment gate, with no plan check. Create uses the same type-only test at `service.go:3114`. `SetPreDeployCommand` (`service.go:4235`) and the settings PATCH path (`settings.go:382`) go through `checkPreDeployCommand`.
- The maintenance precedent: `validateMaintenanceEligibility` (`service.go:819`) and `SetPlan`'s free-downgrade refusal (`settings.go:602`).

## Fix (target)

- One predicate, e.g. `preDeployCommandAllowed(svcType, tier)`, used by create, update/PATCH, clone (`--from`), GraphQL, MCP and the Blueprint compiler. Message: `pre-deploy command is available only for paid web services, private services, and background workers; choose a paid plan first`.
- Clearing it (empty string) is allowed on any plan, so a free service can always remove one.
- `SetPlan` to free refuses while a pre-deploy command is set, like maintenance mode. A combined PATCH that clears it and downgrades applies the clear first (`settings.go:57-114` ordering).
- t004 (existing free services that already have one): inventory them. The parity-sufficient choice is to keep running their command (no silent skip of a migration) until the owner edits or clears it. The next write on such a service must satisfy the new rule. Record the count and this transition in ADR018.

## Blast radius

`preDeployCommandApplies` callers (3: `service.go:3114`, `settings_check.go:196`, plus `checkPreDeployCommand` callers `service.go:4244`, `settings.go:382`), GraphQL `setPreDeployCommand`/create, MCP create/update tools, the Blueprint compiler, clone (`services create --from` copies the source's command), dashboard create and settings forms. Every workspace, no allowlist.

## Unverified

- Render's exact API error text and status for this case (no Render account). The target uses 400 like bex's maintenance and edge-cache refusals.
- What Render does to a paid service with a pre-deploy command that is downgraded to Free.

## Dedupe

Searched `.pm` open and done, ADR018 and DO_NOT_DO for pre-deploy + free/paid: only the unfiled remark in w8-routine/172. No open item.

## Partial live evidence (2026-10-23 11:13–11:18 UTC, platform pin `29d63e1f7bea`, bex v0.3.3, `bex-canary`, `/qa-find-bugs-cli` sweep d4e8)

`bex services update srv-dbdk2l1f0c2s738fsdqg --pre-deploy-command "echo pd" --confirm -o json` on a free web service → exit 1, `received response code 400: bad request: pre-deploy command is available only for paid web services, private services, and background workers; choose a paid plan first`. Not covered: create, Blueprint validate, downgrade refusal, GraphQL/MCP/dashboard. DoD (t009) still open.


## 解除阻塞记录（2026-10-29，`/unblock w8-routine`）

- **涉及 ID：** w8-routine/m131
- **结论来源：** 本次复核证据 + 现有规则（loopx：线上验收由 worker 用 `scripts/qa-login.sh` / `bex` CLI 自行完成）。
- **复核结果：** 原卡点「发布流水线部署后再做线上 QA」已不成立。生产当前运行 pin `b33dd43c4428`（2026-10-29 06:51 UTC 由 deploy.yml + Argo 自动发布），本条目在 main 上已合入的修复都包含在内。线上验收不需要用户操作。
- **剩余工作：** 只剩线上验收（待验证，未完成）。部署不等于验收通过。
- **worker 下一步：** loopx 按原 DoD 和上方 BLOCKED 记录里的检查清单在生产执行线上验收：通过则按 done 规则关闭；不通过则修复后复验。fixture 按 ID 删除并留 404 证据。
- **用户门槛：** 无。

## Closeout — 2026-10-29 (`/loopx w8-routine`)

Live on production (pin `479bd3fe243b`), 10:10–10:13 UTC, released Bex v0.3.3 and pinned Render v2.27.0, bex-canary. Fixtures: free web `srv-dbhhn0e19k3s73ep2h70` (`qa-20261029-lx9g-free`, echo-server) and short-lived Starter web `srv-dbhhn0iv8vqc73fvn7o0` (`qa-20261029-lx9g-paid`, D4, deleted within 3 minutes).

- **Free service, set a pre-deploy command:** `bex`/Render `services update --pre-deploy-command "echo x"` (exit 1), REST `PATCH` (400), GraphQL `setPreDeployCommand` and MCP `update_service` (`isError`) all answer `pre-deploy command is available only for paid web services, private services, and background workers; choose a paid plan first`; `preDeployCommand` stays null.
- **Free create:** both CLIs' `services create --plan free --pre-deploy-command …`, a `--from` clone, GraphQL `createService` and MCP `create_web_service` are refused the same way and create nothing. With `plan: starter`, GraphQL/MCP `dryRun` previews accept the command.
- **Blueprint:** both native `blueprints validate` runs flag a free `type: web` entry with `preDeployCommand` at `services[0].preDeployCommand` (exit 1, same sentence); `plan: starter` validates; GraphQL `validateBlueprint` and MCP `validate_bex_yml` agree.
- **Downgrade while set:** on the Starter fixture with `echo lx9g` saved, `--plan free` from both CLIs, REST, GraphQL `updateServicePlan` and MCP `update_service` all return 400 `clear the pre-deploy command before changing to the free plan`; it stays Starter. An MCP dry run clearing the command and setting free in one call is accepted.
- **Dashboard:** the free service's Settings shows the Pre-Deploy Command field disabled with "Pre-deploy commands are available on paid plans."
- **Inventory (read-only):** none of the 36 production Apps carries `spec.preDeployCommand` on a free plan.
- Cleanup: both deleted by ID, `GET` → 404.
