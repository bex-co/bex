import type { TranslationEntry } from "@/i18n";

const jaObservability: Record<string, TranslationEntry> = {
  "observability.pageTitle": {
    message: "オブザーバビリティ",
    description: "Integrations > Observability page title and sidebar label",
  },
  "observability.title": {
    message: "ログストリーム",
    description: "Log Streams section card title",
  },
  "observability.description": {
    message:
      "bex サービスのログをサードパーティのログプロバイダーに転送します。この設定はすべてのサービスに適用されます。",
    description: "Log Streams card description",
  },
  "observability.learnMore": {
    message: "詳細を見る。",
    description: "Link text after the Log Streams description",
  },
  "observability.defaultLabel": {
    message: "デフォルトの送信先",
    description: "Row label of the workspace's default log destination",
  },
  "observability.defaultHelp": {
    message:
      "ワークスペースのサービスは、デフォルトでこの送信先にログを転送します。サービスごとに上書きできます。",
    description: "Help under the default destination label",
  },
  "observability.setDefault": {
    message: "デフォルトを設定",
    description: "Button that sets the default log destination",
  },
  "observability.manage": {
    message: "ログストリームを管理",
    description: "aria-label of the default destination's overflow menu",
  },
  "observability.edit": {
    message: "ログストリームを編集",
    description: "Overflow menu item that edits the default log stream",
  },
  "observability.delete": {
    message: "ログストリームを削除",
    description: "Overflow menu item that deletes the default log stream",
  },
  "observability.adminOnly": {
    message: "管理者権限が必要です",
    description: "Tooltip on a log stream control a non-admin cannot use",
  },
  "observability.overridesLabel": {
    message: "上書き",
    description: "Row label of the per-service overrides",
  },
  "observability.overridesHelp": {
    message: "これらのサービスにはログストリームの上書きが設定されています。",
    description: "Help under the Overrides label",
  },
  "observability.overridesEmpty": {
    message: "デフォルトを上書きしているサービスはありません。",
    description: "Shown when no service overrides the default",
  },
  "observability.overridesNeedPro": {
    message:
      "サービスのログストリームを上書きするには、Pro 以上のワークスペースが必要です。",
    description:
      "Shown to a Hobby workspace in place of the Add override button",
  },
  "observability.addOverride": {
    message: "上書きを追加",
    description: "Button that adds a per-service log stream override",
  },
  "observability.searchOverrides": {
    message: "上書きを検索",
    description: "Placeholder and label of the overrides search field",
  },
  "observability.colService": {
    message: "サービス",
    description: "Overrides table column header",
  },
  "observability.colEndpoint": {
    message: "ログエンドポイント",
    description: "Overrides table column header and default card label",
  },
  "observability.colActions": {
    message: "アクション",
    description: "Screen-reader header of the overrides table's actions column",
  },
  "observability.excluded": {
    message: "除外",
    description: "Badge on an override that forwards none of a service's logs",
  },
  "observability.rowActions": {
    message: "{name} のアクション",
    description:
      "aria-label of an override row's overflow menu; {name} is the service",
  },
  "observability.editOverride": {
    message: "上書きを編集",
    description: "Overflow menu item that edits an override",
  },
  "observability.resetToDefault": {
    message: "デフォルトに戻す",
    description: "Overflow menu item that removes an override",
  },
  "observability.tokenNone": {
    message: "なし",
    description: "Default card's token line when none is stored",
  },
  "observability.fieldTokenShort": {
    message: "トークン",
    description: "Default card's token label",
  },
  "observability.errorTitle": {
    message: "ログストリームを読み込めませんでした",
    description: "Log Streams load failure title",
  },
  "observability.errorBody": {
    message: "しばらくしてからもう一度お試しください。",
    description: "Log Streams load failure body",
  },
  "observability.forbiddenTitle": {
    message: "ログストリームを表示する権限がありません",
    description: "Log Streams forbidden title",
  },
  "observability.forbiddenBody": {
    message: "ワークスペースの管理者にアクセスを依頼してください。",
    description: "Log Streams forbidden body",
  },
  "observability.deleteTitle": {
    message: "ログストリームを削除",
    description: "Delete default log stream dialog title",
  },
  "observability.deleteBody": {
    message:
      "サービスが上書きしていない限り、{endpoint} へのログ転送は停止します。この操作は元に戻せません。",
    description:
      "Delete default log stream dialog body; {endpoint} is the destination",
  },
  "observability.deleteConfirm": {
    message: "ログストリームを削除",
    description: "Delete default log stream confirm button",
  },
  "observability.resetTitle": {
    message: "デフォルトのログストリームに戻す",
    description: "Reset override dialog title",
  },
  "observability.resetBody": {
    message:
      "{name} はワークスペースのデフォルト({endpoint})にログを転送するようになります。",
    description:
      "Reset override dialog body; {name} is the service, {endpoint} the default destination",
  },
  "observability.resetBodyNoDefault": {
    message:
      "ワークスペースにデフォルトの送信先がないため、{name} はログを転送しなくなります。",
    description:
      "Reset override dialog body when the workspace has no default; {name} is the service",
  },
  "observability.resetConfirm": {
    message: "確認してリセット",
    description: "Reset override confirm button",
  },
  "observability.addTitle": {
    message: "ログストリームを追加",
    description: "Add Log Stream dialog title",
  },
  "observability.editTitle": {
    message: "ログストリームを編集",
    description: "Edit Log Stream dialog title",
  },
  "observability.dialogDescription": {
    message:
      "syslog エンドポイント(HOST:PORT)は TLS 暗号化された TCP 上で RFC 5424 のログを受け取ります。Datadog と Loggly の HTTPS エンドポイントは HTTPS 上で JSON を受け取ります。",
    description: "Add Log Stream dialog description",
  },
  "observability.fieldEndpoint": {
    message: "ログエンドポイント",
    description: "Log endpoint field label",
  },
  "observability.fieldEndpointPlaceholder": {
    message: "例: logs.papertrailapp.com:34302",
    description: "Log endpoint field placeholder (Render's example)",
  },
  "observability.endpointInvalid": {
    message:
      "値は host:port 形式(例: logs.papertrailapp.com:34302)または完全な http(s):// URL にしてください",
    description: "Error under a malformed log endpoint (Render's wording)",
  },
  "observability.fieldToken": {
    message: "トークン(任意)",
    description: "Optional token field label",
  },
  "observability.fieldTokenPlaceholder": {
    message: "例: tok_123",
    description: "Token field placeholder",
  },
  "observability.fieldTokenStoredPlaceholder": {
    message: "••••••(保存済み)",
    description: "Token field placeholder when one is stored",
  },
  "observability.fieldTokenHelp": {
    message: "トークンを設定すると、bex はすべてのログ行とともに送信します。",
    description: "Help under the token field",
  },
  "observability.fieldTokenKeep": {
    message: "トークンが保存されています。空のままにすると保持されます。",
    description: "Help under the token field of a stream that has a token",
  },
  "observability.fieldTokenWillDrop": {
    message:
      "エンドポイントを変更すると保存済みのトークンは削除されます。引き続き送信するにはトークンを入力してください。",
    description: "Help when the endpoint changed and no new token was typed",
  },
  "observability.docsLink": {
    message: "トークンの詳細はドキュメントをご覧ください。",
    description: "Link to the log streams docs",
  },
  "observability.cancel": {
    message: "キャンセル",
    description: "Cancel button of the log stream dialogs",
  },
  "observability.saveChanges": {
    message: "変更を保存",
    description: "Save button of the Edit Log Stream dialog",
  },
  "observability.addStream": {
    message: "ログストリームを追加",
    description: "Submit button of the Add Log Stream dialog",
  },
  "observability.overrideTitle": {
    message: "デフォルトのログストリームを上書き",
    description: "Override dialog title",
  },
  "observability.overrideDescription": {
    message: "サービスを選び、そのログの送信先を指定します。",
    description: "Override dialog description",
  },
  "observability.overrideDescriptionFor": {
    message: "{name} のログの送信先を選択します。",
    description:
      "Override dialog description for a known service; {name} is the service",
  },
  "observability.fieldService": {
    message: "サービス",
    description: "Service picker label of the override dialog",
  },
  "observability.fieldServicePlaceholder": {
    message: "サービスを選択",
    description: "Service picker placeholder",
  },
  "observability.overrideChoice": {
    message: "このサービスのログを新しいログストリームに送信するか、破棄します",
    description: "Legend of the override dialog's choice",
  },
  "observability.choiceSend": {
    message: "別の送信先に転送",
    description: "Override choice that redirects a service's logs",
  },
  "observability.choiceSendHint": {
    message:
      "サービスのログを指定したログストリームに転送し、ワークスペースのデフォルト(設定されている場合)を上書きします。",
    description: "Hint of the redirect choice",
  },
  "observability.choiceDrop": {
    message: "このサービスのログを転送しない",
    description: "Override choice that drops a service's logs",
  },
  "observability.choiceDropHint": {
    message:
      "サービスのログをどのログストリームにも転送せず、ワークスペースのデフォルト(設定されている場合)を上書きします。",
    description: "Hint of the drop choice",
  },
  "observability.planScale": {
    message: "Scale",
    description: "Plan badge on the redirect choice",
  },
  "observability.planPro": {
    message: "Pro",
    description: "Plan badge on the drop choice",
  },
  "observability.saveOverride": {
    message: "上書きを保存",
    description: "Save button of the override dialog",
  },
  "observability.defaultSaved": {
    message: "ログストリームを保存しました",
    description: "Toast after the default log stream is saved",
  },
  "observability.defaultSaveError": {
    message: "ログストリームを保存できませんでした",
    description: "Fallback error when saving the default log stream fails",
  },
  "observability.defaultDeleted": {
    message: "ログストリームを削除しました",
    description: "Toast after the default log stream is deleted",
  },
  "observability.defaultDeleteError": {
    message: "ログストリームを削除できませんでした",
    description: "Fallback error when deleting the default log stream fails",
  },
  "observability.overrideSaved": {
    message: "上書きを保存しました",
    description: "Toast after an override is saved",
  },
  "observability.overrideSaveError": {
    message: "上書きを保存できませんでした",
    description: "Fallback error when saving an override fails",
  },
  "observability.overrideReset": {
    message: "ワークスペースのデフォルトに戻しました",
    description: "Toast after an override is reset",
  },
  "observability.overrideResetError": {
    message: "上書きをリセットできませんでした",
    description: "Fallback error when resetting an override fails",
  },
  "observability.serviceTitle": {
    message: "ログストリーム",
    description:
      "Service Settings section title (Log Stream) and its navigation entry",
  },
  "observability.serviceDescription": {
    message:
      "bex サービスのログをサードパーティのログプロバイダーに転送します。",
    description: "Service Settings Log Stream card description",
  },
  "observability.serviceDestinationLabel": {
    message: "送信先",
    description: "Row label of the service's log destination",
  },
  "observability.serviceDestinationHelp": {
    message:
      "ワークスペースのデフォルトのログストリームを使うか、このサービス用に上書きします。",
    description: "Help under the service's log destination label",
  },
  "observability.serviceEndpointLabel": {
    message: "ログエンドポイント",
    description: "Label of the endpoint on the service's log stream card",
  },
  "observability.serviceNoneExclude": {
    message: "なし - ログを除外",
    description: "Endpoint line of a service whose override forwards no logs",
  },
  "observability.serviceOverrides": {
    message: "ワークスペースのデフォルトを上書き",
    description:
      "Link under the card when the service overrides the workspace default",
  },
  "observability.serviceSetByDefault": {
    message: "ワークスペースのデフォルトで設定",
    description:
      "Link under the card when the workspace default sets the destination",
  },
  "observability.serviceUsingDefault": {
    message: "ワークスペースのデフォルトを使用",
    description:
      "Link under the card when the service uses the workspace default and none is set",
  },
  "observability.serviceMenu": {
    message: "サービスのログストリームを上書き",
    description:
      "aria-label of the service log stream card's menu (Override service log stream)",
  },
  "observability.serviceOverride": {
    message: "上書き",
    description: "Menu item that overrides the service's log stream",
  },
};

export default jaObservability;
