# w6 · m865 — A sandbox group's brokered credentials have Render's own Credentials page: its URL and sidebar link, the New Traffic Rule steps with provider presets, version history and restore

**Worker:** worker6 **Goal:** a sandbox group's brokered credentials live on their own Credentials page, as on Render: Render's `/sandbox-group/<id>/credentials` link opens it, the group's sidebar lists it where Render's does, and adding, editing, disabling, versioning and restoring a rule read and behave as Render's page does, for every workspace. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Record Render's Credentials page from its dashboard bundle | 45m | — |
| [t002](t002.md) | A group's Credentials route, Render's `/sandbox-group/<id>/credentials` alias and the sidebar link | 45m | t001 |
| [t003](t003.md) | The Credentials page: header, rule table, row menu and the 25-rule limit, off the Settings page if Render moved it | 1h | t002 |
| [t004](t004.md) | The New Traffic Rule steps with Render's provider presets | 1h30m | t003 |
| [t005](t005.md) | Version history and restore with Render's copy | 45m | t003 |
| [t006](t006.md) | Eight locales, the page skeleton and the ledger rows | 45m | t004, t005 |
| [t007](t007.md) | Render parity | 30m | t006 |
| [t008](t008.md) | Simplify | 20m | t007 |
| [t009](t009.md) | Test coverage | 45m | t007, t008 |
| [t010](t010.md) | Closeout: walk the page on production | 45m | t009 |

## Definition of done

- On production, in a disposable sandbox group of a bex fixture workspace, opening `/sandbox-group/<id>/credentials` (Render's URL) and the sidebar's Credentials link both land on the group's Credentials page, not on Sandboxes.
- An Admin adds a rule through **New Traffic Rule** from the Anthropic preset (domain, header and `${SECRET}` template prefilled) and from Custom; a Developer can change a rule's configuration (injection, methods, paths, enabled) but not its domain or secret, and cannot add or delete one, as ADR122's role split says.
- Version history lists a rule's versions, and restoring one ("Restore version N?") makes it current; with 25 rules, **Add rule** is disabled with Render's reason.
- The page reads correctly at 1440 px and 390 px, in all eight locales, with a skeleton while loading; Settings no longer carries the panel if Render's Settings does not.
- `docs/render-artifacts/sandbox-groups.md` records Render's page, and `docs/render-artifacts/dashboard-routes.md` and `docs/render-artifacts/dashboard-operations.md` mark the route and the flag `matched` with this milestone as owner. The disposable group is deleted afterwards.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-12-08, item 2, filed by `/pmx them to w6` at `origin/main` `9a167c1a06`. Render's dashboard bundle of 2026-12-07 (entry `index-oEQgs4-r.js`, read without sign-in by `scripts/render-dashboard-ops.sh`) added the route `/sandbox-group/:param/credentials` with a sidebar link ahead of Snapshots, behind flag `sandbox_brokered_credentials`; the page "Credential Brokering" with **Add rule** disabled at 25 rules; a **New Traffic Rule** flow with ChatGPT, Google, Anthropic and Custom presets and the steps Basics → Traffic Matching → Credential Injection → Summary (Header, Basic auth, Cookie and Query parameter injection); a row menu of Version history, Edit credential and Delete credential; and "Restore version N?". bex has brokered credentials' API and roles at parity ([ADR122](../../../docs/ADR122-sandbox-credential-brokering.md), verified on production by w2/m536) but only a panel on the group's Settings page (`dashboard/src/features/sandbox-groups/components/sandbox-group-credentials-panel.tsx`), and `dashboard-routes.md`'s `/sandbox-group/:param/*` row sends Render's credentials URL to Sandboxes.
- **Relation to w1/276:** [w1/276](../../w1/276.md) owns the ledger rows for the bundle's ten 2026-12-07 entries and asks that "any gap has its own item"; this milestone is that item for the page, the route and the flag. w1/276's rows for the seven credential operations and the flag name m865 as their owner; the operations' naming against bex's GraphQL (`SandboxGroupCredentials`, `CreateSandboxGroupCredential`, …) stays w1/276's to record.
- **Recommendation, not a user decision** (ADR008 Render parity first, and the precedent of `docs/render-artifacts/dashboard-operations.md`'s `sandboxes` and `sandbox_builds` rows, where a documented feature behind Render's staged-rollout flag is built for every workspace while the undocumented `sandbox_shell` is not): the page ships for every workspace, because Render documents brokered credentials in its public OpenAPI (`/v1/sandbox-groups/{id}/credentials`, versions, restore) and its api-keys scope table. Recording the page `flagged` until Render lifts the flag remains the user's alternative.
- **Goal linkage:** ADR008 Render parity first; [ADR018 § Render operation omissions](../../../docs/ADR018/render-operation-omissions.md) ("Render sandbox groups and snapshots" row, dashboard pages) and ADR122.
- **Expected outcome:** a user following Render's docs or a Render link reaches a Credentials page that looks and behaves like Render's, and the dashboard-ops job's credential entries are matched rather than gaps.
- **Why now:** Render shipped the page on 2026-12-07 and w1/276 needs an owner for it before it can close; today Render's link lands on the wrong page.
- **Render parity task included:** this milestone changes the dashboard (a new route, sidebar entry and flows) and must stay consistent with the REST/GraphQL/MCP credential surfaces.
