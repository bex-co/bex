# w9-routine · m788 — A suspended service's public host answers Render's "Service Suspended" page

**Worker:** worker9 **Goal:** a suspended web service or static site on bex answers Render's exact "Service Suspended" response — 503 `text/html; charset=utf-8`, Render's 256-byte page, `X-Render-Routing: suspend-by-user` (or `suspend`), and no `Retry-After` or `Cache-Control: no-store` — for every method and `Accept` header, removing ADR018's three unsigned divergences. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Capture Render's live suspended responses as an artifact (`suspend-by-user`, static site, `suspend` if found, and `cf-cache-status` re-check) — **DONE** | 30m | — |
| [t002](done/t002.md) | Update `notserving.WriteSuspended` to serve Render's suspended page for every method and `Accept` without `Retry-After` or `no-store` — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Amend ADR018 Suspend/Resume, ADR007, and `docs/render-artifacts/edge-headers.md` — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Production verification on `bex-canary` (disposable web service + disposable static site) — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t003 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t004, t007 |

## Parked (2026-12-05, `/loopx w9-routine`)

Implementation, Render capture artifact (`docs/render-artifacts/suspended-response.md`), ADR amendments, parity audit, simplification review, and test coverage shipped in `5fac36c99d` (t001–t003 and t005–t007 done; full operator `make test`, `make lint`, and `BEX_TRAEFIK_INTEGRATION=1 TestSuspendedHeadersOnTheDeployedTraefik` green). `t004` verifies a disposable suspended web service and static site in `bex-canary` once production's pin carries `5fac36c99d`, then `t008` closes the milestone. Adjacent drift discovered in `t001` (`rndr-id` and `x-render-origin-server: Render` still sent on owner-suspended web services) is filed as [w9-routine/147](../147.md).

## Unblocked (2026-12-06, `/loopx w9-routine`): production pin carries `5fac36c99d`

- **Source: verified evidence.** Production's newest pin is `03b4d9db9a16` (`e95d07769d`, `chore(deploy): pin platform images to 03b4d9db9a16`), and `git merge-base --is-ancestor 5fac36c99d 03b4d9db9a16` succeeds. Live pods in `bex-system` (`bex-controller-manager`, both `bex-activator` pods, both `bex-static-server` pods, and both `bex-api` pods) all run the pinned `ghcr.io/bex-co/bex-operator@sha256:ffd484410538…` image (started 2026-12-06T00:24–00:25Z). No user decision was needed.
- **Next:** execute `t004` (live production verification in `bex-canary` for a disposable web service and static site) and `t008` (closeout).

## Closed (2026-12-06, `/loopx w9-routine`, production pin `03b4d9db9a16`)

`t004` passed on production pin `03b4d9db9a16` (`e95d07769d`, running `bex-operator@sha256:ffd484410538…`): in `bex-canary`, a disposable web service (`loopx-w9-m788-web`, `srv-dcab53vi7qhs73e4tro0`) and a disposable static site (`loopx-w9-m788-static`, `srv-dcab54j8jh7s7381nbp0`) answered all 24 matrix combinations (`GET`, `HEAD`, `POST` × `Accept: text/html`, `application/json`, `*/*`, omitted) while suspended with `503`, `content-type: text/html; charset=utf-8`, `content-length: 256`, exact 256-byte body SHA-256 `edac3af0…` (`0` bytes on `HEAD`), `x-render-routing: suspend-by-user`, no `Retry-After`, no `Cache-Control`, no `rndr-id`, and no `x-render-origin-server`, with `cf-cache-status: DYNAMIC` (no `vary`) on the web service and `BYPASS` + `vary: accept-encoding` (`GET`/`HEAD`) / `DYNAMIC` (`POST`) on the static site. Both resumed to `200`, were deleted (`GET` → `404`), and the QA session was logged out. `t008` closed the milestone.

## Definition of done

On production, an owner-suspended web service and an owner-suspended static site both answer every HTTP method and `Accept` header with `503`, `Content-Type: text/html; charset=utf-8`, Render's "Service Suspended" page (`<title>Service Suspended</title>`, `This service has been suspended by its owner.`, empty body on `HEAD`), and `X-Render-Routing: suspend-by-user`, with no `Retry-After` header and no `Cache-Control: no-store`. A platform-suspended service answers with `X-Render-Routing: suspend` and the Render `suspend` body captured in `t001` (or the same page, explicitly marked unverified if no live platform-suspended Render host could be captured). ADR018's Suspend / Resume row no longer lists the three unsigned "Divergences, deliberate" entries, and the `cf-cache-status` observation in `edge-headers.md` is re-checked and current.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (one aspect of Render parity: edge responses for non-serving services, 2026-12-04, verified against `origin/main@6784a93064` on 2026-12-05), item 1. Live `curl` capture of an owner-suspended `onrender.com` service (hostname omitted per public-repo rule) showed `503`, `content-type: text/html; charset=utf-8`, `content-length: 256`, `x-render-routing: suspend-by-user`, no `Retry-After`, no `Cache-Control`, returning the same HTML page (`<title>Service Suspended</title>`, `This service has been suspended by its owner.`) for `Accept: application/json`, `*/*`, and `POST`. Compare `lego/operator/internal/notserving/notserving.go:56-152`, `lego/operator/cmd/activator/main.go:206-209`, `lego/operator/internal/staticserver/staticserver.go:1447-1450`, and [ADR018 Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md) (Suspend / Resume row).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). `AGENTS.md` requires every customer-facing divergence to carry user sign-off in `docs/ADR018/`; the three "Divergences, deliberate" entries on the Suspend / Resume row (three-way `Accept` negotiation, `Retry-After: 3600`, and `"This service is suspended."` wording) were written before a live Render capture existed and carry no user sign-off.
- **Expected outcome:** clients, uptime monitors, and agents that detect Render's suspended state from `x-render-routing: suspend*` or Render's suspended page text recognize suspended bex hosts identically, and monitors are no longer steered by bex's invented `Retry-After: 3600`.
- **Why now:** live Render suspended-response bytes have now been captured; `w5/m776` (suspenders as a set of holds, `App.PlatformSuspended()`) and `w5/m777` (Free service auto-suspension on high egress) have both shipped, so both owner and platform suspensions flow through `notserving.WriteSuspended`.
- **Open decision note:** removing the three unsigned divergences is the proposal's recommendation under ADR008 Render parity first (not a separate user sign-off); if the user later wants to restore JSON/plain-text negotiation or `Retry-After: 3600`, it would require an explicit ADR018 sign-off.
- **Render parity closing task:** included, because tenant-visible edge responses change; REST, GraphQL, and MCP contracts stay unchanged, and dashboard copy describing what visitors see on a suspended host must be checked for alignment.
