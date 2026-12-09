# w6 · m865 — A sandbox group's brokered credentials have Render's own Credentials page: its URL and sidebar link, the New Traffic Rule steps with provider presets, version history and restore

**Worker:** worker6 **Goal:** a sandbox group's brokered credentials live on their own Credentials page, as on Render: Render's `/sandbox-group/<id>/credentials` link opens it, the group's sidebar lists it where Render's does, and adding, editing, disabling, versioning and restoring a rule read and behave as Render's page does, for every workspace. **Status:** blocked (t001–t009 done, shipped in `96bf58e66c`; t010 waits for a production pin that carries it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's Credentials page from its dashboard bundle — **DONE** | 45m | — |
| [t002](done/t002.md) | A group's Credentials route, Render's `/sandbox-group/<id>/credentials` alias and the sidebar link — **DONE** | 45m | t001 |
| [t003](done/t003.md) | The Credentials page: header, rule table, row menu and the 25-rule limit, off the Settings page if Render moved it — **DONE** | 1h | t002 |
| [t004](done/t004.md) | The New Traffic Rule steps with Render's provider presets — **DONE** | 1h30m | t003 |
| [t005](done/t005.md) | Version history and restore with Render's copy — **DONE** | 45m | t003 |
| [t006](done/t006.md) | Eight locales, the page skeleton and the ledger rows — **DONE** | 45m | t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 45m | t007, t008 |
| [t010](t010.md) | Closeout: walk the page on production | 45m | t009 |

## Definition of done

