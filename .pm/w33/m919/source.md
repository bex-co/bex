# 356 — `apps.Service.AddDomain` and `apps.Service.VerifyDomain` (`checkAndPromoteClaim`) omit `RequireBillingMutation`, allowing billing-enforced workspaces (`409 BILLING_ENFORCED`) to attach and verify metered custom domains across MCP, REST, and GraphQL

Why: Custom domains above a workspace's plan allowance (2 Hobby / 15 Pro / 25 Scale) are a metered billable SKU (`custom_domain_seconds` → `custom_domain_hours`, $0.175/domain-month; `docs/ADR030-pricing.md:319-323`, `lego/backend/internal/usage/custom_domains.go:121`), and every claim reserves a globally unique hostname for 48 hours while verification promotes it onto `App.Spec.Hosts` to trigger ACME TLS certificate issuance and Traefik edge routing. Yet neither `apps.Service.addOne` (`lego/backend/internal/apps/domains.go:1746-1861`, called by `AddDomain` / `addDomainPair` for MCP `add_custom_domain`, REST `POST /v1/services/{id}/custom-domains`, and GraphQL `Mutation.addCustomDomain`) nor `VerifyDomain` / `checkAndPromoteClaim` (`domains.go:1037-1141`, also run by `domain_verification_worker.go` for MCP `verify_custom_domain`, REST `POST /v1/services/{id}/custom-domains/{domain}/verify`, and GraphQL `Mutation.verifyCustomDomain`) calls `s.RequireBillingMutation(ctx, app.Labels[core.LabelTenant])`. A delinquent workspace locked under `409 BILLING_ENFORCED` can therefore keep claiming new custom domains (up to its plan cap, incurring metered custom-domain billing once verified) and promoting pending claims to live TLS-serving hosts.

### Billing-enforced workspaces (`409 BILLING_ENFORCED`) can still attach and verify metered custom domains across MCP, REST, and GraphQL

