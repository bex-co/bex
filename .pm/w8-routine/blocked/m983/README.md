# w8-routine · m983 — A new Postgres sorts and compares text as Render's does: `en_US.UTF8` collation and character type, not `C`

**Worker:** worker8 **Goal:** a database created on bex orders text, folds case and matches `ILIKE`, `lower()`, `upper()`, `initcap()`, `~*` and `citext` the way the same database does on Render, whose databases are created with the `en_US.UTF8` collation and character type. **Status:** blocked (t001–t005 done 2026-12-11 in `8166f670de`; t006, the production check, waits for a production pin that carries it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A new database's cluster is initialized with Render's `en_US.UTF8` collation and character type; an existing cluster keeps its own — DONE | 45m | — |
| [t002](done/t002.md) | An `en_US.UTF8` database survives an in-place major upgrade, whose `initdb` passes no locale today — DONE | 1h30m | t001 |
| [t003](done/t003.md) | Blast radius: restores, read replicas, the operand base image's glibc and ADR092's "bex sets no locale" — DONE | 30m | t001 |
| [t004](done/t004.md) | Simplify — DONE | 15m | t002, t003 |
| [t005](done/t005.md) | Test coverage — DONE | 30m | t002, t003, t004 |
| [t006](t006.md) | Closeout: production check with the bex CLI | 20m | t005 |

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
- **Unverified:** Render's value for a database created in 2026 (t001 captures it); whether Render sets `lc_messages`/`lc_monetary`/`lc_numeric`/`lc_time` to `en_US.UTF8` too; whether CNPG 1.30.1's in-place upgrade already copes with a non-`C` cluster (read from its code, not run: t002). **Update 2026-12-11:** the upgrade copes with no patch, since PostgreSQL 16+'s `pg_upgrade` copies `template0`'s locale (run on the pinned operands, [t002](done/t002.md)). Render's 2026 value and its `lc_*` settings are still unread live ([w8-routine/448](../448.md)); bex leaves the four `lc_*` settings `C`.
