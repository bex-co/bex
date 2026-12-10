# Render's own templates, deployed unchanged on bex

Captured 2026-11-26 (UTC) for [w6/m644](../../.pm/w6/done/m644/README.md), which ran twenty templates, and [w6/m653](../../.pm/w6/done/m653/README.md), which ran the other 49, and extended 2026-11-29 (UTC) for [w6/m654](../../.pm/w6/done/m654/README.md) (20 templates that ask for `sync: false` values), [w6/m718](../../.pm/w6/done/m718/README.md) (all 28 no-Blueprint `render-examples` repositories that have a Render guide or README instructions, including native Rust, native Elixir and the static-site generators), and [w6/m662](../../.pm/w6/done/m662/README.md) (five templates deployed end to end from `https://dashboard.bex.co/deploy?repo=…` through the dashboard UI, plus `git-scm.com` for env-group `sync: false` omission), and extended 2026-12-10 (UTC) for [w22/m961](../../.pm/w22/done/m961/README.md) (rows 70–86: the 17 templates that need no values and that the earlier rule left out). Validation alone (w5/m143 and the weekly `TestRenderExamplesCorpus` job from w33/001) says whether bex accepts a `render-examples` Blueprint. This page says whether it runs: every one of the 86 Blueprints that need no values was deployed unchanged on production, from its own repository, and checked the way its README or Render guide says to; 20 Blueprints that ask for values were deployed through `requiredManualEnvVars` and `manualEnvVars`; 28 no-Blueprint guide repositories were created through Render's `POST /v1/services` schema; and five templates plus `git-scm.com` were driven through the signed-in dashboard's Deploy to bex flow.

- **Production pins:** `2bd6e1f415d3` for rows 1–20 (`043827a8e8`), `9b91284a4a2e` for rows 21–69 and the `clickhouse` rerun (`c767c1bbd9`), `11695fb886cb` for the `pg_pinecone_render` rerun (`ec6211f2ca`), `a55c5c8850e2` for the 20 asked-for-values templates (`1fa5985cc2`), `9444905dee6d` for the 28 no-Blueprint guides (`d708149620`) and the first w6/m662 dashboard runs (`express-hello-world`, `git-scm.com`, `flue`, and the 390 px / `w21/009` checks), `2b53f15d5bfa` (`48571bdd9c`) for the remaining w6/m662 dashboard runs (`scalekit-render`, `create-context-graph`, `full-stack-fastapi-template`), the w6/m716 non-root disk reruns, and the w6/m720 `webhook-receiver` end-to-end check, `16206ec48ba7` (`ac1f17281c`) for the w6/184 datastore-wait reruns (`umami` and `langfuse4-template`), and `1f9f8125e197` (`5c6ba01912`) for the w6/188 `redash` first-deploy `hostport` rerun and the w6/189 `fromService` service-wait reruns (`langfuse4-template` and `temporal`), `b8b2db66a2dd` (`6548c87f09`) for `registreasy`'s weekly run (row 86), and `f1bb378f3af3` (`452a68bef8`) for rows 70–85 (w22/m961). Each is the newest `chore(deploy): pin platform images to …` on `main` during its run.
- **Where and how:** workspace `bex-canary`, as the QA user with a run-minted API key that was revoked afterwards. Each template ran through [`scripts/render-examples-live.sh`](../../scripts/render-examples-live.sh). The script creates the Blueprint from `https://github.com/render-examples/<repo>` as Render's Deploy to Render button does (`POST /v1/blueprints` with `source.repo`, then it approves the planned sync). It waits for every resource's first deploy, runs the checks below, prints one line, and deletes what it created. Rerun any one with `bash scripts/render-examples-live.sh <repo>` given `BEX_API_URL` and an API key for the workspace in `BEX_API_TOKEN`.
- **Cleanup:** every Blueprint, resource, peer and project a run created was deleted, and its by-id `GET` answered `404`.
- **Weekly guard:** [`.github/workflows/render-examples-live.yml`](../../.github/workflows/render-examples-live.yml) runs every Monday at 07:13 UTC (and on `workflow_dispatch`) in `bex-canary`, deploying the fixed set in [`scripts/render-examples-live-weekly.txt`](../../scripts/render-examples-live-weekly.txt) plus up to 3 no-value `render-examples` templates changed in the last 7 days; see [Weekly production run (w6/m663)](#weekly-production-run-w6m663).

## How the templates were chosen

`bash scripts/render-examples-corpus.sh <dir>` fetched 185 `render.yaml` files on 2026-11-25. Counting the services and databases nested under `projects[].environments[]` as well as the top-level ones, 69 of them can be deployed without changing them: no `sync: false` variable (that asks for a value, usually a third-party key), no `type: workflow` service and no previews (both `DO_NOT_DO` non-goals). Across the 69, runtimes appear as docker 29, node 17, python 8, image 7, static 7, ruby 3 and go 2; service types as web 60, pserv 15, worker 6, Key Value 5 (`redis` 3, `keyvalue` 2) and cron 2; 24 files declare a database and 24 a disk. `POST /v1/blueprints/validate` on production accepted 68 of the 69. The one it refused, `pg_pinecone_render`, is in the sample because the weekly corpus guard accepts it (below).

w6/m644's twenty cover every runtime and every service type, Postgres, Key Value, disks and multi-service files, and prefer templates with a Render guide. One template per runtime and type was the floor, not the aim: the frameworks most often deployed (Django, Rails, Express, FastAPI) are each in it. w6/m653 fetched the corpus again on 2026-11-26 and applied the same rule. There were still 185 files, and the same 69 qualify, so rows 21–69 are the 49 that w6/m644 did not run, in alphabetical order.

That rule read "no previews" too broadly. It left out every file that declares `previews`, including those that set `previews.generation: off`. Only enabled previews are a `DO_NOT_DO` non-goal, and bex has accepted `generation: off` since `687a7a45ca` ([w8-routine/203](../../.pm/w8-routine/done/203.md), 2026-10-28); the weekly runner's `_previews_enabled_in_obj` already reads it that way. [w22/m961](../../.pm/w22/done/m961/README.md) fetched the corpus again on 2026-12-10 and applied the rule bex applies: a file is left out only for a `type: workflow` service or enabled previews (`previews.generation` other than `off`, or a service whose previews are on). There are 187 files. 8 declare a workflow, 6 enable previews (`logfire-demo`, `preview-environment`, `read-it-for-me-t`, `render-factory-example-target`, `voice-agent-workflow`, `voice-agent-workflow-typescript`), and 173 can be deployed unchanged: 87 ask for no value and 86 do. 36 of the 173 declare `previews.generation: off` (15 that ask for no value, 21 that do). 90 of the 173 had a row on this page (70 that ask for no value: rows 1–69 and `git-scm.com`'s dashboard run; 20 that do), and 83 had none. The 17 no-value ones are rows 70–86: the 15 that opt out of previews, `forem` (its only `sync: false` keys are in an env group, which Render and bex ignore, w8-routine/293), and `registreasy`, which the weekly run deployed as a changed template on 2026-12-07 but which had no row.

## The templates and their checks

A check is what the template's README or Render guide says to look for:

- `http` fetches the service's `onbex.co` URL and expects a 2xx answer containing the text.
- `post` does the same for a POST.
- `status` fetches the URL and expects exactly the named status and the text: a refusal the README promises, such as `401` for a request without the template's generated token.
- `header` fetches the URL and expects a 2xx answer whose named header contains the text, so a Blueprint's `headers` rule took effect.
- `log` reads the service's app log through `GET /v1/logs`.
- `cron` triggers a run and expects `successful`.
- `peer` checks a private service from another service, as its guide does.

Every check runs after each of the template's resources has reached `live` (a deploy) or `available` (a datastore). The script carries the same table, and fails a run at `check` on a line of any other kind, so a misspelt check cannot pass unread.

A private service's guide checks it from a peer, by connecting to it over the private network. bex runs no one-off jobs (`POST /v1/services/{id}/jobs` answers that they are not supported), so the script creates the peer as an ordinary service: a background worker named `render-examples-live-peer-<repo>`, from the public `busybox` image, in the same workspace and in the private service's environment. Its start command connects to each private service the checks name, at `<internal host>:<port>`, every 10 seconds. It logs the printable bytes of each answer, and the check reads that line through `GET /v1/logs`. What the peer sends depends on the protocol, which defaults by port:

- MySQL (3306): nothing, because the server greets first with its version and authentication plugin.
- Postgres (5432): an SSLRequest, which the server answers `N` or `S`.
- Redis (6379): `PING`.
- MongoDB (27017): a legacy `isMaster`.
- Any other port: `GET <path> HTTP/1.0`, so the answer is the HTTP status line, headers and body.

`redis:10000` names the protocol when a template moves its port. The peer is deleted with everything else. `addr` (the internal address names the port the first deploy detected) remains only for a port the peer cannot open in one command: `temporal-frontend`'s gRPC.

