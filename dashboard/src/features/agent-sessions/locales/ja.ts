const jaAgentSessions: Record<string, string> = {
  "agentSessions.pageTitle": "エージェントセッション",
  "agentSessions.colTask": "タスク",
  "agentSessions.colPhase": "フェーズ",
  "agentSessions.colPr": "PR",
  "agentSessions.colCreated": "作成",
  "agentSessions.prBadge": "#{number}",
  "agentSessions.prState.open": "オープン",
  "agentSessions.prState.merged": "マージ済み",
  "agentSessions.prState.closed": "クローズ",
  "agentSessions.prAutoMerge": "自動マージ",
  "agentSessions.prMergeQueued": "マージキュー内",
  "agentSessions.prMergeQueuedHint":
    "マージキュー内: 先頭に来ると GitHub がマージします。",
  "agentSessions.prAutoMergeEnabledBy": "{login} が自動マージを有効化",
  "agentSessions.prAutoMergeEnabled": "自動マージ有効",
  "agentSessions.prAutoMergeHint":
    "必須のレビューとチェックが通ると GitHub がマージします。",
  "agentSessions.prAutoMergeMethod.merge": "マージコミットを作成",
  "agentSessions.prAutoMergeMethod.squash": "スカッシュしてマージ",
  "agentSessions.prAutoMergeMethod.rebase": "リベースしてマージ",
  "agentSessions.prStateFilter": "プルリクエストの状態で絞り込み",
  "agentSessions.prStateFilterAny": "すべて",
  "agentSessions.errorTitle": "セッションを読み込めませんでした。",
  "agentSessions.retry": "再試行",
  "agentSessions.emptyBody": "開始したセッションがここに表示されます。",
  "agentSessions.emptyArchivedTitle": "アーカイブ済みのセッションはありません",
  "agentSessions.emptyArchivedBody":
    "アーカイブしたセッションがここに表示されます。",
  "agentSessions.emptyFilteredTitle": "一致するセッションはありません",
  "agentSessions.emptyFilteredBody":
    "別のフェーズを試すか、フィルターをクリアしてください。",
  "agentSessions.clearFilters": "フィルターをクリア",
  "agentSessions.phase.creating": "作成中",
  "agentSessions.phase.running": "実行中",
  "agentSessions.phase.resuming": "再開中",
  "agentSessions.phase.redispatching": "再ディスパッチ中",
  "agentSessions.phase.completed": "完了",
  "agentSessions.phase.failed": "失敗",
  "agentSessions.phase.canceling": "キャンセル中",
  "agentSessions.phase.canceled": "キャンセル済み",
  "agentSessions.taskLabel": "タスク",
  "agentSessions.taskPlaceholder": "コーディングタスクを入力…",
  "agentSessions.mentionButton": "リポジトリまたはセッションを追加",
  "agentSessions.repoChip": "リポジトリ {repo}",
  "agentSessions.keyboardHint": "Enter で開始 · Shift+Enter で改行",
  "agentSessions.connectGitHubTitle": "開始するには GitHub を接続してください",
  "agentSessions.connectGitHubBody":
    "クラウドエージェントには、接続済みの GitHub リポジトリが必要です。このワークスペースに GitHub App を接続してから、ここに戻ってセッションを開始してください。",
  "agentSessions.connectGitHubSettings": "GitHub の設定",
  "agentSessions.exampleFixTests":
    "失敗しているテストを修正して、ドラフトの PR を作成する",
  "agentSessions.exampleAddReadme":
    "プロジェクトの実行方法を説明する README を追加する",
  "agentSessions.mentionCategoryRepos": "リポジトリ",
  "agentSessions.mentionCategoryReposDesc":
    "接続済みの GitHub リポジトリにセッションの対象を限定します",
  "agentSessions.mentionCategorySessions": "セッション",
  "agentSessions.mentionCategorySessionsDesc":
    "以前のエージェントセッションをコンテキストとして参照します",
  "agentSessions.mentionNoResults": "一致するものはありません",
  "agentSessions.mentionReposEmpty":
    "リポジトリはまだありません。GitHub アカウントを接続するか、bex GitHub App にリポジトリへのアクセスを許可してください。",
  "agentSessions.mentionSessionsEmpty": "セッションはまだありません",
  "agentSessions.mentionConnected": "GitHub App 経由で接続済み",
  "agentSessions.mentionDefaultBranch": "デフォルトブランチ: {branch}",
  "agentSessions.agentLabel": "エージェント",
  "agentSessions.modelLabel": "モデル",
  "agentSessions.modelDefaultOption": "{model}（デフォルト）",
  "agentSessions.modelFixed": "このエージェントは常に {model} を使用します",
  "agentSessions.metaModel": "モデル: {model}",
  "agentSessions.sandboxLabel": "サンドボックス",
  "agentSessions.sandboxSize": "CPU {cpu} コア、メモリ {memory} GB",
  "agentSessions.sandboxOption": "{name} · {size}",
  "agentSessions.sandboxDefaultOption": "{template}（デフォルト）",
  "agentSessions.sandboxWorkspaceDefault":
    "ワークスペースのデフォルト（{template}）",
  "agentSessions.metaSandbox": "サンドボックス: {template}",
  "agentSessions.githubCliInherit": "継承",
  "agentSessions.githubCliInheritOn": "継承（オン）",
  "agentSessions.githubCliInheritOff": "継承（オフ）",
  "agentSessions.githubCliOn": "オン",
  "agentSessions.githubCliOff": "オフ",
  "agentSessions.githubCliOnMandatory":
    "このワークスペースでは GitHub CLI のオフが必須のため、選択できません。",
  "agentSessions.githubCliAdminOnly":
    "これを変更できるのはワークスペースの管理者のみです。",
  "agentSessions.githubCliTitle": "このセッションの GitHub CLI: {choice}",
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED":
    "このワークスペースでは GitHub CLI のオフが必須のため、セッションで gh をオンにすることはできません。「オフ」または「継承」を選んでください。",
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED_adminRequired":
    "セッションの GitHub CLI を選べるのはワークスペースの管理者のみです。「継承」を選んでください。",
  "agentSessions.agent.claude": "Claude",
  "agentSessions.agent.gemini": "Gemini",
  "agentSessions.agent.codex": "Codex",
  "agentSessions.agent.muse": "Muse Code",
  "agentSessions.agent.deepseek": "DeepSeek Harness",
  "agentSessions.submit": "セッションを開始",
  "agentSessions.submitting": "開始中…",
  "agentSessions.unavailableTitle":
    "エージェントセッションが設定されていません",
  "agentSessions.unavailableBody":
    "このプラットフォームでは、クラウドエージェントセッションが有効になっていません。運用担当者にエージェントセッションゲートウェイの設定を依頼してください。",
  "agentSessions.dependencyUnavailableTitle":
    "エージェントセッションは一時的に利用できません",
  "agentSessions.dependencyUnavailableBody":
    "プラットフォームの依存先で問題が発生しています。設定は変更されていません。しばらく待ってから、もう一度お試しください。",
  "agentSessions.modelKeyMissingTitle":
    "先にモデルプロバイダーのキーを追加してください",
  "agentSessions.modelKeyMissingBody":
    "このワークスペースにはまだモデルへのアクセスがありません。ワークスペースの管理者が、設定 → エージェントでワークスペース独自のモデルプロバイダーのキーを追加してから、ここに戻ってください。",
  "agentSessions.modelKeyMissingAction": "設定 → エージェントを開く",
  "agentSessions.createErrorTitle": "セッションを開始できませんでした",
  "agentSessions.detailTitle": "セッション",
  "agentSessions.untitled": "無題のセッション",
  "agentSessions.backToList": "すべてのセッション",
  "agentSessions.detailErrorTitle": "このセッションを読み込めませんでした",
  "agentSessions.failureTitle": "セッションが失敗しました",
  "agentSessions.deliveryNoteTitle": "変更が完全には反映されていません",
  "agentSessions.deliveryNoteHint":
    "フォローアップのメッセージを送り、コミット、プッシュ、プルリクエストの更新を最後まで行うようエージェントに依頼してください。",
  "agentSessions.failureReasonFallback": "セッションを開始できませんでした。",
  "agentSessions.failureRetry": "再試行",
  "agentSessions.failureRetrying": "再試行中…",
  "agentSessions.capacityFailureTitle": "サンドボックスの容量が不足しています",
  "agentSessions.capacityFailureBody":
    "このワークスペースは、プランの同時サンドボックス数の上限に達しました。同時に多く実行するにはプランをアップグレードするか、アイドル状態のセッションを停止して再試行してください。",
  "agentSessions.upgradePlan": "プランをアップグレード",
  "agentSessions.failureCause.pool_full":
    "空きのあるサンドボックスマシンがありませんでした",
  "agentSessions.failureCause.image_pull":
    "サンドボックスのイメージを取得できませんでした",
  "agentSessions.failureCause.runtime":
    "サンドボックスのランタイムが起動できませんでした",
  "agentSessions.failureCause.quota":
    "ワークスペースのサンドボックスのクォータで拒否されました",
  "agentSessions.failureCause.unknown": "プラットフォームの問題",
  "agentSessions.failureCause.turn_timeout": "ターンが最長実行時間に達しました",
  "agentSessions.failureCause.no_progress":
    "エージェントの処理が進まなくなりました",
  "agentSessions.failureCause.tool_call_timeout":
    "1 回のツール呼び出しに時間がかかりすぎました",
  "agentSessions.failureCause.max_tokens":
    "モデルの応答が出力の上限に達しました",
  "agentSessions.failureCause.max_turn_requests":
    "エージェントがモデルへのリクエスト数の上限に達しました",
  "agentSessions.failureCause.model_request_size":
    "会話が 1 回のモデルリクエストの上限サイズを超えました",
  "agentSessions.failureCause.model_concurrency":
    "モデルへの同時リクエストが多すぎます",
  "agentSessions.failureCause.session_model_requests":
    "セッションがモデルへのリクエスト数の上限に達しました",
  "agentSessions.failureCause.workspace_model_requests":
    "ワークスペースがモデルへのリクエスト数の上限に達しました",
  "agentSessions.provisioning": "サンドボックスを起動しています…",
  "agentSessions.metaDuration": "所要時間 {duration}",
  "agentSessions.metaTurns_other": "{count} ターン",
  "agentSessions.cancel": "キャンセル",
  "agentSessions.cancelDisabledCanceling": "すでにキャンセル中です。",
  "agentSessions.canceling": "キャンセル中…",
  "agentSessions.cancelSuccess": "セッションをキャンセルしています…",
  "agentSessions.cancelConfirmTitle": "このセッションをキャンセルしますか？",
  "agentSessions.cancelConfirmBody":
    "エージェントが停止します。ブランチにすでにプッシュされたコミットと PR は保持されます。",
  "agentSessions.cancelConfirmDismiss": "実行を続ける",
  "agentSessions.cancelConfirmProceed": "セッションをキャンセル",
  "agentSessions.stopTurn": "ターンを停止",
  "agentSessions.stoppingTurn": "停止中…",
  "agentSessions.stopTurnHint":
    "実行中のターンだけを終了します。セッションは開いたままで、キュー内のメッセージの順序も保たれます。ショートカット: Ctrl/Cmd+Shift+Backspace。",
  "agentSessions.stopTurnStarting":
    "ターンはまだ開始中です。実行が始まってから停止できます。",
  "agentSessions.stopTurnSuccess":
    "ターンを停止しています。数秒以内に終了します。",
  "agentSessions.steerErrorTitle": "送信できませんでした",
  "agentSessions.steerPlaceholderIdle":
    "フォローアップの指示を送ると、同じブランチで新しいターンが始まります。",
  "agentSessions.steerPlaceholderQueue":
    "メッセージをキューに追加します。現在のターンが終わると実行されます。",
  "agentSessions.steerHintIdle":
    "このセッションはアイドル状態です。メッセージを送ると、同じブランチの新しいサンドボックスで会話が続きます。",
  "agentSessions.steerHintQueue":
    "エージェントが作業中です。メッセージはキューに追加され、このターンが終わると独立したターンとして実行されます。",
  "agentSessions.steerDisabledCanceling":
    "このセッションはキャンセル中です。すでにプッシュされた作業は保持されます。",
  "agentSessions.steerDisabledCanceled":
    "このセッションはキャンセルされました。",
  "agentSessions.steerDisabledStream":
    "会話ストリームを利用できないため、ライブでの誘導は一時停止中です。",
  "agentSessions.steerSubmit": "送信",
  "agentSessions.steerSending": "送信中…",
  "agentSessions.steerSuccess":
    "送信しました。新しいターンを再ディスパッチしています。",
  "agentSessions.steerQueued":
    "キューに追加しました。現在のターンが終わると実行されます。",
  "agentSessions.queueRegion": "キュー内のメッセージ",
  "agentSessions.queueTitle_other": "キュー内のメッセージ {count} 件",
  "agentSessions.queueHint":
    "現在のターンの後、この順序で 1 件ずつ実行されます。",
  "agentSessions.queuePosition": "キューの {position} 番目",
  "agentSessions.queueAttachments_other": "添付ファイル {count} 件",
  "agentSessions.queueBlocked":
    "まだ開始できません: {reason}。自動的に再試行されます。",
  "agentSessions.queueModel": "セッションを {model} に切り替えます",
  "agentSessions.queueSendNow": "今すぐ送信",
  "agentSessions.queueMoveUp": "上へ移動",
  "agentSessions.queueMoveDown": "下へ移動",
  "agentSessions.queueEdit": "編集",
  "agentSessions.queueRemove": "削除",
  "agentSessions.queueEditLabel": "キュー内のメッセージを編集",
  "agentSessions.queueEditSave": "保存",
  "agentSessions.queueEditSaveSendNow": "保存して今すぐ送信",
  "agentSessions.queueEditDiscard": "破棄",
  "agentSessions.queueEditHint":
    "Enter で保存、Shift+Enter で改行、Ctrl/Cmd+Enter で保存して今すぐ送信、Esc で破棄します。",
  "agentSessions.queueSendNowStopping":
    "現在のターンを停止しています。このメッセージが次に実行されます。",
  "agentSessions.queueSendNowNext": "このメッセージが次に実行されます。",
  "agentSessions.errors.AGENT_SESSION_INPUT_INVALID":
    "入力が無効です。リポジトリ、ブランチ、タスクを確認して、もう一度お試しください。",
  "agentSessions.errors.AGENT_SESSION_ID_INVALID":
    "そのセッション ID は無効です。",
  "agentSessions.errors.AGENT_SESSION_NOT_FOUND":
    "そのセッションはすでに存在しません。",
  "agentSessions.errors.AGENT_SESSION_CONFLICT":
    "このセッションは別の操作を処理中です。しばらくしてからもう一度お試しください。",
  "agentSessions.errors.AGENT_SESSION_BRANCH_IN_USE":
    "別のセッションがすでにこのブランチで作業しています。そのセッションにメッセージを送るか、別の bex-agent/ ブランチを使用してください。",
  "agentSessions.errors.AGENT_SESSION_FORK_REVIEW":
    "このセッションはフォークのプルリクエストをレビューするため、メッセージを受け付けません。もう一度レビューするには、プルリクエストに /bex review とコメントしてください。",
  "agentSessions.errors.AGENT_SESSION_NOT_STEERABLE":
    "このセッションは現在のフェーズ（{phase}）では誘導できません。",
  "agentSessions.errors.AGENT_SESSION_NOT_RESUMABLE":
    "このセッションは現在のフェーズ（{phase}）では再開できません。",
  "agentSessions.errors.AGENT_SESSION_NOT_ATTACHABLE":
    "このセッションは現在のフェーズ（{phase}）ではアタッチできません。",
  "agentSessions.errors.AGENT_SESSION_TURN_IN_FLIGHT":
    "すでにターンが実行中です。別のメッセージを送る前に、終了するまでお待ちください。",
  "agentSessions.errors.AGENT_SESSION_QUEUE_FULL":
    "このセッションにはすでに {max} 件のメッセージがキューに入っています。1 件が実行されるのを待つか、1 件削除してから、もう一度送信してください。",
  "agentSessions.errors.AGENT_SESSION_QUEUE_INLINE_SECRETS":
    "インラインのシークレットを含むメッセージは、その値が保存されないため、キューで待機できません。セッションがアイドル状態のときに送信するか、ワークスペースのシークレットを使用してください。",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_DISPATCHED":
    "そのメッセージはすでに実行が始まっているため、変更できません。",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_NOT_FOUND":
    "そのメッセージはすでにキューにありません。",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_ATTACHMENTS_OWNED":
    "このメッセージには送信者の添付ファイルが含まれているため、編集できるのは送信者のみです。移動と削除は引き続き可能です。",
  "agentSessions.errors.AGENT_SESSION_NO_TURN_RUNNING":
    "実行中のターンがないため、停止するものがありません。",
  "agentSessions.errors.AGENT_SESSION_TURN_STARTING":
    "ターンはまだ開始中のため、まだ停止できません。数秒後にもう一度お試しください。",
  "agentSessions.errors.AGENT_SESSION_MODEL_ENDPOINT_INVALID":
    "モデルのエンドポイントは有効な HTTPS URL にしてください。",
  "agentSessions.errors.AGENT_SESSION_MODEL_NOT_OFFERED":
    "このワークスペースのプラットフォームモデルでは {model} を利用できません。モデル一覧から選んでください。",
  "agentSessions.errors.AGENT_SESSION_REPO_NOT_CONNECTED":
    "このリポジトリはこのワークスペースに接続されていません。アカウント設定 → 連携で、リポジトリの GitHub アカウントを接続するか、bex の GitHub App にアクセスを許可してください。公開リポジトリの場合は、リポジトリを指定せずに開始し、エージェントにクローンを依頼することもできます。",
  "agentSessions.errors.AGENT_SESSION_MODEL_PINNED":
    "このエージェントは {pinnedModel} のみを使用します。",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID":
    "下り通信の許可リストのエントリ「{entry}」は無効です: {reason}",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID_unnamed":
    "下り通信の許可リストのエントリが無効です: {reason}",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_IMMUTABLE":
    "下り通信の許可リストは、セッションの開始後に変更できません。",
  "agentSessions.errors.AGENT_SESSION_EGRESS_PHASE_INVALID":
    "このセッションの現在のフェーズでは、下り通信の許可リストを設定できません。",
  "agentSessions.conversationLoading": "会話を読み込み中…",
  "agentSessions.conversationConnecting": "セッションストリームに接続中…",
  "agentSessions.conversationNotStarted":
    "サンドボックスの準備ができると、会話が表示されます。",
  "agentSessions.conversationEmpty": "会話はまだありません。",
  "agentSessions.turnInterrupted": "ターン {turn} は完了前に中断されました。",
  "agentSessions.turnRetentionSaving":
    "次のメッセージで続きから再開できるよう、変更を保存しています。",
  "agentSessions.turnRetentionKept": "変更は {time} まで保持されます。",
  "agentSessions.turnRetentionKeptNoTime":
    "変更は次のメッセージのために保持されています。",
  "agentSessions.turnRetentionContinued":
    "次のメッセージは、これらの変更から再開されました。",
  "agentSessions.turnRetentionLostExpired":
    "保持されていたサンドボックスの期限が切れ、プッシュされていない変更は失われました。",
  "agentSessions.turnRetentionLostStorageFull":
    "ワークスペースのサンドボックスのストレージが満杯だったため、プッシュされていない変更は保持されませんでした。",
  "agentSessions.turnRetentionLostSaveFailed":
    "プッシュされていない変更を保存できず、失われました。",
  "agentSessions.turnRetentionLostEditorOpen":
    "サンドボックスでエディターが開かれていたため、プッシュされていない変更は保持されませんでした。",
  "agentSessions.turnRetentionLostNotRestored":
    "プッシュされていない変更を復元できなかったため、次のメッセージは新しいチェックアウトから始まりました。",
  "agentSessions.turnRetentionLost": "プッシュされていない変更は失われました。",
  "agentSessions.turnRetentionLostSandboxLost":
    "ターンが失敗し、サンドボックスがなくなったため、プッシュされていない変更は失われました。",
  "agentSessions.turnStakeCommits_other":
    "プッシュされていないコミット {count} 件",
  "agentSessions.turnStakeChanges": "コミットされていない変更",
  "agentSessions.turnError": "ターン {turn} が失敗しました",
  "agentSessions.continuitySessionLoad":
    "エージェントは、復元された会話の状態で再開しました。",
  "agentSessions.continuityReprime":
    "エージェントが再起動しました。セッション履歴からコンテキストを再構築しました。",
  "agentSessions.continuityTaskRedelivery":
    "エージェントが再起動しました。元のタスクが再送されました。",
  "agentSessions.conversationEndedEmpty":
    "このセッションは、会話が記録される前に終了しました。",
  "agentSessions.conversationEnded": "セッションが終了しました。",
  "agentSessions.conversationIncomplete":
    "アシスタントの出力の一部を保存できませんでした",
  "agentSessions.conversationUnavailable":
    "現在、会話ストリームを利用できません。",
  "agentSessions.conversationUnavailableTerminal":
    "このセッションの会話トランスクリプトは利用できません。",
  "agentSessions.groupThought": "思考",
  "agentSessions.groupPlan": "プラン",
  "agentSessions.planStepDone": "完了：",
  "agentSessions.planStepRunning": "実行中：",
  "agentSessions.planStepPending": "未完了：",
  "agentSessions.groupTerminal": "ターミナル",
  "agentSessions.groupDiff": "差分",
  "agentSessions.terminalNoOutput": "（出力なし）",
  "agentSessions.toolStateRunning": "実行中",
  "agentSessions.toolStateDone": "完了",
  "agentSessions.toolStateDenied": "拒否",
  "agentSessions.toolStateInterrupted": "中断",
  "agentSessions.toolStateError": "失敗",
  "agentSessions.activityEdited_other": "{count} 個のファイルを編集",
  "agentSessions.activityRan_other": "{count} 個のコマンドを実行",
  "agentSessions.activityRead_other": "{count} 個のファイルを読み取り",
  "agentSessions.activitySearched_other": "{count} 回検索",
  "agentSessions.activitySubagents_other": "{count} 個のサブエージェントを実行",
  "agentSessions.activityTools_other": "{count} 個のツールを使用",
  "agentSessions.activityThought_other": "{count} 回思考",
  "agentSessions.activityThinking": "思考中…",
  "agentSessions.activityFailed_other": "{count} 件失敗",
  "agentSessions.outputClipped_other": "{formatted} 文字を省略",
  "agentSessions.showFullOutput": "出力全体を表示",
  "agentSessions.hideFullOutput": "出力全体を非表示",
  "agentSessions.fullOutputNotRetained": "出力全体は保持されていません",
  "agentSessions.fullOutputLoading": "出力全体を読み込み中…",
  "agentSessions.fullOutputError": "出力全体を読み込めませんでした。",
  "agentSessions.fullOutputCopy": "出力全体をコピー",
  "agentSessions.fullOutputCopied": "出力全体をコピーしました",
  "agentSessions.fullOutputCopyError": "出力全体をコピーできませんでした",
  "agentSessions.conversationPartial": "会話は一部のみ読み込まれました。",
  "agentSessions.liveStatus": "エージェントのステータス",
  "agentSessions.scrollToBottom": "最新へスクロール",
  "agentSessions.recentSessions": "最近",
  "agentSessions.sidebarEmpty": "セッションはまだありません",
  "agentSessions.sidebarLabel": "エージェントセッション",
  "agentSessions.sidebarSearch": "セッションを検索",
  "agentSessions.sidebarSearchPlaceholder": "セッションを検索…",
  "agentSessions.sidebarNoMatches": "一致するセッションはありません",
  "agentSessions.statusPhrase.prReady": "PR の準備ができました",
  "agentSessions.statusPhrase.working": "作業中…",
  "agentSessions.statusPhrase.waitingForSandbox":
    "サンドボックスマシンを待っています",
  "agentSessions.menuMore": "その他の操作",
  "agentSessions.openPr": "プルリクエストを開く",
  "agentSessions.connect": "接続",
  "agentSessions.openInZed": "Zed で開く",
  "agentSessions.openInZedHint":
    "SSH 経由でサンドボックスの /workspace を開きます。Zed エディターが必要です。閉じたサンドボックスは接続すると起動します。",
  "agentSessions.connectSSH": "SSH",
  "agentSessions.sshCopy": "SSH コマンドをコピー",
  "agentSessions.sshCopied": "SSH コマンドをコピーしました",
  "agentSessions.sshCopyError": "コピーできませんでした",
  "agentSessions.groupThoughtFor": "{duration} 思考",
  "agentSessions.terminalStatus.completed": "エージェントが完了しました",
  "agentSessions.terminalStatus.failed": "セッションはエラーで終了しました",
  "agentSessions.terminalStatus.canceled": "セッションはキャンセルされました",
  "agentSessions.tagsLabel": "タグ",
  "agentSessions.filterByTag": "タグ {tag} のセッションを表示",
  "agentSessions.filterTagged": "タグ: {tag}",
  "agentSessions.archive": "アーカイブ",
  "agentSessions.unarchive": "アーカイブ解除",
  "agentSessions.archiveSuccess": "セッションをアーカイブしました",
  "agentSessions.undoArchive": "元に戻す",
  "agentSessions.unarchiveSuccess": "セッションのアーカイブを解除しました",
  "agentSessions.archivedBadge": "アーカイブ済み",
  "agentSessions.startedFromSnapshot": "スナップショットから開始",
  "agentSessions.startedFromSnapshotTitle":
    "最新のターンは、セットアップ手順を実行済みの環境ビルド {id} から開始されました。",
  "agentSessions.delete": "削除",
  "agentSessions.deleting": "削除中…",
  "agentSessions.deleteSuccess": "セッションを削除しました",
  "agentSessions.deleteConfirmTitle": "このセッションを削除しますか？",
  "agentSessions.deleteConfirmBody":
    "セッションの記録と会話のトランスクリプトが完全に削除されます。GitHub 上のプッシュ済みブランチとプルリクエストには影響しません。この操作は元に戻せません。",
  "agentSessions.deleteConfirmDismiss": "セッションを残す",
  "agentSessions.deleteConfirmProceed": "セッションを削除",
  "agentSessions.colActions": "操作",
  "agentSessions.filterActive": "最近",
  "agentSessions.filterArchived": "アーカイブ済み",
  "agentSessions.filterAll": "すべて",
  "agentSessions.loadMore": "さらに読み込む",
  "agentSessions.loadingMore": "読み込み中…",
  "agentSessions.attachFiles": "ファイルを添付",
  "agentSessions.attachmentRemove": "{name} を削除",
  "agentSessions.attachmentTooLarge": "{max} を超えています",
  "agentSessions.attachmentTooMany":
    "1 つのメッセージにつき最大 {max} 個のファイル",
  "agentSessions.attachmentDropHint": "ファイルをドロップして添付",
  "agentSessions.sharedFileLabel": "ファイルを共有しました",
  "agentSessions.filesButton": "ファイル",
  "agentSessions.filesTitle": "セッションのファイル",
  "agentSessions.filesDescription":
    "このセッションで添付したファイルと、エージェントが共有したファイルです。",
  "agentSessions.filesEmpty":
    "ファイルはまだありません。メッセージにファイルを添付するか、エージェントに共有を依頼してください。",
  "agentSessions.filesError": "セッションのファイルを読み込めませんでした。",
  "agentSessions.filesColumnName": "名前",
  "agentSessions.filesColumnFrom": "追加者",
  "agentSessions.filesColumnTurn": "ターン",
  "agentSessions.filesColumnSize": "サイズ",
  "agentSessions.filesFromInput": "あなた",
  "agentSessions.filesFromOutput": "エージェント",
  "agentSessions.filesLoadMore": "さらに読み込む",
  "agentSessions.attachmentsBlockSend":
    "送信するには、アップロードに失敗したファイルを削除してください",
  "agentSessions.attachmentOpen": "{name} を開く",
  "agentSessions.attachmentDownload": "{name} をダウンロード",
  "agentSessions.attachmentUnavailable": "利用不可",
  "agentSessions.attachmentUploading": "アップロード中、{percent}%",
  "agentSessions.attachmentReady": "アップロード済み",
  "agentSessions.attachmentHttpError":
    "アップロードに失敗しました（HTTP {status}）",
  "agentSessions.attachmentNetworkError":
    "アップロードに失敗しました: ネットワークエラー",
  "agentSessions.attachmentsUploading":
    "ファイルのアップロードが完了するまでお待ちください…",
  "agentSessions.spendWarningTitle":
    "エージェントのモデル支出が今月の上限の {percent}% に達しました",
  "agentSessions.spendWarningBody":
    "{cap} のうち {used} を使用しました。上限に達すると、新しいモデルリクエストは停止されます。",
  "agentSessions.spendWarningBodyCharge":
    "請求クレジットを超える支出として {cap} のうち {used} を使用しました。まず請求クレジットが充当され、それを超える支出が {cap} に達すると、登録済みのカードに請求され、セッションは継続して実行されます。請求に失敗した場合のみ、新しいモデルリクエストが停止されます。",
  "agentSessions.spendWarningBodyCeiling":
    "請求クレジットを超える支出として {cap} のうち {used} を使用しました。まず請求クレジットが充当され、それを超える支出が {cap} に達すると、新しいモデルリクエストは停止されます。",
  "agentSessions.spendReachedTitle.cap":
    "エージェントのモデル支出の月間上限に達しました",
  "agentSessions.spendReachedTitle.newWorkspace":
    "新規ワークスペースの支出上限に達しました",
  "agentSessions.spendReachedTitle.locked":
    "エージェントのモデル支出は保留中です",
  "agentSessions.spendReachedBody.cap":
    "このワークスペースは、月間上限 {cap} のうち {used} を使用したため、新しいセッションを開始できません。ワークスペースの管理者が上限を引き上げるか、毎月 1 日（UTC）にリセットされます。",
  "agentSessions.spendReachedBody.capMax":
    "このワークスペースは、設定できる最大値である月間上限 {cap} のうち {used} を使用したため、新しいセッションを開始できません。上限は毎月 1 日（UTC）にリセットされます。より高い上限が必要な場合は、{support}ください。",
  "agentSessions.spendReachedBody.newWorkspace":
    "新規ワークスペースは、最初の支払いが成功するまで、bex 提供のモデルに最大 {cap} まで支出できます。その後は上限が引き上げられるか、毎月 1 日（UTC）にリセットされます。",
  "agentSessions.spendReachedBody.locked":
    "支払いの失敗または異議申し立てにより、このワークスペースのエージェントのモデル支出は {cap} に制限されています。請求ページで未払いの支払いを解決してから、新しいセッションを開始してください。",
  "agentSessions.spendIncreaseCap": "上限を引き上げる",
  "agentSessions.spendGoToBilling": "請求ページへ",
  "agentSessions.spendBalanceDueTitle": "支払いに失敗しました",
  "agentSessions.spendBalanceDueBody":
    "未払いの請求書が支払われるまで、bex 提供のモデルを使用するエージェントセッションは一時停止されます。",
  "agentSessions.spendReachedHiddenTitle":
    "エージェントのモデル支出の上限に達しました",
  "agentSessions.spendReachedHiddenBody":
    "このワークスペースはエージェントのモデル支出の上限に達したため、bex 提供のモデルで新しいセッションを開始できません。ワークスペースの管理者に依頼してください。",
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT":
    "新規ワークスペースは、最初の支払いが成功するまで、bex 提供のモデルで同時に {limit} 件のエージェントセッションを実行できます。実行中のセッションが終了するまで待つか、いずれかを停止してから、もう一度お試しください。",
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT_locked":
    "支払いの失敗または異議申し立てにより、このワークスペースは bex 提供のモデルで同時に {limit} 件のエージェントセッションまで実行できます。制限を解除するには、請求ページで未払いの支払いを解決してください。",
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_INVALID":
    "支出上限は、$0 より大きく $100,000 以下にしてください。",
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE":
    "支出上限は、bex 提供のモデルを使用するセッションにのみ適用されます。このワークスペースは独自のモデルキーを使用しているため、上限をクリアするか、設定 → エージェントでワークスペースを bex のモデルに切り替えてください。",
  "agentSessions.spendLimitLabel": "支出上限（USD）",
  "agentSessions.spendLimitPlaceholder": "支出上限",
  "agentSessions.spendLimitHint":
    "任意です。bex モデルの支出がこの金額に達すると、セッションは停止します（$0 より大きく $100,000 以下）。",
  "agentSessions.spendLimitInvalid":
    "$0 より大きく $100,000 以下の金額を入力するか、空欄のままにしてください。",
  "agentSessions.failureSessionSpendLimitReached":
    "モデルの支出がセッションの上限 {limit} に達したため、このセッションは停止しました。続けるには、より高い上限で新しいセッションを開始してください。",
  "agentSessions.spendNote": "モデル支出 {spent}",
  "agentSessions.spendNoteWithLimit":
    "モデル支出 {spent}（セッションの上限 {limit}）",
  "agentSessions.costNote":
    "コスト {total} · モデル {model}、コンピュート {compute}",
  "agentSessions.costNoteWithLimit":
    "コスト {total} · モデル {model}（セッションの上限 {limit}）、コンピュート {compute}",
  "agentSessions.resultTitle": "結果",
  "agentSessions.resultDraftTitle": "結果のドラフト",
  "agentSessions.resultDraftHint":
    "まだ確定していません。エージェントが変更する可能性があります。",
  "agentSessions.resultCopy": "JSON をコピー",
  "agentSessions.resultCopied": "コピーしました",
  "agentSessions.failureSpendCapReached":
    "このワークスペースは、今月のエージェントのモデル支出の上限に達しました。管理者が設定 → エージェントで上限を引き上げるか、毎月 1 日（UTC）にリセットされます。",
  "agentSessions.failureRepoNotConnected":
    "このワークスペースの GitHub 接続からセッションのリポジトリにアクセスできなくなったため、bex はクローンできませんでした。アカウント設定 → 連携で接続し直してから、もう一度お試しください。",
  "agentSessions.failureStarterLostAccess":
    "このターンを開始したユーザーが、このワークスペースでエージェントのターンを開始できなくなったため、停止しました。続けるには、開発者または管理者がメッセージを送信してください。",
  "agentSessions.failureBalanceDue":
    "このワークスペースの支払いに失敗しました。請求ページで未払いの請求書を支払ってから、新しいセッションを開始してください。",
  "agentSessions.failureProviderScheduleHint":
    "オートメーションの次回のスケジュール実行は通常どおり行われます。",
  "agentSessions.failureLimitTitle": "ターンが上限で停止しました",
  "agentSessions.failureSetupTitle": "リポジトリのセットアップに失敗しました",
  "agentSessions.failureSetupHint":
    "このリポジトリの環境のセットアップステップが失敗したため、エージェントは起動せず、モデルの支出も発生していません。設定 → エージェント → リポジトリ環境でステップを修正してから、再試行してください。",
  "agentSessions.failureSetupAction": "リポジトリ環境を編集",
  "agentSessions.costTotal": "モデルコスト {amount}",
  "agentSessions.costTotalAll": "合計コスト {amount}",
  "agentSessions.costBreakdown": "モデル {model} · コンピュート {compute}",
  "agentSessions.costByo": "プロバイダーから請求されます",
  "agentSessions.costTitle": "ターンごとのモデルコスト",
  "agentSessions.costTurn": "ターン {turn}",
  "agentSessions.costSetup": "最初のターンより前",
  "agentSessions.costTurnTokens":
    "入力 {input} · 出力 {output} · キャッシュ {cache} トークン",
  "agentSessions.costTurnEstimated_other":
    "停止したリクエスト {count} 件を含みます（推定で課金）",
  "agentSessions.costPricing":
    "モデルプロバイダーの原価 + 30% で請求されます。",
  "agentSessions.secretsButton": "シークレット",
  "agentSessions.secretsButtonCount_other": "シークレット（{count} 件添付）",
  "agentSessions.secretsTitle": "このセッションのシークレット",
  "agentSessions.secretsDescription":
    "エージェントは、それぞれを環境変数として読み取ります。値は再表示されず、トランスクリプトでは伏せ字になります。",
  "agentSessions.secretsWorkspace": "ワークスペースのシークレット",
  "agentSessions.secretsWorkspaceLoadFailed":
    "ワークスペースのエージェントのシークレットを読み込めませんでした。",
  "agentSessions.secretsWorkspaceEmpty":
    "ワークスペースのシークレットはまだありません。",
  "agentSessions.secretsManage": "設定で管理",
  "agentSessions.secretsInline": "このセッションのみ",
  "agentSessions.secretsRemove": "{name} を削除",
  "agentSessions.secretsNamePlaceholder": "NAME",
  "agentSessions.secretsNameLabel": "シークレット名",
  "agentSessions.secretsValuePlaceholder": "値",
  "agentSessions.secretsValueLabel": "シークレットの値",
  "agentSessions.secretsAdd": "追加",
  "agentSessions.secretsHint": "セッションとともに削除されます。",
  "agentSessions.secretsFull":
    "1 つのセッションに設定できるシークレットは最大 20 個です。",
  "agentSessions.secretsDuplicate":
    "このセッションには、その名前のシークレットがすでにあります。",
  "agentSessions.secretsScopeRepo": "このリポジトリ",
  "agentSessions.secretsScopeOtherRepo": "{repo} のみ",
  "agentSessions.appliedSecretsTitle": "最新のターンのシークレット",
  "agentSessions.appliedSecretSource.inline": "このセッション",
  "agentSessions.appliedSecretSource.explicit": "選択済み",
  "agentSessions.appliedSecretSource.repo": "リポジトリ",
  "agentSessions.appliedSecretSource.workspace": "ワークスペース",
  "agentSessions.metaSecrets_other": "{count} 個のシークレット",
  "agentSessions.skillsButton": "スキル",
  "agentSessions.skillsButtonCount_other": "スキル（{count} 件選択）",
  "agentSessions.skillsTitle": "このターンのスキル",
  "agentSessions.skillsDescription":
    "エージェントは、選択した各スキルに従います。有効なスキルは、エージェントが自ら適用することもあります。",
  "agentSessions.skillsLoadFailed":
    "ワークスペースのスキルを読み込めませんでした。",
  "agentSessions.skillsEmpty":
    "このワークスペースには、まだスキルがありません。",
  "agentSessions.skillsManage": "スキルを管理",
  "agentSessions.skillsArgumentsLabel": "{name} の引数",
  "agentSessions.skillsArgumentsPlaceholder": "引数（任意）",
  "agentSessions.skillsArgumentsInvalid":
    "引数は 1 行で、4 KiB 以内にしてください。",
  "agentSessions.skillsFull": "1 つのターンで使用できるスキルは最大 5 個です。",
  "agentSessions.skillsHint": "引数は、スキル内の $ARGUMENTS に入ります。",
  "agentSessions.skillsRemove": "{name} を削除",
  "agentSessions.turnSkills": "このターンで使用したスキル",
  "agentSessions.turnOrigins": "このターンのきっかけ",
  "agentSessions.turnOriginReview": "@{author} のレビューにより誘導",
  "agentSessions.turnOriginReviewAnonymous": "PR のレビューにより誘導",
  "agentSessions.turnOriginComment": "@{author} の PR コメントにより誘導",
  "agentSessions.turnOriginCommentAnonymous": "PR のコメントにより誘導",
  "agentSessions.turnOriginCiFailure": "CI の実行失敗により誘導",
  "agentSessions.turnOriginCiFailureOnBase":
    "CI の実行失敗により誘導。一部のチェックは {base} でも失敗しており、この変更が原因ではありません",
  "agentSessions.turnOriginsStart": "このセッションのきっかけ",
  "agentSessions.turnOriginStartComment": "@{author} のコメントから開始",
  "agentSessions.turnOriginStartCommentAnonymous": "PR のコメントから開始",
  "agentSessions.lineage.childSessions": "子セッション",
  "agentSessions.lineage.childCardTitle": "セッションを作成しました",
  "agentSessions.lineage.agentsPanel": "エージェント",
  "agentSessions.lineage.viewSession": "セッションを表示",
  "agentSessions.lineage.parentSession": "親セッション",
  "agentSessions.lineage.collapsePanel": "エージェントパネルを折りたたむ",
  "agentSessions.lineage.expandPanel": "エージェントパネルを展開",
  "agentSessions.lineage.collapseChildren": "子セッションを非表示",
  "agentSessions.lineage.expandChildren": "子セッションを表示",
  "agentSessions.lineage.status.working": "作業中",
  "agentSessions.lineage.status.done": "完了",
  "agentSessions.lineage.status.failed": "失敗",
  "agentSessions.lineage.status.canceled": "キャンセル済み",
  "agentSessions.sidebarMine": "自分",
  "agentSessions.sidebarEveryone": "全員",
  "agentSessions.sidebarOwnerFilter": "対象のセッション",
  "agentSessions.sidebarEmptyMine":
    "あなたが開始したセッションはありません。以前のセッションは「全員」に表示されます。",
  "agentSessions.startedByPerson": "{name} が開始",
  "agentSessions.startedForPerson": "{name} として",
  "agentSessions.editTags": "タグを編集",
  "agentSessions.editTagsTitle": "タグを編集",
  "agentSessions.editTagsDescription":
    "タグは、セッションの現在のタグと置き換えられます。カンマまたはスペースで区切ってください。空にするとクリアされます。",
  "agentSessions.editTagsHint":
    "最大 20 個のタグ。小文字の英字、数字、コロン、アンダースコア、ハイフンが使用できます。",
  "agentSessions.editTagsSave": "タグを保存",
  "agentSessions.editTagsSaved": "タグを保存しました",
  "agentSessions.settings": "設定",
  "agentSessions.settingsTitle": "セッション設定",
  "agentSessions.settingsDescription":
    "実行中のこのセッションに適用される設定です。変更できるのはワークスペースの管理者のみです。",
  "agentSessions.settingsGithubCliHint":
    "オフにすると、このセッションとそれが開始したセッションでは次の gh 呼び出しから gh が使えなくなります。オンまたは継承にすると、セッションの次のターンから gh が戻ります。",
  "agentSessions.settingsSave": "設定を保存",
  "agentSessions.settingsSaved": "設定を保存しました",
  "agentSessions.terminalButton": "ターミナル",
  "agentSessions.terminalTitle": "ターミナル",
  "agentSessions.terminalDescription":
    "このセッションのサンドボックス内の /workspace で開くシェルです。閉じたサンドボックスは開くと起動します。",
  "agentSessions.terminalConnecting": "サンドボックスに接続しています…",
  "agentSessions.terminalStarting": "サンドボックスを起動しています…",
  "agentSessions.terminalStartingDetail":
    "サンドボックスが起動するとシェルが開きます。通常は 1 分以内です。",
  "agentSessions.terminalStillStarting":
    "サンドボックスを起動しています ({elapsed})。起動するとシェルが開きます。",
  "agentSessions.terminalConnected": "接続済み",
  "agentSessions.terminalClosed": "セッションが終了しました",
  "agentSessions.terminalErrorStatus": "接続エラー",
  "agentSessions.terminalEnded": "セッションが終了しました",
  "agentSessions.terminalReconnect": "再接続",
  "agentSessions.terminalErrorGeneric":
    "サンドボックスでシェルを開けませんでした。",
  "agentSessions.terminalUnavailable":
    "このプラットフォームではブラウザーのターミナルが有効になっていません。代わりに「接続」から SSH でサンドボックスを開いてください。",
  "agentSessions.terminalCanceled":
    "このセッションはキャンセルされたため、開くサンドボックスがありません。",
  "agentSessions.terminalArchived":
    "このセッションはアーカイブされ、サンドボックスは閉じています。ターミナルを開くにはアーカイブを解除してください。",
  "agentSessions.terminalCannotStart":
    "このセッションは実行中ではなく、サンドボックスは閉じています。再び起動するには、セッションにメッセージを送ってから、もう一度ターミナルを開いてください。",
  "agentSessions.terminalStartRefused":
    "サンドボックスを起動できませんでした: {reason}",
  "agentSessions.terminalEndRevoked":
    "このセッションへのアクセス権がなくなりました。",
  "agentSessions.terminalEndSandboxGone":
    "サンドボックスが停止しました。再接続すると再び起動します。",
  "agentSessions.terminalEndTimeout":
    "ターミナルが時間制限に達しました。作業を続けるには再接続してください。",
  "agentSessions.terminalEndUnverified":
    "アクセス権を再確認できなかったため、ターミナルを閉じました。再接続してもう一度お試しください。",
  "agentSessions.terminalEndNoSandbox":
    "サンドボックスが起動しませんでした。再接続してもう一度お試しください。",
  "agentSessions.terminalEndWakeTimeout":
    "サンドボックスが時間内に起動しませんでした。再接続してもう一度お試しください。",
  "agentSessions.terminalSandboxClosed":
    "このセッションのサンドボックスは閉じています。シェルを開くにはサンドボックスを起動してください。",
  "agentSessions.terminalStartSandbox": "サンドボックスを起動",
};

export default jaAgentSessions;
