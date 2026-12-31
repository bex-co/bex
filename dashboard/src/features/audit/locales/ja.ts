const jaAudit: Record<string, string> = {
  "audit.title": "監査ログ",
  "audit.description":
    "このワークスペースで、誰が何をしたか（許可・拒否を問わず）を新しい順に表示します。ワークスペースの管理者のみが閲覧できます。",
  "audit.columnTimestamp": "タイムスタンプ",
  "audit.columnActor": "実行者",
  "audit.columnSource": "送信元",
  "audit.columnAction": "操作",
  "audit.columnStatus": "ステータス",
  "audit.columnResource": "リソース",
  "audit.changeRename": "名前 {from} → {to}",
  "audit.changeDomain": "ドメイン {domain}",
  "audit.changeEnvGroup": "環境グループ {name}",
  "audit.changeEnvVars": "変数 {keys}",
  "audit.changeSecretFiles": "シークレットファイル {names}",
  "audit.changeGrantScopes": "スコープ {scopes}",
  "audit.changeInstance": "インスタンス {instance}",
  "audit.statusAllowed": "許可",
  "audit.statusDenied": "拒否",
  "audit.actorUnknown": "不明",
  "audit.actorOutsider": "メンバー以外",
  "audit.oauthDelegation": "{client} · {scopes}",
  "audit.loadMore": "さらに読み込む",
  "audit.emptyTitle": "監査イベントはまだありません",
  "audit.emptyBody": "このワークスペースでの書き込み操作がここに表示されます。",
  "audit.errorTitle": "監査ログを読み込めませんでした",
  "audit.errorBody":
    "このワークスペースの監査証跡の読み込み中に問題が発生しました。もう一度お試しください。",
  "audit.unavailableTitle": "監査ログが設定されていません",
  "audit.unavailableBody":
    "この bex デプロイメントには、監査ログのストアが設定されていません。",
  "audit.planTitle": "監査ログには Pro プランが必要です",
  "audit.planBody":
    "監査ログは Pro プラン以上で利用できます。このワークスペースは Hobby プランです。",
  "audit.exportStart": "開始日（UTC）",
  "audit.exportEnd": "終了日（UTC）",
  "audit.exportCSV": "CSV でエクスポート",
  "audit.exportHint":
    "最大 {days} 日分のイベント（タイムスタンプ、実行者、イベント、ステータス、メタデータ）をエクスポートします。",
  "audit.exportRangeOrder": "終了日は開始日と同じかそれ以降にしてください。",
  "audit.exportRangeTooLong":
    "1 回のエクスポートで指定できる期間は最大 {days} 日です。",
  "audit.exportTooLarge":
    "この期間はイベントが多すぎて、一度にエクスポートできません。より短い期間を選択してください。",
  "audit.exportFailed": "エクスポートに失敗しました。もう一度お試しください。",
  "audit.exportRangeMissing": "開始日と終了日を選択してください。",
};

export default jaAudit;
