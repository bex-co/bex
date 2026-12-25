const zhGit: Record<string, string> = {
  "git.title": "连接 GitHub",
  "git.description":
    "连接 GitHub 账户以部署私有仓库，并为每个已授权仓库启用零配置的推送即部署。",
  "git.connectedBadge": "已连接",
  "git.disconnectedBody":
    "连接本工作区用于部署的 GitHub 账户和组织。你将被重定向到 GitHub。",
  "git.connectButton": "连接 GitHub 账户",
  "git.connectAnotherButton": "连接另一个账户",
  "git.installAnotherButton": "安装到其他 GitHub 账户",
  "git.connectedAs": "已连接账户",
  "git.manageAccess": "在 GitHub 上管理仓库访问",
  "git.disconnectButton": "断开连接",
  "git.disconnectConfirmTitle": "断开 GitHub 连接？",
  "git.disconnectConfirmBody":
    "在你重新连接之前，私有仓库部署和自动推送部署将停止。GitHub 上的应用安装仍会保留，直到你在那里移除它。",
  "git.cancel": "取消",
  "git.unavailableTitle": "GitHub 集成未配置",
  "git.unavailableBody":
    "此 bex 部署未设置 GitHub App。请让平台管理员配置 BEX_GITHUB_APP_ID、BEX_GITHUB_APP_PRIVATE_KEY 和 BEX_GITHUB_APP_SLUG。",
  "git.errorTitle": "无法加载 GitHub 连接",
  "git.errorBody": "出了点问题。请稍后重试。",
  "git.connectError": "无法开始 GitHub 连接。",
  "git.callbackErrorTitle": "GitHub 连接未完成",
  "git.callbackErrorExpired":
    "此连接请求已过期。请选择“连接 GitHub 账户”重试。",
  "git.callbackErrorExpiredInstalled":
    "GitHub 已安装该应用，但此连接请求在关联完成前已过期。请选择“连接 GitHub 账户”并选择该账户以完成连接。",
  "git.callbackErrorInvalid":
    "无法验证此连接请求。请选择“连接 GitHub 账户”重试。",
  "git.callbackErrorLoginRequired":
    "请使用此工作区允许的登录方式重新登录 bex，然后选择“连接 GitHub 账户”重试。",
  "git.callbackErrorMissing":
    "此 GitHub 安装尚未连接到任何工作区。对于已安装该应用的账户，GitHub 无法完成安装流程。请选择“连接 GitHub 账户”，然后选择该账户。",
  "git.callbackErrorNoClaimable":
    "未找到你管理的 GitHub 账户。请确认授权了正确的 GitHub 用户，或先在该账户上安装 bex GitHub App。",
  "git.callbackErrorAmbiguous":
    "找到了多个你管理的 GitHub 账户，但未能记录你的选择。请选择“连接 GitHub 账户”重新开始。",
  "git.claimSelectionTitle": "选择要连接的 GitHub 账户",
  "git.claimSelectionBody":
    "以下 GitHub 账户已安装 bex GitHub App，且由你管理。请选择一个连接到当前工作区，或在其他账户上安装该应用。",
  "git.claimSelectionEmpty":
    "你管理的 GitHub 账户都尚未安装 bex GitHub App。请先在某个账户上安装，再进行连接。",
  "git.claimSelectionGoneTitle": "此选择已过期",
  "git.claimSelectionGoneBody": "请选择“连接 GitHub 账户”重新开始。",
  "git.selectClaimError": "无法连接该 GitHub 账户。",
  "git.claimConnectedToast": "{account} 已连接到当前工作区。",
  "git.callbackErrorGeneric":
    "GitHub 无法完成连接。请选择“连接 GitHub 账户”重试。",
  "git.callbackErrorInstallRequested":
    "你安装 bex GitHub App 的请求已发送给该组织的所有者。待其中一位批准后，请重新连接。",
  "git.disconnectSuccess": "已断开 GitHub 连接。",
  "git.disconnectError": "无法断开 GitHub 连接。",
  "git.credentialsTrigger": "凭据（{count}）",
  "git.credentialsMenuLabel": "凭据",
  "git.credentialsAccountsHeading": "账户与组织",
  "git.repoCount_other": "{count} 个仓库",
  "git.openInGitHub": "在 GitHub 中打开",
  "git.configureInGitHub": "在 GitHub 中配置",
  "git.disconnectAccount": "断开 {account}",
  "git.branchNotFound": "在此仓库中找不到该分支。请选择其他分支。",
  "git.branchLookupFailed": "无法检查该分支。请重试。",
};

export default zhGit;
