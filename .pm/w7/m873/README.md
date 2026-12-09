# w7 · m873 — Replace in-use registry credentials from Workspace Settings

**Worker:** worker7 **Goal:** A workspace admin can replace a private registry credential across all services that use it and remove the old credential in one flow. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | List affected services and validate the replacement | 45m | — |
| [t002](t002.md) | Rebind services safely and make retries resume | 75m | t001 |
| [t003](t003.md) | Preserve private image pulls when retiring the old credential | 60m | t002 |
| [t004](t004.md) | Add replacement to the Workspace Settings Remove flow | 90m | t002, t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

## Definition of done

- In a disposable workspace, an admin uses Workspace Settings to replace a shared registry credential on two services and remove the old one. Exercise both an existing compatible credential and a new one. The dashboard reports how many services moved, both services can deploy, and a fresh pull of a serving private image still succeeds after removal.
- An invalid replacement leaves the original bindings in place. A failed or interrupted rebind keeps the old credential available, and a retry finishes the move without duplicating credentials or overwriting a newer binding. Access checks deny cross-workspace use.
- The three GraphQL operations and the dashboard sequence match the captured Render flow. ADR018's registry-credentials row drops difference 7 and the three dashboard operation rows move from `gap` to `matched` after verification.

## Source + Goal linkage

- **Source:** Promoted [w1/264](../../w1/done/264.md) into w7 on 2026-12-09. Render's current [Workspace Settings bundle](https://dashboard.render.com/assets/WorkspaceSettings-CAJN3IXD.js), read as text, lists services, validates the selected or new replacement, and calls `updateRegistryCredentialOnServices` before `deleteRegistryCredential`. The [Render docs](https://render.com/docs/deploying-an-image#managing-credentials) confirm the reassignment prerequisite. At `origin/main` `da581cc735`, bex's `registrycreds.Service.Delete` still returns `REGISTRY_CREDENTIAL_IN_USE` for a bound credential, and the focused deletion test passes. The three replacement operations are absent from bex's GraphQL code.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and [ADR018 Registry credentials (private images), difference 7](../../../docs/ADR018/deployment-sources-iac.md). Render parity applies because the feature changes what workspace admins can do in the dashboard and through its GraphQL operations.
- **Expected outcome:** A workspace admin can replace a shared registry credential and retire the original from one dialog. Running services retain access to the images they already serve, and subsequent deploys use the replacement.
- **Why now:** The credential table and its Remove dialog shipped in [w1/222](../../w1/done/222.md). Closing the remaining flow prevents a service from being missed when a shared token expires or is revoked.
