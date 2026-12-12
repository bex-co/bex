# w6 · m1003 — A Pro workspace's service metrics stream to its OpenTelemetry provider, as Render's Metrics Stream does

**Worker:** worker6 **Goal:** a Pro or higher workspace's Admin sets a metrics stream with a provider, URL and token through `/metrics-stream/{ownerId}`. bex then pushes its services' CPU, memory, network, HTTP and disk metrics under Render's names and attributes over OTLP, and in Datadog's own format to Datadog, as [render.com/docs/metrics-streams](https://render.com/docs/metrics-streams) and its [reference](https://render.com/docs/metrics-streams-reference) describe. **Status:** blocked (t001–t003, t005–t007 done; t004 walked 2026-12-12 and found the network series missing, fixed in `02a529c47e`; it waits for the production pin carrying it, t008 closes after it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [`/v1/metrics-stream/{ownerId}` and its GraphQL, Pro and higher, Admin only, with a write-only token](done/t001.md) — **DONE** | 1h30m | w6/m1002/t001 |
| t002 | [An exporter pushes each streaming workspace's service metrics over OTLP under Render's names and attributes](done/t002.md) — **DONE** | 3h | t001, w6/m1002/t004 |
| t003 | [Datadog receives the same metrics in its own format](done/t003.md) — **DONE** | 1h | t002 |
| t004 | [Walk on dev-6 and production with an OpenTelemetry collector, then the ledgers say what shipped](t004.md) | 1h15m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

## Definition of done

- On production, in a disposable Pro workspace, `PUT /v1/metrics-stream/{ownerId}` with `provider: CUSTOM`, an OTLP/HTTP URL and a token makes a collector at that URL receive the metrics below, each with `service.name`, `service.id` and `service.instance.id`, and `service.project` and `service.environment` where set, within minutes:
  - `render.service.cpu.limit` and `cpu.time`;
  - `memory.limit`, `memory.usage`, `memory.rss` and `memory.cache`;
  - `network.transmit.bytes` and `network.receive.bytes`;
  - for a web service, `http.requests.total` and `http.requests.latency`, with `host` and `status_code`;
  - for a disk, `disk.capacity` and `disk.usage`.
- The token travels as `Authorization: Bearer`, and `GET` never returns it.
- A Hobby workspace's write and a non-Admin's write are refused. Static sites, cron jobs and one-off jobs send nothing, as on Render.
- With `provider: DATADOG`, the same metrics arrive through Datadog's own intake (checked against a recording receiver).
- `DELETE` stops the stream. Only the public-address dialer from m1002 t004 is used.
- ADR018 § Metrics "Metric streams (external)" reads ✅ for REST and GraphQL for service metrics, with datastores left to [m1006](../../m1006/README.md) and the dashboard to [m1004](../m1004/README.md).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-10, item 2, verified and filed by the user. Checked against `origin/main` at `2e21afd198`.
  - **Render:**
    - [metrics-streams](https://render.com/docs/metrics-streams): "push a variety of service metrics … to an OpenTelemetry-compatible observability provider" on Pro and higher. "Render does not emit metrics for" static sites, cron jobs and one-off jobs. For Datadog, "Render pushes metrics in Datadog's native format". A custom endpoint authenticates "via an API key provided as a bearer token in an `Authorization` header". Only workspace admins set it up. The traffic does not count as outbound bandwidth.
    - [metrics-streams-reference](https://render.com/docs/metrics-streams-reference): the metric names and attributes listed in the definition of done.
    - [render.com/pricing](https://render.com/pricing): "OpenTelemetry metrics stream | - | ✓ | ✓ | ✓".
    - The pinned OpenAPI has `/metrics-stream/{ownerId}` GET/PUT/DELETE, with `provider` (`BETTER_STACK`, `GRAFANA`, `DATADOG`, `NEW_RELIC`, `HONEYCOMB`, `SIGNOZ`, `GROUNDCOVER`, `LOGFIRE`, `CUSTOM`), `url` and `token`.
  - **bex at `2e21afd198`:** [ADR018 § Metrics](../../../../docs/ADR018/metrics.md) "Metric streams (external)" is `—`, "External metrics-drain — non-goal". Prometheus already holds the data `lego/backend/internal/metrics/source.go` reads: `container_cpu_usage_seconds_total`, `container_memory_rss`, `container_memory_cache`, `container_network_*`, `kubelet_volume_stats_*`, and Traefik's request counters.
- **User decision:** see [m1002](../m1002/README.md#source--goal-linkage).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a Pro team that charts its Render services in Grafana, Datadog, Honeycomb or New Relic sees the same series from bex, under the same names, so its dashboards and alerts carry over.
- **Why now:** it shares m1002's design record, egress rule and token store, and [m1006](../../m1006/README.md) (datastore metrics) and [m1004](../m1004/README.md) (the dashboard form) depend on it.
- **Assumption:** Render states no export interval. bex pushes every 60 seconds, which t005 compares with what Render actually sends if a Render account allows.
- **Render parity task included (t005):** the change is customer-facing on REST, GraphQL and the metrics a customer receives.
