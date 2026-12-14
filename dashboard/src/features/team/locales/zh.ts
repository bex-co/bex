import type { TranslationEntry } from "@/i18n";

const zhTeam: Record<string, TranslationEntry> = {
  "team.title": {
    message: "团队",
    description: "Settings Team section card title",
  },
  "team.description": {
    message:
      "此工作区中的成员及其权限。通过邮箱邀请队友并分配角色；角色会在所有资源上强制执行。",
    description: "Settings Team section card description",
  },
  "team.searchLabel": {
    message: "搜索成员",
    description: "Accessible label for the accepted-member search field",
  },
  "team.searchPlaceholder": {
    message: "搜索成员",
    description: "Placeholder for the accepted-member search field",
  },
  "team.emptyTitle": {
    message: "暂无成员",
    description: "Accepted-member table empty-state title",
  },
  "team.emptyBody": {
    message: "邀请成员加入此工作区开始协作。",
    description: "Accepted-member table empty-state description",
  },
  "team.noMatchesTitle": {
    message: "没有匹配的成员",
    description: "Accepted-member search no-results title",
  },
  "team.noMatchesBody": {
    message: "请尝试其他邮箱或身份信息。",
    description: "Accepted-member search no-results description",
  },
  "team.colMember": {
    message: "成员",
    description: "Team table column header — the member identity",
  },
  "team.colRole": {
    message: "角色",
    description: "Team table column header — the member's role",
  },
  "team.colEmail": {
    message: "邮箱",
    description: "Pending invites table column header",
  },
  "team.pendingTitle": {
    message: "待接受的邀请",
    description: "Heading above the pending-invites table",
  },
  "team.invite": {
    message: "邀请",
    description: "Button that opens the invite dialog",
  },
  "team.inviteTitle": {
    message: "邀请团队成员",
    description: "Invite dialog title (Render's words)",
  },
  "team.inviteDescription": {
    message: "待处理的邀请将在 7 天后过期。",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "team.fieldEmail": {
    message: "邮箱地址",
    description: "Invite dialog email field label",
  },
  "team.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "team.fieldEmailInvalid": {
    message: "请输入有效的邮箱地址",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "team.fieldRole": {
    message: "角色",
    description: "Invite dialog role field label",
  },
  "team.inviteCancel": {
    message: "取消",
    description: "Invite dialog cancel button",
  },
  "team.inviteSubmit": {
    message: "发送邀请",
    description: "Invite dialog submit button",
  },
  "team.inviteErrorPlanTitle": {
    message: "当前套餐无法接受此邀请",
    description:
      "Title of the inline alert when the workspace plan's member cap or role set blocks an invite",
  },
  "team.inviteErrorPlanCta": {
    message: "更改套餐",
    description:
      "Link from the blocked-invite alert to the workspace settings plan section",
  },
  "team.inviteErrorPlanLimitRole": {
    message: "{plan} 套餐不支持此角色，升级以使用所有角色。",
    description:
      "Plan role-gate refusal in the invite dialog — shown when the chosen role isn't available on the current plan",
  },
  "team.remove": {
    message: "移除",
    description: "Remove-member button / confirm label",
  },
  "team.roleFor": {
    message: "{identity} 的角色",
    description:
      "Accessible name of a member row's role picker, naming the member (w4/150)",
  },
  "team.removeMember": {
    message: "移除 {identity}",
    description:
      "Accessible name of a member row's remove control, naming the member (w4/150)",
  },
  "team.removeTitle": {
    message: "移除成员？",
    description: "Remove-member confirmation dialog title",
  },
  "team.removeConfirm": {
    message: "{identity} 将立即失去对此工作区的访问权限。",
    description: "Remove-member confirmation dialog body",
  },
  "team.removeRevokesKeys": {
    message:
      "同时会吊销 {identity} 在此工作区创建的所有 API 密钥，依赖这些密钥的自动化流程可能因此中断。",
    description:
      "Remove-member dialog warning (w2/m163): removal disposes of the member's machine credentials, so an admin must see the cost before confirming rather than discovering it as an outage",
  },
  "team.removeCancel": {
    message: "取消",
    description: "Remove-member confirmation cancel button",
  },
  "team.removeSuccess": {
    message: "已移除成员",
    description: "Toast after a successful remove",
  },
  "team.removeError": {
    message: "无法移除该成员",
    description: "Toast after a failed remove",
  },
  "team.lastAdminError": {
    message: "工作区必须至少保留一名管理员。",
    description: "Toast when the last-admin guard refuses a demote/remove",
  },
  "team.roleChangeTitleSelf": {
    message: "将你的角色更改为<b>{role}</b>",
    description:
      "Title of Render's role dialog on the caller's own row; <b> marks the role",
  },
  "team.roleChangeTitleMember": {
    message: "将此成员的角色更改为<b>{role}</b>",
    description:
      "Title of Render's role dialog promoting another member; <b> marks the role",
  },
  "team.roleChangeToAdminSelf": {
    message: "将你的角色更改为<a>管理员</a>后，你将可以访问工作区的敏感信息。",
    description:
      "Role dialog body when the caller would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeToAdminMember": {
    message:
      "将此成员的角色更改为<a>管理员</a>后，该成员将可以访问工作区的敏感信息。",
    description:
      "Role dialog body when another member would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeDemoteSelf": {
    message: "作为<a>{role}</a>，你将无法再访问工作区的敏感信息。",
    description:
      "Role dialog body when the caller steps down; {role} is the role with its article; <a> links it to the members docs",
  },
  "team.roleChangeNoUndo": {
    message: "此操作无法撤销。",
    description: "Bold warning in the role dialog when the caller steps down",
  },
  "team.roleChangeConfirm": {
    message: "更改",
    description: "Confirm button of the role dialog",
  },
  "team.lastAdminTitle": {
    message: "工作区必须至少有一名管理员",
    description:
      "Title of Render's dialog when the only Admin chooses another role",
  },
  "team.lastAdminRoleBody": {
    message: "要更改你的角色，请先将<b>管理员</b>角色分配给其他成员。",
    description: "Body of the last-admin dialog; <b> marks the role name",
  },
  "team.roleChangedSelf": {
    message: "你的角色已更改为{role}。",
    description:
      "Toast after the caller changes their own role; {role} is the role in a sentence",
  },
  "team.roleChangedMember": {
    message: "{identity} 现在是 {workspace} 的{role}。",
    description:
      "Toast after another member's role changes; {role} is the role with its article",
  },
  "team.roleChangeErrorSelf": {
    message: "抱歉，我们无法更改你的角色。要重试吗？",
    description:
      "Toast when the caller's own role change fails without a server reason",
  },
  "team.roleChangeErrorMember": {
    message: "抱歉，我们无法更改此成员的角色。要重试吗？",
    description:
      "Toast when another member's role change fails without a server reason",
  },
  "team.roleLower.VIEWER": {
    message: "查看者",
    description:
      "The VIEWER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.CONTRIBUTOR": {
    message: "贡献者",
    description:
      "The CONTRIBUTOR role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.DEVELOPER": {
    message: "开发者",
    description:
      "The DEVELOPER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.ADMIN": {
    message: "管理员",
    description:
      "The ADMIN role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.BILLING": {
    message: "账单",
    description:
      "The BILLING role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleWithArticle.VIEWER": {
    message: "查看者",
    description:
      'The VIEWER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.CONTRIBUTOR": {
    message: "贡献者",
    description:
      'The CONTRIBUTOR role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.DEVELOPER": {
    message: "开发者",
    description:
      'The DEVELOPER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.ADMIN": {
    message: "管理员",
    description:
      'The ADMIN role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.BILLING": {
    message: "账单",
    description:
      'The BILLING role inside a sentence with its article, as in "as a developer"',
  },
  "team.revokeInvite": {
    message: "撤销",
    description: "Revoke pending-invite button",
  },
  "team.resendInvite": {
    message: "重发",
    description: "Resend pending-invite button (fresh email, refreshed expiry)",
  },
  "team.resendInviteSuccess": {
    message: "已重新发送邀请至 {email}",
    description: "Toast after a successful invite resend",
  },
  "team.resendInviteError": {
    message: "无法重新发送该邀请",
    description: "Toast after a failed invite resend",
  },
  "team.seatUsage": {
    message: "已用 {used} / {limit} 席位",
    description:
      "Seat usage in the Team card title on a limited plan — accepted members plus pending invites over the plan cap",
  },
  "team.seatCount_other": {
    message: "已用 {count} 个席位",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show)",
  },
  "team.mfaEnabled": {
    message: "两步验证",
    description:
      "Badge on a member row whose account has a second factor enrolled",
  },
  "team.mfaEnabledTooltip": {
    message: "已启用两步验证",
    description: "Tooltip for the member-row 2FA badge",
  },
  "team.identityUnresolved": {
    message: "未解析",
    description:
      "Badge on a member row whose Kratos identity lookup missed (w4/070)",
  },
  "team.leaveTitle": {
    message: "离开工作区",
    description: "Title of the leave-workspace card in workspace settings",
  },
  "team.leaveDescription": {
    message:
      "放弃你在 {workspace} 的成员身份。你将失去对其服务和数据的访问权限，你在此创建的 API 密钥也会失效。管理员可以再次邀请你。",
    description: "Description of the leave-workspace card",
  },
  "team.leaveAction": {
    message: "离开工作区",
    description: "Label of the leave-workspace button",
  },
  "team.leaveConfirmTitle": {
    message: "确定要离开此工作区吗？",
    description: "Title of the leave-workspace confirmation dialog",
  },
  "team.leaveConfirm": {
    message:
      "你将失去对 {workspace} 的访问权限，并且你在其中创建的 API 密钥将被吊销。只有管理员再次邀请你才能重新加入。",
    description: "Body of the leave-workspace confirmation dialog",
  },
  "team.leaveCancel": {
    message: "取消",
    description: "Cancel label in the leave-workspace confirmation dialog",
  },
  "team.leaveErrorTitle": {
    message: "无法离开工作区",
    description: "Title of the inline error when leaving is refused",
  },
  "team.leaveError": {
    message: "离开工作区失败，请重试。",
    description: "Fallback message when leaving fails without a server reason",
  },
  "team.leaveLastAdminReason": {
    message:
      "你是最后一名管理员。请先将他人设为管理员，以确保工作区仍有管理员。",
    description: "Reason the Leave action is disabled for the last admin",
  },
  "team.you": {
    message: "你",
    description: "Badge marking the caller's own row in the members table",
  },
  "team.removeSelfReason": {
    message: "你不能移除自己。请改用离开工作区。",
    description:
      "Reason the Remove control is disabled on the caller's own row",
  },
  "team.identityUnresolvedTooltip": {
    message: "无法查找此成员的账户。在管理员移除之前，他们仍占用一个席位。",
    description: "Tooltip for the unresolved-identity member badge",
  },
  "team.inviteAcceptedAlready": {
    message: "该邀请已被使用",
    description: "Toast when an invite token was already redeemed",
  },
  "team.inviteAcceptExpired": {
    message: "该邀请已过期——请索取新的邀请",
    description: "Toast when an invite token is past its expiry",
  },
  "team.inviteAcceptError": {
    message: "无法接受该邀请",
    description: "Toast when redeeming an invite token fails",
  },
  "team.revokeInviteSuccess": {
    message: "已撤销邀请",
    description: "Toast after a successful invite revoke",
  },
  "team.revokeInviteError": {
    message: "无法撤销该邀请",
    description: "Toast after a failed invite revoke",
  },
  "team.errorTitle": {
    message: "无法加载团队",
    description: "Team panel generic error title",
  },
  "team.errorBody": {
    message: "加载此工作区成员时出错，请重试。",
    description: "Team panel generic error body",
  },
  "team.role.VIEWER": {
    message: "查看者",
    description: "Role label — read-only",
  },
  "team.role.CONTRIBUTOR": {
    message: "贡献者",
    description: "Role label — works on resources, no sensitive fields",
  },
  "team.role.DEVELOPER": {
    message: "开发者",
    description: "Role label — full resource access",
  },
  "team.role.ADMIN": {
    message: "管理员",
    description: "Role label — full access incl. settings, members, billing",
  },
  "team.role.BILLING": {
    message: "账单",
    description: "Role label — billing only",
  },
  "team.twoFactorRequiredNotEnabled": {
    message: "需要两步验证，尚未启用",
    description:
      "Badge on a member row while the workspace requires 2FA and the member has none (w22/m402)",
  },
  "team.twoFactorRequiredNotEnabledTooltip": {
    message: "此工作区要求使用两步验证。该成员启用之前无法访问此工作区。",
    description: "Tooltip for the required-but-not-enabled member badge",
  },
  "team.fieldEmailRequired": {
    message: "请输入邮箱地址",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "team.inviteSent": {
    message: "邀请已发出！",
    description: "Toast after every invite went out (Render's words)",
  },
  "team.inviteErrorTitle": {
    message: "发生错误。",
    description:
      "Title of the invite dialog's inline error alert (Render's words)",
  },
  "team.invitePartial": {
    message: "无法向以下地址发送邀请：{emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "team.inviteFailed": {
    message: "抱歉，我们无法发送这些邀请。要重试吗？",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "team.inviteAlreadyMembers": {
    message: "这些用户已是该工作区的成员。",
    description:
      "Invite dialog: nothing went out because the addresses already belong to the workspace (Render's words)",
  },
  "team.inviteSeatLimit": {
    message: "已超出工作区席位上限。请升级套餐或删除一个邮箱地址。",
    description:
      "Invite dialog: the entered addresses outnumber the plan's seats left, or the server refused the invite at the seat cap (Render's words)",
  },
};

export default zhTeam;
