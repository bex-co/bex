# w22 · m1092 — Key Value stores minted before w22/078 get Render's 32 letters and digits, wherever no client can hold the old password

**Worker:** worker22 **Goal:** every Key Value store's password is Render's shape, 32 letters and digits, so Render's TypeScript SDK's `connectionInfo` parses every store's connection string, and no client that worked before stops working. **Status:** blocked (t001, t005, t006 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The operator gives a store a new password of 32 letters and digits when its password has another shape and no client can hold it: no external route, internal authentication off — **DONE** | 2h | — |
| [t002](t002.md) | `bex-canary`'s public `qa-20261110-81b5-kv` gets Render's shape too: bex's own fixture, which t001's rule skips because it is public | 30m | t001 |
| [t003](t003.md) | Production check once the pin carries t001, and the ledgers: ADR021 § Provision, ADR018's Key Value row, the CLI checklist's count | 45m | t001, t002 |
| [t004](t004.md) | Render parity | 20m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~4h30m**.

## Definition of done

1. The operator test shows it. A private store with internal authentication off, cut over to the auth proxy (`status.internalAuthOptional`) and persisted, whose auth Secret holds a password other than `^[A-Za-z0-9]{32}$`, ends with a new password of that shape. Its connection Secret agrees with the new password and its credential revision advances. A public store, a store with internal authentication, a store not cut over and a store with persistence `off` each keep their password. `make test` and `make lint` pass in `lego/operator`.
2. On production, once the pin carries t001, every Key Value store's auth Secret holds 32 letters and digits (a count). Each store given a new password reads Ready with its key count unchanged (compared, not printed). Each `externalUri` in its connection Secret matches `@renderinc/sdk` 1.15.0's connection-string pattern.
3. `bex-canary`'s `qa-20261110-81b5-kv` holds 32 letters and digits. Its connection info, read as the QA user over REST and GraphQL, parses with the TypeScript SDK's `keyValue` `connectionInfo`.
4. ADR021 § Provision says when a store's password changes and why. ADR018's Key Value row and the CLI checklist's § Render SDK (Key Value) count read 0 stores with a `-`.

## Decision (2026-12-14, `/loopx w22`, from Render's docs, the repository rules and production evidence)

- **Affected:** this whole milestone, from inbox note [w22/093](../../done/093.md), which asked the user to choose between rotating the older stores' passwords and leaving them.
- **Source: existing rules and verified evidence, not a user decision.**
  - Render's Key Value docs ([render.com/docs/key-value](https://render.com/docs/key-value), read 2026-12-14) document no way to rotate, reset or change a store's password, by the user or by Render.
  - Render's TypeScript SDK refuses a password with `-`, so Render's own passwords never hold one. w22/078 and w22/m985 found them to be 32 letters and digits.
  - So on Render a store's password has that shape, and a password never changes under a client that holds it.
  - Leaving the older stores keeps a divergence in the workspaces that hold them. No ADR018 sign-off records it, so it cannot stand ([AGENTS.md](../../../../AGENTS.md) Rules).
  - Parity work is never parked on an optional decision. The parity-sufficient choice is a new password that no client holding the old one meets.
- **Production evidence (2026-12-14T03:20Z, read from the KeyValue objects and their `<id>-auth` Secrets; counts and shapes only):**
  - Production holds 4 Key Value stores, all created before `fd6e9f6a80`:
    - `qa-20261110-81b5-kv` in `bex-canary` (`tea-daif693dqjvc73e7as3g`): public, password holds a `-`.
    - `beancount-forum-redis` in `bex` (`tea-d98210cbbpdc73dcrkvg`, bex's own services): private, password holds a `-`.
    - `twenty-redis` in `bex`: private. Its password holds no `-`, but it is not 32 letters and digits either.
    - One store in a customer workspace: private, password holds a `-`.
  - None of the three private stores has internal authentication. All three are cut over to the auth proxy (`status.internalAuthOptional: true`), have no external host, and persist with `journal-snapshot`.
- **Why no client meets the change on those three private stores.**
  - Every internal client goes through `kv-internal-proxy` in `InjectAuth` mode (`lego/operator/internal/kvinternalauth/proxy.go`). It authenticates upstream with the store's own password and accepts any password a client sends. So an internal URL that still carries the old password (written before the cut-over) keeps working.
  - `kv-sni-proxy` routes no store that is not `spec.public` (`lego/operator/cmd/kv-sni-proxy/main.go`), so no external client reaches them at all.
  - The change costs one restart of each store, as any credential change does (ADR021 § 10, "a credential rotation"): a few seconds, with the data kept on disk. The auth proxy also rolls, with its 30 s drain.
  - w22/m985 said that rotating "disconnects every running client". That holds for a public store or a store with internal authentication, not for these three.
- **Chosen behavior:** the operator gives a store a new password of 32 letters and digits only while no client can hold its current one (t001). `bex-canary`'s public fixture is changed as bex's own fixture (t002).
- **Shape:** the rule is "not 32 letters and digits" rather than "holds a `-`". That is the shape Render's passwords have and the one `credpw.Generate` mints, so `twenty-redis` gets a new password too.
- **Variant, not built here:** a public store or a store with internal authentication whose password has another shape would need both passwords accepted for a while. Valkey's ACL can hold two passwords for one user. Production holds no such store once t002 is done, so file that variant only if t003 finds one.

## Source + Goal linkage

- **Source:** promoted from inbox note [w22/093](../../done/093.md), filed by [w22/m985](../../done/m985/README.md) t004 on 2026-12-14. w22/078 (`fd6e9f6a80`) made new stores' passwords 32 letters and digits and kept existing ones. The auth Secret is immutable and is seeded from the legacy connection Secret (`reconcileKeyValueCredentials`, `lego/operator/internal/controller/keyvalue_controller.go`), so nothing replaces an existing password today.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); Key Value ([ADR021](../../../../docs/ADR021-keyvalue-management.md) § Provision, [ADR018 § Other datastores & storage](../../../../docs/ADR018/other-datastores-storage.md)); Render's SDK as a client bex must serve ([ADR104 D9](../../../../docs/ADR104-sandbox-render-parity.md)).
- **Expected outcome:** `render.experimental.keyValue`'s `connectionInfo` parses every store's connection string on bex, older stores included, and no client that connected before this change fails afterwards.
- **Why now:** the TypeScript SDK fails on a store's string only when that store's password holds a `-`. Three of production's four stores do. Two are bex's own, and bex-canary's fixture is the one the SDK walk runs against.
- **Render parity task:** included (t004). The new password appears in the connection strings and `cliCommand` that REST, GraphQL and the dashboard serve. MCP serves no credential.
