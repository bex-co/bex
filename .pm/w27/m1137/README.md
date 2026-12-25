# w27 · m1137 — Translations hold only the translated text, and the note for translators is written once

**Worker:** worker27 **Goal:** a string's `description` lives in `en.ts` alone, so the seven translated catalogs are `key: "message"` and adding a string no longer copies one English note eight times. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A translated catalog may hold plain strings, and every reader takes both shapes | 45m | — |
| [t002](t002.md) | Convert the 266 translated catalogs in one push | 45m | t001 |
| [t003](t003.md) | A translated catalog with a description fails a check, and the build step shrinks | 30m | t002 |
| [t004](t004.md) | Simplify | 20m | t003 |
| [t005](t005.md) | Test coverage | 30m | t004 |
| [t006](t006.md) | Closeout | 10m | t005 |

Total: **6 tasks, ~3h**.

## Definition of done

1. Every language's `key → message` map is the same before and after the conversion (compared entry by entry, plural keys included).
2. Putting a `description` back in a translated catalog fails `yarn lint` or `yarn test`.
3. The translated catalogs total fewer than 85,000 lines (278,718 on 2026-12-24).
4. The dashboard's build, its built-server check and the mobile app's tests pass, and a page in each of two non-English languages reads as before in a browser.

## Source + Goal linkage

- **Source:** `/pm-brainstorm biggest opportunities for simplification` (2026-12-24), item 1.
- **Evidence:** 58,639 of 58,909 translated entries repeat `en.ts`'s English `description` word for word, and the production build already drops all of them (`dashboard/server/locale-catalogs.ts`). In the 60 days before, translation files were 33% of the lines changed in `dashboard/src`, and 528 commits touched all 8 languages.
- **Goal linkage:** the dashboard matches Render's copy in every language ([ADR008](../../../docs/ADR008-vision.md#render-parity-first), [ADR018](../../../docs/ADR018-render-parity.md)), and every such change edits these files.
- **Expected outcome:** about 197,000 fewer lines, and a new string needs its note once.
- **Why now:** the copy changes many times a day, so the conversion only gets larger and conflicts with more work the longer it waits.
- **Risk:** a branch that edits a catalog conflicts with the conversion. Its owner takes `main`'s file and applies only their own messages again.
- **Render parity omitted:** no text, field or page a user sees changes.
