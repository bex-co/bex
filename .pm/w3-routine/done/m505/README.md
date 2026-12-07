# w3-routine · m505 — A project's Application Logs and Request Logs show every resource in one view, as on Render

**Worker:** worker3 **Goal:** a project gets Render's Observability group: Application Logs and Request Logs views, each a saved search, that read every service, cron job, Postgres and Key Value of the project (or one environment) in one time-ordered stream, each line naming its resource. **Status:** done — t001–t007 and t009–t012 shipped in `405547eb5`, the 390 fix in `2e5281afb`; t008 verified on dev-3 and on production (pins `1c63b6fe0a34` and `98e053468f52`), closed 2026-11-20 (§ Closeout (t013, 2026-11-20))

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | ADR010 + ADR032: project views are saved searches; scope resolution, filter document and caps — **DONE** | 45m | — |
| [t002](done/t002.md) | Saved-search store with three default views per project — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | GraphQL `savedSearches(projectId, type)` and `savedSearch(id)` with the project's view permission — **DONE** | 1h | t002 |
| [t004](done/t004.md) | GraphQL `logs` takes a project scope and a filter document — **DONE** | 2h | t003 |
| [t005](done/t005.md) | Live tail for a project scope — **DONE** | 1h | t004 |
| [t006](done/t006.md) | Dashboard: the project Observability group and its log view pages — **DONE** | 2h30m | t004 |
| [t007](done/t007.md) | Request Logs Pro gate and the partial, unavailable and empty states — **DONE** | 45m | t006 |
| [t008](done/t008.md) | Verify on dev-3 and on production — **DONE** | 45m | t005, t007 |
| [t009](done/t009.md) | ADR018 Projects row, ADR010 and the dashboard guide — **DONE** | 30m | t008 |
| [t010](done/t010.md) | Render parity — **DONE** | 20m | t009 |
| [t011](done/t011.md) | Simplify — **DONE** | 15m | t010 |
| [t012](done/t012.md) | Test coverage — **DONE** | 30m | t010 |
| [t013](done/t013.md) | Closeout — **DONE** | 10m | t011, t012 |

## Definition of done

