import type { TranslationEntry } from "@/i18n";

const zhServices: Record<string, TranslationEntry> = {
  "services.protectedConfirmationTitle": {
    message: "受保护环境确认",
    description: "Title of a protected-service destructive-action retry dialog",
  },
  "services.protectedConfirmationBody": {
    message:
      "“{name}”属于受保护环境。请输入 bex-api 返回的完整 sudo 命令以继续。",
    description: "Body of a protected-service destructive-action retry dialog",
  },
  "services.protectedConfirmationPrompt": {
    message: "在下方输入 {phrase} 以确认。",
    description:
      "Body prompt naming the exact protected-action confirmation phrase (rendered bold by SudoCommandField)",
  },
  "services.connect": {
    message: "连接",
    description: "Open the service connection menu",
  },
  "services.connectSSH": {
    message: "SSH",
    description: "SSH section label in the service connection menu",
  },
  "services.openBrowserTerminal": {
    message: "打开浏览器终端",
    description:
      "RequiresSshKey gate — zero-setup second door to the Web Shell (no SSH key)",
  },
  "services.connectInternal": {
    message: "内部地址",
    description:
      "Internal-address section label in the service connection menu (Render's Connect → Internal tab)",
  },
  "services.connectInternalLead": {
    message:
      "此工作区内你所有的 bex 服务都可以通过私有网络在内部通信，阻止跨边界流量的环境除外。",
    description:
      "Connect menu's Internal section, under its title: Render's line on its Connect → Internal tab, with bex's network scope in place of Render's 'in the same region'. The private network is one per workspace, and an environment that blocks traffic across its boundary is its own (ADR128 D5, w10/064)",
  },
  "services.connectInternalFreeNote": {
    message: "免费 Web 服务无法接收私有网络流量。升级后即可使用内部地址。",
    description:
      "Connect → Internal note for a free public web service: Render's Free plan does not support receiving private network traffic, so a sibling's internal call never reaches it (w8/m130)",
  },
  "services.headerServiceAddress": {
    message: "服务地址",
    description:
      "Label before a private service's internal address in the detail header (Render's private-service wording)",
  },
  "services.openPorts": {
    message: "开放端口",
    description:
      "Label before the TCP ports a private service's hostname serves, beside its Service Address and in Connect → Internal (Render's serviceDetails.openPorts, w6/m148)",
  },
  "services.openPortsPrimary": {
    message: "主端口",
    description:
      "Marker on the open port that is the service's primary port — the <slug>:<port> suffix of its Service Address (w6/m148)",
  },
  "services.internalCopy": {
    message: "复制内部地址",
    description: "Copy service internal address button",
  },
  "services.internalCopied": {
    message: "已复制内部地址",
    description: "Successful internal address copy",
  },
  "services.internalCopyError": {
    message: "复制内部地址失败",
    description: "Failed internal address copy",
  },
  "services.sshCopy": {
    message: "复制 SSH 命令",
    description: "Copy service SSH command button",
  },
  "services.sshCopied": {
    message: "已复制 SSH 命令",
    description: "Successful SSH command copy",
  },
  "services.sshCopyError": {
    message: "无法复制 SSH 命令",
    description: "Failed SSH command copy",
  },
  "services.sshUnavailable": {
    message: "SSH 不可用",
    description: "服务未公布 SSH 地址时的标题状态",
  },
  "services.sshUnavailableHint": {
    message: "SSH 需要正在运行的付费 Web、私有或后台服务，以及已启用的网关。",
    description: "服务没有 SSH 地址时的说明",
  },
  "services.sshUnavailableSuspended": {
    message: "此服务已暂停。恢复后即可通过 SSH 连接。",
    description: "Why SSH is unavailable on a suspended service (w4/143)",
  },
  "services.sshUnavailableSuspendedFree": {
    message:
      "此服务已暂停，且 SSH 需要付费计算套餐。恢复服务只会恢复流量；免费服务仍不包含 Shell 访问。",
    description:
      "Why SSH is unavailable on a suspended Free service: both blockers, without implying a resume grants SSH (w4/m183)",
  },
  "services.sshUnavailableFree": {
    message: "SSH 需要付费计算套餐。免费服务不包含 Shell 访问。",
    description: "Why SSH is unavailable on a Free-plan service (w4/143)",
  },
  "services.sshRemedyResume": {
    message: "恢复服务",
    description:
      "Link from an SSH-unavailable state to the service's suspend/resume setting (w4/143)",
  },
  "services.sshRemedyChangePlan": {
    message: "更改计算套餐",
    description:
      "Link from an SSH-unavailable state on a Free service to its compute-plan page (w4/143)",
  },
  "services.shellDescription": {
    message: "从本地终端打开正在运行的服务实例 Shell。",
    description: "Running-instance SSH connection page description",
  },
  "services.upgradeShellTitle": {
    message: "启用 Shell 访问",
    description:
      "Title of the upgrade dialog a Free service's Shell tab opens (Render's \"Enable Shell Access\", w1/m693)",
  },
  "services.upgradeDiskTitle": {
    message: "启用磁盘访问",
    description:
      "Title of the upgrade dialog a Free service's Disk tab opens (Render's \"Enable Disk Access\", w1/m693)",
  },
  "services.upgradeDescription": {
    message: "升级你的实例，充分发挥 bex 的能力。",
    description:
      "Description under the upgrade dialog's title on a Free service's Shell and Disk tabs (Render's words with bex's name, w1/m693)",
  },
  "services.upgradeShellUnsupported": {
    message: "免费计算套餐不支持 Shell。",
    description:
      "Why a Free service has no Shell, the first sentence of the Shell's upgrade dialog (Render's words, w1/m693); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeDiskUnsupported": {
    message: "免费计算套餐不支持磁盘。",
    description:
      "Why a Free service has no disk, the first sentence of the Disk tab's upgrade dialog (Render's words, w1/m693); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeBody": {
    message: "{unsupported}升级到 {plan} 计算套餐还包括：",
    description:
      "The upgrade dialog's sentence above its list (Render's words, w1/m693): {unsupported} is services.upgradeShellUnsupported or services.upgradeDiskUnsupported, {plan} is the plan's name, Starter, in bold",
  },
  "services.upgradeIncludesZeroDowntime": {
    message: "零停机",
    description:
      'List line in the upgrade dialog: a Starter service never spins down (Render\'s "Zero downtime", w1/m693)',
  },
  "services.upgradeIncludesShell": {
    message: "网页 Shell 和 SSH 访问",
    description:
      'List line in the upgrade dialog: Starter has the Shell and SSH (Render\'s "Web shell and SSH access", w1/m693)',
  },
  "services.upgradeIncludesDisks": {
    message: "持久磁盘",
    description:
      'List line in the upgrade dialog: Starter can attach a persistent disk (Render\'s "Persistent Disks", w1/m693)',
  },
  "services.upgradeIncludesScaling": {
    message: "扩缩容",
    description:
      'List line in the upgrade dialog: Starter scales past one instance (Render\'s "Scaling", w1/m693)',
  },
  "services.upgradeReview": {
    message: "查看升级选项",
    description:
      "The upgrade dialog's primary button, which opens the service's Compute page (Render's words, w1/m693)",
  },
  "services.upgradeBadgeNotice": {
    message: "{link}即可使用此功能。",
    description:
      "Popover of the upgrade badge beside a Free service's Shell and Disk sidebar items (Render's words, w1/m693); {link} is a link whose text is services.upgradeBadgeLink, to the service's Compute page",
  },
  "services.upgradeBadgeLink": {
    message: "升级你的计算套餐",
    description:
      "Link text inside services.upgradeBadgeNotice, opening the service's Compute page (Render's words, w1/m693)",
  },
  "services.shellSampleWelcome": {
    message: "欢迎使用 bex Shell。",
    description:
      "First line of the sample terminal behind a Free service's Shell upgrade dialog, after a green ==> (Render's \"Welcome to Render Shell.\" with bex's name, w1/m693)",
  },
  "services.shellSampleIntro": {
    message: "你可以用 Shell 做这些事：",
    description:
      "Line of the sample terminal behind a Free service's Shell upgrade dialog (Render's words, w1/m693)",
  },
  "services.shellSampleInteract": {
    message: "远程与你的服务交互",
    description:
      "Bullet line of the sample terminal behind a Free service's Shell upgrade dialog, after \" - \" (Render's words, w1/m693)",
  },
  "services.shellSampleCareful": {
    message: "小心，宇航员！你现在位于线上生产环境中。",
    description:
      "Line of the sample terminal behind a Free service's Shell upgrade dialog, after an astronaut emoji (Render's words, w1/m693)",
  },
  "services.shellManageKeys": {
    message: "管理 SSH 公钥",
    description: "Link from a service shell page to account SSH key settings",
  },
  "services.shellUnavailableTitle": {
    message: "Shell 访问不可用",
    description: "Unavailable SSH connection card title",
  },
  "services.shellUnavailableBody": {
    message:
      "Shell 访问需要正在运行的付费 Web、私有或后台服务，以及已启用的 SSH 网关。",
    description: "Unavailable SSH connection card explanation",
  },
  "services.shellWebTitle": {
    message: "网页 Shell",
    description: "In-browser terminal card title",
  },
  "services.shellHeaderCommand": {
    message: "SSH 命令：",
    description:
      "Label before the copy-ready ssh command in the Shell page's header line (Render's \"SSH command:\", w1/198)",
  },
  "services.shellHeaderWithoutSsh": {
    message: "无需设置 SSH，即可在服务内运行命令。",
    description:
      "The Shell page's header line when the caller may not open a shell, so no ssh command is shown (Render's words, w1/198)",
  },
  "services.shellHeaderNeedsKey": {
    message: "{intro}要使用 SSH，请{link}",
    description:
      "The Shell page's header line when the caller has no SSH key (Render's words, w1/198); {link} is a link whose text is services.shellHeaderAddKeyLink, to the add-key form in Settings",
  },
  "services.shellHeaderAddKeyLink": {
    message: "添加 SSH 公钥。",
    description:
      "Link text inside services.shellHeaderNeedsKey, opening the add-key form in Settings (Render's words, w1/198)",
  },
  "services.shellHeaderRedeploy": {
    message: "{intro}重新部署服务即可启用 {link} 访问。",
    description:
      "The Shell page's header line when the caller may use the shell but no release of the service has gone live (Render's words, w1/251); {link} is a link reading SSH, to the SSH docs",
  },
  "services.shellHeaderCronRedeploy": {
    message: "{intro}重新部署定时任务即可启用 Shell 访问。",
    description:
      "The Shell page's header line for a cron job when the caller may use the shell but no release has gone live (w38/m1053; cron jobs do not support SSH)",
  },
  "services.shellHeaderOffline": {
    message:
      "{intro}你只能通过 {link} 连接到正在运行的服务。你的服务目前未运行。",
    description:
      "Shell header for a released service with no ready instance. {link} is SSH documentation.",
  },
  "services.shellNoRunningInstance": {
    message: "该服务尚无正在运行的实例。",
    description: "Reason in the Shell terminal when no release has gone live.",
  },
  "services.shellConnecting": {
    message: "正在连接…",
    description:
      "Web shell: beside the spinner at the terminal's cursor while a session starts (Render's words, w1/203)",
  },
  "services.shellStillConnecting": {
    message: "仍在连接…",
    description:
      "Web shell: replaces services.shellConnecting beside the spinner once a session has been starting for 6 seconds (Render's words, w1/203)",
  },
  "services.shellReconnecting": {
    message: "正在重新连接…",
    description:
      "Web shell status bar while a dropped session tries again (Render's words)",
  },
  "services.shellDisconnected": {
    message: "Shell 已断开连接。",
    description:
      "Web shell status bar line after the last reconnect try failed (Render's words)",
  },
  "services.shellExited": {
    message: "Shell 已退出。",
    description:
      "Web shell status bar line when the shell exited cleanly (Render's words)",
  },
  "services.shellExitedWithCode": {
    message: "Shell 已退出，退出码 {code}。",
    description:
      "Web shell status bar line when the shell exited with a non-zero code; {code} is the exit code (Render's words)",
  },
  "services.shellNoShell": {
    message: "此镜像中没有 /bin/sh，因此无法启动 Shell。",
    description:
      "Web shell status bar line when the service's image has no /bin/sh; the session ends for good (Render's words)",
  },
  "services.shellStartNew": {
    message: "启动新的 Shell",
    description:
      "Button beside a web shell end line that opens a new session in the same terminal (Render's words)",
  },
  "services.shellMinimize": {
    message: "最小化",
    description:
      "Button that takes a maximized web shell terminal back into the page, beside its Maximize (Render's word)",
  },
  "services.shellConnect": {
    message: "启动 Shell",
    description: "Button that opens a web shell session",
  },
  "services.shellErrorGeneric": {
    message: "无法启动 Shell。",
    description:
      "Web shell status bar line when the last reconnect try's shell never started (Render's words)",
  },
  "services.shellErrorUnavailable": {
    message: "此平台未启用浏览器内 Shell。请改用上方的 SSH 命令。",
    description:
      "Web shell: the reason shown as services.shellRefusedError's {message} when the browser transport is unconfigured (503); the SSH command is in the header above the terminal",
  },
  "services.shellAccessLimited": {
    message: "Shell 访问受限",
    description:
      "Web shell: title of the permission block in the terminal's place for a caller who may not open a shell, over the reason (Render's words, w1/253); a protected environment's refusal is titled environments.protectedDescription instead",
  },
  "services.shellRefusedForbidden": {
    message: "你没有为此服务打开 Shell 的权限。",
    description:
      "Web shell: in the terminal's place when bex-api refused the caller a shell ticket (Render's words, w1/203)",
  },
  "services.shellRefusedGeneric": {
    message: "无法启动你的 Shell。请尝试刷新页面，或再次手动部署你的服务。",
    description:
      "Web shell: in the terminal's place when bex-api refused a shell ticket for any other reason (Render's words, w1/203)",
  },
  "services.shellRefusedError": {
    message: "错误：{message}",
    description:
      "Web shell: under services.shellRefusedGeneric; {message} is the server's reason for refusing the shell ticket (Render's words, w1/203)",
  },
  "services.shellInstanceLabel": {
    message: "实例",
    description:
      "Words inside the Web Shell's instance picker, before the instance's suffix, as Render's button reads (w1/199)",
  },
  "services.shellInstancePickerLabel": {
    message: "选择实例",
    description:
      "The Web Shell's instance picker's label, read only by assistive technology (Render's visually hidden words, w1/199)",
  },
  "services.shellInstanceOnlyOne": {
    message: "此服务只有一个实例。扩容后，你可以通过 SSH 连接到不同的实例。",
    description:
      "Tooltip on the Web Shell's read-only instance picker when the service runs one instance (Render's words)",
  },
  "services.shellInstanceUnavailable": {
    message: "{instance} 不可用。",
    description:
      "Toast title when the instance the Shell was asked for, or was on, is gone; {instance} is the instance id's last part (Render's words)",
  },
  "services.shellInstanceConnected": {
    message: "现已连接到 {instance}。",
    description:
      "Toast text under shellInstanceUnavailable: the instance the Shell went to instead (Render's words)",
  },
  "services.actions": {
    message: "操作",
    description: "Accessible heading for service configuration row actions",
  },
  "services.statTotal": {
    message: "服务总数",
    description: "Services page stat card label",
  },
  "services.statRunning": {
    message: "运行中",
    description: "Services page stat card label",
  },
  "services.statSuspended": {
    message: "已暂停",
    description: "Services page stat card label",
  },
  "services.cardTitle": {
    message: "服务",
    description:
      "Services table card title, also used as the metrics page back-link",
  },
  "services.colName": {
    message: "名称",
    description: "Services table column header",
  },
  "services.colStatus": {
    message: "状态",
    description: "Services table column header",
  },
  "services.colUrl": {
    message: "URL",
    description: "Services table column header",
  },
  "services.colBlueprintName": {
    message: "蓝图名称",
    description: "Immutable service name used to match Blueprint resources.",
  },
  "services.blueprintNameHelp": {
    message:
      "在蓝图清单的 services[].name 中使用此不可变名称。显示名称和公开主机名可能与它不同。",
    description: "Immutable service name used to match Blueprint resources.",
  },
  "services.colSlug": {
    message: "标识（Slug）",
    description:
      "Service detail header fact (globally-unique platform-host segment, Render's slug field)",
  },
  "services.instancesSuspended": {
    message: "0（恢复后 {n}）",
    description:
      "The header's Instances fact for a suspended service, which runs none; n is its configured count (w4/547)",
  },
  "services.instancesSleeping": {
    message: "0（唤醒后 {n}）",
    description:
      "The header's Instances fact for a sleeping Free service, which runs none; n is its configured count (w4/547)",
  },
  "services.colInstances": {
    message: "实例数",
    description: "Services table column header (replica count — bex-native)",
  },
  "services.colRevision": {
    message: "版本",
    description: "Services table column header (active revision — bex-native)",
  },
  "services.colCreated": {
    message: "创建于",
    description: "Services table column header (relative age from createdAt)",
  },
  "services.colActions": {
    message: "操作",
    description: "Services table actions column header (screen-reader only)",
  },
  "services.statusRunning": {
    message: "运行中",
    description: "Services table status badge",
  },
  "services.statusSuspended": {
    message: "已暂停",
    description: "Services table status badge",
  },
  "services.statusSleeping": {
    message: "休眠中",
    description:
      "Services status badge: a free-tier App auto-hibernated after idle (bex extension)",
  },
  "services.undeployedChangesSuspendedHint": {
    message: "已保存的更改尚未生效。请先恢复服务，再部署以应用这些更改。",
    description:
      "Notice when a suspended service has saved settings that differ from the release it serves: no deploy can run until it resumes",
  },
  "services.undeployedChangesHint": {
    message: "已保存的更改尚未生效。请通过常规部署应用这些更改。",
    description:
      "Notice when saved settings differ from the running release, including Save only, cancellation, rollback or restart",
  },
  "services.undeployedChangesApplyingHint": {
    message: "已保存的更改将在当前部署完成后生效。",
    description:
      "Notice while an in-flight deploy already carries the saved settings, so no further deploy is needed (w4/m184)",
  },
  "services.undeployedChangesOverrideHint": {
    message:
      "本次部署运行的是为本次部署选择的 {running}。保存的镜像是 {saved}；标准部署会回到该镜像。",
    description:
      "Notice when a per-deploy image override (imageUrl/imgURL) runs a different image than the saved one: nothing was saved, and a standard deploy reverts to the saved image (w4/414)",
  },
  "services.statusSleepingHint": {
    message: "为节省资源已休眠 —— 下次访问其公开 URL 时自动唤醒。",
    description:
      "Hint next to the Sleeping badge explaining free-tier auto-sleep + wake-on-request",
  },
  "services.statusPending": {
    message: "等待中",
    description: "Services table status badge",
  },
  "services.statusBuilding": {
    message: "构建中",
    description: "Services table status badge",
  },
  "services.statusDeploying": {
    message: "部署中",
    description: "Services table status badge",
  },
  "services.statusCanceled": {
    message: "已取消",
    description:
      "Services table status badge for a service whose first-ever deploy the user canceled",
  },
  "services.statusDeleting": {
    message: "删除中",
    description:
      "Services status badge for a service whose deletion is finalizing",
  },
  "services.statusFailed": {
    message: "失败",
    description: "Services table status badge",
  },
  "services.statusUnknown": {
    message: "未知",
    description: "Services table status badge for an unrecognized phase",
  },
  "services.actionsMenu": {
    message: "{name} 的操作",
    description: "Accessible label for the per-row actions trigger",
  },
  "services.actionSuspend": {
    message: "暂停",
    description: "Row action: park the service",
  },
  "services.actionResume": {
    message: "恢复",
    description: "Row action: bring a suspended service back",
  },
  "services.actionRestart": {
    message: "重启",
    description: "Row action: roll the service's pods",
  },
  "services.confirmSuspendTitle": {
    message: "暂停 {name}？",
    description: "Suspend confirmation dialog title",
  },
  "services.confirmSuspendBody": {
    message:
      "服务将缩容至零并停止处理流量。其 URL 与证书会保留，你可以随时恢复。",
    description:
      "Suspend confirmation dialog body, for the types served at a public host",
  },
  "services.confirmSuspendBodyNoUrl": {
    message: "服务将缩容至零并停止运行，你可以随时恢复。",
    description:
      "Suspend confirmation dialog body, for private services and background workers — neither has a public URL or certificates to keep",
  },
  "services.confirmSuspendBodyStatic": {
    message:
      "站点将停止服务，并在暂停期间返回 503。其 URL 与证书会保留，你可以随时恢复。",
    description:
      "Suspend confirmation dialog body for a static site, which has no instances to scale to zero (w4/380)",
  },
  "services.suspendCronDescription": {
    message:
      "暂停此定时任务会取消正在进行的运行，并暂停后续的计划运行。你可以随时恢复。",
    description:
      "Cron suspension explanation in Settings and suspend confirmations; a suspend cancels the run in progress, as Render's does (w5/m775)",
  },
  "services.confirmRestartTitle": {
    message: "重启 {name}？",
    description: "Restart confirmation dialog title",
  },
  "services.confirmRestartBody": {
    message:
      "{name} 将以当前正在运行的提交或镜像重启，之后推送的提交不会被部署。新实例健康后才会替换旧实例。",
    description:
      "Restart confirmation dialog body (service header and services list). A restart keeps the running release, as on Render; it never picks up newer commits",
  },
  "services.confirmCancel": {
    message: "取消",
    description: "Confirmation dialog cancel button",
  },
  "services.toastSuspendSuccess": {
    message: "正在暂停 {name}……",
    description: "Toast shown after a suspend request is accepted",
  },
  "services.toastResumed": {
    message: "{name} 已恢复。",
    description:
      "Toast after a resume is accepted, Render's words (w3/m643); {name} is drawn in bold",
  },
  "services.toastResumeError": {
    message: "恢复 {name} 时出错，请重试。",
    description:
      "Toast when a resume fails and the server names no reason, Render's words (w3/m643); {name} is drawn in bold",
  },
  "services.toastRestartSuccess": {
    message: "正在重启 {name}……",
    description: "Toast shown after a restart request is accepted",
  },
  "services.toastError": {
    message: "无法更新 {name}，请重试。",
    description: "Toast shown when a lifecycle action fails",
  },
  "services.errorTitle": {
    message: "无法加载服务",
    description: "Services list error card title",
  },
  "services.errorBody": {
    message: "对 bex-api 的请求失败。请检查网络连接后重试。",
    description: "Services list error card body",
  },
  "services.emptyTitle": {
    message: "还没有服务",
    description: "Services list empty state title",
  },
  "services.emptyBody": {
    message: "部署你的第一个 App，它就会出现在这里。",
    description: "Services list empty state body",
  },
  "services.headerServiceId": {
    message: "服务 ID：",
    description: "Service-detail header metadata label for the service id",
  },
  "services.headerServicePhase": {
    message: "服务",
    description:
      "Service-detail header label distinguishing operator/App phase from deploy status",
  },
  "services.headerLatestDeploy": {
    message: "最新部署",
    description: "Service-detail header label for the newest deploy status",
  },
  "services.headerDeployInstances": {
    message: "实例：",
    description:
      "Service-detail header (w1/168, Render's most-recent-deploy bar): label before how many of the service's instances run its latest deploy, shown as \"1 / 2\"",
  },
  "services.headerDeployInstance": {
    message: "实例：",
    description:
      'Service-detail header (w1/168): the same label when the service needs one instance in all ("1 / 1")',
  },
  "services.headerRuntime": {
    message: "运行时",
    description: "Service-detail header label for the selected runtime",
  },
  "services.headerMoreFacts": {
    message: "详情",
    description:
      "Service-detail header toggle, phones only, that shows or hides the slug, instances, revision and age line",
  },
  "services.headerLastRun": {
    message: "上次成功运行",
    description:
      "Service-detail header: a cron job's second fact line, before the last successful run's date (Render's \"Last successful run <date>\", w3/m555)",
  },
  "services.headerLastRunUtc": {
    message: "UTC：{time}",
    description:
      'Service-detail header: the tooltip on a cron job\'s last successful run date, shown only when the viewer\'s zone is not UTC; {time} is the instant in UTC as "Nov 21 05:00:00 PM" (Render\'s "UTC: <date>", w3/m643)',
  },
  "services.headerRuns": {
    message: "运行",
    description:
      "Service-detail header: the word before a cron job's command on its first fact line (Render's \"Runs <command> <schedule>\", w3/m555)",
  },
  "services.headerRunsDockerCmd": {
    message: "{dockerfile} 中的 {cmd}",
    description:
      "Service-detail header: what a Docker or image cron job with no command override runs; {cmd} is the code word CMD and {dockerfile} the Dockerfile's path, both shown as code (Render's \"CMD in Dockerfile\", w3/m555)",
  },
  "services.headerNoSuccessfulRuns": {
    message: "还没有成功的运行。",
    description:
      "Service-detail header: a cron job's second fact line before its first successful run (Render's text, w3/m555)",
  },
  "services.suspendedNoticeManual": {
    message: "已手动暂停",
    description:
      "Title of the notice under a suspended service's header when its owner suspended it (Render's \"Manually suspended\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeByYou": {
    message: "已被你暂停",
    description:
      "Title of the notice under a suspended service's header when its owner suspended it in a Hobby workspace; every other plan reads services.suspendedNoticeManual (Render's \"Suspended by you\", w3/m643)",
  },
  "services.suspendedNoticeTitle": {
    message: "已暂停",
    description:
      "Title of the notice under a suspended service's header when no suspender is known (Render's fallback \"Suspended\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeByPlatform": {
    message: "已被 bex 暂停",
    description:
      "Title of the notice under a suspended service's header when the platform suspended it for billing and the answer names no allowance (Render's \"Suspended by Render\", w3/107, w3/125)",
  },
  "services.suspendedNoticeCrashLoop": {
    message: "此服务因反复崩溃已被暂停",
    description:
      "Title of the notice under a suspended service's header when the platform suspended it for a crash loop (stuck_crashlooping; Render's title, w3/107)",
  },
  "services.suspendedNoticeBody": {
    message: "已暂停的服务不会计费。",
    description:
      "Body of the notice under a suspended service's header (Render's text, w3/m555, w3/107)",
  },
  "services.suspendedNoticeResume": {
    message: "恢复服务",
    description:
      "The notice's inline action that resumes a suspended service (Render's \"Resume service\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeCrashLoopBody": {
    message:
      "由于你的服务在 24 小时内多次报告失败，我们已自动将其暂停，以停止对其用量计费。请查看服务日志来诊断问题。解决后，你可以恢复服务，并通过手动部署{link}。如有任何疑问，请{support}。",
    description:
      "Message of the notice under a crash-looped service's header ({link} = services.deployMenuClearCache, a link to bex's build-cache docs; Render's Stuck Crashlooping banner, w3/125)",
  },
  "services.suspendedNoticeViewLogs": {
    message: "查看服务日志",
    description:
      "A crash-looped service's notice action that opens its Logs (Render's \"View Service Logs\", w3/125)",
  },
  "services.suspendedNoticeResumeType": {
    message: "恢复{type}",
    description:
      "A crash-looped service's notice action that resumes it ({type} = the service-type badge label, e.g. Web Service; Render's \"Resume <type>\", w3/125)",
  },
  "services.suspendedNoticeFreeUsage": {
    message: "已达到免费用量上限",
    description:
      "Title of the notice under a service's header when spent Free instance hours suspended it (Render's Free Tier Usage Exceeded banner, w3/125)",
  },
  "services.suspendedNoticeFreeUsageBody": {
    message:
      "你的服务现已暂停，直到下一个计费周期。要立即恢复服务，请升级其计算套餐。",
    description:
      "Message of the notice for a service spent Free instance hours suspended (Render's text, w3/125)",
  },
  "services.suspendedNoticeUpgradePlan": {
    message: "升级计算套餐",
    description:
      "The free-usage notice's action that opens the service's compute plan (Render's \"Upgrade compute plan\", w3/125)",
  },
  "services.suspendedNoticeHighEgress": {
    message: "服务已暂停",
    description:
      "Title of the notice under a Free web service's header when its traffic to the public internet suspended it (Render's \"Service suspended\", Free Tier High Egress, w5/m777)",
  },
  "services.suspendedNoticeHighEgressBody": {
    message:
      "由于服务发起的流量过高，你的服务已被暂停。要立即恢复服务，请升级其计算套餐。",
    description:
      'Message of the high-egress notice (Render\'s text, whose "service-initiated traffic" links to its Free docs; bex has no such page, so it is plain text, w5/m777)',
  },
  "services.suspendedNoticeBandwidth": {
    message: "服务已被 bex 暂停",
    description:
      "Title of the notice under a service's header when its workspace used its included bandwidth without a payment method (Render's \"Service suspended by Render\", Monthly Quota Exceeded, w3/125)",
  },
  "services.suspendedNoticeBandwidthBody": {
    message: "服务已暂停，因为你已用完 Hobby 工作区的全部带宽",
    description:
      "Message of the bandwidth notice (Render's text, which names the Hobby plan, w3/125)",
  },
  "services.headerCopyServiceId": {
    message: "复制服务 ID",
    description: "Accessible label for the header's service-id copy button",
  },
  "services.headerCopyUrl": {
    message: "复制服务 URL",
    description: "Accessible label for the header's live-URL copy button",
  },
  "services.headerMoreUrls": {
    message: "显示更多 URL",
    description:
      "Accessible label for the header's button that lists a service's other URLs (Render's \"Show more URLs\")",
  },
  "services.headerMoreUrlsList": {
    message: "更多 URL",
    description:
      "Accessible name of the header's list of a service's other URLs",
  },
  "services.headerInternalAddress": {
    message: "内部地址",
    description:
      "Label before a paid public service's internal <slug>:<port> under its URLs in the detail header, when it lists more than one (Render's \"Internal Address\", w4/835)",
  },
  "services.headerInternalAddresses": {
    message: "内部地址",
    description:
      'The same label when the service has more than one open port (Render\'s "Internal Addresses", w4/835)',
  },
  "services.headerInternalAddressHelp": {
    message: "用于连接此服务的私有 host:port 值。",
    description:
      "Tooltip on the info icon beside the header's Internal Address label (Render's note, w4/835)",
  },
  "services.headerInternalAddressesHelp": {
    message: "用于连接此服务的私有 host:port 值。",
    description:
      "The same tooltip when the service has more than one open port (Render's note, w4/835)",
  },
  "services.headerInternalAddressesShowMore": {
    message: "再显示 {count} 个",
    description:
      "After the header's first 12 internal addresses, as Render's: shows the rest; count is how many are hidden (w4/835)",
  },
  "services.headerInternalAddressesShowLess": {
    message: "收起",
    description:
      "At the end of the header's opened internal-address list of more than 12, as Render's: hides all but the first 12 again (w4/835)",
  },
  "services.headerCopied": {
    message: "已复制到剪贴板",
    description: "Toast after copying a value from the service-detail header",
  },
  "services.headerCopyError": {
    message: "无法复制到剪贴板",
    description: "Toast when a service-detail header copy fails",
  },
  "services.navLogs": {
    message: "日志",
    description: "Service-detail nav item (logs tab)",
  },
  "services.navMetrics": {
    message: "指标",
    description: "Service-detail nav item (metrics tab)",
  },
  "services.navRedirects": {
    message: "重定向/重写",
    description:
      "Service-detail nav item (static-site route rules page, Render's label)",
  },
  "services.navHeaders": {
    message: "响应头",
    description:
      "Service-detail nav item (static-site response headers page, Render's label)",
  },
  "services.scalingTitle": {
    message: "自动伸缩",
    description: "Scaling tab section heading",
  },
  "services.autoscaleMinInstances": {
    message: "最小实例数",
    description:
      "Accessible name of the minimum-instances number input beside the autoscaling range slider",
  },
  "services.autoscaleMaxInstances": {
    message: "最大实例数",
    description:
      "Accessible name of the maximum-instances number input beside the autoscaling range slider",
  },
  "services.scalingEnabled": {
    message: "启用自动伸缩",
    description: "Autoscaling enable/disable toggle label",
  },
  "services.scalingMinInstances": {
    message: "最少实例数",
    description: "Autoscaling min instances input label",
  },
  "services.scalingMaxInstances": {
    message: "最多实例数",
    description: "Autoscaling max instances input label",
  },
  "services.scalingTargetCPU": {
    message: "目标 CPU 使用率 %",
    description: "Autoscaling target CPU utilization input label",
  },
  "services.scalingTargetMemory": {
    message: "目标内存使用率 %",
    description: "Autoscaling target memory utilization input label",
  },
  "services.scalingValidationMinMax": {
    message: "最少实例数必须 ≤ 最多实例数。",
    description: "Autoscaling form validation when min exceeds max",
  },
  "services.scalingSave": {
    message: "保存",
    description: "Autoscaling form save button",
  },
  "services.scalingSaved": {
    message: "自动伸缩设置已保存。",
    description: "Autoscaling save success toast",
  },
  "services.scalingDisabled": {
    message: "自动伸缩已禁用。",
    description: "Autoscaling disable success toast",
  },
  "services.scalingError": {
    message: "更新自动伸缩设置失败。",
    description: "Autoscaling save error toast",
  },
  "services.scalingDescription": {
    message: "根据 CPU 和内存使用率自动扩缩此服务的实例数量。",
    description: "Autoscaling card description",
  },
  "services.scalingOn": {
    message: "自动伸缩已开启",
    description: "Autoscaling main toggle label when enabled",
  },
  "services.scalingPaidOnly": {
    message: "自动伸缩仅适用于付费套餐。升级后即可启用。",
    description: "Autoscaling card explanation for a free service",
  },
  "services.computePlanPendingDeploy": {
    message: "当前运行 {runningPlan}。{savedPlan} 将在下次部署时生效。",
    description:
      "Notice in the Compute section when a save-only compute plan change awaits deploy (w6/m795)",
  },
  "services.scalingPendingPaidDeploy": {
    message:
      "此服务当前仍运行在免费套餐上。请部署已保存的计算套餐后再启用自动伸缩。",
    description:
      "Autoscaling card explanation when a Free-running service has a saved paid upgrade awaiting deploy (w6/m795)",
  },
  "services.scalingPendingFreeDeploy": {
    message:
      "已保存降级到免费套餐（将在下次部署时生效）。免费套餐不支持自动伸缩。",
    description:
      "Autoscaling card explanation when a paid-running service has a saved Free downgrade awaiting deploy (w6/m795)",
  },
  "services.scalingManualPendingPaidDeploy": {
    message:
      "此服务当前仍仅运行单个免费实例。请部署已保存的计算套餐后再扩展至多个实例。",
    description:
      "Manual Scaling card description when a Free-running service has a saved paid upgrade awaiting deploy (w6/m795)",
  },
  "services.scalingManualPendingFreeDeploy": {
    message:
      "已保存降级到免费套餐（将在下次部署时生效）。待生效期间无法扩展超过一个实例。",
    description:
      "Manual Scaling card description when a paid-running service has a saved Free downgrade awaiting deploy (w6/m795)",
  },
  "services.scalingPaidOnlyInactive": {
    message:
      "自动伸缩设置已保存，但在免费套餐下未生效。服务升级到付费套餐后将自动生效。关闭自动伸缩可删除已保存的设置。",
    description:
      "Autoscaling card explanation for a free service carrying a stored autoscaling config (w4/365)",
  },
  "services.scalingProPlanOnly": {
    message:
      "自动伸缩仅在 Pro 及更高的工作区套餐中提供。此工作区为 Hobby 套餐。",
    description:
      "Autoscaling card notice on a Hobby workspace, followed by an Open Billing link (w7/m429)",
  },
  "services.scalingProPlanOnlyRunning": {
    message:
      "自动扩缩容需要 Pro 或更高的工作区套餐。关闭下方启用的策略即可恢复手动设置的实例数。",
    description:
      "Autoscaling card notice on a Hobby workspace whose service already autoscales, followed by an Open Billing link (w7/m429)",
  },
  "services.scalingMetricsUnavailableTitle": {
    message: "自动伸缩已暂停：无法获取资源利用率指标",
    description:
      "Autoscaling card notice title while the operator cannot read the service's CPU and memory utilization (w4/m364)",
  },
  "services.scalingMetricsUnavailableBody": {
    message:
      "在能够重新读取 CPU 和内存利用率之前，服务将保持当前实例数。你的自动伸缩设置已保存。",
    description:
      "Autoscaling card notice body while utilization metrics are unavailable (w4/m364)",
  },
  "services.scalingOff": {
    message: "自动伸缩已关闭",
    description: "Autoscaling main toggle label when disabled",
  },
  "services.scalingInstancesTitle": {
    message: "实例数量",
    description: "Autoscaling instances range-slider section heading",
  },
  "services.scalingInstancesHint": {
    message: "bex 将在你指定的范围内自动调整此服务的实例数量。",
    description: "Autoscaling instances range-slider section description",
  },
  "services.scalingRunningInstances_other": {
    message: "当前运行：{count} 个实例",
    description:
      "Autoscaling card indicator showing the live running instance count (w10/m802)",
  },
  "services.scalingCPUTitle": {
    message: "CPU 使用率目标",
    description: "Autoscaling CPU metric section heading",
  },
  "services.scalingCPUHint": {
    message:
      "当平均 CPU 使用率明显高于或低于此值时，bex 会相应地增加或减少实例数。",
    description: "Autoscaling CPU metric section description",
  },
  "services.scalingMemoryTitle": {
    message: "内存使用率目标",
    description: "Autoscaling memory metric section heading",
  },
  "services.scalingMemoryHint": {
    message:
      "当平均内存使用率明显高于或低于此值时，bex 会相应地增加或减少实例数。",
    description: "Autoscaling memory metric section description",
  },
  "services.scalingCancel": {
    message: "取消",
    description: "Autoscaling form cancel button",
  },
  "services.scalingSaveChanges": {
    message: "保存更改",
    description: "Autoscaling form save-changes button",
  },
  "services.scalingDisableConfirmTitle": {
    message: "关闭自动扩缩容？",
    description: "Autoscaling disable confirmation dialog title (w7/m43)",
  },
  "services.scalingDisableConfirmBody": {
    message: "服务将按「手动扩缩容」中指定的固定实例数量运行。",
    description: "Autoscaling disable confirmation dialog body",
  },
  "services.scalingDisableConfirmAction": {
    message: "关闭",
    description: "Autoscaling disable confirmation dialog confirm button",
  },
  "services.scalingEnableConfirmTitle": {
    message: "开启自动扩缩容？",
    description:
      "Autoscaling enable confirmation dialog title, Render's (w4/m696)",
  },
  "services.scalingEnableConfirmBody": {
    message: "服务扩容时，每个运行中的实例都使用相同的计算套餐并按此计费。",
    description:
      "Autoscaling enable confirmation dialog body: the billing note, Render's wording (w4/m696)",
  },
  "services.scalingEnableConfirmAction": {
    message: "开启",
    description: "Autoscaling enable confirmation dialog confirm button",
  },
  "services.scalingDisableCPUConfirmBody": {
    message: "关闭基于 CPU 的自动扩缩容将完全关闭此服务的自动扩缩容。确定吗？",
    description:
      "Autoscaling disable confirmation dialog body when the user turns off Target CPU while Target Memory is already off (w4/m696)",
  },
  "services.scalingDisableMemoryConfirmBody": {
    message: "关闭基于内存的自动扩缩容将完全关闭此服务的自动扩缩容。确定吗？",
    description:
      "Autoscaling disable confirmation dialog body when the user turns off Target Memory while Target CPU is already off (w4/m696)",
  },
  "services.scalingManualTitle": {
    message: "手动扩缩容",
    description: "Scaling page: manual instance-count card title (w7/m43)",
  },
  "services.scalingManualDescription": {
    message:
      "运行多个自动负载均衡的实例。所有实例使用相同的计算套餐并按此计费。",
    description: "Scaling page: manual instance-count card description",
  },
  "services.scalingManualDescriptionFree": {
    message: "免费服务仅运行单个实例。升级到付费套餐即可运行多个负载均衡实例。",
    description:
      "Scaling page: manual instance-count card description on the free plan",
  },
  "services.scalingManualInstances": {
    message: "实例",
    description: "Scaling page: manual instance-count slider label",
  },
  "services.scalingDiskUnsupported": {
    message: "挂载磁盘的服务器不支持扩缩容。",
    description:
      "Compute page notice replacing Autoscaling and Manual Scaling on a disk-backed service, Render's copy (w4/753)",
  },
  "services.scalingDiskChangeSettings": {
    message: "更改磁盘设置",
    description:
      "Link after scalingDiskUnsupported to the service's Disk page, Render's copy (w4/753)",
  },
  "services.scalingMetricsTitle": {
    message: "近期指标",
    description: "Scaling page: recent-metrics section title (w7/m43)",
  },
  "services.scalingMetricsNote": {
    message: "显示过去 48 小时的指标。",
    description: "Scaling page: recent-metrics window note",
  },
  "services.scalingMetricsNoteWindow": {
    message: "显示 {window} 的指标。",
    description:
      "Scaling page: recent-metrics window note while a drag zooms the card; window is the zoomed span, e.g. Dec 9, 3:04 PM – 5:10 PM (Render's wording, w37/005)",
  },
  "services.scalingMetricsViewAll": {
    message: "查看全部指标。",
    description: "Scaling page: link to the full Metrics tab",
  },
  "services.scalingMetricsMemory": {
    message: "平均内存利用率",
    description: "Scaling page: averaged memory utilization chart title",
  },
  "services.scalingMetricsCPU": {
    message: "平均 CPU 利用率",
    description: "Scaling page: averaged CPU utilization chart title",
  },
  "services.scalingMetricsAcross": {
    message: "所有实例平均",
    description: "Scaling page: recent-metrics chart subtitle",
  },
  "services.scalingMetricsEmpty": {
    message: "过去 48 小时未采集到数据",
    description: "Scaling page: recent-metrics empty state",
  },
  "services.navEnvironment": {
    message: "环境变量",
    description: "Service-detail nav item (environment variables tab)",
  },
  "services.envTitle": {
    message: "环境变量",
    description: "Environment tab card title",
  },
  "services.envDescription": {
    message: "设置该环境的配置和密钥，然后在代码中读取这些值。",
    description: "Environment tab card description",
  },
  "services.envColKey": {
    message: "键",
    description: "Environment table column header (variable name)",
  },
  "services.envColValue": {
    message: "值",
    description: "Environment table column header (variable value)",
  },
  "services.envShowMore": {
    message: "显示更多",
    description:
      "Under an environment list of 10 or more rows: opens the list, which scrolls in a capped box until then",
  },
  "services.envShowLess": {
    message: "收起",
    description:
      "Under an opened environment list of 10 or more rows: caps its height again",
  },
  "services.envManifestManaged": {
    message: "由蓝图管理",
    description:
      "Badge on an environment row the service's render.yaml declares with a value, which the next Blueprint sync writes back",
  },
  "services.envManifestManagedBody": {
    message:
      "该变量在此服务的 render.yaml 中声明。你可以在这里修改它，但下一次蓝图同步会把它恢复为文件中的值。",
    description:
      "Note under an environment row the service's render.yaml declares: it can be edited here, and the next Blueprint sync restores the file's value",
  },
  "services.envShowSecret": {
    message: "显示机密",
    description:
      "Linked environment group row button to reveal a masked value (Render's Show secret)",
  },
  "services.envShowSecretOne": {
    message: "显示 {name} 的机密",
    description:
      "Accessible name of a linked environment group row's Show secret button naming the variable",
  },
  "services.envHideSecret": {
    message: "隐藏机密",
    description:
      "Linked environment group row button to re-mask a revealed value (Render's Hide secret)",
  },
  "services.envHideSecretOne": {
    message: "隐藏 {name} 的机密",
    description:
      "Accessible name of a linked environment group row's Hide secret button naming the variable",
  },
  "services.envCopyValue": {
    message: "复制值",
    description:
      "Linked environment group row button to copy one variable's value (Render's Copy value)",
  },
  "services.envCopyValueOne": {
    message: "复制 {name} 的值",
    description:
      "Accessible name of a linked environment group row's Copy value button naming the variable",
  },
  "services.envRevealError": {
    message: "无法加载该值。",
    description: "Environment row inline error when a value reveal fails",
  },
  "services.envEmptyTitle": {
    message: "暂无环境变量",
    description: "Environment tab empty-state title",
  },
  "services.envEmptyBody": {
    message: "添加一个变量来配置该服务。",
    description: "Environment tab empty-state body",
  },
  "services.envUnavailableTitle": {
    message: "环境变量不可用",
    description:
      "Environment tab state when the secret store is unconfigured (503)",
  },
  "services.envUnavailableBody": {
    message: "此部署未配置密钥存储。",
    description: "Environment tab unavailable-state body",
  },
  "services.envForbiddenTitle": {
    message: "无权访问",
    description: "Environment tab state when the caller lacks permission (403)",
  },
  "services.envForbiddenBody": {
    message: "你没有查看此服务环境变量的权限。",
    description: "Environment tab forbidden-state body",
  },
  "services.envErrorTitle": {
    message: "无法加载环境变量",
    description: "Environment tab generic error title",
  },
  "services.envErrorBody": {
    message: "出错了，请重试。",
    description: "Environment tab generic error body",
  },
  "services.envAdd": {
    message: "添加变量",
    description: "Environment tab button to open the add-variable form",
  },
  "services.envExport": {
    message: "导出",
    description:
      "Environment tab button that downloads all service variables as dotenv",
  },
  "services.envExportSuccess": {
    message: "已下载 {file}",
    description:
      'Toast after Download .env saved the file, naming it, in Render\'s words ("Downloaded <file>", w4/771); {file} is the file name',
  },
  "services.envExportError": {
    message: "无法导出完整环境，未下载任何文件。",
    description:
      "Fail-closed toast when any environment value cannot be revealed",
  },
  "services.envEdit": {
    message: "编辑",
    description: "Environment row button to edit a variable's value",
  },
  "services.envDelete": {
    message: "删除",
    description: "Environment row button to remove a variable",
  },
  "services.envValueFor": {
    message: "{name} 的值",
    description:
      "Accessible name for a Value textbox once its Key is set (m101/t013)",
  },
  "services.envDeleteOne": {
    message: "删除 {name}",
    description:
      "Accessible name for a Delete button once its Key is set (m101/t013)",
  },
  "services.envSave": {
    message: "保存",
    description: "Environment add/edit form save button",
  },
  "services.envCancel": {
    message: "取消",
    description: "Environment add/edit form cancel button",
  },
  "services.envKeyPlaceholder": {
    message: "变量名称",
    description: "Environment add-variable key input placeholder",
  },
  "services.envValuePlaceholder": {
    message: "值",
    description: "Environment value input placeholder",
  },
  "services.envGenerate": {
    message: "生成",
    description: "Generate a cryptographically random environment value",
  },
  "services.envGeneratePlaceholder": {
    message: "保存时安全生成",
    description:
      "Environment value placeholder while server generation is selected",
  },
  "services.envInvalidKey": {
    message:
      "最多 253 个字符，只能使用字母、数字、点、短横线和下划线；不能为“.”或以“..”开头。",
    description:
      "Environment add-variable validation message for an invalid key",
  },
  "services.envKeyRule": {
    message: "环境变量键只能包含字母、数字、“_”、“-”或“.”，且不能以数字开头。",
    description:
      "Environment add-variable validation message: Render's key rule (no leading digit), in Render's words (w4/m739)",
  },
  "services.envKeySingle": {
    message: "键不能只是单个下划线或单个句点。",
    description:
      "Environment add-variable validation message: a key that is a lone _ or . (Render's rule, w4/m739)",
  },
  "services.envDeleteConfirmTitle": {
    message: "删除 {key}？",
    description: "Environment delete-confirmation dialog title",
  },
  "services.envDeleteConfirmBody": {
    message: "服务将在移除该变量后重新部署。",
    description: "Environment delete-confirmation dialog body",
  },
  "services.envRolloutNote": {
    message: "服务正在重新部署以应用更改。",
    description:
      "Toast description after an env-var write (bex rolls the pods)",
  },
  "services.envSaveSuccess": {
    message: "已保存 {key}",
    description: "Toast on a successful env-var add/update",
  },
  "services.envSaveError": {
    message: "无法保存 {key}",
    description: "Toast on a failed env-var add/update",
  },
  "services.envDeleteSuccess": {
    message: "已删除 {key}",
    description: "Toast on a successful env-var delete",
  },
  "services.envDeleteError": {
    message: "无法删除 {key}",
    description: "Toast on a failed env-var delete",
  },
  "services.secretFilesTitle": {
    message: "机密文件",
    description: "Environment tab secret-files section title",
  },
  "services.secretFilesDescription": {
    message:
      "存放包含机密数据的纯文本文件（例如 .env 文件或私钥）。在构建期间和运行时，可从应用的根目录或 /etc/secrets/<文件名> 访问。",
    description:
      "Environment tab secret-files section description: Render's Secret Files card for a service that has its files during builds and at runtime (w4/m738)",
  },
  "services.secretFilesDescriptionBuild": {
    message:
      "存放包含机密数据的纯文本文件（例如 .env 文件或私钥）。在构建期间，可从应用的根目录或 /etc/secrets/<文件名> 访问。",
    description:
      "Secret Files description for a static site or a build source, which have their files during builds only, as Render's card says (w4/m738)",
  },
  "services.secretFilesDescriptionRuntime": {
    message:
      "存放包含机密数据的纯文本文件（例如 .env 文件或私钥）。在运行时，可从应用的根目录或 /etc/secrets/<文件名> 访问。",
    description:
      "Secret Files description for an image service or a service a build source builds, which have their files at runtime only, as Render's card says (w4/m738)",
  },
  "services.secretFileColName": {
    message: "文件名",
    description: "Secret-files table column header (file name)",
  },
  "services.secretFileColContent": {
    message: "内容",
    description: "Secret-files table column header (file body)",
  },
  "services.secretFileLoadError": {
    message: "无法加载此机密文件的内容。",
    description:
      "Toast when one secret file's contents cannot be read outside its dialog",
  },
  "services.secretFileRevealError": {
    message: "无法加载此机密文件的内容。请关闭对话框后重试。",
    description:
      "Shown in the secret-file dialog when reading the stored contents fails.",
  },
  "services.secretFilesEmptyTitle": {
    message: "暂无机密文件",
    description: "Secret-files empty-state title",
  },
  "services.secretFilesEmptyBody": {
    message: "添加一个文件，将机密内容挂载到此服务中。",
    description: "Secret-files empty-state body",
  },
  "services.secretFilesUnavailableTitle": {
    message: "机密文件不可用",
    description:
      "Secret-files state when the secret store is unconfigured (503)",
  },
  "services.secretFilesUnavailableBody": {
    message: "此部署未配置密钥存储。",
    description: "Secret-files unavailable-state body",
  },
  "services.secretFilesForbiddenTitle": {
    message: "无权访问",
    description: "Secret-files state when the caller lacks permission (403)",
  },
  "services.secretFilesForbiddenBody": {
    message: "你没有查看此服务机密文件的权限。",
    description: "Secret-files forbidden-state body",
  },
  "services.secretFilesErrorTitle": {
    message: "无法加载机密文件",
    description: "Secret-files generic error title",
  },
  "services.secretFilesErrorBody": {
    message: "出错了，请重试。",
    description: "Secret-files generic error body",
  },
  "services.secretFileAdd": {
    message: "添加机密文件",
    description: "Secret-files button to open the add-file form",
  },
  "services.secretFileNamePlaceholder": {
    message: "文件名.扩展名",
    description: "Secret-files add-file name input placeholder",
  },
  "services.secretFileContentPlaceholder": {
    message: "文件内容",
    description: "Secret-files content input placeholder",
  },
  "services.secretFileInvalidName": {
    message:
      "最多 253 个字符，只能使用字母、数字、点、短横线和下划线；不能为“.”或“..”。",
    description: "Secret-files add-file validation message for an invalid name",
  },
  "services.secretFileNameRule": {
    message: "文件名只能包含字母、数字、“_”、“-”或“.”，且必须以字母或“.”开头。",
    description:
      "Secret-file name rule (starts with a letter or .), in Render's words: the validation message, and the neutral hint under a new row before the user types (w4/m739)",
  },
  "services.secretFileDeleteConfirmTitle": {
    message: "删除 {name}？",
    description: "Secret-file delete-confirmation dialog title",
  },
  "services.secretFileDeleteConfirmBody": {
    message: "服务将在移除该文件后重新部署。",
    description: "Secret-file delete-confirmation dialog body",
  },
  "services.secretFileSaveSuccess": {
    message: "已保存 {name}",
    description: "Toast on a successful secret-file add/update",
  },
  "services.secretFileSaveError": {
    message: "无法保存 {name}",
    description: "Toast on a failed secret-file add/update",
  },
  "services.secretFileDeleteSuccess": {
    message: "已删除 {name}",
    description: "Toast on a successful secret-file delete",
  },
  "services.secretFileDeleteError": {
    message: "无法删除 {name}",
    description: "Toast on a failed secret-file delete",
  },
  "services.envGroupsTitle": {
    message: "环境组",
    description: "Environment tab env-groups section title",
  },
  "services.envGroupsDescription": {
    message: "可复用的环境变量与机密文件集合，可关联到此服务及其他服务。",
    description: "Environment tab env-groups section description",
  },
  "services.envGroupsEmptyTitle": {
    message: "暂无环境组",
    description: "Env-groups empty-state title",
  },
  "services.envGroupsEmptyBody": {
    message: "创建一个组，在多个服务间共享配置。",
    description: "Env-groups empty-state body",
  },
  "services.envGroupsUnavailableTitle": {
    message: "环境组不可用",
    description: "Env-groups state when the secret store is unconfigured (503)",
  },
  "services.envGroupsUnavailableBody": {
    message: "此部署未配置密钥存储。",
    description: "Env-groups unavailable-state body",
  },
  "services.envGroupsForbiddenTitle": {
    message: "无权访问",
    description: "Env-groups state when the caller lacks permission (403)",
  },
  "services.envGroupsForbiddenBody": {
    message: "你没有查看环境组的权限。",
    description: "Env-groups forbidden-state body",
  },
  "services.envGroupsErrorTitle": {
    message: "无法加载环境组",
    description: "Env-groups generic error title",
  },
  "services.envGroupsErrorBody": {
    message: "出错了，请重试。",
    description: "Env-groups generic error body",
  },
  "services.envGroupCreateSubmit": {
    message: "创建",
    description: "Env-groups create-group form submit button",
  },
  "services.envGroupNamePlaceholder": {
    message: "组名称",
    description: "Env-groups create-group name input placeholder",
  },
  "services.envGroupNameLabel": {
    message: "组名称",
    description: "Env-groups create-group name input accessible label",
  },
  "services.envGroupInvalidName": {
    message: "请输入组名称。",
    description:
      "Env-groups create-group validation message for an invalid name",
  },
  "services.envGroupLinked": {
    message: "已关联",
    description:
      "Env-groups badge: this group is linked to the current service",
  },
  "services.envGroupWorkspaceScope": {
    message: "工作区",
    description: "Scope label for a workspace-scoped environment group",
  },
  "services.envGroupOutOfScope": {
    message:
      "该组作用于 {groupScope}，但此服务位于 {serviceScope}——其变量和文件仍会继续生效。",
    description:
      "Notice on a linked group whose scope no longer matches the service (w4/m238)",
  },
  "services.envGroupOutOfScopeNoEnvironment": {
    message:
      "该组作用于 {groupScope}，但此服务没有所属环境——其变量和文件仍会继续生效。",
    description:
      "Notice on a linked group scoped to an environment while the service has none (w4/m238)",
  },
  "services.envGroupEmptyContents": {
    message: "暂无变量或文件。",
    description: "Env-groups: shown when a group has no vars or secret files",
  },
  "services.envGroupKeyOverridden": {
    message: "已被此服务自身的 {key} 环境变量覆盖",
    description:
      "Tooltip on a linked group's key badge when a service variable of the same name shadows it at runtime (service wins)",
  },
  "services.envGroupFileOverridden": {
    message: "已被此服务自身的 {name} 密文文件覆盖",
    description:
      "Tooltip on a linked group's secret-file badge when a service secret file of the same name shadows it at runtime (service wins)",
  },
  "services.envGroupKeyShadowedByGroup": {
    message: "已被较晚创建的 {group} 覆盖",
    description:
      "Tooltip on a linked group's key badge when a MORE recently created linked group defines the same key and wins it",
  },
  "services.envGroupFileShadowedByGroup": {
    message: "已被较晚创建的 {group} 覆盖",
    description:
      "Tooltip on a linked group's secret-file badge when a MORE recently created linked group defines the same file name and wins it",
  },
  "services.envGroupOverriddenNote": {
    message: "带删除线的键已被此服务自身的环境变量覆盖。",
    description:
      "Legend under a linked group's key list when at least one key is shadowed by a service variable",
  },
  "services.envGroupLink": {
    message: "关联",
    description: "Env-groups button: attach this group to the current service",
  },
  "services.envGroupUnlink": {
    message: "取消关联",
    description:
      "Env-groups button: detach this group from the current service",
  },
  "services.envGroupUnlinkAria": {
    message: "取消关联 {name}",
    description:
      "Accessible name of an env-group row's Unlink button on the service Environment tab, naming the group (w4/537)",
  },
  "services.envGroupLinkChoiceAria": {
    message: "{choice}：{name}",
    description:
      "Accessible name of the Link control's face and of a suspended service's plain Link/Unlink button: the choice it shows, then the group it acts on (w4/m740, w4/537)",
  },
  "services.envGroupLinkOptionsAria": {
    message: "关联 {name} 的更多方式",
    description:
      "Accessible name of the chevron that opens the Link control's other choices (w4/m740)",
  },
  "services.envGroupUnlinkOptionsAria": {
    message: "取消关联 {name} 的更多方式",
    description:
      "Accessible name of the chevron that opens the Unlink dialog's other choices (w4/m740)",
  },
  "services.envGroupUnlinkConfirmTitle": {
    message: "取消关联环境组",
    description:
      'Title of the dialog an Unlink opens first, Render\'s "Unlink Environment Group" (w4/m740)',
  },
  "services.envGroupUnlinkConfirmBody": {
    message: "确定要取消关联 {name} 吗？",
    description:
      "Body of the Unlink dialog, Render's; {name} is the group, shown bold (w4/m740)",
  },
  "services.linkChoiceRebuildDeploy": {
    message: "关联、重新构建并部署",
    description:
      "Link control choice, Render's: links (or unlinks) the group, rebuilds the service and deploys it (w4/m740)",
  },
  "services.linkChoiceDeploy": {
    message: "关联并部署",
    description:
      "Link control choice, Render's: links (or unlinks) the group and deploys the build the service serves (a static site rebuilds) (w4/m740)",
  },
  "services.linkChoiceRebuild": {
    message: "关联并重新构建",
    description:
      "Link control choice, Render's: a build source's choice: links (or unlinks) the group and builds the source (w4/m740)",
  },
  "services.linkChoiceRebuildApply": {
    message: "关联、重新构建并在下次运行时应用",
    description:
      "Link control choice, Render's: a cron job's choice: links (or unlinks) the group, rebuilds, and the next run uses it (w4/m740)",
  },
  "services.linkChoiceApply": {
    message: "关联并在下次运行时应用",
    description:
      "Link control choice, Render's: a cron job's choice: links (or unlinks) the group and the next run uses it (w4/m740)",
  },
  "services.linkChoiceOnly": {
    message: "仅关联",
    description:
      "Link control choice, Render's: links (or unlinks) the group with no deploy; the service takes it at its next deploy (w4/m740)",
  },
  "services.unlinkChoiceRebuildDeploy": {
    message: "取消关联、重新构建并部署",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group, rebuilds the service and deploys it (w4/m740)",
  },
  "services.unlinkChoiceDeploy": {
    message: "取消关联并部署",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group and deploys the build the service serves (a static site rebuilds) (w4/m740)",
  },
  "services.unlinkChoiceRebuild": {
    message: "取消关联并重新构建",
    description:
      "Unlink dialog choice, Render's: a build source's choice: links (or unlinks) the group and builds the source (w4/m740)",
  },
  "services.unlinkChoiceRebuildApply": {
    message: "取消关联、重新构建并在下次运行时应用",
    description:
      "Unlink dialog choice, Render's: a cron job's choice: links (or unlinks) the group, rebuilds, and the next run uses it (w4/m740)",
  },
  "services.unlinkChoiceApply": {
    message: "取消关联并在下次运行时应用",
    description:
      "Unlink dialog choice, Render's: a cron job's choice: links (or unlinks) the group and the next run uses it (w4/m740)",
  },
  "services.unlinkChoiceOnly": {
    message: "仅取消关联",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group with no deploy; the service takes it at its next deploy (w4/m740)",
  },
  "services.envGroupDelete": {
    message: "删除",
    description: "Env-groups action: delete the group",
  },
  "services.envGroupDeleteConfirmTitle": {
    message: "删除 {name}？",
    description: "Env-group delete-confirmation dialog title",
  },
  "services.envGroupDeleteConfirmBody": {
    message: "该组将从所有关联到它的服务中移除。此操作无法撤销。",
    description: "Env-group delete-confirmation dialog body",
  },
  "services.envGroupCreateSuccess": {
    message: "已创建 {name}",
    description: "Toast on a successful env-group create",
  },
  "services.envGroupCreateError": {
    message: "无法创建 {name}",
    description: "Toast on a failed env-group create",
  },
  "services.envGroupDeleteSuccess": {
    message: "组已删除",
    description: "Toast on a successful env-group delete",
  },
  "services.envGroupDeleteError": {
    message: "无法删除该组",
    description: "Toast on a failed env-group delete",
  },
  "services.envGroupLinkSuccess": {
    message: "组已关联",
    description: "Toast on a successful env-group link",
  },
  "services.envGroupLinkError": {
    message: "无法关联该组",
    description: "Toast on a failed env-group link",
  },
  "services.envGroupUnlinkSuccess": {
    message: "组已取消关联",
    description: "Toast on a successful env-group unlink",
  },
  "services.envGroupUnlinkError": {
    message: "无法取消关联该组",
    description: "Toast on a failed env-group unlink",
  },
  "services.navSettings": {
    message: "设置",
    description: "Service-detail nav item (settings tab)",
  },
  "services.settingsNavigation": {
    message: "设置区块",
    description: "Accessible label for the service settings section navigation",
  },
  "services.settingsDescription": {
    message: "配置该服务的名称、实例规格及其他设置。",
    description: "Settings tab card description",
  },
  "services.generalTitle": {
    message: "常规",
    description:
      "Settings tab: first card heading, Render's 'General' section (w5/m52)",
  },
  "services.dataCenterHint": {
    message:
      "服务运行的位置。无论创建时指定了哪个区域，bex 的所有资源都在此数据中心运行。",
    description:
      "Hint under the service Settings → General card's read-only Data center row, which replaces Render's Region row (w10/m1021, ADR128)",
  },
  "services.editRowSave": {
    message: "保存更改",
    description:
      "Shared editable-field row: save button shown while editing (Render parity)",
  },
  "services.editRowCancel": {
    message: "取消",
    description: "Shared editable-field row: cancel button shown while editing",
  },
  "services.editRowOptional": {
    message: "可选",
    description:
      "Shared editable-field row: badge next to a label for an optional field",
  },
  "services.displayNameLabel": {
    message: "服务名称",
    description:
      "Settings tab row label for the mutable human-facing service name",
  },
  "services.displayNameHint": {
    message: "服务 ID 仍为 {id}；URL 和基础设施不会改变。",
    description:
      "Settings tab explanation that a display-name change preserves identity",
  },
  "services.displayNameEdit": {
    message: "编辑服务名称",
    description: "Accessible label for the service-name edit button",
  },
  "services.displayNameSuccess": {
    message: "服务已重命名为「{name}」。",
    description: "Toast after setDisplayName succeeds",
  },
  "services.displayNameCleared": {
    message: "自定义服务名称已清除。",
    description: "Toast after clearing displayName",
  },
  "services.displayNameRefreshFailed": {
    message:
      "已重命名为「{name}」，但页面刷新失败。请重试或重新加载以查看已保存的名称。",
    description:
      "Warning after a service rename committed but the page could not re-read the saved name; offers Try again",
  },
  "services.displayNameUnpublished": {
    message: "新名称已保存，但页面尚未显示。请在提示中重试或重新加载后再编辑。",
    description:
      "Why the service name row is locked after a rename saved but its re-read failed",
  },
  "services.displayNameError": {
    message: "无法重命名服务，请重试。",
    description: "Toast after setDisplayName fails",
  },
  "services.settingsInstanceType": {
    message: "计算套餐",
    description: "Settings tab row label for the App's current plan/tier",
  },
  "services.settingsNoInstanceType": {
    message: "未设置计算套餐",
    description: "Settings tab state for an untiered (bare-CR) App",
  },
  "services.settingsUpdate": {
    message: "更新",
    description: "Settings tab link to the compute-plan picker",
  },
  "services.settingsMaxShutdownDelay": {
    message: "最大关闭延迟",
    description: "Settings row label for the graceful SIGTERM window",
  },
  "services.settingsMaxShutdownDelayHint": {
    message: "收到 SIGTERM 后等待 1–300 秒再强制停止进程（默认 30 秒）。",
    description: "Settings row help for the shutdown-delay range",
  },
  "services.maxShutdownDelayDiskReason": {
    message: "挂载了持久磁盘的服务无法更改关闭延迟。",
    description:
      "Settings hint replacing the range on a service with a disk (Render's rule, render.com/docs/disks); a link to the Disk tab follows",
  },
  "services.maxShutdownDelayDiskLink": {
    message: "查看磁盘",
    description:
      "Link after maxShutdownDelayDiskReason to the service's Disk tab",
  },
  "services.maxShutdownDelayEdit": {
    message: "编辑最大关闭延迟",
    description: "Accessible label for the shutdown-delay edit button",
  },
  "services.maxShutdownDelaySuccess": {
    message: "最大关闭延迟已更新，新的部署已开始。",
    description: "Toast after setMaxShutdownDelay succeeds",
  },
  "services.maxShutdownDelayRangeError": {
    message: "请输入 {min} 到 {max} 之间的整数秒数。",
    description:
      "Inline validation message for a max shutdown delay outside 1–300 or not a whole number (w4/494)",
  },
  "services.maxShutdownDelayError": {
    message: "无法更新最大关闭延迟。",
    description: "Toast after setMaxShutdownDelay fails",
  },
  "services.settingsHealthChecksTitle": {
    message: "健康检查",
    description: "Settings tab: Health Checks section card title",
  },
  "services.settingsHealthChecksDescription": {
    message: "配置 bex 定期轮询以监控服务的 HTTP 路径。",
    description: "Settings tab: Health Checks section card description",
  },
  "services.settingsHealthCheckPath": {
    message: "健康检查路径",
    description: "Settings tab: health-check path row label",
  },
  "services.settingsHealthCheckPathHint": {
    message:
      "bex 用来判断服务是否健康的 HTTP 路径，需在 5 秒内返回 2xx 或 3xx；连续失败 60 秒会重启实例，因此请指向低成本路由。留空则只检查进程是否在端口上监听 —— 当服务没有可以低成本返回 2xx 的路由时，应当留空。",
    description: "Settings tab: health-check path row hint text",
  },
  "services.settingsHealthCheckPathPlaceholder": {
    message: "留空 —— 仅检查端口",
    description: "Settings tab: health-check path input placeholder",
  },
  "services.settingsHealthCheckPathEdit": {
    message: "编辑健康检查路径",
    description:
      "Settings tab: accessible label for the health-check path edit-pencil button",
  },
  "services.healthCheckPathSuccess": {
    message: "健康检查路径已更新，新的部署已开始。",
    description: "Toast after setHealthCheckPath succeeds",
  },
  "services.healthCheckPathError": {
    message: "无法更新健康检查路径。",
    description: "Toast after setHealthCheckPath fails",
  },
  "services.settingsPortTitle": {
    message: "端口",
    description: "Settings tab: Port section card title",
  },
  "services.settingsPortDescription": {
    message: "容器监听的端口。bex 将流量路由到该端口，并以 $PORT 注入。",
    description: "Settings tab: Port section card description",
  },
  "services.settingsPort": {
    message: "端口",
    description: "Settings tab: service port row label",
  },
  "services.settingsPortHint": {
    message:
      "容器监听的端口（默认 {port}）。bex 将流量路由到该端口并以 $PORT 注入。服务上的 PORT 环境变量会覆盖此设置，与 Render 一致。保存会触发一次新的部署并重启实例。",
    description: "Settings tab: service port row hint text",
  },
  "services.settingsPortDetected": {
    message: "检测到：{port}",
    description:
      "Settings tab: port placeholder for a service whose serving port bex detected from the listener its process binds, while it names no port of its own (w8/338)",
  },
  "services.settingsPortDetectedHint": {
    message:
      "bex 检测到服务在端口 {port} 上监听，并将流量路由到该端口。$PORT 保持为 {defaultPort}，与 Render 一致。输入一个端口即可改为指定该端口：bex 会将流量路由到它并以 $PORT 注入。保存会触发一次新的部署并重启实例。",
    description:
      "Settings tab: service port row hint for a service serving on a detected port; PORT stays the default (w8/177, w8/267, w8/338)",
  },
  "services.settingsPortImageHint": {
    message:
      "该服务的端口来自其镜像的 EXPOSE 声明。在此设置端口即选择主监听端口——bex 路由、健康检查并以 $PORT 注入的端口——镜像声明的其他 TCP 端口仍保持发布。清空即重新使用镜像的端口。保存会触发一次新的部署并重启实例。",
    description:
      "Settings tab: service port row hint for an image-port service (a Docker-built or prebuilt-image web or private service) whose ports come from its image's EXPOSE instructions; a blank port returns it to the image's (w6/m148, w4/m243, w4/m323)",
  },
  "services.settingsPortEdit": {
    message: "编辑端口",
    description:
      "Settings tab: accessible label for the service port edit-pencil button",
  },
  "services.portRangeError": {
    message: "请输入 {min} 到 {max} 之间的端口。",
    description:
      "Validation message for a port outside the range the container can bind",
  },
  "services.portSuccess": {
    message: "端口已更新，正在进行新的部署。",
    description: "Toast after setPort succeeds",
  },
  "services.portError": {
    message: "无法更新端口。",
    description: "Toast after setPort fails",
  },
  "services.settingsNotificationsTitle": {
    message: "通知",
    description: "Settings tab: Notifications section card title",
  },
  "services.settingsNotificationsDescription": {
    message: "选择要接收的此服务部署通知。",
    description: "Settings tab: Notifications section card description",
  },
  "services.notificationsLabel": {
    message: "服务通知",
    description: "Settings tab: service notification policy label",
  },
  "services.notificationsHint": {
    message: "设置你要接收的此服务通知。此设置会覆盖工作区的默认设置。",
    description:
      "Settings tab: the service notification row's help, Render's words for every type but a cron job (w1/m1125)",
  },
  "services.notificationsLabelCron": {
    message: "定时任务通知",
    description:
      "Settings tab: a cron job's notification row label, Render's \"Cron Job Notifications\" (w1/m1125)",
  },
  "services.notificationsHintCron": {
    message: "设置你要接收的此定时任务通知。此设置会覆盖工作区的默认设置。",
    description:
      "Settings tab: a cron job's notification row help, Render's words (w1/m1125)",
  },
  "services.notificationsEdit": {
    message: "编辑服务通知",
    description: "Accessible label for the service-notifications edit button",
  },
  "services.notificationsEditCron": {
    message: "编辑定时任务通知",
    description:
      "Accessible label for a cron job's notification row edit button (w1/m1125)",
  },
  "services.notificationsOptionDefault": {
    message: "使用工作区默认设置（{level}）",
    description:
      "Service notification option: inherit workspace default; {level} is the workspace's saved level (e.g. Only failure notifications)",
  },
  "services.notificationsOptionDefaultUnknown": {
    message: "使用工作区默认设置",
    description:
      "Service notification option: inherit workspace default, while the workspace level is loading or unreadable",
  },
  "services.notificationsOptionAll": {
    message: "所有通知",
    description: "Service notification option: all lifecycle mail",
  },
  "services.notificationsOptionFailure": {
    message: "仅失败通知",
    description: "Service notification option: failures only",
  },
  "services.notificationsOptionNone": {
    message: "无",
    description: "Service notification option: no mail",
  },
  "services.notificationsSuccess": {
    message: "服务通知设置已更新。",
    description: "Toast after notification policy update succeeds",
  },
  "services.notificationsError": {
    message: "无法更新服务通知设置。",
    description: "Toast after notification policy update fails",
  },
  "services.notifyOnFailLabel": {
    message: "部署失败通知",
    description: "Settings tab: notifyOnFail row label",
  },
  "services.notifyOnFailHint": {
    message:
      "默认遵循每位成员自己的通知偏好；你可以为此服务单独强制开启或关闭。",
    description: "Settings tab: notifyOnFail row hint text",
  },
  "services.notifyOnFailOptionDefault": {
    message: "使用成员偏好",
    description: "notifyOnFail select option: default",
  },
  "services.notifyOnFailOptionNotify": {
    message: "始终通知",
    description: "notifyOnFail select option: notify",
  },
  "services.notifyOnFailOptionIgnore": {
    message: "从不通知",
    description: "notifyOnFail select option: ignore",
  },
  "services.notifyOnFailSuccess": {
    message: "通知设置已更新。",
    description: "Toast after setNotifyOnFail succeeds",
  },
  "services.notifyOnFailError": {
    message: "无法更新通知设置。",
    description: "Toast after setNotifyOnFail fails",
  },
  "services.planPickerTitle": {
    message: "计算套餐",
    description:
      "Accessible name of the Compute section's plan cards, shown after Edit (w6/m483)",
  },
  "services.computeTitle": {
    message: "计算",
    description:
      "Compute page: title of the section holding the service's compute plan (Render: 'Under Compute, click Edit', w6/m483)",
  },
  "services.computeStaticSiteNoPlan": {
    message: "静态站点不运行计算实例，因此没有计算套餐。",
    description:
      "Compute page: a static site's Compute section in place of its plan and Edit; bex-api refuses a static site a plan (w4/840)",
  },
  "services.computePlanEdit": {
    message: "编辑",
    description:
      "Compute section button that opens the compute plan cards (w6/m483)",
  },
  "services.planPickerFreeGroup": {
    message: "免费",
    description:
      "Plan-picker section label separating the Free tier from paid tiers",
  },
  "services.planPickerFreeSmtp": {
    message: "免费服务无法通过 SMTP 端口 25、465 或 587 发送邮件。",
    description:
      "Plan picker note under the Free group: free instances are refused outbound SMTP, as on Render (w8/m127)",
  },
  "services.planPickerFreeLimits": {
    message:
      "免费实例在闲置一段时间后会休眠，不支持 SSH 访问、扩缩容、一次性作业或持久磁盘。",
    description:
      "Render's Free note on the web service plan pickers (its `freePlanNotice` for servers, without Render's \"one-off jobs\", which bex does not offer): beside the Free group's SMTP note on the Compute page, above the plan list on the create page with Free chosen (w4/m727)",
  },
  "services.freeSpinDownNotice": {
    message: "你的免费实例会在闲置时休眠，这可能使请求延迟 50 秒或更久。",
    description:
      "Render's notice at the top of a Free, not suspended web service's Events and Deploys pages (component `qN` in Render's dashboard bundle, w4/m727)",
  },
  "services.freeSpinDownUpgrade": {
    message: "立即升级",
    description:
      "The spin-down notice's action, Render's \"Upgrade now\": opens the service's Compute page (w4/m727)",
  },
  "services.freeUsageNotice": {
    message: "查看{link}。",
    description:
      "Render's notice on a Free service's Settings → General, under its compute plan. {link} is services.freeUsageNoticeLink, a link to the Billing page's included usage. Render's sentence goes on \", or learn about free service limits\" with a link to its Free docs page, which bex's docs do not have yet (w4/m727)",
  },
  "services.freeUsageNoticeLink": {
    message: "剩余免费额度",
    description:
      "The link in services.freeUsageNotice, Render's \"remaining free usage\": the Billing page's included usage (w4/m727)",
  },
  "services.planPickerPaidSmtp": {
    message:
      "付费服务可以通过端口 587 或 2525（使用 STARTTLS）发送邮件。所有规格均无法使用端口 25 和 465。",
    description:
      "Plan picker note under the Paid group: outbound SMTP ports paid services may use (w8/m127)",
  },
  "services.planPickerLegacyFreeWorker": {
    message:
      "此后台工作进程仍在使用免费套餐，后台工作进程现已不再提供该套餐。它会继续运行。改选付费计算套餐后将无法切回免费套餐。",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredWorker": {
    message:
      "此后台工作进程没有计算套餐，后台工作进程现已不再提供免费套餐。它会继续运行。选择付费计算套餐即可为它设定计算套餐。",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerLegacyFreePrivateService": {
    message:
      "此私有服务仍在使用免费套餐，私有服务现已不再提供该套餐。它会继续运行。改选付费计算套餐后将无法切回免费套餐。",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredPrivateService": {
    message:
      "此私有服务没有计算套餐，私有服务现已不再提供免费套餐。它会继续运行。选择付费计算套餐即可为它设定计算套餐。",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerLegacyFreeCronJob": {
    message:
      "此定时任务仍在使用免费套餐，定时任务现已不再提供该套餐。它会继续运行。改选付费计算套餐后将无法切回免费套餐。",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredCronJob": {
    message:
      "此定时任务没有计算套餐，定时任务现已不再提供免费套餐。它会继续运行。选择付费计算套餐即可为它设定计算套餐。",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerPaidGroup": {
    message: "付费",
    description: "Plan-picker section label for the paid tier ladder",
  },
  "services.planCurrent": {
    message: "当前",
    description:
      "Plan picker: badge on the instance type the service is on now",
  },
  "services.planPickerCancel": {
    message: "取消",
    description: "Plan-picker footer button: discard the selection",
  },
  "services.planPickerSave": {
    message: "保存",
    description:
      'Compute section footer button: confirm the plan change ("Select a new compute plan and click Save", render.com/docs/compute-plans)',
  },
  "services.reviewComputeLead": {
    message: "检查你选择的计算。",
    description:
      "Service and cron job plan review: the lead of a compute plan change's review (Render's copy, w3/132)",
  },
  "services.reviewAdditionalInstances": {
    message: "额外实例",
    description:
      "Service plan review: label of the line item pricing every fixed instance beyond the first (Render's copy, w3/132)",
  },
  "services.reviewInstanceCount_other": {
    message: "{count} 个实例",
    description:
      "Service plan review: the Additional instances line's figure, the count of instances beyond the first (Render's copy, w3/132)",
  },
  "services.reviewUpdateCompute": {
    message: "更新计算",
    description:
      "Service and cron job plan review: the button that applies a compute plan change (Render's copy, w3/132)",
  },
  "services.reviewPreDeployDisabled": {
    message: "改用免费计算套餐会停用服务的预部署命令（仅付费计算套餐可用）。",
    description:
      "Service plan review: the warning shown when a paid service with a pre-deploy command moves to Free, which clears the command (Render's copy, its ServerUpdatePlan dialog, w4/762)",
  },
  "services.instanceTypePausedReason": {
    message: "“{name}”暂不可用，请选择 {largest} 或更小的计算套餐。",
    description:
      "A paused compute plan's tooltip and screen-reader reason, composed in the dashboard's language from the tier and the largest still offered; matches bex-api's English unavailableReason (w4/552)",
  },
  "services.createFieldPlanCronHint": {
    message:
      "定时任务仅在运行期间按秒计费。每个定时任务每月最低收费 ${minimum}。",
    description:
      "Under the create form's compute plans for a cron job, which are priced per minute of run time (w4/546); minimum is the cron job minimum in USD without the currency symbol (w9/m448)",
  },
  "services.planPickerSuccess": {
    message: "计算套餐已更新为 {name}",
    description: "Toast on a successful plan change",
  },
  "services.planPickerError": {
    message: "无法更新计算套餐，请重试。",
    description: "Toast on a failed plan change",
  },
  "services.planPickerErrorTitle": {
    message: "无法加载计算套餐",
    description: "Plan-picker error state title (instanceTypes query failed)",
  },
  "services.planPickerErrorBody": {
    message: "对 bex-api 的请求失败。请检查网络连接后重试。",
    description: "Plan-picker error state body",
  },
  "services.domainsTitle": {
    message: "自定义域名",
    description: "Settings tab custom-domains section title",
  },
  "services.domainsDescription": {
    message: "将你拥有的自定义域名指向此服务。",
    description: "Settings tab custom-domains section description",
  },
  "services.domainColName": {
    message: "名称",
    description: "Custom-domains table column header (the FQDN)",
  },
  "services.domainColVerified": {
    message: "验证状态",
    description: "Custom-domains table column header (DNS verification)",
  },
  "services.domainColCertificate": {
    message: "证书状态",
    description:
      "Custom-domains table column header (TLS certificate serving state)",
  },
  "services.domainColActions": {
    message: "操作",
    description:
      "Custom-domains table actions column header (screen-reader only)",
  },
  "services.domainVerified": {
    message: "已验证",
    description:
      "Custom-domains status badge: DNS or TLS verification is complete",
  },
  "services.domainWaitingForDns": {
    message: "等待 DNS",
    description:
      "Custom-domains Verified Status badge while the traffic DNS record does not point at the service yet (Render's word, w4/m968)",
  },
  "services.domainVerificationError": {
    message: "验证错误",
    description:
      "Custom-domains Verified Status badge once a check found a conflicting record or left the domain unverified (Render's word, w4/m968)",
  },
  "services.domainWaitingForVerification": {
    message: "等待验证",
    description:
      "Custom-domains Certificate Status badge while the domain's DNS is not verified (Render's word, w4/m968)",
  },
  "services.domainCertPending": {
    message: "证书待签发",
    description:
      "Custom-domains Certificate Status badge while the TLS certificate is being issued (Render's word, w4/m968)",
  },
  "services.domainCertIssued": {
    message: "证书已签发",
    description:
      "Custom-domains Certificate Status badge once the TLS certificate is issued (Render's word, w4/m968)",
  },
  "services.domainCertError": {
    message: "证书错误",
    description:
      "Custom-domains Certificate Status badge when TLS issuance failed (Render's word, w4/m968)",
  },
  "services.domainVerify": {
    message: "验证",
    description:
      "Tooltip of a custom domain's Verify control and the DNS details' button, on an unverified domain (Render's word, w4/m968)",
  },
  "services.domainRetryVerification": {
    message: "重试验证",
    description:
      "Tooltip of a custom domain's Verify control and the DNS details' button once verification or the certificate failed (Render's words, w4/m968)",
  },
  "services.domainVerifying": {
    message: "正在验证...",
    description:
      "Tooltip of a custom domain's Verify control while its check runs (Render's word, w4/m968)",
  },
  "services.domainVerifyAria": {
    message: "{action} ({domain})",
    description:
      "Accessible name of a custom domain's Verify control: its tooltip (Verify, Retry Verification or Verifying...) and the domain it checks (w4/m968)",
  },
  "services.domainViewDnsDetails": {
    message: "查看 DNS 详情",
    description:
      "Custom-domain row menu item that opens the domain's DNS details (Render's words, w4/m968)",
  },
  "services.domainRemove": {
    message: "移除域名",
    description:
      "Custom-domain row menu item that removes the domain; absent on the redirecting half of a www/apex pair (Render's words, w4/m968)",
  },
  "services.domainDnsRecordsTitle": {
    message: "自定义域名 DNS 记录",
    description:
      "Title of a verified custom domain's DNS details dialog (Render's words, w4/m968)",
  },
  "services.domainDnsVerifyTitle": {
    message: "添加自定义域名",
    description:
      "Title of the Add Custom Domain dialog and of an unverified custom domain's DNS details (Render's words, w4/m968, w4/m989)",
  },
  "services.domainDnsVerifyDescription": {
    message: "为你的服务验证新域名。",
    description:
      "Description of the Add Custom Domain dialog and of an unverified custom domain's DNS details (Render's words, w4/m968, w4/m989)",
  },
  "services.domainClose": {
    message: "关闭",
    description:
      "Button closing a custom domain's DNS details dialog (w4/m968)",
  },
  "services.domainNotVerifiedNotice": {
    message: "无法验证 {name}",
    description:
      "DNS details notice once a check left the domain unverified; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCheckRecords": {
    message:
      "请检查你的 DNS 记录是否正确，并按照 {aaaa} 和 {caa} 的特别说明操作。",
    description:
      "DNS details troubleshooting line; aaaa and caa are links to the custom-domains docs (Render's words, w4/m968)",
  },
  "services.domainAaaaRecords": {
    message: "AAAA 记录",
    description:
      "Link text inside services.domainCheckRecords to the docs on AAAA records (w4/m968)",
  },
  "services.domainCaaRecords": {
    message: "CAA 记录",
    description:
      "Link text inside services.domainCheckRecords to the docs on CAA records (w4/m968)",
  },
  "services.domainPropagationSupport": {
    message:
      "DNS 更改可能需要 24 小时或更长时间才能{propagate}。如果问题仍然存在，请{support}。",
    description:
      "DNS details troubleshooting line after a failed check (Render's words, w4/m968)",
  },
  "services.domainPropagateLink": {
    message: "生效",
    description:
      "Link text for {propagate} in the DNS details line; opens the custom-domains docs section on speeding up verification (w4/848)",
  },
  "services.domainPropagation": {
    message: "DNS 更改可能需要 24 小时或更长时间才能生效。",
    description:
      "DNS details notice, in bold, while a domain waits for its DNS (Render's words, w4/m968)",
  },
  "services.domainReturnAnyTime": {
    message: "你可以随时返回此页面完成验证。",
    description:
      "DNS details notice while a domain waits for its DNS (Render's words, w4/m968)",
  },
  "services.domainVerifiedNotice": {
    message: "已验证 {name}",
    description:
      "DNS details notice once the domain is verified; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertFailedNotice": {
    message: "无法为 {name} 签发证书",
    description:
      "DNS details notice when TLS issuance failed; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertIssuingNotice": {
    message: "正在为 {name} 签发证书",
    description:
      "DNS details notice while the TLS certificate is issued; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertIssuedNotice": {
    message: "已为 {name} 签发证书",
    description:
      "DNS details notice once the TLS certificate is issued; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainReadDocs": {
    message: "阅读文档",
    description:
      "Button in a DNS details notice that opens the custom-domains docs (Render's words, w4/m968)",
  },
  "services.domainRemoveTitle": {
    message: "移除自定义域名",
    description:
      "Title and confirm button of the typed custom-domain removal (Render's words, w4/m968)",
  },
  "services.domainRemoveVerifyingSupport": {
    message: "如果此域名的验证等待时间异常长，请在移除前{support}。",
    description:
      "Removal dialog, an unverified domain: first line (Render's words, w4/m968)",
  },
  "services.domainRemoveVerifyingDelay": {
    message:
      "验证你的 DNS 记录可能需要 24 小时或更长时间。移除后再重新添加域名可能会延迟这一过程。",
    description:
      "Removal dialog, an unverified domain: second line (Render's words, w4/m968)",
  },
  "services.domainRemoveIssuingSupport": {
    message: "如果此域名的 TLS 证书等待时间异常长，请在移除前{support}。",
    description:
      "Removal dialog, a verified domain whose certificate is not issued: first line (Render's words, w4/m968)",
  },
  "services.domainRemoveIssuingDelay": {
    message:
      "签发证书可能需要一小时或更长时间。移除后再重新添加域名可能会延迟这一过程。",
    description:
      "Removal dialog, a verified domain whose certificate is not issued: second line (Render's words, w4/m968)",
  },
  "services.domainRemoveConfirmNamed": {
    message: "确定要移除域名 {name} 吗？",
    description:
      "Removal dialog, a domain not yet serving: last line; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainRemoveStopsServing": {
    message: "bex 将停止处理 {name} 的所有请求。",
    description:
      "Removal dialog, a domain with an issued certificate: first line; name is the domain, in bold (Render's words with bex for Render, w4/m968)",
  },
  "services.domainRemoveConfirm": {
    message: "确定要移除此域名吗？",
    description:
      "Removal dialog, a domain with an issued certificate: last line (Render's words, w4/m968)",
  },
  "services.domainRemovePartner": {
    message: "重定向到此域名的 {sibling} 也会一并移除。",
    description:
      "Removal dialog, a domain whose auto-added www/apex partner redirects to it: bex-api removes the partner too; sibling is the partner, in bold (w4/m968)",
  },
  "services.domainRemoveDnsAdvice": {
    message: "出于安全考虑，建议你同时删除此域名指向 bex 的所有 DNS 记录。",
    description:
      "Removal dialog: the advice to remove the domain's DNS records (Render's words with bex for Render, w4/m968)",
  },
  "services.domainRemoveSudoPrompt": {
    message: "在下方输入 {phrase} 以确认。",
    description:
      "Removal dialog: the instruction naming the exact sudo remove <name> phrase (rendered bold by SudoCommandField, w4/m968)",
  },
  "services.domainCertRefreshRequested": {
    message: "已请求刷新 {name} 的证书",
    description:
      "Toast when Verify on a verified domain asked for its certificate again (Render's words, w4/m968)",
  },
  "services.domainCertRefreshError": {
    message: "无法刷新 {name} 的证书。要重试吗？",
    description:
      "Toast when Verify on a verified domain failed (Render's words, w4/m968)",
  },
  "services.domainsLoadError": {
    message: "抱歉，无法加载此服务的自定义域名。请刷新页面重试。",
    description:
      "Custom-domains section when the list cannot be read (Render's words, w4/m968)",
  },
  "services.domainActionsMenu": {
    message: "{domain} 的操作",
    description: "Accessible label for the per-domain actions trigger",
  },
  "services.domainCancel": {
    message: "取消",
    description: "Custom-domains dialog cancel button",
  },
  "services.domainAdd": {
    message: "添加自定义域名",
    description: "Custom-domains button to open the add-domain dialog",
  },
  "services.domainPlaceholder": {
    message: "www.example.com",
    description: "Add-domain FQDN input placeholder",
  },
  "services.domainInvalid": {
    message: "必须是有效的域名",
    description:
      "Add Custom Domain validation message for a name that is not a domain (Render's words, w4/m989)",
  },
  "services.domainAddButton": {
    message: "添加域名",
    description: "Add-domain dialog submit button",
  },
  "services.domainStepChooseName": {
    message: "选择域名",
    description:
      "First step of the Add Custom Domain stepper (Render's words, w4/m989)",
  },
  "services.domainStepAddDns": {
    message: "添加 DNS 记录",
    description:
      "Second step of the Add Custom Domain stepper, shown in an unverified domain's DNS details (Render's words, w4/m989)",
  },
  "services.domainSetupProgress": {
    message: "域名设置进度",
    description:
      "Accessible name of the Add Custom Domain stepper (Render's words, w4/m989)",
  },
  "services.domainStepCompleted": {
    message: "已完成",
    description:
      "Screen-reader note after a completed step of the Add Custom Domain stepper (w4/m989)",
  },
  "services.domainNameLabel": {
    message: "域名",
    description:
      "Label of the Add Custom Domain dialog's field (Render's words, w4/m989)",
  },
  "services.domainRequired": {
    message: "必填",
    description:
      "Add Custom Domain validation message for an empty field (Render's word, w4/m989)",
  },
  "services.domainRedirectPreview": {
    message: "bex 会将 {from} {redirect}到 {to}",
    description:
      "Add Custom Domain dialog, before submit, for an apex or www name: the www/apex redirect the add will create; redirect is services.domainRedirectLink, linked to the custom-domains docs, and from and to are domain names (Render's words with bex for Render, w4/m989)",
  },
  "services.domainRedirectLink": {
    message: "重定向",
    description:
      "The linked verb inside services.domainRedirectPreview (Render's word, w4/m989)",
  },
  "services.domainPairRecords": {
    message: "要验证你的根域名和 {www} 子域名，你需要添加以下两条 DNS 记录。",
    description:
      "DNS details of a www/apex pair not yet verified: the line above both domains' records; www is the word www in code style (Render's words, w4/m989)",
  },
  "services.domainPairRecordsVerified": {
    message: "我们已通过以下两条 DNS 记录验证了你的根域名和 {www} 子域名。",
    description:
      "DNS details of a verified www/apex pair: the line above both domains' records; www is the word www in code style (Render's words, w4/m989)",
  },
  "services.domainSearch": {
    message: "搜索域名",
    description:
      "Custom Domains list: the search field's placeholder and name (Render's words, w4/m989)",
  },
  "services.domainSearchClear": {
    message: "清除搜索",
    description:
      "Custom Domains list: the search field's clear button, for assistive tech (w4/m989)",
  },
  "services.domainNoMatch": {
    message: "没有与你的搜索匹配的域名。",
    description:
      "Custom Domains list when the search matches no domain (Render's words, w4/m989)",
  },
  "services.domainResetSearch": {
    message: "重置搜索",
    description:
      "Custom Domains list: the link that clears a search that matched nothing (Render's words, w4/m989)",
  },
  "services.domainAddPairSuccess": {
    message: "已添加 {name} 和 {sibling}",
    description:
      "Toast on a custom-domain add that auto-paired its www/apex sibling (w4/618)",
  },
  "services.domainAddSuccess": {
    message: "已添加 {name}",
    description: "Toast on a successful custom-domain add",
  },
  "services.domainAddError": {
    message: "无法添加 {name}",
    description: "Toast on a failed custom-domain add",
  },
  "services.domainAddConflict": {
    message: "{name} 已被另一个服务使用",
    description:
      "Toast when a custom-domain add is rejected because the host is registered on another service (409)",
  },
  "services.domainAddConflictHolder": {
    message: "此域名已在 {service} 上使用。请先从该服务中删除它，然后重试。",
    description:
      "Inline error in the Add Custom Domain dialog when another service in the workspace already holds the domain (Render's sentence); {service} is that service's name, linked to its page",
  },
  "services.domainAddReserved": {
    message: "{name} 是平台保留的主机名",
    description:
      "Toast when a custom-domain add is rejected because the host is a platform-owned name (400)",
  },
  "services.domainAddOwnPlatformHost": {
    message: "{name} 已是该服务自己的平台子域名，不能作为自定义域名添加",
    description:
      "Toast when a custom-domain add names the service's own platform subdomain (400 CUSTOM_DOMAIN_OWN_PLATFORM_HOST, w4/558)",
  },
  "services.domainAddPaymentRequired": {
    message:
      "添加 {name} 将超出你的套餐包含的自定义域名数量。请先添加付款方式。",
    description:
      "Inline error in the Add Custom Domain dialog when the add would be charged past the plan's included custom domains and the workspace has no payment method (402 payment_info_required, w33/m919); followed by an Open Billing link",
  },
  "services.domainLimitBanner": {
    message: "你已使用工作区套餐包含的 {used} 个{customDomains}。",
    description:
      "Render's Custom Domains usage line once every included domain is used (w4/m967); {used} is the bold 'N / N', {customDomains} the linked domainLimitDocsLink",
  },
  "services.domainLimitBannerExtra": {
    message:
      "你已使用工作区套餐包含的 {used} 个{customDomains}，另有 {extra} 个额外域名。",
    description:
      "Usage line with domains past the plan while bex charges none for them (w4/m967); {extra} is how many more, bold",
  },
  "services.domainLimitBannerExtraPriced": {
    message:
      "你已使用工作区套餐包含的 {used} 个{customDomains}，另有 {extra} 个额外域名，每个每月 {price}。",
    description:
      "Usage line with domains past the plan and their price (w4/m967); {price} is a dollar amount like $0.175, bold",
  },
  "services.domainLimitDocsLink": {
    message: "自定义域名",
    description:
      "Link text inside the custom-domain usage line, to the custom domains docs (w4/m967)",
  },
  "services.domainLimitHelp": {
    message: "关于自定义域名用量",
    description:
      "Accessible name of the help button beside the custom-domain usage line (w4/m967)",
  },
  "services.domainLimitWorkspace": {
    message: "此工作区",
    description:
      "Popover title when the workspace's name is not loaded (w4/m967)",
  },
  "services.domainLimitServicesHeading": {
    message: "以下服务有自定义域名：",
    description:
      "Custom-domain popover: heading of the list of services that have custom domains (w4/m967)",
  },
  "services.domainLimitServiceCount_other": {
    message: "（{count} 个域名）",
    description:
      "Custom-domain popover: how many custom domains a listed service has (w4/m967)",
  },
  "services.domainLimitMoreServices": {
    message: "以及更多服务",
    description:
      "Custom-domain popover: shown after the first ten services (w4/m967)",
  },
  "services.domainLimitPrice": {
    message: "额外的自定义域名每月 {price}。",
    description:
      "Custom-domain popover: what each domain past the plan costs; {price} is a dollar amount, bold (w4/m967)",
  },
  "services.domainLimitUpgrade": {
    message: "升级工作区套餐以包含更多域名。",
    description: "Custom-domain popover on Hobby and Pro (w4/m967)",
  },
  "services.domainAdditionalChargesTitle": {
    message: "额外费用",
    description:
      "Add Custom Domain dialog: heading of Render's Additional Charges box (w4/m967)",
  },
  "services.domainAdditionalCharges": {
    message:
      "你已使用工作区套餐包含的 {used} 个自定义域名。添加此域名每月将收费 {price}。",
    description:
      "Add Custom Domain dialog: the domain about to be added will be charged; {used} is the bold 'N / N', {price} a dollar amount (w4/m967)",
  },
  "services.domainRefusedPayment": {
    message: "你的工作区需要支付方式才能添加更多自定义域名。",
    description:
      "Replaces the Add button when an add would need a payment method (PAYMENT_METHOD_REQUIRED, w4/m967); followed by an Open Billing link",
  },
  "services.domainRefusedBilling": {
    message: "目前无法为你的工作区计费更多自定义域名。",
    description:
      "Replaces the Add button when billing refuses an add (BILLING_BLOCKED, w4/m967); followed by an Open Billing link",
  },
  "services.domainRefusedPaymentAdmin": {
    message: "要添加更多自定义域名，请先为工作区添加银行卡。",
    description:
      "Popover of a refused Add Custom Domain button, to a billing manager: a payment method is needed (w4/m967)",
  },
  "services.domainRefusedPaymentMember": {
    message: "要添加更多自定义域名，请让工作区管理员添加支付方式。",
    description:
      "Popover of a refused Add Custom Domain button, to a member who cannot manage billing (w4/m967)",
  },
  "services.domainRefusedPaymentCta": {
    message: "添加银行卡",
    description:
      "Button in the refused-add popover that opens Billing to add a card (w4/m967)",
  },
  "services.domainRefusedBillingAdmin": {
    message:
      "目前无法为你的工作区计费更多自定义域名。请检查计费设置；如果问题持续，请{support}。",
    description:
      "Popover of a refused Add Custom Domain button under billing enforcement, to a billing manager (w4/m967)",
  },
  "services.domainRefusedBillingMember": {
    message:
      "目前无法为你的工作区计费更多自定义域名。请让工作区管理员检查计费设置。",
    description:
      "Popover of a refused Add Custom Domain button under billing enforcement, to a member (w4/m967)",
  },
  "services.domainRefusedBillingCta": {
    message: "查看计费",
    description:
      "Button in the refused-add popover that opens Billing (w4/m967)",
  },
  "services.domainDeletePairSuccess": {
    message: "已移除 {name} 和 {sibling}",
    description:
      "Toast on a custom-domain delete that also removed its auto-paired sibling (w4/618)",
  },
  "services.domainDeleteSuccess": {
    message: "已移除 {name}",
    description: "Toast on a successful custom-domain delete",
  },
  "services.domainDeleteError": {
    message: "无法移除 {name}",
    description: "Toast on a failed custom-domain delete",
  },
  "services.domainPropagateNote": {
    message: "DNS 与 TLS 证书会在后台生效。",
    description:
      "Toast description after a custom-domain add (async convergence)",
  },
  "services.domainDnsSubdomainGuidance": {
    message:
      "请在 {zone} 区域于你的 DNS 服务商处创建此记录。主机名相对于该区域。记录生效后，验证与 TLS 证书会自动完成。",
    description: "子域名 DNS 记录上方的说明——点名 Host 相对的区域（w4/092）",
  },
  "services.domainDnsWildcardChallenge": {
    message: "通配符域名还需要这条记录，bex 才能为该域名签发并续期 TLS 证书。",
    description:
      "Above a wildcard custom domain's second DNS record, its _acme-challenge CNAME (w4/m326; Render's docs say it enables certificate issuance and renewal)",
  },
  "services.domainDnsApexFallback": {
    message:
      "不支持 ALIAS/ANAME 或 CNAME flattening？可改为 @ 创建这条 A 记录，它将根域名指向 bex 的负载均衡器 IP。",
    description:
      "A-record fallback under an apex domain's DNS instructions, shown with the one committed edge address, bex's load balancer IP, as Render's DNS pages name 216.24.57.1 (w4/740)",
  },
  "services.domainDnsAaaaHint": {
    message:
      "请删除域名下所有现有的 AAAA（IPv6）记录，以确保流量和证书验证能够到达 bex。",
    description:
      "Under every custom domain's DNS records: Render's DNS guides tell tenants to remove existing AAAA records (w6/237; the bex-domains CLI skill says the same)",
  },
  "services.domainDnsCaaHint": {
    message:
      "如果你的域名配置了 CAA 记录，请为 bex 的证书颁发机构添加记录：Let's Encrypt（letsencrypt.org）和 Google Trust Services（pki.goog）。通配符域名还需要为每个机构各添加一条 issuewild 记录。",
    description:
      "Under every custom domain's DNS records: the CAA values bex's two certificate authorities need, as Render's custom-domains page names its own (w21/m618; the bex-domains CLI skill says the same)",
  },
  "services.domainDnsApexGuidance": {
    message:
      "顶级域名无法使用普通 CNAME —— 请在 {zone} 区域创建此 ALIAS/ANAME（或 CNAME flattening）记录（@ 表示区域 apex）。记录生效后，验证与 TLS 证书会自动完成，bex 也会为你配置 www ↔ 顶级域名之间的重定向。",
    description: "顶级域名 DNS 记录上方的说明——点名 Host 相对的区域（w4/092）",
  },
  "services.domainRecordType": {
    message: "类型",
    description: "Label for the DNS record type field (CNAME/ALIAS)",
  },
  "services.domainRecordHost": {
    message: "主机",
    description: "Label for the DNS record host/name field",
  },
  "services.domainRecordTarget": {
    message: "目标",
    description: "Label for the DNS record target/value field",
  },
  "services.domainCopyHost": {
    message: "复制 {domain} 的 {type} 主机",
    description: "Accessible label for copying a DNS host field",
  },
  "services.domainCopyTarget": {
    message: "复制 {domain} 的 {type} 目标",
    description: "Accessible label for copying a DNS target/value field",
  },
  "services.domainDnsUnavailable": {
    message: "DNS 目标尚不可用——服务运行后请重新检查。",
    description: "Shown when the backend couldn't derive the DNS record target",
  },
  "services.domainCopied": {
    message: "已复制到剪贴板",
    description: "Toast when a DNS record value is copied",
  },
  "services.domainCopyError": {
    message: "无法复制到剪贴板",
    description: "Toast when copying a DNS record value fails",
  },
  "services.domainRedirectsTo": {
    message: "重定向到 {canonical}",
    description:
      "Note under an auto-paired sibling domain showing its canonical redirect target",
  },
  "services.domainVerifySuccess": {
    message: "{name} 已验证",
    description:
      "Toast when Verify verified the domain (Render's words, w4/m968)",
  },
  "services.domainVerifyError": {
    message: "无法验证 {name}。要重试吗？",
    description:
      "Toast when Verify on an unverified domain failed (Render's words, w4/m968)",
  },
  "services.platformSubdomainTitle": {
    message: "平台子域名",
    description: "Settings tab platform-subdomain section title",
  },
  "services.platformSubdomainDescription": {
    message:
      "启用后，除所有自定义域名外，你的服务仍可通过平台子域名访问。禁用后将仅通过自定义域名提供服务。",
    description: "Settings tab platform-subdomain section description",
  },
  "services.platformSubdomainEnabled": {
    message: "已启用",
    description: "Platform-subdomain toggle label when the subdomain is active",
  },
  "services.platformSubdomainDisabled": {
    message: "已禁用",
    description:
      "Platform-subdomain toggle label when the subdomain is disabled",
  },
  "services.platformSubdomainPending": {
    message: "服务运行后将分配平台 URL。",
    description: "Platform-subdomain state when the service has no URL yet",
  },
  "services.platformSubdomainReachable": {
    message: "你的服务可通过 {url} 访问。",
    description:
      'Line under the platform-subdomain switch while the subdomain is on; {url} is the platform URL, a link (Render\'s "Your service is reachable at <url>.", w4/844)',
  },
  "services.platformSubdomainNotReachable": {
    message: "你的服务无法通过 {url} 访问。",
    description:
      'Line under the platform-subdomain switch while the subdomain is off; {url} is the platform URL, still a link (Render\'s "Your service is not reachable at <url>.", w4/844)',
  },
  "services.platformSubdomainToggleLabel": {
    message: "切换平台子域名",
    description: "Accessible label for the platform-subdomain Switch",
  },
  "services.platformSubdomainNeedsCustomDomain": {
    message: "请先添加一个自定义域名，再移除平台子域名。",
    description:
      'Hint beside the platform-subdomain switch when the service has no custom domain, Render\'s "Add a custom domain before removing the Render subdomain." (w4/m965)',
  },
  "services.platformSubdomainDisableTitle": {
    message: "禁用平台子域名",
    description:
      'Title and confirm button of the typed confirmation that turns the platform subdomain off, Render\'s "Disable Render Subdomain" (w4/m965)',
  },
  "services.platformSubdomainEnableTitle": {
    message: "启用平台子域名",
    description:
      'Title and confirm button of the typed confirmation that turns the platform subdomain back on, Render\'s "Enable Render Subdomain" (w4/m965)',
  },
  "services.platformSubdomainDisableBody": {
    message:
      "此服务将无法再通过公共互联网在 {url} 访问。bex 仍会为所有自定义域名提供流量。",
    description:
      "Body of the disable confirmation; {url} is the platform URL, or platformSubdomainItsSubdomain when the service has none yet (w4/m965)",
  },
  "services.platformSubdomainEnableBody": {
    message: "这将恢复通过 {url} 访问你服务的公共互联网流量。",
    description:
      "Body of the enable confirmation; {url} is the platform URL, or platformSubdomainItsSubdomain when the service has none yet (w4/m965)",
  },
  "services.platformSubdomainSudoPrompt": {
    message: "在下方输入 {phrase} 以确认。",
    description:
      "Prompt naming Render's exact 'sudo subdomain <type> <name>' phrase (rendered bold by SudoCommandField)",
  },
  "services.platformSubdomainItsSubdomain": {
    message: "其平台子域名",
    description:
      "Stands in for {url} in the platform-subdomain confirmation bodies when the service has no URL yet",
  },
  "services.subdomainPolicyEnabled": {
    message: "已为 {name} 启用平台子域名。",
    description:
      'Toast after the platform subdomain is enabled; {name} is the service name (Render\'s "Render subdomain has been enabled for <name>.", w4/844)',
  },
  "services.subdomainPolicyDisabled": {
    message: "已为 {name} 禁用平台子域名。",
    description:
      'Toast after the platform subdomain is disabled; {name} is the service name (Render\'s "Render subdomain has been disabled for <name>.", w4/844)',
  },
  "services.subdomainPolicyEnableError": {
    message: "启用平台子域名时出错，请重试。",
    description:
      "Inline error under the platform-subdomain switch when enabling fails and the server gave no reason (w4/844)",
  },
  "services.subdomainPolicyDisableError": {
    message: "禁用平台子域名时出错，请重试。",
    description:
      "Inline error under the platform-subdomain switch when disabling fails and the server gave no reason (w4/844)",
  },
  "services.maintenanceModeTitle": {
    message: "维护模式",
    description: "Settings tab maintenance-mode section title",
  },
  "services.maintenanceModeDescription": {
    message:
      "让此服务在维护页面后下线，而不暂停它——其 Pod 保持运行，只是公共流量被重定向。",
    description: "Settings tab maintenance-mode section description",
  },
  "services.maintenanceModeEnabled": {
    message: "已启用",
    description: "Maintenance-mode toggle label when active",
  },
  "services.maintenanceModeDisabled": {
    message: "已禁用",
    description: "Maintenance-mode toggle label when inactive",
  },
  "services.maintenanceModeSwitchHint": {
    message: "此服务提供的所有主机都将显示维护页面。",
    description: "Maintenance-mode section hint text next to the switch",
  },
  "services.maintenanceModePaidOnly": {
    message: "维护模式仅适用于付费实例。",
    description:
      "Footer of a Free web service's Maintenance Mode section, beside the Paid badge and Upgrade (Render's words, w1/m1126)",
  },
  "services.paidOnlyBadge": {
    message: "付费",
    description:
      "Badge in the footer of a Free service's paid-only Settings section (Render's PAID badge, w1/m1126)",
  },
  "services.paidOnlyUpgrade": {
    message: "升级",
    description:
      "Button in the footer of a Free service's paid-only Settings section that opens its Compute page (Render's words, w1/m1126)",
  },
  "services.gatedFeature": {
    message: "受限功能",
    description:
      "Accessible name of the lock inside a Settings field that the service's plan does not allow (Render's GatedInput, w1/m1126)",
  },
  "services.maintenanceModeToggleLabel": {
    message: "切换维护模式",
    description: "Accessible label for the maintenance-mode Switch",
  },
  "services.maintenanceModeUriLabel": {
    message: "自定义维护页面 URL",
    description: "Label for the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriPlaceholder": {
    message: "https://status.example.com/maintenance（可选）",
    description: "Placeholder for the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriHint": {
    message:
      "将被获取并代替默认页面提供。留空以使用 bex 的默认维护页面。不能指向此服务自身的 URL。",
    description: "Hint text under the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriEdit": {
    message: "编辑维护页面 URL",
    description:
      "Accessible label for the maintenance-page URL edit-pencil button",
  },
  "services.maintenanceModeEnableAction": {
    message: "启用维护模式",
    description: "Confirm-dialog action button for enabling maintenance mode",
  },
  "services.confirmMaintenanceModeTitle": {
    message: "启用维护模式？",
    description: "Confirm-dialog title for enabling maintenance mode",
  },
  "services.confirmMaintenanceModeBody": {
    message:
      "{name} 将向每位访问者显示维护页面，直到你禁用此设置。服务的 Pod 将继续运行。",
    description: "Confirm-dialog body for enabling maintenance mode",
  },
  "services.maintenanceModeEnabledSuccess": {
    message: "维护模式已启用。",
    description: "Toast on successfully enabling maintenance mode",
  },
  "services.maintenanceModeDisabledSuccess": {
    message: "维护模式已禁用。",
    description: "Toast on successfully disabling maintenance mode",
  },
  "services.maintenancePageSavedSuccess": {
    message: "维护页面已保存。",
    description: "Toast on saving only the custom maintenance page URL",
  },
  "services.maintenancePageClearedSuccess": {
    message: "已恢复默认维护页面。",
    description: "Toast on clearing the custom maintenance page URL",
  },
  "services.maintenanceModeError": {
    message: "无法更新维护模式，请重试。",
    description: "Toast on failed setMaintenanceMode mutation",
  },
  "services.edgeCachingTitle": {
    message: "边缘缓存",
    description: "Settings tab edge-caching section title (Render parity)",
  },
  "services.edgeCachingDescription": {
    message: "在边缘提供静态内容，以提升性能并降低服务负载。",
    description:
      "Settings tab edge-caching section description (Render's words, w1/m1127)",
  },
  "services.edgeCachingFileTypesLabel": {
    message: "可缓存的文件类型",
    description: "Edge-caching radio group label",
  },
  "services.edgeCachingFileTypesHelp": {
    message:
      "指定 bex 可以为你的服务缓存哪些文件类型。你可以通过 {header} 响应头微调此行为。",
    description:
      "Help under the Cacheable File Types label (Render's words with bex for Render, w1/m1127); {header} is the code-formatted Cache-Control header name",
  },
  "services.edgeCachingFileTypesEdit": {
    message: "编辑可缓存的文件类型",
    description:
      "Accessible label for the Cacheable File Types edit-pencil button",
  },
  "services.edgeCachingOptionNone": {
    message: "无",
    description: "Edge-caching option: no-cache profile",
  },
  "services.edgeCachingOptionNoneDesc": {
    message: "停用边缘缓存，所有内容都直接由你的服务提供。",
    description:
      "Edge-caching no-cache option description in the open list (Render's words)",
  },
  "services.edgeCachingOptionStatic": {
    message: "常见静态文件",
    description: "Edge-caching option: origin-controlled profile",
  },
  "services.edgeCachingOptionStaticDesc": {
    message:
      "仅缓存通常为静态的文件类型，例如图片和 PDF。包括 JS 和 CSS，但不包括 HTML 或 JSON。",
    description:
      "Edge-caching origin-controlled option description in the open list (Render's words)",
  },
  "services.edgeCachingOptionAll": {
    message: "所有文件（高级）",
    description:
      "Edge-caching option: origin-controlled-all profile (Render's words)",
  },
  "services.edgeCachingOptionAllDesc": {
    message:
      "缓存此服务的所有响应，除非 Cache-Control 或 Set-Cookie 响应头阻止缓存。",
    description:
      "Edge-caching origin-controlled-all option description in the open list (Render's words)",
  },
  "services.edgeCachingPaidOnly": {
    message: "边缘缓存仅适用于付费实例。",
    description:
      "Footer of a Free web service's Edge Caching section, beside the Paid badge and Upgrade (Render's words, w1/m1126)",
  },
  "services.edgeCachingLastPurged": {
    message: "上次清除",
    description:
      "Label of the row beside Purge cache that says when the edge cache was last purged (Render's words, w1/m1127)",
  },
  "services.edgeCachingLastPurgedHelp": {
    message:
      "清除缓存会立即使已缓存的文件失效，以显示最新内容。适合在热修复之后或内容过时时使用。",
    description: "Tooltip on the Last purged label (Render's words, w1/m1127)",
  },
  "services.edgeCachingLastPurgedNever": {
    message: "从未",
    description:
      "Last purged value when nothing has purged the cache since caching was turned on (Render's words)",
  },
  "services.edgeCachingLastPurgedBy": {
    message: "{time}，由 {member}",
    description:
      'Last purged value after a member purged the cache or deployed by hand: {time} is a relative time such as "2 minutes ago", {member} the member\'s avatar and email',
  },
  "services.edgeCachingSaved": {
    message: "边缘缓存已更新。",
    description: "Toast on successful setCacheProfile mutation",
  },
  "services.edgeCachingError": {
    message: "无法更新边缘缓存，请重试。",
    description: "Toast on failed setCacheProfile mutation",
  },
  "services.edgeCachingPurgeAction": {
    message: "清除缓存",
    description: "Edge-caching purge button and confirm action",
  },
  "services.edgeCachingPurgeConfirmTitle": {
    message: "清除边缘缓存？",
    description: "Confirm-dialog title for purging the edge cache",
  },
  "services.edgeCachingPurgeConfirmBody": {
    message:
      "此操作将从边缘移除所有已缓存的文件，让用户获取最新内容。此操作无法撤销。",
    description:
      "Confirm-dialog body for purging the edge cache (Render's words)",
  },
  "services.edgeCachingPurgeConfirmAction": {
    message: "确认并清除",
    description: "Primary button of the purge confirm dialog (Render's words)",
  },
  "services.edgeCachingPurged": {
    message: "缓存清除已开始。",
    description: "Toast on successful purgeServiceCache mutation",
  },
  "services.edgeCachingPurgeError": {
    message: "无法清除缓存，请重试。",
    description: "Toast on failed purgeServiceCache mutation",
  },
  "services.edgeCachingEnableConfirmTitle": {
    message: "启用边缘缓存？",
    description:
      "Confirm-dialog title when enabling edge caching from no-cache",
  },
  "services.edgeCachingEnableConfirmHeaders": {
    message: "静态资源将根据你的应用的 Cache-Control 响应头在边缘缓存。",
    description:
      "First paragraph of the Enable edge caching? dialog (Render's words)",
  },
  "services.edgeCachingEnableConfirmRedeploy": {
    message: "重新部署时将自动清除缓存。",
    description:
      "Second paragraph of the Enable edge caching? dialog (Render's words)",
  },
  "services.edgeCachingEnableConfirmOrigin": {
    message: "缓存的响应不会到达你的应用服务器。",
    description:
      "Third paragraph of the Enable edge caching? dialog: Render's one sentence of its Note on Logs and Metrics that is true of bex, whose request logs and metrics still count cached hits (w1/m1127)",
  },
  "services.edgeCachingEnableConfirmAction": {
    message: "确认",
    description:
      "Primary button of the Enable edge caching? dialog (Render's words); the choice is then saved with Save changes",
  },
  "services.edgeCachingPendingActivate": {
    message: "下次部署启用付费计算套餐后生效。",
    description:
      "Notice when an edge-caching profile is saved while the service still runs Free awaiting a paid-plan deploy",
  },
  "services.edgeCachingPendingStop": {
    message: "在下次部署应用 Free 套餐前，边缘缓存仍会保持启用。",
    description:
      "Notice when a paid-running service with active edge caching has a saved downgrade to Free",
  },
  "services.runtimeLabel": {
    message: "运行时",
    description: "Settings runtime select label",
  },
  "services.runtimeNote": {
    message:
      "更改运行时会重新构建并重新部署服务。原生运行时使用下方的构建命令和启动命令。",
    description: "Note beside the Settings runtime select",
  },
  "services.runtimePlaceholder": {
    message: "选择运行时",
    description:
      "Settings runtime select placeholder for a legacy service with no runtime recorded",
  },
  "services.runtimeSave": {
    message: "保存运行时设置",
    description: "Settings runtime save button",
  },
  "services.runtimeSaving": {
    message: "保存中…",
    description: "Settings runtime save button while the mutation is in flight",
  },
  "services.runtimeConfirmTitle": {
    message: "将运行时更改为 {runtime}？",
    description: "Confirm-dialog title for changing a service's runtime",
  },
  "services.runtimeConfirmBody": {
    message:
      "服务将使用 {runtime} 运行时重新构建并重新部署，这会开始一次新的部署。",
    description: "Confirm-dialog body for changing a service's runtime",
  },
  "services.runtimeConfirmAction": {
    message: "更改运行时",
    description: "Confirm-dialog action for changing a service's runtime",
  },
  "services.runtimeSaved": {
    message: "运行时已更新，新的部署已开始。",
    description: "Toast on successful setRuntime mutation",
  },
  "services.runtimeError": {
    message: "无法更改运行时，请重试。",
    description: "Toast on failed setRuntime mutation without a server message",
  },
  "services.maintenanceModeBannerTitle": {
    message: "维护模式已开启",
    description: "Service-detail header banner title while in maintenance",
  },
  "services.maintenanceModeBannerBody": {
    message:
      "访问者将看到维护页面而不是此服务。Pod 仍在运行——在设置中禁用维护模式以恢复正常服务。",
    description: "Service-detail header banner body while in maintenance",
  },
  "services.autoDeployDisabledTitle": {
    message: "为防止意外部署，Auto-Deploy 已被禁用。",
    description:
      "Service-detail header banner title when a rollback or specific-commit deploy turned auto-deploy off (Render parity)",
  },
  "services.autoDeployDisabledRollback": {
    message: "此服务已回滚到之前的部署。",
    description: "Banner body after a dashboard rollback",
  },
  "services.autoDeployDisabledManualDeploy": {
    message: "此服务已使用特定提交部署。",
    description: "Banner body after a dashboard deploy of a specific commit",
  },
  "services.autoDeployDisabledSettings": {
    message: "Auto-Deploy 设置",
    description: "Banner button to the Deploy section of Settings",
  },
  "services.deployTitle": {
    message: "部署",
    description: "Cron job Settings tab: Deploy section title (Render parity)",
  },
  "services.deployDescription": {
    message: "此定时任务的运行方式。",
    description: "Cron job Settings tab: Deploy section description",
  },
  "services.deploySuccess": {
    message: "定时任务设置已保存。",
    description: "Toast after updateCronJob succeeds",
  },
  "services.cronScheduleSaved": {
    message: "下一次运行将按新的计划执行。",
    description:
      "Toast description after saving a cron job's schedule alone: the next run follows it, nothing deploys (w4/593)",
  },
  "services.cronCommandSaved": {
    message: "正在部署新的命令，之后的运行将使用它。",
    description:
      "Toast description after saving a cron job's command: the save rolls a deploy that applies it (w4/593)",
  },
  "services.deployError": {
    message: "无法保存定时任务设置，请重试。",
    description: "Toast after updateCronJob fails",
  },
  "services.deployRefreshFailed": {
    message:
      "定时任务设置已保存，但页面无法刷新。重试或重新加载以查看已保存的设置。",
    description:
      "Warning after a cron save committed but its authoritative re-read failed; the save must not be retried or reported as failed (w4/276)",
  },
  "services.deployRefreshPending": {
    message: "设置已保存 — 等待最新读取后才能继续编辑。",
    description:
      "Reason shown while cron rows stay unwritable after a committed save whose refresh failed (w4/276)",
  },
  "services.deployScheduleLabel": {
    message: "计划",
    description: "Cron job Settings tab: Deploy section schedule field label",
  },
  "services.cronScheduleHelp": {
    message: "以{link}形式指定命令的运行计划。",
    description:
      "Cron schedule field help text with a link to Wikipedia's cron expression section",
  },
  "services.cronScheduleHelpLink": {
    message: "cron 表达式",
    description:
      "Link text inside services.cronScheduleHelp pointing to Wikipedia's cron expression section",
  },
  "services.deploySchedulePlaceholder": {
    message: "*/5 * * * *",
    description: "Cron job Deploy section: schedule input placeholder",
  },
  "services.deployScheduleEdit": {
    message: "编辑计划",
    description: "Accessible label for the cron schedule edit button",
  },
  "services.deployCommandEdit": {
    message: "编辑命令",
    description: "Accessible label for the cron command edit button",
  },
  "services.cronScheduleNeverFires": {
    message:
      "此计划永远不会触发：没有日期同时匹配其日期和月份（例如 31 2 表示 2 月 31 日）。",
    description:
      "Cron schedule validation error when the schedule parses but no date ever matches (w4/197)",
  },
  "services.deployScheduleError": {
    message: "请输入有效的 5 段 cron 表达式，例如 0 * * * *。",
    description: "Cron job Deploy section: schedule validation error",
  },
  "services.deployScheduleRequired": {
    message: "计划表达式为必填项。",
    description: "Cron job Deploy section: schedule required validation error",
  },
  "services.deployCommandLabel": {
    message: "命令",
    description: "Cron job Settings tab: Deploy section command field label",
  },
  "services.deployCommandPlaceholder": {
    message: "例如 python script.py",
    description: "Cron job Deploy section: command input placeholder",
  },
  "services.deployCommandHint": {
    message:
      "可选：用其他命令覆盖 Dockerfile 中的 CMD 和 ENTRYPOINT 指令来启动服务。",
    description: "Cron job Deploy section: command field help text",
  },
  "services.deployCommandNativeHint": {
    message: "定期运行的命令。",
    description:
      "Cron job Deploy section: command field help text for a native-runtime cron, whose command is its start command (w8/m69)",
  },
  "services.deployCommandRequired": {
    message: "命令为必填项。",
    description:
      "Cron job Deploy section: command required validation error for a native-runtime cron (w8/m69)",
  },
  "services.buildTitle": {
    message: "构建",
    description:
      "Settings tab: Build card title, Render's split Build section (w5/m52)",
  },
  "services.buildDescription": {
    message: "配置 bex 如何从你的代码仓库构建此服务。",
    description: "Settings tab: Build card description",
  },
  "services.deploySectionTitle": {
    message: "部署",
    description:
      "Settings tab: Deploy card title, Render's split Deploy section (w5/m52)",
  },
  "services.deploySectionDescription": {
    message: "配置 bex 如何部署和运行此服务。",
    description: "Settings tab: Deploy card description",
  },
  "services.buildDeploySourceLabel": {
    message: "源代码",
    description: "Build & Deploy: repo field label",
  },
  "services.buildDeploySourceHint": {
    message:
      "此服务构建所用的 Git 仓库。选择一个已连接的仓库，或粘贴仓库 URL。",
    description: "Build & Deploy: Source (repo) field help text (w5/m54)",
  },
  "services.buildDeploySourcePlaceholder": {
    message: "https://github.com/owner/repo",
    description: "Build & Deploy: Source combobox input placeholder",
  },
  "services.buildDeploySourceEdit": {
    message: "编辑源代码",
    description: "Accessible label for the Source edit-pencil button",
  },
  "services.buildDeploySourceConfirmTitle": {
    message: "将源代码切换为 {value}？",
    description: "Build & Deploy: Source-change confirm dialog title",
  },
  "services.buildDeployBranchLabel": {
    message: "分支",
    description: "Build & Deploy: branch field label",
  },
  "services.buildDeployBranchHint": {
    message: "构建和部署所用的 Git 分支。",
    description: "Build & Deploy: branch field hint (Render's copy)",
  },
  "services.buildDeployBranchEmpty": {
    message: "main",
    description:
      "Build & Deploy: branch value shown when unset (the backend default)",
  },
  "services.buildDeployBranchPlaceholder": {
    message: "main",
    description: "Build & Deploy: branch input placeholder",
  },
  "services.buildDeployBranchEdit": {
    message: "编辑分支",
    description: "Build & Deploy: branch edit-button aria label",
  },
  "services.buildDeployBranchConfirmTitle": {
    message: "将分支改为“{value}”？",
    description: "Build & Deploy: branch confirm-dialog title",
  },
  "services.buildDeployRootDirLabel": {
    message: "根目录",
    description: "Build & Deploy: root-directory field label",
  },
  "services.buildDeployRootDirOptional": {
    message: "可选",
    description:
      "Build & Deploy: badge next to the Root Directory label (Render parity)",
  },
  "services.buildDeployRootDirHint": {
    message:
      "如果设置，命令将从此目录而非仓库根目录运行。此目录之外的代码更改不会触发自动部署，除非匹配构建过滤器的包含路径。常用于 monorepo。",
    description: "Build & Deploy: root-directory field help text",
  },
  "services.buildDeployRootDirPlaceholder": {
    message: "例如 backend",
    description: "Build & Deploy: root-directory input placeholder",
  },
  "services.buildDeployEdit": {
    message: "编辑根目录",
    description: "Build & Deploy: accessible label for the edit-pencil button",
  },
  "services.buildDeployCancel": {
    message: "取消",
    description: "Build & Deploy: root-directory inline-edit cancel button",
  },
  "services.verifyRootDirTitle": {
    message: "验证设置",
    description:
      "Verify Settings dialog title opened when changing Root Directory (Render parity, w35/m1081)",
  },
  "services.verifyRootDirDescription": {
    message: "以下设置均相对于根目录运行。请根据需要检查并更新这些设置。",
    description:
      "Verify Settings dialog description explaining fields run relative to the root directory (Render parity, w35/m1081)",
  },
  "services.verifyRootDirSubmit": {
    message: "更新字段",
    description:
      "Primary submit button label in the Root Directory Verify Settings dialog (Render parity, w35/m1081)",
  },
  "services.buildDeploySuccess": {
    message: "根目录已更新。",
    description: "Toast after setRootDir succeeds",
  },
  "services.buildDeployError": {
    message: "无法更新根目录，请重试。",
    description: "Toast after setRootDir fails",
  },
  "services.sourceUpdateSuccess": {
    message: "源已更新。",
    description:
      "Toast after a repository, branch, or image source update saves without triggering a deploy (e.g. suspended service or unbuilt build source)",
  },
  "services.sourceUpdateDeploying": {
    message: "源已更新，正在开始新部署。",
    description:
      "Toast after Update Source saves and immediately triggers a new deploy",
  },
  "services.sourceUpdateError": {
    message: "无法更新源，请重试。",
    description:
      "Fallback toast when a source update fails without a server reason",
  },
  "services.sourceImageTitle": {
    message: "镜像",
    description:
      "Settings section heading for a service deployed from an image",
  },
  "services.sourceBuildDescription": {
    message: "你的{type}的构建来源",
    description:
      "Settings Source row help for a repository or linked build source",
  },
  "services.sourceCredentialLabel": {
    message: "凭据",
    description:
      "Settings Image section: the registry credential used by the service",
  },
  "services.sourceNoCredentials": {
    message: "无凭据",
    description: "Settings Image section: no registry credential is attached",
  },
  "services.sourceImageDescription": {
    message: "你的{type}的镜像源",
    description:
      "Settings' Source card description for an image-backed service ({type} = the service-type badge label, e.g. Web Service; Render's Settings > Image > Source help text: 'The image source for your <userFacingType>', without a full stop, w1/234)",
  },
  "services.sourceDialogDescription": {
    message:
      "选择 Git 仓库、现有构建源或 Docker 镜像。提交后会立即开始新部署。",
    description:
      "Update Source dialog description for non-static services (Render parity)",
  },
  "services.sourceDialogDescriptionStatic": {
    message: "选择此静态站点使用的 Git 仓库。提交后会立即开始新部署。",
    description:
      "Update Source dialog description for static sites (Render parity)",
  },
  "services.sourceMissing": {
    message: "未配置",
    description: "Source card fallback when no source value is available",
  },
  "services.sourceRepoAccessLostTitle": {
    message: "bex 的 GitHub 应用无法读取此仓库",
    description:
      "Settings → Source warning title: the GitHub App connected this service's repository and can no longer read it (repoAccessLost, w10/m490)",
  },
  "services.sourceRepoAccessLostBody": {
    message:
      "推送不会再部署此服务。如果仓库已转移到另一个 GitHub 账号，请在该账号上安装 GitHub 应用；否则请重新授予该应用访问此仓库的权限。",
    description:
      "Settings → Source warning body: pushes stop reaching bex once the GitHub App loses the repository (moved to an account without the app, or the grant was revoked); what to do (w10/m490)",
  },
  "services.sourceEdit": {
    message: "编辑",
    description: "Button opening the Update Source dialog",
  },
  "services.sourceDialogTitle": {
    message: "更新源",
    description: "Update Source dialog title",
  },
  "services.sourcePickerLabel": {
    message: "选择源",
    description: "Label above the source kind picker in Update Source",
  },
  "services.sourceBranchHint": {
    message: "选择分支，或输入列表中没有的分支。",
    description: "Branch picker free-text fallback hint",
  },
  "services.sourceBranchEmpty": {
    message: "没有匹配的分支，请输入分支名称。",
    description: "Empty state for the Update Source branch picker",
  },
  "services.sourceTabBuildSource": {
    message: "构建源",
    description: "Update Source tab: build the service from a build source",
  },
  "services.sourceBuildSourceLabel": {
    message: "构建源",
    description: "Source card and Update Source: build source field label",
  },
  "services.sourceBuildSourceBuildsFrom": {
    message: "构建自",
    description:
      "Source card: the repository or image the linked build source builds from",
  },
  "services.sourceBuildSourceEmpty": {
    message:
      "此工作区还没有构建源。请先通过 API 或 MCP 创建，然后在此处关联服务。",
    description: "Update Source build source tab: empty state",
  },
  "services.sourceBuildSourceLoadError": {
    message: "无法加载此工作区的构建源。请关闭对话框后重试。",
    description: "Update Source build source tab: the list failed to load",
  },
  "services.sourceBuildSourcePlaceholder": {
    message: "选择构建源",
    description: "Update Source build source picker placeholder",
  },
  "services.sourceBuildSourceStartHint": {
    message: "此构建源使用原生运行时，因此服务需要自己的启动命令。",
    description:
      "Update Source: why a native-runtime build source needs a start command",
  },
  "services.sourceBuildCommandOptionalHint": {
    message: "可选。留空以直接发布仓库中的文件。",
    description:
      "Update Source static-site Build Command helper: build command is optional",
  },
  "services.sourcePublishDirectoryRequired": {
    message: "请输入发布目录。",
    description:
      "Update Source static-site Publish Directory validation error when blank",
  },
  "services.sourceDeploy": {
    message: "部署",
    description:
      "Primary submit button in Update Source for Git and Build Source tabs",
  },
  "services.sourceDeploying": {
    message: "正在部署",
    description:
      "In-flight submit button label in Update Source for Git and Build Source tabs",
  },
  "services.sourceConnect": {
    message: "连接",
    description:
      "Primary submit button in Update Source for the Existing Image tab",
  },
  "services.sourceConnecting": {
    message: "正在连接",
    description:
      "In-flight submit button label in Update Source for the Existing Image tab",
  },
  "services.startCommandLabel": {
    message: "启动命令",
    description: "Build & Deploy: native-runtime start-command label",
  },
  "services.dockerCommandLabel": {
    message: "Docker 命令",
    description: "Build & Deploy: Docker CMD override label (Render wording)",
  },
  "services.startCommandHint": {
    message: "成功构建后用于启动此服务的命令。",
    description: "Build & Deploy: native start-command help text",
  },
  "services.dockerCommandHint": {
    message: "覆盖 Dockerfile 中的 CMD。留空则使用镜像的默认命令。",
    description: "Build & Deploy: Docker Command help text",
  },
  "services.startCommandConfirmEmpty": {
    message: "默认命令",
    description: "Build & Deploy: empty command phrase in confirmation title",
  },
  "services.startCommandPlaceholder": {
    message: "例如 npm start",
    description: "Build & Deploy: start-command input placeholder",
  },
  "services.startCommandEdit": {
    message: "编辑启动命令",
    description: "Build & Deploy: accessible command edit button label",
  },
  "services.dockerCommandEdit": {
    message: "编辑 Docker 命令",
    description: "Build & Deploy: accessible Docker Command edit button label",
  },
  "services.dockerCommandPlaceholder": {
    message: "例如 bin/server",
    description: "Build & Deploy: Docker Command input placeholder",
  },
  "services.startCommandConfirmTitle": {
    message: "将启动命令更改为 {value}？",
    description: "Build & Deploy: command-change confirmation title",
  },
  "services.dockerCommandConfirmTitle": {
    message: "将 Docker 命令更改为 {value}？",
    description: "Build & Deploy: Docker Command confirmation title",
  },
  "services.startCommandConfirmBody": {
    message: "服务将使用新命令重新部署。现有请求完成后才会替换旧实例。",
    description: "Build & Deploy: command-change confirmation body",
  },
  "services.startCommandConfirmBodyNeverLive": {
    message:
      "服务会使用新的命令部署。目前还没有任何版本在运行——部署成功后才会上线。",
    description:
      "Deploy: command change confirm body for a service that has never gone live (w4/548)",
  },
  "services.startCommandSuccess": {
    message: "启动命令已更新。",
    description: "Toast after setStartCommand succeeds",
  },
  "services.startCommandError": {
    message: "无法更新启动命令，请重试。",
    description: "Toast after setStartCommand fails",
  },
  "services.dockerCommandSuccess": {
    message: "Docker 命令已更新。",
    description:
      "Toast after a Dockerfile or Existing Image service's Docker Command is saved",
  },
  "services.dockerCommandError": {
    message: "无法更新 Docker 命令，请重试。",
    description:
      "Toast when saving a Dockerfile or Existing Image service's Docker Command fails",
  },
  "services.buildCommandLabel": {
    message: "构建命令",
    description:
      "Build & Deploy: build-command field label (all service types' settings + the New Service form)",
  },
  "services.buildCommandHint": {
    message: "构建此服务的命令（例如 npm run build）。留空则使用运行时默认值。",
    description:
      "Build & Deploy: build-command help text — shown for every service type, so it must not assume static-site output",
  },
  "services.buildCommandConfirmEmpty": {
    message: "运行时默认值",
    description:
      "Build & Deploy: empty build-command phrase in confirmation title",
  },
  "services.buildCommandBlank": {
    message: "不能为空",
    description:
      "Build & Deploy: inline error when a non-static service's build command is saved blank (Render's \"Cannot be blank\")",
  },
  "services.buildCommandPlaceholder": {
    message: "npm run build",
    description: "Build & Deploy: build-command input placeholder",
  },
  "services.buildCommandEdit": {
    message: "编辑构建命令",
    description: "Build & Deploy: accessible build-command edit button label",
  },
  "services.buildCommandConfirmTitle": {
    message: "将构建命令更改为 {value}？",
    description: "Build & Deploy: build-command change confirmation title",
  },
  "services.buildCommandConfirmBody": {
    message: "服务将使用新的构建命令重新部署。现有请求完成后才会替换旧实例。",
    description: "Build & Deploy: build-command change confirmation body",
  },
  "services.buildCommandConfirmBodyNeverLive": {
    message:
      "服务会使用新的构建命令构建并部署。目前还没有任何版本在运行——部署成功后才会上线。",
    description:
      "Build & Deploy: build-command change confirm body for a service that has never gone live (w4/548)",
  },
  "services.buildCommandConfirmBodyStatic": {
    message:
      "这将使用新的构建命令重新构建。在新版本成功发布之前，站点会继续提供当前已发布的版本。",
    description:
      "Build & Deploy: static-site build-command change confirmation body (atomic publish, no instances)",
  },
  "services.buildCommandConfirmBodyCron": {
    message:
      "这将使用新的构建命令重新构建。新构建成功后，后续定时运行将使用该构建。",
    description:
      "Build & Deploy: cron-job build-command change confirmation body (no long-running instances to drain)",
  },
  "services.staticBuildConfirmBodyNeverLive": {
    message:
      "这会按新的设置开始构建。你的站点尚未发布——本次构建成功后才会上线。",
    description:
      "Build & Deploy: a static site's build-command or root-directory change confirm body when the site has never been published (w4/548)",
  },
  "services.buildCommandSuccess": {
    message: "构建命令已更新。",
    description: "Toast after setBuildCommand succeeds",
  },
  "services.buildCommandError": {
    message: "无法更新构建命令，请重试。",
    description: "Toast after setBuildCommand fails",
  },
  "services.dockerfilePathLabel": {
    message: "Dockerfile 路径",
    description: "Build & Deploy: Dockerfile-path field label",
  },
  "services.dockerfilePathHint": {
    message: "相对于根目录的 Dockerfile 路径。留空则使用 Dockerfile。",
    description: "Build & Deploy: Dockerfile-path help text",
  },
  "services.dockerfilePathConfirmEmpty": {
    message: "默认 Dockerfile",
    description: "Build & Deploy: empty Dockerfile-path confirmation phrase",
  },
  "services.dockerfilePathPlaceholder": {
    message: "例如 docker/Dockerfile.prod",
    description: "Build & Deploy: Dockerfile-path input placeholder",
  },
  "services.dockerfilePathEdit": {
    message: "编辑 Dockerfile 路径",
    description: "Build & Deploy: accessible Dockerfile-path edit label",
  },
  "services.dockerfilePathConfirmTitle": {
    message: "将 Dockerfile 路径更改为 {value}？",
    description: "Build & Deploy: Dockerfile-path confirmation title",
  },
  "services.dockerfilePathConfirmBody": {
    message: "服务将使用所选 Dockerfile 重新构建并部署生成的镜像。",
    description: "Build & Deploy: Dockerfile-path confirmation body",
  },
  "services.dockerfilePathSuccess": {
    message: "Dockerfile 路径已更新。",
    description: "Toast after setDockerfilePath succeeds",
  },
  "services.dockerfilePathError": {
    message: "无法更新 Dockerfile 路径，请重试。",
    description: "Toast after setDockerfilePath fails",
  },
  "services.dockerContextLabel": {
    message: "Docker 构建上下文目录",
    description: "Build & Deploy: Docker build context field label (w8/m128)",
  },
  "services.dockerContextHint": {
    message: "构建上下文，相对于根目录。留空则使用根目录。",
    description: "Build & Deploy: Docker build context help text",
  },
  "services.dockerContextConfirmEmpty": {
    message: "根目录",
    description:
      "Build & Deploy: empty Docker build context confirmation phrase",
  },
  "services.dockerContextPlaceholder": {
    message: "例如 .",
    description: "Build & Deploy: Docker build context input placeholder",
  },
  "services.dockerContextEdit": {
    message: "编辑 Docker 构建上下文目录",
    description: "Build & Deploy: accessible Docker build context edit label",
  },
  "services.dockerContextConfirmTitle": {
    message: "将 Docker 构建上下文目录更改为 {value}？",
    description: "Build & Deploy: Docker build context confirmation title",
  },
  "services.dockerContextConfirmBody": {
    message: "服务将使用新的构建上下文重新构建并部署生成的镜像。",
    description: "Build & Deploy: Docker build context confirmation body",
  },
  "services.dockerContextSuccess": {
    message: "Docker 构建上下文目录已更新。",
    description: "Toast after setDockerContext succeeds",
  },
  "services.dockerContextError": {
    message: "无法更新 Docker 构建上下文目录，请重试。",
    description: "Toast after setDockerContext fails",
  },
  "services.buildFilterLabel": {
    message: "构建过滤器",
    description: "Build & Deploy: label for the build-filters editor",
  },
  "services.buildFilterHint": {
    message:
      "仅当 git 推送改动了匹配的文件时才触发部署。即使设置了根目录，路径也是相对仓库根目录的通配模式（如 src/**、**/*.md）。",
    description: "Build & Deploy: help text for the build-filters editor",
  },
  "services.buildFilterIncludedTitle": {
    message: "包含路径",
    description: "Build & Deploy: title for the included-paths list",
  },
  "services.buildFilterIncludedHint": {
    message:
      "仅当改动的文件匹配其中之一时才部署，根目录之外的文件也是如此。留空表示包含根目录内的所有路径。",
    description: "Build & Deploy: help text for the included-paths list",
  },
  "services.buildFilterIncludedPlaceholder": {
    message: "例如 src/**",
    description: "Build & Deploy: placeholder for an included-path input",
  },
  "services.buildFilterAddIncluded": {
    message: "添加包含路径",
    description: "Build & Deploy: add-row button for the included-paths list",
  },
  "services.buildFilterRemoveIncluded": {
    message: "移除包含路径",
    description: "Build & Deploy: remove-row label for an included path",
  },
  "services.buildFilterIgnoredTitle": {
    message: "忽略路径",
    description: "Build & Deploy: title for the ignored-paths list",
  },
  "services.buildFilterIgnoredHint": {
    message: "匹配其中之一的改动文件永不触发部署，即使它同时匹配包含路径。",
    description: "Build & Deploy: help text for the ignored-paths list",
  },
  "services.buildFilterIgnoredPlaceholder": {
    message: "例如 docs/**",
    description: "Build & Deploy: placeholder for an ignored-path input",
  },
  "services.buildFilterAddIgnored": {
    message: "添加忽略路径",
    description: "Build & Deploy: add-row button for the ignored-paths list",
  },
  "services.buildFilterRemoveIgnored": {
    message: "移除忽略路径",
    description: "Build & Deploy: remove-row label for an ignored path",
  },
  "services.buildPathTooLong": {
    message: "最多 512 字节",
    description:
      "Inline error under a Root Directory, Dockerfile Path, Docker Build Context or Build Filter pattern over the server's 512-byte limit; a Chinese character is 3 bytes (w21/045)",
  },
  "services.buildPathControlChar": {
    message: "不能包含控制字符或制表符",
    description:
      "Inline error under a build path or Build Filter pattern with a control character (w21/045)",
  },
  "services.buildPathBackslash": {
    message: "路径分隔符请用 /，不要用 \\",
    description:
      "Inline error under a build path or Build Filter pattern with a backslash (w21/045)",
  },
  "services.buildPathAbsolute": {
    message: "必须是相对仓库的路径，不能以 / 开头",
    description:
      "Inline error under a build path or Build Filter pattern that starts with / (w21/045)",
  },
  "services.buildPathDotDot": {
    message: "必须留在仓库内：不能包含 .. 段",
    description:
      "Inline error under a build path or Build Filter pattern with a .. segment (w21/045)",
  },
  "services.buildPathEmptySegment": {
    message: "不能有空的路径段：不能出现 //，也不能以 / 结尾",
    description:
      "Inline error under a Dockerfile Path or Docker Build Context with an empty path segment; the Root Directory normalizes these away (w21/045)",
  },
  "services.buildFilterUnclosedClass": {
    message: "[ 没有对应的 ]",
    description:
      "Inline error under a Build Filter glob with an unclosed character class (w21/045)",
  },
  "services.healthCheckPathSlash": {
    message: "必须以 / 开头；留空则只检查端口",
    description:
      "Inline error under a Health Check Path that does not start with / (w21/045)",
  },
  "services.buildFilterSave": {
    message: "保存构建过滤器",
    description: "Build & Deploy: save button for the build-filters editor",
  },
  "services.buildFilterSuccess": {
    message: "构建过滤器已更新。",
    description: "Toast after setBuildFilter succeeds",
  },
  "services.buildFilterError": {
    message: "无法更新构建过滤器，请重试。",
    description: "Toast after setBuildFilter fails",
  },
  "services.preDeployLabel": {
    message: "预部署命令",
    description: "Build & Deploy: label for the pre-deploy command field",
  },
  "services.preDeployHint": {
    message:
      "在新镜像开始接收流量前运行一次（例如数据库迁移）。非零退出会使部署失败，并保持上一个版本继续运行。",
    description: "Build & Deploy: help text for the pre-deploy command field",
  },
  "services.preDeployPaidOnly": {
    message: "预部署命令仅适用于付费实例。",
    description:
      "Tooltip on the lock of a Free service's Pre-Deploy Command field, and the create form's note under it (Render's words; paid web services, private services and background workers, w8/m131, w1/m1126)",
  },
  "services.preDeployPlaceholder": {
    message: "例如 npm run migrate",
    description: "Build & Deploy: placeholder for the pre-deploy command input",
  },
  "services.preDeployEdit": {
    message: "编辑预部署命令",
    description:
      "Build & Deploy: accessible label for the pre-deploy edit-pencil button",
  },
  "services.healthCheckPathConfirmTitle": {
    message: "将健康检查路径更改为 {value}？",
    description:
      "Settings: Health Check Path change confirmation title (w4/616)",
  },
  "services.healthCheckPathConfirmEmpty": {
    message: "TCP 检查",
    description:
      "Settings: empty Health Check Path phrase in its confirmation title",
  },
  "services.maxShutdownDelayConfirmTitle": {
    message: "将最大关闭延迟更改为 {value} 秒？",
    description:
      "Settings: Max shutdown delay change confirmation title (w4/616)",
  },
  "services.preDeployConfirmTitle": {
    message: "将预部署命令更改为 {value}？",
    description:
      "Settings: Pre-Deploy Command change confirmation title (w4/616)",
  },
  "services.preDeployConfirmEmpty": {
    message: "无预部署命令",
    description:
      "Settings: empty Pre-Deploy Command phrase in its confirmation title",
  },
  "services.settingRedeployConfirmBody": {
    message: "服务将使用新设置重新部署。现有请求完成后才会替换旧实例。",
    description:
      "Settings: confirmation body for a setting whose save starts a deploy (w4/616)",
  },
  "services.settingRedeployConfirmBodyNeverLive": {
    message:
      "服务会使用新的设置部署。目前还没有任何版本在运行——部署成功后才会上线。",
    description:
      "Settings: deploying-setting confirmation body for a service that has never gone live (w4/616)",
  },
  "services.preDeployConfirmBody": {
    message:
      "服务将重新部署，新命令会在新版本上线前运行。现有请求完成后才会替换旧实例。",
    description:
      "Settings: Pre-Deploy Command change confirmation body (w4/616)",
  },
  "services.preDeployConfirmBodyNeverLive": {
    message:
      "服务会部署，新命令会在版本上线前运行。目前还没有任何版本在运行——部署成功后才会上线。",
    description:
      "Settings: Pre-Deploy Command confirmation body for a service that has never gone live (w4/616)",
  },
  "services.preDeploySuccess": {
    message: "预部署命令已更新，新的部署已开始。",
    description: "Toast after setPreDeployCommand succeeds",
  },
  "services.preDeployError": {
    message: "无法更新预部署命令，请重试。",
    description: "Toast after setPreDeployCommand fails",
  },
  "services.autoDeployLabel": {
    message: "自动部署",
    description: "Build & Deploy: label for the auto-deploy toggle",
  },
  "services.autoDeployAfterChecks": {
    message: "CI 检查通过后",
    description:
      "Auto-Deploy select option: redeploy a pushed commit once all its GitHub checks pass (Render's autoDeployTrigger 'checksPass', w1/m181)",
  },
  "services.autoDeployOnCommit": {
    message: "提交时",
    description:
      "Auto-Deploy select option: redeploy on every matching git push (Render's autoDeployTrigger 'commit', w5/m53)",
  },
  "services.autoDeployOn": {
    message: "开启",
    description:
      "Auto-Deploy select option for a Build-Source-linked service: deploy whenever a new build of the Build Source succeeds",
  },
  "services.autoDeployOff": {
    message: "关闭",
    description:
      "Auto-Deploy select option: never redeploy on push (Render's autoDeployTrigger 'off')",
  },
  "services.autoDeployEdit": {
    message: "编辑自动部署",
    description:
      "Accessible label for the Auto-Deploy select's edit-pencil button",
  },
  "services.autoDeployViaGitHub": {
    message: "向跟踪分支推送将通过 GitHub 应用自动重新部署。",
    description:
      "Build & Deploy: source indicator when the connected GitHub App installation grants THIS repo (pushDeliveryMethod github_app)",
  },
  "services.autoDeployViaWebhook": {
    message:
      "只有在仓库配置了使用 BEX_WEBHOOK_SECRET 的手动 git webhook 时，推送才会重新部署。",
    description:
      "Build & Deploy: source indicator when the GitHub App cannot deliver a push for this repo — no connection, another git host, or a repo the installation does not grant (pushDeliveryMethod manual_webhook)",
  },
  "services.autoDeployUnavailable": {
    message:
      "此仓库无法自动部署：GitHub 不会把推送发给 bex。请通过 GitHub 应用连接该仓库，或使用 Deploy Hook 触发部署。",
    description:
      "Build & Deploy: source indicator when no push can reach bex for this repo — the GitHub App does not cover it and this install rejects the shared manual webhook key (pushDeliveryMethod unavailable, w4/483)",
  },
  "services.autoDeployDeliveryUnknown": {
    message:
      "正在检查推送如何送达 bex… 若持续如此，则表示无法连接 GitHub，暂时无法确认送达方式。",
    description:
      "Build & Deploy: source indicator while the per-repo push-delivery check is loading or returned unknown (GitHub unreachable) — states the uncertainty instead of naming a mechanism (w6/m99)",
  },
  "services.autoDeployChecksSuccess": {
    message: "自动部署将等待 CI 检查通过。",
    description: "Toast after choosing After CI Checks Pass",
  },
  "services.autoDeployOnSuccess": {
    message: "已开启自动部署。",
    description: "Toast after enabling auto-deploy",
  },
  "services.autoDeployOffSuccess": {
    message: "已关闭自动部署。",
    description: "Toast after disabling auto-deploy",
  },
  "services.autoDeployError": {
    message: "无法更改自动部署，请重试。",
    description: "Toast after setAutoDeploy fails",
  },
  "services.deployHookTitle": {
    message: "部署钩子",
    description: "Settings tab: secret Deploy Hook section title",
  },
  "services.deployHookDescription": {
    message: "使用一个机密 URL 从 CI 触发部署。",
    description: "Settings tab: Deploy Hook section description",
  },
  "services.deployHookURLLabel": {
    message: "部署钩子 URL",
    description: "Accessible label for the secret Deploy Hook URL field",
  },
  "services.deployHookReveal": {
    message: "显示部署钩子 URL",
    description: "Accessible label for the reveal-secret button",
  },
  "services.deployHookHide": {
    message: "隐藏部署钩子 URL",
    description: "Accessible label for the hide-secret button",
  },
  "services.deployHookCopy": {
    message: "复制部署钩子 URL",
    description: "Accessible label for the Deploy Hook copy button",
  },
  "services.deployHookCopied": {
    message: "已复制部署钩子 URL。",
    description: "Toast after copying the Deploy Hook URL",
  },
  "services.deployHookCopyError": {
    message: "无法复制部署钩子 URL。",
    description: "Toast after Deploy Hook URL clipboard failure",
  },
  "services.deployHookSecretHint": {
    message: "请保密此 URL。任何持有它的人无需 API 密钥即可部署此服务。",
    description: "Security warning below the Deploy Hook URL",
  },
  "services.deployHookRegenerate": {
    message: "重新生成钩子",
    description: "Deploy Hook rotation button",
  },
  "services.deployHookRegenerateTitle": {
    message: "重新生成部署钩子？",
    description: "Deploy Hook rotation confirmation title",
  },
  "services.deployHookRegenerateWarning": {
    message:
      "当前 URL 将立即失效。请更新使用它的所有 CI 系统、定时任务和集成。",
    description: "Deploy Hook rotation confirmation warning",
  },
  "services.deployHookCancel": {
    message: "取消",
    description: "Deploy Hook rotation confirmation cancel button",
  },
  "services.deployHookRegenerateConfirm": {
    message: "重新生成",
    description: "Deploy Hook rotation confirmation action",
  },
  "services.deployHookRegenerated": {
    message: "部署钩子已重新生成，旧 URL 已失效。",
    description: "Toast after successful Deploy Hook rotation",
  },
  "services.deployHookRegenerateError": {
    message: "无法重新生成部署钩子，请重试。",
    description: "Toast after Deploy Hook rotation fails",
  },
  "services.deployHookLoadError": {
    message: "无法加载部署钩子 URL。",
    description: "Deploy Hook section query error",
  },
  "services.colType": {
    message: "类型",
    description: "Services table column header (service type)",
  },
  "services.typeWeb": {
    message: "Web 服务",
    description: "Service-type badge: an HTTP service exposed at a URL",
  },
  "services.typePrivate": {
    message: "私有服务",
    description:
      "Service-type badge: an HTTP service reachable only in-cluster",
  },
  "services.typeWorker": {
    message: "后台工作进程",
    description: "Service-type badge: runs with no HTTP port/URL",
  },
  "services.typeCron": {
    message: "定时任务",
    description: "Service-type badge: runs a command on a schedule",
  },
  "services.typeStatic": {
    message: "静态站点",
    description:
      "Service-type badge: built output served from the object-store origin",
  },
  "services.staticTitle": {
    message: "静态站点",
    description:
      "Settings section title for a static site's publish dir + edge rules",
  },
  "services.staticDescription": {
    message: "发布的输出目录，以及提供服务时应用的边缘规则。",
    description: "Static Site settings section description",
  },
  "services.staticEdgeRulesHint": {
    message: "重定向/重写和响应头有各自的专属页面：",
    description:
      "Settings hint pointing at the dedicated Redirects/Rewrites + Headers pages",
  },
  "services.staticCancel": {
    message: "取消",
    description: "Cancel an inline edit",
  },
  "services.publishPathEscapes": {
    message: "该路径超出了仓库范围。发布目录从根目录开始解析，请去掉 .. 段。",
    description:
      "Inline error under a repo-backed static site's publish directory whose .. segments leave the checkout (w21/050)",
  },
  "services.publishPathControlChar": {
    message: "不能包含控制字符或换行",
    description:
      "Inline error under a static site's publish directory with a control character (w21/050)",
  },
  "services.publishPathLabel": {
    message: "发布目录",
    description: "Label for a static site's publishPath",
  },
  "services.publishPathPlaceholder": {
    message: "dist",
    description: "Placeholder for the publish directory input",
  },
  "services.publishPathEdit": {
    message: "编辑发布目录",
    description:
      "Accessible label for the publish-directory edit-pencil button",
  },
  "services.publishPathHint": {
    message:
      "作为站点根目录提供服务的构建输出目录（例如 dist、build、public）。修改后将重新发布站点。",
    description: "Help text under the publish directory field",
  },
  "services.publishPathSaved": {
    message: "发布目录已更新",
    description: "Toast after saving a static site's publishPath",
  },
  "services.publishPathRepublishNote": {
    message: "站点将很快重新发布。",
    description: "Toast description after changing publishPath",
  },
  "services.publishPathError": {
    message: "无法更新发布目录",
    description: "Error toast for a failed publishPath change",
  },
  "services.routesTitle": {
    message: "重定向与重写",
    description: "Title for the static-site routes editor",
  },
  "services.routesHint": {
    message:
      "按顺序匹配，首个匹配生效。重定向返回 301；重写提供另一路径的内容（SPA 回退将 /* 重写为 /index.html）。:name 段捕获一个路径段，例如 /blog/posts/:postid → /blog/:postid。",
    description: "Help text for the routes editor",
  },
  "services.routeAdd": { message: "添加规则", description: "Add a route rule" },
  "services.routeType": {
    message: "操作",
    description: "Route action column (Redirect or Rewrite)",
  },
  "services.routeSource": {
    message: "源路径",
    description: "Route source-path column",
  },
  "services.routeDestination": {
    message: "目标路径",
    description: "Route destination-path column",
  },
  "services.routeRewrite": {
    message: "重写",
    description: "Route type: rewrite",
  },
  "services.routeRedirect": {
    message: "重定向",
    description: "Route type: redirect",
  },
  "services.routeTypeAria": {
    message: "规则 {n} 操作",
    description:
      "A route rule's action select (aria-label), named by its row as Remove rule {n} is (w4/541)",
  },
  "services.routeSourceAria": {
    message: "规则 {n} 源路径",
    description:
      "A route rule's source field (aria-label), named by its row (w4/541)",
  },
  "services.routeDestinationAria": {
    message: "规则 {n} 目标路径",
    description:
      "A route rule's destination field (aria-label), named by its row (w4/541)",
  },
  "services.routeMoveUp": {
    message: "上移规则 {n}",
    description: "Move a route rule higher in priority order (aria-label)",
  },
  "services.routeMoveDown": {
    message: "下移规则 {n}",
    description: "Move a route rule lower in priority order (aria-label)",
  },
  "services.routeRemove": {
    message: "删除规则 {n}",
    description: "Remove a route rule (aria-label)",
  },
  "services.routesLimitReached": {
    message: "已达到 {max} 条规则上限。",
    description:
      "Helper note shown when the static-site routes editor reaches the 100-rule limit",
  },
  "services.routesLimitExceeded": {
    message: "最多允许 {max} 条规则。请删除多余规则后再保存。",
    description:
      "Inline error blocking Save when a static-site routes draft exceeds the 100-rule limit",
  },
  "services.routesSave": {
    message: "保存路由",
    description: "Save the routes list",
  },
  "services.staticRuleRequired": {
    message: "必填",
    description: "Inline error under an empty static-site rule field (w4/145)",
  },
  "services.staticRulePathSlash": {
    message: "必须是以 / 开头的路径",
    description:
      "Inline error under a static-site rule path that doesn't start with / (w4/145)",
  },
  "services.staticRuleExternalHost": {
    message: "请使用固定主机的 http(s) URL，例如 https://example.org/new",
    description:
      "Inline error under a redirect destination that is an absolute URL without a literal host (w8/162)",
  },
  "services.staticRuleRewritePublicHost": {
    message: "必须是可公开访问的主机，不能是私有、回环、链路本地或内部地址",
    description:
      "Inline error under an external rewrite destination targeting a non-public or cluster-internal host (ADR103 #4)",
  },
  "services.staticRuleLocalPath": {
    message: "必须是本站点的路径，不能是 //host",
    description:
      "Inline error under a redirect/rewrite destination that is a network-path reference (w4/145)",
  },
  "services.staticRuleDestinationPathOrUrl": {
    message: "必须是路径或 http(s) URL",
    description:
      "Inline error under a redirect/rewrite destination whose first segment reads as a scheme other than http(s), such as javascript: (w33/007)",
  },
  "services.staticRuleFixRows": {
    message: "请修正标记的行后再保存。",
    description:
      "Note beside a disabled Save while a static-site rule row is invalid (w4/145)",
  },
  "services.staticRuleEmptyRow": {
    message: "请填写或删除空行后再保存。",
    description:
      "Note beside a disabled Save while a static-site rule row is still completely empty (w4/145)",
  },
  "services.staticRuleRow": {
    message: "第 {row} 行：",
    description:
      "Prefix naming the 1-based rule row in a server refusal, replacing its zero-based wire index (w4/145)",
  },
  "services.staticRulePathTooLong": {
    message: "最多 2048 字节",
    description:
      "Inline error under an over-long static-site rule path; the server counts UTF-8 bytes, so a Chinese character is 3 (w4/402, w21/043)",
  },
  "services.staticRuleSourceRepeatsPlaceholder": {
    message: "来源路径中同一个 :name 只能出现一次",
    description:
      "Inline error under a redirect/rewrite source that declares the same :name placeholder twice (w21/043)",
  },
  "services.staticRuleUndeclaredPlaceholder": {
    message: "使用了来源路径中未声明的 :name",
    description:
      "Inline error under a redirect/rewrite destination whose :name placeholder (other than :splat) the source never declares (w21/043)",
  },
  "services.staticRuleHeaderNameTooLong": {
    message: "最多 256 个字符",
    description: "Inline error under an over-long header name (w4/402)",
  },
  "services.staticRuleHeaderNameInvalid": {
    message: "不是有效的 HTTP 标头名称",
    description:
      "Inline error under a header name with characters a header name can't hold (w4/402)",
  },
  "services.staticRuleHeaderNameReserved": {
    message: "此标头由服务器设置，无法覆盖",
    description:
      "Inline error under a reserved header name such as Content-Length (w4/402)",
  },
  "services.staticRuleHeaderValueTooLong": {
    message: "最多 4096 字节",
    description: "Inline error under an over-long header value (w4/402)",
  },
  "services.staticRuleHeaderValueInvalid": {
    message: "包含标头值不允许的字符",
    description:
      "Inline error under a header value with a control character (w4/402)",
  },
  "services.staticRuleCookieDomain": {
    message: "Set-Cookie 在共享托管上不能设置 Domain",
    description:
      "Inline error under a Set-Cookie value carrying a Domain attribute (w4/402)",
  },
  "services.staticRoutesSaved": {
    message: "路由已更新",
    description: "Toast after saving routes",
  },
  "services.staticRoutesError": {
    message: "无法更新路由",
    description: "Error toast for a failed routes save",
  },
  "services.headersTitle": {
    message: "响应头",
    description: "Title for the static-site custom-headers editor",
  },
  "services.headersHint": {
    message:
      "为路径匹配的响应添加的自定义响应头。Content-Length 等报文分帧与连接相关的头由服务器设置，无法覆盖。仅对实际以压缩形式存储的文件设置 Content-Encoding。",
    description: "Help text for the headers editor",
  },
  "services.headerAdd": {
    message: "添加响应头",
    description: "Add a custom header",
  },
  "services.headerPath": { message: "路径", description: "Header path column" },
  "services.headerName": { message: "名称", description: "Header name column" },
  "services.headerValue": {
    message: "值",
    description: "Header value column",
  },
  "services.headerPathAria": {
    message: "响应头 {n} 路径",
    description:
      "A header rule's path field (aria-label), named by its row as Remove header {n} is (w4/541)",
  },
  "services.headerNameAria": {
    message: "响应头 {n} 名称",
    description:
      "A header rule's name field (aria-label), named by its row (w4/541)",
  },
  "services.headerValueAria": {
    message: "响应头 {n} 值",
    description:
      "A header rule's value field (aria-label), named by its row (w4/541)",
  },
  "services.headerRemove": {
    message: "删除响应头 {n}",
    description: "Remove a header (aria-label)",
  },
  "services.headersLimitReached": {
    message: "已达到 {max} 条响应头上限。",
    description:
      "Helper note shown when the static-site headers editor reaches the 100-header limit",
  },
  "services.headersLimitExceeded": {
    message: "最多允许 {max} 条响应头。请删除多余响应头后再保存。",
    description:
      "Inline error blocking Save when a static-site headers draft exceeds the 100-header limit",
  },
  "services.headersSave": {
    message: "保存响应头",
    description: "Save the headers list",
  },
  "services.staticHeadersSaved": {
    message: "响应头已更新",
    description: "Toast after saving headers",
  },
  "services.staticHeadersError": {
    message: "无法更新响应头",
    description: "Error toast for a failed headers save",
  },
  "services.typeUnknown": {
    message: "服务",
    description: "Service-type badge fallback for an unrecognized type",
  },
  "services.cronRunColDuration": {
    message: "持续时间",
    description:
      "Cron Runs page: the Duration column's header, and a row's duration for assistive tech (Render's DURATION, w3/m556)",
  },
  "services.cronRunStatusSucceeded": {
    message: "运行成功",
    description:
      "Cron Runs page: a successful run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusFailed": {
    message: "运行失败",
    description:
      "Cron Runs page: a failed run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusCanceled": {
    message: "已取消",
    description:
      "Cron Runs page: a canceled run's status in its icon's tooltip, and its line when no one is named as canceling it (Render's text, w3/m556)",
  },
  "services.cronRunStatusInProgress": {
    message: "进行中",
    description:
      "Cron Runs page: the status of a run that has not ended, started or not, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusLastSuccessful": {
    message: "上次成功运行",
    description:
      "Cron Runs page: the newest successful run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunCancel": {
    message: "取消",
    description:
      "Cron Runs page: a run in progress's Cancel button, which cancels it at once (Render's text, w3/m556)",
  },
  "services.cronRunCancelError": {
    message: "无法取消定时任务运行。",
    description: "Toast after cron run cancellation fails",
  },
  "services.cronTriggerRun": {
    message: "手动运行",
    description: "Button that fires an immediate cron run (Render parity)",
  },
  "services.cronTriggerError": {
    message: "无法触发运行。请稍后再试。",
    description:
      "Toast, kept until dismissed, when Trigger Run fails and the server gave no message (Render's text, w3/m555)",
  },
  "services.cronTriggerForbidden": {
    message: "你没有运行此定时任务的权限。",
    description:
      "Toast, kept until dismissed, when Trigger Run is refused for permission (Render's text, w3/m555)",
  },
  "services.cronTriggerNoBuild": {
    message: "未检测到成功的构建。查看{deploys}。",
    description:
      "Tooltip of a disabled Trigger Run on a repo-backed cron job whose build never succeeded; {deploys} is a link to its Deploys page, named by services.navDeploys (Render's text, w3/m555)",
  },
  "services.cronTriggerSuspended": {
    message: "恢复此定时任务后才能触发运行。",
    description:
      "Tooltip of a disabled Trigger Run while the cron job is suspended, shown in the Runs page's empty states (Render's text, w3/m556)",
  },
  "services.cronRunsLoadMore": {
    message: "加载更多",
    description: "Cron run history pagination button",
  },
  "services.cronRunsLoadingMore": {
    message: "加载中…",
    description: "Cron run history pagination busy label",
  },
  "services.cronRunsLoadError": {
    message: "无法加载定时任务运行记录。",
    description: "Cron run history read error",
  },
  "services.cronRunsLoadFailed": {
    message: "抱歉，无法加载此定时任务的运行记录。要刷新后重试吗？",
    description:
      "Cron Runs page: the warning shown in place of the list when the runs could not be read (Render's text, w3/m556)",
  },
  "services.cronRunsSearchPlaceholder": {
    message: "搜索定时任务运行",
    description:
      "Cron Runs page: the search field's placeholder and name (Render's text, w3/m556)",
  },
  "services.cronRunsSearchClear": {
    message: "清除搜索",
    description:
      "Cron Runs page: the search field's clear button, for assistive tech (w3/m556)",
  },
  "services.cronRunsColRun": {
    message: "运行",
    description:
      "Cron Runs page: the list's first column header, before the count (Render's RUN, w3/m556)",
  },
  "services.cronRunsColTrigger": {
    message: "触发方式",
    description:
      "Cron Runs page: the Trigger column's header, and a row's trigger for assistive tech (Render's TRIGGER, w3/m556)",
  },
  "services.cronRunTitle": {
    message: "定时任务运行",
    description: "Cron Runs page: a run row's title (Render's text, w3/m556)",
  },
  "services.cronRunStartedAgo": {
    message: "{timestamp}运行",
    description:
      'Cron Runs page: when a run started, under its title; {timestamp} is elapsed text like "2 hours ago" (Render\'s "Run 21h ago", w3/m556)',
  },
  "services.cronRunBy": {
    message: "由 {user} 触发",
    description:
      'Cron Runs page: after when a run started, the email of the user who triggered it (Render\'s "by <user>", w3/m556)',
  },
  "services.cronRunByYou": {
    message: "由你触发",
    description:
      'Cron Runs page: after when a run started, when the viewer triggered it (Render\'s "by you", w3/m556)',
  },
  "services.cronRunCanceledBy": {
    message: "已由 {user} 取消",
    description:
      "Cron Runs page: a canceled run's line naming the email of the user who canceled it (Render's text, w3/m556)",
  },
  "services.cronRunCanceledByYou": {
    message: "已由你取消",
    description:
      "Cron Runs page: a canceled run's line when the viewer canceled it (Render's \"Canceled by you\", w3/m556)",
  },
  "services.cronRunTriggerScheduled": {
    message: "定时",
    description:
      "Cron Runs page: the trigger of a run the schedule started (Render's text, w3/m556)",
  },
  "services.cronRunTriggerManual": {
    message: "手动",
    description:
      "Cron Runs page: the trigger of a run a user started (Render's text, w3/m556)",
  },
  "services.cronRunsNoMatchTitle": {
    message: "没有匹配的结果",
    description:
      "Cron Runs page: title when the search matches none of the loaded runs (Render's text, w3/m556)",
  },
  "services.cronRunsNoMatchBody": {
    message: "没有找到想要的内容？请调整搜索词并检查拼写。",
    description:
      "Cron Runs page: body when the search matches none of the loaded runs (Render's text, w3/m556)",
  },
  "services.cronRunsResetSearch": {
    message: "重置搜索",
    description:
      "Cron Runs page: the button that clears a search that matched nothing (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyRecentTitle": {
    message: "此定时任务在过去 90 天内没有运行过。",
    description:
      "Cron Runs page: title when a cron job whose build succeeded lists no runs (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyRecentBody": {
    message: "你可以手动触发一次运行，或等待下一次定时运行。",
    description:
      "Cron Runs page: body when a cron job whose build succeeded lists no runs, above Trigger Run (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyNeverTitle": {
    message: "此定时任务还没有运行过。",
    description:
      "Cron Runs page: title when a cron job whose build never succeeded has no runs (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyNeverBody": {
    message: "它会在首次构建完成后运行，你也可以手动触发一次运行。",
    description:
      "Cron Runs page: body when a cron job whose build never succeeded has no runs, above Trigger Run (Render's text, w3/m556)",
  },
  "services.cronRunsCount_other": {
    message: "{count} 次运行",
    description:
      "Cron Runs page: the list's count, for assistive tech, beside RUN (Render's \"30 runs\", w3/m556)",
  },
  "services.suspendCardDescription": {
    message:
      "暂停服务会将其关闭并停止处理流量。服务的 URL 和证书会保留，你可以随时恢复。",
    description:
      "Settings tab suspend section description, for the types served at a public host",
  },
  "services.suspendCardDescriptionNoUrl": {
    message: "暂停服务会将其关闭并停止运行，你可以随时恢复。",
    description:
      "Settings tab suspend section description, for private services and background workers — neither has a public URL or certificates to keep",
  },
  "services.resumeCardDescription": {
    message: "恢复服务将使其重新上线并开始处理流量。",
    description: "Settings tab resume section description",
  },
  "services.resumeCardDescriptionCrashLoop": {
    message:
      "该服务在 24 小时内反复启动失败、无法变为健康状态，因此已被暂停。常见原因是配置错误、应用代码缺陷或计算套餐过小。请先修复问题，再恢复服务使其重新上线。",
    description:
      "Settings tab resume section description for a service the platform suspended for a crash loop (stuck_crashlooping)",
  },
  "services.resumeCardDescriptionCron": {
    message: "恢复此定时任务会恢复计划运行。",
    description: "Settings tab resume section description for a cron job",
  },
  "services.deleteOrSuspendTitle": {
    message: "删除或暂停",
    description:
      "Settings tab: the last section's title, Render's \"Delete or suspend\": the delete row, then the suspend or resume row (w1/m1125)",
  },
  "services.dangerZoneDescription": {
    message: "删除服务将永久移除该服务、其部署及其 URL，且无法撤销。",
    description:
      "Settings tab delete section description, for the types served at a public host",
  },
  "services.dangerZoneDescriptionNoUrl": {
    message: "删除服务将永久移除该服务及其部署，且无法撤销。",
    description:
      "Settings tab delete section description, for private services, background workers and cron jobs — none of which have a URL to remove",
  },
  "services.deleteButton": {
    message: "删除服务",
    description: "Danger-zone button that opens the delete-confirm dialog",
  },
  "services.deleteConfirmTitle": {
    message: "删除 {name}？",
    description: "Delete-confirm dialog title",
  },
  "services.deleteConfirmBody": {
    message: "此操作无法撤销。确定要删除此 {type} 吗？",
    description:
      "Delete-confirm dialog body ({type} = lowercase Render type words, e.g. 'web service')",
  },
  "services.deleteConfirmPrompt": {
    message: "在下方输入 {phrase} 以确认。",
    description:
      "Body prompt naming Render's exact 'sudo delete <type> <name>' phrase (rendered bold by SudoCommandField)",
  },
  "services.deleteCancel": {
    message: "取消",
    description: "Delete-confirm dialog cancel button",
  },
  "services.deleteConfirm": {
    message: "删除服务",
    description:
      "Delete-confirm dialog submit button (armed once the name matches)",
  },
  "services.deleteSuccess": {
    message: "已删除 {name}",
    description: "Toast on a successful service delete",
  },
  "services.deleteError": {
    message: "无法删除 {name}",
    description: "Toast on a failed service delete",
  },
  "services.newServiceButton": {
    message: "新建服务",
    description:
      "Button on the services list page that opens the create wizard",
  },
  "services.createTitle": {
    message: "新建服务",
    description: "Create-wizard page title",
  },
  "services.createWebTitle": {
    message: "新建 Web 服务",
    description:
      "Create-wizard page title when the web_service type is selected",
  },
  "services.createWebDescription": {
    message: "从 Git 仓库或 Docker 镜像部署 Web 服务。",
    description:
      "Create-wizard page subtitle when the web_service type is selected",
  },
  "services.createPrivateTitle": {
    message: "新建私有服务",
    description:
      "Create-wizard page title when the private_service type is selected",
  },
  "services.createPrivateDescription": {
    message: "从 Git 仓库或 Docker 镜像部署私有服务。",
    description:
      "Create-wizard page subtitle when the private_service type is selected",
  },
  "services.createWorkerTitle": {
    message: "新建后台工作进程",
    description:
      "Create-wizard page title when the background_worker type is selected",
  },
  "services.createWorkerDescription": {
    message: "从 Git 仓库或 Docker 镜像部署后台工作进程。",
    description:
      "Create-wizard page subtitle when the background_worker type is selected",
  },
  "services.createStaticTitle": {
    message: "新建静态站点",
    description:
      "Create-wizard page title when the static_site type is selected",
  },
  "services.createStaticDescription": {
    message: "从 Git 仓库构建并部署静态站点。",
    description:
      "Create-wizard page subtitle when the static_site type is selected",
  },
  "services.createCronTitle": {
    message: "新建定时任务",
    description: "Create-wizard page title when the cron_job type is selected",
  },
  "services.createCronDescription": {
    message: "按重复计划运行一条命令。",
    description:
      "Create-wizard page subtitle when the cron_job type is selected",
  },
  "services.createSourceTitle": {
    message: "源代码",
    description: "Create-wizard source-picker section label",
  },
  "services.createTabGitHub": {
    message: "GitHub",
    description: "Create-wizard source-tab label for connected GitHub repos",
  },
  "services.createTabPublicGit": {
    message: "公开 Git URL",
    description: "Create-wizard source-tab label for a public git URL",
  },
  "services.createTabImage": {
    message: "已有镜像",
    description: "Create-wizard source-tab label for a pre-built Docker image",
  },
  "services.createRepoSearchShort": {
    message: "搜索…",
    description:
      "Repository search placeholder where the field is narrow (a phone); the field keeps its full accessible name",
  },
  "services.createRepoCurrent": {
    message: "当前",
    description:
      "Update Source repository list: tag on the repository the service uses now, shown once another one is chosen",
  },
  "services.createRepoSearchPlaceholder": {
    message: "搜索仓库…",
    description: "Create-wizard GitHub tab repo-search input placeholder",
  },
  "services.createRepoPrivateBadge": {
    message: "私有",
    description: "Badge on a private GitHub repo row in the repo picker",
  },
  "services.createRepoEmpty": {
    message: "未找到仓库。",
    description:
      "Create-wizard GitHub tab empty state (no repos in the installation)",
  },
  "services.createRepoNoMatch": {
    message: "没有与你的搜索匹配的仓库。",
    description:
      "Create-wizard GitHub tab empty state when the search filter returns nothing",
  },
  "services.createRepoEmptyHint": {
    message: "在 GitHub 上授权 bex 访问仓库，或连接另一个账号。",
    description:
      "Source picker GitHub tab, under the empty state: what to do when the connected accounts grant no repository. Credentials is the menu beside the search field",
  },
  "services.createRepoLoadError": {
    message: "无法加载你的仓库。",
    description:
      "Source picker GitHub tab: the repository list could not be read, shown with a Try again button. Not the same as having no repositories",
  },
  "services.createRepoListLabel": {
    message: "仓库",
    description:
      "Accessible name of the repository list in the source picker's GitHub tab",
  },
  "services.createRepoClearSearch": {
    message: "清除搜索",
    description:
      "Source picker GitHub tab: button under the no-match message that empties the repository search field",
  },
  "services.sourceNoChangesDeploy": {
    message: "没有需要部署的更改。",
    description:
      "Update Source dialog footer, beside a disabled Deploy button (the GitHub, Public Git and Build source tabs): the dialog still shows the service's current source and build settings, so there is nothing to deploy",
  },
  "services.sourceNoChangesConnect": {
    message: "没有需要连接的更改。",
    description:
      "Update Source dialog footer, beside a disabled Connect button (the Existing Image tab): the dialog still shows the image and registry credential the service already runs, so there is nothing to connect",
  },
  "services.sourceSelectRepo": {
    message: "请选择一个仓库。",
    description:
      "Update Source dialog footer: why Deploy is disabled on the GitHub tab before a repository is picked",
  },
  "services.sourceSelectBuildSource": {
    message: "请选择一个构建源。",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Build source tab before one is picked",
  },
  "services.sourceEnterRepoUrl": {
    message: "请输入仓库 URL。",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Public Git URL tab while the URL field is empty",
  },
  "services.sourceEnterImage": {
    message: "请输入镜像。",
    description:
      "Update Source dialog footer: why Connect is disabled on the Existing Image tab while the image field is empty",
  },
  "services.createRepoOpenCredentials": {
    message: "打开凭据",
    description:
      "Source picker GitHub tab: button under the empty repository list that opens the Credentials menu beside the search field",
  },
  "services.sourcePending": {
    message: "新的源：{source}",
    description:
      "Update Source dialog footer: names what the primary button (Deploy, or Connect on the Existing Image tab) will deploy. {source} is a repository and branch, an image, or a build source's name",
  },
  "services.sourceBranchLocked": {
    message: "选择仓库后可用。",
    description:
      "Update Source dialog: helper under the disabled Branch field before a repository is picked or a valid URL entered",
  },
  "services.sourceNoBuildSources": {
    message: "没有可选的构建源。",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Build source tab when the workspace has no build sources",
  },
  "services.sourceFixField": {
    message: "请先填好上面的字段。",
    description:
      "Update Source dialog footer: why the primary button (Deploy, or Connect on the Existing Image tab) is disabled while a field is malformed (its own message is under it) or a required one is empty",
  },
  "services.createRepoNoMatchHint": {
    message: "没有列出？在 GitHub 上授权 bex 访问它，或连接另一个账号。",
    description:
      "Source picker GitHub tab, under the no-match message: the usual cause is a repository the connected accounts do not grant. Shown with Clear search and Open Credentials buttons",
  },
  "services.sourceBranchLockedUrl": {
    message: "输入仓库 URL 后可用。",
    description:
      "Update Source dialog, Public Git URL tab: helper under the disabled Branch field before a valid URL is entered",
  },
  "services.createGitConnectPromptTitle": {
    message: "连接 GitHub",
    description:
      "Create-wizard GitHub tab connect-prompt heading (no GitHub connection yet)",
  },
  "services.createGitConnectPromptBody": {
    message: "连接你的 GitHub 账号，以便从私有或公开仓库部署服务。",
    description:
      "Create-wizard GitHub tab connect-prompt body (no GitHub connection yet)",
  },
  "services.createPublicUrlLabel": {
    message: "仓库 URL",
    description: "Create-wizard Public Git URL tab input label",
  },
  "services.createPublicUrlPlaceholder": {
    message: "https://github.com/you/your-repo",
    description: "Create-wizard Public Git URL tab input placeholder",
  },
  "services.createPublicUrlError": {
    message:
      "请输入 https:// URL，或 GitHub SSH URL（git@github.com:owner/repo.git）。",
    description: "Create-wizard Public Git URL tab validation message",
  },
  "services.createPublicUrlFileError": {
    message: "请使用仓库 URL，而不是文件页面。",
    description:
      "Create-wizard Public Git URL: a GitHub file (blob) page was pasted, which names no repository to build (w4/576)",
  },
  "services.createImageLabel": {
    message: "镜像 URL",
    description:
      "Image URL label: the Existing Image tab input in the create form, Settings' Update Source and a new Build Source, and a Build Source's Settings input (Render's 'Image URL', w1/173, w1/234)",
  },
  "services.createImagePlaceholder": {
    message: "docker.io/library/nginx:latest",
    description: "Create-wizard Existing Image tab input placeholder",
  },
  "services.createImagePortHint": {
    message:
      "bex 会使用镜像声明（EXPOSE）的端口。仅当镜像监听的端口未声明时，才需要在下方设置端口。",
    description:
      "Create-wizard Existing Image tab hint: set the port below to the one the image listens on (w9/011, w6/m149)",
  },
  "services.imageCheckFullName": {
    message: "请提供镜像的完整名称。",
    description:
      "Under the Image URL field: the value is not an image reference, so it is not checked (Render's 'Please supply the full name of the image.', w1/173)",
  },
  "services.imageCheckGitRepository": {
    message: "镜像 URL 无效——你是想部署 Git 仓库吗？",
    description:
      "Settings > Update Source, under the Image URL field: a refused URL that looks like a GitHub or GitLab repository (Render's Update Image hint, w1/173)",
  },
  "services.imageUrlDescription": {
    message: "外部镜像的镜像 URL。",
    description:
      "Settings > Update Source, under the Image URL label (Render's Update Image dialog: 'The image URL for your external image.', w1/173)",
  },
  "services.imageCheckHelper": {
    message: "从 Docker 镜像仓库部署镜像",
    description:
      "Helper line under the Image URL field of the create form's Existing Image tab (Render's 'Deploy an image from a Docker registry', w1/m673)",
  },
  "services.imageCheckChecking": {
    message: "正在检查镜像",
    description:
      "Accessible name of the spinner at the end of the Image URL field while bex reads the image from its registry (w1/m673)",
  },
  "services.imageCheckDoesNotExist": {
    message:
      "未找到公开镜像。你可能在使用私有镜像，请添加凭据，或检查镜像 URL 是否有误。",
    description:
      "Under the Image URL field: the registry has no public image at this URL and no credential is chosen (Render's does_not_exist, w1/m673)",
  },
  "services.imageCheckDoesNotExistWithCredential": {
    message: "提供的镜像 URL 和镜像仓库凭据无效。",
    description:
      "Under the Image URL field: with the chosen credential the registry still has no image at this URL (Render's does_not_exist with a credential, w1/m673)",
  },
  "services.imageCheckInvalidUrl": {
    message: "提供的镜像 URL 无效。",
    description:
      "Under the Image URL field: the URL cannot name an image bex may pull (Render's invalid_input_url, w1/m673), also said without a check for a reference over 512 bytes or with a private registry host (w1/173)",
  },
  "services.imageCheckInvalidCredential": {
    message: "提供的镜像仓库凭据无效。",
    description:
      "Under the Image URL field: the registry refused the chosen credential (Render's invalid_registry_credential, w1/m673)",
  },
  "services.imageCheckUnsupportedPlatform": {
    message:
      "提供的镜像 URL 指向的镜像平台无效。镜像必须为 linux/amd64 平台构建。",
    description:
      "Under the Image URL field: the image is not built for linux/amd64 (Render's unsupported_platform; keep 'linux/amd64' as is, w1/m673)",
  },
  "services.imageCheckTooLarge": {
    message: "此 Docker 镜像的压缩大小超过了允许的上限。",
    description:
      "Under the Image URL field: the image's compressed size is over the 10 GB limit (Render's image_too_large, w1/m673)",
  },
  "services.imageCheckError": {
    message: "发生错误。",
    description:
      "Under the Image URL field: the image check failed in a way none of the specific messages names (Render's 'An error occurred.', w1/m673)",
  },
  "services.imageCheckPublic": {
    message: "这是无需凭据即可访问的公开镜像。",
    description:
      "Settings > Update source, under the Image URL field: the image is public and deployable with no credential (w1/m673)",
  },
  "services.imageCheckAuthorized": {
    message: "已通过所选凭据获得此镜像的访问授权。",
    description:
      "Settings > Update source, under the Image URL field: the chosen credential can pull the image (w1/m673)",
  },
  "services.createBlockedImageChecking": {
    message: "正在检查镜像…",
    description:
      "Create-wizard action bar: why Deploy is held while bex checks the image against its registry (w1/m673)",
  },
  "services.createBlockedImage": {
    message: "无法部署此镜像。请检查镜像 URL 和凭据。",
    description:
      "Create-wizard action bar: why Deploy is held after the image check failed (w1/m673)",
  },
  "services.sourceCheckingImage": {
    message: "正在检查镜像…",
    description:
      "Settings > Update source footer: why Connect is held while bex checks the image against its registry (w1/m673)",
  },
  "services.createFieldPort": {
    message: "端口",
    description: "Create wizard: service port field label",
  },
  "services.createFieldPortFromImage": {
    message: "从镜像读取",
    description:
      "Create wizard: port placeholder for an image-port service (a Docker-built or prebuilt-image web or private service), whose ports come from its image (w6/m148, w4/m243, w4/m323)",
  },
  "services.createFieldPortImageHint": {
    message: "留空则镜像声明的端口会成为 $PORT。",
    description:
      "Create wizard: port hint for an image-port private service (Docker-built or prebuilt image), whose primary is also its $PORT — blank takes the image's declared ports (w6/m148, w4/m323, w4/615)",
  },
  "services.createFieldPortImageHintWeb": {
    message:
      "留空则将流量路由到镜像声明的端口；除非你设置端口，$PORT 变量始终为 10000。",
    description:
      "Create wizard: port hint for an image-port web service (Docker-built or prebuilt image) — the selected port gets the traffic, while $PORT stays Render's 10000 unless set (w4/m243, w4/615)",
  },
  "services.createFieldPortHint": {
    message:
      "容器必须监听端口 {port}；bex 会将流量路由到该端口并将其设为 $PORT。",
    description: "Create wizard: service port field hint",
  },
  "services.createRegistryCredentialLabel": {
    message: "镜像仓库凭据",
    description: "Create-wizard private-image registry credential label",
  },
  "services.createRegistryCredentialPlaceholder": {
    message: "选择镜像仓库凭据",
    description: "Create-wizard registry credential picker placeholder",
  },
  "services.createRegistryCredentialNone": {
    message: "无凭据 — 公开镜像",
    description: "Create-wizard registry credential picker empty option",
  },
  "services.createRegistryCredentialDescription": {
    message:
      "如果镜像或 Dockerfile 基础镜像是私有的，请选择工作区中已存储的凭据。",
    description: "Create-wizard registry credential picker help text",
  },
  "services.registryCredentialEmpty": {
    message: "没有可用的已存储镜像仓库凭据。",
    description: "Registry credential selector empty state",
  },
  "services.registryCredentialListError": {
    message: "无法加载镜像仓库凭据。",
    description: "Registry credential selector load error",
  },
  "services.registryCredentialManage": {
    message: "管理镜像仓库凭据",
    description: "Link from a service credential selector to account settings",
  },
  "services.registryCredentialAdd": {
    message: "添加凭据",
    description:
      "First item of every Credential dropdown: opens the Add Credential dialog in place (w4/m670)",
  },
  "services.registryCredentialSave": {
    message: "保存凭据",
    description: "Service Settings registry credential save action",
  },
  "services.registryCredentialSaved": {
    message: "镜像仓库凭据已更新。",
    description: "Toast after attaching or changing a registry credential",
  },
  "services.registryCredentialCleared": {
    message: "镜像仓库凭据已清除。",
    description: "Toast after clearing a registry credential",
  },
  "services.registryCredentialError": {
    message: "无法更新镜像仓库凭据。",
    description: "Toast after a registry credential update fails",
  },
  "services.headerRegistryCredential": {
    message: "镜像仓库凭据：",
    description: "Service detail header label for a bound registry credential",
  },
  "services.createSettingsTitle": {
    message: "设置",
    description: "Create-wizard settings section heading",
  },
  "services.createFieldName": {
    message: "名称",
    description: "Create-wizard name input label",
  },
  "services.createFieldNamePlaceholder": {
    message: "my-service",
    description: "Create-wizard name input placeholder",
  },
  "services.createFieldNameError": {
    message: "请输入最多 100 个字符的名称，不能包含换行或控制字符。",
    description: "Create-wizard name validation message",
  },
  "services.createFieldNameResourceName": {
    message: "资源名称：{name}",
    description:
      "Create-wizard preview of the resource name (slug) bex derives from a free-form service name (w5/m153)",
  },
  "services.createFieldNameTaken": {
    message: "该名称已被使用",
    description:
      "Create-wizard inline error when the service name is already taken in the current workspace (w4/m19)",
  },
  "services.createFieldNameUseSuggestion": {
    message: "使用 {name}",
    description:
      "Create-wizard button offering the suggested free name in place of a taken one (w4/m19)",
  },
  "services.createFieldNameChecking": {
    message: "正在检查可用性…",
    description:
      "Create-wizard transient message while the debounced name-availability check is in flight (w4/m19)",
  },
  "services.createFieldBranch": {
    message: "分支",
    description: "Create-wizard branch input label (git sources)",
  },
  "services.createFieldBranchPlaceholder": {
    message: "仓库默认分支",
    description:
      "Create-wizard branch input placeholder when the repo's default is not known client-side: a blank branch builds the repository's default branch (w8/m76)",
  },
  "services.createFieldRootDir": {
    message: "根目录",
    description: "Create-wizard root-directory input label",
  },
  "services.createFieldRootDirPlaceholder": {
    message: "例如：backend",
    description: "Create-wizard root-directory input placeholder",
  },
  "services.createFieldRootDirHint": {
    message: "构建所使用的子目录。留空则使用仓库根目录。",
    description: "Create-wizard root-directory input hint text",
  },
  "services.createFieldRuntime": {
    message: "运行时",
    description: "Create-wizard Render-compatible runtime selector label",
  },
  "services.createFieldBuildCommand": {
    message: "构建命令",
    description: "Create-wizard Render-compatible build command label",
  },
  "services.createFieldStartCommand": {
    message: "启动命令",
    description: "Create-wizard Render-compatible start command label",
  },
  "services.createFieldDockerfilePath": {
    message: "Dockerfile 路径",
    description: "Create-wizard Dockerfile-path label for the Docker runtime",
  },
  "services.createFieldDockerfilePathPlaceholder": {
    message: "Dockerfile",
    description: "Create-wizard Dockerfile-path placeholder",
  },
  "services.createFieldDockerfilePathHint": {
    message: "相对于根目录的路径。留空则使用 Dockerfile。",
    description: "Create-wizard Dockerfile-path help text",
  },
  "services.createFieldDockerCommand": {
    message: "Docker 命令",
    description: "Create-wizard Docker CMD override label (Render wording)",
  },
  "services.createFieldDockerCommandPlaceholder": {
    message: "使用 Dockerfile CMD",
    description: "Create-wizard optional Docker Command placeholder",
  },
  "services.imageCommandHint": {
    message: "覆盖镜像的默认命令（其 CMD）。留空则使用默认命令。",
    description: "Existing Image service Settings: Docker Command help text",
  },
  "services.imageCommandPlaceholder": {
    message: "使用镜像的默认命令",
    description:
      "Create-wizard and settings placeholder for an Existing Image service's optional Docker Command",
  },
  "services.createRuntimeNode": {
    message: "Node",
    description: "Create-wizard Node runtime option",
  },
  "services.createRuntimePython": {
    message: "Python 3",
    description: "Create-wizard Python runtime option",
  },
  "services.createRuntimeGo": {
    message: "Go",
    description: "Create-wizard Go runtime option",
  },
  "services.createRuntimeRuby": {
    message: "Ruby",
    description: "Create-wizard Ruby runtime option",
  },
  "services.createRuntimeRust": {
    message: "Rust",
    description: "Create-wizard Rust runtime option",
  },
  "services.createRuntimeElixir": {
    message: "Elixir",
    description: "Create-wizard Elixir runtime option",
  },
  "services.createRuntimeDocker": {
    message: "Docker",
    description: "Create-wizard Docker runtime option",
  },
  "services.createFieldPlan": {
    message: "计算套餐",
    description: "Create-wizard plan-picker section label",
  },
  "services.createFieldAutoDeploy": {
    message: "推送时自动部署",
    description: "Create-wizard auto-deploy toggle label",
  },
  "services.createFieldAutoDeployHint": {
    message: "推送到该分支时自动重新部署。",
    description: "Create-wizard auto-deploy toggle hint text",
  },
  "services.createCancel": {
    message: "取消",
    description: "Create-wizard cancel button",
  },
  "services.createSubmit": {
    message: "部署服务",
    description: "Create-wizard submit button",
  },
  "services.createSuccess": {
    message: "正在部署 {name}…",
    description: "Toast shown after createService succeeds",
  },
  "services.createError": {
    message: "无法创建 {name}，请重试。",
    description: "Toast shown after createService fails",
  },
  "services.scaleSuccess_other": {
    message: "正在缩放至 {count} 个实例…",
    description:
      "Toast acknowledging that scaleService accepted the desired count; convergence is still asynchronous",
  },
  "services.scaleError": {
    message: "更新实例数量失败。",
    description: "Toast shown after scaleService fails",
  },
  "services.createTypePickerTitle": {
    message: "服务类型",
    description: "Label above the service type picker in the create wizard",
  },
  "services.createTypeWebDesc": {
    message: "在公共 URL 上公开你的服务",
    description:
      "Description shown under the Web Service type card in the create wizard",
  },
  "services.createTypePrivateDesc": {
    message: "仅在平台网络内部可访问",
    description: "Description shown under the Private Service type card",
  },
  "services.createTypeWorkerDesc": {
    message: "无端口或 URL 的后台处理进程",
    description: "Description shown under the Background Worker type card",
  },
  "services.createTypeCronDesc": {
    message: "按定时计划运行命令",
    description: "Description shown under the Cron Job type card",
  },
  "services.createTypeStaticDesc": {
    message: "从对象存储构建并托管静态站点",
    description: "Description shown under the Static Site type card",
  },
  "services.createFieldSchedule": {
    message: "计划表达式",
    description: "Label for the cron schedule field in the create wizard",
  },
  "services.createFieldSchedulePlaceholder": {
    message: "*/5 * * * *",
    description: "Placeholder for the cron schedule field",
  },
  "services.createFieldScheduleError": {
    message: "请输入有效的 5 字段 cron 表达式，例如 0 0 * * *。",
    description: "Validation error for an invalid cron expression",
  },
  "services.createFieldCommand": {
    message: "命令",
    description: "Label for the command field in the create wizard",
  },
  "services.createFieldCommandPlaceholder": {
    message: "python script.py",
    description: "Placeholder for the command field",
  },
  "services.createFieldCommandHint": {
    message: "定期运行的命令。",
    description: "Hint text under the command field",
  },
  "services.createFieldPublishPath": {
    message: "发布目录",
    description: "Label for the publish directory field in the create wizard",
  },
  "services.createFieldPublishPathPlaceholder": {
    message: "例如 dist",
    description: "Placeholder for the publish directory field",
  },
  "services.createFieldPublishPathHint": {
    message:
      "存放构建产物的文件夹，相对于根目录（例如 dist，或用 . 表示根目录本身）。",
    description: "Hint text under the publish directory field",
  },
  "services.createFieldPublishPathRequired": {
    message:
      "必填。请输入作为站点根目录的构建输出目录，相对于根目录（Root Directory）（如 dist、build、public，或用 . 表示根目录本身；根目录留空时即仓库根目录）。",
    description:
      "Hint under the publish directory field while it is blank: the field is required, the placeholder is only an example",
  },
  "services.createNoPublicUrlNote": {
    message: "此服务类型没有公共 URL。",
    description:
      "Note shown for private/worker types that don't produce a public URL",
  },
  "services.createFieldEnvVarsTitle": {
    message: "环境变量",
    description: "Section heading for env vars in the create wizard",
  },
  "services.createFieldEnvVarsAdd": {
    message: "添加变量",
    description: "Button to add an env var row in the create wizard",
  },
  "services.envRowKey": {
    message: "变量 {n} 键名",
    description:
      "A create-flow variable row's key field (aria-label), named by its row as its Remove button is (w4/544)",
  },
  "services.envRowValue": {
    message: "变量 {n} 值",
    description:
      "A create-flow variable row's value field (aria-label), named by its row (w4/544)",
  },
  "services.envRowGenerate": {
    message: "为变量 {n} 生成值",
    description:
      "A create-flow variable row's Generate button (aria-label), named by its row (w4/544)",
  },
  "services.envRowRemove": {
    message: "删除变量 {n}",
    description:
      "A create-flow variable row's Remove button (aria-label), named by its row (w4/544)",
  },
  "services.fileRowName": {
    message: "机密文件 {n} 的文件名",
    description:
      "A create-flow secret file row's name field (aria-label), named by its row (w4/544)",
  },
  "services.fileRowContent": {
    message: "机密文件 {n} 内容",
    description:
      "A create-flow secret file row's contents field (aria-label), named by its row (w4/544)",
  },
  "services.fileRowRemove": {
    message: "删除机密文件 {n}",
    description:
      "A create-flow secret file row's Remove button (aria-label), named by its row (w4/544)",
  },
  "services.createFieldEnvVarsKey": {
    message: "键名",
    description: "Label for the env var key column in the create wizard",
  },
  "services.createFieldEnvVarsValue": {
    message: "值",
    description: "Label for the env var value column in the create wizard",
  },
  "services.createFieldEnvVarsKeyPlaceholder": {
    message: "KEY_NAME",
    description: "Placeholder for the env var key input in the create wizard",
  },
  "services.createFieldEnvVarsValuePlaceholder": {
    message: "值",
    description: "Placeholder for the env var value input in the create wizard",
  },
  "services.createFieldSecretFilesTitle": {
    message: "机密文件",
    description: "Section heading for secret files in the create wizard",
  },
  "services.createFieldSecretFilesAdd": {
    message: "添加机密文件",
    description: "Button to add a create-time secret file",
  },
  "services.createFieldSecretFilesNamePlaceholder": {
    message: "credentials.json",
    description: "Placeholder for a secret file name",
  },
  "services.createFieldSecretFilesContentPlaceholder": {
    message: "粘贴机密内容",
    description: "Placeholder for secret file contents",
  },
  "services.createFieldEnvironmentTitle": {
    message: "项目和环境",
    description: "Create wizard grouping section title",
  },
  "services.createFieldProject": {
    message: "项目",
    description: "Accessible label for the create project picker",
  },
  "services.createFieldProjectNone": {
    message: "无项目",
    description: "Unassigned option in the project picker",
  },
  "services.createFieldEnvironment": {
    message: "环境",
    description: "Accessible label for the create environment picker",
  },
  "services.createFieldEnvironmentNone": {
    message: "无环境",
    description: "Unassigned option in the environment picker",
  },
  "services.createFieldEnvironmentHint": {
    message: "选择环境也会将服务加入其所属项目。",
    description: "Hint for create-time environment assignment",
  },
  "services.navEvents": {
    message: "事件",
    description: "Service-detail nav item (events tab)",
  },
  "services.navDeploys": {
    message: "部署",
    description:
      "Service-detail nav item (dedicated deploy-history tab, w9/002)",
  },
  "services.navRuns": {
    message: "运行",
    description:
      "Service-detail nav item for a cron job: its run history, Render's Runs page (w2/m360)",
  },
  "services.navDisk": {
    message: "磁盘",
    description:
      "Service-detail nav item (persistent disk page); Render's label is singular",
  },
  "services.diskDescription": {
    message:
      "挂载一块 SSD，让服务的文件系统数据在多次部署之间得以保留。磁盘按每月 $0.175/GB 计费。",
    description:
      "Disk tab card description; bex's rate is 30% below Render's $0.25",
  },
  "services.diskEmptyTitle": {
    message: "尚未挂载磁盘",
    description: "Disk tab empty state title",
  },
  "services.diskEmptyBody": {
    message: "只有磁盘挂载路径下的文件会在部署和重启之间保留。",
    description: "Disk tab empty state body",
  },
  "services.diskPaidOnly": {
    message: "磁盘需要付费计算套餐。升级此服务的套餐即可挂载。",
    description: "Shown instead of the add button on a free service",
  },
  "services.diskPendingPaidDeploy": {
    message:
      "此服务当前仍运行在免费套餐上。请先部署已保存的计算套餐再添加磁盘。",
    description:
      "Disk tab explanation when a Free-running service has a saved paid upgrade awaiting deploy (w35/m825)",
  },
  "services.diskPendingFreeDeploy": {
    message:
      "已保存降级到免费套餐（将在下次部署时生效）。磁盘需要付费计算套餐。",
    description:
      "Disk tab explanation when a paid-running service has a saved Free downgrade awaiting deploy (w35/m825)",
  },
  "services.diskSingleInstanceOnly": {
    message:
      "挂载持久磁盘的服务只能运行单个实例。请先缩容至 1 个实例再添加磁盘。",
    description:
      "Disk tab explanation when a service has more than one instance configured (w35/m825)",
  },
  "services.diskAutoscalingUnsupported": {
    message: "挂载持久磁盘的服务不支持自动伸缩。请先关闭自动伸缩再添加磁盘。",
    description:
      "Disk tab explanation when a service has autoscaling enabled (w35/m825)",
  },
  "services.diskAddAction": {
    message: "添加磁盘",
    description: "Button that opens and submits the add-disk form",
  },
  "services.createDiskRemove": {
    message: "移除磁盘",
    description:
      "Create form Advanced: drops the drafted disk (Render's 'Remove disk', w4/m652)",
  },
  "services.createEnvGroupsDescription": {
    message: "环境组是一组环境变量与机密文件，可在多个服务之间共享。",
    description:
      "Create form Advanced: Linked Environment Groups' description, Render's copy (w4/731)",
  },
  "services.createEnvGroupPlaceholder": {
    message: "选择环境组…",
    description:
      "Create form Advanced: placeholder of a Linked Environment Groups picker with no group chosen (Render's 'Select an environment group…', w4/731)",
  },
  "services.createEnvGroupRowLabel": {
    message: "已关联的环境组 {n}",
    description:
      "Create form Advanced: accessible name of the picker holding the nth linked environment group (w4/731)",
  },
  "services.createEnvGroupAddLabel": {
    message: "关联环境组",
    description:
      "Create form Advanced: accessible name of the empty picker that links one more environment group (w4/731)",
  },
  "services.diskLoadErrorTitle": {
    message: "无法加载此服务的磁盘",
    description: "Disk tab error state title",
  },
  "services.diskWarningsTitle": {
    message: "请注意以下几点：",
    description: "Heading above the five add-disk warnings (Render's wording)",
  },
  "services.diskWarningZeroDowntime": {
    message: "挂载磁盘后，此服务将不再支持零停机部署。",
    description: "Add-disk warning 1",
  },
  "services.diskWarningSingleInstance": {
    message: "挂载了磁盘的服务无法扩展到多个实例。",
    description: "Add-disk warning 2",
  },
  "services.diskWarningOnePerService": {
    message: "每个服务最多只能挂载一块磁盘。",
    description: "Add-disk warning 3",
  },
  "services.diskWarningMountPathOnly": {
    message: "只有磁盘挂载路径下的文件会被持久保存。",
    description: "Add-disk warning 4",
  },
  "services.diskWarningNoSharing": {
    message: "其他服务无法访问此服务的磁盘。",
    description: "Add-disk warning 5",
  },
  "services.diskMountPathLabel": {
    message: "挂载路径",
    description: "Add-disk form field label",
  },
  "services.diskMountPathHint": {
    message:
      "磁盘的绝对挂载路径。只有此路径下的文件会在部署之间持久保存。不能是根目录 (/)。",
    description: "Add-disk mount path helper text",
  },
  "services.diskMountPathRequired": {
    message: "请输入挂载路径。",
    description: "Client-side validation: empty mount path",
  },
  "services.diskMountPathAbsolute": {
    message: "挂载路径必须是绝对路径（以 / 开头）。",
    description: "Client-side validation: relative mount path",
  },
  "services.diskMountPathTooLong": {
    message: "挂载路径最多只能包含 255 个字符。",
    description: "Client-side validation: mount path over bex-api's length cap",
  },
  "services.diskMountPathNotRoot": {
    message: "挂载路径不能是根目录，也不能以斜杠结尾。",
    description: "Client-side validation: root or trailing slash",
  },
  "services.diskMountPathReserved": {
    message: "该路径由平台保留。请改为挂载到它的某个子目录。",
    description: "Client-side validation: reserved mount path",
  },
  "services.diskMountPathInvalidChars": {
    message: "挂载路径不能包含冒号（:）或控制字符。",
    description:
      "Client-side validation: mount path contains a colon or ASCII control character",
  },
  "services.diskMountPathNotCanonical": {
    message: "挂载路径必须是规范路径，不能包含 '//'、'.' 或 '..' 路径段。",
    description:
      "Client-side validation: mount path contains duplicate slashes or relative dot segments",
  },
  "services.diskSizeLabel": {
    message: "容量",
    description: "Add-disk size field label",
  },
  "services.diskSizeHint": {
    message: "容量之后可以增加，但无法减少。建议从满足需求的最小值开始。",
    description: "Add-disk size helper text (Render's wording)",
  },
  "services.diskSizeRange": {
    message: "请输入 {min} 到 {max} 之间的整数（GB）。",
    description:
      "Create form: the disk size is not a whole number in bex-api's range",
  },
  "services.diskSizeAboveMax": {
    message: "如需大于 1 TB 的容量，请{support}。",
    description:
      "Disk size above Render's 1 TB cap, on the create form and the Disk page (Render's words); {support} links bex's support contact (w2/m1124)",
  },
  "services.diskSizeChip": {
    message: "{size} GB",
    description: "Size quick-select chip and size display",
  },
  "services.diskAddSuccess": {
    message: "磁盘已挂载，服务正在重新部署。",
    description: "Toast after a disk is attached",
  },
  "services.diskGrowLabel": {
    message: "增加容量 (GB)",
    description: "Grow control label on an attached disk",
  },
  "services.diskGrowAction": {
    message: "增加容量",
    description: "Grow button",
  },
  "services.diskGrowHint": {
    message:
      "增加容量不会造成停机，新增的存储空间会在几秒内可用。磁盘永远无法缩小。",
    description: "Grow helper text in Render's wording",
  },
  "services.diskResizeSuccess": {
    message: "磁盘容量已增加。",
    description: "Toast after a successful grow",
  },
  "services.diskDeleteAction": {
    message: "删除磁盘",
    description: "Destructive action on an attached disk",
  },
  "services.diskDeleteTitle": {
    message: "删除此磁盘？",
    description: "Delete confirmation title",
  },
  "services.diskDeleteWarning": {
    message:
      "磁盘上的所有数据都将丢失，服务也将立即失去对它的访问。它的快照也会被删除。此操作无法撤销。",
    description: "Delete confirmation body",
  },
  "services.diskDeleteConfirm": {
    message: "删除磁盘",
    description: "Delete confirmation action",
  },
  "services.diskDeleteSuccess": {
    message: "磁盘已删除。",
    description: "Toast after a disk is deleted",
  },
  "services.diskSnapshotsTitle": {
    message: "快照",
    description: "Snapshots card title",
  },
  "services.diskSnapshotsDescription": {
    message:
      "将磁盘恢复到先前捕获的状态。bex 每 24 小时为每个磁盘创建一次快照，快照在创建后保留七天。{dataLoss}",
    description:
      "Snapshots card description; {dataLoss} is rendered bold as diskSnapshotsDataLossWarning (w35/m827)",
  },
  "services.diskSnapshotsDataLossWarning": {
    message: "所选快照之后磁盘上的所有更改都将丢失！",
    description:
      "Bold post-snapshot data-loss warning inside the Snapshots card description, Render's wording (w35/m827)",
  },
  "services.diskSnapshotsCadenceNotice": {
    message: "磁盘快照每 24 小时创建一次。",
    description:
      "Info banner inside the Snapshots card stating the automatic snapshot cadence, Render's wording (w35/m827)",
  },
  "services.diskSnapshotsNotConfiguredTitle": {
    message: "尚未启用快照",
    description:
      "Snapshots card heading when the deployment has no snapshot object store configured (not a failure).",
  },
  "services.diskSnapshotsNotConfiguredBody": {
    message:
      "此 bex 部署尚未配置用于磁盘快照的对象存储，因此不会生成快照。你的数据不受影响 — 请联系运维人员启用。",
    description:
      "Explains that snapshots are unconfigured rather than broken, and that an operator enables them.",
  },
  "services.diskSnapshotsEmptyTitle": {
    message: "暂无快照",
    description: "Snapshots empty state title",
  },
  "services.diskSnapshotsEmptyBody": {
    message: "第一个快照将在下一次夜间任务中生成。",
    description: "Snapshots empty state body",
  },
  "services.diskSnapshotsFailedTitle": {
    message: "上一次快照失败",
    description: "A disk's most recent nightly snapshot attempt failed",
  },
  "services.diskSnapshotsFailedReadBody": {
    message:
      "此磁盘的部分内容无法读取，因此未生成快照，最近的更改未被备份。已有快照不受影响。如果再次发生，请{support}。",
    description: "Failed snapshot: the volume could not be read",
  },
  "services.diskSnapshotsFailedUploadBody": {
    message:
      "快照无法保存到存储，最近的更改未被备份。已有快照不受影响；下一次夜间任务会重试。",
    description: "Failed snapshot: the object store did not accept it",
  },
  "services.diskSnapshotsFailedConfigBody": {
    message:
      "快照任务无法正确启动，最近的更改未被备份。已有快照不受影响。请{support}。",
    description: "Failed snapshot: the job was misconfigured",
  },
  "services.diskSnapshotsFailedOtherBody": {
    message:
      "上一次快照尝试失败，最近的更改未被备份。已有快照不受影响。如果再次发生，请{support}。",
    description: "Failed snapshot: an unrecognized stage",
  },
  "services.diskSnapshotsOverdueTitle": {
    message: "没有最近的快照",
    description: "A disk's nightly snapshot did not arrive when expected",
  },
  "services.diskSnapshotsOverdueBody": {
    message:
      "预计在 {dueBy} 之前生成的夜间快照尚未生成，此磁盘最近的更改未被备份。已有快照不受影响。如果持续出现，请{support}。",
    description:
      "Explains an overdue nightly snapshot; {dueBy} is a local date/time",
  },
  "services.diskSnapshotsNotRunningTitle": {
    message: "快照未在运行",
    description:
      "The platform could not schedule this disk's nightly snapshots",
  },
  "services.diskSnapshotsNotRunningBody": {
    message:
      "bex 无法为此磁盘安排夜间快照，新的更改未被备份。已有快照不受影响。请{support}。",
    description:
      "Explains that nightly snapshots cannot be scheduled and whom to contact",
  },
  "services.diskSnapshotsUnavailableTitle": {
    message: "快照不可用",
    description: "Snapshots error state title",
  },
  "services.diskRestoreDatabaseWarning": {
    message:
      "不要通过恢复磁盘来恢复运行在其上的数据库 — 在运行中的数据库下方恢复文件可能导致其损坏。请改用该数据库自身的备份与恢复功能。",
    description:
      "Render's database-recovery warning, carried verbatim in meaning",
  },
  "services.diskRestoreAction": {
    message: "恢复",
    description: "Restore button on a snapshot row",
  },
  "services.diskRestoreTitle": {
    message: "恢复此快照？",
    description: "Restore confirmation title",
  },
  "services.diskRestoreWarning": {
    message:
      "服务将停止，磁盘会被替换为此快照，然后服务重新启动。{dataLoss}此操作无法撤销。",
    description:
      "Restore confirmation body; {dataLoss} is rendered bold as diskRestoreDataLossClause (w35/m827)",
  },
  "services.diskRestoreDataLossClause": {
    message: "快照之后写入的所有内容都将丢失。",
    description:
      "Bold post-snapshot data-loss sentence inside the restore confirmation dialog (w35/m827)",
  },
  "services.diskRestoreConfirm": {
    message: "恢复磁盘",
    description: "Restore confirmation action",
  },
  "services.diskUnsupportedType": {
    message:
      "持久磁盘需要挂载到长期运行的实例上，因此仅适用于 Web 服务、私有服务和后台工作进程。",
    description:
      "Empty-state body on the Disk tab for a service type that cannot have a disk.",
  },
  "services.diskSudoPrompt": {
    message: "若要继续，请输入 {phrase}",
    description:
      "Label above the typed-confirmation input for an irreversible disk action.",
  },
  "services.diskConfigTitle": {
    message: "磁盘配置",
    description:
      "Heading of the card holding the disk's mount path and size settings.",
  },
  "services.diskConfigDescription": {
    message: "配置此磁盘的挂载路径和容量。",
    description: "Subtitle of the disk configuration card.",
  },
  "services.diskSizeUnit": {
    message: "GB",
    description: "Unit suffix shown beside the disk size input.",
  },
  "services.diskEditAction": {
    message: "编辑",
    description: "Button that unlocks the disk size field for editing.",
  },
  "services.diskDeleteCardTitle": {
    message: "删除磁盘",
    description:
      "Heading of the delete-disk card. Distinct from diskDeleteTitle, which is the confirmation dialog's question.",
  },
  "services.diskDeleteCardDescription": {
    message: "磁盘将从此服务分离，其上所有数据将被永久删除。",
    description: "Subtitle of the delete-disk card, stating what is lost.",
  },
  "services.diskRestoreStarted": {
    message: "正在恢复磁盘，恢复完成前服务将保持停止。",
    description: "Toast after a restore is requested",
  },
  "services.diskRestorePendingTitle": {
    message: "快照恢复等待中",
    description:
      "Status alert title while a disk snapshot restore is queued or stopping the service",
  },
  "services.diskRestoreRunningTitle": {
    message: "正在恢复快照",
    description:
      "Status alert title while a disk snapshot restore Job is actively writing the volume",
  },
  "services.diskRestoreActiveBody": {
    message: "快照恢复期间服务保持停止，当前恢复完成前无法启动新的恢复。",
    description:
      "Status alert body while a disk snapshot restore is pending or running",
  },
  "services.diskRestoreFailedTitle": {
    message: "快照恢复失败",
    description: "Status alert title when a disk snapshot restore failed",
  },
  "services.diskRestoreFailedBody": {
    message:
      "为避免使用不完整的磁盘数据，服务已保持在 0 副本。请在下方重试恢复快照，或删除该磁盘以恢复服务。",
    description:
      "Status alert body explaining 0-replica hold and recovery actions after a failed disk restore",
  },
  "services.diskRestoreSucceededTitle": {
    message: "快照恢复已完成",
    description:
      "Status alert title after the latest disk snapshot restore succeeded",
  },
  "services.diskRestoreSucceededBody": {
    message: "最近一次快照恢复已于 {completedAt} 完成。",
    description:
      "Status alert body with completion timestamp after a disk snapshot restore succeeded",
  },
  "services.diskRestoreSucceededBodyNoTime": {
    message: "最近一次快照恢复已完成。",
    description:
      "Status alert body without timestamp after a disk snapshot restore succeeded",
  },
  "services.navShell": {
    message: "Shell",
    description: "Service-detail nav item (running-instance SSH page)",
  },
  "services.navCompute": {
    message: "计算",
    description:
      "Service sidebar link to the Compute page: the compute plan, manual scaling and autoscaling, as on Render (w6/m483)",
  },
  "services.eventsCount_other": {
    message: "{count} 条事件",
    description: "Accessible label for the number of visible service events",
  },
  "services.eventsCountAtLeast_other": {
    message: "至少 {count} 条事件",
    description:
      "Accessible label for the event count badge while older events remain unread",
  },
  "services.eventsEmptyTitle": {
    message: "暂无事件",
    description: "Events tab empty-state title",
  },
  "services.eventsEmpty": {
    message: "部署和服务变更将显示在这里。",
    description: "Events tab empty-state description",
  },
  "services.eventsErrorTitle": {
    message: "无法显示事件",
    description: "Events tab query-error title",
  },
  "services.eventsErrorDescription": {
    message: "无法加载此服务的事件。",
    description: "Events tab query-error description",
  },
  "services.eventsRetry": {
    message: "重试",
    description: "Events tab query-error retry button",
  },
  "services.eventsLoadOlder": {
    message: "加载更早的事件",
    description: "加载下一页或更早事件时间段的按钮",
  },
  "services.eventsLoadingOlder": {
    message: "正在加载更早的事件…",
    description: "加载更早服务事件页面时的忙碌标签",
  },
  "services.eventsHistoryEnd": {
    message: "已到达此服务历史记录的起点。",
    description: "加载所有保留的服务事件后的终止标签",
  },
  "services.eventsFilter": {
    message: "筛选事件",
    description: "打开服务事件类型筛选器的按钮",
  },
  "services.eventsFilterSelected": {
    message: "事件类型：{count}",
    description: "带所选类型数量的事件筛选按钮",
  },
  "services.eventsFilterSearch": {
    message: "搜索事件类型",
    description: "服务事件类型搜索输入框",
  },
  "services.eventsFilterShowAll": {
    message: "显示所有事件",
    description:
      "Events tab: button in the filtered-to-nothing state that shows every event type again",
  },
  "services.eventsShownOf": {
    message: "显示 {shown} / {total}",
    description:
      "Events tab: count over the feed while a filter hides some rows; {total} is the loaded count, '20+' while older events remain",
  },
  "services.eventsFilterAll": {
    message: "所有事件",
    description: "服务事件主筛选选项",
  },
  "services.eventsFilterNoMatches": {
    message: "没有匹配搜索的事件类型。",
    description: "事件筛选器中的空搜索结果",
  },
  "services.eventsFilterEmptyTitle": {
    message: "没有匹配的事件",
    description: "已加载历史中没有所选事件类型时的标题",
  },
  "services.eventsFilterEmpty": {
    message: "请选择更多事件类型或加载更早的历史记录。",
    description: "已加载历史中没有所选事件类型时的说明",
  },
  "services.eventsFilterNoneTitle": {
    message: "未选择任何事件类型",
    description:
      "Events tab: title when the filter has every event type deselected",
  },
  "services.eventsFilterNone": {
    message: "至少选择一种类型以查看事件。",
    description:
      "Events tab: body when the filter has every event type deselected",
  },
  "services.eventsFilterGroup.deploy": {
    message: "部署",
    description: "部署事件筛选组",
  },
  "services.eventsFilterGroup.serviceStatus": {
    message: "服务状态",
    description: "服务状态事件筛选组",
  },
  "services.eventsFilterGroup.scaling": {
    message: "伸缩",
    description: "伸缩事件筛选组",
  },
  "services.eventsFilterGroup.maintenanceMode": {
    message: "维护模式",
    description: "维护模式事件筛选组",
  },
  "services.eventsFilterGroup.edgeCache": {
    message: "边缘缓存",
    description: "边缘缓存事件筛选组",
  },
  "services.eventsFilterGroup.configuration": {
    message: "配置",
    description: "bex 配置事件筛选组",
  },
  "services.eventsFilterGroup.other": {
    message: "其他",
    description:
      "Event filter group holding types the API returned that the dashboard catalog does not know yet",
  },
  "services.eventsActor": {
    message: "由 {actor} 操作",
    description: "Actor attribution shown on a service event",
  },
  "services.eventsActorYou": {
    message: "由你操作",
    description:
      'Actor attribution shown on a service event when the viewer acted (Render\'s "Suspended by you", w3-routine/246); another member reads services.eventsActor',
  },
  "services.eventsDeployReference": {
    message: "部署 {id}",
    description: "Deploy identifier shown on a deploy activity row",
  },
  "services.eventsTriggerRollback": {
    message: "回滚",
    description: "Deploy event trigger: rollback",
  },
  "services.eventsTriggerApi": {
    message: "通过 {client} 触发",
    description:
      "Deploy event trigger (w1/260): opened with an API key or token by no known person ({client} is the client's User-Agent as sent, or API: keep it literal)",
  },
  "services.eventsTriggerApiBy": {
    message: "由 {user} 通过 {client} 触发",
    description:
      "Deploy event trigger (w1/260): another person's deploy with an API key or token ({user} is their email, {client} stays literal)",
  },
  "services.eventsTriggerApiByYou": {
    message: "由你通过 {client} 触发",
    description:
      "Deploy event trigger (w1/260): the viewer's own deploy with an API key or token ({client} stays literal)",
  },
  "services.eventsTriggerManual": {
    message: "通过控制面板手动触发",
    description: "Cause of a manual Dashboard deployment",
  },
  "services.eventsTriggerManualByYou": {
    message: "你通过控制面板手动触发",
    description: "Cause of the viewer's manual Dashboard deployment",
  },
  "services.eventsTriggerManualBy": {
    message: "{user} 通过控制面板手动触发",
    description: "Cause of a manual Dashboard deployment by {user}",
  },
  "services.eventsTriggerEnvUpdated": {
    message: "环境已更新",
    description: "Cause of a deployment from an environment change",
  },
  "services.eventsTriggerEnvUpdatedByYou": {
    message: "你已更新环境",
    description: "Cause of a deployment from the viewer's environment change",
  },
  "services.eventsTriggerEnvUpdatedBy": {
    message: "{user} 已更新环境",
    description: "Cause of a deployment from an environment change by {user}",
  },
  "services.eventsTriggerProperty": {
    message: "{property}已更新",
    description: "The {property} setting that triggered deployment",
  },
  "services.eventsTriggerPropertyByYou": {
    message: "你已更新{property}",
    description: "The {property} the viewer changed",
  },
  "services.eventsTriggerPropertyBy": {
    message: "{user} 已更新{property}",
    description: "The {property} that {user} changed",
  },
  "services.eventsTriggerRollbackTo": {
    message: "回滚至 {target}",
    description: "The rollback destination, where {target} is a deploy ID",
  },
  "services.eventsTriggerRollbackToByYou": {
    message: "你已回滚至 {target}",
    description: "The viewer's rollback to deploy {target}",
  },
  "services.eventsTriggerRollbackToBy": {
    message: "{user} 已回滚至 {target}",
    description: "The rollback to deploy {target} by {user}",
  },
  "services.eventsTriggerNewCommit": {
    message: "通过自动部署发布新提交",
    description: "Cause of an automatic deployment from a commit",
  },
  "services.eventsTriggerNewBuild": {
    message: "通过自动部署发布新构建",
    description: "Cause of an automatic deployment using a linked build",
  },
  "services.eventsTriggerDeployHook": {
    message: "通过 Deploy Hook 触发",
    description: "Cause of a deployment from a Deploy Hook",
  },
  "services.eventsTriggerClearCache": {
    message: "构建缓存已清除",
    description:
      "Independent notice that the deployment cleared its build cache",
  },
  "services.eventsTriggerDeployedByRender": {
    message: "平台会定期执行零停机维护以确保可靠性。",
    description: "Cause of a platform maintenance deployment",
  },
  "services.eventsTypeFirstDeployStarted": {
    message: "首次部署已开始",
    description: "Event title when the first deploy starts",
  },
  "services.eventsTypeFirstBuildStarted": {
    message: "首次构建已开始",
    description: "Event title when the first build starts",
  },
  "services.eventsTypeFirstBuildBlocked": {
    message: "首次构建已阻止",
    description: "Event title when the first build is blocked",
  },
  "services.eventsTypeDeployStarted": {
    message: "部署已开始",
    description: "Service activity type: deploy started",
  },
  "services.eventsTypeDeployFinished": {
    message: "部署已完成",
    description: "Service activity type: deploy finished",
  },
  "services.eventsTypeZeroDowntimeRedeployStarted": {
    message: "零停机重新部署已开始",
    description:
      "Service activity type: a Bex-initiated zero-downtime deploy started for a service",
  },
  "services.eventsTypeZeroDowntimeRedeployEnded": {
    message: "零停机重新部署已完成",
    description:
      "Service activity type: a Bex-initiated zero-downtime deploy completed for a service",
  },
  "services.eventsRedeployTrigger.node_replacement": {
    message: "节点已替换",
    description:
      "zero_downtime_redeploy_started trigger: drain-guard rolled the service off a node being replaced",
  },
  "services.eventsRedeployTrigger.node_consolidation": {
    message: "自动扩缩容移除节点",
    description:
      "zero_downtime_redeploy_started trigger: drain-guard rolled the service off a node marked for Cluster Autoscaler scale-down",
  },
  "services.eventsTypePipelineMinutesExhausted": {
    message: "流水线分钟数已用尽",
    description:
      "Service activity type: a build refused because the workspace used its pipeline minutes",
  },
  "services.eventsTypeEdgeCacheEnabled": {
    message: "边缘缓存已启用",
    description: "Service activity type: edge caching turned on",
  },
  "services.eventsTypeEdgeCacheDisabled": {
    message: "边缘缓存已停用",
    description: "Service activity type: edge caching turned off",
  },
  "services.eventsTypeEdgeCachePurged": {
    message: "边缘缓存已清除",
    description: "Service activity type: edge cache purged",
  },
  "services.eventsTypeImagePullFailed": {
    message: "镜像拉取失败",
    description: "Service activity type: image pull failed",
  },
  "services.eventsTypeArtifactFetchFailed": {
    message: "产物拉取失败",
    description:
      "Service activity type: a build published by a build source could not be fetched",
  },
  "services.eventsTypeArtifactSourceChanged": {
    message: "构建源已更改",
    description:
      "Service activity type: the service's linked build source changed",
  },
  "services.eventsArtifactSourceChanged": {
    message: "构建源 {from} → {to}",
    description:
      "Detail line on artifact_source_changed when switching between two build sources",
  },
  "services.eventsArtifactSourceLinked": {
    message: "已关联构建源 {to}",
    description:
      "Detail line on artifact_source_changed when newly linked to a build source",
  },
  "services.eventsArtifactSourceUnlinked": {
    message: "已取消关联构建源 {from}",
    description:
      "Detail line on artifact_source_changed when detached from a build source",
  },
  "services.eventsBuildReference": {
    message: "构建 {id}",
    description:
      "Build identifier shown on an artifact_fetch_failed activity row",
  },
  "services.eventsTypeSuspended": {
    message: "已暂停",
    description: "Service activity type: service suspended",
  },
  "services.eventsTypeResumed": {
    message: "服务已恢复",
    description: "Service activity type: service resumed",
  },
  "services.eventsTypeRestarted": {
    message: "服务已重启",
    description: "Service activity type: service restarted",
  },
  "services.eventsTypeInstanceFailed": {
    message: "实例失败",
    description: "Service activity type: running instance became unhealthy",
  },
  "services.eventsTypeDiskUsageHigh": {
    message: "磁盘用量过高",
    description:
      "Service activity type: a service disk is over 80% full (service_disk_usage_high)",
  },
  "services.eventsTypeDiskUsageRecovered": {
    message: "磁盘用量已恢复",
    description:
      "Service activity type: a service disk dropped back below 80% (service_disk_usage_recovered)",
  },
  "services.eventsDiskUsage": {
    message: "磁盘 {disk}（{mountPath}）：已用 {usage}%（阈值 {threshold}%）",
    description: "Disk usage event detail line",
  },
  "services.eventsTypeHardwareFailure": {
    message: "硬件故障",
    description:
      "Service activity type: an instance was lost with the machine it ran on",
  },
  "services.eventsTypeServiceSuspended": {
    message: "服务已暂停",
    description: "Service activity type: suspension converged",
  },
  "services.eventsTypeServiceResumed": {
    message: "服务已恢复运行",
    description: "Service activity type: resume converged",
  },
  "services.eventsTypeServiceHibernated": {
    message: "服务已进入休眠",
    description:
      "Service activity type: free-tier idle auto-hibernation — deliberately worded apart from a user-driven suspension",
  },
  "services.eventsTypeServiceWoken": {
    message: "服务已被唤醒",
    description:
      "Service activity type: a sleeping free-tier service woke on an incoming request",
  },
  "services.eventsTypeServiceRecovered": {
    message: "服务已恢复健康",
    description: "Service activity type: unhealthy service recovered",
  },
  "services.eventsTypePlanChanged": {
    message: "实例类型已更改",
    description: "Service activity type: plan changed",
  },
  "services.eventsTypeInstanceCountChanged": {
    message: "实例数量已更改",
    description: "Service activity type: manual scale",
  },
  "services.eventsTypeAutoscalingChanged": {
    message: "自动伸缩已更新",
    description: "Service activity type: autoscaling configuration changed",
  },
  "services.eventsTypeAutoscalingStarted": {
    message: "自动伸缩已开始",
    description: "Service activity type: autoscaler began a replica change",
  },
  "services.eventsTypeAutoscalingEnded": {
    message: "自动伸缩已结束",
    description: "Service activity type: autoscaler replica change converged",
  },
  "services.eventsTypeBranchChanged": {
    message: "分支已更改",
    description: "Service activity type: tracked Git branch changed",
  },
  "services.eventsTypeCommitIgnored": {
    message: "提交已忽略",
    description: "Service activity type: matching Git push did not deploy",
  },
  "services.eventsTypeJobStarted": {
    message: "任务已开始",
    description: "Service activity type: one-off job started",
  },
  "services.eventsTypeJobCanceled": {
    message: "任务已取消",
    description: "Service activity type: one-off job canceled",
  },
  "services.eventsTypeJobRunEnded": {
    message: "任务已结束",
    description: "Service activity type: one-off job finished",
  },
  "services.eventsTypeBuildStarted": {
    message: "构建已开始",
    description: "Service activity type: image build started",
  },
  "services.eventsTypeBuildEnded": {
    message: "构建已结束",
    description: "Service activity type: image build finished",
  },
  "services.eventsTypePreDeployStarted": {
    message: "预部署已开始",
    description: "Service activity type: pre-deploy command started",
  },
  "services.eventsTypePreDeployEnded": {
    message: "预部署已结束",
    description: "Service activity type: pre-deploy command finished",
  },
  "services.eventsTypeInitialDeployHookStarted": {
    message: "首次部署钩子已开始",
    description: "Service activity type: initial deploy hook started",
  },
  "services.eventsTypeInitialDeployHookEnded": {
    message: "首次部署钩子已结束",
    description: "Service activity type: initial deploy hook finished",
  },
  "services.eventsTypeBranchDeleted": {
    message: "分支已删除",
    description: "Service activity type: tracked Git branch deleted",
  },
  "services.eventsTypeMaintenanceModeChanged": {
    message: "维护模式配置已更改",
    description: "Service activity type: maintenance mode setting changed",
  },
  "services.eventsTypeMaintenanceModeUriUpdated": {
    message: "维护模式 URI 已更新",
    description: "Service activity type: maintenance mode URI changed",
  },
  "services.eventsInstanceReference": {
    message: "实例 {id}",
    description: "服务事件中显示的实例标识符",
  },
  "services.eventsReplicaChange": {
    message: "实例数 {from} → {to}",
    description:
      "Instance count from/to summary: an autoscaling start/end's replicas or an instance_count_changed event's counts",
  },
  "services.eventsAutoscalingChange": {
    message: "自动伸缩 {from} → {to}",
    description:
      "autoscaling_config_changed detail line; from/to are services.eventsAutoscalingOff or services.eventsAutoscalingRange (w4/568)",
  },
  "services.eventsAutoscalingOff": {
    message: "关闭",
    description: "One side of an autoscaling change: autoscaling off (w4/568)",
  },
  "services.eventsAutoscalingRange": {
    message: "{min}–{max} 个实例",
    description:
      "One side of an autoscaling change: its minimum–maximum instances (w4/568)",
  },
  "services.eventsAutoscalingRangeCPU": {
    message: "{min}–{max} 个实例，CPU {cpu}%",
    description:
      "One side of an autoscaling change: its instance range and CPU target (w4/m335)",
  },
  "services.eventsAutoscalingRangeMemory": {
    message: "{min}–{max} 个实例，内存 {memory}%",
    description:
      "One side of an autoscaling change: its instance range and memory target (w4/m335)",
  },
  "services.eventsAutoscalingRangeCPUMemory": {
    message: "{min}–{max} 个实例，CPU {cpu}%，内存 {memory}%",
    description:
      "One side of an autoscaling change: its instance range and both targets (w4/m335)",
  },
  "services.eventsPlanChange": {
    message: "计算套餐 {from} → {to}",
    description:
      "plan_changed detail line, by the compute plans' names (w4/568, w6/m483)",
  },
  "services.eventsBranchChange": {
    message: "分支 {from} → {to}",
    description: "跟踪分支变化摘要",
  },
  "services.eventsAutoDeployDisabledReason.setting_change": {
    message: "已在设置中关闭",
    description:
      "auto_deploy_disabled reason: the auto-deploy setting was turned off (w4/m431)",
  },
  "services.eventsAutoDeployDisabledReason.rollback": {
    message: "已因回滚关闭，之后的推送不会替换它",
    description:
      "auto_deploy_disabled reason: a dashboard rollback turned auto-deploy off (w4/m431)",
  },
  "services.eventsAutoDeployDisabledReason.manual_deploy": {
    message: "已因部署指定提交关闭，之后的推送不会替换它",
    description:
      "auto_deploy_disabled reason: a deploy of a specific commit from the dashboard or a deploy hook turned auto-deploy off (w4/m431)",
  },
  "services.eventsBranchDeleted": {
    message: "已删除分支 {branch} — 自动部署已关闭",
    description: "已删除的跟踪分支摘要",
  },
  "services.eventsStatus.succeeded": {
    message: "成功",
    description: "Lifecycle-step outcome badge: succeeded",
  },
  "services.eventsStatus.failed": {
    message: "失败",
    description: "Lifecycle-step outcome badge: failed",
  },
  "services.eventsStatus.canceled": {
    message: "已取消",
    description: "Lifecycle-step outcome badge: canceled",
  },
  "services.eventsReason.superseded": {
    message: "较新的部署取代了此部署。",
    description: "部署/构建结束原因：被较新的部署取代",
  },
  "services.eventsReason.image_pull_backoff": {
    message: "运行时无法拉取配置的镜像。",
    description: "有限的公开镜像拉取失败原因",
  },
  "services.eventsReason.readiness_failed": {
    message: "运行中的实例未通过健康检查。",
    description:
      "有限的公开就绪失败原因；与设置页和 REST 一样称为健康检查（w4/m327）",
  },
  "services.eventsReason.root_directory": {
    message: "没有变更文件匹配服务的根目录。",
    description: "因根目录范围而忽略提交",
  },
  "services.eventsReason.build_filter": {
    message: "变更文件未通过服务的构建筛选器。",
    description: "因构建筛选器而忽略提交",
  },
  "services.eventsReason.skip_phrase": {
    message: "提交消息要求跳过此次部署。",
    description: "因 Render 跳过短语而忽略提交",
  },
  "services.eventsReason.non_zero_exit": {
    message: "运行以状态码 {exitCode} 退出。",
    description: "定时任务运行失败原因：容器以非零状态退出（w4/m114）",
  },
  "services.eventsReason.oom_killed": {
    message: "运行内存不足，已被终止。",
    description: "定时任务运行失败原因：容器因内存不足被终止（w4/m114）",
  },
  "services.eventsReason.instance.non_zero_exit": {
    message: "实例进程以状态码 {exitCode} 退出，已重新启动。",
    description:
      "Instance failed reason for a running service: its process crashed (w8/m158)",
  },
  "services.eventsReason.instance.oom_killed": {
    message: "实例内存不足（上限 {memory}），已重新启动。",
    description:
      "Instance failed reason for a running service: killed at its plan's memory limit (w8/m158)",
  },
  "services.eventsReason.instance.readiness_failed_result": {
    message: "运行中的实例未通过健康检查：{result}。",
    description:
      'Instance failed reason for a running service whose health check failed, naming what the check got back (w6/m634); {result} is Render\'s English message ("HTTP health check failed with status code 503"), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.instance.oom_killed_no_limit": {
    message: "实例内存不足，已重新启动。",
    description:
      "Instance failed reason for a running service: killed for memory, limit unknown (w8/m158)",
  },
  "services.eventsReason.build.oom_killed": {
    message: "构建内存不足（上限 {memory}）。",
    description:
      "Build ended reason: the build ran out of its memory limit, {memory} (w33/m590)",
  },
  "services.eventsReason.build.oom_killed_no_limit": {
    message: "构建内存不足。",
    description:
      "Build ended reason: the build ran out of memory, limit unknown (w33/m590)",
  },
  "services.eventsReason.instance.evicted": {
    message: "实例已被驱逐并替换。",
    description:
      "Instance failed reason for a running service: the kubelet evicted the instance and a replacement started, no reason recorded (w10/m780)",
  },
  "services.eventsReason.instance.evicted_reason": {
    message: "实例已被驱逐并替换。{result}",
    description:
      'Instance failed reason for a running service the kubelet evicted, naming why (w10/m780); {result} is Render\'s English evictionReason ("Size of ephemeral filesystem exceeded the limit of 1GB."), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.early_exit": {
    message: "实例进程已退出并重新启动。服务应当持续运行。",
    description:
      "Instance failed reason for a running service: its process ended with status 0 (w8/m158)",
  },
  "services.eventsReason.health_check_restart": {
    message: "实例持续未通过健康检查，已重新启动。",
    description:
      "Instance failed reason for a running service: the platform restarted an instance that had been serving because its health check kept failing (w5/m816)",
  },
  "services.eventsReason.instance.health_check_restart_result": {
    message: "实例持续未通过健康检查，已重新启动。最后结果：{result}。",
    description:
      'Instance failed reason for a running service restarted for its failing health check, naming what the check last got back (w5/m816); {result} is Render\'s English message ("HTTP health check failed with status code 500"), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.instance.health_check_restart_137": {
    message:
      "退出码 137 (SIGKILL)：因健康检查反复失败而重启时，实例未能正常关闭。",
    description:
      "How an instance restarted for its failing health check answered the restart when it exited with 137 (w5/m816): Render's own reading of exit code 137 on render.com/docs/troubleshooting-deploys",
  },
  "services.eventsReason.instance.health_check_restart_exit": {
    message: "重启时，其进程以状态 {exitCode} 退出。",
    description:
      "How an instance restarted for its failing health check answered the restart when it exited with a status other than 0 or 137 (w5/m816)",
  },
  "services.eventsReason.evicted": {
    message: "运行在完成前被从节点驱逐。",
    description: "定时任务运行失败原因：运行的 Pod 被驱逐（w4/m114）",
  },
  "services.eventsReason.timed_out": {
    message: "运行达到 12 小时上限，已被终止。",
    description: "定时任务运行失败原因：运行超出时限（w4/m114）",
  },
  "services.eventsReason.retries_exhausted": {
    message: "每次重试均失败。",
    description: "备份失败原因：所有重试均失败（w37/m1114）",
  },
  "services.eventsReason.job.non_zero_exit": {
    message: "任务以状态码 {exitCode} 退出。",
    description:
      "One-off job failure reason: the container exited non-zero (w38/m1052)",
  },
  "services.eventsReason.job.oom_killed": {
    message: "任务内存不足（上限 {memory}），已被终止。",
    description:
      "One-off job failure reason: killed at its container memory limit, {memory} (w38/m1052)",
  },
  "services.eventsReason.job.oom_killed_no_limit": {
    message: "任务内存不足，已被终止。",
    description:
      "One-off job failure reason: killed for memory, limit unknown (w38/m1052)",
  },
  "services.eventsReason.job.evicted": {
    message: "任务在完成前被从节点驱逐。",
    description:
      "One-off job failure reason: the job's pod was evicted, no reason recorded (w38/m1052)",
  },
  "services.eventsReason.job.evicted_reason": {
    message: "任务在完成前被从节点驱逐。{result}",
    description:
      "One-off job failure reason: the job's pod was evicted, naming why (w38/m1052); {result} is Render's English evictionReason (\"Size of ephemeral filesystem exceeded the limit of 1GB.\"), shown verbatim in every language as Render shows it",
  },
  "services.eventsReason.job.timed_out": {
    message: "任务达到 30 天上限，已被终止。",
    description:
      "One-off job failure reason: the job exceeded Render's 30-day deadline (w38/m1052)",
  },
  "services.eventsTypeCronRunStarted": {
    message: "定时任务已开始",
    description: "Service activity type: cron run started",
  },
  "services.eventsTypeCronRunFinished": {
    message: "定时任务已完成",
    description: "Service activity type: cron run finished",
  },
  "services.eventsTypeEnvVarsChanged": {
    message: "环境变量已更改",
    description: "Service activity type: environment variables changed",
  },
  "services.eventsTypeEnvironmentChanged": {
    message: "环境配置已更改",
    description:
      "Service activity type: environment variables and secret files changed",
  },
  "services.eventsTypeServiceMoved": {
    message: "服务已移动",
    description:
      "Service activity type: the service was reassigned between projects or environments (service_moved) — distinct from the env-var fact above",
  },
  "services.eventsProjectChange": {
    message: "项目 {from} → {to}",
    description:
      "service_moved detail line: previous and new project name (its id once it no longer exists), or the placement-none placeholder (w4/561)",
  },
  "services.eventsEnvironmentChange": {
    message: "环境 {from} → {to}",
    description:
      "service_moved detail line: previous and new environment name (its id once it no longer exists), or the placement-none placeholder (w4/561)",
  },
  "services.eventsPlacementNone": {
    message: "无",
    description:
      "Placeholder for an absent side of a service_moved event (assigned from / removed to nothing) or of a plan_changed event (no plan before)",
  },
  "services.eventsTypeEnvGroupLinked": {
    message: "已关联环境组",
    description: "Service activity type: environment group linked",
  },
  "services.eventsTypeEnvGroupUnlinked": {
    message: "已取消关联环境组",
    description: "Service activity type: environment group unlinked",
  },
  "services.eventsEnvGroupLinkedNamed": {
    message: "已关联环境组 {name}",
    description:
      "Service activity title for env_group_linked naming the group, by its name at the time (w4/563)",
  },
  "services.eventsEnvGroupUnlinkedNamed": {
    message: "已取消关联环境组 {name}",
    description:
      "Service activity title for env_group_unlinked naming the group, by its name at the time (w4/563)",
  },
  "services.eventsCustomDomainAddedNamed": {
    message: "已添加自定义域名 {name}",
    description:
      "Service activity title for custom_domain_added naming the domain's hostname (w4/m337)",
  },
  "services.eventsCustomDomainRemovedNamed": {
    message: "已移除自定义域名 {name}",
    description:
      "Service activity title for custom_domain_removed naming the domain's hostname (w4/m337)",
  },
  "services.eventsCustomDomainVerifiedNamed": {
    message: "自定义域名 {name} 已验证",
    description:
      "Service activity title for custom_domain_verified naming the domain's hostname (w4/m337)",
  },
  "services.eventsDisplayNameChange": {
    message: "名称 {from} → {to}",
    description:
      "display_name_changed detail line: the service's name before and after the rename (w4/m337)",
  },
  "services.eventsTypeAutoDeployChanged": {
    message: "自动部署已更新",
    description: "Service activity type: auto-deploy setting changed",
  },
  "services.eventsTypeIdleTimeoutChanged": {
    message: "空闲超时已更新",
    description: "Service activity type: idle timeout changed",
  },
  "services.eventsTypeDisplayNameChanged": {
    message: "显示名称已更改",
    description: "Service activity type: display name changed",
  },
  "services.eventsTypeCustomDomainAdded": {
    message: "已添加自定义域名",
    description: "Service activity type: custom domain added",
  },
  "services.eventsTypeCustomDomainRemoved": {
    message: "已移除自定义域名",
    description: "Service activity type: custom domain removed",
  },
  "services.eventsTypeCustomDomainVerified": {
    message: "自定义域名已验证",
    description: "Service activity type: custom domain verified",
  },
  "services.eventsTypeDiskCreated": {
    message: "已创建磁盘",
    description: "Service activity type: persistent disk created",
  },
  "services.eventsTypeDiskUpdated": {
    message: "已更新磁盘",
    description: "Service activity type: persistent disk updated",
  },
  "services.eventsTypeDiskDeleted": {
    message: "已删除磁盘",
    description: "Service activity type: persistent disk deleted",
  },
  "services.eventsTypeDiskSnapshotRestored": {
    message: "已从快照恢复磁盘",
    description:
      "Service activity type: persistent disk restored from a snapshot",
  },
  "services.eventsTypeNotificationsChanged": {
    message: "失败通知已更新",
    description: "Service activity type: failure notification setting changed",
  },
  "services.eventsTypeSubdomainPolicyChanged": {
    message: "平台子域名已更新",
    description: "Service activity type: platform subdomain policy changed",
  },
  "services.eventsTypeStaticSiteChanged": {
    message: "静态站点设置已更改",
    description: "Service activity type: static-site configuration changed",
  },
  "services.eventsFilterType.autoDeployEnabled": {
    message: "自动部署已启用",
    description: "Events filter option for the auto deploy enabled event type",
  },
  "services.eventsFilterType.autoDeployDisabled": {
    message: "自动部署已停用",
    description: "Events filter option for the auto deploy disabled event type",
  },
  "services.eventsFilterType.autoDeployChanged": {
    message: "自动部署已更新（旧版）",
    description: "Events filter option for the auto deploy changed event type",
  },
  "services.eventsFilterType.publishPathChanged": {
    message: "发布目录已更改",
    description: "Events filter option for the publish path changed event type",
  },
  "services.eventsFilterType.routesChanged": {
    message: "重定向和重写已更改",
    description: "Events filter option for the routes changed event type",
  },
  "services.eventsFilterType.headersChanged": {
    message: "响应头已更改",
    description: "Events filter option for the headers changed event type",
  },
  "services.eventsFilterType.rootDirectoryChanged": {
    message: "根目录已更改",
    description:
      "Events filter option for the root directory changed event type",
  },
  "services.eventsFilterType.dockerfilePathChanged": {
    message: "Dockerfile 路径已更改",
    description:
      "Events filter option for the dockerfile path changed event type",
  },
  "services.eventsFilterType.dockerContextChanged": {
    message: "Docker 构建上下文已更改",
    description:
      "Events filter option for the docker context changed event type (w8/m128)",
  },
  "services.eventsFilterType.buildFilterChanged": {
    message: "构建过滤器已更改",
    description: "Events filter option for the build filter changed event type",
  },
  "services.eventsFilterType.commandsChanged": {
    message: "命令已更改",
    description: "Events filter option for the commands changed event type",
  },
  "services.eventsFilterType.sourceChanged": {
    message: "代码来源已更改",
    description: "Events filter option for the source changed event type",
  },
  "services.eventsFilterType.preDeployCommandChanged": {
    message: "预部署命令已更改",
    description:
      "Events filter option for the pre deploy command changed event type",
  },
  "services.eventsFilterType.maxShutdownDelayChanged": {
    message: "最长关闭延迟已更改",
    description:
      "Events filter option for the max shutdown delay changed event type",
  },
  "services.eventsFilterType.deployHookRegenerated": {
    message: "部署钩子已重新生成",
    description:
      "Events filter option for the deploy hook regenerated event type",
  },
  "services.eventsTypeBuildSettingsChanged": {
    message: "构建和部署设置已更改",
    description: "Service activity type: build or deploy configuration changed",
  },
  "services.eventsTypePortChanged": {
    message: "端口已更改",
    description: "Service activity type: the service's listening port changed",
  },
  "services.eventsTypeServiceChanged": {
    message: "服务设置已更改",
    description: "Fallback service activity type",
  },
  "services.eventsManualDeploy": {
    message: "手动部署",
    description: "Button to trigger a new deploy",
  },
  "services.deployMenuLatestCommit": {
    message: "部署最新提交",
    description:
      "Manual Deploy dropdown item, repo-backed service: rebuild and redeploy from the branch's HEAD",
  },
  "services.deployMenuClearCache": {
    message: "清除构建缓存并部署",
    description:
      "Manual Deploy dropdown item (Render parity): rebuild without importing prior build-cache layers when registry caching is enabled; still exports a fresh cache for later deploys",
  },
  "services.deployMenuRestart": {
    message: "重启服务",
    description:
      "Manual Deploy dropdown item: restart on the commit or image that is running; never deploys newer commits",
  },
  "services.deployMenuSpecificCommit": {
    message: "部署指定提交",
    description:
      "Manual Deploy dropdown item, repo-backed service (Render parity): deploy a commit by SHA and turn auto-deploy off",
  },
  "services.deployCommitTitle": {
    message: "部署指定提交",
    description: "Title of the dialog that deploys a commit by SHA",
  },
  "services.deployCommitBody": {
    message: "将服务部署到任意分支上的指定提交。",
    description:
      "Body of the deploy-a-specific-commit dialog. Render's dashboard disables automatic deploys when a specific commit is deployed",
  },
  "services.deployCommitLabel": {
    message: "提交 SHA",
    description:
      "Label of the commit SHA input in the deploy-a-specific-commit dialog",
  },
  "services.deployCommitInvalid": {
    message: "请输入提交 SHA：7 到 40 位十六进制字符。",
    description: "Inline error when the entered commit SHA is malformed",
  },
  "services.deployCommitConfirm": {
    message: "部署提交",
    description: "Confirm button of the deploy-a-specific-commit dialog",
  },
  "services.deployCommitAutoDeployWarning": {
    message: "将为此服务关闭{autoDeploy}，以防意外部署。",
    description:
      "The dialog's warning while auto-deploy is on (Render's copy); {autoDeploy} is the bolded services.deployCommitAutoDeploy",
  },
  "services.deployCommitAutoDeploy": {
    message: "自动部署",
    description:
      "The setting's name, bolded inside services.deployCommitAutoDeployWarning",
  },
  "services.deployCommitSearchPlaceholder": {
    message: "输入提交 SHA...",
    description:
      "Placeholder of the deploy-a-specific-commit picker's search field (Render's copy)",
  },
  "services.deployCommitListLabel": {
    message: "选择提交",
    description: "Accessible name of the picker's list of commits",
  },
  "services.deployCommitColumnCommit": {
    message: "提交",
    description: "Column header of the picker's short commit SHA",
  },
  "services.deployCommitColumnMessage": {
    message: "提交信息",
    description: "Column header of the picker's commit message",
  },
  "services.deployCommitLoadError": {
    message: "无法加载最新提交。",
    description:
      "The picker could not read the branch's latest commits; a Retry button follows",
  },
  "services.deployCommitEmpty": {
    message: "{branch} 上还没有提交。",
    description:
      "The branch has no commits; {branch} is the branch name, set as code",
  },
  "services.deployCommitLookupError": {
    message: "无法查找 {ref}。",
    description:
      "Looking up a typed SHA or ref failed; {ref} is the typed text, set as code; a Retry button follows",
  },
  "services.deployCommitNoMatch": {
    message: "没有与 {ref} 匹配的提交。",
    description:
      "The repository has no commit for the typed SHA or ref; {ref} is set as code",
  },
  "services.deployCommitNotACommit": {
    message: "该链接不是提交。请粘贴提交 URL。",
    description: "The pasted link is not a commit URL",
  },
  "services.deployCommitNoRecentMatch": {
    message:
      "{branch} 上没有与“{text}”匹配的最近提交。搜索 SHA 以查找更早的提交。",
    description:
      "No listed commit matches the typed words; {branch} is set as code, {text} is the typed text",
  },
  "services.deployCommitLookingUp": {
    message: "正在查找 {ref}",
    description: "Screen-reader status while a typed SHA or ref is looked up",
  },
  "services.deployCommitMatches_other": {
    message: "{count} 个匹配的提交",
    description:
      "Screen-reader status: how many listed commits match the search (other)",
  },
  "services.deployCommitRetry": {
    message: "重试",
    description: "Button that reads the commits again after a failure",
  },
  "services.deployCommitResetSearch": {
    message: "重置搜索",
    description: "Button that clears the picker's search",
  },
  "services.restartServiceSuccess": {
    message: "已在当前运行的版本上开始重启。",
    description: "Toast after the header's Restart service is accepted",
  },
  "services.restartServiceError": {
    message: "无法重启服务。",
    description:
      "Toast when the header's Restart service fails and the server gave no reason",
  },
  "services.eventsCancelDeploy": {
    message: "取消",
    description: "Button to cancel an in-progress deploy",
  },
  "services.eventsCancelConfirmTitle": {
    message: "取消此次部署？",
    description: "Cancel deploy confirm dialog title",
  },
  "services.eventsCancelConfirmBody": {
    message:
      "正在进行的部署将被停止。如果之前有部署成功，它将继续运行；否则将没有任何版本在提供服务。已保存的更改会继续保留，并在下次部署时发布。",
    description:
      "Cancel deploy confirm dialog body when it is unknown whether an earlier deploy is live, so both outcomes are stated (w4/334)",
  },
  "services.eventsCancelConfirmBodyFirstDeploy": {
    message:
      "正在进行的部署将被停止。这是该服务的首次部署，尚无任何版本上线——取消后服务将没有任何内容在运行。",
    description:
      "Cancel deploy confirm dialog body — the service's first deploy, nothing is serving yet (w4/103)",
  },
  "services.eventsRollback": {
    message: "回滚",
    description: "Button to roll back to a specific deploy",
  },
  "services.eventsRollbackAria": {
    message: "回滚到 {target}",
    description:
      "Accessible name of a deploy row's Rollback control, naming the deploy it restores (w4/m141)",
  },
  "services.eventsCancelDeployAria": {
    message: "取消部署 {target}",
    description:
      "Accessible name of a deploy row's Cancel control, naming the deploy (w4/m141)",
  },
  "services.eventsDebug": {
    message: "调试",
    description:
      "Dropdown trigger on an Instance failed event row opening Logs, Metrics and SSH for that instance (w3/162)",
  },
  "services.eventsDebugAria": {
    message: "调试实例 {instance}",
    description:
      "Accessible name of an Instance failed row's Debug dropdown trigger, naming the instance (w3/162)",
  },
  "services.eventsDebugSsh": {
    message: "SSH",
    description:
      "SSH shell menu item inside an Instance failed event's Debug dropdown (w3/162)",
  },
  "services.eventsConfirmProceed": {
    message: "继续",
    description: "Confirm dialog proceed button",
  },
  "services.eventsConfirmCancel": {
    message: "返回",
    description: "Confirm dialog cancel button",
  },
  "services.triggerDeploySuccess": {
    message: "部署已触发。",
    description: "Toast after triggerDeploy succeeds",
  },
  "services.triggerDeployError": {
    message: "无法触发部署。",
    description: "Toast after triggerDeploy fails",
  },
  "services.cancelDeploySuccess": {
    message: "部署已取消。",
    description: "Toast after cancelDeploy succeeds",
  },
  "services.cancelDeployError": {
    message: "无法取消部署。",
    description: "Toast after cancelDeploy fails",
  },
  "services.rollbackSuccess": {
    message: "回滚已触发。",
    description: "Toast after rollbackService succeeds",
  },
  "services.rollbackError": {
    message: "无法回滚。",
    description: "Toast after rollbackService fails",
  },
  "services.eventsStatusLive": {
    message: "运行中",
    description: "Deploy status: live",
  },
  "services.eventsStatusInProgress": {
    message: "进行中",
    description: "Deploy status: update_in_progress",
  },
  "services.eventsStatusFailed": {
    message: "失败",
    description: "Deploy status: update_failed",
  },
  "services.eventsStatusCanceled": {
    message: "已取消",
    description: "Deploy status: canceled",
  },
  "services.eventsPreDeployRunning": {
    message: "预部署命令运行中",
    description: "Deploy row: the pre-deploy step is in progress",
  },
  "services.eventsPreDeploySucceeded": {
    message: "预部署命令成功",
    description: "Deploy row: the pre-deploy step passed",
  },
  "services.eventsPreDeployCanceled": {
    message: "预部署命令已取消",
    description:
      "Deploy row: the deploy ended (superseded or canceled) while its pre-deploy step was still running",
  },
  "services.eventsPreDeployFailed": {
    message: "预部署命令失败",
    description:
      "Deploy row: the pre-deploy step failed (distinct from a health-check failure)",
  },
  "services.eventsRolledBackFrom": {
    message: "从 {target} 回滚",
    description: "Deploy row: provenance note when trigger=rollback",
  },
  "services.capLimitTitle": {
    message: "已达到服务上限",
    description:
      "Alert title when the workspace's service creation cap is hit (w7/m9)",
  },
  "services.capLimitUpgrade": {
    message: "升级套餐",
    description: "Upgrade CTA button inside the cap-limit Alert (w7/m9)",
  },
  "services.freeInstanceHoursExhausted": {
    message: "你已达到本月的免费实例用量上限。请选择付费计算套餐以继续。",
    description:
      "Create page's form-level error, and the plan review's error on a move to Free, when the workspace's Free instance hours for the month are spent (FREE_INSTANCE_HOURS_EXHAUSTED), Render's own sentence (w4/m725)",
  },
  "services.networkingTitle": {
    message: "网络",
    description: "Settings Networking card title (w7/m32)",
  },
  "services.networkingDescription": {
    message: "将入站 HTTP 流量限制为这些源 CIDR。",
    description: "Settings Networking card description (w7/m32)",
  },
  "services.networkingScalePlanOnly": {
    message:
      "Web 服务和静态站点的入站 IP 规则需要 Scale 或更高套餐。已设置的规则继续生效，可以替换为允许全部的规则。",
    description:
      "Hint replacing the editable IP rules below the Scale plan (w8/m137)",
  },
  "services.networkingClearAll": {
    message: "允许所有流量",
    description:
      "Button replacing every inbound IP rule with the allow-all rule below the Scale plan (w8/m137, w8/m157)",
  },
  "services.networkingHint": {
    message:
      "输入 CIDR（例如 203.0.113.0/24）并点击添加。没有任何规则时，所有入站流量都会被拦截；规则 0.0.0.0/0 允许所有源 IP。",
    description: "Hint below the CIDR list in the Networking card (w7/m32)",
  },
  "services.networkingOpen": {
    message: "向所有源 IP 开放",
    description:
      "Shown below the Scale plan when the service has only the allow-all rule (Render default, w7/m32, w8/m157)",
  },
  "services.networkingBlocked": {
    message:
      "没有规则：此服务的所有入站流量都会被拦截。添加 0.0.0.0/0 可允许所有源 IP。",
    description:
      "Warning shown when a service's inbound IP rule list is empty, saved or about to be saved (w8/m157)",
  },
  "services.networkingAdd": {
    message: "添加允许列表条目",
    description: "Button to add a CIDR to the draft list (w7/m32)",
  },
  "services.networkingEntryDescription": {
    message: "描述（可选）",
    description: "Placeholder for a service allowlist entry description",
  },
  "services.networkingCIDR": {
    message: "新 CIDR 网段",
    description: "Accessible label for the add-row CIDR input",
  },
  "services.networkingCIDRRule": {
    message: "规则 {number} 的 CIDR 网段",
    description: "Accessible label for an existing allowlist CIDR row",
  },
  "services.networkingDescriptionLabel": {
    message: "新规则描述",
    description: "Accessible label for the add-row description input",
  },
  "services.networkingDescriptionRule": {
    message: "规则 {number} 的描述",
    description: "Accessible label for an existing allowlist description row",
  },
  "services.networkingInvalid": {
    message: "请输入有效的 IPv4 或 IPv6 CIDR。",
    description: "Validation error for an invalid service allowlist CIDR",
  },
  "services.networkingSave": {
    message: "保存允许列表",
    description: "Button to persist the CIDR list (w7/m32)",
  },
  "services.networkingRemove": {
    message: "移除 {cidr}",
    description:
      "Accessible label on the trash icon next to a CIDR tag (w7/m32)",
  },
  "services.networkingMoveUp": {
    message: "上移 {cidr}",
    description: "Accessible label to move an allowlist entry earlier",
  },
  "services.networkingMoveDown": {
    message: "下移 {cidr}",
    description: "Accessible label to move an allowlist entry later",
  },
  "services.networkingSaved": {
    message: "IP 允许列表已更新",
    description: "Toast on successful setServiceIpAllowList mutation (w7/m32)",
  },
  "services.networkingError": {
    message: "更新 IP 允许列表失败，请重试。",
    description: "Toast on failed setServiceIpAllowList mutation (w7/m32)",
  },
  "services.outboundIpsTitle": {
    message: "出站 IP 地址",
    description:
      "Title of the Connect menu's Outbound section, Render's Connect → Outbound tab (w4/m711)",
  },
  "services.outboundIpsLead": {
    message: "你的服务发往公网的网络请求将来自以下 IP 地址或地址段之一。",
    description:
      "First line of the Connect menu's Outbound section, Render's words (w4/m711)",
  },
  "services.outboundIpsDescription": {
    message:
      "此服务的共享出站地址。它们是租户节点池当前的公网 IP，会随自动扩缩容增减节点而变化。",
    description:
      "Second line of the Connect menu's Outbound section: where bex's shared egress addresses come from (w8/010, w4/m711)",
  },
  "services.outboundIpsCopy": {
    message: "复制出站 IP 地址",
    description:
      "Accessible label on the copy button for the whole outbound IP list in the Connect menu (w4/m711)",
  },
  "services.outboundIpsCopied": {
    message: "已复制",
    description: "Toast after copying the outbound IP addresses (w8/010)",
  },
  "services.outboundIpsCopyError": {
    message: "无法复制",
    description:
      "Toast when clipboard write fails for the outbound IP addresses (w8/010)",
  },
  "services.environmentPageDescription": {
    message: "此服务运行时读取的全部内容。在你显示之前，值一直保持隐藏。",
    description: "Service Environment page introduction",
  },
  "services.environmentEdit": {
    message: "编辑",
    description: "Enter the coherent service environment draft",
  },
  "services.environmentMaskedValue": {
    message: "已遮蔽的机密值",
    description: "Accessible label for an unrevealed secret",
  },
  "services.environmentUnchangedMasked": {
    message: "未更改（已遮蔽）",
    description: "Placeholder for an opaque unchanged draft value",
  },
  "services.environmentDuplicateKey": {
    message: "不允许重复的键“{key}”。",
    description:
      "Draft validation for a variable key or secret file name another row repeats, in Render's words (w4/771); {key} is the repeated name",
  },
  "services.environmentNameRequired": {
    message: "必填",
    description:
      "Draft validation for a blank variable key or secret file name, in Render's words (w4/771)",
  },
  "services.environmentValueRequired": {
    message: "请为此新变量输入值。",
    description: "Draft validation for a new variable without a value",
  },
  "services.environmentValueNul": {
    message: "值不能包含 NUL 字节",
    description:
      "Draft validation under an environment variable value with a NUL byte, in Render's words (w21/047, w4/m739)",
  },
  "services.environmentValueWhitespace": {
    message: "值不能只包含空白字符",
    description:
      "Draft validation under an environment variable value of only whitespace, in Render's words (w4/m739)",
  },
  "services.environmentValueTooLarge": {
    message:
      "单个 KEY=value 条目最多 131,071 字节，超过后进程无法启动。大内容请使用机密文件。",
    description:
      "Draft validation under an environment variable whose KEY=value entry is over the process limit; the server counts UTF-8 bytes, so a Chinese character is 3 (w21/047)",
  },
  "services.environmentPortInvalid": {
    message:
      "PORT 必须是 1 到 65535 之间的整数，且不能是平台保留的 18012、18013 或 19099。",
    description:
      "Draft validation under a PORT environment variable the operator would ignore (w21/047)",
  },
  "services.environmentLimit": {
    message: "每个服务或环境组最多 500 个环境变量，总大小不超过 512 KiB。",
    description:
      "Draft validation when the environment variables would exceed bex-api's per-service quota",
  },
  "services.environmentStagedDelete": {
    message: "将被移除",
    description: "Badge on a staged environment deletion",
  },
  "services.environmentUndo": {
    message: "撤销",
    description: "Undo a staged environment deletion",
  },
  "services.environmentUnsavedTitle": {
    message: "未保存的更改",
    description: "Combined draft save bar heading",
  },
  "services.environmentRestoredTitle": {
    message: "已恢复未保存的更改",
    description:
      "Heading of the banner shown when an unsaved env draft is recovered in this tab, after a reload or a session-expiry sign-in (w3/m80)",
  },
  "services.environmentRestoredBody": {
    message: "已恢复未保存的环境更改。请检查后保存或放弃。",
    description:
      "Body of the restored-draft banner. Names no cause: an ordinary reload restores the draft as a sign-in does (w4/337)",
  },
  "services.environmentRestoredDiscard": {
    message: "放弃已恢复的更改",
    description: "Button that throws away a recovered env draft",
  },
  "services.environmentUnsavedVariables_other": {
    message: "已更改 {count} 个变量",
    description:
      "Draft variable-operation count, composed with the file count at the call site",
  },
  "services.environmentUnsavedFiles_other": {
    message: "已更改 {count} 个文件",
    description:
      "Draft file-operation count, composed with the variable count at the call site",
  },
  "services.environmentSaveOptions": {
    message: "环境保存选项",
    description: "Accessible label for the split save menu",
  },
  "services.environmentSaveOnly": {
    message: "仅保存",
    description: "Persist and project without rolling the service",
  },
  "services.environmentSaveDeploy": {
    message: "保存并部署",
    description: "Persist and roll the current image once",
  },
  "services.environmentSaveRebuild": {
    message: "保存、重新构建并部署",
    description: "Persist then start one source build and deploy",
  },
  "services.environmentSave": {
    message: "保存",
    description:
      "The one save button of a suspended service's Environment, which saves without deploying (Render's plain Save, w1/m700)",
  },
  "services.environmentSaveBuild": {
    message: "保存并重新构建",
    description:
      "Build source Environment save choice: persist, then start one build of the build source (Render's Save and rebuild, w1/m700)",
  },
  "services.environmentSaveRebuildApply": {
    message: "保存、重新构建并在下次运行时应用",
    description:
      "Cron job Environment save choice: persist, rebuild from source, and use the new values from the next run (w1/m700)",
  },
  "services.environmentSaveApply": {
    message: "保存并在下次运行时应用",
    description:
      "Cron job Environment save choice: persist and use the new values from the next run, without a source build (w1/m700)",
  },
  "services.envVarsUpdatedService": {
    message: "已更新此服务的环境变量。",
    description:
      "Toast after an Environment save that changed the variables of a service whose type is unknown, Render's fallback; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedWebService": {
    message: "已更新此 Web 服务的环境变量。",
    description:
      "Toast after an Environment save that changed the variables of a web service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedPrivateService": {
    message: "已更新此私有服务的环境变量。",
    description:
      "Toast after an Environment save that changed the variables of a private service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedBackgroundWorker": {
    message: "已更新此后台工作进程的环境变量。",
    description:
      "Toast after an Environment save that changed the variables of a background worker, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedCronJob": {
    message: "已更新此定时任务的环境变量。",
    description:
      "Toast after an Environment save that changed the variables of a cron job, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedStaticSite": {
    message: "已更新此静态站点的环境变量。",
    description:
      "Toast after an Environment save that changed the variables of a static site, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedBuildSource": {
    message: "已更新此构建源的环境变量。",
    description:
      "Toast after an Environment save that changed the variables of a build source, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedEnvGroup": {
    message: "已更新此环境组的环境变量。",
    description:
      "Toast after an environment group's save that changed its variables, Render's; a second line says what the save started or why it could not (w4/801)",
  },
  "services.secretFilesUpdatedService": {
    message: "已更新此服务的机密文件。",
    description:
      "Toast after an Environment save that changed only the secret files of a service whose type is unknown, Render's fallback; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedWebService": {
    message: "已更新此 Web 服务的机密文件。",
    description:
      "Toast after an Environment save that changed only the secret files of a web service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedPrivateService": {
    message: "已更新此私有服务的机密文件。",
    description:
      "Toast after an Environment save that changed only the secret files of a private service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedBackgroundWorker": {
    message: "已更新此后台工作进程的机密文件。",
    description:
      "Toast after an Environment save that changed only the secret files of a background worker, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedCronJob": {
    message: "已更新此定时任务的机密文件。",
    description:
      "Toast after an Environment save that changed only the secret files of a cron job, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedStaticSite": {
    message: "已更新此静态站点的机密文件。",
    description:
      "Toast after an Environment save that changed only the secret files of a static site, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedBuildSource": {
    message: "已更新此构建源的机密文件。",
    description:
      "Toast after an Environment save that changed only the secret files of a build source, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedEnvGroup": {
    message: "已更新此环境组的机密文件。",
    description:
      "Toast after an environment group's save that changed only its secret files, Render's; a second line says what the save started or why it could not (w4/801)",
  },
  "services.environmentSavedRefreshFailed": {
    message: "环境已保存，但页面刷新失败。请重新加载以查看最新值和部署状态。",
    description:
      "A committed environment patch must not be retried because a follow-up read failed",
  },
  "services.envVarsSaveError": {
    message: "无法保存环境变量。草稿仍保留。",
    description: "Variables card save failure",
  },
  "services.secretFilesSaveError": {
    message: "无法保存机密文件。草稿仍保留。",
    description: "Secret Files card save failure",
  },
  "services.environmentDraftStale": {
    message:
      "此环境组在你开始编辑后可能已被更改，因此草稿未保存。请复制需要保留的内容，放弃草稿后重新编辑，以基于最新版本修改。",
    description:
      "Refusal when a group draft's base revision is no longer current (ENV_GROUP_REVISION_CONFLICT) or predates revision tracking (w4/m161)",
  },
  "services.environmentDiscardTitle": {
    message: "放弃环境更改？",
    description: "Dirty navigation guard title",
  },
  "services.environmentDiscardBody": {
    message: "这些更改尚未保存，离开后将丢失。",
    description: "Dirty navigation guard explanation",
  },
  "services.environmentKeepEditing": {
    message: "继续编辑",
    description: "Cancel dirty navigation",
  },
  "services.environmentDiscard": {
    message: "放弃并离开",
    description: "Confirm dirty navigation",
  },
  "services.envReveal": {
    message: "显示",
    description: "Reveal one masked environment value",
  },
  "services.envRevealOne": {
    message: "显示 {name}",
    description:
      "aria-label of the per-row Reveal button for one env var or secret file; starts with the visible text (w4/499)",
  },
  "services.envHideOne": {
    message: "隐藏 {name}",
    description:
      "aria-label of the per-row Hide button for one env var or secret file; starts with the visible text (w4/499)",
  },
  "services.envHide": {
    message: "隐藏",
    description: "Mask one revealed environment value",
  },
  "services.envCopy": {
    message: "复制环境变量",
    description: "Copy the complete dotenv export",
  },
  "services.envDownload": {
    message: "下载 .env",
    description: "Download the complete dotenv export",
  },
  "services.envCreateEnvGroup": {
    message: "创建环境组",
    description:
      "Export menu item: open New Environment Group filled with this service's variables, as Render's does (w4/m739)",
  },
  "services.envCopySuccess": {
    message: "环境已复制",
    description: "Toast after the complete dotenv export is copied",
  },
  "services.envCopyOne": {
    message: "复制 {name}",
    description:
      "aria-label of the per-row copy button for one env var or secret file — distinct from the bulk envCopy dotenv export",
  },
  "services.envCopyOneSuccess": {
    message: "{name} 已复制",
    description:
      "Toast after one env var value or secret file's contents is copied — distinct from the bulk envCopySuccess",
  },
  "services.envCopyOneError": {
    message: "无法复制到剪贴板",
    description: "Toast when the clipboard refuses one copied value",
  },
  "services.envGenerateOne": {
    message: "生成 {name}",
    description: "aria-label of one row's Generate button",
  },
  "services.envAddVariable": {
    message: "添加变量",
    description: "Add one blank draft variable",
  },
  "services.envAddGenerated": {
    message: "生成机密",
    description: "Add one previewable generated secret",
  },
  "services.envImport": {
    message: "从 .env 导入",
    description: "Open the dotenv import dialog",
  },
  "services.envAddDatastoreUrl": {
    message: "数据存储 URL",
    description:
      "Add variable menu item that opens Render's datastore picker, which adds a Postgres or Key Value URL as a variable (Render's \"Datastore URL\", w4/m1190)",
  },
  "services.envDatastoreBack": {
    message: "返回",
    description:
      "Accessible name of the datastore picker's back button, which returns to the Add variable menu (w4/m1190)",
  },
  "services.envDatastoreSelect": {
    message: "选择数据存储",
    description:
      "Heading of the Add variable › Datastore URL picker (Render's words, w4/m1190)",
  },
  "services.envDatastoreSearchLabel": {
    message: "搜索数据存储",
    description:
      "Accessible name of the datastore picker's search field (Render's label, w4/m1190)",
  },
  "services.envDatastoreSearchPlaceholder": {
    message: "搜索",
    description:
      "Placeholder of the datastore picker's search field (w4/m1190)",
  },
  "services.envDatastoreSearching": {
    message: "正在搜索数据存储...",
    description:
      "Datastore picker while the workspace's Postgres and Key Value lists load (Render's words, w4/m1190)",
  },
  "services.envDatastoreSameDataCenter": {
    message: "同一数据中心（内部 URL）",
    description:
      "Datastore picker group: datastores in the service's data center, which add their Internal URL. Render's \"Same region (internal URL)\", naming the data center as bex's dashboard does where Render's names a region (ADR128, w4/m1190)",
  },
  "services.envDatastoreOtherDataCenter": {
    message: "其他数据中心（外部 URL）",
    description:
      'Datastore picker group: datastores in another data center, which add their External URL. Render\'s "Cross-region (external URL)" (ADR128, w4/m1190)',
  },
  "services.envDatastoreNoResults": {
    message: "没有与“{query}”匹配的结果",
    description:
      "Datastore picker empty state heading when a search matches nothing; {query} is the search text (Render's words, w4/m1190)",
  },
  "services.envDatastoreMightBe": {
    message: "你的数据存储可能：",
    description:
      "Datastore picker empty state: lead-in to the reasons a datastore is not listed (Render's words, w4/m1190)",
  },
  "services.envDatastoreSuspended": {
    message: "已暂停",
    description:
      "Datastore picker empty state reason: the datastore is suspended (w4/m1190)",
  },
  "services.envDatastoreRestricted": {
    message: "位于{isolated}和/或{protected}环境中",
    description:
      "Datastore picker empty state reason (Render's words, w4/m1190); {isolated} is envDatastoreIsolated and {protected} envDatastoreProtected, each linked to the projects and environments docs",
  },
  "services.envDatastoreIsolated": {
    message: "隔离",
    description:
      "Linked word in envDatastoreRestricted: an environment that blocks cross-environment traffic (w4/m1190)",
  },
  "services.envDatastoreProtected": {
    message: "受保护",
    description:
      "Linked word in envDatastoreRestricted: a protected environment, whose datastores only an Admin may read (w4/m1190)",
  },
  "services.envDatastoreUngrouped": {
    message: "未分组的服务",
    description:
      "Datastore picker row: the datastore is in no project or environment (Render's words, w4/m1190)",
  },
  "services.envDatastoreUrlError": {
    message: "无法读取此数据存储的 URL，因此已添加该变量但没有值。",
    description:
      "Toast when reading a chosen datastore's connection URL failed: its variable is added without a value, as Render's editor adds it (w4/m1190)",
  },
  "services.envExternalUrlWarning": {
    message: "此变量引用了外部 URL。外部 URL 只应在{link}中使用。",
    description:
      "Warning under an Environment Variables row whose value holds a bex Postgres or Key Value External URL in the service's own region, Render's sentence with bex for Render (w1/m699); {link} is envExternalUrlOutside, linked to the datastore docs' external connections section",
  },
  "services.envExternalUrlOutside": {
    message: "bex 之外的服务",
    description:
      "The linked words in envExternalUrlWarning (Render links these two words); in other languages, whatever phrase reads naturally as the link",
  },
  "services.envUseInternalUrl": {
    message: "使用内部 URL",
    description:
      "Button beside the External URL warning: opens Review fix, which offers the datastore's Internal URL (w1/m699)",
  },
  "services.envReviewFixTitle": {
    message: "检查修复",
    description:
      "Title of the dialog showing a variable's current value over the Internal URL that would replace it (w1/m699)",
  },
  "services.envReviewFixUpdate": {
    message: "更新",
    description:
      "Review fix dialog's confirm button: puts the Internal URL in the draft; the editor's Save writes it",
  },
  "services.oidcRecommendationTitle": {
    message: "使用 OIDC 实现更安全的身份验证",
    description:
      "Title of the Managed OIDC recommendation under an Environment card holding long-lived OpenAI, Anthropic, AWS or Google Cloud credentials, Render's words (w1/m701)",
  },
  "services.oidcRecommendationBodyApiKeys": {
    message:
      "你正在使用长期有效的 {providers} API 密钥。为了更安全，建议你改用 bex 托管的 OIDC，使用会自动轮换的短期凭据。",
    description:
      "The recommendation's text when every provider found is OpenAI or Anthropic (Render says \"API keys\" then); {providers} is the providers' names joined in the viewer's language, e.g. \"OpenAI and Anthropic\"; Render's sentence with bex for Render (w1/m701)",
  },
  "services.oidcRecommendationBodyKeys": {
    message:
      "你正在使用长期有效的 {providers} 密钥。为了更安全，建议你改用 bex 托管的 OIDC，使用会自动轮换的短期凭据。",
    description:
      "The recommendation's text when an AWS or Google Cloud credential is among those found (Render says \"keys\" then); {providers} is the providers' names joined in the viewer's language, e.g. \"AWS, Google Cloud, and OpenAI\"; Render's sentence with bex for Render (w1/m701)",
  },
  "services.oidcRecommendationSetUp": {
    message: "设置 OIDC",
    description:
      "The recommendation's link to bex's Managed OIDC setup page when one provider is found (w1/m701)",
  },
  "services.oidcRecommendationSetUpProvider": {
    message: "设置 {provider}",
    description:
      "One link per provider to its section of bex's Managed OIDC setup page when several are found; {provider} is the provider's name, e.g. AWS (w1/m701)",
  },
  "services.oidcRecommendationDismiss": {
    message: "关闭",
    description:
      "Accessible name of the button that dismisses the OIDC recommendation for the providers it names, in this browser (w1/m701)",
  },
  "services.envImportTitle": {
    message: "从 .env 添加",
    description: "Dotenv import dialog title, Render's (w4/771)",
  },
  "services.envImportDescription": {
    message: "粘贴 .env 内容，一次添加多个环境变量。正确的语法请参阅{docs}。",
    description:
      "Dotenv import dialog explanation, Render's sentence (w4/771); {docs} is the envImportDocsLink link to the environment variables docs",
  },
  "services.envImportDocsLink": {
    message: "文档",
    description:
      "Dotenv import dialog: the link text of envImportDescription's {docs}, opening the environment variables docs (w4/771)",
  },
  "services.envImportTextLabel": {
    message: "Dotenv 内容",
    description: "Accessible label for the dotenv import textarea",
  },
  "services.envImportPlaceholder": {
    message: "KEY_1=VALUE_1\nKEY_2=VALUE_2\nKEY_3=VALUE_3",
    description: "Dotenv import textarea placeholder, Render's (w4/771)",
  },
  "services.envImportChooseFile": {
    message: "选择文件",
    description: "Dotenv file picker button",
  },
  "services.envImportAdd": {
    message: "添加变量",
    description: "Stage parsed dotenv variables",
  },
  "services.envImportReading": {
    message: "正在读取文件…",
    description:
      "Status while a chosen dotenv file is being read; Add waits for it",
  },
  "services.envImportFileError": {
    message: "请选择不超过 1 MiB 的可读文本文件。",
    description: "Dotenv file read or size error",
  },
  "services.envImportInvalid": {
    message: "无效的 .env 文件",
    description:
      "Dotenv import error: no line of the text is an assignment, in Render's words (w4/m739)",
  },
  "services.secretFileUpload": {
    message: "上传文件",
    description: "Stage multiple local text files",
  },
  "services.secretFileUnreadContent": {
    message:
      "此文件超过 10 MiB，因此未读取其内容。请删除它，或在此处替换其内容。",
    description:
      "Secret-file contents dialog: an uploaded file over the 10 MiB read guard was added unread (w4/804)",
  },
  "services.secretFileContentRequired": {
    message: "请为此新文件添加内容。",
    description: "Draft validation for missing new-file content",
  },
  "services.secretFileLimit": {
    message:
      "每个服务或环境组最多 500 个秘密文件，所有文件内容合计不超过 1 MiB。",
    description:
      "Draft validation when the secret files would exceed bex-api's per-service quota: 500 files, 1 MiB of contents (names not counted), Render's 1 MB (w4/m363)",
  },
  "services.secretFileViewContent": {
    message: "查看内容",
    description: "Reveal or inspect secret-file contents in a dialog",
  },
  "services.secretFileViewContentOne": {
    message: "查看 {name} 的内容",
    description:
      "Accessible name for View contents once the file has a name (m101/t013)",
  },
  "services.secretFileViewSecretFile": {
    message: "查看机密文件",
    description:
      "Read-only linked environment group row button to open a secret file's contents (Render's View secret file)",
  },
  "services.secretFileViewSecretFileOne": {
    message: "查看机密文件 {name}",
    description:
      "Accessible name for View secret file naming the file (starts with the visible label)",
  },
  "services.secretFileEditContent": {
    message: "编辑内容",
    description: "Edit staged secret-file contents in a dialog",
  },
  "services.secretFileEditContentOne": {
    message: "编辑 {name} 的内容",
    description:
      "Accessible name for Edit contents once the file has a name (m101/t013)",
  },
  "services.secretFileContentDialogTitle": {
    message: "{name} 的内容",
    description: "Secret-file content dialog title",
  },
  "services.secretFileContentDialogDescription": {
    message: "下次部署后，此文件将以只读方式挂载到 /etc/secrets。",
    description: "Secret-file content dialog explanation",
  },
  "services.secretFileContentDialogDescriptionDocker": {
    message:
      "下次部署后，此文件将以只读方式挂载到 /etc/secrets。Docker 构建还会在构建上下文根目录中找到它：将其列入 .dockerignore 可避免写入镜像。",
    description:
      "Secret-file content dialog explanation for a Docker-runtime service: the build context also receives the file, as on Render (w8/253)",
  },
  "services.secretFileLoadingContent": {
    message: "正在加载内容…",
    description: "Secret-file content reveal progress",
  },
  "services.secretFileContentDone": {
    message: "完成",
    description: "Close and stage secret-file content edits",
  },
  "services.secretFileUntitled": {
    message: "未命名文件",
    description: "Fallback title for a new unnamed secret file",
  },
  "services.secretFileDelete": {
    message: "删除机密文件",
    description: "Accessible label for a staged secret-file deletion",
  },
  "services.secretFileDeleteOne": {
    message: "删除机密文件 {name}",
    description:
      "Accessible name for Delete secret file once the file has a name (m101/t013)",
  },
  "services.envGroupsLinkedTitle": {
    message: "已关联的环境组",
    description: "Service-side environment group card title",
  },
  "services.envGroupsLinkedCount": {
    message: "已关联（{count}）",
    description: "Count of groups linked to this service",
  },
  "services.envGroupsAvailableCount": {
    message: "可关联（{count}）",
    description: "Count of groups available to link",
  },
  "services.envGroupsNoneLinked": {
    message: "此服务尚未关联环境组。",
    description: "Service group empty linked state",
  },
  "services.envGroupsAvailableTitle": {
    message: "可关联",
    description:
      "Available-groups heading while the service's environment is still resolving (no count yet)",
  },
  "services.envGroupsScopeLoading": {
    message: "正在确认哪些环境组与此服务处于同一环境…",
    description:
      "Available groups wait for the service's environment scope (w4/217)",
  },
  "services.envGroupsOrderReading": {
    message: "正在确认哪个已关联的环境组生效…",
    description:
      "Link order is being re-read after a link change; no winner is claimed until it lands (w4/322)",
  },
  "services.envGroupsOrderFailed": {
    message: "已关联，但无法确认哪个环境组生效。请重新加载顺序以查看。",
    description:
      "The post-write Server read failed; the write stands, precedence stays unclaimed until a retry succeeds (w4/322)",
  },
  "services.envGroupsScopeError": {
    message: "无法确认此服务可以关联哪些环境组。",
    description:
      "Scope index failed; nothing is offered until a retry succeeds (w4/217)",
  },
  "services.envGroupsScopeEnvironmentMissing": {
    message:
      "已加载的环境列表中没有此服务所在的环境，因此暂不提供可关联的环境组。请重试以刷新。",
    description:
      "The service reports an Environment the authorized scope index lacks even after a refresh; never falls back to Workspace (w4/220)",
  },
  "services.envGroupsNoneInScope": {
    message:
      "没有与此服务处于同一环境的未关联环境组。可以在此新建，或将环境组移动到该环境。",
    description:
      "Unlinked groups exist, but none in this service's environment scope (w4/217)",
  },
  "services.envGroupsNoneAvailable": {
    message: "工作区中的所有环境组都已关联。",
    description: "Service group empty available state",
  },
  "services.envGroupsNoneAvailableCreate": {
    message: "工作区中还没有环境组。可以用此服务的变量和机密文件创建一个。",
    description: "Service group create-first empty state",
  },
  "services.envEditingTitle": {
    message: "正在编辑环境变量",
    description:
      "Variables card footer title while the draft is open and holds no change yet (says Unsaved changes once it does)",
  },
  "services.secretFilesEditingTitle": {
    message: "正在编辑机密文件",
    description:
      "Secret Files card footer title while the draft is open and holds no change yet (says Unsaved changes once it does)",
  },
  "services.environmentNoChanges": {
    message: "还没有更改。",
    description:
      "Edit bar line while the open environment draft holds no change: what to do next",
  },
  "services.envAddOptions": {
    message: "添加变量的更多方式",
    description:
      "Accessible name of the chevron beside Add variable that opens the other ways to add (generated secret, .env import)",
  },
  "services.secretFilesReloadWithVariables": {
    message: "在上方重试时，它们会和变量一起重新加载。",
    description:
      "Secret Files card line when both lists failed to load: the variables card's Try again reloads the files too, so this card has no button of its own",
  },
  "services.createSubmitWeb": {
    message: "部署 Web 服务",
    description:
      "Create-wizard submit button for a web service (Render's 'Deploy web service')",
  },
  "services.createSubmitPrivate": {
    message: "部署私有服务",
    description: "Create-wizard submit button for a private service",
  },
  "services.createSubmitWorker": {
    message: "部署后台工作进程",
    description: "Create-wizard submit button for a background worker",
  },
  "services.createSubmitCron": {
    message: "部署定时任务",
    description:
      "Create-wizard submit button for a cron job (Render's 'Deploy cron job')",
  },
  "services.createSubmitStatic": {
    message: "部署静态站点",
    description: "Create-wizard submit button for a static site",
  },
  "services.createSourceEdit": {
    message: "编辑",
    description:
      "Button on the chosen repository's summary row that reopens the source picker",
  },
  "services.createSourceEditLabel": {
    message: "更改来源",
    description:
      "Accessible name of the Edit button on the chosen repository's summary row ({repo} = owner/name)",
  },
  "services.createBlockedSource": {
    message: "请选择来源后继续。",
    description:
      "Create-wizard action bar: why Deploy is held while no source is chosen",
  },
  "services.createFieldNameDescription": {
    message: "此服务的唯一名称。",
    description: "Create-wizard Name row description",
  },
  "services.createFieldRuntimeDescription": {
    message: "选择此服务的运行时环境。",
    description: "Create-wizard Language/runtime row description",
  },
  "services.createFieldBranchDescription": {
    message: "要构建并部署的 Git 分支。",
    description: "Create-wizard Branch row description",
  },
  "services.createFieldBuildCommandDescription": {
    message: "每次部署前，用此命令构建应用。",
    description:
      "Create-wizard Build Command row description (native runtimes)",
  },
  "services.createFieldStartCommandDescription": {
    message: "每次部署时，用此命令启动应用。",
    description: "Create-wizard Start Command row description",
  },
  "services.createFieldDockerCommandDescription": {
    message:
      "可选：用其他命令覆盖 Dockerfile 中的 CMD 和 ENTRYPOINT 指令来启动服务。",
    description: "Create-wizard Docker Command row description (Advanced)",
  },
  "services.createFieldPlanDescription": {
    message: "服务运行所用的实例，可随时更改。",
    description: "Create-wizard compute plan row description",
  },
  "services.createEnvVarsDescription": {
    message:
      "设置特定于环境的配置和密钥（如 API 密钥），然后在代码中读取这些值。",
    description: "Create-wizard Environment Variables card description",
  },
  "services.createBlockedPublishPath": {
    message: "请输入发布目录后继续。",
    description:
      "Create-wizard action bar: Deploy is held until a static site has a publish directory",
  },
  "services.createBlockedSchedule": {
    message: "请输入有效的调度计划后继续。",
    description:
      "Create-wizard action bar: Deploy is held until a cron job has a valid schedule",
  },
  "services.createBlockedCommands": {
    message: "请输入构建命令和启动命令后继续。",
    description:
      "Create-wizard action bar: Deploy is held until the native runtime's build and start commands are filled",
  },
  "services.createBlockedPort": {
    message: "请输入有效的端口后继续。",
    description:
      "Create-wizard action bar: Deploy is held while the port is out of range",
  },
  "services.createBlockedDisk": {
    message: "请输入有效的磁盘挂载路径和大小后继续。",
    description:
      "Create-wizard action bar: Deploy is held while a drafted disk has no valid mount path or size (w4/m652)",
  },
  "services.createBuildSourceAutoDeployHint": {
    message: "每当所关联构建源的新构建成功时，自动部署此服务。",
    description:
      "Create service wizard: Auto-Deploy toggle description when creating from a Build Source",
  },
  "services.buildSourceKindGit": {
    message: "Git 仓库",
    description: "Badge or label for a git-backed Build Source",
  },
  "services.buildSourceKindImage": {
    message: "容器镜像",
    description: "Badge or label for an image-backed Build Source",
  },
  "services.sourceBuildSourceIdLabel": {
    message: "构建源 ID",
    description: "Accessible field name for copying a Build Source ID",
  },
  "services.sourceBuildSourceIdCopied": {
    message: "已复制构建源 ID",
    description: "Toast shown after copying a Build Source ID",
  },
  "services.sourceBuildSourceIdCopyFailed": {
    message: "无法复制构建源 ID",
    description: "Toast shown when copying a Build Source ID fails",
  },
  "services.deployMenuLatestReference": {
    message: "部署最新引用",
    description:
      'Manual Deploy dropdown item, image-backed service (Render\'s "Deploy latest reference"): re-pull the saved image tag',
  },
  "services.deployMenuManageBuilds": {
    message: "管理构建",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: a link to its Build Source's builds",
  },
  "services.deployMenuMinutesUsedUp": {
    message: "你的工作区已用完流水线分钟数。",
    description:
      "Tooltip on a Manual Deploy item disabled because the workspace's pipeline minutes are spent, for a Build-Source-linked service (Render's text)",
  },
  "services.deployCancelTitle": {
    message: "取消正在进行的部署?",
    description:
      "Title of the dialog Manual Deploy opens under the Override policy while a deploy is in progress",
  },
  "services.deployCancelBody": {
    message: "另一个{deploy}正在进行。触发新部署会取消正在进行的部署。",
    description:
      "Body of that dialog; {deploy} is a link to the in-progress deploy named by services.deployCancelDeployLink",
  },
  "services.deployCancelDeployLink": {
    message: "部署",
    description: "The link text inside services.deployCancelBody",
  },
  "services.deployCancelPolicy": {
    message: "如果想改为等待正在进行的部署完成,可以更改工作区的{policy}。",
    description:
      "Second line of that dialog; {policy} is a link to Workspace Settings named by services.deployCancelPolicyLink",
  },
  "services.deployCancelPolicyLink": {
    message: "重叠部署策略",
    description: "The link text inside services.deployCancelPolicy",
  },
  "services.deployCancelNeverMind": {
    message: "算了",
    description: "Cancel button of that dialog: triggers nothing",
  },
  "services.deployCancelConfirm": {
    message: "确认",
    description:
      "Confirm button of that dialog: triggers the deploy and cancels the one in progress",
  },
  "services.deployQueuedToast": {
    message: "当前部署完成后将开始部署。",
    description:
      "Info toast when Manual Deploy's deploy waits behind the one in progress (Overlapping Deploy Policy Wait)",
  },
  "services.deployQueuedView": {
    message: "查看服务部署。",
    description: "Action on that toast: opens the service's Deploys list",
  },
  "services.deployMenuLatestBuild": {
    message: "部署最新构建",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: deploy the latest succeeded build from the Build Source",
  },
  "services.deployMenuSpecificBuild": {
    message: "部署指定构建…",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: pick a specific succeeded build (bld-…) to deploy",
  },
  "services.deployBuildTitle": {
    message: "部署指定构建",
    description: "Title of the dialog to pick a specific Build Source build",
  },
  "services.deployBuildBody": {
    message: "从所关联的构建源中选择一次成功的构建，并部署到此服务。",
    description:
      "Description in the dialog to pick a specific Build Source build",
  },
  "services.deployBuildConfirm": {
    message: "部署构建",
    description: "Confirm button label in the deploy-a-specific-build dialog",
  },
  "services.deployBuildListLabel": {
    message: "所关联构建源的构建列表",
    description:
      "Accessible label for the build list inside the deploy-a-specific-build dialog",
  },
  "services.deployBuildEmpty": {
    message: "此构建源还没有任何构建。请先在构建源上触发一次构建。",
    description:
      "Empty state in the deploy-a-specific-build dialog when no builds exist",
  },
  "services.deployBuildLoadError": {
    message: "无法加载此构建源的构建列表。",
    description:
      "Error message in the deploy-a-specific-build dialog when fetching builds fails",
  },
  "services.deployBuildNoSucceeded": {
    message: "目前还没有可供部署的成功构建。",
    description:
      "Notice in the deploy-a-specific-build dialog when builds exist but none succeeded",
  },
  "services.buildStatusCreated": {
    message: "排队中",
    description: "Build Source build status badge: created/queued",
  },
  "services.buildStatusInProgress": {
    message: "构建中",
    description: "Build Source build status badge: in_progress",
  },
  "services.buildStatusSucceeded": {
    message: "已成功",
    description: "Build Source build status badge: succeeded",
  },
  "services.buildStatusFailed": {
    message: "失败",
    description: "Build Source build status badge: failed",
  },
  "services.buildStatusCanceled": {
    message: "已取消",
    description: "Build Source build status badge: canceled",
  },
  "services.navJobs": {
    message: "一次性作业",
    description:
      "Service-detail nav item: Render's One-Off Jobs page, under Manage (w6/m999)",
  },
  "services.jobsEmptyTitle": {
    message: "一次性作业",
    description:
      "Title of the One-Off Jobs page's empty state (Render's words, w6/m999)",
  },
  "services.jobsEmptyDescription": {
    message: "使用此服务最新的构建镜像运行独立操作。",
    description:
      "First sentence of the One-Off Jobs empty state, before its Learn more link (Render's words, w6/m999)",
  },
  "services.jobsLearnMore": {
    message: "了解更多。",
    description:
      "Link in the One-Off Jobs empty state to the docs (Render's words, w6/m999)",
  },
  "services.jobsEmptyLine": {
    message: "此{type}没有一次性作业。",
    description:
      "Second line of the One-Off Jobs empty state; {type} is the service type's name in lower case (Render's words, w6/m999)",
  },
  "services.jobsLoadFailed": {
    message: "加载此{type}的一次性作业时出错。",
    description:
      "Warning on the One-Off Jobs page when the list could not be read; {type} is the service type's name (Render's words, w6/m999)",
  },
  "services.jobsThisService": {
    message: "服务",
    description:
      "The word for the service while its type is not known yet, in services.jobsLoadFailed (w6/m999)",
  },
  "services.jobsMore": {
    message: "想查看更多一次性作业？请通过 {link} 获取。",
    description:
      "Note under a full page of 100 jobs (Render's words, w6/m999); {link} is a link whose text is services.jobsMoreLink",
  },
  "services.jobsMoreLink": {
    message: "API",
    description:
      "Link text inside services.jobsMore, to the list-jobs API docs (w6/m999)",
  },
  "services.jobStatusPending": {
    message: "等待中",
    description:
      "One-off job status badge: created, not started (Render's words, w6/m999)",
  },
  "services.jobStatusRunning": {
    message: "运行中",
    description:
      "One-off job status badge: started, not finished (Render's words, w6/m999)",
  },
  "services.jobStatusSucceeded": {
    message: "成功",
    description:
      "One-off job status badge: finished with exit 0 (Render's words, w6/m999)",
  },
  "services.jobStatusFailed": {
    message: "失败",
    description:
      "One-off job status badge: finished with an error (Render's words, w6/m999)",
  },
  "services.jobStatusCanceled": {
    message: "已取消",
    description: "One-off job status badge: canceled (Render's words, w6/m999)",
  },
  "services.jobStatusUnknown": {
    message: "未知",
    description:
      "One-off job status badge: finished with a status the page does not know (Render's words, w6/m999)",
  },
  "services.jobFieldId": {
    message: "作业 ID",
    description:
      "Label of a one-off job's id in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldPlan": {
    message: "套餐 ID",
    description:
      "Label of a one-off job's plan id in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldCommand": {
    message: "启动命令",
    description:
      "Label of a one-off job's start command in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldCreated": {
    message: "创建时间",
    description:
      "Label of when a one-off job was created in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldStarted": {
    message: "开始时间",
    description:
      "Label of when a one-off job started in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldFinished": {
    message: "结束时间",
    description:
      "Label of when a one-off job finished in its open row (Render's words, w6/m999)",
  },
  "services.jobErrorTitle": {
    message: "错误",
    description:
      "Label of the critical notice above a failed one-off job's logs, carrying the job's failure reason (Render's word, w6/265)",
  },
  "services.jobLogsExpired_other": {
    message: "作业日志仅保留 {count} 天。",
    description:
      "Notice in a one-off job's open row in place of its logs when the job is older than the workspace plan's log retention; count is that plan's days (w6/265, after Render's 7-day notice)",
  },
  "services.jobLogsExpiredStreams": {
    message: "使用{link}将日志实时发送到你的日志服务提供商。",
    description:
      "Second sentence of the expired-logs notice in a one-off job's open row, after Render's 'Use Log Streams to ship logs in real time to your logging provider.' (w2/m1102); {link} is services.jobLogsExpiredStreamsLink, linking /observability#log-streams",
  },
  "services.jobLogsExpiredStreamsLink": {
    message: "日志流",
    description:
      "Link text inside services.jobLogsExpiredStreams: Render's name for the Log Streams page",
  },
  "services.jobCopyFailed": {
    message: "无法复制到剪贴板。",
    description: "Toast when copying a one-off job's field failed (w6/m999)",
  },
  "services.upgradeJobsTitle": {
    message: "启用一次性作业",
    description:
      "Title of the upgrade dialog a Free service's One-Off Jobs tab opens (Render's \"Enable One-Off Jobs\", w6/m999)",
  },
  "services.upgradeJobsUnsupported": {
    message: "免费计算套餐不支持一次性作业。",
    description:
      "Why a Free service has no one-off jobs, the first sentence of the One-Off Jobs tab's upgrade dialog (Render's words, w6/m999); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeIncludesJobs": {
    message: "一次性作业",
    description:
      'List line in the upgrade dialog: Starter can run one-off jobs (Render\'s "One-off jobs", w6/m999)',
  },
};

export default zhServices;
