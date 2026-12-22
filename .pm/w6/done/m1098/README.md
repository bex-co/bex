# w6 · m1098 — The Postgres create form, Info › General and Customize Recovery take a Datadog API key, as Render's do

**Worker:** worker6 **Goal:** a customer sets, changes and removes a Postgres's Datadog API key from the dashboard where Render's dashboard lets them: the New Postgres form, Info › General's "Datadog API Key" toggle and dialog, and the restore's Customize Recovery step. Each uses Render's words. **Status:** done (2026-12-22; all three flows walked on production at 1440 px and 390 px in `bex-canary`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The New Postgres form has Render's Datadog API Key and site fields](done/t001.md) — **DONE** | 45m | w6/m1097/t002 |
| t002 | [Info › General's Datadog API Key toggle opens "Add Datadog API Key" and removes with Render's confirmation](done/t002.md) — **DONE** | 1h30m | w6/m1097/t002 |
| t003 | [Customize Recovery takes a Datadog API key and site](done/t003.md) — **DONE** | 45m | w6/m1097/t004 |
| t004 | [Render parity](done/t004.md) — **DONE** | 30m | t001, t002, t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 10m | t005, t006 |

## Definition of done

- The New Postgres form takes an optional Datadog API key and site, with Render's help texts, and creates the database with them.
- A primary's Info › General has a "Datadog API Key" row reading Configured or Not configured, from `hasDatadogAPIKey`. A read replica's page has no such row, as Render's has none.
  - Turning it on opens "Add Datadog API Key", with Render's text, a required key of at most 100 characters, a site select whose first option reads "US1 (default)", Render's restart warning, and "Enable Datadog".
  - Turning it off asks for `sudo delete datadog key` and says removing the key will restart the database.
- Restore's Customize Recovery takes a key and site. Copy Existing Settings keeps the source's.
- Every string exists in all 8 locales, and `yarn lint && yarn test` pass in `dashboard/`.
- On production, the three flows read as above at 1440 px and 390 px, in `bex-canary` with a disposable paid Postgres and a placeholder key (t004).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-13, item 3, verified and filed by the user at `origin/main` `2fce26c595`. It is the dashboard half of [m1097](../../done/m1097/README.md), whose README carries the Render API contract.
  - **Render's dashboard bundle** (entry `index-CyDLP_q0.js`, read 2026-12-13):
    - `NewDatabase-*.js` has `datadogAPIKey` and `datadogSite` fields, also used by its recovery form. Their help texts are "The API key to use for sending metrics to Datadog. Setting this will enable Datadog monitoring." and "The region key to use for sending metrics to Datadog."
    - `VariablesActionButtons-*.js` has a "Datadog API Key" row with a toggle labelled "Configured" or "Not configured".
    - Turning it on opens the dialog "Add Datadog API Key": "Enabling the Datadog integration will provide you with more metrics related to the Postgres instances host and disk." with "Read the docs". It has a "Datadog API Key" field (required, "An API key is required", at most 100 characters), a site select over `US1`, `US3`, `US5` and `EU` with the first titled "(default)", and the warning "Enabling Datadog requires a restart of your Postgres instance and will result in some brief downtime. Replicas will also be restarted." Its buttons are Cancel and "Enable Datadog". An error naming "invalid Datadog API key" links to Datadog's authentication docs.
    - Turning it off opens "Remove Datadog API key", with the typed command `sudo delete datadog key` and "Removing the Datadog API key will **restart the database**." It sends an empty key and site.
    - `index-*.js` renders the row only when `role !== REPLICA`.
  - **Render docs:** [datadog](https://render.com/docs/datadog) ("For existing databases … find _Datadog API Key_ under _General_. Turn on the toggle to open the _Add Datadog API Key_ dialog."); [postgresql-backups](https://render.com/docs/postgresql-backups) (Customize Recovery offers "a different compute plan, Datadog API key, and/or project").
  - **bex at `2fce26c595`:**
    - `dashboard/src/features/databases/components/customize-recovery.tsx:50` says "Render's Datadog key is not offered: bex has no Datadog integration."
    - `dashboard/src/features/databases/pages/new-database-page.tsx:56` lists Datadog among the "deferred axes".
    - No database page reads or sets a Datadog key.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Managed Postgres](../../../../docs/ADR018/managed-postgres.md).
