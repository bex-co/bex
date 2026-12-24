# w6 · m1166 — A deploy's rollout lines are app lines that name no instance, and a cron job's runs are narrated, as Render's are

**Worker:** worker6 **Goal:** a service's `type=app` read, its type-less read and its empty `instance=` read answer the platform's rollout lines, and a cron job's answer its run lines, labeled as Render's are, while `type=build` and `build=` answer only the build's own lines. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A deploy's rollout lines are app lines with no instance and no build on REST, GraphQL and MCP reads | 2h30m | — |
| [t002](t002.md) | The app and type-less tails follow the rollout lines, and a build tail stops following them | 1h30m | t001 |
| [t003](t003.md) | A cron job's runs write Render's run lines, read and tailed as app lines with no instance | 1h30m | t001 |
| [t004](t004.md) | The deploy page, the mobile app and `bex logs --type build` keep a deploy's story whole | 1h15m | t001, t002 |
| [t005](t005.md) | Render parity | 45m | t002, t003, t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, about 8h45m**.

## Definition of done

- A web service's `type=app` read, its type-less read and its `instance=` read (every value empty) answer its rollout lines on REST `GET /v1/logs`, GraphQL `logs` and MCP `list_logs`: `==> Deploying...`, `==> Setting WEB_CONCURRENCY=…`, the live line with its primary URL block and `==> Detected service running on port <p>` with its docs line, each labeled `resource` and `type: app` alone (GraphQL's row `type: app`, no `build`, no `instance`), and `==> Instance <id> restarted`, labeled `resource`, `instance`, `type: app` with no `level`.
- `type=build`, `build=<id>`, GraphQL's deploy-scoped build read and `instance=<the restarted instance>` answer none of them, and the build's own lines (queue and wait lines, clone lines, the build command's output, `==> Build failed 😞`) stay build lines as w6/m1163 left them. `/logs/values` lists none of them: `label=type&instance=` answers `["request"]` on a web service with request lines.
- A cron job's type-less, `type=app` and `instance=` reads answer each run's `==> Cron job run started` and `==> Cron job run finished successfully` (and the other endings t003 records), labeled `resource` and `type: app` alone; its `instance=` read answers them and nothing else; `label=type&instance=` answers `[]`.
- An SSE and a WebSocket tail with `type=app`, no type or `instance=` stream those lines as they are earned; a `type=build` tail streams none of them.
- The dashboard's deploy page shows a deploy's whole story under All logs and its rollout lines under Application logs, an image-backed deploy's included; the mobile app's deploy log and `bex logs --type build` read what t004 records.
- A test through the composed server (`lego/backend/internal/api`) pins a web service's rollout lines and a cron job's run lines as Render's read answers them, and fails with t001's or t003's change reverted.
- [ADR018 logs.md](../../../docs/ADR018/logs.md) records the read and bex's answer in place of the two w6/377 "What still differs" sentences, and the progress-line contract in [`docs/render-artifacts/live-deploy-following.md`](../../../docs/render-artifacts/live-deploy-following.md) says which lines are build lines and which app lines.

## Render's answers, as the filing workers read them

Read live and read-only with the reference account's Render CLI login on 2026-12-24 ([w6/363](../done/363.md), [w6/377](../done/377.md), and w6/m1163's read in [its README](../done/m1163/README.md)).

- **A web service's rollout.** `type=app` answers `==> Deploying...`, `==> Setting WEB_CONCURRENCY=1 by default…`, `==> Your service is live 🎉` with its URL block, and `==> Detected service running on port 10000` with its docs line, each labeled `resource` and `type: app` alone. `==> Instance <id> restarted` is labeled `resource`, `instance`, `type: app`, with no `level`. `type=build` answers none of them.
- **Instance filters.** `type=app&instance=` answers exactly these lines, the restart lines included. `instance=<the restarted instance>` answers none of them. With no type, `instance=` answers the request lines beside them (w6/363).
- **An instance's own lines** (`==> Running 'yarn start'` and the app's output) carry `resource`, `instance`, `level`, `type: app` (w6/m1163).
- **A cron job.** `==> Cron job run started` and `==> Cron job run finished successfully` carry `resource` and `type: app` alone, and are all its `instance=` read answers. Render's dashboard log API gives the started line `SERVICE` and `LOG_TYPE` alone ([project-observability.md](../../../docs/render-artifacts/project-observability.md)).
- **`/logs/values`.** `label=type&instance=` lists none of these lines: `["request"]` on the web service, `[]` on the cron job (w6/363).
- **The deploy page.** Render's deploy explorer offers All, Application and Build logs, and an image-backed service's deploy offers Application alone (`log-filters-*.js`, `deployLogTypes` in `dashboard/src/features/deploys/lib/deploy-log-types.ts`).
- **Not read yet:** the type of a failed rollout's verdict (`==> Exited with status N`, `==> Timed Out`, the port-scan lines), of the pre-deploy lines, of the initial deploy hook's lines and of an image-backed deploy's opening lines; the wording of a cron run that fails or is canceled. t001 and t003 read what the reference account can show and record the rest.

## Source + Goal linkage

- **Source:** inbox note [w6/377](../done/377.md), filed by the w6/363 worker on 2026-12-24, which [w6/m1163](../done/m1163/README.md) also left this to. `/loopx w6` promoted it on 2026-12-24: the premise holds at `56bf130a90`. `progressEntry` (`lego/backend/internal/logs/progress.go`) types every narrated line `build` and names the deploy as its `build`; `synthesizeProgress` and `progressLabelValues` run only when a read includes build (`includesBuild`); a `type=app` tail goes to `followPods`, which narrates nothing; and no code writes a cron run line. Fixing it splits the narration, reaches both tails, adds the cron run lines from the App's run records and moves the deploy page's rollout lines from its build leg to its application leg, so it is more than one sitting.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)). bex's `/logs` and its GraphQL and MCP siblings should answer what Render's do (w6/346, w6/355, w6/363, w6/m1163).
- **Expected outcome:** `render logs --type app`, MCP `list_logs` with `type: ["app"]` and the dashboard's Application logs show a deploy going live and an instance restarting, and a cron job's logs show when each run started and how it ended, as on Render.
- **Why now:** w6/363 made an empty `instance` read the lines that name no instance, and w6/m1163 labeled build lines `type: app`, so the rollout lines are the last platform lines whose type and filters still differ. Render parity is included because the change touches REST, GraphQL, MCP, both tails, the dashboard's deploy page and the mobile app. [w6/379](../379.md) (a service's `bld-` build id) touches the same `build` label: whichever lands second rebases on the other.
