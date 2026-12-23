import type { TranslationEntry } from "@/i18n";

const jaCommon: Record<string, TranslationEntry> = {
  "common.navRouter": {
    message: "ルーター",
    description: "Router navigation item",
  },
  "common.protectedConfirmationTitle": {
    message: "保護された環境の確認が必要です",
    description:
      "Title for the retry dialog shown after a protected environment blocks a destructive action",
  },
  "common.protectedConfirmationBody": {
    message:
      "{name} は保護された環境に属しています。続行するには、以下のコマンドをそのまま入力してください。",
    description:
      "Resource-neutral explanation for a protected environment confirmation gate",
  },
  "common.protectedConfirmationPrompt": {
    message: "確認するには、下に {phrase} と入力してください。",
    description:
      "Prompt naming the server-issued protected environment confirmation phrase",
  },
  "common.confirmPhrasePrompt": {
    message: "続行するには {phrase} と入力してください",
    description:
      "Label above the typed-confirmation input in a phrase-gated confirm dialog.",
  },
  "common.close": {
    message: "閉じる",
    description:
      "Accessible name of the shared dialog's built-in close (X) button.",
  },
  "common.sidebarTitle": {
    message: "サイドバー",
    description: "Screen-reader title of the mobile navigation drawer.",
  },
  "common.sidebarMobileDescription": {
    message: "モバイル用サイドバーを表示します。",
    description: "Screen-reader description of the mobile navigation drawer.",
  },
  "common.skipToMainContent": {
    message: "メインコンテンツへスキップ",
    description:
      "Label of the first-tab skip link that moves keyboard focus past the sidebar and header to the page content.",
  },
  "common.sidebarToggle": {
    message: "サイドバーを切り替え",
    description:
      "Accessible name of the button that opens or collapses the navigation sidebar.",
  },
  "common.sidebarResize": {
    message: "サイドバーのサイズを変更",
    description: "Accessible name of the sidebar's draggable resize separator.",
  },
  "common.sidebarResizeHint": {
    message: "ドラッグでサイズ変更 · ダブルクリックで切り替え",
    description: "Hover tooltip on the sidebar's resize separator.",
  },
  "common.commandSuggestions": {
    message: "候補",
    description:
      "Accessible name of a search or picker results list (the command menu's listbox).",
  },
  "common.comboboxPlaceholder": {
    message: "オプションを選択",
    description:
      "Fallback placeholder of a searchable picker when its caller supplies none.",
  },
  "common.comboboxEmpty": {
    message: "結果が見つかりません",
    description:
      "Fallback text when a searchable picker's filter matches no option.",
  },
  "common.comboboxUseCustom": {
    message: "Enter キーで「{value}」を使用",
    description:
      "Hint under a picker's empty results: Enter keeps the typed value as entered. {value} is the typed text.",
  },
  "common.comboboxClear": {
    message: "入力をクリア",
    description: "Accessible name of a searchable picker's clear (X) button.",
  },
  "common.cancel": {
    message: "キャンセル",
    description:
      "Generic Cancel button — dismisses a dialog or an inline form without saving.",
  },
  "common.pricePerRunMinute": {
    message: "${price}/分（実行時間）",
    description:
      "A cron job's USD price per minute of run time, on a Change Compute Plan card (w4/546): it is billed per second only while a run executes; price is an API-supplied decimal without the currency symbol",
  },
  "common.pricePerMinute": {
    message: "${price}/分",
    description:
      "A cron job's USD price per minute of run time on a create-form plan card, short to fit beside the plan name; the form's hint says it is billed only while a run executes (w4/546). price is an API-supplied decimal without the currency symbol",
  },
  "common.pricePerMonth": {
    message: "${price}/月",
    description:
      "Monthly USD price shown on a resource plan card; price is an API-supplied decimal without the currency symbol",
  },
  "common.reviewChangesTitle": {
    message: "変更を適用しますか？",
    description:
      "Title of Render's plan review dialog, shown before a compute or storage change applies (w3/m674)",
  },
  "common.reviewChangesTotal": {
    message: "合計",
    description:
      "Plan review dialog: the label of the monthly total under the priced lines",
  },
  "common.reviewEditComputePlan": {
    message: "コンピュートプランを編集",
    description:
      "Plan review dialog: accessible name of the Compute plan line's Edit button, which returns to the plan picker",
  },
  "common.planUnavailable": {
    message: "利用不可",
    description:
      "Shown in place of the price on a disabled plan card whose compute plan is paused (it cannot be selected for now); the server's full reason is the card's tooltip",
  },
  "common.planConnections_other": {
    message: "{formatted} 接続",
    description:
      "A plan card's connection-limit line, under its RAM: the client connections the plan accepts (Render's Key Value cards read \"50 Connections\"); {formatted} is the locale-formatted count",
  },
  "common.protectedConfirmationRetry": {
    message: "確認して保存",
    description:
      "Confirm button in the protected environment retry dialog raised by a settings save",
  },
  "common.protectedConfirmationCancel": {
    message: "キャンセル",
    description:
      "Cancel button in the protected environment confirmation dialog",
  },
  "common.navEnvGroups": {
    message: "環境グループ",
    description: "Workspace sidebar link to environment groups",
  },
  "common.navBuildSources": {
    message: "ビルドソース",
    description: "Workspace sidebar link to build sources",
  },
  "common.navSandboxGroups": {
    message: "サンドボックスグループ",
    description: "Workspace sidebar link to sandbox groups",
  },
  "common.appName": {
    message: "bex",
    description: "Product name shown in the dashboard chrome",
  },
  "common.headDescription": {
    message:
      "オープンソースで AI ネイティブな Render の代替、bex で、管理下のインフラにアプリケーションをデプロイして運用できます。",
    description:
      "Generic dashboard description used in description, Open Graph, and Twitter metadata",
  },
  "common.headImageAlt": {
    message: "bex ダッシュボードのロゴ",
    description: "Alternative text for the dashboard's generic social image",
  },
  "common.loading": {
    message: "読み込み中…",
    description: "Generic loading state label",
  },
  "common.topbarBreadcrumbs": {
    message: "パンくずリスト",
    description: "Accessible label for the dashboard topbar hierarchy",
  },
  "common.topbarSearch": {
    message: "検索",
    description: "Open the workspace-wide topbar search",
  },
  "common.copy": {
    message: "コピー",
    description:
      "Accessible name and tooltip of Render's copy control, as on the Shell's SSH command (w1/250)",
  },
  "common.copied": {
    message: "コピーしました!",
    description:
      "Tooltip of Render's copy control for 2 s after a click (w1/250)",
  },
  "common.copyCode": {
    message: "コードをコピー",
    description: "Accessible name of the copy button on a code block",
  },
  "common.topbarSearchPlaceholder": {
    message: "ページとリソースを検索…",
    description: "Placeholder in the workspace-wide topbar command search",
  },
  "common.topbarSearchDescription": {
    message: "ダッシュボードのページとワークスペースのリソースを検索します。",
    description: "Accessible description for the topbar command search",
  },
  "common.someResourcesUnloaded": {
    message: "一部のリソースを読み込めませんでした。",
    description:
      "Line in the search palette and on the Overview when one or more resource lists failed to load, so rows may be missing",
  },
  "common.topbarSearchEmpty": {
    message: "一致するページやリソースはありません。",
    description: "Empty state in the workspace-wide topbar command search",
  },
  "common.copyField": {
    message: "{field} をコピー",
    description:
      "Accessible name for a copy control when the caller only has a field label (m101/t014)",
  },
  "common.topbarNavigation": {
    message: "ナビゲーション",
    description: "Page-links group in the workspace-wide topbar search",
  },
  "common.topbarResources": {
    message: "リソース",
    description: "Workspace-resources group in the topbar search",
  },
  "common.topbarNew": {
    message: "新規",
    description: "Persistent topbar menu for creating a resource",
  },
  "common.topbarCreate": {
    message: "リソースを作成",
    description: "Heading in the persistent topbar create menu",
  },
  "common.topbarHelp": {
    message: "ヘルプとリソース",
    description: "Accessible label for the topbar help menu",
  },
  "common.topbarDocumentation": {
    message: "ドキュメント",
    description: "Topbar help-menu link to bex documentation",
  },
  "common.topbarApiReference": {
    message: "API リファレンス",
    description: "Topbar help-menu link to the bex API reference",
  },
  "common.topbarMcpServer": {
    message: "MCP サーバー",
    description: "Topbar help-menu link to the bex MCP server docs",
  },
  "common.topbarCommunity": {
    message: "コミュニティ",
    description: "Topbar help-menu link to the bex community (Discord)",
  },
  "common.topbarFeedback": {
    message: "フィードバック",
    description: "Topbar help-menu link to file feedback as a GitHub issue",
  },
  "common.topbarWorkspaceSettings": {
    message: "ワークスペース設定",
    description: "Workspace-settings label in topbar navigation and search",
  },
  "common.searchShortcutEnvVarsDocs": {
    message: "環境変数",
    description:
      "Search shortcut to the docs page on environment variables and secrets (Render's 'Environment variables' shortcut)",
  },
  "common.searchShortcutEnvVarsDocsDescription": {
    message: "サービスの環境変数とシークレットを設定",
    description:
      "One-line description beside the environment variables docs search shortcut",
  },
  "common.searchShortcutCustomDomainsDocs": {
    message: "カスタムドメイン",
    description: "Search shortcut to the custom domains docs page",
  },
  "common.searchShortcutCustomDomainsDocsDescription": {
    message: "サービスにカスタムドメインを追加",
    description:
      "One-line description beside the custom domains docs search shortcut",
  },
  "common.searchShortcutGitCredentials": {
    message: "Git 認証情報",
    description:
      "Search shortcut to Account Settings → Integrations, where GitHub is connected",
  },
  "common.searchShortcutGitCredentialsDescription": {
    message: "GitHub を接続",
    description:
      "One-line description beside the Git credentials search shortcut; bex connects GitHub only",
  },
  "common.searchShortcutAuditLogs": {
    message: "監査ログ",
    description: "Search shortcut to Workspace Settings → Audit Logs",
  },
  "common.searchShortcutAuditLogsDescription": {
    message: "監査ログをエクスポート",
    description: "One-line description beside the Audit Logs search shortcut",
  },
  "common.searchShortcutApiKeys": {
    message: "API キー",
    description: "Search shortcut to Account Settings → API Keys",
  },
  "common.searchShortcutApiKeysDescription": {
    message: "API キーを発行",
    description: "One-line description beside the API Keys search shortcut",
  },
  "common.searchShortcutSshKeys": {
    message: "SSH キー",
    description: "Search shortcut to Account Settings → SSH Public Keys",
  },
  "common.searchShortcutSshKeysDescription": {
    message: "SSH 公開鍵を登録",
    description: "One-line description beside the SSH Keys search shortcut",
  },
  "common.searchShortcutCliTokens": {
    message: "CLI トークン",
    description:
      "Search shortcut to Account Settings → Connected agents, which lists the CLI's tokens",
  },
  "common.searchShortcutCliTokensDescription": {
    message: "CLI トークンを確認・取り消し",
    description: "One-line description beside the CLI Tokens search shortcut",
  },
  "common.searchShortcutRegistryCredentials": {
    message: "コンテナレジストリ認証情報",
    description: "Search shortcut to Workspace Settings → Registry Credentials",
  },
  "common.searchShortcutRegistryCredentialsDescription": {
    message: "外部イメージの認証情報を管理",
    description:
      "One-line description beside the container registry credentials search shortcut",
  },
  "common.searchShortcutMcpServer": {
    message: "MCP サーバー",
    description: "Search shortcut to the MCP server docs page",
  },
  "common.searchShortcutMcpServerDescription": {
    message: "AI アプリから bex のサービスを管理",
    description: "One-line description beside the MCP Server search shortcut",
  },
  "common.topbarSwitchProject": {
    message: "プロジェクトを切り替え",
    description: "Heading in a project breadcrumb dropdown",
  },
  "common.topbarSwitchEnvironment": {
    message: "環境を切り替え",
    description: "Heading in an environment breadcrumb dropdown",
  },
  "common.topbarSwitchService": {
    message: "サービスを切り替え",
    description: "Heading in a service breadcrumb dropdown",
  },
  "common.topbarSwitchBlueprint": {
    message: "Blueprint を切り替え",
    description: "Heading in a Blueprint breadcrumb dropdown",
  },
  "common.topbarBlueprintSwitcher": {
    message: "{name}：Blueprint を切り替え",
    description:
      "Accessible name of the breadcrumb menu that switches to another Blueprint ({name} = the open Blueprint's name)",
  },
  "common.topbarSwitchDeploy": {
    message: "デプロイを切り替え",
    description: "Heading in a deploy breadcrumb dropdown (w1/165)",
  },
  "common.topbarDeploySwitcher": {
    message: "{id}：デプロイを切り替え",
    description:
      "Accessible name of the breadcrumb menu that switches to another deploy of the service ({id} = the open deploy's id)",
  },
  "common.topbarAllDeploys": {
    message: "すべてのデプロイ",
    description: "Deploy breadcrumb menu link to the service's deploy list",
  },
  "common.topbarDeploysLoadError": {
    message: "デプロイを読み込めませんでした。閉じて開き直すと再試行します。",
    description:
      "Row in the deploy breadcrumb menu when the service's recent deploys could not be read; reopening the menu reads them again",
  },
  "common.topbarAllResources": {
    message: "すべてのリソース",
    description: "Service breadcrumb menu link back to workspace resources",
  },
  "common.topbarProjectResource": {
    message: "プロジェクト",
    description: "Project kind label in workspace-wide search results",
  },
  "common.topbarServiceResource": {
    message: "サービス",
    description: "Service kind label in workspace-wide search results",
  },
  "common.sudoCommandLabel": {
    message: "Sudo コマンド",
    description:
      "Input label on Render-style destructive type-to-confirm gates (live capture: docs/render-artifacts/workspace-lifecycle.md)",
  },
  "common.navIntegrationsGroup": {
    message: "連携",
    description:
      "Sidebar nav section label (webhooks, notifications) — Render's grouping",
  },
  "common.navNetworkingGroup": {
    message: "ネットワーク",
    description:
      "Sidebar nav section label (network access) — Render's grouping (w3/155)",
  },
  "common.navNetworkAccess": {
    message: "ネットワークアクセス",
    description:
      "Sidebar nav link to the workspace Network Access page (/network-access, w3/155)",
  },
  "common.navWorkspaceGroup": {
    message: "ワークスペース",
    description:
      "Sidebar nav section label (usage, settings) — Render's grouping",
  },
  "common.navMonitorGroup": {
    message: "モニタリング",
    description:
      "Service sidebar section label (logs, metrics) — Render's grouping",
  },
  "common.navObservability": {
    message: "オブザーバビリティ",
    description: "Sidebar nav link to the Integrations > Observability page",
  },
  "common.navWebhooks": {
    message: "Webhook",
    description: "Sidebar nav link to the outbound event webhooks page",
  },
  "common.labelInvalid": {
    message: "100 文字以内で、改行や制御文字を含まない名前を入力してください。",
    description:
      "Inline validation under a free-form name field (project, environment, group, webhook, credential, Blueprint)",
  },
  "common.navNotifications": {
    message: "通知",
    description: "Sidebar nav link to the notification settings page",
  },
  "common.navProjects": {
    message: "プロジェクト",
    description:
      "Sidebar nav link to the unified projects page (services, databases, key value grouped together)",
  },
  "common.navUsage": {
    message: "請求",
    description:
      "Sidebar nav link to the workspace billing page (/billing, renamed from Usage in w5/m70; key kept to avoid churn)",
  },
  "common.navBlueprints": {
    message: "Blueprints",
    description:
      "Sidebar nav link to the blueprints management page (IaC stacks auto-registered on deploy)",
  },
  "common.navAgents": {
    message: "エージェント",
    description:
      "Sidebar nav link to the cloud coding-agent sessions page (/agents)",
  },
  "common.navAutomations": {
    message: "オートメーション",
    description:
      "Sidebar nav link to the scheduled agent automations page (/automations)",
  },
  "common.navSettings": {
    message: "設定",
    description:
      "Sidebar nav link to the workspace settings page (the sidebar is workspace-scoped; account settings hang off the user menu)",
  },
  "common.navBackToDashboard": {
    message: "ダッシュボード",
    description:
      "Contextual project sidebar's back link label, shown on a project's Overview page (links up to the workspace Overview)",
  },
  "common.navBackToProject": {
    message: "プロジェクト",
    description:
      "Contextual project sidebar's back link label, shown on a project's Settings page (links up to the project's Overview)",
  },
  "common.navBackToEnvironment": {
    message: "環境",
    description:
      "Contextual project sidebar's back link label, shown on an environment's settings page (links up to the environment's section on the project page, Render's words, w1/m683)",
  },
  "common.navProjectOverview": {
    message: "概要",
    description:
      "Contextual project sidebar nav link to the project's own Overview page",
  },
  "common.navObservabilityGroup": {
    message: "オブザーバビリティ",
    description:
      "Contextual project sidebar section label above the project's log views (Render's OBSERVABILITY group, w3/m505)",
  },
  "common.navManageGroup": {
    message: "管理",
    description: "Contextual project sidebar section label above Settings",
  },
  "common.changeLanguage": {
    message: "言語を変更",
    description: "Accessible label for the language switcher button",
  },
  "common.userMenuSettings": {
    message: "アカウント設定",
    description:
      "User menu item that navigates to account settings (/settings)",
  },
  "common.userMenuTheme": {
    message: "テーマ",
    description: "User menu submenu label for theme selection",
  },
  "common.userMenuLanguage": {
    message: "言語",
    description: "User menu submenu label for language selection",
  },
  "common.userMenuThemeLight": {
    message: "ライト",
    description: "Light theme option label",
  },
  "common.userMenuThemeDark": {
    message: "ダーク",
    description: "Dark theme option label",
  },
  "common.userMenuThemeSystem": {
    message: "システム",
    description: "System theme option label",
  },
  "common.themeNotSaved": {
    message: "テーマを保存できませんでした。以前のテーマに戻しました。",
    description:
      "Toast when a theme change could not be saved to the account (w3/m531); the previous theme is put back",
  },
  "common.userMenuLogOut": {
    message: "ログアウト",
    description: "User menu item that signs the user out",
  },
  "common.userMenuOpen": {
    message: "アカウントメニュー",
    description:
      "Accessible name of the avatar button that opens the account menu (w4/407)",
  },
  "common.userMenuOpenFor": {
    message: "{name} のアカウントメニュー",
    description:
      "Accessible name of the avatar button that opens the account menu, naming the signed-in identity (w4/407)",
  },
  "common.goHome": {
    message: "ホームへ戻る",
    description: "Button label that navigates back to the home page",
  },
  "common.goBack": {
    message: "戻る",
    description: "Button label that navigates to the previous page",
  },
  "common.planCatalogUnavailable": {
    message:
      "プランを読み込めなかったため、まだ選択できません。入力済みの内容は保持されています。",
    description:
      "A plan picker whose catalog read failed or returned no plans; shown with a Try again button that re-reads only the catalog (w4/m218)",
  },
  "common.refreshError": {
    message:
      "このページを更新できませんでした。最後に読み込んだ詳細を表示しています。",
    description:
      "Inline notice when a page's background refresh fails while the details already loaded stay on screen",
  },
  "common.tryAgain": {
    message: "再試行",
    description: "Button label that retries after an error",
  },
  "common.notFoundTitle": {
    message: "ページが見つかりません",
    description: "404 page heading",
  },
  "common.notFoundDescription": {
    message: "お探しのページは存在しないか、移動されました。",
    description: "404 page explanatory text",
  },
  "common.errorTitle": {
    message: "問題が発生しました",
    description: "Generic error page heading",
  },
  "common.errorDefaultMessage": {
    message: "問題が発生しました。",
    description: "Fallback error message when none is provided",
  },
  "common.unavailableTitle": {
    message: "このページを読み込めませんでした",
    description:
      "Error page heading when the sign-in check or bex-api failed or did not answer in time; shown with a Try again button (w39/m3)",
  },
  "common.unavailableMessage": {
    message:
      "bex でこのページの読み込みに問題が発生しています。数分後にもう一度お試しください。",
    description:
      "Error page text when the sign-in check or bex-api failed or did not answer in time (w39/m3)",
  },
  "common.loadErrorRetry": {
    message:
      "読み込み中に問題が発生しました。ページを更新して、もう一度お試しください。",
    description:
      "Body of a panel whose read failed with no server reason to show (a network failure or throttling)",
  },
  "common.serviceNotFoundTitle": {
    message: "サービスが見つかりません",
    description:
      "Title of a service page whose id leads nowhere (Render's ResourceNotFound, w3/m706)",
  },
  "common.serviceDeletedTitle": {
    message: "サービスは削除されました",
    description:
      "Title of a service page whose service the dashboard had read and is now gone (w3/m706)",
  },
  "common.cronJobNotFoundTitle": {
    message: "Cron Job が見つかりません",
    description: "Title of a cron job page whose id leads nowhere (w3/m706)",
  },
  "common.cronJobDeletedTitle": {
    message: "Cron Job は削除されました",
    description:
      "Title of a cron job page whose cron job the dashboard had read and is now gone (w3/m706)",
  },
  "common.sandboxGroupNotFoundTitle": {
    message: "サンドボックスグループが見つかりません",
    description:
      "Title of a sandbox group page whose id leads nowhere (w3/m706)",
  },
  "common.sandboxGroupDeletedTitle": {
    message: "サンドボックスグループは削除されました",
    description:
      "Title of a sandbox group page whose group the dashboard had read and is now gone (w3/m706)",
  },
  "common.deployNotFoundTitle": {
    message: "デプロイが見つかりません",
    description:
      "Title of a deploy page whose deploy id leads nowhere under a live service (w3/m706)",
  },
  "common.buildNotFoundTitle": {
    message: "ビルドが見つかりません",
    description:
      "Title of a build page whose build id leads nowhere under a live build source (w3/m706)",
  },
  "common.databaseNotFoundTitle": {
    message: "データベースが見つかりません",
    description:
      "Title of /resource/<dpg-id> whose database id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.keyValueNotFoundTitle": {
    message: "Key Value インスタンスが見つかりません",
    description:
      "Title of /resource/<red-id> whose Key Value id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.envGroupNotFoundTitle": {
    message: "環境グループが見つかりません",
    description:
      "Title of /resource/<evg-id> whose environment group id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.sandboxNotFoundTitle": {
    message: "サンドボックスが見つかりません",
    description:
      "Title of /resource/<sbx-id> whose sandbox id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.buildSourceNotFoundTitle": {
    message: "ビルドソースが見つかりません",
    description:
      "Title of /resource/<bds-id> whose build source id leads nowhere (Render's ResourceRedirector, w6/282)",
  },
  "common.sandboxSnapshotNotFoundTitle": {
    message: "サンドボックススナップショットが見つかりません",
    description:
      "Title of /resource/<snp-id> whose sandbox snapshot id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.blueprintNotFoundTitle": {
    message: "Blueprint が見つかりません",
    description:
      "Title of /resource/<exs-id> whose Blueprint id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.webhookNotFoundTitle": {
    message: "Webhook が見つかりません",
    description:
      "Title of /resource/<whk-id> whose webhook id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.resourceNotFoundTitle": {
    message: "リソースが見つかりません",
    description:
      "Fallback title of /resource/<id> when no type-specific label applies (Render's ResourceRedirector, w3/159)",
  },
  "common.resourceNotFoundBody": {
    message:
      "{id} が見つかりませんでした。削除されたか、リンクが正しくない可能性があります。",
    description:
      "Body of a resource page whose id leads nowhere; {id} is the id, drawn as a code chip (w3/m706)",
  },
  "common.resourceDeletedBody": {
    message: "{name}（{id}）は削除されました。",
    description:
      "Body of a resource page whose resource the dashboard had read and is now gone; {name} is its name, {id} its id (w3/m706)",
  },
  "common.resourceNotFoundForBody": {
    message:
      "{parent} の {id} が見つかりませんでした。リンクが正しくない可能性があります。",
    description:
      "Body of a deploy or build page whose id leads nowhere; {id} is the id, {parent} the service or build source it was opened under (w3/m706)",
  },
  "common.goToProject": {
    message: "プロジェクトへ移動",
    description:
      "Button on a missing resource's page that opens the project it was in (w3/m706)",
  },
  "common.returnHome": {
    message: "ホームに戻る",
    description:
      "Button on a missing, denied or failed resource's page that opens the home page (w3/m706)",
  },
  "common.viewDeploys": {
    message: "デプロイを表示",
    description:
      "Button on a missing deploy's page that opens its service's deploys (w3/m706)",
  },
  "common.viewBuilds": {
    message: "ビルドを表示",
    description:
      "Button on a missing build's page that opens its build source's builds (w3/m706)",
  },
  "common.goToWebhooks": {
    message: "Webhook へ移動",
    description:
      "Button on a missing or denied webhook's page that opens the webhooks list (w3/m706)",
  },
  "common.resourceDoesNotExist": {
    message: "{id} は存在しません。",
    description:
      "Body of the Page not found state a resource page draws for a dead id; {id} is the id (w3/m706)",
  },
  "common.accessDeniedTitle": {
    message: "アクセスが拒否されました",
    description: "Title of a resource page whose read was refused (w3/m706)",
  },
  "common.accessDeniedBody": {
    message: "{id} へのアクセス権がありません。",
    description:
      "Body of a resource page whose read was refused; {id} is the id (w3/m706)",
  },
  "common.accessDeniedBodyNoId": {
    message: "このリソースへのアクセス権がありません。",
    description: "Body of a refused page that names no id (w3/m706)",
  },
  "common.accessDeniedJoinPublic": {
    message:
      "これは {organization} の参加可能なワークスペース {workspace} に属しています。",
    description:
      "Second paragraph on Access denied when the refused resource belongs to a public workspace in one of the caller's organizations (w3/158)",
  },
  "common.accessDeniedJoinPrivate": {
    message:
      "これは {organization} のプライベートワークスペース {workspace} に属しています。管理者に招待を依頼してください。",
    description:
      "Second paragraph on Access denied when the refused resource belongs to an invite-only workspace in one of the caller's organizations (w3/158)",
  },
  "common.accessDeniedJoinWorkspace": {
    message: "ワークスペースに参加",
    description:
      "Primary button on Access denied that joins the public org workspace holding the refused resource (w3/158)",
  },
  "common.accessDeniedJoinError": {
    message:
      "このワークスペースに追加できませんでした。もう一度お試しください。",
    description:
      "Error toast when Join workspace from Access denied fails (w3/158)",
  },
  "common.resourceLoadFailedTitle": {
    message: "エラーが発生しました",
    description: "Title of a resource page whose read failed (w3/m706)",
  },
  "common.resourceLoadFailedBody": {
    message: "{id} を読み込めませんでした。",
    description:
      "Body of a resource page whose read failed; {id} is the id (w3/m706)",
  },
  "common.copyId": {
    message: "ID をコピー",
    description:
      "Accessible name of the copy button beside an id in a resource state (w3/m706)",
  },
  "common.copyIdError": {
    message: "ID をコピーできませんでした",
    description:
      "Toast when copying an id from a resource state fails (w3/m706)",
  },
  "common.resourceErrorBody": {
    message:
      "リソースを読み込めませんでした。API を確認して、もう一度お試しください。",
    description:
      "Body text of a detail page's inline error state when the resource query failed",
  },
  "common.sessionExpiredTitle": {
    message: "セッションの有効期限が切れました",
    description:
      "Heading of the inline state shown when a resource query fails with a 401 (expired session)",
  },
  "common.sessionExpiredBody": {
    message: "もう一度ログインすると、このページにそのまま戻ります。",
    description:
      "Body text of the expired-session inline state, reassuring the user their place is preserved",
  },
  "common.signIn": {
    message: "ログイン",
    description:
      "Button label that sends an expired session back to the login page",
  },
  "common.colActions": {
    message: "操作",
    description:
      "Screen-reader-only header for a table's trailing row-actions column",
  },
  "common.justNow": {
    message: "たった今",
    description:
      'Elapsed-time text for an instant under a minute old ("Deployed just now")',
  },
  "common.timeLocal": {
    message: "ローカル",
    description:
      "Timestamp tooltip: label of the row showing the instant in the viewer's local timezone",
  },
  "common.timeUtc": {
    message: "UTC",
    description:
      "Timestamp tooltip: label of the row showing the instant in UTC",
  },
  "common.timeUnix": {
    message: "タイムスタンプ",
    description:
      "Timestamp tooltip: label of the row showing the instant as Unix milliseconds",
  },
  "common.timeFromPrevious": {
    message: "前の行から",
    description:
      "Timestamp tooltip (w4/716): label of a log line's row showing the time since the line before it, Render's 'From previous'",
  },
  "common.timeFromStart": {
    message: "開始から",
    description:
      "Timestamp tooltip (w4/716): label of a deploy log line's row showing the time since the deploy began, Render's 'From start'",
  },
  "common.timeRowLabel": {
    message: "{label}：",
    description:
      "Timestamp tooltip (w4/716): a row's label followed by Render's colon; {label} is the zone ('PST'), UTC, Timestamp, From previous or From start",
  },
  "common.timeCopied": {
    message: "コピーしました",
    description:
      "Timestamp tooltip (w4/716): toast after a row's copy button copied its value, Render's 'Copied!'",
  },
  "common.timeCopyFailed": {
    message: "時刻をコピーできませんでした",
    description:
      "Timestamp tooltip (w4/716): toast when the clipboard refused a row's value",
  },
  "common.ipAllowListProxiedTitle_other": {
    message:
      "許可リストでは {count} 件のカスタムドメインのクライアントを判別できません",
    description:
      "Title of the warning shown under an inbound IP allowlist when several custom domains it covers are proxied by Cloudflare (w1/m171)",
  },
  "common.ipAllowListProxiedBody_other": {
    message:
      "これらのドメインは Cloudflare を経由しているため、許可リストは訪問者ではなく Cloudflare のアドレスと照合されます。リストは保存されますが、これらのドメインでは許可するつもりの訪問者もブロックされます。",
    description:
      "Body of the Cloudflare-proxied allowlist warning, followed by the list of proxied hostnames (w1/m171)",
  },
  "common.ipAllowListProxiedFix": {
    message:
      "実際のクライアントアドレスでフィルタリングするには、Cloudflare で DNS レコードを DNS のみ（グレーの雲）に設定してください。",
    description:
      "How to fix the Cloudflare-proxied allowlist warning: switch the record from proxied (orange cloud) to DNS only (w1/m171)",
  },
  "common.ipAllowListUseMyIp": {
    message: "自分の IP アドレスを使用",
    description:
      "Inline button inside an inbound IP rules editor's add CIDR field that fills in the viewer's own IPv4 address as /32 (Render's, w4/759)",
  },
  "common.inboundIpAllowedRanges_other": {
    message:
      "件の IP 範囲がプライベートネットワークの外部から許可されています。",
    description:
      "Status line of a Networking panel after a count badge (Render's, w4/m710): how many IPv4 ranges every level of inbound IP rules (workspace, environment, the resource's own) allows together",
  },
  "common.inboundIpValidateLabel": {
    message: "IP アドレスを検証",
    description:
      "Label of the Networking panel's address check field (Render's Validate IP address, w4/m710)",
  },
  "common.inboundIpCheckEmpty": {
    message: "IP アドレスを入力してください",
    description:
      "Validate IP address field, nothing typed yet (Render's tooltip, w4/m710)",
  },
  "common.inboundIpCheckInvalid": {
    message: "この IP アドレスは無効です",
    description:
      "Validate IP address field: the text is not an IPv4 address (Render's, w4/m710)",
  },
  "common.inboundIpCheckAllowed": {
    message: "この IP アドレスからのアクセスは許可されています",
    description:
      "Validate IP address field: every level of inbound IP rules admits the address (Render's, w4/m710)",
  },
  "common.inboundIpRefusedWorkspace": {
    message:
      "ワークスペースのインバウンド IP ルールにより、この IP アドレスからのアクセスは許可されていません。",
    description:
      "Validate IP address field: the workspace's inbound IP rules refuse the address (Render's, w4/m710)",
  },
  "common.inboundIpRefusedEnvironment": {
    message:
      "環境のインバウンド IP ルールにより、この IP アドレスからのアクセスは許可されていません。",
    description:
      "Validate IP address field: the environment's inbound IP rules refuse the address (Render's, w4/m710)",
  },
  "common.inboundIpRefusedOwn": {
    message:
      "{type} のインバウンド IP ルールにより、この IP アドレスからのアクセスは許可されていません。",
    description:
      "Validate IP address field: the resource's own (unsaved) inbound IP rules refuse the address; {type} is its type, e.g. Web Service, PostgreSQL, Key Value, Environment (Render's, w4/m710)",
  },
  "common.inboundIpAffectedBy": {
    message: "適用元:",
    description:
      "Label before the breadcrumb of a higher level of inbound IP rules that also applies to this resource (Render's 'Affected by:', w4/m710)",
  },
  "common.inboundIpLevelWorkspace": {
    message: "ワークスペース",
    description:
      "Breadcrumb item naming the workspace level of inbound IP rules (Render's, w4/m710)",
  },
  "common.inboundIpLevelEnvironment": {
    message: "環境",
    description:
      "Breadcrumb item naming the environment level of inbound IP rules, and an environment's type in the own-rules heading and refusal (Render's, w4/m710)",
  },
  "common.inboundIpViewRules": {
    message: "ルールを表示",
    description:
      "Link, opening in a new tab, to where a higher level of inbound IP rules is edited (Render's View rules, w4/m710)",
  },
  "common.inboundIpSource": {
    message: "送信元",
    description:
      "Column header of a read-only inbound IP rules table: the CIDR range (Render's Source, w4/m710)",
  },
  "common.inboundIpDescription": {
    message: "説明",
    description:
      "Column header of a read-only inbound IP rules table: the rule's description (Render's, w4/m710)",
  },
  "common.inboundIpBlockedWorkspace": {
    message:
      "ワークスペースのインバウンド IP ルールにより、すべてのインターネットトラフィックがブロックされています。",
    description:
      "Warning in place of the table when the workspace has no inbound IP rule (Render's, w4/m710)",
  },
  "common.inboundIpBlockedEnvironment": {
    message:
      "環境のインバウンド IP ルールにより、すべてのインターネットトラフィックがブロックされています。",
    description:
      "Warning in place of the table when the environment has no inbound IP rule (Render's, w4/m710)",
  },
  "common.inboundIpOwnRules": {
    message: "{type} のインバウンド IP ルール",
    description:
      "Heading above a resource's own editable inbound IP rules; {type} is its type, e.g. Web Service, PostgreSQL, Key Value, Environment (Render's, w4/m710)",
  },
  "common.inboundIpTypePostgres": {
    message: "PostgreSQL",
    description:
      "A Postgres database's type as the inbound IP rules heading and refusal name it (Render's userFacingType, w4/m710)",
  },
  "common.inboundIpLoadError": {
    message:
      "あわせて適用されるワークスペースと環境のインバウンド IP ルールを読み込めませんでした。再読み込みしてもう一度お試しください。",
    description:
      "Shown in place of the workspace and environment inbound IP rules when one of them could not be read (w4/m710)",
  },
  "common.relativeAgeNow": {
    message: "今",
    description: "Compact relative age under one minute (w4/m188)",
  },
  "common.relativeAgeMinutes": {
    message: "{n} 分",
    description: "Compact relative age in whole minutes, e.g. 4m (w4/m188)",
  },
  "common.relativeAgeHours": {
    message: "{n} 時間",
    description: "Compact relative age in whole hours, e.g. 3h (w4/m188)",
  },
  "common.relativeAgeDays": {
    message: "{n} 日",
    description: "Compact relative age in whole days, e.g. 5d (w4/m188)",
  },
  "common.relativeAgeMonths": {
    message: "{n} か月",
    description: "Compact relative age in 30-day months, e.g. 2mo (w4/m188)",
  },
  "common.relativeAgeYears": {
    message: "{n} 年",
    description: "Compact relative age in 365-day years, e.g. 1y (w4/m188)",
  },
  "common.relativeUntilNow": {
    message: "今",
    description:
      "Countdown to a future instant less than one minute away (w4/m188)",
  },
  "common.relativeUntilMinutes": {
    message: "{n} 分後",
    description: "Compact countdown in whole minutes, e.g. in 5m (w4/m188)",
  },
  "common.relativeUntilHours": {
    message: "{n} 時間後",
    description: "Compact countdown in whole hours, e.g. in 3h (w4/m188)",
  },
  "common.relativeUntilDays": {
    message: "{n} 日後",
    description: "Compact countdown in whole days, e.g. in 83d (w4/m188)",
  },
  "common.openBilling": {
    message: "請求を開く",
    description:
      "Link from a plan notice (a Pro-and-higher feature on Hobby) to the Billing page (w8/m138)",
  },
  "common.billingSettlingTitle": {
    message: "最終使用量を確定しています…",
    description:
      "Title while a deletion waits for the workspace's final usage to be charged (BILLING_SETTLING); retried automatically",
  },
  "common.billingSettlingDescription": {
    message:
      "bex は先に最終使用量を請求しています。1～2 分かかることがあります。自動的に再試行されるので、このページを開いたままにしてください。",
    description:
      "Body while a deletion, or the removal of the workspace's card, waits for the final usage to be charged (BILLING_SETTLING)",
  },
  "common.billingSettlingTimeout": {
    message: "最終使用量はまだ処理中です。数分後にもう一度お試しください。",
    description:
      "Error after BILLING_SETTLING retries ran out (about three minutes)",
  },
  "common.balanceDueTitle": {
    message: "未払い残高",
    description:
      "Title of the alert when a deletion is refused because the workspace has an unpaid balance (BILLING_BALANCE_DUE)",
  },
  "common.balanceDueAmount": {
    message:
      "このワークスペースには {amount} の未払い残高があります。請求書をお支払いのうえ、もう一度お試しください。",
    description:
      "Balance-due refusal of a workspace's deletion, or of removing its card, with the amount",
  },
  "common.balanceDue": {
    message:
      "このワークスペースには未払い残高があります。請求書をお支払いのうえ、もう一度お試しください。",
    description:
      "Balance-due refusal of a workspace's deletion, or of removing its card, without an amount",
  },
  "common.balanceDueNamedAmount": {
    message:
      "ワークスペース {name} には {amount} の未払い残高があります。請求書をお支払いのうえ、もう一度アカウントを削除してください。",
    description:
      "Account-deletion refusal naming the workspace with the unpaid balance and its amount",
  },
  "common.balanceDueNamed": {
    message:
      "ワークスペース {name} には未払い残高があります。請求書をお支払いのうえ、もう一度アカウントを削除してください。",
    description:
      "Account-deletion refusal naming the workspace with the unpaid balance",
  },
  "common.balanceDuePay": {
    message: "請求書を支払う",
    description: "Link to Stripe's hosted invoice page, opens in a new tab",
  },
  "common.dataCenterLabel": {
    message: "データセンター",
    description:
      "Label of the row or column naming the data center a resource runs in, where Render shows its Region (w10/m1021, ADR128)",
  },
  "common.dataCenterFsn1": {
    message: "ファルケンシュタイン（ドイツ）",
    description:
      "Display name of bex's data center `fsn1` (Hetzner, Falkenstein, Germany), shown where a resource's data center is read (w10/m1021, ADR128)",
  },
  "common.dataCenterCreateDescription": {
    message:
      "bex のすべてのリソースはここで動作します。Blueprint、API、CLI で指定したリージョンは受け付けられ、このデータセンターに対応付けられます。",
    description:
      "Description of the create pages' Data center row, which states where the new resource will run; they offer no region (w10/m1021, ADR128)",
  },
  "common.createOptional": {
    message: "任意",
    description:
      "Mark beside a create-page row label whose field may be left blank (Render's 'Optional')",
  },
  "common.createAdvanced": {
    message: "詳細設定",
    description: "Heading of the collapsed Advanced card on a create page",
  },
  "common.planListShowAll": {
    message: "すべてのプランを表示",
    description: "Button under a create page's plan list that shows every plan",
  },
  "common.planListShowFewer": {
    message: "表示するプランを減らす",
    description:
      "Button under an expanded plan list that folds it back to the first plans",
  },
  "common.createBlockedName": {
    message: "続行するには名前を入力してください。",
    description:
      "Create page action bar: why Submit is held while the name is empty or invalid",
  },
  "common.createBlockedFields": {
    message: "続行するには、上の項目を入力または修正してください。",
    description:
      "Create page action bar: why Submit is held while a field is missing or invalid",
  },
  "common.createTypePostgres": {
    message: "Postgres",
    description:
      "Postgres in the New menu and a create page's type switcher (Render's product name)",
  },
  "common.createTypeSwitcher": {
    message: "{type}：サービスの種類を選択",
    description:
      "Accessible name of the breadcrumb menu that switches a create page to another resource type ({type} = the current page's heading)",
  },
  "common.createTypeProject": {
    message: "プロジェクト",
    description: "Project in the New menu (Render's bare 'Project')",
  },
  "common.createTypeBlueprint": {
    message: "Blueprint",
    description: "Blueprint in the New menu (Render's bare 'Blueprint')",
  },
  "common.createTypeBuildSource": {
    message: "ビルドソース",
    description: "Build Source in the New menu",
  },
  "common.createTypeSandboxGroup": {
    message: "サンドボックスグループ",
    description:
      "Sandbox Group in the New menu (Render's bare 'Sandbox Group')",
  },
  "common.createTypeWebhook": {
    message: "Webhook",
    description:
      "Webhook in the New menu (bex's own create, after Render's entries)",
  },
  "common.createBlockedNameTaken": {
    message: "続行するには、使われていない名前を選んでください。",
    description:
      "Create page action bar: why Submit is held while the name is already in use",
  },
  "common.createRequired": {
    message: "必須",
    description:
      "Mark beside a create-page row label whose field must be filled before Submit",
  },
  "common.createBlockedLoadingPlans": {
    message: "プランを読み込み中…",
    description:
      "Create page action bar: Submit waits only for the plan catalog to load (not the user's fault)",
  },
  "common.datastoreServiceId": {
    message: "サービス ID:",
    description:
      "A Postgres's or Key Value's header metadata label for its immutable resource id (Render's Service ID row, w3/133)",
  },
  "common.datastoreCopyServiceId": {
    message: "サービス ID をコピー",
    description:
      "Accessible label for a Postgres's or Key Value's header Service ID copy button (w3/133)",
  },
  "common.datastoreUpgradeInstance": {
    message: "インスタンスをアップグレード",
    description:
      "Free-plan highlight link beside the plan badge in a Postgres's or Key Value's header (Render's Upgrade your instance, w3/133)",
  },
  "common.datastoreViewDocs": {
    message: "ドキュメントを見る",
    description:
      "A Postgres's or Key Value's header link to bex's docs for it, opening in a new tab (Render's View docs, w3/m675)",
  },
  "common.datastoreConnect": {
    message: "接続",
    description:
      "A Postgres's or Key Value's header button opening its connection strings (Render's Connect, w3/m675)",
  },
  "common.datastoreConnectInternal": {
    message: "内部",
    description:
      "Connect menu tab: the private-network URL (Render's Internal tab)",
  },
  "common.datastoreConnectExternal": {
    message: "外部",
    description:
      "Connect menu tab: the public URL and the CLI command (Render's External tab)",
  },
  "common.datastoreConnectInternalBody": {
    message:
      "このワークスペースのすべての bex サービスは、プライベートネットワーク経由で{link}できます。ただし、境界を越えるトラフィックをブロックしている環境は除きます。",
    description:
      "Connect menu's Internal line: Render's line with bex's network scope in place of 'in the same region' (one private network per workspace; an environment that blocks traffic across its boundary is its own, ADR128 D5, w10/064); {link} is common.datastoreConnectInternalLink, linking the docs",
  },
  "common.datastoreConnectInternalLink": {
    message: "内部通信",
    description: "Linked words inside common.datastoreConnectInternalBody",
  },
  "common.datastoreConnectExternalBody": {
    message: "bex {link}から接続します。",
    description:
      "Connect menu's External line once an IP rule admits traffic; {link} is common.datastoreConnectExternalLink, linking the docs",
  },
  "common.datastoreConnectExternalLink": {
    message: "の外部のサービス",
    description: "Linked words inside common.datastoreConnectExternalBody",
  },
  "common.datastoreConnectExternalClosed": {
    message:
      "外部からのトラフィックは許可されていません。{link}セクションで IP アドレスを追加してください。",
    description:
      "Connect menu's External tab while no IP rule admits traffic (Render's note); {link} is the Info card holding the IP rules, named as that card is",
  },
  "common.datastoreConnectCliBody": {
    message: "{link}で接続します",
    description:
      "Connect menu's line above the CLI command; {link} is common.datastoreConnectCliLink, linking the CLI docs",
  },
  "common.datastoreConnectCliLink": {
    message: "bex CLI ツール",
    description:
      "Linked words inside common.datastoreConnectCliBody: the bex command-line tool",
  },
  "common.datastoreConnectRetry": {
    message: "読み込みに失敗しました。再試行しますか？",
    description:
      "Accessible name and tooltip of the retry button on a Connect menu value that failed to load",
  },
  "common.unsavedChangesTitle": {
    message: "保存されていない変更を破棄しますか？",
    description:
      "Title of the dialog that holds a navigation away from an edited, unsaved settings row (Render's Discard unsaved changes?, w3/118)",
  },
  "common.unsavedChangesBody": {
    message:
      "{fields}を編集しましたが、変更はまだ保存されていません。今移動すると、変更は失われます。",
    description:
      "That dialog's sentence; {fields} is common.unsavedChangesFields, in bold, naming the edited rows",
  },
  "common.unsavedChangesFields_other": {
    message: "{list} フィールド",
    description:
      'The edited rows that dialog names, in bold; {list} is their labels joined as the language joins a list (Render: "the A field", "the A and B fields", "the A, B, and C fields")',
  },
  "common.unsavedChangesKeepEditing": {
    message: "編集を続ける",
    description:
      "That dialog's button that stays on the page and focuses the first edited field",
  },
  "common.unsavedChangesDiscard": {
    message: "破棄",
    description:
      "That dialog's destructive button that leaves the page and drops the edits",
  },
  "common.betaBadge": {
    message: "ベータ",
    description:
      "Badge beside Sandbox Group in the New menus and the service-type chooser (Render's Beta badge, w1/m684)",
  },
  "common.paginationPageSize": {
    message: "1 ページあたりの表示件数",
    description:
      "Accessible name of a paged table's page-size select (Render's PaginationBar label, w4/m989)",
  },
  "common.paginationPerPage": {
    message: "{size} 件 / ページ",
    description:
      "A page-size option in a paged table's bar; size is 25, 50 or 100 (Render's words, w4/m989)",
  },
  "common.paginationRange": {
    message: "{total} 件中 {start} – {end} 件",
    description:
      "A paged table's bar: the rows shown and the total, e.g. 1 – 25 of 100 items (Render's words, w4/m989)",
  },
  "common.paginationCurrentPage": {
    message: "現在のページ",
    description:
      "Accessible name of a paged table's page select (Render's PaginationBar label, w4/m989)",
  },
  "common.paginationPage": {
    message: "{page} ページ",
    description:
      "A page option in a paged table's page select; page counts from 1 (Render's words, w4/m989)",
  },
  "common.paginationPrevious": {
    message: "前のページ",
    description:
      "Accessible name of a paged table's previous-page button (Render's words, w4/m989)",
  },
  "common.paginationNext": {
    message: "次のページ",
    description:
      "Accessible name of a paged table's next-page button (Render's words, w4/m989)",
  },
  "common.emailChipRemove": {
    message: "{email} を削除",
    description:
      "Accessible name of an address chip's remove button in a multi-email field",
  },
  "common.emailChipInvalid": {
    message: "（有効なメールアドレスではありません）",
    description:
      "Screen-reader note after an address chip whose address is malformed",
  },
  "common.contactSupport": {
    message: "サポートにお問い合わせ",
    description:
      "Link text for {support} inside a sentence: opens bex's support contact, as Render links its own on every 'contact support' line (w2/m1124)",
  },
  "common.contactSupportSentence": {
    message: "サポートにお問い合わせ",
    description:
      "Link text for {support} where a message opens a sentence with it (w2/m1124); the same words as common.contactSupport in a language without case",
  },
  "common.meteringSourceStorage": {
    message: "データストアのストレージ",
    description:
      "A metering source in the usage and bandwidth caveats: the storage of Postgres and Key Value instances (w42-routine/006)",
  },
  "common.meteringSourcePostgres": {
    message: "Postgres の帯域幅",
    description:
      "A metering source in the usage and bandwidth caveats: Postgres instances' outbound bandwidth (w42-routine/006)",
  },
  "common.meteringSourceKeyValue": {
    message: "Key Value の帯域幅",
    description:
      "A metering source in the usage and bandwidth caveats: Key Value instances' outbound bandwidth (w42-routine/006)",
  },
  "common.meteringSourceOther": {
    message: "その他のソース",
    description:
      "Stands in the usage and bandwidth caveats for metering sources this dashboard has no name for, and for the rest of a long list (w42-routine/006)",
  },
};

export default jaCommon;
