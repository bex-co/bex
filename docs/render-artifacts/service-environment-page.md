# Service Environment page

Live comparison captured on 2026-07-17:

- Render: `https://dashboard.render.com/web/srv-d1iai4be5dus739h1gmg/env`
- bex target: `https://dashboard.bex.co/services/srv-d9bj8s3eg85c7390eb9g/env`
- bex reproducible baseline: the same route component at `http://localhost:<vite>/services/eden-cms-v2/env`, backed by `dashboard/scripts/local-bex.mjs`

The Playwright profile was authenticated to Render. It was not authenticated to the production bex dashboard, so the bex baseline was verified from the route's current source and the local dashboard build rather than by bypassing the login redirect. Screenshots and accessibility snapshots are in the gitignored `.playwright-mcp/` directory.

## Render's interaction model

### Environment Variables

The default state is read-only. Values are masked and can be revealed one at a time. `Export` opens a menu with `Copy env vars` and `Download .env`; either operation necessarily reads all values.

`Edit` changes the entire card into one staged editor:

- Existing keys and values become editable rows, with per-row reveal and delete.
- `Add variable` adds a blank row.
- Its adjacent menu offers `Generated secret`, `Import from .env`, and the newer `Datastore URL` picker.
- `Generated secret` adds a visible, client-generated value under the default key `NEW_SECRET`, so it can be copied before save.
- `Import from .env` opens a modal with a paste textarea, file chooser, `Command+Enter` shortcut, validation, `Add variables`, and `Cancel`.
- One footer commits or discards the whole draft. The split save action offers `Save, rebuild, and deploy`, `Save and deploy`, and `Save only` on a web service built from its repository, and other choices on other kinds ([§ Save choices](#save-choices-read-2026-12-03-w1m700)); `Cancel` discards every staged change.

This is materially different from independent row mutations: users can review a coherent change set, back out safely, and choose its rollout cost.

### Secret Files

The card explains both access paths: the app root and `/etc/secrets/<filename>`. `Add file` enters a staged table with filename, contents, delete, the same three save choices, and Cancel. Its adjacent menu offers multi-file upload. Contents are edited behind a dedicated reveal/editor control rather than occupying the full table row.

### Linked Environment Groups

The service page calls the section `Linked Environment Groups`. With no available group it says so directly and offers `New Environment Group`; a second `Create environment group` action appears beside the page heading. Render's separate creation page asks for a unique group name and initial environment variables and secret files before `Create Environment Group`.

Render has two entry points that make a group from a service, and both open that page filled in: the page heading's `Create environment group` copies the service's variables and its secret files, and the Export menu's copies the variables only. Neither links the service ([§ Two entry points](#two-entry-points-to-create-environment-group-read-2026-12-02-w6211)).

### Responsive behavior

At 390 CSS pixels, Render stacks the card description and actions, keeps action labels readable, contains the key/value table inside the card, and preserves the three-card reading order. Nothing creates page-level horizontal overflow.

## Pre-m44 bex baseline

The bex route already has the core data capabilities: keys/names-only lists, on-demand sensitive reveal, environment-variable replace-all plus single-item writes, secret-file CRUD, server-side generated values, dotenv download, and environment-group link/unlink.

The UX differs in important ways:

- Add/edit/delete mutate immediately and each write rolls pods; there is no card-level edit state, coherent draft, global Cancel, or rollout choice.
- Export downloads only; there is no copy action.
- There is no bulk `.env` paste/file import.
- Generated values are requested server-side and stay unknown until after save.
- Secret files have no upload flow.
- The service-side environment-group card includes workspace-destructive delete and an inline name-only create form rather than routing through the complete create experience.
- At 390 CSS pixels, `CardAction` crushes the title/description into a narrow column. Opening Add variable produces severe horizontal overflow because the key, value, Generate, Save, and Cancel controls remain one unwrapped row.
- The local stub currently omits fields expected by the environment queries, producing Apollo missing-field console errors and weakening browser evidence.

## Implementation contract for w5/m44

The parity milestone keeps sensitive values out of browser persistence and does not reveal them merely to render the view state. A staged batch must update env vars and secret files coherently, project the new Kubernetes Secrets, and cause at most one rollout:

| Choice | Stored/projected | Immediate rollout | Source rebuild |
| --- | --- | --- | --- |
| Save only | yes | no | no |
| Save and deploy | yes | exactly one | no |
| Save, rebuild, and deploy | yes | through the deploy | yes |

Existing public single-item writes remain immediate-roll by default for backward compatibility. The dashboard's new batch contract must preserve unchanged masked values without fetching or resubmitting them.

For a service that has never had a service-local environment Secret, `save_only` records the first projection name in an App annotation instead of changing rollout-bearing `App.spec` references. The operator ignores that metadata-only update under its generation predicate and consumes it on the next deliberate deploy/restart. This closes the subtle first-save case where leaving `spec.restartedAt` alone would otherwise still change the pod template.

## Shipped verification

The production-shaped local route was browser-walked on 2026-07-17 with the real dashboard and `local-bex`, not a component harness:

- Desktop 1440×900 opened read-only with individual values/files masked and no mutation/delete controls. Copy and download export both completed after fail-closed per-value reads.
- One Edit draft staged a previewable 44-character Web Crypto secret, dotenv paste import, and a text-file upload/content edit. Cancel removed the entire draft and the network trace contained zero `PatchServiceEnvironment` calls.
- The rebuild choice produced one successful batch patch followed by an injected deploy-trigger failure. `Retry deploy` sent only a second `TriggerDeploy`; it did not repeat the patch. A separate Save only sent one patch and no deploy.
- At 390×844, view and edit states had `document.documentElement.scrollWidth <= window.innerWidth`; the sticky combined save bar remained inside the card/page width. Dirty navigation opened the accessible discard dialog.
- The page-level Create group action opened the complete dialog with `eden-cms-v2` preselected. A populated group returned already linked, then Unlink and Link both round-tripped through `local-bex`.
- The Environment fixtures emitted no Apollo missing-field problems for env-var/file list, reveal, or batch shapes. The dev build still emits unrelated pre-existing TanStack route-splitting and broad Service/Deploy fixture warnings; t008 explicitly excludes that global cleanup.

Screenshots are `service-environment-desktop.png` and `service-environment-mobile.png` in the gitignored `.playwright-mcp/` evidence directory. The authenticated production bex target still redirects this browser profile to login, so no authentication boundary was bypassed and no claim is made that these uncommitted changes are deployed there.

The final repository gates passed on 2026-07-17:

- `cd lego/backend && go test ./...`
- `cd lego/operator && make test`
- `cd dashboard && yarn typecheck && yarn lint && yarn test` (235 test files, 1,484 tests after rebasing onto current `origin/main`)
- the SNI proxy's asynchronous meter assertion also passed 100 consecutive focused runs after its test-only synchronization fix; production proxy behavior was unchanged

The closing simplification review kept one typed environment draft and one save orchestrator rather than separate env-var/file pipelines, centralized dotenv parsing and diff derivation in pure helpers, and reused the complete environment-group creator. No further consolidation was accepted because collapsing opaque-value, projection, and rollout boundaries would make secret preservation or zero/one-roll semantics less explicit.

## Render's editor rules (read 2026-12-01, w4/m739)

Read from Render's dashboard bundle as served on 2026-12-01 (`https://dashboard.render.com/assets/<chunk>`). Chunk hashes change with every Render deploy; the names before the hash do not.

### Parser (`evcommon-BwBiWP9Y.js`, `T`, `E`, `D`, `O`)

```js
T =
  /(?:^|^)\s*(?:(?:export|set)\s+)?([^\s=#][^\s=]*)(?:\s*=\s*?|:\s+?)(\s*'(?:\\'|[^'])*'|\s*"(?:\\"|[^"])*"|\s*`(?:\\`|[^`])*`|[^#\r\n]+)?\s*(?:#.*)?(?:$|$)/gm;
E = /^(['"`])([\s\S]*)\1$/gm;
D = { n: "\n", r: "\r", '"': '"', "\\": "\\" };
```

`O` replaces `\r\n?` with `\n`, runs `T` over the text, and for each match trims the value, strips one pair of matching quotes with `E`, and, when the value began with `"`, replaces `\\(n|r|"|\\)` through `D`. So:

- a line is an optional `export ` or `set `, a key, then `=` or `: ` (a colon needs a following space), then a single-, double- or backtick-quoted value, which may span lines, or an unquoted value that ends at the first `#` with no space needed (`D=x#y` is `x`);
- only `\n`, `\r`, `\"` and `\\` are escapes, and only inside double quotes; every other backslash stays (`"C:\Users\me"` is `C:\Users\me`);
- matching starts only at a line's start, so a line that is not an assignment is skipped, and every match is returned in file order, a repeated key each time;
- the key is any run of non-space characters without `=` (`1FOO=bar` parses; the editor's rules then refuse it).

The import modal (`K` in the same chunk) calls `O` on submit and shows `Invalid .env file` only when `O` returns nothing; otherwise it adds the rows and closes. Adding them (`Z` for the create forms, the editor's `ADD_MANY`; re-read 2026-12-02, w4/772) first removes every row `S` calls empty (a blank key, a blank value, never saved), then appends each variable as a row of its own, a key the form already holds or the file repeats included. Its title is `Add from .env`, and its description reads "Paste your .env contents to add multiple environment variables at once. Read the docs for correct syntax.", with `docs` linking `/docs/configure-environment-variables#adding-in-bulk-from-a-env-file`. Its textarea's placeholder is `KEY_1=VALUE_1`, `KEY_2=VALUE_2`, `KEY_3=VALUE_3` on three lines, and its buttons are `Choose a file`, `Cancel` and `Add variables`.

### Formatter (`k`) and Export (`VariablesActionButtons-YFeL-feZ.js`, `Cr`, `Tr`)

`Cr` sorts the variables with the comparator chunk's `Intl.Collator(void 0,{numeric:!0})` and formats them with `k`, which writes one `KEY=value` line each, joined by `\n` with no final newline, and drops a row with no key:

- an empty or null value is `KEY=`;
- a value with no whitespace (`/\s/`) and none of ``# " ' ` = \`` is bare;
- otherwise a value holding `\r` is double-quoted with `\` → `\\`, `"` → `\"` and `\r` → `\r`; else one with no `"` and no `\` is double-quoted as is; else one with no `'` is single-quoted; else one with no backtick is backtick-quoted; else it is double-quoted with `\` and `"` escaped.

`Copy env vars` copies that text. `Download .env` saves it plus `"\n"` as `${serviceName||id}.env` and toasts `Downloaded <file>`. The pair is not a perfect inverse: a value ending in a backslash leaves `\'`, `\"` or `` \` `` before its closing quote, and when the next value quoted the same way opens with a line break (or whitespace and a line break, or `#`), `T` runs the first value on to that quote.

The Export menu (`Tr`) is `Copy env vars`, `Download .env` and, when the props carry a `serviceId` (a service, a workflow service or an artifact source, that is a build source; not an environment group), a divider and `Create environment group` (`wr`). That item is disabled with the permission's `noPermissionMessage` tooltip when `permissions.createEnvironmentGroup.hasPermission === false`. Its `createEnvironmentGroup` (`ht` with `includeSecretFiles:!1`) reads every variable with its value and navigates to the New Environment Group URL with `state:{envVars,source:"export_menu"}`. `NewEnvGroup-CYVeGJfb.js` reads `location.state.envVars`, splits variables from files, and opens with them instead of its one blank row; nothing goes in the URL.

### Two entry points to Create environment group (read 2026-12-02, w6/211)

Both call the same hook, `ht` in `VariablesActionButtons-YFeL-feZ.js` (`Tp` where `index-cUtRrPdm.js` imports it), and differ only in `includeSecretFiles` and the analytics `source`:

| Entry point | Where | `includeSecretFiles` | What the new group opens with |
| --- | --- | --- | --- |
| `Create environment group` button | the Environment page's heading (`ik` in `index-cUtRrPdm.js`, `source:"page_header"`) | `!0` | every variable and every secret file |
| `Create environment group` item | the Export menu (`wr`, `source:"export_menu"`) | `!1` | every variable, no files |

`ht` reads the variable keys (`envVarKeys`) and then their values (`envVars` by id), both `fetchPolicy:"no-cache"`. With `includeSecretFiles` it also reads `envFileKeys` and then `envFiles` by id, and appends them to the same list marked `isFile:!0`. It navigates to `B`, which `urls-Lsir2KI9.js` defines as `/new/env-group` (a workspace group), with `state:{envVars,source}`. Each entry point is disabled with `permissions.createEnvironmentGroup.noPermissionMessage` when that permission is refused. The page's `createEnvGroup` takes `name`, `envVarInputs`, `ownerId` and `environmentId` and no service, so the new group links nothing and no service deploys. With nothing handed of a kind, the page opens with no row of it (`F(d)` and `P(d)` split the list); with no state at all it opens with one blank variable row.

### Paste into a Key field (`N`, used as `Ue` on each row's Key input)

`N` parses the clipboard's text with `O`. With at least one assignment it cancels the paste, dispatches `ADD` for each variable (appended, nothing removed, a held key included) and then `DELETE` for the row pasted into; with none the paste goes through as text. `DELETE` (the editor's `L`, re-read 2026-12-02, w4/776) removes a row `S` calls empty and marks any other deleted with Restore, a new row with something typed in it too: the row stays, its fields disabled and struck through, and Save leaves it out. A deleted row's Key field has no handler. The editor puts the same handler on a secret file's File name field, where each variable becomes a file row named by its key with its value as the contents. The create forms (`sj` in `index-*.js`) put it on the Key field only, and remove the pasted row outright; their secret files come from a dialog with no paste handler.

### Upload files (`ne` in `VariablesActionButtons-YFeL-feZ.js`, read 2026-12-02, w4/776)

The Secret Files editor's upload reads each chosen file with `FileReader.readAsText` and dispatches `ADD` with the file's name as the key and its text as the value, one file after another. It checks nothing first: a name the list already holds is added as a row of its own, and the duplicate test below marks it.

Re-read 2026-12-06 for w4/792 (`ne` in `VariablesActionButtons-BtZg2t-j.js`, unchanged). A name the file-name rule refuses, such as `my key.pem`, is added the same way and the rule marks it. The schema has no size rule, so a file of any size is read and added. Only the save can refuse one: the save handler (`Rce` in `index-*.js`, which calls `updateServiceEnvVarsV2`) gives `multiple env vars with key` its own message, and any other refusal reads `An error occurred while updating these secret files. Please try again.` With no Render account here, whether Render's server refuses a file past its documented 1 MB was not observed.

### Validation (`VariablesActionButtons-YFeL-feZ.js`, yup schema `vt`)

| Field | Rule | Message |
| --- | --- | --- |
| Key, file name | `required("Required")`, after trimming; and the row test `key-required`, a blank key on a row with a value or beside other rows | `Required` |
| Key | `required().trim().matches(/^[-._a-zA-Z][-._a-zA-Z0-9]*$/)` | `Environment variable keys must consist of alphabetic characters,digits, '_', '-', or '.', and must not start with a digit.` |
| Key | not `_` or `.` after trimming | `Key must not be a single underscore or single period.` |
| File name | `required().trim().matches(/^[.a-zA-Z][-._a-zA-Z0-9]*$/)` | `File names must consist of alphabetic characters,digits, '_', '-', or '.', and must start with an alphabet or '.'` |
| Value | non-empty and only whitespace | `Value cannot be only whitespace` |
| Value | contains `\0` | `Value cannot contain null bytes` |
| Rows | a trimmed key repeated among rows not deleted, in the variables' list and the files' list each | `Duplicate key "<key>" is not allowed.` on each repeat, not on the first row with the key |

The schema is `envVars: array().of(...)`: every row is checked, a saved row too, and an unrevealed value is `null`, which passes. Only the duplicate test skips deleted rows. yup lists each row's own errors before the list's, and the form shows a field's first, so a repeat that breaks the key rule reads the rule. The create forms (`NA` in `index-*.js`, New Environment Group and the create wizard) differ in one rule: the key itself is not `required`, so only `key-required` asks for one, on a row with a value or beside other rows. Their card (`sj`) shows a row's errors only once `submitCount > 0`, and the submit stays enabled: the first submit marks the rows and scrolls to the first, later edits mark them as they change, and a lone row with nothing in it passes and is left out (`w` keeps the rows with a key). Render's public OpenAPI (`render-public-api-1.json`) gives `envVar.key` no `pattern`, so no Render API source on hand enforces the key rule; with no Render account here, whether its server does stays unverified, and no backend follow-up was filed.

### What bex does (w4/m739)

- `parseDotenv` (`dashboard/src/features/services/lib/dotenv-import.ts`) is `T`/`E`/`D`/`O`; `formatEnvExport` (`env-export.ts`) is `Cr`'s sort and `k`. `__tests__/env-round-trip.test.ts` checks both against Render's code (`__tests__/render-dotenv-oracle.ts`) on generated input, and pins the trailing-backslash case as Render's.
- The import dialog of the service editor, the build source editor, the environment group editor, the create wizard and New Environment Group says `Invalid .env file` only when no line parses. Like Render's, the import removes the new rows with nothing in them, then adds every variable as a row of its own, a key the editor already holds or the file repeats included (w4/772; it used to update the held key's row).
- Each of those editors' Key fields takes a pasted `.env` as Render's does: a row for every variable, a held key included, and then the pasted row goes as Delete takes it. The service, build source and environment group editors' File name field takes one too, adding a file per variable (w4/772).
- Delete in the service, build source and environment group editors, and so the pasted row, removes only a new row with nothing in it, as Render's `DELETE` does. Any other row is staged for removal, struck through with Undo: a saved row is deleted on save, and saving it beside a new row with its key sends only the write; a new row with something typed in it is left out of the save (w4/776; a new row used to go at once).
- Keys, file names and values are checked with the rules above, with Render's messages (a space added after its comma, and "a letter" for "an alphabet"). A name must also stay within the platform's Secret-key bounds (253 characters, never `.` or starting with `..`), with bex's own sentence. Like Render's form, the editors check a saved row's key too; a Blueprint-managed row, which has no key field, is left alone. A value is checked when the editor supplies it, as before.
- Download .env ends with a newline and Copy env vars does not. It saves `<name>.env` (the service's, build source's or group's name, or its id before the name has loaded) and toasts `Downloaded <file>` (w4/771).
- The import dialog has Render's title, description and placeholder (w4/771). bex's environment variables page has no section on the `.env` syntax, so `docs` opens that page, `https://bex.co/docs/platform/secrets`.
- A blank key or file name reads `Required` in the service, build source and environment group editors, and in New Environment Group on a row with a value (w4/771). The create wizard's card does the same for a value with no key and for a secret file's contents with no name, and holds Deploy, instead of leaving the row out of the create with what was typed into it (w4/772). A repeated name reads `Duplicate key "<key>" is not allowed.` in every editor, on each repeat and not on the first row with the name, and a repeat that breaks the name rule reads the rule (w4/772).
- A variable row with nothing in it beside other rows stops the create wizard, the build source create page and New Environment Group as Render's `key-required` does (w4/776). Deploy (or Create) stays enabled; the click creates nothing, marks each such key `Required` and, in the two create pages, focuses the first (opening the build source page's Advanced card when it holds the row). From then on the card marks such a row as it changes, as Render's form revalidates after a submit; New Environment Group clears its marks on the next edit, as it does for its other refusals. A lone row with nothing in it is still left out of the create with no message, as on Render. bex's create forms put a secret file in an inline row rather than Render's dialog, so a file row with nothing in it is left out as before.
- An uploaded secret file whose name the draft already holds is added as a row and marked as a repeat, as Render's Upload files does (w4/776; w4/628 skipped it with the skipped-files notice). So is one whose name breaks the file-name rule: its row reads the rule's message and Save waits until it is renamed or removed (w4/792). So is a file over the 1 MiB limit, as Render leaves any size to its save: the limit rule marks the files the save would write, as it does for typed contents, and Save waits until the set fits (w4/800). A file over 10 MiB, which the editor does not read into memory, or one that is not UTF-8 text, is still skipped with the notice. Render adds both: it reads a file of any size, and its `readAsText` turns invalid bytes into U+FFFD, which bex refuses on purpose (w8-routine/029). The 10 MiB difference is w4/804.
- A service's and a build source's Export menu ends with `Create environment group`, disabled with the role's reason when the role cannot create. It opens New Environment Group (`/new/env-group`) with the variables in the navigation's state and no secret files.
- The Environment page's own `Create environment group` (w6/211) reads the service's variables and secret files and opens New Environment Group (`/new/env-group`) with both in the navigation's state (`envGroupVariables`, `envGroupSecretFiles`). The page links no service, so nothing deploys. The button is disabled with the role's reason when the role cannot create a group or read values; a list that did not load, or a value that cannot be read, opens nothing and shows Export's error toast. It sits in the Linked Environment Groups card rather than beside the page heading, so the variables stay on a phone's first screen. It replaced w5/m44's create dialog, which opened empty with the service checked, so creating the group linked and deployed the service.

