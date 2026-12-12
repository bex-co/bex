import type { TranslationEntry } from "@/i18n";

const koObservability: Record<string, TranslationEntry> = {
  "observability.pageTitle": {
    message: "관측성",
    description: "Integrations > Observability page title and sidebar label",
  },
  "observability.title": {
    message: "로그 스트림",
    description: "Log Streams section card title",
  },
  "observability.description": {
    message:
      "bex 서비스 로그를 타사 로깅 제공업체로 전달합니다. 이 설정은 모든 서비스에 적용됩니다.",
    description: "Log Streams card description",
  },
  "observability.learnMore": {
    message: "자세히 알아보기.",
    description: "Link text after the Log Streams description",
  },
  "observability.defaultLabel": {
    message: "기본 대상",
    description: "Row label of the workspace's default log destination",
  },
  "observability.defaultHelp": {
    message:
      "워크스페이스의 서비스는 기본적으로 이 대상으로 로그를 전달합니다. 서비스별로 재정의할 수 있습니다.",
    description: "Help under the default destination label",
  },
  "observability.setDefault": {
    message: "기본값 설정",
    description: "Button that sets the default log destination",
  },
  "observability.manage": {
    message: "로그 스트림 관리",
    description: "aria-label of the default destination's overflow menu",
  },
  "observability.edit": {
    message: "로그 스트림 편집",
    description: "Overflow menu item that edits the default log stream",
  },
  "observability.delete": {
    message: "로그 스트림 삭제",
    description: "Overflow menu item that deletes the default log stream",
  },
  "observability.adminOnly": {
    message: "관리자 권한이 필요합니다",
    description: "Tooltip on a log stream control a non-admin cannot use",
  },
  "observability.overridesLabel": {
    message: "재정의",
    description: "Row label of the per-service overrides",
  },
  "observability.overridesHelp": {
    message: "이 서비스에는 로그 스트림 재정의가 구성되어 있습니다.",
    description: "Help under the Overrides label",
  },
  "observability.overridesEmpty": {
    message: "기본값을 재정의한 서비스가 없습니다.",
    description: "Shown when no service overrides the default",
  },
  "observability.overridesNeedPro": {
    message:
      "서비스의 로그 스트림을 재정의하려면 Pro 이상의 워크스페이스가 필요합니다.",
    description:
      "Shown to a Hobby workspace in place of the Add override button",
  },
  "observability.addOverride": {
    message: "재정의 추가",
    description: "Button that adds a per-service log stream override",
  },
  "observability.searchOverrides": {
    message: "재정의 검색",
    description: "Placeholder and label of the overrides search field",
  },
  "observability.colService": {
    message: "서비스",
    description: "Overrides table column header",
  },
  "observability.colEndpoint": {
    message: "로그 엔드포인트",
    description: "Overrides table column header and default card label",
  },
  "observability.colActions": {
    message: "작업",
    description: "Screen-reader header of the overrides table's actions column",
  },
  "observability.excluded": {
    message: "제외됨",
    description: "Badge on an override that forwards none of a service's logs",
  },
  "observability.rowActions": {
    message: "{name} 작업",
    description:
      "aria-label of an override row's overflow menu; {name} is the service",
  },
  "observability.editOverride": {
    message: "재정의 편집",
    description: "Overflow menu item that edits an override",
  },
  "observability.resetToDefault": {
    message: "기본값으로 재설정",
    description: "Overflow menu item that removes an override",
  },
  "observability.tokenNone": {
    message: "없음",
    description: "Default card's token line when none is stored",
  },
  "observability.fieldTokenShort": {
    message: "토큰",
    description: "Default card's token label",
  },
  "observability.errorTitle": {
    message: "로그 스트림을 불러오지 못했습니다",
    description: "Log Streams load failure title",
  },
  "observability.errorBody": {
    message: "잠시 후 다시 시도하세요.",
    description: "Log Streams load failure body",
  },
  "observability.forbiddenTitle": {
    message: "로그 스트림을 볼 수 없습니다",
    description: "Log Streams forbidden title",
  },
  "observability.forbiddenBody": {
    message: "워크스페이스 관리자에게 접근 권한을 요청하세요.",
    description: "Log Streams forbidden body",
  },
  "observability.deleteTitle": {
    message: "로그 스트림 삭제",
    description: "Delete default log stream dialog title",
  },
  "observability.deleteBody": {
    message:
      "서비스가 기본값을 재정의하지 않는 한 {endpoint}(으)로의 로그 전달이 중지됩니다. 이 작업은 되돌릴 수 없습니다.",
    description:
      "Delete default log stream dialog body; {endpoint} is the destination",
  },
  "observability.deleteConfirm": {
    message: "로그 스트림 삭제",
    description: "Delete default log stream confirm button",
  },
  "observability.resetTitle": {
    message: "기본 로그 스트림으로 재설정",
    description: "Reset override dialog title",
  },
  "observability.resetBody": {
    message:
      "{name}은(는) 워크스페이스 기본값인 {endpoint}(으)로 로그를 전달합니다.",
    description:
      "Reset override dialog body; {name} is the service, {endpoint} the default destination",
  },
  "observability.resetBodyNoDefault": {
    message:
      "워크스페이스에 기본 대상이 없으므로 {name}은(는) 로그를 전달하지 않습니다.",
    description:
      "Reset override dialog body when the workspace has no default; {name} is the service",
  },
  "observability.resetConfirm": {
    message: "확인 및 재설정",
    description: "Reset override confirm button",
  },
  "observability.addTitle": {
    message: "로그 스트림 추가",
    description: "Add Log Stream dialog title",
  },
  "observability.editTitle": {
    message: "로그 스트림 편집",
    description: "Edit Log Stream dialog title",
  },
  "observability.dialogDescription": {
    message:
      "syslog 엔드포인트(HOST:PORT)는 TLS로 암호화된 TCP를 통해 RFC 5424 로그를 받습니다. Datadog 및 Loggly HTTPS 엔드포인트는 HTTPS를 통해 JSON을 받습니다.",
    description: "Add Log Stream dialog description",
  },
  "observability.fieldEndpoint": {
    message: "로그 엔드포인트",
    description: "Log endpoint field label",
  },
  "observability.fieldEndpointPlaceholder": {
    message: "예: logs.papertrailapp.com:34302",
    description: "Log endpoint field placeholder (Render's example)",
  },
  "observability.endpointInvalid": {
    message:
      "값은 host:port 형식(예: logs.papertrailapp.com:34302) 또는 전체 http(s):// URL이어야 합니다",
    description: "Error under a malformed log endpoint (Render's wording)",
  },
  "observability.fieldToken": {
    message: "토큰(선택 사항)",
    description: "Optional token field label",
  },
  "observability.fieldTokenPlaceholder": {
    message: "예: tok_123",
    description: "Token field placeholder",
  },
  "observability.fieldTokenStoredPlaceholder": {
    message: "••••••(저장됨)",
    description: "Token field placeholder when one is stored",
  },
  "observability.fieldTokenHelp": {
    message: "토큰을 설정하면 bex가 모든 로그 줄과 함께 전송합니다.",
    description: "Help under the token field",
  },
  "observability.fieldTokenKeep": {
    message: "토큰이 저장되어 있습니다. 비워 두면 유지됩니다.",
    description: "Help under the token field of a stream that has a token",
  },
  "observability.fieldTokenWillDrop": {
    message:
      "엔드포인트를 변경하면 저장된 토큰이 제거됩니다. 계속 전송하려면 토큰을 입력하세요.",
    description: "Help when the endpoint changed and no new token was typed",
  },
  "observability.docsLink": {
    message: "토큰에 대한 자세한 내용은 문서를 참조하세요.",
    description: "Link to the log streams docs",
  },
  "observability.cancel": {
    message: "취소",
    description: "Cancel button of the log stream dialogs",
  },
  "observability.saveChanges": {
    message: "변경 사항 저장",
    description: "Save button of the Edit Log Stream dialog",
  },
  "observability.addStream": {
    message: "로그 스트림 추가",
    description: "Submit button of the Add Log Stream dialog",
  },
  "observability.overrideTitle": {
    message: "기본 로그 스트림 재정의",
    description: "Override dialog title",
  },
  "observability.overrideDescription": {
    message: "서비스를 선택한 다음 로그를 보낼 곳을 지정하세요.",
    description: "Override dialog description",
  },
  "observability.overrideDescriptionFor": {
    message: "{name}의 로그를 보낼 곳을 선택하세요.",
    description:
      "Override dialog description for a known service; {name} is the service",
  },
  "observability.fieldService": {
    message: "서비스",
    description: "Service picker label of the override dialog",
  },
  "observability.fieldServicePlaceholder": {
    message: "서비스 선택",
    description: "Service picker placeholder",
  },
  "observability.overrideChoice": {
    message: "이 서비스의 로그를 새 로그 스트림으로 보내거나 삭제합니다",
    description: "Legend of the override dialog's choice",
  },
  "observability.choiceSend": {
    message: "다른 대상으로 전달",
    description: "Override choice that redirects a service's logs",
  },
  "observability.choiceSendHint": {
    message:
      "서비스 로그를 지정한 로그 스트림으로 전달하여 워크스페이스 기본값(설정된 경우)을 재정의합니다.",
    description: "Hint of the redirect choice",
  },
  "observability.choiceDrop": {
    message: "이 서비스의 로그를 전달하지 않음",
    description: "Override choice that drops a service's logs",
  },
  "observability.choiceDropHint": {
    message:
      "서비스 로그를 어떤 로그 스트림으로도 전달하지 않으며 워크스페이스 기본값(설정된 경우)을 재정의합니다.",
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
    message: "재정의 저장",
    description: "Save button of the override dialog",
  },
  "observability.defaultSaved": {
    message: "로그 스트림을 저장했습니다",
    description: "Toast after the default log stream is saved",
  },
  "observability.defaultSaveError": {
    message: "로그 스트림을 저장하지 못했습니다",
    description: "Fallback error when saving the default log stream fails",
  },
  "observability.defaultDeleted": {
    message: "로그 스트림을 삭제했습니다",
    description: "Toast after the default log stream is deleted",
  },
  "observability.defaultDeleteError": {
    message: "로그 스트림을 삭제하지 못했습니다",
    description: "Fallback error when deleting the default log stream fails",
  },
  "observability.overrideSaved": {
    message: "재정의를 저장했습니다",
    description: "Toast after an override is saved",
  },
  "observability.overrideSaveError": {
    message: "재정의를 저장하지 못했습니다",
    description: "Fallback error when saving an override fails",
  },
  "observability.overrideReset": {
    message: "워크스페이스 기본값으로 재설정했습니다",
    description: "Toast after an override is reset",
  },
  "observability.overrideResetError": {
    message: "재정의를 재설정하지 못했습니다",
    description: "Fallback error when resetting an override fails",
  },
  "observability.serviceTitle": {
    message: "로그 스트림",
    description:
      "Service Settings section title (Log Stream) and its navigation entry",
  },
  "observability.serviceDescription": {
    message: "bex 서비스 로그를 타사 로깅 제공업체로 전달합니다.",
    description: "Service Settings Log Stream card description",
  },
  "observability.serviceDestinationLabel": {
    message: "대상",
    description: "Row label of the service's log destination",
  },
  "observability.serviceDestinationHelp": {
    message:
      "워크스페이스의 기본 로그 스트림을 사용하거나 이 서비스에 대해 재정의합니다.",
    description: "Help under the service's log destination label",
  },
  "observability.serviceEndpointLabel": {
    message: "로그 엔드포인트",
    description: "Label of the endpoint on the service's log stream card",
  },
  "observability.serviceNoneExclude": {
    message: "없음 - 로그 제외",
    description: "Endpoint line of a service whose override forwards no logs",
  },
  "observability.serviceOverrides": {
    message: "워크스페이스 기본값을 재정의함",
    description:
      "Link under the card when the service overrides the workspace default",
  },
  "observability.serviceSetByDefault": {
    message: "워크스페이스 기본값으로 설정됨",
    description:
      "Link under the card when the workspace default sets the destination",
  },
  "observability.serviceUsingDefault": {
    message: "워크스페이스 기본값 사용 중",
    description:
      "Link under the card when the service uses the workspace default and none is set",
  },
  "observability.serviceMenu": {
    message: "서비스 로그 스트림 재정의",
    description:
      "aria-label of the service log stream card's menu (Override service log stream)",
  },
  "observability.serviceOverride": {
    message: "재정의",
    description: "Menu item that overrides the service's log stream",
  },
  "observability.metricsTitle": {
    message: "메트릭 스트림",
    description: "Metrics Stream section card title",
  },
  "observability.metricsDescription": {
    message: "OpenTelemetry 형식의 서비스 메트릭을 관측성 제공업체로 보냅니다.",
    description: "Metrics Stream card description",
  },
  "observability.metricsDestinationLabel": {
    message: "대상",
    description: "Row label of the metrics stream destination",
  },
  "observability.metricsDestinationHelp": {
    message: "워크스페이스의 서비스는 이 대상으로 메트릭을 보냅니다.",
    description: "Help under the metrics stream destination label",
  },
  "observability.metricsAdd": {
    message: "대상 추가",
    description: "Button that adds the metrics stream destination",
  },
  "observability.metricsManage": {
    message: "메트릭 대상 관리",
    description: "aria-label of the metrics destination card's menu",
  },
  "observability.metricsEdit": {
    message: "대상 편집",
    description: "Menu item that edits the metrics stream",
  },
  "observability.metricsDelete": {
    message: "대상 삭제",
    description: "Menu item that deletes the metrics stream",
  },
  "observability.metricsEndpoint": {
    message: "엔드포인트",
    description: "Metrics destination card's endpoint label",
  },
  "observability.metricsNeedPro": {
    message:
      "Professional 플랜으로 서비스 메트릭을 관측성 제공업체에 보낼 수 있습니다.",
    description: "Notice on a Hobby workspace's Metrics Stream section",
  },
  "observability.metricsUpgrade": {
    message: "업그레이드",
    description: "Link to billing after the Metrics Stream plan notice",
  },
  "observability.metricsAddTitle": {
    message: "메트릭 스트림 추가",
    description: "Add metrics stream dialog title",
  },
  "observability.metricsEditTitle": {
    message: "{provider} 메트릭 스트림 편집",
    description:
      "Edit metrics stream dialog title; {provider} is the provider's name",
  },
  "observability.metricsDialogDescription": {
    message:
      "bex는 서비스의 OpenTelemetry 메트릭을 몇 분 안에 이 대상으로 보냅니다.",
    description: "Add and edit metrics stream dialog description",
  },
  "observability.metricsProvider": {
    message: "관측성 제공업체",
    description: "Label of the provider dropdown",
  },
  "observability.metricsProviderPlaceholder": {
    message: "제공업체 선택",
    description: "Placeholder of the provider dropdown",
  },
  "observability.metricsSelect": {
    message: "{field} 선택",
    description:
      "Placeholder of a provider's dropdown field; {field} is the field's label",
  },
  "observability.metricsRequired": {
    message: "필수 항목입니다",
    description: "Error under an empty metrics stream field",
  },
  "observability.metricsUrlInvalid": {
    message: "올바른 URL이 아닙니다",
    description: "Error under a metrics stream URL that is not a URL",
  },
  "observability.metricsTokenStoredPlaceholder": {
    message: "저장된 토큰을 유지하려면 비워 두세요",
    description: "Token placeholder when editing a metrics stream",
  },
  "observability.metricsTokenKeep": {
    message: "저장된 토큰이 있습니다. 유지하려면 비워 두세요.",
    description: "Help in the edit dialog's token field",
  },
  "observability.metricsAddConfirm": {
    message: "대상 추가",
    description: "Add metrics stream dialog confirm button",
  },
  "observability.metricsDeleteTitle": {
    message: "메트릭 스트림 삭제",
    description: "Delete metrics stream dialog title",
  },
  "observability.metricsDeleteBody": {
    message:
      "서비스가 {provider}(으)로 메트릭을 보내지 않게 됩니다. 되돌릴 수 없습니다.",
    description:
      "Delete metrics stream dialog body; {provider} is the provider's name",
  },
  "observability.metricsDeleteConfirm": {
    message: "메트릭 스트림 삭제",
    description: "Delete metrics stream confirm button",
  },
  "observability.metricsAdded": {
    message:
      "메트릭 스트림을 추가했습니다. 몇 분 안에 제공업체가 메트릭을 받기 시작합니다.",
    description: "Toast after the metrics stream is added",
  },
  "observability.metricsUpdated": {
    message:
      "메트릭 스트림을 업데이트했습니다. 변경 사항은 몇 분 안에 적용됩니다.",
    description: "Toast after the metrics stream is edited",
  },
  "observability.metricsRemoved": {
    message: "메트릭 스트림을 삭제했습니다. 변경 사항은 몇 분 안에 적용됩니다.",
    description: "Toast after the metrics stream is deleted",
  },
  "observability.metricsSaveError": {
    message: "메트릭 스트림을 저장하지 못했습니다.",
    description: "Fallback error when saving the metrics stream fails",
  },
  "observability.metricsDeleteError": {
    message: "메트릭 스트림을 삭제하지 못했습니다.",
    description: "Fallback error when deleting the metrics stream fails",
  },
};

export default koObservability;
