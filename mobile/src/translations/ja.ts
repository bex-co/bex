export const ja = {
  freshness: {
    notLoaded: "最初の更新を待っています",
    current: "最新",
    stale: "古い情報",
  },
  access: {
    offline: "続行する前に、再接続してアクセス権を確認してください。",
    checking: "アクセス権を確認中…",
    unavailable: "アクセス権を確認できませんでした。もう一度お試しください。",
    changed: "このワークスペースでのアクセス権が変更されました。",
    cannotOpen: "現在のアクセス権では、この項目を利用できません。",
    restrictedTitle: "制限されています",
    unconfirmedTitle: "アクセス権は未確認です",
    backToStatus: "ステータスに戻る",
  },
  navigation: {
    status: "ステータス",
    activity: "アクティビティ",
    sessions: "セッション",
    notifications: "アラート",
  },
  notifications: {
    inboxChecking: "アクセス権を確認し、アラートを更新中…",
    inboxError:
      "アラートを更新できませんでした。接続を確認して、もう一度お試しください。",
    benefit: "サービスやデプロイの重要な更新を、スマートフォンで受け取れます。",
    emptyTitle: "アラートはまだありません",
    title: "アラート",
    body: "このワークスペースの最近の運用アラートです。",
    settings: "プッシュ通知",
    permissionExplanation:
      "bex が通知の許可を求めるのは、「有効にする」をタップしたときのみです。許可は後からシステム設定で変更できます。",
    enable: "有効にする",
    disable: "無効にする",
    recent: "最近（%{count}）",
    markAllRead: "すべて既読にする",
    empty: "サービスやデプロイの更新がここに表示されます。",
    unread: "未読",
    states: {
      checking: "許可を確認中…",
      unconfigured: "このビルドではプッシュが設定されていません。",
      unavailable: "この bex サーバーではプッシュ配信が無効になっています。",
      disabled: "オフ",
      denied: "許可されていません",
      revoked: "システム設定で許可が取り消されました",
      enabling: "有効にしています…",
      enabled: "オン",
      offline: "オフライン — 再接続後に登録が修復されます",
      error: "登録を完了できませんでした",
    },
  },
  status: {
    overview: "リソースの状態",
    healthy: "正常",
    review: "要確認",
    unknown: "不明",
    title: "ステータス",
    body: "サービスを確認し、対応が必要なものを見つけます。",
  },
  usageGlance: {
    title: "今月これまでの使用量",
    states: {
      complete: "データは完全です",
      partial: "一部のデータのみ",
      unknown: "カバレッジ未確認",
      unavailable: "利用できません",
      "healthy-empty": "データは完全 · 使用量なし",
    },
    meters: {
      instance_seconds: "コンピュート",
      cron_instance_seconds: "Cron Job コンピュート",
      plan_fee_microusd: "プランの月額料金",
      plan_fee_waived_microusd:
        "免除されたプラン料金（サービスとアクティビティなし）",
      cron_minimum_microusd: "Cron Job の最低料金",
      egress_bytes: "帯域幅",
      build_seconds: "ビルド時間",
      storage_gb_seconds: "使用中のデータストアのストレージ",
      storage_capacity_gb_seconds: "データストアのストレージ",
      disk_gb_seconds: "ディスク",
      custom_domain_seconds: "プラン超過分のカスタムドメイン",
      object_storage_gb_seconds: "オブジェクトストレージ",
      object_storage_ingress_bytes:
        "オブジェクトストレージのインバウンド帯域幅",
      object_storage_egress_bytes:
        "オブジェクトストレージのアウトバウンド帯域幅",
      sandbox_compute_seconds: "サンドボックスのコンピュート",
      sandbox_cpu_seconds: "サンドボックスの CPU",
      sandbox_memory_gb_seconds: "サンドボックスのメモリ",
      sandbox_snapshot_gb_seconds: "サンドボックスのスナップショットストレージ",
      agent_model_cost_microusd: "モデルの使用量",
      agent_model_input_tokens: "入力トークン",
      agent_model_output_tokens: "出力トークン",
      agent_model_cache_read_tokens: "キャッシュ読み取りトークン",
      agent_model_cache_write_tokens: "キャッシュ書き込みトークン",
    },
    otherMeter: "その他の使用量",
    sources: {
      instance: "コンピュート",
      build: "ビルド時間",
      storage: "データストアのストレージ",
      disk: "ディスク",
      sandbox: "サンドボックス",
      http: "HTTP レスポンス",
      websocket: "WebSocket レスポンス",
      direct: "サービス発信",
      postgres: "Postgres の帯域幅",
      key_value: "Key Value の帯域幅",
      other: "その他のソース",
    },
    units: {
      hours: "%{value} 時間",
      minutes: "%{value} 分",
      gbHours: "%{value} GB 時間",
      cpuHours: "%{value} CPU 時間",
      vcpuHours: "%{value} vCPU 時間",
      bytes: "%{value} B",
      kilobytes: "%{value} KB",
      megabytes: "%{value} MB",
      gigabytes: "%{value} GB",
      terabytes: "%{value} TB",
    },
    empty: "今月はまだ使用量がありません。",
    noEvidence: "使用量の合計はまだ利用できません。",
    through: "%{time} まで計測済み",
    degraded: "一部の使用量ソースで遅延が発生しています: %{sources}",
    refreshUnavailable: "更新できません。最後に受信した合計を表示しています。",
    loading: "今月これまでの使用量を読み込み中…",
  },
  activity: {
    explore: "サービスのアクティビティを見る",
    title: "アクティビティ",
    body: "サービスを選択して、デプロイ、イベント、メトリクス、読み取り専用のライブログを確認します。",
    bodyWithoutLogs:
      "サービスを選択して、デプロイ、イベント、メトリクスを確認します。",
    bodyState: "サービスを選択して、現在の状態を確認します。",
    noServices: "サービスがありません",
    noServicesBody:
      "サービスは dashboard.bex.co で作成すると、ここに表示されます。",
    timelineTitle: "デプロイとイベント",
    deploy: "デプロイ",
    rollbackTo: "%{deploy} へのロールバック",
    empty: "デプロイやイベントはまだありません。",
    loadMore: "以前のアクティビティを読み込む",
  },
  resources: {
    search: "リソースを検索",
    clearSearch: "検索をクリア",
    resetFilters: "フィルターをクリア",
    noMatches: "一致するリソースがありません",
    service: "サービス",
    unknownStatus: "不明",
    updatedAt: "%{time} に更新",
    waitingForUpdate: "最初の更新を待っています",
    filterLabel: "タイプでリソースを絞り込む",
    filters: {
      all: "すべて",
      service: "サービス",
      database: "Postgres",
      keyValue: "Key Value",
    },
    partialError:
      "一部のリソースデータを更新できませんでした。表示中のデータは古い可能性があります。",
    loadError:
      "リソースを読み込めませんでした。下に引っ張って、もう一度お試しください。",
    loading: "リソースの状態を読み込み中…",
    emptyTitle: "リソースがありません",
    emptyBody:
      "サービスとデータベースは dashboard.bex.co で作成すると、ここに表示されます。",
    emptyFilter: "このフィルターに一致するリソースがありません。",
    ungrouped: "ワークスペースのリソース",
    resourceAccessibility: "%{name}、%{type}、ステータス %{status}",
  },
  service: {
    title: "サービス",
    overview: "現在の状態",
    replicas: "インスタンス",
    instancesSuspended: "0（再開すると %{n}）",
    instancesSleeping: "0（復帰すると %{n}）",
    revision: "リビジョン",
    latestDeploy: "最新のデプロイ",
    partialError:
      "サービスの一部の情報を更新できませんでした。表示中のデータは古い可能性があります。",
    loadError: "サービスの情報を読み込めませんでした。",
    notFoundTitle: "サービスが見つかりません",
    notFoundBody:
      "このサービスはこのワークスペースに存在しないか、アクセス権がありません。",
  },
  cron: {
    title: "Cron 実行履歴",
    description: "サーバーから取得した最近の実行とタイミングです。",
    replacesRun: "「今すぐ実行」は、現在実行中の実行を置き換えます。",
    runNow: "今すぐ実行",
    endsRun: "進行中の実行 %{run} はキャンセルされます。",
    cancelCurrent: "現在の実行をキャンセル",
    suspended:
      "このサービスの一時停止中は「今すぐ実行」を利用できません。すでに実行中のものはキャンセルできます。",
    refreshRequired:
      "直前の操作が反映された可能性があります。別の操作を確定する前に、履歴を正常に更新してください。",
    refresh: "実行履歴を更新",
    refreshing: "更新中…",
    loadError: "Cron の実行履歴を読み込めませんでした。",
    refreshError:
      "更新できませんでした。以前に読み込んだ実行履歴を表示しています。",
    empty: "Cron の実行はまだありません。",
    loadMore: "以前の実行を読み込む",
    started: "開始: %{time}",
    finished: "終了: %{time}",
    duration: "所要時間: %{duration}",
    notStarted: "未報告",
    status: {
      inProgress: "進行中",
      succeeded: "成功",
      failed: "失敗",
      canceled: "キャンセル済み",
      unknown: "不明",
    },
    feedback: {
      ambiguous:
        "結果が確認できないままレスポンスが終了しました。実行履歴を更新し、内容を確認してから別の操作を確定してください。",
      convergenceTimeout:
        "サーバーは操作を受け付けましたが、ポーリングが終了するまでに実行履歴が反映されませんでした。別の操作の前に履歴を更新してください。",
    },
  },
  // The server's own words; tokenLabel falls back to a readable token.
  vocabulary: {
    status: {
      running: "稼働中",
      available: "利用可能",
      live: "公開中",
      succeeded: "成功",
      successful: "成功",
      failed: "失敗",
      unavailable: "利用不可",
      error: "エラー",
      recovery_failed: "リカバリ失敗",
      build_failed: "ビルド失敗",
      pre_deploy_failed: "プレデプロイ失敗",
      update_failed: "デプロイ失敗",
      unsuccessful: "失敗",
      creating: "作成中",
      pending: "保留中",
      building: "ビルド中",
      deploying: "デプロイ中",
      deleting: "削除中",
      recovery_in_progress: "リカバリ中",
      config_restart: "再起動中",
      upgrading: "アップグレード中",
      suspended: "一時停止中",
      created: "作成済み",
      queued: "待機中",
      build_in_progress: "ビルド実行中",
      pre_deploy_in_progress: "プレデプロイ実行中",
      update_in_progress: "デプロイ実行中",
      canceled: "キャンセル済み",
      deactivated: "無効化済み",
      hibernated: "スリープ中",
    },
    serviceType: {
      web_service: "Web サービス",
      private_service: "プライベートサービス",
      background_worker: "バックグラウンドワーカー",
      cron_job: "Cron ジョブ",
      static_site: "静的サイト",
      build_source: "ビルドソース",
    },
    prState: {
      open: "オープン",
      merged: "マージ済み",
      closed: "クローズ",
    },
  },
  metrics: {
    cores: "%{value} コア",
    title: "メトリクスのスナップショット",
    window: "過去 1 時間 · 30 秒ごとに更新",
    cpu: "CPU",
    memory: "メモリ",
    network: "アウトバウンドネットワーク",
    loading: "%{metric} を読み込み中",
    unavailable: "メトリクスのソースが設定されていません。",
    error: "このメトリクスを読み込めませんでした。",
    refreshError: "更新できませんでした。最後に読み込んだ値を表示しています。",
    partial: "一部のサンプルのみ — 有効な最新の値を表示しています。",
    degraded: "実際より少なく計測されている可能性があります: %{sources}",
    noData: "この期間のサンプルはありません。",
    lastSample: "最後のサンプル: %{time}",
    current: "現在 %{value}",
    samples: "過去 1 時間のサンプル %{points} 件",
  },
  events: {
    unknown: "イベント: %{type}",
    noType: "不明なタイプ",
    by: "%{person} による操作",
    byYou: "あなたによる操作",
    branchTransition: "ブランチ %{from} → %{to}",
    countTransition: "インスタンス %{from} → %{to}",
    reason: "理由: %{reason}",
    reasons: {
      superseded: "より新しいデプロイにこのデプロイが置き換えられました。",
      image_pull_backoff:
        "ランタイムが設定されたイメージを取得できませんでした。",
      readiness_failed: "実行中のインスタンスがヘルスチェックに失敗しました。",
      root_directory:
        "サービスのルートディレクトリに一致する変更ファイルがありませんでした。",
      build_filter:
        "変更されたファイルがサービスのビルドフィルターを通過しませんでした。",
      skip_phrase:
        "コミットメッセージにより、このデプロイのスキップが要求されました。",
      non_zero_exit: "実行はステータス %{exitCode} で終了しました。",
      oom_killed: "実行中にメモリが不足し、停止されました。",
      early_exit:
        "インスタンスのプロセスが終了したため、再起動しました。サービスは動き続けることが想定されています。",
      disk_restore_failed:
        "スナップショットからのディスクの復元に失敗したため、サービスは停止しています。",
      health_check_restart:
        "インスタンスがヘルスチェックに失敗し続けたため、再起動しました。",
      evicted: "実行が完了する前に、ノードから退避されました。",
      timed_out: "実行が 12 時間の上限に達したため、停止されました。",
      retries_exhausted: "すべての再試行に失敗しました。",
      instance: {
        non_zero_exit:
          "インスタンスのプロセスがステータス %{exitCode} で終了したため、再起動しました。",
        oom_killed:
          "インスタンスのメモリが不足したため（上限 %{memory}）、再起動しました。",
        readiness_failed_result:
          "実行中のインスタンスがヘルスチェックに失敗しました: %{result}。",
        oom_killed_no_limit:
          "インスタンスのメモリが不足したため、再起動しました。",
        evicted: "インスタンスが退避され、置き換えられました。",
        evicted_reason: "インスタンスが退避され、置き換えられました。%{result}",
        health_check_restart_result:
          "インスタンスがヘルスチェックに失敗し続けたため、再起動しました。最後の結果: %{result}。",
        health_check_restart_137:
          "終了コード 137 (SIGKILL): ヘルスチェックの失敗が続いたことによる再起動の際、インスタンスが正常にシャットダウンしませんでした。",
        health_check_restart_exit:
          "再起動の際、プロセスはステータス %{exitCode} で終了しました。",
      },
      build: {
        oom_killed: "ビルドのメモリが不足しました（上限 %{memory}）。",
        oom_killed_no_limit: "ビルドのメモリが不足しました。",
      },
      job: {
        non_zero_exit: "ジョブはステータス %{exitCode} で終了しました。",
        oom_killed:
          "ジョブのメモリが不足し（上限 %{memory}）、停止されました。",
        oom_killed_no_limit: "ジョブのメモリが不足し、停止されました。",
        evicted: "ジョブが完了する前に、ノードから退避されました。",
        evicted_reason:
          "ジョブが完了する前に、ノードから退避されました。%{result}",
        timed_out: "ジョブが 30 日間の上限に達したため、停止されました。",
      },
    },
    types: {
      deploy_started: "デプロイ開始",
      deploy_ended: "デプロイ終了",
      zero_downtime_redeploy_started: "ゼロダウンタイム再デプロイ開始",
      zero_downtime_redeploy_ended: "ゼロダウンタイム再デプロイ終了",
      build_started: "ビルド開始",
      build_ended: "ビルド終了",
      pre_deploy_started: "プレデプロイ開始",
      pre_deploy_ended: "プレデプロイ終了",
      initial_deploy_hook_started: "初回デプロイフック開始",
      initial_deploy_hook_ended: "初回デプロイフック終了",
      image_pull_failed: "イメージの取得に失敗",
      artifact_fetch_failed: "アーティファクトの取得に失敗",
      pipeline_minutes_exhausted: "パイプライン時間を使い切りました",
      cron_job_run_started: "Cron 実行開始",
      cron_job_run_ended: "Cron 実行完了",
      job_started: "ジョブ開始",
      job_run_ended: "ジョブ終了",
      job_canceled: "ジョブをキャンセル",
      suspender_removed: "再開",
      suspender_added: "一時停止",
      server_failed: "インスタンスの障害",
      server_hardware_failure: "ハードウェア障害",
      server_restarted: "サーバーを再起動",
      service_resumed: "サービスを再開",
      service_suspended: "サービスを一時停止",
      service_hibernated: "サービスがスリープ状態になりました",
      service_woken: "サービスが起動しました",
      server_available: "サービスが復旧しました",
      service_disk_usage_high: "ディスク使用量が高い状態",
      service_disk_usage_recovered: "ディスク使用量が回復",
      autoscaling_started: "オートスケーリング開始",
      autoscaling_ended: "オートスケーリング終了",
      autoscaling_config_changed: "オートスケーリング設定を変更",
      instance_count_changed: "インスタンス数を変更",
      branch_changed: "ブランチを変更",
      branch_deleted: "ブランチを削除",
      commit_ignored: "コミットを無視",
      plan_changed: "インスタンスタイプを変更",
      maintenance_mode_enabled: "メンテナンスモード設定を変更",
      maintenance_mode_uri_updated: "メンテナンスモードの URI を更新",
      edge_cache_enabled: "エッジキャッシュを有効化",
      edge_cache_disabled: "エッジキャッシュを無効化",
      edge_cache_purged: "エッジキャッシュをパージ",
      env_vars_changed: "環境変数を変更",
      service_environment_changed: "環境設定を変更",
      service_moved: "サービスを移動",
      env_group_linked: "環境グループをリンク",
      env_group_unlinked: "環境グループのリンクを解除",
      auto_deploy_enabled: "自動デプロイを更新",
      auto_deploy_disabled: "自動デプロイを更新",
      auto_deploy_changed: "自動デプロイを更新",
      idle_timeout_changed: "アイドルタイムアウトを更新",
      root_directory_changed: "ビルドとデプロイの設定を変更",
      dockerfile_path_changed: "ビルドとデプロイの設定を変更",
      docker_context_changed: "ビルドとデプロイの設定を変更",
      port_changed: "ポートを変更",
      build_filter_changed: "ビルドとデプロイの設定を変更",
      commands_changed: "ビルドとデプロイの設定を変更",
      source_changed: "ビルドとデプロイの設定を変更",
      artifact_source_changed: "ビルドソースを変更",
      display_name_changed: "表示名を変更",
      pre_deploy_command_changed: "ビルドとデプロイの設定を変更",
      max_shutdown_delay_changed: "ビルドとデプロイの設定を変更",
      publish_path_changed: "Static Site の設定を変更",
      routes_changed: "Static Site の設定を変更",
      headers_changed: "Static Site の設定を変更",
      custom_domain_added: "カスタムドメインを追加",
      custom_domain_removed: "カスタムドメインを削除",
      custom_domain_verified: "カスタムドメインを検証",
      disk_created: "ディスクを作成",
      disk_updated: "ディスクを更新",
      disk_deleted: "ディスクを削除",
      disk_snapshot_restored: "ディスクのスナップショットを復元",
      deploy_hook_regenerated: "ビルドとデプロイの設定を変更",
      notify_on_fail_changed: "障害通知を更新",
      subdomain_policy_changed: "プラットフォームのサブドメインを更新",
      ip_allow_list_changed: "サービス設定を変更",
    },
  },
  deploys: {
    reasons: {
      http_port_waiting: "コンテナーの起動を待ってから HTTP ポートを検出します",
      http_port_detecting: "コンテナーの HTTP ポートを検出しています",
      http_port_limit:
        "検出された HTTP ポートがサービスの 75 ポートの上限を超えています。PORT を明示的に設定してください",
      http_port_detected:
        "ポート %{port} で HTTP を検出しました。このポートで提供します",
      http_port_not_answering:
        "ポート %{port} は接続を受け付けましたが、まだ HTTP に応答していません。コンテナーの起動中はスキャンを続けます",
      http_port_none_yet:
        "HTTP に応答するポートはまだありません。コンテナーの起動中はスキャンを続けます",
      http_port_fallback:
        "HTTP に応答するポートがなかったため、フォールバックのポート %{port} を使用します。HTTP リスナーが別のポートにバインドされている場合は、PORT をそのポートに設定してください",
      http_port_localhost_only:
        "0.0.0.0 で開いているポートは検出されませんでしたが、localhost でポートが開いています (%{ports})。サーバーをホスト 0.0.0.0 にバインドしてください。コンテナーの起動中はスキャンを続けます",
      http_port_none_http:
        "0.0.0.0 でポートが開いています (%{ports}) が、まだどれも HTTP に応答しません。コンテナーの起動中はスキャンを続けます。サービスが公開 HTTP トラフィックを受信する必要がない場合は、代わりに Private Service を作成してください",
      image_not_found:
        "イメージ %{image} がレジストリに見つかりませんでした。リポジトリまたはタグが存在しません。イメージの URL とタグを確認するか、存在するダイジェストをデプロイしてください",
      image_credential_refused:
        "%{host} がイメージ %{image} に対するこのサービスのレジストリ認証情報を拒否しました (HTTP %{status})。認証情報のユーザー名とトークンを確認するか、このサービスから認証情報を削除して、パブリックイメージを匿名で取得してください",
      image_access_refused:
        "レジストリがイメージ %{image} へのアクセスを拒否しました。イメージがプライベートの場合は、%{host} のレジストリ認証情報をこのサービスに追加してください",
      image_source_credential_refused:
        "%{host} がイメージ %{image} に対するこのサービスのビルドソースのレジストリ認証情報を拒否しました (HTTP %{status})。認証情報のユーザー名とトークンを確認するか、ビルドソースから認証情報を削除して、パブリックイメージを匿名で取得してください",
      image_source_access_refused:
        "レジストリがイメージ %{image} へのアクセスを拒否しました。イメージがプライベートの場合は、%{host} のレジストリ認証情報をこのサービスのビルドソースに追加してください",
      image_read_refused:
        "レジストリがイメージ %{image} の読み取りを拒否しました (HTTP %{status})。イメージの URL とタグを確認してください",
      image_registry_unreachable:
        "レジストリ %{host} が %{minutes} 分間イメージ %{image} の読み取りに応答しませんでした。しばらく待ってからもう一度デプロイするか、レジストリ提供元のステータスページを確認してください",
      image_registry_unavailable:
        "レジストリ %{host} が利用できず、イメージ %{image} を提供できませんでした。しばらく待ってからもう一度デプロイするか、レジストリ提供元のステータスページを確認してください",
      image_registry_rate_limited:
        "レジストリ %{host} がレート制限によりイメージ %{image} の pull を拒否しました (HTTP 429)。レート制限がリセットされるまで待つか、レート制限の高いアカウントのレジストリ認証情報を使うか、イメージを別のレジストリにミラーしてください",
      image_pull_internal_retrying:
        "コードや設定の問題ではなく、内部システムエラーにより、イメージ %{image} を pull できませんでした。pull は再試行されます",
      image_pull_internal_failed:
        "コードや設定の問題ではなく、内部システムエラーにより、イメージ %{image} を pull できませんでした。もう一度デプロイして再試行してください",
      image_too_large:
        "イメージ %{image} の圧縮後のサイズは %{size} GB で、イメージの圧縮サイズの上限 10 GB を超えています。マルチステージビルドやより小さなベースイメージを使うなどしてイメージのサイズを減らし、もう一度デプロイしてください",
      image_platform_unsupported:
        "イメージ %{image} は、サービスが実行されるプラットフォーム %{platform} 向けにビルドされていません。docker build --platform %{platform} などでこのプラットフォーム向けにビルドしてプッシュし、もう一度デプロイしてください",
      image_unreadable:
        "イメージ %{image} を読み取れませんでした: %{cause}。イメージとそのレジストリを確認し、イメージが破損している場合はプッシュし直してから、もう一度デプロイしてください",
      image_user_unknown:
        "イメージ %{image} で設定されているユーザー %{user} は、イメージの /etc/passwd または /etc/group に見つかりませんでした。USER に数値の uid:gid またはイメージ内で定義されたユーザーを指定して、もう一度デプロイしてください",
      image_unavailable_serving:
        "%{cause}。実行中のインスタンスには影響しませんが、再起動やスケールアップなどイメージを再度 pull する操作は、イメージに再びアクセスできるようになるまで失敗します",
      build_timed_out:
        "ビルドがビルド時間の上限内に完了しませんでした。ビルドログを確認してください",
      build_out_of_memory:
        "コードのビルド中にメモリが不足しました（%{memory} を超えて使用）。ビルドのメモリ使用量を減らしてください。型チェックなど不要な処理をビルドから外すか、NODE_OPTIONS=--max-old-space-size で Node.js ビルドのヒープを制限してください",
      pre_deploy_timed_out:
        "プレデプロイコマンドが制限時間内に完了しませんでした。プレデプロイのログを確認してください",
      health_timed_out:
        "デプロイがヘルスゲートの制限時間内に正常になりませんでした。サービスのログを確認してください",
      startup_out_of_memory:
        "起動中にインスタンスのメモリが不足しました（コンピュートプランの上限は %{memory}、終了コード %{code}）。メモリ使用量を減らすか、より大きなコンピュートプランを選択してください",
      startup_crash_restarting:
        "コンテナが起動直後に終了し、再起動を繰り返しています（最後の終了コード %{code}）。サービスのログでクラッシュ時の出力を確認してください。%{hint}",
      startup_crash_stopped:
        "コンテナが起動直後に終了し、そのインスタンスは停止しました（最後の終了コード %{code}）。サービスのログでクラッシュ時の出力を確認してください。%{hint}",
      startup_early_exit_restarting:
        "コンテナが起動直後に終了し、再起動を繰り返しています（最後の終了コード 0）。プロセスは「正常に」終了しましたが、終了が早すぎます。サービスは継続して実行されるもので、SIGTERM を受け取るまで終了してはいけません。作業が終わると終了するタスクには Cron Job を使用してください。終了した理由をサービスのログで確認してください。%{hint}",
      startup_early_exit_stopped:
        "コンテナが起動直後に終了し、そのインスタンスは停止しました（最後の終了コード 0）。プロセスは「正常に」終了しましたが、終了が早すぎます。サービスは継続して実行されるもので、SIGTERM を受け取るまで終了してはいけません。作業が終わると終了するタスクには Cron Job を使用してください。終了した理由をサービスのログで確認してください。%{hint}",
      start_program_missing:
        "コンテナーを開始できませんでした: 起動プログラム「%{program}」はこのイメージに存在しません。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドとイメージのエントリポイントを確認してください。",
      start_program_not_executable:
        "コンテナーを開始できませんでした: 起動プログラム「%{program}」はこのイメージで実行可能になっていません。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドとイメージのエントリポイントを確認してください。",
      start_program_not_executed:
        "コンテナーを開始できませんでした: コンテナーランタイムが起動プログラム「%{program}」を実行できませんでした。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドとイメージのエントリポイントを確認してください。",
      start_shell_missing:
        "コンテナーを開始できませんでした: 起動プログラム「%{program}」はこのイメージに存在しません。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドは %{program} -c を通じて実行されます。Docker コマンドを消去してイメージのデフォルトのプログラムを使用するか、%{program} を含むイメージを使用してください。",
      start_shell_not_executable:
        "コンテナーを開始できませんでした: 起動プログラム「%{program}」はこのイメージで実行可能になっていません。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドは %{program} -c を通じて実行されます。Docker コマンドを消去してイメージのデフォルトのプログラムを使用するか、%{program} を含むイメージを使用してください。",
      start_shell_not_executed:
        "コンテナーを開始できませんでした: コンテナーランタイムが起動プログラム「%{program}」を実行できませんでした。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドは %{program} -c を通じて実行されます。Docker コマンドを消去してイメージのデフォルトのプログラムを使用するか、%{program} を含むイメージを使用してください。",
      start_environment_too_large:
        "コンテナーを開始できませんでした: 環境が大きすぎるため「%{program}」を起動できません。1 つの変数は最大 128 KiB、環境全体は約 2 MiB までです。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。大きな値をシークレットファイルに移すか、環境グループのリンクを解除してください。",
      start_could_not_launch:
        "コンテナーを開始できませんでした: コンテナーランタイムが起動プログラムを起動できませんでした。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドとイメージのエントリポイントを確認してください。",
      probe_http_waiting:
        "コンテナーは実行中ですが、%{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: ポート %{port} への GET %{path}。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。%{hint}",
      probe_http_waiting_restarted:
        "コンテナーは実行中ですが、%{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: ポート %{port} への GET %{path}。ライブネスチェックによってコンテナーはすでに %{restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。%{hint}",
      probe_http_failed:
        "コンテナーは実行中ですが、ロールアウトの制限時間内に %{kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: ポート %{port} への GET %{path}。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。%{hint}",
      probe_http_failed_restarted:
        "コンテナーは実行中ですが、ロールアウトの制限時間内に %{kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: ポート %{port} への GET %{path}。ライブネスチェックによってコンテナーはすでに %{restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。%{hint}",
      probe_tcp_waiting:
        "コンテナーは実行中ですが、%{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: ポート %{port} への TCP 接続。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、そのポートでプロセスがリッスンしているかどうかだけを確認します。%{hint}",
      probe_tcp_waiting_restarted:
        "コンテナーは実行中ですが、%{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: ポート %{port} への TCP 接続。ライブネスチェックによってコンテナーはすでに %{restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、そのポートでプロセスがリッスンしているかどうかだけを確認します。%{hint}",
      probe_tcp_failed:
        "コンテナーは実行中ですが、ロールアウトの制限時間内に %{kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: ポート %{port} への TCP 接続。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、そのポートでプロセスがリッスンしているかどうかだけを確認します。%{hint}",
      probe_tcp_failed_restarted:
        "コンテナーは実行中ですが、ロールアウトの制限時間内に %{kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: ポート %{port} への TCP 接続。ライブネスチェックによってコンテナーはすでに %{restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、そのポートでプロセスがリッスンしているかどうかだけを確認します。%{hint}",
      rollout_deadline_exceeded:
        "ロールアウトが進行の制限時間内に正常になりませんでした",
      pre_deploy_window_exceeded:
        "プレデプロイコマンドが %{minutes} 分の制限時間内に完了しませんでした。プレデプロイのログを確認してください",
      pre_deploy_out_of_memory:
        "プレデプロイコマンドでメモリ不足が発生しました (終了コード %{code})。プレデプロイのログを確認してください",
      pre_deploy_exited:
        "プレデプロイコマンドが終了コード %{code} で終了しました。プレデプロイのログを確認してください",
      pre_deploy_failed:
        "プレデプロイコマンドが失敗しました。プレデプロイのログを確認してください",
      pre_deploy_could_not_launch:
        "プレデプロイコマンドを開始できませんでした: コンテナーランタイムがそのプログラムを起動できず、プログラムは一度も実行されなかったため、プレデプロイのログはありません",
      pre_deploy_program_missing:
        "プレデプロイコマンドを開始できませんでした: プログラム「%{program}」はこのイメージに存在しません。プログラムは一度も実行されなかったため、プレデプロイのログはありません",
      pre_deploy_program_not_executable:
        "プレデプロイコマンドを開始できませんでした: プログラム「%{program}」はこのイメージで実行可能になっていません。プログラムは一度も実行されなかったため、プレデプロイのログはありません",
      pre_deploy_program_not_executed:
        "プレデプロイコマンドを開始できませんでした: コンテナーランタイムが「%{program}」を実行できませんでした。プログラムは一度も実行されなかったため、プレデプロイのログはありません",
      build_never_started: "ビルドが開始されませんでした: %{cause}",
      build_abandoned:
        "ビルドがビルド時間の上限内に完了せず、その理由を説明するためのこのサービスの App レコードも読み取れませんでした",
      deploy_abandoned:
        "デプロイが制限時間内に完了せず、その理由を説明するためのこのサービスの App レコードも読み取れませんでした",
      platform_error:
        "コードや設定の問題ではなく、プラットフォームのエラーにより、bex はこのリリースを適用できませんでした。参照番号 %{ref} を添えてサポートにお問い合わせください",
      probe_other_waiting:
        "コンテナーは実行中ですが、%{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: 設定されたヘルスチェック。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。%{hint}",
      probe_other_waiting_restarted:
        "コンテナーは実行中ですが、%{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: 設定されたヘルスチェック。ライブネスチェックによってコンテナーはすでに %{restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。%{hint}",
      probe_other_failed:
        "コンテナーは実行中ですが、ロールアウトの制限時間内に %{kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: 設定されたヘルスチェック。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。%{hint}",
      probe_other_failed_restarted:
        "コンテナーは実行中ですが、ロールアウトの制限時間内に %{kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: 設定されたヘルスチェック。ライブネスチェックによってコンテナーはすでに %{restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。%{hint}",
      probe_open_port_waiting:
        "コンテナーは実行中ですが、%{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: インスタンスで開いている任意のポートへの TCP 接続。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、プロセスが少なくとも 1 つのポートでリッスンしているかどうかだけを確認します。%{hint}",
      probe_open_port_waiting_restarted:
        "コンテナーは実行中ですが、%{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: インスタンスで開いている任意のポートへの TCP 接続。ライブネスチェックによってコンテナーはすでに %{restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、プロセスが少なくとも 1 つのポートでリッスンしているかどうかだけを確認します。%{hint}",
      probe_open_port_failed:
        "コンテナーは実行中ですが、ロールアウトの制限時間内に %{kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: インスタンスで開いている任意のポートへの TCP 接続。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、プロセスが少なくとも 1 つのポートでリッスンしているかどうかだけを確認します。%{hint}",
      probe_open_port_failed_restarted:
        "コンテナーは実行中ですが、ロールアウトの制限時間内に %{kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: インスタンスで開いている任意のポートへの TCP 接続。ライブネスチェックによってコンテナーはすでに %{restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、プロセスが少なくとも 1 つのポートでリッスンしているかどうかだけを確認します。%{hint}",
      hint_image_default_port:
        " ポート %{port} で TCP 接続を受け付けたものはありませんでした。イメージが TCP ポートを宣言していないため、これがデフォルトのポートです。サーバーは PORT (%{port}) のポートで、ホスト 0.0.0.0 にバインドする必要があります。",
      hint_image_declared_ports:
        " ポート %{port} で TCP 接続を受け付けたものはありませんでした。これはイメージが宣言した TCP ポート (%{ports}) から選ばれたプライマリポートです。サーバーをそのいずれかのポートで 0.0.0.0 にバインドするか、環境変数 PORT をサーバーがリッスンしているポートに設定してください。",
      hint_web_image_declared_ports:
        " ポート %{port} で TCP 接続を受け付けたものはありませんでした。これはイメージが宣言した TCP ポート (%{ports}) から選ばれたプライマリポートです。サーバーは PORT (%{env}) のポート、またはイメージが宣言したいずれかのポートで、ホスト 0.0.0.0 にバインドする必要があります。",
      hint_env_port_only:
        " ポート %{port} で TCP 接続を受け付けたものはありませんでした。これはサービスの環境変数 PORT で設定されており、イメージは他の TCP ポートを宣言していません。サーバーをポート %{port} で 0.0.0.0 にバインドするか、環境変数 PORT をサーバーがリッスンしているポートに設定してください。",
      hint_env_port_closed:
        " ポート %{port} で TCP 接続を受け付けたものはありませんでした。これはサービスの環境変数 PORT で設定されています。サーバーをポート %{port} でホスト 0.0.0.0 にバインドするか、環境変数 PORT をサーバーがリッスンしているポートに変更してください。",
      hint_last_result: " 最後の結果: %{result}。",
      hint_configured_port_only:
        " ポート %{port} で TCP 接続を受け付けたものはありませんでした。これはサービスに設定されたポートで、イメージは他の TCP ポートを宣言していません。サーバーをポート %{port} で 0.0.0.0 にバインドするか、環境変数 PORT をサーバーがリッスンしているポートに設定してください。",
      hint_env_port_declared:
        " ポート %{port} で TCP 接続を受け付けたものはありませんでした。これはサービスの環境変数 PORT で設定されており、イメージは TCP ポート (%{ports}) を宣言しています。環境変数 PORT をサーバーがリッスンしているポートに変更するか、削除してイメージのポートを使用してください。",
      hint_configured_port_declared:
        " ポート %{port} で TCP 接続を受け付けたものはありませんでした。これはサービスに設定されたポートで、イメージは TCP ポート (%{ports}) を宣言しています。環境変数 PORT をサーバーがリッスンしているポートに設定してください。",
      hint_background_worker:
        " サービスがどのポートでもトラフィックを受信する必要がない場合は、代わりに Background Worker を作成してください。",
      hint_no_http_discovered:
        " 起動時の検出で HTTP に応答したポートはありませんでした。",
      hint_listening: " プロセスはポート %{port} でリッスンしています。",
      hint_listening_adopted:
        " プロセスはポート %{port} でリッスンしており、サービスはこのポートを使用するようになりました。",
      hint_listening_ports:
        " プロセスはポート %{port} ではなく、ポート %{ports} でリッスンしています。環境変数 PORT を、HTTP を提供するポートに設定してください。",
      hint_listening_primary:
        " プロセスはポート %{port} でリッスンしており、サービスはこのポートをプライマリポートとして使用するようになりました。",
      hint_no_open_port:
        " インスタンスで開いているポートが検出されませんでした。サーバーは PORT (%{port}) のポートで、ホスト 0.0.0.0 にバインドする必要があります。",
      hint_no_open_port_before:
        " インスタンスで開いているポートが検出されませんでした。サーバーは PORT (%{port}) のポートで、ホスト 0.0.0.0 にバインドする必要があります。以前はポート %{previous} でリッスンしていました。",
      hint_no_open_service_port:
        " インスタンスで開いているポートが検出されませんでした。サーバーはサービスのポート (%{port}) で、ホスト 0.0.0.0 にバインドする必要があります。",
      hint_no_open_port_localhost:
        " 0.0.0.0 で開いているポートは検出されませんでしたが、localhost でポートが開いています (%{ports})。サーバーは PORT (%{port}) のポートで、ホスト 0.0.0.0 にバインドする必要があります。",
      hint_no_open_http_port:
        " 0.0.0.0 でポートが開いています (%{ports}) が、どれも HTTP に応答しません。サーバーは PORT (%{port}) のポートで HTTP を提供する必要があります。サービスが公開 HTTP トラフィックを受信する必要がない場合は、代わりに Private Service を作成してください。",
      hint_reserved_port:
        " プロセスは予約ポート %{reserved} で HTTP を提供しています。代わりに PORT (%{port}) のポートで 0.0.0.0 にサーバーをバインドしてください。予約ポートは 18012、18013、19099 です。",
      hint_crash_port_bind:
        " クラッシュの原因がポートのバインドの場合: プロセスは $PORT (%{port}) でリッスンする必要があります。",
      hint_early_exit_port:
        " サーバーは SIGTERM を受け取るまで $PORT (%{port}) でリッスンし続ける必要があります。",
      queued_build_limit:
        "%{noun}では同時ビルドが %{active}/%{limit} 件実行中です。空きスロットを待機しています",
      queued_cluster_full:
        "クラスターのビルド容量が上限に達しています。空きスロットを待機しています",
      queued_slot_taken:
        "同時ディスパッチにより最後のビルドスロットが使用されました。空きスロットを待機しています",
      queued_database:
        "ビルド前に、リンクされたデータベース %{database} が利用可能になるのを待機しています",
      queued_key_value:
        "ビルド前に、リンクされた Key Value %{keyvalue} が利用可能になるのを待機しています",
      queued_service:
        "ビルド前に、リンクされたサービス %{service} が稼働するのを待機しています",
      queued_datastore:
        "ビルド前に、リンクされたデータストアの接続情報を待機しています",
      waiting_database:
        "リンクされたデータベース %{database} が利用可能になるのを待機しています",
      waiting_key_value:
        "リンクされた Key Value %{keyvalue} が利用可能になるのを待機しています",
      waiting_service:
        "リンクされたサービス %{service} が稼働するのを待機しています",
      queued_build_credential:
        "レジストリがこのアプリのビルド認証情報を受け付けるのを待機しています",
      queued_pull_credential:
        "レジストリがこのアプリのプル認証情報を受け付けるのを待機しています",
      queued_capacity: "ビルド容量を待機しています: %{detail}",
      queued_capacity_pod:
        "ビルド容量を待機しています: ビルドジョブをディスパッチしました。ビルド Pod が作成されるのを待機しています",
      queued_capacity_no_node:
        "ビルド容量を待機しています: 空きのあるビルドノードがまだありません",
      queued_capacity_short:
        "ビルド容量を待機しています: 空きのあるビルドノードがまだありません (%{resources} の空きが不足しています)",
    },
    reasonParams: {
      kind: { startup: "スタートアップ", readiness: "レディネス" },
      noun: { workspace: "ワークスペース" },
    },
  },
  datastores: {
    overview: "現在の状態",
    postgres: "Postgres",
    keyValue: "Key Value",
    plan: "プラン",
    id: "リソース ID",
    loadError:
      "このデータストアを更新できませんでした。表示中の状態は古い可能性があります。下に引っ張って、もう一度お試しください。",
    notFoundTitle: "データストアが見つかりません",
    notFoundBody:
      "このデータストアはこのワークスペースに存在しないか、アクセス権がありません。",
  },
  dataCenter: {
    label: "データセンター",
    names: { fsn1: "ファルケンシュタイン（ドイツ）" },
  },
  postgresInsights: {
    title: "Postgres のインサイト",
    connection: "データベースへの到達性",
    capacity: "容量",
    logicalSize: "データベースの論理サイズ",
    diskUsed: "ディスク使用量",
    diskCapacity: "ディスク容量",
    connections: "接続数",
    tables: "テーブルスキャンの指標",
    tableSummary: "%{size} · seq %{sequential} · idx %{index} · dead %{dead}",
    noTableData: "テーブルの観測データは返されませんでした。",
    sourceUnavailable: "このインサイトのソースが設定されていません。",
    transportError:
      "このインサイトのリクエストがサーバーに到達しませんでした。",
    blocked: {
      suspended: "インサイトを表示するには、データベースを再開してください。",
      starting: "データベースが利用可能になるとインサイトが表示されます。",
    },
    state: {
      loading: "確認中",
      empty: "観測データなし",
      current: "最新",
      stale: "古い情報",
      degraded: "一部のみ",
      suspended: "一時停止中",
      starting: "準備中",
      "source-unavailable": "ソースを利用できません",
      "transport-error": "接続エラー",
    },
    connectionState: {
      loading: "データベースの応答を確認中…",
      empty: "データベースの観測データなし",
      current: "データベースが応答しました",
      stale: "最後の応答は古い情報です",
      degraded: "チェックの一部のみ完了しました",
      suspended: "データベースは一時停止中です",
      starting: "データベースは準備中です",
      "source-unavailable": "データベースのインサイトのソースを利用できません",
      "transport-error": "データベースのチェックがサーバーに到達しませんでした",
    },
  },
  keyValueInsights: {
    title: "Key Value のインサイト",
    refreshing: "Key Value のインサイトを更新中",
    window: "過去 1 時間 · 30 秒ごとに更新",
    suspended:
      "インサイトを表示するには、Key Value インスタンスを再開してください。",
    connectionHealth: "可用性（プロトコルの ping ではありません）",
    storage: "ストレージの使用量 / 容量",
    noDisk: "無料の Key Value インスタンスはデータをディスクに永続化しません",
    memory: "メモリ使用量",
    connections: "接続中のクライアント",
    health: {
      available: "利用可能",
      creating: "作成中",
      restarting: "再起動中",
      unavailable: "利用不可",
      suspended: "一時停止中",
      unknown: "不明",
    },
  },
  safeActions: {
    cardTitle: "安全な操作",
    title: "操作の確認",
    message:
      "この操作と対象を、そのまま確認してください。アプリが変更を自動的に再試行することはありません。",
    serverConfirmation:
      "この保護されたリソースには、2 回目の確認が必要です。サーバーのフレーズ: %{confirmation}",
    autoDeployOff:
      "意図しないデプロイを防ぐため、このサービスでは自動デプロイが無効になります。",
    confirm: "確認",
    cancel: "キャンセル",
    pending: "送信中…",
    accepted: "サーバーが操作を受け付けました。新しい状態を待っています…",
    noneAvailable: "現在の状態では、安全な操作はありません。",
    dismiss: "閉じる",
    refreshFirst: "先に更新",
    actions: {
      triggerDeploy: "最新をデプロイ",
      cancelDeploy: "実行中のデプロイをキャンセル",
      rollbackDeploy: "デプロイをロールバック",
      restartService: "サービスを再起動",
      suspendService: "サービスを一時停止",
      resumeService: "サービスを再開",
      restartDatabase: "Postgres を再起動",
      suspendDatabase: "Postgres を一時停止",
      resumeDatabase: "Postgres を再開",
      suspendKeyValue: "Key Value を一時停止",
      resumeKeyValue: "Key Value を再開",
    },
    feedback: {
      success:
        "サーバーが操作を受け付けました。更新された状態は、引き続きサーバーから取得されます。",
      acceptedUnverified:
        "サーバーは操作を受け付けましたが、この API では操作が完了したかどうかを確認できません。引き続き現在の状態を確認してください。",
      authorizationDenied:
        "この操作を実行する権限がありません。成功したものとは見なされていません。",
      conflict:
        "リソースの状態が変更されたため、操作は送信されませんでした。更新して、もう一度確認してください。",
      timeoutUnknown:
        "レスポンスが届きませんでした。操作は反映された可能性があります。別の確認を作成する前に、サーバーの状態を更新してください。",
      auditPending: "操作は反映されましたが、監査の結果はまだ保留中です。",
      auditUnavailable:
        "監査の状態を利用できないため、操作の結果は不完全です。",
      failed:
        "操作に失敗しました。サーバーの現在の状態は、ローカルでは変更されていません。",
      canceled: "保留中の操作は、ローカルでキャンセルされました。",
    },
  },
  resourceActions: {
    blocked: {
      protectedConfirmation:
        "この保護されたリソースでこの操作を実行するには、追加の確認が必要です。",
      suspended: "リソースの一時停止中は利用できません。先に再開してください。",
      alreadySuspended:
        "このリソースはすでに一時停止中のため、一時停止するものはありません。",
      noActiveDeploy: "現在、キャンセルできる実行中のデプロイはありません。",
      noActiveRun: "現在、キャンセルできる実行中の実行はありません。",
      noEligibleRollbackTarget:
        "ロールバック先にできる以前のデプロイはありません。",
      billingBlocked:
        "この操作を実行する前に、請求の対応が必要です。ダッシュボードで解決してください。",
      notSuspended:
        "このリソースは一時停止中ではないため、再開するものはありません。",
      expired:
        "無料プランの有効期限が切れたため、このリソースは一時停止のままです。再開するには有料プランにアップグレードしてください。",
      recoveryFailed:
        "このデータベースの復旧に失敗したため、削除するまでこの状態のままになります。削除して、新しい復旧を開始してください。",
      freeHoursExhausted:
        "今月の無料インスタンス時間を使い果たしたため、このサービスは一時停止のままです。無料サービスは翌月に再開します。今すぐ実行するには有料プランにアップグレードしてください。",
      bandwidthExhausted:
        "今月のプランに含まれる帯域を使い果たしたため、このサービスは一時停止のままです。サービスは翌月に再開します。今すぐ実行するにはお支払い方法を追加してください。",
      highEgress:
        "この無料 Web サービスはパブリックインターネットへ異常に多くの通信を送信したため、一時停止のままです。実行するにはコンピュートプランをアップグレードしてください。",
      paidPlanRequired:
        "シェルを利用するには有料のコンピュートプランが必要です。無料のサービスではSSHもシェルも使えません。",
      scalePlanRequired:
        "Webサービスと静的サイトのインバウンドIPルールにはScaleプラン以上が必要です。",
      noRunningInstance:
        "このサービスにはまだ公開中のデプロイがありません。先にデプロイするか、実行中のデプロイが公開されるまでお待ちください。",
      noSuccessfulBuild:
        "まだ成功したビルドが検出されていません。最初のデプロイが公開されるまでお待ちください。",
      buildSourceNotBuilt:
        "このサービスのビルドソースはまだビルドされていません。先にビルドしてください。",
      diskAttached:
        "このサービスにはすでにディスクがあります。1つのサービスに追加できるディスクは1つだけです。",
      multipleInstances:
        "永続ディスクを使用するサービスは 1 インスタンスでのみ実行できます。ディスクを追加する前に 1 インスタンスへスケールダウンしてください。",
      autoscalingEnabled:
        "永続ディスクを使用するサービスではオートスケーリングを利用できません。ディスクを追加する前にオートスケーリングを無効にしてください。",
      diskRestoreInProgress:
        "このディスクではすでにスナップショットを復元中です。その復元が完了するまでお待ちください。",
      unavailable:
        "サーバーが現在この操作を確認できませんでした。もう一度お試しください。",
      generic:
        "サーバーは現在この操作を許可していません。もう一度お試しください。",
    },
  },
  sessions: {
    title: "エージェントセッション",
    body: "コーディングエージェントの作業を、スマートフォンから割り当てて監督します。",
    gated: "ADR047 フェーズ 1 が必要です",
  },
  agentSessions: {
    heading: "エージェントの状況をひと目で確認",
    description: "進捗の確認、結果のレビュー、新しいタスクの開始ができます。",
    newShort: "新規",
    loading: "セッションを読み込み中…",
    refreshError:
      "更新できませんでした。以前に読み込んだセッションを表示しています。",
    unavailable: "セッションを読み込めませんでした。もう一度お試しください。",
    loadMore: "さらに読み込む",
    emptyTitle: "エージェントセッションはまだありません",
    emptyBody:
      "スマートフォンから、リポジトリにコーディングエージェントのタスクを割り当てましょう。",
    phase: {
      creating: "開始中",
      running: "実行中",
      resuming: "再開中",
      redispatching: "再ディスパッチ中",
      completed: "完了",
      failed: "失敗",
      canceling: "キャンセル中",
      canceled: "キャンセル済み",
      unknown: "不明",
    },
    composer: {
      new: "新規セッション",
      title: "新しいエージェントセッション",
      close: "閉じる",
      repo: "リポジトリ",
      agent: "エージェント",
      agentAuto: "自動",
      model: "モデル",
      modelDefault: "%{model}（デフォルト）",
      sandbox: "サンドボックス",
      sandboxOption: "%{name} · CPU %{cpu} コア、メモリ %{memory} GB",
      sandboxDefault: "%{template}（デフォルト）",
      pickerDone: "完了",
      pickerCancel: "キャンセル",
      searchRepo: "リポジトリを検索",
      searchEmpty: "一致するリポジトリがありません",
      prompt: "タスク",
      promptPlaceholder: "何でも聞いてください",
      submit: "タスクを割り当てる",
      submitted: "セッションを割り当てました。",
      openSession: "セッションを開く",
      reposError: "リポジトリを読み込めませんでした。",
      noRepos:
        "リポジトリはまだありません。デスクトップで bex GitHub App にリポジトリへのアクセスを許可してください。",
      refreshError:
        "更新できませんでした。以前に読み込んだ選択肢を表示しています。",
      setupError:
        "設定を読み込めませんでした。接続を確認して、もう一度お試しください。",
      setupTitle: "デスクトップでセットアップを完了してください",
      needGithub:
        "プルリクエストを作成するには、デスクトップで GitHub を接続してください。",
      needModelKey:
        "セッションを実行するには、ワークスペースの管理者が、Web ダッシュボードのワークスペースの設定 → エージェントでモデルプロバイダーのキーを追加する必要があります。",
      notEnabledTitle: "エージェントセッションが設定されていません",
      notEnabled:
        "このプラットフォームでは、クラウドエージェントセッションが有効になっていません。運用担当者にエージェントセッションゲートウェイの設定を依頼してください。",
      connectGithub: "GitHub に接続",
    },
    detail: {
      title: "セッション",
      overview: "概要",
      phase: "フェーズ",
      updated: "%{time} に更新",
      unavailable: "このセッションは利用できません。",
      notFoundTitle: "セッションが見つかりません",
      notFoundBody:
        "このセッションはこのワークスペースに存在しないか、アクセス権がありません。",
      failure: "失敗",
      failureReasons: {
        AGENT_SESSION_STARTER_LOST_ACCESS:
          "このターンを開始したユーザーが、このワークスペースでエージェントのターンを開始できなくなったため、停止しました。続けるには、開発者または管理者がメッセージを送信してください。",
      },
      deliveryNote: "変更が完全には反映されていません",
      pullRequest: "プルリクエスト",
      draftPr: "ドラフトのプルリクエスト",
      openPr: "GitHub で開く",
      cancel: "セッションをキャンセル",
      refreshError:
        "更新できませんでした。以前に読み込んだセッションの詳細を表示しています。",
      stale:
        "セッションの詳細は古い可能性があります。下に引っ張って更新してください。",
    },
  },
  auth: {
    loadingTitle: "bex を開いています",
    loadingBody: "安全なセッションを復元しています。",
    signInTitle: "bex にログイン",
    signInBody:
      "システムのブラウザーで続行してください。アプリがパスワードや MFA の応答を目にすることはありません。",
    signInAction: "安全に続行",
    signInError: "ログインが完了しませんでした。もう一度お試しください。",
    signInOffline:
      "ログインが完了しませんでした。接続を確認して、もう一度お試しください。",
    signInUnsaved:
      "このデバイスにログイン情報を保存できなかったため、ログインは終了しました。もう一度お試しください。同じ表示が繰り返される場合は、デバイスを再起動してください。",
    signInExpired:
      "時間がかかりすぎたため、このログインは終了しました。登録したばかりの場合、アカウントはすでに作成されています。そのアカウントでログインしてください。",
    callbackTitle: "ログインを完了しています",
    callbackBody: "セッションを保護して、bex を開いています。",
    expiredTitle: "セッションには接続が必要です",
    expiredBody:
      "bex がオフラインの間に、アクセストークンの有効期限が切れました。安全に更新するため、再接続してください。",
    unansweredTitle: "セッションを更新できませんでした",
    unansweredBody:
      "サーバーでセッションを確認できませんでした。bex は自動的に再試行し、確認できると再び開きます。",
    retry: "もう一度試す",
    signOutUnconfirmed:
      "このデバイスはログアウトしましたが、bex はサーバーに通知できませんでした。再接続すると自動で再試行します。その前にアプリを閉じる場合は、dashboard.bex.co の「設定 → 接続済みのエージェント」で bex mobile を失効させてください。",
    signOut: "ログアウト",
  },
  invite: {
    title: "ワークスペースへの招待",
    organizationTitle: "組織への招待",
    received: {
      title: "あなたへの招待",
      from: "%{inviter} から %{name} に招待されました",
      to: "%{name} への参加に招待されました",
      open: "ワークスペースへ移動",
    },
    loading: "この招待をお使いのデバイスで保護しています。",
    signInBody:
      "この招待を受け取ったメールアドレスを使ってシステムのブラウザーでログインし、ここに戻って確認してください。",
    signIn: "ログインして確認",
    notNow: "今はしない",
    signInError:
      "ログインが完了しませんでした。招待はこのデバイスで保護されたままなので、もう一度お試しいただけます。",
    reading: "この招待を読み込んでいます。",
    readyBody:
      "承諾すると、この 1 回限りのリンクが示すアクセス権が現在の bex アカウントに付与されます。承諾できるのは、招待の送信先メールアドレスだけです。",
    accept: "招待を承諾",
    accepting:
      "この招待を 1 回だけ承諾しています。アプリを開いたままにしてください。",
    retryTitle: "招待が確認できていません",
    retry: "もう一度承諾を試す",
    retryable: {
      transport:
        "bex が結果を確認する前にレスポンスが終了しました。招待は保護されたままです。接続できる状態で、もう一度明示的に試してください。",
      unavailable:
        "bex は一時的に利用できません。招待は保護されたままです。接続できる状態で、もう一度明示的に試してください。",
    },
    acceptedTitle: "招待を承諾しました",
    acceptedBody: "%{name} に参加しました。",
    alreadyMember: "すでに %{name} のメンバーです。",
    refreshFailed:
      "招待は承諾されましたが、ワークスペースの一覧を更新できませんでした。ステータスを開き直すと、再試行されます。",
    openWorkspace: "ステータスを開く",
    failedTitle: "招待を利用できません",
    showWaiting: "保留中の招待を表示",
    empty: "保留中の招待はありません。招待メールのリンクを開いてください。",
    failures: {
      invalid: "この招待リンクは無効か、すでに存在しません。",
      expired:
        "この招待は有効期限が切れています。ワークスペースの管理者に再送信を依頼してください。",
      "already-accepted": "この 1 回限りの招待は、すでに承諾されています。",
      "plan-limit":
        "ワークスペースの現在のプランまたはシートの上限により、この招待を受け付けられません。管理者に解決を依頼し、招待を再送信してもらってください。",
      "email-mismatch":
        "この招待は別のメールアドレスに送信されました。招待を承諾するにはアカウントを切り替えてください。",
      "email-unverified":
        "dashboard.bex.co でアカウントのメールアドレスを確認してから、招待をもう一度開いてください。",
      "guest-limit":
        "ゲストがこの組織で所属できるワークスペースは 1 つだけです。組織の管理者にアクセス権の変更を依頼してください。",
      authorization:
        "現在のアカウントには、この招待を承諾する権限がありません。",
      "subject-changed":
        "ログイン中のアカウントが変更されたため、保存されていた招待は削除されました。目的のアカウントで、元のリンクをもう一度開いてください。",
      failed:
        "bex がこの招待を拒否しました。メンバーシップは付与されていません。",
      storage:
        "このデバイスで招待を保護または削除できませんでした。アプリは承諾を試みません。",
    },
  },
  workspace: {
    current: "ワークスペース",
    choose: "ワークスペースを選択",
    lost: "このアカウントは %{name} にアクセスできなくなりました。",
    switchLabel: "ワークスペースを切り替え。現在のワークスペース: %{name}",
    confirm: "切り替える",
    cancel: "キャンセル",
    offline:
      "オフラインです。キャッシュされたテナントデータなしで、現在のワークスペースを表示しています。",
    loadingBody: "bex のワークスペースのメンバーシップを確認しています。",
    switchingTitle: "ワークスペースを切り替えています",
    switchingBody:
      "次のワークスペースを開く前に、前のワークスペースの情報を消去しています。",
    emptyTitle: "ワークスペースはまだありません",
    emptyBody:
      "bex.co でワークスペースに参加するか作成してから、もう一度お試しください。",
    errorTitle: "ワークスペースを利用できません",
    errorBody:
      "bex がワークスペースを読み込めませんでした。もう一度お試しください。",
    offlineTitle: "ワークスペースには接続が必要です",
    offlineBody:
      "ワークスペースのデータを安全に読み込むため、再接続してください。",
  },
  drawer: {
    openMenu: "メニューを開く",
    openMenuHint: "ワークスペースとアカウントを表示します",
    menuLabel: "ワークスペースとアカウントのメニュー",
    opened: "メニューを開きました",
    closeBackdrop: "メニューを閉じる",
    workspaces: "ワークスペース",
    workspaceRow: "%{name}、%{status}",
    noStatus: "ロールまたはプランなし",
    roles: {
      admin: "管理者",
      developer: "開発者",
      contributor: "コントリビューター",
      viewer: "閲覧者",
      billing: "請求担当",
    },
    plans: {
      hobby: "Hobby",
      pro: "Pro",
      scale: "Scale",
      enterprise: "Enterprise",
      free: "無料",
    },
    signedIn: "ログイン中",
    identityLoading: "アカウントを読み込み中…",
    identityOffline: "オフライン — アカウントの詳細を利用できません",
    identityUnavailable: "アカウントの詳細を利用できません",
    identityRetry: "再試行",
    identityAccessibility: "%{primary} %{secondary} としてログイン中",
    logout: "ログアウト",
    logoutConfirmTitle: "ログアウトしますか？",
    logoutConfirmMessage:
      "ワークスペースを監督するには、もう一度ログインする必要があります。",
  },
  settings: {
    title: "設定",
    open: "設定を開く",
    close: "設定を閉じる",
    colorScheme: "配色",
    themeSystem: "システム",
    themeLight: "ライト",
    themeDark: "ダーク",
    language: "言語",
    version: "バージョン %{version}",
  },
  deepLink: {
    invalidTitle: "無効な bex リンク",
    invalidBody:
      "このリンクには、有効な bex のリソース識別子が含まれていません。",
    serviceTitle: "サービス",
    serviceBody:
      "サービスの監督に関する詳細は、次のマイルストーンで提供されます。",
    sessionTitle: "エージェントセッション",
    sessionBody:
      "セッションの監督に関する詳細は、エージェントの運用とともに提供されます。",
  },
  logs: {
    title: "ライブログ",
    description:
      "最近のログ（%{types}）を確認し、シェルを開かずにライブ出力を追跡できます。",
    open: "ログを確認",
    back: "サービスの情報に戻る",
    searchLabel: "ログを検索",
    searchPlaceholder: "メッセージを検索、または %{example}",
    pause: "一時停止",
    follow: "追跡",
    storeUnavailable: "これらのログフィルターには、永続ログストアが必要です。",
    unavailable:
      "ログを利用できません。接続を確認して、もう一度お試しください。",
    empty: "この範囲にログ行はありません。",
    emptySearch: "この範囲に、この検索に一致するログ行はありません。",
    searchHelp:
      "単語で検索できるのは、ログ行のメッセージだけです。それ以外の部分のフィルター: %{fields}。例: %{example}",
    searchRequests:
      "パスやステータスでリクエストを検索するには、「%{type}」を選択してください。",
    invalidSearch:
      "この検索は無効です。各コロンの後と、スラッシュで囲まれた部分を確認してください。",
    updating: "結果を更新中…",
    skipped: "一時停止中に届いた行が多すぎるため、最新の行のみ表示しています。",
    type: {
      all: "すべて",
      app: "アプリ",
      build: "ビルド",
      predeploy: "プレデプロイ",
      request: "リクエスト",
    },
    phase: {
      idle: "ログの追跡を停止しました",
      catching_up: "最近のログを読み込み中…",
      connecting: "ライブログに接続中…",
      live: "ライブ",
      reconnecting: "ライブログに再接続中…",
      polling: "数秒ごとに更新",
      error: "ログの追跡を利用できません",
    },
  },
  common: {
    back: "戻る",
    cancel: "キャンセル",
    notFoundTitle: "この画面は存在しません",
    crashTitle: "この画面でエラーが発生しました",
    crashBody: "サービスではなく、アプリのエラーです。もう一度お試しください。",
    backToStatus: "ステータスに戻る",
    seeAll: "すべて表示",
    olderNotLoaded: "以前の項目を読み込めませんでした。",
    notEnoughChartData: "データが不足しています",
  },
};
