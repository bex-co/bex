# w22 · m822 — Key Value's external endpoint matches Render's regional `<region>-keyvalue.<BEX_KV_DOMAIN>:6379` host, routed by username, while keeping per-store SNI passthrough

**Worker:** worker22 **Goal:** every Key Value store exposes Render's regional external host (`<region>-keyvalue.<BEX_KV_DOMAIN>:6379`, and `valkey-cli` without `--sni`) on REST, `/v1/redis`, GraphQL, MCP, dashboard and Blueprints, routed by `AUTH`/`HELLO … AUTH` username through `bex-kv-sni-proxy` with a single platform TLS certificate (no tenant private keys), while keeping existing `<id>.<BEX_KV_DOMAIN>` end-to-end SNI passthrough working. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Platform multi-SAN TLS Certificate for `<region>-keyvalue.<BEX_KV_DOMAIN>` across Render's five regions, mounted and reloaded by `bex-kv-sni-proxy` — **DONE** | 1h30m | — |
| [t002](done/t002.md) | `bex-kv-sni-proxy` terminates TLS for regional and no-SNI clients, routes by `AUTH`/`HELLO … AUTH` username, enforces allowlist at `AUTH`, and relays over TLS to `:6380` while keeping per-store SNI passthrough — **DONE** | 3h30m | t001 |
| [t003](done/t003.md) | `bex-api` and dashboard serve `<region>-keyvalue.<BEX_KV_DOMAIN>:6379` (and `cliCommand` without `--sni`) across REST, `/v1/redis`, GraphQL, MCP, dashboard and Blueprints — **DONE** | 2h | t002 |
| [t004](done/t004.md) | `dev-N` verification (`TestAccKeyvalueDataSource` and `TestAccRedisDataSource` 13/13; `valkey-cli`, `redis-py`, `ioredis`, `go-redis`) and ADR021 / ADR018 / Terraform checklist amendments — **DONE** | 1h30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~10h15m**.

## Definition of done

1. **Platform regional TLS without tenant keys.** A single cert-manager platform Certificate covers `{frankfurt,ohio,oregon,singapore,virginia}-keyvalue.<BEX_KV_DOMAIN>`, is mounted into `bex-kv-sni-proxy`, and reloads automatically on renewal without touching any tenant store private key.
2. **Username-routed regional edge + preserved SNI passthrough.** Connections to `<region>-keyvalue.<BEX_KV_DOMAIN>:6379` (or with no SNI) terminate TLS at `bex-kv-sni-proxy`, require a size-bounded `AUTH <user> <pass>` or `HELLO <v> AUTH <user> <pass>` (otherwise `-NOAUTH`), enforce the store's IP allowlist with Render's `AUTH failed: Client IP address is not in the allowlist.` refusal, and relay over verified TLS to the store's `:6380` listener with per-store admission and egress metering preserved. Existing `<id>.<BEX_KV_DOMAIN>:6379` connections remain end-to-end TLS passthrough so copied connection strings keep working.
3. **Every surface emits Render's shape.** `externalConnectionString` and `cliCommand` (without `--sni`) emit `<region>-keyvalue.<BEX_KV_DOMAIN>:6379` using the store's effective Render region (`resourcemeta.ResourceRegion`) across REST (`/v1/key-value`, `/v1/redis`), GraphQL, MCP, dashboard and Blueprints.
4. **Live verification and docs.** On a `dev-N` stack (`scripts/terraform-provider-verify.sh keyvalue redis`), both `TestAccKeyvalueDataSource` and `TestAccRedisDataSource` pass 13/13 checks, and `valkey-cli`, `redis-py`, `ioredis` and `go-redis` connect over the regional host. `docs/ADR021-keyvalue-management.md` §3, `docs/ADR018/` Key Value & Terraform rows, and `docs/terraform-compatibility-checklist.md` are amended.

## Source + Goal linkage

- **Source:** promoted from [w22/038](../038.md) (found by [w22/m605](../m605/README.md) Run K, 2026-11-24) on explicit user decision D4 (2026-12-06, `/unblock w22`).
- **User decision (2026-12-06, `/unblock w22` D4):** align with render.com's regional `<region>-keyvalue.<BEX_KV_DOMAIN>:6379` endpoint routed by username on the single `fsn1` cluster (one platform multi-SAN certificate covering Render's five logical regions, no tenant private key held by the proxy), while keeping existing `<id>.<BEX_KV_DOMAIN>` end-to-end SNI passthrough working. Reference-product basis: Render connects externally to `<region>-keyvalue.<domain>:6379` (and `<region>-redis.<domain>:6379`), omits `--sni` from `cliCommand`, and answers allowlist refusals at `AUTH` (`render.com/docs/key-value`, re-verified 2026-12-05).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md`), Managed Key Value (`docs/ADR021-keyvalue-management.md`), and Render Terraform provider compatibility (`docs/terraform-compatibility-checklist.md`).
- **Expected outcome:** Key Value clients that omit SNI (such as `valkey-cli 8.1.1` without `--sni`) connect out of the box, Render-written scripts and Terraform data sources pass 13/13 checks, and copied per-store SNI strings keep working.
- **Why now:** after `w22/m787` closed Terraform class 13, this is the last non-omission failure in the Terraform compatibility checklist and an unsigned divergence in ADR018.
- **Render parity task:** included (`t005`). `externalConnectionString`, `cliCommand`, and external TLS connection behavior are tenant-facing across REST, `/v1/redis`, GraphQL, MCP, dashboard, Blueprints and Valkey/Redis clients.
