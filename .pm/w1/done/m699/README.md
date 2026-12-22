# w1 · m699 — A variable holding a bex datastore's external URL in the service's own region offers "Use Internal URL", as Render's editor does

**Worker:** worker1 **Goal:** while a service's variables are edited, a value holding the external URL of a Postgres or Key Value in the same workspace and region shows Render's warning, and one click rewrites it to the internal URL. **Status:** done (2026-12-15: t005's paid walk of the pool and replica hosts held on production pin `e65ee82b85b8`, [§ Paid walk](#paid-walk-t005-2026-12-15-pin-e65ee82b85b8))

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's External URL warning and bex's URL shapes in `docs/render-artifacts/service-environment-page.md` — **DONE** | 30m | — |
| [t002](done/t002.md) | GraphQL gives a Postgres's internal hosts without a secret view — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Find a datastore's external URL in a value, and build its internal URL — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | The warning, "Review fix" and Update in the service's editor — **DONE** | 1h | t003 |
| [t005](done/t005.md) | Locales, and a walk with a Postgres and a Key Value on dev-1 and production — **DONE** | 1h15m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 6h**.

## Definition of done

1. While a service's Environment Variables are being edited, a value holding the external URL of a Postgres (its primary, pool or read replica host) or a Key Value in the workspace, whose region is the service's, shows Render's warning and its **Use Internal URL** button.
2. **Use Internal URL** opens "Review fix" with the old and new values. **Update** puts the new value in the draft, and the editor's usual Save saves it. Cancel changes nothing.
3. The new value keeps the pasted credentials, database and query, except `sslmode=verify-full`, and it connects from the service. Postgres uses its internal host. Key Value uses `redis://<id>:6379`, with the credentials kept when its internal auth is on.
4. There is no warning for:
   - a URL whose datastore is not in the workspace, or is in another region;
   - secret files, environment groups or static sites;
   - a page that is not being edited.
5. All of the above walked on production at 1440 and 390 px, in all eight locales, with a disposable Postgres and Key Value.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w1` (2026-11-26), item 3, verified before filing.
  - It is split out of [w1/154](../154.md), which recorded this warning beside Render's Datastore URL picker. w1/154 found that `.pm/DO_NOT_DO.md`'s "Link database to service" line does not cover it: the line forbids a picker that inserts a connection string, and this warning picks nothing, it rewrites a value the user typed. The picker stays parked on the user's decision, and this milestone does not need it.
  - Render's public dashboard bundle was read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`, 459 chunks). Chunk hashes change with every Render deploy, so find the code by the names and strings quoted here.
  - **The check:** in the `VariablesActionButtons` chunk, `ExternalUrlWarning` (`Zt`) and its check (`Xt`).
    - A value matching `rediss://[^@]+@[^:]+\.render\.com:\d+` or `postgresql://[^@]+@[^/]+\.render\.com/[^/\s]+`, whose region (read from the host) equals the service's, gets the warning.
    - Only while editing. It skips secret files, read-only rows, deleted rows and rows with no key.
  - **Strings:** "This variable references an External URL. Those should only be used from **services outside** of Render." The link opens `/postgresql-creating-connecting#external-connections` or `/key-value#enabling-external-connections`. Then **Use Internal URL**, "Review fix" (a diff of the old and new values), Cancel and **Update**.
  - **The rewrite:** `postgresql://{user:pass}@{host id}/{db}` keeping the query, and `redis://{host id}:{port}`.
  - **Where:** only the service's editor passes its region (`regionId`). Env group editors pass none and never warn. No flag gates it.
  - **Render's docs:** "Use the internal URL wherever possible". Internal URLs need the same workspace and region, and external ones "are slower because they traverse the public internet" ([postgresql-creating-connecting](https://render.com/docs/postgresql-creating-connecting), [key-value](https://render.com/docs/key-value)).
  - **Two places where bex builds the documented internal URL instead of copying Render's code:**
    - Render's Key Value rewrite drops the credentials, which breaks a store with internal auth on, whose internal URL Render's docs show with them.
    - Render's warning does not check environment isolation, so across an isolated environment's boundary it offers a URL the service cannot reach. This milestone matches Render there, and t006 files a guard as a separate decision for the user.
