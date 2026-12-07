# w22 · m829 — Harden `www`↔apex host redirects: enforce inbound IP rules, close uppercase/port regex bypass, and redirect half-verified pairs

**Worker:** worker22 **Goal:** every auto-paired `www`↔apex redirecting sibling returns a `301` redirect to `https://<target>/<path>` regardless of `Host` casing or explicit port, enforces workspace/environment/service inbound IP rules (answering `403 Forbidden` to blocked IPs before redirecting), and redirects even while its canonical target is still unverified instead of serving the app directly. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Make `redirectRegexHTTPMiddlewareSpec` case-insensitive with optional port and handle bare-host/root paths without falling through — **DONE** | 1h | — |
| [t002](done/t002.md) | Chain inbound IP allowlist middlewares (workspace, environment, service) and HTTP→HTTPS ordering onto the redirect Ingress in `reconcileHostRedirects` — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Project verified redirecting siblings into `spec.HostRedirects` even while their canonical target is unverified, and enforce direct-serving checks in `effectiveHostRedirects`, `checkSubdomainPolicy`, and `PlatformSubdomainRow` — **DONE** | 2h | t002 |
| [t004](done/t004.md) | Add operator/Traefik middleware tests, backend claim-projection + subdomain-policy tests, and update `ADR005` / `ADR018` (`custom-domains.md`) — **DONE** | 1h30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~7h45m**.

## Definition of done

1. **No case/port fall-through.** A request to a redirecting sibling with uppercase host (`Host: WWW.EXAMPLE.COM`) or explicit port (`Host: www.example.com:443` / `:80`) returns `301` to `https://<canonical>/...` preserving path and query byte-for-byte, and never falls through to the app backend.
2. **Inbound IP rules enforced on redirecting hosts.** A request to a redirecting sibling from an IP excluded by workspace, environment, or service inbound IP rules receives `403 Forbidden` (never `301` and never `200`).
3. **Half-verified pairs never serve directly.** When `www.example.com` (`redirectForName: "example.com"`) verifies before `example.com` does, `spec.HostRedirects["www.example.com"] = "example.com"` is projected and routed on the redirect Ingress (returning `301`, never direct app traffic), and disabling `renderSubdomainPolicy` requires at least one verified directly-served custom domain (across REST, GraphQL, MCP, and `PlatformSubdomainRow`).
4. **Tests and docs green.** `make test` and `make lint` (`lego/operator/`), `go test ./...` (`lego/backend/`), and `yarn lint && yarn test` (`dashboard/`) pass, and `docs/ADR005-custom-domain.md` and `docs/ADR018/custom-domains.md` document the behavior.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22` (2026-12-06, item 1), filed by `/pmx them to w22`; code audit of `reconcileHostRedirects` / `redirectRegexHTTPMiddlewareSpec` (`lego/operator/internal/controller/app_controller.go:5162-5444`) and `applyVerifiedDomainClaims` (`lego/backend/internal/apps/domains.go:885-912`) against `docs/render-artifacts/custom-domain-pairing.md` and `docs/ADR018/custom-domains.md`.
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and tenant network security (`GOAL.md` #7).
- **Expected outcome:** Closes an active IP-allowlist bypass on any Scale/Enterprise service with a paired custom domain and guarantees `www`↔apex redirect invariants hold across casing, explicit ports, and staggered DNS propagation.
- **Why now:** Highest-severity finding in the custom-domain parity audit — a live security/allowlist bypass today, and a prerequisite before `w22/m830` enables `www`↔apex auto-pairing on Blueprints and create-time domains.
- **Render parity task:** included (`t005`). Affects tenant-facing HTTP redirect responses, inbound IP `403` enforcement, and `renderSubdomainPolicy` guards across REST, GraphQL, MCP, and the dashboard.