## External URL warning (read 2026-12-03, w1/m699)

Read from Render's public dashboard bundle as served on 2026-12-03 (453 chunks), chunk `VariablesActionButtons`: the check `Xt`, the component `Zt` (`displayName` `ExternalUrlWarning`) and the helpers beside them. [w1/154](../../.pm/w1/blocked/154.md) read the same code on 2026-11-26. The chunk imports neither flag chunk, so no flag gates it, and render.com/docs does not describe it: [postgresql-creating-connecting](https://render.com/docs/postgresql-creating-connecting) and [key-value](https://render.com/docs/key-value) only say to use the internal URL wherever possible.

### Render's rule

- **Which URLs (`Gt`).** A value matching `rediss://[^@]+@[^:]+\.render\.com:\d+` is a Key Value URL; otherwise one matching `postgresql://[^@]+@[^/]+\.render\.com/[^/\s]+` is a Postgres URL. Neither is anchored, so the URL may sit inside a longer value. `redis://` and `postgres://` are not matched.
- **Which region (`Yt`).** Read from the host: a Key Value's `<region>-keyvalue.render.com` (or `-redis`), through `rediss://[^@]+@([^-]+)-(?:keyvalue|redis)\.render\.com`, and a Postgres's `<id>.<region>-postgres.render.com`, through `postgresql://[^@]+@[^.]+\.([^-]+)-postgres(?:\.\w+)?\.render\.com`.
- **Which rows (`Xt`).** No warning on a secret file, a read-only row (the card is not being edited, or the row is deleted), a row with no key or a blank one, or a row whose value is `null` (a saved value not yet loaded). Otherwise it warns when the URL's region equals `serviceRegionId`. Nothing checks the workspace, the environment, or whether the datastore exists.
- **Where.** The list (`yr`) checks a row only when the editor was given a `regionId`, and draws the warning only while editing, in a `w-full pl-4 pr-32 -mt-2 mb-6` block under the row. The service page's editor (`rk` in the entry chunk) passes `regionId: "region" in service ? service.region.id : undefined`; an environment group's editor passes none.
- **Words.** "This variable references an External URL. Those should only be used from **services outside** of Render.", the two linked words opening `/key-value#enabling-external-connections` or `/postgresql-creating-connecting#external-connections`. Beside it a small tertiary **Use Internal URL** button with a magic-wand icon.
- **Review fix.** The button opens a modal titled "Review fix" whose body is the shared Diff component: a table with the column headers `Key` and `Value`, one group labelled "Configuration change", a `-` line ("Removed") with the key and the current value and a `+` line ("Added") with the key and the new value. Its footer is **Cancel** (secondary) and **Update** (primary). Update sets the row's form value (`setValue(..., {shouldDirty:!0, shouldValidate:!0})`) and closes; nothing is saved until the editor's own Save.
- **The rewrite (`Jt`).** Key Value (`Kt`): `rediss://([^:]+):[^@]+@[^:]+\.render\.com:(\d+)` becomes `redis://<user>:<port>`. Render's Key Value user is its id, so this is `redis://red-…:6379`, the documented internal URL without credentials. Postgres (`qt`): `postgresql://([^@]+)@([^.]+)\.[^/]+\.render\.com/([^/\s]+)` becomes `postgresql://<user:password>@<first host label>/<database and query>`; the internal host is the id. Both return the URL alone, so text around it in the value is dropped.
- It also sends three analytics events (`External URL Warning Viewed`, `… Button Clicked`, `… Updated`), which bex does not copy.

