# w36 · m1146 — Entry-chunk & post-hydration JS diet: cut non-Ory page initial JS from 1,440 to ≤700 KiB gzip

**Worker:** worker36 **Goal:** undo the 3× dashboard JS regression since `w9/m60` (now `6,837.4 KiB raw / 1,440.3 KiB gz6` on every non-Ory page at `0f1c35c17e`) by removing the unconditional `2,422.3 KiB raw / 442.4 KiB gz6` post-hydration `@ory/elements-react` `OryLocales` download on non-Ory routes, moving all 13 exporting route components into `src/features/`, severing runtime feature imports out of eager skeletons, switching `style.css`/`oryElementsCss` to immutable `?url` stylesheets, splitting monolithic `graphql/definitions.ts` codegen, and adding a client bundle visualizer + CI budget gate. **Status:** todo

## Tasks (in order)

| id   | title                                                                                                                                      | est   | depends_on                                                               |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------ | ----- | ------------------------------------------------------------------------ |
| t001 | [Mount bare `<AppToaster />` in `RootProvider` and make `OryToast` self-contained so non-Ory pages load 0 KiB of `OryLocales`](t001.md)    | 1h    | —                                                                        |
| t002 | [Move exported components out of all 13 exporting route files into `src/features/` and tighten `no-new-route-component-export`](t002.md)   | 1h45m | —                                                                        |
| t003 | [Sever runtime feature imports (`cronstrue/i18n`, `cmdk`, `webhooks-panel`, `date-fns/locale`) from eager skeleton modules](t003.md)       | 1h15m | —                                                                        |
| t004 | [Serve `style.css` and `oryElementsCss` via `?url` `<link rel="stylesheet">` instead of `?inline` while preserving `@layer` order](t004.md) | 45m   | —                                                                        |
| t005 | [Split `graphql/definitions*.ts` codegen into per-`.graphql`-file outputs (`near-operation-file`) so Rollup chunk-splits ASTs](t005.md)    | 1h15m | —                                                                        |
| t006 | [Scope `ANALYZE=1` visualizer to client builds and add a client entry-chunk & post-hydration JS budget guard](t006.md)                     | 35m   | w36/m1146/t001, w36/m1146/t002, w36/m1146/t003, w36/m1146/t004, w36/m1146/t005 |
| t007 | [Simplify](t007.md)                                                                                                                        | 20m   | w36/m1146/t006                                                           |
| t008 | [Test coverage](t008.md)                                                                                                                   | 30m   | w36/m1146/t006                                                           |
| t009 | [Closeout](t009.md)                                                                                                                        | 10m   | w36/m1146/t007, w36/m1146/t008                                           |

## Definition of done

