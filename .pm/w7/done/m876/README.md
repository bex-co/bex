# w7 · m876 — Submit dashboard bulk moves as one operation

**Worker:** worker7 **Goal:** Moving a dashboard selection into an existing environment submits one batch and a validation refusal leaves the selection in place. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Add a GraphQL batch move backed by ChangeResources — **DONE** | 75m | — |
| [t002](done/t002.md) | Submit one result from the dashboard bulk move entry points — **DONE** | 60m | t001 |
| [t003](done/t003.md) | Verify placement and refusal from the dashboard — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 45m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

## Definition of done

- Both dashboard entry points send one GraphQL request for a multi-resource selection moving into an existing environment, and successful placement appears after a reload.
- A mixed selection with a protected-source validation refusal leaves all selected resources in their original environments and keeps the selection available in the dashboard.
- Placement retains the existing role, workspace, and environment-group checks. The dashboard can report a persistence failure using the actual placement and the existing failure contract.

## Source + Goal linkage

- **Source:** The [Render dashboard submit bundle](https://dashboard.render.com/assets/submit-CrHBU888.js) sends the full `resourceIDs` array and one `environmentID` in a single mutation and handles one result. [Render’s projects docs](https://render.com/docs/projects#add-services-to-an-environment) describe the bulk action and explain that protected-environment moves are Admin-only. The bundle establishes the request and result handling visible to the client. At `origin/main` `cf769bc946`, `useMoveServices` splits the selection by kind and source, while `ChangeResources` already preflights a mixed batch before any writes.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR018 Projects & environments](../../../../docs/ADR018/deployment-sources-iac.md) and [the dashboard capture](../../../../docs/render-artifacts/project-environments.md#what-bex-does-w1m764).
- **Expected outcome:** The bulk toolbar and Move Services dialog both show one outcome for the selected resources. A protected-source or other validation refusal leaves the whole selection in its original placement.
- **Why now:** The shared Move panel from [w2/m814](../../../w2/done/m814/README.md) and the mixed-resource placement preflight from [w2/m810](../../../w2/done/m810/README.md) are already available to join up.
- **Render parity:** Included for the customer-facing dashboard flow and the server behavior that supports it.

## Verification (2026-12-09)

- The disposable dev-7 browser runs captured one `MoveEnvironmentResources` mutation per attempt. An Admin moved a service and a Key Value from two source environments in Move Services. Both resources appeared in the destination after reloading. The bulk toolbar moved the same mixed selection and showed both in its destination after reloading.
- With real OpenFGA enforcement, a Developer’s mixed Move Services request hit a protected-source refusal and left both original placements and selections intact. The bulk toolbar did the same when an Admin protected its source after the move panel opened.
- The browser test injected the partial-write response after moving one resource against the real API. The dashboard showed the existing failure message and retained only the unmoved resource in the selection. The 78 focused dashboard tests also cover both controls, a lost response and a partial write. The real-dependency API and environment tests cover the existing rollback contract and mixed placement authorization.
