# Dead resource links: Render's not-found, deleted, no-access and load-error states

**Captured:** 2026-11-27, from Render's public dashboard bundle read without sign-in (`index-D5V4ZgbE.js` and the chunks it imports). No signed-in Render session was available, so the capture is bundle-only: strings and rules are quoted from the code, not from screenshots.  
**Implementation:** w3-routine/m706  
**Supersedes:** w9-routine/m55's redirect home with a "That resource doesn't exist or was deleted." toast (user decision 2026-07-17, Render unverified then, no ADR018 sign-off).

Render never redirects or toasts for a dead resource link: the URL stays, and the page draws one of the states below in place, inside the dashboard shell (a `Wrapper` with `mt-12 mb-20` around a ghost `EmptyState`: a 500 px column, the title as `type-heading-03`, the body as `type-body-02`, the buttons under them). A toast appears only after the user's own delete, which then navigates to the list.

## The states

Find each one in the bundle by the strings quoted here.

### Resource not found / deleted (`ResourceNotFound-CqxL2YY9.js`)

Props `resourceType`, `resourceId`, `resourceLabel`, `name`, `variant`, `links`, `title`, `renderBody`.

| Part | Unknown id (no cached name) | Deleted (the cache still holds its name) |
| --- | --- | --- |
| Title | `` `${resourceLabel} not found` `` | `` `${resourceLabel} deleted` `` |
| Body | "We couldn’t find `<id>`. It may have been deleted, or the link may be incorrect." | "**`<name>`** (`<id>`) was deleted." |

- The id is an inline `CodeSnippet` (a code chip); the name is `text-strong`.
- The title is chosen by whether `name` is set; `variant` (`unknown`, `deleted`, `preview`, `pull_request_preview`) only feeds analytics and the service's preview bodies. `title` and `renderBody` override the defaults.
- **Actions:** at most two buttons. The first link is the primary button (`links[0]`, or **Return home** when there is none). **Return home** (`/`) follows as a `secondary` button unless the primary already is Return home. The link list is built by `r(context, extra)`: the caller's own links, then **Go to project** (`/project/<prj-id>`) when the cached resource's `environment.project.id` is set, then Return home. So a deleted service in a project reads Go to project, then Return home; one in no project reads Return home alone; a link the caller adds first (View deploys) pushes Go to project out of the two buttons.
- **Analytics:** "Resource Not Found Viewed" on mount and "Resource Not Found Action Clicked" with the action (`go_to_project`, `go_to_dashboard`, `view_deploys`, `view_previews`).
- **Deleted vs unknown:** each caller reads a `missing…Context` fragment from Apollo's cache with `useFragment` (`missingServerContext`, `missingCronJobContext`, `missingSandboxGroupContext`, `missingWorkflowContext`: `id`, `name`, `environment { id name project { id name } }`). A query that comes back empty leaves the normalized entity in the cache, so a resource the dashboard had already read (its page open, or a list that showed it) reads as deleted, and a link to an id the dashboard never saw reads as not found.

### Deploy or build not found (`DeployDetailsHeader-BsF-c7WS.js`)

`ResourceNotFound` with `resourceLabel` `Deploy` or `Build`, `variant: unknown`, `links: [View deploys, Return home]` and its own body: "We couldn’t find `<id>` for **`<service name>`**. The link may be incorrect." The title is "Deploy not found" or "Build not found". It draws inside the service's own layout.

### Page not found (`Error404-CCmfI9sy.js`)

Title "Page not found", body "`<id>` doesn’t exist." (the id an inline code snippet; no body without an id), one primary button: `actionText` (default "Return home") to `actionUrl` (default `/`).

### Access denied (`Error403-jHswJleF.js`)

Title "Access denied", body "You don’t have access to `<id>`." ("You don’t have access to this resource." without an id), one primary button: `actionText` (default "Return home") to `actionUrl` (default `/`).

With a `joinHint` (`extensions.joinHint.workspaceId` on the GraphQL error, read by `errors-Bc7Ku8FH.js`), the page looks the workspace up among the caller's organizations (`query joinHintLookup { organizations { id name workspaces(currentMember: false) { id name orgPrivacy } } }`) and, when it finds it, adds a second paragraph:

- a public workspace: "It belongs to **`<workspace>`**, a workspace in **`<organization>`** that you can join." with a **Join workspace** button (`joinTeam(teamId)`, then a reload; a failure toasts "We weren’t able to add you to this workspace. Try again?");
- a private one: "It belongs to **`<workspace>`**, a private workspace in **`<organization>`**. Ask an admin for an invite." with Return home.

The error classifiers: a permission error is any GraphQL error with `extensions.code === 403`; not found is an error whose message includes `not found`.

### An error occurred (`lH` in `index-D5V4ZgbE.js`)

Title "An error occurred", body "`<id>` could not be loaded.", one primary button: `actionText` (default "Return home") to `actionUrl` (default `/`).

## Which page draws which state

Render's order on every page: loading → its skeleton; data → the page; then the rows below. "Other error" is a failure that is neither 403 nor not found.

