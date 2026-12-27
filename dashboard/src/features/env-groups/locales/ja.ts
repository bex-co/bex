const jaEnvGroups: Record<string, string> = {
  "envGroups.resourceType": "環境グループ",
  "envGroups.pageTitle": "環境グループ",
  "envGroups.pageDescription":
    "環境変数とシークレットファイルを複数のサービスで共有します。",
  "envGroups.newButton": "新規環境グループ",
  "envGroups.createVarsTitle": "環境変数",
  "envGroups.createVarsDescription":
    "リテラル値を設定するか、作成時に強力なシークレットを生成します。",
  "envGroups.varKeyLabel": "キー",
  "envGroups.varKeyPlaceholder": "API_TOKEN",
  "envGroups.varValueLabel": "値",
  "envGroups.varValuePlaceholder": "シークレット値",
  "envGroups.generateValue": "生成",
  "envGroups.addInitialVar": "環境変数を追加",
  "envGroups.importEnv": ".env からインポート",
  "envGroups.createFilesTitle": "シークレットファイル",
  "envGroups.createFilesDescription":
    "ファイルは暗号化され、/etc/secrets 配下にマウントされます。",
  "envGroups.fileNameLabel": "ファイル名",
  "envGroups.fileNamePlaceholder": "credentials.json",
  "envGroups.fileContentLabel": "内容",
  "envGroups.fileContentPlaceholder": "ファイルの内容",
  "envGroups.addInitialFile": "シークレットファイルを追加",
  "envGroups.servicesLoading": "ワークスペースのサービスを読み込み中…",
  "envGroups.invalidInitialContents":
    "グループを作成する前に、上で示された変数とファイルを修正してください。",
  "envGroups.nameLabel": "グループ名",
  "envGroups.namePlaceholder": "shared-production",
  "envGroups.invalidName": "グループ名を入力してください。",
  "envGroups.cancel": "キャンセル",
  "envGroups.createSubmit": "環境グループを作成",
  "envGroups.emptyTitle": "環境グループがありません。",
  "envGroups.emptyBody":
    "サービスにリンクする前に、共有設定を管理するグループを作成してください。",
  "envGroups.serviceCount_other": "{count} 件のリンク済みサービス",
  "envGroups.metadataTitle": "グループのメタデータ",
  "envGroups.ownerLabel": "オーナー",
  "envGroups.environmentLabel": "環境",
  "envGroups.workspaceLabel": "ワークスペース",
  "envGroups.workspaceScope": "ワークスペース（環境なし）",
  "envGroups.environmentLookupLoading": "環境を読み込み中…",
  "envGroups.environmentLookupFailed": "環境を読み込めませんでした",
  "envGroups.unknownEnvironment": "不明な環境 ({id})",
  "envGroups.createdAtLabel": "作成日時",
  "envGroups.updatedAtLabel": "更新日時",
  "envGroups.availabilityLabel": "ステータス",
  "envGroups.availabilityBusy":
    "保存中です。しばらくしてからもう一度お試しください",
  "envGroups.availabilityRepairRequired":
    "復旧が必要です。問題が続く場合は{support}ください",
  "envGroups.unavailableTitle": "環境グループは利用できません",
  "envGroups.unavailableBody":
    "このデプロイメントでは、シークレットストアが設定されていません。",
  "envGroups.forbiddenTitle": "権限がありません",
  "envGroups.forbiddenBody":
    "環境グループを表示または管理する権限がありません。",
  "envGroups.genericTitle": "環境グループを読み込めませんでした",
  "envGroups.genericBody": "問題が発生しました。もう一度お試しください。",
  "envGroups.errorTitle": "グループの内容を読み込めませんでした",
  "envGroups.errorBody": "問題が発生しました。もう一度お試しください。",
  "envGroups.backToList": "環境グループに戻る",
  "envGroups.renameButton": "名前を変更",
  "envGroups.manageButton": "管理",
  "envGroups.moveButton": "グループを移動",
  "envGroups.moveTitle": "環境グループを移動",
  "envGroups.moveDescription":
    "互換性のある環境を選択するか、このグループをワークスペースのスコープに戻します。",
  "envGroups.moveSubmit": "グループを移動",
  "envGroups.moveSuccess": "環境グループを移動しました",
  "envGroups.moveSuccessEnvironment":
    "{name} を {project} の {environment} 環境に移動しました。",
  "envGroups.moveSuccessWorkspace": "{name} を {workspace} に移動しました。",
  "envGroups.moveError": "グループを移動できませんでした",
  "envGroups.cloneButton": "グループを複製",
  "envGroups.cloneEnvGroupButton": "環境グループを複製",
  "envGroups.cloneTitle": "環境グループを複製",
  "envGroups.cloneDescription":
    "変数とファイルを新しいグループにコピーします。サービスのリンクはコピーされません。",
  "envGroups.cloneSubmit": "グループを複製",
  "envGroups.cloneSuccess": "{name} を複製しました",
  "envGroups.cloneSuccessEnvironment":
    "{name} を {project} の {environment} 環境に {cloneName} として複製しました。",
  "envGroups.cloneSuccessWorkspace":
    "{name} を {workspace} に {cloneName} として複製しました。",
  "envGroups.cloneError": "グループを複製できませんでした",
  "envGroups.environmentPlaceholder": "環境を選択",
  "envGroups.renameTitle": "環境グループの名前を変更",
  "envGroups.renameDescription":
    "名前を変更しても、グループの変数、ファイル、サービスのリンクは保持されます。",
  "envGroups.renameSubmit": "名前を保存",
  "envGroups.deleteButton": "グループを削除",
  "envGroups.deleteTitle": "環境グループを削除",
  "envGroups.deleteDescription":
    "この操作は元に戻せません。この環境グループを削除してもよろしいですか？",
  "envGroups.deleteDescriptionLinked":
    "この操作は元に戻せません。このグループを削除すると、リンクされたすべてのサービスがこのグループにアクセスできなくなります。自動デプロイが有効なリンク済みサービスでは、デプロイも開始されます。この環境グループを削除してもよろしいですか？",
  "envGroups.deletePrompt": "確認のため、下に {phrase} と入力してください。",
  "envGroups.deleteConfirm": "環境グループを削除",
  "envGroups.varsTitle": "環境変数",
  "envGroups.varsDescription":
    "値は暗号化され、リンクされたすべてのサービスに適用されます。",
  "envGroups.varsEmptyTitle": "環境変数はありません",
  "envGroups.varsEmptyBody":
    "今すぐ変数を追加できます。先にグループをリンクする必要はありません。",
  "envGroups.varDeleteConfirmBody":
    "リンクされたサービスは、この変数なしで再デプロイされます。ただし、自動デプロイがオフのリポジトリ連携サービスは現在のリリースを提供し続け、次回のデプロイで変更が反映されます。",
  "envGroups.filesTitle": "シークレットファイル",
  "envGroups.filesDescription":
    "暗号化されたファイルは、リンクされたすべてのサービスの /etc/secrets にマウントされます。",
  "envGroups.varsHiddenTitle": "環境変数は非表示です",
  "envGroups.filesHiddenTitle": "シークレットファイルは非表示です",
  "envGroups.contentsHidden": "変数とシークレットファイルは非表示です。",
  "envGroups.countHidden": "非表示",
  "envGroups.filesEmptyTitle": "シークレットファイルはありません",
  "envGroups.filesEmptyBody":
    "今すぐファイルを追加できます。先にグループをリンクする必要はありません。",
  "envGroups.fileDeleteConfirmBody":
    "リンクされたサービスは、このファイルなしで再デプロイされます。ただし、自動デプロイがオフのリポジトリ連携サービスは現在のリリースを提供し続け、次回のデプロイで変更が反映されます。",
  "envGroups.servicesTitle": "リンクされたサービス",
  "envGroups.servicesDescription":
    "リンクまたはリンク解除するとサービスの設定が変更されます。自動デプロイがオフのリポジトリ連携サービスには次回のデプロイで反映され、それ以外のサービスはすぐにデプロイされます。",
  "envGroups.selectService": "サービスを選択",
  "envGroups.linkButton": "サービスをリンク",
  "envGroups.unlinkButton": "リンク解除",
  "envGroups.unlinkServiceAria": "{name} のリンクを解除",
  "envGroups.noLinkedServices":
    "このグループは、まだどのサービスにもリンクされていません。それでも自由に編集できます。",
  "envGroups.servicesLoadError":
    "ワークスペースのサービスを読み込めませんでした。既存のリンクは下に引き続き表示されます。",
  "envGroups.incompatibleLink": "このグループの環境の外にリンクされています",
  "envGroups.searchPlaceholder": "環境グループを検索",
  "envGroups.searchLabel": "名前または ID で環境グループを検索",
  "envGroups.resetSearch": "検索をリセット",
  "envGroups.noMatchesTitle": "一致する環境グループはありません",
  "envGroups.noMatchesBody":
    "別の名前または ID を試すか、検索をリセットしてください。",
  "envGroups.colName": "環境グループ名",
  "envGroups.colEnvironment": "環境",
  "envGroups.colEnvVars": "環境変数",
  "envGroups.colSecretFiles": "シークレットファイル",
  "envGroups.colUpdated": "更新日時",
  "envGroups.rolloutNote":
    "リンクされたサービスは変更を適用するために再デプロイされています。ただし、自動デプロイがオフのリポジトリ連携サービスには次回のデプロイで反映されます。",
  "envGroups.linkChangeNote":
    "サービスの設定が変更されました。自動デプロイがオフのリポジトリ連携サービスには次回のデプロイで反映され、それ以外のサービスはすぐにデプロイされます。",
  "envGroups.unlinkChangeNote":
    "サービスの設定が変更されました。自動デプロイがオフのリポジトリ連携サービスには次回のデプロイで反映され、それ以外のサービスはすぐにデプロイされます。",
  "envGroups.createSuccess": "{name} を作成しました",
  "envGroups.createError": "{name} を作成できませんでした",
  "envGroups.renameSuccess": "名前を {name} に変更しました",
  "envGroups.renameError": "グループの名前を変更できませんでした",
  "envGroups.deleteSuccess": "{name} を削除しました。",
  "envGroups.deleteError": "グループを削除できませんでした",
  "envGroups.linkSuccess": "サービスをリンクしました",
  "envGroups.linkError": "サービスをリンクできませんでした",
  "envGroups.unlinkSuccess": "サービスのリンクを解除しました",
  "envGroups.unlinkError": "サービスのリンクを解除できませんでした",
  "envGroups.linkedToService": "{name} をこのサービスにリンクしました。",
  "envGroups.linkedToWebService":
    "{name} をこの Web Service にリンクしました。",
  "envGroups.linkedToPrivateService":
    "{name} をこの Private Service にリンクしました。",
  "envGroups.linkedToBackgroundWorker":
    "{name} をこの Background Worker にリンクしました。",
  "envGroups.linkedToCronJob": "{name} をこの Cron Job にリンクしました。",
  "envGroups.linkedToStaticSite":
    "{name} をこの Static Site にリンクしました。",
  "envGroups.linkedToBuildSource":
    "{name} をこのビルドソースにリンクしました。",
  "envGroups.unlinkedFromService":
    "{name} とこのサービスのリンクを解除しました。",
  "envGroups.unlinkedFromWebService":
    "{name} とこの Web Service のリンクを解除しました。",
  "envGroups.unlinkedFromPrivateService":
    "{name} とこの Private Service のリンクを解除しました。",
  "envGroups.unlinkedFromBackgroundWorker":
    "{name} とこの Background Worker のリンクを解除しました。",
  "envGroups.unlinkedFromCronJob":
    "{name} とこの Cron Job のリンクを解除しました。",
  "envGroups.unlinkedFromStaticSite":
    "{name} とこの Static Site のリンクを解除しました。",
  "envGroups.unlinkedFromBuildSource":
    "{name} とこのビルドソースのリンクを解除しました。",
  "envGroups.triggeringDeploy": "デプロイを開始しています。",
  "envGroups.triggeringBuild": "ビルドを開始しています。",
  "envGroups.triggeringLinkedDeploys":
    "リンクされた各リソースのデプロイを開始しています。",
  "envGroups.linkRefused":
    "{name} を {service} にリンクできませんでした。ページを更新してもう一度お試しください。",
  "envGroups.unlinkRefused":
    "{name} と {service} のリンクを解除できませんでした。ページを更新してもう一度お試しください。",
  "envGroups.deployNotTriggered": "デプロイを開始できませんでした。{reason}",
  "envGroups.buildNotTriggered": "ビルドを開始できませんでした。{reason}",
  "envGroups.linkedDeploysNotTriggered":
    "一部のデプロイを開始できませんでした。{reason}",
  "envGroups.varSaveSuccess": "{key} を保存しました",
  "envGroups.varsSaveSuccess": "環境変数を保存しました",
  "envGroups.varsSaveError": "環境変数を保存できませんでした",
  "envGroups.varSaveError": "{key} を保存できませんでした",
  "envGroups.varDeleteSuccess": "{key} を削除しました",
  "envGroups.varDeleteError": "{key} を削除できませんでした",
};

export default jaEnvGroups;
