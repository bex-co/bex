# w1 · m880 — Match Render's deploy trigger wording in the Events feed

**Worker:** worker1
**Goal:** Help service members recognize what started a build or deployment and who triggered it.
**Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [`t001`](done/t001.md) | Verify the trigger data and record changed settings — **DONE** | 1h | — |
| [`t002`](done/t002.md) | Render the localized trigger sentences in Events — **DONE** | 1h | `t001` |
| [`t003`](done/t003.md) | Render parity — **DONE** | 35m | `t001`, `t002` |
| [`t004`](done/t004.md) | Simplify — **DONE** | 20m | `t003` |
| [`t005`](done/t005.md) | Test coverage — **DONE** | 35m | `t003` |
| [`t006`](done/t006.md) | Closeout — **DONE** | 15m | `t004`, `t005` |

## Definition of done

Service Events displays the reference deploy and build trigger sentences. A viewer sees the localized equivalent of “you” for their own event, a named actor where known, and a sentence without attribution where no actor is known. The first deploy has its own title, web rollback names the target, and a cleared build cache appears alongside any trigger. Tests verify the incoming facts and all eight languages. The held Events loading frame and the ready frame are walked at 1440 and 390 px.

## Source + Goal linkage

- **Source.** [w1/280](../280.md), found by [w1/260](../260.md) in Render’s public dashboard fragment and promoted by `/loopx w1` on 2026-12-09.
- **Goal linkage.** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) for hosting Events. The closing check covers the GraphQL operation and the dashboard, and verifies the public event contract in REST and MCP.
- **Expected outcome.** Members can tell whether a rollout came from a manual deploy, a setting, the environment, an automatic build or commit, a hook, an API client, or a rollback.
- **Why now.** w1/260 delivered API client attribution. The remaining sentences require event facts beyond those currently selected by the dashboard, including the property that triggered a settings rollout.
