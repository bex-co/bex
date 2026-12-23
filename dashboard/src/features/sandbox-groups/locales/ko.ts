import type { TranslationEntry } from "@/i18n";

const koSandboxGroups: Record<string, TranslationEntry> = {
  "sandboxGroups.createTitle": {
    message: "새 샌드박스 그룹",
    description:
      "Title of the new-sandbox-group dialog and its entry in the + New menus",
  },
  "sandboxGroups.createDescription": {
    message:
      "샌드박스 그룹은 그룹에 속한 샌드박스를 동시에 몇 개까지 활성화할 수 있는지 제한합니다. 그룹 이름은 워크스페이스 내에서 고유해야 합니다.",
    description: "New-sandbox-group dialog description",
  },
  "sandboxGroups.fieldName": {
    message: "이름",
    description: "New-sandbox-group dialog name field label",
  },
  "sandboxGroups.fieldNamePlaceholder": {
    message: "샌드박스 그룹의 고유한 이름",
    description: "Placeholder for the new sandbox group's name",
  },
  "sandboxGroups.projectAssignmentDescription": {
    message: "생성 후 이 샌드박스 그룹을 프로젝트와 환경에 추가합니다.",
    description:
      "Description for the Project/Environment selector on the New Sandbox Group page",
  },
  "sandboxGroups.createCancel": {
    message: "취소",
    description: "Cancel button of the new-sandbox-group page",
  },
  "sandboxGroups.createSubmit": {
    message: "샌드박스 그룹 만들기",
    description: "Submit button of the new-sandbox-group page",
  },
  "sandboxGroups.createError": {
    message: "샌드박스 그룹을 만들 수 없습니다. 다시 시도할까요?",
    description: "Error shown when creating a sandbox group fails",
  },
  "sandboxGroups.errorNameTaken": {
    message: "이미 사용 중인 이름입니다",
    description:
      "Inline error under the name field when the group name is already taken",
  },
  "sandboxGroups.errorNameInvalid": {
    message:
      "그룹 이름은 1자에서 {max}자 사이여야 하며, 앞뒤 공백과 제어 문자를 포함할 수 없습니다.",
    description: "Inline error under the name field when the name is refused",
  },
  "sandboxGroups.errorLimitReached_other": {
    message:
      "이 워크스페이스에는 이미 최대 {count}개의 샌드박스 그룹이 있습니다.",
    description:
      "Inline alert when the workspace is at its sandbox group limit",
  },
  "sandboxGroups.errorLimitReachedGeneric": {
    message: "이 워크스페이스가 샌드박스 그룹 한도에 도달했습니다.",
    description:
      "Inline alert for the sandbox group limit when the server names no number",
  },
  "sandboxGroups.errorLimitTitle": {
    message: "샌드박스 그룹 한도 도달",
    description: "Heading of the inline sandbox-group-limit alert",
  },
  "sandboxGroups.errorPaymentTitle": {
    message: "결제 수단이 필요합니다",
    description: "Heading of the inline payment-method-required alert",
  },
  "sandboxGroups.errorPaymentRequired": {
    message: "샌드박스를 만들려면 이 워크스페이스에 결제 수단을 추가하세요.",
    description:
      "Inline alert when creating a sandbox group requires a payment method",
  },
  "sandboxGroups.addPaymentMethodAction": {
    message: "결제 수단 추가",
    description: "Link button to workspace billing to add a payment method",
  },
  "sandboxGroups.previewBadge": {
    message: "미리 보기",
    description: "Badge labeling the decorative sandbox group preview panel",
  },
  "sandboxGroups.createdTitle": {
    message: "샌드박스 그룹을 만들었습니다",
    description: "Toast shown once a sandbox group has been created",
  },
  "sandboxGroups.createdDescription": {
    message:
      "{name} 그룹이 준비되었습니다. 이 그룹에 샌드박스를 만들 때 그룹의 ID를 sandboxGroupId로 전달하세요.",
    description: "Dialog description once a sandbox group has been created",
  },
  "sandboxGroups.createdDone": {
    message: "완료",
    description: "Button that closes the created-sandbox-group confirmation",
  },
  "sandboxGroups.fieldId": {
    message: "ID",
    description: "Label of the new sandbox group's ID in the confirmation",
  },
  "sandboxGroups.fieldDefault": {
    message: "기본 그룹",
    description:
      "Label of the confirmation row that says whether the group is the workspace's default",
  },
  "sandboxGroups.defaultYes": {
    message: "예",
    description: "The created group is the workspace's default sandbox group",
  },
  "sandboxGroups.defaultNo": {
    message: "아니요",
    description:
      "The created group is not the workspace's default sandbox group",
  },
  "sandboxGroups.fieldConcurrencyLimit": {
    message: "동시 실행 한도",
    description:
      "Label of the confirmation row with the most active sandboxes the group allows",
  },
  "sandboxGroups.copyId": {
    message: "샌드박스 그룹 ID 복사",
    description: "Accessible label of the copy button next to the group's ID",
  },
  "sandboxGroups.copied": {
    message: "샌드박스 그룹 ID를 복사했습니다",
    description: "Toast after copying the sandbox group ID",
  },
  "sandboxGroups.copyError": {
    message: "샌드박스 그룹 ID를 복사하지 못했습니다",
    description: "Toast when copying the sandbox group ID fails",
  },
  "sandboxGroups.environmentLoading": {
    message: "환경을 불러오는 중",
    description:
      "Accessible name of the loading placeholder shown where the new-sandbox-group dialog's Environment select will appear",
  },
  "sandboxGroups.environmentsError": {
    message: "환경을 불러오지 못했습니다. 환경 없이 그룹을 만들 수는 있습니다.",
    description:
      "Shown in the new-sandbox-group dialog when the workspace's environments could not be read; the group can still be created without one",
  },
  "sandboxGroups.errorEnvironmentGone": {
    message:
      "해당 환경이 더 이상 존재하지 않습니다. 다른 환경을 선택하거나 환경 없음을 선택하세요.",
    description:
      "Inline error under the Environment select when the chosen environment was deleted before the group was created",
  },
  "sandboxGroups.pageTitle": {
    message: "샌드박스 그룹",
    description: "Heading for the workspace sandbox groups page",
  },
  "sandboxGroups.pageDescription": {
    message:
      "각 그룹의 샌드박스 동시성 제한과 아웃바운드 브로커 자격 증명을 관리하세요.",
    description: "Subtitle for the workspace sandbox groups page",
  },
  "sandboxGroups.resourceType": {
    message: "샌드박스 그룹",
    description: "Singular resource type name for a sandbox group",
  },
  "sandboxGroups.backToList": {
    message: "샌드박스 그룹 목록으로 돌아가기",
    description:
      "Accessible label of the back link on a sandbox group detail page",
  },
  "sandboxGroups.defaultBadge": {
    message: "기본값",
    description: "Badge indicating the workspace default sandbox group",
  },
  "sandboxGroups.statusReady": {
    message: "준비됨",
    description:
      "Status of a sandbox group row in a project environment's resource table; Render shows every group as Ready",
  },
  "sandboxGroups.listLoadError": {
    message: "샌드박스 그룹을 불러올 수 없습니다. 다시 시도해 주세요.",
    description: "Error state when loading sandbox groups fails",
  },
  "sandboxGroups.listEmptyTitle": {
    message: "아직 샌드박스 그룹이 없습니다",
    description: "Empty state heading when the workspace has no sandbox groups",
  },
  "sandboxGroups.listEmptyDescription": {
    message:
      "샌드박스 그룹을 만들어 동시성 제한과 아웃바운드 자격 증명을 구성하세요.",
    description: "Empty state body when the workspace has no sandbox groups",
  },
  "sandboxGroups.manageCredentialsButton": {
    message: "자격 증명",
    description:
      "Button on each sandbox group row linking to its detail and credentials",
  },
  "sandboxGroups.detailLoadError": {
    message: "이 샌드박스 그룹을 불러올 수 없습니다. 다시 시도해 주세요.",
    description: "Error state when loading a single sandbox group fails",
  },
  "sandboxGroups.credColActions": {
    message: "작업",
    description: "Table column header for row actions",
  },
  "sandboxGroups.credPageDescription": {
    message:
      "시크릿을 안전하게 보호하세요. 자격 증명 브로커링은 이 그룹의 모든 샌드박스에서 나가는 일치하는 요청에 자격 증명을 추가하므로 샌드박스 코드는 이를 볼 수 없습니다.",
    description:
      "Sentence under the Credentials page's heading (Render's Credential Brokering)",
  },
  "sandboxGroups.credRules": {
    message: "규칙",
    description: "Heading of the Credentials page's list of traffic rules",
  },
  "sandboxGroups.credAddRule": {
    message: "규칙 추가",
    description: "Button that starts a new traffic rule",
  },
  "sandboxGroups.credLimitReached": {
    message: "이 그룹은 규칙 한도({max}개)에 도달했습니다.",
    description: "Notice when a sandbox group has as many rules as it may hold",
  },
  "sandboxGroups.credSaved": {
    message: "자격 증명을 저장했습니다.",
    description: "Toast after a rule was saved",
  },
  "sandboxGroups.credRestored": {
    message: "자격 증명 버전을 복원했습니다.",
    description: "Toast after a credential version was restored",
  },
  "sandboxGroups.credDeleted": {
    message: "자격 증명을 삭제했습니다.",
    description: "Toast after a credential was deleted",
  },
  "sandboxGroups.credLoadError": {
    message: "자격 증명을 불러올 수 없습니다.",
    description: "Error when a sandbox group's credentials could not be read",
  },
  "sandboxGroups.credEmptyTitle": {
    message: "아직 규칙이 없습니다",
    description:
      "Empty state heading when a sandbox group has no traffic rules",
  },
  "sandboxGroups.credEmptyAdmin": {
    message: "규칙을 추가하여 자격 증명을 받을 아웃바운드 요청을 선택하세요.",
    description: "Empty state sentence for a caller who can add rules",
  },
  "sandboxGroups.credEmptyReadOnly": {
    message:
      "워크스페이스 관리자에게 이 샌드박스 그룹의 규칙을 추가해 달라고 요청하세요.",
    description: "Empty state sentence for a caller who cannot add rules",
  },
  "sandboxGroups.credNoViewPermission": {
    message: "이 샌드박스 그룹의 자격 증명을 볼 권한이 없습니다.",
    description:
      "Shown in place of the rules to a caller who may not read them",
  },
  "sandboxGroups.credDisabled": {
    message: "비활성화됨",
    description: "Badge on a rule that is turned off",
  },
  "sandboxGroups.credEnabled": {
    message: "활성화됨",
    description:
      "Accessible name of the switch in Edit's side panel that turns a rule on",
  },
  "sandboxGroups.credAllMethods": {
    message: "모든 메서드",
    description: "Badge shown when a credential matches all HTTP methods",
  },
  "sandboxGroups.credAllPaths": {
    message: "모든 경로",
    description: "Badge shown when a credential matches all request paths",
  },
  "sandboxGroups.credActionsLabel": {
    message: "{id} 작업",
    description: "Accessible label of a rule's menu",
  },
  "sandboxGroups.credMenuHistory": {
    message: "버전 기록",
    description: "Rule menu item that opens its version history",
  },
  "sandboxGroups.credMenuEdit": {
    message: "자격 증명 편집",
    description: "Rule menu item that opens Edit",
  },
  "sandboxGroups.credMenuDelete": {
    message: "자격 증명 삭제",
    description:
      "Rule menu item, and the confirm button, that delete a credential",
  },
  "sandboxGroups.credDeleteTitle": {
    message: "자격 증명을 삭제할까요?",
    description: "Title of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteBody": {
    message:
      "일치하는 요청은 더 이상 이 자격 증명을 받지 않습니다. 보존된 버전도 삭제됩니다.",
    description: "Body of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteError": {
    message: "자격 증명을 삭제할 수 없습니다. 다시 시도하세요.",
    description: "Fallback when deleting a credential fails",
  },
  "sandboxGroups.credNewRuleTitle": {
    message: "새 규칙",
    description:
      "Title of the rule dialog's first step, where a provider is chosen",
  },
  "sandboxGroups.credStepProviderHelp": {
    message: "어떤 종류의 자격 증명인가요?",
    description: "First step of New Traffic Rule: choosing a provider",
  },
  "sandboxGroups.credPresetCustom": {
    message: "사용자 지정",
    description: "The provider choice for any other API",
  },
  "sandboxGroups.credStepBasics": {
    message: "기본 정보",
    description: "Step of the rule dialog: the credential's id and secret",
  },
  "sandboxGroups.credStepBasicsHelp": {
    message: "자격 증명의 이름을 지정하고 시크릿 값을 추가하세요.",
    description: "Sentence under the Basics step's heading",
  },
  "sandboxGroups.credStepMatching": {
    message: "트래픽 매칭",
    description: "Step of the rule dialog: which requests the rule matches",
  },
  "sandboxGroups.credStepMatchingHelp": {
    message: "자격 증명을 받을 요청을 선택하세요.",
    description: "Sentence under the Traffic Matching step's heading",
  },
  "sandboxGroups.credStepInjection": {
    message: "자격 증명 삽입",
    description:
      "Step of the rule dialog: how the secret is added to a request",
  },
  "sandboxGroups.credStepInjectionHelp": {
    message: "일치하는 요청에 추가할 값을 선택하세요.",
    description: "Sentence under the Credential Injection step's heading",
  },
  "sandboxGroups.credStepReview": {
    message: "요약",
    description: "Last step of New Traffic Rule",
  },
  "sandboxGroups.credStepReviewHelp": {
    message: "트래픽 매칭 규칙을 검토하고 만드세요.",
    description: "Sentence under the Summary step's heading",
  },
  "sandboxGroups.credSetUpProvider": {
    message: "{provider} 설정",
    description: "Basics step heading after choosing a provider preset",
  },
  "sandboxGroups.credSetUpCustom": {
    message: "자격 증명 설정",
    description: "Basics step heading after choosing Custom",
  },
  "sandboxGroups.credSetUpKeys": {
    message: "<a>{name}</a>에서 API 키를 만든 다음 여기에 공유하세요.",
    description:
      "Basics' sentence after choosing a preset; <a> links to the page where the provider's keys are made, which {name} names",
  },
  "sandboxGroups.credKeysBex": {
    message: "bex 계정 설정",
    description:
      "The page of bex's account settings where API keys are made, linked from the bex API preset",
  },
  "sandboxGroups.credKeysOpenAI": {
    message: "OpenAI 대시보드",
    description:
      "OpenAI's page where API keys are made, linked from the ChatGPT preset",
  },
  "sandboxGroups.credKeysGoogle": {
    message: "Google AI Studio",
    description:
      "Google's page where API keys are made, linked from the Google preset",
  },
  "sandboxGroups.credKeysAnthropic": {
    message: "Claude Console",
    description:
      "Anthropic's page where API keys are made, linked from the Anthropic preset",
  },
  "sandboxGroups.credKeysGithub": {
    message: "GitHub 토큰 설정",
    description:
      "GitHub's page where tokens are made, linked from the GitHub preset",
  },
  "sandboxGroups.credFieldId": {
    message: "자격 증명 ID",
    description: "Form label for credential ID",
  },
  "sandboxGroups.credRequired": {
    message: "필수",
    description: "Error under a required field left empty",
  },
  "sandboxGroups.credIdInvalid": {
    message: "URL에 안전한 문자를 사용하세요. ID는 rnd-로 시작할 수 없습니다.",
    description: "Error under an invalid credential id",
  },
  "sandboxGroups.credReplaceSecret": {
    message: "시크릿 값 교체",
    description: "Checkbox in Edit that reveals a new secret value",
  },
  "sandboxGroups.credFieldSecret": {
    message: "시크릿 값",
    description: "Label of the write-only secret value",
  },
  "sandboxGroups.credSecretHelp": {
    message: "값은 쓰기 전용이며 조회할 수 없습니다. 빈 값도 허용됩니다.",
    description: "Help under the secret value",
  },
  "sandboxGroups.credSecretInvalid": {
    message: "줄바꿈이나 null 문자 없이 최대 5 KiB까지 사용하세요.",
    description:
      "Error under a secret value that is too long or has line breaks",
  },
  "sandboxGroups.credHostName": {
    message: "호스트 이름",
    description:
      "Label of the host a rule matches, and its Summary and version history row",
  },
  "sandboxGroups.credHostHelp": {
    message: "스킴, 포트, 와일드카드가 없는 정확한 공개 호스트 이름입니다.",
    description: "Help under the host name",
  },
  "sandboxGroups.credHostReadOnlyHelp": {
    message: "도메인을 변경하려면 시크릿 관리 권한이 필요합니다.",
    description:
      "Help under the read-only host name for a caller who cannot change it",
  },
  "sandboxGroups.credHostInvalid": {
    message: "스킴, 포트, 와일드카드 없이 호스트 이름을 입력하세요.",
    description: "Error under an invalid host name",
  },
  "sandboxGroups.credAdditionalConditions": {
    message: "추가 조건",
    description:
      "Heading over the methods and paths a rule matches, and the Summary section showing them",
  },
  "sandboxGroups.credMethodsLegend": {
    message: "HTTP 메서드",
    description: "Legend of the HTTP method checkboxes",
  },
  "sandboxGroups.credMethodsHelp": {
    message: "이 자격 증명을 사용할 수 있는 요청 메서드를 선택하세요.",
    description: "Help under the HTTP methods legend",
  },
  "sandboxGroups.credPaths": {
    message: "경로",
    description:
      "Label of the paths a rule matches, and its Summary and version history row",
  },
  "sandboxGroups.credPathsHelp": {
    message: "한 줄에 경로 하나. 모든 경로를 허용하려면 비워 두세요.",
    description: "Help under the paths",
  },
  "sandboxGroups.credPathsInvalid": {
    message:
      "/로 시작하는 경로를 사용하세요. 와일드카드로 요청 경로의 세그먼트 하나 이상과 일치시킬 수 있습니다",
    description: "Error under paths that are not exact absolute paths",
  },
  "sandboxGroups.credPathExamples": {
    message: "경로 예시",
    description:
      "Accessible name and title of the popover explaining path wildcards",
  },
  "sandboxGroups.credPathExamplesHelp": {
    message:
      "경로에 와일드카드를 사용해 요청 경로의 세그먼트 하나 이상과 일치시킬 수 있습니다.",
    description: "First sentence of the Path examples popover",
  },
  "sandboxGroups.credPathExamplesPath": {
    message: "경로",
    description: "Column header of the Path examples table: the path",
  },
  "sandboxGroups.credPathExamplesDescription": {
    message: "설명",
    description:
      "Column header of the Path examples table: what the path matches",
  },
  "sandboxGroups.credPathExampleExact": {
    message: "정확히 <c>/user</c> 경로로 가는 요청과 일치합니다.",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credPathExampleOne": {
    message:
      "<c>/users</c>와 <c>/repos</c> 사이에 세그먼트가 정확히 하나 있는 요청과 일치합니다(예: <c>/users/example/repos</c>).",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credPathExampleMany": {
    message:
      "<c>/users</c>와 <c>/repos</c> 사이에 세그먼트가 하나 이상 있는 요청과 일치합니다.",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credValues": {
    message: "값",
    description:
      "Legend over the injection type, name and template, and the Summary section showing them",
  },
  "sandboxGroups.credValuesHelp": {
    message:
      "시크릿이 들어갈 자리에 {token}을(를) 사용하세요. 예: Bearer {token}",
    description:
      "Sentence under the Values legend; {token} is the secret placeholder",
  },
  "sandboxGroups.credInjectionType": {
    message: "삽입 유형",
    description: "Hidden label of the injection type select",
  },
  "sandboxGroups.credInjectionHeader": {
    message: "헤더",
    description: "Injection type: an HTTP header",
  },
  "sandboxGroups.credInjectionBasic": {
    message: "기본 인증",
    description: "Injection type: HTTP Basic authentication",
  },
  "sandboxGroups.credInjectionCookie": {
    message: "쿠키",
    description: "Injection type option for HTTP cookie",
  },
  "sandboxGroups.credInjectionQuery": {
    message: "쿼리 매개변수",
    description: "Injection type: a URL query parameter",
  },
  "sandboxGroups.credHeaderName": {
    message: "헤더 이름",
    description:
      "Hidden label and placeholder of the header a Header injection sets",
  },
  "sandboxGroups.credCookieName": {
    message: "쿠키 이름",
    description:
      "Hidden label and placeholder of the cookie a Cookie injection sets",
  },
  "sandboxGroups.credQueryName": {
    message: "쿼리 매개변수 이름",
    description:
      "Hidden label and placeholder of the parameter a Query parameter injection sets",
  },
  "sandboxGroups.credTemplate": {
    message: "값 템플릿",
    description:
      "Hidden label of the value template, and its version history row",
  },
  "sandboxGroups.credTemplateInvalid": {
    message: "{token}은(는) 최대 5번까지 포함하고 다른 치환은 사용하지 마세요.",
    description:
      "Error under an invalid value template; {token} is the secret placeholder",
  },
  "sandboxGroups.credCurrentSecret": {
    message: "현재 시크릿 값",
    description: "Note in Edit that the stored secret stays",
  },
  "sandboxGroups.credMethods": {
    message: "메서드",
    description:
      "Summary and version history row: the HTTP methods a rule matches",
  },
  "sandboxGroups.credRequestsMatching": {
    message: "일치하는 요청",
    description: "Summary section: the host a rule matches",
  },
  "sandboxGroups.credEdit": {
    message: "편집",
    description: "Button on each Summary section that returns to its step",
  },
  "sandboxGroups.credEditRequestsMatching": {
    message: "일치하는 요청 편집",
    description:
      "Accessible name of the Summary's Edit button for Requests matching",
  },
  "sandboxGroups.credEditAdditionalConditions": {
    message: "추가 조건 편집",
    description:
      "Accessible name of the Summary's Edit button for Additional conditions",
  },
  "sandboxGroups.credEditValues": {
    message: "값 편집",
    description: "Accessible name of the Summary's Edit button for Values",
  },
  "sandboxGroups.credBack": {
    message: "뒤로",
    description: "Button that returns to the previous step",
  },
  "sandboxGroups.credContinue": {
    message: "계속",
    description: "Button that checks a step and opens the next",
  },
  "sandboxGroups.credCreateRule": {
    message: "규칙 만들기",
    description: "Button on Summary that creates the rule",
  },
  "sandboxGroups.credSave": {
    message: "저장",
    description: "Button that saves an edited credential",
  },
  "sandboxGroups.credSaveError": {
    message:
      "자격 증명을 저장할 수 없습니다. 구성과 권한을 확인한 후 다시 시도하세요.",
    description: "Fallback when saving a credential fails",
  },
  "sandboxGroups.credDiscardTitle": {
    message: "저장하지 않은 변경 사항을 버릴까요?",
    description: "Title asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credDiscardBody": {
    message: "이 자격 증명에 대한 변경 사항이 저장되지 않았습니다.",
    description: "Body asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credKeepEditing": {
    message: "계속 편집",
    description: "Button that returns to the credential dialog",
  },
  "sandboxGroups.credDiscard": {
    message: "버리기",
    description: "Button that closes the credential dialog without saving",
  },
  "sandboxGroups.credUnsavedLabel": {
    message: "자격 증명",
    description:
      "What the page's unsaved-changes warning names while a credential dialog has changes",
  },
  "sandboxGroups.credUpdatedOn": {
    message: "{date}에 업데이트됨",
    description:
      "Date the edited credential last changed, in Edit's side panel",
  },
  "sandboxGroups.credNoVersion": {
    message: "사용 가능한 버전이 없습니다",
    description: "Edit's side panel when the credential has no version",
  },
  "sandboxGroups.credSettingsNav": {
    message: "자격 증명 설정",
    description: "Accessible name of Edit's step navigation",
  },
  "sandboxGroups.credHistoryLabel": {
    message: "{id} 기록",
    description: "Accessible name of a credential's version history",
  },
  "sandboxGroups.credHistoryDescription": {
    message:
      "자격 증명 구성 및 버전 기록입니다. 시크릿 값은 표시되지 않습니다.",
    description: "Sentence under the version history's title",
  },
  "sandboxGroups.credInjection": {
    message: "삽입",
    description: "Version history row: how a credential is injected",
  },
  "sandboxGroups.credHistoryError": {
    message: "버전 기록을 불러올 수 없습니다.",
    description: "Version history when its versions could not be read",
  },
  "sandboxGroups.credVersionsHeading": {
    message: "버전",
    description: "Heading of a credential's retained versions",
  },
  "sandboxGroups.credVersionsHelp": {
    message:
      "복원하면 선택한 버전의 구성과 시크릿 값으로 새 리비전이 만들어집니다.",
    description: "Sentence under the Versions heading",
  },
  "sandboxGroups.credNoVersions": {
    message: "보존된 버전이 없습니다.",
    description: "Version history with no retained versions",
  },
  "sandboxGroups.credVersion": {
    message: "버전 {version}",
    description: "A retained version",
  },
  "sandboxGroups.credVersionCurrent": {
    message: "버전 {version} (현재)",
    description: "The version a credential is on",
  },
  "sandboxGroups.credRestoreVersion": {
    message: "버전 {version} 복원",
    description: "Button that restores a version",
  },
  "sandboxGroups.credFingerprint": {
    message: "지문: {fingerprint}",
    description: "A version's fingerprint",
  },
  "sandboxGroups.credRestoredFrom": {
    message: "버전 {version}에서 복원됨",
    description: "The version a restored version was copied from",
  },
  "sandboxGroups.credRestoreTitle": {
    message: "버전 {version}을(를) 복원할까요?",
    description: "Title of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreBody": {
    message:
      "{id}의 현재 구성과 시크릿이 교체됩니다. 일치하는 요청은 복원된 자격 증명을 사용합니다.",
    description: "Body of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreConfirm": {
    message: "버전 복원",
    description: "Button that confirms a restore",
  },
  "sandboxGroups.credRestoreError": {
    message:
      "이 버전을 복원할 수 없습니다. 더 이상 보존되지 않을 수 있습니다. 버전 기록을 닫았다가 다시 열어 새로 고치세요.",
    description: "Fallback when restoring a version fails",
  },
  "sandboxGroups.credErrorExists": {
    message: '이 그룹에 ID "{id}"인 자격 증명이 이미 존재합니다.',
    description: "Inline error when creating a duplicate credential ID",
  },
  "sandboxGroups.credErrorBusy": {
    message:
      "이 그룹에서 다른 자격 증명 업데이트가 진행 중입니다. 잠시 후 다시 시도해 주세요.",
    description:
      "Error when concurrent credential writes contend on the group lock",
  },
  "sandboxGroups.credErrorUnavailable": {
    message: "자격 증명 저장소를 현재 사용할 수 없습니다.",
    description:
      "Error when OpenBao credential storage is unconfigured or unreachable",
  },
  "sandboxGroups.credErrorVersionNotFound": {
    message: "해당 자격 증명 버전은 더 이상 보관되지 않습니다.",
    description: "Error when restoring an evicted or unknown version",
  },
};

export default koSandboxGroups;
