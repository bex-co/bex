const koNotifications: Record<string, string> = {
  "notifications.pageDescription":
    "어떤 이벤트를 어디로 받을지 선택하세요: 이메일, bex 모바일 앱 또는 이 브라우저.",
  "notifications.emailTitle": "이메일",
  "notifications.sectionNavigation": "알림 섹션",
  "notifications.title": "알림",
  "notifications.description":
    "서비스 배포가 실패할 때, 그리고 런타임에 문제가 생겼을 때 이메일로 알림을 받습니다. 이 설정은 개인 설정이며, 워크스페이스 멤버마다 따로 지정합니다.",
  "notifications.deployFailed": "실패",
  "notifications.deployFailedHint":
    "배포가 실패하거나, 서비스가 비정상 상태가 되거나, Cron 실행이 실패하거나, 이미지 가져오기가 실패하거나, Blueprint 동기화가 실패하면 이메일을 보냅니다.",
  "notifications.errorTitle": "알림 설정을 불러오지 못했습니다",
  "notifications.errorBody": "문제가 발생했습니다. 다시 시도하세요.",
  "notifications.updateError": "설정을 저장하지 못했습니다",
  "notifications.pushTitle": "모바일 푸시",
  "notifications.bexExtension": "bex 확장",
  "notifications.pushDescription":
    "bex 모바일 알림, 긴급도, 전송 시간대, 서비스별 예외를 설정합니다. 위의 이메일 설정은 변경되지 않습니다.",
  "notifications.pushEnabled": "모바일 푸시 사용",
  "notifications.pushEnabledHint": "등록된 bex 모바일 기기로 알림을 보냅니다.",
  "notifications.pushUnavailable":
    "이 bex 서버에는 푸시 전송이 구성되어 있지 않습니다",
  "notifications.pushUnavailableHint":
    "정책은 지금 준비하고 저장할 수 있지만, 운영자가 푸시 제공자를 구성하기 전까지는 등록된 기기가 알림을 받을 수 없습니다.",
  "notifications.webPushTitle": "브라우저 알림",
  "notifications.webPushDescription":
    "이 브라우저에서도 같은 알림을 받습니다. 이벤트 필터와 방해 금지 시간은 모바일 푸시에서 설정한 값이 그대로 적용되며, 별도의 정책은 없습니다.",
  "notifications.webPushUnsupported":
    "이 브라우저는 웹 푸시를 지원하지 않습니다.",
  "notifications.webPushUnconfigured":
    "이 bex 서버에서는 브라우저 푸시를 사용하도록 설정하지 않았습니다.",
  "notifications.webPushDenied":
    "이 사이트의 알림이 차단되어 있습니다. 브라우저 설정에서 허용한 후 다시 시도하세요.",
  "notifications.webPushError":
    "브라우저 알림을 업데이트하지 못했습니다. 다시 시도하세요.",
  "notifications.webPushResumeRefused":
    "로그인할 때 브라우저 알림이 다시 켜지지 않았습니다.",
  "notifications.webPushOn":
    "이 브라우저에서 이 워크스페이스의 알림을 받습니다.",
  "notifications.webPushOff":
    "이 브라우저에서 이 워크스페이스의 알림을 받지 않습니다.",
  "notifications.webPushEnable": "이 브라우저에서 사용",
  "notifications.webPushDisable": "이 브라우저에서 사용 안 함",
  "notifications.pushEvents": "이벤트 필터",
  "notifications.pushEventsHint":
    "최소 긴급도 이상인 선택한 이벤트 유형만 푸시 알림을 보낼 수 있습니다.",
  "notifications.pushEventNotSentYet":
    "아직 전송되지 않음: 현재는 이 이벤트를 보내는 기능이 없습니다.",
  "notifications.pushEventNotSentYetShort": "아직 전송되지 않음",
  "notifications.pushEventFiltered":
    "최소 긴급도가 {minimum}인 동안에는 푸시되지 않습니다.",
  "notifications.pushFilteredTitle": "선택한 일부 이벤트는 푸시되지 않습니다",
  "notifications.pushFilteredEvent":
    "{event}의 긴급도는 {urgency}이므로 최소 긴급도가 {minimum}인 동안에는 푸시되지 않습니다.",
  "notifications.pushFilteredServiceEvent":
    "{service}: {event}의 긴급도는 {urgency}이므로 이 서비스의 최소 긴급도가 {minimum}인 동안에는 푸시되지 않습니다.",
  "notifications.pushOverrideFiltered_other":
    "이 서비스의 최소 긴급도가 {minimum}인 동안에는 선택한 이벤트 {count}개가 푸시되지 않습니다.",
  "notifications.pushEventDeployFailed": "배포 실패",
  "notifications.pushEventServerFailed": "서비스 비정상 종료",
  "notifications.pushEventCronFailed": "Cron 실행 실패",
  "notifications.pushEventDeployStarted": "배포 시작됨",
  "notifications.pushEventDeploySucceeded": "배포 성공",
  "notifications.pushEventServerAvailable": "서비스 복구됨",
  "notifications.pushEventServiceSuspended": "서비스 일시 중지됨",
  "notifications.pushEventServiceResumed": "서비스 재개됨",
  "notifications.pushEventAgentNeedsDecision": "에이전트가 결정을 요청함",
  "notifications.pushEventAgentPrReady": "에이전트 PR 준비됨",
  "notifications.pushEventAgentFailed": "에이전트 세션 실패",
  "notifications.pushEventAgentAutomationPaused": "자동화 일시 중지됨",
  "notifications.pushEventPostgresUnavailable": "데이터베이스 사용 불가",
  "notifications.pushEventPostgresAvailable": "데이터베이스 복구됨",
  "notifications.pushEventKeyValueUnhealthy": "Key Value 비정상",
  "notifications.pushEventKeyValueAvailable": "Key Value 복구됨",
  "notifications.pushEventPostgresBackupFailed": "데이터베이스 백업 실패",
  "notifications.pushEventPostgresRestoreFailed": "데이터베이스 복원 실패",
  "notifications.pushEventPostgresUpgradeFailed":
    "데이터베이스 업그레이드 실패",
  "notifications.pushMinimumUrgency": "최소 긴급도",
  "notifications.pushUrgencyRoutine": "일반",
  "notifications.pushUrgencyImportant": "중요",
  "notifications.pushUrgencyCritical": "긴급",
  "notifications.pushTimezone": "IANA 시간대",
  "notifications.pushTimezonePlaceholder": "America/Los_Angeles",
  "notifications.pushMaxDeferral": "최대 지연 시간(시간)",
  "notifications.pushWorkingHours": "근무 시간",
  "notifications.pushWorkingHoursHint":
    "설정하면 긴급이 아닌 알림은 이 시간대 중 하나가 시작될 때까지 보류됩니다.",
  "notifications.pushQuietHours": "방해 금지 시간",
  "notifications.pushQuietHoursHint":
    "방해 금지 시간대에는 긴급이 아닌 알림이 보류됩니다.",
  "notifications.weekdayMonday": "월",
  "notifications.weekdayTuesday": "화",
  "notifications.weekdayWednesday": "수",
  "notifications.weekdayThursday": "목",
  "notifications.weekdayFriday": "금",
  "notifications.weekdaySaturday": "토",
  "notifications.weekdaySunday": "일",
  "notifications.pushRangeStart": "시작 시간",
  "notifications.pushRangeEnd": "종료 시간",
  "notifications.pushRemoveRange": "시간대 제거",
  "notifications.pushAddRange": "시간대 추가",
  "notifications.pushOverrides": "서비스별 재정의",
  "notifications.pushOverridesHint":
    "비워 둔 항목은 위의 설정을 따르며, 이벤트 목록을 빈 값으로 지정하면 해당 서비스의 알림이 꺼집니다.",
  "notifications.pushRemoveOverride": "서비스 재정의 제거",
  "notifications.pushOverrideEnabled": "전송",
  "notifications.pushInherit": "상속",
  "notifications.pushOn": "켜짐",
  "notifications.pushOff": "꺼짐",
  "notifications.pushExactEvents": "이벤트 목록을 직접 지정하여 재정의",
  "notifications.pushAddOverride": "서비스 재정의 추가…",
  "notifications.pushSave": "푸시 설정 저장",
  "notifications.pushUnsaved": "저장되지 않은 변경 사항",
  "notifications.pushDiscardTitle": "푸시 설정 변경 사항을 취소하시겠습니까?",
  "notifications.pushDiscardBody":
    "변경 사항이 저장되지 않았으며 페이지를 나가면 사라집니다.",
  "notifications.pushKeepEditing": "계속 편집",
  "notifications.pushDiscard": "취소하고 나가기",
  "notifications.pushSaved": "푸시 설정이 저장되었습니다",
  "notifications.pushUpdateError": "푸시 설정을 저장하지 못했습니다",
  "notifications.pushErrorTitle": "푸시 설정을 불러오지 못했습니다",
  "notifications.pushInvalidTimezone":
    "America/Los_Angeles와 같은 올바른 IANA 시간대를 입력하세요.",
  "notifications.pushInvalidDeferral":
    "최대 지연 시간은 0.5시간에서 168시간 사이여야 합니다.",
  "notifications.pushInvalidEvents":
    "이벤트 필터에 지원되지 않는 값이 있습니다.",
  "notifications.pushInvalidUrgency": "올바른 긴급도를 선택하세요.",
  "notifications.pushInvalidRange":
    "모든 시간대에는 요일, 올바른 시작/종료 시간이 필요하며 시작과 종료가 달라야 합니다.",
  "notifications.pushTooManyRules":
    "스케줄 시간대 또는 서비스 재정의가 너무 많습니다.",
  "notifications.pushInvalidService":
    "서비스 재정의는 중복될 수 없으며 올바른 서비스를 가리켜야 합니다.",
  "notifications.pushEmptyOverride":
    "각 서비스 재정의는 전송 여부, 긴급도, 이벤트 중 하나 이상을 변경해야 합니다.",
  "notifications.workspaceTitle": "알림",
  "notifications.workspaceDescription":
    "모든 서비스의 기본값입니다. 서비스는 설정에서 이를 재정의할 수 있습니다.",
  "notifications.workspaceReadOnly":
    "워크스페이스 관리자만 이 기본값을 변경할 수 있습니다.",
  "notifications.workspaceEmailLabel": "이메일 알림",
  "notifications.workspaceEmailHint":
    "끄면 서비스 설정과 관계없이 알림 이메일을 보내지 않습니다.",
  "notifications.slackLabel": "Slack",
  "notifications.slackHint":
    "이 워크스페이스의 알림을 Slack 채널에 게시합니다.",
  "notifications.slackConnectedHint": "{team}의 #{channel}에 게시 중입니다.",
  "notifications.slackBrokenHint":
    "Slack이 {team}의 #{channel}로 보낸 마지막 메시지를 거부했습니다. 다시 연결하면 재개됩니다.",
  "notifications.slackConnect": "Slack 연결",
  "notifications.slackReconnect": "다시 연결",
  "notifications.slackDisconnect": "연결 해제",
  "notifications.slackDisconnectTitle": "Slack 연결을 해제할까요?",
  "notifications.slackDisconnectBody":
    "알림이 더 이상 #{channel}에 게시되지 않으며 bex가 저장된 웹훅을 삭제합니다.",
  "notifications.slackDisconnectCancel": "취소",
  "notifications.slackDisconnected": "Slack 연결이 해제되었습니다",
  "notifications.slackConnectFailed":
    "Slack 연결을 시작하지 못했습니다. 다시 시도하세요.",
  "notifications.slackDisconnectFailed":
    "Slack 연결을 해제하지 못했습니다. 다시 시도하세요.",
  "notifications.slackResultConnected": "Slack이 연결되었습니다.",
  "notifications.slackResultDismiss": "닫기",
  "notifications.slackErrorRestart":
    "이 Slack 링크는 만료되었거나 이미 사용되었거나 다른 사용자가 시작했습니다. Slack 연결로 다시 시작하세요.",
  "notifications.slackErrorNotAdmin":
    "워크스페이스 관리자만 Slack을 연결할 수 있습니다.",
  "notifications.slackErrorLoginRequired":
    "이 워크스페이스에서 허용하는 로그인 방법으로 bex에 다시 로그인한 다음 Slack 연결로 다시 시작하세요.",
  "notifications.slackErrorDeclined": "Slack이 승인을 완료하지 않았습니다.",
  "notifications.slackErrorFailed":
    "Slack을 연결하지 못했습니다. 다시 시도하세요.",
  "notifications.workspaceLevelLabel": "서비스 기본 알림",
  "notifications.workspaceLevelHint":
    "워크스페이스 기본값을 사용하는 서비스가 보내는 알림입니다.",
  "notifications.levelAll": "모든 알림",
  "notifications.levelAllHint":
    "실패 알림과 함께 배포 시작, 배포 라이브, 복구 알림을 보냅니다.",
  "notifications.levelFailure": "실패 알림만",
  "notifications.levelFailureHint":
    "배포 실패, 서비스 비정상, Cron 실행 실패, 디스크 가득 참.",
  "notifications.levelNone": "없음",
  "notifications.levelNoneHint": "이 서비스에는 알림을 보내지 않습니다.",
  "notifications.workspaceSave": "저장",
  "notifications.workspaceSaved": "알림 기본값이 저장되었습니다",
  "notifications.workspaceSaveFailed":
    "알림 기본값을 저장하지 못했습니다. 다시 시도하세요.",
  "notifications.workspaceLoadFailed":
    "워크스페이스 알림 기본값을 불러오지 못했습니다.",
  "notifications.workspaceRetry": "다시 시도",
  "notifications.overridesTitle": "알림 재정의",
  "notifications.overridesDescription":
    "워크스페이스 기본값 대신 자체 알림 설정을 사용하는 서비스입니다.",
  "notifications.overridesEmpty":
    "워크스페이스 기본값을 재정의하는 서비스가 없습니다.",
  "notifications.overridesError":
    "기본값을 재정의하는 서비스를 불러오지 못했습니다.",
};

export default koNotifications;
