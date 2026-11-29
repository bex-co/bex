# w6 · m722 — An external Postgres client the edge cannot route reads Render's FATAL, not a bare close

**Worker:** worker6 **Goal:** a client that reaches `*.db.bex.co` without TLS, or with TLS but no server name, reads the PostgreSQL error Render names (`SSL/TLS required`, `No SNI information found`) instead of "server closed the connection unexpectedly", and a client that asks for GSSAPI encryption first is told `N` and goes on, as PostgreSQL tells it. **Status:** blocked (t001–t003 done in `59ee54a668`; waiting for production pin to carry `59ee54a668` for t004–t008)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A plaintext StartupMessage reads `FATAL: SSL/TLS required`; a GSSENCRequest reads `N`](done/t001.md) — **DONE** | 1h | — |
| t002 | [A ClientHello with no server name reads `FATAL: No SNI information found`](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [Amend ADR009 and ADR018](done/t003.md) — **DONE** | 20m | t002 |
| t004 | [Production check: each refusal reads its message, and the copied URL still connects](t004.md) | 45m | t003 |
| t005 | [Render parity](t005.md) | 30m | t004 |
| t006 | [Simplify](t006.md) | 20m | t005 |
| t007 | [Test coverage](t007.md) | 45m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

## Definition of done

- On production, against a public free Postgres in `bex-canary` (disposable):
  - `psql "postgresql://<user>:<pass>@<id>.db.bex.co:5432/<db>?sslmode=disable"` prints `FATAL:  SSL/TLS required`.
  - `psql "host=<the edge's IPv4> port=5432 user=<user> dbname=<db> sslmode=require"` (no server name) prints `FATAL:  No SNI information found`. With libpq's default `sslmode=prefer` the output carries that line and then its plaintext retry's `SSL/TLS required`.
  - A raw GSSENCRequest reads the single byte `N`, and the same connection then completes an SSLRequest and a normal login.
  - The copied external URL still connects and runs `SELECT 1`. A hostname with no route, a source outside the allowlist and a legacy CancelRequest are still closed without a reply.
- Tests in `lego/operator/cmd/pg-sni-proxy` cover each branch, including a no-SNI client holding its handshake slot until the reply, an oversized or slow StartupMessage closed without a reply, and the refusal metric.
- ADR009 and ADR018 record the behavior.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-11-27 (connecting to a managed Postgres from outside, read at `badb519425`), item 1, filed by `/pm them to w6` (renumbered from `m713` to `m722` on 2026-11-29 due to collision with `w4/m713`).
- **bex today:** `handleConn` in `lego/operator/cmd/pg-sni-proxy/main.go` (lines 503–534 at `6fa6b04860`) returns without writing a byte in two cases:
  - The first 8 bytes are neither an SSLRequest nor a TLS record. That covers a plaintext StartupMessage, a GSSENCRequest and a CancelRequest alike (`unknown protocol header, closing`).
  - The ClientHello carries no SNI (`no SNI in ClientHello`).
  - On production on 2026-11-11, `sslmode=disable` read "server closed the connection unexpectedly". [w4/586](../../../w4/done/586.md) recorded "the bare close is not filed".
  - [w9/m164](../../../w9/done/m164/README.md)'s goal already said a refused client "is told so, never dropped with a bare TLS EOF".
- **Render** ([render.com/docs/postgresql-creating-connecting](https://render.com/docs/postgresql-creating-connecting), read 2026-11-26):
  - "Render rejects external connections that set `sslmode=disable`."
  - The troubleshooting entry `"FATAL:  No SNI information found"` says to connect with "your database's full external connection URL, _not_ an IP address".
  - Users report psql reading `FATAL: SSL/TLS required` ([community.render.com/t/ssl-tls-required/1022](https://community.render.com/t/ssl-tls-required/1022/3)).
  - PostgreSQL itself answers a GSSENCRequest with `N` when it does not offer GSSAPI encryption, and the client goes on with the same connection.
- **Kept as it is:**
  - **A source outside the allowlist:** Render's refusal reads as a timeout or an EOF too ([community.render.com/t/postgresql-connection-issues/15304](https://community.render.com/t/postgresql-connection-issues/15304), [render-oss/render-mcp-server#6](https://github.com/render-oss/render-mcp-server/issues/6)).
  - **An unknown hostname:** answering it would tell anyone which names exist.
  - **A legacy CancelRequest:** a user-signed difference ([ADR009 § TLS passthrough and query cancellation](../../../../docs/ADR009-postgresql-management.md#tls-passthrough-and-query-cancellation-w8m87-user-decision-2026-11-01), w8/m87).
- **Trust boundary:** the no-SNI reply terminates TLS only for a connection that names no database, with a certificate the process generates for itself at start. The proxy holds no tenant key and sees no tenant traffic, so ADR009's passthrough contract is unchanged.
- **Precedent:** [w8/m562](../../../w8/done/m562/README.md) answers a refused Key Value client in Render's words after a TLS handshake.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); ADR009 §3 and §7, which say the edge accepts nothing but TLS.
- **Expected outcome:** a user who reads Render's troubleshooting page finds the cause from the message bex prints, instead of a generic EOF.
- **Why now:**
  - libpq's default `prefer` turns a failed attempt over TLS into a plaintext retry (`CONNECTION_FAILED()` after an ErrorResponse, then `select_next_encryption_method`; `src/interfaces/libpq/fe-connect.c`, REL_18_STABLE), and today that retry ends in the same bare close: see § Verified, case 2b.
  - A client that asks for GSSAPI encryption first cannot connect at all. libpq sends a GSSENCRequest first when it is built with GSSAPI and finds a Kerberos credential cache (`gssencmode=prefer`, the default). When the server closes instead of answering, libpq 18 takes `error_return` (`fe-connect.c`, the `CONNECTION_GSS_STARTUP` read) and does not fall back to SSL.
  - The m562 code and tests are fresh to copy from.
- **Render parity:** included, because this is tenant-visible wire behavior (the w6/m639 precedent). No REST, GraphQL, MCP or dashboard field changes, so the task checks Render's page again, the ADR018 row and the user-facing connection docs.

## Verified on production (2026-11-27, `/pm` filing)

A psql 18.6 client on a workstation outside the cluster connected to the edge `49.12.20.236`, which every `*.db.bex.co` name resolves to. The proxy refuses all of these before it reads a server name, so the probe used a hostname that routes nowhere, `w6-m713-probe.db.bex.co`. No credentials were used, and nothing was created.

| case | what the client sent | what it got |
| --- | --- | --- |
| 1 | `sslmode=disable` (plaintext StartupMessage) | `server closed the connection unexpectedly` |
| 2 | the edge IP, `sslmode=require` (ClientHello with no SNI) | `SSL error: unexpected eof while reading` |
| 2b | the edge IP, default `prefer` | the same EOF, then the plaintext retry's `server closed the connection unexpectedly` |
| 3 | a raw GSSENCRequest (8 bytes, 80877104) | the connection closed after 0.17 s with no byte |
| 3c | a raw SSLRequest (control) | `S` after 0.17 s |
| 4 | a raw CancelRequest | the connection closed with no byte (stays so: w8/m87) |
