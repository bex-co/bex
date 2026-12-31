# Render Blueprint pages capture (w3-routine/m677)

A Blueprint's pages on Render, from its public dashboard bundle, and where each part of bex's former single Blueprint page went. w3-routine/m678 (the sync page), w3-routine/m679 (Settings), w3-routine/m680 (Resources) and w3-routine/m681 (Create Blueprint) extend this capture with their page's detail.

## Evidence (2026-11-26)

Read 2026-11-26 for w3-routine/m677 from Render's public dashboard bundle, without sign-in. Not walked signed in: no signed-in Render session was available to this run, so the bundle is the evidence, as it was for the Postgres and Key Value pages ([postgres-dashboard.md](postgres-dashboard.md), [key-value.md § Pages](key-value.md#pages-sidebar-routes-and-info-w3-routinem649-2026-11-25)).

`https://dashboard.render.com/` loads `assets/index-D5V4ZgbE.js` (sha256 `8d15889ace2d…`, the same file the milestone was filed against on 2026-11-25), which holds the layout, its route table, its header and its three pages. `assets/urls-ubVUii_6.js` builds the URLs. The hashes change with every Render deploy, so find the code by these strings: the layout's route id `iac-source-app`, the sidebar's `hrefPattern` `/blueprint/:id/syncs`, `Manual sync`, `Disconnect Blueprint`, `No resources managed by this Blueprint` and `No syncs yet.`.

## Layout and sidebar

`/blueprint/:id` renders the layout (`id: "iac-source-app"`) in the shared resource shell. Its sidebar is one group with no label:

| Entry | `href` | Also active on |
| --- | --- | --- |
| **Resources** | `/blueprint/<id>/resources` | the bare `/blueprint/<id>` |
| **Syncs** | `/blueprint/<id>/syncs` | a sync's page, `/blueprint/<id>/sync/:syncId` |
| **Settings** | `/blueprint/<id>/settings` | — |

- No entry depends on a permission. The shell draws all three before the Blueprint loads (`initialSideNav` already holds them).
- The back link reads **Blueprints** (`backHref: "/blueprints"`, `backTitle: "Blueprints"`).
- The breadcrumb is **Blueprints** (`/blueprints`) → the Blueprint's name, or its repository's name when it has none. The name crumb carries a menu of the workspace's other Blueprints.

## Routes

Under the layout, one `*` child (the header shell) holds the pages:

| Path | Page |
| --- | --- |
| `*`, `resources` | Resources (the bare URL shows Resources with the URL unchanged, and so does any unknown sub-path) |
| `syncs` | Syncs |
| `sync/:syncId` | one sync's page (w3-routine/m678) |
| `sync` | the sync handed over by navigation state, else a redirect to `/blueprint/<id>/syncs` |
| `settings` | Settings |

`urls-*.js` builds `/blueprints`, `/blueprint/new`, `/blueprints/new`, `/blueprint/${id}`, `/blueprint/${id}/resources`, `/blueprint/${id}/sync[/${syncId}]` and `/blueprint/generate`.

## Header and title

