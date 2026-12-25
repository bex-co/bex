import type { TranslationEntry } from "@/i18n";

const koDatabases: Record<string, TranslationEntry> = {
  "databases.resourceType": {
    message: "데이터베이스",
    description: "Managed Postgres resource type used in document titles",
  },
  "databases.headerType": {
    message: "PostgreSQL",
    description:
      "Small-caps resource type eyebrow above the database name in the header (Render's POSTGRESQL, w3/133)",
  },
  "databases.statTotal": {
    message: "전체 데이터베이스",
    description: "Databases page stat card label",
  },
  "databases.statAvailable": {
    message: "사용 가능",
    description: "Databases page stat card label (healthy databases)",
  },
  "databases.statCreating": {
    message: "생성 중",
    description: "Databases page stat card label (provisioning databases)",
  },
  "databases.cardTitle": {
    message: "데이터베이스",
    description: "Databases table card title",
  },
  "databases.colName": {
    message: "이름",
    description: "Databases table column header",
  },
  "databases.colStatus": {
    message: "상태",
    description: "Databases table column header",
  },
  "databases.colPlan": {
    message: "요금제",
    description: "Databases table column header (compute plan / tier)",
  },
  "databases.colVersion": {
    message: "버전",
    description: "Databases table column header (PostgreSQL major version)",
  },
  "databases.colStorage": {
    message: "스토리지",
    description: "Databases table column header (disk size)",
  },
  "databases.colCreated": {
    message: "생성",
    description: "Databases table column header (relative age from createdAt)",
  },
  "databases.colActions": {
    message: "작업",
    description: "Databases table actions column header (screen-reader only)",
  },
  "databases.statusAvailable": {
    message: "사용 가능",
    description: "Database status badge (CNPG cluster healthy)",
  },
  "databases.statusCreating": {
    message: "생성 중",
    description: "Database status badge (provisioning)",
  },
  "databases.statusRecovering": {
    message: "복구 진행 중",
    description:
      "Database status badge (Render's recovery_in_progress: a point-in-time recovery's new database while its backup is restored, before Creating; w6/m731)",
  },
  "databases.statusRecoveryFailed": {
    message: "복구 실패",
    description:
      "Database status badge (Render's recovery_failed: a point-in-time recovery whose restore failed; it never becomes available and is deleted to try again; w6/m731)",
  },
  "databases.statusRestarting": {
    message: "다시 시작 중",
    description:
      "Database status badge (Render's config_restart: an established store restarting after a config change, restart, or resume — not a first provision)",
  },
  "databases.statusUpgrading": {
    message: "업그레이드 중",
    description: "Database status badge (offline PostgreSQL major upgrade)",
  },
  "databases.statusUnavailable": {
    message: "사용 불가",
    description: "Database status badge (provisioning failed)",
  },
  "databases.statusSuspended": {
    message: "일시 중지됨",
    description:
      "Database status badge (hibernated; suspension wins over the status enum)",
  },
  "databases.statusUnknown": {
    message: "알 수 없음",
    description: "Database status badge for an unrecognized status",
  },
  "databases.errorTitle": {
    message: "데이터베이스를 불러오지 못했습니다",
    description: "Databases list error card title",
  },
  "databases.errorBody": {
    message: "bex-api 요청에 실패했습니다. 연결을 확인한 후 다시 시도하세요.",
    description: "Databases list error card body",
  },
  "databases.emptyTitle": {
    message: "아직 데이터베이스가 없습니다",
    description: "Databases list empty state title",
  },
  "databases.emptyBody": {
    message: "첫 관리형 Postgres를 만들면 여기에 표시됩니다.",
    description: "Databases list empty state body",
  },
  "databases.actionsMenu": {
    message: "{name} 작업",
    description: "Accessible label for the per-row actions trigger",
  },
  "databases.actionDelete": {
    message: "삭제",
    description: "Row action: permanently delete the database",
  },
  "databases.deleteConfirmTitle": {
    message: "{name} 데이터베이스를 삭제할까요?",
    description: "Delete-confirmation dialog title",
  },
  "databases.deleteConfirmBody": {
    message:
      "이 작업은 되돌릴 수 없습니다. 이 Postgres 인스턴스를 삭제하시겠습니까?",
    description: "Delete-confirmation dialog body (Render-style copy)",
  },
  "databases.deleteConfirmPrompt": {
    message: "확인하려면 아래에 {phrase}을(를) 입력하세요.",
    description:
      "Body prompt naming the exact 'sudo delete postgres <name>' phrase (rendered bold by SudoCommandField)",
  },
  "databases.deleteCancel": {
    message: "취소",
    description: "Delete-confirmation dialog cancel button",
  },
  "databases.deleteConfirm": {
    message: "데이터베이스 삭제",
    description: "Delete-confirmation dialog confirm button",
  },
  "databases.deleteSuccess": {
    message: "{name} 삭제 중…",
    description: "Toast after a delete request is accepted",
  },
  "databases.deleteError": {
    message: "{name} 데이터베이스를 삭제하지 못했습니다. 다시 시도하세요.",
    description: "Toast when a delete request fails",
  },
  "databases.createTitle": {
    message: "새 Postgres",
    description: "Create-database dialog title",
  },
  "databases.createDescription": {
    message: "관리형 PostgreSQL 인스턴스를 프로비저닝합니다.",
    description: "Create-database dialog description",
  },
  "databases.fieldName": {
    message: "이름",
    description: "Create-database form field label (database name)",
  },
  "databases.fieldNamePlaceholder": {
    message: "my-database",
    description: "Create-database name input placeholder",
  },
  "databases.fieldNameError": {
    message: "줄 바꿈이나 제어 문자 없이 100자 이하의 이름을 입력하세요.",
    description: "Create-database name validation message",
  },
  "databases.fieldDatabaseName": {
    message: "데이터베이스",
    description: "Create-database physical PostgreSQL database label",
  },
  "databases.fieldDatabaseNamePlaceholder": {
    message: "orders_data",
    description: "Create-database physical PostgreSQL database placeholder",
  },
  "databases.fieldDatabaseUser": {
    message: "사용자",
    description: "Create-database physical PostgreSQL owner-role label",
  },
  "databases.fieldDatabaseUserPlaceholder": {
    message: "orders_owner",
    description: "Create-database physical PostgreSQL owner-role placeholder",
  },
  "databases.fieldPhysicalNameReserved": {
    message: "“{name}”은(는) PostgreSQL 예약어입니다. 다른 이름을 선택하세요.",
    description:
      "Create-database / add-user validation for a name the managed PostgreSQL service reserves (postgres, template0/1, streaming_replica, public, none, pg_*, cnpg_*)",
  },
  "databases.fieldRoleReservedForDatadog": {
    message:
      "“{name}”은(는) Datadog 모니터링용으로 예약되어 있습니다. 다른 이름을 선택하세요.",
    description:
      "Create-database / add-user validation for datadog, the role Datadog monitoring's agent reads the database as (w6/m1097, w6/290)",
  },
  "databases.fieldRoleReservedByPlatform": {
    message: "“{name}”은(는) 플랫폼 예약어입니다. 다른 이름을 선택하세요.",
    description:
      "Add-user validation for primaryuser and render, which Render's add-user form refuses for a new credential (w6/290)",
  },
  "databases.fieldPhysicalNameError": {
    message:
      "소문자, 숫자, 밑줄만 사용해 63자 이하로 입력하고, 문자 또는 밑줄로 시작하세요.",
    description: "Create-database physical PostgreSQL identifier validation",
  },
  "databases.fieldPlan": {
    message: "컴퓨팅 플랜",
    description: "Create-database form field label (plan / tier)",
  },
  "databases.fieldVersion": {
    message: "PostgreSQL 버전",
    description: "Create-database form field label (major version)",
  },
  "databases.fieldDisk": {
    message: "스토리지",
    description: "Create-database form field label (storage size)",
  },
  "databases.fieldDiskFixed": {
    message:
      "이 플랜에는 {size}GB 고정 디스크가 포함됩니다. 스토리지를 직접 설정하려면 더 큰 플랜을 선택하세요.",
    description:
      "Create-database hint under a plan's fixed disk size, e.g. Free (w4/376)",
  },
  "databases.fieldDiskError": {
    message: "{min}~{max} GB 사이의 정수를 입력하세요.",
    description:
      "Create-database validation message when the disk size is below the plan floor or above the volume cap",
  },
  "databases.fieldPublic": {
    message: "공개 액세스",
    description: "Create-database form field label (external endpoint toggle)",
  },
  "databases.fieldPublicHint": {
    message:
      "액세스 제어에서 제한하기 전까지는 유효한 자격 증명이 있으면 모든 IP 주소의 연결을 허용합니다.",
    description:
      "Create-database public toggle helper text; the toggle starts on, as a Render database is reachable by default (w4/553)",
  },
  "databases.fieldPublicHintOff": {
    message:
      "외부 연결이 차단됩니다. 프라이빗 네트워크의 서비스는 계속 연결할 수 있습니다.",
    description:
      "Create-database public toggle helper text once switched off: the database is created private (w4/553)",
  },
  "databases.fieldHighAvailability": {
    message: "고가용성",
    description: "Create-database high availability toggle label (w2/m171)",
  },
  "databases.fieldHighAvailabilityHint": {
    message:
      "다른 노드에서 대기 인스턴스를 실행하며, 프라이머리에 장애가 발생하면 대신 역할을 이어받습니다. 대기 인스턴스는 프라이머리와 동일하게 과금됩니다.",
    description:
      "Create-database HA toggle helper text on a plan that offers HA",
  },
  "databases.fieldHighAvailabilityPlanUnsupported": {
    message:
      "{name} 요금제는 고가용성을 지원하지 않습니다. CPU가 1개 이상인 요금제를 선택하세요.",
    description:
      "Create-database HA toggle helper text when the selected plan is below 1 CPU (Render's rule)",
  },
  "databases.createCancel": {
    message: "취소",
    description: "Create-database dialog cancel button",
  },
  "databases.createSubmit": {
    message: "데이터베이스 생성",
    description: "Create-database dialog submit button",
  },
  "databases.createSuccess": {
    message: "{name} 생성 중…",
    description:
      "Toast after a create request is accepted (provisioning is async)",
  },
  "databases.createError": {
    message: "{name} 데이터베이스를 생성하지 못했습니다. 다시 시도하세요.",
    description: "Toast when a create request fails",
  },
  "databases.capLimitTitle": {
    message: "Postgres 한도에 도달했습니다",
    description:
      "Alert title when the workspace's Postgres creation cap is hit (w7/m9)",
  },
  "databases.capLimitUpgrade": {
    message: "요금제 업그레이드",
    description:
      "Upgrade CTA button inside the Postgres cap-limit Alert (w7/m9)",
  },
  "databases.metaTitle": {
    message: "일반",
    description: "Info page's General card title (Render's General, w6/m1096)",
  },
  "databases.statusReasonClusterFailed": {
    message:
      "데이터베이스 클러스터가 구성을 거부하여 최신 변경 사항을 적용하지 못했습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's ClusterFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonClusterReadFailed": {
    message: "데이터베이스 클러스터의 상태를 읽을 수 없습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's ClusterReadFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonNetworkPolicyFailed": {
    message: "데이터베이스의 네트워크 정책을 적용하지 못했습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's NetworkPolicyFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonDiskAutoscalingFailed": {
    message: "디스크 자동 확장을 적용하지 못했습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's DiskAutoscalingFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonExportFailed": {
    message: "데이터베이스 내보내기를 시작하지 못했습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's ExportFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonPoolerFailed": {
    message: "커넥션 풀러를 프로비저닝하지 못했습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's PoolerFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonExtensionsFailed": {
    message:
      "데이터베이스의 관리형 확장을 설치하지 못해 아직 사용할 수 없습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's ExtensionsFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonPostUpgradeBackupFailed": {
    message: "버전 업그레이드 후 백업을 만들지 못했습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's PostUpgradeBackupFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonMajorVersionUpgradeFailed": {
    message:
      "메이저 버전 업그레이드에 실패했습니다. 데이터베이스는 현재 버전을 유지합니다.",
    description:
      "Why an unavailable database is unavailable: the operator's MajorVersionUpgradeFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonStorageShrinkRejected": {
    message:
      "Postgres 스토리지는 늘리기만 가능합니다. 디스크는 할당된 {size} GB 미만으로 줄일 수 없습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's StorageShrinkRejected Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonRecoveryUnavailable": {
    message: "백업 저장소가 구성되지 않아 데이터베이스를 복원할 수 없습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's RecoveryUnavailable Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonRecoveryFailed": {
    message:
      "원본 데이터베이스의 백업을 복원하지 못해 이 데이터베이스는 사용 가능 상태가 되지 못했습니다. 삭제한 뒤 새 복구를 시작하세요.",
    description:
      "Why a failed recovery failed: the operator's RecoveryFailed Ready reason (bex-api statusReasonCode, w6/m731)",
  },
  "databases.statusReasonBackupStoreUnavailable": {
    message: "데이터베이스의 백업 스토리지를 설정하지 못했습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's BackupStoreUnavailable Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonScheduledBackupFailed": {
    message: "일일 백업을 예약하지 못했습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's ScheduledBackupFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.statusReasonScheduledBackupCleanupFailed": {
    message: "일일 백업 일정을 제거하지 못했습니다.",
    description:
      "Why an unavailable database is unavailable: the operator's ScheduledBackupCleanupFailed Ready reason (bex-api statusReasonCode)",
  },
  "databases.metaStatus": {
    message: "상태",
    description: "Database detail metadata row label",
  },
  "databases.metaPlan": {
    message: "컴퓨팅 플랜",
    description: "Database detail metadata row label",
  },
  "databases.metaVersion": {
    message: "버전",
    description: "Database detail metadata row label",
  },
  "databases.versionLabel": {
    message: "PostgreSQL {version}",
    description: "Formatted PostgreSQL major version label",
  },
  "databases.versionUpgradeDowntime": {
    message:
      "업그레이드하는 동안 데이터베이스와 모든 복제본을 일시적으로 사용할 수 없습니다.",
    description:
      "Version upgrade page: first sentence of the downtime notice under Upgrade this database",
  },
  "databases.versionUpgradeConfirm": {
    message: "PostgreSQL {version}(으)로 업그레이드",
    description:
      "Version upgrade page: the button that starts the upgrade of this database",
  },
  "databases.versionUpgradeAccepted": {
    message: "PostgreSQL {version}(으)로 업그레이드를 시작합니다",
    description: "Toast after a PostgreSQL major-version upgrade is accepted",
  },
  "databases.versionUpgradeError": {
    message: "PostgreSQL 업그레이드를 시작하지 못했습니다. 다시 시도하세요.",
    description: "Fallback error when the PostgreSQL upgrade mutation fails",
  },
  "databases.versionUpgradeDowntimeDetail": {
    message:
      "보통 1시간 이내에 끝납니다. 업그레이드가 끝날 때까지 데이터베이스와 복제본을 사용할 수 없습니다.",
    description: "Version upgrade page: second sentence of the downtime notice",
  },
  "databases.versionUpgradeHeading": {
    message: "Postgres 버전 업그레이드",
    description:
      "Version upgrade page title and document title (Render: Postgres Version Upgrades)",
  },
  "databases.versionUpgradeCurrent": {
    message: "현재 버전: PostgreSQL {version}",
    description:
      "Version upgrade page: badge naming the database's current major version",
  },
  "databases.versionUpgradeLatest": {
    message:
      "이 데이터베이스는 지원되는 최신 버전의 PostgreSQL을 실행하고 있습니다.",
    description:
      "Version upgrade page: shown when the database already runs the latest major",
  },
  "databases.versionUpgradeStepsTitle": {
    message: "업그레이드 단계",
    description: "Version upgrade page: heading over the upgrade steps",
  },
  "databases.versionUpgradeStepsDocs": {
    message: "업그레이드에 대한 자세한 내용은 {docs}를 참고하세요.",
    description:
      "Version upgrade page: sentence after the steps heading; {docs} is the See the docs link",
  },
  "databases.versionUpgradeDocsLink": {
    message: "문서",
    description: "Version upgrade page: link to the upgrade documentation",
  },
  "databases.versionUpgradeChangesTitle": {
    message:
      "업그레이드하면 데이터베이스에 되돌릴 수 없는 다음 변경이 적용됩니다:",
    description:
      "Version upgrade page: title of the list of changes an upgrade makes for good",
  },
  "databases.versionUpgradeChangePitr": {
    message:
      "특정 시점 복구는 업그레이드 시점부터 다시 시작됩니다. 업그레이드 이전 시점으로는 데이터베이스를 복구할 수 없습니다.",
    description:
      "Version upgrade page: irreversible change — point-in-time recovery restarts at the upgrade",
  },
  "databases.versionUpgradeChangeExtensions": {
    message: "설치된 확장 프로그램은 ALTER EXTENSION UPDATE로 업데이트됩니다.",
    description:
      "Version upgrade page: irreversible change — installed extensions are updated with ALTER EXTENSION UPDATE",
  },
  "databases.versionUpgradeChangeNoDowngrade": {
    message: "데이터베이스를 PostgreSQL {version}(으)로 되돌릴 수 없습니다.",
    description:
      "Version upgrade page: irreversible change — no return to the current major",
  },
  "databases.versionUpgradeBlockedTitle": {
    message: "확장 기능 때문에 업그레이드할 수 없습니다",
    description:
      "Version upgrade page: title of the notice listing extensions that block the upgrade",
  },
  "databases.versionUpgradeBlockedBody": {
    message:
      "이 확장 기능이 활성화된 데이터베이스는 업그레이드할 수 없습니다. 먼저 삭제하세요(DROP EXTENSION):",
    description:
      "Version upgrade page: explanation above the list of blocking extensions",
  },
  "databases.versionUpgradeStepsLabel": {
    message: "업그레이드 단계",
    description:
      "Version upgrade page: accessible name of the ordered list of upgrade steps",
  },
  "databases.versionUpgradeCloneStep": {
    message: "이 데이터베이스의 복제본 업그레이드(권장)",
    description:
      "Version upgrade page: title of the first step (Render: Upgrade a clone of this database (recommended))",
  },
  "databases.versionUpgradeCloneBody": {
    message:
      "일회용 사본에서 테스트 업그레이드를 실행해 성공적으로 완료되는지 확인하세요.",
    description: "Version upgrade page: why to clone first",
  },
  "databases.versionUpgradeCloneBilling": {
    message:
      "복제본은 사양이 같은 다른 데이터베이스와 똑같이 청구됩니다. 테스트가 끝나면 복제본을 꼭 삭제하세요.",
    description: "Version upgrade page: clone billing reminder",
  },
  "databases.versionUpgradeCloneAction": {
    message: "이 데이터베이스 복제",
    description:
      "Version upgrade page: button that creates the point-in-time clone",
  },
  "databases.versionUpgradeClonePitr": {
    message: "특정 시점 복구가 준비되면 데이터베이스를 복제할 수 있습니다.",
    description:
      "Version upgrade page: tooltip while the clone button waits for point-in-time recovery",
  },
  "databases.versionUpgradeCloneCreated": {
    message: "복제 데이터베이스를 만들었습니다: {name}",
    description:
      "Version upgrade page: toast after the clone is created; {name} is the clone",
  },
  "databases.versionUpgradeCloneView": {
    message: "Postgres 복제본 보기",
    description: "Version upgrade page: link to the clone's own upgrade page",
  },
  "databases.versionUpgradeCloneError": {
    message: "복제본을 만들지 못했습니다. 다시 시도하세요.",
    description:
      "Version upgrade page: fallback error when the clone cannot be created",
  },
  "databases.versionUpgradeThisStep": {
    message: "이 데이터베이스 업그레이드",
    description:
      "Version upgrade page: title of the step that upgrades this database",
  },
  "databases.versionUpgradeRunning": {
    message: "업그레이드 중...",
    description:
      "Version upgrade page: upgrade button label while the upgrade runs",
  },
  "databases.versionUpgradeNotReady": {
    message:
      "데이터베이스를 사용할 수 있고 특정 시점 복구가 초기화되면 업그레이드할 수 있습니다.",
    description:
      "Version upgrade page: tooltip while the upgrade button waits for the database and point-in-time recovery",
  },
  "databases.versionUpgradeReleaseNotes": {
    message: "릴리스 노트 읽기",
    description:
      "Version upgrade page: link to PostgreSQL's release notes for the target major",
  },
  "databases.versionUpgradeStatusLabel": {
    message: "업그레이드 상태 및 로그",
    description:
      "Version upgrade page: accessible name of a run's status and logs section",
  },
  "databases.versionUpgradeStateInProgress": {
    message: "진행 중",
    description: "Version upgrade page: run state badge",
  },
  "databases.versionUpgradeStateSucceeded": {
    message: "성공",
    description: "Version upgrade page: run state badge",
  },
  "databases.versionUpgradeStateFailed": {
    message: "실패",
    description: "Version upgrade page: run state badge",
  },
  "databases.versionUpgradeLogsEmpty": {
    message: "검색 조건과 일치하는 로그가 여기에 표시됩니다.",
    description:
      "Version upgrade page: empty logs explanation for a finished run",
  },
  "databases.versionUpgradeLogsEmptyRunning": {
    message:
      "검색 조건과 일치하는 로그가 여기에 표시됩니다. 업그레이드가 시작된 후 로그가 표시되기까지 몇 분 걸릴 수 있습니다.",
    description:
      "Version upgrade page: empty logs explanation while the run is in progress",
  },
  "databases.versionUpgradeLastAttempt": {
    message: "마지막 업그레이드 시도",
    description:
      "Version upgrade page: title of the card holding the last finished run",
  },
  "databases.versionUpgradeSucceededTitle": {
    message: "업그레이드 성공",
    description: "Toast title when an upgrade the page watched succeeds",
  },
  "databases.versionUpgradeSucceededBody": {
    message: "데이터베이스가 Postgres {version}(으)로 업데이트되었습니다.",
    description: "Toast body when an upgrade the page watched succeeds",
  },
  "databases.versionUpgradeFailedTitle": {
    message: "업그레이드 실패",
    description: "Toast title when an upgrade the page watched fails",
  },
  "databases.versionUpgradeFailedBannerTitle": {
    message: "업그레이드에 실패했습니다.",
    description:
      "Banner title on Info and the upgrade page for a failed upgrade nobody dismissed",
  },
  "databases.versionUpgradeFailedBody": {
    message:
      "데이터베이스는 여전히 현재 버전으로 실행 중입니다. 업그레이드 로그를 확인하고 문제를 해결한 뒤 다시 시도하세요.",
    description: "Banner and toast body for a failed upgrade",
  },
  "databases.versionUpgradeDismiss": {
    message: "오류 닫기",
    description:
      "Button that acknowledges a failed upgrade (Render: Dismiss error)",
  },
  "databases.versionUpgradeDismissError": {
    message: "오류를 닫지 못했습니다. 다시 시도하세요.",
    description: "Fallback error when acknowledging a failed upgrade fails",
  },
  "databases.versionUpgradeAvailableTitle": {
    message: "PostgreSQL {version}을(를) 사용할 수 있습니다.",
    description: "Info banner title when a newer PostgreSQL major is available",
  },
  "databases.versionUpgradeAvailableBody": {
    message: "업그레이드하면 성능이 향상되고 기능이 추가됩니다.",
    description: "Info banner body when a newer PostgreSQL major is available",
  },
  "databases.versionUpgradeViewOptions": {
    message: "업그레이드 옵션 보기",
    description: "Info banner button that opens the version upgrade page",
  },
  "databases.versionUpgradeAvailableDismiss": {
    message: "닫기",
    description:
      "Accessible name of the button that dismisses the newer-major banner",
  },
  "databases.versionUpgradeLink": {
    message: "버전 업그레이드",
    description:
      "Info Version row link when a newer major is available (Render: Upgrade version)",
  },
  "databases.versionUpgradeViewLink": {
    message: "업그레이드 보기",
    description:
      "Info Version row link while an upgrade runs (Render: View upgrade)",
  },
  "databases.versionUpgradeReviewLink": {
    message: "버전 세부 정보 보기",
    description:
      "Info Version row link on the latest major (Render: Review version details)",
  },
  "databases.versionUpgradeCloneOf": {
    message: "이 데이터베이스는 {name}의 복제본입니다.",
    description:
      "Banner title on a clone made for a test upgrade; {name} is its source database",
  },
  "databases.versionUpgradeCloneOfBody": {
    message:
      "복제본은 사양이 같은 다른 데이터베이스와 똑같이 청구됩니다. 테스트가 끝나면 이 복제본을 꼭 삭제하세요.",
    description: "Banner body on a clone made for a test upgrade",
  },
  "databases.versionUpgradeDeleteClone": {
    message: "이 복제본 삭제",
    description: "Clone banner button that opens the clone's delete action",
  },
  "databases.versionUpgradeGoToOriginal": {
    message: "원본 데이터베이스로 이동",
    description: "Clone banner link to the source database's upgrade page",
  },
  "databases.metaDatabaseName": {
    message: "데이터베이스",
    description: "Database detail metadata row label (the normalized db name)",
  },
  "databases.metaDatabaseUser": {
    message: "사용자",
    description: "Database detail metadata row label (owner role)",
  },
  "databases.metaStorage": {
    message: "스토리지",
    description: "Database detail metadata row label (disk size)",
  },
  "databases.diskAutoscalingLabel": {
    message: "디스크 자동 확장",
    description: "Label beside the database disk-usage chart toggle",
  },
  "databases.diskAutoscalingSize": {
    message: "현재 {current} GB · 최대 {cap} GB",
    description: "Current and maximum Postgres disk size beside autoscaling",
  },
  "databases.diskAutoscalingHint": {
    message:
      "사용량이 90%에 도달하면 스토리지가 50% 늘어나며 5 GB 단위로 올림됩니다. 증설은 되돌릴 수 없으며 6시간에 한 번만 가능합니다.",
    description: "Accessible explanation of Postgres disk autoscaling",
  },
  "databases.diskAutoscalingCurrentSize": {
    message: "현재 {current} GB",
    description: "Current disk size while plan limits are unavailable",
  },
  "databases.diskAutoscalingPlanUnsupported": {
    message:
      "이 요금제는 디스크 자동 확장을 지원하지 않습니다. 기존 설정은 끌 수 있습니다.",
    description: "Plan restriction beside the disk autoscaling switch",
  },
  "databases.diskAutoscalingEnabled": {
    message: "디스크 자동 확장을 켰습니다.",
    description: "Toast after enabling Postgres disk autoscaling",
  },
  "databases.diskAutoscalingDisabled": {
    message: "디스크 자동 확장을 껐습니다.",
    description: "Toast after disabling Postgres disk autoscaling",
  },
  "databases.diskAutoscalingError": {
    message: "디스크 자동 확장을 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast when the disk-autoscaling mutation fails",
  },
  "databases.metaHighAvailability": {
    message: "고가용성",
    description:
      "Database detail metadata row label (HA — single-instance MVP is No)",
  },
  "databases.metaPublic": {
    message: "공개 액세스",
    description: "Database detail metadata row label (external endpoint)",
  },
  "databases.metaExternalHost": {
    message: "외부 호스트",
    description: "Database detail metadata row label (SNI hostname)",
  },
  "databases.metaCreated": {
    message: "생성",
    description: "Database detail metadata row label (relative age)",
  },
  "databases.metaExpires": {
    message: "만료",
    description:
      "Details row: when a free database expires (Render's expiresAt, w8/m126)",
  },
  "databases.expirySoon": {
    message:
      "이 무료 데이터베이스는 {expiresAt}에 만료되며 이후 서비스가 중단됩니다.",
    description: "Warning within 7 days of a free database's expiry",
  },
  "databases.expiryExpired": {
    message:
      "이 무료 데이터베이스는 만료되어 일시 중지되었습니다. 데이터베이스와 데이터는 {deleteAt}에 삭제됩니다.",
    description:
      "Warning on an expired free database during its 14-day grace period",
  },
  "databases.expiryUpgrade": {
    message: "유료 요금제로 업그레이드",
    description: "Link from the expiry warning to the Plan section",
  },
  "databases.expiryHintSoon": {
    message: "곧 만료됨",
    description: "List-row hint on a free database within 7 days of expiry",
  },
  "databases.expiryHintExpired": {
    message: "만료됨",
    description: "List-row hint on an expired free database",
  },
  "databases.statusReasonFreeExpired": {
    message:
      "이 무료 데이터베이스가 만료되었습니다. 유료 요금제로 업그레이드하면 복원됩니다.",
    description:
      "Why a suspended database is suspended: its free plan expired (bex-api statusReasonCode POSTGRES_FREE_EXPIRED, w8/m126)",
  },
  "databases.statusReasonStorageFull": {
    message:
      "이 데이터베이스는 스토리지 한도를 초과하여 데이터 손실을 막기 위해 일시 중지되었습니다. 재개한 뒤 30분 안에 스토리지를 늘리세요. 그렇지 않으면 다시 일시 중지됩니다.",
    description:
      "Why a suspended database is suspended: its storage was full (bex-api statusReasonCode POSTGRES_STORAGE_FULL, w6/m730). The window is the operator's 30-minute grace after a resume",
  },
  "databases.statusReasonStorageFullUnavailable": {
    message:
      "이 데이터베이스는 스토리지가 부족하여 시작할 수 없습니다. 스토리지를 늘리세요. 그렇지 않으면 데이터 손실을 막기 위해 일시 중지됩니다.",
    description:
      "Why a database is unavailable: the operator found its storage full and it is down, typically after Resume Database while CloudNativePG cannot start PostgreSQL without a free WAL segment (bex-api statusReasonCode POSTGRES_STORAGE_FULL_UNAVAILABLE, w6/m730 t005)",
  },
  "databases.yes": {
    message: "예",
    description: "Metadata value for a true boolean field",
  },
  "databases.no": {
    message: "아니요",
    description: "Metadata value for a false boolean field",
  },
  "databases.connTitle": {
    message: "연결",
    description: "Connection-info panel card title",
  },
  "databases.connDescription": {
    message:
      "연결 문자열과 데이터베이스 비밀번호입니다. 요청할 때만 표시되며 자동으로 표시되지 않습니다.",
    description: "Connection-info panel card description",
  },
  "databases.connReveal": {
    message: "연결 정보 표시",
    description: "Button that fetches the connection info on demand",
  },
  "databases.connHide": {
    message: "연결 정보 숨기기",
    description: "Button that clears the revealed connection info",
  },
  "databases.connLogicalReplicationTitle": {
    message: "논리 복제",
    description:
      "Heading of the logical-replication note on the Connections card",
  },
  "databases.connLogicalReplicationBody": {
    message:
      "기본적으로 꺼져 있습니다. Pro 이상 워크스페이스에서는 스토리지가 10GB 이상인 데이터베이스가 bex 안팎의 구독자에게 변경 사항을 게시할 수 있습니다. 사용하려면 {support}하여 이 데이터베이스의 ID, 구독자가 연결할 자격 증명, 읽을 스키마, 모든 테이블을 게시할지 여부를 알려 주세요. 그런 다음 이 데이터베이스의 사용자로 CREATE PUBLICATION … FOR TABLE로 게시를 만들고, 구독자는 풀링 URL이 아닌 외부 URL에 연결하세요. bex 안팎의 다른 데이터베이스를 구독할 수도 있습니다. 같은 방법으로 구독을 만들 자격 증명을 알려 요청하고, 테이블을 만든 뒤 CREATE SUBSCRIPTION을 실행하세요(구독자는 PostgreSQL 16 이상이 필요하므로 이전 버전 데이터베이스는 먼저 업그레이드하세요).",
    description:
      "Logical-replication note on the Connections card: off by default, enabled on request (Render's rules)",
  },
  "databases.logicalReplicationRequestSubject": {
    message: "{id}의 논리적 복제 활성화",
    description:
      "Subject of the mail to bex's support that the logical-replication note's link opens; {id} is the database's dpg- id (w2/m1124)",
  },
  "databases.logicalReplicationRequestBody": {
    message:
      "이 데이터베이스에서 논리적 복제를 활성화해 주세요.\n\n데이터베이스 ID: {id}\n게시자, 구독자 또는 둘 다:\n구독자가 연결할 역할(또는 구독을 만들 역할):\n구독자가 읽을 스키마:\n모든 테이블을 게시할까요? (예 또는 아니요, 아니요라면 어떤 테이블):\n",
    description:
      "Body of that mail: the four inputs Render's support asks for when a logical-replication request is made, as blanks to fill; {id} is the database's dpg- id (w2/m1124)",
  },
  "databases.connPassword": {
    message: "비밀번호",
    description: "Connection-info field label (database password)",
  },
  "databases.connShowPassword": {
    message: "비밀번호 표시",
    description: "Accessible label to unmask the password",
  },
  "databases.connHidePassword": {
    message: "비밀번호 숨기기",
    description: "Accessible label to re-mask the password",
  },
  "databases.connInternal": {
    message: "내부 연결 문자열",
    description: "Connection-info field label (in-cluster URL)",
  },
  "databases.connExternal": {
    message: "외부 연결 문자열",
    description: "Connection-info field label (public URL, TLS)",
  },
  "databases.connReplicaInternal": {
    message: "내부 연결 문자열, 읽기 복제본 {name}",
    description:
      "Connection-info field label for a read replica's in-cluster URL (w5/m1055)",
  },
  "databases.connReplicaExternal": {
    message: "외부 연결 문자열, 읽기 복제본 {name}",
    description:
      "Connection-info field label for a read replica's public URL (w5/m1055)",
  },
  "databases.connPsql": {
    message: "psql 명령",
    description: "Connection-info field label (ready-to-run psql command)",
  },
  "databases.connCaLabel": {
    message: "서버 CA 인증서",
    description: "Connection-info field label (private server CA bundle)",
  },
  "databases.connCaDownload": {
    message: "CA 인증서 다운로드",
    description: "Button downloading the server CA PEM file",
  },
  "databases.connCaHelp": {
    message:
      "외부 연결은 이 데이터베이스의 인증서를 프라이빗 서버 CA로 검증합니다(sslmode=verify-full은 계속 필요합니다). {file}을 다운로드한 뒤 클라이언트가 저장된 파일을 가리키도록 하세요. psql 명령이나 외부 연결 문자열 앞에 다음을 붙이면 됩니다.",
    description:
      "Explanation above the PGSSLROOTCERT example; {file} is the downloaded CA filename",
  },
  "databases.connCaSnippet": {
    message: "다운로드한 CA를 가리키는 환경 변수 접두사 예시",
    description:
      "Accessible label for the copyable PGSSLROOTCERT example snippet",
  },
  "databases.connCertPendingTitle": {
    message: "공개적으로 신뢰되는 인증서를 발급하는 중입니다",
    description:
      "Connections card note title while a public database's Let's Encrypt certificate is still pending (w4/m357)",
  },
  "databases.connCertPendingBody": {
    message:
      "공개적으로 신뢰되는 인증서를 발급하는 중입니다(보통 몇 분 소요). 그동안에는 아래 CA 또는 sslmode=require로 연결하세요. 발급이 완료되면 Render와 같이 외부 URL에 CA가 필요하지 않습니다. 숨겼다가 다시 표시하면 새로 고쳐집니다.",
    description:
      "Connections card note body while the public database certificate is pending",
  },
  "databases.connCertFailedTitle": {
    message: "공개적으로 신뢰되는 인증서가 아직 발급되지 않았습니다",
    description:
      "Connections card note title when issuing a public database's certificate failed (w4/m357)",
  },
  "databases.connCertFailedBody": {
    message:
      "이 데이터베이스의 공개적으로 신뢰되는 인증서 발급에 실패했으며, bex가 자동으로 다시 시도합니다. 그동안에도 CA 방식은 사용할 수 있습니다. 아래 CA 또는 sslmode=require로 연결하세요.",
    description:
      "Connections card note body when the public database certificate failed to issue",
  },
  "databases.connErrorTitle": {
    message: "연결 정보를 불러오지 못했습니다",
    description: "Connection-info panel error title",
  },
  "databases.connErrorBody": {
    message:
      "데이터베이스가 아직 프로비저닝 중이거나 자격 증명을 볼 권한이 없을 수 있습니다.",
    description: "Connection-info panel error body",
  },
  "databases.copied": {
    message: "클립보드에 복사했습니다",
    description: "Toast after copying a connection field",
  },
  "databases.copyError": {
    message: "클립보드에 복사하지 못했습니다",
    description: "Toast when clipboard copy fails",
  },
  "databases.loading": {
    message: "불러오는 중…",
    description: "Generic loading placeholder in a detail panel",
  },
  "databases.dangerDelete": {
    message: "데이터베이스 삭제",
    description: "Detail-page bottom action: permanently delete the database",
  },
  "databases.dangerRestart": {
    message: "데이터베이스 다시 시작",
    description: "Detail-page bottom action: rolling restart of the primary",
  },
  "databases.dangerSuspend": {
    message: "데이터베이스 일시 중지",
    description:
      "Detail-page bottom action: hibernate the database (stop compute, keep data)",
  },
  "databases.dangerResume": {
    message: "데이터베이스 재개",
    description: "Detail-page bottom action: wake a suspended database",
  },
  "databases.actionSuspend": {
    message: "일시 중지",
    description: "Row action: hibernate the database (stop compute, keep data)",
  },
  "databases.actionResume": {
    message: "재개",
    description: "Row action: wake a suspended database",
  },
  "databases.actionRestart": {
    message: "다시 시작",
    description: "Row action: rolling restart of the primary",
  },
  "databases.suspendConfirmTitle": {
    message: "{name} 데이터베이스를 일시 중지할까요?",
    description: "Suspend-confirmation dialog title",
  },
  "databases.suspendConfirmBody": {
    message:
      "컴퓨팅이 중지되어 데이터베이스에 접속할 수 없게 되지만 데이터는 보존됩니다. 언제든 재개하여 다시 사용할 수 있습니다.",
    description: "Suspend-confirmation dialog body",
  },
  "databases.restartConfirmTitle": {
    message: "{name} 데이터베이스를 다시 시작할까요?",
    description: "Restart-confirmation dialog title",
  },
  "databases.restartConfirmBody": {
    message:
      "프라이머리가 다시 시작됩니다. 복구되는 동안 연결이 잠시 끊어집니다.",
    description: "Restart-confirmation dialog body",
  },
  "databases.toastSuspendSuccess": {
    message: "{name} 일시 중지 중…",
    description: "Toast after a suspend request is accepted",
  },
  "databases.toastResumeSuccess": {
    message: "{name} 재개 중…",
    description: "Toast after a resume request is accepted",
  },
  "databases.toastRestartSuccess": {
    message: "{name} 다시 시작 중…",
    description: "Toast after a restart request is accepted",
  },
  "databases.toastLifecycleError": {
    message:
      "{name} 데이터베이스에서 작업을 완료하지 못했습니다. 다시 시도하세요.",
    description: "Toast when a lifecycle verb fails",
  },
  "databases.recoveryTitle": {
    message: "복구",
    description: "Recovery panel card title",
  },
  "databases.recoveryDescription": {
    message:
      "특정 시점 복구와 백업입니다. 복원하면 항상 새 데이터베이스가 만들어지며 현재 데이터베이스는 변경되지 않습니다.",
    description: "Recovery panel card description",
  },
  "databases.recoveryDisabled": {
    message:
      "이 요금제에서는 백업이 활성화되어 있지 않아 복구를 사용할 수 없습니다. 특정 시점 복구를 사용하려면 백업이 포함된 요금제로 업그레이드하세요.",
    description: "Recovery panel state when the plan has no backups",
  },
  "databases.recoveryStoreUnavailable": {
    message:
      "이 데이터베이스의 백업 스토리지를 설정할 수 없어 백업을 사용할 수 없으므로, 지금은 복구를 사용할 수 없습니다.",
    description:
      "Recovery panel state when the plan includes backups but the database's backup storage could not be set up (statusReasonCode BackupStoreUnavailable, w6/305)",
  },
  "databases.recoveryUnavailable": {
    message: "복구 정보를 읽을 수 없습니다. 다시 시도하세요.",
    description: "Recovery panel state when backup metadata could not be read",
  },
  "databases.recoveryEarliest": {
    message: "가장 이른 복원 시점",
    description: "Recovery panel field (earliest recoverable time)",
  },
  "databases.recoveryWindowRange": {
    message: "이 시점부터 10분 전까지 원하는 시간으로 복원할 수 있습니다.",
    description:
      "Recovery panel text under the earliest restore point: how late a restore can go (ten minutes before now, w7/m453)",
  },
  "databases.recoveryWindowNotEstablished": {
    message: "아직 설정되지 않음",
    description: "Recovery panel value before the PITR window is established",
  },
  "databases.recoveryRestore": {
    message: "새 인스턴스로 복원",
    description: "Recovery panel button that opens the restore dialog",
  },
  "databases.recoveryRestoreUnavailable": {
    message: "첫 번째 복구 가능 시점이 만들어지면 복원할 수 있습니다.",
    description: "Reason restore is disabled before the PITR window opens",
  },
  "databases.recoveryCreateExport": {
    message: "내보내기 생성",
    description: "Recovery panel button that triggers an on-demand export",
  },
  "databases.recoveryBackups": {
    message: "백업",
    description: "Recovery panel backup-list heading",
  },
  "databases.recoveryNoBackups": {
    message: "아직 백업이 없습니다.",
    description: "Recovery panel empty backup list",
  },
  "databases.recoveryExportScope": {
    message:
      "내보내기에는 {database} 데이터베이스만 포함됩니다. 이 인스턴스에 생성된 다른 데이터베이스는 포함되지 않습니다.",
    description:
      "Recovery panel note naming the one database a logical export contains (w8/258)",
  },
  "databases.recoveryExports": {
    message: "내보내기",
    description: "Recovery panel export-list heading",
  },
  "databases.recoveryNoExports": {
    message: "아직 내보내기가 없습니다.",
    description: "Recovery panel empty export list",
  },
  "databases.recoveryDownloadExport": {
    message: "다운로드",
    description: "Download an available logical database export",
  },
  "databases.recoveryDownloadUnavailable": {
    message: "이 내보내기는 더 이상 다운로드할 수 없습니다.",
    description: "Toast when Download finds the export is no longer available",
  },
  "databases.recoveryDownloadError": {
    message: "다운로드 링크를 가져오지 못했습니다. 다시 시도하세요.",
    description: "Toast when the download link of an export cannot be fetched",
  },
  "databases.recoveryExportInProgress": {
    message: "이미 내보내기가 진행 중입니다.",
    description: "Reason the create-export button is disabled",
  },
  "databases.recoveryExportTooLarge": {
    message:
      "사용 중인 디스크가 1TB를 초과하는 데이터베이스에서는 내보내기가 비활성화됩니다.",
    description:
      "Render's tooltip when Create export is disabled because the database uses more than 1 TiB of disk (w3/130)",
  },
  "databases.recoveryExportPreparing": {
    message: "내보내기를 아직 준비하는 중입니다.",
    description: "Reason an in-progress export cannot be downloaded",
  },
  "databases.recoveryExportExpired": {
    message: "이 내보내기는 만료되어 파일이 삭제되었습니다.",
    description: "Reason an expired export cannot be downloaded",
  },
  "databases.recoveryExportUnavailable": {
    message: "이 내보내기는 다운로드할 수 없습니다.",
    description: "Fallback reason an export cannot be downloaded",
  },
  "databases.recoveryExportFailure": {
    message: "내보내기 실패: {reason}",
    description: "Logical export failure reason",
  },
  "databases.recoveryExportStatusCreated": {
    message: "생성됨",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusRunning": {
    message: "실행 중",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusAvailable": {
    message: "사용 가능",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusFailed": {
    message: "실패",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusExpiring": {
    message: "만료 예정",
    description: "Logical export status",
  },
  "databases.recoveryExportStatusExpired": {
    message: "만료됨",
    description: "Logical export status",
  },
  "databases.recoveryRestoreTitle": {
    message: "새 데이터베이스로 복원",
    description: "Restore dialog title",
  },
  "databases.recoveryRestoreBody": {
    message:
      "이 데이터베이스의 백업에서 복원한 새 데이터베이스를 프로비저닝합니다. 원본은 변경되지 않습니다.",
    description: "Restore dialog body",
  },
  "databases.recoveryRestoreName": {
    message: "새 데이터베이스 이름",
    description: "Restore dialog field label",
  },
  "databases.recoveryRestoreTime": {
    message: "시점 (선택 사항)",
    description: "Restore dialog target-time field label",
  },
  "databases.recoveryRestoreTimeHint": {
    message: "비워 두면 사용 가능한 가장 최근 시점으로 복원합니다.",
    description: "Restore dialog target-time helper text",
  },
  "databases.recoveryRestoreTimeZone": {
    message: "시간은 사용자의 현지 시간대({zone}) 기준입니다.",
    description: "Restore dialog target-time zone note",
  },
  "databases.recoveryRestoreTimeOutOfWindow": {
    message: "가장 이른 복원 시점과 10분 전 사이의 시간을 선택하세요.",
    description:
      "Restore dialog target-time out-of-window error (the window ends ten minutes before now, w7/m453)",
  },
  "databases.recoveryRetentionWindow_other": {
    message:
      "{plan} 요금제에서는 지난 {count}일 동안의 모든 시점으로 복원할 수 있습니다.",
    description:
      "Recovery panel hint: how far back the workspace plan may restore a Postgres (w7/m453, from bex-api databaseRecoveryInfo.retention)",
  },
  "databases.recoveryRetentionUpgrade_other": {
    message: "{plan} 요금제는 {count}일입니다.",
    description:
      "Recovery panel hint: the cheapest plan that restores further back, and its days (w7/m453)",
  },
  "databases.recoveryRestoreConfirm": {
    message: "복구 시작",
    description:
      "Restore dialog confirm button (Render's Start Recovery, w6/m732)",
  },
  "databases.recoveryCopySettings": {
    message: "기존 설정을 복사할까요?",
    description:
      "Restore dialog question (Render's Copy Existing Settings, w6/m732)",
  },
  "databases.recoveryCopySettingsYes": {
    message: "예",
    description: "Restore dialog Copy Existing Settings answer",
  },
  "databases.recoveryCopySettingsYesHint": {
    message: "새 데이터베이스는 이 데이터베이스의 플랜과 환경을 사용합니다.",
    description:
      "Restore dialog: what Yes to Copy Existing Settings does (w6/m732)",
  },
  "databases.recoveryCopySettingsNo": {
    message: "아니요",
    description: "Restore dialog Copy Existing Settings answer",
  },
  "databases.recoveryCopySettingsNoHint": {
    message: "새 데이터베이스의 플랜과 환경을 선택합니다.",
    description:
      "Restore dialog: what No to Copy Existing Settings does (w6/m732)",
  },
  "databases.recoveryAllowListCopied": {
    message: "IP 허용 목록은 항상 이 데이터베이스에서 복사됩니다.",
    description:
      "Restore dialog note: Render always copies the source's IP allow list to a recovery (w6/m732)",
  },
  "databases.recoveryCustomize": {
    message: "복구 사용자 지정",
    description:
      "Restore dialog button after No, and the title of the step it opens (Render's Customize Recovery, w6/m732)",
  },
  "databases.recoveryCustomizeBody": {
    message:
      "새 데이터베이스의 플랜과 환경을 선택하세요. 이 데이터베이스보다 낮은 플랜은 제공되지 않습니다.",
    description:
      "Customize Recovery description: plan and environment, never a plan below the source's (w6/m732)",
  },
  "databases.recoveryCustomizePlan": {
    message: "플랜",
    description: "Customize Recovery plan list label",
  },
  "databases.recoveryCustomizeEnvironmentPick": {
    message: "환경 선택",
    description: "Customize Recovery environment select placeholder",
  },
  "databases.recoveryCustomizeProjectPick": {
    message: "프로젝트 선택",
    description: "Customize Recovery project select placeholder",
  },
  "databases.recoveryCustomizeBack": {
    message: "뒤로",
    description:
      "Customize Recovery button back to the restore dialog's first step",
  },
  "databases.recoveryCustomizeSourceUnavailable": {
    message: "이 데이터베이스의 설정을 읽을 수 없습니다.",
    description:
      "Customize Recovery error when the source database's plan and placement cannot be read",
  },
  "databases.recoveryExportStarted": {
    message: "내보내기를 시작했습니다.",
    description: "Toast after an export is triggered",
  },
  "databases.recoveryExportError": {
    message: "내보내기를 시작하지 못했습니다. 다시 시도하세요.",
    description: "Toast when an export request fails",
  },
  "databases.recoveryRestoreStarted": {
    message: "{name}(으)로 복원 중…",
    description: "Toast after a restore request is accepted",
  },
  "databases.recoveryRestoreError": {
    message: "복원하지 못했습니다. 다시 시도하세요.",
    description: "Toast when a restore request fails",
  },
  "databases.accessTitle": {
    message: "액세스 제어",
    description: "Access-control panel card title",
  },
  "databases.accessDescription": {
    message: "외부 엔드포인트를 제한하고 데이터베이스 사용자를 관리합니다.",
    description: "Access-control panel card description",
  },
  "databases.accessAllowList": {
    message: "IP 허용 목록",
    description:
      "Access panel section heading (external-endpoint CIDR allowlist)",
  },
  "databases.accessAllowListHint": {
    message:
      "CIDR 규칙을 저장하면 일치하는 소스 IP의 외부 액세스가 활성화됩니다. 빈 목록을 저장하면 외부 연결이 차단됩니다. 내부 액세스는 변경되지 않습니다.",
    description: "Access panel IP allowlist helper text",
  },
  "databases.accessAllowListInternalOnly": {
    message:
      "외부 연결이 비활성화되어 있습니다. 액세스를 활성화하려면 IP 규칙을 하나 이상 저장하세요.",
    description: "External access is disabled; saving rules enables it",
  },
  "databases.accessAllowListEmpty": {
    message: "IP 규칙이 없습니다. 외부 연결을 차단하려면 빈 목록을 저장하세요.",
    description: "Empty datastore allowlist draft and the effect of saving it",
  },
  "databases.accessAllowListAdd": {
    message: "추가",
    description: "Access panel button to add a CIDR to the draft allowlist",
  },
  "databases.accessAllowListDescription": {
    message: "설명 (선택 사항)",
    description:
      "Placeholder for the optional per-entry allowlist description input",
  },
  "databases.accessAllowListCIDR": {
    message: "새 CIDR 블록",
    description: "Accessible label for the add-row CIDR input",
  },
  "databases.accessAllowListCIDRRule": {
    message: "규칙 {number}의 CIDR 블록",
    description: "Accessible label for an existing allowlist CIDR row",
  },
  "databases.accessAllowListDescriptionLabel": {
    message: "새 규칙 설명",
    description: "Accessible label for the add-row description input",
  },
  "databases.accessAllowListDescriptionRule": {
    message: "규칙 {number}의 설명",
    description: "Accessible label for an existing allowlist description row",
  },
  "databases.accessAllowListRemove": {
    message: "{cidr} 제거",
    description: "Accessible label to remove a CIDR chip",
  },
  "databases.accessAllowListMoveUp": {
    message: "{cidr} 위로 이동",
    description: "Accessible label to move an allowlist entry earlier",
  },
  "databases.accessAllowListMoveDown": {
    message: "{cidr} 아래로 이동",
    description: "Accessible label to move an allowlist entry later",
  },
  "databases.accessAllowListInvalid": {
    message: "중복되지 않는 올바른 IPv4 또는 IPv6 CIDR 블록을 입력하세요.",
    description: "Validation error for database allowlist entries",
  },
  "databases.accessAllowListSave": {
    message: "허용 목록 저장",
    description: "Access panel button to persist the allowlist",
  },
  "databases.accessAllowListSaved": {
    message: "허용 목록을 업데이트했습니다.",
    description: "Toast after saving the IP allowlist",
  },
  "databases.accessAllowListError": {
    message: "허용 목록을 저장하지 못했습니다. 다시 시도하세요.",
    description: "Toast when saving the allowlist fails",
  },
  "databases.accessCredentials": {
    message: "자격 증명",
    description:
      "Access panel section heading (Postgres credentials, Render's Credentials section)",
  },
  "databases.accessCredentialsHint": {
    message:
      "새 기본 자격 증명을 추가하면 데이터베이스 비밀번호가 교체됩니다. 연결 정보는 새 자격 증명으로 전환되고, 연결된 서비스는 다음 Blueprint 동기화 때 이를 적용합니다. 이전 자격 증명은 삭제하기 전까지 계속 작동합니다. 사용자 이름을 비워 두면 자동으로 생성됩니다.",
    description: "Access panel credentials helper text",
  },
  "databases.accessCredentialDefault": {
    message: "기본",
    description: "Badge on the database's default credential",
  },
  "databases.accessCredentialAdd": {
    message: "새 기본 자격 증명",
    description:
      "Access panel button to create a credential that becomes the default",
  },
  "databases.accessCredentialName": {
    message: "새 자격 증명 사용자 이름",
    description: "Accessible label for the new-credential username input",
  },
  "databases.accessCredentialNamePlaceholder": {
    message: "사용자 이름(선택 사항)",
    description:
      "Placeholder of the new-credential username input: it may stay blank, and a username is generated (Render, w6/197)",
  },
  "databases.accessCredentialNameTooLong": {
    message: "사용자 이름은 {max}자를 넘을 수 없습니다.",
    description:
      "Add-user validation: Render's add-user form takes a username of at most {max} (50) characters (w6/290)",
  },
  "databases.accessCredentialDelete": {
    message: "{name} 삭제",
    description: "Accessible label to delete a database credential",
  },
  "databases.accessCredentialDeleteTitle": {
    message: "{name} 자격 증명을 삭제할까요?",
    description:
      "Title of the confirmation before deleting a database credential (w4/551)",
  },
  "databases.accessCredentialDeleteBody": {
    message:
      "{name}을(를) 사용하는 모든 연결이 즉시 실패하며, 연결 문자열이 환경 변수에 들어 있는 서비스도 마찬가지입니다. 이 작업은 되돌릴 수 없습니다.",
    description:
      "Body of the credential delete confirmation: retiring the login breaks its clients at once (w4/551)",
  },
  "databases.accessCredentialDeleteConfirm": {
    message: "자격 증명 삭제",
    description:
      "Confirm button of the credential delete confirmation (w4/551)",
  },
  "databases.accessCredentialDefaultLocked": {
    message:
      "기본 자격 증명은 삭제할 수 없습니다. 먼저 새 기본 자격 증명을 추가하세요.",
    description: "Why the delete button is disabled on the default credential",
  },
  "databases.accessCredentialCreated": {
    message:
      "{name}이(가) 기본 자격 증명이 되었습니다. 비밀번호는 연결 정보에서 확인할 수 있습니다.",
    description: "Toast after creating a credential",
  },
  "databases.accessCredentialCreatedSuspended": {
    message:
      "{name}이(가) 기본 자격 증명이 되었습니다. 데이터베이스를 재개하면 연결 정보가 이 자격 증명으로 전환됩니다.",
    description:
      "Toast after creating a credential on a suspended database: connection info keeps the previous default until a resume applies the new one",
  },
  "databases.accessCredentialError": {
    message: "자격 증명을 생성하지 못했습니다. 다시 시도하세요.",
    description: "Toast when creating a credential fails",
  },
  "databases.accessCredentialDeleted": {
    message: "{name} 폐기를 요청했습니다.",
    description:
      "Toast after deleting a credential: the login is retired asynchronously on the next reconcile, so this confirms accepted intent, not a completed revocation",
  },
  "databases.accessCredentialDeleteError": {
    message: "{name} 자격 증명을 삭제하지 못했습니다. 다시 시도하세요.",
    description: "Toast when deleting a credential fails",
  },
  "databases.connPooledInternal": {
    message: "내부 풀링 연결",
    description:
      "Connections card: the pooled-string label (in-cluster, w6/m1096)",
  },
  "databases.poolerPlanUnsupported": {
    message:
      "이 요금제는 커넥션 풀링을 지원하지 않습니다. 풀러를 활성화하려면 지원하는 요금제를 선택하세요.",
    description:
      "General card: under the Connection Pool switch on a plan that cannot pool (w6/m1096)",
  },
  "databases.connPooledExternal": {
    message: "외부 풀링 연결",
    description: "Connections card: the pooled-string label (public, w6/m1096)",
  },
  "databases.connPooledReplicaInternal": {
    message: "내부 풀링 연결, 읽기 복제본 {name}",
    description:
      "Connections card: a read replica's in-cluster pooled-string label (w6/m458, w6/m1096)",
  },
  "databases.connPooledReplicaExternal": {
    message: "외부 풀링 연결, 읽기 복제본 {name}",
    description:
      "Connections card: a read replica's public pooled-string label (w6/m458, w6/m1096)",
  },
  "databases.connPoolerStarting": {
    message:
      "커넥션 풀링을 시작하는 중입니다. PgBouncer가 준비되면 연결 정보를 다시 표시해 풀링된 연결 문자열을 확인하세요.",
    description:
      "Connections card, after a reveal, when pooling is on but the operator has not published the pooler hosts yet (w2/m307, w6/m1096)",
  },
  "databases.poolerToggleLabel": {
    message: "커넥션 풀",
    description:
      "General card: the Connection Pool switch's label (Render's Info > General > Connection Pool, w2/m307, w6/m1096)",
  },
  "databases.poolerHint": {
    message:
      "인스턴스와 함께 커넥션 풀(PgBouncer)을 실행합니다. 풀링된 연결 문자열은 연결에 있습니다.",
    description:
      "General card: help under the Connection Pool switch's label, Render's 'Run a connection pool alongside your instance.' (w6/m1096)",
  },
  "databases.poolerEnableTitle": {
    message: "{name} 데이터베이스의 커넥션 풀링을 활성화할까요?",
    description:
      "Connection-pool enable confirmation title; {name} is the database",
  },
  "databases.poolerDisableTitle": {
    message: "{name} 데이터베이스의 커넥션 풀링을 비활성화할까요?",
    description:
      "Connection-pool disable confirmation title; {name} is the database",
  },
  "databases.poolerEnableBody": {
    message:
      "직접 연결에는 영향이 없으며, 기존 클라이언트는 풀링된 연결 문자열로 전환할 때까지 직접 연결을 계속 사용합니다. PgBouncer가 준비되면 풀링된 연결 문자열이 연결에 표시됩니다.",
    description:
      "Connection-pool enable confirmation body. bex creates PgBouncer and restarts nothing, where Render restarts or fails over (docs/ADR018/bex-ahead-of-render.md, w6/m1093); the pooled strings are on the Connections card (w6/m1096)",
  },
  "databases.poolerDisableBody": {
    message:
      "직접 연결에는 영향이 없습니다. 풀링된 연결 문자열은 더 이상 작동하지 않으므로, 이를 사용하는 클라이언트를 먼저 직접 연결 문자열로 전환하세요.",
    description:
      "Connection-pool disable confirmation body. bex deletes PgBouncer and restarts nothing (w6/m1093)",
  },
  "databases.poolerEnableConfirm": {
    message: "커넥션 풀 활성화",
    description: "Connection-pool enable confirmation button (Render's label)",
  },
  "databases.poolerDisableConfirm": {
    message: "커넥션 풀 비활성화",
    description: "Connection-pool disable confirmation button",
  },
  "databases.poolerEnableSuccess": {
    message: "{name} 데이터베이스의 커넥션 풀링을 활성화하는 중입니다.",
    description: "Toast after the connection-pool enable was accepted",
  },
  "databases.poolerDisableSuccess": {
    message: "{name} 데이터베이스의 커넥션 풀링을 비활성화하는 중입니다.",
    description: "Toast after the connection-pool disable was accepted",
  },
  "databases.poolerEnableError": {
    message: "{name} 데이터베이스의 커넥션 풀링을 활성화하지 못했습니다.",
    description: "Fallback toast when enabling the connection pool fails",
  },
  "databases.poolerDisableError": {
    message: "{name} 데이터베이스의 커넥션 풀링을 비활성화하지 못했습니다.",
    description: "Fallback toast when disabling the connection pool fails",
  },
  "databases.haTitle": {
    message: "고가용성",
    description: "HA panel card title",
  },
  "databases.haDescription": {
    message:
      "자동 페일오버를 지원하는 복제 클러스터입니다. 활성화하면 대기 인스턴스가 항상 인계받을 준비를 하고 있습니다.",
    description: "HA panel card description",
  },
  "databases.haStatus": {
    message: "상태",
    description: "HA panel status row label",
  },
  "databases.haEnabled": {
    message: "활성화됨",
    description: "HA panel status value when HA is active",
  },
  "databases.haDisabled": {
    message: "비활성화됨",
    description: "HA panel status value when HA is off",
  },
  "databases.haFailover": {
    message: "페일오버 실행",
    description: "HA panel button to initiate a planned switchover",
  },
  "databases.haFailoverConfirmTitle": {
    message: "{name} 데이터베이스에서 페일오버를 실행할까요?",
    description: "Failover-confirmation dialog title",
  },
  "databases.haFailoverConfirmBody": {
    message:
      "대기 인스턴스가 프라이머리로 승격됩니다. 전환하는 동안 연결이 잠시 끊어집니다. 프라이머리가 정상일 때의 페일오버로 데이터가 손실되는 일은 거의 없지만, 페일오버 직전 몇 초 동안 프라이머리에 적용된 변경 사항은 손실될 수 있습니다.",
    description:
      "Failover-confirmation dialog body; Render's caveat that a failover almost never loses data (w6/m1093)",
  },
  "databases.haFailoverCancel": {
    message: "취소",
    description: "Failover-confirmation dialog cancel button",
  },
  "databases.haFailoverConfirm": {
    message: "페일오버 실행",
    description: "Failover-confirmation dialog confirm button",
  },
  "databases.haFailoverSuccess": {
    message: "{name} 데이터베이스에서 페일오버를 실행했습니다.",
    description: "Toast after a failover request is accepted",
  },
  "databases.haFailoverError": {
    message:
      "{name} 데이터베이스에서 페일오버를 실행하지 못했습니다. 다시 시도하세요.",
    description: "Toast when a failover request fails",
  },
  "databases.haReadReplicas": {
    message: "읽기 복제본",
    description: "HA panel section heading for named read replicas",
  },
  "databases.haReadReplicasEmpty": {
    message: "이름이 지정된 읽기 복제본이 없습니다.",
    description: "HA panel empty state for read replicas",
  },
  "databases.haReplicaInternal": {
    message: "내부",
    description: "HA panel replica connection label (in-cluster host)",
  },
  "databases.haReplicaExternal": {
    message: "외부",
    description: "HA panel replica connection label (public SNI host)",
  },
  "databases.haAddReplica": {
    message: "읽기 복제본 추가",
    description:
      "HA panel button that opens the add-read-replica dialog (w5/m138)",
  },
  "databases.haAddReplicaTitle": {
    message: "읽기 복제본 추가",
    description: "Add-read-replica dialog title",
  },
  "databases.haAddReplicaBody": {
    message:
      "읽기 복제본은 프라이머리에서 데이터를 스트리밍받아 자체 주소로 읽기 전용 쿼리를 처리하는, 별도로 과금되는 인스턴스입니다.",
    description: "Add-read-replica dialog description",
  },
  "databases.haReplicaNameLabel": {
    message: "이름",
    description: "Add-read-replica dialog name field label",
  },
  "databases.haReplicaNameHint": {
    message:
      "소문자, 숫자, 하이픈만 사용해 최대 {max}자까지 입력할 수 있습니다. 복제본 호스트 이름의 일부가 됩니다.",
    description: "Add-read-replica name hint; max is the API's length limit",
  },
  "databases.haReplicaNameInvalid": {
    message:
      "소문자, 숫자, 하이픈을 사용해 1~{max}자로 입력하고, 문자 또는 숫자로 시작하고 끝나야 합니다.",
    description:
      "Add-read-replica name error; mirrors the API's POSTGRES_READ_REPLICA_NAME_INVALID",
  },
  "databases.haReplicaNameDuplicate": {
    message:
      "이 데이터베이스에는 이미 {name}이라는 이름의 읽기 복제본이 있습니다.",
    description: "Add-read-replica name error for a name already in use",
  },
  "databases.haAddReplicaSubmit": {
    message: "복제본 추가",
    description: "Add-read-replica dialog submit button",
  },
  "databases.haAddReplicaSuccess": {
    message: "읽기 복제본 {name}을 생성하는 중입니다.",
    description: "Toast after a read replica is added",
  },
  "databases.haAddReplicaError": {
    message: "읽기 복제본 {name}을 추가하지 못했습니다.",
    description: "Toast when adding a read replica fails",
  },
  "databases.haRemoveReplica": {
    message: "제거",
    description: "HA panel per-replica remove button",
  },
  "databases.haRemoveReplicaTitle": {
    message: "읽기 복제본 {name}을 제거할까요?",
    description: "Remove-read-replica confirmation title",
  },
  "databases.haRemoveReplicaBody": {
    message:
      "복제본 인스턴스가 삭제되고 연결 문자열이 더 이상 작동하지 않습니다. 프라이머리는 영향을 받지 않습니다.",
    description: "Remove-read-replica confirmation body",
  },
  "databases.haRemoveReplicaConfirm": {
    message: "복제본 제거",
    description: "Remove-read-replica confirm button",
  },
  "databases.haRemoveReplicaSuccess": {
    message: "읽기 복제본 {name}을 제거하는 중입니다.",
    description: "Toast after a read replica is removed",
  },
  "databases.haRemoveReplicaError": {
    message: "읽기 복제본 {name}을 제거하지 못했습니다.",
    description: "Toast when removing a read replica fails",
  },
  "databases.haReplicaPlanUnsupported": {
    message: "이 데이터베이스의 요금제에서는 읽기 복제본을 사용할 수 없습니다.",
    description: "Why Add read replica is disabled: the plan allows none",
  },
  "databases.haReplicaLimitReached": {
    message: "이 데이터베이스는 읽기 복제본 최대 개수({max}개)에 도달했습니다.",
    description:
      "Why Add read replica is disabled: the plan's replica limit is reached",
  },
  "databases.haReplicaStorageTooSmall": {
    message:
      "읽기 복제본에는 스토리지가 최소 {min} GB 필요하지만 이 데이터베이스는 {current} GB입니다.",
    description:
      "Why Add read replica is disabled: storage is below the replica minimum",
  },
  "databases.haNotEnabled": {
    message: "이 데이터베이스는 고가용성이 활성화되어 있지 않습니다.",
    description: "HA panel line when HA is off on a plan that offers it",
  },
  "databases.haPlanUnsupported": {
    message:
      "고가용성에는 CPU가 1개 이상인 요금제가 필요합니다. 이 데이터베이스의 요금제는 고가용성을 제공하지 않습니다.",
    description:
      "HA panel state when HA is off and the current plan is below 1 CPU (w8/m43, Render's rule)",
  },
  "databases.haToggleLabel": {
    message: "고가용성",
    description: "Accessible name of the HA panel's on/off switch (w2/m171)",
  },
  "databases.haStarting": {
    message:
      "다른 노드에서 대기 인스턴스를 시작하는 중입니다. 준비되면 페일오버를 사용할 수 있습니다.",
    description:
      "HA panel line while HA is on but the standby is not ready yet",
  },
  "databases.haStopping": {
    message: "고가용성을 끄는 중입니다. 대기 인스턴스를 제거하고 있습니다.",
    description: "HA panel line while HA is off but the standby still runs",
  },
  "databases.haEnableTitle": {
    message: "{name} 데이터베이스의 고가용성을 활성화할까요?",
    description: "HA enable confirmation title",
  },
  "databases.haEnableBody": {
    message:
      "HA를 활성화하려면 데이터베이스를 다시 시작해야 합니다. 데이터베이스를 일시적으로 사용할 수 없습니다(보통 5분 미만). 이후 프라이머리와 동일한 컴퓨팅 플랜과 스토리지를 갖춘 대기 인스턴스가 다른 노드에서 실행되며, 프라이머리에 장애가 발생하면 자동으로 인계받고 프라이머리와 동일하게 과금됩니다.",
    description:
      "HA enable confirmation body: Render's restart warning, then the standby's plan and storage (w6/m1093)",
  },
  "databases.haEnablePrice": {
    message: "대기 인스턴스로 {price}이(가) 추가됩니다.",
    description:
      "HA enable confirmation price note; {price} is a formatted monthly price: the standby's plan plus its own storage, as the plan review prices it (w6/m1093)",
  },
  "databases.haEnableConfirm": {
    message: "HA 활성화",
    description: "HA enable confirmation button (Render's label)",
  },
  "databases.haDisableTitle": {
    message: "{name} 데이터베이스의 고가용성을 비활성화할까요?",
    description: "HA disable confirmation title",
  },
  "databases.haDisableBody": {
    message:
      "대기 인스턴스가 제거됩니다. 프라이머리에 장애가 발생하면 복구될 때까지 데이터베이스를 사용할 수 없습니다.",
    description: "HA disable confirmation body",
  },
  "databases.haDisableConfirm": {
    message: "고가용성 비활성화",
    description: "HA disable confirmation button",
  },
  "databases.haEnableSuccess": {
    message: "{name} 데이터베이스의 고가용성을 활성화하는 중입니다.",
    description: "Toast after HA was enabled",
  },
  "databases.haDisableSuccess": {
    message: "{name} 데이터베이스의 고가용성을 비활성화하는 중입니다.",
    description: "Toast after HA was disabled",
  },
  "databases.haEnableError": {
    message: "{name} 데이터베이스의 고가용성을 활성화하지 못했습니다.",
    description: "Fallback toast when enabling HA fails",
  },
  "databases.haDisableError": {
    message: "{name} 데이터베이스의 고가용성을 비활성화하지 못했습니다.",
    description: "Fallback toast when disabling HA fails",
  },
  "databases.planPickerHAUnsupported": {
    message:
      "{name} 요금제는 고가용성을 지원하지 않습니다(CPU가 1개 이상 필요). 먼저 고가용성을 비활성화하세요.",
    description:
      "Plan picker refusal when an HA database selects a plan below 1 CPU; mirrors the API message (w8/m43)",
  },
  "databases.planPickerStorageUnsupported": {
    message:
      "{name} 요금제는 스토리지를 최대 {max} GB까지 허용합니다. 이 데이터베이스는 {current} GB이며 줄일 수 없습니다. 스토리지가 충분한 요금제를 선택하세요.",
    description: "Plan change blocked by the database's existing storage",
  },
  "databases.planPickerReplicasUnsupported": {
    message:
      "{name}의 읽기 복제본 한도: {max}개. 이 데이터베이스에는 {current}개가 있습니다.",
    description: "Plan change blocked by the database's read replicas",
  },
  "databases.planPickerAutoscalingUnsupported": {
    message:
      "{name} 요금제는 디스크 자동 확장을 지원하지 않습니다. 먼저 디스크 자동 확장을 끄세요.",
    description: "Plan change blocked while disk autoscaling is enabled",
  },
  "databases.planPickerPoolerUnsupported": {
    message:
      "{name} 요금제는 커넥션 풀링을 지원하지 않습니다. 먼저 풀러를 비활성화하세요.",
    description: "Plan change blocked while a connection pooler is enabled",
  },
  "databases.planTitle": {
    message: "컴퓨팅 플랜",
    description: "Database detail plan-picker card title",
  },
  "databases.planDescription": {
    message:
      "컴퓨팅 플랜을 변경합니다. 대기 인스턴스가 없는 데이터베이스는 적용을 위해 다시 시작되며 1~2분간 사용할 수 없습니다. 데이터는 보존됩니다.",
    description: "Database detail plan-picker card description",
  },
  "databases.planPickerSave": {
    message: "저장",
    description: "Database plan-picker save button",
  },
  "databases.planPickerCancel": {
    message: "취소",
    description: "Database plan-picker cancel / reset button",
  },
  "databases.reviewComputeLead": {
    message: "컴퓨팅 및 스토리지 선택 사항을 검토하세요.",
    description:
      "Postgres plan review: the lead of a compute plan change's review (Render's copy)",
  },
  "databases.reviewStorageLead": {
    message: "스토리지 선택 사항을 검토하세요.",
    description:
      "Postgres plan review: the lead of a storage change's review (Render's copy)",
  },
  "databases.reviewEditHighAvailability": {
    message: "고가용성 편집",
    description:
      "Postgres plan review: accessible name of the High availability line's Edit button, which goes to the High Availability section",
  },
  "databases.reviewReplicaCount_other": {
    message: "복제본 {count}개",
    description:
      "Postgres plan review: the Read replicas line's figure, the database's replica count",
  },
  "databases.reviewStorageInstances_other": {
    message: "{size} GB (인스턴스 {count}개)",
    description:
      'Postgres plan review: the Storage line\'s figure when the size is billed on several instances (primary, HA standby, read replicas); Render writes "GB (x3 instances)"',
  },
  "databases.reviewUnavailableSeconds": {
    message: "업데이트하는 동안 데이터베이스를 몇 초간 사용할 수 없습니다.",
    description:
      "Postgres plan review warning: a database with high availability fails over to its standby, so the outage is seconds (Render's copy)",
  },
  "databases.reviewUnavailableMinutes": {
    message: "업데이트하는 동안 데이터베이스를 몇 분간 사용할 수 없습니다.",
    description:
      "Postgres plan review warning: a database without high availability restarts its only instance, so the outage is minutes (Render's copy)",
  },
  "databases.reviewUnavailableReplicasSeconds": {
    message:
      "업데이트하는 동안 데이터베이스와 복제본을 몇 초간 사용할 수 없습니다.",
    description:
      "Postgres plan review warning: as reviewUnavailableSeconds, for a database with read replicas, which restart too (Render's copy)",
  },
  "databases.reviewUnavailableReplicasMinutes": {
    message:
      "업데이트하는 동안 데이터베이스와 복제본을 몇 분간 사용할 수 없습니다.",
    description:
      "Postgres plan review warning: as reviewUnavailableMinutes, for a database with read replicas, which restart too (Render's copy)",
  },
  "databases.reviewUpdateCompute": {
    message: "컴퓨팅 업데이트",
    description:
      "Postgres plan review: the button that applies a compute plan change (Render's copy)",
  },
  "databases.reviewUpdateStorage": {
    message: "스토리지 업데이트",
    description:
      "Postgres plan review: the button that applies a storage change (Render's copy)",
  },
  "databases.planPickerSuccess": {
    message: "{name}(으)로 요금제를 업데이트하는 중…",
    description: "Toast after a plan update is accepted",
  },
  "databases.planPickerError": {
    message: "요금제를 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast when a plan update fails",
  },
  "databases.storageTitle": {
    message: "스토리지",
    description:
      "Plan section Storage row heading (Render's Plan page Storage section, w2/m307)",
  },
  "databases.storageSize": {
    message: "{size} GB",
    description: "Plan section Storage row: the allocated storage",
  },
  "databases.storageFixed": {
    message:
      "무료 데이터베이스는 스토리지가 고정되어 있습니다. 스토리지를 늘리려면 유료 요금제로 업그레이드하세요.",
    description:
      "Why the Storage Edit button is disabled on a free database (bex-api POSTGRES_STORAGE_PLAN_UNSUPPORTED)",
  },
  "databases.storageAlmostFull": {
    message:
      "데이터베이스가 거의 가득 찼습니다. 데이터베이스를 읽거나 쓸 때 오류가 발생할 수 있으며 자동 백업이 실행되지 않을 수 있습니다. 데이터베이스의 공간을 일부 비우거나 {action}.",
    description:
      "Render's almost-full warning at the top of a Postgres database's Info, Plan and Recovery pages (w3/m656): more than 80% of its storage used and less than 5 GiB left. {action} is databases.storageAlmostFullIncrease or databases.storageAlmostFullUpgrade, drawn as a link to the Plan page, or databases.storageAlmostFullSupport",
  },
  "databases.storageAlmostFullIncrease": {
    message: "스토리지를 늘리세요",
    description:
      "The almost-full warning's ending for storage that can grow: a link to the Plan page's Storage control (Render's copy)",
  },
  "databases.storageAlmostFullUpgrade": {
    message: "스토리지가 더 큰 컴퓨팅 플랜으로 업그레이드하세요",
    description:
      "The almost-full warning's ending for a plan whose storage is fixed: a link to the Plan page's plan picker (Render's copy)",
  },
  "databases.storageAlmostFullSupport": {
    message: "{support}해 맞춤 컴퓨팅 플랜을 만드세요",
    description:
      "The almost-full warning's ending for storage already at its plan's maximum, which no plan grows further (Render's copy); plain text",
  },
  "databases.storageFullTitle": {
    message: "데이터베이스 일시 중지됨: 스토리지 가득 참",
    description:
      "Title of the notice at the top of a database's Info page when bex suspended it because its storage was full (w6/m730)",
  },
  "databases.storageFullSuspended": {
    message:
      "데이터베이스가 스토리지 한도를 초과하여 데이터 손실을 막기 위해 일시 중지되었습니다. 이 페이지 하단의 {resume} 버튼을 클릭한 뒤 30분 안에 {action}. 그렇지 않으면 다시 일시 중지됩니다.",
    description:
      "Body of that notice: Render's 'Running out of storage' steps. {resume} is databases.dangerResume, drawn as a link to the danger zone's button at the bottom of the page; {action} is databases.storageAlmostFullIncrease or databases.storageAlmostFullUpgrade, drawn as a link to the Plan page, or databases.storageAlmostFullSupport",
  },
  "databases.storageFullUnavailableTitle": {
    message: "데이터베이스 사용 불가: 스토리지 가득 참",
    description:
      "Title of the notice at the top of a database's Info page while it is unavailable because its storage is full (w6/m730 t005)",
  },
  "databases.storageFullUnavailable": {
    message:
      "데이터베이스의 스토리지가 부족하여 시작할 수 없습니다. 일시 중지되지 않도록 {action}.",
    description:
      "Body of that notice: Render's 'becomes unhealthy' until storage is added. {action} is databases.storageAlmostFullIncrease or databases.storageAlmostFullUpgrade, drawn as a link to the Plan page, or databases.storageAlmostFullSupport",
  },
  "databases.recoveryFailedTitle": {
    message: "복구 실패",
    description:
      "Title of the notice at the top of a failed point-in-time recovery's Info page (w6/m731)",
  },
  "databases.recoveryFailedDelete": {
    message:
      "{delete} 버튼은 이 페이지 하단에 있습니다. 원본 데이터베이스와 백업은 변경되지 않습니다.",
    description:
      "Last line of that notice. {delete} is databases.dangerDelete, drawn as a link to the danger zone's button at the bottom of the page",
  },
  "databases.storageEdit": {
    message: "편집",
    description:
      "Plan section Storage row button that opens the storage dialog",
  },
  "databases.storageEditAria": {
    message: "스토리지 편집",
    description: "Accessible name of the Storage row's Edit button",
  },
  "databases.storageEditTitle": {
    message: "{name} 스토리지 편집",
    description: "Storage dialog title; {name} is the database",
  },
  "databases.storageEditBody": {
    message:
      "현재 {current} GB보다 큰 {step} GB의 배수를 입력하세요. 한 번 늘린 스토리지는 줄일 수 없습니다.",
    description:
      "Storage dialog description (Render: storage only grows, in 5 GB steps)",
  },
  "databases.storageEditLabel": {
    message: "스토리지 (GB)",
    description: "Storage dialog size field label",
  },
  "databases.storageCooldownLead": {
    message: "스토리지가 최근에 증가했으며 다시 증가할 수 있습니다",
    description:
      'Plan page note while the server\'s 6-hour storage cooldown runs; a relative time ("in 3 hours") follows the sentence',
  },
  "databases.storageEditStep": {
    message: "{step} GB의 정수 배수를 입력하세요.",
    description: "Storage dialog validation: not a whole multiple of 5 GB",
  },
  "databases.storageEditNotGreater": {
    message:
      "현재 {current} GB보다 큰 값을 입력하세요. 스토리지는 줄일 수 없습니다.",
    description:
      "Storage dialog validation: the size is not above the current storage",
  },
  "databases.storageEditTooLarge": {
    message: "{name} 요금제는 스토리지를 최대 {max} GB까지 허용합니다.",
    description:
      "Storage dialog validation: the size is above the plan's maximum; {name} is the plan",
  },
  "databases.storageEditSave": {
    message: "저장",
    description: "Storage dialog submit button",
  },
  "databases.storageEditSuccess": {
    message: "스토리지를 {size} GB로 늘리는 중…",
    description: "Toast after a storage increase is accepted",
  },
  "databases.storageEditError": {
    message: "스토리지를 업데이트하지 못했습니다. 다시 시도하세요.",
    description:
      "Storage dialog fallback error when the server gives no reason",
  },
  "databases.nameEdit": {
    message: "데이터베이스 이름 편집",
    description: "Accessible label for the database-name edit-in-place pencil",
  },
  "databases.nameDescription": {
    message:
      "표시 이름을 변경합니다. 데이터베이스 ID와 모든 연결 정보는 그대로 유지됩니다.",
    description: "Database detail rename row description",
  },
  "databases.nameSuccess": {
    message: "데이터베이스 이름을 {name}(으)로 변경했습니다.",
    description: "Toast after a database rename succeeds",
  },
  "databases.nameError": {
    message: "데이터베이스 이름을 변경하지 못했습니다. 다시 시도하세요.",
    description: "Toast when a database rename fails unexpectedly",
  },
  "databases.nameConflict": {
    message: "이 워크스페이스에 같은 이름의 데이터베이스가 이미 있습니다.",
    description: "Toast when a database rename collides with another name",
  },
  "databases.nameInvalid": {
    message: "줄 바꿈이나 제어 문자 없이 100자 이하의 이름을 입력하세요.",
    description: "Database rename validation message",
  },
  "databases.replicaNameDescription": {
    message: "데이터베이스의 고유한 이름입니다.",
    description:
      "Render's helper under a read replica's Name on its Info (w6/m1160)",
  },
  "databases.replicaNameConflict": {
    message: "이 Postgres에 같은 이름의 읽기 복제본이 이미 있습니다.",
    description:
      "Inline error when a read replica rename collides with another replica of the same Postgres",
  },
  "databases.insightsTitle": {
    message: "인사이트",
    description: "Database insights panel card title",
  },
  "databases.insightsDescription": {
    message: "프로세스, 쿼리 성능, 스토리지, 구성을 실시간으로 살펴봅니다.",
    description: "Database insights panel card description",
  },
  "databases.insightsRefresh": {
    message: "인사이트 새로 고침",
    description: "Accessible label for the insights refresh button",
  },
  "databases.insightsUnavailable": {
    message: "사용할 수 없음 — 이 데이터를 읽지 못했습니다.",
    description:
      "Insights sub-section error state: the read failed although the database should answer",
  },
  "databases.insightsSuspended": {
    message:
      "이 데이터베이스는 일시 중지되었습니다. 인사이트를 보려면 재개하세요.",
    description: "Insights notice while the database is suspended",
  },
  "databases.insightsCreating": {
    message:
      "이 데이터베이스는 아직 생성 중입니다. 사용 가능 상태가 되면 인사이트가 표시됩니다.",
    description: "Insights notice while the database is being created",
  },
  "databases.insightsRecovering": {
    message:
      "이 데이터베이스는 아직 복구 중입니다. 사용 가능 상태가 되면 인사이트가 표시됩니다.",
    description:
      "Insights notice while a point-in-time recovery restores its backup",
  },
  "databases.insightsRecoveryFailed": {
    message:
      "이 데이터베이스는 복구에 실패하여 인사이트가 없습니다. 삭제한 후 원본 데이터베이스에서 새 복구를 시작하세요.",
    description:
      "Insights notice on a failed point-in-time recovery, which stays failed until it is deleted",
  },
  "databases.insightsUpgrading": {
    message:
      "오프라인 PostgreSQL 업그레이드가 실행 중입니다. 데이터베이스가 사용 가능 상태가 되면 인사이트가 다시 표시됩니다.",
    description: "Insights notice while the database is upgrading offline",
  },
  "databases.insightsRestarting": {
    message:
      "이 데이터베이스는 다시 시작 중입니다. 사용 가능 상태가 되면 인사이트가 표시됩니다.",
    description:
      "Insights notice while the database is restarting, which includes a resume",
  },
  "databases.insightsSizeTitle": {
    message: "스토리지",
    description: "Insights panel — database/table sizes sub-section heading",
  },
  "databases.insightsNoSizes": {
    message: "아직 크기 데이터가 없습니다.",
    description: "Insights storage empty state",
  },
  "databases.insightsProcessesTitle": {
    message: "활성 프로세스",
    description: "Insights panel — pg_stat_activity sub-section heading",
  },
  "databases.insightsNoProcesses": {
    message: "활성 프로세스가 없습니다.",
    description: "Insights processes empty state",
  },
  "databases.insightsTopQueriesTitle": {
    message: "상위 쿼리",
    description: "Insights panel — pg_stat_statements sub-section heading",
  },
  "databases.insightsNoTopQueries": {
    message:
      "아직 쿼리가 없습니다. 애플리케이션과 SQL 콘솔에서 실행한 구문이 여기에 표시됩니다.",
    description:
      "Insights top-queries empty state: the read succeeded and nothing the owner ran is in the list. A failed read, including a missing pg_stat_statements, shows insightsUnavailable instead, so this text must not blame the extension",
  },
  "databases.insightsQueryHidden": {
    message: "숨김",
    description:
      "Insights — query cell for a row whose SQL PostgreSQL hides from the reading role",
  },
  "databases.insightsMaskedNote": {
    message:
      "일부 행은 다른 데이터베이스 역할의 것이어서 PostgreSQL이 이 보기에서 SQL을 숨깁니다. 행의 나머지 정보는 실제 값입니다.",
    description:
      "Insights — explanation shown when at least one process or top-query row has masked SQL",
  },
  "databases.insightsTableScansTitle": {
    message: "테이블 스캔",
    description: "Insights panel — pg_stat_user_tables sub-section heading",
  },
  "databases.insightsNoTableScans": {
    message: "아직 스캔 통계가 있는 사용자 테이블이 없습니다.",
    description: "Insights table-scans empty state",
  },
  "databases.insightsParamsDeclaredValue": {
    message: "선언된 값",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsObservedValue": {
    message: "관찰된 설정",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsObservedHint": {
    message:
      "실시간 설정이며, 요청한 값이 적용되었음을 확인해 주지는 않습니다.",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsNotObserved": {
    message:
      "요청한 재정의가 관찰되지 않았습니다. 보류 중이거나 잘못된 값일 수 있습니다.",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsObservationUnavailable": {
    message: "지금은 이 재정의를 확인할 수 없습니다.",
    description: "Declared PostgreSQL parameter observation diagnostic.",
  },
  "databases.insightsParamsTitle": {
    message: "매개변수 재정의",
    description:
      "Insights panel — heading for the parameters this database declares (read-only)",
  },
  "databases.insightsParamsDescription": {
    message:
      "매개변수 재정의가 폐지되기 전에 이 데이터베이스에 선언된 설정입니다. 계속 적용되지만 여기에서는 더 이상 변경할 수 없습니다. 세션 기본값은 SQL 콘솔에서 ALTER DATABASE … SET으로 설정하세요.",
    description:
      "Explains that the declared parameters are read-only legacy settings that still apply, and how to set session defaults instead",
  },
  "databases.insightsEffectiveParamsTitle": {
    message: "기본값이 아닌 매개변수",
    description: "Insights panel — pg_settings sub-section heading",
  },
  "databases.insightsEffectiveParamsDescription": {
    message:
      "플랫폼이 관리하는 항목을 포함해 현재 적용 중인 설정 중 기본값이 아닌 모든 항목입니다. 읽기 전용입니다.",
    description:
      "Explains that the pg_settings table is observed configuration, mostly platform-owned, and cannot be edited",
  },
  "databases.insightsNoParams": {
    message: "모든 매개변수가 기본값입니다.",
    description: "Insights parameter-overrides empty state",
  },
  "databases.insightsColTable": {
    message: "테이블",
    description: "Insights table column header (table name)",
  },
  "databases.insightsColRelation": {
    message: "테이블 또는 인덱스",
    description:
      "Insights sizes column header (a table's or an index's name; tables and indexes are listed together)",
  },
  "databases.insightsIndexOn": {
    message: "{table}의 인덱스",
    description:
      "Insights sizes: suffix naming the table an index row belongs to; {table} is the quoted schema-qualified table name",
  },
  "databases.insightsColSize": {
    message: "크기",
    description: "Insights table column header (relation size)",
  },
  "databases.insightsColUser": {
    message: "사용자",
    description: "Insights processes column header (pg role)",
  },
  "databases.insightsColState": {
    message: "상태",
    description: "Insights processes column header (active/idle/…)",
  },
  "databases.insightsColDuration": {
    message: "소요 시간",
    description: "Insights processes column header (seconds since query start)",
  },
  "databases.insightsColQuery": {
    message: "쿼리",
    description: "Insights column header (SQL text, truncated)",
  },
  "databases.insightsColCalls": {
    message: "호출 수",
    description: "Insights top-queries column header (invocation count)",
  },
  "databases.insightsColTotalTime": {
    message: "총 시간",
    description: "Insights top-queries column header (total exec time)",
  },
  "databases.insightsColMeanTime": {
    message: "평균 시간",
    description: "Insights top-queries column header (mean exec time per call)",
  },
  "databases.insightsColSeqScans": {
    message: "순차 스캔",
    description: "Insights table-scans column header (sequential scan count)",
  },
  "databases.insightsColIdxScans": {
    message: "인덱스 스캔",
    description: "Insights table-scans column header (index scan count)",
  },
  "databases.insightsColLiveRows": {
    message: "라이브 행",
    description:
      "Insights table-scans column header (estimated live row count)",
  },
  "databases.insightsColParam": {
    message: "매개변수",
    description:
      "Insights parameter-overrides column header (pg_settings.name)",
  },
  "databases.insightsColSetting": {
    message: "설정값",
    description:
      "Insights parameter-overrides column header (pg_settings.setting)",
  },
  "databases.insightsColSource": {
    message: "출처",
    description:
      "Insights parameter-overrides column header (pg_settings.source)",
  },
  "databases.sqlTitle": {
    message: "SQL 콘솔",
    description: "Database detail SQL console card title",
  },
  "databases.sqlDescription": {
    message:
      "이 데이터베이스에 SQL 구문을 하나씩 실행합니다. 결과는 500행으로 제한되며 쿼리는 10초 후 시간 초과됩니다.",
    description: "Database SQL console safety summary",
  },
  "databases.sqlEditorLabel": {
    message: "SQL 쿼리",
    description: "Accessible label for the SQL editor",
  },
  "databases.sqlShortcut": {
    message: "Ctrl+Enter 또는 ⌘+Enter를 눌러 실행",
    description: "SQL console keyboard shortcut hint",
  },
  "databases.sqlCreating": {
    message:
      "이 데이터베이스는 아직 생성 중입니다. 사용 가능 상태가 되면 SQL을 실행할 수 있으며, 쿼리와 기록은 유지됩니다.",
    description: "SQL console notice while the database is creating (w4/177)",
  },
  "databases.sqlRecovering": {
    message:
      "이 데이터베이스는 아직 복구 중입니다. 사용 가능 상태가 되면 SQL을 실행할 수 있으며, 쿼리와 기록은 유지됩니다.",
    description:
      "SQL console notice while a point-in-time recovery restores its backup (w6/m731)",
  },
  "databases.sqlRecoveryFailed": {
    message:
      "이 데이터베이스는 복구에 실패하여 SQL을 실행할 수 없습니다. 삭제한 후 원본 데이터베이스에서 새 복구를 시작하세요.",
    description:
      "SQL console notice on a failed point-in-time recovery, which stays failed until it is deleted (w6/203)",
  },
  "databases.sqlUpgrading": {
    message:
      "오프라인 PostgreSQL 업그레이드가 실행 중입니다. 데이터베이스가 사용 가능 상태가 되면 SQL을 다시 실행할 수 있으며, 쿼리와 기록은 유지됩니다.",
    description: "SQL console notice while the database is upgrading (w4/177)",
  },
  "databases.sqlRestarting": {
    message:
      "이 데이터베이스는 다시 시작 중입니다. 사용 가능 상태가 될 때까지 기다린 후 SQL을 실행하세요. 쿼리와 기록은 유지됩니다.",
    description: "SQL console notice while the database is restarting (w4/177)",
  },
  "databases.sqlSuspended": {
    message:
      "이 데이터베이스는 일시 중지되었습니다. SQL을 실행하려면 재개하세요. 쿼리와 기록은 유지됩니다.",
    description: "SQL console notice while the database is suspended",
  },
  "databases.sqlRun": {
    message: "쿼리 실행",
    description: "SQL console run button",
  },
  "databases.sqlRunning": {
    message: "실행 중…",
    description: "SQL console run button while a query is executing",
  },
  "databases.sqlUnknownError": {
    message: "쿼리를 실행하지 못했습니다. 다시 시도하세요.",
    description: "SQL console fallback error",
  },
  "databases.sqlReturnedRows_other": {
    message: "{count}개 행 반환됨",
    description: "SQL console SELECT result count (plural)",
  },
  "databases.sqlAffectedRows_other": {
    message: "{count}개 행 영향받음",
    description: "SQL console write result count (plural)",
  },
  "databases.sqlTruncated": {
    message: "결과가 {limit}행으로 제한되었습니다",
    description: "SQL console backend row-cap notice",
  },
  "databases.sqlNull": {
    message: "NULL",
    description: "SQL console null cell value",
  },
  "databases.sqlNullLabel": {
    message: "SQL NULL (값 없음)",
    description:
      "SQL console accessible meaning of a null cell, distinct from the literal text NULL",
  },
  "databases.sqlNoRows": {
    message: "쿼리가 행을 반환하지 않았습니다.",
    description: "SQL console empty result message",
  },
  "databases.sqlPrevious": {
    message: "이전",
    description: "SQL result pagination previous button",
  },
  "databases.sqlNext": {
    message: "다음",
    description: "SQL result pagination next button",
  },
  "databases.sqlPage": {
    message: "{page} / {pages} 페이지",
    description: "SQL result pagination position",
  },
  "databases.sqlHistory": {
    message: "쿼리 기록",
    description: "SQL console session history heading",
  },
  "databases.sqlClearHistory": {
    message: "지우기",
    description: "SQL console clear-history button",
  },
  "databases.sqlNoHistory": {
    message: "이 브라우저 세션에서 실행한 쿼리가 여기에 표시됩니다.",
    description: "SQL console empty history message",
  },
  "databases.sqlConfirmTitle": {
    message: "데이터를 수정할 수 있는 구문을 실행할까요?",
    description: "SQL console write confirmation title",
  },
  "databases.sqlConfirmDescription": {
    message:
      "이 구문은 읽기 전용으로 인식되지 않습니다. 데이터베이스 데이터를 변경하거나 삭제할 수 있으며 bex에서 되돌릴 수 없습니다.",
    description: "SQL console write confirmation warning",
  },
  "databases.sqlConfirmCancel": {
    message: "취소",
    description: "SQL console write confirmation cancel button",
  },
  "databases.sqlConfirmRun": {
    message: "구문 실행",
    description: "SQL console confirmed write action",
  },
  // --- Sidebar and page headings (w3/m641) ---
  "databases.navInfo": {
    message: "정보",
    description:
      "Postgres sidebar entry and page heading: the database's Info page (general details, connections, access, SQL console)",
  },
  "databases.navLogs": {
    message: "로그",
    description:
      "Postgres sidebar entry and page heading: the database's Logs page",
  },
  "databases.navMetrics": {
    message: "메트릭",
    description:
      "Postgres sidebar entry and page heading: the database's Metrics page",
  },
  "databases.navPlan": {
    message: "플랜",
    description:
      "Postgres sidebar entry and page heading: the database's Plan page (compute plan, storage, high availability)",
  },
  "databases.navApps": {
    message: "앱",
    description:
      "Postgres sidebar entry and page heading: the database's Apps page (pgAdmin, PgHero)",
  },
  "databases.navRecovery": {
    message: "복구",
    description:
      "Postgres sidebar entry and page heading: the database's Recovery page (point-in-time recovery, exports)",
  },
  "databases.logsRangeLabel": {
    message: "시간 범위",
    description: "Managed Postgres log range filter label",
  },
  "databases.logsLoading": {
    message: "데이터베이스 로그를 불러오는 중…",
    description: "Managed Postgres logs loading state",
  },
  "databases.logsEmptyTitle": {
    message: "아직 데이터베이스 로그가 없습니다",
    description: "Managed Postgres logs empty-state title",
  },
  "databases.logsEmptyBody": {
    message: "이 시간 범위의 Postgres 출력이 여기에 표시됩니다.",
    description: "Managed Postgres logs empty-state body",
  },
  "databases.fieldNameDescription": {
    message: "Postgres 인스턴스의 고유한 이름입니다.",
    description: "Create-Postgres Name row description",
  },
  "databases.fieldDatabaseNameDescription": {
    message:
      "Postgres dbname이며 생성할 때만 설정할 수 있습니다. 비워 두면 자동으로 생성됩니다.",
    description:
      "Create-Postgres Database row description: the physical dbname, create-time only",
  },
  "databases.fieldDatabaseUserDescription": {
    message:
      "데이터베이스를 소유하는 Postgres 사용자이며 생성할 때만 설정할 수 있습니다. 비워 두면 자동으로 생성됩니다.",
    description:
      "Create-Postgres User row description: the physical owner role, create-time only",
  },
  "databases.fieldPlanDescription": {
    message:
      "데이터베이스의 RAM과 CPU를 설정합니다. 컴퓨팅은 나중에 변경할 수 있습니다.",
    description: "Create-Postgres plan row description (Render's Compute)",
  },
  "databases.planPickerFree": {
    message:
      "무료 데이터베이스는 30일 후 만료되며 테스트와 프로토타이핑 용도로 제공됩니다.",
    description:
      "Render's Free note on the Postgres plan pickers (its `freePlanNotice` for Postgres), above the create page plan list and below an existing database's Plan list when Free is selected (w4/m727)",
  },
  "databases.fieldDiskDescription": {
    message:
      "데이터베이스 용량(GB)입니다. 나중에 늘릴 수는 있지만 줄일 수는 없습니다.",
    description:
      "Create-Postgres Storage row description (Render: storage only grows)",
  },
  "databases.fieldDiskUnit": {
    message: "GB",
    description: "Unit after the create-Postgres storage input",
  },
  "databases.fieldVersionDescription": {
    message: "데이터베이스가 실행할 PostgreSQL 메이저 버전입니다.",
    description: "Create-Postgres version row description",
  },
  // --- Apps: admin apps (Render's Postgres Apps page, w4/m551) ---
  "databases.adminAppsTitle": {
    message: "앱",
    description:
      "Database page Apps section title and navigation label (Render's Postgres Apps page)",
  },
  "databases.adminAppsDescription": {
    message:
      "이 데이터베이스와 같은 환경에 관리 앱을 웹 서비스로 배포하고 프라이빗 네트워크로 연결합니다.",
    description:
      "Database page Apps section description; names no region, which in bex places nothing (ADR128 D7, w10/064)",
  },
  "databases.adminAppsErrorTitle": {
    message: "앱을 불러올 수 없습니다",
    description: "Database Apps section load error title",
  },
  "databases.adminAppsErrorBody": {
    message:
      "이 데이터베이스의 앱을 불러오는 중 문제가 발생했습니다. 잠시 후 다시 시도하세요.",
    description: "Database Apps section load error body",
  },
  "databases.adminAppPgAdminDescription": {
    message:
      "범용 PostgreSQL 관리 도구입니다. 스키마, 테이블, 인덱스를 관리하고 일회성 쿼리를 실행해 쿼리 플랜을 확인할 수 있습니다.",
    description: "pgAdmin card description (Render's copy)",
  },
  "databases.adminAppPgHeroDescription": {
    message:
      "데이터베이스 성능 대시보드입니다. 리소스 사용량을 모니터링하고 활성 연결을 분석하며 최근 쿼리를 살펴 병목 지점을 찾을 수 있습니다.",
    description: "PgHero card description (Render's copy)",
  },
  "databases.adminAppDocs": {
    message: "문서 보기",
    description: "Admin app card link to the app's documentation",
  },
  "databases.adminAppDeploy": {
    message: "앱 배포",
    description: "Admin app card button that opens the deploy dialog",
  },
  "databases.adminAppOpen": {
    message: "앱 열기",
    description:
      "Deployed admin app card button that opens the app in a new tab",
  },
  "databases.adminAppManage": {
    message: "관리",
    description: "Deployed admin app card link to its service page",
  },
  "databases.adminAppDialogTitle": {
    message: "{app} 앱 만들기",
    description: "Admin app deploy dialog title; {app} is pgAdmin or PgHero",
  },
  "databases.adminAppDialogDescription": {
    message:
      "데이터베이스와 같은 환경에 새 웹 서비스를 배포합니다. 다른 웹 서비스처럼 구성할 수 있습니다.",
    description:
      "Admin app deploy dialog body: Render's sentence without the word region, which in bex places nothing (ADR128 D7, w10/064)",
  },
  "databases.adminAppAuthentication": {
    message: "인증",
    description: "Admin app deploy dialog login section heading",
  },
  "databases.adminAppAuthenticationHint": {
    message:
      "{app} 인스턴스의 사용자 이름과 비밀번호를 자동으로 생성했습니다. 아래에서 변경할 수 있습니다.",
    description:
      "Admin app deploy dialog login section text; {app} is the app name",
  },
  "databases.adminAppUsername": {
    message: "사용자 이름",
    description: "Admin app deploy dialog username field label",
  },
  "databases.adminAppPassword": {
    message: "비밀번호",
    description: "Admin app deploy dialog password field label",
  },
  "databases.adminAppShow": {
    message: "{field} 표시",
    description:
      "Accessible label of the button that unmasks a login field; {field} is its label",
  },
  "databases.adminAppHide": {
    message: "{field} 숨기기",
    description:
      "Accessible label of the button that masks a login field; {field} is its label",
  },
  "databases.adminAppMonthlyCharges": {
    message: "월별 요금",
    description: "Admin app deploy dialog billing section heading",
  },
  "databases.adminAppMonthlyChargesHint": {
    message:
      "웹 서비스 인스턴스는 초 단위로 일할 청구됩니다. 아래 요금은 {app}의 요금만 반영합니다.",
    description:
      "Admin app deploy dialog billing section text; {app} is the app name",
  },
  "databases.adminAppBillingStarter": {
    message: "웹 서비스 - Starter 인스턴스",
    description:
      "Admin app deploy dialog billing line for a Starter web service",
  },
  "databases.adminAppBillingFree": {
    message: "웹 서비스 - Free 인스턴스",
    description: "Admin app deploy dialog billing line for a Free web service",
  },
  "databases.adminAppBillingDisk": {
    message: "디스크 - {size}GB",
    description:
      "Admin app deploy dialog billing line for its disk; {size} is in GB",
  },
  "databases.adminAppBillingPrice": {
    message: "${usd} / 월",
    description:
      "Admin app deploy dialog billing line price; {usd} is a dollar amount",
  },
  "databases.adminAppDeploySubmit": {
    message: "{app} 배포",
    description: "Admin app deploy dialog submit button; {app} is the app name",
  },
  "databases.adminAppDeployed": {
    message: "{app}을(를) {service}(으)로 배포했습니다.",
    description:
      "Toast after an admin app deploys; {service} is its new service's name",
  },
  "databases.adminAppDeployError": {
    message: "앱을 만들 수 없습니다. 다시 시도하시겠습니까?",
    description: "Admin app deploy dialog generic failure",
  },
  "databases.adminAppPaymentRequired": {
    message: "{app}을(를) 배포하려면 이 워크스페이스에 결제 수단을 추가하세요.",
    description:
      "Admin app deploy dialog message when billing onboarding was closed without a payment method",
  },
  "databases.adminAppErrorTitle": {
    message: "오류",
    description: "Admin app deploy dialog error title",
  },
  "databases.connectInternalTitle": {
    message: "내부 데이터베이스 URL",
    description:
      "Header Connect menu, Internal tab: the private-network URL's title (Render's copy, w3/m675)",
  },
  "databases.connectExternalTitle": {
    message: "외부 데이터베이스 URL",
    description:
      "Header Connect menu, External tab: the public URL's title (Render's copy, w3/m675)",
  },
  "databases.connectCliTitle": {
    message: "PSQL 명령",
    description:
      "Header Connect menu, External tab: the `bex psql <id>` command's title (Render's copy, w3/m675)",
  },
  "databases.connectCertPendingBody": {
    message:
      "공개적으로 신뢰되는 인증서를 발급하는 중입니다(보통 몇 분 소요). 그동안에는 정보 페이지의 {link} 카드에 있는 CA 또는 sslmode=require로 연결하세요. 발급이 완료되면 Render와 같이 외부 URL에 CA가 필요하지 않습니다. 연결을 다시 열면 새로 고쳐집니다.",
    description:
      "Header Connect menu, External tab: the note above the external URL while the public database's certificate is pending (w3-routine/247); {link} is databases.connTitle, linking Info's Connections card, where the CA is",
  },
  "databases.connectCertFailedBody": {
    message:
      "이 데이터베이스의 공개적으로 신뢰되는 인증서 발급에 실패했으며, bex가 자동으로 다시 시도합니다. 그동안에도 CA 방식은 사용할 수 있습니다. 정보 페이지의 {link} 카드에 있는 CA 또는 sslmode=require로 연결하세요.",
    description:
      "Header Connect menu, External tab: the note above the external URL when the public database's certificate failed to issue (w3-routine/247); {link} is databases.connTitle, linking Info's Connections card, where the CA is",
  },
  "databases.datadogKeyLabel": {
    message: "Datadog API 키",
    description:
      "Datadog API Key field label on the create form, the Add Datadog API Key dialog, Info's General row and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogKeyHelp": {
    message:
      "Datadog로 메트릭을 보내는 데 사용할 API 키입니다. 설정하면 Datadog 모니터링이 활성화됩니다.",
    description:
      "Help under the Datadog API Key field on the create form and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogSiteLabel": {
    message: "Datadog 리전",
    description:
      "Datadog site select label on the create form, the Add Datadog API Key dialog and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogSiteHelp": {
    message: "Datadog로 메트릭을 보내는 데 사용할 리전 키입니다.",
    description:
      "Help under the Datadog Region select on the create form and Customize recovery (Render's words, w6/m1098)",
  },
  "databases.datadogSiteDefault": {
    message: "{site} (기본값)",
    description:
      "The default Datadog site's option; {site} is its id, US1 (Render's \"US1 (default)\", w6/m1098)",
  },
  "databases.datadogRecoveryHint": {
    message: "비워 두면 이 데이터베이스의 Datadog API 키와 리전을 복사합니다.",
    description:
      "Customize recovery hint: an empty Datadog API key copies the source's key and region (w6/m1098)",
  },
  "databases.datadogConfigured": {
    message: "구성됨",
    description:
      "Info › General's Datadog API Key toggle when a key is set (Render's words, w6/m1098)",
  },
  "databases.datadogNotConfigured": {
    message: "구성되지 않음",
    description:
      "Info › General's Datadog API Key toggle when no key is set (Render's words, w6/m1098)",
  },
  "databases.datadogAddTitle": {
    message: "Datadog API 키 추가",
    description:
      "Title of the dialog the Datadog API Key toggle opens (Render's words, w6/m1098)",
  },
  "databases.datadogAddBody": {
    message:
      "Datadog 통합을 활성화하면 Postgres 인스턴스의 호스트와 디스크에 관한 메트릭을 더 많이 받을 수 있습니다.",
    description:
      "Add Datadog API Key dialog body, before its Read the docs link (Render's words, w6/m1098)",
  },
  "databases.datadogReadDocs": {
    message: "문서 읽기",
    description:
      "Add Datadog API Key dialog link to the Datadog docs (Render's words, w6/m1098)",
  },
  "databases.datadogKeyRequired": {
    message: "API 키는 필수입니다",
    description:
      "Add Datadog API Key dialog: submitted without a key (Render's words, w6/m1098)",
  },
  "databases.datadogKeyTooLong": {
    message: "datadogAPIKey는 최대 {max}자까지 입력할 수 있습니다",
    description:
      "Add Datadog API Key dialog: the key is longer than {max} characters (Render's words, naming its form field datadogAPIKey, which is not translated; w6/322)",
  },
  "databases.datadogAddErrorTitle": {
    message: "오류:",
    description:
      "Add Datadog API Key dialog: the title before the server's refusal (Render's words, w6/m1098)",
  },
  "databases.datadogAddError": {
    message: "Datadog API 키를 추가하는 중 오류가 발생했습니다.",
    description:
      "Add Datadog API Key dialog: the fallback when the server's refusal has no message (w6/m1098)",
  },
  "databases.datadogAddWarning": {
    message:
      "Datadog를 활성화하려면 Postgres 인스턴스를 다시 시작해야 하며 잠시 다운타임이 발생합니다. 복제본도 다시 시작됩니다.",
    description:
      "Add Datadog API Key dialog warning about the restart (Render's words, w6/m1098)",
  },
  "databases.datadogAddSubmit": {
    message: "Datadog 활성화",
    description:
      "Add Datadog API Key dialog submit button (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveTitle": {
    message: "Datadog API 키 제거",
    description:
      "Title and confirm button of the confirmation the Datadog API Key toggle opens when a key is set (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveBody": {
    message: "Datadog API 키를 제거하면 {restart}.",
    description:
      "Remove Datadog API key confirmation body; {restart} is databases.datadogRemoveRestart, in bold (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveRestart": {
    message: "데이터베이스가 다시 시작됩니다",
    description:
      "The bold end of databases.datadogRemoveBody (Render's words, w6/m1098)",
  },
  "databases.datadogRemoved": {
    message: "Datadog API 키를 제거했습니다.",
    description:
      "Toast after the Datadog API key is removed (Render's words, w6/m1098)",
  },
  "databases.datadogRemoveError": {
    message: "Datadog API 키를 제거하는 중 오류가 발생했습니다.",
    description:
      "Toast when removing the Datadog API key fails (Render's words, w6/m1098)",
  },
  "databases.replicaPrimary": {
    message: "프라이머리",
    description:
      "A read replica's General card: the label of the field linking its Postgres's Info, Render's 'Primary' (w6/m1158)",
  },
  "databases.replicaPoolTooltip": {
    message:
      "복제본은 프라이머리 데이터베이스의 설정을 따릅니다. 이 복제본을 바꾸려면 프라이머리를 변경하세요.",
    description:
      "A read replica's General card: the tooltip on its disabled Connection Pool switch, Render's words (w6/m1158)",
  },
  "databases.replicaInstanceTitle": {
    message: "Postgres 인스턴스",
    description:
      "A read replica's Info: the title of the card showing its compute plan, Render's 'Postgres Instance' (w6/m1158)",
  },
  "databases.replicaComputePlan": {
    message: "컴퓨팅 플랜",
    description:
      "A read replica's Postgres Instance card: the label of its compute plan row, Render's 'Compute Plan' (w6/m1158)",
  },
  "databases.replicaComputePlanNote": {
    message:
      "복제본은 프라이머리 데이터베이스의 컴퓨팅 플랜을 따릅니다. 복제본을 업그레이드하려면 프라이머리를 업그레이드하세요.",
    description:
      "A read replica's Postgres Instance card: why its plan cannot change there, Render's words (w6/m1158)",
  },
  "databases.replicaPlanNotice": {
    message:
      "복제본은 프라이머리 데이터베이스의 플랜을 따릅니다. 복제본의 플랜을 업그레이드하려면 {link}.",
    description:
      "A read replica's Plan page: Render's one line for a replica; {link} is databases.replicaPlanNoticeLink, linking the primary's Plan (w6/m1158)",
  },
  "databases.replicaPlanNoticeLink": {
    message: "프라이머리의 플랜을 업그레이드하세요",
    description:
      "A read replica's Plan page: the link text in databases.replicaPlanNotice, opening the primary's Plan (w6/m1158)",
  },
  "databases.replicaRecoveryNotice": {
    message: "백업은 프라이머리 데이터베이스에 대해서만 생성됩니다.",
    description:
      "A read replica's Recovery page: Render's one line for a replica (w6/m1158)",
  },
  "databases.replicaDelete": {
    message: "복제본 삭제",
    description:
      "A read replica's Info: the button deleting the replica, and its dialog's confirm button, Render's 'Delete Replica' (w6/m1158)",
  },
  "databases.replicaDeleteTitle": {
    message: "읽기 복제본 {name}을 삭제할까요?",
    description:
      "A read replica's Info: the title of the dialog confirming Delete Replica (w6/m1158)",
  },
  "databases.replicaRestart": {
    message: "복제본 다시 시작",
    description:
      "A read replica's Info: the button restarting the replica alone, Render's 'Restart Replica' (w6/m1158)",
  },
  "databases.replicaRestartBody": {
    message: "다시 시작하는 동안 몇 분간 복제본을 사용할 수 없습니다.",
    description:
      "A read replica's Info: Restart Replica's confirmation body, Render's words (w6/m1158)",
  },
};

export default koDatabases;
