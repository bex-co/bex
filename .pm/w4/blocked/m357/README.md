# w4 · m357 — A new public Postgres keeps its private-CA certificate: the copied external URL carries `sslmode=verify-full` and fails on a stock client ("root certificate file … does not exist"), a regression of w2/m245's publicly trusted URL

**Worker:** worker4 **Goal:** a new public Postgres serves a publicly trusted certificate within minutes of becoming Available, and its connection info is again Render's `postgresql://user:pass@<id>.db.bex.co:5432/db` with no `sslmode` and no CA, so a copied URL connects from any stock client. While issuance is pending, the user is told so. A new public Key Value gets its TLS listener (and so any external access) within the same window; round 254 showed it has none at all while issuance stalls. **Status:** blocked (t001, t003–t006 done; t002 built and live except its switch; t007 waits on t002). Both wildcards are issued on production and the copy is built but off. A worker tried on 2026-12-31 to prove on production's images that a tenant cannot read the wildcard key: the Key Value data plane was proven safe on the pinned digest, but the Postgres side could not be proven (the main risk, ADR092 D3 property 2's superuser-via-extension-script path, is not closed and the PG18 operand image did not finish pulling to test it live), so the switch stays off (§ 验证记录 2026-12-31). The gate is now the user's choice among the options in § 验证记录 2026-12-31 (`/unblock w4`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Diagnose on production why a new Database's public certificate never issues — **DONE** | 30m | — |
| [t002](t002.md) | Restore issuance for new public databases, with a guard so QA churn cannot exhaust it again | 1h30m | t001 |
| [t003](done/t003.md) | Say on the Connections card, REST and GraphQL when the publicly trusted certificate is pending or failed — **DONE** | 45m | t001 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](t007.md) | Closeout (live replay on production) | 20m | t002, t005, t006 |

## Definition of done

All on production, workspace `bex-canary`, on a Free Postgres created from New → New Postgres with Public access on (the default):

1. **Trusted within minutes.** No later than 5 minutes after the database reads Available, `openssl s_client -starttls postgres -connect <id>.db.bex.co:5432 -servername <id>.db.bex.co` shows a Let's Encrypt issuer (or the chosen public CA) with `Verify return code: 0`. Round 253 still showed `issuer=OU=<workspace>, CN=<id>` 18 minutes after creation.
2. **Render's connection info.** `GET /v1/postgres/<id>/connection-info` returns `externalConnectionString` with no `sslmode` and no `serverCaCertificate`, and `psqlCommand` is `PGPASSWORD=… psql -h <id>.db.bex.co -U <user> <db>`. GraphQL agrees.
3. **A copied URL connects.** Copy External connection string, then `psql "$(pbpaste)" -c 'select 1'` on a machine with no `~/.postgresql/root.crt` and no `PGSSLROOTCERT` returns `1`. Round 253 got "root certificate file "/Users/…/.postgresql/root.crt" does not exist".
4. **Pending is visible.** Between Available and trusted, the Connections card says a publicly trusted certificate is being issued and how to connect meanwhile. REST and GraphQL carry the state.
5. **Key Value too.** A new public Key Value's external endpoint accepts TLS with a publicly trusted certificate no later than 5 minutes after it reads Available: `redis-cli --tls --sni <id>.kv.bex.co -h <id>.kv.bex.co -p 6379 PING` answers `NOAUTH Authentication required.`, and a copied External URL answers `PONG`. Round 254's store had no TLS listener at all 10 minutes after creation (`SSL_connect failed: unexpected eof while reading`). Round 251's store, created at 01:57, connected within a minute.
6. **Fixtures.** Every fixture is deleted, and each GET answers 404.

## Source + Goal linkage

- **Source:** live `/qa-find-bugs w4` loop, round 253, 2026-11-13 02:23–02:42 UTC (`muse.env`, workspace `bex-canary`; pin `8acf1d116941`). The probes are under § Finding.
- **Governing docs:** [ADR009](../../../../docs/ADR009-postgresql-management.md) § Publicly trusted server certificates (w2/m245).
  - "Production sets `letsencrypt-prod`", so "a copied external URL connects with no CA file", as Render's do (`frankfurt-postgres.render.com`, Let's Encrypt).
  - The private-CA contract is for local and dev clusters, or while `status.externalCertificate` is `Pending`.
  - The same section warns: "Let's Encrypt allows 50 new certificates per week per registered domain (`bex.co`) … A `*.db.bex.co` wildcard would lift the bound, but it needs a Cloudflare DNS-01 token … file it as a follow-up if the budget binds."
- **Goal linkage:** Render parity on a core datastore journey (ADR008, ADR018 Postgres row). A user moving from Render pastes the external URL into an app. With `sslmode=verify-full` and a private CA, node-postgres, pgjdbc, Prisma and libpq without a downloaded CA all refuse.
- **Expected outcome:** every new public database connects from a copied URL, as on 2026-11-12 (round 210), and a pending certificate is never silent.
- **Why now:**
  - Major. It breaks the first connection of every new public database since at least 02:23 today.
  - The QA loops create public databases every round, which is exactly the churn ADR009's budget note predicted.
- **Render parity task included (t004):** connection info and the database read are REST, GraphQL, MCP and dashboard surfaces.

## Finding (round 253)

**Fixture:** Free Postgres `qa-20261113-r253-pg` (`dpg-dbr79akhd5js73aueo20`), created from New → New Postgres at 02:23:38, Database name `qa_r253`, user `qa_r253_owner`, Public access on, PostgreSQL 18. It was Available at 02:25:27 and deleted at 02:42 (`DELETE` 204, then `GET` 404).

- **Connection info** (Reveal, then `GET /v1/postgres/dpg-dbr79akhd5js73aueo20/connection-info` at 02:26:32):
  - `externalConnectionString` = `postgresql://qa_r253_owner:…@dpg-dbr79akhd5js73aueo20.db.bex.co:5432/qa_r253?sslmode=verify-full`, and `serverCaCertificate` is present.
  - The psql command reads `PGPASSWORD=… psql 'host=dpg-dbr79akhd5js73aueo20.db.bex.co port=5432 dbname=qa_r253 user=qa_r253_owner sslmode=verify-full'`.
  - The card offers "Download CA certificate" with `PGSSLROOTCERT="/path/to/dpg-dbr79akhd5js73aueo20-ca.pem"`.
