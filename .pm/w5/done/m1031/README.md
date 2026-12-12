# w5 · m1031 — Postgres and Key Value alerts name the affected datastore

**Worker:** worker5 **Goal:** A recipient can identify an affected datastore directly from its alert and still use its stable ID for lookup. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record the datastore display name with observed facts — **DONE** | 45m | — |
| [t002](done/t002.md) | Use recorded names in outbound webhooks and push alerts — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Keep history and resends faithful after rename or deletion — **DONE** | 20m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 35m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

## Definition of done

- Give a Postgres database and a Key Value instance different display names from their resource IDs. Observe an outage and recovery for each and a failed Postgres backup. Verify each signed webhook’s `data.serviceName` and unchanged `data.serviceId`, and resolve `data.id` to the correct event.
- REST history, GraphQL, MCP and dashboard Activity show the name present in the saved payload. Existing opted-in push messages use that name and retain the correct route.
- Rename or delete after observation. Retries and Resend keep the original payload. New events reflect a rename. Old facts without a name remain readable with an ID fallback.

## Source + Goal linkage

- **Source:** w5 brainstorm round 19, item 4, verified 2026-12-11 on webhook code matching `f299f25fa3`. Passed named Database and KeyValue fixtures through bex’s observation functions, PostgreSQL 17 fact recording, feed, fan-out and a local signature-verifying receiver. All four outage and recovery payloads and their four history rows had the resource ID in both fields. The `datastore_event_facts` branch of `webhookEventsQuery` selects `datastore_id` twice.
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md#render-parity-first), pillars 1–3. [ADR018](../../../../docs/ADR018/platform-events-integrations.md), Outbound event webhooks and Charges and delivery rows name a deleted resource.
- **Expected outcome:** Incident responders see the database or cache name immediately, including in retained delivery history.
- **Why now:** [w6/m101](../../../w6/done/m101/README.md) covered App names. [w2/m96](../../../w2/done/m96/README.md) reads history from the saved request. Once a name is missing from that request, a later lookup cannot reliably recover it.
- **Render parity included.** [Render’s request body](https://render.com/docs/webhooks#request-body) separates the name from the ID. Its [event history](https://render.com/docs/webhooks#history-of-webhook-event-changes) records the addition of the name to all payloads. Capturing it at observation time and using the shared feed for push are bex choices.
- **Scope boundary:** Leave existing payload bytes, notification opt-ins, event timing and event detail fields unchanged. Coordinate schema work with w37/m1014, which owns separate Postgres event details.

## Verification on 2026-12-12

- On `4bb823dc3a`, the signed requests for both outage and recovery pairs and a failed export all repeated the datastore ID as the name. The Activity test found the same ID twice.
- [The parity record](../../../../docs/render-artifacts/webhooks-api.md#observed-datastore-names) covers the observation fixtures, signed requests, event lookup, retry and Resend after deletion and history across all three APIs. A separate PostgreSQL 17 migration check applied the down and up scripts to a temporary copy of the table with a legacy row. The row kept its ID fallback.
- `TestDatastorePushIsOptInOnly` checks the labels, routes, opt-in and workspace scope using a test queue. The Activity component test uses mocked hooks. The implementation shares one fact assembler between the reconciler’s PostgreSQL and in-memory stores. The feed supplies both webhooks and push without looking up live resources.
- The affected PostgreSQL, webhook and push cases passed three times under `-race`. Backend `go test ./...`, operator `make lint`, and dashboard `yarn lint` and `yarn test` passed.
