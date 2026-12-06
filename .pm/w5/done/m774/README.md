# w5 · m774 — MCP `suspend_service` and `resume_service` answer Render's #291 contract, and the pin captures feature-gated tools

**Worker:** worker5 **Goal:** bex's MCP `suspend_service` and `resume_service` take Render's arguments and return Render's `{serviceId, name, type, status, suspenders?, message}` with its four statuses, refusals, descriptions and behavior hints, and the Render MCP pin records upstream's feature-gated tools so the drift job checks them. **Status:** done (2026-12-05: t001–t004, t007 and t008 shipped in `2203eb4b47`; the four statuses, the refusals and `run_cron_job`'s text held on production pin `34931b9411e2`; follow-ups w5/204, w5/205)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Capture upstream's feature-gated tools and re-pin the Render MCP contract at the newest upstream main — **DONE** | 1h | — |
| [t002](done/t002.md) | `suspend_service` and `resume_service` return Render's result with its four statuses — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Render's refusals: datastore ids, a blank `serviceId`, and a resume the suspenders would not let through — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Pin the result shape in `render-mcp-results.json`; the suspended-cron-job refusal names `resume_service` — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Live MCP client run against production `/mcp` — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 5h**.

## Definition of done

1. `render-mcp-tools.json` is pinned at upstream main past `e293e857`, lists `suspend_service` and `resume_service` with their gating feature, and `scripts/render-mcp-drift.sh` is green.
2. On production `/mcp`, the two tools return Render's result with `suspended`, `already_suspended` (with `suspenders`), `resume_started` and `not_suspended`, and refuse datastore ids, a blank id and a resume that `user` does not hold.
3. `render-mcp-results.json` pins both results and the conformance suite checks them.
4. `run_cron_job` on a suspended cron job names `resume_service`.
5. `cd lego/backend && go test ./...` and `make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-04, item 2), verified the same day against `render-oss/render-mcp-server@e293e857` (#291, 2026-12-03) (`pkg/service/repo.go`, `pkg/service/tools.go`, `cmd/features.go`) and `42dcd75` (#245). bex: `lego/backend/internal/apps/mcp.go:944-955` returns the whole service and calls the tools bex extensions; `scripts/render-mcp-capture.py:86` sets no `FEATURES_ENABLED`, so the pin cannot see gated tools and `mcp_parity.go`, which derives each tool's class from the pin, never flags them.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and bex's AI-native MCP surface ([ADR008](../../../../docs/ADR008-vision.md)).
- **Expected outcome:** an agent written against Render's MCP server suspends and resumes bex services and reads the same statuses and refusals; drift in gated tools turns the drift job red.
- **Why now:** Render merged the tools on 2026-12-03 behind a flag; once it turns them on, agents call bex's same-named tools and get a different shape. The re-pin also absorbs the ungated `list_blueprints` (#245), which turns the `render-mcp` drift job red at its next run.
- **Recommendations recorded (not user decisions):** `confirm` stays an optional bex argument, so the tools are Superset rather than 1:1; Render's messages are used with bex's product names. Both rest on ADR008 Render parity first.
- **Render parity:** included (t006): MCP surface, checked against REST and GraphQL.

## Results (2026-12-04)

- **t001:** `scripts/render-mcp-capture.py` reads `knownFeatures` from upstream's `cmd/features.go`, starts the server once per feature (declining `durability-2.1`, Workflows) and records a tool only a feature registers with that `feature`; a feature that changes or drops an ungated tool stops the capture. `render-mcp-drift.sh` compares `feature` too. The pin is `main@aad66ef1` (54 tools; `suspend_service`/`resume_service` gated by `service-suspend`); `render-mcp-drift.sh` is green against it. The newest upstream main had also moved past `42dcd75`: `list_blueprints` (#245) now takes `limit`/`cursor` and answers upstream's array and cursor, leaving out `created` Blueprints, and `update_environment_variables` takes #293's `deploy` (false saves only, with upstream's sentence). REST `GET /v1/blueprints` still lists `created` Blueprints: filed as [w5/202](../../202.md). Inventory 18 / 13 / 1 / 263.
- **t002–t004:** `apps/mcp_suspension.go` answers Render's `SuspensionResult` with the four statuses, writes nothing on the two no-ops, refuses a blank id and a `dpg-`/`red-` id, and refuses a resume no user holds, or one a user holds beside a billing or unknown hold, with what lifts each. A suspend while an m773 resume deploy rolls suspends (ending it). `render-mcp-results.json` pins `SuspensionResult`; `TestMCPResultConformance` covers all 32 shared tools. MCP `run_cron_job` on a suspended cron job answers #291's text naming `resume_service`; REST and GraphQL keep `CRON_SUSPENDED`'s shared text.
- **Left:** t005, the production MCP run, once production's pin carries this milestone's commit; then t006 flips ADR018's Suspend / Resume row from ◐.

## Production check (2026-12-05, t005, pin `34931b9411e2`)

Pin `34931b9411e2` (`d5946b6034`, carries `2203eb4b47`): `bex-api` ran `bex-operator@sha256:3e23c632f84b…`. Walked 05:38–05:43 UTC as the QA user (`scripts/qa-login.sh`) with a run-minted key (`scripts/qa-mcp.py`) on `https://api.bex.co/mcp` (`serverInfo` `bex 0.1.0`, protocol `2025-06-18`) in `bex-canary`, on two services created for it over REST (both disposable): `qa-20261205-m774-web` (`srv-dc9q6i88a4ks738eme7g`, Free web service, image `traefik/whoami:v1.10.3`) and `qa-20261205-m774-cron` (`srv-dc9q80dmr0hc7393icqg`, Starter cron job, image `busybox:1.37`). `tools/list` serves both tools with upstream's arguments (plus bex's optional `confirm` on `suspend_service`), required set and hints, and the descriptions as this milestone shipped them.

| Step | MCP | REST and GraphQL with the same key | Verdict |
| --- | --- | --- | --- |
| Suspend a running service | `suspend_service` on the web service: `suspended`, `type: web_service`, no `suspenders`, Render's sentence; on the cron job: `suspended`, `type: cron_job` | `GET /v1/services/{id}` and GraphQL `service` read `suspended` with `suspenders: ["user"]`; the feed logged `suspender_added` and `service_suspended` once | holds |
| Suspend again | `already_suspended`, `suspenders: ["user"]`, "The service was already suspended, so nothing was changed. Suspended by user: a user suspended it. Call resume_service to bring it back." | REST suspend answered 202 and GraphQL `suspendService` the suspended service; none of the three repeats added an event | holds |
| Resume | `resume_started` with Render's sentence (bex's product name). The web service read `not_suspended` at once with no deploy (Free); the cron job opened a `service_resumed` deploy and read `not_suspended` once it was live, 12 s later | REST read `suspenders: []`; the feed logged `suspender_removed` and `service_resumed` once | holds |
| Resume again | `not_suspended`, "The service is not suspended, so there was nothing to resume and nothing was changed. If it is not working, check list_deploys and list_logs." (also with an explicit `workspaceId`) | REST resume answered 202 and GraphQL `resumeService` the running service; no event was added | holds |
| A datastore id | Both tools refuse `dpg-d0000000000000000000` and `red-d0000000000000000000` before any lookup, `isError: true`, naming a Postgres database or a Key Value instance and the datastore tools | REST `POST /v1/services/dpg-…/suspend` and `…/resume` answer 404 `not found`, GraphQL `NOT_FOUND` | holds |
| A blank id | Both tools refuse `""` and `"   "` with "serviceId is empty. Pass the ID of the service; list_services returns it" | REST has no route for it (404). GraphQL `suspendService(id: "")` and `resumeService(id: "")` answer `INTERNAL` (`resource name may not be empty` in the log), as GraphQL `service` and MCP `get_service` do: w34-routine/021 | MCP holds; GraphQL owned by w34-routine/021 |
| `run_cron_job` on the suspended cron job | `CRON_SUSPENDED: cron job srv-dc9q80dmr0hc7393icqg is suspended and cannot run. Resume it first: with resume_service if this server offers that tool, otherwise in the bex Dashboard` | REST `POST /v1/cron-jobs/{id}/runs` answers 409 `cron job "srv-…" is suspended`, GraphQL `runCronJob` the same under `CRON_SUSPENDED` | holds |

