const jaCapabilities: Record<string, string> = {
  "capabilities.reasonCanCreate":
    "あなたのロールではこの変更はできません。ワークスペースの管理者に依頼してください。",
  "capabilities.reasonCanOperate":
    "あなたのロールでは、このサービスを閲覧のみできます。変更するには、ワークスペースの管理者に依頼してください。",
  "capabilities.reasonCanViewSensitive":
    "あなたのロールではシークレットの値を表示できません。ワークスペースの管理者に依頼してください。",
  "capabilities.reasonCanManageBilling":
    "あなたのロールでは請求を管理できません。ワークスペースの管理者または請求担当のメンバーに依頼してください。",
  "capabilities.reasonCanViewBilling":
    "あなたのロールでは請求の詳細を表示できません。ワークスペースの管理者に依頼してください。",
  "capabilities.reasonCanViewActivity":
    "あなたのロールではサービスのイベント、デプロイ、メトリクスを表示できません。ワークスペースの管理者に依頼してください。",
  "capabilities.reasonCanViewLogs":
    "あなたのロールではログを表示できません。ワークスペースの管理者に依頼してください。",
  "capabilities.roleDeniedTitle": "あなたのロールでは利用できません",
  "capabilities.reasonCanManage":
    "あなたのロールではメンバーを管理できません。ワークスペースの管理者に依頼してください。",
  "capabilities.actionDenied":
    "あなたのロールではこの操作はできません。ワークスペースの管理者に依頼してください。",
  "capabilities.actionAdminOnly": "この操作は管理者のみ実行できます。",
  "capabilities.actionPrimaryOnly":
    "この操作はプライマリデータベースに適用され、リードレプリカには適用されません。",
  "capabilities.actionUnavailable":
    "サーバーが現在、この操作を確認できませんでした。もう一度お試しください。",
  "capabilities.actionChecking":
    "この操作を実行できるかどうかを確認しています…",
  "capabilities.blockedProtectedConfirmation":
    "この保護されたリソースでは、この操作を実行する前に追加の確認が必要です。",
  "capabilities.blockedSuspended":
    "サービスが一時停止中のため利用できません。先に再開してください。",
  "capabilities.blockedNotSuspended":
    "このリソースはすでに実行中のため、再開するものはありません。",
  "capabilities.blockedNoActiveDeploy":
    "現在、キャンセルできるアクティブなデプロイはありません。",
  "capabilities.blockedNoActiveRun":
    "現在、キャンセルできるアクティブな実行はありません。",
  "capabilities.blockedNoEligibleRollbackTarget":
    "ロールバック先として利用できる以前のデプロイはありません。",
  "capabilities.blockedBillingBlocked":
    "この操作を実行する前に、請求の確認が必要です。請求ページで解決してください。",
  "capabilities.blockedExpired":
    "無料プランの有効期限が切れたため、このリソースは一時停止のままです。再開するには有料プランにアップグレードしてください。",
  "capabilities.blockedRecoveryFailed":
    "このデータベースの復旧に失敗したため、削除するまでこの状態のままになります。削除して、新しい復旧を開始してください。",
  "capabilities.blockedFreeHoursExhausted":
    "今月の無料インスタンス時間を使い果たしたため、このサービスは一時停止のままです。無料サービスは翌月に再開します。今すぐ実行するには有料プランにアップグレードしてください。",
  "capabilities.blockedBandwidthExhausted":
    "今月のプランに含まれる帯域を使い果たしたため、このサービスは一時停止のままです。サービスは翌月に再開します。今すぐ実行するにはお支払い方法を追加してください。",
  "capabilities.blockedHighEgress":
    "この無料 Web サービスはパブリックインターネットへ異常に多くの通信を送信したため、一時停止のままです。実行するにはコンピュートプランをアップグレードしてください。",
  "capabilities.blockedPaidPlanRequired":
    "シェルを利用するには有料のコンピュートプランが必要です。無料のサービスではSSHもシェルも使えません。",
  "capabilities.blockedScalePlanRequired":
    "Webサービスと静的サイトのインバウンドIPルールにはScaleプラン以上が必要です。",
  "capabilities.blockedNoRunningInstance":
    "このサービスにはまだ公開中のデプロイがありません。先にデプロイするか、実行中のデプロイが公開されるまでお待ちください。",
  "capabilities.blockedNoSuccessfulBuild":
    "まだ成功したビルドが検出されていません。最初のデプロイが公開されるまでお待ちください。",
  "capabilities.blockedBuildSourceNotBuilt":
    "このサービスのビルドソースはまだビルドされていません。先にビルドしてください。",
  "capabilities.blockedDiskAttached":
    "このサービスにはすでにディスクがあります。1つのサービスに追加できるディスクは1つだけです。",
  "capabilities.blockedMultipleInstances":
    "永続ディスクを使用するサービスは 1 インスタンスでのみ実行できます。ディスクを追加する前に 1 インスタンスへスケールダウンしてください。",
  "capabilities.blockedAutoscalingEnabled":
    "永続ディスクを使用するサービスではオートスケーリングを利用できません。ディスクを追加する前にオートスケーリングを無効にしてください。",
  "capabilities.blockedDiskRestoreInProgress":
    "このディスクではすでにスナップショットを復元中です。その復元が完了するまでお待ちください。",
  "capabilities.blockedUnavailable":
    "サーバーが現在、この操作を確認できませんでした。もう一度お試しください。",
  "capabilities.blockedGeneric":
    "現在、サーバーがこの操作を許可していません。もう一度お試しください。",
  "capabilities.grantUnavailable":
    "権限を更新できませんでした。もう一度お試しください。ロールが変更されたわけではありません。",
  "capabilities.grantStale": "この操作を実行する前に、権限の更新が必要です。",
};

export default jaCapabilities;
