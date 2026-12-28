const jaDeploys: Record<string, string> = {
  "deploys.statusCreated": "開始済み",
  "deploys.statusQueued": "待機中",
  "deploys.statusBuildInProgress": "ビルド中",
  "deploys.statusBuildFailed": "ビルド失敗",
  "deploys.statusPreDeployInProgress": "プレデプロイ",
  "deploys.statusPreDeployFailed": "プレデプロイ失敗",
  "deploys.statusUpdateInProgress": "実行中",
  "deploys.statusUpdateFailed": "失敗",
  "deploys.statusLive": "公開中",
  "deploys.statusCanceled": "キャンセル済み",
  "deploys.statusDeactivated": "デプロイ成功",
  "deploys.statusDeployFailed": "デプロイ失敗",
  "deploys.listCanceledWhenStarted": "{deploy} の開始時にキャンセル",
  "deploys.listCanceledWhenNewerStarted": "新しいデプロイの開始時にキャンセル",
  "deploys.statusUnknown": "不明",
  "deploys.imageDigestCopy": "イメージダイジェストをコピー",
  "deploys.imageDigestCopied": "イメージダイジェストをコピーしました",
  "deploys.imageDigestCopyError": "クリップボードにコピーできませんでした",
  "deploys.duration": "所要時間",
  "deploys.factStatus": "ステータス",
  "deploys.factDeployed": "デプロイ日時",
  "deploys.factSource": "ソース",
  "deploys.factScaling": "スケーリング",
  "deploys.scalingInstances_other": "{deployed} / {total} インスタンス",
  "deploys.factPreDeploy": "プレデプロイ",
  "deploys.factImage": "イメージ",
  "deploys.preDeployRunning": "実行中",
  "deploys.preDeploySucceeded": "成功",
  "deploys.preDeployFailed": "失敗",
  "deploys.preDeployCanceled": "キャンセル済み",
  "deploys.idLabel": "デプロイID",
  "deploys.idCopyFailed": "デプロイIDをコピーできませんでした",
  "deploys.loadErrorTitle": "このデプロイを読み込めませんでした",
  "deploys.loadErrorBody":
    "現在このデプロイを読み込めません。デプロイ自体には影響ありません。",
  "deploys.durationActive": "実行中",
  "deploys.deployedAt": "{timestamp} にデプロイ",
  "deploys.createdAt": "{timestamp} に作成",
  "deploys.canceledAt": "{timestamp} にキャンセル",
  "deploys.failedAt": "{timestamp} に失敗",
  "deploys.listTriggeredBy": "{user} が実行",
  "deploys.listTriggeredByYou": "あなたが実行",
  "deploys.notYet": "—",
  "deploys.triggerCreate": "初回デプロイ",
  "deploys.triggerApi": "API デプロイ",
  "deploys.triggerManual": "手動デプロイ",
  "deploys.triggerRollback": "{deployId} へのロールバック",
  "deploys.triggerManualBy": "ダッシュボードから手動でデプロイ",
  "deploys.triggerManualByYou": "あなたがダッシュボードから手動でデプロイ",
  "deploys.triggerApiBy": "API 経由でデプロイ",
  "deploys.triggerApiByYou": "あなたが API 経由でデプロイ",
  "deploys.triggerRollbackBy": "ダッシュボードからロールバック",
  "deploys.triggerRollbackByYou": "あなたがダッシュボードからロールバック",
  "deploys.triggerApiViaClientBy": "{client} 経由でデプロイ",
  "deploys.triggerApiViaClientByYou": "あなたが {client} 経由でデプロイ",
  "deploys.triggerRollbackApiBy": "API 経由でロールバック",
  "deploys.triggerRollbackApiByYou": "あなたが API 経由でロールバック",
  "deploys.triggerRollbackViaClientBy": "{client} 経由でロールバック",
  "deploys.triggerRollbackViaClientByYou":
    "あなたが {client} 経由でロールバック",
  "deploys.triggerConfigChangeBy": "環境を更新",
  "deploys.triggerConfigChangeByYou": "あなたが環境を更新",
  "deploys.triggerDeployHook": "Deploy Hook",
  "deploys.triggerBlueprint": "Blueprint 同期",
  "deploys.triggerNewCommit": "新しいコミット",
  "deploys.triggerConfigChange": "設定の変更",
  "deploys.triggerSettingsChange": "設定の変更",
  "deploys.triggerRestart": "再起動",
  "deploys.triggerServiceResumed": "サービス再開",
  "deploys.triggerDeployedByRender": "プラットフォームによる再ビルド",
  "deploys.logTypeFilter": "ログの種類",
  "deploys.logTypeAll": "すべてのログ",
  "deploys.logTypeApp": "アプリケーションログ",
  "deploys.logTypeBuild": "ビルドログ",
  "deploys.buildLogsStoreUnavailable": "過去のビルドログは利用できません",
  "deploys.buildLogsStoreUnavailableBody":
    "このダッシュボードは永続ログストレージに接続されていません。このデプロイのアプリケーションログは引き続き表示される場合があります。",
  "deploys.detailRefreshError":
    "このデプロイを更新できませんでした。最後に読み込んだ詳細を表示しています。",
  "deploys.logStepEndMissing":
    "このデプロイはプレデプロイのステップが完了する前にキャンセルされ、ステップの完了時刻が記録されなかったため、その後の出力がこの範囲外になる場合があります。ログのオプションでより広い範囲を選択すると確認できます。",
  "deploys.logStepEndUnavailable":
    "このデプロイのプレデプロイのステップがいつ完了したかを確認できなかったため、その後のステップの出力がこの範囲外になる場合があります。もう一度お試しいただくか、ログのオプションでより広い範囲を選択してください。",
  "deploys.timelineTitle": "ステータスのタイムライン",
  "deploys.timelineCreated": "デプロイを作成",
  "deploys.timelineStarted": "デプロイを開始",
  "deploys.timelineInProgress": "デプロイ実行中",
  "deploys.timelineLive": "デプロイが公開中",
  "deploys.timelineFailed": "デプロイに失敗",
  "deploys.timelineCanceled": "デプロイをキャンセル",
  "deploys.timelineDeactivated": "デプロイ成功",
  "deploys.timelineEventsUnavailable":
    "サービスのイベントを利用できないため、デプロイのタイムスタンプのみを表示しています。",
  "deploys.deploysManualTitle": "デプロイは手動です",
  "deploys.deploysManualBody":
    "bex はこのリポジトリのプッシュを受信しないため、プッシュしてもこのサービスはデプロイされません。手動または Deploy Hook でデプロイするか、GitHub アプリ経由でリポジトリを接続してください。",
  "deploys.deploysManualBodyCron":
    "bex はこのリポジトリのプッシュを受信しないため、プッシュしてもこの Cron Job はデプロイされません。「手動ビルド」でデプロイするか、GitHub アプリ経由でリポジトリを接続してください。",
  "deploys.columnDeploy": "デプロイ",
  "deploys.columnTrigger": "トリガー",
  "deploys.columnDuration": "所要時間",
  "deploys.columnActions": "操作",
  "deploys.listEmpty": "デプロイはまだありません。",
  "deploys.listEmptyFiltered":
    "選択したステータスに一致するデプロイはありません。",
  "deploys.listStatusFilterLabel": "ステータスで絞り込み",
  "deploys.listStatusAll": "すべてのステータス",
  "deploys.listSearchPlaceholder": "デプロイとコミットを検索",
  "deploys.listSearchLabel": "読み込み済みのデプロイとコミットを検索",
  "deploys.manualBuild": "手動ビルド",
  "deploys.listClearSearch": "検索をクリア",
  "deploys.listMatchCount": "読み込み済み {total} 件中 {matched} 件が一致",
  "deploys.listLoadErrorTitle": "デプロイを読み込めませんでした",
  "deploys.listLoadErrorBody":
    "デプロイ自体に影響はありません。接続を確認して、もう一度お試しください。",
  "deploys.listEmptySearch":
    "検索に一致する読み込み済みのデプロイはありません。",
  "deploys.listCount_other": "{count} 件のデプロイ",
  "deploys.listCountLoaded_other": "{count} 件のデプロイを読み込み済み",
  "deploys.listLoadMore": "さらに読み込む",
  "deploys.listLoadMoreError": "古いデプロイを読み込めませんでした。",
  "deploys.logRangeLabel": "期間",
  "deploys.logRangeDeploy": "デプロイの期間",
  "deploys.logRangeLast15m": "過去 15 分",
  "deploys.logRangeLast1h": "過去 1 時間",
  "deploys.logRangeLast6h": "過去 6 時間",
  "deploys.logRangeLast24h": "過去 24 時間",
  "deploys.logRangeLast7d": "過去 7 日間",
  "deploys.logWrap": "行を折り返す",
  "deploys.logTimestamps": "タイムスタンプを表示",
  "deploys.reason.http_port_waiting":
    "コンテナーの起動を待ってから HTTP ポートを検出します",
  "deploys.reason.http_port_detecting":
    "コンテナーの HTTP ポートを検出しています",
  "deploys.reason.http_port_limit":
    "検出された HTTP ポートがサービスの 75 ポートの上限を超えています。PORT を明示的に設定してください",
  "deploys.reason.http_port_detected":
    "ポート {port} で HTTP を検出しました。このポートで提供します",
  "deploys.reason.http_port_not_answering":
    "ポート {port} は接続を受け付けましたが、まだ HTTP に応答していません。コンテナーの起動中はスキャンを続けます",
  "deploys.reason.http_port_none_yet":
    "HTTP に応答するポートはまだありません。コンテナーの起動中はスキャンを続けます",
  "deploys.reason.http_port_fallback":
    "HTTP に応答するポートがなかったため、フォールバックのポート {port} を使用します。HTTP リスナーが別のポートにバインドされている場合は、PORT をそのポートに設定してください",
  "deploys.reason.http_port_localhost_only":
    "0.0.0.0 で開いているポートは検出されませんでしたが、localhost でポートが開いています ({ports})。サーバーをホスト 0.0.0.0 にバインドしてください。コンテナーの起動中はスキャンを続けます",
  "deploys.reason.http_port_none_http":
    "0.0.0.0 でポートが開いています ({ports}) が、まだどれも HTTP に応答しません。コンテナーの起動中はスキャンを続けます。サービスが公開 HTTP トラフィックを受信する必要がない場合は、代わりに Private Service を作成してください",
  "deploys.reason.image_not_found":
    "イメージ {image} がレジストリに見つかりませんでした。リポジトリまたはタグが存在しません。イメージの URL とタグを確認するか、存在するダイジェストをデプロイしてください",
  "deploys.reason.image_credential_refused":
    "{host} がイメージ {image} に対するこのサービスのレジストリ認証情報を拒否しました (HTTP {status})。認証情報のユーザー名とトークンを確認するか、このサービスから認証情報を削除して、パブリックイメージを匿名で取得してください",
  "deploys.reason.image_access_refused":
    "レジストリがイメージ {image} へのアクセスを拒否しました。イメージがプライベートの場合は、{host} のレジストリ認証情報をこのサービスに追加してください",
  "deploys.reason.image_source_credential_refused":
    "{host} がイメージ {image} に対するこのサービスのビルドソースのレジストリ認証情報を拒否しました (HTTP {status})。認証情報のユーザー名とトークンを確認するか、ビルドソースから認証情報を削除して、パブリックイメージを匿名で取得してください",
  "deploys.reason.image_source_access_refused":
    "レジストリがイメージ {image} へのアクセスを拒否しました。イメージがプライベートの場合は、{host} のレジストリ認証情報をこのサービスのビルドソースに追加してください",
  "deploys.reason.image_read_refused":
    "レジストリがイメージ {image} の読み取りを拒否しました (HTTP {status})。イメージの URL とタグを確認してください",
  "deploys.reason.image_registry_unreachable":
    "レジストリ {host} が {minutes} 分間イメージ {image} の読み取りに応答しませんでした。しばらく待ってからもう一度デプロイするか、レジストリ提供元のステータスページを確認してください",
  "deploys.reason.image_registry_unavailable":
    "レジストリ {host} が利用できず、イメージ {image} を提供できませんでした。しばらく待ってからもう一度デプロイするか、レジストリ提供元のステータスページを確認してください",
  "deploys.reason.image_registry_rate_limited":
    "レジストリ {host} がレート制限によりイメージ {image} の pull を拒否しました (HTTP 429)。レート制限がリセットされるまで待つか、レート制限の高いアカウントのレジストリ認証情報を使うか、イメージを別のレジストリにミラーしてください",
  "deploys.reason.image_pull_internal_retrying":
    "コードや設定の問題ではなく、内部システムエラーにより、イメージ {image} を pull できませんでした。pull は再試行されます",
  "deploys.reason.image_pull_internal_failed":
    "コードや設定の問題ではなく、内部システムエラーにより、イメージ {image} を pull できませんでした。もう一度デプロイして再試行してください",
  "deploys.reason.image_too_large":
    "イメージ {image} の圧縮後のサイズは {size} GB で、イメージの圧縮サイズの上限 10 GB を超えています。マルチステージビルドやより小さなベースイメージを使うなどしてイメージのサイズを減らし、もう一度デプロイしてください",
  "deploys.reason.image_platform_unsupported":
    "イメージ {image} は、サービスが実行されるプラットフォーム {platform} 向けにビルドされていません。docker build --platform {platform} などでこのプラットフォーム向けにビルドしてプッシュし、もう一度デプロイしてください",
  "deploys.reason.image_unreadable":
    "イメージ {image} を読み取れませんでした: {cause}。イメージとそのレジストリを確認し、イメージが破損している場合はプッシュし直してから、もう一度デプロイしてください",
  "deploys.reason.image_user_unknown":
    "イメージ {image} で設定されているユーザー {user} は、イメージの /etc/passwd または /etc/group に見つかりませんでした。USER に数値の uid:gid またはイメージ内で定義されたユーザーを指定して、もう一度デプロイしてください",
  "deploys.reason.image_unavailable_serving":
    "{cause}。実行中のインスタンスには影響しませんが、再起動やスケールアップなどイメージを再度 pull する操作は、イメージに再びアクセスできるようになるまで失敗します",
  "deploys.reason.build_timed_out":
    "ビルドがビルド時間の上限内に完了しませんでした。ビルドログを確認してください",
  "deploys.reason.build_out_of_memory":
    "コードのビルド中にメモリが不足しました（{memory} を超えて使用）。ビルドのメモリ使用量を減らしてください。型チェックなど不要な処理をビルドから外すか、NODE_OPTIONS=--max-old-space-size で Node.js ビルドのヒープを制限してください",
  "deploys.reason.pre_deploy_timed_out":
    "プレデプロイコマンドが制限時間内に完了しませんでした。プレデプロイのログを確認してください",
  "deploys.reason.health_timed_out":
    "デプロイがヘルスゲートの制限時間内に正常になりませんでした。サービスのログを確認してください",
  "deploys.reason.startup_out_of_memory":
    "起動中にインスタンスのメモリが不足しました（コンピュートプランの上限は {memory}、終了コード {code}）。メモリ使用量を減らすか、より大きなコンピュートプランを選択してください",
  "deploys.reason.startup_crash_restarting":
    "コンテナが起動直後に終了し、再起動を繰り返しています（最後の終了コード {code}）。サービスのログでクラッシュ時の出力を確認してください。{hint}",
  "deploys.reason.startup_crash_stopped":
    "コンテナが起動直後に終了し、そのインスタンスは停止しました（最後の終了コード {code}）。サービスのログでクラッシュ時の出力を確認してください。{hint}",
  "deploys.reason.startup_early_exit_restarting":
    "コンテナが起動直後に終了し、再起動を繰り返しています（最後の終了コード 0）。プロセスは「正常に」終了しましたが、終了が早すぎます。サービスは継続して実行されるもので、SIGTERM を受け取るまで終了してはいけません。作業が終わると終了するタスクには Cron Job を使用してください。終了した理由をサービスのログで確認してください。{hint}",
  "deploys.reason.startup_early_exit_stopped":
    "コンテナが起動直後に終了し、そのインスタンスは停止しました（最後の終了コード 0）。プロセスは「正常に」終了しましたが、終了が早すぎます。サービスは継続して実行されるもので、SIGTERM を受け取るまで終了してはいけません。作業が終わると終了するタスクには Cron Job を使用してください。終了した理由をサービスのログで確認してください。{hint}",
  "deploys.reason.start_program_missing":
    "コンテナーを開始できませんでした: 起動プログラム「{program}」はこのイメージに存在しません。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドとイメージのエントリポイントを確認してください。",
  "deploys.reason.start_program_not_executable":
    "コンテナーを開始できませんでした: 起動プログラム「{program}」はこのイメージで実行可能になっていません。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドとイメージのエントリポイントを確認してください。",
  "deploys.reason.start_program_not_executed":
    "コンテナーを開始できませんでした: コンテナーランタイムが起動プログラム「{program}」を実行できませんでした。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドとイメージのエントリポイントを確認してください。",
  "deploys.reason.start_shell_missing":
    "コンテナーを開始できませんでした: 起動プログラム「{program}」はこのイメージに存在しません。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドは {program} -c を通じて実行されます。Docker コマンドを消去してイメージのデフォルトのプログラムを使用するか、{program} を含むイメージを使用してください。",
  "deploys.reason.start_shell_not_executable":
    "コンテナーを開始できませんでした: 起動プログラム「{program}」はこのイメージで実行可能になっていません。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドは {program} -c を通じて実行されます。Docker コマンドを消去してイメージのデフォルトのプログラムを使用するか、{program} を含むイメージを使用してください。",
  "deploys.reason.start_shell_not_executed":
    "コンテナーを開始できませんでした: コンテナーランタイムが起動プログラム「{program}」を実行できませんでした。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドは {program} -c を通じて実行されます。Docker コマンドを消去してイメージのデフォルトのプログラムを使用するか、{program} を含むイメージを使用してください。",
  "deploys.reason.start_environment_too_large":
    "コンテナーを開始できませんでした: 環境が大きすぎるため「{program}」を起動できません。1 つの変数は最大 128 KiB、環境全体は約 2 MiB までです。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。大きな値をシークレットファイルに移すか、環境グループのリンクを解除してください。",
  "deploys.reason.start_could_not_launch":
    "コンテナーを開始できませんでした: コンテナーランタイムが起動プログラムを起動できませんでした。プログラムは一度も実行されなかったため、ログにアプリケーションの出力はありません。Docker コマンドとイメージのエントリポイントを確認してください。",
  "deploys.reason.probe_http_waiting":
    "コンテナーは実行中ですが、{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: ポート {port} への GET {path}。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。{hint}",
  "deploys.reason.probe_http_waiting_restarted":
    "コンテナーは実行中ですが、{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: ポート {port} への GET {path}。ライブネスチェックによってコンテナーはすでに {restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。{hint}",
  "deploys.reason.probe_http_failed":
    "コンテナーは実行中ですが、ロールアウトの制限時間内に {kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: ポート {port} への GET {path}。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。{hint}",
  "deploys.reason.probe_http_failed_restarted":
    "コンテナーは実行中ですが、ロールアウトの制限時間内に {kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: ポート {port} への GET {path}。ライブネスチェックによってコンテナーはすでに {restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。{hint}",
  "deploys.reason.probe_tcp_waiting":
    "コンテナーは実行中ですが、{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: ポート {port} への TCP 接続。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、そのポートでプロセスがリッスンしているかどうかだけを確認します。{hint}",
  "deploys.reason.probe_tcp_waiting_restarted":
    "コンテナーは実行中ですが、{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: ポート {port} への TCP 接続。ライブネスチェックによってコンテナーはすでに {restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、そのポートでプロセスがリッスンしているかどうかだけを確認します。{hint}",
  "deploys.reason.probe_tcp_failed":
    "コンテナーは実行中ですが、ロールアウトの制限時間内に {kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: ポート {port} への TCP 接続。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、そのポートでプロセスがリッスンしているかどうかだけを確認します。{hint}",
  "deploys.reason.probe_tcp_failed_restarted":
    "コンテナーは実行中ですが、ロールアウトの制限時間内に {kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: ポート {port} への TCP 接続。ライブネスチェックによってコンテナーはすでに {restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、そのポートでプロセスがリッスンしているかどうかだけを確認します。{hint}",
  "deploys.reason.rollout_deadline_exceeded":
    "ロールアウトが進行の制限時間内に正常になりませんでした",
  "deploys.reason.pre_deploy_window_exceeded":
    "プレデプロイコマンドが {minutes} 分の制限時間内に完了しませんでした。プレデプロイのログを確認してください",
  "deploys.reason.pre_deploy_out_of_memory":
    "プレデプロイコマンドでメモリ不足が発生しました (終了コード {code})。プレデプロイのログを確認してください",
  "deploys.reason.pre_deploy_exited":
    "プレデプロイコマンドが終了コード {code} で終了しました。プレデプロイのログを確認してください",
  "deploys.reason.pre_deploy_failed":
    "プレデプロイコマンドが失敗しました。プレデプロイのログを確認してください",
  "deploys.reason.pre_deploy_could_not_launch":
    "プレデプロイコマンドを開始できませんでした: コンテナーランタイムがそのプログラムを起動できず、プログラムは一度も実行されなかったため、プレデプロイのログはありません",
  "deploys.reason.pre_deploy_program_missing":
    "プレデプロイコマンドを開始できませんでした: プログラム「{program}」はこのイメージに存在しません。プログラムは一度も実行されなかったため、プレデプロイのログはありません",
  "deploys.reason.pre_deploy_program_not_executable":
    "プレデプロイコマンドを開始できませんでした: プログラム「{program}」はこのイメージで実行可能になっていません。プログラムは一度も実行されなかったため、プレデプロイのログはありません",
  "deploys.reason.pre_deploy_program_not_executed":
    "プレデプロイコマンドを開始できませんでした: コンテナーランタイムが「{program}」を実行できませんでした。プログラムは一度も実行されなかったため、プレデプロイのログはありません",
  "deploys.reason.build_never_started": "ビルドが開始されませんでした: {cause}",
  "deploys.reason.build_abandoned":
    "ビルドがビルド時間の上限内に完了せず、その理由を説明するためのこのサービスの App レコードも読み取れませんでした",
  "deploys.reason.deploy_abandoned":
    "デプロイが制限時間内に完了せず、その理由を説明するためのこのサービスの App レコードも読み取れませんでした",
  "deploys.reason.platform_error":
    "コードや設定の問題ではなく、プラットフォームのエラーにより、bex はこのリリースを適用できませんでした。参照番号 {ref} を添えて{support}ください",
  "deploys.reason.canceled_suspended":
    "サービスが一時停止されたときにキャンセル",
  "deploys.reason.superseded_by_newer_release":
    "新しいリリースに置き換えられました",
  "deploys.reason.superseded_by": "{deploy} に置き換えられました",
  "deploys.reason.canceled_by_restart":
    "実行中のリリースを維持した再起動 {deploy} によりキャンセルされました。このデプロイが適用しようとしていた内容はデプロイされていません",
  "deploys.reason.canceled_along_with": "{deploy} とともにキャンセルされました",
  "deploys.reason.canceled_along_with_newer":
    "新しいデプロイとともにキャンセルされました",
  "deploys.reason.restart_service_gone": "サービスがすでに存在しません",
  "deploys.reason.restart_wait_timed_out":
    "この再起動が待機していたデプロイが {wait} 以内に完了しませんでした",
  "deploys.reason.deploy_wait_timed_out":
    "このデプロイが待っていたデプロイが {wait} 以内に完了しませんでした",
  "deploys.reason.probe_other_waiting":
    "コンテナーは実行中ですが、{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: 設定されたヘルスチェック。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。{hint}",
  "deploys.reason.probe_other_waiting_restarted":
    "コンテナーは実行中ですが、{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: 設定されたヘルスチェック。ライブネスチェックによってコンテナーはすでに {restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。{hint}",
  "deploys.reason.probe_other_failed":
    "コンテナーは実行中ですが、ロールアウトの制限時間内に {kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: 設定されたヘルスチェック。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。{hint}",
  "deploys.reason.probe_other_failed_restarted":
    "コンテナーは実行中ですが、ロールアウトの制限時間内に {kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: 設定されたヘルスチェック。ライブネスチェックによってコンテナーはすでに {restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。そのパスがサービス自身のポートで 2xx または 3xx のステータスを返すことを確認してください。{hint}",
  "deploys.reason.probe_open_port_waiting":
    "コンテナーは実行中ですが、{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: インスタンスで開いている任意のポートへの TCP 接続。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、プロセスが少なくとも 1 つのポートでリッスンしているかどうかだけを確認します。{hint}",
  "deploys.reason.probe_open_port_waiting_restarted":
    "コンテナーは実行中ですが、{kind} ヘルスチェックが成功していないため、ロールアウトは待機中です: インスタンスで開いている任意のポートへの TCP 接続。ライブネスチェックによってコンテナーはすでに {restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、プロセスが少なくとも 1 つのポートでリッスンしているかどうかだけを確認します。{hint}",
  "deploys.reason.probe_open_port_failed":
    "コンテナーは実行中ですが、ロールアウトの制限時間内に {kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: インスタンスで開いている任意のポートへの TCP 接続。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、プロセスが少なくとも 1 つのポートでリッスンしているかどうかだけを確認します。{hint}",
  "deploys.reason.probe_open_port_failed_restarted":
    "コンテナーは実行中ですが、ロールアウトの制限時間内に {kind} ヘルスチェックが一度も成功しなかったため、デプロイに失敗しました: インスタンスで開いている任意のポートへの TCP 接続。ライブネスチェックによってコンテナーはすでに {restarts} 回再起動されており、単に遅いのではなくチェックが失敗しています。ヘルスチェックパスが設定されていないため、チェックは TCP 接続となり、プロセスが少なくとも 1 つのポートでリッスンしているかどうかだけを確認します。{hint}",
  "deploys.reason.hint_image_default_port":
    " ポート {port} で TCP 接続を受け付けたものはありませんでした。イメージが TCP ポートを宣言していないため、これがデフォルトのポートです。サーバーは PORT ({port}) のポートで、ホスト 0.0.0.0 にバインドする必要があります。",
  "deploys.reason.hint_image_declared_ports":
    " ポート {port} で TCP 接続を受け付けたものはありませんでした。これはイメージが宣言した TCP ポート ({ports}) から選ばれたプライマリポートです。サーバーをそのいずれかのポートで 0.0.0.0 にバインドするか、環境変数 PORT をサーバーがリッスンしているポートに設定してください。",
  "deploys.reason.hint_web_image_declared_ports":
    " ポート {port} で TCP 接続を受け付けたものはありませんでした。これはイメージが宣言した TCP ポート ({ports}) から選ばれたプライマリポートです。サーバーは PORT ({env}) のポート、またはイメージが宣言したいずれかのポートで、ホスト 0.0.0.0 にバインドする必要があります。",
  "deploys.reason.hint_env_port_only":
    " ポート {port} で TCP 接続を受け付けたものはありませんでした。これはサービスの環境変数 PORT で設定されており、イメージは他の TCP ポートを宣言していません。サーバーをポート {port} で 0.0.0.0 にバインドするか、環境変数 PORT をサーバーがリッスンしているポートに設定してください。",
  "deploys.reason.hint_env_port_closed":
    " ポート {port} で TCP 接続を受け付けたものはありませんでした。これはサービスの環境変数 PORT で設定されています。サーバーをポート {port} でホスト 0.0.0.0 にバインドするか、環境変数 PORT をサーバーがリッスンしているポートに変更してください。",
  "deploys.reason.hint_last_result": " 最後の結果: {result}。",
  "deploys.reason.hint_configured_port_only":
    " ポート {port} で TCP 接続を受け付けたものはありませんでした。これはサービスに設定されたポートで、イメージは他の TCP ポートを宣言していません。サーバーをポート {port} で 0.0.0.0 にバインドするか、環境変数 PORT をサーバーがリッスンしているポートに設定してください。",
  "deploys.reason.hint_env_port_declared":
    " ポート {port} で TCP 接続を受け付けたものはありませんでした。これはサービスの環境変数 PORT で設定されており、イメージは TCP ポート ({ports}) を宣言しています。環境変数 PORT をサーバーがリッスンしているポートに変更するか、削除してイメージのポートを使用してください。",
  "deploys.reason.hint_configured_port_declared":
    " ポート {port} で TCP 接続を受け付けたものはありませんでした。これはサービスに設定されたポートで、イメージは TCP ポート ({ports}) を宣言しています。環境変数 PORT をサーバーがリッスンしているポートに設定してください。",
  "deploys.reason.hint_background_worker":
    " サービスがどのポートでもトラフィックを受信する必要がない場合は、代わりに Background Worker を作成してください。",
  "deploys.reason.hint_no_http_discovered":
    " 起動時の検出で HTTP に応答したポートはありませんでした。",
  "deploys.reason.hint_listening":
    " プロセスはポート {port} でリッスンしています。",
  "deploys.reason.hint_listening_adopted":
    " プロセスはポート {port} でリッスンしており、サービスはこのポートを使用するようになりました。",
  "deploys.reason.hint_listening_ports":
    " プロセスはポート {port} ではなく、ポート {ports} でリッスンしています。環境変数 PORT を、HTTP を提供するポートに設定してください。",
  "deploys.reason.hint_listening_primary":
    " プロセスはポート {port} でリッスンしており、サービスはこのポートをプライマリポートとして使用するようになりました。",
  "deploys.reason.hint_no_open_port":
    " インスタンスで開いているポートが検出されませんでした。サーバーは PORT ({port}) のポートで、ホスト 0.0.0.0 にバインドする必要があります。",
  "deploys.reason.hint_no_open_port_before":
    " インスタンスで開いているポートが検出されませんでした。サーバーは PORT ({port}) のポートで、ホスト 0.0.0.0 にバインドする必要があります。以前はポート {previous} でリッスンしていました。",
  "deploys.reason.hint_no_open_service_port":
    " インスタンスで開いているポートが検出されませんでした。サーバーはサービスのポート ({port}) で、ホスト 0.0.0.0 にバインドする必要があります。",
  "deploys.reason.hint_no_open_port_localhost":
    " 0.0.0.0 で開いているポートは検出されませんでしたが、localhost でポートが開いています ({ports})。サーバーは PORT ({port}) のポートで、ホスト 0.0.0.0 にバインドする必要があります。",
  "deploys.reason.hint_no_open_http_port":
    " 0.0.0.0 でポートが開いています ({ports}) が、どれも HTTP に応答しません。サーバーは PORT ({port}) のポートで HTTP を提供する必要があります。サービスが公開 HTTP トラフィックを受信する必要がない場合は、代わりに Private Service を作成してください。",
  "deploys.reason.hint_reserved_port":
    " プロセスは予約ポート {reserved} で HTTP を提供しています。代わりに PORT ({port}) のポートで 0.0.0.0 にサーバーをバインドしてください。予約ポートは 18012、18013、19099 です。",
  "deploys.reason.hint_crash_port_bind":
    " クラッシュの原因がポートのバインドの場合: プロセスは $PORT ({port}) でリッスンする必要があります。",
  "deploys.reason.hint_early_exit_port":
    " サーバーは SIGTERM を受け取るまで $PORT ({port}) でリッスンし続ける必要があります。",
  "deploys.reason.queued_build_limit":
    "{noun}では同時ビルドが {active}/{limit} 件実行中です。空きスロットを待機しています",
  "deploys.reason.queued_cluster_full":
    "クラスターのビルド容量が上限に達しています。空きスロットを待機しています",
  "deploys.reason.queued_slot_taken":
    "同時ディスパッチにより最後のビルドスロットが使用されました。空きスロットを待機しています",
  "deploys.reason.queued_database":
    "ビルド前に、リンクされたデータベース {database} が利用可能になるのを待機しています",
  "deploys.reason.queued_key_value":
    "ビルド前に、リンクされた Key Value {keyvalue} が利用可能になるのを待機しています",
  "deploys.reason.queued_service":
    "ビルド前に、リンクされたサービス {service} が稼働するのを待機しています",
  "deploys.reason.queued_datastore":
    "ビルド前に、リンクされたデータストアの接続情報を待機しています",
  "deploys.reason.waiting_database":
    "リンクされたデータベース {database} が利用可能になるのを待機しています",
  "deploys.reason.waiting_key_value":
    "リンクされた Key Value {keyvalue} が利用可能になるのを待機しています",
  "deploys.reason.waiting_service":
    "リンクされたサービス {service} が稼働するのを待機しています",
  "deploys.reason.queued_build_credential":
    "レジストリがこのアプリのビルド認証情報を受け付けるのを待機しています",
  "deploys.reason.queued_pull_credential":
    "レジストリがこのアプリのプル認証情報を受け付けるのを待機しています",
  "deploys.reason.queued_capacity": "ビルド容量を待機しています: {detail}",
  "deploys.reason.queued_capacity_pod":
    "ビルド容量を待機しています: ビルドジョブをディスパッチしました。ビルド Pod が作成されるのを待機しています",
  "deploys.reason.queued_capacity_no_node":
    "ビルド容量を待機しています: 空きのあるビルドノードがまだありません",
  "deploys.reason.queued_capacity_short":
    "ビルド容量を待機しています: 空きのあるビルドノードがまだありません ({resources} の空きが不足しています)",
  "deploys.reasonParam.kind.startup": "スタートアップ",
  "deploys.reasonParam.kind.readiness": "レディネス",
  "deploys.reasonParam.noun.workspace": "ワークスペース",
  "deploys.reasonWait.duration": "{units}",
  "deploys.reasonWait.hours": "{hours} 時間",
  "deploys.reasonWait.minutes": "{minutes} 分",
  "deploys.reasonWait.seconds": "{seconds} 秒",
  "deploys.factBuild": "ビルド",
  "deploys.factBuildSource": "ビルドソース",
  "deploys.buildIdLabel": "ビルド ID",
  "deploys.buildIdCopied": "ビルド ID をコピーしました",
  "deploys.buildIdCopyFailed": "ビルド ID をコピーできませんでした",
  "deploys.buildSourceIdLabel": "ビルドソース ID",
  "deploys.buildSourceIdCopyFailed": "ビルドソース ID をコピーできませんでした",
  "deploys.noticesTitle": "お知らせ",
  "deploys.noticeTroubleshoot":
    "デプロイのよくあるトラブルシューティング方法は{link}をご覧ください。",
  "deploys.noticeTroubleshootLink": "ドキュメント",
  "deploys.noticeRebuildSource":
    "このデプロイのビルドは、ビルドソース {source} のものです。",
  "deploys.noticeRebuildBody":
    "最新のコミットを再ビルドして、このサービスと他の連携サービスにデプロイします。",
  "deploys.noticeBuildCacheCleared": "ビルドキャッシュを消去しました",
  "deploys.noticeFreePlan": "無料のコンピュートプランに変更しました",
  "deploys.noticeMaintenance":
    "bex はプラットフォームの信頼性を保つため、ダウンタイムのないメンテナンスを定期的に行っています。",
  "deploys.noticeRolledBackTo": "{deploy} にロールバックしました",
  "deploys.noticeBuildGone":
    "このビルドはもう存在しないため、ロールバックできません。",
  "deploys.noticeSettingsGone":
    "このデプロイの環境変数、シークレットファイル、コマンドはもう保存されていないため、ロールバックできません。",
  "deploys.noticeSyncedFrom": "{blueprint} から同期しました",
  "deploys.noticeCanceledByYou": "あなたがキャンセル",
  "deploys.noticeCanceledByYouViaApi": "あなたが API 経由でキャンセル",
  "deploys.noticeCanceledBy": "{user} がキャンセル",
  "deploys.noticeCanceledByViaApi": "{user} が API 経由でキャンセル",
  "deploys.noticeInProgress": "{deploy}が進行中です",
  "deploys.noticeAnotherDeploy": "別のデプロイ",
  "deploys.noticeCancelPolicy":
    "新しいデプロイの開始時に実行中のデプロイがキャンセルされないようにするには、{policy}を変更してください。",
  "deploys.noticeQueuePolicy":
    "デプロイが待機しないようにするには、{policy}を変更してください。",
  "deploys.noticePolicyLink": "重複デプロイポリシー",
  "deploys.noticeHealthWaiting":
    "内部の{link}が成功のレスポンスコードを返すのを待っています",
  "deploys.noticeHealthWaitingAt":
    "内部の{link}が成功のレスポンスコードを返すのを待っています: {address}",
  "deploys.noticeHealthTimedOut":
    "内部の{link}が成功のレスポンスコードを返すのを待ちましたが、タイムアウトしました",
  "deploys.noticeHealthTimedOutAt":
    "内部の{link}が成功のレスポンスコードを返すのを待ちましたが、タイムアウトしました: {address}",
  "deploys.noticeHealthLink": "ヘルスチェック",
  "deploys.reservedPortWarning":
    "サービスがポート {port} で待ち受けている可能性があります。このポートは{link}の予約ポートです。予約ポート ({ports}) 以外のポートで待ち受けるようにサービスを設定してください。",
  "deploys.reservedPortWarningLink": "無料のコンピュートプラン",
  "deploys.rollbackTitle": "ロールバックの確認",
  "deploys.rollbackLead": "ロールバックすると、一部の設定変更が元に戻ります。",
  "deploys.rollbackLearnMore": "詳細を見る",
  "deploys.rollbackLoading": "設定の変更を読み込んでいます",
  "deploys.rollbackUnavailable":
    "現在公開中のデプロイの設定を読み込めませんでした。このデプロイにロールバックすると、予期しない設定変更が発生する可能性があります。",
  "deploys.rollbackNoChanges": "このデプロイ以降、設定の変更はありません。",
  "deploys.rollbackRowStartCommand": "開始コマンド",
  "deploys.rollbackRowPreDeployCommand": "プレデプロイコマンド",
  "deploys.rollbackRowDockerCommand": "Docker コマンド",
  "deploys.rollbackRowHealthCheckPath": "ヘルスチェックパス",
  "deploys.rollbackRowInstances": "インスタンス",
  "deploys.rollbackRowEnvVars": "環境変数",
  "deploys.rollbackRowEnvGroup": "環境グループ",
  "deploys.rollbackRowSecretFiles": "シークレットファイル",
  "deploys.rollbackRowPlan": "プラン",
  "deploys.rollbackNone": "なし",
  "deploys.rollbackChange": "設定の変更",
  "deploys.rollbackRemoved": "削除",
  "deploys.rollbackAdded": "追加",
  "deploys.rollbackEnvKey": "キー",
  "deploys.rollbackEnvValue": "値",
  "deploys.rollbackSecretFileAdded":
    "シークレットファイル {name} はこのデプロイの後に追加されました。ロールバックではこのファイルは無視されます。",
  "deploys.rollbackSecretFileDeleted":
    "シークレットファイル {name} はこのデプロイの後に削除されました。ロールバックによりファイルが復元されます。",
  "deploys.rollbackSecretFileChanged":
    "シークレットファイル {name} はこのデプロイの後に変更されました。ロールバックにより元の内容に戻ります。",
  "deploys.rollbackGroupUnlink":
    "このデプロイの後にサービスに追加された環境グループ {name} は、ロールバックによりリンクが解除されます。",
  "deploys.rollbackGroupLink":
    "このデプロイの後にサービスから削除された環境グループ {name} は、ロールバックにより再びリンクされます。",
  "deploys.rollbackGroupDeleted_other":
    "このデプロイにリンクされていた {n} 個の環境グループは、その後削除されています。復元することはできません。",
  "deploys.rollbackGroupCurrentValues":
    "ロールバックでは、このデプロイにリンクされている環境グループの現在のキーと値が使用されます。",
  "deploys.rollbackStaticGroupNotUse":
    "このビルドの後にサイトに追加された環境グループ {name} は、ロールバックでは使用されません。",
  "deploys.rollbackStaticGroupUse":
    "このビルドの後にサイトから削除された環境グループ {name} は、ロールバックで使用されます。",
  "deploys.rollbackStaticGroupDeleted_other":
    "このビルドで使用された {n} 個の環境グループは、その後削除されています。ロールバックでは元の値が使用されます。",
  "deploys.rollbackStaticGroupOriginalValues":
    "ロールバックでは、このビルドで使用された環境グループの元の値が使用されます。",
  "deploys.rollbackPlanWarning":
    "現在のプランは、このデプロイで当初使用されていたプランよりも CPU とメモリの割り当てが少なくなっています。ロールバックを成功させるには、別のプランに変更する必要がある場合があります。",
  "deploys.rollbackStaticNotice": "{what}への変更はロールバックされません。",
  "deploys.rollbackStaticNoticeWhat": "リダイレクト、リライト、ヘッダー",
  "deploys.rollbackAutoDeployTitle": "自動デプロイ",
  "deploys.rollbackAutoDeployBody":
    "意図しないデプロイを防ぐため、このサービスでは無効になります。",
  "deploys.rollbackConfirm": "このデプロイにロールバック",
  "deploys.rollbackCancel": "キャンセル",
  "deploys.rollbackErrorTitle": "エラー:",
};

export default jaDeploys;
