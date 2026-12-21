import type { TranslationEntry } from "@/i18n";

const koCapabilities: Record<string, TranslationEntry> = {
  "capabilities.reasonCanCreate": {
    message:
      "현재 역할로는 이 변경을 할 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
    description:
      "Tooltip/hint on a create-gated service, environment, or datastore control for a member without can_create",
  },
  "capabilities.reasonCanOperate": {
    message:
      "현재 역할로는 이 서비스를 볼 수만 있습니다. 변경하려면 워크스페이스 관리자에게 문의하세요.",
    description:
      "Tooltip/hint on an operate-gated lifecycle control (e.g. a service restart) for a viewer without can_operate",
  },
  "capabilities.reasonCanViewSensitive": {
    message:
      "현재 역할로는 시크릿 값을 표시할 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
    description:
      "Tooltip on a reveal control (connection string, env value) for a member without can_view_sensitive",
  },
  "capabilities.reasonCanManageBilling": {
    message:
      "현재 역할로는 결제를 관리할 수 없습니다. 워크스페이스 관리자 또는 결제 멤버에게 문의하세요.",
    description:
      "Tooltip on a billing control for a member without can_manage_billing",
  },
  "capabilities.reasonCanViewBilling": {
    message:
      "현재 역할로는 결제 세부 정보를 볼 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
    description:
      "Why a member without can_view_billing (a Contributor or a Viewer, as on Render) sees no billing page, nav entry or figures",
  },
  "capabilities.reasonCanViewActivity": {
    message:
      "현재 역할로는 서비스 이벤트, 배포, 메트릭을 볼 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
    description:
      "Why a member without can_view_activity (a Billing member, as on Render) sees no service events, deploys or metrics: the reason on those pages and panels, whose nav entries are hidden",
  },
  "capabilities.reasonCanViewLogs": {
    message:
      "현재 역할로는 로그를 볼 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
    description:
      "Why a member without can_view_logs (a Viewer or a Billing member, as on Render) sees no logs: the reason on the Logs pages and panels, whose nav entries are hidden",
  },
  "capabilities.roleDeniedTitle": {
    message: "현재 역할로는 사용할 수 없습니다",
    description:
      "Title above the role's reason (capabilities.reasonCanViewActivity or capabilities.reasonCanViewLogs) where a page or panel of service events, deploys, metrics or logs would be",
  },
  "capabilities.reasonCanManage": {
    message:
      "현재 역할로는 멤버를 관리할 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
    description:
      "Tooltip on a member-management control for a member without can_manage",
  },
  "capabilities.actionDenied": {
    message:
      "현재 역할로는 이 작업을 수행할 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
    description:
      "Tooltip on a service/deploy action refused by the server action decision",
  },
  "capabilities.actionAdminOnly": {
    message: "이 작업은 관리자만 할 수 있습니다.",
    description:
      "Tooltip on an action refused to a non-admin in a protected environment: Suspend or Resume, per resource and in bulk (Render's copy, w4/m578); a datastore's connection-info reveal and IP rules, and an environment group's variables, secret files, links and Delete (w4/m594)",
  },
  "capabilities.actionPrimaryOnly": {
    message:
      "이 작업은 기본 데이터베이스에 적용되며 읽기 복제본에는 적용되지 않습니다.",
    description:
      "Tooltip on a read replica row's Suspend, Resume, Delete, credentials or IP-rules action: the verb applies to the primary Postgres only (primary_only, POSTGRES_REPLICA_PRIMARY_ONLY)",
  },
  "capabilities.actionUnavailable": {
    message: "서버가 지금 이 작업을 확인하지 못했습니다. 다시 시도하세요.",
    description:
      "Tooltip when an action projection is unavailable or returned an unknown outcome",
  },
  "capabilities.actionChecking": {
    message: "이 작업을 수행할 수 있는지 확인하는 중…",
    description:
      "Tooltip while a service/deploy action decision is still loading",
  },
  "capabilities.blockedProtectedConfirmation": {
    message: "보호된 리소스이므로 이 작업을 실행하려면 추가 확인이 필요합니다.",
    description: "Blocked reason for protected_confirmation_required",
  },
  "capabilities.blockedSuspended": {
    message:
      "서비스가 일시 중지된 동안에는 사용할 수 없습니다. 먼저 재개하세요.",
    description: "Blocked reason for suspended precondition",
  },
  "capabilities.blockedNotSuspended": {
    message: "이 리소스는 이미 실행 중이므로 재개할 항목이 없습니다.",
    description: "Blocked reason for not_suspended precondition",
  },
  "capabilities.blockedNoActiveDeploy": {
    message: "지금 취소할 진행 중인 배포가 없습니다.",
    description: "Blocked reason for no_active_deploy",
  },
  "capabilities.blockedNoActiveRun": {
    message: "지금 취소할 진행 중인 실행이 없습니다.",
    description: "Blocked reason for no_active_run",
  },
  "capabilities.blockedNoEligibleRollbackTarget": {
    message: "롤백 대상으로 사용할 수 있는 이전 배포가 없습니다.",
    description: "Blocked reason for no_eligible_rollback_target",
  },
  "capabilities.blockedBillingBlocked": {
    message:
      "이 작업을 실행하려면 먼저 결제 문제를 확인해야 합니다. 결제에서 해결하세요.",
    description: "Blocked reason for billing_blocked",
  },
  "capabilities.blockedExpired": {
    message:
      "무료 플랜이 만료되어 이 리소스는 일시 중단된 상태로 유지됩니다. 다시 시작하려면 유료 플랜으로 업그레이드하세요.",
    description: "Blocked reason for expired precondition",
  },
  "capabilities.blockedRecoveryFailed": {
    message:
      "이 데이터베이스의 복구가 실패했으므로 삭제할 때까지 이 상태로 유지됩니다. 삭제하고 새 복구를 시작하세요.",
    description: "Blocked reason for recovery_failed precondition",
  },
  "capabilities.blockedFreeHoursExhausted": {
    message:
      "이번 달 무료 인스턴스 시간을 모두 사용했으므로 이 서비스는 일시 중단된 상태로 유지됩니다. 무료 서비스는 다음 달에 재개되며, 지금 실행하려면 유료 플랜으로 업그레이드하세요.",
    description: "Blocked reason for free_hours_exhausted precondition",
  },
  "capabilities.blockedBandwidthExhausted": {
    message:
      "이번 달 플랜에 포함된 대역폭을 모두 사용했으므로 이 서비스는 일시 중단된 상태로 유지됩니다. 서비스는 다음 달에 재개되며, 지금 실행하려면 결제 수단을 추가하세요.",
    description: "Blocked reason for bandwidth_exhausted precondition",
  },
  "capabilities.blockedHighEgress": {
    message:
      "이 무료 웹 서비스가 공용 인터넷으로 비정상적으로 많은 트래픽을 보냈으므로 일시 중단된 상태로 유지됩니다. 실행하려면 컴퓨팅 플랜을 업그레이드하세요.",
    description: "Blocked reason for high_egress precondition",
  },
  "capabilities.blockedPaidPlanRequired": {
    message:
      "셸에 접근하려면 유료 컴퓨트 플랜이 필요합니다. 무료 서비스에서는 SSH와 셸을 사용할 수 없습니다.",
    description: "Blocked reason for paid_plan_required precondition",
  },
  "capabilities.blockedNoRunningInstance": {
    message:
      "이 서비스에는 아직 실행 중인 인스턴스가 없습니다. 현재 배포가 라이브 상태가 될 때까지 기다리세요.",
    description: "Blocked reason for no_running_instance precondition",
  },
  "capabilities.blockedNoSuccessfulBuild": {
    message:
      "아직 성공한 빌드가 감지되지 않았습니다. 첫 번째 배포가 라이브 상태가 될 때까지 기다리세요.",
    description: "Blocked reason for no_successful_build precondition",
  },
  "capabilities.blockedUnavailable": {
    message: "서버가 지금 이 작업을 확인하지 못했습니다. 다시 시도하세요.",
    description: "Blocked reason for unavailable precondition",
  },
  "capabilities.blockedGeneric": {
    message: "서버가 지금 이 작업을 허용하지 않습니다. 다시 시도하세요.",
    description: "Fallback blocked reason",
  },
  "capabilities.grantUnavailable": {
    message:
      "권한을 새로 고치지 못했습니다. 다시 시도하세요. 역할이 변경된 것은 아닙니다.",
    description:
      "Recovery copy when a capability grant check fails or is stale (m144)",
  },
  "capabilities.grantStale": {
    message: "이 작업을 실행하려면 권한을 새로 고쳐야 합니다.",
    description:
      "Copy when a capability answer is older than the freshness bound",
  },
};

export default koCapabilities;
