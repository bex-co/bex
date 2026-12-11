# Managed Key Value logs contract

**Captured:** 2026-07-16 · **Implemented:** w3-routine/m30

## Source evidence

Render's current [List logs API](https://api-docs.render.com/reference/list-logs) uses one repeatable `resource` filter for every log-producing resource and explicitly lists Key Value (`red-…`) alongside servers, cron jobs, jobs, Postgres, and workflows. Its documented controls include `startTime`, `endTime`, `direction`, `resource`, `instance`, `text`, and `limit`. Render's [logging guide](https://render.com/docs/logging) shows a default recent window, time-range selection, search, and per-instance filtering. The [managed Key Value guide](https://render.com/docs/redis) states that Valkey store output is available in logs.

The same artifact that documented Postgres logs (`docs/render-artifacts/postgres-logs.md`) covers Key Value: Render's List-logs API routes `resource=red-…` through the same endpoint and contract as `resource=dpg-…`. bex mirrors that unification — one shared generic query, one dedicated compatibility API.

## bex contract

- REST `GET /v1/logs?resource=red-…`, GraphQL `logs(resource: "red-…")`, and MCP `list_logs(resource: ["red-…"])` all call the same keyvalue-scoped core query. The dedicated Key Value REST, GraphQL, and MCP compatibility adapters remain available and delegate typed ids to that same production core.
- Supported Key Value filters are RFC3339 start/end time, direction, text search, instance, level (w5/m139), and limit. Service/request concepts (`type`, host, HTTP method/status/path, build, and pre-deploy) return a named 400 instead of being ignored.
- **Level (w5/m139).** Valkey prefixes each of its own lines `<pid>:<role> <date> <time> <marker> `; the marker is its severity: `#` warning, `*` notice → `info`, `-` verbose and `.` debug → `debug`. A line without the prefix (the start-up banner) has no level. The log shipper's `type=keyvalue` pipeline stamps the same `level` label for history, and `datastorelogs.ValkeyLevel` applies it to the pod and live reads; both are tested against `lego/backend/internal/logs/testdata/tenant-log-lines.json`. Render's level names map through the same buckets as Postgres (`notice` → info, `critical` → error).
- `GET /v1/logs` (and GraphQL `logs`, MCP `list_logs`) pages follow the chosen direction exactly like service and Postgres logs: backward (the default) lists the most recent first, forward the oldest first (w8-routine/m116). The dedicated Key Value adapters keep their unpaged list oldest-first after the direction applies the limit. Each line carries `resource=red-…`, `type=keyvalue`, the Valkey pod as `instance`, and `container=valkey` when supplied by the source.
- The dashboard's Logs page is its own URL, `/keyvalue/<red-id>/logs`, as Render's is `/r/<red-id>/logs` (w3-routine/m649; the old `?tab=logs` lands there with its range and filter keys), and it keeps its range and filters in the URL. Its controls are Render's search box, whose Add a filter offers `level:` alone as Render's datastore explorer does, a debounced text search and a level chip (a link naming an instance opens as an `instance:` chip, w4/824), then the shared range ladder (Last hour by default, `w5/030`). Loading, empty, filtered empty, unauthorized, unconfigured-source, and upstream-error states are distinct. The first page holds the newest 100 lines of the range; scrolling the pane to its top (or **Load older** in the truncation notice) follows `nextStartTime`/`nextEndTime` back until `hasMore` is false, and a capped view says so, the same paging as the service Logs tab (`w4/m107`, extended to datastores in `w4/m136`). REST, GraphQL, and MCP return the same envelope for `red-` resources, and one adapter test walks the cursor chain on all three.

## Attribution and authorization invariants

1. `AuthorizeKeyValue(ctx, can_view_logs, red-id)` completes before a Loki or Kubernetes pod selector is built. The KeyValue CR's tenant label, not its namespace or display name, selects the authorization object.
2. The durable selector is exact equality on `{namespace="…", keyvalue="red-…"}`. `keyvalue` comes from the already authorized KeyValue CR's immutable metadata name, never a free-form caller selector.
3. The live fallback selects pods by the operator-stamped `app.bex.co/keyvalue=red-…` label and reads only the `valkey` container.
4. The operator stamps `app.bex.co/keyvalue=<name>` into tenant Valkey pod metadata. Alloy requires that marker before ingesting the stream, so platform/infrastructure Valkey instances without that label are excluded. It derives the Loki `keyvalue` label from `app.bex.co/keyvalue`; it never uses the mutable display name.
5. Tests seed two key-value pod sets and prove one query cannot mix the other, and prove REST, GraphQL, and MCP reject a foreign-workspace key-value store before the history source is called.

## Durability and degraded behavior

With `BEX_LOKI_URL`, the standard seven-day Loki history survives Valkey pod restarts. Without Loki, bex reads the current Valkey pod log buffer: search, range, direction, limit, and instance still work, but restarted-pod history is gone. With neither history nor pod-log source the APIs return 503 `logs source not configured`, and the dashboard explains that the installation has no key-value log source. An unreachable configured Loki surfaces its error; bex does not silently switch sources and disguise an outage.

**Live subscription (w5/m139).** `render logs -r red-… --tail` streams the Valkey pods' `valkey` container with the same parsing and `instance`/`text`/`level` filters, over WebSocket, SSE or NDJSON; the dashboard Logs tab tails on its range picker's Live tail, and opens on Last hour with no tail (w3-routine/m537). Walked on dev-5 with the pinned CLI: a `BGSAVE` run after the tail opened arrived live (`* Background saving started`, `* DB saved on disk`), and `--tail --level info` carried them while `--tail --level warning` carried only Valkey's own `#` lines (`# Warning, detected child with unmatched pid`).
