import type { TranslationEntry } from "@/i18n";

const zhNotifications: Record<string, TranslationEntry> = {
  "notifications.pageDescription": {
    message:
      "选择哪些事件通知你，以及通过哪里：邮件、bex 移动应用或这个浏览器。",
    description: "Notifications page header description",
  },
  "notifications.emailTitle": {
    message: "邮件",
    description:
      "Notifications page: email preferences card title and section link",
  },
  "notifications.sectionNavigation": {
    message: "通知设置分区",
    description: "Accessible name of the Notifications page section navigation",
  },
  "notifications.title": {
    message: "通知",
    description: "Settings Notifications section card title",
  },
  "notifications.description": {
    message:
      "当你的某个服务部署失败，以及运行时出现故障时通过邮件通知你。这些是你的个人偏好设置——工作区内每位成员都可独立设置自己的通知偏好。",
    description: "Settings Notifications section card description",
  },
  "notifications.deployFailed": {
    message: "故障",
    description: "Toggle label",
  },
  "notifications.deployFailedHint": {
    message:
      "部署失败、服务变为不健康、定时任务运行失败、镜像拉取失败或 Blueprint 同步失败时通过邮件通知我。",
    description: "Toggle hint",
  },
  "notifications.errorTitle": {
    message: "无法加载通知设置",
    description: "Generic error title",
  },
  "notifications.errorBody": {
    message: "出现问题，请重试。",
    description: "Generic error body",
  },
  "notifications.updateError": {
    message: "无法保存你的偏好设置",
    description: "Toast on a failed update",
  },
  "notifications.pushTitle": {
    message: "移动推送",
    description: "Push settings card title",
  },
  "notifications.bexExtension": {
    message: "bex 扩展",
    description: "Native extension badge",
  },
  "notifications.pushDescription": {
    message:
      "管理 bex 移动端提醒、紧急程度、投递时段和服务例外；不会更改上方的邮件偏好。",
    description: "Push settings description",
  },
  "notifications.pushEnabled": {
    message: "启用移动推送",
    description: "Push enabled toggle",
  },
  "notifications.pushEnabledHint": {
    message: "向你已注册的 bex 移动设备发送提醒。",
    description: "Push enabled hint",
  },
  "notifications.pushUnavailable": {
    message: "此 bex 服务器尚未配置推送投递",
    description: "Disabled server status",
  },
  "notifications.pushUnavailableHint": {
    message:
      "你仍可预先保存策略，但在运维人员配置推送服务之前，已注册设备不会收到通知。",
    description: "Disabled server status hint",
  },
  "notifications.webPushTitle": {
    message: "浏览器通知",
    description: "Web push settings card title",
  },
  "notifications.webPushDescription": {
    message:
      "在此浏览器接收相同提醒。事件筛选与免打扰时段沿用「移动推送」中的策略，没有第二套策略。",
    description: "Web push settings description",
  },
  "notifications.webPushUnsupported": {
    message: "此浏览器不支持网页推送。",
    description: "Unsupported browser",
  },
  "notifications.webPushUnconfigured": {
    message: "此 bex 服务器尚未启用浏览器推送。",
    description: "Server VAPID unset",
  },
  "notifications.webPushDenied": {
    message: "此站点的通知已被阻止。请在浏览器设置中允许后重试。",
    description: "Permission denied",
  },
  "notifications.webPushError": {
    message: "无法更新浏览器通知，请重试。",
    description: "Subscribe error",
  },
  "notifications.webPushResumeRefused": {
    message: "登录后，浏览器通知未能重新开启。",
    description:
      "Toast after sign-in when the browser wants a click to turn alerts back on; its button is webPushEnable",
  },
  "notifications.webPushOn": {
    message: "此浏览器会收到此工作区的提醒。",
    description: "Subscribed state",
  },
  "notifications.webPushOff": {
    message: "此浏览器不会收到此工作区的提醒。",
    description: "Unsubscribed state",
  },
  "notifications.webPushEnable": {
    message: "在此浏览器启用",
    description: "Subscribe button",
  },
  "notifications.webPushDisable": {
    message: "在此浏览器停用",
    description: "Unsubscribe button",
  },
  "notifications.pushEvents": {
    message: "事件筛选",
    description: "Push event section",
  },
  "notifications.pushEventsHint": {
    message: "只有选中、且不低于最低紧急程度的事件类型会生成推送通知。",
    description: "Push event hint",
  },
  "notifications.pushEventNotSentYet": {
    message: "暂未发送：目前没有任何功能会发送此事件。",
    description:
      "Under a push event that no part of bex emits yet (it is reserved for an upcoming feature); selecting it is kept but has no effect",
  },
  "notifications.pushEventNotSentYetShort": {
    message: "暂未发送",
    description:
      "Compact form of the not-sent-yet note, under a push event in a per-service override's event grid",
  },
  "notifications.pushEventFiltered": {
    message: "最低紧急程度为{minimum}时不会推送。",
    description:
      "Under a selected push event whose urgency is below the minimum ({minimum} = urgency name)",
  },
  "notifications.pushFilteredTitle": {
    message: "部分选中的事件不会推送",
    description:
      "Heading of the save-area summary listing selected push events the minimum urgency drops",
  },
  "notifications.pushFilteredEvent": {
    message: "{event}为{urgency}级，最低紧急程度为{minimum}时不会推送。",
    description:
      "One summary line ({event} = event name, {urgency} = its urgency, {minimum} = the minimum urgency)",
  },
  "notifications.pushFilteredServiceEvent": {
    message:
      "{service}：{event}为{urgency}级，该服务的最低紧急程度为{minimum}时不会推送。",
    description:
      "One summary line for a service override ({service} = service name; others as pushFilteredEvent)",
  },
  "notifications.pushOverrideFiltered_other": {
    message: "该服务最低紧急程度为{minimum}时，{count} 个选中的事件不会推送。",
    description:
      "Under a service override whose own policy drops selected events ({minimum} = urgency name)",
  },
  "notifications.pushEventDeployFailed": {
    message: "部署失败",
    description: "Push event",
  },
  "notifications.pushEventServerFailed": {
    message: "服务崩溃",
    description: "Push event",
  },
  "notifications.pushEventCronFailed": {
    message: "定时任务失败",
    description: "Push event",
  },
  "notifications.pushEventDeployStarted": {
    message: "部署开始",
    description: "Push event",
  },
  "notifications.pushEventDeploySucceeded": {
    message: "部署成功",
    description: "Push event",
  },
  "notifications.pushEventServerAvailable": {
    message: "服务恢复正常",
    description: "Push event",
  },
  "notifications.pushEventServiceSuspended": {
    message: "服务已暂停",
    description: "Push event",
  },
  "notifications.pushEventServiceResumed": {
    message: "服务已恢复运行",
    description: "Push event",
  },
  "notifications.pushEventAgentNeedsDecision": {
    message: "智能体需要决策",
    description: "Push event",
  },
  "notifications.pushEventAgentPrReady": {
    message: "智能体 PR 已就绪",
    description: "Push event",
  },
  "notifications.pushEventAgentFailed": {
    message: "智能体会话失败",
    description: "Push event",
  },
  "notifications.pushEventAgentAutomationPaused": {
    message: "自动化已暂停",
    description: "Push event: the platform paused an agent automation",
  },
  "notifications.pushEventPostgresUnavailable": {
    message: "数据库不可用",
    description: "Push event",
  },
  "notifications.pushEventPostgresAvailable": {
    message: "数据库已恢复",
    description: "Push event",
  },
  "notifications.pushEventKeyValueUnhealthy": {
    message: "Key Value 异常",
    description: "Push event",
  },
  "notifications.pushEventKeyValueAvailable": {
    message: "Key Value 已恢复",
    description: "Push event",
  },
  "notifications.pushEventPostgresBackupFailed": {
    message: "数据库备份失败",
    description: "Push event",
  },
  "notifications.pushEventPostgresRestoreFailed": {
    message: "数据库恢复失败",
    description: "Push event",
  },
  "notifications.pushEventPostgresUpgradeFailed": {
    message: "数据库升级失败",
    description: "Push event",
  },
  "notifications.pushMinimumUrgency": {
    message: "最低紧急程度",
    description: "Urgency field",
  },
  "notifications.pushUrgencyRoutine": {
    message: "常规",
    description: "Urgency option",
  },
  "notifications.pushUrgencyImportant": {
    message: "重要",
    description: "Urgency option",
  },
  "notifications.pushUrgencyCritical": {
    message: "紧急",
    description: "Urgency option",
  },
  "notifications.pushTimezone": {
    message: "IANA 时区",
    description: "Timezone field",
  },
  "notifications.pushTimezonePlaceholder": {
    message: "Asia/Shanghai",
    description: "Timezone placeholder",
  },
  "notifications.pushMaxDeferral": {
    message: "最长延迟（小时）",
    description: "Deferral field",
  },
  "notifications.pushWorkingHours": {
    message: "工作时段",
    description: "Working hours heading",
  },
  "notifications.pushWorkingHoursHint": {
    message: "设置后，非紧急提醒会等待到这些时段。",
    description: "Working hours hint",
  },
  "notifications.pushQuietHours": {
    message: "免打扰时段",
    description: "Quiet hours heading",
  },
  "notifications.pushQuietHoursHint": {
    message: "免打扰时段内会延迟非紧急提醒。",
    description: "Quiet hours hint",
  },
  "notifications.weekdayMonday": { message: "周一", description: "Weekday" },
  "notifications.weekdayTuesday": { message: "周二", description: "Weekday" },
  "notifications.weekdayWednesday": { message: "周三", description: "Weekday" },
  "notifications.weekdayThursday": { message: "周四", description: "Weekday" },
  "notifications.weekdayFriday": { message: "周五", description: "Weekday" },
  "notifications.weekdaySaturday": { message: "周六", description: "Weekday" },
  "notifications.weekdaySunday": { message: "周日", description: "Weekday" },
  "notifications.pushRangeStart": {
    message: "开始时间",
    description: "Accessible label",
  },
  "notifications.pushRangeEnd": {
    message: "结束时间",
    description: "Accessible label",
  },
  "notifications.pushRemoveRange": {
    message: "删除时段",
    description: "Accessible label",
  },
  "notifications.pushAddRange": {
    message: "添加时段",
    description: "Add range",
  },
  "notifications.pushOverrides": {
    message: "按服务覆盖",
    description: "Overrides heading",
  },
  "notifications.pushOverridesHint": {
    message: "未设置的字段继承上方配置；明确的空事件列表会静音该服务。",
    description: "Override semantics",
  },
  "notifications.pushRemoveOverride": {
    message: "删除服务覆盖",
    description: "Accessible label",
  },
  "notifications.pushOverrideEnabled": {
    message: "投递",
    description: "Override field",
  },
  "notifications.pushInherit": {
    message: "继承",
    description: "Override option",
  },
  "notifications.pushOn": { message: "开启", description: "Override option" },
  "notifications.pushOff": { message: "关闭", description: "Override option" },
  "notifications.pushExactEvents": {
    message: "使用精确事件列表覆盖",
    description: "Exact events toggle",
  },
  "notifications.pushAddOverride": {
    message: "添加服务覆盖…",
    description: "Add override",
  },
  "notifications.pushSave": {
    message: "保存推送设置",
    description: "Save button",
  },
  "notifications.pushUnsaved": {
    message: "有未保存的更改",
    description:
      "Hint beside Save push settings while the push form differs from the saved settings (w4/435)",
  },
  "notifications.pushDiscardTitle": {
    message: "放弃推送设置的更改？",
    description:
      "Navigation guard title when the push form has unsaved changes (w4/435)",
  },
  "notifications.pushDiscardBody": {
    message: "这些更改尚未保存，离开后将会丢失。",
    description: "Navigation guard explanation for unsaved push settings",
  },
  "notifications.pushKeepEditing": {
    message: "继续编辑",
    description: "Cancel the navigation and stay on the push form",
  },
  "notifications.pushDiscard": {
    message: "放弃并离开",
    description: "Confirm leaving and dropping unsaved push settings",
  },
  "notifications.pushSaved": {
    message: "推送设置已保存",
    description: "Success toast",
  },
  "notifications.pushUpdateError": {
    message: "无法保存推送设置",
    description: "Failure toast",
  },
  "notifications.pushErrorTitle": {
    message: "无法加载推送设置",
    description: "Load error",
  },
  "notifications.pushInvalidTimezone": {
    message: "请输入有效的 IANA 时区，例如 Asia/Shanghai。",
    description: "Validation",
  },
  "notifications.pushInvalidDeferral": {
    message: "最长延迟必须介于 0.5 和 168 小时之间。",
    description: "Validation",
  },
  "notifications.pushInvalidEvents": {
    message: "事件筛选包含不支持的值。",
    description: "Validation",
  },
  "notifications.pushInvalidUrgency": {
    message: "请选择有效的紧急程度。",
    description: "Validation",
  },
  "notifications.pushInvalidRange": {
    message: "每个时段都需要星期、有效的开始和结束时间，且两者不能相同。",
    description: "Validation",
  },
  "notifications.pushTooManyRules": {
    message: "时段或服务覆盖规则过多。",
    description: "Validation",
  },
  "notifications.pushInvalidService": {
    message: "服务覆盖必须唯一且引用有效服务。",
    description: "Validation",
  },
  "notifications.pushEmptyOverride": {
    message: "每个服务覆盖都必须更改投递、紧急程度或事件。",
    description: "Validation",
  },
  "notifications.workspaceTitle": {
    message: "通知",
    description:
      "Workspace Settings → Notifications card title (the workspace notification policy)",
  },
  "notifications.workspaceDescription": {
    message: "适用于所有服务的默认设置。服务可在其设置中覆盖。",
    description: "Workspace Settings → Notifications card description",
  },
  "notifications.workspaceReadOnly": {
    message: "只有工作区管理员可以修改这些默认设置。",
    description: "Workspace notification policy: read-only note for non-admins",
  },
  "notifications.workspaceEmailLabel": {
    message: "邮件通知",
    description: "Workspace notification policy: email destination switch",
  },
  "notifications.workspaceEmailHint": {
    message: "关闭后不发送任何通知邮件，无论服务如何设置。",
    description: "Workspace notification policy: email destination hint",
  },
  "notifications.slackLabel": {
    message: "Slack",
    description: "Workspace notification policy: Slack destination row title",
  },
  "notifications.slackHint": {
    message: "将此工作区的通知发布到 Slack 频道。",
    description:
      "Workspace notification policy: Slack destination hint before it is connected",
  },
  "notifications.slackConnectedHint": {
    message: "正在发布到 {team} 的 #{channel}。",
    description:
      "Workspace notification policy: Slack destination hint once connected; {team} is the Slack workspace and {channel} the channel without #",
  },
  "notifications.slackBrokenHint": {
    message:
      "Slack 拒绝了发往 {team} 的 #{channel} 的最近一条消息。请重新连接以恢复。",
    description:
      "Workspace notification policy: Slack destination hint when Slack refused a post; {team} and {channel} as above",
  },
  "notifications.slackConnect": {
    message: "连接 Slack",
    description: "Workspace notification policy: Connect Slack button",
  },
  "notifications.slackReconnect": {
    message: "重新连接",
    description: "Workspace notification policy: Reconnect Slack button",
  },
  "notifications.slackDisconnect": {
    message: "断开连接",
    description:
      "Workspace notification policy: Disconnect Slack button and confirm label",
  },
  "notifications.slackDisconnectTitle": {
    message: "断开 Slack？",
    description:
      "Workspace notification policy: Disconnect Slack confirm title",
  },
  "notifications.slackDisconnectBody": {
    message: "通知将不再发布到 #{channel}，bex 会删除已保存的 Webhook。",
    description:
      "Workspace notification policy: Disconnect Slack confirm body; {channel} is the channel without #",
  },
  "notifications.slackDisconnectCancel": {
    message: "取消",
    description:
      "Workspace notification policy: Disconnect Slack confirm cancel",
  },
  "notifications.slackDisconnected": {
    message: "已断开 Slack",
    description: "Workspace notification policy: Slack disconnected toast",
  },
  "notifications.slackConnectFailed": {
    message: "无法开始 Slack 连接，请重试。",
    description: "Workspace notification policy: Slack connect failed alert",
  },
  "notifications.slackDisconnectFailed": {
    message: "无法断开 Slack，请重试。",
    description: "Workspace notification policy: Slack disconnect failed alert",
  },
  "notifications.slackResultConnected": {
    message: "Slack 已连接。",
    description:
      "Workspace notification policy: shown after Slack's callback succeeded",
  },
  "notifications.slackResultDismiss": {
    message: "关闭",
    description:
      "Workspace notification policy: dismiss the Slack callback result",
  },
  "notifications.slackErrorRestart": {
    message:
      "此 Slack 链接已过期、已被使用或由其他用户发起。请从“连接 Slack”重新开始。",
    description:
      "Workspace notification policy: Slack callback state expired, replayed or another user's",
  },
  "notifications.slackErrorNotAdmin": {
    message: "只有工作区管理员可以连接 Slack。",
    description: "Workspace notification policy: Slack callback by a non-admin",
  },
  "notifications.slackErrorLoginRequired": {
    message:
      "请使用此工作区允许的登录方式重新登录 bex，然后从“连接 Slack”重新开始。",
    description:
      "Workspace notification policy: Slack callback refused because the browser's sign-in is missing or no longer one the workspace allows",
  },
  "notifications.slackErrorDeclined": {
    message: "Slack 未完成授权。",
    description:
      "Workspace notification policy: Slack did not complete the authorization",
  },
  "notifications.slackErrorFailed": {
    message: "无法连接 Slack，请重试。",
    description:
      "Workspace notification policy: Slack callback failed for another reason",
  },
  "notifications.workspaceLevelLabel": {
    message: "默认服务通知",
    description: "Workspace notification policy: level radio group label",
  },
  "notifications.workspaceLevelHint": {
    message: "使用工作区默认设置的服务发送的通知。",
    description: "Workspace notification policy: level radio group hint",
  },
  "notifications.levelAll": {
    message: "所有通知",
    description: "Notification level: every notification",
  },
  "notifications.levelAllHint": {
    message: "失败通知，以及部署开始、部署上线和恢复。",
    description: "Notification level hint: all",
  },
  "notifications.levelFailure": {
    message: "仅失败通知",
    description: "Notification level: failures only (Render's default)",
  },
  "notifications.levelFailureHint": {
    message: "部署失败、服务不健康、定时任务运行失败、磁盘将满。",
    description: "Notification level hint: failure",
  },
  "notifications.levelNone": {
    message: "无",
    description: "Notification level: nothing",
  },
  "notifications.levelNoneHint": {
    message: "不为这些服务发送任何通知。",
    description: "Notification level hint: none",
  },
  "notifications.workspaceSave": {
    message: "保存",
    description: "Workspace notification policy: save button",
  },
  "notifications.workspaceSaved": {
    message: "通知默认设置已保存",
    description: "Workspace notification policy: success toast",
  },
  "notifications.workspaceSaveFailed": {
    message: "无法保存通知默认设置，请重试。",
    description: "Workspace notification policy: save error",
  },
  "notifications.workspaceLoadFailed": {
    message: "无法加载工作区通知默认设置。",
    description: "Workspace notification policy: load error",
  },
  "notifications.workspaceRetry": {
    message: "重试",
    description: "Workspace notification policy: retry button",
  },
  "notifications.overridesTitle": {
    message: "通知覆盖",
    description:
      "Workspace notifications: overrides list title (Render's label)",
  },
  "notifications.overridesDescription": {
    message: "通知设置与工作区默认值不同的服务。",
    description: "Workspace notifications: overrides list description",
  },
  "notifications.overridesEmpty": {
    message: "没有服务覆盖工作区默认设置。",
    description: "Workspace notifications: no overrides",
  },
  "notifications.overridesError": {
    message: "无法加载覆盖默认设置的服务。",
    description: "Workspace notifications: overrides failed to load",
  },
};

export default zhNotifications;
