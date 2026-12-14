import type { TranslationEntry } from "@/i18n";

const zhOrganizations: Record<string, TranslationEntry> = {
  "organizations.switcherOrganization": {
    message: "组织",
    description:
      "Workspace switcher: the sublabel under an organization's name, which opens the org's Workspaces page",
  },
  "organizations.navLabel": {
    message: "组织页面",
    description:
      "Accessible name of the org page navigation (Workspaces, Members, Settings)",
  },
  "organizations.navWorkspaces": {
    message: "工作区",
    description: "Org page navigation: the Workspaces page",
  },
  "organizations.navMembers": {
    message: "成员",
    description: "Org page navigation: the Members page",
  },
  "organizations.navSettings": {
    message: "设置",
    description: "Org page navigation: the Settings page",
  },
  "organizations.untitled": {
    message: "组织",
    description: "Org page title when the organization could not be read",
  },
  "organizations.workspacesTitle": {
    message: "组织工作区",
    description: "Document title of the org's Workspaces page",
  },
  "organizations.membersTitle": {
    message: "组织成员",
    description: "Document title of the org's Members page",
  },
  "organizations.settingsTitle": {
    message: "组织设置",
    description: "Document title of the org's Settings page",
  },
  "organizations.workspacesDescription": {
    message: "一个组织可容纳无限个工作区，每个都使用组织的套餐，无需额外费用。",
    description:
      "Org Workspaces page header description (Render's organizations doc)",
  },
  "organizations.membersDescription": {
    message: "所有者管理组织，成员加入其工作区，访客只能访问一个工作区。",
    description: "Org Members page header description",
  },
  "organizations.settingsDescription": {
    message: "组织的名称及其审计日志。",
    description: "Org Settings page header description",
  },
  "organizations.roleOwner": {
    message: "所有者",
    description: "Org role: Owner (Render's Org Owner)",
  },
  "organizations.roleMember": {
    message: "成员",
    description: "Org role: Member (a standard org member)",
  },
  "organizations.roleGuest": {
    message: "访客",
    description: "Org role: Guest (reaches a single workspace)",
  },
  "organizations.notFoundTitle": {
    message: "找不到该组织",
    description: "Org pages: ORGANIZATION_NOT_FOUND state title",
  },
  "organizations.notFoundBody": {
    message: "它不存在，或者你不是它的成员。",
    description: "Org pages: ORGANIZATION_NOT_FOUND state body",
  },
  "organizations.errorTitle": {
    message: "无法加载该组织",
    description: "Org pages: read failure state title",
  },
  "organizations.errorBody": {
    message: "请稍后再试。",
    description: "Org pages: read failure state body",
  },

  "organizations.workspacesCardTitle": {
    message: "工作区",
    description: "Org Workspaces page: the workspace list card title",
  },
  "organizations.workspacesCardDescription": {
    message:
      "任何成员都可以加入公开工作区。仅限邀请的工作区需要其管理员发出邀请。",
    description: "Org Workspaces page: the workspace list card description",
  },
  "organizations.colWorkspace": {
    message: "工作区",
    description: "Org workspace table column: the workspace name",
  },
  "organizations.colPrivacy": {
    message: "访问权限",
    description: "Org workspace table column: Public or Invite-only",
  },
  "organizations.primary": {
    message: "主工作区",
    description:
      "Badge on the org's primary workspace (the one that holds the org's plan and billing)",
  },
  "organizations.workspacesEmptyTitle": {
    message: "没有可显示的工作区",
    description: "Org Workspaces page: empty list title",
  },
  "organizations.workspacesEmptyBody": {
    message: "你在此组织中能看到的工作区会显示在这里。",
    description: "Org Workspaces page: empty list body",
  },
  "organizations.open": {
    message: "打开",
    description:
      "Org workspace row action: switch to a workspace the caller belongs to",
  },
  "organizations.join": {
    message: "加入",
    description:
      "Org workspace row action: a Member or Owner adds themselves to a Public workspace (Developer role)",
  },
  "organizations.joinAsAdmin": {
    message: "以管理员身份加入",
    description:
      "Org workspace row action: an Owner adds themselves to any org workspace as admin",
  },
  "organizations.joined": {
    message: "你已加入 {workspace}。",
    description: "Toast after joining a Public workspace",
  },
  "organizations.joinedAsAdmin": {
    message: "你现在是 {workspace} 的管理员。",
    description: "Toast after an Owner joins a workspace as admin",
  },
  "organizations.joinFailed": {
    message: "无法加入 {workspace}。",
    description: "Toast when joining a workspace failed for no stated reason",
  },
  "organizations.newWorkspace": {
    message: "新建工作区",
    description:
      "Org Workspaces page: the Owner's link to /organization/<id>/new/workspace (Render: + New Workspace)",
  },
  "organizations.createDescription": {
    message: "你将成为它的第一位管理员，并可以立即开始创建服务。",
    description: "Create org workspace page description",
  },
  "organizations.fieldName": {
    message: "名称",
    description: "Create workspace / rename organization: the name field label",
  },
  "organizations.fieldOrganization": {
    message: "组织",
    description:
      "Create org workspace page: the read-only organization field label",
  },
  "organizations.fieldPrivacy": {
    message: "访问权限",
    description: "Create org workspace page: the privacy choice's legend",
  },
  "organizations.planIncluded": {
    message: "已包含在你的组织套餐中",
    description:
      "Create org workspace page: the new workspace takes the org's plan, no price and no payment step",
  },
  "organizations.planIncludedDetail": {
    message: "{plan} 套餐，无需额外费用",
    description:
      "Create org workspace page: the org's plan name under 'Included in your organization's plan'",
  },
  "organizations.createSubmit": {
    message: "创建工作区",
    description: "Create org workspace page: submit button (Render's label)",
  },
  "organizations.createOwnerOnlyTitle": {
    message: "只有所有者可以创建工作区",
    description:
      "Create org workspace page: heading shown to Members and Guests",
  },
  "organizations.createOwnerOnlyBody": {
    message: "请组织所有者在此组织中创建工作区。",
    description:
      "Create org workspace page: explanation shown to Members and Guests",
  },
  "organizations.backToWorkspaces": {
    message: "返回工作区",
    description:
      "Create org workspace page: link back to the org Workspaces list",
  },
  "organizations.cancel": {
    message: "取消",
    description: "Org dialogs: cancel button",
  },
  "organizations.workspaceCreated": {
    message: "已创建 {workspace}。",
    description: "Toast after creating an org workspace",
  },
  "organizations.createFailed": {
    message: "无法创建该工作区。",
    description: "Create org workspace: failure with no stated reason",
  },

  "organizations.membersCardTitle": {
    message: "成员",
    description: "Org Members page: the member list card title",
  },
  "organizations.membersCardDescription": {
    message: "组织中的每个人及其组织角色。工作区角色在各个工作区中设置。",
    description: "Org Members page: the member list card description",
  },
  "organizations.colMember": {
    message: "成员",
    description: "Org member table column: the person",
  },
  "organizations.colRole": {
    message: "角色",
    description: "Org member table column: the org role",
  },
  "organizations.guestWorkspace": {
    message: "工作区：{workspace}",
    description: "Org member table: the one workspace a Guest belongs to",
  },
  "organizations.guestNoWorkspace": {
    message: "尚未加入任何工作区",
    description: "Org member table: a Guest who belongs to no workspace",
  },
  "organizations.removeTitle": {
    message: "要移除此成员吗？",
    description: "Org member remove confirmation title",
  },
  "organizations.removed": {
    message: "已将 {identity} 移出此组织。",
    description: "Toast after removing an org member",
  },
  "organizations.removeFailed": {
    message: "无法将 {identity} 移出此组织。要重试吗？",
    description: "Org member removal failure with no stated reason",
  },
  "organizations.roleChanged": {
    message: "{identity} 现在是{role}。",
    description: "Toast after changing an org member's role",
  },
  "organizations.roleChangeFailed": {
    message: "无法更改该角色。",
    description: "Org role change failure with no stated reason",
  },
  "organizations.membersForbiddenTitle": {
    message: "访客看不到成员列表",
    description:
      "Org Members page: a Guest's state (the API answers FORBIDDEN)",
  },
  "organizations.membersForbiddenBody": {
    message: "只有组织的所有者和成员可以看到组织中有哪些人。",
    description: "Org Members page: a Guest's state body",
  },
  "organizations.membersErrorTitle": {
    message: "无法加载成员",
    description: "Org Members page: read failure title",
  },
  "organizations.invite": {
    message: "邀请",
    description: "Org Members page: the Owner's invite button",
  },
  "organizations.inviteTitle": {
    message: "邀请团队成员加入 {organization}",
    description:
      "Org invite dialog title, naming the organization (Render's words)",
  },
  "organizations.inviteDescription": {
    message: "待处理的邀请将在 7 天后过期。",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "organizations.fieldEmail": {
    message: "邮箱地址",
    description: "Org invite dialog: email field label",
  },
  "organizations.fieldEmailInvalid": {
    message: "请输入有效的邮箱地址",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "organizations.fieldRole": {
    message: "角色",
    description: "Org invite dialog: role field label",
  },
  "organizations.inviteSubmit": {
    message: "发送邀请",
    description: "Org invite dialog: submit button",
  },
  "organizations.inviteFailed": {
    message: "抱歉，我们无法发送这些邀请。要重试吗？",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "organizations.pendingTitle": {
    message: "待接受的邀请",
    description: "Org Members page: the Pending invites tab (Render's words)",
  },
  "organizations.colEmail": {
    message: "邮箱",
    description: "Org pending invite table column: the invitee's email",
  },

  "organizations.nameTitle": {
    message: "组织名称",
    description: "Org Settings page: the name card title",
  },
  "organizations.nameDescription": {
    message: "组织中的每个人都会在工作区下拉菜单中看到它。",
    description: "Org Settings page: the name card description",
  },
  "organizations.nameSave": {
    message: "保存",
    description: "Org Settings page: save the new name",
  },
  "organizations.nameSaved": {
    message: "组织已重命名为 {name}。",
    description: "Toast after renaming the org",
  },
  "organizations.renameFailed": {
    message: "无法重命名该组织。",
    description: "Org rename failure with no stated reason",
  },
  "organizations.nameOwnerOnly": {
    message: "只有所有者可以重命名组织。",
    description:
      "Org Settings page: why the name is read-only for a Member or Guest",
  },
  "organizations.auditTitle": {
    message: "审计日志",
    description:
      "Org Settings page: the audit log section title (Render's label)",
  },
  "organizations.auditDescription": {
    message:
      "将组织自身的事件（如成员、工作区和设置的变更）导出为 CSV。这些事件不在任何工作区的日志中，每次导出最多涵盖 {days} 天。",
    description: "Org Settings page: the audit log section description",
  },

  "organizations.errorNotFound": {
    message: "该组织不存在，或者你不是它的成员。",
    description: "ORGANIZATION_NOT_FOUND refusal",
  },
  "organizations.errorForbidden": {
    message: "你无权在此组织中执行该操作。",
    description: "FORBIDDEN refusal of an org action",
  },
  "organizations.errorLastOwner": {
    message: "组织至少需要一位所有者。请先将其他人设为所有者。",
    description: "ORGANIZATION_LAST_OWNER refusal",
  },
  "organizations.errorMemberLastAdmin": {
    message:
      "对方是 {workspace} 的最后一位管理员。请先将其他人设为该工作区的管理员。",
    description: "ORGANIZATION_MEMBER_LAST_ADMIN refusal, naming the workspace",
  },
  "organizations.errorAlreadyMember": {
    message: "此人已在该组织中。",
    description: "ORGANIZATION_ALREADY_MEMBER refusal of an org invite",
  },
  "organizations.errorGuestSingleWorkspace": {
    message:
      "访客只能属于组织中的一个工作区。将对方设为成员才能加入更多工作区。",
    description: "ORGANIZATION_GUEST_SINGLE_WORKSPACE refusal",
  },
  "organizations.errorOwnRole": {
    message: "你不能更改自己的组织角色。请让另一位所有者来更改。",
    description: "CANNOT_CHANGE_OWN_ROLE refusal",
  },
  "organizations.errorRemoveSelf": {
    message: "你不能将自己移出组织。",
    description: "CANNOT_REMOVE_SELF refusal",
  },
  "organizations.errorInvalidPrivacy": {
    message: "请选择公开或仅限邀请。",
    description: "INVALID_PRIVACY refusal",
  },
  "organizations.securityTitle": {
    message: "安全",
    description:
      "Org Settings page: title of the login requirements card (Render's section name, where it puts Require Login Method; w7/m466)",
  },
  "organizations.securityDescription": {
    message: "为此组织的所有成员配置额外的安全措施。",
    description: "Org Settings page: what the Security card's settings do",
  },
  "organizations.securityOwnerOnly": {
    message: "只有所有者可以更改这些设置。",
    description:
      "Org Settings page: why the Security settings are read-only for a Member or Guest",
  },
  "organizations.securityEdit": {
    message: "编辑",
    description:
      "Org Settings → Security: the ghost button with a pencil that starts editing a setting (Render's)",
  },
  "organizations.securitySave": {
    message: "保存",
    description:
      "Org Settings → Security: the button that saves a setting being edited (Render's)",
  },
  "organizations.loginMethodTitle": {
    message: "强制登录方式",
    description:
      "Org Settings → Security: heading of the login-method setting (Render's)",
  },
  "organizations.loginMethodDescription": {
    message: "要求成员使用所选方式之一登录。",
    description:
      "Org Settings → Security: what the login-method setting does (Render's)",
  },
  "organizations.loginMethodsLabel": {
    message: "登录方式",
    description:
      "Org Settings → Security: the hidden label of the login-method checkboxes (Render's)",
  },
  "organizations.loginMethodOptionPassword": {
    message: "邮箱和密码",
    description:
      "Org Settings → Security: the checkbox that allows email and password sign-ins (Render's)",
  },
  "organizations.loginMethodOptionGoogle": {
    message: "使用 Google 登录",
    description:
      "Org Settings → Security: the checkbox that allows Google sign-ins (Render's)",
  },
  "organizations.loginMethodLabelNone": {
    message: "任何已启用的登录方式",
    description:
      "Org Settings → Security: the name of an empty login-method selection, used inside other sentences (Render's)",
  },
  "organizations.loginMethodLabelPassword": {
    message: "邮箱和密码",
    description:
      "Org Settings → Security: the name of the email-and-password selection, used inside sentences such as 'Require {label}' and '{label} is now required.' (Render's, lowercase as Render writes it)",
  },
  "organizations.loginMethodLabelGoogle": {
    message: "Google",
    description:
      "Org Settings → Security: the name of the Google-only selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodLabelPasswordGoogle": {
    message: "密码或 Google 登录",
    description:
      "Org Settings → Security: the name of the email-and-password-or-Google selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodRequireTitle": {
    message: "要求{label}",
    description:
      "Title and confirm button of the dialog before an Owner requires a login method; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpact": {
    message: "要求{label}将导致部分成员失去对你的组织的访问权限。",
    description:
      "The require dialog's description when someone would lose access; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpactKeys": {
    message: "他们的 API 密钥也将被停用，依赖这些密钥的服务将因此中断。",
    description:
      "Second sentence of the require dialog's description when API keys would stop working (Render's)",
  },
  "organizations.loginMethodRequireNoImpact": {
    message: "你的组织中的成员将被要求以{label}作为登录方式。",
    description:
      "The require dialog's description when nobody would lose access, or while the check loads; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactSummary": {
    message: "摘要",
    description:
      "The require dialog: the first tab of who would be affected (Render's)",
  },
  "organizations.loginMethodImpactMembersTab": {
    message: "成员（{total}）",
    description:
      "The require dialog: the tab listing members who would need to sign in again (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactApiKeysTab": {
    message: "API 密钥（{total}）",
    description:
      "The require dialog: the tab listing API keys that would stop working (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactSshKeysTab": {
    message: "SSH 密钥（{total}）",
    description:
      "The require dialog: the tab listing SSH keys that would stop working (bex's, beside Render's API keys tab; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactHeading": {
    message: "强制要求{label}的影响",
    description:
      "The require dialog's Summary tab: heading over the counts; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactReauth": {
    message: "成员需要通过 SSO 重新验证身份",
    description:
      "The Summary tab: the row counting members who would need to sign in again (Render's words, SSO included)",
  },
  "organizations.loginMethodImpactApiKeys": {
    message: "API 密钥将被<critical>停用</critical>",
    description:
      "The Summary tab: the row counting API keys that would stop working (Render's)",
  },
  "organizations.loginMethodImpactSshKeys": {
    message: "SSH 密钥将被<critical>停用</critical>",
    description:
      "The Summary tab: the row counting SSH keys that would stop working (bex's, beside Render's API keys row)",
  },
  "organizations.loginMethodImpactKeysWarning": {
    message: "在这些 API 密钥被停用期间，使用它们的 API 调用将会失败。",
    description:
      "The require dialog: the warning under the Summary and API keys tabs (Render's)",
  },
  "organizations.loginMethodImpactMembersIntro": {
    message: "这些成员需要通过 SSO 重新验证身份，才能访问你的组织及其资源。",
    description:
      "The Members tab: the sentence over the table (Render's words, as Render writes them)",
  },
  "organizations.loginMethodImpactApiKeysIntro": {
    message:
      "这些 API 密钥将被<critical>停用</critical>，直到其所有者通过 SSO 重新验证身份。",
    description: "The API keys tab: the sentence over the table (Render's)",
  },
  "organizations.loginMethodImpactSshKeysIntro": {
    message:
      "这些 SSH 密钥将被<critical>停用</critical>，直到其所有者使用要求的方式登录并重新添加它们。",
    description: "The SSH keys tab: the sentence over the table (bex's)",
  },
  "organizations.loginMethodImpactColEmail": {
    message: "邮箱",
    description: "The Members tab: the table's column (Render's)",
  },
  "organizations.loginMethodImpactColApiKeyOwner": {
    message: "API 密钥所有者",
    description:
      "The API keys tab: the column naming who created each key (Render's)",
  },
  "organizations.loginMethodImpactColSshKeyOwner": {
    message: "SSH 密钥所有者",
    description: "The SSH keys tab: the column naming whose key it is (bex's)",
  },
  "organizations.loginMethodImpactColLastUsed": {
    message: "最近使用",
    description:
      "The API keys tab: the column of when each key was last used (Render's)",
  },
  "organizations.loginMethodImpactColKeyName": {
    message: "名称",
    description: "The SSH keys tab: the column of each key's name",
  },
  "organizations.sudoPrompt": {
    message: "在下方输入 {phrase} 以确认。",
    description:
      "Org Settings → Security dialogs: the instruction over the type-to-confirm field; {phrase} is the English sudo phrase, shown in bold (Render's)",
  },
  "organizations.loginMethodAllowAnyTitle": {
    message: "允许任何登录方式",
    description:
      "Title and confirm button of the dialog before an Owner stops requiring a login method (Render's)",
  },
  "organizations.loginMethodAllowAnyBody": {
    message: "你的组织中的成员将不再被要求以{label}作为登录方式。",
    description:
      "The allow-any dialog's description; {label} is the saved selection's name (Render's)",
  },
  "organizations.securityCloseModal": {
    message: "关闭对话框",
    description:
      "Accessible label of the corner close button in organization Security dialogs",
  },
  "organizations.loginMethodSignInTitle": {
    message: "使用 {label} 登录",
    description:
      "Title and button of the dialog when an Owner who is not signed in with Google tries to require it; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodSignInBody": {
    message: "在使用 {label} 登录之前，你无法为组织强制启用单点登录。",
    description:
      "The sign-in dialog's description; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodRequiredToast": {
    message: "现已要求{label}。",
    description:
      "Toast after an Owner requires a login method; {label} is the selection's name, lowercase as Render writes it (Render's)",
  },
  "organizations.loginMethodNoLongerRequiredToast": {
    message: "已不再要求{label}。",
    description:
      "Toast after an Owner allows any login method again; {label} is the previous selection's name (Render's)",
  },
  "organizations.loginMethodError": {
    message: "我们无法更新你的组织所要求的身份验证方式。要重试吗？",
    description:
      "The failure line of a login-method change, in the dialog and under the section (Render's)",
  },
  "organizations.loginMethodErrorOwnerNotSignedIn": {
    message:
      "在此组织中要求{label}之前，请先使用该方式登录，否则你会把自己锁在外面。",
    description:
      "Refusal for code WORKSPACE_LOGIN_METHOD_ADMIN_NOT_SIGNED_IN: the acting Owner's own sign-in is not one of the methods; {label} is the selection's name (bex's)",
  },
  "organizations.loginMethodErrorUnavailable": {
    message: "无法使用强制登录方式：此部署无法检查成员的登录方式。",
    description:
      "Refusal for codes WORKSPACE_LOGIN_METHOD_UNAVAILABLE and WORKSPACE_GOOGLE_LOGIN_UNAVAILABLE (bex's)",
  },
  "organizations.loginMethodErrorPlan": {
    message: "你的组织的套餐不包含强制登录方式。",
    description:
      "Refusal for code PLAN_FEATURE_REQUIRED on the login-method setting (bex's)",
  },
  "organizations.twoFactorTitle": {
    message: "强制启用两步验证（2FA）",
    description:
      "Org Settings → Security: heading of the 2FA setting (Render's)",
  },
  "organizations.twoFactorDescription": {
    message: "选择是否要求成员使用第二种身份验证方式登录。",
    description:
      "Org Settings → Security: what the 2FA setting does (Render's)",
  },
  "organizations.twoFactorSelectLabel": {
    message: "要求两步验证",
    description:
      "Org Settings → Security: the hidden label of the 2FA dropdown (Render's)",
  },
  "organizations.twoFactorSelectPlaceholder": {
    message: "选择一个选项",
    description:
      "Org Settings → Security: the 2FA dropdown with nothing chosen (Render's)",
  },
  "organizations.twoFactorChoiceNone": {
    message: "不强制启用 2FA",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that does not require 2FA (Render's)",
  },
  "organizations.twoFactorChoiceEveryone": {
    message: "为所有用户强制启用 2FA",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that requires 2FA of everyone (Render's)",
  },
  "organizations.twoFactorEnforceTitle": {
    message: "强制启用两步验证",
    description:
      "Title and confirm button of the dialog before an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorEnforceBody": {
    message: "成员在启用两步验证之前，将无法访问你的组织及其资源。",
    description: "The enforce-2FA dialog's description (Render's)",
  },
  "organizations.twoFactorNeededTitle": {
    message: "你尚未启用两步验证",
    description:
      "Title of the dialog when an Owner without 2FA tries to require it (Render's)",
  },
  "organizations.twoFactorNeededBody": {
    message: "在为自己启用两步验证之前，你无法为组织强制启用两步验证。",
    description: "The 2FA-needed dialog's description (Render's)",
  },
  "organizations.twoFactorEnforcedToast": {
    message: "现已强制启用两步验证。",
    description: "Toast after an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorAllowedToast": {
    message: "现已允许不使用两步验证登录。",
    description: "Toast after an Owner stops requiring 2FA (Render's)",
  },
  "organizations.twoFactorError": {
    message: "我们无法更新你的组织的两步验证设置。要重试吗？",
    description:
      "The failure line of a 2FA change, under the section (Render's)",
  },
  "organizations.auditNoPermission": {
    message: "你没有执行此操作的权限。",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads in place of the CSV export (Render's text)",
  },
  "organizations.auditKeysTitle": {
    message: "审计日志 API 密钥",
    description:
      "Org Settings → Audit Logs: the API keys section heading (Render's)",
  },
  "organizations.auditKeysDescription": {
    message: "创建对此组织及其所有工作区的审计日志拥有只读权限的 API 密钥。",
    description:
      "Org Settings → Audit Logs: the API keys section description (Render's)",
  },
  "organizations.auditKeysCreate": {
    message: "创建 API 密钥",
    description:
      "Org Settings → Audit Logs: the button that opens the create dialog",
  },
  "organizations.auditKeysNoPermission": {
    message: "你没有管理此组织 API 密钥的权限。",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads under the disabled Create API key button (Render's text)",
  },
  "organizations.auditKeysLoading": {
    message: "正在加载 API 密钥…",
    description: "Org Settings → Audit Logs: while the org's API keys load",
  },
  "organizations.auditKeysLoadFailed": {
    message: "无法加载你的组织的 API 密钥。",
    description:
      "Org Settings → Audit Logs: the org's API keys could not be read",
  },
  "organizations.auditKeysRetry": {
    message: "重试",
    description:
      "Org Settings → Audit Logs: reload the org's API keys after a failure",
  },
  "organizations.auditKeysEmpty": {
    message: "没有已创建的 API 密钥。",
    description: "Org Settings → Audit Logs: the org has no API keys",
  },
  "organizations.auditKeysColName": {
    message: "名称",
    description: "Org API keys table: the key's name column",
  },
  "organizations.auditKeysColKey": {
    message: "密钥",
    description:
      "Org API keys table: the key's id column, shown truncated as Render's key prefix",
  },
  "organizations.auditKeysColCreated": {
    message: "创建时间",
    description: "Org API keys table: when the key was created",
  },
  "organizations.auditKeysColLastUsed": {
    message: "最近使用",
    description: "Org API keys table: when the key was last used",
  },
  "organizations.auditKeysNeverUsed": {
    message: "从未",
    description: "Org API keys table: a key that has not been used",
  },
  "organizations.auditKeysActions": {
    message: "{label} 的操作",
    description: "Accessible name of an org API key row's actions menu",
  },
  "organizations.auditKeysRevoke": {
    message: "撤销",
    description: "Org API key row menu: revoke the key",
  },
  "organizations.auditKeysRevokeTitle": {
    message: "撤销 API 密钥",
    description: "Org API key revoke confirmation: title",
  },
  "organizations.auditKeysRevokeBody": {
    message: "“{label}”将无法再访问你的组织的审计日志。",
    description:
      "Org API key revoke confirmation: what revoking does (Render's text)",
  },
  "organizations.auditKeysRevokeCancel": {
    message: "取消",
    description: "Org API key revoke confirmation: cancel",
  },
  "organizations.auditKeysRevokeConfirm": {
    message: "撤销 API 密钥",
    description: "Org API key revoke confirmation: confirm",
  },
  "organizations.auditKeysRevokeFailed": {
    message: "无法撤销你的 API 密钥，请重试。",
    description: "Org API key revoke failed",
  },
  "organizations.auditKeysCreateTitle": {
    message: "创建 API 密钥",
    description: "Org API key create dialog: title before the key exists",
  },
  "organizations.auditKeysCreatedTitle": {
    message: "API 密钥已创建",
    description: "Org API key create dialog: title once the key exists",
  },
  "organizations.auditKeysCreateHint": {
    message: "为你的 API 密钥取一个唯一的名称，例如“agent”或“laptop”。",
    description: "Org API key create dialog: the name hint (Render's text)",
  },
  "organizations.auditKeysNameLabel": {
    message: "API 密钥名称",
    description: "Org API key create dialog: the name field's label",
  },
  "organizations.auditKeysNamePlaceholder": {
    message: "名称",
    description: "Org API key create dialog: the name field's placeholder",
  },
  "organizations.auditKeysGenerate": {
    message: "生成 API 密钥",
    description: "Org API key create dialog: submit",
  },
  "organizations.auditKeysClose": {
    message: "关闭",
    description: "Org API key create dialog: close before a key exists",
  },
  "organizations.auditKeysDone": {
    message: "完成",
    description: "Org API key create dialog: close once the key is shown",
  },
  "organizations.auditKeysSaveNow": {
    message: "请立即保存此 API 密钥，之后将无法再次查看。",
    description:
      "Org API key create dialog: the key is shown only once (Render's text)",
  },
  "organizations.auditKeysKeyLabel": {
    message: "API 密钥",
    description: "Org API key create dialog: the label of the new key's field",
  },
  "organizations.auditKeysCopy": {
    message: "复制 API 密钥",
    description: "Org API key create dialog: copy the new key",
  },
  "organizations.auditKeysCopied": {
    message: "已复制",
    description: "Org API key create dialog: the key was copied",
  },
  "organizations.auditKeysCopyFailed": {
    message: "无法复制密钥。",
    description: "Org API key create dialog: copying the key failed",
  },
  "organizations.auditKeysCreateFailed": {
    message: "无法创建你的 API 密钥，请重试。",
    description: "Org API key create failed",
  },
  "organizations.auditKeysTooMany": {
    message: "你创建的密钥太多了，请稍后再试。",
    description: "Org API key create refused: too many keys (Render's text)",
  },
  "organizations.memberActions": {
    message: "{identity} 的操作",
    description: "Accessible name of an org member row's actions menu",
  },
  "organizations.viewDetails": {
    message: "查看详情",
    description: "Org member row menu: open the member's details",
  },
  "organizations.removeMemberItem": {
    message: "移除成员",
    description: "Org member row menu: remove the member from the org",
  },
  "organizations.membersTab": {
    message: "成员",
    description:
      "Org Members page: the tab listing the members (Render's words)",
  },
  "organizations.colInviteExpiry": {
    message: "邀请到期",
    description:
      "Org Pending invites table column: when the invite lapses, or lapsed (Render's words)",
  },
  "organizations.inviteActions": {
    message: "{email} 的操作",
    description: "Accessible name of an org pending invite row's actions menu",
  },
  "organizations.cancelInvite": {
    message: "取消邀请",
    description:
      "Org pending invite row menu item and the Cancel invite dialog's confirm button (Render's words)",
  },
  "organizations.cancelInviteTitle": {
    message: "取消邀请？",
    description: "Title of Render's dialog cancelling a pending org invite",
  },
  "organizations.cancelInviteBody": {
    message: "如果取消发送给 <b>{email}</b> 的邀请，对方将无法再加入你的组织。",
    description:
      "Cancel invite dialog body; <b> wraps the invitee's email (Render's words)",
  },
  "organizations.inviteCanceled": {
    message: "已取消发给 {email} 的邀请。",
    description: "Toast after cancelling an org invite (Render's words)",
  },
  "organizations.cancelInviteFailed": {
    message: "无法取消发给 {email} 的邀请。要重试吗？",
    description:
      "Cancel invite dialog: the cancellation failed with no stated reason (Render's words)",
  },
  "organizations.promoteItem": {
    message: "提升为所有者",
    description:
      "Org member row menu: make the member an Owner, after Render's dialog (Render's words)",
  },
  "organizations.demoteItem": {
    message: "取消所有者身份",
    description:
      "Org member row menu: make an Owner a Member, at once as on Render (Render's words)",
  },
  "organizations.makeGuestItem": {
    message: "设为访客",
    description:
      "Org member row menu: make a Member a Guest, who reaches a single workspace (bex's own item)",
  },
  "organizations.makeMemberItem": {
    message: "设为成员",
    description: "Org member row menu: make a Guest a Member (bex's own item)",
  },
  "organizations.promoteTitle": {
    message: "要提升此成员吗？",
    description: "Title of Render's dialog promoting an org member to Owner",
  },
  "organizations.promoteDescription": {
    message: "确认要提升 <who>{identity}</who>",
    description:
      "Promote dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.promoteBody": {
    message:
      "将 <b>{identity}</b> 提升为<b>所有者</b>后，对方将能访问组织的敏感信息。",
    description:
      "Promote dialog body; <b> wraps the member's email and the role (Render's words)",
  },
  "organizations.promoteConfirm": {
    message: "提升为所有者",
    description: "Promote dialog confirm button (Render's words)",
  },
  "organizations.promoted": {
    message: "已将 {identity} 提升为所有者。",
    description:
      "Toast after promoting an org member to Owner (Render's words)",
  },
  "organizations.promoteFailed": {
    message: "无法将 {identity} 提升为所有者。要重试吗？",
    description:
      "Toast when promoting an org member to Owner failed with no stated reason (Render's words)",
  },
  "organizations.demoted": {
    message: "已取消 {identity} 的所有者身份。",
    description: "Toast after demoting an org Owner to Member (Render's words)",
  },
  "organizations.demoteFailed": {
    message: "无法取消 {identity} 的所有者身份。要重试吗？",
    description:
      "Toast when demoting an org Owner failed with no stated reason (Render's words)",
  },
  "organizations.removeDescription": {
    message: "确认要移除 <who>{identity}</who>",
    description:
      "Remove member dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.removeBody": {
    message:
      "将 <b>{identity}</b> 移出组织后，对方也会被移出组织的所有工作区：",
    description:
      "Remove member dialog: over the org workspaces the member leaves; <b> wraps their email (Render's words)",
  },
  "organizations.detailsOwner": {
    message: "所有者",
    description: "Org member details: shown under an Org Owner's name",
  },
  "organizations.detailsWorkspaces": {
    message: "工作区",
    description: "Org member details: the member's workspaces section heading",
  },
  "organizations.detailsNoWorkspaces": {
    message: "没有工作区",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsNoWorkspacesBody": {
    message: "此成员尚未被邀请到任何工作区。",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsLoginStatus": {
    message: "登录与身份验证状态",
    description:
      "Org member details: the login methods and 2FA section heading (Render's)",
  },
  "organizations.detailsLoginStatusLoading": {
    message: "正在加载登录状态…",
    description: "Org member details: while the member's login status loads",
  },
  "organizations.loginMethodPassword": {
    message: "密码",
    description: "Org member details: the password login method",
  },
  "organizations.loginSignedIn": {
    message: "已登录",
    description:
      "Org member details: the member has signed in with this method",
  },
  "organizations.loginNotSignedIn": {
    message: "未登录",
    description:
      "Org member details: the member has not signed in with this method",
  },
  "organizations.loginTwoFactor": {
    message: "双因素身份验证",
    description: "Org member details: the 2FA row",
  },
  "organizations.loginTwoFactorEnabled": {
    message: "已启用",
    description: "Org member details: the member has 2FA",
  },
  "organizations.loginTwoFactorNotEnabled": {
    message: "未启用",
    description: "Org member details: the member has no 2FA",
  },
  "organizations.detailsClose": {
    message: "关闭",
    description: "Org member details: close the dialog",
  },
  "organizations.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "organizations.fieldEmailRequired": {
    message: "请输入邮箱地址",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "organizations.inviteSent": {
    message: "邀请已发出！",
    description: "Toast after every invite went out (Render's words)",
  },
  "organizations.inviteErrorTitle": {
    message: "发生错误。",
    description:
      "Title of the invite dialog's inline error alert (Render's words)",
  },
  "organizations.invitePartial": {
    message: "无法向以下地址发送邀请：{emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "organizations.inviteAlreadyMembers": {
    message: "这些用户已是你所在组织的成员。",
    description:
      "Org invite dialog: nothing went out because the addresses already belong to the org (Render's words)",
  },
  "organizations.inviteAlreadyInvited": {
    message: "这些用户已受邀加入你所在的组织。",
    description:
      "Org invite dialog: nothing went out; some addresses already hold a pending invite (Render's words)",
  },
};

export default zhOrganizations;