- **bex today (checked 2026-11-26):**
  - **Postgres:**
    - External URL: `postgresql://u:p@<id>.<BEX_DB_DOMAIN>:5432/<db>[?sslmode=verify-full]` (`lego/backend/internal/postgres/service.go:1216-1237`), with `-pool`, `-ro-<name>` and `-rp-<name>` host variants (`lego/operator/internal/controller/database_controller.go:2201-2223`).
    - Internal host: `<id>-rw.<namespace>.svc` (`database_controller.go:1315`), where the namespace is the workspace's.
  - **Key Value:** external `rediss://u:p@<id>.kv.bex.co:6379`, internal `redis://<id>:6379`, with credentials when internal auth is on (`lego/backend/internal/keyvalue/service.go:1539-1589`).
  - **Region:** no host carries a region. bex runs in one place (`BEX_REGION`), and a resource's region is a label set when it is created (`lego/backend/internal/resourcemeta/metadata.go:127-175`). So the check must look the datastore up rather than read its region from the text.
  - **What the external URL costs:** it goes through the public SNI edge, is metered as datastore egress ([ADR021](../../../../docs/ADR021-keyvalue-management.md)), and is refused by a datastore's IP allowlist.
  - **What the dashboard can read:** the datastore's non-secret GraphQL read carries `region`, `externalHost`, `environmentId` and Key Value's `internalAuth` (`lego/backend/internal/postgres/graphql.go:68-87`, `lego/backend/internal/keyvalue/graphql.go:44-63`), but no Postgres internal host.
    - Reading a connection URL is an audited secret view, Admin-only in a protected environment (w4/m321, w4/m594). So the fix builds the new value from the pasted credentials and reads no secret.
  - **Today:** `dashboard/src/features/services/components/service-environment-editor.tsx:157` passes no region, and nothing shows the warning.
- **Not a duplicate of:** [w1/154](../154.md)'s picker, which remains the user's decision. No other item covers this.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a service reaching its own datastore through the public edge gets Render's one-click fix, and stops paying egress and latency for it.
- **Why now:** the external URL is metered, slower, and refused once the datastore has an IP allowlist. The fix is Render's own and waits on no decision.
- **Render parity task:** included (t006). The dashboard's editor gains the warning, and GraphQL gains a bex-only field for a Postgres's internal hosts. REST and MCP do not change.

## What changed from the plan (2026-12-03)

