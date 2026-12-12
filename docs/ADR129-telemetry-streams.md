# ADR129 — External telemetry streams: a forwarder sends a workspace's logs and metrics to the endpoint the workspace chose

**Status:** Accepted, 2026-12-10 (w6/m1002 t001). The user reopened `.pm/DO_NOT_DO.md`'s "External log/metric drains" entry on 2026-12-10 under [ADR008 § Render parity first](ADR008-vision.md#render-parity-first); it is tracked as w6/m1002 (log streams over TLS syslog), w6/m1003 (the metrics stream), w6/m1004 (the dashboard page), w6/m1005 (Datadog and Loggly over HTTPS) and w6/m1006 (datastore metrics).

**Related decisions:** [ADR010](ADR010-observability.md) owns the logs and metrics the streams read (its § Logs already quotes Render: "dropped lines don't appear in the log explorer or in log streams"). [ADR018 § Logs](ADR018/logs.md) and [§ Metrics](ADR018/metrics.md) hold the parity rows. [ADR030](ADR030-pricing.md) holds the plan rules. [ADR013](ADR013-secrets.md) owns OpenBao, where tokens live. [ADR022](ADR022-tenant-isolation.md) owns the tenant egress denies this component must not weaken.

## Context

Render streams a workspace's logs to a provider the workspace names ([log-streams](https://render.com/docs/log-streams), read 2026-12-10):