- **Served certificate:** `openssl s_client -starttls postgres` → `issuer=OU=tea-daif693dqjvc73e7as3g, CN=dpg-dbr79akhd5js73aueo20`, the same as the downloaded CA's subject.
  - It did not change at any of 18 checks from 02:27:15 to 02:41:11, roughly every 30–45 s. The last check was 17.5 minutes after creation.
- **Client results** (local libpq 18.6):
  - The copied URL as is → `root certificate file "/Users/tianpan/.postgresql/root.crt" does not exist / Either provide the file, use the system's trusted roots with sslrootcert=system, or change sslmode…`.
  - With `PGSSLROOTCERT` set to the downloaded CA: `qa_r253_owner|qa_r253|PostgreSQL 18.6 …`, `CREATE TABLE`, `INSERT 0 2`, `2`.
  - The same URL with `?sslmode=require` → `ok-require`.
- **The regression window.** [w4/610](../../done/610.md)'s round 210 (2026-11-12 16:56–17:10 UTC, pin `77531cc764d3`) recorded `psql "$(pbpaste)"` connecting straight from the copied External connection string, and a psql command of the Render form `PGPASSWORD=<pw> psql -h <id>.db.bex.co -U qa_r210_user2 qa_r210`. That is the `PubliclyTrusted` contract.
- **The code path.** `externalURLQuery` (`lego/backend/internal/postgres/service.go:1185-1186`) returns the Render form only when `d.Status.ExternalCertificate == PubliclyTrusted`. Otherwise it appends `sslmode=verify-full` and the CA. The operator sets `PubliclyTrusted` once the `<db>-public-tls` Certificate is Ready, its chain verifies and CNPG serves it (`lego/operator/internal/controller/database_public_tls.go:154-210`, `:313-331`), and reports failures as the `PublicCertificateReady` condition (`:97-100`, `:210-217`). Neither the REST read nor GraphQL `Database` exposes that state (REST keys: `public` only; GraphQL: `Cannot query field "externalCertificate"`).
- **No code change explains it.** `git log` shows no change to `database_public_tls.go` or `postgres/service.go` between the two pins. `BEX_DB_CLUSTER_ISSUER` is still set in `lego/operator/config/prod/kustomization.yaml:111`.

## Unverified

- **The cause.** No production cluster access this round (no kubeconfig), so the Certificate, Order and Challenge, and the Database's `PublicCertificateReady` reason, were not read. Candidates, in order:
  1. Let's Encrypt's 50-per-week limit for `bex.co`, exhausted by QA churn. Every round creates a public Postgres or Key Value, each a new certificate.
  2. The HTTP-01 solver route for `dpg-*.db.bex.co` on port 80. `curl http://dpg-dbr79akhd5js73aueo20.db.bex.co/.well-known/acme-challenge/x` answered `404 page not found`, which cannot tell a missing solver from an unknown token.
  3. The operator never creating the Certificate.
- **crt.sh** returned `[]` for `%.db.bex.co`, and its Key Value entries stop at 2026-10-07, though round 251's store verified. Its index lags, so it could not count the week's issuance.
- **Key Value as a control.** Round 251's `qa-20261113-r251-kv` (created 01:57) connected with `redis-cli --tls` and no CA file, so a `*.kv.bex.co` certificate issued 26 minutes before this database's did not. That fits candidate 1 (the budget ran out between them) as well as a Postgres-only fault.

## Round 254 corroboration — Key Value is hit harder (2026-11-13 02:47–02:58 UTC, pin `8acf1d116941`)

Two fixtures were created by REST at 02:47:04: Free Postgres `qa-20261113-r254-pg` (`dpg-dbr7k9qshdos73f2f4f0`), and Free Key Value `qa-20261113-r254-kv` (`red-dbr7ka4hd5js73aueoag`, `ipAllowList: [0.0.0.0/0]`, `public: true`). Both were deleted at 02:58 (`DELETE` 204, then `GET` 404). Each endpoint was polled with `openssl s_client` every ~30 s.

| UTC | Postgres issuer | Key Value issuer |
| --- | --- | --- |
| 02:47:14–02:48:48 | none (still creating) | none |
| 02:49:19 → 02:57:32 | `OU=tea-daif693dqjvc73e7as3g, CN=dpg-dbr7k9qshdos73f2f4f0` (private CA), 16 checks | **no peer certificate** (`SSL routines::unexpected eof while reading`), 15 checks |

- **The Key Value read `status: available`, `public: true`** with an `externalHost`, and its dashboard reads Public access Yes. Yet `redis-cli --tls --sni red-dbr7ka4hd5js73aueoag.kv.bex.co … PING` failed at every attempt with `SSL_connect failed: unexpected eof while reading`, the same bare close as a blocked allowlist.
  - Re-saving the allowlist from the dashboard (adding `::/0`, toast "Allowlist updated.") at 02:55:24 changed nothing over the next 66 s. The REST create path is not the cause.
- **Why Key Value has no fallback.** [ADR021](../../../../docs/ADR021-keyvalue-management.md) (lines 92–97): the external listener opens only once cert-manager has written the `<id>-kv-tls` Secret ("Once cert-manager has written the Secret, the operator … runs `CONFIG SET tls-cert-file …`"). With issuance stalled, a new public store's external access is simply off, while every surface says it is public. Postgres at least falls back to its private CA.
- **Control: existing certificates still serve.** The workspace's older `qa-20261110-81b5-kv` (`red-dbpf5q5me2kc73f2l0og`, not created by this run; only its public endpoint's certificate was read) presents `issuer=C=US, O=Let's Encrypt, CN=YR2`, `notBefore=Nov 10 09:36:13 2026 GMT`. So serving works, and **new issuance** for `*.db.bex.co` and `*.kv.bex.co` is what broke. That happened between round 251's store (01:57, trusted within a minute) and round 253's database (02:23).
- **What it does to the cause list.** Both datastore domains fail together, which points away from a Postgres-only operator fault (candidate 3) and toward the shared issuance path: the `bex.co` Let's Encrypt budget (candidate 1) or the cluster's ACME/HTTP-01 solver (candidate 2). t001 still has to read the Orders.
- **Scope added to the tasks:** t002 covers Key Value issuance with the same fix, and t003 also shows the pending state on the Key Value Connections card, REST and GraphQL. A pending public store must not read as reachable.

## Round 283 recheck — issuance works again (2026-11-13 10:41–10:47 UTC, pin `5de3d5bcce8e`)

Two fixtures were created by REST at 10:41:54, each with `ipAllowList: [0.0.0.0/0]`:

- Free Postgres 18 `qa-20261113-r283-pg` (`dpg-dbreisgk58is73auns90`);
- Free Key Value `qa-20261113-r283-kv` (`red-dbreishens8c73fghfb0`).

Both read `available` at 10:44:42 and were deleted afterwards (`DELETE` 204, then `GET` 404). No local `~/.postgresql/root.crt` and no `PGSSLROOTCERT`.

- **Certificates:** both endpoints served Let's Encrypt from the first check, at 10:44:45:
  - Postgres: `subject=CN=dpg-dbreisgk58is73auns90.db.bex.co`, `issuer=C=US, O=Let's Encrypt, CN=YR2`;
  - Key Value: `CN=red-dbreishens8c73fghfb0.kv.bex.co`, `issuer=… CN=YR1`.
  - Both have `notBefore=Nov 13 09:43:47 2026 GMT`. Let's Encrypt backdates `notBefore` by an hour, so issuance came about 1m53s after creation.
- **DoD 1 and 2 hold for this database:**
  - `GET /v1/postgres/dpg-dbreisgk58is73auns90/connection-info` returns `externalConnectionString` = `postgresql://<user>:<pw>@dpg-dbreisgk58is73auns90.db.bex.co:5432/<db>`, with no query string and no `serverCaCertificate` key.
  - `psqlCommand` = `PGPASSWORD=… psql -h dpg-dbreisgk58is73auns90.db.bex.co -U <user> <db>`.
- **DoD 3 holds:**
  - `psql "<copied URL>" -Atc "select 'connected', current_setting('ssl'), version()"` → `connected|on|PostgreSQL 18.6 …`.
  - `?sslmode=verify-full&sslrootcert=system` → `verify-full-system-ok`.
- **DoD 5 holds with the documented SNI:**
  - `redis-cli --tls --sni red-….kv.bex.co -h red-….kv.bex.co -p 6379 PING` → `NOAUTH Authentication required.`
  - The copied URL with the card's `cliCommand` (`redis-cli --sni <host> -u rediss://…`) → `PONG`.
  - `redis-cli -u rediss://…` alone (redis-cli 8.10.1, which sends no SNI from `-u`) → `SSL_connect failed: unexpected eof while reading`. That is the SNI routing ADR021 documents, not this milestone's fault. t004 should still note it: Render's single regional hostname needs no SNI.
- **What it says about the cause:**
  - Issuance failed from 02:23 (round 253) to at least 02:58 (round 254), with no code change, and works again about eight hours later. That fits candidate 1, the Let's Encrypt new-certificate limit for `bex.co`.
  - Since 2025 that limit is a refilling bucket: 50 per 7 days, refilled gradually, about one certificate every 202 minutes. So the two certificates this round got may simply be refill.
  - This is unverified. t001 still has to read the Orders, or the ACME account's rate-limit errors, from the failed window.
  - If the bucket is the cause, the next burst of QA datastores will drain it again within minutes. t002's guard (a `*.db.bex.co`/`*.kv.bex.co` wildcard via DNS-01, or reuse across re-creates) is therefore still needed, and t003's pending-state surface is still owed. Neither could be exercised this round, because the certificate was already trusted.

## Round 286 — stalled again 42 minutes later (2026-11-13 11:23–11:30 UTC, pin `5de3d5bcce8e`)

- **Fixture:** Free Postgres 18 `qa-20261113-r286-pg` (`dpg-dbrf619ens8c73fghhug`), created by REST with `ipAllowList: [0.0.0.0/0]`. It read `available` at 11:24:42. Deleted afterwards (`GET` 404).
- **What was served:**
  - The endpoint served `issuer=OU=tea-daif693dqjvc73e7as3g, CN=dpg-dbrf619ens8c73fghhug` (the private CA) at all 12 checks from 11:24:49 to 11:30:01, roughly every 30 s. The last check was 5m19s after `available`, past DoD 1's 5-minute bound.
  - `connection-info` carried `?sslmode=verify-full` and `serverCaCertificate`.
- **What it adds:** round 283's two certificates, issued at about 10:43, were the last ones for a while. This fixture, about 42 minutes later, got none. That fits a nearly empty refilling bucket (candidate 1) better than a fixed outage window. The round-283 note's reading stands: unverified until t001 reads the ACME errors. QA rounds should keep creating private datastores (`ipAllowList: []`) unless they are probing this milestone.

## Round 304 — still stalled for Key Value at 16:02 (2026-11-13 15:52–16:02 UTC, pin `5de3d5bcce8e`)

- **Fixture:** Free Key Value `qa-20261113-r304-kv` (`red-dbrj4f9ens8c73fghrlg`), created by REST at 15:52:24 with `ipAllowList: [0.0.0.0/0]`. It read `available` and `public: true` at 15:53:08. Deleted at 16:02 (`DELETE` 204, then `GET` 404).
- **What was served:**
  - `openssl s_client -connect red-dbrj4f9ens8c73fghrlg.kv.bex.co:6379 -servername …` answered `unexpected eof while reading` at every check from 15:58:49 to 16:01:57, 9 minutes after `available`. The host resolves (`49.12.20.236`), so only the TLS listener is missing, as in round 254.
  - `GET /v1/key-value/{id}/connection-info` answered, every 15–20 s from 15:53 to 16:02:

    ```
    {"internalConnectionString":"redis://red-dbrj4f9ens8c73fghrlg:6379","externalConnectionString":"","cliCommand":"redis-cli -u redis://red-dbrj4f9ens8c73fghrlg:6379"}
    ```

- **What it adds to t003:**
  - While the listener waits, a public store's `cliCommand` falls back to the internal URL (`KeyValueConnectionInfo`, `lego/backend/internal/keyvalue/service.go:1356-1371`). That command cannot reach the store from outside the cluster, and nothing in the response says the external endpoint is pending.
  - GraphQL `KeyValueConnectionInfo` has the same three fields only (`cliCommand`, `externalConnectionString`, `internalConnectionString`), so the dashboard cannot tell pending from private either.
- **Reading:** the round-286 stall had lasted at least 4.5 h by this check, or it recurred. No certificate request result was read. t001 still owns the ACME errors.

## t001 diagnosis — the bex.co Let's Encrypt budget (2026-11-14 12:26–12:50 UTC)

**Cause: Let's Encrypt's new-certificates-per-registered-domain limit for `bex.co`, exhausted by QA churn of public datastores; cert-manager's failure backoff then stretched each stall past the refill.** Not a solver, routing or operator fault.

