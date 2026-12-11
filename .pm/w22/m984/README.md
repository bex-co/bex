# w22 · m984 — Render's Python SDK reads a bex service's events: REST lists only Render's event vocabulary unless `includeBexEvents=true`

**Worker:** worker22 **Goal:** an unmodified `render-sdk==1.14.0` pages any bex service's `list_events` to the end without raising, and bex's own event types stay one opt-in parameter away, as w22/m903 did for the audit log. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Settle the 35 bex event types the SDK's `ServiceEventType` lacks: which have a Render name, which are bex-only | 45m | — |
| [t002](t002.md) | REST list-events answers only Render's vocabulary by default; `includeBexEvents=true` adds bex's types and admits them in `type` | 1h30m | t001 |
| [t003](t003.md) | Retire the "bex-named configuration events" rendertest entry; the default list is held to Render's enum | 1h | t002 |
| [t004](t004.md) | `render-sdk-compat.sh` pages `list_events` for a service holding bex-only events, on production in `bex-canary` | 1h | t002 |
| [t005](t005.md) | ADR018, the API contract note and the CLI checklist describe the default and the opt-in | 30m | t002 |
| [t006](t006.md) | Render parity | 30m | t003, t004, t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 45m | t006 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, ~6h30m**.

## Definition of done

1. On production, an unmodified `render-sdk==1.14.0` (Python) calls `list_events` for every service in `bex-canary` and pages each to the end with no exception. The services include a free web service that slept and woke (`service_hibernated`, `service_woken`) and one whose environment variables changed (`env_vars_changed`). The run is recorded in the CLI checklist with its date and production pin.
2. With no `includeBexEvents`, every REST row's `type` is a value of Render's list-events vocabulary as t001 settled it. With `includeBexEvents=true` the rows are today's, and `type=<bex-only type>` filters by it instead of answering 400.
3. GraphQL `serviceEvents`, MCP `list_events` and the dashboard's Events feed return the same rows as before.
4. `lego/backend/internal/rendertest/allowlist.go` has no `list-events` entry excusing `event/type`, and `go test ./internal/events/... ./internal/api/...` in `lego/backend` passes.
5. ADR018 records the per-type table and that the default is this proposal's recommendation under ADR008, not a user decision.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-10 (fourth run), item 1. Filed by `/pm them to w22` at `origin/main` `784d969b76`.
  - **Offline reproduction (`render-sdk==1.14.0`, Python 3.12):** `ServiceEventWithCursor.from_dict` raises `ValueError: 'env_vars_changed' is not a valid ServiceEventType`. It raises the same for `commands_changed` and `custom_domain_added`. `list_events` parses each row in turn, so one such row fails the whole page.
  - **The count:** bex has 76 event types (`lego/backend/internal/events/service.go:305-347` and the Render-named block above it). 35 are not in the SDK's 44-value `ServiceEventType`: `auto_deploy_changed`, `branch_changed`, `build_filter_changed`, `commands_changed`, `custom_domain_added`, `custom_domain_removed`, `custom_domain_verified`, `deploy_hook_regenerated`, `display_name_changed`, `docker_context_changed`, `dockerfile_path_changed`, `edge_cache_disabled`, `edge_cache_enabled`, `edge_cache_purged`, `env_group_linked`, `env_group_unlinked`, `env_vars_changed`, `headers_changed`, `idle_timeout_changed`, `ip_allow_list_changed`, `job_canceled`, `job_started`, `max_shutdown_delay_changed`, `notify_on_fail_changed`, `port_changed`, `pre_deploy_command_changed`, `publish_path_changed`, `root_directory_changed`, `routes_changed`, `service_environment_changed`, `service_hibernated`, `service_moved`, `service_woken`, `source_changed`, `subdomain_policy_changed`.
  - **Reach:** `service_hibernated` and `service_woken` are recorded whenever a free web service sleeps or wakes, and `env_vars_changed` whenever a service's variables change, so most services hold at least one.
  - **Today's REST:** `GET /v1/services/{id}/events` (`lego/backend/internal/events/rest.go:619`) has no filter for them. The rendertest allowlist keeps "bex-named types keep their enum violation" (`lego/backend/internal/rendertest/allowlist.go:101`; [ADR018 § API contract](../../../docs/ADR018/api-contract.md)).
  - **Precedent:** [w22/m903](../done/m903/README.md) answered the same failure in the audit log with `includeBexEvents` (`lego/backend/internal/audit/rest.go:360-379`).
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)). The SDK is part of the contract ([ADR104 D9](../../../docs/ADR104-sandbox-render-parity.md)), and the unmodified SDK is a client to verify, as the CLI is ([`DO_NOT_DO.md`](../../DO_NOT_DO.md)).
- **Expected outcome:** a script that reads service events with Render's SDK runs against bex unchanged.
- **Why now:** w22/m903 just showed that the SDK's closed enums turn a bex extension into a client crash. This is the same failure on a read most services reach. w22/m986 and w22/m987 expect it as a known failure until this lands.
- **Decision state:** answering only Render's vocabulary by default, with an additive `includeBexEvents=true`, is the proposal's recommendation under ADR008. It is not a user decision. Keeping bex's types in the default breaks Render's SDK and would be a divergence that needs the user's sign-off in `docs/ADR018/`.
- **Render parity task:** included (t006). The change is to REST, and GraphQL, MCP and the dashboard must keep reading the same rows.
- **Ship gate:** t002 and t003 change `lego/backend`, so `/land` runs the real-DB backend suite. That suite needs at least 6 GiB free on the shared colima VM's `/var/lib/docker`; 2.5 GiB were free on 2026-12-10.