- Every project has Render's three default saved searches (Application Logs, Request Logs, Service Metrics), readable through GraphQL `savedSearches`/`savedSearch`.
- On dev-3 and on production, `/project/<prj>/observability/logs/application?savedSearchId=<svs>` shows the project's web services', cron jobs', Postgres' and Key Value's lines interleaved in time, each with its resource name and instance, with an environment filter narrowing it, live tail included.
- Request Logs shows the project's web services' request lines; a Hobby workspace gets the Pro refusal.
- A resource the caller cannot read contributes no line, label or name.
- Pending and ready states match at 1440 and 390.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` for w3-routine 2026-11-18/19 (topic: one aspect of Render parity, project and environment observability and the log explorer), filed by `/pmx them all to w3-routine` 2026-11-19 after a read-only capture of Render's live project Observability views in the user's Render workspace (`docs/render-artifacts/project-observability.md`).
- **Goal linkage:** ADR008 § Render parity first. [render.com/docs/projects](https://render.com/docs/projects) § Observability: "You can view logs, metrics, and task runs for all services in a project or environment"; the default views are Application Logs and Request Logs ("Available if you have a Pro workspace or higher"). bex has per-service logs only: the project sidebar has Overview and Settings, and GraphQL `logs` takes one resource.
- **Recommendation, not a user decision:** the capture shows Render's own model, so the tasks follow it: every view is a saved search (`svs-`), defaults included. Leaving out the Region picker (bex hosts one region) is recorded in ADR018 as an omission, not a behavior difference.
- **Expected outcome:** a project's whole stack can be read in one stream, as on Render, instead of one service page at a time.
- **Why now:** Render ships this in every workspace and bex's ledger did not record the gap. The saved-search store is the base w3-routine/m507 (view management) and w3-routine/m508 (Service Metrics) build on. Sequenced beside w5/m503 (slow `/v1/logs` reads): t004 reuses the time-boxed paging so a project query cannot outlast it.
- **Render parity included:** new GraphQL reads and dashboard pages; REST and MCP are unchanged because Render has no public operation for them.

## Verification record

### dev-3 (2026-11-19, backend)

A fresh dev-3 identity's workspace `tea-dbvbid1jg4r3h8hu6e7g` (Hobby) with project `prj-dbvbjbpjg4r4tmnnp3k0` ("observed"): environments production (`evm-dbvbjbpjg4r4tmnnp3kg`) and staging (`evm-dbvbjbpjg4r4tmnnp3l0`), a busybox web service `storefront` (production, a line every 7 s), a cron job `nightly-report` (staging, every minute), a Postgres `orders-db` (production) and a Key Value `session-cache` (staging).

- `savedSearches(projectId)` answered Render's three defaults with `{"filters": [], "version": 1}`; `savedSearch(id: "svs-nope")` answered `NOT_FOUND`.
- `logs(project, type: "app")` answered 50 lines, `storefront` and `nightly-report` interleaved in time, each with its `resource`, and `resources` listed all four with names, types and environments. An `ENVIRONMENT IS staging` document narrowed `resources` to `nightly-report` and `session-cache`.
- The tail (`/v1/logs/subscribe?project=…&type=app`, SSE, 25 s) streamed `storefront` (35), `nightly-report` (9) and `orders-db` (2 CNPG checkpoint lines) with their `resource` labels; with the staging document only `nightly-report`. dev-3's log shipper ships only `type=app` App streams to Loki, so the history read had no datastore lines to return there (a direct `logs(resource: "dpg-…")` read returned none either); the tail reads the datastore's pods and showed them.
- `logs(project, type: "request")` and the request tail answered `PLAN_FEATURE_REQUIRED` on Hobby.
- The strict REST gate first refused `project` on `subscribe-logs` ("unsupported query parameter"); `project` and `filterDocument` are now declared Bex extensions there, and `resource` is optional on that operation only.

- The migration shipped as `0308_saved_searches` (renumbered while shipping, above the 0305–0307 that landed on main meanwhile). dev-3's control-plane database had run it as 0305, so its saved-search objects were dropped and its version set back to 304; `dev-env.sh 3 up` then migrated it to 308 cleanly. The dev-3 fixture project was deleted (every by-id `GET` answers 404).

### dev-3 (2026-11-19, dashboard)

Signed in as that identity on a local dashboard against dev-3:

- `/project/prj-dbvbjbpjg4r4tmnnp3k0/observability/logs/application` replaced its URL with `?savedSearchId=svs-vv6c11roi266vom0do1v` (the project's Application Logs view); the title read "observed / Application Logs" and the header "Observability view" + "Application Logs". The sidebar showed Overview, the Observability group (Application Logs active, Request Logs) and Manage → Settings, with the back link to the project.
- `storefront` and `nightly-report` lines interleaved, each with its own dot color and a `[name]` link to its service page; live lines arrived with their label within 16 s. `r=4h` read as "Last 4 hours", and picking Last 24 hours wrote `r=24h`.
- Request Logs (Hobby) showed "HTTP request logs require the Pro plan" with the billing link, and no tail ran. A Request Logs URL carrying an Application Logs id read "View not found" with a link to the project's Request Logs view.
- The service page's Logs tab still has no resource label.
- Pending (the saved-search read slowed) and ready, side by side at 1440 and 390: header, toolbar, search box, range, Live switch, note line and the panel's bottom edge match; the ready page differs only by the data-dependent "Only part of this time range is loaded" notice, as on the service Logs tab.
- No Postgres or Key Value line showed in the page there: dev-3's history has none (above), so their rendering is covered by `log-line-list-resources.test.tsx`; the production walk covers them.

## Render parity (t010)

Compared 2026-11-19 against the capture ([project-observability.md](../../../../docs/render-artifacts/project-observability.md)), [render.com/docs/projects](https://render.com/docs/projects) § Observability and [render.com/docs/logging](https://render.com/docs/logging). Render has no public REST or MCP operation for saved searches or project logs (the pinned `render-public-api-1.json`), so bex's REST and MCP stay as they are: `GET /v1/logs` and `list_logs` keep taking explicit `resource` values, and `GET /v1/logs?project=` is refused by the strict gate.

| Surface | Render | bex | Verdict |
| --- | --- | --- | --- |
| `savedSearches(projectId, type)` | private GraphQL, fields `id name type filters` | same name, arguments and fields; `SavedSearchType` without `WORKFLOW_RUNS` | matched (Workflows is an ADR018 non-goal) |
| `savedSearch(id)` | same fields | same fields; unknown id `NOT_FOUND` | matched; another workspace's view answers the project read's refusal (`FORBIDDEN`, or `NOT_FOUND` under a named workspace), as `project(id)` does, which Render does not show: unverified |
| Default views | Application Logs, Request Logs, Service Metrics, `{"filters": [], "version": 1}` | the same three, every project, created with it and backfilled | matched |
| Filter document | `{filters, version: 1}`, operators `IS`/`IS_NOT` | same shape; fields named from the editor's labels | shape matched; Render's field enum spellings unverified (ADR018 note); `IS_NOT` on line fields refused, filed as w3-routine/076 |
| Project log query | `logs(query: {project, filterDocument, …})`, server-resolved, 50 a page, `hasMore` + cursors | `logs(project, filterDocument, type, …)`, server-resolved, 50 a page, same envelope | matched in semantics; bex's GraphQL schema is its own, not Render's private one |
| Line labels | `SERVICE`, `DEPLOY`, `INSTANCE`, `LEVEL`, `LOG_TYPE` | `resource`, `instance`, `level`, `type` per line, plus the page's `resources` with names | matched for what the page shows; Render's `DEPLOY` label on app lines is not shown in its view and has no bex counterpart: recorded, not filed |
| Scope | the project's services, cron jobs, Postgres, Key Value; environment via the `Environment` filter | the same; Request Logs reads web services | matched |
| Request Logs plan | Pro and higher (docs) | `PLAN_FEATURE_REQUIRED` on Hobby on GraphQL and the tail; the page shows the upgrade path | matched |
| Live tail | Live tail preset in the view | `/v1/logs/subscribe?project=` (SSE), re-resolved every 30 s | matched in behavior; SSE transport is bex's documented choice (ADR010) |
| Region picker | the workspace's regions | omitted | omission recorded in ADR018 |
| Routes | `/project/{prj}/observability/logs/application\|request?savedSearchId=…&r=1h` | the same | matched |
| Sidebar | Overview, OBSERVABILITY (views, + New View), MANAGE Settings | the same, without + New View | New View, Edit view, Duplicate, Delete are w3-routine/m507 |
| Toolbar and lines | search, time range, Maximize, Options, Region; date separators, level gutter | search, time range, live tail; colored dot + `[resource]`, instance, message; request method and status chips | Maximize, Options, date separators and the level gutter are w3-routine/m509 (every explorer) |
| Resource cap | none seen | 20 resources per query, refused by name above it | bex bound, recorded in ADR018 |

## Test coverage (t012)

| Definition of done | Tests |
| --- | --- |
| Three default saved searches, readable through GraphQL | `store/saved_searches_pg_test.go` (created with the project, Render's names, types and empty document, ids equal `id.Derive`, unique names, no `WORKFLOW_RUNS`, deleted with the project; the migration backfills existing projects and the trigger covers new ones), `projects/savedsearches_test.go` (view permission, `NOT_FOUND`, the GraphQL shape, `WORKFLOW_RUNS` refused by the schema) |
| Every resource interleaved with its name and instance, environment filter, live tail | `logs/project_test.go` (`TestProjectApplicationLogsInterleaveEveryResource`, `TestProjectViewFiltersNarrowTheScope`, `TestProjectTailFollowsTheScopeAsItChanges`, `TestProjectTailOutlivesAResourceThatIsGone`, `TestPageReadsItsResourcesConcurrently`), `savedsearch/document_test.go` (scope and validation), `api/render_openapi_logs_limit_test.go` (the gate admits the project tail); dashboard `use-project-log-scope.test.ts`, `project-log-viewer.test.tsx`, `log-line-list-resources.test.tsx`, `project-log-view-page.test.tsx`, `project-log-search.test.ts`, `project-log-views.test.ts`, `project-sidebar.test.tsx` |
| Request Logs reads web services; Hobby is refused | `TestProjectRequestLogsFollowThePlan`; dashboard `project-log-viewer.test.tsx` (the plan refusal, no tail) |
| An unreadable resource contributes no line, label or name | `TestProjectViewNamesNothingTheCallerCannotRead`, `TestProjectViewDropsAResourceThatIsGone`, `TestProjectReadRefusals`, `TestProjectTailRefusesBeforeStreaming` |
| Pending and ready match at 1440 and 390 | `route-skeleton-manifest.test.ts` (both routes registered with their skeleton), the side-by-side check above |

Each test fails without the change (the feature is new); `TestPageReadsItsResourcesConcurrently` was run against a one-at-a-time read and failed.

## Simplify (t011)

`/simplify` ran three reviews (reuse, quality, efficiency) over the diff. Applied: a project read authorizes its resources eight at a time, and a tail's re-resolution skips the resources it already follows (each follower re-checks its own access); a follower that ends has its context released; the tail ends quietly when its own context does; the resource-only and project tails share one live-producer check (`checkLiveSubscribable`) and one serialized writer (`serializedWriters`); per-resource reads use `errgroup` with a limit; the store reuses `appDisplayLabel` and scans through one helper; the scope rule uses the `v1alpha1` service type constants; the dashboard reuses `blueprintResourceHref` for a resource's page, `STRUCTURED_LABEL_KEYS` and `COMMIT_DELAY_MS`, returns the page's `resources` as read, and keys a view's scope on the view alone. Not taken: a shared state ladder for the service and project explorers and one route options factory for the two view routes (a larger refactor of `log-viewer.tsx` than this milestone's scope), one subscription slot per resource for a project tail (it would refuse any project above the five-per-caller default; ADR010 records the one-slot bound), and label-filtered datastore listing (the workspace-wide listing is the projects feature's existing read).

## Gate (2026-11-19)

**Clears by itself; no decision needed.** t008's production half needs a production deploy carrying `405547eb5`. `deploy.yml` deploys a push only when the production pin is at least 6 hours old, and the newest pin (`19faf35f3 chore(deploy): pin platform images to 4b2cebd0bd03`) landed at 09:13Z, so the next deploy runs after about 15:13Z. Check: the newest `chore(deploy): pin platform images to <sha>` on `main` passes `git merge-base --is-ancestor 405547eb5 <sha>`, and production's `bex-api` runs that digest.

**Next (t008 step 2, then t013):** sign in as the QA user (`bash scripts/qa-login.sh`), and in `bex-canary` use or create a project with a web service, a cron job and a Postgres (one in a second environment). Check `savedSearches(projectId)` returns the three defaults; walk `/project/<prj>/observability/logs/application?savedSearchId=<svs>` and `/request` at 1440 and 390, pending and ready, with and without an `ENVIRONMENT` document (GraphQL `logs(project, filterDocument)`), and the live tail; confirm Postgres lines appear (production Loki ships them, dev-3's did not). Record the evidence here, delete any fixture with by-id `GET` 404 evidence, log out, and close the milestone.

## Unblock (2026-11-19)

- **Affected:** t008's production walk, then t013.
- **Source:** verified evidence. The newest production pin on `origin/main`, `d38508f70` (`chore(deploy): pin platform images to 1c63b6fe0a34`, 19:49Z), carries `405547eb5`: `git merge-base --is-ancestor 405547eb5 1c63b6fe0a34` succeeds (the earlier pin `c81d2d447bd8`, `aefb144dc` at 18:04Z, already did). Production's `bex-api` runs `bex-operator@sha256:092e0a87…` and the `dashboard` Deployment `bex-dashboard@sha256:7b48d556…`, the digests that pin names. w3-routine/m507's `bb151b367` is not on that pin, so its view-management controls are not part of this walk.
- **Remaining gates:** none. t008's remaining steps are those in § Gate (2026-11-19) above.

## Production walk (t008, 2026-11-19)

Pin `1c63b6fe0a34`, as the QA user in `bex-canary` (Scale). The fixture project `qa-20261119-m505` (`prj-dbvlh339f6kc73d4ac90`) had environments production (`evm-dbvlh339f6kc73d4ac9g`) and staging (`evm-dbvlh339f6kc73d4aca0`). In it, created over REST: a busybox web service `qa-20261119-m505-web` (production, `srv-dbvlh6p0rfcc73dnr63g`, a line every 7 s and `httpd` on `$PORT`), a cron job `qa-20261119-m505-cron` (staging, `srv-dbvlh6p0rfcc73dnr65g`, every minute) and a Postgres 17 `qa-20261119-m505-pg` (production, `dpg-dbvlh510rfcc73dnr61g`, `basic-256mb`).

| check | production | result |
| --- | --- | --- |
| `savedSearches(projectId)` | Application Logs, Request Logs and Service Metrics, each `{"filters": [], "version": 1}`; `type: REQUEST_LOGS` narrows to one; `savedSearch(id)` answers the same fields; `svs-nope` answers `NOT_FOUND` | holds |
| `logs(project, type: "app")`, last hour | 30 lines, web 21, Postgres 7 (CNPG start-up, `database system is ready to accept connections`) and cron 2, interleaved in time, each with its `resource` and `instance`; `resources` named all three with type and environment | holds; Postgres lines appear (dev-3 had none) |
| `ENVIRONMENT IS staging` document | the cron job's 3 lines only; `resources` the cron job alone | holds |
| `ENVIRONMENT IS production` document | web 23 and Postgres 8; `resources` the web service and Postgres | holds |
| `logs(project, type: "request")` | 10 lines, all the web service's: `GET`, `200` on `/` and `404` on `/missing-m505`, with host and path; `resources` the web service alone. With the staging document, no lines and no resources | holds |
| Live tail (`/v1/logs/subscribe?project=…&type=app`, SSE, 70 s) | web 10, Postgres 1 (a checkpoint line) and cron 1, each labeled; with the staging document, the cron line only | holds |
| Application Logs page at 1440 and 390 | the URL took `?savedSearchId=svs-…`; the title read "qa-20261119-m505 / Application Logs"; the sidebar showed Overview, Observability (Application Logs, Request Logs) and Manage → Settings. Web, cron and Postgres lines interleaved, each with its own dot color, a `[name]` link (`/services/srv-…`, `/databases/dpg-…`) and its short instance; Live appended new lines | holds |
| Request Logs page at 1440 and 390, Live on | `GET` with status chips (`200`, `404` tinted), host and path; six requests sent after the page loaded appeared within 20 s | holds |
| Pending and ready at 1440 (the saved-search read slowed 5 s, client-side navigation) | header, toolbar, note line, and the panel's top (232) and bottom (843) the same for both views | holds |
| Pending and ready at 390 | the toolbar was 76 px tall pending and 88 px ready. The pending Live row was 20 px; the ready Live control is a 44 px touch target below lg since `d95ae8c94`, which landed after the dev-3 check. The note line and the panel moved 12 px down (232 → 244, 280 → 292) as the view loaded | **failed** |

The Hobby refusal was not walked on production: the QA user's Hobby workspace has no project, and the walk does not create resources outside `bex-canary`. It stands on dev-3 (above) and `TestProjectRequestLogsFollowThePlan`. The environment filter has no dashboard control before w3-routine/m507's Edit view (not on this pin), so it was walked through GraphQL and the tail, as § Gate planned.

**Cleanup.** The web service, the cron job and the Postgres were deleted (`DELETE` 204 each), then the project (`deleteProject`). By-id `GET` answered 404 for all three, the project and both environments, and `savedSearch` for the project's Application Logs view answered `NOT_FOUND`. The canary namespace kept no App, Deployment or CNPG cluster of them. The QA session was logged out (its cookie then answered 401), and the session jar and the fetched kubeconfig were deleted.

**The fix (`2e5281afb`).** The pending frame's Live row uses the control's own `LIVE_TOGGLE_CLASS`. Every state without lines (an empty view, the Pro refusal, a missing log store, a failed or timed-out read, a quiet range) is now drawn in the log panel's screen-filling box instead of a short card, as the service Logs tab has done since `d95ae8c94`, so an empty project's view keeps the loading shape too. On dev-3 (a fresh Hobby identity with an empty project, the local dashboard on the tree), pending and ready measured the same at 390 and 1440 for both views: the toolbar (184–272 at 390, 148–184 at 1440), the note line, and the panel (336–788 at 390, 232–844 at 1440). `project-log-viewer.test.tsx` covers both: "reserves the ready Live control's height in the pending frame at every width", and "draws … in the loading panel's own box" for each of the six states. Each fails with its fix reverted. The dev-3 project was deleted (`GET` 404).

## Gate (2026-11-19, after the production walk)

**Clears by itself; no decision needed.** The 390 check repeats once production runs `2e5281afb`. Check: the newest `chore(deploy): pin platform images to <sha>` on `main` passes `git merge-base --is-ancestor 2e5281afb <sha>`. Then, as the QA user in `bex-canary`, create a project with a web service that logs (as above; the cron job and the Postgres are not needed for this check). Compare pending (slow the `SavedSearches` read) and ready for Application Logs and Request Logs at 390 and 1440: the toolbar, the note line, and the panel's top and bottom must match. If w3-routine/m507 is on that pin by then, its header actions show in both states. Delete the fixture by id, log out, record it here, and run t013. Every other definition-of-done item already holds on production (above).

## Unblock (2026-11-20)

- **Affected:** t008 step 3 (the pending and ready re-check at 390 and 1440 on production), then t013.
- **Source:** verified evidence. The newest production pin on `origin/main`, `c8c774658` (`chore(deploy): pin platform images to 98e053468f52`, 2026-11-19 21:57Z), carries `2e5281afb`: `git merge-base --is-ancestor 2e5281afb 98e053468f52` succeeds. Production's `bex-api` runs `bex-operator@sha256:1ec4a7c2…` and the `dashboard` Deployment `bex-dashboard@sha256:ab9dafdb…`, the digests that pin names. w3-routine/m507's `bb151b367` is on that pin too, so its header actions are part of this comparison.
- **Remaining gates:** none. t008's remaining step is § Gate (2026-11-19, after the production walk) above.

## Production re-check of pending and ready (t008 step 3, 2026-11-20)

Pin `98e053468f52`, as the QA user in `bex-canary`. The fixture project `qa-20261120-m505` (`prj-dbvotmp50n7c739b9vf0`, environment production `evm-dbvotmp50n7c739b9vfg`) held a busybox web service `qa-20261120-m505-web` (`srv-dbvotok3j89c738ag2lg`, a line every 7 s and `httpd` on `$PORT`), created over REST; seven `curl` requests gave Request Logs its lines. Each check opened the project's Overview, delayed the `SavedSearches` GraphQL read by 7 s, and clicked the sidebar's view link (at 390 through Toggle Sidebar), so the route's pending frame (`data-route-skeleton="project-log-view"`) showed; pending was read 2.5 s after the click and ready once the lines had drawn. Rows are top–bottom in CSS px.

| view, width | header | toolbar (search · range · Live) | note line | panel | result |
| --- | --- | --- | --- | --- | --- |
| Application Logs, 1440 | 72–124 both | 148–184 (148–184 · 150–182 · 150–182) both | 200–216 both | 232–868 both | holds |
| Application Logs, 390 | 64–160 both | 184–272 (184–220 · 234–266 · 228–272) both | 288–320 both | 336–812 both | holds |
| Request Logs, 1440 | 72–124 both | 148–184, as above, both | 200–216 both | 232–868 both | holds |
| Request Logs, 390 | 64–160 both | 184–272, as above, both | 288–320 both | 336–812 both | holds |

- w3-routine/m507 is on this pin. Its Edit view, Duplicate and Delete buttons sat at the same boxes in both states, disabled while pending (at 1440 `92–124`, at 390 on their own row `128–160`).
- The panel region ended on the same line in both states. Pending, the skeleton drew its footer bar there. Ready, "Live — streaming new lines" sat at `852–868` under the lines' box (`232–844`) at 1440, and at `796–812` under `336–788` at 390.
- Only the view's name differed: the pending bar is `h-6` with a fixed width, and the ready title is the name's text line (24 px against 28 px inside the same header row, which did not move).
- The ready pages drew `[qa-20261120-m505-web]` lines: the ticks and `httpd`'s request lines in Application Logs, and `GET`/`HEAD` with `404` chips, host and path in Request Logs.

**Cleanup.** The service was deleted (`DELETE` 204), then the project (`deleteProject`). By-id `GET` answered 404 for the service, the project and the environment, and `savedSearch` for the project's Application Logs view answered `NOT_FOUND`; the app cluster kept no App or Deployment of it. The QA session was logged out (the page's cookie then answered 401), and the session jar, the screenshots and the fetched kubeconfig were deleted.

## Closeout (t013, 2026-11-20)

- **Three default saved searches** through GraphQL: dev-3 and production (§ Production walk), on both pins.
- **Every resource in one view, with an environment filter and the live tail:**
  - Web service, cron job and Postgres lines interleaved with their names and instances on production (§ Production walk). The environment documents and the tail held there too.
  - Key Value: dev-3's `resources` named `session-cache`, and the staging document kept it. Neither walk saw a Key Value line in its window. Its line rendering is covered by `log-line-list-resources.test.tsx`.
- **Request Logs** read the web service's request lines on production on both pins. The Hobby refusal stands on dev-3 and `TestProjectRequestLogsFollowThePlan`.
- **An unreadable resource contributes nothing:** the tests in § Test coverage.
- **Pending and ready match at 1440 and 390** on production pin `98e053468f52` for both views (above).
