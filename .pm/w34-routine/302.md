# 302 — Pending custom-domain claims bypass `www<->apex` sibling uniqueness across services and workspaces in `AddDomain`, `ReplaceDomainClaims`, `PromoteDomainClaim`, and `DomainHostsClaimed`

Why: `apps.Service.hostClaimedElsewhere` (`lego/backend/internal/apps/domains.go:1368-1374`) → `listHostClaims` (`:1428-1434`) only indexes Kubernetes `App.Spec.Host`/`App.Spec.Hosts` (which hold only **verified** claims via `applyVerifiedDomainClaims`, `:885-912`), while Postgres `PGStore.AddDomainClaim` (`lego/backend/internal/store/store.go:1829-1881`), `ReplaceDomainClaims` (`:2027-2090`), `DomainHostsClaimed` (`:2679-2693`), and `PromoteDomainClaim` (`:1974-2023`, `store/domain_overlap.go:67-83`) only check exact `host` uniqueness and wildcard overlap — never `wwwSibling(host)`. As a result, whenever Service A holds a pending custom-domain claim on `foo.com` (or `www.foo.com`) without its sibling, Service B (in the same or a different workspace) can claim the `www<->apex` sibling across MCP, REST, GraphQL, `create_static_site` dry-run, and Blueprint creates, splitting the pair across two services/tenants and allowing both halves to verify.

### Claiming the `www<->apex` sibling of another service's pending custom domain succeeds (`200`/`201`) across MCP, REST, GraphQL, and `dryRun` service creation instead of returning `409 CUSTOM_DOMAIN_IN_USE`

- **Severity:** major
- **Versions:** deployed pin `16206ec48ba7` (`ac1f17281c`, `origin/main` `e8a7d02361`; zero Go diff on `domains.go`, `store.go`, `domain_overlap.go` vs deployed pin); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoints `/mcp` (`https://api.bex.co/mcp`), REST `/v1/services/{id}/custom-domains`, and `/graphql` (`https://api.bex.co/graphql`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), disposable free web services `srv-dc6bpesuoe8c73fu6t9g` (`qa-20261129-5414d6-web1`) and `srv-dc6bpf0ukphs739apivg` (`qa-20261129-5414d6-web2`, both deleted and verified absent `404`), run-minted all-permissions API key (revoked after run).
- **Repro:**
  ```sh
  # 1. Add apex on web1 (auto-pairs www) then remove the generated www sibling, leaving apex pending on web1:
  python3 scripts/qa-mcp.py --key-file <key.json> call add_custom_domain \
    '{"serviceId":"<web1>","name":"qa-5414d6-split.com"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call delete_custom_domain \
    '{"serviceId":"<web1>","name":"www.qa-5414d6-split.com"}'

  # 2. Control — adding the exact pending host on web2 IS rejected with CUSTOM_DOMAIN_IN_USE:
  python3 scripts/qa-mcp.py --key-file <key.json> call add_custom_domain \
    '{"serviceId":"<web2>","name":"qa-5414d6-split.com"}'
  # -> isError: true "CUSTOM_DOMAIN_IN_USE: this domain already exists on another site"

  # 3. Bug (MCP, apex -> www) — adding the www sibling on web2 SUCCEEDS:
  python3 scripts/qa-mcp.py --key-file <key.json> call add_custom_domain \
    '{"serviceId":"<web2>","name":"www.qa-5414d6-split.com"}'
  # -> 200 OK, creates cdm-... on web2 while web1 still holds qa-5414d6-split.com

  # 4. Bug (MCP dryRun create_static_site) — dry-run with www sibling while apex is pending on web1 SUCCEEDS:
  python3 scripts/qa-mcp.py --key-file <key.json> call create_static_site \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","name":"qa-ss-dry","repo":"https://github.com/bex-co/bex","publishPath":".","domains":["www.qa-5414d6-split.com"],"dryRun":true}'
  # -> 200 OK with serviceDetails.url "https://www.qa-5414d6-split.com"

  # 5. Bug (REST, apex -> www) — same split succeeds via REST:
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST "/v1/services/<web1>/custom-domains" '{"name":"qa-5414d6-split2.com"}'
  python3 scripts/qa-mcp.py --key-file <key.json> rest DELETE "/v1/services/<web1>/custom-domains/www.qa-5414d6-split2.com"
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST "/v1/services/<web2>/custom-domains" '{"name":"www.qa-5414d6-split2.com"}'
  # -> 201 Created on web2

  # 6. Bug (GraphQL, reverse direction www -> apex) — same split succeeds via GraphQL:
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'mutation($id:String!,$n:String!){ addCustomDomain(id:$id,name:$n){ id name domainType verificationStatus } }' \
    '{"id":"<web1>","n":"www.qa-5414d6-split3.com"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call delete_custom_domain \
    '{"serviceId":"<web1>","name":"qa-5414d6-split3.com"}'
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'mutation($id:String!,$n:String!){ addCustomDomain(id:$id,name:$n){ id name domainType verificationStatus } }' \
    '{"id":"<web2>","n":"qa-5414d6-split3.com"}'
  # -> 200 OK on web2
  ```
