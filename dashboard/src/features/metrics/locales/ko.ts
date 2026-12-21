import type { TranslationEntry } from "@/i18n";

const koMetrics: Record<string, TranslationEntry> = {
  "metrics.cpuCores": {
    message: "{value}코어",
    description:
      "A CPU amount in cores (a limit or the latest usage); value is a decimal such as 0.100 (w4/566)",
  },
  "metrics.eventsTitle": {
    message: "이벤트 타임라인",
    description:
      "Metrics-page timeline of service events in the selected range",
  },
  "metrics.eventsFilterLabel": {
    message: "이벤트 필터",
    description: "Accessible label for the Metrics event category filter",
  },
  "metrics.eventsFilterAll": {
    message: "모든 이벤트",
    description: "All event categories",
  },
  "metrics.eventsLoading": {
    message: "이벤트를 불러오는 중…",
    description: "Event timeline loading state",
  },
  "metrics.eventsError": {
    message: "이벤트를 불러오지 못했습니다.",
    description: "Event timeline error state",
  },
  "metrics.eventsEmptyTitle": {
    message: "이벤트 없음",
    description: "Event timeline empty-state title",
  },
  "metrics.eventsChanged": {
    message: "서비스 변경됨",
    description: "Fallback event timeline label",
  },
  "metrics.eventMarkersLabel": {
    message: "서비스 이벤트",
    description: "Accessible label for the event-marker strip above a chart",
  },
  "metrics.eventMarkerCluster_other": {
    message: "이벤트 {count}개",
    description:
      "Accessible label for a clustered chart event marker (count badge, plural)",
  },
  "metrics.eventMarkerClusterHint_other": {
    message: "클릭하여 이벤트 {count}개 보기",
    description:
      "Footer line of a chart event cluster's hover tooltip on a page whose charts zoom: clicking the count badge zooms to the cluster's events (Render's wording, w37/m925)",
  },
  "metrics.eventMarkerClusterZoom_other": {
    message: "이벤트 {count}개로 확대",
    description:
      "Accessible label for a chart event cluster's count badge that zooms the page's time range to the cluster's events (w37/m925)",
  },
  "metrics.lineChartLabel_other": {
    message: "데이터 포인트 {count}개의 선 차트",
    description:
      "Accessible name of a metrics line chart; count is the number of distinct sample times (plural)",
  },
  "metrics.chartClickToFilter": {
    message: "클릭하여 필터링",
    description:
      "Tooltip hint for a request series that applies a filter when clicked",
  },
  "metrics.barChartLabel_other": {
    message: "데이터 포인트 {count}개의 막대 차트",
    description:
      "Accessible name of a metrics bar chart; count is the number of time buckets (plural)",
  },
  "metrics.barValueAt": {
    message: "{time}: {value}",
    description:
      "Accessible name of one focusable bar: its formatted value (e.g. 42 or 1.2K) and its local sample time",
  },
  "metrics.chartEmptyRange.30m": {
    message: "최근 30분 동안 수집된 데이터가 없습니다",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.1h": {
    message: "최근 1시간 동안 수집된 데이터가 없습니다",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.4h": {
    message: "최근 4시간 동안 수집된 데이터가 없습니다",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.12h": {
    message: "최근 12시간 동안 수집된 데이터가 없습니다",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.24h": {
    message: "최근 24시간 동안 수집된 데이터가 없습니다",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.2d": {
    message: "최근 2일 동안 수집된 데이터가 없습니다",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.7d": {
    message: "최근 7일 동안 수집된 데이터가 없습니다",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.14d": {
    message: "최근 14일 동안 수집된 데이터가 없습니다",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.30d": {
    message: "최근 30일 동안 수집된 데이터가 없습니다",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.custom": {
    message: "{range}에 수집된 데이터가 없습니다",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.resetZoom": {
    message: "확대/축소 재설정",
    description:
      "Button on a Recent Metrics card while a drag zooms it: returns the card to its 48 hours (Render's wording, w37/005)",
  },
  "metrics.chartEmpty": {
    message: "해당 기간에 데이터 없음",
    description:
      "Default empty state of a metrics chart when the settled query returned no samples in the selected time range",
  },
  "metrics.eventMarkerHint": {
    message: "클릭하여 이벤트 상세 정보 보기",
    description:
      "Footer line of a single chart event badge's tooltip on a page whose badges select their event: a click opens the event in the event timeline (Render's wording, w37/006)",
  },
  "metrics.eventMarkerDeselectHint": {
    message: "클릭하여 선택 해제",
    description:
      "Footer line of the selected chart event badge's tooltip: a second click deselects the event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineBack": {
    message: "개요로 돌아가기",
    description:
      "Accessible label of the event timeline's back button while it shows one event: returns to the list of events (Render's wording, w37/006)",
  },
  "metrics.eventTimelinePrevious": {
    message: "이전",
    description:
      "Event timeline button while it shows one event: shows the next older event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineNext": {
    message: "다음",
    description:
      "Event timeline button while it shows one event: shows the next newer event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineViewDeployLogs": {
    message: "배포 로그 보기",
    description:
      "Event timeline action on a deploy's event: opens the deploy's page with its logs in a new tab (Render's wording, w37/006)",
  },
  "metrics.eventDeployStarted": {
    message: "배포 시작됨",
    description: "Chart event-marker label: a deploy began",
  },
  "metrics.eventDeployStartedFor": {
    message: "{commit} 배포 시작됨",
    description:
      "Chart event-marker label, Render's `P`: a deploy began, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployLiveFor": {
    message: "{commit} 배포 라이브",
    description:
      "Chart event-marker label, Render's `P`: a deploy went live, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployLive": {
    message: "배포 라이브",
    description: "Chart event-marker label: a deploy went live (no commit id)",
  },
  "metrics.eventDeployFailedFor": {
    message: "{commit} 배포 실패",
    description:
      "Chart event-marker label, Render's `P`: a deploy failed, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployFailed": {
    message: "배포 실패",
    description: "Chart event-marker label: a deploy failed",
  },
  "metrics.eventDeployCanceledFor": {
    message: "{commit} 배포 취소됨",
    description:
      "Chart event-marker label, Render's `P`: a deploy was canceled, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployCanceled": {
    message: "배포 취소됨",
    description: "Chart event-marker label: a deploy was canceled",
  },
  "metrics.eventDeployEnded": {
    message: "배포 종료됨",
    description:
      "Chart event-marker label: a deploy finished with an unrecognized status",
  },
  "metrics.eventServerFailedFor": {
    message: "인스턴스 실패: {instance}",
    description:
      "Chart event-marker label, Render's `P`: an instance failed, naming its last five instance-id characters (w37/033)",
  },
  "metrics.eventCommitIgnoredFor": {
    message: "{commit} 배포 건너뜀",
    description:
      "Chart event-marker label, Render's `P`: a commit was ignored, with its short commit SHA (w37/033)",
  },
  "metrics.eventMaintenanceModeEnabled": {
    message: "유지 보수 모드 활성화됨",
    description:
      "Chart event-marker label and Events row title, Render's `P`: maintenance mode was turned on (w37/033, w3-routine/254)",
  },
  "metrics.eventMaintenanceModeDisabled": {
    message: "유지 보수 모드 비활성화됨",
    description:
      "Chart event-marker label and Events row title, Render's `P`: maintenance mode was turned off (w37/033, w3-routine/254)",
  },
  "metrics.eventInitialDeployHookSucceeded": {
    message: "초기 배포 훅 성공",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook succeeded (w37/033)",
  },
  "metrics.eventInitialDeployHookFailed": {
    message: "초기 배포 훅 실패",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook failed (w37/033)",
  },
  "metrics.eventInitialDeployHookCanceled": {
    message: "초기 배포 훅 취소됨",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook was canceled (w37/033)",
  },
  "metrics.eventBuildStarted": {
    message: "빌드 시작됨",
    description: "Chart event-marker label: an image build began",
  },
  "metrics.eventBuildEnded": {
    message: "빌드 종료됨",
    description: "Chart event-marker label: an image build finished",
  },
  "metrics.eventPreDeployStarted": {
    message: "사전 배포 시작됨",
    description: "Chart event-marker label: the pre-deploy command began",
  },
  "metrics.eventPreDeployEnded": {
    message: "사전 배포 종료됨",
    description: "Chart event-marker label: the pre-deploy command finished",
  },
  "metrics.eventJobRunEnded": {
    message: "작업 종료됨",
    description: "Chart event-marker label: a one-off job finished",
  },
  "metrics.eventBranchDeleted": {
    message: "브랜치 삭제됨",
    description: "Chart event-marker label: the tracked Git branch was deleted",
  },
  "metrics.eventServerRestarted": {
    message: "서버 다시 시작됨",
    description: "Chart event-marker label: the service was restarted",
  },
  "metrics.eventSuspendedByYou": {
    message: "직접 일시 중지함",
    description:
      "Chart event-marker label, Render's: the viewer suspended the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventSuspendedByTeamMember": {
    message: "팀원이 일시 중지함",
    description:
      "Chart event-marker label, Render's: another member suspended the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventSuspendedByPlatform": {
    message: "bex에서 일시 중지함",
    description:
      'Chart event-marker label: the platform suspended the service or database (Render\'s "Suspended by Render", w37/m1013, w37/032)',
  },
  "metrics.eventResumedByYou": {
    message: "직접 재개함",
    description:
      "Chart event-marker label, Render's: the viewer resumed the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventResumedByTeamMember": {
    message: "팀원이 재개함",
    description:
      "Chart event-marker label, Render's: another member resumed the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventResumedByPlatform": {
    message: "bex에서 재개함",
    description:
      'Chart event-marker label: the platform lifted its suspension of the service or database (Render\'s "Resumed by Render", w37/m1013, w37/032)',
  },
  "metrics.eventManuallyScaledInstances": {
    message: "인스턴스 수동 확장됨",
    description:
      "Chart event-marker label, Render's `P`: manual scaling changed the instance count (w37/033)",
  },
  "metrics.eventAutoscalingStarted": {
    message: "자동 확장 시작됨",
    description:
      "Chart event-marker label: autoscaling began (no instance counts)",
  },
  "metrics.eventAutoscalingStartingUp": {
    message: "자동 확장기가 스케일 업을 시작함",
    description:
      "Chart event-marker label, Render's `P`: autoscaler began scaling up (w37/033)",
  },
  "metrics.eventAutoscalingStartingDown": {
    message: "자동 확장기가 스케일 다운을 시작함",
    description:
      "Chart event-marker label, Render's `P`: autoscaler began scaling down (w37/033)",
  },
  "metrics.eventAutoscalingEnded": {
    message: "자동 확장 종료됨",
    description:
      "Chart event-marker label: autoscaling finished (no instance counts)",
  },
  "metrics.eventAutoscalingScaledUp": {
    message: "자동 확장기가 스케일 업을 완료함",
    description:
      "Chart event-marker label, Render's `P`: autoscaler finished scaling up (w37/033)",
  },
  "metrics.eventAutoscalingScaledDown": {
    message: "자동 확장기가 스케일 다운을 완료함",
    description:
      "Chart event-marker label, Render's `P`: autoscaler finished scaling down (w37/033)",
  },
  "metrics.eventAutoscalingChanged": {
    message: "자동 확장 구성 변경됨",
    description: "Chart event-marker label: autoscaling settings changed",
  },
  "metrics.eventAutoscalingDisabled": {
    message: "자동 확장 비활성화됨",
    description:
      "Chart event-marker label, Render's `P`: autoscaling was turned off (w37/033)",
  },
  "metrics.eventPlanChanged": {
    message: "인스턴스 유형 변경됨",
    description: "Chart event-marker label: the service's plan changed",
  },
  "metrics.databaseEventMarkersLabel": {
    message: "데이터베이스 이벤트",
    description:
      "Accessible label for the event-marker strip above a Postgres's chart (w37/m969)",
  },
  "metrics.eventDatabaseCreated": {
    message: "데이터베이스 생성됨",
    description:
      "Postgres chart event-marker label, Render's: the database was created (w37/m969)",
  },
  "metrics.eventDatabaseAvailable": {
    message: "데이터베이스 사용 가능",
    description:
      "Postgres chart event-marker label, Render's: the database became available (w37/m969)",
  },
  "metrics.eventDatabaseUnavailable": {
    message: "데이터베이스 사용 불가",
    description:
      "Postgres chart event-marker label, Render's: the database became unavailable (w37/m969)",
  },
  "metrics.eventDatabaseUnavailableOom": {
    message: "데이터베이스 사용 불가(OOM)",
    description:
      "Postgres chart event-marker label, Render's: the database became unavailable because it ran out of memory (w37/m969)",
  },
  "metrics.eventDatabaseRestarted": {
    message: "데이터베이스 재시작됨",
    description:
      "Postgres chart event-marker label, Render's: the database was restarted (w37/m969)",
  },
  "metrics.eventDatabaseBackupStarted": {
    message: "백업 시작됨",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) started (w37/m969)",
  },
  "metrics.eventDatabaseBackupCompleted": {
    message: "백업 완료됨",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) completed (w37/m969)",
  },
  "metrics.eventDatabaseBackupFailed": {
    message: "백업 실패",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) failed (w37/m969)",
  },
  "metrics.eventDatabaseRestored": {
    message: "데이터베이스 복원됨",
    description:
      "Postgres chart event-marker label, Render's: a restore into the database succeeded (w37/m969)",
  },
  "metrics.eventDatabaseRestoreFailed": {
    message: "데이터베이스 복원 실패",
    description:
      "Postgres chart event-marker label, Render's: a restore into the database failed (w37/m969)",
  },
  "metrics.eventDatabaseWalArchiveFailed": {
    message: "데이터베이스 WAL 아카이브 실패",
    description:
      "Postgres chart event-marker label, Render's: WAL stopped reaching the archive (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointStarted": {
    message: "PITR 체크포인트 시작됨",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint (base backup) started (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointCompleted": {
    message: "PITR 체크포인트 완료됨",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint completed (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointFailed": {
    message: "PITR 체크포인트 실패",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint failed (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeStarted": {
    message: "데이터베이스 업그레이드 시작됨",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade started (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeSucceeded": {
    message: "데이터베이스 업그레이드 성공",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade succeeded (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeFailed": {
    message: "데이터베이스 업그레이드 실패",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade failed (w37/m969)",
  },
  "metrics.eventDatabaseHaStatusChanged": {
    message: "HA 상태 변경됨",
    description:
      "Postgres chart event-marker label, Render's: high availability was turned on or off (w37/m969)",
  },
  "metrics.eventDatabaseFailoverStarted": {
    message: "HA 장애 조치 시작됨",
    description:
      "Postgres chart event-marker label, Render's: an HA failover started, no new primary yet (w37/m969)",
  },
  "metrics.eventDatabaseFailoverCompleted": {
    message: "HA 장애 조치 완료됨",
    description:
      "Postgres chart event-marker label, Render's: an HA failover completed, a standby became the primary (w37/m969)",
  },
  "metrics.eventDatabaseReadReplicasChanged": {
    message: "읽기 복제본 변경됨",
    description:
      "Postgres chart event-marker label, Render's: the read replicas were changed (w37/m969)",
  },
  "metrics.eventDatabaseReadReplicaStale": {
    message: "데이터베이스 읽기 복제본 동기화 지연",
    description:
      "Postgres chart event-marker label, Render's: a read replica stopped syncing with its primary (w37/m969)",
  },
  "metrics.eventDatabasePlanChanged": {
    message: "데이터베이스 플랜 변경됨",
    description:
      "Postgres chart event-marker label, Render's: the database's plan changed (w37/m969)",
  },
  "metrics.eventDatabaseDiskSizeChanged": {
    message: "디스크 크기 변경됨",
    description:
      "Postgres chart event-marker label, Render's: the database's disk was resized (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingEnabled": {
    message: "데이터베이스 디스크 자동 확장 활성화됨",
    description:
      "Postgres chart event-marker label, Render's: disk autoscaling was turned on (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingDisabled": {
    message: "데이터베이스 디스크 자동 확장 비활성화됨",
    description:
      "Postgres chart event-marker label, Render's: disk autoscaling was turned off (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingChanged": {
    message: "디스크 자동 확장 변경됨",
    description:
      "Postgres chart event-marker label, Render's events-picker name: disk autoscaling was turned on or off, an event that did not record which (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolEnabled": {
    message: "데이터베이스 연결 풀 활성화됨",
    description:
      "Postgres chart event-marker label, Render's: the connection pool was turned on (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolDisabled": {
    message: "데이터베이스 연결 풀 비활성화됨",
    description:
      "Postgres chart event-marker label, Render's: the connection pool was turned off (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolToggled": {
    message: "연결 풀 전환됨",
    description:
      "Postgres chart event-marker label, Render's events-picker name: the connection pool was turned on or off, an event that did not record which (w37/m969)",
  },
  "metrics.eventDatabaseCredentialsCreated": {
    message: "데이터베이스 자격 증명 생성됨",
    description:
      "Postgres chart event-marker label, Render's: database credentials were created (w37/m969)",
  },
  "metrics.eventDatabaseCredentialsDeleted": {
    message: "데이터베이스 자격 증명 삭제됨",
    description:
      "Postgres chart event-marker label, Render's: database credentials were deleted (w37/m969)",
  },
  "metrics.eventDatabaseChanged": {
    message: "데이터베이스 변경됨",
    description:
      "Postgres chart event-marker fallback label for an event without a type (w37/m969)",
  },
  "metrics.networkTitle": {
    message: "네트워크 메트릭",
    description: "Network metrics card title",
  },
  "metrics.networkDescription": {
    message: "모든 인스턴스의 합계",
    description: "Network metrics card description",
  },
  "metrics.totalRequests": {
    message: "총 요청 수",
    description: "Network metrics chart section title",
  },
  "metrics.totalRequestsSeries": {
    message: "총 요청 수",
    description:
      "Name of an ungrouped Total Requests series in its tooltip and in the legend under its bars, as Render names it (w2/100)",
  },
  "metrics.responseTimes": {
    message: "응답 시간",
    description: "Network metrics chart section title",
  },
  "metrics.percentile": {
    message: "백분위수",
    description: "Response Times section control label",
  },
  "metrics.percentileAll": {
    message: "전체",
    description:
      "Percentile dropdown option that overlays p50/p75/p90/p99 on one chart",
  },
  "metrics.requestsCount_other": {
    message: "요청 {formatted}건",
    description:
      "Aggregate request count beside the Total Requests section title (plural; {formatted} is the locale-formatted count)",
  },
  "metrics.bandwidthResolution": {
    message: "이 그래프는 시간당 데이터 포인트 하나를 표시합니다.",
    description: "Resolution note below the Outbound Bandwidth chart",
  },
  "metrics.outboundBandwidth": {
    message: "아웃바운드 대역폭",
    description: "Network metrics chart section title",
  },
  "metrics.trafficSourceHttp": {
    message: "HTTP 응답",
    description:
      "Outbound Bandwidth line and Usage this month row for HTTP responses to visitors, Render's traffic type http (w6/m868)",
  },
  "metrics.trafficSourceWebsocket": {
    message: "WebSocket 응답",
    description:
      "Outbound Bandwidth line for WebSocket responses, Render's traffic type websocket (w6/m868)",
  },
  "metrics.trafficSourceNat": {
    message: "서비스 발신",
    description:
      "Outbound Bandwidth line and Usage this month row for traffic the service starts itself to the internet (and all of a Postgres's or Key Value's), Render's traffic type nat (w6/m868)",
  },
  "metrics.trafficSourcePrivateLink": {
    message: "서비스 발신 (Private Link)",
    description:
      "Usage this month row for traffic over a private link, Render's traffic type privatelink; bex has none, so it reads 0 (w6/m868)",
  },
  "metrics.usageThisMonth": {
    message: "이번 달 사용량",
    description:
      "Title of the box under the Outbound Bandwidth chart; the month's total sits beside it and each traffic type's figure under it (w6/m868)",
  },
  "metrics.usageWebsocket": {
    message: "Websocket 응답",
    description:
      "Usage this month row for WebSocket responses; Render spells it Websocket here and WebSocket on the chart (w6/m868)",
  },
  "metrics.monthToDateBandwidthError": {
    message: "이번 달 대역폭을 불러오지 못했습니다. 새로고침해 보세요",
    description:
      "Month-to-date bandwidth footer when the query failed with no value — distinct from a known zero and from the chart's bandwidthError (w4/090)",
  },
  "metrics.bandwidthDegraded": {
    message: "일부 데이터",
    description:
      "Badge on the Outbound Bandwidth chart when an egress source's health check failed inside the window (w1/m50)",
  },
  "metrics.bandwidthDegradedDetail": {
    message:
      "이 기간 중 일부 시간 동안 {sources} 이그레스 소스가 비정상이었습니다. 대역폭이 실제보다 적게 집계되었을 수 있습니다.",
    description:
      "Tooltip expanding the Partial data badge; {sources} is the comma-joined raw source tokens (http/websocket/direct)",
  },
  "metrics.bandwidthError": {
    message: "대역폭을 불러오지 못했습니다. 새로고침해 보세요",
    description:
      "Bandwidth chart body when the query itself failed (network/server error, not an empty window)",
  },
  "metrics.sourceNotConfigured": {
    message: "메트릭 소스가 구성되지 않았습니다",
    description: "Shown when bex-api reports no metrics backend is wired up",
  },
  "metrics.chartError": {
    message: "이 메트릭을 불러오지 못했습니다",
    description:
      "Shown when a metrics query fails with a real error (not a 503/no-data) — distinct from the empty 'No data in range' state (w9/m86)",
  },
  "metrics.chartThrottled": {
    message: "따라잡는 중 — 트래픽이 일시적으로 제한되었습니다",
    description:
      "Cold-load state when a metrics read was shed (RATE_LIMITED / AUTH_OVERLOADED) with no cached series — transient, not 'metrics unavailable' (w4/m100)",
  },
  "metrics.chartStaleThrottled": {
    message: "캐시된 데이터를 표시 중 — 일시적인 제한 후 새로 고치는 중입니다",
    description:
      "Warm-cache banner when a metrics refetch was throttled; cached series remain visible but must not read as current (w4/m100)",
  },
  "metrics.applicationTitle": {
    message: "애플리케이션 메트릭",
    description: "Application metrics card title",
  },
  "metrics.freeUpgradeNotice": {
    message:
      "유료 컴퓨팅 플랜으로 업그레이드하면 메모리 및 CPU 사용량 같은 {link}을 볼 수 있습니다.",
    description:
      "Banner on a Free service's greyed Application Metrics card (Render's words, w4/m728); {link} is a link whose text is metrics.freeUpgradeNoticeLink, to bex's metrics docs",
  },
  "metrics.freeUpgradeNoticeLink": {
    message: "애플리케이션 메트릭",
    description:
      "Link text inside metrics.freeUpgradeNotice, opening bex's metrics docs (Render's words, w4/m728)",
  },
  "metrics.freeUpgradeAction": {
    message: "업그레이드",
    description:
      "Button on a Free service's Application Metrics banner that opens its Compute page (Render's words, w4/m728)",
  },
  "metrics.streamPrompt": {
    message: "메트릭을 다른 옵저버빌리티 도구로 스트리밍하시겠어요?",
    description:
      "Metrics pages of services, cron jobs, Postgres and Key Value (w6/m1100, Render's words): the dismissible banner above the charts and the centred line under them",
  },
  "metrics.streamPromptAction": {
    message: "연동 보기",
    description:
      "Metrics pages (w6/m1100, Render's words): link after metrics.streamPrompt to the Observability page's Metrics Stream section (Render's Integrations)",
  },
  "metrics.streamPromptDismiss": {
    message: "닫기",
    description:
      "Metrics pages (w6/m1100): accessible label of the button that hides the metrics.streamPrompt banner on every Metrics page in this browser",
  },
  "metrics.freeUpgradeBadge": {
    message: "유료",
    description:
      "Badge on a Free service's Application Metrics banner: the metrics need a paid compute plan (Render's PAID badge, w4/m728)",
  },
  "metrics.freeKeyValueNoDisk": {
    message:
      "무료 Key Value 인스턴스는 데이터를 디스크에 영구 저장하지 않습니다",
    description:
      "Empty-chart message in place of Disk Activity for an in-memory Free Key Value instance (Render's words, w5/m855)",
  },
  "metrics.freeKeyValueDiskUpgradeNotice": {
    message: "이 기능을 사용하려면 유료 컴퓨팅 플랜으로 업그레이드하세요.",
    description:
      "Paywall footer message beneath an in-memory Free Key Value's Disk Activity section, beside the Paid badge and Upgrade button (Render's words, w5/m855)",
  },
  "metrics.limitLink": {
    message: "한도",
    description:
      "Link to the Compute page on the Memory/CPU chart headers, followed by the limit value when configured",
  },
  "metrics.manageScaling": {
    message: "확장 관리",
    description:
      "Link to the Compute page's Manual Scaling section on the Total Instances chart header",
  },
  "metrics.noLimitConfigured": {
    message: "설정된 한도가 없어 백분율을 계산할 수 없습니다",
    description:
      "Shown instead of a percentage chart when the App's pods declare no resource limit",
  },
  "metrics.limitsVary": {
    message: "한도가 서로 다름",
    description:
      "Memory/CPU chart header annotation when the selected replicas declare different limits — each replica is percentized against its own limit, so no single limit value applies",
  },
  "metrics.percentageUnavailable": {
    message:
      "백분율을 표시할 수 없음 — 이 기간에 신뢰할 수 있는 한도가 없습니다",
    description:
      "Shown instead of a percentage chart when usage samples exist but every denominator was missing, zero, or otherwise untrustworthy (deleted pods, predated limit history, a mid-window rollout gap) — distinct from no usage samples or a source failure",
  },
  "metrics.targetLabel": {
    message: "목표 {value}",
    description:
      "Autoscale-target annotation on the Memory/CPU chart headers (percentage mode only), e.g. 'Target 70%'",
  },
  "metrics.diskTitle": {
    message: "디스크",
    description: "Datastore metrics panel: disk usage chart section title",
  },
  "metrics.diskCapacityLabel": {
    message: "용량 {value}",
    description:
      "Disk usage chart header annotation showing the datastore's billed/provisioned disk size",
  },
  "metrics.connectionsTitle": {
    message: "활성 연결",
    description:
      "Datastore metrics panel: active-connections chart section title (Postgres client connections; Key Value connected clients), as Render titles both",
  },
  "metrics.memoryTitle": {
    message: "메모리",
    description:
      "Datastore metrics panel: memory chart section title (Postgres container memory; Key Value used memory)",
  },
  "metrics.datastoreCpuTitle": {
    message: "CPU",
    description: "Datastore metrics panel: CPU usage chart section title",
  },
  "metrics.datastoreLimitLabel": {
    message: "한도 {value}",
    description:
      "Datastore CPU/memory/connections chart header annotation showing the instance's configured limit (a Key Value's connection limit is its plan's)",
  },
  "metrics.replicationReplayLine": {
    message: "{replica} 재생 지연",
    description: "Replica replay lag tooltip",
  },
  "metrics.replicationApplyLine": {
    message: "{replica} 적용 지연",
    description: "Replica apply lag tooltip",
  },
  "metrics.replicationLagApplyHint": {
    message:
      "적용 지연은 복제본의 쿼리가 복제를 지연하고 있음을 나타낼 수 있습니다.",
    description: "Replication Lag chart explanation",
  },
  "metrics.replicationSlotLagTitle": {
    message: "복제 슬롯 지연",
    description: "Title of the Postgres replication slot lag chart",
  },
  "metrics.replicationSlotLagDescription": {
    message:
      "각 논리 복제 클라이언트가 아직 확인하지 않은 WAL 바이트입니다. 계속 증가하면 클라이언트가 멈췄거나 연결이 끊겼을 수 있습니다.",
    description: "Explains lag for logical replication slots",
  },
  "metrics.replicationSlotRetainedWalTitle": {
    message: "복제 슬롯에 보관된 WAL",
    description: "Title of the Postgres replication slot retained WAL chart",
  },
  "metrics.replicationSlotRetainedWalDescription": {
    message:
      "각 논리 복제 슬롯을 위해 디스크에 보관된 WAL 바이트입니다. WAL 한도를 초과하면 슬롯이 무효화될 수 있습니다.",
    description: "Explains retained WAL for logical replication slots",
  },
  "metrics.noLogicalReplicationSlots": {
    message: "논리 복제 슬롯이 없습니다.",
    description: "Empty state on the logical replication slot charts",
  },
  "metrics.transactionExhaustionTitle": {
    message: "트랜잭션 ID 고갈",
    description: "Title of the Postgres transaction exhaustion chart",
  },
  "metrics.transactionExhaustionDescription": {
    message:
      "트랜잭션 ID 순환 한계에 얼마나 가까운지 나타냅니다. Postgres는 오래된 행을 동결해 ID를 회수합니다. 기본적으로 10%에서 강제 VACUUM이 시작되고 100%에서 쓰기가 중단됩니다.",
    description: "Explains the exhaustion percentage and its effect on writes",
  },
  "metrics.forcedVacuum": {
    message: "강제 VACUUM",
    description: "Name of the forced vacuum threshold series",
  },
  "metrics.forcedVacuumValue": {
    message: "강제 VACUUM {value}",
    description: "Exhaustion chart subtitle, with a localized percentage",
  },
  "metrics.databaseSizeTitle": {
    message: "데이터베이스 크기",
    description: "Title of the Postgres database size chart",
  },
  "metrics.databaseIndexesLine": {
    message: "{database} 인덱스",
    description: "Tooltip label for a database's index-size series",
  },
  "metrics.databaseChartPicker": {
    message: "차트",
    description: "Button to pick the visible Postgres metrics charts",
  },
  "metrics.databaseChartSearch": {
    message: "차트 검색",
    description: "Search field in the Postgres chart picker",
  },
  "metrics.databaseChartSearchEmpty": {
    message: "일치하는 차트가 없습니다.",
    description: "Shown when no chart matches the search",
  },
  "metrics.replicationLagTitle": {
    message: "복제 지연",
    description:
      "Datastore metrics panel: Postgres replication-lag chart section title",
  },
  "metrics.diskActivityTitle": {
    message: "디스크 활동",
    description:
      "Datastore metrics panel: Render's Disk Activity chart title — bytes read from and written to the data volume per bucket (Postgres, Key Value, a service's disk; w7/m430)",
  },
  "metrics.diskOperationsTitle": {
    message: "디스크 작업",
    description:
      "Datastore metrics panel: Render's Disk Operations chart title — read and write operations on the data volume per bucket (Postgres, a service's disk; w7/m430)",
  },
  "metrics.networkActivityTitle": {
    message: "네트워크 활동",
    description:
      "Datastore metrics panel: Render's Network Activity chart title — bytes a Postgres read from and wrote to the network per bucket (w7/m430)",
  },
  "metrics.transactionVolumeTitle": {
    message: "트랜잭션 수",
    description:
      "Datastore metrics panel: Render's Transaction Volume chart title — transactions a Postgres executed per bucket (w7/m430)",
  },
  "metrics.lockDelayedQueriesTitle": {
    message: "잠금 지연 쿼리",
    description:
      "Datastore metrics panel: Render's Lock-Delayed Queries chart title — completed queries that waited a second or more on a lock (w7/m430)",
  },
  "metrics.queriesDelayedSeries": {
    message: "지연된 쿼리",
    description:
      "Name of the Lock-Delayed Queries series (queries a lock delayed) in its tooltip and in the legend under its bars, as Render names it (w2/100)",
  },
  "metrics.totalTimeDelayedSeries": {
    message: "총 지연 시간(초)",
    description:
      "Name of the Lock-Delayed Queries series that adds up the seconds the delayed queries waited on a lock, in its tooltip and in the legend under its bars, as Render names it; (s) is the unit, seconds (w2/104)",
  },
  "metrics.legendShowMore": {
    message: "{count}개 더 보기",
    description:
      "Link after the 25th entry of a bar chart's legend, as Render's: shows the rest; count is how many are hidden (w2/103)",
  },
  "metrics.legendShowLess": {
    message: "간단히 보기",
    description:
      "Link at the end of an opened bar chart legend of more than 25 entries, as Render's: hides all but the first 25 again (w2/103)",
  },
  "metrics.readThroughput": {
    message: "읽기 처리량",
    description:
      "Name of the read series of Disk Activity and Network Activity (bytes read or received), as Render names it (w2/103)",
  },
  "metrics.writeThroughput": {
    message: "쓰기 처리량",
    description:
      "Name of the write series of Disk Activity and Network Activity (bytes written or sent), as Render names it (w2/103)",
  },
  "metrics.readOperations": {
    message: "읽기 작업",
    description:
      "Name of the read series of Disk Operations in its tooltip and legend, as Render names it (w2/103)",
  },
  "metrics.writeOperations": {
    message: "쓰기 작업",
    description:
      "Name of the write series of Disk Operations in its tooltip and legend, as Render names it (w2/103)",
  },
  "metrics.seriesInstanceLine": {
    message: "{instance} · {line}",
    description:
      "Name of a datastore chart's line when it has several instances: the instance id, then the line's name such as Working set or Read throughput (w6/m871, w2/103)",
  },
  "metrics.memoryWorkingSet": {
    message: "워킹 세트",
    description:
      "Datastore Memory chart: Render's name for the working-set line (w6/m871)",
  },
  "metrics.memoryRss": {
    message: "상주 세트 크기 (RSS)",
    description:
      "Datastore Memory chart: Render's name for the resident-set line (w6/m871)",
  },
  "metrics.memoryPageCache": {
    message: "페이지 캐시",
    description:
      "Datastore Memory chart: Render's name for the page-cache line (w6/m871)",
  },
  "metrics.replicaSelectLabel": {
    message: "기본 인스턴스 또는 읽기 복제본",
    description:
      "Datastore Metrics toolbar: accessible label of the select choosing the Postgres or one of its read replicas (w6/m871)",
  },
  "metrics.replicaPrimary": {
    message: "기본 인스턴스",
    description:
      "Datastore Metrics toolbar: the select's option reading the Postgres itself, not a read replica (w6/m871)",
  },
  "metrics.replicaOption": {
    message: "읽기 복제본 {name}",
    description:
      "Datastore Metrics toolbar: the select's option reading one read replica's metrics; name is the replica's name (w6/m871)",
  },
  "metrics.lockDelayedStoreUnavailable": {
    message: "잠금 지연 쿼리에는 로그 저장소가 필요합니다",
    description:
      "Shown instead of the Lock-Delayed Queries chart on a deployment with no durable log store (503): the count comes from Postgres log lines",
  },
  "metrics.datastoreMetricsTitle": {
    message: "메트릭",
    description: "Database/Key Value detail page metrics panel card title",
  },
  "metrics.datastoreMetricsDescription": {
    message: "이 인스턴스의 실시간 리소스 사용량",
    description:
      "Database/Key Value detail page metrics panel card description",
  },
  "metrics.statusCode": {
    message: "상태 코드",
    description: "Toolbar filter label for HTTP status code",
  },
  "metrics.statusCodeAll": {
    message: "전체",
    description: "Status-code filter option meaning no filtering",
  },
  "metrics.host": {
    message: "호스트",
    description: "Network-card filter label for the request Host",
  },
  "metrics.hostAll": {
    message: "전체",
    description: "Host filter option meaning no filtering",
  },
  "metrics.path": {
    message: "경로",
    description: "Network-card filter label for the request Path",
  },
  "metrics.statusCodeSearch": {
    message: "상태 코드 검색",
    description: "Placeholder of the Status Code filter's search box (w6/m870)",
  },
  "metrics.statusCodeMostCommon": {
    message: "가장 흔한 항목",
    description:
      "Caption over the Status Code filter's options, Render's (w6/m870)",
  },
  "metrics.hostSearch": {
    message: "호스트 검색",
    description: "Placeholder of the Host filter's search box (w6/m870)",
  },
  "metrics.pathAll": {
    message: "전체",
    description: "Path filter button value while no path is picked (w6/m870)",
  },
  "metrics.pathNoRecent": {
    message: "최근 검색 없음",
    description:
      "What the Path filter's menu says with no recent or suggested path to list (w6/m870)",
  },
  "metrics.filterNoResults": {
    message: "결과 없음",
    description:
      "A Network-card filter menu with nothing matching its search box (w6/m870)",
  },
  "metrics.filtersReset": {
    message: "재설정",
    description:
      "Button clearing the Status Code, Host and Path filters at once (w6/m870)",
  },
  "metrics.emptyNewServiceTitle": {
    message: "표시할 활동이 없습니다",
    description:
      "A service Metrics chart with no data when the service was created under 30 minutes ago, Render's (w6/m870)",
  },
  "metrics.emptyNewServiceBody": {
    message: "필터와 일치하는 새 활동이 여기에 표시됩니다.",
    description: "Line under metrics.emptyNewServiceTitle (w6/m870)",
  },
  "metrics.emptySuspended": {
    message: "일시 중지된 서비스에서는 메트릭을 사용할 수 없습니다",
    description:
      "A service Metrics chart with no data while the service is manually suspended, Render's (w6/m870)",
  },
  "metrics.hostPathStoreUnavailable": {
    message: "호스트 및 경로 필터와 호스트별 분석에는 로그 저장소가 필요합니다",
    description:
      "Per-section state when a host/path-filtered or host-grouped request metric hits a deployment with no durable log store (503) — served from the request-log store (Loki), unavailable here",
  },
  "metrics.groupBy": {
    message: "그룹 기준",
    description: "Total Requests chart control label",
  },
  "metrics.groupByAllRequests": {
    message: "모든 요청",
    description: "Group-by option: one aggregate series",
  },
  "metrics.groupByStatus": {
    message: "상태 코드",
    description: "Group-by option: one series per HTTP status code",
  },
  "metrics.groupByMethod": {
    message: "메서드",
    description: "Group-by option: one series per HTTP method",
  },
  "metrics.groupByHost": {
    message: "호스트",
    description: "Group-by option: one series per request host",
  },
  "metrics.memory": {
    message: "메모리",
    description: "Application metrics stat tile label",
  },
  "metrics.cpu": {
    message: "CPU",
    description: "Application metrics stat tile label",
  },
  "metrics.totalInstances": {
    message: "전체 인스턴스",
    description: "Application metrics stat tile label",
  },
  "metrics.filterPercentage": {
    message: "백분율",
    description: "Metrics filter tab: show values as a percentage",
  },
  "metrics.filterTotal": {
    message: "합계",
    description: "Metrics filter tab: show values as an absolute total",
  },
  "metrics.instanceFilter": {
    message: "인스턴스",
    description: "Application metrics instance multi-select label",
  },
  "metrics.instanceFilterAll": {
    message: "전체",
    description:
      "Instances filter trigger's value when no instance is picked (every instance is shown)",
  },
  "metrics.instanceShowAll": {
    message: "모두 표시",
    description:
      "Explicit action that clears the retained instance selection back to all instances (w5/m91)",
  },
  "metrics.instanceUnavailableSuffix": {
    message: " (사용 불가)",
    description:
      "Suffix appended to a retained instance option that is no longer in the window or discovery (w5/m91)",
  },
  "metrics.instancesUnavailable_other": {
    message: "선택한 인스턴스 {count}개가 이 기간에 없습니다",
    description:
      "Note when retained instance selections have no samples in the window (plural; w5/m91)",
  },
  "metrics.noDataForSelection": {
    message: "이 기간에 선택한 인스턴스의 데이터가 없습니다",
    description:
      "Empty-result copy when an explicit instance filter yields no samples — distinct from query errors (w5/m91)",
  },
  "metrics.aggregateFilter": {
    message: "집계",
    description: "Application metrics replica aggregation control",
  },
  "metrics.aggregateRaw": {
    message: "원본",
    description: "Show one series per selected instance",
  },
  "metrics.aggregateMin": {
    message: "최소",
    description: "Minimum across selected replicas at each timestamp",
  },
  "metrics.aggregateMax": {
    message: "최대",
    description: "Maximum across selected replicas at each timestamp",
  },
  "metrics.aggregateAvg": {
    message: "평균",
    description: "Average across selected replicas at each timestamp",
  },
  "metrics.rangeLast30Minutes": {
    message: "최근 30분",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLastHour": {
    message: "최근 1시간",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast4Hours": {
    message: "최근 4시간",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast12Hours": {
    message: "최근 12시간",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast24Hours": {
    message: "최근 24시간",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast2Days": {
    message: "최근 2일",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast7Days": {
    message: "최근 7일",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast14Days": {
    message: "최근 14일",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast30Days": {
    message: "최근 30일",
    description:
      "Metrics time-range filter option (w5/m56; Render plan-gates it)",
  },
  "metrics.rangeCustom": {
    message: "사용자 지정…",
    description: "Time-range dropdown option that opens the start/end picker",
  },
  "metrics.rangeCustomEdit": {
    message: "사용자 지정 범위 편집",
    description:
      "Button beside the time-range dropdown that reopens the picker for the active custom range",
  },
  "metrics.rangeCustomTitle": {
    message: "사용자 지정 범위",
    description: "Custom time-range picker dialog title",
  },
  "metrics.rangeCustomDescription": {
    message:
      "시작과 종료 시각을 직접 선택하세요. 30일을 초과하는 기간은 사용할 수 없습니다.",
    description: "Custom time-range picker dialog description",
  },
  "metrics.rangeCustomStart": {
    message: "시작",
    description: "Custom range start datetime field label",
  },
  "metrics.rangeCustomEnd": {
    message: "종료",
    description: "Custom range end datetime field label",
  },
  "metrics.rangeCustomApply": {
    message: "적용",
    description: "Custom range apply button",
  },
  "metrics.rangeCustomCancel": {
    message: "취소",
    description: "Custom range cancel button",
  },
  "metrics.openInLogs": {
    message: "로그에서 열기",
    description:
      "Metrics pages (w4/818, Render's words): link in the Custom time range dialog of a service's, Postgres's or Key Value's Metrics, opening its Logs page on the same window in a new tab",
  },
  "metrics.rangeCustomErrorOrder": {
    message: "종료 시각은 시작 시각보다 늦어야 합니다.",
    description: "Custom range validation: end not after start",
  },
  "metrics.rangeCustomErrorTooLong": {
    message: "30일 이하의 기간을 선택하세요.",
    description: "Custom range validation: window exceeds the max query window",
  },
  "metrics.rangeCustomErrorTooEarly": {
    message: "범위는 {date} 이후에 시작해야 합니다.",
    description:
      "Custom range validation: the start is before the oldest instant the range may reach (e.g. a log plan's retention)",
  },
  "metrics.retentionWindow_other": {
    message: "{plan} 요금제에서는 메트릭을 {count}일 동안 보관합니다.",
    description:
      "Metrics range picker hint: how many days the workspace plan keeps metrics (w7/m427, from bex-api metricsRetention)",
  },
  "metrics.retentionUpgrade_other": {
    message: "{plan} 요금제는 {count}일 동안 보관합니다.",
    description:
      "Metrics range picker hint: a plan that keeps metrics longer, and its days; one sentence per longer window (w7/m427)",
  },
  "metrics.rangeLabel": {
    message: "시간 범위",
    description: "Accessible label for the time-range dropdown",
  },
  "metrics.latencyPlanRequired": {
    message:
      "응답 지연 시간 메트릭은 Pro 요금제 이상에서 사용할 수 있습니다. 이 워크스페이스는 Hobby 요금제입니다.",
    description:
      "Response Times section on a Hobby workspace (PLAN_FEATURE_REQUIRED, w8/m138)",
  },
  "metrics.proPlanRequired": {
    message: "Pro 요금제 이상이 필요합니다.",
    description:
      "Tooltip on the Metrics page's disabled Host and Path filters and Group by Host option below the Pro plan, Render's words (w37/m924); followed by the metrics.proPlanUpgrade link",
  },
  "metrics.proPlanUpgrade": {
    message: "요금제 업그레이드",
    description:
      "Link after metrics.proPlanRequired in the tooltip of a Metrics control the plan does not include; opens the plan page (Render's words, w37/m924)",
  },
  "metrics.requestFiltersPlanRequired": {
    message:
      "호스트 및 경로 필터와 호스트별 분석은 Pro 요금제 이상에서 사용할 수 있습니다. 이 워크스페이스는 Hobby 요금제입니다.",
    description:
      "Total Requests section when bex-api refuses a host or path filter or the host breakdown below Pro (PLAN_FEATURE_REQUIRED requestFilters, w37/m924)",
  },
  "metrics.serviceMetricsTitle": {
    message: "서비스 메트릭",
    description:
      "A project's Service Metrics view type: New View's menu, a new view's name and its page title (w3/m508)",
  },
  "metrics.missingViewToast": {
    message: "저장된 검색을 불러올 수 없습니다. 기본 필터를 표시합니다.",
    description:
      "Info toast on a Service Metrics page whose savedSearchId names no view it could load: the page opens on the default filters (Render's words, w2/086)",
  },
  "metrics.groupByResource": {
    message: "리소스",
    description:
      "Total Requests Group by option on a project Service Metrics view: one line per resource (Render's RESOURCE, w3/m508)",
  },
  "metrics.diskUsageTitle": {
    message: "디스크 사용량",
    description:
      "The Disk Usage chart's title in Application Metrics and Postgres Metrics on the project Service Metrics page (w2/m853) and on a service's Metrics page with a disk (w6/m870), as Render titles it",
  },
  "metrics.postgresMetricsTitle": {
    message: "Postgres 메트릭",
    description:
      "Project Service Metrics page: the Postgres section's title, as Render titles it (w2/m853)",
  },
  "metrics.keyValueMetricsTitle": {
    message: "Key Value 메트릭",
    description:
      "Project Service Metrics page: the Key Value section's title, as Render titles it (w2/m853); Key Value is the product name",
  },
  "metrics.projectEnvironment": {
    message: "환경",
    description:
      "Toolbar select on a project's Service Metrics page: the environment every chart reads (Render's Environment, w2/m854)",
  },
  "metrics.projectResourceType": {
    message: "리소스 유형",
    description:
      "Toolbar multi-select on a project's Service Metrics page: the resource types the sections read (Render's Resource type, w2/m854)",
  },
  "metrics.projectResourceTypeFilter": {
    message: "필터",
    description:
      "Placeholder of the Filter box atop the Resource type menu on a project's Service Metrics page (Render's Filter, w2/090)",
  },
  "metrics.projectFilterAll": {
    message: "전체",
    description:
      "Value of the Environment and Resource type controls when none is picked (Render's All, w2/m854)",
  },
  "metrics.projectAggregationNone": {
    message: "없음",
    description:
      "Aggregation option on Application Metrics: each instance its own series (Render's None, w2/m854)",
  },
  "metrics.projectAggregationAverage": {
    message: "평균",
    description:
      "Aggregation option on Application Metrics: a resource's instances averaged (Render's Average, w2/m854)",
  },
  "metrics.projectNothingToChartTitle": {
    message: "아직 차트로 표시할 항목이 없습니다",
    description:
      "Project Service Metrics page for a project with no service, cron job or data store (Render's words, w2/m854)",
  },
  "metrics.projectNothingToChartBody": {
    message:
      "이 프로젝트에는 아직 서비스, 크론 작업, 데이터 저장소가 없습니다. 하나를 추가하면 여기에 메트릭이 표시됩니다.",
    description:
      "Body of the Nothing to chart yet state (Render's words, w2/m854)",
  },
  "metrics.projectNoMatchTitle": {
    message: "필터와 일치하는 리소스가 없습니다",
    description:
      "Project Service Metrics page when the Resource type control keeps no section (Render's words, w2/m854)",
  },
  "metrics.projectNoMatchBody": {
    message:
      "이 프로젝트에는 선택한 유형의 리소스가 없습니다. 필터를 재설정하면 프로젝트의 모든 항목을 차트로 표시합니다.",
    description:
      "Body of the No resources match the filters state (Render's words, w2/m854)",
  },
  "metrics.projectNoMetricsTitle": {
    message: "아직 메트릭이 없습니다",
    description:
      "Project Service Metrics page when every chart answered with no data (Render's words, w2/m854)",
  },
  "metrics.projectNoMetricsBody": {
    message:
      "선택한 시간 범위와 필터에서 이 프로젝트의 어떤 리소스도 메트릭을 보고하지 않았습니다. 모두 방금 만들었다면 리소스가 실행되기 시작한 직후 데이터가 나타납니다. 그렇지 않으면 아래에서 필터를 재설정해 보세요.",
    description:
      "Body of the No metrics yet state; its button resets the filters (Render's words, w2/m854)",
  },
  "metrics.projectBackToProject": {
    message: "프로젝트로 돌아가기",
    description:
      "Button back to the project's overview from an empty or refused Service Metrics page (Render's words, w2/m854)",
  },
  "metrics.projectResetFilters": {
    message: "필터 재설정",
    description:
      "Button that returns the Service Metrics page's controls to their defaults (Render's words, w2/m854)",
  },
  "metrics.projectUnavailableTitle": {
    message: "이 프로젝트의 메트릭을 사용할 수 없습니다",
    description:
      "Title when a project's metrics are refused for too many resources (Render's words, w2/m854)",
  },
  "metrics.projectTooManyResourcesBody": {
    message:
      "이 프로젝트는 리소스가 너무 많아 아직 하나의 보기에서 메트릭을 표시할 수 없습니다.",
    description:
      "Body when a project has more resources than one metrics read covers (Render's too_many_resources, w2/m854)",
  },
  "metrics.viewActionsFor": {
    message: "{instance} 작업 보기",
    description:
      "Tooltip hint at the bottom of a Memory or CPU chart when hovering an instance's series (w4/717; Render's 'View actions for <slug>')",
  },
  "metrics.instanceActionsMenu": {
    message: "인스턴스 {instance} 작업",
    description:
      "Accessible name of the instance action card on Memory and CPU charts (w4/717)",
  },
  "metrics.filterToInstance": {
    message: "이 인스턴스로 필터링",
    description:
      "Chart instance menu item: filters the Application Metrics card to this instance (w4/717; Render's 'Filter to instance')",
  },
  "metrics.resetInstanceFilter": {
    message: "인스턴스 필터 초기화",
    description:
      "Chart instance menu item: removes this instance from the card's Instances filter (w4/717; Render's 'Reset instance filter')",
  },
  "metrics.viewInstanceLogs": {
    message: "인스턴스 로그 보기",
    description:
      "Chart instance menu item: opens the service's Logs tab filtered to this instance in a new tab (w4/717; Render's 'View instance logs')",
  },
  "metrics.copyInstanceId": {
    message: "인스턴스 ID 복사",
    description:
      "Chart instance menu item: copies the instance's full ID to the clipboard (w4/717; Render's 'Copy instance ID')",
  },
  "metrics.instanceIdCopied": {
    message: "인스턴스 ID를 복사했습니다",
    description:
      "Toast after Copy instance ID wrote the instance ID to the clipboard (w4/717)",
  },
  "metrics.instanceIdCopyFailed": {
    message: "인스턴스 ID를 복사하지 못했습니다",
    description: "Toast when the clipboard refused Copy instance ID (w4/717)",
  },
  "metrics.databaseEventGroup.databaseStatus": {
    message: "데이터베이스 상태",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.backups": {
    message: "백업",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.pitr": {
    message: "PITR",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007); PITR is point-in-time recovery",
  },
  "metrics.databaseEventGroup.upgrades": {
    message: "업그레이드",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.highAvailability": {
    message: "고가용성",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.maintenance": {
    message: "유지 관리",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.configuration": {
    message: "구성",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseAvailable": {
    message: "데이터베이스 사용 가능",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.SuspenderRemoved": {
    message: "데이터베이스 재개됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.SuspenderAdded": {
    message: "데이터베이스 일시 중지됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCreated": {
    message: "데이터베이스 생성됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestarted": {
    message: "데이터베이스 재시작됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUnavailable": {
    message: "데이터베이스 사용 불가",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupStarted": {
    message: "백업 시작됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupCompleted": {
    message: "백업 완료됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupFailed": {
    message: "백업 실패",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestoreSucceeded": {
    message: "복원 성공",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestoreFailed": {
    message: "복원 실패",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseWalArchiveFailed": {
    message: "WAL 아카이브 실패",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointStarted": {
    message: "PITR 체크포인트 시작됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointCompleted": {
    message: "PITR 체크포인트 완료됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointFailed": {
    message: "PITR 체크포인트 실패",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeStarted": {
    message: "업그레이드 시작됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeSucceeded": {
    message: "업그레이드 성공",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeFailed": {
    message: "업그레이드 실패",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseClusterLeaderChanged": {
    message: "HA 장애 조치",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseHAStatusChanged": {
    message: "HA 상태 변경됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseReadReplicaStale": {
    message: "읽기 복제본 지연",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.ReadReplicasChanged": {
    message: "읽기 복제본 변경됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.MaintenanceStarted": {
    message: "유지 관리 시작됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.MaintenanceEnded": {
    message: "유지 관리 종료됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseConnectionPoolChanged": {
    message: "연결 풀 변경됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseConnectionPoolEnabledChanged": {
    message: "연결 풀 전환됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCredentialsCreated": {
    message: "자격 증명 생성됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCredentialsDeleted": {
    message: "자격 증명 삭제됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseDiskAutoscalingEnabledChanged": {
    message: "디스크 자동 확장 변경됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseDiskSizeGiBChanged": {
    message: "디스크 크기 변경됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseParameterOverridesChanged": {
    message: "매개변수 재정의 변경됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePlanChanged": {
    message: "플랜 변경됨",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.eventsPicker": {
    message: "이벤트",
    description:
      "Metrics toolbar button opening the events picker, beside the count of picked event types (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerSearch": {
    message: "이벤트 검색",
    description:
      "Search box of the Metrics events picker (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerHideGroup": {
    message: "{group} 항목 숨기기",
    description:
      "Accessible label of the button collapsing a group of the Metrics events picker; group is the group's name (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerShowGroup": {
    message: "{group} 항목 표시",
    description:
      "Accessible label of the button expanding a collapsed group of the Metrics events picker; group is the group's name (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerNoMatches": {
    message: "일치하는 결과가 없습니다.",
    description:
      "The Metrics events picker when its search matches no event type (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerResetSearch": {
    message: "검색 초기화",
    description:
      "Link clearing the Metrics events picker's search when it matches nothing (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineShow": {
    message: "이벤트 타임라인 표시",
    description:
      "Tooltip and accessible label of the Metrics toolbar toggle while the event timeline is hidden (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineHide": {
    message: "이벤트 타임라인 숨기기",
    description:
      "Tooltip and accessible label of the Metrics toolbar toggle while the event timeline shows (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineCollapse": {
    message: "타임라인 접기",
    description:
      "Accessible label of the button closing the event timeline's small-screen overlay (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.30m": {
    message: "지난 30분 동안 아무 일도 없었습니다.",
    description:
      "The event timeline's empty state under No events, for the last 30 min range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.1h": {
    message: "지난 1시간 동안 아무 일도 없었습니다.",
    description:
      "The event timeline's empty state under No events, for the last hour range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.4h": {
    message: "지난 4시간 동안 아무 일도 없었습니다.",
    description:
      "The event timeline's empty state under No events, for the last 4 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.12h": {
    message: "지난 12시간 동안 아무 일도 없었습니다.",
    description:
      "The event timeline's empty state under No events, for the last 12 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.24h": {
    message: "지난 24시간 동안 아무 일도 없었습니다.",
    description:
      "The event timeline's empty state under No events, for the last 24 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.2d": {
    message: "지난 2일 동안 아무 일도 없었습니다.",
    description:
      "The event timeline's empty state under No events, for the last 2 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.7d": {
    message: "지난 7일 동안 아무 일도 없었습니다.",
    description:
      "The event timeline's empty state under No events, for the last 7 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.14d": {
    message: "지난 14일 동안 아무 일도 없었습니다.",
    description:
      "The event timeline's empty state under No events, for the last 14 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.30d": {
    message: "지난 30일 동안 아무 일도 없었습니다.",
    description:
      "The event timeline's empty state under No events, for the last 30 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.custom": {
    message: "이 기간에는 아무 일도 없었습니다.",
    description:
      "The event timeline's empty state under No events, for a custom range (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineResetFilters": {
    message: "필터 초기화",
    description:
      "Link under the event timeline's empty state while the events picker picks nothing: picks every event type again (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineOlderNotLoaded": {
    message: "이전 이벤트를 불러오지 않음",
    description:
      "Event timeline title when the 2,000 loaded events hold none of the window's older part (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineLoadedFrom": {
    message: "불러온 이벤트는 {time}부터입니다.",
    description:
      "Event timeline line under Older events not loaded; time is the oldest loaded event's date and time (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineBeforeNotLoaded": {
    message: "{time} 이전 이벤트는 불러오지 않았습니다.",
    description:
      "Line closing an event timeline the 2,000-event cap cut short; time is the oldest loaded event's date and time (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailFrom": {
    message: "이전",
    description:
      "Label of a selected database event's detail in the event timeline: the plan before the change (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailTo": {
    message: "이후",
    description:
      "Label of a selected database event's detail in the event timeline: the plan after the change (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailUpdatePlan": {
    message: "컴퓨팅 플랜 업데이트",
    description:
      "Action on a selected plan change in the event timeline when the database is still on that plan: opens its plan page in a new tab (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailReason": {
    message: "원인",
    description:
      "Label of a selected database event's detail in the event timeline: why it happened (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailDatabaseOom": {
    message: "데이터베이스의 메모리가 부족했습니다.",
    description:
      "The Reason of a selected database outage the database's running out of memory caused (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailTrigger": {
    message: "트리거",
    description:
      "Label of a selected database event's detail in the event timeline: who or what started it (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailRestartedByYou": {
    message: "내가 재시작함",
    description:
      "The Trigger of a database restart the viewer made (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailRestartedBy": {
    message: "{user}님이 재시작함",
    description:
      "The Trigger of a database restart another member made; user is their email (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailStartedByYou": {
    message: "내가 시작함",
    description:
      "The Trigger of a database upgrade the viewer started (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailStartedBy": {
    message: "{user}님이 시작함",
    description:
      "The Trigger of a database upgrade or backup another member started; user is their email (Render's wording, w37/m1007, w37/m1114)",
  },
  "metrics.eventDetailChangedByYou": {
    message: "내가 변경함",
    description:
      "The Trigger of a database HA status change the viewer made (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailChangedBy": {
    message: "{user}님이 변경함",
    description:
      "The Trigger of a database HA status change another member made; user is their email (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailSystemTrigger": {
    message: "bex",
    description:
      "The Trigger of a system-initiated database HA status change (Render's 'Render' with bex for Render, w37/m1114)",
  },
  "metrics.eventDetailDuration": {
    message: "소요 시간",
    description:
      "Label of a selected backup or PITR checkpoint event's runtime detail in the event timeline (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailBackupRetriesExhausted": {
    message: "모든 재시도 실패",
    description:
      "Reason row on a failed backup or PITR checkpoint event whose retries were exhausted (Render's RETRIES_EXHAUSTED wording, w37/m1114)",
  },
  "metrics.eventDetailBackupTimedOut": {
    message: "시간 초과",
    description:
      "Reason row on a failed backup or PITR checkpoint event that hit its deadline (Render's TIMED_OUT wording, w37/m1114)",
  },
  "metrics.eventDetailSourceDatabase": {
    message: "원본 데이터베이스",
    description:
      "Label of the source database link on a selected Database restored event (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailRestoredTo": {
    message: "복원 시점",
    description:
      "Label of the point-in-time target timestamp on a selected Database restored event (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailBilling": {
    message: "결제",
    description:
      "The Trigger of a selected database suspension billing made (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailManuallySuspendedBy": {
    message: "{user}님이 수동으로 일시 중지함",
    description:
      "The Trigger of a selected database suspension a member made; user is their email, the viewer's too (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailBillingSuspensionResolved": {
    message: "결제 정지 해제됨",
    description:
      "The Trigger of a selected database resumption that ended a billing suspension (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailManuallyResumedBy": {
    message: "{user}님이 수동으로 재개함",
    description:
      "The Trigger of a selected database resumption a member made; user is their email, the viewer's too (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailNewPrimary": {
    message: "새 기본 인스턴스",
    description:
      "Label of a selected database event's detail in the event timeline: the instance a failover promoted (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailAbout": {
    message: "정보",
    description:
      "Label of a selected database event's detail in the event timeline: a note on what it means (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailWalArchiveFailed": {
    message:
      "bex가 이 시각 이후의 선행 기록 로그(WAL) 파일을 아카이브하지 못했습니다. 특정 시점 복구로 이후 시각까지 복원하지 못할 수 있습니다.",
    description:
      "The About of a selected WAL archive failure (Render's wording with bex for Render, w37/m1007)",
  },
  "metrics.eventDetailStatus": {
    message: "상태",
    description:
      "Label of a selected deploy event's status row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSource": {
    message: "소스",
    description:
      "Label of a selected deploy event's commit or image source row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployId": {
    message: "배포 ID",
    description:
      "Label of a selected deploy event's copyable deploy ID row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRollback": {
    message: "롤백",
    description:
      "Action button on a selected deploy event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusLive": {
    message: "라이브",
    description:
      "Status badge for a live deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusPreviouslyLive": {
    message: "이전 라이브",
    description:
      "Status badge for a deactivated deploy that was previously live in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusFailed": {
    message: "실패",
    description:
      "Status badge for a failed deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusCanceled": {
    message: "취소됨",
    description:
      "Status badge for a canceled deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusInProgress": {
    message: "진행 중",
    description:
      "Status badge for an in-progress deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailBuildCacheCleared": {
    message: "(빌드 캐시 삭제됨)",
    description:
      "Suffix appended to a deploy event trigger when the build cache was cleared (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployLoadError": {
    message: "이 배포의 커밋, 트리거 및 사유를 불러올 수 없습니다.",
    description:
      "Fallback notice shown in a selected deploy event when deploy details fail to load (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailCopyDeployId": {
    message: "배포 ID 복사",
    description:
      "Accessible label for the copy deploy ID button in the event timeline (w37/m1064)",
  },
  "metrics.eventDetailDeployIdCopied": {
    message: "배포 ID가 복사되었습니다",
    description:
      "Toast shown after copying a deploy ID from the event timeline (w37/m1064)",
  },
  "metrics.eventDetailCopyFailed": {
    message: "클립보드에 복사할 수 없습니다",
    description:
      "Toast shown if copying a deploy ID from the event timeline fails (w37/m1064)",
  },
  "metrics.eventDetailCanceledViaApi": {
    message: "API를 통해 취소됨",
    description:
      "Cancel reason for a deploy canceled with an API key without a named user (w37/m1064)",
  },
  "metrics.eventDetailCanceledWhenBuildStarted": {
    message: "빌드 {build} 시작 시 취소됨",
    description:
      "Cancel reason for a deploy superseded by a new build; build is the build ID (w37/m1064)",
  },
  "metrics.eventDetailDeployTimedOut": {
    message: "{seconds}초 후 시간이 초과되었습니다.",
    description:
      "Fallback failure reason for a deploy that timed out; seconds is the timeout duration (w37/m1064)",
  },
  "metrics.eventDetailBuildFailed": {
    message: "빌드 {buildId}이(가) 실패했습니다.",
    description:
      "Fallback failure reason when a deploy ended because a build failed; buildId is the build ID (w37/m1064)",
  },
  "metrics.eventDetailServerAvailableAbout": {
    message: "최근 실패한 인스턴스가 이제 정상 상태로 보고되고 있습니다.",
    description:
      "About text for a selected Service recovered event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewAppLogs": {
    message: "앱 로그 보기",
    description:
      "Action button on a selected Instance failed event opening filtered app logs (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailFilterMetrics": {
    message: "메트릭 필터링",
    description:
      "Action button on a selected Instance failed event opening metrics filtered to the instance (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailOomSamplingNote": {
    message:
      "차트는 15초마다 데이터를 샘플링합니다. 이 인스턴스의 메모리가 빠르게 고갈된 경우 메모리 급증이 표시되지 않을 수 있습니다.",
    description:
      "Ghost notice shown on an OOM-killed Instance failed event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSystemRedeployAbout": {
    message:
      "bex는 플랫폼 안정성을 유지하기 위해 주기적으로 무중단 유지보수를 실행합니다.",
    description:
      "About text for a selected zero-downtime redeploy event in the event timeline (Render's wording with bex for Render, w37/m1064)",
  },
  "metrics.eventDetailSkippedCommit": {
    message: "건너뛴 커밋",
    description:
      "Label for the skipped commit SHA row of a Commit ignored event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailCommitIgnoredAbout": {
    message:
      "커밋 메시지에서 건너뛰기 문구가 발견되어 이 커밋은 배포되지 않았습니다.",
    description:
      "About text for a selected Commit ignored event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailManageSettings": {
    message: "설정 관리",
    description:
      "Action button opening a service's relevant Settings or Compute section from the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewDocs": {
    message: "문서 보기",
    description:
      "Action button opening autoscaling documentation from a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailInstances_other": {
    message: "인스턴스 {count}개",
    description:
      "Instance count in From/To scaling event details in the event timeline (w37/m1064)",
  },
  "metrics.eventDetailAutoscalingCpuAboveTarget": {
    message: "CPU 목표 초과",
    description:
      "Autoscaling reason when CPU utilization exceeded its target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingMemoryAboveTarget": {
    message: "메모리 목표 초과",
    description:
      "Autoscaling reason when memory utilization exceeded its target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingBelowTarget": {
    message: "모든 메트릭이 목표 미만",
    description:
      "Autoscaling reason when scaling down because all tracked metrics are below target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailTargetCpu": {
    message: "목표 CPU 사용률",
    description:
      "Label for target CPU percentage on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailTargetMemory": {
    message: "목표 메모리 사용률",
    description:
      "Label for target memory percentage on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailMinInstances": {
    message: "최소 인스턴스",
    description:
      "Label for minimum instance count on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailMaxInstances": {
    message: "최대 인스턴스",
    description:
      "Label for maximum instance count on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailNewBranch": {
    message: "새 브랜치",
    description:
      "Label for the replacement branch on a selected Branch deleted event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeletedBranch": {
    message: "삭제된 브랜치",
    description:
      "Label for the deleted branch on a selected Branch deleted event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailBranchDeletedAbout": {
    message:
      "이 서비스가 추적하던 브랜치가 삭제되었습니다. 이제 이 서비스는 {branch} 브랜치를 추적합니다.",
    description:
      "About text for a selected Branch deleted event; branch is the new branch name (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderParentService": {
    message: "상위 서비스",
    description:
      "Trigger row for a suspension caused by a parent service (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderMonthlyQuota": {
    message: "월간 할당량 초과",
    description:
      "Trigger row for a suspension caused by exceeding monthly quota (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderStuckCrashlooping": {
    message:
      "이 서비스는 24시간 동안 여러 차례 시작 실패를 보고했습니다. 사용량에 대한 요금 청구를 중지하기 위해 자동으로 일시 중단되었습니다.",
    description:
      "Trigger row for a suspension caused by repeated startup failures (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderFreeTierEgress": {
    message: "무료 등급 사용량 초과",
    description:
      "Trigger row for a suspension caused by exceeding free tier usage (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewDisk": {
    message: "디스크 보기",
    description:
      "Action button on a selected Disk snapshot restored event opening the Disk page (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRestoredByYou": {
    message: "내가 복원함",
    description:
      "Trigger row for a disk snapshot restored by the viewer (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRestoredBy": {
    message: "{user}이(가) 복원함",
    description:
      "Trigger row for a disk snapshot restored by another member; user is their email (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSnapshot": {
    message: "스냅샷",
    description:
      "Label for the snapshot timestamp row on a selected Disk snapshot restored event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSnapshotTaken": {
    message: "{time}에 생성됨",
    description:
      "Value for the Snapshot row on a Disk snapshot restored event; time is the snapshot creation timestamp (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailInstance": {
    message: "인스턴스",
    description:
      "Label for the instance ID row on a selected Disk snapshot restored event (Render's wording, w37/m1064)",
  },
  "metrics.serviceEventGroup.deploy": {
    message: "배포",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.serviceStatus": {
    message: "서비스 상태",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.scaling": {
    message: "확장",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.maintenance": {
    message: "유지 관리",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.maintenanceMode": {
    message: "유지 보수 모드",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.edgeCache": {
    message: "엣지 캐시",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventType.DeployStarted": {
    message: "배포 시작됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.DeployEnded": {
    message: "배포 종료됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.InitialDeployHookStarted": {
    message: "초기 배포 훅 시작됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.InitialDeployHookEnded": {
    message: "초기 배포 훅 종료됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SuspenderRemoved": {
    message: "재개됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SuspenderAdded": {
    message: "일시 중지됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.DiskSnapshotRestored": {
    message: "디스크 스냅샷 복원됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServerFailed": {
    message: "인스턴스 실패",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServiceResumed": {
    message: "서비스 재개됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServiceSuspended": {
    message: "서비스 일시 중지됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServerAvailable": {
    message: "서비스 복구됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingStarted": {
    message: "자동 확장 시작됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingEnded": {
    message: "자동 확장 종료됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingConfigChanged": {
    message: "자동 확장 구성 변경됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ExtraInstancesChanged": {
    message: "인스턴스 수 변경됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.BranchDeleted": {
    message: "브랜치 변경됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.CommitIgnored": {
    message: "커밋 무시됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.PlanChanged": {
    message: "컴퓨팅 플랜 변경됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceStarted": {
    message: "유지 관리 시작됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceEnded": {
    message: "유지 관리 종료됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SystemRedeployStarted": {
    message: "유지 관리 배포 시작됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SystemRedeployEnded": {
    message: "유지 관리 배포 종료됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceModeEnabled": {
    message: "유지 보수 모드 구성 변경됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceModeURIUpdated": {
    message: "유지 보수 모드 URI 업데이트됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCacheEnabled": {
    message: "엣지 캐시 활성화됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCacheDisabled": {
    message: "엣지 캐시 비활성화됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCachePurged": {
    message: "엣지 캐시 삭제됨",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
};

export default koMetrics;
