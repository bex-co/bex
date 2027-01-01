# Render artifact — Per-service `notifyOnFail`

**Captured:** live OpenAPI spec fetch, 2026-07-14 (`https://api-docs.render.com/v1.0/openapi/render-public-api-1.json` — the same spec `docs/render-artifacts/*` and `render.go` cite elsewhere) + `render.com/docs/notifications` and the "Customizable Service Notifications" blog post (docs-fallback for the parts the OpenAPI spec doesn't cover — dashboard copy/composition rules).

## What Render ships

### The field, exactly as the spec defines it

`components.schemas.service` is **required** to carry `notifyOnFail`, typed `components.schemas.notifySetting`:

```json
"notifySetting": { "type": "string", "enum": ["default", "notify", "ignore"] }
```

It is a **top-level** field on the service object (sibling of `autoDeploy`, `suspended`, …), present on `GET /v1/services/{id}` for every service type (static site, web service, private service, background worker, cron job).

### It is read-only on the service create/update endpoints

Neither `POST /v1/services` (create) nor `PATCH /v1/services/{id}` (update) accepts `notifyOnFail` in their request bodies — confirmed by grepping the spec's `requestBody` schemas for both operations (`toCreateRequest`/PATCH `patchServiceRequest` in bex's own `rest.go` are structured the same way for the fields they DO own). Render's actual write path is a **separate** endpoint pair:

- `GET /notification-settings/overrides` — list a workspace's overrides (`list-notification-overrides`); optional `ownerId`, repeatable `serviceId`, `cursor`, `limit`; returns `[{override, cursor}]`. Served by bex since w2/m100 (see ADR018 for the scope and projection divergences).
- `GET /notification-settings/overrides/services/{serviceId}` — retrieve a service's override
- `PATCH /notification-settings/overrides/services/{serviceId}` — body `{ previewNotificationsEnabled, notificationsToSend }`

`notificationsToSend` (the thing PATCHed) is its own richer enum: `default | none | failure | all`. `notifyOnFail` on the service object is best read as a **read-side convenience mirror** of that override, narrowed to the failure axis specifically (hence the name) — Render's dashboard/blog describes the same three-state shape in prose ("Use workspace default" / "Only failure notifications" / "All notifications" / "None"), and the owner (workspace) level has its own parallel settings (`GET`/`PATCH /notification-settings/owners/{ownerId}`: `slackEnabled`, `emailEnabled`, `previewNotificationsEnabled`, `notificationsToSend` — no `default` option at the owner level, since there's nothing above it to defer to).

### Composition (from the docs, since the OpenAPI spec doesn't encode precedence)

Two tiers: workspace/owner defaults, and a per-service override that can defer to them (`notificationsToSend: "default"`) or replace them (`none`/`failure`/`all`). Render's docs don't describe a third, per-member tier — Render's notification settings are workspace/service-scoped, not individual-member-scoped (unlike bex's own w3-routine/m9 model, see below).

## bex parity decisions

bex now implements Render's service-level `notificationsToSend` policy and exact override endpoint while retaining the existing member-scoped email settings as the workspace-default layer:

| Decision | bex |
| --- | --- |
| Authoritative field | `App.spec.notificationsToSend`, values `default` \| `none` \| `failure` \| `all` |
| Render REST | `GET`/`PATCH /v1/notification-settings/overrides/services/{serviceId}`; PATCH accepts `notificationsToSend` and `previewNotificationsEnabled`. `previewNotificationsEnabled` keeps `default` or `false` (`App.spec.previewNotificationsEnabled`) and reads it back, as Render does (w9-routine/112); `true` answers `400 NOTIFICATION_PREVIEWS_UNSUPPORTED`. Both fields are checked before either is written. |
| Other surfaces | GraphQL `setNotificationsToSend`, MCP `update_service(notificationsToSend:)` (w1/m71 folded `set_notifications_to_send` into it), and the Service Settings selector all use the same four-state policy. The preview flag is GraphQL `setPreviewNotificationsEnabled` and `Service.previewNotificationsEnabled`, and MCP `update_service(previewNotificationsEnabled:)`, read back on `get_service` (omitted at `default`); the dashboard does not show it, as Render shows it only for services with previews. |
| `default` | Follows the workspace policy (w3-routine/m271), narrowed by each member's failure preference. A missing member-settings row defaults to failure-only. |
| `none` | Suppresses every deploy lifecycle email for the service. |
| `failure` | Sends only failed-deploy email to every resolvable workspace member. |
| `all` | Sends failed email (plus disk recovery) to every resolvable workspace member. Deploy starts and live deploys are never emailed, as on Render (w6/277, w6/238). |
| Legacy compatibility | Existing CRs with no `notificationsToSend` retain the narrow `notifyOnFail` behavior: `ignore`/`notify` affect failures only, and a deploy start is never emailed. The legacy setter clears the richer field; richer-policy writes maintain a read-side `notifyOnFail` projection. |
| Default migration | Schema defaults and absent settings rows are failure-only. Rows still equal to the former all-enabled default are migrated to failure-only; customized rows are not overwritten. |
| Unknown value | `core.ErrBadRequest` (named 400), matching bex's `SetPlan`/`normalizeType` enum-validation convention |

## Email content (w7/m44)

