# Dashboard search — Render's dashboard bundle, 2026-11-22 and 2026-12-26

Render's changelog of 2025-06-26, [Added shortcuts to Render Dashboard search results](https://render.com/changelog/added-shortcuts-to-render-dashboard-search-results): "Jump directly to your API keys, webhook settings, compliance docs, and more—all with a few keystrokes." This capture records the shortcut list from Render's live dashboard, what bex answers for each, and the shortcuts bex leaves out (w4/711).

## Sources

Read without signing in, on 2026-11-22, from Render's public dashboard bundle (`https://dashboard.render.com/` → `assets/index-BR2q8yex.js`) and the URL helpers it imports from `assets/urls-B5ihPFNO.js`. The hashes change with every Render deploy, so find the code by the strings quoted below: the list is the function that returns `{__typename:"Shortcut",id:"overview",…}`, and the matcher is the one beside it that returns `[]` for a query shorter than 3.

## Render's behaviour

- **Where they appear.** The search results open with a **Shortcuts** group, ahead of Services, Projects, Environments, Environment Groups, Blueprints, Webhooks, Workflows, Sandbox Groups and Build Sources. A shortcut row shows its icon, its name and a one-line description.
- **Matching.** The query is trimmed. A query shorter than 3 characters matches no shortcut. Otherwise a shortcut matches when its name, or any of its keywords, contains the query, case-insensitively.
- **Destinations.** An in-app shortcut is a link to a page or to a section anchor of a page. A docs shortcut opens `render.com/docs/…` in a new tab (`target: "_blank"`).

### The list, in Render's order

`/u/<user>/settings` is Render's Account Settings and `/w/<workspace>/settings` its Workspace Settings.

| Shortcut | Description | Keywords | Destination |
| --- | --- | --- | --- |
| Overview | View projects and ungrouped services | dashboard, home | `/` |
| Environment Groups | Share environment variables across services | env, env vars, environment variables, secrets | `/env-groups` |
| Environment variables | Set environment variables and secrets for a service | env, env vars, environment variables, secrets, .env | docs `/configure-environment-variables`, new tab |
| Custom domains | Add a custom domain to a service | domain, custom domain, dns, ssl, certificate | docs `/custom-domains`, new tab |
| Git credentials | Connect GitHub, GitLab, or Bitbucket | git, github, gitlab, bitbucket, repo, repository | `/u/<user>/settings#account-security` |
| Compliance and documents | View compliance and documents | SOC II, SOC 2 Type 2, ISO 27001, ISO, HIPAA, HIPPA | `/documents` |
| HIPAA Compliance | View HIPAA compliance settings | hipaa, compliance | `/w/<workspace>/settings#hipaa-compliance` |
| Audit Logs | Export audit logs | audit, audit logs | `/w/<workspace>/settings#audit-logs` |
| Webhooks | Manage webhooks in Integrations | webhook, webhooks, integration, integrations | `/webhooks` |
| Metrics Stream | Manage metrics in Observability | otel, metrics stream, open telemetry | `/observability#metrics-stream` |
| Log Streams | Manage log streams in Observability | logstreams, log streams | `/observability#log-streams` |
| API Keys | Provision API keys | token, credential, api key | `/u/<user>/settings#api-keys` |
| SSH Keys | Provision SSH public keys | token, credential, ssh key | `/u/<user>/settings#ssh-public-keys` |
| CLI Tokens | Provision CLI tokens | token, credential, cli | `/u/<user>/settings#cli-tokens` |
| Container Registry Credentials | Manage credentials for external images | image, registry, docker, container, credential | `/w/<workspace>/settings#registry-credentials` |
| MCP Server | Manage your Render services from AI apps | mcp, model context protocol, cursor, claude, chatgpt | docs `/mcp-server`, new tab |
| Sandboxes docs (only for a workspace with sandbox groups) | Create a sandbox and run a command in it | sandbox, sandboxes | docs `/sandboxes`, new tab |
| Build Sources docs (only for a workspace with build sources; read 2026-12-26) | Reuse builds across services | build source, build sources, build reuse, builds source, builds sources, builds reuse | docs `/build-reuse`, new tab |
| Billing | Manage billing information | billing, payment, subscription, plan, invoice | `/billing` |
| Account settings | Manage your account and profile settings | settings, account, profile, user | `/u/<user>/settings` |
| Workspace settings | Manage team members and permissions | settings, workspace, team, members, users, permissions | `/w/<workspace>/settings` |

The same search also turns a pasted workflow or sandbox id (`trn-`, `tsk-`, `sbx-`, `snp-`, `flw-`, `frn-`) into an "Open …" shortcut, and a `<workflow>/<task>` query into an "Open task" shortcut. An id counts from 24 characters, by its shape alone: Render does not check that it exists. `sbx-` reads "Open sandbox" and `snp-` "Open snapshot"; the others belong to Render Workflows.

## Resources