### bex's URL shapes

| Datastore | External URL | Internal URL |
| --- | --- | --- |
| Postgres | `postgresql://<user>:<password>@<id>.<BEX_DB_DOMAIN>:5432/<db>`, with `?sslmode=verify-full` while the endpoint presents CloudNativePG's own certificate | `postgresql://<user>:<password>@<id>-rw.<namespace>.svc:5432/<db>` |
| Postgres pool | `…@<id>-pool.<BEX_DB_DOMAIN>:5432/<db>` | `…@<id>-pooler.<namespace>.svc:6432/<db>` |
| Read replica | `…@<id>-ro-<name>.<BEX_DB_DOMAIN>:5432/<db>` | `…@<id>-ro-<name>.<namespace>.svc:5432/<db>` |
| Read replica pool | `…@<id>-rp-<name>.<BEX_DB_DOMAIN>:5432/<db>` | `…@<id>-rp-<name>.<namespace>.svc:6432/<db>` |
| Key Value | `rediss://<user>:<password>@<id>.<BEX_KV_DOMAIN>:6379` | `redis://<id>:6379`, or `redis://<user>:<password>@<id>:6379` while internal authentication is on |

The namespace is the workspace's. A replica's name is replaced by a digest when the label would be too long (`appv1alpha1.ReadReplicaServiceName`), so a host cannot be read back into a name.