- "Render streams logs over TLS-encrypted TCP" as RFC 5424 syslog lines, for example `<6>1 2021-03-31T16:00:00-08:00 test-service cron-12345 74440 cron-12345 - hello this is a test`. The endpoint is `host:port`, with an optional token. Datadog and Loggly endpoints use HTTPS and JSON (m1005, below).
- A workspace sets a default (send or drop) for every service and datastore, as every plan does ([render.com/pricing](https://render.com/pricing): "Log streams ✓ ✓ ✓ ✓"). A Pro workspace can leave one resource out, and "Forwarding to a different destination requires a Scale workspace or higher".
- "Render does not emit logs for static sites", and "Log streaming traffic does not count against your workspace's outbound bandwidth usage".
- The pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) has `/logs/streams/owner/{ownerId}` (GET, PUT, DELETE; `endpoint`, `token`, required `preview: send|drop`), `/logs/streams/resource` (GET) and `/logs/streams/resource/{resourceId}` (GET, PUT, DELETE; `setting`, `endpoint`, `token`).

bex already holds the data per workspace: Alloy ships every pod's lines into Loki labelled by namespace, app, type and level (`deploy/gitops/base/log-shipper.yaml`), and `internal/logs` already tails Loki for `/v1/logs/subscribe`.

## Decisions

**D1. A forwarder, apart from bex-api.** `cmd/log-forwarder` is a second entrypoint of the bex-api image, deployed as its own Deployment (`log-forwarder`, its own ServiceAccount with no Kubernetes API access), as `cmd/s3gw` is. bex-api never dials a tenant-chosen endpoint. The forwarder reads the settings from the control plane's database (`log_stream_settings`), the tokens from OpenBao, which resource a line is from the cluster's App, Database and KeyValue objects (read-only, `deploy/gitops/base/log-forwarder-rbac.yaml`), and each streaming workspace's lines from Loki by that workspace's own namespace (a workspace's id is its namespace), so a line of one workspace cannot reach another's endpoint. Each workspace has its own sender per destination, even where two workspaces name the same endpoint. It does not reuse `internal/logs`' selector builder, which is bound to the read API's query type: its selector is `{namespace="<ws>", type=~"app|postgres|keyvalue"}` (`logforward.Selector`). It runs in `bex-system` and not in a namespace of its own: OpenBao's Kubernetes role is bound to `bex-system` ServiceAccounts (`scripts/bao-k8s-auth.sh`), and a second namespace would add a role binding and cross-namespace database policies for no gain once D3 confines its egress by pod selector.

**D2. What is streamed.** Application lines of a workspace's web services, private services, background workers, cron jobs and Postgres databases (Loki `type=app` and `type=postgres`). Static sites stream nothing. Request lines (`type=request`) and build and platform lines stream nothing: Render's page names "services and datastores" and its example is an application line. A line the 6,000-lines-a-minute cap dropped (ADR010) is not in Loki and so is not streamed.

**D3. Egress: public addresses only, checked at dial time.** The forwarder's CiliumNetworkPolicy (`deploy/gitops/base/log-forwarder-egress.yaml`, which `scripts/gitops-validate.sh` holds to its shape) allows egress to DNS, Loki, the control-plane database, OpenBao, and the public internet through a CIDR rule that excludes the private, link-local and carrier-grade ranges. Its dialer also refuses, at each dial and on the address it is about to connect to (`netutil.SafeDialContext`, which resolves and checks every answer and dials the address it checked), a loopback, private, link-local, multicast, unspecified, carrier-grade-NAT or cluster address, so a DNS answer that changes after the write-time check cannot reach bex's network. The write path refuses an endpoint whose host is such an address or resolves to one, as the first line only.

**D4. Tokens are write-only and sealed in OpenBao.** A token is stored in OpenBao KV at `log-streams/<scope>` under the workspace's tenant prefix (the `internal/secrets` store), never in Postgres, never returned by REST or GraphQL, and never logged. `GET` answers the endpoint and `preview`, and reports no token field. A write that changes the endpoint without sending a token removes the stored one, so a token meant for one provider is never sent to another; a write that leaves the endpoint as it is keeps it. The forwarder logs in to OpenBao as its own role, `bex-log-forwarder`, which can read `tenants/data/default/log-streams/*` and nothing else (`scripts/bao-k8s-auth.sh`), not as bex-api's read-write `tenants/*` role: it is the one platform pod that dials tenant-chosen hosts. A workspace's deletion removes its tokens (`logstreams.WorkspacePurger`).

**D5. Delivery is at-most-once with a bounded buffer.** Each destination has one TLS connection and a bounded in-memory buffer. A destination that is down or slow loses the oldest lines past the buffer, counted by `bex_log_forwarder_lines_dropped_total`, and no other destination waits on it. After a restart the forwarder resumes from the present: lines written while it was down are not replayed. Render documents no replay either.

**D6. Setting changes apply within a minute.** The forwarder re-reads the settings every 30 seconds, without a restart.

**D7. The `preview` setting is stored and read back but has no effect.** PR previews are a signed-off divergence ([`.pm/DO_NOT_DO.md`](../.pm/DO_NOT_DO.md)), so no preview instance exists whose lines it could send or drop. The field is required on the owner `PUT`, as in Render's schema.

**D8. Plan and role rules.** Every plan sets the owner default. Pro and higher may `drop` a resource; Scale and higher may `send` a resource elsewhere (`core.FeatureLogStreamDrop`, `core.FeatureLogStreamRedirect`). Changing a stream needs the workspace's Admin role.

**D8a. Traffic is not billed.** Render: "Log streaming traffic does _not_ count against your workspace's outbound bandwidth usage". The forwarder runs on the platform pool, where the egress meter does not run (it runs on tenant and sandbox pool nodes), and `scripts/gitops-validate.sh` holds that node selector.

**D8b. The line.** Facility 0, so PRI is the severity: Render's eight levels map to 0 (emergency) to 7 (debug), and a line with no recognized level is 6 (info). HOSTNAME is the service's name, APP-NAME `<type>-<instance>` (type word `web`, `pserv`, `worker`, `cron`, `postgres` or `keyvalue`; instance the pod's name after its last dash), PROCID `-`, MSGID the resource's public id, STRUCTURED-DATA `-` (or the token, below), then the line as stored. Messages are framed by octet counting (RFC 5425), so a message with a newline in it stays one message.

**D9. Health.** The forwarder exposes `bex_log_forwarder_lines_sent_total`, `_lines_dropped_total`, `_send_failures_total`, `_oldest_buffered_age_seconds` and `_destinations`, aggregated: a workspace label would exceed ADR010's series budget, so the per-workspace detail is a log line. Alerts: `LogForwarderDown` and `LogForwarderDestinationsFailing` (`deploy/gitops/base/rules/`). The customer is told nothing of a failure, as Render documents no notice.

## HTTPS providers (w6/m1005)

Render: "Render streams encrypted logs over HTTPS as JSON payloads. These JSON payloads have provider-specific schemas", HTTPS is "only available for the specified providers" (Datadog and Loggly), and "if an endpoint doesn't match a supported HTTPS provider, Render treats it as a syslog destination" ([log-streams](https://render.com/docs/log-streams#https-endpoints), [datadog](https://render.com/docs/datadog#stream-logs), read 2026-12-12). `logforward.providerOf` decides by the endpoint's host, and the sender shares the syslog sender's bounded queue, drop counters, failure gauge and dial-time address check.

| Provider | Endpoint recognized | Request | Payload |
| --- | --- | --- | --- |
| Datadog | `https://http-intake.logs.<site>/...` for the sites Render lists (`datadoghq.com`, `us3.`, `us5.`, `ap1.datadoghq.com`, `datadoghq.eu`, `ddog-gov.com`); the full URL is posted to as given, `/api/v2/logs` when it has no path | `POST`, `DD-API-KEY: <token>`, `application/json` | A JSON array of `{"message", "ddsource": "render", "service": <resource id>, "hostname": <type>-<instance>, "ddtags": "level:<level>"}`, Render's own example. At most 1000 entries and 4 MB a request (Datadog accepts 1000 and 5 MB). |
| Loggly | `https://logs-NN.loggly.com[:443]` | `POST /bulk/<token>/tag/render`, `text/plain` | Newline-delimited JSON: `{"render_service": <slug>, "render_instance": <resource id>-<instance>, "level", "log"}`; a line that is itself a JSON object keeps its own fields, with those three added where it has none. At most 1000 events and 4 MB a request (Loggly accepts 5 MB). |

Any other `https://` URL is not sent (it would be syslog to a host that is not `host:port`). A 5xx, 429, 408 or network failure puts the batch back at the head of the bounded queue and retries after the sender's backoff (or the intake's `Retry-After`, at most a minute); any other 4xx drops the batch, counted as `rejected`. The HTTP client resolves and checks every address at dial (D3), ignores proxy settings and follows no redirect, so a token is never sent to a second host.

Not verified against Render: Render's published examples are all there is, so the Datadog `service` is the resource id as in its example (not the service name, which Datadog users may expect), Loggly's tag is `render`, and a line's level is the lower-cased level label with `info` when it has none. A live Datadog account was not available (w6/m1005 t004).

## Not verified against Render

Render's documents do not say, and the pinned contracts do not show, so these follow the RFC and the example line. They are the first things to check against a real provider (t007 of w6/m1002 files a follow-up for each that a provider contradicts):

- Where a token travels. It is sent as an RFC 5424 structured-data element named by the token (`[<token>]`, characters an SD-NAME forbids removed, 32 at most). Render's page names no field.
- Octet-counting framing. Render's example shows one line, not the framing.
- The PROCID, which Render's example fills with a number and bex leaves `-`, and the type words.
- A workspace that has set no stream: `GET /v1/logs/streams/owner/{ownerId}` answers 200 with an empty endpoint and `preview: send`; Render's answer is not documented. An endpoint omitted from an owner `PUT` keeps the stored one.
- The `logStreamId` filter of `GET /v1/logs/streams/resource`: a resource's stream has no id of its own in Render's schema, so it filters by resource id.
- The role: Admin, as Render's dashboard gates workspace settings.
- Render's own MCP server has no log stream tool (`render-mcp-tools.json`, 55 tools), so bex adds none.

## The metrics stream (w6/m1003)

**D10. Settings.** One stream per workspace in `metrics_stream_settings` (provider, URL, whether a token is stored), served as Render's `/metrics-stream/{ownerId}` (GET, PUT, DELETE) and the dashboard's `otelIntegrationForOwner`, `createOtelIntegration`, `updateOtelIntegration` and `deleteOtelIntegration`. Pro and higher (`core.FeatureMetricsStream`, checked after authorization, as Render's pricing table has it) and Admin only. The URL must be `https://` with a public host, checked at write time and again at every dial. The token follows D4 at `metrics-streams/<workspace>` in OpenBao, read by the forwarder's role. A `GET` of an unset stream answers 404, as the pinned OpenAPI declares. `DATADOG` needs a token. `create` and `update` are one operation, as REST's `PUT` is.

**D11. The exporter runs inside the forwarder.** `internal/metricsstream`'s exporter is a second loop of `cmd/log-forwarder`, so it shares the forwarder's pod, its public-only egress policy (plus Prometheus) and its dialer (`netutil.SafeDialContext`, redirects not followed). Every 60 seconds (Render states no interval) it reads each streaming workspace's web services, private services and background workers from the cluster, and their series from Prometheus with the PromQL of the Render-shaped `/metrics` reads (`metrics.StreamServiceQueries`, built on the same matchers: no second set of queries). Static sites and cron jobs send nothing. Settings and tokens are re-read each tick, so a `DELETE` stops the stream within a minute. Counters: `bex_metrics_exporter_points_sent_total`, `_sends_total{provider}` and `_failures_total{reason}`; per-workspace detail is a log line.

**D12. What is sent.** OTLP/HTTP protobuf to the URL with `/v1/metrics` appended (unless it ends so already), one resource per service instance with `service.name`, `service.id`, `service.instance.id` (the pod; for the HTTP and disk series the service id, as Render notes) and `service.project` and `service.environment` where the service has them. Metrics: `render.service.cpu.limit` and `cpu.time` (sum), `memory.limit`, `usage` (working set), `rss` and `cache`, `network.transmit.bytes` and `receive.bytes` (sums), for a web service `http.requests.total` (sum) and `http.requests.latency` (`quantile` 0.50, 0.95, 0.99), each with `host` and `status_code`, and for a service with a disk `disk.capacity` (its provisioned size) and `disk.usage`. Cumulative series start at the exporter's start time. Traefik's counters carry a router, not a host, so a router's host comes from its Ingress rule. `DATADOG` posts Datadog's v2 series JSON to `<url>/api/v2/series` with `DD-API-KEY`, every attribute a `key:value` tag, every series a gauge (a cumulative value is sent as it is).

Provider auth headers (`metricsstream.AuthHeader`): `CUSTOM`, `GRAFANA` and `BETTER_STACK` `Authorization: Bearer`; `HONEYCOMB` `x-honeycomb-team`; `NEW_RELIC` `api-key`; `SIGNOZ` `signoz-ingestion-key`; `GROUNDCOVER` `apikey`; `LOGFIRE` `Authorization: <token>`; `DATADOG` `DD-API-KEY`.

**Not verified against Render or a provider (metrics):** the push interval; the units (`By`, `s`, `{cpu}`, `{request}`: Render's page states bytes and seconds only); whether Render's cumulative series are sums with these start times; each non-custom provider's header above, which follows that provider's own OTLP documentation and not a live account (Grafana Cloud's OTLP gateway takes the instance id and token as Basic auth, which a single token cannot express); Datadog's metric type for cumulative values; `service.instance.id` for disk series; the 404 of an unset stream.

## Not decided here

HTTPS providers and their JSON (m1005), datastore metrics (m1006) and the dashboard page (m1004) build on D1 to D6.