Read without signing in on 2026-12-26 from the entry chunk `index-D8BgFBVb.js` and the `utils` and `strings` chunks it imports (w39/m7). Nobody watched a signed-in Render session. Find the code by `Show all ${`, by the list that opens ``[`Shortcuts`,[`Shortcut`]]`` and by the keyword list that holds `pserv`.

- **Names.** The query's spaces and slashes collapse to one space, and fuzzysort 3.1.0 scores `name` and `slug` together at a threshold of 0.4. `stapi` finds `storefront-api`, and `cat` does not find `production-customer-notifications-worker`. No resource kind that bex has selects a `slug`.
- **Ids.** `id` joins the keys only for a query of 24 or more characters that starts with a known prefix and `-`. There is no partial-id search.
- **Kind words.** A resource the name did not find is added when the lower-case query equals one of its kind's words, or is at least four characters that start one: static (`static`, `static site`), web, cron, worker, private (`pserv` too), `service` (every type under Services), `postgres` and `postgresql`, `database` (Postgres and Key Value), `key value`, `redis` and `valkey`, `blueprint`, `env group` and `environment group`, `project`, `environment`, `build source` and `build reuse`, `image` and `docker` (by the service's runtime), and the workflow and sandbox words.
- **Headings,** in this order: Shortcuts, Services, Projects, Environments, Environment Groups, Blueprints, Webhooks, Workflows, Sandbox Groups, Build Sources. Services holds services, cron jobs, Postgres and Key Value together. An empty heading is hidden.
- **Filter strip.** Over a query's results, and only there: All, then a tab per heading, without counts. A heading without matches is disabled, not hidden. A chosen kind without matches shows All until it has some, and clearing the query returns to All. It is a tablist: Left and Right wrap past disabled tabs, Home and End go to the first and last enabled one, and each selects as it moves. It scrolls sideways. Changing the results selects the first of them.
- **Order.** Each heading is sorted by when its rows last changed, newest first, and by nothing else, so an exact name does not lead. That time is the last deploy (or else the last update) of a service, the last update of a database, Key Value instance, environment group or build source, the last sync of a Blueprint, and the newest such time among a project's services and datastores.
- **Limits.** A heading keeps its 50 best matches. An exact name keeps its score; when every other match starts with the query they tie and the newest wins; otherwise the score decides, then the time. A ghost button under the heading reads "Show all 73 environment groups" and expands it for the current query. A type that no name matched is cut to its newest 8, without a button. Shortcuts is such a type.

### A result's row

Read on 2026-12-26 from the same entry chunk (w39/m8). Find the code by `Ungrouped services`, `data-global-search-result` and `batchedStatuses`.

| Kind | Place | Time | Status |
| --- | --- | --- | --- |
| Service, cron job, Postgres, Key Value | project / environment, else "Ungrouped services" | a service's last deploy, or else its last update; a datastore's last update | its own |
| Environment group | project / environment, else "—" | last update | none |
| Build source | project, else "—" | last update | none |
| Blueprint | none | last sync | its own |
| Webhook | none | its last delivery, "Never" with none | "Disabled", or how its last delivery went |
| Sandbox group | none | last update | "Ready" |
| Project, environment | "3 services", datastores counted | its newest member's, "Never" with none | rolled up from its members |
| Shortcut | its description | none | none |

- **An environment's name** reads "project / environment", or the bare name when its project is not in the answer. The project's name does not find it. A webhook has no kind word and no date to sort by.
- **Layout.** Icon, name, place, time and status on one line. On a small screen, two lines: name and status, then place and a short time.
- **Link.** An option holds a link. A plain click clears the query and closes the search. A click with Ctrl or Cmd, and a docs shortcut, which opens a new tab, do neither. Enter clicks the selected link with the same Ctrl or Cmd.
- **Freshness.** A status is read when its row first becomes visible, unless the resource is suspended. Nothing polls.

### Recent searches and `?search=`

Read on 2026-12-26 from the same entry chunk (w39/003), and the storage keys from `localStorage-C6Tn-4GZ.js`. Find the code by `Recent searches`, `Clear recent search` and `Search for anything`.

- **What it remembers.** The name of each result clicked, shortcuts and new-tab clicks included, not what was typed: ten per workspace, newest first, without repeats, in local storage (`render-recent-searches-by-owner`). A sign-out keeps them.
- **An empty query** shows them under "Recent searches", with "Clear recent" and an × per row. With none it shows a picture, "Search for anything". It never lists pages or resources.
- **A row** links to its resource when exactly one loaded resource has the name. Any other runs the search again. Either way the name moves to the front.
- **Keys.** Nothing is highlighted at first. Down moves focus to the first row and Up to the last, and both wrap.
- **`?search=api`** on a page load opens the search filled in, then drops the whole query string, the hash and the history state.
- **Two faults.** A write merges the stored list back in, so a removed name returns on reload. "Clear recent" writes an empty list over every workspace's.

## What bex answers

bex's search palette (`dashboard/src/common/components/dashboard-layout/global-search-dialog.tsx`) lists its pages under **Shortcuts**: the sidebar's destinations plus Workspace Settings and Account Settings. Render's shortcuts join that group (`search-shortcuts.ts`), with Render's keywords and matching rule:

