const ja: Record<string, string> = {
  "sandboxGroupPages.navSandboxes": "サンドボックス",
  "sandboxGroupPages.navSnapshots": "スナップショット",
  "sandboxGroupPages.navImages": "イメージ",
  "sandboxGroupPages.navSettings": "設定",
  "sandboxGroupPages.navCredentials": "認証情報",
  "sandboxGroupPages.credentialsTitle": "認証情報ブローカー",
  "sandboxGroupPages.statusCreating": "作成中",
  "sandboxGroupPages.statusRunning": "実行中",
  "sandboxGroupPages.statusResuming": "再開中",
  "sandboxGroupPages.statusSuspending": "一時停止処理中",
  "sandboxGroupPages.statusSuspended": "一時停止中",
  "sandboxGroupPages.statusErrored": "エラー",
  "sandboxGroupPages.statusTerminated": "終了済み",
  "sandboxGroupPages.rangeLabel": "期間",
  "sandboxGroupPages.rangeHour": "過去 1 時間",
  "sandboxGroupPages.rangeDay": "過去 24 時間",
  "sandboxGroupPages.rangeWeek": "過去 7 日間",
  "sandboxGroupPages.rangeMonth": "過去 30 日間",
  "sandboxGroupPages.rangeAll": "全期間",
  "sandboxGroupPages.searchSandboxes":
    "名前、サンドボックス ID、ステータスで検索",
  "sandboxGroupPages.searchSnapshots": "スナップショットを検索",
  "sandboxGroupPages.searchImages": "イメージを検索",
  "sandboxGroupPages.pauseLive": "ライブ更新を一時停止",
  "sandboxGroupPages.resumeLive": "ライブ更新を再開",
  "sandboxGroupPages.showHideColumns": "列の表示/非表示",
  "sandboxGroupPages.summaryTotal": "合計",
  "sandboxGroupPages.summaryErrored": "エラー",
  "sandboxGroupPages.summaryErroredTip":
    "期間内にエラーで終了したサンドボックスの割合です。",
  "sandboxGroupPages.summaryRunning": "実行中",
  "sandboxGroupPages.summaryRunningTip":
    "期間にかかわらず、現在作成中、実行中、再開中、または一時停止処理中のサンドボックスです。これらは同時実行数の上限に含まれます。",
  "sandboxGroupPages.loadRunsError":
    "サンドボックスの実行記録を読み込めませんでした",
  "sandboxGroupPages.runsChartLabel":
    "終了したサンドボックスの実行: 成功 {succeeded} 件、エラー {errored} 件",
  "sandboxGroupPages.runsSucceeded": "成功",
  "sandboxGroupPages.runsErrored": "エラー",
  "sandboxGroupPages.selectedCount_other": "{count} 個のサンドボックスを選択中",
  "sandboxGroupPages.suspendSelected": "一時停止",
  "sandboxGroupPages.suspendTitle_other":
    "{count} 個のサンドボックスを一時停止",
  "sandboxGroupPages.suspendDescriptionNamed":
    "{name} を一時停止しますか？実行中のコマンドとシェルは切断されます。各サンドボックスのファイルは保持され、実行中のコマンドは終了します。次回の接続時にサンドボックスが再開されます。",
  "sandboxGroupPages.suspendDescription_other":
    "{count} 個のサンドボックスを一時停止しますか？実行中のコマンドとシェルは切断されます。各サンドボックスのファイルは保持され、実行中のコマンドは終了します。次回の接続時にサンドボックスが再開されます。",
  "sandboxGroupPages.suspendRequested_other":
    "{count} 個のサンドボックスの一時停止をリクエストしました。",
  "sandboxGroupPages.suspendFailed_other":
    "{count} 個のサンドボックスを一時停止できませんでした。{reason}",
  "sandboxGroupPages.suspendErrorFallback":
    "サンドボックスを一時停止できませんでした。しばらくしてからもう一度お試しください。",
  "sandboxGroupPages.sandboxNameWithId": "{name}（{id}）",
  "sandboxGroupPages.terminateSelected": "終了",
  "sandboxGroupPages.terminateTitle_other":
    "{count} 個のサンドボックスを終了しますか？",
  "sandboxGroupPages.terminateDescription_other":
    "{count} 個のサンドボックスが停止し、スナップショットに含まれていない内容はすべて失われます。",
  "sandboxGroupPages.terminateConfirm": "終了",
  "sandboxGroupPages.terminateFailed_other":
    "{count} 個のサンドボックスを終了できませんでした。もう一度お試しください。",
  "sandboxGroupPages.terminateStarted_other":
    "{count} 個のサンドボックスを終了しています",
  "sandboxGroupPages.suspendSandbox": "サンドボックスを一時停止",
  "sandboxGroupPages.terminateSandbox": "サンドボックスを終了",
  "sandboxGroupPages.sandboxActions": "サンドボックスの操作",
  "sandboxGroupPages.loadSandboxError": "サンドボックスを読み込めませんでした",
  "sandboxGroupPages.loadSandboxesError":
    "サンドボックスを読み込めませんでした",
  "sandboxGroupPages.noMatchingSandboxes": "一致するサンドボックスはありません",
  "sandboxGroupPages.noMatchingSandboxesHelp":
    "別のキーワードで検索するか、期間を広げてください。",
  "sandboxGroupPages.clearFilters": "フィルターをクリア",
  "sandboxGroupPages.firstSandboxTitle": "最初のサンドボックスを作成",
  "sandboxGroupPages.firstSandboxDescription":
    "CLI からサンドボックスを起動するか、TypeScript または Python の SDK でプログラムからサンドボックスを作成するようにコードを設定してください。",
  "sandboxGroupPages.starterCli": "CLI",
  "sandboxGroupPages.starterSdk": "SDK",
  "sandboxGroupPages.starterInstallCli": "最新の CLI をインストールまたは更新",
  "sandboxGroupPages.starterHomebrew": "Homebrew",
  "sandboxGroupPages.starterDirect": "直接ダウンロード",
  "sandboxGroupPages.starterLogin": "ログインしてこのワークスペースを使用",
  "sandboxGroupPages.starterCreateSandbox":
    "デフォルト設定でサンドボックスを作成",
  "sandboxGroupPages.starterApiKey": "API キーを設定",
  "sandboxGroupPages.starterApiKeyHelp":
    "コードを実行するターミナルでこのコマンドを実行してください。SDK は RENDER_API_KEY 環境変数からキーを読み取ります。プレースホルダーを bex の API キーに置き換えてください。",
  "sandboxGroupPages.starterInstallSdk":
    "プロジェクトを準備して SDK をインストール",
  "sandboxGroupPages.starterPythonNeeds":
    "Python 3.10 以降が必要です。-U を付けると古い SDK がアップグレードされます。1.4.0 以前はサンドボックスに対応していません。",
  "sandboxGroupPages.starterNodeNeeds":
    "Node.js 18 以降が必要です。@latest を付けると、インストール済みの古い SDK もアップグレードされます。",
  "sandboxGroupPages.starterFirstSandboxFile": "最初のサンドボックスを初期化",
  "sandboxGroupPages.starterRun": "コードをローカルで実行",
  "sandboxGroupPages.starterTypeScript": "TypeScript",
  "sandboxGroupPages.starterPython": "Python",
  "sandboxGroupPages.colSandbox": "サンドボックス",
  "sandboxGroupPages.colStatus": "ステータス",
  "sandboxGroupPages.colCreated": "作成日時",
  "sandboxGroupPages.colDuration": "実行時間",
  "sandboxGroupPages.colPlan": "プラン",
  "sandboxGroupPages.colSource": "起動元",
  "sandboxGroupPages.colActions": "操作",
  "sandboxGroupPages.selectAll": "このページのすべてのサンドボックスを選択",
  "sandboxGroupPages.selectSandbox": "{name} を選択",
  "sandboxGroupPages.baseImage": "ベースイメージ",
  "sandboxGroupPages.importedImage": "インポートしたイメージ",
  "sandboxGroupPages.previousPage": "前へ",
  "sandboxGroupPages.nextPage": "次へ",
  "sandboxGroupPages.switchedToRunning":
    "選択していたサンドボックスが停止したため、実行中のサンドボックスに切り替えました。",
  "sandboxGroupPages.copied": "コピーしました",
  "sandboxGroupPages.copyError": "コピーできませんでした",
  "sandboxGroupPages.copySandboxId": "サンドボックス ID をコピー",
  "sandboxGroupPages.copySnapshotId": "スナップショット ID をコピー",
  "sandboxGroupPages.tabEvents": "イベント",
  "sandboxGroupPages.tabDetails": "詳細",
  "sandboxGroupPages.tabLogs": "ログ",
  "sandboxGroupPages.tabShell": "シェル",
  "sandboxGroupPages.shellConnecting": "接続しています…",
  "sandboxGroupPages.shellConnected": "接続済み",
  "sandboxGroupPages.shellExited": "シェルが終了しました。",
  "sandboxGroupPages.shellDisconnected": "シェルの接続が切れました。",
  "sandboxGroupPages.shellCouldNotStart": "シェルを開始できませんでした。",
  "sandboxGroupPages.shellCouldNotStartRetry":
    "シェルを開始できませんでした。しばらくしてからもう一度お試しください。",
  "sandboxGroupPages.shellStartNew": "新しいシェルを開始",
  "sandboxGroupPages.shellEndRevoked":
    "このサンドボックスへのアクセスが終了しました。",
  "sandboxGroupPages.shellEndStopped":
    "サンドボックスが停止しました。新しいシェルを開始すると再開します。",
  "sandboxGroupPages.shellEndTimeout":
    "シェルが制限時間に達しました。作業を続けるには新しいシェルを開始してください。",
  "sandboxGroupPages.shellEndUnverified":
    "アクセスを再確認できなかったため、シェルを閉じました。もう一度試すには新しいシェルを開始してください。",
  "sandboxGroupPages.shellEndIdle":
    "{duration} 操作がなかったため、サンドボックスを一時停止できるよう閉じました。",
  "sandboxGroupPages.shellLimited": "シェルへのアクセスは制限されています",
  "sandboxGroupPages.shellProtected": "保護された環境",
  "sandboxGroupPages.shellForbidden":
    "このサンドボックスでシェルを開く権限がありません。",
  "sandboxGroupPages.shellSuspended": "このサンドボックスは一時停止中です",
  "sandboxGroupPages.shellResumeAndOpen": "再開してシェルを開く",
  "sandboxGroupPages.shellUnavailable":
    "このプラットフォームではブラウザーのシェルが有効になっていません。代わりに SSH で接続してください。",
  "sandboxGroupPages.shellStillResuming":
    "サンドボックスはまだ再開中です。しばらくしてからもう一度お試しください。",
  "sandboxGroupPages.shellGroupLimit":
    "このグループは実行中のサンドボックスの上限 {limit} 個に達しています。1 つ停止してから、もう一度お試しください。",
  "sandboxGroupPages.shellGroupLimitNoCount":
    "このグループは実行中のサンドボックスの上限に達しています。1 つ停止してから、もう一度お試しください。",
  "sandboxGroupPages.shellSandboxEnded":
    "サンドボックスは終了しているため、シェルを開始できません。",
  "sandboxGroupPages.shellNotAvailable":
    "このサンドボックスで使えるシェルはありません。終了している可能性があります。",
  "sandboxGroupPages.viewInLogs": "ログで表示",
  "sandboxGroupPages.eventFullCommand": "完全なコマンド",
  "sandboxGroupPages.eventPath": "パス",
  "sandboxGroupPages.copyFullCommand": "完全なコマンドをコピー",
  "sandboxGroupPages.copyPath": "パスをコピー",
  "sandboxGroupPages.eventExitCode": "終了コード",
  "sandboxGroupPages.eventExecutionId": "実行 ID",
  "sandboxGroupPages.copyExecutionId": "実行 ID をコピー",
  "sandboxGroupPages.showMore": "さらに表示",
  "sandboxGroupPages.showLess": "表示を減らす",
  "sandboxGroupPages.logsEmptyTitle": "表示するログはありません",
  "sandboxGroupPages.logsEmptyBody":
    "選択した期間にログは見つかりませんでした。",
  "sandboxGroupPages.logsLoading": "ログを読み込み中…",
  "sandboxGroupPages.logsRangeLabel": "期間",
  "sandboxGroupPages.tabVersions": "バージョン",
  "sandboxGroupPages.sandboxGoneTitle": "サンドボックスが見つかりません",
  "sandboxGroupPages.sandboxGoneDescription":
    "{id} は、このグループで表示できるサンドボックスではありません。",
  "sandboxGroupPages.loadingEvents": "イベントを読み込み中",
  "sandboxGroupPages.loadEventsError":
    "イベントを読み込めませんでした。しばらくしてからもう一度お試しください。",
  "sandboxGroupPages.noEvents": "イベントはまだありません。",
  "sandboxGroupPages.loadingEarlierEvents": "以前のイベントを読み込み中",
  "sandboxGroupPages.eventCreated": "作成",
  "sandboxGroupPages.eventReady": "準備完了",
  "sandboxGroupPages.eventSuspending": "一時停止処理中",
  "sandboxGroupPages.eventSuspended": "一時停止",
  "sandboxGroupPages.eventResuming": "再開中",
  "sandboxGroupPages.eventTerminated": "終了",
  "sandboxGroupPages.eventErrored": "エラー",
  "sandboxGroupPages.eventFileTransfer": "ファイル転送（{operation}）",
  "sandboxGroupPages.eventSource": "ソース",
  "sandboxGroupPages.eventApiKey": "API キー",
  "sandboxGroupPages.eventSnapshotId": "スナップショット ID",
  "sandboxGroupPages.eventResumed": "再開済み",
  "sandboxGroupPages.eventRan": "実行",
  "sandboxGroupPages.eventSnapshot": "スナップショット",
  "sandboxGroupPages.viewSnapshot": "スナップショットを表示",
  "sandboxGroupPages.sourceSdk": "SDK",
  "sandboxGroupPages.sourceCli": "CLI",
  "sandboxGroupPages.sourceApi": "API",
  "sandboxGroupPages.sourceDashboard": "ダッシュボード",
  "sandboxGroupPages.triggerIdleTimeout": "アイドルタイムアウト",
  "sandboxGroupPages.triggerSystem": "bex",
  "sandboxGroupPages.triggerConnection": "新しいコマンドまたはファイル転送",
  "sandboxGroupPages.triggerManual": "手動",
  "sandboxGroupPages.triggerGroupSuspended":
    "サンドボックスグループが一時停止されました",
  "sandboxGroupPages.triggerWorkspaceSuspended":
    "ワークスペースが一時停止されました",
  "sandboxGroupPages.sourceSsh": "SSH",
  "sandboxGroupPages.eventBy": "実行者",
  "sandboxGroupPages.eventVia": "{source} 経由",
  "sandboxGroupPages.eventRanFor": "稼働時間",
  "sandboxGroupPages.eventTime": "時刻",
  "sandboxGroupPages.eventFailedAttempts": "失敗した試行",
  "sandboxGroupPages.eventResumeFailed": "再開に失敗",
  "sandboxGroupPages.eventFailedToStart": "起動に失敗",
  "sandboxGroupPages.eventLabelTerminated": "{label} · 終了",
  "sandboxGroupPages.suspendCauseIdleTimeout":
    "設定されたアイドルタイムアウトに達しました ({timeout})",
  "sandboxGroupPages.suspendCauseIdleTimeoutBare":
    "設定されたアイドルタイムアウトに達しました",
  "sandboxGroupPages.suspendCauseSystem": "bex により一時停止されました",
  "sandboxGroupPages.suspendCauseWhoVia": "{who} ({source} 経由)",
  "sandboxGroupPages.suspendCauseRequestedBy": "{who} によるリクエスト",
  "sandboxGroupPages.suspendCauseRequestedVia": "{source} 経由でリクエスト",
  "sandboxGroupPages.suspendCauseUnavailable": "詳細を取得できません",
  "sandboxGroupPages.suspendCauseNone": "原因は記録されていません",
  "sandboxGroupPages.loading": "読み込み中",
  "sandboxGroupPages.loadSnapshotsError":
    "スナップショットを読み込めませんでした",
  "sandboxGroupPages.detailSandboxId": "サンドボックス ID",
  "sandboxGroupPages.detailGroup": "グループ",
  "sandboxGroupPages.detailPlan": "プラン",
  "sandboxGroupPages.planSize": "{plan}（CPU {cpus} コア、メモリ {memory} GB）",
  "sandboxGroupPages.detailCreated": "作成日時",
  "sandboxGroupPages.detailEnded": "終了日時",
  "sandboxGroupPages.detailCost": "コスト",
  "sandboxGroupPages.detailDuration": "実行時間",
  "sandboxGroupPages.detailTimeout": "タイムアウト",
  "sandboxGroupPages.detailIdleTimeout": "アイドルタイムアウト",
  "sandboxGroupPages.off": "オフ",
  "sandboxGroupPages.detailNetwork": "ネットワーク",
  "sandboxGroupPages.networkAllowAll": "すべて許可",
  "sandboxGroupPages.networkDenyAll": "すべて拒否",
  "sandboxGroupPages.networkAllowList": "許可リスト",
  "sandboxGroupPages.detailSource": "起動元",
  "sandboxGroupPages.goToSnapshot": "スナップショットへ移動",
  "sandboxGroupPages.goToImage": "イメージへ移動",
  "sandboxGroupPages.detailTrigger": "トリガー",
  "sandboxGroupPages.detailUser": "ユーザー",
  "sandboxGroupPages.detailError": "エラー",
  "sandboxGroupPages.errorUnknown":
    "bex はこのサンドボックスでエラーが発生した原因を特定できませんでした。もう一度お試しいただくか、サンドボックス ID を添えて{support}ください。",
  "sandboxGroupPages.snapshotCapturing": "取得中",
  "sandboxGroupPages.snapshotAvailable": "利用可能",
  "sandboxGroupPages.snapshotFailed": "失敗",
  "sandboxGroupPages.snapshotFailureInternal":
    "内部エラーにより取得が停止しました。",
  "sandboxGroupPages.snapshotFailureTimeout":
    "この取得はタイムアウトしました。",
  "sandboxGroupPages.snapshotFailureSourceTerminated":
    "取得が完了する前に、元のサンドボックスが終了しました。",
  "sandboxGroupPages.snapshotFailureSourceErrored":
    "取得が完了する前に、元のサンドボックスでエラーが発生しました。",
  "sandboxGroupPages.snapshotFailedHelp":
    "再試行するには新しいスナップショットを作成してください。このスナップショットから新しいサンドボックスは起動できません。",
  "sandboxGroupPages.viewInTimeline": "タイムラインで表示",
  "sandboxGroupPages.noMatchingSnapshots":
    "一致するスナップショットはありません",
  "sandboxGroupPages.firstSnapshotTitle": "最初のスナップショットを作成",
  "sandboxGroupPages.firstSnapshotDescription":
    "スナップショットを取得して、サンドボックスのファイルを保存します。すべてを設定し直すことなく、同じ時点から新しいサンドボックスを起動できます。",
  "sandboxGroupPages.firstSnapshotNeedsRunning":
    "スナップショットを作成するには、実行中のサンドボックスが必要です。",
  "sandboxGroupPages.starterSnapshotSandbox":
    "実行中のサンドボックスのスナップショットを取得",
  "sandboxGroupPages.starterStartFromSnapshot":
    "スナップショットからサンドボックスを作成",
  "sandboxGroupPages.starterSnapshotCode": "コードを設定",
  "sandboxGroupPages.colSnapshot": "スナップショット",
  "sandboxGroupPages.colSourceSandbox": "元のサンドボックス",
  "sandboxGroupPages.colSize": "サイズ",
  "sandboxGroupPages.colCaptured": "取得日時",
  "sandboxGroupPages.colExpires": "有効期限",
  "sandboxGroupPages.never": "なし",
  "sandboxGroupPages.snapshotGoneTitle": "スナップショットが見つかりません",
  "sandboxGroupPages.snapshotGoneDescription":
    "{id} は、このワークスペースで表示できるスナップショットではありません。削除されたか、有効期限が切れた可能性があります。",
  "sandboxGroupPages.detailType": "タイプ",
  "sandboxGroupPages.kindFilesystem": "ファイルシステム",
  "sandboxGroupPages.kindRuntime": "ランタイム",
  "sandboxGroupPages.detailResourceConstraint": "リソース制約",
  "sandboxGroupPages.detailLifecycle": "ライフサイクル",
  "sandboxGroupPages.lifecycleKept": "削除するまで保持",
  "sandboxGroupPages.lifecycleAfterUse": "最後の使用から {days} 日後に期限切れ",
  "sandboxGroupPages.noSandboxesFromSnapshot":
    "このスナップショットから起動したサンドボックスはありません。",
  "sandboxGroupPages.restoreTitle":
    "このスナップショットからサンドボックスを起動",
  "sandboxGroupPages.deleteSnapshot": "スナップショットを削除",
  "sandboxGroupPages.deleteSnapshotTitle": "スナップショットを削除しますか？",
  "sandboxGroupPages.deleteSnapshotDescription":
    "{name} を完全に削除します。新しいサンドボックスはこのスナップショットから起動できなくなります。すでにこのスナップショットから起動したサンドボックスは引き続き実行されます。",
  "sandboxGroupPages.deleteSnapshotError":
    "スナップショットを削除できませんでした。もう一度お試しください。",
  "sandboxGroupPages.snapshotDeleted": "スナップショット {name} を削除しました",
  "sandboxGroupPages.imageQueued": "待機中",
  "sandboxGroupPages.imageImporting": "インポート中",
  "sandboxGroupPages.imageAvailable": "利用可能",
  "sandboxGroupPages.imageUnavailable": "利用不可",
  "sandboxGroupPages.imageFailed": "失敗",
  "sandboxGroupPages.imageLatest": "最新",
  "sandboxGroupPages.imageImportingHelp":
    "このバージョンが完了するまで、サンドボックスは利用可能な最新バージョンから起動します。",
  "sandboxGroupPages.imageFailureTimeout":
    "インポートに時間がかかりすぎました。",
  "sandboxGroupPages.imageFailureRetries":
    "何度か再試行しましたが、インポートに失敗しました。",
  "sandboxGroupPages.imageFailureCredentials":
    "bex はイメージをプルできませんでした。レジストリ認証情報を確認してください。",
  "sandboxGroupPages.imageFailureNotFound":
    "bex はイメージを見つけられませんでした。イメージ名とタグを確認してください。",
  "sandboxGroupPages.imageFailurePull":
    "bex はイメージをプルできませんでした。",
  "sandboxGroupPages.imageFailurePlatform":
    "このイメージは {platform} 用です。サンドボックスは linux/amd64 にのみ対応しています。",
  "sandboxGroupPages.imageFailureMissing":
    "このイメージには、サンドボックスの起動に必要な {what} がありません。slim や Alpine のバリアントなど、シェルを含むイメージを使用してください。",
  "sandboxGroupPages.imageFailureConvert":
    "bex はイメージを変換できませんでした。もう一度インポートしてください。",
  "sandboxGroupPages.imageFailureLayers":
    "bex はイメージのレイヤーを読み取れませんでした。",
  "sandboxGroupPages.imageFailureStart": "インポートを開始できませんでした。",
  "sandboxGroupPages.imageFailureStopped":
    "インポートは完了する前に停止しました。",
  "sandboxGroupPages.loadImagesError": "イメージを読み込めませんでした",
  "sandboxGroupPages.noMatchingImages": "一致するイメージはありません",
  "sandboxGroupPages.firstImageTitle": "最初のイメージをインポート",
  "sandboxGroupPages.firstImageDescription":
    "レジストリからイメージをインポートすると、そのイメージからサンドボックスを起動できます。CLI または SDK でイメージをインポートしてから、サンドボックスを起動してください。",
  "sandboxGroupPages.starterImportImage": "イメージをインポート（linux/amd64）",
  "sandboxGroupPages.starterStartFromImage": "イメージからサンドボックスを作成",
  "sandboxGroupPages.starterImportCode": "イメージをインポート",
  "sandboxGroupPages.colImage": "イメージ",
  "sandboxGroupPages.colSourceImage": "ソース",
  "sandboxGroupPages.colLatestAvailable": "利用可能な最新版",
  "sandboxGroupPages.colUpdated": "更新日時",
  "sandboxGroupPages.imageGoneTitle": "イメージが見つかりません",
  "sandboxGroupPages.imageGoneDescription":
    "このグループに {name} という名前のイメージはありません。",
  "sandboxGroupPages.detailLatestAvailable": "利用可能な最新バージョン",
  "sandboxGroupPages.detailImageSource": "ソース",
  "sandboxGroupPages.detailImage": "イメージ",
  "sandboxGroupPages.detailDigest": "ダイジェスト",
  "sandboxGroupPages.detailVersionId": "バージョン ID",
  "sandboxGroupPages.noSandboxesFromImage":
    "このイメージから起動したサンドボックスはありません。",
  "sandboxGroupPages.general": "一般",
  "sandboxGroupPages.makeDefault": "デフォルトにする",
  "sandboxGroupPages.madeDefault":
    "{name} がデフォルトのサンドボックスグループになりました",
  "sandboxGroupPages.makeDefaultError":
    "{name} をデフォルトのサンドボックスグループにできませんでした。もう一度お試しください。",
  "sandboxGroupPages.nameHelp": "サンドボックスグループの一意の名前です。",
  "sandboxGroupPages.namePlaceholder": "example-agent-sandboxes",
  "sandboxGroupPages.nameEdit": "名前を編集",
  "sandboxGroupPages.nameRequired": "必須",
  "sandboxGroupPages.nameSaved": "名前を保存しました",
  "sandboxGroupPages.renameError":
    "サンドボックスグループの名前を変更できませんでした。もう一度お試しください。",
  "sandboxGroupPages.limitHelp":
    "このグループで同時に実行できるサンドボックスの最大数です。",
  "sandboxGroupPages.customImages": "カスタムイメージ",
  "sandboxGroupPages.brokeredCredentials": "アウトバウンド認証情報",
  "sandboxGroupPages.deleteRow": "{label}: {n}",
  "sandboxGroupPages.deleteCountActiveSuspended":
    "アクティブ {active} 件、一時停止 {suspended} 件",
  "sandboxGroupPages.deleteCountActive": "アクティブ {active} 件",
  "sandboxGroupPages.deleteCountAvailable": "利用可能 {n} 件",
  "sandboxGroupPages.deleteCountImages": "イメージ {n} 件",
  "sandboxGroupPages.deleteCountCredentials": "認証情報 {n} 件",
  "sandboxGroupPages.deleteGroup": "サンドボックスグループを削除",
  "sandboxGroupPages.deleteGroupHelp":
    "このグループを、サンドボックス、スナップショット、イメージ、認証情報とともに削除します。",
  "sandboxGroupPages.deleteGroupDefault":
    "ワークスペースのデフォルトグループは削除できません。先に別のグループをデフォルトにしてください。",
  "sandboxGroupPages.deleteGroupTitle":
    "サンドボックスグループを削除しますか？",
  "sandboxGroupPages.deleteGroupDescription":
    "サンドボックスグループ {name} は、実行履歴、ログ、設定とともに完全に削除されます:",
  "sandboxGroupPages.deleteGroupStops":
    "SDK、CLI、API でこのグループを使用しているものはすべて動作しなくなります。",
  "sandboxGroupPages.groupDeleted":
    "サンドボックスグループ {name} を削除しました",
  "sandboxGroupPages.deleteGroupError":
    "サンドボックスグループを削除できませんでした。もう一度お試しください。",
  "sandboxGroupPages.linkLoadError":
    "リンクを開けませんでした。しばらくしてからもう一度お試しください。",
  "sandboxGroupPages.backToGroups": "サンドボックスグループへ移動",
  "sandboxGroupPages.imageActions": "イメージの操作",
  "sandboxGroupPages.versionActions": "バージョンの操作",
  "sandboxGroupPages.createFromLatestVersion":
    "最新バージョンからサンドボックスを作成",
  "sandboxGroupPages.createFromThisVersion":
    "このバージョンからサンドボックスを作成",
  "sandboxGroupPages.createFromVersionTitle":
    "このバージョンからサンドボックスを作成",
  "sandboxGroupPages.createFromImageTitle":
    "このイメージからサンドボックスを作成",
  "sandboxGroupPages.starterCreateFromVersion":
    "このバージョンからサンドボックスを作成",
  "sandboxGroupPages.starterCreateFromImage":
    "このイメージからサンドボックスを作成",
  "sandboxGroupPages.starterSetUpCode": "コードを設定",
  "sandboxGroupPages.starterFromVersionCode":
    "このバージョンからサンドボックスを起動するスターターコードです。",
  "sandboxGroupPages.starterFromImageCode":
    "このイメージからサンドボックスを起動するスターターコードです。",
  "sandboxGroupPages.backToImage": "{name} に戻る",
  "sandboxGroupPages.copyDigest": "ダイジェストをコピー",
  "sandboxGroupPages.detailStarted": "開始日時",
  "sandboxGroupPages.detailFinished": "完了日時",
  "sandboxGroupPages.imageVersionInternalError":
    "内部エラーによりこのインポートが停止しました。",
  "sandboxGroupPages.imageVersionFailed": "このインポートは失敗しました。",
};

export default ja;
