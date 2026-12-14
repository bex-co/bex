# w22 · m985 — Render's SDKs' Key Value provider works on bex: a password Render's TypeScript SDK can parse, walked inside and outside a bex service

**Worker:** worker22 **Goal:** `render.experimental.key_value` (Python) and `render.experimental.keyValue` (TypeScript), as both SDKs' READMEs document them, provision, find, sync and connect to a bex Key Value from outside bex and from inside a bex service. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | New Key Value passwords use only letters and digits, so the TypeScript SDK's connection-string regex matches every new store — **DONE** | 1h | — |
| [t002](done/t002.md) | `render-sdk-compat.sh` walks both SDKs' Key Value provider from outside bex: provision, find, sync, connect over TLS — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | From inside a bex service: a free Python web service in `bex-canary` connects with the provider over the internal URL — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Production walk and the ledgers: the CLI checklist, ADR018's Key Value row, ADR021 — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~5h40m**.

## Definition of done

1. A Key Value store created after this milestone ships has a password of only `[A-Za-z0-9]`; the operator test asserts it over many mints.
2. On production in `bex-canary`, both unmodified SDKs (Python `render-sdk==1.14.0` with `redis`, TypeScript `@renderinc/sdk@1.15.0` with `redis`), run from outside bex:
   - create a store by name with `autoProvision`/`auto_provision` and wait for `available`;
   - find it by name on a second call;
   - change `maxmemoryPolicy` through the provider's sync and wait for `available` again;
   - parse `connectionInfo`/`connection_info`;
   - SET and GET a key over the external `rediss://` URL with TLS verified;
   - and raise when `autoProvision: false` names a missing store.
3. A free web service in `bex-canary` running the Python provider with `RENDER=true` reaches the store over its internal `redis://red-…:6379` URL. The service and the store are deleted afterwards.
4. The CLI checklist has a § Render SDK (Key Value) section with each step's grade, and ADR018's Key Value row cites it. The ledger states how many production stores still have a `-` in their password, as a count only, and points at the follow-up item for them.

## Progress (2026-12-11, `/loopx` worker)

Everything below is in the stash `loopx/w22/m985`: `lego/types/credpw/credpw.go` and its test, `lego/operator/internal/controller/keyvalue_password_test.go`, `scripts/render-sdk-compat.sh` and `scripts/render-sdk-compat/keyvalue.py`, `keyvalue.mjs`, `keyvalue_service.py`, `keyvalue-inside.sh`. It cannot land yet: t001 touches `lego/types`, so `/land` runs the real-DB backend suite, which needs 6 GiB free on the shared colima VM's `/var/lib/docker` (2.5 GiB on 2026-12-11), and nothing else in the stash is worth shipping without it.

- **t001, implemented and verified.** `credpw.Generate` mints 32 characters of `[A-Za-z0-9]` (≈190.5 bits) by rejection sampling over `crypto/rand`: bytes 248–255 are discarded, the rest map to `alphabet[b % 62]`. The alphabet is credpw-wide, not Key Value only: the package exists so both callers share one scheme (its comment says why), and letters and digits need no escaping in either URI. Postgres added-role passwords change with it. A seeded password is kept as given, and existing stores keep theirs.
  - Tests: `credpw_test.go` checks 10,000 mints against `^[A-Za-z0-9]{32}$`, parses each one inside a `rediss://` URL with `@renderinc/sdk` 1.15.0's own pattern (verbatim), and checks that pattern refuses a password with `-`. It also covers rejection and re-reading with a fixed reader, and read errors. `TestKeyValueMintsLettersAndDigitsAndKeepsASeededPassword` (operator, fake client) checks 25 stores' tenant and platform passwords and a legacy connection Secret's `legacy-pass_word-…` kept as the auth password.
  - Mutations (t007): with base64url back, the 10,000-mint test and the operator test fail. Without rejection (`% 62` on every byte), the two rejection tests fail.
  - Runs: `go test ./...` in `lego/types` passes. `go test ./internal/controller/` in `lego/operator` passes with envtest (801 s). `go test ./internal/postgres/` in `lego/backend` passes, but without the real-DB dependencies.
  - Production count for t004's ledger: **3 of the 4** production stores' passwords hold a `-` (counted from their auth Secrets, 2026-12-11).
