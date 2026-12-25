const jaKeyValue: Record<string, string> = {
  "keyvalue.resourceType": "Key Value",
  "keyvalue.statTotal": "Key Value ストア合計",
  "keyvalue.statAvailable": "利用可能",
  "keyvalue.statCreating": "作成中",
  "keyvalue.cardTitle": "Key Value",
  "keyvalue.colName": "名前",
  "keyvalue.colStatus": "ステータス",
  "keyvalue.colPlan": "コンピュートプラン",
  "keyvalue.colVersion": "バージョン",
  "keyvalue.colCreated": "作成日時",
  "keyvalue.colActions": "操作",
  "keyvalue.statusAvailable": "利用可能",
  "keyvalue.statusCreating": "作成中",
  "keyvalue.statusRestarting": "再起動中",
  "keyvalue.statusUnavailable": "利用不可",
  "keyvalue.statusSuspended": "一時停止中",
  "keyvalue.statusUnknown": "不明",
  "keyvalue.statusReasonStatefulSetReadFailed":
    "Key Value のワークロードの状態を確認できませんでした。",
  "keyvalue.statusReasonStatefulSetFailed":
    "Key Value のワークロードを更新できなかったため、最新の変更は適用されませんでした。",
  "keyvalue.statusReasonPVCReadFailed":
    "ストレージボリュームの状態を確認できませんでした。",
  "keyvalue.statusReasonPVCResizeFailed":
    "Key Value のストレージボリュームのサイズを変更できませんでした。",
  "keyvalue.statusReasonSecretFailed":
    "Key Value の接続情報を保存できませんでした。",
  "keyvalue.statusReasonCredentialSecretFailed":
    "Key Value の認証情報を保存できませんでした。",
  "keyvalue.statusReasonSecretRecreateFailed":
    "Key Value の接続情報を再構築できませんでした。",
  "keyvalue.statusReasonServiceFailed":
    "Key Value の内部アドレスをセットアップできませんでした。",
  "keyvalue.statusReasonNetworkPolicyFailed":
    "Key Value のネットワークポリシーを適用できませんでした。",
  "keyvalue.statusReasonBackupNetworkPolicyFailed":
    "バックアップジョブのネットワークポリシーを適用できませんでした。",
  "keyvalue.statusReasonBackupCronJobFailed":
    "毎日のバックアップのスケジュールを更新できませんでした。",
  "keyvalue.statusReasonTLSIssuerMissing":
    "証明書の発行元が設定されていないため、パブリックアクセスを有効にできません。",
  "keyvalue.statusReasonCertificateFailed":
    "パブリックアクセス用の証明書を発行できませんでした。",
  "keyvalue.statusReasonCertificateCleanupFailed":
    "パブリックアクセス用の証明書を削除できませんでした。",
  "keyvalue.statusReasonStorageClassMissing":
    "ストレージボリュームにストレージクラスがないため、拡張できません。",
  "keyvalue.statusReasonStorageClassNotFound":
    "ストレージボリュームのストレージクラスが見つからないため、拡張できません。",
  "keyvalue.statusReasonStorageClassNotExpandable":
    "ストレージボリュームのストレージクラスでは、拡張が許可されていません。",
  "keyvalue.statusReasonStorageBlockedByQuota":
    "ワークスペースのストレージ割り当てに空きがないため、ストレージボリュームを拡張できません。",
  "keyvalue.statusReasonPersistenceTransitionFailed":
    "起動のための保存データの準備に失敗しました。データは保持されており、再試行されます。",
  "keyvalue.statusReasonPersistenceSourceUnknown":
    "保存データの永続化モードが不明なため、プラットフォームの運用担当者が確認するまで Key Value を起動できません。データは変更されていません。",
  "keyvalue.statusReasonStorageShrinkRejected":
    "Key Value のストレージは増やすことしかできません。ボリュームを現在のサイズより小さくすることはできません。",
  "keyvalue.errorTitle": "Key Value ストアを読み込めませんでした",
  "keyvalue.errorBody":
    "bex-api へのリクエストに失敗しました。接続を確認して、もう一度お試しください。",
  "keyvalue.emptyTitle": "Key Value ストアはまだありません",
  "keyvalue.emptyBody":
    "最初のマネージド Key Value ストアを作成すると、ここに表示されます。",
  "keyvalue.actionsMenu": "{name} の操作",
  "keyvalue.actionDelete": "削除",
  "keyvalue.deleteConfirmTitle": "Key Value インスタンスを削除",
  "keyvalue.deleteConfirmBody":
    "この操作は元に戻せません。この Key Value インスタンスを削除してもよろしいですか？",
  "keyvalue.deleteConfirmPrompt":
    "確認のため、下に {phrase} と入力してください。",
  "keyvalue.deleteCancel": "キャンセル",
  "keyvalue.deleteConfirm": "Key Value インスタンスを削除",
  "keyvalue.deleteSuccess": "{name} を削除しています…",
  "keyvalue.deleteError":
    "{name} を削除できませんでした。もう一度お試しください。",
  "keyvalue.createButton": "新規 Key Value",
  "keyvalue.createTitle": "新規 Key Value",
  "keyvalue.createDescription":
    "マネージド Valkey (Redis 互換) インスタンスをプロビジョニングします。",
  "keyvalue.fieldName": "名前",
  "keyvalue.fieldNamePlaceholder": "example-key-value-name",
  "keyvalue.fieldNameError":
    "改行や制御文字を含まない、100 文字以内の名前を入力してください。",
  "keyvalue.fieldPlan": "コンピュートプラン",
  "keyvalue.fieldMaxmemoryPolicy": "Maxmemory ポリシー",
  "keyvalue.fieldMaxmemoryRecommended": "（キャッシュ向けに推奨）",
  "keyvalue.fieldMaxmemoryPolicyHint":
    "ストアがメモリ上限に達したときに、キーを削除（エビクト）する方法です。",
  "keyvalue.fieldPersistenceMode": "永続化モード",
  "keyvalue.fieldPersistenceModeHint":
    "再起動後もデータが残るように、ディスクへデータを永続化する方法です。",
  "keyvalue.persistenceJournalSnapshot": "ジャーナル + スナップショット",
  "keyvalue.persistenceSnapshot": "スナップショットのみ",
  "keyvalue.persistenceOff": "オフ",
  "keyvalue.fieldPublic": "パブリックアクセス",
  "keyvalue.fieldPublicHint":
    "プライベートネットワークの外部から TLS 経由で接続できるようにします。",
  "keyvalue.createCancel": "キャンセル",
  "keyvalue.createSubmit": "Key Value インスタンスを作成",
  "keyvalue.createSuccess": "{name} を作成しています…",
  "keyvalue.createError":
    "{name} を作成できませんでした。もう一度お試しください。",
  "keyvalue.capLimitTitle": "Key Value の上限に達しました",
  "keyvalue.capLimitUpgrade": "プランをアップグレード",
  "keyvalue.metaTitle": "詳細",
  "keyvalue.metaId": "ID",
  "keyvalue.metaStatus": "ステータス",
  "keyvalue.metaPlan": "コンピュートプラン",
  "keyvalue.metaConnectionLimit": "接続数の上限",
  "keyvalue.metaVersion": "バージョン",
  "keyvalue.metaPublic": "パブリックアクセス",
  "keyvalue.metaExternalHost": "外部ホスト",
  "keyvalue.metaCreated": "作成日時",
  "keyvalue.yes": "はい",
  "keyvalue.publicPending":
    "はい（外部エンドポイントを開放中: 証明書の発行待ち）",
  "keyvalue.publicFailed": "はい（まだ到達できません: 証明書の発行に失敗）",
  "keyvalue.no": "いいえ",
  "keyvalue.connTitle": "接続",
  "keyvalue.connDescription":
    "この Key Value ストアの接続文字列です。ご自身で操作したときにのみ表示され、自動的に表示されることはありません。",
  "keyvalue.internalAuthOff": "内部接続にパスワードは不要です。",
  "keyvalue.internalAuthOn": "内部接続にはパスワードが必要です。",
  "keyvalue.internalAuthEnable": "内部認証を有効にする",
  "keyvalue.internalAuthConfirmTitle": "内部認証を有効にしますか？",
  "keyvalue.internalAuthConfirmBody":
    "すべての内部接続でパスワードが必要になります。認証なしの URL を使用している既存の接続は切断され、リンクされたサービスは次回のデプロイで新しい URL に切り替わります。接続情報に表示される URL に更新してください。この操作は元に戻せません。",
  "keyvalue.internalAuthEnabled": "{name} の内部認証を有効にしました。",
  "keyvalue.internalAuthError":
    "内部認証を有効にできませんでした。もう一度お試しください。",
  "keyvalue.connReveal": "接続情報を表示",
  "keyvalue.connHide": "接続情報を非表示",
  "keyvalue.connInternal": "内部 Key Value URL",
  "keyvalue.connExternal": "外部 Key Value URL",
  "keyvalue.connExternalPending":
    "外部アクセスを有効にしています。公的に信頼される証明書を発行中です（通常は数分かかります）。ストアが TLS 接続を受け付けるようになると、外部 URL と CLI コマンドで接続できます。それまでは、内部 URL を使って、お使いのサービスからのみ到達できます。非表示にしてからもう一度表示すると更新されます。",
  "keyvalue.connExternalFailed":
    "外部 URL と CLI コマンドではまだ接続できません。このストアの公的に信頼される証明書の発行に失敗しており、bex は自動的に再試行します。成功するまでは、内部 URL を使って、お使いのサービスからのみ到達できます。",
  "keyvalue.connExternalUnavailable":
    "パブリックではありません。外部アクセスを有効にするには、ネットワークで受信 IP ルールを追加してください。",
  "keyvalue.connCli": "Valkey CLI コマンド",
  "keyvalue.connErrorTitle": "接続情報を読み込めませんでした",
  "keyvalue.connErrorBody":
    "ストアのプロビジョニング中か、認証情報を表示する権限がない可能性があります。",
  "keyvalue.copied": "クリップボードにコピーしました",
  "keyvalue.copyError": "クリップボードにコピーできませんでした",
  "keyvalue.dangerDelete": "Key Value インスタンスを削除",
  "keyvalue.actionSuspend": "Key Value インスタンスを一時停止",
  "keyvalue.actionResume": "Key Value インスタンスを再開",
  "keyvalue.confirmSuspendTitle": "Key Value インスタンスを一時停止",
  "keyvalue.confirmSuspendBody":
    "この Key Value インスタンスを一時停止してもよろしいですか？",
  "keyvalue.confirmSuspendDetail":
    "{name} を一時停止することを確認してください。アクティブな接続は切断されますが、いつでも再開できます。データの保持は永続化モードに従います。オフの場合はすべてのデータが失われ、スナップショットのみの場合は最後のスナップショットまでのデータが保持され、ジャーナル + スナップショットの場合は約 1 秒前までの書き込みが保持されます。",
  "keyvalue.confirmSuspendPrompt":
    "確認のため、下に {phrase} と入力してください。",
  "keyvalue.confirmCancel": "キャンセル",
  "keyvalue.toastSuspendSuccess": "{name} を一時停止しています…",
  "keyvalue.toastSuspendError":
    "{name} を一時停止できませんでした。もう一度お試しください。",
  "keyvalue.toastResumeSuccess": "{name} を再開しています…",
  "keyvalue.toastResumeError":
    "{name} を再開できませんでした。もう一度お試しください。",
  "keyvalue.planTitle": "コンピュートプラン",
  "keyvalue.planDescription":
    "より大きいコンピュートプランに変更できます。Key Value インスタンスは、より小さいものには変更できません。変更するとストアが再起動され、1〜2 分間利用できなくなります。データは永続化モードに従って保持されます。永続化がオフのストアでは、すべてのキーが失われます。",
  "keyvalue.planDowngradeUnavailable":
    "Key Value インスタンスは、より小さいコンピュートプランには変更できません。このプランで新しいインスタンスを作成し、データを移行してください。",
  "keyvalue.planPausedReason":
    "Key Value プラン「{name}」は一時的に利用できません。{largest} かそれより小さいプランを選択してください。",
  "keyvalue.planPickerSave": "保存",
  "keyvalue.planPickerCancel": "キャンセル",
  "keyvalue.reviewComputeLead": "コンピュートの選択内容を確認してください。",
  "keyvalue.reviewUnavailable":
    "更新中、Key Value インスタンスは利用できなくなります。",
  "keyvalue.freePlanNote":
    "無料インスタンスには永続ディスクがありません。インスタンスが再起動するたびに、そのデータはすべて失われます。各ワークスペースで有効にできる無料の Key Value インスタンスは 1 つだけです。",
  "keyvalue.reviewFreeDataLoss":
    "無料インスタンスには永続化がないため、既存のデータはすべて削除されます。",
  "keyvalue.persistenceFreeHint":
    "無料インスタンスには永続ディスクがないため、永続化はオフです。",
  "keyvalue.reviewUpgradeCompute": "コンピュートをアップグレード",
  "keyvalue.restartConfirmDataLoss":
    "永続化がオフのため、再起動すると {name} のすべてのキーが削除されます。この操作は元に戻せません。",
  "keyvalue.restartConfirmDataLossUnknown":
    "このストアの永続化モードは不明です。オフの場合、再起動すると {name} のすべてのキーが削除されます。この操作は元に戻せません。",
  "keyvalue.planPickerSuccess": "プランを {name} に更新しています…",
  "keyvalue.planPickerError":
    "プランを更新できませんでした。もう一度お試しください。",
  "keyvalue.maxmemoryTitle": "Maxmemory ポリシー",
  "keyvalue.maxmemoryDescription":
    "ストアがメモリ上限に達したときに、キーを削除（エビクト）する方法を変更します。新しいポリシーは、再起動せずに実行中のストアに適用されます。",
  "keyvalue.maxmemoryLabel": "Maxmemory ポリシー",
  "keyvalue.maxmemoryEdit": "Maxmemory ポリシーを編集",
  "keyvalue.maxmemorySuccess":
    "Maxmemory ポリシーを {policy} に更新しています…",
  "keyvalue.maxmemoryError":
    "Maxmemory ポリシーを更新できませんでした。もう一度お試しください。",
  "keyvalue.persistenceTitle": "永続化モード",
  "keyvalue.persistenceDescription":
    "モードを変更するとストアが再起動され、データの準備中は接続が中断されます。ジャーナル + スナップショットとスナップショットのみの間で切り替えても、データは保持されます。オフへの切り替え、またはオフからの切り替えでは、すべてのデータが破棄されます。",
  "keyvalue.persistenceLabel": "永続化モード",
  "keyvalue.persistenceEdit": "永続化モードを編集",
  "keyvalue.persistenceSuccess": "永続化モードを {mode} に更新しています…",
  "keyvalue.persistenceConfirmTitle":
    "すべてのデータを削除して永続化を変更しますか？",
  "keyvalue.persistenceConfirmDescription":
    "オフへの切り替え、またはオフからの切り替えを行うと、{name} のすべてのデータが削除され、ストアが再起動されます。この操作は元に戻せません。",
  "keyvalue.persistenceConfirmAction": "データを削除してモードを変更",
  "keyvalue.persistenceError":
    "永続化モードを更新できませんでした。もう一度お試しください。",
  "keyvalue.networkingTitle": "ネットワーク",
  "keyvalue.networkingDescription":
    "外部エンドポイントにアクセスできる送信元 IP を制限します。",
  "keyvalue.networkingHint":
    "CIDR ルールを保存すると、一致する送信元 IP からの外部アクセスが有効になります。空のリストを保存すると外部接続がブロックされます。内部アクセスは変更されません。",
  "keyvalue.networkingHintRestart":
    "CIDR ルールを保存すると、一致する送信元 IP からの外部アクセスが有効になります。このストアで外部アクセスを有効にするのは初めてのため、最初の保存でストアが再起動され、最大 1 分間接続が切断されます。空のリストを保存すると外部接続がブロックされます。",
  "keyvalue.networkingRestartConfirmTitle":
    "すべてのデータを削除して外部アクセスを有効にしますか？",
  "keyvalue.networkingRestartConfirmDescription":
    "外部アクセスを有効にすると、{name} が初めて再起動されます。永続化モードがオフのため、再起動するとすべてのデータが削除されます。この操作は元に戻せません。",
  "keyvalue.networkingRestartConfirmAction": "データを削除してルールを保存",
  "keyvalue.networkingInternalOnly":
    "外部接続は無効です。アクセスを有効にするには、IP ルールを 1 つ以上保存してください。",
  "keyvalue.networkingEmpty":
    "IP ルールはありません。空のリストを保存すると、外部接続がブロックされます。",
  "keyvalue.networkingAdd": "追加",
  "keyvalue.networkingEntryDescription": "説明（任意）",
  "keyvalue.networkingCIDR": "新しい CIDR ブロック",
  "keyvalue.networkingCIDRRule": "ルール {number} の CIDR ブロック",
  "keyvalue.networkingDescriptionLabel": "新しいルールの説明",
  "keyvalue.networkingDescriptionRule": "ルール {number} の説明",
  "keyvalue.networkingRemove": "{cidr} を削除",
  "keyvalue.networkingMoveUp": "{cidr} を上へ移動",
  "keyvalue.networkingMoveDown": "{cidr} を下へ移動",
  "keyvalue.networkingInvalid":
    "重複しない有効な IPv4 または IPv6 の CIDR ブロックを入力してください。",
  "keyvalue.networkingSave": "許可リストを保存",
  "keyvalue.networkingSaved": "許可リストを更新しました。",
  "keyvalue.networkingError":
    "許可リストを保存できませんでした。もう一度お試しください。",
  "keyvalue.nameEdit": "Key Value の名前を編集",
  "keyvalue.nameDescription":
    "表示名を変更します。Key Value の ID とすべての接続情報は変わりません。",
  "keyvalue.nameSuccess": "Key Value ストアの名前を {name} に変更しました。",
  "keyvalue.nameError":
    "Key Value ストアの名前を変更できませんでした。もう一度お試しください。",
  "keyvalue.nameConflict":
    "この名前の Key Value ストアは、このワークスペースにすでに存在します。",
  "keyvalue.nameInvalid":
    "改行や制御文字を含まない、100 文字以内の名前を入力してください。",
  // --- Sidebar and page headings (w3/m649) ---
  "keyvalue.navInfo": "情報",
  "keyvalue.navLogs": "ログ",
  "keyvalue.navMetrics": "メトリクス",
  "keyvalue.logsRangeLabel": "期間",
  "keyvalue.logsLoading": "ログを読み込み中…",
  "keyvalue.logsEmptyTitle": "ログ行がありません",
  "keyvalue.logsEmptyBody":
    "この期間にログ行はありません。Valkey は、キースペースのイベント、スロークエリ、起動メッセージをログに記録します。",
  "keyvalue.fieldNameDescription": "Key Value インスタンスの一意な名前。",
  "keyvalue.fieldPlanDescription":
    "インスタンスで使えるメモリと接続数の上限を決めます。",
  "keyvalue.connectInternalTitle": "内部 Redis URL",
  "keyvalue.connectExternalTitle": "外部 Redis URL",
  "keyvalue.connectCliTitle": "Redis CLI コマンド",
  "keyvalue.connectExternalPending":
    "外部アクセスを有効にしています。公的に信頼される証明書を発行中です（通常は数分かかります）。ストアが TLS 接続を受け付けるようになると、外部 URL と CLI コマンドで接続できます。それまでは、内部 URL を使って、お使いのサービスからのみ到達できます。「接続」を開き直すと更新されます。",
};

export default jaKeyValue;