| # | Template | Runtime | Types | Plans | DB / disk | Guide | Check |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | `express-hello-world` | node | web | free | — | [deploy-node-express-app](https://render.com/docs/deploy-node-express-app) | `http express-hello-world /` "Hello from Render!" |
| 2 | `fastapi` | python | web | free | — | [deploy-fastapi](https://render.com/docs/deploy-fastapi) | `http fastapi-example /` `{"message":"Hello World"}` |
| 3 | `go-web-server` | go | web | free | — | README | `http go /` "Hello from Render!" |
| 4 | `django` | python | web | free | Postgres (free) | [deploy-django](https://render.com/docs/deploy-django) | `http mysite /` "Hello Django on Render!" |
| 5 | `rails-7` | ruby | web | default | Postgres (default) | [deploy-rails](https://render.com/docs/deploy-rails) | `http myrailssite /` "Hello Rails on Render!" |
| 6 | `sidekiq` | ruby | web, worker, Key Value | default | — | [deploy-sidekiq-worker](https://render.com/docs/deploy-sidekiq-worker) | `http sinatra-web /` "Sinatra + Sidekiq Example"; `log sidekiq-worker` "Starting processing" |
| 7 | `celery` | python | web ×2, worker, Key Value | free, default, starter | — | [deploy-celery](https://render.com/docs/deploy-celery) | `http app /` "Asynchronous addition using Celery!"; `http flower /` "Flower"; `log celery-worker` "ready." |
| 8 | `ioredis` | node | worker, Key Value | default | — | [connecting-to-redis-with-ioredis](https://render.com/docs/connecting-to-redis-with-ioredis) | `log ioredis-worker` "Result for key animal: cat" |
| 9 | `webhook-playground` | node | web, cron, pre-deploy | standard | Postgres (basic-256mb) | README | `http webhook-playground /` "Webhook Playground"; `cron webhook-playground-cleanup` |
| 10 | `clickhouse` | docker | pserv | standard | disk 10 GB | [deploy-clickhouse](https://render.com/docs/deploy-clickhouse) | `peer clickhouse 8123` "Ok." |
| 11 | `pg_pinecone_render` | image | pserv | 0.5c-512mb | disk 1 GB | README | `peer pg-pinecone 5432` |
| 12 | `n8n` | image | web | free | Postgres (free) | [deploy-n8n](https://render.com/docs/deploy-n8n) | `http n8n-service /healthz` "ok" |
| 13 | `umami` | image | web, Key Value, env group (in a project) | starter | Postgres (basic-256mb) | README | `http umami /api/heartbeat`; `post umami /api/auth/login` with the README's first login, expects "token" |
| 14 | `bun-docker` | docker | web | starter | — | README | `http bun /` "Welcome to Bun!" |
| 15 | `strapi-sqlite` | node | web | starter | disk 1 GB | [deploy-strapi](https://render.com/docs/deploy-strapi) | `http strapi /_health` |
| 16 | `redwoodjs` | node, static | web, static | default | Postgres (default) | [deploy-redwood](https://render.com/docs/deploy-redwood) | `http redwoodjs-web /`; `http redwoodjs-api /graphql/health` |
| 17 | `vuepress` | static | static | — | — | README | `http vuepress-example /` "Hello Vuepress" |
| 18 | `postgrest` | docker | web | free | Postgres (free) | README | `http postgrest /` "swagger" (the OpenAPI document) |
| 19 | `minio` | docker, image | web ×2 | default | disk | README | `http minio-server /minio/health/live`; `http minio-console /` "MinIO" |
| 20 | `wordpress` | docker | web, pserv (from `render-examples/mysql`) | standard | disk 20 GB ×2 | [deploy-wordpress](https://render.com/docs/deploy-wordpress) | `http wordpress /wp-admin/install.php` "WordPress" |
| 21 | `ackee` | docker | web, pserv (from `render-examples/mongodb`) | default | disk 10 GB | [deploy-ackee](https://render.com/docs/deploy-ackee) | `http ackee /` "&lt;title&gt;Ackee&lt;/title&gt;"; `peer ackee-mongodb 27017` "ismaster" |
| 22 | `adminer` | docker | web | free | — | [deploy-adminer](https://render.com/docs/deploy-adminer) | `http adminer /` "Login - Adminer" |
| 23 | `astro-ssr` | node | web | free | — | [deploy-astro](https://render.com/docs/deploy-astro) | `http astro-ssr /` "It works."; `http astro-ssr /api/hello?name=Astro` "Hello, Astro!" |
| 24 | `blitzjs` | node | web | starter | Postgres (basic-256mb) | [deploy-blitz](https://render.com/docs/deploy-blitz) | `http blitzapp /` "Your app is ready, including user sign-up and log-in." |
| 25 | `crawl4ai-url-to-markdown` | docker | web | free | — | README | `http url-to-markdown /health` `"status":"healthy"`; `http url-to-markdown /` "&lt;title&gt;URL to Markdown&lt;/title&gt;"; `post url-to-markdown /crawl` the README's `{"url":"https://example.com"}`, expects "Example Domain" |
| 26 | `elasticsearch` | docker | pserv | standard | disk 10 GB | [deploy-elasticsearch](https://render.com/docs/deploy-elasticsearch) | `peer elasticsearch 9200` "You Know, for Search" |
| 27 | `elysiajs-hello-world` | node (Bun) | web | free | — | [deploy-elysiajs](https://render.com/docs/deploy-elysiajs) | `http elysiajs-hello-world /` "Hello Elysia" |
| 28 | `fastapi-uv` | python (uv) | web | starter | — | README | `http fastapi-uv /` `{"message":"Hello World"}`; `http fastapi-uv /?name=Render` `{"message":"Hello Render"}` |
| 29 | `fastify-hello-world` | node | web | free | — | [deploy-node-fastify-app](https://render.com/docs/deploy-node-fastify-app) | `http fastify-hello-world-example /` "Hello from Render using Fastify!" |
| 30 | `ghost` | docker | web, pserv (from `render-examples/mysql`) | default, standard | disk 10 GB ×2 | [deploy-ghost](https://render.com/docs/deploy-ghost) | `http ghost /` `<meta name="generator" content="Ghost 5.14"`; `peer mysql 3306` "8.0.24" |
| 31 | `gitpod-openvscode-server` | docker | web | default | disk 1 GB | README | `http gitpod-openvscode-server-example /` "vscode-workbench-web-configuration" |
| 32 | `hasura-graphql-metadata-db-only` | docker | web | default | Postgres (default) | [deploy-hasura-graphql](https://render.com/docs/deploy-hasura-graphql) | `http hasura /healthz` "OK"; `http hasura /v1/version` "v2.0.2" |
| 33 | `hasura-graphql` | docker | web | default | Postgres (default) | [deploy-hasura-graphql](https://render.com/docs/deploy-hasura-graphql) | `http hasura /healthz` "OK" |
| 34 | `langfuse4-template` | image | web ×2, worker, pserv, Key Value (in a project, network-isolated environment) | standard ×2, pro, starter ×2 | Postgres (basic-1gb), disk 10 GB ×2 | README | `http langfuse /api/public/health` `"status":"OK"`; `http langfuse-minio /minio/health/live`; `log langfuse-worker` "Listening: http://"; `peer langfuse-clickhouse 8123/ping` "Ok." |
| 35 | `matomo` | docker | web, pserv (from `render-examples/mysql`) | standard ×2 | disk 20 GB ×2 | [deploy-matomo](https://render.com/docs/deploy-matomo) | `http matomo /` "Matomo is libre software"; `peer mysql-matomo 3306` "mysql_native_password" |
| 36 | `mattermost` | docker | web, pserv | starter, default | Postgres (basic-256mb), disk 1 GB ×2 | [deploy-mattermost](https://render.com/docs/deploy-mattermost) | `http mattermost /api/v4/system/ping` `"status":"OK"`; `peer mattermost-minio 9000/minio/health/live` "HTTP/1.1 200 OK" |
| 37 | `mcp-server-python` | python | web | free | — | README | `http my-mcp-server /health` `{"status":"ok"}` |
| 38 | `mcp-server-typescript` | node | web | free | — | README | `http my-mcp-server /health` `{"status":"ok"}` |
| 39 | `metabase` | docker | web | standard | Postgres (default) | [deploy-metabase](https://render.com/docs/deploy-metabase) | `http metabase /api/health` `{"status":"ok"}` |
| 40 | `mongodb` | docker | pserv | default | disk 10 GB | [deploy-mongodb](https://render.com/docs/deploy-mongodb) | `peer mongodb 27017` "maxWireVersion" |
| 41 | `multi-environments-blueprint` | node, python | web ×2, cron, env group ×2 (in a project, two environments) | standard, starter, default | Postgres (pro-4gb, basic-1gb) | README | `http portal-web-env-demo /` `"environment":"production"`; `http portal-web-env-demo-staging /` `"environment":"staging"`; `cron nightly-jobs`; `log nightly-jobs` "Nightly tasks completed successfully" |
| 42 | `mysql` | docker | pserv, env group | standard | disk 10 GB | [deploy-mysql](https://render.com/docs/deploy-mysql) | `peer mysql 3306` "mysql_native_password" |
| 43 | `nextjs-hello-world` | node | web | starter | — | [deploy-nextjs-app](https://render.com/docs/deploy-nextjs-app) | `http next-js /` "Hello World."; `http next-js /about` "About" |
| 44 | `nuxtjs-hello-world` | node | web | starter | — | [deploy-nuxtjs](https://render.com/docs/deploy-nuxtjs) | `http nuxt-js /` "Welcome!" |
| 45 | `paradedb` | image | pserv | standard | disk 10 GB | [deploy-paradedb](https://render.com/docs/deploy-paradedb) | `peer paradedb 5432` "N" (Postgres's answer to an SSLRequest when SSL is off) |
| 46 | `patient-api` | docker | web | starter | Postgres (basic-256mb) | README | `http patient-api /` `{"status":"ok"}` |
| 47 | `pocketbase` | docker | web (in a project) | starter | disk 5 GB | README | `http pocketbase /api/health` "API is healthy."; `log pocketbase` "/\_/#/pbinstall/" (the README's first-run link) |
| 48 | `postgresql-missing-trigger-index` | — | — (one database) | — | Postgres (basic-1gb) | README | the database reaches `available` |
| 49 | `prometheus` | docker | web | starter | disk 1 GB | [deploy-prometheus](https://render.com/docs/deploy-prometheus) | `http prometheus /graph` "Prometheus Time Series Collection and Processing Server"; `http prometheus /-/healthy` "Prometheus Server is Healthy."; `http prometheus /api/v1/query?query=prometheus_http_requests_total` `"job":"prometheus"` |
| 50 | `python-memray-profiling` | python (uv) | web | starter | disk 10 GB | README | `http render-memray-example /` `"service":"render-memray-example"` |
| 51 | `python-poetry` | python (Poetry) | web | starter | — | README | `http flask-poetry /` "Hello, World!" |
| 52 | `questdb` | docker | web | default | disk 20 GB | README | `http questdb /index.html` "QuestDB · Console"; `http questdb /exec?query=SELECT%201` `"dataset":[` |
| 53 | `rabbitmq` | docker | web | default | disk 10 GB | [deploy-rabbitmq](https://render.com/docs/deploy-rabbitmq) | `http rabbitmq /` "RabbitMQ Management" |
| 54 | `rails-6` | ruby | web | default | Postgres (default) | README | `http myrailssite /` "Hello Rails on Render!" |
| 55 | `redash` | docker | web, worker ×2, pserv (from `render-examples/redis`), env group ×2 | standard ×2, default ×2 | Postgres (default), disk 10 GB | [deploy-redash](https://render.com/docs/deploy-redash) | `http redash /ping` "PONG."; `log redash-scheduler` "Starting scheduler and 1 workers for queues: celery"; `log redash-worker` "Starting 2 workers for queues: queries,scheduled_queries,schemas" (`redash/redash:latest` is Redash 8); `peer redash-redis redis:10000` "PONG" |
| 56 | `redis` | docker | pserv | default | disk 10 GB | README | `peer redis redis:10000` "PONG" |
| 57 | `remix-postgres` | node | web | free | Postgres (free) | [deploy-remix](https://render.com/docs/deploy-remix) | `http remix /healthcheck` "OK"; `http remix /` "Indie Stack" |
| 58 | `render-tanstack-demo` | static | static | — | — | README | `http tanstack-playground /` "TanStack Playground"; `http tanstack-playground /deep/link` "TanStack Playground" (the SPA rewrite) |
| 59 | `retool` | docker | web | standard | Postgres (default) | [deploy-retool](https://render.com/docs/deploy-retool) | `http retool /api/checkHealth` `"version"` |
| 60 | `shynet` | docker | web | default | Postgres (default) | [deploy-shynet](https://render.com/docs/deploy-shynet) | `http shynet /healthz/?format=json` `"DatabaseBackend": "working"` |
| 61 | `strapi-postgres` | node | web | starter | Postgres (basic-256mb), disk 1 GB | [deploy-strapi](https://render.com/docs/deploy-strapi) | `http strapi /` "The server is running successfully."; `http strapi /_health` |
| 62 | `svelte` | static | static | — | — | [deploy-svelte](https://render.com/docs/deploy-svelte) | `http svelte-static /` "Svelte app"; `http svelte-static /build/bundle.js` |
| 63 | `sveltekit-static` | static | static | — | — | [deploy-sveltekit](https://render.com/docs/deploy-sveltekit) | `http sveltekit-static /` `id="svelte"`; `http sveltekit-static /about` |
| 64 | `sveltekit` | node | web | default | — | [deploy-sveltekit](https://render.com/docs/deploy-sveltekit) | `http sveltekit /` "SvelteKit app"; `http sveltekit /sverdle` "Sverdle" |
| 65 | `tanstack-start` | node | web | free | — | README | `http tanstack-start /health` `{"status":"ok"}`; `http tanstack-start /` "TanStack Start on Render"; `http tanstack-start /about` "How it works" |
| 66 | `temporal` | docker, go | pserv ×6, web, worker (from `render-examples/sample-temporal-app`), env group | Starter ×8 | Postgres (basic-256mb), disk 10 GB | [deploy-temporal](https://render.com/docs/deploy-temporal) | `http app-workflow-trigger /` "OK!"; `peer temporal-ui 8088` "200 OK"; `peer temporal-elasticsearch 9200` "missing authentication credentials"; `addr temporal-frontend 7233` (gRPC, which the peer cannot open); `http app-workflow-trigger /trigger-workflow` "is processing."; `log app-worker` "Depositing $54.990002 into account 002-002" |
| 67 | `vibe-code-demo-apps` | static | static ×11 (each in its own project) | — | — | README | `http <app> /` for each of the 11, expecting its `<title>` ("Stillwood", "Coastal-Modern Interiors", … "Synthwave Collective") |
| 68 | `wikijs` | image | web | standard | Postgres (basic-256mb) | README | `http wikijs /` "Wiki.js Setup" |
| 69 | `wrapped-for-linkedin` | static | static (in a project) | — | — | README | read at `881cf10db6` (2026-12-10), after `a23b5a6dfe` removed the screenshot service: `http wrappedforlinkedin /` "Wrapped for LinkedIn"; `http wrappedforlinkedin /deep/link` "Wrapped for LinkedIn" (the SPA rewrite); `http wrappedforlinkedin /demo-data/linkedin-demo.xlsx` `[Content_Types].xml` (the README's demo data: the file itself, not the `/*` rewrite's `index.html`); `header wrappedforlinkedin / Content-Security-Policy` "connect-src 'self'" (the headers rule that keeps the analytics file in the browser) |
| 70 | `blinko` | docker | web (in a project) | standard | Postgres (basic-256mb), disk 2 GB | README | `http blinko /health` `{"status":"ok"}` (README step 5) |
| 71 | `dify-render-template` | image | web ×2, worker, Key Value, `initialDeployHook` (in a project) | standard ×2, starter ×2 | Postgres (basic-256mb), disk 10 GB | README | `http dify-api /health` `"status": "ok"`; `http dify-api /console/api/setup` `not_started` (what the install page reads, once migrations ran); `http dify-web /install` "Dify" (`/` redirects to `/apps`); `log dify-worker` "ready." (Celery) |
| 72 | `evolution-api` | docker (from `evolution-foundation/evolution-api`) | web (in a project) | starter | Postgres (basic-256mb), disk 1 GB | README | `http evolution-api /` "Welcome to the Evolution API, it is working!" and `"clientName":"evolution_render"`; `http evolution-api /manager/` "&lt;title&gt;Evolution Manager&lt;/title&gt;" |
| 73 | `flowise-render-template` | image | web | standard | disk 5 GB | README | `http flowise /api/v1/ping` "pong" (the health check path); `http flowise /` "&lt;title&gt;Flowise" |
| 74 | `flowise-render-template-postgres` | image | web (in a project) | standard | Postgres (basic-256mb), disk 2 GB | README | the same as row 73 |
| 75 | `forem` | docker | web, worker, pserv ×2 (`redis` from `render-examples/redis`), env group | standard ×3, default | Postgres (basic-256mb), disk 10 GB ×3 | [deploy-forem](https://render.com/docs/deploy-forem) | `http forem /` "Forem on Render" (its `COMMUNITY_NAME`); `peer redis redis:10000` "PONG"; `peer elasticsearch 9200` "You Know, for Search" |
| 76 | `fusion` | image | web (in a project) | starter | disk 1 GB | README | `http fusion /api/oidc/enabled` `{"data":{"enabled":false}}` (the health check path); `http fusion /` "&lt;title&gt;Fusion&lt;/title&gt;" |
| 77 | `imessage-codex-agent-render-template` | node | web, pre-deploy (in a project) | starter | Postgres 18 (basic-256mb, 15 GB), disk 1 GB | README | `http imessage-codex-agent /healthz` `{"status":"ok"}`; `http imessage-codex-agent /agent/dashboard` "&lt;title&gt;iMessage Agent&lt;/title&gt;" (`/` redirects there); `status imessage-codex-agent /readyz 503` `"ready":false` (the README's "`/readyz` 503 until dashboard setup finishes") |
| 78 | `infisical` | image | web, Key Value (in a project) | standard, starter | Postgres (basic-256mb) | README | `http infisical /api/status` `"message":"Ok"`; `http infisical /` "Infisical&lt;/title&gt;" |
| 79 | `langflow` | image | web (in a project) | standard | Postgres (basic-256mb), disk 5 GB | README | `http langflow /health_check` `"db":"ok"`; `http langflow /` "&lt;title&gt;Langflow&lt;/title&gt;" |
| 80 | `nofx-render-template` | image | pserv, web (in a project) | starter ×2 | disk 5 GB | README | `http nofx-web /health` "OK"; `http nofx-web /api/health` `"status":"ok"` (`nofx-web`'s nginx proxies `/api/` to the private service by its name, `http://nofx:8080`) |
| 81 | `playwright-mcp-render` | docker | web | standard | — | README | `log playwright-mcp` "Bearer-token gate listening on 0.0.0.0:10000" (the README's line for "reachable"); `status playwright-mcp /mcp 401` (a request without the generated `MCP_TOKEN`) |
| 82 | `pocket-id` | image | web (in a project) | starter | Postgres (basic-256mb), disk 1 GB | README | `http pocket-id /healthz`; `http pocket-id /.well-known/openid-configuration` `"issuer":"https://` (its `APP_URL` is the service's `RENDER_EXTERNAL_URL`) |
| 83 | `rss-bridge` | image | web (in a project) | starter | — | README | `status rss-bridge / 401` "Authentication with token required" (the README: every URL needs the generated token, so the service has no health check path) |
| 84 | `vane` | docker | web (in a project) | standard | disk 1 GB | README | `http vane /` "Vane - Direct your curiosity" |
| 85 | `web-check-render-template` | image | web | standard | — | README | `http web-check /check` "&lt;title&gt;Web Check&lt;/title&gt;" (`lissy93/web-check:2.1.10` redirects `/` there); `log web-check` "Web-Check is up and running" |
| 86 | `registreasy` | image | web, env group (in a project) | starter | disk 20 GB | README | the default, every web service answers 2xx on `/` (the README's sign-in page), which is what the weekly run ran |

## Results

### Rows 1–20 (w6/m644)

Run between 04:22 and 06:03 UTC on pin `2bd6e1f415d3`. **12 of the 20 went live unchanged and passed their checks.** Four failed for a cause bex has to fix, each filed. Four failed for a cause that fails on Render too, with the evidence below. All four bex failures now run on rerun — `pg_pinecone_render` ([w6/183](#the-pg_pinecone_render-rerun-w6183)), `minio` + `wordpress` ([w6/m716](#the-non-root-disk-reruns-w6m716)), and `umami` ([w6/184](#the-datastore-wait-reruns-w6184)) — so 16 of the 20 now run.

Each template ran once to its outcome. A rerun replaced the first run where the failure was the run's own, not the template's. That happened in four cases:

- Three runs (`fastapi`, `go-web-server`, `rails-7`) broke when the script file changed under them mid-run. `run.sh` now runs a copy.
- `rails-7` went live, but its check fetched the database that shares the service's name. The script now looks up services only.
- `django`, `n8n` and `postgrest` were refused at the plan while another QA session's free Postgres was in `bex-canary`. Render also allows one free database per workspace.
- Seventeen creates of six templates were refused with `503` "GitHub is rate-limiting bex" between 04:51:53 and 05:11:41 UTC ([w6/185](../../.pm/w6/done/185.md)), and were retried until the hour's budget reset.

The `umami`, `django`, `celery`, `minio` and `wordpress` failures were rerun with `--keep` to read their logs, and those fixtures were then deleted by ID.

| # | Template | Outcome | Failing stage | Item or evidence |
| --- | --- | --- | --- | --- |
| 1 | `express-hello-world` | live | — | — |
| 2 | `fastapi` | live | — | — |
| 3 | `go-web-server` | live | — | — |
| 4 | `django` | failed, Render too | build | `migrate` dies on `psycopg2/_psycopg…so: undefined symbol: _PyInterpreterState_Get`: the file pins `psycopg2-binary==2.9.9`, which cannot run on Python 3.14. Render's default for a new service is 3.14.10 ([python-version](https://render.com/docs/python-version)), and the template's open PR #15 (by Render, 2026-03-24) is "Switching to psycopg v3 to be compatible with Python 3.14". |
| 5 | `rails-7` | live | — | — |
| 6 | `sidekiq` | failed, Render too | deploy | `sinatra-web` listens on `127.0.0.1:10000` and `[::1]:10000` only, and the deploy times out at the 15-minute budget. Sinatra 3.2 binds `localhost` unless `APP_ENV` or `RACK_ENV` names another environment (`sinatra/base.rb`), and Render's Ruby defaults set `RAILS_ENV` but neither of those ([environment-variables](https://render.com/docs/environment-variables)), as w9/133 found. The template's PR #15 reports a passing Render run on 2026-11-20; nothing in Render's documentation explains how, so this row stands on the documentation until someone can repeat that run on render.com. |
| 7 | `celery` | failed, Render too | deploy | `gunicorn==20.1.0` imports `pkg_resources`, which a Python 3.14 virtual environment does not have, and `celery==5.2.6` does not import on Python 3.13 or later either: the template's open issue #25 ("Celery version needs to be upgraded", 2025-10-19). |
| 8 | `ioredis` | live | — | — |
| 9 | `webhook-playground` | live | — | the pre-deploy migration ran, and a triggered cron run ended `successful` |
| 10 | `clickhouse` | live | — | internal address `clickhouse-<suffix>:8123` |
| 11 | `pg_pinecone_render` | live on rerun | — | [w6/183](../../.pm/w6/done/183.md): this run failed at the plan with `spec.startCommand: Too long: may not be more than 4096 bytes` for a 4,717-byte `dockerCommand`; the [rerun](#the-pg_pinecone_render-rerun-w6183) on pin `11695fb886cb`, after the fix, went live |
| 12 | `n8n` | live | — | — |
| 13 | `umami` | live on rerun | — | [w6/184](../../.pm/w6/done/184.md): this run failed on deploy because the web service started before its Postgres was available (`Can't reach database server`); the [rerun](#the-datastore-wait-reruns-w6184) on pin `16206ec48ba7`, after the fix, went live on its first deploy and passed `/api/heartbeat` and the README's first login |
| 14 | `bun-docker` | live | — | — |
| 15 | `strapi-sqlite` | live | — | built on `NODE_VERSION=~16.13.0` |
| 16 | `redwoodjs` | failed, Render too | deploy | `redwoodjs-api` exits with `Unknown binaryTarget debian-openssl-3.0.x`: Redwood 0.33's Prisma (the repository's last commit is from 2021-06-10) predates OpenSSL 3, and Render's native runtimes run Debian 12 with OpenSSL 3 ([native-runtimes](https://render.com/docs/native-runtimes)). |
| 17 | `vuepress` | live | — | — |
| 18 | `postgrest` | live | — | — |
| 19 | `minio` | live on rerun | — | [w6/186](../../.pm/w6/done/186.md) / [w6/m716](../../.pm/w6/done/m716/README.md): this run failed on deploy because the Chainguard image runs as user `65532` and could not create `/data/.minio.sys` on its disk; the [rerun](#the-non-root-disk-reruns-w6m716) on pin `2b53f15d5bfa`, after the fix, went live |
| 20 | `wordpress` | live on rerun | — | [w6/186](../../.pm/w6/done/186.md) / [w6/m716](../../.pm/w6/done/m716/README.md): this run failed on deploy because the image runs as `www-data` and its entrypoint's `tar` into `/var/www/html` got permission denied; the [rerun](#the-non-root-disk-reruns-w6m716) on pin `2b53f15d5bfa`, after the fix, went live |

**Seen across templates:** creating a Blueprint from a public repository reads GitHub anonymously, on a 60-an-hour budget that every workspace shares. After about 25 creates in 35 minutes, every create answered `503` for the next 20 minutes ([w6/185](../../.pm/w6/done/185.md)). One create at that moment answered `400` "bex's GitHub app is not authorized to read this repository" for a public repository that the next create read.

### Rows 21–69 and the `clickhouse` rerun (w6/m653)

Run between 09:17 and 13:48 UTC on pin `9b91284a4a2e`. **34 of the 49 went live unchanged and passed their checks, so 46 of the 69 run on bex** (55 of 69 after the `pg_pinecone_render`, non-root disk, datastore-wait and `fromService` service-wait reruns below — all 9 bex-side failures now run on rerun, leaving only the 14 Render-too failures). Fifteen failed. Five failed for a cause bex has to fix, each with its item, and ten for a cause that fails on Render too, with the evidence below.

- **Pacing:** w6/185 was still open, so creates were paced at no more than 18 an hour (two or three runs at a time, at least 150 seconds apart), and the last seven at no more than 8 an hour. GitHub still refused some: three creates answered `400` "bex's GitHub app is not authorized to read this repository" for a public repository (`matomo` at 10:03, `render-tanstack-demo` at 12:09 and `retool` at 12:15). That is w6/185's misread secondary limit. Each was run again later.
- **The peer:** `clickhouse` was run again with `peer clickhouse 8123 Ok.` and went live, and its peer was deleted with it. A second run added `peer clickhouse 9999`, a port nothing listens on, and failed at `check` with "the peer never read an answer from clickhouse-…:9999; its last line: peer clickhouse-…:9999 got no answer". The peer check passed for every private service whose template reached the check stage: MySQL (`mysql`, and `ghost`'s), MongoDB, Redis on port 10000 (`redis`, and `redash`'s), ParadeDB's Postgres and ClickHouse.
- **Reruns for the run's own faults:**
  - `remix-postgres` was refused at the plan while another QA session's free Postgres was in `bex-canary`, and was run again once it had gone.
  - `redash`'s first run looked for the Redash 10 log lines "Starting RQ scheduler...", which `redash/redash:latest` (still Redash 8, on Celery) never prints. The table now has Redash 8's lines.
  - `wrapped-for-linkedin`'s first run could not find `wrapped-for-linkedin-screenshots`, because the Blueprint lists it under a shortened slug ([w6/190](../../.pm/w6/done/190.md)). The script now also matches a service's own name.
- **Failures kept for triage:** every failed run kept its resources (`--keep`), and they were deleted by ID once their logs were read.

| # | Template | Outcome | Failing stage | Item or evidence |
| --- | --- | --- | --- | --- |
| 21 | `ackee` | failed, Render too | deploy | `electerious/ackee:latest` (3.7.1, 2026-10-23) ships MongoDB's Node driver 7.7, which refuses the template's `mongo:4.2`: `MongooseServerSelectionError: Server at ackee-mongodb:27017 reports maximum wire version 8, but this version of the Node.js Driver requires at least 9 (MongoDB 4.4)`. The driver dropped MongoDB 4.2 in v7.6.0 (2026-08-21), and render-examples/mongodb#3 (open, 2025-12-29) says the image "is very out of date". |
| 22 | `adminer` | live | — | — |
| 23 | `astro-ssr` | live | — | — |
| 24 | `blitzjs` | failed, Render too | build | On bex the build stops at `blitz: command not found` (exit 127): bex does not put `node_modules/.bin` on `PATH`, which Render's `deploy-blitz` guide relies on ([w6/187](../../.pm/w6/done/187.md), to confirm against Render). With the binary on `PATH`, the same build on `node:24.22.1-bookworm` (Render's default Node on Debian 12) stops at `blitz prisma generate` with `Unknown binaryTarget debian-openssl-3.0.x`: Prisma 2.27 predates OpenSSL 3, as with `redwoodjs` (row 16). |
| 25 | `crawl4ai-url-to-markdown` | live | — | the README's `POST /crawl` of `https://example.com` answered "Example Domain" |
| 26 | `elasticsearch` | live on rerun | — | [w6/186](../../.pm/w6/done/186.md) / [w6/m716](../../.pm/w6/done/m716/README.md): this run failed on deploy because the image runs as `1000:0` (`AccessDeniedException[/usr/share/elasticsearch/data/nodes]`); the [rerun](#the-non-root-disk-reruns-w6m716) on pin `2b53f15d5bfa`, after the fix, went live |
| 27 | `elysiajs-hello-world` | live | — | — |
| 28 | `fastapi-uv` | live | — | — |
| 29 | `fastify-hello-world` | live | — | — |
| 30 | `ghost` | live | — | its MySQL (from `render-examples/mysql`) answered the peer with its 8.0.24 greeting |
| 31 | `gitpod-openvscode-server` | failed, Render too | deploy | The template's Dockerfile switches to `USER vscode-server`, which `gitpod/openvscode-server:latest` no longer has, so the container never starts. Locally, `docker run` of the built image answers `unable to find user vscode-server: no matching entries in passwd file`. bex reported `rollout did not become healthy within the progress deadline`. The template's issue #2 "Not working" has been open since 2022-07-24. |
| 32 | `hasura-graphql-metadata-db-only` | live | — | — |
| 33 | `hasura-graphql` | live | — | — |
| 34 | `langfuse4-template` | live on rerun | — | [w6/184](../../.pm/w6/done/184.md) + [w6/189](../../.pm/w6/done/189.md): originally failed on deploy while its Postgres was provisioning (`P1001: Can't reach database server`), and on the w6/184 rerun cleared Postgres and failed on ClickHouse port 9000 before `langfuse-clickhouse` was up; the [rerun](#the-service-wait-reruns-w6189) on pin `1f9f8125e197`, after the `fromService` wait fix, went live on its first deploy and passed `/api/public/health`, MinIO, worker log, and ClickHouse peer checks |
| 35 | `matomo` | failed, Render too | deploy | The Blueprint's `healthCheckPath: /matomo.php` answers `503` "As Matomo is not installed yet, the Tracking API cannot proceed." on a fresh `matomo:apache` (Matomo 6.0.0, 2026-11-23), reproduced locally. So the first deploy's health check cannot pass until someone runs the installer. Matomo 5.5 answered `200` there. |
| 36 | `mattermost` | failed, Render too | build | `mattermost-minio` is `FROM minio/minio`, which Docker Hub no longer serves: the repository page answers `404` and an anonymous pull answers `pull access denied, repository does not exist` (2026-11-26) |
| 37 | `mcp-server-python` | failed, Render too | deploy | `requirements.txt` does not pin `mcp`, so pip installs `mcp` 2.3.0 (2026-10-02) on any platform. Its `from mcp.server.fastmcp import FastMCP` then raises `ModuleNotFoundError: … This is mcp 2.x, where FastMCP was renamed to MCPServer`. |
| 38 | `mcp-server-typescript` | live | — | — |
| 39 | `metabase` | live | — | — |
| 40 | `mongodb` | live | — | the peer's `isMaster` read `maxWireVersion` |
| 41 | `multi-environments-blueprint` | live | — | both environments answered with their `NODE_ENV`, and a triggered `nightly-jobs` run ended `successful` and logged its line |
| 42 | `mysql` | live | — | the peer read the `mysql_native_password` greeting |
| 43 | `nextjs-hello-world` | live | — | — |
| 44 | `nuxtjs-hello-world` | failed, Render too | check | `package.json` asks for `nuxt: latest` with no lockfile, so the build gets Nuxt 4.7.0 (2026-11-23) for Nuxt 2 code. Every page answers `500` with `ReferenceError: __VUE_OPTIONS_API__ is not defined`, reproduced locally on `node:24.22.1-bookworm`. |
| 45 | `paradedb` | live | — | the peer's SSLRequest read `N` |
| 46 | `patient-api` | live | — | its Docker build ran `prisma migrate dev` against the database |
| 47 | `pocketbase` | live | — | the app log showed the README's first-run `/_/#/pbinstall/` link |
| 48 | `postgresql-missing-trigger-index` | live | — | the database reached `available` |
| 49 | `prometheus` | live on rerun | — | [w6/186](../../.pm/w6/done/186.md) / [w6/m716](../../.pm/w6/done/m716/README.md): this run failed on deploy because the image runs as `nobody` (`Failed to create directory for logging active queries` on `/var/data/prometheus`); the [rerun](#the-non-root-disk-reruns-w6m716) on pin `2b53f15d5bfa`, after the fix, went live |
| 50 | `python-memray-profiling` | live | — | — |
| 51 | `python-poetry` | live | — | — |
| 52 | `questdb` | failed, Render too | check | The service names no plan, so it runs on Starter (512 MB), Render's default for a Blueprint service. There `questdb/questdb:latest` (10.2.0) exits 55 at boot with `OutOfMemoryError: Java heap space`, also locally under `docker run -m 512m`. The deploy went live on its open port 9003 before the first crash, and the edge then answered `503`. |
| 53 | `rabbitmq` | live on rerun | — | [w6/186](../../.pm/w6/done/186.md) / [w6/m716](../../.pm/w6/done/m716/README.md): this run failed on deploy because the image runs as `rabbitmq` ("Ra could not create its data directory" at `/var/lib/rabbitmq/mnesia`); the [rerun](#the-non-root-disk-reruns-w6m716) on pin `2b53f15d5bfa`, after the fix, went live |
| 54 | `rails-6` | live | — | — |
| 55 | `redash` | live | — | the peer's `PING` to `redash-redis:10000` read `PONG`. Originally the readers' first deploys ran with an empty `REDIS_HOSTPORT` until the port was detected ([w6/188](../../.pm/w6/done/188.md)); on the [rerun](#the-redash-first-deploy-hostport-rerun-w6188) on pin `1f9f8125e197`, all three readers started with `REDIS_HOSTPORT=redash-redis-<suffix>:10000` on their single first deploy with no `None:6379` or `localhost:6379` lines. The web service and workers still need the README's `render-redash create_db` step. |
| 56 | `redis` | live | — | the peer's `PING` to port 10000 read `PONG` |
| 57 | `remix-postgres` | failed, Render too | deploy | `Unknown binaryTarget debian-openssl-3.0.x`: the lockfile's Prisma 3.11.1 predates OpenSSL 3 support (3.13.0), as with `redwoodjs` (row 16) |
| 58 | `render-tanstack-demo` | live | — | the SPA rewrite served `/deep/link` |
| 59 | `retool` | failed, Render too | check | `tryretool/backend:latest` exits at boot with `Failed to start up due to configuration issues. Errors: BASE_DOMAIN environment variable is required for security reasons`, and the Blueprint sets no `BASE_DOMAIN`. Its Render guide also needs a license key, which the file ships as `EXPIRED-LICENSE-KEY-TRIAL`. The deploy went live on an open port before the first exit, and the edge then answered `503`. |
| 60 | `shynet` | live | — | — |
| 61 | `strapi-postgres` | live | — | — |
| 62 | `svelte` | live | — | — |
| 63 | `sveltekit-static` | live | — | — |
| 64 | `sveltekit` | live | — | — |
| 65 | `tanstack-start` | live | — | — |
| 66 | `temporal` | live on rerun | — | [w6/189](../../.pm/w6/done/189.md) + [w6/186](../../.pm/w6/done/186.md) / [w6/m716](../../.pm/w6/done/m716/README.md): originally `temporal-worker` started before `temporal-frontend`'s auto-setup created the schema (`relation "schema_version" does not exist`) and `temporal-elasticsearch` failed on its disk; the [rerun](#the-service-wait-reruns-w6189) on pin `1f9f8125e197`, after both fixes, brought all 10 resources live on their first deploys and passed all six checks (including `/trigger-workflow` and `app-worker`'s deposit log) |
| 67 | `vibe-code-demo-apps` | live | — | all 11 static sites, each in its own project |
| 68 | `wikijs` | live | — | — |
| 69 | `wrapped-for-linkedin` | live | — | the template's 2026 edition (`a23b5a6dfe`, 2026-12-07) deleted `wrapped-for-linkedin-screenshots`, so the weekly run failed looking for it (issue #388); rerun 2026-12-10 on pin `f1bb378f3af3` at template `881cf10db6` with the static site's checks: live, the demo file and the `Content-Security-Policy` header included, and cleanup deleted the Blueprint, the site and its project; dispatched run `48640880086` passed and closed #388 ([w22/064](../../.pm/w22/done/064.md)) |

**Seen across templates:**

- All ten Render-too failures are templates that went stale: images whose `latest` tag moved on (`ackee`, `gitpod-openvscode-server`, `matomo`, `questdb`, `retool`), an image Docker Hub stopped serving (`mattermost`), unpinned dependencies that now resolve to new majors (`mcp-server-python`, `nuxtjs-hello-world`), and a Prisma older than OpenSSL 3 (`blitzjs`, `remix-postgres`).
- The five bex failures have three causes, all filed before this run except one. A non-root image cannot write its disk (w6/186: `elasticsearch`, `prometheus`, `rabbitmq`, and `temporal-elasticsearch`). An image service starts before its database is available (w6/184: `langfuse4-template`). A service starts before another service it reads is up (w6/189: `temporal`).
- Creating a Blueprint from a public repository still reads GitHub anonymously ([w6/185](../../.pm/w6/done/185.md)). At no more than 18 creates an hour, no create answered `503`, but three answered `400` "not authorized" for a public repository.

The deploy-detail lines above come from each failed release's `deploy_ended` `failureReason` or its first log line that reads like an error. The ids and `onbex.co` hostnames they name were hashed with `scripts/lib/public_log.py`.

### The `pg_pinecone_render` rerun (w6/183)

Run from 15:44 to 15:46 UTC on pin `11695fb886cb`, the first production pin carrying `1feaeeeaea`, which removed the App CRD's 4096-byte cap on commands. **`pg_pinecone_render` went live unchanged and passed its check.** Validate and the plan accepted its 4,717-byte `dockerCommand`, the private service came up with its 1 GB disk, and the peer read Postgres's answer to its SSLRequest on `pg-pinecone:5432`. With it, 47 of the 69 templates run on bex. The run deleted its Blueprint, the service and the peer, and a listing of `bex-canary` afterwards showed none of them and no disk.

### The non-root disk reruns (w6/m716)

Run between 14:39 and 14:55 UTC on 2026-11-29 on pin `2b53f15d5bfa` (`48571bdd9c`), which carries `8429bbcbe5` (non-root disk mount-root initialization via `bex-disk-chown`, [ADR082 § D3](../ADR082-persistent-disks.md#d3--mechanism-deployment--operator-managed-pvc-recreate-strategy)). **All five non-root disk templates went live unchanged in `bex-canary` and passed every documented check**, bringing the no-value corpus to **52 of 69** running on bex:

- `minio live - 2 resource(s) up and every check passed` (`cgr.dev/chainguard/minio`, bare numeric `65532` with no shell; `/minio/health/live` + console; deleted Blueprint + 2 resources)
- `wordpress live - 2 resource(s) up and every check passed` (`www-data:www-data`; `/wp-admin/install.php` + `mysql-wordpress`; first attempt stopped with a transient `exit 5` during deploy polling and cleaned up; rerun went live and deleted Blueprint + 2 resources)
- `elasticsearch live - 1 resource(s) up and every check passed` (`1000:0` private service; peer on `9200` read "You Know, for Search"; deleted Blueprint + service + peer)
- `prometheus live - 1 resource(s) up and every check passed` (`nobody`; `/graph`, `/-/healthy`, and `/api/v1/query?query=prometheus_http_requests_total`; deleted Blueprint + 1 resource)
- `rabbitmq live - 1 resource(s) up and every check passed` (`rabbitmq:rabbitmq`; `/` read "RabbitMQ Management"; deleted Blueprint + 1 resource)

`temporal` was not rerun because [w6/189](../../.pm/w6/done/189.md) was still open; its `temporal-elasticsearch` disk failure is covered by `elasticsearch` above (and `temporal` later went live in [the service-wait reruns](#the-service-wait-reruns-w6189)). A live Render parity check on a Starter web service running `docker.io/prom/prometheus:v2.52.0` with a 1 GB disk confirmed zero `disk-chown` or mount-root lines in build/app logs, only standard Render `deploy_started`/`deploy_ended` events, and identical unchanged Render disk fields across REST (`GET /v1/disks/{id}`), GraphQL (`disks`), MCP (`get_disk`/`list_disks`, shared `DiskView`), and the dashboard Disk tab. Every resource was deleted (`404`) and a listing of `bex-canary` afterwards showed none of the run's Blueprints, services, peers, or disks.

### The datastore-wait reruns (w6/184)

Run between 21:54 and 22:16 UTC on 2026-11-29 on pin `16206ec48ba7` (`ac1f17281c`), which carries `8efd294b9e` (operator `ReasonDatastorePending` deploy gate holding a service's release until creating Postgres and Key Value datastores it references are Ready, with `DeployQueued` projection and wait-line log narration in `bex-api`).

- `umami live - 4 resource(s) up and every check passed` (21:54:14Z–22:12:02Z): went live unchanged on its first deploy, passed `/api/heartbeat` and `/api/auth/login` (`admin`/`umami` → `token`), and deleted its Blueprint, 4 resources and 1 project (`404`). This brings the no-value corpus to **53 of 69** running on bex (and all four m644 bex-side failures now run on rerun: **16 of 20**).
- `langfuse4-template failed deploy langfuse (update_failed)` (22:12:16Z–22:16:32Z): cleared the Postgres wait (no `P1001: Can't reach database server`) and failed on ClickHouse migrations (`dial tcp ip#467514:9000: connect: connection refused` against `fromService: langfuse-clickhouse`), which belonged to [w6/189](../../.pm/w6/done/189.md); deleted its Blueprint, 6 resources and 1 project (`404`).

A listing of `bex-canary` afterwards showed none of the run's Blueprints, services, datastores or projects; the disposable API key was revoked (`204`) and the QA session logged out.

### The `redash` first-deploy `hostport` rerun (w6/188)

Run on 2026-11-30 between 03:46 and 04:02 UTC on pin `1f9f8125e197` (`5c6ba01912`), which carries `b7a844bd59` (`serviceRefPort` resolving an unpromoted image-port `fromService` `port`/`hostport` reference to Render's default `10000` on first apply and guarding `ServiceRefPropagator` against unpromoted `ImageNetwork` candidates).

- First attempt (`03:46:01Z`–`03:55:26Z`): all four services reached `live` on their single first deploy (`REDIS_HOSTPORT=redash-redis-<suffix>:10000` from the first observation on `redash`, `redash-scheduler`, and `redash-worker`, never flapping when `redash-redis`'s unpromoted `ImageNetwork` briefly read `6379`, and zero `envUpdated` redeploys), `redash-scheduler` and `redash-worker` logged `Connected to redis://redash-redis-<suffix>:10000/0`, `redash` answered `GET /ping 200`, and zero `None:6379` or `localhost:6379` lines appeared; the peer worker emitted no log within the 300 s check window and the script cleaned up cleanly (`deleted the Blueprint and 8 resource(s)`).
- Rerun (`03:56:43Z`–`04:02:04Z`): `redash live - 7 resource(s) up and every check passed` (`cleanup: ok, deleted the Blueprint and 8 resource(s)`). Each service ran exactly one deploy (`status: live`, zero `envUpdated` redeploys), `REDIS_HOSTPORT` read `redash-redis-<suffix>:10000` from the start on all three readers, `redash-scheduler` and `redash-worker` logged `transport: redis://redash-redis-<suffix>:10000/0` and `Connected to redis://redash-redis-<suffix>:10000/0`, `redash` answered `GET /ping 200`, the peer logged `peer redash-redis-<suffix>:10000 answered: +PONG`, and zero `None:6379` or `localhost:6379` lines appeared in any service's first-deploy logs.

A listing of `bex-canary` afterwards showed no `redash` Blueprints, services, datastores, or env groups; the disposable API key was revoked (`204`) and the QA session logged out.

### The service-wait reruns (w6/189)

Run on 2026-11-30 between 04:08 and 05:19 UTC on pin `1f9f8125e197` (`5c6ba01912`), which carries `b9101ba1f4` (Blueprint `app.bex.co/wait-for-services` stamping for acyclic same-sync `fromService` dependencies, operator build and pre-dispatch service wait gates, `ReasonServicePending` projection/log narration in `bex-api`, and dashboard deploy locales). **Both remaining no-value templates went live unchanged on their first deploys and passed every check, bringing the no-value corpus to 55 of 69 running on bex** (all 9 bex-side failures now run on rerun; the other 14 fail on Render too):

- `langfuse4-template live - 6 resource(s) up and every check passed` (`04:24:02Z`–`04:27:36Z`): waited on both its Postgres and `langfuse-clickhouse` (`fromService`), went live on its first deploy, passed `http langfuse /api/public/health` (`"status":"OK"`), `http langfuse-minio /minio/health/live`, `log langfuse-worker` (`Listening: http://`), and `peer langfuse-clickhouse 8123/ping` (`Ok.`), and deleted its Blueprint, 7 resources (including peer) and 1 project (`404`).
- `temporal live - 10 resource(s) up and every check passed` (`05:07:38Z`–`05:19:37Z`): `temporal-elasticsearch` went live first (with w6/m716 non-root disk init), `temporal-frontend` created the schema and went live, `temporal-ui`, `temporal-history` and `temporal-matching` waited for `temporal-frontend`, and `temporal-worker` waited for `temporal-history` and `temporal-frontend` — all 10 resources reached `live`/`available` on their single first deploys, every check passed (`http app-workflow-trigger /` `"OK!"`, `peer temporal-ui 8088` `"200 OK"`, `peer temporal-elasticsearch 9200` `"missing authentication credentials"`, `addr temporal-frontend 7233`, `http app-workflow-trigger /trigger-workflow` `"is processing."`, and `log app-worker` `"Depositing $54.990002 into account 002-002"`), and the run deleted its Blueprint and 11 resources (`404`). Reaching `temporal`'s `check` stage for the first time surfaced two harness fixes in `scripts/render-examples-live.sh` (covered in `scripts/render-examples-live.test.sh`): keeping busybox `nc`'s stdin open briefly (`{ printf "$3"; sleep 2; } | nc …`) so `allowHalfOpen: false` Node/Koa servers (`temporal-ui`) reply instead of dropping the socket on immediate FIN, and checking `serviceDetails.openPorts` in `addr` for multi-port private services (`temporal-frontend` publishes `[6933, 7233]`, so its primary `url` port is `6933`).

A listing of `bex-canary` afterwards showed none of the run's Blueprints, services, datastores, env groups or projects; the disposable API key was revoked (`204`) and the QA session logged out.

### Results for rows 70–86 (w22/m961)

Run between 22:56 and 23:32 UTC on 2026-12-10 on pin `f1bb378f3af3` (`452a68bef8`). Row 86, `registreasy`, is the weekly run's. **12 of the 17 went live unchanged and passed every check, so 67 of the 86 templates that need no values run on bex.** The other five failed for a cause that fails on Render too, with the evidence below. The round found no bex gap and filed no item. bex accepted and created all 16, including the 15 that declare `previews.generation: off`. These are the first deploys behind [w8-routine/203](../../.pm/w8-routine/done/203.md)'s fix.

- **Pacing:** at most three runs at a time (`xargs -P 3`), so no more than three builds were in flight in the shared `bex-canary`, on a Thursday, clear of the weekly run (Mondays 07:13 UTC). No create was refused.
- **A two-second blip stopped nine runs.** Between 22:58:31 and 22:58:33 UTC, `api.bex.co` answered requests with a body that was not JSON. The script read every answer through `jq` under `set -e`, so `jq`'s exit 5 ended the run before a result: "the run stopped before a result (exit 5)".
  - Seven runs (`blinko`, `evolution-api`, `flowise-render-template-postgres`, `infisical`, `langflow`, `playwright-mcp-render`, `vane`) were at `validate` and had created nothing.
  - `forem` and `imessage-codex-agent-render-template` were polling their deploys. Their resources were deleted by ID (`404`).
  - The script now reads an answer that is not JSON as empty, so the caller polls again (`body()`, tested by the `blip` case in `render-examples-live.test.sh`). The nine ran again between 23:09 and 23:32 UTC with the fixed script, and the table gives those runs.
- **Triage:** each run used `--keep`. A failed run's logs and events were read through `GET /v1/logs` and `GET /v1/services/{id}/events`. Its Blueprint, services, Postgres, env group and project were then deleted by ID (`404`).

| # | Template | Outcome | Failing stage | Item or evidence |
| --- | --- | --- | --- | --- |
| 70 | `blinko` | live | — | — |
| 71 | `dify-render-template` | live | — | — |
| 72 | `evolution-api` | live | — | — |
| 73 | `flowise-render-template` | failed, Render too | deploy | "Error: EACCES: permission denied, mkdir '/root/.flowise/storage'". The file deploys `docker.io/flowiseai/flowise:latest` with its disk at `/root/.flowise`. Since Flowise 3.1.4 ([FlowiseAI/Flowise#6665](https://github.com/FlowiseAI/Flowise/pull/6665), 2026-07-27) the image runs as `USER node`, and its `/root` is `0700 root:root`, so `node` cannot reach any path under `/root`, whoever owns the disk. [FlowiseAI/Flowise#6691](https://github.com/FlowiseAI/Flowise/issues/6691) (2026-07-30) reports the same error on plain Docker after an upgrade from 3.1.3. Render runs an image as its `USER`: [docker-secrets](https://render.com/docs/docker-secrets#accessing-secret-files-at-runtime) tells a non-root user to join group `1000`. The template dates from 2026-05-19, when the image ran as root. |
| 74 | `flowise-render-template-postgres` | failed, Render too | deploy | the same error and cause as row 73: the same image, with its disk at `/root/.flowise` |
| 75 | `forem` | failed, Render too | deploy | `forem` exits at start with "APP_DOMAIN is unset and required. Set RENDER_FOREM_SKIP_CHECK_ENV_VARS=1 to skip this check." `APP_DOMAIN` is a `sync: false` key of the `rails` env group, which the Deploy button neither asks for nor creates ([w8-routine/293](../../.pm/w8-routine/done/293.md)). The README's "Configure the environment" step comes after the Deploy button and sets it once the web service exists. `redis` and `elasticsearch` went live. `sidekiq` read `live` and then restarted on the same exit, as a Render worker whose command crashes does ([w32/086](../../.pm/w32/done/086.md)). |
| 76 | `fusion` | live | — | — |
| 77 | `imessage-codex-agent-render-template` | live | — | — |
| 78 | `infisical` | live | — | — |
| 79 | `langflow` | live | — | — |
| 80 | `nofx-render-template` | failed, Render too | deploy | The private service `nofx` stops at "[FATA] nofx/main.go:52 ❌ Failed to initialize encryption service: …RSA_PRIVATE_KEY not set". The file deploys the unpinned `ghcr.io/nofxaios/nofx/nofx-backend:latest`, whose `crypto/crypto.go` (`loadRSAPrivateKeyFromEnv`) requires `RSA_PRIVATE_KEY`. Upstream's `install.sh` generates it into `.env` with `openssl genrsa`, and the Blueprint neither declares nor generates it. `nofx-web` went live; its nginx resolves the private service by its name, `nofx`. |
| 81 | `playwright-mcp-render` | live | — | — |
| 82 | `pocket-id` | live | — | — |
| 83 | `rss-bridge` | live | — | — |
| 84 | `vane` | failed, Render too | deploy | Next.js exits at start with "Error: ENOENT: no such file or directory, open '/home/vane/.next/server/preview-props.json'". The Dockerfile builds with `yarn install --frozen-lockfile` (`next` 16.2.2 in `yarn.lock`). It then runs `yarn add playwright` in the runtime stage, where the standalone output has a `package.json` and no lockfile, so `next@^16.0.7` resolves again, to 16.5.1 (published 2026-12-07; the log prints "▲ Next.js 16.5.1"). 16.5.1's server reads `.next/server/preview-props.json`, which 16.2.2's build does not write. The same Dockerfile resolves the same release on Render. The run's detail line quotes SearXNG's first `ERROR` line (`ahmia: can't register engine`), which does not stop the service. |
| 85 | `web-check-render-template` | live | — | — |
| 86 | `registreasy` | live | — | the weekly run [47914568270](https://github.com/bex-co/bex/actions/runs/47914568270) (2026-12-07, the changed set, pin `b8b2db66a2dd`) logged "registreasy live - 2 resource(s) up and every check passed" at 21:23 UTC |

- All five Render-too failures are templates that went stale or never set a value they need: an image whose `latest` now runs as a user that cannot reach the disk's parent (both `flowise` templates), an image that requires a key the Blueprint neither declares nor generates (`nofx-render-template`), a dependency that re-resolves to a new release at build (`vane`), and a value the README sets after the first deploy (`forem`).
- The new `status` check read each refusal its README promises: `rss-bridge` answered `/` with `401` "Authentication with token required", `playwright-mcp` answered `/mcp` with `401` without its generated `MCP_TOKEN`, and `imessage-codex-agent` answered `/readyz` with `503` `"ready":false` before its dashboard setup.
- A listing of `bex-canary` afterwards showed none of the runs' Blueprints, services, Postgres, Key Value, disks, env groups or projects. The three services, one Key Value and one env group it held before the runs were left alone. The run's API key was revoked (`204`; it then answered `401`) and the QA session logged out.

## Templates that ask for values (w6/m654)

Render's Deploy to Render form prompts for every `sync: false` variable without a value before creating services. bex's counterpart is the plan's `requiredManualEnvVars`, which `POST /v1/blueprints/{id}/approve` answers in `manualEnvVars` ([ADR049 § Manual env vars](../ADR049-render-yaml-parity.md#blueprint-onboarding-plan-then-approve-w2m256-2026-11-03)). [`scripts/render-examples-live.sh`](../../scripts/render-examples-live.sh) now accepts `--value <service>:<KEY>=<value>` and `--values <file>`, answers each required entry (dropping unasked values, stopping at stage `plan` naming any unanswered key before approval), and masks every given value of four or more characters as `[value]` in its output.

### How the 20 templates were chosen and how values are assigned

Recounted from the 185 `render-examples` files fetched on 2026-11-26: excluding the 49 files that declare `type: workflow` or previews leaves 136 files. Of those, 65 declare at least one `sync: false` key on a service (two more, `forem` and `git-scm.com`, declare `sync: false` only inside an env group, which both Render and bex ignore per w8-routine/293). Two of the 65 fail validation on Render too (`oauth2-proxy-blog` declares a free `pserv`; `twingate-example` spells `dockerFilePath`), leaving 63 valid asked-for-values templates. Across the 65, runtimes appear as docker 33, node 23, python 16, static 9 and image 1 (`blog-thumbnails-workflows`); service types as web 76, pserv 12, cron 11, worker 7, Key Value 5 (`keyvalue` 3, `redis` 2); the most frequent keys are `RENDER_API_KEY` (19), `ANTHROPIC_API_KEY` (18) and `OPENAI_API_KEY` (17).

Recounted on 2026-12-10 for [w22/m961](../../.pm/w22/done/m961/README.md), with the rule bex applies ([How the templates were chosen](#how-the-templates-were-chosen)): of the 187 files, 173 can be deployed unchanged, and 86 of them declare at least one `sync: false` key on a service. That count includes the 21 that set `previews.generation: off`, which the 2026-11-26 recount left out with every file that declares previews; bex has accepted them since `687a7a45ca` ([w8-routine/203](../../.pm/w8-routine/done/203.md)). 20 of the 86 have a row below and 66 have none; [w22/m962](../../.pm/w22/m962/README.md) and [w22/m963](../../.pm/w22/m963/README.md) run them.

The 20 templates below cover all five runtimes and every service type, Postgres, Key Value, disks, env groups and `projects[].environments[]`, prefer templates with a Render guide, and include third-party-key-only templates (`openclaw-render`, `datadog-agent`, `flue`, `gpt-researcher`, `gha-runner`, `tailscale`), OAuth/OIDC clients (`scalekit-render`, `descope-render`) and `RENDER_API_KEY` templates (`webhook-receiver`, `webhook-discord-bot`, `blog-thumbnails-workflows`, `cronjob-scaler`).

**Value rule (no real credential is ever used or committed):**

- **Third-party credentials** (API keys, webhook secrets, OAuth client secrets, tokens, SMTP logins/passwords): `bex-placeholder-not-a-key`. The check verifies build, deploy and process start, not the third-party feature behind the key.
- **App configuration** (emails, app-own passwords or bearer keys, URLs, provider names, slugs, IDs, counts): the value the template's README suggests or a harmless value that passes startup config validation (for example `admin@example.com`, `bex-placeholder-pw`, `https://example.com`, `smtp.example.com`, `http://bexplaceholder@127.0.0.1:9/0` for Sentry's DSN parser, and an `/agentic/…` URL for Descope's fastmcp path check).
- **`RENDER_API_KEY`:** `bex-placeholder-not-a-key` (nothing real). What each template does with it is recorded in the results below.

| # | Template | Runtime | Types | Plans | DB / disk | Guide | Keys & values (placeholders / config only) | Check |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | `goatcounter` | docker | web | default | Postgres (default) | [deploy-goatcounter](https://render.com/docs/deploy-goatcounter) | `goatcounter`: `GC_USER_EMAIL=admin@example.com` (config), `GC_PASSWORD=bex-placeholder-pw` (config) | `http goatcounter /status` `uptime`; `log goatcounter` `Serving site...` |
| 2 | `openclaw-render` | docker | web | pro | disk 5 GB | [deploy-openclaw](https://render.com/docs/deploy-openclaw) | `openclaw`: `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GEMINI_API_KEY`, `OPENROUTER_API_KEY`, `MOONSHOT_API_KEY`, `MINIMAX_API_KEY` = `bex-placeholder-not-a-key` (placeholder) | `http openclaw /` `OpenClaw on Render`; `http openclaw /health` `"gateway":true` |
| 3 | `strapi-postgres-cloudinary` | node | web | starter | Postgres (basic-256mb) | [deploy-strapi](https://render.com/docs/deploy-strapi) | `strapi`: `CLOUDINARY_NAME=bex-placeholder` (config), `CLOUDINARY_KEY`, `CLOUDINARY_SECRET` = `bex-placeholder-not-a-key` (placeholder) | `http strapi /_health`; `http strapi /admin` `Strapi Admin` |
| 4 | `webhook-receiver` | node | web | starter | — | [webhooks](https://render.com/docs/webhooks) | `webhook-receiver`: `RENDER_API_KEY`, `RENDER_WEBHOOK_SECRET` = `bex-placeholder-not-a-key` (RENDER_API_KEY / placeholder) | `http webhook-receiver /` `Render Webhook Receiver is listening!`; `log webhook-receiver` `Example app listening on port` |
| 5 | `webhook-discord-bot` | node | web | starter | — | [webhooks](https://render.com/docs/webhooks) | `webhook-discord-bot`: `RENDER_WEBHOOK_SECRET`, `RENDER_API_KEY`, `DISCORD_TOKEN` = `bex-placeholder-not-a-key` (RENDER_API_KEY / placeholder) | `log webhook-discord-bot` `Example app listening on port` |
| 6 | `datadog-agent` | docker | pserv | starter | — | [datadog](https://render.com/docs/datadog) | `datadog-agent`: `DD_API_KEY=bex-placeholder-not-a-key` (placeholder) | `peer datadog-agent 8126/info` `endpoints` |
| 7 | `pgadmin` | docker | web | free | — | README | `pgAdmin`: `PGADMIN_DEFAULT_EMAIL=admin@example.com` (config), `PGADMIN_DEFAULT_PASSWORD=bex-placeholder-pw` (config) | `http pgAdmin /misc/ping` `PING`; `http pgAdmin /login` `pgAdmin 4` |
| 8 | `scalekit-render` | node | web | default | — | README | `render-pr-summarizer`: `OPENAI_API_KEY`, `SCALEKIT_CLIENT_ID`, `SCALEKIT_CLIENT_SECRET` = `bex-placeholder-not-a-key` (placeholder); `OPENAI_BASE_URL=https://api.openai.com/v1`, `SCALEKIT_ENVIRONMENT_URL=https://example.scalekit.com`, `PUBLIC_BASE_URL=https://example.com` (config) | `http render-pr-summarizer /health` `{"status":"ok"}`; `http render-pr-summarizer /` `GitHub PR Summarizer` |
| 9 | `flue` | node | web | free | — | README | `flue-agents`: `ANTHROPIC_API_KEY=bex-placeholder-not-a-key` (placeholder) | `http flue-agents /health` `"status":"ok"`; `http flue-agents /agents` `translate` |
| 10 | `gpt-researcher` | python | web | starter | — | README | `gpt-researcher`: `OPENAI_API_KEY`, `TAVILY_API_KEY` = `bex-placeholder-not-a-key` (placeholder) | `http gpt-researcher /` `GPT Researcher`; `log gpt-researcher` `GPT Researcher API ready` |
| 11 | `blog-thumbnails-workflows` | image, node, static | web ×3 (in a project) | starter, default | disk 10 GB | README | `blog-thumb-api-ts`: `RENDER_API_KEY`, `OPENAI_API_KEY` = `bex-placeholder-not-a-key` (RENDER_API_KEY / placeholder); `WORKFLOW_SLUG=blog-thumb-workflow-ts` (config) | `http blog-thumb-frontend /` `Blog Thumbnail Generator`; `http blog-thumb-api-ts /health` `"status":"ok"`; `http minio-server /minio/health/live` |
| 12 | `movie-context-provider` | node, static | web ×2, Key Value | free, default | Postgres (free) | README | `movie-mcp-server`: `TMDB_API_KEY`, `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GEMINI_API_KEY` = `bex-placeholder-not-a-key` (placeholder); `ADMIN_API_KEY=bex-placeholder-admin-key` (config) | `http movie-mcp-server /health` `"database":"connected"`; `http movie-mcp-widget /harness.html` `Widget Harness` |
| 13 | `mastodon` | docker | web ×2, worker, Key Value (`redis`), env group | starter | Postgres (default) | README | `mastodon-web`: `VAPID_PRIVATE_KEY`, `VAPID_PUBLIC_KEY` = `bex-placeholder-not-a-key` (placeholder); `mastodon-sidekiq`: `SMTP_SERVER=smtp.example.com`, `SMTP_FROM_ADDRESS=notifications@example.com` (config), `SMTP_LOGIN`, `SMTP_PASSWORD` = `bex-placeholder-not-a-key` (placeholder) | `http mastodon-web /health` `OK` |
| 14 | `gha-runner` | docker | worker | standard | — | README | `gha-runner`: `GITHUB_PAT=bex-placeholder-not-a-key` (placeholder) | `log gha-runner` `Listening for Jobs` |
| 15 | `full-stack-fastapi-template` | docker, static | web ×2, env group (in a project) | free, default | Postgres (free) | README | `fastapi-backend`: `FIRST_SUPERUSER=admin@example.com`, `FIRST_SUPERUSER_PASSWORD=bex-placeholder-pw`, `FRONTEND_HOST=https://example.com`, `BACKEND_CORS_ORIGINS=https://example.com`, `SMTP_HOST=smtp.example.com`, `EMAILS_FROM_EMAIL=noreply@example.com`, `SENTRY_DSN=http://bexplaceholder@127.0.0.1:9/0` (config), `SMTP_USER`, `SMTP_PASSWORD` = `bex-placeholder-not-a-key` (placeholder); `fastapi-frontend`: `VITE_API_URL=https://example.com` (config) | `http fastapi-backend /api/v1/utils/health-check/` `true`; `http fastapi-frontend /` `Full Stack FastAPI Project` |
| 16 | `create-context-graph` | docker, python, static | pserv, web ×2, cron (in a project) | free, starter, default | disk 1 GB | README | `ccg-demo-neo4j`: `NEO4J_AUTH=neo4j/bex-placeholder-pw` (config); `ccg-demo-backend` & `ccg-demo-seed`: `NEO4J_PASSWORD=bex-placeholder-pw` (config), `ANTHROPIC_API_KEY=bex-placeholder-not-a-key` (placeholder) | `peer ccg-demo-neo4j 7474/` `neo4j_version`; `http ccg-demo-backend /health` `"neo4j":true`; `http ccg-demo-frontend /` `Healthcare Context Graph`; `cron ccg-demo-seed` |
| 17 | `tailscale` | docker | worker | default | disk 1 GB | README | `render-subnet-router`: `TAILSCALE_AUTHKEY=bex-placeholder-not-a-key` (placeholder) | `log render-subnet-router` `Tailscale is up at IP` |
| 18 | `together-render-chat-python` | python | web | starter | — | README | `together-chat-python`: `TOGETHER_API_KEY=bex-placeholder-not-a-key` (placeholder); `CHAT_API_KEY=bex-placeholder-chat-key` (config) | `http together-chat-python /health` `"ok":true`; `http together-chat-python /` `Together chat API` |
| 19 | `cronjob-scaler` | docker | cron | standard | — | README | `cron-scaler-9am-weekdays`: `SERVICE_ID=srv-bexplaceholder000000`, `DESIRED_INSTANCES=1` (config); `RENDER_API_KEY=bex-placeholder-not-a-key` (RENDER_API_KEY) | `cron cron-scaler-9am-weekdays` |
| 20 | `descope-render` | python | web | free | — | README | `descope-render`: `DESCOPE_CONFIG_URL=https://example.com/v1/apps/agentic/P0bexplaceholder/M0bexplaceholder/.well-known/openid-configuration` (config) | `http descope-render /health` `"status":"ok"` |

### Results for the 20 asked-for-values templates (w6/m654)

Run on 2026-11-29 between 04:51 and 06:38 UTC on production pin `a55c5c8850e2` (`1fa5985cc2`), in `bex-canary`. **12 of the 20 went live through `requiredManualEnvVars` → `manualEnvVars` with no other change and passed every check.** Two failed for a bex gap (`openclaw-render` matched to [w6/186](../../.pm/w6/done/186.md), and `pgadmin` filed as [w6/193](../../.pm/w6/done/193.md) in the value path itself). Five failed for a cause that fails on Render too. One (`tailscale`) refused the placeholder key at start.

- **Missing-value stop check:** before approving `flue`, running `scripts/render-examples-live.sh flue` with no `--value` stopped at stage `plan` with `the plan asks for values (sync: false) that were not given: flue-agents:ANTHROPIC_API_KEY` and deleted the Blueprint without approving. Running it with `--value flue-agents:ANTHROPIC_API_KEY=bex-placeholder-not-a-key` went live and printed no value.
- **Pacing:** [w6/185](../../.pm/w6/done/185.md) was still open, so creates were paced 210–300 seconds apart (≤ 17/hr, then ≤ 12/hr). Two runs still hit w6/185's misread secondary limit (`400` "bex's GitHub app is not authorized to read this repository" at approve: `descope-render` at 05:38 UTC and `mastodon` at 05:47 UTC); both were rerun after cooldown and reached their outcomes below.
- **`RENDER_API_KEY` behavior:** `webhook-receiver` (live) and `webhook-discord-bot` check `RENDER_API_KEY` for non-empty at module load and call `${RENDER_API_URL || "https://api.render.com/v1"}` only after a signed webhook. `cronjob-scaler` (live) POSTs hard-coded `https://api.render.com/v1/services/$SERVICE_ID/scale` with `curl -s` (no `-f`), so a 401 still exits 0. `blog-thumbnails-workflows` passes `RENDER_API_KEY` to `@renderinc/sdk`, which hard-codes `https://api.render.com` per request; its deploy failed earlier on `minio/minio:latest`.
- **Cleanup:** every Blueprint, resource, peer and project created by the 20 runs and their triage reruns was deleted (`404`), and a final listing of `bex-canary` confirmed none remained. The run-minted API key was revoked (`204`) and the QA session logged out.

| # | Template | Outcome | Failing stage | Item or evidence |
| --- | --- | --- | --- | --- |
| 1 | `goatcounter` | failed, Render too | deploy | `panic: tz.init: unknown time zone America/Godthab`. The Dockerfile starts `FROM debian` (now Debian 13 trixie, which moved legacy links including `America/Godthab` out of `tzdata` into `tzdata-legacy`) and runs the 2020 `goatcounter v1.4.2` binary, whose `zgo.at/tz` init panics without `America/Godthab`. |
| 2 | `openclaw-render` | failed, bex | check | [w6/186](../../.pm/w6/done/186.md): the Dockerfile ends `USER node` and mounts a 5 GB disk at `/data` (`OPENCLAW_STATE_DIR=/data/.openclaw`). The Go proxy answered `200` on `/` and `/health` (`"gateway":false`), while `openclaw gateway` exited 78 in a loop with `Missing config. Run openclaw setup or set gateway.mode=local` and `log file append failed; check that the path is a writable regular file; file=openclaw-2026-11-29.log` because user `node` cannot write `/data`. |
| 3 | `strapi-postgres-cloudinary` | live | — | 2 resources up with 3 values given; `/_health` and `/admin` passed |
| 4 | `webhook-receiver` | live | — | 1 resource up with 2 values given (`RENDER_API_KEY` checked non-empty at load; calls `RENDER_API_URL \|\| "https://api.render.com/v1"` only on signed webhooks); [end-to-end check](#the-webhook-receiver-end-to-end-check-w6m720) on pin `2b53f15d5bfa` verified a signed bex `deploy_started` webhook reading `https://api.bex.co/v1` and logging the deploy's service name and commit message with no `401` |
| 5 | `webhook-discord-bot` | failed, Render too | deploy | `Error: DISCORD_CHANNEL_ID is not set.` (`app.ts:38-42`). `render.yaml` omits `DISCORD_CHANNEL_ID`; README step 6 asks the user to add it by hand after creating the service. |
| 6 | `datadog-agent` | live | — | private service up with 1 value given; the peer read `endpoints` from `:8126/info` while the forwarder logged the placeholder key as invalid without exiting |
| 7 | `pgadmin` | failed, bex | plan | [w6/193](../../.pm/w6/done/193.md): `render.yaml` declares `name: pgAdmin`, while `requiredManualEnvVars` emitted the lowercased slug `pgadmin:PGADMIN_DEFAULT_EMAIL, pgadmin:PGADMIN_DEFAULT_PASSWORD` (`blueprint_onboarding.go:432`), refusing the file's declared service name. (A diagnostic rerun passing lowercased `pgadmin:` passed plan and approve and reached `pgAdmin 4 - Application Initialisation`, then timed out at 900 s on the free plan with no open port on 80.) |
| 8 | `scalekit-render` | live | — | OAuth client template up with 6 values given; `/health` and `/` passed |
| 9 | `flue` | live | — | 1 resource up with 1 value given; `/health` and `/agents` passed (also verified stopping at `plan` naming `flue-agents:ANTHROPIC_API_KEY` when omitted) |
| 10 | `gpt-researcher` | live | — | 1 resource up with 2 values given; `/` and app log check passed |
| 11 | `blog-thumbnails-workflows` | failed, Render too | deploy | `minio-server` pulls `docker.io/minio/minio:latest`, which Docker Hub no longer serves (`the registry refused access to the image docker.io/minio/minio:latest`), same cause as `mattermost` (row 36). |
| 12 | `movie-context-provider` | live | — | 4 resources up (web ×2, Key Value, Postgres) with 5 values given; `/health` (`"database":"connected"`) and `/harness.html` passed |
| 13 | `mastodon` | failed, Render too | deploy | `tootsuite/mastodon:latest` moved to v4.7.6: `mastodon-streaming` exited `./streaming-start.sh: line 8: node: command not found` (final `FROM ruby` stage has no `node`), and `mastodon-web` and `mastodon-sidekiq` both aborted with `Mastodon now requires that these variables are set: ACTIVE_RECORD_ENCRYPTION_DETERMINISTIC_KEY, ACTIVE_RECORD_ENCRYPTION_KEY_DERIVATION_SALT, ACTIVE_RECORD_ENCRYPTION_PRIMARY_KEY`. |
| 14 | `gha-runner` | failed, Render too | check | Deployed `live`, then looped on `curl: (22) The requested URL returned error: 404` and `Invalid configuration provided for token. Terminating unattended configuration.` `render.yaml` ships `GITHUB_REPO` with `value: false` (instead of `sync: false`; README step 1 asks the user to edit it), so `entrypoint.sh` POSTs `https://api.github.com/repos/false/actions/runners/registration-token` (404 even with a real PAT); once fixed, it also needs a real `GITHUB_PAT`. |
| 15 | `full-stack-fastapi-template` | live | — | 4 resources up in a project with 10 values across 2 services; `/api/v1/utils/health-check/` and `/` passed |
| 16 | `create-context-graph` | live | — | 4 resources up in a project (Neo4j pserv, Python web, static, cron) with 5 values across 3 services (`NEO4J_PASSWORD` and `ANTHROPIC_API_KEY` supplied per service); peer `:7474/`, backend `/health` (`"neo4j":true`), frontend `/` and triggered cron run all passed |
| 17 | `tailscale` | needs a real key | check | Deployed `live`, started `tailscaled`, contacted `https://controlplane.tailscale.com`, and logged `backend error: invalid key: unable to validate API key` (`health(warnable=login-state): error: You are logged out. The last login error was: invalid key: unable to validate API key`), confirming `TAILSCALE_AUTHKEY` reached the process and was refused by Tailscale. |
| 18 | `together-render-chat-python` | live | — | 1 resource up with 2 values given; `/health` and `/` passed |
| 19 | `cronjob-scaler` | live | — | 1 resource up with 3 values given; triggered cron run ended `successful` (`scale.sh` POSTs hard-coded `https://api.render.com/v1/services/$SERVICE_ID/scale` without `curl -f`) |
| 20 | `descope-render` | live | — | 1 resource up with 1 value given; `/health` passed (on rerun after `w6/185` secondary limit) |

**Seen across the 20 asked-for-values templates:**

- The `requiredManualEnvVars` → `manualEnvVars` path worked end to end across 12 templates spanning all five runtimes, every service type, multi-service files and same-key-per-service values (`create-context-graph`).
- The one new bex gap in the value path itself is [w6/193](../../.pm/w6/done/193.md): `requiredManualEnvVars` names a service by its normalized slug (`pgadmin`) rather than its `render.yaml` name (`pgAdmin`).
- Non-root disk ownership ([w6/186](../../.pm/w6/done/186.md)) struck `openclaw-render` (`USER node` on `/data`), bringing that single cause to six templates across m644, m653 and m654.
- Five templates fail on Render too for stale bases or incomplete Blueprints (`goatcounter`, `webhook-discord-bot`, `blog-thumbnails-workflows`, `mastodon`, `gha-runner`), and one (`tailscale`) cleanly refused the placeholder auth key at its control plane.

### The `webhook-receiver` end-to-end check (w6/m720)

Run on 2026-11-29 between 15:13 and 15:21 UTC on production pin `2b53f15d5bfa` (`48571bdd9c`, carrying `833f27c228`), in `bex-canary`. `render-examples/webhook-receiver` was deployed unchanged through `POST /v1/blueprints` + `/approve` with a disposable `bex-canary` API key as `RENDER_API_KEY` and a fresh bex webhook's secret (`POST /v1/webhooks`) as `RENDER_WEBHOOK_SECRET`, without setting `RENDER_API_URL`. Once live (`GET /` answered `200` `Render Webhook Receiver is listening!`; Web Shell read `RENDER_API_URL=https://api.bex.co/v1`), the webhook was pointed at `<service-url>/webhook` and a deploy of a companion git-backed fixture service (`qa-20261129-m720-probe`) was triggered. bex delivered `deploy_started` (`statusCode: 200`, `responseBody: "{}"`), and `webhook-receiver`'s app log (`GET /v1/logs`) printed `deploy started for service qa-20261129-m720-probe with commit "docs(pm): file w34-routine/278-280 from /qa-find-bugs-mcp"` with zero `401` or fetch errors. The webhook, Blueprint, all run services and the disposable API key were deleted/revoked (`404` / `401`), and the QA session was logged out.

## Guides and templates without a Blueprint (w6/m718)

Of the 240 unarchived `render-examples` repositories fetched on 2026-11-29, 185 carry a `render.yaml` (or `render.yml`) and 55 do not. None of the 185 Blueprints declares a native `rust` or `elixir` service, so the Blueprint runs above ([w6/m644](../../.pm/w6/done/m644/README.md), [w6/m653](../../.pm/w6/done/m653/README.md), [w6/m654](../../.pm/w6/done/m654/README.md)) never reached either runtime.

Each kept repository below has a live Render guide (`render.com/docs/deploy-*`), Render blog post, or README deployment instructions that give concrete service settings and need no third-party API key to start. None of the guides names a region, so every create omits `region` (bex single-region default). Where a guide names no plan for a non-static service, `starter` is used (Render's default paid plan); `deno` and `remix` explicitly name `free`. Where a guide asks the user to create a Render Postgres or Key Value store first, `scripts/render-examples-live.sh --guide` provisions a companion `basic_256mb` Postgres or `starter` Key Value store through Render's `POST /v1/postgres` or `POST /v1/key-value`, reads its `connection-info`, passes the guide's environment variables or secret file into `POST /v1/services`, and deletes the companion datastore with the service.

### Kept repositories (28)

| # | Repository | Branch | Type | Runtime | Root dir | Build command | Start / command | Publish dir | Plan | Companion & env / secret files | Guide | Check |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | `actix_todo` | `main` | `web_service` | `rust` | — | `./build.sh` | `cargo run --release` | — | `starter` | Postgres → `DATABASE_URL` | [deploy-actix-todo](https://render.com/docs/deploy-actix-todo) | `http /` `Actix Todo Example` |
| 2 | `rocket-rust-hello-world` | `main` | `web_service` | `rust` | — | `cargo build --release` | `cargo run --release` | — | `starter` | — | [deploy-rocket-rust](https://render.com/docs/deploy-rocket-rust) | `http /` `Hi!`; `http /hello/world` `Hello, world!` |
| 3 | `rust-graphql` | `master` | `web_service` | `rust` | — | `cargo build --release` | `cargo run --release` | — | `starter` | — | [deploy-rust-graphql](https://render.com/docs/deploy-rust-graphql) | `http /` `GraphQL Playground`; `post /graphql` `{"query":"{ human(id: \"1002\") { name } }"}` `Han Solo` |
| 4 | `elixir_cluster` | `main` | `web_service` | `elixir` | — | `./build.sh` | `_build/prod/rel/elixir_cluster_demo/bin/elixir_cluster_demo start` | — | `starter` | `SECRET_KEY_BASE` (64-byte placeholder) | [deploy-elixir-cluster](https://render.com/docs/deploy-elixir-cluster) | `http /` `Distributed Elixir Cluster with libcluster` |
| 5 | `phoenix_hello` | `master` | `web_service` | `elixir` | — | `./build.sh` | `_build/prod/rel/phoenix_hello/bin/server` | — | `starter` | `SECRET_KEY_BASE` (64-byte placeholder) | [deploy-phoenix](https://render.com/docs/deploy-phoenix) | `http /` `Phoenix Framework` |
| 6 | `phoenix-distillery` | `master` | `web_service` | `elixir` | — | `./build.sh` | `./_render/bin/phoenix_distillery foreground` | — | `starter` | Postgres → `DATABASE_URL`; `SECRET_KEY_BASE` (64-byte placeholder) | [deploy-phoenix-distillery](https://render.com/docs/deploy-phoenix-distillery) | `http /` `Welcome to Phoenix!` |
| 7 | `beego-WebIM` | `master` | `web_service` | `go` | — | `go build -o app` | `./app` | — | `starter` | — | [deploy-beego](https://render.com/docs/deploy-beego) | `http /` `Welcome to chat` |
| 8 | `go-gin-web-server` | `main` | `web_service` | `go` | — | `go build -tags netgo -ldflags '-s -w' -o app` | `./app` | — | `starter` | — | [deploy-go-gin](https://render.com/docs/deploy-go-gin) | `http /room/hn` `Server-Sent Events. Room "hn"` |
| 9 | `express-hello-world-typescript` | `master` | `web_service` | `node` | — | `yarn; yarn build` | `yarn start` | — | `starter` | — | README / [deploy-node-express-app](https://render.com/docs/deploy-node-express-app) | `http /` `Hello from Render!` |
| 10 | `hapi-quick-start` | `master` | `web_service` | `node` | — | `npm install` | `node server.js` | — | `starter` | — | README | `http /` `Hello, world!` |
| 11 | `remix` | `main` | `web_service` | `node` | — | `npm ci --production=false && npm run build && npm prune --production` | `npm start` | — | `free` | — | [deploy-remix#just-the-basics](https://render.com/docs/deploy-remix#just-the-basics) | `http /` `Welcome to Remix` |
| 12 | `rendertron` | `main` | `web_service` | `node` | — | `npm install && npm run build` | `npm run start` | — | `starter` | — | [deploy-puppeteer-node](https://render.com/docs/deploy-puppeteer-node) | `http /_ah/health` `OK`; `http /` `<title>Rendertron</title>` |
| 13 | `flask-hello-world` | `main` | `web_service` | `python` | — | `pip install -r requirements.txt` | `gunicorn app:app` | — | `starter` | — | [deploy-flask](https://render.com/docs/deploy-flask) | `http /` `Hello, World!` |
| 14 | `deno` | `main` | `web_service` | `docker` | — | — (`Dockerfile`) | — (`Dockerfile`) | — | `free` | — | README | `http /` `Hello from Deno!` |
| 15 | `fastai-v3` | `main` | `web_service` | `docker` | — | — (`Dockerfile`) | — (`Dockerfile`) | — | `starter` | — | README / gallery | `http /` `Classify Bear Images` |
| 16 | `fathom-analytics` | `master` | `web_service` | `docker` | — | — (`Dockerfile`) | — (`Dockerfile`) | — | `starter` | Postgres (`fathom`/`fathom`) → secret file `fathom.env` | [deploy-fathom-analytics](https://render.com/docs/deploy-fathom-analytics) | `http /` `Fathom` |
| 17 | `gotify-server` | `master` | `web_service` | `docker` | — | — (`Dockerfile`) | — (`Dockerfile`) | — | `starter` | Postgres (`gotify`/`gotify`) → `GOTIFY_DATABASE_CONNECTION` | [deploy-gotify](https://render.com/docs/deploy-gotify) | `http /health` `"health":"green"` |
| 18 | `php-laravel-docker` | `main` | `web_service` | `docker` | — | — (`Dockerfile`) | — (`Dockerfile`) | — | `starter` | Postgres → `DATABASE_URL`; `DB_CONNECTION=pgsql`; `APP_KEY` (32-byte base64 placeholder) | [deploy-php-laravel-docker](https://render.com/docs/deploy-php-laravel-docker) | `http /` `<title>Laravel</title>` |
| 19 | `vapor` | `main` | `web_service` | `docker` | — | — (`Dockerfile`) | — (`Dockerfile`) | — | `starter` | — | README | `http /ping` `123` |
| 20 | `webdis` | `master` | `web_service` | `docker` | — | — (`Dockerfile`) | — (`Dockerfile`) | — | `starter` | Key Value → `REDIS_HOST`, `REDIS_PORT` | [deploy-webdis-docker](https://render.com/docs/deploy-webdis-docker) | `http /SET/hello/world` `OK`; `http /GET/hello` `"world"` |
| 21 | `create-react-app` | `master` | `static_site` | — | — | `yarn; yarn build` | — | `build` | — | — | [deploy-create-react-app](https://render.com/docs/deploy-create-react-app) | `http /` `<title>React App</title>` |
| 22 | `docusaurus` | `master` | `static_site` | — | — | `npm install && npm run build` | — | `./build` | — | — | [deploy-docusaurus](https://render.com/docs/deploy-docusaurus) | `http /` `Docusaurus Example` |
| 23 | `gatsby-starter-default` | `master` | `static_site` | — | — | `gatsby build` | — | `public` | — | — | [deploy-gatsby](https://render.com/docs/deploy-gatsby) | `http /` `Hi people` |
| 24 | `hugo-quick-start` | `main` | `static_site` | — | — | `hugo --gc --minify` | — | `public` | — | — | [deploy-hugo](https://render.com/docs/deploy-hugo) | `http /` `Deploy Hugo on Render` |
| 25 | `jekyll` | `master` | `static_site` | — | — | `bundle exec jekyll build` | — | `_site` | — | — | [deploy-jekyll](https://render.com/docs/deploy-jekyll) | `http /` `Jekyll on Render` |
| 26 | `pagecrypt` | `main` | `static_site` | — | — | `yarn && yarn run build` | — | `dist` | — | `PASSWORD=bex-placeholder-pw` | README / [static-site-auth-pagecrypt](https://render.com/blog/static-site-auth-pagecrypt) | `http /` `password` |
| 27 | `vue-hello-world` | `main` | `static_site` | — | — | `yarn; yarn build` | — | `dist` | — | — | [deploy-vue-js](https://render.com/docs/deploy-vue-js) | `http /` `<title>vue-hello-world</title>` |
| 28 | `ruby-cron-job` | `master` | `cron_job` | `ruby` | — | `bundle install` | `bundle exec ruby main.rb` (schedule `*/5 * * * *`) | — | `starter` | — | README | `cron`; `log` `Hello World from Render!` |

### Dropped repositories (27)

| Repository | Reason dropped |
| --- | --- |
| `claude-managed-agents-sandbox` | Render Sandboxes + Claude Managed Agents tutorial; needs external Anthropic credentials and Render Sandboxes SDK. |
| `cursor-cloud-agent-sandbox` | Render Sandboxes + Cursor Cloud Agents tutorial; needs Cursor Enterprise credentials and Render Sandboxes. |
| `cursor-cloud-agents-sandboxes` | Render Sandboxes + Cursor Cloud Agents preview starter; needs Cursor API credentials and Render Sandboxes. |
| `django-quick-start` | README marks it deprecated in favor of `render-examples/django` (Blueprint already run in w6/m644). |
| `oauth2-proxy` | Fork of `oauth2-proxy/oauth2-proxy` (`adfs-default-claims`) with no Render guide; needs OAuth provider credentials. |
| `openai-agents-api-sandbox` | Render Sandboxes + OpenAI Agents API tutorial; needs OpenAI API credentials and Render Sandboxes. |
| `pg-toolkit` | Utility image (`FROM postgres:14`) for manual Shell Postgres operations against an existing DB; no standalone service guide or check. |
| `pgvector-music-recommendations` | Linked guide (`render.com/docs/deploy-postgres-pgvector`) returns 404; README describes a manual data-loading workflow rather than service settings. |
| `render-api-examples` | Local Python/Bash scripts calling the Render API, not a deployable service. |
| `render-auditlogs` | Terraform + Go audit-log exporter requiring an AWS S3 bucket, AWS credentials and an Organization/Enterprise Render API key. |
| `render-recipes` | Markdown prompt guides (`event-to-pr.md`) for coding agents, not a deployable service. |
| `render-sandbox-bucket-mounts` | Render Sandboxes S3/R2 mount demo requiring AWS S3 or Cloudflare R2 credentials and Render Sandboxes. |
| `render-shopify-example` | Shopify Remix template with no Render deployment guide; requires a Shopify Partner account and development store. |
| `render-workflows-examples-python` | Render Workflows examples (`DO_NOT_DO.md`: Workflows & tasks are a non-goal). |
| `render-workflows-examples-ts` | Render Workflows examples (`DO_NOT_DO.md`: Workflows & tasks are a non-goal). |
| `sample-static-site` | Empty README with no Render guide or template gallery link. |
| `sample-temporal-app` | Companion service deployed by `render-examples/temporal`'s Blueprint (already run in w6/m653); needs `TEMPORAL_CLUSTER_HOST`. |
| `sandbox-images` | Catalog of Docker images and snapshot recipes for Render Sandboxes, not a hosted service guide. |
| `scale-service` | Local Python/Bash API scaling scripts, not a deployable service. |
| `strapiconf2022-workshop-remix` | Multi-branch conference workshop starter (`step-1`) with no Render deployment guide; requires a Strapi backend. |
| `temporal-rest-proxy` | Companion REST-to-gRPC proxy for a running Temporal cluster (`deploy-temporal` deploys the `render-examples/temporal` Blueprint already run in w6/m653). |
| `ts-sandbox-demo` | Render Sandboxes TypeScript code-block demo, not a hosted service guide. |
| `workflow-agents-workshop-py` | Render Workflows workshop (`DO_NOT_DO.md`: Workflows non-goal; also requires LLM API keys and uses nested Blueprints). |
| `workflow-agents-workshop-ts` | Render Workflows workshop (`DO_NOT_DO.md`: Workflows non-goal; also requires LLM API keys and uses nested Blueprints). |
| `workflow-visualizer` | Reusable React component library (`pnpm add github:render-examples/workflow-visualizer`), not a deployable service. |
| `workflows-template-python` | Render Workflows template (`DO_NOT_DO.md`: Workflows non-goal). |
| `workflows-template-ts` | Render Workflows template (`DO_NOT_DO.md`: Workflows non-goal). |

### Results for the 28 no-Blueprint guides (w6/m718)

Run on 2026-11-29 between 09:03 and 10:56 UTC on production pin `9444905dee6d` (`d708149620`), in `bex-canary`, through `scripts/render-examples-live.sh --guide <repo>` (pure Render `POST /v1/services`, plus `POST /v1/postgres` or `POST /v1/key-value` where the guide asks for a companion datastore). **22 of the 28 went live from their guide's settings and passed every check.** All six failures fail on Render too (evidence below); one of them (`gatsby-starter-default`) also hits the open bex `PATH` gap already filed as [w6/187](../../.pm/w6/done/187.md) before reaching the Node 24/OpenSSL 3 error. No new bex-side failure class was found.

- **Pacing:** [w6/185](../../.pm/w6/done/185.md) was still open, so creates were paced 210 seconds apart (≤ 17 creates/hour, at most 3 builds in flight). Zero GitHub rate-limit errors occurred across all 28 runs plus the `gatsby-starter-default` triage rerun.
- **Cleanup:** every service and companion Postgres or Key Value instance created by the 28 runs and the `--keep` triage rerun was deleted (`404`), and a final listing of `bex-canary` services, Postgres and Key Value instances confirmed none matching `render-examples-live` remained. The run-minted API key was revoked (`revokeApiKey: true`) and the QA session logged out.

| # | Repository | Outcome | Failing stage | Item or evidence |
| --- | --- | --- | --- | --- |
| 1 | `actix_todo` | failed, Render too | build | `build.sh` runs `cargo install sqlx-cli@^0.7 --no-default-features --features=postgres,rustls` (resolving `sqlx-cli 0.7.4`, last repo commit 2024-10-14; open PR #13 is `Bump sqlx from 0.7.4 to 0.8.1`). On latest stable Rust (bex `rust:1-bookworm` `1.100.0`; Render's default is also latest stable per [rust-toolchain](https://render.com/docs/rust-toolchain)), `sqlx-cli 0.7.4` fails to compile with Rust's type-inference regression (`see issue #148922 <https://github.com/rust-lang/rust/issues/148922>`). |
| 2 | `rocket-rust-hello-world` | live | — | native Rust (`cargo build --release` / `cargo run --release`); `/` (`Hi!`) and `/hello/world` (`Hello, world!`) passed |
| 3 | `rust-graphql` | live | — | native Rust resolved `nightly-2019-11-01` from `rust-toolchain`; `/` (`GraphQL Playground`) and `POST /graphql` (`Han Solo`) passed |
| 4 | `elixir_cluster` | live | — | native Elixir (`./build.sh` + Mix release); `/` (`Distributed Elixir Cluster with libcluster`) passed |
| 5 | `phoenix_hello` | live | — | native Elixir (`./build.sh` + Mix release); `/` (`Phoenix Framework`) passed |
| 6 | `phoenix-distillery` | failed, Render too | build | `mix.lock` pins Phoenix `1.4.9`, Distillery `2.1.1` and `gettext 0.17.0` (last repo commit 2021-08-31, `elixir: "~> 1.5"`). Under Elixir `1.18.4` / Erlang/OTP `28.0.2` (Render's default since 2025-06-12 per [elixir-erlang-versions](https://render.com/docs/elixir-erlang-versions)), compiling `gettext 0.17.0` fails on `defp parse_error_reason('syntax error before: ' = prefix, "<<" <> rest)`. |
| 7 | `beego-WebIM` | live | — | native Go (`go build -o app`); `/` (`Welcome to chat`) passed |
| 8 | `go-gin-web-server` | live | — | native Go (`go build -tags netgo -ldflags '-s -w' -o app`); `/room/hn` (`Server-Sent Events. Room "hn"`) passed |
| 9 | `express-hello-world-typescript` | live | — | native Node (`yarn; yarn build` / `yarn start`); `/` (`Hello from Render!`) passed |
| 10 | `hapi-quick-start` | live | — | native Node resolved `engines.node: ">=10 <11"`; `/` (`Hello, world!`) passed |
| 11 | `remix` | live | — | native Node (`free` plan, `engines.node: "16.14.2"`); `/` (`Welcome to Remix`) passed |
| 12 | `rendertron` | live | — | native Node with Puppeteer / Headless Chrome; `/_ah/health` (`OK`) and `/` (`<title>Rendertron</title>`) passed |
| 13 | `flask-hello-world` | live | — | native Python (`pip install -r requirements.txt` / `gunicorn app:app`); `/` (`Hello, World!`) passed |
| 14 | `deno` | live | — | Docker (`free` plan); `/` (`Hello from Deno!`) passed |
| 15 | `fastai-v3` | failed, Render too | build | `Dockerfile` starts `FROM python:3.8-slim-buster` and runs `apt-get update`; Debian 10 (`buster`) reached EOL and was removed from `deb.debian.org`, so `apt-get update` answers `404 Not Found` on every platform. |
| 16 | `fathom-analytics` | failed, Render too | deploy | `Dockerfile` uses `FROM usefathom/fathom:latest` (archived Fathom Lite v1.2.1 from 2019), whose pre-SCRAM Go `lib/pq` driver fails against PostgreSQL 16 with `pq: unknown authentication response: 10` (`SCRAM-SHA-256`). Render Postgres defaults to PostgreSQL 18 (major versions 13–18 available for new instances, where 14+ default to `scram-sha-256`). |
| 17 | `gotify-server` | live | — | Docker + companion Postgres (`gotify`/`gotify`, `GOTIFY_DATABASE_CONNECTION`); `/health` (`"health":"green"`) passed |
| 18 | `php-laravel-docker` | live | — | Docker (Laravel 11) + companion Postgres (`DATABASE_URL`, `DB_CONNECTION=pgsql`, `APP_KEY`); `/` (`<title>Laravel</title>`) passed |
| 19 | `vapor` | live | — | Docker (Swift 5.5); `/ping` (`123`) passed |
| 20 | `webdis` | live | — | Docker + companion Key Value (`REDIS_HOST`, `REDIS_PORT`); `/SET/hello/world` (`OK`) and `/GET/hello` (`"world"`) passed |
| 21 | `create-react-app` | live | — | static site (`yarn; yarn build`, `build`); `/` (`<title>React App</title>`) passed |
| 22 | `docusaurus` | failed, Render too | build | `npm error code ENOENT` at repo root: Render's [deploy-docusaurus](https://render.com/docs/deploy-docusaurus) guide was rewritten for Docusaurus v2/v3 (`npm install && npm run build`, `./build`, no Root Directory), while `render-examples/docusaurus` is Docusaurus v1 with its `package.json` under `website/` and none at repo root. |
| 23 | `gatsby-starter-default` | failed, Render too | build | On bex, Yarn auto-installed dependencies (`yarn.lock`) and the build stopped at `/bin/bash: line 6: gatsby: command not found` (exit 127) because bex does not put `node_modules/.bin` on `PATH` — the same gap already filed as [w6/187](../../.pm/w6/done/187.md) (now seen on a static site as well as `blitzjs`). Locally on `node:24.22.1-bookworm` (Render's default Node) with `node_modules/.bin` on `PATH`, `gatsby build` (Gatsby 3.0 / webpack MD4 hash) fails with `Error: error:0308010C:digital envelope routines::unsupported` under OpenSSL 3. |
| 24 | `hugo-quick-start` | live | — | static site (`hugo --gc --minify`, `public`); `/` (`Deploy Hugo on Render`) passed |
| 25 | `jekyll` | live | — | static site (Ruby `3.3.14`, `bundle exec jekyll build`, `_site`); `/` (`Jekyll on Render`) passed |
| 26 | `pagecrypt` | live | — | static site (`yarn && yarn run build`, `dist`, `PASSWORD` env var); `/` (`password`) passed |
| 27 | `vue-hello-world` | live | — | static site (`yarn; yarn build`, `dist`); `/` (`<title>vue-hello-world</title>`) passed |
| 28 | `ruby-cron-job` | live | — | native Ruby cron job (`bundle install`, `bundle exec ruby main.rb`, `*/5 * * * *`); triggered run ended `successful` and app log showed `Hello World from Render!` |

**Seen across the 28 no-Blueprint guides:**

- **22 of 28 went live** across every native runtime (Rust 2/3, Elixir 2/3, Go 2/2, Node 4/4, Python 1/1, Ruby cron 1/1), Docker (5/7, including companion Postgres and Key Value wiring) and static-site generators (5/7, including Hugo, Jekyll, Create React App, Vue CLI and PageCrypt).
- **Native Rust and Elixir both work end to end on production** — including `rust-toolchain` (`nightly-2019-11-01` on `rust-graphql`), `cargo build/run --release` (`rocket-rust-hello-world`), and Phoenix Mix releases (`elixir_cluster`, `phoenix_hello`).
- **All six failures fail on Render too** because the example repositories or guides went stale: `sqlx-cli ^0.7` on latest stable Rust (`actix_todo`, rust-lang/rust#148922), Phoenix 1.4 / Distillery 2.1 / `gettext 0.17.0` on Elixir 1.18.4 (`phoenix-distillery`), EOL `python:3.8-slim-buster` (`fastai-v3`), pre-SCRAM `usefathom/fathom:latest` on PostgreSQL 14+ (`fathom-analytics`), a Docusaurus v2/v3 guide paired with a Docusaurus v1 repo (`docusaurus`), and Gatsby 3.0's MD4 webpack hash on Node 24 / OpenSSL 3 (`gatsby-starter-default`).
- **One existing bex gap surfaced again:** `gatsby-starter-default` hits [w6/187](../../.pm/w6/done/187.md) (`node_modules/.bin` not on `PATH` → `gatsby: command not found`, exit 127) on a static site build before reaching Gatsby 3's OpenSSL 3 error. No new bex-side failure class was found.

## Deploy to bex through the dashboard (w6/m662)

Every run above created Blueprints through REST (`POST /v1/blueprints` + `/approve`) or `POST /v1/services`. A template's README links to the dashboard instead: `https://dashboard.bex.co/deploy?repo=https://github.com/render-examples/<repo>`, which redirects (`307`) to `/blueprint/new?repo=…`, resolves the repository's default branch, previews the Blueprint, prompts for its `sync: false` keys, and creates and runs the initial sync on **Deploy Blueprint**.

### Templates chosen and prompt cases covered

Run on 2026-11-29 between 13:54 and 14:29 UTC in `bex-canary` as the signed-in QA user via Playwright against `https://dashboard.bex.co/deploy?repo=https://github.com/render-examples/<repo>`. Five templates went all the way to `live` through the dashboard covering every prompt shape (no prompt, 1 prompt, 6 prompts with service-level `generateValue`, 5 shared-key prompts across 3 services in a `projects:` file, and 10 prompts across 2 services in a `projects:` file with an env group and service-level `generateValue`), and a sixth run (`git-scm.com`, the only non-workflow/non-`w6/186` template in the 185-file corpus with `sync: false` inside `envVarGroups`) verified that env-group `sync: false` and env-group `generateValue` keys are never prompted.

| # | Template | Default branch | Prompt cases covered | Expected `requiredManualEnvVars` | Prompts shown on `/blueprint/new` | Must not be prompted (`envVarGroups` `sync: false` / `generateValue`) |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | `express-hello-world` | `main` | No prompt (baseline) | none (0) | 0 | — |
| 2 | `flue` | `main` | One prompt | 1 (`flue-agents`: `ANTHROPIC_API_KEY`) | 1 (`ANTHROPIC_API_KEY`) | — |
| 3 | `scalekit-render` | `main` | ≥5 prompts (6) + service `generateValue` | 6 (`render-pr-summarizer`: `OPENAI_API_KEY`, `OPENAI_BASE_URL`, `SCALEKIT_ENVIRONMENT_URL`, `SCALEKIT_CLIENT_ID`, `SCALEKIT_CLIENT_SECRET`, `PUBLIC_BASE_URL`) | 6 (exact match) | `render-pr-summarizer`: `SESSION_SECRET` (`generateValue`) |
| 4 | `create-context-graph` | `main` | ≥5 prompts (5 across 3 services with shared keys) + `projects:` | 5 (`ccg-demo-neo4j`: `NEO4J_AUTH`; `ccg-demo-backend` & `ccg-demo-seed`: `NEO4J_PASSWORD`, `ANTHROPIC_API_KEY`) | 3 deduplicated keys (`NEO4J_PASSWORD`, `ANTHROPIC_API_KEY`, `NEO4J_AUTH`) — see [w6/195](../../.pm/w6/done/195.md) | — |
| 5 | `full-stack-fastapi-template` | `main` | ≥5 prompts (10 across 2 services) + `projects:` + env group + service `generateValue` | 10 (`fastapi-backend` ×9, `fastapi-frontend`: `VITE_API_URL`) | 10 (exact match) | `fastapi-backend`: `SECRET_KEY` (`generateValue`) |
| 6 | `git-scm.com` (companion check) | `main` | No prompt; `sync: false` inside `envVarGroups`; env-group `generateValue` | none (0) | 0 | `git-scm-shared`: `GITHUB_API_TOKEN`, `BONSAI_URL` (`sync: false`); `SECRET_KEY_BASE` (`generateValue`) |

### Results of the dashboard runs

Every one of the five main templates redirected `307` from `/deploy?repo=…` to `/blueprint/new?repo=…`, prefilled Name, Branch (`main`) and Blueprint Path (`render.yaml`), kept prompt values out of the URL and `history.state`, ran the initial sync to `success` on clicking **Deploy Blueprint** with no extra Approve gate, brought every resource to `live` / `available`, read back every entered env var with `200` and exact value match (`GET /v1/services/{id}/env-vars/{key}`), and asked for **zero** prompts on a subsequent dashboard **Manual sync** (`Resources already up to date`).

| # | Template | Pin | Outcome | Env read-back & non-prompt checks | Live check & Manual sync |
| --- | --- | --- | --- | --- | --- |
| 1 | `express-hello-world` | `9444905dee6d` (`d708149620`) | live (234 s) | 0 prompts | `GET /` `200` (`Hello from Render!`); Manual sync: `Resources already up to date` (0 prompts) |
| 2 | `flue` | `9444905dee6d` (`d708149620`) | live (330 s) | 1/1 matched (`flue-agents:ANTHROPIC_API_KEY`) | `GET /health` `200` (`{"status":"ok"}`); Manual sync: `Resources already up to date` (0 prompts) |
| 3 | `scalekit-render` | `2b53f15d5bfa` (`48571bdd9c`) | live (165 s) | 6/6 matched on `render-pr-summarizer`; `SESSION_SECRET` omitted from prompts | `GET /health` `200` (`{"status":"ok"}`); Manual sync: `Resources already up to date` (0 prompts) |
| 4 | `create-context-graph` | `2b53f15d5bfa` (`48571bdd9c`) | live (957 s, all 4 services `live`) | 5/5 `(service, key)` pairs matched across `ccg-demo-neo4j`, `ccg-demo-backend`, `ccg-demo-seed` (deduplicated inputs propagated to both services; [w6/195](../../.pm/w6/done/195.md)) | `ccg-demo-frontend` `GET /` `200` (`Healthcare Context Graph`), `ccg-demo-backend` `GET /health` `200` (`{"status":"degraded","neo4j":false,…}`); Manual sync: `Resources already up to date` (0 prompts) |
| 5 | `full-stack-fastapi-template` | `2b53f15d5bfa` (`48571bdd9c`) | live (526 s, Postgres `available`, 2 services `live`) | 10/10 matched across `fastapi-backend` (9) and `fastapi-frontend` (1); `SECRET_KEY` omitted from prompts and generated (44 chars) | `fastapi-backend` `GET /api/v1/utils/health-check/` `200` (`true`), `fastapi-frontend` `GET /` `200` (`Full Stack FastAPI Project`); Manual sync: `Resources already up to date` (0 prompts) |
| 6 | `git-scm.com` (companion) | `9444905dee6d` (`d708149620`) | 4/5 resources `available`/`live`; `git-scm.com` web `build_failed` (Rails 6.0 `bin/render-build.sh`) | 0 prompts; `GET /v1/env-groups/{id}` confirmed `git-scm-shared` held only `SECRET_KEY_BASE` (omitting `GITHUB_API_TOKEN` and `BONSAI_URL`) | Manual sync: `Resources already up to date` (0 prompts); Blueprint preview showed normalized slug `git-scm-com` instead of `git-scm.com` (matches [w6/190](../../.pm/w6/done/190.md) / [w6/193](../../.pm/w6/done/193.md)) |

### Comparison with Render's Deploy to Render flow, desktop & 390 px, and `w21/009` wizard check

Each step was compared against [Deploy to Render](https://render.com/docs/deploy-to-render), the [Blueprint spec's `sync: false`](https://render.com/docs/blueprint-spec), and Render's live `/blueprint/new` dashboard bundle at desktop (`1440×900`) and narrow mobile (`390×844`):

- **Responsive layout & large prompt forms (`w21/009` wizard-form bullet):** Checked `full-stack-fastapi-template` (10 `sync: false` vars at `390×844`) and `render-examples/DeepTutor-on-Render` (29 `sync: false` vars at both `1440×900` and `390×844`), plus `bex-co/beancount-io/tree/bex-deploy&path=bex.yaml` (live preview valid, 6 resources, 0 `sync: false` prompts since `bex.yaml` now uses `generateValue: true`). At both widths: zero horizontal overflow (`docOverflowX: 0`, `scrollerOverflowX: 0`), zero clipped labels or overflowing inputs, all 29 typed values preserved across scroll, sticky **Deploy Blueprint** footer remained visible and reachable, and zero typed values leaked into the URL or `history.state`. Recorded on [w21/009](../../.pm/w21/blocked/009.md#wizard-form-bullet-covered-2026-11-29-w6m662) without touching its new-account steps or gate.
- **Drifts filed:**
  - [w6/194](../../.pm/w6/done/194.md): `/blueprint/new` evaluates `!branch.trim()` before `previewLoading` (`new-blueprint-page.tsx:205,500`), briefly flashing `"Select a repository and branch to preview the Blueprint file."` and `"Enter a branch to continue."` while resolving the default branch of a `/deploy?repo=…` link.
  - [w6/195](../../.pm/w6/done/195.md): `syncFalseVarsFromBlueprintIR` (`blueprint.go:2723-2742`) flattens and deduplicates `sync: false` keys across services without service labels, collapsing `create-context-graph`'s 5 `requiredManualEnvVars` into 3 bare keys and placing the prompt box below the fold instead of nesting per-service Key/Value rows under each service's plan row as Render's `/blueprint/new` does.
  - [w6/196](../../.pm/w6/done/196.md): both `NewBlueprintPage` and `ApproveSync` render `sync: false` inputs as permanently masked `<Input type="password">` with no reveal-on-focus/hover toggle and no empty-field **Generate** button (Render's `tSe` reveals on focus/hover and offers Generate while empty).
- **Cleanup:** every Blueprint, service, Postgres, Key Value, environment group and project created across all six runs was deleted by ID and confirmed `404`; a final listing of `bex-canary` confirmed only pre-existing fixtures remained. The run-minted API key was revoked (`revokeApiKey: true`) and the QA session logged out.

## Weekly production run (w6/m663)

[`.github/workflows/render-examples-live.yml`](../../.github/workflows/render-examples-live.yml) runs on production in `bex-canary` every Monday at 07:13 UTC and on `workflow_dispatch`, sharing `deploy-canary.yml`'s `deploy-canary` concurrency group in `production-observe` and registering a 216 h drift window in [`scripts/ci-schedule-drift.sh`](../../scripts/ci-schedule-drift.sh).

- **Fixed set and changed-template rule ([`scripts/render-examples-live-weekly.txt`](../../scripts/render-examples-live-weekly.txt)):** 8 passing templates (`express-hello-world`, `fastapi`, `go-web-server`, `vuepress`, `postgrest`, `ioredis`, `pg_pinecone_render`, `webhook-playground`) covering web, static, private, worker, cron, free and paid Postgres, Key Value, persistent disk, pre-deploy, and every runtime, plus up to 3 unarchived `render-examples` repositories whose `render.yaml`/`render.yml` changed in the last 7 days (newest push first, excluding templates already in the fixed set, service-level `sync: false` templates, and `DO_NOT_DO` non-goals `type: workflow` / enabled previews) — at most 11 creates per run.
- **Runner, skips and issue lifecycle ([`scripts/render_examples_live_weekly.py`](../../scripts/render_examples_live_weekly.py)):** exchanges `BEX_CANARY_API_KEY` via `scripts/lib/canary-api.sh` (asserting `BEX_CANARY_WORKSPACE_ID` before the first create and refreshing the bearer token per template), treats one-free-Postgres, GitHub rate-limit (`w6/185`) and changed-template asked-for-values refusals as skips (never failing the job, while exit 3 cleanup residue always fails), and keeps one GitHub issue per failing template (`render-examples-live: <template> fails`, label `render-examples-live`), commenting on repeat failures and closing it on the next passing run.
- **First dispatched runs on production (2026-11-29, pin `2b53f15d5bfa`):**
  - **Broken-check lifecycle (`express-hello-world`):** run `46280754434` (`checks_override`) failed at `check`, cleaned up (`cleanup: ok, deleted the Blueprint and 1 resource(s)`), and opened `#290`; run `46281666299` commented on `#290` without opening a duplicate; run `46282635213` passed and closed `#290`.
  - **Real cross-region peer catch (`pg_pinecone_render`):** run `46282635213` and rerun `46286433597` surfaced that `scripts/render-examples-live.sh` created its `busybox` peer in the default region (`frankfurt`) while `pg_pinecone_render` declares `region: oregon`, which `w4/m712` (`c92ab66019`) now isolates over the private network — opening and commenting on `#291`. `9968fc84cb` updated `scripts/render-examples-live.sh` to place the peer in the private service's `serviceDetails.region`, and run `46287307570` passed in 1m23s and closed `#291`.
  - **Full default weekly dispatch (run `46287712707`, 17:06–17:41 UTC, `success`):** **9/9 live** (`express-hello-world`, `fastapi`, `go-web-server`, `vuepress`, `postgrest`, `ioredis`, `pg_pinecone_render`, `webhook-playground` fixed + `wrapped-for-linkedin` changed; `pydantic-software-factory` excluded for `type: workflow`), 0 skipped, 0 failed, 0 open issues. Every template reported `cleanup: ok`, and a post-run GraphQL listing of `bex-canary` confirmed 0 Blueprints, 0 databases, and zero `render-examples-live-*` services, Key Values, or projects remaining.