Not reached on production: a resume `user` does not hold. No service in a bex fixture workspace carries a platform hold, and making one takes a 24-hour crash loop (`crashloop.DefaultWindow`) or a spent monthly allowance. `TestMCPSuspensionRefusesWhatRendersRefuses` and `TestResumeBlockedNamesTheHoldBesideTheUser` cover it at the deployed commit and pass on `main`.

**Cleanup:** both services were deleted (`DELETE` 204, by-id `GET` 404), the run's key was revoked, the QA session logged out, and the jar, state file and kubeconfig were deleted.

## Render parity (2026-12-05, t006)

Compared with `render-oss/render-mcp-server@aad66ef1` (`pkg/service/repo.go`, `pkg/service/tools.go`, read again for this check):

- **MCP:** the result shape, the four statuses, `suspenders` only on `already_suspended`, and the `suspended`, `already_suspended` and `not_suspended` sentences are Render's word for word. `resume_started` swaps in bex's name and says "A web service on the free plan", which is bex's behavior (only a Free web service resumes without a deploy, w5/m773). The blank-id sentence is Render's; the datastore refusal names bex's `suspend_postgres`, `resume_postgres`, `suspend_keyvalue` and `resume_keyvalue` where Render's server has none (recorded in ADR018). The refusals lead with bex's error class (`bad request: `, `conflict: `) where Render's are the sentence alone: filed as w5/204. `suspend_service`'s description still says a suspend cancels a deploy in progress, not a cron job run; w5/m775 adds that once it is on the pin.
- **REST and GraphQL:** both keep their own answers to the same calls, as Render's API does not share MCP's statuses. REST's 202 for a repeated suspend and for a resume of a running service, where #291 reads Render's API as answering 200 and 400, is w5/m776. GraphQL's `INTERNAL` for an empty id is w34-routine/021. The no-op answers check `can_view` only, where REST and GraphQL check `can_operate` first: w31/485.
- **Upstream since the pin:** #295 added `list_environment_variables` and #297 `list_services`' `type` and `mode` eleven minutes after `aad66ef1`, so `scripts/render-mcp-drift.sh` reports them against main `b9c331b45b`: filed as w5/205. Neither touches `suspend_service` or `resume_service`, whose pin entries are unchanged.

