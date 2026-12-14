# w37 · m1119 — Default `dashboard/codegen.ts` to checked-in `schema.graphql` and restore full `schema-types.ts` generation

**Worker:** worker37 **Goal:** make `yarn codegen` in `dashboard/` work out of the box offline against the backend-pinned `lego/backend/internal/api/testdata/schema.graphql` and regenerate `dashboard/src/graphql/schema-types.ts` cleanly without `allowPartialOutputs: true` or manual edits. **Status:** todo

## Tasks (in order)

| id   | title                                                                                                                                      | est | depends_on                     |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------ | --- | ------------------------------ |
| t001 | [Default `dashboard/codegen.ts` to `../lego/backend/internal/api/testdata/schema.graphql` when `SCHEMA_JSON` and `CODEGEN_SESSION_TOKEN` are unset](t001.md) | 30m | —                              |
| t002 | [Diagnose and repair `@graphql-codegen/typescript` so `schema-types.ts` regenerates cleanly and drop `allowPartialOutputs: true`](t002.md) | 45m | w37/m1119/t001                 |
| t003 | [Simplify](t003.md)                                                                                                                        | 15m | w37/m1119/t002                 |
| t004 | [Test coverage](t004.md)                                                                                                                   | 25m | w37/m1119/t002                 |
| t005 | [Closeout](t005.md)                                                                                                                        | 10m | w37/m1119/t003, w37/m1119/t004 |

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
