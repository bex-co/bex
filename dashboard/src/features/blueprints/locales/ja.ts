const jaBlueprints: Record<string, string> = {
  "blueprints.resourceType": "Blueprint",
  "blueprints.pageTitle": "Blueprints",
  "blueprints.cardTitle": "Blueprints",
  "blueprints.colName": "名前",
  "blueprints.colRepo": "リポジトリ",
  "blueprints.colBranch": "ブランチ",
  "blueprints.colStatus": "ステータス",
  "blueprints.colUpdated": "最終更新",
  "blueprints.createButton": "新しい Blueprint インスタンス",
  "blueprints.createTitle": "新しい Blueprint インスタンス",
  "blueprints.createDescription":
    "render.yaml Blueprint を含むリポジトリを接続して、サービスのスタック全体を作成し、同期します。",
  "blueprints.createSourceTitle": "リポジトリを接続",
  "blueprints.createBranchLabel": "ブランチ",
  "blueprints.createBranchPlaceholder": "main",
  "blueprints.createBranchHint":
    "render.yaml ファイルがあるリポジトリのブランチです。",
  "blueprints.createPathLabel": "Blueprint のパス",
  "blueprints.createNamePlaceholder": "my-stack",
  "blueprints.createPathPlaceholder": "render.yaml",
  "blueprints.createPathHint":
    "リポジトリ内の Blueprint ファイルへのパスです。.yaml / .yml ファイルであれば使用できます（例: infra/bex/stack.yaml）。デフォルトは、リポジトリのルートにある render.yaml です。",
  "blueprints.createNameLabel": "Blueprint 名",
  "blueprints.createNameTaken":
    "{name} という名前の Blueprint は、このワークスペースにすでに存在します。別の名前を選択してください。",
  "blueprints.createAction": "Blueprint をデプロイ",
  "blueprints.createCancel": "キャンセル",
  "blueprints.createSuccess": "Blueprint を作成しました",
  "blueprints.createError": "Blueprint の作成に失敗しました",
  "blueprints.previewTitle": "Blueprint の設定を確認",
  "blueprints.previewSelectSource":
    "デプロイする前に Blueprint ファイルを確認するには、リポジトリとブランチを選択してください。",
  "blueprints.previewLoading": "リポジトリから {path} を取得しています…",
  "blueprints.previewNotFoundTitle": "Blueprint ファイルが見つかりません",
  "blueprints.previewNotFoundBody":
    "Blueprint ファイル {path} が {branch} ブランチに見つかりません。",
  "blueprints.previewFileNotFoundTitle": "Blueprint ファイルが見つかりません",
  "blueprints.previewFileNotFoundBody":
    "{path} はブランチ {branch} に存在しません。パスを確認するか、そのブランチにファイルをコミットしてください。",
  "blueprints.previewFileTooLargeTitle": "Blueprintファイルが大きすぎます",
  "blueprints.previewFileTooLargeBody":
    "{path} は Blueprint のサイズ上限である 1 MiB を超えています。上限未満まで小さくしてから、もう一度お試しください。",
  "blueprints.previewBranchNotFoundTitle": "ブランチが見つかりません",
  "blueprints.previewBranchNotFoundBody":
    "ブランチ {branch} は、このリポジトリに存在しません。",
  "blueprints.previewRepoNotFoundTitle": "リポジトリが見つかりません",
  "blueprints.previewRepoNotFoundBody":
    "このリポジトリは存在しないか、bex の GitHub App がアクセスできません。リポジトリと、App のリポジトリアクセスを確認してください。",
  "blueprints.previewAccessDeniedTitle": "アクセスが拒否されました",
  "blueprints.previewAccessDeniedBody":
    "bex の GitHub App には、このリポジトリを読み取る権限がありません。インストールと、付与されているリポジトリを再確認してください。",
  "blueprints.previewPublicRepoNotFoundBody":
    "このリポジトリは {host} 上に存在しないか、公開されていません。bex はそこでは公開リポジトリから Blueprint を読み取ります。",
  "blueprints.previewPublicAccessDeniedBody":
    "{host} は bex にこのリポジトリの読み取りを許可しませんでした。bex はそこでは公開リポジトリから Blueprint を読み取ります。",
  "blueprints.previewHostUnsupportedTitle": "サポートされていない Git ホスト",
  "blueprints.previewHostUnsupportedBody":
    "bex は Render と同様に、github.com、gitlab.com、bitbucket.org 上の公開リポジトリから Blueprint を読み取ります。{host} はそのいずれでもありません。",
  "blueprints.previewRateLimitedTitle": "{host} が bex を制限しています",
  "blueprints.previewRateLimitedBody":
    "現在、{host} へのリクエストが多すぎます。数分後にもう一度お試しください。",
  "blueprints.previewAmbiguousTitle": "Blueprint ファイルが 2 つあります",
  "blueprints.previewAmbiguousBody":
    "このリポジトリのブランチ {branch} には、render.yaml と bex.yml の両方があります。どちらかを削除するか、上でファイルを明示的に指定してください。",
  "blueprints.previewUnavailableTitle": "{host} に接続できませんでした",
  "blueprints.previewUnavailableBody":
    "bex は {host} から Blueprint ファイルを読み取れませんでした。数分後にもう一度お試しください。",
  "blueprints.previewInvalidPathExtension":
    "Blueprint のパスは、.yaml または .yml ファイルにしてください。",
  "blueprints.previewInvalidPathShape":
    "Blueprint のパスは、リポジトリからの相対パスで、余計な要素を含まない形式にしてください（先頭のスラッシュや .. は不可）。",
  "blueprints.previewRetry": "再試行",
  "blueprints.takeoverResourceTitle": "「{name}」を引き継ぎますか？",
  "blueprints.takeoverResourceBody":
    "{kind}「{name}」は Blueprint {owner} によって管理されています。続行すると、この Blueprint に移管されます。続行するには、以下のコマンドを入力してください。",
  "blueprints.takeoverResourceBodyOtherOwner":
    "{kind}「{name}」は別の Blueprint によって管理されています。続行すると、この Blueprint に移管されます。続行するには、以下のコマンドを入力してください。",
  "blueprints.previewConflictBody":
    "別の Blueprint が、これらのリソースの一部をすでに管理しています。デプロイすると、それらがこの Blueprint に移管されます。引き継がれる内容は、次のステップで正確に確認できます。",
  "blueprints.previewConflict":
    "すでに管理されています。デプロイすると引き継がれます",
  "blueprints.previewMatchTitle": "既存のリソースと一致しています",
  "blueprints.previewMatchBody":
    "この Blueprint は、ワークスペースにすでに存在するリソースと一致します。新しいリソースは、各名前に接尾辞「-{suffix}」を付けて作成されます。既存のリソースは変更されません。",
  "blueprints.previewMatchListLabel": "ワークスペースにすでにあるもの:",
  "blueprints.previewInvalid": "Blueprint ファイルにエラーがあります",
  "blueprints.fileWarnings": "Blueprint ファイルに警告があります",
  "blueprints.previewValid_other":
    "Blueprint ファイルを正常に解析しました。{count} 個のリソースが変更されます。",
  "blueprints.previewValidEnvironments_other":
    "Blueprint ファイルを正常に解析しました。{count} 個の環境が変更されます。",
  "blueprints.previewValidWithEnvironments_other":
    "Blueprint ファイルを正常に解析しました。{count} 個のリソースと {environments} が変更されます。",
  "blueprints.previewEnvironmentCount_other": "{count} 個の環境",
  "blueprints.errorAtLineColumn": "{line} 行目、{column} 列目",
  "blueprints.errorAtLine": "{line} 行目",
  "blueprints.previewNoChanges":
    "Blueprint ファイルを正常に解析しました。変更はありません。すべてのリソースが、すでにこのファイルと一致しています。",
  "blueprints.previewOpCreate": "作成",
  "blueprints.previewOpUpdate": "更新",
  "blueprints.previewOpAssociate": "関連付け",
  "blueprints.previewOpNoop": "変更なし",
  "blueprints.previewOpError": "適用不可",
  "blueprints.previewChangedFields": "変更: {fields}",
  "blueprints.previewRenameDisk":
    "{resource} のディスク名を {from} から {to} に変更",
  "blueprints.previewKindService": "サービス",
  "blueprints.previewKindPostgres": "Postgres",
  "blueprints.previewKindKeyValue": "Key Value",
  "blueprints.previewKindEnvGroup": "環境グループ",
  "blueprints.previewKindBuildSource": "ビルドソース",
  "blueprints.previewKindEnvironment": "環境",
  "blueprints.previewServices": "サービス",
  "blueprints.previewDatabases": "データベース",
  "blueprints.previewKeyValue": "Key Value",
  "blueprints.previewEnvGroups": "環境グループ",
  "blueprints.previewManualSyncNote":
    "bex はこのリポジトリへのプッシュを受信しないため、Blueprint ファイルを後で変更しても自動的には同期されません。変更のたびに Blueprint を同期するか、GitHub App 経由でリポジトリを接続してください。",
  "blueprints.regionsDataCenter_other":
    "このファイルで {regions} を指定したリソースは、{dataCenter}にある bex のデータセンターで動作します。",
  "blueprints.previewAutoSyncNote":
    "このブランチ上の Blueprint ファイルへの今後の更新は、すべて自動的に同期されます。作成後に、自動同期を一時停止できます。",
  "blueprints.previewError": "Blueprint のプレビューを読み込めませんでした。",
  "blueprints.promptTitle": "シークレットの値",
  "blueprints.promptServiceGroup": "{service} のシークレットの値",
  "blueprints.promptHint":
    "この Blueprint は、sync: false の環境変数を宣言しています。その値は bex にのみ保存され、リポジトリには保存されません。今すぐ設定してください。値は 1 回だけ設定され、以降の同期で上書きされることはありません。",
  "blueprints.promptEmptyWarning":
    "空の値は未設定としてデプロイされます。サービスの「環境」タブで設定するまで、サービスが失敗する可能性があります。",
  "blueprints.promptGenerate": "生成",
  "blueprints.promptGenerateFor": "{key} の値を生成",
  "blueprints.promptShowValue": "{key}を表示",
  "blueprints.promptHideValue": "{key}を隠す",
  "blueprints.pricingTitle": "料金の見積もり",
  "blueprints.pricingSubtitle":
    "コンピュートの料金は秒単位の日割りで計算されます。請求は月初に行われます。",
  "blueprints.pricingLineAmount": "（{tier}）${amount} / 月",
  "blueprints.pricingLineBreakdown":
    "インスタンス ${instance} + ディスク（{gb} GB）${storage}",
  "blueprints.pricingVariable": "変動",
  "blueprints.pricingReasonAutoscaling": "オートスケーリング",
  "blueprints.pricingReasonMultiInstance": "複数のインスタンス",
  "blueprints.pricingReasonCron": "Cron Job",
  "blueprints.pricingTotalLabel": "合計",
  "blueprints.pricingTotalAmount": "月額 ${amount}{marker}",
  "blueprints.pricingExclusions": "* {items} は含まれません。",
  "blueprints.pricingExcludeAutoscaling": "オートスケーリング",
  "blueprints.pricingExcludeMultiInstance": "追加の固定インスタンス",
  "blueprints.pricingExcludeCron": "Cron Job",
  "blueprints.pricingEstimateNote":
    "あくまで見積もりです。ストレージはプロビジョニングされたサイズで計算されますが、請求書では実際の使用量が計測されます。",
  "blueprints.generateButton": "Blueprint を生成",
  "blueprints.generatePageTitle": "サービスから新しい Blueprint を作成",
  "blueprints.generatePageTitleEnvironment":
    "{project} / {environment} から新しい Blueprint を作成",
  "blueprints.generateBreadcrumb": "Blueprint を作成",
  "blueprints.generateStepDownload": "生成された render.yaml をダウンロード",
  "blueprints.generateIncludes_other": "{count} 件のサービスを含みます:",
  "blueprints.generating": "render.yaml を生成しています...",
  "blueprints.generateCopiedLabel": "コピーしました!",
  "blueprints.generateStepCommit": "render.yaml を Git に追加",
  "blueprints.generateStepCommitBody":
    "render.yaml をリポジトリのルートディレクトリにコミットし、Git プロバイダーにプッシュしてください。",
  "blueprints.generateStepConnect": "新しい Blueprint を接続",
  "blueprints.generateStepConnectBody":
    "新しい Blueprint インスタンスを作成し、リポジトリを接続してください。",
  "blueprints.generateSeeDocs": "ドキュメントをご覧ください。",
  "blueprints.generateConnect": "新しい Blueprint を接続する",
  "blueprints.generateHelpfulResources": "参考リソース",
  "blueprints.generateLearnBlueprints": "Blueprint について",
  "blueprints.snippetCopyFailed": "コピーできませんでした",
  "blueprints.snippetExpand": "コードスニペットを展開",
  "blueprints.snippetExpandedTitle": "コードスニペット",
  "blueprints.generateCopy": "コピー",
  "blueprints.generateCopyFailed":
    "render.yaml をコピーできませんでした。クリップボードへのアクセスを許可してもう一度お試しになるか、ダウンロードしてください。",
  "blueprints.generateDownload": "render.yaml をダウンロード",
  "blueprints.generateError": "Blueprint を生成できませんでした",
  "blueprints.emptyTitle": "Blueprint インスタンスはまだ作成されていません。",
  "blueprints.emptyBody":
    "リポジトリを参照する render.yaml をデプロイすると、Blueprint が自動的に登録されます。デプロイ後は、スタックがここに表示され、同期や検証ができます。",
  "blueprints.errorTitle": "Blueprints を読み込めませんでした",
  "blueprints.statusActive": "有効",
  "blueprints.statusInSync": "同期済み",
  "blueprints.statusSyncing": "同期中",
  "blueprints.statusError": "エラー",
  "blueprints.statusPaused": "一時停止中",
  "blueprints.statusUnknown": "{status}",
  "blueprints.resourceSuffixLabel": "リソース名の接尾辞",
  "blueprints.metaRepo": "リポジトリ",
  "blueprints.metaCreated": "作成日時",
  "blueprints.metaUpdated": "最終同期",
  "blueprints.detailsTitle": "詳細",
  "blueprints.settingsNameHint": "Blueprint の一意の名前です。",
  "blueprints.settingsRequired": "必須",
  "blueprints.settingsNameTaken": "この名前はすでに使用されています",
  "blueprints.settingsAutoSync": "自動同期",
  "blueprints.settingsAutoSyncHint":
    "Blueprint ファイルの変更を自動的に同期しますか？同期を手動で行う場合は「いいえ」を選択してください。",
  "blueprints.settingsYes": "はい",
  "blueprints.settingsNo": "いいえ",
  "blueprints.settingsBranch": "ブランチ",
  "blueprints.settingsBranchHint": "ビルドしてデプロイする Git ブランチです。",
  "blueprints.settingsBranchNotFound":
    "このリポジトリにブランチが見つかりません。別のブランチを選択してください。",
  "blueprints.settingsPath": "Blueprint パス",
  "blueprints.settingsPathHint":
    "リポジトリ内の Blueprint ファイルへのパスです（例: infra/render.yaml）。デフォルトは、リポジトリのルートにある render.yaml です。",
  "blueprints.settingsFileNotFound":
    "Blueprint ファイル「{path}」が「{branch}」ブランチに見つかりません。このブランチにファイルが存在することを確認してください。",
  "blueprints.settingsUpdateFailed":
    "Blueprint を更新できませんでした。もう一度お試しください。",
  "blueprints.disconnectNoSync":
    "リソースは Blueprint ファイルから自動的に同期されなくなります。",
  "blueprints.disconnectKeeps":
    "ファイル自体は削除されません。管理対象のリソースも削除されません。ファイルは後からいつでも Blueprints ページで接続できます。",
  "blueprints.managedWarningTitle":
    "このリソースは Blueprint により管理されています",
  "blueprints.managedWarningBody":
    "削除後にこのリソースが再作成されないようにするには、先に Blueprint {blueprint} からこのリソースを取り除くか、Blueprint の接続を完全に解除してください。",
  "blueprints.managedWarningProjectTitle":
    "これらのリソースの一部は Blueprint により管理されています",
  "blueprints.managedWarningProjectBody":
    "削除後にこれらのリソースが再作成されないようにするには、先に Blueprint {blueprint} からこれらのリソースを取り除くか、Blueprint の接続を完全に解除してください。",
  "blueprints.disconnectConfirm":
    "Blueprint 仕様 {name} の接続を解除してもよろしいですか？",
  "blueprints.resourcesEmpty": "この Blueprint が管理するリソースはありません",
  "blueprints.resourcesRepoInaccessibleHeading":
    "bex は次のリポジトリにアクセスできません:",
  "blueprints.resourcesRepoInaccessibleBody":
    "リポジトリが存在することを確認してください。プライベートリポジトリの場合は、Git プロバイダーを bex に接続してください。",
  "blueprints.resourcesFileProblems_other":
    "Blueprint ファイルとの同期中に問題が発生しました:",
  "blueprints.colBuildSourceName": "ビルドソース名",
  "blueprints.colBuildSourceLatestBuild": "最新のビルド",
  "blueprints.buildSourceUnlinked": "未リンク",
  "blueprints.buildSourcesUngrouped": "未グループ",
  "blueprints.syncHistoryEmpty": "同期はまだありません。",
  "blueprints.detachPreviewTitle": "リソースは管理対象外になります",
  "blueprints.detachEstimateNote":
    "これらの料金は、以下の見積もりに含まれていません。",
  "blueprints.detachWarning":
    "これらのリソースは引き続き実行され、料金が発生し続ける可能性があります。この Blueprint は、これらを管理しなくなります。",
  "blueprints.manifestTitle": "render.yaml マニフェスト",
  "blueprints.plannedActions": "計画された変更",
  "blueprints.plannedManualEnvVars":
    "これらの値は Blueprint ファイル（sync: false）にありません。承認するには入力してください。",
  "blueprints.plannedManualEnvVarLabel": "{service}: {key}",
  "blueprints.plannedApprove": "承認",
  "blueprints.plannedChanged":
    "他の誰かがこの Blueprint を再計画しました。最新の計画を確認してから、承認してください。",
  "blueprints.plannedReplanFailed": "新しい同期を計画できませんでした",
  "blueprints.syncButton": "手動同期",
  "blueprints.editField": "{field} を編集",
  "blueprints.pathInvalid":
    "リポジトリからの相対パスで、余計な要素を含まない .yaml または .yml のパスにしてください（先頭のスラッシュや '..' は不可）。",
  "blueprints.updateSuccess": "Blueprint を更新しました",
  "blueprints.disconnectButton": "Blueprint の接続を解除",
  "blueprints.disconnectTitle": "Blueprint の接続を解除",
  "blueprints.disconnectAction": "Blueprint の接続を解除",
  "blueprints.disconnectCancel": "キャンセル",
  "blueprints.disconnectSuccess": "Blueprint の接続を解除しました",
  "blueprints.disconnectError": "接続の解除に失敗しました",
  "blueprints.disconnectBusy":
    "現在、同期を適用中です。完了してから、もう一度接続を解除してください",
  "blueprints.validateTitle": "検証",
  "blueprints.validateRun": "検証を実行",
  "blueprints.validateValid":
    "マニフェストは有効です。エラーは見つかりませんでした。",
  "blueprints.validateInvalid": "マニフェストにエラーがあります:",
  "blueprints.validateNoResult": "結果はまだありません。",
  "blueprints.stateCreated": "承認待ち",
  "blueprints.stateRunning": "実行中",
  "blueprints.stateSuccess": "成功",
  "blueprints.createNameDescription":
    "この Blueprint インスタンスの一意な名前。",
  "blueprints.createBlockedSource":
    "続行するにはリポジトリを選択してください。",
  "blueprints.createBlockedBranch": "続行するにはブランチを入力してください。",
  "blueprints.createBlockedReviewing": "Blueprint ファイルを確認しています…",
  "blueprints.createBlockedReview":
    "続行するには、確認で見つかった問題を解決してください。",
  "blueprints.navResources": "リソース",
  "blueprints.navSyncs": "同期履歴",
  "blueprints.navSettings": "設定",
  "blueprints.resourcesViewSyncs": "同期履歴へ移動",
  "blueprints.syncViewDetails": "詳細を表示",
  "blueprints.syncsLoadMore": "さらに読み込む",
  "blueprints.syncsLoadMoreError": "以前の同期を読み込めませんでした。",
  "blueprints.syncPageTitle": "同期: {sha}",
  "blueprints.syncPageTitleNoCommit": "同期",
  "blueprints.syncDocumentTitle": "同期",
  "blueprints.syncUpToDate": "リソースはすでに最新です",
  "blueprints.syncNotFullySynced":
    "これらのリソースを完全には同期できませんでした。",
  "blueprints.syncNotFullySyncedBody":
    "このエラーが続く場合は、{support}ください。",
  "blueprints.syncActionsNotRecorded":
    "この同期はアクションが保存されるようになる前に記録されたため、アクションを表示できません。",
  "blueprints.syncActionCreate": "{kind} {name} を作成",
  "blueprints.syncActionUpdate": "{kind} {name} を更新",
  "blueprints.syncActionDetach": "{kind} {name} の管理を停止",
  "blueprints.syncActionAssociate": "{kind} {name} をこの Blueprint に関連付け",
  "blueprints.syncActionError": "{kind} {name} を適用できません",
  "blueprints.syncActionDetachNote":
    "引き続き実行され、料金が発生する場合があります。",
  "blueprints.syncActionNotApplied": "未適用",
  "blueprints.syncActionStateUnknown": "状態不明",
  "blueprints.syncApproveFailed":
    "この同期を承認できませんでした。もう一度お試しください。",
  "blueprints.syncNotFound":
    "この同期は存在しません。計画済みの同期は、新しい計画に置き換えられるか、24 時間以内に承認されないと削除されます。",
  "blueprints.syncErrorBannerTitle": "同期エラー",
  "blueprints.syncErrorBannerDismiss": "閉じる",
  "blueprints.syncErrorsIntro_other":
    "Blueprint との同期中に問題が発生しました:",

  // --- Sync action sentences, inline file errors & scroll (w3/m719) ---
  "blueprints.syncTypeWebService": "Web サービス",
  "blueprints.syncTypePrivateService": "プライベートサービス",
  "blueprints.syncTypeBackgroundWorker": "バックグラウンドワーカー",
  "blueprints.syncTypeCronJob": "Cron ジョブ",
  "blueprints.syncTypeStaticSite": "静的サイト",
  "blueprints.syncTypeService": "サービス",
  "blueprints.syncTypePostgres": "データベース",
  "blueprints.syncTypeBuildSource": "ビルドソース",
  "blueprints.syncTypeEnvGroup": "環境グループ",
  "blueprints.syncTypeEnvironment": "環境",
  "blueprints.syncActionCreateWithBuildSource":
    "ビルドソース {buildSource} を使用して {resource} を作成",
  "blueprints.syncActionUpdateFieldTo":
    "{resource} の {field} を {value} に更新",
  "blueprints.syncActionUpdateField": "{resource} の {field} を更新",
  "blueprints.syncActionRemoveReplica":
    "{database} からリードレプリカ {replica} を削除",
  "blueprints.syncActionAddReplica":
    "{database} にリードレプリカ {replica} を追加",
  "blueprints.syncActionUpdateDiskSize":
    "{resource} のディスクサイズを {from} GB から {to} GB に更新",
  "blueprints.syncActionEnableSetting": "{resource} で {setting} を有効化",
  "blueprints.syncActionDisableSetting": "{resource} で {setting} を無効化",
  "blueprints.syncActionDefaultMaintenancePage":
    "{resource} にデフォルトのメンテナンスページを使用",
  "blueprints.syncActionUpdateMaintenanceUri":
    "{resource} のメンテナンスモード URI を {value} に更新",
  "blueprints.syncActionAddDisk":
    "{resource} に {value} へマウントするディスクを追加",
  "blueprints.syncActionUpdateDisk":
    "{resource} のディスクのマウント先を {value} に更新",
  "blueprints.syncActionAddAutoscaling":
    "{resource} にオートスケーリングを追加 · {value}",
  "blueprints.syncActionUpdateAutoscaling":
    "{resource} のオートスケーリングを更新 · {value}",
  "blueprints.syncActionRemoveAutoscaling":
    "{resource} からオートスケーリングを削除",
  "blueprints.syncActionAddBuildFilter": "{resource} にビルドフィルターを追加",
  "blueprints.syncActionUpdateBuildFilter":
    "{resource} のビルドフィルターを更新",
  "blueprints.syncActionRemoveBuildFilter":
    "{resource} からビルドフィルターを削除",
  "blueprints.syncActionUpdateBuildSource":
    "{resource} のビルドソースを {buildSource} に更新",
  "blueprints.syncActionRemoveBuildSource":
    "{resource} からビルドソース {buildSource} を削除",
  "blueprints.syncActionUpdateImageFromTo":
    "{resource} のイメージを {from} から {to} に更新",
  "blueprints.syncActionUpdateImageTo": "{resource} のイメージを {to} に更新",
  "blueprints.syncActionRemoveImage": "{resource} からイメージを削除",
  "blueprints.syncActionUpdateBuildFromTo":
    "{resource} のビルドを {from} から {to} に更新",
  "blueprints.syncActionUpdateCommitFromTo":
    "{resource} のコミットを {from} から {branch} の最新のコミットに更新",
  "blueprints.syncActionAddEnvGroup":
    "{resource} に環境グループ {group} を追加",
  "blueprints.syncActionCreateEnvVar":
    "{resource} にキー {key} の環境変数を作成",
  "blueprints.syncActionUpdateEnvVar":
    "{resource} のキー {key} の環境変数を更新",
  "blueprints.syncActionReleaseEnvVar":
    "{key} の管理を停止し、{resource} 上に保持",
  "blueprints.syncActionPossibleEnvChanges":
    "{resource} の環境変数が変更される可能性があります",
  "blueprints.syncActionUpdateEnvVars": "{resource} の環境変数を更新",
  "blueprints.syncActionAddEnvironment": "{resource} を {to} 環境に追加",
  "blueprints.syncActionUpdateEnvironment":
    "{resource} の環境を {from} から {to} に更新",
  "blueprints.syncActionRemoveEnvironment": "{resource} を {from} 環境から削除",
  "blueprints.syncActionUpdateState": "{resource} を {value} に更新",
  "blueprints.syncActionRename": "{resource} の名前を {from} から {to} に変更",
  "blueprints.syncSecondsValue": "{seconds} 秒",
  "blueprints.syncEmptyValue": "<空>",
  "blueprints.syncSettingHighAvailability": "高可用性",
  "blueprints.syncSettingStorageAutoscaling": "ストレージ自動スケーリング",
  "blueprints.syncSettingConnectionPooling": "コネクションプーリング",
  "blueprints.syncSettingSubdomain": "デフォルトサブドメイン",
  "blueprints.syncSettingMaintenanceMode": "メンテナンスモード",
  "blueprints.syncFieldPlan": "プラン",
  "blueprints.syncFieldRuntime": "ランタイム",
  "blueprints.syncFieldRepo": "リポジトリ",
  "blueprints.syncFieldBranch": "ブランチ",
  "blueprints.syncFieldBuilder": "ビルダー",
  "blueprints.syncFieldRootDir": "ルートディレクトリ",
  "blueprints.syncFieldBuildCommand": "ビルドコマンド",
  "blueprints.syncFieldStartCommand": "起動コマンド",
  "blueprints.syncFieldPreDeployCommand": "プレデプロイコマンド",
  "blueprints.syncFieldDockerCommand": "Docker コマンド",
  "blueprints.syncFieldDockerfilePath": "Dockerfile パス",
  "blueprints.syncFieldDockerContext": "ベースディレクトリ",
  "blueprints.syncFieldRegistryCredential": "レジストリ認証情報",
  "blueprints.syncFieldSchedule": "スケジュール",
  "blueprints.syncFieldHealthCheckPath": "ヘルスチェックパス",
  "blueprints.syncFieldStaticPublishPath": "静的公開パス",
  "blueprints.syncFieldNumInstances": "インスタンス数",
  "blueprints.syncFieldMaxShutdownDelay": "最大シャットダウン遅延",
  "blueprints.syncFieldAutoDeploy": "自動デプロイ設定",
  "blueprints.syncFieldAutoDeployTrigger": "自動デプロイトリガー設定",
  "blueprints.syncFieldInitialDeployHook": "初回デプロイフック",
  "blueprints.syncFieldPostgresVersion": "Postgres バージョン",
  "blueprints.syncFieldMaxmemoryPolicy": "maxmemory ポリシー",
  "blueprints.syncFieldPersistenceMode": "永続化モード",
  "blueprints.syncFieldDiskSize": "ディスクサイズ",
  "blueprints.syncFieldDisk": "ディスク",
  "blueprints.syncFieldAutoscaling": "オートスケーリング",
  "blueprints.syncFieldRoutes": "ルート",
  "blueprints.syncFieldHeaders": "ヘッダー",
  "blueprints.syncFieldIpAllowList": "IP 許可リスト",
  "blueprints.syncFieldDomains": "ドメイン",
  "blueprints.syncFieldReadReplicas": "リードレプリカ",
  "blueprints.syncFieldServiceType": "サービスタイプ",
  "blueprints.syncFieldImage": "イメージ",
  "blueprints.syncFieldBuildSource": "ビルドソース",
  "blueprints.syncFieldEnvironment": "環境",
  "blueprints.syncFieldNetworkIsolation": "ネットワーク分離",
  "blueprints.errorFileLineSrError": "エラー:",
  "blueprints.errorFileRegionLabel":
    "エラーが強調表示された Blueprint ファイル",
  "blueprints.syncsLoadingMore": "過去の同期を読み込んでいます…",
};

export default jaBlueprints;
