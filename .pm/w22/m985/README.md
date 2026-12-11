# w22 · m985 — Render's SDKs' Key Value provider works on bex: a password Render's TypeScript SDK can parse, walked inside and outside a bex service

**Worker:** worker22 **Goal:** `render.experimental.key_value` (Python) and `render.experimental.keyValue` (TypeScript), as both SDKs' READMEs document them, provision, find, sync and connect to a bex Key Value from outside bex and from inside a bex service. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | New Key Value passwords use only letters and digits, so the TypeScript SDK's connection-string regex matches every new store | 1h | — |
| [t002](t002.md) | `render-sdk-compat.sh` walks both SDKs' Key Value provider from outside bex: provision, find, sync, connect over TLS | 1h30m | t001 |
| [t003](t003.md) | From inside a bex service: a free Python web service in `bex-canary` connects with the provider over the internal URL | 1h | t002 |
| [t004](t004.md) | Production walk and the ledgers: the CLI checklist, ADR018's Key Value row, ADR021 | 45m | t002, t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t007 |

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

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-10 (fourth run), item 2. Filed by `/pm them to w22` at `origin/main` `784d969b76`.
  - **The TypeScript SDK refuses a password with `-`.** `@renderinc/sdk@1.15.0` parses a connection string with `/rediss?:\/\/(([\w.~_-]+):([\w.~_]+)@)?([\w.~_-]+):([0-9]+)/` (`dist/experimental/keyValue/provider.js:7`). The password class `[\w.~_]` has no `-`.
  - **bex's passwords can contain `-`.** They come from `credpw.Generate` (`lego/types/credpw/credpw.go`): 24 random bytes in base64url, 32 characters, minted by the operator at `lego/operator/internal/controller/keyvalue_controller.go:603`. The chance that one of them holds a `-` is 1 − (63/64)^32 ≈ 39.6%.
  - **Reproduced in node:** `rediss://red-d4abc:Q9x-Zk3pLm8@frankfurt-keyvalue.onbex.co:6379` does not match, so `newClient` and `connectionInfo` throw "The Key Value connection string was in an unexpected format".
  - **Python is unaffected.** Its regex allows `-` (`render/experimental/key_value/provider.py`, `_CONNECTION_RE`).
  - **What the TypeScript regex implies:** Render's own passwords never contain `-`, or the SDK would fail on Render too.
  - **Documented and never run:** both SDK READMEs document the provider: find or create by name, sync plan, `maxmemoryPolicy` and `ipAllowList`, wait for `available`, and use the internal URL when `RENDER=true`. No bex check has run it (`python3 scripts/pm-search.py KeyValueProvider`: none).
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); Key Value ([ADR021](../../../docs/ADR021-keyvalue-management.md), [ADR018 § Other datastores & storage](../../../docs/ADR018/other-datastores-storage.md)); the SDK as a client to verify ([ADR104 D9](../../../docs/ADR104-sandbox-render-parity.md)).
- **Expected outcome:** code that uses Render's documented Key Value provider runs against bex unchanged, in both languages.
- **Why now:** both SDKs ship weekly (Python 1.10.0 → 1.14.0 between 2026-11-20 and 2026-12-09), and the harness is current with them. The failure is silent until a TypeScript user's store happens to hold a `-`, about two stores in five.
- **Decision state:** new stores get alphanumeric passwords, the parity-sufficient choice. Existing stores keep theirs, because a password "is chosen once and never changes" (w2/m61) and rotating one disconnects every running client. Whether to rotate existing stores is a follow-up variant that needs the user's decision. t004 files it as its own note.
- **Render parity task:** included (t005). The password appears in the connection strings and `cliCommand` that REST, GraphQL, MCP and the dashboard serve.
- **Ship gate:** t001 changes `lego/types` and `lego/operator`. If `/land` runs the real-DB backend suite for it, the suite needs at least 6 GiB free on the shared colima VM's `/var/lib/docker`; 2.5 GiB were free on 2026-12-10.
