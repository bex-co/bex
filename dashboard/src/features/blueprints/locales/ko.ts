const koBlueprints: Record<string, string> = {
  "blueprints.resourceType": "Blueprint",
  "blueprints.pageTitle": "Blueprints",
  "blueprints.cardTitle": "Blueprints",
  "blueprints.colName": "이름",
  "blueprints.colRepo": "저장소",
  "blueprints.colBranch": "브랜치",
  "blueprints.colStatus": "상태",
  "blueprints.colUpdated": "마지막 업데이트",
  "blueprints.createButton": "새 Blueprint 인스턴스",
  "blueprints.createTitle": "새 Blueprint 인스턴스",
  "blueprints.createDescription":
    "render.yaml Blueprint가 포함된 저장소를 연결하여 서비스 스택 전체를 만들고 동기화하세요.",
  "blueprints.createSourceTitle": "저장소 연결",
  "blueprints.createBranchLabel": "브랜치",
  "blueprints.createBranchPlaceholder": "main",
  "blueprints.createBranchHint": "render.yaml 파일이 있는 저장소 브랜치입니다.",
  "blueprints.createPathLabel": "Blueprint 경로",
  "blueprints.createNamePlaceholder": "my-stack",
  "blueprints.createPathPlaceholder": "render.yaml",
  "blueprints.createPathHint":
    "저장소 내 Blueprint 파일의 경로입니다. .yaml/.yml 파일이면 모두 사용할 수 있습니다(예: infra/bex/stack.yaml). 기본값은 저장소 루트의 render.yaml입니다.",
  "blueprints.createNameLabel": "Blueprint 이름",
  "blueprints.createNameTaken":
    "이 워크스페이스에 {name} 이름의 Blueprint가 이미 있습니다. 다른 이름을 선택하세요.",
  "blueprints.createAction": "Blueprint 배포",
  "blueprints.createCancel": "취소",
  "blueprints.createSuccess": "Blueprint를 만들었습니다",
  "blueprints.createError": "Blueprint 생성에 실패했습니다",
  "blueprints.previewTitle": "Blueprint 구성 검토",
  "blueprints.previewSelectSource":
    "배포하기 전에 Blueprint 파일을 검토하려면 저장소와 브랜치를 선택하세요.",
  "blueprints.previewLoading": "저장소에서 {path} 파일을 가져오는 중…",
  "blueprints.previewNotFoundTitle": "Blueprint 파일을 찾을 수 없습니다",
  "blueprints.previewNotFoundBody":
    "{branch} 브랜치에서 Blueprint 파일 {path} 파일을 찾을 수 없습니다.",
  "blueprints.previewFileNotFoundTitle": "Blueprint 파일을 찾을 수 없습니다",
  "blueprints.previewFileNotFoundBody":
    "{branch} 브랜치에 {path} 파일이 없습니다. 경로를 확인하거나 해당 브랜치에 파일을 커밋하세요.",
  "blueprints.previewFileTooLargeTitle": "Blueprint 파일이 너무 큼",
  "blueprints.previewFileTooLargeBody":
    "{path} 파일이 Blueprint 크기 제한인 1 MiB를 초과합니다. 제한 이하로 줄인 후 다시 시도하세요.",
  "blueprints.previewBranchNotFoundTitle": "브랜치를 찾을 수 없습니다",
  "blueprints.previewBranchNotFoundBody":
    "이 저장소에 {branch} 브랜치가 없습니다.",
  "blueprints.previewRepoNotFoundTitle": "저장소를 찾을 수 없습니다",
  "blueprints.previewRepoNotFoundBody":
    "이 저장소가 존재하지 않거나 bex의 GitHub 앱이 접근할 수 없습니다. 저장소와 앱의 저장소 접근 권한을 확인하세요.",
  "blueprints.previewAccessDeniedTitle": "접근이 거부되었습니다",
  "blueprints.previewAccessDeniedBody":
    "bex의 GitHub 앱에 이 저장소를 읽을 권한이 없습니다. 설치 상태와 앱에 부여된 저장소를 다시 확인하세요.",
  "blueprints.previewPublicRepoNotFoundBody":
    "이 저장소가 {host}에 존재하지 않거나 공개되어 있지 않습니다. bex는 그곳에서 공개 저장소의 Blueprint만 읽습니다.",
  "blueprints.previewPublicAccessDeniedBody":
    "{host}에서 bex의 이 저장소 읽기를 허용하지 않았습니다. bex는 그곳에서 공개 저장소의 Blueprint만 읽습니다.",
  "blueprints.previewHostUnsupportedTitle": "지원되지 않는 Git 호스트",
  "blueprints.previewHostUnsupportedBody":
    "bex는 Render와 마찬가지로 github.com, gitlab.com 또는 bitbucket.org의 공개 저장소에서 Blueprint를 읽습니다. {host}은(는) 여기에 해당하지 않습니다.",
  "blueprints.previewRateLimitedTitle":
    "{host}에서 bex의 요청을 제한하고 있습니다",
  "blueprints.previewRateLimitedBody":
    "현재 {host}에 요청이 너무 많습니다. 몇 분 후에 다시 시도하세요.",
  "blueprints.previewAmbiguousTitle": "Blueprint 파일이 두 개 있습니다",
  "blueprints.previewAmbiguousBody":
    "이 저장소의 {branch} 브랜치에 render.yaml과 bex.yml이 모두 있습니다. 하나를 제거하거나 위에서 파일을 직접 지정하세요.",
  "blueprints.previewUnavailableTitle": "{host}에 연결할 수 없습니다",
  "blueprints.previewUnavailableBody":
    "bex가 {host}에서 Blueprint 파일을 읽지 못했습니다. 몇 분 후에 다시 시도하세요.",
  "blueprints.previewInvalidPathExtension":
    "Blueprint 경로는 .yaml 또는 .yml 파일이어야 합니다.",
  "blueprints.previewInvalidPathShape":
    "Blueprint 경로는 저장소 기준의 깔끔한 상대 경로여야 합니다(앞의 슬래시 및 .. 불가).",
  "blueprints.previewRetry": "다시 시도",
  "blueprints.takeoverResourceTitle": "“{name}” 리소스를 인수하시겠습니까?",
  "blueprints.takeoverResourceBody":
    "“{name}” {kind} 항목은 Blueprint {owner}에서 관리 중입니다. 계속하면 이 Blueprint로 이전됩니다. 계속하려면 아래 명령을 입력하세요.",
  "blueprints.takeoverResourceBodyOtherOwner":
    "“{name}” {kind} 항목은 다른 Blueprint에서 관리 중입니다. 계속하면 이 Blueprint로 이전됩니다. 계속하려면 아래 명령을 입력하세요.",
  "blueprints.previewConflictBody":
    "다른 Blueprint가 이 리소스 중 일부를 이미 관리하고 있습니다. 배포하면 이 Blueprint로 이전되며, 인수되는 항목은 다음 단계에서 정확히 확인할 수 있습니다.",
  "blueprints.previewConflict": "이미 관리 중 — 배포하면 인수됩니다",
  "blueprints.previewMatchTitle": "기존 리소스와 일치합니다",
  "blueprints.previewMatchBody":
    "이 Blueprint는 워크스페이스에 이미 있는 리소스와 일치합니다. 새 리소스는 각 이름에 “-{suffix}” 접미사가 붙어 생성되며, 기존 리소스는 변경되지 않습니다.",
  "blueprints.previewMatchListLabel": "이미 워크스페이스에 있음:",
  "blueprints.previewInvalid": "Blueprint 파일에 오류가 있습니다",
  "blueprints.fileWarnings": "Blueprint 파일에 경고가 있습니다",
  "blueprints.previewValid_other":
    "Blueprint 파일을 성공적으로 파싱했습니다. 리소스 {count}개가 변경됩니다.",
  "blueprints.previewValidEnvironments_other":
    "Blueprint 파일을 성공적으로 파싱했습니다. 환경 {count}개가 변경됩니다.",
  "blueprints.previewValidWithEnvironments_other":
    "Blueprint 파일을 성공적으로 파싱했습니다. 리소스 {count}개와 {environments}가 변경됩니다.",
  "blueprints.previewEnvironmentCount_other": "환경 {count}개",
  "blueprints.errorAtLineColumn": "{line}행, {column}열",
  "blueprints.errorAtLine": "{line}행",
  "blueprints.previewNoChanges":
    "Blueprint 파일을 성공적으로 파싱했습니다. 변경 사항이 없습니다. 모든 리소스가 이미 이 파일과 일치합니다.",
  "blueprints.previewOpCreate": "생성",
  "blueprints.previewOpUpdate": "업데이트",
  "blueprints.previewOpAssociate": "연결",
  "blueprints.previewOpNoop": "변경 없음",
  "blueprints.previewOpError": "적용 불가",
  "blueprints.previewChangedFields": "변경: {fields}",
  "blueprints.previewRenameDisk":
    "{resource}의 디스크 이름을 {from}에서 {to}(으)로 변경",
  "blueprints.previewKindService": "서비스",
  "blueprints.previewKindPostgres": "Postgres",
  "blueprints.previewKindKeyValue": "Key Value",
  "blueprints.previewKindEnvGroup": "환경 그룹",
  "blueprints.previewKindBuildSource": "빌드 소스",
  "blueprints.previewKindEnvironment": "환경",
  "blueprints.previewServices": "서비스",
  "blueprints.previewDatabases": "데이터베이스",
  "blueprints.previewKeyValue": "Key Value",
  "blueprints.previewEnvGroups": "환경 그룹",
  "blueprints.previewManualSyncNote":
    "bex는 이 저장소의 푸시를 받지 못하므로 이후 Blueprint 파일을 변경해도 자동으로 동기화되지 않습니다. 변경할 때마다 Blueprint를 동기화하거나 GitHub 앱으로 저장소를 연결하세요.",
  "blueprints.regionsDataCenter_other":
    "이 파일에서 {regions}에 해당하는 리소스는 {dataCenter}에 있는 bex 데이터 센터에서 실행됩니다.",
  "blueprints.previewAutoSyncNote":
    "이 브랜치에서 Blueprint 파일에 대한 이후의 모든 업데이트가 자동으로 동기화됩니다. 생성 후 자동 동기화를 일시 중지할 수 있습니다.",
  "blueprints.previewError": "Blueprint 미리보기를 불러오지 못했습니다.",
  "blueprints.promptTitle": "시크릿 값",
  "blueprints.promptServiceGroup": "{service} 시크릿 값",
  "blueprints.promptHint":
    "이 Blueprint는 sync: false로 환경 변수를 선언합니다. 해당 값은 저장소가 아닌 bex에만 저장됩니다. 지금 설정하세요. 값은 한 번만 입력되며 이후 동기화에서 덮어쓰지 않습니다.",
  "blueprints.promptEmptyWarning":
    "비워 둔 값은 미설정 상태로 배포되므로, 서비스의 환경 탭에서 설정할 때까지 서비스가 실패할 수 있습니다.",
  "blueprints.promptGenerate": "생성",
  "blueprints.promptGenerateFor": "{key} 값 생성",
  "blueprints.promptShowValue": "{key} 표시",
  "blueprints.promptHideValue": "{key} 숨기기",
  "blueprints.pricingTitle": "예상 요금",
  "blueprints.pricingSubtitle":
    "컴퓨팅 비용은 초 단위로 일할 계산됩니다. 결제는 월초에 이루어집니다.",
  "blueprints.pricingLineAmount": "({tier}) ${amount} / 월",
  "blueprints.pricingLineBreakdown":
    "인스턴스 ${instance} + 디스크 ({gb} GB) ${storage}",
  "blueprints.pricingVariable": "변동",
  "blueprints.pricingReasonAutoscaling": "자동 확장",
  "blueprints.pricingReasonMultiInstance": "다중 인스턴스",
  "blueprints.pricingReasonCron": "Cron Job",
  "blueprints.pricingTotalLabel": "합계",
  "blueprints.pricingTotalAmount": "월 ${amount}{marker}",
  "blueprints.pricingExclusions": "* 제외 항목: {items}.",
  "blueprints.pricingExcludeAutoscaling": "자동 확장",
  "blueprints.pricingExcludeMultiInstance": "추가 고정 인스턴스",
  "blueprints.pricingExcludeCron": "Cron Job",
  "blueprints.pricingEstimateNote":
    "추정치일 뿐입니다. 스토리지는 프로비저닝된 크기를 기준으로 산정되며, 청구서에는 실제 사용량이 반영됩니다.",
  "blueprints.generateButton": "Blueprint 생성",
  "blueprints.generatePageTitle": "서비스에서 새 Blueprint 만들기",
  "blueprints.generatePageTitleEnvironment":
    "{project} / {environment}에서 새 Blueprint 만들기",
  "blueprints.generateBreadcrumb": "Blueprint 만들기",
  "blueprints.generateStepDownload": "생성된 render.yaml 다운로드",
  "blueprints.generateIncludes_other": "서비스 {count}개 포함:",
  "blueprints.generating": "render.yaml 생성 중...",
  "blueprints.generateCopiedLabel": "복사했습니다!",
  "blueprints.generateStepCommit": "Git에 render.yaml 추가",
  "blueprints.generateStepCommitBody":
    "render.yaml을 저장소의 루트 디렉터리에 커밋하고 Git 공급자에 푸시하세요.",
  "blueprints.generateStepConnect": "새 Blueprint 연결",
  "blueprints.generateStepConnectBody":
    "새 Blueprint 인스턴스를 만들고 저장소를 연결하세요.",
  "blueprints.generateSeeDocs": "문서를 참고하세요.",
  "blueprints.generateConnect": "새 Blueprint 연결하기",
  "blueprints.generateHelpfulResources": "유용한 자료",
  "blueprints.generateLearnBlueprints": "Blueprint 알아보기",
  "blueprints.snippetCopyFailed": "복사하지 못했습니다",
  "blueprints.snippetExpand": "코드 스니펫 펼치기",
  "blueprints.snippetExpandedTitle": "코드 스니펫",
  "blueprints.generateCopy": "복사",
  "blueprints.generateCopyFailed":
    "render.yaml을 복사하지 못했습니다. 클립보드 접근을 허용한 후 다시 시도하거나 다운로드하세요.",
  "blueprints.generateDownload": "render.yaml 다운로드",
  "blueprints.generateError": "Blueprint를 생성하지 못했습니다",
  "blueprints.emptyTitle": "아직 만든 Blueprint 인스턴스가 없습니다.",
  "blueprints.emptyBody":
    "저장소 기반 render.yaml을 배포하면 Blueprint가 자동으로 등록됩니다. 배포하면 스택이 여기에 표시되며 동기화하거나 검증할 수 있습니다.",
  "blueprints.errorTitle": "Blueprint를 불러오지 못했습니다",
  "blueprints.statusActive": "활성",
  "blueprints.statusInSync": "동기화됨",
  "blueprints.statusSyncing": "동기화 중",
  "blueprints.statusError": "오류",
  "blueprints.statusPaused": "일시 중지됨",
  "blueprints.statusUnknown": "{status}",
  "blueprints.resourceSuffixLabel": "리소스 이름 접미사",
  "blueprints.metaRepo": "저장소",
  "blueprints.metaCreated": "생성일",
  "blueprints.metaUpdated": "마지막 동기화",
  "blueprints.detailsTitle": "세부 정보",
  "blueprints.settingsNameHint": "Blueprint의 고유한 이름입니다.",
  "blueprints.settingsRequired": "필수",
  "blueprints.settingsNameTaken": "이미 사용 중인 이름입니다",
  "blueprints.settingsAutoSync": "자동 동기화",
  "blueprints.settingsAutoSyncHint":
    'Blueprint 파일의 변경 사항을 자동으로 동기화할까요? 동기화를 수동으로 처리하려면 "아니요"를 선택하세요.',
  "blueprints.settingsYes": "예",
  "blueprints.settingsNo": "아니요",
  "blueprints.settingsBranch": "브랜치",
  "blueprints.settingsBranchHint": "빌드하고 배포할 Git 브랜치입니다.",
  "blueprints.settingsBranchNotFound":
    "이 저장소에서 브랜치를 찾을 수 없습니다. 다른 브랜치를 선택하세요.",
  "blueprints.settingsPath": "Blueprint 경로",
  "blueprints.settingsPathHint":
    "저장소 내 Blueprint 파일의 경로입니다(예: infra/render.yaml). 기본값은 저장소 루트의 render.yaml입니다.",
  "blueprints.settingsFileNotFound":
    '"{branch}" 브랜치에서 Blueprint 파일 "{path}"을(를) 찾을 수 없습니다. 이 브랜치에 파일이 있는지 확인하세요.',
  "blueprints.settingsUpdateFailed":
    "Blueprint를 업데이트하지 못했습니다. 다시 시도하세요.",
  "blueprints.disconnectNoSync":
    "리소스가 더 이상 Blueprint 파일에서 자동으로 동기화되지 않습니다.",
  "blueprints.disconnectKeeps":
    "파일 자체는 삭제되지 않습니다. 관리 중인 리소스도 삭제되지 않습니다. 나중에 언제든지 Blueprints 페이지에서 파일을 다시 연결할 수 있습니다.",
  "blueprints.managedWarningTitle": "이 리소스는 Blueprint에서 관리됩니다",
  "blueprints.managedWarningBody":
    "삭제 후 이 리소스가 다시 생성되지 않게 하려면 먼저 Blueprint {blueprint}에서 이 리소스를 제거하거나 Blueprint 연결을 완전히 해제하세요.",
  "blueprints.managedWarningProjectTitle":
    "이 리소스 중 일부는 Blueprint에서 관리됩니다",
  "blueprints.managedWarningProjectBody":
    "삭제 후 이 리소스들이 다시 생성되지 않게 하려면 먼저 Blueprint {blueprint}에서 리소스를 제거하거나 Blueprint 연결을 완전히 해제하세요.",
  "blueprints.disconnectConfirm":
    "Blueprint 사양 {name}의 연결을 해제하시겠습니까?",
  "blueprints.resourcesEmpty": "이 Blueprint가 관리하는 리소스가 없습니다",
  "blueprints.resourcesRepoInaccessibleHeading":
    "bex에서 다음 저장소에 접근할 수 없습니다:",
  "blueprints.resourcesRepoInaccessibleBody":
    "저장소가 존재하는지 확인하세요. 비공개 저장소라면 Git 공급자를 bex에 연결하세요.",
  "blueprints.resourcesFileProblems_other":
    "Blueprint 파일과 동기화하는 중에 문제가 발생했습니다:",
  "blueprints.colBuildSourceName": "빌드 소스 이름",
  "blueprints.colBuildSourceLatestBuild": "최신 빌드",
  "blueprints.buildSourceUnlinked": "연결되지 않음",
  "blueprints.buildSourcesUngrouped": "그룹 없음",
  "blueprints.syncHistoryEmpty": "아직 동기화 기록이 없습니다.",
  "blueprints.detachPreviewTitle": "리소스가 더 이상 관리되지 않습니다",
  "blueprints.detachEstimateNote":
    "이 리소스의 비용은 아래 추정치에 포함되지 않습니다.",
  "blueprints.detachWarning":
    "이 리소스는 계속 실행되며 요금이 계속 발생할 수 있습니다. 이 Blueprint는 더 이상 이 리소스를 관리하지 않습니다.",
  "blueprints.manifestTitle": "render.yaml 매니페스트",
  "blueprints.plannedActions": "계획된 변경 사항",
  "blueprints.plannedManualEnvVars":
    "이 값은 Blueprint 파일에 없습니다(sync: false). 승인하려면 입력하세요.",
  "blueprints.plannedManualEnvVarLabel": "{service}: {key}",
  "blueprints.plannedApprove": "승인",
  "blueprints.plannedChanged":
    "다른 사용자가 이 Blueprint를 다시 계획했습니다. 최신 계획을 검토한 후 승인하세요.",
  "blueprints.plannedReplanFailed": "새 동기화를 계획하지 못했습니다",
  "blueprints.syncButton": "수동 동기화",
  "blueprints.editField": "{field} 편집",
  "blueprints.pathInvalid":
    "저장소 기준의 깔끔한 .yaml 또는 .yml 상대 경로여야 합니다(앞의 슬래시 및 '..' 불가).",
  "blueprints.updateSuccess": "Blueprint를 업데이트했습니다",
  "blueprints.disconnectButton": "Blueprint 연결 해제",
  "blueprints.disconnectTitle": "Blueprint 연결 해제",
  "blueprints.disconnectAction": "Blueprint 연결 해제",
  "blueprints.disconnectCancel": "취소",
  "blueprints.disconnectSuccess": "Blueprint 연결을 해제했습니다",
  "blueprints.disconnectError": "연결 해제에 실패했습니다",
  "blueprints.disconnectBusy":
    "동기화를 적용하는 중입니다. 완료된 후 연결 해제를 다시 시도하세요",
  "blueprints.validateTitle": "검증",
  "blueprints.validateRun": "검증 실행",
  "blueprints.validateValid": "매니페스트가 올바릅니다. 오류가 없습니다.",
  "blueprints.validateInvalid": "매니페스트에 오류가 있습니다:",
  "blueprints.validateNoResult": "아직 결과가 없습니다.",
  "blueprints.stateCreated": "승인 대기 중",
  "blueprints.stateRunning": "실행 중",
  "blueprints.stateSuccess": "성공",
  "blueprints.createNameDescription":
    "이 Blueprint 인스턴스의 고유한 이름입니다.",
  "blueprints.createBlockedSource": "계속하려면 저장소를 선택하세요.",
  "blueprints.createBlockedBranch": "계속하려면 브랜치를 입력하세요.",
  "blueprints.createBlockedReviewing": "Blueprint 파일을 검토하는 중…",
  "blueprints.createBlockedReview":
    "계속하려면 검토에서 발견된 문제를 해결하세요.",
  "blueprints.navResources": "리소스",
  "blueprints.navSyncs": "동기화 기록",
  "blueprints.navSettings": "설정",
  "blueprints.resourcesViewSyncs": "동기화 기록으로 이동",
  "blueprints.syncViewDetails": "세부 정보 보기",
  "blueprints.syncsLoadMore": "더 보기",
  "blueprints.syncsLoadMoreError": "이전 동기화를 불러오지 못했습니다.",
  "blueprints.syncPageTitle": "동기화: {sha}",
  "blueprints.syncPageTitleNoCommit": "동기화",
  "blueprints.syncDocumentTitle": "동기화",
  "blueprints.syncUpToDate": "리소스가 이미 최신 상태입니다",
  "blueprints.syncNotFullySynced": "이 리소스를 완전히 동기화하지 못했습니다.",
  "blueprints.syncNotFullySyncedBody":
    "이 오류가 계속 표시되면 {support}하세요.",
  "blueprints.syncActionsNotRecorded":
    "이 동기화는 동기화가 작업을 저장하기 전에 기록되어 작업을 표시할 수 없습니다.",
  "blueprints.syncActionCreate": "{kind} {name} 생성",
  "blueprints.syncActionUpdate": "{kind} {name} 업데이트",
  "blueprints.syncActionDetach": "{kind} {name} 관리 중지",
  "blueprints.syncActionAssociate": "{kind} {name}을(를) 이 Blueprint에 연결",
  "blueprints.syncActionError": "{kind} {name} 적용 불가",
  "blueprints.syncActionDetachNote": "계속 실행되며 요금이 발생할 수 있습니다.",
  "blueprints.syncActionNotApplied": "적용되지 않음",
  "blueprints.syncActionStateUnknown": "상태 알 수 없음",
  "blueprints.syncApproveFailed":
    "이 동기화를 승인하지 못했습니다. 다시 시도하세요.",
  "blueprints.syncNotFound":
    "이 동기화가 없습니다. 계획된 동기화는 새 계획으로 대체되거나 24시간 이내에 승인되지 않으면 삭제됩니다.",
  "blueprints.syncErrorBannerTitle": "동기화 오류",
  "blueprints.syncErrorBannerDismiss": "닫기",
  "blueprints.syncErrorsIntro_other":
    "Blueprint와 동기화하는 중에 문제가 발생했습니다:",

  // --- Sync action sentences, inline file errors & scroll (w3/m719) ---
  "blueprints.syncTypeWebService": "웹 서비스",
  "blueprints.syncTypePrivateService": "프라이빗 서비스",
  "blueprints.syncTypeBackgroundWorker": "백그라운드 워커",
  "blueprints.syncTypeCronJob": "크론 작업",
  "blueprints.syncTypeStaticSite": "정적 사이트",
  "blueprints.syncTypeService": "서비스",
  "blueprints.syncTypePostgres": "데이터베이스",
  "blueprints.syncTypeBuildSource": "빌드 소스",
  "blueprints.syncTypeEnvGroup": "환경 그룹",
  "blueprints.syncTypeEnvironment": "환경",
  "blueprints.syncActionCreateWithBuildSource":
    "빌드 소스 {buildSource}을(를) 사용하여 {resource} 생성",
  "blueprints.syncActionUpdateFieldTo":
    "{resource}의 {field}을(를) {value}(으)로 업데이트",
  "blueprints.syncActionUpdateField": "{resource}의 {field} 업데이트",
  "blueprints.syncActionRemoveReplica":
    "{database}에서 읽기 복제본 {replica} 삭제",
  "blueprints.syncActionAddReplica": "{database}에 읽기 복제본 {replica} 추가",
  "blueprints.syncActionUpdateDiskSize":
    "{resource}의 디스크 크기를 {from} GB에서 {to} GB로 업데이트",
  "blueprints.syncActionEnableSetting": "{resource}에서 {setting} 활성화",
  "blueprints.syncActionDisableSetting": "{resource}에서 {setting} 비활성화",
  "blueprints.syncActionDefaultMaintenancePage":
    "{resource}에 기본 유지 관리 페이지 사용",
  "blueprints.syncActionUpdateMaintenanceUri":
    "{resource}의 유지 관리 모드 URI를 {value}(으)로 업데이트",
  "blueprints.syncActionAddDisk": "{resource}에 {value}에 마운트된 디스크 추가",
  "blueprints.syncActionUpdateDisk":
    "{resource}의 디스크 마운트 경로를 {value}(으)로 업데이트",
  "blueprints.syncActionAddAutoscaling":
    "{resource}에 자동 확장 추가 · {value}",
  "blueprints.syncActionUpdateAutoscaling":
    "{resource}의 자동 확장 업데이트 · {value}",
  "blueprints.syncActionRemoveAutoscaling": "{resource}에서 자동 확장 제거",
  "blueprints.syncActionAddBuildFilter": "{resource}에 빌드 필터 추가",
  "blueprints.syncActionUpdateBuildFilter": "{resource}의 빌드 필터 업데이트",
  "blueprints.syncActionRemoveBuildFilter": "{resource}에서 빌드 필터 제거",
  "blueprints.syncActionUpdateBuildSource":
    "{resource}의 빌드 소스를 {buildSource}(으)로 업데이트",
  "blueprints.syncActionRemoveBuildSource":
    "{resource}에서 빌드 소스 {buildSource} 제거",
  "blueprints.syncActionUpdateImageFromTo":
    "{resource}의 이미지를 {from}에서 {to}(으)로 업데이트",
  "blueprints.syncActionUpdateImageTo":
    "{resource}의 이미지를 {to}(으)로 업데이트",
  "blueprints.syncActionRemoveImage": "{resource}에서 이미지 제거",
  "blueprints.syncActionUpdateBuildFromTo":
    "{resource}의 빌드를 {from}에서 {to}(으)로 업데이트",
  "blueprints.syncActionUpdateCommitFromTo":
    "{resource}의 커밋을 {from}에서 {branch}의 최신 커밋으로 업데이트",
  "blueprints.syncActionAddEnvGroup": "{resource}에 환경 그룹 {group} 추가",
  "blueprints.syncActionCreateEnvVar":
    "{resource}에 키가 {key}인 환경 변수 생성",
  "blueprints.syncActionUpdateEnvVar":
    "{resource}에서 키가 {key}인 환경 변수 업데이트",
  "blueprints.syncActionReleaseEnvVar":
    "{key} 관리를 중지하고 {resource}에 유지",
  "blueprints.syncActionPossibleEnvChanges":
    "{resource}의 환경 변수가 변경될 수 있습니다",
  "blueprints.syncActionUpdateEnvVars": "{resource}의 환경 변수 업데이트",
  "blueprints.syncActionAddEnvironment": "{resource}을(를) {to} 환경에 추가",
  "blueprints.syncActionUpdateEnvironment":
    "{resource}의 환경을 {from}에서 {to}(으)로 업데이트",
  "blueprints.syncActionRemoveEnvironment":
    "{resource}을(를) {from} 환경에서 제거",
  "blueprints.syncActionUpdateState": "{resource}을(를) {value}(으)로 업데이트",
  "blueprints.syncActionRename":
    "{resource}의 이름을 {from}에서 {to}(으)로 변경",
  "blueprints.syncSecondsValue": "{seconds}초",
  "blueprints.syncEmptyValue": "<비어 있음>",
  "blueprints.syncSettingHighAvailability": "고가용성",
  "blueprints.syncSettingStorageAutoscaling": "스토리지 자동 확장",
  "blueprints.syncSettingConnectionPooling": "연결 풀링",
  "blueprints.syncSettingSubdomain": "기본 서브도메인",
  "blueprints.syncSettingMaintenanceMode": "유지 관리 모드",
  "blueprints.syncFieldPlan": "플랜",
  "blueprints.syncFieldRuntime": "런타임",
  "blueprints.syncFieldRepo": "저장소",
  "blueprints.syncFieldBranch": "브랜치",
  "blueprints.syncFieldBuilder": "빌더",
  "blueprints.syncFieldRootDir": "루트 디렉터리",
  "blueprints.syncFieldBuildCommand": "빌드 명령",
  "blueprints.syncFieldStartCommand": "시작 명령",
  "blueprints.syncFieldPreDeployCommand": "사전 배포 명령",
  "blueprints.syncFieldDockerCommand": "Docker 명령",
  "blueprints.syncFieldDockerfilePath": "Dockerfile 경로",
  "blueprints.syncFieldDockerContext": "기본 디렉터리",
  "blueprints.syncFieldRegistryCredential": "레지스트리 자격 증명",
  "blueprints.syncFieldSchedule": "스케줄",
  "blueprints.syncFieldHealthCheckPath": "헬스 체크 경로",
  "blueprints.syncFieldStaticPublishPath": "정적 게시 경로",
  "blueprints.syncFieldNumInstances": "인스턴스 수",
  "blueprints.syncFieldMaxShutdownDelay": "최대 종료 지연 시간",
  "blueprints.syncFieldAutoDeploy": "자동 배포 설정",
  "blueprints.syncFieldAutoDeployTrigger": "자동 배포 트리거 설정",
  "blueprints.syncFieldInitialDeployHook": "초기 배포 훅",
  "blueprints.syncFieldPostgresVersion": "Postgres 버전",
  "blueprints.syncFieldMaxmemoryPolicy": "maxmemory 정책",
  "blueprints.syncFieldPersistenceMode": "영속성 모드",
  "blueprints.syncFieldDiskSize": "디스크 크기",
  "blueprints.syncFieldDisk": "디스크",
  "blueprints.syncFieldAutoscaling": "자동 확장",
  "blueprints.syncFieldRoutes": "라우트",
  "blueprints.syncFieldHeaders": "헤더",
  "blueprints.syncFieldIpAllowList": "IP 허용 목록",
  "blueprints.syncFieldDomains": "도메인",
  "blueprints.syncFieldReadReplicas": "읽기 복제본",
  "blueprints.syncFieldServiceType": "서비스 유형",
  "blueprints.syncFieldImage": "이미지",
  "blueprints.syncFieldBuildSource": "빌드 소스",
  "blueprints.syncFieldEnvironment": "환경",
  "blueprints.syncFieldNetworkIsolation": "네트워크 격리",
  "blueprints.errorFileLineSrError": "오류:",
  "blueprints.errorFileRegionLabel": "오류가 강조 표시된 Blueprint 파일",
  "blueprints.syncsLoadingMore": "이전 동기화를 불러오는 중…",
};

export default koBlueprints;
