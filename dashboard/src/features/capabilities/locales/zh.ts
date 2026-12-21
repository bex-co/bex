import type { TranslationEntry } from "@/i18n";

const zhCapabilities: Record<string, TranslationEntry> = {
  "capabilities.reasonCanCreate": {
    message: "你的角色无法进行此更改。请联系工作区管理员。",
    description:
      "Tooltip/hint on a create-gated service, environment, or datastore control for a member without can_create",
  },
  "capabilities.reasonCanOperate": {
    message: "你的角色只能查看此服务。请联系工作区管理员进行更改。",
    description:
      "Tooltip/hint on an operate-gated lifecycle control (e.g. a service restart) for a viewer without can_operate",
  },
  "capabilities.reasonCanViewSensitive": {
    message: "你的角色无法查看机密值。请联系工作区管理员。",
    description:
      "Tooltip on a reveal control (connection string, env value) for a member without can_view_sensitive",
  },
  "capabilities.reasonCanManageBilling": {
    message: "你的角色无法管理账单。请联系工作区管理员或账单成员。",
    description:
      "Tooltip on a billing control for a member without can_manage_billing",
  },
  "capabilities.reasonCanViewBilling": {
    message: "你的角色无法查看账单详情。请联系工作区管理员。",
    description:
      "Why a member without can_view_billing (a Contributor or a Viewer, as on Render) sees no billing page, nav entry or figures",
  },
  "capabilities.reasonCanViewActivity": {
    message: "你的角色无法查看服务事件、部署或指标。请联系工作区管理员。",
    description:
      "Why a member without can_view_activity (a Billing member, as on Render) sees no service events, deploys or metrics: the reason on those pages and panels, whose nav entries are hidden",
  },
  "capabilities.reasonCanViewLogs": {
    message: "你的角色无法查看日志。请联系工作区管理员。",
    description:
      "Why a member without can_view_logs (a Viewer or a Billing member, as on Render) sees no logs: the reason on the Logs pages and panels, whose nav entries are hidden",
  },
  "capabilities.roleDeniedTitle": {
    message: "你的角色无法使用此功能",
    description:
      "Title above the role's reason (capabilities.reasonCanViewActivity or capabilities.reasonCanViewLogs) where a page or panel of service events, deploys, metrics or logs would be",
  },
  "capabilities.reasonCanManage": {
    message: "你的角色无法管理成员。请联系工作区管理员。",
    description:
      "Tooltip on a member-management control for a member without can_manage",
  },
  "capabilities.actionDenied": {
    message: "你的角色无法执行此操作。请联系工作区管理员。",
    description:
      "Tooltip on a service/deploy action refused by the server action decision",
  },
  "capabilities.actionAdminOnly": {
    message: "此操作仅限管理员执行。",
    description:
      "Tooltip on an action refused to a non-admin in a protected environment: Suspend or Resume, per resource and in bulk (Render's copy, w4/m578); a datastore's connection-info reveal and IP rules, and an environment group's variables, secret files, links and Delete (w4/m594)",
  },
  "capabilities.actionPrimaryOnly": {
    message: "此操作仅适用于主数据库，不适用于只读副本。",
    description:
      "Tooltip on a read replica row's Suspend, Resume, Delete, credentials or IP-rules action: the verb applies to the primary Postgres only (primary_only, POSTGRES_REPLICA_PRIMARY_ONLY)",
  },
  "capabilities.actionUnavailable": {
    message: "服务器暂时无法确认此操作。请稍后重试。",
    description:
      "Tooltip when an action projection is unavailable or returned an unknown outcome",
  },
  "capabilities.actionChecking": {
    message: "正在检查你是否可以执行此操作…",
    description:
      "Tooltip while a service/deploy action decision is still loading",
  },
  "capabilities.blockedProtectedConfirmation": {
    message: "此受保护资源需要额外确认后才能执行此操作。",
    description: "Blocked reason for protected_confirmation_required",
  },
  "capabilities.blockedSuspended": {
    message: "服务已暂停，无法执行此操作。请先恢复服务。",
    description: "Blocked reason for suspended precondition",
  },
  "capabilities.blockedNotSuspended": {
    message: "该资源正在运行中，无需恢复。",
    description: "Blocked reason for not_suspended precondition",
  },
  "capabilities.blockedNoActiveDeploy": {
    message: "当前没有可取消的部署。",
    description: "Blocked reason for no_active_deploy",
  },
  "capabilities.blockedNoActiveRun": {
    message: "当前没有可取消的运行。",
    description: "Blocked reason for no_active_run",
  },
  "capabilities.blockedNoEligibleRollbackTarget": {
    message: "没有符合条件的早期部署可作为回滚目标。",
    description: "Blocked reason for no_eligible_rollback_target",
  },
  "capabilities.blockedBillingBlocked": {
    message: "账单需要处理后方可执行此操作。请前往账单页面解决。",
    description: "Blocked reason for billing_blocked",
  },
  "capabilities.blockedExpired": {
    message:
      "免费套餐已过期，因此该资源保持暂停状态。请升级到付费套餐以恢复它。",
    description: "Blocked reason for expired precondition",
  },
  "capabilities.blockedRecoveryFailed": {
    message:
      "该数据库的恢复失败，因此在删除前一直保持此状态。请删除它并开始一次新的恢复。",
    description: "Blocked reason for recovery_failed precondition",
  },
  "capabilities.blockedFreeHoursExhausted": {
    message:
      "此工作区已用完本月免费实例时长，因此该服务保持暂停状态。免费服务将于下月恢复，或升级到付费套餐以立即运行。",
    description: "Blocked reason for free_hours_exhausted precondition",
  },
  "capabilities.blockedBandwidthExhausted": {
    message:
      "此工作区已用完本月套餐包含的带宽，因此该服务保持暂停状态。服务将于下月恢复，或添加付款方式以立即运行。",
    description: "Blocked reason for bandwidth_exhausted precondition",
  },
  "capabilities.blockedHighEgress": {
    message:
      "此免费 Web 服务向公共互联网发送了异常大量的流量，因此保持暂停状态。升级其计算套餐即可运行。",
    description: "Blocked reason for high_egress precondition",
  },
  "capabilities.blockedPaidPlanRequired": {
    message: "Shell 访问需要付费计算套餐。免费服务没有 SSH 或 Shell。",
    description: "Blocked reason for paid_plan_required precondition",
  },
  "capabilities.blockedNoRunningInstance": {
    message: "该服务尚无正在运行的实例。请等待当前部署上线。",
    description: "Blocked reason for no_running_instance precondition",
  },
  "capabilities.blockedNoSuccessfulBuild": {
    message: "尚未检测到成功的构建。请等待首次部署上线。",
    description: "Blocked reason for no_successful_build precondition",
  },
  "capabilities.blockedUnavailable": {
    message: "服务器暂时无法确认此操作。请稍后重试。",
    description: "Blocked reason for unavailable precondition",
  },
  "capabilities.blockedGeneric": {
    message: "服务器当前不允许此操作。请稍后重试。",
    description: "Fallback blocked reason",
  },
  "capabilities.grantUnavailable": {
    message: "无法刷新权限。请重试——这不是角色变更。",
    description:
      "Recovery copy when a capability grant check fails or is stale (m144)",
  },
  "capabilities.grantStale": {
    message: "执行此操作前需要刷新权限。",
    description:
      "Copy when a capability answer is older than the freshness bound",
  },
};

export default zhCapabilities;
