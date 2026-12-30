# Render artifact — the Integrations › Observability page

**Captured:** 2026-12-12 from Render's public dashboard bundle (505 chunks, read without signing in, as text), for [w6/m1004](../../.pm/w6/done/m1004/README.md). Chunk hashes change with every Render deploy, so find the code by the names and strings below. Render documents the page in [log-streams](https://render.com/docs/log-streams) and [metrics-streams](https://render.com/docs/metrics-streams).

## Placement

- **Route:** `/observability` (a workspace-less visit) and `/observability/:workspaceId` (`WrappedObservability`, which switches the signed-in account to that workspace first, then draws the same page). The page template has the title "Observability" and two sections, in this order: **Metrics Stream** (`#metrics-stream`) and **Log Streams** (`#log-streams`).
- **Sidebar:** the Integrations group lists Observability first, then Webhooks, then Notifications (`observability`, `webhooks`, `notifications` in the sidebar's item table). The group's own link goes to `/observability`.
- **Shortcuts:** the search palette has "Metrics Stream" (`/observability#metrics-stream`, keywords `otel`, `metrics stream`, `open telemetry`; description "Manage metrics in Observability") and "Log Streams" (`/observability#log-streams`, keywords `logstreams`, `log streams`; description "Manage log streams in Observability").

## Log Streams section

Title "Log Streams". Description: "Forward your Render service logs to a third-party logging provider. These settings apply to all services. Learn more." (links to the log-streams doc).

### Default destination

- **Row label:** "Default destination", help "Services in the workspace will forward logs to this destination by default. You can override this per service."
- **None set:** a secondary button "Set default" (id `workspace-logstream`).
- **Set:** a card with the endpoint and a token line, and an overflow menu "Manage log stream" with "Edit log stream" and "Delete log stream" (danger). The card shows the token as six bullets when one is stored, else "None". The token's value is never read back.
- **Admin only:** the button and the menu are disabled for a caller whose `manageLogStreams` permission is not allowed, with the tooltip from the permission result or "This requires admin permissions".
- **Dialog** "Add Log Stream" or "Edit Log Stream" (Edit when an endpoint is set):
  - "Log Endpoint", placeholder `e.g., logs.papertrailapp.com:34302`. Required ("Required"). Valid when it is `host:port` (a hostname with a numeric port) or a full `http(s)://` URL; otherwise "Value should be in host:port format (e.g., logs.papertrailapp.com:34302) or a full http(s):// URL".
  - "Token (Optional)", placeholder `e.g., tok_123`, help "Learn more about tokens in our docs." (links to the log-streams doc's "Finding your endpoint"). The field opens holding six bullets when a token is stored.
  - Buttons "Cancel" and "Add Log Stream" (Edit: "Save Changes", disabled until a field changes). A server error shows in the dialog.
  - Saving sends `updateLogStream` with `ownerId`, `endpoint`, `token`, `preview` (the stored one, else `send`) and `setting: send`.
- **Delete:** a typed confirmation, "Delete Log Stream", the phrase `sudo delete log stream`, sends `deleteLogStreamSetting` for the owner.

### Include logs from preview instances

A toggle row "Include preview logs" with its own Edit, Save and Cancel, disabled until a destination is set ("Set a log stream destination before setting this."). It saves `updateLogStreamPreviewSetting`. **bex does not build it** (PR previews are a signed-off divergence, `.pm/DO_NOT_DO.md`).

### Overrides

Shown only when the workspace has overrides. Row label "Overrides", help "These services have log stream overrides configured." A search field filters by name or endpoint. A table with columns **Service** and **Log Endpoint**, five rows a page (5, 10, 25), the pager shown from ten rows.

- **Service cell:** the resource's icon and name, linking to the service's `settings#service-log-stream`. The workspace's own row (a resource of type owner) is the name only. The bundle (read 2026-12-13) types each row's resource `SERVER` (subtype `web`, `pserv`, `worker` or `static`, a null subtype read as `web`), `CRON_JOB`, `POSTGRES`, `REDIS` or `OWNER`, and builds a Postgres's and a Key Value's link as its own page with `settings#service-log-stream` appended. bex names each row's resource the same way and links a datastore and a read replica to its own page (w22/081, [ADR129](../ADR129-telemetry-streams.md) D8d; a replica's to its own Info since [w6/m1158](../../.pm/w6/done/m1158/README.md)).
- **Log Endpoint cell:** the badge "Excluded" for `setting: drop`, else the endpoint.
- The page edits no override. Each one is edited on the service's own Settings page, below. bex matches this (w6/280): no "Add override" button, no row menu, no plan line on Hobby, and the section is absent when the workspace has no overrides.

### The service's own Log Stream section (service Settings, `#service-log-stream`)

Title "Log Stream", description "Forward Render service logs to your third-party logging provider. Learn more". Row "Destination", help "Use your workspace's default log stream or override for this service."

- **The card:** "Log endpoint" (the override's endpoint, "None - Exclude logs" for a drop, else the workspace default's, else "None") and, unless the override drops, "Token" (six bullets or "None"). Under it, "Overrides workspace default", "Set by workspace default" or "Using workspace default", linking to `/observability#log-streams`.
- **Menu** "Override service log stream": "Override" and "Reset to default" (disabled without an override). Both are disabled without the admin permission (tooltip "This requires admin permissions").
- **Override dialog** "Override default log stream", buttons "Save override" and "Cancel", a radio group "Send to a new log stream or drop logs for this service":
  - "Forward to a different destination": "Forward service logs to a specified log stream, overriding the workspace default (if set)." Disabled, with the Scale plan badge, unless the workspace is on Scale (`canCreateServiceLogStream`: tier 3). Chosen, it shows "Log Endpoint" (`e.g., logs.papertrailapp.com:54321`) and "Token Optional" (help "Render will include an authentication token with all reported logs, if provided."; placeholder `e.g., tok_12345`). Save is disabled while the endpoint is empty.
  - "Don't forward this service's logs": "Do not forward service logs to any log stream, overriding the workspace default (if set)."
  - The dialog opens on "Forward to a different destination" on Scale, else on "Don't forward". Saving sends `updateLogStream` with `resourceId`, `preview: send`, and `setting: send` plus `endpoint` and `token`, or `setting: drop`.
- **Reset to default:** a prompt "Reset to default log stream" ("Confirm and reset", "Cancel"), showing the workspace default's endpoint and token (bullets) read-only, then `deleteLogStreamSetting` with `resourceId`.
- **Postgres, read replica and Key Value Info (w2/m1102, bundle read 2026-12-13):** Render draws this same component, word for word, in the Postgres Info page (after Networking, before PostgreSQL Configuration Overrides; for a primary and a replica alike) and the Key Value Info page (after Networking), passing the resource's own id as `resourceId`, with the same anchor `service-log-stream` and the same plan gate (`hasServiceLogStreams`: tiers 2 and 3). Nothing differs from the service section but the resource, so its description still says "service". bex builds one component for all of them.
- **Plans** (`ownerLogStreamEligability` reads `owner.tier` and `owner.permissions.manageLogStreams`): service overrides appear for tiers 2 and 3 (Pro and Scale), a redirect needs tier 3. Hobby (tier 1) has no service override section at all.

## Metrics Stream section

Title "Metrics Stream". Description "Push OpenTelemetry-formatted service metrics to your observability provider. Learn more." (the first link goes to opentelemetry.io, the second to the metrics-streams doc).

- **Row label:** "Destination", help "Services in the workspace will push metrics to this destination."
- **Hobby (tier 1):** the section is disabled and its end shows a paywall footer, "Push service metrics to your observability provider with {Professional} plan." with the plan badge and an Upgrade button (billing, `next` the page's `#metric-streams`).
- **No destination:** a secondary button "Add destination" (id `add-destination`), disabled for a caller without `manageOtelIntegration` with the tooltip "This requires admin permissions".
- **A destination:** a card titled with the provider's name and its icon, "Endpoint" (copyable) and an overflow menu "Manage metrics destination" with "Edit destination" and "Delete destination" (danger), disabled without admin permission. It renders for a caller with `viewOtelIntegration`, else nothing.
- **Providers** (`OtelIntegrationProvider`), sorted by label with Custom last, behind a separator: Better Stack, Datadog, Grafana Cloud, Groundcover, Honeycomb, New Relic, Pydantic Logfire (`LOGFIRE`), SigNoz, Custom (read again 2026-12-28 from `metrics-stream-CmKdWH4u.js`, w6/278: this list had the two the other way round). The separator is one line under SigNoz. State on create is `ACTIVE`.
- **Region choices** (read 2026-12-30, w6/505): each one names its region and host, as the table below quotes them. The closed field reads the chosen one in the same words, and "Select" until one is chosen. The names of a chunk in the entry's imports are logical: an import map in the page's HTML gives the file each one is served as. That day `metrics-stream-CmKdWH4u.js` was served as `metrics-stream-CA8ZqW59.js`, and the choices were in `providers-DqqBySS1.js`, served as `providers-CiWGCi9i.js`.
- **Add dialog** "Add Metrics Stream": a dropdown "Observability provider" ("Select a provider"), then the provider's two fields, then "Cancel" and "Add destination" ("Testing connection" while it saves). Changing the provider clears both fields. A server error shows in the dialog. On success the toast reads "Metrics stream added. Your observability provider will start receiving service metrics within a couple minutes."
- **Edit dialog** "Edit {provider} Metrics Stream": the same two fields, both optional (a blank one is sent as null, so unchanged), "Cancel" and "Save changes". Toast: "Metrics stream updated. Changes will take effect within a couple minutes."
- **Delete:** a typed confirmation "Delete Metrics Stream", phrase `sudo delete metrics stream`. Toast: "Metrics stream removed. Changes will take effect within a couple minutes."
- **Validation:** the token is required and trimmed ("Required field"); the URL is required and must be a URL ("Not a valid URL"). A Better Stack host that ends `betterstackdata.com` and has no `https://` gets it added.

| Provider | URL field | Token field |
| --- | --- | --- |
| Better Stack | text "Ingesting host"; help "Learn where to find this in the Better Stack documentation." | "Source token"; help "Find this token in the Betterstack source tokens page." |
| Datadog | dropdown "Datadog site"; help "Find more info in the Datadog doc link."; "US1 - datadoghq.com" `https://api.datadoghq.com/api/v2/series`, "US3 - us3.datadoghq.com" `https://api.us3.datadoghq.com/api/v2/series`, "US5 - us5.datadoghq.com" `https://api.us5.datadoghq.com/api/v2/series`, "EU1 - datadoghq.eu" `https://api.datadoghq.eu/api/v2/series` | "API key"; help "Generate this key in the Datadog Organization Settings" |
| Grafana Cloud | text "Endpoint"; placeholder `e.g. https://otlp-gateway-prod-eu-west-0.grafana.net/otlp`; help "Generate in the Grafana Cloud Portal." | "API Token"; help "Your Grafana Cloud API token." |
| Groundcover | text "Endpoint"; placeholder `e.g. https://xxx.platform.grcv.io`; help "Find the endpoint in your Groundcover ingestion keys settings." | "Ingestion key"; help "Generate this key in your Groundcover ingestion keys settings." |
| Honeycomb | dropdown "Region"; help "Find more info in the Honeycomb OTLP guide."; "US - api.honeycomb.io" `https://api.honeycomb.io`, "EU - api.eu1.honeycomb.io" `https://api.eu1.honeycomb.io` | "API key"; help "See where to find your Honeycomb Ingest API key." |
| New Relic | dropdown "Region"; help "This will select the correct environment and port via the New Relic guide."; "US - otlp.nr-data.net" `https://otlp.nr-data.net:4317`, "EU - otlp.eu01.nr-data.net" `https://otlp.eu01.nr-data.net:4317` | "License key"; help "Generate this key in the New Relic API UI." |
| SigNoz | text "Endpoint"; placeholder `e.g. https://ingest.us.signoz.cloud:443`; help "Find the endpoint for your SigNoz Cloud account." | "Ingestion key"; help "Generate this key in SigNoz Cloud settings." |
| Pydantic Logfire | dropdown "Endpoint"; help "Find more info in the Pydantic Logfire documentation."; "US - logfire-us.pydantic.dev" `https://logfire-us.pydantic.dev` | "Write token"; help "Generate this token in your Pydantic Logfire project settings." |
| Custom | text "Endpoint"; placeholder `e.g. https://my_custom_endpoint:8000`; help "Custom location where the metrics should be sent." | "Token"; help "API key or token for the custom provider." |

Every token field has a placeholder `e.g. <sample>`, a made-up value of the provider's key length.

## Operations (the bundle's argument shapes)

- `logStreamSettings(input: LogStreamSettingFilterInput!)` with `ownerIds`, returning `endpoint`, `setting`, `hasToken`, `preview`, `ownerId` and `resource {id name type subtype}` per row.
- `ownerLogStreamEligability`: `owner(ownerId) { tier permissions { manageLogStreams } }`, and the owner's `logStreamSetting` for the default.
- `updateLogStream(setting: LogStreamUpdateInput!)`, `updateLogStreamPreviewSetting(setting: ...)`, `deleteLogStreamSetting(deleteInput: {ownerId | resourceId})`.
- `otelIntegrationForOwner(ownerId)`, `createOtelIntegration(input {ownerId provider state token url})`, `updateOtelIntegration(integrationId, input {token url})`, `deleteOtelIntegration(integrationId)`, returning `id integrationData ownerId provider state url`.

bex serves the log stream operations under Render's names with flat arguments ([ADR129](../ADR129-telemetry-streams.md)), so the dashboard reads and writes through those, not through these input objects.
