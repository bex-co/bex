# w22 · m830 — Blueprint and create-time custom domains auto-pair `www`↔apex siblings and redirects, as on Render

**Worker:** worker22 **Goal:** declaring an apex or `www` custom domain in a Blueprint (`render.yaml` `domains:`) or at service create automatically creates its paired `www`↔apex sibling with `redirectForName` / `HostRedirects` (while explicit dual declarations serve both directly), and repeat Blueprint plans/syncs stay idempotent without deleting the paired sibling. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Extract shared `expandPairedDomainDeclarations` helper for apex/`www` pairing and explicit dual declarations — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Wire paired declarations through `applyOptionalCreateSpec`, Blueprint `parseService` / `replaceBlueprintDomains`, and `checkHostsClaimable` — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Align Blueprint plan/diff (`sameDomainDeclarations` in `deploy.go`) and `ValidateBlueprint` so repeat syncs of a paired domain plan `no_changes` and preserve auto-paired siblings — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Add Blueprint create/plan/sync and create-service tests and update `ADR018` (`custom-domains.md`, `deployment-sources-iac.md`) — **DONE** | 1h | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~7h15m**.

## Definition of done

1. **Blueprint auto-pairing matches Render.** Deploying a Blueprint with `domains: [example.com]` creates both `example.com` (direct) and `www.example.com` (`redirectForName: "example.com"`), and `domains: [www.example.com]` creates `www.example.com` (direct) and `example.com` (`redirectForName: "www.example.com"`). Declaring both `[example.com, www.example.com]` creates both as direct-served (`redirectForName: ""`). Non-`www` subdomains (`app.example.com`) and wildcards (`*.example.com`) remain unpaired.
2. **Idempotent Blueprint plan and sync.** Re-planning and re-syncing the same Blueprint reports `no_changes` and preserves both claims and their verification states. Syncing a Blueprint with `domains: [example.com]` over an API-created `example.com` + `www.example.com` pair preserves the pair instead of deleting `www.example.com`.
3. **Create-time consistency.** Service creation carrying `hosts` applies the same pairing rule across REST, GraphQL, and MCP, honoring quota and cross-app collision checks.
4. **Tests and docs green.** `go test ./...` (`lego/backend/`) passes, and `docs/ADR018/custom-domains.md` and `docs/ADR018/deployment-sources-iac.md` record the parity closure.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22` (2026-12-06, item 2), filed by `/pmx them to w22`; `render.com/docs/blueprint-spec`, `docs/render-artifacts/custom-domain-dns-instructions.md:8`, and code audit of `lego/backend/internal/apps/service.go:4372-4379`, `deploy.go:3808-3811`, `deploy.go:4544-4566`, and `blueprint_setting_events.go:80-105`.
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and Pillar 4 (Deploy-from-chat / `render.yaml` determinism).
- **Expected outcome:** `render.yaml` custom domains behave identically to API/dashboard custom domains instead of silently dropping `www`↔apex redirects or deleting them on re-sync.
- **Why now:** Every Blueprint declaring an apex or `www` domain currently silently diverges from Render's documented Blueprint contract and actively destroys API-created redirect siblings on sync.
- **Render parity task:** included (`t005`). Affects Blueprint validate/plan/sync and create-time custom domains on REST, GraphQL, MCP, and dashboard domain views.
