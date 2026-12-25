import type { TranslationEntry } from "@/i18n";

const zh: Record<string, TranslationEntry> = {
  "connectedAgents.title": {
    message: "已连接的代理",
    description: "Connected Agents settings card title",
  },
  "connectedAgents.description": {
    message:
      "你已授权代表你行事的 OAuth 客户端。撤销后将立即使其访问令牌失效。2026 年 12 月 24 日或更早的授权可能不会显示在这里；「全部断开」会一并终止这些授权。",
    description:
      "Connected Agents settings card description. Hydra does not list some approvals from that date or earlier; Disconnect all is connectedAgents.disconnectAll",
  },
  "connectedAgents.colClient": {
    message: "客户端",
    description: "Connected Agents table column: client name",
  },
  "connectedAgents.colScopes": {
    message: "权限范围",
    description: "Connected Agents table column: granted scopes",
  },
  "connectedAgents.colGranted": {
    message: "授权时间",
    description: "Connected Agents table column: grant date",
  },
  "connectedAgents.emptyTitle": {
    message: "列表中没有代理",
    description:
      "Connected Agents empty state title: the list is empty, which does not mean nothing has access",
  },
  "connectedAgents.emptyBody": {
    message: "你授权的代理和应用会显示在这里。",
    description: "Connected Agents empty state body",
  },
  "connectedAgents.errorTitle": {
    message: "无法加载已连接的代理",
    description: "Connected Agents generic error state title",
  },
  "connectedAgents.errorBody": {
    message: "出了点问题，请稍后再试。",
    description: "Connected Agents generic error state body",
  },
  "connectedAgents.revoke": {
    message: "撤销",
    description: "Connected Agents row revoke confirmation button",
  },
  "connectedAgents.revokeNamed": {
    message: "撤销已连接的代理 {name}",
    description:
      "Connected Agents row revoke button aria-label identifying the client",
  },
  "connectedAgents.revokeConfirmTitle": {
    message: "撤销「{name}」的访问权限？",
    description: "Connected Agents revoke confirmation dialog title",
  },
  "connectedAgents.revokeConfirmBody": {
    message:
      "此操作将立即使该客户端持有的所有访问令牌失效。它需要重新获得授权才能再次代表你行事。",
    description: "Connected Agents revoke confirmation dialog body",
  },
  "connectedAgents.revokeCancel": {
    message: "取消",
    description: "Connected Agents revoke confirmation dialog cancel button",
  },
  "connectedAgents.revokeSuccess": {
    message: "已撤销「{name}」的访问权限",
    description: "Connected Agents revoke success toast",
  },
  "connectedAgents.revokeError": {
    message: "无法撤销「{name}」的访问权限",
    description: "Connected Agents revoke failure toast",
  },
  "connectedAgents.disconnectAll": {
    message: "全部断开",
    description:
      "Connected Agents button, and its confirmation button, that ends every OAuth client's access at once",
  },
  "connectedAgents.disconnectAllConfirmTitle": {
    message: "断开所有代理和应用？",
    description: "Connected Agents disconnect-all confirmation dialog title",
  },
  "connectedAgents.disconnectAllConfirmBody": {
    message:
      "你授权的所有代理和应用将立即失去对你账户的访问权限，包括未在此处列出的。你还会在所有设备上退出 bex CLI 以及 bex 桌面应用和移动应用。你的 API 密钥和浏览器会话不受影响。",
    description: "Connected Agents disconnect-all confirmation dialog body",
  },
  "connectedAgents.disconnectAllSuccess": {
    message: "已断开所有代理和应用",
    description: "Connected Agents disconnect-all success toast",
  },
  "connectedAgents.disconnectAllError": {
    message: "未能全部断开，请重试。",
    description: "Connected Agents disconnect-all failure toast",
  },
};

export default zh;
