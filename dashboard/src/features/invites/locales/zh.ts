import type { TranslationEntry } from "@/i18n";

const zhInvites: Record<string, TranslationEntry> = {
  "invites.title": {
    message: "工作区邀请",
    description: "Invitation review: title",
  },
  "invites.authenticate": {
    message: "创建账户或登录以查看工作区邀请。",
    description: "Invitation review: authenticate",
  },
  "invites.signUp": {
    message: "注册",
    description: "Invitation review: signUp",
  },
  "invites.signIn": {
    message: "登录",
    description: "Invitation review: signIn",
  },
  "invites.join": {
    message: "加入工作区",
    description: "Invitation review: join",
  },
  "invites.notNow": {
    message: "暂不处理",
    description: "Invitation review: notNow",
  },
  "invites.continue": {
    message: "继续前往 bex",
    description: "Invitation review: continue",
  },
  "invites.unavailableTitle": {
    message: "邀请不可用",
    description: "Invitation review: unavailableTitle",
  },
  "invites.invalid": {
    message: "此邀请链接无效或已被撤销。请向工作区管理员索取新邀请。",
    description: "Invitation review: invalid",
  },
  "invites.expired": {
    message: "此邀请已过期。请让工作区管理员重新发送。",
    description: "Invitation review: expired",
  },
  "invites.used": {
    message: "此邀请已被使用。请使用已加入的账户登录，或索取新邀请。",
    description: "Invitation review: used",
  },
  "invites.planLimit": {
    message:
      "此工作区当前的套餐无法接纳更多成员。请让管理员检查套餐和席位后重试。",
    description: "Invitation review: planLimit",
  },
  "invites.retryError": {
    message: "无法完成请求。邀请已保存在此标签页中，请重试。",
    description: "Invitation review: retryError",
  },
  "invites.accessPending": {
    message: "你的成员资格已确认，但工作区暂时无法打开。请重试。",
    description: "Invitation review: accessPending",
  },
  "invites.storageUnavailable": {
    message: "无法在此浏览器中保存邀请。请允许网站存储，然后重新打开邀请链接。",
    description: "Invitation review: storageUnavailable",
  },
  "invites.retry": { message: "重试", description: "Invitation review: retry" },
  "invites.orgTitle": {
    message: "组织邀请",
    description: "Invitation review: orgTitle",
  },
  "invites.orgAuthenticate": {
    message: "创建账户或登录以查看组织邀请。",
    description: "Invitation review: orgAuthenticate",
  },
  "invites.orgJoin": {
    message: "加入组织",
    description: "Invitation review: orgJoin",
  },
  "invites.orgInvalid": {
    message: "此邀请链接无效或已被撤销。请向组织所有者索取新邀请。",
    description: "Invitation review: orgInvalid",
  },
  "invites.orgExpired": {
    message: "此邀请已过期。请让组织所有者重新邀请你。",
    description: "Invitation review: orgExpired",
  },
  "invites.orgAccessPending": {
    message: "你的成员资格已确认，但组织暂时无法打开。请重试打开组织。",
    description: "Invitation review: orgAccessPending",
  },
  "invites.invitedYouTo": {
    message: "<b>{inviter}</b> 邀请你加入 <b>{workspace}</b>",
    description:
      "Render's invite dialog title (w10/m1104): <b> marks the inviter and the workspace",
  },
  "invites.invitedYou": {
    message: "你已受邀加入 <b>{workspace}</b>",
    description: "Render's invite dialog title when the inviter is unknown",
  },
  "invites.orgInvitedYou": {
    message: "你已受邀加入 <b>{organization}</b>",
    description: "Render's organization invite dialog title",
  },
  "invites.joinWith": {
    message:
      "加入 <b>{workspace}</b>，与 <b>{inviter}</b> 及其他团队成员一起构建和部署应用。",
    description: "Render's invite dialog sentence under the title",
  },
  "invites.joinWithTeam": {
    message: "加入 <b>{workspace}</b>，与其他团队成员一起构建和部署应用。",
    description: "Render's invite dialog sentence when the inviter is unknown",
  },
  "invites.orgJoinWith": {
    message: "加入 <b>{organization}</b>，与组织的其他成员一起构建和部署应用。",
    description: "Render's organization invite dialog sentence under the title",
  },
  "invites.differentAccount": {
    message: "需要用其他账户加入？",
    description: "Render's invite dialog: the question beside Switch accounts",
  },
  "invites.switchAccounts": {
    message: "切换账户",
    description:
      "Render's invite dialog: sign out and sign in as another account",
  },
  "invites.emailMismatch": {
    message: "此邀请发送给了另一个邮箱地址。请切换账户后再接受邀请。",
    description:
      "Render's invite dialog: Join refused because the invite was sent to another email",
  },
  "invites.joinFailed": {
    message: "很抱歉，我们无法将你添加到此团队。要重试吗？",
    description: "Render's invite dialog: Join failed for a workspace invite",
  },
  "invites.orgJoinFailed": {
    message: "很抱歉，我们无法将你添加到此组织。要重试吗？",
    description:
      "Render's invite dialog: Join failed for an organization invite",
  },
  "invites.dismiss": {
    message: "忽略邀请",
    description: "Render's invite dialog: hide this invite in this browser",
  },
  "invites.joinedTitle": {
    message: "你已正式成为 <b>{name}</b> 的一员！",
    description:
      "Render's joined dialog after Join; <b> marks the workspace or organization",
  },
  "invites.goToWorkspace": {
    message: "前往工作区",
    description: "Render's joined dialog: open the workspace just joined",
  },
  "invites.goToOrganization": {
    message: "前往组织",
    description: "Render's joined dialog: open the organization just joined",
  },
  "invites.noLongerValid": {
    message: "此邀请已失效",
    description: "Render's expired invite dialog: title",
  },
  "invites.noLongerValidBody": {
    message: "如果你仍在等待邀请，请联系管理员重新发送。",
    description: "Render's expired invite dialog: sentence",
  },
};

export default zhInvites;
