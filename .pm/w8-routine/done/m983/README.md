# w8-routine · m983 — A new Postgres sorts and compares text as Render's does: `en_US.UTF8` collation and character type, not `C`

**Worker:** worker8 **Goal:** a database created on bex orders text, folds case and matches `ILIKE`, `lower()`, `upper()`, `initcap()`, `~*` and `citext` the way the same database does on Render, whose databases are created with the `en_US.UTF8` collation and character type. **Status:** done (t001–t005 2026-12-11 in `8166f670de`; t006 checked the definition of done on production pin `d78ccf58f0d6` the same day)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A new database's cluster is initialized with Render's `en_US.UTF8` collation and character type; an existing cluster keeps its own — DONE | 45m | — |
| [t002](done/t002.md) | An `en_US.UTF8` database survives an in-place major upgrade, whose `initdb` passes no locale today — DONE | 1h30m | t001 |
| [t003](done/t003.md) | Blast radius: restores, read replicas, the operand base image's glibc and ADR092's "bex sets no locale" — DONE | 30m | t001 |
| [t004](done/t004.md) | Simplify — DONE | 15m | t002, t003 |
| [t005](done/t005.md) | Test coverage — DONE | 30m | t002, t003, t004 |
| [t006](done/t006.md) | Closeout: production check with the bex CLI — DONE | 20m | t005 |

Total: **6 tasks, about 3h50m**.

## Definition of done

On production, in `bex-canary`, with the bex CLI and the QA user, a new Free database (`bex pg create --plan free`, no other plan):

1. `bex psql <id> --command "select datname, datcollate, datctype, datlocprovider from pg_database order by 1"` reads Render's values for the application database, `postgres`, `template0` and `template1` (`en_US.UTF8`/`en_US.UTF8`/`c`, or whatever t001's Render capture shows).
2. `select string_agg(x, ' ' order by x) from unnest(array['a','B','b','A','_z','Z1','z1','é','e','Zoe','zebra','apple','Banana']) x` reads `a A apple b B Banana e é _z z1 Z1 zebra Zoe`.
3. `select upper('é'), lower('É'), initcap('élan vital'), 'Émile Zola' ilike 'émile%', lower('ÀÉÎÕÜ')` reads `É | é | Élan Vital | t | àéîõü`, and after `create extension citext`, `select 'Émile'::citext = 'émile'::citext` reads `t`.
4. A database created before the change still reads `C`/`C` and still serves.
5. An in-place major upgrade of an `en_US.UTF8` database reaches `SUCCEEDED` with its rows, indexes and sort order intact (on dev-8 or production; a Free database is enough).

## Sweep evidence (2026-12-11, pin `6cd8f5d7e37c`)

Found by routine `cli-qa` sweep r-f1d7, 07:34–07:40 UTC. Production moved to pin `74e0dd66cd07` at 07:52 UTC; nothing between the two pins touches `bootstrap.initdb`, so a database created on it is initialized the same way. QA user by device login, bex built at `e5f40dea92` (Render CLI v2.43.0) with an isolated config, workspace `bex-canary`. Fixture `qa-20261211-f1d7-pg` (`dpg-dcdqevma754s73a6m9tg`, Free, PostgreSQL 18.7, created by `bex pg create --name qa-20261211-f1d7-pg --plan free --version 18`, deleted by the sweep). Every query ran through `bex psql dpg-dcdqevma754s73a6m9tg --command '…' -o text`.

