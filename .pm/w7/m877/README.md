# w7 · m877 — Keep members from disabling required 2FA

**Worker:** worker7 **Goal:** Account Settings explains which teams require 2FA and prevents a member from removing the last factor that satisfies the requirement. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Read effective 2FA requirements for Account Settings | 50m | — |
| [t002](t002.md) | Enforce required 2FA before a factor change persists | 75m | t001 |
| [t003](t003.md) | Add the Account Settings warning, refusal, and enrollment links | 75m | t001, t002 |
| [t004](t004.md) | Render parity | 30m | t003 |
| [t005](t005.md) | Simplify | 20m | t004 |
| [t006](t006.md) | Test coverage | 45m | t004, t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

## Definition of done

- An unenrolled member sees the requiring teams and can reach the actual 2FA controls from Account Settings, the admin precondition dialog, and the reminder email.
- The real Kratos settings flow in a disposable development environment rejects removal of the last eligible factor for both workspace and inherited organization requirements. A member can replace a factor while an eligible factor remains and can remove the last factor when no team requires it.
- The refusal explains which teams require 2FA, and the account states work in all eight dashboard locales.

## Source + Goal linkage

- **Source:** Promoted [w1/277](../../w1/done/277.md) and absorbed [w1/278](../../w1/done/278.md) on 2026-12-09. Render’s current [Account Settings bundle](https://dashboard.render.com/assets/UserSettings-a1pPO6lZ.js) contains both the enrollment warning and the refusal to disable 2FA when a team requires it. [Render’s login settings](https://render.com/docs/login-settings#two-factor-authentication) document the underlying team requirement. At `origin/main` `cf769bc946`, bex’s settings guard accepts profile and OIDC hooks, and the native factor settings have no equivalent team guard.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first), [ADR018 Workspace-enforced 2FA](../../../docs/ADR018/identity-workspaces-account.md) and [ADR012](../../../docs/ADR012-auth.md).
- **Expected outcome:** Members see which teams require 2FA and can reach enrollment from the warning or reminder. A settings submission cannot lock them out by removing their last eligible factor.
- **Why now:** Workspace and organization enforcement already ship. The account flow still allows a settings change that immediately puts a member on the workspace refusal path.
- **Render parity:** Included for the customer-facing dashboard flow and the server behavior that supports it.