### What bex does (w1/m699)

- **Looking the datastore up.** bex's hosts carry no region: a resource's region is an annotation set when it is created, and each region is its own private network. So once a value in a service's editor has held a `postgresql://` or `rediss://` URL for 300 ms, the editor reads the service's workspace's Postgres or Key Value list (`ExternalUrlDatabases`, `ExternalUrlKeyValues`), once, and matches the URL's host exactly against the hosts each datastore's read names. The match must be in the service's workspace and region. The lists are what the Databases and Key Value pages read, filtered by bex-api to what the member may read, so another workspace's datastore, or one the member may not read, finds nothing, and a refused read shows nothing.
- **No secret view.** The hosts come from bex extensions on GraphQL alone: `Database.internalHost`, `internalPoolHost`, `externalPoolHost` and `externalUrlHost`, a replica's existing `connectionInfo`, and `KeyValue.externalUrlHost`. `externalUrlHost` is the host the External URL names whether or not external access is on, as connection info answers it for a private datastore (w9/140). The new value is built from the credentials the user pasted, never from a connection read, so the audited secret view (w4/m321) and the protected environment's Admin-only rule (w4/m594) are not touched. Update changes the draft only; Save writes through the usual env var update, with its permission checks and audit rows.
- **Rows.** As Render's: only while a service's variables are edited, never on a secret file, a row staged for deletion, a row with no key, or a row the member may not change. A saved value is checked once its row loads it ([§ A saved value in Edit](#a-saved-value-in-edit-read-2026-12-05-w1207)). An environment group's and a build source's editors pass no scope, and a static site's Environment page passes none either: it has no runtime to connect from.
- **Words.** Render's sentence with bex for Render, in eight languages; "services outside" links the external-connection section of bex's [Postgres](https://bex.co/docs/platform/postgres#restrict-access-and-manage-capacity) or [Key Value](https://bex.co/docs/platform/key-value#access-storage-and-lifecycle) docs, as each datastore's Connect menu does. Use Internal URL, Review fix (the rollback page's Diff lines under `Key` and `Value`), Cancel and Update.
- **Where bex builds the documented internal URL instead of copying Render's rewrite:**
  - A Key Value with internal authentication on keeps the pasted credentials, as its Internal URL does; Render's rewrite drops them, which its own internal-auth stores refuse.
  - Postgres keeps the credentials, database and query on the matching internal host and port (5432, or 6432 for a pool), and drops only `sslmode=verify-full`, which verifies the external endpoint's certificate.
  - Only the URL is replaced, so text around it in the value stays.
  - The datastore must be in the service's workspace: Render's text check accepts any Render host in the region, whose internal URL another workspace's service cannot reach.
- **Environment isolation** is not checked, as Render does not check it, so across an isolated environment's boundary ([ADR043](../ADR043-tenant-namespace-isolation.md) D10) the warning offers a URL the service cannot reach. Render's does the same: its Block cross-environment connections keeps private traffic inside the environment too ([project-environments.md](project-environments.md)), so this is recorded as matched ([w1/206](../../.pm/w1/done/206.md), 2026-12-05). Skipping the warning there would be a divergence; it is [w1/254](../../.pm/w1/blocked/254.md) and waits for the user's sign-off.
- Code: `dashboard/src/features/services/lib/external-url.ts` (the match and rewrite), `hooks/use-external-url-fix.ts` (the lookup), `components/external-url-warning.tsx`, and the editor's `EnvDraftItem`. Tests: `lib/__tests__/external-url.test.ts`, `components/__tests__/external-url-warning.test.tsx`, `routes/__tests__/services.$serviceId.env.test.tsx`, and in Go `postgres/external_url_hosts_test.go` and `keyvalue/external_url_host_test.go`.

## A saved value in Edit (read 2026-12-05, w1/207)

Read from Render's public dashboard bundle as served on 2026-12-05: the form hook and the list rows in chunk `VariablesActionButtons`, and the value field `H` in chunk `evcommon`. Since this read the entry page maps each chunk to its served file through an import map, so a chunk is fetched at the address the map gives, not at its own name.

### Render's rule

- **The value field (`H`).** A saved row's value starts hidden (`initialVisibility` is `hidden` when the row has an id): twelve bullets over a field whose text is transparent, one line high, with Copy and a Show button (`Show secret`) beside it. Clicking or focusing the hidden field, or Show, makes it visible and dispatches `VIEW_VALUE`. Hide (`Hide secret`) hides it again and keeps the value in the form. While the value loads, Show spins (`Loading secret`); a failed load turns it into Retry (`Loading failed. Try again?`). Until the value is loaded the field is not registered with the form, so nothing can be typed into it.
- **The key.** Focusing a saved row's key, while editing, dispatches `FOCUS_KEY_FIELD`. That loads the value too, and leaves it hidden.
- **The load (`z`).** Both actions call `loadValue` for the row's id unless the row is loading or loaded, and put the value only into a row whose value is still `null`. The External URL check (`Xt`) runs on any row whose value is not `null`, hidden or not.
- **Across modes.** The read view and the editor are the same field. A value shown in the read view is already in the form, so Edit keeps it shown. Cancel resets the form and every value with it.
- **Copy, Hide and Generate (re-read 2026-12-07, w1/255;** `evcommon-DkCEQTv8.js` and `VariablesActionButtons-BtZg2t-j.js`, unchanged since the w4/793 read**).** `H` draws Copy, then Show or Hide, beside any value that is not the empty string (`Copy value`, then `Copied!`). Copy on a value not loaded yet loads it, copies it and leaves it hidden. A new row starts shown, so once typed in it has Copy and Hide. A value that is the empty string (`data-state` `empty`), a new row's or a saved one cleared, has **Generate** in their place, which fills that row and shows it (`GENERATE_VALUE`). `Generated secret` in the add menu adds `NEW_SECRET` and fills it the same way, on a service, a build source and an environment group alike.
- **A secret file's name.** Its field is the key field, so focusing it dispatches `FOCUS_KEY_FIELD` and loads the contents without opening the dialog; the contents button spins while they load.

### What bex does (w1/207)

- **Show, Hide and the load.** In Edit a saved row's value is masked, with Reveal beside it. Reveal, or a click on or focus of the mask, shows it and loads it first. Focusing the key loads it and leaves it masked. Hide masks it again and keeps it in the draft. Each load is one audited reveal of that row: the service's `useRevealEnvVar`, the environment group's and the build source's own reveal, which the read view's Reveal uses too. A row is loaded at most once per edit, and a load that finishes after its edit ended is dropped. A failed load says "Couldn't load the value." and keeps the row masked, and Reveal tries again, where Render turns its button into Retry.
- **Editing.** The mask cannot be typed into. Once loaded and shown the value is edited as any other. Unchanged, it is not sent on save.
- **What Render's rule does not cover.** A value the read view shows stays shown when Edit opens, with no second reveal. A member who may not read values keeps the old masked blank to replace, with Reveal disabled and its reason. Values loaded only to be shown stay out of the draft that the tab keeps for a sign-in, and a member who loses the right to read values sees them masked again.
- Code: `dashboard/src/features/services/components/service-environment-editor.tsx` (`EnvDraftItem` and the editor's `loadValue`) and `lib/environment-draft.ts` (`withLoadedValue`, `withoutLoadedValues`). Tests: `components/__tests__/service-environment-editor.test.tsx` (§ saved values in Edit), `components/__tests__/external-url-warning.test.tsx` (§ on a saved value), `env-groups/components/__tests__/env-group-editors.test.tsx` and `build-sources/components/__tests__/build-source-tabs.test.tsx`.

### What bex does (w1/255)

- **Copy.** Every row with a value has Copy, then Reveal or Hide, in Render's order. A saved value is loaded through the row's one audited reveal and stays masked, and a value already in the row is copied with no reveal. The toast names the variable, as the read view's Copy does, where Render's button reads `Copied!`. A load that is refused or fails, or that finishes after its edit ended, copies nothing. A reveal whose answer carries no value is now a failed read on all six reveal hooks, never an empty string.
- **Hide and Generate.** An empty value offers Generate (the icon alone where the page is under 672 px wide, as the create forms' does), a cleared saved value too. A new row with text in it has Hide, and Reveal once hidden. The controls' column is as wide as its widest face, so the field does not move as one gives way to the other.
- **Environment groups.** Their editor fills a generated value in the browser, for the row's Generate and for `Generated secret`, so it can be seen and copied before the save. Until w1/255 it sent `generateValue` for bex-api to mint on save, which REST, GraphQL and MCP still take.
- **Secret files.** Focusing a saved file's name loads its contents into the draft once, through the service's `useRevealSecretFile` or the group's or build source's own; View contents opens on the same load. Contents the read view shows stay loaded in Edit. Unchanged, they are not sent on save, and they stay out of the draft the tab keeps for a sign-in. A failed load says "Couldn't load this secret file's contents."
- **A member who may not read values** keeps the masked blank to replace, with Copy and Reveal disabled and their reason. What they type is theirs to copy and hide.
- Code: `service-environment-editor.tsx` (`EnvDraftItem`, `FileDraftItem` and the editor's `loadRow`), `secret-file-content-dialog.tsx`, `lib/environment-draft.ts` (`withLoadedContent`) and `lib/secret-store.ts` (`revealedValue`). Tests: `components/__tests__/service-environment-editor.test.tsx` (§ row controls in Edit), `env-groups/components/__tests__/env-group-editors.test.tsx`, `build-sources/components/__tests__/build-source-tabs.test.tsx` and the reveal hooks' own.

## Save choices (read 2026-12-03, w1/m700)

Read from Render's public dashboard bundle as served on 2026-12-03 (entry `index-cUtRrPdm.js`, 453 chunks), chunk `VariablesActionButtons`: `xt` builds the choices, `St` picks the main one, `Mt` draws the split button, `Ot` and `kt` say whether a resource may deploy on save, and `Dt` maps a choice to the `deployMode` the save sends. The environment group's editor is in chunk `EditableEnvGroup`, and the save mutations (`updateServiceEnvVars`, `updateArtifactSourceEnvVars`) in the entry chunk. Neither chunk imports a flag chunk, so no flag gates the choices. A build source's page is behind the frontend flag `artifact_reuse`, the staged rollout of Build Sources that Render announced on 2026-11-10 ([dashboard-operations.md § Frontend flags](dashboard-operations.md#frontend-flags)); bex shows Build Sources to every workspace. render.com/docs lists only the three choices of a web service. [w1/m700](../../.pm/w1/blocked/m700/README.md) filed the rules on 2026-11-26; this read found them unchanged.

### Render's rule

| What is saved | Choices, in order (`xt`) | `deployMode` (`Dt`) |
| --- | --- | --- |
| A web service, private service or background worker built from its repository | `Save, rebuild, and deploy`, `Save and deploy`, `Save only` | `BUILD_AND_DEPLOY`, `DEPLOY_ONLY`, `NO_DEPLOY` |
| The same, image-backed (`env.id === "image"`) or built from a build source (`artifactSourceID != null`) | `Save and deploy`, `Save only` | `DEPLOY_ONLY`, `NO_DEPLOY` |
| A static site (`env.id === "static"`, checked first) | `Save and deploy`, `Save only` | `BUILD_AND_DEPLOY`, `NO_DEPLOY` |
| A cron job built from its repository | `Save, rebuild, and apply on next run`, `Save and apply on next run`, `Save only` | `BUILD_AND_DEPLOY`, `DEPLOY_ONLY`, `NO_DEPLOY` |
| A cron job, image-backed or built from a build source | `Save and apply on next run`, `Save only` | `DEPLOY_ONLY`, `NO_DEPLOY` |
| A build source (`__typename === "ArtifactSource"`) | `Save and rebuild`, `Save only` | `BUILD_AND_DEPLOY`, `NO_DEPLOY` |
| An environment group (no service passed) | `Save, rebuild, and deploy`, `Save and deploy`, `Save only` | as a web service |
| A suspended service (`state === "Suspended"`, `Ot`) | none: one plain `Save` | `NO_DEPLOY` |

A workflow's `Save, rebuild, and register` is left out: `.pm/DO_NOT_DO.md` rules workflows out.

- **The main button (`St`).** The first choice when `autoDeploy` is true, else `no-deploy` (`Save only`). The service page passes `autoDeploy: service.autoDeploy === true`. The build source's `artifactSource` query selects no `autoDeploy`, so its main button is `Save only`. An environment group passes `autoDeployEnabled` (`kt`): some linked service whose state is not `Suspended` has `autoDeploy === true`.
- **Picking.** The face runs the selected choice. A menu item selects it and submits the form at once (`CHOOSE_DEPLOY_PREFERENCE` sets the preference, then calls the submit handler), so it runs and stays on the face for the rest of the page's life.
- **After a save.** The toast reads `Updated environment variables for this <kind>.`, then `Triggering a deploy.` or `Triggering a build.` when the label says deploy or rebuild (`bt`), and the page opens the deploy or build the save started (`JO`): a service its deploy, a cron job only its rebuild, a build source its build. A save whose deploy was refused warns `We weren't able to trigger a <deploy|build>. <reason>` and keeps the save.
- **The toast's words (re-read 2026-12-06, w4/793).** Entry `index-N7T1WV1W.js` (sha256 `676e7992848d13280868ff1c5e3df97e3e2eb28643c0db340f9e61ca7f8a1ddb`), with `VariablesActionButtons-BtZg2t-j.js` (`11d9d1bcf3e043b29ae71ac15edde6d4814963790a107790f6e4947d82ddf09e`) and `evcommon-DkCEQTv8.js` (`55ee4d11a023a06ed29386387a30cfd4a22d60b91fd8b51ab4098cd5d99c14fa`); `dashboard.render.com` now loads chunks through an import map, so a chunk's name in the entry differs from the file it is served as. The save (`Rce`, which calls `updateServiceEnvVarsV2` for a service and `updateArtifactSourceEnvVarsV2` for a build source):
  - The title is `Updated <environment variables|secret files> for this <kind>.`: each card saves on its own (`isFile`), and the kind is `j` in `evcommon` (the service type's name lowercased, `build source`, or `service`).
  - A save that stood toasts the title, then `Triggering a <deploy|build>.` when `bt` names one, as one success line that closes itself, and then `JO` opens what it started. `Save and apply on next run` and `Save only` name neither, so the title stands alone.
  - A save whose deploy the server refused, with an error `Et` can read, re-reads the keys, leaves Edit and warns, until dismissed, `<title> We weren't able to trigger a <deploy|build>. <reason>`, `deploy` when `bt` names neither. It opens nothing and offers no retry. A refusal `Et` cannot read keeps Edit open with `An error occurred while updating these environment variables. Please try again.`
  - An environment group's save (`Lt` in `VariablesActionButtons`, `updateEnvGroupVarsV2`) differs: `Updated <environment variables|secret files> for this environment group.`, then `Triggering a deploy for each linked resource.` for either deploying choice, and its refusal warns `We weren't able to trigger one or more deploys. <reason>`.

### What bex does (w1/m700)

- **The choices.** The Environment editor reads them from `deployChoices` (`dashboard/src/features/services/lib/deploy-choices.ts`), the same builder as the Link control (w4/m740), with Render's `Save` wording, plus an environment group's three. Buildable is `repo` set and no `buildSourceId`, bex-api's own test. A choice runs bex-api's save mode: `NO_DEPLOY` is `save_only`, `DEPLOY_ONLY` is `deploy`, and `BUILD_AND_DEPLOY` is `rebuild`, except on a static site, whose `deploy` already rebuilds it (`ServedArtifact`). A cron job's two deploying choices use the same modes as a web service's: its new values apply from its next run either way.
- **The main button.** As Render's: the first choice with Auto-Deploy on and `Save only` with it off. bex reads an image-backed service's Auto-Deploy as on, since its `false` is a default for want of a branch, as the Link control does (w4/m740). A service built from a build source has no repository either, but its Auto-Deploy is its owner's choice, which its build source's builds honor (ADR097), so its off leads with `Save only`, as on Render (fixed after w1/m700's production walk, which found it leading with `Save and deploy`). An environment group's main button is its first choice when a linked service that is not suspended deploys on a change (the services list now selects `autoDeploy` and `buildSourceId`), else `Save only`. A build source's is `Save only`. A choice picked from the menu runs at once and stays on the main button while the page is open.
- **A suspended service** gets one plain `Save`, which saves only. It replaces w4/m234's `Save only` main button with two disabled deploying items. Until the service's own read is in, the editor offers the same plain `Save`, which deploys nothing.
- **A build source's `Save and rebuild`.** bex-api accepts `rebuild` for a build source on REST (the new `PATCH /v1/build-sources/{id}/environment`), GraphQL `patchServiceEnvironment` and MCP `patch_service_environment` (with its `bds-` id). It saves as `save_only` and then starts one build through the build source's own Trigger build verb (`deploys.Service.TriggerBuild`), so the build is authorized, billed and audited as any build is, and reaches the linked services as any build does (ADR097). An API key also needs the Build sources `read_write` permission its Trigger build route needs. A refused build keeps the save and answers `rolledOut: false` with `rolloutError`. An empty `rebuild` patch starts one build and writes nothing; the editor no longer sends one as a retry, since Render's offers none (w4/793). `deploy` is refused (`a build source has nothing to deploy`), and so is `rebuild` on an image-backed build source, before anything is written. Render's MCP tool `update_environment_variables`, which deploys a service, refuses a build source's id. The tab's note reads "Save only applies changes on the next build. Save and rebuild starts one now."
- **Pipeline minutes.** A choice that rebuilds is disabled with Render's notice while the workspace's pipeline minutes are spent (w3-routine/108), on the menu and on the main button. `Save and deploy` and `Save only` stay available.
- **After a save (w1/208, 2026-12-05).** bex-api answers what the save started: `deployId` for a service's `deploy` save (the release it rolled, or the deploy that waits behind one in flight) and `rebuild` save (its rebuild), `buildId` for a build source's `rebuild` save, on REST, GraphQL `patchServiceEnvironment` and MCP `patch_service_environment`. Neither comes back when nothing started: Save only, a suspended service, a refused rebuild. The editor then opens it as `JO` does, only while the owner is still on the page (`useOpenStarted`, as the Link control, w4/773), through `startedLocation`: `/services/<id>/deploys/<dep>` (a static site's under `/static`), a cron job's only after `Save, rebuild, and apply on next run`, `/build-sources/<id>/builds/<bld>` for a build source (bex's page for Render's `?build=`). Save only opens nothing, whatever comes back. The page moves once the editor has left Edit, so the unsaved-changes guard does not ask and no draft is kept for a sign-in.
- **Icons (w1/209, 2026-12-05).** Render's `Mt` draws an icon beside each menu choice by its id (`showIcons` defaults to true; `deploy` the `Deploy` icon, `deploy-no-build` `DeployNoBuild`, `no-deploy` `NoDeploy`, a clock), and none on the face, which shows the label alone (re-read in `VariablesActionButtons` on 2026-12-05). bex's save menu and its Link and Unlink menus draw one lucide icon per `DeployMode` through `DeployChoiceIcon`: `BUILD_AND_DEPLOY` a hammer (the dashboard's build icon), `DEPLOY_ONLY` a rocket (its deploy icon), `NO_DEPLOY` a clock, each `aria-hidden`, since the label names the choice. The faces keep bex's own icons. The Link and Unlink menus are now held inside the page's 16 px gutter as the save menu is: at 390 px, before this change, a cron job's Link and Unlink menus ran up to 128 px past the screen's edge in German, Spanish, Portuguese and Russian, and the icon took a web service's German Unlink menu 6 px past the gutter; after it, all 48 menus (three menus each for a repository-built web service and cron job, in eight languages, on the offline stub) fit, their longest choices wrapping to a second line.
- **The toast (w4/793, 2026-12-06).** A service's and a build source's save read as Render's `Rce`: `Updated environment variables for this <kind>.` (`secret files` when the save changed no variable, since bex saves both cards at once), then `Triggering a deploy.` or `Triggering a build.` when the choice names one and it started. A deploy or build bex-api refused keeps the save, leaves Edit and warns, until dismissed, `We weren't able to trigger a <deploy|build>. <reason>` beneath the title, with bex-api's reason, so any refusal with a public message gives one, not only Render's four GitHub ones. A refused rebuild bex-api gives no reason for reads the sentence alone. As on Render, no retry banner follows: before w4/793 a refused rebuild toasted a red error with the refusal alone and showed "Configuration saved; rollout incomplete" with Retry rollout, and a successful one read "Deploy triggered." or "Build triggered". The titles and the shared `toastChange` (`dashboard/src/features/services/lib/change-toast.ts`) are the link toasts' (w4/773, w4/777). Not matched yet: an environment group's save keeps bex's own words and its retry ([w4/801](../../.pm/w4/801.md)). The Link Environment Group control already builds its choices and default from the same `xt` and `St` (w4/m740), so it matches the save button.
- Code: `deploy-choices.ts` (`saveChoices`, `defaultSaveChoice`, `saveModeOf`, `groupDeploysOnChange`, `targetKind`), `change-toast.ts`, the editor's save bar and `UPDATED_TITLE` in `service-environment-editor.tsx`, `deploy-choice-icon.tsx`, `build-source-environment-tab.tsx`, and `lego/backend/internal/secrets/batch.go` (`PatchEnvironment`, `buildAfterSave`). Tests: `lib/__tests__/deploy-choices.test.ts`, `components/__tests__/service-environment-editor.test.tsx` § Render's save choices, § opens what a save started and § in Render's save toast, `env-groups-panel.test.tsx` § the Link control (each choice's icon), `env-group-editors.test.tsx` § save choices, `build-source-tabs.test.tsx`, and in Go `secrets/build_source_rebuild_test.go`, `secrets/save_started_test.go` and `api/build_source_rebuild_save_test.go`.

## OIDC recommendation (read 2026-12-03, w1/m701)

Read from Render's public dashboard bundle as served on 2026-12-03 (entry `index-cUtRrPdm.js`, 453 chunks), chunk `VariablesActionButtons`: the detection `Sn` and its helpers, the banner `kn`, the dismissal hook `On`, and the list (`yr`) that mounts it. The storage key is a constant of the `localStorage` chunk. Neither chunk imports a flag chunk, and [dashboard-operations.md § Flag gates](dashboard-operations.md#flag-gates) lists no flag for it, so every Render workspace has it, Hobby included, although Render's Managed OIDC needs Pro or higher. render.com/docs does not describe the banner; [render.com/docs/oidc](https://render.com/docs/oidc) is the page it links. [w1/m701](../../.pm/w1/blocked/m701/README.md) filed the rules from the 2026-11-26 bundle; this read found them unchanged, except that the AWS key-name pattern also takes a prefix (`(?:^|_)`), which the filing left out.

### Render's rule

- **Providers (`Qt`).** `openai`, `anthropic`, `aws`, `gcp`, named `OpenAI`, `Anthropic`, `AWS` and `Google Cloud` (`Tn`).
- **Key names (`yn`), all case-insensitive, checked in this order.** A key matching `(?:^|_)AZURE_` is no provider. Otherwise `(?:^|_)OPENAI(?:_[A-Z0-9]+)*_(?:KEY|TOKEN|SECRET)$` is OpenAI and `(?:^|_)(?:ANTHROPIC|CLAUDE)(?:_[A-Z0-9]+)*_(?:KEY|TOKEN|SECRET)$` Anthropic, each unless the key also matches `(?:^|_)ADMIN(?:_|$)`; `(?:^|_)AWS_(?:ACCESS_KEY_ID|SECRET_ACCESS_KEY)$` is AWS; `(?:^|_)(?:GCP|GOOGLE|GCLOUD)(?:_[A-Z0-9]+)*_(?:CREDENTIALS|SERVICE_ACCOUNT|SERVICE_ACCOUNT_KEY|SA_KEY)(?:_JSON)?$` is Google Cloud.
- **Values (`vn`), case-sensitive, trimmed, checked in this order.** `^sk-(?:admin-|ant-admin)` is another provider; `^sk-ant-[a-z]+\d{2}-[\w-]{20,}$` is Anthropic; `^sk-(?:(?:proj|svcacct)-)?[\w-]*T3BlbkFJ[\w-]*$` is OpenAI; `^AKIA[0-9A-Z]{16}$` is AWS; `^ASIA[0-9A-Z]{16}$` is another provider; a value matching both `"type"\s*:\s*"service_account"` and `"private_key"\s*:` is Google Cloud; `^(?:sk-or-|gsk_)` (OpenRouter, Groq) is another provider.
- **A variable (`bn`).** Its value's class wins: another provider's value is no provider whatever the key says, a provider's value is that provider, and a value matching nothing (or a saved value the editor has not loaded, which is `null`) leaves the key name to decide.
- **A secret file (`xn`).** Google Cloud when its contents are a service account's JSON key, or its name matches `(?:service[-_]?account|gcp|gcloud).*\.json$` (case-insensitive). The variable rules do not apply to files.
- **A card (`Sn`).** Every row that is not deleted is judged, and each provider found is listed once, in the order found. A key matching `(?:^|_)AWS_SESSION_TOKEN$` or a value matching `^ASIA[0-9A-Z]{16}$` anywhere in the card drops AWS: the card already holds temporary credentials.
- **The banner (`kn`).** A stacked, informative, dismissible notification with Render's OIDC icon, title "Use OIDC for more secure authentication" and text "You're using long-lived {providers} {API keys|keys}. For better security, we recommend switching to Render-managed OIDC to use short-lived credentials that rotate automatically." The names are joined as "A and B" or "A, B, and C" (`En`), and the text says "API keys" only when every provider listed is OpenAI or Anthropic. One inline link per provider opens `https://render.com/docs/oidc#{openai|anthropic|aws|gcp}-setup` in a new tab, reading "Set up OIDC" when there is one provider and "Set up {name}" when there are several.
- **Dismissal (`On`).** Dismiss adds every provider listed to a JSON list in `localStorage` under `render-oidc-recommendation-dismissed`, and dispatches a `storage` event so the page's other banners hide at once; other tabs hear the browser's own event. Anything stored there that is not a list of the four ids reads as none. While any provider found is not dismissed, the banner lists every provider found, dismissed ones included. The key is among those Render keeps when it clears storage at sign-out.
- **Where.** The list draws the banner under its rows (after the 10-row Show more control, with `mt-6`), in each card separately: a service's Environment Variables and Secret Files, an environment group's page, and the read-only tables of each environment group linked on a service's page. In read mode it judges keys alone, plus any value the member revealed. Only the service page's editable cards pass `isStatic`, which turns it off on a static site; the read-only cards (a member who may not change the values, the linked groups' tables) pass nothing, so there a static site can show it. The build source page passes `isStatic` false.
- **Analytics.** It sends `OIDC Recommendation Viewed` with the providers listed, `OIDC Recommendation Dismissed` and `OIDC Recommendation Link Clicked`. bex does not copy them.

### What bex does (w1/m701)

- **Detection.** Render's rules, pattern for pattern and in Render's order (`dashboard/src/features/services/lib/oidc-recommendation.ts`, `detectOidcProviders`). It runs in the browser on what the editor already holds: key and file names, a value the member typed, pasted or revealed. No value, and nothing read from one, is sent to bex-api, logged or counted; the dismissal stores only provider ids.
- **Which providers.** Only those bex-api enables, from the GraphQL field `managedOidcRecommendedProviders` (a bex extension, GraphQL only, with no argument): none on an install without the Managed OIDC issuer, and otherwise a fixed list in `lego/backend/internal/managedoidc/recommend.go` that holds a provider only once its delivery has been accepted live by the real provider and bex's setup page has its section. The list is empty until w1/m701 t007 widens it, so until then no workspace sees the banner. The editor asks once, whatever its cards hold, in the same batched request as the cards' own reads, and the cards keep their loading frame until it answers, so the banner arrives with the rows.
- **The banner.** Render's title, text and link labels in eight languages, with bex for Render ("bex-managed OIDC") and the names joined by `Intl.ListFormat` in the viewer's language. Each link opens `https://bex.co/docs/platform/oidc#{openai|anthropic|aws|gcp}-setup`, the page w1/m701 t006 publishes, in a new tab. It sits under the card's rows, as Render's does, after the row-level External URL warnings (w1/m699), so the two never share a row. It only points the way: it never changes, copies or moves a variable, and dismissing it starts no edit and saves nothing.
- **Dismissal.** As Render's, under `bex-oidc-recommendation-dismissed`: per provider, in this browser, heard by every tab, and back with every provider found once one not yet dismissed appears. Blocked storage still shows the banner, and a dismissal it refuses holds for the page's life.
- **Where.** A service's Environment Variables and Secret Files cards, an environment group's page, and each environment group linked on a service's Environment page ([w1/212](../../.pm/w1/done/212.md)). The Linked Environment Groups card lists a group's keys and file names as badges, not Render's read-only tables, so under a linked group's badges it judges the variable names and the file names apart, by name alone (the card loads no value), and draws one banner for each, the variables' first, as Render draws one under each table; a group only available to link gets none. On a static site the linked groups show it, and its own cards show it only to a member whose role may not change the values (a confirmed denial, not a role still being checked), as Render's read-only cards do; its editable cards leave it off, as Render's pass `isStatic`. Not before the service's kind is known, and not on a build source's Environment tab or its linked groups: a build source's builds get no OIDC token ([ADR116 D12](../ADR116-managed-oidc.md#d12--build-time-w2m480)), so there is nothing to switch to. The linked groups card waits for the enabled providers with its groups, as the editor's cards do, so a banner never pushes the card down after it drew; its loading frame reserves no banner, since none shows while bex-api enables no provider.
- **Not matched.** Render's three analytics events are not sent: bex sends nothing about a card's contents.
- Code: `lib/oidc-recommendation.ts`, `hooks/use-oidc-recommendation.ts`, `components/oidc-recommendation.tsx`, the editor's `EnvironmentSection` (`after`) and the linked groups card's `EnvGroupItem` (`components/env-groups-panel.tsx`), under `dashboard/src/features/services/`. Tests: `lib/__tests__/oidc-recommendation.test.ts` (Render's patterns, made-up values from `oidc-fakes.ts`), `components/__tests__/oidc-recommendation.test.tsx`, `components/__tests__/service-environment-oidc.test.tsx` (a static site's cards for a Viewer and for an editor), `components/__tests__/env-groups-panel-oidc.test.tsx` (linked groups, a static site's, a disabled provider, the two tables, the loading frame), `hooks/__tests__/use-oidc-recommendation.test.tsx` (the one argument-free read, and nothing sent when a key is typed), the environment group's and build source's editor tests, and in Go `managedoidc/recommend_test.go` and `apps/managed_oidc_recommend_graphql_test.go`.

## Explicit exclusion

Render now exposes `Datastore URL`, an inline picker that inserts a managed datastore connection string. `.pm/DO_NOT_DO.md` explicitly forbids building that dashboard picker and records the copy/paste or Blueprint alternatives. The live drift is documented here, but w5/m44 excludes it unless the anti-goal is intentionally reopened.
