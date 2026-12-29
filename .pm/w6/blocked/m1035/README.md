# w6 · m1035 — Every event Render sends to Slack posts to the workspace's channel at its notification level

**Worker:** worker6 **Goal:** once a workspace has connected Slack ([m1034](../m1034/README.md)), bex posts to its channel each event that Render's notifications table sends to Slack, under the same service override and workspace level as email. That includes the Slack-only events: a one-off job failing, a deploy going live and a service becoming healthy. A destination Slack revokes stops cleanly and asks for a reconnect. **Status:** blocked (needs the user: confirm in one line that Slack notification delivery is reopened (third-party notification integrations), and provide bex's Slack app credentials and a test Slack workspace per [m1034](../m1034/README.md)'s gate; until then nothing is built)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A Slack delivery worker tails the event feed with its own watermark](t001.md) | 2h | w6/m1034/t003 |
| t002 | [Failure events post to Slack, including a one-off job's failure](t002.md) | 1h30m | t001 |
| t003 | [Deploy live, healthy again and disk recovered post to Slack under All notifications](t003.md) | 1h | t002 |
| t004 | [A revoked or archived destination stops posting and asks for a reconnect](t004.md) | 45m | t001 |
| t005 | [ADR052, ADR018 and notify-on-fail say what Slack receives](t005.md) | 30m | t003, t004 |
| t006 | [Walk Slack delivery on production](t006.md) | 1h | t005, w6/m1034/t006 |
| t007 | [Render parity](t007.md) | 30m | t006 |
| t008 | [Simplify](t008.md) | 20m | t007 |
| t009 | [Test coverage](t009.md) | 45m | t007 |
| t010 | [Closeout](t010.md) | 10m | t008, t009 |

## Definition of done

- On production, with a disposable workspace connected to a test Slack channel:
  - A failed deploy, a failed cron run and a failed one-off job each post exactly one message, with the service name, the cause and a link to the dashboard.
  - A deploy going live posts under `notificationsToSend: all` and not under `failure`. It still sends no email.
  - A service whose override is `none` posts nothing.
- A second failure of the same resource within the email digest window folds into a digest, as the email does.
- A destination Slack answers `404 no_service`, `404 channel_not_found`, `410 channel_is_archived` or `403` stops receiving posts. The page shows **Reconnect**, and `slackEnabled` reads `false`.
- Tenant text cannot trigger Slack mentions: `&`, `<` and `>` are escaped.
- ADR018 § Platform events & integrations marks each Slack event, and the one-off job failure, ✅.
- `go test ./...` in `lego/backend` passes, and `TestLiveDeployNeverSendsEmailAtAnyLevel` still passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-12, item 2, filed by the user's `/pm them to w6`. Checked against `origin/main` at `81c6faf3bd`.
  - **Render's table** ([render.com/docs/notifications](https://render.com/docs/notifications), read 2026-12-12):
    - **Failure level, Email and Slack:** a build or deploy fails, an image pull fails, a cron job run fails, a service becomes unhealthy, disk use passes 80%, a Blueprint sync fails, and a service is suspended after failing for 24 hours.
    - **Failure level, Slack only:** a one-off job fails.
    - **All notifications, Slack only:** a deploy goes live, and an unhealthy service becomes healthy.
    - **All notifications, Email and Slack:** disk use falls back below 80%.
    - Render has no deploy-started event.
  - **bex at `81c6faf3bd`:**
    - Every Email-and-Slack event is emailed. Failure alerts go through `AlertEmailWorker`, which tails the event feed with a durable watermark and folds repeat failures into an hourly digest (`lego/backend/internal/notifications/alert_email_worker.go:40-52`). Deploys go through `NotifyDeploy`.
    - A one-off job's end is a `job_run_ended` fact (`lego/backend/internal/jobs/service.go:674`) that no channel but push and webhooks reads (ADR018 row: "— (Render: Slack only, which bex does not send)").
    - A deploy going live and `server_available` are deliberately not emailed (w6/238).
- **User decision:** see [m1034](../m1034/README.md#source--goal-linkage). Filing reopened the Slack non-goal.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). The ledger row it closes is [ADR018 § Platform events & integrations](../../../../docs/ADR018/platform-events-integrations.md), Notifications.
- **Expected outcome:**
  - A team's Slack channel shows what it showed on Render.
  - A failed one-off job is reported somewhere for the first time.
  - Hobby workspaces get Slack alerts with no webhook bridge.
- **Why now:** m1034 alone gives a connected channel that stays silent. These two milestones are one feature split at the point where a user can check the connection.
- **Assumption:** no Render Slack message has been captured. That needs a Render account, the same gate as [w6/228](../../done/228.md). Each message reuses the lead and cause of the email for the same event. A capture can align them later as a follow-up.
- **Not built:** Preview Notifications (PR previews are a non-goal), and deploy-started posts (Render has none; see [w6/277](../../done/277.md)).
- **Render parity task included (t007):** the change touches what the notifications surfaces report (`slackEnabled`, the broken state) and Render's observable delivery.
