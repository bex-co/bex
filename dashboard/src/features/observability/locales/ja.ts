const jaObservability: Record<string, string> = {
  "observability.pageTitle": "オブザーバビリティ",
  "observability.title": "ログストリーム",
  "observability.description":
    "bex サービスのログをサードパーティのログプロバイダーに転送します。この設定はすべてのサービスに適用されます。",
  "observability.learnMore": "詳細を見る。",
  "observability.defaultLabel": "デフォルトの送信先",
  "observability.defaultHelp":
    "ワークスペースのサービスは、デフォルトでこの送信先にログを転送します。サービスごとに上書きできます。",
  "observability.setDefault": "デフォルトを設定",
  "observability.manage": "ログストリームを管理",
  "observability.edit": "ログストリームを編集",
  "observability.delete": "ログストリームを削除",
  "observability.adminOnly": "管理者権限が必要です",
  "observability.overridesLabel": "上書き",
  "observability.overridesHelp":
    "これらのサービスにはログストリームの上書きが設定されています。",
  "observability.searchOverrides": "上書きを検索",
  "observability.colService": "サービス",
  "observability.colEndpoint": "ログエンドポイント",
  "observability.excluded": "除外",
  "observability.resetToDefault": "デフォルトに戻す",
  "observability.tokenNone": "なし",
  "observability.fieldTokenShort": "トークン",
  "observability.errorTitle": "ログストリームを読み込めませんでした",
  "observability.errorBody": "しばらくしてからもう一度お試しください。",
  "observability.forbiddenTitle": "ログストリームを表示する権限がありません",
  "observability.forbiddenBody":
    "ワークスペースの管理者にアクセスを依頼してください。",
  "observability.deleteTitle": "ログストリームを削除",
  "observability.deleteBody":
    "サービスが上書きしていない限り、{endpoint} へのログ転送は停止します。この操作は元に戻せません。",
  "observability.deleteConfirm": "ログストリームを削除",
  "observability.resetTitle": "デフォルトのログストリームに戻す",
  "observability.resetBody":
    "{name} はワークスペースのデフォルト({endpoint})にログを転送するようになります。",
  "observability.resetBodyNoDefault":
    "ワークスペースにデフォルトの送信先がないため、{name} はログを転送しなくなります。",
  "observability.resetBodyPostgres":
    "{name} は Postgres の送信先({endpoint})にログを転送するようになります。",
  "observability.resetBodyPostgresDrop":
    "Postgres がログを転送しないため、{name} はログを転送しなくなります。",
  "observability.resetConfirm": "確認してリセット",
  "observability.addTitle": "ログストリームを追加",
  "observability.editTitle": "ログストリームを編集",
  "observability.dialogDescription":
    "syslog エンドポイント(HOST:PORT)は TLS 暗号化された TCP 上で RFC 5424 のログを受け取ります。Datadog と Loggly の HTTPS エンドポイントは HTTPS 上で JSON を受け取ります。",
  "observability.fieldEndpoint": "ログエンドポイント",
  "observability.fieldEndpointPlaceholder": "例: logs.papertrailapp.com:34302",
  "observability.endpointInvalid":
    "値は host:port 形式(例: logs.papertrailapp.com:34302)または完全な http(s):// URL にしてください",
  "observability.fieldToken": "トークン(任意)",
  "observability.fieldTokenPlaceholder": "例: tok_123",
  "observability.fieldTokenStoredPlaceholder": "••••••(保存済み)",
  "observability.fieldTokenHelp":
    "トークンを設定すると、bex はすべてのログ行とともに送信します。",
  "observability.fieldTokenKeep":
    "トークンが保存されています。空のままにすると保持されます。",
  "observability.fieldTokenWillDrop":
    "エンドポイントを変更すると保存済みのトークンは削除されます。引き続き送信するにはトークンを入力してください。",
  "observability.docsLink": "トークンの詳細はドキュメントをご覧ください。",
  "observability.cancel": "キャンセル",
  "observability.saveChanges": "変更を保存",
  "observability.addStream": "ログストリームを追加",
  "observability.overrideTitle": "デフォルトのログストリームを上書き",
  "observability.overrideDescription":
    "サービスを選び、そのログの送信先を指定します。",
  "observability.overrideDescriptionFor": "{name} のログの送信先を選択します。",
  "observability.fieldService": "サービス",
  "observability.fieldServicePlaceholder": "サービスを選択",
  "observability.overrideChoice":
    "このサービスのログを新しいログストリームに送信するか、破棄します",
  "observability.choiceSend": "別の送信先に転送",
  "observability.choiceSendHint":
    "サービスのログを指定したログストリームに転送し、ワークスペースのデフォルト(設定されている場合)を上書きします。",
  "observability.choiceDrop": "このサービスのログを転送しない",
  "observability.choiceDropHint":
    "サービスのログをどのログストリームにも転送せず、ワークスペースのデフォルト(設定されている場合)を上書きします。",
  "observability.planScale": "Scale",
  "observability.planPro": "Pro",
  "observability.saveOverride": "上書きを保存",
  "observability.defaultSaved": "ログストリームを保存しました",
  "observability.defaultSaveError": "ログストリームを保存できませんでした",
  "observability.defaultDeleted": "ログストリームを削除しました",
  "observability.defaultDeleteError": "ログストリームを削除できませんでした",
  "observability.overrideSaved": "上書きを保存しました",
  "observability.overrideSaveError": "上書きを保存できませんでした",
  "observability.overrideReset": "ワークスペースのデフォルトに戻しました",
  "observability.overrideResetError": "上書きをリセットできませんでした",
  "observability.serviceTitle": "ログストリーム",
  "observability.serviceDescription":
    "bex サービスのログをサードパーティのログプロバイダーに転送します。",
  "observability.serviceDestinationLabel": "送信先",
  "observability.serviceDestinationHelp":
    "ワークスペースのデフォルトのログストリームを使うか、このサービス用に上書きします。",
  "observability.serviceEndpointLabel": "ログエンドポイント",
  "observability.serviceNoneExclude": "なし - ログを除外",
  "observability.serviceOverrides": "ワークスペースのデフォルトを上書き",
  "observability.serviceSetByDefault": "ワークスペースのデフォルトで設定",
  "observability.serviceSetByPostgres": "Postgres のログストリームで設定",
  "observability.serviceUsingDefault": "ワークスペースのデフォルトを使用",
  "observability.serviceMenu": "サービスのログストリームを上書き",
  "observability.serviceOverride": "上書き",
  "observability.metricsTitle": "メトリクスストリーム",
  "observability.metricsDescription":
    "OpenTelemetry 形式のサービスメトリクスをオブザーバビリティプロバイダーへ送信します。",
  "observability.metricsDestinationLabel": "送信先",
  "observability.metricsDestinationHelp":
    "ワークスペースのサービスはこの送信先へメトリクスを送ります。",
  "observability.metricsAdd": "送信先を追加",
  "observability.metricsManage": "メトリクス送信先を管理",
  "observability.metricsEdit": "送信先を編集",
  "observability.metricsDelete": "送信先を削除",
  "observability.metricsEndpoint": "エンドポイント",
  "observability.metricsNeedPro":
    "Professional プランで、サービスメトリクスをオブザーバビリティプロバイダーへ送信できます。",
  "observability.metricsUpgrade": "アップグレード",
  "observability.metricsAddTitle": "メトリクスストリームを追加",
  "observability.metricsEditTitle": "{provider} のメトリクスストリームを編集",
  "observability.metricsDialogDescription":
    "bex はサービスの OpenTelemetry メトリクスを数分以内にこの送信先へ送ります。",
  "observability.metricsProvider": "オブザーバビリティプロバイダー",
  "observability.metricsProviderPlaceholder": "プロバイダーを選択",
  "observability.metricsSelect": "{field} を選択",
  "observability.metricsRequired": "必須項目です",
  "observability.metricsUrlInvalid": "有効な URL ではありません",
  "observability.metricsTokenStoredPlaceholder":
    "保存済みのトークンを使う場合は空欄のままにします",
  "observability.metricsTokenKeep":
    "トークンが保存されています。維持するには空欄のままにします。",
  "observability.metricsAddConfirm": "送信先を追加",
  "observability.metricsDeleteTitle": "メトリクスストリームを削除",
  "observability.metricsDeleteBody":
    "サービスは {provider} へのメトリクス送信を停止します。この操作は元に戻せません。",
  "observability.metricsDeleteConfirm": "メトリクスストリームを削除",
  "observability.metricsAdded":
    "メトリクスストリームを追加しました。数分以内にプロバイダーがメトリクスを受信し始めます。",
  "observability.metricsUpdated":
    "メトリクスストリームを更新しました。変更は数分以内に反映されます。",
  "observability.metricsRemoved":
    "メトリクスストリームを削除しました。変更は数分以内に反映されます。",
  "observability.metricsSaveError":
    "メトリクスストリームを保存できませんでした。",
  "observability.metricsDeleteError":
    "メトリクスストリームを削除できませんでした。",
};

export default jaObservability;
