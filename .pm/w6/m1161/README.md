# w6 · m1161 — A sandbox group's Credentials page and its rule dialog draw Render's page of 2026-12-22

**Worker:** worker6 **Goal:** a bex user opening a sandbox group's Credentials page sees the page Render's dashboard draws since its bundle of 2026-12-22: Add rule in the page header, no Manage secrets, saves, restores and deletes said in toasts, Render's row, its six-preset rule dialog with wildcard paths and its Summary, and Render's version history rows. § Credentials in `docs/render-artifacts/sandbox-groups.md` records that page. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Re-read Render's Credentials chunk and rewrite § Credentials from it | 45m | — |
| [t002](t002.md) | The page: header, Rules, toasts, Render's row, no Manage secrets | 1h | t001 |
| [t003](t003.md) | The rule dialog: six presets, step titles, wildcard paths, Values and Summary | 1h30m | t001 |
| [t004](t004.md) | Version history's rows read Render's labels | 20m | t001 |
| [t005](t005.md) | Render parity | 30m | t002, t003, t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, about 5h15m**.

## Definition of done

- [docs/render-artifacts/sandbox-groups.md § Credentials](../../../docs/render-artifacts/sandbox-groups.md#credentials-bundle-read-2026-12-09-w6m865) records the page from Render's bundle of 2026-12-22 or later, with the bundle's entry and chunk names, and its "What bex does" table names each difference bex keeps (provider tiles, the typed delete phrase, skeletons, docs links) and the preset bex offers in place of Render's own API.
- In all eight languages, `dashboard/src/features/sandbox-group-pages/components/credentials-page.tsx`, `dashboard/src/features/sandbox-groups/components/traffic-rule-dialog.tsx` and `credential-history-sheet.tsx` draw what that record says, and the strings Render retired (Manage secrets, its Credentials dialog, Add Credential, Advanced, New Traffic Rule, "Create Rule", "Host Name", "One exact absolute path per line…") are gone from the code and the locales.
- `credentials-page.test.tsx` asserts the new strings, the success toasts for a save, a restore and a delete, the error toast of a failed delete, the delete confirmation by the credential id, a rule saved with `*` and `**` paths and a path Render's check still refuses, and an edit that sends only the fields it changed.
- `yarn lint && yarn test` in `dashboard/` pass.

## Render's page of 2026-12-22, as the promoting worker read it

Read on 2026-12-23 from entry `index-DNaoEKxd.js` (517 chunks), chunk `index-C1TLYQNg.js`, the code from `RI=()=>Jt(\`sandbox_brokered_credentials\`)` to the loading frame `hL` (about offsets 790000 to 817000). The delete confirmation is `ConfirmDeleteModal-jsCjonph.js`. t001 re-reads it; this list is where to look, not the record.

- **The page.** A page header (`j3`) titled "Credential Brokering", description "Keep secrets safe. Credential brokering adds credentials to matching outbound requests from every sandbox in this group, so your sandbox code never sees them.", and beside it **View docs** (to `/sandboxes-brokered-credentials`) and **Add rule** (primary, no icon). Add rule shows once the access read has loaded without error and the caller may view and update configuration; it is disabled at 25 rules. The body: a `Rules` heading (`h2`), at 25 the notice "This group has reached the limit of 25 rules.", then the list, the empty card or the errors (unchanged). **Manage secrets**, its "Credentials" dialog and **Add Credential** are gone.
- **Toasts.** A save, a restore and a delete close what is open, toast "Credential saved.", "Credential version restored." or "Credential deleted." (`appearance: success`, `autoDismiss`) and read the list again. A failed delete toasts the server's 400/409 message or "Could not delete the credential. Try again." (`appearance: error`) and leaves the confirmation open. Nothing is said in the page.
- **Delete.** `ConfirmDeleteModal` with `sudoCommand` = the credential id: title "Delete credential?", the description "Matching requests will no longer receive this credential. Its retained versions will also be deleted.", "Type `<id>` below to confirm.", and the button labelled with the title, disabled until the typed text equals the id.
- **A row.** The provider tile, then on one wrapping line the id (`type-label-01`), the domain (`type-body-01`, secondary) and the **Disabled** badge; under it `<methods or "All methods"> · <paths or "All paths">` in helper text, no longer mono. No two-column layout. The menu is unchanged.
- **Presets.** Six, in this order, each with a `keys` link: Render API (`api.render.com`, `Authorization`, `Bearer ${SECRET}`, "Render account settings" → the account settings' `#api-keys`), ChatGPT ("OpenAI dashboard", `https://platform.openai.com/api-keys`), Google ("Google AI Studio", `https://aistudio.google.com/app/apikey`), Anthropic ("Claude Console", `https://platform.claude.com/settings/keys`), GitHub (`api.github.com`, `Authorization`, `Bearer ${SECRET}`, "GitHub token settings", `https://github.com/settings/tokens`), Custom (no link). Choosing one fills id (empty for Custom), domain, header name and template, and opens Basics.
- **The dialog's header** is the step's: "New rule" / "What kind of credential is this?" on the presets; on a new rule's Basics "Set up <preset>" (Custom: "Set up credential") with "Go to the <keys link> and create an API key. Share it here." when the preset has a link, else "Name your credential and add its secret value."; then "Traffic Matching", "Credential Injection", "Summary" with their sentences. Editing has no "Edit <id>" title: the header is the current step's name and sentence.
- **Basics.** Credential ID, Replace secret value (editing, manage secrets), Secret value. The **Enabled** checkbox is gone: a new rule is created enabled, and only the edit panel's switch turns it off.
- **Traffic Matching.** "Host name" (was "Host Name"), its two helper sentences unchanged; an `h3` "Additional conditions"; HTTP methods unchanged; **Paths** with "One path per line. Leave blank to allow all paths." and a **Path examples** toggletip: "A path can use wildcards to match one or more segments of the request path.", a Path / Description table (`/user` "Matches requests to exactly the path /user.", `/users/*/repos` "Matches requests with exactly one segment between /users and /repos (e.g., /users/example/repos).", `/users/**/repos` "Matches requests with one or more segments between /users and /repos."), and View docs to `#credential-matching`. Each line must match `^\/(?!\/)SEG(?:\/SEG)*$` with `SEG = (?:\*\*?|[^/?*\\\r\n#%]*)`, else "Use paths starting with /, with wildcards to match one or more segments of the request path" (no full stop). An edit whose paths are unchanged passes.
- **Credential Injection.** A fieldset legend "Values", "Use ${SECRET} where the secret goes, for example Bearer ${SECRET}.", then one row: the Injection type select, the name field and the Value template field, all with hidden labels (the name's placeholder is "Header name", "Cookie name" or "Query parameter name"; the template's `${SECRET}`), the template spanning two columns for Basic auth. **Advanced** is gone. "Current secret value" when editing without a replacement.
- **Summary.** Three bordered sections, each with an **Edit** button: "Requests matching" (Host name; Edit labelled "Edit requests matching"), "Additional conditions" (Methods, Paths; "Edit additional conditions"), "Values" (a row labelled with the injection type: `<name>: <template>` for a header, `<name>=<template>` for a cookie or query parameter, the template for Basic auth; "Edit values"). No Basics section. The button is **Create rule**.
- **Edit.** The side panel shows the rule's domain where it showed the id. Save sends only the fields that changed (`enabled`, `methods`, `paths`, `injection`, and for a caller who manages secrets `domain` and a replaced `value`), and closes without a request when none did.
- **Version history.** Rows Host name, Methods, Paths, Injection (type · name) and Value template (mono), where they were Domain, Request rules, Injection and Template. The rest is unchanged.
- **Unchanged:** the route and flag, the sidebar, the access read and its fallback sentences, the empty card, the loading frame, the row's menu, the Discard dialog, Restore's dialog, the error messages of a save and a restore.

## Source + Goal linkage

- **Source:** inbox note [w6/343](../done/343.md), filed by the w6/332 worker on 2026-12-22, promoted on 2026-12-23 by `/loopx w6` after the bundle read above showed more than its list: two new presets with key links, the dialog's header per step, Basics without Enabled, the Summary's new sections, edits sending only what changed and the history's new labels.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)): bex's sandbox group pages follow Render's ([w6/m865](../done/m865/README.md)).
- **Expected outcome:** the Credentials page, its dialogs and its record match Render's page of 2026-12-22, with bex's recorded differences kept.
- **Why now:** w6/332 changed who may add a rule on the same page, and the record already says the rest is stale. No API change is needed: bex-api takes `*` and `**` path segments (`lego/backend/internal/sandbox/credentials_validate.go`, `NormalizeCredentialPaths`) and the broker matches them (`lego/backend/internal/sshgateway/sandboxbroker/match.go`), and `updateSandboxGroupCredential` takes a partial patch. Render parity is included: the change is a dashboard surface.
