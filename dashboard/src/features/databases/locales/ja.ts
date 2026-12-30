const jaDatabases: Record<string, string> = {
  "databases.resourceType": "データベース",
  "databases.headerType": "PostgreSQL",
  "databases.statusAvailable": "利用可能",
  "databases.statusCreating": "作成中",
  "databases.statusRecovering": "リカバリ中",
  "databases.statusRecoveryFailed": "リカバリ失敗",
  "databases.statusRestarting": "再起動中",
  "databases.statusUpgrading": "アップグレード中",
  "databases.statusUnavailable": "利用不可",
  "databases.statusSuspended": "一時停止中",
  "databases.statusUnknown": "不明",
  "databases.actionsMenu": "{name} の操作",
  "databases.deleteConfirmTitle": "{name} を削除しますか？",
  "databases.deleteConfirmBody":
    "この操作は元に戻せません。この Postgres インスタンスを削除してもよろしいですか？",
  "databases.deleteConfirmPrompt":
    "確認のため、下に {phrase} と入力してください。",
  "databases.deleteCancel": "キャンセル",
  "databases.deleteConfirm": "データベースを削除",
  "databases.deleteSuccess": "{name} を削除しています…",
  "databases.deleteError":
    "{name} を削除できませんでした。もう一度お試しください。",
  "databases.createTitle": "新規 Postgres",
  "databases.createDescription":
    "マネージド PostgreSQL インスタンスをプロビジョニングします。",
  "databases.fieldName": "名前",
  "databases.fieldNamePlaceholder": "my-database",
  "databases.fieldDatabaseName": "データベース",
  "databases.fieldDatabaseNamePlaceholder": "orders_data",
  "databases.fieldDatabaseUser": "ユーザー",
  "databases.fieldDatabaseUserPlaceholder": "orders_owner",
  "databases.fieldPhysicalNameReserved":
    "「{name}」は PostgreSQL の予約語です。別の名前を選んでください。",
  "databases.fieldRoleReservedForDatadog":
    "「{name}」は Datadog モニタリング用に予約されています。別の名前を選んでください。",
  "databases.fieldRoleReservedByPlatform":
    "「{name}」はプラットフォームの予約語です。別の名前を選んでください。",
  "databases.fieldPhysicalNameError":
    "小文字の英字、数字、アンダースコアを合わせて 63 文字以内で、英字またはアンダースコアで始まる名前を使用してください。",
  "databases.fieldPlan": "コンピュートプラン",
  "databases.fieldVersion": "PostgreSQL バージョン",
  "databases.fieldDisk": "ストレージ",
  "databases.fieldDiskFixed":
    "このプランには {size} GB の固定ディスクが含まれます。ストレージを指定するには、より大きなプランを選んでください。",
  "databases.fieldDiskError": "{min} 〜 {max} GB の整数を入力してください。",
  "databases.fieldPublic": "パブリックアクセス",
  "databases.fieldPublicHint":
    "ネットワークで制限するまで、任意の IP アドレスからの有効な認証情報による接続を受け付けます。",
  "databases.fieldPublicHintOff":
    "外部からの接続はブロックされます。プライベートネットワーク上のサービスは引き続き接続できます。",
  "databases.monthlyTotalTitle": "月額合計",
  "databases.monthlyTotalDescription":
    "データベースは秒単位で按分して請求されます。",
  "databases.monthlyTotalCompute": "コンピュート",
  "databases.monthlyTotalStorageInstances": "{size} GB（x{instances}）",
  "databases.createStorageFigure": "{size} GB ストレージ",
  "databases.fieldHighAvailability": "高可用性",
  "databases.fieldHighAvailabilityHint":
    "プライマリに障害が発生した場合に引き継ぐスタンバイを別のノードで実行します。スタンバイはプライマリと同様に課金されます。",
  "databases.fieldHighAvailabilityPlanUnsupported":
    "{name} は高可用性に対応していません。1 CPU 以上のプランを選択してください。",
  "databases.fieldDiskAutoscalingPlanUnsupported":
    "{name} はディスクのオートスケーリングに対応していません。有料プランを選択してください。",
  "databases.createCancel": "キャンセル",
  "databases.createSubmit": "データベースを作成",
  "databases.createSuccess": "{name} を作成しています…",
  "databases.createError":
    "{name} を作成できませんでした。もう一度お試しください。",
  "databases.capLimitTitle": "Postgres の上限に達しました",
  "databases.capLimitUpgrade": "プランをアップグレード",
  "databases.metaTitle": "一般",
  "databases.statusReasonClusterFailed":
    "データベースクラスターが設定を受け付けなかったため、最新の変更を適用できませんでした。",
  "databases.statusReasonClusterReadFailed":
    "データベースクラスターの状態を読み取れませんでした。",
  "databases.statusReasonNetworkPolicyFailed":
    "データベースのネットワークポリシーを適用できませんでした。",
  "databases.statusReasonDiskAutoscalingFailed":
    "ディスクのオートスケーリングを適用できませんでした。",
  "databases.statusReasonExportFailed":
    "データベースのエクスポートを開始できませんでした。",
  "databases.statusReasonPoolerFailed":
    "コネクションプーラーをプロビジョニングできませんでした。",
  "databases.statusReasonExtensionsFailed":
    "データベースのマネージド拡張機能をインストールできなかったため、まだ利用できません。",
  "databases.statusReasonPostUpgradeBackupFailed":
    "バージョンアップグレード後のバックアップを取得できませんでした。",
  "databases.statusReasonMajorVersionUpgradeFailed":
    "メジャーバージョンのアップグレードに失敗しました。データベースは現在のバージョンのままです。",
  "databases.statusReasonStorageShrinkRejected":
    "Postgres のストレージは増やすことしかできません。ディスクを割り当て済みの {size} GB より小さくすることはできません。",
  "databases.statusReasonRecoveryUnavailable":
    "バックアップストアが設定されていないため、データベースを復元できません。",
  "databases.statusReasonRecoveryFailed":
    "ソースデータベースのバックアップを復元できなかったため、このデータベースは利用可能になりませんでした。削除して、新しいリカバリを開始してください。",
  "databases.statusReasonBackupStoreUnavailable":
    "データベースのバックアップストレージをセットアップできませんでした。",
  "databases.statusReasonScheduledBackupFailed":
    "毎日のバックアップをスケジュールできませんでした。",
  "databases.statusReasonScheduledBackupCleanupFailed":
    "毎日のバックアップのスケジュールを削除できませんでした。",
  "databases.metaStatus": "ステータス",
  "databases.metaPlan": "コンピュートプラン",
  "databases.metaVersion": "バージョン",
  "databases.versionLabel": "PostgreSQL {version}",
  "databases.versionUpgradeDowntime":
    "アップグレード中は、データベースとすべてのレプリカが一時的に利用できなくなります。",
  "databases.versionUpgradeConfirm": "PostgreSQL {version} にアップグレード",
  "databases.versionUpgradeAccepted":
    "PostgreSQL {version} へのアップグレードを開始しています",
  "databases.versionUpgradeError":
    "PostgreSQL のアップグレードを開始できませんでした。もう一度お試しください。",
  "databases.versionUpgradeDowntimeDetail":
    "通常は 1 時間以内に完了します。アップグレードが終わるまで、データベースとレプリカは利用できません。",
  "databases.versionUpgradeHeading": "Postgres バージョンのアップグレード",
  "databases.versionUpgradeCurrent": "現在のバージョン: PostgreSQL {version}",
  "databases.versionUpgradeLatest":
    "このデータベースは、サポートされている最新バージョンの PostgreSQL で動作しています。",
  "databases.versionUpgradeStepsTitle": "アップグレードの手順",
  "databases.versionUpgradeStepsDocs":
    "アップグレードの詳細は{docs}をご覧ください。",
  "databases.versionUpgradeDocsLink": "ドキュメント",
  "databases.versionUpgradeChangesTitle":
    "アップグレードでは、データベースに次の取り消せない変更が加えられます:",
  "databases.versionUpgradeChangePitr":
    "ポイントインタイムリカバリはアップグレード時点から始まり直します。アップグレードより前の時点にはデータベースを復旧できません。",
  "databases.versionUpgradeChangeExtensions":
    "インストール済みの拡張機能は ALTER EXTENSION UPDATE で更新されます。",
  "databases.versionUpgradeChangeNoDowngrade":
    "データベースを PostgreSQL {version} に戻すことはできません。",
  "databases.versionUpgradeBlockedTitle":
    "拡張機能がアップグレードをブロックしています",
  "databases.versionUpgradeBlockedBody":
    "これらの拡張機能が有効なデータベースはアップグレードできません。先に削除してください (DROP EXTENSION):",
  "databases.versionUpgradeStepsLabel": "アップグレードの手順",
  "databases.versionUpgradeCloneStep":
    "このデータベースのクローンをアップグレードする (推奨)",
  "databases.versionUpgradeCloneBody":
    "使い捨てのコピーでテストアップグレードを行い、正常に完了することを確認します。",
  "databases.versionUpgradeCloneBilling":
    "クローンは、同じスペックの他のデータベースと同じように課金されます。テストが終わったら必ずクローンを削除してください。",
  "databases.versionUpgradeCloneAction": "このデータベースをクローン",
  "databases.versionUpgradeClonePitr":
    "ポイントインタイムリカバリの準備ができると、データベースをクローンできます。",
  "databases.versionUpgradeCloneCreated":
    "クローンのデータベースを作成しました: {name}",
  "databases.versionUpgradeCloneView": "Postgres のクローンを表示",
  "databases.versionUpgradeCloneError":
    "クローンを作成できませんでした。もう一度お試しください。",
  "databases.versionUpgradeThisStep": "このデータベースをアップグレードする",
  "databases.versionUpgradeRunning": "アップグレード中...",
  "databases.versionUpgradeNotReady":
    "データベースが利用可能になり、ポイントインタイムリカバリが初期化されると、アップグレードできるようになります。",
  "databases.versionUpgradeReleaseNotes": "リリースノートを読む",
  "databases.versionUpgradeStatusLabel": "アップグレードのステータスとログ",
  "databases.versionUpgradeStateInProgress": "進行中",
  "databases.versionUpgradeStateSucceeded": "成功",
  "databases.versionUpgradeStateFailed": "失敗",
  "databases.versionUpgradeLogsEmpty":
    "検索条件に一致するログがここに表示されます。",
  "databases.versionUpgradeLogsEmptyRunning":
    "検索条件に一致するログがここに表示されます。アップグレード開始後、ログが表示されるまで数分かかる場合があります。",
  "databases.versionUpgradeLastAttempt": "前回のアップグレード",
  "databases.versionUpgradeSucceededTitle": "アップグレードが完了しました",
  "databases.versionUpgradeSucceededBody":
    "データベースを Postgres {version} に更新しました。",
  "databases.versionUpgradeFailedTitle": "アップグレードに失敗しました",
  "databases.versionUpgradeFailedBannerTitle": "アップグレードに失敗しました。",
  "databases.versionUpgradeFailedBody":
    "データベースは現在のバージョンのまま動作しています。アップグレードのログを確認して問題を解決してから、もう一度お試しください。",
  "databases.versionUpgradeDismiss": "エラーを閉じる",
  "databases.versionUpgradeDismissError":
    "エラーを閉じられませんでした。もう一度お試しください。",
  "databases.versionUpgradeAvailableTitle":
    "PostgreSQL {version} を利用できます。",
  "databases.versionUpgradeAvailableBody":
    "アップグレードすると、パフォーマンスが向上し、機能も追加されます。",
  "databases.versionUpgradeViewOptions": "アップグレードのオプションを表示",
  "databases.versionUpgradeAvailableDismiss": "閉じる",
  "databases.versionUpgradeLink": "バージョンをアップグレード",
  "databases.versionUpgradeViewLink": "アップグレードを表示",
  "databases.versionUpgradeReviewLink": "バージョンの詳細を確認",
  "databases.versionUpgradeCloneOf":
    "このデータベースは {name} のクローンです。",
  "databases.versionUpgradeCloneOfBody":
    "クローンは、同じスペックの他のデータベースと同じように課金されます。テストが終わったら必ずこのクローンを削除してください。",
  "databases.versionUpgradeDeleteClone": "このクローンを削除",
  "databases.versionUpgradeGoToOriginal": "元のデータベースに移動",
  "databases.metaDatabaseName": "データベース",
  "databases.metaDatabaseUser": "ユーザー",
  "databases.metaStorage": "ストレージ",
  "databases.diskAutoscalingLabel": "ディスクのオートスケーリング",
  "databases.diskAutoscalingSize": "現在 {current} GB · 最大 {cap} GB",
  "databases.diskAutoscalingHint":
    "使用率が 90% に達すると、ストレージが 50% 拡張されます（5 GB 単位で切り上げ）。増加は元に戻せず、6 時間に 1 回までです。",
  "databases.diskAutoscalingCurrentSize": "現在 {current} GB",
  "databases.diskAutoscalingPlanUnsupported":
    "このプランはディスクのオートスケーリングに対応していません。既存の設定はオフにできます。",
  "databases.diskAutoscalingEnabled":
    "ディスクのオートスケーリングを有効にしました。",
  "databases.diskAutoscalingDisabled":
    "ディスクのオートスケーリングを無効にしました。",
  "databases.diskAutoscalingError":
    "ディスクのオートスケーリングを更新できませんでした。もう一度お試しください。",
  "databases.metaHighAvailability": "高可用性",
  "databases.metaPublic": "パブリックアクセス",
  "databases.metaExternalHost": "外部ホスト",
  "databases.metaCreated": "作成日時",
  "databases.metaExpires": "有効期限",
  "databases.expirySoon":
    "この無料データベースは {expiresAt} に期限切れとなり、その後は提供が停止されます。",
  "databases.expiryExpired":
    "この無料データベースは期限切れとなり、一時停止されています。データベースとそのデータは {deleteAt} に削除されます。",
  "databases.expiryUpgrade": "有料プランにアップグレード",
  "databases.expiryHintSoon": "まもなく期限切れ",
  "databases.expiryHintExpired": "期限切れ",
  "databases.statusReasonFreeExpired":
    "この無料データベースは期限切れです。有料プランにアップグレードすると復元されます。",
  "databases.statusReasonStorageFull":
    "このデータベースはストレージの上限を超えたため、データの損失を防ぐために一時停止されました。再開してから 30 分以内にストレージを増やしてください。そうしないと、再び一時停止されます。",
  "databases.statusReasonStorageFullUnavailable":
    "このデータベースはストレージが不足しているため起動できません。ストレージを増やしてください。そうしないと、データの損失を防ぐために一時停止されます。",
  "databases.yes": "はい",
  "databases.no": "いいえ",
  "databases.connTitle": "接続",
  "databases.connDescription":
    "接続文字列とデータベースのパスワードです。ご自身で操作したときにのみ表示され、自動的に表示されることはありません。",
  "databases.connReveal": "接続情報を表示",
  "databases.connHide": "接続情報を非表示",
  "databases.connLogicalReplicationTitle": "論理レプリケーション",
  "databases.connLogicalReplicationBody":
    "デフォルトでは無効です。Pro 以上のワークスペースでは、ストレージが 10 GB 以上のデータベースが、bex の内外のサブスクライバーに変更を公開できます。有効にするには、このデータベースの ID、サブスクライバーが接続に使う認証情報、読み取るスキーマ、すべてのテーブルを公開するかどうかを添えて{support}ください。その後、このデータベースのユーザーとして CREATE PUBLICATION … FOR TABLE でパブリケーションを作成し、サブスクライバーはプール URL ではなく外部 URL に接続してください。 bex の内外にある別のデータベースをサブスクライブすることもできます。同じ方法で、サブスクリプションを作成する認証情報を添えて依頼し、テーブルを作成してから CREATE SUBSCRIPTION を実行してください（サブスクライバーには PostgreSQL 16 以降が必要です。古いデータベースは先にアップグレードしてください）。",
  "databases.logicalReplicationRequestSubject":
    "{id} のロジカルレプリケーションを有効にする",
  "databases.logicalReplicationRequestBody":
    "このデータベースでロジカルレプリケーションを有効にしてください。\n\nデータベース ID: {id}\nパブリッシャー、サブスクライバー、または両方:\nサブスクライバーが接続に使うロール（またはサブスクリプションを作成するロール）:\nサブスクライバーが読み取るスキーマ:\nすべてのテーブルを公開しますか？（はい／いいえ。いいえの場合は対象のテーブル）:\n",
  "databases.connPassword": "パスワード",
  "databases.connShowPassword": "パスワードを表示",
  "databases.connHidePassword": "パスワードを非表示",
  "databases.connInternal": "内部接続文字列",
  "databases.connExternal": "外部接続文字列",
  "databases.connReplicaInternal": "内部接続文字列(リードレプリカ {name})",
  "databases.connReplicaExternal": "外部接続文字列(リードレプリカ {name})",
  "databases.connPsql": "psql コマンド",
  "databases.connCaLabel": "サーバー CA 証明書",
  "databases.connCaDownload": "CA 証明書をダウンロード",
  "databases.connCaHelp":
    "外部接続では、このデータベースの証明書をプライベートなサーバー CA で検証します（sslmode=verify-full は引き続き必須です）。{file} をダウンロードし、保存したファイルをクライアントに指定してください。psql コマンドまたは外部接続文字列の先頭に次を付けます。",
  "databases.connCaSnippet":
    "ダウンロードした CA を指す環境変数プレフィックスの例",
  "databases.connCertPendingTitle": "公的に信頼される証明書を発行中です",
  "databases.connCertPendingBody":
    "公的に信頼される証明書を発行中です（通常は数分かかります）。それまでは、下の CA または sslmode=require を使って接続してください。発行が完了すると、Render と同様に外部 URL では CA が不要になります。非表示にしてからもう一度表示すると更新されます。",
  "databases.connCertFailedTitle":
    "公的に信頼される証明書がまだ発行されていません",
  "databases.connCertFailedBody":
    "このデータベースの公的に信頼される証明書の発行に失敗しました。bex は自動的に再試行します。その間も CA を使った接続は可能です。下の CA または sslmode=require を使って接続してください。",
  "databases.connErrorTitle": "接続情報を読み込めませんでした",
  "databases.connErrorBody":
    "データベースのプロビジョニング中か、認証情報を表示する権限がない可能性があります。",
  "databases.copied": "クリップボードにコピーしました",
  "databases.copyError": "クリップボードにコピーできませんでした",
  "databases.loading": "読み込み中…",
  "databases.dangerDelete": "データベースを削除",
  "databases.dangerRestart": "データベースを再起動",
  "databases.dangerSuspend": "データベースを一時停止",
  "databases.dangerResume": "データベースを再開",
  "databases.actionSuspend": "一時停止",
  "databases.actionResume": "再開",
  "databases.actionRestart": "再起動",
  "databases.suspendConfirmBody":
    "このデータベースを一時停止してもよろしいですか？",
  "databases.suspendConfirmDetail":
    "{name} を一時停止することを確認してください。コンピュートが停止し、データベースに接続できなくなりますが、データは保持されます。いつでも再開して元に戻せます。",
  "databases.suspendConfirmReplicas_other":
    "この操作により、関連するリードレプリカも一時停止されます。",
  "databases.restartConfirmTitle": "{name} を再起動しますか？",
  "databases.restartConfirmBody":
    "プライマリを再起動します。復帰するまで、接続が一時的に切断されます。",
  "databases.toastSuspendSuccess": "{name} を一時停止しています…",
  "databases.toastResumeSuccess": "{name} を再開しています…",
  "databases.toastRestartSuccess": "{name} を再起動しています…",
  "databases.toastLifecycleError":
    "{name} の操作を完了できませんでした。もう一度お試しください。",
  "databases.recoveryDescription":
    "ポイントインタイムリカバリとバックアップです。復元では常に新しいデータベースが作成され、このデータベースが変更されることはありません。",
  "databases.recoveryDisabled":
    "このプランではバックアップが有効になっていないため、リカバリは利用できません。ポイントインタイムリカバリを有効にするには、バックアップ付きのプランにアップグレードしてください。",
  "databases.recoveryStoreUnavailable":
    "このデータベースのバックアップストレージを設定できなかったため、バックアップは利用できません。現在リカバリは利用できません。",
  "databases.recoveryUnavailable":
    "リカバリ情報を読み取れませんでした。もう一度お試しください。",
  "databases.recoveryEarliest": "最も古い復元ポイント",
  "databases.recoveryWindowRange":
    "この時点から 10 分前までの任意の時刻に復元できます。",
  "databases.recoveryWindowNotEstablished": "まだ確立されていません",
  "databases.recoveryRestore": "新しいインスタンスに復元",
  "databases.recoveryRestoreUnavailable":
    "最初のリカバリポイントが確立されると、復元が利用可能になります。",
  "databases.recoveryCreateExport": "エクスポートを作成",
  "databases.recoveryBackups": "バックアップ",
  "databases.recoveryNoBackups": "バックアップはまだありません。",
  "databases.recoveryBackupStatusPending": "保留中",
  "databases.recoveryBackupStatusRunning": "実行中",
  "databases.recoveryBackupStatusCompleted": "完了",
  "databases.recoveryBackupStatusFailed": "失敗",
  "databases.recoveryExportScope":
    "エクスポートに含まれるのはデータベース {database} のみです。このインスタンスで作成した他のデータベースは含まれません。",
  "databases.recoveryExports": "エクスポート",
  "databases.recoveryNoExports": "エクスポートはまだありません。",
  "databases.recoveryDownloadExport": "ダウンロード",
  "databases.recoveryDownloadUnavailable":
    "このエクスポートはダウンロードできなくなりました。",
  "databases.recoveryDownloadError":
    "ダウンロードリンクを取得できませんでした。もう一度お試しください。",
  "databases.recoveryExportInProgress": "エクスポートはすでに実行中です。",
  "databases.recoveryExportSuspended":
    "このデータベースは一時停止中です。エクスポートを作成するには再開してください。",
  "databases.recoveryExportNotAvailable":
    "エクスポートを作成するには、データベースが利用可能である必要があります。",
  "databases.recoveryExportTooLarge":
    "使用中のディスク容量が 1TB を超えるデータベースではエクスポートが無効になっています。",
  "databases.recoveryExportPreparing": "エクスポートはまだ準備中です。",
  "databases.recoveryExportExpired":
    "このエクスポートは期限切れとなり、成果物は削除されました。",
  "databases.recoveryExportUnavailable":
    "このエクスポートはダウンロードできません。",
  "databases.recoveryExportFailure": "エクスポートに失敗しました: {reason}",
  "databases.recoveryExportStatusCreated": "作成済み",
  "databases.recoveryExportStatusRunning": "実行中",
  "databases.recoveryExportStatusAvailable": "利用可能",
  "databases.recoveryExportStatusFailed": "失敗",
  "databases.recoveryExportStatusExpiring": "まもなく期限切れ",
  "databases.recoveryExportStatusExpired": "期限切れ",
  "databases.recoveryRestoreTitle": "新しいデータベースに復元",
  "databases.recoveryRestoreBody":
    "このデータベースのバックアップから復元した新しいデータベースをプロビジョニングします。復元元は変更されません。",
  "databases.recoveryRestoreName": "新しいデータベース名",
  "databases.recoveryRestoreTime": "時点（任意）",
  "databases.recoveryRestoreTimeHint":
    "空欄にすると、利用可能な最新の時点に復元します。",
  "databases.recoveryRestoreTimeZone":
    "時刻はお使いのローカルタイムゾーン（{zone}）で表示されます。",
  "databases.recoveryRestoreTimeOutOfWindow":
    "最も古い復元ポイントから 10 分前までの間の時刻を選択してください。",
  "databases.recoveryRetentionWindow_other":
    "{plan} プランでは過去 {count} 日間の任意の時点に復元できます。",
  "databases.recoveryRetentionUpgrade_other":
    "{plan} プランでは {count} 日間です。",
  "databases.recoveryRestoreConfirm": "復元を開始",
  "databases.recoveryCopySettings": "既存の設定をコピーしますか？",
  "databases.recoveryCopySettingsYes": "はい",
  "databases.recoveryCopySettingsYesHint":
    "新しいデータベースはこのデータベースのプランと環境を使用します。",
  "databases.recoveryCopySettingsNo": "いいえ",
  "databases.recoveryCopySettingsNoHint":
    "新しいデータベースのプランと環境を選択します。",
  "databases.recoveryAllowListCopied":
    "IP 許可リストは常にこのデータベースからコピーされます。",
  "databases.recoveryCustomize": "復元をカスタマイズ",
  "databases.recoveryCustomizeBody":
    "新しいデータベースのプランと環境を選択してください。このデータベースより下位のプランは選択できません。",
  "databases.recoveryCustomizePlan": "プラン",
  "databases.recoveryCustomizeEnvironmentPick": "環境を選択",
  "databases.recoveryCustomizeProjectPick": "プロジェクトを選択",
  "databases.recoveryCustomizeBack": "戻る",
  "databases.recoveryCustomizeSourceUnavailable":
    "このデータベースの設定を読み込めませんでした。",
  "databases.recoveryExportStarted": "エクスポートを開始しました。",
  "databases.recoveryExportError":
    "エクスポートを開始できませんでした。もう一度お試しください。",
  "databases.recoveryRestoreStarted": "{name} に復元しています…",
  "databases.recoveryRestoreError":
    "復元できませんでした。もう一度お試しください。",
  "databases.credentialsTitle": "認証情報のローテーション",
  "databases.credentialsDescription":
    "新しい{credentials}を作成し、準備ができたら古いものを削除します。",
  "databases.credentialsDescriptionLink": "デフォルトの認証情報",
  "databases.credentialsUnusableTitle": "認証情報",
  "databases.credentialsUntilReady":
    "データベースの準備ができるまで利用できません",
  "databases.credentialsUnread":
    "申し訳ありませんが、これらの認証情報を読み込めませんでした。ページを更新してもう一度お試しください。",
  "databases.networkingTitle": "ネットワーク",
  "databases.accessAllowListHint":
    "CIDR ルールを保存すると、一致する送信元 IP からの外部アクセスが有効になります。空のリストを保存すると外部接続がブロックされます。内部アクセスは変更されません。ルールは MCP サーバー経由のクエリにも適用され、拒否されたクエリの応答には追加すべきアドレスが示されます。",
  "databases.accessAllowListInternalOnly":
    "外部接続は無効です。アクセスを有効にするには、IP ルールを 1 つ以上保存してください。",
  "databases.accessAllowListEmpty":
    "IP ルールはありません。空のリストを保存すると、外部接続がブロックされます。",
  "databases.accessAllowListAdd": "追加",
  "databases.accessAllowListDescription": "説明（任意）",
  "databases.accessAllowListCIDR": "新しい CIDR ブロック",
  "databases.accessAllowListCIDRRule": "ルール {number} の CIDR ブロック",
  "databases.accessAllowListDescriptionLabel": "新しいルールの説明",
  "databases.accessAllowListDescriptionRule": "ルール {number} の説明",
  "databases.accessAllowListRemove": "{cidr} を削除",
  "databases.accessAllowListMoveUp": "{cidr} を上へ移動",
  "databases.accessAllowListMoveDown": "{cidr} を下へ移動",
  "databases.accessAllowListInvalid":
    "重複しない有効な IPv4 または IPv6 の CIDR ブロックを入力してください。",
  "databases.accessAllowListSave": "許可リストを保存",
  "databases.accessAllowListSaved": "許可リストを更新しました。",
  "databases.accessAllowListError":
    "許可リストを保存できませんでした。もう一度お試しください。",
  "databases.accessCredentialDefault": "デフォルト",
  "databases.accessCredentialAdd": "新しいデフォルトの認証情報",
  "databases.accessCredentialName": "ユーザー名",
  "databases.accessCredentialNamePlaceholder":
    "指定しない場合はランダムに生成されます",
  "databases.accessCredentialNameTooLong":
    "ユーザー名は {max} 文字以内にしてください。",
  "databases.accessCredentialNameInvalid":
    "小文字の英字、数字、アンダースコアのみを使用し、英字またはアンダースコアで始めてください。",
  "databases.accessCredentialNameTaken": "このユーザー名はすでに存在します。",
  "databases.accessCredentialCreateTitle": "新しいデフォルトの認証情報",
  "databases.accessCredentialCreateWarning":
    "このデータベースの接続文字列を参照している Blueprint 管理のサービスは、その Blueprint の次回の同期後に新しいデフォルトの認証情報を使うようになります。",
  "databases.accessCredentialCreateBody":
    "認証情報には {example} のような一意のユーザー名を付けてください。これは任意です。",
  "databases.accessCredentialCreateConfirm": "認証情報を作成",
  "databases.accessCredentialDelete": "{name} を削除",
  "databases.accessCredentialDeleteBody": "この認証情報は{deleted}。",
  "databases.accessCredentialDeleteBodyDeleted": "完全に削除されます",
  "databases.accessCredentialDeleteImpact":
    "この認証情報を使用しているサービスは、データベースに接続できなくなり、中断が発生する可能性があります。",
  "databases.credentialOpenConnections": "接続数",
  "databases.credentialCreated": "作成日時",
  "databases.credentialPasswordDefault":
    "このパスワードは「{section}」セクションで確認できます。",
  "databases.credentialPasswordOther": "このパスワードは表示できません。",
  "databases.accessCredentialError":
    "この認証情報を作成できませんでした。ページを更新してもう一度お試しください。",
  "databases.accessCredentialDeleted": "{name} の失効をリクエストしました。",
  "databases.accessCredentialDeleteError":
    "認証情報 {name} を削除できませんでした。ページを更新してもう一度お試しください。",
  "databases.connPooledInternal": "内部プール接続",
  "databases.poolerPlanUnsupported":
    "このプランはコネクションプーリングに対応していません。プーラーを有効にする前に、対応しているプランを選択してください。",
  "databases.connPooledExternal": "外部プール接続",
  "databases.connPooledReplicaInternal":
    "内部プール接続(リードレプリカ {name})",
  "databases.connPooledReplicaExternal":
    "外部プール接続(リードレプリカ {name})",
  "databases.connPoolerStarting":
    "コネクションプーリングを起動しています。PgBouncer の準備ができたら、接続情報をもう一度表示するとプール接続文字列を取得できます。",
  "databases.poolerToggleLabel": "コネクションプール",
  "databases.poolerHint":
    "インスタンスと並べてコネクションプール（PgBouncer）を実行します。プール接続文字列は「接続」にあります。",
  "databases.poolerEnableBody":
    "直接接続には影響しません。既存のクライアントは、プール接続文字列に切り替えるまで直接接続を使い続けます。PgBouncer の準備ができると、プール接続文字列が「接続」に表示されます。",
  "databases.poolerDisableBody":
    "直接接続には影響しません。プール接続文字列は使用できなくなるため、それを使っているクライアントは事前に直接接続文字列に切り替えてください。",
  "databases.poolerEnableConfirm": "コネクションプールを有効にする",
  "databases.poolerDisableConfirm": "コネクションプールを無効にする",
  "databases.poolerEnableSuccess":
    "{name} のコネクションプーリングを有効にしています。",
  "databases.poolerDisableSuccess":
    "{name} のコネクションプーリングを無効にしています。",
  "databases.poolerEnableError":
    "{name} のコネクションプーリングを有効にできませんでした。",
  "databases.poolerDisableError":
    "{name} のコネクションプーリングを無効にできませんでした。",
  "databases.haTitle": "高可用性",
  "databases.haDescription":
    "自動フェイルオーバー付きのレプリケーションクラスターです。有効にすると、プライマリが 30 秒間利用できない場合にスタンバイが引き継ぎます。",
  "databases.haStatus": "ステータス",
  "databases.haEnabled": "有効",
  "databases.haDisabled": "無効",
  "databases.haFailover": "フェイルオーバーを実行",
  "databases.haFailoverConfirmTitle":
    "{name} でフェイルオーバーを実行しますか？",
  "databases.haFailoverConfirmBody":
    "スタンバイをプライマリに昇格します。切り替え中は接続が一時的に切断されます。プライマリが正常な状態でのフェイルオーバーでデータが失われることはほとんどありませんが、フェイルオーバー直前の数秒間にプライマリに加えられた変更は失われる可能性があります。",
  "databases.haFailoverCancel": "キャンセル",
  "databases.haFailoverConfirm": "フェイルオーバーを実行",
  "databases.haFailoverSuccess": "{name} でフェイルオーバーを実行しました。",
  "databases.haFailoverError":
    "{name} でフェイルオーバーを実行できませんでした。もう一度お試しください。",
  "databases.haReadReplicas": "リードレプリカ",
  "databases.haReadReplicasEmpty": "名前付きのリードレプリカはありません。",
  "databases.haReplicaInternal": "内部",
  "databases.haReplicaExternal": "外部",
  "databases.haAddReplica": "リードレプリカを追加",
  "databases.haAddReplicaTitle": "リードレプリカを追加",
  "databases.haAddReplicaBody":
    "リードレプリカは、プライマリからストリーミングされる別個の課金対象インスタンスで、独自のアドレスで読み取り専用クエリを処理します。",
  "databases.haReplicaNameLabel": "名前",
  "databases.haReplicaNameHint":
    "小文字の英字、数字、ハイフンを使用し、{max} 文字以内で入力してください。レプリカのホスト名の一部になります。",
  "databases.haReplicaNameInvalid":
    "小文字の英字、数字、ハイフンを 1〜{max} 文字で入力し、先頭と末尾は英字または数字にしてください。",
  "databases.haReplicaNameDuplicate":
    "このデータベースには、{name} という名前のリードレプリカがすでにあります。",
  "databases.haAddReplicaSubmit": "レプリカを追加",
  "databases.haAddReplicaSuccess": "リードレプリカ {name} を作成しています。",
  "databases.haAddReplicaError":
    "リードレプリカ {name} を追加できませんでした。",
  "databases.haRemoveReplica": "削除",
  "databases.haRemoveReplicaTitle": "リードレプリカ {name} を削除しますか？",
  "databases.haRemoveReplicaBody":
    "インスタンスが削除され、接続文字列は使用できなくなります。プライマリには影響しません。",
  "databases.haRemoveReplicaConfirm": "レプリカを削除",
  "databases.haRemoveReplicaSuccess":
    "リードレプリカ {name} を削除しています。",
  "databases.haRemoveReplicaError":
    "リードレプリカ {name} を削除できませんでした。",
  "databases.haReplicaPlanUnsupported":
    "このデータベースのプランでは、リードレプリカを利用できません。",
  "databases.haReplicaLimitReached":
    "このデータベースのリードレプリカ数は上限の {max} 個に達しています。",
  "databases.haReplicaStorageTooSmall":
    "リードレプリカには {min} GB 以上のストレージが必要です。このデータベースは {current} GB です。",
  "databases.haNotEnabled":
    "このデータベースでは高可用性が有効になっていません。",
  "databases.haPlanUnsupported":
    "高可用性には 1 CPU 以上のプランが必要です。このデータベースのプランでは利用できません。",
  "databases.haToggleLabel": "高可用性",
  "databases.haStarting":
    "別のノードでスタンバイを起動しています。準備ができるとフェイルオーバーを利用できます。",
  "databases.haStopping":
    "高可用性をオフにしています。スタンバイを削除しています。",
  "databases.haEnableTitle": "{name} の高可用性を有効にしますか？",
  "databases.haEnableBody":
    "HA を有効にするにはデータベースの再起動が必要です。データベースは一時的に利用できなくなります（通常は 5 分未満）。その後、スタンバイがプライマリと同じデータセンターの別のノードで稼働します。コンピュートプランとストレージはプライマリと同じで、プライマリが 30 秒間利用できない場合に自動的に引き継ぎます。スタンバイはプライマリと同様に課金されます。",
  "databases.haEnablePrice": "スタンバイにより {price} が追加されます。",
  "databases.haEnableConfirm": "HA を有効にする",
  "databases.haDisableTitle": "{name} の高可用性を無効にしますか？",
  "databases.haDisableBody":
    "スタンバイが削除されます。プライマリに障害が発生した場合、復旧するまでデータベースは利用できません。",
  "databases.haDisableConfirm": "高可用性を無効にする",
  "databases.haEnableSuccess": "{name} の高可用性を有効にしています。",
  "databases.haDisableSuccess": "{name} の高可用性を無効にしています。",
  "databases.haEnableError": "{name} の高可用性を有効にできませんでした。",
  "databases.haDisableError": "{name} の高可用性を無効にできませんでした。",
  "databases.planPickerHAUnsupported":
    "{name} は高可用性に対応していません（1 CPU 以上が必要です）。先に高可用性を無効にしてください。",
  "databases.planPickerStorageUnsupported":
    "{name} で使用できるストレージは最大 {max} GB です。このデータベースは {current} GB で、縮小できません。十分なストレージのあるプランを選択してください。",
  "databases.planPickerReplicasUnsupported":
    "{name} のリードレプリカ数の上限は {max} 個です。このデータベースには {current} 個あります。",
  "databases.planPickerAutoscalingUnsupported":
    "{name} はディスクのオートスケーリングに対応していません。先にディスクのオートスケーリングをオフにしてください。",
  "databases.planPickerPoolerUnsupported":
    "{name} はコネクションプーリングに対応していません。先にプーラーを無効にしてください。",
  "databases.planTitle": "コンピュートプラン",
  "databases.planDescription":
    "コンピュートプランを変更します。スタンバイのないデータベースは、適用のために再起動され、1〜2 分間利用できなくなります。データは保持されます。",
  "databases.planPickerSave": "保存",
  "databases.planPickerCancel": "キャンセル",
  "databases.reviewComputeLead":
    "コンピュートとストレージの選択内容を確認してください。",
  "databases.reviewStorageLead": "ストレージの選択内容を確認してください。",
  "databases.reviewEditHighAvailability": "高可用性を編集",
  "databases.reviewReplicaCount_other": "{count} 個のレプリカ",
  "databases.reviewStorageInstances_other":
    "{size} GB（{count} インスタンス分）",
  "databases.reviewUnavailableSeconds":
    "更新中、データベースは数秒間利用できなくなります。",
  "databases.reviewUnavailableMinutes":
    "更新中、データベースは数分間利用できなくなります。",
  "databases.reviewUnavailableReplicasSeconds":
    "更新中、データベースとそのレプリカは数秒間利用できなくなります。",
  "databases.reviewUnavailableReplicasMinutes":
    "更新中、データベースとそのレプリカは数分間利用できなくなります。",
  "databases.reviewUpdateCompute": "コンピュートを更新",
  "databases.reviewUpdateStorage": "ストレージを更新",
  "databases.planPickerSuccess": "プランを {name} に更新しています…",
  "databases.planPickerError":
    "プランを更新できませんでした。もう一度お試しください。",
  "databases.storageTitle": "ストレージ",
  "databases.storageSize": "{size} GB",
  "databases.storageFixed":
    "無料データベースのストレージは固定です。ストレージを追加するには、有料プランにアップグレードしてください。",
  "databases.storageAlmostFull":
    "データベースの空き容量がほとんどありません。データベースの読み書きでエラーが発生したり、自動バックアップが実行できなくなったりする可能性があります。データベースの空き領域を確保するか、{action}ことを検討してください。",
  "databases.storageAlmostFullIncrease": "ストレージを増やす",
  "databases.storageAlmostFullUpgrade":
    "ストレージの大きいコンピュートプランにアップグレードする",
  "databases.storageAlmostFullSupport":
    "{support}のうえ、カスタムのコンピュートプランを作成する",
  "databases.storageFullUpgrade":
    "有料プランにアップグレードしてストレージを増やす",
  "databases.storageFullTitle":
    "データベースを一時停止しました: ストレージが満杯です",
  "databases.storageFullSuspended":
    "データベースがストレージの上限を超えたため、データの損失を防ぐために一時停止しました。このページの下部にある{resume}をクリックしてから、30 分以内に{action}必要があります。そうしないと、再び一時停止されます。",
  "databases.storageFullUnavailableTitle":
    "データベースを利用できません: ストレージが満杯です",
  "databases.storageFullUnavailable":
    "データベースのストレージが不足しているため起動できません。一時停止されないように、{action}必要があります。",
  "databases.recoveryFailedTitle": "リカバリに失敗しました",
  "databases.recoveryFailedDelete":
    "{delete} はこのページの下部にあります。ソースデータベースとそのバックアップは変更されません。",
  "databases.storageEdit": "編集",
  "databases.storageEditAria": "ストレージを編集",
  "databases.storageEditTitle": "{name} のストレージを編集",
  "databases.storageEditBody":
    "現在の {current} GB より大きい、{step} GB の倍数を入力してください。一度増やしたストレージは縮小できません。",
  "databases.storageEditLabel": "ストレージ (GB)",
  "databases.storageCooldownLead":
    "ストレージは最近増加されたため、再び増加できます",
  "databases.storageEditStep": "{step} GB の整数倍を入力してください。",
  "databases.storageEditNotGreater":
    "現在の {current} GB より大きい値を入力してください。ストレージは縮小できません。",
  "databases.storageEditTooLarge":
    "{name} で使用できるストレージは最大 {max} GB です。",
  "databases.storageEditSave": "保存",
  "databases.storageEditSuccess": "ストレージを {size} GB に増やしています…",
  "databases.storageEditError":
    "ストレージを更新できませんでした。もう一度お試しください。",
  "databases.nameEdit": "データベース名を編集",
  "databases.nameDescription":
    "表示名を変更します。データベース ID とすべての接続情報は変わりません。",
  "databases.nameSuccess": "データベース名を {name} に変更しました。",
  "databases.nameError":
    "データベース名を変更できませんでした。もう一度お試しください。",
  "databases.nameConflict":
    "この名前のデータベースは、このワークスペースにすでに存在します。",
  "databases.nameInvalid":
    "改行や制御文字を含まない、100 文字以内の名前を入力してください。",
  "databases.replicaNameDescription": "データベースの一意の名前です。",
  "databases.replicaNameConflict":
    "この Postgres には、この名前のリードレプリカがすでに存在します。",
  "databases.insightsTitle": "インサイト",
  "databases.insightsDescription":
    "プロセス、クエリのパフォーマンス、ストレージ、設定をリアルタイムで確認できます。",
  "databases.insightsRefresh": "インサイトを更新",
  "databases.insightsUnavailable":
    "利用できません — このデータを読み取れませんでした。",
  "databases.insightsSuspended":
    "このデータベースは一時停止中です。インサイトを表示するには再開してください。",
  "databases.insightsCreating":
    "このデータベースはまだ作成中です。利用可能になるとインサイトが表示されます。",
  "databases.insightsRecovering":
    "このデータベースはまだリカバリ中です。利用可能になるとインサイトが表示されます。",
  "databases.insightsRecoveryFailed":
    "このデータベースはリカバリに失敗したため、インサイトはありません。削除してから、ソースデータベースで新しいリカバリを開始してください。",
  "databases.insightsUpgrading":
    "PostgreSQL のオフラインアップグレードを実行中です。データベースが利用可能になると、インサイトが再び表示されます。",
  "databases.insightsRestarting":
    "このデータベースは再起動中です。利用可能になるとインサイトが表示されます。",
  "databases.insightsSizeTitle": "ストレージ",
  "databases.insightsNoSizes": "サイズのデータはまだありません。",
  "databases.insightsProcessesTitle": "アクティブなプロセス",
  "databases.insightsNoProcesses": "アクティブなプロセスはありません。",
  "databases.insightsTopQueriesTitle": "上位のクエリ",
  "databases.insightsNoTopQueries":
    "クエリはまだありません。アプリケーションや SQL コンソールで実行したステートメントがここに表示されます。",
  "databases.insightsQueryHidden": "非表示",
  "databases.insightsMaskedNote":
    "一部の行は他のデータベースロールに属しているため、PostgreSQL はこのビューで SQL を非表示にしています。それ以外の項目は実際の値です。",
  "databases.insightsTableScansTitle": "テーブルスキャン",
  "databases.insightsNoTableScans":
    "スキャン統計のあるユーザーテーブルはまだありません。",
  "databases.insightsParamsDeclaredValue": "宣言された値",
  "databases.insightsParamsObservedValue": "観測された設定",
  "databases.insightsParamsObservedHint":
    "現在の設定です。リクエストした値が適用されたことを確認するものではありません。",
  "databases.insightsParamsNotObserved":
    "リクエストされたオーバーライドは確認できません。保留中か無効な可能性があります。",
  "databases.insightsParamsObservationUnavailable":
    "現在、このオーバーライドを確認できません。",
  "databases.insightsParamsTitle": "パラメーターのオーバーライド",
  "databases.insightsParamsDescription":
    "パラメーターのオーバーライドが廃止される前に、このデータベースで宣言された設定です。引き続き適用されますが、ここでは変更できません。セッションのデフォルトは、SQL コンソールで ALTER DATABASE … SET を使って設定してください。",
  "databases.insightsEffectiveParamsTitle": "デフォルト以外のパラメーター",
  "databases.insightsEffectiveParamsDescription":
    "プラットフォームが管理するものを含め、現在有効でデフォルトから変更されているすべての設定です。読み取り専用です。",
  "databases.insightsNoParams": "すべてのパラメーターがデフォルトです。",
  "databases.insightsColTable": "テーブル",
  "databases.insightsColRelation": "テーブルまたはインデックス",
  "databases.insightsIndexOn": "{table} のインデックス",
  "databases.insightsColSize": "サイズ",
  "databases.insightsColUser": "ユーザー",
  "databases.insightsColState": "状態",
  "databases.insightsColDuration": "実行時間",
  "databases.insightsColQuery": "クエリ",
  "databases.insightsColCalls": "呼び出し回数",
  "databases.insightsColTotalTime": "合計時間",
  "databases.insightsColMeanTime": "平均時間",
  "databases.insightsColSeqScans": "シーケンシャルスキャン",
  "databases.insightsColIdxScans": "インデックススキャン",
  "databases.insightsColLiveRows": "有効行数",
  "databases.insightsColParam": "パラメーター",
  "databases.insightsColSetting": "設定値",
  "databases.insightsColSource": "ソース",
  "databases.sqlTitle": "SQL コンソール",
  "databases.sqlDescription":
    "このデータベースに対して SQL ステートメントを 1 つ実行します。結果は 500 行までに制限され、クエリは 10 秒でタイムアウトします。",
  "databases.sqlEditorLabel": "SQL クエリ",
  "databases.sqlShortcut": "Ctrl+Enter または ⌘+Enter で実行",
  "databases.sqlCreating":
    "このデータベースはまだ作成中です。SQL は利用可能になると実行できます。クエリと履歴は保持されます。",
  "databases.sqlRecovering":
    "このデータベースはまだリカバリ中です。SQL は利用可能になると実行できます。クエリと履歴は保持されます。",
  "databases.sqlRecoveryFailed":
    "このデータベースはリカバリに失敗したため、SQL を実行できません。削除してから、ソースデータベースで新しいリカバリを開始してください。",
  "databases.sqlUpgrading":
    "PostgreSQL のオフラインアップグレードを実行中です。データベースが利用可能になると、SQL を再び実行できます。クエリと履歴は保持されます。",
  "databases.sqlRestarting":
    "このデータベースは再起動中です。利用可能になるまで待ってから SQL を実行してください。クエリと履歴は保持されます。",
  "databases.sqlSuspended":
    "このデータベースは一時停止中です。SQL を実行するには再開してください。クエリと履歴は保持されます。",
  "databases.sqlRun": "クエリを実行",
  "databases.sqlRunning": "実行中…",
  "databases.sqlUnknownError":
    "クエリを実行できませんでした。もう一度お試しください。",
  "databases.sqlReturnedRows_other": "{count} 行が返されました",
  "databases.sqlAffectedRows_other": "{count} 行が影響を受けました",
  "databases.sqlTruncated": "結果は {limit} 行までに制限されています",
  "databases.sqlNull": "NULL",
  "databases.sqlNullLabel": "SQL NULL（値なし）",
  "databases.sqlNoRows": "クエリの結果は 0 行でした。",
  "databases.sqlPrevious": "前へ",
  "databases.sqlNext": "次へ",
  "databases.sqlPage": "{page} / {pages} ページ",
  "databases.sqlHistory": "クエリ履歴",
  "databases.sqlClearHistory": "クリア",
  "databases.sqlNoHistory":
    "このブラウザーセッションで実行したクエリがここに表示されます。",
  "databases.sqlConfirmTitle":
    "データを変更する可能性のあるステートメントを実行しますか？",
  "databases.sqlConfirmDescription":
    "このステートメントは読み取り専用と認識されませんでした。データベースのデータを変更または削除する可能性があり、bex では元に戻せません。",
  "databases.sqlConfirmCancel": "キャンセル",
  "databases.sqlConfirmRun": "ステートメントを実行",
  // --- Sidebar and page headings (w3/m641) ---
  "databases.navInfo": "情報",
  "databases.navLogs": "ログ",
  "databases.navMetrics": "メトリクス",
  "databases.navPlan": "プラン",
  "databases.navApps": "アプリ",
  "databases.navRecovery": "リカバリ",
  "databases.logsRangeLabel": "期間",
  "databases.logsLoading": "データベースログを読み込み中…",
  "databases.logsEmptyTitle": "データベースログはまだありません",
  "databases.logsEmptyBody": "この期間の Postgres の出力がここに表示されます。",
  "databases.fieldNameDescription": "Postgres インスタンスの一意な名前。",
  "databases.fieldDatabaseNameDescription":
    "Postgres の dbname。作成時にのみ設定できます。空欄の場合は自動で生成されます。",
  "databases.fieldDatabaseUserDescription":
    "データベースを所有する Postgres ユーザー。作成時にのみ設定できます。空欄の場合は自動で生成されます。",
  "databases.fieldPlanDescription":
    "データベースのメモリと CPU を設定します。コンピュートは後から変更できます。",
  "databases.planPaymentAddTitle": "お支払い方法を追加してください",
  "databases.planPaymentUpdateTitle": "お支払い方法を更新してください",
  "databases.planPaymentAddToUpgradeTitle":
    "アップグレードするにはお支払い方法を追加してください",
  "databases.planPaymentUpdateToUpgradeTitle":
    "アップグレードするにはお支払い方法を更新してください",
  "databases.planPaymentHeldMessage":
    "ワークスペースに有効なカードが登録されるまで、このデータベースは停止したままです。",
  "databases.planPaymentInvalidMessage":
    "ワークスペースのカードが有効ではありません。",
  "databases.planPaymentResumeMessage":
    "アップグレードするとこのデータベースが再開されます。",
  "databases.planPaymentAddCard": "カードを追加",
  "databases.planPaymentUpdateCard": "カードを更新",
  "databases.planPickerAddCardAndSave": "カードを追加して保存",
  "databases.planPickerUpdateCardAndSave": "カードを更新して保存",
  "databases.planCardStepAddTitle":
    "アップグレードするにはカードを追加してください",
  "databases.planCardStepUpdateTitle":
    "アップグレードするにはカードを更新してください",
  "databases.planCardStepDescription":
    "{name} は有料プランです。次に新しい料金を確認します。",
  "databases.planCardStepWaiting":
    "新しいタブで手続きを完了してください。カードが保存されると、ここで確認画面が開きます。",
  "databases.planPickerFree":
    "Free データベースは 30 日後に期限切れとなり、テストやプロトタイピング向けです。",
  "databases.fieldDiskDescription":
    "データベースの容量 (GB)。後から増やせますが、減らすことはできません。",
  "databases.fieldDiskUnit": "GB",
  "databases.fieldVersionDescription":
    "データベースで実行する PostgreSQL のメジャーバージョン。",
  // --- Apps: admin apps (Render's Postgres Apps page, w4/m551) ---
  "databases.adminAppsDescription":
    "このデータベースと同じ環境に、管理アプリを Web サービスとしてデプロイし、プライベートネットワーク経由で接続します。",
  "databases.adminAppsErrorTitle": "アプリを読み込めませんでした",
  "databases.adminAppsErrorBody":
    "このデータベースのアプリを読み込む際に問題が発生しました。しばらくしてからもう一度お試しください。",
  "databases.adminAppPgAdminDescription":
    "汎用の PostgreSQL 管理ツールです。スキーマ、テーブル、インデックスを管理し、単発のクエリを実行してクエリプランを確認できます。",
  "databases.adminAppPgHeroDescription":
    "データベースのパフォーマンスダッシュボードです。リソース使用量を監視し、アクティブな接続を分析し、最近のクエリを調べてボトルネックを特定できます。",
  "databases.adminAppDocs": "ドキュメントを読む",
  "databases.adminAppDeploy": "アプリをデプロイ",
  "databases.adminAppOpen": "アプリを開く",
  "databases.adminAppManage": "管理",
  "databases.adminAppDialogTitle": "{app} アプリを作成",
  "databases.adminAppDialogDescription":
    "データベースと同じ環境に新しい Web サービスをデプロイします。他の Web サービスと同じように設定できます。",
  "databases.adminAppAuthentication": "認証",
  "databases.adminAppAuthenticationHint":
    "{app} インスタンスのユーザー名とパスワードを自動生成しました。以下で変更できます。",
  "databases.adminAppUsername": "ユーザー名",
  "databases.adminAppPassword": "パスワード",
  "databases.adminAppShow": "{field}を表示",
  "databases.adminAppHide": "{field}を隠す",
  "databases.adminAppMonthlyCharges": "月額料金",
  "databases.adminAppMonthlyChargesHint":
    "Web サービスのインスタンスは秒単位の日割りで請求されます。以下は {app} の料金のみです。",
  "databases.adminAppBillingStarter": "Web サービス - Starter インスタンス",
  "databases.adminAppBillingFree": "Web サービス - Free インスタンス",
  "databases.adminAppBillingDisk": "ディスク - {size}GB",
  "databases.adminAppBillingPrice": "${usd} / 月",
  "databases.adminAppDeploySubmit": "{app} をデプロイ",
  "databases.adminAppDeployed": "{app} を {service} としてデプロイしました。",
  "databases.adminAppDeployError":
    "アプリを作成できませんでした。もう一度お試しください。",
  "databases.adminAppPaymentRequired":
    "{app} をデプロイするには、このワークスペースに支払い方法を追加してください。",
  "databases.adminAppErrorTitle": "エラー",
  "databases.connectInternalTitle": "内部データベース URL",
  "databases.connectExternalTitle": "外部データベース URL",
  "databases.connectCliTitle": "PSQL コマンド",
  "databases.connectCertPendingBody":
    "公的に信頼される証明書を発行中です（通常は数分かかります）。それまでは、情報ページの{link}カードにある CA または sslmode=require を使って接続してください。発行が完了すると、Render と同様に外部 URL では CA が不要になります。「接続」を開き直すと更新されます。",
  "databases.connectCertFailedBody":
    "このデータベースの公的に信頼される証明書の発行に失敗しました。bex は自動的に再試行します。その間も CA を使った接続は可能です。情報ページの{link}カードにある CA または sslmode=require を使って接続してください。",
  "databases.datadogKeyLabel": "Datadog API キー",
  "databases.datadogKeyHelp":
    "Datadog にメトリクスを送信するための API キーです。設定すると Datadog モニタリングが有効になります。",
  "databases.datadogSiteLabel": "Datadog リージョン",
  "databases.datadogSiteHelp":
    "Datadog にメトリクスを送信するためのリージョンキーです。",
  "databases.datadogSiteDefault": "{site}（デフォルト）",
  "databases.datadogRecoveryHint":
    "空のままにすると、このデータベースの Datadog API キーとリージョンをコピーします。",
  "databases.datadogConfigured": "設定済み",
  "databases.datadogNotConfigured": "未設定",
  "databases.datadogAddTitle": "Datadog API キーを追加",
  "databases.datadogAddBody":
    "Datadog 連携を有効にすると、Postgres インスタンスのホストとディスクに関するメトリクスをさらに取得できます。",
  "databases.datadogReadDocs": "ドキュメントを読む",
  "databases.datadogKeyRequired": "API キーは必須です",
  "databases.datadogKeyTooLong":
    "datadogAPIKey は {max} 文字以内で入力してください",
  "databases.datadogAddErrorTitle": "エラー:",
  "databases.datadogAddError":
    "Datadog API キーの追加中にエラーが発生しました。",
  "databases.datadogAddWarning":
    "Datadog を有効にするには Postgres インスタンスの再起動が必要で、短時間のダウンタイムが発生します。レプリカも再起動されます。",
  "databases.datadogAddSubmit": "Datadog を有効にする",
  "databases.datadogRemoveTitle": "Datadog API キーを削除",
  "databases.datadogRemoveBody": "Datadog API キーを削除すると、{restart}。",
  "databases.datadogRemoveRestart": "データベースが再起動されます",
  "databases.datadogRemoved": "Datadog API キーを削除しました。",
  "databases.datadogRemoveError":
    "Datadog API キーの削除中にエラーが発生しました。",
  "databases.replicaPrimary": "プライマリ",
  "databases.replicaPoolTooltip":
    "レプリカはプライマリデータベースの設定を反映します。このレプリカを変更するには、プライマリを変更してください。",
  "databases.replicaInstanceTitle": "Postgres インスタンス",
  "databases.replicaComputePlan": "コンピュートプラン",
  "databases.replicaComputePlanNote":
    "レプリカはプライマリデータベースのコンピュートプランに従います。レプリカをアップグレードするには、プライマリをアップグレードしてください。",
  "databases.replicaPlanNotice":
    "レプリカはプライマリデータベースのプランに従います。レプリカのプランをアップグレードするには、{link}。",
  "databases.replicaPlanNoticeLink":
    "プライマリのプランをアップグレードしてください",
  "databases.replicaRecoveryNotice":
    "バックアップはプライマリデータベースについてのみ作成されます。",
  "databases.replicaDelete": "レプリカを削除",
  "databases.replicaDeleteTitle": "リードレプリカ {name} を削除しますか？",
  "databases.replicaRestart": "レプリカを再起動",
  "databases.replicaRestartBody":
    "再起動中の数分間、レプリカは利用できません。",
};

export default jaDatabases;
