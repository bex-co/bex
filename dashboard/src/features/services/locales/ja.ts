const jaServices: Record<string, string> = {
  "services.protectedConfirmationTitle": "保護された環境の確認",
  "services.protectedConfirmationBody":
    "「{name}」は保護された環境に属しています。続行するには、bex-api が返した sudo コマンドをそのまま入力してください。",
  "services.protectedConfirmationPrompt":
    "確認のため、下に {phrase} と入力してください。",
  "services.connect": "接続",
  "services.connectSSH": "SSH",
  "services.openBrowserTerminal": "ブラウザーターミナルを開く",
  "services.connectInternal": "内部",
  "services.connectInternalLead":
    "このワークスペースのすべての bex サービスは、プライベートネットワーク経由で内部通信できます。ただし、境界を越えるトラフィックをブロックしている環境は除きます。",
  "services.connectInternalFreeNote":
    "無料の Web サービスはプライベートネットワークのトラフィックを受信できません。内部アドレスを使うにはアップグレードしてください。",
  "services.headerServiceAddress": "サービスアドレス",
  "services.openPorts": "公開ポート",
  "services.openPortsPrimary": "プライマリ",
  "services.internalCopy": "内部アドレスをコピー",
  "services.internalCopied": "内部アドレスをコピーしました",
  "services.internalCopyError": "内部アドレスをコピーできませんでした",
  "services.sshCopy": "SSH コマンドをコピー",
  "services.sshCopied": "SSH コマンドをコピーしました",
  "services.sshCopyError": "SSH コマンドをコピーできませんでした",
  "services.sshUnavailable": "SSH は利用できません",
  "services.sshUnavailableHint":
    "SSH を使うには、稼働中の有料の Web、プライベート、またはバックグラウンドサービスと、有効なゲートウェイが必要です。",
  "services.sshUnavailableSuspended":
    "このサービスは一時停止中です。SSH で接続するには再開してください。",
  "services.sshUnavailableSuspendedFree":
    "このサービスは一時停止中で、SSH には有料のコンピュートプランが必要です。再開するとトラフィックは復旧しますが、Free サービスにはシェルアクセスが含まれません。",
  "services.sshUnavailableSuspendedUnpaid":
    "このサービスは一時停止中で、SSH には有料のコンピュートプランが必要です。再開するとトラフィックは復旧しますが、シェルアクセスには引き続き有料プランが必要です。",
  "services.sshUnavailableFree":
    "SSH には有料のコンピュートプランが必要です。Free サービスにはシェルアクセスが含まれません。",
  "services.sshUnavailablePendingPaidPlan":
    "SSH には有料のコンピュートプランが必要ですが、このサービスはまだ Free で稼働しています。デプロイすると、保存済みのコンピュートプランが適用されます。",
  "services.sshUnavailableApplyingPaidPlan":
    "SSH には有料のコンピュートプランが必要ですが、このサービスはまだ Free で稼働しています。保存済みのコンピュートプランは、現在のデプロイが完了すると適用されます。",
  "services.sshRemedyResume": "サービスを再開",
  "services.sshRemedyChangePlan": "コンピュートプランを変更",
  "services.shellDescription":
    "稼働中のサービスインスタンスのシェルを、ターミナルから開きます。",
  "services.upgradeShellTitle": "シェルアクセスを有効にする",
  "services.upgradeDiskTitle": "ディスクアクセスを有効にする",
  "services.upgradeDescription":
    "インスタンスをアップグレードして、bex をさらに活用しましょう。",
  "services.upgradeShellUnsupported":
    "無料のコンピュートプランではシェルはサポートされていません。",
  "services.upgradeDiskUnsupported":
    "無料のコンピュートプランではディスクはサポートされていません。",
  "services.upgradeBody":
    "{unsupported}{plan} コンピュートプランにアップグレードすると、次の機能も利用できます：",
  "services.upgradeIncludesZeroDowntime": "ゼロダウンタイム",
  "services.upgradeIncludesShell": "Web シェルと SSH アクセス",
  "services.upgradeIncludesDisks": "永続ディスク",
  "services.upgradeIncludesScaling": "スケーリング",
  "services.upgradeReview": "アップグレードオプションを確認",
  "services.upgradeBadgeNotice": "この機能を使うには、{link}してください。",
  "services.upgradeBadgeLink": "コンピュートプランをアップグレード",
  "services.shellSampleWelcome": "bex Shell へようこそ。",
  "services.shellSampleIntro": "シェルでは次のようなことができます：",
  "services.shellSampleInteract": "サービスをリモートで操作する",
  "services.shellSampleCareful":
    "気をつけてください、宇宙飛行士！ここは稼働中の本番環境です。",
  "services.shellManageKeys": "SSH 公開鍵を管理",
  "services.shellUnavailableTitle": "シェルアクセスは利用できません",
  "services.shellUnavailableBody":
    "シェルアクセスには、稼働中の有料の Web、プライベート、またはバックグラウンドサービスと、有効な SSH ゲートウェイが必要です。",
  "services.shellWebTitle": "Web シェル",
  "services.shellHeaderCommand": "SSH コマンド:",
  "services.shellHeaderWithoutSsh":
    "SSH を設定せずに、サービス内でコマンドを実行できます。",
  "services.shellHeaderNeedsKey": "{intro}SSH を使うには、{link}",
  "services.shellHeaderAddKeyLink": "SSH 公開鍵を追加してください。",
  "services.shellHeaderRedeploy":
    "{intro}{link} アクセスを有効にするには、サービスを再デプロイしてください。",
  "services.shellHeaderCronRedeploy":
    "{intro}シェルアクセスを有効にするには、Cron Job を再デプロイしてください。",
  "services.shellHeaderOffline":
    "{intro}{link} で接続できるのは実行中のサービスのみです。現在、このサービスは実行されていません。",
  "services.shellNoRunningInstance":
    "このサービスにはまだ実行中のインスタンスがありません。",
  "services.shellConnecting": "接続しています…",
  "services.shellStillConnecting": "まだ接続しています…",
  "services.shellReconnecting": "再接続しています…",
  "services.shellDisconnected": "シェルの接続が切れました。",
  "services.shellExited": "シェルが終了しました。",
  "services.shellExitedWithCode": "シェルがコード {code} で終了しました。",
  "services.shellNoShell":
    "このイメージには /bin/sh がないため、シェルを開始できません。",
  "services.shellStartNew": "新しいシェルを開始",
  "services.shellMinimize": "最小化",
  "services.shellConnect": "シェルを開始",
  "services.shellErrorGeneric": "シェルを開始できませんでした。",
  "services.shellErrorUnavailable":
    "このプラットフォームではブラウザー内シェルが有効になっていません。代わりに上の SSH コマンドを使用してください。",
  "services.shellAccessLimited": "シェルアクセスは制限されています",
  "services.shellRefusedForbidden":
    "このサービスでシェルを開く権限がありません。",
  "services.shellRefusedGeneric":
    "シェルを起動できませんでした。ページを再読み込みするか、サービスをもう一度手動でデプロイしてください。",
  "services.shellRefusedError": "エラー: {message}",
  "services.shellInstanceLabel": "インスタンス",
  "services.shellInstancePickerLabel": "インスタンスを選択",
  "services.shellInstanceOnlyOne":
    "このサービスにはインスタンスが 1 つしかありません。スケールアップすると、別のインスタンスにも SSH 接続できます。",
  "services.shellInstanceUnavailable": "{instance} は利用できません。",
  "services.shellInstanceConnected": "現在は {instance} に接続しています。",
  "services.actions": "操作",
  "services.statTotal": "サービス合計",
  "services.statRunning": "稼働中",
  "services.statSuspended": "一時停止中",
  "services.cardTitle": "サービス",
  "services.colName": "名前",
  "services.colStatus": "ステータス",
  "services.colUrl": "URL",
  "services.colBlueprintName": "Blueprint 名",
  "services.blueprintNameHelp":
    "Blueprint マニフェストの services[].name には、この変更できない名前を使用してください。表示名や公開ホスト名は異なる場合があります。",
  "services.colSlug": "スラッグ",
  "services.instancesSuspended": "0（再開すると {n}）",
  "services.instancesSleeping": "0（復帰すると {n}）",
  "services.colInstances": "インスタンス",
  "services.colRevision": "リビジョン",
  "services.colCreated": "作成日時",
  "services.colActions": "操作",
  "services.statusRunning": "稼働中",
  "services.statusSuspended": "一時停止中",
  "services.statusSleeping": "スリープ中",
  "services.undeployedChangesSuspendedHint":
    "保存した変更はまだ反映されていません。サービスを再開してからデプロイすると反映されます。",
  "services.undeployedChangesHint":
    "保存した変更はまだ反映されていません。標準のデプロイを実行すると反映されます。",
  "services.undeployedChangesApplyingHint":
    "保存した変更は、現在のデプロイが完了すると反映されます。",
  "services.undeployedChangesOverrideHint":
    "このデプロイでは、このデプロイ用に選択した {running} を実行します。保存されているイメージは {saved} で、標準のデプロイを実行すると元に戻ります。",
  "services.statusSleepingHint":
    "リソース節約のためスリープ中です。公開 URL への次のリクエストで起動します。",
  "services.statusPending": "保留中",
  "services.statusBuilding": "ビルド中",
  "services.statusDeploying": "デプロイ中",
  "services.statusCanceled": "キャンセル済み",
  "services.statusDeleting": "削除中",
  "services.statusFailed": "失敗",
  "services.statusUnknown": "不明",
  "services.actionsMenu": "{name} の操作",
  "services.actionResume": "再開",
  "services.actionRestart": "再起動",
  "services.confirmRestartTitle": "{name} を再起動しますか？",
  "services.confirmRestartBody":
    "{name} は、現在実行中のコミットまたはイメージで再起動します。その後にプッシュされたコミットはデプロイされません。新しいインスタンスは、正常になった時点で古いものと入れ替わります。",
  "services.confirmCancel": "キャンセル",
  "services.toastResumed": "{name} を再開しました。",
  "services.toastResumeError":
    "{name} の再開中にエラーが発生しました。もう一度お試しください。",
  "services.toastRestartSuccess": "{name} を再起動しています…",
  "services.toastError":
    "{name} を更新できませんでした。もう一度お試しください。",
  "services.errorTitle": "サービスを読み込めませんでした",
  "services.errorBody":
    "bex-api へのリクエストが失敗しました。接続を確認して、もう一度お試しください。",
  "services.emptyTitle": "サービスはまだありません",
  "services.emptyBody": "最初の App をデプロイすると、ここに表示されます。",
  "services.headerServiceId": "サービス ID:",
  "services.headerServicePhase": "サービス",
  "services.headerLatestDeploy": "最新のデプロイ",
  "services.headerDeployInstances": "インスタンス:",
  "services.headerDeployInstance": "インスタンス:",
  "services.headerRuntime": "ランタイム",
  "services.headerMoreFacts": "詳細情報",
  "services.headerLastRun": "最後に成功した実行",
  "services.headerLastRunUtc": "UTC：{time}",
  "services.headerRuns": "実行",
  "services.headerRunsDockerCmd": "{dockerfile} の {cmd}",
  "services.headerNoSuccessfulRuns": "成功した実行はまだありません。",
  "services.suspendedNoticeManual": "手動で一時停止中",
  "services.suspendedNoticeByYou": "あなたにより一時停止中",
  "services.suspendedNoticeTitle": "一時停止中",
  "services.suspendedNoticeByPlatform": "bex により一時停止中",
  "services.suspendedNoticeCrashLoop":
    "繰り返しクラッシュしたため、このサービスは一時停止されました",
  "services.suspendedNoticeBody":
    "一時停止中のサービスには料金がかかりません。",
  "services.suspendedNoticeResume": "サービスを再開",
  "services.suspendedNoticeCrashLoopBody":
    "24 時間のうちにサービスで複数回の障害が報告されたため、利用料金の請求を止めるためにサービスを自動的に一時停止しました。サービスのログを確認して問題を診断してください。解決したら、サービスを再開し、手動デプロイで{link}を実行できます。ご不明な点は{support}ください。",
  "services.suspendedNoticeViewLogs": "サービスのログを表示",
  "services.suspendedNoticeResumeType": "{type} を再開",
  "services.suspendedNoticeFreeUsage": "無料利用枠の上限に達しました",
  "services.suspendedNoticeFreeUsageBody":
    "次の請求期間までサービスは一時停止されます。すぐに再開するには、コンピュートプランをアップグレードしてください。",
  "services.suspendedNoticeUpgradePlan": "コンピュートプランをアップグレード",
  "services.suspendedNoticeHighEgress": "サービスが一時停止されました",
  "services.suspendedNoticeHighEgressBody":
    "サービスが開始した通信量が多いため、サービスは一時停止されました。すぐに再開するには、コンピュートプランをアップグレードしてください。",
  "services.suspendedNoticeBandwidth": "bex によりサービスが一時停止されました",
  "services.suspendedNoticeBandwidthBody":
    "Hobby ワークスペースの帯域幅をすべて使用したため、サービスは一時停止されています",
  "services.headerCopyServiceId": "サービス ID をコピー",
  "services.headerCopyUrl": "サービス URL をコピー",
  "services.headerMoreUrls": "その他の URL を表示",
  "services.headerMoreUrlsList": "その他の URL",
  "services.headerInternalAddress": "内部アドレス",
  "services.headerInternalAddresses": "内部アドレス",
  "services.headerInternalAddressHelp":
    "このサービスへの接続に使うプライベートな host:port の値です。",
  "services.headerInternalAddressesHelp":
    "このサービスへの接続に使うプライベートな host:port の値です。",
  "services.headerInternalAddressesShowMore": "さらに {count} 件を表示",
  "services.headerInternalAddressesShowLess": "表示を減らす",
  "services.headerCopied": "クリップボードにコピーしました",
  "services.headerCopyError": "クリップボードにコピーできませんでした",
  "services.navLogs": "ログ",
  "services.navMetrics": "メトリクス",
  "services.navRedirects": "リダイレクト/リライト",
  "services.navHeaders": "ヘッダー",
  "services.scalingTitle": "オートスケーリング",
  "services.autoscaleMinInstances": "最小インスタンス数",
  "services.autoscaleMaxInstances": "最大インスタンス数",
  "services.scalingEnabled": "オートスケーリングを有効にする",
  "services.scalingMinInstances": "最小インスタンス数",
  "services.scalingMaxInstances": "最大インスタンス数",
  "services.scalingTargetCPU": "目標 CPU %",
  "services.scalingTargetMemory": "目標メモリ %",
  "services.scalingValidationMinMax":
    "最小インスタンス数は最大インスタンス数以下にしてください。",
  "services.scalingSave": "保存",
  "services.scalingSaved": "オートスケーリングの設定を保存しました。",
  "services.scalingDisabled": "オートスケーリングを無効にしました。",
  "services.scalingError": "オートスケーリングの設定を更新できませんでした。",
  "services.scalingDescription":
    "CPU とメモリの使用率に基づいて、このサービスを自動的にスケールアップまたはスケールダウンします。",
  "services.scalingOn": "オートスケーリング オン",
  "services.scalingPaidOnly":
    "オートスケーリングは有料プランで利用できます。有効にするにはアップグレードしてください。",
  "services.computePlanPendingDeploy":
    "現在 {runningPlan} で稼働中です。{savedPlan} は次回のデプロイで適用されます。",
  "services.computePlanApplyingDeploy":
    "現在 {runningPlan} で稼働中です。{savedPlan} は現在のデプロイが完了すると適用されます。",
  "services.scalingPendingPaidDeploy":
    "このサービスは現在 Free プランで稼働しています。オートスケーリングを有効にするには、保存済みのコンピュートプランをデプロイしてください。",
  "services.scalingApplyingPaidDeploy":
    "このサービスは現在 Free プランで稼働しています。保存済みのコンピュートプランは、現在のデプロイが完了すると適用されます。",
  "services.scalingPendingFreeDeploy":
    "次回のデプロイで Free プランへダウングレードされる予定です。Free プランではオートスケーリングは利用できません。",
  "services.scalingApplyingFreeDeploy":
    "現在のデプロイが完了すると Free プランへダウングレードされます。Free プランではオートスケーリングは利用できません。",
  "services.scalingManualPendingPaidDeploy":
    "このサービスは現在 Free インスタンス 1 台で稼働しています。複数インスタンスへスケールするには、保存済みのコンピュートプランをデプロイしてください。",
  "services.scalingManualApplyingPaidDeploy":
    "このサービスは現在 Free インスタンス 1 台で稼働しています。現在のデプロイが完了すると、複数インスタンスへスケールできます。",
  "services.scalingManualPendingFreeDeploy":
    "次回のデプロイで Free プランへダウングレードされる予定です。Free へのダウングレードが保留中の間は 2 インスタンス以上へスケールできません。",
  "services.scalingManualApplyingFreeDeploy":
    "現在のデプロイが完了すると Free プランへダウングレードされます。Free へのダウングレードが保留中の間は 2 インスタンス以上へスケールできません。",
  "services.scalingPaidOnlyInactive":
    "オートスケーリングの設定は保存されていますが、Free プランでは無効です。このサービスが有料プランに移行すると有効になります。保存した設定を削除するには、オートスケーリングをオフにしてください。",
  "services.scalingProPlanOnly":
    "オートスケーリングは Pro 以上のワークスペースプランで利用できます。このワークスペースは Hobby です。",
  "services.scalingProPlanOnlyRunning":
    "オートスケーリングにはワークスペースの Pro プラン以上が必要です。以下の有効なポリシーを無効にすると、手動で設定したインスタンス数に戻ります。",
  "services.scalingMetricsUnavailableTitle":
    "オートスケーリングは一時停止中です: 使用率メトリクスを取得できません",
  "services.scalingMetricsUnavailableBody":
    "CPU とメモリの使用率を再び読み取れるようになるまで、サービスは現在のインスタンス数を維持します。オートスケーリングの設定は保存されています。",
  "services.scalingOff": "オートスケーリング オフ",
  "services.scalingInstancesTitle": "インスタンス数",
  "services.scalingInstancesHint":
    "bex は、指定した範囲内でこのサービスのインスタンス数を調整します。",
  "services.scalingRunningInstances_other":
    "現在実行中: {count} 個のインスタンス",
  "services.scalingCPUTitle": "目標 CPU 使用率",
  "services.scalingCPUHint":
    "平均 CPU 使用率がこの値を大きく上回る、または下回る場合、bex はそれに応じてインスタンスを追加または削除します。",
  "services.scalingMemoryTitle": "目標メモリ使用率",
  "services.scalingMemoryHint":
    "平均メモリ使用率がこの値を大きく上回る、または下回る場合、bex はそれに応じてインスタンスを追加または削除します。",
  "services.scalingCancel": "キャンセル",
  "services.scalingSaveChanges": "変更を保存",
  "services.scalingDisableConfirmTitle": "オートスケーリングを無効にしますか？",
  "services.scalingDisableConfirmBody":
    "サービスは、手動スケーリングで指定した固定数のインスタンスで実行されます。",
  "services.scalingDisableConfirmAction": "無効にする",
  "services.scalingEnableConfirmTitle": "オートスケーリングを有効にしますか？",
  "services.scalingEnableConfirmBody":
    "サービスがスケールアップすると、実行中の各インスタンスは同じコンピュートプランを使用し、それに応じて課金されます。",
  "services.scalingEnableConfirmAction": "有効にする",
  "services.scalingDisableCPUConfirmBody":
    "CPU に基づくオートスケーリングを無効にすると、このサービスのオートスケーリングは完全に無効になります。よろしいですか？",
  "services.scalingDisableMemoryConfirmBody":
    "メモリに基づくオートスケーリングを無効にすると、このサービスのオートスケーリングは完全に無効になります。よろしいですか？",
  "services.scalingManualTitle": "手動スケーリング",
  "services.scalingManualDescription":
    "自動的に負荷分散される複数のインスタンスを実行します。すべてのインスタンスは同じコンピュートプランを使用し、それに応じて課金されます。",
  "services.scalingManualDescriptionFree":
    "Free サービスは 1 つのインスタンスで実行されます。負荷分散された複数のインスタンスを実行するには、有料プランにアップグレードしてください。",
  "services.scalingManualInstances": "インスタンス",
  "services.scalingDiskUnsupported":
    "ディスクが接続されたサーバーではスケーリングはサポートされていません。",
  "services.scalingDiskChangeSettings": "ディスク設定を変更",
  "services.scalingMetricsTitle": "最近のメトリクス",
  "services.scalingMetricsNote": "過去 48 時間のメトリクスを表示しています。",
  "services.scalingMetricsNoteWindow":
    "{window} のメトリクスを表示しています。",
  "services.scalingMetricsViewAll": "すべてのメトリクスを表示",
  "services.scalingMetricsMemory": "平均メモリ使用率",
  "services.scalingMetricsCPU": "平均 CPU 使用率",
  "services.scalingMetricsAcross": "全インスタンス",
  "services.scalingMetricsEmpty": "過去 48 時間のデータはありません",
  "services.navEnvironment": "環境",
  "services.envTitle": "環境変数",
  "services.envDescription":
    "環境ごとの設定とシークレットを設定し、コードからその値を読み取ります。",
  "services.envColKey": "キー",
  "services.envColValue": "値",
  "services.envShowMore": "さらに表示",
  "services.envShowLess": "表示を減らす",
  "services.envManifestManaged": "Blueprint で管理",
  "services.envManifestManagedBody":
    "この変数はサービスの render.yaml で宣言されています。ここで変更できますが、次の Blueprint 同期でファイルの値に戻ります。",
  "services.envShowSecret": "シークレットを表示",
  "services.envShowSecretOne": "{name} のシークレットを表示",
  "services.envHideSecret": "シークレットを非表示",
  "services.envHideSecretOne": "{name} のシークレットを非表示",
  "services.envCopyValue": "値をコピー",
  "services.envCopyValueOne": "{name} の値をコピー",
  "services.envRevealError": "値を読み込めませんでした。",
  "services.envEmptyTitle": "環境変数はありません",
  "services.envEmptyBody": "変数を追加して、このサービスを設定します。",
  "services.envUnavailableTitle": "環境変数は利用できません",
  "services.envUnavailableBody":
    "このデプロイ環境ではシークレットストアが設定されていません。",
  "services.envForbiddenTitle": "権限がありません",
  "services.envForbiddenBody":
    "このサービスの環境変数を表示する権限がありません。",
  "services.envErrorTitle": "環境変数を読み込めませんでした",
  "services.envErrorBody": "問題が発生しました。もう一度お試しください。",
  "services.envAdd": "変数を追加",
  "services.envExport": "エクスポート",
  "services.envExportSuccess": "{file} をダウンロードしました",
  "services.envExportError":
    "環境変数をすべてエクスポートできませんでした。ファイルはダウンロードされていません。",
  "services.envEdit": "編集",
  "services.envDelete": "削除",
  "services.envValueFor": "{name} の値",
  "services.envDeleteOne": "{name} を削除",
  "services.envSave": "保存",
  "services.envCancel": "キャンセル",
  "services.envKeyPlaceholder": "NAME_OF_VARIABLE",
  "services.envValuePlaceholder": "値",
  "services.envGenerate": "生成",
  "services.envGeneratePlaceholder": "保存時に安全に生成されます",
  "services.envInvalidKey":
    "英数字、ドット、ハイフン、アンダースコアを 253 文字以内で使用してください。「.」のみ、または「..」で始まる名前は使えません。",
  "services.envKeyRule":
    "環境変数のキーには英字、数字、'_'、'-'、'.' のみ使用でき、数字で始めることはできません。",
  "services.envKeySingle":
    "キーを単独のアンダースコアまたはピリオドにすることはできません。",
  "services.envDeleteConfirmTitle": "{key} を削除しますか？",
  "services.envDeleteConfirmBody":
    "この変数なしでサービスが再デプロイされます。",
  "services.envRolloutNote":
    "変更を反映するため、サービスを再デプロイしています。",
  "services.envSaveSuccess": "{key} を保存しました",
  "services.envSaveError": "{key} を保存できませんでした",
  "services.envDeleteSuccess": "{key} を削除しました",
  "services.envDeleteError": "{key} を削除できませんでした",
  "services.secretFilesTitle": "シークレットファイル",
  "services.secretFilesDescription":
    "シークレットデータを含むプレーンテキストファイル（.env ファイルや秘密鍵など）を保存します。ビルド時と実行時に、アプリのルートディレクトリまたは /etc/secrets/<ファイル名> から読み取れます。",
  "services.secretFilesDescriptionBuild":
    "シークレットデータを含むプレーンテキストファイル（.env ファイルや秘密鍵など）を保存します。ビルド時に、アプリのルートディレクトリまたは /etc/secrets/<ファイル名> から読み取れます。",
  "services.secretFilesDescriptionRuntime":
    "シークレットデータを含むプレーンテキストファイル（.env ファイルや秘密鍵など）を保存します。実行時に、アプリのルートディレクトリまたは /etc/secrets/<ファイル名> から読み取れます。",
  "services.secretFileColName": "ファイル名",
  "services.secretFileColContent": "内容",
  "services.secretFileLoadError":
    "このシークレットファイルの内容を読み込めませんでした。",
  "services.secretFileRevealError":
    "このシークレットファイルの内容を読み込めませんでした。ダイアログを閉じて、もう一度お試しください。",
  "services.secretFilesEmptyTitle": "シークレットファイルはありません",
  "services.secretFilesEmptyBody":
    "ファイルを追加して、シークレットの内容をこのサービスにマウントします。",
  "services.secretFilesUnavailableTitle":
    "シークレットファイルは利用できません",
  "services.secretFilesUnavailableBody":
    "このデプロイ環境ではシークレットストアが設定されていません。",
  "services.secretFilesForbiddenTitle": "権限がありません",
  "services.secretFilesForbiddenBody":
    "このサービスのシークレットファイルを表示する権限がありません。",
  "services.secretFilesErrorTitle":
    "シークレットファイルを読み込めませんでした",
  "services.secretFilesErrorBody":
    "問題が発生しました。もう一度お試しください。",
  "services.secretFileAdd": "シークレットファイルを追加",
  "services.secretFileNamePlaceholder": "filename.ext",
  "services.secretFileContentPlaceholder": "ファイルの内容",
  "services.secretFileInvalidName":
    "英数字、ドット、ハイフン、アンダースコアを 253 文字以内で使用してください。「.」や「..」は使えません。",
  "services.secretFileNameRule":
    "ファイル名には英字、数字、'_'、'-'、'.' のみ使用でき、英字または '.' で始める必要があります。",
  "services.secretFileDeleteConfirmTitle": "{name} を削除しますか？",
  "services.secretFileDeleteConfirmBody":
    "このファイルなしでサービスが再デプロイされます。",
  "services.secretFileSaveSuccess": "{name} を保存しました",
  "services.secretFileSaveError": "{name} を保存できませんでした",
  "services.secretFileDeleteSuccess": "{name} を削除しました",
  "services.secretFileDeleteError": "{name} を削除できませんでした",
  "services.envGroupsTitle": "環境グループ",
  "services.envGroupsDescription":
    "このサービスや他のサービスにリンクできる、環境変数とシークレットファイルの再利用可能なまとまりです。",
  "services.envGroupsEmptyTitle": "環境グループはありません",
  "services.envGroupsEmptyBody":
    "グループを作成して、サービス間で設定を共有します。",
  "services.envGroupsUnavailableTitle": "環境グループは利用できません",
  "services.envGroupsUnavailableBody":
    "このデプロイ環境ではシークレットストアが設定されていません。",
  "services.envGroupsForbiddenTitle": "権限がありません",
  "services.envGroupsForbiddenBody": "環境グループを表示する権限がありません。",
  "services.envGroupsErrorTitle": "環境グループを読み込めませんでした",
  "services.envGroupsErrorBody": "問題が発生しました。もう一度お試しください。",
  "services.envGroupCreateSubmit": "作成",
  "services.envGroupNamePlaceholder": "group-name",
  "services.envGroupNameLabel": "グループ名",
  "services.envGroupInvalidName": "グループ名を入力してください。",
  "services.envGroupLinked": "リンク済み",
  "services.envGroupWorkspaceScope": "ワークスペース",
  "services.envGroupOutOfScope":
    "スコープは {groupScope} ですが、このサービスは {serviceScope} にあります。変数とファイルは引き続き適用されます。",
  "services.envGroupOutOfScopeNoEnvironment":
    "スコープは {groupScope} ですが、このサービスには環境がありません。変数とファイルは引き続き適用されます。",
  "services.envGroupEmptyContents": "変数やファイルはまだありません。",
  "services.envGroupKeyOverridden":
    "このサービス自身の環境変数 {key} で上書きされています",
  "services.envGroupFileOverridden":
    "このサービス自身のシークレットファイル {name} で上書きされています",
  "services.envGroupKeyShadowedByGroup":
    "後から作成された {group} によって上書きされています",
  "services.envGroupFileShadowedByGroup":
    "後から作成された {group} によって上書きされています",
  "services.envGroupOverriddenNote":
    "取り消し線のキーは、このサービス自身の環境変数で上書きされています。",
  "services.envGroupLink": "リンク",
  "services.envGroupUnlink": "リンク解除",
  "services.envGroupUnlinkAria": "{name} のリンクを解除",
  "services.envGroupLinkChoiceAria": "{choice}：{name}",
  "services.envGroupLinkOptionsAria": "{name} をリンクするその他の方法",
  "services.envGroupUnlinkOptionsAria": "{name} のリンクを解除するその他の方法",
  "services.envGroupUnlinkConfirmTitle": "環境グループのリンク解除",
  "services.envGroupUnlinkConfirmBody":
    "{name} のリンクを解除してもよろしいですか？",
  "services.linkChoiceRebuildDeploy": "リンク、再ビルド、デプロイ",
  "services.linkChoiceDeploy": "リンクしてデプロイ",
  "services.linkChoiceRebuild": "リンクして再ビルド",
  "services.linkChoiceRebuildApply": "リンク、再ビルドして次回の実行で適用",
  "services.linkChoiceApply": "リンクして次回の実行で適用",
  "services.linkChoiceOnly": "リンクのみ",
  "services.unlinkChoiceRebuildDeploy": "リンク解除、再ビルド、デプロイ",
  "services.unlinkChoiceDeploy": "リンク解除してデプロイ",
  "services.unlinkChoiceRebuild": "リンク解除して再ビルド",
  "services.unlinkChoiceRebuildApply":
    "リンク解除、再ビルドして次回の実行で適用",
  "services.unlinkChoiceApply": "リンク解除して次回の実行で適用",
  "services.unlinkChoiceOnly": "リンク解除のみ",
  "services.envGroupDelete": "削除",
  "services.envGroupDeleteConfirmTitle": "{name} を削除しますか？",
  "services.envGroupDeleteConfirmBody":
    "グループは、リンクされているすべてのサービスから外されます。この操作は元に戻せません。",
  "services.envGroupCreateSuccess": "{name} を作成しました",
  "services.envGroupCreateError": "{name} を作成できませんでした",
  "services.envGroupDeleteSuccess": "グループを削除しました",
  "services.envGroupDeleteError": "グループを削除できませんでした",
  "services.envGroupLinkSuccess": "グループをリンクしました",
  "services.envGroupLinkError": "グループをリンクできませんでした",
  "services.envGroupUnlinkSuccess": "グループのリンクを解除しました",
  "services.envGroupUnlinkError": "グループのリンクを解除できませんでした",
  "services.navSettings": "設定",
  "services.settingsNavigation": "設定セクション",
  "services.settingsDescription":
    "このサービスの名前、インスタンスサイズ、その他の設定を構成します。",
  "services.generalTitle": "一般",
  "services.dataCenterHint":
    "サービスが実行される場所です。bex のすべてのリソースは、作成時のリージョンにかかわらず、このデータセンターで実行されます。",
  "services.editRowSave": "変更を保存",
  "services.editRowCancel": "キャンセル",
  "services.editRowOptional": "任意",
  "services.displayNameLabel": "サービス名",
  "services.displayNameHint":
    "サービス ID は {id} のままで、URL やインフラは変わりません。",
  "services.displayNameEdit": "サービス名を編集",
  "services.displayNameSuccess": "サービス名を「{name}」に変更しました。",
  "services.displayNameCleared": "カスタムのサービス名をクリアしました。",
  "services.displayNameRefreshFailed":
    "名前を「{name}」に変更しましたが、このページを更新できませんでした。もう一度試すか、再読み込みして保存された名前を確認してください。",
  "services.displayNameUnpublished":
    "新しい名前は保存されましたが、このページにはまだ表示できません。再度編集する前に、通知の「再試行」を使うか、再読み込みしてください。",
  "services.displayNameError":
    "サービス名を変更できませんでした。もう一度お試しください。",
  "services.settingsInstanceType": "コンピュートプラン",
  "services.settingsNoInstanceType": "コンピュートプランが設定されていません",
  "services.settingsUpdate": "更新",
  "services.eventsTriggerPropertyMaxShutdownDelay": "最大シャットダウン遅延",
  "services.settingsHealthChecksTitle": "ヘルスチェック",
  "services.settingsHealthChecksDescription":
    "サービスを監視するために bex が定期的にポーリングする HTTP パスを設定します。",
  "services.settingsHealthCheckPath": "ヘルスチェックパス",
  "services.settingsHealthCheckPathHint":
    "サービスが正常かどうかを判断するために bex がポーリングする HTTP パスです。5 秒以内に 2xx または 3xx を返す必要があり、60 秒間連続して失敗するとインスタンスが再起動されるため、負荷の小さいルートを指定してください。空欄にすると、プロセスがポートで待ち受けているかどうかだけを確認します。2xx を返す負荷の小さいルートがない場合は、こちらが適切です。",
  "services.settingsHealthCheckPathPlaceholder": "空欄: ポートのみ確認",
  "services.settingsHealthCheckPathEdit": "ヘルスチェックパスを編集",
  "services.healthCheckPathSuccess":
    "ヘルスチェックパスを更新しました。新しいデプロイが開始されました。",
  "services.healthCheckPathError": "ヘルスチェックパスを更新できませんでした。",
  "services.eventsTriggerPropertyPort": "ポート",
  "services.settingsNotificationsTitle": "通知",
  "services.settingsNotificationsDescription":
    "このサービスについて受け取るデプロイ通知を選択します。",
  "services.notificationsLabel": "サービスの通知",
  "services.notificationsHint":
    "このサービスについて受け取る通知を設定します。この設定はワークスペースの既定の設定より優先されます。",
  "services.notificationsLabelCron": "Cron Job の通知",
  "services.notificationsHintCron":
    "この Cron Job について受け取る通知を設定します。この設定はワークスペースの既定の設定より優先されます。",
  "services.notificationsEdit": "サービスの通知を編集",
  "services.notificationsEditCron": "Cron Job の通知を編集",
  "services.notificationsOptionDefault":
    "ワークスペースの既定値を使用（{level}）",
  "services.notificationsOptionDefaultUnknown": "ワークスペースの既定値を使用",
  "services.notificationsOptionAll": "すべての通知",
  "services.notificationsOptionFailure": "失敗の通知のみ",
  "services.notificationsOptionNone": "なし",
  "services.notificationsSuccess": "サービスの通知設定を更新しました。",
  "services.notificationsError": "サービスの通知設定を更新できませんでした。",
  "services.notifyOnFailLabel": "デプロイ失敗の通知",
  "services.notifyOnFailHint":
    "デフォルトでは各メンバー自身の通知設定に従います。このサービスだけ、強制的にオンまたはオフにすることもできます。",
  "services.notifyOnFailOptionDefault": "メンバーの設定を使用",
  "services.notifyOnFailOptionNotify": "常に通知",
  "services.notifyOnFailOptionIgnore": "通知しない",
  "services.notifyOnFailSuccess": "通知設定を更新しました。",
  "services.notifyOnFailError": "通知設定を更新できませんでした。",
  "services.planPickerTitle": "コンピュートプラン",
  "services.computeTitle": "コンピュート",
  "services.computeStaticSiteNoPlan":
    "Static Site はコンピュートインスタンスを実行しないため、コンピュートプランはありません。",
  "services.computePlanEdit": "編集",
  "services.planPickerFreeGroup": "Free",
  "services.planPickerFreeSmtp":
    "Free サービスは、SMTP ポート 25、465、587 でメールを送信できません。",
  "services.planPickerFreeLimits":
    "Free インスタンスは一定時間アクティブでないとスリープします。SSH アクセス、スケーリング、ワンオフジョブ、永続ディスクには対応していません。",
  "services.freeSpinDownNotice":
    "Free インスタンスは非アクティブ時にスリープするため、リクエストが 50 秒以上遅れることがあります。",
  "services.freeSpinDownUpgrade": "今すぐアップグレード",
  "services.freeUsageNotice": "{usage}を確認するか、{limits}をご覧ください。",
  "services.freeUsageNoticeLink": "残りの無料利用枠",
  "services.freeUsageNoticeLimitsLink": "無料サービスの制限",
  "services.planPickerPaidSmtp":
    "有料サービスは、STARTTLS を使用してポート 587 または 2525 でメールを送信できます。ポート 25 と 465 は、どのプランでも利用できません。",
  "services.planPickerLegacyFreeWorker":
    "このバックグラウンドワーカーは Free プランですが、バックグラウンドワーカーは Free を利用できなくなりました。引き続き稼働します。有料のコンピュートプランを選択すると Free から移行し、元には戻せません。",
  "services.planPickerUntieredWorker":
    "このバックグラウンドワーカーにはコンピュートプランがなく、バックグラウンドワーカーは Free を利用できなくなりました。引き続き稼働します。有料のコンピュートプランを選択して設定してください。",
  "services.planPickerLegacyFreePrivateService":
    "このプライベートサービスは Free プランですが、プライベートサービスは Free を利用できなくなりました。引き続き稼働します。有料のコンピュートプランを選択すると Free から移行し、元には戻せません。",
  "services.planPickerUntieredPrivateService":
    "このプライベートサービスにはコンピュートプランがなく、プライベートサービスは Free を利用できなくなりました。引き続き稼働します。有料のコンピュートプランを選択して設定してください。",
  "services.planPickerLegacyFreeCronJob":
    "この Cron Job は Free プランですが、Cron Job は Free を利用できなくなりました。引き続き稼働します。有料のコンピュートプランを選択すると Free から移行し、元には戻せません。",
  "services.planPickerUntieredCronJob":
    "この Cron Job にはコンピュートプランがなく、Cron Job は Free を利用できなくなりました。引き続き稼働します。有料のコンピュートプランを選択して設定してください。",
  "services.planPickerPaidGroup": "有料",
  "services.planCurrent": "現在",
  "services.planPickerCancel": "キャンセル",
  "services.planPickerSave": "保存",
  "services.reviewComputeLead": "コンピュートの選択内容を確認してください。",
  "services.reviewAdditionalInstances": "追加インスタンス",
  "services.reviewInstanceCount_other": "{count} 個のインスタンス",
  "services.reviewUpdateCompute": "コンピュートを更新",
  "services.reviewPreDeployDisabled":
    "Free コンピュートプランに変更すると、サービスのプレデプロイコマンドは無効になります（有料のコンピュートプランでのみ利用できます）。",
  "services.instanceTypePausedReason":
    "「{name}」は一時的に利用できません。{largest} またはそれより小さいコンピュートプランを選択してください。",
  "services.createFieldPlanCronHint":
    "Cron Job は、実行中は秒単位で課金されます。Cron Job 1 件あたりの最低料金は月額 ${minimum} です。",
  "services.planPickerSuccess": "コンピュートプランを {name} に更新しました",
  "services.planPickerError":
    "コンピュートプランを更新できませんでした。もう一度お試しください。",
  "services.planPickerErrorTitle": "コンピュートプランを読み込めませんでした",
  "services.planPickerErrorBody":
    "bex-api へのリクエストが失敗しました。接続を確認して、もう一度お試しください。",
  "services.domainsTitle": "カスタムドメイン",
  "services.domainsDescription":
    "お持ちのカスタムドメインをこのサービスに向けます。",
  "services.domainColName": "名前",
  "services.domainColVerified": "検証ステータス",
  "services.domainColCertificate": "証明書ステータス",
  "services.domainColActions": "操作",
  "services.domainVerified": "検証済み",
  "services.domainWaitingForDns": "DNS を待機中",
  "services.domainVerificationError": "検証エラー",
  "services.domainWaitingForVerification": "検証を待機中",
  "services.domainCertPending": "証明書を発行中",
  "services.domainCertIssued": "証明書発行済み",
  "services.domainCertError": "証明書エラー",
  "services.domainVerify": "検証",
  "services.domainRetryVerification": "検証を再試行",
  "services.domainVerifying": "検証中...",
  "services.domainVerifyAria": "{action} ({domain})",
  "services.domainViewDnsDetails": "DNS の詳細を表示",
  "services.domainRemove": "ドメインを削除",
  "services.domainDnsRecordsTitle": "カスタムドメインの DNS レコード",
  "services.domainDnsVerifyTitle": "カスタムドメインを追加",
  "services.domainDnsVerifyDescription":
    "サービスの新しいドメインを検証します。",
  "services.domainClose": "閉じる",
  "services.domainNotVerifiedNotice": "{name} を検証できませんでした",
  "services.domainCheckRecords":
    "DNS レコードが正しいことを確認し、{aaaa}と{caa}に関する特別な手順に従ってください。",
  "services.domainAaaaRecords": "AAAA レコード",
  "services.domainCaaRecords": "CAA レコード",
  "services.domainPropagationSupport":
    "DNS の変更が{propagate}まで 24 時間以上かかることがあります。問題が解決しない場合は{support}ください。",
  "services.domainPropagateLink": "反映される",
  "services.domainPropagation":
    "DNS の変更が反映されるまで 24 時間以上かかることがあります。",
  "services.domainReturnAnyTime":
    "検証を完了するために、いつでもこのページに戻ることができます。",
  "services.domainVerifiedNotice": "{name} を検証しました",
  "services.domainCertFailedNotice": "{name} の証明書を発行できませんでした",
  "services.domainCertIssuingNotice": "{name} の証明書を発行しています",
  "services.domainCertIssuedNotice": "{name} の証明書を発行しました",
  "services.domainReadDocs": "ドキュメントを読む",
  "services.domainRemoveTitle": "カスタムドメインを削除",
  "services.domainRemoveVerifyingSupport":
    "検証に想定以上の時間がかかっている場合は、このドメインを削除する前に{support}ください。",
  "services.domainRemoveVerifyingDelay":
    "DNS レコードの検証には 24 時間以上かかることがあります。ドメインを削除して再度追加すると、この処理が遅れる可能性があります。",
  "services.domainRemoveIssuingSupport":
    "TLS 証明書の発行に想定以上の時間がかかっている場合は、このドメインを削除する前に{support}ください。",
  "services.domainRemoveIssuingDelay":
    "証明書の発行には 1 時間以上かかることがあります。ドメインを削除して再度追加すると、この処理が遅れる可能性があります。",
  "services.domainRemoveConfirmNamed":
    "ドメイン {name} を削除してもよろしいですか？",
  "services.domainRemoveStopsServing":
    "bex は {name} へのすべてのリクエストの処理を停止します。",
  "services.domainRemoveConfirm": "このドメインを削除してもよろしいですか？",
  "services.domainRemovePartner":
    "このドメインにリダイレクトしている {sibling} も一緒に削除されます。",
  "services.domainRemoveDnsAdvice":
    "セキュリティ上の理由から、このドメインの bex を指している DNS レコードもすべて削除することをおすすめします。",
  "services.domainRemoveSudoPrompt":
    "確認のため、下に {phrase} と入力してください。",
  "services.domainCertRefreshRequested":
    "{name} の証明書の更新をリクエストしました",
  "services.domainCertRefreshError":
    "{name} の証明書を更新できませんでした。もう一度お試しください。",
  "services.domainsLoadError":
    "申し訳ありません。このサービスのカスタムドメインを読み込めませんでした。ページを再読み込みしてもう一度お試しください。",
  "services.domainActionsMenu": "{domain} の操作",
  "services.domainCancel": "キャンセル",
  "services.domainAdd": "カスタムドメインを追加",
  "services.domainPlaceholder": "www.example.com",
  "services.domainInvalid": "有効なドメイン名を入力してください",
  "services.domainAddButton": "ドメインを追加",
  "services.domainStepChooseName": "ドメイン名を選択",
  "services.domainStepAddDns": "DNS レコードを追加",
  "services.domainSetupProgress": "ドメイン設定の進捗",
  "services.domainStepCompleted": "完了",
  "services.domainNameLabel": "ドメイン名",
  "services.domainRequired": "必須",
  "services.domainRedirectPreview": "bex は {from} を {to} に{redirect}します",
  "services.domainRedirectLink": "リダイレクト",
  "services.domainPairRecords":
    "ルートドメインと {www} サブドメインを検証するには、次の 2 つの DNS レコードを追加する必要があります。",
  "services.domainPairRecordsVerified":
    "次の 2 つの DNS レコードで、ルートドメインと {www} サブドメインを検証しました。",
  "services.domainSearch": "ドメインを検索",
  "services.domainSearchClear": "検索をクリア",
  "services.domainNoMatch": "検索に一致するドメインはありません。",
  "services.domainResetSearch": "検索をリセット",
  "services.domainAddPairSuccess": "{name} と {sibling} を追加しました",
  "services.domainAddSuccess": "{name} を追加しました",
  "services.domainAddError": "{name} を追加できませんでした",
  "services.domainAddConflict": "{name} は別のサービスですでに使用されています",
  "services.domainAddConflictHolder":
    "このドメインはすでに {service} で使用されています。そのサービスから削除して、もう一度お試しください。",
  "services.domainAddReserved":
    "{name} はプラットフォームの予約済みホスト名です",
  "services.domainAddOwnPlatformHost":
    "{name} はすでにこのサービスのプラットフォームサブドメインのため、カスタムドメインとして追加できません",
  "services.domainAddPaymentRequired":
    "{name} を追加すると、プランに含まれるカスタムドメインの数を超えます。追加するには支払い方法を登録してください。",
  "services.domainLimitBanner":
    "ワークスペースのプランに含まれる{customDomains}を {used} 使用しています。",
  "services.domainLimitBannerExtra":
    "ワークスペースのプランに含まれる{customDomains}を {used} 使用しており、さらに {extra} 件あります。",
  "services.domainLimitBannerExtraPriced":
    "ワークスペースのプランに含まれる{customDomains}を {used} 使用しており、さらに {extra} 件をそれぞれ月額 {price} で利用しています。",
  "services.domainLimitDocsLink": "カスタムドメイン",
  "services.domainLimitHelp": "カスタムドメインの使用状況について",
  "services.domainLimitWorkspace": "このワークスペース",
  "services.domainLimitServicesHeading":
    "次のサービスにカスタムドメインがあります:",
  "services.domainLimitServiceCount_other": "({count} 件のドメイン)",
  "services.domainLimitMoreServices": "ほか複数のサービス",
  "services.domainLimitPrice": "追加のカスタムドメインは月額 {price} です。",
  "services.domainLimitUpgrade":
    "含まれるドメインを増やすには、ワークスペースのプランをアップグレードしてください。",
  "services.domainAdditionalChargesTitle": "追加料金",
  "services.domainAdditionalCharges":
    "ワークスペースのプランに含まれるカスタムドメインを {used} 使用しています。このドメインを追加すると月額 {price} かかります。",
  "services.domainRefusedPayment":
    "カスタムドメインをさらに追加するには、ワークスペースに支払い方法が必要です。",
  "services.domainRefusedBilling":
    "現在、ワークスペースに追加のカスタムドメインを請求できません。",
  "services.domainRefusedPaymentAdmin":
    "カスタムドメインをさらに追加するには、まずワークスペースにカードを追加してください。",
  "services.domainRefusedPaymentMember":
    "カスタムドメインをさらに追加するには、ワークスペースの管理者に支払い方法の追加を依頼してください。",
  "services.domainRefusedPaymentCta": "カードを追加",
  "services.domainRefusedBillingAdmin":
    "現在、ワークスペースに追加のカスタムドメインを請求できません。請求設定を確認するか、問題が続く場合は{support}ください。",
  "services.domainRefusedBillingMember":
    "現在、ワークスペースに追加のカスタムドメインを請求できません。ワークスペースの管理者に請求設定の確認を依頼してください。",
  "services.domainRefusedBillingCta": "請求を表示",
  "services.domainDeletePairSuccess": "{name} と {sibling} を削除しました",
  "services.domainDeleteSuccess": "{name} を削除しました",
  "services.domainDeleteError": "{name} を削除できませんでした",
  "services.domainPropagateNote":
    "DNS と TLS 証明書はバックグラウンドで反映されます。",
  "services.domainDnsSubdomainGuidance":
    "DNS プロバイダーの {zone} ゾーンに、このレコードを作成してください。ホストはそのゾーンからの相対指定です。名前解決できるようになると、検証と TLS 証明書の発行は自動的に行われます。",
  "services.domainDnsWildcardChallenge":
    "ワイルドカードドメインには、このレコードも必要です。bex がドメインの TLS 証明書を発行・更新できるようになります。",
  "services.domainDnsApexFallback":
    "ALIAS/ANAME や CNAME フラットニングが使えない場合は、代わりにこの A レコードを @ に作成してください。ルートドメインを bex のロードバランサー IP に向けます。",
  "services.domainDnsAaaaHint":
    "トラフィックと証明書の検証が bex に届くよう、ドメインに設定されている既存の AAAA（IPv6）レコードを削除してください。",
  "services.domainDnsCaaHint":
    "ドメインに CAA レコードがある場合は、bex の認証局である Let's Encrypt（letsencrypt.org）と Google Trust Services（pki.goog）のレコードを追加してください。ワイルドカードドメインには、それぞれの issuewild レコードも必要です。",
  "services.domainDnsApexGuidance":
    "Apex ドメインでは通常の CNAME は使えません。{zone} ゾーンに、この ALIAS/ANAME（または CNAME フラットニング）レコードを作成してください（@ はゾーンの apex を意味します）。名前解決できるようになると、検証と TLS は自動的に行われ、bex が www ↔ apex のリダイレクトも設定します。",
  "services.domainRecordType": "タイプ",
  "services.domainRecordHost": "ホスト",
  "services.domainRecordTarget": "ターゲット",
  "services.domainCopyHost": "{domain} の {type} ホストをコピー",
  "services.domainCopyTarget": "{domain} の {type} ターゲットをコピー",
  "services.domainDnsUnavailable":
    "DNS ターゲットはまだ利用できません。サービスが稼働してからもう一度確認してください。",
  "services.domainCopied": "クリップボードにコピーしました",
  "services.domainCopyError": "クリップボードにコピーできませんでした",
  "services.domainRedirectsTo": "{canonical} にリダイレクト",
  "services.domainVerifySuccess": "{name} を検証しました",
  "services.domainVerifyError":
    "{name} を検証できませんでした。もう一度お試しください。",
  "services.platformSubdomainTitle": "プラットフォームのサブドメイン",
  "services.platformSubdomainDescription":
    "有効にすると、すべてのカスタムドメインに加えて、サービスはプラットフォームのサブドメインでも引き続きアクセスできます。カスタムドメインのみで提供するには無効にします。",
  "services.platformSubdomainEnabled": "有効",
  "services.platformSubdomainDisabled": "無効",
  "services.platformSubdomainPending":
    "プラットフォーム URL は、サービスが稼働すると割り当てられます。",
  "services.platformSubdomainReachable":
    "サービスは {url} でアクセスできます。",
  "services.platformSubdomainNotReachable":
    "サービスは {url} でアクセスできません。",
  "services.platformSubdomainToggleLabel":
    "プラットフォームのサブドメインを切り替え",
  "services.platformSubdomainNeedsCustomDomain":
    "プラットフォームのサブドメインを削除する前に、カスタムドメインを追加してください。",
  "services.platformSubdomainDisableTitle":
    "プラットフォームのサブドメインを無効にする",
  "services.platformSubdomainEnableTitle":
    "プラットフォームのサブドメインを有効にする",
  "services.platformSubdomainDisableBody":
    "このサービスは {url} でパブリックインターネットから到達できなくなります。bex はすべてのカスタムドメインへのトラフィックを引き続き処理します。",
  "services.platformSubdomainEnableBody":
    "{url} でのサービスへのパブリックインターネットトラフィックを再開します。",
  "services.platformSubdomainSudoPrompt":
    "確認のため、下に {phrase} と入力してください。",
  "services.platformSubdomainItsSubdomain": "プラットフォームのサブドメイン",
  "services.subdomainPolicyEnabled":
    "{name} のプラットフォームサブドメインを有効にしました。",
  "services.subdomainPolicyDisabled":
    "{name} のプラットフォームサブドメインを無効にしました。",
  "services.subdomainPolicyEnableError":
    "プラットフォームサブドメインの有効化中にエラーが発生しました。もう一度お試しください。",
  "services.subdomainPolicyDisableError":
    "プラットフォームサブドメインの無効化中にエラーが発生しました。もう一度お試しください。",
  "services.maintenanceModeTitle": "メンテナンスモード",
  "services.maintenanceModeDescription":
    "サービスを一時停止せずに、メンテナンスページの背後でオフラインにします。Pod は稼働し続け、公開トラフィックだけがリダイレクトされます。",
  "services.maintenanceModeEnabled": "有効",
  "services.maintenanceModeDisabled": "無効",
  "services.maintenanceModeSwitchHint":
    "このサービスが配信するすべてのホストが、メンテナンスページで応答します。",
  "services.maintenanceModePaidOnly":
    "メンテナンスモードは有料インスタンスでのみ利用できます。",
  "services.paidOnlyBadge": "有料",
  "services.paidOnlyUpgrade": "アップグレード",
  "services.gatedFeature": "制限された機能",
  "services.maintenanceModePendingPaidPlan":
    "このサービスはまだ Free で稼働しています。デプロイして保存済みのコンピュートプランを適用してから、メンテナンスモードをオンにしてください。",
  "services.maintenanceModeApplyingPaidPlan":
    "このサービスはまだ Free で稼働しています。現在のデプロイが完了すると、メンテナンスモードをオンにできます。",
  "services.maintenanceModeToggleLabel": "メンテナンスモードを切り替え",
  "services.maintenanceModeUriLabel": "カスタムメンテナンスページの URL",
  "services.maintenanceModeUriPlaceholder":
    "https://status.example.com/maintenance （任意）",
  "services.maintenanceModeUriHint":
    "デフォルトのページの代わりに、取得して配信されます。空欄にすると bex のデフォルトのメンテナンスページを使用します。このサービス自身の URL は指定できません。",
  "services.maintenanceModeUriEdit": "メンテナンスページの URL を編集",
  "services.maintenanceModeEnableAction": "メンテナンスモードを有効にする",
  "services.confirmMaintenanceModeTitle":
    "メンテナンスモードを有効にしますか？",
  "services.confirmMaintenanceModeBody":
    "無効にするまで、{name} はすべての訪問者にメンテナンスページを表示します。サービスの Pod は稼働し続けます。",
  "services.maintenanceModeEnabledSuccess":
    "メンテナンスモードを有効にしました。",
  "services.maintenanceModeDisabledSuccess":
    "メンテナンスモードを無効にしました。",
  "services.maintenancePageSavedSuccess": "メンテナンスページを保存しました。",
  "services.maintenancePageClearedSuccess":
    "デフォルトのメンテナンスページに戻しました。",
  "services.maintenanceModeError":
    "メンテナンスモードを更新できませんでした。もう一度お試しください。",
  "services.edgeCachingTitle": "エッジキャッシュ",
  "services.edgeCachingDescription":
    "静的コンテンツをエッジから配信して、パフォーマンスを向上させ、サービスの負荷を軽減します。",
  "services.edgeCachingFileTypesLabel": "キャッシュ可能なファイルタイプ",
  "services.edgeCachingFileTypesHelp":
    "bex がサービスのためにキャッシュできるファイルタイプを指定します。{header} ヘッダーでこの動作を細かく調整できます。",
  "services.edgeCachingFileTypesEdit": "キャッシュ可能なファイルタイプを編集",
  "services.edgeCachingOptionNone": "なし",
  "services.edgeCachingOptionNoneDesc":
    "エッジキャッシュを無効にし、すべてのコンテンツをサービスから直接配信します。",
  "services.edgeCachingOptionStatic": "一般的な静的ファイル",
  "services.edgeCachingOptionStaticDesc":
    "画像や PDF など、通常は静的なファイルタイプのみをキャッシュします。JS と CSS は含みますが、HTML と JSON は含みません。",
  "services.edgeCachingOptionAll": "すべてのファイル（上級者向け）",
  "services.edgeCachingOptionAllDesc":
    "Cache-Control ヘッダーまたは Set-Cookie ヘッダーで妨げられない限り、このサービスのすべてのレスポンスをキャッシュします。",
  "services.edgeCachingPaidOnly":
    "エッジキャッシュは有料インスタンスでのみ利用できます。",
  "services.edgeCachingLastPurged": "最終消去",
  "services.edgeCachingLastPurgedHelp":
    "キャッシュを消去すると、キャッシュされたファイルが即座に無効になり、最新のコンテンツが表示されます。ホットフィックスの後やコンテンツが古いときに最適です。",
  "services.edgeCachingLastPurgedNever": "なし",
  "services.edgeCachingLastPurgedBy": "{time}（{member}）",
  "services.edgeCachingSaveError":
    "キャッシュプロファイルを保存できませんでした。もう一度お試しください。",
  "services.edgeCachingPurgeAction": "キャッシュを消去",
  "services.edgeCachingPurgeConfirmTitle": "エッジキャッシュを消去しますか？",
  "services.edgeCachingPurgeConfirmBody":
    "この操作により、エッジからキャッシュされたすべてのファイルが削除され、ユーザーは最新のコンテンツを受け取ります。この操作は元に戻せません。",
  "services.edgeCachingPurgeConfirmAction": "確認して消去",
  "services.edgeCachingPurgeError":
    "キャッシュを消去できませんでした。もう一度お試しください。",
  "services.edgeCachingEnableConfirmTitle":
    "エッジキャッシュを有効にしますか？",
  "services.edgeCachingEnableConfirmHeaders":
    "静的アセットは、アプリの Cache-Control ヘッダーに基づいてエッジでキャッシュされます。",
  "services.edgeCachingEnableConfirmRedeploy":
    "キャッシュは再デプロイ時に自動的に消去されます。",
  "services.edgeCachingEnableConfirmNoteTitle": "ログとメトリクスに関する注意",
  "services.edgeCachingEnableConfirmNoteLead":
    "キャッシュされたレスポンスはアプリケーションサーバーに届きません。これらのリクエストは：",
  "services.edgeCachingEnableConfirmNoteAbsent":
    "サービスログやリクエストメトリクスに表示されません",
  "services.edgeCachingEnableConfirmNoteLogged":
    "キャッシュミスの場合、または明示的にキャッシュをバイパスする場合（例：Cache-Control: no-store）にのみ記録されます",
  "services.edgeCachingEnableConfirmNoteLower":
    "ログやダッシュボードのリクエスト数が少なく見えることがあります",
  "services.edgeCachingEnableConfirmAction": "確認",
  "services.edgeCachingPendingActivate":
    "次回のデプロイで有料コンピュートプランが適用された後に有効になります。",
  "services.edgeCachingApplyingActivate":
    "現在のデプロイが完了し、有料コンピュートプランが適用されると有効になります。",
  "services.edgeCachingPendingStop":
    "次回のデプロイで Free プランが適用されるまで、エッジキャッシュは有効なままです。",
  "services.edgeCachingApplyingStop":
    "現在のデプロイが完了して Free プランが適用されるまで、エッジキャッシュは有効なままです。",
  "services.runtimeLabel": "ランタイム",
  "services.runtimePlaceholder": "ランタイムを選択",
  "services.maintenanceModeBannerTitle": "メンテナンスモードがオンです",
  "services.maintenanceModeBannerBody":
    "訪問者には、このサービスの代わりにメンテナンスページが表示されます。Pod は稼働し続けています。通常の配信に戻すには、設定でメンテナンスモードを無効にしてください。",
  "services.autoDeployDisabledTitle":
    "意図しないデプロイを防ぐため、Auto-Deploy は無効になっています。",
  "services.autoDeployDisabledRollback":
    "このサービスは以前のデプロイにロールバックされました。",
  "services.autoDeployDisabledManualDeploy":
    "このサービスは特定のコミットでデプロイされました。",
  "services.autoDeployDisabledSettings": "Auto-Deploy の設定",
  "services.deployTitle": "デプロイ",
  "services.deployDescription": "この Cron Job の実行方法です。",
  "services.deploySuccess": "Cron Job の設定を保存しました。",
  "services.cronScheduleSaved": "次回の実行は新しいスケジュールに従います。",
  "services.cronCommandSaved":
    "新しいコマンドを適用するデプロイが実行中です。それ以降の実行で使用されます。",
  "services.deployError":
    "Cron Job の設定を保存できませんでした。もう一度お試しください。",
  "services.deployRefreshFailed":
    "Cron Job の設定を保存しましたが、このページを更新できませんでした。もう一度試すか、再読み込みして保存された設定を確認してください。",
  "services.deployRefreshPending":
    "設定を保存しました。さらに編集するには、最新の状態の読み込みをお待ちください。",
  "services.deployScheduleLabel": "スケジュール",
  "services.cronScheduleHelp": "{link}で指定するコマンドのスケジュール。",
  "services.cronScheduleHelpLink": "cron 式",
  "services.deploySchedulePlaceholder": "*/5 * * * *",
  "services.deployScheduleEdit": "スケジュールを編集",
  "services.deployCommandEdit": "コマンドを編集",
  "services.cronScheduleNeverFires":
    "このスケジュールは実行されません。日と月に一致する日付がありません（例: 31 2 は 2 月 31 日）。",
  "services.deployScheduleError":
    "有効な 5 フィールドの cron 式を入力してください。例: 0 * * * *",
  "services.deployScheduleRequired": "スケジュールは必須です。",
  "services.deployCommandLabel": "コマンド",
  "services.deployCommandPlaceholder": "例: python script.py",
  "services.deployCommandHint":
    "任意：Dockerfile の CMD および ENTRYPOINT 命令を別のコマンドで上書きしてサービスを起動します。",
  "services.deployCommandNativeHint": "定期的に実行するコマンド。",
  "services.deployCommandRequired": "コマンドは必須です。",
  "services.buildTitle": "ビルド",
  "services.buildDescription":
    "bex がリポジトリからサービスをビルドする方法を設定します。",
  "services.deploySectionTitle": "デプロイ",
  "services.deploySectionDescription":
    "bex がサービスをデプロイして実行する方法を設定します。",
  "services.buildDeploySourceLabel": "ソース",
  "services.buildDeploySourceHint":
    "このサービスのビルド元の Git リポジトリです。連携済みのリポジトリから選択するか、リポジトリの URL を貼り付けてください。",
  "services.buildDeploySourcePlaceholder": "https://github.com/owner/repo",
  "services.buildDeploySourceEdit": "ソースを編集",
  "services.buildDeploySourceConfirmTitle":
    "ソースを {value} に切り替えますか？",
  "services.buildDeployBranchLabel": "ブランチ",
  "services.buildDeployBranchHint": "ビルドしてデプロイする Git ブランチです。",
  "services.buildDeployBranchEmpty": "main",
  "services.buildDeployBranchPlaceholder": "main",
  "services.buildDeployBranchEdit": "ブランチを編集",
  "services.buildDeployBranchConfirmTitle":
    "ブランチを「{value}」に変更しますか？",
  "services.buildDeployRootDirLabel": "ルートディレクトリ",
  "services.buildDeployRootDirOptional": "任意",
  "services.buildDeployRootDirHint":
    "設定すると、リポジトリのルートではなくこのディレクトリからコマンドを実行します。その外側のコードの変更では、ビルドフィルターの含めるパスに一致しない限り自動デプロイは開始されません。モノレポで最もよく使われます。",
  "services.buildDeployRootDirPlaceholder": "例: backend",
  "services.buildDeployEdit": "ルートディレクトリを編集",
  "services.buildDeployCancel": "キャンセル",
  "services.verifyRootDirTitle": "設定の確認",
  "services.verifyRootDirDescription":
    "以下の設定はルートディレクトリを基準に適用されます。必要に応じて確認・更新してください。",
  "services.verifyRootDirSubmit": "フィールドを更新",
  "services.buildDeploySuccess": "ルートディレクトリを更新しました。",
  "services.buildDeployError":
    "ルートディレクトリを更新できませんでした。もう一度お試しください。",
  "services.sourceUpdateSuccess": "ソースを更新しました。",
  "services.sourceUpdateDeploying":
    "ソースを更新しました。新しいデプロイを開始します。",
  "services.sourceUpdateError":
    "ソースを更新できませんでした。もう一度お試しください。",
  "services.sourceImageTitle": "イメージ",
  "services.sourceBuildDescription": "{type} のビルドソース",
  "services.sourceCredentialLabel": "認証情報",
  "services.sourceNoCredentials": "認証情報なし",
  "services.sourceImageDescription": "{type} のイメージソース",
  "services.sourceDialogDescription":
    "Git リポジトリ、既存のビルドソース、または Docker イメージを選択してください。送信すると新しいデプロイが開始されます。",
  "services.sourceDialogDescriptionStatic":
    "この Static Site の元となる Git リポジトリを選択してください。送信すると新しいデプロイが開始されます。",
  "services.sourceMissing": "未設定",
  "services.sourceRepoAccessLostTitle":
    "bex の GitHub アプリはこのリポジトリを読み取れません",
  "services.sourceRepoAccessLostBody":
    "プッシュでこのサービスはデプロイされなくなりました。リポジトリが別の GitHub アカウントに移動した場合は、そのアカウントに GitHub アプリをインストールしてください。そうでない場合は、アプリにリポジトリへのアクセスを再度許可してください。",
  "services.sourceEdit": "編集",
  "services.sourceDialogTitle": "ソースを更新",
  "services.sourcePickerLabel": "ソースを選択",
  "services.sourceBranchHint":
    "ブランチを選択するか、一覧にないブランチを入力してください。",
  "services.sourceBranchEmpty":
    "一致するブランチがありません。ブランチ名を入力してください。",
  "services.sourceTabBuildSource": "ビルドソース",
  "services.sourceBuildSourceLabel": "ビルドソース",
  "services.sourceBuildSourceBuildsFrom": "ビルド元",
  "services.sourceBuildSourceEmpty":
    "このワークスペースにはまだビルドソースがありません。API または MCP で作成してから、ここでサービスをリンクしてください。",
  "services.sourceBuildSourceLoadError":
    "このワークスペースのビルドソースを読み込めませんでした。ダイアログを閉じて、もう一度お試しください。",
  "services.sourceBuildSourcePlaceholder": "ビルドソースを選択",
  "services.sourceBuildSourceStartHint":
    "このビルドソースはネイティブランタイムを使用するため、サービスには独自の開始コマンドが必要です。",
  "services.sourceBuildCommandOptionalHint":
    "任意です。空のままにするとリポジトリのファイルがそのまま公開されます。",
  "services.sourcePublishDirectoryRequired":
    "公開ディレクトリを入力してください。",
  "services.sourceDeploy": "デプロイ",
  "services.sourceDeploying": "デプロイ中",
  "services.sourceConnect": "接続",
  "services.sourceConnecting": "接続中",
  "services.startCommandLabel": "開始コマンド",
  "services.dockerCommandLabel": "Docker コマンド",
  "services.startCommandHint":
    "ビルドが成功した後にこのサービスを開始するコマンドです。",
  "services.startCommandConfirmEmpty": "デフォルトのコマンド",
  "services.startCommandPlaceholder": "例: npm start",
  "services.startCommandEdit": "開始コマンドを編集",
  "services.dockerCommandEdit": "Docker コマンドを編集",
  "services.dockerCommandPlaceholder": "例: bin/server",
  "services.startCommandConfirmTitle":
    "開始コマンドを {value} に変更しますか？",
  "services.dockerCommandConfirmTitle":
    "Docker コマンドを {value} に変更しますか？",
  "services.startCommandConfirmBody":
    "サービスは新しいコマンドで再デプロイされます。処理中のリクエストは、古いインスタンスが置き換えられる前に完了します。",
  "services.startCommandConfirmBodyNeverLive":
    "サービスは新しいコマンドでデプロイされます。まだ何も配信されておらず、デプロイが成功すると公開されます。",
  "services.startCommandSuccess": "開始コマンドを更新しました。",
  "services.startCommandError":
    "開始コマンドを更新できませんでした。もう一度お試しください。",
  "services.dockerCommandSuccess": "Docker コマンドを更新しました。",
  "services.dockerCommandError":
    "Docker コマンドを更新できませんでした。もう一度お試しください。",
  "services.buildCommandLabel": "ビルドコマンド",
  "services.buildCommandHint":
    "bex は各デプロイの前にこのコマンドを実行してアプリをビルドします。",
  "services.buildCommandHintStatic":
    "bex は各デプロイの前にこのコマンドを実行してアプリをビルドします。空欄にすると、ビルドコマンドをスキップします。",
  "services.buildCommandConfirmRemoveTitle": "ビルドコマンドを削除しますか？",
  "services.buildCommandBlank": "空欄にはできません",
  "services.buildCommandPlaceholder": "npm run build",
  "services.buildCommandEdit": "ビルドコマンドを編集",
  "services.buildCommandConfirmTitle":
    "ビルドコマンドを {value} に変更しますか？",
  "services.buildCommandConfirmBody":
    "サービスは新しいビルドコマンドで再デプロイされます。既存のリクエストは、古いインスタンスが置き換えられる前に処理を完了します。",
  "services.buildCommandConfirmBodyNeverLive":
    "サービスは新しいビルドコマンドでビルドされ、デプロイされます。まだ何も配信されておらず、デプロイが成功すると公開されます。",
  "services.buildCommandConfirmBodyStatic":
    "新しいビルドコマンドで再ビルドを開始します。新しいビルドが正常に公開されるまで、サイトは現在公開中のバージョンを配信し続けます。",
  "services.buildCommandConfirmBodyCron":
    "新しいビルドコマンドで再ビルドを開始します。新しいビルドが成功すると、以降のスケジュール実行でそのビルドが使用されます。",
  "services.staticBuildConfirmBodyNeverLive":
    "この変更でビルドを開始します。サイトはまだ公開されていません。このビルドが成功すると公開されます。",
  "services.buildCommandSuccess": "ビルドコマンドを更新しました。",
  "services.buildCommandError":
    "ビルドコマンドを更新できませんでした。もう一度お試しください。",
  "services.dockerfilePathLabel": "Dockerfile のパス",
  "services.dockerfilePathHint":
    "ルートディレクトリからの相対パスで Dockerfile を指定します。空欄にすると Dockerfile を使用します。",
  "services.dockerfilePathConfirmEmpty": "デフォルトの Dockerfile",
  "services.dockerfilePathPlaceholder": "例: docker/Dockerfile.prod",
  "services.dockerfilePathEdit": "Dockerfile のパスを編集",
  "services.dockerfilePathConfirmTitle":
    "Dockerfile のパスを {value} に変更しますか？",
  "services.dockerfilePathConfirmBody":
    "サービスは選択した Dockerfile から再ビルドされ、生成されたイメージがデプロイされます。",
  "services.dockerfilePathSuccess": "Dockerfile のパスを更新しました。",
  "services.dockerfilePathError":
    "Dockerfile のパスを更新できませんでした。もう一度お試しください。",
  "services.dockerContextLabel": "Docker ビルドコンテキストのディレクトリ",
  "services.dockerContextHint":
    "ルートディレクトリからの相対パスでビルドコンテキストを指定します。空欄にするとルートディレクトリになります。",
  "services.dockerContextConfirmEmpty": "ルートディレクトリ",
  "services.dockerContextPlaceholder": "例: .",
  "services.dockerContextEdit": "Docker ビルドコンテキストのディレクトリを編集",
  "services.dockerContextConfirmTitle":
    "Docker ビルドコンテキストのディレクトリを {value} に変更しますか？",
  "services.dockerContextConfirmBody":
    "サービスは新しいビルドコンテキストで再ビルドされ、生成されたイメージがデプロイされます。",
  "services.dockerContextSuccess":
    "Docker ビルドコンテキストのディレクトリを更新しました。",
  "services.dockerContextError":
    "Docker ビルドコンテキストのディレクトリを更新できませんでした。もう一度お試しください。",
  "services.buildFilterLabel": "ビルドフィルター",
  "services.buildFilterHint":
    "git push で一致するファイルが変更されたときだけデプロイを開始します。パスは、ルートディレクトリを設定していてもリポジトリのルートからの相対 glob パターンです（例: src/**, **/*.md）。",
  "services.buildFilterIncludedTitle": "含めるパス",
  "services.buildFilterIncludedHint":
    "変更されたファイルがいずれかに一致する場合のみ、push でデプロイされます。ルートディレクトリの外側のファイルも同様です。空の場合は、ルートディレクトリ内のすべてのパスが対象です。",
  "services.buildFilterIncludedPlaceholder": "例: src/**",
  "services.buildFilterAddIncluded": "含めるパスを追加",
  "services.buildFilterRemoveIncluded": "含めるパスを削除",
  "services.buildFilterIgnoredTitle": "無視するパス",
  "services.buildFilterIgnoredHint":
    "いずれかに一致する変更ファイルは、含めるパスにも一致していても、デプロイを開始しません。",
  "services.buildFilterIgnoredPlaceholder": "例: docs/**",
  "services.buildFilterAddIgnored": "無視するパスを追加",
  "services.buildFilterRemoveIgnored": "無視するパスを削除",
  "services.buildPathTooLong": "512 バイト以内で入力してください",
  "services.buildPathControlChar": "制御文字やタブは使用できません",
  "services.buildPathBackslash":
    "パスの区切りには \\ ではなく / を使用してください",
  "services.buildPathAbsolute":
    "リポジトリからの相対パスにしてください。/ で始めることはできません",
  "services.buildPathDotDot":
    "リポジトリの外に出ることはできません。.. セグメントは使用できません",
  "services.buildPathEmptySegment":
    "空のセグメントは使用できません。// や末尾の / は指定できません",
  "services.buildFilterUnclosedClass": "[ が ] で閉じられていません",
  "services.healthCheckPathSlash":
    "/ で始めるか、ポートのみの確認にする場合は空にしてください",
  "services.buildFilterSave": "ビルドフィルターを保存",
  "services.buildFilterSuccess": "ビルドフィルターを更新しました。",
  "services.buildFilterError":
    "ビルドフィルターを更新できませんでした。もう一度お試しください。",
  "services.preDeployLabel": "プレデプロイコマンド",
  "services.preDeployHint":
    "トラフィックを受け付ける前に、新しいイメージに対して一度だけ実行されます（例: データベースのマイグレーション）。ゼロ以外の終了コードでデプロイは失敗し、以前のバージョンが公開されたままになります。",
  "services.preDeployPaidOnly":
    "プレデプロイコマンドは有料インスタンスでのみ利用できます。",
  "services.preDeployPlaceholder": "例: npm run migrate",
  "services.preDeployEdit": "プレデプロイコマンドを編集",
  "services.healthCheckPathConfirmTitle":
    "ヘルスチェックパスを {value} に変更しますか？",
  "services.healthCheckPathConfirmEmpty": "TCP チェック",
  "services.preDeployConfirmTitle":
    "プレデプロイコマンドを {value} に変更しますか？",
  "services.preDeployConfirmEmpty": "プレデプロイコマンドなし",
  "services.settingRedeployConfirmBody":
    "サービスは新しい設定で再デプロイされます。処理中のリクエストは、古いインスタンスが置き換えられる前に完了します。",
  "services.settingRedeployConfirmBodyNeverLive":
    "サービスは新しい設定でデプロイされます。まだ何も配信されておらず、デプロイが成功すると公開されます。",
  "services.preDeployConfirmBody":
    "サービスは再デプロイされ、新しいリリースが公開される前に新しいコマンドが実行されます。処理中のリクエストは、古いインスタンスが置き換えられる前に完了します。",
  "services.preDeployConfirmBodyNeverLive":
    "サービスはデプロイされ、リリースが公開される前に新しいコマンドが実行されます。まだ何も配信されておらず、デプロイが成功すると公開されます。",
  "services.preDeploySuccess":
    "プレデプロイコマンドを更新しました。新しいデプロイが開始されました。",
  "services.preDeployError":
    "プレデプロイコマンドを更新できませんでした。もう一度お試しください。",
  "services.autoDeployLabel": "自動デプロイ",
  "services.autoDeployOnCommit": "コミット時",
  "services.autoDeployAfterChecks": "CI チェックの成功後",
  "services.autoDeployOn": "オン",
  "services.autoDeployOff": "オフ",
  "services.autoDeployEdit": "自動デプロイを編集",
  "services.autoDeployViaGitHub":
    "追跡中のブランチへの push があると、GitHub アプリ経由で自動的に再デプロイされます。",
  "services.autoDeployViaWebhook":
    "リポジトリの手動 git Webhook にこのインストールの BEX_WEBHOOK_SECRET が設定されている場合のみ、push で再デプロイされます。",
  "services.autoDeployUnavailable":
    "このリポジトリでは自動デプロイを実行できません。GitHub が push を bex に送信していません。GitHub アプリでリポジトリを連携するか、Deploy Hook でデプロイを開始してください。",
  "services.autoDeployUnavailableCron":
    "このリポジトリでは自動デプロイを実行できません。GitHub が push を bex に送信していません。GitHub アプリでリポジトリを連携するか、「デプロイ」ページの「手動ビルド」でデプロイしてください。",
  "services.autoDeployDeliveryUnknown":
    "追跡中のブランチへの push が bex にどう届くかを確認しています…。この状態が続く場合は、GitHub に接続できず、配信方法を確認できません。",
  "services.autoDeployOnSuccess": "自動デプロイをオンにしました。",
  "services.autoDeployChecksSuccess":
    "自動デプロイは CI チェックの成功を待つようになりました。",
  "services.autoDeployOffSuccess": "自動デプロイをオフにしました。",
  "services.autoDeployError":
    "自動デプロイを変更できませんでした。もう一度お試しください。",
  "services.deployHookTitle": "Deploy Hook",
  "services.deployHookDescription":
    "1 つのシークレット URL で、CI からデプロイを開始します。",
  "services.deployHookURLLabel": "Deploy Hook の URL",
  "services.deployHookReveal": "Deploy Hook の URL を表示",
  "services.deployHookHide": "Deploy Hook の URL を非表示",
  "services.deployHookCopy": "Deploy Hook の URL をコピー",
  "services.deployHookCopied": "Deploy Hook の URL をコピーしました。",
  "services.deployHookCopyError":
    "Deploy Hook の URL をコピーできませんでした。",
  "services.deployHookSecretHint":
    "この URL は秘密にしてください。URL を知っている人は誰でも、API キーなしでこのサービスをデプロイできます。",
  "services.deployHookRegenerate": "フックを再生成",
  "services.deployHookRegenerateTitle": "Deploy Hook を再生成しますか？",
  "services.deployHookRegenerateWarning":
    "現在の URL はすぐに使用できなくなります。この URL を使用しているすべての CI システム、cron ジョブ、連携を更新してください。",
  "services.deployHookCancel": "キャンセル",
  "services.deployHookRegenerateConfirm": "再生成",
  "services.deployHookRegenerated":
    "Deploy Hook を再生成しました。古い URL は使用できなくなりました。",
  "services.deployHookRegenerateError":
    "Deploy Hook を再生成できませんでした。もう一度お試しください。",
  "services.deployHookLoadError": "Deploy Hook の URL を読み込めませんでした。",
  "services.colType": "タイプ",
  "services.typeWeb": "Web Service",
  "services.typePrivate": "Private Service",
  "services.typeWorker": "Background Worker",
  "services.typeCron": "Cron Job",
  "services.typeStatic": "Static Site",
  "services.staticCancel": "キャンセル",
  "services.publishPathEscapes":
    "このパスはリポジトリの外に出ています。公開ディレクトリはルートディレクトリを基準に解決されるため、.. セグメントを削除してください。",
  "services.publishPathControlChar": "制御文字や改行は使用できません",
  "services.publishPathLabel": "公開ディレクトリ",
  "services.publishPathPlaceholder": "dist",
  "services.publishPathEdit": "公開ディレクトリを編集",
  "services.publishPathHint":
    "公開するビルド済みアセットを含むディレクトリの相対パスです。例: {build}、{dist}、{frontend}。",
  "services.publishPathSaved": "公開ディレクトリを更新しました",
  "services.publishPathRepublishNote": "まもなくサイトが再公開されます。",
  "services.publishPathError": "公開ディレクトリを更新できませんでした",
  "services.routesTitle": "リダイレクトとリライト",
  "services.routesHint":
    "順番に照合され、最初に一致したものが適用されます。リダイレクトは 301 を返し、リライトは別のパスを配信します（SPA のフォールバックは /* を /index.html にリライトします）。:name セグメントは 1 つのパスセグメントを取得します。例: /blog/posts/:postid → /blog/:postid",
  "services.routeAdd": "ルールを追加",
  "services.routeType": "アクション",
  "services.routeSource": "ソース",
  "services.routeDestination": "宛先",
  "services.routeRewrite": "リライト",
  "services.routeRedirect": "リダイレクト",
  "services.routeTypeAria": "ルール {n} のアクション",
  "services.routeSourceAria": "ルール {n} のソース",
  "services.routeDestinationAria": "ルール {n} の宛先",
  "services.routeMoveUp": "ルール {n} を上へ移動",
  "services.routeMoveDown": "ルール {n} を下へ移動",
  "services.routeRemove": "ルール {n} を削除",
  "services.routesLimitReached": "ルールの上限（{max} 件）に達しています。",
  "services.routesLimitExceeded":
    "ルールは最大 {max} 件までです。保存するには余分なルールを削除してください。",
  "services.routesSave": "ルートを保存",
  "services.staticRuleRequired": "必須",
  "services.staticRulePathSlash": "/ で始まるパスにしてください",
  "services.staticRuleExternalHost":
    "固定ホストを持つ通常の http(s) URL を使用してください。例: https://example.org/new",
  "services.staticRuleRewritePublicHost":
    "プライベート、ループバック、リンクローカル、内部アドレスではなく、公開アクセス可能なホストを指定してください",
  "services.staticRuleLocalPath":
    "//host ではなく、このサイト内のパスにしてください",
  "services.staticRuleDestinationPathOrUrl":
    "パスまたは http(s) URL にしてください",
  "services.staticRuleFixRows":
    "保存するには、マークされた行を修正してください。",
  "services.staticRuleEmptyRow":
    "保存するには、空の行を入力するか削除してください。",
  "services.staticRuleRow": "{row} 行目:",
  "services.staticRulePathTooLong": "2048 バイト以内で入力してください",
  "services.staticRuleSourceRepeatsPlaceholder":
    "各 :name はソース内で 1 回だけ使用できます",
  "services.staticRuleUndeclaredPlaceholder":
    "ソースで宣言されていない :name を使用しています",
  "services.staticRuleHeaderNameTooLong": "256 文字以内で入力してください",
  "services.staticRuleHeaderNameInvalid":
    "有効な HTTP ヘッダー名ではありません",
  "services.staticRuleHeaderNameReserved":
    "このヘッダーはサーバーが設定するため、上書きできません",
  "services.staticRuleHeaderValueTooLong": "4096 バイト以内で入力してください",
  "services.staticRuleHeaderValueInvalid":
    "ヘッダー値に使用できない文字が含まれています",
  "services.staticRuleCookieDomain":
    "共有ホスティングでは、Set-Cookie で Domain を設定できません",
  "services.staticRoutesSaved": "ルートを更新しました",
  "services.staticRoutesError": "ルートを更新できませんでした",
  "services.headersTitle": "レスポンスヘッダー",
  "services.headersHint":
    "パスが一致するレスポンスに、カスタムのレスポンスヘッダーを追加します。Content-Length などのボディのフレーミングや接続に関するヘッダーはサーバーが設定するため、上書きできません。Content-Encoding は、実際に圧縮して保存されているファイルにのみ設定してください。",
  "services.headerAdd": "ヘッダーを追加",
  "services.headerPath": "パス",
  "services.headerName": "名前",
  "services.headerValue": "値",
  "services.headerPathAria": "ヘッダー {n} のパス",
  "services.headerNameAria": "ヘッダー {n} の名前",
  "services.headerValueAria": "ヘッダー {n} の値",
  "services.headerRemove": "ヘッダー {n} を削除",
  "services.headersLimitReached": "ヘッダーの上限（{max} 件）に達しています。",
  "services.headersLimitExceeded":
    "ヘッダーは最大 {max} 件までです。保存するには余分なヘッダーを削除してください。",
  "services.headersSave": "ヘッダーを保存",
  "services.staticHeadersSaved": "ヘッダーを更新しました",
  "services.staticHeadersError": "ヘッダーを更新できませんでした",
  "services.typeUnknown": "サービス",
  "services.cronRunColDuration": "所要時間",
  "services.cronRunStatusSucceeded": "実行成功",
  "services.cronRunStatusFailed": "実行失敗",
  "services.cronRunStatusCanceled": "キャンセル済み",
  "services.cronRunStatusInProgress": "進行中",
  "services.cronRunStatusLastSuccessful": "最後に成功した実行",
  "services.cronRunCancel": "キャンセル",
  "services.cronRunCancelError": "Cron の実行をキャンセルできませんでした。",
  "services.cronTriggerRun": "実行をトリガー",
  "services.cronTriggerError":
    "実行をトリガーできませんでした。しばらくしてからもう一度お試しください。",
  "services.cronTriggerForbidden": "この Cron Job を実行する権限がありません。",
  "services.cronTriggerNoBuild":
    "成功したビルドが見つかりません。{deploys}を確認してください。",
  "services.cronTriggerSuspended":
    "実行をトリガーするには、この Cron Job を再開してください。",
  "services.cronRunsLoadMore": "さらに読み込む",
  "services.cronRunsLoadingMore": "読み込み中…",
  "services.cronRunsLoadError": "Cron の実行履歴を読み込めませんでした。",
  "services.cronRunsLoadFailed":
    "申し訳ありません。この Cron Job の実行を読み込めませんでした。ページを更新してもう一度お試しください。",
  "services.cronRunsSearchPlaceholder": "Cron Job の実行を検索",
  "services.cronRunsSearchClear": "検索をクリア",
  "services.cronRunsColRun": "実行",
  "services.cronRunsColTrigger": "トリガー",
  "services.cronRunTitle": "Cron Job の実行",
  "services.cronRunStartedAgo": "{timestamp} に実行",
  "services.cronRunBy": "{user} が実行",
  "services.cronRunByYou": "あなたが実行",
  "services.cronRunCanceledBy": "{user} がキャンセル",
  "services.cronRunCanceledByYou": "あなたがキャンセル",
  "services.cronRunTriggerScheduled": "スケジュール",
  "services.cronRunTriggerManual": "手動",
  "services.cronRunsNoMatchTitle": "一致する結果はありません",
  "services.cronRunsNoMatchBody":
    "お探しのものが見つかりませんか？検索語を変えるか、入力ミスがないか確認してください。",
  "services.cronRunsResetSearch": "検索をリセット",
  "services.cronRunsEmptyRecentTitle":
    "この Cron Job は過去 90 日間実行されていません。",
  "services.cronRunsEmptyRecentBody":
    "手動で実行をトリガーするか、次のスケジュール実行を待ってください。",
  "services.cronRunsEmptyNeverTitle":
    "この Cron Job はまだ実行されていません。",
  "services.cronRunsEmptyNeverBody":
    "最初のビルドが完了すると実行されます。手動で実行をトリガーすることもできます。",
  "services.cronRunsCount_other": "{count} 件の実行",
  "services.deleteOrSuspendTitle": "削除または一時停止",
  "services.deleteConfirmPrompt":
    "確認のため、下に {phrase} と入力してください。",
  "services.deleteCancel": "キャンセル",
  "services.deleteServiceType": "{type} を削除",
  "services.deleteConfirmResources":
    "{name} のすべてのリソースは直ちに動作を停止します。この操作は元に戻せません。",
  "services.deleteConfirmQuestion": "この {type} を削除してもよろしいですか？",
  "services.deleteFailed":
    "サービスを完全には削除できませんでした。もう一度お試しください。",
  "services.suspendServiceType": "{type} を一時停止",
  "services.resumeServiceType": "{type} を再開",
  "services.suspendNotBilled": "一時停止中のサービスには料金はかかりません。",
  "services.suspendConfirmBody":
    "{name} を一時停止することを確認してください。",
  "services.suspendConfirmPrompt":
    "確認のため、下に {phrase} と入力してください。",
  "services.toastSuspended": "{name} を一時停止しました。",
  "services.toastSuspendError":
    "{name} の一時停止中にエラーが発生しました。もう一度お試しください。",
  "services.buildAndDeployTitle": "ビルドとデプロイ",
  "services.deleteSuccess": "{name} を削除しました",
  "services.newServiceButton": "新しいサービス",
  "services.createTitle": "新しいサービス",
  "services.createWebTitle": "新しい Web Service",
  "services.createWebDescription":
    "Git リポジトリまたは Docker イメージから Web Service をデプロイします。",
  "services.createPrivateTitle": "新しい Private Service",
  "services.createPrivateDescription":
    "Git リポジトリまたは Docker イメージから Private Service をデプロイします。",
  "services.createWorkerTitle": "新しい Background Worker",
  "services.createWorkerDescription":
    "Git リポジトリまたは Docker イメージから Background Worker をデプロイします。",
  "services.createStaticTitle": "新しい Static Site",
  "services.createStaticDescription":
    "Git リポジトリから Static Site をビルドしてデプロイします。",
  "services.createCronTitle": "新しい Cron Job",
  "services.createCronDescription":
    "コマンドを定期的なスケジュールで実行します。",
  "services.createSourceTitle": "ソースコード",
  "services.createTabGitHub": "GitHub",
  "services.createTabPublicGit": "公開 Git URL",
  "services.createTabImage": "既存のイメージ",
  "services.createRepoSearchShort": "検索…",
  "services.createRepoCurrent": "現在",
  "services.createRepoSearchPlaceholder": "リポジトリを検索…",
  "services.createRepoPrivateBadge": "プライベート",
  "services.createRepoEmpty": "リポジトリが見つかりません。",
  "services.createRepoNoMatch": "検索に一致するリポジトリがありません。",
  "services.createRepoEmptyHint":
    "GitHub で bex にリポジトリへのアクセスを許可するか、別のアカウントを接続してください。",
  "services.createRepoLoadError": "リポジトリを読み込めませんでした。",
  "services.createRepoListLabel": "リポジトリ",
  "services.createRepoClearSearch": "検索をクリア",
  "services.sourceNoChangesDeploy": "デプロイする変更はありません。",
  "services.sourceNoChangesConnect": "接続する変更はありません。",
  "services.sourceSelectRepo": "リポジトリを選択してください。",
  "services.sourceSelectBuildSource": "ビルドソースを選択してください。",
  "services.sourceEnterRepoUrl": "リポジトリの URL を入力してください。",
  "services.sourceEnterImage": "イメージを入力してください。",
  "services.createRepoOpenCredentials": "認証情報を開く",
  "services.sourcePending": "新しいソース: {source}",
  "services.sourceBranchLocked": "リポジトリを選ぶと使えます。",
  "services.sourceNoBuildSources": "選択できるビルドソースがありません。",
  "services.sourceFixField": "続けるには、上の項目を入力してください。",
  "services.createRepoNoMatchHint":
    "一覧にありませんか？GitHub で bex にアクセスを許可するか、別のアカウントを接続してください。",
  "services.sourceBranchLockedUrl": "リポジトリの URL を入力すると使えます。",
  "services.createGitConnectPromptTitle": "GitHub に接続",
  "services.createGitConnectPromptBody":
    "GitHub アカウントを接続すると、プライベートまたは公開リポジトリからデプロイできます。",
  "services.createPublicUrlLabel": "リポジトリ URL",
  "services.createPublicUrlPlaceholder": "https://github.com/you/your-repo",
  "services.createPublicUrlError":
    "https:// の URL、または GitHub の SSH URL（git@github.com:owner/repo.git）を入力してください。",
  "services.createPublicUrlFileError":
    "ファイルのページではなく、リポジトリの URL を使用してください。",
  "services.createImageLabel": "イメージ URL",
  "services.createImagePlaceholder": "docker.io/library/nginx:latest",
  "services.imageCheckFullName": "イメージの完全な名前を入力してください。",
  "services.imageCheckGitRepository":
    "イメージ URL が無効です。Git リポジトリをデプロイするつもりでしたか？",
  "services.imageUrlDescription": "外部イメージのイメージ URL です。",
  "services.imageCheckHelper": "Docker レジストリのイメージをデプロイします",
  "services.imageCheckChecking": "イメージを確認しています",
  "services.imageCheckDoesNotExist":
    "公開イメージが見つかりません。非公開イメージを使用している可能性があります。認証情報を追加するか、イメージ URL に誤りがないか確認してください。",
  "services.imageCheckDoesNotExistWithCredential":
    "指定されたイメージ URL とレジストリ認証情報が無効です。",
  "services.imageCheckInvalidUrl": "指定されたイメージ URL は無効です。",
  "services.imageCheckInvalidCredential":
    "指定されたレジストリ認証情報は無効です。",
  "services.imageCheckUnsupportedPlatform":
    "指定されたイメージ URL のイメージは無効なプラットフォーム向けです。イメージは linux/amd64 プラットフォーム向けにビルドする必要があります。",
  "services.imageCheckTooLarge":
    "この Docker イメージの圧縮サイズが上限を超えています。",
  "services.imageCheckError": "エラーが発生しました。",
  "services.imageCheckPublic": "認証情報なしでアクセスできる公開イメージです。",
  "services.imageCheckAuthorized":
    "選択した認証情報でこのイメージへのアクセスを確認できました。",
  "services.createBlockedImageChecking": "イメージを確認しています…",
  "services.createBlockedImage":
    "このイメージはデプロイできません。イメージ URL と認証情報を確認してください。",
  "services.sourceCheckingImage": "イメージを確認しています…",
  "services.createRegistryCredentialLabel": "レジストリ認証情報",
  "services.createRegistryCredentialPlaceholder": "レジストリ認証情報を選択",
  "services.createRegistryCredentialNone": "認証情報なし — 公開イメージ",
  "services.createRegistryCredentialDescription":
    "イメージまたは Dockerfile のベースイメージがプライベートの場合は、保存済みのワークスペース認証情報を選択してください。",
  "services.registryCredentialEmpty":
    "利用できる保存済みのレジストリ認証情報がありません。",
  "services.registryCredentialListError":
    "レジストリ認証情報を読み込めませんでした。",
  "services.registryCredentialManage": "レジストリ認証情報を管理",
  "services.registryCredentialAdd": "認証情報を追加",
  "services.registryCredentialSave": "認証情報を保存",
  "services.registryCredentialSaved": "レジストリ認証情報を更新しました。",
  "services.registryCredentialCleared": "レジストリ認証情報を解除しました。",
  "services.registryCredentialError":
    "レジストリ認証情報を更新できませんでした。",
  "services.headerRegistryCredential": "レジストリ認証情報:",
  "services.createSettingsTitle": "設定",
  "services.createFieldName": "名前",
  "services.createFieldNamePlaceholder": "my-service",
  "services.createFieldNameError":
    "改行や制御文字を含まない、100 文字以内の名前を入力してください。",
  "services.createFieldNameResourceName": "リソース名: {name}",
  "services.createFieldNameTaken": "この名前はすでに使用されています",
  "services.createFieldNameUseSuggestion": "{name} を使用",
  "services.createFieldNameChecking": "利用可否を確認中…",
  "services.createFieldBranch": "ブランチ",
  "services.createFieldBranchPlaceholder": "リポジトリのデフォルトブランチ",
  "services.createFieldRootDir": "ルートディレクトリ",
  "services.createFieldRootDirPlaceholder": "例: backend",
  "services.createFieldRootDirHint":
    "ビルドを実行するサブディレクトリです。空欄の場合はリポジトリのルートを使用します。",
  "services.createFieldRuntime": "ランタイム",
  "services.createFieldBuildCommand": "ビルドコマンド",
  "services.createFieldStartCommand": "開始コマンド",
  "services.createFieldDockerfilePath": "Dockerfile のパス",
  "services.createFieldDockerfilePathPlaceholder": "Dockerfile",
  "services.createFieldDockerfilePathHint":
    "ルートディレクトリからの相対パスです。空欄の場合は Dockerfile を使用します。",
  "services.createFieldDockerCommand": "Docker コマンド",
  "services.createFieldDockerCommandPlaceholder": "Dockerfile の CMD を使用",
  "services.imageCommandPlaceholder": "イメージのデフォルトコマンドを使用",
  "services.createRuntimeNode": "Node",
  "services.createRuntimePython": "Python 3",
  "services.createRuntimeGo": "Go",
  "services.createRuntimeRuby": "Ruby",
  "services.createRuntimeRust": "Rust",
  "services.createRuntimeElixir": "Elixir",
  "services.createRuntimeDocker": "Docker",
  "services.createFieldPlan": "コンピュートプラン",
  "services.createFieldAutoDeploy": "プッシュ時に自動デプロイ",
  "services.createFieldAutoDeployHint":
    "このブランチにプッシュすると自動的に再デプロイします。",
  "services.createCancel": "キャンセル",
  "services.createSubmit": "サービスをデプロイ",
  "services.createSuccess": "{name} をデプロイしています…",
  "services.createError":
    "{name} を作成できませんでした。もう一度お試しください。",
  "services.scaleSuccess_other":
    "{count} 個のインスタンスにスケールしています…",
  "services.scaleError": "インスタンス数を更新できませんでした。",
  "services.createTypePickerTitle": "サービスタイプ",
  "services.createTypeWebDesc": "サービスを公開 URL で公開します",
  "services.createTypePrivateDesc":
    "プラットフォームのネットワーク内からのみアクセスできます",
  "services.createTypeWorkerDesc":
    "ポートや URL を持たないバックグラウンド処理を実行します",
  "services.createTypeCronDesc": "コマンドを定期的なスケジュールで実行します",
  "services.createTypeStaticDesc":
    "静的サイトをビルドし、オブジェクトストレージから配信します",
  "services.createFieldSchedule": "スケジュール",
  "services.createFieldSchedulePlaceholder": "*/5 * * * *",
  "services.createFieldScheduleError":
    "有効な 5 フィールドの cron 式を入力してください。例: 0 0 * * *",
  "services.createFieldCommand": "コマンド",
  "services.createFieldCommandPlaceholder": "python script.py",
  "services.createFieldCommandHint": "定期的に実行するコマンド。",
  "services.createFieldPublishPath": "公開ディレクトリ",
  "services.createFieldPublishPathPlaceholder": "例: dist",
  "services.createFieldPublishPathHint":
    "ビルドしたサイトを置くフォルダー。ルートディレクトリからの相対パスです（例: dist、ルートディレクトリ自体なら .）。",
  "services.createFieldPublishPathRequired":
    "必須です。サイトのルートとして配信するビルド出力ディレクトリを、ルートディレクトリからの相対パスで入力してください（例: dist、build、public、またはルートディレクトリ自体を指す . — ルートディレクトリが空欄の場合はリポジトリのルート）。",
  "services.createNoPublicUrlNote":
    "このサービスタイプには公開 URL がありません。",
  "services.createFieldEnvVarsTitle": "環境変数",
  "services.createFieldEnvVarsAdd": "変数を追加",
  "services.envRowKey": "変数 {n} のキー",
  "services.envRowValue": "変数 {n} の値",
  "services.envRowGenerate": "変数 {n} の値を生成",
  "services.envRowRemove": "変数 {n} を削除",
  "services.fileRowName": "シークレットファイル {n} のファイル名",
  "services.fileRowContent": "シークレットファイル {n} の内容",
  "services.fileRowRemove": "シークレットファイル {n} を削除",
  "services.createFieldEnvVarsKey": "キー",
  "services.createFieldEnvVarsValue": "値",
  "services.createFieldEnvVarsKeyPlaceholder": "KEY_NAME",
  "services.createFieldEnvVarsValuePlaceholder": "値",
  "services.createFieldSecretFilesTitle": "シークレットファイル",
  "services.createFieldSecretFilesAdd": "シークレットファイルを追加",
  "services.createFieldSecretFilesNamePlaceholder": "credentials.json",
  "services.createFieldSecretFilesContentPlaceholder":
    "シークレットの内容を貼り付け",
  "services.createFieldEnvironmentTitle": "プロジェクトと環境",
  "services.createFieldProject": "プロジェクト",
  "services.createFieldProjectNone": "プロジェクトなし",
  "services.createFieldEnvironment": "環境",
  "services.createFieldEnvironmentNone": "環境なし",
  "services.createFieldEnvironmentHint":
    "環境を選択すると、サービスはその親プロジェクトにも追加されます。",
  "services.navEvents": "イベント",
  "services.navDeploys": "デプロイ",
  "services.navRuns": "実行",
  "services.navDisk": "ディスク",
  "services.diskDescription":
    "SSD をアタッチすると、デプロイをまたいでサービスのファイルシステムのデータを保持できます。ディスクの料金は月額 $0.175/GB です。",
  "services.diskEmptyTitle": "ディスクはアタッチされていません",
  "services.diskEmptyBody":
    "デプロイや再起動をまたいで保持されるのは、ディスクのマウントパス配下のファイルのみです。",
  "services.diskPaidOnly":
    "ディスクには有料のコンピュートプランが必要です。ディスクをアタッチするには、このサービスのプランをアップグレードしてください。",
  "services.diskPendingPaidDeploy":
    "このサービスは現在 Free プランで稼働しています。ディスクを追加する前に、保存済みのコンピュートプランをデプロイしてください。",
  "services.diskApplyingPaidDeploy":
    "このサービスは現在 Free プランで稼働しています。現在のデプロイが完了すると、ディスクを追加できます。",
  "services.diskPendingFreeDeploy":
    "次回のデプロイで Free プランへダウングレードされる予定です。ディスクには有料のコンピュートプランが必要です。",
  "services.diskApplyingFreeDeploy":
    "現在のデプロイが完了すると Free プランへダウングレードされます。ディスクには有料のコンピュートプランが必要です。",
  "services.diskSingleInstanceOnly":
    "永続ディスクを使用するサービスは 1 インスタンスでのみ実行できます。ディスクを追加する前に 1 インスタンスへスケールダウンしてください。",
  "services.diskAutoscalingUnsupported":
    "永続ディスクを使用するサービスではオートスケーリングを利用できません。ディスクを追加する前にオートスケーリングを無効にしてください。",
  "services.diskAddAction": "ディスクを追加",
  "services.createDiskRemove": "ディスクを外す",
  "services.createEnvGroupsDescription":
    "環境グループは、複数のサービスで共有できる環境変数とシークレットファイルのまとまりです。",
  "services.createEnvGroupPlaceholder": "環境グループを選択…",
  "services.createEnvGroupRowLabel": "リンクされた環境グループ {n}",
  "services.createEnvGroupAddLabel": "環境グループをリンク",
  "services.diskLoadErrorTitle": "このサービスのディスクを読み込めませんでした",
  "services.diskWarningsTitle": "以下の点にご注意ください。",
  "services.diskWarningZeroDowntime":
    "ディスクをアタッチすると、サービスのゼロダウンタイムデプロイは無効になります。",
  "services.diskWarningSingleInstance":
    "ディスクがアタッチされたサービスは、複数のインスタンスにスケールできません。",
  "services.diskWarningOnePerService":
    "1 つのサービスにアタッチできるディスクは最大 1 つです。",
  "services.diskWarningMountPathOnly":
    "ディスクのマウントパス配下のファイルのみが永続化されます。",
  "services.diskWarningNoSharing":
    "他のサービスからこのサービスのディスクにはアクセスできません。",
  "services.diskMountPathLabel": "マウントパス",
  "services.diskMountPathHint":
    "ディスクの絶対マウントパスです。このパス配下のファイルのみがデプロイをまたいで永続化されます。ルートディレクトリ（/）は指定できません。",
  "services.diskMountPathRequired": "マウントパスを入力してください。",
  "services.diskMountPathAbsolute":
    "マウントパスは絶対パス（/ で始まる）である必要があります。",
  "services.diskMountPathTooLong":
    "マウントパスは255文字以内である必要があります。",
  "services.diskMountPathNotRoot":
    "マウントパスにルートディレクトリは指定できず、末尾にスラッシュも付けられません。",
  "services.diskMountPathReserved":
    "このパスはプラットフォームで予約されています。代わりにそのサブディレクトリをマウントしてください。",
  "services.diskMountPathInvalidChars":
    "マウントパスにコロン（:）や制御文字は含められません。",
  "services.diskMountPathNotCanonical":
    "マウントパスは '//'、'.'、'..' を含まない正規化されたパスである必要があります。",
  "services.diskSizeLabel": "サイズ",
  "services.diskSizeHint":
    "サイズは後から増やせますが、減らすことはできません。用途に合う最小の値から始めることをおすすめします。",
  "services.diskSizeRange": "{min}〜{max} の整数（GB）を入力してください。",
  "services.diskSizeAboveMax":
    "1 TB を超えるサイズについては、{support}ください。",
  "services.diskSizeChip": "{size} GB",
  "services.diskAddSuccess":
    "ディスクをアタッチしました。サービスを再デプロイしています。",
  "services.diskGrowLabel": "サイズを増やす（GB）",
  "services.diskGrowAction": "サイズを増やす",
  "services.diskGrowHint":
    "サイズを増やしてもダウンタイムは発生せず、追加したストレージは数秒以内に利用可能になります。ディスクを小さくすることはできません。",
  "services.diskResizeSuccess": "ディスクのサイズを増やしました。",
  "services.diskDeleteAction": "ディスクを削除",
  "services.diskDeleteTitle": "このディスクを削除しますか？",
  "services.diskDeleteWarning":
    "ディスク上のすべてのデータが失われ、サービスはただちにディスクにアクセスできなくなります。スナップショットも削除されます。この操作は元に戻せません。",
  "services.diskDeleteConfirm": "ディスクを削除",
  "services.diskDeleteSuccess": "ディスクを削除しました。",
  "services.diskSnapshotsTitle": "スナップショット",
  "services.diskSnapshotsDescription":
    "ディスクを以前取得した状態に復元します。bex は各ディスクのスナップショットを 24 時間ごとに 1 回作成し、作成後 7 日間保持します。{dataLoss}",
  "services.diskSnapshotsDataLossWarning":
    "選択したスナップショット以降にディスクへ加えられた変更はすべて失われます。",
  "services.diskSnapshotsCadenceNotice":
    "ディスクのスナップショットは 24 時間ごとに作成されます。",
  "services.diskSnapshotsNotConfiguredTitle":
    "スナップショットが設定されていません",
  "services.diskSnapshotsNotConfiguredBody":
    "この bex 環境にはディスクスナップショット用のオブジェクトストアが設定されていないため、スナップショットは作成されていません。データには影響ありません。有効化するには運用担当者に依頼してください。",
  "services.diskSnapshotsEmptyTitle": "スナップショットはまだありません",
  "services.diskSnapshotsEmptyBody":
    "最初のスナップショットは、次回の夜間実行時に作成されます。",
  "services.diskSnapshotsFailedTitle": "前回のスナップショットに失敗しました",
  "services.diskSnapshotsFailedReadBody":
    "このディスクの一部を読み取れなかったため、スナップショットは作成されず、最近の変更はバックアップされていません。既存のスナップショットには影響ありません。再度発生する場合は、{support}ください。",
  "services.diskSnapshotsFailedUploadBody":
    "スナップショットをストレージに保存できなかったため、最近の変更はバックアップされていません。既存のスナップショットには影響ありません。次回の夜間実行で再試行します。",
  "services.diskSnapshotsFailedConfigBody":
    "スナップショットのジョブを正しく開始できなかったため、最近の変更はバックアップされていません。既存のスナップショットには影響ありません。{support}ください。",
  "services.diskSnapshotsFailedOtherBody":
    "前回のスナップショットの試行に失敗したため、最近の変更はバックアップされていません。既存のスナップショットには影響ありません。再度発生する場合は、{support}ください。",
  "services.diskSnapshotsOverdueTitle": "最近のスナップショットがありません",
  "services.diskSnapshotsOverdueBody":
    "{dueBy} までに作成されるはずの夜間スナップショットが作成されていないため、このディスクの最近の変更はバックアップされていません。既存のスナップショットには影響ありません。解消しない場合は、{support}ください。",
  "services.diskSnapshotsNotRunningTitle":
    "スナップショットが実行されていません",
  "services.diskSnapshotsNotRunningBody":
    "bex がこのディスクの夜間スナップショットをスケジュールできなかったため、新しい変更はバックアップされていません。既存のスナップショットには影響ありません。{support}ください。",
  "services.diskSnapshotsUnavailableTitle": "スナップショットを利用できません",
  "services.diskRestoreDatabaseWarning":
    "ディスク上で稼働しているデータベースを復旧するためにディスクを復元しないでください。稼働中のデータベースの下でファイルを復元すると、データベースが破損するおそれがあります。代わりに、そのデータベース自体のバックアップと復元を使用してください。",
  "services.diskRestoreAction": "復元",
  "services.diskRestoreTitle": "このスナップショットを復元しますか？",
  "services.diskRestoreWarning":
    "サービスが停止し、ディスクがこのスナップショットに置き換えられてから、サービスが再起動します。{dataLoss}この操作は元に戻せません。",
  "services.diskRestoreDataLossClause":
    "スナップショット以降に書き込まれた内容はすべて失われます。",
  "services.diskRestoreConfirm": "ディスクを復元",
  "services.diskUnsupportedType":
    "永続ディスクはマウント先として常時稼働するインスタンスが必要なため、Web Service、Private Service、Background Worker で利用できます。",
  "services.diskSudoPrompt": "続行するには {phrase} と入力してください",
  "services.diskConfigTitle": "ディスク設定",
  "services.diskConfigDescription":
    "このディスクのマウントパスとサイズを設定します。",
  "services.diskSizeUnit": "GB",
  "services.diskEditAction": "編集",
  "services.diskDeleteCardTitle": "ディスクを削除",
  "services.diskDeleteCardDescription":
    "ディスクはこのサービスから切り離され、ディスク上のすべてのデータが完全に削除されます。",
  "services.diskRestoreStarted":
    "ディスクを復元しています。完了するまでサービスは停止します。",
  "services.diskRestorePendingTitle": "スナップショット復元を待機中",
  "services.diskRestoreRunningTitle": "スナップショット復元を実行中",
  "services.diskRestoreActiveBody":
    "スナップショットの復元中はサービスが停止します。この復元が完了するまで別の復元は開始できません。",
  "services.diskRestoreFailedTitle": "スナップショット復元に失敗しました",
  "services.diskRestoreFailedBody":
    "不完全なデータからディスクを保護するため、サービスはレプリカ数 0 で停止しています。下からスナップショット復元を再試行するか、ディスクを削除して復旧してください。",
  "services.diskRestoreSucceededTitle": "スナップショット復元が完了しました",
  "services.diskRestoreSucceededBody":
    "直近のスナップショット復元は {completedAt} に完了しました。",
  "services.diskRestoreSucceededBodyNoTime":
    "直近のスナップショット復元が完了しました。",
  "services.navShell": "シェル",
  "services.navCompute": "コンピュート",
  "services.eventsCount_other": "イベント {count} 件",
  "services.eventsCountAtLeast_other": "イベント {count} 件以上",
  "services.eventsEmptyTitle": "イベントはまだありません",
  "services.eventsEmpty": "デプロイとサービスの変更がここに表示されます。",
  "services.eventsErrorTitle": "イベントを表示できません",
  "services.eventsErrorDescription":
    "このサービスのイベントを読み込めませんでした。",
  "services.eventsRetry": "再試行",
  "services.eventsLoadOlder": "古いイベントを読み込む",
  "services.eventsLoadingOlder": "古いイベントを読み込み中…",
  "services.eventsHistoryEnd": "このサービスの履歴の最初まで到達しました。",
  "services.eventsFilter": "イベントを絞り込む",
  "services.eventsFilterSelected": "イベントの種類: {count}",
  "services.eventsFilterSearch": "イベントの種類を検索",
  "services.eventsFilterShowAll": "すべてのイベントを表示",
  "services.eventsShownOf": "{total} 件中 {shown} 件を表示",
  "services.eventsFilterAll": "すべてのイベント",
  "services.eventsFilterNoMatches":
    "検索に一致するイベントタイプがありません。",
  "services.eventsFilterEmptyTitle": "一致するイベントがありません",
  "services.eventsFilterEmpty":
    "イベントタイプをさらに選択するか、古い履歴を読み込んでください。",
  "services.eventsFilterNoneTitle": "イベントの種類が選択されていません",
  "services.eventsFilterNone":
    "イベントを表示するには、少なくとも 1 つの種類を選択してください。",
  "services.eventsFilterGroup.deploy": "デプロイ",
  "services.eventsFilterGroup.serviceStatus": "サービスの状態",
  "services.eventsFilterGroup.scaling": "スケーリング",
  "services.eventsFilterGroup.maintenanceMode": "メンテナンスモード",
  "services.eventsFilterGroup.edgeCache": "エッジキャッシュ",
  "services.eventsFilterGroup.configuration": "構成",
  "services.eventsFilterGroup.other": "その他",
  "services.eventsActor": "{actor} による操作",
  "services.eventsActorYou": "あなたによる操作",
  "services.eventsDeployReference": "デプロイ {id}",
  "services.eventsTriggerRollback": "ロールバック",
  "services.eventsTriggerApi": "{client} 経由でトリガー",
  "services.eventsTriggerApiBy": "{user} が {client} 経由でトリガー",
  "services.eventsTriggerApiByYou": "あなたが {client} 経由でトリガー",
  "services.eventsTriggerManual": "ダッシュボードから手動でトリガー",
  "services.eventsTriggerManualByYou":
    "あなたがダッシュボードから手動でトリガー",
  "services.eventsTriggerManualBy": "{user} がダッシュボードから手動でトリガー",
  "services.eventsTriggerEnvUpdated": "環境を更新",
  "services.eventsTriggerEnvUpdatedByYou": "あなたが環境を更新",
  "services.eventsTriggerEnvUpdatedBy": "{user} が環境を更新",
  "services.eventsTriggerProperty": "{property}を更新",
  "services.eventsTriggerPropertyByYou": "あなたが{property}を更新",
  "services.eventsTriggerPropertyBy": "{user} が{property}を更新",
  "services.eventsTriggerRollbackTo": "{target} にロールバック",
  "services.eventsTriggerRollbackToByYou": "あなたが {target} にロールバック",
  "services.eventsTriggerRollbackToBy": "{user} が {target} にロールバック",
  "services.eventsTriggerNewCommit": "新しいコミットの自動デプロイ",
  "services.eventsTriggerNewBuild": "新しいビルドの自動デプロイ",
  "services.eventsTriggerDeployHook": "Deploy Hook 経由でトリガー",
  "services.eventsTriggerClearCache": "ビルドキャッシュを消去",
  "services.eventsTriggerDeployedByRender":
    "プラットフォームはダウンタイムなしで定期メンテナンスを行います。",
  "services.eventsTypeFirstDeployStarted": "初回デプロイを開始",
  "services.eventsTypeFirstBuildStarted": "初回ビルドを開始",
  "services.eventsTypeFirstBuildBlocked": "初回ビルドをブロック",
  "services.eventsTypeDeployStarted": "デプロイ開始",
  "services.eventsTypeDeployFinished": "デプロイ終了",
  "services.eventsTypeZeroDowntimeRedeployStarted":
    "ゼロダウンタイム再デプロイ開始",
  "services.eventsTypeZeroDowntimeRedeployEnded":
    "ゼロダウンタイム再デプロイ終了",
  "services.eventsRedeployTrigger.node_replacement": "ノードの入れ替え",
  "services.eventsRedeployTrigger.node_consolidation":
    "オートスケーリングによるノード削除",
  "services.eventsTypePipelineMinutesExhausted":
    "パイプライン時間を使い切りました",
  "services.eventsTypeEdgeCacheEnabled": "エッジキャッシュを有効化",
  "services.eventsTypeEdgeCacheDisabled": "エッジキャッシュを無効化",
  "services.eventsTypeEdgeCachePurged": "エッジキャッシュをパージ",
  "services.eventsTypeImagePullFailed": "イメージの取得に失敗",
  "services.eventsTypeArtifactFetchFailed": "アーティファクトの取得に失敗",
  "services.eventsTypeArtifactSourceChanged": "ビルドソースを変更",
  "services.eventsArtifactSourceChanged": "ビルドソース {from} → {to}",
  "services.eventsArtifactSourceLinked": "ビルドソース {to} にリンク",
  "services.eventsArtifactSourceUnlinked": "ビルドソース {from} のリンクを解除",
  "services.eventsBuildReference": "ビルド {id}",
  "services.eventsTypeSuspended": "一時停止",
  "services.eventsTypeResumed": "再開",
  "services.eventsTypeRestarted": "サーバーを再起動",
  "services.eventsTypeInstanceFailed": "インスタンスの障害",
  "services.eventsTypeDiskUsageHigh": "ディスク使用量が高い状態",
  "services.eventsTypeDiskUsageRecovered": "ディスク使用量が回復",
  "services.eventsDiskUsage":
    "ディスク {disk}（{mountPath}）: {usage}% 使用中（しきい値 {threshold}%）",
  "services.eventsTypeHardwareFailure": "ハードウェア障害",
  "services.eventsTypeServiceSuspended": "サービスを一時停止",
  "services.eventsTypeServiceResumed": "サービスを再開",
  "services.eventsTypeServiceHibernated": "サービスがスリープ状態になりました",
  "services.eventsTypeServiceWoken": "サービスが起動しました",
  "services.eventsTypeServiceRecovered": "サービスが復旧しました",
  "services.eventsTypePlanChanged": "インスタンスタイプを変更",
  "services.eventsTypeInstanceCountChanged": "インスタンス数を変更",
  "services.eventsTypeAutoscalingChanged": "オートスケーリング設定を変更",
  "services.eventsTypeAutoscalingStarted": "オートスケーリング開始",
  "services.eventsTypeAutoscalingEnded": "オートスケーリング終了",
  "services.eventsTypeBranchChanged": "ブランチを変更",
  "services.eventsTypeCommitIgnored": "コミットを無視",
  "services.eventsTypeJobStarted": "ジョブ開始",
  "services.eventsTypeJobCanceled": "ジョブをキャンセル",
  "services.eventsTypeJobRunEnded": "ジョブ終了",
  "services.eventsTypeBuildStarted": "ビルド開始",
  "services.eventsTypeBuildEnded": "ビルド終了",
  "services.eventsTypePreDeployStarted": "プレデプロイ開始",
  "services.eventsTypePreDeployEnded": "プレデプロイ終了",
  "services.eventsTypeInitialDeployHookStarted": "初回デプロイフック開始",
  "services.eventsTypeInitialDeployHookEnded": "初回デプロイフック終了",
  "services.eventsTypeBranchDeleted": "ブランチを削除",
  "services.eventsTypeMaintenanceModeChanged": "メンテナンスモード設定を変更",
  "services.eventsTypeMaintenanceModeUriUpdated":
    "メンテナンスモードの URI を更新",
  "services.eventsInstanceReference": "インスタンス {id}",
  "services.eventsReplicaChange": "インスタンス {from} → {to}",
  "services.eventsAutoscalingChange": "オートスケーリング {from} → {to}",
  "services.eventsAutoscalingOff": "オフ",
  "services.eventsAutoscalingRange": "{min}～{max} インスタンス",
  "services.eventsAutoscalingRangeCPU": "{min}～{max} インスタンス、CPU {cpu}%",
  "services.eventsAutoscalingRangeMemory":
    "{min}～{max} インスタンス、メモリ {memory}%",
  "services.eventsAutoscalingRangeCPUMemory":
    "{min}～{max} インスタンス、CPU {cpu}%、メモリ {memory}%",
  "services.eventsPlanChange": "コンピュートプラン {from} → {to}",
  "services.eventsBranchChange": "ブランチ {from} → {to}",
  "services.eventsAutoDeployDisabledReason.setting_change":
    "設定でオフにしました",
  "services.eventsAutoDeployDisabledReason.rollback":
    "ロールバックによりオフになりました。以降のプッシュで置き換えられません",
  "services.eventsAutoDeployDisabledReason.manual_deploy":
    "特定のコミットのデプロイによりオフになりました。以降のプッシュで置き換えられません",
  "services.eventsBranchDeleted":
    "ブランチ {branch} を削除しました — 自動デプロイは無効です",
  "services.eventsStatus.succeeded": "成功",
  "services.eventsStatus.failed": "失敗",
  "services.eventsStatus.canceled": "キャンセル済み",
  "services.eventsReason.superseded":
    "より新しいデプロイにこのデプロイが置き換えられました。",
  "services.eventsReason.image_pull_backoff":
    "ランタイムが設定されたイメージを取得できませんでした。",
  "services.eventsReason.readiness_failed":
    "実行中のインスタンスがヘルスチェックに失敗しました。",
  "services.eventsReason.root_directory":
    "サービスのルートディレクトリに一致する変更ファイルがありませんでした。",
  "services.eventsReason.build_filter":
    "変更されたファイルがサービスのビルドフィルターを通過しませんでした。",
  "services.eventsReason.skip_phrase":
    "コミットメッセージにより、このデプロイのスキップが要求されました。",
  "services.eventsReason.non_zero_exit":
    "実行はステータス {exitCode} で終了しました。",
  "services.eventsReason.oom_killed":
    "実行中にメモリが不足し、停止されました。",
  "services.eventsReason.instance.non_zero_exit":
    "インスタンスのプロセスがステータス {exitCode} で終了したため、再起動しました。",
  "services.eventsReason.instance.oom_killed":
    "インスタンスのメモリが不足したため（上限 {memory}）、再起動しました。",
  "services.eventsReason.instance.readiness_failed_result":
    "実行中のインスタンスがヘルスチェックに失敗しました: {result}。",
  "services.eventsReason.instance.oom_killed_no_limit":
    "インスタンスのメモリが不足したため、再起動しました。",
  "services.eventsReason.build.oom_killed":
    "ビルドのメモリが不足しました（上限 {memory}）。",
  "services.eventsReason.build.oom_killed_no_limit":
    "ビルドのメモリが不足しました。",
  "services.eventsReason.instance.evicted":
    "インスタンスが退避され、置き換えられました。",
  "services.eventsReason.instance.evicted_reason":
    "インスタンスが退避され、置き換えられました。{result}",
  "services.eventsReason.early_exit":
    "インスタンスのプロセスが終了したため、再起動しました。サービスは動き続けることが想定されています。",
  "services.eventsReason.disk_restore_failed":
    "スナップショットからのディスクの復元に失敗したため、サービスは停止しています。",
  "services.eventsReason.health_check_restart":
    "インスタンスがヘルスチェックに失敗し続けたため、再起動しました。",
  "services.eventsReason.instance.health_check_restart_result":
    "インスタンスがヘルスチェックに失敗し続けたため、再起動しました。最後の結果: {result}。",
  "services.eventsReason.instance.health_check_restart_137":
    "終了コード 137 (SIGKILL): ヘルスチェックの失敗が続いたことによる再起動の際、インスタンスが正常にシャットダウンしませんでした。",
  "services.eventsReason.instance.health_check_restart_exit":
    "再起動の際、プロセスはステータス {exitCode} で終了しました。",
  "services.eventsReason.evicted":
    "実行が完了する前に、ノードから退避されました。",
  "services.eventsReason.timed_out":
    "実行が 12 時間の上限に達したため、停止されました。",
  "services.eventsReason.retries_exhausted": "すべての再試行に失敗しました。",
  "services.eventsReason.job.non_zero_exit":
    "ジョブはステータス {exitCode} で終了しました。",
  "services.eventsReason.job.oom_killed":
    "ジョブのメモリが不足し（上限 {memory}）、停止されました。",
  "services.eventsReason.job.oom_killed_no_limit":
    "ジョブのメモリが不足し、停止されました。",
  "services.eventsReason.job.evicted":
    "ジョブが完了する前に、ノードから退避されました。",
  "services.eventsReason.job.evicted_reason":
    "ジョブが完了する前に、ノードから退避されました。{result}",
  "services.eventsReason.job.timed_out":
    "ジョブが 30 日間の上限に達したため、停止されました。",
  "services.eventsTypeCronRunStarted": "Cron 実行開始",
  "services.eventsTypeCronRunFinished": "Cron 実行完了",
  "services.eventsTypeEnvVarsChanged": "環境変数を変更",
  "services.eventsTypeEnvironmentChanged": "環境設定を変更",
  "services.eventsTypeServiceMoved": "サービスを移動",
  "services.eventsProjectChange": "プロジェクト {from} → {to}",
  "services.eventsEnvironmentChange": "環境 {from} → {to}",
  "services.eventsPlacementNone": "なし",
  "services.eventsTypeEnvGroupLinked": "環境グループをリンク",
  "services.eventsTypeEnvGroupUnlinked": "環境グループのリンクを解除",
  "services.eventsEnvGroupLinkedNamed": "環境グループ {name} をリンクしました",
  "services.eventsEnvGroupUnlinkedNamed":
    "環境グループ {name} のリンクを解除しました",
  "services.eventsCustomDomainAddedNamed":
    "カスタムドメイン {name} を追加しました",
  "services.eventsCustomDomainRemovedNamed":
    "カスタムドメイン {name} を削除しました",
  "services.eventsCustomDomainVerifiedNamed":
    "カスタムドメイン {name} を検証しました",
  "services.eventsDisplayNameChange": "名前 {from} → {to}",
  "services.eventsTypeAutoDeployChanged": "自動デプロイを更新",
  "services.eventsTypeIdleTimeoutChanged": "アイドルタイムアウトを更新",
  "services.eventsTypeDisplayNameChanged": "表示名を変更",
  "services.eventsTypeCustomDomainAdded": "カスタムドメインを追加",
  "services.eventsTypeCustomDomainRemoved": "カスタムドメインを削除",
  "services.eventsTypeCustomDomainVerified": "カスタムドメインを検証",
  "services.eventsTypeDiskCreated": "ディスクを作成",
  "services.eventsTypeDiskUpdated": "ディスクを更新",
  "services.eventsTypeDiskDeleted": "ディスクを削除",
  "services.eventsTypeDiskSnapshotRestored": "ディスクのスナップショットを復元",
  "services.eventsTypeNotificationsChanged": "障害通知を更新",
  "services.eventsTypeSubdomainPolicyChanged":
    "プラットフォームのサブドメインを更新",
  "services.eventsTypeStaticSiteChanged": "Static Site の設定を変更",
  "services.eventsFilterType.autoDeployEnabled": "自動デプロイを有効化",
  "services.eventsFilterType.autoDeployDisabled": "自動デプロイを無効化",
  "services.eventsFilterType.autoDeployChanged": "自動デプロイを更新（旧形式）",
  "services.eventsFilterType.publishPathChanged": "公開ディレクトリを変更",
  "services.eventsFilterType.routesChanged": "リダイレクトとリライトを変更",
  "services.eventsFilterType.headersChanged": "ヘッダーを変更",
  "services.eventsFilterType.rootDirectoryChanged": "ルートディレクトリを変更",
  "services.eventsFilterType.dockerfilePathChanged": "Dockerfile のパスを変更",
  "services.eventsFilterType.dockerContextChanged":
    "Docker のビルドコンテキストを変更",
  "services.eventsFilterType.buildFilterChanged": "ビルドフィルターを変更",
  "services.eventsFilterType.commandsChanged": "コマンドを変更",
  "services.eventsFilterType.sourceChanged": "ソースを変更",
  "services.eventsFilterType.preDeployCommandChanged":
    "プレデプロイコマンドを変更",
  "services.eventsFilterType.maxShutdownDelayChanged":
    "最大シャットダウン遅延を変更",
  "services.eventsFilterType.deployHookRegenerated": "Deploy Hook を再生成",
  "services.eventsTypeBuildSettingsChanged": "ビルドとデプロイの設定を変更",
  "services.eventsTypePortChanged": "ポートを変更",
  "services.eventsTypeServiceChanged": "サービス設定を変更",
  "services.eventsManualDeploy": "手動デプロイ",
  "services.deployMenuLatestCommit": "最新のコミットをデプロイ",
  "services.deployMenuClearCache": "ビルドキャッシュをクリアしてデプロイ",
  "services.deployMenuRestart": "サービスを再起動",
  "services.deployMenuSpecificCommit": "特定のコミットをデプロイ",
  "services.deployCommitTitle": "特定のコミットをデプロイ",
  "services.deployCommitBody":
    "任意のブランチの指定したコミットでサービスをデプロイします。",
  "services.deployCommitLabel": "コミット SHA",
  "services.deployCommitInvalid":
    "コミット SHA を入力してください（16 進数の 7～40 文字）。",
  "services.deployCommitConfirm": "コミットをデプロイ",
  "services.deployCommitAutoDeployWarning":
    "誤ったデプロイを防ぐため、このサービスの{autoDeploy}は無効になります。",
  "services.deployCommitAutoDeploy": "自動デプロイ",
  "services.deployCommitSearchPlaceholder": "コミット SHA を入力...",
  "services.deployCommitListLabel": "コミットを選択",
  "services.deployCommitColumnCommit": "コミット",
  "services.deployCommitColumnMessage": "メッセージ",
  "services.deployCommitLoadError": "最新のコミットを読み込めませんでした。",
  "services.deployCommitEmpty": "{branch} にはまだコミットがありません。",
  "services.deployCommitLookupError": "{ref} を検索できませんでした。",
  "services.deployCommitNoMatch": "{ref} に一致するコミットはありません。",
  "services.deployCommitNotACommit":
    "そのリンクはコミットではありません。コミットの URL を貼り付けてください。",
  "services.deployCommitNoRecentMatch":
    "{branch} の最近のコミットに「{text}」と一致するものはありません。古いコミットを探すには SHA で検索してください。",
  "services.deployCommitLookingUp": "{ref} を検索中",
  "services.deployCommitMatches_other": "一致するコミット {count} 件",
  "services.deployCommitRetry": "再試行",
  "services.deployCommitResetSearch": "検索をリセット",
  "services.restartServiceSuccess": "実行中のリリースで再起動を開始しました。",
  "services.restartServiceError": "サービスを再起動できませんでした。",
  "services.eventsCancelDeploy": "キャンセル",
  "services.eventsCancelConfirmTitle": "このデプロイをキャンセルしますか？",
  "services.eventsCancelConfirmBody":
    "進行中のデプロイを停止します。以前のデプロイが成功している場合はそれが引き続き公開され、そうでない場合は何も提供されなくなります。保存した変更は保持され、次回のデプロイで反映されます。",
  "services.eventsCancelConfirmBodyFirstDeploy":
    "進行中のデプロイを停止します。これはサービスの初回デプロイのため、公開中のバージョンがまだありません。キャンセルすると、サービスは何も提供しない状態になります。",
  "services.eventsRollback": "ロールバック",
  "services.eventsRollbackAria": "{target} にロールバック",
  "services.eventsCancelDeployAria": "デプロイ {target} をキャンセル",
  "services.eventsDebug": "デバッグ",
  "services.eventsDebugAria": "インスタンス {instance} をデバッグ",
  "services.eventsDebugSsh": "SSH",
  "services.eventsConfirmProceed": "続行",
  "services.eventsConfirmCancel": "戻る",
  "services.triggerDeploySuccess": "デプロイを開始しました。",
  "services.triggerDeployError": "デプロイを開始できませんでした。",
  "services.repoEmptyNoticeService":
    "リポジトリが空のため、サービスはデプロイされていません。コミットしてから、もう一度お試しください。",
  "services.repoEmptyNoticeCron":
    "リポジトリが空のため、Cron ジョブは実行されていません。コミットしてから、もう一度お試しください。",
  "services.deployRepoEmptyError":
    "Git リポジトリが空のため、サービスをデプロイできませんでした。コミットしてから、もう一度お試しください。",
  "services.cancelDeploySuccess": "デプロイをキャンセルしました。",
  "services.cancelDeployError": "デプロイをキャンセルできませんでした。",
  "services.rollbackSuccess": "ロールバックを開始しました。",
  "services.rollbackError": "ロールバックできませんでした。",
  "services.eventsStatusLive": "公開中",
  "services.eventsStatusInProgress": "進行中",
  "services.eventsStatusFailed": "失敗",
  "services.eventsStatusCanceled": "キャンセル済み",
  "services.eventsPreDeployRunning": "プレデプロイコマンドを実行中",
  "services.eventsPreDeploySucceeded": "プレデプロイコマンドが成功しました",
  "services.eventsPreDeployCanceled":
    "プレデプロイコマンドがキャンセルされました",
  "services.eventsPreDeployFailed": "プレデプロイコマンドが失敗しました",
  "services.eventsRolledBackFrom": "{target} からロールバック",
  "services.capLimitTitle": "サービス数の上限に達しました",
  "services.capLimitUpgrade": "プランをアップグレード",
  "services.freeInstanceHoursExhausted":
    "今月の無料インスタンスの利用上限に達しました。続行するには有料のコンピュートプランを選択してください。",
  "services.networkingTitle": "ネットワーク",
  "services.networkingDescription":
    "インバウンド HTTP トラフィックを、指定した送信元 CIDR に制限します。",
  "services.networkingScalePlanOnly":
    "Web Service と Static Site のインバウンド IP ルールには、Scale プラン以上が必要です。すでに設定されているルールは引き続き適用され、すべて許可のルールに置き換えることができます。",
  "services.networkingClearAll": "すべてのトラフィックを許可",
  "services.networkingHint":
    "CIDR ブロック（例: 203.0.113.0/24）を入力して「追加」を押してください。ルールがない場合、すべてのインバウンドトラフィックがブロックされます。ルール 0.0.0.0/0 はすべての送信元 IP を許可します。",
  "services.networkingOpen": "すべての送信元 IP に開放",
  "services.networkingBlocked":
    "ルールなし: このサービスへのすべてのインバウンドトラフィックがブロックされています。すべての送信元 IP を許可するには 0.0.0.0/0 を追加してください。",
  "services.networkingAdd": "許可リストのエントリを追加",
  "services.networkingEntryDescription": "説明（任意）",
  "services.networkingCIDR": "新しい CIDR ブロック",
  "services.networkingCIDRRule": "ルール {number} の CIDR ブロック",
  "services.networkingDescriptionLabel": "新しいルールの説明",
  "services.networkingDescriptionRule": "ルール {number} の説明",
  "services.networkingInvalid":
    "有効な IPv4 または IPv6 の CIDR ブロックを入力してください。",
  "services.networkingSave": "許可リストを保存",
  "services.networkingRemove": "{cidr} を削除",
  "services.networkingMoveUp": "{cidr} を上に移動",
  "services.networkingMoveDown": "{cidr} を下に移動",
  "services.networkingSaved": "IP 許可リストを更新しました",
  "services.networkingError":
    "IP 許可リストを更新できませんでした。もう一度お試しください。",
  "services.outboundIpsTitle": "アウトバウンド IP アドレス",
  "services.outboundIpsLead":
    "サービスからパブリックインターネットへのネットワークリクエストは、次のいずれかの {link}から送信されます。",
  "services.outboundIpsLeadLink": "IP アドレスまたは範囲",
  "services.outboundIpsDescription":
    "このサービスの共有エグレスアドレスです。テナントプールのノードの現在のパブリック IP であり、オートスケーラーによるノードの追加や削除に伴って変わることがあります。",
  "services.outboundIpsCopy": "アウトバウンド IP アドレスをコピー",
  "services.outboundIpsCopied": "コピーしました",
  "services.outboundIpsCopyError": "コピーできませんでした",
  "services.environmentPageDescription":
    "このサービスが実行時に読み込むすべての値です。値は表示するまで伏せられます。",
  "services.environmentPageDescriptionStatic":
    "このサイトのビルドが読み込むすべての値です。値は表示するまで伏せられます。",
  "services.environmentEdit": "編集",
  "services.environmentMaskedValue": "マスクされたシークレット値",
  "services.environmentUnchangedMasked": "変更なし（マスク済み）",
  "services.environmentDuplicateKey": "重複したキー「{key}」は使用できません。",
  "services.environmentNameRequired": "必須",
  "services.environmentValueRequired": "この新しい変数の値を入力してください。",
  "services.environmentValueNul": "値に NUL バイトを含めることはできません",
  "services.environmentValueWhitespace":
    "値を空白文字だけにすることはできません",
  "services.environmentValueTooLarge":
    "KEY=value の 1 エントリは最大 131,071 バイトです。これを超えるとプロセスを起動できません。大きなデータにはシークレットファイルを使用してください。",
  "services.environmentPortInvalid":
    "PORT は 1 から 65535 までの整数にしてください。プラットフォームが予約している 18012、18013、19099 は使用できません。",
  "services.environmentLimit":
    "環境変数は、サービスまたはグループごとに最大 500 個、合計 512 KiB までです。",
  "services.environmentStagedDelete": "削除されます",
  "services.environmentUndo": "元に戻す",
  "services.environmentUnsavedTitle": "未保存の変更",
  "services.environmentRestoredTitle": "未保存の変更を復元しました",
  "services.environmentRestoredBody":
    "未保存だった環境の編集内容を復元しました。内容を確認して、保存または破棄してください。",
  "services.environmentRestoredDiscard": "復元した変更を破棄",
  "services.environmentUnsavedVariables_other": "変数 {count} 件を変更",
  "services.environmentUnsavedFiles_other": "ファイル {count} 件を変更",
  "services.environmentSaveOptions": "環境の保存オプション",
  "services.environmentSaveOnly": "保存のみ",
  "services.environmentSaveDeploy": "保存してデプロイ",
  "services.environmentSaveRebuild": "保存、再ビルド、デプロイ",
  "services.environmentSave": "保存",
  "services.environmentSaveBuild": "保存して再ビルド",
  "services.environmentSaveRebuildApply": "保存、再ビルドして次回の実行で適用",
  "services.environmentSaveApply": "保存して次回の実行で適用",
  "services.envVarsUpdatedService": "このサービスの環境変数を更新しました。",
  "services.envVarsUpdatedWebService":
    "この Web Service の環境変数を更新しました。",
  "services.envVarsUpdatedPrivateService":
    "この Private Service の環境変数を更新しました。",
  "services.envVarsUpdatedBackgroundWorker":
    "この Background Worker の環境変数を更新しました。",
  "services.envVarsUpdatedCronJob": "この Cron Job の環境変数を更新しました。",
  "services.envVarsUpdatedStaticSite":
    "この Static Site の環境変数を更新しました。",
  "services.envVarsUpdatedBuildSource":
    "このビルドソースの環境変数を更新しました。",
  "services.envVarsUpdatedEnvGroup":
    "この環境グループの環境変数を更新しました。",
  "services.secretFilesUpdatedService":
    "このサービスのシークレットファイルを更新しました。",
  "services.secretFilesUpdatedWebService":
    "この Web Service のシークレットファイルを更新しました。",
  "services.secretFilesUpdatedPrivateService":
    "この Private Service のシークレットファイルを更新しました。",
  "services.secretFilesUpdatedBackgroundWorker":
    "この Background Worker のシークレットファイルを更新しました。",
  "services.secretFilesUpdatedCronJob":
    "この Cron Job のシークレットファイルを更新しました。",
  "services.secretFilesUpdatedStaticSite":
    "この Static Site のシークレットファイルを更新しました。",
  "services.secretFilesUpdatedBuildSource":
    "このビルドソースのシークレットファイルを更新しました。",
  "services.secretFilesUpdatedEnvGroup":
    "この環境グループのシークレットファイルを更新しました。",
  "services.environmentSavedRefreshFailed":
    "環境を保存しましたが、このページを更新できませんでした。最新の値とデプロイの状態を確認するには、再読み込みしてください。",
  "services.envVarsSaveError":
    "環境変数を保存できませんでした。下書きはそのまま残っています。",
  "services.secretFilesSaveError":
    "シークレットファイルを保存できませんでした。下書きはそのまま残っています。",
  "services.environmentDraftStale":
    "下書きを作成してから、この環境グループが変更された可能性があるため、下書きは保存されませんでした。必要な内容をコピーして下書きを破棄し、最新の状態から編集し直してください。",
  "services.environmentDiscardTitle": "環境の変更を破棄しますか？",
  "services.environmentDiscardBody":
    "これらの変更は保存されておらず、このページを離れると失われます。",
  "services.environmentKeepEditing": "編集を続ける",
  "services.environmentDiscard": "破棄して移動",
  "services.envReveal": "表示",
  "services.envRevealOne": "{name} を表示",
  "services.envHideOne": "{name} を非表示",
  "services.envHide": "非表示",
  "services.envCopy": "環境変数をコピー",
  "services.envDownload": ".env をダウンロード",
  "services.envCreateEnvGroup": "環境グループを作成",
  "services.envCopySuccess": "環境をコピーしました",
  "services.envCopyOne": "{name} をコピー",
  "services.envCopyOneSuccess": "{name} をコピーしました",
  "services.envCopyOneError": "クリップボードにコピーできませんでした",
  "services.envGenerateOne": "{name} を生成",
  "services.envAddVariable": "変数を追加",
  "services.envAddGenerated": "生成されたシークレット",
  "services.envImport": ".env からインポート",
  "services.envAddDatastoreUrl": "データストア URL",
  "services.envDatastoreBack": "戻る",
  "services.envDatastoreSelect": "データストアを選択",
  "services.envDatastoreSearchLabel": "データストアの検索",
  "services.envDatastoreSearchPlaceholder": "検索",
  "services.envDatastoreSearching": "データストアを検索中...",
  "services.envDatastoreSameDataCenter": "同じデータセンター（内部 URL）",
  "services.envDatastoreOtherDataCenter": "別のデータセンター（外部 URL）",
  "services.envDatastoreNoResults": "「{query}」に一致する結果はありません",
  "services.envDatastoreMightBe": "データストアは次の状態かもしれません:",
  "services.envDatastoreSuspended": "一時停止中",
  "services.envDatastoreRestricted": "{isolated}または{protected}環境にある",
  "services.envDatastoreIsolated": "分離された",
  "services.envDatastoreProtected": "保護された",
  "services.envDatastoreUngrouped": "グループ化されていないサービス",
  "services.envDatastoreUrlError":
    "このデータストアの URL を読み取れなかったため、変数を値なしで追加しました。",
  "services.envExternalUrlWarning":
    "この変数は外部 URL を参照しています。外部 URL は {link}からのみ使用してください。",
  "services.envExternalUrlOutside": "bex の外部にあるサービス",
  "services.envUseInternalUrl": "内部 URL を使用",
  "services.envReviewFixTitle": "修正を確認",
  "services.envReviewFixUpdate": "更新",
  "services.oidcRecommendationTitle":
    "より安全な認証のために OIDC を使用してください",
  "services.oidcRecommendationBodyApiKeys":
    "有効期間の長い {providers} の API キーを使用しています。セキュリティを高めるため、bex が管理する OIDC に切り替えて、自動的にローテーションされる短期間の認証情報を使用することをおすすめします。",
  "services.oidcRecommendationBodyKeys":
    "有効期間の長い {providers} のキーを使用しています。セキュリティを高めるため、bex が管理する OIDC に切り替えて、自動的にローテーションされる短期間の認証情報を使用することをおすすめします。",
  "services.oidcRecommendationSetUp": "OIDC を設定",
  "services.oidcRecommendationSetUpProvider": "{provider} を設定",
  "services.oidcRecommendationDismiss": "閉じる",
  "services.envImportTitle": ".env から追加",
  "services.envImportDescription":
    ".env の内容を貼り付けると、複数の環境変数を一度に追加できます。正しい構文は{docs}をご覧ください。",
  "services.envImportDocsLink": "ドキュメント",
  "services.envImportTextLabel": "dotenv の内容",
  "services.envImportPlaceholder":
    "KEY_1=VALUE_1\nKEY_2=VALUE_2\nKEY_3=VALUE_3",
  "services.envImportChooseFile": "ファイルを選択",
  "services.envImportAdd": "変数を追加",
  "services.envImportReading": "ファイルを読み込み中…",
  "services.envImportFileError":
    "1 MiB 以下の読み取り可能なテキストファイルを選択してください。",
  "services.envImportInvalid": "無効な .env ファイルです",
  "services.secretFileUpload": "ファイルをアップロード",
  "services.secretFileUnreadContent":
    "このファイルは 10 MiB を超えているため、内容は読み込まれていません。削除するか、ここで内容を置き換えてください。",
  "services.secretFileContentRequired":
    "この新しいファイルの内容を入力してください。",
  "services.secretFileLimit":
    "シークレットファイルはサービスまたはグループごとに 500 個まで、合計サイズは 1 MiB までです。",
  "services.secretFileViewContent": "内容を表示",
  "services.secretFileViewContentOne": "{name} の内容を表示",
  "services.secretFileViewSecretFile": "シークレットファイルを表示",
  "services.secretFileViewSecretFileOne": "シークレットファイル {name} を表示",
  "services.secretFileEditContent": "内容を編集",
  "services.secretFileEditContentOne": "{name} の内容を編集",
  "services.secretFileContentDialogTitle": "{name} の内容",
  "services.secretFileContentDialogDescription":
    "このファイルは、次回のデプロイ後に /etc/secrets へ読み取り専用でマウントされます。",
  "services.secretFileContentDialogDescriptionDocker":
    "このファイルは、次回のデプロイ後に /etc/secrets へ読み取り専用でマウントされます。Docker ビルドでも、ビルドコンテキストのルートにこのファイルが含まれます。イメージに含めないようにするには、.dockerignore に記載してください。",
  "services.secretFileLoadingContent": "内容を読み込み中…",
  "services.secretFileContentDone": "完了",
  "services.secretFileUntitled": "名前のないファイル",
  "services.secretFileDelete": "シークレットファイルを削除",
  "services.secretFileDeleteOne": "シークレットファイル {name} を削除",
  "services.envGroupsLinkedTitle": "リンクされた環境グループ",
  "services.envGroupsLinkedCount": "リンク済み（{count}）",
  "services.envGroupsAvailableCount": "リンク可能（{count}）",
  "services.envGroupsNoneLinked":
    "このサービスにリンクされている環境グループはありません。",
  "services.envGroupsAvailableTitle": "リンク可能",
  "services.envGroupsScopeLoading":
    "このサービスの環境を共有しているグループを確認中…",
  "services.envGroupsOrderReading": "優先されるリンク済みグループを確認中…",
  "services.envGroupsOrderFailed":
    "リンクしましたが、どのグループが優先されるかを確認できませんでした。順序を再読み込みして確認してください。",
  "services.envGroupsScopeError":
    "このサービスにリンクできるグループを確認できませんでした。",
  "services.envGroupsScopeEnvironmentMissing":
    "このサービスの環境が読み込まれた環境リストにないため、リンクできるグループを表示できません。もう一度試して更新してください。",
  "services.envGroupsNoneInScope":
    "このサービスの環境を共有している、未リンクのグループはありません。ここで作成するか、グループをこの環境に移動してください。",
  "services.envGroupsNoneAvailable":
    "ワークスペースのすべての環境グループがすでにリンクされています。",
  "services.envGroupsNoneAvailableCreate":
    "ワークスペースの環境グループはまだありません。このサービスの変数とシークレットファイルから作成できます。",
  "services.envEditingTitle": "環境変数を編集中",
  "services.secretFilesEditingTitle": "シークレットファイルを編集中",
  "services.environmentNoChanges": "まだ変更はありません。",
  "services.envAddOptions": "変数を追加するその他の方法",
  "services.secretFilesReloadWithVariables":
    "上で再試行すると、変数とあわせて再読み込みされます。",
  "services.createSubmitWeb": "Web Service をデプロイ",
  "services.createSubmitPrivate": "Private Service をデプロイ",
  "services.createSubmitWorker": "Background Worker をデプロイ",
  "services.createSubmitCron": "Cron Job をデプロイ",
  "services.createSubmitStatic": "Static Site をデプロイ",
  "services.createSourceEdit": "編集",
  "services.createSourceEditLabel": "ソースを変更",
  "services.createBlockedSource": "続行するにはソースを選択してください。",
  "services.createFieldNameDescription": "このサービスの一意な名前。",
  "services.createFieldRuntimeDescription":
    "このサービスのランタイム環境を選択します。",
  "services.createFieldBranchDescription":
    "ビルドしてデプロイする Git ブランチ。",
  "services.createFieldBuildCommandDescription":
    "各デプロイの前に、このコマンドでアプリをビルドします。",
  "services.createFieldStartCommandDescription":
    "各デプロイで、このコマンドによりアプリを起動します。",
  "services.createFieldDockerCommandDescription":
    "任意：Dockerfile の CMD および ENTRYPOINT 命令を別のコマンドで上書きしてサービスを起動します。",
  "services.createFieldPlanDescription":
    "サービスを実行するインスタンス。いつでも変更できます。",
  "services.createEnvVarsDescription":
    "環境ごとの設定やシークレット（API キーなど）を設定し、コードから読み取ります。",
  "services.createBlockedPublishPath":
    "続行するには公開ディレクトリを入力してください。",
  "services.createBlockedSchedule":
    "続行するには有効なスケジュールを入力してください。",
  "services.createBlockedCommands":
    "続行するにはビルドコマンドと起動コマンドを入力してください。",
  "services.createBlockedDisk":
    "続行するには有効なディスクのマウントパスとサイズを入力してください。",
  "services.createBuildSourceAutoDeployHint":
    "リンクされたビルドソースの新しいビルドが成功するたびに、このサービスを自動的にデプロイします。",
  "services.buildSourceKindGit": "Git リポジトリ",
  "services.buildSourceKindImage": "コンテナイメージ",
  "services.sourceBuildSourceIdLabel": "ビルドソース ID",
  "services.sourceBuildSourceIdCopied": "ビルドソース ID をコピーしました",
  "services.sourceBuildSourceIdCopyFailed":
    "ビルドソース ID をコピーできませんでした",
  "services.deployMenuLatestReference": "最新の参照をデプロイ",
  "services.deployMenuManageBuilds": "ビルドを管理",
  "services.deployMenuMinutesUsedUp":
    "ワークスペースのパイプライン分を使い切りました。",
  "services.deployCancelTitle": "進行中のデプロイをキャンセルしますか?",
  "services.deployCancelBody":
    "別の{deploy}が進行中です。新しいデプロイを開始すると、進行中のデプロイはキャンセルされます。",
  "services.deployCancelDeployLink": "デプロイ",
  "services.deployCancelPolicy":
    "代わりに進行中のデプロイの完了を待つには、ワークスペースの{policy}を変更できます。",
  "services.deployCancelPolicyLink": "重複デプロイのポリシー",
  "services.deployCancelNeverMind": "キャンセル",
  "services.deployCancelConfirm": "確認",
  "services.deployQueuedToast":
    "現在のデプロイが完了してからデプロイが始まります。",
  "services.deployQueuedView": "サービスのデプロイを表示",
  "services.deployMenuLatestBuild": "最新のビルドをデプロイ",
  "services.deployMenuSpecificBuild": "特定のビルドをデプロイ…",
  "services.deployBuildTitle": "特定のビルドをデプロイ",
  "services.deployBuildBody":
    "リンクされたビルドソースから成功したビルドを選択して、このサービスにデプロイします。",
  "services.deployBuildConfirm": "ビルドをデプロイ",
  "services.deployBuildListLabel": "リンクされたビルドソースのビルド一覧",
  "services.deployBuildEmpty":
    "このビルドソースにはまだビルドがありません。先にビルドソースでビルドを実行してください。",
  "services.deployBuildLoadError":
    "このビルドソースのビルド一覧を読み込めませんでした。",
  "services.deployBuildNoSucceeded":
    "デプロイ可能な成功済みビルドはまだありません。",
  "services.buildStatusCreated": "待機中",
  "services.buildStatusInProgress": "ビルド中",
  "services.buildStatusSucceeded": "成功",
  "services.buildStatusFailed": "失敗",
  "services.buildStatusCanceled": "キャンセル済み",
  "services.navJobs": "ワンオフジョブ",
  "services.jobsEmptyTitle": "ワンオフジョブ",
  "services.jobsEmptyDescription":
    "このサービスの最新のビルドイメージを使って、単独のアクションを実行します。",
  "services.jobsLearnMore": "詳しく見る。",
  "services.jobsEmptyLine": "この{type}にはワンオフジョブがありません。",
  "services.jobsLoadFailed":
    "この{type}のワンオフジョブの読み込み中に問題が発生しました。",
  "services.jobsThisService": "サービス",
  "services.jobsMore":
    "ワンオフジョブをさらに表示するには、{link}で取得してください。",
  "services.jobsMoreLink": "API",
  "services.jobStatusPending": "保留中",
  "services.jobStatusRunning": "実行中",
  "services.jobStatusSucceeded": "成功",
  "services.jobStatusFailed": "失敗",
  "services.jobStatusCanceled": "キャンセル済み",
  "services.jobStatusUnknown": "不明",
  "services.jobFieldId": "ジョブ ID",
  "services.jobFieldPlan": "プラン ID",
  "services.jobFieldCommand": "開始コマンド",
  "services.jobFieldCreated": "作成",
  "services.jobFieldStarted": "開始",
  "services.jobFieldFinished": "終了",
  "services.jobErrorTitle": "エラー",
  "services.jobLogsExpired_other":
    "ジョブのログは {count} 日間のみ保持されます。",
  "services.jobLogsExpiredStreams":
    "{link}を使用すると、ログをリアルタイムでログプロバイダーに送信できます。",
  "services.jobLogsExpiredStreamsLink": "ログストリーム",
  "services.jobCopyFailed": "クリップボードにコピーできませんでした。",
  "services.upgradeJobsTitle": "ワンオフジョブを有効にする",
  "services.upgradeJobsUnsupported":
    "無料のコンピュートプランではワンオフジョブはサポートされていません。",
  "services.upgradeIncludesJobs": "ワンオフジョブ",
};

export default jaServices;
