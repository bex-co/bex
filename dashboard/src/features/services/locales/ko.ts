import type { TranslationEntry } from "@/i18n";

const koServices: Record<string, TranslationEntry> = {
  "services.protectedConfirmationTitle": {
    message: "보호된 환경 확인",
    description: "Title of a protected-service destructive-action retry dialog",
  },
  "services.protectedConfirmationBody": {
    message:
      '보호된 환경에 속한 서비스입니다: "{name}". 계속하려면 bex-api가 반환한 sudo 명령을 정확히 입력하세요.',
    description: "Body of a protected-service destructive-action retry dialog",
  },
  "services.protectedConfirmationPrompt": {
    message: "확인하려면 아래에 다음을 입력하세요: {phrase}",
    description:
      "Body prompt naming the exact protected-action confirmation phrase (rendered bold by SudoCommandField)",
  },
  "services.connect": {
    message: "연결",
    description: "Open the service connection menu",
  },
  "services.connectSSH": {
    message: "SSH",
    description: "SSH section label in the service connection menu",
  },
  "services.openBrowserTerminal": {
    message: "브라우저 터미널 열기",
    description:
      "RequiresSshKey gate — zero-setup second door to the Web Shell (no SSH key)",
  },
  "services.connectInternal": {
    message: "내부",
    description:
      "Internal-address section label in the service connection menu (Render's Connect → Internal tab)",
  },
  "services.connectInternalLead": {
    message:
      "이 워크스페이스의 모든 bex 서비스는 사설 네트워크로 내부 통신할 수 있습니다. 단, 경계를 넘는 트래픽을 차단한 환경은 예외입니다.",
    description:
      "Connect menu's Internal section, under its title: Render's line on its Connect → Internal tab, with bex's network scope in place of Render's 'in the same region'. The private network is one per workspace, and an environment that blocks traffic across its boundary is its own (ADR128 D5, w10/064)",
  },
  "services.connectInternalFreeNote": {
    message:
      "무료 Web Service는 프라이빗 네트워크 트래픽을 받을 수 없습니다. 내부 주소를 사용하려면 업그레이드하세요.",
    description:
      "Connect → Internal note for a free public web service: Render's Free plan does not support receiving private network traffic, so a sibling's internal call never reaches it (w8/m130)",
  },
  "services.headerServiceAddress": {
    message: "서비스 주소",
    description:
      "Label before a private service's internal address in the detail header (Render's private-service wording)",
  },
  "services.openPorts": {
    message: "열린 포트",
    description:
      "Label before the TCP ports a private service's hostname serves, beside its Service Address and in Connect → Internal (Render's serviceDetails.openPorts, w6/m148)",
  },
  "services.openPortsPrimary": {
    message: "기본",
    description:
      "Marker on the open port that is the service's primary port — the <slug>:<port> suffix of its Service Address (w6/m148)",
  },
  "services.internalCopy": {
    message: "내부 주소 복사",
    description: "Copy service internal address button",
  },
  "services.internalCopied": {
    message: "내부 주소를 복사했습니다",
    description: "Successful internal address copy",
  },
  "services.internalCopyError": {
    message: "내부 주소를 복사하지 못했습니다",
    description: "Failed internal address copy",
  },
  "services.sshCopy": {
    message: "SSH 명령 복사",
    description: "Copy service SSH command button",
  },
  "services.sshCopied": {
    message: "SSH 명령을 복사했습니다",
    description: "Successful SSH command copy",
  },
  "services.sshCopyError": {
    message: "SSH 명령을 복사하지 못했습니다",
    description: "Failed SSH command copy",
  },
  "services.sshUnavailable": {
    message: "SSH를 사용할 수 없습니다",
    description: "Service header state when no SSH address is advertised",
  },
  "services.sshUnavailableHint": {
    message:
      "SSH를 사용하려면 실행 중인 유료 Web Service, Private Service 또는 Background Worker와 활성 게이트웨이가 필요합니다.",
    description: "Explanation for a service without an SSH address",
  },
  "services.sshUnavailableSuspended": {
    message:
      "이 서비스는 일시 중지되었습니다. SSH로 연결하려면 서비스를 재개하세요.",
    description: "Why SSH is unavailable on a suspended service (w4/143)",
  },
  "services.sshUnavailableSuspendedFree": {
    message:
      "이 서비스는 일시 중지되었고, SSH에는 유료 컴퓨팅 플랜이 필요합니다. 재개하면 트래픽은 복구되지만 무료 서비스에는 여전히 셸 액세스가 포함되지 않습니다.",
    description:
      "Why SSH is unavailable on a suspended Free service: both blockers, without implying a resume grants SSH (w4/m183)",
  },
  "services.sshUnavailableFree": {
    message:
      "SSH에는 유료 컴퓨팅 플랜이 필요합니다. 무료 서비스에는 셸 액세스가 포함되지 않습니다.",
    description: "Why SSH is unavailable on a Free-plan service (w4/143)",
  },
  "services.sshRemedyResume": {
    message: "서비스 재개",
    description:
      "Link from an SSH-unavailable state to the service's suspend/resume setting (w4/143)",
  },
  "services.sshRemedyChangePlan": {
    message: "컴퓨팅 플랜 변경",
    description:
      "Link from an SSH-unavailable state on a Free service to its compute-plan page (w4/143)",
  },
  "services.shellDescription": {
    message: "터미널에서 실행 중인 서비스 인스턴스의 셸을 엽니다.",
    description: "Running-instance SSH connection page description",
  },
  "services.upgradeShellTitle": {
    message: "셸 액세스 사용 설정",
    description:
      "Title of the upgrade dialog a Free service's Shell tab opens (Render's \"Enable Shell Access\", w1/m693)",
  },
  "services.upgradeDiskTitle": {
    message: "디스크 액세스 사용 설정",
    description:
      "Title of the upgrade dialog a Free service's Disk tab opens (Render's \"Enable Disk Access\", w1/m693)",
  },
  "services.upgradeDescription": {
    message: "인스턴스를 업그레이드하고 bex를 더 잘 활용하세요.",
    description:
      "Description under the upgrade dialog's title on a Free service's Shell and Disk tabs (Render's words with bex's name, w1/m693)",
  },
  "services.upgradeShellUnsupported": {
    message: "무료 컴퓨팅 플랜에서는 셸이 지원되지 않습니다.",
    description:
      "Why a Free service has no Shell, the first sentence of the Shell's upgrade dialog (Render's words, w1/m693); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeDiskUnsupported": {
    message: "무료 컴퓨팅 플랜에서는 디스크가 지원되지 않습니다.",
    description:
      "Why a Free service has no disk, the first sentence of the Disk tab's upgrade dialog (Render's words, w1/m693); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeBody": {
    message:
      "{unsupported} {plan} 컴퓨팅 플랜으로 업그레이드하면 다음도 포함됩니다:",
    description:
      "The upgrade dialog's sentence above its list (Render's words, w1/m693): {unsupported} is services.upgradeShellUnsupported or services.upgradeDiskUnsupported, {plan} is the plan's name, Starter, in bold",
  },
  "services.upgradeIncludesZeroDowntime": {
    message: "다운타임 없음",
    description:
      'List line in the upgrade dialog: a Starter service never spins down (Render\'s "Zero downtime", w1/m693)',
  },
  "services.upgradeIncludesShell": {
    message: "웹 셸 및 SSH 액세스",
    description:
      'List line in the upgrade dialog: Starter has the Shell and SSH (Render\'s "Web shell and SSH access", w1/m693)',
  },
  "services.upgradeIncludesDisks": {
    message: "영구 디스크",
    description:
      'List line in the upgrade dialog: Starter can attach a persistent disk (Render\'s "Persistent Disks", w1/m693)',
  },
  "services.upgradeIncludesScaling": {
    message: "스케일링",
    description:
      'List line in the upgrade dialog: Starter scales past one instance (Render\'s "Scaling", w1/m693)',
  },
  "services.upgradeReview": {
    message: "업그레이드 옵션 검토",
    description:
      "The upgrade dialog's primary button, which opens the service's Compute page (Render's words, w1/m693)",
  },
  "services.upgradeBadgeNotice": {
    message: "이 기능을 사용하려면 {link}.",
    description:
      "Popover of the upgrade badge beside a Free service's Shell and Disk sidebar items (Render's words, w1/m693); {link} is a link whose text is services.upgradeBadgeLink, to the service's Compute page",
  },
  "services.upgradeBadgeLink": {
    message: "컴퓨팅 플랜을 업그레이드하세요",
    description:
      "Link text inside services.upgradeBadgeNotice, opening the service's Compute page (Render's words, w1/m693)",
  },
  "services.shellSampleWelcome": {
    message: "bex Shell에 오신 것을 환영합니다.",
    description:
      "First line of the sample terminal behind a Free service's Shell upgrade dialog, after a green ==> (Render's \"Welcome to Render Shell.\" with bex's name, w1/m693)",
  },
  "services.shellSampleIntro": {
    message: "셸로 할 수 있는 일은 다음과 같습니다:",
    description:
      "Line of the sample terminal behind a Free service's Shell upgrade dialog (Render's words, w1/m693)",
  },
  "services.shellSampleInteract": {
    message: "서비스와 원격으로 상호작용하기",
    description:
      "Bullet line of the sample terminal behind a Free service's Shell upgrade dialog, after \" - \" (Render's words, w1/m693)",
  },
  "services.shellSampleCareful": {
    message: "조심하세요, 우주비행사님! 지금 실제 프로덕션 환경에 있습니다.",
    description:
      "Line of the sample terminal behind a Free service's Shell upgrade dialog, after an astronaut emoji (Render's words, w1/m693)",
  },
  "services.shellManageKeys": {
    message: "SSH 공개 키 관리",
    description: "Link from a service shell page to account SSH key settings",
  },
  "services.shellUnavailableTitle": {
    message: "셸 액세스를 사용할 수 없습니다",
    description: "Unavailable SSH connection card title",
  },
  "services.shellUnavailableBody": {
    message:
      "셸 액세스에는 실행 중인 유료 Web Service, Private Service 또는 Background Worker와 활성 SSH 게이트웨이가 필요합니다.",
    description: "Unavailable SSH connection card explanation",
  },
  "services.shellWebTitle": {
    message: "웹 셸",
    description: "In-browser terminal card title",
  },
  "services.shellHeaderCommand": {
    message: "SSH 명령:",
    description:
      "Label before the copy-ready ssh command in the Shell page's header line (Render's \"SSH command:\", w1/198)",
  },
  "services.shellHeaderWithoutSsh": {
    message: "SSH를 설정하지 않고 서비스 안에서 명령을 실행할 수 있습니다.",
    description:
      "The Shell page's header line when the caller may not open a shell, so no ssh command is shown (Render's words, w1/198)",
  },
  "services.shellHeaderNeedsKey": {
    message: "{intro} SSH를 사용하려면 {link}",
    description:
      "The Shell page's header line when the caller has no SSH key (Render's words, w1/198); {link} is a link whose text is services.shellHeaderAddKeyLink, to the add-key form in Settings",
  },
  "services.shellHeaderAddKeyLink": {
    message: "SSH 공개 키를 추가하세요.",
    description:
      "Link text inside services.shellHeaderNeedsKey, opening the add-key form in Settings (Render's words, w1/198)",
  },
  "services.shellHeaderRedeploy": {
    message: "{intro} {link} 액세스를 사용하려면 서비스를 다시 배포하세요.",
    description:
      "The Shell page's header line when the caller may use the shell but no release of the service has gone live (Render's words, w1/251); {link} is a link reading SSH, to the SSH docs",
  },
  "services.shellHeaderCronRedeploy": {
    message: "{intro} 셸 액세스를 사용하려면 Cron Job을 다시 배포하세요.",
    description:
      "The Shell page's header line for a cron job when the caller may use the shell but no release has gone live (w38/m1053; cron jobs do not support SSH)",
  },
  "services.shellHeaderOffline": {
    message:
      "{intro} 실행 중인 서비스에만 {link}로 연결할 수 있습니다. 현재 서비스가 실행 중이 아닙니다.",
    description:
      "Shell header for a released service with no ready instance. {link} is SSH documentation.",
  },
  "services.shellNoRunningInstance": {
    message: "이 서비스에는 아직 실행 중인 인스턴스가 없습니다.",
    description: "Reason in the Shell terminal when no release has gone live.",
  },
  "services.shellConnecting": {
    message: "연결하는 중…",
    description:
      "Web shell: beside the spinner at the terminal's cursor while a session starts (Render's words, w1/203)",
  },
  "services.shellStillConnecting": {
    message: "아직 연결하는 중…",
    description:
      "Web shell: replaces services.shellConnecting beside the spinner once a session has been starting for 6 seconds (Render's words, w1/203)",
  },
  "services.shellReconnecting": {
    message: "다시 연결하는 중…",
    description:
      "Web shell status bar while a dropped session tries again (Render's words)",
  },
  "services.shellDisconnected": {
    message: "셸 연결이 끊어졌습니다.",
    description:
      "Web shell status bar line after the last reconnect try failed (Render's words)",
  },
  "services.shellExited": {
    message: "셸이 종료되었습니다.",
    description:
      "Web shell status bar line when the shell exited cleanly (Render's words)",
  },
  "services.shellExitedWithCode": {
    message: "셸이 코드 {code}(으)로 종료되었습니다.",
    description:
      "Web shell status bar line when the shell exited with a non-zero code; {code} is the exit code (Render's words)",
  },
  "services.shellNoShell": {
    message: "이 이미지에는 /bin/sh가 없어 셸을 시작할 수 없습니다.",
    description:
      "Web shell status bar line when the service's image has no /bin/sh; the session ends for good (Render's words)",
  },
  "services.shellStartNew": {
    message: "새 셸 시작",
    description:
      "Button beside a web shell end line that opens a new session in the same terminal (Render's words)",
  },
  "services.shellMinimize": {
    message: "최소화",
    description:
      "Button that takes a maximized web shell terminal back into the page, beside its Maximize (Render's word)",
  },
  "services.shellConnect": {
    message: "셸 시작",
    description: "Button that opens a web shell session",
  },
  "services.shellErrorGeneric": {
    message: "셸을 시작하지 못했습니다.",
    description:
      "Web shell status bar line when the last reconnect try's shell never started (Render's words)",
  },
  "services.shellErrorUnavailable": {
    message:
      "이 플랫폼에서는 브라우저 셸이 활성화되어 있지 않습니다. 위의 SSH 명령을 대신 사용하세요.",
    description:
      "Web shell: the reason shown as services.shellRefusedError's {message} when the browser transport is unconfigured (503); the SSH command is in the header above the terminal",
  },
  "services.shellAccessLimited": {
    message: "셸 액세스가 제한되어 있습니다",
    description:
      "Web shell: title of the permission block in the terminal's place for a caller who may not open a shell, over the reason (Render's words, w1/253); a protected environment's refusal is titled environments.protectedDescription instead",
  },
  "services.shellRefusedForbidden": {
    message: "이 서비스에서 셸을 열 권한이 없습니다.",
    description:
      "Web shell: in the terminal's place when bex-api refused the caller a shell ticket (Render's words, w1/203)",
  },
  "services.shellRefusedGeneric": {
    message:
      "셸을 실행하지 못했습니다. 페이지를 새로고침하거나 서비스를 수동으로 다시 배포해 보세요.",
    description:
      "Web shell: in the terminal's place when bex-api refused a shell ticket for any other reason (Render's words, w1/203)",
  },
  "services.shellRefusedError": {
    message: "오류: {message}",
    description:
      "Web shell: under services.shellRefusedGeneric; {message} is the server's reason for refusing the shell ticket (Render's words, w1/203)",
  },
  "services.shellInstanceLabel": {
    message: "인스턴스",
    description:
      "Words inside the Web Shell's instance picker, before the instance's suffix, as Render's button reads (w1/199)",
  },
  "services.shellInstancePickerLabel": {
    message: "인스턴스 선택",
    description:
      "The Web Shell's instance picker's label, read only by assistive technology (Render's visually hidden words, w1/199)",
  },
  "services.shellInstanceOnlyOne": {
    message:
      "이 서비스에는 인스턴스가 하나뿐입니다. 서비스를 확장하면 여러 인스턴스에 SSH로 접속할 수 있습니다.",
    description:
      "Tooltip on the Web Shell's read-only instance picker when the service runs one instance (Render's words)",
  },
  "services.shellInstanceUnavailable": {
    message: "{instance} 인스턴스를 사용할 수 없습니다.",
    description:
      "Toast title when the instance the Shell was asked for, or was on, is gone; {instance} is the instance id's last part (Render's words)",
  },
  "services.shellInstanceConnected": {
    message: "이제 {instance}에 연결되었습니다.",
    description:
      "Toast text under shellInstanceUnavailable: the instance the Shell went to instead (Render's words)",
  },
  "services.actions": {
    message: "작업",
    description: "Accessible heading for service configuration row actions",
  },
  "services.statTotal": {
    message: "전체 서비스",
    description: "Services page stat card label",
  },
  "services.statRunning": {
    message: "실행 중",
    description: "Services page stat card label",
  },
  "services.statSuspended": {
    message: "일시 중지됨",
    description: "Services page stat card label",
  },
  "services.cardTitle": {
    message: "서비스",
    description:
      "Services table card title, also used as the metrics page back-link",
  },
  "services.colName": {
    message: "이름",
    description: "Services table column header",
  },
  "services.colStatus": {
    message: "상태",
    description: "Services table column header",
  },
  "services.colUrl": {
    message: "URL",
    description: "Services table column header",
  },
  "services.colBlueprintName": {
    message: "Blueprint 이름",
    description: "Immutable service name used to match Blueprint resources.",
  },
  "services.blueprintNameHelp": {
    message:
      "Blueprint 매니페스트의 services[].name에 이 변경 불가능한 이름을 사용하세요. 표시 이름과 공개 호스트 이름은 다를 수 있습니다.",
    description: "Immutable service name used to match Blueprint resources.",
  },
  "services.colSlug": {
    message: "슬러그",
    description:
      "Service detail header fact (globally-unique platform-host segment, Render's slug field)",
  },
  "services.instancesSuspended": {
    message: "0 (재개 시 {n})",
    description:
      "The header's Instances fact for a suspended service, which runs none; n is its configured count (w4/547)",
  },
  "services.instancesSleeping": {
    message: "0 (깨어나면 {n})",
    description:
      "The header's Instances fact for a sleeping Free service, which runs none; n is its configured count (w4/547)",
  },
  "services.colInstances": {
    message: "인스턴스",
    description: "Services table column header (replica count — bex-native)",
  },
  "services.colRevision": {
    message: "리비전",
    description: "Services table column header (active revision — bex-native)",
  },
  "services.colCreated": {
    message: "생성일",
    description: "Services table column header (relative age from createdAt)",
  },
  "services.colActions": {
    message: "작업",
    description: "Services table actions column header (screen-reader only)",
  },
  "services.statusRunning": {
    message: "실행 중",
    description: "Services table status badge",
  },
  "services.statusSuspended": {
    message: "일시 중지됨",
    description: "Services table status badge",
  },
  "services.statusSleeping": {
    message: "절전 중",
    description:
      "Services status badge: a free-tier App auto-hibernated after idle (bex extension)",
  },
  "services.undeployedChangesSuspendedHint": {
    message:
      "저장된 변경 사항이 아직 적용되지 않았습니다. 서비스를 재개한 다음 배포하여 적용하세요.",
    description:
      "Notice when a suspended service has saved settings that differ from the release it serves: no deploy can run until it resumes",
  },
  "services.undeployedChangesHint": {
    message:
      "저장된 변경 사항이 아직 적용되지 않았습니다. 표준 배포로 적용하세요.",
    description:
      "Notice when saved settings differ from the running release, including Save only, cancellation, rollback or restart",
  },
  "services.undeployedChangesApplyingHint": {
    message: "저장된 변경 사항은 현재 배포가 끝나면 적용됩니다.",
    description:
      "Notice while an in-flight deploy already carries the saved settings, so no further deploy is needed (w4/m184)",
  },
  "services.undeployedChangesOverrideHint": {
    message:
      "이 배포는 이번 배포를 위해 선택한 이미지로 실행됩니다: {running}. 저장된 이미지: {saved}. 표준 배포를 하면 저장된 이미지로 돌아갑니다.",
    description:
      "Notice when a per-deploy image override (imageUrl/imgURL) runs a different image than the saved one: nothing was saved, and a standard deploy reverts to the saved image (w4/414)",
  },
  "services.statusSleepingHint": {
    message:
      "리소스를 절약하기 위해 절전 중입니다. 공개 URL로 다음 요청이 오면 깨어납니다.",
    description:
      "Hint next to the Sleeping badge explaining free-tier auto-sleep + wake-on-request",
  },
  "services.statusPending": {
    message: "대기 중",
    description: "Services table status badge",
  },
  "services.statusBuilding": {
    message: "빌드 중",
    description: "Services table status badge",
  },
  "services.statusDeploying": {
    message: "배포 중",
    description: "Services table status badge",
  },
  "services.statusCanceled": {
    message: "취소됨",
    description:
      "Services table status badge for a service whose first-ever deploy the user canceled",
  },
  "services.statusDeleting": {
    message: "삭제 중",
    description:
      "Services status badge for a service whose deletion is finalizing",
  },
  "services.statusFailed": {
    message: "실패",
    description: "Services table status badge",
  },
  "services.statusUnknown": {
    message: "알 수 없음",
    description: "Services table status badge for an unrecognized phase",
  },
  "services.actionsMenu": {
    message: "{name} 작업",
    description: "Accessible label for the per-row actions trigger",
  },
  "services.actionSuspend": {
    message: "일시 중지",
    description: "Row action: park the service",
  },
  "services.actionResume": {
    message: "재개",
    description: "Row action: bring a suspended service back",
  },
  "services.actionRestart": {
    message: "다시 시작",
    description:
      "Row action: restart the service on the commit or image it is running",
  },
  "services.confirmSuspendTitle": {
    message: "{name} 서비스를 일시 중지하시겠습니까?",
    description: "Suspend confirmation dialog title",
  },
  "services.confirmSuspendBody": {
    message:
      "서비스가 0개로 축소되어 트래픽 처리를 중단합니다. URL과 인증서는 유지되며 언제든지 재개할 수 있습니다.",
    description:
      "Suspend confirmation dialog body, for the types served at a public host",
  },
  "services.confirmSuspendBodyNoUrl": {
    message:
      "서비스가 0개로 축소되어 실행을 중단합니다. 언제든지 재개할 수 있습니다.",
    description:
      "Suspend confirmation dialog body, for private services and background workers — neither has a public URL or certificates to keep",
  },
  "services.confirmSuspendBodyStatic": {
    message:
      "일시 중지된 동안 사이트는 서비스를 중단하고 503으로 응답합니다. URL과 인증서는 유지되며 언제든지 재개할 수 있습니다.",
    description:
      "Suspend confirmation dialog body for a static site, which has no instances to scale to zero (w4/380)",
  },
  "services.suspendCronDescription": {
    message:
      "이 Cron Job을 일시 중지하면 진행 중인 실행이 취소되고 이후 예약된 실행이 중단됩니다. 언제든지 재개할 수 있습니다.",
    description:
      "Cron suspension explanation in Settings and suspend confirmations; a suspend cancels the run in progress, as Render's does (w5/m775)",
  },
  "services.confirmRestartTitle": {
    message: "{name} 서비스를 다시 시작하시겠습니까?",
    description: "Restart confirmation dialog title",
  },
  "services.confirmRestartBody": {
    message:
      "{name} 서비스는 현재 실행 중인 커밋 또는 이미지로 다시 시작됩니다. 이후에 푸시된 커밋은 배포되지 않습니다. 새 인스턴스가 정상 상태가 되면 이전 인스턴스를 대체합니다.",
    description:
      "Restart confirmation dialog body (service header and services list). A restart keeps the running release, as on Render; it never picks up newer commits",
  },
  "services.confirmCancel": {
    message: "취소",
    description: "Confirmation dialog cancel button",
  },
  "services.toastSuspendSuccess": {
    message: "{name} 일시 중지 중…",
    description: "Toast shown after a suspend request is accepted",
  },
  "services.toastResumed": {
    message: "{name} 서비스가 재개되었습니다.",
    description:
      "Toast after a resume is accepted, Render's words (w3/m643); {name} is drawn in bold",
  },
  "services.toastResumeError": {
    message:
      "{name} 서비스를 재개하는 중 오류가 발생했습니다. 다시 시도하세요.",
    description:
      "Toast when a resume fails and the server names no reason, Render's words (w3/m643); {name} is drawn in bold",
  },
  "services.toastRestartSuccess": {
    message: "{name} 다시 시작 중…",
    description: "Toast shown after a restart request is accepted",
  },
  "services.toastError": {
    message: "{name} 서비스를 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast shown when a lifecycle action fails",
  },
  "services.errorTitle": {
    message: "서비스를 불러오지 못했습니다",
    description: "Services list error card title",
  },
  "services.errorBody": {
    message: "bex-api 요청이 실패했습니다. 연결을 확인한 후 다시 시도하세요.",
    description: "Services list error card body",
  },
  "services.emptyTitle": {
    message: "아직 서비스 없음",
    description: "Services list empty state title",
  },
  "services.emptyBody": {
    message: "첫 번째 App을 배포하면 여기에 표시됩니다.",
    description: "Services list empty state body",
  },
  "services.headerServiceId": {
    message: "서비스 ID:",
    description: "Service-detail header metadata label for the service id",
  },
  "services.headerServicePhase": {
    message: "서비스",
    description:
      "Service-detail header label distinguishing operator/App phase from deploy status",
  },
  "services.headerLatestDeploy": {
    message: "최근 배포",
    description: "Service-detail header label for the newest deploy status",
  },
  "services.headerDeployInstances": {
    message: "인스턴스:",
    description:
      "Service-detail header (w1/168, Render's most-recent-deploy bar): label before how many of the service's instances run its latest deploy, shown as \"1 / 2\"",
  },
  "services.headerDeployInstance": {
    message: "인스턴스:",
    description:
      'Service-detail header (w1/168): the same label when the service needs one instance in all ("1 / 1")',
  },
  "services.headerRuntime": {
    message: "런타임",
    description: "Service-detail header label for the selected runtime",
  },
  "services.headerMoreFacts": {
    message: "상세 정보",
    description:
      "Service-detail header toggle, phones only, that shows or hides the slug, instances, revision and age line",
  },
  "services.headerLastRun": {
    message: "마지막 성공 실행",
    description:
      "Service-detail header: a cron job's second fact line, before the last successful run's date (Render's \"Last successful run <date>\", w3/m555)",
  },
  "services.headerLastRunUtc": {
    message: "UTC: {time}",
    description:
      'Service-detail header: the tooltip on a cron job\'s last successful run date, shown only when the viewer\'s zone is not UTC; {time} is the instant in UTC as "Nov 21 05:00:00 PM" (Render\'s "UTC: <date>", w3/m643)',
  },
  "services.headerRuns": {
    message: "실행",
    description:
      "Service-detail header: the word before a cron job's command on its first fact line (Render's \"Runs <command> <schedule>\", w3/m555)",
  },
  "services.headerRunsDockerCmd": {
    message: "{dockerfile}의 {cmd}",
    description:
      "Service-detail header: what a Docker or image cron job with no command override runs; {cmd} is the code word CMD and {dockerfile} the Dockerfile's path, both shown as code (Render's \"CMD in Dockerfile\", w3/m555)",
  },
  "services.headerNoSuccessfulRuns": {
    message: "아직 성공한 실행이 없습니다.",
    description:
      "Service-detail header: a cron job's second fact line before its first successful run (Render's text, w3/m555)",
  },
  "services.suspendedNoticeManual": {
    message: "수동으로 일시 중지됨",
    description:
      "Title of the notice under a suspended service's header when its owner suspended it (Render's \"Manually suspended\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeByYou": {
    message: "직접 일시 중지함",
    description:
      "Title of the notice under a suspended service's header when its owner suspended it in a Hobby workspace; every other plan reads services.suspendedNoticeManual (Render's \"Suspended by you\", w3/m643)",
  },
  "services.suspendedNoticeTitle": {
    message: "일시 중지됨",
    description:
      "Title of the notice under a suspended service's header when no suspender is known (Render's fallback \"Suspended\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeByPlatform": {
    message: "bex에서 일시 중지함",
    description:
      "Title of the notice under a suspended service's header when the platform suspended it for billing and the answer names no allowance (Render's \"Suspended by Render\", w3/107, w3/125)",
  },
  "services.suspendedNoticeCrashLoop": {
    message: "반복된 충돌로 인해 이 서비스가 일시 중지되었습니다",
    description:
      "Title of the notice under a suspended service's header when the platform suspended it for a crash loop (stuck_crashlooping; Render's title, w3/107)",
  },
  "services.suspendedNoticeBody": {
    message: "일시 중지된 서비스에는 요금이 청구되지 않습니다.",
    description:
      "Body of the notice under a suspended service's header (Render's text, w3/m555, w3/107)",
  },
  "services.suspendedNoticeResume": {
    message: "서비스 재개",
    description:
      "The notice's inline action that resumes a suspended service (Render's \"Resume service\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeCrashLoopBody": {
    message:
      "24시간 동안 서비스에서 여러 번 실패가 보고되어 사용량 요금 청구를 멈추기 위해 서비스를 자동으로 일시 중지했습니다. 서비스 로그를 확인해 문제를 진단하세요. 문제를 해결한 뒤 서비스를 재개하고 수동 배포에서 {link}을(를) 사용할 수 있습니다. 궁금한 점이 있으면 {support}하세요.",
    description:
      "Message of the notice under a crash-looped service's header ({link} = services.deployMenuClearCache, a link to bex's build-cache docs; Render's Stuck Crashlooping banner, w3/125)",
  },
  "services.suspendedNoticeViewLogs": {
    message: "서비스 로그 보기",
    description:
      "A crash-looped service's notice action that opens its Logs (Render's \"View Service Logs\", w3/125)",
  },
  "services.suspendedNoticeResumeType": {
    message: "{type} 재개",
    description:
      "A crash-looped service's notice action that resumes it ({type} = the service-type badge label, e.g. Web Service; Render's \"Resume <type>\", w3/125)",
  },
  "services.suspendedNoticeFreeUsage": {
    message: "무료 사용 한도에 도달했습니다",
    description:
      "Title of the notice under a service's header when spent Free instance hours suspended it (Render's Free Tier Usage Exceeded banner, w3/125)",
  },
  "services.suspendedNoticeFreeUsageBody": {
    message:
      "다음 결제 주기까지 서비스가 일시 중지됩니다. 서비스를 바로 재개하려면 컴퓨팅 플랜을 업그레이드하세요.",
    description:
      "Message of the notice for a service spent Free instance hours suspended (Render's text, w3/125)",
  },
  "services.suspendedNoticeUpgradePlan": {
    message: "컴퓨팅 플랜 업그레이드",
    description:
      "The free-usage notice's action that opens the service's compute plan (Render's \"Upgrade compute plan\", w3/125)",
  },
  "services.suspendedNoticeHighEgress": {
    message: "서비스가 일시 중지됨",
    description:
      "Title of the notice under a Free web service's header when its traffic to the public internet suspended it (Render's \"Service suspended\", Free Tier High Egress, w5/m777)",
  },
  "services.suspendedNoticeHighEgressBody": {
    message:
      "서비스가 시작한 트래픽이 많아 서비스가 일시 중지되었습니다. 서비스를 바로 재개하려면 컴퓨팅 플랜을 업그레이드하세요.",
    description:
      'Message of the high-egress notice (Render\'s text, whose "service-initiated traffic" links to its Free docs; bex has no such page, so it is plain text, w5/m777)',
  },
  "services.suspendedNoticeBandwidth": {
    message: "bex에서 서비스를 일시 중지함",
    description:
      "Title of the notice under a service's header when its workspace used its included bandwidth without a payment method (Render's \"Service suspended by Render\", Monthly Quota Exceeded, w3/125)",
  },
  "services.suspendedNoticeBandwidthBody": {
    message:
      "Hobby 워크스페이스의 대역폭을 모두 사용하여 서비스가 일시 중지되었습니다",
    description:
      "Message of the bandwidth notice (Render's text, which names the Hobby plan, w3/125)",
  },
  "services.headerCopyServiceId": {
    message: "서비스 ID 복사",
    description: "Accessible label for the header's service-id copy button",
  },
  "services.headerCopyUrl": {
    message: "서비스 URL 복사",
    description: "Accessible label for the header's live-URL copy button",
  },
  "services.headerMoreUrls": {
    message: "URL 더 보기",
    description:
      "Accessible label for the header's button that lists a service's other URLs (Render's \"Show more URLs\")",
  },
  "services.headerMoreUrlsList": {
    message: "추가 URL",
    description:
      "Accessible name of the header's list of a service's other URLs",
  },
  "services.headerInternalAddress": {
    message: "내부 주소",
    description:
      "Label before a paid public service's internal <slug>:<port> under its URLs in the detail header, when it lists more than one (Render's \"Internal Address\", w4/835)",
  },
  "services.headerInternalAddresses": {
    message: "내부 주소",
    description:
      'The same label when the service has more than one open port (Render\'s "Internal Addresses", w4/835)',
  },
  "services.headerInternalAddressHelp": {
    message: "이 서비스에 연결할 때 사용하는 비공개 host:port 값입니다.",
    description:
      "Tooltip on the info icon beside the header's Internal Address label (Render's note, w4/835)",
  },
  "services.headerInternalAddressesHelp": {
    message: "이 서비스에 연결할 때 사용하는 비공개 host:port 값입니다.",
    description:
      "The same tooltip when the service has more than one open port (Render's note, w4/835)",
  },
  "services.headerInternalAddressesShowMore": {
    message: "{count}개 더 보기",
    description:
      "After the header's first 12 internal addresses, as Render's: shows the rest; count is how many are hidden (w4/835)",
  },
  "services.headerInternalAddressesShowLess": {
    message: "간단히 보기",
    description:
      "At the end of the header's opened internal-address list of more than 12, as Render's: hides all but the first 12 again (w4/835)",
  },
  "services.headerCopied": {
    message: "클립보드에 복사했습니다",
    description: "Toast after copying a value from the service-detail header",
  },
  "services.headerCopyError": {
    message: "클립보드에 복사하지 못했습니다",
    description: "Toast when a service-detail header copy fails",
  },
  "services.navLogs": {
    message: "로그",
    description: "Service-detail nav item (logs tab)",
  },
  "services.navMetrics": {
    message: "메트릭",
    description: "Service-detail nav item (metrics tab)",
  },
  "services.navRedirects": {
    message: "리디렉션/리라이트",
    description:
      "Service-detail nav item (static-site route rules page, Render's label)",
  },
  "services.navHeaders": {
    message: "헤더",
    description:
      "Service-detail nav item (static-site response headers page, Render's label)",
  },
  "services.scalingTitle": {
    message: "자동 확장",
    description: "Scaling tab section heading",
  },
  "services.autoscaleMinInstances": {
    message: "최소 인스턴스 수",
    description:
      "Accessible name of the minimum-instances number input beside the autoscaling range slider",
  },
  "services.autoscaleMaxInstances": {
    message: "최대 인스턴스 수",
    description:
      "Accessible name of the maximum-instances number input beside the autoscaling range slider",
  },
  "services.scalingEnabled": {
    message: "자동 확장 사용",
    description: "Autoscaling enable/disable toggle label",
  },
  "services.scalingMinInstances": {
    message: "최소 인스턴스",
    description: "Autoscaling min instances input label",
  },
  "services.scalingMaxInstances": {
    message: "최대 인스턴스",
    description: "Autoscaling max instances input label",
  },
  "services.scalingTargetCPU": {
    message: "목표 CPU %",
    description: "Autoscaling target CPU utilization input label",
  },
  "services.scalingTargetMemory": {
    message: "목표 메모리 %",
    description: "Autoscaling target memory utilization input label",
  },
  "services.scalingValidationMinMax": {
    message: "최소 인스턴스는 최대 인스턴스 이하여야 합니다.",
    description: "Autoscaling form validation when min exceeds max",
  },
  "services.scalingSave": {
    message: "저장",
    description: "Autoscaling form save button",
  },
  "services.scalingSaved": {
    message: "자동 확장 설정이 저장되었습니다.",
    description: "Autoscaling save success toast",
  },
  "services.scalingDisabled": {
    message: "자동 확장이 비활성화되었습니다.",
    description: "Autoscaling disable success toast",
  },
  "services.scalingError": {
    message: "자동 확장 설정을 업데이트하지 못했습니다.",
    description: "Autoscaling save error toast",
  },
  "services.scalingDescription": {
    message:
      "CPU와 메모리 사용률에 따라 이 서비스를 자동으로 확장하거나 축소합니다.",
    description: "Autoscaling card description",
  },
  "services.scalingOn": {
    message: "자동 확장 켜짐",
    description: "Autoscaling main toggle label when enabled",
  },
  "services.scalingPaidOnly": {
    message:
      "자동 확장은 유료 요금제에서 사용할 수 있습니다. 활성화하려면 업그레이드하세요.",
    description: "Autoscaling card explanation for a free service",
  },
  "services.computePlanPendingDeploy": {
    message:
      "현재 {runningPlan} 요금제로 실행 중입니다. {savedPlan} 요금제는 다음 배포 시 적용됩니다.",
    description:
      "Notice in the Compute section when a save-only compute plan change awaits deploy (w6/m795)",
  },
  "services.scalingPendingPaidDeploy": {
    message:
      "이 서비스는 아직 Free 요금제로 실행 중입니다. 자동 확장을 활성화하려면 저장된 컴퓨팅 요금제를 배포하세요.",
    description:
      "Autoscaling card explanation when a Free-running service has a saved paid upgrade awaiting deploy (w6/m795)",
  },
  "services.scalingPendingFreeDeploy": {
    message:
      "다음 배포에서 Free 요금제로 다운그레이드되도록 저장되었습니다. Free 요금제에서는 자동 확장을 사용할 수 없습니다.",
    description:
      "Autoscaling card explanation when a paid-running service has a saved Free downgrade awaiting deploy (w6/m795)",
  },
  "services.scalingManualPendingPaidDeploy": {
    message:
      "이 서비스는 아직 단일 Free 인스턴스로 실행 중입니다. 여러 인스턴스로 확장하려면 저장된 컴퓨팅 요금제를 배포하세요.",
    description:
      "Manual Scaling card description when a Free-running service has a saved paid upgrade awaiting deploy (w6/m795)",
  },
  "services.scalingManualPendingFreeDeploy": {
    message:
      "다음 배포에서 Free 요금제로 다운그레이드되도록 저장되었습니다. Free 다운그레이드가 대기 중인 동안에는 1개를 초과하는 인스턴스로 확장할 수 없습니다.",
    description:
      "Manual Scaling card description when a paid-running service has a saved Free downgrade awaiting deploy (w6/m795)",
  },
  "services.scalingPaidOnlyInactive": {
    message:
      "자동 확장 설정은 저장되어 있지만 Free 요금제에서는 적용되지 않습니다. 이 서비스가 유료 요금제로 이동하면 적용됩니다. 저장된 설정을 제거하려면 자동 확장을 끄세요.",
    description:
      "Autoscaling card explanation for a free service carrying a stored autoscaling config (w4/365)",
  },
  "services.scalingProPlanOnly": {
    message:
      "자동 확장은 Pro 이상의 워크스페이스 요금제에서 사용할 수 있습니다. 이 워크스페이스는 Hobby 요금제입니다.",
    description:
      "Autoscaling card notice on a Hobby workspace, followed by an Open Billing link (w7/m429)",
  },
  "services.scalingProPlanOnlyRunning": {
    message:
      "자동 확장에는 Pro 이상의 워크스페이스 플랜이 필요합니다. 아래의 활성 정책을 끄면 수동으로 설정한 인스턴스 수로 돌아갑니다.",
    description:
      "Autoscaling card notice on a Hobby workspace whose service already autoscales, followed by an Open Billing link (w7/m429)",
  },
  "services.scalingMetricsUnavailableTitle": {
    message: "자동 확장이 일시 중지됨: 사용률 메트릭을 사용할 수 없습니다",
    description:
      "Autoscaling card notice title while the operator cannot read the service's CPU and memory utilization (w4/m364)",
  },
  "services.scalingMetricsUnavailableBody": {
    message:
      "CPU 및 메모리 사용률을 다시 읽을 수 있을 때까지 서비스는 현재 인스턴스 수를 유지합니다. 자동 확장 설정은 저장되어 있습니다.",
    description:
      "Autoscaling card notice body while utilization metrics are unavailable (w4/m364)",
  },
  "services.scalingOff": {
    message: "자동 확장 꺼짐",
    description: "Autoscaling main toggle label when disabled",
  },
  "services.scalingInstancesTitle": {
    message: "인스턴스 수",
    description: "Autoscaling instances range-slider section heading",
  },
  "services.scalingInstancesHint": {
    message: "bex는 지정한 범위 안에서 이 서비스의 인스턴스 수를 조정합니다.",
    description: "Autoscaling instances range-slider section description",
  },
  "services.scalingRunningInstances_other": {
    message: "현재 실행 중: 인스턴스 {count}개",
    description:
      "Autoscaling card indicator showing the live running instance count (w10/m802)",
  },
  "services.scalingCPUTitle": {
    message: "목표 CPU 사용률",
    description: "Autoscaling CPU metric section heading",
  },
  "services.scalingCPUHint": {
    message:
      "평균 CPU 사용률이 이 값보다 크게 높거나 낮으면 bex가 그에 맞춰 인스턴스를 추가하거나 제거합니다.",
    description: "Autoscaling CPU metric section description",
  },
  "services.scalingMemoryTitle": {
    message: "목표 메모리 사용률",
    description: "Autoscaling memory metric section heading",
  },
  "services.scalingMemoryHint": {
    message:
      "평균 메모리 사용률이 이 값보다 크게 높거나 낮으면 bex가 그에 맞춰 인스턴스를 추가하거나 제거합니다.",
    description: "Autoscaling memory metric section description",
  },
  "services.scalingCancel": {
    message: "취소",
    description: "Autoscaling form cancel button",
  },
  "services.scalingSaveChanges": {
    message: "변경 사항 저장",
    description: "Autoscaling form save-changes button",
  },
  "services.scalingDisableConfirmTitle": {
    message: "자동 확장을 비활성화하시겠습니까?",
    description: "Autoscaling disable confirmation dialog title (w7/m43)",
  },
  "services.scalingDisableConfirmBody": {
    message: "서비스가 수동 확장에 지정된 고정 개수의 인스턴스로 실행됩니다.",
    description: "Autoscaling disable confirmation dialog body",
  },
  "services.scalingDisableConfirmAction": {
    message: "비활성화",
    description: "Autoscaling disable confirmation dialog confirm button",
  },
  "services.scalingEnableConfirmTitle": {
    message: "자동 확장을 활성화하시겠습니까?",
    description:
      "Autoscaling enable confirmation dialog title, Render's (w4/m696)",
  },
  "services.scalingEnableConfirmBody": {
    message:
      "서비스가 확장되면 실행 중인 각 인스턴스는 같은 컴퓨팅 플랜을 사용하며 그에 따라 요금이 청구됩니다.",
    description:
      "Autoscaling enable confirmation dialog body: the billing note, Render's wording (w4/m696)",
  },
  "services.scalingEnableConfirmAction": {
    message: "활성화",
    description: "Autoscaling enable confirmation dialog confirm button",
  },
  "services.scalingDisableCPUConfirmBody": {
    message:
      "CPU 기반 자동 확장을 비활성화하면 이 서비스의 자동 확장이 완전히 비활성화됩니다. 계속하시겠습니까?",
    description:
      "Autoscaling disable confirmation dialog body when the user turns off Target CPU while Target Memory is already off (w4/m696)",
  },
  "services.scalingDisableMemoryConfirmBody": {
    message:
      "메모리 기반 자동 확장을 비활성화하면 이 서비스의 자동 확장이 완전히 비활성화됩니다. 계속하시겠습니까?",
    description:
      "Autoscaling disable confirmation dialog body when the user turns off Target Memory while Target CPU is already off (w4/m696)",
  },
  "services.scalingManualTitle": {
    message: "수동 확장",
    description: "Scaling page: manual instance-count card title (w7/m43)",
  },
  "services.scalingManualDescription": {
    message:
      "자동으로 로드 밸런싱되는 여러 인스턴스를 실행합니다. 모든 인스턴스는 같은 컴퓨팅 플랜을 사용하며 그에 따라 요금이 청구됩니다.",
    description: "Scaling page: manual instance-count card description",
  },
  "services.scalingManualDescriptionFree": {
    message:
      "무료 서비스는 인스턴스 하나만 실행합니다. 로드 밸런싱되는 여러 인스턴스를 실행하려면 유료 요금제로 업그레이드하세요.",
    description:
      "Scaling page: manual instance-count card description on the free plan",
  },
  "services.scalingManualInstances": {
    message: "인스턴스",
    description: "Scaling page: manual instance-count slider label",
  },
  "services.scalingDiskUnsupported": {
    message: "디스크가 연결된 서버에서는 확장이 지원되지 않습니다.",
    description:
      "Compute page notice replacing Autoscaling and Manual Scaling on a disk-backed service, Render's copy (w4/753)",
  },
  "services.scalingDiskChangeSettings": {
    message: "디스크 설정 변경",
    description:
      "Link after scalingDiskUnsupported to the service's Disk page, Render's copy (w4/753)",
  },
  "services.scalingMetricsTitle": {
    message: "최근 메트릭",
    description: "Scaling page: recent-metrics section title (w7/m43)",
  },
  "services.scalingMetricsNote": {
    message: "최근 48시간의 메트릭을 표시합니다.",
    description: "Scaling page: recent-metrics window note",
  },
  "services.scalingMetricsNoteWindow": {
    message: "{window}의 메트릭을 표시합니다.",
    description:
      "Scaling page: recent-metrics window note while a drag zooms the card; window is the zoomed span, e.g. Dec 9, 3:04 PM – 5:10 PM (Render's wording, w37/005)",
  },
  "services.scalingMetricsViewAll": {
    message: "모든 메트릭 보기",
    description: "Scaling page: link to the full Metrics tab",
  },
  "services.scalingMetricsMemory": {
    message: "평균 메모리 사용률",
    description: "Scaling page: averaged memory utilization chart title",
  },
  "services.scalingMetricsCPU": {
    message: "평균 CPU 사용률",
    description: "Scaling page: averaged CPU utilization chart title",
  },
  "services.scalingMetricsAcross": {
    message: "모든 인스턴스 기준",
    description: "Scaling page: recent-metrics chart subtitle",
  },
  "services.scalingMetricsEmpty": {
    message: "최근 48시간 동안 수집된 데이터 없음",
    description: "Scaling page: recent-metrics empty state",
  },
  "services.navEnvironment": {
    message: "환경",
    description: "Service-detail nav item (environment variables tab)",
  },
  "services.envTitle": {
    message: "환경 변수",
    description: "Environment tab card title",
  },
  "services.envDescription": {
    message:
      "환경별 설정과 시크릿을 지정한 다음, 코드에서 해당 값을 읽어 사용하세요.",
    description: "Environment tab card description",
  },
  "services.envColKey": {
    message: "키",
    description: "Environment table column header (variable name)",
  },
  "services.envColValue": {
    message: "값",
    description: "Environment table column header (variable value)",
  },
  "services.envShowMore": {
    message: "더 보기",
    description:
      "Under an environment list of 10 or more rows: opens the list, which scrolls in a capped box until then",
  },
  "services.envShowLess": {
    message: "간단히 보기",
    description:
      "Under an opened environment list of 10 or more rows: caps its height again",
  },
  "services.envManifestManaged": {
    message: "Blueprint에서 관리됨",
    description:
      "Badge on an environment row the service's render.yaml declares with a value, which the next Blueprint sync writes back",
  },
  "services.envManifestManagedBody": {
    message:
      "이 변수는 서비스의 render.yaml에 선언되어 있습니다. 여기서 바꿀 수 있지만, 다음 Blueprint 동기화 때 파일의 값으로 되돌아갑니다.",
    description:
      "Note under an environment row the service's render.yaml declares: it can be edited here, and the next Blueprint sync restores the file's value",
  },
  "services.envShowSecret": {
    message: "시크릿 표시",
    description:
      "Linked environment group row button to reveal a masked value (Render's Show secret)",
  },
  "services.envShowSecretOne": {
    message: "{name} 시크릿 표시",
    description:
      "Accessible name of a linked environment group row's Show secret button naming the variable",
  },
  "services.envHideSecret": {
    message: "시크릿 숨기기",
    description:
      "Linked environment group row button to re-mask a revealed value (Render's Hide secret)",
  },
  "services.envHideSecretOne": {
    message: "{name} 시크릿 숨기기",
    description:
      "Accessible name of a linked environment group row's Hide secret button naming the variable",
  },
  "services.envCopyValue": {
    message: "값 복사",
    description:
      "Linked environment group row button to copy one variable's value (Render's Copy value)",
  },
  "services.envCopyValueOne": {
    message: "{name} 값 복사",
    description:
      "Accessible name of a linked environment group row's Copy value button naming the variable",
  },
  "services.envRevealError": {
    message: "값을 불러오지 못했습니다.",
    description: "Environment row inline error when a value reveal fails",
  },
  "services.envEmptyTitle": {
    message: "환경 변수 없음",
    description: "Environment tab empty-state title",
  },
  "services.envEmptyBody": {
    message: "이 서비스를 구성하려면 변수를 추가하세요.",
    description: "Environment tab empty-state body",
  },
  "services.envUnavailableTitle": {
    message: "환경 변수를 사용할 수 없습니다",
    description:
      "Environment tab state when the secret store is unconfigured (503)",
  },
  "services.envUnavailableBody": {
    message: "이 배포에는 시크릿 저장소가 구성되어 있지 않습니다.",
    description: "Environment tab unavailable-state body",
  },
  "services.envForbiddenTitle": {
    message: "권한 없음",
    description: "Environment tab state when the caller lacks permission (403)",
  },
  "services.envForbiddenBody": {
    message: "이 서비스의 환경 변수를 볼 권한이 없습니다.",
    description: "Environment tab forbidden-state body",
  },
  "services.envErrorTitle": {
    message: "환경 변수를 불러오지 못했습니다",
    description: "Environment tab generic error title",
  },
  "services.envErrorBody": {
    message: "문제가 발생했습니다. 다시 시도하세요.",
    description: "Environment tab generic error body",
  },
  "services.envAdd": {
    message: "변수 추가",
    description: "Environment tab button to open the add-variable form",
  },
  "services.envExport": {
    message: "내보내기",
    description:
      "Environment tab button that downloads all service variables as dotenv",
  },
  "services.envExportSuccess": {
    message: "{file} 다운로드 완료",
    description:
      'Toast after Download .env saved the file, naming it, in Render\'s words ("Downloaded <file>", w4/771); {file} is the file name',
  },
  "services.envExportError": {
    message: "전체 환경을 내보내지 못했습니다. 다운로드된 파일이 없습니다.",
    description:
      "Fail-closed toast when any environment value cannot be revealed",
  },
  "services.envEdit": {
    message: "편집",
    description: "Environment row button to edit a variable's value",
  },
  "services.envDelete": {
    message: "삭제",
    description: "Environment row button to remove a variable",
  },
  "services.envValueFor": {
    message: "{name}의 값",
    description:
      "Accessible name for a Value textbox once its Key is set (m101/t013)",
  },
  "services.envDeleteOne": {
    message: "{name} 삭제",
    description:
      "Accessible name for a Delete button once its Key is set (m101/t013)",
  },
  "services.envSave": {
    message: "저장",
    description: "Environment add/edit form save button",
  },
  "services.envCancel": {
    message: "취소",
    description: "Environment add/edit form cancel button",
  },
  "services.envKeyPlaceholder": {
    message: "NAME_OF_VARIABLE",
    description: "Environment add-variable key input placeholder",
  },
  "services.envValuePlaceholder": {
    message: "값",
    description: "Environment value input placeholder",
  },
  "services.envGenerate": {
    message: "생성",
    description: "Generate a cryptographically random environment value",
  },
  "services.envGeneratePlaceholder": {
    message: "저장 시 안전하게 생성됩니다",
    description:
      "Environment value placeholder while server generation is selected",
  },
  "services.envInvalidKey": {
    message:
      "영문자, 숫자, 점, 대시, 밑줄을 사용해 최대 253자까지 입력하세요. '.' 단독이거나 '..'으로 시작하는 이름은 사용할 수 없습니다.",
    description:
      "Environment add-variable validation message for an invalid key",
  },
  "services.envKeyRule": {
    message:
      "환경 변수 키는 영문자, 숫자, '_', '-', '.'로만 구성해야 하며 숫자로 시작할 수 없습니다.",
    description:
      "Environment add-variable validation message: Render's key rule (no leading digit), in Render's words (w4/m739)",
  },
  "services.envKeySingle": {
    message: "키는 밑줄 하나 또는 마침표 하나만으로 구성할 수 없습니다.",
    description:
      "Environment add-variable validation message: a key that is a lone _ or . (Render's rule, w4/m739)",
  },
  "services.envDeleteConfirmTitle": {
    message: "{key} 제거",
    description: "Environment delete-confirmation dialog title",
  },
  "services.envDeleteConfirmBody": {
    message: "이 변수 없이 서비스가 다시 배포됩니다.",
    description: "Environment delete-confirmation dialog body",
  },
  "services.envRolloutNote": {
    message: "변경 사항을 적용하기 위해 서비스를 다시 배포하는 중입니다.",
    description:
      "Toast description after an env-var write (bex rolls the pods)",
  },
  "services.envSaveSuccess": {
    message: "{key} 저장됨",
    description: "Toast on a successful env-var add/update",
  },
  "services.envSaveError": {
    message: "{key} 저장 실패",
    description: "Toast on a failed env-var add/update",
  },
  "services.envDeleteSuccess": {
    message: "{key} 제거됨",
    description: "Toast on a successful env-var delete",
  },
  "services.envDeleteError": {
    message: "{key} 제거 실패",
    description: "Toast on a failed env-var delete",
  },
  "services.secretFilesTitle": {
    message: "시크릿 파일",
    description: "Environment tab secret-files section title",
  },
  "services.secretFilesDescription": {
    message:
      "비밀 데이터가 담긴 일반 텍스트 파일(예: .env 파일이나 개인 키)을 저장합니다. 빌드 중과 런타임에 앱의 루트 디렉터리나 /etc/secrets/<파일 이름>에서 읽을 수 있습니다.",
    description:
      "Environment tab secret-files section description: Render's Secret Files card for a service that has its files during builds and at runtime (w4/m738)",
  },
  "services.secretFilesDescriptionBuild": {
    message:
      "비밀 데이터가 담긴 일반 텍스트 파일(예: .env 파일이나 개인 키)을 저장합니다. 빌드 중에 앱의 루트 디렉터리나 /etc/secrets/<파일 이름>에서 읽을 수 있습니다.",
    description:
      "Secret Files description for a static site or a build source, which have their files during builds only, as Render's card says (w4/m738)",
  },
  "services.secretFilesDescriptionRuntime": {
    message:
      "비밀 데이터가 담긴 일반 텍스트 파일(예: .env 파일이나 개인 키)을 저장합니다. 런타임에 앱의 루트 디렉터리나 /etc/secrets/<파일 이름>에서 읽을 수 있습니다.",
    description:
      "Secret Files description for an image service or a service a build source builds, which have their files at runtime only, as Render's card says (w4/m738)",
  },
  "services.secretFileColName": {
    message: "파일 이름",
    description: "Secret-files table column header (file name)",
  },
  "services.secretFileColContent": {
    message: "내용",
    description: "Secret-files table column header (file body)",
  },
  "services.secretFileLoadError": {
    message: "이 시크릿 파일의 내용을 불러오지 못했습니다.",
    description:
      "Toast when one secret file's contents cannot be read outside its dialog",
  },
  "services.secretFileRevealError": {
    message:
      "이 시크릿 파일의 내용을 불러오지 못했습니다. 대화 상자를 닫고 다시 시도하세요.",
    description:
      "Shown in the secret-file dialog when reading the stored contents fails.",
  },
  "services.secretFilesEmptyTitle": {
    message: "시크릿 파일 없음",
    description: "Secret-files empty-state title",
  },
  "services.secretFilesEmptyBody": {
    message: "비밀 내용을 이 서비스에 마운트하려면 파일을 추가하세요.",
    description: "Secret-files empty-state body",
  },
  "services.secretFilesUnavailableTitle": {
    message: "시크릿 파일을 사용할 수 없습니다",
    description:
      "Secret-files state when the secret store is unconfigured (503)",
  },
  "services.secretFilesUnavailableBody": {
    message: "이 배포에는 시크릿 저장소가 구성되어 있지 않습니다.",
    description: "Secret-files unavailable-state body",
  },
  "services.secretFilesForbiddenTitle": {
    message: "권한 없음",
    description: "Secret-files state when the caller lacks permission (403)",
  },
  "services.secretFilesForbiddenBody": {
    message: "이 서비스의 시크릿 파일을 볼 권한이 없습니다.",
    description: "Secret-files forbidden-state body",
  },
  "services.secretFilesErrorTitle": {
    message: "시크릿 파일을 불러오지 못했습니다",
    description: "Secret-files generic error title",
  },
  "services.secretFilesErrorBody": {
    message: "문제가 발생했습니다. 다시 시도하세요.",
    description: "Secret-files generic error body",
  },
  "services.secretFileAdd": {
    message: "시크릿 파일 추가",
    description: "Secret-files button to open the add-file form",
  },
  "services.secretFileNamePlaceholder": {
    message: "filename.ext",
    description: "Secret-files add-file name input placeholder",
  },
  "services.secretFileContentPlaceholder": {
    message: "파일 내용",
    description: "Secret-files content input placeholder",
  },
  "services.secretFileInvalidName": {
    message:
      "영문자, 숫자, 점, 대시, 밑줄을 사용해 최대 253자까지 입력하세요. '.' 또는 '..'은 사용할 수 없습니다.",
    description: "Secret-files add-file validation message for an invalid name",
  },
  "services.secretFileNameRule": {
    message:
      "파일 이름은 영문자, 숫자, '_', '-', '.'로만 구성해야 하며 영문자 또는 '.'로 시작해야 합니다.",
    description:
      "Secret-file name rule (starts with a letter or .), in Render's words: the validation message, and the neutral hint under a new row before the user types (w4/m739)",
  },
  "services.secretFileDeleteConfirmTitle": {
    message: "{name} 제거",
    description: "Secret-file delete-confirmation dialog title",
  },
  "services.secretFileDeleteConfirmBody": {
    message: "이 파일 없이 서비스가 다시 배포됩니다.",
    description: "Secret-file delete-confirmation dialog body",
  },
  "services.secretFileSaveSuccess": {
    message: "{name} 저장됨",
    description: "Toast on a successful secret-file add/update",
  },
  "services.secretFileSaveError": {
    message: "{name} 저장 실패",
    description: "Toast on a failed secret-file add/update",
  },
  "services.secretFileDeleteSuccess": {
    message: "{name} 제거됨",
    description: "Toast on a successful secret-file delete",
  },
  "services.secretFileDeleteError": {
    message: "{name} 제거 실패",
    description: "Toast on a failed secret-file delete",
  },
  "services.envGroupsTitle": {
    message: "환경 그룹",
    description: "Environment tab env-groups section title",
  },
  "services.envGroupsDescription": {
    message:
      "이 서비스와 다른 서비스에 연결할 수 있는, 재사용 가능한 환경 변수 및 시크릿 파일 묶음입니다.",
    description: "Environment tab env-groups section description",
  },
  "services.envGroupsEmptyTitle": {
    message: "환경 그룹 없음",
    description: "Env-groups empty-state title",
  },
  "services.envGroupsEmptyBody": {
    message: "서비스 간에 설정을 공유하려면 그룹을 만드세요.",
    description: "Env-groups empty-state body",
  },
  "services.envGroupsUnavailableTitle": {
    message: "환경 그룹을 사용할 수 없습니다",
    description: "Env-groups state when the secret store is unconfigured (503)",
  },
  "services.envGroupsUnavailableBody": {
    message: "이 배포에는 시크릿 저장소가 구성되어 있지 않습니다.",
    description: "Env-groups unavailable-state body",
  },
  "services.envGroupsForbiddenTitle": {
    message: "권한 없음",
    description: "Env-groups state when the caller lacks permission (403)",
  },
  "services.envGroupsForbiddenBody": {
    message: "환경 그룹을 볼 권한이 없습니다.",
    description: "Env-groups forbidden-state body",
  },
  "services.envGroupsErrorTitle": {
    message: "환경 그룹을 불러오지 못했습니다",
    description: "Env-groups generic error title",
  },
  "services.envGroupsErrorBody": {
    message: "문제가 발생했습니다. 다시 시도하세요.",
    description: "Env-groups generic error body",
  },
  "services.envGroupCreateSubmit": {
    message: "만들기",
    description: "Env-groups create-group form submit button",
  },
  "services.envGroupNamePlaceholder": {
    message: "group-name",
    description: "Env-groups create-group name input placeholder",
  },
  "services.envGroupNameLabel": {
    message: "그룹 이름",
    description: "Env-groups create-group name input accessible label",
  },
  "services.envGroupInvalidName": {
    message: "그룹 이름을 입력하세요.",
    description:
      "Env-groups create-group validation message for an invalid name",
  },
  "services.envGroupLinked": {
    message: "연결됨",
    description:
      "Env-groups badge: this group is linked to the current service",
  },
  "services.envGroupWorkspaceScope": {
    message: "워크스페이스",
    description: "Scope label for a workspace-scoped environment group",
  },
  "services.envGroupOutOfScope": {
    message:
      "{groupScope} 범위로 지정되어 있지만 이 서비스는 {serviceScope}에 속해 있습니다. 변수와 파일은 계속 적용됩니다.",
    description:
      "Notice on a linked group whose scope no longer matches the service (w4/m238)",
  },
  "services.envGroupOutOfScopeNoEnvironment": {
    message:
      "{groupScope} 범위로 지정되어 있지만 이 서비스에는 환경이 없습니다. 변수와 파일은 계속 적용됩니다.",
    description:
      "Notice on a linked group scoped to an environment while the service has none (w4/m238)",
  },
  "services.envGroupEmptyContents": {
    message: "아직 변수나 파일이 없습니다.",
    description: "Env-groups: shown when a group has no vars or secret files",
  },
  "services.envGroupKeyOverridden": {
    message: "이 서비스 자체의 {key} 환경 변수에 의해 재정의됨",
    description:
      "Tooltip on a linked group's key badge when a service variable of the same name shadows it at runtime (service wins)",
  },
  "services.envGroupFileOverridden": {
    message: "이 서비스 자체의 {name} 시크릿 파일에 의해 재정의됨",
    description:
      "Tooltip on a linked group's secret-file badge when a service secret file of the same name shadows it at runtime (service wins)",
  },
  "services.envGroupKeyShadowedByGroup": {
    message: "나중에 생성된 {group}에 의해 재정의됨",
    description:
      "Tooltip on a linked group's key badge when a MORE recently created linked group defines the same key and wins it",
  },
  "services.envGroupFileShadowedByGroup": {
    message: "나중에 생성된 {group}에 의해 재정의됨",
    description:
      "Tooltip on a linked group's secret-file badge when a MORE recently created linked group defines the same file name and wins it",
  },
  "services.envGroupOverriddenNote": {
    message:
      "취소선이 있는 키는 이 서비스 자체의 환경 변수에 의해 재정의됩니다.",
    description:
      "Legend under a linked group's key list when at least one key is shadowed by a service variable",
  },
  "services.envGroupLink": {
    message: "연결",
    description: "Env-groups button: attach this group to the current service",
  },
  "services.envGroupUnlink": {
    message: "연결 해제",
    description:
      "Env-groups button: detach this group from the current service",
  },
  "services.envGroupUnlinkAria": {
    message: "{name} 연결 해제",
    description:
      "Accessible name of an env-group row's Unlink button on the service Environment tab, naming the group (w4/537)",
  },
  "services.envGroupLinkChoiceAria": {
    message: "{choice}: {name}",
    description:
      "Accessible name of the Link control's face and of a suspended service's plain Link/Unlink button: the choice it shows, then the group it acts on (w4/m740, w4/537)",
  },
  "services.envGroupLinkOptionsAria": {
    message: "{name} 연결 옵션 더 보기",
    description:
      "Accessible name of the chevron that opens the Link control's other choices (w4/m740)",
  },
  "services.envGroupUnlinkOptionsAria": {
    message: "{name} 연결 해제 옵션 더 보기",
    description:
      "Accessible name of the chevron that opens the Unlink dialog's other choices (w4/m740)",
  },
  "services.envGroupUnlinkConfirmTitle": {
    message: "환경 그룹 연결 해제",
    description:
      'Title of the dialog an Unlink opens first, Render\'s "Unlink Environment Group" (w4/m740)',
  },
  "services.envGroupUnlinkConfirmBody": {
    message: "{name} 연결을 해제하시겠습니까?",
    description:
      "Body of the Unlink dialog, Render's; {name} is the group, shown bold (w4/m740)",
  },
  "services.linkChoiceRebuildDeploy": {
    message: "연결, 다시 빌드 후 배포",
    description:
      "Link control choice, Render's: links (or unlinks) the group, rebuilds the service and deploys it (w4/m740)",
  },
  "services.linkChoiceDeploy": {
    message: "연결 후 배포",
    description:
      "Link control choice, Render's: links (or unlinks) the group and deploys the build the service serves (a static site rebuilds) (w4/m740)",
  },
  "services.linkChoiceRebuild": {
    message: "연결 후 다시 빌드",
    description:
      "Link control choice, Render's: a build source's choice: links (or unlinks) the group and builds the source (w4/m740)",
  },
  "services.linkChoiceRebuildApply": {
    message: "연결, 다시 빌드 후 다음 실행에 적용",
    description:
      "Link control choice, Render's: a cron job's choice: links (or unlinks) the group, rebuilds, and the next run uses it (w4/m740)",
  },
  "services.linkChoiceApply": {
    message: "연결 후 다음 실행에 적용",
    description:
      "Link control choice, Render's: a cron job's choice: links (or unlinks) the group and the next run uses it (w4/m740)",
  },
  "services.linkChoiceOnly": {
    message: "연결만 하기",
    description:
      "Link control choice, Render's: links (or unlinks) the group with no deploy; the service takes it at its next deploy (w4/m740)",
  },
  "services.unlinkChoiceRebuildDeploy": {
    message: "연결 해제, 다시 빌드 후 배포",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group, rebuilds the service and deploys it (w4/m740)",
  },
  "services.unlinkChoiceDeploy": {
    message: "연결 해제 후 배포",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group and deploys the build the service serves (a static site rebuilds) (w4/m740)",
  },
  "services.unlinkChoiceRebuild": {
    message: "연결 해제 후 다시 빌드",
    description:
      "Unlink dialog choice, Render's: a build source's choice: links (or unlinks) the group and builds the source (w4/m740)",
  },
  "services.unlinkChoiceRebuildApply": {
    message: "연결 해제, 다시 빌드 후 다음 실행에 적용",
    description:
      "Unlink dialog choice, Render's: a cron job's choice: links (or unlinks) the group, rebuilds, and the next run uses it (w4/m740)",
  },
  "services.unlinkChoiceApply": {
    message: "연결 해제 후 다음 실행에 적용",
    description:
      "Unlink dialog choice, Render's: a cron job's choice: links (or unlinks) the group and the next run uses it (w4/m740)",
  },
  "services.unlinkChoiceOnly": {
    message: "연결 해제만 하기",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group with no deploy; the service takes it at its next deploy (w4/m740)",
  },
  "services.envGroupDelete": {
    message: "삭제",
    description: "Env-groups action: delete the group",
  },
  "services.envGroupDeleteConfirmTitle": {
    message: "{name} 삭제",
    description: "Env-group delete-confirmation dialog title",
  },
  "services.envGroupDeleteConfirmBody": {
    message:
      "이 그룹은 연결된 모든 서비스에서 제거됩니다. 이 작업은 되돌릴 수 없습니다.",
    description: "Env-group delete-confirmation dialog body",
  },
  "services.envGroupCreateSuccess": {
    message: "{name} 생성됨",
    description: "Toast on a successful env-group create",
  },
  "services.envGroupCreateError": {
    message: "{name} 생성 실패",
    description: "Toast on a failed env-group create",
  },
  "services.envGroupDeleteSuccess": {
    message: "그룹을 삭제했습니다",
    description: "Toast on a successful env-group delete",
  },
  "services.envGroupDeleteError": {
    message: "그룹을 삭제하지 못했습니다",
    description: "Toast on a failed env-group delete",
  },
  "services.envGroupLinkSuccess": {
    message: "그룹을 연결했습니다",
    description: "Toast on a successful env-group link",
  },
  "services.envGroupLinkError": {
    message: "그룹을 연결하지 못했습니다",
    description: "Toast on a failed env-group link",
  },
  "services.envGroupUnlinkSuccess": {
    message: "그룹 연결을 해제했습니다",
    description: "Toast on a successful env-group unlink",
  },
  "services.envGroupUnlinkError": {
    message: "그룹 연결을 해제하지 못했습니다",
    description: "Toast on a failed env-group unlink",
  },
  "services.navSettings": {
    message: "설정",
    description: "Service-detail nav item (settings tab)",
  },
  "services.settingsNavigation": {
    message: "설정 섹션",
    description: "Accessible label for the service settings section navigation",
  },
  "services.settingsDescription": {
    message: "이 서비스의 이름, 인스턴스 크기 및 기타 설정을 구성합니다.",
    description: "Settings tab card description",
  },
  "services.generalTitle": {
    message: "일반",
    description:
      "Settings tab: first card heading, Render's 'General' section (w5/m52)",
  },
  "services.dataCenterHint": {
    message:
      "서비스가 실행되는 위치입니다. 모든 bex 리소스는 생성 시 지정한 리전과 관계없이 이 데이터 센터에서 실행됩니다.",
    description:
      "Hint under the service Settings → General card's read-only Data center row, which replaces Render's Region row (w10/m1021, ADR128)",
  },
  "services.editRowSave": {
    message: "변경 사항 저장",
    description:
      "Shared editable-field row: save button shown while editing (Render parity)",
  },
  "services.editRowCancel": {
    message: "취소",
    description: "Shared editable-field row: cancel button shown while editing",
  },
  "services.editRowOptional": {
    message: "선택 사항",
    description:
      "Shared editable-field row: badge next to a label for an optional field",
  },
  "services.displayNameLabel": {
    message: "서비스 이름",
    description:
      "Settings tab row label for the mutable human-facing service name",
  },
  "services.displayNameHint": {
    message:
      "서비스 ID는 그대로 유지됩니다({id}). URL과 인프라는 바뀌지 않습니다.",
    description:
      "Settings tab explanation that a display-name change preserves identity",
  },
  "services.displayNameEdit": {
    message: "서비스 이름 편집",
    description: "Accessible label for the service-name edit button",
  },
  "services.displayNameSuccess": {
    message: '서비스 이름을 변경했습니다: "{name}"',
    description: "Toast after setDisplayName succeeds",
  },
  "services.displayNameCleared": {
    message: "사용자 지정 서비스 이름을 지웠습니다.",
    description: "Toast after clearing displayName",
  },
  "services.displayNameRefreshFailed": {
    message:
      '이름을 "{name}" 이름으로 변경했지만 이 페이지를 새로 고치지 못했습니다. 다시 시도하거나 페이지를 새로고침하여 저장된 이름을 확인하세요.',
    description:
      "Warning after a service rename committed but the page could not re-read the saved name; offers Try again",
  },
  "services.displayNameUnpublished": {
    message:
      "새 이름은 저장되었지만 이 페이지에 아직 표시하지 못했습니다. 다시 편집하기 전에 알림의 다시 시도를 사용하거나 페이지를 새로고침하세요.",
    description:
      "Why the service name row is locked after a rename saved but its re-read failed",
  },
  "services.displayNameError": {
    message: "서비스 이름을 변경하지 못했습니다. 다시 시도하세요.",
    description: "Toast after setDisplayName fails",
  },
  "services.settingsInstanceType": {
    message: "컴퓨팅 플랜",
    description: "Settings tab row label for the App's current plan/tier",
  },
  "services.settingsNoInstanceType": {
    message: "컴퓨팅 플랜이 설정되지 않음",
    description: "Settings tab state for an untiered (bare-CR) App",
  },
  "services.settingsUpdate": {
    message: "업데이트",
    description: "Settings tab link to the compute-plan picker",
  },
  "services.settingsMaxShutdownDelay": {
    message: "최대 종료 지연 시간",
    description: "Settings row label for the graceful SIGTERM window",
  },
  "services.settingsMaxShutdownDelayHint": {
    message:
      "SIGTERM 이후 프로세스를 강제 종료하기 전에 1~300초 동안 기다립니다(기본값 30).",
    description: "Settings row help for the shutdown-delay range",
  },
  "services.maxShutdownDelayDiskReason": {
    message: "영구 디스크가 있는 서비스는 종료 지연 시간을 변경할 수 없습니다.",
    description:
      "Settings hint replacing the range on a service with a disk (Render's rule, render.com/docs/disks); a link to the Disk tab follows",
  },
  "services.maxShutdownDelayDiskLink": {
    message: "디스크 보기",
    description:
      "Link after maxShutdownDelayDiskReason to the service's Disk tab",
  },
  "services.maxShutdownDelayEdit": {
    message: "최대 종료 지연 시간 편집",
    description: "Accessible label for the shutdown-delay edit button",
  },
  "services.maxShutdownDelaySuccess": {
    message:
      "최대 종료 지연 시간을 업데이트했습니다. 새 배포가 시작되었습니다.",
    description: "Toast after setMaxShutdownDelay succeeds",
  },
  "services.maxShutdownDelayRangeError": {
    message: "{min}에서 {max} 사이의 정수(초)를 입력하세요.",
    description:
      "Inline validation message for a max shutdown delay outside 1–300 or not a whole number (w4/494)",
  },
  "services.maxShutdownDelayError": {
    message: "최대 종료 지연 시간을 업데이트하지 못했습니다.",
    description: "Toast after setMaxShutdownDelay fails",
  },
  "services.settingsHealthChecksTitle": {
    message: "헬스 체크",
    description: "Settings tab: Health Checks section card title",
  },
  "services.settingsHealthChecksDescription": {
    message:
      "서비스를 모니터링하기 위해 bex가 주기적으로 확인하는 HTTP 경로를 구성합니다.",
    description: "Settings tab: Health Checks section card description",
  },
  "services.settingsHealthCheckPath": {
    message: "헬스 체크 경로",
    description: "Settings tab: health-check path row label",
  },
  "services.settingsHealthCheckPathHint": {
    message:
      "서비스가 정상인지 판단하기 위해 bex가 확인하는 HTTP 경로입니다. 5초 이내에 2xx 또는 3xx로 응답해야 하며, 60초 동안 연속으로 실패하면 인스턴스가 다시 시작되므로 가벼운 경로를 지정하세요. 비워 두면 프로세스가 포트에서 수신 대기 중인지만 확인하며, 2xx를 반환하는 가벼운 경로가 없는 서비스에 적합합니다.",
    description: "Settings tab: health-check path row hint text",
  },
  "services.settingsHealthCheckPathPlaceholder": {
    message: "비어 있음 — 포트만 확인",
    description: "Settings tab: health-check path input placeholder",
  },
  "services.settingsHealthCheckPathEdit": {
    message: "헬스 체크 경로 편집",
    description:
      "Settings tab: accessible label for the health-check path edit-pencil button",
  },
  "services.healthCheckPathSuccess": {
    message: "헬스 체크 경로를 업데이트했습니다. 새 배포가 시작되었습니다.",
    description: "Toast after setHealthCheckPath succeeds",
  },
  "services.healthCheckPathError": {
    message: "헬스 체크 경로를 업데이트하지 못했습니다.",
    description: "Toast after setHealthCheckPath fails",
  },
  "services.settingsPortTitle": {
    message: "포트",
    description: "Settings tab: Port section card title",
  },
  "services.settingsPortDescription": {
    message:
      "컨테이너가 수신 대기하는 포트입니다. bex가 이 포트로 트래픽을 라우팅하고 $PORT로 주입합니다.",
    description: "Settings tab: Port section card description",
  },
  "services.settingsPort": {
    message: "포트",
    description: "Settings tab: service port row label",
  },
  "services.settingsPortHint": {
    message:
      "컨테이너가 수신 대기하는 포트입니다(기본값 {port}). bex가 이 포트로 트래픽을 라우팅하고 $PORT로 주입합니다. Render와 마찬가지로 서비스의 PORT 환경 변수가 이 값을 재정의합니다. 저장하면 새 배포가 시작되고 인스턴스가 다시 시작됩니다.",
    description: "Settings tab: service port row hint text",
  },
  "services.settingsPortDetected": {
    message: "감지됨: {port}",
    description:
      "Settings tab: port placeholder for a service whose serving port bex detected from the listener its process binds, while it names no port of its own (w8/338)",
  },
  "services.settingsPortDetectedHint": {
    message:
      "bex가 서비스가 포트 {port}에서 수신 대기하는 것을 감지하여 이 포트로 트래픽을 라우팅합니다. Render와 마찬가지로 $PORT는 {defaultPort}(으)로 유지됩니다. 포트를 입력하면 그 포트를 설정할 수 있으며, bex가 그 포트로 트래픽을 라우팅하고 $PORT로 주입합니다. 저장하면 새 배포가 시작되고 인스턴스가 다시 시작됩니다.",
    description:
      "Settings tab: service port row hint for a service serving on a detected port; PORT stays the default (w8/177, w8/267, w8/338)",
  },
  "services.settingsPortImageHint": {
    message:
      "이 서비스는 이미지의 EXPOSE 명령에서 포트를 가져옵니다. 여기서 포트를 지정하면 기본 리스너(bex가 트래픽을 라우팅하고, 헬스 체크를 수행하고, $PORT로 주입하는 포트)가 선택되며, 이미지에 선언된 나머지 TCP 포트는 계속 게시됩니다. 비우면 다시 이미지의 포트를 사용합니다. 저장하면 새 배포가 시작되고 인스턴스가 다시 시작됩니다.",
    description:
      "Settings tab: service port row hint for an image-port service (a Docker-built or prebuilt-image web or private service) whose ports come from its image's EXPOSE instructions; a blank port returns it to the image's (w6/m148, w4/m243, w4/m323)",
  },
  "services.settingsPortEdit": {
    message: "포트 편집",
    description:
      "Settings tab: accessible label for the service port edit-pencil button",
  },
  "services.portRangeError": {
    message: "{min}에서 {max} 사이의 포트를 입력하세요.",
    description:
      "Validation message for a port outside the range the container can bind",
  },
  "services.portSuccess": {
    message: "포트를 업데이트했습니다. 새 배포가 진행 중입니다.",
    description: "Toast after setPort succeeds",
  },
  "services.portError": {
    message: "포트를 업데이트하지 못했습니다.",
    description: "Toast after setPort fails",
  },
  "services.settingsNotificationsTitle": {
    message: "알림",
    description: "Settings tab: Notifications section card title",
  },
  "services.settingsNotificationsDescription": {
    message: "이 서비스에 대해 받을 배포 알림을 선택합니다.",
    description: "Settings tab: Notifications section card description",
  },
  "services.notificationsLabel": {
    message: "서비스 알림",
    description: "Settings tab: service notification policy label",
  },
  "services.notificationsHint": {
    message:
      "서비스에 대해 받을 알림을 설정합니다. 이 설정은 워크스페이스의 기본 설정보다 우선합니다.",
    description:
      "Settings tab: the service notification row's help, Render's words for every type but a cron job (w1/m1125)",
  },
  "services.notificationsLabelCron": {
    message: "Cron Job 알림",
    description:
      "Settings tab: a cron job's notification row label, Render's \"Cron Job Notifications\" (w1/m1125)",
  },
  "services.notificationsHintCron": {
    message:
      "Cron Job에 대해 받을 알림을 설정합니다. 이 설정은 워크스페이스의 기본 설정보다 우선합니다.",
    description:
      "Settings tab: a cron job's notification row help, Render's words (w1/m1125)",
  },
  "services.notificationsEdit": {
    message: "서비스 알림 편집",
    description: "Accessible label for the service-notifications edit button",
  },
  "services.notificationsEditCron": {
    message: "Cron Job 알림 편집",
    description:
      "Accessible label for a cron job's notification row edit button (w1/m1125)",
  },
  "services.notificationsOptionDefault": {
    message: "워크스페이스 기본값 사용 ({level})",
    description:
      "Service notification option: inherit workspace default; {level} is the workspace's saved level (e.g. Only failure notifications)",
  },
  "services.notificationsOptionDefaultUnknown": {
    message: "워크스페이스 기본값 사용",
    description:
      "Service notification option: inherit workspace default, while the workspace level is loading or unreadable",
  },
  "services.notificationsOptionAll": {
    message: "모든 알림",
    description: "Service notification option: all lifecycle mail",
  },
  "services.notificationsOptionFailure": {
    message: "실패 알림만",
    description: "Service notification option: failures only",
  },
  "services.notificationsOptionNone": {
    message: "없음",
    description: "Service notification option: no mail",
  },
  "services.notificationsSuccess": {
    message: "서비스 알림 설정을 업데이트했습니다.",
    description: "Toast after notification policy update succeeds",
  },
  "services.notificationsError": {
    message: "서비스 알림 설정을 업데이트하지 못했습니다.",
    description: "Toast after notification policy update fails",
  },
  "services.notifyOnFailLabel": {
    message: "배포 실패 알림",
    description: "Settings tab: notifyOnFail row label",
  },
  "services.notifyOnFailHint": {
    message:
      "기본값은 각 멤버의 개별 알림 설정을 따르며, 이 서비스에 한해 강제로 켜거나 끌 수 있습니다.",
    description: "Settings tab: notifyOnFail row hint text",
  },
  "services.notifyOnFailOptionDefault": {
    message: "멤버 설정 사용",
    description: "notifyOnFail select option: default",
  },
  "services.notifyOnFailOptionNotify": {
    message: "항상 알림",
    description: "notifyOnFail select option: notify",
  },
  "services.notifyOnFailOptionIgnore": {
    message: "알리지 않음",
    description: "notifyOnFail select option: ignore",
  },
  "services.notifyOnFailSuccess": {
    message: "알림 설정을 업데이트했습니다.",
    description: "Toast after setNotifyOnFail succeeds",
  },
  "services.notifyOnFailError": {
    message: "알림 설정을 업데이트하지 못했습니다.",
    description: "Toast after setNotifyOnFail fails",
  },
  "services.planPickerTitle": {
    message: "컴퓨팅 플랜",
    description:
      "Accessible name of the Compute section's plan cards, shown after Edit (w6/m483)",
  },
  "services.computeTitle": {
    message: "컴퓨팅",
    description:
      "Compute page: title of the section holding the service's compute plan (Render: 'Under Compute, click Edit', w6/m483)",
  },
  "services.computeStaticSiteNoPlan": {
    message:
      "Static Site는 컴퓨팅 인스턴스를 실행하지 않으므로 컴퓨팅 플랜이 없습니다.",
    description:
      "Compute page: a static site's Compute section in place of its plan and Edit; bex-api refuses a static site a plan (w4/840)",
  },
  "services.computePlanEdit": {
    message: "편집",
    description:
      "Compute section button that opens the compute plan cards (w6/m483)",
  },
  "services.planPickerFreeGroup": {
    message: "무료",
    description:
      "Plan-picker section label separating the Free tier from paid tiers",
  },
  "services.planPickerFreeSmtp": {
    message:
      "무료 서비스는 SMTP 포트 25, 465, 587로 이메일을 보낼 수 없습니다.",
    description:
      "Plan picker note under the Free group: free instances are refused outbound SMTP, as on Render (w8/m127)",
  },
  "services.planPickerFreeLimits": {
    message:
      "무료 인스턴스는 일정 시간 비활성 상태가 지속되면 절전 상태가 됩니다. SSH 접속, 스케일링, 일회성 작업, 영구 디스크를 지원하지 않습니다.",
    description:
      "Render's Free note on the web service plan pickers (its `freePlanNotice` for servers, without Render's \"one-off jobs\", which bex does not offer): beside the Free group's SMTP note on the Compute page, above the plan list on the create page with Free chosen (w4/m727)",
  },
  "services.freeSpinDownNotice": {
    message:
      "무료 인스턴스는 비활성 상태일 때 절전 상태가 되므로 요청이 50초 이상 지연될 수 있습니다.",
    description:
      "Render's notice at the top of a Free, not suspended web service's Events and Deploys pages (component `qN` in Render's dashboard bundle, w4/m727)",
  },
  "services.freeSpinDownUpgrade": {
    message: "지금 업그레이드",
    description:
      "The spin-down notice's action, Render's \"Upgrade now\": opens the service's Compute page (w4/m727)",
  },
  "services.freeUsageNotice": {
    message: "{link}을 확인하세요.",
    description:
      "Render's notice on a Free service's Settings → General, under its compute plan. {link} is services.freeUsageNoticeLink, a link to the Billing page's included usage. Render's sentence goes on \", or learn about free service limits\" with a link to its Free docs page, which bex's docs do not have yet (w4/m727)",
  },
  "services.freeUsageNoticeLink": {
    message: "남은 무료 사용량",
    description:
      "The link in services.freeUsageNotice, Render's \"remaining free usage\": the Billing page's included usage (w4/m727)",
  },
  "services.planPickerPaidSmtp": {
    message:
      "유료 서비스는 STARTTLS를 사용하여 587 또는 2525 포트로 이메일을 보낼 수 있습니다. 25번과 465번 포트는 모든 요금제에서 사용할 수 없습니다.",
    description:
      "Plan picker note under the Paid group: outbound SMTP ports paid services may use (w8/m127)",
  },
  "services.planPickerLegacyFreeWorker": {
    message:
      "이 Background Worker는 Free 요금제를 사용 중이지만 Background Worker는 더 이상 Free를 사용할 수 없습니다. 계속 실행되며, 유료 컴퓨팅 플랜을 선택하면 Free에서 벗어나고 다시 돌아올 수 없습니다.",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredWorker": {
    message:
      "이 Background Worker에는 컴퓨팅 플랜이 없고, Background Worker는 더 이상 Free를 사용할 수 없습니다. 계속 실행되며, 유료 컴퓨팅 플랜을 선택하여 지정하세요.",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerLegacyFreePrivateService": {
    message:
      "이 Private Service는 Free 요금제를 사용 중이지만 Private Service는 더 이상 Free를 사용할 수 없습니다. 계속 실행되며, 유료 컴퓨팅 플랜을 선택하면 Free에서 벗어나고 다시 돌아올 수 없습니다.",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredPrivateService": {
    message:
      "이 Private Service에는 컴퓨팅 플랜이 없고, Private Service는 더 이상 Free를 사용할 수 없습니다. 계속 실행되며, 유료 컴퓨팅 플랜을 선택하여 지정하세요.",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerLegacyFreeCronJob": {
    message:
      "이 Cron Job은 Free 요금제를 사용 중이지만 Cron Job은 더 이상 Free를 사용할 수 없습니다. 계속 실행되며, 유료 컴퓨팅 플랜을 선택하면 Free에서 벗어나고 다시 돌아올 수 없습니다.",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredCronJob": {
    message:
      "이 Cron Job에는 컴퓨팅 플랜이 없고, Cron Job은 더 이상 Free를 사용할 수 없습니다. 계속 실행되며, 유료 컴퓨팅 플랜을 선택하여 지정하세요.",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerPaidGroup": {
    message: "유료",
    description: "Plan-picker section label for the paid tier ladder",
  },
  "services.planCurrent": {
    message: "현재",
    description:
      "Plan picker: badge on the instance type the service is on now",
  },
  "services.planPickerCancel": {
    message: "취소",
    description: "Plan-picker footer button: discard the selection",
  },
  "services.planPickerSave": {
    message: "저장",
    description:
      'Compute section footer button: confirm the plan change ("Select a new compute plan and click Save", render.com/docs/compute-plans)',
  },
  "services.reviewComputeLead": {
    message: "컴퓨팅 선택 사항을 검토하세요.",
    description:
      "Service and cron job plan review: the lead of a compute plan change's review (Render's copy, w3/132)",
  },
  "services.reviewAdditionalInstances": {
    message: "추가 인스턴스",
    description:
      "Service plan review: label of the line item pricing every fixed instance beyond the first (Render's copy, w3/132)",
  },
  "services.reviewInstanceCount_other": {
    message: "인스턴스 {count}개",
    description:
      "Service plan review: the Additional instances line's figure, the count of instances beyond the first (Render's copy, w3/132)",
  },
  "services.reviewUpdateCompute": {
    message: "컴퓨팅 업데이트",
    description:
      "Service and cron job plan review: the button that applies a compute plan change (Render's copy, w3/132)",
  },
  "services.reviewPreDeployDisabled": {
    message:
      "무료 컴퓨팅 플랜으로 변경하면 서비스의 사전 배포 명령이 비활성화됩니다(유료 컴퓨팅 플랜에서만 사용 가능).",
    description:
      "Service plan review: the warning shown when a paid service with a pre-deploy command moves to Free, which clears the command (Render's copy, its ServerUpdatePlan dialog, w4/762)",
  },
  "services.instanceTypePausedReason": {
    message:
      '"{name}" 플랜은 일시적으로 사용할 수 없습니다. {largest} 또는 더 작은 컴퓨팅 플랜을 선택하세요.',
    description:
      "A paused compute plan's tooltip and screen-reader reason, composed in the dashboard's language from the tier and the largest still offered; matches bex-api's English unavailableReason (w4/552)",
  },
  "services.createFieldPlanCronHint": {
    message:
      "Cron Job은 실행되는 동안 초 단위로 청구됩니다. Cron Job당 최소 요금은 월 ${minimum}입니다.",
    description:
      "Under the create form's compute plans for a cron job, which are priced per minute of run time (w4/546); minimum is the cron job minimum in USD without the currency symbol (w9/m448)",
  },
  "services.planPickerSuccess": {
    message: "컴퓨팅 플랜을 업데이트했습니다: {name}",
    description: "Toast on a successful plan change",
  },
  "services.planPickerError": {
    message: "컴퓨팅 플랜을 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast on a failed plan change",
  },
  "services.planPickerErrorTitle": {
    message: "컴퓨팅 플랜을 불러오지 못했습니다",
    description: "Plan-picker error state title (instanceTypes query failed)",
  },
  "services.planPickerErrorBody": {
    message: "bex-api 요청이 실패했습니다. 연결을 확인한 후 다시 시도하세요.",
    description: "Plan-picker error state body",
  },
  "services.domainsTitle": {
    message: "사용자 지정 도메인",
    description: "Settings tab custom-domains section title",
  },
  "services.domainsDescription": {
    message: "소유한 사용자 지정 도메인을 이 서비스로 연결합니다.",
    description: "Settings tab custom-domains section description",
  },
  "services.domainColName": {
    message: "이름",
    description: "Custom-domains table column header (the FQDN)",
  },
  "services.domainColVerified": {
    message: "확인 상태",
    description: "Custom-domains table column header (DNS verification)",
  },
  "services.domainColCertificate": {
    message: "인증서 상태",
    description:
      "Custom-domains table column header (TLS certificate serving state)",
  },
  "services.domainColActions": {
    message: "작업",
    description:
      "Custom-domains table actions column header (screen-reader only)",
  },
  "services.domainVerified": {
    message: "확인됨",
    description:
      "Custom-domains status badge: DNS or TLS verification is complete",
  },
  "services.domainWaitingForDns": {
    message: "DNS 대기 중",
    description:
      "Custom-domains Verified Status badge while the traffic DNS record does not point at the service yet (Render's word, w4/m968)",
  },
  "services.domainVerificationError": {
    message: "확인 오류",
    description:
      "Custom-domains Verified Status badge once a check found a conflicting record or left the domain unverified (Render's word, w4/m968)",
  },
  "services.domainWaitingForVerification": {
    message: "확인 대기 중",
    description:
      "Custom-domains Certificate Status badge while the domain's DNS is not verified (Render's word, w4/m968)",
  },
  "services.domainCertPending": {
    message: "인증서 대기 중",
    description:
      "Custom-domains Certificate Status badge while the TLS certificate is being issued (Render's word, w4/m968)",
  },
  "services.domainCertIssued": {
    message: "인증서 발급됨",
    description:
      "Custom-domains Certificate Status badge once the TLS certificate is issued (Render's word, w4/m968)",
  },
  "services.domainCertError": {
    message: "인증서 오류",
    description:
      "Custom-domains Certificate Status badge when TLS issuance failed (Render's word, w4/m968)",
  },
  "services.domainVerify": {
    message: "확인",
    description:
      "Tooltip of a custom domain's Verify control and the DNS details' button, on an unverified domain (Render's word, w4/m968)",
  },
  "services.domainRetryVerification": {
    message: "확인 다시 시도",
    description:
      "Tooltip of a custom domain's Verify control and the DNS details' button once verification or the certificate failed (Render's words, w4/m968)",
  },
  "services.domainVerifying": {
    message: "확인 중...",
    description:
      "Tooltip of a custom domain's Verify control while its check runs (Render's word, w4/m968)",
  },
  "services.domainVerifyAria": {
    message: "{action} ({domain})",
    description:
      "Accessible name of a custom domain's Verify control: its tooltip (Verify, Retry Verification or Verifying...) and the domain it checks (w4/m968)",
  },
  "services.domainViewDnsDetails": {
    message: "DNS 세부 정보 보기",
    description:
      "Custom-domain row menu item that opens the domain's DNS details (Render's words, w4/m968)",
  },
  "services.domainRemove": {
    message: "도메인 제거",
    description:
      "Custom-domain row menu item that removes the domain; absent on the redirecting half of a www/apex pair (Render's words, w4/m968)",
  },
  "services.domainDnsRecordsTitle": {
    message: "사용자 지정 도메인 DNS 레코드",
    description:
      "Title of a verified custom domain's DNS details dialog (Render's words, w4/m968)",
  },
  "services.domainDnsVerifyTitle": {
    message: "사용자 지정 도메인 추가",
    description:
      "Title of the Add Custom Domain dialog and of an unverified custom domain's DNS details (Render's words, w4/m968, w4/m989)",
  },
  "services.domainDnsVerifyDescription": {
    message: "서비스의 새 도메인을 확인합니다.",
    description:
      "Description of the Add Custom Domain dialog and of an unverified custom domain's DNS details (Render's words, w4/m968, w4/m989)",
  },
  "services.domainClose": {
    message: "닫기",
    description:
      "Button closing a custom domain's DNS details dialog (w4/m968)",
  },
  "services.domainNotVerifiedNotice": {
    message: "{name}을(를) 확인하지 못했습니다",
    description:
      "DNS details notice once a check left the domain unverified; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCheckRecords": {
    message:
      "DNS 레코드가 올바른지 확인하고 {aaaa} 및 {caa}에 대한 특별 안내를 따르세요.",
    description:
      "DNS details troubleshooting line; aaaa and caa are links to the custom-domains docs (Render's words, w4/m968)",
  },
  "services.domainAaaaRecords": {
    message: "AAAA 레코드",
    description:
      "Link text inside services.domainCheckRecords to the docs on AAAA records (w4/m968)",
  },
  "services.domainCaaRecords": {
    message: "CAA 레코드",
    description:
      "Link text inside services.domainCheckRecords to the docs on CAA records (w4/m968)",
  },
  "services.domainPropagationSupport": {
    message:
      "DNS 변경 사항이 {propagate} 데 24시간 이상 걸릴 수 있습니다. 문제가 계속되면 {support}하세요.",
    description:
      "DNS details troubleshooting line after a failed check (Render's words, w4/m968)",
  },
  "services.domainPropagateLink": {
    message: "전파되는",
    description:
      "Link text for {propagate} in the DNS details line; opens the custom-domains docs section on speeding up verification (w4/848)",
  },
  "services.domainPropagation": {
    message: "DNS 변경 사항이 전파되는 데 24시간 이상 걸릴 수 있습니다.",
    description:
      "DNS details notice, in bold, while a domain waits for its DNS (Render's words, w4/m968)",
  },
  "services.domainReturnAnyTime": {
    message: "언제든지 이 페이지로 돌아와 확인 절차를 완료할 수 있습니다.",
    description:
      "DNS details notice while a domain waits for its DNS (Render's words, w4/m968)",
  },
  "services.domainVerifiedNotice": {
    message: "{name}을(를) 확인했습니다",
    description:
      "DNS details notice once the domain is verified; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertFailedNotice": {
    message: "{name}의 인증서를 발급하지 못했습니다",
    description:
      "DNS details notice when TLS issuance failed; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertIssuingNotice": {
    message: "{name}의 인증서를 발급하는 중입니다",
    description:
      "DNS details notice while the TLS certificate is issued; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertIssuedNotice": {
    message: "{name}의 인증서를 발급했습니다",
    description:
      "DNS details notice once the TLS certificate is issued; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainReadDocs": {
    message: "문서 읽기",
    description:
      "Button in a DNS details notice that opens the custom-domains docs (Render's words, w4/m968)",
  },
  "services.domainRemoveTitle": {
    message: "사용자 지정 도메인 제거",
    description:
      "Title and confirm button of the typed custom-domain removal (Render's words, w4/m968)",
  },
  "services.domainRemoveVerifyingSupport": {
    message:
      "확인이 예상보다 오래 걸리고 있다면 이 도메인을 제거하기 전에 {support}하세요.",
    description:
      "Removal dialog, an unverified domain: first line (Render's words, w4/m968)",
  },
  "services.domainRemoveVerifyingDelay": {
    message:
      "DNS 레코드 확인에는 24시간 이상 걸릴 수 있습니다. 도메인을 제거했다가 다시 추가하면 이 과정이 지연될 수 있습니다.",
    description:
      "Removal dialog, an unverified domain: second line (Render's words, w4/m968)",
  },
  "services.domainRemoveIssuingSupport": {
    message:
      "TLS 인증서 발급이 예상보다 오래 걸리고 있다면 이 도메인을 제거하기 전에 {support}하세요.",
    description:
      "Removal dialog, a verified domain whose certificate is not issued: first line (Render's words, w4/m968)",
  },
  "services.domainRemoveIssuingDelay": {
    message:
      "인증서 발급에는 1시간 이상 걸릴 수 있습니다. 도메인을 제거했다가 다시 추가하면 이 과정이 지연될 수 있습니다.",
    description:
      "Removal dialog, a verified domain whose certificate is not issued: second line (Render's words, w4/m968)",
  },
  "services.domainRemoveConfirmNamed": {
    message: "{name} 도메인을 제거하시겠습니까?",
    description:
      "Removal dialog, a domain not yet serving: last line; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainRemoveStopsServing": {
    message: "bex가 {name}에 대한 모든 요청 처리를 중단합니다.",
    description:
      "Removal dialog, a domain with an issued certificate: first line; name is the domain, in bold (Render's words with bex for Render, w4/m968)",
  },
  "services.domainRemoveConfirm": {
    message: "이 도메인을 제거하시겠습니까?",
    description:
      "Removal dialog, a domain with an issued certificate: last line (Render's words, w4/m968)",
  },
  "services.domainRemovePartner": {
    message: "이 도메인으로 리디렉션되는 {sibling}도 함께 제거됩니다.",
    description:
      "Removal dialog, a domain whose auto-added www/apex partner redirects to it: bex-api removes the partner too; sibling is the partner, in bold (w4/m968)",
  },
  "services.domainRemoveDnsAdvice": {
    message:
      "보안을 위해 bex를 가리키는 이 도메인의 DNS 레코드도 모두 삭제하는 것을 권장합니다.",
    description:
      "Removal dialog: the advice to remove the domain's DNS records (Render's words with bex for Render, w4/m968)",
  },
  "services.domainRemoveSudoPrompt": {
    message: "확인하려면 아래에 다음을 입력하세요: {phrase}",
    description:
      "Removal dialog: the instruction naming the exact sudo remove <name> phrase (rendered bold by SudoCommandField, w4/m968)",
  },
  "services.domainCertRefreshRequested": {
    message: "{name}의 인증서 갱신을 요청했습니다",
    description:
      "Toast when Verify on a verified domain asked for its certificate again (Render's words, w4/m968)",
  },
  "services.domainCertRefreshError": {
    message: "{name}의 인증서를 갱신하지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Toast when Verify on a verified domain failed (Render's words, w4/m968)",
  },
  "services.domainsLoadError": {
    message:
      "죄송합니다. 이 서비스의 사용자 지정 도메인을 불러오지 못했습니다. 페이지를 새로고침하여 다시 시도하세요.",
    description:
      "Custom-domains section when the list cannot be read (Render's words, w4/m968)",
  },
  "services.domainActionsMenu": {
    message: "{domain} 작업",
    description: "Accessible label for the per-domain actions trigger",
  },
  "services.domainCancel": {
    message: "취소",
    description: "Custom-domains dialog cancel button",
  },
  "services.domainAdd": {
    message: "사용자 지정 도메인 추가",
    description: "Custom-domains button to open the add-domain dialog",
  },
  "services.domainPlaceholder": {
    message: "www.example.com",
    description: "Add-domain FQDN input placeholder",
  },
  "services.domainInvalid": {
    message: "올바른 도메인 이름이어야 합니다",
    description:
      "Add Custom Domain validation message for a name that is not a domain (Render's words, w4/m989)",
  },
  "services.domainAddButton": {
    message: "도메인 추가",
    description: "Add-domain dialog submit button",
  },
  "services.domainStepChooseName": {
    message: "도메인 이름 선택",
    description:
      "First step of the Add Custom Domain stepper (Render's words, w4/m989)",
  },
  "services.domainStepAddDns": {
    message: "DNS 레코드 추가",
    description:
      "Second step of the Add Custom Domain stepper, shown in an unverified domain's DNS details (Render's words, w4/m989)",
  },
  "services.domainSetupProgress": {
    message: "도메인 설정 진행 상황",
    description:
      "Accessible name of the Add Custom Domain stepper (Render's words, w4/m989)",
  },
  "services.domainStepCompleted": {
    message: "완료",
    description:
      "Screen-reader note after a completed step of the Add Custom Domain stepper (w4/m989)",
  },
  "services.domainNameLabel": {
    message: "도메인 이름",
    description:
      "Label of the Add Custom Domain dialog's field (Render's words, w4/m989)",
  },
  "services.domainRequired": {
    message: "필수",
    description:
      "Add Custom Domain validation message for an empty field (Render's word, w4/m989)",
  },
  "services.domainRedirectPreview": {
    message: "bex가 {from}을(를) {to}(으)로 {redirect}합니다",
    description:
      "Add Custom Domain dialog, before submit, for an apex or www name: the www/apex redirect the add will create; redirect is services.domainRedirectLink, linked to the custom-domains docs, and from and to are domain names (Render's words with bex for Render, w4/m989)",
  },
  "services.domainRedirectLink": {
    message: "리디렉션",
    description:
      "The linked verb inside services.domainRedirectPreview (Render's word, w4/m989)",
  },
  "services.domainPairRecords": {
    message:
      "루트 도메인과 {www} 하위 도메인을 확인하려면 다음 두 DNS 레코드를 추가해야 합니다.",
    description:
      "DNS details of a www/apex pair not yet verified: the line above both domains' records; www is the word www in code style (Render's words, w4/m989)",
  },
  "services.domainPairRecordsVerified": {
    message:
      "다음 두 DNS 레코드로 루트 도메인과 {www} 하위 도메인을 확인했습니다.",
    description:
      "DNS details of a verified www/apex pair: the line above both domains' records; www is the word www in code style (Render's words, w4/m989)",
  },
  "services.domainSearch": {
    message: "도메인 검색",
    description:
      "Custom Domains list: the search field's placeholder and name (Render's words, w4/m989)",
  },
  "services.domainSearchClear": {
    message: "검색 지우기",
    description:
      "Custom Domains list: the search field's clear button, for assistive tech (w4/m989)",
  },
  "services.domainNoMatch": {
    message: "검색과 일치하는 도메인이 없습니다.",
    description:
      "Custom Domains list when the search matches no domain (Render's words, w4/m989)",
  },
  "services.domainResetSearch": {
    message: "검색 초기화",
    description:
      "Custom Domains list: the link that clears a search that matched nothing (Render's words, w4/m989)",
  },
  "services.domainAddPairSuccess": {
    message: "{name} 및 {sibling} 추가됨",
    description:
      "Toast on a custom-domain add that auto-paired its www/apex sibling (w4/618)",
  },
  "services.domainAddSuccess": {
    message: "{name} 추가됨",
    description: "Toast on a successful custom-domain add",
  },
  "services.domainAddError": {
    message: "{name} 추가 실패",
    description: "Toast on a failed custom-domain add",
  },
  "services.domainAddConflict": {
    message: "다른 서비스에서 이미 사용 중인 도메인입니다: {name}",
    description:
      "Toast when a custom-domain add is rejected because the host is registered on another service (409)",
  },
  "services.domainAddConflictHolder": {
    message:
      "이 도메인은 이미 {service} 서비스에서 사용 중입니다. 해당 서비스에서 삭제한 후 다시 시도하세요.",
    description:
      "Inline error in the Add Custom Domain dialog when another service in the workspace already holds the domain (Render's sentence); {service} is that service's name, linked to its page",
  },
  "services.domainAddReserved": {
    message: "플랫폼 예약 호스트 이름입니다: {name}",
    description:
      "Toast when a custom-domain add is rejected because the host is a platform-owned name (400)",
  },
  "services.domainAddOwnPlatformHost": {
    message:
      "{name} 도메인은 이 서비스의 플랫폼 서브도메인이므로 사용자 지정 도메인으로 추가할 수 없습니다",
    description:
      "Toast when a custom-domain add names the service's own platform subdomain (400 CUSTOM_DOMAIN_OWN_PLATFORM_HOST, w4/558)",
  },
  "services.domainAddPaymentRequired": {
    message:
      "{name} 도메인을 추가하면 플랜에 포함된 사용자 지정 도메인 수를 초과합니다. 추가하려면 결제 수단을 등록하세요.",
    description:
      "Inline error in the Add Custom Domain dialog when the add would be charged past the plan's included custom domains and the workspace has no payment method (402 payment_info_required, w33/m919); followed by an Open Billing link",
  },
  "services.domainLimitBanner": {
    message:
      "워크스페이스 플랜에 포함된 {customDomains}을(를) {used} 사용했습니다.",
    description:
      "Render's Custom Domains usage line once every included domain is used (w4/m967); {used} is the bold 'N / N', {customDomains} the linked domainLimitDocsLink",
  },
  "services.domainLimitBannerExtra": {
    message:
      "워크스페이스 플랜에 포함된 {customDomains}을(를) {used} 사용했으며, {extra}개를 추가로 사용 중입니다.",
    description:
      "Usage line with domains past the plan while bex charges none for them (w4/m967); {extra} is how many more, bold",
  },
  "services.domainLimitBannerExtraPriced": {
    message:
      "워크스페이스 플랜에 포함된 {customDomains}을(를) {used} 사용했으며, {extra}개를 각각 월 {price}에 추가로 사용 중입니다.",
    description:
      "Usage line with domains past the plan and their price (w4/m967); {price} is a dollar amount like $0.175, bold",
  },
  "services.domainLimitDocsLink": {
    message: "커스텀 도메인",
    description:
      "Link text inside the custom-domain usage line, to the custom domains docs (w4/m967)",
  },
  "services.domainLimitHelp": {
    message: "커스텀 도메인 사용량 안내",
    description:
      "Accessible name of the help button beside the custom-domain usage line (w4/m967)",
  },
  "services.domainLimitWorkspace": {
    message: "이 워크스페이스",
    description:
      "Popover title when the workspace's name is not loaded (w4/m967)",
  },
  "services.domainLimitServicesHeading": {
    message: "다음 서비스에 커스텀 도메인이 있습니다:",
    description:
      "Custom-domain popover: heading of the list of services that have custom domains (w4/m967)",
  },
  "services.domainLimitServiceCount_other": {
    message: "(도메인 {count}개)",
    description:
      "Custom-domain popover: how many custom domains a listed service has (w4/m967)",
  },
  "services.domainLimitMoreServices": {
    message: "외 다른 서비스",
    description:
      "Custom-domain popover: shown after the first ten services (w4/m967)",
  },
  "services.domainLimitPrice": {
    message: "추가 커스텀 도메인은 월 {price}입니다.",
    description:
      "Custom-domain popover: what each domain past the plan costs; {price} is a dollar amount, bold (w4/m967)",
  },
  "services.domainLimitUpgrade": {
    message:
      "더 많은 도메인을 포함하려면 워크스페이스 플랜을 업그레이드하세요.",
    description: "Custom-domain popover on Hobby and Pro (w4/m967)",
  },
  "services.domainAdditionalChargesTitle": {
    message: "추가 요금",
    description:
      "Add Custom Domain dialog: heading of Render's Additional Charges box (w4/m967)",
  },
  "services.domainAdditionalCharges": {
    message:
      "워크스페이스 플랜에 포함된 커스텀 도메인을 {used} 사용했습니다. 이 도메인을 추가하면 월 {price}이 청구됩니다.",
    description:
      "Add Custom Domain dialog: the domain about to be added will be charged; {used} is the bold 'N / N', {price} a dollar amount (w4/m967)",
  },
  "services.domainRefusedPayment": {
    message:
      "커스텀 도메인을 더 추가하려면 워크스페이스에 결제 수단이 필요합니다.",
    description:
      "Replaces the Add button when an add would need a payment method (PAYMENT_METHOD_REQUIRED, w4/m967); followed by an Open Billing link",
  },
  "services.domainRefusedBilling": {
    message:
      "지금은 워크스페이스에 추가 커스텀 도메인 요금을 청구할 수 없습니다.",
    description:
      "Replaces the Add button when billing refuses an add (BILLING_BLOCKED, w4/m967); followed by an Open Billing link",
  },
  "services.domainRefusedPaymentAdmin": {
    message:
      "커스텀 도메인을 더 추가하려면 먼저 워크스페이스에 카드를 추가하세요.",
    description:
      "Popover of a refused Add Custom Domain button, to a billing manager: a payment method is needed (w4/m967)",
  },
  "services.domainRefusedPaymentMember": {
    message:
      "커스텀 도메인을 더 추가하려면 워크스페이스 관리자에게 결제 수단 추가를 요청하세요.",
    description:
      "Popover of a refused Add Custom Domain button, to a member who cannot manage billing (w4/m967)",
  },
  "services.domainRefusedPaymentCta": {
    message: "카드 추가",
    description:
      "Button in the refused-add popover that opens Billing to add a card (w4/m967)",
  },
  "services.domainRefusedBillingAdmin": {
    message:
      "지금은 워크스페이스에 추가 커스텀 도메인 요금을 청구할 수 없습니다. 결제 설정을 확인하거나, 문제가 계속되면 {support}하세요.",
    description:
      "Popover of a refused Add Custom Domain button under billing enforcement, to a billing manager (w4/m967)",
  },
  "services.domainRefusedBillingMember": {
    message:
      "지금은 워크스페이스에 추가 커스텀 도메인 요금을 청구할 수 없습니다. 워크스페이스 관리자에게 결제 설정 확인을 요청하세요.",
    description:
      "Popover of a refused Add Custom Domain button under billing enforcement, to a member (w4/m967)",
  },
  "services.domainRefusedBillingCta": {
    message: "결제 보기",
    description:
      "Button in the refused-add popover that opens Billing (w4/m967)",
  },
  "services.domainDeletePairSuccess": {
    message: "{name} 및 {sibling} 제거됨",
    description:
      "Toast on a custom-domain delete that also removed its auto-paired sibling (w4/618)",
  },
  "services.domainDeleteSuccess": {
    message: "{name} 제거됨",
    description: "Toast on a successful custom-domain delete",
  },
  "services.domainDeleteError": {
    message: "{name} 제거 실패",
    description: "Toast on a failed custom-domain delete",
  },
  "services.domainPropagateNote": {
    message: "DNS와 TLS 인증서는 백그라운드에서 전파됩니다.",
    description:
      "Toast description after a custom-domain add (async convergence)",
  },
  "services.domainDnsSubdomainGuidance": {
    message:
      "DNS 제공업체의 {zone} 영역에 이 레코드를 만드세요. 호스트는 해당 영역을 기준으로 한 상대 값입니다. 레코드가 확인되면 도메인 확인과 TLS 인증서 발급이 자동으로 진행됩니다.",
    description:
      "Guidance line above the DNS record for a subdomain — names the zone Host is relative to (w4/092)",
  },
  "services.domainDnsWildcardChallenge": {
    message:
      "와일드카드 도메인에는 이 레코드도 필요합니다. bex가 도메인의 TLS 인증서를 발급하고 갱신할 수 있게 합니다.",
    description:
      "Above a wildcard custom domain's second DNS record, its _acme-challenge CNAME (w4/m326; Render's docs say it enables certificate issuance and renewal)",
  },
  "services.domainDnsApexFallback": {
    message:
      "ALIAS/ANAME 또는 CNAME 플래트닝을 사용할 수 없나요? 대신 @에 대해 이 A 레코드를 만드세요. 루트 도메인이 bex 로드 밸런서 IP를 가리키게 됩니다.",
    description:
      "A-record fallback under an apex domain's DNS instructions, shown with the one committed edge address, bex's load balancer IP, as Render's DNS pages name 216.24.57.1 (w4/740)",
  },
  "services.domainDnsAaaaHint": {
    message:
      "트래픽과 인증서 검증이 bex에 도달하도록 도메인의 기존 AAAA(IPv6) 레코드를 모두 삭제하세요.",
    description:
      "Under every custom domain's DNS records: Render's DNS guides tell tenants to remove existing AAAA records (w6/237; the bex-domains CLI skill says the same)",
  },
  "services.domainDnsCaaHint": {
    message:
      "도메인에 CAA 레코드가 있다면 bex의 인증 기관인 Let's Encrypt(letsencrypt.org)와 Google Trust Services(pki.goog)에 대한 레코드를 추가하세요. 와일드카드 도메인에는 각각에 대한 issuewild 레코드도 필요합니다.",
    description:
      "Under every custom domain's DNS records: the CAA values bex's two certificate authorities need, as Render's custom-domains page names its own (w21/m618; the bex-domains CLI skill says the same)",
  },
  "services.domainDnsApexGuidance": {
    message:
      "루트(apex) 도메인에는 일반 CNAME을 사용할 수 없습니다. {zone} 영역에 이 ALIAS/ANAME(또는 CNAME 플래트닝) 레코드를 만드세요(@는 영역의 루트를 의미합니다). 레코드가 확인되면 도메인 확인과 TLS가 자동으로 진행되며, bex가 www ↔ 루트 리디렉션도 설정해 줍니다.",
    description:
      "Guidance line above the DNS record for an apex domain — names the zone Host is relative to (w4/092)",
  },
  "services.domainRecordType": {
    message: "유형",
    description: "Label for the DNS record type field (CNAME/ALIAS)",
  },
  "services.domainRecordHost": {
    message: "호스트",
    description: "Label for the DNS record host/name field",
  },
  "services.domainRecordTarget": {
    message: "대상",
    description: "Label for the DNS record target/value field",
  },
  "services.domainCopyHost": {
    message: "{domain}의 {type} 호스트 복사",
    description: "Accessible label for copying a DNS host field",
  },
  "services.domainCopyTarget": {
    message: "{domain}의 {type} 대상 복사",
    description: "Accessible label for copying a DNS target/value field",
  },
  "services.domainDnsUnavailable": {
    message: "DNS 대상이 아직 없습니다. 서비스가 실행되면 다시 확인하세요.",
    description: "Shown when the backend couldn't derive the DNS record target",
  },
  "services.domainCopied": {
    message: "클립보드에 복사했습니다",
    description: "Toast when a DNS record value is copied",
  },
  "services.domainCopyError": {
    message: "클립보드에 복사하지 못했습니다",
    description: "Toast when copying a DNS record value fails",
  },
  "services.domainRedirectsTo": {
    message: "리디렉션 대상: {canonical}",
    description:
      "Note under an auto-paired sibling domain showing its canonical redirect target",
  },
  "services.domainVerifySuccess": {
    message: "{name} 확인됨",
    description:
      "Toast when Verify verified the domain (Render's words, w4/m968)",
  },
  "services.domainVerifyError": {
    message: "{name}을(를) 확인하지 못했습니다. 다시 시도하시겠어요?",
    description:
      "Toast when Verify on an unverified domain failed (Render's words, w4/m968)",
  },
  "services.platformSubdomainTitle": {
    message: "플랫폼 서브도메인",
    description: "Settings tab platform-subdomain section title",
  },
  "services.platformSubdomainDescription": {
    message:
      "활성화하면 모든 사용자 지정 도메인과 함께 서비스가 플랫폼 서브도메인에서도 계속 접근할 수 있습니다. 사용자 지정 도메인으로만 제공하려면 비활성화하세요.",
    description: "Settings tab platform-subdomain section description",
  },
  "services.platformSubdomainEnabled": {
    message: "사용",
    description: "Platform-subdomain toggle label when the subdomain is active",
  },
  "services.platformSubdomainDisabled": {
    message: "사용 안 함",
    description:
      "Platform-subdomain toggle label when the subdomain is disabled",
  },
  "services.platformSubdomainPending": {
    message: "서비스가 실행되면 플랫폼 URL이 할당됩니다.",
    description: "Platform-subdomain state when the service has no URL yet",
  },
  "services.platformSubdomainReachable": {
    message: "서비스는 {url}에서 접근할 수 있습니다.",
    description:
      'Line under the platform-subdomain switch while the subdomain is on; {url} is the platform URL, a link (Render\'s "Your service is reachable at <url>.", w4/844)',
  },
  "services.platformSubdomainNotReachable": {
    message: "서비스는 {url}에서 접근할 수 없습니다.",
    description:
      'Line under the platform-subdomain switch while the subdomain is off; {url} is the platform URL, still a link (Render\'s "Your service is not reachable at <url>.", w4/844)',
  },
  "services.platformSubdomainToggleLabel": {
    message: "플랫폼 서브도메인 전환",
    description: "Accessible label for the platform-subdomain Switch",
  },
  "services.platformSubdomainNeedsCustomDomain": {
    message:
      "플랫폼 서브도메인을 제거하기 전에 사용자 지정 도메인을 추가하세요.",
    description:
      'Hint beside the platform-subdomain switch when the service has no custom domain, Render\'s "Add a custom domain before removing the Render subdomain." (w4/m965)',
  },
  "services.platformSubdomainDisableTitle": {
    message: "플랫폼 서브도메인 비활성화",
    description:
      'Title and confirm button of the typed confirmation that turns the platform subdomain off, Render\'s "Disable Render Subdomain" (w4/m965)',
  },
  "services.platformSubdomainEnableTitle": {
    message: "플랫폼 서브도메인 활성화",
    description:
      'Title and confirm button of the typed confirmation that turns the platform subdomain back on, Render\'s "Enable Render Subdomain" (w4/m965)',
  },
  "services.platformSubdomainDisableBody": {
    message:
      "이 서비스는 {url}에서 공용 인터넷으로 접근할 수 없게 됩니다. bex는 모든 사용자 지정 도메인의 트래픽을 계속 처리합니다.",
    description:
      "Body of the disable confirmation; {url} is the platform URL, or platformSubdomainItsSubdomain when the service has none yet (w4/m965)",
  },
  "services.platformSubdomainEnableBody": {
    message: "{url}에서 서비스로 향하는 공용 인터넷 트래픽을 다시 시작합니다.",
    description:
      "Body of the enable confirmation; {url} is the platform URL, or platformSubdomainItsSubdomain when the service has none yet (w4/m965)",
  },
  "services.platformSubdomainSudoPrompt": {
    message: "확인하려면 아래에 다음을 입력하세요: {phrase}",
    description:
      "Prompt naming Render's exact 'sudo subdomain <type> <name>' phrase (rendered bold by SudoCommandField)",
  },
  "services.platformSubdomainItsSubdomain": {
    message: "플랫폼 서브도메인",
    description:
      "Stands in for {url} in the platform-subdomain confirmation bodies when the service has no URL yet",
  },
  "services.subdomainPolicyEnabled": {
    message: "{name}의 플랫폼 서브도메인을 활성화했습니다.",
    description:
      'Toast after the platform subdomain is enabled; {name} is the service name (Render\'s "Render subdomain has been enabled for <name>.", w4/844)',
  },
  "services.subdomainPolicyDisabled": {
    message: "{name}의 플랫폼 서브도메인을 비활성화했습니다.",
    description:
      'Toast after the platform subdomain is disabled; {name} is the service name (Render\'s "Render subdomain has been disabled for <name>.", w4/844)',
  },
  "services.subdomainPolicyEnableError": {
    message:
      "플랫폼 서브도메인을 활성화하는 중 오류가 발생했습니다. 다시 시도하세요.",
    description:
      "Inline error under the platform-subdomain switch when enabling fails and the server gave no reason (w4/844)",
  },
  "services.subdomainPolicyDisableError": {
    message:
      "플랫폼 서브도메인을 비활성화하는 중 오류가 발생했습니다. 다시 시도하세요.",
    description:
      "Inline error under the platform-subdomain switch when disabling fails and the server gave no reason (w4/844)",
  },
  "services.maintenanceModeTitle": {
    message: "유지 관리 모드",
    description: "Settings tab maintenance-mode section title",
  },
  "services.maintenanceModeDescription": {
    message:
      "서비스를 일시 중지하지 않고 유지 관리 페이지 뒤로 오프라인 상태로 전환합니다. 파드는 계속 실행되며 공개 트래픽만 리디렉션됩니다.",
    description: "Settings tab maintenance-mode section description",
  },
  "services.maintenanceModeEnabled": {
    message: "사용",
    description: "Maintenance-mode toggle label when active",
  },
  "services.maintenanceModeDisabled": {
    message: "사용 안 함",
    description: "Maintenance-mode toggle label when inactive",
  },
  "services.maintenanceModeSwitchHint": {
    message:
      "이 서비스가 제공하는 모든 호스트가 유지 관리 페이지로 응답합니다.",
    description: "Maintenance-mode section hint text next to the switch",
  },
  "services.maintenanceModePaidOnly": {
    message: "유지 관리 모드는 유료 인스턴스에서만 사용할 수 있습니다.",
    description:
      "Footer of a Free web service's Maintenance Mode section, beside the Paid badge and Upgrade (Render's words, w1/m1126)",
  },
  "services.paidOnlyBadge": {
    message: "유료",
    description:
      "Badge in the footer of a Free service's paid-only Settings section (Render's PAID badge, w1/m1126)",
  },
  "services.paidOnlyUpgrade": {
    message: "업그레이드",
    description:
      "Button in the footer of a Free service's paid-only Settings section that opens its Compute page (Render's words, w1/m1126)",
  },
  "services.gatedFeature": {
    message: "제한된 기능",
    description:
      "Accessible name of the lock inside a Settings field that the service's plan does not allow (Render's GatedInput, w1/m1126)",
  },
  "services.maintenanceModeToggleLabel": {
    message: "유지 관리 모드 전환",
    description: "Accessible label for the maintenance-mode Switch",
  },
  "services.maintenanceModeUriLabel": {
    message: "사용자 지정 유지 관리 페이지 URL",
    description: "Label for the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriPlaceholder": {
    message: "https://status.example.com/maintenance (선택 사항)",
    description: "Placeholder for the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriHint": {
    message:
      "기본 페이지 대신 이 페이지를 가져와 제공합니다. 비워 두면 bex의 기본 유지 관리 페이지를 사용합니다. 이 서비스 자체의 URL을 가리키면 안 됩니다.",
    description: "Hint text under the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriEdit": {
    message: "유지 관리 페이지 URL 편집",
    description:
      "Accessible label for the maintenance-page URL edit-pencil button",
  },
  "services.maintenanceModeEnableAction": {
    message: "유지 관리 모드 사용",
    description: "Confirm-dialog action button for enabling maintenance mode",
  },
  "services.confirmMaintenanceModeTitle": {
    message: "유지 관리 모드를 사용하시겠습니까?",
    description: "Confirm-dialog title for enabling maintenance mode",
  },
  "services.confirmMaintenanceModeBody": {
    message:
      "비활성화할 때까지 {name} 서비스의 모든 방문자에게 유지 관리 페이지가 표시됩니다. 서비스의 파드는 계속 실행됩니다.",
    description: "Confirm-dialog body for enabling maintenance mode",
  },
  "services.maintenanceModeEnabledSuccess": {
    message: "유지 관리 모드를 사용 설정했습니다.",
    description: "Toast on successfully enabling maintenance mode",
  },
  "services.maintenanceModeDisabledSuccess": {
    message: "유지 관리 모드를 해제했습니다.",
    description: "Toast on successfully disabling maintenance mode",
  },
  "services.maintenancePageSavedSuccess": {
    message: "유지 관리 페이지를 저장했습니다.",
    description: "Toast on saving only the custom maintenance page URL",
  },
  "services.maintenancePageClearedSuccess": {
    message: "기본 유지 관리 페이지로 복원했습니다.",
    description: "Toast on clearing the custom maintenance page URL",
  },
  "services.maintenanceModeError": {
    message: "유지 관리 모드를 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast on failed setMaintenanceMode mutation",
  },
  "services.edgeCachingTitle": {
    message: "엣지 캐싱",
    description: "Settings tab edge-caching section title (Render parity)",
  },
  "services.edgeCachingDescription": {
    message:
      "정적 콘텐츠를 엣지에서 제공하여 성능을 높이고 서비스 부하를 줄입니다.",
    description:
      "Settings tab edge-caching section description (Render's words, w1/m1127)",
  },
  "services.edgeCachingFileTypesLabel": {
    message: "캐시 가능한 파일 유형",
    description: "Edge-caching radio group label",
  },
  "services.edgeCachingFileTypesHelp": {
    message:
      "bex가 서비스에 대해 캐시할 수 있는 파일 유형을 지정합니다. {header} 헤더로 이 동작을 세밀하게 조정할 수 있습니다.",
    description:
      "Help under the Cacheable File Types label (Render's words with bex for Render, w1/m1127); {header} is the code-formatted Cache-Control header name",
  },
  "services.edgeCachingFileTypesEdit": {
    message: "캐시 가능한 파일 유형 편집",
    description:
      "Accessible label for the Cacheable File Types edit-pencil button",
  },
  "services.edgeCachingOptionNone": {
    message: "없음",
    description: "Edge-caching option: no-cache profile",
  },
  "services.edgeCachingOptionNoneDesc": {
    message: "엣지 캐싱을 끄고 모든 콘텐츠를 서비스에서 직접 제공합니다.",
    description:
      "Edge-caching no-cache option description in the open list (Render's words)",
  },
  "services.edgeCachingOptionStatic": {
    message: "일반 정적 파일",
    description: "Edge-caching option: origin-controlled profile",
  },
  "services.edgeCachingOptionStaticDesc": {
    message:
      "이미지나 PDF처럼 일반적으로 정적인 파일 유형만 캐시합니다. JS와 CSS는 포함하지만 HTML과 JSON은 포함하지 않습니다.",
    description:
      "Edge-caching origin-controlled option description in the open list (Render's words)",
  },
  "services.edgeCachingOptionAll": {
    message: "모든 파일(고급)",
    description:
      "Edge-caching option: origin-controlled-all profile (Render's words)",
  },
  "services.edgeCachingOptionAllDesc": {
    message:
      "Cache-Control 또는 Set-Cookie 헤더로 막지 않는 한 이 서비스의 모든 응답을 캐시합니다.",
    description:
      "Edge-caching origin-controlled-all option description in the open list (Render's words)",
  },
  "services.edgeCachingPaidOnly": {
    message: "엣지 캐싱은 유료 인스턴스에서만 사용할 수 있습니다.",
    description:
      "Footer of a Free web service's Edge Caching section, beside the Paid badge and Upgrade (Render's words, w1/m1126)",
  },
  "services.edgeCachingLastPurged": {
    message: "마지막으로 비운 시각",
    description:
      "Label of the row beside Purge cache that says when the edge cache was last purged (Render's words, w1/m1127)",
  },
  "services.edgeCachingLastPurgedHelp": {
    message:
      "캐시를 비우면 캐시된 파일이 즉시 무효화되어 최신 콘텐츠가 표시됩니다. 핫픽스 후나 콘텐츠가 오래되었을 때 유용합니다.",
    description: "Tooltip on the Last purged label (Render's words, w1/m1127)",
  },
  "services.edgeCachingLastPurgedNever": {
    message: "없음",
    description:
      "Last purged value when nothing has purged the cache since caching was turned on (Render's words)",
  },
  "services.edgeCachingLastPurgedBy": {
    message: "{time}, {member}",
    description:
      'Last purged value after a member purged the cache or deployed by hand: {time} is a relative time such as "2 minutes ago", {member} the member\'s avatar and email',
  },
  "services.edgeCachingSaved": {
    message: "엣지 캐싱을 업데이트했습니다.",
    description: "Toast on successful setCacheProfile mutation",
  },
  "services.edgeCachingError": {
    message: "엣지 캐싱을 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast on failed setCacheProfile mutation",
  },
  "services.edgeCachingPurgeAction": {
    message: "캐시 비우기",
    description: "Edge-caching purge button and confirm action",
  },
  "services.edgeCachingPurgeConfirmTitle": {
    message: "엣지 캐시를 비우시겠습니까?",
    description: "Confirm-dialog title for purging the edge cache",
  },
  "services.edgeCachingPurgeConfirmBody": {
    message:
      "이 작업은 엣지에서 캐시된 모든 파일을 제거하여 사용자가 최신 콘텐츠를 받도록 합니다. 이 작업은 되돌릴 수 없습니다.",
    description:
      "Confirm-dialog body for purging the edge cache (Render's words)",
  },
  "services.edgeCachingPurgeConfirmAction": {
    message: "확인 후 비우기",
    description: "Primary button of the purge confirm dialog (Render's words)",
  },
  "services.edgeCachingPurged": {
    message: "캐시 비우기를 시작했습니다.",
    description: "Toast on successful purgeServiceCache mutation",
  },
  "services.edgeCachingPurgeError": {
    message: "캐시를 비우지 못했습니다. 다시 시도하세요.",
    description: "Toast on failed purgeServiceCache mutation",
  },
  "services.edgeCachingEnableConfirmTitle": {
    message: "엣지 캐싱을 활성화할까요?",
    description:
      "Confirm-dialog title when enabling edge caching from no-cache",
  },
  "services.edgeCachingEnableConfirmHeaders": {
    message: "정적 자산은 앱의 Cache-Control 헤더에 따라 엣지에 캐시됩니다.",
    description:
      "First paragraph of the Enable edge caching? dialog (Render's words)",
  },
  "services.edgeCachingEnableConfirmRedeploy": {
    message: "재배포 시 캐시가 자동으로 비워집니다.",
    description:
      "Second paragraph of the Enable edge caching? dialog (Render's words)",
  },
  "services.edgeCachingEnableConfirmOrigin": {
    message: "캐시된 응답은 애플리케이션 서버에 도달하지 않습니다.",
    description:
      "Third paragraph of the Enable edge caching? dialog: Render's one sentence of its Note on Logs and Metrics that is true of bex, whose request logs and metrics still count cached hits (w1/m1127)",
  },
  "services.edgeCachingEnableConfirmAction": {
    message: "확인",
    description:
      "Primary button of the Enable edge caching? dialog (Render's words); the choice is then saved with Save changes",
  },
  "services.edgeCachingPendingActivate": {
    message: "다음 배포에서 유료 컴퓨팅 플랜이 적용된 후 활성화됩니다.",
    description:
      "Notice when an edge-caching profile is saved while the service still runs Free awaiting a paid-plan deploy",
  },
  "services.edgeCachingPendingStop": {
    message:
      "다음 배포에서 Free 플랜이 적용되기 전까지 엣지 캐싱이 계속 활성화됩니다.",
    description:
      "Notice when a paid-running service with active edge caching has a saved downgrade to Free",
  },
  "services.runtimeLabel": {
    message: "런타임",
    description: "Settings runtime select label",
  },
  "services.runtimeNote": {
    message:
      "런타임을 변경하면 서비스가 다시 빌드되고 재배포됩니다. 네이티브 런타임은 아래의 빌드 명령과 시작 명령을 사용합니다.",
    description: "Note beside the Settings runtime select",
  },
  "services.runtimePlaceholder": {
    message: "런타임 선택",
    description:
      "Settings runtime select placeholder for a legacy service with no runtime recorded",
  },
  "services.runtimeSave": {
    message: "런타임 저장",
    description: "Settings runtime save button",
  },
  "services.runtimeSaving": {
    message: "저장하는 중…",
    description: "Settings runtime save button while the mutation is in flight",
  },
  "services.runtimeConfirmTitle": {
    message: "런타임을 변경하시겠습니까? 새 런타임: {runtime}",
    description: "Confirm-dialog title for changing a service's runtime",
  },
  "services.runtimeConfirmBody": {
    message:
      "서비스가 {runtime} 런타임으로 다시 빌드되고 재배포됩니다. 새 배포가 시작됩니다.",
    description: "Confirm-dialog body for changing a service's runtime",
  },
  "services.runtimeConfirmAction": {
    message: "런타임 변경",
    description: "Confirm-dialog action for changing a service's runtime",
  },
  "services.runtimeSaved": {
    message: "런타임을 업데이트했습니다. 새 배포가 시작되었습니다.",
    description: "Toast on successful setRuntime mutation",
  },
  "services.runtimeError": {
    message: "런타임을 변경하지 못했습니다. 다시 시도하세요.",
    description: "Toast on failed setRuntime mutation without a server message",
  },
  "services.maintenanceModeBannerTitle": {
    message: "유지 관리 모드가 켜져 있습니다",
    description: "Service-detail header banner title while in maintenance",
  },
  "services.maintenanceModeBannerBody": {
    message:
      "방문자에게 이 서비스 대신 유지 관리 페이지가 표시됩니다. 파드는 계속 실행 중이며, 정상 서비스를 재개하려면 설정에서 유지 관리 모드를 해제하세요.",
    description: "Service-detail header banner body while in maintenance",
  },
  "services.autoDeployDisabledTitle": {
    message: "의도치 않은 배포를 막기 위해 Auto-Deploy가 비활성화되었습니다.",
    description:
      "Service-detail header banner title when a rollback or specific-commit deploy turned auto-deploy off (Render parity)",
  },
  "services.autoDeployDisabledRollback": {
    message: "이 서비스는 이전 배포로 롤백되었습니다.",
    description: "Banner body after a dashboard rollback",
  },
  "services.autoDeployDisabledManualDeploy": {
    message: "이 서비스는 특정 커밋으로 배포되었습니다.",
    description: "Banner body after a dashboard deploy of a specific commit",
  },
  "services.autoDeployDisabledSettings": {
    message: "Auto-Deploy 설정",
    description: "Banner button to the Deploy section of Settings",
  },
  "services.deployTitle": {
    message: "배포",
    description: "Cron job Settings tab: Deploy section title (Render parity)",
  },
  "services.deployDescription": {
    message: "이 Cron Job이 실행되는 방식입니다.",
    description: "Cron job Settings tab: Deploy section description",
  },
  "services.deploySuccess": {
    message: "Cron Job 설정을 저장했습니다.",
    description: "Toast after updateCronJob succeeds",
  },
  "services.cronScheduleSaved": {
    message: "다음 실행부터 새 스케줄이 적용됩니다.",
    description:
      "Toast description after saving a cron job's schedule alone: the next run follows it, nothing deploys (w4/593)",
  },
  "services.cronCommandSaved": {
    message:
      "새 명령을 적용하는 배포가 진행 중이며, 이후 실행부터 새 명령이 사용됩니다.",
    description:
      "Toast description after saving a cron job's command: the save rolls a deploy that applies it (w4/593)",
  },
  "services.deployError": {
    message: "Cron Job 설정을 저장하지 못했습니다. 다시 시도하세요.",
    description: "Toast after updateCronJob fails",
  },
  "services.deployRefreshFailed": {
    message:
      "Cron Job 설정이 저장되었지만 이 페이지를 새로 고치지 못했습니다. 다시 시도하거나 페이지를 새로고침하여 저장된 설정을 확인하세요.",
    description:
      "Warning after a cron save committed but its authoritative re-read failed; the save must not be retried or reported as failed (w4/276)",
  },
  "services.deployRefreshPending": {
    message:
      "설정이 저장되었습니다. 추가로 편집하기 전에 최신 정보를 불러오는 중입니다.",
    description:
      "Reason shown while cron rows stay unwritable after a committed save whose refresh failed (w4/276)",
  },
  "services.deployScheduleLabel": {
    message: "스케줄",
    description: "Cron job Settings tab: Deploy section schedule field label",
  },
  "services.cronScheduleHelp": {
    message: "{link}으로 지정하는 명령 실행 일정입니다.",
    description:
      "Cron schedule field help text with a link to Wikipedia's cron expression section",
  },
  "services.cronScheduleHelpLink": {
    message: "cron 표현식",
    description:
      "Link text inside services.cronScheduleHelp pointing to Wikipedia's cron expression section",
  },
  "services.deploySchedulePlaceholder": {
    message: "*/5 * * * *",
    description: "Cron job Deploy section: schedule input placeholder",
  },
  "services.deployScheduleEdit": {
    message: "스케줄 편집",
    description: "Accessible label for the cron schedule edit button",
  },
  "services.deployCommandEdit": {
    message: "명령 편집",
    description: "Accessible label for the cron command edit button",
  },
  "services.cronScheduleNeverFires": {
    message:
      "이 스케줄은 실행되지 않습니다. 일과 월이 일치하는 날짜가 없습니다(예: 31 2는 2월 31일).",
    description:
      "Cron schedule validation error when the schedule parses but no date ever matches (w4/197)",
  },
  "services.deployScheduleError": {
    message: "0 * * * *와 같은 올바른 5개 필드 cron 표현식을 입력하세요.",
    description: "Cron job Deploy section: schedule validation error",
  },
  "services.deployScheduleRequired": {
    message: "스케줄은 필수입니다.",
    description: "Cron job Deploy section: schedule required validation error",
  },
  "services.deployCommandLabel": {
    message: "명령",
    description: "Cron job Settings tab: Deploy section command field label",
  },
  "services.deployCommandPlaceholder": {
    message: "예: python script.py",
    description: "Cron job Deploy section: command input placeholder",
  },
  "services.deployCommandHint": {
    message:
      "선택 사항: Dockerfile의 CMD 및 ENTRYPOINT 명령을 다른 명령으로 덮어써 서비스를 시작합니다.",
    description: "Cron job Deploy section: command field help text",
  },
  "services.deployCommandNativeHint": {
    message: "주기적으로 실행할 명령입니다.",
    description:
      "Cron job Deploy section: command field help text for a native-runtime cron, whose command is its start command (w8/m69)",
  },
  "services.deployCommandRequired": {
    message: "명령은 필수입니다.",
    description:
      "Cron job Deploy section: command required validation error for a native-runtime cron (w8/m69)",
  },
  "services.buildTitle": {
    message: "빌드",
    description:
      "Settings tab: Build card title, Render's split Build section (w5/m52)",
  },
  "services.buildDescription": {
    message: "bex가 저장소에서 서비스를 빌드하는 방식을 구성합니다.",
    description: "Settings tab: Build card description",
  },
  "services.deploySectionTitle": {
    message: "배포",
    description:
      "Settings tab: Deploy card title, Render's split Deploy section (w5/m52)",
  },
  "services.deploySectionDescription": {
    message: "bex가 서비스를 배포하고 실행하는 방식을 구성합니다.",
    description: "Settings tab: Deploy card description",
  },
  "services.buildDeploySourceLabel": {
    message: "소스",
    description: "Build & Deploy: repo field label",
  },
  "services.buildDeploySourceHint": {
    message:
      "이 서비스를 빌드하는 Git 저장소입니다. 연결된 저장소 중 하나를 선택하거나 저장소 URL을 붙여 넣으세요.",
    description: "Build & Deploy: Source (repo) field help text (w5/m54)",
  },
  "services.buildDeploySourcePlaceholder": {
    message: "https://github.com/owner/repo",
    description: "Build & Deploy: Source combobox input placeholder",
  },
  "services.buildDeploySourceEdit": {
    message: "소스 편집",
    description: "Accessible label for the Source edit-pencil button",
  },
  "services.buildDeploySourceConfirmTitle": {
    message: "소스를 전환하시겠습니까? 새 소스: {value}",
    description: "Build & Deploy: Source-change confirm dialog title",
  },
  "services.buildDeployBranchLabel": {
    message: "브랜치",
    description: "Build & Deploy: branch field label",
  },
  "services.buildDeployBranchHint": {
    message: "빌드하고 배포할 Git 브랜치입니다.",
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
    message: "브랜치 편집",
    description: "Build & Deploy: branch edit-button aria label",
  },
  "services.buildDeployBranchConfirmTitle": {
    message: '브랜치를 변경하시겠습니까? 새 브랜치: "{value}"',
    description: "Build & Deploy: branch confirm-dialog title",
  },
  "services.buildDeployRootDirLabel": {
    message: "루트 디렉터리",
    description: "Build & Deploy: root-directory field label",
  },
  "services.buildDeployRootDirOptional": {
    message: "선택 사항",
    description:
      "Build & Deploy: badge next to the Root Directory label (Render parity)",
  },
  "services.buildDeployRootDirHint": {
    message:
      "설정하면 저장소 루트 대신 이 디렉터리에서 명령이 실행됩니다. 이 디렉터리 밖의 코드 변경은 빌드 필터의 포함 경로와 일치하지 않는 한 자동 배포를 트리거하지 않습니다. 모노레포에서 가장 많이 사용합니다.",
    description: "Build & Deploy: root-directory field help text",
  },
  "services.buildDeployRootDirPlaceholder": {
    message: "예: backend",
    description: "Build & Deploy: root-directory input placeholder",
  },
  "services.buildDeployEdit": {
    message: "루트 디렉터리 편집",
    description: "Build & Deploy: accessible label for the edit-pencil button",
  },
  "services.buildDeployCancel": {
    message: "취소",
    description: "Build & Deploy: root-directory inline-edit cancel button",
  },
  "services.verifyRootDirTitle": {
    message: "설정 확인",
    description:
      "Verify Settings dialog title opened when changing Root Directory (Render parity, w35/m1081)",
  },
  "services.verifyRootDirDescription": {
    message:
      "아래 설정은 루트 디렉터리를 기준으로 적용됩니다. 필요에 따라 설정을 검토하고 업데이트하세요.",
    description:
      "Verify Settings dialog description explaining fields run relative to the root directory (Render parity, w35/m1081)",
  },
  "services.verifyRootDirSubmit": {
    message: "필드 업데이트",
    description:
      "Primary submit button label in the Root Directory Verify Settings dialog (Render parity, w35/m1081)",
  },
  "services.buildDeploySuccess": {
    message: "루트 디렉터리를 업데이트했습니다.",
    description: "Toast after setRootDir succeeds",
  },
  "services.buildDeployError": {
    message: "루트 디렉터리를 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast after setRootDir fails",
  },
  "services.sourceUpdateSuccess": {
    message: "소스를 업데이트했습니다.",
    description:
      "Toast after a repository, branch, or image source update saves without triggering a deploy (e.g. suspended service or unbuilt build source)",
  },
  "services.sourceUpdateDeploying": {
    message: "소스를 업데이트했습니다. 새 배포를 시작합니다.",
    description:
      "Toast after Update Source saves and immediately triggers a new deploy",
  },
  "services.sourceUpdateError": {
    message: "소스를 업데이트하지 못했습니다. 다시 시도하세요.",
    description:
      "Fallback toast when a source update fails without a server reason",
  },
  "services.sourceImageTitle": {
    message: "이미지",
    description:
      "Settings section heading for a service deployed from an image",
  },
  "services.sourceBuildDescription": {
    message: "{type}의 빌드 소스",
    description:
      "Settings Source row help for a repository or linked build source",
  },
  "services.sourceCredentialLabel": {
    message: "자격 증명",
    description:
      "Settings Image section: the registry credential used by the service",
  },
  "services.sourceNoCredentials": {
    message: "자격 증명 없음",
    description: "Settings Image section: no registry credential is attached",
  },
  "services.sourceImageDescription": {
    message: "{type}의 이미지 소스",
    description:
      "Settings' Source card description for an image-backed service ({type} = the service-type badge label, e.g. Web Service; Render's Settings > Image > Source help text: 'The image source for your <userFacingType>', without a full stop, w1/234)",
  },
  "services.sourceDialogDescription": {
    message:
      "Git 리포지토리, 기존 빌드 소스 또는 Docker 이미지를 선택하세요. 제출하면 새 배포가 시작됩니다.",
    description:
      "Update Source dialog description for non-static services (Render parity)",
  },
  "services.sourceDialogDescriptionStatic": {
    message:
      "이 Static Site의 기반이 될 Git 리포지토리를 선택하세요. 제출하면 새 배포가 시작됩니다.",
    description:
      "Update Source dialog description for static sites (Render parity)",
  },
  "services.sourceMissing": {
    message: "구성되지 않음",
    description: "Source card fallback when no source value is available",
  },
  "services.sourceRepoAccessLostTitle": {
    message: "bex의 GitHub 앱이 이 저장소를 읽을 수 없습니다",
    description:
      "Settings → Source warning title: the GitHub App connected this service's repository and can no longer read it (repoAccessLost, w10/m490)",
  },
  "services.sourceRepoAccessLostBody": {
    message:
      "푸시가 더 이상 이 서비스를 배포하지 않습니다. 저장소가 다른 GitHub 계정으로 옮겨졌다면 그 계정에 GitHub 앱을 설치하세요. 그렇지 않다면 앱에 저장소 접근 권한을 다시 부여하세요.",
    description:
      "Settings → Source warning body: pushes stop reaching bex once the GitHub App loses the repository (moved to an account without the app, or the grant was revoked); what to do (w10/m490)",
  },
  "services.sourceEdit": {
    message: "편집",
    description: "Button opening the Update Source dialog",
  },
  "services.sourceDialogTitle": {
    message: "소스 업데이트",
    description: "Update Source dialog title",
  },
  "services.sourcePickerLabel": {
    message: "소스 선택",
    description: "Label above the source kind picker in Update Source",
  },
  "services.sourceBranchHint": {
    message: "브랜치를 선택하거나 목록에 없는 브랜치를 직접 입력하세요.",
    description: "Branch picker free-text fallback hint",
  },
  "services.sourceBranchEmpty": {
    message: "일치하는 브랜치가 없습니다. 브랜치 이름을 입력하세요.",
    description: "Empty state for the Update Source branch picker",
  },
  "services.sourceTabBuildSource": {
    message: "빌드 소스",
    description: "Update Source tab: build the service from a build source",
  },
  "services.sourceBuildSourceLabel": {
    message: "빌드 소스",
    description: "Source card and Update Source: build source field label",
  },
  "services.sourceBuildSourceBuildsFrom": {
    message: "빌드 원본",
    description:
      "Source card: the repository or image the linked build source builds from",
  },
  "services.sourceBuildSourceEmpty": {
    message:
      "이 워크스페이스에는 아직 빌드 소스가 없습니다. API 또는 MCP로 빌드 소스를 만든 다음 여기서 서비스를 연결하세요.",
    description: "Update Source build source tab: empty state",
  },
  "services.sourceBuildSourceLoadError": {
    message:
      "이 워크스페이스의 빌드 소스를 불러오지 못했습니다. 대화 상자를 닫고 다시 시도하세요.",
    description: "Update Source build source tab: the list failed to load",
  },
  "services.sourceBuildSourcePlaceholder": {
    message: "빌드 소스 선택",
    description: "Update Source build source picker placeholder",
  },
  "services.sourceBuildSourceStartHint": {
    message:
      "이 빌드 소스는 네이티브 런타임을 사용하므로 서비스에 자체 시작 명령이 필요합니다.",
    description:
      "Update Source: why a native-runtime build source needs a start command",
  },
  "services.sourceBuildCommandOptionalHint": {
    message:
      "선택 사항입니다. 비워 두면 리포지토리의 파일이 그대로 게시됩니다.",
    description:
      "Update Source static-site Build Command helper: build command is optional",
  },
  "services.sourcePublishDirectoryRequired": {
    message: "게시 디렉터리를 입력하세요.",
    description:
      "Update Source static-site Publish Directory validation error when blank",
  },
  "services.sourceDeploy": {
    message: "배포",
    description:
      "Primary submit button in Update Source for Git and Build Source tabs",
  },
  "services.sourceDeploying": {
    message: "배포 중",
    description:
      "In-flight submit button label in Update Source for Git and Build Source tabs",
  },
  "services.sourceConnect": {
    message: "연결",
    description:
      "Primary submit button in Update Source for the Existing Image tab",
  },
  "services.sourceConnecting": {
    message: "연결 중",
    description:
      "In-flight submit button label in Update Source for the Existing Image tab",
  },
  "services.startCommandLabel": {
    message: "시작 명령",
    description: "Build & Deploy: native-runtime start-command label",
  },
  "services.dockerCommandLabel": {
    message: "Docker 명령",
    description: "Build & Deploy: Docker CMD override label (Render wording)",
  },
  "services.startCommandHint": {
    message: "빌드가 성공한 후 이 서비스를 시작하는 명령입니다.",
    description: "Build & Deploy: native start-command help text",
  },
  "services.dockerCommandHint": {
    message:
      "Dockerfile의 CMD를 재정의합니다. 비워 두면 이미지의 기본 명령을 사용합니다.",
    description: "Build & Deploy: Docker Command help text",
  },
  "services.startCommandConfirmEmpty": {
    message: "기본 명령",
    description: "Build & Deploy: empty command phrase in confirmation title",
  },
  "services.startCommandPlaceholder": {
    message: "예: npm start",
    description: "Build & Deploy: start-command input placeholder",
  },
  "services.startCommandEdit": {
    message: "시작 명령 편집",
    description: "Build & Deploy: accessible command edit button label",
  },
  "services.dockerCommandEdit": {
    message: "Docker 명령 편집",
    description: "Build & Deploy: accessible Docker Command edit button label",
  },
  "services.dockerCommandPlaceholder": {
    message: "예: bin/server",
    description: "Build & Deploy: Docker Command input placeholder",
  },
  "services.startCommandConfirmTitle": {
    message: "시작 명령을 변경하시겠습니까? 새 명령: {value}",
    description: "Build & Deploy: command-change confirmation title",
  },
  "services.dockerCommandConfirmTitle": {
    message: "Docker 명령을 변경하시겠습니까? 새 명령: {value}",
    description: "Build & Deploy: Docker Command confirmation title",
  },
  "services.startCommandConfirmBody": {
    message:
      "서비스가 새 명령으로 재배포됩니다. 진행 중인 요청은 이전 인스턴스가 교체되기 전에 완료됩니다.",
    description: "Build & Deploy: command-change confirmation body",
  },
  "services.startCommandConfirmBodyNeverLive": {
    message:
      "서비스가 새 명령으로 배포됩니다. 아직 서비스 중인 것이 없으며, 배포가 성공하면 라이브가 됩니다.",
    description:
      "Deploy: command change confirm body for a service that has never gone live (w4/548)",
  },
  "services.startCommandSuccess": {
    message: "시작 명령을 업데이트했습니다.",
    description: "Toast after setStartCommand succeeds",
  },
  "services.startCommandError": {
    message: "시작 명령을 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast after setStartCommand fails",
  },
  "services.dockerCommandSuccess": {
    message: "Docker 명령을 업데이트했습니다.",
    description:
      "Toast after a Dockerfile or Existing Image service's Docker Command is saved",
  },
  "services.dockerCommandError": {
    message: "Docker 명령을 업데이트하지 못했습니다. 다시 시도하세요.",
    description:
      "Toast when saving a Dockerfile or Existing Image service's Docker Command fails",
  },
  "services.buildCommandLabel": {
    message: "빌드 명령",
    description:
      "Build & Deploy: build-command field label (all service types' settings + the New Service form)",
  },
  "services.buildCommandHint": {
    message:
      "서비스를 빌드하는 명령입니다(예: npm run build). 비워 두면 런타임 기본값을 사용합니다.",
    description:
      "Build & Deploy: build-command help text — shown for every service type, so it must not assume static-site output",
  },
  "services.buildCommandConfirmEmpty": {
    message: "런타임 기본값",
    description:
      "Build & Deploy: empty build-command phrase in confirmation title",
  },
  "services.buildCommandBlank": {
    message: "비워 둘 수 없습니다",
    description:
      "Build & Deploy: inline error when a non-static service's build command is saved blank (Render's \"Cannot be blank\")",
  },
  "services.buildCommandPlaceholder": {
    message: "npm run build",
    description: "Build & Deploy: build-command input placeholder",
  },
  "services.buildCommandEdit": {
    message: "빌드 명령 편집",
    description: "Build & Deploy: accessible build-command edit button label",
  },
  "services.buildCommandConfirmTitle": {
    message: "빌드 명령을 변경하시겠습니까? 새 명령: {value}",
    description: "Build & Deploy: build-command change confirmation title",
  },
  "services.buildCommandConfirmBody": {
    message:
      "서비스가 새 빌드 명령으로 재배포됩니다. 기존 요청은 이전 인스턴스가 교체되기 전에 모두 처리됩니다.",
    description: "Build & Deploy: build-command change confirmation body",
  },
  "services.buildCommandConfirmBodyNeverLive": {
    message:
      "서비스가 새 빌드 명령으로 빌드되고 배포됩니다. 아직 서비스 중인 것이 없으며, 배포가 성공하면 라이브가 됩니다.",
    description:
      "Build & Deploy: build-command change confirm body for a service that has never gone live (w4/548)",
  },
  "services.buildCommandConfirmBodyStatic": {
    message:
      "새 빌드 명령으로 다시 빌드가 시작됩니다. 새 빌드가 성공적으로 게시될 때까지 사이트는 현재 게시된 버전을 계속 제공합니다.",
    description:
      "Build & Deploy: static-site build-command change confirmation body (atomic publish, no instances)",
  },
  "services.buildCommandConfirmBodyCron": {
    message:
      "새 빌드 명령으로 다시 빌드가 시작됩니다. 새 빌드가 성공하면 이후 예약 실행에 새 빌드가 사용됩니다.",
    description:
      "Build & Deploy: cron-job build-command change confirmation body (no long-running instances to drain)",
  },
  "services.staticBuildConfirmBodyNeverLive": {
    message:
      "이 변경 사항으로 빌드가 시작됩니다. 사이트는 아직 게시되지 않았으며, 이 빌드가 성공하면 라이브가 됩니다.",
    description:
      "Build & Deploy: a static site's build-command or root-directory change confirm body when the site has never been published (w4/548)",
  },
  "services.buildCommandSuccess": {
    message: "빌드 명령을 업데이트했습니다.",
    description: "Toast after setBuildCommand succeeds",
  },
  "services.buildCommandError": {
    message: "빌드 명령을 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast after setBuildCommand fails",
  },
  "services.dockerfilePathLabel": {
    message: "Dockerfile 경로",
    description: "Build & Deploy: Dockerfile-path field label",
  },
  "services.dockerfilePathHint": {
    message:
      "루트 디렉터리를 기준으로 한 Dockerfile 경로입니다. 비워 두면 Dockerfile을 사용합니다.",
    description: "Build & Deploy: Dockerfile-path help text",
  },
  "services.dockerfilePathConfirmEmpty": {
    message: "기본 Dockerfile",
    description: "Build & Deploy: empty Dockerfile-path confirmation phrase",
  },
  "services.dockerfilePathPlaceholder": {
    message: "예: docker/Dockerfile.prod",
    description: "Build & Deploy: Dockerfile-path input placeholder",
  },
  "services.dockerfilePathEdit": {
    message: "Dockerfile 경로 편집",
    description: "Build & Deploy: accessible Dockerfile-path edit label",
  },
  "services.dockerfilePathConfirmTitle": {
    message: "Dockerfile 경로를 변경하시겠습니까? 새 경로: {value}",
    description: "Build & Deploy: Dockerfile-path confirmation title",
  },
  "services.dockerfilePathConfirmBody": {
    message:
      "서비스가 선택한 Dockerfile로 다시 빌드되고, 생성된 이미지가 배포됩니다.",
    description: "Build & Deploy: Dockerfile-path confirmation body",
  },
  "services.dockerfilePathSuccess": {
    message: "Dockerfile 경로를 업데이트했습니다.",
    description: "Toast after setDockerfilePath succeeds",
  },
  "services.dockerfilePathError": {
    message: "Dockerfile 경로를 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast after setDockerfilePath fails",
  },
  "services.dockerContextLabel": {
    message: "Docker 빌드 컨텍스트 디렉터리",
    description: "Build & Deploy: Docker build context field label (w8/m128)",
  },
  "services.dockerContextHint": {
    message:
      "루트 디렉터리를 기준으로 한 빌드 컨텍스트입니다. 비워 두면 루트 디렉터리를 사용합니다.",
    description: "Build & Deploy: Docker build context help text",
  },
  "services.dockerContextConfirmEmpty": {
    message: "루트 디렉터리",
    description:
      "Build & Deploy: empty Docker build context confirmation phrase",
  },
  "services.dockerContextPlaceholder": {
    message: "예: .",
    description: "Build & Deploy: Docker build context input placeholder",
  },
  "services.dockerContextEdit": {
    message: "Docker 빌드 컨텍스트 디렉터리 편집",
    description: "Build & Deploy: accessible Docker build context edit label",
  },
  "services.dockerContextConfirmTitle": {
    message:
      "Docker 빌드 컨텍스트 디렉터리를 변경하시겠습니까? 새 디렉터리: {value}",
    description: "Build & Deploy: Docker build context confirmation title",
  },
  "services.dockerContextConfirmBody": {
    message:
      "서비스가 새 빌드 컨텍스트로 다시 빌드되고, 생성된 이미지가 배포됩니다.",
    description: "Build & Deploy: Docker build context confirmation body",
  },
  "services.dockerContextSuccess": {
    message: "Docker 빌드 컨텍스트 디렉터리를 업데이트했습니다.",
    description: "Toast after setDockerContext succeeds",
  },
  "services.dockerContextError": {
    message:
      "Docker 빌드 컨텍스트 디렉터리를 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast after setDockerContext fails",
  },
  "services.buildFilterLabel": {
    message: "빌드 필터",
    description: "Build & Deploy: label for the build-filters editor",
  },
  "services.buildFilterHint": {
    message:
      "git push로 일치하는 파일이 변경될 때만 배포를 트리거합니다. 경로는 루트 디렉터리를 설정해도 저장소 루트를 기준으로 한 glob 패턴입니다(예: src/**, **/*.md).",
    description: "Build & Deploy: help text for the build-filters editor",
  },
  "services.buildFilterIncludedTitle": {
    message: "포함 경로",
    description: "Build & Deploy: title for the included-paths list",
  },
  "services.buildFilterIncludedHint": {
    message:
      "변경된 파일이 이 중 하나와 일치할 때만 push로 배포되며, 루트 디렉터리 밖의 파일도 마찬가지입니다. 비워 두면 루트 디렉터리 안의 모든 경로가 포함됩니다.",
    description: "Build & Deploy: help text for the included-paths list",
  },
  "services.buildFilterIncludedPlaceholder": {
    message: "예: src/**",
    description: "Build & Deploy: placeholder for an included-path input",
  },
  "services.buildFilterAddIncluded": {
    message: "포함 경로 추가",
    description: "Build & Deploy: add-row button for the included-paths list",
  },
  "services.buildFilterRemoveIncluded": {
    message: "포함 경로 제거",
    description: "Build & Deploy: remove-row label for an included path",
  },
  "services.buildFilterIgnoredTitle": {
    message: "무시 경로",
    description: "Build & Deploy: title for the ignored-paths list",
  },
  "services.buildFilterIgnoredHint": {
    message:
      "변경된 파일이 이 중 하나와 일치하면 포함 경로와도 일치하더라도 배포가 트리거되지 않습니다.",
    description: "Build & Deploy: help text for the ignored-paths list",
  },
  "services.buildFilterIgnoredPlaceholder": {
    message: "예: docs/**",
    description: "Build & Deploy: placeholder for an ignored-path input",
  },
  "services.buildFilterAddIgnored": {
    message: "무시 경로 추가",
    description: "Build & Deploy: add-row button for the ignored-paths list",
  },
  "services.buildFilterRemoveIgnored": {
    message: "무시 경로 제거",
    description: "Build & Deploy: remove-row label for an ignored path",
  },
  "services.buildPathTooLong": {
    message: "최대 512바이트",
    description:
      "Inline error under a Root Directory, Dockerfile Path, Docker Build Context or Build Filter pattern over the server's 512-byte limit; a Chinese character is 3 bytes (w21/045)",
  },
  "services.buildPathControlChar": {
    message: "제어 문자나 탭을 포함할 수 없습니다",
    description:
      "Inline error under a build path or Build Filter pattern with a control character (w21/045)",
  },
  "services.buildPathBackslash": {
    message: "경로 구분자로 \\ 대신 /를 사용하세요",
    description:
      "Inline error under a build path or Build Filter pattern with a backslash (w21/045)",
  },
  "services.buildPathAbsolute": {
    message: "저장소 기준 상대 경로여야 하며 /로 시작할 수 없습니다",
    description:
      "Inline error under a build path or Build Filter pattern that starts with / (w21/045)",
  },
  "services.buildPathDotDot": {
    message: "저장소 내부에 있어야 합니다. .. 세그먼트를 사용할 수 없습니다",
    description:
      "Inline error under a build path or Build Filter pattern with a .. segment (w21/045)",
  },
  "services.buildPathEmptySegment": {
    message:
      "빈 세그먼트를 포함할 수 없습니다. //와 끝의 /를 사용할 수 없습니다",
    description:
      "Inline error under a Dockerfile Path or Docker Build Context with an empty path segment; the Root Directory normalizes these away (w21/045)",
  },
  "services.buildFilterUnclosedClass": {
    message: "[가 ]로 닫히지 않았습니다",
    description:
      "Inline error under a Build Filter glob with an unclosed character class (w21/045)",
  },
  "services.healthCheckPathSlash": {
    message: "/로 시작해야 하며, 포트만 확인하려면 비워 두세요",
    description:
      "Inline error under a Health Check Path that does not start with / (w21/045)",
  },
  "services.buildFilterSave": {
    message: "빌드 필터 저장",
    description: "Build & Deploy: save button for the build-filters editor",
  },
  "services.buildFilterSuccess": {
    message: "빌드 필터를 업데이트했습니다.",
    description: "Toast after setBuildFilter succeeds",
  },
  "services.buildFilterError": {
    message: "빌드 필터를 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast after setBuildFilter fails",
  },
  "services.preDeployLabel": {
    message: "사전 배포 명령",
    description: "Build & Deploy: label for the pre-deploy command field",
  },
  "services.preDeployHint": {
    message:
      "새 이미지가 트래픽을 처리하기 전에 한 번 실행됩니다(예: 데이터베이스 마이그레이션). 0이 아닌 코드로 종료되면 배포가 실패하고 이전 버전이 계속 라이브 상태로 유지됩니다.",
    description: "Build & Deploy: help text for the pre-deploy command field",
  },
  "services.preDeployPaidOnly": {
    message: "사전 배포 명령은 유료 인스턴스에서만 사용할 수 있습니다.",
    description:
      "Tooltip on the lock of a Free service's Pre-Deploy Command field, and the create form's note under it (Render's words; paid web services, private services and background workers, w8/m131, w1/m1126)",
  },
  "services.preDeployPlaceholder": {
    message: "예: npm run migrate",
    description: "Build & Deploy: placeholder for the pre-deploy command input",
  },
  "services.preDeployEdit": {
    message: "사전 배포 명령 편집",
    description:
      "Build & Deploy: accessible label for the pre-deploy edit-pencil button",
  },
  "services.healthCheckPathConfirmTitle": {
    message: "헬스 체크 경로를 변경하시겠습니까? 새 값: {value}",
    description:
      "Settings: Health Check Path change confirmation title (w4/616)",
  },
  "services.healthCheckPathConfirmEmpty": {
    message: "TCP 확인",
    description:
      "Settings: empty Health Check Path phrase in its confirmation title",
  },
  "services.maxShutdownDelayConfirmTitle": {
    message: "최대 종료 지연 시간을 {value}초로 변경하시겠습니까?",
    description:
      "Settings: Max shutdown delay change confirmation title (w4/616)",
  },
  "services.preDeployConfirmTitle": {
    message: "사전 배포 명령을 변경하시겠습니까? 새 명령: {value}",
    description:
      "Settings: Pre-Deploy Command change confirmation title (w4/616)",
  },
  "services.preDeployConfirmEmpty": {
    message: "사전 배포 명령 없음",
    description:
      "Settings: empty Pre-Deploy Command phrase in its confirmation title",
  },
  "services.settingRedeployConfirmBody": {
    message:
      "서비스가 새 설정으로 재배포됩니다. 진행 중인 요청은 이전 인스턴스가 교체되기 전에 완료됩니다.",
    description:
      "Settings: confirmation body for a setting whose save starts a deploy (w4/616)",
  },
  "services.settingRedeployConfirmBodyNeverLive": {
    message:
      "서비스가 새 설정으로 배포됩니다. 아직 서비스 중인 것이 없으며, 배포가 성공하면 라이브가 됩니다.",
    description:
      "Settings: deploying-setting confirmation body for a service that has never gone live (w4/616)",
  },
  "services.preDeployConfirmBody": {
    message:
      "서비스가 재배포되며, 새 릴리스가 라이브가 되기 전에 새 명령이 실행됩니다. 진행 중인 요청은 이전 인스턴스가 교체되기 전에 완료됩니다.",
    description:
      "Settings: Pre-Deploy Command change confirmation body (w4/616)",
  },
  "services.preDeployConfirmBodyNeverLive": {
    message:
      "서비스가 배포되며, 릴리스가 라이브가 되기 전에 새 명령이 실행됩니다. 아직 서비스 중인 것이 없으며, 배포가 성공하면 라이브가 됩니다.",
    description:
      "Settings: Pre-Deploy Command confirmation body for a service that has never gone live (w4/616)",
  },
  "services.preDeploySuccess": {
    message: "사전 배포 명령을 업데이트했습니다. 새 배포가 시작되었습니다.",
    description: "Toast after setPreDeployCommand succeeds",
  },
  "services.preDeployError": {
    message: "사전 배포 명령을 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast after setPreDeployCommand fails",
  },
  "services.autoDeployLabel": {
    message: "자동 배포",
    description: "Build & Deploy: label for the auto-deploy toggle",
  },
  "services.autoDeployOnCommit": {
    message: "커밋 시",
    description:
      "Auto-Deploy select option: redeploy on every matching git push (Render's autoDeployTrigger 'commit', w5/m53)",
  },
  "services.autoDeployAfterChecks": {
    message: "CI 검사 통과 후",
    description:
      "Auto-Deploy select option: redeploy a pushed commit once all its GitHub checks pass (Render's autoDeployTrigger 'checksPass', w1/m181)",
  },
  "services.autoDeployOn": {
    message: "켜짐",
    description:
      "Auto-Deploy select option for a Build-Source-linked service: deploy whenever a new build of the Build Source succeeds",
  },
  "services.autoDeployOff": {
    message: "꺼짐",
    description:
      "Auto-Deploy select option: never redeploy on push (Render's autoDeployTrigger 'off')",
  },
  "services.autoDeployEdit": {
    message: "자동 배포 편집",
    description:
      "Accessible label for the Auto-Deploy select's edit-pencil button",
  },
  "services.autoDeployViaGitHub": {
    message:
      "추적 중인 브랜치에 push하면 GitHub 앱을 통해 자동으로 재배포됩니다.",
    description:
      "Build & Deploy: source indicator when the connected GitHub App installation grants THIS repo (pushDeliveryMethod github_app)",
  },
  "services.autoDeployViaWebhook": {
    message:
      "이 저장소의 수동 git 웹훅이 이 설치의 BEX_WEBHOOK_SECRET으로 구성된 경우에만 push 시 재배포됩니다.",
    description:
      "Build & Deploy: source indicator when the GitHub App cannot deliver a push for this repo — no connection, another git host, or a repo the installation does not grant (pushDeliveryMethod manual_webhook)",
  },
  "services.autoDeployUnavailable": {
    message:
      "이 저장소에서는 자동 배포를 실행할 수 없습니다. GitHub가 bex로 push 이벤트를 보내지 않습니다. GitHub 앱을 통해 저장소를 연결하거나 Deploy Hook으로 배포를 트리거하세요.",
    description:
      "Build & Deploy: source indicator when no push can reach bex for this repo — the GitHub App does not cover it and this install rejects the shared manual webhook key (pushDeliveryMethod unavailable, w4/483)",
  },
  "services.autoDeployDeliveryUnknown": {
    message:
      "추적 중인 브랜치에 대한 push가 bex에 전달되는 방식을 확인하는 중… 이 상태가 계속되면 GitHub에 연결할 수 없어 전달 방식을 확인할 수 없는 것입니다.",
    description:
      "Build & Deploy: source indicator while the per-repo push-delivery check is loading or returned unknown (GitHub unreachable) — states the uncertainty instead of naming a mechanism (w6/m99)",
  },
  "services.autoDeployOnSuccess": {
    message: "자동 배포를 켰습니다.",
    description: "Toast after enabling auto-deploy",
  },
  "services.autoDeployChecksSuccess": {
    message: "이제 자동 배포는 CI 검사가 통과할 때까지 기다립니다.",
    description: "Toast after choosing After CI Checks Pass",
  },
  "services.autoDeployOffSuccess": {
    message: "자동 배포를 껐습니다.",
    description: "Toast after disabling auto-deploy",
  },
  "services.autoDeployError": {
    message: "자동 배포를 변경하지 못했습니다. 다시 시도하세요.",
    description: "Toast after setAutoDeploy fails",
  },
  "services.deployHookTitle": {
    message: "Deploy Hook",
    description: "Settings tab: secret Deploy Hook section title",
  },
  "services.deployHookDescription": {
    message: "비밀 URL 하나로 CI에서 배포를 트리거합니다.",
    description: "Settings tab: Deploy Hook section description",
  },
  "services.deployHookURLLabel": {
    message: "Deploy Hook URL",
    description: "Accessible label for the secret Deploy Hook URL field",
  },
  "services.deployHookReveal": {
    message: "Deploy Hook URL 표시",
    description: "Accessible label for the reveal-secret button",
  },
  "services.deployHookHide": {
    message: "Deploy Hook URL 숨기기",
    description: "Accessible label for the hide-secret button",
  },
  "services.deployHookCopy": {
    message: "Deploy Hook URL 복사",
    description: "Accessible label for the Deploy Hook copy button",
  },
  "services.deployHookCopied": {
    message: "Deploy Hook URL을 복사했습니다.",
    description: "Toast after copying the Deploy Hook URL",
  },
  "services.deployHookCopyError": {
    message: "Deploy Hook URL을 복사하지 못했습니다.",
    description: "Toast after Deploy Hook URL clipboard failure",
  },
  "services.deployHookSecretHint": {
    message:
      "이 URL을 비밀로 유지하세요. URL을 가진 사람은 누구나 API 키 없이 이 서비스를 배포할 수 있습니다.",
    description: "Security warning below the Deploy Hook URL",
  },
  "services.deployHookRegenerate": {
    message: "Hook 재생성",
    description: "Deploy Hook rotation button",
  },
  "services.deployHookRegenerateTitle": {
    message: "Deploy Hook을 재생성하시겠습니까?",
    description: "Deploy Hook rotation confirmation title",
  },
  "services.deployHookRegenerateWarning": {
    message:
      "현재 URL은 즉시 작동하지 않게 됩니다. 이 URL을 사용하는 모든 CI 시스템, Cron Job, 연동을 업데이트하세요.",
    description: "Deploy Hook rotation confirmation warning",
  },
  "services.deployHookCancel": {
    message: "취소",
    description: "Deploy Hook rotation confirmation cancel button",
  },
  "services.deployHookRegenerateConfirm": {
    message: "재생성",
    description: "Deploy Hook rotation confirmation action",
  },
  "services.deployHookRegenerated": {
    message:
      "Deploy Hook을 재생성했습니다. 이전 URL은 더 이상 작동하지 않습니다.",
    description: "Toast after successful Deploy Hook rotation",
  },
  "services.deployHookRegenerateError": {
    message: "Deploy Hook을 재생성하지 못했습니다. 다시 시도하세요.",
    description: "Toast after Deploy Hook rotation fails",
  },
  "services.deployHookLoadError": {
    message: "Deploy Hook URL을 불러오지 못했습니다.",
    description: "Deploy Hook section query error",
  },
  "services.colType": {
    message: "유형",
    description: "Services table column header (service type)",
  },
  "services.typeWeb": {
    message: "Web Service",
    description: "Service-type badge: an HTTP service exposed at a URL",
  },
  "services.typePrivate": {
    message: "Private Service",
    description:
      "Service-type badge: an HTTP service reachable only in-cluster",
  },
  "services.typeWorker": {
    message: "Background Worker",
    description: "Service-type badge: runs with no HTTP port/URL",
  },
  "services.typeCron": {
    message: "Cron Job",
    description: "Service-type badge: runs a command on a schedule",
  },
  "services.typeStatic": {
    message: "Static Site",
    description:
      "Service-type badge: built output served from the object-store origin",
  },
  "services.staticTitle": {
    message: "Static Site",
    description:
      "Settings section title for a static site's publish dir + edge rules",
  },
  "services.staticDescription": {
    message:
      "게시되는 출력 디렉터리와 이를 제공할 때 적용되는 엣지 규칙입니다.",
    description: "Static Site settings section description",
  },
  "services.staticEdgeRulesHint": {
    message: "리디렉션/리라이트와 응답 헤더에는 별도의 페이지가 있습니다:",
    description:
      "Settings hint pointing at the dedicated Redirects/Rewrites + Headers pages",
  },
  "services.staticCancel": {
    message: "취소",
    description: "Cancel an inline edit",
  },
  "services.publishPathEscapes": {
    message:
      "이 경로는 저장소 밖으로 벗어납니다. 게시 디렉터리는 루트 디렉터리를 기준으로 해석되므로 .. 세그먼트를 제거하세요.",
    description:
      "Inline error under a repo-backed static site's publish directory whose .. segments leave the checkout (w21/050)",
  },
  "services.publishPathControlChar": {
    message: "제어 문자나 줄 바꿈을 포함할 수 없습니다",
    description:
      "Inline error under a static site's publish directory with a control character (w21/050)",
  },
  "services.publishPathLabel": {
    message: "게시 디렉터리",
    description: "Label for a static site's publishPath",
  },
  "services.publishPathPlaceholder": {
    message: "dist",
    description: "Placeholder for the publish directory input",
  },
  "services.publishPathEdit": {
    message: "게시 디렉터리 편집",
    description:
      "Accessible label for the publish-directory edit-pencil button",
  },
  "services.publishPathHint": {
    message:
      "사이트 루트로 제공되는 빌드 출력 디렉터리입니다(예: dist, build, public). 변경하면 사이트가 다시 게시됩니다.",
    description: "Help text under the publish directory field",
  },
  "services.publishPathSaved": {
    message: "게시 디렉터리를 업데이트했습니다",
    description: "Toast after saving a static site's publishPath",
  },
  "services.publishPathRepublishNote": {
    message: "사이트가 곧 다시 게시됩니다.",
    description: "Toast description after changing publishPath",
  },
  "services.publishPathError": {
    message: "게시 디렉터리를 업데이트하지 못했습니다",
    description: "Error toast for a failed publishPath change",
  },
  "services.routesTitle": {
    message: "리디렉션 및 리라이트",
    description: "Title for the static-site routes editor",
  },
  "services.routesHint": {
    message:
      "순서대로 일치 여부를 확인하며 처음 일치하는 규칙이 적용됩니다. 리디렉션은 301을 반환하고, 리라이트는 다른 경로를 제공합니다(SPA 폴백은 /*를 /index.html로 리라이트). :name 세그먼트는 경로 세그먼트 하나를 캡처합니다(예: /blog/posts/:postid → /blog/:postid).",
    description: "Help text for the routes editor",
  },
  "services.routeAdd": {
    message: "규칙 추가",
    description: "Add a route rule",
  },
  "services.routeType": {
    message: "작업",
    description: "Route action column (Redirect or Rewrite)",
  },
  "services.routeSource": {
    message: "소스",
    description: "Route source-path column",
  },
  "services.routeDestination": {
    message: "대상",
    description: "Route destination-path column",
  },
  "services.routeRewrite": {
    message: "리라이트",
    description: "Route type: rewrite",
  },
  "services.routeRedirect": {
    message: "리디렉션",
    description: "Route type: redirect",
  },
  "services.routeTypeAria": {
    message: "규칙 {n} 작업",
    description:
      "A route rule's action select (aria-label), named by its row as Remove rule {n} is (w4/541)",
  },
  "services.routeSourceAria": {
    message: "규칙 {n} 소스",
    description:
      "A route rule's source field (aria-label), named by its row (w4/541)",
  },
  "services.routeDestinationAria": {
    message: "규칙 {n} 대상",
    description:
      "A route rule's destination field (aria-label), named by its row (w4/541)",
  },
  "services.routeMoveUp": {
    message: "규칙 {n} 위로 이동",
    description: "Move a route rule higher in priority order (aria-label)",
  },
  "services.routeMoveDown": {
    message: "규칙 {n} 아래로 이동",
    description: "Move a route rule lower in priority order (aria-label)",
  },
  "services.routeRemove": {
    message: "규칙 {n} 제거",
    description: "Remove a route rule (aria-label)",
  },
  "services.routesLimitReached": {
    message: "최대 {max}개 규칙 한도에 도달했습니다.",
    description:
      "Helper note shown when the static-site routes editor reaches the 100-rule limit",
  },
  "services.routesLimitExceeded": {
    message:
      "규칙은 최대 {max}개까지 허용됩니다. 저장하려면 초과 규칙을 제거하세요.",
    description:
      "Inline error blocking Save when a static-site routes draft exceeds the 100-rule limit",
  },
  "services.routesSave": {
    message: "경로 저장",
    description: "Save the routes list",
  },
  "services.staticRuleRequired": {
    message: "필수 항목",
    description: "Inline error under an empty static-site rule field (w4/145)",
  },
  "services.staticRulePathSlash": {
    message: "/로 시작하는 경로여야 합니다",
    description:
      "Inline error under a static-site rule path that doesn't start with / (w4/145)",
  },
  "services.staticRuleExternalHost": {
    message:
      "고정된 호스트가 있는 일반 http(s) URL을 사용하세요(예: https://example.org/new)",
    description:
      "Inline error under a redirect destination that is an absolute URL without a literal host (w8/162)",
  },
  "services.staticRuleRewritePublicHost": {
    message:
      "사설, 루프백, 링크-로컬 또는 내부 주소가 아닌 공개적으로 접근 가능한 호스트여야 합니다",
    description:
      "Inline error under an external rewrite destination targeting a non-public or cluster-internal host (ADR103 #4)",
  },
  "services.staticRuleLocalPath": {
    message: "//host가 아닌 이 사이트 내의 경로여야 합니다",
    description:
      "Inline error under a redirect/rewrite destination that is a network-path reference (w4/145)",
  },
  "services.staticRuleDestinationPathOrUrl": {
    message: "경로 또는 http(s) URL이어야 합니다",
    description:
      "Inline error under a redirect/rewrite destination whose first segment reads as a scheme other than http(s), such as javascript: (w33/007)",
  },
  "services.staticRuleFixRows": {
    message: "저장하려면 표시된 행을 수정하세요.",
    description:
      "Note beside a disabled Save while a static-site rule row is invalid (w4/145)",
  },
  "services.staticRuleEmptyRow": {
    message: "저장하려면 빈 행을 채우거나 제거하세요.",
    description:
      "Note beside a disabled Save while a static-site rule row is still completely empty (w4/145)",
  },
  "services.staticRuleRow": {
    message: "{row}행:",
    description:
      "Prefix naming the 1-based rule row in a server refusal, replacing its zero-based wire index (w4/145)",
  },
  "services.staticRulePathTooLong": {
    message: "최대 2048바이트",
    description:
      "Inline error under an over-long static-site rule path; the server counts UTF-8 bytes, so a Chinese character is 3 (w4/402, w21/043)",
  },
  "services.staticRuleSourceRepeatsPlaceholder": {
    message: "각 :name은 소스에 한 번만 나올 수 있습니다",
    description:
      "Inline error under a redirect/rewrite source that declares the same :name placeholder twice (w21/043)",
  },
  "services.staticRuleUndeclaredPlaceholder": {
    message: "소스에 선언되지 않은 :name을 사용했습니다",
    description:
      "Inline error under a redirect/rewrite destination whose :name placeholder (other than :splat) the source never declares (w21/043)",
  },
  "services.staticRuleHeaderNameTooLong": {
    message: "최대 256자",
    description: "Inline error under an over-long header name (w4/402)",
  },
  "services.staticRuleHeaderNameInvalid": {
    message: "올바른 HTTP 헤더 이름이 아닙니다",
    description:
      "Inline error under a header name with characters a header name can't hold (w4/402)",
  },
  "services.staticRuleHeaderNameReserved": {
    message: "이 헤더는 서버에서 설정하며 재정의할 수 없습니다",
    description:
      "Inline error under a reserved header name such as Content-Length (w4/402)",
  },
  "services.staticRuleHeaderValueTooLong": {
    message: "최대 4096바이트",
    description: "Inline error under an over-long header value (w4/402)",
  },
  "services.staticRuleHeaderValueInvalid": {
    message: "헤더 값에 사용할 수 없는 문자가 포함되어 있습니다",
    description:
      "Inline error under a header value with a control character (w4/402)",
  },
  "services.staticRuleCookieDomain": {
    message: "공유 호스팅에서는 Set-Cookie로 Domain을 설정할 수 없습니다",
    description:
      "Inline error under a Set-Cookie value carrying a Domain attribute (w4/402)",
  },
  "services.staticRoutesSaved": {
    message: "경로를 업데이트했습니다",
    description: "Toast after saving routes",
  },
  "services.staticRoutesError": {
    message: "경로를 업데이트하지 못했습니다",
    description: "Error toast for a failed routes save",
  },
  "services.headersTitle": {
    message: "응답 헤더",
    description: "Title for the static-site custom-headers editor",
  },
  "services.headersHint": {
    message:
      "경로가 일치하는 응답에 추가되는 사용자 지정 응답 헤더입니다. Content-Length 같은 본문 프레이밍 및 연결 헤더는 서버에서 설정하며 재정의할 수 없습니다. Content-Encoding은 실제로 압축되어 저장된 파일에만 설정하세요.",
    description: "Help text for the headers editor",
  },
  "services.headerAdd": {
    message: "헤더 추가",
    description: "Add a custom header",
  },
  "services.headerPath": {
    message: "경로",
    description: "Header path column",
  },
  "services.headerName": {
    message: "이름",
    description: "Header name column",
  },
  "services.headerValue": {
    message: "값",
    description: "Header value column",
  },
  "services.headerPathAria": {
    message: "헤더 {n} 경로",
    description:
      "A header rule's path field (aria-label), named by its row as Remove header {n} is (w4/541)",
  },
  "services.headerNameAria": {
    message: "헤더 {n} 이름",
    description:
      "A header rule's name field (aria-label), named by its row (w4/541)",
  },
  "services.headerValueAria": {
    message: "헤더 {n} 값",
    description:
      "A header rule's value field (aria-label), named by its row (w4/541)",
  },
  "services.headerRemove": {
    message: "헤더 {n} 제거",
    description: "Remove a header (aria-label)",
  },
  "services.headersLimitReached": {
    message: "최대 {max}개 헤더 한도에 도달했습니다.",
    description:
      "Helper note shown when the static-site headers editor reaches the 100-header limit",
  },
  "services.headersLimitExceeded": {
    message:
      "헤더는 최대 {max}개까지 허용됩니다. 저장하려면 초과 헤더를 제거하세요.",
    description:
      "Inline error blocking Save when a static-site headers draft exceeds the 100-header limit",
  },
  "services.headersSave": {
    message: "헤더 저장",
    description: "Save the headers list",
  },
  "services.staticHeadersSaved": {
    message: "헤더를 업데이트했습니다",
    description: "Toast after saving headers",
  },
  "services.staticHeadersError": {
    message: "헤더를 업데이트하지 못했습니다",
    description: "Error toast for a failed headers save",
  },
  "services.typeUnknown": {
    message: "서비스",
    description: "Service-type badge fallback for an unrecognized type",
  },
  "services.cronRunColDuration": {
    message: "소요 시간",
    description:
      "Cron Runs page: the Duration column's header, and a row's duration for assistive tech (Render's DURATION, w3/m556)",
  },
  "services.cronRunStatusSucceeded": {
    message: "실행 성공",
    description:
      "Cron Runs page: a successful run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusFailed": {
    message: "실행 실패",
    description:
      "Cron Runs page: a failed run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusCanceled": {
    message: "취소됨",
    description:
      "Cron Runs page: a canceled run's status in its icon's tooltip, and its line when no one is named as canceling it (Render's text, w3/m556)",
  },
  "services.cronRunStatusInProgress": {
    message: "진행 중",
    description:
      "Cron Runs page: the status of a run that has not ended, started or not, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusLastSuccessful": {
    message: "마지막 성공 실행",
    description:
      "Cron Runs page: the newest successful run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunCancel": {
    message: "취소",
    description:
      "Cron Runs page: a run in progress's Cancel button, which cancels it at once (Render's text, w3/m556)",
  },
  "services.cronRunCancelError": {
    message: "Cron 실행을 취소하지 못했습니다.",
    description: "Toast after cron run cancellation fails",
  },
  "services.cronTriggerRun": {
    message: "실행 트리거",
    description: "Button that fires an immediate cron run (Render parity)",
  },
  "services.cronTriggerError": {
    message: "실행을 트리거하지 못했습니다. 잠시 후 다시 시도하세요.",
    description:
      "Toast, kept until dismissed, when Trigger Run fails and the server gave no message (Render's text, w3/m555)",
  },
  "services.cronTriggerForbidden": {
    message: "이 Cron Job을 실행할 권한이 없습니다.",
    description:
      "Toast, kept until dismissed, when Trigger Run is refused for permission (Render's text, w3/m555)",
  },
  "services.cronTriggerNoBuild": {
    message: "성공한 빌드가 없습니다. {deploys}에서 확인하세요.",
    description:
      "Tooltip of a disabled Trigger Run on a repo-backed cron job whose build never succeeded; {deploys} is a link to its Deploys page, named by services.navDeploys (Render's text, w3/m555)",
  },
  "services.cronTriggerSuspended": {
    message: "실행을 트리거하려면 이 Cron Job을 재개하세요.",
    description:
      "Tooltip of a disabled Trigger Run while the cron job is suspended, shown in the Runs page's empty states (Render's text, w3/m556)",
  },
  "services.cronRunsLoadMore": {
    message: "더 보기",
    description: "Cron run history pagination button",
  },
  "services.cronRunsLoadingMore": {
    message: "불러오는 중…",
    description: "Cron run history pagination busy label",
  },
  "services.cronRunsLoadError": {
    message: "Cron 실행 기록을 불러오지 못했습니다.",
    description: "Cron run history read error",
  },
  "services.cronRunsLoadFailed": {
    message:
      "죄송합니다. 이 Cron Job의 실행 기록을 불러오지 못했습니다. 새로고침 후 다시 시도해 보세요.",
    description:
      "Cron Runs page: the warning shown in place of the list when the runs could not be read (Render's text, w3/m556)",
  },
  "services.cronRunsSearchPlaceholder": {
    message: "Cron Job 실행 검색",
    description:
      "Cron Runs page: the search field's placeholder and name (Render's text, w3/m556)",
  },
  "services.cronRunsSearchClear": {
    message: "검색 지우기",
    description:
      "Cron Runs page: the search field's clear button, for assistive tech (w3/m556)",
  },
  "services.cronRunsColRun": {
    message: "실행",
    description:
      "Cron Runs page: the list's first column header, before the count (Render's RUN, w3/m556)",
  },
  "services.cronRunsColTrigger": {
    message: "트리거",
    description:
      "Cron Runs page: the Trigger column's header, and a row's trigger for assistive tech (Render's TRIGGER, w3/m556)",
  },
  "services.cronRunTitle": {
    message: "Cron Job 실행",
    description: "Cron Runs page: a run row's title (Render's text, w3/m556)",
  },
  "services.cronRunStartedAgo": {
    message: "{timestamp} 실행됨",
    description:
      'Cron Runs page: when a run started, under its title; {timestamp} is elapsed text like "2 hours ago" (Render\'s "Run 21h ago", w3/m556)',
  },
  "services.cronRunBy": {
    message: "{user}님이 실행",
    description:
      'Cron Runs page: after when a run started, the email of the user who triggered it (Render\'s "by <user>", w3/m556)',
  },
  "services.cronRunByYou": {
    message: "내가 실행",
    description:
      'Cron Runs page: after when a run started, when the viewer triggered it (Render\'s "by you", w3/m556)',
  },
  "services.cronRunCanceledBy": {
    message: "{user}님이 취소함",
    description:
      "Cron Runs page: a canceled run's line naming the email of the user who canceled it (Render's text, w3/m556)",
  },
  "services.cronRunCanceledByYou": {
    message: "내가 취소함",
    description:
      "Cron Runs page: a canceled run's line when the viewer canceled it (Render's \"Canceled by you\", w3/m556)",
  },
  "services.cronRunTriggerScheduled": {
    message: "예약됨",
    description:
      "Cron Runs page: the trigger of a run the schedule started (Render's text, w3/m556)",
  },
  "services.cronRunTriggerManual": {
    message: "수동",
    description:
      "Cron Runs page: the trigger of a run a user started (Render's text, w3/m556)",
  },
  "services.cronRunsNoMatchTitle": {
    message: "일치하는 결과가 없습니다",
    description:
      "Cron Runs page: title when the search matches none of the loaded runs (Render's text, w3/m556)",
  },
  "services.cronRunsNoMatchBody": {
    message: "찾는 항목이 없나요? 검색어를 바꾸거나 오타가 없는지 확인하세요.",
    description:
      "Cron Runs page: body when the search matches none of the loaded runs (Render's text, w3/m556)",
  },
  "services.cronRunsResetSearch": {
    message: "검색 초기화",
    description:
      "Cron Runs page: the button that clears a search that matched nothing (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyRecentTitle": {
    message: "이 Cron Job은 지난 90일 동안 실행되지 않았습니다.",
    description:
      "Cron Runs page: title when a cron job whose build succeeded lists no runs (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyRecentBody": {
    message: "수동으로 실행을 트리거하거나 다음 예약 실행을 기다리세요.",
    description:
      "Cron Runs page: body when a cron job whose build succeeded lists no runs, above Trigger Run (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyNeverTitle": {
    message: "이 Cron Job은 아직 실행되지 않았습니다.",
    description:
      "Cron Runs page: title when a cron job whose build never succeeded has no runs (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyNeverBody": {
    message:
      "첫 빌드가 완료되면 실행됩니다. 수동으로 실행을 트리거할 수도 있습니다.",
    description:
      "Cron Runs page: body when a cron job whose build never succeeded has no runs, above Trigger Run (Render's text, w3/m556)",
  },
  "services.cronRunsCount_other": {
    message: "실행 {count}건",
    description:
      "Cron Runs page: the list's count, for assistive tech, beside RUN (Render's \"30 runs\", w3/m556)",
  },
  "services.suspendCardDescription": {
    message:
      "서비스를 일시 중지하면 서비스가 종료되고 트래픽 처리가 중단됩니다. URL과 인증서는 유지되며 언제든지 재개할 수 있습니다.",
    description:
      "Settings tab suspend section description, for the types served at a public host",
  },
  "services.suspendCardDescriptionNoUrl": {
    message:
      "서비스를 일시 중지하면 서비스가 종료되고 실행이 중단됩니다. 언제든지 재개할 수 있습니다.",
    description:
      "Settings tab suspend section description, for private services and background workers — neither has a public URL or certificates to keep",
  },
  "services.resumeCardDescription": {
    message:
      "서비스를 재개하면 다시 온라인 상태가 되어 트래픽 처리를 재개합니다.",
    description: "Settings tab resume section description",
  },
  "services.resumeCardDescriptionCrashLoop": {
    message:
      "이 서비스는 24시간 넘게 시작과 정상 상태 전환에 반복적으로 실패하여 일시 중지되었습니다. 설정 오류, 애플리케이션 코드의 버그, 또는 컴퓨팅 플랜이 작은 것이 원인인 경우가 많습니다. 원인을 해결한 다음 서비스를 재개하여 다시 온라인 상태로 만드세요.",
    description:
      "Settings tab resume section description for a service the platform suspended for a crash loop (stuck_crashlooping)",
  },
  "services.resumeCardDescriptionCron": {
    message: "이 Cron Job을 재개하면 예약된 실행이 다시 시작됩니다.",
    description: "Settings tab resume section description for a cron job",
  },
  "services.deleteOrSuspendTitle": {
    message: "삭제 또는 일시 중지",
    description:
      "Settings tab: the last section's title, Render's \"Delete or suspend\": the delete row, then the suspend or resume row (w1/m1125)",
  },
  "services.dangerZoneDescription": {
    message:
      "서비스를 삭제하면 서비스와 배포, URL이 영구적으로 제거됩니다. 이 작업은 되돌릴 수 없습니다.",
    description:
      "Settings tab delete section description, for the types served at a public host",
  },
  "services.dangerZoneDescriptionNoUrl": {
    message:
      "서비스를 삭제하면 서비스와 배포가 영구적으로 제거됩니다. 이 작업은 되돌릴 수 없습니다.",
    description:
      "Settings tab delete section description, for private services, background workers and cron jobs — none of which have a URL to remove",
  },
  "services.deleteButton": {
    message: "서비스 삭제",
    description: "Danger-zone button that opens the delete-confirm dialog",
  },
  "services.deleteConfirmTitle": {
    message: "{name} 삭제",
    description: "Delete-confirm dialog title",
  },
  "services.deleteConfirmBody": {
    message:
      "이 작업은 되돌릴 수 없습니다. 정말 이 서비스({type})를 삭제하시겠습니까?",
    description:
      "Delete-confirm dialog body ({type} = lowercase Render type words, e.g. 'web service')",
  },
  "services.deleteConfirmPrompt": {
    message: "확인하려면 아래에 다음을 입력하세요: {phrase}",
    description:
      "Body prompt naming Render's exact 'sudo delete <type> <name>' phrase (rendered bold by SudoCommandField)",
  },
  "services.deleteCancel": {
    message: "취소",
    description: "Delete-confirm dialog cancel button",
  },
  "services.deleteConfirm": {
    message: "서비스 삭제",
    description:
      "Delete-confirm dialog submit button (armed once the name matches)",
  },
  "services.deleteSuccess": {
    message: "{name} 삭제 완료",
    description: "Toast on a successful service delete",
  },
  "services.deleteError": {
    message: "{name} 삭제 실패",
    description: "Toast on a failed service delete",
  },
  "services.newServiceButton": {
    message: "새 서비스",
    description:
      "Button on the services list page that opens the create wizard",
  },
  "services.createTitle": {
    message: "새 서비스",
    description: "Create-wizard page title",
  },
  "services.createWebTitle": {
    message: "새 Web Service",
    description:
      "Create-wizard page title when the web_service type is selected",
  },
  "services.createWebDescription": {
    message: "Git 저장소 또는 Docker 이미지에서 Web Service를 배포합니다.",
    description:
      "Create-wizard page subtitle when the web_service type is selected",
  },
  "services.createPrivateTitle": {
    message: "새 Private Service",
    description:
      "Create-wizard page title when the private_service type is selected",
  },
  "services.createPrivateDescription": {
    message: "Git 저장소 또는 Docker 이미지에서 Private Service를 배포합니다.",
    description:
      "Create-wizard page subtitle when the private_service type is selected",
  },
  "services.createWorkerTitle": {
    message: "새 Background Worker",
    description:
      "Create-wizard page title when the background_worker type is selected",
  },
  "services.createWorkerDescription": {
    message:
      "Git 저장소 또는 Docker 이미지에서 Background Worker를 배포합니다.",
    description:
      "Create-wizard page subtitle when the background_worker type is selected",
  },
  "services.createStaticTitle": {
    message: "새 Static Site",
    description:
      "Create-wizard page title when the static_site type is selected",
  },
  "services.createStaticDescription": {
    message: "Git 저장소에서 Static Site를 빌드하고 배포합니다.",
    description:
      "Create-wizard page subtitle when the static_site type is selected",
  },
  "services.createCronTitle": {
    message: "새 Cron Job",
    description: "Create-wizard page title when the cron_job type is selected",
  },
  "services.createCronDescription": {
    message: "반복 스케줄에 따라 명령을 실행합니다.",
    description:
      "Create-wizard page subtitle when the cron_job type is selected",
  },
  "services.createSourceTitle": {
    message: "소스 코드",
    description: "Create-wizard source-picker section label",
  },
  "services.createTabGitHub": {
    message: "GitHub",
    description: "Create-wizard source-tab label for connected GitHub repos",
  },
  "services.createTabPublicGit": {
    message: "공개 Git URL",
    description: "Create-wizard source-tab label for a public git URL",
  },
  "services.createTabImage": {
    message: "기존 이미지",
    description: "Create-wizard source-tab label for a pre-built Docker image",
  },
  "services.createRepoSearchShort": {
    message: "검색…",
    description:
      "Repository search placeholder where the field is narrow (a phone); the field keeps its full accessible name",
  },
  "services.createRepoCurrent": {
    message: "현재",
    description:
      "Update Source repository list: tag on the repository the service uses now, shown once another one is chosen",
  },
  "services.createRepoSearchPlaceholder": {
    message: "저장소 검색…",
    description: "Create-wizard GitHub tab repo-search input placeholder",
  },
  "services.createRepoPrivateBadge": {
    message: "비공개",
    description: "Badge on a private GitHub repo row in the repo picker",
  },
  "services.createRepoEmpty": {
    message: "저장소를 찾을 수 없습니다.",
    description:
      "Create-wizard GitHub tab empty state (no repos in the installation)",
  },
  "services.createRepoNoMatch": {
    message: "검색과 일치하는 저장소가 없습니다.",
    description:
      "Create-wizard GitHub tab empty state when the search filter returns nothing",
  },
  "services.createRepoEmptyHint": {
    message:
      "GitHub에서 bex가 저장소에 접근하도록 허용하거나 다른 계정을 연결하세요.",
    description:
      "Source picker GitHub tab, under the empty state: what to do when the connected accounts grant no repository. Credentials is the menu beside the search field",
  },
  "services.createRepoLoadError": {
    message: "저장소를 불러오지 못했습니다.",
    description:
      "Source picker GitHub tab: the repository list could not be read, shown with a Try again button. Not the same as having no repositories",
  },
  "services.createRepoListLabel": {
    message: "저장소",
    description:
      "Accessible name of the repository list in the source picker's GitHub tab",
  },
  "services.createRepoClearSearch": {
    message: "검색 지우기",
    description:
      "Source picker GitHub tab: button under the no-match message that empties the repository search field",
  },
  "services.sourceNoChangesDeploy": {
    message: "배포할 변경 사항이 없습니다.",
    description:
      "Update Source dialog footer, beside a disabled Deploy button (the GitHub, Public Git and Build source tabs): the dialog still shows the service's current source and build settings, so there is nothing to deploy",
  },
  "services.sourceNoChangesConnect": {
    message: "연결할 변경 사항이 없습니다.",
    description:
      "Update Source dialog footer, beside a disabled Connect button (the Existing Image tab): the dialog still shows the image and registry credential the service already runs, so there is nothing to connect",
  },
  "services.sourceSelectRepo": {
    message: "저장소를 선택하세요.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the GitHub tab before a repository is picked",
  },
  "services.sourceSelectBuildSource": {
    message: "빌드 소스를 선택하세요.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Build source tab before one is picked",
  },
  "services.sourceEnterRepoUrl": {
    message: "저장소 URL을 입력하세요.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Public Git URL tab while the URL field is empty",
  },
  "services.sourceEnterImage": {
    message: "이미지를 입력하세요.",
    description:
      "Update Source dialog footer: why Connect is disabled on the Existing Image tab while the image field is empty",
  },
  "services.createRepoOpenCredentials": {
    message: "자격 증명 열기",
    description:
      "Source picker GitHub tab: button under the empty repository list that opens the Credentials menu beside the search field",
  },
  "services.sourcePending": {
    message: "새 소스: {source}",
    description:
      "Update Source dialog footer: names what the primary button (Deploy, or Connect on the Existing Image tab) will deploy. {source} is a repository and branch, an image, or a build source's name",
  },
  "services.sourceBranchLocked": {
    message: "저장소를 선택하면 사용할 수 있습니다.",
    description:
      "Update Source dialog: helper under the disabled Branch field before a repository is picked or a valid URL entered",
  },
  "services.sourceNoBuildSources": {
    message: "선택할 빌드 소스가 없습니다.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Build source tab when the workspace has no build sources",
  },
  "services.sourceFixField": {
    message: "계속하려면 위 필드를 완성하세요.",
    description:
      "Update Source dialog footer: why the primary button (Deploy, or Connect on the Existing Image tab) is disabled while a field is malformed (its own message is under it) or a required one is empty",
  },
  "services.createRepoNoMatchHint": {
    message:
      "목록에 없나요? GitHub에서 bex에 접근 권한을 주거나 다른 계정을 연결하세요.",
    description:
      "Source picker GitHub tab, under the no-match message: the usual cause is a repository the connected accounts do not grant. Shown with Clear search and Open Credentials buttons",
  },
  "services.sourceBranchLockedUrl": {
    message: "저장소 URL을 입력하면 사용할 수 있습니다.",
    description:
      "Update Source dialog, Public Git URL tab: helper under the disabled Branch field before a valid URL is entered",
  },
  "services.createGitConnectPromptTitle": {
    message: "GitHub 연결",
    description:
      "Create-wizard GitHub tab connect-prompt heading (no GitHub connection yet)",
  },
  "services.createGitConnectPromptBody": {
    message:
      "GitHub 계정을 연결하면 비공개 또는 공개 저장소에서 배포할 수 있습니다.",
    description:
      "Create-wizard GitHub tab connect-prompt body (no GitHub connection yet)",
  },
  "services.createPublicUrlLabel": {
    message: "저장소 URL",
    description: "Create-wizard Public Git URL tab input label",
  },
  "services.createPublicUrlPlaceholder": {
    message: "https://github.com/you/your-repo",
    description: "Create-wizard Public Git URL tab input placeholder",
  },
  "services.createPublicUrlError": {
    message:
      "https:// URL 또는 GitHub SSH URL(git@github.com:owner/repo.git)을 입력하세요.",
    description: "Create-wizard Public Git URL tab validation message",
  },
  "services.createPublicUrlFileError": {
    message: "파일 페이지가 아닌 저장소 URL을 사용하세요.",
    description:
      "Create-wizard Public Git URL: a GitHub file (blob) page was pasted, which names no repository to build (w4/576)",
  },
  "services.createImageLabel": {
    message: "이미지 URL",
    description:
      "Image URL label: the Existing Image tab input in the create form, Settings' Update Source and a new Build Source, and a Build Source's Settings input (Render's 'Image URL', w1/173, w1/234)",
  },
  "services.createImagePlaceholder": {
    message: "docker.io/library/nginx:latest",
    description: "Create-wizard Existing Image tab input placeholder",
  },
  "services.createImagePortHint": {
    message:
      "bex는 이미지가 선언한 포트(EXPOSE)를 사용합니다. 이미지가 선언하지 않은 포트에서 수신 대기하는 경우에만 아래에 포트를 설정하세요.",
    description:
      "Create-wizard Existing Image tab hint: set the port below to the one the image listens on (w9/011, w6/m149)",
  },
  "services.imageCheckFullName": {
    message: "이미지의 전체 이름을 입력하세요.",
    description:
      "Under the Image URL field: the value is not an image reference, so it is not checked (Render's 'Please supply the full name of the image.', w1/173)",
  },
  "services.imageCheckGitRepository": {
    message:
      "이미지 URL이 유효하지 않습니다. Git 리포지토리를 배포하려고 하셨나요?",
    description:
      "Settings > Update Source, under the Image URL field: a refused URL that looks like a GitHub or GitLab repository (Render's Update Image hint, w1/173)",
  },
  "services.imageUrlDescription": {
    message: "외부 이미지의 이미지 URL입니다.",
    description:
      "Settings > Update Source, under the Image URL label (Render's Update Image dialog: 'The image URL for your external image.', w1/173)",
  },
  "services.imageCheckHelper": {
    message: "Docker 레지스트리의 이미지를 배포합니다",
    description:
      "Helper line under the Image URL field of the create form's Existing Image tab (Render's 'Deploy an image from a Docker registry', w1/m673)",
  },
  "services.imageCheckChecking": {
    message: "이미지 확인 중",
    description:
      "Accessible name of the spinner at the end of the Image URL field while bex reads the image from its registry (w1/m673)",
  },
  "services.imageCheckDoesNotExist": {
    message:
      "공개 이미지를 찾을 수 없습니다. 비공개 이미지를 사용하는 것 같습니다. 자격 증명을 추가하거나 이미지 URL에 오류가 없는지 확인하세요.",
    description:
      "Under the Image URL field: the registry has no public image at this URL and no credential is chosen (Render's does_not_exist, w1/m673)",
  },
  "services.imageCheckDoesNotExistWithCredential": {
    message: "입력한 이미지 URL과 레지스트리 자격 증명이 유효하지 않습니다.",
    description:
      "Under the Image URL field: with the chosen credential the registry still has no image at this URL (Render's does_not_exist with a credential, w1/m673)",
  },
  "services.imageCheckInvalidUrl": {
    message: "입력한 이미지 URL이 유효하지 않습니다.",
    description:
      "Under the Image URL field: the URL cannot name an image bex may pull (Render's invalid_input_url, w1/m673), also said without a check for a reference over 512 bytes or with a private registry host (w1/173)",
  },
  "services.imageCheckInvalidCredential": {
    message: "입력한 레지스트리 자격 증명이 유효하지 않습니다.",
    description:
      "Under the Image URL field: the registry refused the chosen credential (Render's invalid_registry_credential, w1/m673)",
  },
  "services.imageCheckUnsupportedPlatform": {
    message:
      "입력한 이미지 URL이 유효하지 않은 플랫폼의 이미지를 가리킵니다. 이미지는 linux/amd64 플랫폼용으로 빌드해야 합니다.",
    description:
      "Under the Image URL field: the image is not built for linux/amd64 (Render's unsupported_platform; keep 'linux/amd64' as is, w1/m673)",
  },
  "services.imageCheckTooLarge": {
    message: "이 Docker 이미지의 압축 크기가 허용 한도를 초과합니다.",
    description:
      "Under the Image URL field: the image's compressed size is over the 10 GB limit (Render's image_too_large, w1/m673)",
  },
  "services.imageCheckError": {
    message: "오류가 발생했습니다.",
    description:
      "Under the Image URL field: the image check failed in a way none of the specific messages names (Render's 'An error occurred.', w1/m673)",
  },
  "services.imageCheckPublic": {
    message: "자격 증명 없이 접근할 수 있는 공개 이미지입니다.",
    description:
      "Settings > Update source, under the Image URL field: the image is public and deployable with no credential (w1/m673)",
  },
  "services.imageCheckAuthorized": {
    message: "선택한 자격 증명으로 이 이미지에 대한 접근 권한을 확인했습니다.",
    description:
      "Settings > Update source, under the Image URL field: the chosen credential can pull the image (w1/m673)",
  },
  "services.createBlockedImageChecking": {
    message: "이미지 확인 중…",
    description:
      "Create-wizard action bar: why Deploy is held while bex checks the image against its registry (w1/m673)",
  },
  "services.createBlockedImage": {
    message:
      "이 이미지는 배포할 수 없습니다. 이미지 URL과 자격 증명을 확인하세요.",
    description:
      "Create-wizard action bar: why Deploy is held after the image check failed (w1/m673)",
  },
  "services.sourceCheckingImage": {
    message: "이미지 확인 중…",
    description:
      "Settings > Update source footer: why Connect is held while bex checks the image against its registry (w1/m673)",
  },
  "services.createFieldPort": {
    message: "포트",
    description: "Create wizard: service port field label",
  },
  "services.createFieldPortFromImage": {
    message: "이미지에서 가져오기",
    description:
      "Create wizard: port placeholder for an image-port service (a Docker-built or prebuilt-image web or private service), whose ports come from its image (w6/m148, w4/m243, w4/m323)",
  },
  "services.createFieldPortImageHint": {
    message: "비워 두면 이미지가 선언한 포트가 $PORT가 됩니다.",
    description:
      "Create wizard: port hint for an image-port private service (Docker-built or prebuilt image), whose primary is also its $PORT — blank takes the image's declared ports (w6/m148, w4/m323, w4/615)",
  },
  "services.createFieldPortImageHintWeb": {
    message:
      "비워 두면 이미지가 선언한 포트로 트래픽을 보냅니다. 포트를 설정하지 않으면 $PORT 변수는 10000으로 유지됩니다.",
    description:
      "Create wizard: port hint for an image-port web service (Docker-built or prebuilt image) — the selected port gets the traffic, while $PORT stays Render's 10000 unless set (w4/m243, w4/615)",
  },
  "services.createFieldPortHint": {
    message:
      "컨테이너는 포트 {port}에서 수신해야 합니다. bex가 이 포트로 트래픽을 보내고 $PORT로 설정합니다.",
    description: "Create wizard: service port field hint",
  },
  "services.createRegistryCredentialLabel": {
    message: "레지스트리 자격 증명",
    description: "Create-wizard private-image registry credential label",
  },
  "services.createRegistryCredentialPlaceholder": {
    message: "레지스트리 자격 증명 선택",
    description: "Create-wizard registry credential picker placeholder",
  },
  "services.createRegistryCredentialNone": {
    message: "자격 증명 없음 — 공개 이미지",
    description: "Create-wizard registry credential picker empty option",
  },
  "services.createRegistryCredentialDescription": {
    message:
      "이미지 또는 Dockerfile 베이스 이미지가 비공개인 경우 저장된 워크스페이스 자격 증명을 선택하세요.",
    description: "Create-wizard registry credential picker help text",
  },
  "services.registryCredentialEmpty": {
    message: "사용할 수 있는 저장된 레지스트리 자격 증명이 없습니다.",
    description: "Registry credential selector empty state",
  },
  "services.registryCredentialListError": {
    message: "레지스트리 자격 증명을 불러오지 못했습니다.",
    description: "Registry credential selector load error",
  },
  "services.registryCredentialManage": {
    message: "레지스트리 자격 증명 관리",
    description: "Link from a service credential selector to account settings",
  },
  "services.registryCredentialAdd": {
    message: "자격 증명 추가",
    description:
      "First item of every Credential dropdown: opens the Add Credential dialog in place (w4/m670)",
  },
  "services.registryCredentialSave": {
    message: "자격 증명 저장",
    description: "Service Settings registry credential save action",
  },
  "services.registryCredentialSaved": {
    message: "레지스트리 자격 증명을 업데이트했습니다.",
    description: "Toast after attaching or changing a registry credential",
  },
  "services.registryCredentialCleared": {
    message: "레지스트리 자격 증명을 해제했습니다.",
    description: "Toast after clearing a registry credential",
  },
  "services.registryCredentialError": {
    message: "레지스트리 자격 증명을 업데이트하지 못했습니다.",
    description: "Toast after a registry credential update fails",
  },
  "services.headerRegistryCredential": {
    message: "레지스트리 자격 증명:",
    description: "Service detail header label for a bound registry credential",
  },
  "services.createSettingsTitle": {
    message: "설정",
    description: "Create-wizard settings section heading",
  },
  "services.createFieldName": {
    message: "이름",
    description: "Create-wizard name input label",
  },
  "services.createFieldNamePlaceholder": {
    message: "my-service",
    description: "Create-wizard name input placeholder",
  },
  "services.createFieldNameError": {
    message: "줄 바꿈이나 제어 문자 없이 100자 이내의 이름을 입력하세요.",
    description: "Create-wizard name validation message",
  },
  "services.createFieldNameResourceName": {
    message: "리소스 이름: {name}",
    description:
      "Create-wizard preview of the resource name (slug) bex derives from a free-form service name (w5/m153)",
  },
  "services.createFieldNameTaken": {
    message: "이미 사용 중인 이름입니다",
    description:
      "Create-wizard inline error when the service name is already taken in the current workspace (w4/m19)",
  },
  "services.createFieldNameUseSuggestion": {
    message: "{name} 사용",
    description:
      "Create-wizard button offering the suggested free name in place of a taken one (w4/m19)",
  },
  "services.createFieldNameChecking": {
    message: "사용 가능 여부 확인 중…",
    description:
      "Create-wizard transient message while the debounced name-availability check is in flight (w4/m19)",
  },
  "services.createFieldBranch": {
    message: "브랜치",
    description: "Create-wizard branch input label (git sources)",
  },
  "services.createFieldBranchPlaceholder": {
    message: "저장소 기본 브랜치",
    description:
      "Create-wizard branch input placeholder when the repo's default is not known client-side: a blank branch builds the repository's default branch (w8/m76)",
  },
  "services.createFieldRootDir": {
    message: "루트 디렉터리",
    description: "Create-wizard root-directory input label",
  },
  "services.createFieldRootDirPlaceholder": {
    message: "예: backend",
    description: "Create-wizard root-directory input placeholder",
  },
  "services.createFieldRootDirHint": {
    message: "빌드할 하위 디렉터리입니다. 비워 두면 저장소 루트를 사용합니다.",
    description: "Create-wizard root-directory input hint text",
  },
  "services.createFieldRuntime": {
    message: "런타임",
    description: "Create-wizard Render-compatible runtime selector label",
  },
  "services.createFieldBuildCommand": {
    message: "빌드 명령",
    description: "Create-wizard Render-compatible build command label",
  },
  "services.createFieldStartCommand": {
    message: "시작 명령",
    description: "Create-wizard Render-compatible start command label",
  },
  "services.createFieldDockerfilePath": {
    message: "Dockerfile 경로",
    description: "Create-wizard Dockerfile-path label for the Docker runtime",
  },
  "services.createFieldDockerfilePathPlaceholder": {
    message: "Dockerfile",
    description: "Create-wizard Dockerfile-path placeholder",
  },
  "services.createFieldDockerfilePathHint": {
    message:
      "루트 디렉터리 기준 경로입니다. 비워 두면 Dockerfile을 사용합니다.",
    description: "Create-wizard Dockerfile-path help text",
  },
  "services.createFieldDockerCommand": {
    message: "Docker 명령",
    description: "Create-wizard Docker CMD override label (Render wording)",
  },
  "services.createFieldDockerCommandPlaceholder": {
    message: "Dockerfile의 CMD 사용",
    description: "Create-wizard optional Docker Command placeholder",
  },
  "services.imageCommandPlaceholder": {
    message: "이미지의 기본 명령 사용",
    description:
      "Create-wizard and settings placeholder for an Existing Image service's optional Docker Command",
  },
  "services.imageCommandHint": {
    message:
      "이미지의 기본 명령(CMD)을 재정의합니다. 비워 두면 기본값을 사용합니다.",
    description: "Existing Image service Settings: Docker Command help text",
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
    message: "컴퓨팅 플랜",
    description: "Create-wizard plan-picker section label",
  },
  "services.createFieldAutoDeploy": {
    message: "푸시 시 자동 배포",
    description: "Create-wizard auto-deploy toggle label",
  },
  "services.createFieldAutoDeployHint": {
    message: "이 브랜치에 푸시하면 자동으로 다시 배포합니다.",
    description: "Create-wizard auto-deploy toggle hint text",
  },
  "services.createCancel": {
    message: "취소",
    description: "Create-wizard cancel button",
  },
  "services.createSubmit": {
    message: "서비스 배포",
    description: "Create-wizard submit button",
  },
  "services.createSuccess": {
    message: "{name} 배포 중…",
    description: "Toast shown after createService succeeds",
  },
  "services.createError": {
    message: "{name} 서비스를 생성하지 못했습니다. 다시 시도하세요.",
    description: "Toast shown after createService fails",
  },
  "services.scaleSuccess_other": {
    message: "인스턴스 {count}개로 확장하는 중…",
    description:
      "Toast acknowledging that scaleService accepted the desired count; convergence is still asynchronous (plural)",
  },
  "services.scaleError": {
    message: "인스턴스 수를 업데이트하지 못했습니다.",
    description: "Toast shown after scaleService fails",
  },
  "services.createTypePickerTitle": {
    message: "서비스 유형",
    description: "Label above the service type picker in the create wizard",
  },
  "services.createTypeWebDesc": {
    message: "서비스를 공개 URL로 노출합니다",
    description:
      "Description shown under the Web Service type card in the create wizard",
  },
  "services.createTypePrivateDesc": {
    message: "플랫폼 네트워크 내부에서만 접근할 수 있습니다",
    description: "Description shown under the Private Service type card",
  },
  "services.createTypeWorkerDesc": {
    message: "포트나 URL 없이 백그라운드 작업을 처리합니다",
    description: "Description shown under the Background Worker type card",
  },
  "services.createTypeCronDesc": {
    message: "반복 일정에 따라 명령을 실행합니다",
    description: "Description shown under the Cron Job type card",
  },
  "services.createTypeStaticDesc": {
    message: "정적 사이트를 빌드하여 오브젝트 스토리지에서 제공합니다",
    description: "Description shown under the Static Site type card",
  },
  "services.createFieldSchedule": {
    message: "일정",
    description: "Label for the cron schedule field in the create wizard",
  },
  "services.createFieldSchedulePlaceholder": {
    message: "*/5 * * * *",
    description: "Placeholder for the cron schedule field",
  },
  "services.createFieldScheduleError": {
    message: "올바른 5개 필드 cron 표현식을 입력하세요. 예: 0 0 * * *",
    description: "Validation error for an invalid cron expression",
  },
  "services.createFieldCommand": {
    message: "명령",
    description: "Label for the command field in the create wizard",
  },
  "services.createFieldCommandPlaceholder": {
    message: "python script.py",
    description: "Placeholder for the command field",
  },
  "services.createFieldCommandHint": {
    message: "주기적으로 실행할 명령입니다.",
    description: "Hint text under the command field",
  },
  "services.createFieldPublishPath": {
    message: "게시 디렉터리",
    description: "Label for the publish directory field in the create wizard",
  },
  "services.createFieldPublishPathPlaceholder": {
    message: "예: dist",
    description: "Placeholder for the publish directory field",
  },
  "services.createFieldPublishPathHint": {
    message:
      "빌드된 사이트가 있는 폴더로, 루트 디렉터리 기준 경로입니다(예: dist, 루트 디렉터리 자체는 .).",
    description: "Hint text under the publish directory field",
  },
  "services.createFieldPublishPathRequired": {
    message:
      "필수 항목입니다. 사이트 루트로 제공할 빌드 결과물 디렉터리를 루트 디렉터리 기준 경로로 입력하세요(예: dist, build, public, 또는 루트 디렉터리 자체를 뜻하는 . — 루트 디렉터리가 비어 있으면 저장소 루트).",
    description:
      "Hint under the publish directory field while it is blank: the field is required, the placeholder is only an example",
  },
  "services.createNoPublicUrlNote": {
    message: "이 서비스 유형에는 공개 URL이 없습니다.",
    description:
      "Note shown for private/worker types that don't produce a public URL",
  },
  "services.createFieldEnvVarsTitle": {
    message: "환경 변수",
    description: "Section heading for env vars in the create wizard",
  },
  "services.createFieldEnvVarsAdd": {
    message: "변수 추가",
    description: "Button to add an env var row in the create wizard",
  },
  "services.envRowKey": {
    message: "변수 {n} 키",
    description:
      "A create-flow variable row's key field (aria-label), named by its row as its Remove button is (w4/544)",
  },
  "services.envRowValue": {
    message: "변수 {n} 값",
    description:
      "A create-flow variable row's value field (aria-label), named by its row (w4/544)",
  },
  "services.envRowGenerate": {
    message: "변수 {n}의 값 생성",
    description:
      "A create-flow variable row's Generate button (aria-label), named by its row (w4/544)",
  },
  "services.envRowRemove": {
    message: "변수 {n} 제거",
    description:
      "A create-flow variable row's Remove button (aria-label), named by its row (w4/544)",
  },
  "services.fileRowName": {
    message: "시크릿 파일 {n}의 파일 이름",
    description:
      "A create-flow secret file row's name field (aria-label), named by its row and starting with the dialog's visible \"File name\" label (w4/544)",
  },
  "services.fileRowContent": {
    message: "시크릿 파일 {n} 내용",
    description:
      "A create-flow secret file row's contents field (aria-label), named by its row (w4/544)",
  },
  "services.fileRowRemove": {
    message: "시크릿 파일 {n} 제거",
    description:
      "A create-flow secret file row's Remove button (aria-label), named by its row (w4/544)",
  },
  "services.createFieldEnvVarsKey": {
    message: "키",
    description: "Label for the env var key column in the create wizard",
  },
  "services.createFieldEnvVarsValue": {
    message: "값",
    description: "Label for the env var value column in the create wizard",
  },
  "services.createFieldEnvVarsKeyPlaceholder": {
    message: "KEY_NAME",
    description: "Placeholder for the env var key input in the create wizard",
  },
  "services.createFieldEnvVarsValuePlaceholder": {
    message: "value",
    description: "Placeholder for the env var value input in the create wizard",
  },
  "services.createFieldSecretFilesTitle": {
    message: "시크릿 파일",
    description: "Section heading for secret files in the create wizard",
  },
  "services.createFieldSecretFilesAdd": {
    message: "시크릿 파일 추가",
    description: "Button to add a create-time secret file",
  },
  "services.createFieldSecretFilesNamePlaceholder": {
    message: "credentials.json",
    description: "Placeholder for a secret file name",
  },
  "services.createFieldSecretFilesContentPlaceholder": {
    message: "시크릿 내용을 붙여넣으세요",
    description: "Placeholder for secret file contents",
  },
  "services.createFieldEnvironmentTitle": {
    message: "프로젝트 및 환경",
    description: "Create wizard grouping section title",
  },
  "services.createFieldProject": {
    message: "프로젝트",
    description: "Accessible label for the create project picker",
  },
  "services.createFieldProjectNone": {
    message: "프로젝트 없음",
    description: "Unassigned option in the project picker",
  },
  "services.createFieldEnvironment": {
    message: "환경",
    description: "Accessible label for the create environment picker",
  },
  "services.createFieldEnvironmentNone": {
    message: "환경 없음",
    description: "Unassigned option in the environment picker",
  },
  "services.createFieldEnvironmentHint": {
    message:
      "환경을 선택하면 해당 환경의 상위 프로젝트에도 서비스가 추가됩니다.",
    description: "Hint for create-time environment assignment",
  },
  "services.navEvents": {
    message: "이벤트",
    description: "Service-detail nav item (events tab)",
  },
  "services.navDeploys": {
    message: "배포",
    description:
      "Service-detail nav item (dedicated deploy-history tab, w9/002)",
  },
  "services.navRuns": {
    message: "실행",
    description:
      "Service-detail nav item for a cron job: its run history, Render's Runs page (w2/m360)",
  },
  "services.navDisk": {
    message: "디스크",
    description:
      "Service-detail nav item (persistent disk page); Render's label is singular",
  },
  "services.diskDescription": {
    message:
      "SSD를 연결하면 배포 간에도 서비스의 파일 시스템 데이터가 유지됩니다. 디스크는 월 $0.175/GB가 청구됩니다.",
    description:
      "Disk tab card description; bex's rate is 30% below Render's $0.25",
  },
  "services.diskEmptyTitle": {
    message: "연결된 디스크 없음",
    description: "Disk tab empty state title",
  },
  "services.diskEmptyBody": {
    message:
      "디스크 마운트 경로 아래의 파일만 배포와 재시작 후에도 유지됩니다.",
    description: "Disk tab empty state body",
  },
  "services.diskPaidOnly": {
    message:
      "디스크를 사용하려면 유료 컴퓨팅 플랜이 필요합니다. 디스크를 연결하려면 이 서비스의 요금제를 업그레이드하세요.",
    description: "Shown instead of the add button on a free service",
  },
  "services.diskPendingPaidDeploy": {
    message:
      "이 서비스는 아직 Free 요금제로 실행 중입니다. 디스크를 추가하기 전에 저장된 컴퓨팅 요금제를 배포하세요.",
    description:
      "Disk tab explanation when a Free-running service has a saved paid upgrade awaiting deploy (w35/m825)",
  },
  "services.diskPendingFreeDeploy": {
    message:
      "다음 배포에서 Free 요금제로 다운그레이드되도록 저장되었습니다. 디스크를 사용하려면 유료 컴퓨팅 플랜이 필요합니다.",
    description:
      "Disk tab explanation when a paid-running service has a saved Free downgrade awaiting deploy (w35/m825)",
  },
  "services.diskSingleInstanceOnly": {
    message:
      "영구 디스크가 연결된 서비스는 단일 인스턴스만 실행할 수 있습니다. 디스크를 추가하기 전에 인스턴스를 1개로 줄이세요.",
    description:
      "Disk tab explanation when a service has more than one instance configured (w35/m825)",
  },
  "services.diskAutoscalingUnsupported": {
    message:
      "영구 디스크가 연결된 서비스에서는 자동 확장을 사용할 수 없습니다. 디스크를 추가하기 전에 자동 확장을 비활성화하세요.",
    description:
      "Disk tab explanation when a service has autoscaling enabled (w35/m825)",
  },
  "services.diskAddAction": {
    message: "디스크 추가",
    description: "Button that opens and submits the add-disk form",
  },
  "services.createDiskRemove": {
    message: "디스크 제거",
    description:
      "Create form Advanced: drops the drafted disk (Render's 'Remove disk', w4/m652)",
  },
  "services.createEnvGroupsDescription": {
    message:
      "환경 그룹은 여러 서비스에서 함께 사용할 수 있는 환경 변수와 시크릿 파일의 모음입니다.",
    description:
      "Create form Advanced: Linked Environment Groups' description, Render's copy (w4/731)",
  },
  "services.createEnvGroupPlaceholder": {
    message: "환경 그룹 선택…",
    description:
      "Create form Advanced: placeholder of a Linked Environment Groups picker with no group chosen (Render's 'Select an environment group…', w4/731)",
  },
  "services.createEnvGroupRowLabel": {
    message: "연결된 환경 그룹 {n}",
    description:
      "Create form Advanced: accessible name of the picker holding the nth linked environment group (w4/731)",
  },
  "services.createEnvGroupAddLabel": {
    message: "환경 그룹 연결",
    description:
      "Create form Advanced: accessible name of the empty picker that links one more environment group (w4/731)",
  },
  "services.diskLoadErrorTitle": {
    message: "이 서비스의 디스크를 불러올 수 없습니다",
    description: "Disk tab error state title",
  },
  "services.diskWarningsTitle": {
    message: "다음 사항을 확인하세요.",
    description: "Heading above the five add-disk warnings (Render's wording)",
  },
  "services.diskWarningZeroDowntime": {
    message: "디스크를 연결하면 이 서비스의 무중단 배포가 비활성화됩니다.",
    description: "Add-disk warning 1",
  },
  "services.diskWarningSingleInstance": {
    message: "디스크가 연결된 서비스는 여러 인스턴스로 확장할 수 없습니다.",
    description: "Add-disk warning 2",
  },
  "services.diskWarningOnePerService": {
    message: "서비스당 최대 1개의 디스크만 연결할 수 있습니다.",
    description: "Add-disk warning 3",
  },
  "services.diskWarningMountPathOnly": {
    message: "디스크 마운트 경로 아래의 파일만 유지됩니다.",
    description: "Add-disk warning 4",
  },
  "services.diskWarningNoSharing": {
    message: "다른 서비스는 이 서비스의 디스크에 접근할 수 없습니다.",
    description: "Add-disk warning 5",
  },
  "services.diskMountPathLabel": {
    message: "마운트 경로",
    description: "Add-disk form field label",
  },
  "services.diskMountPathHint": {
    message:
      "디스크의 절대 마운트 경로입니다. 이 경로 아래의 파일만 배포 간에 유지됩니다. 루트 디렉터리(/)는 사용할 수 없습니다.",
    description: "Add-disk mount path helper text",
  },
  "services.diskMountPathRequired": {
    message: "마운트 경로를 입력하세요.",
    description: "Client-side validation: empty mount path",
  },
  "services.diskMountPathAbsolute": {
    message: "마운트 경로는 절대 경로(/로 시작)여야 합니다.",
    description: "Client-side validation: relative mount path",
  },
  "services.diskMountPathTooLong": {
    message: "마운트 경로는 최대 255자여야 합니다.",
    description: "Client-side validation: mount path over bex-api's length cap",
  },
  "services.diskMountPathNotRoot": {
    message: "마운트 경로는 루트 디렉터리이거나 슬래시로 끝날 수 없습니다.",
    description: "Client-side validation: root or trailing slash",
  },
  "services.diskMountPathReserved": {
    message:
      "해당 경로는 플랫폼에서 예약되어 있습니다. 대신 그 하위 디렉터리를 마운트하세요.",
    description: "Client-side validation: reserved mount path",
  },
  "services.diskMountPathInvalidChars": {
    message: "마운트 경로에는 콜론(:)이나 제어 문자를 포함할 수 없습니다.",
    description:
      "Client-side validation: mount path contains a colon or ASCII control character",
  },
  "services.diskMountPathNotCanonical": {
    message:
      "마운트 경로는 '//', '.', '..' 세그먼트가 없는 정규화된 경로여야 합니다.",
    description:
      "Client-side validation: mount path contains duplicate slashes or relative dot segments",
  },
  "services.diskSizeLabel": {
    message: "크기",
    description: "Add-disk size field label",
  },
  "services.diskSizeHint": {
    message:
      "나중에 크기를 늘릴 수는 있지만 줄일 수는 없습니다. 사용 사례에 맞는 가장 작은 값으로 시작하는 것을 권장합니다.",
    description: "Add-disk size helper text (Render's wording)",
  },
  "services.diskSizeRange": {
    message: "{min}~{max} 사이의 정수(GB)를 입력하세요.",
    description:
      "Create form: the disk size is not a whole number in bex-api's range",
  },
  "services.diskSizeAboveMax": {
    message: "1TB보다 큰 크기는 {support}하세요.",
    description:
      "Disk size above Render's 1 TB cap, on the create form and the Disk page (Render's words); {support} links bex's support contact (w2/m1124)",
  },
  "services.diskSizeChip": {
    message: "{size} GB",
    description: "Size quick-select chip and size display",
  },
  "services.diskAddSuccess": {
    message: "디스크를 연결했습니다. 서비스를 다시 배포하는 중입니다.",
    description: "Toast after a disk is attached",
  },
  "services.diskGrowLabel": {
    message: "크기 늘리기(GB)",
    description: "Grow control label on an attached disk",
  },
  "services.diskGrowAction": {
    message: "크기 늘리기",
    description: "Grow button",
  },
  "services.diskGrowHint": {
    message:
      "크기를 늘려도 다운타임이 발생하지 않으며, 추가된 스토리지는 몇 초 안에 사용할 수 있습니다. 디스크는 절대 줄일 수 없습니다.",
    description: "Grow helper text in Render's wording",
  },
  "services.diskResizeSuccess": {
    message: "디스크 크기를 늘렸습니다.",
    description: "Toast after a successful grow",
  },
  "services.diskDeleteAction": {
    message: "디스크 삭제",
    description: "Destructive action on an attached disk",
  },
  "services.diskDeleteTitle": {
    message: "이 디스크를 삭제할까요?",
    description: "Delete confirmation title",
  },
  "services.diskDeleteWarning": {
    message:
      "디스크의 모든 데이터가 사라지고 서비스는 즉시 디스크에 접근할 수 없게 됩니다. 스냅샷도 함께 삭제됩니다. 이 작업은 되돌릴 수 없습니다.",
    description: "Delete confirmation body",
  },
  "services.diskDeleteConfirm": {
    message: "디스크 삭제",
    description: "Delete confirmation action",
  },
  "services.diskDeleteSuccess": {
    message: "디스크를 삭제했습니다.",
    description: "Toast after a disk is deleted",
  },
  "services.diskSnapshotsTitle": {
    message: "스냅샷",
    description: "Snapshots card title",
  },
  "services.diskSnapshotsDescription": {
    message:
      "디스크를 이전에 캡처한 상태로 복원합니다. bex는 24시간마다 각 디스크의 스냅샷을 한 번씩 생성하며, 스냅샷은 생성 후 7일간 사용할 수 있습니다. {dataLoss}",
    description:
      "Snapshots card description; {dataLoss} is rendered bold as diskSnapshotsDataLossWarning (w35/m827)",
  },
  "services.diskSnapshotsDataLossWarning": {
    message:
      "선택한 스냅샷 이후에 디스크에 발생한 모든 변경 사항은 손실됩니다!",
    description:
      "Bold post-snapshot data-loss warning inside the Snapshots card description, Render's wording (w35/m827)",
  },
  "services.diskSnapshotsCadenceNotice": {
    message: "디스크 스냅샷은 24시간마다 생성됩니다.",
    description:
      "Info banner inside the Snapshots card stating the automatic snapshot cadence, Render's wording (w35/m827)",
  },
  "services.diskSnapshotsNotConfiguredTitle": {
    message: "스냅샷이 설정되지 않았습니다",
    description:
      "Snapshots card heading when the deployment has no snapshot object store configured (not a failure).",
  },
  "services.diskSnapshotsNotConfiguredBody": {
    message:
      "이 bex 배포에는 디스크 스냅샷용 오브젝트 스토어가 구성되어 있지 않아 스냅샷이 생성되지 않습니다. 데이터에는 영향이 없습니다. 운영자에게 스냅샷 활성화를 요청하세요.",
    description:
      "Explains that snapshots are unconfigured rather than broken, and that an operator enables them.",
  },
  "services.diskSnapshotsEmptyTitle": {
    message: "아직 스냅샷이 없습니다",
    description: "Snapshots empty state title",
  },
  "services.diskSnapshotsEmptyBody": {
    message: "첫 스냅샷은 다음 야간 실행 때 생성됩니다.",
    description: "Snapshots empty state body",
  },
  "services.diskSnapshotsFailedTitle": {
    message: "마지막 스냅샷 실패",
    description: "A disk's most recent nightly snapshot attempt failed",
  },
  "services.diskSnapshotsFailedReadBody": {
    message:
      "디스크의 일부를 읽을 수 없어 스냅샷이 생성되지 않았으며 최근 변경 사항이 백업되지 않았습니다. 기존 스냅샷에는 영향이 없습니다. 다시 발생하면 {support}하세요.",
    description: "Failed snapshot: the volume could not be read",
  },
  "services.diskSnapshotsFailedUploadBody": {
    message:
      "스냅샷을 스토리지에 저장하지 못해 최근 변경 사항이 백업되지 않았습니다. 기존 스냅샷에는 영향이 없으며 다음 야간 실행 때 다시 시도합니다.",
    description: "Failed snapshot: the object store did not accept it",
  },
  "services.diskSnapshotsFailedConfigBody": {
    message:
      "스냅샷 작업이 올바르게 시작되지 않아 최근 변경 사항이 백업되지 않았습니다. 기존 스냅샷에는 영향이 없습니다. {support}하세요.",
    description: "Failed snapshot: the job was misconfigured",
  },
  "services.diskSnapshotsFailedOtherBody": {
    message:
      "마지막 스냅샷 시도가 실패하여 최근 변경 사항이 백업되지 않았습니다. 기존 스냅샷에는 영향이 없습니다. 다시 발생하면 {support}하세요.",
    description: "Failed snapshot: an unrecognized stage",
  },
  "services.diskSnapshotsOverdueTitle": {
    message: "최근 스냅샷 없음",
    description: "A disk's nightly snapshot did not arrive when expected",
  },
  "services.diskSnapshotsOverdueBody": {
    message:
      "{dueBy}까지 생성되어야 할 야간 스냅샷이 아직 생성되지 않아 이 디스크의 최근 변경 사항이 백업되지 않았습니다. 기존 스냅샷에는 영향이 없습니다. 계속되면 {support}하세요.",
    description:
      "Explains an overdue nightly snapshot; {dueBy} is a local date/time",
  },
  "services.diskSnapshotsNotRunningTitle": {
    message: "스냅샷이 실행되지 않고 있습니다",
    description:
      "The platform could not schedule this disk's nightly snapshots",
  },
  "services.diskSnapshotsNotRunningBody": {
    message:
      "bex가 이 디스크의 야간 스냅샷을 예약하지 못해 새 변경 사항이 백업되지 않고 있습니다. 기존 스냅샷에는 영향이 없습니다. {support}하세요.",
    description:
      "Explains that nightly snapshots cannot be scheduled and whom to contact",
  },
  "services.diskSnapshotsUnavailableTitle": {
    message: "스냅샷을 사용할 수 없습니다",
    description: "Snapshots error state title",
  },
  "services.diskRestoreDatabaseWarning": {
    message:
      "디스크에서 실행 중인 데이터베이스를 복구하려고 디스크를 복원하지 마세요. 실행 중인 데이터베이스의 파일을 덮어쓰면 데이터베이스가 손상될 수 있습니다. 대신 해당 데이터베이스의 자체 백업 및 복원 기능을 사용하세요.",
    description:
      "Render's database-recovery warning, carried verbatim in meaning",
  },
  "services.diskRestoreAction": {
    message: "복원",
    description: "Restore button on a snapshot row",
  },
  "services.diskRestoreTitle": {
    message: "이 스냅샷을 복원할까요?",
    description: "Restore confirmation title",
  },
  "services.diskRestoreWarning": {
    message:
      "서비스가 중지되고, 디스크가 이 스냅샷으로 교체된 뒤 서비스가 다시 시작됩니다. {dataLoss} 이 작업은 되돌릴 수 없습니다.",
    description:
      "Restore confirmation body; {dataLoss} is rendered bold as diskRestoreDataLossClause (w35/m827)",
  },
  "services.diskRestoreDataLossClause": {
    message: "스냅샷 이후에 기록된 모든 데이터는 사라집니다.",
    description:
      "Bold post-snapshot data-loss sentence inside the restore confirmation dialog (w35/m827)",
  },
  "services.diskRestoreConfirm": {
    message: "디스크 복원",
    description: "Restore confirmation action",
  },
  "services.diskUnsupportedType": {
    message:
      "영구 디스크는 마운트할 장기 실행 인스턴스가 필요하므로 Web Service, Private Service, Background Worker에서 사용할 수 있습니다.",
    description:
      "Empty-state body on the Disk tab for a service type that cannot have a disk.",
  },
  "services.diskSudoPrompt": {
    message: "계속하려면 다음을 입력하세요: {phrase}",
    description:
      "Label above the typed-confirmation input for an irreversible disk action.",
  },
  "services.diskConfigTitle": {
    message: "디스크 구성",
    description:
      "Heading of the card holding the disk's mount path and size settings.",
  },
  "services.diskConfigDescription": {
    message: "이 디스크의 마운트 경로와 크기를 구성합니다.",
    description: "Subtitle of the disk configuration card.",
  },
  "services.diskSizeUnit": {
    message: "GB",
    description: "Unit suffix shown beside the disk size input.",
  },
  "services.diskEditAction": {
    message: "편집",
    description: "Button that unlocks the disk size field for editing.",
  },
  "services.diskDeleteCardTitle": {
    message: "디스크 삭제",
    description:
      "Heading of the delete-disk card. Distinct from diskDeleteTitle, which is the confirmation dialog's question.",
  },
  "services.diskDeleteCardDescription": {
    message:
      "디스크가 이 서비스에서 분리되고 디스크의 모든 데이터가 영구적으로 삭제됩니다.",
    description: "Subtitle of the delete-disk card, stating what is lost.",
  },
  "services.diskRestoreStarted": {
    message: "디스크를 복원하는 중입니다. 완료될 때까지 서비스가 중지됩니다.",
    description: "Toast after a restore is requested",
  },
  "services.diskRestorePendingTitle": {
    message: "스냅샷 복원 대기 중",
    description:
      "Status alert title while a disk snapshot restore is queued or stopping the service",
  },
  "services.diskRestoreRunningTitle": {
    message: "스냅샷 복원 진행 중",
    description:
      "Status alert title while a disk snapshot restore Job is actively writing the volume",
  },
  "services.diskRestoreActiveBody": {
    message:
      "스냅샷을 복원하는 동안 서비스가 중지됩니다. 이 복원이 끝날 때까지 다른 복원을 시작할 수 없습니다.",
    description:
      "Status alert body while a disk snapshot restore is pending or running",
  },
  "services.diskRestoreFailedTitle": {
    message: "스냅샷 복원 실패",
    description: "Status alert title when a disk snapshot restore failed",
  },
  "services.diskRestoreFailedBody": {
    message:
      "불완전한 데이터로부터 디스크를 보호하기 위해 서비스가 복제본 0개로 유지되고 있습니다. 아래에서 스냅샷 복원을 다시 시도하거나 디스크를 삭제하여 복구하세요.",
    description:
      "Status alert body explaining 0-replica hold and recovery actions after a failed disk restore",
  },
  "services.diskRestoreSucceededTitle": {
    message: "스냅샷 복원 완료",
    description:
      "Status alert title after the latest disk snapshot restore succeeded",
  },
  "services.diskRestoreSucceededBody": {
    message: "최근 스냅샷 복원이 {completedAt}에 완료되었습니다.",
    description:
      "Status alert body with completion timestamp after a disk snapshot restore succeeded",
  },
  "services.diskRestoreSucceededBodyNoTime": {
    message: "최근 스냅샷 복원이 완료되었습니다.",
    description:
      "Status alert body without timestamp after a disk snapshot restore succeeded",
  },
  "services.navShell": {
    message: "셸",
    description: "Service-detail nav item (running-instance SSH page)",
  },
  "services.navCompute": {
    message: "컴퓨팅",
    description:
      "Service sidebar link to the Compute page: the compute plan, manual scaling and autoscaling, as on Render (w6/m483)",
  },
  "services.eventsCount_other": {
    message: "이벤트 {count}개",
    description:
      "Accessible label for the number of visible service events (plural)",
  },
  "services.eventsCountAtLeast_other": {
    message: "이벤트 {count}개 이상",
    description:
      "Accessible label for the event count badge while older events remain unread (plural)",
  },
  "services.eventsEmptyTitle": {
    message: "아직 이벤트가 없습니다",
    description: "Events tab empty-state title",
  },
  "services.eventsEmpty": {
    message: "배포 및 서비스 변경 내역이 여기에 표시됩니다.",
    description: "Events tab empty-state description",
  },
  "services.eventsErrorTitle": {
    message: "이벤트를 표시할 수 없습니다",
    description: "Events tab query-error title",
  },
  "services.eventsErrorDescription": {
    message: "이 서비스의 이벤트를 불러오지 못했습니다.",
    description: "Events tab query-error description",
  },
  "services.eventsRetry": {
    message: "다시 시도",
    description: "Events tab query-error retry button",
  },
  "services.eventsLoadOlder": {
    message: "이전 이벤트 불러오기",
    description: "Button that loads the next page or earlier event window",
  },
  "services.eventsLoadingOlder": {
    message: "이전 이벤트를 불러오는 중…",
    description: "Busy label while an older service-event page is loading",
  },
  "services.eventsHistoryEnd": {
    message: "이 서비스의 기록 처음까지 모두 확인했습니다.",
    description: "Terminal label after all retained service events are loaded",
  },
  "services.eventsFilter": {
    message: "이벤트 필터",
    description: "Button opening the service event-type filter",
  },
  "services.eventsFilterSelected": {
    message: "이벤트 유형: {count}",
    description: "Event filter button with selected-type count",
  },
  "services.eventsFilterSearch": {
    message: "이벤트 유형 검색",
    description: "Search input for service event types",
  },
  "services.eventsFilterShowAll": {
    message: "모든 이벤트 표시",
    description:
      "Events tab: button in the filtered-to-nothing state that shows every event type again",
  },
  "services.eventsShownOf": {
    message: "{total}개 중 {shown}개 표시",
    description:
      "Events tab: count over the feed while a filter hides some rows; {total} is the loaded count, '20+' while older events remain",
  },
  "services.eventsFilterAll": {
    message: "모든 이벤트",
    description: "Master service event filter option",
  },
  "services.eventsFilterNoMatches": {
    message: "검색과 일치하는 이벤트 유형이 없습니다.",
    description: "Empty search result in the event filter",
  },
  "services.eventsFilterEmptyTitle": {
    message: "일치하는 이벤트 없음",
    description: "Title when loaded history has no selected event types",
  },
  "services.eventsFilterEmpty": {
    message: "이벤트 유형을 더 선택하거나 이전 기록을 불러오세요.",
    description: "Body when loaded history has no selected event types",
  },
  "services.eventsFilterNoneTitle": {
    message: "선택된 이벤트 유형이 없습니다",
    description:
      "Events tab: title when the filter has every event type deselected",
  },
  "services.eventsFilterNone": {
    message: "이벤트를 보려면 유형을 하나 이상 선택하세요.",
    description:
      "Events tab: body when the filter has every event type deselected",
  },
  "services.eventsFilterGroup.deploy": {
    message: "배포",
    description: "Deploy event filter group",
  },
  "services.eventsFilterGroup.serviceStatus": {
    message: "서비스 상태",
    description: "Service-status event filter group",
  },
  "services.eventsFilterGroup.scaling": {
    message: "확장",
    description: "Scaling event filter group",
  },
  "services.eventsFilterGroup.maintenanceMode": {
    message: "유지 보수 모드",
    description: "Maintenance-mode event filter group",
  },
  "services.eventsFilterGroup.edgeCache": {
    message: "엣지 캐시",
    description: "Edge-cache event filter group",
  },
  "services.eventsFilterGroup.configuration": {
    message: "구성",
    description: "bex configuration event filter group",
  },
  "services.eventsFilterGroup.other": {
    message: "기타",
    description:
      "Event filter group holding types the API returned that the dashboard catalog does not know yet",
  },
  "services.eventsActor": {
    message: "{actor}님",
    description: "Actor attribution shown on a service event",
  },
  "services.eventsActorYou": {
    message: "내가 실행",
    description:
      'Actor attribution shown on a service event when the viewer acted (Render\'s "Suspended by you", w3-routine/246); another member reads services.eventsActor',
  },
  "services.eventsDeployReference": {
    message: "배포 {id}",
    description: "Deploy identifier shown on a deploy activity row",
  },
  "services.eventsTriggerRollback": {
    message: "롤백",
    description: "Deploy event trigger: rollback",
  },
  "services.eventsTriggerApi": {
    message: "{client}(으)로 트리거됨",
    description:
      "Deploy event trigger (w1/260): opened with an API key or token by no known person ({client} is the client's User-Agent as sent, or API: keep it literal)",
  },
  "services.eventsTriggerApiBy": {
    message: "{user}님이 {client}(으)로 트리거",
    description:
      "Deploy event trigger (w1/260): another person's deploy with an API key or token ({user} is their email, {client} stays literal)",
  },
  "services.eventsTriggerApiByYou": {
    message: "내가 {client}(으)로 트리거",
    description:
      "Deploy event trigger (w1/260): the viewer's own deploy with an API key or token ({client} stays literal)",
  },
  "services.eventsTriggerManual": {
    message: "대시보드에서 수동으로 트리거됨",
    description: "Cause of a manual Dashboard deployment",
  },
  "services.eventsTriggerManualByYou": {
    message: "내가 대시보드에서 수동으로 트리거",
    description: "Cause of the viewer's manual Dashboard deployment",
  },
  "services.eventsTriggerManualBy": {
    message: "{user}님이 대시보드에서 수동으로 트리거",
    description: "Cause of a manual Dashboard deployment by {user}",
  },
  "services.eventsTriggerEnvUpdated": {
    message: "환경 업데이트됨",
    description: "Cause of a deployment from an environment change",
  },
  "services.eventsTriggerEnvUpdatedByYou": {
    message: "내가 환경을 업데이트",
    description: "Cause of a deployment from the viewer's environment change",
  },
  "services.eventsTriggerEnvUpdatedBy": {
    message: "{user}님이 환경을 업데이트",
    description: "Cause of a deployment from an environment change by {user}",
  },
  "services.eventsTriggerProperty": {
    message: "{property} 업데이트됨",
    description: "The {property} setting that triggered deployment",
  },
  "services.eventsTriggerPropertyByYou": {
    message: "내가 {property} 항목을 업데이트",
    description: "The {property} the viewer changed",
  },
  "services.eventsTriggerPropertyBy": {
    message: "{user}님이 {property} 항목을 업데이트",
    description: "The {property} that {user} changed",
  },
  "services.eventsTriggerRollbackTo": {
    message: "{target}(으)로 롤백",
    description: "The rollback destination, where {target} is a deploy ID",
  },
  "services.eventsTriggerRollbackToByYou": {
    message: "내가 {target}(으)로 롤백",
    description: "The viewer's rollback to deploy {target}",
  },
  "services.eventsTriggerRollbackToBy": {
    message: "{user}님이 {target}(으)로 롤백",
    description: "The rollback to deploy {target} by {user}",
  },
  "services.eventsTriggerNewCommit": {
    message: "새 커밋 자동 배포",
    description: "Cause of an automatic deployment from a commit",
  },
  "services.eventsTriggerNewBuild": {
    message: "새 빌드 자동 배포",
    description: "Cause of an automatic deployment using a linked build",
  },
  "services.eventsTriggerDeployHook": {
    message: "Deploy Hook으로 트리거됨",
    description: "Cause of a deployment from a Deploy Hook",
  },
  "services.eventsTriggerClearCache": {
    message: "빌드 캐시 삭제됨",
    description:
      "Independent notice that the deployment cleared its build cache",
  },
  "services.eventsTriggerDeployedByRender": {
    message: "플랫폼은 다운타임 없이 정기 유지보수를 수행합니다.",
    description: "Cause of a platform maintenance deployment",
  },
  "services.eventsTypeFirstDeployStarted": {
    message: "첫 배포 시작됨",
    description: "Event title when the first deploy starts",
  },
  "services.eventsTypeFirstBuildStarted": {
    message: "첫 빌드 시작됨",
    description: "Event title when the first build starts",
  },
  "services.eventsTypeFirstBuildBlocked": {
    message: "첫 빌드 차단됨",
    description: "Event title when the first build is blocked",
  },
  "services.eventsTypeDeployStarted": {
    message: "배포 시작됨",
    description: "Service activity type: deploy started",
  },
  "services.eventsTypeDeployFinished": {
    message: "배포 종료됨",
    description: "Service activity type: deploy finished",
  },
  "services.eventsTypeZeroDowntimeRedeployStarted": {
    message: "무중단 재배포 시작됨",
    description:
      "Service activity type: a Bex-initiated zero-downtime deploy started for a service",
  },
  "services.eventsTypeZeroDowntimeRedeployEnded": {
    message: "무중단 재배포 종료됨",
    description:
      "Service activity type: a Bex-initiated zero-downtime deploy completed for a service",
  },
  "services.eventsRedeployTrigger.node_replacement": {
    message: "노드 교체됨",
    description:
      "zero_downtime_redeploy_started trigger: drain-guard rolled the service off a node being replaced",
  },
  "services.eventsRedeployTrigger.node_consolidation": {
    message: "오토스케일링으로 노드 제거됨",
    description:
      "zero_downtime_redeploy_started trigger: drain-guard rolled the service off a node marked for Cluster Autoscaler scale-down",
  },
  "services.eventsTypePipelineMinutesExhausted": {
    message: "파이프라인 시간 소진",
    description:
      "Service activity type: a build refused because the workspace used its pipeline minutes",
  },
  "services.eventsTypeEdgeCacheEnabled": {
    message: "엣지 캐시 활성화됨",
    description: "Service activity type: edge caching turned on",
  },
  "services.eventsTypeEdgeCacheDisabled": {
    message: "엣지 캐시 비활성화됨",
    description: "Service activity type: edge caching turned off",
  },
  "services.eventsTypeEdgeCachePurged": {
    message: "엣지 캐시 삭제됨",
    description: "Service activity type: edge cache purged",
  },
  "services.eventsTypeImagePullFailed": {
    message: "이미지 가져오기 실패",
    description: "Service activity type: image pull failed",
  },
  "services.eventsTypeArtifactFetchFailed": {
    message: "아티팩트 가져오기 실패",
    description:
      "Service activity type: a build published by a build source could not be fetched",
  },
  "services.eventsTypeArtifactSourceChanged": {
    message: "빌드 소스 변경됨",
    description:
      "Service activity type: the service's linked build source changed",
  },
  "services.eventsArtifactSourceChanged": {
    message: "빌드 소스 {from} → {to}",
    description:
      "Detail line on artifact_source_changed when switching between two build sources",
  },
  "services.eventsArtifactSourceLinked": {
    message: "빌드 소스 {to}에 연결됨",
    description:
      "Detail line on artifact_source_changed when newly linked to a build source",
  },
  "services.eventsArtifactSourceUnlinked": {
    message: "빌드 소스 {from} 연결 해제됨",
    description:
      "Detail line on artifact_source_changed when detached from a build source",
  },
  "services.eventsBuildReference": {
    message: "빌드 {id}",
    description:
      "Build identifier shown on an artifact_fetch_failed activity row",
  },
  "services.eventsTypeSuspended": {
    message: "일시 중지됨",
    description: "Service activity type: service suspended",
  },
  "services.eventsTypeResumed": {
    message: "재개됨",
    description: "Service activity type: service resumed",
  },
  "services.eventsTypeRestarted": {
    message: "서버 다시 시작됨",
    description: "Service activity type: service restarted",
  },
  "services.eventsTypeInstanceFailed": {
    message: "인스턴스 실패",
    description: "Service activity type: running instance became unhealthy",
  },
  "services.eventsTypeDiskUsageHigh": {
    message: "디스크 사용량 높음",
    description:
      "Service activity type: a service disk is over 80% full (service_disk_usage_high)",
  },
  "services.eventsTypeDiskUsageRecovered": {
    message: "디스크 사용량 정상화",
    description:
      "Service activity type: a service disk dropped back below 80% (service_disk_usage_recovered)",
  },
  "services.eventsDiskUsage": {
    message:
      "디스크 {disk}, {mountPath}: {usage}% 사용 중(임계값 {threshold}%)",
    description: "Disk usage event detail line",
  },
  "services.eventsTypeHardwareFailure": {
    message: "하드웨어 장애",
    description:
      "Service activity type: an instance was lost with the machine it ran on",
  },
  "services.eventsTypeServiceSuspended": {
    message: "서비스 일시 중지됨",
    description: "Service activity type: suspension converged",
  },
  "services.eventsTypeServiceResumed": {
    message: "서비스 재개됨",
    description: "Service activity type: resume converged",
  },
  "services.eventsTypeServiceHibernated": {
    message: "서비스가 절전 상태가 됨",
    description:
      "Service activity type: free-tier idle auto-hibernation — deliberately worded apart from a user-driven suspension",
  },
  "services.eventsTypeServiceWoken": {
    message: "서비스가 절전에서 깨어남",
    description:
      "Service activity type: a sleeping free-tier service woke on an incoming request",
  },
  "services.eventsTypeServiceRecovered": {
    message: "서비스 복구됨",
    description: "Service activity type: unhealthy service recovered",
  },
  "services.eventsTypePlanChanged": {
    message: "인스턴스 유형 변경됨",
    description: "Service activity type: plan changed",
  },
  "services.eventsTypeInstanceCountChanged": {
    message: "인스턴스 수 변경됨",
    description: "Service activity type: manual scale",
  },
  "services.eventsTypeAutoscalingChanged": {
    message: "자동 확장 구성 변경됨",
    description: "Service activity type: autoscaling configuration changed",
  },
  "services.eventsTypeAutoscalingStarted": {
    message: "자동 확장 시작됨",
    description: "Service activity type: autoscaler began a replica change",
  },
  "services.eventsTypeAutoscalingEnded": {
    message: "자동 확장 종료됨",
    description: "Service activity type: autoscaler replica change converged",
  },
  "services.eventsTypeBranchChanged": {
    message: "브랜치 변경됨",
    description: "Service activity type: tracked Git branch changed",
  },
  "services.eventsTypeCommitIgnored": {
    message: "커밋 무시됨",
    description: "Service activity type: matching Git push did not deploy",
  },
  "services.eventsTypeJobStarted": {
    message: "작업 시작됨",
    description: "Service activity type: one-off job started",
  },
  "services.eventsTypeJobCanceled": {
    message: "작업 취소됨",
    description: "Service activity type: one-off job canceled",
  },
  "services.eventsTypeJobRunEnded": {
    message: "작업 종료됨",
    description: "Service activity type: one-off job finished",
  },
  "services.eventsTypeBuildStarted": {
    message: "빌드 시작됨",
    description: "Service activity type: image build started",
  },
  "services.eventsTypeBuildEnded": {
    message: "빌드 종료됨",
    description: "Service activity type: image build finished",
  },
  "services.eventsTypePreDeployStarted": {
    message: "사전 배포 시작됨",
    description: "Service activity type: pre-deploy command started",
  },
  "services.eventsTypePreDeployEnded": {
    message: "사전 배포 종료됨",
    description: "Service activity type: pre-deploy command finished",
  },
  "services.eventsTypeInitialDeployHookStarted": {
    message: "초기 배포 훅 시작됨",
    description: "Service activity type: initial deploy hook started",
  },
  "services.eventsTypeInitialDeployHookEnded": {
    message: "초기 배포 훅 종료됨",
    description: "Service activity type: initial deploy hook finished",
  },
  "services.eventsTypeBranchDeleted": {
    message: "브랜치 삭제됨",
    description: "Service activity type: tracked Git branch deleted",
  },
  "services.eventsTypeMaintenanceModeChanged": {
    message: "유지 보수 모드 구성 변경됨",
    description: "Service activity type: maintenance mode setting changed",
  },
  "services.eventsTypeMaintenanceModeUriUpdated": {
    message: "유지 보수 모드 URI 업데이트됨",
    description: "Service activity type: maintenance mode URI changed",
  },
  "services.eventsInstanceReference": {
    message: "인스턴스 {id}",
    description: "Instance identifier shown on a service event",
  },
  "services.eventsReplicaChange": {
    message: "인스턴스 {from} → {to}",
    description:
      "Instance count from/to summary: an autoscaling start/end's replicas or an instance_count_changed event's counts",
  },
  "services.eventsAutoscalingChange": {
    message: "자동 확장 {from} → {to}",
    description:
      "autoscaling_config_changed detail line; from/to are services.eventsAutoscalingOff or services.eventsAutoscalingRange (w4/568)",
  },
  "services.eventsAutoscalingOff": {
    message: "끔",
    description: "One side of an autoscaling change: autoscaling off (w4/568)",
  },
  "services.eventsAutoscalingRange": {
    message: "인스턴스 {min}–{max}개",
    description:
      "One side of an autoscaling change: its minimum–maximum instances (w4/568)",
  },
  "services.eventsAutoscalingRangeCPU": {
    message: "인스턴스 {min}–{max}개, CPU {cpu}%",
    description:
      "One side of an autoscaling change: its instance range and CPU target (w4/m335)",
  },
  "services.eventsAutoscalingRangeMemory": {
    message: "인스턴스 {min}–{max}개, 메모리 {memory}%",
    description:
      "One side of an autoscaling change: its instance range and memory target (w4/m335)",
  },
  "services.eventsAutoscalingRangeCPUMemory": {
    message: "인스턴스 {min}–{max}개, CPU {cpu}%, 메모리 {memory}%",
    description:
      "One side of an autoscaling change: its instance range and both targets (w4/m335)",
  },
  "services.eventsPlanChange": {
    message: "컴퓨팅 플랜 {from} → {to}",
    description:
      "plan_changed detail line, by the compute plans' names (w4/568, w6/m483)",
  },
  "services.eventsBranchChange": {
    message: "브랜치 {from} → {to}",
    description: "Tracked branch from/to summary",
  },
  "services.eventsAutoDeployDisabledReason.setting_change": {
    message: "설정에서 꺼짐",
    description:
      "auto_deploy_disabled reason: the auto-deploy setting was turned off (w4/m431)",
  },
  "services.eventsAutoDeployDisabledReason.rollback": {
    message: "롤백으로 꺼졌습니다. 이후 푸시가 이를 대체하지 않습니다",
    description:
      "auto_deploy_disabled reason: a dashboard rollback turned auto-deploy off (w4/m431)",
  },
  "services.eventsAutoDeployDisabledReason.manual_deploy": {
    message: "특정 커밋 배포로 꺼졌습니다. 이후 푸시가 이를 대체하지 않습니다",
    description:
      "auto_deploy_disabled reason: a deploy of a specific commit from the dashboard or a deploy hook turned auto-deploy off (w4/m431)",
  },
  "services.eventsBranchDeleted": {
    message: "브랜치 {branch} 삭제됨 — 자동 배포 비활성화",
    description: "Deleted tracked branch summary",
  },
  "services.eventsStatus.succeeded": {
    message: "성공",
    description: "Lifecycle-step outcome badge: succeeded",
  },
  "services.eventsStatus.failed": {
    message: "실패",
    description: "Lifecycle-step outcome badge: failed",
  },
  "services.eventsStatus.canceled": {
    message: "취소됨",
    description: "Lifecycle-step outcome badge: canceled",
  },
  "services.eventsReason.superseded": {
    message: "더 최신 배포가 이 배포를 대체했습니다.",
    description:
      "Deploy/build ended reason: a newer deploy superseded this one",
  },
  "services.eventsReason.image_pull_backoff": {
    message: "런타임이 구성된 이미지를 가져오지 못했습니다.",
    description: "Bounded public image-pull failure reason",
  },
  "services.eventsReason.readiness_failed": {
    message: "실행 중인 인스턴스가 헬스 체크에 실패했습니다.",
    description:
      "Bounded public readiness failure reason; names the health check, as Settings and REST do (w4/m327)",
  },
  "services.eventsReason.root_directory": {
    message: "서비스의 루트 디렉터리와 일치하는 변경 파일이 없습니다.",
    description: "Commit ignored because of root-directory scoping",
  },
  "services.eventsReason.build_filter": {
    message: "변경된 파일이 서비스의 빌드 필터를 통과하지 못했습니다.",
    description: "Commit ignored because of build filters",
  },
  "services.eventsReason.skip_phrase": {
    message: "커밋 메시지에서 이 배포를 건너뛰도록 요청했습니다.",
    description: "Commit ignored because of a Render skip phrase",
  },
  "services.eventsReason.non_zero_exit": {
    message: "실행이 상태 코드 {exitCode}(으)로 종료되었습니다.",
    description:
      "Cron run failure reason: the container exited non-zero (w4/m114)",
  },
  "services.eventsReason.oom_killed": {
    message: "실행 중 메모리가 부족하여 중지되었습니다.",
    description:
      "Cron run failure reason: the container was OOM-killed (w4/m114)",
  },
  "services.eventsReason.instance.non_zero_exit": {
    message:
      "인스턴스의 프로세스가 상태 코드 {exitCode}(으)로 종료되어 다시 시작되었습니다.",
    description:
      "Instance failed reason for a running service: its process crashed (w8/m158)",
  },
  "services.eventsReason.instance.oom_killed": {
    message: "인스턴스의 메모리({memory} 제한)가 부족하여 다시 시작되었습니다.",
    description:
      "Instance failed reason for a running service: killed at its plan's memory limit (w8/m158)",
  },
  "services.eventsReason.instance.readiness_failed_result": {
    message: "실행 중인 인스턴스가 헬스 체크에 실패했습니다: {result}.",
    description:
      'Instance failed reason for a running service whose health check failed, naming what the check got back (w6/m634); {result} is Render\'s English message ("HTTP health check failed with status code 503"), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.instance.oom_killed_no_limit": {
    message: "인스턴스의 메모리가 부족하여 다시 시작되었습니다.",
    description:
      "Instance failed reason for a running service: killed for memory, limit unknown (w8/m158)",
  },
  "services.eventsReason.build.oom_killed": {
    message: "빌드의 메모리가 부족했습니다({memory} 한도).",
    description:
      "Build ended reason: the build ran out of its memory limit, {memory} (w33/m590)",
  },
  "services.eventsReason.build.oom_killed_no_limit": {
    message: "빌드의 메모리가 부족했습니다.",
    description:
      "Build ended reason: the build ran out of memory, limit unknown (w33/m590)",
  },
  "services.eventsReason.instance.evicted": {
    message: "인스턴스가 축출되어 교체되었습니다.",
    description:
      "Instance failed reason for a running service: the kubelet evicted the instance and a replacement started, no reason recorded (w10/m780)",
  },
  "services.eventsReason.instance.evicted_reason": {
    message: "인스턴스가 축출되어 교체되었습니다. {result}",
    description:
      'Instance failed reason for a running service the kubelet evicted, naming why (w10/m780); {result} is Render\'s English evictionReason ("Size of ephemeral filesystem exceeded the limit of 1GB."), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.early_exit": {
    message:
      "인스턴스의 프로세스가 종료되어 다시 시작되었습니다. 서비스는 계속 실행 중이어야 합니다.",
    description:
      "Instance failed reason for a running service: its process ended with status 0 (w8/m158)",
  },
  "services.eventsReason.health_check_restart": {
    message: "인스턴스가 헬스 체크에 계속 실패하여 다시 시작되었습니다.",
    description:
      "Instance failed reason for a running service: the platform restarted an instance that had been serving because its health check kept failing (w5/m816)",
  },
  "services.eventsReason.instance.health_check_restart_result": {
    message:
      "인스턴스가 헬스 체크에 계속 실패하여 다시 시작되었습니다. 마지막 결과: {result}.",
    description:
      'Instance failed reason for a running service restarted for its failing health check, naming what the check last got back (w5/m816); {result} is Render\'s English message ("HTTP health check failed with status code 500"), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.instance.health_check_restart_137": {
    message:
      "종료 코드 137 (SIGKILL): 반복된 헬스 체크 실패로 다시 시작될 때 인스턴스가 정상적으로 종료되지 않았습니다.",
    description:
      "How an instance restarted for its failing health check answered the restart when it exited with 137 (w5/m816): Render's own reading of exit code 137 on render.com/docs/troubleshooting-deploys",
  },
  "services.eventsReason.instance.health_check_restart_exit": {
    message: "다시 시작될 때 프로세스가 상태 {exitCode}(으)로 종료되었습니다.",
    description:
      "How an instance restarted for its failing health check answered the restart when it exited with a status other than 0 or 137 (w5/m816)",
  },
  "services.eventsReason.evicted": {
    message: "실행이 완료되기 전에 노드에서 축출되었습니다.",
    description: "Cron run failure reason: the run's pod was evicted (w4/m114)",
  },
  "services.eventsReason.timed_out": {
    message: "실행이 12시간 제한에 도달하여 중지되었습니다.",
    description:
      "Cron run failure reason: the run exceeded its deadline (w4/m114)",
  },
  "services.eventsReason.retries_exhausted": {
    message: "모든 재시도에 실패했습니다.",
    description: "Backup failure reason: all retry attempts failed (w37/m1114)",
  },
  "services.eventsReason.job.non_zero_exit": {
    message: "작업이 상태 코드 {exitCode}(으)로 종료되었습니다.",
    description:
      "One-off job failure reason: the container exited non-zero (w38/m1052)",
  },
  "services.eventsReason.job.oom_killed": {
    message: "작업의 메모리({memory} 제한)가 부족하여 중지되었습니다.",
    description:
      "One-off job failure reason: killed at its container memory limit, {memory} (w38/m1052)",
  },
  "services.eventsReason.job.oom_killed_no_limit": {
    message: "작업의 메모리가 부족하여 중지되었습니다.",
    description:
      "One-off job failure reason: killed for memory, limit unknown (w38/m1052)",
  },
  "services.eventsReason.job.evicted": {
    message: "작업이 완료되기 전에 노드에서 축출되었습니다.",
    description:
      "One-off job failure reason: the job's pod was evicted, no reason recorded (w38/m1052)",
  },
  "services.eventsReason.job.evicted_reason": {
    message: "작업이 완료되기 전에 노드에서 축출되었습니다. {result}",
    description:
      "One-off job failure reason: the job's pod was evicted, naming why (w38/m1052); {result} is Render's English evictionReason (\"Size of ephemeral filesystem exceeded the limit of 1GB.\"), shown verbatim in every language as Render shows it",
  },
  "services.eventsReason.job.timed_out": {
    message: "작업이 30일 제한에 도달하여 중지되었습니다.",
    description:
      "One-off job failure reason: the job exceeded Render's 30-day deadline (w38/m1052)",
  },
  "services.eventsTypeCronRunStarted": {
    message: "Cron 실행 시작됨",
    description: "Service activity type: cron run started",
  },
  "services.eventsTypeCronRunFinished": {
    message: "Cron 실행 완료됨",
    description: "Service activity type: cron run finished",
  },
  "services.eventsTypeEnvVarsChanged": {
    message: "환경 변수 변경됨",
    description: "Service activity type: environment variables changed",
  },
  "services.eventsTypeEnvironmentChanged": {
    message: "환경 구성 변경됨",
    description:
      "Service activity type: environment variables and secret files changed",
  },
  "services.eventsTypeServiceMoved": {
    message: "서비스 이동됨",
    description:
      "Service activity type: the service was reassigned between projects or environments (service_moved) — distinct from the env-var fact above",
  },
  "services.eventsProjectChange": {
    message: "프로젝트 {from} → {to}",
    description:
      "service_moved detail line: previous and new project name (its id once it no longer exists), or the placement-none placeholder (w4/561)",
  },
  "services.eventsEnvironmentChange": {
    message: "환경 {from} → {to}",
    description:
      "service_moved detail line: previous and new environment name (its id once it no longer exists), or the placement-none placeholder (w4/561)",
  },
  "services.eventsPlacementNone": {
    message: "없음",
    description:
      "Placeholder for an absent side of a service_moved event (assigned from / removed to nothing) or of a plan_changed event (no plan before)",
  },
  "services.eventsTypeEnvGroupLinked": {
    message: "환경 그룹 연결됨",
    description: "Service activity type: environment group linked",
  },
  "services.eventsTypeEnvGroupUnlinked": {
    message: "환경 그룹 연결 해제됨",
    description: "Service activity type: environment group unlinked",
  },
  "services.eventsEnvGroupLinkedNamed": {
    message: "환경 그룹 {name} 연결됨",
    description:
      "Service activity title for env_group_linked naming the group, by its name at the time (w4/563)",
  },
  "services.eventsEnvGroupUnlinkedNamed": {
    message: "환경 그룹 {name} 연결 해제됨",
    description:
      "Service activity title for env_group_unlinked naming the group, by its name at the time (w4/563)",
  },
  "services.eventsCustomDomainAddedNamed": {
    message: "사용자 지정 도메인 {name} 추가됨",
    description:
      "Service activity title for custom_domain_added naming the domain's hostname (w4/m337)",
  },
  "services.eventsCustomDomainRemovedNamed": {
    message: "사용자 지정 도메인 {name} 제거됨",
    description:
      "Service activity title for custom_domain_removed naming the domain's hostname (w4/m337)",
  },
  "services.eventsCustomDomainVerifiedNamed": {
    message: "사용자 지정 도메인 {name} 확인됨",
    description:
      "Service activity title for custom_domain_verified naming the domain's hostname (w4/m337)",
  },
  "services.eventsDisplayNameChange": {
    message: "이름 {from} → {to}",
    description:
      "display_name_changed detail line: the service's name before and after the rename (w4/m337)",
  },
  "services.eventsTypeAutoDeployChanged": {
    message: "자동 배포 업데이트됨",
    description: "Service activity type: auto-deploy setting changed",
  },
  "services.eventsTypeIdleTimeoutChanged": {
    message: "유휴 시간 제한 업데이트됨",
    description: "Service activity type: idle timeout changed",
  },
  "services.eventsTypeDisplayNameChanged": {
    message: "표시 이름 변경됨",
    description: "Service activity type: display name changed",
  },
  "services.eventsTypeCustomDomainAdded": {
    message: "사용자 지정 도메인 추가됨",
    description: "Service activity type: custom domain added",
  },
  "services.eventsTypeCustomDomainRemoved": {
    message: "사용자 지정 도메인 제거됨",
    description: "Service activity type: custom domain removed",
  },
  "services.eventsTypeCustomDomainVerified": {
    message: "사용자 지정 도메인 확인됨",
    description: "Service activity type: custom domain verified",
  },
  "services.eventsTypeDiskCreated": {
    message: "디스크 생성됨",
    description: "Service activity type: persistent disk created",
  },
  "services.eventsTypeDiskUpdated": {
    message: "디스크 업데이트됨",
    description: "Service activity type: persistent disk updated",
  },
  "services.eventsTypeDiskDeleted": {
    message: "디스크 삭제됨",
    description: "Service activity type: persistent disk deleted",
  },
  "services.eventsTypeDiskSnapshotRestored": {
    message: "디스크 스냅샷 복원됨",
    description:
      "Service activity type: persistent disk restored from a snapshot",
  },
  "services.eventsTypeNotificationsChanged": {
    message: "실패 알림 업데이트됨",
    description: "Service activity type: failure notification setting changed",
  },
  "services.eventsTypeSubdomainPolicyChanged": {
    message: "플랫폼 서브도메인 업데이트됨",
    description: "Service activity type: platform subdomain policy changed",
  },
  "services.eventsTypeStaticSiteChanged": {
    message: "Static Site 설정 변경됨",
    description: "Service activity type: static-site configuration changed",
  },
  "services.eventsFilterType.autoDeployEnabled": {
    message: "자동 배포 활성화됨",
    description: "Events filter option for the auto deploy enabled event type",
  },
  "services.eventsFilterType.autoDeployDisabled": {
    message: "자동 배포 비활성화됨",
    description: "Events filter option for the auto deploy disabled event type",
  },
  "services.eventsFilterType.autoDeployChanged": {
    message: "자동 배포 업데이트됨(레거시)",
    description: "Events filter option for the auto deploy changed event type",
  },
  "services.eventsFilterType.publishPathChanged": {
    message: "게시 디렉터리 변경됨",
    description: "Events filter option for the publish path changed event type",
  },
  "services.eventsFilterType.routesChanged": {
    message: "리디렉션 및 리라이트 변경됨",
    description: "Events filter option for the routes changed event type",
  },
  "services.eventsFilterType.headersChanged": {
    message: "헤더 변경됨",
    description: "Events filter option for the headers changed event type",
  },
  "services.eventsFilterType.rootDirectoryChanged": {
    message: "루트 디렉터리 변경됨",
    description:
      "Events filter option for the root directory changed event type",
  },
  "services.eventsFilterType.dockerfilePathChanged": {
    message: "Dockerfile 경로 변경됨",
    description:
      "Events filter option for the dockerfile path changed event type",
  },
  "services.eventsFilterType.dockerContextChanged": {
    message: "Docker 빌드 컨텍스트 변경됨",
    description:
      "Events filter option for the docker context changed event type (w8/m128)",
  },
  "services.eventsFilterType.buildFilterChanged": {
    message: "빌드 필터 변경됨",
    description: "Events filter option for the build filter changed event type",
  },
  "services.eventsFilterType.commandsChanged": {
    message: "명령 변경됨",
    description: "Events filter option for the commands changed event type",
  },
  "services.eventsFilterType.sourceChanged": {
    message: "소스 변경됨",
    description: "Events filter option for the source changed event type",
  },
  "services.eventsFilterType.preDeployCommandChanged": {
    message: "사전 배포 명령 변경됨",
    description:
      "Events filter option for the pre deploy command changed event type",
  },
  "services.eventsFilterType.maxShutdownDelayChanged": {
    message: "최대 종료 지연 시간 변경됨",
    description:
      "Events filter option for the max shutdown delay changed event type",
  },
  "services.eventsFilterType.deployHookRegenerated": {
    message: "Deploy Hook 재생성됨",
    description:
      "Events filter option for the deploy hook regenerated event type",
  },
  "services.eventsTypeBuildSettingsChanged": {
    message: "빌드 및 배포 설정 변경됨",
    description: "Service activity type: build or deploy configuration changed",
  },
  "services.eventsTypePortChanged": {
    message: "포트 변경됨",
    description: "Service activity type: the service's listening port changed",
  },
  "services.eventsTypeServiceChanged": {
    message: "서비스 설정 변경됨",
    description: "Fallback service activity type",
  },
  "services.eventsManualDeploy": {
    message: "수동 배포",
    description: "Button to trigger a new deploy",
  },
  "services.deployMenuLatestCommit": {
    message: "최신 커밋 배포",
    description:
      "Manual Deploy dropdown item, repo-backed service: rebuild and redeploy from the branch's HEAD",
  },
  "services.deployMenuClearCache": {
    message: "빌드 캐시 삭제 후 배포",
    description:
      "Manual Deploy dropdown item (Render parity): rebuild without importing prior build-cache layers when registry caching is enabled; still exports a fresh cache for later deploys",
  },
  "services.deployMenuRestart": {
    message: "서비스 다시 시작",
    description:
      "Manual Deploy dropdown item: restart on the commit or image that is running; never deploys newer commits",
  },
  "services.deployMenuSpecificCommit": {
    message: "특정 커밋 배포",
    description:
      "Manual Deploy dropdown item, repo-backed service (Render parity): deploy a commit by SHA and turn auto-deploy off",
  },
  "services.deployCommitTitle": {
    message: "특정 커밋 배포",
    description: "Title of the dialog that deploys a commit by SHA",
  },
  "services.deployCommitBody": {
    message: "어느 브랜치든 지정한 커밋으로 서비스를 배포합니다.",
    description:
      "Body of the deploy-a-specific-commit dialog. Render's dashboard disables automatic deploys when a specific commit is deployed",
  },
  "services.deployCommitLabel": {
    message: "커밋 SHA",
    description:
      "Label of the commit SHA input in the deploy-a-specific-commit dialog",
  },
  "services.deployCommitInvalid": {
    message: "커밋 SHA를 입력하세요. 7~40자의 16진수 문자여야 합니다.",
    description: "Inline error when the entered commit SHA is malformed",
  },
  "services.deployCommitConfirm": {
    message: "커밋 배포",
    description: "Confirm button of the deploy-a-specific-commit dialog",
  },
  "services.deployCommitAutoDeployWarning": {
    message:
      "실수로 배포되지 않도록 이 서비스의 {autoDeploy}가 비활성화됩니다.",
    description:
      "The dialog's warning while auto-deploy is on (Render's copy); {autoDeploy} is the bolded services.deployCommitAutoDeploy",
  },
  "services.deployCommitAutoDeploy": {
    message: "자동 배포",
    description:
      "The setting's name, bolded inside services.deployCommitAutoDeployWarning",
  },
  "services.deployCommitSearchPlaceholder": {
    message: "커밋 SHA 입력...",
    description:
      "Placeholder of the deploy-a-specific-commit picker's search field (Render's copy)",
  },
  "services.deployCommitListLabel": {
    message: "커밋 선택",
    description: "Accessible name of the picker's list of commits",
  },
  "services.deployCommitColumnCommit": {
    message: "커밋",
    description: "Column header of the picker's short commit SHA",
  },
  "services.deployCommitColumnMessage": {
    message: "메시지",
    description: "Column header of the picker's commit message",
  },
  "services.deployCommitLoadError": {
    message: "최신 커밋을 불러오지 못했습니다.",
    description:
      "The picker could not read the branch's latest commits; a Retry button follows",
  },
  "services.deployCommitEmpty": {
    message: "{branch}에 아직 커밋이 없습니다.",
    description:
      "The branch has no commits; {branch} is the branch name, set as code",
  },
  "services.deployCommitLookupError": {
    message: "{ref}을(를) 조회하지 못했습니다.",
    description:
      "Looking up a typed SHA or ref failed; {ref} is the typed text, set as code; a Retry button follows",
  },
  "services.deployCommitNoMatch": {
    message: "{ref}과(와) 일치하는 커밋이 없습니다.",
    description:
      "The repository has no commit for the typed SHA or ref; {ref} is set as code",
  },
  "services.deployCommitNotACommit": {
    message: "이 링크는 커밋이 아닙니다. 커밋 URL을 붙여 넣으세요.",
    description: "The pasted link is not a commit URL",
  },
  "services.deployCommitNoRecentMatch": {
    message:
      "{branch}의 최근 커밋 중 “{text}”과(와) 일치하는 커밋이 없습니다. 이전 커밋을 찾으려면 SHA로 검색하세요.",
    description:
      "No listed commit matches the typed words; {branch} is set as code, {text} is the typed text",
  },
  "services.deployCommitLookingUp": {
    message: "{ref} 조회 중",
    description: "Screen-reader status while a typed SHA or ref is looked up",
  },
  "services.deployCommitMatches_other": {
    message: "일치하는 커밋 {count}개",
    description:
      "Screen-reader status: how many listed commits match the search (other)",
  },
  "services.deployCommitRetry": {
    message: "다시 시도",
    description: "Button that reads the commits again after a failure",
  },
  "services.deployCommitResetSearch": {
    message: "검색 초기화",
    description: "Button that clears the picker's search",
  },
  "services.restartServiceSuccess": {
    message: "실행 중인 릴리스에서 다시 시작을 시작했습니다.",
    description: "Toast after the header's Restart service is accepted",
  },
  "services.restartServiceError": {
    message: "서비스를 다시 시작하지 못했습니다.",
    description:
      "Toast when the header's Restart service fails and the server gave no reason",
  },
  "services.eventsCancelDeploy": {
    message: "취소",
    description: "Button to cancel an in-progress deploy",
  },
  "services.eventsCancelConfirmTitle": {
    message: "이 배포를 취소할까요?",
    description: "Cancel deploy confirm dialog title",
  },
  "services.eventsCancelConfirmBody": {
    message:
      "진행 중인 배포가 중지됩니다. 이전 배포가 성공했다면 그 배포가 계속 라이브 상태로 유지되고, 그렇지 않다면 제공되는 서비스가 없게 됩니다. 저장한 변경 사항은 그대로 유지되며 다음 배포에 반영됩니다.",
    description:
      "Cancel deploy confirm dialog body when it is unknown whether an earlier deploy is live, so both outcomes are stated (w4/334)",
  },
  "services.eventsCancelConfirmBodyFirstDeploy": {
    message:
      "진행 중인 배포가 중지됩니다. 이 서비스의 첫 배포이므로 아직 라이브 버전이 없습니다. 취소하면 제공되는 서비스가 없게 됩니다.",
    description:
      "Cancel deploy confirm dialog body — the service's first deploy, nothing is serving yet (w4/103)",
  },
  "services.eventsRollback": {
    message: "롤백",
    description: "Button to roll back to a specific deploy",
  },
  "services.eventsRollbackAria": {
    message: "{target}(으)로 롤백",
    description:
      "Accessible name of a deploy row's Rollback control, naming the deploy it restores (w4/m141)",
  },
  "services.eventsCancelDeployAria": {
    message: "배포 {target} 취소",
    description:
      "Accessible name of a deploy row's Cancel control, naming the deploy (w4/m141)",
  },
  "services.eventsDebug": {
    message: "디버그",
    description:
      "Dropdown trigger on an Instance failed event row opening Logs, Metrics and SSH for that instance (w3/162)",
  },
  "services.eventsDebugAria": {
    message: "인스턴스 {instance} 디버그",
    description:
      "Accessible name of an Instance failed row's Debug dropdown trigger, naming the instance (w3/162)",
  },
  "services.eventsDebugSsh": {
    message: "SSH",
    description:
      "SSH shell menu item inside an Instance failed event's Debug dropdown (w3/162)",
  },
  "services.eventsConfirmProceed": {
    message: "계속",
    description: "Confirm dialog proceed button",
  },
  "services.eventsConfirmCancel": {
    message: "돌아가기",
    description: "Confirm dialog cancel button",
  },
  "services.triggerDeploySuccess": {
    message: "배포를 시작했습니다.",
    description: "Toast after triggerDeploy succeeds",
  },
  "services.triggerDeployError": {
    message: "배포를 시작하지 못했습니다.",
    description: "Toast after triggerDeploy fails",
  },
  "services.cancelDeploySuccess": {
    message: "배포를 취소했습니다.",
    description: "Toast after cancelDeploy succeeds",
  },
  "services.cancelDeployError": {
    message: "배포를 취소하지 못했습니다.",
    description: "Toast after cancelDeploy fails",
  },
  "services.rollbackSuccess": {
    message: "롤백을 시작했습니다.",
    description: "Toast after rollbackService succeeds",
  },
  "services.rollbackError": {
    message: "롤백하지 못했습니다.",
    description: "Toast after rollbackService fails",
  },
  "services.eventsStatusLive": {
    message: "라이브",
    description: "Deploy status: live",
  },
  "services.eventsStatusInProgress": {
    message: "진행 중",
    description: "Deploy status: update_in_progress",
  },
  "services.eventsStatusFailed": {
    message: "실패",
    description: "Deploy status: update_failed",
  },
  "services.eventsStatusCanceled": {
    message: "취소됨",
    description: "Deploy status: canceled",
  },
  "services.eventsPreDeployRunning": {
    message: "사전 배포 명령 실행 중",
    description: "Deploy row: the pre-deploy step is in progress",
  },
  "services.eventsPreDeploySucceeded": {
    message: "사전 배포 명령 성공",
    description: "Deploy row: the pre-deploy step passed",
  },
  "services.eventsPreDeployCanceled": {
    message: "사전 배포 명령 취소됨",
    description:
      "Deploy row: the deploy ended (superseded or canceled) while its pre-deploy step was still running",
  },
  "services.eventsPreDeployFailed": {
    message: "사전 배포 명령 실패",
    description:
      "Deploy row: the pre-deploy step failed (distinct from a health-check failure)",
  },
  "services.eventsRolledBackFrom": {
    message: "{target}에서 롤백됨",
    description: "Deploy row: provenance note when trigger=rollback",
  },
  "services.capLimitTitle": {
    message: "서비스 한도에 도달했습니다",
    description:
      "Alert title when the workspace's service creation cap is hit (w7/m9)",
  },
  "services.capLimitUpgrade": {
    message: "요금제 업그레이드",
    description: "Upgrade CTA button inside the cap-limit Alert (w7/m9)",
  },
  "services.freeInstanceHoursExhausted": {
    message:
      "이번 달 무료 인스턴스 사용 한도에 도달했습니다. 계속하려면 유료 컴퓨팅 플랜을 선택하세요.",
    description:
      "Create page's form-level error, and the plan review's error on a move to Free, when the workspace's Free instance hours for the month are spent (FREE_INSTANCE_HOURS_EXHAUSTED), Render's own sentence (w4/m725)",
  },
  "services.networkingTitle": {
    message: "네트워킹",
    description: "Settings Networking card title (w7/m32)",
  },
  "services.networkingDescription": {
    message: "인바운드 HTTP 트래픽을 다음 소스 CIDR로 제한합니다.",
    description: "Settings Networking card description (w7/m32)",
  },
  "services.networkingScalePlanOnly": {
    message:
      "Web Service와 Static Site의 인바운드 IP 규칙은 Scale 요금제 이상에서 사용할 수 있습니다. 이미 설정된 규칙은 계속 적용되며 모두 허용 규칙으로 바꿀 수 있습니다.",
    description:
      "Hint replacing the editable IP rules below the Scale plan (w8/m137)",
  },
  "services.networkingClearAll": {
    message: "모든 트래픽 허용",
    description:
      "Button replacing every inbound IP rule with the allow-all rule below the Scale plan (w8/m137, w8/m157)",
  },
  "services.networkingHint": {
    message:
      "CIDR 블록(예: 203.0.113.0/24)을 입력하고 추가를 누르세요. 규칙이 없으면 모든 인바운드 트래픽이 차단되며, 규칙 0.0.0.0/0은 모든 소스 IP를 허용합니다.",
    description: "Hint below the CIDR list in the Networking card (w7/m32)",
  },
  "services.networkingOpen": {
    message: "모든 소스 IP에 열려 있음",
    description:
      "Shown below the Scale plan when the service has only the allow-all rule (Render default, w7/m32, w8/m157)",
  },
  "services.networkingBlocked": {
    message:
      "규칙 없음: 이 서비스로 들어오는 모든 인바운드 트래픽이 차단됩니다. 모든 소스 IP를 허용하려면 0.0.0.0/0을 추가하세요.",
    description:
      "Warning shown when a service's inbound IP rule list is empty, saved or about to be saved (w8/m157)",
  },
  "services.networkingAdd": {
    message: "허용 목록 항목 추가",
    description: "Button to add a CIDR to the draft list (w7/m32)",
  },
  "services.networkingEntryDescription": {
    message: "설명(선택 사항)",
    description: "Placeholder for a service allowlist entry description",
  },
  "services.networkingCIDR": {
    message: "새 CIDR 블록",
    description: "Accessible label for the add-row CIDR input",
  },
  "services.networkingCIDRRule": {
    message: "규칙 {number}의 CIDR 블록",
    description: "Accessible label for an existing allowlist CIDR row",
  },
  "services.networkingDescriptionLabel": {
    message: "새 규칙 설명",
    description: "Accessible label for the add-row description input",
  },
  "services.networkingDescriptionRule": {
    message: "규칙 {number}의 설명",
    description: "Accessible label for an existing allowlist description row",
  },
  "services.networkingInvalid": {
    message: "올바른 IPv4 또는 IPv6 CIDR 블록을 입력하세요.",
    description: "Validation error for an invalid service allowlist CIDR",
  },
  "services.networkingSave": {
    message: "허용 목록 저장",
    description: "Button to persist the CIDR list (w7/m32)",
  },
  "services.networkingRemove": {
    message: "{cidr} 제거",
    description:
      "Accessible label on the trash icon next to a CIDR tag (w7/m32)",
  },
  "services.networkingMoveUp": {
    message: "{cidr} 위로 이동",
    description: "Accessible label to move an allowlist entry earlier",
  },
  "services.networkingMoveDown": {
    message: "{cidr} 아래로 이동",
    description: "Accessible label to move an allowlist entry later",
  },
  "services.networkingSaved": {
    message: "IP 허용 목록을 업데이트했습니다",
    description: "Toast on successful setServiceIpAllowList mutation (w7/m32)",
  },
  "services.networkingError": {
    message: "IP 허용 목록을 업데이트하지 못했습니다. 다시 시도하세요.",
    description: "Toast on failed setServiceIpAllowList mutation (w7/m32)",
  },
  "services.outboundIpsTitle": {
    message: "아웃바운드 IP 주소",
    description:
      "Title of the Connect menu's Outbound section, Render's Connect → Outbound tab (w4/m711)",
  },
  "services.outboundIpsLead": {
    message:
      "서비스에서 공용 인터넷으로 보내는 네트워크 요청은 다음 IP 주소 또는 범위 중 하나에서 나갑니다.",
    description:
      "First line of the Connect menu's Outbound section, Render's words (w4/m711)",
  },
  "services.outboundIpsDescription": {
    message:
      "이 서비스의 공유 송신 주소입니다. 테넌트 풀 노드의 현재 공개 IP이며, 오토스케일러가 노드를 추가하거나 제거하면 바뀔 수 있습니다.",
    description:
      "Second line of the Connect menu's Outbound section: where bex's shared egress addresses come from (w8/010, w4/m711)",
  },
  "services.outboundIpsCopy": {
    message: "아웃바운드 IP 주소 복사",
    description:
      "Accessible label on the copy button for the whole outbound IP list in the Connect menu (w4/m711)",
  },
  "services.outboundIpsCopied": {
    message: "복사됨",
    description: "Toast after copying the outbound IP addresses (w8/010)",
  },
  "services.outboundIpsCopyError": {
    message: "복사할 수 없습니다",
    description:
      "Toast when clipboard write fails for the outbound IP addresses (w8/010)",
  },
  "services.environmentPageDescription": {
    message:
      "이 서비스가 실행 중에 읽는 모든 값입니다. 값은 직접 표시하기 전까지 가려집니다.",
    description: "Service Environment page introduction",
  },
  "services.environmentEdit": {
    message: "편집",
    description: "Enter the coherent service environment draft",
  },
  "services.environmentMaskedValue": {
    message: "가려진 시크릿 값",
    description: "Accessible label for an unrevealed secret",
  },
  "services.environmentUnchangedMasked": {
    message: "변경 없음(가려짐)",
    description: "Placeholder for an opaque unchanged draft value",
  },
  "services.environmentDuplicateKey": {
    message: '중복된 키 "{key}"는 허용되지 않습니다.',
    description:
      "Draft validation for a variable key or secret file name another row repeats, in Render's words (w4/771); {key} is the repeated name",
  },
  "services.environmentNameRequired": {
    message: "필수 항목",
    description:
      "Draft validation for a blank variable key or secret file name, in Render's words (w4/771)",
  },
  "services.environmentValueRequired": {
    message: "이 새 변수의 값을 입력하세요.",
    description: "Draft validation for a new variable without a value",
  },
  "services.environmentValueNul": {
    message: "값에 NUL 바이트를 포함할 수 없습니다",
    description:
      "Draft validation under an environment variable value with a NUL byte, in Render's words (w21/047, w4/m739)",
  },
  "services.environmentValueWhitespace": {
    message: "값은 공백만으로 구성할 수 없습니다",
    description:
      "Draft validation under an environment variable value of only whitespace, in Render's words (w4/m739)",
  },
  "services.environmentValueTooLarge": {
    message:
      "KEY=value 항목은 최대 131,071바이트까지 가능합니다. 그보다 크면 프로세스를 시작할 수 없습니다. 큰 페이로드에는 시크릿 파일을 사용하세요.",
    description:
      "Draft validation under an environment variable whose KEY=value entry is over the process limit; the server counts UTF-8 bytes, so a Chinese character is 3 (w21/047)",
  },
  "services.environmentPortInvalid": {
    message:
      "PORT는 1에서 65535 사이의 정수여야 하며, 플랫폼이 예약한 18012, 18013, 19099는 사용할 수 없습니다.",
    description:
      "Draft validation under a PORT environment variable the operator would ignore (w21/047)",
  },
  "services.environmentLimit": {
    message:
      "환경 변수는 서비스 또는 그룹당 최대 500개, 총 512 KiB로 제한됩니다.",
    description:
      "Draft validation when the environment variables would exceed bex-api's per-service quota",
  },
  "services.environmentStagedDelete": {
    message: "제거 예정",
    description: "Badge on a staged environment deletion",
  },
  "services.environmentUndo": {
    message: "실행 취소",
    description: "Undo a staged environment deletion",
  },
  "services.environmentUnsavedTitle": {
    message: "저장되지 않은 변경 사항",
    description: "Combined draft save bar heading",
  },
  "services.environmentRestoredTitle": {
    message: "저장되지 않은 변경 사항을 복원했습니다",
    description:
      "Heading of the banner shown when an unsaved env draft is recovered in this tab, after a reload or a session-expiry sign-in (w3/m80)",
  },
  "services.environmentRestoredBody": {
    message:
      "저장하지 않은 환경 편집 내용을 복원했습니다. 내용을 검토한 뒤 저장하거나 취소하세요.",
    description:
      "Body of the restored-draft banner. Names no cause: an ordinary reload restores the draft as a sign-in does (w4/337)",
  },
  "services.environmentRestoredDiscard": {
    message: "복원된 변경 사항 취소",
    description: "Button that throws away a recovered env draft",
  },
  "services.environmentUnsavedVariables_other": {
    message: "변수 {count}개 변경됨",
    description:
      "Draft variable-operation count, composed with the file count at the call site (plural)",
  },
  "services.environmentUnsavedFiles_other": {
    message: "파일 {count}개 변경됨",
    description:
      "Draft file-operation count, composed with the variable count at the call site (plural)",
  },
  "services.environmentSaveOptions": {
    message: "환경 저장 옵션",
    description: "Accessible label for the split save menu",
  },
  "services.environmentSaveOnly": {
    message: "저장만 하기",
    description: "Persist and project without rolling the service",
  },
  "services.environmentSaveDeploy": {
    message: "저장 후 배포",
    description: "Persist and roll the current image once",
  },
  "services.environmentSaveRebuild": {
    message: "저장, 다시 빌드 후 배포",
    description: "Persist then start one source build and deploy",
  },
  "services.environmentSave": {
    message: "저장",
    description:
      "The one save button of a suspended service's Environment, which saves without deploying (Render's plain Save, w1/m700)",
  },
  "services.environmentSaveBuild": {
    message: "저장 후 다시 빌드",
    description:
      "Build source Environment save choice: persist, then start one build of the build source (Render's Save and rebuild, w1/m700)",
  },
  "services.environmentSaveRebuildApply": {
    message: "저장, 다시 빌드 후 다음 실행에 적용",
    description:
      "Cron job Environment save choice: persist, rebuild from source, and use the new values from the next run (w1/m700)",
  },
  "services.environmentSaveApply": {
    message: "저장 후 다음 실행에 적용",
    description:
      "Cron job Environment save choice: persist and use the new values from the next run, without a source build (w1/m700)",
  },
  "services.envVarsUpdatedService": {
    message: "이 서비스의 환경 변수를 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed the variables of a service whose type is unknown, Render's fallback; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedWebService": {
    message: "이 Web Service의 환경 변수를 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed the variables of a web service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedPrivateService": {
    message: "이 Private Service의 환경 변수를 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed the variables of a private service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedBackgroundWorker": {
    message: "이 Background Worker의 환경 변수를 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed the variables of a background worker, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedCronJob": {
    message: "이 Cron Job의 환경 변수를 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed the variables of a cron job, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedStaticSite": {
    message: "이 Static Site의 환경 변수를 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed the variables of a static site, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedBuildSource": {
    message: "이 빌드 소스의 환경 변수를 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed the variables of a build source, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedEnvGroup": {
    message: "이 환경 그룹의 환경 변수를 업데이트했습니다.",
    description:
      "Toast after an environment group's save that changed its variables, Render's; a second line says what the save started or why it could not (w4/801)",
  },
  "services.secretFilesUpdatedService": {
    message: "이 서비스의 시크릿 파일을 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed only the secret files of a service whose type is unknown, Render's fallback; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedWebService": {
    message: "이 Web Service의 시크릿 파일을 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed only the secret files of a web service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedPrivateService": {
    message: "이 Private Service의 시크릿 파일을 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed only the secret files of a private service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedBackgroundWorker": {
    message: "이 Background Worker의 시크릿 파일을 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed only the secret files of a background worker, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedCronJob": {
    message: "이 Cron Job의 시크릿 파일을 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed only the secret files of a cron job, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedStaticSite": {
    message: "이 Static Site의 시크릿 파일을 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed only the secret files of a static site, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedBuildSource": {
    message: "이 빌드 소스의 시크릿 파일을 업데이트했습니다.",
    description:
      "Toast after an Environment save that changed only the secret files of a build source, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedEnvGroup": {
    message: "이 환경 그룹의 시크릿 파일을 업데이트했습니다.",
    description:
      "Toast after an environment group's save that changed only its secret files, Render's; a second line says what the save started or why it could not (w4/801)",
  },
  "services.environmentSavedRefreshFailed": {
    message:
      "환경을 저장했지만 이 페이지를 새로 고치지 못했습니다. 페이지를 다시 불러와 최신 값과 배포 상태를 확인하세요.",
    description:
      "A committed environment patch must not be retried because a follow-up read failed",
  },
  "services.envVarsSaveError": {
    message: "환경 변수를 저장하지 못했습니다. 초안은 그대로 남아 있습니다.",
    description: "Variables card save failure",
  },
  "services.secretFilesSaveError": {
    message: "시크릿 파일을 저장하지 못했습니다. 초안은 그대로 남아 있습니다.",
    description: "Secret Files card save failure",
  },
  "services.environmentDraftStale": {
    message:
      "초안을 작성한 이후 이 환경 그룹이 변경되었을 수 있어 초안을 저장하지 않았습니다. 필요한 내용을 복사하고 초안을 취소한 뒤, 다시 편집하여 최신 버전에서 시작하세요.",
    description:
      "Refusal when a group draft's base revision is no longer current (ENV_GROUP_REVISION_CONFLICT) or predates revision tracking (w4/m161)",
  },
  "services.environmentDiscardTitle": {
    message: "환경 변경 사항을 취소할까요?",
    description: "Dirty navigation guard title",
  },
  "services.environmentDiscardBody": {
    message: "이 변경 사항은 저장되지 않았으며 페이지를 떠나면 사라집니다.",
    description: "Dirty navigation guard explanation",
  },
  "services.environmentKeepEditing": {
    message: "계속 편집",
    description: "Cancel dirty navigation",
  },
  "services.environmentDiscard": {
    message: "취소하고 나가기",
    description: "Confirm dirty navigation",
  },
  "services.envReveal": {
    message: "표시",
    description: "Reveal one masked environment value",
  },
  "services.envRevealOne": {
    message: "{name} 표시",
    description:
      'aria-label of the per-row Reveal button for one env var or secret file; starts with the visible text "Reveal" (w4/499)',
  },
  "services.envHideOne": {
    message: "{name} 숨기기",
    description:
      'aria-label of the per-row Hide button for one env var or secret file; starts with the visible text "Hide" (w4/499)',
  },
  "services.envHide": {
    message: "숨기기",
    description: "Mask one revealed environment value",
  },
  "services.envCopy": {
    message: "환경 변수 복사",
    description: "Copy the complete dotenv export",
  },
  "services.envDownload": {
    message: ".env 다운로드",
    description: "Download the complete dotenv export",
  },
  "services.envCreateEnvGroup": {
    message: "환경 그룹 만들기",
    description:
      "Export menu item: open New Environment Group filled with this service's variables, as Render's does (w4/m739)",
  },
  "services.envCopySuccess": {
    message: "환경을 복사했습니다",
    description: "Toast after the complete dotenv export is copied",
  },
  "services.envCopyOne": {
    message: "{name} 복사",
    description:
      "aria-label of the per-row copy button for one env var or secret file — distinct from the bulk envCopy dotenv export",
  },
  "services.envCopyOneSuccess": {
    message: "{name} 복사됨",
    description:
      "Toast after one env var value or secret file's contents is copied — distinct from the bulk envCopySuccess",
  },
  "services.envCopyOneError": {
    message: "클립보드에 복사하지 못했습니다",
    description: "Toast when the clipboard refuses one copied value",
  },
  "services.envGenerateOne": {
    message: "{name} 생성",
    description: "aria-label of one row's Generate button",
  },
  "services.envAddVariable": {
    message: "변수 추가",
    description: "Add one blank draft variable",
  },
  "services.envAddGenerated": {
    message: "생성된 시크릿",
    description: "Add one previewable generated secret",
  },
  "services.envImport": {
    message: ".env에서 가져오기",
    description: "Open the dotenv import dialog",
  },
  "services.envAddDatastoreUrl": {
    message: "데이터 저장소 URL",
    description:
      "Add variable menu item that opens Render's datastore picker, which adds a Postgres or Key Value URL as a variable (Render's \"Datastore URL\", w4/m1190)",
  },
  "services.envDatastoreBack": {
    message: "뒤로",
    description:
      "Accessible name of the datastore picker's back button, which returns to the Add variable menu (w4/m1190)",
  },
  "services.envDatastoreSelect": {
    message: "데이터 저장소 선택",
    description:
      "Heading of the Add variable › Datastore URL picker (Render's words, w4/m1190)",
  },
  "services.envDatastoreSearchLabel": {
    message: "데이터 저장소 검색",
    description:
      "Accessible name of the datastore picker's search field (Render's label, w4/m1190)",
  },
  "services.envDatastoreSearchPlaceholder": {
    message: "검색",
    description:
      "Placeholder of the datastore picker's search field (w4/m1190)",
  },
  "services.envDatastoreSearching": {
    message: "데이터 저장소를 검색하는 중...",
    description:
      "Datastore picker while the workspace's Postgres and Key Value lists load (Render's words, w4/m1190)",
  },
  "services.envDatastoreSameDataCenter": {
    message: "같은 데이터 센터(내부 URL)",
    description:
      "Datastore picker group: datastores in the service's data center, which add their Internal URL. Render's \"Same region (internal URL)\", naming the data center as bex's dashboard does where Render's names a region (ADR128, w4/m1190)",
  },
  "services.envDatastoreOtherDataCenter": {
    message: "다른 데이터 센터(외부 URL)",
    description:
      'Datastore picker group: datastores in another data center, which add their External URL. Render\'s "Cross-region (external URL)" (ADR128, w4/m1190)',
  },
  "services.envDatastoreNoResults": {
    message: "“{query}”에 대한 결과가 없습니다",
    description:
      "Datastore picker empty state heading when a search matches nothing; {query} is the search text (Render's words, w4/m1190)",
  },
  "services.envDatastoreMightBe": {
    message: "데이터 저장소가 다음 상태일 수 있습니다:",
    description:
      "Datastore picker empty state: lead-in to the reasons a datastore is not listed (Render's words, w4/m1190)",
  },
  "services.envDatastoreSuspended": {
    message: "일시 중지됨",
    description:
      "Datastore picker empty state reason: the datastore is suspended (w4/m1190)",
  },
  "services.envDatastoreRestricted": {
    message: "{isolated} 및/또는 {protected} 환경에 있음",
    description:
      "Datastore picker empty state reason (Render's words, w4/m1190); {isolated} is envDatastoreIsolated and {protected} envDatastoreProtected, each linked to the projects and environments docs",
  },
  "services.envDatastoreIsolated": {
    message: "격리된",
    description:
      "Linked word in envDatastoreRestricted: an environment that blocks cross-environment traffic (w4/m1190)",
  },
  "services.envDatastoreProtected": {
    message: "보호된",
    description:
      "Linked word in envDatastoreRestricted: a protected environment, whose datastores only an Admin may read (w4/m1190)",
  },
  "services.envDatastoreUngrouped": {
    message: "그룹 없는 서비스",
    description:
      "Datastore picker row: the datastore is in no project or environment (Render's words, w4/m1190)",
  },
  "services.envDatastoreUrlError": {
    message:
      "이 데이터 저장소의 URL을 읽을 수 없어 변수를 값 없이 추가했습니다.",
    description:
      "Toast when reading a chosen datastore's connection URL failed: its variable is added without a value, as Render's editor adds it (w4/m1190)",
  },
  "services.envExternalUrlWarning": {
    message:
      "이 변수는 외부 URL을 참조합니다. 외부 URL은 {link}에서만 사용해야 합니다.",
    description:
      "Warning under an Environment Variables row whose value holds a bex Postgres or Key Value External URL in the service's own region, Render's sentence with bex for Render (w1/m699); {link} is envExternalUrlOutside, linked to the datastore docs' external connections section",
  },
  "services.envExternalUrlOutside": {
    message: "bex 외부의 서비스",
    description:
      "The linked words in envExternalUrlWarning (Render links these two words); in other languages, whatever phrase reads naturally as the link",
  },
  "services.envUseInternalUrl": {
    message: "내부 URL 사용",
    description:
      "Button beside the External URL warning: opens Review fix, which offers the datastore's Internal URL (w1/m699)",
  },
  "services.envReviewFixTitle": {
    message: "수정 사항 검토",
    description:
      "Title of the dialog showing a variable's current value over the Internal URL that would replace it (w1/m699)",
  },
  "services.envReviewFixUpdate": {
    message: "업데이트",
    description:
      "Review fix dialog's confirm button: puts the Internal URL in the draft; the editor's Save writes it",
  },
  "services.oidcRecommendationTitle": {
    message: "더 안전한 인증을 위해 OIDC를 사용하세요",
    description:
      "Title of the Managed OIDC recommendation under an Environment card holding long-lived OpenAI, Anthropic, AWS or Google Cloud credentials, Render's words (w1/m701)",
  },
  "services.oidcRecommendationBodyApiKeys": {
    message:
      "수명이 긴 {providers} API 키를 사용하고 있습니다. 보안을 강화하려면 bex에서 관리하는 OIDC로 전환해 자동으로 교체되는 단기 자격 증명을 사용하는 것이 좋습니다.",
    description:
      "The recommendation's text when every provider found is OpenAI or Anthropic (Render says \"API keys\" then); {providers} is the providers' names joined in the viewer's language, e.g. \"OpenAI and Anthropic\"; Render's sentence with bex for Render (w1/m701)",
  },
  "services.oidcRecommendationBodyKeys": {
    message:
      "수명이 긴 {providers} 키를 사용하고 있습니다. 보안을 강화하려면 bex에서 관리하는 OIDC로 전환해 자동으로 교체되는 단기 자격 증명을 사용하는 것이 좋습니다.",
    description:
      "The recommendation's text when an AWS or Google Cloud credential is among those found (Render says \"keys\" then); {providers} is the providers' names joined in the viewer's language, e.g. \"AWS, Google Cloud, and OpenAI\"; Render's sentence with bex for Render (w1/m701)",
  },
  "services.oidcRecommendationSetUp": {
    message: "OIDC 설정",
    description:
      "The recommendation's link to bex's Managed OIDC setup page when one provider is found (w1/m701)",
  },
  "services.oidcRecommendationSetUpProvider": {
    message: "{provider} 설정",
    description:
      "One link per provider to its section of bex's Managed OIDC setup page when several are found; {provider} is the provider's name, e.g. AWS (w1/m701)",
  },
  "services.oidcRecommendationDismiss": {
    message: "닫기",
    description:
      "Accessible name of the button that dismisses the OIDC recommendation for the providers it names, in this browser (w1/m701)",
  },
  "services.envImportTitle": {
    message: ".env에서 추가",
    description: "Dotenv import dialog title, Render's (w4/771)",
  },
  "services.envImportDescription": {
    message:
      ".env 내용을 붙여넣어 여러 환경 변수를 한 번에 추가하세요. 올바른 구문은 {docs}를 참고하세요.",
    description:
      "Dotenv import dialog explanation, Render's sentence (w4/771); {docs} is the envImportDocsLink link to the environment variables docs",
  },
  "services.envImportDocsLink": {
    message: "문서",
    description:
      "Dotenv import dialog: the link text of envImportDescription's {docs}, opening the environment variables docs (w4/771)",
  },
  "services.envImportTextLabel": {
    message: "dotenv 내용",
    description: "Accessible label for the dotenv import textarea",
  },
  "services.envImportPlaceholder": {
    message: "KEY_1=VALUE_1\nKEY_2=VALUE_2\nKEY_3=VALUE_3",
    description: "Dotenv import textarea placeholder, Render's (w4/771)",
  },
  "services.envImportChooseFile": {
    message: "파일 선택",
    description: "Dotenv file picker button",
  },
  "services.envImportAdd": {
    message: "변수 추가",
    description: "Stage parsed dotenv variables",
  },
  "services.envImportReading": {
    message: "파일을 읽는 중…",
    description:
      "Status while a chosen dotenv file is being read; Add waits for it",
  },
  "services.envImportFileError": {
    message: "1 MiB 이하의 읽을 수 있는 텍스트 파일을 선택하세요.",
    description: "Dotenv file read or size error",
  },
  "services.envImportInvalid": {
    message: "잘못된 .env 파일입니다",
    description:
      "Dotenv import error: no line of the text is an assignment, in Render's words (w4/m739)",
  },
  "services.secretFileUpload": {
    message: "파일 업로드",
    description: "Stage multiple local text files",
  },
  "services.secretFileUnreadContent": {
    message:
      "이 파일은 10 MiB보다 커서 내용을 읽지 않았습니다. 파일을 삭제하거나 여기에서 내용을 바꾸세요.",
    description:
      "Secret-file contents dialog: an uploaded file over the 10 MiB read guard was added unread (w4/804)",
  },
  "services.secretFileContentRequired": {
    message: "이 새 파일의 내용을 추가하세요.",
    description: "Draft validation for missing new-file content",
  },
  "services.secretFileLimit": {
    message:
      "시크릿 파일은 서비스 또는 그룹당 500개까지, 전체 크기는 1 MiB까지 가능합니다.",
    description:
      "Draft validation when the secret files would exceed bex-api's per-service quota: 500 files, 1 MiB of contents (names not counted), Render's 1 MB (w4/m363)",
  },
  "services.secretFileViewContent": {
    message: "내용 보기",
    description: "Reveal or inspect secret-file contents in a dialog",
  },
  "services.secretFileViewContentOne": {
    message: "{name} 내용 보기",
    description:
      "Accessible name for View contents once the file has a name (m101/t013)",
  },
  "services.secretFileViewSecretFile": {
    message: "시크릿 파일 보기",
    description:
      "Read-only linked environment group row button to open a secret file's contents (Render's View secret file)",
  },
  "services.secretFileViewSecretFileOne": {
    message: "시크릿 파일 {name} 보기",
    description:
      "Accessible name for View secret file naming the file (starts with the visible label)",
  },
  "services.secretFileEditContent": {
    message: "내용 편집",
    description: "Edit staged secret-file contents in a dialog",
  },
  "services.secretFileEditContentOne": {
    message: "{name} 내용 편집",
    description:
      "Accessible name for Edit contents once the file has a name (m101/t013)",
  },
  "services.secretFileContentDialogTitle": {
    message: "{name} 내용",
    description: "Secret-file content dialog title",
  },
  "services.secretFileContentDialogDescription": {
    message:
      "이 파일은 다음 배포 이후 /etc/secrets에 읽기 전용으로 마운트됩니다.",
    description: "Secret-file content dialog explanation",
  },
  "services.secretFileContentDialogDescriptionDocker": {
    message:
      "이 파일은 다음 배포 이후 /etc/secrets에 읽기 전용으로 마운트됩니다. Docker 빌드에서도 빌드 컨텍스트의 루트에서 이 파일을 찾을 수 있으므로, 이미지에 포함되지 않도록 .dockerignore에 나열하세요.",
    description:
      "Secret-file content dialog explanation for a Docker-runtime service: the build context also receives the file, as on Render (w8/253)",
  },
  "services.secretFileLoadingContent": {
    message: "내용을 불러오는 중…",
    description: "Secret-file content reveal progress",
  },
  "services.secretFileContentDone": {
    message: "완료",
    description: "Close and stage secret-file content edits",
  },
  "services.secretFileUntitled": {
    message: "이름 없는 파일",
    description: "Fallback title for a new unnamed secret file",
  },
  "services.secretFileDelete": {
    message: "시크릿 파일 삭제",
    description: "Accessible label for a staged secret-file deletion",
  },
  "services.secretFileDeleteOne": {
    message: "시크릿 파일 {name} 삭제",
    description:
      "Accessible name for Delete secret file once the file has a name (m101/t013)",
  },
  "services.envGroupsLinkedTitle": {
    message: "연결된 환경 그룹",
    description: "Service-side environment group card title",
  },
  "services.envGroupsLinkedCount": {
    message: "연결됨({count})",
    description: "Count of groups linked to this service",
  },
  "services.envGroupsAvailableCount": {
    message: "연결 가능({count})",
    description: "Count of groups available to link",
  },
  "services.envGroupsNoneLinked": {
    message: "이 서비스에 연결된 환경 그룹이 없습니다.",
    description: "Service group empty linked state",
  },
  "services.envGroupsAvailableTitle": {
    message: "연결 가능",
    description:
      "Available-groups heading while the service's environment is still resolving (no count yet)",
  },
  "services.envGroupsScopeLoading": {
    message: "이 서비스의 환경을 공유하는 그룹을 확인하는 중…",
    description:
      "Available groups wait for the service's environment scope (w4/217)",
  },
  "services.envGroupsOrderReading": {
    message: "어느 연결 그룹이 우선하는지 확인하는 중…",
    description:
      "Link order is being re-read after a link change; no winner is claimed until it lands (w4/322)",
  },
  "services.envGroupsOrderFailed": {
    message:
      "연결했지만 어느 그룹이 우선하는지 확인하지 못했습니다. 순서를 다시 불러와 확인하세요.",
    description:
      "The post-write Server read failed; the write stands, precedence stays unclaimed until a retry succeeds (w4/322)",
  },
  "services.envGroupsScopeError": {
    message: "이 서비스에 연결할 수 있는 그룹을 확인하지 못했습니다.",
    description:
      "Scope index failed; nothing is offered until a retry succeeds (w4/217)",
  },
  "services.envGroupsScopeEnvironmentMissing": {
    message:
      "이 서비스의 환경이 불러온 환경 목록에 없어 연결할 그룹을 표시하지 않습니다. 다시 시도하여 새로 고치세요.",
    description:
      "The service reports an Environment the authorized scope index lacks even after a refresh; never falls back to Workspace (w4/220)",
  },
  "services.envGroupsNoneInScope": {
    message:
      "이 서비스의 환경을 공유하는 연결되지 않은 그룹이 없습니다. 여기에서 그룹을 만들거나 기존 그룹을 이 환경으로 옮기세요.",
    description:
      "Unlinked groups exist, but none in this service's environment scope (w4/217)",
  },
  "services.envGroupsNoneAvailable": {
    message: "워크스페이스의 모든 환경 그룹이 이미 연결되어 있습니다.",
    description: "Service group empty available state",
  },
  "services.envGroupsNoneAvailableCreate": {
    message:
      "워크스페이스에 환경 그룹이 아직 없습니다. 이 서비스의 변수와 시크릿 파일로 그룹을 만드세요.",
    description: "Service group create-first empty state",
  },
  "services.envEditingTitle": {
    message: "환경 변수 편집 중",
    description:
      "Variables card footer title while the draft is open and holds no change yet (says Unsaved changes once it does)",
  },
  "services.secretFilesEditingTitle": {
    message: "시크릿 파일 편집 중",
    description:
      "Secret Files card footer title while the draft is open and holds no change yet (says Unsaved changes once it does)",
  },
  "services.environmentNoChanges": {
    message: "아직 변경 사항이 없습니다.",
    description:
      "Edit bar line while the open environment draft holds no change: what to do next",
  },
  "services.envAddOptions": {
    message: "변수를 추가하는 다른 방법",
    description:
      "Accessible name of the chevron beside Add variable that opens the other ways to add (generated secret, .env import)",
  },
  "services.secretFilesReloadWithVariables": {
    message: "위에서 다시 시도하면 변수와 함께 다시 불러옵니다.",
    description:
      "Secret Files card line when both lists failed to load: the variables card's Try again reloads the files too, so this card has no button of its own",
  },
  "services.createSubmitWeb": {
    message: "Web Service 배포",
    description:
      "Create-wizard submit button for a web service (Render's 'Deploy web service')",
  },
  "services.createSubmitPrivate": {
    message: "Private Service 배포",
    description: "Create-wizard submit button for a private service",
  },
  "services.createSubmitWorker": {
    message: "Background Worker 배포",
    description: "Create-wizard submit button for a background worker",
  },
  "services.createSubmitCron": {
    message: "Cron Job 배포",
    description:
      "Create-wizard submit button for a cron job (Render's 'Deploy cron job')",
  },
  "services.createSubmitStatic": {
    message: "Static Site 배포",
    description: "Create-wizard submit button for a static site",
  },
  "services.createSourceEdit": {
    message: "편집",
    description:
      "Button on the chosen repository's summary row that reopens the source picker",
  },
  "services.createSourceEditLabel": {
    message: "소스 변경",
    description:
      "Accessible name of the Edit button on the chosen repository's summary row ({repo} = owner/name)",
  },
  "services.createBlockedSource": {
    message: "계속하려면 소스를 선택하세요.",
    description:
      "Create-wizard action bar: why Deploy is held while no source is chosen",
  },
  "services.createFieldNameDescription": {
    message: "이 서비스의 고유한 이름입니다.",
    description: "Create-wizard Name row description",
  },
  "services.createFieldRuntimeDescription": {
    message: "이 서비스의 런타임 환경을 선택하세요.",
    description: "Create-wizard Language/runtime row description",
  },
  "services.createFieldBranchDescription": {
    message: "빌드하고 배포할 Git 브랜치입니다.",
    description: "Create-wizard Branch row description",
  },
  "services.createFieldBuildCommandDescription": {
    message: "배포할 때마다 먼저 이 명령으로 앱을 빌드합니다.",
    description:
      "Create-wizard Build Command row description (native runtimes)",
  },
  "services.createFieldStartCommandDescription": {
    message: "배포할 때마다 이 명령으로 앱을 시작합니다.",
    description: "Create-wizard Start Command row description",
  },
  "services.createFieldDockerCommandDescription": {
    message:
      "선택 사항: Dockerfile의 CMD 및 ENTRYPOINT 명령을 다른 명령으로 덮어써 서비스를 시작합니다.",
    description: "Create-wizard Docker Command row description (Advanced)",
  },
  "services.createFieldPlanDescription": {
    message: "서비스가 실행되는 인스턴스입니다. 언제든지 변경할 수 있습니다.",
    description: "Create-wizard compute plan row description",
  },
  "services.createEnvVarsDescription": {
    message:
      "환경별 설정과 시크릿(API 키 등)을 지정하고 코드에서 그 값을 읽으세요.",
    description: "Create-wizard Environment Variables card description",
  },
  "services.createBlockedPublishPath": {
    message: "계속하려면 게시 디렉터리를 입력하세요.",
    description:
      "Create-wizard action bar: Deploy is held until a static site has a publish directory",
  },
  "services.createBlockedSchedule": {
    message: "계속하려면 올바른 일정을 입력하세요.",
    description:
      "Create-wizard action bar: Deploy is held until a cron job has a valid schedule",
  },
  "services.createBlockedCommands": {
    message: "계속하려면 빌드 명령과 시작 명령을 입력하세요.",
    description:
      "Create-wizard action bar: Deploy is held until the native runtime's build and start commands are filled",
  },
  "services.createBlockedPort": {
    message: "계속하려면 올바른 포트를 입력하세요.",
    description:
      "Create-wizard action bar: Deploy is held while the port is out of range",
  },
  "services.createBlockedDisk": {
    message: "계속하려면 올바른 디스크 마운트 경로와 크기를 입력하세요.",
    description:
      "Create-wizard action bar: Deploy is held while a drafted disk has no valid mount path or size (w4/m652)",
  },
  "services.createBuildSourceAutoDeployHint": {
    message:
      "연결된 빌드 소스의 새 빌드가 성공할 때마다 이 서비스를 자동으로 배포합니다.",
    description:
      "Create service wizard: Auto-Deploy toggle description when creating from a Build Source",
  },
  "services.buildSourceKindGit": {
    message: "Git 저장소",
    description: "Badge or label for a git-backed Build Source",
  },
  "services.buildSourceKindImage": {
    message: "컨테이너 이미지",
    description: "Badge or label for an image-backed Build Source",
  },
  "services.sourceBuildSourceIdLabel": {
    message: "빌드 소스 ID",
    description: "Accessible field name for copying a Build Source ID",
  },
  "services.sourceBuildSourceIdCopied": {
    message: "빌드 소스 ID를 복사했습니다",
    description: "Toast shown after copying a Build Source ID",
  },
  "services.sourceBuildSourceIdCopyFailed": {
    message: "빌드 소스 ID를 복사하지 못했습니다",
    description: "Toast shown when copying a Build Source ID fails",
  },
  "services.deployMenuLatestReference": {
    message: "최신 참조 배포",
    description:
      'Manual Deploy dropdown item, image-backed service (Render\'s "Deploy latest reference"): re-pull the saved image tag',
  },
  "services.deployMenuManageBuilds": {
    message: "빌드 관리",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: a link to its Build Source's builds",
  },
  "services.deployMenuMinutesUsedUp": {
    message: "워크스페이스의 파이프라인 분을 모두 사용했습니다.",
    description:
      "Tooltip on a Manual Deploy item disabled because the workspace's pipeline minutes are spent, for a Build-Source-linked service (Render's text)",
  },
  "services.deployCancelTitle": {
    message: "진행 중인 배포를 취소할까요?",
    description:
      "Title of the dialog Manual Deploy opens under the Override policy while a deploy is in progress",
  },
  "services.deployCancelBody": {
    message:
      "다른 {deploy}가 진행 중입니다. 새 배포를 시작하면 진행 중인 배포가 취소됩니다.",
    description:
      "Body of that dialog; {deploy} is a link to the in-progress deploy named by services.deployCancelDeployLink",
  },
  "services.deployCancelDeployLink": {
    message: "배포",
    description: "The link text inside services.deployCancelBody",
  },
  "services.deployCancelPolicy": {
    message:
      "대신 진행 중인 배포가 끝나기를 기다리려면 워크스페이스의 {policy}을 변경하세요.",
    description:
      "Second line of that dialog; {policy} is a link to Workspace Settings named by services.deployCancelPolicyLink",
  },
  "services.deployCancelPolicyLink": {
    message: "중복 배포 정책",
    description: "The link text inside services.deployCancelPolicy",
  },
  "services.deployCancelNeverMind": {
    message: "취소",
    description: "Cancel button of that dialog: triggers nothing",
  },
  "services.deployCancelConfirm": {
    message: "확인",
    description:
      "Confirm button of that dialog: triggers the deploy and cancels the one in progress",
  },
  "services.deployQueuedToast": {
    message: "현재 배포가 끝나면 배포가 시작됩니다.",
    description:
      "Info toast when Manual Deploy's deploy waits behind the one in progress (Overlapping Deploy Policy Wait)",
  },
  "services.deployQueuedView": {
    message: "서비스 배포 보기",
    description: "Action on that toast: opens the service's Deploys list",
  },
  "services.deployMenuLatestBuild": {
    message: "최신 빌드 배포",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: deploy the latest succeeded build from the Build Source",
  },
  "services.deployMenuSpecificBuild": {
    message: "특정 빌드 배포…",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: pick a specific succeeded build (bld-…) to deploy",
  },
  "services.deployBuildTitle": {
    message: "특정 빌드 배포",
    description: "Title of the dialog to pick a specific Build Source build",
  },
  "services.deployBuildBody": {
    message:
      "연결된 빌드 소스에서 성공한 빌드를 선택해 이 서비스에 배포하세요.",
    description:
      "Description in the dialog to pick a specific Build Source build",
  },
  "services.deployBuildConfirm": {
    message: "빌드 배포",
    description: "Confirm button label in the deploy-a-specific-build dialog",
  },
  "services.deployBuildListLabel": {
    message: "연결된 빌드 소스의 빌드 목록",
    description:
      "Accessible label for the build list inside the deploy-a-specific-build dialog",
  },
  "services.deployBuildEmpty": {
    message:
      "이 빌드 소스에는 아직 빌드가 없습니다. 먼저 빌드 소스에서 빌드를 실행하세요.",
    description:
      "Empty state in the deploy-a-specific-build dialog when no builds exist",
  },
  "services.deployBuildLoadError": {
    message: "이 빌드 소스의 빌드 목록을 불러오지 못했습니다.",
    description:
      "Error message in the deploy-a-specific-build dialog when fetching builds fails",
  },
  "services.deployBuildNoSucceeded": {
    message: "아직 배포할 수 있는 성공한 빌드가 없습니다.",
    description:
      "Notice in the deploy-a-specific-build dialog when builds exist but none succeeded",
  },
  "services.buildStatusCreated": {
    message: "대기 중",
    description: "Build Source build status badge: created/queued",
  },
  "services.buildStatusInProgress": {
    message: "빌드 중",
    description: "Build Source build status badge: in_progress",
  },
  "services.buildStatusSucceeded": {
    message: "성공",
    description: "Build Source build status badge: succeeded",
  },
  "services.buildStatusFailed": {
    message: "실패",
    description: "Build Source build status badge: failed",
  },
  "services.buildStatusCanceled": {
    message: "취소됨",
    description: "Build Source build status badge: canceled",
  },
  "services.navJobs": {
    message: "일회성 작업",
    description:
      "Service-detail nav item: Render's One-Off Jobs page, under Manage (w6/m999)",
  },
  "services.jobsEmptyTitle": {
    message: "일회성 작업",
    description:
      "Title of the One-Off Jobs page's empty state (Render's words, w6/m999)",
  },
  "services.jobsEmptyDescription": {
    message: "이 서비스의 최신 빌드 이미지로 독립 실행형 작업을 실행합니다.",
    description:
      "First sentence of the One-Off Jobs empty state, before its Learn more link (Render's words, w6/m999)",
  },
  "services.jobsLearnMore": {
    message: "자세히 알아보기.",
    description:
      "Link in the One-Off Jobs empty state to the docs (Render's words, w6/m999)",
  },
  "services.jobsEmptyLine": {
    message: "이 {type}에는 일회성 작업이 없습니다.",
    description:
      "Second line of the One-Off Jobs empty state; {type} is the service type's name in lower case (Render's words, w6/m999)",
  },
  "services.jobsLoadFailed": {
    message: "이 {type}의 일회성 작업을 불러오는 중 문제가 발생했습니다.",
    description:
      "Warning on the One-Off Jobs page when the list could not be read; {type} is the service type's name (Render's words, w6/m999)",
  },
  "services.jobsThisService": {
    message: "서비스",
    description:
      "The word for the service while its type is not known yet, in services.jobsLoadFailed (w6/m999)",
  },
  "services.jobsMore": {
    message: "일회성 작업을 더 보시겠습니까? {link}로 가져오세요.",
    description:
      "Note under a full page of 100 jobs (Render's words, w6/m999); {link} is a link whose text is services.jobsMoreLink",
  },
  "services.jobsMoreLink": {
    message: "API",
    description:
      "Link text inside services.jobsMore, to the list-jobs API docs (w6/m999)",
  },
  "services.jobStatusPending": {
    message: "대기 중",
    description:
      "One-off job status badge: created, not started (Render's words, w6/m999)",
  },
  "services.jobStatusRunning": {
    message: "실행 중",
    description:
      "One-off job status badge: started, not finished (Render's words, w6/m999)",
  },
  "services.jobStatusSucceeded": {
    message: "성공",
    description:
      "One-off job status badge: finished with exit 0 (Render's words, w6/m999)",
  },
  "services.jobStatusFailed": {
    message: "실패",
    description:
      "One-off job status badge: finished with an error (Render's words, w6/m999)",
  },
  "services.jobStatusCanceled": {
    message: "취소됨",
    description: "One-off job status badge: canceled (Render's words, w6/m999)",
  },
  "services.jobStatusUnknown": {
    message: "알 수 없음",
    description:
      "One-off job status badge: finished with a status the page does not know (Render's words, w6/m999)",
  },
  "services.jobFieldId": {
    message: "작업 ID",
    description:
      "Label of a one-off job's id in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldPlan": {
    message: "플랜 ID",
    description:
      "Label of a one-off job's plan id in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldCommand": {
    message: "시작 명령",
    description:
      "Label of a one-off job's start command in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldCreated": {
    message: "생성됨",
    description:
      "Label of when a one-off job was created in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldStarted": {
    message: "시작됨",
    description:
      "Label of when a one-off job started in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldFinished": {
    message: "종료됨",
    description:
      "Label of when a one-off job finished in its open row (Render's words, w6/m999)",
  },
  "services.jobErrorTitle": {
    message: "오류",
    description:
      "Label of the critical notice above a failed one-off job's logs, carrying the job's failure reason (Render's word, w6/265)",
  },
  "services.jobLogsExpired_other": {
    message: "작업 로그는 {count}일 동안만 보관됩니다.",
    description:
      "Notice in a one-off job's open row in place of its logs when the job is older than the workspace plan's log retention; count is that plan's days (w6/265, after Render's 7-day notice)",
  },
  "services.jobLogsExpiredStreams": {
    message:
      "{link}을(를) 사용하여 로그를 실시간으로 로깅 제공업체에 전송하세요.",
    description:
      "Second sentence of the expired-logs notice in a one-off job's open row, after Render's 'Use Log Streams to ship logs in real time to your logging provider.' (w2/m1102); {link} is services.jobLogsExpiredStreamsLink, linking /observability#log-streams",
  },
  "services.jobLogsExpiredStreamsLink": {
    message: "로그 스트림",
    description:
      "Link text inside services.jobLogsExpiredStreams: Render's name for the Log Streams page",
  },
  "services.jobCopyFailed": {
    message: "클립보드에 복사하지 못했습니다.",
    description: "Toast when copying a one-off job's field failed (w6/m999)",
  },
  "services.upgradeJobsTitle": {
    message: "일회성 작업 사용",
    description:
      "Title of the upgrade dialog a Free service's One-Off Jobs tab opens (Render's \"Enable One-Off Jobs\", w6/m999)",
  },
  "services.upgradeJobsUnsupported": {
    message: "무료 컴퓨트 플랜에서는 일회성 작업을 지원하지 않습니다.",
    description:
      "Why a Free service has no one-off jobs, the first sentence of the One-Off Jobs tab's upgrade dialog (Render's words, w6/m999); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeIncludesJobs": {
    message: "일회성 작업",
    description:
      'List line in the upgrade dialog: Starter can run one-off jobs (Render\'s "One-off jobs", w6/m999)',
  },
};

export default koServices;
