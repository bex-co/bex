import type { TranslationEntry } from "@/i18n";

const zhApiKeys: Record<string, TranslationEntry> = {
  "apiKeys.title": {
    message: "API 密钥",
    description: "Settings API Keys section card title",
  },
  "apiKeys.description": {
    message:
      "API 密钥允许脚本和代理在创建者的角色权限范围内访问单个工作区。你可以跨工作区管理自己创建的密钥。管理员还可以查看和撤销当前工作区中所有成员的密钥。",
    description:
      "API Keys card description covering personal and workspace-admin access",
  },
  "apiKeys.cliGuide": {
    message: "设置 CLI。",
    description: "Link from the API Keys card to the bex CLI setup guide",
  },
  "apiKeys.scopeLabel": {
    message: "要显示的 API 密钥",
    description:
      "Accessible name of an Admin's switch between their own API keys and every member's (w9/m539)",
  },
  "apiKeys.scopeOwn": {
    message: "你的密钥",
    description: "API Keys switch option: the keys the caller created",
  },
  "apiKeys.scopeAll": {
    message: "所有成员的密钥",
    description:
      "API Keys switch option, an Admin's only: every member's keys in the workspace",
  },
  "apiKeys.colWorkspace": {
    message: "工作区",
    description: "API key's owning workspace table column",
  },
  "apiKeys.chooseWorkspace": {
    message: "为此密钥选择一个工作区。",
    description: "Instruction for the workspace step of API key creation",
  },
  "apiKeys.permissionsWorkspace": {
    message: "{workspace} 的权限",
    description: "Selected workspace at the permissions step",
  },
  "apiKeys.currentWorkspace": {
    message: "当前",
    description: "Label for the workspace selected in the dashboard",
  },
  "apiKeys.workspacesError": {
    message: "无法加载工作区。",
    description: "Workspace choices could not be loaded",
  },
  "apiKeys.loadingWorkspaces": {
    message: "正在加载工作区…",
    description: "Progress message while reading workspace choices",
  },
  "apiKeys.noWorkspaces": {
    message: "没有可用的工作区。",
    description: "Empty state in the API key creation workspace step",
  },
  "apiKeys.createContinue": {
    message: "继续",
    description: "Advance from the API key name to the workspace step",
  },
  "apiKeys.colName": {
    message: "名称",
    description: "API Keys table column header",
  },
  "apiKeys.colClientId": {
    message: "客户端 ID",
    description:
      "API Keys table column header: the key's id, which is also its OAuth2 client_id",
  },
  "apiKeys.colCreated": {
    message: "创建时间",
    description: "API Keys table column header",
  },
  "apiKeys.colCreatedBy": {
    message: "创建者",
    description:
      "API Keys table: read to screen readers before the creator of each key in an Admin's every-member view — who minted the key",
  },
  "apiKeys.colLastUsed": {
    message: "最近使用",
    description: "API Keys table column header: when the key was last used",
  },
  "apiKeys.neverUsed": {
    message: "从未使用",
    description: "API Keys last-used cell when the key has never been used",
  },
  "apiKeys.emptyTitle": {
    message: "暂无 API 密钥",
    description: "API Keys empty-state title",
  },
  "apiKeys.emptyBody": {
    message: "创建一个密钥以便脚本或智能体进行身份验证。",
    description: "API Keys empty-state body",
  },
  "apiKeys.forbiddenTitle": {
    message: "无权访问",
    description: "API Keys state when the caller lacks permission (403)",
  },
  "apiKeys.forbiddenBody": {
    message: "你没有权限管理此工作区的 API 密钥。",
    description: "API Keys forbidden-state body",
  },
  "apiKeys.errorTitle": {
    message: "无法加载 API 密钥",
    description: "API Keys generic error title",
  },
  "apiKeys.errorBody": {
    message: "出了点问题，请重试。",
    description: "API Keys generic error body",
  },
  "apiKeys.create": {
    message: "创建 API 密钥",
    description: "Button that opens the mint dialog",
  },
  "apiKeys.createTitle": {
    message: "创建 API 密钥",
    description: "Mint dialog title (name step)",
  },
  "apiKeys.createDescription": {
    message: "为这个密钥命名，方便以后识别。",
    description: "Mint dialog description (name step)",
  },
  "apiKeys.fieldName": {
    message: "名称",
    description: "Mint dialog name field label",
  },
  "apiKeys.fieldNamePlaceholder": {
    message: "例如 deploy-agent",
    description: "Mint dialog name field placeholder",
  },
  "apiKeys.createCancel": {
    message: "取消",
    description: "Mint dialog cancel button (name step)",
  },
  "apiKeys.createSubmit": {
    message: "生成 API 密钥",
    description: "Generate the API key from the final permissions step",
  },
  "apiKeys.createdTitle": {
    message: "API 密钥已创建",
    description: "Mint dialog title (key-shown step)",
  },
  "apiKeys.createdWarning": {
    message: "请立即复制此密钥，之后将无法再次查看。",
    description:
      "Mint dialog warning (key-shown step): the key is shown only once",
  },
  "apiKeys.fieldKey": {
    message: "API 密钥",
    description:
      "Mint dialog label for the key itself, the one string sent as Authorization: Bearer",
  },
  "apiKeys.copyKey": {
    message: "复制 API 密钥",
    description: "Copy button aria-label for the key",
  },
  "apiKeys.keyHelp": {
    message:
      "在每个请求中将它作为 Authorization: Bearer 发送。此密钥只能使用你为它选择的权限，绝不超出你在该工作区当前成员角色允许的范围，请像密码一样保管。",
    description:
      "Mint dialog copy under the key: how to send it, and that it uses only the chosen permissions, capped by the creator's current member role in this workspace (w9/m496)",
  },
  "apiKeys.curlTitle": {
    message: "示例请求",
    description:
      "Mint dialog label for the curl example that lists services with the key",
  },
  "apiKeys.copyCurl": {
    message: "复制示例请求",
    description: "Copy button aria-label for the curl example",
  },
  "apiKeys.oauthDetails": {
    message: "OAuth 客户端凭证",
    description:
      "Mint dialog title of the collapsed detail holding the client ID, the client secret and the optional token exchange",
  },
  "apiKeys.fieldClientId": {
    message: "客户端 ID",
    description:
      "Mint dialog label for the OAuth2 client_id, inside the OAuth client credentials detail",
  },
  "apiKeys.fieldSecret": {
    message: "客户端密钥",
    description:
      "Mint dialog label for the one-time client_secret, inside the OAuth client credentials detail",
  },
  "apiKeys.copyClientId": {
    message: "复制客户端 ID",
    description: "Copy button aria-label for the client_id",
  },
  "apiKeys.copyClientIdNamed": {
    message: "复制 {name} 的客户端 ID",
    description: "Copy button aria-label for one API client row's client_id",
  },
  "apiKeys.copySecret": {
    message: "复制客户端密钥",
    description: "Copy button aria-label for the client_secret",
  },
  "apiKeys.exchangeHelp": {
    message:
      "此密钥也可以作为 OAuth2 客户端使用。如果你更想使用短期令牌，可以在 {tokenEndpoint} 用客户端 ID 和客户端密钥换取访问令牌：\n\ngrant_type=client_credentials&client_id=…&client_secret=…\n\n请勿传 scope。用返回的 access_token 代替此密钥，作为 Authorization: Bearer 发送。",
    description:
      "Mint dialog copy inside the OAuth client credentials detail: the optional client_credentials exchange (token endpoint from config)",
  },
  "apiKeys.createdDone": {
    message: "完成",
    description: "Mint dialog close button (key-shown step)",
  },
  "apiKeys.copied": {
    message: "已复制到剪贴板",
    description:
      "Toast on a successful copy (the key, the example request, the client ID or the secret)",
  },
  "apiKeys.copyError": {
    message: "复制到剪贴板失败",
    description: "Toast on a failed copy",
  },
  "apiKeys.createSuccess": {
    message: "已创建 {name}",
    description: "Toast on a successful mint",
  },
  "apiKeys.createError": {
    message: "无法创建 {name}",
    description: "Toast on a failed mint",
  },
  "apiKeys.revoke": {
    message: "撤销",
    description: "Row action / confirmation button to revoke a key",
  },
  "apiKeys.revokeNamed": {
    message: "撤销 API 密钥 {name}",
    description: "Row revoke button aria-label identifying the API key",
  },
  "apiKeys.revokeConfirmTitle": {
    message: "撤销 {name}？",
    description: "Revoke-confirmation dialog title",
  },
  "apiKeys.revokeConfirmBody": {
    message: "任何使用此密钥进行身份验证的操作都会立即失效，且无法撤回此操作。",
    description: "Revoke-confirmation dialog body",
  },
  "apiKeys.revokeConfirmBodyOther": {
    message:
      "此密钥由 {creator} 创建。任何使用它进行身份验证的操作都会立即失效，且无法撤回此操作。",
    description:
      "Revoke-confirmation dialog body for another member's key in an Admin's every-member view; {creator} is who created it",
  },
  "apiKeys.revokeCancel": {
    message: "取消",
    description: "Revoke-confirmation dialog cancel button",
  },
  "apiKeys.revokeSuccess": {
    message: "已撤销 {name}",
    description: "Toast on a successful revoke",
  },
  "apiKeys.revokeError": {
    message: "无法撤销 {name}",
    description: "Toast on a failed revoke",
  },
  "apiKeys.colPermissions": {
    message: "权限",
    description: "API Keys table column header: what each key may do (w9/m496)",
  },
  "apiKeys.permSummaryAll": {
    message: "全部",
    description:
      "Key row permissions summary: the key has every permission its creator's member role allows (Render's All)",
  },
  "apiKeys.permSummaryReadOnly": {
    message: "只读",
    description:
      "Key row permissions summary: every permission the key has is at Read, so it can change nothing",
  },
  "apiKeys.permSummaryNone": {
    message: "无权限",
    description:
      "Key row permissions summary: the key has no permissions (Clear all)",
  },
  "apiKeys.permSummaryCustom": {
    message: "自定义",
    description:
      "Key row permissions summary: the key has a chosen set of permissions; followed by their count",
  },
  "apiKeys.editPermissionsNamed": {
    message: "更改 {name} 的权限",
    description:
      "Gear button aria-label on a key row; opens the permissions editor",
  },
  "apiKeys.editPermissionsTitle": {
    message: "编辑权限",
    description: "Permissions editor dialog title",
  },
  "apiKeys.editPermissionsDescription": {
    message:
      "更改 {name} 可以使用的权限，然后点击“保存更改”。新权限会立即生效。",
    description:
      "Permissions editor dialog description; {name} is the key's name",
  },
  "apiKeys.editPermissionsCancel": {
    message: "取消",
    description: "Permissions editor dialog cancel button",
  },
  "apiKeys.editPermissionsSave": {
    message: "保存更改",
    description: "Permissions editor dialog save button (Render's words)",
  },
  "apiKeys.permissionsSaved": {
    message: "已更新 {name} 的权限",
    description: "Toast after a key's permissions are saved",
  },
  "apiKeys.permissionsSaveError": {
    message: "无法更新 {name} 的权限",
    description:
      "Toast when saving a key's permissions fails (the server's reason is shown instead when it gives one)",
  },
  "apiKeys.permIntro": {
    message: "选择此 API 密钥可以使用的权限。",
    description:
      "Permission picker heading in the create dialog and the permissions editor (Render's words)",
  },
  "apiKeys.permPresetAll": {
    message: "全部",
    description:
      "Picker preset button: grant every permission the member role allows (Render's All)",
  },
  "apiKeys.permPresetReadOnly": {
    message: "只读",
    description:
      "Picker preset button: grant Read on every permission that offers it (Render's Read only)",
  },
  "apiKeys.permPresetClear": {
    message: "全部清除",
    description:
      "Picker preset button: remove every permission from the key (Render's Clear all)",
  },
  "apiKeys.permAllHelp": {
    message:
      "“全部”会授予创建者成员角色允许的每一项权限，覆盖所有资源，并在该角色变化时随之变化。",
    description: "Picker note while the All preset is selected: what All means",
  },
  "apiKeys.permNoneHelp": {
    message: "未选择任何权限。此密钥只能识别自身。",
    description: "Picker note when every permission is None (Clear all)",
  },
  "apiKeys.permAreaToggle": {
    message: "授予 {area} 权限",
    description:
      "Switch aria-label on one area of the picker; {area} is Render's area name, e.g. Services (kept in English)",
  },
  "apiKeys.permLevelNone": {
    message: "无",
    description: "Picker option on a permission: the key gets none of it",
  },
  "apiKeys.permLevelGrants": {
    message: "{level} 授予：",
    description:
      "Picker label over the actions a permission's chosen level grants; {level} is Render's level name, e.g. Read & write (kept in English)",
  },
  "apiKeys.permRequiresRole.viewer": {
    message: "{level} 需要查看者角色。",
    description:
      "Reason beside a level the viewer's role cannot grant; {level} is Render's level name (kept in English); the lowest role that can is Viewer",
  },
  "apiKeys.permRequiresRole.contributor": {
    message: "{level} 需要贡献者角色。",
    description:
      "Reason beside a level the viewer's role cannot grant; {level} is Render's level name (kept in English); the lowest role that can is Contributor",
  },
  "apiKeys.permRequiresRole.developer": {
    message: "{level} 需要开发者角色。",
    description:
      "Reason beside a level the viewer's role cannot grant; {level} is Render's level name (kept in English); the lowest role that can is Developer",
  },
  "apiKeys.permRequiresRole.admin": {
    message: "{level} 需要管理员角色。",
    description:
      "Reason beside a level the viewer's role cannot grant; {level} is Render's level name (kept in English); the lowest role that can is Admin",
  },
  "apiKeys.permRequiresHigherRole": {
    message: "{level} 需要更高的成员角色。",
    description:
      "Reason beside a level the viewer's role cannot grant, when bex-api names a role the dashboard does not know",
  },
  "apiKeys.permCatalogLoading": {
    message: "正在加载权限…",
    description:
      "Accessible name of the picker while its permission list loads",
  },
  "apiKeys.permCatalogError": {
    message: "无法加载权限列表。",
    description:
      "Error shown beside Try again when the permission list cannot load",
  },
  "apiKeys.permSummaryCount_other": {
    message: "{count} 项权限",
    description:
      "Key row permissions summary beside Custom: how many permissions the key has",
  },
};

export default zhApiKeys;
