# Deprecated surface removal — 2026-12-27

This record is the breaking-change boundary for [w22/m1228](../../.pm/w22/blocked/m1228/README.md), which follows the [2026-07-27 removal](deprecated-surface-removal-2026-07-27.md). Each operation below kept a second, bex-only name after Render's name, or a plural form, replaced it. Under [ADR008 § Render parity first](../ADR008-vision.md#render-parity-first) an operation has one name on REST, GraphQL and MCP, so the second names are gone. Production calls in the 30 days before the removal are in the milestone's counts table.

## Caller migration

| Removed contract | Canonical replacement |
| --- | --- |
| MCP `list_service_events` | MCP `list_events`, Render's tool. It differs in four ways: `eventTypes` is an array (`["deploy_ended", "build_ended"]`) where the alias took one `type` string, comma-separated types included; with no `startTime` it reads the last 7 days where the alias read the last hour; it answers Render's text, the JSON array of events followed by a `cursor:` line, where the alias answered structured `{events: [{event, cursor}]}`; and an event carries no cursor of its own: the `cursor:` line is the last event's, and passing it back reads the next page. |
| MCP `get_git_connection` | MCP `list_git_connections`. A workspace can hold several connections. |
| GraphQL `gitConnection(ownerId)` | GraphQL `gitConnections(ownerId)` |
| REST `GET /v1/git/connection` | `GET /v1/git/connections` |
| REST `DELETE /v1/git/connection` | `DELETE /v1/git/connections/{installationId}`, or GraphQL `disconnectGit(installationId)`: a delete names the installation it removes. |
| GraphQL `setIdleTimeout(id, idleTTLSeconds)` | Nothing. A Free web service spins down after 15 minutes without inbound traffic, as on Render, and since w1/m1124 the mutation accepted only `0`, which changed nothing. |
| GraphQL `Service.idleTTLSeconds` | Nothing. It read `0` for every service since w1/m1124. |
| GraphQL `ServiceEventDetails.instanceCountFrom` and `instanceCountTo` | `fromInstances` and `toInstances`, the names Render's API uses and bex's REST and MCP answer with. They were retired a day after the rest (2026-12-28), once production's dashboard no longer asked for them, so that a tab still open on an older bundle kept its events query working. |

A removed MCP tool answers as any unknown tool does, a JSON-RPC `-32602` `tool '<name>' not found`. A removed GraphQL field fails validation as any unknown field does. A removed REST route answers 404 `not found`, as any unknown route does. `lego/backend/internal/api/retired_aliases_test.go` fails if any of the nine comes back, and its message names the replacement. It also fails if one of the names kept below goes.

## Compatibility deliberately retained

- REST `PATCH /v1/services/{id}` and MCP `update_service` keep `idleTTLSeconds`, so `0` still succeeds and any other value gets the fixed-window sentence instead of an unknown-field error (w1/m1124).
- MCP `get_datastore_metrics` stays: it is no alias but a bex extension with its own data (disk, replication lag, slots, transaction exhaustion, lock delays, load).
- `github.Service.GetConnection` stays: agent sessions use it to find their workspace's connection. No surface serves it.
- GraphQL `ServiceEventDetails.fromCount` and `toCount` stay: the released mobile app reads them.
