# w7 · m882 — Manage personal API keys across workspaces

**Worker:** worker7 **Goal:** Account Settings lets a user create a key for a selected workspace and manage their own keys across their workspaces. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Read caller-owned key metadata across workspaces | 75m | — |
| [t002](t002.md) | Select the workspace and its grantable permissions before minting | 90m | — |
| [t003](t003.md) | Show the account inventory and act in each key’s workspace | 75m | t001, t002 |
| [t004](t004.md) | Open the create flow from the API keys deep link | 30m | t002 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

## Definition of done

- A member of two workspaces can select either one in Create API key. The permission choices and resulting key match that workspace, and the key authorizes resources only in that workspace.
- Account Settings shows the caller’s personal keys with their workspaces. Permission edits and revocation address the key’s own workspace. List results contain no plaintext key material and no other user’s key.
- Both documented and canonical settings URLs with `?add-api-key` open the dialog at the API Keys card.

## Source + Goal linkage

- **Source:** Promoted [w6/247](../../w6/done/247.md) and absorbed [w6/248](../../w6/done/248.md). [Render’s API key docs](https://render.com/docs/api-keys#1-create-an-api-key) describe the workspace step, and its current [Account Settings bundle](https://dashboard.render.com/assets/UserSettings-B-ENo-Dq.js) reads the user’s keys with the workspace column and supports the create deep link. At `origin/main` `125203db93`, bex’s personal key query, permission catalog and create action still follow the workspace switcher.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first), [ADR018 API-key management](../../../docs/ADR018/identity-workspaces-account.md).
- **Expected outcome:** A user can create a key for a workspace without switching their dashboard, see their personal keys together, and edit or revoke each through its owning workspace.
- **Why now:** Workspace-scoped keys and their permission catalogs already ship. The account workflow currently hides keys in other workspaces and ties creation to the switcher.
- **Render parity:** Included for the customer-facing behavior and its supported surfaces.
