# w6 · m1034 — A workspace connects Slack as its notification destination, as on Render

**Worker:** worker6 **Goal:** a workspace Admin connects a Slack channel as the workspace's Notification Destination with **Connect Slack**, and disconnects it, on Render's notifications page. REST, GraphQL and MCP read `slackEnabled: true` while it is connected, as Render's owner notification settings do. [m1035](../../m1035/README.md) then posts the events. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The records say Slack is roadmap, and how bex connects it](done/t001.md) — **DONE** | 30m | — |
| t002 | [bex's Slack app and the OAuth exchange that stores a workspace's incoming webhook](done/t002.md) — **DONE** | 2h | t001 |
| t003 | [REST, GraphQL and MCP read the connection, and Admins disconnect it](done/t003.md) — **DONE** | 1h30m | t002 |
| t004 | [The notifications page connects and disconnects Slack](done/t004.md) — **DONE** | 1h30m | t003 |
| t005 | [Walk connect, disconnect and the refused callbacks on dev-6](t005.md) | 1h | t004 |
| t006 | [Walk the connection on production](t006.md) | 45m | t005 |
| t007 | [Render parity](t007.md) | 30m | t006 |
| t008 | [Simplify](t008.md) | 20m | t007 |
| t009 | [Test coverage](t009.md) | 45m | t007 |
| t010 | [Closeout](t010.md) | 10m | t008, t009 |

## Definition of done

- On production, the Admin of a disposable workspace clicks **Connect Slack** on the notifications page, picks a channel in a test Slack workspace, and comes back to the page showing that Slack workspace and `#channel`.
- REST `GET /v1/notification-settings/owners/{ownerId}`, GraphQL and MCP then read `slackEnabled: true`. After **Disconnect** all three read `false`, and the workspace's secret is gone from OpenBao.
- The incoming-webhook URL is never returned by any surface or written to a log.
- A Developer or Viewer sees the destination read-only, and REST, GraphQL and MCP refuse their connect and disconnect.
- The OAuth callback refuses a replayed, expired or other-workspace `state`, and any webhook URL not under `https://hooks.slack.com/`.
- `.pm/DO_NOT_DO.md`, ADR052, ADR018 § Platform events & integrations, `docs/render-artifacts/dashboard-operations.md` and `notify-on-fail.md` agree with the code.
- `go test ./...` in `lego/backend` and `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-12, item 1, filed by the user's `/pm them to w6`. Checked against `origin/main` at `81c6faf3bd`.
  - **Render** ([render.com/docs/notifications](https://render.com/docs/notifications), read 2026-12-12):
    - Integrations › Notifications › **Notification Destination** offers Email, Slack or both. **Connect Slack** runs Slack's authorization flow.
    - Only Preview Notifications is plan-gated (Pro). Only an Admin may "Configure notification settings" (`docs/render-artifacts/team-members-roles-2026-11-23.md:85`).
    - The pinned OpenAPI's `GET /notification-settings/owners/{ownerId}` requires `slackEnabled`. Render's PATCH body has no such field: it changes only by connecting and disconnecting.
    - Render's dashboard bundle (`index-CyDLP_q0.js`, 2026-12-12) has `notificationSettings { emailEnabled notificationsToSend previewNotificationsEnabled slackConnected overrides { serviceId } }` and the mutations `updateNotificationSettings`, `slackAuth` and `removeSlackAuth`.
  - **bex at `81c6faf3bd`:**
    - `slackEnabled` is always `false` (`lego/backend/internal/notifications/owner_policy.go:37-41`), and the MCP description says "bex has no Slack" (`mcp.go:66`).
    - `slackAuth` and `removeSlackAuth` are non-goal rows (`docs/render-artifacts/dashboard-operations.md:565,568`). `DeliveryChannel` says it does not create "an ambient third-party (for example Slack) sink" (`delivery_policy.go:51-53`).
    - ADR052 records Slack as a non-goal (`docs/ADR052-notifications.md:43,81,107`).
- **User decision:** filing reopens `.pm/DO_NOT_DO.md`'s "Slack deploy-notification delivery" entry, as the proposal said it would (amended at filing, 2026-12-12). t001 amends ADR052, ADR018 and the ledgers for both milestones.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). The ledger row it changes is [ADR018 § Platform events & integrations](../../../../docs/ADR018/platform-events-integrations.md), Notifications.
- **Expected outcome:** a team moving from Render reconnects its Slack channel in one click, on any plan, with no webhook bridge to run.
- **Why now:**
  - The non-goal's reason, "the same external-integration class as the already-rejected log/metric drains", fell when the drains were reopened on 2026-12-10 (w6/m1002–m1006).
  - Its fallback, an outbound webhook pointed at a Slack bridge, is closed to Hobby: webhooks are Pro and higher on Render and bex (ADR030 §9, w8-routine/m138), while Render's Slack destination works on every plan.
  - One-off jobs shipped in w6/m998. Render reports their failures to Slack only, so today bex reports them nowhere. That gap closes in m1035, which needs this connection.
  - Every other open w6 item is blocked, so the queue has room.
- **Assumption:** Render's docs do not say how Slack's channel is picked. The incoming-webhook OAuth scope, where Slack's consent screen asks for one channel, is the closest reading of "Connect Slack". t007 records any difference a Render capture later shows.
- **Not built:** Preview Notifications. PR previews stay a non-goal in `.pm/DO_NOT_DO.md`.
- **Render parity task included (t007):** REST, GraphQL, MCP and the dashboard all change.
