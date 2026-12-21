import type { TranslationEntry } from "@/i18n";

const jaMetrics: Record<string, TranslationEntry> = {
  "metrics.cpuCores": {
    message: "{value} コア",
    description:
      "A CPU amount in cores (a limit or the latest usage); value is a decimal such as 0.100 (w4/566)",
  },
  "metrics.eventsTitle": {
    message: "イベントタイムライン",
    description:
      "Metrics-page timeline of service events in the selected range",
  },
  "metrics.eventsFilterLabel": {
    message: "イベントをフィルター",
    description: "Accessible label for the Metrics event category filter",
  },
  "metrics.eventsFilterAll": {
    message: "すべてのイベント",
    description: "All event categories",
  },
  "metrics.eventsLoading": {
    message: "イベントを読み込み中…",
    description: "Event timeline loading state",
  },
  "metrics.eventsError": {
    message: "イベントを読み込めませんでした。",
    description: "Event timeline error state",
  },
  "metrics.eventsEmptyTitle": {
    message: "イベントなし",
    description: "Event timeline empty-state title",
  },
  "metrics.eventsChanged": {
    message: "サービスが変更されました",
    description: "Fallback event timeline label",
  },
  "metrics.eventMarkersLabel": {
    message: "サービスイベント",
    description: "Accessible label for the event-marker strip above a chart",
  },
  "metrics.eventMarkerCluster_other": {
    message: "{count} 件のイベント",
    description:
      "Accessible label for a clustered chart event marker (count badge, plural)",
  },
  "metrics.eventMarkerClusterHint_other": {
    message: "クリックして {count} 件のイベントを表示",
    description:
      "Footer line of a chart event cluster's hover tooltip on a page whose charts zoom: clicking the count badge zooms to the cluster's events (Render's wording, w37/m925)",
  },
  "metrics.eventMarkerClusterZoom_other": {
    message: "{count} 件のイベントにズーム",
    description:
      "Accessible label for a chart event cluster's count badge that zooms the page's time range to the cluster's events (w37/m925)",
  },
  "metrics.lineChartLabel_other": {
    message: "{count} 個のデータポイントを持つ折れ線グラフ",
    description:
      "Accessible name of a metrics line chart; count is the number of distinct sample times (plural)",
  },
  "metrics.chartClickToFilter": {
    message: "クリックして絞り込む",
    description:
      "Tooltip hint for a request series that applies a filter when clicked",
  },
  "metrics.barChartLabel_other": {
    message: "{count} 個のデータポイントを持つ棒グラフ",
    description:
      "Accessible name of a metrics bar chart; count is the number of time buckets (plural)",
  },
  "metrics.barValueAt": {
    message: "{time} の値: {value}",
    description:
      "Accessible name of one focusable bar: its formatted value (e.g. 42 or 1.2K) and its local sample time",
  },
  "metrics.chartEmptyRange.30m": {
    message: "過去30分のデータはありません",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.1h": {
    message: "過去1時間のデータはありません",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.4h": {
    message: "過去4時間のデータはありません",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.12h": {
    message: "過去12時間のデータはありません",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.24h": {
    message: "過去24時間のデータはありません",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.2d": {
    message: "過去2日間のデータはありません",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.7d": {
    message: "過去7日間のデータはありません",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.14d": {
    message: "過去14日間のデータはありません",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.30d": {
    message: "過去30日間のデータはありません",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.custom": {
    message: "{range}のデータはありません",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.resetZoom": {
    message: "ズームをリセット",
    description:
      "Button on a Recent Metrics card while a drag zooms it: returns the card to its 48 hours (Render's wording, w37/005)",
  },
  "metrics.chartEmpty": {
    message: "期間内のデータなし",
    description:
      "Default empty state of a metrics chart when the settled query returned no samples in the selected time range",
  },
  "metrics.eventMarkerHint": {
    message: "クリックしてイベントの詳細を表示",
    description:
      "Footer line of a single chart event badge's tooltip on a page whose badges select their event: a click opens the event in the event timeline (Render's wording, w37/006)",
  },
  "metrics.eventMarkerDeselectHint": {
    message: "クリックして選択を解除",
    description:
      "Footer line of the selected chart event badge's tooltip: a second click deselects the event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineBack": {
    message: "概要に戻る",
    description:
      "Accessible label of the event timeline's back button while it shows one event: returns to the list of events (Render's wording, w37/006)",
  },
  "metrics.eventTimelinePrevious": {
    message: "前へ",
    description:
      "Event timeline button while it shows one event: shows the next older event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineNext": {
    message: "次へ",
    description:
      "Event timeline button while it shows one event: shows the next newer event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineViewDeployLogs": {
    message: "デプロイログを表示",
    description:
      "Event timeline action on a deploy's event: opens the deploy's page with its logs in a new tab (Render's wording, w37/006)",
  },
  "metrics.eventDeployStarted": {
    message: "デプロイ開始",
    description: "Chart event-marker label: a deploy began",
  },
  "metrics.eventDeployStartedFor": {
    message: "{commit} のデプロイ開始",
    description:
      "Chart event-marker label, Render's `P`: a deploy began, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployLiveFor": {
    message: "{commit} のデプロイが公開",
    description:
      "Chart event-marker label, Render's `P`: a deploy went live, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployLive": {
    message: "デプロイが公開",
    description: "Chart event-marker label: a deploy went live (no commit id)",
  },
  "metrics.eventDeployFailedFor": {
    message: "{commit} のデプロイ失敗",
    description:
      "Chart event-marker label, Render's `P`: a deploy failed, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployFailed": {
    message: "デプロイ失敗",
    description: "Chart event-marker label: a deploy failed",
  },
  "metrics.eventDeployCanceledFor": {
    message: "{commit} のデプロイをキャンセル",
    description:
      "Chart event-marker label, Render's `P`: a deploy was canceled, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployCanceled": {
    message: "デプロイをキャンセル",
    description: "Chart event-marker label: a deploy was canceled",
  },
  "metrics.eventDeployEnded": {
    message: "デプロイ終了",
    description:
      "Chart event-marker label: a deploy finished with an unrecognized status",
  },
  "metrics.eventServerFailedFor": {
    message: "インスタンスの障害: {instance}",
    description:
      "Chart event-marker label, Render's `P`: an instance failed, naming its last five instance-id characters (w37/033)",
  },
  "metrics.eventCommitIgnoredFor": {
    message: "{commit} のデプロイをスキップ",
    description:
      "Chart event-marker label, Render's `P`: a commit was ignored, with its short commit SHA (w37/033)",
  },
  "metrics.eventMaintenanceModeEnabled": {
    message: "メンテナンスモードを有効化",
    description:
      "Chart event-marker label and Events row title, Render's `P`: maintenance mode was turned on (w37/033, w3-routine/254)",
  },
  "metrics.eventMaintenanceModeDisabled": {
    message: "メンテナンスモードを無効化",
    description:
      "Chart event-marker label and Events row title, Render's `P`: maintenance mode was turned off (w37/033, w3-routine/254)",
  },
  "metrics.eventInitialDeployHookSucceeded": {
    message: "初回デプロイフックが成功",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook succeeded (w37/033)",
  },
  "metrics.eventInitialDeployHookFailed": {
    message: "初回デプロイフックが失敗",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook failed (w37/033)",
  },
  "metrics.eventInitialDeployHookCanceled": {
    message: "初回デプロイフックをキャンセル",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook was canceled (w37/033)",
  },
  "metrics.eventBuildStarted": {
    message: "ビルド開始",
    description: "Chart event-marker label: an image build began",
  },
  "metrics.eventBuildEnded": {
    message: "ビルド終了",
    description: "Chart event-marker label: an image build finished",
  },
  "metrics.eventPreDeployStarted": {
    message: "プレデプロイ開始",
    description: "Chart event-marker label: the pre-deploy command began",
  },
  "metrics.eventPreDeployEnded": {
    message: "プレデプロイ終了",
    description: "Chart event-marker label: the pre-deploy command finished",
  },
  "metrics.eventJobRunEnded": {
    message: "ジョブ終了",
    description: "Chart event-marker label: a one-off job finished",
  },
  "metrics.eventBranchDeleted": {
    message: "ブランチを削除",
    description: "Chart event-marker label: the tracked Git branch was deleted",
  },
  "metrics.eventServerRestarted": {
    message: "サーバーを再起動",
    description: "Chart event-marker label: the service was restarted",
  },
  "metrics.eventSuspendedByYou": {
    message: "あなたにより一時停止",
    description:
      "Chart event-marker label, Render's: the viewer suspended the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventSuspendedByTeamMember": {
    message: "チームメンバーにより一時停止",
    description:
      "Chart event-marker label, Render's: another member suspended the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventSuspendedByPlatform": {
    message: "bex により一時停止",
    description:
      'Chart event-marker label: the platform suspended the service or database (Render\'s "Suspended by Render", w37/m1013, w37/032)',
  },
  "metrics.eventResumedByYou": {
    message: "あなたにより再開",
    description:
      "Chart event-marker label, Render's: the viewer resumed the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventResumedByTeamMember": {
    message: "チームメンバーにより再開",
    description:
      "Chart event-marker label, Render's: another member resumed the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventResumedByPlatform": {
    message: "bex により再開",
    description:
      'Chart event-marker label: the platform lifted its suspension of the service or database (Render\'s "Resumed by Render", w37/m1013, w37/032)',
  },
  "metrics.eventManuallyScaledInstances": {
    message: "インスタンスを手動スケーリング",
    description:
      "Chart event-marker label, Render's `P`: manual scaling changed the instance count (w37/033)",
  },
  "metrics.eventAutoscalingStarted": {
    message: "オートスケーリング開始",
    description:
      "Chart event-marker label: autoscaling began (no instance counts)",
  },
  "metrics.eventAutoscalingStartingUp": {
    message: "オートスケーラーがスケールアップを開始",
    description:
      "Chart event-marker label, Render's `P`: autoscaler began scaling up (w37/033)",
  },
  "metrics.eventAutoscalingStartingDown": {
    message: "オートスケーラーがスケールダウンを開始",
    description:
      "Chart event-marker label, Render's `P`: autoscaler began scaling down (w37/033)",
  },
  "metrics.eventAutoscalingEnded": {
    message: "オートスケーリング終了",
    description:
      "Chart event-marker label: autoscaling finished (no instance counts)",
  },
  "metrics.eventAutoscalingScaledUp": {
    message: "オートスケーラーがスケールアップ完了",
    description:
      "Chart event-marker label, Render's `P`: autoscaler finished scaling up (w37/033)",
  },
  "metrics.eventAutoscalingScaledDown": {
    message: "オートスケーラーがスケールダウン完了",
    description:
      "Chart event-marker label, Render's `P`: autoscaler finished scaling down (w37/033)",
  },
  "metrics.eventAutoscalingChanged": {
    message: "オートスケーリング設定を変更",
    description: "Chart event-marker label: autoscaling settings changed",
  },
  "metrics.eventAutoscalingDisabled": {
    message: "オートスケーリングを無効化",
    description:
      "Chart event-marker label, Render's `P`: autoscaling was turned off (w37/033)",
  },
  "metrics.eventPlanChanged": {
    message: "インスタンスタイプを変更",
    description: "Chart event-marker label: the service's plan changed",
  },
  "metrics.databaseEventMarkersLabel": {
    message: "データベースイベント",
    description:
      "Accessible label for the event-marker strip above a Postgres's chart (w37/m969)",
  },
  "metrics.eventDatabaseCreated": {
    message: "データベースを作成",
    description:
      "Postgres chart event-marker label, Render's: the database was created (w37/m969)",
  },
  "metrics.eventDatabaseAvailable": {
    message: "データベースが利用可能",
    description:
      "Postgres chart event-marker label, Render's: the database became available (w37/m969)",
  },
  "metrics.eventDatabaseUnavailable": {
    message: "データベースが利用不可",
    description:
      "Postgres chart event-marker label, Render's: the database became unavailable (w37/m969)",
  },
  "metrics.eventDatabaseUnavailableOom": {
    message: "データベースが利用不可 (OOM)",
    description:
      "Postgres chart event-marker label, Render's: the database became unavailable because it ran out of memory (w37/m969)",
  },
  "metrics.eventDatabaseRestarted": {
    message: "データベースを再起動",
    description:
      "Postgres chart event-marker label, Render's: the database was restarted (w37/m969)",
  },
  "metrics.eventDatabaseBackupStarted": {
    message: "バックアップを開始",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) started (w37/m969)",
  },
  "metrics.eventDatabaseBackupCompleted": {
    message: "バックアップが完了",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) completed (w37/m969)",
  },
  "metrics.eventDatabaseBackupFailed": {
    message: "バックアップに失敗",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) failed (w37/m969)",
  },
  "metrics.eventDatabaseRestored": {
    message: "データベースを復元",
    description:
      "Postgres chart event-marker label, Render's: a restore into the database succeeded (w37/m969)",
  },
  "metrics.eventDatabaseRestoreFailed": {
    message: "データベースの復元に失敗",
    description:
      "Postgres chart event-marker label, Render's: a restore into the database failed (w37/m969)",
  },
  "metrics.eventDatabaseWalArchiveFailed": {
    message: "データベースの WAL アーカイブに失敗",
    description:
      "Postgres chart event-marker label, Render's: WAL stopped reaching the archive (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointStarted": {
    message: "PITR チェックポイントを開始",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint (base backup) started (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointCompleted": {
    message: "PITR チェックポイントが完了",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint completed (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointFailed": {
    message: "PITR チェックポイントに失敗",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint failed (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeStarted": {
    message: "データベースのアップグレードを開始",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade started (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeSucceeded": {
    message: "データベースのアップグレードに成功",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade succeeded (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeFailed": {
    message: "データベースのアップグレードに失敗",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade failed (w37/m969)",
  },
  "metrics.eventDatabaseHaStatusChanged": {
    message: "HA ステータスを変更",
    description:
      "Postgres chart event-marker label, Render's: high availability was turned on or off (w37/m969)",
  },
  "metrics.eventDatabaseFailoverStarted": {
    message: "HA フェイルオーバーを開始",
    description:
      "Postgres chart event-marker label, Render's: an HA failover started, no new primary yet (w37/m969)",
  },
  "metrics.eventDatabaseFailoverCompleted": {
    message: "HA フェイルオーバーが完了",
    description:
      "Postgres chart event-marker label, Render's: an HA failover completed, a standby became the primary (w37/m969)",
  },
  "metrics.eventDatabaseReadReplicasChanged": {
    message: "リードレプリカを変更",
    description:
      "Postgres chart event-marker label, Render's: the read replicas were changed (w37/m969)",
  },
  "metrics.eventDatabaseReadReplicaStale": {
    message: "データベースのリードレプリカが古い状態",
    description:
      "Postgres chart event-marker label, Render's: a read replica stopped syncing with its primary (w37/m969)",
  },
  "metrics.eventDatabasePlanChanged": {
    message: "データベースのプランを変更",
    description:
      "Postgres chart event-marker label, Render's: the database's plan changed (w37/m969)",
  },
  "metrics.eventDatabaseDiskSizeChanged": {
    message: "ディスクサイズを変更",
    description:
      "Postgres chart event-marker label, Render's: the database's disk was resized (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingEnabled": {
    message: "データベースのディスク自動スケーリングを有効化",
    description:
      "Postgres chart event-marker label, Render's: disk autoscaling was turned on (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingDisabled": {
    message: "データベースのディスク自動スケーリングを無効化",
    description:
      "Postgres chart event-marker label, Render's: disk autoscaling was turned off (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingChanged": {
    message: "ディスク自動スケーリングを変更",
    description:
      "Postgres chart event-marker label, Render's events-picker name: disk autoscaling was turned on or off, an event that did not record which (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolEnabled": {
    message: "データベースのコネクションプールを有効化",
    description:
      "Postgres chart event-marker label, Render's: the connection pool was turned on (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolDisabled": {
    message: "データベースのコネクションプールを無効化",
    description:
      "Postgres chart event-marker label, Render's: the connection pool was turned off (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolToggled": {
    message: "コネクションプールを切り替え",
    description:
      "Postgres chart event-marker label, Render's events-picker name: the connection pool was turned on or off, an event that did not record which (w37/m969)",
  },
  "metrics.eventDatabaseCredentialsCreated": {
    message: "データベースの認証情報を作成",
    description:
      "Postgres chart event-marker label, Render's: database credentials were created (w37/m969)",
  },
  "metrics.eventDatabaseCredentialsDeleted": {
    message: "データベースの認証情報を削除",
    description:
      "Postgres chart event-marker label, Render's: database credentials were deleted (w37/m969)",
  },
  "metrics.eventDatabaseChanged": {
    message: "データベースを変更",
    description:
      "Postgres chart event-marker fallback label for an event without a type (w37/m969)",
  },
  "metrics.networkTitle": {
    message: "ネットワークメトリクス",
    description: "Network metrics card title",
  },
  "metrics.networkDescription": {
    message: "全インスタンスの集計",
    description: "Network metrics card description",
  },
  "metrics.totalRequests": {
    message: "リクエスト合計",
    description: "Network metrics chart section title",
  },
  "metrics.totalRequestsSeries": {
    message: "リクエスト合計",
    description:
      "Name of an ungrouped Total Requests series in its tooltip and in the legend under its bars, as Render names it (w2/100)",
  },
  "metrics.responseTimes": {
    message: "レスポンスタイム",
    description: "Network metrics chart section title",
  },
  "metrics.percentile": {
    message: "パーセンタイル",
    description: "Response Times section control label",
  },
  "metrics.percentileAll": {
    message: "すべて",
    description:
      "Percentile dropdown option that overlays p50/p75/p90/p99 on one chart",
  },
  "metrics.requestsCount_other": {
    message: "{formatted} 件のリクエスト",
    description:
      "Aggregate request count beside the Total Requests section title (plural; {formatted} is the locale-formatted count)",
  },
  "metrics.bandwidthResolution": {
    message: "このグラフは1時間につき1つのデータポイントを表示します。",
    description: "Resolution note below the Outbound Bandwidth chart",
  },
  "metrics.outboundBandwidth": {
    message: "送信帯域幅",
    description: "Network metrics chart section title",
  },
  "metrics.trafficSourceHttp": {
    message: "HTTP レスポンス",
    description:
      "Outbound Bandwidth line and Usage this month row for HTTP responses to visitors, Render's traffic type http (w6/m868)",
  },
  "metrics.trafficSourceWebsocket": {
    message: "WebSocket レスポンス",
    description:
      "Outbound Bandwidth line for WebSocket responses, Render's traffic type websocket (w6/m868)",
  },
  "metrics.trafficSourceNat": {
    message: "サービス発信",
    description:
      "Outbound Bandwidth line and Usage this month row for traffic the service starts itself to the internet (and all of a Postgres's or Key Value's), Render's traffic type nat (w6/m868)",
  },
  "metrics.trafficSourcePrivateLink": {
    message: "サービス発信 (Private Link)",
    description:
      "Usage this month row for traffic over a private link, Render's traffic type privatelink; bex has none, so it reads 0 (w6/m868)",
  },
  "metrics.usageThisMonth": {
    message: "今月の使用量",
    description:
      "Title of the box under the Outbound Bandwidth chart; the month's total sits beside it and each traffic type's figure under it (w6/m868)",
  },
  "metrics.usageWebsocket": {
    message: "Websocket レスポンス",
    description:
      "Usage this month row for WebSocket responses; Render spells it Websocket here and WebSocket on the chart (w6/m868)",
  },
  "metrics.monthToDateBandwidthError": {
    message: "今月の帯域幅を読み込めませんでした。更新してみてください",
    description:
      "Month-to-date bandwidth footer when the query failed with no value — distinct from a known zero and from the chart's bandwidthError (w4/090)",
  },
  "metrics.bandwidthDegraded": {
    message: "一部のデータのみ",
    description:
      "Badge on the Outbound Bandwidth chart when an egress source's health check failed inside the window (w1/m50)",
  },
  "metrics.bandwidthDegradedDetail": {
    message:
      "この期間の一部で {sources} の送信元が異常な状態でした。帯域幅が実際より少なく計測されている可能性があります。",
    description:
      "Tooltip expanding the Partial data badge; {sources} is the comma-joined raw source tokens (http/websocket/direct)",
  },
  "metrics.bandwidthError": {
    message: "帯域幅を読み込めませんでした。更新してみてください",
    description:
      "Bandwidth chart body when the query itself failed (network/server error, not an empty window)",
  },
  "metrics.sourceNotConfigured": {
    message: "メトリクスのソースが設定されていません",
    description: "Shown when bex-api reports no metrics backend is wired up",
  },
  "metrics.chartError": {
    message: "このメトリクスを読み込めませんでした",
    description:
      "Shown when a metrics query fails with a real error (not a 503/no-data) — distinct from the empty 'No data in range' state (w9/m86)",
  },
  "metrics.chartThrottled": {
    message: "追いついています。トラフィックが一時的に制限されました",
    description:
      "Cold-load state when a metrics read was shed (RATE_LIMITED / AUTH_OVERLOADED) with no cached series — transient, not 'metrics unavailable' (w4/m100)",
  },
  "metrics.chartStaleThrottled": {
    message: "キャッシュされたデータを表示中です。一時的な制限後に更新します",
    description:
      "Warm-cache banner when a metrics refetch was throttled; cached series remain visible but must not read as current (w4/m100)",
  },
  "metrics.applicationTitle": {
    message: "アプリケーションメトリクス",
    description: "Application metrics card title",
  },
  "metrics.freeUpgradeNotice": {
    message:
      "有料のコンピュートプランにアップグレードすると、メモリや CPU 使用率などの{link}を確認できます。",
    description:
      "Banner on a Free service's greyed Application Metrics card (Render's words, w4/m728); {link} is a link whose text is metrics.freeUpgradeNoticeLink, to bex's metrics docs",
  },
  "metrics.freeUpgradeNoticeLink": {
    message: "アプリケーションメトリクス",
    description:
      "Link text inside metrics.freeUpgradeNotice, opening bex's metrics docs (Render's words, w4/m728)",
  },
  "metrics.freeUpgradeAction": {
    message: "アップグレード",
    description:
      "Button on a Free service's Application Metrics banner that opens its Compute page (Render's words, w4/m728)",
  },
  "metrics.streamPrompt": {
    message:
      "メトリクスを別のオブザーバビリティツールにストリーミングしますか？",
    description:
      "Metrics pages of services, cron jobs, Postgres and Key Value (w6/m1100, Render's words): the dismissible banner above the charts and the centred line under them",
  },
  "metrics.streamPromptAction": {
    message: "連携を開く",
    description:
      "Metrics pages (w6/m1100, Render's words): link after metrics.streamPrompt to the Observability page's Metrics Stream section (Render's Integrations)",
  },
  "metrics.streamPromptDismiss": {
    message: "閉じる",
    description:
      "Metrics pages (w6/m1100): accessible label of the button that hides the metrics.streamPrompt banner on every Metrics page in this browser",
  },
  "metrics.freeUpgradeBadge": {
    message: "有料",
    description:
      "Badge on a Free service's Application Metrics banner: the metrics need a paid compute plan (Render's PAID badge, w4/m728)",
  },
  "metrics.freeKeyValueNoDisk": {
    message: "無料の Key Value インスタンスはデータをディスクに永続化しません",
    description:
      "Empty-chart message in place of Disk Activity for an in-memory Free Key Value instance (Render's words, w5/m855)",
  },
  "metrics.freeKeyValueDiskUpgradeNotice": {
    message:
      "この機能を利用するには、有料のコンピュートプランにアップグレードしてください。",
    description:
      "Paywall footer message beneath an in-memory Free Key Value's Disk Activity section, beside the Paid badge and Upgrade button (Render's words, w5/m855)",
  },
  "metrics.limitLink": {
    message: "上限",
    description:
      "Link to the Compute page on the Memory/CPU chart headers, followed by the limit value when configured",
  },
  "metrics.manageScaling": {
    message: "スケーリングを管理",
    description:
      "Link to the Compute page's Manual Scaling section on the Total Instances chart header",
  },
  "metrics.noLimitConfigured": {
    message: "上限が設定されていないため、割合を算出できません",
    description:
      "Shown instead of a percentage chart when the App's pods declare no resource limit",
  },
  "metrics.limitsVary": {
    message: "上限が異なります",
    description:
      "Memory/CPU chart header annotation when the selected replicas declare different limits — each replica is percentized against its own limit, so no single limit value applies",
  },
  "metrics.percentageUnavailable": {
    message: "割合を表示できません。この期間には信頼できる上限がありません",
    description:
      "Shown instead of a percentage chart when usage samples exist but every denominator was missing, zero, or otherwise untrustworthy (deleted pods, predated limit history, a mid-window rollout gap) — distinct from no usage samples or a source failure",
  },
  "metrics.targetLabel": {
    message: "目標 {value}",
    description:
      "Autoscale-target annotation on the Memory/CPU chart headers (percentage mode only), e.g. 'Target 70%'",
  },
  "metrics.diskTitle": {
    message: "ディスク",
    description: "Datastore metrics panel: disk usage chart section title",
  },
  "metrics.diskCapacityLabel": {
    message: "容量 {value}",
    description:
      "Disk usage chart header annotation showing the datastore's billed/provisioned disk size",
  },
  "metrics.connectionsTitle": {
    message: "アクティブな接続",
    description:
      "Datastore metrics panel: active-connections chart section title (Postgres client connections; Key Value connected clients), as Render titles both",
  },
  "metrics.memoryTitle": {
    message: "メモリ",
    description:
      "Datastore metrics panel: memory chart section title (Postgres container memory; Key Value used memory)",
  },
  "metrics.datastoreCpuTitle": {
    message: "CPU",
    description: "Datastore metrics panel: CPU usage chart section title",
  },
  "metrics.datastoreLimitLabel": {
    message: "上限 {value}",
    description:
      "Datastore CPU/memory/connections chart header annotation showing the instance's configured limit (a Key Value's connection limit is its plan's)",
  },
  "metrics.replicationReplayLine": {
    message: "{replica} の再生遅延",
    description: "Replica replay lag tooltip",
  },
  "metrics.replicationApplyLine": {
    message: "{replica} の適用遅延",
    description: "Replica apply lag tooltip",
  },
  "metrics.replicationLagApplyHint": {
    message:
      "適用遅延は、レプリカ上のクエリがレプリケーションを遅らせていることを示す場合があります。",
    description: "Replication Lag chart explanation",
  },
  "metrics.replicationSlotLagTitle": {
    message: "レプリケーションスロットの遅延",
    description: "Title of the Postgres replication slot lag chart",
  },
  "metrics.replicationSlotLagDescription": {
    message:
      "論理レプリケーションの各クライアントがまだ確認していない WAL のバイト数です。増え続ける場合は、クライアントの処理が止まっているか、接続が切れている可能性があります。",
    description: "Explains lag for logical replication slots",
  },
  "metrics.replicationSlotRetainedWalTitle": {
    message: "レプリケーションスロットが保持する WAL",
    description: "Title of the Postgres replication slot retained WAL chart",
  },
  "metrics.replicationSlotRetainedWalDescription": {
    message:
      "論理レプリケーションスロットごとにディスク上に保持されている WAL のバイト数です。WAL の上限を超えるとスロットが無効になることがあります。",
    description: "Explains retained WAL for logical replication slots",
  },
  "metrics.noLogicalReplicationSlots": {
    message: "論理レプリケーションスロットはありません。",
    description: "Empty state on the logical replication slot charts",
  },
  "metrics.transactionExhaustionTitle": {
    message: "トランザクション ID の枯渇",
    description: "Title of the Postgres transaction exhaustion chart",
  },
  "metrics.transactionExhaustionDescription": {
    message:
      "トランザクション ID の周回にどの程度近づいているかを示します。Postgres は古い行を凍結して ID を再利用します。強制 VACUUM はデフォルトで 10% から始まり、100% に達すると書き込みを受け付けなくなります。",
    description: "Explains the exhaustion percentage and its effect on writes",
  },
  "metrics.forcedVacuum": {
    message: "強制 VACUUM",
    description: "Name of the forced vacuum threshold series",
  },
  "metrics.forcedVacuumValue": {
    message: "強制 VACUUM {value}",
    description: "Exhaustion chart subtitle, with a localized percentage",
  },
  "metrics.databaseSizeTitle": {
    message: "データベースサイズ",
    description: "Title of the Postgres database size chart",
  },
  "metrics.databaseIndexesLine": {
    message: "{database} のインデックス",
    description: "Tooltip label for a database's index-size series",
  },
  "metrics.databaseChartPicker": {
    message: "グラフ",
    description: "Button to pick the visible Postgres metrics charts",
  },
  "metrics.databaseChartSearch": {
    message: "グラフを検索",
    description: "Search field in the Postgres chart picker",
  },
  "metrics.databaseChartSearchEmpty": {
    message: "一致するグラフがありません。",
    description: "Shown when no chart matches the search",
  },
  "metrics.replicationLagTitle": {
    message: "レプリケーション遅延",
    description:
      "Datastore metrics panel: Postgres replication-lag chart section title",
  },
  "metrics.diskActivityTitle": {
    message: "ディスクアクティビティ",
    description:
      "Datastore metrics panel: Render's Disk Activity chart title — bytes read from and written to the data volume per bucket (Postgres, Key Value, a service's disk; w7/m430)",
  },
  "metrics.diskOperationsTitle": {
    message: "ディスク操作",
    description:
      "Datastore metrics panel: Render's Disk Operations chart title — read and write operations on the data volume per bucket (Postgres, a service's disk; w7/m430)",
  },
  "metrics.networkActivityTitle": {
    message: "ネットワークアクティビティ",
    description:
      "Datastore metrics panel: Render's Network Activity chart title — bytes a Postgres read from and wrote to the network per bucket (w7/m430)",
  },
  "metrics.transactionVolumeTitle": {
    message: "トランザクション量",
    description:
      "Datastore metrics panel: Render's Transaction Volume chart title — transactions a Postgres executed per bucket (w7/m430)",
  },
  "metrics.lockDelayedQueriesTitle": {
    message: "ロック待ちで遅れたクエリ",
    description:
      "Datastore metrics panel: Render's Lock-Delayed Queries chart title — completed queries that waited a second or more on a lock (w7/m430)",
  },
  "metrics.queriesDelayedSeries": {
    message: "遅延したクエリ",
    description:
      "Name of the Lock-Delayed Queries series (queries a lock delayed) in its tooltip and in the legend under its bars, as Render names it (w2/100)",
  },
  "metrics.totalTimeDelayedSeries": {
    message: "合計遅延時間（秒）",
    description:
      "Name of the Lock-Delayed Queries series that adds up the seconds the delayed queries waited on a lock, in its tooltip and in the legend under its bars, as Render names it; (s) is the unit, seconds (w2/104)",
  },
  "metrics.legendShowMore": {
    message: "さらに {count} 件を表示",
    description:
      "Link after the 25th entry of a bar chart's legend, as Render's: shows the rest; count is how many are hidden (w2/103)",
  },
  "metrics.legendShowLess": {
    message: "表示を減らす",
    description:
      "Link at the end of an opened bar chart legend of more than 25 entries, as Render's: hides all but the first 25 again (w2/103)",
  },
  "metrics.readThroughput": {
    message: "読み取りスループット",
    description:
      "Name of the read series of Disk Activity and Network Activity (bytes read or received), as Render names it (w2/103)",
  },
  "metrics.writeThroughput": {
    message: "書き込みスループット",
    description:
      "Name of the write series of Disk Activity and Network Activity (bytes written or sent), as Render names it (w2/103)",
  },
  "metrics.readOperations": {
    message: "読み取り操作",
    description:
      "Name of the read series of Disk Operations in its tooltip and legend, as Render names it (w2/103)",
  },
  "metrics.writeOperations": {
    message: "書き込み操作",
    description:
      "Name of the write series of Disk Operations in its tooltip and legend, as Render names it (w2/103)",
  },
  "metrics.seriesInstanceLine": {
    message: "{instance} · {line}",
    description:
      "Name of a datastore chart's line when it has several instances: the instance id, then the line's name such as Working set or Read throughput (w6/m871, w2/103)",
  },
  "metrics.memoryWorkingSet": {
    message: "ワーキングセット",
    description:
      "Datastore Memory chart: Render's name for the working-set line (w6/m871)",
  },
  "metrics.memoryRss": {
    message: "常駐セットサイズ (RSS)",
    description:
      "Datastore Memory chart: Render's name for the resident-set line (w6/m871)",
  },
  "metrics.memoryPageCache": {
    message: "ページキャッシュ",
    description:
      "Datastore Memory chart: Render's name for the page-cache line (w6/m871)",
  },
  "metrics.replicaSelectLabel": {
    message: "プライマリまたはリードレプリカ",
    description:
      "Datastore Metrics toolbar: accessible label of the select choosing the Postgres or one of its read replicas (w6/m871)",
  },
  "metrics.replicaPrimary": {
    message: "プライマリ",
    description:
      "Datastore Metrics toolbar: the select's option reading the Postgres itself, not a read replica (w6/m871)",
  },
  "metrics.replicaOption": {
    message: "リードレプリカ {name}",
    description:
      "Datastore Metrics toolbar: the select's option reading one read replica's metrics; name is the replica's name (w6/m871)",
  },
  "metrics.lockDelayedStoreUnavailable": {
    message: "ロック待ちで遅れたクエリにはログストアが必要です",
    description:
      "Shown instead of the Lock-Delayed Queries chart on a deployment with no durable log store (503): the count comes from Postgres log lines",
  },
  "metrics.datastoreMetricsTitle": {
    message: "メトリクス",
    description: "Database/Key Value detail page metrics panel card title",
  },
  "metrics.datastoreMetricsDescription": {
    message: "このインスタンスのリソース使用状況（リアルタイム）",
    description:
      "Database/Key Value detail page metrics panel card description",
  },
  "metrics.statusCode": {
    message: "ステータスコード",
    description: "Toolbar filter label for HTTP status code",
  },
  "metrics.statusCodeAll": {
    message: "すべて",
    description: "Status-code filter option meaning no filtering",
  },
  "metrics.host": {
    message: "ホスト",
    description: "Network-card filter label for the request Host",
  },
  "metrics.hostAll": {
    message: "すべて",
    description: "Host filter option meaning no filtering",
  },
  "metrics.path": {
    message: "パス",
    description: "Network-card filter label for the request Path",
  },
  "metrics.statusCodeSearch": {
    message: "ステータスコードを検索",
    description: "Placeholder of the Status Code filter's search box (w6/m870)",
  },
  "metrics.statusCodeMostCommon": {
    message: "よく使われるもの",
    description:
      "Caption over the Status Code filter's options, Render's (w6/m870)",
  },
  "metrics.hostSearch": {
    message: "ホストを検索",
    description: "Placeholder of the Host filter's search box (w6/m870)",
  },
  "metrics.pathAll": {
    message: "すべて",
    description: "Path filter button value while no path is picked (w6/m870)",
  },
  "metrics.pathNoRecent": {
    message: "最近の検索はありません",
    description:
      "What the Path filter's menu says with no recent or suggested path to list (w6/m870)",
  },
  "metrics.filterNoResults": {
    message: "結果がありません",
    description:
      "A Network-card filter menu with nothing matching its search box (w6/m870)",
  },
  "metrics.filtersReset": {
    message: "リセット",
    description:
      "Button clearing the Status Code, Host and Path filters at once (w6/m870)",
  },
  "metrics.emptyNewServiceTitle": {
    message: "表示するアクティビティはありません",
    description:
      "A service Metrics chart with no data when the service was created under 30 minutes ago, Render's (w6/m870)",
  },
  "metrics.emptyNewServiceBody": {
    message: "フィルターに一致する新しいアクティビティはここに表示されます。",
    description: "Line under metrics.emptyNewServiceTitle (w6/m870)",
  },
  "metrics.emptySuspended": {
    message: "一時停止中のサービスではメトリクスを利用できません",
    description:
      "A service Metrics chart with no data while the service is manually suspended, Render's (w6/m870)",
  },
  "metrics.hostPathStoreUnavailable": {
    message:
      "ホストとパスのフィルター、およびホスト別の内訳にはログストアが必要です",
    description:
      "Per-section state when a host/path-filtered or host-grouped request metric hits a deployment with no durable log store (503) — served from the request-log store (Loki), unavailable here",
  },
  "metrics.groupBy": {
    message: "グループ化",
    description: "Total Requests chart control label",
  },
  "metrics.groupByAllRequests": {
    message: "すべてのリクエスト",
    description: "Group-by option: one aggregate series",
  },
  "metrics.groupByStatus": {
    message: "ステータスコード",
    description: "Group-by option: one series per HTTP status code",
  },
  "metrics.groupByMethod": {
    message: "メソッド",
    description: "Group-by option: one series per HTTP method",
  },
  "metrics.groupByHost": {
    message: "ホスト",
    description: "Group-by option: one series per request host",
  },
  "metrics.memory": {
    message: "メモリ",
    description: "Application metrics stat tile label",
  },
  "metrics.cpu": {
    message: "CPU",
    description: "Application metrics stat tile label",
  },
  "metrics.totalInstances": {
    message: "インスタンス合計",
    description: "Application metrics stat tile label",
  },
  "metrics.filterPercentage": {
    message: "割合",
    description: "Metrics filter tab: show values as a percentage",
  },
  "metrics.filterTotal": {
    message: "合計",
    description: "Metrics filter tab: show values as an absolute total",
  },
  "metrics.instanceFilter": {
    message: "インスタンス",
    description: "Application metrics instance multi-select label",
  },
  "metrics.instanceFilterAll": {
    message: "すべて",
    description:
      "Instances filter trigger's value when no instance is picked (every instance is shown)",
  },
  "metrics.instanceShowAll": {
    message: "すべて表示",
    description:
      "Explicit action that clears the retained instance selection back to all instances (w5/m91)",
  },
  "metrics.instanceUnavailableSuffix": {
    message: " （利用不可）",
    description:
      "Suffix appended to a retained instance option that is no longer in the window or discovery (w5/m91)",
  },
  "metrics.instancesUnavailable_other": {
    message: "選択した {count} 個のインスタンスはこの期間では利用できません",
    description:
      "Note when retained instance selections have no samples in the window (plural; w5/m91)",
  },
  "metrics.noDataForSelection": {
    message: "この期間には、選択したインスタンスのデータがありません",
    description:
      "Empty-result copy when an explicit instance filter yields no samples — distinct from query errors (w5/m91)",
  },
  "metrics.aggregateFilter": {
    message: "集計",
    description: "Application metrics replica aggregation control",
  },
  "metrics.aggregateRaw": {
    message: "生データ",
    description: "Show one series per selected instance",
  },
  "metrics.aggregateMin": {
    message: "最小",
    description: "Minimum across selected replicas at each timestamp",
  },
  "metrics.aggregateMax": {
    message: "最大",
    description: "Maximum across selected replicas at each timestamp",
  },
  "metrics.aggregateAvg": {
    message: "平均",
    description: "Average across selected replicas at each timestamp",
  },
  "metrics.rangeLast30Minutes": {
    message: "過去 30 分",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLastHour": {
    message: "過去 1 時間",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast4Hours": {
    message: "過去 4 時間",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast12Hours": {
    message: "過去 12 時間",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast24Hours": {
    message: "過去 24 時間",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast2Days": {
    message: "過去 2 日間",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast7Days": {
    message: "過去 7 日間",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast14Days": {
    message: "過去 14 日間",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast30Days": {
    message: "過去 30 日間",
    description:
      "Metrics time-range filter option (w5/m56; Render plan-gates it)",
  },
  "metrics.rangeCustom": {
    message: "カスタム…",
    description: "Time-range dropdown option that opens the start/end picker",
  },
  "metrics.rangeCustomEdit": {
    message: "カスタム期間を編集",
    description:
      "Button beside the time-range dropdown that reopens the picker for the active custom range",
  },
  "metrics.rangeCustomTitle": {
    message: "カスタム期間",
    description: "Custom time-range picker dialog title",
  },
  "metrics.rangeCustomDescription": {
    message:
      "開始日時と終了日時を指定してください。30 日を超える期間は指定できません。",
    description: "Custom time-range picker dialog description",
  },
  "metrics.rangeCustomStart": {
    message: "開始",
    description: "Custom range start datetime field label",
  },
  "metrics.rangeCustomEnd": {
    message: "終了",
    description: "Custom range end datetime field label",
  },
  "metrics.rangeCustomApply": {
    message: "適用",
    description: "Custom range apply button",
  },
  "metrics.rangeCustomCancel": {
    message: "キャンセル",
    description: "Custom range cancel button",
  },
  "metrics.openInLogs": {
    message: "ログで開く",
    description:
      "Metrics pages (w4/818, Render's words): link in the Custom time range dialog of a service's, Postgres's or Key Value's Metrics, opening its Logs page on the same window in a new tab",
  },
  "metrics.rangeCustomErrorOrder": {
    message: "終了は開始より後にしてください。",
    description: "Custom range validation: end not after start",
  },
  "metrics.rangeCustomErrorTooLong": {
    message: "30 日以内の期間を指定してください。",
    description: "Custom range validation: window exceeds the max query window",
  },
  "metrics.rangeCustomErrorTooEarly": {
    message: "範囲の開始は {date} 以降にしてください。",
    description:
      "Custom range validation: the start is before the oldest instant the range may reach (e.g. a log plan's retention)",
  },
  "metrics.retentionWindow_other": {
    message: "{plan} プランではメトリクスを {count} 日間保持します。",
    description:
      "Metrics range picker hint: how many days the workspace plan keeps metrics (w7/m427, from bex-api metricsRetention)",
  },
  "metrics.retentionUpgrade_other": {
    message: "{plan} プランは {count} 日間保持します。",
    description:
      "Metrics range picker hint: a plan that keeps metrics longer, and its days; one sentence per longer window (w7/m427)",
  },
  "metrics.rangeLabel": {
    message: "期間",
    description: "Accessible label for the time-range dropdown",
  },
  "metrics.latencyPlanRequired": {
    message:
      "レスポンスレイテンシのメトリクスには Pro プラン以上が必要です。このワークスペースは Hobby プランです。",
    description:
      "Response Times section on a Hobby workspace (PLAN_FEATURE_REQUIRED, w8/m138)",
  },
  "metrics.proPlanRequired": {
    message: "Pro プラン以上が必要です。",
    description:
      "Tooltip on the Metrics page's disabled Host and Path filters and Group by Host option below the Pro plan, Render's words (w37/m924); followed by the metrics.proPlanUpgrade link",
  },
  "metrics.proPlanUpgrade": {
    message: "プランをアップグレード",
    description:
      "Link after metrics.proPlanRequired in the tooltip of a Metrics control the plan does not include; opens the plan page (Render's words, w37/m924)",
  },
  "metrics.requestFiltersPlanRequired": {
    message:
      "ホストとパスのフィルター、およびホスト別の内訳には Pro プラン以上が必要です。このワークスペースは Hobby プランです。",
    description:
      "Total Requests section when bex-api refuses a host or path filter or the host breakdown below Pro (PLAN_FEATURE_REQUIRED requestFilters, w37/m924)",
  },
  "metrics.serviceMetricsTitle": {
    message: "サービスメトリクス",
    description:
      "A project's Service Metrics view type: New View's menu, a new view's name and its page title (w3/m508)",
  },
  "metrics.missingViewToast": {
    message:
      "その保存済み検索を読み込めませんでした。デフォルトのフィルターを表示しています。",
    description:
      "Info toast on a Service Metrics page whose savedSearchId names no view it could load: the page opens on the default filters (Render's words, w2/086)",
  },
  "metrics.groupByResource": {
    message: "リソース",
    description:
      "Total Requests Group by option on a project Service Metrics view: one line per resource (Render's RESOURCE, w3/m508)",
  },
  "metrics.diskUsageTitle": {
    message: "ディスク使用量",
    description:
      "The Disk Usage chart's title in Application Metrics and Postgres Metrics on the project Service Metrics page (w2/m853) and on a service's Metrics page with a disk (w6/m870), as Render titles it",
  },
  "metrics.postgresMetricsTitle": {
    message: "Postgres メトリクス",
    description:
      "Project Service Metrics page: the Postgres section's title, as Render titles it (w2/m853)",
  },
  "metrics.keyValueMetricsTitle": {
    message: "Key Value メトリクス",
    description:
      "Project Service Metrics page: the Key Value section's title, as Render titles it (w2/m853); Key Value is the product name",
  },
  "metrics.projectEnvironment": {
    message: "環境",
    description:
      "Toolbar select on a project's Service Metrics page: the environment every chart reads (Render's Environment, w2/m854)",
  },
  "metrics.projectResourceType": {
    message: "リソースタイプ",
    description:
      "Toolbar multi-select on a project's Service Metrics page: the resource types the sections read (Render's Resource type, w2/m854)",
  },
  "metrics.projectResourceTypeFilter": {
    message: "絞り込み",
    description:
      "Placeholder of the Filter box atop the Resource type menu on a project's Service Metrics page (Render's Filter, w2/090)",
  },
  "metrics.projectFilterAll": {
    message: "すべて",
    description:
      "Value of the Environment and Resource type controls when none is picked (Render's All, w2/m854)",
  },
  "metrics.projectAggregationNone": {
    message: "なし",
    description:
      "Aggregation option on Application Metrics: each instance its own series (Render's None, w2/m854)",
  },
  "metrics.projectAggregationAverage": {
    message: "平均",
    description:
      "Aggregation option on Application Metrics: a resource's instances averaged (Render's Average, w2/m854)",
  },
  "metrics.projectNothingToChartTitle": {
    message: "まだグラフにするものがありません",
    description:
      "Project Service Metrics page for a project with no service, cron job or data store (Render's words, w2/m854)",
  },
  "metrics.projectNothingToChartBody": {
    message:
      "このプロジェクトにはまだサービス、cron ジョブ、データストアがありません。追加するとここにメトリクスが表示されます。",
    description:
      "Body of the Nothing to chart yet state (Render's words, w2/m854)",
  },
  "metrics.projectNoMatchTitle": {
    message: "フィルターに一致するリソースはありません",
    description:
      "Project Service Metrics page when the Resource type control keeps no section (Render's words, w2/m854)",
  },
  "metrics.projectNoMatchBody": {
    message:
      "このプロジェクトには選択したタイプのリソースがありません。フィルターをリセットすると、プロジェクト全体をグラフにします。",
    description:
      "Body of the No resources match the filters state (Render's words, w2/m854)",
  },
  "metrics.projectNoMetricsTitle": {
    message: "まだメトリクスがありません",
    description:
      "Project Service Metrics page when every chart answered with no data (Render's words, w2/m854)",
  },
  "metrics.projectNoMetricsBody": {
    message:
      "選択した時間範囲とフィルターでは、このプロジェクトのどのリソースもメトリクスを報告していません。作成したばかりなら、リソースが動き始めてまもなくデータが表示されます。そうでなければ、下のボタンでフィルターをリセットしてください。",
    description:
      "Body of the No metrics yet state; its button resets the filters (Render's words, w2/m854)",
  },
  "metrics.projectBackToProject": {
    message: "プロジェクトに戻る",
    description:
      "Button back to the project's overview from an empty or refused Service Metrics page (Render's words, w2/m854)",
  },
  "metrics.projectResetFilters": {
    message: "フィルターをリセット",
    description:
      "Button that returns the Service Metrics page's controls to their defaults (Render's words, w2/m854)",
  },
  "metrics.projectUnavailableTitle": {
    message: "このプロジェクトのメトリクスは利用できません",
    description:
      "Title when a project's metrics are refused for too many resources (Render's words, w2/m854)",
  },
  "metrics.projectTooManyResourcesBody": {
    message:
      "このプロジェクトはリソースが多すぎるため、まだ 1 つのビューでメトリクスを表示できません。",
    description:
      "Body when a project has more resources than one metrics read covers (Render's too_many_resources, w2/m854)",
  },
  "metrics.viewActionsFor": {
    message: "{instance} の操作を表示",
    description:
      "Tooltip hint at the bottom of a Memory or CPU chart when hovering an instance's series (w4/717; Render's 'View actions for <slug>')",
  },
  "metrics.instanceActionsMenu": {
    message: "インスタンス {instance} の操作",
    description:
      "Accessible name of the instance action card on Memory and CPU charts (w4/717)",
  },
  "metrics.filterToInstance": {
    message: "このインスタンスで絞り込む",
    description:
      "Chart instance menu item: filters the Application Metrics card to this instance (w4/717; Render's 'Filter to instance')",
  },
  "metrics.resetInstanceFilter": {
    message: "インスタンスフィルターをリセット",
    description:
      "Chart instance menu item: removes this instance from the card's Instances filter (w4/717; Render's 'Reset instance filter')",
  },
  "metrics.viewInstanceLogs": {
    message: "インスタンスのログを表示",
    description:
      "Chart instance menu item: opens the service's Logs tab filtered to this instance in a new tab (w4/717; Render's 'View instance logs')",
  },
  "metrics.copyInstanceId": {
    message: "インスタンス ID をコピー",
    description:
      "Chart instance menu item: copies the instance's full ID to the clipboard (w4/717; Render's 'Copy instance ID')",
  },
  "metrics.instanceIdCopied": {
    message: "インスタンス ID をコピーしました",
    description:
      "Toast after Copy instance ID wrote the instance ID to the clipboard (w4/717)",
  },
  "metrics.instanceIdCopyFailed": {
    message: "インスタンス ID をコピーできませんでした",
    description: "Toast when the clipboard refused Copy instance ID (w4/717)",
  },
  "metrics.databaseEventGroup.databaseStatus": {
    message: "データベースのステータス",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.backups": {
    message: "バックアップ",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.pitr": {
    message: "PITR",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007); PITR is point-in-time recovery",
  },
  "metrics.databaseEventGroup.upgrades": {
    message: "アップグレード",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.highAvailability": {
    message: "高可用性",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.maintenance": {
    message: "メンテナンス",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.configuration": {
    message: "設定",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseAvailable": {
    message: "データベースが利用可能",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.SuspenderRemoved": {
    message: "データベースを再開",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.SuspenderAdded": {
    message: "データベースを一時停止",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCreated": {
    message: "データベースを作成",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestarted": {
    message: "データベースを再起動",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUnavailable": {
    message: "データベースが利用不可",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupStarted": {
    message: "バックアップを開始",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupCompleted": {
    message: "バックアップが完了",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupFailed": {
    message: "バックアップに失敗",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestoreSucceeded": {
    message: "復元に成功",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestoreFailed": {
    message: "復元に失敗",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseWalArchiveFailed": {
    message: "WAL アーカイブに失敗",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointStarted": {
    message: "PITR チェックポイントを開始",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointCompleted": {
    message: "PITR チェックポイントが完了",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointFailed": {
    message: "PITR チェックポイントに失敗",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeStarted": {
    message: "アップグレードを開始",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeSucceeded": {
    message: "アップグレードに成功",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeFailed": {
    message: "アップグレードに失敗",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseClusterLeaderChanged": {
    message: "HA フェイルオーバー",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseHAStatusChanged": {
    message: "HA ステータスを変更",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseReadReplicaStale": {
    message: "リードレプリカが遅延",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.ReadReplicasChanged": {
    message: "リードレプリカを変更",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.MaintenanceStarted": {
    message: "メンテナンスを開始",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.MaintenanceEnded": {
    message: "メンテナンスが終了",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseConnectionPoolChanged": {
    message: "コネクションプールを変更",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseConnectionPoolEnabledChanged": {
    message: "コネクションプールを切り替え",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCredentialsCreated": {
    message: "認証情報を作成",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCredentialsDeleted": {
    message: "認証情報を削除",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseDiskAutoscalingEnabledChanged": {
    message: "ディスク自動スケーリングを変更",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseDiskSizeGiBChanged": {
    message: "ディスクサイズを変更",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseParameterOverridesChanged": {
    message: "パラメーターの上書きを変更",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePlanChanged": {
    message: "プランを変更",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.eventsPicker": {
    message: "イベント",
    description:
      "Metrics toolbar button opening the events picker, beside the count of picked event types (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerSearch": {
    message: "イベントを検索",
    description:
      "Search box of the Metrics events picker (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerHideGroup": {
    message: "{group} の項目を隠す",
    description:
      "Accessible label of the button collapsing a group of the Metrics events picker; group is the group's name (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerShowGroup": {
    message: "{group} の項目を表示",
    description:
      "Accessible label of the button expanding a collapsed group of the Metrics events picker; group is the group's name (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerNoMatches": {
    message: "一致する結果はありません。",
    description:
      "The Metrics events picker when its search matches no event type (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerResetSearch": {
    message: "検索をリセット",
    description:
      "Link clearing the Metrics events picker's search when it matches nothing (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineShow": {
    message: "イベントタイムラインを表示",
    description:
      "Tooltip and accessible label of the Metrics toolbar toggle while the event timeline is hidden (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineHide": {
    message: "イベントタイムラインを隠す",
    description:
      "Tooltip and accessible label of the Metrics toolbar toggle while the event timeline shows (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineCollapse": {
    message: "タイムラインを折りたたむ",
    description:
      "Accessible label of the button closing the event timeline's small-screen overlay (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.30m": {
    message: "過去 30 分間は何も起きていません。",
    description:
      "The event timeline's empty state under No events, for the last 30 min range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.1h": {
    message: "過去 1 時間は何も起きていません。",
    description:
      "The event timeline's empty state under No events, for the last hour range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.4h": {
    message: "過去 4 時間は何も起きていません。",
    description:
      "The event timeline's empty state under No events, for the last 4 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.12h": {
    message: "過去 12 時間は何も起きていません。",
    description:
      "The event timeline's empty state under No events, for the last 12 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.24h": {
    message: "過去 24 時間は何も起きていません。",
    description:
      "The event timeline's empty state under No events, for the last 24 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.2d": {
    message: "過去 2 日間は何も起きていません。",
    description:
      "The event timeline's empty state under No events, for the last 2 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.7d": {
    message: "過去 7 日間は何も起きていません。",
    description:
      "The event timeline's empty state under No events, for the last 7 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.14d": {
    message: "過去 14 日間は何も起きていません。",
    description:
      "The event timeline's empty state under No events, for the last 14 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.30d": {
    message: "過去 30 日間は何も起きていません。",
    description:
      "The event timeline's empty state under No events, for the last 30 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.custom": {
    message: "この期間は何も起きていません。",
    description:
      "The event timeline's empty state under No events, for a custom range (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineResetFilters": {
    message: "フィルターをリセット",
    description:
      "Link under the event timeline's empty state while the events picker picks nothing: picks every event type again (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineOlderNotLoaded": {
    message: "古いイベントは読み込まれていません",
    description:
      "Event timeline title when the 2,000 loaded events hold none of the window's older part (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineLoadedFrom": {
    message: "読み込まれたイベントは {time} からです。",
    description:
      "Event timeline line under Older events not loaded; time is the oldest loaded event's date and time (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineBeforeNotLoaded": {
    message: "{time} より前のイベントは読み込まれていません。",
    description:
      "Line closing an event timeline the 2,000-event cap cut short; time is the oldest loaded event's date and time (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailFrom": {
    message: "変更前",
    description:
      "Label of a selected database event's detail in the event timeline: the plan before the change (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailTo": {
    message: "変更後",
    description:
      "Label of a selected database event's detail in the event timeline: the plan after the change (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailUpdatePlan": {
    message: "コンピューティングプランを更新",
    description:
      "Action on a selected plan change in the event timeline when the database is still on that plan: opens its plan page in a new tab (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailReason": {
    message: "理由",
    description:
      "Label of a selected database event's detail in the event timeline: why it happened (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailDatabaseOom": {
    message: "データベースのメモリが不足しました。",
    description:
      "The Reason of a selected database outage the database's running out of memory caused (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailTrigger": {
    message: "トリガー",
    description:
      "Label of a selected database event's detail in the event timeline: who or what started it (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailRestartedByYou": {
    message: "あなたが再起動",
    description:
      "The Trigger of a database restart the viewer made (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailRestartedBy": {
    message: "{user} が再起動",
    description:
      "The Trigger of a database restart another member made; user is their email (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailStartedByYou": {
    message: "あなたが開始",
    description:
      "The Trigger of a database upgrade the viewer started (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailStartedBy": {
    message: "{user} が開始",
    description:
      "The Trigger of a database upgrade or backup another member started; user is their email (Render's wording, w37/m1007, w37/m1114)",
  },
  "metrics.eventDetailChangedByYou": {
    message: "あなたが変更",
    description:
      "The Trigger of a database HA status change the viewer made (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailChangedBy": {
    message: "{user} が変更",
    description:
      "The Trigger of a database HA status change another member made; user is their email (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailSystemTrigger": {
    message: "bex",
    description:
      "The Trigger of a system-initiated database HA status change (Render's 'Render' with bex for Render, w37/m1114)",
  },
  "metrics.eventDetailDuration": {
    message: "所要時間",
    description:
      "Label of a selected backup or PITR checkpoint event's runtime detail in the event timeline (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailBackupRetriesExhausted": {
    message: "すべての再試行に失敗しました",
    description:
      "Reason row on a failed backup or PITR checkpoint event whose retries were exhausted (Render's RETRIES_EXHAUSTED wording, w37/m1114)",
  },
  "metrics.eventDetailBackupTimedOut": {
    message: "タイムアウトしました",
    description:
      "Reason row on a failed backup or PITR checkpoint event that hit its deadline (Render's TIMED_OUT wording, w37/m1114)",
  },
  "metrics.eventDetailSourceDatabase": {
    message: "ソースデータベース",
    description:
      "Label of the source database link on a selected Database restored event (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailRestoredTo": {
    message: "復元先時点",
    description:
      "Label of the point-in-time target timestamp on a selected Database restored event (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailBilling": {
    message: "請求",
    description:
      "The Trigger of a selected database suspension billing made (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailManuallySuspendedBy": {
    message: "{user} が手動で一時停止",
    description:
      "The Trigger of a selected database suspension a member made; user is their email, the viewer's too (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailBillingSuspensionResolved": {
    message: "請求による一時停止を解除",
    description:
      "The Trigger of a selected database resumption that ended a billing suspension (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailManuallyResumedBy": {
    message: "{user} が手動で再開",
    description:
      "The Trigger of a selected database resumption a member made; user is their email, the viewer's too (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailNewPrimary": {
    message: "新しいプライマリ",
    description:
      "Label of a selected database event's detail in the event timeline: the instance a failover promoted (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailAbout": {
    message: "概要",
    description:
      "Label of a selected database event's detail in the event timeline: a note on what it means (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailWalArchiveFailed": {
    message:
      "bex はこの時刻以降、ログ先行書き込み (WAL) ファイルをアーカイブできませんでした。ポイントインタイムリカバリでは、これより後の時刻まで復元できない場合があります。",
    description:
      "The About of a selected WAL archive failure (Render's wording with bex for Render, w37/m1007)",
  },
  "metrics.eventDetailStatus": {
    message: "ステータス",
    description:
      "Label of a selected deploy event's status row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSource": {
    message: "ソース",
    description:
      "Label of a selected deploy event's commit or image source row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployId": {
    message: "デプロイ ID",
    description:
      "Label of a selected deploy event's copyable deploy ID row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRollback": {
    message: "ロールバック",
    description:
      "Action button on a selected deploy event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusLive": {
    message: "稼働中",
    description:
      "Status badge for a live deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusPreviouslyLive": {
    message: "以前稼働中",
    description:
      "Status badge for a deactivated deploy that was previously live in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusFailed": {
    message: "失敗",
    description:
      "Status badge for a failed deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusCanceled": {
    message: "キャンセル済み",
    description:
      "Status badge for a canceled deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusInProgress": {
    message: "進行中",
    description:
      "Status badge for an in-progress deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailBuildCacheCleared": {
    message: "(ビルドキャッシュをクリア)",
    description:
      "Suffix appended to a deploy event trigger when the build cache was cleared (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployLoadError": {
    message: "このデプロイのコミット、トリガー、理由を読み込めませんでした。",
    description:
      "Fallback notice shown in a selected deploy event when deploy details fail to load (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailCopyDeployId": {
    message: "デプロイ ID をコピー",
    description:
      "Accessible label for the copy deploy ID button in the event timeline (w37/m1064)",
  },
  "metrics.eventDetailDeployIdCopied": {
    message: "デプロイ ID をコピーしました",
    description:
      "Toast shown after copying a deploy ID from the event timeline (w37/m1064)",
  },
  "metrics.eventDetailCopyFailed": {
    message: "クリップボードにコピーできませんでした",
    description:
      "Toast shown if copying a deploy ID from the event timeline fails (w37/m1064)",
  },
  "metrics.eventDetailCanceledViaApi": {
    message: "API 経由でキャンセル",
    description:
      "Cancel reason for a deploy canceled with an API key without a named user (w37/m1064)",
  },
  "metrics.eventDetailCanceledWhenBuildStarted": {
    message: "ビルド {build} の開始時にキャンセル",
    description:
      "Cancel reason for a deploy superseded by a new build; build is the build ID (w37/m1064)",
  },
  "metrics.eventDetailDeployTimedOut": {
    message: "{seconds} 秒後にタイムアウトしました。",
    description:
      "Fallback failure reason for a deploy that timed out; seconds is the timeout duration (w37/m1064)",
  },
  "metrics.eventDetailBuildFailed": {
    message: "ビルド {buildId} が失敗しました。",
    description:
      "Fallback failure reason when a deploy ended because a build failed; buildId is the build ID (w37/m1064)",
  },
  "metrics.eventDetailServerAvailableAbout": {
    message: "最近障害が発生したインスタンスは現在正常と報告されています。",
    description:
      "About text for a selected Service recovered event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewAppLogs": {
    message: "アプリログを表示",
    description:
      "Action button on a selected Instance failed event opening filtered app logs (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailFilterMetrics": {
    message: "メトリクスを絞り込む",
    description:
      "Action button on a selected Instance failed event opening metrics filtered to the instance (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailOomSamplingNote": {
    message:
      "チャートは 15 秒ごとにデータをサンプリングしています。このインスタンスが急速にメモリ不足になった場合、メモリ使用量の急増がチャートに表示されないことがあります。",
    description:
      "Ghost notice shown on an OOM-killed Instance failed event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSystemRedeployAbout": {
    message:
      "bex はプラットフォームの信頼性を確保するため、ゼロダウンタイムのメンテナンスを定期的に実施しています。",
    description:
      "About text for a selected zero-downtime redeploy event in the event timeline (Render's wording with bex for Render, w37/m1064)",
  },
  "metrics.eventDetailSkippedCommit": {
    message: "スキップされたコミット",
    description:
      "Label for the skipped commit SHA row of a Commit ignored event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailCommitIgnoredAbout": {
    message:
      "コミットメッセージにスキップフレーズが含まれていたため、このコミットはデプロイされませんでした。",
    description:
      "About text for a selected Commit ignored event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailManageSettings": {
    message: "設定を管理",
    description:
      "Action button opening a service's relevant Settings or Compute section from the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewDocs": {
    message: "ドキュメントを見る",
    description:
      "Action button opening autoscaling documentation from a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailInstances_other": {
    message: "{count} インスタンス",
    description:
      "Instance count in From/To scaling event details in the event timeline (w37/m1064)",
  },
  "metrics.eventDetailAutoscalingCpuAboveTarget": {
    message: "CPU が目標値を超過",
    description:
      "Autoscaling reason when CPU utilization exceeded its target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingMemoryAboveTarget": {
    message: "メモリが目標値を超過",
    description:
      "Autoscaling reason when memory utilization exceeded its target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingBelowTarget": {
    message: "すべてのメトリクスが目標値未満",
    description:
      "Autoscaling reason when scaling down because all tracked metrics are below target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailTargetCpu": {
    message: "目標 CPU 使用率",
    description:
      "Label for target CPU percentage on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailTargetMemory": {
    message: "目標メモリ使用率",
    description:
      "Label for target memory percentage on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailMinInstances": {
    message: "最小インスタンス数",
    description:
      "Label for minimum instance count on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailMaxInstances": {
    message: "最大インスタンス数",
    description:
      "Label for maximum instance count on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailNewBranch": {
    message: "新しいブランチ",
    description:
      "Label for the replacement branch on a selected Branch deleted event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeletedBranch": {
    message: "削除されたブランチ",
    description:
      "Label for the deleted branch on a selected Branch deleted event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailBranchDeletedAbout": {
    message:
      "このサービスが追跡していたブランチが削除されました。現在、このサービスはブランチ {branch} を追跡しています。",
    description:
      "About text for a selected Branch deleted event; branch is the new branch name (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderParentService": {
    message: "親サービス",
    description:
      "Trigger row for a suspension caused by a parent service (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderMonthlyQuota": {
    message: "月間クォータ超過",
    description:
      "Trigger row for a suspension caused by exceeding monthly quota (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderStuckCrashlooping": {
    message:
      "このサービスは 24 時間以内に複数回の起動失敗を報告しました。利用に対する課金を一時停止するため、自動的に一時停止されました。",
    description:
      "Trigger row for a suspension caused by repeated startup failures (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderFreeTierEgress": {
    message: "無料枠の利用上限を超過",
    description:
      "Trigger row for a suspension caused by exceeding free tier usage (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewDisk": {
    message: "ディスクを表示",
    description:
      "Action button on a selected Disk snapshot restored event opening the Disk page (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRestoredByYou": {
    message: "あなたによって復元",
    description:
      "Trigger row for a disk snapshot restored by the viewer (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRestoredBy": {
    message: "{user} によって復元",
    description:
      "Trigger row for a disk snapshot restored by another member; user is their email (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSnapshot": {
    message: "スナップショット",
    description:
      "Label for the snapshot timestamp row on a selected Disk snapshot restored event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSnapshotTaken": {
    message: "{time} に作成",
    description:
      "Value for the Snapshot row on a Disk snapshot restored event; time is the snapshot creation timestamp (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailInstance": {
    message: "インスタンス",
    description:
      "Label for the instance ID row on a selected Disk snapshot restored event (Render's wording, w37/m1064)",
  },
  "metrics.serviceEventGroup.deploy": {
    message: "デプロイ",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.serviceStatus": {
    message: "サービスの状態",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.scaling": {
    message: "スケーリング",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.maintenance": {
    message: "メンテナンス",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.maintenanceMode": {
    message: "メンテナンスモード",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.edgeCache": {
    message: "エッジキャッシュ",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventType.DeployStarted": {
    message: "デプロイ開始",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.DeployEnded": {
    message: "デプロイ終了",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.InitialDeployHookStarted": {
    message: "初回デプロイフック開始",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.InitialDeployHookEnded": {
    message: "初回デプロイフック終了",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SuspenderRemoved": {
    message: "再開",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SuspenderAdded": {
    message: "一時停止",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.DiskSnapshotRestored": {
    message: "ディスクのスナップショットを復元",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServerFailed": {
    message: "インスタンスの障害",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServiceResumed": {
    message: "サービスを再開",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServiceSuspended": {
    message: "サービスを一時停止",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServerAvailable": {
    message: "サービスが復旧しました",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingStarted": {
    message: "オートスケーリング開始",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingEnded": {
    message: "オートスケーリング終了",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingConfigChanged": {
    message: "オートスケーリング設定を変更",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ExtraInstancesChanged": {
    message: "インスタンス数を変更",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.BranchDeleted": {
    message: "ブランチを変更",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.CommitIgnored": {
    message: "コミットを無視",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.PlanChanged": {
    message: "コンピュートプランを変更",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceStarted": {
    message: "メンテナンスを開始",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceEnded": {
    message: "メンテナンスが終了",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SystemRedeployStarted": {
    message: "メンテナンスデプロイ開始",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SystemRedeployEnded": {
    message: "メンテナンスデプロイ終了",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceModeEnabled": {
    message: "メンテナンスモード設定を変更",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceModeURIUpdated": {
    message: "メンテナンスモードの URI を更新",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCacheEnabled": {
    message: "エッジキャッシュを有効化",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCacheDisabled": {
    message: "エッジキャッシュを無効化",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCachePurged": {
    message: "エッジキャッシュをパージ",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
};

export default jaMetrics;