- A production `yarn build` reports total initial JS (eager entry + eager vendor chunks + any post-hydration chunks loaded on `/`) **≤ 700 KiB gzip** (level 6; down from **1,440.3 KiB gz6 / 6,837.4 KiB raw**), with the entry chunk alone **≤ 510 KiB gz6** (down from **803.2 KiB gz6 / 3,776.3 KiB raw**) and **0 KiB** of `@ory/elements-react` / `OryLocales` downloaded on non-Ory routes (down from **442.4 KiB gz6 / 2,422.3 KiB raw**).
- The client entry chunk contains **0** `OryLocales` entries, **0** `cronstrue` locale tables, **0** `@tanstack/react-virtual` references, **0** `react-hook-form` runtime, **0** `cmdk` runtime, **0** inlined `style.css` / `oryElementsCss` strings, and **< 60** GraphQL `OperationDefinition` ASTs (down from **454**).
- `.vite/manifest.json` emits lazy `?tsr-split` chunks for `env-groups.tsx`, `env-groups_.$groupId.tsx`, `webhooks_.new.tsx`, `agents.tsx`, and all 9 `services.$serviceId.{disk,env,events,headers,logs,metrics,redirects,settings,shell}.tsx` routes; `no-new-route-component-export.test.ts` has an empty `ALLOWLIST` and bans any non-`Route` value export.
- `style.css` and `oryElementsCss` load as immutable `/_assets/*.css` stylesheets with `appCss` ordered ahead of `oryElementsCss` (`ory-theme-style-scoping.test.ts` green), zero FOUC on SSR, and translated Ory toasts working on `/settings` and `/auth/reset-password` (including after navigating away to `/` while a toast is active).
- `route-pending-chunk.test.ts` and `route-skeleton-manifest.test.ts` remain green (`w3/066` preserved), `ANALYZE=1 yarn build` produces a client treemap not overwritten by Nitro, and an automated bundle-budget guard enforces the ceilings.
- `cd dashboard && yarn lint && yarn test` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm diagnoze where we need performance optimization for dashboard` (2026-12-14, item 1), independently verified and reshaped by adversarial verifier against fresh build + source at `0f1c35c17e` (`1e20c997a2` carries no dashboard diffs):
  - `dashboard/src/common/providers/root-provider.tsx:16,54-56` unconditionally lazy-mounts `ory-toaster.tsx`, pulling `_assets/index-BE2tUAxn.js` (`2,422.3 KiB raw / 442.4 KiB gz6` — `402.4 KiB gz6` of which is all 83 `OryLocales`) on every non-Ory page load.
  - 13 exporting route files (`env-groups.tsx`, `env-groups_.$groupId.tsx`, `webhooks_.new.tsx`, `agents.tsx:130`, and all 9 `services.$serviceId.{disk,env,events,headers,logs,metrics,redirects,settings,shell}.tsx` cross-imported by `static.$serviceId.*`) pin `~650+ KiB raw / ~200–225 KiB gz6` into `index-CEpaTedQ.js` (`552.1 KiB raw / 161.4 KiB gz6` from the 9 service tabs incl. `@tanstack/react-virtual`, plus `41.9 KiB raw / 15.1 KiB gz6` `react-hook-form` from `agents.tsx:130`).
  - `dashboard/src/common/components/route-skeletons.tsx` (`177.3 KiB`, 91 ungrouped `pendingComponent` routes) pulls `cronstrue/i18n` (`166.3 KiB raw / 28.2 KiB gz6`), `cmdk` (`14.2 KiB raw / 5.3 KiB gz6`), and `webhooks-panel.tsx` (112 transitive files) into entry.
  - `dashboard/src/routes/__root.tsx:20` (`style.css?inline`, `203.8 KiB raw / 32.2 KiB gz6`) and `dashboard/src/common/lib/ory/theme-styles.ts:1` (`oryElementsCss?inline`, `54.3 KiB raw / 8.1 KiB gz6`) add `42.8 KiB` marginal gz6 to the JS entry chunk and duplicate `32.2 KiB gz` into every uncacheable SSR HTML response.
  - `dashboard/src/graphql/definitions*.ts` (`967.6 KB` for `definitions.ts` alone — near the 1 MiB `scripts/repo-artifact-guard.sh` limit) pins 454/466 `DocumentNode`s (`740.0 KiB raw / ~24–28 KiB gz6` recoverable) into entry.
  - `dashboard/vite.config.ts:422-430` lets Nitro's SSR pass overwrite `.output/bundle-analysis.html`.
- **Goal linkage:** `docs/ADR008-vision.md` — the dashboard is the human surface of the Render alternative; cutting initial JS in half directly improves TTI/LCP on every workspace.
- **Expected outcome:** Initial JS on non-Ory pages drops by `~740–820 KiB gzip` (`~51–57%`, `~4.5+ MiB raw`), CSS becomes immutable-cached across document loads, and automated guards prevent future regressions.
- **Why now:** Every new Render-parity feature currently adds GraphQL ASTs and skeleton/route-export weight straight into the entry chunk, and `definitions.ts` is already `967.6 KB` against the 1 MiB artifact guard.
- **Render parity:** Omitted — pure bundling, code-splitting, and asset-delivery optimization with no REST/GraphQL/MCP or visible UI/CSS/toast behavior change (same precedent as `w9/done/m60`).
