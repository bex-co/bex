const koEnvGroups: Record<string, string> = {
  "envGroups.resourceType": "환경 그룹",
  "envGroups.pageTitle": "환경 그룹",
  "envGroups.pageDescription":
    "서비스 간에 환경 변수와 시크릿 파일을 공유합니다.",
  "envGroups.newButton": "새 환경 그룹",
  "envGroups.createVarsTitle": "환경 변수",
  "envGroups.createVarsDescription":
    "고정 값을 설정하거나 생성 시 강력한 시크릿을 생성합니다.",
  "envGroups.varKeyLabel": "키",
  "envGroups.varKeyPlaceholder": "API_TOKEN",
  "envGroups.varValueLabel": "값",
  "envGroups.varValuePlaceholder": "시크릿 값",
  "envGroups.generateValue": "생성",
  "envGroups.addInitialVar": "환경 변수 추가",
  "envGroups.importEnv": ".env에서 가져오기",
  "envGroups.createFilesTitle": "시크릿 파일",
  "envGroups.createFilesDescription":
    "파일은 암호화되어 /etc/secrets 아래에 마운트됩니다.",
  "envGroups.fileNameLabel": "파일 이름",
  "envGroups.fileNamePlaceholder": "credentials.json",
  "envGroups.fileContentLabel": "내용",
  "envGroups.fileContentPlaceholder": "파일 내용",
  "envGroups.addInitialFile": "시크릿 파일 추가",
  "envGroups.servicesLoading": "워크스페이스 서비스를 불러오는 중…",
  "envGroups.invalidInitialContents":
    "그룹을 생성하기 전에 위에 표시된 변수와 파일을 수정하세요.",
  "envGroups.nameLabel": "그룹 이름",
  "envGroups.namePlaceholder": "shared-production",
  "envGroups.invalidName": "그룹 이름을 입력하세요.",
  "envGroups.cancel": "취소",
  "envGroups.createSubmit": "환경 그룹 생성",
  "envGroups.emptyTitle": "환경 그룹이 없습니다.",
  "envGroups.emptyBody":
    "서비스에 연결하기 전에 공유 구성을 관리할 그룹을 만드세요.",
  "envGroups.serviceCount_other": "연결된 서비스 {count}개",
  "envGroups.metadataTitle": "그룹 메타데이터",
  "envGroups.ownerLabel": "소유자",
  "envGroups.environmentLabel": "환경",
  "envGroups.workspaceLabel": "워크스페이스",
  "envGroups.workspaceScope": "워크스페이스 (환경 없음)",
  "envGroups.environmentLookupLoading": "환경을 불러오는 중…",
  "envGroups.environmentLookupFailed": "환경을 불러오지 못했습니다",
  "envGroups.unknownEnvironment": "알 수 없는 환경 ({id})",
  "envGroups.createdAtLabel": "생성",
  "envGroups.updatedAtLabel": "업데이트",
  "envGroups.availabilityLabel": "상태",
  "envGroups.availabilityBusy": "저장 진행 중 — 잠시 후 다시 시도하세요",
  "envGroups.availabilityRepairRequired":
    "복구가 필요합니다 — 계속되면 {support}하세요",
  "envGroups.unavailableTitle": "환경 그룹을 사용할 수 없습니다",
  "envGroups.unavailableBody":
    "이 배포에는 시크릿 저장소가 구성되어 있지 않습니다.",
  "envGroups.forbiddenTitle": "권한이 없습니다",
  "envGroups.forbiddenBody": "환경 그룹을 보거나 관리할 권한이 없습니다.",
  "envGroups.genericTitle": "환경 그룹을 불러오지 못했습니다",
  "envGroups.genericBody": "문제가 발생했습니다. 다시 시도하세요.",
  "envGroups.errorTitle": "그룹 내용을 불러오지 못했습니다",
  "envGroups.errorBody": "문제가 발생했습니다. 다시 시도하세요.",
  "envGroups.backToList": "환경 그룹으로 돌아가기",
  "envGroups.renameButton": "이름 변경",
  "envGroups.manageButton": "관리",
  "envGroups.moveButton": "그룹 이동",
  "envGroups.moveTitle": "환경 그룹 이동",
  "envGroups.moveDescription":
    "호환되는 환경을 선택하거나 이 그룹을 워크스페이스 범위로 되돌립니다.",
  "envGroups.moveSubmit": "그룹 이동",
  "envGroups.moveSuccess": "환경 그룹을 이동했습니다",
  "envGroups.moveSuccessEnvironment":
    "{name}을(를) {project}의 {environment} 환경으로 이동했습니다.",
  "envGroups.moveSuccessWorkspace":
    "{name}을(를) {workspace}(으)로 이동했습니다.",
  "envGroups.moveError": "그룹을 이동하지 못했습니다",
  "envGroups.cloneButton": "그룹 복제",
  "envGroups.cloneEnvGroupButton": "환경 그룹 복제",
  "envGroups.cloneTitle": "환경 그룹 복제",
  "envGroups.cloneDescription":
    "변수와 파일을 새 그룹에 복사합니다. 서비스 연결은 복사되지 않습니다.",
  "envGroups.cloneSubmit": "그룹 복제",
  "envGroups.cloneSuccess": "{name} 복제 완료",
  "envGroups.cloneSuccessEnvironment":
    "{name}을(를) {project}의 {environment} 환경에 {cloneName}(으)로 복제했습니다.",
  "envGroups.cloneSuccessWorkspace":
    "{name}을(를) {workspace}에 {cloneName}(으)로 복제했습니다.",
  "envGroups.cloneError": "그룹을 복제하지 못했습니다",
  "envGroups.environmentPlaceholder": "환경 선택",
  "envGroups.renameTitle": "환경 그룹 이름 변경",
  "envGroups.renameDescription":
    "이름을 바꿔도 그룹의 변수, 파일, 서비스 연결은 유지됩니다.",
  "envGroups.renameSubmit": "이름 저장",
  "envGroups.deleteButton": "그룹 삭제",
  "envGroups.deleteTitle": "환경 그룹 삭제",
  "envGroups.deleteDescription":
    "이 작업은 되돌릴 수 없습니다. 이 환경 그룹을 삭제하시겠습니까?",
  "envGroups.deleteDescriptionLinked":
    "이 작업은 되돌릴 수 없습니다. 이 그룹을 삭제하면 연결된 모든 서비스가 이 그룹에 더 이상 접근할 수 없습니다. 자동 배포가 켜진 연결된 서비스에는 배포도 시작됩니다. 이 환경 그룹을 삭제하시겠습니까?",
  "envGroups.deletePrompt": "확인하려면 아래에 {phrase}을(를) 입력하세요.",
  "envGroups.deleteConfirm": "환경 그룹 삭제",
  "envGroups.varsTitle": "환경 변수",
  "envGroups.varsDescription":
    "값은 암호화되어 연결된 모든 서비스에 적용됩니다.",
  "envGroups.varsEmptyTitle": "환경 변수가 없습니다",
  "envGroups.varsEmptyBody":
    "지금 변수를 추가하세요. 그룹을 먼저 연결할 필요는 없습니다.",
  "envGroups.varDeleteConfirmBody":
    "연결된 서비스는 이 변수 없이 다시 배포됩니다. 단, 자동 배포가 꺼진 저장소 기반 서비스는 현재 릴리스를 계속 제공하다가 다음 배포 때 변경 사항을 적용합니다.",
  "envGroups.filesTitle": "시크릿 파일",
  "envGroups.filesDescription":
    "암호화된 파일이 연결된 모든 서비스의 /etc/secrets에 마운트됩니다.",
  "envGroups.varsHiddenTitle": "환경 변수가 숨겨져 있습니다",
  "envGroups.filesHiddenTitle": "시크릿 파일이 숨겨져 있습니다",
  "envGroups.contentsHidden": "변수와 시크릿 파일이 숨겨져 있습니다.",
  "envGroups.countHidden": "숨김",
  "envGroups.filesEmptyTitle": "시크릿 파일이 없습니다",
  "envGroups.filesEmptyBody":
    "지금 파일을 추가하세요. 그룹을 먼저 연결할 필요는 없습니다.",
  "envGroups.fileDeleteConfirmBody":
    "연결된 서비스는 이 파일 없이 다시 배포됩니다. 단, 자동 배포가 꺼진 저장소 기반 서비스는 현재 릴리스를 계속 제공하다가 다음 배포 때 변경 사항을 적용합니다.",
  "envGroups.servicesTitle": "연결된 서비스",
  "envGroups.servicesDescription":
    "연결하거나 연결을 해제하면 서비스 구성이 변경됩니다. 자동 배포가 꺼진 저장소 기반 서비스는 다음 배포 때 변경 사항을 적용하고, 그 외 모든 서비스는 지금 배포됩니다.",
  "envGroups.selectService": "서비스 선택",
  "envGroups.linkButton": "서비스 연결",
  "envGroups.unlinkButton": "연결 해제",
  "envGroups.unlinkServiceAria": "{name} 연결 해제",
  "envGroups.noLinkedServices":
    "이 그룹은 아직 어떤 서비스에도 연결되어 있지 않습니다. 그래도 자유롭게 편집할 수 있습니다.",
  "envGroups.servicesLoadError":
    "워크스페이스 서비스를 불러오지 못했습니다. 기존 연결은 아래에 그대로 표시됩니다.",
  "envGroups.incompatibleLink": "이 그룹의 환경 밖에서 연결됨",
  "envGroups.searchPlaceholder": "환경 그룹 검색",
  "envGroups.searchLabel": "이름 또는 ID로 환경 그룹 검색",
  "envGroups.resetSearch": "검색 초기화",
  "envGroups.noMatchesTitle": "일치하는 환경 그룹이 없습니다",
  "envGroups.noMatchesBody":
    "다른 이름 또는 ID를 입력하거나 검색을 초기화하세요.",
  "envGroups.colName": "환경 그룹 이름",
  "envGroups.colEnvironment": "환경",
  "envGroups.colEnvVars": "환경 변수",
  "envGroups.colSecretFiles": "시크릿 파일",
  "envGroups.colUpdated": "업데이트",
  "envGroups.rolloutNote":
    "변경 사항을 적용하기 위해 연결된 서비스를 다시 배포하는 중입니다. 단, 자동 배포가 꺼진 저장소 기반 서비스는 다음 배포 때 적용합니다.",
  "envGroups.linkChangeNote":
    "서비스 구성이 변경되었습니다. 자동 배포가 꺼진 저장소 기반 서비스는 다음 배포 때 적용하고, 그 외 서비스는 지금 배포됩니다.",
  "envGroups.unlinkChangeNote":
    "서비스 구성이 변경되었습니다. 자동 배포가 꺼진 저장소 기반 서비스는 다음 배포 때 적용하고, 그 외 서비스는 지금 배포됩니다.",
  "envGroups.createSuccess": "{name} 생성 완료",
  "envGroups.createError": "{name}을(를) 생성하지 못했습니다",
  "envGroups.renameSuccess": "{name}(으)로 이름을 변경했습니다",
  "envGroups.renameError": "그룹 이름을 변경하지 못했습니다",
  "envGroups.deleteSuccess": "{name}을(를) 삭제했습니다.",
  "envGroups.deleteError": "그룹을 삭제하지 못했습니다",
  "envGroups.linkSuccess": "서비스를 연결했습니다",
  "envGroups.linkError": "서비스를 연결하지 못했습니다",
  "envGroups.unlinkSuccess": "서비스 연결을 해제했습니다",
  "envGroups.unlinkError": "서비스 연결을 해제하지 못했습니다",
  "envGroups.linkedToService": "{name}을(를) 이 서비스에 연결했습니다.",
  "envGroups.linkedToWebService": "{name}을(를) 이 Web Service에 연결했습니다.",
  "envGroups.linkedToPrivateService":
    "{name}을(를) 이 Private Service에 연결했습니다.",
  "envGroups.linkedToBackgroundWorker":
    "{name}을(를) 이 Background Worker에 연결했습니다.",
  "envGroups.linkedToCronJob": "{name}을(를) 이 Cron Job에 연결했습니다.",
  "envGroups.linkedToStaticSite": "{name}을(를) 이 Static Site에 연결했습니다.",
  "envGroups.linkedToBuildSource": "{name}을(를) 이 빌드 소스에 연결했습니다.",
  "envGroups.unlinkedFromService":
    "{name}을(를) 이 서비스에서 연결 해제했습니다.",
  "envGroups.unlinkedFromWebService":
    "{name}을(를) 이 Web Service에서 연결 해제했습니다.",
  "envGroups.unlinkedFromPrivateService":
    "{name}을(를) 이 Private Service에서 연결 해제했습니다.",
  "envGroups.unlinkedFromBackgroundWorker":
    "{name}을(를) 이 Background Worker에서 연결 해제했습니다.",
  "envGroups.unlinkedFromCronJob":
    "{name}을(를) 이 Cron Job에서 연결 해제했습니다.",
  "envGroups.unlinkedFromStaticSite":
    "{name}을(를) 이 Static Site에서 연결 해제했습니다.",
  "envGroups.unlinkedFromBuildSource":
    "{name}을(를) 이 빌드 소스에서 연결 해제했습니다.",
  "envGroups.triggeringDeploy": "배포를 시작합니다.",
  "envGroups.triggeringBuild": "빌드를 시작합니다.",
  "envGroups.triggeringLinkedDeploys": "연결된 각 리소스의 배포를 시작합니다.",
  "envGroups.linkRefused":
    "{name}을(를) {service}에 연결하지 못했습니다. 새로고침 후 다시 시도해 보세요.",
  "envGroups.unlinkRefused":
    "{name}을(를) {service}에서 연결 해제하지 못했습니다. 새로고침 후 다시 시도해 보세요.",
  "envGroups.deployNotTriggered": "배포를 시작하지 못했습니다. {reason}",
  "envGroups.buildNotTriggered": "빌드를 시작하지 못했습니다. {reason}",
  "envGroups.linkedDeploysNotTriggered":
    "하나 이상의 배포를 시작하지 못했습니다. {reason}",
  "envGroups.varSaveSuccess": "{key} 저장 완료",
  "envGroups.varsSaveSuccess": "환경 변수를 저장했습니다",
  "envGroups.varsSaveError": "환경 변수를 저장하지 못했습니다",
  "envGroups.varSaveError": "{key}을(를) 저장하지 못했습니다",
  "envGroups.varDeleteSuccess": "{key} 제거 완료",
  "envGroups.varDeleteError": "{key}을(를) 제거하지 못했습니다",
};

export default koEnvGroups;
