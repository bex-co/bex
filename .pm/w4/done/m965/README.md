# w4 · m965 — A service with any custom domain can turn off its platform subdomain, behind Render's typed confirmation

**Worker:** worker4 **Goal:** disabling a service's platform subdomain needs only one custom domain of any status, as Render's rule and its own Blueprint example say, on REST, GraphQL, MCP, Blueprints and the dashboard, and the dashboard switch asks for Render's typed `sudo subdomain …` phrase before it changes anything **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Backend: any custom domain allows turning the platform subdomain off — **DONE** | 1h | — |
| [t002](done/t002.md) | The deletion guard refuses only the last custom domain while the subdomain is off — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Dashboard: the subdomain switch follows Render's rule and asks for the typed `sudo subdomain` phrase — **DONE** | 1h15m | t001 |
| [t004](done/t004.md) | ADR018 and ADR005 state Render's any-custom-domain rule — **DONE** | 30m | t002 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

8 tasks, 290m (4h50m).

## Definition of done

- A service whose only custom domain is still pending DNS turns its platform subdomain off through REST `PATCH /v1/services/{id}` (`renderSubdomainPolicy: disabled`), GraphQL `setSubdomainPolicy` and MCP `update_service`; with no custom domain at all, each still refuses with the same error shape as today.
- Render's own Blueprint example applies on bex: a new web service with `domains: [example.com, www.example.org]` and `renderSubdomainPolicy: disabled` validates and creates.
- With the subdomain off, deleting the service's last custom domain is still refused (`400`); deleting one of several, verified or not, succeeds.
- The dashboard switch is usable whenever the service has any custom domain, shows Render's "Add a custom domain before removing the … subdomain." hint when it has none, and changes the policy only after the user types `sudo subdomain disable <service name>` (or `enable`) in the confirmation dialog, in all eight locales.
- ADR018's `renderSubdomainPolicy` row and ADR005 state Render's any-custom-domain rule, and every point above has a test.

## Triage (2026-12-11)

**Work.** The premise holds at `origin/main` `2a7afcfd67`: `checkSubdomainPolicy` still requires a verified, directly served domain (`settings_check.go:632`), `checkNewServingDomain` refuses every managed create carrying `disabled` (`:646-652`), the deletion guard counts verified domains only (`domains.go:2672`), and the dashboard switch gates on a verified domain and writes on flip (`platform-subdomain-section.tsx:46-50`, `:110`). Render's rule, re-read 2026-12-11: [custom-domains](https://render.com/docs/custom-domains) ("at least one custom domain", then "Toggle the Render Subdomain setting to Disabled and confirm") and [blueprint-spec](https://render.com/docs/blueprint-spec) (the example above). One correction to t003, from the bundle's `oCe`: the typed phrase is `sudo subdomain ${a} ${o}` with `a = server.userFacingType.toLowerCase()`, the service's type words, not the action, so the phrase is `sudo subdomain web service <name>` (or `static site`) for both directions; the title alone says Disable or Enable.

## Render parity (t005, 2026-12-11)

- **Rule:** REST `PATCH /v1/services/{id}`, GraphQL `setSubdomainPolicy`, MCP `update_service`, a create on any surface and Blueprint validation and apply all accept `disabled` on a service with any custom domain, pending or verified, served directly or only redirecting, as Render's blueprint-spec says and its dashboard's `hasDomains: u.domains.length>0` checks. Render's own Blueprint example (a new web service with `domains: [example.com, www.example.org]` and `renderSubdomainPolicy: disabled`) validates and applies. With none, every surface answers the same `400`, "add a custom domain before disabling the platform subdomain", Render's tooltip in API words; Render's own API wording for that refusal is not published.
- **Deletion:** with the subdomain off, deleting the last custom domain (counted after its auto-paired partner goes with it) answers `400`; Render documents a `400` for deletion but not this case, so bex keeps the state Render's rule never lets a service reach. Recorded on ADR018's row.
- **Dashboard:** the switch follows Render's rule and reads "Add a custom domain before removing the platform subdomain." with none; flipping it opens "Disable Platform Subdomain" or "Enable Platform Subdomain" with Render's body text and asks for `sudo subdomain <type words> <name>`, Render's phrase for both directions. "Platform" stands in for Render as the section heading already did (w7/m31).
- **Drift filed:** the section's description, Render's "Your service is / is not reachable at <url>." line, the toast naming the service and the inline error → [w4/844](../../844.md).

