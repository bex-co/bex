const koCapabilities: Record<string, string> = {
  "capabilities.reasonCanCreate":
    "현재 역할로는 이 변경을 할 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
  "capabilities.reasonCanOperate":
    "현재 역할로는 이 서비스를 볼 수만 있습니다. 변경하려면 워크스페이스 관리자에게 문의하세요.",
  "capabilities.reasonCanViewSensitive":
    "현재 역할로는 시크릿 값을 표시할 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
  "capabilities.reasonCanManageBilling":
    "현재 역할로는 결제를 관리할 수 없습니다. 워크스페이스 관리자 또는 결제 멤버에게 문의하세요.",
  "capabilities.reasonCanViewBilling":
    "현재 역할로는 결제 세부 정보를 볼 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
  "capabilities.reasonCanViewActivity":
    "현재 역할로는 서비스 이벤트, 배포, 메트릭을 볼 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
  "capabilities.reasonCanViewLogs":
    "현재 역할로는 로그를 볼 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
  "capabilities.roleDeniedTitle": "현재 역할로는 사용할 수 없습니다",
  "capabilities.reasonCanManage":
    "현재 역할로는 멤버를 관리할 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
  "capabilities.actionDenied":
    "현재 역할로는 이 작업을 수행할 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
  "capabilities.actionAdminOnly": "이 작업은 관리자만 할 수 있습니다.",
  "capabilities.actionPrimaryOnly":
    "이 작업은 기본 데이터베이스에 적용되며 읽기 복제본에는 적용되지 않습니다.",
  "capabilities.actionUnavailable":
    "서버가 지금 이 작업을 확인하지 못했습니다. 다시 시도하세요.",
  "capabilities.actionChecking": "이 작업을 수행할 수 있는지 확인하는 중…",
  "capabilities.blockedProtectedConfirmation":
    "보호된 리소스이므로 이 작업을 실행하려면 추가 확인이 필요합니다.",
  "capabilities.blockedSuspended":
    "서비스가 일시 중지된 동안에는 사용할 수 없습니다. 먼저 재개하세요.",
  "capabilities.blockedNotSuspended":
    "이 리소스는 이미 실행 중이므로 재개할 항목이 없습니다.",
  "capabilities.blockedNoActiveDeploy":
    "지금 취소할 진행 중인 배포가 없습니다.",
  "capabilities.blockedNoActiveRun": "지금 취소할 진행 중인 실행이 없습니다.",
  "capabilities.blockedNoEligibleRollbackTarget":
    "롤백 대상으로 사용할 수 있는 이전 배포가 없습니다.",
  "capabilities.blockedBillingBlocked":
    "이 작업을 실행하려면 먼저 결제 문제를 확인해야 합니다. 결제에서 해결하세요.",
  "capabilities.blockedExpired":
    "무료 플랜이 만료되어 이 리소스는 일시 중단된 상태로 유지됩니다. 다시 시작하려면 유료 플랜으로 업그레이드하세요.",
  "capabilities.blockedRecoveryFailed":
    "이 데이터베이스의 복구가 실패했으므로 삭제할 때까지 이 상태로 유지됩니다. 삭제하고 새 복구를 시작하세요.",
  "capabilities.blockedFreeHoursExhausted":
    "이번 달 무료 인스턴스 시간을 모두 사용했으므로 이 서비스는 일시 중단된 상태로 유지됩니다. 무료 서비스는 다음 달에 재개되며, 지금 실행하려면 유료 플랜으로 업그레이드하세요.",
  "capabilities.blockedBandwidthExhausted":
    "이번 달 플랜에 포함된 대역폭을 모두 사용했으므로 이 서비스는 일시 중단된 상태로 유지됩니다. 서비스는 다음 달에 재개되며, 지금 실행하려면 결제 수단을 추가하세요.",
  "capabilities.blockedHighEgress":
    "이 무료 웹 서비스가 공용 인터넷으로 비정상적으로 많은 트래픽을 보냈으므로 일시 중단된 상태로 유지됩니다. 실행하려면 컴퓨팅 플랜을 업그레이드하세요.",
  "capabilities.blockedPaidPlanRequired":
    "셸에 접근하려면 유료 컴퓨트 플랜이 필요합니다. 무료 서비스에서는 SSH와 셸을 사용할 수 없습니다.",
  "capabilities.blockedScalePlanRequired":
    "웹 서비스와 정적 사이트의 인바운드 IP 규칙에는 Scale 플랜 이상이 필요합니다.",
  "capabilities.blockedNoRunningInstance":
    "이 서비스에는 아직 라이브 상태인 배포가 없습니다. 먼저 배포하거나, 진행 중인 배포가 라이브 상태가 될 때까지 기다리세요.",
  "capabilities.blockedNoSuccessfulBuild":
    "아직 성공한 빌드가 감지되지 않았습니다. 첫 번째 배포가 라이브 상태가 될 때까지 기다리세요.",
  "capabilities.blockedBuildSourceNotBuilt":
    "이 서비스의 빌드 소스가 아직 빌드되지 않았습니다. 먼저 빌드하세요.",
  "capabilities.blockedDiskAttached":
    "이 서비스에는 이미 디스크가 있습니다. 서비스에는 디스크를 하나만 연결할 수 있습니다.",
  "capabilities.blockedMultipleInstances":
    "영구 디스크가 연결된 서비스는 단일 인스턴스만 실행할 수 있습니다. 디스크를 추가하기 전에 인스턴스를 1개로 줄이세요.",
  "capabilities.blockedAutoscalingEnabled":
    "영구 디스크가 연결된 서비스에서는 자동 확장을 사용할 수 없습니다. 디스크를 추가하기 전에 자동 확장을 비활성화하세요.",
  "capabilities.blockedDiskRestoreInProgress":
    "이 디스크에 이미 스냅샷을 복원하고 있습니다. 복원이 끝날 때까지 기다리세요.",
  "capabilities.blockedUnavailable":
    "서버가 지금 이 작업을 확인하지 못했습니다. 다시 시도하세요.",
  "capabilities.blockedGeneric":
    "서버가 지금 이 작업을 허용하지 않습니다. 다시 시도하세요.",
  "capabilities.grantUnavailable":
    "권한을 새로 고치지 못했습니다. 다시 시도하세요. 역할이 변경된 것은 아닙니다.",
  "capabilities.grantStale": "이 작업을 실행하려면 권한을 새로 고쳐야 합니다.",
};

export default koCapabilities;