- **The lookup reads the workspace's lists, not one datastore by id.** Once a value has held a `postgresql://` or `rediss://` URL for 300 ms, the editor reads the service's workspace's Postgres or Key Value list (`ExternalUrlDatabases`, `ExternalUrlKeyValues`) and matches the host exactly. A pasted id from another workspace is never sent to bex-api, so nothing about another workspace can be learned from the answer, and a refused read shows nothing.
- **GraphQL gained two more host fields than t002 named.** `externalPoolHost` matches a pool's External URL, and `externalUrlHost` (on `Database` and `KeyValue`) is the host the External URL names whether or not external access is on, as connection info answers it for a private datastore (w9-routine/140). Both are host-only, GraphQL-only bex extensions.
- **t006 ran before t005's production walk.** The parity check needs no production run. It filed [w1/206](../206.md) (environment isolation, for the user's sign-off) and [w1/207](../207.md) (a saved value is never loaded into bex's draft, so it is checked only once pasted again).
- **t005's dev-1 walk became a local walk on the dashboard's offline stub**, because dev-1 belongs to another session. Nothing ran against a real datastore or a deployed service, so "it connects from the service" (DoD 3) is left to the production walk.

## Local walk (t005, 2026-12-03, simulated)

Measured on a local dashboard dev server against a scratchpad copy of `dashboard/scripts/local-bex.mjs` with the new fields and the two operations added. This is a stub, not bex-api, and every value typed was fake.

- **The fix:** a Postgres External URL in a web service's variable showed Render's sentence with "services outside" linked to the Postgres docs. Use Internal URL opened Review fix with both values, and Update put the internal URL in the draft without `sslmode=verify-full`. A Key Value URL (internal auth off) became `redis://<id>:6379`. With the list refused (`FORBIDDEN`, answered by the browser) or with an id the workspace does not hold, no warning and no toast appeared.
- **The loading frame, 32 runs:** eight languages, 1440 and 390 px, a direct load and a real hover-and-click from Settings. `EnvVarKeys` and `SecretFileNames` were held, confirmed before and after each sample. Both cards matched the finished page to 0 px (top and height), nothing shifted after mounting, and the window never scrolled sideways. A first batch of 32 runs held nothing, because the client batches its reads and the hold matched only single requests. Those runs were not counted and were redone.
- **The warning, 16 runs** (eight languages at 1440 and 390 px): it appeared after the 300 ms wait. The row's key and value fields moved 0 px, and the window neither scrolled nor scrolled sideways. The warning adds its own height under the row and moves what follows by that much, as Render's does: 40 px at 1440 px in every language, and 108 to 156 px at 390 px, where the sentence wraps and the button takes a line of its own. Review fix fit the window at both widths, with no sideways scroll.
- **Not checked here:** a real Postgres or Key Value, a service connecting through the internal URL, bex-api's permission checks in a browser (the Go tests read the hosts as a member without a secret view; the component tests cover a refused or empty list), and any production build.

## Production walk (t005)

**Gate (cleared 2026-12-03, [Unblock](#unblock-2026-12-03-pin-6b838aba67fc-the-pin-gate)):** pin must carry `61a98d6f01`, the commit that shipped t001–t004 and t006–t008. Production's pin was `97dadfd94331` when it landed, which does not carry it.

**Before:** production must serve the commit. Check that the newest `chore(deploy): pin platform images to <sha>` on `origin/main` contains it, that the `deploy.yml` run which put that pin there ran its `deploy` job and finished, and that the assets `dashboard.bex.co` serves are that image's. Record the pin before and after the walk, tie every result to it, and redo the walk if it moves.

**Free only.** One disposable Free web service, one Free Postgres, one Free Key Value, one environment group and one Free static site, all `(disposable)` in `bex-canary`, with no plan, billing, payment or role change. If `bex-canary`'s Free Postgres or Free Key Value slot is already taken by a resource someone else made, touch nothing of theirs and park again: the walk cannot then be done for free, and that is the gate.

**Secrets.** Never print, log, screenshot or write down a connection URL, a password or any part of one. Move each URL from the datastore's own read straight into the browser field, and judge results by the warning, the dialog's presence and the service's log lines, which name no URL.

**As the QA user in `bex-canary`** (`scripts/qa-login.sh`), loading pages one at a time, stopping at the first `429` or `AUTH_OVERLOADED` for 10 minutes, and redoing any run that met a refusal:

1. Create, and record each id: a Free Postgres `qa-YYYYMMDD-m699-pg`, a Free Key Value `qa-YYYYMMDD-m699-kv` with internal authentication off, and a Free web service `qa-YYYYMMDD-m699-web` in the same region, whose start command checks `DATABASE_URL` and `REDIS_URL` every 20 s and logs only `pg-ok`/`pg-fail` and the Valkey reply (for example `alpine:3.20` installing `postgresql16-client` and `redis`, with a small HTTP listener on `$PORT`). Wait until its first deploy is live.
2. On the service's Environment page, Edit, and paste the Postgres's External URL into `DATABASE_URL`: Render's warning and **Use Internal URL** appear under the row. Review fix shows both values; **Update** puts the internal URL (`<id>-rw.<namespace>.svc:5432`, no `sslmode=verify-full`) in the draft. Paste the Key Value's External URL into `REDIS_URL` and Update: `redis://<id>:6379`. Save and deploy, and see `pg-ok` and `PONG` in the service's logs.
3. Enable the Key Value's internal authentication (`enableKeyValueInternalAuth`; it has no undo, so after step 2), paste its External URL again, Update (the credentials stay), Save and deploy, and see `PONG` again.
4. No warning: the same URL pasted into the disposable environment group, into a secret file, into the Free static site's Environment page, and in the service's read view; and a URL whose host is changed to a datastore id the workspace does not hold.
5. Layout, after a real hover and with `EnvVarKeys` held, at 1440 and 390 px in all eight languages: the loading frame matches the finished page, the warning moves no field of its row, the window never scrolls sideways, and Review fix fits at 390 px (§ Local walk measured the same on the stub).
6. Delete every fixture by its recorded id after a name check, and confirm each answers 404. Log out, and confirm a read answers 401.

Then t009 closes the milestone, once [§ What is left](#what-is-left-your-decision) is settled.

### Run (2026-12-03, pin `6b838aba67fc`)

**Where:** production, as the QA user (an Admin) in `bex-canary` (Scale), in headless Chromium, 16:01–16:43Z. w1/m700 and w1/m693 are on the same pin; neither was walked here.

**One pin.** The newest pin on `origin/main` was `6b838aba67fc` at every read (six, from 16:01Z to 16:43Z): before the walk, before step 2, before and after each sweep, and after the cleanup. No `deploy.yml` run started in that time. At each read the live sign-in page's script and style files were byte for byte those of the pinned dashboard image (`bex-dashboard@sha256:51ff2a2d…`, its 297 asset files read from its amd64 layers at 16:00Z), and after each sweep so were all the files its browser had loaded (45 with the sign-in page's, 42 of them not in the previous pin's image). bex-api answered m699's GraphQL fields and refused `KeyValue.internalAuthOptional`, which `e95359800e` added after the pin.

**At no cost.** `bex-canary` held no Free Postgres and no Free Key Value before the walk, so its datastores took no one's slot. Every fixture was free: Free web services, a Free Postgres and Key Value, a static site (its one build used the workspace's included pipeline minutes) and an environment group. No plan, billing, spend or role was touched, and no payment detail was entered.

**Secrets.** Each datastore's External URL was read from its own connection info into the walk's memory and typed into the page from there. No URL, host, password or any part of one was printed, logged, screenshotted or written: every result below is a true/false check (a draft value equal to the expected Internal URL, Review fix holding both values), and the service's checker logged fixed words only. No other resource's variables were read and no other datastore was connected to.

**The fixtures,** all disposable and named `qa-20261203-m699-…`, created 16:04:35–16:04:40Z:

- `qa-20261203-m699-pg` (`dpg-dc8p64oa165c73emes60`): a Free Postgres 18, region Frankfurt. Its External URL ends in `?sslmode=verify-full`.
- `qa-20261203-m699-kv` (`red-dc8p650a165c73emes70`): a Free Key Value, Frankfurt, internal authentication off until step 3.
- `qa-20261203-m699-web` (`srv-dc8p658a165c73emes8g`): a Free web service, Frankfurt, from `docker.io/valkey/valkey:8-alpine` with a Docker Command that installs `postgresql16-client`, serves `ok` on `$PORT`, and every 20 s runs `SELECT 1` on `DATABASE_URL` and `PING` on `REDIS_URL`, logging only fixed words: `m699-pg-ok`/`m699-pg-fail`, `m699-kv-PONG`/`-NOAUTH`/`-WRONGPASS`/`-fail`, each with the URL's shape (`url=internal`, `url=internal-with-credentials`, `url=other`, `url=none`) and never the URL. Its two variables started as the placeholder `unset`.
- `qa-20261203-m699-far` (`srv-dc8p658a165c73emesag`): a Free web service from `docker.io/traefik/whoami:v1.10.3`, created with region `oregon`, which it reads back (bex places it in its one region and records the Render region asked for, `resourcemeta.StampRegion`). One fake variable.
- `qa-20261203-m699-static` (`srv-dc8p65v2i91s73faorp0`): a static site from `examples/static-site`, with a build filter on that directory. One fake variable.
- `qa-20261203-m699-group` (`evg-dc8p6672i91s73faorqg`): an environment group with one fake variable, linked to nothing.

1. **Step 1 holds.** By 16:06:06Z both datastores were available and every first deploy was live. The checker logged `m699-setup-ok`, then `m699-pg-fail url=none` and `m699-kv-fail url=none` every 20 s.
2. **Step 2 holds** (English, 1440 px).
   - **A saved External URL, first (16:08Z):** pasted into `DATABASE_URL`, the Postgres's External URL showed Render's sentence with "services outside" linked to `bex.co/docs/platform/postgres#restrict-access-and-manage-capacity` (a new tab) and **Use Internal URL**, every word as the pinned locale file has it. It was saved as it was, with "Save only" from the menu (`PatchServiceEnvironment` `save_only`, deploys 1 → 1). The read view then showed no warning, and a fresh Edit started that row empty, as bex never loads a saved value into the draft ([w1/207](../207.md)), and showed none either.
   - **The fix (16:08Z):** pasted again, the warning came back. Use Internal URL opened Review fix with the title "Review fix", Cancel and Update, holding both the old and the new value. Cancel left the pasted value as it was. Use Internal URL again, then Update: the draft value was exactly the expected Internal URL (the pasted credentials and database on `<id>-rw.<namespace>.svc:5432`), without `sslmode=verify-full`, and exactly the internal string the Postgres's own connection info names; the warning was gone. The Key Value's External URL in `REDIS_URL` warned with the Key Value docs link, and Update gave exactly `redis://<id>:6379`, its connection info's internal string, with no credentials. The editor looked both up through `ExternalUrlDatabases` and `ExternalUrlKeyValues`, the workspace's lists. The main button, "Save and deploy", saved (`PatchServiceEnvironment` `deploy`) and started one deploy (1 → 2, `dep-dc8p81n2i91s73faos8g`), live by 16:09:38Z.
   - **It connects:** the new instance logged `m699-pg-ok url=internal` and `m699-kv-PONG url=internal` at 16:09:18Z.
3. **Step 3 holds.** At 16:13:00Z `enableKeyValueInternalAuth` turned the Key Value's internal authentication on, and 4 s later the service logged `m699-kv-NOAUTH url=internal`: its credential-free Internal URL was refused. Pasted again (16:13Z), the External URL warned; Update gave the Internal URL with the pasted credentials kept, exactly the internal string the connection info now names (with credentials). "Save and deploy" started one deploy (2 → 3, `dep-dc8pab8a165c73emetj0`), and the new instance logged `m699-kv-PONG url=internal-with-credentials` and `m699-pg-ok url=internal` at 16:14:10Z.
4. **Step 4 holds: no warning anywhere it should not be** (English, 1440 px, 16:09–16:12Z; then in every language, sweep 2). Each case pasted a real External URL, waited for the lookup it should or should not send, and looked for the warning; Cancel ended every draft, and no case saved anything.
   - The environment group's page, both URLs: no lookup, no warning.
   - The static site's Environment page, both URLs: no lookup, no warning.
   - `qa-20261203-m699-far`, whose region reads `oregon` while the walk's service and both datastores read `frankfurt` (as the dashboard reads them, 16:42Z), both URLs: the editor read the list (200), and showed no warning. This is DoD 4's "another region", real on production.
   - The walk's service, with the URL's host naming an id the workspace does not hold (`dpg-0000…`, `red-0000…`; only the host changed): the list was read (200), no warning.
   - A secret file on the walk's service holding the Postgres URL: no lookup, no warning.
   - The read view, with an External URL saved (step 2): no warning.
   - Not counted: in the first pass the fake Key Value URL warned, because the walk had changed the URL's user (a Key Value's user is its id) and left its host real, so the warning was right; and the secret file case stopped on a selector. Both were redone at 16:12Z as above.
5. **Step 5 holds** (sweep 1, 32 runs, 16:15–16:21Z): eight languages, 1440 and 390 px, a direct load and a real hover of the Environment link from Settings then a click. The walk's service had first been given one secret file with a fake value ("Save only", deploys 3 → 3), so its page holds the frame's own counts: two variables and one file.
   - **The frame against the finished page:** sampled with `EnvVarKeys` confirmed held before and after the sample, on a visible page. The variables and files cards matched the finished page to 0 px (top and height) in all 32 runs. The Linked Environment Groups card was 221 px taller on the finished page at 1440 px, and 273 px (249 in Chinese and Korean) at 390 px: the dashboard batches the groups read with `EnvVarKeys`, so the hold also held it, and the card grows once the workspace's groups load. That is [w1/210](../210.md), measured on production by w1/m700 too, and not m699's.
   - **Movement after mounting:** from the sample to the finished page the layout-shift score was 0 in every run (the groups card grows at its bottom, so nothing moves).
   - **The warning moves no field of its row:** each run pressed Edit and pasted the External URL into `DATABASE_URL` with the `ExternalUrlDatabases` read held, measured the row (the warning not there, the read confirmed held before and after), then released it. With the warning shown, the key, the value and the delete button had moved 0 px (position and size) in all 32 runs. The warning adds its own height under the row and moves what follows by that much, as Render's does: 40 px at 1440 px in every language, and at 390 px 108 px (Chinese, Korean), 132 px (English, Japanese, Spanish, Portuguese) or 156 px (Russian, German), where the sentence wraps and the button takes a line of its own. Its words, link and button matched the pinned locale file in every run, and the button sat inside the window.
   - **Sideways:** no frame, no finished page and no page with the warning scrolled sideways (the window and the page's scroller 0 px wider than the window) in any run. (w1/213's sideways scroll under the Link button belongs to a repository-built service; it did not occur on this image-backed one.)
   - **Review fix fits at 390 px:** it sat inside the window at both widths in every run, nothing in it overflowed sideways, and the page behind it did not scroll sideways; its title, Cancel and Update matched the locale file. Cancel left the value as pasted in every run.
   - **Sweep 2 (16 runs, 16:23–16:42Z), DoD 1–4 in every language at both widths, direct loads:** on the walk's service the read view showed no warning; both URLs warned with their own docs link and words; Review fix held both values and fitted; Cancel kept the value; Update gave exactly the expected Internal URLs (the Key Value's with its credentials, internal authentication being on); the fake host and a secret file did not warn; and on `qa-20261203-m699-far`, the group and the static site the Postgres URL did not warn (the first reading the list, the other two reading none). No run saved anything.
6. **Step 6 holds.** After a check of each one's id, name and workspace, every fixture was deleted by its recorded id between 16:42:47 and 16:42:56Z: the three services (REST `DELETE /v1/services/{id}`), the Postgres and the Key Value (`DELETE /v1/postgres/{id}`, `/v1/key-value/{id}`), then the environment group, each answering 204. Each then answered REST `GET` with 404, and the workspace's lists named none of them; `bex-canary` again held no Free Postgres and no Free Key Value. The API key had been revoked at 16:42:39Z (204, no longer listed, its next read 401). No project or environment was created. The QA session was logged out (`qa-login.sh --logout`), and Kratos `whoami`, REST and GraphQL then answered 401 to its old cookie. The account's language was not touched: each run set its language in its own browser context only.

**Refusals and runs that did not count.** No request was refused: no `429` and no `AUTH_OVERLOADED` in any run. Not counted: the five trial runs before the sweeps (four of sweep 1's, one of sweep 2's, all clean), and step 4's first pass of the fake Key Value host and the secret file (above), both redone.

**Not walked on production:**

- **A pool's and a read replica's External URL (DoD 1).** bex gives a Postgres a connection pool or read replicas only on a paid plan ("connection pooling requires a paid Postgres plan", `lego/backend/internal/postgres/admission.go`; a replica needs at least 0.5 CPU and 10 GB, `tiers.PostgresReadReplicaMinCPU`, `PostgresReadReplicaMinStorageGB`), so a Free Postgres has neither host. `TestDatabaseReadCarriesConnectionHostsWithoutASecretView` (`external_url_hosts_test.go`, the hosts GraphQL names for a pool and a replica) and `external-url.test.ts` (their Internal URLs, a pool on port 6432) cover them, and both passed on this machine at `2b4ae84b93`. This is [§ What is left](#what-is-left-your-decision).
- **Saves and connections in the other seven languages.** Both saves and the service's connections ran in English at 1440 px; the warning, Review fix, Cancel and Update ran in all eight languages at both widths (sweeps 1 and 2). A save is the editor's usual `PatchServiceEnvironment`, the same in every language.
- **A Key Value with internal authentication off, in the other languages.** Its Update ran in English (step 2); sweep 2 ran after step 3, so its Key Value kept the credentials, as it should.
- **A store whose Service had not yet moved to the auth-injecting proxy** (`status.internalAuthOptional` false, the w8-routine/204 state of an older store): on this pin m699 drops the credentials there too, which `e95359800e` (after the pin, `rt-fix-logic-bugs`) fixed by keeping them. Every store created now is moved from birth, as this walk's was.
- **A member who may not read a datastore, in a browser.** The walk's session is an Admin, and the walk may not change a member's role. Through this run's own API key instead (real, 16:42Z): `qa-20261203-m699-key`, granted only "Postgres instances: read", was answered `ExternalUrlDatabases` with the walk's Postgres, its `externalUrlHost` and its `internalHost`, while that Postgres's connection info was refused to it (403, "View connection strings and credentials"), so the lookup needs no secret view. `ExternalUrlKeyValues` was refused to it (no Key Value grant: "View instances and their configuration") and gave no list, which the editor shows as no warning (`external-url-warning.test.tsx`). The key was revoked by its id (204), was no longer listed, and its next read answered 401.
- **A real datastore of another workspace.** The walk used no other workspace; a host naming an id `bex-canary` does not hold stood in for one (step 4). The lookup reads only the service's own workspace's lists, so such a URL is never sent to bex-api.
- **An isolated environment's boundary** ([w1/206](../206.md), matched as on Render on 2026-12-05; skipping the warning there is [w1/254](../../blocked/254.md), which waits for your sign-off); no project or environment was made.

## Unblock (2026-12-03, pin `6b838aba67fc`): the pin gate

- **Affected:** w1/m699 t005 (§ Production walk) and t009.
- **Source:** verified evidence.
  - **The pin carries m699.** Production's newest pin, `chore(deploy): pin platform images to 6b838aba67fc` (`eacbda8178`, 2026-12-03 13:12:04Z), carries `61a98d6f01` (`git merge-base --is-ancestor 61a98d6f01 6b838aba67fc` exits 0). The `deploy.yml` run that wrote it (run 47107812823, for `6b838aba67`) ran its `deploy` job, which finished at 13:19:00Z.
  - **Production serves it.** At 16:01Z the live sign-in page's 11 script and style files were byte for byte those of the pinned dashboard image (`bex-dashboard@sha256:51ff2a2d…`, its 297 asset files read from its amd64 layers), 8 of them not in the previous pin's image. bex-api answered m699's GraphQL fields (`Database.externalUrlHost`, `internalHost`, `KeyValue.externalUrlHost`), and refused `KeyValue.internalAuthOptional`, which `e95359800e` added after the pin, so it runs this pin's backend and not a later one.
  - **The free slots are open.** At 16:02Z `bex-canary` held no Free Postgres and no Free Key Value, so the walk's datastores take no one else's slot.
- **Next:** § Production walk as the QA user in `bex-canary`, with disposable free fixtures only and every result tied to one pin, then t009.
- **Outcome (2026-12-03):** every step of the free walk held at pin `6b838aba67fc`, and it found no defect ([Run](#run-2026-12-03-pin-6b838aba67fc)). DoD 1 and 5 also name a Postgres's pool and read replica hosts, which bex has only on a paid plan, so the milestone is parked again on your decision ([§ What is left](#what-is-left-your-decision)). t005 and t009 stay open.

## What is left: your decision

DoD 1 and 5 ask for the warning on a Postgres's pool and read replica hosts on production, and bex has both only on a paid plan, so the free walk could not reach them. Everything else in the definition of done held on production at pin `6b838aba67fc` (§ Run).

- **A:** let a worker create one disposable paid Postgres in `bex-canary`: `basic-1gb` (0.5 CPU, the smallest plan a replica takes) with its connection pool and one read replica, for at most one hour (about 5 cents: two instances at $13.30 a month each and their 10 GB of storage at $0.21 a GB-month, prorated by the second), with no plan or payment change. It walks the warning, Review fix and Update for the pool's and the replica's External URLs in eight languages at 1440 and 390 px, sees a service connect through each Internal URL, deletes it, and then t009 closes the milestone.
- **B:** accept the free production walk for the primary host and the Go and component tests for the pool and replica hosts. DoD 1 and 5 then say so, and t009 closes the milestone.

**Settled:** the user chose A on 2026-12-14 ([§ Unblock](#unblock-2026-12-14-pm-the-users-paid-walk-decision)), and the walk held on 2026-12-15 ([§ Paid walk](#paid-walk-t005-2026-12-15-pin-e65ee82b85b8)).

## Note from w10/m1020 (2026-12-11)

A region no longer partitions the private network: since w10/m1020 every resource runs in bex's one data center (`fsn1`, Falkenstein, Germany), and an environment has one private network whatever regions its resources name ([ADR128](../../../../docs/ADR128-regions-and-data-centers.md) D5). The condition "whose region is the service's" is therefore always true for a bex datastore in the workspace: once the policy change is on production, any bex Postgres or Key Value of the workspace is reachable over its internal URL (still inside an isolated environment's boundary, w1/206). The warning's region check, and DoD 1's "in the service's own region", can become "any bex datastore in the workspace" when this item resumes; w10/m1021 removes the region from the dashboard.

**Shipped by [w10/066](../../../w10/done/066.md) (2026-12-14):** the warning's region check is gone, so this part of DoD 1 holds: a service's editor warns for any Postgres or Key Value of its workspace whatever region either names, and environment-group and Build Source editors still never warn. Read DoD 1's "whose region is the service's" as "of the service's workspace". The rest of DoD 1 and 5 (walking a paid Postgres's pool and replica hosts) still waits for the decision above.

## Unblock (2026-12-14, `/pm`): the user's paid-walk decision

- **Affected:** t005 (the pool and replica hosts), then t009.
- **Source:** explicit user decision, 2026-12-14, answering `/pm-brainstorm one aspect of render parity` item 1 ("同意，上限 $1"): a worker may create disposable paid resources for a production walk only in `bex-canary`, at most $1 in all at list price per walk (a cron job's minimum month charge included), deleted within 2 hours and each checked gone (`404`), with no workspace plan or payment-method change. [w4/850](../../../w4/done/850.md) writes the rule into `.claude/skills/loopx/worker.md`.
- **Chosen:** option A of § What is left: one disposable `basic-1gb` Postgres with its pool and one read replica in `bex-canary` (at most one hour, about 5 cents); the warning, Review fix and Update for the pool's and the replica's External URLs in eight languages at 1440 and 390 px, a service connecting through each Internal URL, then deletion.
- **Remaining gates:** none that needs a person; production already carries `61a98d6f01`.
- **Next:** the worker runs the walk as written, records each fixture's id marked `(disposable)`, its plan, the minutes it lived and the list-price total under the public-board rules, and closes the milestone when its definition of done holds.
- **Outcome (2026-12-15):** the walk held ([§ Paid walk](#paid-walk-t005-2026-12-15-pin-e65ee82b85b8)), and the milestone closed.

## Paid walk (t005, 2026-12-15, pin `e65ee82b85b8`)

**Where:** production, as the QA user (an Admin) in `bex-canary`, in headless Chromium, 11:49–12:19Z, under the paid-walk rule ([w4/850](../../../w4/done/850.md)) and option A of [§ What is left](#what-is-left-your-decision).

**One pin.** The newest pin on `origin/main` was `e65ee82b85b8` (`02e4a6c9e7`, 10:00:11Z) before and after the walk. It carries `61a98d6f01` and w10/066's `474459fd11`. Its `deploy.yml` run finished, and the cluster ran its images: the dashboard's one pod on `bex-dashboard@sha256:cc677e70…` and both bex-api pods on `bex-operator@sha256:f2672a87…`, the digests the pin commit names. Every string was checked against that pin's locale files.

**The fixtures,** all named `qa-20261215-m699-…`:

- `qa-20261215-m699-pg` (`dpg-dcgilulca1ms739n5c1g`) (disposable): a `basic_1gb` Postgres 18 with 10 GB, its PgBouncer pool (`connectionPool: pgbouncer`) and one read replica `ro1` (`dpg-dcgilulca1ms739n5c1g-ro-ro1`), public as created, region Frankfurt. It was created at 11:56:42Z and deleted at 12:14:33Z, so it lived 18 minutes; the replica's pod finished shutting down by 12:18:52Z. Its External URLs carried no `sslmode=verify-full`, because its publicly trusted certificate had been issued.
- `qa-20261215-m699-web` (`srv-dcgiil244obc73fonku0`) (disposable): a Free web service from `docker.io/library/python:3.12-alpine`, created at 11:49:41Z and deleted at 12:14:37Z.
  - Its Docker Command installs `postgresql-client` and serves on `$PORT`.
  - Every 20 s it runs `select pg_is_in_recovery()` on `PG_POOL_URL`, `PG_REPLICA_URL` and `PG_REPLICA_POOL_URL`.
  - It logs only fixed words, never the URL: `m699-<variable>-ok recovery=<t|f>` or `-fail`, with the URL's shape. The shapes are `url=internal-pool` (port 6432), `url=internal` (5432), `url=external` (a `bex.co` host) and `url=none` (the placeholder `unset` the variables started with).
- `qa-20261215-m699-free` (`dpg-dcgik6a44obc73fonl10`) (disposable): a Free Postgres, used only to try the walk's script on a primary's External URL before the paid one existed. It lived from 11:52:57Z to 11:56:38Z, and its two trial runs are not counted.

**Cost:** about 1.4 cents at list price (`pricing.yaml`), well inside the $1.

- Compute: the primary for 1,071 s and the replica for 1,330 s (counted until its pod was gone), at `basic-1gb`'s $13.30 a month each, came to $0.0122.
- Storage: 10 GB each for the same time at $0.21 a GB-month came to $0.0019.
- The pool has no charge of its own, and the Free service and the Free Postgres cost $0.
- No fixture lived 2 hours, and no plan, payment method or role changed.

**Secrets.** Each External URL and Internal URL was read from the walk's own Postgres's connection info (`GET /v1/postgres/{id}/connection-info`, an audited secret view) into the script's memory, and typed into the field from there. Every result below is a true/false check or a pixel count. No URL, host or password was printed, logged, screenshotted or written down.

1. **The lookup names the pool and the replica.** `ExternalUrlDatabases` answered the walk's Postgres with its External URL host, its pool's external host and both internal hosts. For `ro1` it answered all four hosts too, in `readReplicas[].connectionInfo`.
2. **The sweep, 16 runs (12:07–12:12Z), held in every run.** It covered eight languages at 1440 and 390 px, each a direct load of the service's Environment page followed by Edit. For each of the three variables in turn, the run typed a value of the same length that is not a URL, then the External URL of the pool, of the replica or of the replica's pool. For each of the three:
   - Render's warning appeared under the row with exactly the pinned locale's sentence. Its link words opened `bex.co/docs/platform/postgres#restrict-access-and-manage-capacity` in a new tab, and Use Internal URL sat inside the window.
   - The row's key and value fields moved 0 px, in position and size, measured in the page's content coordinates against the same-length value. The warning is 32 px tall at 1440 px in every language. At 390 px it is 100 px (Chinese, Korean), 124 px (English, Spanish, Japanese, Portuguese) or 148 px (German, Russian).
   - Nothing scrolled sideways, with the warning shown or with Review fix open.
   - Review fix held the key and the old value on its `-` line and the new value on its `+` line, with Cancel and Update in the locale's words. It fitted inside the window at both widths, with nothing overflowing sideways.
   - Cancel left the pasted value. Update put exactly the connection info's internal string in the field, and the warning went away. That string is `internalConnectionPoolString` for the pool (port 6432), and for the replica its `internalConnectionString` (5432) or its `internalConnectionPoolString` (6432). None carried `sslmode=verify-full`.
   - In three 390 px runs (German, Portuguese, Russian), the page's scroller moved 27–51 px between the two values typed for the first variable. Playwright scrolls a field into view before it types, and the field, grown by the first value, reached below the window. In content coordinates the row did not move.
   - Not counted: a first pass of 16 runs (12:01–12:06Z). It held every other check, but it measured the row in window coordinates, so in Portuguese at 390 px it read that scroll as an 11 px move. The measure was changed, and all 16 runs were redone.
3. **It connects (12:12–12:14Z, English, 1440 px).** The run made the three Updates, then pressed "Save and deploy" (`PatchServiceEnvironment`, 200, no errors). That started one deploy (1 → 2, `dep-dcgitai44obc73fonqb0`), live at 12:14:17Z.
   - The new instance logged `m699-pool-ok recovery=f url=internal-pool`, `m699-replica-ok recovery=t url=internal` and `m699-replicapool-ok recovery=t url=internal-pool` at 12:14:01–03Z, and again 20 s later.
   - So the pool reached the primary through PgBouncer, and both replica URLs reached the standby.
   - The read view then showed no warning.
4. **Cleanup.** Each fixture's name, workspace and plan were checked before it was deleted by its id: the Postgres at 12:14:33Z and the service at 12:14:37Z (`DELETE`, 204 each). Each then answered `GET` with 404, as the Free Postgres had since 11:56:38Z. `bex-canary`'s lists named none of them, and the cluster held none of their pods or clusters by 12:18:52Z.
   - The QA session was logged out (`qa-login.sh --logout`), and REST and GraphQL then answered 401 to its cookie.
   - Each run set its language in its own browser context, so the account's language was not touched.

No request was refused: no `429`, no `AUTH_OVERLOADED` and no `5xx` in any run.
