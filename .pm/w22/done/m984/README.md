# w22 · m984 — Render's Python SDK reads a bex service's events: REST lists only Render's event vocabulary unless `includeBexEvents=true`

**Worker:** worker22 **Goal:** an unmodified `render-sdk==1.14.0` pages any bex service's `list_events` to the end without raising, and bex's own event types stay one opt-in parameter away, as w22/m903 did for the audit log. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Settle the 35 bex event types the SDK's `ServiceEventType` lacks: which have a Render name, which are bex-only — **DONE** | 45m | — |
| [t002](done/t002.md) | REST list-events answers only Render's vocabulary by default; `includeBexEvents=true` adds bex's types and admits them in `type` — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Retire the "bex-named configuration events" rendertest entry; the default list is held to Render's enum — **DONE** | 1h | t002 |
| [t004](done/t004.md) | `render-sdk-compat.sh` pages `list_events` for a service holding bex-only events, on production in `bex-canary` — **DONE** | 1h | t002 |
| [t005](done/t005.md) | ADR018, the API contract note and the CLI checklist describe the default and the opt-in — **DONE** | 30m | t002 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t003, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, ~6h30m**.

## Definition of done

1. On production, an unmodified `render-sdk==1.14.0` (Python) calls `list_events` for every service in `bex-canary` and pages each to the end with no exception. The services include a free web service that slept and woke (`service_hibernated`, `service_woken`) and one whose environment variables changed (`env_vars_changed`). The run is recorded in the CLI checklist with its date and production pin.
2. With no `includeBexEvents`, every REST row's `type` is a value of Render's list-events vocabulary as t001 settled it. With `includeBexEvents=true` the rows are today's, and `type=<bex-only type>` filters by it instead of answering 400.
3. GraphQL `serviceEvents`, MCP `list_events` and the dashboard's Events feed return the same rows as before.
4. `lego/backend/internal/rendertest/allowlist.go` has no `list-events` entry excusing `event/type`, and `go test ./internal/events/... ./internal/api/...` in `lego/backend` passes.
5. ADR018 records the per-type table and that the default is this proposal's recommendation under ADR008, not a user decision.

## Findings

**t001 (2026-12-11).** Render's list-events vocabulary is render-sdk 1.14.0's `ServiceEventType` (`render/public_api/models/service_event_type.py`, 44 values), equal value for value to the pinned `eventTypeParam` enum (`lego/backend/internal/api/openapi/render-public-api-1.json`), which the list-events response's `type` reuses. None of the 35 is in it, so all 35 are bex-only for list-events and REST lists them only for `includeBexEvents=true`. A note names a nearer Render name or reason where one exists; the rest are configuration writes Render's vocabulary has no name for.