- The resource header names the Blueprint and carries one action, **Manual sync**, with a refresh icon after its label. Without `updateBlueprint` it is disabled behind the no-permission tooltip.
- Manual sync plans a sync (`planIACSync`) and opens that sync's page with it (w3-routine/m678). A failed plan shows a dismissible **Sync Error** banner above the page.
- The document title is `<name> ・ Blueprint` on every page (the repository's name when the Blueprint has none).
- An id that does not resolve draws the not-found page.

## Pages

- **Resources** has no title of its own: its tables of services and datastores, Build Sources and Environment Groups, or `No resources managed by this Blueprint` ([§ Resources](#resources-w3-routinem680)).
- **Syncs** opens with the title "Syncs", then the sync cards, newest first, each linking to its page (w3-routine/m678), or `No syncs yet.`.
- **Settings** is one card titled "Settings": Name, Auto Sync, Sync Hook (when the Blueprint has a sync key), Branch, Blueprint Path, Git Credentials (w3-routine/m679). Below the card, **Disconnect Blueprint** (a critical button, behind the same tooltip without `updateBlueprint`).

## A sync's page, Syncs and the sync card (w3-routine/m678)

Read 2026-11-26 for w3-routine/m678 from the same bundle, without sign-in: `index-D5V4ZgbE.js` (sha256 `8d15889ace2d…`, unchanged), `IACSyncCard-CwII5eI4.js` (`1f4ec599d75e…`, the card), `iac-D9RnC10j.js` (`be64bc010544…`, the GraphQL documents and the sync states) and `urls-ubVUii_6.js` (`830179d15f15…`). Find the page by `Couldn't approve this sync. Try again.`, the card by `View details`, the list by `No syncs yet.`. No signed-in Render session was available, so this too is bundle-only.

### Sync states

`created`, `pending`, `running`, `success`, `error` (`iac-*.js`). `success` and `error` are terminal; every other state is still moving, and `created` is a plan waiting for **Approve**.

### The sync card

One `EventCard` per sync (`IACSyncCard-*.js`):

| State | Icon | Tone | Animated | Badge |
| --- | --- | --- | --- | --- |
| `created` | workflow | neutral | no | none |
| `pending`, `running` | workflow | neutral | yes | the state's name, small, animated |
| `success` | a check | success | no | none |
| `error` | a cross | critical | no | none |

- The first line is the commit, monospace: its short id, linked to the commit on the Git provider in a new tab, a colon, then the commit message (one line, the full message as its title). A sync without a commit has no first line.
- **View details** links to the sync's page.
- On the right, the relative creation time, refreshed every 30 seconds.

### Syncs

- The title "Syncs", then the cards, newest first, read 20 at a time with infinite scroll (`executions(before, limit)`, `hasMore`), or "No syncs yet.".
- A subscription prepends each new sync as it starts, so a push or a Manual sync appears at the top without a reload.
- The list includes a sync still `created` (the card has an icon for it): a plan waiting for approval is on Syncs.

### A sync's page

`/blueprint/<id>/sync/<syncId>` reads the sync (`iacExecution(id)`: `plan`, `state`, `actionStates { state message }`, `commit { id shortId message }`, `errors`) and draws:

1. The title `Sync: <short id>` (`Sync` alone when the sync has no commit).
2. The sync's card, without View details.
3. A card listing the plan's actions, one row per action, an update split into one row per changed sub-resource. Each row starts with its state's icon (`created` an outlined next arrow, `pending` a warning clock, `running` a spinner, `success` a green check, `error` a red cross, anything else an unknown mark), then the action's sentence by kind ("Create web service **api**", "Update … to …", "Associate … with this Blueprint"), the plan in parentheses where one applies, and an errored action's reason ("deploy failed" links the failed deploy). There is no delete: a resource dropped from the file is not removed.
   - A plan with no actions reads **Resources already up to date**, and a failed sync with no actions and no errors reads the critical callout **We weren’t able to fully sync these resources.** ("If you continue to see this error, " and a link that opens support chat).
   - The card shows only when the plan has actions or the sync has no errors, so a failed plan shows its errors alone.
4. While the sync is `created`, **Approve** under the actions (`approveIACSync(sourceId, executionId)`). It stays while the mutation runs or after it failed; a failure reads the server's message, or "Couldn't approve this sync. Try again.". The page sends no env var values: the create flow is where Render asks for `sync: false` values.
5. When the sync has errors, a card: "There was a problem syncing with your Blueprint:" ("There were a few problems" for several), then each error's path and message, and the Blueprint file at the commit with the erroring lines marked.

**A plan's warnings are on neither page (read 2026-12-31, w8-routine/601).** Render's API answers a plan's `notices`, warnings among them, and its dashboard never asks for them. In the bundle without sign-in (`index-D8BgFBVb.js`, sha256 `398a1a5dfc6b…`; `iac-DgdGM7iT.js`, `5db014d191cf…`; `NewFromIAC-wve6g96I.js`, `f7b4d76a39b1…`), `iacExecution` and both `planIACSync` mutations select `plan`, `state` and `errors` but no notice or warning, and the two pages read only `actions` of the plan. The create page takes any `errors` as "A Blueprint file was found, but there was an issue" and shows no plan beside them, so a file that applies cannot carry its warnings there. Not seen: a signed-in page of a file with a warning.

A sync that is not terminal subscribes to its state and action states, so the page follows it to the end, Approve's run included. The sidebar's **Syncs** is the open entry.

`/blueprint/<id>/sync` with no id draws the sync handed over in the navigation's state (a plan Manual sync just made that saved no sync, so a plan with no changes reads Resources already up to date) and redirects to `/blueprint/<id>/syncs` when there is none.

#### Action sentences (`WR`), resource links (`qR`–`$R`), inline file errors (`rL`) and Syncs scroll (`mP`) (w3-routine/m719)

Read 2026-11-29 from the same bundle (`index-D5V4ZgbE.js`, `CodeSnippet-OVIRl2YL.js`, `common-CO9pVeTP.js`, `freeTierPlans-PE7Ufc9i.js`, without sign-in):

- **Service type naming (`ez` + `Ny`):** `web` → `web service`, `pserv` → `private service`, `worker` → `background worker`, `cron` → `cron job`, `static` (or `runtime === "static"`) → `static site`, fallback `service`.
- **Resource links (`qR`–`$R`):** each helper checks the workspace's live resource list (matched by type + name for services, by name for databases, Key Value, env groups, build sources and projects). An existing resource renders as an inline link to its detail page; a not-yet-created resource renders in `<strong>`. After a create action reaches `success`, `dL` refetches the workspace list after 1 s so the name becomes a link.
- **Plan in parentheses (`uL` + `rSe` in `sSe`):** `rSe` lists Render's free and static plans (`plan-sts-001`, `plan-srv-012`, `plan-dpg-011`, `plan-red-002`). On create actions whose plan is paid (outside `rSe`), `sSe` appends ` (<plan>)` (capitalized, e.g. `(Starter)`, `(Basic-256mb)`) after the action sentence; free and static plans omit the parentheses.
- **Update splitting (`aSe` in `sSe`):** `UpdateService`, `UpdateDatabase`, `UpdateRedis`, `UpdateEnvironment`, `UpdateEnvVarGroup` and `UpdateArtifactSource` expand into one row per changed field/sub-action, each carrying the parent action's state icon.
- **`WR` action sentences for bex's Blueprint resource kinds:**

| Resource / Action | Render `WR` sentence |
| --- | --- |
| Create service (`JL`) | `Create <type> <name>` (+ ` using build source <bs>` when linked) (+ ` (<plan>)` when paid) |
| Create Postgres (`WL`) | `Create database <name>` (+ ` (<plan>)` when paid) |
| Create Key Value (`qL`) | `Create Key Value <name>` (+ ` (<plan>)` when paid; `Redis` only for legacy `type: redis`) |
| Create build source (`yL`) | `Create build source <name>` |
| Create env group (`MR`) | `Create environment group <name>` |
| Create environment (`NR`) | `Create environment **<project> / <name>**` |
| Associate (`vL`, `wL`, `TL`, `xL`, `UL`) | `Associate <type> <name>` / `database <name>` / `Key Value <name>` / `build source <name>` / `environment group <name>` `with this Blueprint` |
| Service scalar field (`_L`, `yR`, `QL`, `tR`, `nR`, `rR`, `iR`, `aR`, `oR`, `sR`, `cR`, `lR`, `uR`, `dR`, `fR`, `pR`, `mR`, `UR`) | `Update <type> <name> <field label> to <code><value></code>` (`plan`, `runtime`, `repo`, `branch`, `build command`, `start command`, `pre-deploy command`, `registry credential`, `initial deploy hook`, `schedule`, `health check path`, `static publish path`, `Dockerfile path`, `Docker command`, `base directory`, `root directory`, `number of instances`, `auto-deploy setting`, `auto-deploy-trigger setting`) |
| Service `maxShutdownDelaySeconds` (`vR`) | `Update <type> <name> max shutdown delay to <code><N> seconds</code>` |
| Service `renderSubdomainPolicy` (`hR`) | `Enable` / `Disable onrender.com subdomain on <type> <name>` (bex names its own subdomain) |
| Service `maintenanceMode` (`gR`, `_R`) | `Enable` / `Disable maintenance mode on <type> <name>` · `Update maintenance mode URI on <type> <name> to <code><uri></code>` |
| Service `disk` (`bR`, `xR`) | `Add disk to <type> <name> mounted at <code><mountPath></code>` · `Update disk on <type> <name> to be mounted at <code><mountPath></code>` |
| Service `scaling` (`ER`, `DR`) | `Add autoscaling to` / `Update autoscaling for` / `Remove autoscaling from <type> <name>` (+ ` · CPU: N%, Memory: M%, Instances: min-max`) |
| Service `buildFilter` (`CR`, `wR`) | `Add build filter to` / `Update build filter for` / `Remove build filter from <type> <name>` |
| Service `buildSource` (`SL`, `CL`) | `Update <type> <name> build source to <bs>` · `Remove build source <bs> from <type> <name>` |
| Service `image` (`UpdateServiceImage`) | `Update Image for <type> <name>` (image URL before → after) · `Remove <type> <name> Image` |
| Service `domains`, `routes`, `headers`, `ipAllowList` (`OR`, `VR`, `HR`, `VL`) | `Add domain <code><host></code> to <type> <name>` · `Update <type> <name> routes` / `headers` / `IP allowlist` |
| Service `envVars` (`kR`, `AR`, `jR`) | `Create`/`Update environment variable with key <code><key></code> for <type> <name>` · `Add environment group <eg> to <type> <name>` (keys/names only, never secret values) |
| Postgres updates (`ML`, `PL`, `NL`, `RL`, `zL`, `IL`, `KL`) | `Update database <name> plan to <code><plan></code>` · `Update database <name> disk size from <from> GB to <to> GB` · `Enable`/`Disable high availability on <name>` · `Enable`/`Disable storage autoscaling on <name>` · `Enable`/`Disable connection pooling on <name>` · `Update <name> IP allowlist` · `Add`/`Remove read replica <rep> to`/`from <name>` |
| Key Value updates (`HL`, `EL`, `DL`, `BL`) | `Update <name> plan to <code><plan></code>` · `Update <name> maxmemory policy to <code><policy></code>` · `Update <name> persistence mode to <code><mode></code>` · `Update <name> IP allowlist` |
| Build source / env group updates (`bL`, `zR`) | `Update build source <name>` · `Update environment group <name>` |
| Resource environment moves (`kL`, `RR`, `FL`, `AL`, `BR`) | `Add <kind> <name> to the <code><project / env></code> environment` · `Update <kind> <name> environment from <code><from></code> to <code><to></code>` · `Remove <kind> <name> from the <code><from></code> environment` |
| Environment settings (`FR`, `IR`) | `Update environment <name> to isolated`/`unisolated` · `Update environment <name> to protected`/`unprotected` |

- **Excluded Render actions (`.pm/DO_NOT_DO.md`):** Workflow actions (`CreateWorkflow`, `UpdateWorkflow`, `CaptureWorkflow`, `ZR`) and PR preview actions (`UpdateIACPullRequestPreviewsEnabled`, `UpdateIACPreviewGeneration`, `UpdateIACPullRequestPreviewsExpireAfterDays`, `UpdatePullRequestPreviewEnabled`, `UpdatePreviewGeneration`) are deliberate non-goals per [`DO_NOT_DO.md`](../../.pm/DO_NOT_DO.md).
- **Inline file errors (`rL` + `CodeSnippet`):** `rL` fetches `blueprintContents(ref: commit?.id || branch, path, provider, repoName, repoOwner)` on both a sync's page (`rz`, using `commit?.id || branch`) and Resources (`Wxe`, using `branch`). It matches errors to 1-based line numbers in the file, renders unmatched/document errors in a `<dl>` above the snippet in critical text, and renders the YAML in `MultiLineCodeSnippet` (`wrapLines: true`, `hideExpandButton: true`, 1-based sticky line numbers) with erroring lines highlighted in destructive background and the error text appended inline after the code (prefixed by `sr-only` `" Error: "`). When file contents are unavailable, only the error list renders.
- **Syncs scroll (`mP` in `sz`):** `sz` wraps the sync-card list in an infinite-scroll container (`mP`, `threshold: 250` px from the viewport bottom, `useWindow: true`) that calls `loadMore` while `hasMore` is true and renders the skeleton loader (`CS`) while fetching the next page.

#### Postgres read replica changes

On 2026-12-15 we checked the [public dashboard bundle](https://dashboard.render.com/assets/index-DIMk472h.js) (SHA-256 prefix `05b1d24956d26063`). Its `UpdateDatabaseReadReplicas` component (`uP`) compares names. It lists removals in the old order, then additions in the new order under one database action. The [Blueprint reference](https://render.com/docs/blueprint-spec#database-replicas) confirms that omitting the field preserves all replicas and an empty list removes them all. This evidence covers public client code and documentation. We did not run a signed-in Render sync.

In [bex](../../.pm/w33/done/m1196/README.md), replacing `east, west` with `west, reporting` showed “Remove read replica east from orders” and “Add read replica reporting to orders”. After approval the same sync still showed both names. Clearing the resulting list showed two removals. The links pointed to the parent database. An earlier sync with only a field path kept the generic sentence. Local Chromium rendered the pre-approval and post-approval GraphQL results from the PostgreSQL fixture at 1280 and 390 pixels. The failure and historical cases used simulated records.

A renamed replica keeps its identity under Render's name matching ([w6/m1160](../../.pm/w6/done/m1160/README.md)). A sync that declares the replica's new name keeps it, with the key its rename stored, so its id, hosts and history stay. A sync that declares its former name removes it and adds a new replica, whose key is `<name>-2` because the former name is still the removed replica's key. Render matches replicas by name the same way (`uP` above). `TestBlueprintReadReplicasKeepTheirKeys` (`lego/backend/internal/apps/blueprint_plan_test.go`) pins both. A Blueprint sync and `setDatabaseReadReplicas` replace the set through the same `postgres.ReplaceReadReplicas`. On production on 2026-12-22, `setDatabaseReadReplicas` with `[{name: reports}]` kept the replica then named `reports` (key `reports-2`) and removed the one renamed from `reports` to `Analytics EU`.

#### Service variables and group links

On 2026-12-15 we verified the three service `envVars` sentences in the table above against Render’s [public dashboard bundle](https://dashboard.render.com/assets/index-DIMk472h.js) (SHA-256 prefix `05b1d24956d26063`). In that build `JP` names a key to create, `YP` names a key to update and `XP` names a group to add. Render’s [Blueprint reference](https://render.com/docs/blueprint-spec#setting-environment-variables) explains which variables persist on subsequent syncs. We did not run a signed-in Render sync.

The [bex fixture](../../.pm/w33/done/m1197/README.md) added the group `shared`, created `ADDED` and `TOKEN`, and updated `APP_ENV` on the web service `web`. Its four rows shared a single action state. An unchanged literal, an existing generated key and a subsequent `sync: false` entry contributed no rows. The next plan had no changes.

REST and MCP returned the same names in `rawPlan.actions`. GraphQL returned the same four changes from the saved sync before and after approval. At both stages a restricted reader saw only a possible change. All three validation adapters agreed for both readers and refused an existing service’s reference to a missing database. We used local PostgreSQL 17 with a simulated cluster and an in-memory secret store. Chromium rendered the saved GraphQL responses at 1280 and 390 pixels. A simulated association with a failed update showed its reason once. Historical plans, Build Source updates and environment group edits retained their summaries.

#### Following a sync started elsewhere

On 2026-12-15 we checked Render’s [public dashboard bundle](https://dashboard.render.com/assets/index-DIMk472h.js) (SHA-256 prefix `05b1d24956d26063`). Its `TF` handler prepends unseen execution IDs and keeps paging older executions. Its `CF` handler follows one nonterminal execution, updating its state and action states. This was a source check without sign-in. We did not measure Render latency.

In bex, each visible Syncs list and nonterminal review opens a credentialed event stream scoped to the Blueprint and owner. A review also names the sync. PostgreSQL [delivers notifications at commit](https://www.postgresql.org/docs/17/sql-notify.html). The API shares one listener across open streams and sends a refresh hint after [LISTEN takes effect](https://www.postgresql.org/docs/17/sql-listen.html) and after each relevant change. The stream carries no plan or resource details. The browser reads GraphQL again. A visible page checks every 25 seconds for missed changes, including a waiting plan passing 24 hours without a write. While applying without the stream it checks every three seconds for up to a minute.

We opened the real dashboard pages in local Chromium at 1280 and 390 pixels with touch emulation at the narrower width. A separate client wrote to disposable PostgreSQL 17 through another API instance. We held both polling intervals, used a simulated cluster and paused service creation to observe intermediate states. Across three runs, the new sync appeared at the top of both histories in 57–66 ms. After two 20-row pages were open, all 44 rows were reachable exactly once. A draft survived a change to its plan’s note. Replacement removed Approve, closed the old review stream and left the new form empty. Approval changed the same ID to running in 34–110 ms. When the second create hit a quota, the first stayed successful and the third stayed unstarted. The page showed the refusal once beside the failed action and closed the review stream. On the third run we dropped all four streams while the second create was running and let it fail during the disconnect. Each browser reopened its stream and read once. Both lists and both reviews showed the failure 3.31 seconds after we released the write. These are local observations.

In the PostgreSQL adapter checks, the dashboard’s GraphQL history included the waiting plan. REST and MCP omitted it and preserved their existing cursors, including a cursor naming a waiting plan, consistent with [Render’s REST history](https://api-docs.render.com/reference/list-blueprint-syncs). After approval all three histories listed the same ID. GraphQL detail exposed the per-action progress and failure. The REST and MCP histories kept their public failure messages. Separate checks covered manual and push runs, a dropped database connection, rollback, revoked access, hidden tabs and expiry without a write.

### Manual sync

The header's **Manual sync** runs `planIACSync` with the Blueprint's repository, branch and path, then navigates to `/blueprint/<id>/sync/<executionId>` (or `/sync` when the plan saved none) with the planned sync in the navigation's state. A failed plan shows a dismissible **Sync Error** banner with the server's message above the page. Settings' branch change opens the sync it returns the same way.

### What Approve must check (bex, t001 step 2)

Render's Approve carries no confirmation phrase, and neither does bex's `approveBlueprint`. bex refuses, at planning and again when the approved plan applies, what the reviewed-commit sync dialog asked about:

- **A protected environment.** A non-Admin's plan that would create a resource in a protected environment, or move one in or out, fails with a located notice (`blueprintProtectedPlacementProblems`, w3-routine/m281), and the apply runs the same check before its first write ([protected-environments.md](protected-environments.md): Admins only). bex-api issues no confirmation phrase for a protected environment since w8-routine/187, so the dialog's protected branch no longer fires.
- **Another Blueprint's resource.** A plan naming a resource another Blueprint manages fails with a notice naming the owner and Render's two ways forward, a `create_new` Blueprint or releasing it from the other Blueprint's file (`plannedOwnershipNotice`, w8-routine/251), and an approved plan's apply refuses it without a phrase (`withPlannedApply`).

So Approve needs no guard of its own, and the sync dialog can retire. What retires with it is the dashboard's typed takeover of a resource another Blueprint manages: Render has no such takeover, and `syncBlueprint` with `confirm` stays on REST, GraphQL and MCP for the clients that use it.

## Settings and Disconnect Blueprint (w3-routine/m679)

Read 2026-11-27 for w3-routine/m679 from the same bundle, without sign-in: `index-D5V4ZgbE.js` (sha256 `8d15889ace2d…`, unchanged since 2026-11-25) holds the page, its rows and the modal. Find the page by `A unique name for your Blueprint.` and `Disconnect Blueprint`, the error wording by `Failed to update Blueprint. Please try again.`, the Branch row by `Branch not found in this repository. Choose another branch.`. No signed-in Render session was available, so this too is bundle-only, and no Blueprint's Settings was opened.

### The Settings card

One card titled **Settings**, its rows in this order. Each is a `RowInput`: the value read-only with an Edit action, then Save and Cancel while editing. Without `updateBlueprint` every row is read-only behind the no-permission tooltip.

| Row | Help | Control and refusals |
| --- | --- | --- |
| **Blueprint Name** | "A unique name for your Blueprint." | A text input. Empty reads **Required**. A name another Blueprint of the workspace has reads **Name already in use**, checked as typed (`blueprintNameExists(name, ownerId)`) and again when a save is refused as a duplicate. |
| **Auto Sync** | `Automatically sync changes to your Blueprint file? Select "No" to handle syncs manually.` | A select: **Yes** / **No**. It reads No when the Blueprint's status is paused, Yes otherwise (`setIACAutoSync(sourceId, autoSync)`). |
| **Sync Hook** | "Your private URL to trigger a sync for this Blueprint. Remember to keep this a secret." | Only when the Blueprint has a `syncKey`: the read-only URL `<api>/sync/<id>?key=<syncKey>`. Render's docs do not mention it. |
| **Branch** | "The Git branch to build and deploy." (the shared Branch row services use) | The repository's branch picker (`updateIacSourceBranch(id, branch)`). Empty reads **Required**. A branch the repository lacks reads **Branch not found in this repository. Choose another branch.**, and a failed lookup "Couldn't check that branch. Try again.". |
| **Blueprint Path** | "The path to the Blueprint file in your repo (e.g., `infra/render.yaml`). Defaults to `render.yaml` at the root of your repository." | A file picker over the repository at the branch, placeholder `render.yaml` (`updateIacSourcePath(id, path)`). |
| **Git Credentials** | — | Whose Git access syncs use, with Use My Credentials. A signed-off divergence ([`DO_NOT_DO.md` #GIT-WORKSPACE-OWNED](../../.pm/DO_NOT_DO.md)). |

The Branch and Blueprint Path rows word a refusal with one function (`sL`): a server message containing `not found: file:` reads `Blueprint file "<path>" not found on "<branch>" branch. Please check that the file exists on this branch.` (with the path the save reads, `render.yaml` when none, and the branch it reads from; `Blueprint file "<path>" not found. Please check that the file exists in your repository.` when there is no branch), any other refusal reads the server's own message, and a failure with no message reads **Failed to update Blueprint. Please try again.**

After a save, the Auto Sync, Branch and Blueprint Path mutations each select an `execution { id }`, and when one comes back the page navigates to that sync (`/blueprint/<id>/sync/<executionId>`). Whether Render plans a sync on those saves was not seen: its REST `PATCH /blueprints/{blueprintId}` says of `branch` "The branch must contain a Blueprint file at the configured path. Updating this field does not plan a sync.", and answers 404 for "the Blueprint file could not be found at the requested path when the branch is unchanged" (pinned `render-public-api-1.json`).

### Disconnect Blueprint

Below the card, a critical **Disconnect Blueprint** button (disabled behind the no-permission tooltip without `updateBlueprint`) opens a modal titled **Disconnect Blueprint**:

1. "Resources will no longer sync automatically from your Blueprint file."
2. "This will not delete the file itself. This will not delete the managed resources. You can always connect your file later from the Blueprint page."
3. "Are you sure you want to disconnect your Blueprint spec **&lt;name&gt;**?" (the name in semibold)

**Cancel** (secondary) and a critical **Disconnect Blueprint** (`deleteIACExecutionSource(id)`, loading while it runs). A refusal shows its message in an error callout inside the modal, which stays open; success removes the Blueprint from the list's cache and opens `/blueprints`.

## Resources (w3-routine/m680)

Read 2026-11-27 for w3-routine/m680 from the same bundle, without sign-in: `index-D5V4ZgbE.js` (sha256 `8d15889ace2d…`, unchanged since 2026-11-25) holds the page and its three tables, `iac-D9RnC10j.js` (`be64bc010544…`) its query, and `artifact-sources-table-utils-B6M4NPij.js` (`d5c90c8f06f4…`) the Build Sources table's grouping. Find the page by `No resources managed by this Blueprint`, the Build Sources table by `Build Source Name`. No signed-in Render session was available, so this too is bundle-only.

### What Render reads

The page runs `executionSourceResources(id)` network-only: `iacExecutionSource.resources`, each a full object (`Server`, `CronJob`, `Database`, `Redis`, `EnvGroup`, `WorkflowService`, `ArtifactSource`). It splits them three ways: the environment groups, the build sources (`ArtifactSource`), and everything else.

- **The file has problems.** When the query fails with a validation error, the page draws one card instead of the tables: "There was a problem syncing with your Blueprint file:" ("There were a few problems" for several), each error's path and message in the critical color, then the Blueprint file at the branch with the erroring lines marked. A payment error opens the payment modals instead.
- **The repository is out of reach.** When the query fails with `not found`, the page draws "Render cannot access the following repo:", the repository's URL, and "Please make sure the repository exists, or if this is a private repository, connect your Git provider to Render."
- **Nothing to list.** A card reading **No resources managed by this Blueprint**.

### The three tables

Each table is drawn only when it has rows, in this order, 32 px apart, with no heading of its own:

| Table | Columns | Rows |
| --- | --- | --- |
| The resource table (`ServicesTable`, the Overview's and a project environment's) | a type icon (its type as a tooltip), **Service Name** (linked, with the Blueprint badge), **Status**, **Runtime** (a pill), **Region**, **Updated** (relative), the row menu | the services, Postgres, Key Value and workflows; sortable; selectable into the action bar |
| Build Sources | **Build Source Name** (an icon, the name linked to the build source, **Unlinked** while no service builds from it), **Latest build** (its status icon and id, which opens the build's drawer), **Source** (the repository and branch, or the image), **Updated** (the latest build's time) | grouped by project: a row per group, the ungrouped build sources first as **Ungrouped**, then each project by name, each group open and collapsible |
| Env Groups | **Env Group Name**, **Environment**, **Env Vars**, **Secret Files** (a count column is left out when no group has any), **Updated** | sortable |

- **The row menu** is the Overview's with Move left out (`disableMove`): Metrics, Settings, Generate Blueprint (w3-routine/m681), then Suspend or Resume. See [service-list-bulk-actions.md § Resource table, row menu and Env Groups table (w3-routine/m721)](service-list-bulk-actions.md#resource-table-row-menu-and-env-groups-table-w3-routinem721) for the full `ServicesTable` (`eL`), row menu (`yxe`), and `EnvGroupsTable` (`JI`) bundle capture (including bex's Postgres/Key Value base-route Settings mapping and Sandbox Group rows).
- **The action bar** floats at the bottom of the screen while rows are selected: "N services selected:", then Generate Blueprint, Resume and Suspend, and no Move (the page's provider is `disableMove`). The selection clears when the route changes and when the workspace does.

### How bex reads the page (t001)

- **The rows come from the workspace's own lists**, filtered to the Blueprint's `resources` ids: services, Postgres and Key Value as the Overview reads them, build sources as `/build-sources` does, environment groups as `/env-groups` does. Each row is the Overview's own, with its live status, its menu and its lifecycle actions, and the page makes no read per row. GraphQL `Blueprint.resources` stays `{id, name, type}`, where Render's query resolves full objects.
- **The file's problems and inaccessible-repo state come from the newest sync.** bex-api resolves a Blueprint's resources from its last applied file, not the file at the branch, so the page reads the newest sync: when it failed because the repository is gone or unreadable (`failureReason` is `repo_not_found_or_no_access` or `access_denied`, [w3-routine/143](../../.pm/w3-routine/done/143.md)), Render's inaccessible-repo notice with the repository link and bex's GitHub connect action replaces the tables; when it failed with errors located in the file (at a line or a field), they replace the tables under Render's sentence, as Render's page does while its file does not validate. A sync that failed otherwise (a deploy, a busy Blueprint, a transient fetch error) leaves the tables.
- **bex's three empty messages give way to Render's one.** "No resources yet — sync the Blueprint", "approve the planned sync" and "the last sync failed", and their Go to Syncs link, are gone: Render has none of them, and Syncs, where the waiting plan and the failed sync are, is one click away in the sidebar.

## Create Blueprint (w3-routine/m681)

Read 2026-11-27 for w3-routine/m681 from the same bundle, without sign-in: `index-D5V4ZgbE.js` (sha256 `8d15889ace2d…`, unchanged since 2026-11-25) holds the selection bar and the row menu, `Project-C36VVmJD.js` (`772315df3935…`) a project environment's New menu, `ExportBlueprint-iFmH1Srl.js` (`5e3b63e6fce9…`) the page, `IACSourcesForUser-CCjS67Hn.js` (`dbb9b0508d48…`) the Blueprints list and `CodeSnippet-OVIRl2YL.js` the snippets. Find them by the navigation `source` values `action bar`, `table row menu` and `project environment menu`, and by `Create a new Blueprint from your services` and `Connect a new Blueprint`. No signed-in Render session was available, so this too is bundle-only.

### Where Render offers Generate Blueprint

Each entry point navigates to `/blueprint/generate` with the resources in the navigation's state (`resources`, `ownerTier`, `source`), and each is disabled without `createBlueprint` (`hasPermission === false`), its icon swapped for the protected one:

| Entry point | Shown | Resources | `source` |
| --- | --- | --- | --- |
| The floating action bar of a resource table (the Overview, a project environment, a Blueprint's Resources page), after Move | while a resource is selected (`selectedResources`, which leaves sandbox groups out) | the selected services, Postgres, Key Value and workflows | `action bar` |
| A row's menu: Metrics, Settings, Move, **Generate Blueprint**, then Suspend or Resume | on every service, Postgres, Key Value and workflow row | that resource | `table row menu` |
| A project environment's New menu ("Add services to environment"): Create new, Env Group, Move existing services, **Generate Blueprint** | while the environment has a service, Postgres, Key Value or workflow | all of them, with `projectName` and `environmentName` | `project environment menu` |

The topbar names the page **Create Blueprint**. Render's Blueprints list (`IACSourcesForUser-*.js`) has no Generate Blueprint: its only action is New Blueprint Instance.

### The page

- **Title**, also the document title: "Create a new Blueprint from your services", or "Create a new Blueprint from &lt;project&gt; / &lt;environment&gt;" when `source` is the environment menu and both names came with it.
- **No resources** (a direct load, a pasted link): the page navigates to `/`.
- **The export** is `blueprintExport(serviceIds, databaseIds, redisIds, workflowIds)`, network-only. A resource of any other kind is not exported.
- **Three numbered steps** in a vertical stepper (the wide column, 4 of 6 grid columns from `lg`):
  1. **Download generated render.yaml.** While the export loads, a 140 px box reading "Generating render.yaml...". Then "Includes N service:" or "services:" (every exported resource counts, the services first, then Postgres, Key Value and workflows), the names in bold as "A", "A and B" or "A, B, and C"; the YAML in a code snippet with its own Copy; then **Download render.yaml** (a `render.yaml` file, `application/yaml`) and **Copy**, which reads **Copied!** with a check for 2 seconds. Both are disabled, and faded, while the export loads.
  2. **Add render.yaml to Git.** "Commit render.yaml to the root directory of your repository and push to your Git provider." and the snippet `git add render.yaml` / `git commit -m "Add render.yaml"` / `git push`, with its Copy.
  3. **Connect your new Blueprint.** "Create a new Blueprint instance and connect your repository. See the docs." (Render's infrastructure-as-code docs) and **Connect a new Blueprint**, the create page in a new tab, disabled while the export loads.
- **Helpful Resources**, a card beside the steps (below them on a narrow page): Learn about Blueprints, Learn about Preview Environments, each a docs link in a new tab.
- A failed export shows nothing of its own: the sentence without the YAML.

### How bex builds it (t001)

- **The export is `generateBlueprint`** (GraphQL; REST `POST /v1/blueprints/generate`, MCP `generate_blueprint`, a labeled bex extension, unchanged). It takes services, Postgres, Key Value and environment groups; bex has no workflows.
- **A selection's environment groups go too.** Render's tables select no environment group; bex's environment section selects them for Move, so the selection bar exports a selected group as `envVarGroups` (a selected service's link to it becomes `fromGroup`), named in the sentence after the datastores. The environment menu exports what Render's does: the services and datastores, not the groups.
- **The environment's Generate Blueprint is in its New menu,** as Render's is (w1/m684).
- **Helpful Resources has one link.** Learn about Blueprints opens bex's Blueprint docs (`bex.co/docs/platform/blueprints`), as See the docs does. Learn about Preview Environments is left out: PR previews are a non-goal (`DO_NOT_DO.md`), and bex has no page to send it to.
- **A refused export reads its reason** in an error callout where the YAML would be, with Download and Copy disabled, where Render's page shows nothing.

## Variables a Blueprint declares, and generated Blueprints (w4/m741)

Read 2026-12-02 for w4/m741 t001, without sign-in, from Render's docs, its pinned public API, its MCP server and its dashboard bundle.

### What Render says and does

- **A Blueprint-managed resource can be changed elsewhere until the next sync.** `https://render.com/docs/infrastructure-as-code.md`, § Modifying a resource outside of its Blueprint: "You _can_ still make changes to a Blueprint-managed resource via other mechanisms (the Render Dashboard, the Render CLI, and so on). _However_, if any such changes conflict with Blueprint-defined configuration, the next Blueprint sync _overwrites_ them."
- **A generated Blueprint holds no variable value.** Same page, § Generating a Blueprint from existing services: "The generated `render.yaml` file does _not_ include environment variable values. This is a security precaution. Instead, the generated file sets `sync: false` for all environment variables". A file used to create new services then asks for those values.
- **The API has no refusal for a declared variable.** Render's pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) answers `PUT /services/{serviceId}/env-vars` and `PUT /services/{serviceId}/env-vars/{envVarKey}` with 200, 400, 401, 403, 404, 406, 410, 429, 500 or 503, and `DELETE /services/{serviceId}/env-vars/{envVarKey}` with 204, 401, 403, 404, 406, 410, 429, 500 or 503. There is no 409.
- **Render's MCP `update_environment_variables` writes the whole set.** `render-oss/render-mcp-server@a18ef3e`, `pkg/service/tools.go:945-990`: with `replace` it sends the caller's list, and without it merges the caller's list into `ListEnvVars` (`mergeEnvVars`). Either way it calls `UpdateEnvVars`, the whole-set PUT, then `TriggerDeploy`. A variable the file declares is written like any other, and a `replace` drops it.
- **Render's editor locks nothing for a Blueprint.** `https://dashboard.render.com/` loads `assets/index-cUtRrPdm.js` (sha256 `ce0b1c4ed64b…`). Its environment editor, `VariablesActionButtons-YFeL-feZ.js` (`f26135460cf8…`), makes a row read-only only outside edit mode or while the row is marked deleted (``v=l!==`editing`||p``), and neither it nor `evcommon-BwBiWP9Y.js` (`b3e0bc24b370…`) mentions a Blueprint. Find them by `VariablesActionButtons` and `evcommon` in the index.

### When the next sync runs

- **Render:** "Each push to the linked branch that modifies your Blueprint file triggers a deploy of any added or modified resources", while auto sync is on ("By default, Render automatically updates affected resources every time you push Blueprint changes to your linked branch"). With auto sync off, "You can then manually trigger a sync by clicking _Manual sync_ on your Blueprint's page".
- **bex:** the same two triggers. The signed Git webhook queues an auto-sync intent for each connected Blueprint with auto sync on whose branch got the push and whose manifest path is among the changed files (`blueprintAutoSyncTargets` and `blueprintManifestPathChanged`, `lego/backend/internal/apps/webhook.go`; it fails open when the push lists no changed paths). The dashboard's **Manual sync**, REST `POST /v1/blueprints/{id}/syncs` and approve, GraphQL `planBlueprintSync` and `approveBlueprintSync`, and MCP `plan_blueprint` and `approve_blueprint` sync by hand.

### What bex does since w4/m741

- **A write to a declared variable succeeds on every surface:** REST `PUT` and `DELETE` on `/v1/services/{id}/env-vars[/{key}]`, GraphQL, MCP (`update_environment_variables` merges, and its `replace: true` drops declared variables too), the Render CLI, and the dashboard. bex-api has no `ENV_VAR_MANIFEST_MANAGED` refusal any longer. The write moves the variable into the service's own environment store, off the App's `spec.env`, so the container gets the new value with the deploy the write starts. The variable is still listed with `managedBy: blueprint` while the Blueprint declares it.
- **The next sync puts the file's value back.** The plan lists the service as an update of `envVars`, and the sync writes the file's value to `spec.env` again, which the container reads before the store's copy. A variable the file no longer declares keeps the value it was given elsewhere.
- **Generate Blueprint writes every service variable as `key` with `sync: false`,** with no value, `fromDatabase` and `fromService` references included. A service listening on a port other than 10000 with no `PORT` variable gets `PORT` with `sync: false` too, where the file used to carry the port as a value (w4/411): a create from the file asks for it, and its answer sets the port. Environment groups are exported as before: Render's docs do not say how a generated file writes a group's variables.

## Page map (bex, w3-routine/m677)

Every card and control of bex's former single page (`routes/blueprints.$blueprintId.tsx`), moved unchanged to the page Render puts its counterpart on. What has no Render counterpart goes with the page it belongs to.

| bex card or control | Page, place | Render counterpart |
| --- | --- | --- |
| Name, `BlueprintResourceSuffix`, `BlueprintStatusBadge` | the layout's header | the resource header (Render's has no suffix or status badge: bex extras) |
| **Sync** and its dialog (preview, reviewed commit, `BlueprintConfirmationDialog`) | the header, as **Manual sync** | Manual sync |
| Managed Resources (Name, Type) | Resources: Render's three tables since w3-routine/m680 | the resource tables |
| `PlannedSyncPanel` (a waiting plan, Approve, Plan again) | Syncs, 1st | a waiting sync's page (w3-routine/m678) |
| Sync History (Commit, State, Started, Completed, Details) | Syncs, 2nd | the sync cards (w3-routine/m678) |
| The metadata card: Name, Manifest path, Branch, Auto-sync | Settings, 1st: Render's Settings card since w3-routine/m679 | the Settings card's Blueprint Name, Auto Sync, Branch, Blueprint Path |
| The metadata card's Repository, Created, Updated | Settings, 2nd: the Details card since w3-routine/m679 | none: bex extras |
| render.yaml manifest | Settings, 2nd | none: a bex extra |
| Validate (`ValidatePanel`) | Settings, 3rd | none: a bex extra |
| **Disconnect** and its dialog | Settings, last | Disconnect Blueprint, with Render's words and modal since w3-routine/m679 |

## What bex does (w3-routine/m677, w3-routine/m678, w3-routine/m679, w3-routine/m680, w3-routine/m681, w3-routine/m719, w3-routine/m721)

- A Blueprint's pages swap the workspace nav for this sidebar: the **Blueprints** back link, the name, then Resources, Syncs and Settings, with the open page highlighted (Resources on the bare URL, Syncs on `/sync` and `/sync/<id>`).
- Each page is its own URL under `/blueprints/<id>`: the bare URL and `/resources`, then `/syncs`, a sync's `/sync/<syncId>`, and `/settings`. Any other sub-path lands on Resources, and a path past a sync's page on Syncs.
- Render's `/blueprint/<id>` and its sub-paths redirect there with the query and hash kept. `/blueprint/new` stays the create page, and `/blueprint/generate` is the Create Blueprint page (w3-routine/m681).
- The header names the Blueprint with its suffix and status and carries **Manual sync**, which plans a sync and opens its page, or `/sync` with the plan handed over when it changed nothing; a refused plan shows the dismissible **Sync Error** banner (w3-routine/m678). Manual sync sits under the name on a phone and beside it from 640 px, where a long name truncates, so the header's height never depends on the name and its loading frame matches it before the Blueprint is read (w3-routine/m680).
- Syncs lists the sync cards, newest first, loading older pages automatically as the reader scrolls within 250 px of the bottom (`IntersectionObserver`, matching Render's `mP` threshold, with an accessible **Load more** fallback/retry button); bex's GraphQL lists a plan waiting for approval among them, as Render's dashboard does, where REST and MCP leave it out as Render's API does (w3-routine/m678, w3-routine/m719).
- A sync's page draws `Sync: <short sha>`, its card, its actions with their states, **Resources already up to date**, Render's critical line, the errors and **Approve** as Render's does, with no secret inputs on updates, even when adding a service. For a Blueprint whose whole file has not been applied yet (one created through the API that awaits its first approval, or one whose first sync failed halfway, w8-routine/603), bex also shows the per-resource `sync: false` inputs that its approval API asks for. One left blank leaves its variable unset, and the page says so, as Create Blueprint does (w8-routine/606). A build source's field says so in its label, as a service can have the same name (w8-routine/607). Every action names its service type (`web service`, `private service`, `background worker`, `cron job`, `static site`) or resource kind (`database`, `Key Value`, `build source`, `environment group`, `environment`), shows paid plans in parentheses on creates (`(Starter)`, `(Basic-256mb)`), links every existing resource to its detail page (bold text when not yet created), reads Render's "Associate <type> <name> with this Blueprint" for an existing resource no Blueprint managed (w36/m950), and splits multi-field updates into Render's per-field sentences using strictly allowlisted non-secret values (never env-var values or secret files; older syncs recorded before `w3-routine/m719` still render cleanly). A failed sync's errors fetch the Blueprint file at `sync.commitId` (via `blueprintPreview(commitId)` gated on `can_view_sensitive`), highlight each erroring 1-based line inline (windowing ±5 context lines above 200 lines), keep unlocated errors in the list above, and degrade cleanly to the error list when the file cannot be read or the viewer lacks `can_view_sensitive` (w3-routine/m719). It reads the sync until it settles. A sync recorded before syncs kept their actions (migration 0353) says so; an id that is not one of this Blueprint's syncs (a plan deleted after 24 hours) says it does not exist and links Syncs (w3-routine/m678), and so does a plan a newer plan replaced, or one 24 hours old the sweep has not deleted yet, which approve would no longer apply: the page stops reading it and offers no Approve (w34-routine/245, w36/m953).
- bex-api's Blueprint links use Render's shape: a planned and an approved sync's `dashboardUrl` is the sync's page, `<dashboard>/blueprint/<exs-id>/sync/<exe-id>` (w3-routine/m678), and the sync-failure email links `<dashboard>/blueprint/<exs-id>`.
- The breadcrumb is **Blueprints** → the name, which opens a menu of the workspace's Blueprints (read cache-first through `useBlueprints`), with the open one checked and each entry opening its Resources page ([w3-routine/135](../../.pm/w3-routine/done/135.md)).
- Resources draws Render's tables (w3-routine/m680, w3-routine/m721), each only when it has rows: the Blueprint's services, Postgres and Key Value in the unified resource table (leading type icon with tooltip, **Service Name** with linked **Blueprint** badge, **Status**, **Runtime** pill, **Region**, **Updated**, sortable columns with remembered preference, and Render's **Metrics**, **Settings**, **Generate Blueprint**, **Suspend** / **Resume** row menu with no Move, plus Resume and Suspend on the selection toolbar); its build sources under **Build Source Name** (**Unlinked** on one no service builds from), **Latest build** (the latest build's status icon and id linking `/build-sources/<id>/builds/<buildId>`, read in one batch via GraphQL `BuildSource.latestBuild`), Source and Updated (that build's creation time), under collapsible project rows ([w3-routine/142](../../.pm/w3-routine/done/142.md)); its environment groups in the sortable Env Groups table (omitting **Env Vars** or **Secret Files** when every listed group has zero). A Blueprint managing nothing reads **No resources managed by this Blueprint**; one whose newest sync failed because its repository is gone or unreadable (`failureReason` `repo_not_found_or_no_access` or `access_denied` on GraphQL `BlueprintSync`, migration 0359) draws Render's inaccessible-repo notice ("bex cannot access the following repo:", the repository URL link, explanation and bex's GitHub connect action) in place of the tables ([w3-routine/143](../../.pm/w3-routine/done/143.md)); one whose newest sync failed on its file draws the Blueprint file at that sync's commit with the erroring lines marked inline (and unlocated errors listed above, degrading to the list when unreadable or without `can_view_sensitive`) under "There was a problem syncing with your Blueprint file:" ("were a few problems" for several) instead of the tables (w3-routine/m680, w3-routine/m719). The pending frame draws the tables the Blueprint already read has, each with its rows.
- Settings is Render's card (w3-routine/m679): **Blueprint Name**, **Auto Sync** (Yes / No, No while paused), **Branch** (the repository's branches, typed or picked) and **Blueprint Path**, each with Render's help, saving only its own field through GraphQL `updateBlueprint`. **Blueprint Name** checks uniqueness as it is typed via GraphQL `blueprintNameExists(name, ownerId, blueprintId)` with no cache, reading **Name already in use** with Save held while taken, and again if Save is refused ([w3-routine/140](../../.pm/w3-routine/done/140.md)). **Required**, **Name already in use**, Render's branch and file sentences, the server's reason, or **Failed to update Blueprint. Please try again.** read under the row, which stays open and saves nothing. A role without `can_create` sees the rows read-only with the reason. Below it come bex's extras: the Details card (Repository, Created, Last synced), the render.yaml manifest and Validate. **Disconnect Blueprint** is last, a critical button opening Render's modal, its three sentences with the name in bold; a refusal stays in the modal, and a disconnect opens `/blueprints`.
- bex-api refuses what Render's `update-blueprint` refuses, on REST, GraphQL and MCP alike (w8-routine/418, w3-routine/m679): a path whose file is not on the unchanged branch (404), and a new branch without the file at the path (400). Neither is saved, and a change plans nothing.
- **Generate Blueprint** is where Render's is (w3-routine/m681, [w3-routine/145](../../.pm/w3-routine/done/145.md)): on the selection bar of every resource table (the Overview, a project environment, a Blueprint's Resources page), in each service, Postgres and Key Value row's menu, and in a project environment's ••• menu. Each is disabled with the reason for a role without `can_create`, and opens `/blueprint/generate` with its resources in the navigation's state: Render's title (the environment's form from its menu, in the document title too, which a reload keeps), the three steps with Render's words, `generateBlueprint`'s YAML in a wrapped, 1-based line-numbered code snippet with an expand button that opens it full height (up to 60vh) in a dialog plus Download render.yaml and Copy (Copied! for 2 seconds), the unnumbered commit snippet with no expand button, a corner Copy button (`aria-label` Copy) on each snippet showing a Copied! or Failed to copy tooltip for 2 seconds instead of toasting, and Connect a new Blueprint opening the create page in a new tab. A direct load goes to `/`. The pending frame is the page with its first step generating. The Blueprints list's own Generate Blueprint button and dialog are gone, as Render's list has none.

### Still apart

- **Each page's title names the page first** (`Syncs ・ <name> ・ Blueprint ・ bex Dashboard`; a sync's page `Sync ・ <name> ・ Blueprint`), as bex's Postgres and Key Value pages do, where Render's is `<name> ・ Blueprint` on every page.
- **Every page opens with a heading.** Render's Resources has none; bex's Resources opens with "Resources", as each bex resource page names its page, so a phone with the sidebar in its drawer still says which page is open.
- **A plan's warnings show on Create Blueprint and on a sync's page** ([w8-routine/601](../../.pm/w8-routine/done/601.md), 2026-12-31), under **Blueprint file has warnings**, each with its line, column and field, in the list the file's errors use. Render's dashboard shows none (§ A sync's page). On Create Blueprint they are above the plan. On a sync's page they are where its errors are, while the plan waits and after it was approved. A plan with no changes shows them under **Resources already up to date**. A sync nobody planned first keeps none, and a reader who may not read the file (no `can_view_sensitive`) sees none, since a warning can name a variable.
- **Failed actions show the reason as text.** Render turns “deploy failed” into a Failed deploy link. The [per-action record](../../.pm/w3-routine/done/136.md) stores state and a message. It has no deploy ID. Failed syncs recorded before migration 0357 lack per-action state.
- **Sync plan action vocabulary differences:** bex adds **Stop managing** (`detach`) for a resource the file stopped naming (Render's plan has no row for it), and groups service `envVars` edits into one value-free `Update environment variables for <resource>` row rather than one row per env-var key. An update that also associates its resource is one bex action carrying `associate: true`, which the page splits into Render's two rows.
- **The sync-failure email links the Blueprint**, not the failed sync: Render's email was not seen.
- **A Settings save stays on Settings.** Render's Auto Sync, Branch and Path mutations open the sync one returns; bex's `updateBlueprint` returns none, as Render's REST plans none on a branch change. Whether Render's dashboard plans on these saves was not seen ([w3-routine/141](../../.pm/w3-routine/blocked/141.md)).
- **Settings has no Sync Hook row or Git Credentials row.** The Sync Hook shows only for a Blueprint with a sync key, which Render's docs do not mention and bex has none of; Git Credentials is #GIT-WORKSPACE-OWNED.
- **The Branch row is a combobox over the repository's branches** (bex's shared Branch row) and the Path row a text field, where Render's Path row browses the repository's files. A branch the repository lacks reads Render's sentence from bex-api's refusal at Save, not from a lookup as it is typed.
- **Below the Settings card come bex's extras** (Details, the manifest, Validate) before Disconnect Blueprint, which Render's page has right under the card.
- **The selection toolbar sits above the table,** as on the Overview and project environments, where Render's floats at the bottom of the screen ([service-list-bulk-actions.md § What bex has since w3-routine/m721](service-list-bulk-actions.md#what-bex-has-since-w3-routinem721)).
- **Helpful Resources has no Preview Environments link,** and a refused export reads its reason where Render's page shows nothing (§ How bex builds it).