| query | bex (this database) | the same query under `en_US.utf8` (the `postgres:17` image's default locale, standing in for Render) |
| --- | --- | --- |
| `datcollate`, `datctype`, `datlocprovider` of every database | `C`, `C`, `c` for `dpg_dcdqevma754s73a6m9tg`, `postgres`, `template0`, `template1` | `en_US.utf8`, `en_US.utf8` |
| `lc_messages`, `lc_monetary`, `lc_numeric`, `lc_time` | `C` each | — |
| `order by x` over the 13 words above | `A B Banana Z1 Zoe _z a apple b e z1 zebra é` | `a A apple b B Banana e é _z z1 Z1 zebra Zoe` |
| `upper('é')`, `lower('É')`, `initcap('élan vital')` | `é`, `É`, `éLan Vital` | `É`, `é`, `Élan Vital` |
| `'Émile Zola' ilike 'émile%'`, `lower('ÀÉÎÕÜ')` | `f`, `ÀÉÎÕÜ` | `t`, `àéîõü` |
| `'straße' ilike 'STRASSE'`, `'İstanbul' ilike 'istanbul'` | `f`, `f` | — |
| `'Émile'::citext = 'émile'::citext`, `'Bob'::citext = 'bob'::citext` | `f`, `t` | `t`, `t` |
| `to_tsvector('simple', 'Café naïve Größe Ελληνικά москва')` | `'café':1 'größe':3 'naïve':2 'Ελληνικά':4 'москва':5` (the Greek word keeps its capital) | — |
| `show default_text_search_config` | `pg_catalog.english` (same as Render's English default) | — |
| `order by x collate "en_US.utf8"` | `a A apple b B Banana e é _z z1 Z1 zebra Zoe`: the operand image has the locale (`pg_collation` lists `en_US.utf8`, `collversion` `2.36`) | — |

## Source + Goal linkage

- **Source:** routine `cli-qa` (`/qa-find-bugs-cli w8-routine`), sweep r-f1d7, 2026-12-11, production pin `6cd8f5d7e37c`. No CLI sweep had compared a database's locale before; `.pm` and `docs/` had no item about it.
- **Root cause:** `lego/operator/internal/controller/database_controller.go:704-712` writes CloudNativePG's `bootstrap.initdb` with only the database, its owner and `postInitSQL`. CNPG then runs `initdb` with its defaults, `--locale-provider libc` and `C` for `LC_COLLATE` and `LC_CTYPE`, and the operand images (`database_operand.go:90-96`) carry no `LANG`/`LC_*` (checked on the 18.7 image's config, both architectures). [ADR092](../../../../docs/ADR092-postgres-extension-supply.md) § Base distribution records the fact ("bex sets no locale, so CNPG initializes each cluster with `C`, whose order is independent of glibc") as the reason a glibc move needs no reindex. It is not a signed-off divergence.
- **Render:** Render's docs name no locale. Public captures of `\l` on Render databases show `UTF8 | en_US.UTF8 | en_US.UTF8` for every database, `template0` and `template1` included (`learn-co-curriculum/phase-4-using-databases-with-render` README, a Render tutorial; `flaviobordonidev/leanpubabrandnewcms` `code_references/postgresql/13_00-connect_remote_database_render.md`; both 2022). A Render Blueprint app's test from 2026-10 (`ulasfirinciogullari-design/lecturesift-backend` `tests/test_deployment_safety.py`) works around "The database collation is en_US.UTF8, which ignores case and punctuation". t001 confirms the value on a Render database created now before changing anything.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR009](../../../../docs/ADR009-postgresql-management.md). An app moved from Render keeps its query results only if text compares the same way.
- **Expected outcome:** an app that lists records `ORDER BY name`, searches with `ILIKE` or `lower()`, enforces `unique (lower(email))` or uses `citext` behaves on a new bex database as it did on Render, for non-ASCII text as well as ASCII. Today a search for `émile` misses `Émile`, a `citext` column treats them as different, and every text sort puts all capitals before all lower-case letters.
- **Why now:** every database created today is created with `C`, and a database's collation cannot be changed after `initdb`, so each one adds to the residual t003 records. The operand image already has the locale, so the change is small; the in-place upgrade (t002) is the part that needs care.
- **Render parity task omitted:** no REST, GraphQL, MCP or dashboard field reads or sets a database's locale on Render or on bex; the parity is the SQL behavior, which t006 checks on production.
- **Severity:** major. Results change silently; nothing errors.
- **Unverified:** Render's value for a database created in 2026 (t001 captures it); whether Render sets `lc_messages`/`lc_monetary`/`lc_numeric`/`lc_time` to `en_US.UTF8` too; whether CNPG 1.30.1's in-place upgrade already copes with a non-`C` cluster (read from its code, not run: t002). **Update 2026-12-11:** the upgrade copes with no patch, since PostgreSQL 16+'s `pg_upgrade` copies `template0`'s locale (run on the pinned operands, [t002](done/t002.md)). Render's 2026 value and its `lc_*` settings are still unread live ([w8-routine/448](../../blocked/448.md)); bex leaves the four `lc_*` settings `C`.