| bex type | Render's list-events name | Source and note |
| --- | --- | --- |
| `auto_deploy_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam`; the legacy fallback; new rows list as Render's `auto_deploy_enabled`/`auto_deploy_disabled` |
| `branch_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `build_filter_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `commands_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `custom_domain_added` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `custom_domain_removed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `custom_domain_verified` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `deploy_hook_regenerated` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `display_name_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `docker_context_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `dockerfile_path_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `edge_cache_disabled` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam`; Render's name in its webhook vocabulary (`docs/render-artifacts/fixtures/render-webhook-vocabulary-2026-12-10.json`, the SDK's 68-value `EventType`) and retrieve-event's `type` enum, not list-events' |
| `edge_cache_enabled` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam`; as `edge_cache_disabled` |
| `edge_cache_purged` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam`; as `edge_cache_disabled` |
| `env_group_linked` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `env_group_unlinked` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `env_vars_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `headers_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `idle_timeout_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `ip_allow_list_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `job_canceled` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam`; Render records a one-off job only as `job_run_ended` |
| `job_started` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam`; as `job_canceled` |
| `max_shutdown_delay_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `notify_on_fail_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `port_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `pre_deploy_command_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `publish_path_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `root_directory_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `routes_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `service_environment_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam`; bex's environment-variable rollout fact |
| `service_hibernated` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam`; Render's free-tier spin-down records no event (w8-routine/060) |
| `service_moved` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam`; a project or environment move; Render's enums name none (w6/m134) |
| `service_woken` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam`; as `service_hibernated` |
| `source_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |
| `subdomain_policy_changed` | none: bex-only | `ServiceEventType` (44) = `eventTypeParam` |

- **The `edge_cache_*` three:** Render's list-events does not answer them, by both pinned sources, though Render's webhooks and retrieve-event do. They stay hidden by default with the rest.
- **retrieve-event (`GET /v1/events/{eventId}`) is unchanged.** Only a flagged list, GraphQL or MCP hands out a bex-only event's id, so a Render client following Render's own lists never reaches one, and retrieve-event's `type` enum already holds the `edge_cache_*` names.
- **Datastore events are not affected:** `postgres_*` and `key_value_*` reach retrieve-event and GraphQL `databaseEvents` (`ListDatabase`), never the service list.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-10 (fourth run), item 1. Filed by `/pm them to w22` at `origin/main` `784d969b76`.
  - **Offline reproduction (`render-sdk==1.14.0`, Python 3.12):** `ServiceEventWithCursor.from_dict` raises `ValueError: 'env_vars_changed' is not a valid ServiceEventType`. It raises the same for `commands_changed` and `custom_domain_added`. `list_events` parses each row in turn, so one such row fails the whole page.
  - **The count:** bex has 76 event types (`lego/backend/internal/events/service.go:305-347` and the Render-named block above it). 35 are not in the SDK's 44-value `ServiceEventType`: `auto_deploy_changed`, `branch_changed`, `build_filter_changed`, `commands_changed`, `custom_domain_added`, `custom_domain_removed`, `custom_domain_verified`, `deploy_hook_regenerated`, `display_name_changed`, `docker_context_changed`, `dockerfile_path_changed`, `edge_cache_disabled`, `edge_cache_enabled`, `edge_cache_purged`, `env_group_linked`, `env_group_unlinked`, `env_vars_changed`, `headers_changed`, `idle_timeout_changed`, `ip_allow_list_changed`, `job_canceled`, `job_started`, `max_shutdown_delay_changed`, `notify_on_fail_changed`, `port_changed`, `pre_deploy_command_changed`, `publish_path_changed`, `root_directory_changed`, `routes_changed`, `service_environment_changed`, `service_hibernated`, `service_moved`, `service_woken`, `source_changed`, `subdomain_policy_changed`.
  - **Reach:** `service_hibernated` and `service_woken` are recorded whenever a free web service sleeps or wakes, and `env_vars_changed` whenever a service's variables change, so most services hold at least one.
  - **Today's REST:** `GET /v1/services/{id}/events` (`lego/backend/internal/events/rest.go:619`) has no filter for them. The rendertest allowlist keeps "bex-named types keep their enum violation" (`lego/backend/internal/rendertest/allowlist.go:101`; [ADR018 § API contract](../../../../docs/ADR018/api-contract.md)).
  - **Precedent:** [w22/m903](../m903/README.md) answered the same failure in the audit log with `includeBexEvents` (`lego/backend/internal/audit/rest.go:360-379`).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). The SDK is part of the contract ([ADR104 D9](../../../../docs/ADR104-sandbox-render-parity.md)), and the unmodified SDK is a client to verify, as the CLI is ([`DO_NOT_DO.md`](../../../DO_NOT_DO.md)).
- **Expected outcome:** a script that reads service events with Render's SDK runs against bex unchanged.
- **Why now:** w22/m903 just showed that the SDK's closed enums turn a bex extension into a client crash. This is the same failure on a read most services reach. w22/m986 and w22/m987 expect it as a known failure until this lands.
- **Decision state:** answering only Render's vocabulary by default, with an additive `includeBexEvents=true`, is the proposal's recommendation under ADR008. It is not a user decision. Keeping bex's types in the default breaks Render's SDK and would be a divergence that needs the user's sign-off in `docs/ADR018/`.
- **Render parity task:** included (t006). The change is to REST, and GraphQL, MCP and the dashboard must keep reading the same rows.
- **Ship gate:** t002 and t003 change `lego/backend`, so `/land` runs the real-DB backend suite. That suite needs at least 6 GiB free on the shared colima VM's `/var/lib/docker`; 2.5 GiB were free on 2026-12-10.

## Parked 2026-12-11 (`/loopx w22`)

- **Done:** t001, its table above, also written into the stash's ADR018 amendment.
- **t002–t005 are implemented in the stash `loopx/w22/m984`** (24 files; `git stash list` in the w22 loop's checkout):
  - **t002:** `Filter.RenderTypesOnly` narrows the type filter to Render's 44 before the store's push-down, so pages stay full and cursors exact. REST sets it unless `includeBexEvents=true`. `core.IncludeBexEvents` parses the flag for this list and the audit log, and any other value is a 400. The Render request gate lists the flag in `renderQueryExtensions`. With the flag, `admitBexEventTypes` lets `type` name a type the feed lists. GraphQL and MCP are unchanged.
  - **t003:** the `event/type` entry stays, scoped to responses to `includeBexEvents=true` by a new `Divergence.Query`, so no entry excuses it on an unflagged request. DoD 4 asked for the entry to go; a flagged response is the extension asked for, and every test that flags a read would otherwise fail conformance. Suites whose fake stores return bex rows flag their reads.
  - **t004:** `scenario.py` gets the step `list_events for every service, paged to the end`. It pages each workspace service at `limit=2` over 29 days and names the types the default left out, read raw with the flag. Against a stub API answering as bex does today, it fails with the SDK's `ValueError`.
  - **t005:** ADR018's events row and a per-type table, the API-contract row, bex-ahead-of-render and a `[ ]` CLI-checklist row awaiting the production walk.
  - **Also in the stash:** `scripts/events-verify.sh` and `scripts/ops/tenant-view-liveness.sh` (with its test) send the flag, and the liveness probe falls back when an older API refuses it.
- **Verified with the stash applied (2026-12-11):** with this checkout's own deps (Postgres data 65 MB, free space steady at 2.5 GiB), `BEX_TEST_REQUIRE_DEPS=1 go test -p 1` passes `./internal/api/`, `./internal/events/`, `./internal/audit/`, `./internal/rendertest/` and `./internal/core/`. `go test` passes `./internal/apps/`, `./internal/sandbox/`, `./internal/webhooks/` and `./internal/deploys/`. `make lint` reports 0 issues. Mutations are caught:
  - reverting the REST filter fails `TestPGEventsRESTListsRenderVocabularyUnlessAsked`, both through its assertions and through the conformance wrapper's `event/type` violations;
  - dropping the gate's admission fails `TestEventsRESTTypeAdmitsBexTypesOnlyWhenAsked`;
  - dropping the default or filtering after the query fails the unit and real-DB tests.
- **Parity (t006, checked, not yet recorded):** the pinned Render CLI never calls list-events, the dashboard reads GraphQL, and GraphQL and MCP list every row (the real-DB test reads them). The other scripts that read the list (`render-examples-live.sh`, `webhooks-verify.sh`) read Render's types only.
- **Gate:** t002 changes `lego/backend`, so its ship runs `/land`'s real-DB backend suite. `ship-gates.sh` starts it with `backend-test-deps.sh up --check-space`, which needs at least 6 GiB free on the shared colima Docker VM's `/var/lib/docker` (2.5 GiB on 2026-12-11). The user frees other worktrees' images or volumes, or grows the VM disk; no worker prunes another worktree's images.
- **Next:** `git stash pop` the named stash, rebase, land it, then t004's production walk of `scripts/render-sdk-compat.sh` in `bex-canary` (fill the CLI-checklist row's date and pin and grade it), record t006 and close t007–t009.

## Unblocked 2026-12-14 (`/loopx w22`)

- **Affected:** t002–t005 (and t006–t009 after them).
- **Source:** verified evidence. `colima ssh -- df -m /var/lib/docker` showed 28514 MiB free on 2026-12-14, above the 6144 MiB `scripts/backend-test-deps.sh up --check-space` requires for `/land`'s real-DB backend suite, so t002's `lego/backend` ship can run its gate.
- **Decisions kept:** the REST default (Render's 44 list-events types) with the additive `includeBexEvents=true` stays the proposal's recommendation under ADR008, not a user decision.
- **Remaining gates:** none for t002–t005. t004's production walk needs the commit in production's pin.
- **Next:** apply the stash `loopx/w22/m984`, resolve its conflicts with what main gained since 2026-12-11, land t002–t005, then t004's production walk in `bex-canary` and t006–t009. Acceptance: this README's definition of done.

## Landed 2026-12-14 (`/loopx w22`)

- **The stash applied over main's w2/m1008 and the list-filter census.** `FilterOf` now refuses what REST's gate refuses and the list authorizes before judging its arguments, so REST's `filterFromQuery` reads the flag and then goes through `FilterOf` inside `listWith`. The stash's hand-written 44-type list and `IsFeedType` gave way to main's `renderListEventTypes()` (the pinned enum, still 44 values) and `KnownEventType`. ADR018's events row keeps both milestones' text.
- **Two of main's new tests read bex rows unflagged:** `TestServiceEventListsClampALongWindow` now flags its REST read, and `TestListFiltersReturnTheSameRowsOnEverySurface` gives its service Render-typed rows only, because GraphQL and MCP take no flag.
- **Done:** t002, t003, t005, t006 (from the code and the real-DB test; t004 re-reads REST on production), t007 and t008 (three mutations, each caught). Evidence in each task's `## Done`.
- **Left:** t004's production walk once production's pin carries this milestone's commit, then t009.

