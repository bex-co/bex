# w6 · m723 — A TLS 1.2 client connects to a bex Postgres, as Render accepts TLS 1.2 or higher

**Worker:** worker6 **Goal:** every external Postgres hostname accepts TLS 1.2 with Render's ECDHE AEAD suites, as Render's docs promise, and still refuses weaker ones. TLS 1.3 is unchanged, and no database restarts. Today production refuses every TLS 1.2 handshake. **Status:** done (2026-11-29; `2b352ab365`, verified on production pin `16206ec48ba7`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Measure the pooled and replica hostnames](done/t001.md) — **DONE** | 30m | — |
| t002 | [Project the TLS floor and suites on every Cluster, and the suites on every Pooler](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [Amend ADR009 and ADR018](done/t003.md) — **DONE** | 20m | t002 |
| t004 | [Production check: TLS 1.2 connects on every hostname, with no restart](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

## Definition of done

- On production, `openssl s_client -starttls postgres -tls1_2 -cipher <suite> -connect <host>:5432 -servername <host>` completes on the primary, `-pool`, `-ro-<replica>` and `-rp-<replica>` hostnames. The checks run against a pooled `basic-1gb` with 10 GB and one read replica in `bex-canary` (disposable), and against one database that existed before the change.
  - A publicly trusted (RSA) certificate completes with each of Render's three TLS 1.2 suites.
  - A database still on CNPG's private-CA (ECDSA) certificate completes with the three ECDHE-ECDSA counterparts.
  - A CBC suite (`ECDHE-RSA-AES128-SHA256`) and `-tls1_1` are refused, and `-tls1_3` still negotiates TLS 1.3.
- `psql "<external URL>?sslmode=require&ssl_max_protocol_version=TLSv1.2"` reads `TLSv1.2` and its suite from `pg_stat_ssl` for its own `pg_backend_pid()`.
- The pre-existing database adopted the settings on a reload: its instance pods' start times and `restartCount` did not change.
- A unit test pins the projected values for a primary, a replica cluster and a Pooler.
- ADR009 and ADR018 record them.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-11-27 (connecting to a managed Postgres from outside, read at `badb519425`), item 2, filed by `/pm them to w6` (renumbered from `m714` to `m723` on 2026-11-29 due to collision with `w4/m714`), then rewritten to what was verified (`/pm what you have verified to w6`, § Verified below).
- **Render** ([render.com/docs/postgresql-creating-connecting § TLS handshake errors](https://render.com/docs/postgresql-creating-connecting), read 2026-11-26): "Confirm that your PostgreSQL client supports TLS version 1.2 or higher, and that it supports any of the following cipher suites":
  - TLS 1.3: `TLS_AES_128_GCM_SHA256`, `TLS_AES_256_GCM_SHA384`, `TLS_CHACHA20_POLY1305_SHA256`;
  - TLS 1.2: `TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256`, `TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256`, `TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384`.
- **Why bex refuses TLS 1.2:**
  - CloudNativePG v1.30.1's `GlobalDefaultSettings` set `ssl_min_protocol_version` and `ssl_max_protocol_version` to `TLSv1.3` (`pkg/postgres/configuration.go:575–576`). They are defaults, not `MandatorySettings`. Production runs `cnpg-1.30.1-bex.1`, which is that tag plus one extension patch (w21/m606).
  - The production Cluster spec carries both at `TLSv1.3` and no `ssl_ciphers`, and nothing under `lego/operator` sets an `ssl_` parameter.
  - The edge passes TLS through, so PostgreSQL decides.
  - Tenants cannot change it: every `ssl` parameter is operator-managed (`operatorManagedParameterPrefixes`, `lego/backend/internal/postgres/service.go` around line 1807). This is the platform's setting to own, like `max_connections`.
  - PostgreSQL documents `ssl_min_protocol_version` and `ssl_ciphers` as settable only in `postgresql.conf` or on the command line, so a reload applies them.
- **Why the ECDSA suites too:** publicly trusted certificates are Let's Encrypt RSA-2048, so Render's ECDHE-RSA suites fit. A database whose certificate is not yet issued serves CNPG's own ECDSA P-256 certificate, as a `bex-canary` database did on 2026-11-27. Only ECDHE-ECDSA suites can complete with that certificate. Adding them is the parity-sufficient choice, not a user decision: the client range is the same, for the certificate bex happens to serve.
- **The Pooler:** CNPG v1.30.1's Pooler admits `client_tls_ciphers`, `client_tls13_ciphers` and `client_tls_sslmode`, but not `client_tls_protocols` (`AllowedPgbouncerGenericConfigurationParameters`, `internal/webhook/v1/pooler_webhook.go`). So bex can set the suites but not the floor. The floor stays PgBouncer's default, which t001 measures. If that default refuses TLS 1.2, the remaining gap is filed against CNPG, not worked around. Production has no Pooler today.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); ADR009 §3, the External URL contract.
- **Expected outcome:** a client limited to TLS 1.2 that connects to Render also connects to bex, instead of failing the handshake with no message.
- **Why now:** every TLS 1.2 handshake is refused today on every external hostname measured (§ Verified). The fix is one platform parameter pair plus the Pooler's suites. Both reload, so every existing database adopts them without a restart.
- **Render parity:** included. The wire contract changes, and the server settings that the parameter and Insights reads list change value.

## Verified on production (2026-11-27, `/pm` filing)

The probe ran `openssl s_client -brief -starttls postgres` (OpenSSL 4.0.3) from a workstation outside the cluster. It targeted the three public databases in first-party workspaces (bex, `bex-canary`, tian-personal), none of them pooled, and sent each its own server name. Nothing was created, and no credentials were used.

| hostname's certificate | TLS 1.3 | TLS 1.2, each of Render's 3 ECDHE-RSA suites | TLS 1.2, each of 3 ECDHE-ECDSA suites | TLS 1.2, any suite |
| --- | --- | --- | --- | --- |
| Let's Encrypt, RSA-2048 (2 databases) | `TLS_AES_256_GCM_SHA384` | refused: alert 70 `protocol version` | refused: alert 70 | refused: alert 70 |
| CNPG private CA, ECDSA P-256 (the `bex-canary` database) | `TLS_AES_256_GCM_SHA384` | refused: alert 70 | refused: alert 70 | refused: alert 70 |

`kubectl get poolers.postgresql.cnpg.io -A` read none, so no `-pool` hostname could be measured.

### Pooled and replica measurement (2026-11-29, t001)

Created disposable pooled `basic-1gb` (10 GB) Postgres `dpg-dc66rqoleehs73a0k1g0` with one read replica (`rr1`, cluster `dpg-dc66rqoleehs73a0k1g0-r-532cf67c17`) in `bex-canary` (`tea-daif693dqjvc73e7as3g`). Let's Encrypt returned 429 (`bex.co` 50/168 h limit, retry after 2026-11-29T18:31:37Z), so all four hostnames served CNPG's private-CA ECDSA P-256 certificate. Probed with OpenSSL 4.0.3 (`openssl s_client -brief -starttls postgres`) from outside the cluster:

| hostname kind | certificate key | TLS 1.3 | TLS 1.2, 3 ECDHE-RSA AEAD | TLS 1.2, 3 ECDHE-ECDSA AEAD | TLS 1.2, CBC (`ECDHE-*-AES128-SHA256`) | TLS 1.1 (`@SECLEVEL=0:ALL`) |
| --- | --- | --- | --- | --- | --- | --- |
| primary (`dpg-dc66rqoleehs73a0k1g0.db.bex.co`) | CNPG private CA, ECDSA P-256 | `TLS_AES_256_GCM_SHA384` | refused: alert 70 (`protocol version`) | refused: alert 70 | refused: alert 70 | refused: alert 70 |
| `-pool` (`dpg-dc66rqoleehs73a0k1g0-pool.db.bex.co`) | CNPG private CA, ECDSA P-256 | `TLS_AES_256_GCM_SHA384` | refused: alert 40 (`handshake failure`, RSA vs ECDSA cert) | accepted (all 3 suites) | RSA alert 40; **ECDSA CBC accepted** (`ECDHE-ECDSA-AES128-SHA256`) | refused: alert 70 |
| `-ro-rr1` (`dpg-dc66rqoleehs73a0k1g0-ro-rr1.db.bex.co`) | CNPG private CA, ECDSA P-256 | `TLS_AES_256_GCM_SHA384` | refused: alert 70 | refused: alert 70 | refused: alert 70 | — |
| `-rp-rr1` (`dpg-dc66rqoleehs73a0k1g0-rp-rr1.db.bex.co`) | CNPG private CA, ECDSA P-256 | `TLS_AES_256_GCM_SHA384` | refused: alert 40 | accepted (all 3 suites) | RSA alert 40; **ECDSA CBC accepted** (`ECDHE-ECDSA-AES128-SHA256`) | — |

**PgBouncer `SHOW CONFIG` TLS rows on `dpg-dc66rqoleehs73a0k1g0-pooler`:**

- `client_tls_protocols = secure` (default `secure`, changeable: yes) — **PgBouncer accepts TLS 1.2 by default** (TLS 1.2 and TLS 1.3; refuses TLS 1.0/1.1 with alert 70). No CNPG follow-up is needed for `client_tls_protocols`.
- `client_tls_ciphers = default` (default `default`, changeable: yes) — currently admits CBC suites (`ECDHE-ECDSA-AES128-SHA256`), which t002 tightens to the six ECDHE AEAD suites.
- `client_tls13_ciphers = ""` (empty = OpenSSL default TLS 1.3 suites), `client_tls_sslmode = prefer`.

**Fixture kept for t004 (pre-change pod start times & `restartCount`):**

- `bex-canary` (`tea-daif693dqjvc73e7as3g`, disposable fixture `dpg-dc66rqoleehs73a0k1g0`):
  - `dpg-dc66rqoleehs73a0k1g0-1`: `startTime=2026-11-29T18:25:19Z`, `restartCount=0`
  - `dpg-dc66rqoleehs73a0k1g0-pooler-84b868854b-6hvn4`: `startTime=2026-11-29T18:24:45Z`, `restartCount=0`
  - `dpg-dc66rqoleehs73a0k1g0-r-532cf67c17-1`: `startTime=2026-11-29T18:26:24Z`, `restartCount=0`
  - `dpg-dc66rqoleehs73a0k1g0-rp-rr1-75fb7dfb89-qhth9`: `startTime=2026-11-29T18:25:43Z`, `restartCount=0`
- Pre-existing Let's Encrypt RSA-2048 database in `tian-personal` (`tea-da2isimlm39c739m4ofg`, `dpg-dbu98feggh5s73emep10`, `dpg-dbu98feggh5s73emep10.db.bex.co`, `externalCertificate=PubliclyTrusted`):
  - `dpg-dbu98feggh5s73emep10-1`: `startTime=2026-11-27T16:25:19Z`, `restartCount=0`

## Unblock record (2026-11-29)

- **Affected IDs:** `w6/m723` (`t004`–`t008`).
- **Source:** verified evidence (`git merge-base --is-ancestor 2b352ab365 16206ec48ba7` exited 0; newest pin commit `ac1f17281c` pins platform images to `16206ec48ba7`).
- **Scope & rationale:** the production-pin gate (`pin must carry 2b352ab365`) cleared. No scope change; render.com/docs/postgresql-creating-connecting § TLS handshake errors remains the parity target.
- **Remaining gates:** none.
- **Next steps:** run `t004` production checks on kept disposable fixture `dpg-dc66rqoleehs73a0k1g0` and pre-existing `dpg-dbu98feggh5s73emep10`, delete the disposable fixture (`404`), and complete `t005`–`t008`.

### Production check (2026-11-29, t004, pin `16206ec48ba7`)

Production `bex-controller-manager` ran `ghcr.io/bex-co/bex-operator@sha256:63cd5580875ece68c65d030c99781d1d6c141c57a7563dd3f8e083e4374991be` (pin commit `ac1f17281c`, `16206ec48ba7`, carrying `2b352ab365`). After the Let's Encrypt rate limit cleared at 18:31Z, kept disposable fixture `dpg-dc66rqoleehs73a0k1g0` in `bex-canary` (`tea-daif693dqjvc73e7as3g`) served its Let's Encrypt RSA-2048 certificate (`externalCertificate=PubliclyTrusted`); a second public database in `bex-canary` (`dpg-dc695koukphs739apceg`, `externalCertificate=Pending`) still served CNPG's private-CA ECDSA P-256 certificate and was probed read-only. Probed from outside the cluster with OpenSSL 4.0.3 (`openssl s_client -brief -starttls postgres`):

| hostname kind | certificate key | TLS 1.3 | TLS 1.2, 3 ECDHE-RSA AEAD | TLS 1.2, 3 ECDHE-ECDSA AEAD | TLS 1.2, CBC (`ECDHE-*-AES128-SHA256`) | TLS 1.1 (`@SECLEVEL=0:ALL`) |
| --- | --- | --- | --- | --- | --- | --- |
| primary (`dpg-dc66rqoleehs73a0k1g0.db.bex.co`) | Let's Encrypt YR2, RSA-2048 | `TLS_AES_256_GCM_SHA384` | accepted (all 3 suites) | refused: alert 40 | refused: alert 40 (RSA & ECDSA) | refused: alert 70 |
| `-pool` (`dpg-dc66rqoleehs73a0k1g0-pool.db.bex.co`) | Let's Encrypt YR2, RSA-2048 | `TLS_AES_256_GCM_SHA384` | accepted (all 3 suites) | refused: alert 40 | refused: alert 40 (RSA & ECDSA) | refused: alert 70 |
| `-ro-rr1` (`dpg-dc66rqoleehs73a0k1g0-ro-rr1.db.bex.co`) | Let's Encrypt YR2, RSA-2048 | `TLS_AES_256_GCM_SHA384` | accepted (all 3 suites) | refused: alert 40 | refused: alert 40 (RSA & ECDSA) | refused: alert 70 |
| `-rp-rr1` (`dpg-dc66rqoleehs73a0k1g0-rp-rr1.db.bex.co`) | Let's Encrypt YR2, RSA-2048 | `TLS_AES_256_GCM_SHA384` | accepted (all 3 suites) | refused: alert 40 | refused: alert 40 (RSA & ECDSA) | refused: alert 70 |
| pre-existing (`dpg-dbu98feggh5s73emep10.db.bex.co`, `tian-personal`) | Let's Encrypt YR1, RSA-2048 | all 3 TLS 1.3 suites accepted | accepted (all 3 suites) | refused: alert 40 | refused: alert 40 (RSA & ECDSA) | refused: alert 70 |
| private-CA fallback (`dpg-dc695koukphs739apceg.db.bex.co`, `bex-canary`) | CNPG private CA, ECDSA P-256 | `TLS_AES_256_GCM_SHA384` | refused: alert 40 | accepted (all 3 suites) | refused: alert 40 (RSA & ECDSA) | refused: alert 70 |

- **`psql 18.6` (`?sslmode=require&ssl_max_protocol_version=TLSv1.2`) on `dpg-dc66rqoleehs73a0k1g0`:**
  - primary & `-ro-rr1`: `pg_stat_ssl` (`WHERE pid = pg_backend_pid()`) read `t|TLSv1.2|ECDHE-RSA-AES128-GCM-SHA256|128`; `\conninfo` read `TLSv1.2 / ECDHE-RSA-AES128-GCM-SHA256`; `current_setting` read `ssl_min_protocol_version=TLSv1.2`, `ssl_max_protocol_version=TLSv1.3`, and the six-suite `ssl_ciphers`.
  - `-pool` & `-rp-rr1`: `\conninfo` read `TLSv1.2 / ECDHE-RSA-AES128-GCM-SHA256` on the client→PgBouncer leg (`pg_stat_ssl` showed PgBouncer's upstream TLSv1.3 leg to PostgreSQL); PgBouncer `SHOW CONFIG` on `dpg-dc66rqoleehs73a0k1g0-pooler` read `client_tls_protocols=secure` and `client_tls_ciphers` equal to the six-suite list.
- **Zero instance restarts (pod start times & `restartCount` after pin `16206ec48ba7` at 20:40Z):**
  - `dpg-dc66rqoleehs73a0k1g0-1`: `startTime=2026-11-29T18:25:19Z`, `restartCount=0` (unchanged).
  - `dpg-dc66rqoleehs73a0k1g0-r-532cf67c17-1`: `startTime=2026-11-29T18:26:24Z`, `restartCount=0` (unchanged).
  - `dpg-dbu98feggh5s73emep10-1` (pre-existing): `startTime=2026-11-27T16:25:19Z`, `restartCount=0` (unchanged).
  - Poolers rolled once earlier at `19:25:23Z` solely for `app.bex.co/served-certificate` (Let's Encrypt cert issuance), then adopted `client_tls_ciphers` on `16206ec48ba7` via `RELOAD` without rolling (`restartCount=0`).
- **Cleanup:** deleted disposable fixture `dpg-dc66rqoleehs73a0k1g0` (`DELETE /v1/postgres/dpg-dc66rqoleehs73a0k1g0` → 204; `GET` → 404), revoked the disposable API key (`401`), and logged out the QA Kratos session (`ok logged-out`).