## Unblock record (2026-12-11)

- **Affected:** w8-routine/m983 t006.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to d78ccf58f0d6` on `origin/main` carries `8166f670de` (`git merge-base --is-ancestor 8166f670de d78ccf58f0d6` succeeds), so the `pin must carry` gate holds.
- **Next:** t006's production check as the QA user in `bex-canary` with the bex CLI: one Free fixture on 17, the DoD's queries 1–3, the in-place upgrade to 18 and the same queries again, the pre-deploy Clusters' locale as counts only, then delete the fixture (404) and close. The workspace's one Free Postgres slot is the only remaining dependency; if another session holds it, wait or park on it, never a paid plan.

## Outcome

- **2026-12-11, live on production (pin `d78ccf58f0d6`, which carries `8166f670de`; the operator rolled at 14:33:09 UTC), as the QA user in `bex-canary` with the bex CLI built at `e5f40dea92` (Render CLI v2.43.0):**
  - **Fixture.** `qa-20261211-67e8-locale` (`dpg-dce10aibuk7s73c6glr0`, disposable), made at 15:00:58 UTC by `bex pg create --name qa-20261211-67e8-locale --plan free --version 17`, `available` at 15:03 on PostgreSQL 17.12. Every query ran through `bex psql dpg-dce10aibuk7s73c6glr0 --command '…' -o text`.
  - **DoD 1 holds.** `dpg_dce10aibuk7s73c6glr0`, `postgres`, `template0` and `template1` each read `en_US.UTF8` | `en_US.UTF8` | `c`, encoding `UTF8`. `lc_messages`, `lc_monetary`, `lc_numeric` and `lc_time` read `C`, as t001 left them.
  - **DoD 2 holds.** `a A apple b B Banana e é _z z1 Z1 zebra Zoe`.
  - **DoD 3 holds.** `É | é | Élan Vital | t | àéîõü`, and `'ÉMILE' ~* 'émile'` reads `t`. After `create extension citext`, `'Émile'::citext = 'émile'::citext` reads `t`.
  - **DoD 5 holds.** Before the upgrade the fixture got a table `words (x text, c citext)` holding the 13 words (`c` = `x`) and 5,000 generated rows ending in accented capitals, with b-tree indexes on `x` and on `c`. REST `PATCH /v1/postgres/dpg-dce10aibuk7s73c6glr0` with `{"version":"18"}` (200, sent with the CLI's token, because the pinned `bex pg update` has no version flag) started upgrade run `pgu-dce12u2buk7s73c6gmp0` at 15:06:32. GraphQL `lastUpgradeRun` read `SUCCEEDED` from 17 to 18 at 15:09:27, with `version` 18 and status `available`. On PostgreSQL 18.7, DoD 1–3 read exactly as on 17. `words` kept its 5,013 rows and the same `md5` over the sorted column. An index-only scan of the `x` index returned that same order, every row a TID range scan of the heap reads was found by an index lookup on `x` (0 missed), and every `citext` value was found through the `c` index by its upper-case form (0 missed). The extensions moved to 18's versions (`citext` 1.6 → 1.8, `amcheck` 1.4 → 1.5).
  - **`bt_index_check` was not run on production.** Its `EXECUTE` is granted to `postgres` only, so the database owner gets `permission denied for function bt_index_check`; the index lookups and the index-order comparison above stand in for it, and t002 ran `amcheck` as the superuser on the pinned operands.
  - **DoD 4 holds.** Read with a production kubeconfig (read-only, deleted afterwards), recorded as counts only: 11 CloudNativePG Clusters. The 10 created before the operator's roll all read `bootstrap.initdb` `localeCollate`/`localeCType` `C`/`C`, all are in healthy state with every instance ready (4 with two instances, 6 with one), and none of their 14 instance pods was created, restarted or started after the roll. The 11th, the fixture, read `en_US.UTF8`/`en_US.UTF8`. The QA user owns no `C` database in `bex-canary` to read through `bex psql`.
  - **Cleanup.** `bex pg delete dpg-dce10aibuk7s73c6glr0 --confirm` at 15:11; REST `GET /v1/postgres/dpg-dce10aibuk7s73c6glr0` answered `404` at 15:11:38, and `bex-canary` lists no Postgres. The run's CLI session and QA browser session were logged out.
