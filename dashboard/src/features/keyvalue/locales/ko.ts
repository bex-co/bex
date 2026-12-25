const koKeyValue: Record<string, string> = {
  "keyvalue.resourceType": "Key Value",
  "keyvalue.statTotal": "전체 Key Value 스토어",
  "keyvalue.statAvailable": "사용 가능",
  "keyvalue.statCreating": "생성 중",
  "keyvalue.cardTitle": "Key Value",
  "keyvalue.colName": "이름",
  "keyvalue.colStatus": "상태",
  "keyvalue.colPlan": "컴퓨팅 플랜",
  "keyvalue.colVersion": "버전",
  "keyvalue.colCreated": "생성",
  "keyvalue.colActions": "작업",
  "keyvalue.statusAvailable": "사용 가능",
  "keyvalue.statusCreating": "생성 중",
  "keyvalue.statusRestarting": "다시 시작 중",
  "keyvalue.statusUnavailable": "사용 불가",
  "keyvalue.statusSuspended": "일시 중지됨",
  "keyvalue.statusUnknown": "알 수 없음",
  "keyvalue.statusReasonStatefulSetReadFailed":
    "Key Value의 워크로드 상태를 확인하지 못했습니다.",
  "keyvalue.statusReasonStatefulSetFailed":
    "Key Value의 워크로드를 업데이트하지 못해 최신 변경 사항이 적용되지 않았습니다.",
  "keyvalue.statusReasonPVCReadFailed":
    "스토리지 볼륨의 상태를 확인하지 못했습니다.",
  "keyvalue.statusReasonPVCResizeFailed":
    "Key Value의 스토리지 볼륨 크기를 조정하지 못했습니다.",
  "keyvalue.statusReasonSecretFailed":
    "Key Value의 연결 정보를 저장하지 못했습니다.",
  "keyvalue.statusReasonCredentialSecretFailed":
    "Key Value의 자격 증명을 저장하지 못했습니다.",
  "keyvalue.statusReasonSecretRecreateFailed":
    "Key Value의 연결 정보를 다시 만들지 못했습니다.",
  "keyvalue.statusReasonServiceFailed":
    "Key Value의 내부 주소를 설정하지 못했습니다.",
  "keyvalue.statusReasonNetworkPolicyFailed":
    "Key Value의 네트워크 정책을 적용하지 못했습니다.",
  "keyvalue.statusReasonBackupNetworkPolicyFailed":
    "백업 작업의 네트워크 정책을 적용하지 못했습니다.",
  "keyvalue.statusReasonBackupCronJobFailed":
    "일일 백업 일정을 업데이트하지 못했습니다.",
  "keyvalue.statusReasonTLSIssuerMissing":
    "공개 액세스를 활성화할 수 없습니다. 인증서 발급자가 구성되어 있지 않습니다.",
  "keyvalue.statusReasonCertificateFailed":
    "공개 액세스용 인증서를 발급하지 못했습니다.",
  "keyvalue.statusReasonCertificateCleanupFailed":
    "공개 액세스용 인증서를 제거하지 못했습니다.",
  "keyvalue.statusReasonStorageClassMissing":
    "스토리지 볼륨에 스토리지 클래스가 없어 확장할 수 없습니다.",
  "keyvalue.statusReasonStorageClassNotFound":
    "스토리지 볼륨의 스토리지 클래스를 찾을 수 없어 확장할 수 없습니다.",
  "keyvalue.statusReasonStorageClassNotExpandable":
    "스토리지 볼륨의 스토리지 클래스가 확장을 허용하지 않습니다.",
  "keyvalue.statusReasonStorageBlockedByQuota":
    "스토리지 볼륨을 확장할 수 없습니다. 워크스페이스의 스토리지 할당량에 여유가 없습니다.",
  "keyvalue.statusReasonPersistenceTransitionFailed":
    "저장된 데이터를 시작에 맞게 준비하지 못했습니다. 데이터는 보존되며 다시 시도합니다.",
  "keyvalue.statusReasonPersistenceSourceUnknown":
    "저장된 데이터의 영속성 모드를 알 수 없어, 플랫폼 운영자가 확인하기 전까지 Key Value를 시작할 수 없습니다. 데이터는 변경되지 않았습니다.",
  "keyvalue.statusReasonStorageShrinkRejected":
    "Key Value 스토리지는 늘리기만 가능합니다. 볼륨을 현재 크기보다 작게 만들 수 없습니다.",
  "keyvalue.errorTitle": "Key Value 스토어를 불러오지 못했습니다",
  "keyvalue.errorBody":
    "bex-api 요청에 실패했습니다. 연결을 확인한 후 다시 시도하세요.",
  "keyvalue.emptyTitle": "아직 Key Value 스토어가 없습니다",
  "keyvalue.emptyBody":
    "첫 관리형 Key Value 스토어를 만들면 여기에 표시됩니다.",
  "keyvalue.actionsMenu": "{name} 작업",
  "keyvalue.actionDelete": "삭제",
  "keyvalue.deleteConfirmTitle": "Key Value 인스턴스 삭제",
  "keyvalue.deleteConfirmBody":
    "이 작업은 되돌릴 수 없습니다. 이 Key Value 인스턴스를 삭제하시겠습니까?",
  "keyvalue.deleteConfirmPrompt":
    "확인하려면 아래에 {phrase}을(를) 입력하세요.",
  "keyvalue.deleteCancel": "취소",
  "keyvalue.deleteConfirm": "Key Value 인스턴스 삭제",
  "keyvalue.deleteSuccess": "{name} 삭제 중…",
  "keyvalue.deleteError": "{name}을(를) 삭제하지 못했습니다. 다시 시도하세요.",
  "keyvalue.createButton": "새 Key Value",
  "keyvalue.createTitle": "새 Key Value",
  "keyvalue.createDescription":
    "관리형 Valkey(Redis 호환) 인스턴스를 프로비저닝합니다.",
  "keyvalue.fieldName": "이름",
  "keyvalue.fieldNamePlaceholder": "example-key-value-name",
  "keyvalue.fieldNameError":
    "줄 바꿈이나 제어 문자 없이 100자 이하의 이름을 입력하세요.",
  "keyvalue.fieldPlan": "컴퓨팅 플랜",
  "keyvalue.fieldMaxmemoryPolicy": "Maxmemory 정책",
  "keyvalue.fieldMaxmemoryRecommended": "(캐시에 권장)",
  "keyvalue.fieldMaxmemoryPolicyHint":
    "스토어가 메모리 한도에 도달했을 때 키를 제거하는 방식입니다.",
  "keyvalue.fieldPersistenceMode": "영속성 모드",
  "keyvalue.fieldPersistenceModeHint":
    "다시 시작해도 유지되도록 데이터를 디스크에 저장하는 방식입니다.",
  "keyvalue.persistenceJournalSnapshot": "저널 + 스냅샷",
  "keyvalue.persistenceSnapshot": "스냅샷만",
  "keyvalue.persistenceOff": "끔",
  "keyvalue.fieldPublic": "공개 액세스",
  "keyvalue.fieldPublicHint":
    "TLS를 통해 사설 네트워크 외부에서의 연결을 허용합니다.",
  "keyvalue.createCancel": "취소",
  "keyvalue.createSubmit": "Key Value 인스턴스 생성",
  "keyvalue.createSuccess": "{name} 생성 중…",
  "keyvalue.createError": "{name}을(를) 생성하지 못했습니다. 다시 시도하세요.",
  "keyvalue.capLimitTitle": "Key Value 한도에 도달했습니다",
  "keyvalue.capLimitUpgrade": "요금제 업그레이드",
  "keyvalue.metaTitle": "세부 정보",
  "keyvalue.metaId": "ID",
  "keyvalue.metaStatus": "상태",
  "keyvalue.metaPlan": "컴퓨팅 플랜",
  "keyvalue.metaConnectionLimit": "연결 한도",
  "keyvalue.metaVersion": "버전",
  "keyvalue.metaPublic": "공개 액세스",
  "keyvalue.metaExternalHost": "외부 호스트",
  "keyvalue.metaCreated": "생성",
  "keyvalue.yes": "예",
  "keyvalue.publicPending": "예(외부 엔드포인트 여는 중: 인증서 대기 중)",
  "keyvalue.publicFailed": "예(아직 접근할 수 없음: 인증서 발급 실패)",
  "keyvalue.no": "아니요",
  "keyvalue.connTitle": "연결",
  "keyvalue.connDescription":
    "이 Key Value 스토어의 연결 문자열입니다. 요청할 때만 표시되며 자동으로 표시되지 않습니다.",
  "keyvalue.internalAuthOff": "내부 연결에는 비밀번호가 필요하지 않습니다.",
  "keyvalue.internalAuthOn": "내부 연결에는 비밀번호가 필요합니다.",
  "keyvalue.internalAuthEnable": "내부 인증 활성화",
  "keyvalue.internalAuthConfirmTitle": "내부 인증을 활성화할까요?",
  "keyvalue.internalAuthConfirmBody":
    "모든 내부 연결에 비밀번호가 필요해집니다. 인증 없는 URL을 사용하는 기존 연결은 끊어지며, 연결된 서비스는 다음 배포 때 새 URL을 적용합니다. 연결 정보에 표시된 URL로 업데이트하세요. 이 작업은 되돌릴 수 없습니다.",
  "keyvalue.internalAuthEnabled": "{name}의 내부 인증을 활성화했습니다.",
  "keyvalue.internalAuthError":
    "내부 인증을 활성화하지 못했습니다. 다시 시도하세요.",
  "keyvalue.connReveal": "연결 정보 표시",
  "keyvalue.connHide": "연결 정보 숨기기",
  "keyvalue.connInternal": "내부 Key Value URL",
  "keyvalue.connExternal": "외부 Key Value URL",
  "keyvalue.connExternalPending":
    "외부 접근을 활성화하는 중입니다. 공개적으로 신뢰되는 인증서를 발급하고 있습니다(보통 몇 분 소요). 스토어가 TLS 연결을 받기 시작하면 외부 URL과 CLI 명령으로 연결할 수 있으며, 그때까지는 내부 URL로 서비스에서만 접근할 수 있습니다. 숨겼다가 다시 표시하면 새로 고쳐집니다.",
  "keyvalue.connExternalFailed":
    "외부 URL과 CLI 명령으로 아직 연결할 수 없습니다. 이 스토어의 공개적으로 신뢰되는 인증서 발급에 실패했으며, bex가 자동으로 다시 시도합니다. 성공할 때까지는 내부 URL로 서비스에서만 스토어에 접근할 수 있습니다.",
  "keyvalue.connExternalUnavailable":
    "공개되어 있지 않습니다. 외부 액세스를 활성화하려면 네트워킹에서 인바운드 IP 규칙을 추가하세요.",
  "keyvalue.connCli": "Valkey CLI 명령",
  "keyvalue.connErrorTitle": "연결 정보를 불러오지 못했습니다",
  "keyvalue.connErrorBody":
    "스토어가 아직 프로비저닝 중이거나 자격 증명을 볼 권한이 없을 수 있습니다.",
  "keyvalue.copied": "클립보드에 복사했습니다",
  "keyvalue.copyError": "클립보드에 복사하지 못했습니다",
  "keyvalue.dangerDelete": "Key Value 인스턴스 삭제",
  "keyvalue.actionSuspend": "Key Value 인스턴스 일시 중지",
  "keyvalue.actionResume": "Key Value 인스턴스 재개",
  "keyvalue.confirmSuspendTitle": "Key Value 인스턴스 일시 중지",
  "keyvalue.confirmSuspendBody":
    "이 Key Value 인스턴스를 일시 중지하시겠습니까?",
  "keyvalue.confirmSuspendDetail":
    "{name}을(를) 일시 중지할지 확인하세요. 활성 연결이 끊어지며 언제든 재개할 수 있습니다. 데이터 보존은 영속성 모드에 따라 달라집니다. 끔은 모든 데이터가 사라지고, 스냅샷만은 마지막 스냅샷까지의 데이터를 보존하며, 저널 + 스냅샷은 약 1초 전까지의 쓰기를 보존합니다.",
  "keyvalue.confirmSuspendPrompt":
    "확인하려면 아래에 {phrase}을(를) 입력하세요.",
  "keyvalue.confirmCancel": "취소",
  "keyvalue.toastSuspendSuccess": "{name} 일시 중지 중…",
  "keyvalue.toastSuspendError":
    "{name}을(를) 일시 중지하지 못했습니다. 다시 시도하세요.",
  "keyvalue.toastResumeSuccess": "{name} 재개 중…",
  "keyvalue.toastResumeError":
    "{name}을(를) 재개하지 못했습니다. 다시 시도하세요.",
  "keyvalue.planTitle": "컴퓨팅 플랜",
  "keyvalue.planDescription":
    "더 큰 컴퓨팅 플랜으로 변경할 수 있으며, Key Value 인스턴스는 더 작은 플랜으로 변경할 수 없습니다. 변경하면 스토어가 다시 시작되어 1~2분간 사용할 수 없습니다. 데이터는 영속성 모드에 따라 보존되며, 영속성이 끔인 스토어는 모든 키가 사라집니다.",
  "keyvalue.planDowngradeUnavailable":
    "Key Value 인스턴스는 더 작은 컴퓨팅 플랜으로 변경할 수 없습니다. 원하는 플랜으로 새 인스턴스를 만들고 데이터를 옮기세요.",
  "keyvalue.planPausedReason":
    "Key Value 요금제 “{name}”은(는) 일시적으로 사용할 수 없습니다. {largest} 또는 더 작은 요금제를 선택하세요.",
  "keyvalue.planPickerSave": "저장",
  "keyvalue.planPickerCancel": "취소",
  "keyvalue.reviewComputeLead": "컴퓨팅 선택 사항을 검토하세요.",
  "keyvalue.reviewUnavailable":
    "업데이트하는 동안 Key Value 인스턴스를 사용할 수 없습니다.",
  "keyvalue.freePlanNote":
    "무료 인스턴스는 영구 디스크를 사용하지 않습니다. 인스턴스가 다시 시작될 때마다 모든 데이터가 손실됩니다. 워크스페이스마다 무료 Key Value 인스턴스는 하나만 활성화할 수 있습니다.",
  "keyvalue.reviewFreeDataLoss":
    "무료 인스턴스에는 영속성이 없으므로 기존 데이터가 모두 삭제됩니다.",
  "keyvalue.persistenceFreeHint":
    "무료 인스턴스에는 영구 디스크가 없으므로 영속성이 꺼져 있습니다.",
  "keyvalue.reviewUpgradeCompute": "컴퓨팅 업그레이드",
  "keyvalue.restartConfirmDataLoss":
    "영속성이 끔이므로 다시 시작하면 {name}의 모든 키가 삭제됩니다. 이 작업은 되돌릴 수 없습니다.",
  "keyvalue.restartConfirmDataLossUnknown":
    "이 스토어의 영속성 모드를 알 수 없습니다. 끔이라면 다시 시작할 때 {name}의 모든 키가 삭제됩니다. 이 작업은 되돌릴 수 없습니다.",
  "keyvalue.planPickerSuccess": "{name}(으)로 요금제를 업데이트하는 중…",
  "keyvalue.planPickerError":
    "요금제를 업데이트하지 못했습니다. 다시 시도하세요.",
  "keyvalue.maxmemoryTitle": "Maxmemory 정책",
  "keyvalue.maxmemoryDescription":
    "스토어가 메모리 한도에 도달했을 때 키를 제거하는 방식을 변경합니다. 새 정책은 다시 시작하지 않고 실행 중인 스토어에 적용됩니다.",
  "keyvalue.maxmemoryLabel": "Maxmemory 정책",
  "keyvalue.maxmemoryEdit": "Maxmemory 정책 편집",
  "keyvalue.maxmemorySuccess":
    "Maxmemory 정책을 {policy}(으)로 업데이트하는 중…",
  "keyvalue.maxmemoryError":
    "Maxmemory 정책을 업데이트하지 못했습니다. 다시 시도하세요.",
  "keyvalue.persistenceTitle": "영속성 모드",
  "keyvalue.persistenceDescription":
    "모드를 변경하면 스토어가 다시 시작되며, 데이터를 준비하는 동안 연결이 중단됩니다. 저널 + 스냅샷과 스냅샷만 사이를 전환할 때는 데이터가 보존됩니다. 끔으로 또는 끔에서 전환하면 모든 데이터가 삭제됩니다.",
  "keyvalue.persistenceLabel": "영속성 모드",
  "keyvalue.persistenceEdit": "영속성 모드 편집",
  "keyvalue.persistenceSuccess": "영속성 모드를 {mode}(으)로 업데이트하는 중…",
  "keyvalue.persistenceConfirmTitle":
    "모든 데이터를 삭제하고 영속성을 변경할까요?",
  "keyvalue.persistenceConfirmDescription":
    "끔으로 또는 끔에서 전환하면 {name}의 모든 데이터가 삭제되고 스토어가 다시 시작됩니다. 이 작업은 되돌릴 수 없습니다.",
  "keyvalue.persistenceConfirmAction": "데이터 삭제 후 모드 변경",
  "keyvalue.persistenceError":
    "영속성 모드를 업데이트하지 못했습니다. 다시 시도하세요.",
  "keyvalue.networkingTitle": "네트워킹",
  "keyvalue.networkingDescription":
    "외부 엔드포인트에 접근할 수 있는 소스 IP를 제한합니다.",
  "keyvalue.networkingHint":
    "CIDR 규칙을 저장하면 일치하는 소스 IP의 외부 액세스가 활성화됩니다. 빈 목록을 저장하면 외부 연결이 차단됩니다. 내부 액세스는 변경되지 않습니다.",
  "keyvalue.networkingHintRestart":
    "CIDR 규칙을 저장하면 일치하는 소스 IP의 외부 액세스가 활성화됩니다. 이 스토어는 외부 액세스를 사용한 적이 없으므로 첫 저장 시 다시 시작되며 최대 1분간 연결이 끊어집니다. 빈 목록을 저장하면 외부 연결이 차단됩니다.",
  "keyvalue.networkingRestartConfirmTitle":
    "모든 데이터를 삭제하고 외부 액세스를 활성화할까요?",
  "keyvalue.networkingRestartConfirmDescription":
    "외부 액세스를 활성화하면 {name}이 처음으로 다시 시작됩니다. 영속성 모드가 끔이므로 다시 시작하면 모든 데이터가 삭제됩니다. 이 작업은 되돌릴 수 없습니다.",
  "keyvalue.networkingRestartConfirmAction": "데이터 삭제 후 규칙 저장",
  "keyvalue.networkingInternalOnly":
    "외부 연결이 비활성화되어 있습니다. 액세스를 활성화하려면 IP 규칙을 하나 이상 저장하세요.",
  "keyvalue.networkingEmpty":
    "IP 규칙이 없습니다. 외부 연결을 차단하려면 빈 목록을 저장하세요.",
  "keyvalue.networkingAdd": "추가",
  "keyvalue.networkingEntryDescription": "설명 (선택 사항)",
  "keyvalue.networkingCIDR": "새 CIDR 블록",
  "keyvalue.networkingCIDRRule": "규칙 {number}의 CIDR 블록",
  "keyvalue.networkingDescriptionLabel": "새 규칙 설명",
  "keyvalue.networkingDescriptionRule": "규칙 {number}의 설명",
  "keyvalue.networkingRemove": "{cidr} 제거",
  "keyvalue.networkingMoveUp": "{cidr} 위로 이동",
  "keyvalue.networkingMoveDown": "{cidr} 아래로 이동",
  "keyvalue.networkingInvalid":
    "중복되지 않는 올바른 IPv4 또는 IPv6 CIDR 블록을 입력하세요.",
  "keyvalue.networkingSave": "허용 목록 저장",
  "keyvalue.networkingSaved": "허용 목록을 업데이트했습니다.",
  "keyvalue.networkingError":
    "허용 목록을 저장하지 못했습니다. 다시 시도하세요.",
  "keyvalue.nameEdit": "Key Value 이름 편집",
  "keyvalue.nameDescription":
    "표시 이름을 변경합니다. Key Value ID와 모든 연결 정보는 그대로 유지됩니다.",
  "keyvalue.nameSuccess": "Key Value 스토어 이름을 {name}(으)로 변경했습니다.",
  "keyvalue.nameError":
    "Key Value 스토어 이름을 변경하지 못했습니다. 다시 시도하세요.",
  "keyvalue.nameConflict":
    "이 워크스페이스에 같은 이름의 Key Value 스토어가 이미 있습니다.",
  "keyvalue.nameInvalid":
    "줄 바꿈이나 제어 문자 없이 100자 이하의 이름을 입력하세요.",
  // --- Sidebar and page headings (w3/m649) ---
  "keyvalue.navInfo": "정보",
  "keyvalue.navLogs": "로그",
  "keyvalue.navMetrics": "메트릭",
  "keyvalue.logsRangeLabel": "시간 범위",
  "keyvalue.logsLoading": "로그를 불러오는 중…",
  "keyvalue.logsEmptyTitle": "로그 줄이 없습니다",
  "keyvalue.logsEmptyBody":
    "이 시간 범위에는 로그 줄이 없습니다. Valkey는 키 공간 이벤트, 느린 쿼리, 시작 메시지를 로그로 남깁니다.",
  "keyvalue.fieldNameDescription": "Key Value 인스턴스의 고유한 이름입니다.",
  "keyvalue.fieldPlanDescription":
    "인스턴스의 사용 가능한 RAM과 연결 수 한도를 정합니다.",
  "keyvalue.connectInternalTitle": "내부 Redis URL",
  "keyvalue.connectExternalTitle": "외부 Redis URL",
  "keyvalue.connectCliTitle": "Redis CLI 명령",
  "keyvalue.connectExternalPending":
    "외부 접근을 활성화하는 중입니다. 공개적으로 신뢰되는 인증서를 발급하고 있습니다(보통 몇 분 소요). 스토어가 TLS 연결을 받기 시작하면 외부 URL과 CLI 명령으로 연결할 수 있으며, 그때까지는 내부 URL로 서비스에서만 접근할 수 있습니다. 연결을 다시 열면 새로 고쳐집니다.",
};

export default koKeyValue;
