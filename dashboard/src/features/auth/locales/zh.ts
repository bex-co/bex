import type { TranslationEntry } from "@/i18n";

const zhAuth: Record<string, TranslationEntry> = {
  "auth.loginTitle": {
    message: "欢迎回来",
    description: "Login page hero title",
  },
  "auth.loginSubtitle": {
    message: "登录你的账户",
    description: "Login page hero subtitle",
  },
  "auth.registerTitle": {
    message: "创建你的账户",
    description: "Registration page hero title",
  },
  "auth.registerSubtitle": {
    message: "输入你的信息以开始使用",
    description: "Registration page hero subtitle",
  },
  "auth.forgotPasswordTitle": {
    message: "重置你的密码",
    description: "Forgot-password page hero title",
  },
  "auth.forgotPasswordSubtitle": {
    message: "输入账户邮箱以获取一次性访问代码",
    description: "Forgot-password page hero subtitle",
  },
  "auth.resetPasswordTitle": {
    message: "设置新密码",
    description:
      "Document title for the post-recovery reset-password landing page (renders the settings flow's password field)",
  },
  "auth.registerResetPassword": {
    message: "重置或设置密码",
    description:
      "Sign-up, after the message that the email already has an account: link to forgot-password",
  },
  "auth.verificationTitle": {
    message: "验证你的邮箱",
    description: "Verification page hero title",
  },
  "auth.verificationSubtitle": {
    message: "输入与你的账户关联的邮箱地址以继续",
    description:
      "Verification page hero subtitle (email-first Ory step; code arrives after)",
  },
  "auth.verificationRequiredSubtitle": {
    message: "验证你的邮箱地址后即可继续使用 bex",
    description:
      "Verification page hero subtitle for a signed-in session whose email is not verified yet (ADR075 D8 verification wall)",
  },
  "auth.verificationWrongAccount": {
    message: "不是你的账户？",
    description:
      "Verification wall: lead-in before the sign-out link, shown only to a signed-in session",
  },
  "auth.verificationSignOut": {
    message: "退出登录",
    description:
      "Verification wall: sign-out link, shown only to a signed-in session",
  },
  "auth.settingsTitle": {
    message: "设置",
    description: "Account settings page heading",
  },
  "auth.settingsSubtitle": {
    message: "管理你的身份、集成、访问权限和安全设置。",
    description: "Account settings page subheading",
  },
  "auth.settingsNavigation": {
    message: "设置分区",
    description: "Accessible label for the settings page section navigation",
  },
  "auth.accountSection": {
    message: "账户",
    description: "Settings page account section heading and navigation label",
  },
  "auth.accountSectionSubtitle": {
    message: "更新你的资料、密码和双重身份验证设置。",
    description: "Settings page account section description",
  },
  "auth.appearanceSection": {
    message: "外观",
    description:
      "Account settings (w3/m528): Render's Appearance section heading and its rail link; a log explorer's Options > Theme Settings opens it",
  },
  "auth.appearanceSectionSubtitle": {
    message: "选择控制台的外观。你的选择会保存在你的账户中。",
    description: "Account settings (w3/m528): Appearance section description",
  },
  "auth.dashboardTheme": {
    message: "控制台主题",
    description:
      "Account settings > Appearance (w3/m528, w3/m531): Render's Dashboard Theme setting, saved on the account; its row label and the select's accessible name",
  },
  "auth.dashboardThemeSystem": {
    message: "跟随系统（默认）",
    description:
      "Account settings > Appearance (w3/m528): the System theme option, marked as the default as Render marks it",
  },
  "auth.logExplorerTheme": {
    message: "日志浏览器主题",
    description:
      "Account settings > Appearance (w3/m531): Render's Log Explorer Theme setting, its row label and the select's accessible name",
  },
  "auth.logExplorerThemeMatch": {
    message: "与控制台一致（默认）",
    description:
      "Account settings > Appearance (w3/m531): the Log Explorer Theme option that follows the dashboard's theme, marked as the default as Render marks it",
  },
  "auth.highContrastMode": {
    message: "高对比度模式",
    description:
      "Account settings > Appearance (w3/m531): Render's High Contrast Mode setting, its row label and the switch's accessible name",
  },
  "auth.highContrastModeDescription": {
    message: "让可交互的元素更醒目。",
    description:
      "Account settings > Appearance (w3/m531): High Contrast Mode's description, Render's words",
  },
  "auth.highContrastEnabled": {
    message: "已开启",
    description:
      "Account settings > Appearance (w3/m531): the text beside High Contrast Mode's switch while it is on",
  },
  "auth.highContrastDisabled": {
    message: "已关闭",
    description:
      "Account settings > Appearance (w3/m531): the text beside High Contrast Mode's switch while it is off",
  },
  "auth.appearanceEdit": {
    message: "编辑",
    description:
      "Account settings > Appearance (w3/097): the ghost button under Dashboard Theme's and Log Explorer Theme's selects that opens the row for editing, Render's words",
  },
  "auth.appearanceCancel": {
    message: "取消",
    description:
      "Account settings > Appearance (w3/097): the button that ends a theme row's edit unsaved and puts the saved theme back, Render's words",
  },
  "auth.appearanceSaveChanges": {
    message: "保存更改",
    description:
      "Account settings > Appearance (w3/097): the button that writes a theme row's choice to the account, Render's words",
  },
  "auth.appearanceSaving": {
    message: "正在保存",
    description:
      "Account settings > Appearance (w3/097): the save button's text while the account is answering, Render's words",
  },
  "auth.integrationsSection": {
    message: "集成",
    description:
      "Settings page integrations section heading and navigation label",
  },
  "auth.integrationsSectionSubtitle": {
    message: "连接源代码管理。",
    description: "Settings page integrations section description",
  },
  "auth.accessSection": {
    message: "访问凭据",
    description: "Settings page access section heading and navigation label",
  },
  "auth.accessSectionSubtitle": {
    message: "管理编程访问和 SSH 身份。",
    description: "Settings page access section description",
  },
  "auth.securityComplianceSection": {
    message: "安全",
    description:
      "Settings page section heading grouping the account's security cards",
  },
  "auth.securityComplianceSectionSubtitle": {
    message: "账户安全控制：已连接的代理和活动会话。",
    description: "Settings page Security & Compliance section description",
  },
  "auth.dangerZoneSection": {
    message: "危险操作",
    description: "Account settings destructive-actions section",
  },
  "auth.dangerZoneSectionSubtitle": {
    message: "永久删除你的账户并撤销所有访问权限。",
    description: "Account deletion section description",
  },
  "auth.deleteAccountTitle": {
    message: "删除账户",
    description: "Account deletion card title",
  },
  "auth.deleteAccountDescription": {
    message:
      "此操作会永久删除你的身份、凭据和仅有你一名成员的工作区。共享工作区仍可由其他管理员使用。",
    description: "Account deletion consequences",
  },
  "auth.deleteAccountWillDelete": {
    message: "以下工作区将被删除",
    description: "Account deletion preview heading for sole-member workspaces",
  },
  "auth.deleteAccountWillLeave": {
    message: "你将离开以下工作区",
    description: "Account deletion preview heading for shared workspaces",
  },
  "auth.deleteAccountBlockedTitle": {
    message: "请先解决工作区管理权",
    description: "Account deletion blocker heading",
  },
  "auth.deleteAccountBlockedDescription": {
    message:
      "以下工作区有其他成员，但没有其他管理员。请先将其他成员提升为管理员、移除其他成员，或删除该工作区。",
    description: "Actionable account deletion blocker guidance",
  },
  "auth.deleteAccountBlockedAction": {
    message: "打开设置",
    description: "Link to resolve an account deletion workspace blocker",
  },
  "auth.deleteAccountConfirmLabel": {
    message: "请在下方输入 {phrase} 以确认。",
    description: "Exact account deletion confirmation prompt",
  },
  "auth.deleteAccountSubmit": {
    message: "删除我的账户",
    description: "Account deletion submit button",
  },
  "auth.deleteAccountErrorTitle": {
    message: "无法开始删除账户",
    description: "Account deletion mutation error heading",
  },
  "auth.deleteAccountError": {
    message: "无法开始删除账户，请重试。",
    description: "Generic account deletion mutation error",
  },
  "auth.deleteAccountPreviewErrorTitle": {
    message: "无法加载删除预览",
    description: "Account deletion preview error heading",
  },
  "auth.deleteAccountPreviewError": {
    message: "无法安全确定工作区的处理方式。尚未删除任何内容。",
    description: "Account deletion preview failure explanation",
  },
  "auth.deleteAccountRetry": {
    message: "重试",
    description: "Account deletion preview retry button",
  },
  "auth.errorTitle": {
    message: "出错了",
    description:
      "Title of /auth/error, where Kratos sends a self-service error (w5/161)",
  },
  "auth.errorSubtitle": {
    message: "我们未能完成这一步。",
    description: "Subtitle of /auth/error",
  },
  "auth.errorGeneric": {
    message: "该登录步骤已过期或无法完成。请从登录页面重新开始。",
    description:
      "/auth/error body when Kratos's error has no readable reason or the id is unknown",
  },
  "auth.errorBackToSignIn": {
    message: "返回登录",
    description: "/auth/error button to the sign-in page",
  },
  "auth.errorFlowExpired": {
    message: "该登录步骤耗时过长，已过期。请从登录页面重新开始。",
    description: "/auth/error message for Kratos self_service_flow_expired",
  },
  "auth.errorCsrf": {
    message:
      "浏览器安全校验不匹配——通常是因为打开了另一个标签页或清除了 Cookie。请从登录页面重新开始。",
    description: "/auth/error message for Kratos security_csrf_violation",
  },
  "auth.errorIdentityMismatch": {
    message:
      "该步骤属于另一个账户，而非当前登录的账户。请先退出登录，再重新开始。",
    description: "/auth/error message for Kratos security_identity_mismatch",
  },
  "auth.errorReturnToForbidden": {
    message: "登录后要返回的地址不被允许。",
    description:
      "/auth/error message for Kratos self_service_flow_return_to_forbidden",
  },
  "auth.accountDeletedTitle": {
    message: "账户删除已开始",
    description: "Accepted account deletion terminal page title",
  },
  "auth.accountDeletedSubtitle": {
    message: "你已安全退出登录。",
    description: "Accepted account deletion terminal page subtitle",
  },
  "auth.accountDeletedStatus": {
    message: "正在删除你的工作区和凭据。你可以关闭此页面，无需执行其他操作。",
    description: "Accepted account deletion background completion status",
  },
  "auth.accountDeletedHome": {
    message: "返回 bex",
    description: "Accepted account deletion terminal page home link",
  },
  "auth.loggingOutTitle": {
    message: "正在退出登录…",
    description: "Logout page heading while the logout request is in flight",
  },
  "auth.loggingOutSubtitle": {
    message: "正在结束你的会话，请稍候。",
    description: "Logout page subtext while the logout request is in flight",
  },
  "auth.loggedOutTitle": {
    message: "已退出登录",
    description: "Logout page heading once logout has completed",
  },
  "auth.loggedOutSubtitle": {
    message: "正在跳转到登录页…",
    description: "Logout page subtext once logout has completed",
  },
  "auth.logoutFailedTitle": {
    message: "退出登录失败",
    description: "Logout page heading when the provider logout request failed",
  },
  "auth.logoutFailedSubtitle": {
    message: "无法结束你的会话，你可能仍处于登录状态，请重试。",
    description: "Logout page subtext when the provider logout request failed",
  },
  "auth.logoutRetry": {
    message: "重试",
    description: "Logout page retry button after a failed sign-out",
  },
  "auth.logoutConfirmTitle": {
    message: "退出登录？",
    description:
      "Logout page heading on the confirmation screen (codex #12 CSRF logout fix)",
  },
  "auth.logoutConfirmSubtitle": {
    message: "确定要结束当前会话吗？",
    description: "Logout page subtext on the confirmation screen",
  },
  "auth.logoutConfirm": {
    message: "退出登录",
    description: "Logout page confirm button that triggers the actual logout",
  },
  "auth.logoutCancel": {
    message: "取消",
    description: "Logout page cancel button that returns to the dashboard",
  },
  "auth.logoutTitle": {
    message: "退出登录",
    description: "Logout page document title",
  },
  "auth.featureSecureTitle": {
    message: "默认安全",
    description: "Auth hero feature bullet title",
  },
  "auth.featureSecureDescription": {
    message:
      "会话由 Ory Kratos 管理——这是经过实战检验的身份基础设施，而非自研的认证系统。",
    description: "Auth hero feature bullet description",
  },
  "auth.featureDashboardTitle": {
    message: "一个仪表盘管理所有服务",
    description: "Auth hero feature bullet title",
  },
  "auth.featureDashboardDescription": {
    message: "在一个地方部署、监控和管理运行在 bex 上的所有内容。",
    description: "Auth hero feature bullet description",
  },
  "auth.featureOpenSourceTitle": {
    message: "开放构建",
    description: "Auth hero feature bullet title",
  },
  "auth.featureOpenSourceDescription": {
    message: "bex 是开源的 Render 替代方案。",
    description: "Auth hero feature bullet description",
  },
  "auth.consentTitle": {
    message: "授权访问",
    description: "OAuth2 consent page hero title",
  },
  "auth.consentSubtitle": {
    message: "{client} 请求代表你在 bex 中执行操作。",
    description: "OAuth2 consent page hero subtitle, names the OAuth client",
  },
  "auth.consentUnverifiedClient": {
    message: "未经验证的第三方应用",
    description:
      "Warning label for an OAuth client whose self-provided branding is not trusted",
  },
  "auth.consentClientId": {
    message: "客户端 ID",
    description: "Label for the immutable OAuth client identifier",
  },
  "auth.consentRedirectOrigin": {
    message: "授权码接收地址",
    description: "Label for the origin that will receive the OAuth code",
  },
  "auth.consentNoRedirectOrigin": {
    message: "无重定向（设备流程）",
    description: "Shown when an OAuth device flow has no redirect origin",
  },
  "auth.consentScopesTitle": {
    message: "它请求的权限",
    description: "Heading above the list of requested OAuth scopes",
  },
  "auth.consentScopeOpenid": {
    message: "确认你的身份",
    description: "Human description of the openid scope",
  },
  "auth.consentScopeOfflineAccess": {
    message: "保持连接而无需再次询问（刷新令牌）",
    description: "Human description of the offline_access scope",
  },
  "auth.consentScopeProfile": {
    message: "读取你的基本资料",
    description: "Human description of the profile scope",
  },
  "auth.consentScopeEmail": {
    message: "读取你的邮箱地址",
    description: "Human description of the email scope",
  },
  "auth.consentScopeRead": {
    message: "读取普通工作区资源（服务、日志、指标）",
    description: "Human description of the bex.read OAuth capability",
  },
  "auth.consentScopeWrite": {
    message: "更改工作区资源（部署、重启、创建、删除、账单）",
    description: "Human description of the bex.write OAuth capability",
  },
  "auth.consentScopeSensitive": {
    message: "读取密钥与连接字符串（环境变量、数据库 URL、文件）",
    description: "Human description of the bex.sensitive OAuth capability",
  },
  "auth.consentScopeCloudAgents": {
    message:
      "代表你运行云端编码代理（启动会消耗算力与模型额度的任务，并可推送分支）",
    description: "Human description of the bex.cloud_agents OAuth capability",
  },
  "auth.consentScopeApiCompat": {
    message: "完整控制面访问（平台客户端兼容别名）",
    description: "Human description of the bex.api compatibility scope",
  },
  "auth.consentAudienceTitle": {
    message: "令牌的适用范围",
    description: "Heading above the requested access-token audience",
  },
  "auth.consentRememberHint": {
    message: "同意后将记住一小时——此后该 agent 会再次询问。",
    description: "Consent page footnote about the remember window",
  },
  "auth.consentApprove": {
    message: "同意",
    description: "OAuth2 consent page approve button",
  },
  "auth.consentDeny": {
    message: "拒绝",
    description: "OAuth2 consent page deny button",
  },
  "auth.consentFailed": {
    message: "操作未能完成，请重试。",
    description: "Consent page error banner after a failed accept/reject",
  },
  "auth.consentExpiredTitle": {
    message: "授权已失效",
    description: "Consent page heading when there is no live consent request",
  },
  "auth.consentExpiredSubtitle": {
    message: "请从引导你到这里的应用重新发起连接。",
    description:
      "Consent page subtext when there is no live consent request to decide",
  },
  "auth.consentInvalidRequestTitle": {
    message: "授权请求无效",
    description:
      "Consent page heading when the requesting client's authorization request fails a protocol check (PKCE or scope)",
  },
  "auth.consentPkceRequiredSubtitle": {
    message: "此应用的请求缺少必要的安全参数。请联系该应用的开发者。",
    description:
      "Consent page subtext when the authorization request lacks PKCE with S256",
  },
  "auth.consentScopeRequiredSubtitle": {
    message:
      "此应用请求了 API 访问权限，但未指定所需的具体权限。它必须请求以下至少一项：{scopes}。",
    description:
      "Consent page subtext when an audience request lacks a granular capability scope (round-14 #1); {scopes} is the comma-separated list of accepted capability scopes",
  },
  "auth.consentUnavailableTitle": {
    message: "授权暂不可用",
    description:
      "Consent page heading when the authorization provider is unreachable, misconfigured, or a headless accept failed",
  },
  "auth.consentUnavailableSubtitle": {
    message: "这通常很快就能恢复——请稍后重试。",
    description:
      "Consent page subtext when the authorization provider is unreachable, misconfigured, or a headless accept failed",
  },
  "auth.consentWrongUserTitle": {
    message: "登录账户不匹配",
    description:
      "Consent page heading when the browser's session belongs to a different account than the one that started this authorization",
  },
  "auth.consentWrongUserSubtitle": {
    message: "此浏览器的会话所属账户与发起此授权的账户不同。请退出登录后重试。",
    description:
      "Consent page subtext when the browser's session belongs to a different account than the one that started this authorization",
  },
  "auth.deviceSuccessTitle": {
    message: "设备已连接",
    description: "Device authorization success page title",
  },
  "auth.deviceTitle": {
    message: "连接设备",
    description: "Device verification route document title",
  },
  "auth.deviceConfirmSubtitle": {
    message: "一台你正在登录的设备正在请求访问你的账户。",
    description: "Device confirm page hero subtitle",
  },
  "auth.deviceConfirmHeading": {
    message: "授权此设备",
    description: "Device confirm page card heading",
  },
  "auth.deviceConfirmDescription": {
    message: "请确认下方代码与你的设备上显示的一致：",
    description: "Device confirm page card description above the code",
  },
  "auth.deviceConfirmHint": {
    message: "仅当你本人发起此登录时才应授权。",
    description:
      "Device confirm page footnote warning against unsolicited requests",
  },
  "auth.deviceConfirmCancel": {
    message: "取消",
    description: "Device confirm page cancel button",
  },
  "auth.deviceConfirmAuthorize": {
    message: "授权设备",
    description: "Device confirm page authorize/submit button",
  },
  "auth.deviceExpiredTitle": {
    message: "设备代码已过期",
    description:
      "Device confirm page heading when there is no live device request",
  },
  "auth.deviceExpiredSubtitle": {
    message: "此页面需要设备代码，或该代码已过期。请在你的设备上重新发起登录。",
    description:
      "Device confirm page subtext when there is no live device request to confirm",
  },
  "auth.deviceUnavailableTitle": {
    message: "设备授权暂不可用",
    description:
      "Device confirm page heading when the authorization provider is unreachable or misconfigured",
  },
  "auth.deviceUnavailableSubtitle": {
    message: "这通常很快就能恢复——请稍后重试。",
    description:
      "Device confirm page subtext when the authorization provider is unreachable or misconfigured",
  },
  "auth.deviceRefusedTitle": {
    message: "授权被拒绝",
    description:
      "Device confirm page heading when the device request names a client bex did not expect",
  },
  "auth.deviceRefusedSubtitle": {
    message: "此设备请求无法验证。请在你的设备上重新发起登录。",
    description:
      "Device confirm page subtext when the device request names a client bex did not expect",
  },
  "auth.deviceSuccessSubtitle": {
    message: "浏览器授权已完成。",
    description: "Device authorization success page subtitle",
  },
  "auth.deviceSuccessHint": {
    message: "请返回你正在登录的应用继续。",
    description: "Device authorization success page hint",
  },
  "auth.deviceSuccessWaiting": {
    message: "正在等待浏览器授权…",
    description:
      "Device success page terminal replica: the CLI line shown while it polls for tokens",
  },
  "auth.deviceSuccessDone": {
    message: "授权完成，你已登录。",
    description:
      "Device success page terminal replica: the CLI success line (rendered after a ✓ glyph)",
  },
  "auth.deviceSuccessClose": {
    message: "你可以关闭此标签页。",
    description:
      "Device success page: follow-up sentence after the return-to-terminal hint",
  },
  "auth.deviceSuccessDashboard": {
    message: "打开仪表盘",
    description:
      "Device success page: quiet link to the dashboard home for users staying in the browser",
  },
  "auth.profileEmailLabel": {
    message: "邮箱",
    description:
      "Account settings profile form: the email field label (the identity schema title stays as Kratos uses it)",
  },
  "auth.profileEmailPlaceholder": {
    message: "输入你的邮箱",
    description: "Account settings profile form: the email field placeholder",
  },
  "auth.profileNameLabel": {
    message: "名称",
    description:
      "Account settings profile form: the name field label (the identity schema title stays as Kratos uses it)",
  },
  "auth.profileNamePlaceholder": {
    message: "输入你的名称",
    description: "Account settings profile form: the name field placeholder",
  },
  "auth.inputPlaceholder": {
    message: "输入你的{placeholder}",
    description:
      "Auth forms: the placeholder of a field with no wording of its own, e.g. the password; {placeholder} is the field's label",
  },
  "auth.showPassword": {
    message: "显示密码",
    description:
      "Accessible name of the password field toggle while the password is hidden",
  },
  "auth.hidePassword": {
    message: "隐藏密码",
    description:
      "Accessible name of the password field toggle while the password is shown",
  },
  "auth.ssoMoreOptions": {
    message: "更多选项",
    description:
      "Login and sign-up: reveals the GitLab and Bitbucket sign-in buttons, as Render's More options does",
  },
  "auth.ssoContinueWith": {
    message: "或通过以下方式继续",
    description:
      "Login and sign-up: the divider between the email form and the social sign-in buttons below it, as Render's Or continue with",
  },
  "auth.emailChangeOff": {
    message: "目前无法更改邮箱地址。",
    description:
      "Account settings: the line under the read-only email field, and the refusal of a request to change it (Kratos message 4100001)",
  },
  "auth.settingsGuardUnlinkRefused": {
    message:
      "你属于要求使用 Google 登录的工作区，因此无法断开你的 Google 账号。请先离开这些工作区：{workspaces}。",
    description:
      "Account settings refusal of disconnecting the Google account, or an unlink that does not name its provider (Kratos message 4100002), while the member belongs to a workspace that requires Google login; {workspaces} is the list of those workspaces (w7/m465, w7/085)",
  },
  "auth.settingsGuardLinkUnverified": {
    message: "请先验证你的邮箱地址，再关联其他登录方式。",
    description:
      "Account settings refusal of linking GitHub, Google or another sign-in provider while the account's email address is unverified (Kratos message 4100004)",
  },
  "auth.providerEmailUnverified": {
    message:
      "该账户的邮箱地址尚未验证。请在提供商处验证后重试，或使用邮箱地址注册。",
    description:
      "Sign-up through GitHub or another provider whose account email is not verified there (bex message 4100007)",
  },
  "auth.submitThrottled": {
    message: "尝试次数过多。请几分钟后再试。",
    description:
      "Sign-in, sign-up, recovery and verification: the form's message when the edge refuses a submit past its per-client budget (Traefik's 429, bex message 4100003), as Render's \"Too many attempts. Please try again in a few minutes.\" (w7/m1091)",
  },
  "auth.accountTwoFactorRequiredTitle": {
    message: "必须启用双重身份验证",
    description: "Account settings heading for a two-factor requirement",
  },
  "auth.accountTwoFactorRequiredBody": {
    message: "启用双重身份验证后，才能访问要求此验证的团队：{teams}。",
    description:
      "Account settings warning for an unenrolled member. {teams} lists requiring teams.",
  },
  "auth.accountTwoFactorSetup": {
    message: "设置双重身份验证",
    description: "Account settings action that jumps to two-factor enrollment",
  },
};

export default zhAuth;
