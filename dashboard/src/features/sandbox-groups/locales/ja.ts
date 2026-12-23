import type { TranslationEntry } from "@/i18n";

const jaSandboxGroups: Record<string, TranslationEntry> = {
  "sandboxGroups.createTitle": {
    message: "新しいサンドボックスグループ",
    description:
      "Title of the new-sandbox-group dialog and its entry in the + New menus",
  },
  "sandboxGroups.createDescription": {
    message:
      "サンドボックスグループは、グループ内で同時にアクティブにできるサンドボックスの数に上限を設けます。グループ名はワークスペース内で一意である必要があります。",
    description: "New-sandbox-group dialog description",
  },
  "sandboxGroups.fieldName": {
    message: "名前",
    description: "New-sandbox-group dialog name field label",
  },
  "sandboxGroups.fieldNamePlaceholder": {
    message: "サンドボックスグループの一意の名前",
    description: "Placeholder for the new sandbox group's name",
  },
  "sandboxGroups.projectAssignmentDescription": {
    message:
      "作成後、このサンドボックスグループをプロジェクトと環境に追加します。",
    description:
      "Description for the Project/Environment selector on the New Sandbox Group page",
  },
  "sandboxGroups.createCancel": {
    message: "キャンセル",
    description: "Cancel button of the new-sandbox-group page",
  },
  "sandboxGroups.createSubmit": {
    message: "サンドボックスグループを作成",
    description: "Submit button of the new-sandbox-group page",
  },
  "sandboxGroups.createError": {
    message:
      "サンドボックスグループを作成できませんでした。もう一度お試しください。",
    description: "Error shown when creating a sandbox group fails",
  },
  "sandboxGroups.errorNameTaken": {
    message: "この名前はすでに使用されています",
    description:
      "Inline error under the name field when the group name is already taken",
  },
  "sandboxGroups.errorNameInvalid": {
    message:
      "グループ名は 1 〜 {max} 文字で、先頭と末尾に空白を含めず、制御文字も使用できません。",
    description: "Inline error under the name field when the name is refused",
  },
  "sandboxGroups.errorLimitReached_other": {
    message:
      "このワークスペースはサンドボックスグループの上限である {count} 個にすでに達しています。",
    description:
      "Inline alert when the workspace is at its sandbox group limit",
  },
  "sandboxGroups.errorLimitReachedGeneric": {
    message: "このワークスペースはサンドボックスグループの上限に達しています。",
    description:
      "Inline alert for the sandbox group limit when the server names no number",
  },
  "sandboxGroups.errorLimitTitle": {
    message: "サンドボックスグループの上限に達しました",
    description: "Heading of the inline sandbox-group-limit alert",
  },
  "sandboxGroups.errorPaymentTitle": {
    message: "支払い方法が必要です",
    description: "Heading of the inline payment-method-required alert",
  },
  "sandboxGroups.errorPaymentRequired": {
    message:
      "サンドボックスを作成するには、このワークスペースに支払い方法を追加してください。",
    description:
      "Inline alert when creating a sandbox group requires a payment method",
  },
  "sandboxGroups.addPaymentMethodAction": {
    message: "支払い方法を追加",
    description: "Link button to workspace billing to add a payment method",
  },
  "sandboxGroups.previewBadge": {
    message: "プレビュー",
    description: "Badge labeling the decorative sandbox group preview panel",
  },
  "sandboxGroups.createdTitle": {
    message: "サンドボックスグループを作成しました",
    description: "Toast shown once a sandbox group has been created",
  },
  "sandboxGroups.createdDescription": {
    message:
      "{name} の準備ができました。このグループにサンドボックスを作成するときは、その ID を sandboxGroupId として渡してください。",
    description: "Dialog description once a sandbox group has been created",
  },
  "sandboxGroups.createdDone": {
    message: "完了",
    description: "Button that closes the created-sandbox-group confirmation",
  },
  "sandboxGroups.fieldId": {
    message: "ID",
    description: "Label of the new sandbox group's ID in the confirmation",
  },
  "sandboxGroups.fieldDefault": {
    message: "デフォルトグループ",
    description:
      "Label of the confirmation row that says whether the group is the workspace's default",
  },
  "sandboxGroups.defaultYes": {
    message: "はい",
    description: "The created group is the workspace's default sandbox group",
  },
  "sandboxGroups.defaultNo": {
    message: "いいえ",
    description:
      "The created group is not the workspace's default sandbox group",
  },
  "sandboxGroups.fieldConcurrencyLimit": {
    message: "同時実行数の上限",
    description:
      "Label of the confirmation row with the most active sandboxes the group allows",
  },
  "sandboxGroups.copyId": {
    message: "サンドボックスグループ ID をコピー",
    description: "Accessible label of the copy button next to the group's ID",
  },
  "sandboxGroups.copied": {
    message: "サンドボックスグループ ID をコピーしました",
    description: "Toast after copying the sandbox group ID",
  },
  "sandboxGroups.copyError": {
    message: "サンドボックスグループ ID をコピーできませんでした",
    description: "Toast when copying the sandbox group ID fails",
  },
  "sandboxGroups.environmentLoading": {
    message: "環境を読み込み中",
    description:
      "Accessible name of the loading placeholder shown where the new-sandbox-group dialog's Environment select will appear",
  },
  "sandboxGroups.environmentsError": {
    message:
      "環境を読み込めませんでした。環境を指定せずにグループを作成することはできます。",
    description:
      "Shown in the new-sandbox-group dialog when the workspace's environments could not be read; the group can still be created without one",
  },
  "sandboxGroups.errorEnvironmentGone": {
    message:
      "その環境はもう存在しません。別の環境を選ぶか、環境なしを選んでください。",
    description:
      "Inline error under the Environment select when the chosen environment was deleted before the group was created",
  },
  "sandboxGroups.pageTitle": {
    message: "サンドボックスグループ",
    description: "Heading for the workspace sandbox groups page",
  },
  "sandboxGroups.pageDescription": {
    message:
      "各グループのサンドボックス同時実行上限とアウトバウンド認証情報を管理します。",
    description: "Subtitle for the workspace sandbox groups page",
  },
  "sandboxGroups.resourceType": {
    message: "サンドボックスグループ",
    description: "Singular resource type name for a sandbox group",
  },
  "sandboxGroups.backToList": {
    message: "サンドボックスグループ一覧に戻る",
    description:
      "Accessible label of the back link on a sandbox group detail page",
  },
  "sandboxGroups.defaultBadge": {
    message: "デフォルト",
    description: "Badge indicating the workspace default sandbox group",
  },
  "sandboxGroups.statusReady": {
    message: "準備完了",
    description:
      "Status of a sandbox group row in a project environment's resource table; Render shows every group as Ready",
  },
  "sandboxGroups.listLoadError": {
    message:
      "サンドボックスグループを読み込めませんでした。もう一度お試しください。",
    description: "Error state when loading sandbox groups fails",
  },
  "sandboxGroups.listEmptyTitle": {
    message: "サンドボックスグループがまだありません",
    description: "Empty state heading when the workspace has no sandbox groups",
  },
  "sandboxGroups.listEmptyDescription": {
    message:
      "サンドボックスグループを作成して同時実行上限やアウトバウンド認証情報を設定します。",
    description: "Empty state body when the workspace has no sandbox groups",
  },
  "sandboxGroups.manageCredentialsButton": {
    message: "認証情報",
    description:
      "Button on each sandbox group row linking to its detail and credentials",
  },
  "sandboxGroups.detailLoadError": {
    message:
      "このサンドボックスグループを読み込めませんでした。もう一度お試しください。",
    description: "Error state when loading a single sandbox group fails",
  },
  "sandboxGroups.credColActions": {
    message: "操作",
    description: "Table column header for row actions",
  },
  "sandboxGroups.credPageDescription": {
    message:
      "シークレットを安全に保ちます。認証情報ブローカーは、このグループのすべてのサンドボックスから送信される一致するリクエストに認証情報を追加するため、サンドボックスのコードがそれを目にすることはありません。",
    description:
      "Sentence under the Credentials page's heading (Render's Credential Brokering)",
  },
  "sandboxGroups.credRules": {
    message: "ルール",
    description: "Heading of the Credentials page's list of traffic rules",
  },
  "sandboxGroups.credAddRule": {
    message: "ルールを追加",
    description: "Button that starts a new traffic rule",
  },
  "sandboxGroups.credLimitReached": {
    message: "このグループはルールの上限 ({max} 件) に達しています。",
    description: "Notice when a sandbox group has as many rules as it may hold",
  },
  "sandboxGroups.credSaved": {
    message: "認証情報を保存しました。",
    description: "Toast after a rule was saved",
  },
  "sandboxGroups.credRestored": {
    message: "認証情報のバージョンを復元しました。",
    description: "Toast after a credential version was restored",
  },
  "sandboxGroups.credDeleted": {
    message: "認証情報を削除しました。",
    description: "Toast after a credential was deleted",
  },
  "sandboxGroups.credLoadError": {
    message: "認証情報を読み込めませんでした。",
    description: "Error when a sandbox group's credentials could not be read",
  },
  "sandboxGroups.credEmptyTitle": {
    message: "ルールはまだありません",
    description:
      "Empty state heading when a sandbox group has no traffic rules",
  },
  "sandboxGroups.credEmptyAdmin": {
    message: "ルールを追加して、認証情報を受け取る送信リクエストを選択します。",
    description: "Empty state sentence for a caller who can add rules",
  },
  "sandboxGroups.credEmptyReadOnly": {
    message:
      "このサンドボックスグループのルールを追加するよう、ワークスペースの管理者に依頼してください。",
    description: "Empty state sentence for a caller who cannot add rules",
  },
  "sandboxGroups.credNoViewPermission": {
    message: "このサンドボックスグループの認証情報を表示する権限がありません。",
    description:
      "Shown in place of the rules to a caller who may not read them",
  },
  "sandboxGroups.credDisabled": {
    message: "無効",
    description: "Badge on a rule that is turned off",
  },
  "sandboxGroups.credEnabled": {
    message: "有効",
    description:
      "Accessible name of the switch in Edit's side panel that turns a rule on",
  },
  "sandboxGroups.credAllMethods": {
    message: "すべてのメソッド",
    description: "Badge shown when a credential matches all HTTP methods",
  },
  "sandboxGroups.credAllPaths": {
    message: "すべてのパス",
    description: "Badge shown when a credential matches all request paths",
  },
  "sandboxGroups.credActionsLabel": {
    message: "{id} の操作",
    description: "Accessible label of a rule's menu",
  },
  "sandboxGroups.credMenuHistory": {
    message: "バージョン履歴",
    description: "Rule menu item that opens its version history",
  },
  "sandboxGroups.credMenuEdit": {
    message: "認証情報を編集",
    description: "Rule menu item that opens Edit",
  },
  "sandboxGroups.credMenuDelete": {
    message: "認証情報を削除",
    description:
      "Rule menu item, and the confirm button, that delete a credential",
  },
  "sandboxGroups.credDeleteTitle": {
    message: "認証情報を削除しますか?",
    description: "Title of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteBody": {
    message:
      "一致するリクエストはこの認証情報を受け取らなくなります。保持されているバージョンも削除されます。",
    description: "Body of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteError": {
    message: "認証情報を削除できませんでした。もう一度お試しください。",
    description: "Fallback when deleting a credential fails",
  },
  "sandboxGroups.credNewRuleTitle": {
    message: "新しいルール",
    description:
      "Title of the rule dialog's first step, where a provider is chosen",
  },
  "sandboxGroups.credStepProviderHelp": {
    message: "どの種類の認証情報ですか?",
    description: "First step of New Traffic Rule: choosing a provider",
  },
  "sandboxGroups.credPresetCustom": {
    message: "カスタム",
    description: "The provider choice for any other API",
  },
  "sandboxGroups.credStepBasics": {
    message: "基本",
    description: "Step of the rule dialog: the credential's id and secret",
  },
  "sandboxGroups.credStepBasicsHelp": {
    message: "認証情報に名前を付け、シークレット値を追加します。",
    description: "Sentence under the Basics step's heading",
  },
  "sandboxGroups.credStepMatching": {
    message: "トラフィックの照合",
    description: "Step of the rule dialog: which requests the rule matches",
  },
  "sandboxGroups.credStepMatchingHelp": {
    message: "認証情報を受け取るリクエストを選択します。",
    description: "Sentence under the Traffic Matching step's heading",
  },
  "sandboxGroups.credStepInjection": {
    message: "認証情報の挿入",
    description:
      "Step of the rule dialog: how the secret is added to a request",
  },
  "sandboxGroups.credStepInjectionHelp": {
    message: "一致するリクエストに追加する値を選択します。",
    description: "Sentence under the Credential Injection step's heading",
  },
  "sandboxGroups.credStepReview": {
    message: "概要",
    description: "Last step of New Traffic Rule",
  },
  "sandboxGroups.credStepReviewHelp": {
    message: "トラフィック照合ルールを確認して作成します。",
    description: "Sentence under the Summary step's heading",
  },
  "sandboxGroups.credSetUpProvider": {
    message: "{provider} を設定",
    description: "Basics step heading after choosing a provider preset",
  },
  "sandboxGroups.credSetUpCustom": {
    message: "認証情報を設定",
    description: "Basics step heading after choosing Custom",
  },
  "sandboxGroups.credSetUpKeys": {
    message: "<a>{name}</a> で API キーを作成し、ここで共有してください。",
    description:
      "Basics' sentence after choosing a preset; <a> links to the page where the provider's keys are made, which {name} names",
  },
  "sandboxGroups.credKeysBex": {
    message: "bex のアカウント設定",
    description:
      "The page of bex's account settings where API keys are made, linked from the bex API preset",
  },
  "sandboxGroups.credKeysOpenAI": {
    message: "OpenAI ダッシュボード",
    description:
      "OpenAI's page where API keys are made, linked from the ChatGPT preset",
  },
  "sandboxGroups.credKeysGoogle": {
    message: "Google AI Studio",
    description:
      "Google's page where API keys are made, linked from the Google preset",
  },
  "sandboxGroups.credKeysAnthropic": {
    message: "Claude Console",
    description:
      "Anthropic's page where API keys are made, linked from the Anthropic preset",
  },
  "sandboxGroups.credKeysGithub": {
    message: "GitHub のトークン設定",
    description:
      "GitHub's page where tokens are made, linked from the GitHub preset",
  },
  "sandboxGroups.credFieldId": {
    message: "認証情報 ID",
    description: "Form label for credential ID",
  },
  "sandboxGroups.credRequired": {
    message: "必須",
    description: "Error under a required field left empty",
  },
  "sandboxGroups.credIdInvalid": {
    message:
      "URL セーフな文字を使用してください。ID を rnd- で始めることはできません。",
    description: "Error under an invalid credential id",
  },
  "sandboxGroups.credReplaceSecret": {
    message: "シークレット値を置き換える",
    description: "Checkbox in Edit that reveals a new secret value",
  },
  "sandboxGroups.credFieldSecret": {
    message: "シークレット値",
    description: "Label of the write-only secret value",
  },
  "sandboxGroups.credSecretHelp": {
    message:
      "値は書き込み専用で、取得することはできません。空の値も使用できます。",
    description: "Help under the secret value",
  },
  "sandboxGroups.credSecretInvalid": {
    message: "改行や NULL 文字を含めず、5 KiB 以内にしてください。",
    description:
      "Error under a secret value that is too long or has line breaks",
  },
  "sandboxGroups.credHostName": {
    message: "ホスト名",
    description:
      "Label of the host a rule matches, and its Summary and version history row",
  },
  "sandboxGroups.credHostHelp": {
    message: "スキーム、ポート、ワイルドカードを含まない正確な公開ホスト名。",
    description: "Help under the host name",
  },
  "sandboxGroups.credHostReadOnlyHelp": {
    message: "ドメインを変更するには、シークレットを管理する権限が必要です。",
    description:
      "Help under the read-only host name for a caller who cannot change it",
  },
  "sandboxGroups.credHostInvalid": {
    message:
      "スキーム、ポート、ワイルドカードを含まないホスト名を入力してください。",
    description: "Error under an invalid host name",
  },
  "sandboxGroups.credAdditionalConditions": {
    message: "追加の条件",
    description:
      "Heading over the methods and paths a rule matches, and the Summary section showing them",
  },
  "sandboxGroups.credMethodsLegend": {
    message: "HTTP メソッド",
    description: "Legend of the HTTP method checkboxes",
  },
  "sandboxGroups.credMethodsHelp": {
    message: "この認証情報を使用できるリクエストメソッドを選択します。",
    description: "Help under the HTTP methods legend",
  },
  "sandboxGroups.credPaths": {
    message: "パス",
    description:
      "Label of the paths a rule matches, and its Summary and version history row",
  },
  "sandboxGroups.credPathsHelp": {
    message: "1 行に 1 つのパス。すべてのパスを許可するには空のままにします。",
    description: "Help under the paths",
  },
  "sandboxGroups.credPathsInvalid": {
    message:
      "/ で始まるパスを使用してください。ワイルドカードでリクエストパスの 1 つ以上のセグメントに一致させられます",
    description: "Error under paths that are not exact absolute paths",
  },
  "sandboxGroups.credPathExamples": {
    message: "パスの例",
    description:
      "Accessible name and title of the popover explaining path wildcards",
  },
  "sandboxGroups.credPathExamplesHelp": {
    message:
      "パスではワイルドカードを使って、リクエストパスの 1 つ以上のセグメントに一致させることができます。",
    description: "First sentence of the Path examples popover",
  },
  "sandboxGroups.credPathExamplesPath": {
    message: "パス",
    description: "Column header of the Path examples table: the path",
  },
  "sandboxGroups.credPathExamplesDescription": {
    message: "説明",
    description:
      "Column header of the Path examples table: what the path matches",
  },
  "sandboxGroups.credPathExampleExact": {
    message: "パスがちょうど <c>/user</c> のリクエストに一致します。",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credPathExampleOne": {
    message:
      "<c>/users</c> と <c>/repos</c> の間にセグメントがちょうど 1 つあるリクエストに一致します (例: <c>/users/example/repos</c>)。",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credPathExampleMany": {
    message:
      "<c>/users</c> と <c>/repos</c> の間にセグメントが 1 つ以上あるリクエストに一致します。",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credValues": {
    message: "値",
    description:
      "Legend over the injection type, name and template, and the Summary section showing them",
  },
  "sandboxGroups.credValuesHelp": {
    message:
      "シークレットを入れる位置に {token} を使用します。例: Bearer {token}",
    description:
      "Sentence under the Values legend; {token} is the secret placeholder",
  },
  "sandboxGroups.credInjectionType": {
    message: "挿入タイプ",
    description: "Hidden label of the injection type select",
  },
  "sandboxGroups.credInjectionHeader": {
    message: "ヘッダー",
    description: "Injection type: an HTTP header",
  },
  "sandboxGroups.credInjectionBasic": {
    message: "Basic 認証",
    description: "Injection type: HTTP Basic authentication",
  },
  "sandboxGroups.credInjectionCookie": {
    message: "クッキー",
    description: "Injection type option for HTTP cookie",
  },
  "sandboxGroups.credInjectionQuery": {
    message: "クエリパラメーター",
    description: "Injection type: a URL query parameter",
  },
  "sandboxGroups.credHeaderName": {
    message: "ヘッダー名",
    description:
      "Hidden label and placeholder of the header a Header injection sets",
  },
  "sandboxGroups.credCookieName": {
    message: "Cookie 名",
    description:
      "Hidden label and placeholder of the cookie a Cookie injection sets",
  },
  "sandboxGroups.credQueryName": {
    message: "クエリパラメーター名",
    description:
      "Hidden label and placeholder of the parameter a Query parameter injection sets",
  },
  "sandboxGroups.credTemplate": {
    message: "値テンプレート",
    description:
      "Hidden label of the value template, and its version history row",
  },
  "sandboxGroups.credTemplateInvalid": {
    message: "{token} は 5 回までにし、ほかの置換は含めないでください。",
    description:
      "Error under an invalid value template; {token} is the secret placeholder",
  },
  "sandboxGroups.credCurrentSecret": {
    message: "現在のシークレット値",
    description: "Note in Edit that the stored secret stays",
  },
  "sandboxGroups.credMethods": {
    message: "メソッド",
    description:
      "Summary and version history row: the HTTP methods a rule matches",
  },
  "sandboxGroups.credRequestsMatching": {
    message: "一致するリクエスト",
    description: "Summary section: the host a rule matches",
  },
  "sandboxGroups.credEdit": {
    message: "編集",
    description: "Button on each Summary section that returns to its step",
  },
  "sandboxGroups.credEditRequestsMatching": {
    message: "一致するリクエストを編集",
    description:
      "Accessible name of the Summary's Edit button for Requests matching",
  },
  "sandboxGroups.credEditAdditionalConditions": {
    message: "追加の条件を編集",
    description:
      "Accessible name of the Summary's Edit button for Additional conditions",
  },
  "sandboxGroups.credEditValues": {
    message: "値を編集",
    description: "Accessible name of the Summary's Edit button for Values",
  },
  "sandboxGroups.credBack": {
    message: "戻る",
    description: "Button that returns to the previous step",
  },
  "sandboxGroups.credContinue": {
    message: "続行",
    description: "Button that checks a step and opens the next",
  },
  "sandboxGroups.credCreateRule": {
    message: "ルールを作成",
    description: "Button on Summary that creates the rule",
  },
  "sandboxGroups.credSave": {
    message: "保存",
    description: "Button that saves an edited credential",
  },
  "sandboxGroups.credSaveError": {
    message:
      "認証情報を保存できませんでした。設定と権限を確認してから、もう一度お試しください。",
    description: "Fallback when saving a credential fails",
  },
  "sandboxGroups.credDiscardTitle": {
    message: "保存されていない変更を破棄しますか?",
    description: "Title asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credDiscardBody": {
    message: "この認証情報への変更は保存されていません。",
    description: "Body asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credKeepEditing": {
    message: "編集を続ける",
    description: "Button that returns to the credential dialog",
  },
  "sandboxGroups.credDiscard": {
    message: "破棄",
    description: "Button that closes the credential dialog without saving",
  },
  "sandboxGroups.credUnsavedLabel": {
    message: "認証情報",
    description:
      "What the page's unsaved-changes warning names while a credential dialog has changes",
  },
  "sandboxGroups.credUpdatedOn": {
    message: "{date} に更新",
    description:
      "Date the edited credential last changed, in Edit's side panel",
  },
  "sandboxGroups.credNoVersion": {
    message: "利用可能なバージョンはありません",
    description: "Edit's side panel when the credential has no version",
  },
  "sandboxGroups.credSettingsNav": {
    message: "認証情報の設定",
    description: "Accessible name of Edit's step navigation",
  },
  "sandboxGroups.credHistoryLabel": {
    message: "{id} の履歴",
    description: "Accessible name of a credential's version history",
  },
  "sandboxGroups.credHistoryDescription": {
    message: "認証情報の設定とバージョン履歴。シークレット値は表示されません。",
    description: "Sentence under the version history's title",
  },
  "sandboxGroups.credInjection": {
    message: "挿入",
    description: "Version history row: how a credential is injected",
  },
  "sandboxGroups.credHistoryError": {
    message: "バージョン履歴を読み込めませんでした。",
    description: "Version history when its versions could not be read",
  },
  "sandboxGroups.credVersionsHeading": {
    message: "バージョン",
    description: "Heading of a credential's retained versions",
  },
  "sandboxGroups.credVersionsHelp": {
    message:
      "復元すると、選択したバージョンの設定とシークレット値を使用して新しいリビジョンが作成されます。",
    description: "Sentence under the Versions heading",
  },
  "sandboxGroups.credNoVersions": {
    message: "保持されているバージョンはありません。",
    description: "Version history with no retained versions",
  },
  "sandboxGroups.credVersion": {
    message: "バージョン {version}",
    description: "A retained version",
  },
  "sandboxGroups.credVersionCurrent": {
    message: "バージョン {version} (現在)",
    description: "The version a credential is on",
  },
  "sandboxGroups.credRestoreVersion": {
    message: "バージョン {version} を復元",
    description: "Button that restores a version",
  },
  "sandboxGroups.credFingerprint": {
    message: "フィンガープリント: {fingerprint}",
    description: "A version's fingerprint",
  },
  "sandboxGroups.credRestoredFrom": {
    message: "バージョン {version} から復元",
    description: "The version a restored version was copied from",
  },
  "sandboxGroups.credRestoreTitle": {
    message: "バージョン {version} を復元しますか?",
    description: "Title of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreBody": {
    message:
      "{id} の現在の設定とシークレットが置き換えられます。一致するリクエストは復元された認証情報を使用します。",
    description: "Body of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreConfirm": {
    message: "バージョンを復元",
    description: "Button that confirms a restore",
  },
  "sandboxGroups.credRestoreError": {
    message:
      "このバージョンを復元できませんでした。保持されていない可能性があります。バージョン履歴を閉じて開き直すと更新されます。",
    description: "Fallback when restoring a version fails",
  },
  "sandboxGroups.credErrorExists": {
    message: "このグループには ID「{id}」の認証情報がすでに存在します。",
    description: "Inline error when creating a duplicate credential ID",
  },
  "sandboxGroups.credErrorBusy": {
    message:
      "このグループで別の認証情報の更新が進行中です。しばらくしてから再試行してください。",
    description:
      "Error when concurrent credential writes contend on the group lock",
  },
  "sandboxGroups.credErrorUnavailable": {
    message: "認証情報ストレージは現在利用できません。",
    description:
      "Error when OpenBao credential storage is unconfigured or unreachable",
  },
  "sandboxGroups.credErrorVersionNotFound": {
    message: "その認証情報バージョンは保持されていません。",
    description: "Error when restoring an evicted or unknown version",
  },
};

export default jaSandboxGroups;
