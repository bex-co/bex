import type { TranslationEntry } from "@/i18n";

const jaProjects: Record<string, TranslationEntry> = {
  "projects.overviewTitle": {
    message: "概要",
    description: "Page title of the Overview page (workspace homepage)",
  },
  "projects.projectsHeading": {
    message: "プロジェクト",
    description: "Section heading above the Overview page's project grid",
  },
  "projects.ungroupedHeading": {
    message: "未グループのリソース",
    description:
      "Section heading above the Overview page's ungrouped resource table",
  },
  "projects.allResourcesHeading": {
    message: "すべてのリソース",
    description:
      "Heading above a project page's full resource table, below the environments section",
  },
  "projects.filterTypeLabel": {
    message: "リソースタイプ",
    description: "Accessible label for project environment type filters",
  },
  "projects.filterAll": {
    message: "すべて",
    description: "All project environment resource types",
  },
  "projects.filterServices": {
    message: "サービス",
    description: "Service resource filter",
  },
  "projects.filterDatabases": {
    message: "データベース",
    description: "Database resource filter",
  },
  "projects.filterKeyValues": {
    message: "Key Value",
    description: "Key-value resource filter",
  },
  "projects.filterEnvGroups": {
    message: "環境グループ",
    description: "Environment-group resource filter",
  },
  "projects.searchLabel": {
    message: "{environment} 内のリソースを検索",
    description: "Accessible project environment resource-search label",
  },
  "projects.searchPlaceholder": {
    message: "{environment} 内のリソースを検索",
    description: "Project environment resource-search placeholder",
  },
  "projects.noMatchesTitle": {
    message: "一致するリソースがありません",
    description: "Project environment filtered no-results title",
  },
  "projects.noMatchesBody": {
    message: "別の検索語またはリソースタイプをお試しください。",
    description: "Project environment filtered no-results body",
  },
  "projects.eyebrow": {
    message: "プロジェクト",
    description: "Small uppercase label above a project page's name heading",
  },
  "projects.cardEmpty": {
    message: "リソースはまだありません",
    description: "Project card status line when the project has no resources",
  },
  "projects.cardHealthy": {
    message: "すべてのリソースが稼働中",
    description: "Project card status line when every resource is healthy",
  },
  "projects.cardInProgress_other": {
    message: "{count} 件のリソースが処理中",
    description:
      "Project card status line when resources are provisioning or deploying without a failure (plural)",
  },
  "projects.cardUnhealthy_other": {
    message: "{count} 件のリソースに対応が必要です",
    description:
      "Project card status line when more than one resource is unhealthy",
  },
  "projects.newProjectCard": {
    message: "新しいプロジェクトを作成",
    description:
      'The dashed "+ create project" tile at the end of the project grid',
  },
  "projects.errorTitle": {
    message: "リソースを読み込めませんでした",
    description: "Error state heading on the unified Projects page",
  },
  "projects.errorBody": {
    message:
      "リソースの読み込み中に問題が発生しました。しばらくしてからもう一度お試しください。",
    description: "Error state body on the unified Projects page",
  },
  "projects.emptyTitle": {
    message: "リソースはまだありません",
    description: "Empty state heading on the unified Projects page",
  },
  "projects.emptyBody": {
    message: "サービス、データベース、Key Value ストアを作成して始めましょう。",
    description: "Empty state body on the unified Projects page",
  },
  "projects.emptyCreateService": {
    message: "サービスを作成",
    description: "Primary action of the empty Projects page (ADR075 D1)",
  },
  "projects.newButton": {
    message: "新規",
    description: "Button that opens the new-resource menu",
  },
  "projects.newDatabase": {
    message: "新しいデータベース",
    description: "New-resource menu item that opens the database create dialog",
  },
  "projects.newKeyValue": {
    message: "新しい Key Value",
    description: "New-resource menu item that starts the key value create form",
  },
  "projects.colServiceName": {
    message: "サービス名",
    description:
      "Merged resource table primary column header (Render's ServicesTable, w3/m721)",
  },
  "projects.blueprintBadge": {
    message: "Blueprint",
    description:
      "Inline badge beside Service Name when the resource is managed by a Blueprint (w3/m721)",
  },
  "projects.blueprintManagedTooltip": {
    message: "Blueprint により管理",
    description:
      "Tooltip for the Blueprint badge beside a Blueprint-managed resource's name (w3/m721)",
  },
  "projects.rowActionMetrics": {
    message: "メトリクス",
    description:
      "Resource row menu item linking to the resource's Metrics page (w3/m721)",
  },
  "projects.rowActionSettings": {
    message: "設定",
    description:
      "Resource row menu item linking to the resource's Settings page (w3/m721)",
  },
  "projects.rowActionSuspend": {
    message: "一時停止",
    description: "Resource row menu item that suspends the resource (w3/m721)",
  },
  "projects.rowActionResume": {
    message: "再開",
    description: "Resource row menu item that resumes the resource (w3/m721)",
  },
  "projects.colType": {
    message: "タイプ",
    description: "Merged resource table column header",
  },
  "projects.colStatus": {
    message: "ステータス",
    description: "Merged resource table column header",
  },
  "projects.colRuntime": {
    message: "ランタイム",
    description:
      "Authoritative runtime/product column in a Project resource table",
  },
  "projects.colRegion": {
    message: "リージョン",
    description:
      "Explicit installation placement column in a Project resource table",
  },
  "projects.colUpdated": {
    message: "更新日時",
    description:
      "Authoritative resource update-time column in a Project resource table",
  },
  "projects.colActions": {
    message: "操作",
    description: "Merged resource table column header (screen-reader only)",
  },
  "projects.typeService": {
    message: "サービス",
    description: "Type badge for a service row in the merged resource table",
  },
  "projects.typeDatabase": {
    message: "データベース",
    description: "Type badge for a database row in the merged resource table",
  },
  "projects.typeKeyValue": {
    message: "Key Value",
    description: "Type badge for a key value row in the merged resource table",
  },
  "projects.typeEnvGroup": {
    message: "環境グループ",
    description: "Type badge for an environment-group row",
  },
  "projects.metadataNotApplicable": {
    message: "該当なし",
    description:
      "Accessible label for a status, runtime or region cell on an environment group row, which has none of them (w4/549)",
  },
  "projects.metadataUnavailable": {
    message: "利用不可",
    description:
      "Accessible label for an unavailable runtime, region, status, or timestamp",
  },
  "projects.selectAllVisible": {
    message: "表示中のリソースをすべて選択",
    description: "Accessible label for the Project table header checkbox",
  },
  "projects.selectResource": {
    message: "{name} を選択",
    description: "Accessible label for one Project resource row checkbox",
  },
  "projects.selectedCount": {
    message: "選択中: {count}",
    description: "Bulk action toolbar selection count",
  },
  "projects.moveSelected": {
    message: "移動",
    description:
      "Bulk action that moves selected resources to another Environment",
  },
  "projects.bulkResume": {
    message: "再開",
    description:
      "Selection toolbar action that resumes every selected suspended resource (Render's bulk Resume, w4/m550)",
  },
  "projects.bulkSuspend": {
    message: "一時停止",
    description:
      "Selection toolbar action that suspends every selected running resource (Render's bulk Suspend, w4/m550)",
  },
  "projects.bulkSuspendTitle": {
    message: "サービスを一時停止",
    description: "Title of the bulk Suspend dialog",
  },
  "projects.bulkSuspendBody": {
    message:
      "次のサービスは一時停止され、すぐに動作を停止します。サービスを再開すると元に戻せます。",
    description:
      "Body of the bulk Suspend dialog, above the list of resources it suspends",
  },
  "projects.bulkSuspendConfirm": {
    message: "サービスを一時停止",
    description: "Confirm button of the bulk Suspend dialog",
  },
  "projects.bulkResumeTitle": {
    message: "サービスを再開",
    description: "Title of the bulk Resume dialog",
  },
  "projects.bulkResumeBody": {
    message: "次のサービスを再開します:",
    description:
      "Body of the bulk Resume dialog, above the list of resources it resumes",
  },
  "projects.bulkResumeConfirm": {
    message: "サービスを再開",
    description: "Confirm button of the bulk Resume dialog",
  },
  "projects.bulkRetry": {
    message: "再試行",
    description:
      "Button on a bulk Suspend/Resume row whose call failed; runs that row again",
  },
  "projects.bulkRetryRow": {
    message: "{name} を再試行",
    description:
      "Accessible label of a row's Retry button ({name} = the resource)",
  },
  "projects.bulkRowSuspending": {
    message: "一時停止中",
    description:
      "Screen-reader state of a bulk Suspend row whose call is in flight",
  },
  "projects.bulkRowSuspended": {
    message: "一時停止済み",
    description: "Screen-reader state of a bulk Suspend row that succeeded",
  },
  "projects.bulkRowResuming": {
    message: "再開中",
    description:
      "Screen-reader state of a bulk Resume row whose call is in flight",
  },
  "projects.bulkRowResumed": {
    message: "再開済み",
    description: "Screen-reader state of a bulk Resume row that succeeded",
  },
  "projects.bulkRowError": {
    message: "リクエストに失敗しました。もう一度お試しください。",
    description:
      "Fallback reason on a bulk Suspend/Resume row whose call failed without a server reason",
  },
  "projects.newProjectButton": {
    message: "新しいプロジェクト",
    description: "Button that opens the new-project dialog",
  },
  "projects.createTitle": {
    message: "新しいプロジェクト",
    description: "New-project dialog title",
  },
  "projects.createDescription": {
    message:
      "サービス、データベース、Key Value ストアをまとめて管理します。すべてのプロジェクトは 1 つの環境から始まります。",
    description: "New-project dialog description",
  },
  "projects.fieldName": {
    message: "名前",
    description: "New-project dialog name field label",
  },
  "projects.fieldFirstEnvironment": {
    message: "最初の環境の名前",
    description:
      "New-project dialog: name of the environment created with the project (w4/m264, Render parity)",
  },
  "projects.fieldNamePlaceholder": {
    message: "my-project",
    description: "New-project dialog name field placeholder",
  },
  "projects.createCancel": {
    message: "キャンセル",
    description: "New-project dialog cancel button",
  },
  "projects.createSubmit": {
    message: "プロジェクトを作成",
    description: "New-project dialog submit button",
  },
  "projects.createSuccess": {
    message: "プロジェクト「{name}」を作成しました。",
    description: "Toast shown after a project is created",
  },
  "projects.createError": {
    message: "プロジェクト「{name}」を作成できませんでした。",
    description: "Toast shown when creating a project fails",
  },
  "projects.editNameButton": {
    message: "編集",
    description:
      "Accessible label for the project page's inline pencil-edit button, and the Settings page's Project Name \"Edit\" button",
  },
  "projects.renameFieldLabel": {
    message: "プロジェクト名",
    description:
      'Accessible/visible label for the project rename field, on both the overview dialog and the Settings card. Deliberately more specific than projects.fieldName\'s bare "Name": these controls are identified by value alone otherwise (w4/134)',
  },
  "projects.renameTitle": {
    message: "プロジェクト名を変更",
    description: "Rename-project dialog title",
  },
  "projects.renameSubmit": {
    message: "保存",
    description: "Rename-project dialog submit button",
  },
  "projects.renameSuccess": {
    message: "プロジェクト名を「{name}」に変更しました。",
    description: "Toast shown after a project is renamed",
  },
  "projects.renameRefreshFailed": {
    message:
      "プロジェクト名を「{name}」に変更しましたが、このページを更新できませんでした。もう一度試すか、再読み込みして保存された名前を確認してください。",
    description:
      "Warning after the rename saved but re-reading the project failed; the rename must not be retried or reported as failed (w4/m186)",
  },
  "projects.renameError": {
    message: "プロジェクト名を「{name}」に変更できませんでした。",
    description: "Toast shown when renaming a project fails",
  },
  "projects.settingsTitle": {
    message: "プロジェクトの設定",
    description: "Project settings page heading",
  },
  "projects.nameCardTitle": {
    message: "プロジェクト名",
    description: "Project settings page's name card title",
  },
  "projects.nameCardDescription": {
    message: "プロジェクトの一意な名前",
    description: "Project settings page's name card description",
  },
  "projects.deleteCardTitle": {
    message: "プロジェクトを削除",
    description: "Project settings page's danger-zone card title",
  },
  "projects.deleteCardDescription": {
    message:
      "環境と、その中のすべてのサービス、データベース、Key Value ストア、およびデフォルト以外のサンドボックスグループも一緒に削除されます。環境グループは未割り当てになります。この操作は元に戻せません。",
    description: "Project settings page's danger-zone card description",
  },
  "projects.deleteCardButton": {
    message: "プロジェクトを削除",
    description:
      "Project settings page's danger-zone card button, and the delete-confirmation dialog's confirm button",
  },
  "projects.deleteConfirmTitle": {
    message: "プロジェクト「{name}」を削除しますか？",
    description: "Delete-project confirmation dialog title",
  },
  "projects.deleteConfirmBody": {
    message:
      "環境とその構成、および含まれるデフォルト以外のサンドボックスグループが削除されます。環境グループは削除されず、未割り当てになります。",
    description: "Delete-project confirmation dialog body",
  },
  "projects.deleteConfirmBodyResources": {
    message:
      "このプロジェクトを削除すると、すべての環境と、その中のサービス、データベース、Key Value ストア（{resources}）、およびデフォルト以外のサンドボックスグループが削除されます。環境グループは削除されず、未割り当てになります。この操作は元に戻せません。",
    description:
      "Delete-project confirmation body naming every service, database and key value store it deletes, as the environment delete does (w4/m264, w6/m290, w4/542, w22/044)",
  },
  "projects.deleteSuccess": {
    message: "プロジェクト「{name}」を削除しました。",
    description: "Toast shown after a project is deleted",
  },
  "projects.deleteError": {
    message: "プロジェクト「{name}」を削除できませんでした。",
    description: "Toast shown when deleting a project fails",
  },
  "projects.deleteDefaultSandboxGroupRefused": {
    message:
      "このプロジェクトにはデフォルトのサンドボックスグループが含まれています。先に別のグループをデフォルトにしてください。",
    description:
      "Toast shown when bex-api refuses deleting a project one of whose environments contains the workspace's default sandbox group (default_sandbox_group_not_deletable; Render's words, w22/030)",
  },
  "projects.moveToProject": {
    message: "移動",
    description:
      "Row menu submenu that moves a resource into one of a project's environments, or out of its project (Render's Move, w1/m764)",
  },
  "projects.moveMenuProjects": {
    message: "プロジェクト",
    description:
      "Heading over the projects in a row menu's Move (Render's words, w1/m764)",
  },
  "projects.moveMenuEnvironments": {
    message: "環境",
    description:
      "Heading over a project's environments in a row menu's Move (Render's words, w1/m764)",
  },
  "projects.moveMenuNoEnvironments": {
    message: "環境がありません",
    description:
      "A project with no environment to move a resource into, in a row menu's Move",
  },
  "projects.moveMenuLoading": {
    message: "プロジェクトを読み込んでいます…",
    description:
      "A row menu's Move while the workspace's projects and environments load",
  },
  "projects.moveMenuUnavailable": {
    message: "プロジェクトを読み込めませんでした。",
    description:
      "A row menu's Move when the workspace's projects and environments could not be read; a Try again item follows",
  },
  "projects.editProjectName": {
    message: "プロジェクト名を編集",
    description:
      "Screen-reader text of the project page's name link, which opens Project Settings with the Name card editing (Render's words, w1/m682)",
  },
  "projects.addEnvironment": {
    message: "環境を追加",
    description:
      "The project page header's button and the card under a project's only environment that open the new-environment dialog (Render's words, w1/m682)",
  },
  "projects.environmentLimitTitle": {
    message: "{plan} で環境を増やしましょう",
    description:
      "Title of the paywall Add environment opens at the plan's environments per project; {plan} is the plan name (Render's words, w1/m682)",
  },
  "projects.environmentLimitBody": {
    message:
      "アップグレードすると、環境を無制限に作成でき、{plan} プランのすべての機能を利用できます。",
    description:
      "Body of the environments-per-project paywall; {plan} is the plan name (Render's words, w1/m682)",
  },
  "projects.moveMenuNoProject": {
    message: "プロジェクトなし",
    description: "Fallback workspace label in OverflowMove when the workspace name is unknown (Render's words, w2/m814)",
  },
  "projects.createNewProject": {
    message: "新しいプロジェクトを作成",
    description: "Action in OverflowMove Step 1 to create a new project and move selected resource(s) into it (Render's words, w2/m814)",
  },
  "projects.createNewEnvironment": {
    message: "新しい環境を作成",
    description: "Action in OverflowMove Step 2 to create a new environment and move selected resource(s) into it (Render's words, w2/m814)",
  },
  "projects.projectLimitReached": {
    message: "プロジェクト数の上限に達しました",
    description: "Disabled label replacing Create new project in OverflowMove when the workspace is at its plan's project cap (Render's words, w2/m814)",
  },
  "projects.projectLimitDescription": {
    message: "現在のプランでは最大 {limit} 件のプロジェクトまで作成できます。さらに作成するにはアップグレードしてください。",
    description: "Plan-limit guidance under Project limit reached in OverflowMove (Render's words, w2/m814)",
  },
  "projects.environmentLimitReached": {
    message: "環境数の上限に達しました",
    description: "Disabled label replacing Create new environment in OverflowMove when the project is at its plan's environment cap (Render's words, w2/m814)",
  },
  "projects.environmentLimitDescription": {
    message: "現在のプランでは最大 {limit} 件の環境まで作成できます。さらに作成するにはアップグレードしてください。",
    description: "Plan-limit guidance under Environment limit reached in OverflowMove (Render's words, w2/m814)",
  },
  "projects.moveService_other": {
    message: "{count} 件のサービスを移動",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveTitle": {
    message: "保護された環境へ移動",
    description: "Title of confirmation dialog before moving a Build-Source-linked service into a protected environment (w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_other": {
    message: "次のサービスは保護された環境 {environment} に移動されます。",
    description: "Description of confirmation dialog for Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_other": {
    message: "ビルドソースを使用しているため、完全に保護することはできません。",
    description: "Warning callout in confirmation dialog for Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
};

export default jaProjects;
