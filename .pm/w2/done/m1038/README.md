# w2 · m1038 — A service update answers the same on REST, GraphQL and MCP: an empty plan, build source or notification setting is refused as Render's enums refuse it, and `update_service` takes `cacheProfile`

**Worker:** worker2 **Goal:** REST `PATCH /v1/services/{id}`, GraphQL's service setters and MCP `update_service` accept the same settings and refuse the same empty values: `serviceDetails.plan: ""`/`null` and `buildSourceId: ""` are 400s; an explicit `""` for `notifyOnFail`, `notificationsToSend`, `previewNotificationsEnabled` or `renderSubdomainPolicy` is refused with its enum's values instead of becoming `default`/`enabled`; MCP `update_service` takes `cacheProfile`; and MCP `create_web_service` refuses a `type` it cannot create. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Re-check w34-routine/534, 532, 287 and 542 against current code — **DONE** | 20m | — |
| [t002](done/t002.md) | REST PATCH /v1/services/{id} refuses an empty or null plan and an empty buildSourceId — **DONE** | 40m | t001 |
| [t003](done/t003.md) | An explicit empty notification or subdomain setting is refused on every surface — **DONE** | 60m | t001 |
| [t004](done/t004.md) | MCP update_service takes cacheProfile, and the field-for-field test reads ServicePatch — **DONE** | 40m | t001 |
| [t005](done/t005.md) | MCP create_web_service refuses a type it cannot create — **DONE** | 25m | t001 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, ~4h35m**.

## Definition of done

1. On dev-2, `PATCH /v1/services/{id}` with `{"serviceDetails": {"plan": ""}}`, with `{"serviceDetails": {"plan": null}}` and with `{"buildSourceId": ""}` answers 400, as MCP `update_service` with `plan: ""` and GraphQL `updateServicePlan(plan: "")` do; the plan and build source read back unchanged.
2. On each surface that carries them, an explicit `""` for the four settings answers 400 naming Render's values (`default, notify, ignore`; `default, none, failure, all`; `default, false, true`; `enabled, disabled`) and leaves the stored value unchanged; omitting them keeps the current value on update and the default on create.
3. MCP `update_service` with `cacheProfile` changes it as REST and GraphQL do, and `TestUpdateServiceMatchesRESTPatchFieldForField` derives its fields from `apps.ServicePatch`, so a field added to one surface only fails it.
4. MCP `create_web_service` with `type: "static_site"` or `"cron_job"` answers a refusal naming `create_static_site`/`create_cron_job` and creates nothing; `tools/list` shows `type`'s enum.
5. `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-12), item 3, filed by `/pm them to w2`. Absorbs [w34-routine/534](../../../w34-routine/done/534.md), [532](../../../w34-routine/done/532.md), [287](../../../w34-routine/done/287.md) (the `cacheProfile` half; `runtime` shipped with w33/m973 t003) and [542](../../../w34-routine/done/542.md); each carries a 2026-12-12 scope note.
- **Verified in code (origin/main `7fe1164001`):** `apps/rest.go:46` declares `serviceDetails.plan` a plain `string` and `toServicePatch` applies it only when non-empty (`:1386`); the four normalizers (`apps/service.go:4879,4894`, `apps/notification_policy.go:31,54`) map `""` to the default on update as on create; `updateServiceArgs` (`apps/mcp.go:126`) lacks `cacheProfile` though `ServicePatch.CacheProfile` exists (`apps/settings.go:64`); `createWebServiceArgs.Type` (`apps/mcp.go:229`) has no enum.
- **Render:** the pinned OpenAPI's `notifySetting` (`default, notify, ignore`), `renderSubdomainPolicy` (`enabled, disabled`), the notification override's `notificationsToSend` (`default, none, failure, all`) and `previewNotificationsEnabled` (`default, false, true`), and `servicePATCH`'s plan enum: `""` is a member of none, so Render's schema refuses it. `buildSourceId` is a plain string there, so Render's answer to `""` is unverified; bex refuses it as no Build Source id, labelled so. Render's `create_web_service` has no `type` argument.
- **ADR018 rows:** [Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md) (service settings, Build Sources, Edge caching); [API contract](../../../../docs/ADR018/api-contract.md).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../../docs/ADR006-bex-api.md), one Core and three adapters.
- **Expected outcome:** an update that sends a blank value is told so on every surface, instead of silently doing nothing (plan) or resetting a choice to its default (notifications, subdomain).
- **Why now:** `PATCH` with `plan: ""` answers 200 and changes nothing, a cleared form field resets a notification choice, and `cacheProfile` is the one service setting an MCP agent cannot change.
- **Render parity task:** included (t006). REST, GraphQL and MCP change; the dashboard's settings forms call the GraphQL setters.