- **Severity:** major
- **Versions:** deployed pin `91246ed09d` (`9765d92f31df`, active on production during run; zero diff in `lego/backend/internal/apps/domains.go` vs `origin/main` `e3260bf02d`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-12-01, endpoints `POST /mcp` (`add_custom_domain`, `verify_custom_domain`), `POST /v1/services/{id}/custom-domains` and `.../verify`, and GraphQL `Mutation.{addCustomDomain,verifyCustomDomain}`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted API key (`qa-20261201-c4a9-mcp`). Exercised live on disposable web service `srv-dc75eujbvasc739s8dt0` (`qa-20261201-c4a9-web`); every custom domain and disposable fixture deleted and confirmed `404`; all run keys revoked.
- **Repro:**
  ```sh
  # Given a publicly routable service <srv-id> in a workspace under billing enforcement (409 BILLING_ENFORCED):
  # - Control: scale / resume / trigger_deploy -> 409 BILLING_ENFORCED (RequireBillingMutation)
  # - Bypass 1 (attach new domain):
  #   MCP add_custom_domain / REST POST /v1/services/<srv-id>/custom-domains / GQL addCustomDomain
  #   -> 201 / 200 OK; writes domain claim (and optional www/apex pair) with zero RequireBillingMutation call (domains.go:1746-1861).
  # - Bypass 2 (verify & promote claim to live TLS/ingress):
  #   MCP verify_custom_domain / REST POST /v1/services/<srv-id>/custom-domains/<name>/verify / GQL verifyCustomDomain
  #   -> 202 / 200 OK; promotes claim onto App.Spec.Hosts and triggers cert-manager + usage metering with zero RequireBillingMutation call (domains.go:1037-1141).
  ```
- **Expected / actual:**
  - **Expected:** Adding a new custom domain claim (`addOne` when `!existing` / `newClaim` / `!present`) and promoting a pending claim (`VerifyDomain` / `checkAndPromoteClaim`) must enforce `s.RequireBillingMutation(ctx, app.Labels[core.LabelTenant])` and refuse billing-enforced workspaces with `409 BILLING_ENFORCED` across MCP, REST, and GraphQL (while leaving `DeleteDomain` unrestricted so delinquent workspaces can still remove domains, and having `domain_verification_worker.go`'s background sweep skip promotion quietly while enforced).
  - **Actual:** Neither `addOne` (`domains.go:1746-1861`) nor `VerifyDomain` / `checkAndPromoteClaim` (`domains.go:1037-1141`) calls `RequireBillingMutation`, allowing billing-enforced workspaces to reserve hostnames, attach metered custom domains, and promote pending claims to active TLS/Traefik routing.
- **Wire evidence:**
  - Live MCP on `srv-dc75eujbvasc739s8dt0` (`bex-canary`): `add_custom_domain` (`rndr-id: 20ac4ce4-8147-1f1e`, created `cdm-dc75i9dl55kc7396c1f0` for `qa-c4a9.example.invalid`), `verify_custom_domain` (`rndr-id: 3d87f2d7-2477-70ab`), `delete_custom_domain` (`rndr-id: c802c4cb-9296-5f6a`).
  - Live REST control: `POST /v1/services/srv-dc75eujbvasc739s8dt0/custom-domains` (`201`, `rndr-id: 08c62682-532e-d95c`, created `cdm-dc75k7bbvasc739s8ee0`), `POST .../verify` (`202`, `rndr-id: 3845c8c7-ab4d-6897`), `DELETE` (`204`, `rndr-id: 5bdbe06f-c079-dce7`).
  - Live GraphQL control: `Mutation.addCustomDomain` (`200`, `rndr-id: 38aa4224-2be6-21e0`, created `cdm-dc75ke5l55kc7396c1t0`), `Mutation.verifyCustomDomain` (`200`, `rndr-id: f7fd3760-5f6f-d84d`), `Mutation.deleteCustomDomain` (`200`, `rndr-id: 4c6a0e69-cd83-6c1d`).
  - Verified directly in `lego/backend/internal/apps/domains.go:1746-1861` and `:1037-1141` (zero diff vs deployed pin `9765d92f31df`).
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - `lego/backend/internal/apps/domains.go:1746-1861` (`addOne`): authorizes with `AuthorizeApp`, validates `PubliclyRoutable`, `claimableHostname`, `wildcardsAvailable`, `ownPlatformHost`, and `refuseNewHostClaim` (quota/reserved/conflict), then inserts the claim row or patches `app.Spec.Hosts` without calling `s.RequireBillingMutation(ctx, app.Labels[core.LabelTenant])`.
  - `lego/backend/internal/apps/domains.go:1037-1141` (`VerifyDomain` → `checkAndPromoteClaim`): loads the claim, checks DNS, promotes the claim to `verified`, projects it onto `App.Spec.Hosts`, and kicks the reconciler without calling `s.RequireBillingMutation(ctx, app.Labels[core.LabelTenant])`.
- **Fix:**
  - In `lego/backend/internal/apps/domains.go` (`addOne`, inside the `if newClaim` branch at `:1799` and `if !present` branch at `:1836` — or right after `AuthorizeApp` / `PubliclyRoutable` before writing any new host): call `if err := s.RequireBillingMutation(ctx, app.Labels[core.LabelTenant]); err != nil { return DomainView{}, false, err }`.
  - In `VerifyDomain` (`domains.go:1037-1080`, after fetching an unverified claim and before `checkAndPromoteClaim`): call `if err := s.RequireBillingMutation(ctx, app.Labels[core.LabelTenant]); err != nil { return DomainView{}, err }` (returning the existing view if `claim.ClaimState == "verified"`). In `checkAndPromoteClaim` (for `domain_verification_worker.go`'s background sweep), skip promotion quietly without recording an error when `s.RequireBillingMutation(ctx, app.Labels[core.LabelTenant]) != nil`.
  - Keep `DeleteDomain` ungated so delinquent workspaces can remove custom domains and reduce metered usage.
  - Surface impact: enforces `409 BILLING_ENFORCED` uniformly across MCP (`add_custom_domain`, `verify_custom_domain`), REST (`POST /v1/services/{id}/custom-domains{,/{domain}/verify}`), GraphQL (`addCustomDomain`, `verifyCustomDomain`), and the background verification worker.
- **Blast radius:** `lego/backend/internal/apps/domains.go`, `lego/backend/internal/apps/domain_verification_worker.go` (if worker skips billing-enforced claims cleanly), and domain tests in `lego/backend/internal/apps/domains_test.go`.
- **Regression checks:**
  - Add unit tests in `lego/backend/internal/apps/domains_test.go` with a billing-enforced gate (`core.ErrBillingEnforced`):
    1. `AddDomain` on a web service or static site returns `409 BILLING_ENFORCED` and writes zero claim rows / `App.Spec.Hosts` entries (including auto-paired `www`/apex hosts).
    2. `VerifyDomain` on a pending claim returns `409 BILLING_ENFORCED` and leaves the claim `unverified` with `App.Spec.Hosts` unchanged.
    3. `domain_verification_worker` sweep does not promote pending claims belonging to a billing-enforced workspace.
    4. `DeleteDomain` still succeeds while billing is enforced.
  - `cd lego/backend && go test ./internal/apps/...` and `cd lego/operator && make lint` pass.
- **Unverified:** Direct live invocation on a billing-enforced workspace was not executed because `bex-canary` is `lifecycle.status: "excluded"`; the live MCP/REST/GraphQL add/verify/delete paths were verified on production and the missing `RequireBillingMutation` calls are proved directly in `lego/backend/internal/apps/domains.go:1037-1141,1746-1861` (zero diff vs deployed pin `9765d92f31df`).
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `AddDomain`, `VerifyDomain`, `checkAndPromoteClaim`, `RequireBillingMutation`, and `BILLING_ENFORCED` — `w34-routine/302` and `w34-routine/335` cover domain uniqueness/auto-pair hijacking, and `w34-routine/351`–`355` cover object storage, Postgres exports/failover/pooler, and Cloud Agents attachments/repo builds; zero open or closed items cover missing `RequireBillingMutation` on custom-domain attach/verify. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff between deployed pin `9765d92f31df` and `origin/main` `e3260bf02d`).
- **Estimate:** ~25m
