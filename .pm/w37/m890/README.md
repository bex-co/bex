# w37 · m890 — Match Render’s terminal deploy-event payloads

**Worker:** worker37 **Goal:** Both service event REST reads match the verified terminal event payload by kind and outcome. **Status:** todo (on 2026-12-25 the user added a disposable Render workspace's `RENDER_API_KEY` to `.env` and allowed a short-lived paid Starter service for the pre-deploy captures)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Capture terminal build, deploy and pre-deploy events on Render](t001.md) | 45m | — |
| t002 | [Map confirmed terminal status values from stored outcomes](t002.md) | 65m | t001 |
| t003 | [Align the event read contracts and conformance fixtures](t003.md) | 40m | t002 |
| t004 | [Render parity](t004.md) | 30m | t003 |
| t005 | [Simplify](t005.md) | 20m | t004 |
| t006 | [Test coverage](t006.md) | 30m | t004 |
| t007 | [Closeout](t007.md) | 15m | t006 |

## Definition of done

Both service event REST reads match the verified terminal event payload by kind and outcome.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37, [ADR018 — Service event types and details](../../../docs/ADR018/api-contract.md#allowlisted-response-schema-divergences-w3-routinem272).
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first). Includes a Render parity task for REST.
- **Expected outcome:** Both service event REST reads match the verified terminal event payload by kind and outcome.
- **Why now:** w33/m750 closed the initial hook event fields. The deprecated integer status is still recorded as missing in the pinned contract.

## Triage (2026-12-09)

**Blocked at t001.** The pinned and current [Render OpenAPI](https://api-docs.render.com/openapi/render-public-api-1.json) both require the deprecated integer `details.status` on the retrieve-event terminal build, deploy and pre-deploy detail members. Neither declares integer values or an outcome mapping. The public retrieve endpoint requires authentication, and this checkout has no available Render credential. Existing bex events retain the named terminal statuses. Those names do not establish the integer wire values.

**Gate:** Either the user supplies sanitized Render list and retrieve captures for successful and failed terminal events, or provides access to a disposable Render workspace by setting `RENDER_API_KEY` in the local environment and authorizes using paid compute for the pre-deploy runs. The [Render deploy guide](https://render.com/docs/deploys#pre-deploy-command) limits pre-deploy commands to paid web services, private services and workers. See [t001](t001.md) for the probe matrix.

## 解阻记录 2026-12-25（用户决定，`/unblock w37` D5）

- **涉及：** w37/m890/t001 起的全部任务。**来源：** 用户决定与复核证据。**核查版本：** `origin/main` `563c16e43b`。
- **用户已完成的动作：** 用户在本 checkout 的 `.env` 写入了一次性 Render 测试工作区的 `RENDER_API_KEY`。2026-12-25 用它调 `GET https://api.render.com/v1/owners` 返回 200，可见 1 个 team 工作区（只打印了状态码和类型，没有打印 key）。`.env` 已被 gitignore。
- **用户授权：** 允许 worker 在这个工作区里开一个付费 Starter web service，用来跑一次成功、一次失败的 pre-deploy（Render 只在付费服务上跑 pre-deploy 命令），按秒计费、只开几分钟，用完立即删除并确认返回 404；预计不到 1 美元。
- **对标依据：** 这正是 Render 本身的回答：抓 `GET /v1/services/{id}/events` 和 `GET /v1/events/{eventId}` 在构建、部署、pre-deploy 成功和失败时的终态事件，特别是整数 `details.status`。
- **约束：** 只读取 `RENDER_API_KEY` 这一个变量，永远不打印 `.env` 或 key。抓包写进 `docs/render-artifacts/` 前，去掉 Render 的服务 id、工作区 id、邮箱等标识（或换成占位符）。不在这个工作区留下长期运行或付费的资源。
- **剩余条件：** 无。
- **worker 下一步与验收：** 从 w37/m890/t001 开始，按抓到的真实负载实现；验收以本里程碑的 Definition of done 为准，服务删除后返回 404。
