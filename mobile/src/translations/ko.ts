export const ko = {
  freshness: {
    notLoaded: "첫 업데이트를 기다리는 중",
    current: "최신",
    stale: "오래됨",
  },
  access: {
    offline: "계속하기 전에 다시 연결하여 접근 권한을 확인하세요.",
    checking: "접근 권한 확인 중…",
    unavailable: "접근 권한을 확인하지 못했습니다. 다시 시도하세요.",
    changed: "이 워크스페이스에 대한 접근 권한이 변경되었습니다.",
    cannotOpen: "현재 접근 권한으로는 이 항목을 사용할 수 없습니다.",
    restrictedTitle: "제한됨",
    unconfirmedTitle: "접근 권한 확인 안 됨",
    backToStatus: "상태로 돌아가기",
  },
  navigation: {
    status: "상태",
    activity: "활동",
    sessions: "세션",
    notifications: "알림",
  },
  notifications: {
    inboxChecking: "접근 권한을 확인하고 알림을 새로 고치는 중…",
    inboxError:
      "알림을 새로 고치지 못했습니다. 연결 상태를 확인하고 다시 시도하세요.",
    benefit: "중요한 서비스 및 배포 소식을 휴대폰에서 받아 보세요.",
    emptyTitle: "아직 알림이 없습니다",
    title: "알림",
    body: "이 워크스페이스의 최근 운영 알림입니다.",
    settings: "푸시 알림",
    permissionExplanation:
      "bex는 사용을 탭할 때만 알림 권한을 요청합니다. 권한은 나중에 시스템 설정에서 변경할 수 있습니다.",
    enable: "사용",
    disable: "사용 안 함",
    recent: "최근 (%{count})",
    markAllRead: "모두 읽음으로 표시",
    empty: "서비스 및 배포 소식이 여기에 표시됩니다.",
    unread: "읽지 않음",
    states: {
      checking: "권한 확인 중…",
      unconfigured: "이 빌드에는 푸시가 구성되어 있지 않습니다.",
      unavailable: "이 bex 서버에서는 푸시 전송이 비활성화되어 있습니다.",
      disabled: "꺼짐",
      denied: "권한이 거부됨",
      revoked: "시스템 설정에서 권한이 해제되었습니다",
      enabling: "사용 설정 중…",
      enabled: "켜짐",
      offline: "오프라인 — 다시 연결되면 등록이 복구됩니다",
      error: "등록을 완료하지 못했습니다",
    },
  },
  status: {
    overview: "리소스 상태",
    healthy: "정상",
    review: "확인 필요",
    unknown: "알 수 없음",
    title: "상태",
    body: "서비스를 확인하고 주의가 필요한 항목을 찾아보세요.",
  },
  usageGlance: {
    title: "이번 달 누적 사용량",
    states: {
      complete: "전체 데이터",
      partial: "일부 데이터",
      unknown: "범위 미확인",
      unavailable: "사용할 수 없음",
      "healthy-empty": "전체 데이터 · 사용량 없음",
    },
    meters: {
      instance_seconds: "컴퓨팅",
      cron_instance_seconds: "Cron Job 컴퓨팅",
      plan_fee_microusd: "요금제 월 요금",
      plan_fee_waived_microusd: "면제된 요금제 요금(서비스 및 활동 없음)",
      cron_minimum_microusd: "Cron Job 최소 요금",
      egress_bytes: "대역폭",
      build_seconds: "빌드 시간",
      storage_gb_seconds: "사용된 데이터스토어 스토리지",
      storage_capacity_gb_seconds: "데이터스토어 스토리지",
      disk_gb_seconds: "디스크",
      custom_domain_seconds: "플랜 초과 사용자 지정 도메인",
      object_storage_gb_seconds: "오브젝트 스토리지",
      object_storage_ingress_bytes: "오브젝트 스토리지 인바운드 대역폭",
      object_storage_egress_bytes: "오브젝트 스토리지 아웃바운드 대역폭",
      sandbox_compute_seconds: "샌드박스 컴퓨팅",
      sandbox_cpu_seconds: "샌드박스 CPU",
      sandbox_memory_gb_seconds: "샌드박스 메모리",
      sandbox_snapshot_gb_seconds: "샌드박스 스냅샷 스토리지",
      agent_model_cost_microusd: "모델 사용량",
      agent_model_input_tokens: "입력 토큰",
      agent_model_output_tokens: "출력 토큰",
      agent_model_cache_read_tokens: "캐시 읽기 토큰",
      agent_model_cache_write_tokens: "캐시 쓰기 토큰",
    },
    otherMeter: "기타 사용량",
    sources: {
      instance: "컴퓨팅",
      build: "빌드 시간",
      storage: "데이터스토어 스토리지",
      disk: "디스크",
      sandbox: "샌드박스",
      http: "HTTP 응답",
      websocket: "WebSocket 응답",
      direct: "서비스 발신",
      postgres: "Postgres 대역폭",
      key_value: "Key Value 대역폭",
      other: "기타 소스",
    },
    units: {
      hours: "%{value} 시간",
      minutes: "%{value} 분",
      gbHours: "%{value} GB·시간",
      cpuHours: "%{value} CPU·시간",
      vcpuHours: "%{value} vCPU·시간",
      bytes: "%{value} B",
      kilobytes: "%{value} KB",
      megabytes: "%{value} MB",
      gigabytes: "%{value} GB",
      terabytes: "%{value} TB",
    },
    empty: "이번 달에는 아직 사용량이 없습니다.",
    noEvidence: "사용량 합계를 아직 확인할 수 없습니다.",
    through: "%{time}까지 측정됨",
    degraded: "일부 사용량 소스가 지연되고 있습니다: %{sources}",
    refreshUnavailable:
      "새로 고칠 수 없습니다. 마지막으로 받은 합계를 표시합니다.",
    loading: "이번 달 누적 사용량을 불러오는 중…",
  },
  activity: {
    explore: "서비스 활동 살펴보기",
    title: "활동",
    body: "서비스를 선택하여 배포, 이벤트, 메트릭, 읽기 전용 실시간 로그를 확인하세요.",
    bodyWithoutLogs: "서비스를 선택하여 배포, 이벤트, 메트릭을 확인하세요.",
    bodyState: "서비스를 선택하여 현재 상태를 확인하세요.",
    noServices: "서비스 없음",
    noServicesBody: "서비스는 dashboard.bex.co에서 만들면 여기에 표시됩니다.",
    timelineTitle: "배포 및 이벤트",
    deploy: "배포",
    rollbackTo: "%{deploy}(으)로 롤백",
    empty: "아직 배포나 이벤트가 없습니다.",
    loadMore: "이전 활동 불러오기",
  },
  resources: {
    search: "리소스 검색",
    clearSearch: "검색 지우기",
    resetFilters: "필터 지우기",
    noMatches: "일치하는 리소스 없음",
    service: "서비스",
    unknownStatus: "알 수 없음",
    updatedAt: "%{time}에 업데이트됨",
    waitingForUpdate: "첫 업데이트를 기다리는 중",
    filterLabel: "유형별 리소스 필터",
    filters: {
      all: "전체",
      service: "서비스",
      database: "Postgres",
      keyValue: "Key Value",
    },
    partialError:
      "일부 리소스 데이터를 새로 고치지 못했습니다. 표시된 데이터가 오래되었을 수 있습니다.",
    loadError: "리소스를 불러오지 못했습니다. 아래로 당겨 다시 시도하세요.",
    loading: "리소스 상태를 불러오는 중…",
    emptyTitle: "리소스 없음",
    emptyBody:
      "서비스와 데이터베이스는 dashboard.bex.co에서 만들면 여기에 표시됩니다.",
    emptyFilter: "이 필터와 일치하는 리소스가 없습니다.",
    ungrouped: "워크스페이스 리소스",
    resourceAccessibility: "%{name}, %{type}, 상태 %{status}",
  },
  service: {
    title: "서비스",
    overview: "현재 상태",
    replicas: "인스턴스",
    instancesSuspended: "0 (재개 시 %{n})",
    instancesSleeping: "0 (깨어나면 %{n})",
    revision: "리비전",
    latestDeploy: "최근 배포",
    partialError:
      "일부 서비스 정보를 새로 고치지 못했습니다. 표시된 데이터가 오래되었을 수 있습니다.",
    loadError: "서비스 정보를 불러오지 못했습니다.",
    notFoundTitle: "서비스를 찾을 수 없습니다",
    notFoundBody:
      "이 서비스가 이 워크스페이스에 존재하지 않거나 접근 권한이 없습니다.",
  },
  cron: {
    title: "Cron 실행 기록",
    description: "서버에서 가져온 최근 실행 내역과 시간입니다.",
    replacesRun: " 지금 실행하면 현재 진행 중인 실행이 대체됩니다.",
    runNow: "지금 실행",
    endsRun: "진행 중인 실행(%{run})이 취소됩니다.",
    cancelCurrent: "현재 실행 취소",
    suspended:
      "이 서비스가 일시 중지된 동안에는 지금 실행을 사용할 수 없습니다. 이미 진행 중인 실행은 취소할 수 있습니다.",
    refreshRequired:
      "이전 작업이 이미 반영되었을 수 있습니다. 다른 작업을 확인하기 전에 기록을 먼저 새로 고치세요.",
    refresh: "실행 기록 새로 고침",
    refreshing: "새로 고치는 중…",
    loadError: "Cron 실행 기록을 불러오지 못했습니다.",
    refreshError:
      "새로 고치지 못했습니다. 이전에 불러온 실행 기록을 표시합니다.",
    empty: "아직 Cron 실행 내역이 없습니다.",
    loadMore: "이전 실행 불러오기",
    started: "시작: %{time}",
    finished: "종료: %{time}",
    duration: "소요 시간: %{duration}",
    notStarted: "보고되지 않음",
    status: {
      inProgress: "진행 중",
      succeeded: "성공",
      failed: "실패",
      canceled: "취소됨",
      unknown: "알 수 없음",
    },
    feedback: {
      ambiguous:
        "확인된 결과 없이 응답이 종료되었습니다. 다른 작업을 검토하고 확인하기 전에 실행 기록을 새로 고치세요.",
      convergenceTimeout:
        "서버가 작업을 수락했지만 폴링이 끝나기 전에 실행 기록이 일치하지 않았습니다. 다른 작업을 하기 전에 기록을 새로 고치세요.",
    },
  },
  // The server's own words; tokenLabel falls back to a readable token.
  vocabulary: {
    status: {
      running: "실행 중",
      available: "사용 가능",
      live: "라이브",
      succeeded: "성공",
      successful: "성공",
      failed: "실패",
      unavailable: "사용 불가",
      error: "오류",
      recovery_failed: "복구 실패",
      build_failed: "빌드 실패",
      pre_deploy_failed: "사전 배포 실패",
      update_failed: "배포 실패",
      unsuccessful: "실패",
      creating: "생성 중",
      pending: "대기 중",
      building: "빌드 중",
      deploying: "배포 중",
      deleting: "삭제 중",
      recovery_in_progress: "복구 진행 중",
      config_restart: "다시 시작 중",
      upgrading: "업그레이드 중",
      suspended: "일시 중지됨",
      created: "생성됨",
      queued: "대기열에 있음",
      build_in_progress: "빌드 진행 중",
      pre_deploy_in_progress: "사전 배포 진행 중",
      update_in_progress: "배포 진행 중",
      canceled: "취소됨",
      deactivated: "비활성화됨",
      hibernated: "절전 중",
    },
    serviceType: {
      web_service: "웹 서비스",
      private_service: "비공개 서비스",
      background_worker: "백그라운드 워커",
      cron_job: "크론 작업",
      static_site: "정적 사이트",
      build_source: "빌드 소스",
    },
    prState: {
      open: "열림",
      merged: "병합됨",
      closed: "닫힘",
    },
  },
  metrics: {
    cores: "%{value} 코어",
    title: "메트릭 스냅샷",
    window: "최근 1시간 · 30초마다 새로 고침",
    cpu: "CPU",
    memory: "메모리",
    network: "아웃바운드 네트워크",
    loading: "%{metric} 불러오는 중",
    unavailable: "메트릭 소스가 구성되어 있지 않습니다.",
    error: "이 메트릭을 불러오지 못했습니다.",
    refreshError: "새로 고치지 못했습니다. 마지막으로 불러온 값을 표시합니다.",
    partial: "일부 샘플만 있습니다. 가장 최근의 유효한 값을 표시합니다.",
    degraded: "실제보다 적게 집계되었을 수 있습니다: %{sources}",
    noData: "이 기간에는 샘플이 없습니다.",
    lastSample: "마지막 샘플: %{time}",
    current: "현재 %{value}",
    samples: "최근 1시간 샘플 %{points}개",
  },
  events: {
    unknown: "이벤트: %{type}",
    noType: "알 수 없는 유형",
    by: "%{person}님",
    byYou: "내가 실행",
    branchTransition: "브랜치 %{from} → %{to}",
    countTransition: "인스턴스 %{from} → %{to}",
    reason: "사유: %{reason}",
    reasons: {
      superseded: "더 최신 배포가 이 배포를 대체했습니다.",
      image_pull_backoff: "런타임이 구성된 이미지를 가져오지 못했습니다.",
      readiness_failed: "실행 중인 인스턴스가 헬스 체크에 실패했습니다.",
      root_directory: "서비스의 루트 디렉터리와 일치하는 변경 파일이 없습니다.",
      build_filter: "변경된 파일이 서비스의 빌드 필터를 통과하지 못했습니다.",
      skip_phrase: "커밋 메시지에서 이 배포를 건너뛰도록 요청했습니다.",
      non_zero_exit: "실행이 상태 코드 %{exitCode}(으)로 종료되었습니다.",
      oom_killed: "실행 중 메모리가 부족하여 중지되었습니다.",
      early_exit:
        "인스턴스의 프로세스가 종료되어 다시 시작되었습니다. 서비스는 계속 실행 중이어야 합니다.",
      disk_restore_failed:
        "스냅샷에서 디스크를 복원하지 못해 서비스가 중지되었습니다.",
      health_check_restart:
        "인스턴스가 헬스 체크에 계속 실패하여 다시 시작되었습니다.",
      evicted: "실행이 완료되기 전에 노드에서 축출되었습니다.",
      timed_out: "실행이 12시간 제한에 도달하여 중지되었습니다.",
      retries_exhausted: "모든 재시도에 실패했습니다.",
      instance: {
        non_zero_exit:
          "인스턴스의 프로세스가 상태 코드 %{exitCode}(으)로 종료되어 다시 시작되었습니다.",
        oom_killed:
          "인스턴스의 메모리(%{memory} 제한)가 부족하여 다시 시작되었습니다.",
        readiness_failed_result:
          "실행 중인 인스턴스가 헬스 체크에 실패했습니다: %{result}.",
        oom_killed_no_limit:
          "인스턴스의 메모리가 부족하여 다시 시작되었습니다.",
        evicted: "인스턴스가 축출되어 교체되었습니다.",
        evicted_reason: "인스턴스가 축출되어 교체되었습니다. %{result}",
        health_check_restart_result:
          "인스턴스가 헬스 체크에 계속 실패하여 다시 시작되었습니다. 마지막 결과: %{result}.",
        health_check_restart_137:
          "종료 코드 137 (SIGKILL): 반복된 헬스 체크 실패로 다시 시작될 때 인스턴스가 정상적으로 종료되지 않았습니다.",
        health_check_restart_exit:
          "다시 시작될 때 프로세스가 상태 %{exitCode}(으)로 종료되었습니다.",
      },
      build: {
        oom_killed: "빌드의 메모리가 부족했습니다(%{memory} 한도).",
        oom_killed_no_limit: "빌드의 메모리가 부족했습니다.",
      },
      job: {
        non_zero_exit: "작업이 상태 코드 %{exitCode}(으)로 종료되었습니다.",
        oom_killed: "작업의 메모리(%{memory} 제한)가 부족하여 중지되었습니다.",
        oom_killed_no_limit: "작업의 메모리가 부족하여 중지되었습니다.",
        evicted: "작업이 완료되기 전에 노드에서 축출되었습니다.",
        evicted_reason:
          "작업이 완료되기 전에 노드에서 축출되었습니다. %{result}",
        timed_out: "작업이 30일 제한에 도달하여 중지되었습니다.",
      },
    },
    types: {
      deploy_started: "배포 시작됨",
      deploy_ended: "배포 종료됨",
      zero_downtime_redeploy_started: "무중단 재배포 시작됨",
      zero_downtime_redeploy_ended: "무중단 재배포 종료됨",
      build_started: "빌드 시작됨",
      build_ended: "빌드 종료됨",
      pre_deploy_started: "사전 배포 시작됨",
      pre_deploy_ended: "사전 배포 종료됨",
      initial_deploy_hook_started: "초기 배포 훅 시작됨",
      initial_deploy_hook_ended: "초기 배포 훅 종료됨",
      image_pull_failed: "이미지 가져오기 실패",
      artifact_fetch_failed: "아티팩트 가져오기 실패",
      pipeline_minutes_exhausted: "파이프라인 시간 소진",
      cron_job_run_started: "Cron 실행 시작됨",
      cron_job_run_ended: "Cron 실행 완료됨",
      job_started: "작업 시작됨",
      job_run_ended: "작업 종료됨",
      job_canceled: "작업 취소됨",
      suspender_removed: "재개됨",
      suspender_added: "일시 중지됨",
      server_failed: "인스턴스 실패",
      server_hardware_failure: "하드웨어 장애",
      server_restarted: "서버 다시 시작됨",
      service_resumed: "서비스 재개됨",
      service_suspended: "서비스 일시 중지됨",
      service_hibernated: "서비스가 절전 상태가 됨",
      service_woken: "서비스가 절전에서 깨어남",
      server_available: "서비스 복구됨",
      service_disk_usage_high: "디스크 사용량 높음",
      service_disk_usage_recovered: "디스크 사용량 정상화",
      autoscaling_started: "자동 확장 시작됨",
      autoscaling_ended: "자동 확장 종료됨",
      autoscaling_config_changed: "자동 확장 구성 변경됨",
      instance_count_changed: "인스턴스 수 변경됨",
      branch_changed: "브랜치 변경됨",
      branch_deleted: "브랜치 삭제됨",
      commit_ignored: "커밋 무시됨",
      plan_changed: "인스턴스 유형 변경됨",
      maintenance_mode_enabled: "유지 보수 모드 구성 변경됨",
      maintenance_mode_uri_updated: "유지 보수 모드 URI 업데이트됨",
      edge_cache_enabled: "엣지 캐시 활성화됨",
      edge_cache_disabled: "엣지 캐시 비활성화됨",
      edge_cache_purged: "엣지 캐시 삭제됨",
      env_vars_changed: "환경 변수 변경됨",
      service_environment_changed: "환경 구성 변경됨",
      service_moved: "서비스 이동됨",
      env_group_linked: "환경 그룹 연결됨",
      env_group_unlinked: "환경 그룹 연결 해제됨",
      auto_deploy_enabled: "자동 배포 업데이트됨",
      auto_deploy_disabled: "자동 배포 업데이트됨",
      auto_deploy_changed: "자동 배포 업데이트됨",
      idle_timeout_changed: "유휴 시간 제한 업데이트됨",
      root_directory_changed: "빌드 및 배포 설정 변경됨",
      dockerfile_path_changed: "빌드 및 배포 설정 변경됨",
      docker_context_changed: "빌드 및 배포 설정 변경됨",
      port_changed: "포트 변경됨",
      build_filter_changed: "빌드 및 배포 설정 변경됨",
      commands_changed: "빌드 및 배포 설정 변경됨",
      source_changed: "빌드 및 배포 설정 변경됨",
      artifact_source_changed: "빌드 소스 변경됨",
      display_name_changed: "표시 이름 변경됨",
      pre_deploy_command_changed: "빌드 및 배포 설정 변경됨",
      max_shutdown_delay_changed: "빌드 및 배포 설정 변경됨",
      publish_path_changed: "Static Site 설정 변경됨",
      routes_changed: "Static Site 설정 변경됨",
      headers_changed: "Static Site 설정 변경됨",
      custom_domain_added: "사용자 지정 도메인 추가됨",
      custom_domain_removed: "사용자 지정 도메인 제거됨",
      custom_domain_verified: "사용자 지정 도메인 확인됨",
      disk_created: "디스크 생성됨",
      disk_updated: "디스크 업데이트됨",
      disk_deleted: "디스크 삭제됨",
      disk_snapshot_restored: "디스크 스냅샷 복원됨",
      deploy_hook_regenerated: "빌드 및 배포 설정 변경됨",
      notify_on_fail_changed: "실패 알림 업데이트됨",
      subdomain_policy_changed: "플랫폼 서브도메인 업데이트됨",
      ip_allow_list_changed: "서비스 설정 변경됨",
    },
  },
  deploys: {
    reasons: {
      http_port_waiting:
        "컨테이너가 시작되기를 기다린 후 HTTP 포트를 감지합니다",
      http_port_detecting: "컨테이너의 HTTP 포트를 감지하는 중입니다",
      http_port_limit:
        "감지된 HTTP 포트가 서비스의 75개 포트 한도를 초과합니다. PORT를 명시적으로 설정하세요",
      http_port_detected:
        "%{port} 포트에서 HTTP를 감지하여 해당 포트로 서비스합니다",
      http_port_not_answering:
        "%{port} 포트가 연결은 수락했지만 아직 HTTP에 응답하지 않습니다. 컨테이너가 시작되는 동안 계속 검색합니다",
      http_port_none_yet:
        "아직 HTTP에 응답하는 포트가 없습니다. 컨테이너가 시작되는 동안 계속 검색합니다",
      http_port_fallback:
        "HTTP에 응답하는 포트가 없어 대체 포트 %{port}을(를) 사용합니다. HTTP 리스너가 다른 포트에 바인딩되어 있다면 PORT를 해당 포트로 설정하세요",
      http_port_localhost_only:
        "0.0.0.0에서 열린 포트가 감지되지 않았지만 localhost에 열린 포트가 있습니다(%{ports}). 서버를 호스트 0.0.0.0에 바인딩하세요. 컨테이너가 시작되는 동안 계속 검색합니다",
      http_port_none_http:
        "0.0.0.0에 열린 포트가 있지만(%{ports}) 아직 HTTP에 응답하는 포트가 없습니다. 컨테이너가 시작되는 동안 계속 검색합니다. 서비스가 공개 HTTP 트래픽을 받을 필요가 없다면 Private Service를 대신 만드세요",
      image_not_found:
        "레지스트리에서 %{image} 이미지를 찾을 수 없습니다. 저장소 또는 태그가 존재하지 않습니다. 이미지 URL과 태그를 확인하거나, 존재하는 다이제스트로 배포하세요",
      image_credential_refused:
        "%{host}이(가) %{image} 이미지에 대한 이 서비스의 레지스트리 자격 증명을 거부했습니다(HTTP %{status}). 자격 증명의 사용자 이름과 토큰을 확인하거나, 공개 이미지를 익명으로 가져오려면 이 서비스에서 자격 증명을 제거하세요",
      image_access_refused:
        "레지스트리가 %{image} 이미지에 대한 액세스를 거부했습니다. 비공개 이미지라면 이 서비스에 %{host}의 레지스트리 자격 증명을 추가하세요",
      image_source_credential_refused:
        "%{host}이(가) %{image} 이미지에 대한 이 서비스의 빌드 소스 레지스트리 자격 증명을 거부했습니다(HTTP %{status}). 자격 증명의 사용자 이름과 토큰을 확인하거나, 공개 이미지를 익명으로 가져오려면 빌드 소스에서 자격 증명을 제거하세요",
      image_source_access_refused:
        "레지스트리가 %{image} 이미지에 대한 액세스를 거부했습니다. 비공개 이미지라면 이 서비스의 빌드 소스에 %{host}의 레지스트리 자격 증명을 추가하세요",
      image_read_refused:
        "레지스트리가 %{image} 이미지 읽기를 거부했습니다(HTTP %{status}). 이미지 URL과 태그를 확인하세요",
      image_registry_unreachable:
        "레지스트리 %{host}가 %{minutes}분 동안 %{image} 이미지 읽기에 응답하지 않았습니다. 잠시 기다렸다가 다시 배포하거나 레지스트리 제공업체의 상태 페이지를 확인하세요",
      image_registry_unavailable:
        "레지스트리 %{host}를 사용할 수 없어 %{image} 이미지를 제공하지 못했습니다. 잠시 기다렸다가 다시 배포하거나 레지스트리 제공업체의 상태 페이지를 확인하세요",
      image_registry_rate_limited:
        "레지스트리 %{host}가 요청 한도 때문에 %{image} 이미지 pull을 거부했습니다(HTTP 429). 요청 한도가 초기화될 때까지 기다리거나, 한도가 더 높은 계정의 레지스트리 자격 증명을 사용하거나, 이미지를 다른 레지스트리로 미러링하세요",
      image_pull_internal_retrying:
        "코드나 설정의 문제가 아니라 내부 시스템 오류 때문에 %{image} 이미지를 pull하지 못했습니다. pull을 다시 시도합니다",
      image_pull_internal_failed:
        "코드나 설정의 문제가 아니라 내부 시스템 오류 때문에 %{image} 이미지를 pull하지 못했습니다. 다시 배포하여 재시도하세요",
      image_too_large:
        "%{image} 이미지의 압축 크기가 %{size} GB로, 이미지 압축 크기 한도인 10 GB를 초과합니다. 멀티 스테이지 빌드나 더 작은 베이스 이미지 등으로 이미지 크기를 줄인 뒤 다시 배포하세요",
      image_platform_unsupported:
        "%{image} 이미지는 서비스가 실행되는 플랫폼인 %{platform}용으로 빌드되지 않았습니다. docker build --platform %{platform} 등으로 이 플랫폼용으로 빌드하고 푸시한 뒤 다시 배포하세요",
      image_unreadable:
        "%{image} 이미지를 읽을 수 없습니다: %{cause}. 이미지와 레지스트리를 확인하고, 이미지가 손상되었다면 다시 푸시한 뒤 다시 배포하세요",
      image_user_unknown:
        "%{image} 이미지에 설정된 사용자 %{user}을(를) 이미지의 /etc/passwd 또는 /etc/group에서 찾을 수 없습니다. USER를 숫자 uid:gid 또는 이미지에 정의된 사용자로 설정한 뒤 다시 배포하세요",
      image_unavailable_serving:
        "%{cause}. 실행 중인 인스턴스에는 영향이 없지만, 재시작이나 스케일 업처럼 이미지를 다시 pull하는 작업은 이미지에 다시 접근할 수 있을 때까지 실패합니다",
      build_timed_out:
        "빌드가 허용 시간 내에 끝나지 않았습니다. 빌드 로그를 확인하세요",
      build_out_of_memory:
        "코드를 빌드하는 동안 메모리가 부족했습니다(%{memory} 초과 사용). 빌드의 메모리 사용량을 줄이세요: 타입 검사처럼 빌드에 필요 없는 작업을 빌드 밖으로 옮기거나, NODE_OPTIONS=--max-old-space-size로 Node.js 빌드의 힙을 제한하세요",
      pre_deploy_timed_out:
        "사전 배포 명령이 허용 시간 내에 끝나지 않았습니다. 사전 배포 로그를 확인하세요",
      health_timed_out:
        "배포가 헬스 체크 허용 시간 내에 정상 상태가 되지 않았습니다. 서비스 로그를 확인하세요",
      startup_out_of_memory:
        "시작하는 동안 인스턴스의 메모리가 부족했습니다(컴퓨팅 플랜의 %{memory} 한도, 종료 코드 %{code}) — 메모리 사용량을 줄이거나 더 큰 컴퓨팅 플랜을 선택하세요",
      startup_crash_restarting:
        "컨테이너가 시작 직후 종료되어 반복해서 재시작하고 있습니다(마지막 종료 코드 %{code}) — 서비스 로그에서 크래시 출력을 확인하세요.%{hint}",
      startup_crash_stopped:
        "컨테이너가 시작 직후 종료되었고 해당 인스턴스는 중지되었습니다(마지막 종료 코드 %{code}) — 서비스 로그에서 크래시 출력을 확인하세요.%{hint}",
      startup_early_exit_restarting:
        '컨테이너가 시작 직후 종료되어 반복해서 재시작하고 있습니다(마지막 종료 코드 0): 프로세스가 "성공적으로" 종료되었지만 너무 일찍 종료되었습니다. 서비스는 계속 실행되며 SIGTERM을 받기 전에는 종료되면 안 됩니다. 작업을 마치면 끝나는 작업에는 Cron Job을 사용하세요. 서비스 로그에서 종료된 이유를 확인하세요.%{hint}',
      startup_early_exit_stopped:
        '컨테이너가 시작 직후 종료되었고 해당 인스턴스는 중지되었습니다(마지막 종료 코드 0): 프로세스가 "성공적으로" 종료되었지만 너무 일찍 종료되었습니다. 서비스는 계속 실행되며 SIGTERM을 받기 전에는 종료되면 안 됩니다. 작업을 마치면 끝나는 작업에는 Cron Job을 사용하세요. 서비스 로그에서 종료된 이유를 확인하세요.%{hint}',
      start_program_missing:
        '컨테이너를 시작할 수 없습니다: 시작 프로그램 "%{program}"이(가) 이 이미지에 없습니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령과 이미지의 엔트리포인트를 확인하세요.',
      start_program_not_executable:
        '컨테이너를 시작할 수 없습니다: 시작 프로그램 "%{program}"은(는) 이 이미지에서 실행할 수 없는 파일입니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령과 이미지의 엔트리포인트를 확인하세요.',
      start_program_not_executed:
        '컨테이너를 시작할 수 없습니다: 컨테이너 런타임이 시작 프로그램 "%{program}"을(를) 실행하지 못했습니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령과 이미지의 엔트리포인트를 확인하세요.',
      start_shell_missing:
        '컨테이너를 시작할 수 없습니다: 시작 프로그램 "%{program}"이(가) 이 이미지에 없습니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령은 %{program} -c를 통해 실행됩니다. Docker 명령을 지워 이미지의 기본 프로그램을 사용하거나 %{program}이(가) 포함된 이미지를 사용하세요.',
      start_shell_not_executable:
        '컨테이너를 시작할 수 없습니다: 시작 프로그램 "%{program}"은(는) 이 이미지에서 실행할 수 없는 파일입니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령은 %{program} -c를 통해 실행됩니다. Docker 명령을 지워 이미지의 기본 프로그램을 사용하거나 %{program}이(가) 포함된 이미지를 사용하세요.',
      start_shell_not_executed:
        '컨테이너를 시작할 수 없습니다: 컨테이너 런타임이 시작 프로그램 "%{program}"을(를) 실행하지 못했습니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령은 %{program} -c를 통해 실행됩니다. Docker 명령을 지워 이미지의 기본 프로그램을 사용하거나 %{program}이(가) 포함된 이미지를 사용하세요.',
      start_environment_too_large:
        '컨테이너를 시작할 수 없습니다: 환경이 너무 커서 "%{program}"을(를) 시작할 수 없습니다. 변수 하나는 최대 128 KiB, 전체 환경은 약 2 MiB까지 가능합니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. 큰 값을 시크릿 파일로 옮기거나 환경 그룹의 연결을 해제하세요.',
      start_could_not_launch:
        "컨테이너를 시작할 수 없습니다: 컨테이너 런타임이 시작 프로그램을 실행하지 못했습니다. 프로그램이 실행되지 않았으므로 로그에 애플리케이션 출력이 없습니다. Docker 명령과 이미지의 엔트리포인트를 확인하세요.",
      probe_http_waiting:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. %{port} 포트의 GET %{path} 요청입니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.%{hint}",
      probe_http_waiting_restarted:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. %{port} 포트의 GET %{path} 요청입니다. 라이브니스 체크가 이미 컨테이너를 %{restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.%{hint}",
      probe_http_failed:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. %{port} 포트의 GET %{path} 요청입니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.%{hint}",
      probe_http_failed_restarted:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. %{port} 포트의 GET %{path} 요청입니다. 라이브니스 체크가 이미 컨테이너를 %{restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.%{hint}",
      probe_tcp_waiting:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. %{port} 포트로의 TCP 연결입니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 해당 포트에서 수신 대기 중인지만 확인합니다.%{hint}",
      probe_tcp_waiting_restarted:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. %{port} 포트로의 TCP 연결입니다. 라이브니스 체크가 이미 컨테이너를 %{restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 해당 포트에서 수신 대기 중인지만 확인합니다.%{hint}",
      probe_tcp_failed:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. %{port} 포트로의 TCP 연결입니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 해당 포트에서 수신 대기 중인지만 확인합니다.%{hint}",
      probe_tcp_failed_restarted:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. %{port} 포트로의 TCP 연결입니다. 라이브니스 체크가 이미 컨테이너를 %{restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 해당 포트에서 수신 대기 중인지만 확인합니다.%{hint}",
      rollout_deadline_exceeded:
        "롤아웃이 진행 제한 시간 내에 정상 상태가 되지 않았습니다",
      pre_deploy_window_exceeded:
        "사전 배포 명령이 %{minutes}분 제한 시간 내에 끝나지 않았습니다. 사전 배포 로그를 확인하세요",
      pre_deploy_out_of_memory:
        "사전 배포 명령의 메모리가 부족했습니다(종료 코드 %{code}). 사전 배포 로그를 확인하세요",
      pre_deploy_exited:
        "사전 배포 명령이 종료 코드 %{code}(으)로 종료되었습니다. 사전 배포 로그를 확인하세요",
      pre_deploy_failed:
        "사전 배포 명령이 실패했습니다. 사전 배포 로그를 확인하세요",
      pre_deploy_could_not_launch:
        "사전 배포 명령을 시작할 수 없습니다. 컨테이너 런타임이 프로그램을 실행하지 못했으며, 프로그램이 실행되지 않았으므로 사전 배포 로그가 없습니다",
      pre_deploy_program_missing:
        '사전 배포 명령을 시작할 수 없습니다: 프로그램 "%{program}"이(가) 이 이미지에 없습니다. 프로그램이 실행되지 않았으므로 사전 배포 로그가 없습니다',
      pre_deploy_program_not_executable:
        '사전 배포 명령을 시작할 수 없습니다: 프로그램 "%{program}"은(는) 이 이미지에서 실행할 수 없는 파일입니다. 프로그램이 실행되지 않았으므로 사전 배포 로그가 없습니다',
      pre_deploy_program_not_executed:
        '사전 배포 명령을 시작할 수 없습니다: 컨테이너 런타임이 "%{program}"을(를) 실행하지 못했습니다. 프로그램이 실행되지 않았으므로 사전 배포 로그가 없습니다',
      build_never_started: "빌드가 시작되지 않았습니다: %{cause}",
      build_abandoned:
        "빌드가 허용 시간 내에 끝나지 않았으며, 이 서비스의 App 레코드를 읽을 수 없어 원인을 설명할 수 없습니다",
      deploy_abandoned:
        "배포가 허용 시간 내에 끝나지 않았으며, 이 서비스의 App 레코드를 읽을 수 없어 원인을 설명할 수 없습니다",
      platform_error:
        "코드나 설정의 문제가 아니라 플랫폼 오류 때문에 bex가 이 릴리스를 적용하지 못했습니다. 참조 번호 %{ref}와 함께 지원팀에 문의하세요",
      probe_other_waiting:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. 구성된 헬스 체크입니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.%{hint}",
      probe_other_waiting_restarted:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. 구성된 헬스 체크입니다. 라이브니스 체크가 이미 컨테이너를 %{restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.%{hint}",
      probe_other_failed:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. 구성된 헬스 체크입니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.%{hint}",
      probe_other_failed_restarted:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. 구성된 헬스 체크입니다. 라이브니스 체크가 이미 컨테이너를 %{restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 해당 경로가 서비스 자체 포트에서 2xx 또는 3xx 상태를 반환하는지 확인하세요.%{hint}",
      probe_open_port_waiting:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. 인스턴스에서 열려 있는 아무 포트로의 TCP 연결입니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 하나 이상의 포트에서 수신 대기 중인지만 확인합니다.%{hint}",
      probe_open_port_waiting_restarted:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 아직 성공하지 않아 롤아웃이 대기 중입니다. 인스턴스에서 열려 있는 아무 포트로의 TCP 연결입니다. 라이브니스 체크가 이미 컨테이너를 %{restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 하나 이상의 포트에서 수신 대기 중인지만 확인합니다.%{hint}",
      probe_open_port_failed:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. 인스턴스에서 열려 있는 아무 포트로의 TCP 연결입니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 하나 이상의 포트에서 수신 대기 중인지만 확인합니다.%{hint}",
      probe_open_port_failed_restarted:
        "컨테이너는 실행 중이지만 %{kind} 헬스 체크가 롤아웃 허용 시간 내에 성공하지 않아 배포가 실패했습니다. 인스턴스에서 열려 있는 아무 포트로의 TCP 연결입니다. 라이브니스 체크가 이미 컨테이너를 %{restarts}회 다시 시작했으므로, 단순히 느린 것이 아니라 체크가 실패하고 있습니다. 헬스 체크 경로가 설정되지 않아 TCP 연결로 확인하며, 이는 프로세스가 하나 이상의 포트에서 수신 대기 중인지만 확인합니다.%{hint}",
      hint_image_default_port:
        " 이미지가 TCP 포트를 선언하지 않아 기본값으로 사용한 %{port} 포트에서 TCP 연결을 수락하는 곳이 없습니다. 서버는 PORT(%{port})에 지정된 포트의 호스트 0.0.0.0에 바인딩해야 합니다.",
      hint_image_declared_ports:
        " 이미지에 선언된 TCP 포트(%{ports}) 중 주 포트로 선택된 %{port} 포트에서 TCP 연결을 수락하는 곳이 없습니다. 서버를 해당 포트 중 하나의 0.0.0.0에 바인딩하거나, PORT 환경 변수를 서버가 수신 대기하는 포트로 설정하세요.",
      hint_web_image_declared_ports:
        " 이미지에 선언된 TCP 포트(%{ports}) 중 주 포트로 선택된 %{port} 포트에서 TCP 연결을 수락하는 곳이 없습니다. 서버는 PORT(%{env})에 지정된 포트 또는 이미지에 선언된 포트 중 하나의 호스트 0.0.0.0에 바인딩해야 합니다.",
      hint_env_port_only:
        " 서비스의 PORT 환경 변수로 설정된 %{port} 포트에서 TCP 연결을 수락하는 곳이 없으며, 이미지는 다른 TCP 포트를 선언하지 않습니다. 서버를 %{port} 포트의 0.0.0.0에 바인딩하거나, PORT 환경 변수를 서버가 수신 대기하는 포트로 설정하세요.",
      hint_env_port_closed:
        " 서비스의 PORT 환경 변수로 설정된 %{port} 포트에서 TCP 연결을 수락하는 곳이 없습니다. 서버를 %{port} 포트의 호스트 0.0.0.0에 바인딩하거나, PORT 환경 변수를 서버가 수신 대기하는 포트로 변경하세요.",
      hint_last_result: " 마지막 결과: %{result}.",
      hint_configured_port_only:
        " 서비스에 구성된 포트로 설정된 %{port} 포트에서 TCP 연결을 수락하는 곳이 없으며, 이미지는 다른 TCP 포트를 선언하지 않습니다. 서버를 %{port} 포트의 0.0.0.0에 바인딩하거나, PORT 환경 변수를 서버가 수신 대기하는 포트로 설정하세요.",
      hint_env_port_declared:
        " 서비스의 PORT 환경 변수로 설정된 %{port} 포트에서 TCP 연결을 수락하는 곳이 없으며, 이미지는 TCP 포트(%{ports})를 선언하고 있습니다. PORT 환경 변수를 서버가 수신 대기하는 포트로 변경하거나, 제거하여 이미지의 포트를 사용하세요.",
      hint_configured_port_declared:
        " 서비스에 구성된 포트로 설정된 %{port} 포트에서 TCP 연결을 수락하는 곳이 없으며, 이미지는 TCP 포트(%{ports})를 선언하고 있습니다. PORT 환경 변수를 서버가 수신 대기하는 포트로 설정하세요.",
      hint_background_worker:
        " 서비스가 어떤 포트로도 트래픽을 받을 필요가 없다면 Background Worker를 대신 만드세요.",
      hint_no_http_discovered:
        " 시작 시 포트 검색에서 HTTP에 응답하는 포트가 없었습니다.",
      hint_listening: " 프로세스가 %{port} 포트에서 수신 대기 중입니다.",
      hint_listening_adopted:
        " 프로세스가 %{port} 포트에서 수신 대기 중이며, 서비스가 이제 이 포트를 사용합니다.",
      hint_listening_ports:
        " 프로세스가 %{port} 포트가 아니라 %{ports} 포트에서 수신 대기 중입니다. PORT 환경 변수를 HTTP를 처리하는 포트로 설정하세요.",
      hint_listening_primary:
        " 프로세스가 %{port} 포트에서 수신 대기 중이며, 서비스가 이제 이 포트를 주 포트로 사용합니다.",
      hint_no_open_port:
        " 인스턴스에서 열린 포트가 감지되지 않았습니다. 서버는 PORT(%{port})에 지정된 포트의 호스트 0.0.0.0에 바인딩해야 합니다.",
      hint_no_open_port_before:
        " 인스턴스에서 열린 포트가 감지되지 않았습니다. 서버는 PORT(%{port})에 지정된 포트의 호스트 0.0.0.0에 바인딩해야 합니다. 이전에는 %{previous} 포트에서 수신 대기했습니다.",
      hint_no_open_service_port:
        " 인스턴스에서 열린 포트가 감지되지 않았습니다. 서버는 서비스 포트(%{port})의 호스트 0.0.0.0에 바인딩해야 합니다.",
      hint_no_open_port_localhost:
        " 0.0.0.0에서 열린 포트가 감지되지 않았지만 localhost에 열린 포트가 있습니다(%{ports}). 서버는 PORT(%{port})에 지정된 포트의 호스트 0.0.0.0에 바인딩해야 합니다.",
      hint_no_open_http_port:
        " 0.0.0.0에 열린 포트가 있지만(%{ports}) HTTP에 응답하는 포트가 없습니다. 서버는 PORT(%{port})에 지정된 포트에서 HTTP를 제공해야 합니다. 서비스가 공개 HTTP 트래픽을 받을 필요가 없다면 Private Service를 대신 만드세요.",
      hint_reserved_port:
        " 프로세스가 예약 포트 %{reserved}에서 HTTP를 제공하고 있습니다. 대신 PORT(%{port})에 지정된 포트에서 0.0.0.0에 서버를 바인딩하세요. 예약 포트는 18012, 18013, 19099입니다.",
      hint_crash_port_bind:
        " 크래시가 포트 바인딩 문제라면: 프로세스는 $PORT(%{port})에서 수신 대기해야 합니다.",
      hint_early_exit_port:
        " 서버는 SIGTERM을 받을 때까지 $PORT(%{port})에서 계속 수신 대기해야 합니다.",
      queued_build_limit:
        "%{noun}에서 동시 빌드 %{active}/%{limit}개가 활성 상태입니다. 슬롯을 기다리는 중입니다",
      queued_cluster_full:
        "클러스터의 빌드 용량이 가득 찼습니다. 슬롯을 기다리는 중입니다",
      queued_slot_taken:
        "동시에 요청된 다른 디스패치가 마지막 빌드 슬롯을 차지했습니다. 슬롯을 기다리는 중입니다",
      queued_database:
        "빌드하기 전에 연결된 데이터베이스 %{database}을(를) 사용할 수 있을 때까지 기다리는 중입니다",
      queued_key_value:
        "빌드하기 전에 연결된 Key Value %{keyvalue}을(를) 사용할 수 있을 때까지 기다리는 중입니다",
      queued_service:
        "빌드하기 전에 연결된 서비스 %{service}이(가) 라이브 상태가 될 때까지 기다리는 중입니다",
      queued_datastore:
        "빌드하기 전에 연결된 데이터 저장소의 연결 정보를 기다리는 중입니다",
      waiting_database:
        "연결된 데이터베이스 %{database}을(를) 사용할 수 있을 때까지 기다리는 중입니다",
      waiting_key_value:
        "연결된 Key Value %{keyvalue}을(를) 사용할 수 있을 때까지 기다리는 중입니다",
      waiting_service:
        "연결된 서비스 %{service}이(가) 라이브 상태가 될 때까지 기다리는 중입니다",
      queued_build_credential:
        "레지스트리가 이 앱의 빌드 자격 증명을 수락하기를 기다리는 중입니다",
      queued_pull_credential:
        "레지스트리가 이 앱의 풀 자격 증명을 수락하기를 기다리는 중입니다",
      queued_capacity: "빌드 용량을 기다리는 중: %{detail}",
      queued_capacity_pod:
        "빌드 용량을 기다리는 중: 빌드 작업이 디스패치되었으며 빌드 파드가 생성되기를 기다립니다",
      queued_capacity_no_node:
        "빌드 용량을 기다리는 중: 아직 여유가 있는 빌드 노드가 없습니다",
      queued_capacity_short:
        "빌드 용량을 기다리는 중: 아직 여유가 있는 빌드 노드가 없습니다(%{resources} 여유 부족)",
    },
    reasonParams: {
      kind: { startup: "시작(startup)", readiness: "준비 상태(readiness)" },
      noun: { workspace: "워크스페이스" },
    },
  },
  datastores: {
    overview: "현재 상태",
    postgres: "Postgres",
    keyValue: "Key Value",
    plan: "요금제",
    id: "리소스 ID",
    loadError:
      "이 데이터스토어를 새로 고치지 못했습니다. 표시된 상태가 오래되었을 수 있습니다. 아래로 당겨 다시 시도하세요.",
    notFoundTitle: "데이터스토어를 찾을 수 없습니다",
    notFoundBody:
      "이 데이터스토어가 이 워크스페이스에 존재하지 않거나 접근 권한이 없습니다.",
  },
  dataCenter: {
    label: "데이터 센터",
    names: { fsn1: "팔켄슈타인, 독일" },
  },
  postgresInsights: {
    title: "Postgres 인사이트",
    connection: "데이터베이스 연결 가능 여부",
    capacity: "용량",
    logicalSize: "논리 데이터베이스 크기",
    diskUsed: "사용 중인 디스크",
    diskCapacity: "디스크 용량",
    connections: "연결",
    tables: "테이블 스캔 신호",
    tableSummary: "%{size} · seq %{sequential} · idx %{index} · dead %{dead}",
    noTableData: "반환된 테이블 관측 데이터가 없습니다.",
    sourceUnavailable: "이 인사이트 소스가 구성되어 있지 않습니다.",
    transportError: "이 인사이트 요청이 서버에 도달하지 못했습니다.",
    blocked: {
      suspended: "인사이트를 보려면 데이터베이스를 재개하세요.",
      starting: "데이터베이스를 사용할 수 있게 되면 인사이트가 표시됩니다.",
    },
    state: {
      loading: "확인 중",
      empty: "관측 데이터 없음",
      current: "최신",
      stale: "오래됨",
      degraded: "일부",
      suspended: "일시 중지됨",
      starting: "준비 중",
      "source-unavailable": "소스 사용 불가",
      "transport-error": "연결 오류",
    },
    connectionState: {
      loading: "데이터베이스 응답 확인 중…",
      empty: "데이터베이스 관측 데이터 없음",
      current: "데이터베이스가 응답했습니다",
      stale: "마지막 응답이 오래되었습니다",
      degraded: "확인이 일부만 완료되었습니다",
      suspended: "데이터베이스가 일시 중지되었습니다",
      starting: "데이터베이스가 아직 준비되지 않았습니다",
      "source-unavailable": "데이터베이스 인사이트 소스를 사용할 수 없습니다",
      "transport-error": "데이터베이스 확인이 서버에 도달하지 못했습니다",
    },
  },
  keyValueInsights: {
    title: "Key Value 인사이트",
    refreshing: "Key Value 인사이트 새로 고치는 중",
    window: "최근 1시간 · 30초마다 새로 고침",
    suspended: "인사이트를 보려면 Key Value 인스턴스를 재개하세요.",
    connectionHealth: "가용성(프로토콜 핑 아님)",
    storage: "사용 중인 스토리지 / 용량",
    noDisk:
      "무료 Key Value 인스턴스는 데이터를 디스크에 영구 저장하지 않습니다",
    memory: "사용 중인 메모리",
    connections: "연결된 클라이언트",
    health: {
      available: "사용 가능",
      creating: "생성 중",
      restarting: "다시 시작 중",
      unavailable: "사용 불가",
      suspended: "일시 중지됨",
      unknown: "알 수 없음",
    },
  },
  safeActions: {
    cardTitle: "안전한 작업",
    title: "작업 확인",
    message:
      "이 작업과 대상을 정확히 확인하세요. 앱은 변경 작업을 자동으로 재시도하지 않습니다.",
    serverConfirmation:
      "이 보호된 리소스에는 두 번째 확인이 필요합니다. 서버 확인 문구: %{confirmation}",
    autoDeployOff:
      "의도치 않은 배포를 막기 위해 이 서비스에서 자동 배포가 비활성화됩니다.",
    confirm: "확인",
    cancel: "취소",
    pending: "전송 중…",
    accepted: "서버가 작업을 수락했습니다. 새 상태를 기다리는 중…",
    noneAvailable: "현재 상태에서 사용할 수 있는 안전한 작업이 없습니다.",
    dismiss: "닫기",
    refreshFirst: "먼저 새로 고치기",
    actions: {
      triggerDeploy: "최신 버전 배포",
      cancelDeploy: "진행 중인 배포 취소",
      rollbackDeploy: "배포 롤백",
      restartService: "서비스 다시 시작",
      suspendService: "서비스 일시 중지",
      resumeService: "서비스 재개",
      restartDatabase: "Postgres 다시 시작",
      suspendDatabase: "Postgres 일시 중지",
      resumeDatabase: "Postgres 재개",
      suspendKeyValue: "Key Value 일시 중지",
      resumeKeyValue: "Key Value 재개",
    },
    feedback: {
      success:
        "서버가 작업을 수락했습니다. 업데이트된 상태는 서버에서 계속 새로 고쳐집니다.",
      acceptedUnverified:
        "서버가 작업을 수락했지만 이 API로는 작업이 완료되었는지 확인할 수 없습니다. 현재 상태를 계속 확인하세요.",
      authorizationDenied:
        "이 작업을 수행할 권한이 없습니다. 성공한 것으로 간주하지 않았습니다.",
      conflict:
        "리소스 상태가 변경되어 작업을 전송하지 않았습니다. 새로 고친 뒤 다시 검토하세요.",
      timeoutUnknown:
        "응답이 오지 않았으며 작업이 이미 반영되었을 수 있습니다. 다른 확인을 만들기 전에 서버 상태를 새로 고치세요.",
      auditPending: "작업은 반영되었지만 감사 결과가 아직 대기 중입니다.",
      auditUnavailable: "감사 상태를 사용할 수 없어 작업 결과가 불완전합니다.",
      failed:
        "작업에 실패했습니다. 현재 서버 상태는 로컬에서 변경되지 않았습니다.",
      canceled: "대기 중인 작업을 로컬에서 취소했습니다.",
    },
  },
  resourceActions: {
    blocked: {
      protectedConfirmation:
        "이 작업을 실행하려면 이 보호된 리소스에 대한 추가 확인이 필요합니다.",
      suspended:
        "리소스가 일시 중지된 동안에는 사용할 수 없습니다. 먼저 재개하세요.",
      alreadySuspended:
        "이 리소스는 이미 일시 중지되어 있으므로 일시 중지할 항목이 없습니다.",
      noActiveDeploy: "지금 취소할 진행 중인 배포가 없습니다.",
      noActiveRun: "지금 취소할 진행 중인 실행이 없습니다.",
      noEligibleRollbackTarget: "롤백 대상이 될 수 있는 이전 배포가 없습니다.",
      billingBlocked:
        "이 작업을 실행하기 전에 결제 문제를 해결해야 합니다. 대시보드에서 해결하세요.",
      notSuspended:
        "이 리소스는 일시 중지되어 있지 않으므로 재개할 항목이 없습니다.",
      expired:
        "무료 플랜이 만료되어 이 리소스는 일시 중단된 상태로 유지됩니다. 다시 시작하려면 유료 플랜으로 업그레이드하세요.",
      recoveryFailed:
        "이 데이터베이스의 복구가 실패했으므로 삭제할 때까지 이 상태로 유지됩니다. 삭제하고 새 복구를 시작하세요.",
      freeHoursExhausted:
        "이번 달 무료 인스턴스 시간을 모두 사용했으므로 이 서비스는 일시 중단된 상태로 유지됩니다. 무료 서비스는 다음 달에 재개되며, 지금 실행하려면 유료 플랜으로 업그레이드하세요.",
      bandwidthExhausted:
        "이번 달 플랜에 포함된 대역폭을 모두 사용했으므로 이 서비스는 일시 중단된 상태로 유지됩니다. 서비스는 다음 달에 재개되며, 지금 실행하려면 결제 수단을 추가하세요.",
      highEgress:
        "이 무료 웹 서비스가 공용 인터넷으로 비정상적으로 많은 트래픽을 보냈으므로 일시 중단된 상태로 유지됩니다. 실행하려면 컴퓨팅 플랜을 업그레이드하세요.",
      paidPlanRequired:
        "셸에 접근하려면 유료 컴퓨트 플랜이 필요합니다. 무료 서비스에서는 SSH와 셸을 사용할 수 없습니다.",
      scalePlanRequired:
        "웹 서비스와 정적 사이트의 인바운드 IP 규칙에는 Scale 플랜 이상이 필요합니다.",
      noRunningInstance:
        "이 서비스에는 아직 라이브 상태인 배포가 없습니다. 먼저 배포하거나, 진행 중인 배포가 라이브 상태가 될 때까지 기다리세요.",
      noSuccessfulBuild:
        "아직 성공한 빌드가 감지되지 않았습니다. 첫 번째 배포가 라이브 상태가 될 때까지 기다리세요.",
      buildSourceNotBuilt:
        "이 서비스의 빌드 소스가 아직 빌드되지 않았습니다. 먼저 빌드하세요.",
      diskAttached:
        "이 서비스에는 이미 디스크가 있습니다. 서비스에는 디스크를 하나만 연결할 수 있습니다.",
      multipleInstances:
        "영구 디스크가 연결된 서비스는 단일 인스턴스만 실행할 수 있습니다. 디스크를 추가하기 전에 인스턴스를 1개로 줄이세요.",
      autoscalingEnabled:
        "영구 디스크가 연결된 서비스에서는 자동 확장을 사용할 수 없습니다. 디스크를 추가하기 전에 자동 확장을 비활성화하세요.",
      diskRestoreInProgress:
        "이 디스크에 이미 스냅샷을 복원하고 있습니다. 복원이 끝날 때까지 기다리세요.",
      unavailable:
        "서버가 지금 이 작업을 확인하지 못했습니다. 다시 시도하세요.",
      generic: "서버가 지금 이 작업을 허용하지 않습니다. 다시 시도하세요.",
    },
  },
  sessions: {
    title: "에이전트 세션",
    body: "휴대폰에서 코딩 에이전트 작업을 할당하고 관리하세요.",
    gated: "ADR047 1단계가 필요합니다",
  },
  agentSessions: {
    heading: "내 에이전트를 한눈에",
    description:
      "진행 상황을 확인하고, 결과를 검토하거나, 새 작업을 시작하세요.",
    newShort: "새로 만들기",
    loading: "세션을 불러오는 중…",
    refreshError: "새로 고치지 못했습니다. 이전에 불러온 세션을 표시합니다.",
    unavailable: "세션을 불러오지 못했습니다. 다시 시도하세요.",
    loadMore: "더 보기",
    emptyTitle: "아직 에이전트 세션이 없습니다",
    emptyBody: "휴대폰에서 저장소에 코딩 에이전트 작업을 할당하세요.",
    phase: {
      creating: "시작 중",
      running: "실행 중",
      resuming: "재개 중",
      redispatching: "다시 배정 중",
      completed: "완료됨",
      failed: "실패",
      canceling: "취소 중",
      canceled: "취소됨",
      unknown: "알 수 없음",
    },
    composer: {
      new: "새 세션",
      title: "새 에이전트 세션",
      close: "닫기",
      repo: "저장소",
      agent: "에이전트",
      agentAuto: "자동",
      model: "모델",
      modelDefault: "%{model} (기본값)",
      sandbox: "샌드박스",
      sandboxOption: "%{name} · CPU %{cpu}코어, 메모리 %{memory}GB",
      sandboxDefault: "%{template} (기본값)",
      pickerDone: "완료",
      pickerCancel: "취소",
      searchRepo: "저장소 검색",
      searchEmpty: "일치하는 저장소 없음",
      prompt: "작업",
      promptPlaceholder: "무엇이든 요청하세요",
      submit: "작업 할당",
      submitted: "세션을 할당했습니다.",
      openSession: "세션 열기",
      reposError: "저장소를 불러오지 못했습니다.",
      noRepos:
        "아직 저장소가 없습니다. 데스크톱에서 bex GitHub App에 저장소 접근 권한을 부여하세요.",
      refreshError:
        "새로 고치지 못했습니다. 이전에 불러온 선택 항목을 표시합니다.",
      setupError:
        "설정을 불러오지 못했습니다. 연결 상태를 확인하고 다시 시도하세요.",
      setupTitle: "데스크톱에서 설정을 마무리하세요",
      needGithub: "풀 리퀘스트를 열려면 데스크톱에서 GitHub를 연결하세요.",
      needModelKey:
        "세션을 실행하려면 워크스페이스 관리자가 웹 대시보드의 워크스페이스 설정 → 에이전트에서 모델 제공업체 키를 추가해야 합니다.",
      notEnabledTitle: "에이전트 세션이 구성되지 않았습니다",
      notEnabled:
        "이 플랫폼에서는 클라우드 에이전트 세션이 활성화되지 않았습니다. 운영자에게 에이전트 세션 게이트웨이 구성을 요청하세요.",
      connectGithub: "GitHub 연결",
    },
    detail: {
      title: "세션",
      overview: "개요",
      phase: "단계",
      updated: "%{time}에 업데이트됨",
      unavailable: "이 세션을 사용할 수 없습니다.",
      notFoundTitle: "세션을 찾을 수 없습니다",
      notFoundBody:
        "이 세션이 이 워크스페이스에 존재하지 않거나 접근 권한이 없습니다.",
      failure: "실패",
      failureReasons: {
        AGENT_SESSION_STARTER_LOST_ACCESS:
          "이 턴을 시작한 사용자가 이 워크스페이스에서 더 이상 에이전트 턴을 시작할 수 없어 중지되었습니다. 개발자 또는 관리자가 메시지를 보내 계속할 수 있습니다.",
      },
      deliveryNote: "변경 사항이 완전히 전달되지 않았습니다",
      pullRequest: "풀 리퀘스트",
      draftPr: "초안 풀 리퀘스트",
      openPr: "GitHub에서 열기",
      cancel: "세션 취소",
      refreshError:
        "새로 고치지 못했습니다. 이전에 불러온 세션 세부 정보를 표시합니다.",
      stale:
        "세션 세부 정보가 오래되었을 수 있습니다. 아래로 당겨 새로 고치세요.",
    },
  },
  auth: {
    loadingTitle: "bex 여는 중",
    loadingBody: "보안 세션을 복원하는 중입니다.",
    signInTitle: "bex에 로그인",
    signInBody:
      "시스템 브라우저에서 계속하세요. 앱은 비밀번호나 MFA 응답을 절대 확인하지 않습니다.",
    signInAction: "안전하게 계속",
    signInError: "로그인을 완료하지 못했습니다. 다시 시도하세요.",
    signInOffline:
      "로그인을 완료하지 못했습니다. 연결 상태를 확인하고 다시 시도하세요.",
    signInUnsaved:
      "이 기기에 로그인 정보를 저장하지 못해 로그인이 종료되었습니다. 다시 시도하세요. 이 메시지가 다시 표시되면 기기를 다시 시작하세요.",
    signInExpired:
      "시간이 너무 오래 걸려 이 로그인이 종료되었습니다. 방금 가입했다면 계정은 이미 만들어져 있습니다. 그 계정으로 로그인하세요.",
    callbackTitle: "로그인 마무리 중",
    callbackBody: "세션을 보호하고 bex를 여는 중입니다.",
    expiredTitle: "세션에 연결이 필요합니다",
    expiredBody:
      "bex가 오프라인인 동안 액세스 토큰이 만료되었습니다. 다시 연결하여 안전하게 갱신하세요.",
    unansweredTitle: "세션을 갱신하지 못했습니다",
    unansweredBody:
      "서버가 세션을 확인하지 못했습니다. bex가 자동으로 다시 시도하며, 확인되면 다시 열립니다.",
    retry: "다시 시도",
    signOutUnconfirmed:
      "이 기기는 로그아웃되었지만 bex가 서버에 알리지 못했습니다. 다시 연결되면 자동으로 재시도합니다. 그 전에 앱을 닫는다면 dashboard.bex.co의 설정 → 연결된 에이전트에서 bex mobile의 접근 권한을 취소하세요.",
    signOut: "로그아웃",
  },
  invite: {
    title: "워크스페이스 초대",
    organizationTitle: "조직 초대",
    received: {
      title: "받은 초대",
      from: "%{inviter}님이 %{name}에 초대했습니다",
      to: "%{name}에 참여하도록 초대받았습니다",
      open: "워크스페이스로 이동",
    },
    loading: "이 기기에서 초대를 안전하게 보호하는 중입니다.",
    signInBody:
      "시스템 브라우저에서 이 초대를 받은 이메일 주소로 로그인한 뒤 여기로 돌아와 검토하세요.",
    signIn: "로그인하여 검토",
    notNow: "나중에",
    signInError:
      "로그인을 완료하지 못했습니다. 초대는 이 기기에 안전하게 보관되어 있으므로 다시 시도할 수 있습니다.",
    reading: "이 초대를 불러오는 중입니다.",
    readyBody:
      "수락하면 현재 bex 계정에 이 일회용 링크가 부여하는 접근 권한이 주어집니다. 초대를 받은 이메일 주소만 수락할 수 있습니다.",
    accept: "초대 수락",
    accepting: "이 초대를 한 번 수락하는 중입니다. 앱을 열어 두세요.",
    retryTitle: "초대가 확인되지 않았습니다",
    retry: "다시 수락해 보기",
    retryable: {
      transport:
        "bex가 결과를 확인하기 전에 응답이 종료되었습니다. 초대는 안전하게 보관되어 있으니 연결된 후 직접 다시 시도하세요.",
      unavailable:
        "bex를 일시적으로 사용할 수 없습니다. 초대는 안전하게 보관되어 있으니 연결된 후 직접 다시 시도하세요.",
    },
    acceptedTitle: "초대를 수락했습니다",
    acceptedBody: "%{name} 워크스페이스에 참여했습니다.",
    alreadyMember: "이미 %{name}의 멤버입니다.",
    refreshFailed:
      "초대를 수락했지만 워크스페이스 목록을 새로 고치지 못했습니다. 상태를 다시 열면 다시 시도합니다.",
    openWorkspace: "상태 열기",
    failedTitle: "초대를 사용할 수 없습니다",
    showWaiting: "대기 중인 초대 보기",
    empty: "대기 중인 초대가 없습니다. 초대 이메일의 링크를 여세요.",
    failures: {
      invalid: "이 초대 링크가 올바르지 않거나 더 이상 존재하지 않습니다.",
      expired:
        "이 초대가 만료되었습니다. 워크스페이스 관리자에게 다시 보내 달라고 요청하세요.",
      "already-accepted": "이 일회용 초대는 이미 수락되었습니다.",
      "plan-limit":
        "워크스페이스의 현재 요금제 또는 좌석 한도로는 이 초대를 수락할 수 없습니다. 관리자에게 문제를 해결하고 초대를 다시 보내 달라고 요청하세요.",
      "email-mismatch":
        "이 초대는 다른 이메일 주소로 전송되었습니다. 초대를 수락하려면 계정을 전환하세요.",
      "email-unverified":
        "dashboard.bex.co에서 계정의 이메일 주소를 인증한 다음 초대를 다시 여세요.",
      "guest-limit":
        "게스트는 이 조직에서 워크스페이스 하나에만 속할 수 있습니다. 조직 관리자에게 접근 권한 변경을 요청하세요.",
      authorization: "현재 계정으로는 이 초대를 수락할 권한이 없습니다.",
      "subject-changed":
        "로그인한 계정이 바뀌어 저장된 초대가 삭제되었습니다. 원래 계정으로 원본 링크를 다시 여세요.",
      failed:
        "bex가 이 초대를 거부했습니다. 멤버십이 부여된 것으로 간주하지 않았습니다.",
      storage:
        "이 기기에서 초대를 보호하거나 삭제하지 못했습니다. 앱은 수락을 시도하지 않습니다.",
    },
  },
  workspace: {
    current: "워크스페이스",
    choose: "워크스페이스 선택",
    lost: "이 계정은 더 이상 %{name}에 접근할 수 없습니다.",
    switchLabel: "워크스페이스 전환. 현재 워크스페이스: %{name}",
    confirm: "전환",
    cancel: "취소",
    offline:
      "오프라인입니다. 캐시된 테넌트 데이터 없이 현재 워크스페이스를 표시합니다.",
    loadingBody: "bex 워크스페이스 멤버십을 확인하는 중입니다.",
    switchingTitle: "워크스페이스 전환 중",
    switchingBody:
      "다음 워크스페이스를 열기 전에 이전 워크스페이스를 정리하는 중입니다.",
    emptyTitle: "아직 워크스페이스가 없습니다",
    emptyBody:
      "bex.co에서 워크스페이스에 참여하거나 새로 만든 뒤 다시 시도하세요.",
    errorTitle: "워크스페이스를 사용할 수 없습니다",
    errorBody: "bex가 워크스페이스를 불러오지 못했습니다. 다시 시도하세요.",
    offlineTitle: "워크스페이스에 연결이 필요합니다",
    offlineBody: "워크스페이스 데이터를 안전하게 불러오려면 다시 연결하세요.",
  },
  drawer: {
    openMenu: "메뉴 열기",
    openMenuHint: "워크스페이스와 계정을 표시합니다",
    menuLabel: "워크스페이스 및 계정 메뉴",
    opened: "메뉴가 열렸습니다",
    closeBackdrop: "메뉴 닫기",
    workspaces: "워크스페이스",
    workspaceRow: "%{name}, %{status}",
    noStatus: "역할 또는 요금제 없음",
    roles: {
      admin: "관리자",
      developer: "개발자",
      contributor: "기여자",
      viewer: "뷰어",
      billing: "결제 담당자",
    },
    plans: {
      hobby: "Hobby",
      pro: "Pro",
      scale: "Scale",
      enterprise: "Enterprise",
      free: "무료",
    },
    signedIn: "로그인됨",
    identityLoading: "계정을 불러오는 중…",
    identityOffline: "오프라인 — 계정 정보를 사용할 수 없습니다",
    identityUnavailable: "계정 정보를 사용할 수 없습니다",
    identityRetry: "다시 시도",
    identityAccessibility: "%{primary} %{secondary} 계정으로 로그인됨",
    logout: "로그아웃",
    logoutConfirmTitle: "로그아웃할까요?",
    logoutConfirmMessage: "워크스페이스를 관리하려면 다시 로그인해야 합니다.",
  },
  settings: {
    title: "설정",
    open: "설정 열기",
    close: "설정 닫기",
    colorScheme: "색상 테마",
    themeSystem: "시스템",
    themeLight: "라이트",
    themeDark: "다크",
    language: "언어",
    version: "버전 %{version}",
  },
  deepLink: {
    invalidTitle: "올바르지 않은 bex 링크",
    invalidBody: "이 링크에는 올바른 bex 리소스 식별자가 없습니다.",
    serviceTitle: "서비스",
    serviceBody: "서비스 관리 세부 정보는 다음 마일스톤에서 제공됩니다.",
    sessionTitle: "에이전트 세션",
    sessionBody: "세션 관리 세부 정보는 에이전트 운영과 함께 제공됩니다.",
  },
  logs: {
    title: "실시간 로그",
    description:
      "셸을 열지 않고도 최근 로그(%{types})를 확인하고 실시간 출력을 따라가세요.",
    open: "로그 확인",
    back: "서비스 정보로 돌아가기",
    searchLabel: "로그 검색",
    searchPlaceholder: "메시지 검색 또는 %{example}",
    pause: "일시 중지",
    follow: "따라가기",
    storeUnavailable:
      "이 로그 필터를 사용하려면 영구 로그 저장소가 필요합니다.",
    unavailable:
      "로그를 사용할 수 없습니다. 연결 상태를 확인하고 다시 시도하세요.",
    empty: "이 범위에는 로그 줄이 없습니다.",
    emptySearch: "이 범위에는 이 검색과 일치하는 로그 줄이 없습니다.",
    searchHelp:
      "단어는 로그 줄의 메시지만 검색합니다. 나머지 부분의 필터: %{fields}. 예: %{example}",
    searchRequests: "경로나 상태로 요청을 검색하려면 ‘%{type}’을 선택하세요.",
    invalidSearch:
      "이 검색은 올바르지 않습니다. 각 콜론 뒤와 슬래시 사이의 텍스트를 확인하세요.",
    updating: "결과를 업데이트하는 중…",
    skipped: "일시 중지된 동안 줄이 너무 많이 들어와 최신 줄만 표시합니다.",
    type: {
      all: "전체",
      app: "앱",
      build: "빌드",
      predeploy: "사전 배포",
      request: "요청",
    },
    phase: {
      idle: "로그 추적 중지됨",
      catching_up: "최근 로그를 불러오는 중…",
      connecting: "실시간 로그에 연결하는 중…",
      live: "실시간",
      reconnecting: "실시간 로그에 다시 연결하는 중…",
      polling: "몇 초마다 새로 고침",
      error: "로그 추적을 사용할 수 없습니다",
    },
  },
  common: {
    back: "뒤로 가기",
    cancel: "취소",
    notFoundTitle: "존재하지 않는 화면입니다",
    crashTitle: "화면에 오류가 발생했습니다",
    crashBody: "서비스가 아니라 앱에서 발생한 오류입니다. 다시 시도하세요.",
    backToStatus: "상태로 돌아가기",
    seeAll: "모두 보기",
    olderNotLoaded: "이전 항목을 불러오지 못했습니다.",
    notEnoughChartData: "데이터가 부족합니다",
  },
};
