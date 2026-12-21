# Render's Postgres locale: `en_US.UTF8` collation and character type (w8-routine/m983)

Collected 2026-12-11 from public `psql` captures of Render databases, and confirmed live on 2026-12-21 on the reference Render account's running database, read-only (w6/296, [below](#the-reference-database-2026-12-21)).

## What Render's databases read

Render's docs name no locale. Two published `\l` listings, each taken over a Render database's external connection (`dpg-…-a.<region>-postgres.render.com`), read the same values:

| Source | Databases listed | Encoding | Collate | Ctype |
| --- | --- | --- | --- | --- |
| [`flaviobordonidev/leanpubabrandnewcms`, `code_references/postgresql/13_00-connect_remote_database_render.md`](https://github.com/flaviobordonidev/leanpubabrandnewcms) (Frankfurt, 2022) | the application database, `postgres`, `template0`, `template1` | UTF8 | `en_US.UTF8` | `en_US.UTF8` |
| [`learn-co-curriculum/phase-4-using-databases-with-render`](https://github.com/learn-co-curriculum/phase-4-using-databases-with-render) (a Render tutorial; the connection command comes from the Render dashboard) | the application database | UTF8 | `en_US.UTF8` | `en_US.UTF8` |

`template0` reads `en_US.UTF8`, and `initdb` writes `template0`'s locale once, so Render runs `initdb` with `en_US.UTF8` for both categories, and every database created later from `template1` inherits it. The value is spelled `en_US.UTF8`, which glibc resolves to the same locale as `en_US.utf8` and `en_US.UTF-8`.

The listings predate PostgreSQL 15's `Locale Provider` column, so they do not show the provider. A libc `en_US.UTF8` is what `initdb` makes from those flags with no provider named, so bex reads `datlocprovider` `c` (libc).

## What it changes

With `C`, every bex database until w8-routine/m983, text compares byte by byte. With `en_US.UTF8` it compares as glibc 2.36's English rules do. On bex's PostgreSQL 18 operand (2026-12-11, `docker run` of the pinned digest, the database made with the flags CloudNativePG builds from `bootstrap.initdb`):

| query | `C` | `en_US.UTF8` |
| --- | --- | --- |
| `select string_agg(x, ' ' order by x) from unnest(array['a','B','b','A','_z','Z1','z1','é','e','Zoe','zebra','apple','Banana']) x` | `A B Banana Z1 Zoe _z a apple b e z1 zebra é` | `a A apple b B Banana e é _z z1 Z1 zebra Zoe` |
| `select upper('é'), lower('É'), initcap('élan vital')` | `é`, `É`, `éLan Vital` | `É`, `é`, `Élan Vital` |
| `'Émile Zola' ilike 'émile%'`, `lower('ÀÉÎÕÜ')` | `f`, `ÀÉÎÕÜ` | `t`, `àéîõü` |
| `'Émile'::citext = 'émile'::citext` | `f` | `t` |

A column of type `name` (`pg_class.relname`, `pg_extension.extname`) keeps the `C` collation whatever the database's, as PostgreSQL defines it.

## The reference database, 2026-12-21

Read by w6/296 on the reference account's running `basic_256mb` (PostgreSQL 17.12, Oregon) over its external connection with `PGOPTIONS='-c default_transaction_read_only=on'`, as [postgres-wal-settings.md](postgres-wal-settings.md) describes. `select datname, datcollate, datctype, datlocprovider, datcollversion, datlocale, pg_encoding_to_char(encoding) from pg_database order by 1`:

| database | `datcollate` | `datctype` | `datlocprovider` | `datcollversion` | `datlocale` | encoding |
| --- | --- | --- | --- | --- | --- | --- |
| the application database | `en_US.UTF8` | `en_US.UTF8` | `c` | 2.36 | — | UTF8 |
| `postgres` | `en_US.UTF8` | `en_US.UTF8` | `c` | 2.36 | — | UTF8 |
| `template0` | `en_US.UTF8` | `en_US.UTF8` | `c` | — | — | UTF8 |
| `template1` | `en_US.UTF8` | `en_US.UTF8` | `c` | 2.36 | — | UTF8 |

`show lc_messages`, `lc_monetary`, `lc_numeric` and `lc_time` each read `C`, with `source` `configuration file`.

- **The public listings hold.** Every database, `template0` included, is libc `en_US.UTF8` for both categories, as bex's new databases are since w8-routine/m983. `datcollversion` 2.36 is glibc 2.36, Debian 12's, the same glibc as bex's `*-system-bookworm` operand images.
- **The four `lc_*` settings are `C` on Render too.** bex's are `C`, from `initdb`'s environment: `initdb` with CloudNativePG's flags (`--encoding=UTF8 --lc-collate=en_US.UTF8 --lc-ctype=en_US.UTF8`) in the pinned 17.12 and 18.7 base images, whose environment sets no `LANG`, writes `lc_messages = C` and the other three the same. So `to_char(1234.5, 'L9G999D99')` reads `  1,234.50` on both (on Render, read in the same session with `1234.5::money` `$1,234.50`, `to_char(date '2026-12-11', 'TMDay TMMonth')` `Friday December` and `upper('é')` `É`), and w8-routine/448's follow-up (set the four to `en_US.UTF8` on `en_US.UTF8` clusters) is not needed.
- **`default_text_search_config` is `pg_catalog.english` on both,** on a `C` bex database too.
