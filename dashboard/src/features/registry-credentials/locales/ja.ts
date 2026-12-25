const jaRegistryCredentials: Record<string, string> = {
  "registryCredentials.title": "レジストリ認証情報",
  "registryCredentials.description":
    "プライベートな外部イメージレジストリ（Docker Hub、GHCR、GitLab Container Registry、ECR など）の認証情報です。既存イメージのサービスがイメージを取得できるようになります。",
  "registryCredentials.colName": "名前",
  "registryCredentials.rowCount_other": "合計 {count} 行",
  "registryCredentials.colCreatedBy": "作成者",
  "registryCredentials.colCreated": "作成日時",
  "registryCredentials.colRegistry": "レジストリ",
  "registryCredentials.colUpdated": "更新日時",
  "registryCredentials.actions": "{name} の操作",
  "registryCredentials.remove": "削除",
  "registryCredentials.removeTitle": "認証情報を削除",
  "registryCredentials.removeBody":
    "{name} をレジストリ認証情報から削除してもよろしいですか？",
  "registryCredentials.removeWarning":
    "この認証情報を使ってプライベートイメージにアクセスできなくなります。この操作は元に戻せません。",
  "registryCredentials.removeConfirm": "認証情報を削除",
  "registryCredentials.removeSuccess": "{name} を削除しました",
  "registryCredentials.removeError": "{name} を削除できませんでした",
  "registryCredentials.replaceTitle": "認証情報の置き換えと削除",
  "registryCredentials.replaceBody_other":
    "{count} 件のサービスがこの認証情報を使用しています。削除する前に、新しい認証情報に切り替えてください。",
  "registryCredentials.replaceChoice": "置き換え先の認証情報",
  "registryCredentials.replaceSelect": "認証情報を選択",
  "registryCredentials.replaceNew": "新しい認証情報を追加",
  "registryCredentials.replaceValidate": "置き換え先を検証",
  "registryCredentials.replaceConfirm": "置き換えて削除",
  "registryCredentials.replaceInvalidServices":
    "置き換え先の認証情報では {services} のイメージを取得できません。",
  "registryCredentials.replaceError":
    "レジストリ認証情報を置き換えられませんでした。",
  "registryCredentials.replaceLoadError":
    "この認証情報を使用するサービスを確認できませんでした。",
  "registryCredentials.replaceRetry": "再試行",
  "registryCredentials.replaceChange": "置き換え先を変更",
  "registryCredentials.replaceSuccess_other":
    "{name} を削除し、{count} 件のサービスを更新しました。",
  "registryCredentials.emptyTitle": "レジストリ認証情報はありません",
  "registryCredentials.emptyBody":
    "認証情報を追加すると、サービスがプライベートレジストリからイメージを取得できます。",
  "registryCredentials.forbiddenTitle": "権限がありません",
  "registryCredentials.forbiddenBody":
    "このワークスペースのレジストリ認証情報を管理する権限がありません。",
  "registryCredentials.errorTitle": "レジストリ認証情報を読み込めませんでした",
  "registryCredentials.errorBody":
    "問題が発生しました。もう一度お試しください。",
  "registryCredentials.create": "認証情報を追加",
  "registryCredentials.createTitle": "認証情報を追加",
  "registryCredentials.createDescription":
    "外部の{link}の保存について詳しく見る。",
  "registryCredentials.fieldUsername": "ユーザー名",
  "registryCredentials.fieldAuthToken": "パーソナルアクセストークン",
  "registryCredentials.usernameControl": "制御文字は使用できません",
  "registryCredentials.usernameTooLong": "253 バイト以内で入力してください",
  "registryCredentials.authTokenTooLong": "64 KiB 以内で入力してください",
  "registryCredentials.fieldName": "名前",
  "registryCredentials.createCancel": "キャンセル",
  "registryCredentials.createSubmit": "認証情報を追加",
  "registryCredentials.createSuccess": "{host} の認証情報を追加しました",
  "registryCredentials.createError": "レジストリ認証情報を追加できませんでした",
  "registryCredentials.edit": "編集",
  "registryCredentials.editTitle": "レジストリ認証情報を編集",
  "registryCredentials.editDescription":
    "認証情報の名前やユーザー名の変更、トークンのローテーションができます。レジストリは変更できません。",
  "registryCredentials.editSubmit": "変更を保存",
  "registryCredentials.fieldAuthTokenKeep":
    "現在のトークンを維持する場合は空欄のままにしてください",
  "registryCredentials.fieldAuthTokenKeepHint":
    "保存済みのトークンは表示されません。ローテーションする場合のみ新しい値を入力してください。",
  "registryCredentials.updateSuccess": "レジストリ認証情報を更新しました。",
  "registryCredentials.updateError":
    "レジストリ認証情報を更新できませんでした。",
  "registryCredentials.createDescriptionLink": "レジストリ認証情報",
  "registryCredentials.fieldNamePlaceholder": "マイ認証情報",
  "registryCredentials.fieldRegistry": "レジストリ",
  "registryCredentials.fieldRegistryPlaceholder": "レジストリを選択",
  "registryCredentials.fieldAuthTokenOrPassword":
    "パーソナルアクセストークンまたはパスワード",
  "registryCredentials.helpGithub":
    "{link} の {path} で、{permission} 権限を持つパーソナルアクセストークンを作成してください。",
  "registryCredentials.helpGitlab":
    "{link} で {path} に移動し、{permission} 権限を持つパーソナルアクセストークンを作成してください。",
  "registryCredentials.helpDocker":
    "Docker Hub のユーザー名とパスワードを入力するか、{link} の {path} で {permission} アクセス権限を持つアクセストークンを作成し、パスワードの代わりに使用してください。",
  "registryCredentials.helpGoogle":
    "{link} で {permission} 権限を持つサービスアカウントを作成してください。",
  "registryCredentials.helpEcr":
    "ユーザー名は ECR リポジトリを所有する AWS アカウント ID です。パーソナルアクセストークンは {command} コマンドを実行して取得します。詳しくは{link}を参照してください。",
  "registryCredentials.helpEcrLink": "AWS のドキュメント",
  "registryCredentials.fieldRegistryImmutable":
    "レジストリは作成後に変更できません。",
};

export default jaRegistryCredentials;
