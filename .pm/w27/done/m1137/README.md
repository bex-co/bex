# w27 · m1137 — Translations hold only the translated text, and the note for translators is written once

**Worker:** worker27 **Goal:** a string's `description` lives in `en.ts` alone, so the seven translated catalogs are `key: "message"` and adding a string no longer copies one English note eight times. **Status:** done (2026-12-24)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A translated catalog may hold plain strings, and every reader takes both shapes — **DONE** | 45m | — |
| [t002](done/t002.md) | Convert the 266 translated catalogs in one push — **DONE** | 45m | t001 |
| [t003](done/t003.md) | A translated catalog with a description fails a check, and the build step shrinks — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

Total: **6 tasks, ~3h**.

## Definition of done

1. Every language's `key → message` map is the same before and after the conversion (compared entry by entry, plural keys included).
2. Putting a `description` back in a translated catalog fails `yarn lint` or `yarn test`.
3. The translated catalogs total fewer than 85,000 lines (278,718 on 2026-12-24).
4. The dashboard's build, its built-server check and the mobile app's tests pass, and a page in each of two non-English languages reads as before in a browser.

## Outcome (2026-12-24)

All three code tasks landed in one push, so a mixed state never reached `main`. It was still tested for t001: with `auth/locales/zh.ts` and `services/locales/de.ts` converted and the other 264 files as they were, `yarn lint`, the full `yarn test` (19,398 tests), `yarn build`, `yarn test:built-server` and the mobile app's `yarn test:unit` passed, and a key deleted from the converted file failed the parity test.

1. The `key → message` map of all 304 catalogs (68,373 entries, plural keys and key order included) is identical before and after. The eight built catalog chunks are byte-identical too. A few other chunks differ in how they import React, as they do between two builds of the same source.
2. A `{ message, description }` entry fails the type check with the file and line (`src/features/auth/locales/de.ts(2,3): error TS2322`), and the parity test with `deploys/ru: holds text alone, since a description belongs in en.ts`.
3. The translated catalogs are 79,862 lines.
4. The build, the 18 built-server checks and the mobile unit tests pass. Old and new builds served side by side render the same text on the sign-in and sign-in-error pages in all seven languages. In a browser, against `scripts/local-bex.mjs`, a static site's Settings page in German and in Japanese shows the old catalogs' text and no raw key.

- **Descriptions:** none moved to `en.ts`. Of the 59,844 translated entries on the day, 59,056 repeated `en.ts`'s note, 564 were plural forms `en.ts` has no key for, and 224 differed: a note in Chinese saying the same, "(plural)" left out, a shorter wording, or an older one that `en.ts` had since corrected.
- **Mistakes that fail a test:** a missing key, an extra key, a missing plural form and a changed placeholder were each made in `deploys/locales/ru.ts`, and each failed the parity test by name. A new feature directory with a key missing in German and no Russian file failed it with no test edited.
- **What still takes both shapes:** the mobile app's test, since it reads `en.ts` as well as the other seven. The build step (`flattenEnglishCatalog`) and `extractMessages` handle English only.

## Source + Goal linkage

- **Source:** `/pm-brainstorm biggest opportunities for simplification` (2026-12-24), item 1.
- **Evidence:** 58,639 of 58,909 translated entries repeat `en.ts`'s English `description` word for word, and the production build already drops all of them (`dashboard/server/locale-catalogs.ts`). In the 60 days before, translation files were 33% of the lines changed in `dashboard/src`, and 528 commits touched all 8 languages.
- **Goal linkage:** the dashboard matches Render's copy in every language ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first), [ADR018](../../../../docs/ADR018-render-parity.md)), and every such change edits these files.
- **Expected outcome:** about 197,000 fewer lines, and a new string needs its note once.
- **Why now:** the copy changes many times a day, so the conversion only gets larger and conflicts with more work the longer it waits.
- **Risk:** a branch that edits a catalog conflicts with the conversion. Its owner takes `main`'s file and applies only their own messages again.
- **Render parity omitted:** no text, field or page a user sees changes.
