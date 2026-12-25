const jaGit: Record<string, string> = {
  "git.title": "GitHub を接続",
  "git.description":
    "GitHub アカウントを接続すると、プライベートリポジトリをデプロイでき、インストール済みのすべてのリポジトリでゼロ設定のプッシュ時デプロイを利用できます。",
  "git.connectedBadge": "接続済み",
  "git.disconnectedBody":
    "このワークスペースがデプロイ元とする GitHub アカウントと Organization を接続します。GitHub にリダイレクトされます。",
  "git.connectButton": "GitHub アカウントを接続",
  "git.connectAnotherButton": "別のアカウントを接続",
  "git.installAnotherButton": "別の GitHub アカウントにインストール",
  "git.connectedAs": "接続中のアカウント",
  "git.manageAccess": "GitHub でリポジトリのアクセスを管理",
  "git.disconnectButton": "接続を解除",
  "git.disconnectConfirmTitle": "GitHub の接続を解除しますか？",
  "git.disconnectConfirmBody":
    "再接続するまで、プライベートリポジトリのデプロイとハンズフリーのプッシュ時デプロイは停止します。アプリのインストールは、GitHub 側で削除するまで残ります。",
  "git.cancel": "キャンセル",
  "git.unavailableTitle": "GitHub 連携が設定されていません",
  "git.unavailableBody":
    "この bex のデプロイメントには、GitHub App が設定されていません。プラットフォームの運用担当者に、BEX_GITHUB_APP_ID、BEX_GITHUB_APP_PRIVATE_KEY、BEX_GITHUB_APP_SLUG の設定を依頼してください。",
  "git.errorTitle": "GitHub の接続を読み込めませんでした",
  "git.errorBody":
    "問題が発生しました。しばらくしてからもう一度お試しください。",
  "git.connectError": "GitHub の接続を開始できませんでした。",
  "git.callbackErrorTitle": "GitHub の接続が完了しませんでした",
  "git.callbackErrorExpired":
    "この接続リクエストは期限切れです。「GitHub アカウントを接続」を選択して、もう一度お試しください。",
  "git.callbackErrorExpiredInstalled":
    "GitHub にアプリはインストールされましたが、関連付けが完了する前にこの接続リクエストの期限が切れました。「GitHub アカウントを接続」を選択し、そのアカウントを選んで接続を完了してください。",
  "git.callbackErrorInvalid":
    "この接続リクエストを確認できませんでした。「GitHub アカウントを接続」を選択して、もう一度お試しください。",
  "git.callbackErrorLoginRequired":
    "このワークスペースで許可されているログイン方法で bex に再度ログインしてから、「GitHub アカウントを接続」を選択して、もう一度お試しください。",
  "git.callbackErrorMissing":
    "この GitHub のインストールは、まだワークスペースに接続されていません。すでにアプリがあるアカウントでは、GitHub はインストールフローを完了できません。「GitHub アカウントを接続」を選択し、そのアカウントを選んでください。",
  "git.callbackErrorNoClaimable":
    "管理している GitHub アカウントが見つかりませんでした。正しい GitHub ユーザーで認可したか確認するか、先にそのアカウントに bex GitHub App をインストールしてください。",
  "git.callbackErrorAmbiguous":
    "管理している GitHub アカウントが複数見つかりましたが、選択を記録できませんでした。「GitHub アカウントを接続」を選択して、最初からやり直してください。",
  "git.claimSelectionTitle": "接続する GitHub アカウントを選択",
  "git.claimSelectionBody":
    "これらの GitHub アカウントには bex GitHub App がインストールされており、あなたが管理しています。このワークスペースに接続するアカウントを選ぶか、別のアカウントに App をインストールしてください。",
  "git.claimSelectionEmpty":
    "管理している GitHub アカウントには、まだ bex GitHub App がインストールされていません。接続するには、いずれかのアカウントにインストールしてください。",
  "git.claimSelectionGoneTitle": "この選択は期限切れです",
  "git.claimSelectionGoneBody":
    "「GitHub アカウントを接続」を選択して、最初からやり直してください。",
  "git.selectClaimError": "その GitHub アカウントを接続できませんでした。",
  "git.claimConnectedToast": "{account} をこのワークスペースに接続しました。",
  "git.callbackErrorGeneric":
    "GitHub は接続を完了できませんでした。「GitHub アカウントを接続」を選択して、もう一度お試しください。",
  "git.callbackErrorInstallRequested":
    "bex GitHub App のインストールリクエストを Organization のオーナーに送信しました。オーナーのいずれかが承認したら、もう一度接続してください。",
  "git.disconnectSuccess": "GitHub の接続を解除しました。",
  "git.disconnectError": "GitHub の接続を解除できませんでした。",
  "git.credentialsTrigger": "認証情報 ({count})",
  "git.credentialsMenuLabel": "認証情報",
  "git.credentialsAccountsHeading": "アカウントと組織",
  "git.repoCount_other": "{count} 件のリポジトリ",
  "git.openInGitHub": "GitHub で開く",
  "git.configureInGitHub": "GitHub で設定",
  "git.disconnectAccount": "{account} の接続を解除",
  "git.branchNotFound":
    "このリポジトリにブランチが見つかりません。別のブランチを選択してください。",
  "git.branchLookupFailed":
    "そのブランチを確認できませんでした。もう一度お試しください。",
};

export default jaGit;
