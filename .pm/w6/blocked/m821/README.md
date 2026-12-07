# w6 · m821 — Native runtimes ship `redis-cli`, as Render's Shell offers it for Key Value

**Worker:** worker6 **Goal:** `redis-cli` (from Debian `redis-tools`, with no server package) is installed on the native common image and verified across every runtime family and on production, so a tenant can inspect a Key Value store from a native service's Shell exactly as Render's Key Value docs describe. **Status:** blocked (t001–t003 done; waiting for production pin carrying `58238d9b02` before t004)

## Tasks (in order)

| id   | title                                                                                                                | est | depends_on |
| ---- | -------------------------------------------------------------------------------------------------------------------- | --- | ---------- |
| t001 | [Install Debian `redis-tools` in the native image factory](done/t001.md) — **DONE**                                    | 30m | —          |
| t002 | [Verify `redis-cli` in the factory check, ARM64 smoke, and every generated family image](done/t002.md) — **DONE**    | 45m | t001       |
| t003 | [Run `native-common-image.yml` families qualification and adopt the new `nativeCommonBase` digest](done/t003.md) — **DONE** | 75m | t002       |
| t004 | [Verify on production in `bex-canary`: `redis-cli PING` against a Key Value store from a native Shell](t004.md)      | 45m | t003       |
| t005 | [Record `redis-cli` in ADR021, ADR060, and ADR018](t005.md)                                                          | 20m | t004       |
| t006 | [Simplify](t006.md)                                                                                                  | 15m | t005       |
| t007 | [Test coverage](t007.md)                                                                                             | 25m | t005       |
| t008 | [Closeout](t008.md)                                                                                                  | 10m | t006, t007 |

## Definition of done

- Debian `redis-tools` is installed in the native image factory with no Redis server package (`redis-server` absent), and the factory check (`check-tools.py`), ARM64 smoke (`check-local.Dockerfile`), and generated-image family probe all verify `/usr/bin/redis-cli`.
- One green `native-common-image.yml` `families` run (`profile=families`, `case=all`) publishes a `common-bookworm` digest passing every family leg, and `nativeCommonBase` (`lego/operator/internal/build/nativebases.go`) and `toolchain-freshness.json` adopt that digest.
- On production (once the deployed pin carries the adoption commit), from the Shell of a disposable native service in `bex-canary`, `redis-cli -h <red-id> -p 6379 PING` against a disposable Key Value store in the same workspace answers `PONG`, and both fixtures are deleted afterwards.
- ADR021 § connecting, ADR060 § D7 addendum, and ADR018 (`docs/ADR018/other-datastores-storage.md`) record `redis-cli` in native runtimes with the adopted digest, families run, and production pin.

## Source + Goal linkage

- **Source:** Promoted from [w6/236](../../done/236.md) on 2026-12-07 at `d90370996f` (originally from `/pm-brainstorm one aspect of render parity for w6` 2026-12-06, Key Value research).
  - **Render** ([key-value § Connecting with CLI tools](https://render.com/docs/key-value), read 2026-12-06): "`redis-cli` will be available as part of the environment and is accessible from the service's Shell page." This applies to services that are not Docker-based and run in the instance's region.
  - **bex at `d90370996f`:** `deploy/native-base/install.sh:51-54` installs `postgresql-client-18` and `magic-wormhole`, but not `redis-tools`; `deploy/native-base/check-tools.py`, `deploy/native-common/check-local.Dockerfile`, and `lego/operator/internal/build/nativeutility_qualification_test.go` check no Redis client; production native builds start from `nativeCommonBase` (`lego/operator/internal/build/nativebases.go:36`, `sha256:9c3fac2f…` from families run `45839946482`), which lacks `redis-cli`.
- **Goal linkage:** ADR008 § Render parity first. Native service Shells on bex already ship `psql` and `wormhole` to match Render's native environment; adding `redis-cli` closes the documented Key Value Shell parity gap.
- **Expected outcome:** Any tenant running a native service (Node, Python, Ruby, Go, Rust, Elixir) can open its Shell and run `redis-cli` against a workspace Key Value store without installing client packages first.
- **Why now:** Promoted from `w6/236` because adopting a new `nativeCommonBase` requires two commits separated by a ~52–68 minute `native-common-image.yml` `families` qualification run across 39 legs (ADR060 § D7 addendum) plus a production deploy roll before live verification — the same ~4h multi-task lifecycle as `w6/m549` (`magic-wormhole`).
- **Render parity task omitted:** image contents only; Shell, SSH, REST, GraphQL, MCP, and dashboard surfaces do not change (matching `w6/m549`).