- **t002, harness written; walked on production, not on `dev-10`.** `SDK_COMPAT_SUITE=keyvalue` (or `all`) runs `keyvalue.py` and `keyvalue.mjs`. It is opt-in because every public store orders its own Let's Encrypt certificate. `dev-10` cannot run it: the shared mock cluster's operator has no Key Value domain, so no store there has an external URL.
  - Production walk on 2026-12-11 at pin `74e0dd66cd07`, in `bex-canary` (`tea-daif693dqjvc73e7as3g`), with a temporary API key minted through the QA user's session. Python ran 09:05Z and TypeScript 09:18Z.
  - These steps pass in both SDKs: provision by name, wait for `available`; find it again with no create or update; sync `maxmemoryPolicy` with a `PATCH`, `available` again; parse `connectionInfo`; `autoProvision: false` on a missing name raises "Unable to locate Key Value named …"; delete, with nothing left behind.
  - **Every SET/GET over the external URL fails** ("Connection closed by server" / "Socket closed unexpectedly"). Each store read `Ready` with `PublicCertificateReady=False`, reason `RateLimited`: Let's Encrypt refused the store's certificate, with "too many certificates (50) already issued for bex.co in the last 168h". `bex-kv-sni-proxy` logged `dial TLS backend … connection reset by peer`, because the regional host re-encrypts to the store's own TLS listener, and that listener waits for the store's certificate. This is [w4/m357](../../../w4/blocked/m357/README.md), parked on a `bex.co` DNS-01 token for a `*.kv.bex.co` wildcard. A way around it, for that item and not for this one: the regional hop could trust a private CA for the backend listener, since new stores advertise only the regional host.
  - When Let's Encrypt has room, the external URL works. At 09:25Z, after the limit's retry time, a probe store (deleted afterwards) got its certificate. It read `creating` until then and answered `PING` 146 s after creation. So the walk can pass whenever the budget has a free slot. While the budget is spent, a new store reads `available` within about 15 s and its external URL refuses every connection.
  - The TypeScript store's password happened to be letters and digits, so `connectionInfo` parsed it. The Python store's held a non-alphanumeric character, which Python's pattern accepts. TypeScript's `newClient` hands the URL to node-redis, which parses it itself, so only `connectionInfo` throws on a `-`.
- **t003, walked on production: passes.** `keyvalue-inside.sh` (run with `SDK_COMPAT_KV_INSIDE=1`, or on its own) ran 2026-12-11 09:14–09:17Z at pin `74e0dd66cd07` in `bex-canary`. It created a free store, then a free web service from `python:3.13-slim` that installs `render-sdk==1.14.0` and `redis` and runs `keyvalue_service.py` with `RENDER_API_URL`'s origin as `base_url`. The service answered `{"render":"true","host":"red-…","port":6379,"scheme":"redis","credentialed":false}` and the value it set, read back. The service and the store were deleted and read 404 afterwards. The Python provider does not depend on t001, so this is DoD 3's evidence; t004 reruns it with the rest.
- **t006:** `/simplify` ran over the stashed diff. **t007:** the mutations above.
- **Not done:** t004 (the ledgers and the follow-up note for the existing stores) and t005 need t001 live on production and an external endpoint that accepts connections; t008 closes out.
- **Next, after `/unblock w22`:** free the disk, pop the stash `loopx/w22/m985` and `/land` it. Once it is live on production, and once a new public store's external endpoint accepts connections (w4/m357), run `SDK_COMPAT_SUITE=keyvalue SDK_COMPAT_KV_INSIDE=1 bash scripts/render-sdk-compat.sh` for t004.

## Unblock record (2026-12-14, `/loopx` worker, verified evidence)

- **Affected:** t001–t003, t006, t007 (the stash `loopx/w22/m985`); t004 next.
- **Disk gate cleared.** `colima ssh -- df -m /var/lib/docker` reads 28520 MiB free on 2026-12-14T02:24Z, above the 6144 MiB `scripts/backend-test-deps.sh` needs for `/land`'s real-DB backend suite.
- **t001's mint shipped through another item.** `fd6e9f6a80` (w22/078, 2026-12-13) made `credpw.Generate` mint 32 letters and digits with `crypto/rand`'s `rand.Int`, uniform over 62 symbols, for Key Value, Postgres owner and added-role passwords. Production's pin `97f461a0ab26` carries it, so every store created on production now gets a password Render's TypeScript SDK parses. The stash's own `credpw.go` (rejection sampling over an `io.Reader`) is dropped for main's, with its rejection tests; its TypeScript-pattern tests and the operator test land on top.
- **The certificate gate did not hold this time.** No `BEX_DATASTORE_DNS_TOKEN` exists in `.env` or the `production-deploy` environment on 2026-12-14 (that environment holds only `BEX_CLOUDFLARE_DNS_TOKEN`, scoped to `onbex.co`), so w4/m357's `*.kv.bex.co` wildcard is still parked. But production's ACME orders showed no rate-limit refusal, and each new public store's external URL served within the provider's first call, so Let's Encrypt's `bex.co` budget had free slots that morning.

