const koDatabases: Record<string, string> = {
  "databases.resourceType": "데이터베이스",
  "databases.headerType": "PostgreSQL",
  "databases.statusAvailable": "사용 가능",
  "databases.statusCreating": "생성 중",
  "databases.statusRecovering": "복구 진행 중",
  "databases.statusRecoveryFailed": "복구 실패",
  "databases.statusRestarting": "다시 시작 중",
  "databases.statusUpgrading": "업그레이드 중",
  "databases.statusUnavailable": "사용 불가",
  "databases.statusSuspended": "일시 중지됨",
  "databases.statusUnknown": "알 수 없음",
  "databases.actionsMenu": "{name} 작업",
  "databases.deleteConfirmTitle": "{name} 데이터베이스를 삭제할까요?",
  "databases.deleteConfirmBody":
    "이 작업은 되돌릴 수 없습니다. 이 Postgres 인스턴스를 삭제하시겠습니까?",
  "databases.deleteConfirmPrompt":
    "확인하려면 아래에 {phrase}을(를) 입력하세요.",
  "databases.deleteCancel": "취소",
  "databases.deleteConfirm": "데이터베이스 삭제",
  "databases.deleteSuccess": "{name} 삭제 중…",
  "databases.deleteError":
    "{name} 데이터베이스를 삭제하지 못했습니다. 다시 시도하세요.",
  "databases.createTitle": "새 Postgres",
  "databases.createDescription":
    "관리형 PostgreSQL 인스턴스를 프로비저닝합니다.",
  "databases.fieldName": "이름",
  "databases.fieldNamePlaceholder": "my-database",
  "databases.fieldDatabaseName": "데이터베이스",
  "databases.fieldDatabaseNamePlaceholder": "orders_data",
  "databases.fieldDatabaseUser": "사용자",
  "databases.fieldDatabaseUserPlaceholder": "orders_owner",
  "databases.fieldPhysicalNameReserved":
    "“{name}”은(는) PostgreSQL 예약어입니다. 다른 이름을 선택하세요.",
  "databases.fieldRoleReservedForDatadog":
    "“{name}”은(는) Datadog 모니터링용으로 예약되어 있습니다. 다른 이름을 선택하세요.",
  "databases.fieldRoleReservedByPlatform":
    "“{name}”은(는) 플랫폼 예약어입니다. 다른 이름을 선택하세요.",
  "databases.fieldPhysicalNameError":
    "소문자, 숫자, 밑줄만 사용해 63자 이하로 입력하고, 문자 또는 밑줄로 시작하세요.",
  "databases.fieldPlan": "컴퓨팅 플랜",
  "databases.fieldVersion": "PostgreSQL 버전",
  "databases.fieldDisk": "스토리지",
  "databases.fieldDiskFixed":
    "이 플랜에는 {size}GB 고정 디스크가 포함됩니다. 스토리지를 직접 설정하려면 더 큰 플랜을 선택하세요.",
  "databases.fieldDiskError": "{min}~{max} GB 사이의 정수를 입력하세요.",
  "databases.fieldPublic": "공개 액세스",
  "databases.fieldPublicHint":
    "네트워킹에서 제한하기 전까지는 유효한 자격 증명이 있으면 모든 IP 주소의 연결을 허용합니다.",
  "databases.fieldPublicHintOff":
    "외부 연결이 차단됩니다. 프라이빗 네트워크의 서비스는 계속 연결할 수 있습니다.",
  "databases.monthlyTotalTitle": "월 합계",
  "databases.monthlyTotalDescription":
    "데이터베이스는 초 단위로 비례 청구됩니다.",
  "databases.monthlyTotalCompute": "컴퓨팅",
  "databases.monthlyTotalStorageInstances": "{size} GB (x{instances})",
  "databases.createStorageFigure": "스토리지 {size} GB",
  "databases.fieldHighAvailability": "고가용성",
  "databases.fieldHighAvailabilityHint":
    "다른 노드에서 대기 인스턴스를 실행하며, 프라이머리에 장애가 발생하면 대신 역할을 이어받습니다. 대기 인스턴스는 프라이머리와 동일하게 과금됩니다.",
  "databases.fieldHighAvailabilityPlanUnsupported":
    "{name} 요금제는 고가용성을 지원하지 않습니다. CPU가 1개 이상인 요금제를 선택하세요.",
  "databases.fieldDiskAutoscalingPlanUnsupported":
    "{name} 요금제는 디스크 자동 확장을 지원하지 않습니다. 유료 요금제를 선택하세요.",
  "databases.createCancel": "취소",
  "databases.createSubmit": "데이터베이스 생성",
  "databases.createSuccess": "{name} 생성 중…",
  "databases.createError":
    "{name} 데이터베이스를 생성하지 못했습니다. 다시 시도하세요.",
  "databases.capLimitTitle": "Postgres 한도에 도달했습니다",
  "databases.capLimitUpgrade": "요금제 업그레이드",
  "databases.metaTitle": "일반",
  "databases.statusReasonClusterFailed":
    "데이터베이스 클러스터가 구성을 거부하여 최신 변경 사항을 적용하지 못했습니다.",
  "databases.statusReasonClusterReadFailed":
    "데이터베이스 클러스터의 상태를 읽을 수 없습니다.",
  "databases.statusReasonNetworkPolicyFailed":
    "데이터베이스의 네트워크 정책을 적용하지 못했습니다.",
  "databases.statusReasonDiskAutoscalingFailed":
    "디스크 자동 확장을 적용하지 못했습니다.",
  "databases.statusReasonExportFailed":
    "데이터베이스 내보내기를 시작하지 못했습니다.",
  "databases.statusReasonPoolerFailed":
    "커넥션 풀러를 프로비저닝하지 못했습니다.",
  "databases.statusReasonExtensionsFailed":
    "데이터베이스의 관리형 확장을 설치하지 못해 아직 사용할 수 없습니다.",
  "databases.statusReasonPostUpgradeBackupFailed":
    "버전 업그레이드 후 백업을 만들지 못했습니다.",
  "databases.statusReasonMajorVersionUpgradeFailed":
    "메이저 버전 업그레이드에 실패했습니다. 데이터베이스는 현재 버전을 유지합니다.",
  "databases.statusReasonStorageShrinkRejected":
    "Postgres 스토리지는 늘리기만 가능합니다. 디스크는 할당된 {size} GB 미만으로 줄일 수 없습니다.",
  "databases.statusReasonRecoveryUnavailable":
    "백업 저장소가 구성되지 않아 데이터베이스를 복원할 수 없습니다.",
  "databases.statusReasonRecoveryFailed":
    "원본 데이터베이스의 백업을 복원하지 못해 이 데이터베이스는 사용 가능 상태가 되지 못했습니다. 삭제한 뒤 새 복구를 시작하세요.",
  "databases.statusReasonBackupStoreUnavailable":
    "데이터베이스의 백업 스토리지를 설정하지 못했습니다.",
  "databases.statusReasonScheduledBackupFailed":
    "일일 백업을 예약하지 못했습니다.",
  "databases.statusReasonScheduledBackupCleanupFailed":
    "일일 백업 일정을 제거하지 못했습니다.",
  "databases.metaStatus": "상태",
  "databases.metaPlan": "컴퓨팅 플랜",
  "databases.metaVersion": "버전",
  "databases.versionLabel": "PostgreSQL {version}",
  "databases.versionUpgradeDowntime":
    "업그레이드하는 동안 데이터베이스와 모든 복제본을 일시적으로 사용할 수 없습니다.",
  "databases.versionUpgradeConfirm": "PostgreSQL {version}(으)로 업그레이드",
  "databases.versionUpgradeAccepted":
    "PostgreSQL {version}(으)로 업그레이드를 시작합니다",
  "databases.versionUpgradeError":
    "PostgreSQL 업그레이드를 시작하지 못했습니다. 다시 시도하세요.",
  "databases.versionUpgradeDowntimeDetail":
    "보통 1시간 이내에 끝납니다. 업그레이드가 끝날 때까지 데이터베이스와 복제본을 사용할 수 없습니다.",
  "databases.versionUpgradeHeading": "Postgres 버전 업그레이드",
  "databases.versionUpgradeCurrent": "현재 버전: PostgreSQL {version}",
  "databases.versionUpgradeLatest":
    "이 데이터베이스는 지원되는 최신 버전의 PostgreSQL을 실행하고 있습니다.",
  "databases.versionUpgradeStepsTitle": "업그레이드 단계",
  "databases.versionUpgradeStepsDocs":
    "업그레이드에 대한 자세한 내용은 {docs}를 참고하세요.",
  "databases.versionUpgradeDocsLink": "문서",
  "databases.versionUpgradeChangesTitle":
    "업그레이드하면 데이터베이스에 되돌릴 수 없는 다음 변경이 적용됩니다:",
  "databases.versionUpgradeChangePitr":
    "특정 시점 복구는 업그레이드 시점부터 다시 시작됩니다. 업그레이드 이전 시점으로는 데이터베이스를 복구할 수 없습니다.",
  "databases.versionUpgradeChangeExtensions":
    "설치된 확장 프로그램은 ALTER EXTENSION UPDATE로 업데이트됩니다.",
  "databases.versionUpgradeChangeNoDowngrade":
    "데이터베이스를 PostgreSQL {version}(으)로 되돌릴 수 없습니다.",
  "databases.versionUpgradeBlockedTitle":
    "확장 기능 때문에 업그레이드할 수 없습니다",
  "databases.versionUpgradeBlockedBody":
    "이 확장 기능이 활성화된 데이터베이스는 업그레이드할 수 없습니다. 먼저 삭제하세요(DROP EXTENSION):",
  "databases.versionUpgradeStepsLabel": "업그레이드 단계",
  "databases.versionUpgradeCloneStep":
    "이 데이터베이스의 복제본 업그레이드(권장)",
  "databases.versionUpgradeCloneBody":
    "일회용 사본에서 테스트 업그레이드를 실행해 성공적으로 완료되는지 확인하세요.",
  "databases.versionUpgradeCloneBilling":
    "복제본은 사양이 같은 다른 데이터베이스와 똑같이 청구됩니다. 테스트가 끝나면 복제본을 꼭 삭제하세요.",
  "databases.versionUpgradeCloneAction": "이 데이터베이스 복제",
  "databases.versionUpgradeClonePitr":
    "특정 시점 복구가 준비되면 데이터베이스를 복제할 수 있습니다.",
  "databases.versionUpgradeCloneCreated":
    "복제 데이터베이스를 만들었습니다: {name}",
  "databases.versionUpgradeCloneView": "Postgres 복제본 보기",
  "databases.versionUpgradeCloneError":
    "복제본을 만들지 못했습니다. 다시 시도하세요.",
  "databases.versionUpgradeThisStep": "이 데이터베이스 업그레이드",
  "databases.versionUpgradeRunning": "업그레이드 중...",
  "databases.versionUpgradeNotReady":
    "데이터베이스를 사용할 수 있고 특정 시점 복구가 초기화되면 업그레이드할 수 있습니다.",
  "databases.versionUpgradeReleaseNotes": "릴리스 노트 읽기",
  "databases.versionUpgradeStatusLabel": "업그레이드 상태 및 로그",
  "databases.versionUpgradeStateInProgress": "진행 중",
  "databases.versionUpgradeStateSucceeded": "성공",
  "databases.versionUpgradeStateFailed": "실패",
  "databases.versionUpgradeLogsEmpty":
    "검색 조건과 일치하는 로그가 여기에 표시됩니다.",
  "databases.versionUpgradeLogsEmptyRunning":
    "검색 조건과 일치하는 로그가 여기에 표시됩니다. 업그레이드가 시작된 후 로그가 표시되기까지 몇 분 걸릴 수 있습니다.",
  "databases.versionUpgradeLastAttempt": "마지막 업그레이드 시도",
  "databases.versionUpgradeSucceededTitle": "업그레이드 성공",
  "databases.versionUpgradeSucceededBody":
    "데이터베이스가 Postgres {version}(으)로 업데이트되었습니다.",
  "databases.versionUpgradeFailedTitle": "업그레이드 실패",
  "databases.versionUpgradeFailedBannerTitle": "업그레이드에 실패했습니다.",
  "databases.versionUpgradeFailedBody":
    "데이터베이스는 여전히 현재 버전으로 실행 중입니다. 업그레이드 로그를 확인하고 문제를 해결한 뒤 다시 시도하세요.",
  "databases.versionUpgradeDismiss": "오류 닫기",
  "databases.versionUpgradeDismissError":
    "오류를 닫지 못했습니다. 다시 시도하세요.",
  "databases.versionUpgradeAvailableTitle":
    "PostgreSQL {version}을(를) 사용할 수 있습니다.",
  "databases.versionUpgradeAvailableBody":
    "업그레이드하면 성능이 향상되고 기능이 추가됩니다.",
  "databases.versionUpgradeViewOptions": "업그레이드 옵션 보기",
  "databases.versionUpgradeAvailableDismiss": "닫기",
  "databases.versionUpgradeLink": "버전 업그레이드",
  "databases.versionUpgradeViewLink": "업그레이드 보기",
  "databases.versionUpgradeReviewLink": "버전 세부 정보 보기",
  "databases.versionUpgradeCloneOf": "이 데이터베이스는 {name}의 복제본입니다.",
  "databases.versionUpgradeCloneOfBody":
    "복제본은 사양이 같은 다른 데이터베이스와 똑같이 청구됩니다. 테스트가 끝나면 이 복제본을 꼭 삭제하세요.",
  "databases.versionUpgradeDeleteClone": "이 복제본 삭제",
  "databases.versionUpgradeGoToOriginal": "원본 데이터베이스로 이동",
  "databases.metaDatabaseName": "데이터베이스",
  "databases.metaDatabaseUser": "사용자",
  "databases.metaStorage": "스토리지",
  "databases.diskAutoscalingLabel": "디스크 자동 확장",
  "databases.diskAutoscalingSize": "현재 {current} GB · 최대 {cap} GB",
  "databases.diskAutoscalingHint":
    "사용량이 90%에 도달하면 스토리지가 50% 늘어나며 5 GB 단위로 올림됩니다. 증설은 되돌릴 수 없으며 6시간에 한 번만 가능합니다.",
  "databases.diskAutoscalingCurrentSize": "현재 {current} GB",
  "databases.diskAutoscalingPlanUnsupported":
    "이 요금제는 디스크 자동 확장을 지원하지 않습니다. 기존 설정은 끌 수 있습니다.",
  "databases.diskAutoscalingEnabled": "디스크 자동 확장을 켰습니다.",
  "databases.diskAutoscalingDisabled": "디스크 자동 확장을 껐습니다.",
  "databases.diskAutoscalingError":
    "디스크 자동 확장을 업데이트하지 못했습니다. 다시 시도하세요.",
  "databases.metaHighAvailability": "고가용성",
  "databases.metaPublic": "공개 액세스",
  "databases.metaExternalHost": "외부 호스트",
  "databases.metaCreated": "생성",
  "databases.metaExpires": "만료",
  "databases.expirySoon":
    "이 무료 데이터베이스는 {expiresAt}에 만료되며 이후 서비스가 중단됩니다.",
  "databases.expiryExpired":
    "이 무료 데이터베이스는 만료되어 일시 중지되었습니다. 데이터베이스와 데이터는 {deleteAt}에 삭제됩니다.",
  "databases.expiryUpgrade": "유료 요금제로 업그레이드",
  "databases.expiryHintSoon": "곧 만료됨",
  "databases.expiryHintExpired": "만료됨",
  "databases.statusReasonFreeExpired":
    "이 무료 데이터베이스가 만료되었습니다. 유료 요금제로 업그레이드하면 복원됩니다.",
  "databases.statusReasonStorageFull":
    "이 데이터베이스는 스토리지 한도를 초과하여 데이터 손실을 막기 위해 일시 중지되었습니다. 재개한 뒤 30분 안에 스토리지를 늘리세요. 그렇지 않으면 다시 일시 중지됩니다.",
  "databases.statusReasonStorageFullUnavailable":
    "이 데이터베이스는 스토리지가 부족하여 시작할 수 없습니다. 스토리지를 늘리세요. 그렇지 않으면 데이터 손실을 막기 위해 일시 중지됩니다.",
  "databases.yes": "예",
  "databases.no": "아니요",
  "databases.connTitle": "연결",
  "databases.connDescription":
    "연결 문자열과 데이터베이스 비밀번호입니다. 요청할 때만 표시되며 자동으로 표시되지 않습니다.",
  "databases.connReveal": "연결 정보 표시",
  "databases.connHide": "연결 정보 숨기기",
  "databases.connLogicalReplicationTitle": "논리 복제",
  "databases.connLogicalReplicationBody":
    "기본적으로 꺼져 있습니다. Pro 이상 워크스페이스에서는 스토리지가 10GB 이상인 데이터베이스가 bex 안팎의 구독자에게 변경 사항을 게시할 수 있습니다. 사용하려면 {support}하여 이 데이터베이스의 ID, 구독자가 연결할 자격 증명, 읽을 스키마, 모든 테이블을 게시할지 여부를 알려 주세요. 그런 다음 이 데이터베이스의 사용자로 CREATE PUBLICATION … FOR TABLE로 게시를 만들고, 구독자는 풀링 URL이 아닌 외부 URL에 연결하세요. bex 안팎의 다른 데이터베이스를 구독할 수도 있습니다. 같은 방법으로 구독을 만들 자격 증명을 알려 요청하고, 테이블을 만든 뒤 CREATE SUBSCRIPTION을 실행하세요(구독자는 PostgreSQL 16 이상이 필요하므로 이전 버전 데이터베이스는 먼저 업그레이드하세요).",
  "databases.logicalReplicationRequestSubject": "{id}의 논리적 복제 활성화",
  "databases.logicalReplicationRequestBody":
    "이 데이터베이스에서 논리적 복제를 활성화해 주세요.\n\n데이터베이스 ID: {id}\n게시자, 구독자 또는 둘 다:\n구독자가 연결할 역할(또는 구독을 만들 역할):\n구독자가 읽을 스키마:\n모든 테이블을 게시할까요? (예 또는 아니요, 아니요라면 어떤 테이블):\n",
  "databases.connPassword": "비밀번호",
  "databases.connShowPassword": "비밀번호 표시",
  "databases.connHidePassword": "비밀번호 숨기기",
  "databases.connInternal": "내부 연결 문자열",
  "databases.connExternal": "외부 연결 문자열",
  "databases.connReplicaInternal": "내부 연결 문자열, 읽기 복제본 {name}",
  "databases.connReplicaExternal": "외부 연결 문자열, 읽기 복제본 {name}",
  "databases.connPsql": "psql 명령",
  "databases.connCaLabel": "서버 CA 인증서",
  "databases.connCaDownload": "CA 인증서 다운로드",
  "databases.connCaHelp":
    "외부 연결은 이 데이터베이스의 인증서를 프라이빗 서버 CA로 검증합니다(sslmode=verify-full은 계속 필요합니다). {file}을 다운로드한 뒤 클라이언트가 저장된 파일을 가리키도록 하세요. psql 명령이나 외부 연결 문자열 앞에 다음을 붙이면 됩니다.",
  "databases.connCaSnippet": "다운로드한 CA를 가리키는 환경 변수 접두사 예시",
  "databases.connCertPendingTitle":
    "공개적으로 신뢰되는 인증서를 발급하는 중입니다",
  "databases.connCertPendingBody":
    "공개적으로 신뢰되는 인증서를 발급하는 중입니다(보통 몇 분 소요). 그동안에는 아래 CA 또는 sslmode=require로 연결하세요. 발급이 완료되면 Render와 같이 외부 URL에 CA가 필요하지 않습니다. 숨겼다가 다시 표시하면 새로 고쳐집니다.",
  "databases.connCertFailedTitle":
    "공개적으로 신뢰되는 인증서가 아직 발급되지 않았습니다",
  "databases.connCertFailedBody":
    "이 데이터베이스의 공개적으로 신뢰되는 인증서 발급에 실패했으며, bex가 자동으로 다시 시도합니다. 그동안에도 CA 방식은 사용할 수 있습니다. 아래 CA 또는 sslmode=require로 연결하세요.",
  "databases.connErrorTitle": "연결 정보를 불러오지 못했습니다",
  "databases.connErrorBody":
    "데이터베이스가 아직 프로비저닝 중이거나 자격 증명을 볼 권한이 없을 수 있습니다.",
  "databases.copied": "클립보드에 복사했습니다",
  "databases.copyError": "클립보드에 복사하지 못했습니다",
  "databases.loading": "불러오는 중…",
  "databases.dangerDelete": "데이터베이스 삭제",
  "databases.dangerRestart": "데이터베이스 다시 시작",
  "databases.dangerSuspend": "데이터베이스 일시 중지",
  "databases.dangerResume": "데이터베이스 재개",
  "databases.actionSuspend": "일시 중지",
  "databases.actionResume": "재개",
  "databases.actionRestart": "다시 시작",
  "databases.suspendConfirmBody": "이 데이터베이스를 일시 중지하시겠습니까?",
  "databases.suspendConfirmDetail":
    "{name}을(를) 일시 중지할지 확인하세요. 컴퓨팅이 중지되어 데이터베이스에 접속할 수 없게 되지만 데이터는 보존됩니다. 언제든 재개하여 다시 사용할 수 있습니다.",
  "databases.suspendConfirmReplicas_other":
    "이 작업은 연결된 읽기 복제본도 일시 중지합니다.",
  "databases.restartConfirmTitle": "{name} 데이터베이스를 다시 시작할까요?",
  "databases.restartConfirmBody":
    "프라이머리가 다시 시작됩니다. 복구되는 동안 연결이 잠시 끊어집니다.",
  "databases.toastSuspendSuccess": "{name} 일시 중지 중…",
  "databases.toastResumeSuccess": "{name} 재개 중…",
  "databases.toastRestartSuccess": "{name} 다시 시작 중…",
  "databases.toastLifecycleError":
    "{name} 데이터베이스에서 작업을 완료하지 못했습니다. 다시 시도하세요.",
  "databases.recoveryDescription":
    "특정 시점 복구와 백업입니다. 복원하면 항상 새 데이터베이스가 만들어지며 현재 데이터베이스는 변경되지 않습니다.",
  "databases.recoveryDisabled":
    "이 요금제에서는 백업이 활성화되어 있지 않아 복구를 사용할 수 없습니다. 특정 시점 복구를 사용하려면 백업이 포함된 요금제로 업그레이드하세요.",
  "databases.recoveryStoreUnavailable":
    "이 데이터베이스의 백업 스토리지를 설정할 수 없어 백업을 사용할 수 없으므로, 지금은 복구를 사용할 수 없습니다.",
  "databases.recoveryUnavailable":
    "복구 정보를 읽을 수 없습니다. 다시 시도하세요.",
  "databases.recoveryEarliest": "가장 이른 복원 시점",
  "databases.recoveryWindowRange":
    "이 시점부터 10분 전까지 원하는 시간으로 복원할 수 있습니다.",
  "databases.recoveryWindowNotEstablished": "아직 설정되지 않음",
  "databases.recoveryRestore": "새 인스턴스로 복원",
  "databases.recoveryRestoreUnavailable":
    "첫 번째 복구 가능 시점이 만들어지면 복원할 수 있습니다.",
  "databases.recoveryCreateExport": "내보내기 생성",
  "databases.recoveryBackups": "백업",
  "databases.recoveryNoBackups": "아직 백업이 없습니다.",
  "databases.recoveryBackupStatusPending": "대기 중",
  "databases.recoveryBackupStatusRunning": "실행 중",
  "databases.recoveryBackupStatusCompleted": "완료됨",
  "databases.recoveryBackupStatusFailed": "실패",
  "databases.recoveryExportScope":
    "내보내기에는 {database} 데이터베이스만 포함됩니다. 이 인스턴스에 생성된 다른 데이터베이스는 포함되지 않습니다.",
  "databases.recoveryExports": "내보내기",
  "databases.recoveryNoExports": "아직 내보내기가 없습니다.",
  "databases.recoveryDownloadExport": "다운로드",
  "databases.recoveryDownloadUnavailable":
    "이 내보내기는 더 이상 다운로드할 수 없습니다.",
  "databases.recoveryDownloadError":
    "다운로드 링크를 가져오지 못했습니다. 다시 시도하세요.",
  "databases.recoveryExportInProgress": "이미 내보내기가 진행 중입니다.",
  "databases.recoveryExportSuspended":
    "이 데이터베이스는 일시 중지되었습니다. 내보내기를 생성하려면 재개하세요.",
  "databases.recoveryExportNotAvailable":
    "데이터베이스가 사용 가능 상태여야 내보내기를 생성할 수 있습니다.",
  "databases.recoveryExportTooLarge":
    "사용 중인 디스크가 1TB를 초과하는 데이터베이스에서는 내보내기가 비활성화됩니다.",
  "databases.recoveryExportPreparing": "내보내기를 아직 준비하는 중입니다.",
  "databases.recoveryExportExpired":
    "이 내보내기는 만료되어 파일이 삭제되었습니다.",
  "databases.recoveryExportUnavailable":
    "이 내보내기는 다운로드할 수 없습니다.",
  "databases.recoveryExportFailure": "내보내기 실패: {reason}",
  "databases.recoveryExportStatusCreated": "생성됨",
  "databases.recoveryExportStatusRunning": "실행 중",
  "databases.recoveryExportStatusAvailable": "사용 가능",
  "databases.recoveryExportStatusFailed": "실패",
  "databases.recoveryExportStatusExpiring": "만료 예정",
  "databases.recoveryExportStatusExpired": "만료됨",
  "databases.recoveryRestoreTitle": "새 데이터베이스로 복원",
  "databases.recoveryRestoreBody":
    "이 데이터베이스의 백업에서 복원한 새 데이터베이스를 프로비저닝합니다. 원본은 변경되지 않습니다.",
  "databases.recoveryRestoreName": "새 데이터베이스 이름",
  "databases.recoveryRestoreTime": "시점 (선택 사항)",
  "databases.recoveryRestoreTimeHint":
    "비워 두면 사용 가능한 가장 최근 시점으로 복원합니다.",
  "databases.recoveryRestoreTimeZone":
    "시간은 사용자의 현지 시간대({zone}) 기준입니다.",
  "databases.recoveryRestoreTimeOutOfWindow":
    "가장 이른 복원 시점과 10분 전 사이의 시간을 선택하세요.",
  "databases.recoveryRetentionWindow_other":
    "{plan} 요금제에서는 지난 {count}일 동안의 모든 시점으로 복원할 수 있습니다.",
  "databases.recoveryRetentionUpgrade_other":
    "{plan} 요금제는 {count}일입니다.",
  "databases.recoveryRestoreConfirm": "복구 시작",
  "databases.recoveryCopySettings": "기존 설정을 복사할까요?",
  "databases.recoveryCopySettingsYes": "예",
  "databases.recoveryCopySettingsYesHint":
    "새 데이터베이스는 이 데이터베이스의 플랜과 환경을 사용합니다.",
  "databases.recoveryCopySettingsNo": "아니요",
  "databases.recoveryCopySettingsNoHint":
    "새 데이터베이스의 플랜과 환경을 선택합니다.",
  "databases.recoveryAllowListCopied":
    "IP 허용 목록은 항상 이 데이터베이스에서 복사됩니다.",
  "databases.recoveryCustomize": "복구 사용자 지정",
  "databases.recoveryCustomizeBody":
    "새 데이터베이스의 플랜과 환경을 선택하세요. 이 데이터베이스보다 낮은 플랜은 제공되지 않습니다.",
  "databases.recoveryCustomizePlan": "플랜",
  "databases.recoveryCustomizeEnvironmentPick": "환경 선택",
  "databases.recoveryCustomizeProjectPick": "프로젝트 선택",
  "databases.recoveryCustomizeBack": "뒤로",
  "databases.recoveryCustomizeSourceUnavailable":
    "이 데이터베이스의 설정을 읽을 수 없습니다.",
  "databases.recoveryExportStarted": "내보내기를 시작했습니다.",
  "databases.recoveryExportError":
    "내보내기를 시작하지 못했습니다. 다시 시도하세요.",
  "databases.recoveryRestoreStarted": "{name}(으)로 복원 중…",
  "databases.recoveryRestoreError": "복원하지 못했습니다. 다시 시도하세요.",
  "databases.credentialsTitle": "자격 증명 교체",
  "databases.credentialsDescription":
    "새 {credentials}을 만들고, 준비되면 이전 자격 증명을 삭제하세요.",
  "databases.credentialsDescriptionLink": "기본 자격 증명",
  "databases.credentialsUnusableTitle": "자격 증명",
  "databases.credentialsUntilReady":
    "데이터베이스가 준비될 때까지 사용할 수 없습니다",
  "databases.credentialsUnread":
    "이 자격 증명을 불러오지 못했습니다. 새로고침 후 다시 시도해 보세요.",
  "databases.networkingTitle": "네트워킹",
  "databases.accessAllowListHint":
    "CIDR 규칙을 저장하면 일치하는 소스 IP의 외부 액세스가 활성화됩니다. 빈 목록을 저장하면 외부 연결이 차단됩니다. 내부 액세스는 변경되지 않습니다. 규칙은 MCP 서버를 통한 쿼리에도 적용되며, 거부된 쿼리의 응답에 추가할 주소가 표시됩니다.",
  "databases.accessAllowListInternalOnly":
    "외부 연결이 비활성화되어 있습니다. 액세스를 활성화하려면 IP 규칙을 하나 이상 저장하세요.",
  "databases.accessAllowListEmpty":
    "IP 규칙이 없습니다. 외부 연결을 차단하려면 빈 목록을 저장하세요.",
  "databases.accessAllowListAdd": "추가",
  "databases.accessAllowListDescription": "설명 (선택 사항)",
  "databases.accessAllowListCIDR": "새 CIDR 블록",
  "databases.accessAllowListCIDRRule": "규칙 {number}의 CIDR 블록",
  "databases.accessAllowListDescriptionLabel": "새 규칙 설명",
  "databases.accessAllowListDescriptionRule": "규칙 {number}의 설명",
  "databases.accessAllowListRemove": "{cidr} 제거",
  "databases.accessAllowListMoveUp": "{cidr} 위로 이동",
  "databases.accessAllowListMoveDown": "{cidr} 아래로 이동",
  "databases.accessAllowListInvalid":
    "중복되지 않는 올바른 IPv4 또는 IPv6 CIDR 블록을 입력하세요.",
  "databases.accessAllowListSave": "허용 목록 저장",
  "databases.accessAllowListSaved": "허용 목록을 업데이트했습니다.",
  "databases.accessAllowListError":
    "허용 목록을 저장하지 못했습니다. 다시 시도하세요.",
  "databases.accessCredentialDefault": "기본",
  "databases.accessCredentialAdd": "새 기본 자격 증명",
  "databases.accessCredentialName": "사용자 이름",
  "databases.accessCredentialNamePlaceholder":
    "지정하지 않으면 무작위로 생성됩니다",
  "databases.accessCredentialNameTooLong":
    "사용자 이름은 {max}자를 넘을 수 없습니다.",
  "databases.accessCredentialNameInvalid":
    "소문자, 숫자, 밑줄만 사용하고, 문자 또는 밑줄로 시작하세요.",
  "databases.accessCredentialNameTaken": "이미 존재하는 사용자 이름입니다.",
  "databases.accessCredentialCreateTitle": "새 기본 자격 증명",
  "databases.accessCredentialCreateWarning":
    "이 데이터베이스의 연결 문자열을 참조하는 Blueprint 관리 서비스는 해당 Blueprint의 다음 동기화 후 새 기본 자격 증명을 사용하도록 업데이트됩니다.",
  "databases.accessCredentialCreateBody":
    "자격 증명에 {example}처럼 고유한 사용자 이름을 지정하세요. 선택 사항입니다.",
  "databases.accessCredentialCreateConfirm": "자격 증명 만들기",
  "databases.accessCredentialDelete": "{name} 삭제",
  "databases.accessCredentialDeleteBody": "이 자격 증명은 {deleted}.",
  "databases.accessCredentialDeleteBodyDeleted": "영구적으로 삭제됩니다",
  "databases.accessCredentialDeleteImpact":
    "이 자격 증명을 사용하는 서비스가 데이터베이스에 연결하지 못하고 중단될 수 있습니다.",
  "databases.credentialOpenConnections": "열린 연결",
  "databases.credentialCreated": "생성일",
  "databases.credentialPasswordDefault":
    "이 비밀번호는 {section} 섹션에서 확인할 수 있습니다.",
  "databases.credentialPasswordOther": "이 비밀번호는 표시할 수 없습니다.",
  "databases.accessCredentialError":
    "이 자격 증명을 생성하지 못했습니다. 새로고침 후 다시 시도해 보세요.",
  "databases.accessCredentialDeleted": "{name} 폐기를 요청했습니다.",
  "databases.accessCredentialDeleteError":
    "{name} 자격 증명을 삭제하지 못했습니다. 새로고침 후 다시 시도해 보세요.",
  "databases.connPooledInternal": "내부 풀링 연결",
  "databases.poolerPlanUnsupported":
    "이 요금제는 커넥션 풀링을 지원하지 않습니다. 풀러를 활성화하려면 지원하는 요금제를 선택하세요.",
  "databases.connPooledExternal": "외부 풀링 연결",
  "databases.connPooledReplicaInternal": "내부 풀링 연결, 읽기 복제본 {name}",
  "databases.connPooledReplicaExternal": "외부 풀링 연결, 읽기 복제본 {name}",
  "databases.connPoolerStarting":
    "커넥션 풀링을 시작하는 중입니다. PgBouncer가 준비되면 연결 정보를 다시 표시해 풀링된 연결 문자열을 확인하세요.",
  "databases.poolerToggleLabel": "커넥션 풀",
  "databases.poolerHint":
    "인스턴스와 함께 커넥션 풀(PgBouncer)을 실행합니다. 풀링된 연결 문자열은 연결에 있습니다.",
  "databases.poolerEnableBody":
    "직접 연결에는 영향이 없으며, 기존 클라이언트는 풀링된 연결 문자열로 전환할 때까지 직접 연결을 계속 사용합니다. PgBouncer가 준비되면 풀링된 연결 문자열이 연결에 표시됩니다.",
  "databases.poolerDisableBody":
    "직접 연결에는 영향이 없습니다. 풀링된 연결 문자열은 더 이상 작동하지 않으므로, 이를 사용하는 클라이언트를 먼저 직접 연결 문자열로 전환하세요.",
  "databases.poolerEnableConfirm": "커넥션 풀 활성화",
  "databases.poolerDisableConfirm": "커넥션 풀 비활성화",
  "databases.poolerEnableSuccess":
    "{name} 데이터베이스의 커넥션 풀링을 활성화하는 중입니다.",
  "databases.poolerDisableSuccess":
    "{name} 데이터베이스의 커넥션 풀링을 비활성화하는 중입니다.",
  "databases.poolerEnableError":
    "{name} 데이터베이스의 커넥션 풀링을 활성화하지 못했습니다.",
  "databases.poolerDisableError":
    "{name} 데이터베이스의 커넥션 풀링을 비활성화하지 못했습니다.",
  "databases.haTitle": "고가용성",
  "databases.haDescription":
    "자동 페일오버를 지원하는 복제 클러스터입니다. 활성화하면 프라이머리를 30초 동안 사용할 수 없을 때 대기 인스턴스가 인계받습니다.",
  "databases.haStatus": "상태",
  "databases.haEnabled": "활성화됨",
  "databases.haDisabled": "비활성화됨",
  "databases.haFailover": "페일오버 실행",
  "databases.haFailoverConfirmTitle":
    "{name} 데이터베이스에서 페일오버를 실행할까요?",
  "databases.haFailoverConfirmBody":
    "대기 인스턴스가 프라이머리로 승격됩니다. 전환하는 동안 연결이 잠시 끊어집니다. 프라이머리가 정상일 때의 페일오버로 데이터가 손실되는 일은 거의 없지만, 페일오버 직전 몇 초 동안 프라이머리에 적용된 변경 사항은 손실될 수 있습니다.",
  "databases.haFailoverCancel": "취소",
  "databases.haFailoverConfirm": "페일오버 실행",
  "databases.haFailoverSuccess":
    "{name} 데이터베이스에서 페일오버를 실행했습니다.",
  "databases.haFailoverError":
    "{name} 데이터베이스에서 페일오버를 실행하지 못했습니다. 다시 시도하세요.",
  "databases.haReadReplicas": "읽기 복제본",
  "databases.haReadReplicasEmpty": "이름이 지정된 읽기 복제본이 없습니다.",
  "databases.haReplicaInternal": "내부",
  "databases.haReplicaExternal": "외부",
  "databases.haAddReplica": "읽기 복제본 추가",
  "databases.haAddReplicaTitle": "읽기 복제본 추가",
  "databases.haAddReplicaBody":
    "읽기 복제본은 프라이머리에서 데이터를 스트리밍받아 자체 주소로 읽기 전용 쿼리를 처리하는, 별도로 과금되는 인스턴스입니다.",
  "databases.haReplicaNameLabel": "이름",
  "databases.haReplicaNameHint":
    "소문자, 숫자, 하이픈만 사용해 최대 {max}자까지 입력할 수 있습니다. 복제본 호스트 이름의 일부가 됩니다.",
  "databases.haReplicaNameInvalid":
    "소문자, 숫자, 하이픈을 사용해 1~{max}자로 입력하고, 문자 또는 숫자로 시작하고 끝나야 합니다.",
  "databases.haReplicaNameDuplicate":
    "이 데이터베이스에는 이미 {name}이라는 이름의 읽기 복제본이 있습니다.",
  "databases.haAddReplicaSubmit": "복제본 추가",
  "databases.haAddReplicaSuccess": "읽기 복제본 {name}을 생성하는 중입니다.",
  "databases.haAddReplicaError": "읽기 복제본 {name}을 추가하지 못했습니다.",
  "databases.haRemoveReplica": "제거",
  "databases.haRemoveReplicaTitle": "읽기 복제본 {name}을 제거할까요?",
  "databases.haRemoveReplicaBody":
    "복제본 인스턴스가 삭제되고 연결 문자열이 더 이상 작동하지 않습니다. 프라이머리는 영향을 받지 않습니다.",
  "databases.haRemoveReplicaConfirm": "복제본 제거",
  "databases.haRemoveReplicaSuccess": "읽기 복제본 {name}을 제거하는 중입니다.",
  "databases.haRemoveReplicaError": "읽기 복제본 {name}을 제거하지 못했습니다.",
  "databases.haReplicaPlanUnsupported":
    "이 데이터베이스의 요금제에서는 읽기 복제본을 사용할 수 없습니다.",
  "databases.haReplicaLimitReached":
    "이 데이터베이스는 읽기 복제본 최대 개수({max}개)에 도달했습니다.",
  "databases.haReplicaStorageTooSmall":
    "읽기 복제본에는 스토리지가 최소 {min} GB 필요하지만 이 데이터베이스는 {current} GB입니다.",
  "databases.haNotEnabled":
    "이 데이터베이스는 고가용성이 활성화되어 있지 않습니다.",
  "databases.haPlanUnsupported":
    "고가용성에는 CPU가 1개 이상인 요금제가 필요합니다. 이 데이터베이스의 요금제는 고가용성을 제공하지 않습니다.",
  "databases.haToggleLabel": "고가용성",
  "databases.haStarting":
    "다른 노드에서 대기 인스턴스를 시작하는 중입니다. 준비되면 페일오버를 사용할 수 있습니다.",
  "databases.haStopping":
    "고가용성을 끄는 중입니다. 대기 인스턴스를 제거하고 있습니다.",
  "databases.haEnableTitle": "{name} 데이터베이스의 고가용성을 활성화할까요?",
  "databases.haEnableBody":
    "HA를 활성화하려면 데이터베이스를 다시 시작해야 합니다. 데이터베이스를 일시적으로 사용할 수 없습니다(보통 5분 미만). 이후 대기 인스턴스가 프라이머리와 같은 데이터 센터의 다른 노드에서 실행됩니다. 프라이머리와 동일한 컴퓨팅 플랜과 스토리지를 갖추며, 프라이머리를 30초 동안 사용할 수 없으면 자동으로 인계받고 프라이머리와 동일하게 과금됩니다.",
  "databases.haEnablePrice": "대기 인스턴스로 {price}이(가) 추가됩니다.",
  "databases.haEnableConfirm": "HA 활성화",
  "databases.haDisableTitle":
    "{name} 데이터베이스의 고가용성을 비활성화할까요?",
  "databases.haDisableBody":
    "대기 인스턴스가 제거됩니다. 프라이머리에 장애가 발생하면 복구될 때까지 데이터베이스를 사용할 수 없습니다.",
  "databases.haDisableConfirm": "고가용성 비활성화",
  "databases.haEnableSuccess":
    "{name} 데이터베이스의 고가용성을 활성화하는 중입니다.",
  "databases.haDisableSuccess":
    "{name} 데이터베이스의 고가용성을 비활성화하는 중입니다.",
  "databases.haEnableError":
    "{name} 데이터베이스의 고가용성을 활성화하지 못했습니다.",
  "databases.haDisableError":
    "{name} 데이터베이스의 고가용성을 비활성화하지 못했습니다.",
  "databases.planPickerHAUnsupported":
    "{name} 요금제는 고가용성을 지원하지 않습니다(CPU가 1개 이상 필요). 먼저 고가용성을 비활성화하세요.",
  "databases.planPickerStorageUnsupported":
    "{name} 요금제는 스토리지를 최대 {max} GB까지 허용합니다. 이 데이터베이스는 {current} GB이며 줄일 수 없습니다. 스토리지가 충분한 요금제를 선택하세요.",
  "databases.planPickerReplicasUnsupported":
    "{name}의 읽기 복제본 한도: {max}개. 이 데이터베이스에는 {current}개가 있습니다.",
  "databases.planPickerAutoscalingUnsupported":
    "{name} 요금제는 디스크 자동 확장을 지원하지 않습니다. 먼저 디스크 자동 확장을 끄세요.",
  "databases.planPickerPoolerUnsupported":
    "{name} 요금제는 커넥션 풀링을 지원하지 않습니다. 먼저 풀러를 비활성화하세요.",
  "databases.planTitle": "컴퓨팅 플랜",
  "databases.planDescription":
    "컴퓨팅 플랜을 변경합니다. 대기 인스턴스가 없는 데이터베이스는 적용을 위해 다시 시작되며 1~2분간 사용할 수 없습니다. 데이터는 보존됩니다.",
  "databases.planPickerSave": "저장",
  "databases.planPickerCancel": "취소",
  "databases.reviewComputeLead": "컴퓨팅 및 스토리지 선택 사항을 검토하세요.",
  "databases.reviewStorageLead": "스토리지 선택 사항을 검토하세요.",
  "databases.reviewEditHighAvailability": "고가용성 편집",
  "databases.reviewReplicaCount_other": "복제본 {count}개",
  "databases.reviewStorageInstances_other": "{size} GB (인스턴스 {count}개)",
  "databases.reviewUnavailableSeconds":
    "업데이트하는 동안 데이터베이스를 몇 초간 사용할 수 없습니다.",
  "databases.reviewUnavailableMinutes":
    "업데이트하는 동안 데이터베이스를 몇 분간 사용할 수 없습니다.",
  "databases.reviewUnavailableReplicasSeconds":
    "업데이트하는 동안 데이터베이스와 복제본을 몇 초간 사용할 수 없습니다.",
  "databases.reviewUnavailableReplicasMinutes":
    "업데이트하는 동안 데이터베이스와 복제본을 몇 분간 사용할 수 없습니다.",
  "databases.reviewUpdateCompute": "컴퓨팅 업데이트",
  "databases.reviewUpdateStorage": "스토리지 업데이트",
  "databases.planPickerSuccess": "{name}(으)로 요금제를 업데이트하는 중…",
  "databases.planPickerError":
    "요금제를 업데이트하지 못했습니다. 다시 시도하세요.",
  "databases.storageTitle": "스토리지",
  "databases.storageSize": "{size} GB",
  "databases.storageFixed":
    "무료 데이터베이스는 스토리지가 고정되어 있습니다. 스토리지를 늘리려면 유료 요금제로 업그레이드하세요.",
  "databases.storageAlmostFull":
    "데이터베이스가 거의 가득 찼습니다. 데이터베이스를 읽거나 쓸 때 오류가 발생할 수 있으며 자동 백업이 실행되지 않을 수 있습니다. 데이터베이스의 공간을 일부 비우거나 {action}.",
  "databases.storageAlmostFullIncrease": "스토리지를 늘리세요",
  "databases.storageAlmostFullUpgrade":
    "스토리지가 더 큰 컴퓨팅 플랜으로 업그레이드하세요",
  "databases.storageAlmostFullSupport":
    "{support}해 맞춤 컴퓨팅 플랜을 만드세요",
  "databases.storageFullUpgrade":
    "유료 요금제로 업그레이드한 다음 스토리지를 늘리세요",
  "databases.storageFullTitle": "데이터베이스 일시 중지됨: 스토리지 가득 참",
  "databases.storageFullSuspended":
    "데이터베이스가 스토리지 한도를 초과하여 데이터 손실을 막기 위해 일시 중지되었습니다. 이 페이지 하단의 {resume} 버튼을 클릭한 뒤 30분 안에 {action}. 그렇지 않으면 다시 일시 중지됩니다.",
  "databases.storageFullUnavailableTitle":
    "데이터베이스 사용 불가: 스토리지 가득 참",
  "databases.storageFullUnavailable":
    "데이터베이스의 스토리지가 부족하여 시작할 수 없습니다. 일시 중지되지 않도록 {action}.",
  "databases.recoveryFailedTitle": "복구 실패",
  "databases.recoveryFailedDelete":
    "{delete} 버튼은 이 페이지 하단에 있습니다. 원본 데이터베이스와 백업은 변경되지 않습니다.",
  "databases.storageEdit": "편집",
  "databases.storageEditAria": "스토리지 편집",
  "databases.storageEditTitle": "{name} 스토리지 편집",
  "databases.storageEditBody":
    "현재 {current} GB보다 큰 {step} GB의 배수를 입력하세요. 한 번 늘린 스토리지는 줄일 수 없습니다.",
  "databases.storageEditLabel": "스토리지 (GB)",
  "databases.storageCooldownLead":
    "스토리지가 최근에 증가했으며 다시 증가할 수 있습니다",
  "databases.storageEditStep": "{step} GB의 정수 배수를 입력하세요.",
  "databases.storageEditNotGreater":
    "현재 {current} GB보다 큰 값을 입력하세요. 스토리지는 줄일 수 없습니다.",
  "databases.storageEditTooLarge":
    "{name} 요금제는 스토리지를 최대 {max} GB까지 허용합니다.",
  "databases.storageEditSave": "저장",
  "databases.storageEditSuccess": "스토리지를 {size} GB로 늘리는 중…",
  "databases.storageEditError":
    "스토리지를 업데이트하지 못했습니다. 다시 시도하세요.",
  "databases.nameEdit": "데이터베이스 이름 편집",
  "databases.nameDescription":
    "표시 이름을 변경합니다. 데이터베이스 ID와 모든 연결 정보는 그대로 유지됩니다.",
  "databases.nameSuccess": "데이터베이스 이름을 {name}(으)로 변경했습니다.",
  "databases.nameError":
    "데이터베이스 이름을 변경하지 못했습니다. 다시 시도하세요.",
  "databases.nameConflict":
    "이 워크스페이스에 같은 이름의 데이터베이스가 이미 있습니다.",
  "databases.nameInvalid":
    "줄 바꿈이나 제어 문자 없이 100자 이하의 이름을 입력하세요.",
  "databases.replicaNameDescription": "데이터베이스의 고유한 이름입니다.",
  "databases.replicaNameConflict":
    "이 Postgres에 같은 이름의 읽기 복제본이 이미 있습니다.",
  "databases.insightsTitle": "인사이트",
  "databases.insightsDescription":
    "프로세스, 쿼리 성능, 스토리지, 구성을 실시간으로 살펴봅니다.",
  "databases.insightsRefresh": "인사이트 새로 고침",
  "databases.insightsUnavailable":
    "사용할 수 없음 — 이 데이터를 읽지 못했습니다.",
  "databases.insightsSuspended":
    "이 데이터베이스는 일시 중지되었습니다. 인사이트를 보려면 재개하세요.",
  "databases.insightsCreating":
    "이 데이터베이스는 아직 생성 중입니다. 사용 가능 상태가 되면 인사이트가 표시됩니다.",
  "databases.insightsRecovering":
    "이 데이터베이스는 아직 복구 중입니다. 사용 가능 상태가 되면 인사이트가 표시됩니다.",
  "databases.insightsRecoveryFailed":
    "이 데이터베이스는 복구에 실패하여 인사이트가 없습니다. 삭제한 후 원본 데이터베이스에서 새 복구를 시작하세요.",
  "databases.insightsUpgrading":
    "오프라인 PostgreSQL 업그레이드가 실행 중입니다. 데이터베이스가 사용 가능 상태가 되면 인사이트가 다시 표시됩니다.",
  "databases.insightsRestarting":
    "이 데이터베이스는 다시 시작 중입니다. 사용 가능 상태가 되면 인사이트가 표시됩니다.",
  "databases.insightsSizeTitle": "스토리지",
  "databases.insightsNoSizes": "아직 크기 데이터가 없습니다.",
  "databases.insightsProcessesTitle": "활성 프로세스",
  "databases.insightsNoProcesses": "활성 프로세스가 없습니다.",
  "databases.insightsTopQueriesTitle": "상위 쿼리",
  "databases.insightsNoTopQueries":
    "아직 쿼리가 없습니다. 애플리케이션과 SQL 콘솔에서 실행한 구문이 여기에 표시됩니다.",
  "databases.insightsQueryHidden": "숨김",
  "databases.insightsMaskedNote":
    "일부 행은 다른 데이터베이스 역할의 것이어서 PostgreSQL이 이 보기에서 SQL을 숨깁니다. 행의 나머지 정보는 실제 값입니다.",
  "databases.insightsTableScansTitle": "테이블 스캔",
  "databases.insightsNoTableScans":
    "아직 스캔 통계가 있는 사용자 테이블이 없습니다.",
  "databases.insightsParamsDeclaredValue": "선언된 값",
  "databases.insightsParamsObservedValue": "관찰된 설정",
  "databases.insightsParamsObservedHint":
    "실시간 설정이며, 요청한 값이 적용되었음을 확인해 주지는 않습니다.",
  "databases.insightsParamsNotObserved":
    "요청한 재정의가 관찰되지 않았습니다. 보류 중이거나 잘못된 값일 수 있습니다.",
  "databases.insightsParamsObservationUnavailable":
    "지금은 이 재정의를 확인할 수 없습니다.",
  "databases.insightsParamsTitle": "매개변수 재정의",
  "databases.insightsParamsDescription":
    "매개변수 재정의가 폐지되기 전에 이 데이터베이스에 선언된 설정입니다. 계속 적용되지만 여기에서는 더 이상 변경할 수 없습니다. 세션 기본값은 SQL 콘솔에서 ALTER DATABASE … SET으로 설정하세요.",
  "databases.insightsEffectiveParamsTitle": "기본값이 아닌 매개변수",
  "databases.insightsEffectiveParamsDescription":
    "플랫폼이 관리하는 항목을 포함해 현재 적용 중인 설정 중 기본값이 아닌 모든 항목입니다. 읽기 전용입니다.",
  "databases.insightsNoParams": "모든 매개변수가 기본값입니다.",
  "databases.insightsColTable": "테이블",
  "databases.insightsColRelation": "테이블 또는 인덱스",
  "databases.insightsIndexOn": "{table}의 인덱스",
  "databases.insightsColSize": "크기",
  "databases.insightsColUser": "사용자",
  "databases.insightsColState": "상태",
  "databases.insightsColDuration": "소요 시간",
  "databases.insightsColQuery": "쿼리",
  "databases.insightsColCalls": "호출 수",
  "databases.insightsColTotalTime": "총 시간",
  "databases.insightsColMeanTime": "평균 시간",
  "databases.insightsColSeqScans": "순차 스캔",
  "databases.insightsColIdxScans": "인덱스 스캔",
  "databases.insightsColLiveRows": "라이브 행",
  "databases.insightsColParam": "매개변수",
  "databases.insightsColSetting": "설정값",
  "databases.insightsColSource": "출처",
  "databases.sqlTitle": "SQL 콘솔",
  "databases.sqlDescription":
    "이 데이터베이스에 SQL 구문을 하나씩 실행합니다. 결과는 500행으로 제한되며 쿼리는 10초 후 시간 초과됩니다.",
  "databases.sqlEditorLabel": "SQL 쿼리",
  "databases.sqlShortcut": "Ctrl+Enter 또는 ⌘+Enter를 눌러 실행",
  "databases.sqlCreating":
    "이 데이터베이스는 아직 생성 중입니다. 사용 가능 상태가 되면 SQL을 실행할 수 있으며, 쿼리와 기록은 유지됩니다.",
  "databases.sqlRecovering":
    "이 데이터베이스는 아직 복구 중입니다. 사용 가능 상태가 되면 SQL을 실행할 수 있으며, 쿼리와 기록은 유지됩니다.",
  "databases.sqlRecoveryFailed":
    "이 데이터베이스는 복구에 실패하여 SQL을 실행할 수 없습니다. 삭제한 후 원본 데이터베이스에서 새 복구를 시작하세요.",
  "databases.sqlUpgrading":
    "오프라인 PostgreSQL 업그레이드가 실행 중입니다. 데이터베이스가 사용 가능 상태가 되면 SQL을 다시 실행할 수 있으며, 쿼리와 기록은 유지됩니다.",
  "databases.sqlRestarting":
    "이 데이터베이스는 다시 시작 중입니다. 사용 가능 상태가 될 때까지 기다린 후 SQL을 실행하세요. 쿼리와 기록은 유지됩니다.",
  "databases.sqlSuspended":
    "이 데이터베이스는 일시 중지되었습니다. SQL을 실행하려면 재개하세요. 쿼리와 기록은 유지됩니다.",
  "databases.sqlRun": "쿼리 실행",
  "databases.sqlRunning": "실행 중…",
  "databases.sqlUnknownError": "쿼리를 실행하지 못했습니다. 다시 시도하세요.",
  "databases.sqlReturnedRows_other": "{count}개 행 반환됨",
  "databases.sqlAffectedRows_other": "{count}개 행 영향받음",
  "databases.sqlTruncated": "결과가 {limit}행으로 제한되었습니다",
  "databases.sqlNull": "NULL",
  "databases.sqlNullLabel": "SQL NULL (값 없음)",
  "databases.sqlNoRows": "쿼리가 행을 반환하지 않았습니다.",
  "databases.sqlPrevious": "이전",
  "databases.sqlNext": "다음",
  "databases.sqlPage": "{page} / {pages} 페이지",
  "databases.sqlHistory": "쿼리 기록",
  "databases.sqlClearHistory": "지우기",
  "databases.sqlNoHistory":
    "이 브라우저 세션에서 실행한 쿼리가 여기에 표시됩니다.",
  "databases.sqlConfirmTitle": "데이터를 수정할 수 있는 구문을 실행할까요?",
  "databases.sqlConfirmDescription":
    "이 구문은 읽기 전용으로 인식되지 않습니다. 데이터베이스 데이터를 변경하거나 삭제할 수 있으며 bex에서 되돌릴 수 없습니다.",
  "databases.sqlConfirmCancel": "취소",
  "databases.sqlConfirmRun": "구문 실행",
  // --- Sidebar and page headings (w3/m641) ---
  "databases.navInfo": "정보",
  "databases.navLogs": "로그",
  "databases.navMetrics": "메트릭",
  "databases.navPlan": "플랜",
  "databases.navApps": "앱",
  "databases.navRecovery": "복구",
  "databases.logsRangeLabel": "시간 범위",
  "databases.logsLoading": "데이터베이스 로그를 불러오는 중…",
  "databases.logsEmptyTitle": "아직 데이터베이스 로그가 없습니다",
  "databases.logsEmptyBody":
    "이 시간 범위의 Postgres 출력이 여기에 표시됩니다.",
  "databases.fieldNameDescription": "Postgres 인스턴스의 고유한 이름입니다.",
  "databases.fieldDatabaseNameDescription":
    "Postgres dbname이며 생성할 때만 설정할 수 있습니다. 비워 두면 자동으로 생성됩니다.",
  "databases.fieldDatabaseUserDescription":
    "데이터베이스를 소유하는 Postgres 사용자이며 생성할 때만 설정할 수 있습니다. 비워 두면 자동으로 생성됩니다.",
  "databases.fieldPlanDescription":
    "데이터베이스의 RAM과 CPU를 설정합니다. 컴퓨팅은 나중에 변경할 수 있습니다.",
  "databases.planPaymentAddTitle": "결제 수단을 추가하세요",
  "databases.planPaymentUpdateTitle": "결제 수단을 업데이트하세요",
  "databases.planPaymentAddToUpgradeTitle":
    "업그레이드하려면 결제 수단을 추가하세요",
  "databases.planPaymentUpdateToUpgradeTitle":
    "업그레이드하려면 결제 수단을 업데이트하세요",
  "databases.planPaymentHeldMessage":
    "워크스페이스에 유효한 카드가 등록될 때까지 이 데이터베이스는 일시 중지된 상태로 유지됩니다.",
  "databases.planPaymentInvalidMessage":
    "워크스페이스의 카드가 유효하지 않습니다.",
  "databases.planPaymentResumeMessage":
    "업그레이드하면 이 데이터베이스가 재개됩니다.",
  "databases.planPaymentAddCard": "카드 추가",
  "databases.planPaymentUpdateCard": "카드 업데이트",
  "databases.planPickerAddCardAndSave": "카드 추가 후 저장",
  "databases.planPickerUpdateCardAndSave": "카드 업데이트 후 저장",
  "databases.planCardStepAddTitle": "업그레이드하려면 카드를 추가하세요",
  "databases.planCardStepUpdateTitle": "업그레이드하려면 카드를 업데이트하세요",
  "databases.planCardStepDescription":
    "{name}은(는) 유료 요금제입니다. 다음 단계에서 새 가격을 검토합니다.",
  "databases.planCardStepWaiting":
    "새 탭에서 완료하세요. 카드가 저장되면 여기에서 검토 화면이 열립니다.",
  "databases.planPickerFree":
    "무료 데이터베이스는 30일 후 만료되며 테스트와 프로토타이핑 용도로 제공됩니다.",
  "databases.fieldDiskDescription":
    "데이터베이스 용량(GB)입니다. 나중에 늘릴 수는 있지만 줄일 수는 없습니다.",
  "databases.fieldDiskUnit": "GB",
  "databases.fieldVersionDescription":
    "데이터베이스가 실행할 PostgreSQL 메이저 버전입니다.",
  // --- Apps: admin apps (Render's Postgres Apps page, w4/m551) ---
  "databases.adminAppsDescription":
    "이 데이터베이스와 같은 환경에 관리 앱을 웹 서비스로 배포하고 프라이빗 네트워크로 연결합니다.",
  "databases.adminAppsErrorTitle": "앱을 불러올 수 없습니다",
  "databases.adminAppsErrorBody":
    "이 데이터베이스의 앱을 불러오는 중 문제가 발생했습니다. 잠시 후 다시 시도하세요.",
  "databases.adminAppPgAdminDescription":
    "범용 PostgreSQL 관리 도구입니다. 스키마, 테이블, 인덱스를 관리하고 일회성 쿼리를 실행해 쿼리 플랜을 확인할 수 있습니다.",
  "databases.adminAppPgHeroDescription":
    "데이터베이스 성능 대시보드입니다. 리소스 사용량을 모니터링하고 활성 연결을 분석하며 최근 쿼리를 살펴 병목 지점을 찾을 수 있습니다.",
  "databases.adminAppDocs": "문서 보기",
  "databases.adminAppDeploy": "앱 배포",
  "databases.adminAppOpen": "앱 열기",
  "databases.adminAppManage": "관리",
  "databases.adminAppDialogTitle": "{app} 앱 만들기",
  "databases.adminAppDialogDescription":
    "데이터베이스와 같은 환경에 새 웹 서비스를 배포합니다. 다른 웹 서비스처럼 구성할 수 있습니다.",
  "databases.adminAppAuthentication": "인증",
  "databases.adminAppAuthenticationHint":
    "{app} 인스턴스의 사용자 이름과 비밀번호를 자동으로 생성했습니다. 아래에서 변경할 수 있습니다.",
  "databases.adminAppUsername": "사용자 이름",
  "databases.adminAppPassword": "비밀번호",
  "databases.adminAppShow": "{field} 표시",
  "databases.adminAppHide": "{field} 숨기기",
  "databases.adminAppMonthlyCharges": "월별 요금",
  "databases.adminAppMonthlyChargesHint":
    "웹 서비스 인스턴스는 초 단위로 일할 청구됩니다. 아래 요금은 {app}의 요금만 반영합니다.",
  "databases.adminAppBillingStarter": "웹 서비스 - Starter 인스턴스",
  "databases.adminAppBillingFree": "웹 서비스 - Free 인스턴스",
  "databases.adminAppBillingDisk": "디스크 - {size}GB",
  "databases.adminAppBillingPrice": "${usd} / 월",
  "databases.adminAppDeploySubmit": "{app} 배포",
  "databases.adminAppDeployed": "{app}을(를) {service}(으)로 배포했습니다.",
  "databases.adminAppDeployError":
    "앱을 만들 수 없습니다. 다시 시도하시겠습니까?",
  "databases.adminAppPaymentRequired":
    "{app}을(를) 배포하려면 이 워크스페이스에 결제 수단을 추가하세요.",
  "databases.adminAppErrorTitle": "오류",
  "databases.connectInternalTitle": "내부 데이터베이스 URL",
  "databases.connectExternalTitle": "외부 데이터베이스 URL",
  "databases.connectCliTitle": "PSQL 명령",
  "databases.connectCertPendingBody":
    "공개적으로 신뢰되는 인증서를 발급하는 중입니다(보통 몇 분 소요). 그동안에는 정보 페이지의 {link} 카드에 있는 CA 또는 sslmode=require로 연결하세요. 발급이 완료되면 Render와 같이 외부 URL에 CA가 필요하지 않습니다. 연결을 다시 열면 새로 고쳐집니다.",
  "databases.connectCertFailedBody":
    "이 데이터베이스의 공개적으로 신뢰되는 인증서 발급에 실패했으며, bex가 자동으로 다시 시도합니다. 그동안에도 CA 방식은 사용할 수 있습니다. 정보 페이지의 {link} 카드에 있는 CA 또는 sslmode=require로 연결하세요.",
  "databases.datadogKeyLabel": "Datadog API 키",
  "databases.datadogKeyHelp":
    "Datadog로 메트릭을 보내는 데 사용할 API 키입니다. 설정하면 Datadog 모니터링이 활성화됩니다.",
  "databases.datadogSiteLabel": "Datadog 리전",
  "databases.datadogSiteHelp":
    "Datadog로 메트릭을 보내는 데 사용할 리전 키입니다.",
  "databases.datadogSiteDefault": "{site} (기본값)",
  "databases.datadogRecoveryHint":
    "비워 두면 이 데이터베이스의 Datadog API 키와 리전을 복사합니다.",
  "databases.datadogConfigured": "구성됨",
  "databases.datadogNotConfigured": "구성되지 않음",
  "databases.datadogAddTitle": "Datadog API 키 추가",
  "databases.datadogAddBody":
    "Datadog 통합을 활성화하면 Postgres 인스턴스의 호스트와 디스크에 관한 메트릭을 더 많이 받을 수 있습니다.",
  "databases.datadogReadDocs": "문서 읽기",
  "databases.datadogKeyRequired": "API 키는 필수입니다",
  "databases.datadogKeyTooLong":
    "datadogAPIKey는 최대 {max}자까지 입력할 수 있습니다",
  "databases.datadogAddErrorTitle": "오류:",
  "databases.datadogAddError":
    "Datadog API 키를 추가하는 중 오류가 발생했습니다.",
  "databases.datadogAddWarning":
    "Datadog를 활성화하려면 Postgres 인스턴스를 다시 시작해야 하며 잠시 다운타임이 발생합니다. 복제본도 다시 시작됩니다.",
  "databases.datadogAddSubmit": "Datadog 활성화",
  "databases.datadogRemoveTitle": "Datadog API 키 제거",
  "databases.datadogRemoveBody": "Datadog API 키를 제거하면 {restart}.",
  "databases.datadogRemoveRestart": "데이터베이스가 다시 시작됩니다",
  "databases.datadogRemoved": "Datadog API 키를 제거했습니다.",
  "databases.datadogRemoveError":
    "Datadog API 키를 제거하는 중 오류가 발생했습니다.",
  "databases.replicaPrimary": "프라이머리",
  "databases.replicaPoolTooltip":
    "복제본은 프라이머리 데이터베이스의 설정을 따릅니다. 이 복제본을 바꾸려면 프라이머리를 변경하세요.",
  "databases.replicaInstanceTitle": "Postgres 인스턴스",
  "databases.replicaComputePlan": "컴퓨팅 플랜",
  "databases.replicaComputePlanNote":
    "복제본은 프라이머리 데이터베이스의 컴퓨팅 플랜을 따릅니다. 복제본을 업그레이드하려면 프라이머리를 업그레이드하세요.",
  "databases.replicaPlanNotice":
    "복제본은 프라이머리 데이터베이스의 플랜을 따릅니다. 복제본의 플랜을 업그레이드하려면 {link}.",
  "databases.replicaPlanNoticeLink": "프라이머리의 플랜을 업그레이드하세요",
  "databases.replicaRecoveryNotice":
    "백업은 프라이머리 데이터베이스에 대해서만 생성됩니다.",
  "databases.replicaDelete": "복제본 삭제",
  "databases.replicaDeleteTitle": "읽기 복제본 {name}을 삭제할까요?",
  "databases.replicaRestart": "복제본 다시 시작",
  "databases.replicaRestartBody":
    "다시 시작하는 동안 몇 분간 복제본을 사용할 수 없습니다.",
};

export default koDatabases;
