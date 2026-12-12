# w4 · m992 — A rollback or a specific-commit deploy turns Auto-Deploy off when it is requested, even while it waits, and the service header says why, as Render's does

**Worker:** worker4 **Goal:** a dashboard rollback, a dashboard specific-commit deploy and a hook call with `ref` turn auto-deploy off the moment they are accepted, including when they wait behind a deploy in flight, so no push can supersede them; and every tab of the service shows Render's "Auto-Deploy has been disabled" banner with its reason **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A waiting rollback or pinned deploy turns auto-deploy off when it is recorded | 1h | — |
| [t002](t002.md) | GraphQL `Service.autoDeployDisabledReason` | 1h | t001 |
| [t003](t003.md) | The service header shows Render's Auto-Deploy banner on every tab | 1h | t002 |
| [t004](t004.md) | Reconcile the Deploys page's own auto-deploy banner with Render's | 45m | t003 |
| [t005](t005.md) | Walk it on dev-4 | 30m | t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 15m | t007, t008 |

9 tasks, 335m (5h35m).

## Definition of done

- Under Wait, a dashboard rollback behind a deploy in flight reads `autoDeploy: false` immediately, a push in that window opens no deploy, and the rollback runs; the same holds for a specific-commit deploy and a hook `ref`.
- GraphQL `Service.autoDeployDisabledReason` reads `rollback` or `manual_deploy` while that switch-off stands and null otherwise.
- Every tab of the service shows Render's banner with the matching reason and the Auto-Deploy Settings button, in eight locales, and the Deploys page shows no second, different explanation.
- Every point above has a test.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4` 2026-12-10, item 2 (deploys and rollbacks, as Render's [deploys](https://render.com/docs/deploys), [rollbacks](https://render.com/docs/rollbacks) and [deploy-hooks](https://render.com/docs/deploy-hooks) pages, the pinned OpenAPI `lego/backend/internal/api/openapi/render-public-api-1.json` and Render's public dashboard bundle (entry `index-srwP8GAU.js`, chunks `index-C1TLYQNg.js`, `DeployDetailsHeader-DeGwstbD.js`, `CancelReasonText-DEKCFOK-.js`, `ExternalImageSHA-4QQEhsef.js`, fetched signed out 2026-12-10) show; three read-only research agents, each claim re-checked by hand at `origin/main` `6c5f840845` and every citation below re-checked at `ce86b8fc05` before filing; deduplicated with `scripts/pm-search.py`), filed by `/pm` to w4 on the user's request.
  - Render: "Triggering a rollback in the Render Dashboard automatically disables autodeploys … This safeguard prevents new changes from triggering a deploy that might reintroduce the undesired code change" ([rollbacks](https://render.com/docs/rollbacks)); the banner and its condition are quoted in t003.
  - bex: a rollback always waits behind a deploy in flight and turns auto-deploy off only when it opens, so a push in between supersedes it (t001 context). The pinned delay is `TestDeferredDeployHookRefTurnsAutoDeployOffWhenItOpens`.
  - Not duplicated: w4/m431 (done) made the immediate path one write; w4/652 and w4/661 (done) made rollbacks wait; w3-routine/m317 (done) put the reason on events; w3-routine/064 (done) added the generic Deploys banner, saying Render published no wording, which the bundle now shows; w10/m375 (blocked) is about public Git URLs.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first): Render guarantees that a rollback is not undone by the next push, and the ledger ([ADR018 § deploys](../../../docs/ADR018/deploys.md)) records the delayed switch-off without a sign-off.
- **Expected outcome:** A rollback made during an incident sticks even when a deploy was in flight, and the service says why auto-deploy is off on every tab, as Render's does.
- **Why now:** This is a correctness bug in the incident path: the rollback a user makes to stop a bad deploy can be silently replaced by the next push. The banner reuses the reason the events already record.
- **Render parity task:** included, because this milestone changes GraphQL and dashboard behavior and the deploy semantics behind REST and MCP.
