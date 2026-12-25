const jaEnvironments: Record<string, string> = {
  "environments.heading": "環境",
  "environments.selectorLabel": "選択中の環境",
  "environments.newButton": "新規環境",
  "environments.emptyBody":
    "環境はまだありません。このプロジェクトのリソースをグループ化するには、staging や production などの環境を作成してください。",
  "environments.errorBody":
    "環境の読み込み中に問題が発生しました。しばらくしてからもう一度お試しください。",
  "environments.refreshErrorBody":
    "環境を更新できませんでした。最後に読み込んだデータを表示しています。",
  "environments.resourceCount_other": "{count} 件のリソース",
  "environments.moreActions": "その他の操作",
  "environments.cardEmpty": "この環境には、まだリソースがありません。",
  "environments.createTitle": "新規環境",
  "environments.createDescription":
    "このプロジェクトのリソースの一部に、staging や production などの名前を付けてグループ化します。",
  "environments.fieldName": "名前",
  "environments.fieldNamePlaceholder": "staging",
  "environments.cancel": "キャンセル",
  "environments.createSubmit": "環境を作成",
  "environments.createSuccess": "環境「{name}」を作成しました。",
  "environments.createRefreshFailed":
    "環境「{name}」を作成しましたが、一覧を更新できませんでした。もう一度お試しいただくか、再読み込みして確認してください。",
  "environments.createError": "環境「{name}」を作成できませんでした。",
  "environments.deleteSuccess": "環境 {name} を削除しました。",
  "environments.deleteRefreshFailed":
    "環境「{name}」を削除しましたが、一覧を更新できませんでした。もう一度お試しいただくか、再読み込みして更新してください。",
  "environments.moveServicesTitle": "サービスの移動",
  "environments.moveServicesDescription":
    "次のサービスを {environment} 環境に移動します。",
  "environments.moveServicesLabel": "サービス",
  "environments.moveServicesSearch": "移動するサービスを検索…",
  "environments.moveServicesUngroupedHeading": "グループ化されていないサービス",
  "environments.moveServicesFrom": "移動元: {project} / {environment}",
  "environments.moveServicesUngrouped": "グループなし",
  "environments.moveServicesNone": "選択できるサービスはありません",
  "environments.moveServicesNoMatch":
    "「{query}」に一致するサービスはありません",
  "environments.moveServicesRemove": "{name} を削除",
  "environments.moveServicesUnavailable":
    "一部のリソースを読み込めなかったため、今は移動できません。",
  "environments.moveServicesSubmit": "サービスを移動",
  "environments.moveServicesSubmitCount_other": "{count} 件のサービスを移動",
  "environments.moveErrorTitle": "エラーが発生しました。",
  "environments.moveError": "エラー: {message}",
  "environments.moveRefused": "{name}: {reason}",
  "environments.moveFailed_other":
    "サービスを移動できませんでした。申し訳ありませんが、しばらくしてからもう一度お試しください。",
  "environments.moveNeedsAdmin":
    "{environment} から移動できるのは管理者のみです。",
  "environments.moveRefreshFailed":
    "サービスの現在の場所を更新できませんでした。再度移動する前に、もう一度お試しいただくか、再読み込みしてください。",
  "environments.movedServiceInto":
    "{name} を {project} の {environment} 環境に移動しました。",
  "environments.movedServicesInto_other":
    "{count} 件のサービスを {project} の {environment} 環境に移動しました。",
  "environments.movedServiceOut": "{name} を {project} から外しました。",
  "environments.movedServicesOut_other":
    "{count} 件のサービスを {project} から外しました。",
  "environments.settingsAction": "すべての設定",
  "environments.protectedBadge": "保護",
  "environments.ipAllowListLabel": "受信 IP の制限",
  "environments.ipAllowListHint":
    "一覧にある CIDR 範囲のみが、この環境のパブリックなサービス、Static Site、データストアにアクセスできます。送信元は、各リソース自身の IP ルールにも合格する必要があります。",
  "environments.ipAllowListOpen":
    "ルールがありません。この環境のパブリックなメンバーは、すべてのトラフィックを拒否します。すべてを許可するには、0.0.0.0/0 と ::/0 を追加してください。",
  "environments.ipAllowListRemove": "{cidr} を削除",
  "environments.ipAllowListRuleCIDR": "ルール {number} の CIDR ブロック",
  "environments.ipAllowListRuleDescription": "ルール {number} の説明",
  "environments.ipAllowListNewCIDR": "新しい CIDR ブロック",
  "environments.ipAllowListNewDescription": "新しいルールの説明",
  "environments.ipAllowListDescriptionPlaceholder": "説明（任意）",
  "environments.ipAllowListScalePlanOnly":
    "環境の受信 IP ルールには Scale プラン以上が必要です。すでに設定されているルールは引き続き適用され、リセットできます。",
  "environments.ipAllowListResetAllowAll": "すべて許可にリセット",
  "environments.ipAllowListInvalid":
    "重複しない有効な IPv4 または IPv6 の CIDR ブロックを入力してください。",
  "environments.ipAllowListAdd": "ソースを追加",
  "environments.resourceCountLoading": "集計中…",
  "environments.resourceCountUnknown": "件数を取得できません",
  "environments.resourcesUnavailable":
    "一部のリソースを読み込めなかったため、この環境の内容が不完全または古い可能性があります。",
  "environments.resourcesLoading": "リソースを読み込み中…",
  "environments.assignmentTitle": "プロジェクト",
  "environments.assignmentProject": "プロジェクト",
  "environments.assignmentProjectNone": "プロジェクトなし",
  "environments.assignmentEnvironment": "環境",
  "environments.assignmentEnvironmentNone": "環境なし",
  "environments.assignmentSelectedLoading": "読み込み中…",
  "environments.assignmentSelectedUnavailable":
    "選択済み（名前を取得できません）",
  "environments.assignmentReadError":
    "プロジェクトまたは環境を読み込めませんでした。もう一度お試しください。選択内容は保持されます。",
  "environments.assignmentHint":
    "リソースの作成時にプロジェクトを選択すると、環境が絞り込まれます。リソースをそのプロジェクトに追加するには、環境を選択してください。「環境なし」のままにすると、リソースはどのプロジェクトにも属さずに作成されます。プロジェクトにまだ環境がない場合は、先にプロジェクトのページで作成してください。",
  "environments.protectedPlacementAdminOnly":
    "保護された環境にリソースを作成したり、その環境へ、またはその環境から移動したりできるのは、管理者のみです。",
  "environments.moveLinkedEnvGroups":
    "環境グループがリンクされているサービスは移動できません。代わりに新しいサービスを作成してください。",
  "environments.envGroupMoveLinkedServices":
    "この環境にリンクされたサービスがあるため、環境グループを移動できません。代わりに環境グループを移動先の環境に複製してください。",
  "environments.protectedOptionAdminOnly": "{environment}（管理者のみ）",
  "environments.assignmentDescription":
    "作成後にプロジェクトと環境へ追加します。",
  "environments.assignmentNoEnvironments":
    "このプロジェクトにはまだ環境がありません。先にプロジェクトのページで作成してください。",
  "environments.assignmentPickEnvironment":
    "このプロジェクトに追加するには環境を選択してください。「環境なし」のままだと、どのプロジェクトにも属さずに作成されます。",
  "environments.assignmentEnvironmentPickProject": "先にプロジェクトを選択",
  "environments.protectedDescription": "保護された環境",
  "environments.emptyTitle": "{name} は空です",
  "environments.emptyBodyCreate":
    "新しいサービスを作成して、環境を始めましょう。",
  "environments.emptyBodyCreateOrMove":
    "新しいサービスを作成するか、既存のサービスを移動して、環境を始めましょう。",
  "environments.createNewService": "新しいサービスを作成",
  "environments.moveExistingServices": "既存のサービスを移動",
  "environments.noEnvGroups": "この環境には環境グループがありません。",
  "environments.settingsPageTitle": "環境の設定",
  "environments.settingsNavigation": "環境の設定セクション",
  "environments.settingsEdit": "編集",
  "environments.settingsCardSave": "保存",
  "environments.settingsUpdateError":
    "環境の更新中にエラーが発生しました。もう一度お試しください。",
  "environments.nameCardTitle": "名前",
  "environments.nameCardDescription": "環境の一意な名前",
  "environments.nameFieldLabel": "環境名",
  "environments.nameRequired": "環境名は必須です",
  "environments.nameInUse":
    "この名前は、このプロジェクト内の別の環境ですでに使用されています",
  "environments.permissionsCardTitle": "権限",
  "environments.permissionsDefaultBody":
    "デフォルトでは、すべてのチームメンバーがリソースの削除と一時停止、サービスの移動、データベースのネットワーク管理を行えます。",
  "environments.permissionsProtectedBody":
    "{protectedEnvironment}に指定すると、リソースの削除と一時停止、サービスの移動、データベースのネットワーク管理を行えるのは管理者のみになります。",
  "environments.permissionsProtectedLink": "保護された環境",
  "environments.permissionsLegend": "環境の権限",
  "environments.permissionsDefault": "デフォルト",
  "environments.permissionsDefaultHint": "ステージングと開発向け",
  "environments.permissionsProtected": "保護",
  "environments.permissionsProtectedHint": "本番環境に最適",
  "environments.removeRestrictionsTitle": "制限を解除",
  "environments.removeProtectionBody":
    "{name} 環境の制限を解除すると、すべてのチームメンバーが破壊的な操作を実行できるようになります。本当に実行しますか？",
  "environments.removeRestrictionsConfirm": "はい、制限を解除します",
  "environments.connectionsNavLabel": "接続",
  "environments.connectionsCardTitle": "環境間の接続",
  "environments.connectionsBody":
    "この環境内のサービス間のトラフィックは許可したまま、プライベートネットワークのトラフィックが環境の境界を越えないようにします。",
  "environments.connectionsBodyOutside":
    "この環境のサービスは、環境外の bex サービスと通信できなくなります。",
  "environments.connectionsLegend": "環境間の接続",
  "environments.connectionsAllowed": "許可",
  "environments.connectionsAllowedHint": "新しい環境のデフォルト",
  "environments.connectionsBlocked": "ブロック",
  "environments.connectionsBlockedHint": "本番環境に推奨",
  "environments.connectionsPaywall":
    "{plan} プランにアップグレードすると、環境間の接続をブロックできます。",
  "environments.permissionsPaywall":
    "保護された環境とチームでの共同作業は {plan} プランで利用できます。",
  "environments.upgrade": "アップグレード",
  "environments.isolateTitle": "接続を制限",
  "environments.isolateDescription":
    "{environment} の接続を分離することを確認してください",
  "environments.isolateRestrictBody":
    "この環境外にある bex サービスとの間のプライベートネットワークのトラフィックをブロックします。境界を越えるトラフィックに依存するサービスが中断する可能性があります。",
  "environments.isolateRestrictRestart":
    "すでに開いているネットワーク接続には影響しません。既存の接続をすべて確実に閉じるには、この環境のサービスを再起動してください。",
  "environments.isolateRemoveBody":
    "この環境外にある bex サービスとの間のプライベートネットワークのトラフィックは、ブロックされなくなります。",
  "environments.isolateQuestion": "本当に実行しますか？",
  "environments.isolationBlockedToast":
    "{name} の環境間の接続をブロックしました。",
  "environments.isolationAllowedToast": "{name} の環境間の接続を許可しました。",
  "environments.menuBlockConnections": "環境間の接続をブロック",
  "environments.menuBlockConnectionsHint":
    "プライベートネットワークのトラフィックが環境の境界を越えないようにします。",
  "environments.menuUpgradeToUnlock": "{upgrade}すると、この機能を利用できます",
  "environments.envGroupsCardTitle": "環境グループ",
  "environments.envGroupsNew": "新規環境グループ",
  "environments.envGroupsSearch": "環境グループを検索",
  "environments.envGroupsNone": "環境グループが見つかりません",
  "environments.networkingCardTitle": "ネットワーク",
  "environments.ipAllowListMoveUp": "{cidr} を上に移動",
  "environments.ipAllowListMoveDown": "{cidr} を下に移動",
  "environments.ipAllowListAllowsAll": "すべての送信元 IP に開放",
  "environments.ipAllowListSaved": "{name} の受信 IP ルールを保存しました。",
  "environments.deleteCardTitle": "環境を削除",
  "environments.deleteCardDescription":
    "この環境は、サービスも含めて完全に削除されます。この操作は元に戻せません。",
  "environments.deleteLastEnvironment":
    "プロジェクトには少なくとも 1 つの環境が必要なため、この環境は削除できません。代わりに{project}の削除を検討してください。",
  "environments.deleteLastEnvironmentProject": "プロジェクト",
  "environments.deleteButton": "環境を削除",
  "environments.deleteDialogBody":
    "この環境は、そのすべてのサービスとともに完全に削除されます。残したいサービスがある場合は、先に環境の外へ移動してください。",
  "environments.deleteDialogEnvGroupsKept":
    "この環境の環境グループは削除されず、未割り当てになります。この環境やプロジェクトには属さなくなり、環境グループに残ります。",
  "environments.deleteFailed":
    "環境を削除できませんでした。しばらくしてからもう一度お試しください。申し訳ありません。",
  "environments.deleteLastEnvironmentRefused":
    "プロジェクトの最後の環境は削除できません。プロジェクト全体は削除できます。",
  "environments.deleteDefaultSandboxGroupRefused":
    "この環境にはデフォルトのサンドボックスグループが含まれています。先に別のグループをデフォルトにしてください。",
  "environments.deleteCardDenied": "環境の削除",
  "environments.protectedDeleteAdminOnly":
    "保護された環境、またはネットワークの分離や受信 IP ルールが設定された環境を削除できるのは、管理者のみです。",
  "environments.newMenuTrigger": "新規",
  "environments.newMenuCreateNew": "新規作成",
  "environments.newMenuEnvGroup": "環境グループ",
  "environments.serviceLimitTitle":
    "Pro プランでさらにサービスを作成しましょう",
  "environments.serviceLimitBody":
    "アップグレードすると、サービスを無制限に作成でき、Pro プランのすべての機能を利用できます。",
  "environments.noEnvGroupsBody":
    "環境グループは、{name} 内の複数のサービスで共有できる環境変数とシークレットファイルのまとまりです。",
  "environments.chooserTitle": "新しい {type} を作成",
  "environments.chooserTypeService": "サービス",
  "environments.chooserDescription": "作成するサービスの種類を選択してください",
  "environments.chooserPageTitle": "新しいサービスを追加",
  "environments.chooserCard.static_site.title": "Static Sites",
  "environments.chooserCard.static_site.description":
    "グローバル CDN から配信される静的コンテンツ。フロントエンド、ブログ、コンテンツサイトに最適です。",
  "environments.chooserCard.web_service.title": "Web Services",
  "environments.chooserCard.web_service.description":
    "動的な Web アプリ。フルスタックアプリ、API サーバー、モバイルバックエンドに最適です。",
  "environments.chooserCard.private_service.title": "Private Services",
  "environments.chooserCard.private_service.description":
    "プライベートネットワーク上でホストされる Web アプリ。ほかの bex サービスからのみアクセスできます。",
  "environments.chooserCard.background_worker.title": "Background Workers",
  "environments.chooserCard.background_worker.description":
    "非同期タスクを処理する長時間稼働のサービス。通常はジョブキューからタスクを受け取ります。",
  "environments.chooserCard.background_worker.link": "新しい Worker",
  "environments.chooserCard.background_worker.type": "Worker",
  "environments.chooserCard.cron_job.title": "Cron Jobs",
  "environments.chooserCard.cron_job.description":
    "定期的なスケジュールで実行される短時間のタスク。",
  "environments.chooserCard.postgres.title": "Postgres",
  "environments.chooserCard.postgres.description":
    "リレーショナルなデータストレージ。ポイントインタイムリカバリ、リードレプリカ、高可用性に対応しています。",
  "environments.chooserCard.keyvalue.title": "Key Value",
  "environments.chooserCard.keyvalue.description":
    "マネージドの Redis® 互換ストレージ。共有キャッシュ、メッセージブローカー、ジョブキューとしての利用に最適です。",
  "environments.chooserCard.keyvalue.link": "新しい Key Value インスタンス",
  "environments.chooserCard.keyvalue.type": "Key Value インスタンス",
  "environments.chooserCard.sandbox-group.title": "サンドボックスグループ",
  "environments.chooserCard.sandbox-group.description":
    "信頼できないコードを実行するための、分離された一時的なコンピューティング環境。",
  "environments.movedServiceUngrouped":
    "{name} をグループ未設定に移動しました。",
  "environments.movedServicesUngrouped_other":
    "{count} 件のサービスをグループ未設定に移動しました。",
  "environments.movedServiceIntoNewProject":
    "{name} を新しいプロジェクト {project} に移動しました。",
  "environments.movedServicesIntoNewProject_other":
    "{count} 件のサービスを新しいプロジェクト {project} に移動しました。",
  "environments.movedServiceIntoNewEnvironment":
    "{name} を新しい環境 {environment} に移動しました。",
  "environments.movedServicesIntoNewEnvironment_other":
    "{count} 件のサービスを新しい環境 {environment} に移動しました。",
};

export default jaEnvironments;
