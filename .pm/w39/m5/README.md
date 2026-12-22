# w39 · m5 — The English catalog leaves the client entry chunk

**Worker:** worker39 **Goal:** non-English users stop downloading English, and the entry chunk moves well clear of its CI limit. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | English becomes its own preloaded chunk, loaded before hydration | 75m | — |
| [t002](t002.md) | No runtime import of English remains, and a missing catalog never shows raw keys | 50m | t001 |
| [t003](t003.md) | Tests load English through the shared setup | 45m | t001, t002 |
| [t004](t004.md) | CI limits drop to the new sizes, and English growth stays visible | 30m | t002 |
| [t005](t005.md) | Simplify | 15m | t001, t002, t003, t004 |
| [t006](t006.md) | Test coverage | 25m | t001, t002, t003, t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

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
