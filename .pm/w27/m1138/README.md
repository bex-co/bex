# w27 · m1138 — The dashboard's generated GraphQL code is built, not committed

**Worker:** worker27 **Goal:** `dashboard/src/graphql/` holds only tests in git. Every command and the image build generate the code from the backend's checked-in schema, so a schema change carries no generated diff and stale types cannot be committed. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Type check, tests, build and dev server generate the GraphQL code first | 45m | — |
| [t002](t002.md) | The dashboard image build can read the schema | 1h | t001 |
| [t003](t003.md) | Remove the generated files from git | 40m | t002 |
| [t004](t004.md) | Simplify | 20m | t003 |
| [t005](t005.md) | Test coverage | 30m | t004 |
| [t006](t006.md) | Closeout | 10m | t005 |

Total: **6 tasks, ~3h25m**.

## Definition of done

1. In a fresh clone, `yarn install && yarn lint && yarn test && yarn build` passes in `dashboard/` with no extra step.
2. The dashboard image builds without the generated files, locally and in the `deploy` workflow, and production serves it.
3. Deleting a field in use from `schema.graphql` makes `yarn typecheck` fail.
4. `git ls-files dashboard/src/graphql` lists only tests.

## Source + Goal linkage

- **Source:** `/pm-brainstorm biggest opportunities for simplification` (2026-12-24), item 2.
- **Evidence:** `definitions.ts` (332 commits) and `schema-types.ts` (309) were the two most-changed code files in the repository in the 60 days before, about half of those changes within two hours of the previous one. No gate compares the committed files with a fresh run: `codegen.test.ts` generates again but does not compare, and the ship gate checks `mobile/` only.
- **Goal linkage:** parallel workers ship to `main` all day ([ADR008](../../../docs/ADR008-vision.md)), and these files are where their dashboard work meets most often.
- **Expected outcome:** adding a backend field or a dashboard query touches only what a person wrote.
- **Why now:** 400 commits touched this directory in 60 days, and each one was a chance of a conflict or of stale types.
- **The proposal's recommendation, not a user decision:** a named build context for the schema (t002). It is an implementation choice with no user-facing effect.
- **Render parity omitted:** no REST, GraphQL, MCP or page behavior changes.
