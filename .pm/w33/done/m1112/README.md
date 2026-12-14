# w33 · m1112 — Bring Dashboard Static-Site Redirects/Rewrites and Headers editors to Render parity

**Worker:** worker33 **Goal:** give the Dashboard's Static-Site Redirects/Rewrites and Headers pages Render's column order (`Source | Destination | Action`), accessible rule-priority reordering, dirty-navigation protection, stable row keys backed by server rule `id`s, and client-side 100-rule-cap and private external-rewrite host validation across all 8 locales. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Add accessible rule priority reordering and Render `Source \| Destination \| Action` columns to `RoutesEditor` — **DONE** | 45m | — |
| [t002](done/t002.md) | Wire `useUnsavedChangesWarning` and stable row keys (backed by `w33/m1111` server rule `id`s) into `RoutesEditor` and `HeadersEditor` — **DONE** | 35m | t001 |
| [t003](done/t003.md) | Add client-side 100-rule cap and canonical private/loopback external-rewrite host validation plus all 8 service locales — **DONE** | 40m | — |
| [t004](done/t004.md) | Add component and validation regression tests for reordering, dirty-nav warning, focus stability, cap, and rewrite-host checks — **DONE** | 35m | t001, t002, t003 |
| [t005](done/t005.md) | Render parity — verify Redirects/Rewrites and Headers editors against Render docs and GraphQL/REST contracts — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — `/simplify` over changed dashboard code — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — run dashboard lint, i18n locale-parity, schema-validity, and static-site test suites — **DONE** | 20m | t005, t006 |
| [t008](done/t008.md) | Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links — **DONE** | 15m | t007 |

## Definition of done

- `RoutesEditor` (`dashboard/src/features/services/components/static-site-section.tsx`) uses Render's `Source | Destination | Action` column order and provides accessible priority reordering controls (e.g., move up / move down buttons with keyboard support, disabled cleanly at the list ends and hidden/disabled for read-only roles) so users can place new rules above catch-all `/*` rules without deleting and re-entering rows; saving persists the reordered array in exact top-to-bottom priority order.
- Both `RoutesEditor` and `HeadersEditor` wire `useUnsavedChangesWarning` while dirty (clearing cleanly after save or discard/reset) and use stable client row keys (seeded from `w33/m1111` server `id` selected in `dashboard/src/features/services/api/static-site.graphql` plus monotonic client keys for newly added rows — never `key={i}`) so deleting or reordering middle rows preserves focus, input state, and per-row error state cleanly.
- `dashboard/src/features/services/lib/static-rule-validation.ts` and `static-site-section.tsx` enforce the server's 100-rule cap (`maxStaticRoutes` / `maxStaticHeaders`) before Save and flag `type === "rewrite"` external destinations whose canonical literal host is loopback, private, link-local, or cluster-internal (`localhost`, `127.0.0.0/8`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `169.254.0.0/16`, `::1`, `fc00::/7`, `fe80::/10`, `*.local`, `*.internal`, `*.svc`, `*.cluster.local`), aligning with `docs/ADR103-security-review-static-rewrite-proxy.md` row #4 while remaining strictly orthogonal to `w34-routine/blocked/105`.
- All new UI and validation strings are added across all 8 service locales (`de`, `en`, `es`, `ja`, `ko`, `pt`, `ru`, `zh`) with `locale-parity.test.ts` green.
- `cd dashboard && yarn lint && yarn test` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w5` (2026-12-13, Static Sites Render parity, item 4), independently verified and deduped against `origin/main` (`3dcb933b94`) before filing onto `w33`. Verified directly in `dashboard/src/features/services/components/static-site-section.tsx:213-524`, `dashboard/src/features/services/lib/static-rule-validation.ts:59-74,135-253`, and `docs/ADR103-security-review-static-rewrite-proxy.md:18`. Zero open or blocked `.pm/` duplicates on `origin/main`; cleanly orthogonal to `w34-routine/blocked/105` (which tightens external host syntax, non-canonical IPv4, ports, and control characters without adding `type === "rewrite"` canonical private-host checks or the 100-rule cap). Sequence note: queued after [`w33/m1111`](../m1111/README.md) so `t002` can select `StaticRoute.id`, `StaticRoute.priority`, and `StaticHeader.id` in `static-site.graphql`.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR029](../../../../docs/ADR029-static-sites.md), [ADR103](../../../../docs/ADR103-security-review-static-rewrite-proxy.md) (row #4), and [ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md) (*Header rules · redirects / rewrites*).
- **Expected outcome:** Dashboard users manage static-site redirects/rewrites and headers with Render's table layout, instant priority reordering above catch-all rules, unsaved-change protection, bug-free row edits/deletions, and immediate inline feedback for the 100-rule cap and non-public rewrite targets.
- **Why now:** Today adding a new redirect/rewrite to any SPA with `/* → /index.html` silently appends it below `/*` where it can never match, with no way to reorder in the UI; navigating away drops unsaved edits silently; and ADR103 row #4 already claims the dashboard validator blocks literal non-public rewrite hosts.
- **Render parity task:** included (`t005`) because the Dashboard Redirects/Rewrites and Headers Manage pages and GraphQL queries change.
