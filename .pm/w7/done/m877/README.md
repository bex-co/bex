# w7 · m877 — Keep members from disabling required 2FA

**Worker:** worker7 **Goal:** Account Settings explains which teams require 2FA and takes an unenrolled member to the controls. **Status:** done (2026-12-29; t002 abandoned under the user's decision)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Read effective 2FA requirements for Account Settings — **DONE** | 50m | — |
| [t002](done/t002.md) | Enforce required 2FA before a factor change persists — **ABANDONED** (2026-12-29: signed-off divergence) | 75m | t001 |
| [t003](done/t003.md) | Add the Account Settings warning, refusal, and enrollment links — **DONE** | 75m | t001 |
| [t004](done/t004.md) | Render parity — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 45m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

## Definition of done

- An unenrolled member sees the requiring teams and can reach the actual 2FA controls from Account Settings, the admin precondition dialog, and the reminder email.
- On a disposable development environment, a member who removes their last factor while a workspace or an inherited organization requires 2FA is kept out of it until they enroll again, and Account Settings warns them. A member can replace a factor while another is left, and can remove the last one freely when no team requires it. (Amended 2026-12-29: the refusal to remove it is a signed-off divergence.)
- The warning reads in all eight dashboard locales.

## Source + Goal linkage

- **Source:** Promoted [w1/277](../../../w1/done/277.md) and absorbed [w1/278](../../../w1/done/278.md) on 2026-12-09. Render’s current [Account Settings bundle](https://dashboard.render.com/assets/UserSettings-a1pPO6lZ.js) contains both the enrollment warning and the refusal to disable 2FA when a team requires it. [Render’s login settings](https://render.com/docs/login-settings#two-factor-authentication) document the underlying team requirement. At `origin/main` `cf769bc946`, bex’s settings guard accepts profile and OIDC hooks, and the native factor settings have no equivalent team guard.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR018 Workspace-enforced 2FA](../../../../docs/ADR018/identity-workspaces-account.md) and [ADR012](../../../../docs/ADR012-auth.md).
- **Expected outcome:** Members see which teams require 2FA and can reach enrollment from the warning or reminder. A member can still remove their last factor and is then kept out until they enroll again (signed off 2026-12-29).
- **Why now:** Workspace and organization enforcement already ship. The account flow still allows a settings change that immediately puts a member on the workspace refusal path.
- **Render parity:** Included for the customer-facing dashboard flow and the server behavior that supports it.

## Progress (2026-12-09)

- Account Settings reads the signed-in account's own enrollment and the names of the workspaces or organizations that require 2FA, without requiring access to those workspaces. The warning names the teams in all eight locales. The warning, administrator precondition and reminder open the authenticator controls.
- A disposable account on dev-7 showed the direct workspace requirement before enrollment, showed enrolled after native TOTP setup, showed an inherited organization requirement and returned no requirements after removal of the policy. Native removal after the requirement was cleared also passed.
- **Gate for t002:** Kratos v26.2.0 passes the proposed identity to the pre-persist hook, but its [identity JSON serializer](https://github.com/ory/kratos/blob/v26.2.0/identity/identity.go#L362-L370) removes credentials before evaluating the template. A real dev-7 TOTP enrollment reached the hook with no usable factor state and was refused. The experimental hooks were reverted. Resume when the authentication maintainer can supply a pre-persist integration that passes trusted, non-secret proposed factor facts for TOTP and WebAuthn. Verify enrollment, replacement and last-factor refusal before enabling it. The workspace access requirement still applies to unenrolled members.

## 决定（2026-12-29，`/unblock w7`）

- **来源：** 用户决定（D8，向导）：接受差异，结束这一项。规则依据是 `.pm/DO_NOT_DO.md` `#AUTH-UPSTREAM`：Kratos 配置不出来的行为，不另建一套。
- **签字的差异：** Render 当场拒绝成员关掉最后一个 2FA。bex 允许关掉，随后把该成员挡在要求 2FA 的团队外，直到重新开启。团队资源始终受保护。
- **w7/m877/t002 放弃：** Kratos v26.2.0 仍是最新的开源版本（2026-12-28 核对），它在保存前调用的 hook 拿不到 2FA 状态。w7/m877/t003 中“拒绝”的界面一并去掉，提醒和链接已经上线。
- **下一步（worker）：** 把 t002 标为 ABANDONED 并移到 `done/`，从依赖里去掉；修改完成标准，去掉“拒绝关闭”的部分；在 ADR018 的“Workspace-enforced 2FA”行把“Open drift”改为已签字的差异并注明日期；完成 t003 至 t007 剩下的核对后关闭。

## Closeout (2026-12-29)

- Checked on dev-7 with a disposable account, through Kratos's own settings flow, over the API and in a browser: see [t006](done/t006.md). A workspace that requires 2FA answered 403 within 60 s of the last factor's removal, the gate's cache, and let the member in again right after enrolling.
- The parity check found the warning's words, button and three-name limit different from Render's; they now match. ADR018's Workspace-enforced 2FA row records the signed-off divergence.
