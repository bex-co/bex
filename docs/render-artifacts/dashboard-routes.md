# Render dashboard URL scheme (route compatibility)

**Captured:** 2026-07-16 · **Method:** primary-source code reading of Render's official open-source CLI ([`render-oss/cli`](https://github.com/render-oss/cli), `pkg/dashboard/dashboard.go` — the switch that constructs every "open in dashboard" URL), corroborated by live `dashboard.render.com` URLs already captured in this repo's earlier authenticated walks (w3-routine/m3, w5/m13, w5/m32, w9-routine/m1) and public web evidence. The design source for bex's Render-shaped dashboard route aliases and for bex-api's `dashboardUrl` metadata shape (`w5/m39`). Since w3-routine/m704, [Render's URL inventory](#renders-url-inventory) below lists every path Render's dashboard bundle builds or routes, and a weekly job checks it against the bundle.

## Why this matters

Render's API returns `dashboardUrl` values in these shapes, Render's official CLI **constructs** them client-side from its configured dashboard origin (so the unmodified CLI pointed at bex — bex's fifth surface, [cli-compatibility-checklist.md](../cli-compatibility-checklist.md) — mints them against bex's dashboard), and users/agents paste them from habit. bex already mints Render's exact id prefixes (`lego/backend/internal/id/id.go`: `srv-`, `dpg-`, `red-`, `prj-`, `evg-`, `dep-`, …), so path segments are the entire compatibility surface.

## Resource → path map

`<dashboard>/{segment}/{id}`; deploys nest as `/{segment}/{srv-id}/deploys/{dep-id}`. Unknown service types fall back to `web` in the CLI — so bex must accept **any** `srv-` id under **every** service segment, never validating segment ↔ service type.

| Resource | Render path | Evidence | bex canonical route (pre-m39) | m39 disposition |
| --- | --- | --- | --- | --- |
| Web service | `/web/{srv-id}` | CLI switch; live `dashboard.render.com/web/srv-ck99r5ldrqvc73bkdu6g`; repo captures (w3-routine/m3, w9-routine/m1) | `/services/$serviceId` | alias → redirect |
| Background worker | `/worker/{srv-id}` | CLI switch | `/services/$serviceId` | alias → redirect |
| Private service | `/pserv/{srv-id}` | CLI switch | `/services/$serviceId` | alias → redirect |
| Static site | `/static/{srv-id}` | CLI switch | `/services/$serviceId` | alias → redirect |
| Cron job | `/cron/{srv-id}` | CLI switch | `/services/$serviceId` | alias → redirect |
| Deploy | `/{segment}/{srv-id}/deploys/{dep-id}` | CLI switch; live `…/web/srv-cr1aprdds78s739qrbg0/deploys/dep-d9bb06vlk1mc73fgp9pg` (w9-routine/m1) | `/services/$serviceId/deploys/$deployId` | alias → redirect (sub-path preserved) |
| Postgres | `/d/{dpg-id}` | CLI switch | `/databases/$databaseId` | alias → redirect |
| Key Value | `/r/{red-id}` | CLI switch (legacy Redis segment) | `/keyvalue/$keyValueId` | alias → redirect |
| Project | `/project/{prj-id}` | repo capture (`project.$projectId.index.tsx` cites it) | `/project/$projectId` | already matches |
| Env group | `/env-group/{evg-id}` (the list is `/env-groups`) | verified 2026-11-27 in Render's dashboard bundle (`index-D5V4ZgbE.js` routes `/env-group/:id` and `/env-group/*`; the `urls` chunk builds `` `/env-group/${e.id}` ``); list page `dashboard.render.com/env-groups` (live link, 2026-07-16) | `/env-groups/$groupId` | alias → redirect (w3-routine/m705; query and hash kept). Until 2026-11-27 this row read the plural path, inferred, as already matching |
| Blueprint | `/blueprint/{exs-id}`, with `/resources`, `/syncs`, `/sync/{syncId}` and `/settings` | verified 2026-11-26 in Render's dashboard bundle (`index-D5V4ZgbE.js`, the `iac-source-app` routes; [blueprint-pages.md](blueprint-pages.md)); list `dashboard.render.com/blueprints` + `blueprint/new` (create) are live | `/blueprints/$blueprintId` | alias → redirect (w3-routine/m677; sub-path, query and hash kept; `/blueprint/new` stays the create page); a sync's own page `/blueprints/$blueprintId/sync/$syncId` (w3-routine/m678) |
| Workflow | `/wf/{id}` | CLI switch | — | non-goal (workflows off-roadmap, `.pm/DO_NOT_DO.md`) |

## Service sub-tab map

Render's service route table (its `v0` in `index-D5V4ZgbE.js`, read 2026-11-27) serves every service segment it routes, `/web`, `/pserv`, `/worker` and `/static`; a cron job has a table of its own ([cron-dashboard.md](cron-dashboard.md)). Each Render sub-path and the bex page it opens (w3-routine/m707; earlier rows from the w3-routine/m3, w5/m13 and w9-routine/m1 captures and the m32 walk, [dashboard-walk/services.md](dashboard-walk/services.md)):

| Render sub-path | Render's page | bex | Note |
| --- | --- | --- | --- |
| (root) | Deploys | `services.$serviceId.index.tsx` → Deploys | match (w5/m36; a static site's `/static/<id>/deploys` since w4/841, Events before); a cron job's Runs |
| `*` (any other) | the root, or Settings for a member who may not view events | `services.$serviceId.$` → the type's primary tab | match (w3-routine/m707) |
| `events` | Events | `services.$serviceId.events.tsx` | match; `?et=` [below](#renders-deep-link-queries) |
| `logs` | Logs | `services.$serviceId.logs.tsx` | match; `?t=`, `?q=`, `?l=`, `?r=` [below](#renders-deep-link-queries) |
| `env` | Environment | `services.$serviceId.env.tsx` | match |
| `headers`, `redirects` | a static site's Headers and Redirects/Rewrites | `…headers.tsx`, `…redirects.tsx` | match |
| `shell` | Shell | `services.$serviceId.shell.tsx` | match (w2/m55) |
| `shell/:instanceId` | Shell on that instance, named by its id's last segment | `services.$serviceId.shell.$instance.tsx` | match (w1/m691, [shell-page.md](shell-page.md)): `?instance=<instance id>`, bex's form until then, moves into the path |
| `metrics` | Metrics | `services.$serviceId.metrics.tsx` | match; `?t=` [below](#renders-deep-link-queries) |
| `metrics/:period` | Metrics, its path rewritten to `?t=<range>` from the period table below | `/metrics?range=<range>` | match (w3-routine/m707) |
| `settings` | Settings | `services.$serviceId.settings.tsx` | match |
| `builds/:buildId` | the failed deploy of that build among the ten most recent, else the root with `?et=DeployEnded` | `services.$serviceId.builds.$.tsx`: a cron job's deploy; another type's failed deploy that ran the build, matched by its build's `bld-` id (w6/m1167), its `dep-` id or a Build Source's `bld-` id, else its root, Deploys, with `?et=DeployEnded` (`redirectFailedBuild`) | match (w3-routine/m554 for a cron job, w4/836 for a static site, w4/839 for a web service, private service and background worker) |
| `deploys` | Deploys | `services.$serviceId.deploys.index.tsx` | match; a static site's `static.$serviceId.deploys.index.tsx`, its sidebar's first entry since w4/841 |
| `deploys/:deployId/*` | the deploy's page; `rollback` its Confirm Rollback | `…deploys.$deployId.tsx`, its `rollback` page; another sub-path the deploy's page | match (w1/m646, w3-routine/m707) |
| `disks` | Disk | `services.$serviceId.disk.tsx` | match (w3-routine/m707): bex's path is singular |
| `plan` | the plan chooser | `services.$serviceId.plan.tsx` → Compute; a cron job's own plan page | match (w6/m483, w3-routine/105) |
| `scaling` | Scaling | `services.$serviceId.scaling.tsx` → `/compute#manual-scaling` | match (w6/m483) |
| `compute` | Compute | `services.$serviceId.compute.tsx` | match ([compute-page.md](compute-page.md)) |
| `jobs` | One-Off Jobs | `services.$serviceId.jobs.tsx` (web, private, worker and cron; none for a static site) | match (w6/m999) |
| `pulls`, `previews` | Previews | the service's root | non-goal (DO_NOT_DO: PR preview environments) |
| `sharing` | Render's deprecated per-resource sharing | the service's root | flagged (`grandfather-owners-into-sharing`) |

The aliases copy the sub-path, `/web/{srv-id}/<rest>` (and `worker`, `pserv`, `cron`) → `/services/{srv-id}/<rest>` with the query and hash, and the canonical tree maps the names that are not bex's: `services.$serviceId.$` and `static.$serviceId.$` land Render's `disks`, `metrics/:period` and a deploy's sub-paths on bex's pages (`serviceSubpathLanding`; `shell/:instanceId` is a page of its own since w1/m691), as a datastore's tree does (w3-routine/m641, w3-routine/m649). Until w3-routine/m707 the alias relied on the names agreeing, and those three and `shell/:instanceId` reached bex's not-found page. Render serves the same table under `/static/<id>`; bex's static-site tree has Events, Deploys, Environment, Headers, Redirects, Logs (reached by URL, as Render's sidebar lists none for a static site, w4/828), Metrics and Settings, so `static.$serviceId.$` opens `metrics/:period` and a deploy's sub-paths there and lands any other page on the static site's root, its Deploys (Events until w4/841), while a service of another type under `/static/` goes to its page under `/services`.

### Render's legacy Metrics periods

Render's `/metrics/:period` predates its `?t=` window. Its `xSe` replaces the period in the path with `?t=` from this table (`eC`, in its `service-metrics-utils` chunk), and drops a period the table lacks, which opens the default window (Last 12 hours). bex opens the same window on every Metrics page that has the route: a service's, a static site's, a Postgres database's and a Key Value instance's.

| Period             | Window |
| ------------------ | ------ |
| `5m`, `15m`, `30m` | `30m`  |
| `1h`               | `1h`   |
| `4h`               | `4h`   |
| `12h`              | `12h`  |
| `24h`              | `24h`  |
| `2d`               | `2d`   |
| `1w`               | `7d`   |

### Render's deep-link queries

Render keeps a page's filters in its URL, under short keys (its `log-filters`, `src` and `serviceEventsPicker` chunks), and its own cards link them. bex reads them on entry; its own keys win when a link carries both, and Render's leave the URL at the page's first write (w7/m42, w3-routine/m707) — except Events' `et` (w3-routine/160) Metrics' filter keys `i`, `u`, `a`, `r`, `l`, `s`, `h`, `p` (w3-routine/161) and Metrics' `event` (w37/006), which bex keeps synced in the URL as each control changes, and Metrics' `ares` and `rres` (w22/108), which stay in the URL as Render's do.

| Page | Render key | Value | bex |
| --- | --- | --- | --- |
| Logs | `t` | `all`, `app`, `request` | `type` (w7/m42) |
| Logs | `q` | the search text | `text` on service, Postgres and Key Value Logs (w3-routine/m707, w3-routine/163) |
| Logs | `l` | JSON `[[label, value], …]`, labels `INSTANCE`, `LEVEL`, `METHOD`, `STATUS_CODE`, `HOST`, `PATH` | `instance`, `level`, `method`, `statusCode`, `host`, `path` on service Logs (w3-routine/m707), and `instance`, `level` on Postgres and Key Value Logs (w3-routine/163): each label's first value; another label is dropped |
| Logs | `r` | `live`, a preset, or `YYYY-MM-DD@HH:mm:ss~YYYY-MM-DD@HH:mm:ss` in UTC | `range`: Live tail (w3-routine/m537), a preset (w7/m42), or the custom window on service, Postgres and Key Value Logs (w3-routine/m707, w3-routine/163) |
| Logs | `m`, `c`, `p` | full-screen mode, and View in context's line id and time | not read: bex's View in context writes its own `contextLine` |
| Metrics | `t` | a preset, or `<startMs>,<endMs>` | `range`, or the custom window, on every Metrics page (w3-routine/m707) |
| Metrics | `i`, `u`, `a`, `r`, `l`, `s`, `h`, `p` | instances (`<slug>-<suffix>`), unit (`total`), app aggregation (`min`/`max`/`avg`), request group by (`status_code`/`method`/`host`), response percentile (`all`/`p50`/`p75`/`p99`), status codes, hosts, paths | service and static-site Metrics read and write each non-default key back in Render's spelling (`parseServiceMetricsSearch`, w3-routine/161); `i` maps `<slug>-<suffix>` onto `<serviceId>-<suffix>` and writes `<slug>-<suffix>` back; `s`, `h` and `p` take the first valid entry (single-value controls); invalid or default values are ignored/omitted |
| Metrics | `ares`, `rres` | app/request resolution overrides, in seconds | service and static-site Metrics read a positive integer and keep it in the URL, and it replaces the app or request step on every range, as on Render (w22/108); another value is dropped |
| Metrics | `m` | selected metrics | ignored and cleared on write: bex has no UI control for it (w3-routine/161) |
| Metrics | `event` | the selected event's timestamp | service and static-site Metrics read and write it as Render's: a single event's badge or the event timeline selects the event, a link naming one opens the timeline on it, and one naming none of the window's events is dropped once they have all loaded (w37/006) |
| Events | `et` | comma-separated GraphQL type names, `DeployEnded,ServerFailed` | the filter reads and writes `et` (`eventTypesHiddenBy` / `eventTypesQueryFor`; Render's `ExtraInstancesChanged` is bex's `instance_count_changed`, types absent from Render's GraphQL `ServiceEvent` union keep bex's snake_case name, and choosing every type or none removes the key: w3-routine/m707, w3-routine/160) |

Render's own links into them: an Instance failed event's Debug menu links `…/logs?l=[["INSTANCE","<instance id>"]]&r=<an hour before>~<a minute after>`, `…/metrics?i=<slug>-<suffix>&t=<startMs>,<endMs>` and `…/shell/<suffix>` (bex's Debug menu links the same instance and windows, disabling SSH when the instance is no longer running: w3-routine/162); a cron run links `…/logs?r=<its window>`, and Run now opens `…/logs?r=live`; Metrics' Open in logs carries its window into Logs' `r`. Postgres and Key Value Logs read `l` (`LEVEL`, `INSTANCE`), `q` and `r` (presets, `live`, and custom windows) the same way, with bex's keys winning and Render's leaving the URL at the first write (w3-routine/163).

## Decision (w5/m39)

bex's `/services/...`, `/databases/...`, `/keyvalue/...` routes stay **canonical** (internal links, tests, and docs unchanged); Render-shaped paths are thin **redirect aliases**. Since w1/m46 the `/services/{id}` segment carries the minted `srv-…` id (GraphQL emits it, so the dashboard links by it — matching Render's own id-addressed URLs); the service NAME still resolves as an inbound fallback, so pre-m46 bookmarks keep landing. bex-api's emitted `dashboardUrl` flips to the Render shape — type-aware segment for services (`web`/`worker`/`pserv`/`static`/`cron`, fallback `web`), `/d/` for Postgres, `/r/` for Key Value — so API responses are byte-shape-compatible with Render's and the redirect makes every emitted link land.

## Workspace / user / create scheme (2026-07-16 live probes, w1/m45)

Authenticated probes on `dashboard.render.com`, extending the resource-deep-link capture above with the shapes it never covered:

| Render URL | Live behavior (evidence) | bex pre-m45 | m45 disposition |
| --- | --- | --- | --- |
| `/w/settings` | canonicalizes to `/w/{tea-id}/settings` — Render resolves the caller's current workspace into the URL (header "Workspace settings" nav link mints the id-less form) | 404 | `w.$` alias → `/workspace/settings` |
| `/w/{tea-id}/settings` | workspace settings, workspace named by the URL | 404 | `w.$` alias: select that workspace (membership-checked — a foreign id is refused, never silently shown as the caller's own), then `/workspace/settings` |
| `/w/{tea-id}/billing` | workspace billing (sidebar Workspace → Billing) | 404 | same selection, land on `/usage` (bex's deliberate usage-not-billing counterpart, ADR023) |
| `/billing/update-plan` | plan-change page (upgrade CTAs sitewide) | 404 | alias → `/workspace/settings?plan=change` (the plan dialog then); Render's own plan page since w3-routine/m708 |
| `/settings` | canonicalizes to `/u/{usr-id}/settings` — account settings are user-scoped; one long page (Profile / Appearance / Account Security / CLI Tokens / API Keys / SSH Public Keys / PR Requests), no sub-URLs | `/settings` works (matches the inbound shape); `/u/…` 404 | `u.$` alias → `/settings` (page is caller-scoped; per the m39 rule, never validate the id) |
| `/web/new`, `/static/new`, `/pserv/new`, `/cron/new`, `/worker/new` | New-menu service creates live under the type segment | served at these paths (2026-11-22; one `_serviceCreate` layout, so a type switch keeps the draft); the old `/services/new?type=…` redirects here | match |
| `/d/new` | New menu's "Postgres" entry | **broken**: the `d.$` alias redirected it to nonexistent `/databases/new` → 404 catch-all | special-cased to the database create landing |
| `/new/database`, `/new/redis`, `/new/project` | New-menu datastore/project creates live under `/new/` | 404 | `/new/redis` and `/new/database` are the create pages (2026-11-22; the old `/keyvalue/new` and `/?new=database` redirect to them); project → the URL-owned create dialog on `/` (`?new=project`) |
| `/workflow/new`, `/wf/{id}` | New menu / CLI switch | 404 | non-goal (workflows off-roadmap) |
| `/login`, `/register` | auth pages | `/auth/login`, `/auth/sign-up` | thin redirects (query/hash preserved — an `?invite=` token must survive) |
| `/private-links`, `/dedicated-ips`, `/invites`, `/documents` | sidebar/footer pages | 404 | `/observability` is built (w6/m1004: Log Streams and Metrics Stream); `/dedicated-ips` and `/private-links` are non-goals (`.pm/DO_NOT_DO.md`; the user signed off private links on 2026-12-29); `/invites` (the referral program) is `n/a`; `/documents`, Render's Compliance and Documents page, is served since 2027-01-01 with an empty list that nothing links to, and stays a gap until `w4/m1211` puts the GDPR DPA on it; the audit reports are a signed-off divergence ([ADR018 § Identity, workspaces & account](../ADR018/identity-workspaces-account.md): Compliance and Documents page). [Render's URL inventory](#renders-url-inventory) has each row |

## Sidebar navigation (2026-07-16 live probes, w1/m45)

**Global sidebar** — identical on `/`, workspace settings, and account settings: ungrouped **Projects** (`/`), **Blueprints**, **Environment Groups**; group **Integrations** — Observability, Webhooks, Notifications; group **Networking** — Private Links, Dedicated IPs, Network Access; group **Workspace** — Billing, Settings; footer — Changelog, Invite a friend, Contact support, Render Status. bex mapping (m45, updated w3-routine/155): keep the ungrouped section; Integrations carries Webhooks + Notifications only (Observability = drains non-goal); Networking carries Network Access (`/network-access`; Private Links, signed off by the user on 2026-12-29, and Dedicated IPs are non-goals); Workspace carries Billing + Settings; the footer is out of scope (not capability navigation).

**Service pages** — Render **replaces** the global sidebar with a resource-scoped one: a "Dashboard" back link (`/`), then **Events**, **Settings**, group **Monitor** — Logs, Metrics; group **Manage** — Environment, Shell, Scaling, Previews, Disk, One-Off Jobs. Notably **no Deploys entry**: the service root (`/{seg}/{id}`) _is_ the deploy history. bex mapping (m45 + running-instance SSH follow-up): the same sidebar-swap pattern (precedent: the project sidebar), with Events / Settings, Monitor{Logs, Metrics}, Manage{Environment, Shell, Scaling, Plan (bex-only)}. bex's Shell route presents its copy-ready running-instance SSH command and SSH-key setup; it does not implement Render's browser-hosted terminal or ephemeral cron shell. Previews remains a non-goal; Disk and One-Off Jobs (w6/m999) have shipped since. **Since 2026-12-11 (w4/841)** Render's public dashboard bundle (entry `index-srwP8GAU.js`; its `KW`) builds one service sidebar for every type: Deploys (selected on the bare URL, a deploy's page and its Confirm Rollback) and Settings; Monitor: Events, Logs (not for a static site), Metrics; Manage: Compute (not for a static site), Environment, Shell (not for a static site), Previews, Disk (not for a static site), One-Off Jobs (behind a type check), and a static site's Redirects/Rewrites and Headers. Its `*` route draws the Deploys list at the bare URL. bex's static site reads Deploys, Settings / Monitor: Events, Metrics / Manage: Environment, Redirects/Rewrites, Headers and lands its bare URL on Deploys ([static-site-page-walk.md](static-site-page-walk.md)). **Since 2026-12-11 (w4/843)** bex's web service, private service and background worker follow the same `KW` order: Deploys, Settings / Monitor: Events, Logs, Metrics / Manage: Compute, Environment, Shell, Disk, One-Off Jobs (w6/m999), Previews being a DO_NOT_DO non-goal. A cron job keeps the sidebar of its own ([cron-dashboard.md](cron-dashboard.md)).

**Datastore pages** — a Postgres database's sidebar is Info / Monitor: Logs, Metrics / Manage: Plan, Apps, Recovery, each page at its own `/d/<id>/<page>` ([postgres-dashboard.md](postgres-dashboard.md)). bex matches it since w3-routine/m641: the same sidebar and pages at `/databases/<id>/<page>`, the bare URL and `/info` on Info, and the old `?tab=logs` and section anchors landing on their page. The m32 walk had ruled bex's consolidated `?tab=` page an IA-only difference ("not a gap"); that ruling predated the parity-first rule, was never signed off in ADR018, and no longer stands. A Key Value instance's sidebar is Info / Monitor: Logs, Metrics, each page at its own `/r/<id>/<page>`, with `/plan` a full-page plan chooser ([key-value.md § Pages](key-value.md#pages-sidebar-routes-and-info-w3-routinem649-2026-11-25)). bex matches it since w3-routine/m649: the same sidebar and pages at `/keyvalue/<id>/<page>`, the bare URL and `/info` on Info, `/plan` on Info's plan card, and the old `?tab=logs`, `?tab=metrics` and section anchors landing on their page.

**Blueprint pages** — a Blueprint's sidebar is Resources, Syncs and Settings in one group with no label, under a **Blueprints** back link, each page at its own `/blueprint/<id>/<page>`, with Resources also the bare URL's page and Syncs also open on a sync's own `/sync/<syncId>` ([blueprint-pages.md](blueprint-pages.md)). bex matches it since w3-routine/m677: the same sidebar and pages at `/blueprints/<id>/<page>`, Render's `/blueprint/<id>/…` redirecting there, a sync's own page at `/sync/<id>` with Syncs open in the sidebar (w3-routine/m678), and the header's one action, Manual sync.

## Render's URL inventory

Every path Render's dashboard bundle builds or routes, with what bex does about each (w3-routine/m704). Read 2026-11-27 from the bundle whose entry is `index-D5V4ZgbE.js`: 459 chunks and 385 URL patterns.

`scripts/render-dashboard-ops.sh list` collects them from four places, crawling the bundle as [dashboard-operations.md](dashboard-operations.md) describes. It reads the chunks as text and never runs them.

- **builder**: each export of the `urls-*.js` chunk, Render's one builder per page (`` e=>`/env-group/${e.id}` ``), called with run-time arguments. 159 of its 185 declarations build a path; the rest are helpers (URL checks, a query-string builder) and bare segments (`rollback`, `team-invite`).
- **route**: each route object's `path` in Render's router tables, a child joined to its parent as React Router matches it. A path is often a builder call or a constant imported from the `urls` chunk under a local name (`path:na(':serviceTypeSlug')`, a TypeScript enum for the service types), and the parser resolves both.
- **link**: a `path` elsewhere that evaluates to a dashboard path, such as the New menu's entries (`{title:'Web Service', path:na(al.web)}`). The key also holds form-field paths and log filters, so nothing else under it counts.
- **nav**: side navigation's `hrefPatterns`, the paths that select a sidebar entry.

Patterns are normalized. A segment known only at run time, or a router's `:name`, reads `:param`, and a trailing `*` stays. The query is split off, and `list` records its parameter names (`plan` on `/billing/update-plan`, `type` on `/select-repo`). A hash stays in the pattern, because Render links to sections of a page (`/billing#free-usage`). Assets, API paths and external URLs are not rows.

`list` also prints, under `unresolved_urls`, each route or navigation expression it could not read: route objects built by a call (the workflow routes' factory), descendant `<Routes>` inside a component (a deploy's page under `/deploys/:id/*`), and sidebar patterns built from a local variable. The weekly job prints each one as a notice and never fails on it, because none is a URL it can compare.

The `render-dashboard-ops` job in `.github/workflows/render-schema-drift.yml` fails when the bundle has a URL with no row below, when a row's URL leaves the bundle, or when a row is malformed. Rows use the [dispositions of dashboard-operations.md](dashboard-operations.md#dispositions). A `matched` or `partial` row names the bex route in its bex column, and `—` means bex has no route for the URL. The job never writes this table.

| Render URL | bex | Disposition | Pointer |
| --- | --- | --- | --- |
| `/` | `/` | matched | the projects home, `routes/index.tsx` |
| `/*` | `/$` → bex's home page | matched | `routes/$.tsx` draws the overview (`HomePage`) with the URL kept, as Render's `*` route does (w3-routine/146); dead resource links keep w3-routine/m706's not-found page |
| `/:param/:param` | the service aliases → `/services/$serviceId` | matched | w5/m39 aliases for `web`, `worker`, `pserv`, `static`, `cron` (`common/lib/render-alias.ts`) |
| `/:param/:param/definitions/*` | — | non-goal | a workflow's sidebar pattern; DO_NOT_DO: workflows & tasks |
| `/:param/:param/deploys` | the service aliases → `/services/$serviceId/deploys` | matched | w5/m39 aliases (`common/lib/render-alias.ts`) |
| `/:param/:param/deploys/:param` | the service aliases → `/services/$serviceId/deploys/$deployId` | matched | w5/m39 aliases (`common/lib/render-alias.ts`) |
| `/:param/:param/deploys/:param/*` | the service aliases → `/services/$serviceId/deploys/$deployId/…` | matched | w5/m39 aliases (`common/lib/render-alias.ts`); a sub-path other than `rollback` opens the deploy's page, as Render's `deploys/:deployId/*` does (`serviceSubpathLanding`, w3-routine/m707) |
| `/:param/:param/deploys/:param/rollback` | the service aliases → `/services/$serviceId/deploys/$deployId/rollback` | matched | w5/m39 aliases (`common/lib/render-alias.ts`) |
| `/:param/:param/logs` | the service aliases → `/services/$serviceId/logs` | matched | w5/m39 aliases (`common/lib/render-alias.ts`) |
| `/:param/:param/recommended-services/*` | the service aliases → `services.$serviceId.$` → the service's root | flagged | Render's route pattern for its detected-resources review, `repo_detection_ui`; bex has no such page (w6/255) |
| `/:param/:param/recommended-services/:param` | the service aliases → `services.$serviceId.$` → the service's root | flagged | Render's detected-resources review (`resources`, then `environment`), reached only from the deploy page's toast behind `repo_detection_ui`; bex has no such page, so `serviceSubpathLanding` lands the link on the service's own page (w6/255) |
| `/:param/:param/runs/*` | — | non-goal | a workflow's sidebar pattern; DO_NOT_DO: workflows & tasks |
| `/:param/:param/tasks/*` | — | non-goal | a workflow's sidebar pattern; DO_NOT_DO: workflows & tasks |
| `/:param/:param/versions/*` | — | non-goal | a workflow's sidebar pattern; DO_NOT_DO: workflows & tasks |
| `/:param/new` | `/web/new`, `/worker/new`, `/pserv/new`, `/static/new`, `/cron/new`; any other name `$serviceTypeSlug.new` → its create page | matched | `routes/_serviceCreate.*.new.tsx` (2026-11-22); Render's create slug table (`/postgres/new`, `/kv/new`, `/background-worker/new`, …) read case-insensitively, anything else → `/new`'s landing (`routes/$serviceTypeSlug.new.tsx`, w3-routine/m705). As Render's loader does (`cK` over `sK`, entry `index-RZDuai2Q.js`, read 2026-12-07; w1/244), another case of a type's own slug moves to the lower-case URL with the query and without the hash (`/WEB/new?x=1#h` → `/web/new?x=1`, which bex's case-blind router lands on `routes/_serviceCreate.tsx`), and every other name opens its page bare, `/env-groups/new` and `/env-group/new` included (`redirectCreateSlug`). These redirects run in the browser (the routes' `ssr` option), as Render's loader does: a server redirect cannot see the hash, and the browser would carry it to the new URL, so a direct load paints a neutral frame, or the destination's own, until the redirect. `/workflow/new` has its own row |
| `/billing` | `/billing` | matched | bex's Billing page (w5/m70) |
| `/billing#credit-balance` | `/billing#credit-balance` | matched | `features/usage/components/usage-page.tsx` |
| `/billing#free-usage` | `/billing#free-usage` → the Included usage card | matched | `usage-page.tsx` (w3-routine/m707): no card on Render's own page carries the id (its Monthly Included Usage card is `#included-usage`), so bex scrolls to the card the link names |
| `/billing#invoice-history` | `/billing#invoice-history` | matched | `features/usage/components/usage-page.tsx` |
| `/billing#payment-method` | `/billing#payment-method` | matched | `features/usage/components/usage-page.tsx` |
| `/billing#unbilled-charges` | `/billing#unbilled-charges` → the Charges card | matched | `usage-page.tsx` (w3-routine/m707): Render's Unbilled Charges card is bex's Charges |
| `/billing/*` | `billing_.$first.$` → `/billing` | matched | w1/m45 |
| `/billing/update-plan` | `billing_.update-plan` → Render's Change plan page | matched | w3-routine/m708: `?plan=` aliases and `?next=`, Enterprise as Get in touch, the plan rules from `workspacePlanChangeBlockers` before Select plan, an upgrade applied here and a downgrade sent to the confirmation ([workspace-plan-change.md](workspace-plan-change.md)) |
| `/billing/update-plan-confirm` | `billing_.update-plan-confirm` → Render's confirmation | matched | w3-routine/m708: New plan summary and, for a downgrade, the typed `sudo downgrade workspace <name>`; no `?plan=` goes to the plan page. What a downgrade changes is not listed yet: `w3-routine/165` |
| `/billing/update-plan-preview` | `billing_.update-plan-preview` → the confirmation (no `?plan=`: the plan page) | partial | w3-routine/m708: Render's plan page opens its preview only for a hard custom-domain limit and bex meters custom domains (ADR030 §16), so the flow never reaches it; a typed preview URL: `w3-routine/164` |
| `/bitbucket/exists` | — | non-goal | DO_NOT_DO: Bitbucket git-provider integration |
| `/bitbucket/login-exists` | — | non-goal | DO_NOT_DO: Bitbucket git-provider integration |
| `/blueprint/*` | `blueprint.$` → `/blueprints/…` | matched | w3-routine/m677 |
| `/blueprint/:param` | `blueprint.$` → `/blueprints/$blueprintId` | matched | w3-routine/m677 |
| `/blueprint/:param/*` | `blueprint.$` → `/blueprints/$blueprintId/…` | matched | w3-routine/m677 |
| `/blueprint/:param/resources` | `blueprint.$` → `/blueprints/$blueprintId/resources` | matched | w3-routine/m677 |
| `/blueprint/:param/settings` | `blueprint.$` → `/blueprints/$blueprintId/settings` | matched | w3-routine/m677 |
| `/blueprint/:param/sync` | `blueprint.$` → `/blueprints/$blueprintId/sync` | matched | w3-routine/m677; Syncs open in the sidebar (w3-routine/m678) |
| `/blueprint/:param/sync/:param` | `blueprint.$` → `/blueprints/$blueprintId/sync/$syncId` | matched | a sync's own page (w3-routine/m678) |
| `/blueprint/:param/syncs` | `blueprint.$` → `/blueprints/$blueprintId/syncs` | matched | w3-routine/m677 |
| `/blueprint/generate` | `/blueprint/generate` | matched | `routes/blueprint.generate.tsx` (w3-routine/m681) |
| `/blueprint/new` | `/blueprint/new` | matched | `routes/blueprint.new.tsx` (w3-routine/m681) |
| `/blueprints` | `/blueprints` | matched | `routes/blueprints.tsx` |
| `/blueprints/new` | `/blueprints/new` | matched | `routes/blueprints.new.tsx` |
| `/build-sources` | `/build-sources` | matched | `routes/build-sources.tsx` |
| `/build-sources/:param` | `/build-sources/$buildSourceId` | matched | `routes/build-sources_.$buildSourceId*.tsx` |
| `/build-sources/:param/*` | `/build-sources/$buildSourceId/…` | matched | `routes/build-sources_.$buildSourceId*.tsx` |
| `/build-sources/:param/builds` | `build-sources_.$buildSourceId.builds.index` → `/build-sources/$buildSourceId`, `?build=<id>` → `…/builds/$buildId` | matched | the builds list is the page's index and a build has its own page; the route came with w3-routine/m705, whose router test found this row answered by bex's not-found page |
| `/build-sources/:param/environment` | `/build-sources/$buildSourceId/environment` | matched | `routes/build-sources_.$buildSourceId*.tsx` |
| `/build-sources/:param/services` | `/build-sources/$buildSourceId/services` | matched | `routes/build-sources_.$buildSourceId*.tsx` |
| `/build-sources/:param/settings` | `/build-sources/$buildSourceId/settings` | matched | `routes/build-sources_.$buildSourceId*.tsx` |
| `/build-sources/new` | `/build-sources/new` | matched | `routes/build-sources_.new.tsx` |
| `/cron/:param` | `cron.$` → `/services/$serviceId` | matched | w5/m39 alias; `services.$serviceId.tsx` |
| `/cron/:param/*` | `cron.$` → `/services/$serviceId/$rest` | matched | w5/m39 alias keeps the sub-path (`common/lib/render-alias.ts`) |
| `/cron/:param/builds` | `cron.$` → `/services/$serviceId/builds` | matched | `services.$serviceId.builds.$.tsx` lands on Deploys, as Render's does (w3-routine/m554) |
| `/cron/:param/builds/*` | `cron.$` → `/services/$serviceId/builds/$` | matched | `services.$serviceId.builds.$.tsx` (w3-routine/m554) |
| `/cron/:param/builds/:param` | `cron.$` → `/services/$serviceId/builds/$` | matched | `services.$serviceId.builds.$.tsx` (w3-routine/m554) |
| `/cron/:param/deploys` | `cron.$` → `/services/$serviceId/deploys` | matched | `services.$serviceId.deploys.index.tsx` |
| `/cron/:param/deploys/*` | `cron.$` → `/services/$serviceId/deploys/…` | matched | `services.$serviceId.deploys.index.tsx` and `…deploys.$deployId.tsx` |
| `/cron/:param/deploys/:param` | `cron.$` → `/services/$serviceId/deploys/$deployId` | matched | `services.$serviceId.deploys.$deployId.tsx` |
| `/cron/:param/env` | `cron.$` → `/services/$serviceId/env` | matched | `services.$serviceId.env.tsx` |
| `/cron/:param/events` | `cron.$` → `/services/$serviceId/events` | matched | `services.$serviceId.events.tsx` |
| `/cron/:param/jobs` | `cron.$` → `/services/$serviceId/jobs` | matched | `services.$serviceId.jobs.tsx` (w6/m999; walked on production pin `a4603109f310` 2026-12-12, [one-off-jobs-page.md](one-off-jobs-page.md)) |
| `/cron/:param/logs` | `cron.$` → `/services/$serviceId/logs` | matched | `services.$serviceId.logs.tsx` |
| `/cron/:param/metrics` | `cron.$` → `/services/$serviceId/metrics` | matched | `services.$serviceId.metrics.tsx` |
| `/cron/:param/metrics/:param` | `cron.$` → `services.$serviceId.$` → `/services/$serviceId/metrics?range=…` | matched | `serviceSubpathLanding` (w3-routine/m707): the window Render's period table maps the period to |
| `/cron/:param/plan` | `cron.$` → `/services/$serviceId/plan` | matched | `services.$serviceId.plan.tsx` lands on Compute (w6/m483) |
| `/cron/:param/runs` | `cron.$` → `/services/$serviceId/runs` | matched | `services.$serviceId.runs.tsx` |
| `/cron/:param/settings` | `cron.$` → `/services/$serviceId/settings` | matched | `services.$serviceId.settings.tsx` |
| `/cron/:param/sharing` | `cron.$` → `services.$serviceId.$` → the service's root, as Render's `*` route | flagged | Render's deprecated per-resource sharing, `grandfather-owners-into-sharing` |
| `/cron/:param/shell` | `cron.$` → `/services/$serviceId/shell` | matched | `services.$serviceId.shell.tsx` opens a temporary instance of the cron job (w6/m1001; its production walk is t003) |
| `/cron/new` | `/cron/new` | matched | `routes/_serviceCreate.cron.new.tsx` (w1/m45) |
| `/d/:param` | `d.$` → `/databases/$databaseId` | matched | w5/m39 alias; `databases.$databaseId.tsx` |
| `/d/:param#delete-database` | `d.$` → `/databases/$databaseId#delete-database` → the Danger Zone section | matched | `DATABASE_HASH_ALIASES` in `features/databases/lib/database-pages.ts` (w3-routine/147): Render's delete-database anchor scrolls to `#danger-zone` on Info |
| `/d/:param/*` | `d.$` → `/databases/$databaseId/…` | matched | w5/m39 alias keeps the sub-path |
| `/d/:param/apps` | `d.$` → `/databases/$databaseId/apps` | matched | w3-routine/m641 |
| `/d/:param/high-availability-upgrade` | `d.$` → `/databases/$databaseId/plan#high-availability` | matched | `databaseSubpathLanding` (w3-routine/m641) |
| `/d/:param/info` | `d.$` → `/databases/$databaseId/info` | matched | w3-routine/m641 |
| `/d/:param/logs` | `d.$` → `/databases/$databaseId/logs` | matched | w3-routine/m641 |
| `/d/:param/metrics` | `d.$` → `/databases/$databaseId/metrics` | matched | w3-routine/m641 |
| `/d/:param/metrics/:param` | `d.$` → `/databases/$databaseId/metrics?range=…` | matched | `databaseSubpathLanding` (w3-routine/m641), on the window Render's period table maps the period to (w3-routine/m707) |
| `/d/:param/plan` | `d.$` → `/databases/$databaseId/plan` | matched | w3-routine/m641 |
| `/d/:param/recovery` | `d.$` → `/databases/$databaseId/recovery` | matched | w3-routine/m641 |
| `/d/:param/recovery/new/database` | `d.$` → `databases.$databaseId.$` → `/databases/$databaseId/recovery?restore=true` | matched | `databaseSubpathLanding` (w3-routine/148): opens the database's Recovery page with its Restore to new instance dialog open (query and hash kept; without a recovery window the Recovery page explains why) |
| `/d/:param/sharing` | — | flagged | Render's grandfathered database sharing, `share-postgres` with `grandfather-owners-into-sharing` |
| `/d/:param/upgrade` | `d.$` → `/databases/$databaseId/plan` | matched | `databaseSubpathLanding` (w3-routine/m641) |
| `/d/:param/version-upgrade` | `d.$` → `/databases/$databaseId/version-upgrade` | matched | `databases.$databaseId.version-upgrade.tsx` (w3-routine/m676) |
| `/dedicated-ips` | — | non-goal | DO_NOT_DO: dedicated outbound IPs (ADR018 parity non-goals) |
| `/dedicated-ips/*` | — | non-goal | DO_NOT_DO: dedicated outbound IPs (ADR018 parity non-goals) |
| `/dedicated-ips/:param` | — | non-goal | DO_NOT_DO: dedicated outbound IPs (ADR018 parity non-goals) |
| `/dedicated-ips/:param/*` | — | non-goal | DO_NOT_DO: dedicated outbound IPs (ADR018 parity non-goals) |
| `/dedicated-ips/:param/environments` | — | non-goal | DO_NOT_DO: dedicated outbound IPs (ADR018 parity non-goals) |
| `/dedicated-ips/:param/settings` | — | non-goal | DO_NOT_DO: dedicated outbound IPs (ADR018 parity non-goals) |
| `/dedicated-ips/new` | — | non-goal | DO_NOT_DO: dedicated outbound IPs (ADR018 parity non-goals) |
| `/device-authorization/:param` | — | n/a | the pinned Render CLI opens the `verification_uri_complete` bex-api returns (`/auth/device`), never a Render-shaped page (`pkg/client/oauth/oauth.go`) |
| `/documents` | — | gap | Render's Compliance and Documents page: the SOC 3 report and the GDPR DPA for every workspace, and under NDA the SOC 2 Type 2 report, ISO 27001 certificate and security policy for Pro and higher. `w4/m1211` builds the page with the GDPR DPA; that bex has no audit report is a signed-off divergence (ADR018 § Identity, workspaces & account: Compliance and Documents page) |
| `/documents/*` | — | gap | Render's Compliance and Documents page: the SOC 3 report and the GDPR DPA for every workspace, and under NDA the SOC 2 Type 2 report, ISO 27001 certificate and security policy for Pro and higher. `w4/m1211` builds the page with the GDPR DPA; that bex has no audit report is a signed-off divergence (ADR018 § Identity, workspaces & account: Compliance and Documents page) |
| `/email-confirm` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/email-confirm-next` | — | n/a | Render's second variant of its sign-in pages (`auth_variant: next`), an experiment beside the classic path's row |
| `/email-reset/confirm` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/env-group/*` | `env-group.$` → `/env-groups/$groupId` | matched | w3-routine/m705: Render's group has one page, so a sub-path lands on it (`routes/env-group.$.tsx`) |
| `/env-group/:param` | `env-group.$` → `/env-groups/$groupId` | matched | w3-routine/m705 (`routes/env-group.$.tsx`); query and hash kept. `/env-group/new` reaches Render's create slug loader before its group route, so it opens New Environment Group bare (w1/244) |
| `/env-groups` | `/env-groups` | matched | `routes/env-groups.tsx` |
| `/github/authorization-expired` | — | n/a | an error page of Render's own GitHub sign-in and connect callbacks; bex's are `/auth/error` and its GitHub App flow (ADR026) |
| `/github/connect-forbidden` | — | n/a | an error page of Render's own GitHub sign-in and connect callbacks; bex's are `/auth/error` and its GitHub App flow (ADR026) |
| `/github/different-account` | — | n/a | an error page of Render's own GitHub sign-in and connect callbacks; bex's are `/auth/error` and its GitHub App flow (ADR026) |
| `/github/exists` | — | n/a | an error page of Render's own GitHub sign-in and connect callbacks; bex's are `/auth/error` and its GitHub App flow (ADR026) |
| `/github/login-exists` | — | n/a | an error page of Render's own GitHub sign-in and connect callbacks; bex's are `/auth/error` and its GitHub App flow (ADR026) |
| `/gitlab/exists` | — | non-goal | DO_NOT_DO: GitLab git-provider integration |
| `/gitlab/login-exists` | — | non-goal | DO_NOT_DO: GitLab git-provider integration |
| `/i/*` | `i.$invoiceId.view.$` (Billing nav selects on `/i/*`) | matched | w3-routine/149: Render's Billing sidebar pattern (`nav-active.ts`); `/i/<id>/view/*` opens the finalized invoice view, any other sub-path falls through to the home fallback as Render's `*` route does |
| `/i/:param/view` | `/i/$invoiceId/view/$` | matched | `routes/i.$invoiceId.view.$.tsx` (`InvoiceViewPage`, w3-routine/149): finalized invoice detail ("Invoice for <Month Year>"), overdue Pay Invoice banner, CSV/PDF download dropdown, and `PageNotFound` → `/billing#invoice-history` when missing |
| `/i/:param/view/*` | `/i/$invoiceId/view/$` | matched | `routes/i.$invoiceId.view.$.tsx` (w3-routine/149): serves any sub-path beneath `/i/<id>/view`, as Render's `/i/:id/view/*` does |
| `/integrations/*` | — | non-goal | DO_NOT_DO: external log and metric drains |
| `/invites` | — | n/a | Render's referral program (Invite a friend): growth marketing, not a product surface |
| `/jules` | `/jules` → `/settings#api-keys` | matched | `routes/jules.tsx` sends `/jules` to the API Keys card, as Render sends it to `/u/settings#api-keys` (w3-routine/146) |
| `/login` | `/login` → `/auth/login` | matched | w1/m45; query and hash kept |
| `/login-again` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/login-as` | — | n/a | Render's staff impersonation |
| `/login-next` | — | n/a | Render's second variant of its sign-in pages (`auth_variant: next`), an experiment beside the classic path's row |
| `/login-token` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/login/oauth/authorize` | — | n/a | an OAuth authorization endpoint clients read from the server's metadata; bex publishes Hydra's (ADR012) |
| `/login/sso` | — | non-goal | DO_NOT_DO: SSO / SAML (ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—)) |
| `/login/sso-next` | — | non-goal | DO_NOT_DO: SSO / SAML (ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—)) |
| `/network-access` | `/network-access` | matched | `routes/network-access.tsx` (w3-routine/155): Render's Network Access page (title, description, docs link) holding the workspace's Inbound IP Rules card, under the sidebar's Networking group; `/workspace/settings#inbound-ip-rules` redirects here |
| `/networking/*` | — | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `/new` | `/new` | matched | `routes/new.index.tsx` (`ServiceChooserPage`, w3-routine/154): Render's "Create a new Service" chooser (`NewResource` → `yz` in Render's bundle), listing the seven `CREATE_TYPE_ITEMS` plus Sandbox Group (Beta), each opening its create page |
| `/new/:param` | — | n/a | on Render a breadcrumb pattern of the New Service page, which no route draws: `/new/web` or `/new/bogus` falls to Render's `*` route, its home page, with the URL kept, as it falls to bex's `routes/$.tsx` (w1/244; the `new.$` redirect is gone). `/new/team` and bex's other `/new/…` pages have rows of their own |
| `/new/database` | `/new/database` | matched | `routes/new.database.tsx` (2026-11-22) |
| `/new/env-group` | `/new/env-group` | matched | `routes/new.env-group.tsx` (w1/m684) |
| `/new/project` | `/new/project` | matched | `routes/new.project.tsx` |
| `/new/redis` | `/new/redis` | matched | `routes/new.redis.tsx` (2026-11-22) |
| `/new/team` | `/new/team` | matched | `routes/new.team.tsx` (w1/244): Render's router draws its `NewTeam` page at `/new/team` as at `/new/workspace`, with the URL kept, so bex draws its New Workspace page there too |
| `/new/workspace` | `/new/workspace` | matched | `routes/new.workspace.tsx` |
| `/notifications` | `/notifications` | matched | `routes/notifications.tsx` |
| `/oauth` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/oauth/*` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/oauth/consent` | — | n/a | the consent page Render's OAuth server redirects to; bex's MCP clients reach Hydra's through `/auth/consent` (ADR012) |
| `/oauth/cursor-origin` | — | flagged | Cursor Origin as a Git provider, `cursor_origin` |
| `/observability` | `/observability` | matched | w6/m1004: `routes/observability.tsx`, its Metrics Stream and Log Streams sections ([observability-page.md](observability-page.md)); walked on production 2026-12-12 |
| `/observability#log-streams` | `/observability#log-streams` | matched | w6/m1004: the default destination and the overrides list |
| `/observability#metrics-stream` | `/observability#metrics-stream` | matched | w6/m1004 t004: the Metrics Stream section; walked on production 2026-12-12 |
| `/observability/*` | `/observability/$workspaceId` | matched | w2/128: `routes/observability_.$workspaceId.tsx` selects the named workspace in the switcher, then lands on `/observability` keeping the query and hash; a workspace the caller is not in draws Access denied as `/w/<id>/…` does (`routes/__tests__/observability-alias.test.tsx`) |
| `/org-invite/:param` | `/org-invite/<token>` → `/invite` → the dialog over `/` | matched | the link in the organization invitation email; `routes/org-invite.$.tsx` moves the token into `/invite`'s fragment (ADR024, w10/079) |
| `/organization/:param` | `organization.$` → `/org/$orgId/workspaces` | matched | w3-routine/m705: Workspaces is Render's page for the org; `/org/<id>` refuses an org the caller is not in |
| `/organization/:param/*` | `organization.$` → `/org/$orgId/workspaces` | matched | w3-routine/m705: Render's `/organization/:id/*` route draws Workspaces |
| `/organization/:param/billing` | `organization.$` → the org's primary workspace's `/billing` | partial | w3-routine/m705: through `/w/<primary>/billing`, which checks the caller is in it; Render's org Billing (a default payment method and billing email for the org's workspaces) is behind `org_default_payment_method`, and bex bills each org workspace on its own payment method, ADR018 § Billing & invoicing: Who sees and manages billing (ADR115 D2) |
| `/organization/:param/members` | `organization.$` → `/org/$orgId/members` | matched | w3-routine/m705 |
| `/organization/:param/new/workspace` | `/organization/$orgId/new/workspace` | matched | `routes/organization.$orgId.new.workspace.tsx` (w3-routine/157): Render's New Workspace page with the organization chosen (Name, Organization, Invite-only / Public, org plan notice per ADR115 D2) |
| `/organization/:param/settings` | `organization.$` → `/org/$orgId/settings` | matched | w3-routine/m705 |
| `/password-reset` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/password-reset-next` | — | n/a | Render's second variant of its sign-in pages (`auth_variant: next`), an experiment beside the classic path's row |
| `/password-reset/confirm` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/password-reset/confirm-next` | — | n/a | Render's second variant of its sign-in pages (`auth_variant: next`), an experiment beside the classic path's row |
| `/pending-invoice/*` | `pending-invoice.$month.$year.view.$` (Billing nav selects on `/pending-invoice/*`) | matched | w3-routine/149: Render's Billing sidebar pattern (`nav-active.ts`); `/pending-invoice/<month>/<year>/view/*` opens the upcoming invoice view, any other sub-path falls through to the home fallback as Render's `*` route does |
| `/pending-invoice/:param/:param/view` | `/pending-invoice/$month/$year/view/$` | matched | `routes/pending-invoice.$month.$year.view.$.tsx` (`InvoiceViewPage`, w3-routine/149): upcoming/unbilled invoice detail ("Invoice for <Month Year>") with CSV download, and `PageNotFound` → `/billing#invoice-history` for invalid or future periods |
| `/pending-invoice/:param/:param/view/*` | `/pending-invoice/$month/$year/view/$` | matched | `routes/pending-invoice.$month.$year.view.$.tsx` (w3-routine/149): serves any sub-path beneath `/pending-invoice/<month>/<year>/view`, as Render's `/pending-invoice/:month/:year/view/*` does |
| `/private-link/:param` | — | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `/private-link/:param/*` | — | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `/private-link/:param/environments` | — | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `/private-link/:param/settings` | — | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `/private-links` | — | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `/private-links/*` | — | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `/private-links/new` | — | non-goal | ADR018 § Platform events & integrations: AWS private links (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `/project/:param` | `/project/$projectId` | matched | w1/m682 |
| `/project/:param/*` | `/project/$projectId/…` | matched | bex's project pages, `routes/project.$projectId*.tsx` |
| `/project/:param/:param/new` | `project.$projectId_.$serviceTypeSlug.new` → the type's create page with `?projectId=<projectId>`, or the slug's page | matched | `projectCreatePath` (w3-routine/148, w1/244): Render's loader draws a service type's own page here with the project chosen, so bex opens the type's create page with `?projectId=` and the query and hash kept, or with the query alone for another case of it (`WEB`); an alias opens its page outside the project and any other name `/new`, both bare (`postgres` → `/new/database`), each redirect in the browser, as on Render |
| `/project/:param/build-sources/new` | `project.$projectId_.build-sources.new` → `/build-sources/new?projectId=<projectId>` | matched | `routes/project.$projectId_.build-sources.new.tsx` (w22/113): Render's route draws its New Build Source page with the project chosen, and its New menu links there from a project's pages; its loader checks `artifact_reuse`, a staged rollout bex shows every workspace (dashboard-operations.md § Frontend flags), so bex opens its New Build Source page with the project chosen and any extra query and hash kept |
| `/project/:param/environment/:param` | `/project/$projectId/environment/$environmentId` | matched | the project page with the section outlined (w1/m682) |
| `/project/:param/environment/:param/*` | `/project/$projectId/environment/$environmentId/…` | matched | w1/m682, w1/m683 |
| `/project/:param/environment/:param/:param` | `…/environment/$environmentId/$page` → the project page | matched | Render's `:environmentPage` route (w1/m683) |
| `/project/:param/environment/:param/:param/new` | `/project/$projectId/environment/$environmentId/$serviceTypeSlug/new` | matched | `routes/project.$projectId_.environment.$environmentId.$serviceTypeSlug.new.tsx` (w1/m684): the five service types, in any case, in the environment; an alias opens its page and any other name `/new`, both outside it, as Render's loader sends them (`environmentSlugCreatePath`, w1/183). Another case of a type's own slug keeps the query, every other name opens bare, and the hash never survives: the server draws only a type's own page here and leaves every redirect to the browser (w1/244) |
| `/project/:param/environment/:param/new` | `/project/$projectId/environment/$environmentId/new` | matched | `routes/project.$projectId_.environment.$environmentId.new.index.tsx` (w1/m684): the service-type chooser |
| `/project/:param/environment/:param/new/:param` | — | n/a | on Render a breadcrumb pattern of the New Service page, which no route draws: the URL falls to Render's `*` route, its home page, as it falls to bex's `routes/$.tsx` (w1/183); `…/new/database`, `…/new/redis` and `…/new/env-group` have rows of their own |
| `/project/:param/environment/:param/new/database` | `/project/$projectId/environment/$environmentId/new/database` | matched | `routes/project.$projectId_.environment.$environmentId.new.database.tsx` (w1/m684) |
| `/project/:param/environment/:param/new/env-group` | `/project/$projectId/environment/$environmentId/new/env-group` | matched | `routes/project.$projectId_.environment.$environmentId.new.env-group.tsx` (w1/m684) |
| `/project/:param/environment/:param/new/redis` | `/project/$projectId/environment/$environmentId/new/redis` | matched | `routes/project.$projectId_.environment.$environmentId.new.redis.tsx` (w1/m684) |
| `/project/:param/environment/:param/sandbox-group/new` | `/project/$projectId/environment/$environmentId/sandbox-group/new` | matched | `routes/project.$projectId_.environment.$environmentId.sandbox-group.new.tsx` (w1/m684, w3-routine/156): `NewSandboxGroupPage` with the project and environment chosen |
| `/project/:param/environment/:param/select-repo` | `project.$projectId_.environment.$environmentId.select-repo` → the type's create page in the environment (or the chooser) | matched | w3-routine/148: bex's repository picker lives on each create form, so `?type=` opens that type's page in the environment (`blueprint` → `/blueprint/new`; absent or unknown → `…/new`), query and hash kept |
| `/project/:param/environment/:param/settings` | `/project/$projectId/environment/$environmentId/settings` | matched | w1/m683 |
| `/project/:param/environment/:param/settings#dedicated-ips` | — | non-goal | DO_NOT_DO: dedicated outbound IPs (ADR018 parity non-goals) |
| `/project/:param/environment/:param/settings#networking` | `/project/$projectId/environment/$environmentId/settings#networking` | matched | `EnvironmentSettingsPage` (`features/environments/pages/environment-settings-page.tsx`, w1/m683, w3-routine/147): scrolls to `#networking` |
| `/project/:param/new/database` | `project.$projectId_.new.database` → `/new/database?projectId=<projectId>` | matched | w3-routine/148: New Postgres with the project chosen, query and hash kept |
| `/project/:param/new/redis` | `project.$projectId_.new.redis` → `/new/redis?projectId=<projectId>` | matched | w3-routine/148: New Key Value with the project chosen, query and hash kept |
| `/project/:param/observability/*` | `/project/$projectId/observability/…` | matched | w1/m682: the project's logs and metrics pages |
| `/project/:param/observability/logs/application` | `/project/$projectId/observability/logs/application` | matched | `routes/project.$projectId.observability.logs.application.tsx` |
| `/project/:param/observability/logs/request` | `/project/$projectId/observability/logs/request` | matched | `routes/project.$projectId.observability.logs.request.tsx` |
| `/project/:param/observability/metrics` | `/project/$projectId/observability/metrics` | matched | `routes/project.$projectId.observability.metrics.tsx` |
| `/project/:param/observability/workflow-runs` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/project/:param/sandbox-group/new` | `project.$projectId_.sandbox-group.new` → `/sandbox-group/new?projectId=<projectId>` | matched | w3-routine/148, w3-routine/156: New Sandbox Group with the project chosen, query and hash kept |
| `/project/:param/settings` | `/project/$projectId/settings` | matched | `routes/project.$projectId.settings.tsx` |
| `/pserv/:param/*` | `pserv.$` → `/services/$serviceId/$rest` | matched | w5/m39 alias keeps the sub-path (`common/lib/render-alias.ts`) |
| `/pserv/:param/builds/:param` | `pserv.$` → `/services/$serviceId/builds/$` | matched | `services.$serviceId.builds.$.tsx` opens the deploy that ran the build when it is among the service's ten most recent failed deploys, matched by its `dep-` id or a Build Source's `bld-` id, else Deploys with `?et=DeployEnded`, neither keeping the link's query or hash, as Render's `builds/:buildId` (its `ive`) does (w4/839); a cron job's build is its deploy (w3-routine/m554) |
| `/pserv/:param/compute` | `pserv.$` → `/services/$serviceId/compute` | matched | `services.$serviceId.compute.tsx` (w6/m483) |
| `/pserv/:param/deploys` | `pserv.$` → `/services/$serviceId/deploys` | matched | `services.$serviceId.deploys.index.tsx` |
| `/pserv/:param/deploys/:param/*` | `pserv.$` → `/services/$serviceId/deploys/$deployId/…` | matched | `services.$serviceId.deploys.$deployId.tsx` and its `rollback` page; another sub-path opens the deploy's page (`serviceSubpathLanding`, w3-routine/m707) |
| `/pserv/:param/disks` | `pserv.$` → `services.$serviceId.$` → `/services/$serviceId/disk` | matched | `serviceSubpathLanding` (w3-routine/m707), Render's `disks` is bex's Disk page |
| `/pserv/:param/env` | `pserv.$` → `/services/$serviceId/env` | matched | `services.$serviceId.env.tsx` |
| `/pserv/:param/events` | `pserv.$` → `/services/$serviceId/events` | matched | `services.$serviceId.events.tsx` |
| `/pserv/:param/headers` | `pserv.$` → `/services/$serviceId/headers` | matched | `services.$serviceId.headers.tsx` |
| `/pserv/:param/jobs` | `pserv.$` → `/services/$serviceId/jobs` | matched | `services.$serviceId.jobs.tsx` (w6/m999; walked on production pin `a4603109f310` 2026-12-12, [one-off-jobs-page.md](one-off-jobs-page.md)) |
| `/pserv/:param/logs` | `pserv.$` → `/services/$serviceId/logs` | matched | `services.$serviceId.logs.tsx` |
| `/pserv/:param/metrics` | `pserv.$` → `/services/$serviceId/metrics` | matched | `services.$serviceId.metrics.tsx` |
| `/pserv/:param/metrics/:param` | `pserv.$` → `services.$serviceId.$` → `/services/$serviceId/metrics?range=…` | matched | `serviceSubpathLanding` (w3-routine/m707): the window [Render's period table](#renders-legacy-metrics-periods) maps the period to |
| `/pserv/:param/plan` | `pserv.$` → `/services/$serviceId/plan` | matched | `services.$serviceId.plan.tsx` lands on Compute (w6/m483) |
| `/pserv/:param/previews` | `pserv.$` → `services.$serviceId.$` → the service's root, as Render's `*` route | non-goal | DO_NOT_DO: PR preview environments |
| `/pserv/:param/pulls` | `pserv.$` → `services.$serviceId.$` → the service's root, as Render's `*` route | non-goal | DO_NOT_DO: PR preview environments |
| `/pserv/:param/recommended-services/:param` | `pserv.$` → `services.$serviceId.$` → the service's root | flagged | Render's detected-resources review (`resources`, then `environment`), reached only from the deploy page's toast behind `repo_detection_ui`; bex has no such page, so `serviceSubpathLanding` lands the link on the service's own page (w6/255) |
| `/pserv/:param/redirects` | `pserv.$` → `/services/$serviceId/redirects` | matched | `services.$serviceId.redirects.tsx` |
| `/pserv/:param/scaling` | `pserv.$` → `/services/$serviceId/scaling` | matched | `services.$serviceId.scaling.tsx` lands on Compute (w6/m483) |
| `/pserv/:param/settings` | `pserv.$` → `/services/$serviceId/settings` | matched | `services.$serviceId.settings.tsx` |
| `/pserv/:param/sharing` | `pserv.$` → `services.$serviceId.$` → the service's root, as Render's `*` route | flagged | Render's deprecated per-resource sharing, `grandfather-owners-into-sharing` |
| `/pserv/:param/shell` | `pserv.$` → `/services/$serviceId/shell` | matched | `services.$serviceId.shell.tsx` (w2/m55) |
| `/pserv/:param/shell/:param` | `pserv.$` → `/services/$serviceId/shell/$instance` | matched | `services.$serviceId.shell.$instance.tsx` (w1/m691, [shell-page.md](shell-page.md): Render names the instance by its id's last segment) |
| `/pserv/new` | `/pserv/new` | matched | `routes/_serviceCreate.pserv.new.tsx` (w1/m45) |
| `/r/:param` | `r.$` → `/keyvalue/$keyValueId` | matched | w5/m39 alias; w3-routine/m649 |
| `/r/:param/*` | `r.$` → `/keyvalue/$keyValueId/…` | matched | w5/m39 alias; w3-routine/m649 |
| `/r/:param/info` | `r.$` → `/keyvalue/$keyValueId/info` | matched | w5/m39 alias; w3-routine/m649 |
| `/r/:param/logs` | `r.$` → `/keyvalue/$keyValueId/logs` | matched | w5/m39 alias; w3-routine/m649 |
| `/r/:param/metrics` | `r.$` → `/keyvalue/$keyValueId/metrics` | matched | w5/m39 alias; w3-routine/m649 |
| `/r/:param/metrics/:param` | `r.$` → `/keyvalue/$keyValueId/metrics?range=…` | matched | w5/m39 alias; w3-routine/m649; on the window Render's period table maps the period to (w3-routine/m707) |
| `/r/:param/plan` | `r.$` → `/keyvalue/$keyValueId/plan` | matched | full-page plan chooser with no sidebar entry or page heading, Cancel and confirmed change returning to `/keyvalue/$keyValueId` (`w3-routine/127`) |
| `/register` | `/register` → `/auth/sign-up` | matched | w1/m45; query and hash kept |
| `/register-next` | — | n/a | Render's second variant of its sign-in pages (`auth_variant: next`), an experiment beside the classic path's row |
| `/register/bitbucket` | — | non-goal | DO_NOT_DO: Bitbucket git-provider integration |
| `/register/bitbucket-next` | — | non-goal | DO_NOT_DO: Bitbucket git-provider integration |
| `/register/github` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/register/github-next` | — | n/a | Render's second variant of its sign-in pages (`auth_variant: next`), an experiment beside the classic path's row |
| `/register/gitlab` | — | non-goal | DO_NOT_DO: GitLab git-provider integration |
| `/register/gitlab-next` | — | non-goal | DO_NOT_DO: GitLab git-provider integration |
| `/register/google` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/register/google-next` | — | n/a | Render's second variant of its sign-in pages (`auth_variant: next`), an experiment beside the classic path's row |
| `/resource/:param` | `resource.$` → the page of the id's kind | matched | w3-routine/m705, w3-routine/159 (`resourceRedirectTarget`): resolves a known-prefix id before redirecting (drawing "`<Label>` not found" or Access denied + join hint at `/resource/<id>` for a dead or refused id); a `bds-` id opens `/build-sources/<id>` (w6/282); a `prj-` id, an unknown prefix, a short id, and other errors go home, as on Render |
| `/resource/:param/*` | `resource.$` → the page of the id's kind, sub-path kept | matched | w3-routine/m705, w3-routine/159; a sandbox's or a snapshot's opens its group drawer directly; a `bds-` id keeps its sub-path under `/build-sources/<id>` (w6/282) |
| `/sandbox-group/:param` | `sandbox-group.$` → `/sandbox-groups/$sandboxGroupId` | matched | w3-routine/m705 (`sandboxGroupAliasPath`); query and hash kept |
| `/sandbox-group/:param/*` | `sandbox-group.$` → `/sandbox-groups/$sandboxGroupId` | matched | w3-routine/m705: a sub-path bex has no page for lands on Sandboxes |
| `/sandbox-group/:param/images/*` | `sandbox-group.$` → `/sandbox-groups/$sandboxGroupId/images` | matched | Render's Images page and its sidebar link and delete-confirmation link (bundle read 2026-12-12); bex's alias maps `images` as it does `builds` (w6/283) |
| `/sandbox-group/:param/images/:param` | `sandbox-group.$` → `/sandbox-groups/$sandboxGroupId/images?image=<name>` | matched | Render's image drawer, `images/<name>` with `?version=<sbb-id>` (kept in the query) and the tab after it (`details`, `sandboxes`; `builds` is Versions), as `builds/<name>` (w6/283) |
| `/sandbox-group/:param/builds/*` | `sandbox-group.$` → `/sandbox-groups/$sandboxGroupId/images` | matched | w3-routine/m705: Render's Images. Render's own route is now only a redirect to `images/<rest>` with the query kept (bundle read 2026-12-12); bex keeps `builds/<name>` opening the image's drawer on Versions, `?version=<sbb-id>` opening that version and `/details` or `/sandboxes` that tab (w22/066) |
| `/sandbox-group/:param/credentials` | `sandbox-group.$` → `/sandbox-groups/$sandboxGroupId/credentials` | matched | w6/m865: Render's Credentials page ("Credential Brokering"), query and hash kept; Render serves it behind `sandbox_brokered_credentials`, bex to every workspace ([sandbox-groups.md § Credentials](sandbox-groups.md#credentials-bundle-read-2026-12-23-w6m1161)) |
| `/sandbox-group/:param/sandboxes/*` | `sandbox-group.$` → `/sandbox-groups/$sandboxGroupId` | matched | w3-routine/m705: Sandboxes is the group's index |
| `/sandbox-group/:param/sandboxes/:param` | `sandbox-group.$` → `…?sandbox=<sbx-id>` | matched | w3-routine/m705: the sandbox's drawer; Render's `configurations`, `logs` and `shell` tabs open Details, Logs and Shell, and any other tab Events, as on Render, whose drawer has no `snapshots` tab since 2026-12-24 (w8-routine/503) |
| `/sandbox-group/:param/settings` | `sandbox-group.$` → `/sandbox-groups/$sandboxGroupId/settings` | matched | w3-routine/m705 |
| `/sandbox-group/:param/snapshots/*` | `sandbox-group.$` → `/sandbox-groups/$sandboxGroupId/snapshots` | matched | w3-routine/m705 |
| `/sandbox-group/:param/snapshots/:param` | `sandbox-group.$` → `…/snapshots?snapshot=<snp-id>` | matched | w3-routine/m705: the snapshot's drawer |
| `/sandbox-group/new` | `/sandbox-group/new` | matched | `routes/sandbox-group.new.tsx` (w3-routine/156): Render's New Sandbox Group page (`NewSandboxGroupPage`), with Name, Project/Environment pickers, errors, actions, and `lg` Sandboxes preview |
| `/select-plan` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/select-repo` | `select-repo` → the `?type=` create page (or `/new`) | matched | `selectRepoLanding` (w3-routine/148, w3-routine/154): bex's repository picker lives on each create form, so `?type=blueprint` opens `/blueprint/new`, a service type opens its create page and an absent or unknown type opens `/new`, query and hash kept |
| `/services` | `/services` → bex's home page | matched | `routes/services.index.tsx` draws the overview (`HomePage`) with the URL kept, as Render's `/services` route does (w3-routine/146) |
| `/settings` | `/settings` | matched | w1/m45 |
| `/settings/spend-limit` | `settings_.spend-limit` → `/workspace/settings#build-pipeline` | matched | w3-routine/m705: Render's `AccountSpendLimitRedirect` sends a team's owner to its workspace settings' `#build-pipeline` |
| `/shared-filesystem/new` | — | flagged | Render's New shared filesystem page (Alpha; CLI and SDK commands only), `shared_filesystems` |
| `/signup-survey` | — | n/a | reached only from Render's own sign-up flow. It passes a team or org invite through, and sends every other new user on to `next` (default `/`) with `?signup-survey=true`, where the dashboard opens the "Welcome to Render" overlay and its marketing question "Where did you hear about Render?" (`userWithSignupSurvey`). No flag gates it since 2026-12-10, and the older page that asked where the project was migrating from and had the user name a first workspace is gone (w22/067). bex's sign-up (ADR012) lands the same way without the question: after email verification, on a pending invite, or through the card wall (ADR018 § Services & lifecycle: Card required for every workspace on hosted bex, signed off) on `next` (default `/`) in the personal workspace onboarding creates |
| `/sso` | — | non-goal | DO_NOT_DO: SSO / SAML (ADR018 § Identity, workspaces & account: SSO / SAML · SCIM (—)) |
| `/start` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/static/:param/*` | `/static/$serviceId/…` | matched | bex's static-site pages, `routes/static.$serviceId*.tsx` (w5/m39) |
| `/static/:param/builds/:param` | `static.$serviceId.$` → the failed deploy at `/static/$serviceId/deploys/$deployId`, else `/static/$serviceId/deploys?et=DeployEnded`; another type's page under `/services` | matched | Render's tree routes `builds/:buildId` for every type (its `ive`): the deploy that ran the build when it is among the service's ten most recent failed deploys (`deploys(input: {limit: 10, statuses: [FAILED]})`), else the root with `?et=DeployEnded`, neither keeping the link's query or hash. bex's `redirectFailedBuild` does the same, the root being its Deploys (Events until w4/841) and a static site's build its `dep-` deploy (w4/836) |
| `/static/:param/compute` | `/static/$serviceId/compute`; another type's page under `/services` | matched | Render's tree routes `compute` to its Compute page for every type, with no static-site check (its `Wye`). bex's `routes/static.$serviceId.compute.tsx` is the shared Compute page, whose Compute plan section says a static site runs no compute instance and so has no compute plan, with no Edit, as bex-api refuses a static site a plan, and no scaling cards (w4/840) |
| `/static/:param/deploys` | `/static/$serviceId/deploys` | matched | bex's static-site pages, `routes/static.$serviceId*.tsx` (w5/m39); the sidebar's first entry and where the bare `/static/<id>` lands, as Render's sidebar (`KW`) and `*` route draw it (w4/841) |
| `/static/:param/deploys/:param/*` | `/static/$serviceId/deploys/$deployId/…` | matched | bex's static-site pages, `routes/static.$serviceId*.tsx` (w5/m39) |
| `/static/:param/disks` | `static.$serviceId.$` → `/static/$serviceId/disk`, query and hash kept; another type's page under `/services` | matched | Render's tree routes `disks` to its Disk page for every type (its `Nve`, which skips only the snapshot read for a static site). bex's `routes/static.$serviceId.disk.tsx` is the shared Disk page, which bex-api gives no disk for a static site: its card says a disk needs a long-running instance, over a disabled Add Disk, and it reads no snapshots (w4/840) |
| `/static/:param/env` | `/static/$serviceId/env` | matched | bex's static-site pages, `routes/static.$serviceId*.tsx` (w5/m39) |
| `/static/:param/events` | `/static/$serviceId/events` | matched | bex's static-site pages, `routes/static.$serviceId*.tsx` (w5/m39) |
| `/static/:param/headers` | `/static/$serviceId/headers` | matched | bex's static-site pages, `routes/static.$serviceId*.tsx` (w5/m39) |
| `/static/:param/jobs` | `static.$serviceId.$` → the static site's root, Deploys, as Render's `*` route | matched | a static site has no One-Off Jobs entry; its `/jobs` lands on Deploys (w6/m999; walked on production pin `a4603109f310` 2026-12-12) |
| `/static/:param/logs` | `/static/$serviceId/logs`; another type's page under `/services` | matched | Render's service tree routes `logs` to its ServerLogs for every type, a static site's on its application logs alone with no type dropdown and no sidebar entry; bex's `routes/static.$serviceId.logs.tsx` is the same explorer, where the static site's Metrics' Open in logs lands (w4/828) |
| `/static/:param/metrics` | `/static/$serviceId/metrics` | matched | bex's static-site pages, `routes/static.$serviceId*.tsx` (w5/m39) |
| `/static/:param/metrics/:param` | `static.$serviceId.$` → `/static/$serviceId/metrics?range=…` | matched | `serviceSubpathLanding` (w3-routine/m707): the window Render's period table maps the period to |
| `/static/:param/plan` | `static.$serviceId.$` → a static site's Deploys; another type's page under `/services` | matched | Render's tree routes `plan` to its plan page (`ServerUpdatePlan`), which sends a static site (`env.isStatic`) to its root with no query or hash. bex lands it on Deploys, where it draws a static site's root (w4/836, w4/841) |
| `/static/:param/previews` | `static.$serviceId.$` → the static site's root, Deploys, as Render's `*` route | non-goal | DO_NOT_DO: PR preview environments |
| `/static/:param/pulls` | `static.$serviceId.$` → the static site's root, Deploys, as Render's `*` route | non-goal | DO_NOT_DO: PR preview environments |
| `/static/:param/recommended-services/:param` | `static.$serviceId.$` → the static site's root, Deploys | flagged | Render's detected-resources review (`resources`, then `environment`), reached only from the deploy page's toast behind `repo_detection_ui`; bex has no such page, so `serviceSubpathLanding` lands the link on the static site's own page (w6/255) |
| `/static/:param/redirects` | `/static/$serviceId/redirects` | matched | bex's static-site pages, `routes/static.$serviceId*.tsx` (w5/m39) |
| `/static/:param/scaling` | `/static/$serviceId/scaling` → `/static/$serviceId/compute`, query and hash kept; another type's page under `/services` | matched | Render's tree routes `scaling` for every type to a replace onto `compute`, query and hash kept (its `Gye`). bex's `routes/static.$serviceId.scaling.tsx` does the same, adding no `#manual-scaling` as a static site's Compute page has no such section (w4/840) |
| `/static/:param/settings` | `/static/$serviceId/settings` | matched | bex's static-site pages, `routes/static.$serviceId*.tsx` (w5/m39) |
| `/static/:param/sharing` | `static.$serviceId.$` → the static site's root, Deploys, as Render's `*` route | flagged | Render's deprecated per-resource sharing, `grandfather-owners-into-sharing` |
| `/static/:param/shell` | `/static/$serviceId/shell`; another type's page under `/services` | matched | Render's tree routes `shell` to `ServiceShellStarter` for every type, with no static-site check; its layout only skips preloading it for a static site. bex's `routes/static.$serviceId.shell.tsx` is the shared Shell page, which bex-api gives no shell for a static site: its "Shell access isn't available" card, with no session, no shell decision and no instance read (w4/840) |
| `/static/:param/shell/:param` | `/static/$serviceId/shell/$instance`; another type's page under `/services` | matched | Render's tree routes `shell/:instanceId` to the same `ServiceShellStarter` as `shell`; bex's `routes/static.$serviceId.shell.$instance.tsx` draws the static site's Shell page as `shell` does (w4/840) |
| `/static/new` | `/static/new` | matched | `routes/_serviceCreate.static.new.tsx` (w1/m45) |
| `/stripe-agentic-link` | — | n/a | Render's Stripe partner integrations: landing pages Stripe's own flows open |
| `/stripe/connect/*` | — | n/a | Render's Stripe partner integrations: landing pages Stripe's own flows open |
| `/stripe/new/database/*` | — | n/a | Render's Stripe partner integrations: landing pages Stripe's own flows open |
| `/stripe/new/database/confirmation/*` | — | n/a | Render's Stripe partner integrations: landing pages Stripe's own flows open |
| `/success/workspace/:param` | — | n/a | the return page of Render's own workspace checkout; bex's checkout returns to its own page |
| `/success/workspace/:param/*` | — | n/a | the return page of Render's own workspace checkout; bex's checkout returns to its own page |
| `/suspended` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/suspended-next` | — | n/a | Render's second variant of its sign-in pages (`auth_variant: next`), an experiment beside the classic path's row |
| `/t/:param/settings` | `t.$` → `/w/$` → `/workspace/settings` | matched | w3-routine/m705: Render's older team scheme, the same page as `/w/:id/settings` |
| `/t/:param/settings/*` | `t.$` → `/w/$` → `/workspace/settings` | matched | w3-routine/m705 |
| `/team-invite/:param` | `/team-invite/<token>` → `/invite` → the dialog over `/` | matched | the link in the workspace invitation email; `routes/team-invite.$.tsx` moves the token into `/invite`'s fragment (ADR024, w10/079) |
| `/test-error` | — | n/a | Render's error-boundary test page |
| `/u/:param` | `u.$` → `/settings` | matched | w1/m45 |
| `/u/:param/*` | `u.$` → `/settings` | matched | w1/m45 |
| `/u/:param/settings` | `u.$` → `/settings` | matched | w1/m45 |
| `/u/:param/settings#account-security` | `u.$` → `/settings#account-security` → the Account section | matched | `settings-page/index.tsx` (w3-routine/m707): Render's Account Security (password, sign-in methods, two-factor) is the Kratos flow's cards under bex's Account section |
| `/u/:param/settings#build-pipeline` | `u.$` → `/workspace/settings#build-pipeline` | matched | `routes/u.$.tsx` and `settings-page/index.tsx` (w3-routine/147): bex keeps Build Pipeline in Workspace Settings, so the anchor lands on `/workspace/settings#build-pipeline` |
| `/u/:param/settings#cli-tokens` | `u.$` → `/settings#cli-tokens` | matched | w1/m45; the hash is kept |
| `/u/:param/settings/*` | `u.$` → `/settings` | matched | w1/m45 |
| `/u/settings` | `u.$` → `/settings` | matched | w1/m45 |
| `/u/settings#account-security` | `u.$` → `/settings#account-security` → the Account section | matched | `settings-page/index.tsx` (w3-routine/m707): Render's Account Security (password, sign-in methods, two-factor) is the Kratos flow's cards under bex's Account section |
| `/u/settings#build-pipeline` | `u.$` → `/workspace/settings#build-pipeline` | matched | `routes/u.$.tsx` and `settings-page/index.tsx` (w3-routine/147): bex keeps Build Pipeline in Workspace Settings, so the anchor lands on `/workspace/settings#build-pipeline` |
| `/u/settings#cli-tokens` | `u.$` → `/settings#cli-tokens` | matched | w1/m45; the hash is kept |
| `/u/settings/*` | `u.$` → `/settings` | matched | w1/m45 |
| `/usage/*` | `/usage` → `/billing`; `usage_.$invoiceId.view.$` (Billing nav selects on `/usage/*`) | matched | w3-routine/149: bare `/usage` keeps its redirect shim to `/billing` (`routes/usage.tsx`), `/usage/<id>/view/*` opens the month's usage detail, and Billing stays selected in `nav-active.ts` |
| `/usage/:param/view` | `/usage/$invoiceId/view/$` | matched | `routes/usage_.$invoiceId.view.$.tsx` (`InvoiceViewPage`, w3-routine/149): finalized month usage detail ("Usage for <Month Year>"), linked from each row of `InvoiceHistoryCard` on `/billing`, with overdue banner, CSV/PDF download dropdown, and `PageNotFound` → `/billing#invoice-history` when missing |
| `/usage/:param/view/*` | `/usage/$invoiceId/view/$` | matched | `routes/usage_.$invoiceId.view.$.tsx` (w3-routine/149): serves any sub-path beneath `/usage/<id>/view`, as Render's `/usage/:id/view/*` does |
| `/verify-email` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/verify-email-next` | — | n/a | Render's second variant of its sign-in pages (`auth_variant: next`), an experiment beside the classic path's row |
| `/verify-otp` | — | n/a | reached only from Render's own sign-in flow and account emails; bex's are its own (`/auth/*`, ADR012) |
| `/verify-otp-next` | — | n/a | Render's second variant of its sign-in pages (`auth_variant: next`), an experiment beside the classic path's row |
| `/w/:param` | `w.$` → `/` | matched | w1/m45: the workspace is selected, membership checked |
| `/w/:param/*` | `w.$` → `/workspace/settings` | matched | w1/m45 |
| `/w/:param/billing` | `w.$` → `/billing` | matched | w1/m45; bex's Billing page since w5/m70 |
| `/w/:param/billing/*` | `w.$` → `/billing` | matched | w1/m45 |
| `/w/:param/billing/update-plan` | `w.$` → `/billing/update-plan` | matched | w3-routine/m708: the workspace is selected, the query kept, and Cancel returns to Billing as Render's `/w/` form does |
| `/w/:param/billing/update-plan-confirm` | `w.$` → `/billing/update-plan-confirm` | matched | w3-routine/m708 |
| `/w/:param/billing/update-plan-preview` | `w.$` → `/billing/update-plan-preview` → the confirmation | partial | w3-routine/m708, as `/billing/update-plan-preview`: `w3-routine/164` |
| `/w/:param/settings` | `w.$` → `/workspace/settings` | matched | w1/m45 |
| `/w/:param/settings#audit-logs` | `w.$` → `/workspace/settings#audit-logs` | matched | `routes/w.$.tsx` keeps the hash across the workspace switch and `workspace.settings.tsx` scrolls to `#audit-logs` (w3-routine/147) |
| `/w/:param/settings#build-pipeline` | `w.$` → `/workspace/settings#build-pipeline` | matched | `routes/w.$.tsx` keeps the hash across the workspace switch and `workspace.settings.tsx` scrolls to `#build-pipeline` (w3-routine/147) |
| `/w/:param/settings#compliance` | — | non-goal | ADR018 § Identity, workspaces & account: HIPAA-enabled workspaces (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `/w/:param/settings#deploy-policy` | `w.$` → `/workspace/settings#deploy-policy` → the Overlapping Deploy Policy section | matched | `routes/w.$.tsx` keeps the hash and `WORKSPACE_SETTINGS_HASH_ALIASES` scrolls to `#overlapping-deploy-policy` (w3-routine/147) |
| `/w/:param/settings#hipaa-compliance` | — | non-goal | ADR018 § Identity, workspaces & account: HIPAA-enabled workspaces (—); DO_NOT_DO: Enterprise/managed-infra surfaces |
| `/w/:param/settings#invite-team-members` | `w.$` → `/workspace/settings#invite-team-members` → the Team section | matched | `routes/w.$.tsx` keeps the hash and `WORKSPACE_SETTINGS_HASH_ALIASES` scrolls to `#team` (w3-routine/147) |
| `/w/:param/settings#registry-credentials` | `w.$` → `/workspace/settings#registry-credentials` | matched | `routes/w.$.tsx` keeps the hash across the workspace switch and `workspace.settings.tsx` scrolls to `#registry-credentials` (w3-routine/147) |
| `/w/:param/settings#security` | `w.$` → `/workspace/settings#security` → the Two-Factor Authentication section | matched | `routes/w.$.tsx` keeps the hash and `WORKSPACE_SETTINGS_HASH_ALIASES` scrolls to `#two-factor` (w3-routine/147) |
| `/w/:param/settings#team-members` | `w.$` → `/workspace/settings#team-members` → the Team section | matched | `routes/w.$.tsx` keeps the hash and `WORKSPACE_SETTINGS_HASH_ALIASES` scrolls to `#team` (w3-routine/147) |
| `/w/:param/settings/*` | `w.$` → `/workspace/settings` | matched | w1/m45 |
| `/w/settings` | `w.$` → `/workspace/settings` | matched | w1/m45 |
| `/w/settings/*` | `w.$` → `/workspace/settings` | matched | w1/m45 |
| `/web/:param` | `web.$` → `/services/$serviceId` | matched | w5/m39 alias; `services.$serviceId.tsx` |
| `/web/:param/*` | `web.$` → `/services/$serviceId/$rest` | matched | w5/m39 alias keeps the sub-path (`common/lib/render-alias.ts`) |
| `/web/:param/builds/:param` | `web.$` → `/services/$serviceId/builds/$` | matched | `services.$serviceId.builds.$.tsx` opens the deploy that ran the build when it is among the service's ten most recent failed deploys, matched by its `dep-` id or a Build Source's `bld-` id, else Deploys with `?et=DeployEnded`, neither keeping the link's query or hash, as Render's `builds/:buildId` (its `ive`) does (w4/839); a cron job's build is its deploy (w3-routine/m554) |
| `/web/:param/compute` | `web.$` → `/services/$serviceId/compute` | matched | `services.$serviceId.compute.tsx` (w6/m483) |
| `/web/:param/deploys` | `web.$` → `/services/$serviceId/deploys` | matched | `services.$serviceId.deploys.index.tsx` |
| `/web/:param/deploys/:param/*` | `web.$` → `/services/$serviceId/deploys/$deployId/…` | matched | `services.$serviceId.deploys.$deployId.tsx` and its `rollback` page; another sub-path opens the deploy's page (`serviceSubpathLanding`, w3-routine/m707) |
| `/web/:param/disks` | `web.$` → `services.$serviceId.$` → `/services/$serviceId/disk` | matched | `serviceSubpathLanding` (w3-routine/m707), Render's `disks` is bex's Disk page |
| `/web/:param/env` | `web.$` → `/services/$serviceId/env` | matched | `services.$serviceId.env.tsx` |
| `/web/:param/events` | `web.$` → `/services/$serviceId/events` | matched | `services.$serviceId.events.tsx` |
| `/web/:param/headers` | `web.$` → `/services/$serviceId/headers` | matched | `services.$serviceId.headers.tsx` |
| `/web/:param/jobs` | `web.$` → `/services/$serviceId/jobs` | matched | `services.$serviceId.jobs.tsx` (w6/m999; walked on production pin `a4603109f310` 2026-12-12, [one-off-jobs-page.md](one-off-jobs-page.md)) |
| `/web/:param/logs` | `web.$` → `/services/$serviceId/logs` | matched | `services.$serviceId.logs.tsx` |
| `/web/:param/metrics` | `web.$` → `/services/$serviceId/metrics` | matched | `services.$serviceId.metrics.tsx` |
| `/web/:param/metrics/:param` | `web.$` → `services.$serviceId.$` → `/services/$serviceId/metrics?range=…` | matched | `serviceSubpathLanding` (w3-routine/m707): the window [Render's period table](#renders-legacy-metrics-periods) maps the period to |
| `/web/:param/plan` | `web.$` → `/services/$serviceId/plan` | matched | `services.$serviceId.plan.tsx` lands on Compute (w6/m483) |
| `/web/:param/previews` | `web.$` → `services.$serviceId.$` → the service's root, as Render's `*` route | non-goal | DO_NOT_DO: PR preview environments |
| `/web/:param/pulls` | `web.$` → `services.$serviceId.$` → the service's root, as Render's `*` route | non-goal | DO_NOT_DO: PR preview environments |
| `/web/:param/recommended-services/:param` | `web.$` → `services.$serviceId.$` → the service's root | flagged | Render's detected-resources review (`resources`, then `environment`), reached only from the deploy page's toast behind `repo_detection_ui`; bex has no such page, so `serviceSubpathLanding` lands the link on the service's own page (w6/255) |
| `/web/:param/redirects` | `web.$` → `/services/$serviceId/redirects` | matched | `services.$serviceId.redirects.tsx` |
| `/web/:param/scaling` | `web.$` → `/services/$serviceId/scaling` | matched | `services.$serviceId.scaling.tsx` lands on Compute (w6/m483) |
| `/web/:param/settings` | `web.$` → `/services/$serviceId/settings` | matched | `services.$serviceId.settings.tsx` |
| `/web/:param/sharing` | `web.$` → `services.$serviceId.$` → the service's root, as Render's `*` route | flagged | Render's deprecated per-resource sharing, `grandfather-owners-into-sharing` |
| `/web/:param/shell` | `web.$` → `/services/$serviceId/shell` | matched | `services.$serviceId.shell.tsx` (w2/m55) |
| `/web/:param/shell/:param` | `web.$` → `/services/$serviceId/shell/$instance` | matched | `services.$serviceId.shell.$instance.tsx` (w1/m691, [shell-page.md](shell-page.md): Render names the instance by its id's last segment) |
| `/web/new` | `/web/new` | matched | `routes/_serviceCreate.web.new.tsx` (w1/m45) |
| `/webhook/:param` | `/webhook/$webhookId` | matched | `routes/webhook.$webhookId.tsx` |
| `/webhook/:param/*` | `/webhook/$webhookId/…` | matched | `routes/webhook.$webhookId*.tsx` |
| `/webhook/:param/activity` | `/webhook/$webhookId/activity` | matched | `routes/webhook.$webhookId.activity.tsx` (w3-routine/m707): Activity at Render's path, its tab linking there; the bare URL opens it too |
| `/webhook/:param/settings` | `/webhook/$webhookId/settings` | matched | `routes/webhook.$webhookId.settings.tsx` |
| `/webhooks` | `/webhooks` | matched | `routes/webhooks.tsx` |
| `/webhooks/new` | `/webhooks/new` | matched | `routes/webhooks_.new.tsx` |
| `/wf/:param` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/*` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/definitions` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/definitions/:param` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/definitions/:param/run/:param` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/env` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/events` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/runs` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/runs/:param` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/settings` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/tasks` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/tasks/:param` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/versions/:param` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/wf/:param/versions/:param/*` | — | non-goal | DO_NOT_DO: workflows & tasks |
| `/worker/:param/*` | `worker.$` → `/services/$serviceId/$rest` | matched | w5/m39 alias keeps the sub-path (`common/lib/render-alias.ts`) |
| `/worker/:param/builds/:param` | `worker.$` → `/services/$serviceId/builds/$` | matched | `services.$serviceId.builds.$.tsx` opens the deploy that ran the build when it is among the service's ten most recent failed deploys, matched by its `dep-` id or a Build Source's `bld-` id, else Deploys with `?et=DeployEnded`, neither keeping the link's query or hash, as Render's `builds/:buildId` (its `ive`) does (w4/839); a cron job's build is its deploy (w3-routine/m554) |
| `/worker/:param/compute` | `worker.$` → `/services/$serviceId/compute` | matched | `services.$serviceId.compute.tsx` (w6/m483) |
| `/worker/:param/deploys` | `worker.$` → `/services/$serviceId/deploys` | matched | `services.$serviceId.deploys.index.tsx` |
| `/worker/:param/deploys/:param/*` | `worker.$` → `/services/$serviceId/deploys/$deployId/…` | matched | `services.$serviceId.deploys.$deployId.tsx` and its `rollback` page; another sub-path opens the deploy's page (`serviceSubpathLanding`, w3-routine/m707) |
| `/worker/:param/disks` | `worker.$` → `services.$serviceId.$` → `/services/$serviceId/disk` | matched | `serviceSubpathLanding` (w3-routine/m707), Render's `disks` is bex's Disk page |
| `/worker/:param/env` | `worker.$` → `/services/$serviceId/env` | matched | `services.$serviceId.env.tsx` |
| `/worker/:param/events` | `worker.$` → `/services/$serviceId/events` | matched | `services.$serviceId.events.tsx` |
| `/worker/:param/headers` | `worker.$` → `/services/$serviceId/headers` | matched | `services.$serviceId.headers.tsx` |
| `/worker/:param/jobs` | `worker.$` → `/services/$serviceId/jobs` | matched | `services.$serviceId.jobs.tsx` (w6/m999; walked on production pin `a4603109f310` 2026-12-12, [one-off-jobs-page.md](one-off-jobs-page.md)) |
| `/worker/:param/logs` | `worker.$` → `/services/$serviceId/logs` | matched | `services.$serviceId.logs.tsx` |
| `/worker/:param/metrics` | `worker.$` → `/services/$serviceId/metrics` | matched | `services.$serviceId.metrics.tsx` |
| `/worker/:param/metrics/:param` | `worker.$` → `services.$serviceId.$` → `/services/$serviceId/metrics?range=…` | matched | `serviceSubpathLanding` (w3-routine/m707): the window [Render's period table](#renders-legacy-metrics-periods) maps the period to |
| `/worker/:param/plan` | `worker.$` → `/services/$serviceId/plan` | matched | `services.$serviceId.plan.tsx` lands on Compute (w6/m483) |
| `/worker/:param/previews` | `worker.$` → `services.$serviceId.$` → the service's root, as Render's `*` route | non-goal | DO_NOT_DO: PR preview environments |
| `/worker/:param/pulls` | `worker.$` → `services.$serviceId.$` → the service's root, as Render's `*` route | non-goal | DO_NOT_DO: PR preview environments |
| `/worker/:param/recommended-services/:param` | `worker.$` → `services.$serviceId.$` → the service's root | flagged | Render's detected-resources review (`resources`, then `environment`), reached only from the deploy page's toast behind `repo_detection_ui`; bex has no such page, so `serviceSubpathLanding` lands the link on the service's own page (w6/255) |
| `/worker/:param/redirects` | `worker.$` → `/services/$serviceId/redirects` | matched | `services.$serviceId.redirects.tsx` |
| `/worker/:param/scaling` | `worker.$` → `/services/$serviceId/scaling` | matched | `services.$serviceId.scaling.tsx` lands on Compute (w6/m483) |
| `/worker/:param/settings` | `worker.$` → `/services/$serviceId/settings` | matched | `services.$serviceId.settings.tsx` |
| `/worker/:param/sharing` | `worker.$` → `services.$serviceId.$` → the service's root, as Render's `*` route | flagged | Render's deprecated per-resource sharing, `grandfather-owners-into-sharing` |
| `/worker/:param/shell` | `worker.$` → `/services/$serviceId/shell` | matched | `services.$serviceId.shell.tsx` (w2/m55) |
| `/worker/:param/shell/:param` | `worker.$` → `/services/$serviceId/shell/$instance` | matched | `services.$serviceId.shell.$instance.tsx` (w1/m691, [shell-page.md](shell-page.md): Render names the instance by its id's last segment) |
| `/worker/new` | `/worker/new` | matched | `routes/_serviceCreate.worker.new.tsx` (w1/m45) |
| `/workflow/new` | — | non-goal | DO_NOT_DO: workflows & tasks |
