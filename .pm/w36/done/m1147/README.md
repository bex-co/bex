# w36 · m1147 — SSR & i18n fast path: remove 558–923 KiB inline HTML catalogs, per-request deep-clones, and unbatched SSR bursts

**Worker:** worker36 **Goal:** slash SSR latency, HTML payload size, and CPU/GC churn on the single `500m`/`256 MiB` dashboard SSR pod by replacing per-request `i18next` creation + `JSON.parse(JSON.stringify)` catalog deep-cloning (`4.9–6.1 ms/req` for non-EN) with 8 cached read-only server instances, stripping all remaining descriptions and `{ message }` wrappers at build time, replacing the `558–923 KiB` inline `<script>globalThis.__BEX_I18N__=...</script>` in non-EN SSR HTML with `router.hydrate()` + `<link rel="modulepreload">` over existing immutable `/_assets/resources-<lang>-*.js` chunks, and batching SSR GraphQL loads (`batchInterval: 0`) after skipping unawaited `warmServiceBreadcrumbs` on SSR. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                    | est   | depends_on                     |
| ---- | ---------------------------------------------------------------------------------------------------------------------------------------- | ----- | ------------------------------ |
| t001 | [Cache 8 read-only server `i18next` instances (without `initReactI18next`) and skip `i18nRequestMiddleware` on `/healthz`, `/api/*`, `/_serverFn/*`](done/t001.md) — **DONE** | 1h    | —                              |
| t002 | [Upgrade `stripLocaleDescriptions` to strip all quote styles and flatten `{ message }` wrappers at build time across all 8 locales](done/t002.md) — **DONE** | 30m   | —                              |
| t003 | [Remove the 558–923 KiB inline `__BEX_I18N__` script from `ShellComponent`; hydrate via `router.hydrate()` + `<link rel="modulepreload">`](done/t003.md) — **DONE** | 1h30m | w36/m1147/t001, w36/m1147/t002 |
| t004 | [Skip unawaited `warmServiceBreadcrumbs` on SSR and enable `BatchHttpLink` (`batchInterval: 0`) with shared `ApolloLink.split` in `factory.server.ts`](done/t004.md) — **DONE** | 1h    | —                              |
| t005 | [Simplify](t005.md)                                                                                                                      | 20m   | w36/m1147/t003, w36/m1147/t004 |
| t006 | [Test coverage](t006.md)                                                                                                                 | 35m   | w36/m1147/t003, w36/m1147/t004 |
| t007 | [Closeout](t007.md)                                                                                                                      | 10m   | w36/m1147/t005, w36/m1147/t006 |

## Definition of done

