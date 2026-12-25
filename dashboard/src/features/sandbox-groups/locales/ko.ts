const koSandboxGroups: Record<string, string> = {
  "sandboxGroups.createTitle": "새 샌드박스 그룹",
  "sandboxGroups.createDescription":
    "샌드박스 그룹은 그룹에 속한 샌드박스를 동시에 몇 개까지 활성화할 수 있는지 제한합니다. 그룹 이름은 워크스페이스 내에서 고유해야 합니다.",
  "sandboxGroups.fieldName": "이름",
  "sandboxGroups.fieldNamePlaceholder": "샌드박스 그룹의 고유한 이름",
  "sandboxGroups.projectAssignmentDescription":
    "생성 후 이 샌드박스 그룹을 프로젝트와 환경에 추가합니다.",
  "sandboxGroups.createCancel": "취소",
  "sandboxGroups.createSubmit": "샌드박스 그룹 만들기",
  "sandboxGroups.createError":
    "샌드박스 그룹을 만들 수 없습니다. 다시 시도할까요?",
  "sandboxGroups.errorNameTaken": "이미 사용 중인 이름입니다",
  "sandboxGroups.errorNameInvalid":
    "그룹 이름은 1자에서 {max}자 사이여야 하며, 앞뒤 공백과 제어 문자를 포함할 수 없습니다.",
  "sandboxGroups.errorLimitReached_other":
    "이 워크스페이스에는 이미 최대 {count}개의 샌드박스 그룹이 있습니다.",
  "sandboxGroups.errorLimitReachedGeneric":
    "이 워크스페이스가 샌드박스 그룹 한도에 도달했습니다.",
  "sandboxGroups.errorLimitTitle": "샌드박스 그룹 한도 도달",
  "sandboxGroups.errorPaymentTitle": "결제 수단이 필요합니다",
  "sandboxGroups.errorPaymentRequired":
    "샌드박스를 만들려면 이 워크스페이스에 결제 수단을 추가하세요.",
  "sandboxGroups.addPaymentMethodAction": "결제 수단 추가",
  "sandboxGroups.previewBadge": "미리 보기",
  "sandboxGroups.createdTitle": "샌드박스 그룹을 만들었습니다",
  "sandboxGroups.createdDescription":
    "{name} 그룹이 준비되었습니다. 이 그룹에 샌드박스를 만들 때 그룹의 ID를 sandboxGroupId로 전달하세요.",
  "sandboxGroups.createdDone": "완료",
  "sandboxGroups.fieldId": "ID",
  "sandboxGroups.fieldDefault": "기본 그룹",
  "sandboxGroups.defaultYes": "예",
  "sandboxGroups.defaultNo": "아니요",
  "sandboxGroups.fieldConcurrencyLimit": "동시 실행 한도",
  "sandboxGroups.copyId": "샌드박스 그룹 ID 복사",
  "sandboxGroups.copied": "샌드박스 그룹 ID를 복사했습니다",
  "sandboxGroups.copyError": "샌드박스 그룹 ID를 복사하지 못했습니다",
  "sandboxGroups.environmentLoading": "환경을 불러오는 중",
  "sandboxGroups.environmentsError":
    "환경을 불러오지 못했습니다. 환경 없이 그룹을 만들 수는 있습니다.",
  "sandboxGroups.errorEnvironmentGone":
    "해당 환경이 더 이상 존재하지 않습니다. 다른 환경을 선택하거나 환경 없음을 선택하세요.",
  "sandboxGroups.pageTitle": "샌드박스 그룹",
  "sandboxGroups.pageDescription":
    "각 그룹의 샌드박스 동시성 제한과 아웃바운드 브로커 자격 증명을 관리하세요.",
  "sandboxGroups.resourceType": "샌드박스 그룹",
  "sandboxGroups.backToList": "샌드박스 그룹 목록으로 돌아가기",
  "sandboxGroups.defaultBadge": "기본값",
  "sandboxGroups.statusReady": "준비됨",
  "sandboxGroups.listLoadError":
    "샌드박스 그룹을 불러올 수 없습니다. 다시 시도해 주세요.",
  "sandboxGroups.listEmptyTitle": "아직 샌드박스 그룹이 없습니다",
  "sandboxGroups.listEmptyDescription":
    "샌드박스 그룹을 만들어 동시성 제한과 아웃바운드 자격 증명을 구성하세요.",
  "sandboxGroups.manageCredentialsButton": "자격 증명",
  "sandboxGroups.detailLoadError":
    "이 샌드박스 그룹을 불러올 수 없습니다. 다시 시도해 주세요.",
  "sandboxGroups.credColActions": "작업",
  "sandboxGroups.credPageDescription":
    "시크릿을 안전하게 보호하세요. 자격 증명 브로커링은 이 그룹의 모든 샌드박스에서 나가는 일치하는 요청에 자격 증명을 추가하므로 샌드박스 코드는 이를 볼 수 없습니다.",
  "sandboxGroups.credRules": "규칙",
  "sandboxGroups.credAddRule": "규칙 추가",
  "sandboxGroups.credLimitReached":
    "이 그룹은 규칙 한도({max}개)에 도달했습니다.",
  "sandboxGroups.credSaved": "자격 증명을 저장했습니다.",
  "sandboxGroups.credRestored": "자격 증명 버전을 복원했습니다.",
  "sandboxGroups.credDeleted": "자격 증명을 삭제했습니다.",
  "sandboxGroups.credLoadError": "자격 증명을 불러올 수 없습니다.",
  "sandboxGroups.credEmptyTitle": "아직 규칙이 없습니다",
  "sandboxGroups.credEmptyAdmin":
    "규칙을 추가하여 자격 증명을 받을 아웃바운드 요청을 선택하세요.",
  "sandboxGroups.credEmptyReadOnly":
    "워크스페이스 관리자에게 이 샌드박스 그룹의 규칙을 추가해 달라고 요청하세요.",
  "sandboxGroups.credNoViewPermission":
    "이 샌드박스 그룹의 자격 증명을 볼 권한이 없습니다.",
  "sandboxGroups.credDisabled": "비활성화됨",
  "sandboxGroups.credEnabled": "활성화됨",
  "sandboxGroups.credAllMethods": "모든 메서드",
  "sandboxGroups.credAllPaths": "모든 경로",
  "sandboxGroups.credActionsLabel": "{id} 작업",
  "sandboxGroups.credMenuHistory": "버전 기록",
  "sandboxGroups.credMenuEdit": "자격 증명 편집",
  "sandboxGroups.credMenuDelete": "자격 증명 삭제",
  "sandboxGroups.credDeleteTitle": "자격 증명을 삭제할까요?",
  "sandboxGroups.credDeleteBody":
    "일치하는 요청은 더 이상 이 자격 증명을 받지 않습니다. 보존된 버전도 삭제됩니다.",
  "sandboxGroups.credDeleteError":
    "자격 증명을 삭제할 수 없습니다. 다시 시도하세요.",
  "sandboxGroups.credNewRuleTitle": "새 규칙",
  "sandboxGroups.credStepProviderHelp": "어떤 종류의 자격 증명인가요?",
  "sandboxGroups.credPresetCustom": "사용자 지정",
  "sandboxGroups.credStepBasics": "기본 정보",
  "sandboxGroups.credStepBasicsHelp":
    "자격 증명의 이름을 지정하고 시크릿 값을 추가하세요.",
  "sandboxGroups.credStepMatching": "트래픽 매칭",
  "sandboxGroups.credStepMatchingHelp": "자격 증명을 받을 요청을 선택하세요.",
  "sandboxGroups.credStepInjection": "자격 증명 삽입",
  "sandboxGroups.credStepInjectionHelp":
    "일치하는 요청에 추가할 값을 선택하세요.",
  "sandboxGroups.credStepReview": "요약",
  "sandboxGroups.credStepReviewHelp": "트래픽 매칭 규칙을 검토하고 만드세요.",
  "sandboxGroups.credSetUpProvider": "{provider} 설정",
  "sandboxGroups.credSetUpCustom": "자격 증명 설정",
  "sandboxGroups.credSetUpKeys":
    "<a>{name}</a>에서 API 키를 만든 다음 여기에 공유하세요.",
  "sandboxGroups.credKeysBex": "bex 계정 설정",
  "sandboxGroups.credKeysOpenAI": "OpenAI 대시보드",
  "sandboxGroups.credKeysGoogle": "Google AI Studio",
  "sandboxGroups.credKeysAnthropic": "Claude Console",
  "sandboxGroups.credKeysGithub": "GitHub 토큰 설정",
  "sandboxGroups.credFieldId": "자격 증명 ID",
  "sandboxGroups.credRequired": "필수",
  "sandboxGroups.credIdInvalid":
    "URL에 안전한 문자를 사용하세요. ID는 rnd-로 시작할 수 없습니다.",
  "sandboxGroups.credReplaceSecret": "시크릿 값 교체",
  "sandboxGroups.credFieldSecret": "시크릿 값",
  "sandboxGroups.credSecretHelp":
    "값은 쓰기 전용이며 조회할 수 없습니다. 빈 값도 허용됩니다.",
  "sandboxGroups.credSecretInvalid":
    "줄바꿈이나 null 문자 없이 최대 5 KiB까지 사용하세요.",
  "sandboxGroups.credHostName": "호스트 이름",
  "sandboxGroups.credHostHelp":
    "스킴, 포트, 와일드카드가 없는 정확한 공개 호스트 이름입니다.",
  "sandboxGroups.credHostReadOnlyHelp":
    "도메인을 변경하려면 시크릿 관리 권한이 필요합니다.",
  "sandboxGroups.credHostInvalid":
    "스킴, 포트, 와일드카드 없이 호스트 이름을 입력하세요.",
  "sandboxGroups.credAdditionalConditions": "추가 조건",
  "sandboxGroups.credMethodsLegend": "HTTP 메서드",
  "sandboxGroups.credMethodsHelp":
    "이 자격 증명을 사용할 수 있는 요청 메서드를 선택하세요.",
  "sandboxGroups.credPaths": "경로",
  "sandboxGroups.credPathsHelp":
    "한 줄에 경로 하나. 모든 경로를 허용하려면 비워 두세요.",
  "sandboxGroups.credPathsInvalid":
    "/로 시작하는 경로를 사용하세요. 와일드카드로 요청 경로의 세그먼트 하나 이상과 일치시킬 수 있습니다",
  "sandboxGroups.credPathExamples": "경로 예시",
  "sandboxGroups.credPathExamplesHelp":
    "경로에 와일드카드를 사용해 요청 경로의 세그먼트 하나 이상과 일치시킬 수 있습니다.",
  "sandboxGroups.credPathExamplesPath": "경로",
  "sandboxGroups.credPathExamplesDescription": "설명",
  "sandboxGroups.credPathExampleExact":
    "정확히 <c>/user</c> 경로로 가는 요청과 일치합니다.",
  "sandboxGroups.credPathExampleOne":
    "<c>/users</c>와 <c>/repos</c> 사이에 세그먼트가 정확히 하나 있는 요청과 일치합니다(예: <c>/users/example/repos</c>).",
  "sandboxGroups.credPathExampleMany":
    "<c>/users</c>와 <c>/repos</c> 사이에 세그먼트가 하나 이상 있는 요청과 일치합니다.",
  "sandboxGroups.credValues": "값",
  "sandboxGroups.credValuesHelp":
    "시크릿이 들어갈 자리에 {token}을(를) 사용하세요. 예: Bearer {token}",
  "sandboxGroups.credInjectionType": "삽입 유형",
  "sandboxGroups.credInjectionHeader": "헤더",
  "sandboxGroups.credInjectionBasic": "기본 인증",
  "sandboxGroups.credInjectionCookie": "쿠키",
  "sandboxGroups.credInjectionQuery": "쿼리 매개변수",
  "sandboxGroups.credHeaderName": "헤더 이름",
  "sandboxGroups.credCookieName": "쿠키 이름",
  "sandboxGroups.credQueryName": "쿼리 매개변수 이름",
  "sandboxGroups.credTemplate": "값 템플릿",
  "sandboxGroups.credTemplateInvalid":
    "{token}은(는) 최대 5번까지 포함하고 다른 치환은 사용하지 마세요.",
  "sandboxGroups.credCurrentSecret": "현재 시크릿 값",
  "sandboxGroups.credMethods": "메서드",
  "sandboxGroups.credRequestsMatching": "일치하는 요청",
  "sandboxGroups.credEdit": "편집",
  "sandboxGroups.credEditRequestsMatching": "일치하는 요청 편집",
  "sandboxGroups.credEditAdditionalConditions": "추가 조건 편집",
  "sandboxGroups.credEditValues": "값 편집",
  "sandboxGroups.credBack": "뒤로",
  "sandboxGroups.credContinue": "계속",
  "sandboxGroups.credCreateRule": "규칙 만들기",
  "sandboxGroups.credSave": "저장",
  "sandboxGroups.credSaveError":
    "자격 증명을 저장할 수 없습니다. 구성과 권한을 확인한 후 다시 시도하세요.",
  "sandboxGroups.credDiscardTitle": "저장하지 않은 변경 사항을 버릴까요?",
  "sandboxGroups.credDiscardBody":
    "이 자격 증명에 대한 변경 사항이 저장되지 않았습니다.",
  "sandboxGroups.credKeepEditing": "계속 편집",
  "sandboxGroups.credDiscard": "버리기",
  "sandboxGroups.credUnsavedLabel": "자격 증명",
  "sandboxGroups.credUpdatedOn": "{date}에 업데이트됨",
  "sandboxGroups.credNoVersion": "사용 가능한 버전이 없습니다",
  "sandboxGroups.credSettingsNav": "자격 증명 설정",
  "sandboxGroups.credHistoryLabel": "{id} 기록",
  "sandboxGroups.credHistoryDescription":
    "자격 증명 구성 및 버전 기록입니다. 시크릿 값은 표시되지 않습니다.",
  "sandboxGroups.credInjection": "삽입",
  "sandboxGroups.credHistoryError": "버전 기록을 불러올 수 없습니다.",
  "sandboxGroups.credVersionsHeading": "버전",
  "sandboxGroups.credVersionsHelp":
    "복원하면 선택한 버전의 구성과 시크릿 값으로 새 리비전이 만들어집니다.",
  "sandboxGroups.credNoVersions": "보존된 버전이 없습니다.",
  "sandboxGroups.credVersion": "버전 {version}",
  "sandboxGroups.credVersionCurrent": "버전 {version} (현재)",
  "sandboxGroups.credRestoreVersion": "버전 {version} 복원",
  "sandboxGroups.credFingerprint": "지문: {fingerprint}",
  "sandboxGroups.credRestoredFrom": "버전 {version}에서 복원됨",
  "sandboxGroups.credRestoreTitle": "버전 {version}을(를) 복원할까요?",
  "sandboxGroups.credRestoreBody":
    "{id}의 현재 구성과 시크릿이 교체됩니다. 일치하는 요청은 복원된 자격 증명을 사용합니다.",
  "sandboxGroups.credRestoreConfirm": "버전 복원",
  "sandboxGroups.credRestoreError":
    "이 버전을 복원할 수 없습니다. 더 이상 보존되지 않을 수 있습니다. 버전 기록을 닫았다가 다시 열어 새로 고치세요.",
  "sandboxGroups.credErrorExists":
    '이 그룹에 ID "{id}"인 자격 증명이 이미 존재합니다.',
  "sandboxGroups.credErrorBusy":
    "이 그룹에서 다른 자격 증명 업데이트가 진행 중입니다. 잠시 후 다시 시도해 주세요.",
  "sandboxGroups.credErrorUnavailable":
    "자격 증명 저장소를 현재 사용할 수 없습니다.",
  "sandboxGroups.credErrorVersionNotFound":
    "해당 자격 증명 버전은 더 이상 보관되지 않습니다.",
};

export default koSandboxGroups;