- **Issuance works when the bucket has room.** Fixture `qa-20261114-m357-pg` (`dpg-dbs571lgihjc73apv4j0`, Free Postgres 18, public, `0.0.0.0/0`) was created by REST at 12:26:46. In `tea-daif693dqjvc73e7as3g`:
  - Order `dpg-dbs571lgihjc73apv4j0-public-tls-1-42715742` went `pending` (Challenge `pending` for `dpg-dbs571lgihjc73apv4j0.db.bex.co`, HTTP-01) to `valid`; Certificate `dpg-dbs571lgihjc73apv4j0-public-tls` `True` at 45 s, CertificateRequest `True … letsencrypt-prod`.
  - The Database read `status.externalCertificate: PubliclyTrusted`, `PublicCertificateReady=True Issued: the external endpoints serve a publicly trusted certificate`.
  - `openssl s_client -starttls postgres` → `subject=CN=dpg-dbs571lgihjc73apv4j0.db.bex.co`, `issuer=C=US, O=Let's Encrypt, CN=YR1`, `Verify return code: 0 (ok)`. `connection-info` returned `postgresql://dpg_dbs571lgihjc73apv4j0_user:***@dpg-dbs571lgihjc73apv4j0.db.bex.co:5432/dpg_dbs571lgihjc73apv4j0` and `PGPASSWORD=*** psql -h dpg-dbs571lgihjc73apv4j0.db.bex.co -U dpg_dbs571lgihjc73apv4j0_user dpg_dbs571lgihjc73apv4j0`; `psql "<copied URL>"` with no `~/.postgresql/root.crt` → `connected|on`.
  - Deleted at 12:32:34 (`DELETE` 204, `GET` 404). Only one fixture was created, to spend one certificate of the scarce budget.
- **The failed window is out of the cluster's logs.** cert-manager's controller log starts at 2026-11-14 02:32 (pod `cert-manager-7cfc8875f5-kgqzc`, 2d2h old, log rotated); the failed fixtures' Certificates and Orders were deleted with their databases; Loki and Prometheus are not reachable through the API-server service proxy (`dial tcp …:3100: i/o timeout`). Every rate-limit error the retained log holds is for the other registered domain, e.g. `E1114 02:37:56 … "failed to create Order resource due to bad request, marking Order as failed" err="429 urn:ietf:params:acme:error:rateLimited: too many certificates (50) already issued for \"onbex.co\" in the last 168h0m0s, retry after 2026-11-14 03:12:04 UTC"` (37 such lines, all `onbex.co`, w4/650).
- **Certificate Transparency shows the `bex.co` bucket saturated** (certspotter `issuances?domain=bex.co&include_subdomains=true`, 314 issuances; issue time = `not_before` + 1 h):
  - 95 Let's Encrypt `bex.co` certificates in the 168 h before 2026-11-13 02:23 (round 253), 98 before 11:23 (round 286), 99 before 15:52 (round 304). Since 2025 the limit is 50 per 7 days refilled at one per ~202 minutes, so a rolling week tops out near 100: the bucket was empty.
  - Almost all are QA datastores: 21 on 11-10, 26 on 11-11, 25 on 11-12 (`dpg-*.db.bex.co`, `red-*.kv.bex.co`), plus platform hosts (`api`, `dashboard`, `auth`, `oauth`, `router`, `status`).
  - After round 251's store (`red-dbr6t1p7ka5c7395bne0.kv.bex.co`, issued ~01:59) issuance falls to one per refill: 04:33, 08:09, 10:43 (×2, round 283's pair), 13:58, 17:23, then `status.bex.co` at 20:18. Gaps 154–215 min ≈ the 202-minute refill. Round 253 (02:23), 254 (02:47), 286 (11:23) and 304 (15:52) each landed in an empty bucket.