- **A shortcut whose destination is already a page there** lends that page its keywords instead of adding a second row for the same place. Overview is bex's Projects page (`/`, titled Overview), Billing is `/billing`, and Environment Groups, Webhooks and the two Settings pages are pages of their own. "home" finds Projects and "invoice" finds Billing. A page still matches its own name at any length.
- **A section shortcut** opens the page at the section, under Render's name and description: Git credentials (`/settings#integrations`, the GitHub card; bex connects GitHub only, so the description reads "Connect GitHub"), Audit Logs (`/workspace/settings#audit-logs`), API Keys (`/settings#api-keys`), SSH Keys (`/settings#ssh-public-keys`), CLI Tokens (`/settings#cli-tokens`, the Connected agents card that lists the CLI's grant and revokes it; the description reads "Review and revoke CLI tokens"), Metrics Stream (`/observability#metrics-stream`), Log Streams (`/observability#log-streams`) and Container Registry Credentials (`/workspace/settings#registry-credentials`). Audit Logs is offered to an Admin only, because only an Admin's Workspace Settings has the section.
- **A pasted sandbox or snapshot id** of 24 characters or more leads the group, as Render's does (w39/m9).
- **A docs shortcut** opens bex's own page in a new tab: Environment variables (`https://bex.co/docs/platform/secrets`), Custom domains (`https://bex.co/docs/platform/custom-domains`), MCP Server (`https://bex.co/docs/mcp-server`) and Build Sources docs (`https://bex.co/docs/platform/build-sources`).
- **Landing.** A Settings page holds the section the URL names at the top while the cards above it load (`useHoldHashTarget` in `section-navigation.tsx`). The router scrolls to the hash once, and on Workspace Settings the Agents cards then shrink by about 2,000 px, which used to leave `#registry-credentials` scrolled past.

Names and descriptions are in every dashboard locale. Render's keywords stay English in every locale, as product terms ("token", "registry", "mcp").

### Resources in bex

bex follows the rules above since w39/m7 (`search-matching.ts` beside the dialog). Since w39/m9 it has all of Render's headings but Workflows, a non-goal, and the filter strip (`search-filter.tsx`). bex adds what Render's search lacks:

- **Part of an id** finds its resource (w6/m50), as a literal match: a few letters scattered over a random id match nearly every one.
- **A renamed service's original name and slug** find it (w4/147). Each name is scored alone, and the best score counts.
- **A build source's repository, branch and image** find it (w2/m613), as literal matches.
- **The kind a row shows** finds it in the user's language, by any part of the word (w4/342), beside Render's English words.

Since w39/m8 a row shows the place, time and status in the table above (`search-result-item.tsx`), stacks at 768px and below, and opens as a link the way Render's does. What differs:

- **A webhook sorts by its last delivery,** the time its row shows; Render leaves webhooks undated.
- **A click on a filter tab** leaves the cursor in the search field, and Up or Down on a tab returns to it, so the arrow keys and Enter go on working. A kind whose list is still loading stays enabled.
- **The link is the option itself.** A link inside an option is a control inside a control, which axe reports (`nested-interactive`).
- **The lists are read again as the search opens,** each once, over the cached rows. bex's lists carry the statuses, so there is no read per visible row. A place that is not read yet stays blank.
- **The kind is a column too** ("Web Service"), which Render leaves to the icon.
- **A project's status** is the line its Overview card shows ("All resources running", "2 resources need attention").
- **The time is short** ("3d") at every width, as in bex's tables.

### Recent searches in bex

bex follows Render's rules above since w39/003 (`recent-searches.tsx`, `use-recent-searches.ts`, `search-from-url.ts`). What differs:

- **A removal and a clear last,** and a clear empties the current workspace's list alone.
- **The list is the account's too** (`bex.recentSearches.<account>.<workspace>`). It outlives a sign-out, and another account signed in to the same browser is not shown it.
- **While a list is loading or could not be read,** every name searches again, since another resource may share it.
- **`?search=` leaves the address alone:** the other parameters, the hash and the history state stay, so a Logs link keeps its `q`.
- **The × is reached with Tab.** After a removal by keyboard focus moves to the next row's ×, and after the last one to the search field.
- **The placeholder** is an icon with the words "Search for anything".

## Omissions

These shortcuts have no bex destination, so bex shows no row for them:

- **Compliance and documents** and **HIPAA Compliance**: bex publishes no compliance documents and has no HIPAA workspace setting. The Documents page waits on the user's decision (`w4/746`); HIPAA-enabled workspaces are a non-goal ([ADR018](../ADR018/identity-workspaces-account.md)).
- **Sandboxes docs**: bex's docs have no sandboxes page yet (`bex.co/docs/platform/sandboxes` answered 404 on 2026-12-27), and the docs' owner has excluded sandbox guides. The shortcut waits on the user's decision ([w39/006](../../.pm/w39/blocked/006.md)).
