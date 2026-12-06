# 335 — `apps.Service.addDomainPair` / `addOne` silently hijacks a pre-existing directly-served custom domain into an auto-paired redirect and causes `DeleteDomain` to cascade-delete it across MCP, REST, and GraphQL

Why: When a service already has a directly-served custom domain (`redirectForName: ""`) and the user later adds its apex/`www.` sibling, `addDomainPair` (`lego/backend/internal/apps/domains.go:1718-1737`) unconditionally calls `addOne(ctx, appName, sib, view.Name)` with a non-empty `redirectForName`. Both the store-managed path (`domains.go:1790-1828`) and the storeless path (`:1829-1861`) only short-circuit when the existing host's redirect already equals the requested `redirectForName`, so `"" != view.Name` falls straight through to `AddDomainClaim` (`lego/backend/internal/store/store.go:1872-1874`, `UPDATE domains SET redirect_for_name = $3`) and `setHostRedirect` (`domains.go:1855`). That silently mutates the pre-existing directly-served domain into a redirect pointing at the newly added host (immediately rewriting live `App.Spec.HostRedirects` if the existing domain is verified, while REST `POST` still returns a 1-element `201` array omitting the overwritten host), and subsequently deleting the newly added host triggers `DeleteDomain`'s redirect cascade (`domains.go:1957-1965`, `:1979-1984`, `store.RemoveDomain`), wiping out the pre-existing directly-served domain as well.

### Adding an apex/`www.` sibling silently turns an existing directly-served custom domain into a redirect and lets deleting the new host cascade-delete both

