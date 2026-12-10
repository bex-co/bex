# w37 · m947 — A refused write never reads `success` in the audit log, as Render's `status` means

**Worker:** worker37 **Goal:** An audit row reads `success` only for an action that happened. Every write verb's allowed row waits until its write lands, by construction, so Render's REST audit log, the CSV export, and the events and webhooks built from audit rows report only what happened. **Status:** blocked (t001–t005 and t007–t009 done; t006 waits for production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Inventory the write verbs that record their allowed row before a guard can still refuse](done/t001.md) — **DONE** | 45m | — |
| t002 | [Hold each allowed-write row until its verb succeeds](done/t002.md) — **DONE** | 90m | t001 |
| t003 | [REST, GraphQL, MCP and the S3 gateway write held rows on success and drop them on refusal](done/t003.md) — **DONE** | 75m | t002 |
| t004 | [A guard test drives every inventoried verb to a refusal on each surface](done/t004.md) — **DONE** | 60m | t003 |
| t005 | [Ledger, ADR006 and the absorbed notes](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Live check on dev-37](t006.md) | 30m | t005 |
| t007 | [Render parity](done/t007.md) — **DONE** | 30m | t006 |
| t008 | [Simplify](done/t008.md) — **DONE** | 20m | t007 |
| t009 | [Test coverage](done/t009.md) — **DONE** | 45m | t007 |
| t010 | [Closeout](t010.md) | 15m | t009 |

## Definition of done

1. On `dev-37`, through REST, GraphQL and MCP each, these refusals add no `success` row to `GET /v1/owners/{ownerId}/audit-logs` (with and without `includeBexEvents=true`), to GraphQL `auditLogs` or to the CSV export: a cron-run trigger on a nonexistent `srv-` id (`POST /v1/cron-jobs/{id}/runs`, `runCronJob`, `run_cron_job`; 404), a Key Value delete by a non-Admin Developer in a protected environment (403), and a webhook update that fails validation (400). A denial still reads `error`, as today.
2. The same three calls, made valid, each record exactly one `success` row: the cron run's, `DeleteRedisEvent` and `UpdateWebhookEvent`.
3. A project delete that fails after it deleted one of its services keeps that service's `DeleteServerEvent` row (a test).
4. Making any verb on t001's inventory record its row at authorization again, or mounting a write route outside the held-rows buffer, fails `go test ./...` in `lego/backend`.
5. `go test ./...` passes in `lego/backend`, and the ADR018 Audit logs row, ADR006 § Audit log and `docs/render-artifacts/audit-logs-api.md` state the rule.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w37` (the workspace audit log), 2026-12-10, item 1, verified against `origin/main@933fe620c7` the same day. Absorbs the audit-log slice of w34-routine/114, 115, 116, 117, 119, 120, 121, 122, 126, 128, 150, 152, 160, 165, 187, 192, 196, 198, 201, 260 and 455. Each carries a 2026-12-10 scope note saying what stays open there. Production evidence: [w34-routine/114](../../../w34-routine/114.md) (three refused `failover_postgres` calls wrote three `success` rows on 2026-11-26; the Postgres verbs were since fixed one by one in [w36/m843](../../../w36/done/m843/README.md)) and [w34-routine/119](../../../w34-routine/done/119.md) (a 404 on a nonexistent `srv-` wrote a `success` row).
- **Verified in code:** `authorizeAndAudit` writes an allowed write's row as soon as authorization passes (`lego/backend/internal/core/base.go:1073`) unless the verb opted into `WithDeferredAllowedWriteAudit` (`core/audit.go:680`). Of the 57 verbs the absorbed notes name, 51 still do not. Among them: `keyvalue.Service.DeleteKeyValue` (`keyvalue/service.go:904`), refused afterwards by `requireUnprotected` and recorded as Render's `DeleteRedisEvent` (`audit/service.go:229`); `webhooks.Service.Update` (`webhooks/service.go:986`, `UpdateWebhookEvent`); `deploys.Service.Trigger`; and `apps.Service.TriggerCronRun` (`apps/service.go:5192`). `resolveAuthorizedApp` records the row and then answers `ErrNotFound` (`core/base.go:1617-1622`). About 264 write-relation authorization sites exist in `lego/backend/internal`, about 69 of them deferring inline.
- **Render:** [render.com/docs/audit-logs](https://render.com/docs/audit-logs) (read 2026-12-10) defines `status` as "Indicates whether the event's associated action succeeded", one of `success` and `error`, which is the pinned OpenAPI's `auditLog.status` enum.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). The Audit logs row of [ADR018](../../../../docs/ADR018/identity-workspaces-account.md) already states "a create refused after authorization records no `success` row". [ADR006 § Audit log](../../../../docs/ADR006-bex-api.md#audit-log-w4m10). Audit logs are a Pro-and-higher feature ([ADR030 § 9](../../../../docs/ADR030-pricing.md)).
- **Expected outcome:** The Render-shaped REST audit log, the CSV export a Pro workspace hands its auditors, and the events and webhooks built from audit rows stop showing actions that never happened. A new write verb cannot bring the bug back.
- **Why now:** Twenty-one notes since 2026-11-26 each fix a few verbs (w36/m843, w2/m813, w2/m810 and w8/379 so far), and every new write verb starts out with the bug. Since [w22/m903](../../../w22/done/m903/README.md), the REST list answers Render's event names by default, so a refused Key Value delete or webhook update reads as Render's `DeleteRedisEvent` or `UpdateWebhookEvent` with `success`.
- **Kept, not reopened:** A denial reads `error` with `metadata.outcome: denied`, and a write refused after authorization records no row ([w4/m321](../../../w4/done/m321/README.md)). Render's docs do not say which failures it records as `error`. A read-only capture of Render's log ([w10/002](../../../w10/blocked/002.md)) would settle that.
- **Render parity:** Included: the REST audit log and CSV export, GraphQL `auditLogs`, and the events feed and webhooks built from audit rows. MCP has no audit-log tool on Render or on bex, but the rows MCP calls cause follow the rule.

## Outcome

- **2026-12-10, `70f21bdb8f`:** every allowed-write row waits for its call's answer (`core.HeldWrites`). REST holds per request, GraphQL per root field, MCP per tool call and the S3 gateway per request. In-process child deletes keep their own rows (`core.RunHeld`). The MCP `update_blueprint` and REST member double rows are gone, and `workspaces.ResumeWorkspaceCreation` is a read. `TestNoRefusedCallRecordsASuccessRow` drives every REST route, GraphQL root field and MCP tool to a refusal and fails on a `success` row. `TestRefusedWritesLeaveNoSuccessRowOnEverySurface` makes definition of done 1 and 2's calls through the full API. `TestAFailedProjectDeleteKeepsTheRowOfTheServiceItDeleted` is item 3. Definition of done 4 and 5 hold: `go test ./...` passes in `lego/backend`, and the real-Postgres suite passed in the ship gates.
- **Left:** t006's live check. `dev-37` cannot exist: `scripts/dev-env.sh` takes 1 to 10, and the shipping host has no kind, kubectl or helm. The check therefore runs on production as the QA user once its pin carries `70f21bdb8f` (t006), and then t010 closes out.
