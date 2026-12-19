# w6 · m718 — Render's templates and guides that have no Blueprint deploy on bex as their guide says

**Worker:** worker6 **Goal:** every `render-examples` repository without a `render.yaml` that a Render guide or gallery template deploys (about 27; t001 settles the list) is created on production in `bex-canary` with the settings its guide gives, and ends in a recorded outcome. Native Rust, native Elixir and the static-site generators are then measured the way w6/m644 and w6/m653 measured Blueprints. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [List the no-Blueprint repositories and the settings each guide gives](done/t001.md) — **DONE** | 1h | — |
| t002 | [Create a service from a guide's settings in `scripts/ops/render-examples-live.sh`](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [Run them on production in `bex-canary` and triage every failure](done/t003.md) — **DONE** | 3h | t002, w6/185 |
| t004 | [Record the results in render-examples-live.md and ADR018](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 45m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 10m | t005, t006 |

## Definition of done

1. t001's list names each repository and its Render guide or gallery page, with the settings taken from it: runtime, build and start commands, publish directory, environment variables, plan, and the check the guide gives.
2. Each one was created from its guide's settings by `scripts/ops/render-examples-live.sh` on a production pin the result page names, and ends in exactly one of these outcomes:
   - live, with its check passing;
   - failed, with the failure filed as a w6 inbox note or matched to an open board item;
   - failed, with evidence that Render fails the same way.
3. The script's new mode creates through Render's `POST /v1/services` request shape, with no bex-only field, and deletes everything it created.
4. [render-examples-live.md](../../../../docs/render-artifacts/render-examples-live.md) has a section with every row. ADR018's runtime row and Blueprint row cite it. No raw log or other evidence file is committed.
5. After the run, `bex-canary` holds none of the resources the run created.

## Source + Goal linkage

- **Source:** item 2 of `/pm-brainstorm one aspect of render parity for w6` (the sixth run on 2026-11-26), re-verified against `origin/main` `68561888fd` before filing. Corpus facts from that run:
  - Of 240 unarchived `render-examples` repositories, 55 have no `render.yaml`.
  - Eleven of Render's 113 gallery templates are among them: `actix_todo`, `rocket-rust-hello-world`, `elixir_cluster`, `flask-hello-world`, `go-gin-web-server`, `hugo-quick-start`, `php-laravel-docker`, `remix`, `rendertron`, `vue-hello-world` and `fastai-v3`.
  - None of the 185 Blueprints has a `runtime: rust` or `runtime: elixir` service, so w6/m644, w6/m653 and w6/m654 cannot reach either runtime.
- **Candidates for t001** (it drops repositories with no guide, or ones that need a third-party key):
  - Rust: `rocket-rust-hello-world`, `actix_todo`, `rust-graphql`.
  - Elixir: `phoenix_hello`, `phoenix-distillery`, `elixir_cluster`.
  - Go: `go-gin-web-server`, `beego-WebIM`, `gotify-server`.
  - Node: `hapi-quick-start`, `remix`, `rendertron`, `express-hello-world-typescript`.
  - Python: `flask-hello-world`, `django-quick-start`, `fastai-v3`.
  - Docker: `php-laravel-docker`, `webdis`, `fathom-analytics`, `vapor`, `deno`.
  - Static: `create-react-app`, `docusaurus`, `gatsby-starter-default`, `hugo-quick-start`, `jekyll`, `vue-hello-world`.
  - Cron: `ruby-cron-job`.
- **Goal linkage:** ADR008 § Render parity first: a quickstart that deploys by following Render's guide must deploy the same way on bex. The ledger rows are ADR018 [`services-lifecycle.md`](../../../../docs/ADR018/services-lifecycle.md), "Runtime, build strategy + Root Directory", and [`deployment-sources-iac.md`](../../../../docs/ADR018/deployment-sources-iac.md), "Blueprint / `render.yaml` IaC".
- **Expected outcome:**
  - The first pass and fail table for Render's guide-driven quickstarts.
  - One board item for each bex-side failure class.
- **Why now:**
  - These repositories have found bugs one at a time before: `elixir_cluster`'s long node names (w8-routine/272), Rust's toolchain log line (w8-routine/327), Phoenix's `epmd` port (w32/037) and Hugo's missing binary (w8-routine/m106). No systematic pass has been made since.
  - The harness exists, so the remaining cost is mostly waiting on builds.
  - t003 waits on [w6/185](../185.md) for the same GitHub budget reason as w6/m653. If w6/185 is parked instead, t003 runs at no more than 18 creates an hour and says so.
- **Render parity task omitted:** this milestone measures, extends a script and records. It changes no REST, GraphQL, MCP or dashboard surface. Each gap it finds is filed as its own item, which carries its own parity check.
- **Assumption, not a user decision:** as in w6/m653, services whose guide names a paid plan are created as written in `bex-canary` (a first-party workspace) and deleted after each run.
