import type { TranslationEntry } from "@/i18n";

const zhObservability: Record<string, TranslationEntry> = {
  "observability.pageTitle": {
    message: "可观测性",
    description: "Integrations > Observability page title and sidebar label",
  },
  "observability.title": {
    message: "日志流",
    description: "Log Streams section card title",
  },
  "observability.description": {
    message:
      "将你的 bex 服务日志转发到第三方日志提供商。这些设置适用于所有服务。",
    description: "Log Streams card description",
  },
  "observability.learnMore": {
    message: "了解更多。",
    description: "Link text after the Log Streams description",
  },
  "observability.defaultLabel": {
    message: "默认目标",
    description: "Row label of the workspace's default log destination",
  },
  "observability.defaultHelp": {
    message: "工作区中的服务默认会将日志转发到此目标。你可以按服务覆盖。",
    description: "Help under the default destination label",
  },
  "observability.setDefault": {
    message: "设置默认",
    description: "Button that sets the default log destination",
  },
  "observability.manage": {
    message: "管理日志流",
    description: "aria-label of the default destination's overflow menu",
  },
  "observability.edit": {
    message: "编辑日志流",
    description: "Overflow menu item that edits the default log stream",
  },
  "observability.delete": {
    message: "删除日志流",
    description: "Overflow menu item that deletes the default log stream",
  },
  "observability.adminOnly": {
    message: "需要管理员权限",
    description: "Tooltip on a log stream control a non-admin cannot use",
  },
  "observability.overridesLabel": {
    message: "覆盖",
    description: "Row label of the per-service overrides",
  },
  "observability.overridesHelp": {
    message: "这些服务已配置日志流覆盖。",
    description: "Help under the Overrides label",
  },
  "observability.overridesEmpty": {
    message: "没有服务覆盖默认设置。",
    description: "Shown when no service overrides the default",
  },
  "observability.overridesNeedPro": {
    message: "覆盖服务的日志流需要 Pro 或更高级别的工作区。",
    description:
      "Shown to a Hobby workspace in place of the Add override button",
  },
  "observability.addOverride": {
    message: "添加覆盖",
    description: "Button that adds a per-service log stream override",
  },
  "observability.searchOverrides": {
    message: "搜索覆盖",
    description: "Placeholder and label of the overrides search field",
  },
  "observability.colService": {
    message: "服务",
    description: "Overrides table column header",
  },
  "observability.colEndpoint": {
    message: "日志端点",
    description: "Overrides table column header and default card label",
  },
  "observability.colActions": {
    message: "操作",
    description: "Screen-reader header of the overrides table's actions column",
  },
  "observability.excluded": {
    message: "已排除",
    description: "Badge on an override that forwards none of a service's logs",
  },
  "observability.rowActions": {
    message: "{name} 的操作",
    description:
      "aria-label of an override row's overflow menu; {name} is the service",
  },
  "observability.editOverride": {
    message: "编辑覆盖",
    description: "Overflow menu item that edits an override",
  },
  "observability.resetToDefault": {
    message: "重置为默认",
    description: "Overflow menu item that removes an override",
  },
  "observability.tokenNone": {
    message: "无",
    description: "Default card's token line when none is stored",
  },
  "observability.fieldTokenShort": {
    message: "令牌",
    description: "Default card's token label",
  },
  "observability.errorTitle": {
    message: "无法加载日志流",
    description: "Log Streams load failure title",
  },
  "observability.errorBody": {
    message: "请稍后重试。",
    description: "Log Streams load failure body",
  },
  "observability.forbiddenTitle": {
    message: "你无权查看日志流",
    description: "Log Streams forbidden title",
  },
  "observability.forbiddenBody": {
    message: "请向工作区管理员申请访问权限。",
    description: "Log Streams forbidden body",
  },
  "observability.deleteTitle": {
    message: "删除日志流",
    description: "Delete default log stream dialog title",
  },
  "observability.deleteBody": {
    message:
      "除非服务覆盖了默认设置,否则服务将停止向 {endpoint} 转发日志。此操作无法撤销。",
    description:
      "Delete default log stream dialog body; {endpoint} is the destination",
  },
  "observability.deleteConfirm": {
    message: "删除日志流",
    description: "Delete default log stream confirm button",
  },
  "observability.resetTitle": {
    message: "重置为默认日志流",
    description: "Reset override dialog title",
  },
  "observability.resetBody": {
    message: "{name} 将把日志转发到工作区默认目标 {endpoint}。",
    description:
      "Reset override dialog body; {name} is the service, {endpoint} the default destination",
  },
  "observability.resetBodyNoDefault": {
    message: "由于工作区没有默认目标,{name} 将不再转发日志。",
    description:
      "Reset override dialog body when the workspace has no default; {name} is the service",
  },
  "observability.resetConfirm": {
    message: "确认并重置",
    description: "Reset override confirm button",
  },
  "observability.addTitle": {
    message: "添加日志流",
    description: "Add Log Stream dialog title",
  },
  "observability.editTitle": {
    message: "编辑日志流",
    description: "Edit Log Stream dialog title",
  },
  "observability.dialogDescription": {
    message:
      "syslog 端点(HOST:PORT)通过 TLS 加密的 TCP 接收 RFC 5424 日志。Datadog 和 Loggly 的 HTTPS 端点通过 HTTPS 接收 JSON。",
    description: "Add Log Stream dialog description",
  },
  "observability.fieldEndpoint": {
    message: "日志端点",
    description: "Log endpoint field label",
  },
  "observability.fieldEndpointPlaceholder": {
    message: "例如 logs.papertrailapp.com:34302",
    description: "Log endpoint field placeholder (Render's example)",
  },
  "observability.endpointInvalid": {
    message:
      "值应为 host:port 格式(例如 logs.papertrailapp.com:34302)或完整的 http(s):// URL",
    description: "Error under a malformed log endpoint (Render's wording)",
  },
  "observability.fieldToken": {
    message: "令牌(可选)",
    description: "Optional token field label",
  },
  "observability.fieldTokenPlaceholder": {
    message: "例如 tok_123",
    description: "Token field placeholder",
  },
  "observability.fieldTokenStoredPlaceholder": {
    message: "••••••(已保存)",
    description: "Token field placeholder when one is stored",
  },
  "observability.fieldTokenHelp": {
    message: "如果设置了令牌,bex 会随每一行日志一并发送。",
    description: "Help under the token field",
  },
  "observability.fieldTokenKeep": {
    message: "已保存令牌。留空即可保留。",
    description: "Help under the token field of a stream that has a token",
  },
  "observability.fieldTokenWillDrop": {
    message: "更改端点时会移除已保存的令牌。输入令牌即可继续发送。",
    description: "Help when the endpoint changed and no new token was typed",
  },
  "observability.docsLink": {
    message: "在文档中了解有关令牌的更多信息。",
    description: "Link to the log streams docs",
  },
  "observability.cancel": {
    message: "取消",
    description: "Cancel button of the log stream dialogs",
  },
  "observability.saveChanges": {
    message: "保存更改",
    description: "Save button of the Edit Log Stream dialog",
  },
  "observability.addStream": {
    message: "添加日志流",
    description: "Submit button of the Add Log Stream dialog",
  },
  "observability.overrideTitle": {
    message: "覆盖默认日志流",
    description: "Override dialog title",
  },
  "observability.overrideDescription": {
    message: "选择一个服务,再选择它的日志去向。",
    description: "Override dialog description",
  },
  "observability.overrideDescriptionFor": {
    message: "选择 {name} 的日志去向。",
    description:
      "Override dialog description for a known service; {name} is the service",
  },
  "observability.fieldService": {
    message: "服务",
    description: "Service picker label of the override dialog",
  },
  "observability.fieldServicePlaceholder": {
    message: "选择服务",
    description: "Service picker placeholder",
  },
  "observability.overrideChoice": {
    message: "将此服务的日志发送到新的日志流,或丢弃日志",
    description: "Legend of the override dialog's choice",
  },
  "observability.choiceSend": {
    message: "转发到其他目标",
    description: "Override choice that redirects a service's logs",
  },
  "observability.choiceSendHint": {
    message: "将服务日志转发到指定的日志流,覆盖工作区默认设置(如已设置)。",
    description: "Hint of the redirect choice",
  },
  "observability.choiceDrop": {
    message: "不转发此服务的日志",
    description: "Override choice that drops a service's logs",
  },
  "observability.choiceDropHint": {
    message: "不将服务日志转发到任何日志流,覆盖工作区默认设置(如已设置)。",
    description: "Hint of the drop choice",
  },
  "observability.planScale": {
    message: "Scale",
    description: "Plan badge on the redirect choice",
  },
  "observability.planPro": {
    message: "Pro",
    description: "Plan badge on the drop choice",
  },
  "observability.saveOverride": {
    message: "保存覆盖",
    description: "Save button of the override dialog",
  },
  "observability.defaultSaved": {
    message: "日志流已保存",
    description: "Toast after the default log stream is saved",
  },
  "observability.defaultSaveError": {
    message: "无法保存日志流",
    description: "Fallback error when saving the default log stream fails",
  },
  "observability.defaultDeleted": {
    message: "日志流已删除",
    description: "Toast after the default log stream is deleted",
  },
  "observability.defaultDeleteError": {
    message: "无法删除日志流",
    description: "Fallback error when deleting the default log stream fails",
  },
  "observability.overrideSaved": {
    message: "覆盖已保存",
    description: "Toast after an override is saved",
  },
  "observability.overrideSaveError": {
    message: "无法保存覆盖",
    description: "Fallback error when saving an override fails",
  },
  "observability.overrideReset": {
    message: "已重置为工作区默认设置",
    description: "Toast after an override is reset",
  },
  "observability.overrideResetError": {
    message: "无法重置覆盖",
    description: "Fallback error when resetting an override fails",
  },
  "observability.serviceTitle": {
    message: "日志流",
    description:
      "Service Settings section title (Log Stream) and its navigation entry",
  },
  "observability.serviceDescription": {
    message: "将 bex 服务日志转发到你的第三方日志提供商。",
    description: "Service Settings Log Stream card description",
  },
  "observability.serviceDestinationLabel": {
    message: "目标",
    description: "Row label of the service's log destination",
  },
  "observability.serviceDestinationHelp": {
    message: "使用工作区的默认日志流，或为此服务单独覆盖。",
    description: "Help under the service's log destination label",
  },
  "observability.serviceEndpointLabel": {
    message: "日志端点",
    description: "Label of the endpoint on the service's log stream card",
  },
  "observability.serviceNoneExclude": {
    message: "无 - 排除日志",
    description: "Endpoint line of a service whose override forwards no logs",
  },
  "observability.serviceOverrides": {
    message: "覆盖工作区默认值",
    description:
      "Link under the card when the service overrides the workspace default",
  },
  "observability.serviceSetByDefault": {
    message: "由工作区默认值设置",
    description:
      "Link under the card when the workspace default sets the destination",
  },
  "observability.serviceUsingDefault": {
    message: "使用工作区默认值",
    description:
      "Link under the card when the service uses the workspace default and none is set",
  },
  "observability.serviceMenu": {
    message: "覆盖服务日志流",
    description:
      "aria-label of the service log stream card's menu (Override service log stream)",
  },
  "observability.serviceOverride": {
    message: "覆盖",
    description: "Menu item that overrides the service's log stream",
  },
  "observability.metricsTitle": {
    message: "指标流",
    description: "Metrics Stream section card title",
  },
  "observability.metricsDescription": {
    message: "将 OpenTelemetry 格式的服务指标推送到你的可观测性提供商。",
    description: "Metrics Stream card description",
  },
  "observability.metricsDestinationLabel": {
    message: "目标",
    description: "Row label of the metrics stream destination",
  },
  "observability.metricsDestinationHelp": {
    message: "工作区中的服务会把指标推送到此目标。",
    description: "Help under the metrics stream destination label",
  },
  "observability.metricsAdd": {
    message: "添加目标",
    description: "Button that adds the metrics stream destination",
  },
  "observability.metricsManage": {
    message: "管理指标目标",
    description: "aria-label of the metrics destination card's menu",
  },
  "observability.metricsEdit": {
    message: "编辑目标",
    description: "Menu item that edits the metrics stream",
  },
  "observability.metricsDelete": {
    message: "删除目标",
    description: "Menu item that deletes the metrics stream",
  },
  "observability.metricsEndpoint": {
    message: "端点",
    description: "Metrics destination card's endpoint label",
  },
  "observability.metricsNeedPro": {
    message:
      "升级到 Professional 套餐，即可把服务指标推送到你的可观测性提供商。",
    description: "Notice on a Hobby workspace's Metrics Stream section",
  },
  "observability.metricsUpgrade": {
    message: "升级",
    description: "Link to billing after the Metrics Stream plan notice",
  },
  "observability.metricsAddTitle": {
    message: "添加指标流",
    description: "Add metrics stream dialog title",
  },
  "observability.metricsEditTitle": {
    message: "编辑 {provider} 指标流",
    description:
      "Edit metrics stream dialog title; {provider} is the provider's name",
  },
  "observability.metricsDialogDescription": {
    message: "bex 会在几分钟内把你服务的 OpenTelemetry 指标推送到此目标。",
    description: "Add and edit metrics stream dialog description",
  },
  "observability.metricsProvider": {
    message: "可观测性提供商",
    description: "Label of the provider dropdown",
  },
  "observability.metricsProviderPlaceholder": {
    message: "选择提供商",
    description: "Placeholder of the provider dropdown",
  },
  "observability.metricsSelect": {
    message: "选择{field}",
    description:
      "Placeholder of a provider's dropdown field; {field} is the field's label",
  },
  "observability.metricsRequired": {
    message: "必填项",
    description: "Error under an empty metrics stream field",
  },
  "observability.metricsUrlInvalid": {
    message: "不是有效的 URL",
    description: "Error under a metrics stream URL that is not a URL",
  },
  "observability.metricsTokenStoredPlaceholder": {
    message: "留空以保留已保存的令牌",
    description: "Token placeholder when editing a metrics stream",
  },
  "observability.metricsTokenKeep": {
    message: "已保存令牌。留空以保留。",
    description: "Help in the edit dialog's token field",
  },
  "observability.metricsAddConfirm": {
    message: "添加目标",
    description: "Add metrics stream dialog confirm button",
  },
  "observability.metricsDeleteTitle": {
    message: "删除指标流",
    description: "Delete metrics stream dialog title",
  },
  "observability.metricsDeleteBody": {
    message: "服务将停止向 {provider} 推送指标。此操作无法撤销。",
    description:
      "Delete metrics stream dialog body; {provider} is the provider's name",
  },
  "observability.metricsDeleteConfirm": {
    message: "删除指标流",
    description: "Delete metrics stream confirm button",
  },
  "observability.metricsAdded": {
    message: "指标流已添加。你的提供商将在几分钟内开始接收指标。",
    description: "Toast after the metrics stream is added",
  },
  "observability.metricsUpdated": {
    message: "指标流已更新。更改将在几分钟内生效。",
    description: "Toast after the metrics stream is edited",
  },
  "observability.metricsRemoved": {
    message: "指标流已移除。更改将在几分钟内生效。",
    description: "Toast after the metrics stream is deleted",
  },
  "observability.metricsSaveError": {
    message: "无法保存指标流。",
    description: "Fallback error when saving the metrics stream fails",
  },
  "observability.metricsDeleteError": {
    message: "无法删除指标流。",
    description: "Fallback error when deleting the metrics stream fails",
  },
};

export default zhObservability;
