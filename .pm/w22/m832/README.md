# w22 · m832 — Make `POST /v1/services/{id}/custom-domains/{id}/verify` (and GraphQL/MCP/UI Re-check) retry stalled TLS certificate issuance

**Worker:** worker22 **Goal:** calling Verify / Re-check on a custom domain whose DNS is already verified but whose TLS certificate is stalled in cert-manager failure backoff triggers a bounded, cooldown-protected fresh certificate issuance attempt instead of returning silently as a no-op, and the dashboard reports accurate certificate-retry feedback. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Stamp a cooldown-bounded per-host TLS retry annotation on `App` in `VerifyDomain` when a verified claim has no issued TLS Secret and live DNS points at the service | 1h30m | — |
| [t002](t002.md) | Honor the per-host TLS retry annotation in the operator (`ingress_tls.go` / `certificate_issuer.go`) to delete a stuck unissued `Certificate` in failure backoff and trigger immediate re-issuance | 1h30m | t001 |
| [t003](t003.md) | Update dashboard Re-check feedback (`use-custom-domains.ts` + all 8 locales) to distinguish DNS-verified + cert-pending retry from fully verified domains | 1h | t001 |
| [t004](t004.md) | Add backend, operator, and dashboard tests for TLS retry + cooldown + issued-cert safety, and update `ADR005` / `ADR018` (`custom-domains.md`) | 1h | t002, t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, ~6h45m**.

## Definition of done

1. **Immediate retry out of cert-manager backoff.** Calling `POST /v1/services/{id}/custom-domains/{id}/verify` (202), GraphQL `verifyCustomDomain`, or MCP `verify_custom_domain` on a DNS-verified, cert-pending domain whose `Certificate` has `failedIssuanceAttempts > 0` triggers a fresh issuance attempt within one operator reconcile pass instead of waiting 1h–32h.
2. **Safe and rate-limit-bounded.** Rapid repeated calls within a 60s per-host cooldown remain idempotent and do not repeatedly delete/recreate the `Certificate`. An already-issued certificate (non-empty TLS Secret) is never deleted or disrupted, and a domain whose DNS no longer points at the service does not trigger a wasted ACME attempt.
3. **Truthful dashboard feedback.** Clicking **Re-check** on a DNS-verified, cert-pending row shows accurate certificate-retry copy across all 8 locales rather than a misleading "Verified!" toast.
4. **Tests and docs green.** `make lint && make test` (`lego/operator/`), `go test ./...` (`lego/backend/`), and `yarn lint && yarn test` (`dashboard/`) pass, and `docs/ADR005-custom-domain.md` and `docs/ADR018/custom-domains.md` are updated.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22` (2026-12-06, item 4), filed by `/pmx them to w22`; Render's [Verify endpoint](https://api-docs.render.com/reference/refresh-custom-domain), `lego/backend/internal/apps/domains.go:1090-1093` (short-circuit on verified claim), `lego/operator/internal/controller/certificate_issuer.go:85-90` (cert-manager v1.20 1h–32h backoff), and `dashboard/src/features/services/hooks/use-custom-domains.ts:279-280`.
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and V0 hosting usability (`GOAL.md` #1).
- **Expected outcome:** Tenants who fix a CAA record, remove a Cloudflare proxy, or recover from a transient HTTP-01 failure get their TLS certificate within minutes on click/API verify instead of waiting up to 32 hours.
- **Why now:** `custom-domains-section.tsx` already keeps the DNS panel expanded and exposes the Re-check button for `dnsVerified && !certificateVerified` rows; making Verify actually retry stalled issuance closes a broken recovery loop.
- **Open design note (recommendation under ADR008 Render parity first, not a user decision):** the 60s per-host cooldown is a bex abuse/CA-rate-limit guard (Render does not publish its internal retry cooldown); it is transparent on the wire (`202` on REST, fresh view on GraphQL/MCP).
- **Render parity task:** included (`t005`). Affects `POST /v1/services/{id}/custom-domains/{id}/verify`, GraphQL `verifyCustomDomain`, MCP `verify_custom_domain`, operator TLS reconciliation, and dashboard Re-check feedback.