- **Expected / actual:**
  - **Expected:** Matching Render's cross-site `www<->apex` reservation rule (`lego/backend/internal/apps/domains.go:1358-1365`, `w6/m23 t004`), an active (unexpired pending or verified) claim on `example.com` or `www.example.com` on Service A must block Service B (in the same or another workspace) from claiming its `www<->apex` sibling on every write and preview path (`AddDomain`, `Create`/`planNewApp` dry-run, Blueprint `ReplaceDomainClaims`, and `PromoteDomainClaim`) with `409 CUSTOM_DOMAIN_IN_USE` ("this domain already exists on another site"), and reclaim an expired (>48h) pending sibling consistently with exact-host expiry.
  - **Actual:** Adding the exact pending host on `web2` fails with `CUSTOM_DOMAIN_IN_USE`, but adding the `www<->apex` sibling on `web2` succeeds across MCP (`200`), REST (`201`), GraphQL (`200`), and `create_static_site(dryRun: true)` (`200`), leaving `web1` holding the apex and `web2` holding `www.` (and vice versa). Because `checkAndPromoteClaim` and `PromoteDomainClaim` also omit `wwwSibling` checks, two services (or two workspaces) holding split pending claims can both promote to verified and serve split halves of the same `www<->apex` pair.
- **Wire evidence:**
  - Control (exact pending host collision): MCP `add_custom_domain(web2, "qa-5414d6-split.com")` while `web1` held `cdm-dc6bqagukphs739apj10` (`qa-5414d6-split.com`) → `200`, `isError: true`, `"CUSTOM_DOMAIN_IN_USE: this domain already exists on another site"` (`rndr-id: ca646201-a152-395f`).
  - MCP (`apex -> www`): added `qa-5414d6-split.com` on `web1` (`rndr-id: 13353a6e-c150-3872`, `cdm-dc6bqagukphs739apj10`), deleted `www.qa-5414d6-split.com` from `web1` (`rndr-id: 61744fa0-f794-ab16`), then called `add_custom_domain(web2, "www.qa-5414d6-split.com")` (`rndr-id: 2cde60e8-08d9-a3df`) → `200 OK`, returned `cdm-dc6bqnkuoe8c73fu6ui0` (`name: "www.qa-5414d6-split.com"`, `server.id: "srv-dc6bpf0ukphs739apivg"`).
  - MCP `dryRun`: after deleting `www.qa-5414d6-split.com` from `web2` (`rndr-id: 27e438b4-8fc4-467c`) while `qa-5414d6-split.com` remained pending on `web1`, `create_static_site(dryRun: true, domains: ["www.qa-5414d6-split.com"])` (`rndr-id: f6bfe5ba-2390-3282`) → `200 OK`, returned `serviceDetails.url: "https://www.qa-5414d6-split.com"`.
  - REST (`apex -> www`): `POST /v1/services/{web1}/custom-domains` `qa-5414d6-split2.com` (`rndr-id: cb52f869-17a5-f9f9` → `201`), `DELETE .../www.qa-5414d6-split2.com` (`rndr-id: c4e4728c-a2df-b99b` → `204`), `POST /v1/services/{web2}/custom-domains` `www.qa-5414d6-split2.com` (`rndr-id: 1db3a4b3-bb97-db23`) → `201 Created`, returned `cdm-dc6bqc4uoe8c73fu6ua0` on `web2`.
  - GraphQL (`www -> apex`): `addCustomDomain(web1, "www.qa-5414d6-split3.com")` (`rndr-id: f1d41120-c290-fdf0` → `200`, `cdm-dc6bqnsuoe8c73fu6uk0`), deleted `qa-5414d6-split3.com` from `web1` (`rndr-id: e0c7757c-6c2c-c583`), then `addCustomDomain(web2, "qa-5414d6-split3.com")` (`rndr-id: a96f679d-0c7a-756f`) → `200 OK`, returned `cdm-dc6bqo4uoe8c73fu6um0` on `web2`.
