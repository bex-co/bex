const koDeploys: Record<string, string> = {
  "deploys.statusCreated": "시작됨",
  "deploys.statusQueued": "대기 중",
  "deploys.statusBuildInProgress": "빌드 중",
  "deploys.statusBuildFailed": "빌드 실패",
  "deploys.statusPreDeployInProgress": "사전 배포",
  "deploys.statusPreDeployFailed": "사전 배포 실패",
  "deploys.statusUpdateInProgress": "진행 중",
  "deploys.statusUpdateFailed": "실패",
  "deploys.statusLive": "라이브",
  "deploys.statusCanceled": "취소됨",
  "deploys.statusDeactivated": "배포 성공",
  "deploys.statusDeployFailed": "배포 실패",
  "deploys.listCanceledWhenStarted": "{deploy} 시작 시 취소됨",
  "deploys.listCanceledWhenNewerStarted": "더 새로운 배포 시작 시 취소됨",
  "deploys.statusUnknown": "알 수 없음",
  "deploys.imageDigestCopy": "이미지 다이제스트 복사",
  "deploys.imageDigestCopied": "이미지 다이제스트를 복사했습니다",
  "deploys.imageDigestCopyError": "클립보드에 복사하지 못했습니다",
  "deploys.duration": "소요 시간",
  "deploys.factStatus": "상태",
  "deploys.factDeployed": "배포 시각",
  "deploys.factSource": "소스",
  "deploys.factScaling": "스케일링",
  "deploys.scalingInstances_other": "인스턴스 {total}개 중 {deployed}개",
  "deploys.factPreDeploy": "사전 배포",
  "deploys.factImage": "이미지",
  "deploys.preDeployRunning": "실행 중",
  "deploys.preDeploySucceeded": "성공",
  "deploys.preDeployFailed": "실패",
  "deploys.preDeployCanceled": "취소됨",
  "deploys.idLabel": "배포 ID",
  "deploys.idCopyFailed": "배포 ID를 복사하지 못했습니다",
  "deploys.loadErrorTitle": "이 배포를 불러오지 못했습니다",
  "deploys.loadErrorBody":
    "지금은 이 배포를 읽을 수 없습니다. 배포 자체에는 영향이 없습니다.",
  "deploys.durationActive": "진행 중",
  "deploys.deployedAt": "{timestamp} 배포됨",
  "deploys.createdAt": "{timestamp} 생성됨",
  "deploys.canceledAt": "{timestamp} 취소됨",
  "deploys.failedAt": "{timestamp} 실패함",
  "deploys.listTriggeredBy": "{user}님이 실행",
  "deploys.listTriggeredByYou": "내가 실행",
  "deploys.notYet": "—",
  "deploys.triggerCreate": "최초 배포",
  "deploys.triggerApi": "API 배포",
  "deploys.triggerManual": "수동 배포",
  "deploys.triggerRollback": "{deployId}(으)로 롤백",
  "deploys.triggerManualBy": "대시보드에서 수동 배포",
  "deploys.triggerManualByYou": "내가 대시보드에서 수동 배포",
  "deploys.triggerApiBy": "API로 배포",
  "deploys.triggerApiByYou": "내가 API로 배포",
  "deploys.triggerRollbackBy": "대시보드에서 롤백",
  "deploys.triggerRollbackByYou": "내가 대시보드에서 롤백",
  "deploys.triggerApiViaClientBy": "{client}(으)로 배포",
  "deploys.triggerApiViaClientByYou": "내가 {client}(으)로 배포",
  "deploys.triggerRollbackApiBy": "API로 롤백",
  "deploys.triggerRollbackApiByYou": "내가 API로 롤백",
  "deploys.triggerRollbackViaClientBy": "{client}(으)로 롤백",
  "deploys.triggerRollbackViaClientByYou": "내가 {client}(으)로 롤백",
  "deploys.triggerConfigChangeBy": "환경 업데이트",
  "deploys.triggerConfigChangeByYou": "내가 환경 업데이트",
  "deploys.triggerDeployHook": "Deploy Hook",
  "deploys.triggerBlueprint": "Blueprint 동기화",
  "deploys.triggerNewCommit": "새 커밋",
  "deploys.triggerConfigChange": "구성 변경",
  "deploys.triggerSettingsChange": "설정 변경",
  "deploys.triggerRestart": "다시 시작",
  "deploys.triggerServiceResumed": "서비스 재개",
  "deploys.triggerDeployedByRender": "플랫폼 재빌드",
  "deploys.logTypeFilter": "로그 유형",
  "deploys.logTypeAll": "모든 로그",
  "deploys.logTypeApp": "애플리케이션 로그",
  "deploys.logTypeBuild": "빌드 로그",
  "deploys.buildLogsStoreUnavailable": "이전 빌드 로그를 사용할 수 없습니다",
  "deploys.buildLogsStoreUnavailableBody":
    "이 대시보드는 영구 로그 스토리지에 연결되어 있지 않습니다. 이 배포의 애플리케이션 로그는 계속 표시될 수 있습니다.",
  "deploys.detailRefreshError":
    "이 배포를 새로 고치지 못했습니다. 마지막으로 불러온 세부 정보를 표시합니다.",
  "deploys.logStepEndMissing":
    "이 배포는 사전 배포 단계가 끝나기 전에 취소되었고 해당 단계의 완료 시간이 기록되지 않아, 이후 출력이 이 범위 밖에 있을 수 있습니다. 로그 옵션에서 더 넓은 범위를 선택하세요.",
  "deploys.logStepEndUnavailable":
    "이 배포의 사전 배포 단계가 끝난 시점을 확인하지 못해, 이후 단계의 출력이 이 범위 밖에 있을 수 있습니다. 다시 시도하거나 로그 옵션에서 더 넓은 범위를 선택하세요.",
  "deploys.timelineTitle": "상태 타임라인",
  "deploys.timelineCreated": "배포 생성됨",
  "deploys.timelineStarted": "배포 시작됨",
  "deploys.timelineInProgress": "배포 진행 중",
  "deploys.timelineLive": "배포 라이브",
  "deploys.timelineFailed": "배포 실패",
  "deploys.timelineCanceled": "배포 취소됨",
  "deploys.timelineDeactivated": "배포 성공",
  "deploys.timelineEventsUnavailable":
    "서비스 이벤트를 사용할 수 없어 배포 시간만 표시합니다.",
  "deploys.deploysManualTitle": "배포는 수동입니다",
  "deploys.deploysManualBody":
    "bex가 이 저장소의 푸시를 받지 못하므로 푸시해도 이 서비스가 배포되지 않습니다. 수동으로 또는 Deploy Hook으로 배포하거나, GitHub 앱을 통해 저장소를 연결하세요.",
  "deploys.deploysManualBodyCron":
    "bex가 이 저장소의 푸시를 받지 못하므로 푸시해도 이 Cron Job이 배포되지 않습니다. '수동 빌드'로 배포하거나, GitHub 앱을 통해 저장소를 연결하세요.",
  "deploys.columnDeploy": "배포",
  "deploys.columnTrigger": "트리거",
  "deploys.columnDuration": "소요 시간",
  "deploys.columnActions": "작업",
  "deploys.listEmpty": "아직 배포가 없습니다.",
  "deploys.listEmptyFiltered": "선택한 상태와 일치하는 배포가 없습니다.",
  "deploys.listStatusFilterLabel": "상태별 필터",
  "deploys.listStatusAll": "모든 상태",
  "deploys.listSearchPlaceholder": "배포와 커밋 검색",
  "deploys.listSearchLabel": "불러온 배포와 커밋 검색",
  "deploys.manualBuild": "수동 빌드",
  "deploys.listClearSearch": "검색 지우기",
  "deploys.listMatchCount": "불러온 {total}개 중 {matched}개 일치",
  "deploys.listLoadErrorTitle": "배포를 불러오지 못했습니다",
  "deploys.listLoadErrorBody":
    "배포에는 영향이 없습니다. 연결을 확인한 뒤 다시 시도하세요.",
  "deploys.listEmptySearch": "검색과 일치하는 불러온 배포가 없습니다.",
  "deploys.listCount_other": "배포 {count}개",
  "deploys.listCountLoaded_other": "배포 {count}개 불러옴",
  "deploys.listLoadMore": "더 보기",
  "deploys.listLoadMoreError": "이전 배포를 불러오지 못했습니다.",
  "deploys.logRangeLabel": "시간 범위",
  "deploys.logRangeDeploy": "배포 기간",
  "deploys.logRangeLast15m": "최근 15분",
  "deploys.logRangeLast1h": "최근 1시간",
  "deploys.logRangeLast6h": "최근 6시간",
  "deploys.logRangeLast24h": "최근 24시간",
  "deploys.logRangeLast7d": "최근 7일",
  "deploys.logWrap": "줄 바꿈",
  "deploys.logTimestamps": "타임스탬프 표시",
  "deploys.reason.http_port_waiting":
    "컨테이너가 시작되기를 기다린 후 HTTP 포트를 감지합니다",
  "deploys.reason.http_port_detecting":
    "컨테이너의 HTTP 포트를 감지하는 중입니다",
  "deploys.reason.http_port_limit":
    "감지된 HTTP 포트가 서비스의 75개 포트 한도를 초과합니다. PORT를 명시적으로 설정하세요",
  "deploys.reason.http_port_detected":
    "{port} 포트에서 HTTP를 감지하여 해당 포트로 서비스합니다",
  "deploys.reason.http_port_not_answering":
    "{port} 포트가 연결은 수락했지만 아직 HTTP에 응답하지 않습니다. 컨테이너가 시작되는 동안 계속 검색합니다",
  "deploys.reason.http_port_none_yet":
    "아직 HTTP에 응답하는 포트가 없습니다. 컨테이너가 시작되는 동안 계속 검색합니다",
  "deploys.reason.http_port_fallback":
    "HTTP에 응답하는 포트가 없어 대체 포트 {port}을(를) 사용합니다. HTTP 리스너가 다른 포트에 바인딩되어 있다면 PORT를 해당 포트로 설정하세요",
  "deploys.reason.http_port_localhost_only":
    "0.0.0.0에서 열린 포트가 감지되지 않았지만 localhost에 열린 포트가 있습니다({ports}). 서버를 호스트 0.0.0.0에 바인딩하세요. 컨테이너가 시작되는 동안 계속 검색합니다",
  "deploys.reason.http_port_none_http":
    "0.0.0.0에 열린 포트가 있지만({ports}) 아직 HTTP에 응답하는 포트가 없습니다. 컨테이너가 시작되는 동안 계속 검색합니다. 서비스가 공개 HTTP 트래픽을 받을 필요가 없다면 Private Service를 대신 만드세요",
  "deploys.reason.image_not_found":
    "레지스트리에서 {image} 이미지를 찾을 수 없습니다. 저장소 또는 태그가 존재하지 않습니다. 이미지 URL과 태그를 확인하거나, 존재하는 다이제스트로 배포하세요",
  "deploys.reason.image_credential_refused":
    "{host}이(가) {image} 이미지에 대한 이 서비스의 레지스트리 자격 증명을 거부했습니다(HTTP {status}). 자격 증명의 사용자 이름과 토큰을 확인하거나, 공개 이미지를 익명으로 가져오려면 이 서비스에서 자격 증명을 제거하세요",
  "deploys.reason.image_access_refused":
    "레지스트리가 {image} 이미지에 대한 액세스를 거부했습니다. 비공개 이미지라면 이 서비스에 {host}의 레지스트리 자격 증명을 추가하세요",
  "deploys.reason.image_source_credential_refused":
    "{host}이(가) {image} 이미지에 대한 이 서비스의 빌드 소스 레지스트리 자격 증명을 거부했습니다(HTTP {status}). 자격 증명의 사용자 이름과 토큰을 확인하거나, 공개 이미지를 익명으로 가져오려면 빌드 소스에서 자격 증명을 제거하세요",
  "deploys.reason.image_source_access_refused":
    "레지스트리가 {image} 이미지에 대한 액세스를 거부했습니다. 비공개 이미지라면 이 서비스의 빌드 소스에 {host}의 레지스트리 자격 증명을 추가하세요",
  "deploys.reason.image_read_refused":
    "레지스트리가 {image} 이미지 읽기를 거부했습니다(HTTP {status}). 이미지 URL과 태그를 확인하세요",
  "deploys.reason.image_registry_unreachable":
    "레지스트리 {host}가 {minutes}분 동안 {image} 이미지 읽기에 응답하지 않았습니다. 잠시 기다렸다가 다시 배포하거나 레지스트리 제공업체의 상태 페이지를 확인하세요",
  "deploys.reason.image_registry_unavailable":
    "레지스트리 {host}를 사용할 수 없어 {image} 이미지를 제공하지 못했습니다. 잠시 기다렸다가 다시 배포하거나 레지스트리 제공업체의 상태 페이지를 확인하세요",
  "deploys.reason.image_registry_rate_limited":
    "레지스트리 {host}가 요청 한도 때문에 {image} 이미지 pull을 거부했습니다(HTTP 429). 요청 한도가 초기화될 때까지 기다리거나, 한도가 더 높은 계정의 레지스트리 자격 증명을 사용하거나, 이미지를 다른 레지스트리로 미러링하세요",
  "deploys.reason.image_pull_internal_retrying":
    "코드나 설정의 문제가 아니라 내부 시스템 오류 때문에 {image} 이미지를 pull하지 못했습니다. pull을 다시 시도합니다",
  "deploys.reason.image_pull_internal_failed":
    "코드나 설정의 문제가 아니라 내부 시스템 오류 때문에 {image} 이미지를 pull하지 못했습니다. 다시 배포하여 재시도하세요",
  "deploys.reason.image_too_large":
    "{image} 이미지의 압축 크기가 {size} GB로, 이미지 압축 크기 한도인 10 GB를 초과합니다. 멀티 스테이지 빌드나 더 작은 베이스 이미지 등으로 이미지 크기를 줄인 뒤 다시 배포하세요",
  "deploys.reason.image_platform_unsupported":
    "{image} 이미지는 서비스가 실행되는 플랫폼인 {platform}용으로 빌드되지 않았습니다. docker build --platform {platform} 등으로 이 플랫폼용으로 빌드하고 푸시한 뒤 다시 배포하세요",
  "deploys.reason.image_unreadable":
    "{image} 이미지를 읽을 수 없습니다: {cause}. 이미지와 레지스트리를 확인하고, 이미지가 손상되었다면 다시 푸시한 뒤 다시 배포하세요",
  "deploys.reason.image_user_unknown":
    "{image} 이미지에 설정된 사용자 {user}을(를) 이미지의 /etc/passwd 또는 /etc/group에서 찾을 수 없습니다. USER를 숫자 uid:gid 또는 이미지에 정의된 사용자로 설정한 뒤 다시 배포하세요",
  "deploys.reason.image_unavailable_serving":
    "{cause}. 실행 중인 인스턴스에는 영향이 없지만, 재시작이나 스케일 업처럼 이미지를 다시 pull하는 작업은 이미지에 다시 접근할 수 있을 때까지 실패합니다",
  "deploys.reason.build_timed_out":
    "빌드가 허용 시간 내에 끝나지 않았습니다. 빌드 로그를 확인하세요",
  "deploys.reason.build_out_of_memory":
    "코드를 빌드하는 동안 메모리가 부족했습니다({memory} 초과 사용). 빌드의 메모리 사용량을 줄이세요: 타입 검사처럼 빌드에 필요 없는 작업을 빌드 밖으로 옮기거나, NODE_OPTIONS=--max-old-space-size로 Node.js 빌드의 힙을 제한하세요",
  "deploys.reason.pre_deploy_timed_out":
    "사전 배포 명령이 허용 시간 내에 끝나지 않았습니다. 사전 배포 로그를 확인하세요",
  "deploys.reason.health_timed_out":
    "배포가 헬스 체크 허용 시간 내에 정상 상태가 되지 않았습니다. 서비스 로그를 확인하세요",
  "deploys.reason.startup_out_of_memory":
    "시작하는 동안 인스턴스의 메모리가 부족했습니다(컴퓨팅 플랜의 {memory} 한도, 종료 코드 {code}) — 메모리 사용량을 줄이거나 더 큰 컴퓨팅 플랜을 선택하세요",
  "deploys.reason.startup_crash_restarting":
    "컨테이너가 시작 직후 종료되어 반복해서 재시작하고 있습니다(마지막 종료 코드 {code}) — 서비스 로그에서 크래시 출력을 확인하세요.{hint}",
  "deploys.reason.startup_crash_stopped":
    "컨테이너가 시작 직후 종료되었고 해당 인스턴스는 중지되었습니다(마지막 종료 코드 {code}) — 서비스 로그에서 크래시 출력을 확인하세요.{hint}",
  "deploys.reason.startup_early_exit_restarting":
    '컨테이너가 시작 직후 종료되어 반복해서 재시작하고 있습니다(마지막 종료 코드 0): 프로세스가 "성공적으로" 종료되었지만 너무 일찍 종료되었습니다. 서비스는 계속 실행되며 SIGTERM을 받기 전에는 종료되면 안 됩니다. 작업을 마치면 끝나는 작업에는 Cron Job을 사용하세요. 서비스 로그에서 종료된 이유를 확인하세요.{hint}',
  "deploys.reason.startup_early_exit_stopped":
    '컨테이너가 시작 직후 종료되었고 해당 인스턴스는 중지되었습니다(마지막 종료 코드 0): 프로세스가 "성공적으로" 종료되었지만 너무 일찍 종료되었습니다. 서비스는 계속 실행되며 SIGTERM을 받기 전에는 종료되면 안 됩니다. 작업을 마치면 끝나는 작업에는 Cron Job을 사용하세요. 서비스 로그에서 종료된 이유를 확인하세요.{hint}',
  "deploys.reason.start_program_missing":
    '컨테이너를 시작할 수 없습니다: 시작 프로그램 "{program}"이(가) 이 이미지에 없습니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령과 이미지의 엔트리포인트를 확인하세요.',
  "deploys.reason.start_program_not_executable":
    '컨테이너를 시작할 수 없습니다: 시작 프로그램 "{program}"은(는) 이 이미지에서 실행할 수 없는 파일입니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령과 이미지의 엔트리포인트를 확인하세요.',
  "deploys.reason.start_program_not_executed":
    '컨테이너를 시작할 수 없습니다: 컨테이너 런타임이 시작 프로그램 "{program}"을(를) 실행하지 못했습니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령과 이미지의 엔트리포인트를 확인하세요.',
  "deploys.reason.start_shell_missing":
    '컨테이너를 시작할 수 없습니다: 시작 프로그램 "{program}"이(가) 이 이미지에 없습니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령은 {program} -c를 통해 실행됩니다. Docker 명령을 지워 이미지의 기본 프로그램을 사용하거나 {program}이(가) 포함된 이미지를 사용하세요.',
  "deploys.reason.start_shell_not_executable":
    '컨테이너를 시작할 수 없습니다: 시작 프로그램 "{program}"은(는) 이 이미지에서 실행할 수 없는 파일입니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령은 {program} -c를 통해 실행됩니다. Docker 명령을 지워 이미지의 기본 프로그램을 사용하거나 {program}이(가) 포함된 이미지를 사용하세요.',
  "deploys.reason.start_shell_not_executed":
    '컨테이너를 시작할 수 없습니다: 컨테이너 런타임이 시작 프로그램 "{program}"을(를) 실행하지 못했습니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령은 {program} -c를 통해 실행됩니다. Docker 명령을 지워 이미지의 기본 프로그램을 사용하거나 {program}이(가) 포함된 이미지를 사용하세요.',
  "deploys.reason.start_environment_too_large":
    '컨테이너를 시작할 수 없습니다: 환경이 너무 커서 "{program}"을(를) 시작할 수 없습니다. 변수 하나는 최대 128 KiB, 전체 환경은 약 2 MiB까지 가능합니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. 큰 값을 시크릿 파일로 옮기거나 환경 그룹의 연결을 해제하세요.',
  "deploys.reason.start_could_not_launch":
    "컨테이너를 시작할 수 없습니다: 컨테이너 런타임이 시작 프로그램을 실행하지 못했습니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령과 이미지의 엔트리포인트를 확인하세요.",
  "deploys.reason.probe_http_waiting":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. {port} 포트의 GET {path} 요청입니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
  "deploys.reason.probe_http_waiting_restarted":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. {port} 포트의 GET {path} 요청입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
  "deploys.reason.probe_http_failed":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. {port} 포트의 GET {path} 요청입니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
  "deploys.reason.probe_http_failed_restarted":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. {port} 포트의 GET {path} 요청입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
  "deploys.reason.probe_tcp_waiting":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. {port} 포트로의 TCP 연결입니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 해당 포트에서 수신 대기 중인지만 확인합니다.{hint}",
  "deploys.reason.probe_tcp_waiting_restarted":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. {port} 포트로의 TCP 연결입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 해당 포트에서 수신 대기 중인지만 확인합니다.{hint}",
  "deploys.reason.probe_tcp_failed":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. {port} 포트로의 TCP 연결입니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 해당 포트에서 수신 대기 중인지만 확인합니다.{hint}",
  "deploys.reason.probe_tcp_failed_restarted":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. {port} 포트로의 TCP 연결입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 해당 포트에서 수신 대기 중인지만 확인합니다.{hint}",
  "deploys.reason.rollout_deadline_exceeded":
    "롤아웃이 진행 제한 시간 내에 정상 상태가 되지 않았습니다",
  "deploys.reason.pre_deploy_window_exceeded":
    "사전 배포 명령이 {minutes}분 제한 시간 내에 끝나지 않았습니다. 사전 배포 로그를 확인하세요",
  "deploys.reason.pre_deploy_out_of_memory":
    "사전 배포 명령의 메모리가 부족했습니다(종료 코드 {code}). 사전 배포 로그를 확인하세요",
  "deploys.reason.pre_deploy_exited":
    "사전 배포 명령이 종료 코드 {code}(으)로 종료되었습니다. 사전 배포 로그를 확인하세요",
  "deploys.reason.pre_deploy_failed":
    "사전 배포 명령이 실패했습니다. 사전 배포 로그를 확인하세요",
  "deploys.reason.pre_deploy_could_not_launch":
    "사전 배포 명령을 시작할 수 없습니다. 컨테이너 런타임이 프로그램을 실행하지 못했으며, 프로그램이 실행되지 않았으므로 사전 배포 로그가 없습니다",
  "deploys.reason.pre_deploy_program_missing":
    '사전 배포 명령을 시작할 수 없습니다: 프로그램 "{program}"이(가) 이 이미지에 없습니다. 프로그램이 실행되지 않았으므로 사전 배포 로그가 없습니다',
  "deploys.reason.pre_deploy_program_not_executable":
    '사전 배포 명령을 시작할 수 없습니다: 프로그램 "{program}"은(는) 이 이미지에서 실행할 수 없는 파일입니다. 프로그램이 실행되지 않았으므로 사전 배포 로그가 없습니다',
  "deploys.reason.pre_deploy_program_not_executed":
    '사전 배포 명령을 시작할 수 없습니다: 컨테이너 런타임이 "{program}"을(를) 실행하지 못했습니다. 프로그램이 실행되지 않았으므로 사전 배포 로그가 없습니다',
  "deploys.reason.build_never_started": "빌드가 시작되지 않았습니다: {cause}",
  "deploys.reason.build_abandoned":
    "빌드가 허용 시간 내에 끝나지 않았으며, 이 서비스의 App 레코드를 읽을 수 없어 원인을 설명할 수 없습니다",
  "deploys.reason.deploy_abandoned":
    "배포가 허용 시간 내에 끝나지 않았으며, 이 서비스의 App 레코드를 읽을 수 없어 원인을 설명할 수 없습니다",
  "deploys.reason.platform_error":
    "코드나 설정의 문제가 아니라 플랫폼 오류 때문에 bex가 이 릴리스를 적용하지 못했습니다. 참조 번호 {ref}와 함께 {support}하세요",
  "deploys.reason.canceled_suspended": "서비스가 일시 중지되었을 때 취소됨",
  "deploys.reason.superseded_by_newer_release":
    "더 최신 릴리스로 대체되었습니다",
  "deploys.reason.superseded_by": "{deploy}(으)로 대체되었습니다",
  "deploys.reason.canceled_by_restart":
    "실행 중인 릴리스를 유지한 다시 시작 {deploy}에 의해 취소되었습니다. 이 배포가 적용하려던 내용은 배포되지 않았습니다",
  "deploys.reason.canceled_along_with": "{deploy}와(과) 함께 취소되었습니다",
  "deploys.reason.canceled_along_with_newer":
    "더 최신 배포와 함께 취소되었습니다",
  "deploys.reason.restart_service_gone": "서비스가 더 이상 존재하지 않습니다",
  "deploys.reason.restart_wait_timed_out":
    "이 다시 시작이 기다리던 배포가 {wait} 내에 끝나지 않았습니다",
  "deploys.reason.deploy_wait_timed_out":
    "이 배포가 기다리던 배포가 {wait} 안에 끝나지 않았습니다",
  "deploys.reason.probe_other_waiting":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. 구성된 헬스 체크입니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
  "deploys.reason.probe_other_waiting_restarted":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. 구성된 헬스 체크입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
  "deploys.reason.probe_other_failed":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. 구성된 헬스 체크입니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
  "deploys.reason.probe_other_failed_restarted":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. 구성된 헬스 체크입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.{hint}",
  "deploys.reason.probe_open_port_waiting":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. 인스턴스에서 열려 있는 아무 포트로의 TCP 연결입니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 하나 이상의 포트에서 수신 대기 중인지만 확인합니다.{hint}",
  "deploys.reason.probe_open_port_waiting_restarted":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. 인스턴스에서 열려 있는 아무 포트로의 TCP 연결입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 하나 이상의 포트에서 수신 대기 중인지만 확인합니다.{hint}",
  "deploys.reason.probe_open_port_failed":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. 인스턴스에서 열려 있는 아무 포트로의 TCP 연결입니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 하나 이상의 포트에서 수신 대기 중인지만 확인합니다.{hint}",
  "deploys.reason.probe_open_port_failed_restarted":
    "컨테이너는 실행 중이지만 {kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. 인스턴스에서 열려 있는 아무 포트로의 TCP 연결입니다. 라이브니스 체크가 이미 컨테이너를 {restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 하나 이상의 포트에서 수신 대기 중인지만 확인합니다.{hint}",
  "deploys.reason.hint_image_default_port":
    " 이미지가 TCP 포트를 선언하지 않아 기본값으로 사용한 {port} 포트에서 TCP 연결을 수락하는 곳이 없습니다. 서버는 PORT({port})에 지정된 포트의 호스트 0.0.0.0에 바인딩해야 합니다.",
  "deploys.reason.hint_image_declared_ports":
    " 이미지에 선언된 TCP 포트({ports}) 중 주 포트로 선택된 {port} 포트에서 TCP 연결을 수락하는 곳이 없습니다. 서버를 해당 포트 중 하나의 0.0.0.0에 바인딩하거나, PORT 환경 변수를 서버가 수신 대기하는 포트로 설정하세요.",
  "deploys.reason.hint_web_image_declared_ports":
    " 이미지에 선언된 TCP 포트({ports}) 중 주 포트로 선택된 {port} 포트에서 TCP 연결을 수락하는 곳이 없습니다. 서버는 PORT({env})에 지정된 포트 또는 이미지에 선언된 포트 중 하나의 호스트 0.0.0.0에 바인딩해야 합니다.",
  "deploys.reason.hint_env_port_only":
    " 서비스의 PORT 환경 변수로 설정된 {port} 포트에서 TCP 연결을 수락하는 곳이 없으며, 이미지는 다른 TCP 포트를 선언하지 않습니다. 서버를 {port} 포트의 0.0.0.0에 바인딩하거나, PORT 환경 변수를 서버가 수신 대기하는 포트로 설정하세요.",
  "deploys.reason.hint_env_port_closed":
    " 서비스의 PORT 환경 변수로 설정된 {port} 포트에서 TCP 연결을 수락하는 곳이 없습니다. 서버를 {port} 포트의 호스트 0.0.0.0에 바인딩하거나, PORT 환경 변수를 서버가 수신 대기하는 포트로 변경하세요.",
  "deploys.reason.hint_last_result": " 마지막 결과: {result}.",
  "deploys.reason.hint_configured_port_only":
    " 서비스에 구성된 포트로 설정된 {port} 포트에서 TCP 연결을 수락하는 곳이 없으며, 이미지는 다른 TCP 포트를 선언하지 않습니다. 서버를 {port} 포트의 0.0.0.0에 바인딩하거나, PORT 환경 변수를 서버가 수신 대기하는 포트로 설정하세요.",
  "deploys.reason.hint_env_port_declared":
    " 서비스의 PORT 환경 변수로 설정된 {port} 포트에서 TCP 연결을 수락하는 곳이 없으며, 이미지는 TCP 포트({ports})를 선언하고 있습니다. PORT 환경 변수를 서버가 수신 대기하는 포트로 변경하거나, 제거하여 이미지의 포트를 사용하세요.",
  "deploys.reason.hint_configured_port_declared":
    " 서비스에 구성된 포트로 설정된 {port} 포트에서 TCP 연결을 수락하는 곳이 없으며, 이미지는 TCP 포트({ports})를 선언하고 있습니다. PORT 환경 변수를 서버가 수신 대기하는 포트로 설정하세요.",
  "deploys.reason.hint_background_worker":
    " 서비스가 어떤 포트로도 트래픽을 받을 필요가 없다면 Background Worker를 대신 만드세요.",
  "deploys.reason.hint_no_http_discovered":
    " 시작 시 포트 검색에서 HTTP에 응답하는 포트가 없었습니다.",
  "deploys.reason.hint_listening":
    " 프로세스가 {port} 포트에서 수신 대기 중입니다.",
  "deploys.reason.hint_listening_adopted":
    " 프로세스가 {port} 포트에서 수신 대기 중이며, 서비스가 이제 이 포트를 사용합니다.",
  "deploys.reason.hint_listening_ports":
    " 프로세스가 {port} 포트가 아니라 {ports} 포트에서 수신 대기 중입니다. PORT 환경 변수를 HTTP를 처리하는 포트로 설정하세요.",
  "deploys.reason.hint_listening_primary":
    " 프로세스가 {port} 포트에서 수신 대기 중이며, 서비스가 이제 이 포트를 주 포트로 사용합니다.",
  "deploys.reason.hint_no_open_port":
    " 인스턴스에서 열린 포트가 감지되지 않았습니다. 서버는 PORT({port})에 지정된 포트의 호스트 0.0.0.0에 바인딩해야 합니다.",
  "deploys.reason.hint_no_open_port_before":
    " 인스턴스에서 열린 포트가 감지되지 않았습니다. 서버는 PORT({port})에 지정된 포트의 호스트 0.0.0.0에 바인딩해야 합니다. 이전에는 {previous} 포트에서 수신 대기했습니다.",
  "deploys.reason.hint_no_open_service_port":
    " 인스턴스에서 열린 포트가 감지되지 않았습니다. 서버는 서비스 포트({port})의 호스트 0.0.0.0에 바인딩해야 합니다.",
  "deploys.reason.hint_no_open_port_localhost":
    " 0.0.0.0에서 열린 포트가 감지되지 않았지만 localhost에 열린 포트가 있습니다({ports}). 서버는 PORT({port})에 지정된 포트의 호스트 0.0.0.0에 바인딩해야 합니다.",
  "deploys.reason.hint_no_open_http_port":
    " 0.0.0.0에 열린 포트가 있지만({ports}) HTTP에 응답하는 포트가 없습니다. 서버는 PORT({port})에 지정된 포트에서 HTTP를 제공해야 합니다. 서비스가 공개 HTTP 트래픽을 받을 필요가 없다면 Private Service를 대신 만드세요.",
  "deploys.reason.hint_reserved_port":
    " 프로세스가 예약 포트 {reserved}에서 HTTP를 제공하고 있습니다. 대신 PORT({port})에 지정된 포트에서 0.0.0.0에 서버를 바인딩하세요. 예약 포트는 18012, 18013, 19099입니다.",
  "deploys.reason.hint_crash_port_bind":
    " 크래시가 포트 바인딩 문제라면: 프로세스는 $PORT({port})에서 수신 대기해야 합니다.",
  "deploys.reason.hint_early_exit_port":
    " 서버는 SIGTERM을 받을 때까지 $PORT({port})에서 계속 수신 대기해야 합니다.",
  "deploys.reason.queued_build_limit":
    "{noun}에서 동시 빌드 {active}/{limit}개가 활성 상태입니다. 슬롯을 기다리는 중입니다",
  "deploys.reason.queued_cluster_full":
    "클러스터의 빌드 용량이 가득 찼습니다. 슬롯을 기다리는 중입니다",
  "deploys.reason.queued_slot_taken":
    "동시에 요청된 다른 디스패치가 마지막 빌드 슬롯을 차지했습니다. 슬롯을 기다리는 중입니다",
  "deploys.reason.queued_database":
    "빌드하기 전에 연결된 데이터베이스 {database}을(를) 사용할 수 있을 때까지 기다리는 중입니다",
  "deploys.reason.queued_key_value":
    "빌드하기 전에 연결된 Key Value {keyvalue}을(를) 사용할 수 있을 때까지 기다리는 중입니다",
  "deploys.reason.queued_service":
    "빌드하기 전에 연결된 서비스 {service}이(가) 라이브 상태가 될 때까지 기다리는 중입니다",
  "deploys.reason.queued_datastore":
    "빌드하기 전에 연결된 데이터 저장소의 연결 정보를 기다리는 중입니다",
  "deploys.reason.waiting_database":
    "연결된 데이터베이스 {database}을(를) 사용할 수 있을 때까지 기다리는 중입니다",
  "deploys.reason.waiting_key_value":
    "연결된 Key Value {keyvalue}을(를) 사용할 수 있을 때까지 기다리는 중입니다",
  "deploys.reason.waiting_service":
    "연결된 서비스 {service}이(가) 라이브 상태가 될 때까지 기다리는 중입니다",
  "deploys.reason.queued_build_credential":
    "레지스트리가 이 앱의 빌드 자격 증명을 수락하기를 기다리는 중입니다",
  "deploys.reason.queued_pull_credential":
    "레지스트리가 이 앱의 풀 자격 증명을 수락하기를 기다리는 중입니다",
  "deploys.reason.queued_capacity": "빌드 용량을 기다리는 중: {detail}",
  "deploys.reason.queued_capacity_pod":
    "빌드 용량을 기다리는 중: 빌드 작업이 디스패치되었으며 빌드 파드가 생성되기를 기다립니다",
  "deploys.reason.queued_capacity_no_node":
    "빌드 용량을 기다리는 중: 아직 여유가 있는 빌드 노드가 없습니다",
  "deploys.reason.queued_capacity_short":
    "빌드 용량을 기다리는 중: 아직 여유가 있는 빌드 노드가 없습니다({resources} 여유 부족)",
  "deploys.reasonParam.kind.startup": "시작(startup)",
  "deploys.reasonParam.kind.readiness": "준비 상태(readiness)",
  "deploys.reasonParam.noun.workspace": "워크스페이스",
  "deploys.reasonWait.duration": "{units}",
  "deploys.reasonWait.hours": "{hours}시간",
  "deploys.reasonWait.minutes": "{minutes}분",
  "deploys.reasonWait.seconds": "{seconds}초",
  "deploys.factBuild": "빌드",
  "deploys.factBuildSource": "빌드 소스",
  "deploys.buildIdLabel": "빌드 ID",
  "deploys.buildIdCopied": "빌드 ID를 복사했습니다",
  "deploys.buildIdCopyFailed": "빌드 ID를 복사하지 못했습니다",
  "deploys.buildSourceIdLabel": "빌드 소스 ID",
  "deploys.buildSourceIdCopyFailed": "빌드 소스 ID를 복사하지 못했습니다",
  "deploys.noticesTitle": "알림",
  "deploys.noticeTroubleshoot":
    "배포 문제를 해결하는 일반적인 방법은 {link}를 참고하세요.",
  "deploys.noticeTroubleshootLink": "문서",
  "deploys.noticeRebuildSource":
    "이 배포의 빌드는 빌드 소스 {source}에서 가져왔습니다.",
  "deploys.noticeRebuildBody":
    "최신 커밋을 다시 빌드해 이 서비스와 다른 연결된 서비스에 배포하세요.",
  "deploys.noticeBuildCacheCleared": "빌드 캐시를 비웠습니다",
  "deploys.noticeFreePlan": "무료 컴퓨팅 플랜으로 변경했습니다",
  "deploys.noticeMaintenance":
    "bex는 플랫폼 안정성을 위해 다운타임 없는 유지보수를 주기적으로 실행합니다.",
  "deploys.noticeRolledBackTo": "{deploy}(으)로 롤백했습니다",
  "deploys.noticeBuildGone":
    "이 빌드가 더 이상 존재하지 않아 롤백할 수 없습니다.",
  "deploys.noticeSettingsGone":
    "이 배포의 환경 변수, 시크릿 파일, 명령이 더 이상 저장되어 있지 않아 롤백할 수 없습니다.",
  "deploys.noticeSyncedFrom": "{blueprint}에서 동기화했습니다",
  "deploys.noticeCanceledByYou": "내가 취소함",
  "deploys.noticeCanceledByYouViaApi": "내가 API로 취소함",
  "deploys.noticeCanceledBy": "{user}님이 취소함",
  "deploys.noticeCanceledByViaApi": "{user}님이 API로 취소함",
  "deploys.noticeInProgress": "{deploy}가 진행 중입니다",
  "deploys.noticeAnotherDeploy": "다른 배포",
  "deploys.noticeCancelPolicy":
    "새 배포가 시작될 때 진행 중인 배포가 취소되지 않게 하려면 {policy}을 조정하세요.",
  "deploys.noticeQueuePolicy":
    "배포가 대기열에 쌓이지 않게 하려면 {policy}을 조정하세요.",
  "deploys.noticePolicyLink": "중복 배포 정책",
  "deploys.noticeHealthWaiting":
    "내부 {link}가 성공 응답 코드를 반환하기를 기다리는 중입니다",
  "deploys.noticeHealthWaitingAt":
    "내부 {link}가 성공 응답 코드를 반환하기를 기다리는 중입니다: {address}",
  "deploys.noticeHealthTimedOut":
    "내부 {link}가 성공 응답 코드를 반환하기를 기다리다 시간이 초과되었습니다",
  "deploys.noticeHealthTimedOutAt":
    "내부 {link}가 성공 응답 코드를 반환하기를 기다리다 시간이 초과되었습니다: {address}",
  "deploys.noticeHealthLink": "헬스 체크",
  "deploys.reservedPortWarning":
    "서비스가 포트 {port}에서 수신 대기 중인 것 같습니다. 이 포트는 {link}의 예약 포트입니다. 예약 포트({ports})가 아닌 포트에서 수신 대기하도록 서비스를 설정하세요.",
  "deploys.reservedPortWarningLink": "무료 컴퓨팅 플랜",
  "deploys.rollbackTitle": "롤백 확인",
  "deploys.rollbackLead": "롤백하면 일부 구성 변경 사항이 되돌려집니다.",
  "deploys.rollbackLearnMore": "자세히 알아보기",
  "deploys.rollbackLoading": "구성 변경 사항을 불러오는 중",
  "deploys.rollbackUnavailable":
    "현재 라이브 배포의 구성을 불러올 수 없습니다. 이 배포로 롤백하면 예상치 못한 구성 변경이 발생할 수 있습니다.",
  "deploys.rollbackNoChanges": "이 배포 이후 구성 변경 사항이 없습니다.",
  "deploys.rollbackRowStartCommand": "시작 명령",
  "deploys.rollbackRowPreDeployCommand": "사전 배포 명령",
  "deploys.rollbackRowDockerCommand": "Docker 명령",
  "deploys.rollbackRowHealthCheckPath": "헬스 체크 경로",
  "deploys.rollbackRowInstances": "인스턴스",
  "deploys.rollbackRowEnvVars": "환경 변수",
  "deploys.rollbackRowEnvGroup": "환경 그룹",
  "deploys.rollbackRowSecretFiles": "시크릿 파일",
  "deploys.rollbackRowPlan": "요금제",
  "deploys.rollbackNone": "없음",
  "deploys.rollbackChange": "구성 변경",
  "deploys.rollbackRemoved": "제거됨",
  "deploys.rollbackAdded": "추가됨",
  "deploys.rollbackEnvKey": "키",
  "deploys.rollbackEnvValue": "값",
  "deploys.rollbackSecretFileAdded":
    "시크릿 파일 {name}은(는) 이 배포 이후에 추가되었습니다. 롤백 시 이 파일은 무시됩니다.",
  "deploys.rollbackSecretFileDeleted":
    "시크릿 파일 {name}은(는) 이 배포 이후에 삭제되었습니다. 롤백하면 파일이 복원됩니다.",
  "deploys.rollbackSecretFileChanged":
    "시크릿 파일 {name}은(는) 이 배포 이후에 변경되었습니다. 롤백하면 원래 내용으로 되돌아갑니다.",
  "deploys.rollbackGroupUnlink":
    "롤백하면 이 배포 이후 서비스에 추가된 환경 그룹 {name}의 연결이 해제됩니다.",
  "deploys.rollbackGroupLink":
    "롤백하면 이 배포 이후 서비스에서 제거된 환경 그룹 {name}이(가) 다시 연결됩니다.",
  "deploys.rollbackGroupDeleted_other":
    "이 배포에 연결되어 있던 환경 그룹 {n}개가 그 후 삭제되었습니다. 삭제된 그룹은 복원할 수 없습니다.",
  "deploys.rollbackGroupCurrentValues":
    "롤백 시 이 배포에 연결된 환경 그룹의 현재 키와 값이 사용됩니다.",
  "deploys.rollbackStaticGroupNotUse":
    "롤백하면 이 빌드 이후 사이트에 추가된 환경 그룹 {name}은(는) 사용되지 않습니다.",
  "deploys.rollbackStaticGroupUse":
    "롤백하면 이 빌드 이후 사이트에서 제거된 환경 그룹 {name}이(가) 사용됩니다.",
  "deploys.rollbackStaticGroupDeleted_other":
    "이 빌드에서 사용한 환경 그룹 {n}개가 그 후 삭제되었습니다. 롤백 시 원래 값이 사용됩니다.",
  "deploys.rollbackStaticGroupOriginalValues":
    "롤백 시 이 빌드에서 사용한 환경 그룹의 원래 값이 사용됩니다.",
  "deploys.rollbackPlanWarning":
    "현재 요금제의 CPU 및 메모리 할당량이 이 배포에 원래 사용된 요금제보다 적습니다. 롤백이 성공하려면 다른 요금제로 변경해야 할 수 있습니다.",
  "deploys.rollbackStaticNotice":
    "{what}에 대한 변경 사항은 롤백되지 않습니다.",
  "deploys.rollbackStaticNoticeWhat": "리디렉션, 리라이트, 헤더",
  "deploys.rollbackAutoDeployTitle": "자동 배포",
  "deploys.rollbackAutoDeployBody":
    "의도치 않은 배포를 막기 위해 이 서비스에서 비활성화됩니다.",
  "deploys.rollbackConfirm": "이 배포로 롤백",
  "deploys.rollbackCancel": "취소",
  "deploys.rollbackErrorTitle": "오류:",
};

export default koDeploys;