- **Why the stall outlasted the refill.** cert-manager marks the Order failed on the 429 and backs the Certificate off exponentially. A customer service's errored `onbex.co` Certificate on production shows the shape: `Issuing=False reason=Failed "The certificate request has failed to complete and will be retried: … order is in \"errored\" state: Failed to create Order: 429 urn:ietf:params:acme:error:rateLimited: too many certificates (50) already issued …"`, `failedIssuanceAttempts: 7`, `lastFailureTime: 2026-11-14T00:07:08Z`. A refilled token goes to whichever Certificate retries first, often a newer one.
- **Why it was silent.** The operator wrote `PublicCertificateReady=False Issuing: waiting for the publicly trusted certificate to be issued` whatever cert-manager reported, and neither REST nor GraphQL exposed the state.
- **What t002 follows from it.** A per-database certificate cannot fit QA churn in a 50-per-week bucket shared with the platform's own hosts. Render itself serves one wildcard per region (`frankfurt-postgres.render.com`: `DNS:*.frankfurt-postgres.render.com`, issuer `Let's Encrypt YR2`, verify 0, checked 2026-11-14 12:50 UTC). The fix is the `*.db.bex.co` + `*.kv.bex.co` DNS-01 wildcard, which needs a credential bex does not hold: the cluster's only DNS-01 Issuer is `traefik/onbex-dns01`, whose `cloudflare-dns-token` is scoped to `onbex.co` (ADR019), and both zones are on Cloudflare (`rita/ajay.ns.cloudflare.com`).

## What shipped (2026-11-14)

- **t002 (all but the gated wildcard).** The operator names a failed attempt: `PublicCertificateReady` reason `RateLimited` (ACME `rateLimited`) or `IssuanceFailed`, from cert-manager's `Issuing=False/Failed` for the Certificate's current generation (`lego/operator/internal/controller/public_certificate.go`). A public Key Value carries the same condition (`Issued`, `Issuing`, `ListenerStarting`, `RateLimited`, `IssuanceFailed`). The datastore collector exports `bex_datastore_public_certificate_pending_seconds{kind,namespace,name,reason}` (inside the existing `bex_datastore.*` scrape keep), and `PublicCertificatePendingTooLong` fires past 10 minutes (promtool test in `alerts_test.yml`). ADR009 § Publicly trusted server certificates and ADR021 record the budget, the diagnosis, the alert and the gated wildcard design.
- **t003.** `externalCertificate` (`publiclyTrusted` | `pending` | `failed`) and `externalCertificateReason` (a fixed sentence, never the ACME text) on the Postgres and Key Value REST reads, GraphQL `Database`/`KeyValue`, MCP `get_postgres`/`get_key_value`, and both connection-info responses (REST + GraphQL). Postgres Connections card: a pending or failed note saying to connect with the CA below or `sslmode=require` meanwhile, none when trusted. Key Value: the card says the external URL is not reachable yet (pending, or failed and retried), and Details read "Yes (external endpoint opening: certificate pending)" / "Yes (not reachable yet: certificate issuance failed)". en + zh.

## Gate — t002's wildcard (user action)

**Superseded on 2026-12-27:** no token is needed any more, see [解阻记录 2026-12-27](#解阻记录-2026-12-27用户决定unblock-w4-d1). The text below is the earlier ask, kept as history.

Create a Cloudflare API token, **Zone → DNS → Edit** and **Zone → Zone → Read**, **Zone Resources: Include → Specific zone → `bex.co`** only, no expiry or a long one. Store it as `BEX_DATASTORE_DNS_TOKEN` in `.env` (name added to `.env.example` with the wildcard work) and in the GitHub `production-deploy` environment. Then the remaining t002 work is: a namespaced DNS-01 Issuer plus `*.db.bex.co` and `*.kv.bex.co` Certificates (the ADR093 pattern), the deploy step installing the token Secret, and the operator copying the wildcard Secret into each public datastore's namespace instead of ordering a certificate. Widening the existing `onbex.co` token to `bex.co` would also work but couples the two zones' blast radius.

## Round 508 — still stalled for Key Value (2026-11-16 10:57–11:01 UTC, pin `a82eaeec84dd`)

- **Fixture:** a Free Key Value `qa-20261116-r508-kv` (`red-dbte39nv02nc73ebkqtg`), created over REST with `ipAllowList: [{"cidrBlock":"0.0.0.0/0"}]`. It read `available` in 34 s and was deleted afterwards (`204`, then `404`).
- **For 4 minutes after Available** (eight reads, 15 s apart), `GET /v1/key-value/<id>/connection-info` answered:
  - `externalConnectionString: ""`;
  - `externalCertificate: "failed"`;
  - `externalCertificateReason: "The certificate authority's issuance rate limit was reached. Issuance is retried automatically."`
- GraphQL `keyValueConnectionInfo` agreed: the same internal URL and CLI command, and an empty external URL.
- A TCP connect to the external host was refused, so there is no external listener.
- So t003's surfaces report the state correctly, and the gate above (t002's DNS-01 wildcard, which needs the user's Cloudflare token) is still what blocks a new public store's external URL.

## Round 573 — the issuance rate limit still holds 16 h later (2026-11-17 02:43–02:44 UTC, pin `ef7e65cd3f46`)

- **Fixture:** a Free Key Value `qa-20261117-r573-kv` (`red-dbtrulc2dnvc73adrelg`), created over REST with `ipAllowList: [{"cidrBlock":"0.0.0.0/0"}]`. It read `available` in 48 s and was deleted afterwards (`204`, then `404`).
- Once it was available, `GET /v1/key-value/<id>/connection-info` answered:
  - `externalCertificate: "failed"`;
  - `externalCertificateReason: "The certificate authority's issuance rate limit was reached. Issuance is retried automatically."`;
  - an empty `externalConnectionString`.
- **Control:** `qa-20261110-81b5-kv` (`red-dbpf5q5me2kc73f2l0og`, created 2026-11-10, before the limit was hit) reads `externalCertificate: "publiclyTrusted"` on REST, GraphQL and MCP `get_key_value`. So only stores created after the limit are affected.
- The same state as round 508, about 16 h earlier. Every public datastore created since then has no external URL. The gate above (t002's DNS-01 wildcard, which needs the user's Cloudflare token) is unchanged.

## Round 1197 — Postgres still on the private CA (2026-11-18 03:27–03:33 UTC, pin `14eaa71b98e5`)

- **Fixture:** a Free Postgres `qa-20261118-r1197-pg` (`dpg-dbuhmcle7qgs73b349bg`), created over REST (`plan: "free"`, version 16, default allow list `0.0.0.0/0` and `::/0`). It read `available` after 1 min 57 s, with `expiresAt` 30 days out. It was deleted afterwards (`204`, then `404`).
- `GET /v1/postgres/<id>/connection-info`:
  - answered `externalCertificate: "failed"` and `externalCertificateReason: "The certificate authority's issuance rate limit was reached. Issuance is retried automatically."`;
  - gave an `externalConnectionString` of `postgresql://…@<id>.db.bex.co:5432/<db>?sslmode=verify-full`, plus a 688-byte `serverCaCertificate`.
- `openssl s_client -starttls postgres` showed `issuer=OU=tea-daif693dqjvc73e7as3g, CN=dpg-dbuhmcle7qgs73b349bg`.
- With psql 18.6 and no `~/.postgresql/root.crt`:
  - the copied URL fails with `root certificate file "/Users/…/.postgresql/root.crt" does not exist` (DoD 3 is still open);
  - `&sslrootcert=system` fails with `certificate verify failed`;
  - `sslmode=require` connects, and so does `&sslrootcert=<the served serverCaCertificate>`, which also completed a create / insert / select `42` / drop round trip.
- **DoD 4 holds:** after "Reveal connection info", the Connections card reads "Publicly trusted certificate not issued yet. Issuing this database's publicly trusted certificate failed, and bex retries it automatically. The CA path works meanwhile: connect with the CA below or sslmode=require." It also offers "Download CA certificate" with a `PGSSLROOTCERT="/path/to/<id>-ca.pem"` hint.
- So the state is unchanged since round 573, now for Postgres as well as Key Value, about 25 h later. The gate above (t002's DNS-01 wildcard, which needs the user's Cloudflare token) is still what clears it.

## 解阻记录 2026-12-27（用户决定，`/unblock w4` D1）

- **涉及：** t002，以及其后的 t007。**来源：** 用户决定。用户让 agent 用 `cf` 命令行直接添加这两条记录。
- **采用：** `*.db.bex.co` 和 `*.kv.bex.co` 各一张通配符证书，用 DNS-01 签发；验证记录通过 CNAME 委托到 `onbex.co`，由集群里现有的 `traefik/cloudflare-dns-token` 写入。不再需要 `BEX_DATASTORE_DNS_TOKEN`，现有 token 的范围不变（ADR093 D2）。
- **对标依据：** Render 每个区域的数据库共用一张 Let's Encrypt 通配符证书（`*.frankfurt-postgres.render.com`、`*.oregon-postgres.render.com`，2026-12-27 复核）。
- **已完成（2026-12-27 22:52 UTC）：** Cloudflare 的 `bex.co` zone 新增两条 DNS only 的 CNAME。`1.1.1.1`、`8.8.8.8` 和权威服务器都已返回正确结果；`*.db.bex.co` 与 `*.kv.bex.co` 的 A 记录没有变化。

  | 名称 | 指向 |
  | --- | --- |
  | `_acme-challenge.db.bex.co` | `db._acme-challenge.onbex.co` |
  | `_acme-challenge.kv.bex.co` | `kv._acme-challenge.onbex.co` |

