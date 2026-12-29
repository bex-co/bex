# Account Settings ▸ Appearance — Render's dashboard bundle, 2026-11-20

## Sources

Read without signing in, on 2026-11-20, from Render's public dashboard bundle (`https://dashboard.render.com/` → `assets/index-bOVEr6Yr.js`) and the chunks it imports, for w3-routine/m531. The hashes change with every Render deploy, so find the chunks by the strings quoted below:

- `UserSettings-BJ_9xILH.js` (loaded through `AsyncComponents-BcVUJzxn.js`): the account settings page and its **Appearance** block. w3-routine/m528 read the same component as `UserSettings-3jrn6Tc2.js`.
- `RowInput-1UX5LqZi.js`: the editable row the two theme choices use.
- `Button-C53p1QQg.js`: the theme provider (`currentThemeSettingOptions`, `effectiveLogViewerTheme`), the `Theme` wrapper, and the tooltip theme.
- `theme-utils-BCizDnCG.js`: the two enums and the mapping between a setting, a theme and its high-contrast twin.
- `user-DPFug-8R.js`: the GraphQL documents. `updateThemeSetting-BxAhuW7U.js`: the account menu's writer.
- `localStorage-CPWZs5nN.js`: the browser copy.
- `Logs-kRP_JevQ.js`, `Dropdown-D1gIrxMU.js`, `OverflowMenuItem-BCKAanA3.js`: how the log explorer, its dropdowns and its menus take a theme.
- Re-read on 2026-11-25 for w3-routine/097: `RowInput-vO6wbvrA.js`, `UserSettings-ZjtY3qzf.js` and `useUnsavedChangesWarning-DVhBkOwh.js`, whose provider `index-BPMVVQol.js` mounts at the app's root.
- Re-read on 2026-11-27 for w3-routine/118 from `index-D5V4ZgbE.js`: `useUnsavedChangesWarning-CWnYFoGn.js` and `RowInput-TR9ESeRp.js`. A `RowInput` registers under its label while `editing && isDirty && !isSubmitting`. The provider holds a client navigation only when the `pathname` changes, names the registered fields `the A field`, `the A and B fields` or `the A, B, and C fields` in bold, and goes on by itself when a held navigation's rows have all unregistered. **Keep editing** and the modal's close reset the blocker and focus the first registered field (`document.getElementById(id)`); **Discard** (`kind: critical`) proceeds. `beforeunload` is prevented while any field is registered.
- Read on 2026-12-22 for w39/m4 from `index-DNaoEKxd.js` (every chunk it names, about 1,030): which fields call `useUnsavedChangesWarning`. Only `RowInput`, `FieldWithLabel` and the entry chunk do; the table is [Which fields ask before they are left](#which-fields-ask-before-they-are-left).

## Render's behaviour

### The account's two settings

- **GraphQL.** `fragment userFields on User { id … themeSetting logThemeSetting … }` is read by `query user { user { ...userFields } }`. The writes are `mutation updateUserThemeSetting($id: String!, $themeSetting: ThemeSetting!) { updateUserThemeSetting(id: $id, themeSetting: $themeSetting) { id themeSetting } }` and `mutation updateUserLogThemeSetting($id: String!, $logThemeSetting: LogThemeSetting!) { updateUserLogThemeSetting(id: $id, logThemeSetting: $logThemeSetting) { id logThemeSetting } }`. High contrast has no field of its own.
- **`ThemeSetting`**: `SYSTEM`, `LIGHT`, `DARK`, `LIGHT_HIGH_CONTRAST`, `DARK_HIGH_CONTRAST`, `SYSTEM_HIGH_CONTRAST`.
- **`LogThemeSetting`**: `MATCH_APP`, `ALWAYS_DARK`, `ALWAYS_LIGHT`.
- **Defaults.** The signed-in shell reads `user.themeSetting ?? SYSTEM` and `user.logThemeSetting ?? MATCH_APP`, and Appearance's Log Explorer Theme starts at `user.logThemeSetting ?? MATCH_APP`.
- **Render's public REST API and MCP server have no theme operation.** The settings live only on the dashboard's GraphQL.

### Appearance, in order

The account settings list Profile, **Appearance**, Account Security, Stripe, CLI Tokens, API Keys, Connections, SSH Public Keys, PR Requests and Delete Account. Appearance is a block titled **Appearance** with three rows:

1. **Dashboard Theme**: an editable row (`RowInput`: the label, the current value and a ghost **Edit** button; editing shows a select with **Cancel** and **Save changes**, which reads **Saving** while it sends). The options are **System (Default)**, **Light** and **Dark**: the provider's six options filtered to the three high-contrast twins while High Contrast Mode is on and to the three bases while it is off, each twin labelled like its base (`System`, `Light`, `Dark`), the system option suffixed **(Default)**. Changing the select previews the theme on the page at once; Cancel, or leaving the page without saving, puts the stored theme back. Save sends `updateUserThemeSetting` and then commits the value the server returns to the provider and the cached user.
2. **Log Explorer Theme**: the same editable row with **Match Dashboard (Default)** (`MATCH_APP`), **Light** (`ALWAYS_LIGHT`) and **Dark** (`ALWAYS_DARK`). Save sends `updateUserLogThemeSetting` and stores the returned value on the cached user.
3. **High Contrast Mode**: a row headed **High Contrast Mode** with the description _"Increase the visibility of interactive elements."_ and a toggle labelled **Enabled** or **Disabled** after its state. Turning it on writes the current setting's twin, off writes its base, both through the account menu's writer (`updateUserThemeSetting`). The toggle is disabled while the Dashboard Theme row is being edited, and while it is off on a theme with no twin (`currentThemeSupportsHighContrast` is false; every theme Render offers has one).

The two theme rows in detail (w3-routine/097): before Edit, a row's select shows the saved value read-only, and the ghost **Edit** (a pencil and the word) sits under it on the right. Edit opens the select and puts a secondary **Cancel** and a primary **Save changes** in Edit's place. Save changes is off until the pick differs from the saved value, and reads **Saving**, spinning, while the account answers; Cancel is off meanwhile. A save that fails keeps the row open. While a row is open with an unsaved pick, the root provider blocks a navigation to another path with **Discard unsaved changes?** (_"You've edited the … field but haven't saved your changes. If you leave now, your changes will be lost."_, **Keep editing** and **Discard**), and a reload gets the browser's `beforeunload` prompt.

### Which fields ask before they are left

Render's root provider asks only about a field that registers itself (`useUnsavedChangesWarning`), and it registers while it is being edited, differs from the saved value and is not saving. bex guards the same fields (w39/m4), pinned by `dashboard/src/common/providers/__tests__/unsaved-fields.test.tsx`. "Chunk" is where Render registers the field.

| Field | Render | bex | Render's evidence, and how bex differs |
| --- | --- | --- | --- |
| Webhook Name | asks | asks | entry, `RowInput` |
| Webhook Endpoint URL | asks | asks | entry, `RowInput` |
| Webhook Subscribed Events | no | no | entry: a plain row with a picker, which registers nothing |
| Build source Name, Branch | asks | asks | entry |
| Build source Build Command, Dockerfile Path, Docker Build Context Directory, Root Directory | asks | asks | entry: `unsavedChanges:{id,label,dirty}` with ids `buildCommand`, `dockerfilePath`, `baseDir`, `artifactSourceRootDir` |
| Build source Registry Credential (Docker build) | asks | asks | entry, id `artifactSourceRegistryCredentialId` |
| Build source Build Filters | asks | asks | `FieldWithLabel`, id `build_filters`, the service's component |
| Build source repository, runtime, image and the image's credential | no | no | Render edits them in dialogs that register nothing; bex has them on the same form |
| Service Registry Credential | asks | asks since w39/m4 | entry, id `registryCredentialId` |
| Service Build Filters | asks | asks since w39/m4 | `FieldWithLabel`, id `build_filters` |
| Service Name, Branch, Root Directory, commands, Dockerfile Path, Publish Directory | asks | asked already | bex's `EditableFieldRow` registers |
| Workspace name | asks | asks since w39/m4 | `WorkspaceSettings`, `RowInput` |
| Workspace email | asks | asks since w39/m6 | `WorkspaceSettings`, `RowInput` |
| Organization name | asks | asks since w39/m4 | `Settings`, `RowInput` |
| Billing email | asks | asks since w39/m4 | `Billing`, `RowInput`. bex edits it in a dialog, so only leaving with it open (the browser's Back) asks |
| Autoscaling, manual scaling | no | no | not among the hook's callers |
| Project and environment Name, Cross-Environment cards | no | no | entry passes `unsavedChanges: void 0` for Project Name; the environment's cards register nothing |
| Billing info dialog | no | no | not among the hook's callers |
| New service, new Blueprint | no | no | the new-service `RowInput`s are `inputOnly`, which registers nothing |
| New and edited automation | no counterpart found | no | — |

Before w39/m4 none of the rows marked "since w39/m4", nor the webhook and build source settings, asked in bex: none called the hook, directly or through a wrapper. Since w22/162 the workspace name and email, the organization name and a webhook's Name and Endpoint URL are `RowInput`s as on Render: the saved value, read-only until **Edit**, then **Cancel** and **Save changes**, and the field registers only while it is open and differs. A closed row always shows the saved value, so a page left open never offers to write an old one back. The build source settings stay always open, with no **Edit** step, so a field there registers as soon as its value differs. Deleting the webhook, build source, service or workspace that an edited field belongs to leaves without asking.

### High Contrast's twins

- A setting is a twin when it ends in `_HIGH_CONTRAST`; `highContrastThemeEnabled` is exactly that.
- A setting resolves to a theme: `SYSTEM` to the system preference (`light` or `dark`), `SYSTEM_HIGH_CONTRAST` to the preference plus `_high_contrast`, any other setting to its lowercase (`DARK_HIGH_CONTRAST` → `dark_high_contrast`). The `<html>` element's class is `theme <theme>`.
- **On** (`currentHighContrastThemeSetting`): `SYSTEM` → `SYSTEM_HIGH_CONTRAST`; `LIGHT` → `LIGHT_HIGH_CONTRAST`; `DARK` → `DARK_HIGH_CONTRAST`.
- **Off** (`currentNonHighContrastThemeSetting`): `SYSTEM_HIGH_CONTRAST` → `SYSTEM`; `LIGHT_HIGH_CONTRAST` → `LIGHT`; `DARK_HIGH_CONTRAST` → `DARK`.
- Picking System, Light or Dark while the mode is on picks among the twins, so the mode survives a theme change. The account menu offers the same filtered three.

### Log Explorer Theme

- `effectiveLogViewerTheme` is nothing for `MATCH_APP`, so the explorer follows the dashboard. For `ALWAYS_DARK` it is `dark`, and for `ALWAYS_LIGHT` it is `light`, each as its `_high_contrast` twin while High Contrast Mode is on.
- The explorer is wrapped in Render's `Theme` component: a `<div class="theme <theme>">` that also provides the theme to everything inside it through a React context (`Theme`'s value falls back to the enclosing one when it gets none).
- **Menus, dropdowns and tooltips opened inside a themed explorer follow the explorer's theme, not the dashboard's.** Each floating panel reads the nearest theme from that context and puts `theme <theme>` on its own portalled element (`Dropdown`: `className: ["theme", nearestTheme]`; the overflow menu the same; the default tooltip takes the nearest theme's light or dark classification).

### The browser copy and other tabs

- `localStorage["render-user-settings"]` holds a JSON copy, `{themeSetting, logThemeSetting}`, and `localStorage["render-last-known-theme-preference"]` the bare theme setting. Signed-out pages (sign-in, sign-up) read that copy, falling back to `SYSTEM` and `MATCH_APP`.
- The provider listens to `storage` events on `render-user-settings`. When another tab writes it, the provider applies the new `themeSetting` and `logThemeSetting`, so every open tab follows a change.
- The provider sets `<meta name="theme-color">` from the current theme's page colour.

## What bex had before w3-routine/m531

- Appearance (w3-routine/m528, `dashboard/src/features/auth/pages/settings-page/appearance-card.tsx`) held only Dashboard Theme (System (Default), Light, Dark), an instant select with no Edit, Cancel or Save step.
- The theme was kept in the browser (`localStorage["vite-ui-theme"]` and a cookie of the same name), read by the pre-paint script `theme-script.js.txt`; `?theme=light|dark` won over it. The account menu's theme submenu set the same value. Nothing was stored on the account, and bex-api had no `user` query.
- There was no high-contrast token set, no Log Explorer Theme, and no way to force one explorer into a theme other than the page's: the stylesheet's dark variant was `&:is(.dark *)`, so a light subtree inside a dark page still matched it.

## What bex has since w3-routine/m531

All three settings, stored on the account in Render's enums and served by Render's GraphQL documents, with a REST extension; the account's settings follow it to every browser, High Contrast Mode is a token twin of each theme, and Log Explorer Theme reaches every explorer and what it opens. Since w3-routine/097 the two themes are Render's Edit, Cancel and Save changes rows, Dashboard Theme previewing each pick until it is saved, and since w3-routine/098 `<meta name="theme-color">` carries the shown theme's page colour (`--background`), set before the first paint. The behaviour and what is still built differently are recorded in [ADR018](../ADR018-render-parity.md)'s Identity section, row _Account Appearance_.
