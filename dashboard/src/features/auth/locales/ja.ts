const jaAuth: Record<string, string> = {
  "auth.loginTitle": "おかえりなさい",
  "auth.loginSubtitle": "アカウントにログインしてください",
  "auth.registerTitle": "アカウントを作成",
  "auth.registerSubtitle": "詳細を入力して始めましょう",
  "auth.alreadySignedInTitle": "すでにログインしています",
  "auth.loginSignedInSubtitle":
    "このブラウザーは {email} としてログインしているため、このログインを続行できません。別のアカウントを使用すると、このアカウントはログアウトされ、もう一度ログインすることになります。",
  "auth.registerSignedInSubtitle":
    "このブラウザーは {email} としてログインしているため、この登録を続行できません。別のアカウントを使用すると、このアカウントはログアウトされ、新しいコードでもう一度登録することになります。",
  "auth.forgotPasswordTitle": "パスワードをリセット",
  "auth.forgotPasswordSubtitle":
    "アカウントのメールアドレスを入力すると、ワンタイムのアクセスコードが届きます",
  "auth.forgotPasswordSignedInSubtitle":
    "このブラウザーは {email} としてログインしているため、このパスワードのリセットを続行できません。先にログアウトしてから、メールで届くコードを使って、このアカウントまたは別のアカウントのパスワードをリセットしてください。",
  "auth.forgotPasswordSignOut": "ログアウトしてパスワードをリセット",
  "auth.resetPasswordTitle": "新しいパスワードを設定",
  "auth.registerResetPassword": "パスワードを再設定または設定",
  "auth.verificationTitle": "メールアドレスを確認",
  "auth.verificationSubtitle":
    "続行するには、アカウントに関連付けられたメールアドレスを入力してください",
  "auth.verificationRequiredSubtitle":
    "bex を引き続き使用するには、メールアドレスを確認してください",
  "auth.verificationWrongAccount": "ご自分のアカウントではありませんか？",
  "auth.verificationSignOut": "ログアウト",
  "auth.settingsTitle": "設定",
  "auth.settingsSubtitle": "ID、連携、アクセス、セキュリティを管理します。",
  "auth.settingsNavigation": "設定のセクション",
  "auth.accountSection": "アカウント",
  "auth.accountSectionSubtitle":
    "プロフィール、パスワード、2 要素認証を更新します。",
  "auth.appearanceSection": "外観",
  "auth.appearanceSectionSubtitle":
    "ダッシュボードの見た目を選びます。選択はアカウントに保存されます。",
  "auth.dashboardTheme": "ダッシュボードのテーマ",
  "auth.dashboardThemeSystem": "システム（デフォルト）",
  "auth.logExplorerTheme": "ログエクスプローラーのテーマ",
  "auth.logExplorerThemeMatch": "ダッシュボードに合わせる（デフォルト）",
  "auth.highContrastMode": "ハイコントラストモード",
  "auth.highContrastModeDescription": "操作できる要素を見やすくします。",
  "auth.highContrastEnabled": "有効",
  "auth.highContrastDisabled": "無効",
  "auth.appearanceEdit": "編集",
  "auth.appearanceCancel": "キャンセル",
  "auth.appearanceSaveChanges": "変更を保存",
  "auth.appearanceSaving": "保存中",
  "auth.integrationsSection": "連携",
  "auth.integrationsSectionSubtitle": "ソース管理を接続します。",
  "auth.accessSection": "アクセス認証情報",
  "auth.accessSectionSubtitle":
    "プログラムからのアクセスと SSH ID を管理します。",
  "auth.securityComplianceSection": "セキュリティ",
  "auth.securityComplianceSectionSubtitle":
    "アカウントのセキュリティ管理: 接続済みのエージェントとアクティブなセッション。",
  "auth.dangerZoneSection": "危険な操作",
  "auth.dangerZoneSectionSubtitle":
    "アカウントを完全に削除し、すべてのアクセスを失効します。",
  "auth.deleteAccountTitle": "アカウントを削除",
  "auth.deleteAccountDescription":
    "あなたの ID、認証情報、あなた以外にメンバーがいないワークスペースが完全に削除されます。共有ワークスペースは、他の管理者が引き続き利用できます。",
  "auth.deleteAccountWillDelete": "これらのワークスペースが削除されます",
  "auth.deleteAccountWillLeave": "これらのワークスペースから退出します",
  "auth.deleteAccountBlockedTitle":
    "先にワークスペースのオーナーシップを解決してください",
  "auth.deleteAccountBlockedDescription":
    "以下の各ワークスペースには他のメンバーがいますが、他の管理者がいません。アカウントを削除する前に、別のメンバーを昇格するか、他のメンバーを削除するか、ワークスペースを削除してください。",
  "auth.deleteAccountBlockedAction": "設定を開く",
  "auth.deleteAccountBlockedOrganizationPrimary":
    "以下の各ワークスペースは、他の人がまだ使っている組織のプライマリワークスペースです。アカウントを削除する前に、そのワークスペースの別のメンバーを管理者に昇格するか、組織の別のオーナーに、そのワークスペースへ管理者として参加してもらってください。オーナーがあなただけの場合は、先に別の人をオーナーにしてください。",
  "auth.deleteAccountBlockedLastOrganizationOwner":
    "以下の各ワークスペースの組織には、あなた以外のオーナーがいません。アカウントを削除する前に、別の人を組織オーナーにしてください。",
  "auth.deleteAccountBlockedOrganizationAction": "組織のメンバーを開く",
  "auth.deleteAccountConfirmLabel":
    "確認するには、下に {phrase} と入力してください。",
  "auth.deleteAccountSubmit": "アカウントを削除する",
  "auth.deleteAccountErrorTitle": "アカウントの削除を開始できませんでした",
  "auth.deleteAccountError":
    "アカウントの削除を開始できませんでした。もう一度お試しください。",
  "auth.deleteAccountPreviewErrorTitle": "削除のプレビューを利用できません",
  "auth.deleteAccountPreviewError":
    "ワークスペースがどうなるかを安全に判定できませんでした。何も削除されていません。",
  "auth.deleteAccountRetry": "再試行",
  "auth.errorTitle": "問題が発生しました",
  "auth.errorSubtitle": "その手順を完了できませんでした。",
  "auth.errorGeneric":
    "ログインの手順の有効期限が切れたか、完了できませんでした。ログインページからやり直してください。",
  "auth.errorBackToSignIn": "ログインに戻る",
  "auth.errorFlowExpired":
    "そのログインの手順は時間がかかりすぎて期限切れになりました。ログインページからやり直してください。",
  "auth.errorCsrf":
    "ブラウザーのセキュリティチェックが一致しませんでした。通常は、別のタブを開いたか、Cookie を削除したことが原因です。ログインページからやり直してください。",
  "auth.errorIdentityMismatch":
    "その手順は、現在ログインしているアカウントとは別のアカウントのものです。ログアウトしてから、やり直してください。",
  "auth.errorReturnToForbidden":
    "ログイン後の戻り先のアドレスは許可されていません。",
  "auth.accountDeletedTitle": "アカウントの削除を開始しました",
  "auth.accountDeletedSubtitle": "安全にログアウトしました。",
  "auth.accountDeletedStatus":
    "ワークスペースと認証情報を削除しています。このページは閉じて問題ありません。これ以上の操作は不要です。",
  "auth.accountDeletedHome": "bex に戻る",
  "auth.loggingOutTitle": "ログアウトしています...",
  "auth.loggingOutSubtitle": "セッションを終了しています。少々お待ちください。",
  "auth.loggedOutTitle": "ログアウトしました",
  "auth.loggedOutSubtitle": "ログインページへ移動しています…",
  "auth.logoutFailedTitle": "ログアウトに失敗しました",
  "auth.logoutFailedSubtitle":
    "セッションを終了できませんでした。まだログインしている可能性があります。もう一度お試しください。",
  "auth.logoutRetry": "再試行",
  "auth.logoutConfirmTitle": "ログアウトしますか？",
  "auth.logoutConfirmSubtitle": "セッションを終了してもよろしいですか？",
  "auth.logoutConfirm": "ログアウト",
  "auth.logoutCancel": "キャンセル",
  "auth.logoutTitle": "ログアウト",
  "auth.featureSecureTitle": "デフォルトで安全",
  "auth.featureSecureDescription":
    "セッションは Ory Kratos が管理します。自前で作った認証システムではなく、実績のある ID 基盤です。",
  "auth.featureDashboardTitle": "すべてのサービスを 1 つのダッシュボードで",
  "auth.featureDashboardDescription":
    "bex 上で動くあらゆるものを、1 か所からデプロイ、監視、管理できます。",
  "auth.featureOpenSourceTitle": "オープンに開発",
  "auth.featureOpenSourceDescription":
    "bex は、オープンソースの Render の代替です。",
  "auth.consentTitle": "アクセスを承認",
  "auth.consentSubtitle":
    "{client} が bex でユーザーに代わって操作することを求めています。",
  "auth.consentThirdPartyClient":
    "{client} は bex が所有・運営するアプリではありません。",
  "auth.consentPlatformClient":
    "このアプリからのログインをたった今自分で始めた場合のみ承認してください。",
  "auth.consentDeviceLogin":
    "たった今自分で bex login または render login を実行し、このコードがターミナルのコードと一致する場合のみ承認してください。",
  "auth.consentDeviceCode": "このログインのコード",
  "auth.consentClientId": "クライアント ID",
  "auth.consentRedirectOrigin": "認可コードの送信先",
  "auth.consentNoRedirectOrigin": "リダイレクトなし（デバイスフロー）",
  "auth.consentScopesTitle": "要求している内容",
  "auth.consentScopeOpenid": "あなたが誰であるかを確認する",
  "auth.consentScopeOfflineAccess":
    "再度確認せずに接続を維持する（リフレッシュトークン）",
  "auth.consentScopeProfile": "基本プロフィールを読み取る",
  "auth.consentScopeEmail": "メールアドレスを読み取る",
  "auth.consentScopeRead":
    "通常のワークスペースのリソース（サービス、ログ、メトリクス）を読み取る",
  "auth.consentScopeWrite":
    "ワークスペースのリソースを変更する（デプロイ、再起動、作成、削除）",
  "auth.consentScopeSensitive":
    "シークレットと接続文字列（環境変数、データベース URL、ファイル）を読み取る",
  "auth.consentScopeCloudAgents":
    "あなたに代わってクラウドのコーディングエージェントを実行する（コンピュート、モデルのクレジット、ワークスペースのエージェントのシークレットを使うタスクを開始し、ブランチをプッシュすることがあります）",
  "auth.consentScopeApiCompat":
    "コントロールプレーンへの完全なアクセス（従来のプラットフォームクライアントとの互換性）",
  "auth.consentAudienceTitle": "トークンが有効な範囲",
  "auth.consentRememberHint":
    "承認は 1 時間記憶されます。その後は、このエージェントが再度確認します。",
  "auth.consentApprove": "承認",
  "auth.consentDeny": "拒否",
  "auth.consentFailed": "処理を完了できませんでした。もう一度お試しください。",
  "auth.consentExpiredTitle": "認可の期限が切れました",
  "auth.consentExpiredSubtitle":
    "ここに移動する前のアプリから、もう一度接続を開始してください。",
  "auth.consentExpiredAccountReady":
    "アカウントは使用できる状態ですが、アプリからのリクエストは終了しました。ここに移動する前のアプリから、もう一度接続を開始してください。",
  "auth.consentInvalidRequestTitle": "無効な認可リクエスト",
  "auth.consentPkceRequiredSubtitle":
    "このアプリのリクエストには、必要なセキュリティパラメーターが含まれていません。アプリの開発者にお問い合わせください。",
  "auth.consentScopeRequiredSubtitle":
    "このアプリは、必要な内容を指定せずに API アクセスを要求しました。次のうち少なくとも 1 つを要求する必要があります: {scopes}。",
  "auth.consentUnavailableTitle": "認可を利用できません",
  "auth.consentUnavailableSubtitle":
    "まもなく解消されるはずです。しばらくしてから、もう一度お試しください。",
  "auth.consentSwitchAccount": "ログアウトして別のアカウントを使用",
  "auth.consentChooseAccountTitle": "アカウントを選択",
  "auth.consentChooseAccountSubtitle":
    "{client} は、選択したアカウントにアクセスできるようになります。",
  "auth.consentContinueAs": "{email} として続行",
  "auth.consentUseAnotherAccount": "別のアカウントを使用",
  "auth.consentWrongUserTitle": "別のアカウントでログインしています",
  "auth.consentWrongUserSubtitle":
    "このブラウザーのセッションは、この認可を開始したアカウントとは別のアカウントのものです。ログアウトして、もう一度お試しください。",
  "auth.deviceSuccessTitle": "デバイスを接続しました",
  "auth.deviceTitle": "デバイスを接続",
  "auth.devicePairing": "コードを確認しています…",
  "auth.deviceContinue": "続ける",
  "auth.deviceExpiredTitle": "デバイスコードの期限が切れました",
  "auth.deviceExpiredSubtitle":
    "このページにはデバイスコードが必要ですが、コードの期限が切れています。デバイスからもう一度ログインを開始してください。",
  "auth.deviceUnavailableTitle": "デバイスの認可を利用できません",
  "auth.deviceUnavailableSubtitle":
    "まもなく解消されるはずです。しばらくしてから、もう一度お試しください。",
  "auth.deviceRefusedTitle": "認可が拒否されました",
  "auth.deviceRefusedSubtitle":
    "このデバイスのリクエストを確認できませんでした。デバイスからもう一度ログインを開始してください。",
  "auth.deviceDeniedTitle": "ログインは承認されませんでした",
  "auth.deviceDeniedSubtitle":
    "デバイスはあなたのアカウントにアクセスできません。ターミナルのコマンドはコードの期限が切れるまで待機します。すぐに停止するには Ctrl+C を押してください。",
  "auth.deviceSuccessSubtitle": "ブラウザーでの認可が完了しました。",
  "auth.deviceSuccessHint": "ログイン先のアプリに戻って続行してください。",
  "auth.deviceSuccessWaiting": "ブラウザーでの認可を待っています…",
  "auth.deviceSuccessDone": "認可が完了しました。ログインしました。",
  "auth.deviceSuccessClose": "このタブは閉じて問題ありません。",
  "auth.deviceSuccessDashboard": "ダッシュボードを開く",
  "auth.profileEmailLabel": "メールアドレス",
  "auth.profileEmailPlaceholder": "メールアドレスを入力",
  "auth.profileNameLabel": "名前",
  "auth.profileNamePlaceholder": "名前を入力",
  "auth.inputPlaceholder": "{placeholder}を入力",
  "auth.showPassword": "パスワードを表示",
  "auth.hidePassword": "パスワードを非表示",
  "auth.ssoMoreOptions": "その他のオプション",
  "auth.ssoContinueWith": "または次の方法で続行",
  "auth.emailChangeOff": "現在、メールアドレスは変更できません。",
  "auth.settingsGuardUnlinkRefused":
    "Google ログインが必須のワークスペースに所属している間は、Google アカウントの連携を解除できません。先に次のワークスペースから退出してください: {workspaces}。",
  "auth.settingsGuardLinkUnverified":
    "別のログイン方法を連携する前に、メールアドレスを確認してください。",
  "auth.providerEmailUnverified":
    "そのアカウントのメールアドレスは確認されていません。プロバイダーで確認してからもう一度お試しいただくか、メールアドレスで登録してください。",
  "auth.submitThrottled":
    "試行回数が多すぎます。数分後にもう一度お試しください。",
  "auth.submitUnanswered":
    "応答がありませんでした。しばらくしてから、もう一度お試しください。",
  "auth.signedInMeanwhile":
    "このブラウザーはすでにログインしています。ページを再読み込みしてください。",
  "auth.securityKeyNameMissing":
    "セキュリティキーの名前を入力して、もう一度お試しください。",
  "auth.accountTwoFactorRequiredTitle": "二要素認証が必要です",
  "auth.accountTwoFactorRequiredBody":
    "二要素認証を有効にすると、認証を必須としているチームにアクセスできます: {teams}",
  "auth.accountTwoFactorMoreTeams": "{teams}、他 {count} 件…",
  "auth.accountTwoFactorSetup": "二要素認証を有効にする",
};

export default jaAuth;
