const jaBuildSources: Record<string, string> = {
  "buildSources.pageTitle": "ビルドソース",
  "buildSources.pageDescription":
    "Git リポジトリまたは Docker イメージから一度ビルドし、複数のサービスにデプロイできます。",
  "buildSources.resourceType": "ビルドソース",
  "buildSources.newButton": "新しいビルドソース",
  "buildSources.backToList": "ビルドソース一覧に戻る",
  "buildSources.viewAll": "すべて表示",
  "buildSources.viewBuildSources": "ビルドソースを表示",
  "buildSources.emptyTitle": "ビルドソースはまだありません",
  "buildSources.emptyDescription":
    "ビルドソースを作成すると、Web Service・Private Service・Background Worker・Cron Job 間で 1 つの Git ビルドや Docker イメージを共有できます。",
  "buildSources.refreshError":
    "ビルドソースを更新できませんでした。キャッシュ済みの結果を表示しています。",
  "buildSources.searchPlaceholder":
    "名前、リポジトリ、イメージ、またはプロジェクトで検索…",
  "buildSources.searchLabel": "ビルドソースを検索",
  "buildSources.resetFilters": "フィルターをリセット",
  "buildSources.filterKindLabel": "ソース種別で絞り込む",
  "buildSources.filterAll": "すべて",
  "buildSources.kindGit": "Git",
  "buildSources.kindImage": "Docker イメージ",
  "buildSources.noMatchesTitle": "一致するビルドソースがありません",
  "buildSources.noMatchesDescription":
    "検索条件を変更するか、ソース種別フィルターを解除してください。",
  "buildSources.colName": "名前",
  "buildSources.colSource": "ソース",
  "buildSources.colLinkedServices": "リンク済みサービス",
  "buildSources.colProject": "プロジェクト",
  "buildSources.colUpdated": "更新日時",
  "buildSources.copyId": "ビルドソース ID をコピー",
  "buildSources.copied": "コピーしました",
  "buildSources.copyError": "コピーできませんでした",
  "buildSources.linkedServicesCount_other": "{count} サービス",
  "buildSources.workspaceScope": "ワークスペース",
  "buildSources.createTitle": "新しいビルドソース",
  "buildSources.createDescription":
    "複数のサービスからデプロイできる共有 Git リポジトリビルドまたは Docker イメージを設定します。",
  "buildSources.createSubmit": "ビルドソースを作成",
  "buildSources.createSuccess": "ビルドソース「{name}」を作成しました",
  "buildSources.createError":
    "ビルドソースを作成できませんでした。もう一度お試しください。",
  "buildSources.updateSuccess": "ビルドソース「{name}」を更新しました",
  "buildSources.updateError":
    "ビルドソースを更新できませんでした。もう一度お試しください。",
  "buildSources.deleteSuccess": "ビルドソース「{name}」を削除しました",
  "buildSources.deleteError":
    "ビルドソースを削除できませんでした。もう一度お試しください。",
  "buildSources.triggerBuildError":
    "ビルドを開始できませんでした。もう一度お試しください。",
  "buildSources.createPermissionDenied":
    "ビルドソースを作成するには、このワークスペースでの Developer または Admin 権限が必要です。",
  "buildSources.createBlockedSource":
    "続行するには Git リポジトリまたは Docker イメージを選択してください。",
  "buildSources.partiallyLinkedTitle":
    "ビルドソースは作成されましたが、一部サービスのリンクに失敗しました",
  "buildSources.partiallyLinkedDescription":
    "ビルドソース {id} は作成されましたが、選択したすべてのサービスをリンクできませんでした。",
  "buildSources.partiallyLinkedSucceeded": "リンク済み: {services}",
  "buildSources.partiallyLinkedFailed": "リンク失敗: {service}",
  "buildSources.fieldSource": "ソース",
  "buildSources.fieldSourceDescription":
    "連携済みの GitHub リポジトリ、公開 Git URL、または既存の Docker イメージを選択します。",
  "buildSources.fieldName": "名前",
  "buildSources.fieldNameDescription":
    "このワークスペース内で一意の名前を指定します。",
  "buildSources.fieldNamePlaceholder": "my-shared-api",
  "buildSources.errorNameTaken":
    "「{name}」という名前のビルドソースはこのワークスペースにすでに存在します。",
  "buildSources.errorNameRequired": "名前は必須です",
  "buildSources.errorBuildCommandRequired": "ビルドコマンドは必須です",
  "buildSources.fieldProject": "プロジェクト",
  "buildSources.fieldProjectDescription":
    "必要に応じてこのビルドソースを単一のプロジェクトに紐づけます。",
  "buildSources.fieldProjectNone": "なし（ワークスペース全体）",
  "buildSources.fieldRuntime": "ランタイム",
  "buildSources.fieldRuntimeDescription":
    "ネイティブランタイムまたは Docker を選択します。",
  "buildSources.fieldBranch": "ブランチ",
  "buildSources.fieldBranchDescription":
    "ビルド対象の Git ブランチです。未指定の場合はリポジトリのデフォルトブランチが使われます。",
  "buildSources.fieldGitRegistryDescription":
    "Docker ビルド中にプライベートベースイメージを取得するための任意認証情報です。",
  "buildSources.fieldEnvGroups": "ビルド時環境グループ",
  "buildSources.fieldEnvGroupsDescription":
    "ワークスペース単位の環境グループをビルド時にリンクします。特定環境に紐づくグループは選択できません。",
  "buildSources.fieldEnvGroupsEmpty":
    "利用可能なワークスペース単位の環境グループはありません。",
  "buildSources.linkServicesTitle": "既存サービスをリンク",
  "buildSources.linkServicesDescription":
    "既存の Web Service・Private Service・Background Worker・Cron Job を任意でリンクできます。Static Site はビルドソースを利用できません。",
  "buildSources.linkServicesEmpty":
    "このワークスペースにリンク可能なサービスはまだありません。",
  "buildSources.projectSectionTitle": "ビルドソース",
  "buildSources.projectLoadError":
    "このプロジェクトのビルドソースを読み込めませんでした。",
  "buildSources.projectEmptyDescription":
    "このプロジェクトに紐づくビルドソースはまだありません。",
  "buildSources.viewBuildSource": "ビルドソースを開く",
  "buildSources.detailTabsLabel": "ビルドソースのセクション",
  "buildSources.tabBuilds": "ビルド",
  "buildSources.tabServices": "サービス",
  "buildSources.tabEnvironment": "環境",
  "buildSources.tabSettings": "設定",
  "buildSources.triggerResultSkippedTitle_other":
    "{count} 件の連携サービスをスキップしました",
  "buildSources.skippedReasonSuspended": "一時停止中",
  "buildSources.buildStatusSucceeded": "成功",
  "buildSources.buildStatusFailed": "失敗",
  "buildSources.buildStatusCanceled": "キャンセル済み",
  "buildSources.buildStatusInProgress": "ビルド中",
  "buildSources.buildStatusCreated": "待機中",
  "buildSources.buildStatusUnknown": "不明",
  "buildSources.buildsEmptyTitle": "まだビルドがありません",
  "buildSources.buildsEmptyGitDescription":
    "手動でビルドを実行するか、対象ブランチにプッシュして最初の成果物を作成してください。",
  "buildSources.buildsEmptyImageDescription":
    "Docker イメージビルドソースは、連携サービスのデプロイ時にイメージリビジョンを記録します。",
  "buildSources.buildsRefreshError":
    "ビルド一覧を更新できませんでした。キャッシュ済みの結果を表示しています。",
  "buildSources.buildsLoadMore": "さらにビルドを読み込む",
  "buildSources.colBuildId": "ビルド ID",
  "buildSources.colStatus": "ステータス",
  "buildSources.colArtifact": "コミット / イメージ",
  "buildSources.colDuration": "所要時間",
  "buildSources.colDeploys": "デプロイ",
  "buildSources.colStarted": "開始日時",
  "buildSources.buildDeploysCount_other": "{count} 件のデプロイ",
  "buildSources.buildSkippedCount_other": "{count} 件スキップ",
  "buildSources.backToBuilds": "ビルド一覧へ戻る",
  "buildSources.copyBuildId": "ビルド ID をコピー",
  "buildSources.buildDetailSubtitle": "{name} のビルド",
  "buildSources.buildDetailRefreshError":
    "ビルド詳細を更新できませんでした。最後に読み込んだ状態を表示しています。",
  "buildSources.factStarted": "開始日時",
  "buildSources.factCommit": "コミット",
  "buildSources.copyImageReference": "イメージ参照をコピー",
  "buildSources.factArtifact": "成果物",
  "buildSources.imageBuildLogsNotice":
    "Docker イメージビルドソースは既存のイメージを再利用するため、ビルドログは生成されません。",
  "buildSources.servicesTabTitle": "連携サービス",
  "buildSources.servicesTabDescription":
    "このビルドソースに連携されたサービスは、ビルドで生成された成果物をデプロイします。",
  "buildSources.servicesEmptyTitle": "連携サービスがありません",
  "buildSources.servicesEmptyDescription":
    "既存の Web Service、Private Service、Background Worker、または Cron Job を連携して、このソースのビルドを共有できます。",
  "buildSources.autoDeployOn": "自動デプロイ ON",
  "buildSources.autoDeployOff": "自動デプロイ OFF",
  "buildSources.changeOrUnlinkSource": "ソースを変更",
  "buildSources.envImageUnsupportedTitle":
    "Docker イメージソースではビルド時環境を利用できません",
  "buildSources.envImageUnsupportedBody":
    "ビルド時の環境変数とシークレットファイルは Git ベースのビルドソースでのみ利用できます。",
  "buildSources.envSaveNote":
    "「保存のみ」は次回のビルドで変更を適用します。「保存して再ビルド」はすぐにビルドを開始します。",
  "buildSources.envVarsDescription":
    "このビルドソースのビルド時に利用されます。変更は次回のビルドから反映されます。",
  "buildSources.envVarsEmptyBody":
    "変数を追加すると、このビルドソースのビルドで使えます。",
  "buildSources.envVarsForbiddenBody":
    "このビルドソースの環境変数を表示する権限がありません。",
  "buildSources.secretFilesEmptyBody":
    "ファイルを追加すると、このビルドソースのビルドで読み取れます。",
  "buildSources.secretFilesForbiddenBody":
    "このビルドソースのシークレットファイルを表示する権限がありません。",
  "buildSources.secretFileDialogDescription":
    "次回のビルドから、このビルドソースのビルドはこのファイルを /etc/secrets で読み取れます。",
  "buildSources.secretFileDialogDescriptionDocker":
    "次回のビルドから、Docker ビルドのビルドコンテキストのルートにこのファイルが含まれます。イメージに含めないようにするには、.dockerignore に記載してください。",
  "buildSources.envGroupsPanelDescription":
    "ビルド時に連携するワークスペースレベルの環境グループです。変更はデプロイを行わずに次回ビルドから適用されます。",
  "buildSources.envGroupsNoneLinked":
    "このビルドソースに連携されている環境グループはありません。",
  "buildSources.settingsIdentityTitle": "ID とスコープ",
  "buildSources.settingsIdentityDescription":
    "このビルドソースの不変な識別子とスコープです。",
  "buildSources.settingsFieldId": "ビルドソース ID",
  "buildSources.settingsConfigTitle": "ビルド設定",
  "buildSources.settingsNoBuildNote":
    "設定を保存しても、ビルドは自動的に開始されません。",
  "buildSources.settingsFieldRepoUrl": "リポジトリ URL",
  "buildSources.settingsInvalidRepoUrl":
    "有効な Git リポジトリ URL を入力してください。",
  "buildSources.settingsInvalidImageUrl":
    "有効な Docker イメージ参照を入力してください。",
  "buildSources.settingsSaveButton": "変更を保存",
  "buildSources.settingsSaving": "保存中…",
  "buildSources.dangerZoneTitle": "危険な操作",
  "buildSources.dangerZoneDescription":
    "このビルドソースとビルド時設定を完全に削除します。この操作は取り消せません。",
  "buildSources.deleteBlockedTitle_other":
    "削除する前に {count} 件のサービスの連携を解除してください",
  "buildSources.deleteBlockedDescription":
    "サービスが参照している間はビルドソースを削除できません。まず各連携サービスを別のソースに切り替えてください：",
  "buildSources.deleteButton": "ビルドソースを削除",
  "buildSources.deleteConfirmTitle": "「{name}」を削除しますか？",
  "buildSources.deleteConfirmBody":
    "このビルドソースとビルド時環境が完全に削除されます。ビルド履歴や設定は復元できません。",
  "buildSources.deleteConfirmPrompt":
    "確認のため、以下に {phrase} と入力してください。",
  "buildSources.deleteConfirmButton": "ビルドソースを削除",
  "buildSources.rebuildAndDeploy": "再ビルドしてデプロイ",
  "buildSources.rebuildDialogDescription":
    "bex が {name} の最新のコミットを 1 回ビルドし、選択した各サービスにデプロイします。",
  "buildSources.linkedServicesLoading": "連携サービスを読み込み中",
  "buildSources.linkedColumnBuild": "ビルド",
  "buildSources.linkedThisService": "このサービス",
  "buildSources.linkedBuildsBehind_other": "{count} 件遅れ",
  "buildSources.linkedSelectService": "{name} にデプロイ",
  "buildSources.deployResultStarting": "開始中",
  "buildSources.deployResultStarted": "デプロイを開始しました",
  "buildSources.deployResultNotStarted": "開始されませんでした",
  "buildSources.deployResultQueued": "待機中",
  "buildSources.deployQueuedReason":
    "このサービスではデプロイが進行中です。ワークスペースの重複デプロイポリシーが「待機」のため、このデプロイは進行中のデプロイが終わると開始されます。",
  "buildSources.deployNotStartedSuspended":
    "このサービスは一時停止中のため、デプロイされませんでした。",
  "buildSources.deployNotStartedShutOff":
    "このサービスのデプロイは現在停止されているため、デプロイされませんでした。",
  "buildSources.deployNotStartedUnknown":
    "このサービスのデプロイを開始できませんでした。",
  "buildSources.deployBlockedResumeService":
    "ビルドをデプロイするには、このサービスを再開してください。",
  "buildSources.deployBlockedResumeCronJob":
    "ビルドをデプロイするには、この Cron Job を再開してください。",
  "buildSources.deployBlockedByPlatformService":
    "bex がこのサービスを一時停止したため、ビルドをデプロイできません。",
  "buildSources.deployBlockedByPlatformCronJob":
    "bex がこの Cron Job を一時停止したため、ビルドをデプロイできません。",
  "buildSources.deployBlockedSuspendedService":
    "このサービスは一時停止中のため、ビルドをデプロイできません。",
  "buildSources.deployBlockedSuspendedCronJob":
    "この Cron Job は一時停止中のため、ビルドをデプロイできません。",
  "buildSources.rebuildBuildError": "ビルドを開始できませんでした。",
  "buildSources.rebuildNotStarted_other":
    "{count} 件のデプロイが開始されませんでした。",
  "buildSources.linkedServicesLoadError":
    "このビルドソースに連携されたサービスを読み込めませんでした。",
  "buildSources.linkedServicesGone":
    "このビルドソースは存在しないか、表示する権限がありません。",
  "buildSources.rebuildSubmitNone": "サービスをデプロイ",
  "buildSources.rebuildSubmit_other": "{count} 件のサービスをデプロイ",
  "buildSources.rebuildSubmitting": "デプロイを開始中",
  "buildSources.rebuildStarted_other": "{count} 件のデプロイを開始しました",
  "buildSources.rebuildQueued_other":
    "{count} 件のデプロイを進行中のデプロイの後に待機させました",
  "buildSources.rebuildStartedAndQueued_other":
    "{started}を開始し、{count} 件を進行中のデプロイの後に待機させました",
  "buildSources.rebuildStartedCount_other": "{count} 件のデプロイ",
  "buildSources.linkServices": "サービスをリンク",
  "buildSources.linkCapReachedTooltip":
    "ビルドソースにリンクできるサービスは最大 {max} 件です。",
  "buildSources.linkServicesModalTitle": "サービスをリンク",
  "buildSources.linkServicesModalDescription":
    "「{name}」にリンクするサービスを選択してください。",
  "buildSources.linkServicesLoadError":
    "ワークスペースのサービスを読み込めませんでした。",
  "buildSources.linkServicesSearchPlaceholder": "サービスを検索…",
  "buildSources.linkTableSelectAll": "対象サービスをすべて選択",
  "buildSources.linkTableSelectService": "{name} を選択",
  "buildSources.linkTableService": "サービス",
  "buildSources.linkTableEnvironment": "環境",
  "buildSources.linkTableAutoDeploy": "自動デプロイ",
  "buildSources.linkTableAutoDeployOn": "オン",
  "buildSources.linkTableAutoDeployOff": "オフ",
  "buildSources.linkServicesNoEligible": "リンク可能なサービスがありません。",
  "buildSources.linkServicesNoSearchResults": "一致するサービスがありません。",
  "buildSources.linkNotSeeingService": "サービスが表示されませんか？ {summary}",
  "buildSources.ineligibleAlreadyLinkedThis": "このビルドソースにリンク済み",
  "buildSources.ineligibleAlreadyLinkedOther": "別のビルドソースにリンク済み",
  "buildSources.ineligibleDifferentProject": "別のプロジェクトに所属",
  "buildSources.ineligibleNotInProject": "プロジェクトに未所属",
  "buildSources.ineligibleDifferentRuntime":
    "このビルドソースとは異なるランタイムを使用",
  "buildSources.ineligibleNoStartCommand": "起動コマンドがありません",
  "buildSources.ineligibleStaticSite":
    "静的サイトはビルドソースにリンクできません",
  "buildSources.ineligibleNoPermission":
    "このサービスを変更する権限がありません",
  "buildSources.linkProtectedEnvWarning":
    "ビルドソースは保護された環境の制御外にあります。このソースにアクセスできる人は {environments} にデプロイされる内容に影響を与えられます。",
  "buildSources.linkFooterDeploy_other":
    "{count} 件のサービスがすぐにデプロイされます",
  "buildSources.linkFooterDeployNone":
    "すぐにデプロイされるサービスはありません",
  "buildSources.linkServicesSubmit_other": "{count} 件のサービスをリンク",
  "buildSources.linkBatchLinked_other": "{count} 件のサービスをリンクしました",
  "buildSources.linkBatchDeploying_other": "{count} 件デプロイ中",
  "buildSources.linkBatchAutoDeployOff_other": "{count} 件は自動デプロイがオフ",
  "buildSources.linkBatchSuspended_other": "{count} 件は一時停止中",
  "buildSources.linkBatchFailedTitle_other":
    "{count} 件のサービスをリンクできませんでした",
  "buildSources.manualBuild": "手動ビルド",
  "buildSources.buildLatestCommit": "最新のコミットをビルド",
  "buildSources.buildSpecificCommit": "特定のコミットをビルド",
  "buildSources.clearCacheAndBuild": "ビルドキャッシュをクリアしてビルド",
  "buildSources.buildCommitDescription":
    "任意のブランチからコミットを選択します。次に、デプロイ先の連携サービスを選択します。",
  "buildSources.buildCommitClearCache": "ビルドキャッシュをクリア",
  "buildSources.buildNext": "次へ",
  "buildSources.buildBack": "戻る",
  "buildSources.buildCommitServicesDescription":
    "bex が {name} のコミット {commit} を 1 回ビルドし、選択した各サービスにデプロイします。",
  "buildSources.clearCacheServicesDescription":
    "bex がビルドキャッシュをクリアし、{name} の最新のコミットを 1 回ビルドして、選択した各サービスにデプロイします。",
  "buildSources.buildAndDeploySubmit_other":
    "ビルドして {count} 件のサービスにデプロイ",
  "buildSources.buildCommitSubmit": "コミットをビルド",
  "buildSources.buildSubmit": "ビルド",
  "buildSources.buildSubmittingBuild": "ビルドを開始中",
  "buildSources.commitsTitle": "コミット",
  "buildSources.commitsSearchPlaceholder": "コミットを検索…",
  "buildSources.commitsLoading": "コミットを読み込み中",
  "buildSources.commitsLoadErrorTitle": "コミットを読み込めませんでした",
  "buildSources.commitsLoadErrorBody":
    "問題が発生しました。もう一度お試しください。",
  "buildSources.commitsProviderErrorBody":
    "{branch} のコミットを Git プロバイダーから取得できませんでした。もう一度お試しください。",
  "buildSources.commitsEmptyTitle": "コミットが見つかりません",
  "buildSources.commitsEmptyBody":
    "{branch} の最近のコミットがここに表示されます。",
  "buildSources.linkedTitle": "連携サービス",
  "buildSources.linkedSearchPlaceholder": "サービスを検索…",
  "buildSources.linkedColService": "サービス",
  "buildSources.linkedColTrigger": "トリガー",
  "buildSources.linkedColDeployed": "デプロイ日時",
  "buildSources.linkedEmptyTitle": "連携サービスがありません",
  "buildSources.linkedEmptyBody":
    "このビルドをデプロイしたサービスがここに表示されます。",
  "buildSources.linkedTriggerManual": "手動",
  "buildSources.linkedTriggerAutoDeploy": "自動デプロイ",
  "buildSources.linkedTriggerApi": "API",
  "buildSources.linkedTriggerDeployHook": "Deploy Hook",
  "buildSources.linkedTriggerFirstDeploy": "初回デプロイ",
  "buildSources.linkedTriggerRollback": "ロールバック",
  "buildSources.linkedTriggerEnvUpdated": "環境を更新",
  "buildSources.linkedTriggerConfigUpdated": "設定を更新",
  "buildSources.linkedTriggerMaintenance": "メンテナンス",
  "buildSources.linkedTriggerBlueprint": "Blueprint",
  "buildSources.linkedTriggerResumed": "再開",
  "buildSources.deployNoBuilds":
    "このビルドソースにはデプロイできるビルドがありません。",
  "buildSources.deployLatestInProgress": "最新のビルドはまだ進行中です。",
  "buildSources.deployLatestUnavailable":
    "最新のビルドはデプロイできません。代わりに特定のビルドをデプロイしてください。",
  "buildSources.deployBuildToServiceBody":
    "{name} に特定のビルドをデプロイします。",
  "buildSources.deployingBuildToast": "{name} にビルドをデプロイしています。",
  "buildSources.deployingBuildView": "デプロイを表示",
};

export default jaBuildSources;
