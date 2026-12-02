# w4 · m739 — The Environment editor reads, writes and checks a `.env` as Render's does, and Export offers Create environment group

**Worker:** worker4 **Goal:** a `.env` imported into the dashboard keeps every value byte for byte as Render's editor would read it, a downloaded `.env` is written in Render's format, keys and values are checked with Render's rules, and the Export menu offers Render's three items. **Status:** done (2026-12-01: every task done; the definition of done holds in code and tests)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's editor parser, formatter, paste handler, rules and Export menu — **DONE** | 30m | — |
| [t002](done/t002.md) | Import from .env parses as Render's parser does — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Download .env and Copy env vars write Render's format — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Pasting a `.env` into a Key field adds one row per variable — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Keys, file names and values are checked with Render's rules — **DONE** | 45m | t001 |
| [t006](done/t006.md) | Export → Create environment group — **DONE** | 1h | t001 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t003, t004, t005, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007, t008 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t009 |

Total: **10 tasks, about 6h**.

## Definition of done

In the service editor, the create wizard and the environment group editor: importing `KEY="C:\Users\me"` stores exactly `C:\Users\me`; `export A=1`, `set B=2`, `C: 3` and `D=x#y` import as `A=1`, `B=2`, `C=3`, `D=x`; a file with one unparseable line imports the rest, and "Invalid .env file" appears only when no line parses. Download .env then Import gives back the same values (property test on the new parser and formatter). Pasting a `.env` into a Key field adds one row per variable. `1FOO`, `_`, `.`, a value of only spaces and a file named `1.txt` show Render's messages. Export → Create environment group opens New Environment Group filled with the service's variables and no files.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-12-01 (the aspect: environment variables, secret files and environment groups, as Render's docs and its dashboard bundle `index-cUtRrPdm.js` read on 2026-12-01 describe). Three parallel research agents compared each claim with the code; every quote, bundle snippet and `file:line` below was re-checked by hand at `origin/main` `79274c81dc` before filing, and the board (with `done/` and `blocked/`) was searched for an owner. Filed by `/pm` on the user's request.
- **Evidence (re-checked 2026-12-01):** Render's editor chunk `evcommon-BwBiWP9Y.js`: the parser `O` uses the line regex `T` (an optional `export` or `set` prefix, `KEY=value` or `KEY: value`, an unquoted value ends at `#` with no space needed), decodes only `\n`, `\r`, `\"` and `\\` inside double quotes and keeps every other backslash, skips lines it cannot parse, and the import reports "Invalid .env file" only when nothing parses; `k` writes `KEY=value` and quotes only when needed. `VariablesActionButtons-YFeL-feZ.js`: keys must match `/^[-._a-zA-Z][-._a-zA-Z0-9]*$/` ("must not start with a digit") and not be a single `_` or `.`; file names `/^[.a-zA-Z][-._a-zA-Z0-9]*$/`; "Value cannot be only whitespace", "Value cannot contain null bytes"; the Export menu is Copy env vars, Download .env and, for a service, Create environment group. bex: `dashboard/src/features/services/lib/dotenv-import.ts:185` drops the backslash of any other escape (`"C:\Users\me"` becomes `C:Usersme`), `:188` needs whitespace before `#`, and a `set ` or `KEY:` line rejects the whole file; `env-export.ts:26` always writes `JSON.stringify`; `environment-draft.ts:7,9` accepts `1FOO`, `_`, `1.txt` and whitespace-only values; `service-environment-editor.tsx:924-937` offers only Copy and Download. ADR018's env-vars row ("Values mean what the user typed", w2/m95) says Render specifies no escape set; its bundle does.
- **Goal linkage:** ADR008 Render parity first; a user moving from Render pastes their `.env` and gets the same values.
- **Expected outcome:** imports stop altering values silently, and the editor accepts and refuses what Render's does.
- **Why now:** the import changes values with no error (Windows paths, regular expressions, any value with a backslash), and the round-trip property test pins bex's own pair rather than Render's.
- **Render parity:** included (dashboard UI; the parity task also confirms REST, GraphQL and MCP accept what the new parser produces). The backend's key rule (Kubernetes `IsConfigMapKey`, w5/m118) stays: whether Render's API enforces its dashboard's key rule is unverified, and t001 files it if it does.
