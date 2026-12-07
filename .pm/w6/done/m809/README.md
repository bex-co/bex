# w6 · m809 — A Key Value's internal URL accepts any password until internal authentication is required, as on Render

**Worker:** worker6 **Goal:** a client that sends any password on a Key Value store's internal URL connects, as Render documents, until the store requires internal authentication, after which a wrong password is refused as before. **Status:** done (t001, t003, t004 done in `bca1a60faa`; t002 verified live on production pin `3709f51a9c45` on 2026-12-07; t005 closed 2026-12-07)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The internal proxy answers a client's opening `AUTH` and `HELLO … AUTH` itself while the store needs no internal authentication](done/t001.md) — **DONE** | 1h30m | — |
| t002 | [ADR021 and ADR018 say what a wrong password does, and production shows it](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [Simplify](done/t003.md) — **DONE** | 20m | t001 |
| t004 | [Test coverage](done/t004.md) — **DONE** | 45m | t001 |
| t005 | [Closeout](done/t005.md) — **DONE** | 10m | t002, t003, t004 |

## Definition of done

- **The behaviour, held by tests against a real Valkey 8:**
  - On a store without internal authentication, a client that opens its internal-URL connection with `AUTH <anything>`, `AUTH default <anything>`, `AUTH <id> <anything>` or `HELLO 3 AUTH <user> <anything>` gets success and its following commands (pipelined ones included) are answered.
  - A store with internal authentication still answers a wrong password with `WRONGPASS`.
- **On production,** in `bex-canary` with a store and a native service the run creates and deletes (disposable), from the service's Shell:
  - before internal authentication, `redis-cli -u redis://default:wrong@<id>:6379 PING` answers `PONG`;
  - after it, the same command answers `WRONGPASS`.
- ADR021 § Internal URL and the ADR018 "Key Value (Valkey / Redis)" row describe this behaviour, replacing "An explicit incorrect `AUTH` continues to be checked by Valkey".

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-12-06 (Key Value research), re-verified the same day at `d446abdd13`.
- **Render** ([key-value](https://render.com/docs/key-value), read 2026-12-06): "Every Key Value instance has a user named `default`, and this user can accept _any_ password until auth is required."
- **bex today:**
  - **What the proxy does:** in `InjectAuth` mode (`lego/operator/internal/kvinternalauth/proxy.go:104`, the mode of every store without internal authentication), `connect` sends `AUTH default <pw>` upstream itself (`:438`). `proxy` (`:593`) then copies the client's bytes unchanged, so the client's own `AUTH` reaches Valkey.
  - **What Valkey answers:** Valkey refuses a wrong one. Checked 2026-12-06 against `valkey/valkey:8` with a password set: after a correct `AUTH default`, `AUTH wrongpw`, `AUTH default x` and `HELLO 3 AUTH default x` each answered `-WRONGPASS invalid username-password pair or user is disabled.`. Most client libraries treat that as a failed connection.
  - **What the records say:** ADR021:57 and the ADR018 row `docs/ADR018/other-datastores-storage.md:17` record this as "explicit wrong-password AUTH is still checked by Valkey" inside a ✅ row. That is not a signed-off divergence.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Applications carrying a placeholder or stale password in their Redis URL connect on Render's internal URL and fail on bex's.
- **Expected outcome:** such an application connects on bex as on Render, while a store whose owner enabled internal authentication keeps refusing wrong passwords.
- **Why now:** the parity ledger marks Key Value ✅ while recording this difference as expected behaviour, so nothing would schedule it. The value is narrow (clients with the right password already connect), which is why the proxy change is scoped to a connection's opening commands.
- **Render parity task omitted:** the change is in the connection proxy; no REST, GraphQL, MCP or dashboard surface changes.
- **Related:** w6/236 puts `redis-cli` in native runtimes, which t002's production check uses. Without it, t002 runs the check from an image that has `redis-cli`.

## Unblock record — 2026-12-07

- **Affected IDs:** `w6/m809`, `w6/m809/t002`, `w6/m809/t005`
- **Source:** verified git evidence (`f8756baf95 chore(deploy): pin platform images to 3709f51a9c45 [skip ci]`; `git merge-base --is-ancestor bca1a60faa 3709f51a9c45` exited 0).
- **Chosen behavior & scope:** no scope change; run `t002`'s live production verification in `bex-canary` with a disposable Key Value store and a disposable service carrying `redis-cli` (since `w6/236` is still open), record the pin and date in ADR021 and ADR018, delete both resources, and run `t005` Closeout.
- **Remaining gates:** none.
- **Next steps & acceptance checks:** from the disposable service's Shell, verify `redis-cli -u redis://default:wrong@<id>:6379 PING` and `redis-cli -u redis://:anything@<id>:6379 PING` both return `PONG` before internal authentication, enable internal authentication and verify the wrong password returns `WRONGPASS`, delete both resources (confirming 404), update ADR021 and ADR018, and close `w6/m809`.