## Parked 2026-12-14 (`/loopx w22`)

- **Gate:** pin must carry `0ffa203ab2`. `deploy.yml` deploys a pin only once it is 6 hours old.
- **Then:** t004 step 2 as the QA user in `bex-canary`: run `scripts/render-sdk-compat.sh` (Python) with a temporary key, check that `list_events for every service, paged to the end` passes and names the types the default left out, and fill the CLI checklist's `list_events` row with the date and pin. Step 3 re-grades the two hosting rows that name w22/m984 (`SDK_COMPAT_HOSTING=1`). Revoke the key, then t009.

## Unblocked 2026-12-14, pin (`/loopx w22`)

- **Affected:** t004, then t009.
- **Source:** verified evidence. Production's newest pin is `a856d3934a` (`chore(deploy): pin platform images to c6b53722a450`), and `git merge-base --is-ancestor 0ffa203ab2 c6b53722a450` holds. Its `deploy.yml` run (49228574307) finished its deploy job at 07:18Z, and production's `bex-system/bex-api` runs `bex-operator@sha256:490db5eb…`, the digest that pin wrote, with 2 of 2 replicas updated and ready.
- **Decisions kept:** the REST default (Render's 44 list-events types) with the additive `includeBexEvents=true` stays the proposal's recommendation under ADR008.
- **Remaining gates:** none.
- **Next:** t004 steps 2 and 3 as the QA user in `bex-canary` with a temporary key, then t009. Acceptance: this README's definition of done, item 1 first.

## Closed 2026-12-14 (`/loopx w22`)

Every item of the definition of done holds. Production pin `c6b53722a450` carries `0ffa203ab2`, and production's `bex-api` runs that pin's image.

1. **The SDK walk.** On production, `render-sdk==1.14.0`'s `list_events` paged all four of `bex-canary`'s services to the end with no exception (t004, 2026-12-14 07:57–08:02 UTC).
   - Among the events the default left out are `service_hibernated` and `service_woken`, from services that slept and woke, and `env_vars_changed`.
   - The run is in `docs/cli-compatibility-checklist.md` § Render SDK (sandboxes), and the `list_events` row carries its date and pin.
   - The hosting leg re-grades `services.list_events` and `events.retrieve_event` as `[x]`.
2. **REST's two answers.** Checked on production with the walk's key, for each of the four services over 29 days:
   - With no `includeBexEvents`, every REST row's type is one of Render's 44.
   - The default rows equal the `includeBexEvents=true` rows minus the bex-only ones.
   - `type=<bex-only type>` answers 400 without the flag. With the flag, it answers only rows of that type. This held for all five bex-only types present.
   - `TestPGEventsRESTListsRenderVocabularyUnlessAsked` pins it.
3. **GraphQL, MCP and the dashboard.** GraphQL `serviceEvents` and MCP `list_events` returned the same ids, in the same order, as the flagged REST list for each service, on production. The dashboard's Events feed reads GraphQL `ServiceEvents` (`dashboard/src/features/services/api/events.graphql`).
4. **The allowlist and the tests.**
   - `lego/backend/internal/rendertest/allowlist.go` has no entry that excuses `event/type` on an unflagged list-events response.
   - The one `event/type` entry is scoped by `Query: IncludeBexEvents` to the answer to `includeBexEvents=true`. That is t003's recorded reading of this item: a flagged answer is the extension the caller asked for.
   - The backend suite (`test-backend`, `go test ./...` in `lego/backend` against Postgres) passed in `deploy.yml` run 49228574307, on `c6b53722a450`.
5. **ADR018.** `docs/ADR018/services-lifecycle.md` records the per-type table (§ Render's list-events vocabulary on REST (w22/m984)). Its events row says the default is the milestone's recommendation under ADR008, not a user decision.
