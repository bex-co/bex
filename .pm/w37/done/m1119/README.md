# w37 · m1119 — Default `dashboard/codegen.ts` to checked-in `schema.graphql` and restore full `schema-types.ts` generation

**Worker:** worker37 **Goal:** make `yarn codegen` in `dashboard/` work out of the box offline against the backend-pinned `lego/backend/internal/api/testdata/schema.graphql` and regenerate `dashboard/src/graphql/schema-types.ts` cleanly without `allowPartialOutputs: true` or manual edits. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                      | est | depends_on                     |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------ | --- | ------------------------------ |
| t001 | [Default `dashboard/codegen.ts` to `../lego/backend/internal/api/testdata/schema.graphql` when `SCHEMA_JSON` and `CODEGEN_SESSION_TOKEN` are unset](done/t001.md) — **DONE** | 30m | —                              |
| t002 | [Diagnose and repair `@graphql-codegen/typescript` so `schema-types.ts` regenerates cleanly and drop `allowPartialOutputs: true`](done/t002.md) — **DONE**                 | 45m | w37/m1119/t001                 |
| t003 | [Simplify](done/t003.md) — **DONE**                                                                                                                                         | 15m | w37/m1119/t002                 |
| t004 | [Test coverage](done/t004.md) — **DONE**                                                                                                                                    | 25m | w37/m1119/t002                 |
| t005 | [Closeout](done/t005.md) — **DONE**                                                                                                                                         | 10m | w37/m1119/t003, w37/m1119/t004 |

## Definition of done

- Running `cd dashboard && yarn codegen` with no environment variables succeeds offline using `../lego/backend/internal/api/testdata/schema.graphql` (while preserving `SCHEMA_JSON` and `CODEGEN_SESSION_TOKEN` overrides when explicitly supplied).
- `dashboard/codegen.ts` no longer sets `allowPartialOutputs: true` (or, if an upstream codegen plugin bug genuinely blocks removal even after checking versions/config, the exact root cause is resolved cleanly rather than silently skipped), and running `yarn codegen` regenerates both `dashboard/src/graphql/schema-types.ts` and all `definitions*.ts` files with exit 0 and zero TypeScript/lint/test regressions.
- `dashboard/yarn lint`, `dashboard/yarn test`, and `bash scripts/ship-gates.sh origin/main` pass cleanly (including checking that no generated file exceeds `repo-artifact-guard.sh`'s 1 MiB blob cap).

## Source + Goal linkage

- **Source:** `/recap-fix-by-the-way` of `/loopx w37` (2026-12-14, item 7), verified at `c45aa1ddc1c6`: `dashboard/codegen.ts:10-22,57-71`, `dashboard/package.json:20,103-106`, `lego/backend/internal/api/schema_golden_test.go:38-54`.
- **Goal linkage:** Keep dashboard GraphQL types mechanically synchronized with the backend schema (`AGENTS.md`: conventions are carried by checks and generators, not manual edits).
- **Expected outcome:** Every future GraphQL feature worker runs `yarn codegen` directly without booting `bex-api`, dumping introspection JSON manually, or hand-editing `schema-types.ts`.
- **Why now:** Three consecutive GraphQL workers in `w37` (`m1064`, `m1114`, `034`) hit `Failed to load schema from http://localhost:8090/graphql` or had to hand-edit `schema-types.ts` because of the stale `5933911493` workaround.
- **Render parity:** Omitted — changes only dashboard build-time GraphQL codegen tooling (`dashboard/codegen.ts`, `dashboard/package.json`, generated TypeScript definitions), with no customer-facing runtime or UI behavior change.

## Closeout

Closed 2026-12-14. Every item in the definition of done holds on the shipped tree:

1. `dashboard/codegen.ts` exports `DEFAULT_SCHEMA_PATH` (`../lego/backend/internal/api/testdata/schema.graphql`) and `resolveCodegenSchema(env)`, resolving `SCHEMA_JSON` → live `CODEGEN_SESSION_TOKEN` (`VITE_API_URL` or `http://localhost:8090/graphql`) → `DEFAULT_SCHEMA_PATH` offline so `VITE_API_URL` in `.env` alone no longer triggers HTTP.
2. `@graphql-codegen/typescript` already succeeds cleanly against both the checked-in SDL and dumped introspection JSON on the current lockfile (`@graphql-codegen/cli` 7.4.6, `@graphql-codegen/visitor-plugin-common` 7.3.0, `@graphql-tools/utils` 12.1.0), requiring no `package.json`/`yarn.lock` change. Removed `allowPartialOutputs: true` and its obsolete `5933911493` comment from `dashboard/codegen.ts`, and verified `cd dashboard && yarn codegen` exits 0 with zero env vars, is bit-for-bit idempotent across repeated runs, and keeps every generated file under 1 MiB (`schema-types.ts` 264,407 bytes; `definitions.ts` 967,556 bytes).
3. Added `dashboard/src/graphql/__tests__/codegen.test.ts` pinning default offline SDL resolution, `SCHEMA_JSON` / `CODEGEN_SESSION_TOKEN` / `VITE_API_URL` override precedence, absence of `allowPartialOutputs`, `< 1 MiB` file sizes, and in-memory offline `@graphql-codegen/typescript` regeneration against `testdata/schema.graphql`.
4. `dashboard/yarn lint`, `dashboard/yarn test` (1,113 files / 17,644 tests), `python3 -B scripts/ci_test_inputs.py .github/workflows/dashboard-test.yml`, `python3 scripts/pm-board-validate.py`, and `bash scripts/docs-links-validate.sh` all pass cleanly.
