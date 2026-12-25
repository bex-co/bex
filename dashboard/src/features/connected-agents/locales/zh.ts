const zh: Record<string, string> = {
  "connectedAgents.title": "已连接的代理",
  "connectedAgents.description":
    "你已授权代表你行事的 OAuth 客户端。撤销后将立即使其访问令牌失效。2026 年 12 月 24 日或更早的授权可能不会显示在这里；「全部断开」会一并终止这些授权。",
  "connectedAgents.colClient": "客户端",
  "connectedAgents.colScopes": "权限范围",
  "connectedAgents.colGranted": "授权时间",
  "connectedAgents.emptyTitle": "列表中没有代理",
  "connectedAgents.emptyBody": "你授权的代理和应用会显示在这里。",
  "connectedAgents.errorTitle": "无法加载已连接的代理",
  "connectedAgents.errorBody": "出了点问题，请稍后再试。",
  "connectedAgents.revoke": "撤销",
  "connectedAgents.revokeNamed": "撤销已连接的代理 {name}",
  "connectedAgents.revokeConfirmTitle": "撤销「{name}」的访问权限？",
  "connectedAgents.revokeConfirmBody":
    "此操作将立即使该客户端持有的所有访问令牌失效。它需要重新获得授权才能再次代表你行事。",
  "connectedAgents.revokeCancel": "取消",
  "connectedAgents.revokeSuccess": "已撤销「{name}」的访问权限",
  "connectedAgents.revokeError": "无法撤销「{name}」的访问权限",
  "connectedAgents.disconnectAll": "全部断开",
  "connectedAgents.disconnectAllConfirmTitle": "断开所有代理和应用？",
  "connectedAgents.disconnectAllConfirmBody":
    "你授权的所有代理和应用将立即失去对你账户的访问权限，包括未在此处列出的。你还会在所有设备上退出 bex CLI 以及 bex 桌面应用和移动应用。你的 API 密钥和浏览器会话不受影响。",
  "connectedAgents.disconnectAllSuccess": "已断开所有代理和应用",
  "connectedAgents.disconnectAllError": "未能全部断开，请重试。",
};

export default zh;
