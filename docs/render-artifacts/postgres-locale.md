# Render's Postgres locale: `en_US.UTF8` collation and character type (w8-routine/m983)

Collected 2026-12-11 from public `psql` captures of Render databases. No live capture: this checkout holds no credential for the reference Render account the other captures here use ([postgres-wal-settings.md](postgres-wal-settings.md)), so a read-only `select … from pg_database` on one of its databases is still to do (below).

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

## Still to capture

- A read-only capture on the reference Render account (`PGOPTIONS='-c default_transaction_read_only=on'`): `select datname, datcollate, datctype, datlocprovider, datcollversion from pg_database` and `show lc_messages`, `lc_monetary`, `lc_numeric`, `lc_time`. bex leaves those four `C`, from `initdb`'s environment. On the 18 operand they differ from `en_US.UTF8` in one place: `to_char(1234.5, 'L9G999D99')` reads `  1,234.50` under `C` and `$ 1,234.50` under `en_US.UTF8`. `1234.5::money` reads `$1,234.50` and `to_char(date '2026-12-11', 'TMDay TMMonth')` reads `Friday December` under both, and PostgreSQL has no `en` message translation.
