# w39 · m5 — The English catalog leaves the client entry chunk

**Worker:** worker39 **Goal:** non-English users stop downloading English, and the entry chunk moves well clear of its CI limit. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | English becomes its own preloaded chunk, loaded before hydration — **DONE** | 75m | — |
| [t002](done/t002.md) | No runtime import of English remains, and a missing catalog never shows raw keys — **DONE** | 50m | t001 |
| [t003](done/t003.md) | Tests load English through the shared setup — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | CI limits drop to the new sizes, and English growth stays visible — **DONE** | 30m | t002 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 25m | t001, t002, t003, t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

## Definition of done

- The entry is at most 375 KiB gzip-6.
- A non-English page never requests the English catalog; an English page preloads it exactly once.
- Neither logs a hydration error, and a blocked English chunk never shows raw keys.
- English time to hydrate on a throttled connection is no worse than before, with the numbers recorded. If it is worse and cannot be fixed, do not ship the change; record why and close the item.
- `cd dashboard && yarn lint && yarn test && yarn build && yarn test:built-server` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality fix and performance improvement for dashboard` (2026-12-22, item 5), filed by `/pmx them all to w39`. An adversarial verifier re-checked it at `origin/main` `12ae5d8f19` (2026-12-22) and reshaped it; the probe results below are theirs unless a line says inferred.
- **Goal linkage:** `docs/ADR008-vision.md`: a fast first load in every supported language.
- **Expected outcome:** About 138 KiB gzip less on a non-English first load (16% of the 877 KiB measured on `/auth/error`), and the entry about 138 KiB lighter.
- **Why now:** The entry grew from 489.9 to 498.4 KiB in the two days after w36/m1147, against a 510 KiB limit that fails the image build. The share of non-English users is unknown.
- **Render parity:** Omitted: bundling only, with no REST, GraphQL, MCP or visible UI change.

## Results (2026-12-22)

- **Sizes**, gzip-6 as `check-built-server.mjs` measures them, on builds of `46795144bf` without and with the change:

  | KiB | before | after | CI limit |
  | --- | --- | --- | --- |
  | entry chunk | 500.2 | 361.5 | 375 (was 510) |
  | entry and its static imports | 692.2 | 553.5 | 570 (was 700) |
  | the same plus the English catalog | 692.2 | 691.7 | 700 (new) |
  | the same plus the Chinese catalog | 837.1 | 698.3 | none |

- **Time to hydrate** `/auth/error`, headless Chrome with an empty cache against the built server, gzip-6, before and after loads alternating (median):

  | connection | page | loads each | before | after |
  | --- | --- | --- | --- | --- |
  | 10 Mbps, 40 ms | English | 16 | 971 ms | 926 ms |
  | 1.6 Mbps, 150 ms | English | 7 | 4,341 ms | 4,312 ms |
  | 1.6 Mbps, 150 ms | Chinese | 4 | 5,285 ms | 4,473 ms |

  Other work was running on the machine, so read the English rows as no worse, not as faster.

- **What changed.** Catalog chunks import nothing: the build drops the `extractMessages` calls that tied each one to the entry. The server's instances moved to `i18n/server-instances.ts`, the only module that imports English as a value; `import type { en }` still works everywhere.
- **Blocked chunks**, seen in the same browser: English blocked reloads once, then the server's page stays on screen, not interactive, with links that still work. Chinese blocked reloads once, then reads in English with the same React #418 as before. Both blocked leaves the Chinese page static; before, English was always there to fall back to. Unblocked pages log no error in either language.
- **Definition of done, by check**, each failing with its fix reverted on the old build, or with the built preload map edited:
  - sizes, catalogs that import nothing, no English in the entry, and each of the eight documents preloading its own catalog once and no other: `scripts/check-built-server.mjs`;
  - which catalogs load before hydration, blocked catalogs, and switching to English from every other language: `src/i18n/__tests__/client-catalogs.test.ts`;
  - a deploy reason worded in Chinese without English: `features/deploys/lib/__tests__/deploy-reason.test.ts`.
