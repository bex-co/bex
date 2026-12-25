# w27 · m1138 — The dashboard's generated GraphQL code is built, not committed

**Worker:** worker27 **Goal:** `dashboard/src/graphql/` holds only tests in git. Every command and the image build generate the code from the backend's checked-in schema, so a schema change carries no generated diff and stale types cannot be committed. **Status:** done (2026-12-25)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Type check, tests, build and dev server generate the GraphQL code first — **DONE** | 45m | — |
| [t002](done/t002.md) | The dashboard image build can read the schema — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Remove the generated files from git — **DONE** | 40m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

Total: **6 tasks, ~3h25m**.

## Definition of done

1. In a fresh clone, `yarn install && yarn lint && yarn test && yarn build` passes in `dashboard/` with no extra step.
2. The dashboard image builds without the generated files, locally and in the `deploy` workflow, and production serves it.
3. Deleting a field in use from `schema.graphql` makes `yarn typecheck` fail.
4. `git ls-files dashboard/src/graphql` lists only tests.

## Source + Goal linkage

- **Source:** `/pm-brainstorm biggest opportunities for simplification` (2026-12-24), item 2.
- **Evidence:** `definitions.ts` (332 commits) and `schema-types.ts` (309) were the two most-changed code files in the repository in the 60 days before, about half of those changes within two hours of the previous one. No gate compares the committed files with a fresh run: `codegen.test.ts` generates again but does not compare, and the ship gate checks `mobile/` only.
- **Goal linkage:** parallel workers ship to `main` all day ([ADR008](../../../../docs/ADR008-vision.md)), and these files are where their dashboard work meets most often.
- **Expected outcome:** adding a backend field or a dashboard query touches only what a person wrote.
- **Why now:** 400 commits touched this directory in 60 days, and each one was a chance of a conflict or of stale types.
- **The proposal's recommendation, not a user decision:** a named build context for the schema (t002). It is an implementation choice with no user-facing effect.
- **Render parity omitted:** no REST, GraphQL, MCP or page behavior changes.

## What shipped (2026-12-24)

- **One script generates.** `yarn codegen` is `dashboard/scripts/generate-graphql.mjs`. `yarn typecheck` runs it, and the Vite plugin in `dashboard/server/graphql-codegen.ts` runs it for `vite dev`, `vite build` and every Vitest command, so `package.json`'s `dev`, `build` and `test` did not change. It replaces each file in one step, leaves an unchanged one alone and removes a deleted operation's module, which `prune-graphql-documents.mjs` did before. A running `yarn dev` or `yarn test:watch` generates again when a `.graphql` file changes.
- **It fails closed.** A missing schema, no documents, or an operation the schema refuses stops the command, and the last good files stay. Codegen's own check runs too late for the split preset, so a refused field used to end in `Cannot read properties of undefined`; `documentProblems` in `codegen.ts` now names the operation, the file and the line.
- **The image** takes the schema from the named build context `graphql-schema`. Without it, a stage of that name runs, says which flag to add, and fails.
- **The ship gate** (gate 3) also runs the dashboard's lint for a push that changes only the backend's schema, since such a push can now break the dashboard's types. `scripts/dashboard_test_selection.py` maps a changed `.graphql` file to the source files that name a document generated from it: the generated files used to be in the diff and stood in for them.

## Definition of done, checked

1. **Holds.** In a fresh clone with the change applied, each command starting with no generated files: `yarn install --immutable`, `yarn lint` (77 s), `yarn build`, `yarn test:built-server` and `yarn test` (1,212 files, 19,675 tests) exit 0, and `git status` is clean after each. `yarn dev` from the same state serves `/auth/login`.
2. **Holds, in production since 2026-12-25 (below).** Locally, `docker buildx build` with the context builds (its log: `codegen: 510 of 510 files in src/graphql written`), the image answers 200 on `/auth/login`, and it holds neither the schema nor a `@graphql-codegen` package. Without the context it fails with the message.
3. **Holds.** With `slug` deleted from `type Workspace`, `yarn typecheck` fails with `Workspaces: Cannot query field "slug" on type "Workspace"` and `workspaces.graphql:12:5`, one entry for each of the operations that select it.
4. **Holds.** `git ls-files dashboard/src/graphql` lists the three tests.

Four runs started together from an empty directory, read 390,000 times meanwhile, never showed a partial file, and the generated files are byte for byte the ones that were committed.

## Production check (t006, 2026-12-25)

**Unblocked by a verified finding, not a decision:** the gate asked for a production pin that carries `bf0961c7c3`. `5f3c450fdf` (07:51Z) pins `46118435a76a`, which does.

- **The `deploy` workflow builds the image.** In run [51746400841](https://github.com/bex-co/bex/actions/runs/51746400841) the `build_dashboard` step loaded the `graphql-schema` context (116 kB) and logged `codegen: 509 of 509 files in src/graphql written, 0 removed`. The count was 510 on 2026-12-24; `ApiKeys` is the one operation deleted since. `yarn test:built-server` then passed 19 of 19 inside the image build.
- **Production serves that image.** The build pushed digest `sha256:593a2d082b12…`. Both `dashboard` pods run it, ready with no restarts, and `https://dashboard.bex.co/auth/login` answers 200.
- **The generated code works there.** Signed in as the QA user, the Overview, Blueprints, Environment Groups and Workspace Settings pages rendered. Their 33 different GraphQL operations all answered 200 without an error, and no page threw one.
- **The other three lines still hold.** The same run's `yarn lint` and its four `yarn test` shards passed from a fresh checkout, each logging the same 509 files. With `slug` deleted from `type Workspace`, `yarn typecheck` exits 1 and names five operations, and `git ls-files dashboard/src/graphql` lists the three tests.
