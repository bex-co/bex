# Capture — Render's new-service wizard (w5/m15 t005)

**Captured:** 2026-07-11 · **Method:** docs-fallback (no live Render login available; grounded in Render's public docs — `render.com/docs/web-services` and `render.com/docs/deploy-from-git` — plus field inspection of Render's dashboard at `dashboard.render.com/web/new`). The design source for the bex `/services/new` wizard.

## Render's `/web/new` flow

Render's new-service wizard is a stepped page, not a multi-tab SPA. The user lands at a source-picker and advances through settings before a final deploy button.

### Step 1 — Source picker

Three options presented as large cards or tabs:

| Source option       | What Render shows                         |
| ------------------- | ----------------------------------------- |
| **GitHub / GitLab** | OAuth-connected repo list with search box |
| **Public Git URL**  | A plain URL input (`https://...`)         |
| **Existing image**  | Docker image reference input              |

If GitHub is not connected, Render shows a "Connect GitHub" button inline; once connected the repo list populates immediately (no page refresh).

### Step 2 — Repo picker (GitHub source only)

- Search box filters by repo name
- Each row: repo name, visibility badge (Private), default branch
- Clicking a row selects it and continues to settings (same page, scrolled or stepped)

### Step 3 — Settings

| Field | Default / behavior |
| --- | --- |
| **Name** | Auto-filled from repo name slug; user can override; must be unique within the workspace — see [`duplicate-service-names.md`](duplicate-service-names.md) for the reject + suggest behavior on collision |
| **Region** | Dropdown of Render's hosting regions (Oregon, Frankfurt, etc.) |
| **Branch** | Auto-filled from repo's default branch |
| **Root directory** | Empty (repo root) |
| **Runtime** | The repository's ([§ below](#what-the-forms-take-from-the-repository-read-2026-12-31-w3-routinem835)) |
| **Build command** | The repository's, or its runtime's sample |
| **Start command** | The repository's, or its runtime's sample |
| **Instance type** | Radio-group card grid: Free → Starter → Standard → Pro → … |
| **Auto-deploy** | Toggle: on by default |
| **Env vars** | Key/value table inline (add row button) |

Render also shows **Health Check Path**, **Scaling**, and **Advanced** sections collapsed below.