- On production, in a disposable sandbox group of a bex fixture workspace, opening `/sandbox-group/<id>/credentials` (Render's URL) and the sidebar's Credentials link both land on the group's Credentials page, not on Sandboxes.
- An Admin adds a rule through **New Traffic Rule** from the Anthropic preset (domain, header and `${SECRET}` template prefilled) and from Custom; a Developer can change a rule's configuration (injection, methods, paths, enabled) but not its domain or secret, and cannot add or delete one, as ADR122's role split says.
- Version history lists a rule's versions, and restoring one ("Restore version N?") makes it current; with 25 rules, **Add rule** is disabled with Render's reason.
- The page reads correctly at 1440 px and 390 px, in all eight locales, with a skeleton while loading; Settings no longer carries the panel if Render's Settings does not.
- `docs/render-artifacts/sandbox-groups.md` records Render's page, and `docs/render-artifacts/dashboard-routes.md` and `docs/render-artifacts/dashboard-operations.md` mark the route and the flag `matched` with this milestone as owner. The disposable group is deleted afterwards.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-12-08, item 2, filed by `/pmx them to w6` at `origin/main` `9a167c1a06`. Render's dashboard bundle of 2026-12-07 (entry `index-oEQgs4-r.js`, read without sign-in by `scripts/render-dashboard-ops.sh`) added the route `/sandbox-group/:param/credentials` with a sidebar link ahead of Snapshots, behind flag `sandbox_brokered_credentials`; the page "Credential Brokering" with **Add rule** disabled at 25 rules; a **New Traffic Rule** flow with ChatGPT, Google, Anthropic and Custom presets and the steps Basics → Traffic Matching → Credential Injection → Summary (Header, Basic auth, Cookie and Query parameter injection); a row menu of Version history, Edit credential and Delete credential; and "Restore version N?". bex has brokered credentials' API and roles at parity ([ADR122](../../../../docs/ADR122-sandbox-credential-brokering.md), verified on production by w2/m536) but only a panel on the group's Settings page (`dashboard/src/features/sandbox-groups/components/sandbox-group-credentials-panel.tsx`), and `dashboard-routes.md`'s `/sandbox-group/:param/*` row sends Render's credentials URL to Sandboxes.
- **Relation to w1/276:** [w1/276](../../../w1/276.md) owns the ledger rows for the bundle's ten 2026-12-07 entries and asks that "any gap has its own item"; this milestone is that item for the page, the route and the flag. w1/276's rows for the seven credential operations and the flag name m865 as their owner; the operations' naming against bex's GraphQL (`SandboxGroupCredentials`, `CreateSandboxGroupCredential`, …) stays w1/276's to record.
- **Recommendation, not a user decision** (ADR008 Render parity first, and the precedent of `docs/render-artifacts/dashboard-operations.md`'s `sandboxes` and `sandbox_builds` rows, where a documented feature behind Render's staged-rollout flag is built for every workspace while the undocumented `sandbox_shell` is not): the page ships for every workspace, because Render documents brokered credentials in its public OpenAPI (`/v1/sandbox-groups/{id}/credentials`, versions, restore) and its api-keys scope table. Recording the page `flagged` until Render lifts the flag remains the user's alternative.
- **Goal linkage:** ADR008 Render parity first; [ADR018 § Render operation omissions](../../../../docs/ADR018/render-operation-omissions.md) ("Render sandbox groups and snapshots" row, dashboard pages) and ADR122.
- **Expected outcome:** a user following Render's docs or a Render link reaches a Credentials page that looks and behaves like Render's, and the dashboard-ops job's credential entries are matched rather than gaps.
- **Why now:** Render shipped the page on 2026-12-07 and w1/276 needs an owner for it before it can close; today Render's link lands on the wrong page.
- **Render parity task included:** this milestone changes the dashboard (a new route, sidebar entry and flows) and must stay consistent with the REST/GraphQL/MCP credential surfaces.

## Progress (2026-12-09, `/loopx w6`)

- **t001:** Render's page is recorded in [sandbox-groups.md § Credentials](../../../../docs/render-artifacts/sandbox-groups.md#credentials-bundle-read-2026-12-09-w6m865), read on 2026-12-09 from entry `index-x-HV1IxE.js` (the strings match the 2026-12-07 entry `index-oEQgs4-r.js` the proposal saw). Render's Settings page holds General and Delete only, and its sidebar is Sandboxes and Settings, then Credentials, Snapshots and Images under Manage.
- **t002–t006:** `/sandbox-groups/<id>/credentials` (`routes/sandbox-groups_.$sandboxGroupId.credentials.tsx`, `SandboxGroupCredentialsPage`), Render's `/sandbox-group/<id>/credentials` alias, the sidebar in Render's order, the New Traffic Rule dialog with the four presets (`traffic-rule-dialog.tsx`, `credential-presets.ts`), version history as a sheet with "Restore version N?" (`credential-history-sheet.tsx`), Settings without the panel, the page skeleton sized by `credentialCount`, all strings in eight languages, and the route (`matched`) and flag (`sandbox_brokered_credentials`, `flagged`, owner w6/m865) rows. The seven operations' rows stay [w1/276](../../../w1/276.md)'s. The groups list's Credentials button now opens the page.
- **t007 (parity):** the page calls the same `sandbox.Service` verbs as REST and MCP, so fields, the 25 cap, the role split and the server's messages agree. Drift filed: [w6/253](../../253.md) (bex-api refuses an empty secret value, which Render allows; the dashboard leaves out Render's "An empty value is allowed." until it lands), [w6/254](../../254.md) (Render names the images page "Images"), and [w6/255](../../255.md) (eleven new entries and one flag gone in Render's 2026-12-09 bundle, beyond w1/276's). The dashboard refuses `*` and `**` paths as Render's dashboard does, though both APIs accept them.
- **t008:** `/simplify` ran; the old panel, its form dialog, its skeleton and `credential-validation.ts` are deleted, and knip is clean.
- **t009:** `credentials-page.test.tsx` (26 cases), the hook, alias, sidebar and Settings tests; each listed behavior's test failed when the behavior was reverted (alias case, sidebar order, the 25 cap, a preset value, Developer gating of the domain, restore gating and refresh, the paths check, the skeleton's row count).

**Parked 2026-12-09:** t010 walks the page on production, which needs a platform pin carrying `96bf58e66c` (the newest pin on `origin/main` predates it). `/loopx` resumes the milestone when `python3 scripts/loopx-guard.py board w6` lists it under `blocked.ready`.
