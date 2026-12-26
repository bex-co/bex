const koObservability: Record<string, string> = {
  "observability.pageTitle": "관측성",
  "observability.title": "로그 스트림",
  "observability.description":
    "bex 서비스 로그를 타사 로깅 제공업체로 전달합니다. 이 설정은 모든 서비스에 적용됩니다.",
  "observability.learnMore": "자세히 알아보기.",
  "observability.defaultLabel": "기본 대상",
  "observability.defaultHelp":
    "워크스페이스의 서비스는 기본적으로 이 대상으로 로그를 전달합니다. 서비스별로 재정의할 수 있습니다.",
  "observability.setDefault": "기본값 설정",
  "observability.manage": "로그 스트림 관리",
  "observability.edit": "로그 스트림 편집",
  "observability.delete": "로그 스트림 삭제",
  "observability.adminOnly": "관리자 권한이 필요합니다",
  "observability.overridesLabel": "재정의",
  "observability.overridesHelp":
    "이 서비스에는 로그 스트림 재정의가 구성되어 있습니다.",
  "observability.searchOverrides": "재정의 검색",
  "observability.colService": "서비스",
  "observability.colEndpoint": "로그 엔드포인트",
  "observability.excluded": "제외됨",
  "observability.resetToDefault": "기본값으로 재설정",
  "observability.tokenNone": "없음",
  "observability.fieldTokenShort": "토큰",
  "observability.errorTitle": "로그 스트림을 불러오지 못했습니다",
  "observability.errorBody": "잠시 후 다시 시도하세요.",
  "observability.forbiddenTitle": "로그 스트림을 볼 수 없습니다",
  "observability.forbiddenBody":
    "워크스페이스 관리자에게 접근 권한을 요청하세요.",
  "observability.deleteTitle": "로그 스트림 삭제",
  "observability.deleteBody":
    "서비스가 기본값을 재정의하지 않는 한 {endpoint}(으)로의 로그 전달이 중지됩니다. 이 작업은 되돌릴 수 없습니다.",
  "observability.deleteConfirm": "로그 스트림 삭제",
  "observability.resetTitle": "기본 로그 스트림으로 재설정",
  "observability.resetBody":
    "{name}은(는) 워크스페이스 기본값인 {endpoint}(으)로 로그를 전달합니다.",
  "observability.resetBodyNoDefault":
    "워크스페이스에 기본 대상이 없으므로 {name}은(는) 로그를 전달하지 않습니다.",
  "observability.resetBodyPostgres":
    "{name}은(는) Postgres의 대상인 {endpoint}(으)로 로그를 전달합니다.",
  "observability.resetBodyPostgresDrop":
    "Postgres가 로그를 전달하지 않으므로 {name}은(는) 로그를 전달하지 않습니다.",
  "observability.resetConfirm": "확인 및 재설정",
  "observability.addTitle": "로그 스트림 추가",
  "observability.editTitle": "로그 스트림 편집",
  "observability.dialogDescription":
    "syslog 엔드포인트(HOST:PORT)는 TLS로 암호화된 TCP를 통해 RFC 5424 로그를 받습니다. Datadog 및 Loggly HTTPS 엔드포인트는 HTTPS를 통해 JSON을 받습니다.",
  "observability.fieldEndpoint": "로그 엔드포인트",
  "observability.fieldEndpointPlaceholder": "예: logs.papertrailapp.com:34302",
  "observability.endpointInvalid":
    "값은 host:port 형식(예: logs.papertrailapp.com:34302) 또는 전체 http(s):// URL이어야 합니다",
  "observability.fieldToken": "토큰(선택 사항)",
  "observability.fieldTokenPlaceholder": "예: tok_123",
  "observability.fieldTokenStoredPlaceholder": "••••••(저장됨)",
  "observability.fieldTokenHelp":
    "토큰을 설정하면 bex가 모든 로그 줄과 함께 전송합니다.",
  "observability.fieldTokenKeep":
    "토큰이 저장되어 있습니다. 비워 두면 유지됩니다.",
  "observability.fieldTokenWillDrop":
    "엔드포인트를 변경하면 저장된 토큰이 제거됩니다. 계속 전송하려면 토큰을 입력하세요.",
  "observability.docsLink": "토큰에 대한 자세한 내용은 문서를 참조하세요.",
  "observability.cancel": "취소",
  "observability.saveChanges": "변경 사항 저장",
  "observability.addStream": "로그 스트림 추가",
  "observability.overrideTitle": "기본 로그 스트림 재정의",
  "observability.overrideDescription":
    "서비스를 선택한 다음 로그를 보낼 곳을 지정하세요.",
  "observability.overrideDescriptionFor":
    "{name}의 로그를 보낼 곳을 선택하세요.",
  "observability.fieldService": "서비스",
  "observability.fieldServicePlaceholder": "서비스 선택",
  "observability.overrideChoice":
    "이 서비스의 로그를 새 로그 스트림으로 보내거나 삭제합니다",
  "observability.choiceSend": "다른 대상으로 전달",
  "observability.choiceSendHint":
    "서비스 로그를 지정한 로그 스트림으로 전달하여 워크스페이스 기본값(설정된 경우)을 재정의합니다.",
  "observability.choiceDrop": "이 서비스의 로그를 전달하지 않음",
  "observability.choiceDropHint":
    "서비스 로그를 어떤 로그 스트림으로도 전달하지 않으며 워크스페이스 기본값(설정된 경우)을 재정의합니다.",
  "observability.planScale": "Scale",
  "observability.planPro": "Pro",
  "observability.saveOverride": "재정의 저장",
  "observability.defaultSaved": "로그 스트림을 저장했습니다",
  "observability.defaultSaveError": "로그 스트림을 저장하지 못했습니다",
  "observability.defaultDeleted": "로그 스트림을 삭제했습니다",
  "observability.defaultDeleteError": "로그 스트림을 삭제하지 못했습니다",
  "observability.overrideSaved": "재정의를 저장했습니다",
  "observability.overrideSaveError": "재정의를 저장하지 못했습니다",
  "observability.overrideReset": "워크스페이스 기본값으로 재설정했습니다",
  "observability.overrideResetError": "재정의를 재설정하지 못했습니다",
  "observability.serviceTitle": "로그 스트림",
  "observability.serviceDescription":
    "bex 서비스 로그를 타사 로깅 제공업체로 전달합니다.",
  "observability.serviceDestinationLabel": "대상",
  "observability.serviceDestinationHelp":
    "워크스페이스의 기본 로그 스트림을 사용하거나 이 서비스에 대해 재정의합니다.",
  "observability.serviceEndpointLabel": "로그 엔드포인트",
  "observability.serviceNoneExclude": "없음 - 로그 제외",
  "observability.serviceOverrides": "워크스페이스 기본값을 재정의함",
  "observability.serviceSetByDefault": "워크스페이스 기본값으로 설정됨",
  "observability.serviceSetByPostgres": "Postgres 로그 스트림에서 설정됨",
  "observability.serviceUsingDefault": "워크스페이스 기본값 사용 중",
  "observability.serviceMenu": "서비스 로그 스트림 재정의",
  "observability.serviceOverride": "재정의",
  "observability.metricsTitle": "메트릭 스트림",
  "observability.metricsDescription":
    "OpenTelemetry 형식의 서비스 메트릭을 관측성 제공업체로 보냅니다.",
  "observability.metricsDestinationLabel": "대상",
  "observability.metricsDestinationHelp":
    "워크스페이스의 서비스는 이 대상으로 메트릭을 보냅니다.",
  "observability.metricsAdd": "대상 추가",
  "observability.metricsManage": "메트릭 대상 관리",
  "observability.metricsEdit": "대상 편집",
  "observability.metricsDelete": "대상 삭제",
  "observability.metricsEndpoint": "엔드포인트",
  "observability.metricsNeedPro":
    "Professional 플랜으로 서비스 메트릭을 관측성 제공업체에 보낼 수 있습니다.",
  "observability.metricsUpgrade": "업그레이드",
  "observability.metricsAddTitle": "메트릭 스트림 추가",
  "observability.metricsEditTitle": "{provider} 메트릭 스트림 편집",
  "observability.metricsDialogDescription":
    "bex는 서비스의 OpenTelemetry 메트릭을 몇 분 안에 이 대상으로 보냅니다.",
  "observability.metricsProvider": "관측성 제공업체",
  "observability.metricsProviderPlaceholder": "제공업체 선택",
  "observability.metricsSelect": "{field} 선택",
  "observability.metricsRequired": "필수 항목입니다",
  "observability.metricsUrlInvalid": "올바른 URL이 아닙니다",
  "observability.metricsTokenStoredPlaceholder":
    "저장된 토큰을 유지하려면 비워 두세요",
  "observability.metricsTokenKeep":
    "저장된 토큰이 있습니다. 유지하려면 비워 두세요.",
  "observability.metricsAddConfirm": "대상 추가",
  "observability.metricsDeleteTitle": "메트릭 스트림 삭제",
  "observability.metricsDeleteBody":
    "서비스가 {provider}(으)로 메트릭을 보내지 않게 됩니다. 되돌릴 수 없습니다.",
  "observability.metricsDeleteConfirm": "메트릭 스트림 삭제",
  "observability.metricsAdded":
    "메트릭 스트림을 추가했습니다. 몇 분 안에 제공업체가 메트릭을 받기 시작합니다.",
  "observability.metricsUpdated":
    "메트릭 스트림을 업데이트했습니다. 변경 사항은 몇 분 안에 적용됩니다.",
  "observability.metricsRemoved":
    "메트릭 스트림을 삭제했습니다. 변경 사항은 몇 분 안에 적용됩니다.",
  "observability.metricsSaveError": "메트릭 스트림을 저장하지 못했습니다.",
  "observability.metricsDeleteError": "메트릭 스트림을 삭제하지 못했습니다.",
};

export default koObservability;
