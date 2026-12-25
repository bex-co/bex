const jaSandboxGroups: Record<string, string> = {
  "sandboxGroups.createTitle": "新しいサンドボックスグループ",
  "sandboxGroups.createDescription":
    "サンドボックスグループは、グループ内で同時にアクティブにできるサンドボックスの数に上限を設けます。グループ名はワークスペース内で一意である必要があります。",
  "sandboxGroups.fieldName": "名前",
  "sandboxGroups.fieldNamePlaceholder": "サンドボックスグループの一意の名前",
  "sandboxGroups.projectAssignmentDescription":
    "作成後、このサンドボックスグループをプロジェクトと環境に追加します。",
  "sandboxGroups.createCancel": "キャンセル",
  "sandboxGroups.createSubmit": "サンドボックスグループを作成",
  "sandboxGroups.createError":
    "サンドボックスグループを作成できませんでした。もう一度お試しください。",
  "sandboxGroups.errorNameTaken": "この名前はすでに使用されています",
  "sandboxGroups.errorNameInvalid":
    "グループ名は 1 〜 {max} 文字で、先頭と末尾に空白を含めず、制御文字も使用できません。",
  "sandboxGroups.errorLimitReached_other":
    "このワークスペースはサンドボックスグループの上限である {count} 個にすでに達しています。",
  "sandboxGroups.errorLimitReachedGeneric":
    "このワークスペースはサンドボックスグループの上限に達しています。",
  "sandboxGroups.errorLimitTitle": "サンドボックスグループの上限に達しました",
  "sandboxGroups.errorPaymentTitle": "支払い方法が必要です",
  "sandboxGroups.errorPaymentRequired":
    "サンドボックスを作成するには、このワークスペースに支払い方法を追加してください。",
  "sandboxGroups.addPaymentMethodAction": "支払い方法を追加",
  "sandboxGroups.previewBadge": "プレビュー",
  "sandboxGroups.createdTitle": "サンドボックスグループを作成しました",
  "sandboxGroups.createdDescription":
    "{name} の準備ができました。このグループにサンドボックスを作成するときは、その ID を sandboxGroupId として渡してください。",
  "sandboxGroups.createdDone": "完了",
  "sandboxGroups.fieldId": "ID",
  "sandboxGroups.fieldDefault": "デフォルトグループ",
  "sandboxGroups.defaultYes": "はい",
  "sandboxGroups.defaultNo": "いいえ",
  "sandboxGroups.fieldConcurrencyLimit": "同時実行数の上限",
  "sandboxGroups.copyId": "サンドボックスグループ ID をコピー",
  "sandboxGroups.copied": "サンドボックスグループ ID をコピーしました",
  "sandboxGroups.copyError":
    "サンドボックスグループ ID をコピーできませんでした",
  "sandboxGroups.environmentLoading": "環境を読み込み中",
  "sandboxGroups.environmentsError":
    "環境を読み込めませんでした。環境を指定せずにグループを作成することはできます。",
  "sandboxGroups.errorEnvironmentGone":
    "その環境はもう存在しません。別の環境を選ぶか、環境なしを選んでください。",
  "sandboxGroups.pageTitle": "サンドボックスグループ",
  "sandboxGroups.pageDescription":
    "各グループのサンドボックス同時実行上限とアウトバウンド認証情報を管理します。",
  "sandboxGroups.resourceType": "サンドボックスグループ",
  "sandboxGroups.backToList": "サンドボックスグループ一覧に戻る",
  "sandboxGroups.defaultBadge": "デフォルト",
  "sandboxGroups.statusReady": "準備完了",
  "sandboxGroups.listLoadError":
    "サンドボックスグループを読み込めませんでした。もう一度お試しください。",
  "sandboxGroups.listEmptyTitle": "サンドボックスグループがまだありません",
  "sandboxGroups.listEmptyDescription":
    "サンドボックスグループを作成して同時実行上限やアウトバウンド認証情報を設定します。",
  "sandboxGroups.manageCredentialsButton": "認証情報",
  "sandboxGroups.detailLoadError":
    "このサンドボックスグループを読み込めませんでした。もう一度お試しください。",
  "sandboxGroups.credColActions": "操作",
  "sandboxGroups.credPageDescription":
    "シークレットを安全に保ちます。認証情報ブローカーは、このグループのすべてのサンドボックスから送信される一致するリクエストに認証情報を追加するため、サンドボックスのコードがそれを目にすることはありません。",
  "sandboxGroups.credRules": "ルール",
  "sandboxGroups.credAddRule": "ルールを追加",
  "sandboxGroups.credLimitReached":
    "このグループはルールの上限 ({max} 件) に達しています。",
  "sandboxGroups.credSaved": "認証情報を保存しました。",
  "sandboxGroups.credRestored": "認証情報のバージョンを復元しました。",
  "sandboxGroups.credDeleted": "認証情報を削除しました。",
  "sandboxGroups.credLoadError": "認証情報を読み込めませんでした。",
  "sandboxGroups.credEmptyTitle": "ルールはまだありません",
  "sandboxGroups.credEmptyAdmin":
    "ルールを追加して、認証情報を受け取る送信リクエストを選択します。",
  "sandboxGroups.credEmptyReadOnly":
    "このサンドボックスグループのルールを追加するよう、ワークスペースの管理者に依頼してください。",
  "sandboxGroups.credNoViewPermission":
    "このサンドボックスグループの認証情報を表示する権限がありません。",
  "sandboxGroups.credDisabled": "無効",
  "sandboxGroups.credEnabled": "有効",
  "sandboxGroups.credAllMethods": "すべてのメソッド",
  "sandboxGroups.credAllPaths": "すべてのパス",
  "sandboxGroups.credActionsLabel": "{id} の操作",
  "sandboxGroups.credMenuHistory": "バージョン履歴",
  "sandboxGroups.credMenuEdit": "認証情報を編集",
  "sandboxGroups.credMenuDelete": "認証情報を削除",
  "sandboxGroups.credDeleteTitle": "認証情報を削除しますか?",
  "sandboxGroups.credDeleteBody":
    "一致するリクエストはこの認証情報を受け取らなくなります。保持されているバージョンも削除されます。",
  "sandboxGroups.credDeleteError":
    "認証情報を削除できませんでした。もう一度お試しください。",
  "sandboxGroups.credNewRuleTitle": "新しいルール",
  "sandboxGroups.credStepProviderHelp": "どの種類の認証情報ですか?",
  "sandboxGroups.credPresetCustom": "カスタム",
  "sandboxGroups.credStepBasics": "基本",
  "sandboxGroups.credStepBasicsHelp":
    "認証情報に名前を付け、シークレット値を追加します。",
  "sandboxGroups.credStepMatching": "トラフィックの照合",
  "sandboxGroups.credStepMatchingHelp":
    "認証情報を受け取るリクエストを選択します。",
  "sandboxGroups.credStepInjection": "認証情報の挿入",
  "sandboxGroups.credStepInjectionHelp":
    "一致するリクエストに追加する値を選択します。",
  "sandboxGroups.credStepReview": "概要",
  "sandboxGroups.credStepReviewHelp":
    "トラフィック照合ルールを確認して作成します。",
  "sandboxGroups.credSetUpProvider": "{provider} を設定",
  "sandboxGroups.credSetUpCustom": "認証情報を設定",
  "sandboxGroups.credSetUpKeys":
    "<a>{name}</a> で API キーを作成し、ここで共有してください。",
  "sandboxGroups.credKeysBex": "bex のアカウント設定",
  "sandboxGroups.credKeysOpenAI": "OpenAI ダッシュボード",
  "sandboxGroups.credKeysGoogle": "Google AI Studio",
  "sandboxGroups.credKeysAnthropic": "Claude Console",
  "sandboxGroups.credKeysGithub": "GitHub のトークン設定",
  "sandboxGroups.credFieldId": "認証情報 ID",
  "sandboxGroups.credRequired": "必須",
  "sandboxGroups.credIdInvalid":
    "URL セーフな文字を使用してください。ID を rnd- で始めることはできません。",
  "sandboxGroups.credReplaceSecret": "シークレット値を置き換える",
  "sandboxGroups.credFieldSecret": "シークレット値",
  "sandboxGroups.credSecretHelp":
    "値は書き込み専用で、取得することはできません。空の値も使用できます。",
  "sandboxGroups.credSecretInvalid":
    "改行や NULL 文字を含めず、5 KiB 以内にしてください。",
  "sandboxGroups.credHostName": "ホスト名",
  "sandboxGroups.credHostHelp":
    "スキーム、ポート、ワイルドカードを含まない正確な公開ホスト名。",
  "sandboxGroups.credHostReadOnlyHelp":
    "ドメインを変更するには、シークレットを管理する権限が必要です。",
  "sandboxGroups.credHostInvalid":
    "スキーム、ポート、ワイルドカードを含まないホスト名を入力してください。",
  "sandboxGroups.credAdditionalConditions": "追加の条件",
  "sandboxGroups.credMethodsLegend": "HTTP メソッド",
  "sandboxGroups.credMethodsHelp":
    "この認証情報を使用できるリクエストメソッドを選択します。",
  "sandboxGroups.credPaths": "パス",
  "sandboxGroups.credPathsHelp":
    "1 行に 1 つのパス。すべてのパスを許可するには空のままにします。",
  "sandboxGroups.credPathsInvalid":
    "/ で始まるパスを使用してください。ワイルドカードでリクエストパスの 1 つ以上のセグメントに一致させられます",
  "sandboxGroups.credPathExamples": "パスの例",
  "sandboxGroups.credPathExamplesHelp":
    "パスではワイルドカードを使って、リクエストパスの 1 つ以上のセグメントに一致させることができます。",
  "sandboxGroups.credPathExamplesPath": "パス",
  "sandboxGroups.credPathExamplesDescription": "説明",
  "sandboxGroups.credPathExampleExact":
    "パスがちょうど <c>/user</c> のリクエストに一致します。",
  "sandboxGroups.credPathExampleOne":
    "<c>/users</c> と <c>/repos</c> の間にセグメントがちょうど 1 つあるリクエストに一致します (例: <c>/users/example/repos</c>)。",
  "sandboxGroups.credPathExampleMany":
    "<c>/users</c> と <c>/repos</c> の間にセグメントが 1 つ以上あるリクエストに一致します。",
  "sandboxGroups.credValues": "値",
  "sandboxGroups.credValuesHelp":
    "シークレットを入れる位置に {token} を使用します。例: Bearer {token}",
  "sandboxGroups.credInjectionType": "挿入タイプ",
  "sandboxGroups.credInjectionHeader": "ヘッダー",
  "sandboxGroups.credInjectionBasic": "Basic 認証",
  "sandboxGroups.credInjectionCookie": "クッキー",
  "sandboxGroups.credInjectionQuery": "クエリパラメーター",
  "sandboxGroups.credHeaderName": "ヘッダー名",
  "sandboxGroups.credCookieName": "Cookie 名",
  "sandboxGroups.credQueryName": "クエリパラメーター名",
  "sandboxGroups.credTemplate": "値テンプレート",
  "sandboxGroups.credTemplateInvalid":
    "{token} は 5 回までにし、ほかの置換は含めないでください。",
  "sandboxGroups.credCurrentSecret": "現在のシークレット値",
  "sandboxGroups.credMethods": "メソッド",
  "sandboxGroups.credRequestsMatching": "一致するリクエスト",
  "sandboxGroups.credEdit": "編集",
  "sandboxGroups.credEditRequestsMatching": "一致するリクエストを編集",
  "sandboxGroups.credEditAdditionalConditions": "追加の条件を編集",
  "sandboxGroups.credEditValues": "値を編集",
  "sandboxGroups.credBack": "戻る",
  "sandboxGroups.credContinue": "続行",
  "sandboxGroups.credCreateRule": "ルールを作成",
  "sandboxGroups.credSave": "保存",
  "sandboxGroups.credSaveError":
    "認証情報を保存できませんでした。設定と権限を確認してから、もう一度お試しください。",
  "sandboxGroups.credDiscardTitle": "保存されていない変更を破棄しますか?",
  "sandboxGroups.credDiscardBody": "この認証情報への変更は保存されていません。",
  "sandboxGroups.credKeepEditing": "編集を続ける",
  "sandboxGroups.credDiscard": "破棄",
  "sandboxGroups.credUnsavedLabel": "認証情報",
  "sandboxGroups.credUpdatedOn": "{date} に更新",
  "sandboxGroups.credNoVersion": "利用可能なバージョンはありません",
  "sandboxGroups.credSettingsNav": "認証情報の設定",
  "sandboxGroups.credHistoryLabel": "{id} の履歴",
  "sandboxGroups.credHistoryDescription":
    "認証情報の設定とバージョン履歴。シークレット値は表示されません。",
  "sandboxGroups.credInjection": "挿入",
  "sandboxGroups.credHistoryError": "バージョン履歴を読み込めませんでした。",
  "sandboxGroups.credVersionsHeading": "バージョン",
  "sandboxGroups.credVersionsHelp":
    "復元すると、選択したバージョンの設定とシークレット値を使用して新しいリビジョンが作成されます。",
  "sandboxGroups.credNoVersions": "保持されているバージョンはありません。",
  "sandboxGroups.credVersion": "バージョン {version}",
  "sandboxGroups.credVersionCurrent": "バージョン {version} (現在)",
  "sandboxGroups.credRestoreVersion": "バージョン {version} を復元",
  "sandboxGroups.credFingerprint": "フィンガープリント: {fingerprint}",
  "sandboxGroups.credRestoredFrom": "バージョン {version} から復元",
  "sandboxGroups.credRestoreTitle": "バージョン {version} を復元しますか?",
  "sandboxGroups.credRestoreBody":
    "{id} の現在の設定とシークレットが置き換えられます。一致するリクエストは復元された認証情報を使用します。",
  "sandboxGroups.credRestoreConfirm": "バージョンを復元",
  "sandboxGroups.credRestoreError":
    "このバージョンを復元できませんでした。保持されていない可能性があります。バージョン履歴を閉じて開き直すと更新されます。",
  "sandboxGroups.credErrorExists":
    "このグループには ID「{id}」の認証情報がすでに存在します。",
  "sandboxGroups.credErrorBusy":
    "このグループで別の認証情報の更新が進行中です。しばらくしてから再試行してください。",
  "sandboxGroups.credErrorUnavailable":
    "認証情報ストレージは現在利用できません。",
  "sandboxGroups.credErrorVersionNotFound":
    "その認証情報バージョンは保持されていません。",
};

export default jaSandboxGroups;
