const koEnvironments: Record<string, string> = {
  "environments.heading": "환경",
  "environments.selectorLabel": "선택한 환경",
  "environments.newButton": "새 환경",
  "environments.emptyBody":
    "아직 환경이 없습니다. staging, production 같은 환경을 만들어 이 프로젝트의 리소스를 그룹으로 묶으세요.",
  "environments.errorBody":
    "환경을 불러오는 중 문제가 발생했습니다. 잠시 후 다시 시도하세요.",
  "environments.refreshErrorBody":
    "환경을 새로 고치지 못했습니다. 마지막으로 불러온 데이터를 표시합니다.",
  "environments.resourceCount_other": "리소스 {count}개",
  "environments.moreActions": "추가 작업",
  "environments.cardEmpty": "이 환경에는 아직 리소스가 없습니다.",
  "environments.createTitle": "새 환경",
  "environments.createDescription":
    "이 프로젝트 리소스의 일부를 staging, production 같은 이름으로 그룹화합니다.",
  "environments.fieldName": "이름",
  "environments.fieldNamePlaceholder": "staging",
  "environments.cancel": "취소",
  "environments.createSubmit": "환경 생성",
  "environments.createSuccess": "환경 “{name}”을(를) 생성했습니다.",
  "environments.createRefreshFailed":
    "환경 “{name}”을(를) 생성했지만 목록을 새로 고치지 못했습니다. 다시 시도하거나 페이지를 새로 고쳐 확인하세요.",
  "environments.createError": "환경 “{name}”을(를) 생성하지 못했습니다.",
  "environments.deleteSuccess": "환경 {name}을(를) 삭제했습니다.",
  "environments.deleteRefreshFailed":
    "환경 “{name}”을(를) 삭제했지만 목록을 새로 고치지 못했습니다. 다시 시도하거나 페이지를 새로 고쳐 업데이트하세요.",
  "environments.moveServicesTitle": "서비스 옮기기",
  "environments.moveServicesDescription":
    "다음 서비스를 내 {environment} 환경으로 옮깁니다.",
  "environments.moveServicesLabel": "서비스",
  "environments.moveServicesSearch": "옮길 서비스 검색…",
  "environments.moveServicesUngroupedHeading": "그룹 없는 서비스",
  "environments.moveServicesFrom": "현재 위치: {project} / {environment}",
  "environments.moveServicesUngrouped": "그룹 없음",
  "environments.moveServicesNone": "선택할 수 있는 서비스가 없습니다",
  "environments.moveServicesNoMatch":
    "“{query}”와(과) 일치하는 서비스가 없습니다",
  "environments.moveServicesRemove": "{name} 제거",
  "environments.moveServicesUnavailable":
    "일부 리소스를 불러오지 못해 지금은 옮길 수 없습니다.",
  "environments.moveServicesSubmit": "서비스 옮기기",
  "environments.moveServicesSubmitCount_other": "서비스 {count}개 옮기기",
  "environments.moveErrorTitle": "오류가 발생했습니다.",
  "environments.moveError": "오류: {message}",
  "environments.moveRefused": "{name}: {reason}",
  "environments.moveFailed_other":
    "서비스를 옮기지 못했습니다. 잠시 후 다시 시도하세요. 죄송합니다!",
  "environments.moveNeedsAdmin":
    "관리자만 {environment}에서 이동할 수 있습니다.",
  "environments.moveRefreshFailed":
    "서비스의 현재 위치를 새로 고치지 못했습니다. 다시 옮기기 전에 재시도하거나 페이지를 새로 고치세요.",
  "environments.movedServiceInto":
    "{name}을(를) {project}의 {environment} 환경으로 옮겼습니다.",
  "environments.movedServicesInto_other":
    "서비스 {count}개를 {project}의 {environment} 환경으로 옮겼습니다.",
  "environments.movedServiceOut": "{name}을(를) {project}에서 꺼냈습니다.",
  "environments.movedServicesOut_other":
    "서비스 {count}개를 {project}에서 꺼냈습니다.",
  "environments.settingsAction": "모든 설정",
  "environments.protectedBadge": "보호됨",
  "environments.ipAllowListLabel": "인바운드 IP 제한",
  "environments.ipAllowListHint":
    "나열된 CIDR 범위만 이 환경의 공개 서비스, 정적 사이트, 데이터 저장소에 접근할 수 있습니다. 소스는 각 리소스의 자체 IP 규칙도 통과해야 합니다.",
  "environments.ipAllowListOpen":
    "규칙이 없습니다. 이 환경의 공개 멤버는 모든 트래픽을 거부합니다. 모두 허용하려면 0.0.0.0/0과 ::/0을 추가하세요.",
  "environments.ipAllowListRemove": "{cidr} 제거",
  "environments.ipAllowListRuleCIDR": "규칙 {number}의 CIDR 블록",
  "environments.ipAllowListRuleDescription": "규칙 {number}의 설명",
  "environments.ipAllowListNewCIDR": "새 CIDR 블록",
  "environments.ipAllowListNewDescription": "새 규칙 설명",
  "environments.ipAllowListDescriptionPlaceholder": "설명 (선택 사항)",
  "environments.ipAllowListScalePlanOnly":
    "환경의 인바운드 IP 규칙은 Scale 요금제 이상에서 사용할 수 있습니다. 이미 설정된 규칙은 계속 적용되며 초기화할 수 있습니다.",
  "environments.ipAllowListResetAllowAll": "모두 허용으로 초기화",
  "environments.ipAllowListInvalid":
    "중복되지 않는 올바른 IPv4 또는 IPv6 CIDR 블록을 입력하세요.",
  "environments.ipAllowListAdd": "소스 추가",
  "environments.resourceCountLoading": "집계 중…",
  "environments.resourceCountUnknown": "개수를 확인할 수 없음",
  "environments.resourcesUnavailable":
    "일부 리소스를 불러오지 못해 이 환경이 불완전하거나 최신 상태가 아닐 수 있습니다.",
  "environments.resourcesLoading": "리소스를 불러오는 중…",
  "environments.assignmentTitle": "프로젝트",
  "environments.assignmentProject": "프로젝트",
  "environments.assignmentProjectNone": "프로젝트 없음",
  "environments.assignmentEnvironment": "환경",
  "environments.assignmentEnvironmentNone": "환경 없음",
  "environments.assignmentSelectedLoading": "불러오는 중…",
  "environments.assignmentSelectedUnavailable":
    "선택됨 (이름을 사용할 수 없음)",
  "environments.assignmentReadError":
    "프로젝트 또는 환경을 불러오지 못했습니다. 다시 시도하세요. 선택한 항목은 유지됩니다.",
  "environments.assignmentHint":
    "리소스를 생성할 때 프로젝트를 선택하면 해당 프로젝트의 환경만 표시됩니다. 환경을 선택하면 리소스가 그 프로젝트에 추가됩니다. 환경 없음을 선택하면 리소스가 어떤 프로젝트에도 속하지 않게 생성됩니다. 프로젝트에 아직 환경이 없다면 먼저 프로젝트 페이지에서 환경을 만드세요.",
  "environments.protectedPlacementAdminOnly":
    "보호된 환경에 리소스를 생성하거나 그 환경으로 또는 그 환경에서 리소스를 이동하는 작업은 관리자만 할 수 있습니다.",
  "environments.moveLinkedEnvGroups":
    "환경 그룹이 연결된 서비스는 이동할 수 없습니다. 대신 새 서비스를 만들어 보세요.",
  "environments.envGroupMoveLinkedServices":
    "이 환경에 연결된 서비스가 있어 환경 그룹을 이동할 수 없습니다. 대신 환경 그룹을 해당 환경으로 복제해 보세요.",
  "environments.protectedOptionAdminOnly": "{environment} (관리자 전용)",
  "environments.assignmentDescription": "생성 후 프로젝트와 환경에 추가합니다.",
  "environments.assignmentNoEnvironments":
    "이 프로젝트에는 아직 환경이 없습니다. 먼저 프로젝트 페이지에서 환경을 만드세요.",
  "environments.assignmentPickEnvironment":
    "이 프로젝트에 추가하려면 환경을 선택하세요. '환경 없음'을 선택하면 어떤 프로젝트에도 속하지 않은 채 생성됩니다.",
  "environments.assignmentEnvironmentPickProject": "먼저 프로젝트를 선택하세요",
  "environments.protectedDescription": "보호된 환경",
  "environments.emptyTitle": "{name} 환경이 비어 있습니다",
  "environments.emptyBodyCreate": "새 서비스를 만들어 환경을 시작하세요.",
  "environments.emptyBodyCreateOrMove":
    "새 서비스를 만들거나 기존 서비스를 옮겨 환경을 시작하세요.",
  "environments.createNewService": "새 서비스 만들기",
  "environments.moveExistingServices": "기존 서비스 옮기기",
  "environments.noEnvGroups": "이 환경에는 환경 그룹이 없습니다.",
  "environments.settingsPageTitle": "환경 설정",
  "environments.settingsNavigation": "환경 설정 섹션",
  "environments.settingsEdit": "편집",
  "environments.settingsCardSave": "저장",
  "environments.settingsUpdateError":
    "환경을 업데이트하는 중 오류가 발생했습니다. 다시 시도하세요.",
  "environments.nameCardTitle": "이름",
  "environments.nameCardDescription": "환경의 고유한 이름",
  "environments.nameFieldLabel": "환경 이름",
  "environments.nameRequired": "환경 이름은 필수입니다",
  "environments.nameInUse":
    "이 프로젝트의 다른 환경에서 이미 사용 중인 이름입니다",
  "environments.permissionsCardTitle": "권한",
  "environments.permissionsDefaultBody":
    "기본적으로 모든 팀 구성원이 리소스를 삭제 및 일시 중지하고, 서비스를 이동하고, 데이터베이스 네트워킹을 관리할 수 있습니다.",
  "environments.permissionsProtectedBody":
    "{protectedEnvironment}으로 지정하면 관리자만 리소스를 삭제 및 일시 중지하고, 서비스를 이동하고, 데이터베이스 네트워킹을 관리할 수 있습니다.",
  "environments.permissionsProtectedLink": "보호된 환경",
  "environments.permissionsLegend": "환경 권한",
  "environments.permissionsDefault": "기본",
  "environments.permissionsDefaultHint": "스테이징 및 개발용",
  "environments.permissionsProtected": "보호됨",
  "environments.permissionsProtectedHint": "프로덕션에 적합",
  "environments.removeRestrictionsTitle": "제한 해제",
  "environments.removeProtectionBody":
    "{name} 환경의 제한을 해제하면 모든 팀 구성원이 파괴적인 작업을 수행할 수 있습니다. 정말 진행하시겠습니까?",
  "environments.removeRestrictionsConfirm": "예, 제한을 해제합니다",
  "environments.connectionsNavLabel": "연결",
  "environments.connectionsCardTitle": "환경 간 연결",
  "environments.connectionsBody":
    "이 환경의 서비스 간 트래픽은 허용하면서 프라이빗 네트워크 트래픽이 환경 경계를 넘지 못하게 합니다.",
  "environments.connectionsBodyOutside":
    "이 환경의 서비스는 환경 외부의 bex 서비스와 통신할 수 없습니다.",
  "environments.connectionsLegend": "환경 간 연결",
  "environments.connectionsAllowed": "허용됨",
  "environments.connectionsAllowedHint": "새 환경의 기본값",
  "environments.connectionsBlocked": "차단됨",
  "environments.connectionsBlockedHint": "프로덕션 환경에 권장",
  "environments.connectionsPaywall":
    "{plan} 요금제로 업그레이드하면 환경 간 연결을 차단할 수 있습니다.",
  "environments.permissionsPaywall":
    "보호된 환경과 팀 협업은 {plan} 요금제에서 사용할 수 있습니다.",
  "environments.upgrade": "업그레이드",
  "environments.isolateTitle": "연결 제한",
  "environments.isolateDescription":
    "{environment}의 연결을 격리할지 확인하세요",
  "environments.isolateRestrictBody":
    "이 환경 외부의 bex 서비스와 주고받는 프라이빗 네트워크 트래픽을 차단합니다. 경계를 넘는 트래픽에 의존하는 서비스가 중단될 수 있습니다.",
  "environments.isolateRestrictRestart":
    "이미 열려 있는 네트워크 연결은 영향을 받지 않습니다. 기존 연결을 모두 닫으려면 이 환경의 서비스를 다시 시작하세요.",
  "environments.isolateRemoveBody":
    "이 환경 외부의 bex 서비스와 주고받는 프라이빗 네트워크 트래픽이 더 이상 차단되지 않습니다.",
  "environments.isolateQuestion": "정말 진행하시겠습니까?",
  "environments.isolationBlockedToast": "{name}의 환경 간 연결을 차단했습니다.",
  "environments.isolationAllowedToast": "{name}의 환경 간 연결을 허용했습니다.",
  "environments.menuBlockConnections": "환경 간 연결 차단",
  "environments.menuBlockConnectionsHint":
    "프라이빗 네트워크 트래픽이 환경 경계를 넘지 못하게 합니다.",
  "environments.menuUpgradeToUnlock": "{upgrade}하여 이 기능을 사용하세요",
  "environments.envGroupsCardTitle": "환경 그룹",
  "environments.envGroupsNew": "새 환경 그룹",
  "environments.envGroupsSearch": "환경 그룹 검색",
  "environments.envGroupsNone": "환경 그룹을 찾을 수 없습니다",
  "environments.networkingCardTitle": "네트워킹",
  "environments.ipAllowListMoveUp": "{cidr} 위로 이동",
  "environments.ipAllowListMoveDown": "{cidr} 아래로 이동",
  "environments.ipAllowListAllowsAll": "모든 소스 IP에 개방",
  "environments.ipAllowListSaved": "{name}의 인바운드 IP 규칙을 저장했습니다.",
  "environments.deleteCardTitle": "환경 삭제",
  "environments.deleteCardDescription":
    "이 환경과 그 안의 서비스가 영구적으로 삭제됩니다. 이 작업은 되돌릴 수 없습니다.",
  "environments.deleteLastEnvironment":
    "프로젝트에는 환경이 하나 이상 있어야 하므로 이 환경은 삭제할 수 없습니다. 대신 {project}를 삭제하는 것을 고려하세요.",
  "environments.deleteLastEnvironmentProject": "프로젝트",
  "environments.deleteButton": "환경 삭제",
  "environments.deleteDialogBody":
    "이 환경은 모든 서비스와 함께 영구적으로 삭제됩니다. 유지하려는 서비스가 있다면 먼저 환경 밖으로 옮기세요.",
  "environments.deleteDialogEnvGroupsKept":
    "이 환경의 환경 그룹은 삭제되지 않고 미할당 상태가 됩니다. 더 이상 이 환경이나 프로젝트에 속하지 않으며 환경 그룹 아래에 그대로 남습니다.",
  "environments.deleteFailed":
    "환경을 삭제하지 못했습니다. 잠시 후 다시 시도하세요. 죄송합니다!",
  "environments.deleteLastEnvironmentRefused":
    "프로젝트의 마지막 환경은 삭제할 수 없습니다. 프로젝트 전체는 삭제할 수 있습니다.",
  "environments.deleteDefaultSandboxGroupRefused":
    "이 환경에는 기본 샌드박스 그룹이 포함되어 있습니다. 먼저 다른 그룹을 기본값으로 설정하세요.",
  "environments.deleteCardDenied": "환경 삭제",
  "environments.protectedDeleteAdminOnly":
    "보호된 환경 또는 네트워크 격리나 인바운드 IP 규칙이 있는 환경은 관리자만 삭제할 수 있습니다.",
  "environments.newMenuTrigger": "새로 만들기",
  "environments.newMenuCreateNew": "새로 만들기",
  "environments.newMenuEnvGroup": "환경 그룹",
  "environments.serviceLimitTitle": "Pro 플랜으로 더 많은 서비스를 만드세요",
  "environments.serviceLimitBody":
    "업그레이드하면 서비스를 무제한으로 만들고 Pro 플랜의 모든 기능을 사용할 수 있습니다.",
  "environments.noEnvGroupsBody":
    "환경 그룹은 {name} 안의 여러 서비스에서 함께 쓸 수 있는 환경 변수와 시크릿 파일의 모음입니다.",
  "environments.chooserTitle": "새 {type} 만들기",
  "environments.chooserTypeService": "서비스",
  "environments.chooserDescription": "만들 서비스 유형을 선택하세요",
  "environments.chooserPageTitle": "새 서비스 추가",
  "environments.chooserCard.static_site.title": "Static Sites",
  "environments.chooserCard.static_site.description":
    "글로벌 CDN으로 제공되는 정적 콘텐츠입니다. 프런트엔드, 블로그, 콘텐츠 사이트에 적합합니다.",
  "environments.chooserCard.web_service.title": "Web Services",
  "environments.chooserCard.web_service.description":
    "동적 웹 앱입니다. 풀스택 앱, API 서버, 모바일 백엔드에 적합합니다.",
  "environments.chooserCard.private_service.title": "Private Services",
  "environments.chooserCard.private_service.description":
    "사설 네트워크에서 호스팅되는 웹 앱으로, 다른 bex 서비스에서만 접근할 수 있습니다.",
  "environments.chooserCard.background_worker.title": "Background Workers",
  "environments.chooserCard.background_worker.description":
    "비동기 작업을 처리하는 장기 실행 서비스로, 보통 작업 큐에서 작업을 가져옵니다.",
  "environments.chooserCard.background_worker.link": "새 Worker",
  "environments.chooserCard.background_worker.type": "Worker",
  "environments.chooserCard.cron_job.title": "Cron Jobs",
  "environments.chooserCard.cron_job.description":
    "주기적인 일정에 따라 실행되는 단기 작업입니다.",
  "environments.chooserCard.postgres.title": "Postgres",
  "environments.chooserCard.postgres.description":
    "관계형 데이터 저장소입니다. 특정 시점 복구, 읽기 복제본, 고가용성을 지원합니다.",
  "environments.chooserCard.keyvalue.title": "Key Value",
  "environments.chooserCard.keyvalue.description":
    "관리형 Redis® 호환 저장소입니다. 공유 캐시, 메시지 브로커, 작업 큐로 사용하기에 적합합니다.",
  "environments.chooserCard.keyvalue.link": "새 Key Value 인스턴스",
  "environments.chooserCard.keyvalue.type": "Key Value 인스턴스",
  "environments.chooserCard.sandbox-group.title": "샌드박스 그룹",
  "environments.chooserCard.sandbox-group.description":
    "신뢰할 수 없는 코드를 실행하기 위한 격리된 임시 컴퓨팅 환경입니다.",
  "environments.movedServiceUngrouped":
    "{name}을(를) 그룹 해제 상태로 옮겼습니다.",
  "environments.movedServicesUngrouped_other":
    "서비스 {count}개를 그룹 해제 상태로 옮겼습니다.",
  "environments.movedServiceIntoNewProject":
    "{name}을(를) 새 프로젝트 {project}(으)로 옮겼습니다.",
  "environments.movedServicesIntoNewProject_other":
    "서비스 {count}개를 새 프로젝트 {project}(으)로 옮겼습니다.",
  "environments.movedServiceIntoNewEnvironment":
    "{name}을(를) 새 환경 {environment}(으)로 옮겼습니다.",
  "environments.movedServicesIntoNewEnvironment_other":
    "서비스 {count}개를 새 환경 {environment}(으)로 옮겼습니다.",
};

export default koEnvironments;