- **Expected outcome:** a customer finds Datadog monitoring where Render's docs send them, and is warned of the restart before it happens.
- **Why now:** it follows m1097's API directly. Without it, the feature is reachable only through the API and CLI, while Render's docs describe the dashboard flow.
- **Render parity task included (t004):** the milestone changes the dashboard. It consumes m1097's GraphQL and changes no API.

## Unblocked 2026-12-20

Verified: production's newest pin `391bac72e236` (`03a110d488`) carries `dac1eea36d` (`git merge-base --is-ancestor dac1eea36d 391bac72e236`). Next: t004 step 2 walks New Postgres, the Datadog API Key switch's add and remove, and Customize Recovery on production at 1440 px and 390 px in `bex-canary` with a disposable paid Postgres and a placeholder key, files what differs and deletes the databases; then t007 closes.

## Parked 2026-12-20

- **Walked (t004 step 2):** on production pin `391bac72e236`, as the QA user in `bex-canary` at 1440 px and 390 px, New Postgres created a disposable `basic-256mb` with a placeholder key that read Configured, and the switch removed and added the key in Render's words. Nothing new differs from Render; the database was deleted after 7 minutes.
- **Gate:** Customize Recovery needs a Postgres with a recovery window, and production has none. A new database and the four `bex` databases all read `statusReasonCode: BackupStoreUnavailable` with `databaseRecoveryInfo.enabled: false` ([w6/305](../../done/305.md)). Once w6/305 is fixed on production, t004 creates a disposable paid Postgres in `bex-canary`, waits for its first base backup, walks Restore › Copy Existing Settings: No › Customize Recovery with a placeholder key and site at 1440 px and 390 px, checks the recovered database reads Configured, deletes both, and t007 closes.

## Unblocked 2026-12-22

- **Source:** verified evidence, `/loopx w6`. Affects w6/m1098 t004 and t007. No user decision was needed.
- **The gate held:** [w6/305](../../done/305.md) closed as already met in `8a0e6c532c`. As the QA user, the four `bex` Postgres read `available` with a recovery window back to 2026-12-18, and a disposable `basic_256mb` in `bex-canary` reached `available` in about 2 minutes, and its first base backup opened a recovery window.
- **Next, done the same day:** t004 walks Restore › Copy existing settings? No › Customize recovery with a placeholder key and site at 1440 px and 390 px, checks each recovered database reads Configured, and deletes them all; then t007 closes.

## Closed 2026-12-22

- **t004** ([done/t004.md](done/t004.md#step-2-continued-customize-recovery-on-production-2026-12-22)): on a disposable `basic_256mb` source with no key, Customize recovery took a placeholder key with US3 at 1440 px and with EU at 390 px (sent as `EU1`). Both recovered databases read `hasDatadogAPIKey: true` with that site and **Configured** on Info › General, while the source read Not configured. At 390 px nothing scrolled sideways. The three databases lived 3–8.5 minutes, about $0.0017 at list price, and read `404` after deletion.
- **Definition of done, line by line:**
  - New Postgres takes an optional key and site with Render's help texts and creates the database with them ([t001](done/t001.md), walked on 2026-12-20).
  - A primary's Info › General has the Datadog API Key row from `hasDatadogAPIKey`, with Render's add dialog and `sudo delete datadog key` removal ([t002](done/t002.md), walked on 2026-12-20). bex has no read replica page, so no page shows the row for a replica.
  - Restore's Customize Recovery takes a key and site ([t003](done/t003.md), walked above). An empty key sends neither, so bex-api copies the source's, as Copy Existing Settings does: `recovery-panel.test.tsx` and [w6/m1097](../m1097/README.md)'s API tests assert it.
  - Every string is in all 8 locales and `yarn lint && yarn test` pass ([t006](done/t006.md); the ship gate's dashboard checks on each push since).
  - The production walk at 1440 px and 390 px in `bex-canary` with disposable paid Postgres and a placeholder key: t004, 2026-12-20 and 2026-12-22.
- **Left apart from Render, filed:** the too-long key message, [w6/322](../../322.md).