The Advanced section's fields are read from Render's dashboard bundle in [§ The Advanced section](#the-advanced-section-read-2026-11-25-w4m651-t001) below.

### Step 4 — Deploy

Single "Create Web Service" button at the bottom. On success, Render redirects to the service's overview page showing `Deploying` → `Live` phase transition.

## bex `/services/new` parity decisions

| Render feature | bex implementation (w5/m15) |
| --- | --- |
| Source picker tabs | ✅ Three-tab layout: GitHub / Public Git URL / Existing Image |
| GitHub repo list | ✅ `repos` query + search filter + Private badge + branch |
| Connect-GitHub prompt | ✅ Inline empty-state with `installUrl` link when not connected |
| Name auto-fill | ✅ Derived from repo slug / URL slug / image slug |
| Branch field | ✅ Auto-filled from `defaultBranch`; hidden for image source |
| Root directory field | ✅ Empty default; hidden for image source |
| Instance type grid | ✅ Card radio-group from `instanceTypes` query |
| Auto-deploy toggle | ✅ On by default; hidden for image source |
| Env vars inline | ✅ Key-value editor in the Settings step (w5/m19); Render places this in an "Advanced" section; bex renders it inline at the bottom of Settings, after Auto Deploy |
| Region picker | ✖ Not in v1 — bex operator picks the cluster's region automatically |
| Runtime / Build / Start | ✅ Render-native runtime selector plus editable Build Command and Start Command; Docker uses its repository Dockerfile |
| Deploy button | ✅ `createService` mutation → redirect to `/services/$serviceId` |

## What the forms take from the repository (read 2026-12-31, w3-routine/m835)

Read in Render's public bundle, in the chunks the next section names, not seen signed in. One handler serves the list of connected repositories and the field for a public repository's URL, so both start the form the same way. bex's two forms share one hook for it (`dashboard/src/features/services/hooks/use-build-runtime-fields.ts`).

|  | Render | bex |
| --- | --- | --- |
| Starts on | the suggestion's language (`repoSuggestion.primarySuggestion`), else the repository's `languages` in [an order of the form's own](runtime-inference.md#two-languages-in-one-repository-read-2026-12-31-w3-routine359), else the first in the list | the runtime its manifests name ([runtime-inference.md](runtime-inference.md)), else Node |
| Commands | the suggestion's, else the language's sample | the runtime's own |
| New Build Source's Build Command | filled in and required | the same on the form, since [w3-routine/m836](../../.pm/w3-routine/done/m836/README.md); an empty one saved by the API, a Blueprint or Settings runs none |
| Read again | New Service: on leaving Root Directory, for its folder and the branch. New Build Source: never | both forms: when the branch or Root Directory has settled |
| Left alone | a later suggestion changes nothing once the customer set the language, a command or the publish path | the same, with Dockerfile Path |
| Another language by hand | brings its sample commands, except for a command the customer typed | the same, but no Start Command crosses between a native runtime and Docker, whose field is the Docker Command |
| Repositories | GitHub, GitLab and Bitbucket, connected or public | GitHub, connected or public; GitLab and Bitbucket, public (w3-routine/358) |

A URL is typed into bex's page rather than confirmed with **Connect**, so bex asks once it has settled, and about a pasted link to a branch or folder only when it has read which part names the branch. The question is GraphQL only: in Render's REST API and MCP server the caller names the runtime.

## Another source starts the form afresh (read 2026-12-30, w3-routine/332)

Render's public bundle gives both create forms a React key made of the source, so choosing another one mounts a new form and drops everything set on the last, Name, Compute, environment variables and Advanced included. Each field then starts on the new source's suggestion or on its default. Only the Project and Environment the page's address names stay.

| Form | Key | Chunk |
| --- | --- | --- |
| New service | service type, then the Build Source, repository or image, then the pasted link's branch and folder | `NewServiceSourceCode-yGIp3FAK.js`; the fields' defaults are in `FieldWithLabel-BTXvdiZg.js` |
| New Build Source | the repository and the pasted link's branch and folder, or the image | `NewArtifactSource-jAKLV6KW.js` |

New Blueprint has no key: its page's address names the repository, so another one is another page. It proposes no name: Name opens empty, with the focus in it and no placeholder (`NewFromIAC-wve6g96I.js`; the field is in `index-Df17s-O2.js`, read 2027-01-02, not seen signed in). A Deploy to Render link opens the same page, since `render.com/deploy?repo=…` answers `308` to `/blueprint/new?repo=…`, and a link cannot name the Blueprint.

bex's New Blueprint does the same ([w3-routine/394](../../.pm/w3-routine/done/394.md)). The repository is chosen on the page itself, so Name takes the focus as it is:

- **A Deploy to bex link:** as the page opens.
- **A repository picked from the list:** at the pick. Another one starts Name afresh, empty and not marked.
- **A Public Git URL:** on Enter, for Render's **Continue**. While it is typed or pasted the focus stays in it.

A name typed before there is a source goes with the first one.

bex's forms follow the repository the same way (`dashboard/src/features/services/hooks/use-repo-field.ts`), and the Build Source and the image since w3-routine/334. A URL or an image is typed into the page rather than confirmed with Render's **Connect**, so some changes that mount a new form on Render keep what was set on bex:

- another spelling of the same URL or image, one half typed, and a change of tab;
- the Runtime, the commands and the other fields set for a Public Git URL, while another one is typed, until a repository is picked from the list;
- another tag or digest of the same image, though Render's key holds the whole image URL;
- an image that could not be deployed, for the one that corrects it, on the service forms. Render opens its form only on an image that can be deployed. New Build Source does not check its image, so there any other name is another image.

A proposed Name that the customer empties stays empty while the source does, whatever the form learns meanwhile (`dashboard/src/features/services/hooks/use-name-field.ts`, [w3-routine/389](../../.pm/w3-routine/done/389.md)).

The credential chosen beside an image stays with the field. A service's type is not part of bex's key: the draft survives a switch of type (w6/045).

## An empty field (read 2027-01-01, w3-routine/382)

Read in Render's public bundle (`FieldWithLabel-BTXvdiZg.js`, `useNewServiceSaverInputs-B08U38U2.js`), not seen signed in.

- **Render's Deploy can be pressed at any time** but while it sends. With a required field empty the press creates nothing: the field reads `Required`, the page scrolls to the first such field, and the line under the form reads "There are errors above. Please fix them to continue.". That line names no field and is the same for every kind of service and source.
- **The commands it requires** are a native build's Build Command, and the Start Command of a web service, private service or background worker or a cron job's Command. A service on a native Build Source has the Start Command or Command, and no Build Command.

### Every create form (read 2027-01-01, [w3-routine/m836](../../.pm/w3-routine/done/m836/README.md))

Read in the chunks named below, not seen signed in. On each form the button is off only while it sends, and the focus on the first error is the form library's default (`shouldFocusError`), which none of them turns off.

| Form | An empty field reads | The line | Where it stands |
| --- | --- | --- | --- |
| New service (`useNewServiceSaverInputs-B08U38U2.js`) | `Required`; a disk: "Mount path is required" | "There are errors above. Please fix them to continue." | in the bar, above the buttons (`useAutoGenerateProject-BtFz_fSg.js`) |
| New Postgres (`NewDatabase-Do2278FJ.js`), New Key Value (`NewRedis-CRtDGXdD.js`) | `name is a required field`, the validator's own default | the same | the same |
| New Build Source (`NewArtifactSource-jAKLV6KW.js`) | "Name is required"; "Build command is required" for every language but Docker; "Language is required" and "Branch is required", two fields that open filled in | the same | under the button |
| New Blueprint (`NewFromIAC-wve6g96I.js`) | `Required` | "There are some errors above. Please fix them and try again." | under the button |
| New Environment Group (`NewEnvGroup-Kj1AAfTw.js`) | `Required` | none |  |
| New Sandbox Group (`index-Df17s-O2.js`) | `Required` | "There's an error above. Please fix it to continue." | under the buttons |

- **Before the first press** a service's and a Blueprint's Name is marked when the field is left empty, and a Postgres's and a Sandbox Group's as soon as it is emptied. After it the marks follow the typing; on New Postgres they wait for the next press.
- **New Sandbox Group opens with its Name filled in** (`NewSandboxGroup-DnnbK76M.js`, with the form in the chunk above; [w3-routine/387](../../.pm/w3-routine/done/387.md)): `My Sandboxes`, or the first of `My Sandboxes 2`, `My Sandboxes 3` and so on that no group of the workspace has, by whole names in their case. The page shows a spinner until it has the groups. bex's opens with the same name.
- **Its Name reads `Name already in use` as a taken one is typed** (the same chunks, read again 2027-01-01; [w3-routine/388](../../.pm/w3-routine/done/388.md)): trimmed, whole and in its case, with the same line, and a press on it sends nothing. bex's does the same. Renaming a group in its Settings checks no other name before **Save** (the row's schema has `required` alone), on Render and on bex.
- **A Blueprint's Name reads `Name already in use`** (`NewFromIAC-wve6g96I.js`, with the field in the chunk above, read 2027-01-02; [w3-routine/398](../../.pm/w3-routine/done/398.md)) once the field is left with a name that another Blueprint of the workspace has, and from then on as one is typed. The form asks `blueprintNameExists(name, ownerId)` with the trimmed name and no cache. A press asks too: it waits with its button off, and sends nothing if the name is taken. A check that fails lets the name pass. bex's does the same, and says it in the same words when bex-api refuses a name taken in between. Render shows a line under the button then.
- **Before there is a source** Render has no button to press: New service shows its form only after **Connect**, New Build Source makes its form inert, and New Blueprint shows **Deploy Blueprint** once the file is planned.

**bex's seven forms do the same** (`dashboard/src/common/hooks/use-create-press.ts`, and `CreateForm` and `CreateActionBar` in `dashboard/src/common/components/create-form.tsx`), seen in Chromium on a built dashboard on 2027-01-01, by mouse and by keyboard, at 390 and 1280 px and in the eight languages. Enter in a field is the same press ([w3-routine/351](../../.pm/w3-routine/done/351.md)).

- **The fields to fix** are the ones the page marks with `aria-invalid`, and the first of them in page order gets the focus. A folded Advanced card opens for a field inside it.
- **What still holds the button,** with its reason beside it and never the line: no source chosen, an image being checked or refused, a Blueprint file being reviewed or refused or with no branch, plans still loading or not to be had, and a role that may not create a Build Source.
- **New Build Source's Branch** may stay empty: it then means the repository's default branch, as the field says. Render's opens on that branch.
- **What differs** is in [ADR018](../ADR018/services-lifecycle.md), for the user's sign-off.

## A repository that cannot be read (read 2027-01-02, w3-routine/401)

Read in Render's public bundle (`NewServiceSourceCode-yGIp3FAK.js`, `NewArtifactSource-jAKLV6KW.js`), not seen signed in. **Connect** reads the repository. If that fails, the form goes back to its source step, the Repository URL field reads `Repository not found: <url>`, and typing takes that away.

bex has no **Connect**, so its two forms say it after the press, when bex-api refuses the repository (`dashboard/src/features/services/hooks/use-repo-refusal.ts`):

- **A Public Git URL:** the field is marked, has the reason under it and gets the focus. Typing takes the mark away.
- **A repository picked from the list:** the reason stands under its row, and the focus goes to **Edit**.
- **The reason** is New Blueprint's for a GitHub repository. Both it and the one for other hosts say that the repository is missing or cannot be accessed, never which of the two.
- **The button stays on,** unlike after a refused branch, and the next press asks again: the repository's owner may have been connected meanwhile.

Update Source says the same at the field in its dialog. Saying it before the press, as Render does, is filed as w3-routine/408.

## The Advanced section (read 2026-11-25, w4/m651 t001)

**Method.** Read without sign-in from Render's public dashboard bundle on 2026-11-25 (no Render session was available to the run): `https://dashboard.render.com/` loads `assets/index-D5V4ZgbE.js`, and following its imports fetches 459 chunks (the method of [project-observability.md § Operators per field](project-observability.md#operators-per-field-read-from-the-bundle-2026-11-19-w3-routinem523)). The service create form's Advanced card is one component in `index-*.js`; find it by its `Advanced Button Clicked` event next to the `Secret Files` heading (the other `Advanced` card in the same chunk is the Workflow create form's). `NewServiceSourceCode-*.js` holds the form's initial values and submit. The hashes change with every Render deploy. Nothing was submitted.

One component serves web services, private services, background workers, cron jobs and static sites. Its fields, in order, with the condition each one renders under:

| # | Field | Shown when | Render's copy and rules |
| --- | --- | --- | --- |
| 1 | **Secret Files** | always | run-time only for an image or Build Source service, build-time only for a static site |
| 2 | **Linked Environment Groups** | the workspace has a group usable in the chosen environment, or one is already linked | "Environment groups are collections of environment variables and secret files that you can share across multiple services." |
| 3 | **Disk** | not a static site, not a cron job, plan not Free | "Attach an SSD to persist your service's filesystem data across deploys." Mount path and size (default 10 GB); choosing Free removes any disk from the draft |
| 4 | **Health Check Path** | a web service (any source) | placeholder `/healthz`; "Provide an HTTP endpoint path that Render messages periodically to monitor your service."; refused unless it begins with `/` ("Path must be an absolute path (begin with /)"), empty allowed |
| 5 | **Registry Credential**, **Docker Build Context Directory**, **Dockerfile Path** | a Docker build from a repository, not a Build Source | the context is "relative to the repo root. Defaults to the root."; both paths refuse a `..` segment |
| 6 | **Docker Command** | a Docker build or an existing image | overrides the Dockerfile's `CMD` and `ENTRYPOINT` |
| 7 | **Pre-Deploy Command** | a web service, private service or background worker (any source) | `$` prompt with the Root Directory; "Render runs this command before the start command. Useful for database migrations and static asset uploads."; on the **Free** plan the input is replaced by a disabled one whose tooltip reads "Pre-Deploy Command is available for paid instances only." |
| 8 | **Auto-Deploy** | not an image, not a Build Source | a Yes/No toggle; the On Commit / After CI Checks Pass / Off selector behind the `expose-auto-deploy-trigger` flag ([dashboard-operations.md](dashboard-operations.md)) |
| 9 | **Build Filters** | not an image, not a Build Source (every repository-backed type, static sites included) | Included Paths and Ignored Paths; "Include or ignore specific paths in your repo when determining whether to trigger an auto-deploy." |

**The Disk field, read 2026-11-26 (w4/m652)** from the same bundle (`index-D5V4ZgbE.js`, the `disks` field array beside `Attach an SSD`). Heading **Disk**, then "Attach an SSD to persist your service's filesystem data across deploys. Learn More." and "Disks are charged at $0.25/GB per month.", then an **Add disk** button. Pressing it adds `{name: "disk", mountPath: "", sizeGB: 10}`: the form has no name field, and the Disk page's add form sends the same `disk`. With a disk drafted, the card shows the "Note the following:" list (zero-downtime deploys disabled, no scaling to multiple instances, one disk per service, only the mount path persisted, no access from other services), **Mount path** (placeholder `/var/data`, "Cannot be the root directory (`/`)."), **Size** (a stepper from 1 to 1000 GB; above 1000 its validation says "For sizes larger than 1 TB, please contact support", the Disk page's words too, [disks.md](disks.md) § Size limit) and **Remove disk**. The field renders only when the type is neither a static site nor a cron job and the plan is not Free, and an effect empties `disks` whenever that stops holding, so choosing Free or a cron job drops a drafted disk.

**Linked Environment Groups, read 2026-11-26 (w4/731)** from the same bundle (`index-D5V4ZgbE.js`, the component beside "Linked Environment Groups", and `NewServiceSourceCode-DA4CoeBk.js`, the submit). Heading **Linked Environment Groups**, then "Environment groups are collections of environment variables and secret files that you can share across multiple services.", then a list: one **Link Environment Group** combobox per linked group with an **Unlink** button beside it, and one more empty combobox ("Select an environment group…") while a usable group is left. A combobox offers the owner's groups (`envGroupsForOwner`, re-read when it opens) that no other row holds and that the chosen Environment can link: a group with no Environment always, an Environment's group only in that Environment. The workspace's groups come first, each list sorted by name, with a separator between them. The field renders only when such a group exists or one is already linked. The form keeps the ids under `envGroups` and the submit sends them as `envGroups: [ids]` in `createServer`'s input for every service type.

**bex's create form against it** (`dashboard/src/features/services/pages/new-service-page.tsx`):

| Render field | bex before w4/m651 | w4/m651 |
| --- | --- | --- |
| Secret Files | present | unchanged |
| Linked Environment Groups | absent; `createService` takes no environment groups on any surface | added by [w4/731](../../.pm/w4/done/731.md): one picker per linked group with Unlink, then an empty picker, after Secret Files; sent as GraphQL `createService(envGroups:)` and linked before the first deploy |
| Disk | absent | added by [w4/m652](../../.pm/w4/done/m652/README.md): Add Disk, the Disk tab's notes, mount path and size chips, and Remove disk, for a paid web, private or worker service; absent on Free, for cron jobs and static sites. The size stops at 1000 GB with Render's support sentence since [w4/732](../../.pm/w4/done/732.md) |
| Health Check Path | absent | added, web services only |
| Registry Credential, Docker Build Context Directory, Dockerfile Path | Dockerfile Path and Registry Credential only | Docker Build Context Directory added, the three in Render's order |
| Docker Command | present | unchanged |
| Pre-Deploy Command | absent | added for web services, private services and background workers, disabled on Free with Settings' reason |
| Auto-Deploy | present (toggle) | unchanged |
| Build Filters | static sites only | every repository-backed type |

**No Port field ([w1/m1128](../../.pm/w1/done/m1128/README.md), 2026-12-15).** Render's create form has no port field: Render's bundle has none on any service page (read 2026-12-14), and a service serves on `PORT` ("You can override this value by setting the environment variable", [render.com/docs/web-services](https://render.com/docs/web-services)). bex's form had kept its own Port row beside the start command since w4/m121; it is gone, the Existing Image tab no longer explains a port, and `createService` is sent no port for any type or source. A `PORT` typed into the form's environment is sent as a variable like any other.

## The image check (isDeployableImage)

**Method.** Read 2026-11-26 (w1/m673 t001) without sign-in from Render's public dashboard bundle (`index-*.js`; find the code by the operation name and the strings below, since the chunk hashes change with each Render deploy) and from [render.com/docs/deploying-an-image](https://render.com/docs/deploying-an-image). Nothing was submitted. The docs say "Render verifies that it can access the image using any credentials you provide.", "The Docker image must be built for the `linux/amd64` platform." and "The Docker image's compressed size cannot exceed 10 GB.".

**The operation.** `query isDeployableImage($externalImageReference: ExternalImageReferenceInput!) { isDeployableImage(externalImageReference: $externalImageReference) { deployable failureCode failureReason } }`. Apollo's `possibleTypes` map names the types `ExternalImageReferenceInput`, `IsDeployableImageResult` and `UndeployableImageFailureCode`. Both call sites send `{ registryCredentialId: <id> | null, imageUrl: <the parsed path> }` with the `network-only` policy. The enum's values are `does_not_exist`, `image_too_large`, `invalid_input_url`, `invalid_registry_credential` and `unsupported_platform`. No feature flag gates the operation, and Render has no REST path or MCP tool for it.

**Two call sites.**

- **The create flow's Existing Image tab** is an inline connect form: "Image URL", the helper "Deploy an image from a Docker registry", the placeholder `docker.io/library/nginx:latest`, "Credential (Optional)", and **Connect**.
- **Settings' Image section** shows the image and credential read-only with **Edit**, which opens the **Update Image** dialog. It has the heading "Image URL" with "The image URL for your external image.", then "Credential (Optional)" with "If your service pulls private Docker images from a registry, specify a credential that can access those images. Manage your credentials in Settings.". Its buttons are **Cancel** and **Save Changes**.

**When it runs.**

- A change debounces 800 ms. A paste runs at once when the rewrite below changes the pasted text; any other paste is a change and waits (`n&&k(n)` in the paste handler, read 2026-12-07). An emptied field resets to idle at once.
- Changing the credential runs the check again at once.
- The Update Image dialog checks the service's current image as soon as it opens.
- Each change and paste rewrites the field's value first (read 2026-12-04 and again 2026-12-07 from the `RegistryIcon-*.js` chunk). A leading `http://`, `https://` or `docker pull` is dropped and the rest trimmed; the patterns are case-sensitive. If what is left starts with `hub.docker.com/` or `registry.hub.docker.com/`, its path becomes the image: `_/nginx` → `library/nginx`, `r/bitnami/redis` → `bitnami/redis`, and a fourth segment becomes the tag (`layers/library/nginx/1.27/…` → `library/nginx:1.27`). A value with no such prefix is left alone (a bare `hub.docker.com/_/nginx` too), and so is one the rewrite would empty (`https://`). Typed a key at a time, the prefix goes as the first character after it lands.
- The client parses the path first (`docker.io/library/` is added to a bare name, `docker.io/` to `owner/name`). A path it cannot parse shows "Please supply the full name of the image." and sends no query. A path ending in `/` or `:` is one it cannot parse.
- A change typed while a check is in flight is dropped (the debounced handler returns while `loading`).

**States.** The field's end icon shows a spinner while the check runs (`loading`), then a check mark (`success`) or a caution icon (`error`). Nothing shows in `idle`.

**Messages.** The client maps `failureCode` to its own sentence. `failureReason` only marks the check as failed: once the path parses, the sentence always comes from the code, and a failure with no code (or a GraphQL error) reads "An error occurred.".

| Code | No credential chosen | A credential chosen |
| --- | --- | --- |
| `does_not_exist` | "No public image found. It looks like you may be using a private image - please add a credential or check the image URL for mistakes." | "The provided image URL and registry credential are invalid." |
| `invalid_input_url` | "The provided image URL is invalid." | same |
| `invalid_registry_credential` | "The provided registry credential is invalid." | same |
| `unsupported_platform` | "The provided image URL points to an image with an invalid platform. Images must be built with the platform linux/amd64." | same |
| `image_too_large` | "This Docker image's compressed size is larger than the allowed limit." | same |
| none | "An error occurred." | same |
| deployable | "This is a public image that can be accessed without credentials." | "We were able to authorize access to this image with the selected credential." |

In the Update Image dialog, "linux/amd64." links to `/docs/deploying-an-image#linux-amd64-platform` and "allowed limit." to `/docs/deploying-an-image#image-size`. The create form's inline copy has no links.

**What each call site shows.**

- **Create form.** It shows only failures, in the field's error line, and keeps the helper line otherwise. A deployable image gets the check mark and no sentence. **Connect** stays disabled until `deployable` is true.
- **Update Image dialog.** It shows the success sentence or the failure under the fields, in a success or error notice. This is the `message` it hands to `onUpdate`. A failing URL that looks like a GitHub or GitLab repository reads "Invalid image URL – did you mean to deploy a Git repository instead?" instead. "Failing" covers both a path it cannot parse and a check that failed, and the test is `/^(git@)?git(hub|lab).com(\/|:)/i` on the parsed path, so a value with no `/`, or one ending in `/` or `:`, never matches (it became a `docker.io/` path). A save the server refuses keeps its own error notice. **Save Changes** is disabled while the URL is empty or unchanged with its credential, while the check runs, and after a failure.

**The credential select.**

- It is marked in error when the check fails with a credential chosen.
- It is disabled while the image is a deployable public image and no credential is chosen. Both call sites pass `disabled: deployable && !credential`.
- It lists only the credentials whose registry type matches the one the path names.

**Create does not run it.** The bundle cannot say whether `createServer` refuses an image the check would fail: the create form gates on the check, and the Update Image dialog does too. bex keeps its create and source-update verbs as they were. They refuse what the reference rules refuse, and the deploy reports a pull failure, so an API caller gets the same service as before.

**How bex reads the registry** (`lego/backend/internal/registryread`). It reads the manifest the deploy would pull, with the credential the deploy would use, through the SSRF-guarded transport:

- An index resolves to its entry for the hosting platform (`BEX_IMAGE_PLATFORM`, unset = `linux/amd64`, the operator's setting).
- That image's config must declare the same OS and architecture.
- "Too large" is the sum of that manifest's compressed layer sizes over 10 × 10⁹ bytes, the rule w4/734 applies at deploy.
- A failing request on the registry's own `/v2/` API is told apart from a failing token request (any other path, or another host).

| Registry answer | No credential | A credential |
| --- | --- | --- |
| A reference create would refuse (`store.ValidateImage`: grammar, length, localhost or a private IP literal) | `invalid_input_url` | `invalid_input_url` |
| The registry host resolves to a private or link-local address (the dial guard) | `invalid_input_url` | `invalid_input_url` |
| The registry host does not resolve | `does_not_exist` | `does_not_exist` |
| 404 on the manifest (`MANIFEST_UNKNOWN`, `NAME_UNKNOWN`) | `does_not_exist` | `does_not_exist` |
| 401 or 403 on the manifest or the `/v2/` ping | `does_not_exist` | `does_not_exist` (the credential signed in, but cannot see this image: "The provided image URL and registry credential are invalid.") |
| 401 or 403 from the token endpoint | `does_not_exist` | `invalid_registry_credential` |
| The credential does not serve the image's registry host | — | `invalid_registry_credential` |
| An index with no entry for the hosting platform, or a config for another OS or architecture | `unsupported_platform` | `unsupported_platform` |
| Compressed layers over 10 × 10⁹ bytes | `image_too_large` | `image_too_large` |
| A 429 or 5xx, a timeout (10 s), a refused or reset connection, a TLS failure, a manifest or config over its cap | no code | no code |

**What bex's field says before a check (w1/173).** The field is labelled "Image URL" in both forms, and Settings' Update Source puts "The image URL for your external image." under the label. A value outside the reference grammar reads Render's "Please supply the full name of the image." and is not checked. A reference over 512 bytes or naming localhost or a private IP literal is not checked either: it reads "The provided image URL is invalid.", the sentence the check answers for it (`invalid_input_url`, the first row above), where bex's three w4/406 messages were. In Update Source, a value that is refused or fails its check and looks like a GitHub or GitLab repository reads the Git-repository hint under Render's rule above. The field rewrites a URL or `docker pull` command as Render's does (w1/233), in the create form, Update Source and a new Build Source's image tab, so `https://github.com/acme/app` becomes `github.com/acme/app` and reads the hint in Update Source.

A credential id the caller cannot read answers the same error `registryCredential(id)` answers, never a code. bex's docs page on images ([bex.co/docs/platform/docker-deploys](https://bex.co/docs/platform/docker-deploys), read 2026-11-26) has no section on the platform or the size limit, so bex's two messages carry no link.
