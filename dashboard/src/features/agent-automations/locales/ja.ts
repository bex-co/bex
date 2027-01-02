const jaAgentAutomations: Record<string, string> = {
  "agentAutomations.pageTitle": "オートメーション",
  "agentAutomations.detailTitle": "オートメーション",
  "agentAutomations.pageDescription":
    "スケジュールに従ってエージェントセッションを開始します。実行のたびに、ここで保存したタスクと設定が使われます。",
  "agentAutomations.create": "オートメーションを作成",
  "agentAutomations.createTitle": "オートメーションを作成",
  "agentAutomations.editTitle": "オートメーションを編集",
  "agentAutomations.createSubmit": "オートメーションを作成",
  "agentAutomations.editSubmit": "変更を保存",
  "agentAutomations.createDenied":
    "オートメーションを作成できるのは、開発者ロール以上のメンバーのみです。",
  "agentAutomations.backToList": "オートメーションに戻る",
  "agentAutomations.backToAutomation": "オートメーションに戻る",
  "agentAutomations.tabMine": "自分の分",
  "agentAutomations.tabAll": "すべて",
  "agentAutomations.emptyMineTitle": "オートメーションはまだありません",
  "agentAutomations.emptyAllTitle":
    "このワークスペースにはまだオートメーションがありません",
  "agentAutomations.emptyBody":
    "オートメーションは、選択したタスク、リポジトリ、上限に基づいて、平日の 09:00 などのスケジュールでエージェントセッションを開始します。",
  "agentAutomations.loadMore": "さらに読み込む",
  "agentAutomations.loadFailed": "オートメーションを読み込めませんでした。",
  "agentAutomations.retry": "再試行",
  "agentAutomations.forbidden":
    "オートメーションを使用できるのは、開発者ロール以上のメンバーのみです。",
  "agentAutomations.notFound":
    "このオートメーションは存在しないか、削除されました。",
  "agentAutomations.noTrigger": "スケジュールなし",
  "agentAutomations.nextRun": "次回の実行",
  "agentAutomations.lastRun": "前回の実行",
  "agentAutomations.neverRun": "未実行",
  "agentAutomations.lastSession": "セッションを表示",
  "agentAutomations.pauseLabel": "{name} を一時停止",
  "agentAutomations.resumeLabel": "{name} を再開",
  "agentAutomations.pausedBadge": "一時停止中",
  "agentAutomations.ended": "終了",
  "agentAutomations.active": "有効",
  "agentAutomations.paused.repeated_failures": "一時停止: 失敗の繰り返し",
  "agentAutomations.paused.creator_lost_access":
    "一時停止: 作成者のアクセス権の喪失",
  "agentAutomations.paused.template_invalid": "一時停止: テンプレートが無効",
  "agentAutomations.paused.app_disconnected": "一時停止: 連携アプリの接続解除",
  "agentAutomations.paused.unknown": "プラットフォームにより一時停止",
  "agentAutomations.pausedExplain.repeated_failures":
    "このオートメーションは、実行が {failures} 回連続で失敗したため一時停止されました。実行履歴を確認し、原因を修正してから再開してください。",
  "agentAutomations.pausedExplain.creator_lost_access":
    "このオートメーションを作成したメンバーは、セッションを開始するアクセス権を失いました。ワークスペースの管理者が引き継ぐと再開されます。",
  "agentAutomations.pausedExplain.template_invalid":
    "セッションテンプレートが検証を通過しなくなりました（シークレットやモデルの設定が変更されたなどの理由）。作成者が編集してから再開できます。",
  "agentAutomations.pausedExplain.app_disconnected":
    "このオートメーションを作成または最後に変更した連携アプリの接続が解除されました。実行内容を確認し、スケジュールを続けるには再開してください。",
  "agentAutomations.pausedExplain.unknown":
    "プラットフォームがこのオートメーションを一時停止しました。原因を修正したら再開してください。",
  "agentAutomations.pausedToast": "{name} を一時停止しました。",
  "agentAutomations.resumedToast": "{name} を再開しました。",
  "agentAutomations.resumeTimePast":
    "{name} を再開できません。設定された実行時刻を過ぎています。編集して別の時刻を選択してから、再開してください。",
  "agentAutomations.resumeEnded":
    "{name} を再開できません。終了日までに残っている実行がありません。編集してより後の終了日を選択してから、再開してください。",
  "agentAutomations.runStartedToast": "{name} がセッションを開始しました。",
  "agentAutomations.runSettledToast": "{name} を実行しました: {outcome}。",
  "agentAutomations.tookOverToast": "{name} を引き継ぎました。",
  "agentAutomations.deletedToast": "{name} を削除しました。",
  "agentAutomations.createdToast": "{name} を作成しました。",
  "agentAutomations.updatedToast": "{name} を保存しました。",
  "agentAutomations.actionFailed":
    "操作に失敗しました。もう一度お試しください。",
  "agentAutomations.saveFailed":
    "オートメーションを保存できませんでした。もう一度お試しください。",
  "agentAutomations.actionsLabel": "オートメーションの操作",
  "agentAutomations.runNow": "今すぐ実行",
  "agentAutomations.runNowPausedHint":
    "実行する前に、このオートメーションを再開してください。",
  "agentAutomations.pause": "一時停止",
  "agentAutomations.resume": "再開",
  "agentAutomations.edit": "編集",
  "agentAutomations.editCreatorOnly":
    "このオートメーションを編集できるのは、作成したメンバーのみです。",
  "agentAutomations.takeOver": "引き継ぐ",
  "agentAutomations.takeOverAdminOnly":
    "このオートメーションを引き継げるのは、作成者以外のワークスペース管理者のみです。",
  "agentAutomations.takeOverTitle": "{name} を引き継ぎますか？",
  "agentAutomations.takeOverBody":
    "今後の実行では、あなたのアクセス権であなたとしてセッションが開始され、テンプレートもあなたのアクセス権で再検証されます。作成者がアクセス権を失ったために一時停止されていたオートメーションは再開されます。",
  "agentAutomations.delete": "削除",
  "agentAutomations.deleteTitle": "{name} を削除しますか？",
  "agentAutomations.deleteBody":
    "オートメーションとその実行履歴が削除されます。すでに開始されたセッションは保持されます。",
  "agentAutomations.settingsTitle": "設定",
  "agentAutomations.row.status": "ステータス",
  "agentAutomations.row.schedule": "スケジュール",
  "agentAutomations.row.nextRun": "次回の実行",
  "agentAutomations.row.lastRun": "前回の実行",
  "agentAutomations.row.createdBy": "作成者",
  "agentAutomations.row.repo": "リポジトリ",
  "agentAutomations.row.agent": "エージェント",
  "agentAutomations.row.spendLimit": "実行ごとの支出上限",
  "agentAutomations.row.emailNotifications": "メール通知",
  "agentAutomations.row.secrets": "シークレット",
  "agentAutomations.row.skills": "スキル",
  "agentAutomations.taskTitle": "タスク",
  "agentAutomations.noRepo": "なし（チャットのみのセッション）",
  "agentAutomations.noSpendLimit": "上限なし",
  "agentAutomations.none": "なし",
  "agentAutomations.runsTitle": "実行履歴",
  "agentAutomations.runsDescription":
    "スケジュール実行と手動実行のすべてを、新しい順に表示します。",
  "agentAutomations.runsEmpty": "まだ実行されていません。",
  "agentAutomations.runs.fireAt": "起動時刻",
  "agentAutomations.runs.outcome": "結果",
  "agentAutomations.runs.session": "セッション",
  "agentAutomations.runs.missed": "見逃し",
  "agentAutomations.runs.error": "エラー",
  "agentAutomations.runs.openSession": "セッションを開く",
  "agentAutomations.outcome.started": "開始済み",
  "agentAutomations.outcome.claimed": "進行中",
  "agentAutomations.outcome.skipped_overlap": "スキップ",
  "agentAutomations.outcome.failed_create": "失敗",
  "agentAutomations.outcome.denied": "拒否",
  "agentAutomations.outcome.didNotStart": "開始できませんでした",
  "agentAutomations.outcome.unknown": "不明",
  "agentAutomations.section.details": "詳細",
  "agentAutomations.section.schedule": "スケジュール",
  "agentAutomations.section.scheduleDescription":
    "オートメーションを実行するタイミングです。タイムゾーンによって 09:00 の意味が決まります。",
  "agentAutomations.section.session": "セッション",
  "agentAutomations.section.sessionDescription":
    "実行のたびに開始されるエージェントセッションです。オプションは、エージェントページの新規セッションと同じです。",
  "agentAutomations.field.name": "名前",
  "agentAutomations.field.frequency": "繰り返し",
  "agentAutomations.field.minute": "毎時の分",
  "agentAutomations.field.at": "時刻",
  "agentAutomations.field.weekdays": "曜日",
  "agentAutomations.field.runAt": "日時",
  "agentAutomations.field.cron": "Cron 式",
  "agentAutomations.field.timezone": "タイムゾーン",
  "agentAutomations.field.endsOn": "終了日（任意）",
  "agentAutomations.field.task": "タスク",
  "agentAutomations.field.repo": "リポジトリ",
  "agentAutomations.field.agent": "エージェント",
  "agentAutomations.field.model": "モデル",
  "agentAutomations.field.template": "サンドボックス",
  "agentAutomations.field.spendLimit": "実行ごとの支出上限（USD）",
  "agentAutomations.field.emailNotifications": "メール通知",
  "agentAutomations.field.secrets": "シークレット",
  "agentAutomations.field.skills": "スキル",
  "agentAutomations.frequency.hour": "毎時",
  "agentAutomations.frequency.day": "毎日",
  "agentAutomations.frequency.week": "毎週",
  "agentAutomations.frequency.once": "1 回のみ",
  "agentAutomations.frequency.custom": "カスタム（cron）",
  "agentAutomations.emailNotifications.always": "常に送信",
  "agentAutomations.emailNotifications.on_failure": "失敗時",
  "agentAutomations.emailNotifications.on_success": "成功時",
  "agentAutomations.emailNotifications.never": "送信しない",
  "agentAutomations.weekday.mon": "月",
  "agentAutomations.weekday.tue": "火",
  "agentAutomations.weekday.wed": "水",
  "agentAutomations.weekday.thu": "木",
  "agentAutomations.weekday.fri": "金",
  "agentAutomations.weekday.sat": "土",
  "agentAutomations.weekday.sun": "日",
  "agentAutomations.help.name":
    "小文字の英字、数字、単一のハイフンのみ、64 文字以内。",
  "agentAutomations.help.minute": "0～59。",
  "agentAutomations.help.runAt":
    "下で選択したタイムゾーン（{zone}）で解釈されます。",
  "agentAutomations.help.cron":
    "5 つのフィールド: 分 時 日 月 曜日。実行間隔は 5 分未満にできません。",
  "agentAutomations.help.endsOn":
    "実行できる最終日です。空のままにすると、一時停止するまで実行されます。",
  "agentAutomations.help.task":
    "実行のたびにエージェントが行う内容です。期待する成果物にも触れてください。",
  "agentAutomations.help.repo":
    "任意です。リポジトリを指定しない場合、各実行はチャットのみのセッションになります。実行のたびに、新しい bex-agent ブランチで作業します。",
  "agentAutomations.help.spendLimit":
    "実行ごとのモデル支出の上限です。実行にプラットフォームのモデルを使う場合は必須です。",
  "agentAutomations.help.model":
    "各実行で使うモデル。デフォルトのままにするとワークスペースの設定に従います。",
  "agentAutomations.help.modelUnoffered":
    "{model} はこのワークスペースでは提供されなくなりました（管理者がオフにしたか、プラットフォームカタログから外れました）。実行には代わりにワークスペースのデフォルト {fallback} が使われます。変更を保存するには、提供されているモデルを選んでください。",
  "agentAutomations.help.template":
    "各実行のサンドボックスに割り当てるマシン。ワークスペースのデフォルトは、実行のたびに「設定 → エージェント」の設定に従います。",
  "agentAutomations.help.githubCli":
    "このオートメーションのセッションで gh を使えるかどうかです。「継承」は「設定 → エージェント」の「オートメーションの GitHub CLI」に従います。",
  "agentAutomations.help.emailNotifications":
    "メールを受け取る実行の条件です。プラットフォームによる一時停止は常に通知されます。",
  "agentAutomations.field.includeFinalResponse":
    "エージェントの最終応答をメールに含める",
  "agentAutomations.help.includeFinalResponse":
    "完了または失敗した実行のメールに、エージェントの最後のメッセージを追加します。長い応答は短縮されます。",
  "agentAutomations.row.finalResponse": "メールの最終応答",
  "agentAutomations.finalResponse.included": "含める",
  "agentAutomations.finalResponse.notIncluded": "含めない",
  "agentAutomations.help.secrets":
    "エージェントが環境変数として受け取るワークスペースのシークレットです。ワークスペース設定で追加してください。",
  "agentAutomations.noSecrets": "シークレットなし",
  "agentAutomations.noSkills": "スキルなし",
  "agentAutomations.placeholder.name": "nightly-dependency-check",
  "agentAutomations.placeholder.repo": "owner/repository",
  "agentAutomations.placeholder.model": "ワークスペースのデフォルト",
  "agentAutomations.placeholder.template": "ワークスペースのデフォルト",
  "agentAutomations.summary": "実行: {schedule}",
  "agentAutomations.schedule.hour": "毎時 {minute} 分",
  "agentAutomations.schedule.day": "毎日 {at}",
  "agentAutomations.schedule.week": "毎週 {days} の {at}",
  "agentAutomations.schedule.once": "{when} に 1 回",
  "agentAutomations.schedule.custom": "Cron {cron}",
  "agentAutomations.schedule.until": "{date} まで",
  "agentAutomations.problem.nameRequired": "名前を入力してください。",
  "agentAutomations.problem.nameInvalid":
    "小文字の英字、数字、単一のハイフンのみを使用し、64 文字以内にしてください。",
  "agentAutomations.problem.nameTaken":
    "この名前のオートメーションは、このワークスペースにすでに存在します。別の名前を選択してください。",
  "agentAutomations.problem.taskRequired": "タスクを記述してください。",
  "agentAutomations.problem.spendLimit":
    "0 より大きく 100000 以下の金額を入力するか、空のままにしてください。",
  "agentAutomations.problem.spendLimitRequired":
    "0 より大きく 100000 以下の金額を入力してください。プラットフォームのモデルを使う実行には支出上限が必要です。",
  "agentAutomations.problem.skills":
    "スキルの引数は、4 KB 以内の 1 行にしてください。",
  "agentAutomations.problem.githubCliMandatory":
    "このワークスペースでは GitHub CLI のオフが必須のため、オートメーションで gh をオンにすることはできません。「オフ」または「継承」を選んでください。",
  "agentAutomations.problem.githubCliAdminRequired":
    "オートメーションの GitHub CLI を選択・変更できるのはワークスペースの管理者のみです。元の選択のままにしてください。",
  "agentAutomations.problem.timezone": "有効なタイムゾーンを選択してください。",
  "agentAutomations.problem.minute": "0～59 の分を入力してください。",
  "agentAutomations.problem.at": "時刻を入力してください。",
  "agentAutomations.problem.weekdays": "曜日を 1 つ以上選択してください。",
  "agentAutomations.problem.runAtRequired": "日時を選択してください。",
  "agentAutomations.problem.runAtPast": "未来の時刻を選択してください。",
  "agentAutomations.problem.cron":
    "5 つのフィールドを入力してください: 分 時 日 月 曜日。",
  "agentAutomations.problem.endsOn": "有効な日付を入力してください。",
  "agentAutomations.problem.endsOnPast": "未来の日付を選択してください。",
  "agentAutomations.problem.cronInvalid":
    "この式は無効です。指定できる値は、分 0～59、時 0～23、日 1～31、月 1～12、曜日 0～6（0 は日曜日）です。",
  "agentAutomations.problem.cronTooFrequent":
    "この式では実行間隔が 5 分未満になることがあります。実行と実行の間を 5 分以上空けてください。",
  "agentAutomations.problem.endsOnTooEarly":
    "この日付までに実行される予定がありません。より後の日付を選択するか、空のままにしてください。",
  "agentAutomations.startedBy": "オートメーションにより開始",
};

export default jaAgentAutomations;
