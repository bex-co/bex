# w33 · m1144 — Ask for manual secrets only when creating a Blueprint

**Worker:** worker33 **Goal:** A later sync can add or recreate a service without asking for or writing its `sync: false` variables. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Distinguish first approval from later resource creation | 35m | — |
| [t002](t002.md) | Skip manual entries when planning and applying updates | 50m | t001 |
| [t003](t003.md) | Check initial setup and later approval on the dashboard and auto-sync | 40m | t002 |
| [t004](t004.md) | Render parity | 25m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

7 tasks, 3h 25m including verification and closeout.

## Definition of done

- Create a Blueprint with a manual key, re-plan before approval and supply the value once. Initial approval, a new `create_new` copy and the dashboard’s new-Blueprint form keep their current treatment of per-resource answers, explicit empty strings and untouched inputs.
- After the first approval, add a service with a `sync: false` entry. Preview and plan ask for zero new values. The sync page shows no secret field and approval succeeds without an answer. Recreating a deleted service follows the same rule. Exercise the shared build source path too.
- On an existing Blueprint, adding only a manual key, even with a literal, yields no write action. Manual and automatic syncs leave absent keys unset and preserve out-of-file edits. With another real change in the file, only that change applies. New `generateValue` keys still work.
- REST, GraphQL, MCP and the dashboard agree for every workspace. Regression tests cover both the first and subsequent syncs.

## Source + Goal linkage

- **Source:** The 2026-12-14 w33 Blueprint environment brainstorm, item 1. [Render’s prompt rules](https://render.com/docs/blueprint-spec#prompting-for-secret-values) limit prompts to initial creation and ignore these entries on updates. The [dashboard capture](../../../docs/render-artifacts/blueprint-pages.md) shows subsequent approval sending no values.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and [Blueprint IaC](../../../docs/ADR018/deployment-sources-iac.md). The Render parity task covers user-visible planning, deployment and dashboard behavior.
- **Expected outcome:** Adding a service to a running stack no longer blocks approval on a secret Render would skip. A sync cannot restore a deliberately absent manual value.
- **Why now:** Local Go probes at `583184d0c5` first approved a Blueprint, then added a service. The plan demanded one manual key and approval failed without it. Adding only a `sync: false` literal to the original service produced a plan and one call to the seeder. Narrow the seed planning shipped in w36/m952 to match the Blueprint lifecycle.
- **Scope:** Preserve w33/m901’s copy prompts and w22/071’s empty-value semantics. w33/m804 covers how copies reach the first pod and w33/m960 covers releasing ownership. Neither covers whether an update may ask for or seed a manual value. Build sources share the bex code path. Render’s public guide describes services.
