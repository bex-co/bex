const koBuildSources: Record<string, string> = {
  "buildSources.pageTitle": "빌드 소스",
  "buildSources.pageDescription":
    "Git 저장소 또는 Docker 이미지에서 한 번 빌드하고 여러 서비스에 아티팩트를 배포하세요.",
  "buildSources.resourceType": "빌드 소스",
  "buildSources.newButton": "새 빌드 소스",
  "buildSources.backToList": "빌드 소스 목록으로 돌아가기",
  "buildSources.viewAll": "모두 보기",
  "buildSources.viewBuildSources": "빌드 소스 보기",
  "buildSources.emptyTitle": "아직 빌드 소스가 없습니다",
  "buildSources.emptyDescription":
    "빌드 소스를 만들어 Web Service, Private Service, Background Worker, Cron Job에서 단일 Git 빌드나 Docker 이미지를 공유하세요.",
  "buildSources.refreshError":
    "빌드 소스를 새로고침하지 못했습니다. 캐시된 결과를 표시합니다.",
  "buildSources.searchPlaceholder":
    "이름, 저장소, 이미지 또는 프로젝트로 검색…",
  "buildSources.searchLabel": "빌드 소스 검색",
  "buildSources.resetFilters": "필터 초기화",
  "buildSources.filterKindLabel": "소스 유형별 필터",
  "buildSources.filterAll": "전체",
  "buildSources.kindGit": "Git",
  "buildSources.kindImage": "Docker 이미지",
  "buildSources.noMatchesTitle": "일치하는 빌드 소스가 없습니다",
  "buildSources.noMatchesDescription":
    "검색어를 바꾸거나 소스 유형 필터를 해제해 보세요.",
  "buildSources.colName": "이름",
  "buildSources.colSource": "소스",
  "buildSources.colLinkedServices": "연결된 서비스",
  "buildSources.colProject": "프로젝트",
  "buildSources.colUpdated": "업데이트됨",
  "buildSources.copyId": "빌드 소스 ID 복사",
  "buildSources.copied": "복사됨",
  "buildSources.copyError": "복사하지 못했습니다",
  "buildSources.linkedServicesCount_other": "서비스 {count}개",
  "buildSources.workspaceScope": "워크스페이스",
  "buildSources.createTitle": "새 빌드 소스",
  "buildSources.createDescription":
    "여러 서비스가 함께 배포할 수 있는 공유 Git 저장소 빌드 또는 Docker 이미지를 구성합니다.",
  "buildSources.createSubmit": "빌드 소스 만들기",
  "buildSources.createSuccess": '"{name}" 빌드 소스를 만들었습니다',
  "buildSources.createError":
    "빌드 소스를 만들지 못했습니다. 다시 시도해 주세요.",
  "buildSources.updateSuccess": '"{name}" 빌드 소스를 업데이트했습니다',
  "buildSources.updateError":
    "빌드 소스를 업데이트하지 못했습니다. 다시 시도해 주세요.",
  "buildSources.deleteSuccess": '"{name}" 빌드 소스를 삭제했습니다',
  "buildSources.deleteError":
    "빌드 소스를 삭제하지 못했습니다. 다시 시도해 주세요.",
  "buildSources.triggerBuildError":
    "빌드를 시작하지 못했습니다. 다시 시도해 주세요.",
  "buildSources.createPermissionDenied":
    "빌드 소스를 만들려면 이 워크스페이스에서 Developer 또는 Admin 권한이 필요합니다.",
  "buildSources.createBlockedSource":
    "계속하려면 Git 저장소 또는 Docker 이미지를 선택하세요.",
  "buildSources.partiallyLinkedTitle":
    "빌드 소스는 생성되었지만 일부 서비스 연결에 실패했습니다",
  "buildSources.partiallyLinkedDescription":
    "빌드 소스 {id}가 생성되었지만 선택한 모든 서비스를 연결하지 못했습니다.",
  "buildSources.partiallyLinkedSucceeded": "연결됨: {services}",
  "buildSources.partiallyLinkedFailed": "연결 실패: {service}",
  "buildSources.fieldSource": "소스",
  "buildSources.fieldSourceDescription":
    "연결된 GitHub 저장소, 공개 Git URL 또는 기존 Docker 이미지를 선택하세요.",
  "buildSources.fieldName": "이름",
  "buildSources.fieldNameDescription":
    "이 워크스페이스 내에서 고유한 이름입니다.",
  "buildSources.fieldNamePlaceholder": "my-shared-api",
  "buildSources.errorNameTaken":
    '"{name}" 이름의 빌드 소스가 이 워크스페이스에 이미 있습니다.',
  "buildSources.errorNameRequired": "이름은 필수입니다",
  "buildSources.errorBuildCommandRequired": "빌드 명령은 필수입니다",
  "buildSources.fieldProject": "프로젝트",
  "buildSources.fieldProjectDescription":
    "선택적으로 이 빌드 소스를 단일 프로젝트로 제한합니다.",
  "buildSources.fieldProjectNone": "없음 (워크스페이스 전체)",
  "buildSources.fieldRuntime": "런타임",
  "buildSources.fieldRuntimeDescription":
    "네이티브 런타임 또는 Docker를 선택하세요.",
  "buildSources.fieldBranch": "브랜치",
  "buildSources.fieldBranchDescription":
    "빌드할 Git 브랜치입니다. 비워 두면 저장소 기본 브랜치를 사용합니다.",
  "buildSources.fieldGitRegistryDescription":
    "Docker 빌드 중 비공개 베이스 이미지를 가져올 때 사용할 선택 자격 증명입니다.",
  "buildSources.fieldEnvGroups": "빌드 시 환경 그룹",
  "buildSources.fieldEnvGroupsDescription":
    "워크스페이스 수준 환경 그룹을 빌드 시점에 연결합니다. 특정 환경에 속한 그룹은 선택할 수 없습니다.",
  "buildSources.fieldEnvGroupsEmpty":
    "사용 가능한 워크스페이스 수준 환경 그룹이 없습니다.",
  "buildSources.linkServicesTitle": "기존 서비스 연결",
  "buildSources.linkServicesDescription":
    "기존 Web Service, Private Service, Background Worker 또는 Cron Job을 선택적으로 연결합니다. Static Site는 빌드 소스를 사용할 수 없습니다.",
  "buildSources.linkServicesEmpty":
    "이 워크스페이스에 아직 연결할 수 있는 서비스가 없습니다.",
  "buildSources.projectSectionTitle": "빌드 소스",
  "buildSources.projectLoadError":
    "이 프로젝트의 빌드 소스를 불러오지 못했습니다.",
  "buildSources.projectEmptyDescription":
    "이 프로젝트에 연결된 빌드 소스가 아직 없습니다.",
  "buildSources.viewBuildSource": "빌드 소스 열기",
  "buildSources.detailTabsLabel": "빌드 소스 섹션",
  "buildSources.tabBuilds": "빌드",
  "buildSources.tabServices": "서비스",
  "buildSources.tabEnvironment": "환경",
  "buildSources.tabSettings": "설정",
  "buildSources.triggerResultSkippedTitle_other":
    "연결된 서비스 {count}개를 건너뛰었습니다",
  "buildSources.skippedReasonSuspended": "일시 중지됨",
  "buildSources.buildStatusSucceeded": "성공",
  "buildSources.buildStatusFailed": "실패",
  "buildSources.buildStatusCanceled": "취소됨",
  "buildSources.buildStatusInProgress": "빌드 중",
  "buildSources.buildStatusCreated": "대기 중",
  "buildSources.buildStatusUnknown": "알 수 없음",
  "buildSources.buildsEmptyTitle": "아직 빌드가 없습니다",
  "buildSources.buildsEmptyGitDescription":
    "수동으로 빌드를 트리거하거나 추적 브랜치에 푸시하여 첫 빌드 아티팩트를 만드세요.",
  "buildSources.buildsEmptyImageDescription":
    "Docker 이미지 빌드 소스는 연결된 서비스가 배포될 때 이미지 리비전을 기록합니다.",
  "buildSources.buildsRefreshError":
    "빌드 목록을 새로고침하지 못했습니다. 캐시된 결과를 표시합니다.",
  "buildSources.buildsLoadMore": "빌드 더 불러오기",
  "buildSources.colBuildId": "빌드 ID",
  "buildSources.colStatus": "상태",
  "buildSources.colArtifact": "커밋 / 이미지",
  "buildSources.colDuration": "소요 시간",
  "buildSources.colDeploys": "배포",
  "buildSources.colStarted": "시작 시간",
  "buildSources.buildDeploysCount_other": "배포 {count}개",
  "buildSources.buildSkippedCount_other": "건너뜀 {count}개",
  "buildSources.backToBuilds": "빌드 목록으로 돌아가기",
  "buildSources.copyBuildId": "빌드 ID 복사",
  "buildSources.buildDetailSubtitle": "{name}의 빌드",
  "buildSources.buildDetailRefreshError":
    "빌드 세부 정보를 새로고침하지 못했습니다. 마지막으로 불러온 상태를 표시합니다.",
  "buildSources.factStarted": "시작 시간",
  "buildSources.factCommit": "커밋",
  "buildSources.copyImageReference": "이미지 참조 복사",
  "buildSources.factArtifact": "아티팩트",
  "buildSources.imageBuildLogsNotice":
    "Docker 이미지 빌드 소스는 기존 이미지를 재사용하므로 빌드 로그를 생성하지 않습니다.",
  "buildSources.servicesTabTitle": "연결된 서비스",
  "buildSources.servicesTabDescription":
    "이 빌드 소스에 연결된 서비스는 해당 빌드에서 생성된 아티팩트를 배포합니다.",
  "buildSources.servicesEmptyTitle": "연결된 서비스 없음",
  "buildSources.servicesEmptyDescription":
    "기존 Web Service, Private Service, Background Worker 또는 Cron Job을 연결해 이 소스의 빌드를 공유하세요.",
  "buildSources.autoDeployOn": "자동 배포 켜짐",
  "buildSources.autoDeployOff": "자동 배포 꺼짐",
  "buildSources.changeOrUnlinkSource": "소스 변경",
  "buildSources.envImageUnsupportedTitle":
    "Docker 이미지 소스에서는 빌드 시점 환경을 사용할 수 없습니다",
  "buildSources.envImageUnsupportedBody":
    "빌드 시점 환경 변수와 시크릿 파일은 Git 기반 빌드 소스에서만 지원됩니다.",
  "buildSources.envSaveNote":
    "저장만 하기는 다음 빌드에 변경 사항을 적용합니다. 저장 후 다시 빌드는 지금 빌드를 시작합니다.",
  "buildSources.envVarsDescription":
    "이 빌드 소스의 빌드 중에 사용할 수 있습니다. 변경 사항은 다음 빌드에 적용됩니다.",
  "buildSources.envVarsEmptyBody":
    "이 빌드 소스의 빌드에서 사용할 변수를 추가하세요.",
  "buildSources.envVarsForbiddenBody":
    "이 빌드 소스의 환경 변수를 볼 권한이 없습니다.",
  "buildSources.secretFilesEmptyBody":
    "이 빌드 소스의 빌드에서 읽을 파일을 추가하세요.",
  "buildSources.secretFilesForbiddenBody":
    "이 빌드 소스의 시크릿 파일을 볼 권한이 없습니다.",
  "buildSources.secretFileDialogDescription":
    "다음 빌드부터 이 빌드 소스의 빌드가 /etc/secrets에서 이 파일을 읽을 수 있습니다.",
  "buildSources.secretFileDialogDescriptionDocker":
    "다음 빌드부터 Docker 빌드가 빌드 컨텍스트의 루트에서 이 파일을 찾을 수 있습니다. 이미지에 포함되지 않도록 .dockerignore에 나열하세요.",
  "buildSources.envGroupsPanelDescription":
    "빌드 시점에 연결되는 워크스페이스 수준 환경 그룹입니다. 변경 사항은 배포 없이 다음 빌드에 적용됩니다.",
  "buildSources.envGroupsNoneLinked":
    "이 빌드 소스에 연결된 환경 그룹이 없습니다.",
  "buildSources.settingsIdentityTitle": "식별자 및 범위",
  "buildSources.settingsIdentityDescription":
    "이 빌드 소스의 변경할 수 없는 식별자와 범위입니다.",
  "buildSources.settingsFieldId": "빌드 소스 ID",
  "buildSources.settingsConfigTitle": "빌드 구성",
  "buildSources.settingsNoBuildNote":
    "설정을 저장해도 자동으로 빌드가 시작되지 않습니다.",
  "buildSources.settingsFieldRepoUrl": "리포지토리 URL",
  "buildSources.settingsInvalidRepoUrl":
    "유효한 Git 리포지토리 URL을 입력하세요.",
  "buildSources.settingsInvalidImageUrl":
    "유효한 Docker 이미지 참조를 입력하세요.",
  "buildSources.settingsSaveButton": "변경 사항 저장",
  "buildSources.settingsSaving": "저장 중…",
  "buildSources.dangerZoneTitle": "위험 구역",
  "buildSources.dangerZoneDescription":
    "이 빌드 소스와 빌드 시점 구성을 영구적으로 삭제합니다. 이 작업은 되돌릴 수 없습니다.",
  "buildSources.deleteBlockedTitle_other":
    "삭제하기 전에 {count}개 서비스의 연결을 해제하세요",
  "buildSources.deleteBlockedDescription":
    "서비스가 참조하고 있는 빌드 소스는 삭제할 수 없습니다. 먼저 연결된 각 서비스를 다른 소스로 전환하세요:",
  "buildSources.deleteButton": "빌드 소스 삭제",
  "buildSources.deleteConfirmTitle": '"{name}"을(를) 삭제하시겠습니까?',
  "buildSources.deleteConfirmBody":
    "이 빌드 소스와 빌드 시점 환경이 영구적으로 삭제됩니다. 빌드 기록과 구성은 복구할 수 없습니다.",
  "buildSources.deleteConfirmPrompt":
    "확인하려면 아래에 {phrase}을(를) 입력하세요.",
  "buildSources.deleteConfirmButton": "빌드 소스 삭제",
  "buildSources.rebuildAndDeploy": "다시 빌드하고 배포",
  "buildSources.rebuildDialogDescription":
    "bex가 {name}의 최신 커밋을 한 번 빌드한 다음 선택한 각 서비스에 배포합니다.",
  "buildSources.linkedServicesLoading": "연결된 서비스 불러오는 중",
  "buildSources.linkedColumnBuild": "빌드",
  "buildSources.linkedThisService": "이 서비스",
  "buildSources.linkedBuildsBehind_other": "{count}개 뒤처짐",
  "buildSources.linkedSelectService": "{name}에 배포",
  "buildSources.deployResultStarting": "시작 중",
  "buildSources.deployResultStarted": "배포 시작됨",
  "buildSources.deployResultNotStarted": "시작되지 않음",
  "buildSources.deployResultQueued": "대기 중",
  "buildSources.deployQueuedReason":
    "이 서비스에 진행 중인 배포가 있습니다. 워크스페이스의 중복 배포 정책이 대기이므로 이 배포는 진행 중인 배포가 끝나면 시작됩니다.",
  "buildSources.deployNotStartedSuspended":
    "이 서비스는 일시 중지되어 배포되지 않았습니다.",
  "buildSources.deployNotStartedShutOff":
    "현재 이 서비스의 배포가 중단되어 배포되지 않았습니다.",
  "buildSources.deployNotStartedUnknown":
    "이 서비스의 배포를 시작하지 못했습니다.",
  "buildSources.deployBlockedResumeService":
    "빌드를 배포하려면 이 서비스를 재개하세요.",
  "buildSources.deployBlockedResumeCronJob":
    "빌드를 배포하려면 이 Cron Job을 재개하세요.",
  "buildSources.deployBlockedByPlatformService":
    "bex에서 이 서비스를 일시 중지했기 때문에 빌드를 배포할 수 없습니다.",
  "buildSources.deployBlockedByPlatformCronJob":
    "bex에서 이 Cron Job을 일시 중지했기 때문에 빌드를 배포할 수 없습니다.",
  "buildSources.deployBlockedSuspendedService":
    "이 서비스는 일시 중지되어 빌드를 배포할 수 없습니다.",
  "buildSources.deployBlockedSuspendedCronJob":
    "이 Cron Job은 일시 중지되어 빌드를 배포할 수 없습니다.",
  "buildSources.rebuildBuildError": "빌드를 시작하지 못했습니다.",
  "buildSources.rebuildNotStarted_other":
    "배포 {count}개가 시작되지 않았습니다.",
  "buildSources.linkedServicesLoadError":
    "이 빌드 소스에 연결된 서비스를 불러오지 못했습니다.",
  "buildSources.linkedServicesGone":
    "이 빌드 소스가 더 이상 없거나 볼 권한이 없습니다.",
  "buildSources.rebuildSubmitNone": "서비스 배포",
  "buildSources.rebuildSubmit_other": "서비스 {count}개 배포",
  "buildSources.rebuildSubmitting": "배포 시작 중",
  "buildSources.rebuildStarted_other": "배포 {count}개를 시작했습니다",
  "buildSources.rebuildQueued_other":
    "진행 중인 배포 뒤에 배포 {count}개를 대기열에 추가했습니다",
  "buildSources.rebuildStartedAndQueued_other":
    "{started}를 시작하고 {count}개를 진행 중인 배포 뒤에 대기열에 추가했습니다",
  "buildSources.rebuildStartedCount_other": "배포 {count}개",
  "buildSources.linkServices": "서비스 연결",
  "buildSources.linkCapReachedTooltip":
    "빌드 소스에는 최대 {max}개의 서비스만 연결할 수 있습니다.",
  "buildSources.linkServicesModalTitle": "서비스 연결",
  "buildSources.linkServicesModalDescription":
    '"{name}"에 연결할 서비스를 선택하세요.',
  "buildSources.linkServicesLoadError":
    "워크스페이스 서비스를 불러올 수 없습니다.",
  "buildSources.linkServicesSearchPlaceholder": "서비스 검색…",
  "buildSources.linkTableSelectAll": "연결 가능한 서비스 모두 선택",
  "buildSources.linkTableSelectService": "{name} 선택",
  "buildSources.linkTableService": "서비스",
  "buildSources.linkTableEnvironment": "환경",
  "buildSources.linkTableAutoDeploy": "자동 배포",
  "buildSources.linkTableAutoDeployOn": "켜짐",
  "buildSources.linkTableAutoDeployOff": "꺼짐",
  "buildSources.linkServicesNoEligible": "연결할 수 있는 서비스가 없습니다.",
  "buildSources.linkServicesNoSearchResults": "일치하는 서비스가 없습니다.",
  "buildSources.linkNotSeeingService": "서비스가 보이지 않나요? {summary}",
  "buildSources.ineligibleAlreadyLinkedThis": "이미 이 빌드 소스에 연결됨",
  "buildSources.ineligibleAlreadyLinkedOther": "이미 다른 빌드 소스에 연결됨",
  "buildSources.ineligibleDifferentProject": "다른 프로젝트에 있음",
  "buildSources.ineligibleNotInProject": "프로젝트에 속하지 않음",
  "buildSources.ineligibleDifferentRuntime":
    "이 빌드 소스와 다른 런타임을 사용함",
  "buildSources.ineligibleNoStartCommand": "시작 명령어가 없음",
  "buildSources.ineligibleStaticSite":
    "정적 사이트는 빌드 소스에 연결할 수 없음",
  "buildSources.ineligibleNoPermission": "이 서비스를 변경할 권한이 없습니다",
  "buildSources.linkProtectedEnvWarning":
    "빌드 소스는 보호된 환경 제어 밖에 있습니다. 이 소스에 접근할 수 있는 사람은 {environments}에 배포되는 내용에 영향을 줄 수 있습니다.",
  "buildSources.linkFooterDeploy_other": "서비스 {count}개가 즉시 배포됩니다",
  "buildSources.linkFooterDeployNone": "즉시 배포되는 서비스가 없습니다",
  "buildSources.linkServicesSubmit_other": "서비스 {count}개 연결",
  "buildSources.linkBatchLinked_other": "서비스 {count}개를 연결했습니다",
  "buildSources.linkBatchDeploying_other": "{count}개 배포 중",
  "buildSources.linkBatchAutoDeployOff_other": "{count}개 자동 배포 꺼짐",
  "buildSources.linkBatchSuspended_other": "{count}개 일시 중지됨",
  "buildSources.linkBatchFailedTitle_other":
    "서비스 {count}개를 연결하지 못했습니다",
  "buildSources.manualBuild": "수동 빌드",
  "buildSources.buildLatestCommit": "최신 커밋 빌드",
  "buildSources.buildSpecificCommit": "특정 커밋 빌드",
  "buildSources.clearCacheAndBuild": "빌드 캐시 삭제 후 빌드",
  "buildSources.buildCommitDescription":
    "어느 브랜치에서든 커밋을 선택하세요. 그런 다음 배포할 연결된 서비스를 선택하세요.",
  "buildSources.buildCommitClearCache": "빌드 캐시 지우기",
  "buildSources.buildNext": "다음",
  "buildSources.buildBack": "뒤로",
  "buildSources.buildCommitServicesDescription":
    "bex가 {name}의 커밋 {commit}을(를) 한 번 빌드한 다음 선택한 각 서비스에 배포합니다.",
  "buildSources.clearCacheServicesDescription":
    "bex가 빌드 캐시를 지우고 {name}의 최신 커밋을 한 번 빌드한 다음 선택한 각 서비스에 배포합니다.",
  "buildSources.buildAndDeploySubmit_other": "빌드 후 서비스 {count}개에 배포",
  "buildSources.buildCommitSubmit": "커밋 빌드",
  "buildSources.buildSubmit": "빌드",
  "buildSources.buildSubmittingBuild": "빌드 시작 중",
  "buildSources.commitsTitle": "커밋",
  "buildSources.commitsSearchPlaceholder": "커밋 검색…",
  "buildSources.commitsLoading": "커밋 불러오는 중",
  "buildSources.commitsLoadErrorTitle": "커밋을 불러오지 못했습니다",
  "buildSources.commitsLoadErrorBody":
    "문제가 발생했습니다. 다시 시도해 주세요.",
  "buildSources.commitsProviderErrorBody":
    "Git 제공업체에서 {branch}의 커밋을 가져오지 못했습니다. 다시 시도해 주세요.",
  "buildSources.commitsEmptyTitle": "커밋을 찾을 수 없습니다",
  "buildSources.commitsEmptyBody": "{branch}의 최근 커밋이 여기에 표시됩니다.",
  "buildSources.linkedTitle": "연결된 서비스",
  "buildSources.linkedSearchPlaceholder": "서비스 검색…",
  "buildSources.linkedColService": "서비스",
  "buildSources.linkedColTrigger": "트리거",
  "buildSources.linkedColDeployed": "배포 시각",
  "buildSources.linkedEmptyTitle": "연결된 서비스 없음",
  "buildSources.linkedEmptyBody":
    "이 빌드를 배포하는 서비스가 여기에 표시됩니다.",
  "buildSources.linkedTriggerManual": "수동",
  "buildSources.linkedTriggerAutoDeploy": "자동 배포",
  "buildSources.linkedTriggerApi": "API",
  "buildSources.linkedTriggerDeployHook": "Deploy Hook",
  "buildSources.linkedTriggerFirstDeploy": "첫 배포",
  "buildSources.linkedTriggerRollback": "롤백",
  "buildSources.linkedTriggerEnvUpdated": "환경 업데이트됨",
  "buildSources.linkedTriggerConfigUpdated": "구성 업데이트됨",
  "buildSources.linkedTriggerMaintenance": "유지 관리",
  "buildSources.linkedTriggerBlueprint": "Blueprint",
  "buildSources.linkedTriggerResumed": "재개됨",
  "buildSources.deployNoBuilds": "이 빌드 소스에는 배포할 빌드가 없습니다.",
  "buildSources.deployLatestInProgress": "최신 빌드가 아직 진행 중입니다.",
  "buildSources.deployLatestUnavailable":
    "최신 빌드는 배포할 수 없습니다. 대신 특정 빌드를 배포하세요.",
  "buildSources.deployBuildToServiceBody": "{name}에 특정 빌드를 배포합니다.",
  "buildSources.deployingBuildToast": "{name}에 빌드를 배포하는 중입니다.",
  "buildSources.deployingBuildView": "배포 보기",
};

export default koBuildSources;
