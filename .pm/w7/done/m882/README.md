# w7 · m882 — Manage personal API keys across workspaces

**Worker:** worker7 **Goal:** Account Settings lets a user create a key for a selected workspace and manage their own keys across their workspaces. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Read caller-owned key metadata across workspaces — **DONE** | 75m | — |
| [t002](done/t002.md) | Select the workspace and its grantable permissions before minting — **DONE** | 90m | — |
| [t003](done/t003.md) | Show the account inventory and act in each key’s workspace — **DONE** | 75m | t001, t002 |
| [t004](done/t004.md) | Open the create flow from the API keys deep link — **DONE** | 30m | t002 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

## Definition of done

- A member of two workspaces can select either one in Create API key. The permission choices and resulting key match that workspace, and the key authorizes resources only in that workspace.
- Account Settings shows the caller’s personal keys with their workspaces. Permission edits and revocation address the key’s own workspace. List results contain no plaintext key material and no other user’s key.
- Both documented and canonical settings URLs with `?add-api-key` open the dialog at the API Keys card.

## Source + Goal linkage

- **Source:** Promoted [w6/247](../../../w6/done/247.md) and absorbed [w6/248](../../../w6/done/248.md). [Render’s API key docs](https://render.com/docs/api-keys#1-create-an-api-key) describe the workspace step, and its current [Account Settings bundle](https://dashboard.render.com/assets/UserSettings-B-ENo-Dq.js) reads the user’s keys with the workspace column and supports the create deep link. At `origin/main` `125203db93`, bex’s personal key query, permission catalog and create action still follow the workspace switcher.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR018 API-key management](../../../../docs/ADR018/identity-workspaces-account.md).
- **Expected outcome:** A user can create a key for a workspace without switching their dashboard, see their personal keys together, and edit or revoke each through its owning workspace.
- **Why now:** Workspace-scoped keys and their permission catalogs already ship. The account workflow currently hides keys in other workspaces and ties creation to the switcher.
- **Render parity:** Included for the customer-facing behavior and its supported surfaces.


## Verification (2026-12-09)

- With real dev-7 authorization, a disposable member had Admin access in the dashboard’s current workspace and Viewer access in a second workspace. The wizard loaded each workspace’s permission catalog, cleared the selection after switching, and minted a Read only key for the Viewer workspace.
- The key could list services in its owning workspace through REST, GraphQL and MCP. Each refused requests targeting the other workspace.
- After a reload, Account Settings showed both personal keys and their workspaces. It excluded the second member’s key. The account GraphQL type rejects selections of both credential fields. The existing workspace-scoped admin controls remain scoped to the workspace selected in the dashboard.
- `/settings?add-api-key` and `/u/{id}/settings?add-api-key` both opened the wizard and scrolled to the API Keys card. Dismissing removed the parameter. The dialog regression also verified that clearing the link through navigation discards the one-time display.
- The permission edit reached the owning workspace, updated the displayed grant, and changed the next bearer request. Revocation reached the same workspace and the next bearer request returned 401. The second member’s key remained in their inventory.
- The review reused the batch workspace binding lookup and the existing grant fallback. The dashboard uses the returned grant to refresh the cached personal row and loads the roster only for the admin view. Focused backend/API tests and 557 dashboard tests passed.
- Pre-push verification passed the full real-dependency backend suite, CLI checks, dashboard lint and all 16,099 dashboard tests. The authorization audit checks cover the named account inventory action, and the settings validator covers the bare create-link flag.
