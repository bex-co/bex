import type { TranslationEntry } from "@/i18n";

const koBuildSources: Record<string, TranslationEntry> = {
  "buildSources.pageTitle": {
    message: "빌드 소스",
    description: "Title of the Build Sources list page",
  },
  "buildSources.pageDescription": {
    message:
      "Git 저장소 또는 Docker 이미지에서 한 번 빌드하고 여러 서비스에 아티팩트를 배포하세요.",
    description: "Subtitle of the Build Sources list page",
  },
  "buildSources.resourceType": {
    message: "빌드 소스",
    description: "Singular resource type label shown in global search results",
  },
  "buildSources.newButton": {
    message: "새 빌드 소스",
    description: "Primary CTA button to create a new Build Source",
  },
  "buildSources.backToList": {
    message: "빌드 소스 목록으로 돌아가기",
    description: "Back button label returning to /build-sources",
  },
  "buildSources.viewAll": {
    message: "모두 보기",
    description: "Link from Project Overview Build Sources section to /build-sources",
  },
  "buildSources.viewBuildSources": {
    message: "빌드 소스 보기",
    description: "Button in partial-link alert navigating to /build-sources",
  },
  "buildSources.emptyTitle": {
    message: "아직 빌드 소스가 없습니다",
    description: "Empty state heading when the workspace has no build sources",
  },
  "buildSources.emptyDescription": {
    message:
      "빌드 소스를 만들어 Web Service, Private Service, Background Worker, Cron Job에서 단일 Git 빌드나 Docker 이미지를 공유하세요.",
    description: "Empty state explanation on /build-sources",
  },
  "buildSources.refreshError": {
    message: "빌드 소스를 새로고침하지 못했습니다. 캐시된 결과를 표시합니다.",
    description: "Inline error banner when a background refresh fails over cached rows",
  },
  "buildSources.searchPlaceholder": {
    message: "이름, 저장소, 이미지 또는 프로젝트로 검색…",
    description: "Placeholder for the /build-sources search input",
  },
  "buildSources.searchLabel": {
    message: "빌드 소스 검색",
    description: "Accessible label for the /build-sources search input",
  },
  "buildSources.resetFilters": {
    message: "필터 초기화",
    description: "Button to clear active search and kind filters on /build-sources",
  },
  "buildSources.filterKindLabel": {
    message: "소스 유형별 필터",
    description: "Accessible label for the source-kind filter button group",
  },
  "buildSources.filterAll": {
    message: "전체",
    description: "Filter button showing both Git and Docker image build sources",
  },
  "buildSources.kindGit": {
    message: "Git",
    description: "Source kind badge and filter label for Git-backed build sources",
  },
  "buildSources.kindImage": {
    message: "Docker 이미지",
    description: "Source kind badge and filter label for Docker-image-backed build sources",
  },
  "buildSources.noMatchesTitle": {
    message: "일치하는 빌드 소스가 없습니다",
    description: "Heading when search or kind filter matches zero build sources",
  },
  "buildSources.noMatchesDescription": {
    message: "검색어를 바꾸거나 소스 유형 필터를 해제해 보세요.",
    description: "Body copy when search or kind filter matches zero build sources",
  },
  "buildSources.colName": {
    message: "이름",
    description: "Table column header for Build Source name",
  },
  "buildSources.colSource": {
    message: "소스",
    description: "Table column header for Git repo/branch or Docker image",
  },
  "buildSources.colLinkedServices": {
    message: "연결된 서비스",
    description: "Table column header for linked service count",
  },
  "buildSources.colProject": {
    message: "프로젝트",
    description: "Table column header for optional project scope",
  },
  "buildSources.colUpdated": {
    message: "업데이트됨",
    description: "Table column header for last updated timestamp",
  },
  "buildSources.copyId": {
    message: "빌드 소스 ID 복사",
    description: "Accessible label for copying a bds- ID",
  },
  "buildSources.copied": {
    message: "복사됨",
    description: "Copy button confirmation tooltip",
  },
  "buildSources.copyError": {
    message: "복사하지 못했습니다",
    description: "Copy button failure tooltip",
  },
  "buildSources.linkedServicesCount_other": {
    message: "서비스 {count}개",
    description: "Count of services linked to a build source",
  },
  "buildSources.workspaceScope": {
    message: "워크스페이스",
    description: "Label when a build source is workspace-wide (not scoped to a project)",
  },
  "buildSources.createTitle": {
    message: "새 빌드 소스",
    description: "Page heading of /build-sources/new",
  },
  "buildSources.createDescription": {
    message:
      "여러 서비스가 함께 배포할 수 있는 공유 Git 저장소 빌드 또는 Docker 이미지를 구성합니다.",
    description: "Subtitle of /build-sources/new",
  },
  "buildSources.createSubmit": {
    message: "빌드 소스 만들기",
    description: "Submit button label on /build-sources/new",
  },
  "buildSources.createSuccess": {
    message: '"{name}" 빌드 소스를 만들었습니다',
    description: "Toast shown after creating a Build Source",
  },
  "buildSources.createError": {
    message: "빌드 소스를 만들지 못했습니다. 다시 시도해 주세요.",
    description: "Fallback error toast when createBuildSource fails",
  },
  "buildSources.updateSuccess": {
    message: '"{name}" 빌드 소스를 업데이트했습니다',
    description: "Toast shown after updating a Build Source",
  },
  "buildSources.updateError": {
    message: "빌드 소스를 업데이트하지 못했습니다. 다시 시도해 주세요.",
    description: "Fallback error toast when updateBuildSource fails",
  },
  "buildSources.deleteSuccess": {
    message: '"{name}" 빌드 소스를 삭제했습니다',
    description: "Toast shown after deleting a Build Source",
  },
  "buildSources.deleteError": {
    message: "빌드 소스를 삭제하지 못했습니다. 다시 시도해 주세요.",
    description: "Fallback error toast when deleteBuildSource fails",
  },
  "buildSources.triggerBuildError": {
    message: "빌드를 시작하지 못했습니다. 다시 시도해 주세요.",
    description: "Fallback error toast when triggerBuild fails",
  },
  "buildSources.createPermissionDenied": {
    message:
      "빌드 소스를 만들려면 이 워크스페이스에서 Developer 또는 Admin 권한이 필요합니다.",
    description: "Read-only notice shown on /build-sources/new when can_create is false",
  },
  "buildSources.createBlockedSource": {
    message: "계속하려면 Git 저장소 또는 Docker 이미지를 선택하세요.",
    description: "Action bar hint while no source is selected",
  },
  "buildSources.partiallyLinkedTitle": {
    message: "빌드 소스는 생성되었지만 일부 서비스 연결에 실패했습니다",
    description: "Alert heading when createBuildSource returns 409 BUILD_SOURCE_PARTIALLY_LINKED",
  },
  "buildSources.partiallyLinkedDescription": {
    message:
      "빌드 소스 {id}가 생성되었지만 선택한 모든 서비스를 연결하지 못했습니다.",
    description: "Alert summary naming the newly created bds- ID on partial link conflict",
  },
  "buildSources.partiallyLinkedSucceeded": {
    message: "연결됨: {services}",
    description: "List of services that were successfully linked before the conflict",
  },
  "buildSources.partiallyLinkedFailed": {
    message: "연결 실패: {service}",
    description: "The service whose link failed during create",
  },
  "buildSources.fieldSource": {
    message: "소스",
    description: "Create form label for Git repository vs Docker image picker",
  },
  "buildSources.fieldSourceDescription": {
    message:
      "연결된 GitHub 저장소, 공개 Git URL 또는 기존 Docker 이미지를 선택하세요.",
    description: "Help text for the source picker row on /build-sources/new",
  },
  "buildSources.fieldName": {
    message: "이름",
    description: "Create form label for Build Source name",
  },
  "buildSources.fieldNameDescription": {
    message: "이 워크스페이스 내에서 고유한 이름입니다.",
    description: "Help text for Build Source name",
  },
  "buildSources.fieldNamePlaceholder": {
    message: "my-shared-api",
    description: "Placeholder for Build Source name input",
  },
  "buildSources.errorNameTaken": {
    message: '"{name}" 이름의 빌드 소스가 이 워크스페이스에 이미 있습니다.',
    description: "Inline error when BUILD_SOURCE_NAME_TAKEN is returned",
  },
  "buildSources.fieldProject": {
    message: "프로젝트",
    description: "Create form label for optional Project scope",
  },
  "buildSources.fieldProjectDescription": {
    message: "선택적으로 이 빌드 소스를 단일 프로젝트로 제한합니다.",
    description: "Help text for optional Project selector",
  },
  "buildSources.fieldProjectNone": {
    message: "없음 (워크스페이스 전체)",
    description: "Option leaving the build source unscoped at workspace level",
  },
  "buildSources.fieldRuntime": {
    message: "런타임",
    description: "Create form label for Git build source runtime",
  },
  "buildSources.fieldRuntimeDescription": {
    message: "네이티브 런타임 또는 Docker를 선택하세요.",
    description: "Help text for Git build source runtime selector",
  },
  "buildSources.fieldBranch": {
    message: "브랜치",
    description: "Create form label for Git branch",
  },
  "buildSources.fieldBranchDescription": {
    message: "빌드할 Git 브랜치입니다. 비워 두면 저장소 기본 브랜치를 사용합니다.",
    description: "Help text for Git branch input",
  },
  "buildSources.fieldGitRegistryDescription": {
    message: "Docker 빌드 중 비공개 베이스 이미지를 가져올 때 사용할 선택 자격 증명입니다.",
    description: "Help text for registry credential on Docker Git build sources",
  },
  "buildSources.fieldEnvGroups": {
    message: "빌드 시 환경 그룹",
    description: "Label for selecting workspace env groups in build-time environment",
  },
  "buildSources.fieldEnvGroupsDescription": {
    message:
      "워크스페이스 수준 환경 그룹을 빌드 시점에 연결합니다. 특정 환경에 속한 그룹은 선택할 수 없습니다.",
    description: "Help text for build-time env group checkboxes",
  },
  "buildSources.fieldEnvGroupsEmpty": {
    message: "사용 가능한 워크스페이스 수준 환경 그룹이 없습니다.",
    description: "Empty message when no workspace-level env groups exist",
  },
  "buildSources.linkServicesTitle": {
    message: "기존 서비스 연결",
    description: "Section heading for optional initial serviceIds linking",
  },
  "buildSources.linkServicesDescription": {
    message:
      "기존 Web Service, Private Service, Background Worker 또는 Cron Job을 선택적으로 연결합니다. Static Site는 빌드 소스를 사용할 수 없습니다.",
    description: "Section description for optional initial serviceIds linking",
  },
  "buildSources.linkServicesEmpty": {
    message: "이 워크스페이스에 아직 연결할 수 있는 서비스가 없습니다.",
    description: "Empty message when workspace has no linkable services",
  },
  "buildSources.projectSectionTitle": {
    message: "빌드 소스",
    description: "Heading of the Build Sources section on Project Overview",
  },
  "buildSources.projectLoadError": {
    message: "이 프로젝트의 빌드 소스를 불러오지 못했습니다.",
    description: "Error text inside Project Overview Build Sources section",
  },
  "buildSources.projectEmptyDescription": {
    message: "이 프로젝트에 연결된 빌드 소스가 아직 없습니다.",
    description: "Empty state text inside Project Overview Build Sources section",
  },
  "buildSources.viewBuildSource": {
    message: "빌드 소스 열기",
    description: "Button navigating to a newly created Build Source detail page",
  },
  "buildSources.detailTabsLabel": {
    message: "빌드 소스 섹션",
    description: "Accessible label for the Build Source detail tab navigation",
  },
  "buildSources.tabBuilds": {
    message: "빌드",
    description: "Tab label for Build Source build history",
  },
  "buildSources.tabServices": {
    message: "서비스",
    description: "Tab label for Build Source linked services",
  },
  "buildSources.tabEnvironment": {
    message: "환경",
    description: "Tab label for Build Source build-time environment",
  },
  "buildSources.tabSettings": {
    message: "설정",
    description: "Tab label for Build Source settings and danger zone",
  },
  "buildSources.triggerResultSkippedTitle_other": {
    message: "연결된 서비스 {count}개를 건너뛰었습니다",
    description: "Plural alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.skippedReasonSuspended": {
    message: "일시 중지됨",
    description: "Badge label when a service was skipped because it is suspended",
  },
  "buildSources.buildStatusSucceeded": {
    message: "성공",
    description: "Build status badge for succeeded builds",
  },
  "buildSources.buildStatusFailed": {
    message: "실패",
    description: "Build status badge for failed builds",
  },
  "buildSources.buildStatusCanceled": {
    message: "취소됨",
    description: "Build status badge for canceled builds",
  },
  "buildSources.buildStatusInProgress": {
    message: "빌드 중",
    description: "Build status badge for in-progress builds",
  },
  "buildSources.buildStatusCreated": {
    message: "대기 중",
    description: "Build status badge for newly queued builds",
  },
  "buildSources.buildStatusUnknown": {
    message: "알 수 없음",
    description: "Fallback build status badge",
  },
  "buildSources.buildsEmptyTitle": {
    message: "아직 빌드가 없습니다",
    description: "Empty state heading on the Builds tab",
  },
  "buildSources.buildsEmptyGitDescription": {
    message: "수동으로 빌드를 트리거하거나 추적 브랜치에 푸시하여 첫 빌드 아티팩트를 만드세요.",
    description: "Empty state description on Builds tab for Git build sources",
  },
  "buildSources.buildsEmptyImageDescription": {
    message: "Docker 이미지 빌드 소스는 연결된 서비스가 배포될 때 이미지 리비전을 기록합니다.",
    description: "Empty state description on Builds tab for image build sources",
  },
  "buildSources.buildsRefreshError": {
    message: "빌드 목록을 새로고침하지 못했습니다. 캐시된 결과를 표시합니다.",
    description: "Inline error banner when polling builds fails over cached rows",
  },
  "buildSources.buildsLoadMore": {
    message: "빌드 더 불러오기",
    description: "Pagination button loading older builds",
  },
  "buildSources.colBuildId": {
    message: "빌드 ID",
    description: "Table header for build ID column",
  },
  "buildSources.colStatus": {
    message: "상태",
    description: "Table header for build status column",
  },
  "buildSources.colArtifact": {
    message: "커밋 / 이미지",
    description: "Table header for commit SHA or image digest column",
  },
  "buildSources.colDuration": {
    message: "소요 시간",
    description: "Table header for build duration column",
  },
  "buildSources.colDeploys": {
    message: "배포",
    description: "Table header for fan-out deploys count column",
  },
  "buildSources.colStarted": {
    message: "시작 시간",
    description: "Table header for build start timestamp column",
  },
  "buildSources.buildDeploysCount_other": {
    message: "배포 {count}개",
    description: "Plural badge count of fan-out deploys on a build",
  },
  "buildSources.buildSkippedCount_other": {
    message: "건너뜀 {count}개",
    description: "Plural badge count of skipped services on a build",
  },
  "buildSources.backToBuilds": {
    message: "빌드 목록으로 돌아가기",
    description: "Back link from Build Detail to the Builds tab",
  },
  "buildSources.copyBuildId": {
    message: "빌드 ID 복사",
    description: "Accessible label for copying a bld- ID",
  },
  "buildSources.buildDetailSubtitle": {
    message: "{name}의 빌드",
    description: "Subtitle under the bld- ID on Build Detail",
  },
  "buildSources.buildDetailRefreshError": {
    message: "빌드 세부 정보를 새로고침하지 못했습니다. 마지막으로 불러온 상태를 표시합니다.",
    description: "Inline error banner when build detail polling fails",
  },
  "buildSources.factStarted": {
    message: "시작 시간",
    description: "Fact label for build start timestamp",
  },
  "buildSources.factCommit": {
    message: "커밋",
    description: "Fact label for build commit SHA",
  },
  "buildSources.copyImageReference": {
    message: "이미지 참조 복사",
    description: "Accessible name for copying the full built image reference",
  },
  "buildSources.factArtifact": {
    message: "아티팩트",
    description: "Fact label for built image reference and digest",
  },
  "buildSources.imageBuildLogsNotice": {
    message: "Docker 이미지 빌드 소스는 기존 이미지를 재사용하므로 빌드 로그를 생성하지 않습니다.",
    description: "Notice shown on Build Detail for image-backed build sources",
  },
  "buildSources.servicesTabTitle": {
    message: "연결된 서비스",
    description: "Heading of the Linked Services tab",
  },
  "buildSources.servicesTabDescription": {
    message: "이 빌드 소스에 연결된 서비스는 해당 빌드에서 생성된 아티팩트를 배포합니다.",
    description: "Description of the Linked Services tab",
  },
  "buildSources.linkExistingService": {
    message: "기존 서비스 연결",
    description: "Button opening the Link Existing Service dialog",
  },
  "buildSources.servicesEmptyTitle": {
    message: "연결된 서비스 없음",
    description: "Empty state heading on Linked Services tab",
  },
  "buildSources.servicesEmptyDescription": {
    message: "기존 Web Service, Private Service, Background Worker 또는 Cron Job을 연결해 이 소스의 빌드를 공유하세요.",
    description: "Empty state description on Linked Services tab",
  },
  "buildSources.autoDeployOn": {
    message: "자동 배포 켜짐",
    description: "Badge indicating a linked service auto-deploys new builds",
  },
  "buildSources.autoDeployOff": {
    message: "자동 배포 꺼짐",
    description: "Badge indicating a linked service requires manual deploys",
  },
  "buildSources.changeOrUnlinkSource": {
    message: "소스 변경",
    description: "Link to a service's settings page to switch or unlink its source",
  },
  "buildSources.linkDialogTitle": {
    message: "기존 서비스 연결",
    description: "Heading of the Link Existing Service dialog",
  },
  "buildSources.linkDialogDescription": {
    message: '워크스페이스의 기존 서비스를 "{name}"에 연결합니다. 연결은 배포를 트리거하지 않고 저장됩니다.',
    description: "Description of the Link Existing Service dialog",
  },
  "buildSources.linkDialogNoEligible": {
    message: "이 워크스페이스에서 연결 가능한 서비스가 모두 이미 연결되었거나 아직 없습니다.",
    description: "Message when no linkable unlinked services exist",
  },
  "buildSources.linkDialogServiceLabel": {
    message: "서비스",
    description: "Select label in Link Existing Service dialog",
  },
  "buildSources.linkDialogServicePlaceholder": {
    message: "서비스 선택…",
    description: "Select placeholder in Link Existing Service dialog",
  },
  "buildSources.linkDialogStartCommandHint": {
    message: "네이티브 런타임 빌드 소스에서는 서비스 시작 명령어가 필수입니다.",
    description: "Help text for startCommand input in Link Existing Service dialog",
  },
  "buildSources.linkDialogSubmit": {
    message: "서비스 연결",
    description: "Submit button label in Link Existing Service dialog",
  },
  "buildSources.envImageUnsupportedTitle": {
    message: "Docker 이미지 소스에서는 빌드 시점 환경을 사용할 수 없습니다",
    description: "Fallback heading if an image build source visits /environment",
  },
  "buildSources.envImageUnsupportedBody": {
    message: "빌드 시점 환경 변수와 시크릿 파일은 Git 기반 빌드 소스에서만 지원됩니다.",
    description: "Fallback body if an image build source visits /environment",
  },
  "buildSources.envSaveNote": {
    message: "저장만 하기는 다음 빌드에 변경 사항을 적용합니다. 저장 후 다시 빌드는 지금 빌드를 시작합니다.",
    description: "Top note on Build-time Environment tab: what its two save choices do (w1/m700)",
  },
  "buildSources.envVarsDescription": {
    message: "이 빌드 소스의 빌드 중에 사용할 수 있습니다. 변경 사항은 다음 빌드에 적용됩니다.",
    description: "Environment Variables card description on Build-time Environment tab",
  },
  "buildSources.envGroupsPanelDescription": {
    message: "빌드 시점에 연결되는 워크스페이스 수준 환경 그룹입니다. 변경 사항은 배포 없이 다음 빌드에 적용됩니다.",
    description: "Environment Groups card description on Build-time Environment tab",
  },
  "buildSources.envGroupsNoneLinked": {
    message: "이 빌드 소스에 연결된 환경 그룹이 없습니다.",
    description: "Empty state when no env groups are linked to a build source",
  },
  "buildSources.settingsIdentityTitle": {
    message: "식별자 및 범위",
    description: "Heading of read-only identity card on Settings tab",
  },
  "buildSources.settingsIdentityDescription": {
    message: "이 빌드 소스의 변경할 수 없는 식별자와 범위입니다.",
    description: "Description of read-only identity card on Settings tab",
  },
  "buildSources.settingsFieldId": {
    message: "빌드 소스 ID",
    description: "Label for read-only bds- ID field on Settings tab",
  },
  "buildSources.settingsConfigTitle": {
    message: "빌드 구성",
    description: "Heading of editable settings card on Settings tab",
  },
  "buildSources.settingsNoBuildNote": {
    message: "설정을 저장해도 자동으로 빌드가 시작되지 않습니다.",
    description: "Inline note explaining Settings edits do not rebuild",
  },
  "buildSources.settingsFieldRepoUrl": {
    message: "리포지토리 URL",
    description: "Input label for Git repository URL on Settings tab",
  },
  "buildSources.settingsInvalidRepoUrl": {
    message: "유효한 Git 리포지토리 URL을 입력하세요.",
    description: "Validation error for malformed repo URL on Settings tab",
  },
  "buildSources.settingsInvalidImageUrl": {
    message: "유효한 Docker 이미지 참조를 입력하세요.",
    description: "Validation error for malformed image URL on Settings tab",
  },
  "buildSources.settingsSaveButton": {
    message: "변경 사항 저장",
    description: "Submit button label on Settings tab",
  },
  "buildSources.settingsSaving": {
    message: "저장 중…",
    description: "Submit button label while updateBuildSource is in flight",
  },
  "buildSources.dangerZoneTitle": {
    message: "위험 구역",
    description: "Heading of Delete Build Source card on Settings tab",
  },
  "buildSources.dangerZoneDescription": {
    message: "이 빌드 소스와 빌드 시점 구성을 영구적으로 삭제합니다. 이 작업은 되돌릴 수 없습니다.",
    description: "Description of Delete Build Source card",
  },
  "buildSources.deleteBlockedTitle_other": {
    message: "삭제하기 전에 {count}개 서비스의 연결을 해제하세요",
    description: "Plural alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedDescription": {
    message: "서비스가 참조하고 있는 빌드 소스는 삭제할 수 없습니다. 먼저 연결된 각 서비스를 다른 소스로 전환하세요:",
    description: "Explanation under delete-blocked alert",
  },
  "buildSources.deleteButton": {
    message: "빌드 소스 삭제",
    description: "Destructive button opening the delete confirmation dialog",
  },
  "buildSources.deleteConfirmTitle": {
    message: '"{name}"을(를) 삭제하시겠습니까?',
    description: "Title of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmBody": {
    message: "이 빌드 소스와 빌드 시점 환경이 영구적으로 삭제됩니다. 빌드 기록과 구성은 복구할 수 없습니다.",
    description: "Body of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmPrompt": {
    message: "확인하려면 아래에 {phrase}을(를) 입력하세요.",
    description: "Sudo command prompt inside Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmButton": {
    message: "빌드 소스 삭제",
    description: "Confirm action label inside Delete Build Source confirmation dialog",
  },
  "buildSources.rebuildAndDeploy": {
    message: "다시 빌드하고 배포",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the dialog's title, and the button on a failed build's deploy page that opens it",
  },
  "buildSources.rebuildDialogDescription": {
    message: "bex가 {name}의 최신 커밋을 한 번 빌드한 다음 선택한 각 서비스에 배포합니다.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): what the dialog does; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.linkedServicesLoading": {
    message: "연결된 서비스 불러오는 중",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of the linked services table while its rows load",
  },
  "buildSources.linkedColumnBuild": {
    message: "빌드",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): column heading for the build each linked service runs now",
  },
  "buildSources.linkedThisService": {
    message: "이 서비스",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside the name of the service whose deploy page opened the dialog",
  },
  "buildSources.linkedBuildsBehind_other": {
    message: "{count}개 뒤처짐",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedSelectService": {
    message: "{name}에 배포",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of a linked service's checkbox; {name} is the service's name",
  },
  "buildSources.deployResultStarting": {
    message: "시작 중",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a selected service's status while the build and its deploys are being started",
  },
  "buildSources.deployResultStarted": {
    message: "배포 시작됨",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status once its deploy was started",
  },
  "buildSources.deployResultNotStarted": {
    message: "시작되지 않음",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status when its deploy was not started; the reason is in its tooltip",
  },
  "buildSources.deployResultQueued": {
    message: "대기 중",
    description: "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): a service's status when its deploy waits behind one in progress; the reason is in its tooltip",
  },
  "buildSources.deployQueuedReason": {
    message: "이 서비스에 진행 중인 배포가 있습니다. 워크스페이스의 중복 배포 정책이 대기이므로 이 배포는 진행 중인 배포가 끝나면 시작됩니다.",
    description: "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): tooltip on a queued service's status, why its deploy waits",
  },
  "buildSources.deployNotStartedSuspended": {
    message: "이 서비스는 일시 중지되어 배포되지 않았습니다.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the build skipped it as suspended",
  },
  "buildSources.deployNotStartedShutOff": {
    message: "현재 이 서비스의 배포가 중단되어 배포되지 않았습니다.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when its deploys are shut off (Render's DEPLOYS_SHUT_OFF)",
  },
  "buildSources.deployNotStartedUnknown": {
    message: "이 서비스의 배포를 시작하지 못했습니다.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the answer gives no reason",
  },
  "buildSources.deployBlockedResumeService": {
    message: "빌드를 배포하려면 이 서비스를 재개하세요.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service its owner suspended",
  },
  "buildSources.deployBlockedResumeCronJob": {
    message: "빌드를 배포하려면 이 Cron Job을 재개하세요.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job its owner suspended",
  },
  "buildSources.deployBlockedByPlatformService": {
    message: "bex에서 이 서비스를 일시 중지했기 때문에 빌드를 배포할 수 없습니다.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedByPlatformCronJob": {
    message: "bex에서 이 Cron Job을 일시 중지했기 때문에 빌드를 배포할 수 없습니다.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedSuspendedService": {
    message: "이 서비스는 일시 중지되어 빌드를 배포할 수 없습니다.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended service, when nothing says who suspended it",
  },
  "buildSources.deployBlockedSuspendedCronJob": {
    message: "이 Cron Job은 일시 중지되어 빌드를 배포할 수 없습니다.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended cron job, when nothing says who suspended it",
  },
  "buildSources.rebuildBuildError": {
    message: "빌드를 시작하지 못했습니다.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the build could not be started and the server gave no reason worth showing",
  },
  "buildSources.rebuildNotStarted_other": {
    message: "배포 {count}개가 시작되지 않았습니다.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.linkedServicesLoadError": {
    message: "이 빌드 소스에 연결된 서비스를 불러오지 못했습니다.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the linked services could not be read, beside Try again",
  },
  "buildSources.linkedServicesGone": {
    message: "이 빌드 소스가 더 이상 없거나 볼 권한이 없습니다.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the Build Source was deleted or the member may not read it",
  },
  "buildSources.rebuildSubmitNone": {
    message: "서비스 배포",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the disabled submit button when no service is selected",
  },
  "buildSources.rebuildSubmit_other": {
    message: "서비스 {count}개 배포",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmitting": {
    message: "배포 시작 중",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button while the build and its deploys are being started",
  },
  "buildSources.rebuildStarted_other": {
    message: "배포 {count}개를 시작했습니다",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildQueued_other": {
    message: "진행 중인 배포 뒤에 배포 {count}개를 대기열에 추가했습니다",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildStartedAndQueued_other": {
    message: "{started}를 시작하고 {count}개를 진행 중인 배포 뒤에 대기열에 추가했습니다",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedCount_other": {
    message: "배포 {count}개",
    description: "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.linkServices": {
    message: "서비스 연결",
    description: "Button opening Render's multi-select Link services modal on the Build Source Services tab (w36/m838)",
  },
  "buildSources.linkCapReachedTooltip": {
    message: "빌드 소스에는 최대 {max}개의 서비스만 연결할 수 있습니다.",
    description: "Tooltip when a Build Source has reached Render's 150-linked-services limit",
  },
  "buildSources.linkServicesModalTitle": {
    message: "서비스 연결",
    description: "Heading of the Build Source Link services modal",
  },
  "buildSources.linkServicesModalDescription": {
    message: '"{name}"에 연결할 서비스를 선택하세요.',
    description: "Description of the Build Source Link services modal",
  },
  "buildSources.linkServicesLoadError": {
    message: "워크스페이스 서비스를 불러올 수 없습니다.",
    description: "Error alert when the Link services modal fails to load workspace services",
  },
  "buildSources.linkServicesSearchPlaceholder": {
    message: "서비스 검색…",
    description: "Search input placeholder in the Build Source Link services modal",
  },
  "buildSources.linkServicesClearSearch": {
    message: "검색 지우기",
    description: "Accessible label for the button that clears the Link services search box",
  },
  "buildSources.linkTableSelectAll": {
    message: "연결 가능한 서비스 모두 선택",
    description: "Accessible label for the header checkbox in the Link services table",
  },
  "buildSources.linkTableSelectService": {
    message: "{name} 선택",
    description: "Accessible label for a service row checkbox in the Link services table",
  },
  "buildSources.linkTableService": {
    message: "서비스",
    description: "Service column header in the Link services modal table",
  },
  "buildSources.linkTableEnvironment": {
    message: "환경",
    description: "Environment column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeploy": {
    message: "자동 배포",
    description: "Auto-deploy column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOn": {
    message: "켜짐",
    description: "Auto-deploy enabled badge in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOff": {
    message: "꺼짐",
    description: "Auto-deploy disabled badge in the Link services modal table",
  },
  "buildSources.linkServicesNoEligible": {
    message: "연결할 수 있는 서비스가 없습니다.",
    description: "Empty state in the unsearched Link services modal when no eligible services exist",
  },
  "buildSources.linkServicesNoSearchResults": {
    message: "일치하는 서비스가 없습니다.",
    description: "Empty state when search matches no services in the Link services modal",
  },
  "buildSources.linkNotSeeingService": {
    message: "서비스가 보이지 않나요? {summary}",
    description: "Summary sentence below the unsearched Link services table counting ineligible service reasons",
  },
  "buildSources.ineligibleAlreadyLinkedThis": {
    message: "이미 이 빌드 소스에 연결됨",
    description: "Ineligibility reason when a service is already linked to the current Build Source",
  },
  "buildSources.ineligibleAlreadyLinkedOther": {
    message: "이미 다른 빌드 소스에 연결됨",
    description: "Ineligibility reason when a service is already linked to another Build Source",
  },
  "buildSources.ineligibleDifferentProject": {
    message: "다른 프로젝트에 있음",
    description: "Ineligibility reason when a service belongs to a different project than a project-scoped Build Source",
  },
  "buildSources.ineligibleNotInProject": {
    message: "프로젝트에 속하지 않음",
    description: "Ineligibility reason when a service is not in any project while the Build Source is project-scoped",
  },
  "buildSources.ineligibleDifferentRuntime": {
    message: "이 빌드 소스와 다른 런타임을 사용함",
    description: "Ineligibility reason when a service's runtime is incompatible with the Build Source's runtime",
  },
  "buildSources.ineligibleNoStartCommand": {
    message: "시작 명령어가 없음",
    description: "Ineligibility reason when a service has no start command for a native Git Build Source",
  },
  "buildSources.ineligibleStaticSite": {
    message: "정적 사이트는 빌드 소스에 연결할 수 없음",
    description: "Ineligibility reason for static site services in the Link services modal",
  },
  "buildSources.ineligibleNoPermission": {
    message: "이 서비스를 변경할 권한이 없습니다",
    description: "Ineligibility reason when the caller lacks permission to modify a service (including non-Admins on a Protected Environment)",
  },
  "buildSources.linkProtectedEnvWarning": {
    message: "빌드 소스는 보호된 환경 제어 밖에 있습니다. 이 소스에 접근할 수 있는 사람은 {environments}에 배포되는 내용에 영향을 줄 수 있습니다.",
    description: "Inline warning banner in Link services modal when one or more selected services belong to a Protected Environment",
  },
  "buildSources.linkFooterDeploy_other": {
    message: "서비스 {count}개가 즉시 배포됩니다",
    description: "Footer status in Link services modal when selected services will deploy immediately",
  },
  "buildSources.linkFooterDeployNone": {
    message: "즉시 배포되는 서비스가 없습니다",
    description: "Footer status in Link services modal when no selected service will deploy immediately",
  },
  "buildSources.linkServicesSubmit_other": {
    message: "서비스 {count}개 연결",
    description: "Submit button label in Link services modal when services are selected",
  },
  "buildSources.linkBatchLinked_other": {
    message: "서비스 {count}개를 연결했습니다",
    description: "Toast title after batch-linking services to a Build Source",
  },
  "buildSources.linkBatchDeploying_other": {
    message: "{count}개 배포 중",
    description: "Batch link summary clause when linked services started deploying",
  },
  "buildSources.linkBatchAutoDeployOff_other": {
    message: "{count}개 자동 배포 꺼짐",
    description: "Batch link summary clause when linked services have auto-deploy disabled",
  },
  "buildSources.linkBatchSuspended_other": {
    message: "{count}개 일시 중지됨",
    description: "Batch link summary clause when linked services are suspended",
  },
  "buildSources.linkBatchFailedTitle_other": {
    message: "서비스 {count}개를 연결하지 못했습니다",
    description: "Inline error alert title when services failed to link in a batch",
  },
  "buildSources.manualBuild": {
    message: "수동 빌드",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the menu button on a git Build Source's page",
  },
  "buildSources.buildLatestCommit": {
    message: "최신 커밋 빌드",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry that builds the branch's latest commit at once and deploys it to the linked services with Auto-Deploy on; also the Builds tab's empty-state button",
  },
  "buildSources.buildSpecificCommit": {
    message: "특정 커밋 빌드",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds a chosen commit",
  },
  "buildSources.clearCacheAndBuild": {
    message: "빌드 캐시 삭제 후 빌드",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds the latest commit without the build cache",
  },
  "buildSources.buildCommitDescription": {
    message: "어느 브랜치에서든 커밋을 선택하세요. 그런 다음 배포할 연결된 서비스를 선택하세요.",
    description: "Build a specific commit dialog (w2/m862, Render's): the commit step's description",
  },
  "buildSources.buildCommitClearCache": {
    message: "빌드 캐시 지우기",
    description: "Build a specific commit dialog (w2/m862, Render's): the checkbox that builds the chosen commit without the build cache",
  },
  "buildSources.buildNext": {
    message: "다음",
    description: "Build a specific commit dialog (w2/m862, Render's): the button from the commit step to the linked services step",
  },
  "buildSources.buildBack": {
    message: "뒤로",
    description: "Build a specific commit dialog (w2/m862, Render's): the button from the linked services step back to the commit step",
  },
  "buildSources.buildCommitServicesDescription": {
    message: "bex가 {name}의 커밋 {commit}을(를) 한 번 빌드한 다음 선택한 각 서비스에 배포합니다.",
    description: "Build a specific commit dialog (w2/m862, Render's): the linked services step's description; {commit} is the chosen commit's short SHA, shown as code, and {name} the Build Source's name, shown in bold",
  },
  "buildSources.clearCacheServicesDescription": {
    message: "bex가 빌드 캐시를 지우고 {name}의 최신 커밋을 한 번 빌드한 다음 선택한 각 서비스에 배포합니다.",
    description: "Clear build cache & build dialog (w2/m862, Render's): the dialog's description; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.buildAndDeploySubmit_other": {
    message: "빌드 후 서비스 {count}개에 배포",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildCommitSubmit": {
    message: "커밋 빌드",
    description: "Build a specific commit dialog (w2/m862, Render's): the submit button when no service is selected: the commit builds and deploys nowhere",
  },
  "buildSources.buildSubmit": {
    message: "빌드",
    description: "Clear build cache & build dialog (w2/m862, Render's): the submit button when no service is selected: the build deploys nowhere",
  },
  "buildSources.buildSubmittingBuild": {
    message: "빌드 시작 중",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button while a build that deploys nowhere is starting",
  },
  "buildSources.commitsTitle": {
    message: "커밋",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the section's heading",
  },
  "buildSources.commitsSearchPlaceholder": {
    message: "커밋 검색…",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the search box's placeholder and accessible name",
  },
  "buildSources.commitsLoading": {
    message: "커밋 불러오는 중",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): accessible name of the loading frame",
  },
  "buildSources.commitsLoadErrorTitle": {
    message: "커밋을 불러오지 못했습니다",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the commits could not be read",
  },
  "buildSources.commitsLoadErrorBody": {
    message: "문제가 발생했습니다. 다시 시도해 주세요.",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the read failed on the way to bex",
  },
  "buildSources.commitsProviderErrorBody": {
    message: "Git 제공업체에서 {branch}의 커밋을 가져오지 못했습니다. 다시 시도해 주세요.",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the git provider gave no commits; {branch} is the source's branch",
  },
  "buildSources.commitsEmptyTitle": {
    message: "커밋을 찾을 수 없습니다",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the branch has no commits",
  },
  "buildSources.commitsEmptyBody": {
    message: "{branch}의 최근 커밋이 여기에 표시됩니다.",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the branch has no commits; {branch} is the source's branch",
  },
  "buildSources.linkedTitle": {
    message: "연결된 서비스",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the section's heading",
  },
  "buildSources.linkedSearchPlaceholder": {
    message: "서비스 검색…",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the search box's placeholder and accessible name; it searches the services' names and triggers",
  },
  "buildSources.linkedColService": {
    message: "서비스",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: the service the build deployed to",
  },
  "buildSources.linkedColTrigger": {
    message: "트리거",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: what triggered the deploy",
  },
  "buildSources.linkedColDeployed": {
    message: "배포 시각",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: when the deploy was triggered",
  },
  "buildSources.linkedEmptyTitle": {
    message: "연결된 서비스 없음",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): title when no service has deployed the build",
  },
  "buildSources.linkedEmptyBody": {
    message: "이 빌드를 배포하는 서비스가 여기에 표시됩니다.",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): body when no service has deployed the build",
  },
  "buildSources.linkedTriggerManual": {
    message: "수동",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a person started from the dashboard",
  },
  "buildSources.linkedTriggerAutoDeploy": {
    message: "자동 배포",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a new commit started (the Auto-Deploy setting's name)",
  },
  "buildSources.linkedTriggerApi": {
    message: "API",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy started through the API when its client is unknown (keep API as is)",
  },
  "buildSources.linkedTriggerDeployHook": {
    message: "Deploy Hook",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the service's deploy hook started",
  },
  "buildSources.linkedTriggerFirstDeploy": {
    message: "첫 배포",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a service's first deploy",
  },
  "buildSources.linkedTriggerRollback": {
    message: "롤백",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a rollback",
  },
  "buildSources.linkedTriggerEnvUpdated": {
    message: "환경 업데이트됨",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy an environment change started",
  },
  "buildSources.linkedTriggerConfigUpdated": {
    message: "구성 업데이트됨",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a settings change started",
  },
  "buildSources.linkedTriggerMaintenance": {
    message: "유지 관리",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the platform started for maintenance",
  },
  "buildSources.linkedTriggerBlueprint": {
    message: "Blueprint",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a Blueprint sync started",
  },
  "buildSources.linkedTriggerResumed": {
    message: "재개됨",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy resuming a suspended service started",
  },
  "buildSources.deployNoBuilds": {
    message: "이 빌드 소스에는 배포할 빌드가 없습니다.",
    description: "Build Source Services tab row menu (w35/m1082, Render's bce): tooltip when the source has no builds yet",
  },
  "buildSources.deployLatestInProgress": {
    message: "최신 빌드가 아직 진행 중입니다.",
    description: "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build while the newest build is still running",
  },
  "buildSources.deployLatestUnavailable": {
    message: "최신 빌드는 배포할 수 없습니다. 대신 특정 빌드를 배포하세요.",
    description: "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build when the newest build failed or was canceled",
  },
  "buildSources.deployBuildToServiceBody": {
    message: "{name}에 특정 빌드를 배포합니다.",
    description: "Build Source Services tab Deploy a specific build dialog (w35/m1082, Render's xle): description naming the target service {name}",
  },
  "buildSources.deployingBuildToast": {
    message: "{name}에 빌드를 배포하는 중입니다.",
    description: "Build Source Services tab row menu (w35/m1082, Render's nue): success toast after deploying a build to {name}",
  },
  "buildSources.deployingBuildView": {
    message: "배포 보기",
    description: "Build Source Services tab row menu (w35/m1082, Render's nue): action button on the deployingBuildToast opening the new deploy",
  },
};

export default koBuildSources;
