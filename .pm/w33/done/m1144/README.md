# w33 · m1144 — Ask for manual secrets only when creating a Blueprint

**Worker:** worker33 **Goal:** A later sync can add or recreate a service without asking for or writing its `sync: false` variables. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Distinguish first approval from later resource creation — **DONE** | 35m | — |
| [t002](done/t002.md) | Skip manual entries when planning and applying updates — **DONE** | 50m | t001 |
| [t003](done/t003.md) | Check initial setup and later approval on the dashboard and auto-sync — **DONE** | 40m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

7 tasks, 3h 25m including verification and closeout.

## Definition of done

- Create a Blueprint with a manual key, re-plan before approval and supply the value once. Initial approval, a new `create_new` copy and the dashboard’s new-Blueprint form keep their current treatment of per-resource answers, explicit empty strings and untouched inputs.
- After the first approval, add a service with a `sync: false` entry. Preview and plan ask for zero new values. The sync page shows no secret field and approval succeeds without an answer. Recreating a deleted service follows the same rule. Exercise the shared build source path too.
- On an existing Blueprint, adding only a manual key, even with a literal, yields no write action. Manual and automatic syncs leave absent keys unset and preserve out-of-file edits. With another real change in the file, only that change applies. New `generateValue` keys still work.
- REST, GraphQL, MCP and the dashboard agree for every workspace. Regression tests cover both the first and subsequent syncs.

## Source + Goal linkage

- **Source:** The 2026-12-14 w33 Blueprint environment brainstorm, item 1. [Render’s prompt rules](https://render.com/docs/blueprint-spec#prompting-for-secret-values) limit prompts to initial creation and ignore these entries on updates. The [dashboard capture](../../../../docs/render-artifacts/blueprint-pages.md) shows subsequent approval sending no values.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [Blueprint IaC](../../../../docs/ADR018/deployment-sources-iac.md). The Render parity task covers user-visible planning, deployment and dashboard behavior.
- **Expected outcome:** Adding a service to a running stack no longer blocks approval on a secret Render would skip. A sync cannot restore a deliberately absent manual value.
- **Why now:** Local Go probes at `583184d0c5` first approved a Blueprint, then added a service. The plan demanded one manual key and approval failed without it. Adding only a `sync: false` literal to the original service produced a plan and one call to the seeder. Narrow the seed planning shipped in w36/m952 to match the Blueprint lifecycle.
- **Scope:** Preserve w33/m901’s copy prompts and w22/071’s empty-value semantics. w33/m804 covers how copies reach the first pod and w33/m960 covers releasing ownership. Neither covers whether an update may ask for or seed a manual value. Build sources share the bex code path. Render’s public guide describes services.

## Verification on 2026-12-14

- The original backend asked for both a new service's and a build source's secrets after approval. A manual-only edit planned an update and passed a literal to the seeder. With the original Go files supplied by a test overlay, seven regression cases failed, including REST, GraphQL, MCP, automatic sync and a sibling copy.
- Setup follows the Blueprint's status. A pre-approval retry still lists the initial key. The first approval, a suffixed copy, a blank API answer and an untouched dashboard field retain their previous behavior. Updates skip manual entries before resolving service and build source values. A literal cannot satisfy a missing copy source, and a copy of a live value reflects the dashboard edit.
- A preview and the saved plan for a new service and build source list no prompts. Recreating a deleted service also asks for none. An older pending update no longer displays or accepts stale answers. Approval still checks the reviewed sync ID. A manual-only change plans no work, a generated key still seeds, and a repeat plan finds no changes.
- REST and MCP planned and approved the added worker with no answers. The GraphQL sync query reported an empty list. The dashboard page rendered no input and its hook submitted an empty list even with a stale field value. The automatic sync worker created the service without calling the seeder. These checks use local fixtures, including an in-memory Kubernetes client, a simulated Git fetcher and mocked dashboard requests.
- [Render documents the initial creation rule](https://render.com/docs/blueprint-spec#prompting-for-secret-values) for services. bex applies it to build sources as well. The API's initial per-resource answers and the dashboard's untouched input behavior are recorded in [ADR049](../../../../docs/ADR049-render-yaml-parity.md). No additional gap surfaced in this scope.
- Simplification reused the parsed validation plan, combined saved prompt decoding for approval and display, and removed a second scan of update prompts. Tests share the approved Blueprint fixture.
- The focused Go tests passed with the fix, as did `go test ./...` in `lego/backend`, `make lint` in `lego/operator`, and dashboard `yarn lint` and `yarn test` (17,684 tests). The 216 Blueprint feature tests and 57 new-Blueprint route tests also passed separately.