## Closeout (2026-12-11)

Every point of the definition of done holds, with one correction found in triage: the typed phrase is Render's `sudo subdomain <type words> <name>` (`sudo subdomain web service api`), not `sudo subdomain disable <name>`. Backend: `specHasCustomDomain`/`hasCustomDomain`, `checkSubdomainPolicy` and `checkDeclaredServingDomain` in `lego/backend/internal/apps/settings_check.go`, `checkDomainRemoval` in `domains.go`; tests `TestAnyCustomDomainAllowsDisablingSubdomainPolicyAcrossSurfaces`, `TestManagedCreateWithDomainsCanDisablePlatformSubdomain`, `TestBlueprintRenderExampleDisablesSubdomainWithPendingDomains`, `TestBlueprintSubdomainPolicyUsesDeclaredDomains`, `TestDeletingDomainWithDisabledPlatformSubdomainKeepsACustomDomain` (`subdomain_policy_test.go`) and `TestDisablingTheSubdomainNeedsAnyCustomDomain` (`domains_test.go`); restoring the verified-only rule fails five of them. Dashboard: `platform-subdomain-section.tsx` with `platform-subdomain-section.test.tsx` (five of its tests fail with the old gate and immediate write restored), copy in all eight services locales (locale parity test). Verified by Go and dashboard tests; not walked on dev-4 or production.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4` 2026-12-10, item 1 (custom domains, as Render's [custom-domains](https://render.com/docs/custom-domains) and [blueprint-spec](https://render.com/docs/blueprint-spec) pages, the pinned OpenAPI `lego/backend/internal/api/openapi/render-public-api-1.json` and Render's public dashboard bundle `index-DPzq91A4.js` (fetched signed out 2026-12-09) show; three read-only research agents, each claim re-checked by hand at `origin/main` `2420f36a7e` and the citations below re-checked at `717563c18a` before filing; deduplicated with `scripts/pm-search.py`, including w33's custom-domain items filed 2026-12-09), filed by `/pm them to w4`.
  - Render: the dashboard's switch reads only `hasDomains:u.domains.length>0`, its tooltip says "Add a custom domain before removing the Render subdomain.", and its dialog is `title: "Disable Render Subdomain" | "Enable Render Subdomain"`, `sudoCommand: "sudo subdomain ${a} ${o}"` (bundle). Blueprint spec: "Disabling a service's `onrender.com` subdomain requires the service to have at least one custom domain", with the example web service above (blueprint-spec, read 2026-12-09).
  - bex: `checkSubdomainPolicy` refuses unless `hasServingCustomDomain` finds a verified, directly served domain (`lego/backend/internal/apps/settings_check.go:534-549`); `checkNewServingDomain` (`:562`) refuses any new service that carries `disabled`, which the create path (`service.go:3123`) and Blueprint validation (`deploy.go:2486`) call, so Render's own Blueprint example fails. The rule came from w22/m829 and was extended by w36/m891's deletion guard (`domains.go:2557`); neither compared it with Render, and ADR018 records no sign-off for it.
  - Dashboard: `platform-subdomain-section.tsx:46-50` disables the switch unless a verified, non-redirect domain exists, and `:110` writes the policy as soon as the switch flips.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): a divergence stands only with the user's sign-off in [ADR018 § custom domains](../../../../docs/ADR018/custom-domains.md), and this one has none. Blueprints are Render's IaC contract ([ADR005](../../../../docs/ADR005-custom-domain.md) for domains).
- **Expected outcome:** a Render user's Blueprint that turns the subdomain off moves to bex unchanged, and the subdomain switch follows Render's rule and asks the same typed confirmation.
- **Why now:** this breaks the API and Blueprint contract: Render's own documented example fails on bex. The earlier the rule matches Render, the less code and copy depends on the verified-only variant.
- **Render parity task:** included, because this milestone changes customer-facing REST, GraphQL, MCP, Blueprint and dashboard behavior.