- **Severity:** major
- **Versions:** deployed pin `8048b36f0c0b` (`efbf857618`, active on production during run; zero diff in `lego/backend/internal/apps/domains.go` and `lego/backend/internal/store/store.go` vs `origin/main` `991ee65ae8`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-30, endpoints `/mcp` (`add_custom_domain`, `list_custom_domains`, `delete_custom_domain`), REST (`POST /v1/services/{id}/custom-domains`, `GET /v1/services/{id}/custom-domains`, `DELETE /v1/services/{id}/custom-domains/{domainId}`), and `/graphql` (`addCustomDomain`, `customDomains`, `deleteCustomDomain`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), disposable free image `web_service` `srv-dc6r6lkc1a4c739ev950` (`qa-20261130-88942b-web`, deleted after run and confirmed `404`), run-minted `All` API key (revoked after run). Zero baseline resources mutated.
- **Repro:**

  ```sh
  WS=tea-daif693dqjvc73e7as3g
  SRV=<disposable-web-service-id>

  # 1. Establish a pre-existing directly-served www host (add www, then delete the auto-paired apex):
  python3 scripts/qa-mcp.py --key-file <key.json> call add_custom_domain \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"${SRV}\",\"name\":\"www.qa-repro.example\"}"
  python3 scripts/qa-mcp.py --key-file <key.json> call delete_custom_domain \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"${SRV}\",\"name\":\"qa-repro.example\"}"
  # Precondition check: only www.qa-repro.example remains, with no redirectForName.
  python3 scripts/qa-mcp.py --key-file <key.json> call list_custom_domains \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"${SRV}\"}"

  # 2. Bug — add the apex explicitly; auto-pairing silently overwrites www.qa-repro.example
  #    with redirectForName: "qa-repro.example":
  python3 scripts/qa-mcp.py --key-file <key.json> call add_custom_domain \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"${SRV}\",\"name\":\"qa-repro.example\"}"
  python3 scripts/qa-mcp.py --key-file <key.json> call list_custom_domains \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"${SRV}\"}"

  # 3. Bug — deleting qa-repro.example now cascade-deletes the pre-existing www.qa-repro.example too:
  python3 scripts/qa-mcp.py --key-file <key.json> call delete_custom_domain \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"${SRV}\",\"name\":\"qa-repro.example\"}"
  python3 scripts/qa-mcp.py --key-file <key.json> call list_custom_domains \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"${SRV}\"}"
  # -> [] (both domains gone)

  # Same defect reproduces identically via REST POST/GET/DELETE /v1/services/${SRV}/custom-domains
  # and GraphQL addCustomDomain / customDomains / deleteCustomDomain (and symmetrically when apex
  # already exists directly served and www is added later).
  ```

- **Expected / actual:**
  - **Expected:** Auto-pairing an apex/`www.` sibling on `AddDomain` must be create-only: if the sibling is already claimed on the service (whether directly served with `redirectForName == ""` or already configured), adding the other host must leave the pre-existing sibling's `redirectForName` untouched, making both domains independent directly-served hosts (matching `DeleteDomain`'s documented independence invariant at `domains.go:1906-1908` and Render's custom-domain semantics). Deleting the newly added host later must remove only that host and preserve the pre-existing directly-served sibling. Only an explicit caller add (`redirectForName == ""`) should clear an existing auto-paired redirect.
  - **Actual:**
    - Adding `qa-20261130-88942b.example` when `www.qa-20261130-88942b.example` was already directly served (`redirectForName` omitted) silently mutated the existing `www` record (`cdm-dc6r8sksie6s73f5mv8g`) to `"redirectForName": "qa-20261130-88942b.example"`.
    - Deleting `qa-20261130-88942b.example` then cascade-deleted `cdm-dc6r8sksie6s73f5mv8g` (`www.qa-20261130-88942b.example`), leaving `list_custom_domains` empty (`[]`).
    - On REST, `POST /v1/services/{id}/custom-domains` returned a 1-element `201` array containing only the newly added apex (`created == false` on the sibling `addOne` call), hiding the silent mutation of the pre-existing `www` record until a subsequent `GET`, and `DELETE` on the apex wiped both records.
    - On GraphQL, `addCustomDomain` mutated the pre-existing `www` domain's `redirectForName` and `deleteCustomDomain` on the apex wiped both.
    - When the pre-existing domain is already `verified` (`claim.ClaimState == "verified"`), `domains.go:1818-1826` immediately calls `s.projectDomainClaims`, rewriting `App.Spec.HostRedirects` on the live `App` CR and turning live traffic on the pre-existing host into a redirect.
- **Wire evidence:**
  - **MCP (`srv-dc6r6lkc1a4c739ev950`):**
    - `add_custom_domain` `www.qa-20261130-88942b.example` (`rndr-id: 27c27071-3fab-c5d3`) → `200`, created `cdm-dc6r8sksie6s73f5mv8g` (directly served) + auto-paired `qa-20261130-88942b.example`.
    - Deleted auto-paired apex, leaving only `cdm-dc6r8sksie6s73f5mv8g` (`www.qa-20261130-88942b.example`, directly served).
    - `add_custom_domain` `qa-20261130-88942b.example` → `200`, created `cdm-dc6r8t4sie6s73f5mvag`.
    - `list_custom_domains` (`rndr-id: 1b46734d-8305-4ab2`) → `200`: `cdm-dc6r8sksie6s73f5mv8g` (`www.qa-20261130-88942b.example`) now carried `"redirectForName": "qa-20261130-88942b.example"`.
    - `delete_custom_domain` `qa-20261130-88942b.example` (`rndr-id: c845b94a-e7c9-a2ff`) → `200`; `list_custom_domains` (`rndr-id: 59940e8b-4d35-9e95`) → `200` `{"customDomains":[]}`.
  - **REST (`srv-dc6r6lkc1a4c739ev950`):**
    - Established directly-served `cdm-dc6r9kcsie6s73f5mvf0` (`www.qa-20261130-88942b-r.example`), deleted auto-paired apex.
    - `POST /v1/services/srv-dc6r6lkc1a4c739ev950/custom-domains` `{"name":"qa-20261130-88942b-r.example"}` (`rndr-id: 6e03ac65-9b6c-3bc8`) → `201` with a 1-element array (omitting the mutated `www` row).
    - `GET /v1/services/srv-dc6r6lkc1a4c739ev950/custom-domains` (`rndr-id: 304e4aa1-d100-dc89`) → `200`: `cdm-dc6r9kcsie6s73f5mvf0` mutated to `"redirectForName": "qa-20261130-88942b-r.example"`.
    - `DELETE /v1/services/srv-dc6r6lkc1a4c739ev950/custom-domains/qa-20261130-88942b-r.example` (`rndr-id: 52731237-75eb-7b9e`) → `204`; subsequent `GET` → `200` `[]`.
  - **GraphQL (`srv-dc6r6lkc1a4c739ev950`):**
    - Established directly-served `cdm-dc6r9rkc1a4c739ev9dg` (`www.qa-20261130-88942b-g.example`), deleted auto-paired apex.
    - `addCustomDomain` (`qa-20261130-88942b-g.example`, `rndr-id: 1cf2c4fc-086f-a7b6`) → `200`; `customDomains` (`rndr-id: 4ff1b3c8-ac21-3905`) → `200`: `cdm-dc6r9rkc1a4c739ev9dg` mutated to `"redirectForName": "qa-20261130-88942b-g.example"`.
    - `DELETE` on `qa-20261130-88942b-g.example` (`rndr-id: 12bc2fa4-b334-fc48`) → `204`; subsequent `customDomains` → `[]`.
  - **Cleanup confirmation:** `DELETE /v1/services/srv-dc6r6lkc1a4c739ev950` (`rndr-id: 9bc5f306-7172-21bd`) → `204`; `GET /v1/services/srv-dc6r6lkc1a4c739ev950` → `404`.
- **Attribution:** server (`lego/backend/internal/apps`, `lego/backend/internal/store`)
- **Root cause:**
  - `lego/backend/internal/apps/domains.go:1727-1735` (`addDomainPair`): after adding the requested primary host (`redirectForName == ""`), unconditionally calls `s.addOne(ctx, appName, sib, view.Name)` whenever `wwwSibling(view.Name) != ""`.
  - `lego/backend/internal/apps/domains.go:1796-1827` (store-managed path in `addOne`): short-circuits only on `if !newClaim && existing.RedirectForName == redirectForName`. When `redirectForName != ""` (auto-pair) and the sibling already exists with `existing.RedirectForName == ""`, the condition is false and `addOne` calls `claims.AddDomainClaim(ctx, appID, hostname, redirectForName)` — which runs `UPDATE domains SET redirect_for_name = $3 WHERE app_id = $1 AND host = $2` (`lego/backend/internal/store/store.go:1872-1874`) and then projects live `HostRedirects` (`domains.go:1818-1826`) if `claim.ClaimState == "verified"`.
  - `lego/backend/internal/apps/domains.go:1829-1860` (storeless / CR path in `addOne`): identical flaw — short-circuits only on `if present && app.Spec.HostRedirects[hostname] == redirectForName`, otherwise overwrites both `s.Store.AddDomain` (`lego/backend/internal/store/store.go:2137-2142`) and `setHostRedirect(app, hostname, redirectForName)` (`domains.go:1855`).
  - `lego/backend/internal/apps/domains.go:1957-1965`, `:1979-1984`, and `store.RemoveDomain`: cascade-delete any domain whose `redirect_for_name` equals the deleted host, so the silently hijacked domain is destroyed when the newly added host is removed.
- **Fix:**
  - In `apps.Service.addOne`:
    - Store-managed path (`lego/backend/internal/apps/domains.go:1796`): when `!newClaim && (redirectForName != "" || existing.RedirectForName == redirectForName)`, return `s.domainClaimView(ctx, app, existing, s.platformHost(app)), false, nil` without touching the claim or projecting.
    - Storeless / CR path (`lego/backend/internal/apps/domains.go:1831`): when `present && (redirectForName != "" || app.Spec.HostRedirects[hostname] == redirectForName)`, return `s.domainView(ctx, app, hostname, s.platformHost(app)), false, nil` without touching the store or CR.
  - Defense in depth against concurrent apex + `www` adds in the store layer:
    - In `PGStore.AddDomainClaim` (`lego/backend/internal/store/store.go:1872-1874`) and `PGStore.AddDomain` (`lego/backend/internal/store/store.go:2137-2142`) — and the test fake `memoryDomainClaimStore.AddDomainClaim` (`lego/backend/internal/apps/domains_test.go:204`) — when the row already exists for the same `appID` and `redirect != ""` (auto-paired sibling), return the existing row unchanged instead of executing `UPDATE domains SET redirect_for_name = $3`. Only explicit adds (`redirect == ""`) should clear an existing `redirect_for_name`.
  - Surface impact: fixes MCP (`add_custom_domain`), REST (`POST /v1/services/{id}/custom-domains`), and GraphQL (`addCustomDomain`) together because all three route through `apps.Service.addDomainPair` / `AddDomain`.
- **Blast radius:** `lego/backend/internal/apps/domains.go`, `lego/backend/internal/store/store.go`, `lego/backend/internal/apps/domains_test.go`, and store domain tests in `lego/backend/internal/store/`.
- **Regression checks:**
  - Add unit tests in `lego/backend/internal/apps/domains_test.go` (covering both store-managed — pending and verified — and storeless paths, and both directions: `www` first then apex, and apex first then `www`) asserting:
    1. Adding `www.foo.com`, deleting auto-paired `foo.com`, then explicitly adding `foo.com` leaves `www.foo.com` with `RedirectForName == ""` (and leaves `App.Spec.HostRedirects` empty when verified).
    2. Subsequently deleting `foo.com` removes only `foo.com` and preserves `www.foo.com` intact in both the claim store and `App.Spec.Hosts`.
    3. Explicitly re-adding an auto-paired redirecting sibling (`redirectForName == ""`) still clears its redirect so the two hosts become independent (`TestManagedDomainPairExplicitSiblingIsIndependent` keeps passing).
  - Add a `PGStore` test in `lego/backend/internal/store/` asserting `AddDomainClaim` / `AddDomain` with non-empty `redirectForName` does not overwrite an existing directly-served row owned by the same `appID`.
  - `cd lego/backend && go test ./internal/apps/... ./internal/store/... ./internal/api -run 'Test.*Domain'`.
  - Post-deploy live check: replay the MCP/REST/GraphQL repro on a disposable service and confirm `www` keeps `redirectForName` absent and survives deleting the apex.
- **Unverified:** Live production repro used unverified domain claims (cannot point real external DNS during QA); immediate live `App.Spec.HostRedirects` projection rewrite when the pre-existing domain is verified (`claim.ClaimState == "verified"`) was verified directly in `lego/backend/internal/apps/domains.go:1818-1826`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `addDomainPair`, `addOne`, `redirectForName`, and `redirect_for_name` — `w34-routine/302` covers cross-service pending claims and `w34-routine/327` covers `PlanChangeEffects` double-counting auto-paired domains; zero open or closed items cover `addOne` / `AddDomainClaim` overwriting a pre-existing directly-served sibling's `redirectForName` and causing cascade deletion. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff in `lego/backend/internal/apps/domains.go` and `lego/backend/internal/store/store.go` between deployed pin `8048b36f0c0b` and `origin/main` `991ee65ae8`).
- **Estimate:** ~30m
