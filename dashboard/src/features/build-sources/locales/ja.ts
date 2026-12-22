import type { TranslationEntry } from "@/i18n";

const jaBuildSources: Record<string, TranslationEntry> = {
  "buildSources.pageTitle": {
    message: "ビルドソース",
    description: "Title of the Build Sources list page",
  },
  "buildSources.pageDescription": {
    message:
      "Git リポジトリまたは Docker イメージから一度ビルドし、複数のサービスにデプロイできます。",
    description: "Subtitle of the Build Sources list page",
  },
  "buildSources.resourceType": {
    message: "ビルドソース",
    description: "Singular resource type label shown in global search results",
  },
  "buildSources.newButton": {
    message: "新しいビルドソース",
    description: "Primary CTA button to create a new Build Source",
  },
  "buildSources.backToList": {
    message: "ビルドソース一覧に戻る",
    description: "Back button label returning to /build-sources",
  },
  "buildSources.viewAll": {
    message: "すべて表示",
    description: "Link from Project Overview Build Sources section to /build-sources",
  },
  "buildSources.viewBuildSources": {
    message: "ビルドソースを表示",
    description: "Button in partial-link alert navigating to /build-sources",
  },
  "buildSources.emptyTitle": {
    message: "ビルドソースはまだありません",
    description: "Empty state heading when the workspace has no build sources",
  },
  "buildSources.emptyDescription": {
    message:
      "ビルドソースを作成すると、Web Service・Private Service・Background Worker・Cron Job 間で 1 つの Git ビルドや Docker イメージを共有できます。",
    description: "Empty state explanation on /build-sources",
  },
  "buildSources.refreshError": {
    message:
      "ビルドソースを更新できませんでした。キャッシュ済みの結果を表示しています。",
    description: "Inline error banner when a background refresh fails over cached rows",
  },
  "buildSources.searchPlaceholder": {
    message: "名前、リポジトリ、イメージ、またはプロジェクトで検索…",
    description: "Placeholder for the /build-sources search input",
  },
  "buildSources.searchLabel": {
    message: "ビルドソースを検索",
    description: "Accessible label for the /build-sources search input",
  },
  "buildSources.resetFilters": {
    message: "フィルターをリセット",
    description: "Button to clear active search and kind filters on /build-sources",
  },
  "buildSources.filterKindLabel": {
    message: "ソース種別で絞り込む",
    description: "Accessible label for the source-kind filter button group",
  },
  "buildSources.filterAll": {
    message: "すべて",
    description: "Filter button showing both Git and Docker image build sources",
  },
  "buildSources.kindGit": {
    message: "Git",
    description: "Source kind badge and filter label for Git-backed build sources",
  },
  "buildSources.kindImage": {
    message: "Docker イメージ",
    description: "Source kind badge and filter label for Docker-image-backed build sources",
  },
  "buildSources.noMatchesTitle": {
    message: "一致するビルドソースがありません",
    description: "Heading when search or kind filter matches zero build sources",
  },
  "buildSources.noMatchesDescription": {
    message: "検索条件を変更するか、ソース種別フィルターを解除してください。",
    description: "Body copy when search or kind filter matches zero build sources",
  },
  "buildSources.colName": {
    message: "名前",
    description: "Table column header for Build Source name",
  },
  "buildSources.colSource": {
    message: "ソース",
    description: "Table column header for Git repo/branch or Docker image",
  },
  "buildSources.colLinkedServices": {
    message: "リンク済みサービス",
    description: "Table column header for linked service count",
  },
  "buildSources.colProject": {
    message: "プロジェクト",
    description: "Table column header for optional project scope",
  },
  "buildSources.colUpdated": {
    message: "更新日時",
    description: "Table column header for last updated timestamp",
  },
  "buildSources.copyId": {
    message: "ビルドソース ID をコピー",
    description: "Accessible label for copying a bds- ID",
  },
  "buildSources.copied": {
    message: "コピーしました",
    description: "Copy button confirmation tooltip",
  },
  "buildSources.copyError": {
    message: "コピーできませんでした",
    description: "Copy button failure tooltip",
  },
  "buildSources.linkedServicesCount_other": {
    message: "{count} サービス",
    description: "Count of services linked to a build source",
  },
  "buildSources.workspaceScope": {
    message: "ワークスペース",
    description: "Label when a build source is workspace-wide (not scoped to a project)",
  },
  "buildSources.createTitle": {
    message: "新しいビルドソース",
    description: "Page heading of /build-sources/new",
  },
  "buildSources.createDescription": {
    message:
      "複数のサービスからデプロイできる共有 Git リポジトリビルドまたは Docker イメージを設定します。",
    description: "Subtitle of /build-sources/new",
  },
  "buildSources.createSubmit": {
    message: "ビルドソースを作成",
    description: "Submit button label on /build-sources/new",
  },
  "buildSources.createSuccess": {
    message: "ビルドソース「{name}」を作成しました",
    description: "Toast shown after creating a Build Source",
  },
  "buildSources.createError": {
    message: "ビルドソースを作成できませんでした。もう一度お試しください。",
    description: "Fallback error toast when createBuildSource fails",
  },
  "buildSources.updateSuccess": {
    message: "ビルドソース「{name}」を更新しました",
    description: "Toast shown after updating a Build Source",
  },
  "buildSources.updateError": {
    message: "ビルドソースを更新できませんでした。もう一度お試しください。",
    description: "Fallback error toast when updateBuildSource fails",
  },
  "buildSources.deleteSuccess": {
    message: "ビルドソース「{name}」を削除しました",
    description: "Toast shown after deleting a Build Source",
  },
  "buildSources.deleteError": {
    message: "ビルドソースを削除できませんでした。もう一度お試しください。",
    description: "Fallback error toast when deleteBuildSource fails",
  },
  "buildSources.triggerBuildError": {
    message: "ビルドを開始できませんでした。もう一度お試しください。",
    description: "Fallback error toast when triggerBuild fails",
  },
  "buildSources.createPermissionDenied": {
    message:
      "ビルドソースを作成するには、このワークスペースでの Developer または Admin 権限が必要です。",
    description: "Read-only notice shown on /build-sources/new when can_create is false",
  },
  "buildSources.createBlockedSource": {
    message: "続行するには Git リポジトリまたは Docker イメージを選択してください。",
    description: "Action bar hint while no source is selected",
  },
  "buildSources.partiallyLinkedTitle": {
    message: "ビルドソースは作成されましたが、一部サービスのリンクに失敗しました",
    description: "Alert heading when createBuildSource returns 409 BUILD_SOURCE_PARTIALLY_LINKED",
  },
  "buildSources.partiallyLinkedDescription": {
    message:
      "ビルドソース {id} は作成されましたが、選択したすべてのサービスをリンクできませんでした。",
    description: "Alert summary naming the newly created bds- ID on partial link conflict",
  },
  "buildSources.partiallyLinkedSucceeded": {
    message: "リンク済み: {services}",
    description: "List of services that were successfully linked before the conflict",
  },
  "buildSources.partiallyLinkedFailed": {
    message: "リンク失敗: {service}",
    description: "The service whose link failed during create",
  },
  "buildSources.fieldSource": {
    message: "ソース",
    description: "Create form label for Git repository vs Docker image picker",
  },
  "buildSources.fieldSourceDescription": {
    message:
      "連携済みの GitHub リポジトリ、公開 Git URL、または既存の Docker イメージを選択します。",
    description: "Help text for the source picker row on /build-sources/new",
  },
  "buildSources.fieldName": {
    message: "名前",
    description: "Create form label for Build Source name",
  },
  "buildSources.fieldNameDescription": {
    message: "このワークスペース内で一意の名前を指定します。",
    description: "Help text for Build Source name",
  },
  "buildSources.fieldNamePlaceholder": {
    message: "my-shared-api",
    description: "Placeholder for Build Source name input",
  },
  "buildSources.errorNameTaken": {
    message: "「{name}」という名前のビルドソースはこのワークスペースにすでに存在します。",
    description: "Inline error when BUILD_SOURCE_NAME_TAKEN is returned",
  },
  "buildSources.fieldProject": {
    message: "プロジェクト",
    description: "Create form label for optional Project scope",
  },
  "buildSources.fieldProjectDescription": {
    message: "必要に応じてこのビルドソースを単一のプロジェクトに紐づけます。",
    description: "Help text for optional Project selector",
  },
  "buildSources.fieldProjectNone": {
    message: "なし（ワークスペース全体）",
    description: "Option leaving the build source unscoped at workspace level",
  },
  "buildSources.fieldRuntime": {
    message: "ランタイム",
    description: "Create form label for Git build source runtime",
  },
  "buildSources.fieldRuntimeDescription": {
    message: "ネイティブランタイムまたは Docker を選択します。",
    description: "Help text for Git build source runtime selector",
  },
  "buildSources.fieldBranch": {
    message: "ブランチ",
    description: "Create form label for Git branch",
  },
  "buildSources.fieldBranchDescription": {
    message:
      "ビルド対象の Git ブランチです。未指定の場合はリポジトリのデフォルトブランチが使われます。",
    description: "Help text for Git branch input",
  },
  "buildSources.fieldGitRegistryDescription": {
    message: "Docker ビルド中にプライベートベースイメージを取得するための任意認証情報です。",
    description: "Help text for registry credential on Docker Git build sources",
  },
  "buildSources.fieldEnvGroups": {
    message: "ビルド時環境グループ",
    description: "Label for selecting workspace env groups in build-time environment",
  },
  "buildSources.fieldEnvGroupsDescription": {
    message:
      "ワークスペース単位の環境グループをビルド時にリンクします。特定環境に紐づくグループは選択できません。",
    description: "Help text for build-time env group checkboxes",
  },
  "buildSources.fieldEnvGroupsEmpty": {
    message: "利用可能なワークスペース単位の環境グループはありません。",
    description: "Empty message when no workspace-level env groups exist",
  },
  "buildSources.linkServicesTitle": {
    message: "既存サービスをリンク",
    description: "Section heading for optional initial serviceIds linking",
  },
  "buildSources.linkServicesDescription": {
    message:
      "既存の Web Service・Private Service・Background Worker・Cron Job を任意でリンクできます。Static Site はビルドソースを利用できません。",
    description: "Section description for optional initial serviceIds linking",
  },
  "buildSources.linkServicesEmpty": {
    message: "このワークスペースにリンク可能なサービスはまだありません。",
    description: "Empty message when workspace has no linkable services",
  },
  "buildSources.projectSectionTitle": {
    message: "ビルドソース",
    description: "Heading of the Build Sources section on Project Overview",
  },
  "buildSources.projectLoadError": {
    message: "このプロジェクトのビルドソースを読み込めませんでした。",
    description: "Error text inside Project Overview Build Sources section",
  },
  "buildSources.projectEmptyDescription": {
    message: "このプロジェクトに紐づくビルドソースはまだありません。",
    description: "Empty state text inside Project Overview Build Sources section",
  },
  "buildSources.viewBuildSource": {
    message: "ビルドソースを開く",
    description: "Button navigating to a newly created Build Source detail page",
  },
  "buildSources.detailTabsLabel": {
    message: "ビルドソースのセクション",
    description: "Accessible label for the Build Source detail tab navigation",
  },
  "buildSources.tabBuilds": {
    message: "ビルド",
    description: "Tab label for Build Source build history",
  },
  "buildSources.tabServices": {
    message: "サービス",
    description: "Tab label for Build Source linked services",
  },
  "buildSources.tabEnvironment": {
    message: "環境",
    description: "Tab label for Build Source build-time environment",
  },
  "buildSources.tabSettings": {
    message: "設定",
    description: "Tab label for Build Source settings and danger zone",
  },
  "buildSources.triggerResultSkippedTitle_other": {
    message: "{count} 件の連携サービスをスキップしました",
    description: "Plural alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.skippedReasonSuspended": {
    message: "一時停止中",
    description: "Badge label when a service was skipped because it is suspended",
  },
  "buildSources.buildStatusSucceeded": {
    message: "成功",
    description: "Build status badge for succeeded builds",
  },
  "buildSources.buildStatusFailed": {
    message: "失敗",
    description: "Build status badge for failed builds",
  },
  "buildSources.buildStatusCanceled": {
    message: "キャンセル済み",
    description: "Build status badge for canceled builds",
  },
  "buildSources.buildStatusInProgress": {
    message: "ビルド中",
    description: "Build status badge for in-progress builds",
  },
  "buildSources.buildStatusCreated": {
    message: "待機中",
    description: "Build status badge for newly queued builds",
  },
  "buildSources.buildStatusUnknown": {
    message: "不明",
    description: "Fallback build status badge",
  },
  "buildSources.buildsEmptyTitle": {
    message: "まだビルドがありません",
    description: "Empty state heading on the Builds tab",
  },
  "buildSources.buildsEmptyGitDescription": {
    message: "手動でビルドを実行するか、対象ブランチにプッシュして最初の成果物を作成してください。",
    description: "Empty state description on Builds tab for Git build sources",
  },
  "buildSources.buildsEmptyImageDescription": {
    message: "Docker イメージビルドソースは、連携サービスのデプロイ時にイメージリビジョンを記録します。",
    description: "Empty state description on Builds tab for image build sources",
  },
  "buildSources.buildsRefreshError": {
    message: "ビルド一覧を更新できませんでした。キャッシュ済みの結果を表示しています。",
    description: "Inline error banner when polling builds fails over cached rows",
  },
  "buildSources.buildsLoadMore": {
    message: "さらにビルドを読み込む",
    description: "Pagination button loading older builds",
  },
  "buildSources.colBuildId": {
    message: "ビルド ID",
    description: "Table header for build ID column",
  },
  "buildSources.colStatus": {
    message: "ステータス",
    description: "Table header for build status column",
  },
  "buildSources.colArtifact": {
    message: "コミット / イメージ",
    description: "Table header for commit SHA or image digest column",
  },
  "buildSources.colDuration": {
    message: "所要時間",
    description: "Table header for build duration column",
  },
  "buildSources.colDeploys": {
    message: "デプロイ",
    description: "Table header for fan-out deploys count column",
  },
  "buildSources.colStarted": {
    message: "開始日時",
    description: "Table header for build start timestamp column",
  },
  "buildSources.buildDeploysCount_other": {
    message: "{count} 件のデプロイ",
    description: "Plural badge count of fan-out deploys on a build",
  },
  "buildSources.buildSkippedCount_other": {
    message: "{count} 件スキップ",
    description: "Plural badge count of skipped services on a build",
  },
  "buildSources.backToBuilds": {
    message: "ビルド一覧へ戻る",
    description: "Back link from Build Detail to the Builds tab",
  },
  "buildSources.copyBuildId": {
    message: "ビルド ID をコピー",
    description: "Accessible label for copying a bld- ID",
  },
  "buildSources.buildDetailSubtitle": {
    message: "{name} のビルド",
    description: "Subtitle under the bld- ID on Build Detail",
  },
  "buildSources.buildDetailRefreshError": {
    message: "ビルド詳細を更新できませんでした。最後に読み込んだ状態を表示しています。",
    description: "Inline error banner when build detail polling fails",
  },
  "buildSources.factStarted": {
    message: "開始日時",
    description: "Fact label for build start timestamp",
  },
  "buildSources.factCommit": {
    message: "コミット",
    description: "Fact label for build commit SHA",
  },
  "buildSources.copyImageReference": {
    message: "イメージ参照をコピー",
    description: "Accessible name for copying the full built image reference",
  },
  "buildSources.factArtifact": {
    message: "成果物",
    description: "Fact label for built image reference and digest",
  },
  "buildSources.imageBuildLogsNotice": {
    message: "Docker イメージビルドソースは既存のイメージを再利用するため、ビルドログは生成されません。",
    description: "Notice shown on Build Detail for image-backed build sources",
  },
  "buildSources.servicesTabTitle": {
    message: "連携サービス",
    description: "Heading of the Linked Services tab",
  },
  "buildSources.servicesTabDescription": {
    message: "このビルドソースに連携されたサービスは、ビルドで生成された成果物をデプロイします。",
    description: "Description of the Linked Services tab",
  },
  "buildSources.linkExistingService": {
    message: "既存サービスを連携",
    description: "Button opening the Link Existing Service dialog",
  },
  "buildSources.servicesEmptyTitle": {
    message: "連携サービスがありません",
    description: "Empty state heading on Linked Services tab",
  },
  "buildSources.servicesEmptyDescription": {
    message: "既存の Web Service、Private Service、Background Worker、または Cron Job を連携して、このソースのビルドを共有できます。",
    description: "Empty state description on Linked Services tab",
  },
  "buildSources.autoDeployOn": {
    message: "自動デプロイ ON",
    description: "Badge indicating a linked service auto-deploys new builds",
  },
  "buildSources.autoDeployOff": {
    message: "自動デプロイ OFF",
    description: "Badge indicating a linked service requires manual deploys",
  },
  "buildSources.changeOrUnlinkSource": {
    message: "ソースを変更",
    description: "Link to a service's settings page to switch or unlink its source",
  },
  "buildSources.linkDialogTitle": {
    message: "既存サービスを連携",
    description: "Heading of the Link Existing Service dialog",
  },
  "buildSources.linkDialogDescription": {
    message: "ワークスペース内の既存サービスを「{name}」に連携します。連携はデプロイを開始せずに保存されます。",
    description: "Description of the Link Existing Service dialog",
  },
  "buildSources.linkDialogNoEligible": {
    message: "このワークスペースの対象サービスはすべて連携済みか、まだ存在しません。",
    description: "Message when no linkable unlinked services exist",
  },
  "buildSources.linkDialogServiceLabel": {
    message: "サービス",
    description: "Select label in Link Existing Service dialog",
  },
  "buildSources.linkDialogServicePlaceholder": {
    message: "サービスを選択…",
    description: "Select placeholder in Link Existing Service dialog",
  },
  "buildSources.linkDialogStartCommandHint": {
    message: "ネイティブランタイムのビルドソースでは、サービスの起動コマンドが必須です。",
    description: "Help text for startCommand input in Link Existing Service dialog",
  },
  "buildSources.linkDialogSubmit": {
    message: "サービスを連携",
    description: "Submit button label in Link Existing Service dialog",
  },
  "buildSources.envImageUnsupportedTitle": {
    message: "Docker イメージソースではビルド時環境を利用できません",
    description: "Fallback heading if an image build source visits /environment",
  },
  "buildSources.envImageUnsupportedBody": {
    message: "ビルド時の環境変数とシークレットファイルは Git ベースのビルドソースでのみ利用できます。",
    description: "Fallback body if an image build source visits /environment",
  },
  "buildSources.envSaveNote": {
    message: "「保存のみ」は次回のビルドで変更を適用します。「保存して再ビルド」はすぐにビルドを開始します。",
    description: "Top note on Build-time Environment tab: what its two save choices do (w1/m700)",
  },
  "buildSources.envVarsDescription": {
    message: "このビルドソースのビルド時に利用されます。変更は次回のビルドから反映されます。",
    description: "Environment Variables card description on Build-time Environment tab",
  },
  "buildSources.envGroupsPanelDescription": {
    message: "ビルド時に連携するワークスペースレベルの環境グループです。変更はデプロイを行わずに次回ビルドから適用されます。",
    description: "Environment Groups card description on Build-time Environment tab",
  },
  "buildSources.envGroupsNoneLinked": {
    message: "このビルドソースに連携されている環境グループはありません。",
    description: "Empty state when no env groups are linked to a build source",
  },
  "buildSources.settingsIdentityTitle": {
    message: "ID とスコープ",
    description: "Heading of read-only identity card on Settings tab",
  },
  "buildSources.settingsIdentityDescription": {
    message: "このビルドソースの不変な識別子とスコープです。",
    description: "Description of read-only identity card on Settings tab",
  },
  "buildSources.settingsFieldId": {
    message: "ビルドソース ID",
    description: "Label for read-only bds- ID field on Settings tab",
  },
  "buildSources.settingsConfigTitle": {
    message: "ビルド設定",
    description: "Heading of editable settings card on Settings tab",
  },
  "buildSources.settingsNoBuildNote": {
    message: "設定を保存しても、ビルドは自動的に開始されません。",
    description: "Inline note explaining Settings edits do not rebuild",
  },
  "buildSources.settingsFieldRepoUrl": {
    message: "リポジトリ URL",
    description: "Input label for Git repository URL on Settings tab",
  },
  "buildSources.settingsInvalidRepoUrl": {
    message: "有効な Git リポジトリ URL を入力してください。",
    description: "Validation error for malformed repo URL on Settings tab",
  },
  "buildSources.settingsInvalidImageUrl": {
    message: "有効な Docker イメージ参照を入力してください。",
    description: "Validation error for malformed image URL on Settings tab",
  },
  "buildSources.settingsSaveButton": {
    message: "変更を保存",
    description: "Submit button label on Settings tab",
  },
  "buildSources.settingsSaving": {
    message: "保存中…",
    description: "Submit button label while updateBuildSource is in flight",
  },
  "buildSources.dangerZoneTitle": {
    message: "危険な操作",
    description: "Heading of Delete Build Source card on Settings tab",
  },
  "buildSources.dangerZoneDescription": {
    message: "このビルドソースとビルド時設定を完全に削除します。この操作は取り消せません。",
    description: "Description of Delete Build Source card",
  },
  "buildSources.deleteBlockedTitle_other": {
    message: "削除する前に {count} 件のサービスの連携を解除してください",
    description: "Plural alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedDescription": {
    message: "サービスが参照している間はビルドソースを削除できません。まず各連携サービスを別のソースに切り替えてください：",
    description: "Explanation under delete-blocked alert",
  },
  "buildSources.deleteButton": {
    message: "ビルドソースを削除",
    description: "Destructive button opening the delete confirmation dialog",
  },
  "buildSources.deleteConfirmTitle": {
    message: "「{name}」を削除しますか？",
    description: "Title of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmBody": {
    message: "このビルドソースとビルド時環境が完全に削除されます。ビルド履歴や設定は復元できません。",
    description: "Body of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmPrompt": {
    message: "確認のため、以下に {phrase} と入力してください。",
    description: "Sudo command prompt inside Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmButton": {
    message: "ビルドソースを削除",
    description: "Confirm action label inside Delete Build Source confirmation dialog",
  },
  "buildSources.rebuildAndDeploy": {
    message: "再ビルドしてデプロイ",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the dialog's title, and the button on a failed build's deploy page that opens it",
  },
  "buildSources.rebuildDialogDescription": {
    message: "bex が {name} の最新のコミットを 1 回ビルドし、選択した各サービスにデプロイします。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): what the dialog does; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.linkedServicesLoading": {
    message: "連携サービスを読み込み中",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of the linked services table while its rows load",
  },
  "buildSources.linkedColumnBuild": {
    message: "ビルド",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): column heading for the build each linked service runs now",
  },
  "buildSources.linkedThisService": {
    message: "このサービス",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside the name of the service whose deploy page opened the dialog",
  },
  "buildSources.linkedBuildsBehind_other": {
    message: "{count} 件遅れ",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedSelectService": {
    message: "{name} にデプロイ",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of a linked service's checkbox; {name} is the service's name",
  },
  "buildSources.deployResultStarting": {
    message: "開始中",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a selected service's status while the build and its deploys are being started",
  },
  "buildSources.deployResultStarted": {
    message: "デプロイを開始しました",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status once its deploy was started",
  },
  "buildSources.deployResultNotStarted": {
    message: "開始されませんでした",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status when its deploy was not started; the reason is in its tooltip",
  },
  "buildSources.deployResultQueued": {
    message: "待機中",
    description: "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): a service's status when its deploy waits behind one in progress; the reason is in its tooltip",
  },
  "buildSources.deployQueuedReason": {
    message: "このサービスではデプロイが進行中です。ワークスペースの重複デプロイポリシーが「待機」のため、このデプロイは進行中のデプロイが終わると開始されます。",
    description: "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): tooltip on a queued service's status, why its deploy waits",
  },
  "buildSources.deployNotStartedSuspended": {
    message: "このサービスは一時停止中のため、デプロイされませんでした。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the build skipped it as suspended",
  },
  "buildSources.deployNotStartedShutOff": {
    message: "このサービスのデプロイは現在停止されているため、デプロイされませんでした。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when its deploys are shut off (Render's DEPLOYS_SHUT_OFF)",
  },
  "buildSources.deployNotStartedUnknown": {
    message: "このサービスのデプロイを開始できませんでした。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the answer gives no reason",
  },
  "buildSources.deployBlockedResumeService": {
    message: "ビルドをデプロイするには、このサービスを再開してください。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service its owner suspended",
  },
  "buildSources.deployBlockedResumeCronJob": {
    message: "ビルドをデプロイするには、この Cron Job を再開してください。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job its owner suspended",
  },
  "buildSources.deployBlockedByPlatformService": {
    message: "bex がこのサービスを一時停止したため、ビルドをデプロイできません。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedByPlatformCronJob": {
    message: "bex がこの Cron Job を一時停止したため、ビルドをデプロイできません。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedSuspendedService": {
    message: "このサービスは一時停止中のため、ビルドをデプロイできません。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended service, when nothing says who suspended it",
  },
  "buildSources.deployBlockedSuspendedCronJob": {
    message: "この Cron Job は一時停止中のため、ビルドをデプロイできません。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended cron job, when nothing says who suspended it",
  },
  "buildSources.rebuildBuildError": {
    message: "ビルドを開始できませんでした。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the build could not be started and the server gave no reason worth showing",
  },
  "buildSources.rebuildNotStarted_other": {
    message: "{count} 件のデプロイが開始されませんでした。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.linkedServicesLoadError": {
    message: "このビルドソースに連携されたサービスを読み込めませんでした。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the linked services could not be read, beside Try again",
  },
  "buildSources.linkedServicesGone": {
    message: "このビルドソースは存在しないか、表示する権限がありません。",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the Build Source was deleted or the member may not read it",
  },
  "buildSources.rebuildSubmitNone": {
    message: "サービスをデプロイ",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the disabled submit button when no service is selected",
  },
  "buildSources.rebuildSubmit_other": {
    message: "{count} 件のサービスをデプロイ",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmitting": {
    message: "デプロイを開始中",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button while the build and its deploys are being started",
  },
  "buildSources.rebuildStarted_other": {
    message: "{count} 件のデプロイを開始しました",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildQueued_other": {
    message: "{count} 件のデプロイを進行中のデプロイの後に待機させました",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildStartedAndQueued_other": {
    message: "{started}を開始し、{count} 件を進行中のデプロイの後に待機させました",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedCount_other": {
    message: "{count} 件のデプロイ",
    description: "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.linkServices": {
    message: "サービスをリンク",
    description: "Button opening Render's multi-select Link services modal on the Build Source Services tab (w36/m838)",
  },
  "buildSources.linkCapReachedTooltip": {
    message: "ビルドソースにリンクできるサービスは最大 {max} 件です。",
    description: "Tooltip when a Build Source has reached Render's 150-linked-services limit",
  },
  "buildSources.linkServicesModalTitle": {
    message: "サービスをリンク",
    description: "Heading of the Build Source Link services modal",
  },
  "buildSources.linkServicesModalDescription": {
    message: "「{name}」にリンクするサービスを選択してください。",
    description: "Description of the Build Source Link services modal",
  },
  "buildSources.linkServicesLoadError": {
    message: "ワークスペースのサービスを読み込めませんでした。",
    description: "Error alert when the Link services modal fails to load workspace services",
  },
  "buildSources.linkServicesSearchPlaceholder": {
    message: "サービスを検索…",
    description: "Search input placeholder in the Build Source Link services modal",
  },
  "buildSources.linkServicesClearSearch": {
    message: "検索をクリア",
    description: "Accessible label for the button that clears the Link services search box",
  },
  "buildSources.linkTableSelectAll": {
    message: "対象サービスをすべて選択",
    description: "Accessible label for the header checkbox in the Link services table",
  },
  "buildSources.linkTableSelectService": {
    message: "{name} を選択",
    description: "Accessible label for a service row checkbox in the Link services table",
  },
  "buildSources.linkTableService": {
    message: "サービス",
    description: "Service column header in the Link services modal table",
  },
  "buildSources.linkTableEnvironment": {
    message: "環境",
    description: "Environment column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeploy": {
    message: "自動デプロイ",
    description: "Auto-deploy column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOn": {
    message: "オン",
    description: "Auto-deploy enabled badge in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOff": {
    message: "オフ",
    description: "Auto-deploy disabled badge in the Link services modal table",
  },
  "buildSources.linkServicesNoEligible": {
    message: "リンク可能なサービスがありません。",
    description: "Empty state in the unsearched Link services modal when no eligible services exist",
  },
  "buildSources.linkServicesNoSearchResults": {
    message: "一致するサービスがありません。",
    description: "Empty state when search matches no services in the Link services modal",
  },
  "buildSources.linkNotSeeingService": {
    message: "サービスが表示されませんか？ {summary}",
    description: "Summary sentence below the unsearched Link services table counting ineligible service reasons",
  },
  "buildSources.ineligibleAlreadyLinkedThis": {
    message: "このビルドソースにリンク済み",
    description: "Ineligibility reason when a service is already linked to the current Build Source",
  },
  "buildSources.ineligibleAlreadyLinkedOther": {
    message: "別のビルドソースにリンク済み",
    description: "Ineligibility reason when a service is already linked to another Build Source",
  },
  "buildSources.ineligibleDifferentProject": {
    message: "別のプロジェクトに所属",
    description: "Ineligibility reason when a service belongs to a different project than a project-scoped Build Source",
  },
  "buildSources.ineligibleNotInProject": {
    message: "プロジェクトに未所属",
    description: "Ineligibility reason when a service is not in any project while the Build Source is project-scoped",
  },
  "buildSources.ineligibleDifferentRuntime": {
    message: "このビルドソースとは異なるランタイムを使用",
    description: "Ineligibility reason when a service's runtime is incompatible with the Build Source's runtime",
  },
  "buildSources.ineligibleNoStartCommand": {
    message: "起動コマンドがありません",
    description: "Ineligibility reason when a service has no start command for a native Git Build Source",
  },
  "buildSources.ineligibleStaticSite": {
    message: "静的サイトはビルドソースにリンクできません",
    description: "Ineligibility reason for static site services in the Link services modal",
  },
  "buildSources.ineligibleNoPermission": {
    message: "このサービスを変更する権限がありません",
    description: "Ineligibility reason when the caller lacks permission to modify a service (including non-Admins on a Protected Environment)",
  },
  "buildSources.linkProtectedEnvWarning": {
    message: "ビルドソースは保護された環境の制御外にあります。このソースにアクセスできる人は {environments} にデプロイされる内容に影響を与えられます。",
    description: "Inline warning banner in Link services modal when one or more selected services belong to a Protected Environment",
  },
  "buildSources.linkFooterDeploy_other": {
    message: "{count} 件のサービスがすぐにデプロイされます",
    description: "Footer status in Link services modal when selected services will deploy immediately",
  },
  "buildSources.linkFooterDeployNone": {
    message: "すぐにデプロイされるサービスはありません",
    description: "Footer status in Link services modal when no selected service will deploy immediately",
  },
  "buildSources.linkServicesSubmit_other": {
    message: "{count} 件のサービスをリンク",
    description: "Submit button label in Link services modal when services are selected",
  },
  "buildSources.linkBatchLinked_other": {
    message: "{count} 件のサービスをリンクしました",
    description: "Toast title after batch-linking services to a Build Source",
  },
  "buildSources.linkBatchDeploying_other": {
    message: "{count} 件デプロイ中",
    description: "Batch link summary clause when linked services started deploying",
  },
  "buildSources.linkBatchAutoDeployOff_other": {
    message: "{count} 件は自動デプロイがオフ",
    description: "Batch link summary clause when linked services have auto-deploy disabled",
  },
  "buildSources.linkBatchSuspended_other": {
    message: "{count} 件は一時停止中",
    description: "Batch link summary clause when linked services are suspended",
  },
  "buildSources.linkBatchFailedTitle_other": {
    message: "{count} 件のサービスをリンクできませんでした",
    description: "Inline error alert title when services failed to link in a batch",
  },
  "buildSources.manualBuild": {
    message: "手動ビルド",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the menu button on a git Build Source's page",
  },
  "buildSources.buildLatestCommit": {
    message: "最新のコミットをビルド",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry that builds the branch's latest commit at once and deploys it to the linked services with Auto-Deploy on; also the Builds tab's empty-state button",
  },
  "buildSources.buildSpecificCommit": {
    message: "特定のコミットをビルド",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds a chosen commit",
  },
  "buildSources.clearCacheAndBuild": {
    message: "ビルドキャッシュをクリアしてビルド",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds the latest commit without the build cache",
  },
  "buildSources.buildCommitDescription": {
    message: "任意のブランチからコミットを選択します。次に、デプロイ先の連携サービスを選択します。",
    description: "Build a specific commit dialog (w2/m862, Render's): the commit step's description",
  },
  "buildSources.buildCommitClearCache": {
    message: "ビルドキャッシュをクリア",
    description: "Build a specific commit dialog (w2/m862, Render's): the checkbox that builds the chosen commit without the build cache",
  },
  "buildSources.buildNext": {
    message: "次へ",
    description: "Build a specific commit dialog (w2/m862, Render's): the button from the commit step to the linked services step",
  },
  "buildSources.buildBack": {
    message: "戻る",
    description: "Build a specific commit dialog (w2/m862, Render's): the button from the linked services step back to the commit step",
  },
  "buildSources.buildCommitServicesDescription": {
    message: "bex が {name} のコミット {commit} を 1 回ビルドし、選択した各サービスにデプロイします。",
    description: "Build a specific commit dialog (w2/m862, Render's): the linked services step's description; {commit} is the chosen commit's short SHA, shown as code, and {name} the Build Source's name, shown in bold",
  },
  "buildSources.clearCacheServicesDescription": {
    message: "bex がビルドキャッシュをクリアし、{name} の最新のコミットを 1 回ビルドして、選択した各サービスにデプロイします。",
    description: "Clear build cache & build dialog (w2/m862, Render's): the dialog's description; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.buildAndDeploySubmit_other": {
    message: "ビルドして {count} 件のサービスにデプロイ",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildCommitSubmit": {
    message: "コミットをビルド",
    description: "Build a specific commit dialog (w2/m862, Render's): the submit button when no service is selected: the commit builds and deploys nowhere",
  },
  "buildSources.buildSubmit": {
    message: "ビルド",
    description: "Clear build cache & build dialog (w2/m862, Render's): the submit button when no service is selected: the build deploys nowhere",
  },
  "buildSources.buildSubmittingBuild": {
    message: "ビルドを開始中",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button while a build that deploys nowhere is starting",
  },
  "buildSources.commitsTitle": {
    message: "コミット",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the section's heading",
  },
  "buildSources.commitsSearchPlaceholder": {
    message: "コミットを検索…",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the search box's placeholder and accessible name",
  },
  "buildSources.commitsLoading": {
    message: "コミットを読み込み中",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): accessible name of the loading frame",
  },
  "buildSources.commitsLoadErrorTitle": {
    message: "コミットを読み込めませんでした",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the commits could not be read",
  },
  "buildSources.commitsLoadErrorBody": {
    message: "問題が発生しました。もう一度お試しください。",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the read failed on the way to bex",
  },
  "buildSources.commitsProviderErrorBody": {
    message: "{branch} のコミットを Git プロバイダーから取得できませんでした。もう一度お試しください。",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the git provider gave no commits; {branch} is the source's branch",
  },
  "buildSources.commitsEmptyTitle": {
    message: "コミットが見つかりません",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the branch has no commits",
  },
  "buildSources.commitsEmptyBody": {
    message: "{branch} の最近のコミットがここに表示されます。",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the branch has no commits; {branch} is the source's branch",
  },
  "buildSources.linkedTitle": {
    message: "連携サービス",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the section's heading",
  },
  "buildSources.linkedSearchPlaceholder": {
    message: "サービスを検索…",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the search box's placeholder and accessible name; it searches the services' names and triggers",
  },
  "buildSources.linkedColService": {
    message: "サービス",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: the service the build deployed to",
  },
  "buildSources.linkedColTrigger": {
    message: "トリガー",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: what triggered the deploy",
  },
  "buildSources.linkedColDeployed": {
    message: "デプロイ日時",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: when the deploy was triggered",
  },
  "buildSources.linkedEmptyTitle": {
    message: "連携サービスがありません",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): title when no service has deployed the build",
  },
  "buildSources.linkedEmptyBody": {
    message: "このビルドをデプロイしたサービスがここに表示されます。",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): body when no service has deployed the build",
  },
  "buildSources.linkedTriggerManual": {
    message: "手動",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a person started from the dashboard",
  },
  "buildSources.linkedTriggerAutoDeploy": {
    message: "自動デプロイ",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a new commit started (the Auto-Deploy setting's name)",
  },
  "buildSources.linkedTriggerApi": {
    message: "API",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy started through the API when its client is unknown (keep API as is)",
  },
  "buildSources.linkedTriggerDeployHook": {
    message: "Deploy Hook",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the service's deploy hook started",
  },
  "buildSources.linkedTriggerFirstDeploy": {
    message: "初回デプロイ",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a service's first deploy",
  },
  "buildSources.linkedTriggerRollback": {
    message: "ロールバック",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a rollback",
  },
  "buildSources.linkedTriggerEnvUpdated": {
    message: "環境を更新",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy an environment change started",
  },
  "buildSources.linkedTriggerConfigUpdated": {
    message: "設定を更新",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a settings change started",
  },
  "buildSources.linkedTriggerMaintenance": {
    message: "メンテナンス",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the platform started for maintenance",
  },
  "buildSources.linkedTriggerBlueprint": {
    message: "Blueprint",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a Blueprint sync started",
  },
  "buildSources.linkedTriggerResumed": {
    message: "再開",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy resuming a suspended service started",
  },
  "buildSources.deployNoBuilds": {
    message: "このビルドソースにはデプロイできるビルドがありません。",
    description: "Build Source Services tab row menu (w35/m1082, Render's bce): tooltip when the source has no builds yet",
  },
  "buildSources.deployLatestInProgress": {
    message: "最新のビルドはまだ進行中です。",
    description: "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build while the newest build is still running",
  },
  "buildSources.deployLatestUnavailable": {
    message: "最新のビルドはデプロイできません。代わりに特定のビルドをデプロイしてください。",
    description: "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build when the newest build failed or was canceled",
  },
  "buildSources.deployBuildToServiceBody": {
    message: "{name} に特定のビルドをデプロイします。",
    description: "Build Source Services tab Deploy a specific build dialog (w35/m1082, Render's xle): description naming the target service {name}",
  },
  "buildSources.deployingBuildToast": {
    message: "{name} にビルドをデプロイしています。",
    description: "Build Source Services tab row menu (w35/m1082, Render's nue): success toast after deploying a build to {name}",
  },
  "buildSources.deployingBuildView": {
    message: "デプロイを表示",
    description: "Build Source Services tab row menu (w35/m1082, Render's nue): action button on the deployingBuildToast opening the new deploy",
  },
};

export default jaBuildSources;