## Closeout (2026-12-14, `/loopx` worker)

- **DoD 1:** `credpw_test.go` parses 10,000 fresh passwords with the TypeScript SDK's own pattern, and `TestKeyValueMintsLettersAndDigitsAndKeepsASeededPassword` checks 25 stores' tenant and platform passwords against `^[A-Za-z0-9]{32}$` (t001, t007).
- **DoD 2 and 3:** `SDK_COMPAT_SUITE=keyvalue SDK_COMPAT_KV_INSIDE=1 bash scripts/render-sdk-compat.sh` on production 2026-12-14 02:31:30–02:39:55Z at pin `97f461a0ab26`, in `bex-canary`: Python 7 of 7, the service walk 5 of 5, TypeScript 7 of 7, exit 0. The external SET/GET passed with the certificate and host name verified, and the service and every store were deleted (t004).
- **DoD 4:** `docs/cli-compatibility-checklist.md` § Render SDK (Key Value) grades each step and SDK; ADR018's Key Value row and ADR021 § Provision cite it; 3 of the 4 production stores created before `fd6e9f6a80` still hold a `-`, and [w22/093](../../093.md) asks the user whether to rotate them.
- **Deviation:** the external walk ran on production, not `dev-10`, whose mock cluster has no Key Value domain. The dashboard's copy was checked in code, not in a browser (t005).
- **Durable risk, not this item's:** a run while the `bex.co` budget is spent fails the external SET/GET again until w4/m357's wildcard ships; the suite stays opt-in for that reason.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-10 (fourth run), item 2. Filed by `/pm them to w22` at `origin/main` `784d969b76`.
  - **The TypeScript SDK refuses a password with `-`.** `@renderinc/sdk@1.15.0` parses a connection string with `/rediss?:\/\/(([\w.~_-]+):([\w.~_]+)@)?([\w.~_-]+):([0-9]+)/` (`dist/experimental/keyValue/provider.js:7`). The password class `[\w.~_]` has no `-`.
  - **bex's passwords can contain `-`.** They come from `credpw.Generate` (`lego/types/credpw/credpw.go`): 24 random bytes in base64url, 32 characters, minted by the operator at `lego/operator/internal/controller/keyvalue_controller.go:603`. The chance that one of them holds a `-` is 1 − (63/64)^32 ≈ 39.6%.
  - **Reproduced in node:** `rediss://red-d4abc:Q9x-Zk3pLm8@frankfurt-keyvalue.onbex.co:6379` does not match, so `newClient` and `connectionInfo` throw "The Key Value connection string was in an unexpected format".
  - **Python is unaffected.** Its regex allows `-` (`render/experimental/key_value/provider.py`, `_CONNECTION_RE`).
  - **What the TypeScript regex implies:** Render's own passwords never contain `-`, or the SDK would fail on Render too.
  - **Documented and never run:** both SDK READMEs document the provider: find or create by name, sync plan, `maxmemoryPolicy` and `ipAllowList`, wait for `available`, and use the internal URL when `RENDER=true`. No bex check has run it (`python3 scripts/pm-search.py KeyValueProvider`: none).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); Key Value ([ADR021](../../../../docs/ADR021-keyvalue-management.md), [ADR018 § Other datastores & storage](../../../../docs/ADR018/other-datastores-storage.md)); the SDK as a client to verify ([ADR104 D9](../../../../docs/ADR104-sandbox-render-parity.md)).
- **Expected outcome:** code that uses Render's documented Key Value provider runs against bex unchanged, in both languages.
- **Why now:** both SDKs ship weekly (Python 1.10.0 → 1.14.0 between 2026-11-20 and 2026-12-09), and the harness is current with them. The failure is silent until a TypeScript user's store happens to hold a `-`, about two stores in five.
- **Decision state:** new stores get alphanumeric passwords, the parity-sufficient choice. Existing stores keep theirs, because a password "is chosen once and never changes" (w2/m61) and rotating one disconnects every running client. Whether to rotate existing stores is a follow-up variant that needs the user's decision. t004 files it as its own note.
- **Render parity task:** included (t005). The password appears in the connection strings and `cliCommand` that REST, GraphQL, MCP and the dashboard serve.
- **Ship gate:** t001 changes `lego/types` and `lego/operator`. If `/land` runs the real-DB backend suite for it, the suite needs at least 6 GiB free on the shared colima VM's `/var/lib/docker`; 2.5 GiB were free on 2026-12-10.