| Render page | bex call site | 403 | Not found | Other error | Empty result, no error |
| --- | --- | --- | --- | --- | --- |
| Service (`/web`, `/worker`, `/pserv`, `/static/:id`) | `features/services/components/service-detail-layout.tsx` | Access denied + join hint | "Service not found" / "Service deleted" | redirect home | "Service not found" / "Service deleted" |
| Cron job (`/cron/:id`) | the same layout, for a cron job | Access denied + join hint | "Cron job not found" / "Cron job deleted" | redirect home | "Cron job not found" / "Cron job deleted" |
| Deploy (`…/deploys/:deployId`) | `features/deploys/components/deploy-detail-page.tsx` | Access denied | "Deploy not found" for `<service>`, View deploys | inline alert "We’re sorry. We weren’t able to load this deploy. Refresh and try again?" | skeleton |
| Cron job build | `features/build-sources/components/build-detail-page.tsx` (bex's build of a build source; Render opens those in a drawer, so its cron build page is the nearest) | "Build not found" | "Build not found" for `<service>`, View deploys | "Build not found" | skeleton |
| Build Source (`/build-sources/:id`) | `features/build-sources/components/build-source-layout.tsx` | Access denied, no id | Page not found | Page not found | Page not found |
| Postgres (`/d/:id`) | `routes/databases.$databaseId.tsx` | Access denied + join hint | Page not found (when the error's path is `database`) | blank | blank |
| Key Value (`/r/:id`) | `routes/keyvalue.$keyValueId.tsx` | Access denied + join hint | Page not found | Page not found | blank |
| Environment group (`/env-group/:id`) | `routes/env-groups_.$groupId.tsx` | Access denied + join hint | Page not found | redirect home | blank |
| Blueprint (`/iac/:id`) | `routes/blueprints.$blueprintId.tsx` | Page not found | Page not found | Page not found | Page not found |
| Webhook (`/webhooks/:id`) | `routes/webhook.$webhookId.tsx` | Access denied, **Go to Webhooks** | Page not found, **Go to Webhooks** | redirect home | blank |
| Project (`/project/:id`) | `routes/project.$projectId.tsx` | Access denied + join hint | Page not found | Page not found | Page not found |
| Sandbox group (`/sandbox-group/:id`) | `routes/sandbox-groups_.$sandboxGroupId.tsx` | Access denied + join hint | An error occurred | An error occurred | "Sandbox group not found" / "Sandbox group deleted" |
| Workspace (`/w/:id/*`) | `routes/w.$.tsx` | Access denied + join hint, read from the user's own workspaces and not from an error ([§ Lists](#lists-of-a-workspace-the-user-is-not-in)) | the same Access denied | — | — |
| `/resource/<id>` (`ResourceRedirector-DwoXTM_f.js`) | `routes/resource.$.tsx` (w3-routine/m705, w3-routine/159) | Access denied + join hint | "`<Label>` not found" by the id's prefix (Service, Cron job, Database, Key Value instance, Environment group, Sandbox group, Sandbox, Sandbox snapshot, Build source, Blueprint, Webhook, …; "Resource" otherwise), Return home only | redirect home | the same not found |

Pages outside bex's call sites draw the same components: Dedicated IPs ("Go to Dedicated IPs") and Private Links ("Go to Private Links") use Page not found, and the workflow pages use all four. Workflows and preview environments are non-goals here.

## Lists of a workspace the user is not in

**Captured:** 2026-12-28 for [w6/454](../../.pm/w6/blocked/454.md), from the same public bundle read without sign-in (`index-D8BgFBVb.js` and the chunks it imports; no request was sent to Render's API).

- **A link to such a workspace sends no list.** `/w/:id/*` (`AccountHomeRedirect-Dbbf4dxl.js`) looks the id up in the user's own workspaces (`workspacesForUser`). For one of them it switches to it and opens the rest of the path. For any other id it draws Access denied with the id, and the join paragraph when `joinHintLookup` finds the workspace in one of the user's organizations. A workspace that exists nowhere reads the same as one the user is not in.
- **Every list is sent for the workspace the browser has stored** (`render-owner` in local storage). The dashboard sets it from the user's own workspaces and does not check it again when it loads. So only a browser whose stored workspace the user has since left, or been removed from, sends a list for a workspace the user is not in.
- **What the Overview (`/`, `DashboardRoot-CXuplO6o.js`) then draws depends on the answer:**

| The answer to `servicesForOwnerOverview`, `databasesForOwner`, `redisesForOwner` and `projectsForOwner` | The page |
| --- | --- |
| an error with `extensions.code` 403 and no data | "We couldn't load your projects and services", "You don't have permission to view this workspace's resources." and **Try again** |
| any other error with no data, a `not found` one included | the same title, "Something went wrong on our end. Try again, and … if it keeps happening." and **Try again** (`unavailable` and `rate-limited` have sentences of their own) |
| an error beside data whose lists are null | nothing: a blank page |
| empty lists | the empty workspace |

- **One half of the Overview unread** (captured 2026-12-28 for [w6/478](../../.pm/w6/done/478.md)): the page waits for all four lists to settle. When only `projectsForOwner` failed, "We couldn't load your projects" stands in the Projects section; when any of the other three did, "We couldn't load your ungrouped services" stands in place of the whole Ungrouped Services list. Try again reads every list that failed again, and is disabled with a spinner meanwhile.
- **The body goes by the HTTP status** of the response or of the GraphQL error (`errors-De7HbXLe.js`): 403 is the permission sentence; 429 "Too many requests. Wait a moment, then try again."; 502, 503 and 504 "Render is having trouble loading this page. Try again in a few minutes."; a request that got no answer "Check your internet connection, then try again."; anything else "Something went wrong on our end. …". When both halves failed, the projects' error decides.
- Blueprints and Environment Groups draw the same block ("We couldn't load your Blueprints", "We couldn't load your environment groups"). Build Sources draws Access denied with no id for a 403, Page not found for a `not found` error and An error occurred for any other. Webhooks draws "An error occurred."
- **No list reads `joinHint`.** Only the pages of one resource do.
- **Not in the bundle:** which of these answers Render's API gives. The client has a sentence for a refused workspace and none for one it cannot find, which fits a 403, but it would draw a 403 for a role as well.

bex's `/w/<id>` draws the same Access denied, from the user's own workspaces too. Its dashboard checks the stored workspace against them on every load and falls back to the first, so it sends no list for a workspace the user is not in. A GraphQL client that does reads `forbidden` ([ADR018 § API contract](../ADR018/api-contract.md), "List `ownerId` and `environmentId` it cannot find").

## What bex draws

w3-routine/m706 replaced `useNotFoundRedirect` at every call site above (`dashboard/src/common/components/resource-not-found.tsx`, `dashboard/src/common/lib/resource-read-state.ts`):

- **Not found** draws the row's own state: "`<Label>` not found" / "`<Label>` deleted" with Go to project and Return home on a service, cron job and sandbox group, the deploy and build wording with View deploys and View builds, and Page not found (with Go to Webhooks on a webhook) on the others. A sandbox group's not-found answer draws "Sandbox group not found", where Render draws An error occurred for any error: bex-api reports a dead id as a `NOT_FOUND` error where Render's API answers an empty result. The deleted variant reads the resource's name and project from the Apollo cache, as Render's `missing…Context` fragments do. The dashboard's own delete keeps its own landing and success toast (w4/645).
- **No access** (bex-api's `FORBIDDEN`, which it answers for a resource in a workspace the caller is not in) draws Access denied with the id on every page but the build source, which names no id as Render's does (Render's Blueprint draws Page not found for it instead), and `/w/<id>` for a workspace the caller is not in draws it with the workspace id. Apollo caches a refused read's null without its error, so the route loaders keep a `forbidden` state (and any `joinHintWorkspaceId`) the pages read. When a refused by-id GraphQL read targets a resource in an organization workspace whose organization the caller belongs to as an Owner or Member (not a Guest), bex-api attaches `extensions.joinHint.workspaceId` on GraphQL (nothing on REST), and Access denied looks the workspace up in `organizations` to add Render's second paragraph with **Join workspace** (reloading on join, toasting Render's error on failure) for a public workspace or the invite-only wording for a private one (w3-routine/158).
- **Other errors** on a resource page draw An error occurred with the id and Return home on every page, where Render redirects home on some pages and draws a blank page or Page not found on others. A deploy or a build keeps its own in-page load error, under the live service or build source. An expired session keeps bex's Sign in state (w3-routine/m80).
- **A failed refresh of a page already loaded** draws none of these states (w39/m1): the page stays, with "Couldn't refresh this page. Showing the last loaded details." and Try again over it until a refresh succeeds. Only an answer about the resource itself replaces it: not found, refused, or signed out. This is Render's own order, data before errors. Render's bundle (`index-DNaoEKxd.js`, read 2026-12-22) has no such line, and reads most of its by-id queries with `errorPolicy: "all"`, which leaves a query empty after a failed refresh; how its page then looks was not seen live.
- **A list with nothing to show** on the Overview, Blueprints and Environment Groups draws Render's block from § Lists, with "bex" for "Render" (`dashboard/src/common/components/list-load-error.tsx`, [w6/478](../../.pm/w6/done/478.md)). The kind is read from bex-api's error code, and from the HTTP status where a gateway or the rate limiter answered; a request that ran out of time reads as an outage. Three states are bex's own: an expired session keeps Sign in, Environment Groups says when the deployment has no secret store, and a failed refresh of a list already read, an empty one included, keeps what is on screen under the notice above. While the ungrouped resources are unread, the Overview says "Some resources couldn't be loaded." over its project cards, which count only the lists that were read.
- The document title is the drawn title: "Service not found ・ bex Dashboard", "Access denied ・ bex Dashboard", and so on.
- `/resource/<id>` for a known prefix keeps `/resource/<id>` while it resolves the id against that prefix's GraphQL query (w3-routine/159): a found id redirects with sub-path, query and hash kept; a dead id (not-found error or empty answer) draws Render's "`<Label>` not found" with Render's prefix label table and Return home alone; a refused read (403) draws Access denied (with `joinHint` when present); any other error, an unknown prefix, and a short/malformed id redirect home.
