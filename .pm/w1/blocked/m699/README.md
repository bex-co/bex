# w1 · m699 — A variable holding a bex datastore's external URL in the service's own region offers "Use Internal URL", as Render's editor does

**Worker:** worker1 **Goal:** while a service's variables are edited, a value holding the external URL of a Postgres or Key Value in the same workspace and region shows Render's warning, and one click rewrites it to the internal URL. **Status:** blocked (pin must carry `61a98d6f01`, then the free § Production walk and t009. t001–t004 and t006–t008 done, and t005's locales and local walk)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's External URL warning and bex's URL shapes in `docs/render-artifacts/service-environment-page.md` — **DONE** | 30m | — |
| [t002](done/t002.md) | GraphQL gives a Postgres's internal hosts without a secret view — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Find a datastore's external URL in a value, and build its internal URL — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | The warning, "Review fix" and Update in the service's editor — **DONE** | 1h | t003 |
| [t005](t005.md) | Locales, and a walk with a Postgres and a Key Value on dev-1 and production | 1h15m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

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
- **GraphQL gained two more host fields than t002 named.** `externalPoolHost` matches a pool's External URL, and `externalUrlHost` (on `Database` and `KeyValue`) is the host the External URL names whether or not external access is on, as connection info answers it for a private datastore (w9/140). Both are host-only, GraphQL-only bex extensions.
- **t006 ran before t005's production walk.** The parity check needs no production run. It filed [w1/206](../../206.md) (environment isolation, for the user's sign-off) and [w1/207](../../207.md) (a saved value is never loaded into bex's draft, so it is checked only once pasted again).
- **t005's dev-1 walk became a local walk on the dashboard's offline stub**, because dev-1 belongs to another session. Nothing ran against a real datastore or a deployed service, so "it connects from the service" (DoD 3) is left to the production walk.

## Local walk (t005, 2026-12-03, simulated)

Measured on a local dashboard dev server against a scratchpad copy of `dashboard/scripts/local-bex.mjs` with the new fields and the two operations added. This is a stub, not bex-api, and every value typed was fake.

- **The fix:** a Postgres External URL in a web service's variable showed Render's sentence with "services outside" linked to the Postgres docs. Use Internal URL opened Review fix with both values, and Update put the internal URL in the draft without `sslmode=verify-full`. A Key Value URL (internal auth off) became `redis://<id>:6379`. With the list refused (`FORBIDDEN`, answered by the browser) or with an id the workspace does not hold, no warning and no toast appeared.
- **The loading frame, 32 runs:** eight languages, 1440 and 390 px, a direct load and a real hover-and-click from Settings. `EnvVarKeys` and `SecretFileNames` were held, confirmed before and after each sample. Both cards matched the finished page to 0 px (top and height), nothing shifted after mounting, and the window never scrolled sideways. A first batch of 32 runs held nothing, because the client batches its reads and the hold matched only single requests. Those runs were not counted and were redone.
- **The warning, 16 runs** (eight languages at 1440 and 390 px): it appeared after the 300 ms wait. The row's key and value fields moved 0 px, and the window neither scrolled nor scrolled sideways. The warning adds its own height under the row and moves what follows by that much, as Render's does: 40 px at 1440 px in every language, and 108 to 156 px at 390 px, where the sentence wraps and the button takes a line of its own. Review fix fit the window at both widths, with no sideways scroll.
- **Not checked here:** a real Postgres or Key Value, a service connecting through the internal URL, bex-api's permission checks in a browser (the Go tests read the hosts as a member without a secret view; the component tests cover a refused or empty list), and any production build.

## Production walk (t005, not run yet)

**Gate:** pin must carry `61a98d6f01`, the commit that shipped t001–t004 and t006–t008. Production's pin was `97dadfd94331` when it landed, which does not carry it.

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

Then t009 closes the milestone.