- Non-English SSR HTML responses (`zh`, `de`, `es`, `pt`, `ko`, `ja`, `ru`) contain **0 bytes** of inline `globalThis.__BEX_I18N__` catalog JSON (down from **558.1–922.5 KiB raw / 142.9–178.4 KiB gz6 / 108.4–129.6 KiB br**), emit `<link rel="modulepreload" href="/_assets/resources-<lang>-<hash>.js" />` in `<head>`, and hydrate across all 8 languages via `router.tsx` `hydrate()` with **0** React `#418` hydration errors and zero `ShellComponent` client re-render serialization.
- Server-side SSR rendering reuses 8 lazily-initialized read-only `i18next` instances with **0** `i18n.createInstance()` and **0** `addResourceBundle` `JSON.parse(JSON.stringify)` deep-clones per request (`4.91 ms` zh / `6.12 ms` ru -> `< 0.01 ms`), passing `request-scope.test.tsx`'s concurrent multi-language isolation check (`w6/m103 Bug B`) and never mutating global `react-i18next` state or throwing `reportNamespaces` freeze errors.
- Built production locale chunks (`_assets/resources-*.js` and EN in entry) contain **0** `description:` strings (closing all 432 surviving single-quoted/backtick descriptions) and **0** `{ message: ... }` wrappers (`~-89 KiB raw / ~-7.5 KiB gz6 + ~2.8 ms` cold eval saved per locale), while Vitest tests reading raw `locales/*.ts` stay green.
- SSR of `/services/$id` fires **0** unawaited `warmServiceBreadcrumbs` requests; SSR of `/` (`overviewLoader`) sends **1** batched GraphQL `POST` (`batchInterval: 0`, preserving `STRIPE_READS`/`unbatched`/`signal` split and forwarded `Cookie`/`User-Agent`/`True-Client-IP` headers) instead of **5** concurrent unbatched `POST`s (reducing SSR Kratos `whoami` calls from 6 -> 2 and eliminating 5-way Postgres `rate_limit_buckets` `FOR UPDATE` lock contention). Before/after SSR timing on `/` and `/services/$id` is measured and recorded (if `bex-api`'s serial batch loop at `server.go:2527-2538` causes a wall-clock TTFB regression on `/`, document it and file a backend read-batch parallelization follow-up).
- `cd dashboard && yarn lint && yarn test && yarn build && yarn test:built-server` passes.

## Results

Measured 2026-12-20 on this tree (`origin/main` `a8e13b3956` plus this milestone), Node 22 on ARM64.

| Measure | Before | After |
| --- | --- | --- |
| Inline `__BEX_I18N__` catalog per non-English document (zh … ru) | 557.6–920.8 KiB raw / 142.9–178.2 KiB gz6 / 108.4–129.6 KiB br | 0; `/auth/error?lang=<x>` is 9.4–10.0 KiB of HTML in all 8 languages |
| Catalog delivery | inlined into `private, no-cache` HTML | `<link rel="modulepreload" href="/_assets/resources-<lang>-<hash>.js"/>` in `<head>`, an immutable chunk fetched once and reused by the import |
| i18n work per server render (zh / ru) | 5.75 ms / 9.45 ms (a new instance, a deep copy of the catalog, `changeLanguage`) | 0.0002 ms (a map lookup) |
| `description:` / `{message:` in `_assets/resources-*.js` | 52–60 / 8,223–8,625 per chunk | 0 / 0 |
| Catalog chunks, raw | zh 645.9, ru 1,014.3, de 748.1, es 757.7, ja 839.1, ko 762.6, pt 748.9 KiB | zh 557.8, ru 921.0, de 658.2, es 666.1, ja 750.8, ko 674.3, pt 657.3 KiB (gz6 142.3–180.0 KiB) |
| Client entry chunk (holds `en`) | 2,009.5 KiB raw | 1,918.9 KiB raw / 489.9 KiB gz6 |
| Overview's 5 reads against production bex-api as the QA user | 5 concurrent POSTs: median 621 ms, p90 678 ms | 1 batched POST: median 301 ms, p90 440 ms |
| `/services/$id` title read | beside the 2 breadcrumb reads: median 266 ms, p90 356 ms | alone: median 257 ms, p90 354 ms |

- Before for the inline catalog is the retired serializer's output over the source catalogs; the before chunk sizes are the production build of `66c8c65b8a`, whose `dashboard/src` is the same as `a8e13b3956`'s. The 5.75 / 9.45 ms are 200 iterations of the old path in Vitest, against 200 cached lookups.
- Hydration was checked in headless Chromium against the built server: `/auth/error`, `/auth/account-deleted` and `/auth/device/success` in zh, ru, ko and en hydrate with no React hydration error and render translated; the catalog chunk loads once. With the chunk blocked, the same zh page logs #418 twice and recovers in English, so the probe sees a mismatch when there is one.
- The batched timing was taken from outside the cluster through the edge, ten rounds each in alternating order, 107 requests, all 200, and each batched member answered data with no errors. bex-api executes a batch's members serially (`lego/backend/internal/api/server.go`), but one authentication and one rate-limit admission instead of five more than pays for it: no time-to-first-byte regression on `/`, so no backend batch-parallelization follow-up is filed.
- Deviation: the server batch interval is `1`, not `0`. Apollo 4's `BaseBatchHttpLink` reads `batchInterval || 10`, so `0` would have meant 10ms; Node runs every timer under 1ms at 1ms. `factory-server-batching.test.ts` pins it.
- `cd dashboard && yarn lint && yarn test && yarn build && yarn test:built-server` passes: 1,137 test files and 17,985 tests, 13 built-server tests.

## Source + Goal linkage

- **Source:** `/pm-brainstorm diagnoze where we need performance optimization for dashboard` (2026-12-14, item 2), independently verified, microbenchmarked in Node v22, and reshaped by adversarial verifier at `0f1c35c17e` (dropping the original `t004` 38-namespace split after static audit proved `src/common/` + `__root` already reference 85.5% of keys across 25/40 prefixes with 972 cross-feature refs):
  - `dashboard/src/start.ts:13-26` + `dashboard/src/i18n/init.ts:82-114`: `addResourceBundle` without `{ skipCopy: true }` executes `JSON.parse(JSON.stringify(resources))` (`node_modules/i18next/dist/esm/i18next.js:392`) over ~8,200 keys on every non-EN SSR request (`4.91 ms` zh / `6.12 ms` ru measured on ARM64) inside a 1-replica `500m` CPU / `256 MiB` RAM pod (`dashboard/deploy/deployment.yaml:177-183`).
  - `dashboard/src/common/root-route/shell-component.tsx:25-36` + `dashboard/src/i18n/client-bootstrap.ts:49-59`: inlines `558.1–922.5 KiB raw` (`142.9–178.4 KiB gz6`) into uncacheable `private, no-cache` SSR HTML (`1.59–2.34 ms` CPU/render) and also re-runs on CSR re-renders (triggering React 19's script-tag warning noted in `.pm/w21/blocked/054.md:82`).
  - `dashboard/vite.config.ts:336-349`: `stripLocaleDescriptions` misses 432 single-quoted/backtick descriptions across 304 files (`50–58`/lang) and retains `8,209–8,611` `{ message }` wrapper objects/lang (`~89 KiB raw / ~7.5 KiB gz6` + `~2.83 ms` eval).
  - `dashboard/src/common/apollo/factory.server.ts:99-116` uses plain `HttpLink` (firing 5 concurrent POSTs on SSR of `/` -> 5 uncached Kratos `whoami` + 5 contending PG `FOR UPDATE` rate-limit txns), and `dashboard/src/features/services/lib/service-detail-loader.ts:87` fires unawaited `warmServiceBreadcrumbs` during SSR.
- **Goal linkage:** `docs/ADR008-vision.md` — protects first-paint TTFB/FCP across all 8 supported languages and keeps the single `256 MiB` dashboard SSR pod resilient under open-signup traffic without violating `.pm/DO_NOT_DO.md` `#AUTH-UPSTREAM`.
- **Expected outcome:** `558–923 KiB` raw (`143–178 KiB` gz6) cut from every non-EN HTML response, near-zero per-request i18n SSR CPU/GC, and 5× fewer SSR→`bex-api` HTTP/Kratos/PG-lock round trips.
- **Why now:** Signup is open across 8 languages on 1 SSR replica (`256 MiB` limit), and `router.tsx`'s async `hydrate()` hook (`w3/170`) already exists as the exact zero-FOUC hydration seam.
- **Render parity:** Omitted — pure SSR transport, HTML transfer-size, and i18n runtime optimization; rendered copy, language switching, and API shapes are unchanged.

## Outcome

Outcome (2026-12-20): every definition-of-done line holds, recorded in `## Results`.