- **代价：** 能写 `onbex.co` DNS 的 token 从此也能为这两个数据库域名签证书，token 泄露的影响面随之变大。在 Cloudflare 删掉这两条 CNAME 即可收回。
- **剩余条件：** 无用户动作。这条签发路径还没有实测，由 worker 先在 Let's Encrypt staging 上验证。
- **worker 下一步：** 见 [t002](t002.md) § 剩余步骤 2026-12-27。
- **验收：** DoD 1–6 不变；另外，新建公网数据库或 Key Value 时不再产生新的 Order。

## 验证记录 2026-12-28（worker，`/loopx w4`）

t002 的前置验证（§ 剩余步骤 2026-12-27 的第 1–3 步的 staging 部分）：② 和 ③ 通过，① 未证明。

- **① 私钥边界：未证明（2026-12-28 更正，此前误记为“通过”）。** ADR092 D3 第 2 条的剩余风险未解决。通配符私钥会进入每个公网数据库和 Key Value 的租户命名空间，所以要确认租户读不到它。查过的部分：
  - **Postgres（owner），只在本地 PG 16 镜像上实测，没有测生产镜像。** 在数据库 operand 镜像（`bex-pg16-operand:repro`，PG 16）里以 owner 身份实测：owner 不是 superuser，没有 `pg_read_server_files`/`pg_write_server_files`/`CREATEROLE`。`pg_read_file(<server key>)` → `permission denied for function pg_read_file`；`COPY (…) TO '<file>'` → `permission denied to COPY to a file`；`postgis.gdal_enabled_drivers` 是 `PGC_SUSET`，owner 的 `SET` 被拒。读文件的扩展按 ADR092 的记录也够不到，本次没有实测（[ADR092](../../../../docs/ADR092-postgres-extension-supply.md)：`file_fdw` 要 `pg_read_server_files`，`dblink` 要口令，`pg_duckdb` 的 `LocalFileSystem` 对无 `pg_read_server_files` 的角色禁用）。
  - **Key Value（tenant），只读了代码，没有实测。** 租户用户的 ACL 是 `+@all -@admin` 加几个只读 introspection（`valkeyTenantUserRule`，`keyvalue_controller.go`）：`CONFIG SET`、`MODULE`、`DEBUG`、`REPLICAOF`、`ACL SETUSER` 全是 `@admin`、被拒；`CONFIG GET` 只回配置值、不回文件内容；Valkey 没有租户够得到的「读任意文件」命令（Lua/`FUNCTION` 沙箱无文件系统访问）。私钥只挂进数据存储 Pod。
  - **同命名空间的 service/Shell/Job，只读了 ADR043，没有实测。** 租户 App Pod 以 `automountServiceAccountToken: false` 运行（[ADR043](../../../../docs/ADR043-tenant-namespace-isolation.md) D8，w7/m2），拿不到读 Secret 的 API 权限；TLS Secret 只挂进数据存储 Pod，不挂进 App Pod；租户不写原始 Pod spec（operator 写、admission 约束），受管数据存储 Pod 没有提供给租户的 Shell，这一点是推断。
  - **结论：** 不能说租户读不到。没有解决的是 ADR092 D3 第 2 条：允许列表里的扩展，其安装脚本以 superuser 身份在 owner 能控制的 schema 里运行。这个风险当初被接受时，每个 Pod 里只有自己那个数据库的私钥；换成通配符后，一次泄露就能冒充所有客户的数据库地址。是否接受由用户决定。