[ADR018's Suspend / Resume row](../../../../docs/ADR018/services-lifecycle.md) records the production check in place of "◐ until the production check (w5/m774 t005)". Its marks stay ◐ for w5/m775 t004.

## Decisions

- **2026-12-05, `/loopx w5` (verified evidence, no user decision):** the gate, pin must carry `2203eb4b47`, holds. The newest pin on `origin/main` is `d5946b6034` `chore(deploy): pin platform images to 34931b9411e2`, `git merge-base --is-ancestor 2203eb4b47 34931b9411e2` exits 0, and `bex-api` on production runs that pin's `bex-operator@sha256:3e23c632f84b…`. Affects t005, t006 and t009. Next: t005 drives production `/mcp` in `bex-canary` on a web service created for it (disposable): suspend, suspend again, resume, resume again, and a `dpg-` id and a blank id refused, each compared with REST and GraphQL; t006 flips ADR018's Suspend / Resume row for the MCP half, and t009 closes the milestone if the definition of done holds. `suspend_service`'s description stays as this milestone shipped it, since w5/m775 (`0a7b643963`) is not on the pin. No gate remains.
- **2026-12-05, `/loopx w5`, closed:** t005's production check held on pin `34931b9411e2` (§ Production check): `suspend_service` and `resume_service` answered `suspended`, `already_suspended` with `suspenders`, `resume_started` and `not_suspended` on a web service and a cron job, wrote nothing on the repeats, and refused a `dpg-`, a `red-`, an empty and a blank id before any lookup; `run_cron_job` on the suspended cron job named `resume_service`. A resume `user` does not hold was not reachable on production and rests on the unit tests. t006 compared every answer with #291 and filed w5/204 (the error-class lead) and w5/205 (upstream's #295 and #297 after the pin); ADR018's row records the check. The m774 commit's CI ran `test (backend)`, `go lint` and `scripts (test)` green, and t009 moved the milestone to `done/`.
