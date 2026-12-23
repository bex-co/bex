# w39 · m4 — Unsaved work survives a hovered link after a deploy, and the rows Render guards warn before leaving

**Worker:** worker39 **Goal:** hovering a link never reloads the page, and leaving an edited field asks first wherever Render asks. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record which forms Render guards — **DONE** | 15m | — |
| [t002](done/t002.md) | A failed hover preload never reloads the page — **DONE** | 40m | — |
| [t003](done/t003.md) | Webhook and build source settings register the fields Render guards — **DONE** | 35m | t001 |
| [t004](done/t004.md) | The other settings rows Render guards register too — **DONE** | 35m | t001 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 25m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

## Definition of done

- With a failing chunk, hover, focus and touch cause no reload and typed text stays; a click reloads once at the destination.
- An initial-load failure still reloads once per build.
- Every field Render guards, in the recorded table, opens "Discard unsaved changes?" by name, and saving or reverting clears it.
- Tests show the forms Render leaves unguarded do not prompt.
- `cd dashboard && yarn lint && yarn test` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality fix and performance improvement for dashboard` (2026-12-22, item 4), filed by `/pmx them all to w39`. An adversarial verifier re-checked it at `origin/main` `12ae5d8f19` (2026-12-22) and reshaped it; the probe results below are theirs unless a line says inferred.
- **Goal linkage:** ADR008 Render parity first: the guard matches Render's own, field by field.
- **Expected outcome:** A tab left open across a deploy keeps what was typed, and leaving an edited settings field asks first.
- **Why now:** Every new dashboard build re-arms the reload, and 12 production pins landed between 2026-12-15 and 2026-12-22. It needs an old tab, unsaved input and a link whose chunk changed.
- **Render parity:** Included. The proposal guards only what Render guards, under ADR008; a wider guard would be a divergence and is not signed off. **Main risk:** too broad a filter brings back w4/651's error page during a rollout.

## Results (2026-12-22)

- **Reload.** `preload-error-reload.ts` reloads for a failed chunk while the first page loads, while nobody has touched the page, or while a navigation to another path is pending. Any other failure leaves the page and the build's one reload alone. `ErrorPage` now takes that reload itself for a missing chunk, because a lazy panel of a page just opened fails after the navigation has ended.
- **What fails on the page in use** (t002, step 3) says "Something went wrong while loading. Refresh the page to try again." instead of reloading: Search and the language menu as a toast, a Postgres panel loaded on scroll in its own place, a terminal in its box. A command's highlighting falls back to plain text. A terminal used to say "Connecting…" for good.
- **Discard** no longer brings up the browser's own prompt when the destination then has to load as a new document. The built dashboard showed two of them.
- **Fields.** The table is [Which fields ask before they are left](../../../../docs/render-artifacts/account-appearance.md#which-fields-ask-before-they-are-left). Deleting the webhook, build source, service or workspace an edited field belongs to does not ask.
- **Render parity.** No REST, GraphQL or MCP contract changed. Differences found: Render says Endpoint URL where bex says Destination URL, and bex has no workspace email (w39/002). Render was read from its public bundle, not seen live. How Render handles a chunk that will not load was not read.
- **In headless Chrome, on the production build** with a local stand-in for bex-api and every chunk answering 404: hover, focus and touch caused no reload and kept "half-typed"; the click loaded one new document, at the destination. (The browser starts two requests, ours and TanStack's, and drops the first, as before.) On a first load with one chunk missing once, the page reloaded once and drew; with it missing for good, it reloaded once and showed the error page. w4/651's two builds behind a proxy were not run again; these two loads stand in for them.
- **Definition of done, by test**, each failing with its fix reverted:
  - hover, focus, touch, click, and the first load: `common/lib/__tests__/preload-error-reload.test.tsx`; the error page's one reload: `common/root-route/__tests__/error-page.test.tsx`;
  - every guarded field by name, while saving, saved and reverted, and the forms that do not ask: `common/providers/__tests__/unsaved-fields.test.tsx` (new service, new Blueprint, automations, autoscaling and the environment's networking card by their source only);
  - Discard: `common/providers/__tests__/unsaved-changes-provider.test.tsx`.
