# w6 · m1167 — A service's build is a `bld-` id of its own, in its logs and its events, as Render's is

**Worker:** worker6 **Goal:** a service's or a cron job's build has a public `bld-` id of its own, as Render's does. Its build lines, its narration, `label=build`, the `build=` filter and its `build_started`, `build_ended` and `pipeline_minutes_exhausted` events all name that id. `build=<the deploy's dep- id>` reads no line. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A service's build lines, its narration, `label=build` and `build=` name its `bld-` id on REST, GraphQL, MCP and both tails — **DONE** | 2h | — |
| [t002](done/t002.md) | `build_started`, `build_ended` and `pipeline_minutes_exhausted` carry the build's `bld-` id — **DONE** | 1h | — |
| [t003](done/t003.md) | The deploy page's live build tail follows the build by its `bld-` id — **DONE** | 30m | t001 |
| [t004](done/t004.md) | Render parity — **DONE** | 45m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 45m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, about 5h30m**.

## Definition of done

- A service's or a cron job's build line, and its build narration (`==> Cloning from …` through `==> Build successful 🎉`), carry `build: bld-…` on REST `GET /v1/logs`, GraphQL `logs`, MCP `list_logs` and the SSE and WebSocket tails. `label=build` lists that id.
- `build=<the bld- id>` reads that build's lines alone, and `build=<the deploy's dep- id>` reads none, on every surface above.
- `build_started`, `build_ended` (with `buildFailed.id` on a failed build) and `pipeline_minutes_exhausted` carry that `bld-` id as `buildId` on REST, GraphQL and MCP, and a superseded `build_ended` names the newer deploy in `newDeploy.id`. A Build Source's builds read as before. (Amended 2026-12-24 from t004's read of Render's events, where 9 of 9 superseded builds read `newDeploy` and none `newBuild`; this line said `newBuild.id`.)
- The dashboard's deploy page still shows its build, live and after it ends.
- A test pins each of these and fails with its change reverted.
- [ADR018 logs.md](../../../../docs/ADR018/logs.md) (Build logs) and [ADR018 deploys.md](../../../../docs/ADR018/deploys.md) (end reasons) record it.

## Render's answers, as the promoting worker read them

Read 2026-12-24 about 17:00Z, live and read-only, with the reference account's Render CLI login (`GET /v1/services/<id>/events`, `GET /v1/logs` and `GET /v1/logs/values` on `api.render.com`). Nothing on Render was written.

- **Events.** On two running web services and a running cron job, each deploy that built has a `build_started` and a `build_ended` whose `buildId` is a `bld-` id of its own, minted beside the deploy's `dep-` id: the same 20-character shape, with characters of its own. A deploy that built nothing (a plan change, a Render-initiated redeploy) has no build event.
- **The same id in the logs.** Over one of those deploys, every build line carries `build: <that bld- id>`, `label=build` over four days lists the four builds' `bld-` ids, and `build=<the deploy's dep- id>` answers `{"hasMore":false,"logs":[]}`.
- **A failed build.** `build_ended` reads `buildStatus: failed` and `reason: {"buildFailed": {"id": "<its bld- id>"}, "failure": {"evicted": false, "nonZeroExit": 1}}`. The `deploy_ended` beside it reads `reason: {"buildFailed": {"id": "Exited with status 1"}, "failure": {…}}`: Render puts the build's exit message there, not an id.

## Chosen option

The item offered to mint or to derive the id. This milestone derives it: a service build's `bld-` id is `id.Rekind(id.Build, <its deploy's id>)`, as a Build Source's already is (ADR097, `publicBuildID`, `deploys.BuildID`). That needs no column, no migration and no lookup to map a `build=` back to its deploy. The cost is that a bex `bld-` id shares its deploy's 20 characters, where Render's are minted apart. No client can rely on either, and t004 reports it under the result's `decisions:`.

## Source + Goal linkage

- **Source:** inbox note [w6/379](../379.md), filed by the w6/m1163 worker on 2026-12-24. `/loopx w6` promoted it on 2026-12-24 after the read above showed that the build id reaches the service events too: `build_started`, `build_ended` and `pipeline_minutes_exhausted` name a service's build by its deploy's `dep-` id (`buildIDForEvent`, `lego/backend/internal/events/service.go`), as the logs do (`publicBuildID`, `lego/backend/internal/logs/build_filter.go`). That makes logs, events, the dashboard's live tail and two ADR018 records, beyond one sitting.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). A client that copies a build id from a Render event or log line into `build=` gets that build's lines; on bex today it gets them only with the deploy's id, which Render answers with nothing.
- **Expected outcome:** a build id copied from a `build_started` event, a build line or `label=build` reads that build's lines on bex as on Render, and a deploy's id in `build=` reads nothing on both.
- **Why now:** w6/m1163 and w6/m1166 made a build line's labels and a deploy's rollout lines Render's. The build id is the last label on a build line that names something else. Render parity is included because the change touches REST, GraphQL, MCP, both tails, the service events and the dashboard's deploy page.