- **Attribution:** server (`lego/backend/internal/apps` and `lego/backend/internal/store`)
- **Root cause:**
  - `lego/backend/internal/apps/domains.go:1368-1374,1428-1434,1530-1543`: `hostClaimedElsewhere` → `listHostClaims` only scans Kubernetes `App.Spec.Host` and `App.Spec.Hosts`. For Postgres-backed managed Apps, `applyVerifiedDomainClaims` (`domains.go:885-912`) only projects `claim_state == "verified"` rows into `App.Spec`, so pending claims in `domains` are invisible to `hostClaims.claimedElsewhere`'s `wwwSibling(host)` lookup (`domains.go:1539`).
  - `lego/backend/internal/store/store.go:1829-1881`: `PGStore.AddDomainClaim` deletes expired pending claims and enforces uniqueness only on exact `host` (`ON CONFLICT (host) DO NOTHING` + `SELECT ... WHERE host = $1`), with no `www<->apex` sibling lock or check against another `app_id`.
  - `lego/backend/internal/store/store.go:2027-2090`: `PGStore.ReplaceDomainClaims` (used by `Create` and Blueprint sync) similarly checks and reclaims only exact `host = ANY($1)` / `ON CONFLICT (host)`, allowing a service create or Blueprint declaring only `["www.foo.com"]` to split a pending `foo.com` claim on another service.
  - `lego/backend/internal/store/store.go:2679-2693` and `lego/backend/internal/apps/service.go:2794-2809`: `PGStore.DomainHostsClaimed` (used by `planNewApp` for creates, `dryRun`, and Blueprint previews) queries only `WHERE host = ANY($1) AND NOT (expiredPendingClaim)` without expanding `wwwSibling(host)`.
  - `lego/backend/internal/apps/domains.go:1104-1114`, `lego/backend/internal/store/store.go:1991-1998`, and `lego/backend/internal/store/domain_overlap.go:67-83`: `checkAndPromoteClaim` calls `hostCoveredElsewhere` (wildcards only) rather than `hostClaimedElsewhere`, and `PGStore.PromoteDomainClaim` calls `verifiedOverlapElsewhere` (wildcards only), so once two services hold split pending claims neither the pre-check nor the serialized store promotion prevents both from verifying.