- **② 现有 token：有效、仍只限 `onbex.co`。** 从 `traefik/cloudflare-dns-token`（2026-12-19 轮换过的那把）取出 token，不打印其值：Cloudflare `/user/tokens/verify` 回 `active`；`zones?name=onbex.co` 可见、`zones?name=bex.co` 不可见。所以轮换后的 token 仍有 `onbex.co` 的 DNS 编辑权，`*.onbex.co` 的 2027-02 续期不会因 token 失效而失败。（已写入 ADR093 D2。）
- **③ 签发路径：Let's Encrypt staging 实测签通。** 在生产集群 `traefik` 里临时建了一个 staging Issuer（`selector.dnsZones: [db.bex.co, kv.bex.co]`、`dns01.cnameStrategy: Follow`、用现有 `cloudflare-dns-token`）加一张 `*.db.bex.co` 的 Certificate：约 90 秒达到 Ready，签发者 `(STAGING) Let's Encrypt`、`subject=CN=*.db.bex.co`、SAN `DNS:*.db.bex.co`。cert-manager 跟随 CNAME 把 TXT 写到 `db._acme-challenge.onbex.co`（用 onbex token），校验后自动清掉。全部临时对象（Issuer、Certificate、两个 Secret）已删除、确认不存在。`kv.bex.co` 走完全相同的机制（其 CNAME `_acme-challenge.kv.bex.co` → `kv._acme-challenge.onbex.co` 已解析）。
  - 这证明了签发机制：token 的 `onbex.co` DNS 写权、CNAME 委托、`cnameStrategy: Follow` 和这套 Issuer 配置都成立。接下来换正式环境只需把 server 换成 LE prod。

## 重新打开 2026-12-28（`/pm unblock`，验证结论）

- **涉及：** t002、t007。**来源：** 已验证的证据；此前的 `blocked/` 没有写出 worker 无法清除的门槛，不成立。
- **保留的证据：** 现有 token 有效；staging 已通过 CNAME 委托签出 `*.db.bex.co`。`*.kv.bex.co` 没有单独实测。
- **worker 下一步：** 完成 t002 第 3–6 步。Issuer 和两张 Certificate 只在 `traefik` 命名空间，可以直接上线。operator 复制通配符 Secret 的功能默认关闭，关闭时每个数据存储照旧使用自己的证书。
- **剩余门槛（用户决定）：** 是否接受 ADR092 D3 第 2 条的剩余风险延伸到通配符私钥。决定之前不打开复制开关。
- **与 w4/m326 的关系：** 没有先后依赖，不动 stash `loopx/w4/m326`。

## 实现记录 2026-12-28（worker，`/loopx w4`）

t002 第 3–6 步的代码已写完，复制开关在生产上是关的：

- **签发。** `deploy/gitops/charts/datastore-wildcard-tls`：`traefik/datastore-dns01` Issuer 和 `db-wildcard`、`kv-wildcard` 两张 Certificate，只有生产 overlay 引用。
- **复制（默认关闭）。** `lego/operator/internal/controller/wildcard_tls.go`，由 `BEX_DB_WILDCARD_TLS_SECRET`、`BEX_KV_WILDCARD_TLS_SECRET` 分别打开。不设置时行为与今天相同，所以配置先于 operator 镜像同步也不会让任何数据存储丢证书。
- **门禁。** 原检查允许新的 Issuer 使用该 token，其余引用仍然拒绝；新增 `datastore-wildcards-stay-in-traefik.sh`，生产上一旦打开任一开关就失败，直到用户决定。
- **文档。** ADR009 写明打开和关闭的步骤、ADR021、ADR093 D2 与影响面。
- **打开之前还缺：** 用户的决定（上面 ①）；给 operator 在 `traefik` 里读那个 Secret 的 Role，今天没有这个权限；Key Value 续期后不换证书的问题已在 2026-12-28 修好（[w4/882](../../done/882.md)）。

## 决定 2026-12-29（用户：是否打开通配符复制）

**已上线，`b7a4922d20`：** 生产上的 Let's Encrypt 正式环境在 02:45 UTC 签出两张证书（`traefik/db-wildcard`、`traefik/kv-wildcard`，签发者 `YR2`，到期 2027-03-29，自动续期从 2027-02-27 开始），从 Argo CD 同步到 Ready 约 90 秒。`*.kv.bex.co` 至此也实测通过。operator 对这两个 Secret 的 `get` 权限为 `no`，复制开关未设置。

**现在的影响：** 每个公网数据存储照旧自己申请证书，仍受 `bex.co` 每周 50 张的限制。检查时生产上有 4 张这样的证书，全部 Ready，没有一张被限流；但限额再次用完时，新建的数据存储还会像 2026-11-13 那样等几个小时。

**请选一个：**

- **a. 打开。** 新建公网数据存储不再申请证书，几分钟内可用。代价：能冒充所有客户数据库地址的私钥会进入每个公网数据存储所在的租户命名空间，而“租户读不到它”没有被证明（§ 验证记录 2026-12-28 的 ①）。Key Value 续期后不换证书的问题已在 2026-12-28 修好（[w4/882](../../done/882.md)）。
- **b. 先补上证明，再决定（worker 建议）。** 同意一个 worker 在生产所用的镜像上检查这条边界，包括 ADR092 D3 第 2 条留下的扩展安装脚本风险，以及 Key Value 和同命名空间的工作负载；结论写回本节。
- **c. 不打开。** 保留每个数据存储一张证书和每周 50 张的限制，本里程碑的完成标准需要相应修改。

**决定之后：** 选 a 时按 ADR009 § Let's Encrypt budget 的 “To turn a copy on” 操作（环境变量、`traefik` 里只读那个 Secret 的 Role、同时修改 `datastore-wildcards-stay-in-traefik.sh`），然后由 t007 在生产上复核 DoD 1–6。

## 解阻记录 2026-12-31（用户决定，`/unblock w4` D2）

涉及 t002、t007。

- **来源：** 用户在 § 决定 2026-12-29 的选项中选了“先验证再打开”（b，并预先同意验证通过后执行 a）。
- **采用：** worker 在生产所用的镜像上，以客户身份尝试读取私钥。
  - **读不到：** 直接打开复制开关，不再问用户。
  - **读得到，或无法证明读不到：** 开关保持关闭，每个数据存储继续各自申请证书；把结果和一个“私钥不进入客户 namespace”的方案写进本节，再停放给用户选。
- **理由与对标：** Render 的公网数据库使用区域共用的通配符证书，客户新建后立即可用（2026-12-31 核实：`*.oregon-postgres.render.com`、`*.frankfurt-postgres.render.com`，签发者 Let's Encrypt）。所以目标是共用证书；但一把私钥能冒充所有客户的数据库地址，先证明边界再打开。
- **约束：** 用户曾在 w8-routine/m87 否决由 SNI proxy 终止 TLS。备选方案如果要用它，必须写明这一点，由用户重新决定；还要写明对 SCRAM channel binding 的影响。
- **剩余 gate：** 无。
- **worker 下一步：** 按 t002 § 剩余步骤 2026-12-31 验证，再由 t007 收尾。

## 验证记录 2026-12-31（worker，`/loopx w4`）

按 t002 § 剩余步骤 2026-12-31 在生产 digest 上验证私钥边界。**结论：未证明租户读不到通配符私钥。** 按用户 2026-12-31 决定的第 3 支（读得到或无法证明读不到），复制开关保持关闭（生产上 `datastore-wildcards-stay-in-traefik.sh` 已强制 `BEX_DB_WILDCARD_TLS_SECRET`/`BEX_KV_WILDCARD_TLS_SECRET` 为未设置），每个数据存储继续各自申请证书；备选方案见下，停放给用户选。

**威胁模型：** 打开后每个公网数据存储所在的租户命名空间会挂进一把能冒充所有 `*.db.bex.co` / `*.kv.bex.co` 的通配符私钥。CNPG 通过 `spec.certificates.serverTLSSecret`（`database_public_tls.go:52,157`）把它挂进 Postgres Pod 文件系统。只要数据库 owner 能提权到 superuser，就能用 `pg_read_file` / `COPY … FROM PROGRAM` / `lo_import` 读出它。所以边界的关键在“owner 能否提权到 superuser”。

**在生产 digest 上实测了什么：**

- **Key Value 数据面 —— 在与生产 pin 字节相同的 digest 上实测通过（无租户读文件路径）。** `valkey_version 8.1.9`，`@sha256:a038175878d6…`（即 `kvDefaultImage`；本地已有同 sha256 的 `valkey/valkey@sha256:a038175878d6…`，内容字节相同）。用生产的租户 ACL（`valkeyTenantUserRule`：`on ~* &* +@all -@admin +config|get +client|list +slowlog|get +slowlog|len`）建用户后，以该用户实测：
  - 每个 @admin 动词都被拒：`CONFIG SET`、`ACL SETUSER`、`ACL GETUSER`、`ACL LIST`、`REPLICAOF`、`SLAVEOF`、`SHUTDOWN` 回 `NOPERM`，`MODULE LIST` 回 `NOPERM`，`MODULE LOAD`、`DEBUG SLEEP`、`DEBUG OBJECT` 回“命令不允许（需本地连接/配置）”。
  - `CONFIG GET dir`/`save`/`tls-key-file` 只回配置值（键文件的路径字符串，不是内容），没有回文件内容的命令。
  - Lua 沙箱：`io`、`loadfile`、`dofile` 都是 "nonexistent global"，`os.execute` 为 nil；`FUNCTION LOAD` 允许但同样在无文件系统访问的沙箱里。
  - 所以在这个 digest 上，Key Value 的**数据面**没有租户读取被挂私钥的路径。
- **Postgres —— 未能在生产 digest 上实测（本会话环境限制，计为未证明）。** 生产 operand 镜像 `18.7-postgres-f52e1cb7cf…@sha256:f86e57c0…`（约 1GB+）从 ghcr.io 拉取两次、各等约 15–20 分钟都没拉完，探针没跑起来。探针（写好、未执行）本要在 PG18 digest 上以非 superuser owner 实测 `pg_read_file`/`pg_read_binary_file`/`COPY TO|FROM PROGRAM`/`COPY TO file`/`lo_import`/`ssl_key_file` 的基线拒绝，以及 ADR092 D3 第 2 条的提权 lure。

**未测、按“未测即未证明”计为未证明的部分：**

- **ADR092 D3 第 2 条的提权路径（Postgres，主要风险）没有被关闭。** 生产 gate `deploy/pg-operand/check.sh`（339–399 行）的敌意覆盖只有一个 `format()` lure，且只打 bex 自己的 after-create 脚本与“装进 lure schema”的安装；它**不覆盖**上游安装脚本里其他被无限定引用的函数/运算符/类型/cast、`ALTER EXTENSION … UPDATE` 在敌意 schema 下的路径、以及 31 个扩展 × 7 个大版本的完整敌意矩阵。ADR092 D3 第 2 条本身记着这条残余风险是开着的（“PostgreSQL 不会针对敌意 schema owner 审查非 trusted 模块的脚本，这正是它们不被标 `trusted` 的原因之一”），而它当初被接受时每个 Pod 里只有自己那个库的私钥。
- **Key Value：** 只实测了数据面，且只在 `8`（8.1.9）digest 上；`7` digest、以及同命名空间/磁盘/Secret File 面都没实测。
- **同命名空间的服务、Shell、Job、磁盘、Secret File（Postgres 与 Key Value）：** 只从 [ADR043](../../../../docs/ADR043-tenant-namespace-isolation.md) D8（App Pod `automountServiceAccountToken:false`、TLS Secret 只挂进数据存储 Pod）与 operator 的 Pod spec 推断，未在生产 digest 上实测“读不到/挂不到那个 Secret”。

因此“租户读不到通配符私钥”未被证明。开关保持关闭。（没有在本次发现任何可直接利用的 owner→superuser 步骤，故不新立安全条目；ADR092 D3 第 2 条的残余风险本就已登记。）

### 备选方案（私钥不进入租户命名空间 / 不让一把私钥能冒充所有客户）

目标：公网数据存储新建后几分钟内就有公开受信证书（对标 Render 区域共用通配符），同时不让“一把私钥冒充所有 `*.db.bex.co` / `*.kv.bex.co`”落到任何租户能读到的地方。今天的数据面是 `bex-pg-sni-proxy` 按 SNI 透传、TLS 在数据存储 Pod 终止，所以 Pod 必须持有私钥。

1. **在共享 SNI proxy 上终止 TLS（私钥只在系统命名空间）。** 通配符私钥只放在系统命名空间的 proxy，终止后在集群内部重连后端，租户 Pod 永不持有它。
   - **用户已否决：** w8-routine/m87（用户 2026-11-01 决定）拒绝由共享 proxy 持有全部 tenant 私钥、在内存看明文 SQL 来终止 TLS，保留 passthrough 信任边界。要走这条必须由用户重新决定。
   - **破坏 SCRAM channel binding：** `tls-server-end-point` 绑定对客户端协商到的服务端证书做散列（w8-routine/m87 design.md 第 19 行）。TLS 在 proxy 终止后，Postgres 后端看不到那张证书，请求 channel binding 的客户端（libpq `channel_binding=require`，及服务端通告 `SCRAM-SHA-256-PLUS` 时默认的 `prefer`）会失败或静默失去对中间人的防护。Render 在 Postgres 上终止 TLS、会通告 channel binding，所以这是安全/对标倒退；也改变旧式 cancel 行为（ADR009 第 104 行）。
2. **每租户一个只读该 Secret 的终止代理 Sidecar。** 私钥挂进独立代理 Pod（非数据库 Pod），终止 TLS 再连本地后端；数据库 Pod 的 owner 即使提权也读不到（不同 Pod 文件系统）。但私钥仍进租户命名空间（多了攻击面），且同样**破坏 channel binding**，w8-routine/m87 的否决精神也适用，需重新决定。
3. **保留每库一证（各自一把私钥），另解速率限制（worker 建议）。** 不共用通配符：每个 Pod 只有它自己那张证书的私钥 —— 这正是 ADR092 D3 当初接受残余风险时的威胁模型（一把私钥只能冒充它自己那个库，而那库本就归该 owner），**跨租户冒充影响面为零**，且 channel binding 保持不变。速率限制改用别的办法：把数据存储签发迁到对“每注册域每周 50 张”没有该上限的 ACME CA（Google Trust Services / ZeroSSL）或为 `bex.co` 申请更高配额；或让数据存储用单独的注册域，不与平台主机共用那只桶。代价：仍是每库一证，首证要等 CA 1–2 分钟，但不再因 `bex.co` 桶耗尽卡几小时。

**请用户选（对应 § 决定 2026-12-29 的 a/c/d，加上新选项 b）：**

- **a. 接受残余风险，打开通配符复制**（新建零等待；一把私钥进入每个租户命名空间，ADR092 D3 第 2 条的 owner→superuser 残余风险未被证伪）；
- **b. 路线 3**（每库一证 + 换 CA/提配额；跨租户影响面为零，首证等 CA 1–2 分钟）——**worker 建议**；
- **c. 路线 1 或 2**（私钥只在系统/代理侧；需重新批准 w8-routine/m87 的 TLS 终止，且破坏 SCRAM channel binding）；
- **d. 维持现状**（每库一证 + `bex.co` 桶；桶耗尽时新建要等几小时，本里程碑完成标准需相应放宽）。

决定由 `/unblock w4`。
