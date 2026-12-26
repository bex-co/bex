# w37 · m889 — Publish Free limits and link them from service settings

**Worker:** worker37 **Goal:** Free service owners can find usage and limits in Settings, and see the Free notice above the applicable create plan rows. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Publish the Free limits guide](done/t001.md) — **DONE** | 75m | — |
| t002 | [Link Free settings to the guide](done/t002.md) — **DONE** | 45m | t001 |
| t007 | [Move the Free notice before the Create plan rows](done/t007.md) — **DONE** | 30m | — |
| t003 | [Render parity](done/t003.md) — **DONE** | 30m | t002, t007 |
| t004 | [Simplify](done/t004.md) — **DONE** | 20m | t003 |
| t005 | [Test coverage](done/t005.md) — **DONE** | 30m | t003 |
| t006 | [Closeout](done/t006.md) — **DONE** | 15m | t005 |

## Definition of done

Free service owners can find usage and limits in Settings, and see the Free notice above the applicable create plan rows.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37, [ADR018 — Free instance notices](../../../docs/ADR018/services-lifecycle.md#services--lifecycle).
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first). Includes a Render parity task for dashboard.
- **Expected outcome:** Free service owners can find usage and limits in Settings, and see the Free notice above the applicable create plan rows.
- **Why now:** w4/m727 shipped notices and the Billing link. A missing guide and picker placement keep this journey partial.


## Blocked

The public docs site builds from the private `bex-co/eden-cms-v2` repository. `https://bex.co/docs/platform/free` returned 404 during triage. The public bex repository has documentation checks but does not deploy customer docs to that site. Publication needs permission specific to the separate docs repository, as recorded for [w4/760](../../w4/done/760.md). The draft is in [t001](t001.md).

The independent Create picker placement is implemented for web services and Postgres, including Postgres loading. Existing Free selection, paid-selection behavior, and translated text are covered by the dashboard checks. After the docs page returns 200, add the guide link alongside remaining usage in Settings and complete the remaining parity and closeout tasks.

## 解阻记录 2026-12-25（用户决定，`/unblock w37` D4）

- **涉及：** w37/m889/t001、w37/m889/t002，以及其后的收尾任务。**来源：** 用户决定。**核查版本：** `origin/main` `563c16e43b`。
- **采用与范围：** 用户允许 worker 把本里程碑的 Free limits 指南（`docs/platform/free`）及其侧栏条目推送到私有文档仓库 `bex-co/eden-cms-v2`，推送后更新公开的 bex.co。许可只覆盖这一页和它的侧栏条目（以及条目里写明的译文或重定向）；其他页面、定价页和其他工作流的条目不在内。2026-12-21 给 w4 六项的许可不扩展到这里，这是一次单独的许可。
- **对标依据：** Render 的对应页面 `https://render.com/docs/free` 在 2026-12-25 返回 200；bex 的 `https://bex.co/docs/platform/free` 仍是 404。
- **推送前先做：** 对照最新 `main` 的代码和 ADR030 核对草稿里的每个 Free 限制数字（实例小时、带宽、构建分钟、休眠规则等）；两者不一致时以代码为准并改草稿。草稿不得含其他租户的信息。
- **剩余条件：** 无。宿主机 `gh` 登录对该仓库有 ADMIN 权限（w4/760 2026-12-21 的记录；只查了权限，未试推送）。如果推送被拒，停回 `blocked/` 并写明拒绝的原因。
- **worker 下一步与验收：** t001 发布页面和侧栏条目，`https://bex.co/docs/platform/free` 返回 200；t002 再在 Free 服务的 Settings 加链接，8 种语言下都在新标签页打开，并有测试。

## Done (2026-12-25, `/loopx w37`)

- **The guide was already published, so nothing was pushed to `bex-co/eden-cms-v2`.** That repository's `819a471aa` (2026-12-25) published "Free instances and plan limits", `https://bex.co/docs/platform/free-and-plan-limits`, with its sidebar entry and seven translations, all eight locales answering 200. It covers everything t001's draft does, and its Free numbers still match `origin/main` (t001). A second page at `docs/platform/free` would have repeated it, so D4's permission to push was not used.
- **Settings:** a Free service's notice under its compute plan reads Render's "See remaining free usage, or learn about free service limits.", the second link opening that page in a new tab, in eight languages and on a suspended Free service too (t002, t005).
- **Parity:** ADR018 services-lifecycle "Free instance notices" closes difference (a). Render's plan list also puts the Free note above the rows of a database's Plan page, which bex does not yet do, so that is filed as [w37/056](../../056.md) (t003).
- **Not checked on production:** the link ships with the next dashboard deploy.
