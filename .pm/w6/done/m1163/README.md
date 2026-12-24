# w6 · m1163 — A type-less `/logs` read carries a deploy's build lines, labeled `resource`, `build`, `level` and `type: app`, as Render's does

**Worker:** worker6 **Goal:** a log read that names no type answers a service's or a cron job's build lines beside its app and request lines, as Render's does. A build line carries Render's labels, `resource`, `build`, `level` and `type: app` with no `instance`, and its `level` reads `warning` where Render's does. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A type-less read carries build lines on REST, GraphQL, MCP and both tails — **DONE** | 2h | — |
| [t002](done/t002.md) | A build line names no instance, and REST, MCP and the WebSocket tail label it `resource`, `build`, `level`, `type: app` — **DONE** | 1h30m | — |
| [t003](done/t003.md) | A build line's level reads `warning` where Render's does — **DONE** | 45m | — |
| [t004](done/t004.md) | Render parity — **DONE** | 45m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 45m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, about 6h15m**.

## Definition of done

- A read of a service or a cron job that names no type, across a deploy, answers its build lines beside its app and request lines in time order on REST `GET /v1/logs`, GraphQL `logs` and MCP `list_logs`, as Render's read below does. `type=app&type=request` still answers no build line, and `type=build` answers the build lines alone. A WebSocket or SSE tail that names no type follows build lines too.
- Filters select among them as Render's do: `level=warning` reads build lines' warnings beside request lines' warnings, `build=<id>` reads that build's lines alone, and `instance=<id>` reads that instance's app lines alone, with no build line.
- REST, MCP and the WebSocket tail label a build line `resource`, `build`, `level`, `type: app` in that order, with no `instance`. `label=instance&type=build` answers `[]`, and `label=type` with no type lists `build` beside `app` and `request`. GraphQL's row carries no `instance` on a build line. Its `type` field is t002's recorded choice.
- A build line's `level` reads `warning` where Render's does (t003's rule) and `info` otherwise.
- A test through the composed server (`lego/backend/internal/api`) pins a type-less read's build lines and their labels as Render's read answers them. It fails with t001's or t002's change reverted.
- [ADR018 logs.md](../../../../docs/ADR018/logs.md) records the read and replaces "Unverified against Render: whether its type-less history read includes build".

## Render's answers, as the promoting worker read them

Read 2026-12-24 about 07:00Z, live and read-only, with the reference account's Render CLI login (`GET /v1/logs` and `GET /v1/logs/values` on `api.render.com`), over one deploy of a running Node web service (**service D**, build 23:59:06Z to 00:02:32Z, live at 00:03:13Z) and one of a running cron job, both on 2026-12-23. The windows ran from 30 seconds before the deploy to a minute after it went live, `direction=forward`.

- **No type.** D's read answers 109 lines: 88 build lines, 8 platform lines, 9 lines of the new instance and 4 request lines, in time order. The cron job's answers 12 build lines and 2 platform lines.
- **A build line's labels** are `resource`, `build`, `level`, `type`, in that order, with `type: app` and no `instance`. Every line of the build carries them: the build's own `==>` lines (`Downloading cache...`, `Cloning from …`, `Checking out commit …`, `Running build command …`, `Uploading build...`, `Build successful 🎉`) as well as the build command's output.
- **A build line's `level`** is `info`, or `warning` on 16 of D's 88. Each of the 16 is a yarn line that begins `warning …`. On another service's Docker build, `#10 0.829 warning Resolution field …` reads `warning` too, while `#22 107.7 .output/public/assets/…-triangle-warning.svg-….js` reads `info`, and so do a line naming `error-reporting-….js` and one naming `blog-post-notices-….js`.
- **A deploy's platform lines** (`==> Deploying...`, `==> Your service is live 🎉`, the `==> ///…` and primary URL block) carry `resource` and `type: app` alone, with no `level`, `build` or `instance`.
- **An instance's lines** (`==> Running 'yarn start'` and the app's output) carry `resource`, `instance`, `level`, `type: app`. Request lines carry `resource`, `method`, `statusCode`, `host`, `path`, `level`, `type: request`.
- **By type.** `type=build` answers the 88 build lines alone, each labeled `type: app`. `type=app` answers the 8 platform lines and the 9 instance lines, with no build line. `type=request` answers the 4 request lines, and `type=app&type=request` answers 21 lines with no build line. `type=app&type=build` answers the build, platform and instance lines.
- **Filters.** `instance=<the new instance>` with no type answers that instance's 9 lines alone, and `type=build&instance=<it>` answers none. `level=warning` answers the 16 build warnings and 1 request line. `build=<the build's id>` answers the 88 build lines alone. A build's id is a `bld-` id of its own: `build=<the deploy's dep- id>` answers none.
- **`/logs/values`** over the same window, with no type: `label=type` answers `["app","build","request"]`, `label=instance` the two instances, and `label=build` the `bld-` id. With `type=build`, `label=type` answers `["build"]` (the stored type, though each line's label reads `app`), `label=instance` `[]`, and `label=level` Render's eight levels. `label=build&type=app` answers `[]`.

**Found beside it, not in this milestone.** A service's build on Render has a `bld-` id distinct from its deploy's `dep-` id, and a `dep-` id in `build=` reads nothing. bex names a service's build by its deploy's `dep-` id (`LabelBuild`, `lego/backend/internal/logs/build_filter.go`), and the dashboard's deploy page filters by it. t004 files it as its own item. A deploy's platform lines, `resource` and `type: app` on Render and build lines named by the deploy on bex, are [w6/377](../../377.md)'s, filed by the w6/363 worker from a read of the same lines.

## Outcome (2026-12-24)

Done. Each definition-of-done item holds:

- A service's or a cron job's read that names no type answers its build lines, the deploy's narration among them, beside its app and request lines in time order on REST `GET /v1/logs`, GraphQL `logs` and MCP `list_logs`; `type=app&type=request` answers no build line and `type=build` the build lines alone; a WebSocket or SSE tail that names no type follows the build too (`scopeToBuildLines`, `followPodsAndBuilds`).
- `level=warning` reads the build's warnings beside a request's, `build=<id>` that build's lines alone, `instance=<id>` that instance's app lines alone, and a request filter no build line.
- REST, MCP and the WebSocket tail label a build line `resource`, `build`, `level`, `type: app` with no `instance`; `label=instance&type=build` answers `[]` and `label=type` with no type `["app","build","request"]`. GraphQL's row carries no `instance` and keeps `type: build` (t002's recorded choice, with the dashboard's SSE tail, because the deploy viewer buckets by it).
- A build line's `level` is the first of Render's level words standing alone in it, `trace` read as `debug`, else `info` (t003's rule and read), in the shipper, the tail and the narration alike.
- `TestATypelessLogReadCarriesTheDeploysBuildLinesAsRendersDoes` (`lego/backend/internal/api`) pins it through the composed server and fails with t001's or t002's change reverted.
- [ADR018 logs.md](../../../../docs/ADR018/logs.md) records the read, the rule and bex's answer in place of "Unverified against Render: whether its type-less history read includes build"; ADR010 follows.

Left, each owned: a service's `bld-` build id ([w6/379](../../379.md)), and a deploy's platform lines, which still carry the deploy as `build` and are stored as build lines ([w6/377](../../377.md)). Verified by tests, the logs package against a pinned Loki 3.6.7, and the Alloy pipeline in Docker; not walked on dev-6 or production.

## Source + Goal linkage

- **Source:** inbox note [w6/367](../367.md), filed by the w6/355 worker on 2026-12-23. `/loopx w6` promoted it on 2026-12-24 after the read above showed three differences on build lines: the type-less read leaves them out, their labels (`instance`, `type: build`, order) differ, and so does their level. Fixing them touches the history read, both tails, label discovery and the deploy narration's labels on three surfaces. The read showed a fourth, the type of a deploy's platform lines, which [w6/377](../../377.md) owns. [w6/365](../365.md) left the `srv-`/`crn-` `instance` on a service's and a cron job's build lines for this item to drop.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). bex's `/logs` and its GraphQL and MCP siblings should answer what Render's do (w6/346, w6/355, w6/363, w6/365).
- **Expected outcome:** a client that reads a service's logs without a type, such as the Render CLI's `render logs`, MCP `list_logs`, or the dashboard's Logs tab on "All", sees the service's build beside its runtime, with the labels Render's read gives each line.
- **Why now:** since w6/355, `label=build` with no type lists builds whose lines the same type-less `/logs` read does not return. Since w6/365, a build line is the last App line that still names an instance no filter on Render can name. Render parity is included because the change touches REST, GraphQL, MCP, both tails and the dashboard's Logs tab.
