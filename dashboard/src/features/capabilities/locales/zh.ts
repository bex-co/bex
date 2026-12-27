const zhCapabilities: Record<string, string> = {
  "capabilities.reasonCanCreate":
    "你的角色无法进行此更改。请联系工作区管理员。",
  "capabilities.reasonCanOperate":
    "你的角色只能查看此服务。请联系工作区管理员进行更改。",
  "capabilities.reasonCanViewSensitive":
    "你的角色无法查看机密值。请联系工作区管理员。",
  "capabilities.reasonCanManageBilling":
    "你的角色无法管理账单。请联系工作区管理员或账单成员。",
  "capabilities.reasonCanViewBilling":
    "你的角色无法查看账单详情。请联系工作区管理员。",
  "capabilities.reasonCanViewActivity":
    "你的角色无法查看服务事件、部署或指标。请联系工作区管理员。",
  "capabilities.reasonCanViewLogs":
    "你的角色无法查看日志。请联系工作区管理员。",
  "capabilities.roleDeniedTitle": "你的角色无法使用此功能",
  "capabilities.reasonCanManage": "你的角色无法管理成员。请联系工作区管理员。",
  "capabilities.actionDenied": "你的角色无法执行此操作。请联系工作区管理员。",
  "capabilities.actionAdminOnly": "此操作仅限管理员执行。",
  "capabilities.actionPrimaryOnly":
    "此操作仅适用于主数据库，不适用于只读副本。",
  "capabilities.actionUnavailable": "服务器暂时无法确认此操作。请稍后重试。",
  "capabilities.actionChecking": "正在检查你是否可以执行此操作…",
  "capabilities.blockedProtectedConfirmation":
    "此受保护资源需要额外确认后才能执行此操作。",
  "capabilities.blockedSuspended": "服务已暂停，无法执行此操作。请先恢复服务。",
  "capabilities.blockedNotSuspended": "该资源正在运行中，无需恢复。",
  "capabilities.blockedNoActiveDeploy": "当前没有可取消的部署。",
  "capabilities.blockedNoActiveRun": "当前没有可取消的运行。",
  "capabilities.blockedNoEligibleRollbackTarget":
    "没有符合条件的早期部署可作为回滚目标。",
  "capabilities.blockedBillingBlocked":
    "账单需要处理后方可执行此操作。请前往账单页面解决。",
  "capabilities.blockedExpired":
    "免费套餐已过期，因此该资源保持暂停状态。请升级到付费套餐以恢复它。",
  "capabilities.blockedRecoveryFailed":
    "该数据库的恢复失败，因此在删除前一直保持此状态。请删除它并开始一次新的恢复。",
  "capabilities.blockedFreeHoursExhausted":
    "此工作区已用完本月免费实例时长，因此该服务保持暂停状态。免费服务将于下月恢复，或升级到付费套餐以立即运行。",
  "capabilities.blockedBandwidthExhausted":
    "此工作区已用完本月套餐包含的带宽，因此该服务保持暂停状态。服务将于下月恢复，或添加付款方式以立即运行。",
  "capabilities.blockedHighEgress":
    "此免费 Web 服务向公共互联网发送了异常大量的流量，因此保持暂停状态。升级其计算套餐即可运行。",
  "capabilities.blockedPaidPlanRequired":
    "Shell 访问需要付费计算套餐。免费服务没有 SSH 或 Shell。",
  "capabilities.blockedScalePlanRequired":
    "Web 服务和静态网站的入站 IP 规则需要 Scale 或更高套餐。",
  "capabilities.blockedNoRunningInstance":
    "该服务尚无已上线的部署。请先部署，或等待进行中的部署上线。",
  "capabilities.blockedNoSuccessfulBuild":
    "尚未检测到成功的构建。请等待首次部署上线。",
  "capabilities.blockedBuildSourceNotBuilt":
    "此服务的构建源尚未构建。请先构建。",
  "capabilities.blockedDiskAttached":
    "此服务已有磁盘。每个服务只能有一个磁盘。",
  "capabilities.blockedMultipleInstances":
    "挂载持久磁盘的服务只能运行单个实例。请先缩容至 1 个实例再添加磁盘。",
  "capabilities.blockedAutoscalingEnabled":
    "挂载持久磁盘的服务不支持自动伸缩。请先关闭自动伸缩再添加磁盘。",
  "capabilities.blockedDiskRestoreInProgress":
    "正在将快照恢复到此磁盘。请等待该恢复完成。",
  "capabilities.blockedUnavailable": "服务器暂时无法确认此操作。请稍后重试。",
  "capabilities.blockedGeneric": "服务器当前不允许此操作。请稍后重试。",
  "capabilities.grantUnavailable": "无法刷新权限。请重试——这不是角色变更。",
  "capabilities.grantStale": "执行此操作前需要刷新权限。",
};

export default zhCapabilities;