- **Fix:**
  - Add a shared canonical `WWWSibling(host string) string` helper in `lego/backend/internal/store/` (using `publicsuffix.EffectiveTLDPlusOne`, mirroring `apps.wwwSibling` at `domains.go:506` so `store` and `apps` cannot drift — `apps.wwwSibling` can delegate to `store.WWWSibling`).
  - In `PGStore.AddDomainClaim` (`store/store.go:1829-1881`): acquire `lockDomainOverlap(ctx, tx, host)` (which already locks the registrable domain shared by `foo.com` and `www.foo.com`, `domain_overlap.go:41-51`) before checking/writing; if `sib := WWWSibling(host); sib != ""`, delete any expired pending row for `sib` owned by another `app_id` and refuse with `ErrConflict` if any row for `sib` with `app_id <> $appID` still exists (pending or verified).
  - In `PGStore.ReplaceDomainClaims` (`store/store.go:2027-2090`): lock each declared host's overlap domain in sorted order (preventing deadlocks), reclaim expired pending claims for declared hosts and their `WWWSibling`s owned by other apps, and refuse with `ErrConflict` if any non-expired row exists for `host` or `WWWSibling(host)` with `app_id <> appID`.
  - In `PGStore.DomainHostsClaimed` (`store/store.go:2679-2693`) or its caller `planNewApp` (`apps/service.go:2794-2809`): check both each candidate `host` and its `WWWSibling(host)` against non-expired rows in `domains`, returning the caller's conflicting host (not the other tenant's sibling name, preserving cross-tenant privacy and Blueprint path location).
  - In `PGStore.PromoteDomainClaim` (`store/store.go:1991-1998`, under the existing `lockDomainOverlap` transaction): also refuse promotion (returning `ErrDomainCovered` or `ErrConflict`) if `WWWSibling(current.Host)` is already `verified` on another `app_id` (defense-in-depth for any pre-existing split pending rows already in production Postgres).
  - Surface impact: fixes MCP (`add_custom_domain`, `create_web_service`, `create_static_site`, `deploy`, `validate_bex_yml`, `preview_blueprint`, `create_blueprint`), REST, and GraphQL uniformly.
- **Blast radius:** `lego/backend/internal/store/{domain_overlap.go,store.go,store_pg_test.go,domain_overlap_pg_test.go}` and `lego/backend/internal/apps/{domains.go,service.go,domains_test.go}`. No schema migration required (`domains.host` already has a unique index and `lockDomainOverlap` already keys on eTLD+1).
- **Regression checks:**
  - Add Postgres-backed tests in `lego/backend/internal/store/store_pg_test.go`:
    1. `AddDomainClaim(appA, "split.example.com")` then `AddDomainClaim(appB, "www.split.example.com")` (and reverse `www` → apex, both same-tenant and cross-tenant) fails with `ErrConflict`, including concurrent racing adds.
    2. `AddDomainClaim(appA, "split.example.com")` with `created_at` older than 48h (expired pending) allows `appB` to claim `www.split.example.com` and reclaims the expired sibling; a `verified` sibling is never reclaimed.
    3. `ReplaceDomainClaims(appB, ["www.split.example.com"])` and `DomainHostsClaimed(["www.split.example.com"])` reject while `appA` holds a fresh pending `split.example.com`.
    4. `PromoteDomainClaim` refuses promoting `www.split.example.com` on `appB` if `split.example.com` is already verified on `appA`.
  - Add service/API tests in `lego/backend/internal/apps/domains_test.go` covering `AddDomain`, `Create` (`dryRun: true` and real), and `delete www` → `add www on service B` returning `409 CUSTOM_DOMAIN_IN_USE`.
  - `cd lego/backend && go test ./internal/store/... ./internal/apps/... -run 'Test.*Domain'` passes.
  - Post-deploy live check: repeat Steps 1–4 above on two disposable free services in `bex-canary`, confirm `CUSTOM_DOMAIN_IN_USE` on MCP/REST/GraphQL/`dryRun`, then delete both fixtures.
- **Unverified:** Cross-workspace split and `PromoteDomainClaim` verifying both split pending rows were verified by code inspection (`store.go:1829-1881,1974-2023` and `domain_overlap.go:67-83` have no `app_id`/tenant `wwwSibling` guard); same-workspace cross-service split was reproduced live across MCP, REST, GraphQL (both `apex -> www` and `www -> apex`), and `create_static_site(dryRun: true)`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `wwwSibling`, `hostClaimedElsewhere`, `AddDomainClaim`, `ReplaceDomainClaims`, `DomainHostsClaimed`, and `PromoteDomainClaim` — zero existing items cover pending `www<->apex` sibling split-brain (`w34-routine/293` covers `list_custom_domains` cursor paging). Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff on `domains.go`, `store.go`, `domain_overlap.go` between deployed pin `16206ec48ba7` and `origin/main` `e8a7d02361`).
- **Estimate:** ~40m