The policy above decides _who_ is emailed; this section is _what_ the deploy email says. Render's captured deploy-failure email (2026-07-17) carries three things beyond a bare status line: an impact-framing sentence, the failing **commit message**, and a **View Logs** link.

> We encountered an error during the deploy process for backend-v2. This means your deploy didn't complete successfully and your latest changes may not be live. Commit: `<full commit subject + body>` View Logs

bex now matches that shape (`internal/notifications/deployEmail`). The failure body:

```
Subject: Deploy failed: backend-v2

We encountered an error during the deploy process for "backend-v2". This means
your deploy didn't complete successfully and your latest changes may not be live.

Commit:
<the deploy's commit subject + body>

View logs:
https://dashboard.bex.co/services/backend-v2/deploys/dep-…
```

- **Impact framing** matches Render's register per lifecycle kind: failed ("encountered an error … may not be live"), started ("has started …"). Live deploys send no email (w6/238).
- **Failure reason** (w7/m79, a **bex extension over Render's captured email**) follows the framing on the failed path only: the operator's actionable diagnosis — the same string `deploys.failure_reason` and every API surface carry, e.g. a crash loop with the `$PORT` hint, an image-pull failure, or an unresolvable Secret/ConfigMap reference naming the missing object. Omitted for a failure the operator could not diagnose, so a blank reason leaves the email byte-identical to before. Rationale: this email is the first thing most people read when a deploy breaks, and it named the commit and linked the logs without ever saying what went wrong — the platform already knew.
- **Commit block** is included when the deploy has a commit (repo-backed builds — `Deploy.CommitMessage`); an image-backed deploy with no commit omits the block rather than printing an empty `Commit:` label.
- **View Logs** is the deploy-detail deep link (`<BEX_DASHBOARD_URL>/services/<service>/deploys/<deployId>`, which renders build/deploy logs), omitted when `BEX_DASHBOARD_URL` is unset — the same honest-omit the workspace-invite email uses for its link.
- **Consistency**: the reconcile-time failure path carries commit + link (the deploy row is in hand); the request-time started path has no deploy row, so its email carries the framing only ("when available" — never a broken or half link).

## Dashboard override (w5/m60 verification)

The per-service notification override **is already wired in the dashboard** — the Settings → Notifications section renders `ServiceNotificationsRow`, a four-state edit-in-place select (`default | all | failure | none`, Render's captured vocabulary) backed by the authoritative `setNotificationsToSend` verb and reading `notificationsToSend`. So the w5/m60 miner's "`setNotifyOnFail` is dashboard-unconsumed" finding is accurate but **intentional**: `setNotifyOnFail` is the legacy narrow (`default | notify | ignore`) setter that _clears_ the richer `notificationsToSend` field (see the Legacy-compatibility row above), so wiring it in the UI would be a parity regression. The override closure was therefore already satisfied by the authoritative setter; the legacy verb stays deliberately unconsumed (available to REST/CLI clients that still send it). No dashboard change was needed for this closure.

## Notification Overrides, the workspace's list

Read 2027-01-01 from Render's public bundle (entry `index-Df17s-O2.js`, chunk `Notifications-DC8VJdZV.js`, later that day `Notifications-CZKXqyE5.js`; search `` `Notification Overrides` ``).

- Under the heading "Notification Overrides" stands "These services have notification overrides configured." Each service, sorted by name, carries a "View settings" link to its own `/settings#notifications`.
- The services are those of `notificationSettings.overrides`. The page does not compare their settings with the workspace's.
- The section is drawn only when there is at least one override, and not while its services are read. The overrides come with the workspace's notification settings; when those cannot be read, the page says "An error occurred."

bex does the same ([w3-routine/381](../../.pm/w3-routine/done/381.md)). A service's name links to its `/settings#notifications`, and there is no card while nothing is overridden or the list is not read yet. When the list cannot be read, the card says "Couldn't load the services that override the default."

The card keeps the heading and the meaning ([w3-routine/376](../../.pm/w3-routine/done/376.md)): "Services with their own notification setting, used instead of the workspace default." A service set to None under a default of None is in the list. It is a phrase, not Render's "These services", because it also stands over that error.

## Divergences from Render, stated

- Workspace defaults remain member-scoped instead of Render's owner-wide email/Slack configuration.
- bex does not deliver to Slack (user decision 2026-12-31, `.pm/DO_NOT_DO.md`). Preview-environment notification behavior is not implemented. A service override keeps `previewNotificationsEnabled` `default` or `false` and reads it back; nothing reads it, because bex has no previews, and `true` is refused (w9-routine/112).
- No divergence on deploy-started email: Render's notifications table has no such event, and bex sends none (w6/277); push `deploy_started` and the `deploy_started` webhook event are separate opt-ins.
- Email is multipart plain text and branded HTML (the shared `mailer.SMTP` relay), as Render's is HTML; the "View Logs" target is bex's own deploy-detail route. The service name is quoted (`"backend-v2"`) where Render's prose is unquoted — cosmetic.

## Live verification (2026-09-06)

On production, an owned disposable Web Service saved each service policy (`all`, `failure`, `none`, `default`) through Settings → Notifications. After each reload, both the visible option and REST `notificationsToSend` matched the selected value. Evidence: `.playwright-mcp/w5-notifications-result.json` and `w5-notifications-roundtrip.png`; fixture deleted afterward (GET 404). This verifies the shared service-policy control; historical cron trigger/detail evidence remains in `w5/done/029.md`.
