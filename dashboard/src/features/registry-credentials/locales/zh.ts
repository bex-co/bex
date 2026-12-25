const zhRegistryCredentials: Record<string, string> = {
  "registryCredentials.title": "镜像仓库凭据",
  "registryCredentials.description":
    "私有外部镜像仓库（Docker Hub、GHCR、GitLab Container Registry、ECR 等）的凭据，使已有镜像的服务可以从中拉取镜像。",
  "registryCredentials.colName": "名称",
  "registryCredentials.rowCount_other": "共 {count} 行",
  "registryCredentials.colCreatedBy": "创建者",
  "registryCredentials.colCreated": "创建时间",
  "registryCredentials.colRegistry": "镜像仓库",
  "registryCredentials.colUpdated": "更新时间",
  "registryCredentials.actions": "{name} 的操作",
  "registryCredentials.remove": "移除",
  "registryCredentials.removeTitle": "移除凭据",
  "registryCredentials.removeBody": "确定要从镜像仓库凭据中移除 {name} 吗？",
  "registryCredentials.removeWarning":
    "你将无法再用它访问私有镜像。此操作无法撤销。",
  "registryCredentials.removeConfirm": "移除凭据",
  "registryCredentials.removeSuccess": "已成功移除 {name}",
  "registryCredentials.removeError": "无法移除 {name}",
  "registryCredentials.replaceTitle": "替换并移除凭据",
  "registryCredentials.replaceBody_other":
    "有 {count} 个服务正在使用此凭据。请先将这些服务切换到替换凭据。",
  "registryCredentials.replaceChoice": "替换凭据",
  "registryCredentials.replaceSelect": "选择凭据",
  "registryCredentials.replaceNew": "添加新凭据",
  "registryCredentials.replaceValidate": "验证替换凭据",
  "registryCredentials.replaceConfirm": "替换并移除",
  "registryCredentials.replaceInvalidServices":
    "替换凭据无法拉取以下服务的镜像：{services}。",
  "registryCredentials.replaceError": "无法替换镜像仓库凭据。",
  "registryCredentials.replaceLoadError": "无法查询使用此凭据的服务。",
  "registryCredentials.replaceRetry": "重试",
  "registryCredentials.replaceChange": "更改替换凭据",
  "registryCredentials.replaceSuccess_other":
    "已移除 {name} 并更新 {count} 个服务。",
  "registryCredentials.emptyTitle": "暂无镜像仓库凭据",
  "registryCredentials.emptyBody":
    "添加凭据后，服务即可从私有镜像仓库拉取镜像。",
  "registryCredentials.forbiddenTitle": "无权限",
  "registryCredentials.forbiddenBody": "你没有权限管理此工作区的镜像仓库凭据。",
  "registryCredentials.errorTitle": "无法加载镜像仓库凭据",
  "registryCredentials.errorBody": "出了点问题，请重试。",
  "registryCredentials.create": "添加凭据",
  "registryCredentials.createTitle": "添加凭据",
  "registryCredentials.createDescription": "了解如何存储外部{link}。",
  "registryCredentials.fieldUsername": "用户名",
  "registryCredentials.fieldAuthToken": "个人访问令牌",
  "registryCredentials.usernameControl": "不能包含控制字符",
  "registryCredentials.usernameTooLong": "最多 253 字节",
  "registryCredentials.authTokenTooLong": "最多 64 KiB",
  "registryCredentials.fieldName": "名称",
  "registryCredentials.createCancel": "取消",
  "registryCredentials.createSubmit": "添加凭据",
  "registryCredentials.createSuccess": "已添加 {host} 的凭据",
  "registryCredentials.createError": "无法添加镜像仓库凭据",
  "registryCredentials.edit": "编辑",
  "registryCredentials.editTitle": "编辑镜像仓库凭据",
  "registryCredentials.editDescription":
    "重命名凭据、修改用户名或轮换令牌。镜像仓库不可更改。",
  "registryCredentials.editSubmit": "保存更改",
  "registryCredentials.fieldAuthTokenKeep": "留空以保留当前令牌",
  "registryCredentials.fieldAuthTokenKeepHint":
    "存储的令牌不会显示。仅在需要轮换时输入新值。",
  "registryCredentials.updateSuccess": "镜像仓库凭据已更新。",
  "registryCredentials.updateError": "无法更新镜像仓库凭据。",
  "registryCredentials.createDescriptionLink": "镜像仓库凭据",
  "registryCredentials.fieldNamePlaceholder": "我的凭据",
  "registryCredentials.fieldRegistry": "镜像仓库",
  "registryCredentials.fieldRegistryPlaceholder": "选择镜像仓库",
  "registryCredentials.fieldAuthTokenOrPassword": "个人访问令牌或密码",
  "registryCredentials.helpGithub":
    "你需要在 {link} {path} 中创建一个具有 {permission} 权限的个人访问令牌。",
  "registryCredentials.helpGitlab":
    "你需要在 {link} 中前往 {path}，创建一个具有 {permission} 权限的个人访问令牌。",
  "registryCredentials.helpDocker":
    "输入你的 Docker Hub 用户名和密码，或前往 {link} {path} 创建一个具有 {permission} 访问权限的访问令牌来代替密码。",
  "registryCredentials.helpGoogle":
    "你需要在 {link} 中创建一个具有 {permission} 权限的服务账号。",
  "registryCredentials.helpEcr":
    "用户名是拥有该 ECR 仓库的 AWS 账号 ID。个人访问令牌是运行 {command} 命令的输出。详情请参阅{link}。",
  "registryCredentials.helpEcrLink": "AWS 文档",
  "registryCredentials.fieldRegistryImmutable": "镜像仓库创建后不可更改。",
};

export default zhRegistryCredentials;
