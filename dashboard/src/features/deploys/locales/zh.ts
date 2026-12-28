const zhDeploys: Record<string, string> = {
  "deploys.statusCreated": "已开始",
  "deploys.statusQueued": "排队中",
  "deploys.statusBuildInProgress": "构建中",
  "deploys.statusBuildFailed": "构建失败",
  "deploys.statusPreDeployInProgress": "预部署",
  "deploys.statusPreDeployFailed": "预部署失败",
  "deploys.statusUpdateInProgress": "进行中",
  "deploys.statusUpdateFailed": "失败",
  "deploys.statusLive": "已上线",
  "deploys.statusCanceled": "已取消",
  "deploys.statusDeactivated": "部署成功",
  "deploys.statusDeployFailed": "部署失败",
  "deploys.listCanceledWhenStarted": "{deploy} 开始时已取消",
  "deploys.listCanceledWhenNewerStarted": "较新的部署开始时已取消",
  "deploys.statusUnknown": "未知",
  "deploys.imageDigestCopy": "复制镜像摘要",
  "deploys.imageDigestCopied": "已复制镜像摘要",
  "deploys.imageDigestCopyError": "无法复制到剪贴板",
  "deploys.duration": "耗时",
  "deploys.factStatus": "状态",
  "deploys.factDeployed": "部署时间",
  "deploys.factSource": "来源",
  "deploys.factScaling": "伸缩",
  "deploys.scalingInstances_other": "{total} 个实例中的 {deployed} 个",
  "deploys.factPreDeploy": "预部署",
  "deploys.factImage": "镜像",
  "deploys.preDeployRunning": "运行中",
  "deploys.preDeploySucceeded": "成功",
  "deploys.preDeployFailed": "失败",
  "deploys.preDeployCanceled": "已取消",
  "deploys.idLabel": "部署 ID",
  "deploys.idCopyFailed": "无法复制部署 ID",
  "deploys.loadErrorTitle": "无法加载此部署",
  "deploys.loadErrorBody": "暂时无法读取此部署。部署本身不受影响。",
  "deploys.durationActive": "进行中",
  "deploys.deployedAt": "{timestamp}部署",
  "deploys.createdAt": "{timestamp}创建",
  "deploys.canceledAt": "{timestamp}取消",
  "deploys.failedAt": "{timestamp}失败",
  "deploys.listTriggeredBy": "由 {user} 触发",
  "deploys.listTriggeredByYou": "由你触发",
  "deploys.notYet": "—",
  "deploys.triggerCreate": "首次部署",
  "deploys.triggerApi": "API 部署",
  "deploys.triggerManual": "手动部署",
  "deploys.triggerRollback": "回滚至 {deployId}",
  "deploys.triggerManualBy": "通过控制台手动部署",
  "deploys.triggerManualByYou": "由你通过控制台手动部署",
  "deploys.triggerApiBy": "通过 API 部署",
  "deploys.triggerApiByYou": "由你通过 API 部署",
  "deploys.triggerRollbackBy": "通过控制台回滚",
  "deploys.triggerRollbackByYou": "由你通过控制台回滚",
  "deploys.triggerApiViaClientBy": "通过 {client} 部署",
  "deploys.triggerApiViaClientByYou": "由你通过 {client} 部署",
  "deploys.triggerRollbackApiBy": "通过 API 回滚",
  "deploys.triggerRollbackApiByYou": "由你通过 API 回滚",
  "deploys.triggerRollbackViaClientBy": "通过 {client} 回滚",
  "deploys.triggerRollbackViaClientByYou": "由你通过 {client} 回滚",
  "deploys.triggerConfigChangeBy": "环境已更新",
  "deploys.triggerConfigChangeByYou": "由你更新了环境",
  "deploys.triggerDeployHook": "部署钩子",
  "deploys.triggerBlueprint": "蓝图同步",
  "deploys.triggerNewCommit": "新提交",
  "deploys.triggerConfigChange": "配置变更",
  "deploys.triggerSettingsChange": "设置变更",
  "deploys.triggerRestart": "重启",
  "deploys.triggerServiceResumed": "服务已恢复",
  "deploys.triggerDeployedByRender": "平台重建",
  "deploys.logTypeFilter": "日志类型",
  "deploys.logTypeAll": "全部日志",
  "deploys.logTypeApp": "应用日志",
  "deploys.logTypeBuild": "构建日志",
  "deploys.buildLogsStoreUnavailable": "历史构建日志不可用",
  "deploys.buildLogsStoreUnavailableBody":
    "此控制台尚未连接持久日志存储。该部署的应用日志仍可能显示在这里。",
  "deploys.detailRefreshError": "无法刷新此部署。正在显示上次加载的详情。",
  "deploys.logStepEndMissing":
    "该部署在预部署步骤结束前已取消，且未记录该步骤的完成时间，因此其之后的输出可能不在此时间范围内。请在日志选项中选择更大的范围查看。",
  "deploys.logStepEndUnavailable":
    "无法确认该部署的预部署步骤何时结束，因此之后的步骤输出可能不在此时间范围内。请重试，或在日志选项中选择更大的范围。",
  "deploys.timelineTitle": "状态时间线",
  "deploys.timelineCreated": "已创建部署",
  "deploys.timelineStarted": "部署已开始",
  "deploys.timelineInProgress": "部署进行中",
  "deploys.timelineLive": "部署已上线",
  "deploys.timelineFailed": "部署失败",
  "deploys.timelineCanceled": "部署已取消",
  "deploys.timelineDeactivated": "部署成功",
  "deploys.timelineEventsUnavailable": "服务事件不可用；仅显示部署时间戳。",
  "deploys.deploysManualTitle": "仅支持手动部署",
  "deploys.deploysManualBody":
    "bex 收不到此仓库的推送，推送不会部署此服务。请手动部署或使用部署钩子，也可以通过 GitHub 应用连接此仓库。",
  "deploys.deploysManualBodyCron":
    "bex 收不到此仓库的推送，推送不会部署此定时任务。请使用“手动构建”进行部署，也可以通过 GitHub 应用连接此仓库。",
  "deploys.columnDeploy": "部署",
  "deploys.columnTrigger": "触发方式",
  "deploys.columnDuration": "耗时",
  "deploys.columnActions": "操作",
  "deploys.listEmpty": "暂无部署。",
  "deploys.listEmptyFiltered": "没有符合所选状态的部署。",
  "deploys.listStatusFilterLabel": "按状态筛选",
  "deploys.listStatusAll": "全部状态",
  "deploys.listSearchPlaceholder": "搜索部署和提交",
  "deploys.listSearchLabel": "搜索已加载的部署和提交",
  "deploys.manualBuild": "手动构建",
  "deploys.listClearSearch": "清除搜索",
  "deploys.listMatchCount": "已加载 {total} 条，匹配 {matched} 条",
  "deploys.listLoadErrorTitle": "无法加载部署记录",
  "deploys.listLoadErrorBody": "你的部署不受影响。请检查网络连接后重试。",
  "deploys.listEmptySearch": "已加载的部署中没有匹配项。",
  "deploys.listCount_other": "{count} 个部署",
  "deploys.listCountLoaded_other": "已加载 {count} 个部署",
  "deploys.listLoadMore": "加载更多",
  "deploys.listLoadMoreError": "无法加载更早的部署记录。",
  "deploys.logRangeLabel": "时间范围",
  "deploys.logRangeDeploy": "部署时间窗",
  "deploys.logRangeLast15m": "最近 15 分钟",
  "deploys.logRangeLast1h": "最近 1 小时",
  "deploys.logRangeLast6h": "最近 6 小时",
  "deploys.logRangeLast24h": "最近 24 小时",
  "deploys.logRangeLast7d": "最近 7 天",
  "deploys.logWrap": "自动换行",
  "deploys.logTimestamps": "显示时间戳",
  "deploys.reason.http_port_waiting": "正在等待容器启动，然后检测其 HTTP 端口",
  "deploys.reason.http_port_detecting": "正在检测容器的 HTTP 端口",
  "deploys.reason.http_port_limit":
    "检测到的 HTTP 端口超出了服务 75 个端口的上限；请显式设置 PORT",
  "deploys.reason.http_port_detected":
    "已在端口 {port} 上检测到 HTTP，将通过该端口提供服务",
  "deploys.reason.http_port_not_answering":
    "端口 {port} 已接受连接，但尚未响应 HTTP；容器启动期间将继续扫描",
  "deploys.reason.http_port_none_yet":
    "还没有端口响应 HTTP；容器启动期间将继续扫描",
  "deploys.reason.http_port_fallback":
    "没有端口响应 HTTP；改用后备端口 {port}。如果 HTTP 监听器绑定在其他端口，请设置 PORT",
  "deploys.reason.http_port_localhost_only":
    "在 0.0.0.0 上未检测到开放端口，但 localhost 上有开放端口（{ports}）；请将服务器绑定到 0.0.0.0。容器启动期间继续扫描",
  "deploys.reason.http_port_none_http":
    "0.0.0.0 上有开放端口（{ports}），但都还没有响应 HTTP；容器启动期间继续扫描。如果服务不需要接收公网 HTTP 流量，请改为创建私有服务",
  "deploys.reason.image_not_found":
    "在镜像仓库中找不到镜像 {image}：仓库或标签不存在。请检查镜像 URL 和标签，或部署一个存在的镜像摘要",
  "deploys.reason.image_credential_refused":
    "{host} 拒绝了此服务用于镜像 {image} 的镜像仓库凭据（HTTP {status}）。请检查凭据的用户名和令牌，或从此服务移除该凭据以匿名拉取公开镜像",
  "deploys.reason.image_access_refused":
    "镜像仓库拒绝访问镜像 {image}。如果镜像是私有的，请为此服务添加 {host} 的镜像仓库凭据",
  "deploys.reason.image_source_credential_refused":
    "{host} 拒绝了此服务的构建源用于镜像 {image} 的镜像仓库凭据（HTTP {status}）。请检查凭据的用户名和令牌，或从构建源移除该凭据以匿名拉取公开镜像",
  "deploys.reason.image_source_access_refused":
    "镜像仓库拒绝访问镜像 {image}。如果镜像是私有的，请为此服务的构建源添加 {host} 的镜像仓库凭据",
  "deploys.reason.image_read_refused":
    "镜像仓库拒绝读取镜像 {image}（HTTP {status}）。请检查镜像 URL 和标签",
  "deploys.reason.image_registry_unreachable":
    "镜像仓库 {host} 在 {minutes} 分钟内未响应镜像 {image} 的读取。请稍候重新部署，或查看镜像仓库服务商的状态页面",
  "deploys.reason.image_registry_unavailable":
    "镜像仓库 {host} 不可用，无法提供镜像 {image}。请稍候重新部署，或查看镜像仓库服务商的状态页面",
  "deploys.reason.image_registry_rate_limited":
    "镜像仓库 {host} 因速率限制拒绝了镜像 {image} 的拉取（HTTP 429）。请等待速率限制重置，使用速率限制更高的账号的镜像仓库凭据，或将镜像镜像到其他镜像仓库",
  "deploys.reason.image_pull_internal_retrying":
    "由于内部系统错误，无法拉取镜像 {image}；这不是你的代码或设置的问题。系统会重试拉取",
  "deploys.reason.image_pull_internal_failed":
    "由于内部系统错误，无法拉取镜像 {image}；这不是你的代码或设置的问题。请重新部署以重试",
  "deploys.reason.image_too_large":
    "镜像 {image} 压缩后大小为 {size} GB，超过了镜像压缩大小 10 GB 的上限。请减小镜像大小（例如使用多阶段构建或更小的基础镜像），然后重新部署",
  "deploys.reason.image_platform_unsupported":
    "镜像 {image} 未针对服务运行所用的平台 {platform} 构建。请为该平台构建镜像（例如使用 docker build --platform {platform}），推送后重新部署",
  "deploys.reason.image_unreadable":
    "无法读取镜像 {image}：{cause}。请检查镜像及其镜像仓库，如果镜像已损坏，请重新推送，然后重新部署",
  "deploys.reason.image_user_unknown":
    "镜像 {image} 配置了用户 {user}，但在镜像的 /etc/passwd 或 /etc/group 中找不到该用户。请将 USER 设为数字 uid:gid 或镜像中定义的用户，然后重新部署",
  "deploys.reason.image_unavailable_serving":
    "{cause}。正在运行的实例不受影响，但任何需要重新拉取镜像的操作（例如重启或扩容）都会失败，直到镜像再次可访问",
  "deploys.reason.build_timed_out": "构建未在构建时限内完成；请查看构建日志",
  "deploys.reason.build_out_of_memory":
    "构建代码时内存不足（使用超过 {memory}）。请减少构建使用的内存：将不需要的工作（例如类型检查）移出构建，或使用 NODE_OPTIONS=--max-old-space-size 限制 Node.js 构建的堆大小",
  "deploys.reason.pre_deploy_timed_out":
    "预部署命令未在其时限内完成；请查看预部署日志",
  "deploys.reason.health_timed_out":
    "部署未能在健康检查时限内通过健康检查；请查看服务日志",
  "deploys.reason.startup_out_of_memory":
    "实例在启动期间内存不足（其计算套餐的内存上限为 {memory}；退出码 {code}）— 请减少内存占用或选择更大的计算套餐",
  "deploys.reason.startup_crash_restarting":
    "容器在启动后不久退出，正在反复重启（最后退出码 {code}）— 请在服务日志中查看崩溃输出。{hint}",
  "deploys.reason.startup_crash_stopped":
    "容器在启动后不久退出，其实例已停止（最后退出码 {code}）— 请在服务日志中查看崩溃输出。{hint}",
  "deploys.reason.startup_early_exit_restarting":
    "容器在启动后不久退出，正在反复重启（最后退出码 0）：进程“成功”退出了，但退出得太早。服务需要持续运行，在收到 SIGTERM 之前不能退出；完成工作就结束的任务请使用 Cron 任务。请在服务日志中查看它退出的原因。{hint}",
  "deploys.reason.startup_early_exit_stopped":
    "容器在启动后不久退出，其实例已停止（最后退出码 0）：进程“成功”退出了，但退出得太早。服务需要持续运行，在收到 SIGTERM 之前不能退出；完成工作就结束的任务请使用 Cron 任务。请在服务日志中查看它退出的原因。{hint}",
  "deploys.reason.start_program_missing":
    "容器无法启动：此镜像中不存在启动程序“{program}”。该程序从未运行，因此日志中没有应用输出。请检查 Docker 命令和镜像的入口点（entrypoint）。",
  "deploys.reason.start_program_not_executable":
    "容器无法启动：启动程序“{program}”在此镜像中不可执行。该程序从未运行，因此日志中没有应用输出。请检查 Docker 命令和镜像的入口点（entrypoint）。",
  "deploys.reason.start_program_not_executed":
    "容器无法启动：容器运行时无法执行启动程序“{program}”。该程序从未运行，因此日志中没有应用输出。请检查 Docker 命令和镜像的入口点（entrypoint）。",
  "deploys.reason.start_shell_missing":
    "容器无法启动：此镜像中不存在启动程序“{program}”。该程序从未运行，因此日志中没有应用输出。Docker 命令通过 {program} -c 运行，因此请清除 Docker 命令以使用镜像的默认程序，或使用包含 {program} 的镜像。",
  "deploys.reason.start_shell_not_executable":
    "容器无法启动：启动程序“{program}”在此镜像中不可执行。该程序从未运行，因此日志中没有应用输出。Docker 命令通过 {program} -c 运行，因此请清除 Docker 命令以使用镜像的默认程序，或使用包含 {program} 的镜像。",
  "deploys.reason.start_shell_not_executed":
    "容器无法启动：容器运行时无法执行启动程序“{program}”。该程序从未运行，因此日志中没有应用输出。Docker 命令通过 {program} -c 运行，因此请清除 Docker 命令以使用镜像的默认程序，或使用包含 {program} 的镜像。",
  "deploys.reason.start_environment_too_large":
    "容器无法启动：环境过大，无法启动“{program}”：单个变量最多为 128 KiB，整个环境约为 2 MiB。该程序从未运行，因此日志中没有应用输出。请将较大的值移到机密文件中，或取消关联某个环境组。",
  "deploys.reason.start_could_not_launch":
    "容器无法启动：容器运行时无法运行启动程序。该程序从未运行，因此日志中没有应用输出。请检查 Docker 命令和镜像的入口点（entrypoint）。",
  "deploys.reason.probe_http_waiting":
    "容器正在运行，但其{kind}健康检查尚未成功，发布正在等待：端口 {port} 上的 GET {path}。请确认该路径在服务自身端口上返回 2xx 或 3xx 状态码。{hint}",
  "deploys.reason.probe_http_waiting_restarted":
    "容器正在运行，但其{kind}健康检查尚未成功，发布正在等待：端口 {port} 上的 GET {path}。存活检查已重启容器 {restarts} 次，说明检查确实在失败，而不只是响应慢。请确认该路径在服务自身端口上返回 2xx 或 3xx 状态码。{hint}",
  "deploys.reason.probe_http_failed":
    "容器正在运行，但其{kind}健康检查在发布时限内始终未成功，部署因此失败：端口 {port} 上的 GET {path}。请确认该路径在服务自身端口上返回 2xx 或 3xx 状态码。{hint}",
  "deploys.reason.probe_http_failed_restarted":
    "容器正在运行，但其{kind}健康检查在发布时限内始终未成功，部署因此失败：端口 {port} 上的 GET {path}。存活检查已重启容器 {restarts} 次，说明检查确实在失败，而不只是响应慢。请确认该路径在服务自身端口上返回 2xx 或 3xx 状态码。{hint}",
  "deploys.reason.probe_tcp_waiting":
    "容器正在运行，但其{kind}健康检查尚未成功，发布正在等待：到端口 {port} 的 TCP 连接。未设置健康检查路径，因此这项检查只是一次 TCP 连接，只能确认进程是否在该端口上监听。{hint}",
  "deploys.reason.probe_tcp_waiting_restarted":
    "容器正在运行，但其{kind}健康检查尚未成功，发布正在等待：到端口 {port} 的 TCP 连接。存活检查已重启容器 {restarts} 次，说明检查确实在失败，而不只是响应慢。未设置健康检查路径，因此这项检查只是一次 TCP 连接，只能确认进程是否在该端口上监听。{hint}",
  "deploys.reason.probe_tcp_failed":
    "容器正在运行，但其{kind}健康检查在发布时限内始终未成功，部署因此失败：到端口 {port} 的 TCP 连接。未设置健康检查路径，因此这项检查只是一次 TCP 连接，只能确认进程是否在该端口上监听。{hint}",
  "deploys.reason.probe_tcp_failed_restarted":
    "容器正在运行，但其{kind}健康检查在发布时限内始终未成功，部署因此失败：到端口 {port} 的 TCP 连接。存活检查已重启容器 {restarts} 次，说明检查确实在失败，而不只是响应慢。未设置健康检查路径，因此这项检查只是一次 TCP 连接，只能确认进程是否在该端口上监听。{hint}",
  "deploys.reason.rollout_deadline_exceeded":
    "发布未能在进度时限内进入健康状态",
  "deploys.reason.pre_deploy_window_exceeded":
    "预部署命令未在 {minutes} 分钟的时限内完成；请查看预部署日志",
  "deploys.reason.pre_deploy_out_of_memory":
    "预部署命令内存不足（退出码 {code}）；请查看预部署日志",
  "deploys.reason.pre_deploy_exited":
    "预部署命令以退出码 {code} 退出；请查看预部署日志",
  "deploys.reason.pre_deploy_failed": "预部署命令失败；请查看预部署日志",
  "deploys.reason.pre_deploy_could_not_launch":
    "预部署命令无法启动：容器运行时无法运行其程序；该程序从未运行，因此没有预部署日志",
  "deploys.reason.pre_deploy_program_missing":
    "预部署命令无法启动：此镜像中不存在程序“{program}”；该程序从未运行，因此没有预部署日志",
  "deploys.reason.pre_deploy_program_not_executable":
    "预部署命令无法启动：程序“{program}”在此镜像中不可执行；该程序从未运行，因此没有预部署日志",
  "deploys.reason.pre_deploy_program_not_executed":
    "预部署命令无法启动：容器运行时无法执行“{program}”；该程序从未运行，因此没有预部署日志",
  "deploys.reason.build_never_started": "构建一直未开始：{cause}",
  "deploys.reason.build_abandoned":
    "构建未在构建时限内完成，且无法读取此服务的 App 记录来说明原因",
  "deploys.reason.deploy_abandoned":
    "部署未在其时限内完成，且无法读取此服务的 App 记录来说明原因",
  "deploys.reason.platform_error":
    "由于平台错误，bex 无法应用此次发布；这不是你的代码或设置的问题。请{support}并提供参考编号 {ref}",
  "deploys.reason.canceled_suspended": "已在服务暂停时取消",
  "deploys.reason.superseded_by_newer_release": "已被较新的发布取代",
  "deploys.reason.superseded_by": "已被 {deploy} 取代",
  "deploys.reason.canceled_by_restart":
    "已被重启 {deploy} 取消，该重启保留了正在运行的发布：此部署要应用的内容未被部署",
  "deploys.reason.canceled_along_with": "已随 {deploy} 一同取消",
  "deploys.reason.canceled_along_with_newer": "已随一个较新的部署一同取消",
  "deploys.reason.restart_service_gone": "该服务已不存在",
  "deploys.reason.restart_wait_timed_out":
    "这次重启等待的部署未在 {wait}内完成",
  "deploys.reason.deploy_wait_timed_out": "它所等待的部署未在 {wait}内完成",
  "deploys.reason.probe_other_waiting":
    "容器正在运行，但其{kind}健康检查尚未成功，发布正在等待：已配置的健康检查。请确认该路径在服务自身端口上返回 2xx 或 3xx 状态码。{hint}",
  "deploys.reason.probe_other_waiting_restarted":
    "容器正在运行，但其{kind}健康检查尚未成功，发布正在等待：已配置的健康检查。存活检查已重启容器 {restarts} 次，说明检查确实在失败，而不只是响应慢。请确认该路径在服务自身端口上返回 2xx 或 3xx 状态码。{hint}",
  "deploys.reason.probe_other_failed":
    "容器正在运行，但其{kind}健康检查在发布时限内始终未成功，部署因此失败：已配置的健康检查。请确认该路径在服务自身端口上返回 2xx 或 3xx 状态码。{hint}",
  "deploys.reason.probe_other_failed_restarted":
    "容器正在运行，但其{kind}健康检查在发布时限内始终未成功，部署因此失败：已配置的健康检查。存活检查已重启容器 {restarts} 次，说明检查确实在失败，而不只是响应慢。请确认该路径在服务自身端口上返回 2xx 或 3xx 状态码。{hint}",
  "deploys.reason.probe_open_port_waiting":
    "容器正在运行，但其{kind}健康检查尚未成功，发布正在等待：到实例上任一开放端口的 TCP 连接。未设置健康检查路径，因此这项检查只是一次 TCP 连接，只能确认进程是否至少在一个端口上监听。{hint}",
  "deploys.reason.probe_open_port_waiting_restarted":
    "容器正在运行，但其{kind}健康检查尚未成功，发布正在等待：到实例上任一开放端口的 TCP 连接。存活检查已重启容器 {restarts} 次，说明检查确实在失败，而不只是响应慢。未设置健康检查路径，因此这项检查只是一次 TCP 连接，只能确认进程是否至少在一个端口上监听。{hint}",
  "deploys.reason.probe_open_port_failed":
    "容器正在运行，但其{kind}健康检查在发布时限内始终未成功，部署因此失败：到实例上任一开放端口的 TCP 连接。未设置健康检查路径，因此这项检查只是一次 TCP 连接，只能确认进程是否至少在一个端口上监听。{hint}",
  "deploys.reason.probe_open_port_failed_restarted":
    "容器正在运行，但其{kind}健康检查在发布时限内始终未成功，部署因此失败：到实例上任一开放端口的 TCP 连接。存活检查已重启容器 {restarts} 次，说明检查确实在失败，而不只是响应慢。未设置健康检查路径，因此这项检查只是一次 TCP 连接，只能确认进程是否至少在一个端口上监听。{hint}",
  "deploys.reason.hint_image_default_port":
    "端口 {port} 上没有任何进程接受 TCP 连接；镜像未声明任何 TCP 端口，因此使用的是默认端口。服务器必须绑定到 0.0.0.0，并监听 PORT 环境变量指定的端口（{port}）。",
  "deploys.reason.hint_image_declared_ports":
    "端口 {port} 上没有任何进程接受 TCP 连接，它是从镜像声明的 TCP 端口（{ports}）中选出的主端口。请让服务器在其中一个端口上绑定 0.0.0.0，或把 PORT 环境变量设为它实际监听的端口。",
  "deploys.reason.hint_web_image_declared_ports":
    "端口 {port} 上没有任何进程接受 TCP 连接，它是从镜像声明的 TCP 端口（{ports}）中选出的主端口。服务器必须绑定到 0.0.0.0，并监听 PORT 环境变量指定的端口（{env}）或镜像声明的某个端口。",
  "deploys.reason.hint_env_port_only":
    "端口 {port} 上没有任何进程接受 TCP 连接，该端口由服务的 PORT 环境变量设定；镜像未声明其他 TCP 端口。请让服务器在端口 {port} 上绑定 0.0.0.0，或把 PORT 环境变量设为它实际监听的端口。",
  "deploys.reason.hint_env_port_closed":
    "端口 {port} 上没有任何进程接受 TCP 连接，该端口由服务的 PORT 环境变量设定。请让服务器在端口 {port} 上绑定 0.0.0.0，或把 PORT 环境变量改为它实际监听的端口。",
  "deploys.reason.hint_last_result": "最后一次结果：{result}。",
  "deploys.reason.hint_configured_port_only":
    "端口 {port} 上没有任何进程接受 TCP 连接，该端口是服务配置的端口；镜像未声明其他 TCP 端口。请让服务器在端口 {port} 上绑定 0.0.0.0，或把 PORT 环境变量设为它实际监听的端口。",
  "deploys.reason.hint_env_port_declared":
    "端口 {port} 上没有任何进程接受 TCP 连接，该端口由服务的 PORT 环境变量设定；镜像声明了 TCP 端口（{ports}）。请把 PORT 环境变量改为它实际监听的端口，或删除该变量以使用镜像的端口。",
  "deploys.reason.hint_configured_port_declared":
    "端口 {port} 上没有任何进程接受 TCP 连接，该端口是服务配置的端口；镜像声明了 TCP 端口（{ports}）。请把 PORT 环境变量设为它实际监听的端口。",
  "deploys.reason.hint_background_worker":
    "如果服务不需要在任何端口上接收流量，请改为创建后台工作进程。",
  "deploys.reason.hint_no_http_discovered": "启动探测期间没有端口响应 HTTP。",
  "deploys.reason.hint_listening": "进程正在端口 {port} 上监听。",
  "deploys.reason.hint_listening_adopted":
    "进程正在端口 {port} 上监听，服务现已改用该端口。",
  "deploys.reason.hint_listening_ports":
    "进程正在端口 {ports} 上监听，而不是端口 {port}；请把 PORT 环境变量设为提供 HTTP 服务的那个端口。",
  "deploys.reason.hint_listening_primary":
    "进程正在端口 {port} 上监听，服务现已将其用作主端口。",
  "deploys.reason.hint_no_open_port":
    "实例上未检测到开放端口：服务器必须绑定到 0.0.0.0，并监听 PORT 环境变量指定的端口（{port}）。",
  "deploys.reason.hint_no_open_port_before":
    "实例上未检测到开放端口：服务器必须绑定到 0.0.0.0，并监听 PORT 环境变量指定的端口（{port}）；它之前监听的是端口 {previous}。",
  "deploys.reason.hint_no_open_service_port":
    "实例上未检测到开放端口：服务器必须绑定到 0.0.0.0，并监听服务的端口（{port}）。",
  "deploys.reason.hint_no_open_port_localhost":
    "在 0.0.0.0 上未检测到开放端口，但 localhost 上有开放端口（{ports}）：服务器必须绑定到 0.0.0.0，并监听 PORT 环境变量指定的端口（{port}）。",
  "deploys.reason.hint_no_open_http_port":
    "0.0.0.0 上有开放端口（{ports}），但都不响应 HTTP：服务器必须在 PORT 环境变量指定的端口（{port}）上提供 HTTP 服务。如果服务不需要接收公网 HTTP 流量，请改为创建私有服务。",
  "deploys.reason.hint_reserved_port":
    "进程在端口 {reserved} 上提供 HTTP 服务，但该端口是保留端口：请改为将服务器绑定到 0.0.0.0 上 PORT 环境变量指定的端口（{port}）。保留端口为 18012、18013 和 19099。",
  "deploys.reason.hint_crash_port_bind":
    "如果崩溃源于端口绑定：进程必须监听 $PORT（{port}）。",
  "deploys.reason.hint_early_exit_port":
    "服务器必须持续监听 $PORT（{port}），直到收到 SIGTERM。",
  "deploys.reason.queued_build_limit":
    "{noun}已有 {active}/{limit} 个并发构建在运行；正在等待空位",
  "deploys.reason.queued_cluster_full": "集群的构建容量已满；正在等待空位",
  "deploys.reason.queued_slot_taken":
    "同时发起的另一个构建占用了最后一个构建空位；正在等待空位",
  "deploys.reason.queued_database":
    "正在等待关联的数据库 {database} 可用，然后再开始构建",
  "deploys.reason.queued_key_value":
    "正在等待关联的 Key Value {keyvalue} 可用，然后再开始构建",
  "deploys.reason.queued_service":
    "正在等待关联的服务 {service} 上线，然后再开始构建",
  "deploys.reason.queued_datastore":
    "正在等待关联数据存储的连接信息，然后再开始构建",
  "deploys.reason.waiting_database": "正在等待关联的数据库 {database} 可用",
  "deploys.reason.waiting_key_value":
    "正在等待关联的 Key Value {keyvalue} 可用",
  "deploys.reason.waiting_service": "正在等待关联的服务 {service} 上线",
  "deploys.reason.queued_build_credential":
    "正在等待镜像仓库接受此应用的构建凭据",
  "deploys.reason.queued_pull_credential":
    "正在等待镜像仓库接受此应用的拉取凭据",
  "deploys.reason.queued_capacity": "正在等待构建资源：{detail}",
  "deploys.reason.queued_capacity_pod":
    "正在等待构建资源：构建任务已派发，正在等待创建其构建 Pod",
  "deploys.reason.queued_capacity_no_node":
    "正在等待构建资源：暂无空闲的构建节点",
  "deploys.reason.queued_capacity_short":
    "正在等待构建资源：暂无空闲的构建节点（可用的 {resources} 不足）",
  "deploys.reasonParam.kind.startup": "启动",
  "deploys.reasonParam.kind.readiness": "就绪",
  "deploys.reasonParam.noun.workspace": "工作区",
  "deploys.reasonWait.duration": "{units}",
  "deploys.reasonWait.hours": "{hours} 小时",
  "deploys.reasonWait.minutes": "{minutes} 分钟",
  "deploys.reasonWait.seconds": "{seconds} 秒",
  "deploys.factBuild": "构建",
  "deploys.factBuildSource": "构建源",
  "deploys.buildIdLabel": "构建 ID",
  "deploys.buildIdCopied": "已复制构建 ID",
  "deploys.buildIdCopyFailed": "无法复制构建 ID",
  "deploys.buildSourceIdLabel": "构建源 ID",
  "deploys.buildSourceIdCopyFailed": "无法复制构建源 ID",
  "deploys.noticesTitle": "通知",
  "deploys.noticeTroubleshoot":
    "请阅读我们的{link}，了解排查部署问题的常见方法。",
  "deploys.noticeTroubleshootLink": "文档",
  "deploys.noticeRebuildSource": "此部署的构建来自构建源 {source}。",
  "deploys.noticeRebuildBody":
    "重新构建最新提交，并将其部署到此服务和其他关联服务。",
  "deploys.noticeBuildCacheCleared": "已清除构建缓存",
  "deploys.noticeFreePlan": "已切换到免费计算套餐",
  "deploys.noticeMaintenance": "bex 会定期执行零停机维护，以确保平台的可靠性。",
  "deploys.noticeRolledBackTo": "已回滚至 {deploy}",
  "deploys.noticeBuildGone": "此构建已不存在，无法回滚。",
  "deploys.noticeSettingsGone":
    "此部署的环境变量、机密文件和命令已不再保存，无法回滚。",
  "deploys.noticeSyncedFrom": "同步自 {blueprint}",
  "deploys.noticeCanceledByYou": "已由你取消",
  "deploys.noticeCanceledByYouViaApi": "已由你通过 API 取消",
  "deploys.noticeCanceledBy": "已由 {user} 取消",
  "deploys.noticeCanceledByViaApi": "已由 {user} 通过 API 取消",
  "deploys.noticeInProgress": "{deploy}正在进行中",
  "deploys.noticeAnotherDeploy": "另一个部署",
  "deploys.noticeCancelPolicy":
    "若不希望新部署触发时取消进行中的部署，请调整{policy}。",
  "deploys.noticeQueuePolicy": "若不希望部署排队，请调整{policy}。",
  "deploys.noticePolicyLink": "重叠部署策略",
  "deploys.noticeHealthWaiting": "正在等待内部{link}返回成功的响应码",
  "deploys.noticeHealthWaitingAt":
    "正在等待内部{link}返回成功的响应码，地址：{address}",
  "deploys.noticeHealthTimedOut": "等待内部{link}返回成功的响应码时超时",
  "deploys.noticeHealthTimedOutAt":
    "等待内部{link}返回成功的响应码时超时，地址：{address}",
  "deploys.noticeHealthLink": "健康检查",
  "deploys.reservedPortWarning":
    "你的服务似乎正在监听端口 {port}，这是{link}的保留端口。请将服务配置为监听不在我们保留端口（{ports}）之内的端口。",
  "deploys.reservedPortWarningLink": "免费计算套餐",
  "deploys.rollbackTitle": "确认回滚",
  "deploys.rollbackLead": "回滚会还原部分配置更改。",
  "deploys.rollbackLearnMore": "了解更多",
  "deploys.rollbackLoading": "正在加载配置更改",
  "deploys.rollbackUnavailable":
    "无法加载当前已上线部署的配置。回滚到此部署可能会导致意外的配置更改。",
  "deploys.rollbackNoChanges": "自此部署以来没有配置更改。",
  "deploys.rollbackRowStartCommand": "启动命令",
  "deploys.rollbackRowPreDeployCommand": "预部署命令",
  "deploys.rollbackRowDockerCommand": "Docker 命令",
  "deploys.rollbackRowHealthCheckPath": "健康检查路径",
  "deploys.rollbackRowInstances": "实例数",
  "deploys.rollbackRowEnvVars": "环境变量",
  "deploys.rollbackRowEnvGroup": "环境组",
  "deploys.rollbackRowSecretFiles": "机密文件",
  "deploys.rollbackRowPlan": "套餐",
  "deploys.rollbackNone": "无",
  "deploys.rollbackChange": "配置更改",
  "deploys.rollbackRemoved": "已移除",
  "deploys.rollbackAdded": "已添加",
  "deploys.rollbackEnvKey": "键",
  "deploys.rollbackEnvValue": "值",
  "deploys.rollbackSecretFileAdded":
    "机密文件 {name} 是在此部署之后添加的。回滚将忽略该文件。",
  "deploys.rollbackSecretFileDeleted":
    "机密文件 {name} 在此部署之后已被删除。回滚将恢复该文件。",
  "deploys.rollbackSecretFileChanged":
    "机密文件 {name} 在此部署之后已被更改。回滚将恢复其原始内容。",
  "deploys.rollbackGroupUnlink":
    "回滚将取消关联环境组 {name}，该环境组是在此部署之后添加到服务的。",
  "deploys.rollbackGroupLink":
    "回滚将重新关联环境组 {name}，该环境组是在此部署之后从服务中移除的。",
  "deploys.rollbackGroupDeleted_other":
    "此部署关联的 {n} 个环境组已被删除，无法恢复。",
  "deploys.rollbackGroupCurrentValues":
    "回滚将使用与此部署关联的环境组的当前键和值。",
  "deploys.rollbackStaticGroupNotUse":
    "回滚将不使用环境组 {name}，该环境组是在此构建之后添加到站点的。",
  "deploys.rollbackStaticGroupUse":
    "回滚将使用环境组 {name}，该环境组是在此构建之后从站点中移除的。",
  "deploys.rollbackStaticGroupDeleted_other":
    "此构建使用的 {n} 个环境组已被删除，回滚将使用它们的原始值。",
  "deploys.rollbackStaticGroupOriginalValues":
    "回滚将使用此构建所用环境组的原始值。",
  "deploys.rollbackPlanWarning":
    "当前套餐的 CPU 和内存配额低于此部署最初使用的套餐。可能需要切换到其他套餐才能成功回滚。",
  "deploys.rollbackStaticNotice": "对{what}所做的更改不会被回滚。",
  "deploys.rollbackStaticNoticeWhat": "重定向、重写和响应头",
  "deploys.rollbackAutoDeployTitle": "自动部署",
  "deploys.rollbackAutoDeployBody": "将对此服务关闭，以防止意外部署。",
  "deploys.rollbackConfirm": "回滚到此部署",
  "deploys.rollbackCancel": "取消",
  "deploys.rollbackErrorTitle": "错误：",
};

export default zhDeploys;
