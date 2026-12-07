# w22 · m831 — Reject conflicting `AAAA` and foreign `A` records during custom-domain DNS verification and surface the conflict reason

**Worker:** worker22 **Goal:** custom-domain DNS verification refuses domains that carry conflicting `AAAA` records (while the edge publishes no IPv6) or non-edge `A` records, persists and exposes an additive `verificationReason` across REST, GraphQL, MCP, and the dashboard, and clears it automatically once the conflicting record is removed. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Split IPv4 (`ip4`) and IPv6 (`ip6`) checks in `systemDomainTrafficChecker` to reject conflicting `AAAA` and non-edge `A` records with a typed conflict diagnosis — **DONE** | 1h15m | — |
| [t002](done/t002.md) | Persist bounded verification conflict reason on failed attempts and expose additive `verificationReason` on REST, GraphQL, and MCP — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Render verification conflict hints inline on unverified rows in `custom-domains-section.tsx` across all 8 locales — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Add cross-surface verification conflict tests and update `ADR005` / `ADR018` (`custom-domains.md`) — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~6h15m**.

## Definition of done

1. **Conflicting DNS records refused.** A custom domain resolving to `[BEX_EDGE_IPV4, 2001:db8::1]` (leftover `AAAA`) or `[BEX_EDGE_IPV4, 198.51.100.9]` (foreign `A`) stays `verificationStatus: "unverified"` on both manual Verify and the 30s background worker, rather than falsely promoting to `verified` and stalling ACME HTTP-01 issuance.
2. **Actionable conflict reason across all surfaces.** An unverified domain blocked by conflicting `AAAA` or foreign `A` records reports an additive `verificationReason` on REST, GraphQL, MCP (omitted when verified or empty, same safe-superset pattern as `certificateReason`), and renders the hint inline in `custom-domains-section.tsx` in all 8 locales.
3. **Clean recovery and zero legacy regressions.** Removing the conflicting record allows the next Verify or 30s sweep to promote the domain to `verified` and clear `verificationReason`. Existing verified claims are never demoted; if `platformHost` ever publishes IPv6 (`w8-routine/285`), the check compares each address family against `platformAddrs` rather than hardcoding IPv4-only.
4. **Tests and docs green.** `go test ./...` (`lego/backend/`) and `yarn lint && yarn test` (`dashboard/`) pass, and `docs/ADR005-custom-domain.md` and `docs/ADR018/custom-domains.md` are updated.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22` (2026-12-06, item 3), filed by `/pmx them to w22`; Render's DNS docs (`configure-other-dns`, `configure-cloudflare-dns`, `configure-namecheap-dns`), `w6/237` (which adds static copy and explicitly leaves `domains.go:173-185` unfixed), and code audit of `lego/backend/internal/apps/domains.go:173-185`.
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and Pillars 1 & 3 (machine-readable failure diagnosis for humans and agents).
- **Expected outcome:** Eliminates the #1 custom-domain migration failure (leftover registrar/parking `AAAA` or old `A` records breaking Let's Encrypt HTTP-01 and misrouting IPv6 visitors) and surfaces the exact fix.
- **Why now:** Complements `w6/237`'s static dashboard copy with actual DNS verification enforcement and actionable conflict diagnostics.
- **Open design note (recommendation under ADR008 Render parity first, not a user decision):** Render does not publish an OpenAPI field for verification conflict reasons; exposing an additive `verificationReason` (omitted when verified or empty) follows `certificateReason`'s established safe-superset convention (`ADR018/custom-domains.md`).
- **Render parity task:** included (`t005`). Changes DNS verification acceptance criteria and adds a read diagnostic across REST, GraphQL, MCP, and the dashboard.
