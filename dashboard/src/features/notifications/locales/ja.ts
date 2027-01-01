const jaNotifications: Record<string, string> = {
  "notifications.pageDescription":
    "どのイベントをどこで受け取るかを選びます：メール、bex モバイルアプリ、またはこのブラウザー。",
  "notifications.emailTitle": "メール",
  "notifications.sectionNavigation": "通知のセクション",
  "notifications.title": "通知",
  "notifications.description":
    "サービスのデプロイが失敗したときや、実行時に問題が発生したときにメールで通知を受け取ります。これは個人の設定で、ワークスペースの各メンバーがそれぞれ独立して設定します。",
  "notifications.deployFailed": "失敗",
  "notifications.deployFailedHint":
    "デプロイの失敗、サービスの異常、cron 実行の失敗、イメージ取得の失敗、Blueprint 同期の失敗をメールでお知らせします。",
  "notifications.errorTitle": "通知設定を読み込めませんでした",
  "notifications.errorBody": "問題が発生しました。もう一度お試しください。",
  "notifications.updateError": "設定を保存できませんでした",
  "notifications.pushTitle": "モバイルプッシュ",
  "notifications.bexExtension": "bex 拡張機能",
  "notifications.pushDescription":
    "bex モバイルのアラート、緊急度、配信時間帯、サービス単位の例外を設定します。上記のメール設定は変更されません。",
  "notifications.pushEnabled": "モバイルプッシュを有効にする",
  "notifications.pushEnabledHint":
    "登録済みの bex モバイルデバイスにアラートを送信します。",
  "notifications.pushUnavailable":
    "この bex サーバーではプッシュ配信が設定されていません",
  "notifications.pushUnavailableHint":
    "ポリシーの準備と保存は今でもできますが、オペレーターがプッシュプロバイダーを設定するまで、登録済みのデバイスは通知を受信できません。",
  "notifications.webPushTitle": "ブラウザー通知",
  "notifications.webPushDescription":
    "このブラウザーでも同じアラートを受け取れます。イベントフィルターとサイレント時間は「モバイルプッシュ」で設定したものが使われ、別のポリシーはありません。",
  "notifications.webPushUnsupported":
    "このブラウザーは Web プッシュに対応していません。",
  "notifications.webPushUnconfigured":
    "この bex サーバーではブラウザープッシュが有効になっていません。",
  "notifications.webPushDenied":
    "このサイトの通知はブロックされています。ブラウザーの設定で許可してから、もう一度お試しください。",
  "notifications.webPushError":
    "ブラウザー通知を更新できませんでした。もう一度お試しください。",
  "notifications.webPushResumeRefused":
    "サインイン時にブラウザー通知を再開できませんでした。",
  "notifications.webPushOn":
    "このブラウザーはこのワークスペースのアラートを受信します。",
  "notifications.webPushOff":
    "このブラウザーはこのワークスペースのアラートを受信しません。",
  "notifications.webPushEnable": "このブラウザーで有効にする",
  "notifications.webPushDisable": "このブラウザーで無効にする",
  "notifications.pushEvents": "イベントフィルター",
  "notifications.pushEventsHint":
    "選択したイベントタイプのうち、最小緊急度以上のものだけがプッシュ通知の対象になります。",
  "notifications.pushEventNotSentYet":
    "未送信: 現在このイベントを送信する機能はありません。",
  "notifications.pushEventNotSentYetShort": "未送信",
  "notifications.pushEventFiltered":
    "最小緊急度が {minimum} の間はプッシュされません。",
  "notifications.pushFilteredTitle":
    "選択した一部のイベントはプッシュされません",
  "notifications.pushFilteredEvent":
    "{event} は {urgency} のため、最小緊急度が {minimum} の間はプッシュされません。",
  "notifications.pushFilteredServiceEvent":
    "{service}: {event} は {urgency} のため、このサービスの最小緊急度が {minimum} の間はプッシュされません。",
  "notifications.pushOverrideFiltered_other":
    "このサービスの最小緊急度が {minimum} の間は、選択した {count} 件のイベントがプッシュされません。",
  "notifications.pushEventDeployFailed": "デプロイ失敗",
  "notifications.pushEventServerFailed": "サービスがクラッシュ",
  "notifications.pushEventCronFailed": "cron 実行の失敗",
  "notifications.pushEventDeployStarted": "デプロイ開始",
  "notifications.pushEventDeploySucceeded": "デプロイ成功",
  "notifications.pushEventServerAvailable": "サービスが復旧",
  "notifications.pushEventServiceSuspended": "サービスを一時停止",
  "notifications.pushEventServiceResumed": "サービスを再開",
  "notifications.pushEventAgentNeedsDecision": "エージェントの判断が必要",
  "notifications.pushEventAgentPrReady": "エージェントの PR の準備完了",
  "notifications.pushEventAgentFailed": "エージェントセッションの失敗",
  "notifications.pushEventAgentAutomationPaused": "オートメーションを一時停止",
  "notifications.pushEventPostgresUnavailable": "データベースが利用不可",
  "notifications.pushEventPostgresAvailable": "データベースが復旧",
  "notifications.pushEventKeyValueUnhealthy": "Key Value が異常",
  "notifications.pushEventKeyValueAvailable": "Key Value が復旧",
  "notifications.pushEventPostgresBackupFailed":
    "データベースのバックアップ失敗",
  "notifications.pushEventPostgresRestoreFailed": "データベースのリストア失敗",
  "notifications.pushEventPostgresUpgradeFailed":
    "データベースのアップグレード失敗",
  "notifications.pushMinimumUrgency": "最小緊急度",
  "notifications.pushUrgencyRoutine": "通常",
  "notifications.pushUrgencyImportant": "重要",
  "notifications.pushUrgencyCritical": "緊急",
  "notifications.pushTimezone": "IANA タイムゾーン",
  "notifications.pushTimezonePlaceholder": "America/Los_Angeles",
  "notifications.pushMaxDeferral": "最大保留時間（時間）",
  "notifications.pushWorkingHours": "稼働時間",
  "notifications.pushWorkingHoursHint":
    "設定すると、緊急以外のアラートはいずれかの時間帯になるまで保留されます。",
  "notifications.pushQuietHours": "サイレント時間",
  "notifications.pushQuietHoursHint":
    "サイレント時間帯の間、緊急以外のアラートは保留されます。",
  "notifications.weekdayMonday": "月",
  "notifications.weekdayTuesday": "火",
  "notifications.weekdayWednesday": "水",
  "notifications.weekdayThursday": "木",
  "notifications.weekdayFriday": "金",
  "notifications.weekdaySaturday": "土",
  "notifications.weekdaySunday": "日",
  "notifications.pushRangeStart": "時間帯の開始",
  "notifications.pushRangeEnd": "時間帯の終了",
  "notifications.pushRemoveRange": "時間帯を削除",
  "notifications.pushAddRange": "時間帯を追加",
  "notifications.pushOverrides": "サービス別の上書き",
  "notifications.pushOverridesHint":
    "省略した項目は上記の設定を引き継ぎます。イベントリストを明示的に空にすると、そのサービスはミュートされます。",
  "notifications.pushRemoveOverride": "サービスの上書きを削除",
  "notifications.pushOverrideEnabled": "配信",
  "notifications.pushInherit": "継承",
  "notifications.pushOn": "オン",
  "notifications.pushOff": "オフ",
  "notifications.pushExactEvents": "イベントリストを明示して上書き",
  "notifications.pushAddOverride": "サービスの上書きを追加…",
  "notifications.pushSave": "プッシュ設定を保存",
  "notifications.pushUnsaved": "未保存の変更があります",
  "notifications.pushDiscardTitle": "プッシュ設定の変更を破棄しますか？",
  "notifications.pushDiscardBody":
    "変更は保存されていないため、移動すると失われます。",
  "notifications.pushKeepEditing": "編集を続ける",
  "notifications.pushDiscard": "破棄して移動",
  "notifications.pushSaved": "プッシュ設定を保存しました",
  "notifications.pushUpdateError": "プッシュ設定を保存できませんでした",
  "notifications.pushErrorTitle": "プッシュ設定を読み込めませんでした",
  "notifications.pushInvalidTimezone":
    "America/Los_Angeles のような有効な IANA タイムゾーンを入力してください。",
  "notifications.pushInvalidDeferral":
    "最大保留時間は 0.5 〜 168 時間の範囲で指定してください。",
  "notifications.pushInvalidEvents":
    "イベントフィルターにサポートされていない値が含まれています。",
  "notifications.pushInvalidUrgency": "有効な緊急度を選択してください。",
  "notifications.pushInvalidRange":
    "すべての時間帯に、曜日、有効な開始・終了時刻、および異なる開始と終了が必要です。",
  "notifications.pushTooManyRules":
    "スケジュールの時間帯またはサービスの上書きが多すぎます。",
  "notifications.pushInvalidService":
    "サービスの上書きは重複せず、有効なサービスを指定する必要があります。",
  "notifications.pushEmptyOverride":
    "各サービスの上書きでは、配信、緊急度、イベントのいずれかを変更する必要があります。",
  "notifications.workspaceTitle": "通知",
  "notifications.workspaceDescription":
    "すべてのサービスの既定値です。サービスごとに、その設定で上書きできます。",
  "notifications.workspaceReadOnly":
    "これらの既定値を変更できるのはワークスペースの管理者のみです。",
  "notifications.workspaceEmailLabel": "メール通知",
  "notifications.workspaceEmailHint":
    "オフにすると、サービスの設定に関係なく通知メールは送信されません。",
  "notifications.slackLabel": "Slack",
  "notifications.slackHint":
    "このワークスペースの通知を Slack チャンネルに投稿します。",
  "notifications.slackConnectedHint": "{team} の #{channel} に投稿しています。",
  "notifications.slackBrokenHint":
    "Slack が {team} の #{channel} への最後のメッセージを拒否しました。再接続すると再開します。",
  "notifications.slackConnect": "Slack を接続",
  "notifications.slackReconnect": "再接続",
  "notifications.slackDisconnect": "接続解除",
  "notifications.slackDisconnectTitle": "Slack の接続を解除しますか？",
  "notifications.slackDisconnectBody":
    "通知は #{channel} に投稿されなくなり、bex は保存済みの Webhook を削除します。",
  "notifications.slackDisconnectCancel": "キャンセル",
  "notifications.slackDisconnected": "Slack の接続を解除しました",
  "notifications.slackConnectFailed":
    "Slack の接続を開始できませんでした。もう一度お試しください。",
  "notifications.slackDisconnectFailed":
    "Slack の接続を解除できませんでした。もう一度お試しください。",
  "notifications.slackResultConnected": "Slack が接続されました。",
  "notifications.slackResultDismiss": "閉じる",
  "notifications.slackErrorRestart":
    "この Slack リンクは期限切れか使用済みか、別のユーザーが開始したものです。「Slack を接続」からやり直してください。",
  "notifications.slackErrorNotAdmin":
    "Slack を接続できるのはワークスペース管理者のみです。",
  "notifications.slackErrorLoginRequired":
    "このワークスペースで許可されているログイン方法で bex に再度ログインしてから、「Slack を接続」からやり直してください。",
  "notifications.slackErrorDeclined": "Slack が認可を完了しませんでした。",
  "notifications.slackErrorFailed":
    "Slack を接続できませんでした。もう一度お試しください。",
  "notifications.workspaceLevelLabel": "サービス通知の既定値",
  "notifications.workspaceLevelHint":
    "ワークスペースの既定値を使うサービスが送信する内容です。",
  "notifications.levelAll": "すべての通知",
  "notifications.levelAllHint":
    "失敗に加えて、デプロイの開始と公開、復旧も通知します。",
  "notifications.levelFailure": "失敗の通知のみ",
  "notifications.levelFailureHint":
    "デプロイの失敗、サービスの異常、cron 実行の失敗、ディスクの満杯。",
  "notifications.levelNone": "なし",
  "notifications.levelNoneHint": "これらのサービスの通知を送信しません。",
  "notifications.workspaceSave": "保存",
  "notifications.workspaceSaved": "通知の既定値を保存しました",
  "notifications.workspaceSaveFailed":
    "通知の既定値を保存できませんでした。もう一度お試しください。",
  "notifications.workspaceLoadFailed":
    "ワークスペースの通知の既定値を読み込めませんでした。",
  "notifications.workspaceRetry": "再試行",
  "notifications.overridesTitle": "通知の上書き",
  "notifications.overridesDescription":
    "ワークスペースの既定値の代わりに、独自の通知設定を使うサービスです。",
  "notifications.overridesEmpty":
    "ワークスペースの既定値を上書きしているサービスはありません。",
  "notifications.overridesError":
    "既定値を上書きしているサービスを読み込めませんでした。",
};

export default jaNotifications;
