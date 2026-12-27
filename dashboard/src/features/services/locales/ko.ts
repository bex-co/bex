const koServices: Record<string, string> = {
  "services.protectedConfirmationTitle": "보호된 환경 확인",
  "services.protectedConfirmationBody":
    '보호된 환경에 속한 서비스입니다: "{name}". 계속하려면 bex-api가 반환한 sudo 명령을 정확히 입력하세요.',
  "services.protectedConfirmationPrompt":
    "확인하려면 아래에 다음을 입력하세요: {phrase}",
  "services.connect": "연결",
  "services.connectSSH": "SSH",
  "services.openBrowserTerminal": "브라우저 터미널 열기",
  "services.connectInternal": "내부",
  "services.connectInternalLead":
    "이 워크스페이스의 모든 bex 서비스는 사설 네트워크로 내부 통신할 수 있습니다. 단, 경계를 넘는 트래픽을 차단한 환경은 예외입니다.",
  "services.connectInternalFreeNote":
    "무료 Web Service는 프라이빗 네트워크 트래픽을 받을 수 없습니다. 내부 주소를 사용하려면 업그레이드하세요.",
  "services.headerServiceAddress": "서비스 주소",
  "services.openPorts": "열린 포트",
  "services.openPortsPrimary": "기본",
  "services.internalCopy": "내부 주소 복사",
  "services.internalCopied": "내부 주소를 복사했습니다",
  "services.internalCopyError": "내부 주소를 복사하지 못했습니다",
  "services.sshCopy": "SSH 명령 복사",
  "services.sshCopied": "SSH 명령을 복사했습니다",
  "services.sshCopyError": "SSH 명령을 복사하지 못했습니다",
  "services.sshUnavailable": "SSH를 사용할 수 없습니다",
  "services.sshUnavailableHint":
    "SSH를 사용하려면 실행 중인 유료 Web Service, Private Service 또는 Background Worker와 활성 게이트웨이가 필요합니다.",
  "services.sshUnavailableSuspended":
    "이 서비스는 일시 중지되었습니다. SSH로 연결하려면 서비스를 재개하세요.",
  "services.sshUnavailableSuspendedFree":
    "이 서비스는 일시 중지되었고, SSH에는 유료 컴퓨팅 플랜이 필요합니다. 재개하면 트래픽은 복구되지만 무료 서비스에는 여전히 셸 액세스가 포함되지 않습니다.",
  "services.sshUnavailableSuspendedUnpaid":
    "이 서비스는 일시 중지되었고, SSH에는 유료 컴퓨팅 플랜이 필요합니다. 재개하면 트래픽은 복구되지만 셸 액세스에는 여전히 유료 플랜이 필요합니다.",
  "services.sshUnavailableFree":
    "SSH에는 유료 컴퓨팅 플랜이 필요합니다. 무료 서비스에는 셸 액세스가 포함되지 않습니다.",
  "services.sshUnavailablePendingPaidPlan":
    "SSH에는 유료 컴퓨팅 플랜이 필요하지만 이 서비스는 아직 무료 플랜으로 실행 중입니다. 배포하면 저장된 컴퓨팅 플랜이 적용됩니다.",
  "services.sshUnavailableApplyingPaidPlan":
    "SSH에는 유료 컴퓨팅 플랜이 필요하지만 이 서비스는 아직 무료 플랜으로 실행 중입니다. 저장된 컴퓨팅 플랜은 현재 배포가 끝나면 적용됩니다.",
  "services.sshRemedyResume": "서비스 재개",
  "services.sshRemedyChangePlan": "컴퓨팅 플랜 변경",
  "services.shellDescription":
    "터미널에서 실행 중인 서비스 인스턴스의 셸을 엽니다.",
  "services.upgradeShellTitle": "셸 액세스 사용 설정",
  "services.upgradeDiskTitle": "디스크 액세스 사용 설정",
  "services.upgradeDescription":
    "인스턴스를 업그레이드하고 bex를 더 잘 활용하세요.",
  "services.upgradeShellUnsupported":
    "무료 컴퓨팅 플랜에서는 셸이 지원되지 않습니다.",
  "services.upgradeDiskUnsupported":
    "무료 컴퓨팅 플랜에서는 디스크가 지원되지 않습니다.",
  "services.upgradeBody":
    "{unsupported} {plan} 컴퓨팅 플랜으로 업그레이드하면 다음도 포함됩니다:",
  "services.upgradeIncludesZeroDowntime": "다운타임 없음",
  "services.upgradeIncludesShell": "웹 셸 및 SSH 액세스",
  "services.upgradeIncludesDisks": "영구 디스크",
  "services.upgradeIncludesScaling": "스케일링",
  "services.upgradeReview": "업그레이드 옵션 검토",
  "services.upgradeBadgeNotice": "이 기능을 사용하려면 {link}.",
  "services.upgradeBadgeLink": "컴퓨팅 플랜을 업그레이드하세요",
  "services.shellSampleWelcome": "bex Shell에 오신 것을 환영합니다.",
  "services.shellSampleIntro": "셸로 할 수 있는 일은 다음과 같습니다:",
  "services.shellSampleInteract": "서비스와 원격으로 상호작용하기",
  "services.shellSampleCareful":
    "조심하세요, 우주비행사님! 지금 실제 프로덕션 환경에 있습니다.",
  "services.shellManageKeys": "SSH 공개 키 관리",
  "services.shellUnavailableTitle": "셸 액세스를 사용할 수 없습니다",
  "services.shellUnavailableBody":
    "셸 액세스에는 실행 중인 유료 Web Service, Private Service 또는 Background Worker와 활성 SSH 게이트웨이가 필요합니다.",
  "services.shellWebTitle": "웹 셸",
  "services.shellHeaderCommand": "SSH 명령:",
  "services.shellHeaderWithoutSsh":
    "SSH를 설정하지 않고 서비스 안에서 명령을 실행할 수 있습니다.",
  "services.shellHeaderNeedsKey": "{intro} SSH를 사용하려면 {link}",
  "services.shellHeaderAddKeyLink": "SSH 공개 키를 추가하세요.",
  "services.shellHeaderRedeploy":
    "{intro} {link} 액세스를 사용하려면 서비스를 다시 배포하세요.",
  "services.shellHeaderCronRedeploy":
    "{intro} 셸 액세스를 사용하려면 Cron Job을 다시 배포하세요.",
  "services.shellHeaderOffline":
    "{intro} 실행 중인 서비스에만 {link}로 연결할 수 있습니다. 현재 서비스가 실행 중이 아닙니다.",
  "services.shellNoRunningInstance":
    "이 서비스에는 아직 실행 중인 인스턴스가 없습니다.",
  "services.shellConnecting": "연결하는 중…",
  "services.shellStillConnecting": "아직 연결하는 중…",
  "services.shellReconnecting": "다시 연결하는 중…",
  "services.shellDisconnected": "셸 연결이 끊어졌습니다.",
  "services.shellExited": "셸이 종료되었습니다.",
  "services.shellExitedWithCode": "셸이 코드 {code}(으)로 종료되었습니다.",
  "services.shellNoShell":
    "이 이미지에는 /bin/sh가 없어 셸을 시작할 수 없습니다.",
  "services.shellStartNew": "새 셸 시작",
  "services.shellMinimize": "최소화",
  "services.shellConnect": "셸 시작",
  "services.shellErrorGeneric": "셸을 시작하지 못했습니다.",
  "services.shellErrorUnavailable":
    "이 플랫폼에서는 브라우저 셸이 활성화되어 있지 않습니다. 위의 SSH 명령을 대신 사용하세요.",
  "services.shellAccessLimited": "셸 액세스가 제한되어 있습니다",
  "services.shellRefusedForbidden": "이 서비스에서 셸을 열 권한이 없습니다.",
  "services.shellRefusedGeneric":
    "셸을 실행하지 못했습니다. 페이지를 새로고침하거나 서비스를 수동으로 다시 배포해 보세요.",
  "services.shellRefusedError": "오류: {message}",
  "services.shellInstanceLabel": "인스턴스",
  "services.shellInstancePickerLabel": "인스턴스 선택",
  "services.shellInstanceOnlyOne":
    "이 서비스에는 인스턴스가 하나뿐입니다. 서비스를 확장하면 여러 인스턴스에 SSH로 접속할 수 있습니다.",
  "services.shellInstanceUnavailable":
    "{instance} 인스턴스를 사용할 수 없습니다.",
  "services.shellInstanceConnected": "이제 {instance}에 연결되었습니다.",
  "services.actions": "작업",
  "services.statTotal": "전체 서비스",
  "services.statRunning": "실행 중",
  "services.statSuspended": "일시 중지됨",
  "services.cardTitle": "서비스",
  "services.colName": "이름",
  "services.colStatus": "상태",
  "services.colUrl": "URL",
  "services.colBlueprintName": "Blueprint 이름",
  "services.blueprintNameHelp":
    "Blueprint 매니페스트의 services[].name에 이 변경 불가능한 이름을 사용하세요. 표시 이름과 공개 호스트 이름은 다를 수 있습니다.",
  "services.colSlug": "슬러그",
  "services.instancesSuspended": "0 (재개 시 {n})",
  "services.instancesSleeping": "0 (깨어나면 {n})",
  "services.colInstances": "인스턴스",
  "services.colRevision": "리비전",
  "services.colCreated": "생성일",
  "services.colActions": "작업",
  "services.statusRunning": "실행 중",
  "services.statusSuspended": "일시 중지됨",
  "services.statusSleeping": "절전 중",
  "services.undeployedChangesSuspendedHint":
    "저장된 변경 사항이 아직 적용되지 않았습니다. 서비스를 재개한 다음 배포하여 적용하세요.",
  "services.undeployedChangesHint":
    "저장된 변경 사항이 아직 적용되지 않았습니다. 표준 배포로 적용하세요.",
  "services.undeployedChangesApplyingHint":
    "저장된 변경 사항은 현재 배포가 끝나면 적용됩니다.",
  "services.undeployedChangesOverrideHint":
    "이 배포는 이번 배포를 위해 선택한 이미지로 실행됩니다: {running}. 저장된 이미지: {saved}. 표준 배포를 하면 저장된 이미지로 돌아갑니다.",
  "services.statusSleepingHint":
    "리소스를 절약하기 위해 절전 중입니다. 공개 URL로 다음 요청이 오면 깨어납니다.",
  "services.statusPending": "대기 중",
  "services.statusBuilding": "빌드 중",
  "services.statusDeploying": "배포 중",
  "services.statusCanceled": "취소됨",
  "services.statusDeleting": "삭제 중",
  "services.statusFailed": "실패",
  "services.statusUnknown": "알 수 없음",
  "services.actionsMenu": "{name} 작업",
  "services.actionResume": "재개",
  "services.actionRestart": "다시 시작",
  "services.confirmRestartTitle": "{name} 서비스를 다시 시작하시겠습니까?",
  "services.confirmRestartBody":
    "{name} 서비스는 현재 실행 중인 커밋 또는 이미지로 다시 시작됩니다. 이후에 푸시된 커밋은 배포되지 않습니다. 새 인스턴스가 정상 상태가 되면 이전 인스턴스를 대체합니다.",
  "services.confirmCancel": "취소",
  "services.toastResumed": "{name} 서비스가 재개되었습니다.",
  "services.toastResumeError":
    "{name} 서비스를 재개하는 중 오류가 발생했습니다. 다시 시도하세요.",
  "services.toastRestartSuccess": "{name} 다시 시작 중…",
  "services.toastError":
    "{name} 서비스를 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.errorTitle": "서비스를 불러오지 못했습니다",
  "services.errorBody":
    "bex-api 요청이 실패했습니다. 연결을 확인한 후 다시 시도하세요.",
  "services.emptyTitle": "아직 서비스 없음",
  "services.emptyBody": "첫 번째 App을 배포하면 여기에 표시됩니다.",
  "services.headerServiceId": "서비스 ID:",
  "services.headerServicePhase": "서비스",
  "services.headerLatestDeploy": "최근 배포",
  "services.headerDeployInstances": "인스턴스:",
  "services.headerDeployInstance": "인스턴스:",
  "services.headerRuntime": "런타임",
  "services.headerMoreFacts": "상세 정보",
  "services.headerLastRun": "마지막 성공 실행",
  "services.headerLastRunUtc": "UTC: {time}",
  "services.headerRuns": "실행",
  "services.headerRunsDockerCmd": "{dockerfile}의 {cmd}",
  "services.headerNoSuccessfulRuns": "아직 성공한 실행이 없습니다.",
  "services.suspendedNoticeManual": "수동으로 일시 중지됨",
  "services.suspendedNoticeByYou": "직접 일시 중지함",
  "services.suspendedNoticeTitle": "일시 중지됨",
  "services.suspendedNoticeByPlatform": "bex에서 일시 중지함",
  "services.suspendedNoticeCrashLoop":
    "반복된 충돌로 인해 이 서비스가 일시 중지되었습니다",
  "services.suspendedNoticeBody":
    "일시 중지된 서비스에는 요금이 청구되지 않습니다.",
  "services.suspendedNoticeResume": "서비스 재개",
  "services.suspendedNoticeCrashLoopBody":
    "24시간 동안 서비스에서 여러 번 실패가 보고되어 사용량 요금 청구를 멈추기 위해 서비스를 자동으로 일시 중지했습니다. 서비스 로그를 확인해 문제를 진단하세요. 문제를 해결한 뒤 서비스를 재개하고 수동 배포에서 {link}을(를) 사용할 수 있습니다. 궁금한 점이 있으면 {support}하세요.",
  "services.suspendedNoticeViewLogs": "서비스 로그 보기",
  "services.suspendedNoticeResumeType": "{type} 재개",
  "services.suspendedNoticeFreeUsage": "무료 사용 한도에 도달했습니다",
  "services.suspendedNoticeFreeUsageBody":
    "다음 결제 주기까지 서비스가 일시 중지됩니다. 서비스를 바로 재개하려면 컴퓨팅 플랜을 업그레이드하세요.",
  "services.suspendedNoticeUpgradePlan": "컴퓨팅 플랜 업그레이드",
  "services.suspendedNoticeHighEgress": "서비스가 일시 중지됨",
  "services.suspendedNoticeHighEgressBody":
    "서비스가 시작한 트래픽이 많아 서비스가 일시 중지되었습니다. 서비스를 바로 재개하려면 컴퓨팅 플랜을 업그레이드하세요.",
  "services.suspendedNoticeBandwidth": "bex에서 서비스를 일시 중지함",
  "services.suspendedNoticeBandwidthBody":
    "Hobby 워크스페이스의 대역폭을 모두 사용하여 서비스가 일시 중지되었습니다",
  "services.headerCopyServiceId": "서비스 ID 복사",
  "services.headerCopyUrl": "서비스 URL 복사",
  "services.headerMoreUrls": "URL 더 보기",
  "services.headerMoreUrlsList": "추가 URL",
  "services.headerInternalAddress": "내부 주소",
  "services.headerInternalAddresses": "내부 주소",
  "services.headerInternalAddressHelp":
    "이 서비스에 연결할 때 사용하는 비공개 host:port 값입니다.",
  "services.headerInternalAddressesHelp":
    "이 서비스에 연결할 때 사용하는 비공개 host:port 값입니다.",
  "services.headerInternalAddressesShowMore": "{count}개 더 보기",
  "services.headerInternalAddressesShowLess": "간단히 보기",
  "services.headerCopied": "클립보드에 복사했습니다",
  "services.headerCopyError": "클립보드에 복사하지 못했습니다",
  "services.navLogs": "로그",
  "services.navMetrics": "메트릭",
  "services.navRedirects": "리디렉션/리라이트",
  "services.navHeaders": "헤더",
  "services.scalingTitle": "자동 확장",
  "services.autoscaleMinInstances": "최소 인스턴스 수",
  "services.autoscaleMaxInstances": "최대 인스턴스 수",
  "services.scalingEnabled": "자동 확장 사용",
  "services.scalingMinInstances": "최소 인스턴스",
  "services.scalingMaxInstances": "최대 인스턴스",
  "services.scalingTargetCPU": "목표 CPU %",
  "services.scalingTargetMemory": "목표 메모리 %",
  "services.scalingValidationMinMax":
    "최소 인스턴스는 최대 인스턴스 이하여야 합니다.",
  "services.scalingSave": "저장",
  "services.scalingSaved": "자동 확장 설정이 저장되었습니다.",
  "services.scalingDisabled": "자동 확장이 비활성화되었습니다.",
  "services.scalingError": "자동 확장 설정을 업데이트하지 못했습니다.",
  "services.scalingDescription":
    "CPU와 메모리 사용률에 따라 이 서비스를 자동으로 확장하거나 축소합니다.",
  "services.scalingOn": "자동 확장 켜짐",
  "services.scalingPaidOnly":
    "자동 확장은 유료 요금제에서 사용할 수 있습니다. 활성화하려면 업그레이드하세요.",
  "services.computePlanPendingDeploy":
    "현재 {runningPlan} 요금제로 실행 중입니다. {savedPlan} 요금제는 다음 배포 시 적용됩니다.",
  "services.computePlanApplyingDeploy":
    "현재 {runningPlan} 요금제로 실행 중입니다. {savedPlan} 요금제는 현재 배포가 끝나면 적용됩니다.",
  "services.scalingPendingPaidDeploy":
    "이 서비스는 아직 Free 요금제로 실행 중입니다. 자동 확장을 활성화하려면 저장된 컴퓨팅 요금제를 배포하세요.",
  "services.scalingApplyingPaidDeploy":
    "이 서비스는 아직 Free 요금제로 실행 중입니다. 저장된 컴퓨팅 요금제는 현재 배포가 끝나면 적용됩니다.",
  "services.scalingPendingFreeDeploy":
    "다음 배포에서 Free 요금제로 다운그레이드되도록 저장되었습니다. Free 요금제에서는 자동 확장을 사용할 수 없습니다.",
  "services.scalingApplyingFreeDeploy":
    "현재 배포가 끝나면 Free 요금제로 다운그레이드됩니다. Free 요금제에서는 자동 확장을 사용할 수 없습니다.",
  "services.scalingManualPendingPaidDeploy":
    "이 서비스는 아직 단일 Free 인스턴스로 실행 중입니다. 여러 인스턴스로 확장하려면 저장된 컴퓨팅 요금제를 배포하세요.",
  "services.scalingManualApplyingPaidDeploy":
    "이 서비스는 아직 단일 Free 인스턴스로 실행 중입니다. 현재 배포가 끝나면 여러 인스턴스로 확장할 수 있습니다.",
  "services.scalingManualPendingFreeDeploy":
    "다음 배포에서 Free 요금제로 다운그레이드되도록 저장되었습니다. Free 다운그레이드가 대기 중인 동안에는 1개를 초과하는 인스턴스로 확장할 수 없습니다.",
  "services.scalingManualApplyingFreeDeploy":
    "현재 배포가 끝나면 Free 요금제로 다운그레이드됩니다. Free 다운그레이드가 대기 중인 동안에는 1개를 초과하는 인스턴스로 확장할 수 없습니다.",
  "services.scalingPaidOnlyInactive":
    "자동 확장 설정은 저장되어 있지만 Free 요금제에서는 적용되지 않습니다. 이 서비스가 유료 요금제로 이동하면 적용됩니다. 저장된 설정을 제거하려면 자동 확장을 끄세요.",
  "services.scalingProPlanOnly":
    "자동 확장은 Pro 이상의 워크스페이스 요금제에서 사용할 수 있습니다. 이 워크스페이스는 Hobby 요금제입니다.",
  "services.scalingProPlanOnlyRunning":
    "자동 확장에는 Pro 이상의 워크스페이스 플랜이 필요합니다. 아래의 활성 정책을 끄면 수동으로 설정한 인스턴스 수로 돌아갑니다.",
  "services.scalingMetricsUnavailableTitle":
    "자동 확장이 일시 중지됨: 사용률 메트릭을 사용할 수 없습니다",
  "services.scalingMetricsUnavailableBody":
    "CPU 및 메모리 사용률을 다시 읽을 수 있을 때까지 서비스는 현재 인스턴스 수를 유지합니다. 자동 확장 설정은 저장되어 있습니다.",
  "services.scalingOff": "자동 확장 꺼짐",
  "services.scalingInstancesTitle": "인스턴스 수",
  "services.scalingInstancesHint":
    "bex는 지정한 범위 안에서 이 서비스의 인스턴스 수를 조정합니다.",
  "services.scalingRunningInstances_other": "현재 실행 중: 인스턴스 {count}개",
  "services.scalingCPUTitle": "목표 CPU 사용률",
  "services.scalingCPUHint":
    "평균 CPU 사용률이 이 값보다 크게 높거나 낮으면 bex가 그에 맞춰 인스턴스를 추가하거나 제거합니다.",
  "services.scalingMemoryTitle": "목표 메모리 사용률",
  "services.scalingMemoryHint":
    "평균 메모리 사용률이 이 값보다 크게 높거나 낮으면 bex가 그에 맞춰 인스턴스를 추가하거나 제거합니다.",
  "services.scalingCancel": "취소",
  "services.scalingSaveChanges": "변경 사항 저장",
  "services.scalingDisableConfirmTitle": "자동 확장을 비활성화하시겠습니까?",
  "services.scalingDisableConfirmBody":
    "서비스가 수동 확장에 지정된 고정 개수의 인스턴스로 실행됩니다.",
  "services.scalingDisableConfirmAction": "비활성화",
  "services.scalingEnableConfirmTitle": "자동 확장을 활성화하시겠습니까?",
  "services.scalingEnableConfirmBody":
    "서비스가 확장되면 실행 중인 각 인스턴스는 같은 컴퓨팅 플랜을 사용하며 그에 따라 요금이 청구됩니다.",
  "services.scalingEnableConfirmAction": "활성화",
  "services.scalingDisableCPUConfirmBody":
    "CPU 기반 자동 확장을 비활성화하면 이 서비스의 자동 확장이 완전히 비활성화됩니다. 계속하시겠습니까?",
  "services.scalingDisableMemoryConfirmBody":
    "메모리 기반 자동 확장을 비활성화하면 이 서비스의 자동 확장이 완전히 비활성화됩니다. 계속하시겠습니까?",
  "services.scalingManualTitle": "수동 확장",
  "services.scalingManualDescription":
    "자동으로 로드 밸런싱되는 여러 인스턴스를 실행합니다. 모든 인스턴스는 같은 컴퓨팅 플랜을 사용하며 그에 따라 요금이 청구됩니다.",
  "services.scalingManualDescriptionFree":
    "무료 서비스는 인스턴스 하나만 실행합니다. 로드 밸런싱되는 여러 인스턴스를 실행하려면 유료 요금제로 업그레이드하세요.",
  "services.scalingManualInstances": "인스턴스",
  "services.scalingDiskUnsupported":
    "디스크가 연결된 서버에서는 확장이 지원되지 않습니다.",
  "services.scalingDiskChangeSettings": "디스크 설정 변경",
  "services.scalingMetricsTitle": "최근 메트릭",
  "services.scalingMetricsNote": "최근 48시간의 메트릭을 표시합니다.",
  "services.scalingMetricsNoteWindow": "{window}의 메트릭을 표시합니다.",
  "services.scalingMetricsViewAll": "모든 메트릭 보기",
  "services.scalingMetricsMemory": "평균 메모리 사용률",
  "services.scalingMetricsCPU": "평균 CPU 사용률",
  "services.scalingMetricsAcross": "모든 인스턴스 기준",
  "services.scalingMetricsEmpty": "최근 48시간 동안 수집된 데이터 없음",
  "services.navEnvironment": "환경",
  "services.envTitle": "환경 변수",
  "services.envDescription":
    "환경별 설정과 시크릿을 지정한 다음, 코드에서 해당 값을 읽어 사용하세요.",
  "services.envColKey": "키",
  "services.envColValue": "값",
  "services.envShowMore": "더 보기",
  "services.envShowLess": "간단히 보기",
  "services.envManifestManaged": "Blueprint에서 관리됨",
  "services.envManifestManagedBody":
    "이 변수는 서비스의 render.yaml에 선언되어 있습니다. 여기서 바꿀 수 있지만, 다음 Blueprint 동기화 때 파일의 값으로 되돌아갑니다.",
  "services.envShowSecret": "시크릿 표시",
  "services.envShowSecretOne": "{name} 시크릿 표시",
  "services.envHideSecret": "시크릿 숨기기",
  "services.envHideSecretOne": "{name} 시크릿 숨기기",
  "services.envCopyValue": "값 복사",
  "services.envCopyValueOne": "{name} 값 복사",
  "services.envRevealError": "값을 불러오지 못했습니다.",
  "services.envEmptyTitle": "환경 변수 없음",
  "services.envEmptyBody": "이 서비스를 구성하려면 변수를 추가하세요.",
  "services.envUnavailableTitle": "환경 변수를 사용할 수 없습니다",
  "services.envUnavailableBody":
    "이 배포에는 시크릿 저장소가 구성되어 있지 않습니다.",
  "services.envForbiddenTitle": "권한 없음",
  "services.envForbiddenBody": "이 서비스의 환경 변수를 볼 권한이 없습니다.",
  "services.envErrorTitle": "환경 변수를 불러오지 못했습니다",
  "services.envErrorBody": "문제가 발생했습니다. 다시 시도하세요.",
  "services.envAdd": "변수 추가",
  "services.envExport": "내보내기",
  "services.envExportSuccess": "{file} 다운로드 완료",
  "services.envExportError":
    "전체 환경을 내보내지 못했습니다. 다운로드된 파일이 없습니다.",
  "services.envEdit": "편집",
  "services.envDelete": "삭제",
  "services.envValueFor": "{name}의 값",
  "services.envDeleteOne": "{name} 삭제",
  "services.envSave": "저장",
  "services.envCancel": "취소",
  "services.envKeyPlaceholder": "NAME_OF_VARIABLE",
  "services.envValuePlaceholder": "값",
  "services.envGenerate": "생성",
  "services.envGeneratePlaceholder": "저장 시 안전하게 생성됩니다",
  "services.envInvalidKey":
    "영문자, 숫자, 점, 대시, 밑줄을 사용해 최대 253자까지 입력하세요. '.' 단독이거나 '..'으로 시작하는 이름은 사용할 수 없습니다.",
  "services.envKeyRule":
    "환경 변수 키는 영문자, 숫자, '_', '-', '.'로만 구성해야 하며 숫자로 시작할 수 없습니다.",
  "services.envKeySingle":
    "키는 밑줄 하나 또는 마침표 하나만으로 구성할 수 없습니다.",
  "services.envDeleteConfirmTitle": "{key} 제거",
  "services.envDeleteConfirmBody": "이 변수 없이 서비스가 다시 배포됩니다.",
  "services.envRolloutNote":
    "변경 사항을 적용하기 위해 서비스를 다시 배포하는 중입니다.",
  "services.envSaveSuccess": "{key} 저장됨",
  "services.envSaveError": "{key} 저장 실패",
  "services.envDeleteSuccess": "{key} 제거됨",
  "services.envDeleteError": "{key} 제거 실패",
  "services.secretFilesTitle": "시크릿 파일",
  "services.secretFilesDescription":
    "비밀 데이터가 담긴 일반 텍스트 파일(예: .env 파일이나 개인 키)을 저장합니다. 빌드 중과 런타임에 앱의 루트 디렉터리나 /etc/secrets/<파일 이름>에서 읽을 수 있습니다.",
  "services.secretFilesDescriptionBuild":
    "비밀 데이터가 담긴 일반 텍스트 파일(예: .env 파일이나 개인 키)을 저장합니다. 빌드 중에 앱의 루트 디렉터리나 /etc/secrets/<파일 이름>에서 읽을 수 있습니다.",
  "services.secretFilesDescriptionRuntime":
    "비밀 데이터가 담긴 일반 텍스트 파일(예: .env 파일이나 개인 키)을 저장합니다. 런타임에 앱의 루트 디렉터리나 /etc/secrets/<파일 이름>에서 읽을 수 있습니다.",
  "services.secretFileColName": "파일 이름",
  "services.secretFileColContent": "내용",
  "services.secretFileLoadError":
    "이 시크릿 파일의 내용을 불러오지 못했습니다.",
  "services.secretFileRevealError":
    "이 시크릿 파일의 내용을 불러오지 못했습니다. 대화 상자를 닫고 다시 시도하세요.",
  "services.secretFilesEmptyTitle": "시크릿 파일 없음",
  "services.secretFilesEmptyBody":
    "비밀 내용을 이 서비스에 마운트하려면 파일을 추가하세요.",
  "services.secretFilesUnavailableTitle": "시크릿 파일을 사용할 수 없습니다",
  "services.secretFilesUnavailableBody":
    "이 배포에는 시크릿 저장소가 구성되어 있지 않습니다.",
  "services.secretFilesForbiddenTitle": "권한 없음",
  "services.secretFilesForbiddenBody":
    "이 서비스의 시크릿 파일을 볼 권한이 없습니다.",
  "services.secretFilesErrorTitle": "시크릿 파일을 불러오지 못했습니다",
  "services.secretFilesErrorBody": "문제가 발생했습니다. 다시 시도하세요.",
  "services.secretFileAdd": "시크릿 파일 추가",
  "services.secretFileNamePlaceholder": "filename.ext",
  "services.secretFileContentPlaceholder": "파일 내용",
  "services.secretFileInvalidName":
    "영문자, 숫자, 점, 대시, 밑줄을 사용해 최대 253자까지 입력하세요. '.' 또는 '..'은 사용할 수 없습니다.",
  "services.secretFileNameRule":
    "파일 이름은 영문자, 숫자, '_', '-', '.'로만 구성해야 하며 영문자 또는 '.'로 시작해야 합니다.",
  "services.secretFileDeleteConfirmTitle": "{name} 제거",
  "services.secretFileDeleteConfirmBody":
    "이 파일 없이 서비스가 다시 배포됩니다.",
  "services.secretFileSaveSuccess": "{name} 저장됨",
  "services.secretFileSaveError": "{name} 저장 실패",
  "services.secretFileDeleteSuccess": "{name} 제거됨",
  "services.secretFileDeleteError": "{name} 제거 실패",
  "services.envGroupsTitle": "환경 그룹",
  "services.envGroupsDescription":
    "이 서비스와 다른 서비스에 연결할 수 있는, 재사용 가능한 환경 변수 및 시크릿 파일 묶음입니다.",
  "services.envGroupsEmptyTitle": "환경 그룹 없음",
  "services.envGroupsEmptyBody":
    "서비스 간에 설정을 공유하려면 그룹을 만드세요.",
  "services.envGroupsUnavailableTitle": "환경 그룹을 사용할 수 없습니다",
  "services.envGroupsUnavailableBody":
    "이 배포에는 시크릿 저장소가 구성되어 있지 않습니다.",
  "services.envGroupsForbiddenTitle": "권한 없음",
  "services.envGroupsForbiddenBody": "환경 그룹을 볼 권한이 없습니다.",
  "services.envGroupsErrorTitle": "환경 그룹을 불러오지 못했습니다",
  "services.envGroupsErrorBody": "문제가 발생했습니다. 다시 시도하세요.",
  "services.envGroupCreateSubmit": "만들기",
  "services.envGroupNamePlaceholder": "group-name",
  "services.envGroupNameLabel": "그룹 이름",
  "services.envGroupInvalidName": "그룹 이름을 입력하세요.",
  "services.envGroupLinked": "연결됨",
  "services.envGroupWorkspaceScope": "워크스페이스",
  "services.envGroupOutOfScope":
    "{groupScope} 범위로 지정되어 있지만 이 서비스는 {serviceScope}에 속해 있습니다. 변수와 파일은 계속 적용됩니다.",
  "services.envGroupOutOfScopeNoEnvironment":
    "{groupScope} 범위로 지정되어 있지만 이 서비스에는 환경이 없습니다. 변수와 파일은 계속 적용됩니다.",
  "services.envGroupEmptyContents": "아직 변수나 파일이 없습니다.",
  "services.envGroupKeyOverridden":
    "이 서비스 자체의 {key} 환경 변수에 의해 재정의됨",
  "services.envGroupFileOverridden":
    "이 서비스 자체의 {name} 시크릿 파일에 의해 재정의됨",
  "services.envGroupKeyShadowedByGroup":
    "나중에 생성된 {group}에 의해 재정의됨",
  "services.envGroupFileShadowedByGroup":
    "나중에 생성된 {group}에 의해 재정의됨",
  "services.envGroupOverriddenNote":
    "취소선이 있는 키는 이 서비스 자체의 환경 변수에 의해 재정의됩니다.",
  "services.envGroupLink": "연결",
  "services.envGroupUnlink": "연결 해제",
  "services.envGroupUnlinkAria": "{name} 연결 해제",
  "services.envGroupLinkChoiceAria": "{choice}: {name}",
  "services.envGroupLinkOptionsAria": "{name} 연결 옵션 더 보기",
  "services.envGroupUnlinkOptionsAria": "{name} 연결 해제 옵션 더 보기",
  "services.envGroupUnlinkConfirmTitle": "환경 그룹 연결 해제",
  "services.envGroupUnlinkConfirmBody": "{name} 연결을 해제하시겠습니까?",
  "services.linkChoiceRebuildDeploy": "연결, 다시 빌드 후 배포",
  "services.linkChoiceDeploy": "연결 후 배포",
  "services.linkChoiceRebuild": "연결 후 다시 빌드",
  "services.linkChoiceRebuildApply": "연결, 다시 빌드 후 다음 실행에 적용",
  "services.linkChoiceApply": "연결 후 다음 실행에 적용",
  "services.linkChoiceOnly": "연결만 하기",
  "services.unlinkChoiceRebuildDeploy": "연결 해제, 다시 빌드 후 배포",
  "services.unlinkChoiceDeploy": "연결 해제 후 배포",
  "services.unlinkChoiceRebuild": "연결 해제 후 다시 빌드",
  "services.unlinkChoiceRebuildApply":
    "연결 해제, 다시 빌드 후 다음 실행에 적용",
  "services.unlinkChoiceApply": "연결 해제 후 다음 실행에 적용",
  "services.unlinkChoiceOnly": "연결 해제만 하기",
  "services.envGroupDelete": "삭제",
  "services.envGroupDeleteConfirmTitle": "{name} 삭제",
  "services.envGroupDeleteConfirmBody":
    "이 그룹은 연결된 모든 서비스에서 제거됩니다. 이 작업은 되돌릴 수 없습니다.",
  "services.envGroupCreateSuccess": "{name} 생성됨",
  "services.envGroupCreateError": "{name} 생성 실패",
  "services.envGroupDeleteSuccess": "그룹을 삭제했습니다",
  "services.envGroupDeleteError": "그룹을 삭제하지 못했습니다",
  "services.envGroupLinkSuccess": "그룹을 연결했습니다",
  "services.envGroupLinkError": "그룹을 연결하지 못했습니다",
  "services.envGroupUnlinkSuccess": "그룹 연결을 해제했습니다",
  "services.envGroupUnlinkError": "그룹 연결을 해제하지 못했습니다",
  "services.navSettings": "설정",
  "services.settingsNavigation": "설정 섹션",
  "services.settingsDescription":
    "이 서비스의 이름, 인스턴스 크기 및 기타 설정을 구성합니다.",
  "services.generalTitle": "일반",
  "services.dataCenterHint":
    "서비스가 실행되는 위치입니다. 모든 bex 리소스는 생성 시 지정한 리전과 관계없이 이 데이터 센터에서 실행됩니다.",
  "services.editRowSave": "변경 사항 저장",
  "services.editRowCancel": "취소",
  "services.editRowOptional": "선택 사항",
  "services.displayNameLabel": "서비스 이름",
  "services.displayNameHint":
    "서비스 ID는 그대로 유지됩니다({id}). URL과 인프라는 바뀌지 않습니다.",
  "services.displayNameEdit": "서비스 이름 편집",
  "services.displayNameSuccess": '서비스 이름을 변경했습니다: "{name}"',
  "services.displayNameCleared": "사용자 지정 서비스 이름을 지웠습니다.",
  "services.displayNameRefreshFailed":
    '이름을 "{name}" 이름으로 변경했지만 이 페이지를 새로 고치지 못했습니다. 다시 시도하거나 페이지를 새로고침하여 저장된 이름을 확인하세요.',
  "services.displayNameUnpublished":
    "새 이름은 저장되었지만 이 페이지에 아직 표시하지 못했습니다. 다시 편집하기 전에 알림의 다시 시도를 사용하거나 페이지를 새로고침하세요.",
  "services.displayNameError":
    "서비스 이름을 변경하지 못했습니다. 다시 시도하세요.",
  "services.settingsInstanceType": "컴퓨팅 플랜",
  "services.settingsNoInstanceType": "컴퓨팅 플랜이 설정되지 않음",
  "services.settingsUpdate": "업데이트",
  "services.eventsTriggerPropertyMaxShutdownDelay": "최대 종료 지연 시간",
  "services.settingsHealthChecksTitle": "헬스 체크",
  "services.settingsHealthChecksDescription":
    "서비스를 모니터링하기 위해 bex가 주기적으로 확인하는 HTTP 경로를 구성합니다.",
  "services.settingsHealthCheckPath": "헬스 체크 경로",
  "services.settingsHealthCheckPathHint":
    "서비스가 정상인지 판단하기 위해 bex가 확인하는 HTTP 경로입니다. 5초 이내에 2xx 또는 3xx로 응답해야 하며, 60초 동안 연속으로 실패하면 인스턴스가 다시 시작되므로 가벼운 경로를 지정하세요. 비워 두면 프로세스가 포트에서 수신 대기 중인지만 확인하며, 2xx를 반환하는 가벼운 경로가 없는 서비스에 적합합니다.",
  "services.settingsHealthCheckPathPlaceholder": "비어 있음 — 포트만 확인",
  "services.settingsHealthCheckPathEdit": "헬스 체크 경로 편집",
  "services.healthCheckPathSuccess":
    "헬스 체크 경로를 업데이트했습니다. 새 배포가 시작되었습니다.",
  "services.healthCheckPathError": "헬스 체크 경로를 업데이트하지 못했습니다.",
  "services.eventsTriggerPropertyPort": "포트",
  "services.settingsNotificationsTitle": "알림",
  "services.settingsNotificationsDescription":
    "이 서비스에 대해 받을 배포 알림을 선택합니다.",
  "services.notificationsLabel": "서비스 알림",
  "services.notificationsHint":
    "서비스에 대해 받을 알림을 설정합니다. 이 설정은 워크스페이스의 기본 설정보다 우선합니다.",
  "services.notificationsLabelCron": "Cron Job 알림",
  "services.notificationsHintCron":
    "Cron Job에 대해 받을 알림을 설정합니다. 이 설정은 워크스페이스의 기본 설정보다 우선합니다.",
  "services.notificationsEdit": "서비스 알림 편집",
  "services.notificationsEditCron": "Cron Job 알림 편집",
  "services.notificationsOptionDefault": "워크스페이스 기본값 사용 ({level})",
  "services.notificationsOptionDefaultUnknown": "워크스페이스 기본값 사용",
  "services.notificationsOptionAll": "모든 알림",
  "services.notificationsOptionFailure": "실패 알림만",
  "services.notificationsOptionNone": "없음",
  "services.notificationsSuccess": "서비스 알림 설정을 업데이트했습니다.",
  "services.notificationsError": "서비스 알림 설정을 업데이트하지 못했습니다.",
  "services.notifyOnFailLabel": "배포 실패 알림",
  "services.notifyOnFailHint":
    "기본값은 각 멤버의 개별 알림 설정을 따르며, 이 서비스에 한해 강제로 켜거나 끌 수 있습니다.",
  "services.notifyOnFailOptionDefault": "멤버 설정 사용",
  "services.notifyOnFailOptionNotify": "항상 알림",
  "services.notifyOnFailOptionIgnore": "알리지 않음",
  "services.notifyOnFailSuccess": "알림 설정을 업데이트했습니다.",
  "services.notifyOnFailError": "알림 설정을 업데이트하지 못했습니다.",
  "services.planPickerTitle": "컴퓨팅 플랜",
  "services.computeTitle": "컴퓨팅",
  "services.computeStaticSiteNoPlan":
    "Static Site는 컴퓨팅 인스턴스를 실행하지 않으므로 컴퓨팅 플랜이 없습니다.",
  "services.computePlanEdit": "편집",
  "services.planPickerFreeGroup": "무료",
  "services.planPickerFreeSmtp":
    "무료 서비스는 SMTP 포트 25, 465, 587로 이메일을 보낼 수 없습니다.",
  "services.planPickerFreeLimits":
    "무료 인스턴스는 일정 시간 비활성 상태가 지속되면 절전 상태가 됩니다. SSH 접속, 스케일링, 일회성 작업, 영구 디스크를 지원하지 않습니다.",
  "services.freeSpinDownNotice":
    "무료 인스턴스는 비활성 상태일 때 절전 상태가 되므로 요청이 50초 이상 지연될 수 있습니다.",
  "services.freeSpinDownUpgrade": "지금 업그레이드",
  "services.freeUsageNotice":
    "{usage}을 확인하거나 {limits}에 대해 알아보세요.",
  "services.freeUsageNoticeLink": "남은 무료 사용량",
  "services.freeUsageNoticeLimitsLink": "무료 서비스 한도",
  "services.planPickerPaidSmtp":
    "유료 서비스는 STARTTLS를 사용하여 587 또는 2525 포트로 이메일을 보낼 수 있습니다. 25번과 465번 포트는 모든 요금제에서 사용할 수 없습니다.",
  "services.planPickerLegacyFreeWorker":
    "이 Background Worker는 Free 요금제를 사용 중이지만 Background Worker는 더 이상 Free를 사용할 수 없습니다. 계속 실행되며, 유료 컴퓨팅 플랜을 선택하면 Free에서 벗어나고 다시 돌아올 수 없습니다.",
  "services.planPickerUntieredWorker":
    "이 Background Worker에는 컴퓨팅 플랜이 없고, Background Worker는 더 이상 Free를 사용할 수 없습니다. 계속 실행되며, 유료 컴퓨팅 플랜을 선택하여 지정하세요.",
  "services.planPickerLegacyFreePrivateService":
    "이 Private Service는 Free 요금제를 사용 중이지만 Private Service는 더 이상 Free를 사용할 수 없습니다. 계속 실행되며, 유료 컴퓨팅 플랜을 선택하면 Free에서 벗어나고 다시 돌아올 수 없습니다.",
  "services.planPickerUntieredPrivateService":
    "이 Private Service에는 컴퓨팅 플랜이 없고, Private Service는 더 이상 Free를 사용할 수 없습니다. 계속 실행되며, 유료 컴퓨팅 플랜을 선택하여 지정하세요.",
  "services.planPickerLegacyFreeCronJob":
    "이 Cron Job은 Free 요금제를 사용 중이지만 Cron Job은 더 이상 Free를 사용할 수 없습니다. 계속 실행되며, 유료 컴퓨팅 플랜을 선택하면 Free에서 벗어나고 다시 돌아올 수 없습니다.",
  "services.planPickerUntieredCronJob":
    "이 Cron Job에는 컴퓨팅 플랜이 없고, Cron Job은 더 이상 Free를 사용할 수 없습니다. 계속 실행되며, 유료 컴퓨팅 플랜을 선택하여 지정하세요.",
  "services.planPickerPaidGroup": "유료",
  "services.planCurrent": "현재",
  "services.planPickerCancel": "취소",
  "services.planPickerSave": "저장",
  "services.reviewComputeLead": "컴퓨팅 선택 사항을 검토하세요.",
  "services.reviewAdditionalInstances": "추가 인스턴스",
  "services.reviewInstanceCount_other": "인스턴스 {count}개",
  "services.reviewUpdateCompute": "컴퓨팅 업데이트",
  "services.reviewPreDeployDisabled":
    "무료 컴퓨팅 플랜으로 변경하면 서비스의 사전 배포 명령이 비활성화됩니다(유료 컴퓨팅 플랜에서만 사용 가능).",
  "services.instanceTypePausedReason":
    '"{name}" 플랜은 일시적으로 사용할 수 없습니다. {largest} 또는 더 작은 컴퓨팅 플랜을 선택하세요.',
  "services.createFieldPlanCronHint":
    "Cron Job은 실행되는 동안 초 단위로 청구됩니다. Cron Job당 최소 요금은 월 ${minimum}입니다.",
  "services.planPickerSuccess": "컴퓨팅 플랜을 업데이트했습니다: {name}",
  "services.planPickerError":
    "컴퓨팅 플랜을 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.planPickerErrorTitle": "컴퓨팅 플랜을 불러오지 못했습니다",
  "services.planPickerErrorBody":
    "bex-api 요청이 실패했습니다. 연결을 확인한 후 다시 시도하세요.",
  "services.domainsTitle": "사용자 지정 도메인",
  "services.domainsDescription":
    "소유한 사용자 지정 도메인을 이 서비스로 연결합니다.",
  "services.domainColName": "이름",
  "services.domainColVerified": "확인 상태",
  "services.domainColCertificate": "인증서 상태",
  "services.domainColActions": "작업",
  "services.domainVerified": "확인됨",
  "services.domainWaitingForDns": "DNS 대기 중",
  "services.domainVerificationError": "확인 오류",
  "services.domainWaitingForVerification": "확인 대기 중",
  "services.domainCertPending": "인증서 대기 중",
  "services.domainCertIssued": "인증서 발급됨",
  "services.domainCertError": "인증서 오류",
  "services.domainVerify": "확인",
  "services.domainRetryVerification": "확인 다시 시도",
  "services.domainVerifying": "확인 중...",
  "services.domainVerifyAria": "{action} ({domain})",
  "services.domainViewDnsDetails": "DNS 세부 정보 보기",
  "services.domainRemove": "도메인 제거",
  "services.domainDnsRecordsTitle": "사용자 지정 도메인 DNS 레코드",
  "services.domainDnsVerifyTitle": "사용자 지정 도메인 추가",
  "services.domainDnsVerifyDescription": "서비스의 새 도메인을 확인합니다.",
  "services.domainClose": "닫기",
  "services.domainNotVerifiedNotice": "{name}을(를) 확인하지 못했습니다",
  "services.domainCheckRecords":
    "DNS 레코드가 올바른지 확인하고 {aaaa} 및 {caa}에 대한 특별 안내를 따르세요.",
  "services.domainAaaaRecords": "AAAA 레코드",
  "services.domainCaaRecords": "CAA 레코드",
  "services.domainPropagationSupport":
    "DNS 변경 사항이 {propagate} 데 24시간 이상 걸릴 수 있습니다. 문제가 계속되면 {support}하세요.",
  "services.domainPropagateLink": "전파되는",
  "services.domainPropagation":
    "DNS 변경 사항이 전파되는 데 24시간 이상 걸릴 수 있습니다.",
  "services.domainReturnAnyTime":
    "언제든지 이 페이지로 돌아와 확인 절차를 완료할 수 있습니다.",
  "services.domainVerifiedNotice": "{name}을(를) 확인했습니다",
  "services.domainCertFailedNotice": "{name}의 인증서를 발급하지 못했습니다",
  "services.domainCertIssuingNotice": "{name}의 인증서를 발급하는 중입니다",
  "services.domainCertIssuedNotice": "{name}의 인증서를 발급했습니다",
  "services.domainReadDocs": "문서 읽기",
  "services.domainRemoveTitle": "사용자 지정 도메인 제거",
  "services.domainRemoveVerifyingSupport":
    "확인이 예상보다 오래 걸리고 있다면 이 도메인을 제거하기 전에 {support}하세요.",
  "services.domainRemoveVerifyingDelay":
    "DNS 레코드 확인에는 24시간 이상 걸릴 수 있습니다. 도메인을 제거했다가 다시 추가하면 이 과정이 지연될 수 있습니다.",
  "services.domainRemoveIssuingSupport":
    "TLS 인증서 발급이 예상보다 오래 걸리고 있다면 이 도메인을 제거하기 전에 {support}하세요.",
  "services.domainRemoveIssuingDelay":
    "인증서 발급에는 1시간 이상 걸릴 수 있습니다. 도메인을 제거했다가 다시 추가하면 이 과정이 지연될 수 있습니다.",
  "services.domainRemoveConfirmNamed": "{name} 도메인을 제거하시겠습니까?",
  "services.domainRemoveStopsServing":
    "bex가 {name}에 대한 모든 요청 처리를 중단합니다.",
  "services.domainRemoveConfirm": "이 도메인을 제거하시겠습니까?",
  "services.domainRemovePartner":
    "이 도메인으로 리디렉션되는 {sibling}도 함께 제거됩니다.",
  "services.domainRemoveDnsAdvice":
    "보안을 위해 bex를 가리키는 이 도메인의 DNS 레코드도 모두 삭제하는 것을 권장합니다.",
  "services.domainRemoveSudoPrompt":
    "확인하려면 아래에 다음을 입력하세요: {phrase}",
  "services.domainCertRefreshRequested": "{name}의 인증서 갱신을 요청했습니다",
  "services.domainCertRefreshError":
    "{name}의 인증서를 갱신하지 못했습니다. 다시 시도하시겠어요?",
  "services.domainsLoadError":
    "죄송합니다. 이 서비스의 사용자 지정 도메인을 불러오지 못했습니다. 페이지를 새로고침하여 다시 시도하세요.",
  "services.domainActionsMenu": "{domain} 작업",
  "services.domainCancel": "취소",
  "services.domainAdd": "사용자 지정 도메인 추가",
  "services.domainPlaceholder": "www.example.com",
  "services.domainInvalid": "올바른 도메인 이름이어야 합니다",
  "services.domainAddButton": "도메인 추가",
  "services.domainStepChooseName": "도메인 이름 선택",
  "services.domainStepAddDns": "DNS 레코드 추가",
  "services.domainSetupProgress": "도메인 설정 진행 상황",
  "services.domainStepCompleted": "완료",
  "services.domainNameLabel": "도메인 이름",
  "services.domainRequired": "필수",
  "services.domainRedirectPreview":
    "bex가 {from}을(를) {to}(으)로 {redirect}합니다",
  "services.domainRedirectLink": "리디렉션",
  "services.domainPairRecords":
    "루트 도메인과 {www} 하위 도메인을 확인하려면 다음 두 DNS 레코드를 추가해야 합니다.",
  "services.domainPairRecordsVerified":
    "다음 두 DNS 레코드로 루트 도메인과 {www} 하위 도메인을 확인했습니다.",
  "services.domainSearch": "도메인 검색",
  "services.domainSearchClear": "검색 지우기",
  "services.domainNoMatch": "검색과 일치하는 도메인이 없습니다.",
  "services.domainResetSearch": "검색 초기화",
  "services.domainAddPairSuccess": "{name} 및 {sibling} 추가됨",
  "services.domainAddSuccess": "{name} 추가됨",
  "services.domainAddError": "{name} 추가 실패",
  "services.domainAddConflict":
    "다른 서비스에서 이미 사용 중인 도메인입니다: {name}",
  "services.domainAddConflictHolder":
    "이 도메인은 이미 {service} 서비스에서 사용 중입니다. 해당 서비스에서 삭제한 후 다시 시도하세요.",
  "services.domainAddReserved": "플랫폼 예약 호스트 이름입니다: {name}",
  "services.domainAddOwnPlatformHost":
    "{name} 도메인은 이 서비스의 플랫폼 서브도메인이므로 사용자 지정 도메인으로 추가할 수 없습니다",
  "services.domainAddPaymentRequired":
    "{name} 도메인을 추가하면 플랜에 포함된 사용자 지정 도메인 수를 초과합니다. 추가하려면 결제 수단을 등록하세요.",
  "services.domainLimitBanner":
    "워크스페이스 플랜에 포함된 {customDomains}을(를) {used} 사용했습니다.",
  "services.domainLimitBannerExtra":
    "워크스페이스 플랜에 포함된 {customDomains}을(를) {used} 사용했으며, {extra}개를 추가로 사용 중입니다.",
  "services.domainLimitBannerExtraPriced":
    "워크스페이스 플랜에 포함된 {customDomains}을(를) {used} 사용했으며, {extra}개를 각각 월 {price}에 추가로 사용 중입니다.",
  "services.domainLimitDocsLink": "커스텀 도메인",
  "services.domainLimitHelp": "커스텀 도메인 사용량 안내",
  "services.domainLimitWorkspace": "이 워크스페이스",
  "services.domainLimitServicesHeading":
    "다음 서비스에 커스텀 도메인이 있습니다:",
  "services.domainLimitServiceCount_other": "(도메인 {count}개)",
  "services.domainLimitMoreServices": "외 다른 서비스",
  "services.domainLimitPrice": "추가 커스텀 도메인은 월 {price}입니다.",
  "services.domainLimitUpgrade":
    "더 많은 도메인을 포함하려면 워크스페이스 플랜을 업그레이드하세요.",
  "services.domainAdditionalChargesTitle": "추가 요금",
  "services.domainAdditionalCharges":
    "워크스페이스 플랜에 포함된 커스텀 도메인을 {used} 사용했습니다. 이 도메인을 추가하면 월 {price}이 청구됩니다.",
  "services.domainRefusedPayment":
    "커스텀 도메인을 더 추가하려면 워크스페이스에 결제 수단이 필요합니다.",
  "services.domainRefusedBilling":
    "지금은 워크스페이스에 추가 커스텀 도메인 요금을 청구할 수 없습니다.",
  "services.domainRefusedPaymentAdmin":
    "커스텀 도메인을 더 추가하려면 먼저 워크스페이스에 카드를 추가하세요.",
  "services.domainRefusedPaymentMember":
    "커스텀 도메인을 더 추가하려면 워크스페이스 관리자에게 결제 수단 추가를 요청하세요.",
  "services.domainRefusedPaymentCta": "카드 추가",
  "services.domainRefusedBillingAdmin":
    "지금은 워크스페이스에 추가 커스텀 도메인 요금을 청구할 수 없습니다. 결제 설정을 확인하거나, 문제가 계속되면 {support}하세요.",
  "services.domainRefusedBillingMember":
    "지금은 워크스페이스에 추가 커스텀 도메인 요금을 청구할 수 없습니다. 워크스페이스 관리자에게 결제 설정 확인을 요청하세요.",
  "services.domainRefusedBillingCta": "결제 보기",
  "services.domainDeletePairSuccess": "{name} 및 {sibling} 제거됨",
  "services.domainDeleteSuccess": "{name} 제거됨",
  "services.domainDeleteError": "{name} 제거 실패",
  "services.domainPropagateNote":
    "DNS와 TLS 인증서는 백그라운드에서 전파됩니다.",
  "services.domainDnsSubdomainGuidance":
    "DNS 제공업체의 {zone} 영역에 이 레코드를 만드세요. 호스트는 해당 영역을 기준으로 한 상대 값입니다. 레코드가 확인되면 도메인 확인과 TLS 인증서 발급이 자동으로 진행됩니다.",
  "services.domainDnsWildcardChallenge":
    "와일드카드 도메인에는 이 레코드도 필요합니다. bex가 도메인의 TLS 인증서를 발급하고 갱신할 수 있게 합니다.",
  "services.domainDnsApexFallback":
    "ALIAS/ANAME 또는 CNAME 플래트닝을 사용할 수 없나요? 대신 @에 대해 이 A 레코드를 만드세요. 루트 도메인이 bex 로드 밸런서 IP를 가리키게 됩니다.",
  "services.domainDnsAaaaHint":
    "트래픽과 인증서 검증이 bex에 도달하도록 도메인의 기존 AAAA(IPv6) 레코드를 모두 삭제하세요.",
  "services.domainDnsCaaHint":
    "도메인에 CAA 레코드가 있다면 bex의 인증 기관인 Let's Encrypt(letsencrypt.org)와 Google Trust Services(pki.goog)에 대한 레코드를 추가하세요. 와일드카드 도메인에는 각각에 대한 issuewild 레코드도 필요합니다.",
  "services.domainDnsApexGuidance":
    "루트(apex) 도메인에는 일반 CNAME을 사용할 수 없습니다. {zone} 영역에 이 ALIAS/ANAME(또는 CNAME 플래트닝) 레코드를 만드세요(@는 영역의 루트를 의미합니다). 레코드가 확인되면 도메인 확인과 TLS가 자동으로 진행되며, bex가 www ↔ 루트 리디렉션도 설정해 줍니다.",
  "services.domainRecordType": "유형",
  "services.domainRecordHost": "호스트",
  "services.domainRecordTarget": "대상",
  "services.domainCopyHost": "{domain}의 {type} 호스트 복사",
  "services.domainCopyTarget": "{domain}의 {type} 대상 복사",
  "services.domainDnsUnavailable":
    "DNS 대상이 아직 없습니다. 서비스가 실행되면 다시 확인하세요.",
  "services.domainCopied": "클립보드에 복사했습니다",
  "services.domainCopyError": "클립보드에 복사하지 못했습니다",
  "services.domainRedirectsTo": "리디렉션 대상: {canonical}",
  "services.domainVerifySuccess": "{name} 확인됨",
  "services.domainVerifyError":
    "{name}을(를) 확인하지 못했습니다. 다시 시도하시겠어요?",
  "services.platformSubdomainTitle": "플랫폼 서브도메인",
  "services.platformSubdomainDescription":
    "활성화하면 모든 사용자 지정 도메인과 함께 서비스가 플랫폼 서브도메인에서도 계속 접근할 수 있습니다. 사용자 지정 도메인으로만 제공하려면 비활성화하세요.",
  "services.platformSubdomainEnabled": "사용",
  "services.platformSubdomainDisabled": "사용 안 함",
  "services.platformSubdomainPending":
    "서비스가 실행되면 플랫폼 URL이 할당됩니다.",
  "services.platformSubdomainReachable":
    "서비스는 {url}에서 접근할 수 있습니다.",
  "services.platformSubdomainNotReachable":
    "서비스는 {url}에서 접근할 수 없습니다.",
  "services.platformSubdomainToggleLabel": "플랫폼 서브도메인 전환",
  "services.platformSubdomainNeedsCustomDomain":
    "플랫폼 서브도메인을 제거하기 전에 사용자 지정 도메인을 추가하세요.",
  "services.platformSubdomainDisableTitle": "플랫폼 서브도메인 비활성화",
  "services.platformSubdomainEnableTitle": "플랫폼 서브도메인 활성화",
  "services.platformSubdomainDisableBody":
    "이 서비스는 {url}에서 공용 인터넷으로 접근할 수 없게 됩니다. bex는 모든 사용자 지정 도메인의 트래픽을 계속 처리합니다.",
  "services.platformSubdomainEnableBody":
    "{url}에서 서비스로 향하는 공용 인터넷 트래픽을 다시 시작합니다.",
  "services.platformSubdomainSudoPrompt":
    "확인하려면 아래에 다음을 입력하세요: {phrase}",
  "services.platformSubdomainItsSubdomain": "플랫폼 서브도메인",
  "services.subdomainPolicyEnabled":
    "{name}의 플랫폼 서브도메인을 활성화했습니다.",
  "services.subdomainPolicyDisabled":
    "{name}의 플랫폼 서브도메인을 비활성화했습니다.",
  "services.subdomainPolicyEnableError":
    "플랫폼 서브도메인을 활성화하는 중 오류가 발생했습니다. 다시 시도하세요.",
  "services.subdomainPolicyDisableError":
    "플랫폼 서브도메인을 비활성화하는 중 오류가 발생했습니다. 다시 시도하세요.",
  "services.maintenanceModeTitle": "유지 관리 모드",
  "services.maintenanceModeDescription":
    "서비스를 일시 중지하지 않고 유지 관리 페이지 뒤로 오프라인 상태로 전환합니다. 파드는 계속 실행되며 공개 트래픽만 리디렉션됩니다.",
  "services.maintenanceModeEnabled": "사용",
  "services.maintenanceModeDisabled": "사용 안 함",
  "services.maintenanceModeSwitchHint":
    "이 서비스가 제공하는 모든 호스트가 유지 관리 페이지로 응답합니다.",
  "services.maintenanceModePaidOnly":
    "유지 관리 모드는 유료 인스턴스에서만 사용할 수 있습니다.",
  "services.paidOnlyBadge": "유료",
  "services.paidOnlyUpgrade": "업그레이드",
  "services.gatedFeature": "제한된 기능",
  "services.maintenanceModePendingPaidPlan":
    "이 서비스는 아직 무료 플랜으로 실행 중입니다. 배포하여 저장된 컴퓨팅 플랜을 적용한 다음 유지 관리 모드를 켜세요.",
  "services.maintenanceModeApplyingPaidPlan":
    "이 서비스는 아직 무료 플랜으로 실행 중입니다. 현재 배포가 끝나면 유지 관리 모드를 켤 수 있습니다.",
  "services.maintenanceModeToggleLabel": "유지 관리 모드 전환",
  "services.maintenanceModeUriLabel": "사용자 지정 유지 관리 페이지 URL",
  "services.maintenanceModeUriPlaceholder":
    "https://status.example.com/maintenance (선택 사항)",
  "services.maintenanceModeUriHint":
    "기본 페이지 대신 이 페이지를 가져와 제공합니다. 비워 두면 bex의 기본 유지 관리 페이지를 사용합니다. 이 서비스 자체의 URL을 가리키면 안 됩니다.",
  "services.maintenanceModeUriEdit": "유지 관리 페이지 URL 편집",
  "services.maintenanceModeEnableAction": "유지 관리 모드 사용",
  "services.confirmMaintenanceModeTitle": "유지 관리 모드를 사용하시겠습니까?",
  "services.confirmMaintenanceModeBody":
    "비활성화할 때까지 {name} 서비스의 모든 방문자에게 유지 관리 페이지가 표시됩니다. 서비스의 파드는 계속 실행됩니다.",
  "services.maintenanceModeEnabledSuccess":
    "유지 관리 모드를 사용 설정했습니다.",
  "services.maintenanceModeDisabledSuccess": "유지 관리 모드를 해제했습니다.",
  "services.maintenancePageSavedSuccess": "유지 관리 페이지를 저장했습니다.",
  "services.maintenancePageClearedSuccess":
    "기본 유지 관리 페이지로 복원했습니다.",
  "services.maintenanceModeError":
    "유지 관리 모드를 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.edgeCachingTitle": "엣지 캐싱",
  "services.edgeCachingDescription":
    "정적 콘텐츠를 엣지에서 제공하여 성능을 높이고 서비스 부하를 줄입니다.",
  "services.edgeCachingFileTypesLabel": "캐시 가능한 파일 유형",
  "services.edgeCachingFileTypesHelp":
    "bex가 서비스에 대해 캐시할 수 있는 파일 유형을 지정합니다. {header} 헤더로 이 동작을 세밀하게 조정할 수 있습니다.",
  "services.edgeCachingFileTypesEdit": "캐시 가능한 파일 유형 편집",
  "services.edgeCachingOptionNone": "없음",
  "services.edgeCachingOptionNoneDesc":
    "엣지 캐싱을 끄고 모든 콘텐츠를 서비스에서 직접 제공합니다.",
  "services.edgeCachingOptionStatic": "일반 정적 파일",
  "services.edgeCachingOptionStaticDesc":
    "이미지나 PDF처럼 일반적으로 정적인 파일 유형만 캐시합니다. JS와 CSS는 포함하지만 HTML과 JSON은 포함하지 않습니다.",
  "services.edgeCachingOptionAll": "모든 파일(고급)",
  "services.edgeCachingOptionAllDesc":
    "Cache-Control 또는 Set-Cookie 헤더로 막지 않는 한 이 서비스의 모든 응답을 캐시합니다.",
  "services.edgeCachingPaidOnly":
    "엣지 캐싱은 유료 인스턴스에서만 사용할 수 있습니다.",
  "services.edgeCachingLastPurged": "마지막으로 비운 시각",
  "services.edgeCachingLastPurgedHelp":
    "캐시를 비우면 캐시된 파일이 즉시 무효화되어 최신 콘텐츠가 표시됩니다. 핫픽스 후나 콘텐츠가 오래되었을 때 유용합니다.",
  "services.edgeCachingLastPurgedNever": "없음",
  "services.edgeCachingLastPurgedBy": "{time}, {member}",
  "services.edgeCachingSaveError":
    "캐시 프로필을 저장하지 못했습니다. 다시 시도하세요.",
  "services.edgeCachingPurgeAction": "캐시 비우기",
  "services.edgeCachingPurgeConfirmTitle": "엣지 캐시를 비우시겠습니까?",
  "services.edgeCachingPurgeConfirmBody":
    "이 작업은 엣지에서 캐시된 모든 파일을 제거하여 사용자가 최신 콘텐츠를 받도록 합니다. 이 작업은 되돌릴 수 없습니다.",
  "services.edgeCachingPurgeConfirmAction": "확인 후 비우기",
  "services.edgeCachingPurgeError":
    "캐시를 비우지 못했습니다. 다시 시도하세요.",
  "services.edgeCachingEnableConfirmTitle": "엣지 캐싱을 활성화할까요?",
  "services.edgeCachingEnableConfirmHeaders":
    "정적 자산은 앱의 Cache-Control 헤더에 따라 엣지에 캐시됩니다.",
  "services.edgeCachingEnableConfirmRedeploy":
    "재배포 시 캐시가 자동으로 비워집니다.",
  "services.edgeCachingEnableConfirmNoteTitle": "로그 및 메트릭 참고 사항",
  "services.edgeCachingEnableConfirmNoteLead":
    "캐시된 응답은 애플리케이션 서버에 도달하지 않습니다. 이러한 요청은 다음과 같습니다.",
  "services.edgeCachingEnableConfirmNoteAbsent":
    "서비스 로그나 요청 메트릭에 표시되지 않습니다",
  "services.edgeCachingEnableConfirmNoteLogged":
    "캐시 미스이거나 캐시를 명시적으로 우회하는 경우(예: Cache-Control: no-store)에만 기록됩니다",
  "services.edgeCachingEnableConfirmNoteLower":
    "로그나 대시보드의 요청량이 더 적게 보일 수 있습니다",
  "services.edgeCachingEnableConfirmAction": "확인",
  "services.edgeCachingPendingActivate":
    "다음 배포에서 유료 컴퓨팅 플랜이 적용된 후 활성화됩니다.",
  "services.edgeCachingApplyingActivate":
    "현재 배포가 끝나 유료 컴퓨팅 플랜이 적용되면 활성화됩니다.",
  "services.edgeCachingPendingStop":
    "다음 배포에서 Free 플랜이 적용되기 전까지 엣지 캐싱이 계속 활성화됩니다.",
  "services.edgeCachingApplyingStop":
    "현재 배포가 끝나 Free 플랜이 적용되기 전까지 엣지 캐싱이 계속 활성화됩니다.",
  "services.runtimeLabel": "런타임",
  "services.runtimePlaceholder": "런타임 선택",
  "services.maintenanceModeBannerTitle": "유지 관리 모드가 켜져 있습니다",
  "services.maintenanceModeBannerBody":
    "방문자에게 이 서비스 대신 유지 관리 페이지가 표시됩니다. 파드는 계속 실행 중이며, 정상 서비스를 재개하려면 설정에서 유지 관리 모드를 해제하세요.",
  "services.autoDeployDisabledTitle":
    "의도치 않은 배포를 막기 위해 Auto-Deploy가 비활성화되었습니다.",
  "services.autoDeployDisabledRollback":
    "이 서비스는 이전 배포로 롤백되었습니다.",
  "services.autoDeployDisabledManualDeploy":
    "이 서비스는 특정 커밋으로 배포되었습니다.",
  "services.autoDeployDisabledSettings": "Auto-Deploy 설정",
  "services.deployTitle": "배포",
  "services.deployDescription": "이 Cron Job이 실행되는 방식입니다.",
  "services.deploySuccess": "Cron Job 설정을 저장했습니다.",
  "services.cronScheduleSaved": "다음 실행부터 새 스케줄이 적용됩니다.",
  "services.cronCommandSaved":
    "새 명령을 적용하는 배포가 진행 중이며, 이후 실행부터 새 명령이 사용됩니다.",
  "services.deployError":
    "Cron Job 설정을 저장하지 못했습니다. 다시 시도하세요.",
  "services.deployRefreshFailed":
    "Cron Job 설정이 저장되었지만 이 페이지를 새로 고치지 못했습니다. 다시 시도하거나 페이지를 새로고침하여 저장된 설정을 확인하세요.",
  "services.deployRefreshPending":
    "설정이 저장되었습니다. 추가로 편집하기 전에 최신 정보를 불러오는 중입니다.",
  "services.deployScheduleLabel": "스케줄",
  "services.cronScheduleHelp": "{link}으로 지정하는 명령 실행 일정입니다.",
  "services.cronScheduleHelpLink": "cron 표현식",
  "services.deploySchedulePlaceholder": "*/5 * * * *",
  "services.deployScheduleEdit": "스케줄 편집",
  "services.deployCommandEdit": "명령 편집",
  "services.cronScheduleNeverFires":
    "이 스케줄은 실행되지 않습니다. 일과 월이 일치하는 날짜가 없습니다(예: 31 2는 2월 31일).",
  "services.deployScheduleError":
    "0 * * * *와 같은 올바른 5개 필드 cron 표현식을 입력하세요.",
  "services.deployScheduleRequired": "스케줄은 필수입니다.",
  "services.deployCommandLabel": "명령",
  "services.deployCommandPlaceholder": "예: python script.py",
  "services.deployCommandHint":
    "선택 사항: Dockerfile의 CMD 및 ENTRYPOINT 명령을 다른 명령으로 덮어써 서비스를 시작합니다.",
  "services.deployCommandNativeHint": "주기적으로 실행할 명령입니다.",
  "services.deployCommandRequired": "명령은 필수입니다.",
  "services.buildTitle": "빌드",
  "services.buildDescription":
    "bex가 저장소에서 서비스를 빌드하는 방식을 구성합니다.",
  "services.deploySectionTitle": "배포",
  "services.deploySectionDescription":
    "bex가 서비스를 배포하고 실행하는 방식을 구성합니다.",
  "services.buildDeploySourceLabel": "소스",
  "services.buildDeploySourceHint":
    "이 서비스를 빌드하는 Git 저장소입니다. 연결된 저장소 중 하나를 선택하거나 저장소 URL을 붙여 넣으세요.",
  "services.buildDeploySourcePlaceholder": "https://github.com/owner/repo",
  "services.buildDeploySourceEdit": "소스 편집",
  "services.buildDeploySourceConfirmTitle":
    "소스를 전환하시겠습니까? 새 소스: {value}",
  "services.buildDeployBranchLabel": "브랜치",
  "services.buildDeployBranchHint": "빌드하고 배포할 Git 브랜치입니다.",
  "services.buildDeployBranchEmpty": "main",
  "services.buildDeployBranchPlaceholder": "main",
  "services.buildDeployBranchEdit": "브랜치 편집",
  "services.buildDeployBranchConfirmTitle":
    '브랜치를 변경하시겠습니까? 새 브랜치: "{value}"',
  "services.buildDeployRootDirLabel": "루트 디렉터리",
  "services.buildDeployRootDirOptional": "선택 사항",
  "services.buildDeployRootDirHint":
    "설정하면 저장소 루트 대신 이 디렉터리에서 명령이 실행됩니다. 이 디렉터리 밖의 코드 변경은 빌드 필터의 포함 경로와 일치하지 않는 한 자동 배포를 트리거하지 않습니다. 모노레포에서 가장 많이 사용합니다.",
  "services.buildDeployRootDirPlaceholder": "예: backend",
  "services.buildDeployEdit": "루트 디렉터리 편집",
  "services.buildDeployCancel": "취소",
  "services.verifyRootDirTitle": "설정 확인",
  "services.verifyRootDirDescription":
    "아래 설정은 루트 디렉터리를 기준으로 적용됩니다. 필요에 따라 설정을 검토하고 업데이트하세요.",
  "services.verifyRootDirSubmit": "필드 업데이트",
  "services.buildDeploySuccess": "루트 디렉터리를 업데이트했습니다.",
  "services.buildDeployError":
    "루트 디렉터리를 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.sourceUpdateSuccess": "소스를 업데이트했습니다.",
  "services.sourceUpdateDeploying":
    "소스를 업데이트했습니다. 새 배포를 시작합니다.",
  "services.sourceUpdateError":
    "소스를 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.sourceImageTitle": "이미지",
  "services.sourceBuildDescription": "{type}의 빌드 소스",
  "services.sourceCredentialLabel": "자격 증명",
  "services.sourceNoCredentials": "자격 증명 없음",
  "services.sourceImageDescription": "{type}의 이미지 소스",
  "services.sourceDialogDescription":
    "Git 리포지토리, 기존 빌드 소스 또는 Docker 이미지를 선택하세요. 제출하면 새 배포가 시작됩니다.",
  "services.sourceDialogDescriptionStatic":
    "이 Static Site의 기반이 될 Git 리포지토리를 선택하세요. 제출하면 새 배포가 시작됩니다.",
  "services.sourceMissing": "구성되지 않음",
  "services.sourceRepoAccessLostTitle":
    "bex의 GitHub 앱이 이 저장소를 읽을 수 없습니다",
  "services.sourceRepoAccessLostBody":
    "푸시가 더 이상 이 서비스를 배포하지 않습니다. 저장소가 다른 GitHub 계정으로 옮겨졌다면 그 계정에 GitHub 앱을 설치하세요. 그렇지 않다면 앱에 저장소 접근 권한을 다시 부여하세요.",
  "services.sourceEdit": "편집",
  "services.sourceDialogTitle": "소스 업데이트",
  "services.sourcePickerLabel": "소스 선택",
  "services.sourceBranchHint":
    "브랜치를 선택하거나 목록에 없는 브랜치를 직접 입력하세요.",
  "services.sourceBranchEmpty":
    "일치하는 브랜치가 없습니다. 브랜치 이름을 입력하세요.",
  "services.sourceTabBuildSource": "빌드 소스",
  "services.sourceBuildSourceLabel": "빌드 소스",
  "services.sourceBuildSourceBuildsFrom": "빌드 원본",
  "services.sourceBuildSourceEmpty":
    "이 워크스페이스에는 아직 빌드 소스가 없습니다. API 또는 MCP로 빌드 소스를 만든 다음 여기서 서비스를 연결하세요.",
  "services.sourceBuildSourceLoadError":
    "이 워크스페이스의 빌드 소스를 불러오지 못했습니다. 대화 상자를 닫고 다시 시도하세요.",
  "services.sourceBuildSourcePlaceholder": "빌드 소스 선택",
  "services.sourceBuildSourceStartHint":
    "이 빌드 소스는 네이티브 런타임을 사용하므로 서비스에 자체 시작 명령이 필요합니다.",
  "services.sourceBuildCommandOptionalHint":
    "선택 사항입니다. 비워 두면 리포지토리의 파일이 그대로 게시됩니다.",
  "services.sourcePublishDirectoryRequired": "게시 디렉터리를 입력하세요.",
  "services.sourceDeploy": "배포",
  "services.sourceDeploying": "배포 중",
  "services.sourceConnect": "연결",
  "services.sourceConnecting": "연결 중",
  "services.startCommandLabel": "시작 명령",
  "services.dockerCommandLabel": "Docker 명령",
  "services.startCommandHint":
    "빌드가 성공한 후 이 서비스를 시작하는 명령입니다.",
  "services.startCommandConfirmEmpty": "기본 명령",
  "services.startCommandPlaceholder": "예: npm start",
  "services.startCommandEdit": "시작 명령 편집",
  "services.dockerCommandEdit": "Docker 명령 편집",
  "services.dockerCommandPlaceholder": "예: bin/server",
  "services.startCommandConfirmTitle":
    "시작 명령을 변경하시겠습니까? 새 명령: {value}",
  "services.dockerCommandConfirmTitle":
    "Docker 명령을 변경하시겠습니까? 새 명령: {value}",
  "services.startCommandConfirmBody":
    "서비스가 새 명령으로 재배포됩니다. 진행 중인 요청은 이전 인스턴스가 교체되기 전에 완료됩니다.",
  "services.startCommandConfirmBodyNeverLive":
    "서비스가 새 명령으로 배포됩니다. 아직 서비스 중인 것이 없으며, 배포가 성공하면 라이브가 됩니다.",
  "services.startCommandSuccess": "시작 명령을 업데이트했습니다.",
  "services.startCommandError":
    "시작 명령을 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.dockerCommandSuccess": "Docker 명령을 업데이트했습니다.",
  "services.dockerCommandError":
    "Docker 명령을 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.buildCommandLabel": "빌드 명령",
  "services.buildCommandHint":
    "bex는 배포할 때마다 먼저 이 명령을 실행해 앱을 빌드합니다.",
  "services.buildCommandHintStatic":
    "bex는 배포할 때마다 먼저 이 명령을 실행해 앱을 빌드합니다. 비워 두면 빌드 명령을 건너뜁니다.",
  "services.buildCommandConfirmRemoveTitle": "빌드 명령을 제거하시겠습니까?",
  "services.buildCommandBlank": "비워 둘 수 없습니다",
  "services.buildCommandPlaceholder": "npm run build",
  "services.buildCommandEdit": "빌드 명령 편집",
  "services.buildCommandConfirmTitle":
    "빌드 명령을 변경하시겠습니까? 새 명령: {value}",
  "services.buildCommandConfirmBody":
    "서비스가 새 빌드 명령으로 재배포됩니다. 기존 요청은 이전 인스턴스가 교체되기 전에 모두 처리됩니다.",
  "services.buildCommandConfirmBodyNeverLive":
    "서비스가 새 빌드 명령으로 빌드되고 배포됩니다. 아직 서비스 중인 것이 없으며, 배포가 성공하면 라이브가 됩니다.",
  "services.buildCommandConfirmBodyStatic":
    "새 빌드 명령으로 다시 빌드가 시작됩니다. 새 빌드가 성공적으로 게시될 때까지 사이트는 현재 게시된 버전을 계속 제공합니다.",
  "services.buildCommandConfirmBodyCron":
    "새 빌드 명령으로 다시 빌드가 시작됩니다. 새 빌드가 성공하면 이후 예약 실행에 새 빌드가 사용됩니다.",
  "services.staticBuildConfirmBodyNeverLive":
    "이 변경 사항으로 빌드가 시작됩니다. 사이트는 아직 게시되지 않았으며, 이 빌드가 성공하면 라이브가 됩니다.",
  "services.buildCommandSuccess": "빌드 명령을 업데이트했습니다.",
  "services.buildCommandError":
    "빌드 명령을 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.dockerfilePathLabel": "Dockerfile 경로",
  "services.dockerfilePathHint":
    "루트 디렉터리를 기준으로 한 Dockerfile 경로입니다. 비워 두면 Dockerfile을 사용합니다.",
  "services.dockerfilePathConfirmEmpty": "기본 Dockerfile",
  "services.dockerfilePathPlaceholder": "예: docker/Dockerfile.prod",
  "services.dockerfilePathEdit": "Dockerfile 경로 편집",
  "services.dockerfilePathConfirmTitle":
    "Dockerfile 경로를 변경하시겠습니까? 새 경로: {value}",
  "services.dockerfilePathConfirmBody":
    "서비스가 선택한 Dockerfile로 다시 빌드되고, 생성된 이미지가 배포됩니다.",
  "services.dockerfilePathSuccess": "Dockerfile 경로를 업데이트했습니다.",
  "services.dockerfilePathError":
    "Dockerfile 경로를 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.dockerContextLabel": "Docker 빌드 컨텍스트 디렉터리",
  "services.dockerContextHint":
    "루트 디렉터리를 기준으로 한 빌드 컨텍스트입니다. 비워 두면 루트 디렉터리를 사용합니다.",
  "services.dockerContextConfirmEmpty": "루트 디렉터리",
  "services.dockerContextPlaceholder": "예: .",
  "services.dockerContextEdit": "Docker 빌드 컨텍스트 디렉터리 편집",
  "services.dockerContextConfirmTitle":
    "Docker 빌드 컨텍스트 디렉터리를 변경하시겠습니까? 새 디렉터리: {value}",
  "services.dockerContextConfirmBody":
    "서비스가 새 빌드 컨텍스트로 다시 빌드되고, 생성된 이미지가 배포됩니다.",
  "services.dockerContextSuccess":
    "Docker 빌드 컨텍스트 디렉터리를 업데이트했습니다.",
  "services.dockerContextError":
    "Docker 빌드 컨텍스트 디렉터리를 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.buildFilterLabel": "빌드 필터",
  "services.buildFilterHint":
    "git push로 일치하는 파일이 변경될 때만 배포를 트리거합니다. 경로는 루트 디렉터리를 설정해도 저장소 루트를 기준으로 한 glob 패턴입니다(예: src/**, **/*.md).",
  "services.buildFilterIncludedTitle": "포함 경로",
  "services.buildFilterIncludedHint":
    "변경된 파일이 이 중 하나와 일치할 때만 push로 배포되며, 루트 디렉터리 밖의 파일도 마찬가지입니다. 비워 두면 루트 디렉터리 안의 모든 경로가 포함됩니다.",
  "services.buildFilterIncludedPlaceholder": "예: src/**",
  "services.buildFilterAddIncluded": "포함 경로 추가",
  "services.buildFilterRemoveIncluded": "포함 경로 제거",
  "services.buildFilterIgnoredTitle": "무시 경로",
  "services.buildFilterIgnoredHint":
    "변경된 파일이 이 중 하나와 일치하면 포함 경로와도 일치하더라도 배포가 트리거되지 않습니다.",
  "services.buildFilterIgnoredPlaceholder": "예: docs/**",
  "services.buildFilterAddIgnored": "무시 경로 추가",
  "services.buildFilterRemoveIgnored": "무시 경로 제거",
  "services.buildPathTooLong": "최대 512바이트",
  "services.buildPathControlChar": "제어 문자나 탭을 포함할 수 없습니다",
  "services.buildPathBackslash": "경로 구분자로 \\ 대신 /를 사용하세요",
  "services.buildPathAbsolute":
    "저장소 기준 상대 경로여야 하며 /로 시작할 수 없습니다",
  "services.buildPathDotDot":
    "저장소 내부에 있어야 합니다. .. 세그먼트를 사용할 수 없습니다",
  "services.buildPathEmptySegment":
    "빈 세그먼트를 포함할 수 없습니다. //와 끝의 /를 사용할 수 없습니다",
  "services.buildFilterUnclosedClass": "[가 ]로 닫히지 않았습니다",
  "services.healthCheckPathSlash":
    "/로 시작해야 하며, 포트만 확인하려면 비워 두세요",
  "services.buildFilterSave": "빌드 필터 저장",
  "services.buildFilterSuccess": "빌드 필터를 업데이트했습니다.",
  "services.buildFilterError":
    "빌드 필터를 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.preDeployLabel": "사전 배포 명령",
  "services.preDeployHint":
    "새 이미지가 트래픽을 처리하기 전에 한 번 실행됩니다(예: 데이터베이스 마이그레이션). 0이 아닌 코드로 종료되면 배포가 실패하고 이전 버전이 계속 라이브 상태로 유지됩니다.",
  "services.preDeployPaidOnly":
    "사전 배포 명령은 유료 인스턴스에서만 사용할 수 있습니다.",
  "services.preDeployPlaceholder": "예: npm run migrate",
  "services.preDeployEdit": "사전 배포 명령 편집",
  "services.healthCheckPathConfirmTitle":
    "헬스 체크 경로를 변경하시겠습니까? 새 값: {value}",
  "services.healthCheckPathConfirmEmpty": "TCP 확인",
  "services.preDeployConfirmTitle":
    "사전 배포 명령을 변경하시겠습니까? 새 명령: {value}",
  "services.preDeployConfirmEmpty": "사전 배포 명령 없음",
  "services.settingRedeployConfirmBody":
    "서비스가 새 설정으로 재배포됩니다. 진행 중인 요청은 이전 인스턴스가 교체되기 전에 완료됩니다.",
  "services.settingRedeployConfirmBodyNeverLive":
    "서비스가 새 설정으로 배포됩니다. 아직 서비스 중인 것이 없으며, 배포가 성공하면 라이브가 됩니다.",
  "services.preDeployConfirmBody":
    "서비스가 재배포되며, 새 릴리스가 라이브가 되기 전에 새 명령이 실행됩니다. 진행 중인 요청은 이전 인스턴스가 교체되기 전에 완료됩니다.",
  "services.preDeployConfirmBodyNeverLive":
    "서비스가 배포되며, 릴리스가 라이브가 되기 전에 새 명령이 실행됩니다. 아직 서비스 중인 것이 없으며, 배포가 성공하면 라이브가 됩니다.",
  "services.preDeploySuccess":
    "사전 배포 명령을 업데이트했습니다. 새 배포가 시작되었습니다.",
  "services.preDeployError":
    "사전 배포 명령을 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.autoDeployLabel": "자동 배포",
  "services.autoDeployOnCommit": "커밋 시",
  "services.autoDeployAfterChecks": "CI 검사 통과 후",
  "services.autoDeployOn": "켜짐",
  "services.autoDeployOff": "꺼짐",
  "services.autoDeployEdit": "자동 배포 편집",
  "services.autoDeployViaGitHub":
    "추적 중인 브랜치에 push하면 GitHub 앱을 통해 자동으로 재배포됩니다.",
  "services.autoDeployViaWebhook":
    "이 저장소의 수동 git 웹훅이 이 설치의 BEX_WEBHOOK_SECRET으로 구성된 경우에만 push 시 재배포됩니다.",
  "services.autoDeployUnavailable":
    "이 저장소에서는 자동 배포를 실행할 수 없습니다. GitHub가 bex로 push 이벤트를 보내지 않습니다. GitHub 앱을 통해 저장소를 연결하거나 Deploy Hook으로 배포를 트리거하세요.",
  "services.autoDeployUnavailableCron":
    "이 저장소에서는 자동 배포를 실행할 수 없습니다. GitHub가 bex로 push 이벤트를 보내지 않습니다. GitHub 앱을 통해 저장소를 연결하거나 배포 페이지의 '수동 빌드'로 배포하세요.",
  "services.autoDeployDeliveryUnknown":
    "추적 중인 브랜치에 대한 push가 bex에 전달되는 방식을 확인하는 중… 이 상태가 계속되면 GitHub에 연결할 수 없어 전달 방식을 확인할 수 없는 것입니다.",
  "services.autoDeployOnSuccess": "자동 배포를 켰습니다.",
  "services.autoDeployChecksSuccess":
    "이제 자동 배포는 CI 검사가 통과할 때까지 기다립니다.",
  "services.autoDeployOffSuccess": "자동 배포를 껐습니다.",
  "services.autoDeployError":
    "자동 배포를 변경하지 못했습니다. 다시 시도하세요.",
  "services.deployHookTitle": "Deploy Hook",
  "services.deployHookDescription":
    "비밀 URL 하나로 CI에서 배포를 트리거합니다.",
  "services.deployHookURLLabel": "Deploy Hook URL",
  "services.deployHookReveal": "Deploy Hook URL 표시",
  "services.deployHookHide": "Deploy Hook URL 숨기기",
  "services.deployHookCopy": "Deploy Hook URL 복사",
  "services.deployHookCopied": "Deploy Hook URL을 복사했습니다.",
  "services.deployHookCopyError": "Deploy Hook URL을 복사하지 못했습니다.",
  "services.deployHookSecretHint":
    "이 URL을 비밀로 유지하세요. URL을 가진 사람은 누구나 API 키 없이 이 서비스를 배포할 수 있습니다.",
  "services.deployHookRegenerate": "Hook 재생성",
  "services.deployHookRegenerateTitle": "Deploy Hook을 재생성하시겠습니까?",
  "services.deployHookRegenerateWarning":
    "현재 URL은 즉시 작동하지 않게 됩니다. 이 URL을 사용하는 모든 CI 시스템, Cron Job, 연동을 업데이트하세요.",
  "services.deployHookCancel": "취소",
  "services.deployHookRegenerateConfirm": "재생성",
  "services.deployHookRegenerated":
    "Deploy Hook을 재생성했습니다. 이전 URL은 더 이상 작동하지 않습니다.",
  "services.deployHookRegenerateError":
    "Deploy Hook을 재생성하지 못했습니다. 다시 시도하세요.",
  "services.deployHookLoadError": "Deploy Hook URL을 불러오지 못했습니다.",
  "services.colType": "유형",
  "services.typeWeb": "Web Service",
  "services.typePrivate": "Private Service",
  "services.typeWorker": "Background Worker",
  "services.typeCron": "Cron Job",
  "services.typeStatic": "Static Site",
  "services.staticCancel": "취소",
  "services.publishPathEscapes":
    "이 경로는 저장소 밖으로 벗어납니다. 게시 디렉터리는 루트 디렉터리를 기준으로 해석되므로 .. 세그먼트를 제거하세요.",
  "services.publishPathControlChar": "제어 문자나 줄 바꿈을 포함할 수 없습니다",
  "services.publishPathLabel": "게시 디렉터리",
  "services.publishPathPlaceholder": "dist",
  "services.publishPathEdit": "게시 디렉터리 편집",
  "services.publishPathHint":
    "게시할 빌드된 에셋이 들어 있는 디렉터리의 상대 경로입니다. 예: {build}, {dist}, {frontend}.",
  "services.publishPathSaved": "게시 디렉터리를 업데이트했습니다",
  "services.publishPathRepublishNote": "사이트가 곧 다시 게시됩니다.",
  "services.publishPathError": "게시 디렉터리를 업데이트하지 못했습니다",
  "services.routesTitle": "리디렉션 및 리라이트",
  "services.routesHint":
    "순서대로 일치 여부를 확인하며 처음 일치하는 규칙이 적용됩니다. 리디렉션은 301을 반환하고, 리라이트는 다른 경로를 제공합니다(SPA 폴백은 /*를 /index.html로 리라이트). :name 세그먼트는 경로 세그먼트 하나를 캡처합니다(예: /blog/posts/:postid → /blog/:postid).",
  "services.routeAdd": "규칙 추가",
  "services.routeType": "작업",
  "services.routeSource": "소스",
  "services.routeDestination": "대상",
  "services.routeRewrite": "리라이트",
  "services.routeRedirect": "리디렉션",
  "services.routeTypeAria": "규칙 {n} 작업",
  "services.routeSourceAria": "규칙 {n} 소스",
  "services.routeDestinationAria": "규칙 {n} 대상",
  "services.routeMoveUp": "규칙 {n} 위로 이동",
  "services.routeMoveDown": "규칙 {n} 아래로 이동",
  "services.routeRemove": "규칙 {n} 제거",
  "services.routesLimitReached": "최대 {max}개 규칙 한도에 도달했습니다.",
  "services.routesLimitExceeded":
    "규칙은 최대 {max}개까지 허용됩니다. 저장하려면 초과 규칙을 제거하세요.",
  "services.routesSave": "경로 저장",
  "services.staticRuleRequired": "필수 항목",
  "services.staticRulePathSlash": "/로 시작하는 경로여야 합니다",
  "services.staticRuleExternalHost":
    "고정된 호스트가 있는 일반 http(s) URL을 사용하세요(예: https://example.org/new)",
  "services.staticRuleRewritePublicHost":
    "사설, 루프백, 링크-로컬 또는 내부 주소가 아닌 공개적으로 접근 가능한 호스트여야 합니다",
  "services.staticRuleLocalPath":
    "//host가 아닌 이 사이트 내의 경로여야 합니다",
  "services.staticRuleDestinationPathOrUrl":
    "경로 또는 http(s) URL이어야 합니다",
  "services.staticRuleFixRows": "저장하려면 표시된 행을 수정하세요.",
  "services.staticRuleEmptyRow": "저장하려면 빈 행을 채우거나 제거하세요.",
  "services.staticRuleRow": "{row}행:",
  "services.staticRulePathTooLong": "최대 2048바이트",
  "services.staticRuleSourceRepeatsPlaceholder":
    "각 :name은 소스에 한 번만 나올 수 있습니다",
  "services.staticRuleUndeclaredPlaceholder":
    "소스에 선언되지 않은 :name을 사용했습니다",
  "services.staticRuleHeaderNameTooLong": "최대 256자",
  "services.staticRuleHeaderNameInvalid": "올바른 HTTP 헤더 이름이 아닙니다",
  "services.staticRuleHeaderNameReserved":
    "이 헤더는 서버에서 설정하며 재정의할 수 없습니다",
  "services.staticRuleHeaderValueTooLong": "최대 4096바이트",
  "services.staticRuleHeaderValueInvalid":
    "헤더 값에 사용할 수 없는 문자가 포함되어 있습니다",
  "services.staticRuleCookieDomain":
    "공유 호스팅에서는 Set-Cookie로 Domain을 설정할 수 없습니다",
  "services.staticRoutesSaved": "경로를 업데이트했습니다",
  "services.staticRoutesError": "경로를 업데이트하지 못했습니다",
  "services.headersTitle": "응답 헤더",
  "services.headersHint":
    "경로가 일치하는 응답에 추가되는 사용자 지정 응답 헤더입니다. Content-Length 같은 본문 프레이밍 및 연결 헤더는 서버에서 설정하며 재정의할 수 없습니다. Content-Encoding은 실제로 압축되어 저장된 파일에만 설정하세요.",
  "services.headerAdd": "헤더 추가",
  "services.headerPath": "경로",
  "services.headerName": "이름",
  "services.headerValue": "값",
  "services.headerPathAria": "헤더 {n} 경로",
  "services.headerNameAria": "헤더 {n} 이름",
  "services.headerValueAria": "헤더 {n} 값",
  "services.headerRemove": "헤더 {n} 제거",
  "services.headersLimitReached": "최대 {max}개 헤더 한도에 도달했습니다.",
  "services.headersLimitExceeded":
    "헤더는 최대 {max}개까지 허용됩니다. 저장하려면 초과 헤더를 제거하세요.",
  "services.headersSave": "헤더 저장",
  "services.staticHeadersSaved": "헤더를 업데이트했습니다",
  "services.staticHeadersError": "헤더를 업데이트하지 못했습니다",
  "services.typeUnknown": "서비스",
  "services.cronRunColDuration": "소요 시간",
  "services.cronRunStatusSucceeded": "실행 성공",
  "services.cronRunStatusFailed": "실행 실패",
  "services.cronRunStatusCanceled": "취소됨",
  "services.cronRunStatusInProgress": "진행 중",
  "services.cronRunStatusLastSuccessful": "마지막 성공 실행",
  "services.cronRunCancel": "취소",
  "services.cronRunCancelError": "Cron 실행을 취소하지 못했습니다.",
  "services.cronTriggerRun": "실행 트리거",
  "services.cronTriggerError":
    "실행을 트리거하지 못했습니다. 잠시 후 다시 시도하세요.",
  "services.cronTriggerForbidden": "이 Cron Job을 실행할 권한이 없습니다.",
  "services.cronTriggerNoBuild":
    "성공한 빌드가 없습니다. {deploys}에서 확인하세요.",
  "services.cronTriggerSuspended":
    "실행을 트리거하려면 이 Cron Job을 재개하세요.",
  "services.cronRunsLoadMore": "더 보기",
  "services.cronRunsLoadingMore": "불러오는 중…",
  "services.cronRunsLoadError": "Cron 실행 기록을 불러오지 못했습니다.",
  "services.cronRunsLoadFailed":
    "죄송합니다. 이 Cron Job의 실행 기록을 불러오지 못했습니다. 새로고침 후 다시 시도해 보세요.",
  "services.cronRunsSearchPlaceholder": "Cron Job 실행 검색",
  "services.cronRunsSearchClear": "검색 지우기",
  "services.cronRunsColRun": "실행",
  "services.cronRunsColTrigger": "트리거",
  "services.cronRunTitle": "Cron Job 실행",
  "services.cronRunStartedAgo": "{timestamp} 실행됨",
  "services.cronRunBy": "{user}님이 실행",
  "services.cronRunByYou": "내가 실행",
  "services.cronRunCanceledBy": "{user}님이 취소함",
  "services.cronRunCanceledByYou": "내가 취소함",
  "services.cronRunTriggerScheduled": "예약됨",
  "services.cronRunTriggerManual": "수동",
  "services.cronRunsNoMatchTitle": "일치하는 결과가 없습니다",
  "services.cronRunsNoMatchBody":
    "찾는 항목이 없나요? 검색어를 바꾸거나 오타가 없는지 확인하세요.",
  "services.cronRunsResetSearch": "검색 초기화",
  "services.cronRunsEmptyRecentTitle":
    "이 Cron Job은 지난 90일 동안 실행되지 않았습니다.",
  "services.cronRunsEmptyRecentBody":
    "수동으로 실행을 트리거하거나 다음 예약 실행을 기다리세요.",
  "services.cronRunsEmptyNeverTitle": "이 Cron Job은 아직 실행되지 않았습니다.",
  "services.cronRunsEmptyNeverBody":
    "첫 빌드가 완료되면 실행됩니다. 수동으로 실행을 트리거할 수도 있습니다.",
  "services.cronRunsCount_other": "실행 {count}건",
  "services.deleteOrSuspendTitle": "삭제 또는 일시 중지",
  "services.deleteConfirmPrompt":
    "확인하려면 아래에 다음을 입력하세요: {phrase}",
  "services.deleteCancel": "취소",
  "services.deleteServiceType": "{type} 삭제",
  "services.deleteConfirmResources":
    "{name}의 모든 리소스가 즉시 작동을 멈춥니다. 이 작업은 되돌릴 수 없습니다.",
  "services.deleteConfirmQuestion": "이 {type}을(를) 삭제하시겠습니까?",
  "services.deleteFailed":
    "서비스를 완전히 삭제하지 못했습니다. 다시 시도하시겠습니까?",
  "services.suspendServiceType": "{type} 일시 중지",
  "services.resumeServiceType": "{type} 재개",
  "services.suspendNotBilled":
    "일시 중지된 서비스에는 요금이 청구되지 않습니다.",
  "services.suspendConfirmBody": "{name}을(를) 일시 중지할지 확인하세요.",
  "services.suspendConfirmPrompt":
    "확인하려면 아래에 다음을 입력하세요: {phrase}",
  "services.toastSuspended": "{name} 서비스가 일시 중지되었습니다.",
  "services.toastSuspendError":
    "{name} 서비스를 일시 중지하는 중 오류가 발생했습니다. 다시 시도하세요.",
  "services.buildAndDeployTitle": "빌드 및 배포",
  "services.deleteSuccess": "{name} 삭제 완료",
  "services.newServiceButton": "새 서비스",
  "services.createTitle": "새 서비스",
  "services.createWebTitle": "새 Web Service",
  "services.createWebDescription":
    "Git 저장소 또는 Docker 이미지에서 Web Service를 배포합니다.",
  "services.createPrivateTitle": "새 Private Service",
  "services.createPrivateDescription":
    "Git 저장소 또는 Docker 이미지에서 Private Service를 배포합니다.",
  "services.createWorkerTitle": "새 Background Worker",
  "services.createWorkerDescription":
    "Git 저장소 또는 Docker 이미지에서 Background Worker를 배포합니다.",
  "services.createStaticTitle": "새 Static Site",
  "services.createStaticDescription":
    "Git 저장소에서 Static Site를 빌드하고 배포합니다.",
  "services.createCronTitle": "새 Cron Job",
  "services.createCronDescription": "반복 스케줄에 따라 명령을 실행합니다.",
  "services.createSourceTitle": "소스 코드",
  "services.createTabGitHub": "GitHub",
  "services.createTabPublicGit": "공개 Git URL",
  "services.createTabImage": "기존 이미지",
  "services.createRepoSearchShort": "검색…",
  "services.createRepoCurrent": "현재",
  "services.createRepoSearchPlaceholder": "저장소 검색…",
  "services.createRepoPrivateBadge": "비공개",
  "services.createRepoEmpty": "저장소를 찾을 수 없습니다.",
  "services.createRepoNoMatch": "검색과 일치하는 저장소가 없습니다.",
  "services.createRepoEmptyHint":
    "GitHub에서 bex가 저장소에 접근하도록 허용하거나 다른 계정을 연결하세요.",
  "services.createRepoLoadError": "저장소를 불러오지 못했습니다.",
  "services.createRepoListLabel": "저장소",
  "services.createRepoClearSearch": "검색 지우기",
  "services.sourceNoChangesDeploy": "배포할 변경 사항이 없습니다.",
  "services.sourceNoChangesConnect": "연결할 변경 사항이 없습니다.",
  "services.sourceSelectRepo": "저장소를 선택하세요.",
  "services.sourceSelectBuildSource": "빌드 소스를 선택하세요.",
  "services.sourceEnterRepoUrl": "저장소 URL을 입력하세요.",
  "services.sourceEnterImage": "이미지를 입력하세요.",
  "services.createRepoOpenCredentials": "자격 증명 열기",
  "services.sourcePending": "새 소스: {source}",
  "services.sourceBranchLocked": "저장소를 선택하면 사용할 수 있습니다.",
  "services.sourceNoBuildSources": "선택할 빌드 소스가 없습니다.",
  "services.sourceFixField": "계속하려면 위 필드를 완성하세요.",
  "services.createRepoNoMatchHint":
    "목록에 없나요? GitHub에서 bex에 접근 권한을 주거나 다른 계정을 연결하세요.",
  "services.sourceBranchLockedUrl": "저장소 URL을 입력하면 사용할 수 있습니다.",
  "services.createGitConnectPromptTitle": "GitHub 연결",
  "services.createGitConnectPromptBody":
    "GitHub 계정을 연결하면 비공개 또는 공개 저장소에서 배포할 수 있습니다.",
  "services.createPublicUrlLabel": "저장소 URL",
  "services.createPublicUrlPlaceholder": "https://github.com/you/your-repo",
  "services.createPublicUrlError":
    "https:// URL 또는 GitHub SSH URL(git@github.com:owner/repo.git)을 입력하세요.",
  "services.createPublicUrlFileError":
    "파일 페이지가 아닌 저장소 URL을 사용하세요.",
  "services.createImageLabel": "이미지 URL",
  "services.createImagePlaceholder": "docker.io/library/nginx:latest",
  "services.imageCheckFullName": "이미지의 전체 이름을 입력하세요.",
  "services.imageCheckGitRepository":
    "이미지 URL이 유효하지 않습니다. Git 리포지토리를 배포하려고 하셨나요?",
  "services.imageUrlDescription": "외부 이미지의 이미지 URL입니다.",
  "services.imageCheckHelper": "Docker 레지스트리의 이미지를 배포합니다",
  "services.imageCheckChecking": "이미지 확인 중",
  "services.imageCheckDoesNotExist":
    "공개 이미지를 찾을 수 없습니다. 비공개 이미지를 사용하는 것 같습니다. 자격 증명을 추가하거나 이미지 URL에 오류가 없는지 확인하세요.",
  "services.imageCheckDoesNotExistWithCredential":
    "입력한 이미지 URL과 레지스트리 자격 증명이 유효하지 않습니다.",
  "services.imageCheckInvalidUrl": "입력한 이미지 URL이 유효하지 않습니다.",
  "services.imageCheckInvalidCredential":
    "입력한 레지스트리 자격 증명이 유효하지 않습니다.",
  "services.imageCheckUnsupportedPlatform":
    "입력한 이미지 URL이 유효하지 않은 플랫폼의 이미지를 가리킵니다. 이미지는 linux/amd64 플랫폼용으로 빌드해야 합니다.",
  "services.imageCheckTooLarge":
    "이 Docker 이미지의 압축 크기가 허용 한도를 초과합니다.",
  "services.imageCheckError": "오류가 발생했습니다.",
  "services.imageCheckPublic":
    "자격 증명 없이 접근할 수 있는 공개 이미지입니다.",
  "services.imageCheckAuthorized":
    "선택한 자격 증명으로 이 이미지에 대한 접근 권한을 확인했습니다.",
  "services.createBlockedImageChecking": "이미지 확인 중…",
  "services.createBlockedImage":
    "이 이미지는 배포할 수 없습니다. 이미지 URL과 자격 증명을 확인하세요.",
  "services.sourceCheckingImage": "이미지 확인 중…",
  "services.createRegistryCredentialLabel": "레지스트리 자격 증명",
  "services.createRegistryCredentialPlaceholder": "레지스트리 자격 증명 선택",
  "services.createRegistryCredentialNone": "자격 증명 없음 — 공개 이미지",
  "services.createRegistryCredentialDescription":
    "이미지 또는 Dockerfile 베이스 이미지가 비공개인 경우 저장된 워크스페이스 자격 증명을 선택하세요.",
  "services.registryCredentialEmpty":
    "사용할 수 있는 저장된 레지스트리 자격 증명이 없습니다.",
  "services.registryCredentialListError":
    "레지스트리 자격 증명을 불러오지 못했습니다.",
  "services.registryCredentialManage": "레지스트리 자격 증명 관리",
  "services.registryCredentialAdd": "자격 증명 추가",
  "services.registryCredentialSave": "자격 증명 저장",
  "services.registryCredentialSaved":
    "레지스트리 자격 증명을 업데이트했습니다.",
  "services.registryCredentialCleared": "레지스트리 자격 증명을 해제했습니다.",
  "services.registryCredentialError":
    "레지스트리 자격 증명을 업데이트하지 못했습니다.",
  "services.headerRegistryCredential": "레지스트리 자격 증명:",
  "services.createSettingsTitle": "설정",
  "services.createFieldName": "이름",
  "services.createFieldNamePlaceholder": "my-service",
  "services.createFieldNameError":
    "줄 바꿈이나 제어 문자 없이 100자 이내의 이름을 입력하세요.",
  "services.createFieldNameResourceName": "리소스 이름: {name}",
  "services.createFieldNameTaken": "이미 사용 중인 이름입니다",
  "services.createFieldNameUseSuggestion": "{name} 사용",
  "services.createFieldNameChecking": "사용 가능 여부 확인 중…",
  "services.createFieldBranch": "브랜치",
  "services.createFieldBranchPlaceholder": "저장소 기본 브랜치",
  "services.createFieldRootDir": "루트 디렉터리",
  "services.createFieldRootDirPlaceholder": "예: backend",
  "services.createFieldRootDirHint":
    "빌드할 하위 디렉터리입니다. 비워 두면 저장소 루트를 사용합니다.",
  "services.createFieldRuntime": "런타임",
  "services.createFieldBuildCommand": "빌드 명령",
  "services.createFieldStartCommand": "시작 명령",
  "services.createFieldDockerfilePath": "Dockerfile 경로",
  "services.createFieldDockerfilePathPlaceholder": "Dockerfile",
  "services.createFieldDockerfilePathHint":
    "루트 디렉터리 기준 경로입니다. 비워 두면 Dockerfile을 사용합니다.",
  "services.createFieldDockerCommand": "Docker 명령",
  "services.createFieldDockerCommandPlaceholder": "Dockerfile의 CMD 사용",
  "services.imageCommandPlaceholder": "이미지의 기본 명령 사용",
  "services.createRuntimeNode": "Node",
  "services.createRuntimePython": "Python 3",
  "services.createRuntimeGo": "Go",
  "services.createRuntimeRuby": "Ruby",
  "services.createRuntimeRust": "Rust",
  "services.createRuntimeElixir": "Elixir",
  "services.createRuntimeDocker": "Docker",
  "services.createFieldPlan": "컴퓨팅 플랜",
  "services.createFieldAutoDeploy": "푸시 시 자동 배포",
  "services.createFieldAutoDeployHint":
    "이 브랜치에 푸시하면 자동으로 다시 배포합니다.",
  "services.createCancel": "취소",
  "services.createSubmit": "서비스 배포",
  "services.createSuccess": "{name} 배포 중…",
  "services.createError":
    "{name} 서비스를 생성하지 못했습니다. 다시 시도하세요.",
  "services.scaleSuccess_other": "인스턴스 {count}개로 확장하는 중…",
  "services.scaleError": "인스턴스 수를 업데이트하지 못했습니다.",
  "services.createTypePickerTitle": "서비스 유형",
  "services.createTypeWebDesc": "서비스를 공개 URL로 노출합니다",
  "services.createTypePrivateDesc":
    "플랫폼 네트워크 내부에서만 접근할 수 있습니다",
  "services.createTypeWorkerDesc":
    "포트나 URL 없이 백그라운드 작업을 처리합니다",
  "services.createTypeCronDesc": "반복 일정에 따라 명령을 실행합니다",
  "services.createTypeStaticDesc":
    "정적 사이트를 빌드하여 오브젝트 스토리지에서 제공합니다",
  "services.createFieldSchedule": "일정",
  "services.createFieldSchedulePlaceholder": "*/5 * * * *",
  "services.createFieldScheduleError":
    "올바른 5개 필드 cron 표현식을 입력하세요. 예: 0 0 * * *",
  "services.createFieldCommand": "명령",
  "services.createFieldCommandPlaceholder": "python script.py",
  "services.createFieldCommandHint": "주기적으로 실행할 명령입니다.",
  "services.createFieldPublishPath": "게시 디렉터리",
  "services.createFieldPublishPathPlaceholder": "예: dist",
  "services.createFieldPublishPathHint":
    "빌드된 사이트가 있는 폴더로, 루트 디렉터리 기준 경로입니다(예: dist, 루트 디렉터리 자체는 .).",
  "services.createFieldPublishPathRequired":
    "필수 항목입니다. 사이트 루트로 제공할 빌드 결과물 디렉터리를 루트 디렉터리 기준 경로로 입력하세요(예: dist, build, public, 또는 루트 디렉터리 자체를 뜻하는 . — 루트 디렉터리가 비어 있으면 저장소 루트).",
  "services.createNoPublicUrlNote": "이 서비스 유형에는 공개 URL이 없습니다.",
  "services.createFieldEnvVarsTitle": "환경 변수",
  "services.createFieldEnvVarsAdd": "변수 추가",
  "services.envRowKey": "변수 {n} 키",
  "services.envRowValue": "변수 {n} 값",
  "services.envRowGenerate": "변수 {n}의 값 생성",
  "services.envRowRemove": "변수 {n} 제거",
  "services.fileRowName": "시크릿 파일 {n}의 파일 이름",
  "services.fileRowContent": "시크릿 파일 {n} 내용",
  "services.fileRowRemove": "시크릿 파일 {n} 제거",
  "services.createFieldEnvVarsKey": "키",
  "services.createFieldEnvVarsValue": "값",
  "services.createFieldEnvVarsKeyPlaceholder": "KEY_NAME",
  "services.createFieldEnvVarsValuePlaceholder": "value",
  "services.createFieldSecretFilesTitle": "시크릿 파일",
  "services.createFieldSecretFilesAdd": "시크릿 파일 추가",
  "services.createFieldSecretFilesNamePlaceholder": "credentials.json",
  "services.createFieldSecretFilesContentPlaceholder":
    "시크릿 내용을 붙여넣으세요",
  "services.createFieldEnvironmentTitle": "프로젝트 및 환경",
  "services.createFieldProject": "프로젝트",
  "services.createFieldProjectNone": "프로젝트 없음",
  "services.createFieldEnvironment": "환경",
  "services.createFieldEnvironmentNone": "환경 없음",
  "services.createFieldEnvironmentHint":
    "환경을 선택하면 해당 환경의 상위 프로젝트에도 서비스가 추가됩니다.",
  "services.navEvents": "이벤트",
  "services.navDeploys": "배포",
  "services.navRuns": "실행",
  "services.navDisk": "디스크",
  "services.diskDescription":
    "SSD를 연결하면 배포 간에도 서비스의 파일 시스템 데이터가 유지됩니다. 디스크는 월 $0.175/GB가 청구됩니다.",
  "services.diskEmptyTitle": "연결된 디스크 없음",
  "services.diskEmptyBody":
    "디스크 마운트 경로 아래의 파일만 배포와 재시작 후에도 유지됩니다.",
  "services.diskPaidOnly":
    "디스크를 사용하려면 유료 컴퓨팅 플랜이 필요합니다. 디스크를 연결하려면 이 서비스의 요금제를 업그레이드하세요.",
  "services.diskPendingPaidDeploy":
    "이 서비스는 아직 Free 요금제로 실행 중입니다. 디스크를 추가하기 전에 저장된 컴퓨팅 요금제를 배포하세요.",
  "services.diskApplyingPaidDeploy":
    "이 서비스는 아직 Free 요금제로 실행 중입니다. 현재 배포가 끝나면 디스크를 추가할 수 있습니다.",
  "services.diskPendingFreeDeploy":
    "다음 배포에서 Free 요금제로 다운그레이드되도록 저장되었습니다. 디스크를 사용하려면 유료 컴퓨팅 플랜이 필요합니다.",
  "services.diskApplyingFreeDeploy":
    "현재 배포가 끝나면 Free 요금제로 다운그레이드됩니다. 디스크를 사용하려면 유료 컴퓨팅 플랜이 필요합니다.",
  "services.diskSingleInstanceOnly":
    "영구 디스크가 연결된 서비스는 단일 인스턴스만 실행할 수 있습니다. 디스크를 추가하기 전에 인스턴스를 1개로 줄이세요.",
  "services.diskAutoscalingUnsupported":
    "영구 디스크가 연결된 서비스에서는 자동 확장을 사용할 수 없습니다. 디스크를 추가하기 전에 자동 확장을 비활성화하세요.",
  "services.diskAddAction": "디스크 추가",
  "services.createDiskRemove": "디스크 제거",
  "services.createEnvGroupsDescription":
    "환경 그룹은 여러 서비스에서 함께 사용할 수 있는 환경 변수와 시크릿 파일의 모음입니다.",
  "services.createEnvGroupPlaceholder": "환경 그룹 선택…",
  "services.createEnvGroupRowLabel": "연결된 환경 그룹 {n}",
  "services.createEnvGroupAddLabel": "환경 그룹 연결",
  "services.diskLoadErrorTitle": "이 서비스의 디스크를 불러올 수 없습니다",
  "services.diskWarningsTitle": "다음 사항을 확인하세요.",
  "services.diskWarningZeroDowntime":
    "디스크를 연결하면 이 서비스의 무중단 배포가 비활성화됩니다.",
  "services.diskWarningSingleInstance":
    "디스크가 연결된 서비스는 여러 인스턴스로 확장할 수 없습니다.",
  "services.diskWarningOnePerService":
    "서비스당 최대 1개의 디스크만 연결할 수 있습니다.",
  "services.diskWarningMountPathOnly":
    "디스크 마운트 경로 아래의 파일만 유지됩니다.",
  "services.diskWarningNoSharing":
    "다른 서비스는 이 서비스의 디스크에 접근할 수 없습니다.",
  "services.diskMountPathLabel": "마운트 경로",
  "services.diskMountPathHint":
    "디스크의 절대 마운트 경로입니다. 이 경로 아래의 파일만 배포 간에 유지됩니다. 루트 디렉터리(/)는 사용할 수 없습니다.",
  "services.diskMountPathRequired": "마운트 경로를 입력하세요.",
  "services.diskMountPathAbsolute":
    "마운트 경로는 절대 경로(/로 시작)여야 합니다.",
  "services.diskMountPathTooLong": "마운트 경로는 최대 255자여야 합니다.",
  "services.diskMountPathNotRoot":
    "마운트 경로는 루트 디렉터리이거나 슬래시로 끝날 수 없습니다.",
  "services.diskMountPathReserved":
    "해당 경로는 플랫폼에서 예약되어 있습니다. 대신 그 하위 디렉터리를 마운트하세요.",
  "services.diskMountPathInvalidChars":
    "마운트 경로에는 콜론(:)이나 제어 문자를 포함할 수 없습니다.",
  "services.diskMountPathNotCanonical":
    "마운트 경로는 '//', '.', '..' 세그먼트가 없는 정규화된 경로여야 합니다.",
  "services.diskSizeLabel": "크기",
  "services.diskSizeHint":
    "나중에 크기를 늘릴 수는 있지만 줄일 수는 없습니다. 사용 사례에 맞는 가장 작은 값으로 시작하는 것을 권장합니다.",
  "services.diskSizeRange": "{min}~{max} 사이의 정수(GB)를 입력하세요.",
  "services.diskSizeAboveMax": "1TB보다 큰 크기는 {support}하세요.",
  "services.diskSizeChip": "{size} GB",
  "services.diskAddSuccess":
    "디스크를 연결했습니다. 서비스를 다시 배포하는 중입니다.",
  "services.diskGrowLabel": "크기 늘리기(GB)",
  "services.diskGrowAction": "크기 늘리기",
  "services.diskGrowHint":
    "크기를 늘려도 다운타임이 발생하지 않으며, 추가된 스토리지는 몇 초 안에 사용할 수 있습니다. 디스크는 절대 줄일 수 없습니다.",
  "services.diskResizeSuccess": "디스크 크기를 늘렸습니다.",
  "services.diskDeleteAction": "디스크 삭제",
  "services.diskDeleteTitle": "이 디스크를 삭제할까요?",
  "services.diskDeleteWarning":
    "디스크의 모든 데이터가 사라지고 서비스는 즉시 디스크에 접근할 수 없게 됩니다. 스냅샷도 함께 삭제됩니다. 이 작업은 되돌릴 수 없습니다.",
  "services.diskDeleteConfirm": "디스크 삭제",
  "services.diskDeleteSuccess": "디스크를 삭제했습니다.",
  "services.diskSnapshotsTitle": "스냅샷",
  "services.diskSnapshotsDescription":
    "디스크를 이전에 캡처한 상태로 복원합니다. bex는 24시간마다 각 디스크의 스냅샷을 한 번씩 생성하며, 스냅샷은 생성 후 7일간 사용할 수 있습니다. {dataLoss}",
  "services.diskSnapshotsDataLossWarning":
    "선택한 스냅샷 이후에 디스크에 발생한 모든 변경 사항은 손실됩니다!",
  "services.diskSnapshotsCadenceNotice":
    "디스크 스냅샷은 24시간마다 생성됩니다.",
  "services.diskSnapshotsNotConfiguredTitle": "스냅샷이 설정되지 않았습니다",
  "services.diskSnapshotsNotConfiguredBody":
    "이 bex 배포에는 디스크 스냅샷용 오브젝트 스토어가 구성되어 있지 않아 스냅샷이 생성되지 않습니다. 데이터에는 영향이 없습니다. 운영자에게 스냅샷 활성화를 요청하세요.",
  "services.diskSnapshotsEmptyTitle": "아직 스냅샷이 없습니다",
  "services.diskSnapshotsEmptyBody":
    "첫 스냅샷은 다음 야간 실행 때 생성됩니다.",
  "services.diskSnapshotsFailedTitle": "마지막 스냅샷 실패",
  "services.diskSnapshotsFailedReadBody":
    "디스크의 일부를 읽을 수 없어 스냅샷이 생성되지 않았으며 최근 변경 사항이 백업되지 않았습니다. 기존 스냅샷에는 영향이 없습니다. 다시 발생하면 {support}하세요.",
  "services.diskSnapshotsFailedUploadBody":
    "스냅샷을 스토리지에 저장하지 못해 최근 변경 사항이 백업되지 않았습니다. 기존 스냅샷에는 영향이 없으며 다음 야간 실행 때 다시 시도합니다.",
  "services.diskSnapshotsFailedConfigBody":
    "스냅샷 작업이 올바르게 시작되지 않아 최근 변경 사항이 백업되지 않았습니다. 기존 스냅샷에는 영향이 없습니다. {support}하세요.",
  "services.diskSnapshotsFailedOtherBody":
    "마지막 스냅샷 시도가 실패하여 최근 변경 사항이 백업되지 않았습니다. 기존 스냅샷에는 영향이 없습니다. 다시 발생하면 {support}하세요.",
  "services.diskSnapshotsOverdueTitle": "최근 스냅샷 없음",
  "services.diskSnapshotsOverdueBody":
    "{dueBy}까지 생성되어야 할 야간 스냅샷이 아직 생성되지 않아 이 디스크의 최근 변경 사항이 백업되지 않았습니다. 기존 스냅샷에는 영향이 없습니다. 계속되면 {support}하세요.",
  "services.diskSnapshotsNotRunningTitle": "스냅샷이 실행되지 않고 있습니다",
  "services.diskSnapshotsNotRunningBody":
    "bex가 이 디스크의 야간 스냅샷을 예약하지 못해 새 변경 사항이 백업되지 않고 있습니다. 기존 스냅샷에는 영향이 없습니다. {support}하세요.",
  "services.diskSnapshotsUnavailableTitle": "스냅샷을 사용할 수 없습니다",
  "services.diskRestoreDatabaseWarning":
    "디스크에서 실행 중인 데이터베이스를 복구하려고 디스크를 복원하지 마세요. 실행 중인 데이터베이스의 파일을 덮어쓰면 데이터베이스가 손상될 수 있습니다. 대신 해당 데이터베이스의 자체 백업 및 복원 기능을 사용하세요.",
  "services.diskRestoreAction": "복원",
  "services.diskRestoreTitle": "이 스냅샷을 복원할까요?",
  "services.diskRestoreWarning":
    "서비스가 중지되고, 디스크가 이 스냅샷으로 교체된 뒤 서비스가 다시 시작됩니다. {dataLoss} 이 작업은 되돌릴 수 없습니다.",
  "services.diskRestoreDataLossClause":
    "스냅샷 이후에 기록된 모든 데이터는 사라집니다.",
  "services.diskRestoreConfirm": "디스크 복원",
  "services.diskUnsupportedType":
    "영구 디스크는 마운트할 장기 실행 인스턴스가 필요하므로 Web Service, Private Service, Background Worker에서 사용할 수 있습니다.",
  "services.diskSudoPrompt": "계속하려면 다음을 입력하세요: {phrase}",
  "services.diskConfigTitle": "디스크 구성",
  "services.diskConfigDescription":
    "이 디스크의 마운트 경로와 크기를 구성합니다.",
  "services.diskSizeUnit": "GB",
  "services.diskEditAction": "편집",
  "services.diskDeleteCardTitle": "디스크 삭제",
  "services.diskDeleteCardDescription":
    "디스크가 이 서비스에서 분리되고 디스크의 모든 데이터가 영구적으로 삭제됩니다.",
  "services.diskRestoreStarted":
    "디스크를 복원하는 중입니다. 완료될 때까지 서비스가 중지됩니다.",
  "services.diskRestorePendingTitle": "스냅샷 복원 대기 중",
  "services.diskRestoreRunningTitle": "스냅샷 복원 진행 중",
  "services.diskRestoreActiveBody":
    "스냅샷을 복원하는 동안 서비스가 중지됩니다. 이 복원이 끝날 때까지 다른 복원을 시작할 수 없습니다.",
  "services.diskRestoreFailedTitle": "스냅샷 복원 실패",
  "services.diskRestoreFailedBody":
    "불완전한 데이터로부터 디스크를 보호하기 위해 서비스가 복제본 0개로 유지되고 있습니다. 아래에서 스냅샷 복원을 다시 시도하거나 디스크를 삭제하여 복구하세요.",
  "services.diskRestoreSucceededTitle": "스냅샷 복원 완료",
  "services.diskRestoreSucceededBody":
    "최근 스냅샷 복원이 {completedAt}에 완료되었습니다.",
  "services.diskRestoreSucceededBodyNoTime":
    "최근 스냅샷 복원이 완료되었습니다.",
  "services.navShell": "셸",
  "services.navCompute": "컴퓨팅",
  "services.eventsCount_other": "이벤트 {count}개",
  "services.eventsCountAtLeast_other": "이벤트 {count}개 이상",
  "services.eventsEmptyTitle": "아직 이벤트가 없습니다",
  "services.eventsEmpty": "배포 및 서비스 변경 내역이 여기에 표시됩니다.",
  "services.eventsErrorTitle": "이벤트를 표시할 수 없습니다",
  "services.eventsErrorDescription":
    "이 서비스의 이벤트를 불러오지 못했습니다.",
  "services.eventsRetry": "다시 시도",
  "services.eventsLoadOlder": "이전 이벤트 불러오기",
  "services.eventsLoadingOlder": "이전 이벤트를 불러오는 중…",
  "services.eventsHistoryEnd": "이 서비스의 기록 처음까지 모두 확인했습니다.",
  "services.eventsFilter": "이벤트 필터",
  "services.eventsFilterSelected": "이벤트 유형: {count}",
  "services.eventsFilterSearch": "이벤트 유형 검색",
  "services.eventsFilterShowAll": "모든 이벤트 표시",
  "services.eventsShownOf": "{total}개 중 {shown}개 표시",
  "services.eventsFilterAll": "모든 이벤트",
  "services.eventsFilterNoMatches": "검색과 일치하는 이벤트 유형이 없습니다.",
  "services.eventsFilterEmptyTitle": "일치하는 이벤트 없음",
  "services.eventsFilterEmpty":
    "이벤트 유형을 더 선택하거나 이전 기록을 불러오세요.",
  "services.eventsFilterNoneTitle": "선택된 이벤트 유형이 없습니다",
  "services.eventsFilterNone": "이벤트를 보려면 유형을 하나 이상 선택하세요.",
  "services.eventsFilterGroup.deploy": "배포",
  "services.eventsFilterGroup.serviceStatus": "서비스 상태",
  "services.eventsFilterGroup.scaling": "확장",
  "services.eventsFilterGroup.maintenanceMode": "유지 보수 모드",
  "services.eventsFilterGroup.edgeCache": "엣지 캐시",
  "services.eventsFilterGroup.configuration": "구성",
  "services.eventsFilterGroup.other": "기타",
  "services.eventsActor": "{actor}님",
  "services.eventsActorYou": "내가 실행",
  "services.eventsDeployReference": "배포 {id}",
  "services.eventsTriggerRollback": "롤백",
  "services.eventsTriggerApi": "{client}(으)로 트리거됨",
  "services.eventsTriggerApiBy": "{user}님이 {client}(으)로 트리거",
  "services.eventsTriggerApiByYou": "내가 {client}(으)로 트리거",
  "services.eventsTriggerManual": "대시보드에서 수동으로 트리거됨",
  "services.eventsTriggerManualByYou": "내가 대시보드에서 수동으로 트리거",
  "services.eventsTriggerManualBy": "{user}님이 대시보드에서 수동으로 트리거",
  "services.eventsTriggerEnvUpdated": "환경 업데이트됨",
  "services.eventsTriggerEnvUpdatedByYou": "내가 환경을 업데이트",
  "services.eventsTriggerEnvUpdatedBy": "{user}님이 환경을 업데이트",
  "services.eventsTriggerProperty": "{property} 업데이트됨",
  "services.eventsTriggerPropertyByYou": "내가 {property} 항목을 업데이트",
  "services.eventsTriggerPropertyBy": "{user}님이 {property} 항목을 업데이트",
  "services.eventsTriggerRollbackTo": "{target}(으)로 롤백",
  "services.eventsTriggerRollbackToByYou": "내가 {target}(으)로 롤백",
  "services.eventsTriggerRollbackToBy": "{user}님이 {target}(으)로 롤백",
  "services.eventsTriggerNewCommit": "새 커밋 자동 배포",
  "services.eventsTriggerNewBuild": "새 빌드 자동 배포",
  "services.eventsTriggerDeployHook": "Deploy Hook으로 트리거됨",
  "services.eventsTriggerClearCache": "빌드 캐시 삭제됨",
  "services.eventsTriggerDeployedByRender":
    "플랫폼은 다운타임 없이 정기 유지보수를 수행합니다.",
  "services.eventsTypeFirstDeployStarted": "첫 배포 시작됨",
  "services.eventsTypeFirstBuildStarted": "첫 빌드 시작됨",
  "services.eventsTypeFirstBuildBlocked": "첫 빌드 차단됨",
  "services.eventsTypeDeployStarted": "배포 시작됨",
  "services.eventsTypeDeployFinished": "배포 종료됨",
  "services.eventsTypeZeroDowntimeRedeployStarted": "무중단 재배포 시작됨",
  "services.eventsTypeZeroDowntimeRedeployEnded": "무중단 재배포 종료됨",
  "services.eventsRedeployTrigger.node_replacement": "노드 교체됨",
  "services.eventsRedeployTrigger.node_consolidation":
    "오토스케일링으로 노드 제거됨",
  "services.eventsTypePipelineMinutesExhausted": "파이프라인 시간 소진",
  "services.eventsTypeEdgeCacheEnabled": "엣지 캐시 활성화됨",
  "services.eventsTypeEdgeCacheDisabled": "엣지 캐시 비활성화됨",
  "services.eventsTypeEdgeCachePurged": "엣지 캐시 삭제됨",
  "services.eventsTypeImagePullFailed": "이미지 가져오기 실패",
  "services.eventsTypeArtifactFetchFailed": "아티팩트 가져오기 실패",
  "services.eventsTypeArtifactSourceChanged": "빌드 소스 변경됨",
  "services.eventsArtifactSourceChanged": "빌드 소스 {from} → {to}",
  "services.eventsArtifactSourceLinked": "빌드 소스 {to}에 연결됨",
  "services.eventsArtifactSourceUnlinked": "빌드 소스 {from} 연결 해제됨",
  "services.eventsBuildReference": "빌드 {id}",
  "services.eventsTypeSuspended": "일시 중지됨",
  "services.eventsTypeResumed": "재개됨",
  "services.eventsTypeRestarted": "서버 다시 시작됨",
  "services.eventsTypeInstanceFailed": "인스턴스 실패",
  "services.eventsTypeDiskUsageHigh": "디스크 사용량 높음",
  "services.eventsTypeDiskUsageRecovered": "디스크 사용량 정상화",
  "services.eventsDiskUsage":
    "디스크 {disk}, {mountPath}: {usage}% 사용 중(임계값 {threshold}%)",
  "services.eventsTypeHardwareFailure": "하드웨어 장애",
  "services.eventsTypeServiceSuspended": "서비스 일시 중지됨",
  "services.eventsTypeServiceResumed": "서비스 재개됨",
  "services.eventsTypeServiceHibernated": "서비스가 절전 상태가 됨",
  "services.eventsTypeServiceWoken": "서비스가 절전에서 깨어남",
  "services.eventsTypeServiceRecovered": "서비스 복구됨",
  "services.eventsTypePlanChanged": "인스턴스 유형 변경됨",
  "services.eventsTypeInstanceCountChanged": "인스턴스 수 변경됨",
  "services.eventsTypeAutoscalingChanged": "자동 확장 구성 변경됨",
  "services.eventsTypeAutoscalingStarted": "자동 확장 시작됨",
  "services.eventsTypeAutoscalingEnded": "자동 확장 종료됨",
  "services.eventsTypeBranchChanged": "브랜치 변경됨",
  "services.eventsTypeCommitIgnored": "커밋 무시됨",
  "services.eventsTypeJobStarted": "작업 시작됨",
  "services.eventsTypeJobCanceled": "작업 취소됨",
  "services.eventsTypeJobRunEnded": "작업 종료됨",
  "services.eventsTypeBuildStarted": "빌드 시작됨",
  "services.eventsTypeBuildEnded": "빌드 종료됨",
  "services.eventsTypePreDeployStarted": "사전 배포 시작됨",
  "services.eventsTypePreDeployEnded": "사전 배포 종료됨",
  "services.eventsTypeInitialDeployHookStarted": "초기 배포 훅 시작됨",
  "services.eventsTypeInitialDeployHookEnded": "초기 배포 훅 종료됨",
  "services.eventsTypeBranchDeleted": "브랜치 삭제됨",
  "services.eventsTypeMaintenanceModeChanged": "유지 보수 모드 구성 변경됨",
  "services.eventsTypeMaintenanceModeUriUpdated":
    "유지 보수 모드 URI 업데이트됨",
  "services.eventsInstanceReference": "인스턴스 {id}",
  "services.eventsReplicaChange": "인스턴스 {from} → {to}",
  "services.eventsAutoscalingChange": "자동 확장 {from} → {to}",
  "services.eventsAutoscalingOff": "끔",
  "services.eventsAutoscalingRange": "인스턴스 {min}–{max}개",
  "services.eventsAutoscalingRangeCPU": "인스턴스 {min}–{max}개, CPU {cpu}%",
  "services.eventsAutoscalingRangeMemory":
    "인스턴스 {min}–{max}개, 메모리 {memory}%",
  "services.eventsAutoscalingRangeCPUMemory":
    "인스턴스 {min}–{max}개, CPU {cpu}%, 메모리 {memory}%",
  "services.eventsPlanChange": "컴퓨팅 플랜 {from} → {to}",
  "services.eventsBranchChange": "브랜치 {from} → {to}",
  "services.eventsAutoDeployDisabledReason.setting_change": "설정에서 꺼짐",
  "services.eventsAutoDeployDisabledReason.rollback":
    "롤백으로 꺼졌습니다. 이후 푸시가 이를 대체하지 않습니다",
  "services.eventsAutoDeployDisabledReason.manual_deploy":
    "특정 커밋 배포로 꺼졌습니다. 이후 푸시가 이를 대체하지 않습니다",
  "services.eventsBranchDeleted": "브랜치 {branch} 삭제됨 — 자동 배포 비활성화",
  "services.eventsStatus.succeeded": "성공",
  "services.eventsStatus.failed": "실패",
  "services.eventsStatus.canceled": "취소됨",
  "services.eventsReason.superseded": "더 최신 배포가 이 배포를 대체했습니다.",
  "services.eventsReason.image_pull_backoff":
    "런타임이 구성된 이미지를 가져오지 못했습니다.",
  "services.eventsReason.readiness_failed":
    "실행 중인 인스턴스가 헬스 체크에 실패했습니다.",
  "services.eventsReason.root_directory":
    "서비스의 루트 디렉터리와 일치하는 변경 파일이 없습니다.",
  "services.eventsReason.build_filter":
    "변경된 파일이 서비스의 빌드 필터를 통과하지 못했습니다.",
  "services.eventsReason.skip_phrase":
    "커밋 메시지에서 이 배포를 건너뛰도록 요청했습니다.",
  "services.eventsReason.non_zero_exit":
    "실행이 상태 코드 {exitCode}(으)로 종료되었습니다.",
  "services.eventsReason.oom_killed":
    "실행 중 메모리가 부족하여 중지되었습니다.",
  "services.eventsReason.instance.non_zero_exit":
    "인스턴스의 프로세스가 상태 코드 {exitCode}(으)로 종료되어 다시 시작되었습니다.",
  "services.eventsReason.instance.oom_killed":
    "인스턴스의 메모리({memory} 제한)가 부족하여 다시 시작되었습니다.",
  "services.eventsReason.instance.readiness_failed_result":
    "실행 중인 인스턴스가 헬스 체크에 실패했습니다: {result}.",
  "services.eventsReason.instance.oom_killed_no_limit":
    "인스턴스의 메모리가 부족하여 다시 시작되었습니다.",
  "services.eventsReason.build.oom_killed":
    "빌드의 메모리가 부족했습니다({memory} 한도).",
  "services.eventsReason.build.oom_killed_no_limit":
    "빌드의 메모리가 부족했습니다.",
  "services.eventsReason.instance.evicted":
    "인스턴스가 축출되어 교체되었습니다.",
  "services.eventsReason.instance.evicted_reason":
    "인스턴스가 축출되어 교체되었습니다. {result}",
  "services.eventsReason.early_exit":
    "인스턴스의 프로세스가 종료되어 다시 시작되었습니다. 서비스는 계속 실행 중이어야 합니다.",
  "services.eventsReason.disk_restore_failed":
    "스냅샷에서 디스크를 복원하지 못해 서비스가 중지되었습니다.",
  "services.eventsReason.health_check_restart":
    "인스턴스가 헬스 체크에 계속 실패하여 다시 시작되었습니다.",
  "services.eventsReason.instance.health_check_restart_result":
    "인스턴스가 헬스 체크에 계속 실패하여 다시 시작되었습니다. 마지막 결과: {result}.",
  "services.eventsReason.instance.health_check_restart_137":
    "종료 코드 137 (SIGKILL): 반복된 헬스 체크 실패로 다시 시작될 때 인스턴스가 정상적으로 종료되지 않았습니다.",
  "services.eventsReason.instance.health_check_restart_exit":
    "다시 시작될 때 프로세스가 상태 {exitCode}(으)로 종료되었습니다.",
  "services.eventsReason.evicted":
    "실행이 완료되기 전에 노드에서 축출되었습니다.",
  "services.eventsReason.timed_out":
    "실행이 12시간 제한에 도달하여 중지되었습니다.",
  "services.eventsReason.retries_exhausted": "모든 재시도에 실패했습니다.",
  "services.eventsReason.job.non_zero_exit":
    "작업이 상태 코드 {exitCode}(으)로 종료되었습니다.",
  "services.eventsReason.job.oom_killed":
    "작업의 메모리({memory} 제한)가 부족하여 중지되었습니다.",
  "services.eventsReason.job.oom_killed_no_limit":
    "작업의 메모리가 부족하여 중지되었습니다.",
  "services.eventsReason.job.evicted":
    "작업이 완료되기 전에 노드에서 축출되었습니다.",
  "services.eventsReason.job.evicted_reason":
    "작업이 완료되기 전에 노드에서 축출되었습니다. {result}",
  "services.eventsReason.job.timed_out":
    "작업이 30일 제한에 도달하여 중지되었습니다.",
  "services.eventsTypeCronRunStarted": "Cron 실행 시작됨",
  "services.eventsTypeCronRunFinished": "Cron 실행 완료됨",
  "services.eventsTypeEnvVarsChanged": "환경 변수 변경됨",
  "services.eventsTypeEnvironmentChanged": "환경 구성 변경됨",
  "services.eventsTypeServiceMoved": "서비스 이동됨",
  "services.eventsProjectChange": "프로젝트 {from} → {to}",
  "services.eventsEnvironmentChange": "환경 {from} → {to}",
  "services.eventsPlacementNone": "없음",
  "services.eventsTypeEnvGroupLinked": "환경 그룹 연결됨",
  "services.eventsTypeEnvGroupUnlinked": "환경 그룹 연결 해제됨",
  "services.eventsEnvGroupLinkedNamed": "환경 그룹 {name} 연결됨",
  "services.eventsEnvGroupUnlinkedNamed": "환경 그룹 {name} 연결 해제됨",
  "services.eventsCustomDomainAddedNamed": "사용자 지정 도메인 {name} 추가됨",
  "services.eventsCustomDomainRemovedNamed": "사용자 지정 도메인 {name} 제거됨",
  "services.eventsCustomDomainVerifiedNamed":
    "사용자 지정 도메인 {name} 확인됨",
  "services.eventsDisplayNameChange": "이름 {from} → {to}",
  "services.eventsTypeAutoDeployChanged": "자동 배포 업데이트됨",
  "services.eventsTypeIdleTimeoutChanged": "유휴 시간 제한 업데이트됨",
  "services.eventsTypeDisplayNameChanged": "표시 이름 변경됨",
  "services.eventsTypeCustomDomainAdded": "사용자 지정 도메인 추가됨",
  "services.eventsTypeCustomDomainRemoved": "사용자 지정 도메인 제거됨",
  "services.eventsTypeCustomDomainVerified": "사용자 지정 도메인 확인됨",
  "services.eventsTypeDiskCreated": "디스크 생성됨",
  "services.eventsTypeDiskUpdated": "디스크 업데이트됨",
  "services.eventsTypeDiskDeleted": "디스크 삭제됨",
  "services.eventsTypeDiskSnapshotRestored": "디스크 스냅샷 복원됨",
  "services.eventsTypeNotificationsChanged": "실패 알림 업데이트됨",
  "services.eventsTypeSubdomainPolicyChanged": "플랫폼 서브도메인 업데이트됨",
  "services.eventsTypeStaticSiteChanged": "Static Site 설정 변경됨",
  "services.eventsFilterType.autoDeployEnabled": "자동 배포 활성화됨",
  "services.eventsFilterType.autoDeployDisabled": "자동 배포 비활성화됨",
  "services.eventsFilterType.autoDeployChanged": "자동 배포 업데이트됨(레거시)",
  "services.eventsFilterType.publishPathChanged": "게시 디렉터리 변경됨",
  "services.eventsFilterType.routesChanged": "리디렉션 및 리라이트 변경됨",
  "services.eventsFilterType.headersChanged": "헤더 변경됨",
  "services.eventsFilterType.rootDirectoryChanged": "루트 디렉터리 변경됨",
  "services.eventsFilterType.dockerfilePathChanged": "Dockerfile 경로 변경됨",
  "services.eventsFilterType.dockerContextChanged":
    "Docker 빌드 컨텍스트 변경됨",
  "services.eventsFilterType.buildFilterChanged": "빌드 필터 변경됨",
  "services.eventsFilterType.commandsChanged": "명령 변경됨",
  "services.eventsFilterType.sourceChanged": "소스 변경됨",
  "services.eventsFilterType.preDeployCommandChanged": "사전 배포 명령 변경됨",
  "services.eventsFilterType.maxShutdownDelayChanged":
    "최대 종료 지연 시간 변경됨",
  "services.eventsFilterType.deployHookRegenerated": "Deploy Hook 재생성됨",
  "services.eventsTypeBuildSettingsChanged": "빌드 및 배포 설정 변경됨",
  "services.eventsTypePortChanged": "포트 변경됨",
  "services.eventsTypeServiceChanged": "서비스 설정 변경됨",
  "services.eventsManualDeploy": "수동 배포",
  "services.deployMenuLatestCommit": "최신 커밋 배포",
  "services.deployMenuClearCache": "빌드 캐시 삭제 후 배포",
  "services.deployMenuRestart": "서비스 다시 시작",
  "services.deployMenuSpecificCommit": "특정 커밋 배포",
  "services.deployCommitTitle": "특정 커밋 배포",
  "services.deployCommitBody":
    "어느 브랜치든 지정한 커밋으로 서비스를 배포합니다.",
  "services.deployCommitLabel": "커밋 SHA",
  "services.deployCommitInvalid":
    "커밋 SHA를 입력하세요. 7~40자의 16진수 문자여야 합니다.",
  "services.deployCommitConfirm": "커밋 배포",
  "services.deployCommitAutoDeployWarning":
    "실수로 배포되지 않도록 이 서비스의 {autoDeploy}가 비활성화됩니다.",
  "services.deployCommitAutoDeploy": "자동 배포",
  "services.deployCommitSearchPlaceholder": "커밋 SHA 입력...",
  "services.deployCommitListLabel": "커밋 선택",
  "services.deployCommitColumnCommit": "커밋",
  "services.deployCommitColumnMessage": "메시지",
  "services.deployCommitLoadError": "최신 커밋을 불러오지 못했습니다.",
  "services.deployCommitEmpty": "{branch}에 아직 커밋이 없습니다.",
  "services.deployCommitLookupError": "{ref}을(를) 조회하지 못했습니다.",
  "services.deployCommitNoMatch": "{ref}과(와) 일치하는 커밋이 없습니다.",
  "services.deployCommitNotACommit":
    "이 링크는 커밋이 아닙니다. 커밋 URL을 붙여 넣으세요.",
  "services.deployCommitNoRecentMatch":
    "{branch}의 최근 커밋 중 “{text}”과(와) 일치하는 커밋이 없습니다. 이전 커밋을 찾으려면 SHA로 검색하세요.",
  "services.deployCommitLookingUp": "{ref} 조회 중",
  "services.deployCommitMatches_other": "일치하는 커밋 {count}개",
  "services.deployCommitRetry": "다시 시도",
  "services.deployCommitResetSearch": "검색 초기화",
  "services.restartServiceSuccess":
    "실행 중인 릴리스에서 다시 시작을 시작했습니다.",
  "services.restartServiceError": "서비스를 다시 시작하지 못했습니다.",
  "services.eventsCancelDeploy": "취소",
  "services.eventsCancelConfirmTitle": "이 배포를 취소할까요?",
  "services.eventsCancelConfirmBody":
    "진행 중인 배포가 중지됩니다. 이전 배포가 성공했다면 그 배포가 계속 라이브 상태로 유지되고, 그렇지 않다면 제공되는 서비스가 없게 됩니다. 저장한 변경 사항은 그대로 유지되며 다음 배포에 반영됩니다.",
  "services.eventsCancelConfirmBodyFirstDeploy":
    "진행 중인 배포가 중지됩니다. 이 서비스의 첫 배포이므로 아직 라이브 버전이 없습니다. 취소하면 제공되는 서비스가 없게 됩니다.",
  "services.eventsRollback": "롤백",
  "services.eventsRollbackAria": "{target}(으)로 롤백",
  "services.eventsCancelDeployAria": "배포 {target} 취소",
  "services.eventsDebug": "디버그",
  "services.eventsDebugAria": "인스턴스 {instance} 디버그",
  "services.eventsDebugSsh": "SSH",
  "services.eventsConfirmProceed": "계속",
  "services.eventsConfirmCancel": "돌아가기",
  "services.triggerDeploySuccess": "배포를 시작했습니다.",
  "services.triggerDeployError": "배포를 시작하지 못했습니다.",
  "services.repoEmptyNoticeService":
    "저장소가 비어 있어 서비스가 배포되지 않았습니다. 커밋한 후 다시 시도하세요.",
  "services.repoEmptyNoticeCron":
    "저장소가 비어 있어 크론 잡이 실행되지 않았습니다. 커밋한 후 다시 시도하세요.",
  "services.deployRepoEmptyError":
    "Git 저장소가 비어 있어 서비스를 배포할 수 없습니다. 커밋한 후 다시 시도하세요.",
  "services.cancelDeploySuccess": "배포를 취소했습니다.",
  "services.cancelDeployError": "배포를 취소하지 못했습니다.",
  "services.rollbackSuccess": "롤백을 시작했습니다.",
  "services.rollbackError": "롤백하지 못했습니다.",
  "services.eventsStatusLive": "라이브",
  "services.eventsStatusInProgress": "진행 중",
  "services.eventsStatusFailed": "실패",
  "services.eventsStatusCanceled": "취소됨",
  "services.eventsPreDeployRunning": "사전 배포 명령 실행 중",
  "services.eventsPreDeploySucceeded": "사전 배포 명령 성공",
  "services.eventsPreDeployCanceled": "사전 배포 명령 취소됨",
  "services.eventsPreDeployFailed": "사전 배포 명령 실패",
  "services.eventsRolledBackFrom": "{target}에서 롤백됨",
  "services.capLimitTitle": "서비스 한도에 도달했습니다",
  "services.capLimitUpgrade": "요금제 업그레이드",
  "services.freeInstanceHoursExhausted":
    "이번 달 무료 인스턴스 사용 한도에 도달했습니다. 계속하려면 유료 컴퓨팅 플랜을 선택하세요.",
  "services.networkingTitle": "네트워킹",
  "services.networkingDescription":
    "인바운드 HTTP 트래픽을 다음 소스 CIDR로 제한합니다.",
  "services.networkingScalePlanOnly":
    "Web Service와 Static Site의 인바운드 IP 규칙은 Scale 요금제 이상에서 사용할 수 있습니다. 이미 설정된 규칙은 계속 적용되며 모두 허용 규칙으로 바꿀 수 있습니다.",
  "services.networkingClearAll": "모든 트래픽 허용",
  "services.networkingHint":
    "CIDR 블록(예: 203.0.113.0/24)을 입력하고 추가를 누르세요. 규칙이 없으면 모든 인바운드 트래픽이 차단되며, 규칙 0.0.0.0/0은 모든 소스 IP를 허용합니다.",
  "services.networkingOpen": "모든 소스 IP에 열려 있음",
  "services.networkingBlocked":
    "규칙 없음: 이 서비스로 들어오는 모든 인바운드 트래픽이 차단됩니다. 모든 소스 IP를 허용하려면 0.0.0.0/0을 추가하세요.",
  "services.networkingAdd": "허용 목록 항목 추가",
  "services.networkingEntryDescription": "설명(선택 사항)",
  "services.networkingCIDR": "새 CIDR 블록",
  "services.networkingCIDRRule": "규칙 {number}의 CIDR 블록",
  "services.networkingDescriptionLabel": "새 규칙 설명",
  "services.networkingDescriptionRule": "규칙 {number}의 설명",
  "services.networkingInvalid": "올바른 IPv4 또는 IPv6 CIDR 블록을 입력하세요.",
  "services.networkingSave": "허용 목록 저장",
  "services.networkingRemove": "{cidr} 제거",
  "services.networkingMoveUp": "{cidr} 위로 이동",
  "services.networkingMoveDown": "{cidr} 아래로 이동",
  "services.networkingSaved": "IP 허용 목록을 업데이트했습니다",
  "services.networkingError":
    "IP 허용 목록을 업데이트하지 못했습니다. 다시 시도하세요.",
  "services.outboundIpsTitle": "아웃바운드 IP 주소",
  "services.outboundIpsLead":
    "서비스에서 공용 인터넷으로 보내는 네트워크 요청은 다음 {link} 중 하나에서 나갑니다.",
  "services.outboundIpsLeadLink": "IP 주소 또는 범위",
  "services.outboundIpsDescription":
    "이 서비스의 공유 송신 주소입니다. 테넌트 풀 노드의 현재 공개 IP이며, 오토스케일러가 노드를 추가하거나 제거하면 바뀔 수 있습니다.",
  "services.outboundIpsCopy": "아웃바운드 IP 주소 복사",
  "services.outboundIpsCopied": "복사됨",
  "services.outboundIpsCopyError": "복사할 수 없습니다",
  "services.environmentPageDescription":
    "이 서비스가 실행 중에 읽는 모든 값입니다. 값은 직접 표시하기 전까지 가려집니다.",
  "services.environmentPageDescriptionStatic":
    "이 사이트의 빌드가 읽는 모든 값입니다. 값은 직접 표시하기 전까지 가려집니다.",
  "services.environmentEdit": "편집",
  "services.environmentMaskedValue": "가려진 시크릿 값",
  "services.environmentUnchangedMasked": "변경 없음(가려짐)",
  "services.environmentDuplicateKey": '중복된 키 "{key}"는 허용되지 않습니다.',
  "services.environmentNameRequired": "필수 항목",
  "services.environmentValueRequired": "이 새 변수의 값을 입력하세요.",
  "services.environmentValueNul": "값에 NUL 바이트를 포함할 수 없습니다",
  "services.environmentValueWhitespace": "값은 공백만으로 구성할 수 없습니다",
  "services.environmentValueTooLarge":
    "KEY=value 항목은 최대 131,071바이트까지 가능합니다. 그보다 크면 프로세스를 시작할 수 없습니다. 큰 페이로드에는 시크릿 파일을 사용하세요.",
  "services.environmentPortInvalid":
    "PORT는 1에서 65535 사이의 정수여야 하며, 플랫폼이 예약한 18012, 18013, 19099는 사용할 수 없습니다.",
  "services.environmentLimit":
    "환경 변수는 서비스 또는 그룹당 최대 500개, 총 512 KiB로 제한됩니다.",
  "services.environmentStagedDelete": "제거 예정",
  "services.environmentUndo": "실행 취소",
  "services.environmentUnsavedTitle": "저장되지 않은 변경 사항",
  "services.environmentRestoredTitle": "저장되지 않은 변경 사항을 복원했습니다",
  "services.environmentRestoredBody":
    "저장하지 않은 환경 편집 내용을 복원했습니다. 내용을 검토한 뒤 저장하거나 취소하세요.",
  "services.environmentRestoredDiscard": "복원된 변경 사항 취소",
  "services.environmentUnsavedVariables_other": "변수 {count}개 변경됨",
  "services.environmentUnsavedFiles_other": "파일 {count}개 변경됨",
  "services.environmentSaveOptions": "환경 저장 옵션",
  "services.environmentSaveOnly": "저장만 하기",
  "services.environmentSaveDeploy": "저장 후 배포",
  "services.environmentSaveRebuild": "저장, 다시 빌드 후 배포",
  "services.environmentSave": "저장",
  "services.environmentSaveBuild": "저장 후 다시 빌드",
  "services.environmentSaveRebuildApply": "저장, 다시 빌드 후 다음 실행에 적용",
  "services.environmentSaveApply": "저장 후 다음 실행에 적용",
  "services.envVarsUpdatedService": "이 서비스의 환경 변수를 업데이트했습니다.",
  "services.envVarsUpdatedWebService":
    "이 Web Service의 환경 변수를 업데이트했습니다.",
  "services.envVarsUpdatedPrivateService":
    "이 Private Service의 환경 변수를 업데이트했습니다.",
  "services.envVarsUpdatedBackgroundWorker":
    "이 Background Worker의 환경 변수를 업데이트했습니다.",
  "services.envVarsUpdatedCronJob":
    "이 Cron Job의 환경 변수를 업데이트했습니다.",
  "services.envVarsUpdatedStaticSite":
    "이 Static Site의 환경 변수를 업데이트했습니다.",
  "services.envVarsUpdatedBuildSource":
    "이 빌드 소스의 환경 변수를 업데이트했습니다.",
  "services.envVarsUpdatedEnvGroup":
    "이 환경 그룹의 환경 변수를 업데이트했습니다.",
  "services.secretFilesUpdatedService":
    "이 서비스의 시크릿 파일을 업데이트했습니다.",
  "services.secretFilesUpdatedWebService":
    "이 Web Service의 시크릿 파일을 업데이트했습니다.",
  "services.secretFilesUpdatedPrivateService":
    "이 Private Service의 시크릿 파일을 업데이트했습니다.",
  "services.secretFilesUpdatedBackgroundWorker":
    "이 Background Worker의 시크릿 파일을 업데이트했습니다.",
  "services.secretFilesUpdatedCronJob":
    "이 Cron Job의 시크릿 파일을 업데이트했습니다.",
  "services.secretFilesUpdatedStaticSite":
    "이 Static Site의 시크릿 파일을 업데이트했습니다.",
  "services.secretFilesUpdatedBuildSource":
    "이 빌드 소스의 시크릿 파일을 업데이트했습니다.",
  "services.secretFilesUpdatedEnvGroup":
    "이 환경 그룹의 시크릿 파일을 업데이트했습니다.",
  "services.environmentSavedRefreshFailed":
    "환경을 저장했지만 이 페이지를 새로 고치지 못했습니다. 페이지를 다시 불러와 최신 값과 배포 상태를 확인하세요.",
  "services.envVarsSaveError":
    "환경 변수를 저장하지 못했습니다. 초안은 그대로 남아 있습니다.",
  "services.secretFilesSaveError":
    "시크릿 파일을 저장하지 못했습니다. 초안은 그대로 남아 있습니다.",
  "services.environmentDraftStale":
    "초안을 작성한 이후 이 환경 그룹이 변경되었을 수 있어 초안을 저장하지 않았습니다. 필요한 내용을 복사하고 초안을 취소한 뒤, 다시 편집하여 최신 버전에서 시작하세요.",
  "services.environmentDiscardTitle": "환경 변경 사항을 취소할까요?",
  "services.environmentDiscardBody":
    "이 변경 사항은 저장되지 않았으며 페이지를 떠나면 사라집니다.",
  "services.environmentKeepEditing": "계속 편집",
  "services.environmentDiscard": "취소하고 나가기",
  "services.envReveal": "표시",
  "services.envRevealOne": "{name} 표시",
  "services.envHideOne": "{name} 숨기기",
  "services.envHide": "숨기기",
  "services.envCopy": "환경 변수 복사",
  "services.envDownload": ".env 다운로드",
  "services.envCreateEnvGroup": "환경 그룹 만들기",
  "services.envCopySuccess": "환경을 복사했습니다",
  "services.envCopyOne": "{name} 복사",
  "services.envCopyOneSuccess": "{name} 복사됨",
  "services.envCopyOneError": "클립보드에 복사하지 못했습니다",
  "services.envGenerateOne": "{name} 생성",
  "services.envAddVariable": "변수 추가",
  "services.envAddGenerated": "생성된 시크릿",
  "services.envImport": ".env에서 가져오기",
  "services.envAddDatastoreUrl": "데이터 저장소 URL",
  "services.envDatastoreBack": "뒤로",
  "services.envDatastoreSelect": "데이터 저장소 선택",
  "services.envDatastoreSearchLabel": "데이터 저장소 검색",
  "services.envDatastoreSearchPlaceholder": "검색",
  "services.envDatastoreSearching": "데이터 저장소를 검색하는 중...",
  "services.envDatastoreSameDataCenter": "같은 데이터 센터(내부 URL)",
  "services.envDatastoreOtherDataCenter": "다른 데이터 센터(외부 URL)",
  "services.envDatastoreNoResults": "“{query}”에 대한 결과가 없습니다",
  "services.envDatastoreMightBe": "데이터 저장소가 다음 상태일 수 있습니다:",
  "services.envDatastoreSuspended": "일시 중지됨",
  "services.envDatastoreRestricted":
    "{isolated} 및/또는 {protected} 환경에 있음",
  "services.envDatastoreIsolated": "격리된",
  "services.envDatastoreProtected": "보호된",
  "services.envDatastoreUngrouped": "그룹 없는 서비스",
  "services.envDatastoreUrlError":
    "이 데이터 저장소의 URL을 읽을 수 없어 변수를 값 없이 추가했습니다.",
  "services.envExternalUrlWarning":
    "이 변수는 외부 URL을 참조합니다. 외부 URL은 {link}에서만 사용해야 합니다.",
  "services.envExternalUrlOutside": "bex 외부의 서비스",
  "services.envUseInternalUrl": "내부 URL 사용",
  "services.envReviewFixTitle": "수정 사항 검토",
  "services.envReviewFixUpdate": "업데이트",
  "services.oidcRecommendationTitle": "더 안전한 인증을 위해 OIDC를 사용하세요",
  "services.oidcRecommendationBodyApiKeys":
    "수명이 긴 {providers} API 키를 사용하고 있습니다. 보안을 강화하려면 bex에서 관리하는 OIDC로 전환해 자동으로 교체되는 단기 자격 증명을 사용하는 것이 좋습니다.",
  "services.oidcRecommendationBodyKeys":
    "수명이 긴 {providers} 키를 사용하고 있습니다. 보안을 강화하려면 bex에서 관리하는 OIDC로 전환해 자동으로 교체되는 단기 자격 증명을 사용하는 것이 좋습니다.",
  "services.oidcRecommendationSetUp": "OIDC 설정",
  "services.oidcRecommendationSetUpProvider": "{provider} 설정",
  "services.oidcRecommendationDismiss": "닫기",
  "services.envImportTitle": ".env에서 추가",
  "services.envImportDescription":
    ".env 내용을 붙여넣어 여러 환경 변수를 한 번에 추가하세요. 올바른 구문은 {docs}를 참고하세요.",
  "services.envImportDocsLink": "문서",
  "services.envImportTextLabel": "dotenv 내용",
  "services.envImportPlaceholder":
    "KEY_1=VALUE_1\nKEY_2=VALUE_2\nKEY_3=VALUE_3",
  "services.envImportChooseFile": "파일 선택",
  "services.envImportAdd": "변수 추가",
  "services.envImportReading": "파일을 읽는 중…",
  "services.envImportFileError":
    "1 MiB 이하의 읽을 수 있는 텍스트 파일을 선택하세요.",
  "services.envImportInvalid": "잘못된 .env 파일입니다",
  "services.secretFileUpload": "파일 업로드",
  "services.secretFileUnreadContent":
    "이 파일은 10 MiB보다 커서 내용을 읽지 않았습니다. 파일을 삭제하거나 여기에서 내용을 바꾸세요.",
  "services.secretFileContentRequired": "이 새 파일의 내용을 추가하세요.",
  "services.secretFileLimit":
    "시크릿 파일은 서비스 또는 그룹당 500개까지, 전체 크기는 1 MiB까지 가능합니다.",
  "services.secretFileViewContent": "내용 보기",
  "services.secretFileViewContentOne": "{name} 내용 보기",
  "services.secretFileViewSecretFile": "시크릿 파일 보기",
  "services.secretFileViewSecretFileOne": "시크릿 파일 {name} 보기",
  "services.secretFileEditContent": "내용 편집",
  "services.secretFileEditContentOne": "{name} 내용 편집",
  "services.secretFileContentDialogTitle": "{name} 내용",
  "services.secretFileContentDialogDescription":
    "이 파일은 다음 배포 이후 /etc/secrets에 읽기 전용으로 마운트됩니다.",
  "services.secretFileContentDialogDescriptionDocker":
    "이 파일은 다음 배포 이후 /etc/secrets에 읽기 전용으로 마운트됩니다. Docker 빌드에서도 빌드 컨텍스트의 루트에서 이 파일을 찾을 수 있으므로, 이미지에 포함되지 않도록 .dockerignore에 나열하세요.",
  "services.secretFileLoadingContent": "내용을 불러오는 중…",
  "services.secretFileContentDone": "완료",
  "services.secretFileUntitled": "이름 없는 파일",
  "services.secretFileDelete": "시크릿 파일 삭제",
  "services.secretFileDeleteOne": "시크릿 파일 {name} 삭제",
  "services.envGroupsLinkedTitle": "연결된 환경 그룹",
  "services.envGroupsLinkedCount": "연결됨({count})",
  "services.envGroupsAvailableCount": "연결 가능({count})",
  "services.envGroupsNoneLinked": "이 서비스에 연결된 환경 그룹이 없습니다.",
  "services.envGroupsAvailableTitle": "연결 가능",
  "services.envGroupsScopeLoading":
    "이 서비스의 환경을 공유하는 그룹을 확인하는 중…",
  "services.envGroupsOrderReading": "어느 연결 그룹이 우선하는지 확인하는 중…",
  "services.envGroupsOrderFailed":
    "연결했지만 어느 그룹이 우선하는지 확인하지 못했습니다. 순서를 다시 불러와 확인하세요.",
  "services.envGroupsScopeError":
    "이 서비스에 연결할 수 있는 그룹을 확인하지 못했습니다.",
  "services.envGroupsScopeEnvironmentMissing":
    "이 서비스의 환경이 불러온 환경 목록에 없어 연결할 그룹을 표시하지 않습니다. 다시 시도하여 새로 고치세요.",
  "services.envGroupsNoneInScope":
    "이 서비스의 환경을 공유하는 연결되지 않은 그룹이 없습니다. 여기에서 그룹을 만들거나 기존 그룹을 이 환경으로 옮기세요.",
  "services.envGroupsNoneAvailable":
    "워크스페이스의 모든 환경 그룹이 이미 연결되어 있습니다.",
  "services.envGroupsNoneAvailableCreate":
    "워크스페이스에 환경 그룹이 아직 없습니다. 이 서비스의 변수와 시크릿 파일로 그룹을 만드세요.",
  "services.envEditingTitle": "환경 변수 편집 중",
  "services.secretFilesEditingTitle": "시크릿 파일 편집 중",
  "services.environmentNoChanges": "아직 변경 사항이 없습니다.",
  "services.envAddOptions": "변수를 추가하는 다른 방법",
  "services.secretFilesReloadWithVariables":
    "위에서 다시 시도하면 변수와 함께 다시 불러옵니다.",
  "services.createSubmitWeb": "Web Service 배포",
  "services.createSubmitPrivate": "Private Service 배포",
  "services.createSubmitWorker": "Background Worker 배포",
  "services.createSubmitCron": "Cron Job 배포",
  "services.createSubmitStatic": "Static Site 배포",
  "services.createSourceEdit": "편집",
  "services.createSourceEditLabel": "소스 변경",
  "services.createBlockedSource": "계속하려면 소스를 선택하세요.",
  "services.createFieldNameDescription": "이 서비스의 고유한 이름입니다.",
  "services.createFieldRuntimeDescription":
    "이 서비스의 런타임 환경을 선택하세요.",
  "services.createFieldBranchDescription": "빌드하고 배포할 Git 브랜치입니다.",
  "services.createFieldBuildCommandDescription":
    "배포할 때마다 먼저 이 명령으로 앱을 빌드합니다.",
  "services.createFieldStartCommandDescription":
    "배포할 때마다 이 명령으로 앱을 시작합니다.",
  "services.createFieldDockerCommandDescription":
    "선택 사항: Dockerfile의 CMD 및 ENTRYPOINT 명령을 다른 명령으로 덮어써 서비스를 시작합니다.",
  "services.createFieldPlanDescription":
    "서비스가 실행되는 인스턴스입니다. 언제든지 변경할 수 있습니다.",
  "services.createEnvVarsDescription":
    "환경별 설정과 시크릿(API 키 등)을 지정하고 코드에서 그 값을 읽으세요.",
  "services.createBlockedPublishPath": "계속하려면 게시 디렉터리를 입력하세요.",
  "services.createBlockedSchedule": "계속하려면 올바른 일정을 입력하세요.",
  "services.createBlockedCommands":
    "계속하려면 빌드 명령과 시작 명령을 입력하세요.",
  "services.createBlockedDisk":
    "계속하려면 올바른 디스크 마운트 경로와 크기를 입력하세요.",
  "services.createBuildSourceAutoDeployHint":
    "연결된 빌드 소스의 새 빌드가 성공할 때마다 이 서비스를 자동으로 배포합니다.",
  "services.buildSourceKindGit": "Git 저장소",
  "services.buildSourceKindImage": "컨테이너 이미지",
  "services.sourceBuildSourceIdLabel": "빌드 소스 ID",
  "services.sourceBuildSourceIdCopied": "빌드 소스 ID를 복사했습니다",
  "services.sourceBuildSourceIdCopyFailed":
    "빌드 소스 ID를 복사하지 못했습니다",
  "services.deployMenuLatestReference": "최신 참조 배포",
  "services.deployMenuManageBuilds": "빌드 관리",
  "services.deployMenuMinutesUsedUp":
    "워크스페이스의 파이프라인 분을 모두 사용했습니다.",
  "services.deployCancelTitle": "진행 중인 배포를 취소할까요?",
  "services.deployCancelBody":
    "다른 {deploy}가 진행 중입니다. 새 배포를 시작하면 진행 중인 배포가 취소됩니다.",
  "services.deployCancelDeployLink": "배포",
  "services.deployCancelPolicy":
    "대신 진행 중인 배포가 끝나기를 기다리려면 워크스페이스의 {policy}을 변경하세요.",
  "services.deployCancelPolicyLink": "중복 배포 정책",
  "services.deployCancelNeverMind": "취소",
  "services.deployCancelConfirm": "확인",
  "services.deployQueuedToast": "현재 배포가 끝나면 배포가 시작됩니다.",
  "services.deployQueuedView": "서비스 배포 보기",
  "services.deployMenuLatestBuild": "최신 빌드 배포",
  "services.deployMenuSpecificBuild": "특정 빌드 배포…",
  "services.deployBuildTitle": "특정 빌드 배포",
  "services.deployBuildBody":
    "연결된 빌드 소스에서 성공한 빌드를 선택해 이 서비스에 배포하세요.",
  "services.deployBuildConfirm": "빌드 배포",
  "services.deployBuildListLabel": "연결된 빌드 소스의 빌드 목록",
  "services.deployBuildEmpty":
    "이 빌드 소스에는 아직 빌드가 없습니다. 먼저 빌드 소스에서 빌드를 실행하세요.",
  "services.deployBuildLoadError":
    "이 빌드 소스의 빌드 목록을 불러오지 못했습니다.",
  "services.deployBuildNoSucceeded":
    "아직 배포할 수 있는 성공한 빌드가 없습니다.",
  "services.buildStatusCreated": "대기 중",
  "services.buildStatusInProgress": "빌드 중",
  "services.buildStatusSucceeded": "성공",
  "services.buildStatusFailed": "실패",
  "services.buildStatusCanceled": "취소됨",
  "services.navJobs": "일회성 작업",
  "services.jobsEmptyTitle": "일회성 작업",
  "services.jobsEmptyDescription":
    "이 서비스의 최신 빌드 이미지로 독립 실행형 작업을 실행합니다.",
  "services.jobsLearnMore": "자세히 알아보기.",
  "services.jobsEmptyLine": "이 {type}에는 일회성 작업이 없습니다.",
  "services.jobsLoadFailed":
    "이 {type}의 일회성 작업을 불러오는 중 문제가 발생했습니다.",
  "services.jobsThisService": "서비스",
  "services.jobsMore": "일회성 작업을 더 보시겠습니까? {link}로 가져오세요.",
  "services.jobsMoreLink": "API",
  "services.jobStatusPending": "대기 중",
  "services.jobStatusRunning": "실행 중",
  "services.jobStatusSucceeded": "성공",
  "services.jobStatusFailed": "실패",
  "services.jobStatusCanceled": "취소됨",
  "services.jobStatusUnknown": "알 수 없음",
  "services.jobFieldId": "작업 ID",
  "services.jobFieldPlan": "플랜 ID",
  "services.jobFieldCommand": "시작 명령",
  "services.jobFieldCreated": "생성됨",
  "services.jobFieldStarted": "시작됨",
  "services.jobFieldFinished": "종료됨",
  "services.jobErrorTitle": "오류",
  "services.jobLogsExpired_other": "작업 로그는 {count}일 동안만 보관됩니다.",
  "services.jobLogsExpiredStreams":
    "{link}을(를) 사용하여 로그를 실시간으로 로깅 제공업체에 전송하세요.",
  "services.jobLogsExpiredStreamsLink": "로그 스트림",
  "services.jobCopyFailed": "클립보드에 복사하지 못했습니다.",
  "services.upgradeJobsTitle": "일회성 작업 사용",
  "services.upgradeJobsUnsupported":
    "무료 컴퓨트 플랜에서는 일회성 작업을 지원하지 않습니다.",
  "services.upgradeIncludesJobs": "일회성 작업",
};

export default koServices;
