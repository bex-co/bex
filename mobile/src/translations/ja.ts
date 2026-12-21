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
    body: "このデバイスに保存された、最近の運用アラートです。",
    settings: "プッシュ通知",
    permissionExplanation:
      "bex が通知の許可を求めるのは、「有効にする」をタップしたときのみです。許可は後からシステム設定で変更できます。",
    enable: "有効にする",
    disable: "無効にする",
    recent: "最近（%{count}）",
    markAllRead: "すべて既読にする",
    empty:
      "サービスやデプロイの更新を、このデバイスで受信するとここに表示されます。",
    open: "通知を開く: %{title}",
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
      instance_seconds: "ランタイム",
      egress_bytes: "アウトバウンド帯域幅",
      build_seconds: "ビルド時間",
      storage_gb_seconds: "使用中のデータストアのストレージ",
      storage_capacity_gb_seconds: "データストアのストレージ",
      sandbox_compute_seconds: "エージェントのコンピュート",
    },
    empty: "データは完全で、ゼロ以外の使用量は報告されていません。",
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
    timelineTitle: "デプロイとイベント",
    deploy: "デプロイ",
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
    emptyBody: "このワークスペースには、監視対象のリソースがまだありません。",
    emptyFilter: "このフィルターに一致するリソースがありません。",
    ungrouped: "ワークスペースのリソース",
    latestDeploy: "最新のデプロイ %{id}",
    resourceAccessibility: "%{name}、%{type}、ステータス %{status}",
  },
  service: {
    title: "サービス",
    overview: "現在の状態",
    region: "リージョン",
    replicas: "インスタンス",
    revision: "リビジョン",
    latestDeploy: "最新のデプロイ",
    partialError:
      "サービスの一部の情報を更新できませんでした。表示中のデータは古い可能性があります。",
    loadError: "サービスの情報を読み込めませんでした。",
  },
  cron: {
    title: "Cron 実行履歴",
    description:
      "サーバーから取得した最近の実行とタイミングです。「今すぐ実行」は、現在実行中の実行を置き換えます。",
    runNow: "今すぐ実行",
    cancelCurrent: "現在の実行をキャンセル",
    suspended:
      "このサービスの一時停止中は「今すぐ実行」を利用できません。すでに実行中のものはキャンセルできます。",
    refreshRequired:
      "直前の操作が反映された可能性があります。別の操作を確定する前に、履歴を正常に更新してください。",
    refresh: "実行履歴を更新",
    refreshing: "更新中…",
    loadError: "Cron の実行履歴を読み込めませんでした。",
    empty: "Cron の実行はまだありません。",
    loadMore: "以前の実行を読み込む",
    openLogs: "サービスの一般ログを開く",
    started: "開始: %{time}",
    finished: "終了: %{time}",
    duration: "所要時間: %{duration}",
    notStarted: "未報告",
    status: {
      pending: "保留中",
      running: "実行中",
      successful: "成功",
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
  metrics: {
    title: "メトリクスのスナップショット",
    window: "過去 1 時間 · 30 秒ごとに更新",
    cpu: "CPU",
    memory: "メモリ",
    network: "アウトバウンドネットワーク",
    loading: "%{metric} を読み込み中",
    unavailable: "メトリクスのソースが設定されていません。",
    error: "このメトリクスを読み込めませんでした。",
    partial: "一部のサンプルのみ — 有効な最新の値を表示しています。",
    degraded: "実際より少なく計測されている可能性があります: %{sources}",
    noData: "この期間のサンプルはありません。",
    accessibilitySummary:
      "%{metric}、現在 %{value}、過去 1 時間のサンプル %{points} 件",
  },
  events: {
    unknown: "イベント: %{type}",
    noType: "不明なタイプ",
    branchTransition: "ブランチ %{from} → %{to}",
    countTransition: "インスタンス %{from} → %{to}",
    reason: "理由: %{reason}",
    types: {
      deploy_started: "デプロイ開始",
      deploy_ended: "デプロイ完了",
      build_started: "ビルド開始",
      build_ended: "ビルド完了",
      pre_deploy_started: "プレデプロイ開始",
      pre_deploy_ended: "プレデプロイ完了",
      server_available: "サービスが利用可能になりました",
      server_unavailable: "サービスが利用できなくなりました",
      plan_changed: "プランを変更",
      branch_changed: "ブランチを変更",
      instance_count_changed: "インスタンス数を変更",
      autoscaling_config_changed: "オートスケーリングを変更",
      job_run_started: "ジョブ実行開始",
      job_run_ended: "ジョブ実行完了",
    },
  },
  datastores: {
    overview: "現在の状態",
    postgres: "Postgres",
    keyValue: "Key Value",
    plan: "プラン",
    region: "リージョン",
    id: "リソース ID",
    loadError:
      "このデータストアを更新できませんでした。表示中の状態は古い可能性があります。下に引っ張って、もう一度お試しください。",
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
    state: {
      loading: "確認中",
      empty: "観測データなし",
      current: "最新",
      stale: "古い情報",
      degraded: "一部のみ",
      "source-unavailable": "ソースを利用できません",
      "transport-error": "接続エラー",
    },
    connectionState: {
      loading: "データベースの応答を確認中…",
      empty: "データベースの観測データなし",
      current: "データベースが応答しました",
      stale: "最後の応答は古い情報です",
      degraded: "チェックの一部のみ完了しました",
      "source-unavailable": "データベースのインサイトのソースを利用できません",
      "transport-error": "データベースのチェックがサーバーに到達しませんでした",
    },
  },
  keyValueInsights: {
    title: "Key Value のインサイト",
    refreshing: "Key Value のインサイトを更新中",
    window: "過去 1 時間 · 30 秒ごとに更新",
    connectionHealth: "可用性（プロトコルの ping ではありません）",
    storage: "ストレージの使用量 / 容量",
    memory: "メモリ使用量",
    connections: "接続中のクライアント",
    accessibilitySummary: "%{metric}: %{value}（観測 %{points} 件に基づく）",
    health: {
      available: "利用可能",
      creating: "作成中",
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
    confirm: "確認",
    cancel: "キャンセル",
    pending: "送信中…",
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
        "サーバーは操作を受け付けましたが、この API では再起動が完了したかどうかを確認できません。引き続き現在の状態を確認してください。",
      authorizationDenied:
        "この操作を実行する権限がありません。成功したものとは見なされていません。",
      conflict:
        "リソースの状態が変更されたため、操作は送信されませんでした。更新して、もう一度確認してください。",
      timeoutUnknown:
        "レスポンスがタイムアウトしました。操作が反映された可能性があります。別の確認を作成する前に、サーバーの状態を更新してください。",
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
      noActiveDeploy: "現在、キャンセルできる実行中のデプロイはありません。",
      noActiveRun: "現在、キャンセルできる実行中の実行はありません。",
      noEligibleRollbackTarget:
        "ロールバック先にできる以前のデプロイはありません。",
      billingBlocked:
        "この操作を実行する前に、請求の対応が必要です。ダッシュボードで解決してください。",
      notSuspended:
        "このリソースはすでに実行中のため、再開するものはありません。",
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
      noRunningInstance:
        "このサービスにはまだ実行中のインスタンスがありません。現在のデプロイが公開されるまでお待ちください。",
      noSuccessfulBuild:
        "まだ成功したビルドが検出されていません。最初のデプロイが公開されるまでお待ちください。",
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
      noRepos: "接続されているリポジトリがありません。",
      setupTitle: "デスクトップでセットアップを完了してください",
      needGithub:
        "プルリクエストを作成するには、デスクトップで GitHub を接続してください。",
      needModelKey:
        "セッションを実行するには、ワークスペースの管理者が、Web ダッシュボードのワークスペースの設定 → エージェントでモデルプロバイダーのキーを追加する必要があります。",
      needDesktop: "セッションを読み込めませんでした。もう一度お試しください。",
      connectGithub: "GitHub に接続",
    },
    detail: {
      overview: "概要",
      phase: "フェーズ",
      updated: "%{time} に更新",
      unavailable: "このセッションは利用できません。",
      notFound: "セッションが見つかりません。",
      failure: "失敗",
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
    signInError:
      "ログインが完了しませんでした。接続を確認して、もう一度お試しください。",
    callbackTitle: "ログインを完了しています",
    callbackBody: "セッションを保護して、bex を開いています。",
    expiredTitle: "セッションには接続が必要です",
    expiredBody:
      "bex がオフラインの間に、アクセストークンの有効期限が切れました。安全に更新するため、再接続してください。",
    retry: "もう一度試す",
    signOut: "ログアウト",
  },
  invite: {
    title: "ワークスペースへの招待",
    loading: "この招待をお使いのデバイスで保護しています。",
    signInBody:
      "システムのブラウザーでログインしてから、ここに戻って招待を確認してください。このリンクは、メールアドレスに関係なく、選択したアカウントを参加させることができます。",
    signIn: "ログインして確認",
    signInError:
      "ログインが完了しませんでした。招待はこのデバイスで保護されたままなので、もう一度お試しいただけます。",
    readyBody:
      "承諾すると、現在の bex アカウントに、この 1 回限りのリンクで指定されたワークスペースへのアクセス権が付与されます。この直接の承諾では、招待されたメールアドレスは確認されません。",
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
    acceptedBody: "%{workspace} に参加しました。",
    refreshFailed:
      "招待は承諾されましたが、ワークスペースの一覧を更新できませんでした。ステータスを開き直すと、再試行されます。",
    openWorkspace: "ステータスを開く",
    failedTitle: "招待を利用できません",
    empty: "このルートには、保留中の招待が含まれていません。",
    failures: {
      invalid: "この招待リンクは無効か、すでに存在しません。",
      expired:
        "この招待は有効期限が切れています。ワークスペースの管理者に再送信を依頼してください。",
      "already-accepted": "この 1 回限りの招待は、すでに承諾されています。",
      "plan-limit":
        "ワークスペースの現在のプランまたはシートの上限により、この招待を受け付けられません。管理者に解決を依頼し、招待を再送信してもらってください。",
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
    switchLabel: "ワークスペースを切り替え。現在のワークスペース: %{name}",
    confirm: "切り替える",
    cancel: "キャンセル",
    offline:
      "オフラインです。キャッシュされたテナントデータなしで、現在のワークスペースを表示しています。",
    loadingTitle: "ワークスペースを開いています",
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
      "最近のアプリ、ビルド、プレデプロイ、リクエストのログを確認し、シェルを開かずにライブ出力を追跡できます。",
    open: "ログを確認",
    back: "サービスの情報に戻る",
    searchLabel: "ログを検索",
    searchPlaceholder: "ログメッセージを検索",
    pause: "一時停止",
    follow: "追跡",
    historyOnly:
      "履歴のみ — これらのフィルターはライブの追跡には適用できません。",
    storeUnavailable: "これらのログフィルターには、永続ログストアが必要です。",
    unavailable:
      "ログを利用できません。接続を確認して、もう一度お試しください。",
    empty: "この範囲にログ行はありません。",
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
      history_only: "履歴のみ",
      error: "ログの追跡を利用できません",
    },
  },
  common: {
    back: "戻る",
    cancel: "キャンセル",
    notFoundTitle: "この画面は存在しません",
    backToStatus: "ステータスに戻る",
    seeAll: "すべて表示",
    notEnoughChartData: "データが不足しています",
  },
};
