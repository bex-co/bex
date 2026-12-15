import type { TranslationEntry } from "@/i18n";

const jaServices: Record<string, TranslationEntry> = {
  "services.protectedConfirmationTitle": {
    message: "保護された環境の確認",
    description: "Title of a protected-service destructive-action retry dialog",
  },
  "services.protectedConfirmationBody": {
    message:
      "「{name}」は保護された環境に属しています。続行するには、bex-api が返した sudo コマンドをそのまま入力してください。",
    description: "Body of a protected-service destructive-action retry dialog",
  },
  "services.protectedConfirmationPrompt": {
    message: "確認のため、下に {phrase} と入力してください。",
    description:
      "Body prompt naming the exact protected-action confirmation phrase (rendered bold by SudoCommandField)",
  },
  "services.connect": {
    message: "接続",
    description: "Open the service connection menu",
  },
  "services.connectSSH": {
    message: "SSH",
    description: "SSH section label in the service connection menu",
  },
  "services.openBrowserTerminal": {
    message: "ブラウザーターミナルを開く",
    description:
      "RequiresSshKey gate — zero-setup second door to the Web Shell (no SSH key)",
  },
  "services.connectInternal": {
    message: "内部",
    description:
      "Internal-address section label in the service connection menu (Render's Connect → Internal tab)",
  },
  "services.connectInternalLead": {
    message:
      "このワークスペースのすべての bex サービスは、プライベートネットワーク経由で内部通信できます。ただし、境界を越えるトラフィックをブロックしている環境は除きます。",
    description:
      "Connect menu's Internal section, under its title: Render's line on its Connect → Internal tab, with bex's network scope in place of Render's 'in the same region'. The private network is one per workspace, and an environment that blocks traffic across its boundary is its own (ADR128 D5, w10/064)",
  },
  "services.connectInternalFreeNote": {
    message:
      "無料の Web サービスはプライベートネットワークのトラフィックを受信できません。内部アドレスを使うにはアップグレードしてください。",
    description:
      "Connect → Internal note for a free public web service: Render's Free plan does not support receiving private network traffic, so a sibling's internal call never reaches it (w8/m130)",
  },
  "services.headerServiceAddress": {
    message: "サービスアドレス",
    description:
      "Label before a private service's internal address in the detail header (Render's private-service wording)",
  },
  "services.openPorts": {
    message: "公開ポート",
    description:
      "Label before the TCP ports a private service's hostname serves, beside its Service Address and in Connect → Internal (Render's serviceDetails.openPorts, w6/m148)",
  },
  "services.openPortsPrimary": {
    message: "プライマリ",
    description:
      "Marker on the open port that is the service's primary port — the <slug>:<port> suffix of its Service Address (w6/m148)",
  },
  "services.internalCopy": {
    message: "内部アドレスをコピー",
    description: "Copy service internal address button",
  },
  "services.internalCopied": {
    message: "内部アドレスをコピーしました",
    description: "Successful internal address copy",
  },
  "services.internalCopyError": {
    message: "内部アドレスをコピーできませんでした",
    description: "Failed internal address copy",
  },
  "services.sshCopy": {
    message: "SSH コマンドをコピー",
    description: "Copy service SSH command button",
  },
  "services.sshCopied": {
    message: "SSH コマンドをコピーしました",
    description: "Successful SSH command copy",
  },
  "services.sshCopyError": {
    message: "SSH コマンドをコピーできませんでした",
    description: "Failed SSH command copy",
  },
  "services.sshUnavailable": {
    message: "SSH は利用できません",
    description: "Service header state when no SSH address is advertised",
  },
  "services.sshUnavailableHint": {
    message:
      "SSH を使うには、稼働中の有料の Web、プライベート、またはバックグラウンドサービスと、有効なゲートウェイが必要です。",
    description: "Explanation for a service without an SSH address",
  },
  "services.sshUnavailableSuspended": {
    message:
      "このサービスは一時停止中です。SSH で接続するには再開してください。",
    description: "Why SSH is unavailable on a suspended service (w4/143)",
  },
  "services.sshUnavailableSuspendedFree": {
    message:
      "このサービスは一時停止中で、SSH には有料のコンピュートプランが必要です。再開するとトラフィックは復旧しますが、Free サービスにはシェルアクセスが含まれません。",
    description:
      "Why SSH is unavailable on a suspended Free service: both blockers, without implying a resume grants SSH (w4/m183)",
  },
  "services.sshUnavailableFree": {
    message:
      "SSH には有料のコンピュートプランが必要です。Free サービスにはシェルアクセスが含まれません。",
    description: "Why SSH is unavailable on a Free-plan service (w4/143)",
  },
  "services.sshRemedyResume": {
    message: "サービスを再開",
    description:
      "Link from an SSH-unavailable state to the service's suspend/resume setting (w4/143)",
  },
  "services.sshRemedyChangePlan": {
    message: "コンピュートプランを変更",
    description:
      "Link from an SSH-unavailable state on a Free service to its compute-plan page (w4/143)",
  },
  "services.shellDescription": {
    message: "稼働中のサービスインスタンスのシェルを、ターミナルから開きます。",
    description: "Running-instance SSH connection page description",
  },
  "services.upgradeShellTitle": {
    message: "シェルアクセスを有効にする",
    description:
      "Title of the upgrade dialog a Free service's Shell tab opens (Render's \"Enable Shell Access\", w1/m693)",
  },
  "services.upgradeDiskTitle": {
    message: "ディスクアクセスを有効にする",
    description:
      "Title of the upgrade dialog a Free service's Disk tab opens (Render's \"Enable Disk Access\", w1/m693)",
  },
  "services.upgradeDescription": {
    message: "インスタンスをアップグレードして、bex をさらに活用しましょう。",
    description:
      "Description under the upgrade dialog's title on a Free service's Shell and Disk tabs (Render's words with bex's name, w1/m693)",
  },
  "services.upgradeShellUnsupported": {
    message: "無料のコンピュートプランではシェルはサポートされていません。",
    description:
      "Why a Free service has no Shell, the first sentence of the Shell's upgrade dialog (Render's words, w1/m693); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeDiskUnsupported": {
    message: "無料のコンピュートプランではディスクはサポートされていません。",
    description:
      "Why a Free service has no disk, the first sentence of the Disk tab's upgrade dialog (Render's words, w1/m693); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeBody": {
    message:
      "{unsupported}{plan} コンピュートプランにアップグレードすると、次の機能も利用できます：",
    description:
      "The upgrade dialog's sentence above its list (Render's words, w1/m693): {unsupported} is services.upgradeShellUnsupported or services.upgradeDiskUnsupported, {plan} is the plan's name, Starter, in bold",
  },
  "services.upgradeIncludesZeroDowntime": {
    message: "ゼロダウンタイム",
    description:
      'List line in the upgrade dialog: a Starter service never spins down (Render\'s "Zero downtime", w1/m693)',
  },
  "services.upgradeIncludesShell": {
    message: "Web シェルと SSH アクセス",
    description:
      'List line in the upgrade dialog: Starter has the Shell and SSH (Render\'s "Web shell and SSH access", w1/m693)',
  },
  "services.upgradeIncludesDisks": {
    message: "永続ディスク",
    description:
      'List line in the upgrade dialog: Starter can attach a persistent disk (Render\'s "Persistent Disks", w1/m693)',
  },
  "services.upgradeIncludesScaling": {
    message: "スケーリング",
    description:
      'List line in the upgrade dialog: Starter scales past one instance (Render\'s "Scaling", w1/m693)',
  },
  "services.upgradeReview": {
    message: "アップグレードオプションを確認",
    description:
      "The upgrade dialog's primary button, which opens the service's Compute page (Render's words, w1/m693)",
  },
  "services.upgradeBadgeNotice": {
    message: "この機能を使うには、{link}してください。",
    description:
      "Popover of the upgrade badge beside a Free service's Shell and Disk sidebar items (Render's words, w1/m693); {link} is a link whose text is services.upgradeBadgeLink, to the service's Compute page",
  },
  "services.upgradeBadgeLink": {
    message: "コンピュートプランをアップグレード",
    description:
      "Link text inside services.upgradeBadgeNotice, opening the service's Compute page (Render's words, w1/m693)",
  },
  "services.shellSampleWelcome": {
    message: "bex Shell へようこそ。",
    description:
      "First line of the sample terminal behind a Free service's Shell upgrade dialog, after a green ==> (Render's \"Welcome to Render Shell.\" with bex's name, w1/m693)",
  },
  "services.shellSampleIntro": {
    message: "シェルでは次のようなことができます：",
    description:
      "Line of the sample terminal behind a Free service's Shell upgrade dialog (Render's words, w1/m693)",
  },
  "services.shellSampleInteract": {
    message: "サービスをリモートで操作する",
    description:
      "Bullet line of the sample terminal behind a Free service's Shell upgrade dialog, after \" - \" (Render's words, w1/m693)",
  },
  "services.shellSampleCareful": {
    message: "気をつけてください、宇宙飛行士！ここは稼働中の本番環境です。",
    description:
      "Line of the sample terminal behind a Free service's Shell upgrade dialog, after an astronaut emoji (Render's words, w1/m693)",
  },
  "services.shellManageKeys": {
    message: "SSH 公開鍵を管理",
    description: "Link from a service shell page to account SSH key settings",
  },
  "services.shellUnavailableTitle": {
    message: "シェルアクセスは利用できません",
    description: "Unavailable SSH connection card title",
  },
  "services.shellUnavailableBody": {
    message:
      "シェルアクセスには、稼働中の有料の Web、プライベート、またはバックグラウンドサービスと、有効な SSH ゲートウェイが必要です。",
    description: "Unavailable SSH connection card explanation",
  },
  "services.shellWebTitle": {
    message: "Web シェル",
    description: "In-browser terminal card title",
  },
  "services.shellHeaderCommand": {
    message: "SSH コマンド:",
    description:
      "Label before the copy-ready ssh command in the Shell page's header line (Render's \"SSH command:\", w1/198)",
  },
  "services.shellHeaderWithoutSsh": {
    message: "SSH を設定せずに、サービス内でコマンドを実行できます。",
    description:
      "The Shell page's header line when the caller may not open a shell, so no ssh command is shown (Render's words, w1/198)",
  },
  "services.shellHeaderNeedsKey": {
    message: "{intro}SSH を使うには、{link}",
    description:
      "The Shell page's header line when the caller has no SSH key (Render's words, w1/198); {link} is a link whose text is services.shellHeaderAddKeyLink, to the add-key form in Settings",
  },
  "services.shellHeaderAddKeyLink": {
    message: "SSH 公開鍵を追加してください。",
    description:
      "Link text inside services.shellHeaderNeedsKey, opening the add-key form in Settings (Render's words, w1/198)",
  },
  "services.shellHeaderRedeploy": {
    message:
      "{intro}{link} アクセスを有効にするには、サービスを再デプロイしてください。",
    description:
      "The Shell page's header line when the caller may use the shell but no release of the service has gone live (Render's words, w1/251); {link} is a link reading SSH, to the SSH docs",
  },
  "services.shellHeaderCronRedeploy": {
    message:
      "{intro}シェルアクセスを有効にするには、Cron Job を再デプロイしてください。",
    description:
      "The Shell page's header line for a cron job when the caller may use the shell but no release has gone live (w38/m1053; cron jobs do not support SSH)",
  },
  "services.shellHeaderOffline": {
    message:
      "{intro}{link} で接続できるのは実行中のサービスのみです。現在、このサービスは実行されていません。",
    description:
      "Shell header for a released service with no ready instance. {link} is SSH documentation.",
  },
  "services.shellNoRunningInstance": {
    message: "このサービスにはまだ実行中のインスタンスがありません。",
    description: "Reason in the Shell terminal when no release has gone live.",
  },
  "services.shellConnecting": {
    message: "接続しています…",
    description:
      "Web shell: beside the spinner at the terminal's cursor while a session starts (Render's words, w1/203)",
  },
  "services.shellStillConnecting": {
    message: "まだ接続しています…",
    description:
      "Web shell: replaces services.shellConnecting beside the spinner once a session has been starting for 6 seconds (Render's words, w1/203)",
  },
  "services.shellReconnecting": {
    message: "再接続しています…",
    description:
      "Web shell status bar while a dropped session tries again (Render's words)",
  },
  "services.shellDisconnected": {
    message: "シェルの接続が切れました。",
    description:
      "Web shell status bar line after the last reconnect try failed (Render's words)",
  },
  "services.shellExited": {
    message: "シェルが終了しました。",
    description:
      "Web shell status bar line when the shell exited cleanly (Render's words)",
  },
  "services.shellExitedWithCode": {
    message: "シェルがコード {code} で終了しました。",
    description:
      "Web shell status bar line when the shell exited with a non-zero code; {code} is the exit code (Render's words)",
  },
  "services.shellNoShell": {
    message: "このイメージには /bin/sh がないため、シェルを開始できません。",
    description:
      "Web shell status bar line when the service's image has no /bin/sh; the session ends for good (Render's words)",
  },
  "services.shellStartNew": {
    message: "新しいシェルを開始",
    description:
      "Button beside a web shell end line that opens a new session in the same terminal (Render's words)",
  },
  "services.shellMinimize": {
    message: "最小化",
    description:
      "Button that takes a maximized web shell terminal back into the page, beside its Maximize (Render's word)",
  },
  "services.shellConnect": {
    message: "シェルを開始",
    description: "Button that opens a web shell session",
  },
  "services.shellErrorGeneric": {
    message: "シェルを開始できませんでした。",
    description:
      "Web shell status bar line when the last reconnect try's shell never started (Render's words)",
  },
  "services.shellErrorUnavailable": {
    message:
      "このプラットフォームではブラウザー内シェルが有効になっていません。代わりに上の SSH コマンドを使用してください。",
    description:
      "Web shell: the reason shown as services.shellRefusedError's {message} when the browser transport is unconfigured (503); the SSH command is in the header above the terminal",
  },
  "services.shellAccessLimited": {
    message: "シェルアクセスは制限されています",
    description:
      "Web shell: title of the permission block in the terminal's place for a caller who may not open a shell, over the reason (Render's words, w1/253); a protected environment's refusal is titled environments.protectedDescription instead",
  },
  "services.shellRefusedForbidden": {
    message: "このサービスでシェルを開く権限がありません。",
    description:
      "Web shell: in the terminal's place when bex-api refused the caller a shell ticket (Render's words, w1/203)",
  },
  "services.shellRefusedGeneric": {
    message:
      "シェルを起動できませんでした。ページを再読み込みするか、サービスをもう一度手動でデプロイしてください。",
    description:
      "Web shell: in the terminal's place when bex-api refused a shell ticket for any other reason (Render's words, w1/203)",
  },
  "services.shellRefusedError": {
    message: "エラー: {message}",
    description:
      "Web shell: under services.shellRefusedGeneric; {message} is the server's reason for refusing the shell ticket (Render's words, w1/203)",
  },
  "services.shellInstanceLabel": {
    message: "インスタンス",
    description:
      "Words inside the Web Shell's instance picker, before the instance's suffix, as Render's button reads (w1/199)",
  },
  "services.shellInstancePickerLabel": {
    message: "インスタンスを選択",
    description:
      "The Web Shell's instance picker's label, read only by assistive technology (Render's visually hidden words, w1/199)",
  },
  "services.shellInstanceOnlyOne": {
    message:
      "このサービスにはインスタンスが 1 つしかありません。スケールアップすると、別のインスタンスにも SSH 接続できます。",
    description:
      "Tooltip on the Web Shell's read-only instance picker when the service runs one instance (Render's words)",
  },
  "services.shellInstanceUnavailable": {
    message: "{instance} は利用できません。",
    description:
      "Toast title when the instance the Shell was asked for, or was on, is gone; {instance} is the instance id's last part (Render's words)",
  },
  "services.shellInstanceConnected": {
    message: "現在は {instance} に接続しています。",
    description:
      "Toast text under shellInstanceUnavailable: the instance the Shell went to instead (Render's words)",
  },
  "services.actions": {
    message: "操作",
    description: "Accessible heading for service configuration row actions",
  },
  "services.statTotal": {
    message: "サービス合計",
    description: "Services page stat card label",
  },
  "services.statRunning": {
    message: "稼働中",
    description: "Services page stat card label",
  },
  "services.statSuspended": {
    message: "一時停止中",
    description: "Services page stat card label",
  },
  "services.cardTitle": {
    message: "サービス",
    description:
      "Services table card title, also used as the metrics page back-link",
  },
  "services.colName": {
    message: "名前",
    description: "Services table column header",
  },
  "services.colStatus": {
    message: "ステータス",
    description: "Services table column header",
  },
  "services.colUrl": {
    message: "URL",
    description: "Services table column header",
  },
  "services.colBlueprintName": {
    message: "Blueprint 名",
    description: "Immutable service name used to match Blueprint resources.",
  },
  "services.blueprintNameHelp": {
    message:
      "Blueprint マニフェストの services[].name には、この変更できない名前を使用してください。表示名や公開ホスト名は異なる場合があります。",
    description: "Immutable service name used to match Blueprint resources.",
  },
  "services.colSlug": {
    message: "スラッグ",
    description:
      "Service detail header fact (globally-unique platform-host segment, Render's slug field)",
  },
  "services.instancesSuspended": {
    message: "0（再開すると {n}）",
    description:
      "The header's Instances fact for a suspended service, which runs none; n is its configured count (w4/547)",
  },
  "services.instancesSleeping": {
    message: "0（復帰すると {n}）",
    description:
      "The header's Instances fact for a sleeping Free service, which runs none; n is its configured count (w4/547)",
  },
  "services.colInstances": {
    message: "インスタンス",
    description: "Services table column header (replica count — bex-native)",
  },
  "services.colRevision": {
    message: "リビジョン",
    description: "Services table column header (active revision — bex-native)",
  },
  "services.colCreated": {
    message: "作成日時",
    description: "Services table column header (relative age from createdAt)",
  },
  "services.colActions": {
    message: "操作",
    description: "Services table actions column header (screen-reader only)",
  },
  "services.statusRunning": {
    message: "稼働中",
    description: "Services table status badge",
  },
  "services.statusSuspended": {
    message: "一時停止中",
    description: "Services table status badge",
  },
  "services.statusSleeping": {
    message: "スリープ中",
    description:
      "Services status badge: a free-tier App auto-hibernated after idle (bex extension)",
  },
  "services.undeployedChangesSuspendedHint": {
    message:
      "保存した変更はまだ反映されていません。サービスを再開してからデプロイすると反映されます。",
    description:
      "Notice when a suspended service has saved settings that differ from the release it serves: no deploy can run until it resumes",
  },
  "services.undeployedChangesHint": {
    message:
      "保存した変更はまだ反映されていません。標準のデプロイを実行すると反映されます。",
    description:
      "Notice when saved settings differ from the running release, including Save only, cancellation, rollback or restart",
  },
  "services.undeployedChangesApplyingHint": {
    message: "保存した変更は、現在のデプロイが完了すると反映されます。",
    description:
      "Notice while an in-flight deploy already carries the saved settings, so no further deploy is needed (w4/m184)",
  },
  "services.undeployedChangesOverrideHint": {
    message:
      "このデプロイでは、このデプロイ用に選択した {running} を実行します。保存されているイメージは {saved} で、標準のデプロイを実行すると元に戻ります。",
    description:
      "Notice when a per-deploy image override (imageUrl/imgURL) runs a different image than the saved one: nothing was saved, and a standard deploy reverts to the saved image (w4/414)",
  },
  "services.statusSleepingHint": {
    message:
      "リソース節約のためスリープ中です。公開 URL への次のリクエストで起動します。",
    description:
      "Hint next to the Sleeping badge explaining free-tier auto-sleep + wake-on-request",
  },
  "services.statusPending": {
    message: "保留中",
    description: "Services table status badge",
  },
  "services.statusBuilding": {
    message: "ビルド中",
    description: "Services table status badge",
  },
  "services.statusDeploying": {
    message: "デプロイ中",
    description: "Services table status badge",
  },
  "services.statusCanceled": {
    message: "キャンセル済み",
    description:
      "Services table status badge for a service whose first-ever deploy the user canceled",
  },
  "services.statusDeleting": {
    message: "削除中",
    description:
      "Services status badge for a service whose deletion is finalizing",
  },
  "services.statusFailed": {
    message: "失敗",
    description: "Services table status badge",
  },
  "services.statusUnknown": {
    message: "不明",
    description: "Services table status badge for an unrecognized phase",
  },
  "services.actionsMenu": {
    message: "{name} の操作",
    description: "Accessible label for the per-row actions trigger",
  },
  "services.actionSuspend": {
    message: "一時停止",
    description: "Row action: park the service",
  },
  "services.actionResume": {
    message: "再開",
    description: "Row action: bring a suspended service back",
  },
  "services.actionRestart": {
    message: "再起動",
    description:
      "Row action: restart the service on the commit or image it is running",
  },
  "services.confirmSuspendTitle": {
    message: "{name} を一時停止しますか？",
    description: "Suspend confirmation dialog title",
  },
  "services.confirmSuspendBody": {
    message:
      "サービスはゼロにスケールダウンし、トラフィックの処理を停止します。URL と証明書は保持され、いつでも再開できます。",
    description:
      "Suspend confirmation dialog body, for the types served at a public host",
  },
  "services.confirmSuspendBodyNoUrl": {
    message:
      "サービスはゼロにスケールダウンし、実行を停止します。いつでも再開できます。",
    description:
      "Suspend confirmation dialog body, for private services and background workers — neither has a public URL or certificates to keep",
  },
  "services.confirmSuspendBodyStatic": {
    message:
      "一時停止中、サイトは配信を停止し、503 を返します。URL と証明書は保持され、いつでも再開できます。",
    description:
      "Suspend confirmation dialog body for a static site, which has no instances to scale to zero (w4/380)",
  },
  "services.suspendCronDescription": {
    message:
      "この Cron Job を一時停止すると、実行中のものはキャンセルされ、今後のスケジュール実行が停止します。いつでも再開できます。",
    description:
      "Cron suspension explanation in Settings and suspend confirmations; a suspend cancels the run in progress, as Render's does (w5/m775)",
  },
  "services.confirmRestartTitle": {
    message: "{name} を再起動しますか？",
    description: "Restart confirmation dialog title",
  },
  "services.confirmRestartBody": {
    message:
      "{name} は、現在実行中のコミットまたはイメージで再起動します。その後にプッシュされたコミットはデプロイされません。新しいインスタンスは、正常になった時点で古いものと入れ替わります。",
    description:
      "Restart confirmation dialog body (service header and services list). A restart keeps the running release, as on Render; it never picks up newer commits",
  },
  "services.confirmCancel": {
    message: "キャンセル",
    description: "Confirmation dialog cancel button",
  },
  "services.toastSuspendSuccess": {
    message: "{name} を一時停止しています…",
    description: "Toast shown after a suspend request is accepted",
  },
  "services.toastResumed": {
    message: "{name} を再開しました。",
    description:
      "Toast after a resume is accepted, Render's words (w3/m643); {name} is drawn in bold",
  },
  "services.toastResumeError": {
    message: "{name} の再開中にエラーが発生しました。もう一度お試しください。",
    description:
      "Toast when a resume fails and the server names no reason, Render's words (w3/m643); {name} is drawn in bold",
  },
  "services.toastRestartSuccess": {
    message: "{name} を再起動しています…",
    description: "Toast shown after a restart request is accepted",
  },
  "services.toastError": {
    message: "{name} を更新できませんでした。もう一度お試しください。",
    description: "Toast shown when a lifecycle action fails",
  },
  "services.errorTitle": {
    message: "サービスを読み込めませんでした",
    description: "Services list error card title",
  },
  "services.errorBody": {
    message:
      "bex-api へのリクエストが失敗しました。接続を確認して、もう一度お試しください。",
    description: "Services list error card body",
  },
  "services.emptyTitle": {
    message: "サービスはまだありません",
    description: "Services list empty state title",
  },
  "services.emptyBody": {
    message: "最初の App をデプロイすると、ここに表示されます。",
    description: "Services list empty state body",
  },
  "services.headerServiceId": {
    message: "サービス ID:",
    description: "Service-detail header metadata label for the service id",
  },
  "services.headerServicePhase": {
    message: "サービス",
    description:
      "Service-detail header label distinguishing operator/App phase from deploy status",
  },
  "services.headerLatestDeploy": {
    message: "最新のデプロイ",
    description: "Service-detail header label for the newest deploy status",
  },
  "services.headerDeployInstances": {
    message: "インスタンス:",
    description:
      "Service-detail header (w1/168, Render's most-recent-deploy bar): label before how many of the service's instances run its latest deploy, shown as \"1 / 2\"",
  },
  "services.headerDeployInstance": {
    message: "インスタンス:",
    description:
      'Service-detail header (w1/168): the same label when the service needs one instance in all ("1 / 1")',
  },
  "services.headerRuntime": {
    message: "ランタイム",
    description: "Service-detail header label for the selected runtime",
  },
  "services.headerMoreFacts": {
    message: "詳細情報",
    description:
      "Service-detail header toggle, phones only, that shows or hides the slug, instances, revision and age line",
  },
  "services.headerLastRun": {
    message: "最後に成功した実行",
    description:
      "Service-detail header: a cron job's second fact line, before the last successful run's date (Render's \"Last successful run <date>\", w3/m555)",
  },
  "services.headerLastRunUtc": {
    message: "UTC：{time}",
    description:
      'Service-detail header: the tooltip on a cron job\'s last successful run date, shown only when the viewer\'s zone is not UTC; {time} is the instant in UTC as "Nov 21 05:00:00 PM" (Render\'s "UTC: <date>", w3/m643)',
  },
  "services.headerRuns": {
    message: "実行",
    description:
      "Service-detail header: the word before a cron job's command on its first fact line (Render's \"Runs <command> <schedule>\", w3/m555)",
  },
  "services.headerRunsDockerCmd": {
    message: "{dockerfile} の {cmd}",
    description:
      "Service-detail header: what a Docker or image cron job with no command override runs; {cmd} is the code word CMD and {dockerfile} the Dockerfile's path, both shown as code (Render's \"CMD in Dockerfile\", w3/m555)",
  },
  "services.headerNoSuccessfulRuns": {
    message: "成功した実行はまだありません。",
    description:
      "Service-detail header: a cron job's second fact line before its first successful run (Render's text, w3/m555)",
  },
  "services.suspendedNoticeManual": {
    message: "手動で一時停止中",
    description:
      "Title of the notice under a suspended service's header when its owner suspended it (Render's \"Manually suspended\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeByYou": {
    message: "あなたにより一時停止中",
    description:
      "Title of the notice under a suspended service's header when its owner suspended it in a Hobby workspace; every other plan reads services.suspendedNoticeManual (Render's \"Suspended by you\", w3/m643)",
  },
  "services.suspendedNoticeTitle": {
    message: "一時停止中",
    description:
      "Title of the notice under a suspended service's header when no suspender is known (Render's fallback \"Suspended\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeByPlatform": {
    message: "bex により一時停止中",
    description:
      "Title of the notice under a suspended service's header when the platform suspended it for billing and the answer names no allowance (Render's \"Suspended by Render\", w3/107, w3/125)",
  },
  "services.suspendedNoticeCrashLoop": {
    message: "繰り返しクラッシュしたため、このサービスは一時停止されました",
    description:
      "Title of the notice under a suspended service's header when the platform suspended it for a crash loop (stuck_crashlooping; Render's title, w3/107)",
  },
  "services.suspendedNoticeBody": {
    message: "一時停止中のサービスには料金がかかりません。",
    description:
      "Body of the notice under a suspended service's header (Render's text, w3/m555, w3/107)",
  },
  "services.suspendedNoticeResume": {
    message: "サービスを再開",
    description:
      "The notice's inline action that resumes a suspended service (Render's \"Resume service\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeCrashLoopBody": {
    message:
      "24 時間のうちにサービスで複数回の障害が報告されたため、利用料金の請求を止めるためにサービスを自動的に一時停止しました。サービスのログを確認して問題を診断してください。解決したら、サービスを再開し、手動デプロイで{link}を実行できます。ご不明な点は{support}ください。",
    description:
      "Message of the notice under a crash-looped service's header ({link} = services.deployMenuClearCache, a link to bex's build-cache docs; Render's Stuck Crashlooping banner, w3/125)",
  },
  "services.suspendedNoticeViewLogs": {
    message: "サービスのログを表示",
    description:
      "A crash-looped service's notice action that opens its Logs (Render's \"View Service Logs\", w3/125)",
  },
  "services.suspendedNoticeResumeType": {
    message: "{type} を再開",
    description:
      "A crash-looped service's notice action that resumes it ({type} = the service-type badge label, e.g. Web Service; Render's \"Resume <type>\", w3/125)",
  },
  "services.suspendedNoticeFreeUsage": {
    message: "無料利用枠の上限に達しました",
    description:
      "Title of the notice under a service's header when spent Free instance hours suspended it (Render's Free Tier Usage Exceeded banner, w3/125)",
  },
  "services.suspendedNoticeFreeUsageBody": {
    message:
      "次の請求期間までサービスは一時停止されます。すぐに再開するには、コンピュートプランをアップグレードしてください。",
    description:
      "Message of the notice for a service spent Free instance hours suspended (Render's text, w3/125)",
  },
  "services.suspendedNoticeUpgradePlan": {
    message: "コンピュートプランをアップグレード",
    description:
      "The free-usage notice's action that opens the service's compute plan (Render's \"Upgrade compute plan\", w3/125)",
  },
  "services.suspendedNoticeHighEgress": {
    message: "サービスが一時停止されました",
    description:
      "Title of the notice under a Free web service's header when its traffic to the public internet suspended it (Render's \"Service suspended\", Free Tier High Egress, w5/m777)",
  },
  "services.suspendedNoticeHighEgressBody": {
    message:
      "サービスが開始した通信量が多いため、サービスは一時停止されました。すぐに再開するには、コンピュートプランをアップグレードしてください。",
    description:
      'Message of the high-egress notice (Render\'s text, whose "service-initiated traffic" links to its Free docs; bex has no such page, so it is plain text, w5/m777)',
  },
  "services.suspendedNoticeBandwidth": {
    message: "bex によりサービスが一時停止されました",
    description:
      "Title of the notice under a service's header when its workspace used its included bandwidth without a payment method (Render's \"Service suspended by Render\", Monthly Quota Exceeded, w3/125)",
  },
  "services.suspendedNoticeBandwidthBody": {
    message:
      "Hobby ワークスペースの帯域幅をすべて使用したため、サービスは一時停止されています",
    description:
      "Message of the bandwidth notice (Render's text, which names the Hobby plan, w3/125)",
  },
  "services.headerCopyServiceId": {
    message: "サービス ID をコピー",
    description: "Accessible label for the header's service-id copy button",
  },
  "services.headerCopyUrl": {
    message: "サービス URL をコピー",
    description: "Accessible label for the header's live-URL copy button",
  },
  "services.headerMoreUrls": {
    message: "その他の URL を表示",
    description:
      "Accessible label for the header's button that lists a service's other URLs (Render's \"Show more URLs\")",
  },
  "services.headerMoreUrlsList": {
    message: "その他の URL",
    description:
      "Accessible name of the header's list of a service's other URLs",
  },
  "services.headerInternalAddress": {
    message: "内部アドレス",
    description:
      "Label before a paid public service's internal <slug>:<port> under its URLs in the detail header, when it lists more than one (Render's \"Internal Address\", w4/835)",
  },
  "services.headerInternalAddresses": {
    message: "内部アドレス",
    description:
      'The same label when the service has more than one open port (Render\'s "Internal Addresses", w4/835)',
  },
  "services.headerInternalAddressHelp": {
    message: "このサービスへの接続に使うプライベートな host:port の値です。",
    description:
      "Tooltip on the info icon beside the header's Internal Address label (Render's note, w4/835)",
  },
  "services.headerInternalAddressesHelp": {
    message: "このサービスへの接続に使うプライベートな host:port の値です。",
    description:
      "The same tooltip when the service has more than one open port (Render's note, w4/835)",
  },
  "services.headerInternalAddressesShowMore": {
    message: "さらに {count} 件を表示",
    description:
      "After the header's first 12 internal addresses, as Render's: shows the rest; count is how many are hidden (w4/835)",
  },
  "services.headerInternalAddressesShowLess": {
    message: "表示を減らす",
    description:
      "At the end of the header's opened internal-address list of more than 12, as Render's: hides all but the first 12 again (w4/835)",
  },
  "services.headerCopied": {
    message: "クリップボードにコピーしました",
    description: "Toast after copying a value from the service-detail header",
  },
  "services.headerCopyError": {
    message: "クリップボードにコピーできませんでした",
    description: "Toast when a service-detail header copy fails",
  },
  "services.navLogs": {
    message: "ログ",
    description: "Service-detail nav item (logs tab)",
  },
  "services.navMetrics": {
    message: "メトリクス",
    description: "Service-detail nav item (metrics tab)",
  },
  "services.navRedirects": {
    message: "リダイレクト/リライト",
    description:
      "Service-detail nav item (static-site route rules page, Render's label)",
  },
  "services.navHeaders": {
    message: "ヘッダー",
    description:
      "Service-detail nav item (static-site response headers page, Render's label)",
  },
  "services.scalingTitle": {
    message: "オートスケーリング",
    description: "Scaling tab section heading",
  },
  "services.autoscaleMinInstances": {
    message: "最小インスタンス数",
    description:
      "Accessible name of the minimum-instances number input beside the autoscaling range slider",
  },
  "services.autoscaleMaxInstances": {
    message: "最大インスタンス数",
    description:
      "Accessible name of the maximum-instances number input beside the autoscaling range slider",
  },
  "services.scalingEnabled": {
    message: "オートスケーリングを有効にする",
    description: "Autoscaling enable/disable toggle label",
  },
  "services.scalingMinInstances": {
    message: "最小インスタンス数",
    description: "Autoscaling min instances input label",
  },
  "services.scalingMaxInstances": {
    message: "最大インスタンス数",
    description: "Autoscaling max instances input label",
  },
  "services.scalingTargetCPU": {
    message: "目標 CPU %",
    description: "Autoscaling target CPU utilization input label",
  },
  "services.scalingTargetMemory": {
    message: "目標メモリ %",
    description: "Autoscaling target memory utilization input label",
  },
  "services.scalingValidationMinMax": {
    message: "最小インスタンス数は最大インスタンス数以下にしてください。",
    description: "Autoscaling form validation when min exceeds max",
  },
  "services.scalingSave": {
    message: "保存",
    description: "Autoscaling form save button",
  },
  "services.scalingSaved": {
    message: "オートスケーリングの設定を保存しました。",
    description: "Autoscaling save success toast",
  },
  "services.scalingDisabled": {
    message: "オートスケーリングを無効にしました。",
    description: "Autoscaling disable success toast",
  },
  "services.scalingError": {
    message: "オートスケーリングの設定を更新できませんでした。",
    description: "Autoscaling save error toast",
  },
  "services.scalingDescription": {
    message:
      "CPU とメモリの使用率に基づいて、このサービスを自動的にスケールアップまたはスケールダウンします。",
    description: "Autoscaling card description",
  },
  "services.scalingOn": {
    message: "オートスケーリング オン",
    description: "Autoscaling main toggle label when enabled",
  },
  "services.scalingPaidOnly": {
    message:
      "オートスケーリングは有料プランで利用できます。有効にするにはアップグレードしてください。",
    description: "Autoscaling card explanation for a free service",
  },
  "services.computePlanPendingDeploy": {
    message:
      "現在 {runningPlan} で稼働中です。{savedPlan} は次回のデプロイで適用されます。",
    description:
      "Notice in the Compute section when a save-only compute plan change awaits deploy (w6/m795)",
  },
  "services.scalingPendingPaidDeploy": {
    message:
      "このサービスは現在 Free プランで稼働しています。オートスケーリングを有効にするには、保存済みのコンピュートプランをデプロイしてください。",
    description:
      "Autoscaling card explanation when a Free-running service has a saved paid upgrade awaiting deploy (w6/m795)",
  },
  "services.scalingPendingFreeDeploy": {
    message:
      "次回のデプロイで Free プランへダウングレードされる予定です。Free プランではオートスケーリングは利用できません。",
    description:
      "Autoscaling card explanation when a paid-running service has a saved Free downgrade awaiting deploy (w6/m795)",
  },
  "services.scalingManualPendingPaidDeploy": {
    message:
      "このサービスは現在 Free インスタンス 1 台で稼働しています。複数インスタンスへスケールするには、保存済みのコンピュートプランをデプロイしてください。",
    description:
      "Manual Scaling card description when a Free-running service has a saved paid upgrade awaiting deploy (w6/m795)",
  },
  "services.scalingManualPendingFreeDeploy": {
    message:
      "次回のデプロイで Free プランへダウングレードされる予定です。Free へのダウングレードが保留中の間は 2 インスタンス以上へスケールできません。",
    description:
      "Manual Scaling card description when a paid-running service has a saved Free downgrade awaiting deploy (w6/m795)",
  },
  "services.scalingPaidOnlyInactive": {
    message:
      "オートスケーリングの設定は保存されていますが、Free プランでは無効です。このサービスが有料プランに移行すると有効になります。保存した設定を削除するには、オートスケーリングをオフにしてください。",
    description:
      "Autoscaling card explanation for a free service carrying a stored autoscaling config (w4/365)",
  },
  "services.scalingProPlanOnly": {
    message:
      "オートスケーリングは Pro 以上のワークスペースプランで利用できます。このワークスペースは Hobby です。",
    description:
      "Autoscaling card notice on a Hobby workspace, followed by an Open Billing link (w7/m429)",
  },
  "services.scalingProPlanOnlyRunning": {
    message:
      "オートスケーリングにはワークスペースの Pro プラン以上が必要です。以下の有効なポリシーを無効にすると、手動で設定したインスタンス数に戻ります。",
    description:
      "Autoscaling card notice on a Hobby workspace whose service already autoscales, followed by an Open Billing link (w7/m429)",
  },
  "services.scalingMetricsUnavailableTitle": {
    message:
      "オートスケーリングは一時停止中です: 使用率メトリクスを取得できません",
    description:
      "Autoscaling card notice title while the operator cannot read the service's CPU and memory utilization (w4/m364)",
  },
  "services.scalingMetricsUnavailableBody": {
    message:
      "CPU とメモリの使用率を再び読み取れるようになるまで、サービスは現在のインスタンス数を維持します。オートスケーリングの設定は保存されています。",
    description:
      "Autoscaling card notice body while utilization metrics are unavailable (w4/m364)",
  },
  "services.scalingOff": {
    message: "オートスケーリング オフ",
    description: "Autoscaling main toggle label when disabled",
  },
  "services.scalingInstancesTitle": {
    message: "インスタンス数",
    description: "Autoscaling instances range-slider section heading",
  },
  "services.scalingInstancesHint": {
    message:
      "bex は、指定した範囲内でこのサービスのインスタンス数を調整します。",
    description: "Autoscaling instances range-slider section description",
  },
  "services.scalingRunningInstances_other": {
    message: "現在実行中: {count} 個のインスタンス",
    description:
      "Autoscaling card indicator showing the live running instance count (w10/m802)",
  },
  "services.scalingCPUTitle": {
    message: "目標 CPU 使用率",
    description: "Autoscaling CPU metric section heading",
  },
  "services.scalingCPUHint": {
    message:
      "平均 CPU 使用率がこの値を大きく上回る、または下回る場合、bex はそれに応じてインスタンスを追加または削除します。",
    description: "Autoscaling CPU metric section description",
  },
  "services.scalingMemoryTitle": {
    message: "目標メモリ使用率",
    description: "Autoscaling memory metric section heading",
  },
  "services.scalingMemoryHint": {
    message:
      "平均メモリ使用率がこの値を大きく上回る、または下回る場合、bex はそれに応じてインスタンスを追加または削除します。",
    description: "Autoscaling memory metric section description",
  },
  "services.scalingCancel": {
    message: "キャンセル",
    description: "Autoscaling form cancel button",
  },
  "services.scalingSaveChanges": {
    message: "変更を保存",
    description: "Autoscaling form save-changes button",
  },
  "services.scalingDisableConfirmTitle": {
    message: "オートスケーリングを無効にしますか？",
    description: "Autoscaling disable confirmation dialog title (w7/m43)",
  },
  "services.scalingDisableConfirmBody": {
    message:
      "サービスは、手動スケーリングで指定した固定数のインスタンスで実行されます。",
    description: "Autoscaling disable confirmation dialog body",
  },
  "services.scalingDisableConfirmAction": {
    message: "無効にする",
    description: "Autoscaling disable confirmation dialog confirm button",
  },
  "services.scalingEnableConfirmTitle": {
    message: "オートスケーリングを有効にしますか？",
    description:
      "Autoscaling enable confirmation dialog title, Render's (w4/m696)",
  },
  "services.scalingEnableConfirmBody": {
    message:
      "サービスがスケールアップすると、実行中の各インスタンスは同じコンピュートプランを使用し、それに応じて課金されます。",
    description:
      "Autoscaling enable confirmation dialog body: the billing note, Render's wording (w4/m696)",
  },
  "services.scalingEnableConfirmAction": {
    message: "有効にする",
    description: "Autoscaling enable confirmation dialog confirm button",
  },
  "services.scalingDisableCPUConfirmBody": {
    message:
      "CPU に基づくオートスケーリングを無効にすると、このサービスのオートスケーリングは完全に無効になります。よろしいですか？",
    description:
      "Autoscaling disable confirmation dialog body when the user turns off Target CPU while Target Memory is already off (w4/m696)",
  },
  "services.scalingDisableMemoryConfirmBody": {
    message:
      "メモリに基づくオートスケーリングを無効にすると、このサービスのオートスケーリングは完全に無効になります。よろしいですか？",
    description:
      "Autoscaling disable confirmation dialog body when the user turns off Target Memory while Target CPU is already off (w4/m696)",
  },
  "services.scalingManualTitle": {
    message: "手動スケーリング",
    description: "Scaling page: manual instance-count card title (w7/m43)",
  },
  "services.scalingManualDescription": {
    message:
      "自動的に負荷分散される複数のインスタンスを実行します。すべてのインスタンスは同じコンピュートプランを使用し、それに応じて課金されます。",
    description: "Scaling page: manual instance-count card description",
  },
  "services.scalingManualDescriptionFree": {
    message:
      "Free サービスは 1 つのインスタンスで実行されます。負荷分散された複数のインスタンスを実行するには、有料プランにアップグレードしてください。",
    description:
      "Scaling page: manual instance-count card description on the free plan",
  },
  "services.scalingManualInstances": {
    message: "インスタンス",
    description: "Scaling page: manual instance-count slider label",
  },
  "services.scalingDiskUnsupported": {
    message:
      "ディスクが接続されたサーバーではスケーリングはサポートされていません。",
    description:
      "Compute page notice replacing Autoscaling and Manual Scaling on a disk-backed service, Render's copy (w4/753)",
  },
  "services.scalingDiskChangeSettings": {
    message: "ディスク設定を変更",
    description:
      "Link after scalingDiskUnsupported to the service's Disk page, Render's copy (w4/753)",
  },
  "services.scalingMetricsTitle": {
    message: "最近のメトリクス",
    description: "Scaling page: recent-metrics section title (w7/m43)",
  },
  "services.scalingMetricsNote": {
    message: "過去 48 時間のメトリクスを表示しています。",
    description: "Scaling page: recent-metrics window note",
  },
  "services.scalingMetricsNoteWindow": {
    message: "{window} のメトリクスを表示しています。",
    description:
      "Scaling page: recent-metrics window note while a drag zooms the card; window is the zoomed span, e.g. Dec 9, 3:04 PM – 5:10 PM (Render's wording, w37/005)",
  },
  "services.scalingMetricsViewAll": {
    message: "すべてのメトリクスを表示",
    description: "Scaling page: link to the full Metrics tab",
  },
  "services.scalingMetricsMemory": {
    message: "平均メモリ使用率",
    description: "Scaling page: averaged memory utilization chart title",
  },
  "services.scalingMetricsCPU": {
    message: "平均 CPU 使用率",
    description: "Scaling page: averaged CPU utilization chart title",
  },
  "services.scalingMetricsAcross": {
    message: "全インスタンス",
    description: "Scaling page: recent-metrics chart subtitle",
  },
  "services.scalingMetricsEmpty": {
    message: "過去 48 時間のデータはありません",
    description: "Scaling page: recent-metrics empty state",
  },
  "services.navEnvironment": {
    message: "環境",
    description: "Service-detail nav item (environment variables tab)",
  },
  "services.envTitle": {
    message: "環境変数",
    description: "Environment tab card title",
  },
  "services.envDescription": {
    message:
      "環境ごとの設定とシークレットを設定し、コードからその値を読み取ります。",
    description: "Environment tab card description",
  },
  "services.envColKey": {
    message: "キー",
    description: "Environment table column header (variable name)",
  },
  "services.envColValue": {
    message: "値",
    description: "Environment table column header (variable value)",
  },
  "services.envShowMore": {
    message: "さらに表示",
    description:
      "Under an environment list of 10 or more rows: opens the list, which scrolls in a capped box until then",
  },
  "services.envShowLess": {
    message: "表示を減らす",
    description:
      "Under an opened environment list of 10 or more rows: caps its height again",
  },
  "services.envManifestManaged": {
    message: "Blueprint で管理",
    description:
      "Badge on an environment row the service's render.yaml declares with a value, which the next Blueprint sync writes back",
  },
  "services.envManifestManagedBody": {
    message:
      "この変数はサービスの render.yaml で宣言されています。ここで変更できますが、次の Blueprint 同期でファイルの値に戻ります。",
    description:
      "Note under an environment row the service's render.yaml declares: it can be edited here, and the next Blueprint sync restores the file's value",
  },
  "services.envShowSecret": {
    message: "シークレットを表示",
    description:
      "Linked environment group row button to reveal a masked value (Render's Show secret)",
  },
  "services.envShowSecretOne": {
    message: "{name} のシークレットを表示",
    description:
      "Accessible name of a linked environment group row's Show secret button naming the variable",
  },
  "services.envHideSecret": {
    message: "シークレットを非表示",
    description:
      "Linked environment group row button to re-mask a revealed value (Render's Hide secret)",
  },
  "services.envHideSecretOne": {
    message: "{name} のシークレットを非表示",
    description:
      "Accessible name of a linked environment group row's Hide secret button naming the variable",
  },
  "services.envCopyValue": {
    message: "値をコピー",
    description:
      "Linked environment group row button to copy one variable's value (Render's Copy value)",
  },
  "services.envCopyValueOne": {
    message: "{name} の値をコピー",
    description:
      "Accessible name of a linked environment group row's Copy value button naming the variable",
  },
  "services.envRevealError": {
    message: "値を読み込めませんでした。",
    description: "Environment row inline error when a value reveal fails",
  },
  "services.envEmptyTitle": {
    message: "環境変数はありません",
    description: "Environment tab empty-state title",
  },
  "services.envEmptyBody": {
    message: "変数を追加して、このサービスを設定します。",
    description: "Environment tab empty-state body",
  },
  "services.envUnavailableTitle": {
    message: "環境変数は利用できません",
    description:
      "Environment tab state when the secret store is unconfigured (503)",
  },
  "services.envUnavailableBody": {
    message: "このデプロイ環境ではシークレットストアが設定されていません。",
    description: "Environment tab unavailable-state body",
  },
  "services.envForbiddenTitle": {
    message: "権限がありません",
    description: "Environment tab state when the caller lacks permission (403)",
  },
  "services.envForbiddenBody": {
    message: "このサービスの環境変数を表示する権限がありません。",
    description: "Environment tab forbidden-state body",
  },
  "services.envErrorTitle": {
    message: "環境変数を読み込めませんでした",
    description: "Environment tab generic error title",
  },
  "services.envErrorBody": {
    message: "問題が発生しました。もう一度お試しください。",
    description: "Environment tab generic error body",
  },
  "services.envAdd": {
    message: "変数を追加",
    description: "Environment tab button to open the add-variable form",
  },
  "services.envExport": {
    message: "エクスポート",
    description:
      "Environment tab button that downloads all service variables as dotenv",
  },
  "services.envExportSuccess": {
    message: "{file} をダウンロードしました",
    description:
      'Toast after Download .env saved the file, naming it, in Render\'s words ("Downloaded <file>", w4/771); {file} is the file name',
  },
  "services.envExportError": {
    message:
      "環境変数をすべてエクスポートできませんでした。ファイルはダウンロードされていません。",
    description:
      "Fail-closed toast when any environment value cannot be revealed",
  },
  "services.envEdit": {
    message: "編集",
    description: "Environment row button to edit a variable's value",
  },
  "services.envDelete": {
    message: "削除",
    description: "Environment row button to remove a variable",
  },
  "services.envValueFor": {
    message: "{name} の値",
    description:
      "Accessible name for a Value textbox once its Key is set (m101/t013)",
  },
  "services.envDeleteOne": {
    message: "{name} を削除",
    description:
      "Accessible name for a Delete button once its Key is set (m101/t013)",
  },
  "services.envSave": {
    message: "保存",
    description: "Environment add/edit form save button",
  },
  "services.envCancel": {
    message: "キャンセル",
    description: "Environment add/edit form cancel button",
  },
  "services.envKeyPlaceholder": {
    message: "NAME_OF_VARIABLE",
    description: "Environment add-variable key input placeholder",
  },
  "services.envValuePlaceholder": {
    message: "値",
    description: "Environment value input placeholder",
  },
  "services.envGenerate": {
    message: "生成",
    description: "Generate a cryptographically random environment value",
  },
  "services.envGeneratePlaceholder": {
    message: "保存時に安全に生成されます",
    description:
      "Environment value placeholder while server generation is selected",
  },
  "services.envInvalidKey": {
    message:
      "英数字、ドット、ハイフン、アンダースコアを 253 文字以内で使用してください。「.」のみ、または「..」で始まる名前は使えません。",
    description:
      "Environment add-variable validation message for an invalid key",
  },
  "services.envKeyRule": {
    message:
      "環境変数のキーには英字、数字、'_'、'-'、'.' のみ使用でき、数字で始めることはできません。",
    description:
      "Environment add-variable validation message: Render's key rule (no leading digit), in Render's words (w4/m739)",
  },
  "services.envKeySingle": {
    message: "キーを単独のアンダースコアまたはピリオドにすることはできません。",
    description:
      "Environment add-variable validation message: a key that is a lone _ or . (Render's rule, w4/m739)",
  },
  "services.envDeleteConfirmTitle": {
    message: "{key} を削除しますか？",
    description: "Environment delete-confirmation dialog title",
  },
  "services.envDeleteConfirmBody": {
    message: "この変数なしでサービスが再デプロイされます。",
    description: "Environment delete-confirmation dialog body",
  },
  "services.envRolloutNote": {
    message: "変更を反映するため、サービスを再デプロイしています。",
    description:
      "Toast description after an env-var write (bex rolls the pods)",
  },
  "services.envSaveSuccess": {
    message: "{key} を保存しました",
    description: "Toast on a successful env-var add/update",
  },
  "services.envSaveError": {
    message: "{key} を保存できませんでした",
    description: "Toast on a failed env-var add/update",
  },
  "services.envDeleteSuccess": {
    message: "{key} を削除しました",
    description: "Toast on a successful env-var delete",
  },
  "services.envDeleteError": {
    message: "{key} を削除できませんでした",
    description: "Toast on a failed env-var delete",
  },
  "services.secretFilesTitle": {
    message: "シークレットファイル",
    description: "Environment tab secret-files section title",
  },
  "services.secretFilesDescription": {
    message:
      "シークレットデータを含むプレーンテキストファイル（.env ファイルや秘密鍵など）を保存します。ビルド時と実行時に、アプリのルートディレクトリまたは /etc/secrets/<ファイル名> から読み取れます。",
    description:
      "Environment tab secret-files section description: Render's Secret Files card for a service that has its files during builds and at runtime (w4/m738)",
  },
  "services.secretFilesDescriptionBuild": {
    message:
      "シークレットデータを含むプレーンテキストファイル（.env ファイルや秘密鍵など）を保存します。ビルド時に、アプリのルートディレクトリまたは /etc/secrets/<ファイル名> から読み取れます。",
    description:
      "Secret Files description for a static site or a build source, which have their files during builds only, as Render's card says (w4/m738)",
  },
  "services.secretFilesDescriptionRuntime": {
    message:
      "シークレットデータを含むプレーンテキストファイル（.env ファイルや秘密鍵など）を保存します。実行時に、アプリのルートディレクトリまたは /etc/secrets/<ファイル名> から読み取れます。",
    description:
      "Secret Files description for an image service or a service a build source builds, which have their files at runtime only, as Render's card says (w4/m738)",
  },
  "services.secretFileColName": {
    message: "ファイル名",
    description: "Secret-files table column header (file name)",
  },
  "services.secretFileColContent": {
    message: "内容",
    description: "Secret-files table column header (file body)",
  },
  "services.secretFileLoadError": {
    message: "このシークレットファイルの内容を読み込めませんでした。",
    description:
      "Toast when one secret file's contents cannot be read outside its dialog",
  },
  "services.secretFileRevealError": {
    message:
      "このシークレットファイルの内容を読み込めませんでした。ダイアログを閉じて、もう一度お試しください。",
    description:
      "Shown in the secret-file dialog when reading the stored contents fails.",
  },
  "services.secretFilesEmptyTitle": {
    message: "シークレットファイルはありません",
    description: "Secret-files empty-state title",
  },
  "services.secretFilesEmptyBody": {
    message:
      "ファイルを追加して、シークレットの内容をこのサービスにマウントします。",
    description: "Secret-files empty-state body",
  },
  "services.secretFilesUnavailableTitle": {
    message: "シークレットファイルは利用できません",
    description:
      "Secret-files state when the secret store is unconfigured (503)",
  },
  "services.secretFilesUnavailableBody": {
    message: "このデプロイ環境ではシークレットストアが設定されていません。",
    description: "Secret-files unavailable-state body",
  },
  "services.secretFilesForbiddenTitle": {
    message: "権限がありません",
    description: "Secret-files state when the caller lacks permission (403)",
  },
  "services.secretFilesForbiddenBody": {
    message: "このサービスのシークレットファイルを表示する権限がありません。",
    description: "Secret-files forbidden-state body",
  },
  "services.secretFilesErrorTitle": {
    message: "シークレットファイルを読み込めませんでした",
    description: "Secret-files generic error title",
  },
  "services.secretFilesErrorBody": {
    message: "問題が発生しました。もう一度お試しください。",
    description: "Secret-files generic error body",
  },
  "services.secretFileAdd": {
    message: "シークレットファイルを追加",
    description: "Secret-files button to open the add-file form",
  },
  "services.secretFileNamePlaceholder": {
    message: "filename.ext",
    description: "Secret-files add-file name input placeholder",
  },
  "services.secretFileContentPlaceholder": {
    message: "ファイルの内容",
    description: "Secret-files content input placeholder",
  },
  "services.secretFileInvalidName": {
    message:
      "英数字、ドット、ハイフン、アンダースコアを 253 文字以内で使用してください。「.」や「..」は使えません。",
    description: "Secret-files add-file validation message for an invalid name",
  },
  "services.secretFileNameRule": {
    message:
      "ファイル名には英字、数字、'_'、'-'、'.' のみ使用でき、英字または '.' で始める必要があります。",
    description:
      "Secret-file name rule (starts with a letter or .), in Render's words: the validation message, and the neutral hint under a new row before the user types (w4/m739)",
  },
  "services.secretFileDeleteConfirmTitle": {
    message: "{name} を削除しますか？",
    description: "Secret-file delete-confirmation dialog title",
  },
  "services.secretFileDeleteConfirmBody": {
    message: "このファイルなしでサービスが再デプロイされます。",
    description: "Secret-file delete-confirmation dialog body",
  },
  "services.secretFileSaveSuccess": {
    message: "{name} を保存しました",
    description: "Toast on a successful secret-file add/update",
  },
  "services.secretFileSaveError": {
    message: "{name} を保存できませんでした",
    description: "Toast on a failed secret-file add/update",
  },
  "services.secretFileDeleteSuccess": {
    message: "{name} を削除しました",
    description: "Toast on a successful secret-file delete",
  },
  "services.secretFileDeleteError": {
    message: "{name} を削除できませんでした",
    description: "Toast on a failed secret-file delete",
  },
  "services.envGroupsTitle": {
    message: "環境グループ",
    description: "Environment tab env-groups section title",
  },
  "services.envGroupsDescription": {
    message:
      "このサービスや他のサービスにリンクできる、環境変数とシークレットファイルの再利用可能なまとまりです。",
    description: "Environment tab env-groups section description",
  },
  "services.envGroupsEmptyTitle": {
    message: "環境グループはありません",
    description: "Env-groups empty-state title",
  },
  "services.envGroupsEmptyBody": {
    message: "グループを作成して、サービス間で設定を共有します。",
    description: "Env-groups empty-state body",
  },
  "services.envGroupsUnavailableTitle": {
    message: "環境グループは利用できません",
    description: "Env-groups state when the secret store is unconfigured (503)",
  },
  "services.envGroupsUnavailableBody": {
    message: "このデプロイ環境ではシークレットストアが設定されていません。",
    description: "Env-groups unavailable-state body",
  },
  "services.envGroupsForbiddenTitle": {
    message: "権限がありません",
    description: "Env-groups state when the caller lacks permission (403)",
  },
  "services.envGroupsForbiddenBody": {
    message: "環境グループを表示する権限がありません。",
    description: "Env-groups forbidden-state body",
  },
  "services.envGroupsErrorTitle": {
    message: "環境グループを読み込めませんでした",
    description: "Env-groups generic error title",
  },
  "services.envGroupsErrorBody": {
    message: "問題が発生しました。もう一度お試しください。",
    description: "Env-groups generic error body",
  },
  "services.envGroupCreateSubmit": {
    message: "作成",
    description: "Env-groups create-group form submit button",
  },
  "services.envGroupNamePlaceholder": {
    message: "group-name",
    description: "Env-groups create-group name input placeholder",
  },
  "services.envGroupNameLabel": {
    message: "グループ名",
    description: "Env-groups create-group name input accessible label",
  },
  "services.envGroupInvalidName": {
    message: "グループ名を入力してください。",
    description:
      "Env-groups create-group validation message for an invalid name",
  },
  "services.envGroupLinked": {
    message: "リンク済み",
    description:
      "Env-groups badge: this group is linked to the current service",
  },
  "services.envGroupWorkspaceScope": {
    message: "ワークスペース",
    description: "Scope label for a workspace-scoped environment group",
  },
  "services.envGroupOutOfScope": {
    message:
      "スコープは {groupScope} ですが、このサービスは {serviceScope} にあります。変数とファイルは引き続き適用されます。",
    description:
      "Notice on a linked group whose scope no longer matches the service (w4/m238)",
  },
  "services.envGroupOutOfScopeNoEnvironment": {
    message:
      "スコープは {groupScope} ですが、このサービスには環境がありません。変数とファイルは引き続き適用されます。",
    description:
      "Notice on a linked group scoped to an environment while the service has none (w4/m238)",
  },
  "services.envGroupEmptyContents": {
    message: "変数やファイルはまだありません。",
    description: "Env-groups: shown when a group has no vars or secret files",
  },
  "services.envGroupKeyOverridden": {
    message: "このサービス自身の環境変数 {key} で上書きされています",
    description:
      "Tooltip on a linked group's key badge when a service variable of the same name shadows it at runtime (service wins)",
  },
  "services.envGroupFileOverridden": {
    message:
      "このサービス自身のシークレットファイル {name} で上書きされています",
    description:
      "Tooltip on a linked group's secret-file badge when a service secret file of the same name shadows it at runtime (service wins)",
  },
  "services.envGroupKeyShadowedByGroup": {
    message: "後から作成された {group} によって上書きされています",
    description:
      "Tooltip on a linked group's key badge when a MORE recently created linked group defines the same key and wins it",
  },
  "services.envGroupFileShadowedByGroup": {
    message: "後から作成された {group} によって上書きされています",
    description:
      "Tooltip on a linked group's secret-file badge when a MORE recently created linked group defines the same file name and wins it",
  },
  "services.envGroupOverriddenNote": {
    message:
      "取り消し線のキーは、このサービス自身の環境変数で上書きされています。",
    description:
      "Legend under a linked group's key list when at least one key is shadowed by a service variable",
  },
  "services.envGroupLink": {
    message: "リンク",
    description: "Env-groups button: attach this group to the current service",
  },
  "services.envGroupUnlink": {
    message: "リンク解除",
    description:
      "Env-groups button: detach this group from the current service",
  },
  "services.envGroupUnlinkAria": {
    message: "{name} のリンクを解除",
    description:
      "Accessible name of an env-group row's Unlink button on the service Environment tab, naming the group (w4/537)",
  },
  "services.envGroupLinkChoiceAria": {
    message: "{choice}：{name}",
    description:
      "Accessible name of the Link control's face and of a suspended service's plain Link/Unlink button: the choice it shows, then the group it acts on (w4/m740, w4/537)",
  },
  "services.envGroupLinkOptionsAria": {
    message: "{name} をリンクするその他の方法",
    description:
      "Accessible name of the chevron that opens the Link control's other choices (w4/m740)",
  },
  "services.envGroupUnlinkOptionsAria": {
    message: "{name} のリンクを解除するその他の方法",
    description:
      "Accessible name of the chevron that opens the Unlink dialog's other choices (w4/m740)",
  },
  "services.envGroupUnlinkConfirmTitle": {
    message: "環境グループのリンク解除",
    description:
      'Title of the dialog an Unlink opens first, Render\'s "Unlink Environment Group" (w4/m740)',
  },
  "services.envGroupUnlinkConfirmBody": {
    message: "{name} のリンクを解除してもよろしいですか？",
    description:
      "Body of the Unlink dialog, Render's; {name} is the group, shown bold (w4/m740)",
  },
  "services.linkChoiceRebuildDeploy": {
    message: "リンク、再ビルド、デプロイ",
    description:
      "Link control choice, Render's: links (or unlinks) the group, rebuilds the service and deploys it (w4/m740)",
  },
  "services.linkChoiceDeploy": {
    message: "リンクしてデプロイ",
    description:
      "Link control choice, Render's: links (or unlinks) the group and deploys the build the service serves (a static site rebuilds) (w4/m740)",
  },
  "services.linkChoiceRebuild": {
    message: "リンクして再ビルド",
    description:
      "Link control choice, Render's: a build source's choice: links (or unlinks) the group and builds the source (w4/m740)",
  },
  "services.linkChoiceRebuildApply": {
    message: "リンク、再ビルドして次回の実行で適用",
    description:
      "Link control choice, Render's: a cron job's choice: links (or unlinks) the group, rebuilds, and the next run uses it (w4/m740)",
  },
  "services.linkChoiceApply": {
    message: "リンクして次回の実行で適用",
    description:
      "Link control choice, Render's: a cron job's choice: links (or unlinks) the group and the next run uses it (w4/m740)",
  },
  "services.linkChoiceOnly": {
    message: "リンクのみ",
    description:
      "Link control choice, Render's: links (or unlinks) the group with no deploy; the service takes it at its next deploy (w4/m740)",
  },
  "services.unlinkChoiceRebuildDeploy": {
    message: "リンク解除、再ビルド、デプロイ",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group, rebuilds the service and deploys it (w4/m740)",
  },
  "services.unlinkChoiceDeploy": {
    message: "リンク解除してデプロイ",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group and deploys the build the service serves (a static site rebuilds) (w4/m740)",
  },
  "services.unlinkChoiceRebuild": {
    message: "リンク解除して再ビルド",
    description:
      "Unlink dialog choice, Render's: a build source's choice: links (or unlinks) the group and builds the source (w4/m740)",
  },
  "services.unlinkChoiceRebuildApply": {
    message: "リンク解除、再ビルドして次回の実行で適用",
    description:
      "Unlink dialog choice, Render's: a cron job's choice: links (or unlinks) the group, rebuilds, and the next run uses it (w4/m740)",
  },
  "services.unlinkChoiceApply": {
    message: "リンク解除して次回の実行で適用",
    description:
      "Unlink dialog choice, Render's: a cron job's choice: links (or unlinks) the group and the next run uses it (w4/m740)",
  },
  "services.unlinkChoiceOnly": {
    message: "リンク解除のみ",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group with no deploy; the service takes it at its next deploy (w4/m740)",
  },
  "services.envGroupDelete": {
    message: "削除",
    description: "Env-groups action: delete the group",
  },
  "services.envGroupDeleteConfirmTitle": {
    message: "{name} を削除しますか？",
    description: "Env-group delete-confirmation dialog title",
  },
  "services.envGroupDeleteConfirmBody": {
    message:
      "グループは、リンクされているすべてのサービスから外されます。この操作は元に戻せません。",
    description: "Env-group delete-confirmation dialog body",
  },
  "services.envGroupCreateSuccess": {
    message: "{name} を作成しました",
    description: "Toast on a successful env-group create",
  },
  "services.envGroupCreateError": {
    message: "{name} を作成できませんでした",
    description: "Toast on a failed env-group create",
  },
  "services.envGroupDeleteSuccess": {
    message: "グループを削除しました",
    description: "Toast on a successful env-group delete",
  },
  "services.envGroupDeleteError": {
    message: "グループを削除できませんでした",
    description: "Toast on a failed env-group delete",
  },
  "services.envGroupLinkSuccess": {
    message: "グループをリンクしました",
    description: "Toast on a successful env-group link",
  },
  "services.envGroupLinkError": {
    message: "グループをリンクできませんでした",
    description: "Toast on a failed env-group link",
  },
  "services.envGroupUnlinkSuccess": {
    message: "グループのリンクを解除しました",
    description: "Toast on a successful env-group unlink",
  },
  "services.envGroupUnlinkError": {
    message: "グループのリンクを解除できませんでした",
    description: "Toast on a failed env-group unlink",
  },
  "services.navSettings": {
    message: "設定",
    description: "Service-detail nav item (settings tab)",
  },
  "services.settingsNavigation": {
    message: "設定セクション",
    description: "Accessible label for the service settings section navigation",
  },
  "services.settingsDescription": {
    message:
      "このサービスの名前、インスタンスサイズ、その他の設定を構成します。",
    description: "Settings tab card description",
  },
  "services.generalTitle": {
    message: "一般",
    description:
      "Settings tab: first card heading, Render's 'General' section (w5/m52)",
  },
  "services.dataCenterHint": {
    message:
      "サービスが実行される場所です。bex のすべてのリソースは、作成時のリージョンにかかわらず、このデータセンターで実行されます。",
    description:
      "Hint under the service Settings → General card's read-only Data center row, which replaces Render's Region row (w10/m1021, ADR128)",
  },
  "services.editRowSave": {
    message: "変更を保存",
    description:
      "Shared editable-field row: save button shown while editing (Render parity)",
  },
  "services.editRowCancel": {
    message: "キャンセル",
    description: "Shared editable-field row: cancel button shown while editing",
  },
  "services.editRowOptional": {
    message: "任意",
    description:
      "Shared editable-field row: badge next to a label for an optional field",
  },
  "services.displayNameLabel": {
    message: "サービス名",
    description:
      "Settings tab row label for the mutable human-facing service name",
  },
  "services.displayNameHint": {
    message: "サービス ID は {id} のままで、URL やインフラは変わりません。",
    description:
      "Settings tab explanation that a display-name change preserves identity",
  },
  "services.displayNameEdit": {
    message: "サービス名を編集",
    description: "Accessible label for the service-name edit button",
  },
  "services.displayNameSuccess": {
    message: "サービス名を「{name}」に変更しました。",
    description: "Toast after setDisplayName succeeds",
  },
  "services.displayNameCleared": {
    message: "カスタムのサービス名をクリアしました。",
    description: "Toast after clearing displayName",
  },
  "services.displayNameRefreshFailed": {
    message:
      "名前を「{name}」に変更しましたが、このページを更新できませんでした。もう一度試すか、再読み込みして保存された名前を確認してください。",
    description:
      "Warning after a service rename committed but the page could not re-read the saved name; offers Try again",
  },
  "services.displayNameUnpublished": {
    message:
      "新しい名前は保存されましたが、このページにはまだ表示できません。再度編集する前に、通知の「再試行」を使うか、再読み込みしてください。",
    description:
      "Why the service name row is locked after a rename saved but its re-read failed",
  },
  "services.displayNameError": {
    message: "サービス名を変更できませんでした。もう一度お試しください。",
    description: "Toast after setDisplayName fails",
  },
  "services.settingsInstanceType": {
    message: "コンピュートプラン",
    description: "Settings tab row label for the App's current plan/tier",
  },
  "services.settingsNoInstanceType": {
    message: "コンピュートプランが設定されていません",
    description: "Settings tab state for an untiered (bare-CR) App",
  },
  "services.settingsUpdate": {
    message: "更新",
    description: "Settings tab link to the compute-plan picker",
  },
  "services.settingsMaxShutdownDelay": {
    message: "最大シャットダウン遅延",
    description: "Settings row label for the graceful SIGTERM window",
  },
  "services.settingsMaxShutdownDelayHint": {
    message:
      "SIGTERM の後、プロセスを強制停止するまで 1 〜 300 秒待機します（デフォルトは 30）。",
    description: "Settings row help for the shutdown-delay range",
  },
  "services.maxShutdownDelayDiskReason": {
    message: "永続ディスクがあるサービスのシャットダウン遅延は変更できません。",
    description:
      "Settings hint replacing the range on a service with a disk (Render's rule, render.com/docs/disks); a link to the Disk tab follows",
  },
  "services.maxShutdownDelayDiskLink": {
    message: "ディスクを表示",
    description:
      "Link after maxShutdownDelayDiskReason to the service's Disk tab",
  },
  "services.maxShutdownDelayEdit": {
    message: "最大シャットダウン遅延を編集",
    description: "Accessible label for the shutdown-delay edit button",
  },
  "services.maxShutdownDelaySuccess": {
    message:
      "最大シャットダウン遅延を更新しました。新しいデプロイが開始されました。",
    description: "Toast after setMaxShutdownDelay succeeds",
  },
  "services.maxShutdownDelayRangeError": {
    message: "{min} 〜 {max} の整数の秒数を入力してください。",
    description:
      "Inline validation message for a max shutdown delay outside 1–300 or not a whole number (w4/494)",
  },
  "services.maxShutdownDelayError": {
    message: "最大シャットダウン遅延を更新できませんでした。",
    description: "Toast after setMaxShutdownDelay fails",
  },
  "services.settingsHealthChecksTitle": {
    message: "ヘルスチェック",
    description: "Settings tab: Health Checks section card title",
  },
  "services.settingsHealthChecksDescription": {
    message:
      "サービスを監視するために bex が定期的にポーリングする HTTP パスを設定します。",
    description: "Settings tab: Health Checks section card description",
  },
  "services.settingsHealthCheckPath": {
    message: "ヘルスチェックパス",
    description: "Settings tab: health-check path row label",
  },
  "services.settingsHealthCheckPathHint": {
    message:
      "サービスが正常かどうかを判断するために bex がポーリングする HTTP パスです。5 秒以内に 2xx または 3xx を返す必要があり、60 秒間連続して失敗するとインスタンスが再起動されるため、負荷の小さいルートを指定してください。空欄にすると、プロセスがポートで待ち受けているかどうかだけを確認します。2xx を返す負荷の小さいルートがない場合は、こちらが適切です。",
    description: "Settings tab: health-check path row hint text",
  },
  "services.settingsHealthCheckPathPlaceholder": {
    message: "空欄: ポートのみ確認",
    description: "Settings tab: health-check path input placeholder",
  },
  "services.settingsHealthCheckPathEdit": {
    message: "ヘルスチェックパスを編集",
    description:
      "Settings tab: accessible label for the health-check path edit-pencil button",
  },
  "services.healthCheckPathSuccess": {
    message:
      "ヘルスチェックパスを更新しました。新しいデプロイが開始されました。",
    description: "Toast after setHealthCheckPath succeeds",
  },
  "services.healthCheckPathError": {
    message: "ヘルスチェックパスを更新できませんでした。",
    description: "Toast after setHealthCheckPath fails",
  },
  "services.settingsPortTitle": {
    message: "ポート",
    description: "Settings tab: Port section card title",
  },
  "services.settingsPortDescription": {
    message:
      "コンテナが待ち受けるポートです。bex はこのポートにトラフィックをルーティングし、$PORT として渡します。",
    description: "Settings tab: Port section card description",
  },
  "services.settingsPort": {
    message: "ポート",
    description: "Settings tab: service port row label",
  },
  "services.settingsPortHint": {
    message:
      "コンテナが待ち受けるポートです（デフォルトは {port}）。bex はこのポートにトラフィックをルーティングし、$PORT として渡します。Render と同様に、サービスの PORT 環境変数がある場合はそちらが優先されます。保存すると新しいデプロイが開始され、インスタンスが再起動されます。",
    description: "Settings tab: service port row hint text",
  },
  "services.settingsPortDetected": {
    message: "検出: {port}",
    description:
      "Settings tab: port placeholder for a service whose serving port bex detected from the listener its process binds, while it names no port of its own (w8/338)",
  },
  "services.settingsPortDetectedHint": {
    message:
      "bex はサービスがポート {port} で待ち受けていることを検出し、そのポートにトラフィックをルーティングしています。Render と同様に、$PORT は {defaultPort} のままです。ポートを入力すると、そのポートを設定できます。bex はそのポートにトラフィックをルーティングし、$PORT として渡します。保存すると新しいデプロイが開始され、インスタンスが再起動されます。",
    description:
      "Settings tab: service port row hint for a service serving on a detected port; PORT stays the default (w8/177, w8/267, w8/338)",
  },
  "services.settingsPortImageHint": {
    message:
      "このサービスは、イメージの EXPOSE 命令からポートを取得します。ここでポートを設定すると、bex がルーティング、ヘルスチェック、$PORT として渡す対象のプライマリリスナーを選択します。イメージで宣言されている他の TCP ポートは引き続き公開されます。クリアすると、再びイメージのポートを使用します。保存すると新しいデプロイが開始され、インスタンスが再起動されます。",
    description:
      "Settings tab: service port row hint for an image-port service (a Docker-built or prebuilt-image web or private service) whose ports come from its image's EXPOSE instructions; a blank port returns it to the image's (w6/m148, w4/m243, w4/m323)",
  },
  "services.settingsPortEdit": {
    message: "ポートを編集",
    description:
      "Settings tab: accessible label for the service port edit-pencil button",
  },
  "services.portRangeError": {
    message: "{min} 〜 {max} のポートを入力してください。",
    description:
      "Validation message for a port outside the range the container can bind",
  },
  "services.portSuccess": {
    message: "ポートを更新しました。新しいデプロイをロールアウトしています。",
    description: "Toast after setPort succeeds",
  },
  "services.portError": {
    message: "ポートを更新できませんでした。",
    description: "Toast after setPort fails",
  },
  "services.settingsNotificationsTitle": {
    message: "通知",
    description: "Settings tab: Notifications section card title",
  },
  "services.settingsNotificationsDescription": {
    message: "このサービスについて受け取るデプロイ通知を選択します。",
    description: "Settings tab: Notifications section card description",
  },
  "services.notificationsLabel": {
    message: "サービスの通知",
    description: "Settings tab: service notification policy label",
  },
  "services.notificationsHint": {
    message:
      "このサービスについて受け取る通知を設定します。この設定はワークスペースの既定の設定より優先されます。",
    description:
      "Settings tab: the service notification row's help, Render's words for every type but a cron job (w1/m1125)",
  },
  "services.notificationsLabelCron": {
    message: "Cron Job の通知",
    description:
      "Settings tab: a cron job's notification row label, Render's \"Cron Job Notifications\" (w1/m1125)",
  },
  "services.notificationsHintCron": {
    message:
      "この Cron Job について受け取る通知を設定します。この設定はワークスペースの既定の設定より優先されます。",
    description:
      "Settings tab: a cron job's notification row help, Render's words (w1/m1125)",
  },
  "services.notificationsEdit": {
    message: "サービスの通知を編集",
    description: "Accessible label for the service-notifications edit button",
  },
  "services.notificationsEditCron": {
    message: "Cron Job の通知を編集",
    description:
      "Accessible label for a cron job's notification row edit button (w1/m1125)",
  },
  "services.notificationsOptionDefault": {
    message: "ワークスペースの既定値を使用（{level}）",
    description:
      "Service notification option: inherit workspace default; {level} is the workspace's saved level (e.g. Only failure notifications)",
  },
  "services.notificationsOptionDefaultUnknown": {
    message: "ワークスペースの既定値を使用",
    description:
      "Service notification option: inherit workspace default, while the workspace level is loading or unreadable",
  },
  "services.notificationsOptionAll": {
    message: "すべての通知",
    description: "Service notification option: all lifecycle mail",
  },
  "services.notificationsOptionFailure": {
    message: "失敗の通知のみ",
    description: "Service notification option: failures only",
  },
  "services.notificationsOptionNone": {
    message: "なし",
    description: "Service notification option: no mail",
  },
  "services.notificationsSuccess": {
    message: "サービスの通知設定を更新しました。",
    description: "Toast after notification policy update succeeds",
  },
  "services.notificationsError": {
    message: "サービスの通知設定を更新できませんでした。",
    description: "Toast after notification policy update fails",
  },
  "services.notifyOnFailLabel": {
    message: "デプロイ失敗の通知",
    description: "Settings tab: notifyOnFail row label",
  },
  "services.notifyOnFailHint": {
    message:
      "デフォルトでは各メンバー自身の通知設定に従います。このサービスだけ、強制的にオンまたはオフにすることもできます。",
    description: "Settings tab: notifyOnFail row hint text",
  },
  "services.notifyOnFailOptionDefault": {
    message: "メンバーの設定を使用",
    description: "notifyOnFail select option: default",
  },
  "services.notifyOnFailOptionNotify": {
    message: "常に通知",
    description: "notifyOnFail select option: notify",
  },
  "services.notifyOnFailOptionIgnore": {
    message: "通知しない",
    description: "notifyOnFail select option: ignore",
  },
  "services.notifyOnFailSuccess": {
    message: "通知設定を更新しました。",
    description: "Toast after setNotifyOnFail succeeds",
  },
  "services.notifyOnFailError": {
    message: "通知設定を更新できませんでした。",
    description: "Toast after setNotifyOnFail fails",
  },
  "services.planPickerTitle": {
    message: "コンピュートプラン",
    description:
      "Accessible name of the Compute section's plan cards, shown after Edit (w6/m483)",
  },
  "services.computeTitle": {
    message: "コンピュート",
    description:
      "Compute page: title of the section holding the service's compute plan (Render: 'Under Compute, click Edit', w6/m483)",
  },
  "services.computeStaticSiteNoPlan": {
    message:
      "Static Site はコンピュートインスタンスを実行しないため、コンピュートプランはありません。",
    description:
      "Compute page: a static site's Compute section in place of its plan and Edit; bex-api refuses a static site a plan (w4/840)",
  },
  "services.computePlanEdit": {
    message: "編集",
    description:
      "Compute section button that opens the compute plan cards (w6/m483)",
  },
  "services.planPickerFreeGroup": {
    message: "Free",
    description:
      "Plan-picker section label separating the Free tier from paid tiers",
  },
  "services.planPickerFreeSmtp": {
    message:
      "Free サービスは、SMTP ポート 25、465、587 でメールを送信できません。",
    description:
      "Plan picker note under the Free group: free instances are refused outbound SMTP, as on Render (w8/m127)",
  },
  "services.planPickerFreeLimits": {
    message:
      "Free インスタンスは一定時間アクティブでないとスリープします。SSH アクセス、スケーリング、ワンオフジョブ、永続ディスクには対応していません。",
    description:
      "Render's Free note on the web service plan pickers (its `freePlanNotice` for servers, without Render's \"one-off jobs\", which bex does not offer): beside the Free group's SMTP note on the Compute page, above the plan list on the create page with Free chosen (w4/m727)",
  },
  "services.freeSpinDownNotice": {
    message:
      "Free インスタンスは非アクティブ時にスリープするため、リクエストが 50 秒以上遅れることがあります。",
    description:
      "Render's notice at the top of a Free, not suspended web service's Events and Deploys pages (component `qN` in Render's dashboard bundle, w4/m727)",
  },
  "services.freeSpinDownUpgrade": {
    message: "今すぐアップグレード",
    description:
      "The spin-down notice's action, Render's \"Upgrade now\": opens the service's Compute page (w4/m727)",
  },
  "services.freeUsageNotice": {
    message: "{link}を確認してください。",
    description:
      "Render's notice on a Free service's Settings → General, under its compute plan. {link} is services.freeUsageNoticeLink, a link to the Billing page's included usage. Render's sentence goes on \", or learn about free service limits\" with a link to its Free docs page, which bex's docs do not have yet (w4/m727)",
  },
  "services.freeUsageNoticeLink": {
    message: "残りの無料利用枠",
    description:
      "The link in services.freeUsageNotice, Render's \"remaining free usage\": the Billing page's included usage (w4/m727)",
  },
  "services.planPickerPaidSmtp": {
    message:
      "有料サービスは、STARTTLS を使用してポート 587 または 2525 でメールを送信できます。ポート 25 と 465 は、どのプランでも利用できません。",
    description:
      "Plan picker note under the Paid group: outbound SMTP ports paid services may use (w8/m127)",
  },
  "services.planPickerLegacyFreeWorker": {
    message:
      "このバックグラウンドワーカーは Free プランですが、バックグラウンドワーカーは Free を利用できなくなりました。引き続き稼働します。有料のコンピュートプランを選択すると Free から移行し、元には戻せません。",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredWorker": {
    message:
      "このバックグラウンドワーカーにはコンピュートプランがなく、バックグラウンドワーカーは Free を利用できなくなりました。引き続き稼働します。有料のコンピュートプランを選択して設定してください。",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerLegacyFreePrivateService": {
    message:
      "このプライベートサービスは Free プランですが、プライベートサービスは Free を利用できなくなりました。引き続き稼働します。有料のコンピュートプランを選択すると Free から移行し、元には戻せません。",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredPrivateService": {
    message:
      "このプライベートサービスにはコンピュートプランがなく、プライベートサービスは Free を利用できなくなりました。引き続き稼働します。有料のコンピュートプランを選択して設定してください。",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerLegacyFreeCronJob": {
    message:
      "この Cron Job は Free プランですが、Cron Job は Free を利用できなくなりました。引き続き稼働します。有料のコンピュートプランを選択すると Free から移行し、元には戻せません。",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredCronJob": {
    message:
      "この Cron Job にはコンピュートプランがなく、Cron Job は Free を利用できなくなりました。引き続き稼働します。有料のコンピュートプランを選択して設定してください。",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerPaidGroup": {
    message: "有料",
    description: "Plan-picker section label for the paid tier ladder",
  },
  "services.planCurrent": {
    message: "現在",
    description:
      "Plan picker: badge on the instance type the service is on now",
  },
  "services.planPickerCancel": {
    message: "キャンセル",
    description: "Plan-picker footer button: discard the selection",
  },
  "services.planPickerSave": {
    message: "保存",
    description:
      'Compute section footer button: confirm the plan change ("Select a new compute plan and click Save", render.com/docs/compute-plans)',
  },
  "services.reviewComputeLead": {
    message: "コンピュートの選択内容を確認してください。",
    description:
      "Service and cron job plan review: the lead of a compute plan change's review (Render's copy, w3/132)",
  },
  "services.reviewAdditionalInstances": {
    message: "追加インスタンス",
    description:
      "Service plan review: label of the line item pricing every fixed instance beyond the first (Render's copy, w3/132)",
  },
  "services.reviewInstanceCount_other": {
    message: "{count} 個のインスタンス",
    description:
      "Service plan review: the Additional instances line's figure, the count of instances beyond the first (Render's copy, w3/132)",
  },
  "services.reviewUpdateCompute": {
    message: "コンピュートを更新",
    description:
      "Service and cron job plan review: the button that applies a compute plan change (Render's copy, w3/132)",
  },
  "services.reviewPreDeployDisabled": {
    message:
      "Free コンピュートプランに変更すると、サービスのプレデプロイコマンドは無効になります（有料のコンピュートプランでのみ利用できます）。",
    description:
      "Service plan review: the warning shown when a paid service with a pre-deploy command moves to Free, which clears the command (Render's copy, its ServerUpdatePlan dialog, w4/762)",
  },
  "services.instanceTypePausedReason": {
    message:
      "「{name}」は一時的に利用できません。{largest} またはそれより小さいコンピュートプランを選択してください。",
    description:
      "A paused compute plan's tooltip and screen-reader reason, composed in the dashboard's language from the tier and the largest still offered; matches bex-api's English unavailableReason (w4/552)",
  },
  "services.createFieldPlanCronHint": {
    message:
      "Cron Job は、実行中は秒単位で課金されます。Cron Job 1 件あたりの最低料金は月額 ${minimum} です。",
    description:
      "Under the create form's compute plans for a cron job, which are priced per minute of run time (w4/546); minimum is the cron job minimum in USD without the currency symbol (w9/m448)",
  },
  "services.planPickerSuccess": {
    message: "コンピュートプランを {name} に更新しました",
    description: "Toast on a successful plan change",
  },
  "services.planPickerError": {
    message:
      "コンピュートプランを更新できませんでした。もう一度お試しください。",
    description: "Toast on a failed plan change",
  },
  "services.planPickerErrorTitle": {
    message: "コンピュートプランを読み込めませんでした",
    description: "Plan-picker error state title (instanceTypes query failed)",
  },
  "services.planPickerErrorBody": {
    message:
      "bex-api へのリクエストが失敗しました。接続を確認して、もう一度お試しください。",
    description: "Plan-picker error state body",
  },
  "services.domainsTitle": {
    message: "カスタムドメイン",
    description: "Settings tab custom-domains section title",
  },
  "services.domainsDescription": {
    message: "お持ちのカスタムドメインをこのサービスに向けます。",
    description: "Settings tab custom-domains section description",
  },
  "services.domainColName": {
    message: "名前",
    description: "Custom-domains table column header (the FQDN)",
  },
  "services.domainColVerified": {
    message: "検証ステータス",
    description: "Custom-domains table column header (DNS verification)",
  },
  "services.domainColCertificate": {
    message: "証明書ステータス",
    description:
      "Custom-domains table column header (TLS certificate serving state)",
  },
  "services.domainColActions": {
    message: "操作",
    description:
      "Custom-domains table actions column header (screen-reader only)",
  },
  "services.domainVerified": {
    message: "検証済み",
    description:
      "Custom-domains status badge: DNS or TLS verification is complete",
  },
  "services.domainWaitingForDns": {
    message: "DNS を待機中",
    description:
      "Custom-domains Verified Status badge while the traffic DNS record does not point at the service yet (Render's word, w4/m968)",
  },
  "services.domainVerificationError": {
    message: "検証エラー",
    description:
      "Custom-domains Verified Status badge once a check found a conflicting record or left the domain unverified (Render's word, w4/m968)",
  },
  "services.domainWaitingForVerification": {
    message: "検証を待機中",
    description:
      "Custom-domains Certificate Status badge while the domain's DNS is not verified (Render's word, w4/m968)",
  },
  "services.domainCertPending": {
    message: "証明書を発行中",
    description:
      "Custom-domains Certificate Status badge while the TLS certificate is being issued (Render's word, w4/m968)",
  },
  "services.domainCertIssued": {
    message: "証明書発行済み",
    description:
      "Custom-domains Certificate Status badge once the TLS certificate is issued (Render's word, w4/m968)",
  },
  "services.domainCertError": {
    message: "証明書エラー",
    description:
      "Custom-domains Certificate Status badge when TLS issuance failed (Render's word, w4/m968)",
  },
  "services.domainVerify": {
    message: "検証",
    description:
      "Tooltip of a custom domain's Verify control and the DNS details' button, on an unverified domain (Render's word, w4/m968)",
  },
  "services.domainRetryVerification": {
    message: "検証を再試行",
    description:
      "Tooltip of a custom domain's Verify control and the DNS details' button once verification or the certificate failed (Render's words, w4/m968)",
  },
  "services.domainVerifying": {
    message: "検証中...",
    description:
      "Tooltip of a custom domain's Verify control while its check runs (Render's word, w4/m968)",
  },
  "services.domainVerifyAria": {
    message: "{action} ({domain})",
    description:
      "Accessible name of a custom domain's Verify control: its tooltip (Verify, Retry Verification or Verifying...) and the domain it checks (w4/m968)",
  },
  "services.domainViewDnsDetails": {
    message: "DNS の詳細を表示",
    description:
      "Custom-domain row menu item that opens the domain's DNS details (Render's words, w4/m968)",
  },
  "services.domainRemove": {
    message: "ドメインを削除",
    description:
      "Custom-domain row menu item that removes the domain; absent on the redirecting half of a www/apex pair (Render's words, w4/m968)",
  },
  "services.domainDnsRecordsTitle": {
    message: "カスタムドメインの DNS レコード",
    description:
      "Title of a verified custom domain's DNS details dialog (Render's words, w4/m968)",
  },
  "services.domainDnsVerifyTitle": {
    message: "カスタムドメインを追加",
    description:
      "Title of the Add Custom Domain dialog and of an unverified custom domain's DNS details (Render's words, w4/m968, w4/m989)",
  },
  "services.domainDnsVerifyDescription": {
    message: "サービスの新しいドメインを検証します。",
    description:
      "Description of the Add Custom Domain dialog and of an unverified custom domain's DNS details (Render's words, w4/m968, w4/m989)",
  },
  "services.domainClose": {
    message: "閉じる",
    description:
      "Button closing a custom domain's DNS details dialog (w4/m968)",
  },
  "services.domainNotVerifiedNotice": {
    message: "{name} を検証できませんでした",
    description:
      "DNS details notice once a check left the domain unverified; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCheckRecords": {
    message:
      "DNS レコードが正しいことを確認し、{aaaa}と{caa}に関する特別な手順に従ってください。",
    description:
      "DNS details troubleshooting line; aaaa and caa are links to the custom-domains docs (Render's words, w4/m968)",
  },
  "services.domainAaaaRecords": {
    message: "AAAA レコード",
    description:
      "Link text inside services.domainCheckRecords to the docs on AAAA records (w4/m968)",
  },
  "services.domainCaaRecords": {
    message: "CAA レコード",
    description:
      "Link text inside services.domainCheckRecords to the docs on CAA records (w4/m968)",
  },
  "services.domainPropagationSupport": {
    message:
      "DNS の変更が{propagate}まで 24 時間以上かかることがあります。問題が解決しない場合は{support}ください。",
    description:
      "DNS details troubleshooting line after a failed check (Render's words, w4/m968)",
  },
  "services.domainPropagateLink": {
    message: "反映される",
    description:
      "Link text for {propagate} in the DNS details line; opens the custom-domains docs section on speeding up verification (w4/848)",
  },
  "services.domainPropagation": {
    message: "DNS の変更が反映されるまで 24 時間以上かかることがあります。",
    description:
      "DNS details notice, in bold, while a domain waits for its DNS (Render's words, w4/m968)",
  },
  "services.domainReturnAnyTime": {
    message: "検証を完了するために、いつでもこのページに戻ることができます。",
    description:
      "DNS details notice while a domain waits for its DNS (Render's words, w4/m968)",
  },
  "services.domainVerifiedNotice": {
    message: "{name} を検証しました",
    description:
      "DNS details notice once the domain is verified; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertFailedNotice": {
    message: "{name} の証明書を発行できませんでした",
    description:
      "DNS details notice when TLS issuance failed; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertIssuingNotice": {
    message: "{name} の証明書を発行しています",
    description:
      "DNS details notice while the TLS certificate is issued; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertIssuedNotice": {
    message: "{name} の証明書を発行しました",
    description:
      "DNS details notice once the TLS certificate is issued; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainReadDocs": {
    message: "ドキュメントを読む",
    description:
      "Button in a DNS details notice that opens the custom-domains docs (Render's words, w4/m968)",
  },
  "services.domainRemoveTitle": {
    message: "カスタムドメインを削除",
    description:
      "Title and confirm button of the typed custom-domain removal (Render's words, w4/m968)",
  },
  "services.domainRemoveVerifyingSupport": {
    message:
      "検証に想定以上の時間がかかっている場合は、このドメインを削除する前に{support}ください。",
    description:
      "Removal dialog, an unverified domain: first line (Render's words, w4/m968)",
  },
  "services.domainRemoveVerifyingDelay": {
    message:
      "DNS レコードの検証には 24 時間以上かかることがあります。ドメインを削除して再度追加すると、この処理が遅れる可能性があります。",
    description:
      "Removal dialog, an unverified domain: second line (Render's words, w4/m968)",
  },
  "services.domainRemoveIssuingSupport": {
    message:
      "TLS 証明書の発行に想定以上の時間がかかっている場合は、このドメインを削除する前に{support}ください。",
    description:
      "Removal dialog, a verified domain whose certificate is not issued: first line (Render's words, w4/m968)",
  },
  "services.domainRemoveIssuingDelay": {
    message:
      "証明書の発行には 1 時間以上かかることがあります。ドメインを削除して再度追加すると、この処理が遅れる可能性があります。",
    description:
      "Removal dialog, a verified domain whose certificate is not issued: second line (Render's words, w4/m968)",
  },
  "services.domainRemoveConfirmNamed": {
    message: "ドメイン {name} を削除してもよろしいですか？",
    description:
      "Removal dialog, a domain not yet serving: last line; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainRemoveStopsServing": {
    message: "bex は {name} へのすべてのリクエストの処理を停止します。",
    description:
      "Removal dialog, a domain with an issued certificate: first line; name is the domain, in bold (Render's words with bex for Render, w4/m968)",
  },
  "services.domainRemoveConfirm": {
    message: "このドメインを削除してもよろしいですか？",
    description:
      "Removal dialog, a domain with an issued certificate: last line (Render's words, w4/m968)",
  },
  "services.domainRemovePartner": {
    message:
      "このドメインにリダイレクトしている {sibling} も一緒に削除されます。",
    description:
      "Removal dialog, a domain whose auto-added www/apex partner redirects to it: bex-api removes the partner too; sibling is the partner, in bold (w4/m968)",
  },
  "services.domainRemoveDnsAdvice": {
    message:
      "セキュリティ上の理由から、このドメインの bex を指している DNS レコードもすべて削除することをおすすめします。",
    description:
      "Removal dialog: the advice to remove the domain's DNS records (Render's words with bex for Render, w4/m968)",
  },
  "services.domainRemoveSudoPrompt": {
    message: "確認のため、下に {phrase} と入力してください。",
    description:
      "Removal dialog: the instruction naming the exact sudo remove <name> phrase (rendered bold by SudoCommandField, w4/m968)",
  },
  "services.domainCertRefreshRequested": {
    message: "{name} の証明書の更新をリクエストしました",
    description:
      "Toast when Verify on a verified domain asked for its certificate again (Render's words, w4/m968)",
  },
  "services.domainCertRefreshError": {
    message: "{name} の証明書を更新できませんでした。もう一度お試しください。",
    description:
      "Toast when Verify on a verified domain failed (Render's words, w4/m968)",
  },
  "services.domainsLoadError": {
    message:
      "申し訳ありません。このサービスのカスタムドメインを読み込めませんでした。ページを再読み込みしてもう一度お試しください。",
    description:
      "Custom-domains section when the list cannot be read (Render's words, w4/m968)",
  },
  "services.domainActionsMenu": {
    message: "{domain} の操作",
    description: "Accessible label for the per-domain actions trigger",
  },
  "services.domainCancel": {
    message: "キャンセル",
    description: "Custom-domains dialog cancel button",
  },
  "services.domainAdd": {
    message: "カスタムドメインを追加",
    description: "Custom-domains button to open the add-domain dialog",
  },
  "services.domainPlaceholder": {
    message: "www.example.com",
    description: "Add-domain FQDN input placeholder",
  },
  "services.domainInvalid": {
    message: "有効なドメイン名を入力してください",
    description:
      "Add Custom Domain validation message for a name that is not a domain (Render's words, w4/m989)",
  },
  "services.domainAddButton": {
    message: "ドメインを追加",
    description: "Add-domain dialog submit button",
  },
  "services.domainStepChooseName": {
    message: "ドメイン名を選択",
    description:
      "First step of the Add Custom Domain stepper (Render's words, w4/m989)",
  },
  "services.domainStepAddDns": {
    message: "DNS レコードを追加",
    description:
      "Second step of the Add Custom Domain stepper, shown in an unverified domain's DNS details (Render's words, w4/m989)",
  },
  "services.domainSetupProgress": {
    message: "ドメイン設定の進捗",
    description:
      "Accessible name of the Add Custom Domain stepper (Render's words, w4/m989)",
  },
  "services.domainStepCompleted": {
    message: "完了",
    description:
      "Screen-reader note after a completed step of the Add Custom Domain stepper (w4/m989)",
  },
  "services.domainNameLabel": {
    message: "ドメイン名",
    description:
      "Label of the Add Custom Domain dialog's field (Render's words, w4/m989)",
  },
  "services.domainRequired": {
    message: "必須",
    description:
      "Add Custom Domain validation message for an empty field (Render's word, w4/m989)",
  },
  "services.domainRedirectPreview": {
    message: "bex は {from} を {to} に{redirect}します",
    description:
      "Add Custom Domain dialog, before submit, for an apex or www name: the www/apex redirect the add will create; redirect is services.domainRedirectLink, linked to the custom-domains docs, and from and to are domain names (Render's words with bex for Render, w4/m989)",
  },
  "services.domainRedirectLink": {
    message: "リダイレクト",
    description:
      "The linked verb inside services.domainRedirectPreview (Render's word, w4/m989)",
  },
  "services.domainPairRecords": {
    message:
      "ルートドメインと {www} サブドメインを検証するには、次の 2 つの DNS レコードを追加する必要があります。",
    description:
      "DNS details of a www/apex pair not yet verified: the line above both domains' records; www is the word www in code style (Render's words, w4/m989)",
  },
  "services.domainPairRecordsVerified": {
    message:
      "次の 2 つの DNS レコードで、ルートドメインと {www} サブドメインを検証しました。",
    description:
      "DNS details of a verified www/apex pair: the line above both domains' records; www is the word www in code style (Render's words, w4/m989)",
  },
  "services.domainSearch": {
    message: "ドメインを検索",
    description:
      "Custom Domains list: the search field's placeholder and name (Render's words, w4/m989)",
  },
  "services.domainSearchClear": {
    message: "検索をクリア",
    description:
      "Custom Domains list: the search field's clear button, for assistive tech (w4/m989)",
  },
  "services.domainNoMatch": {
    message: "検索に一致するドメインはありません。",
    description:
      "Custom Domains list when the search matches no domain (Render's words, w4/m989)",
  },
  "services.domainResetSearch": {
    message: "検索をリセット",
    description:
      "Custom Domains list: the link that clears a search that matched nothing (Render's words, w4/m989)",
  },
  "services.domainAddPairSuccess": {
    message: "{name} と {sibling} を追加しました",
    description:
      "Toast on a custom-domain add that auto-paired its www/apex sibling (w4/618)",
  },
  "services.domainAddSuccess": {
    message: "{name} を追加しました",
    description: "Toast on a successful custom-domain add",
  },
  "services.domainAddError": {
    message: "{name} を追加できませんでした",
    description: "Toast on a failed custom-domain add",
  },
  "services.domainAddConflict": {
    message: "{name} は別のサービスですでに使用されています",
    description:
      "Toast when a custom-domain add is rejected because the host is registered on another service (409)",
  },
  "services.domainAddConflictHolder": {
    message:
      "このドメインはすでに {service} で使用されています。そのサービスから削除して、もう一度お試しください。",
    description:
      "Inline error in the Add Custom Domain dialog when another service in the workspace already holds the domain (Render's sentence); {service} is that service's name, linked to its page",
  },
  "services.domainAddReserved": {
    message: "{name} はプラットフォームの予約済みホスト名です",
    description:
      "Toast when a custom-domain add is rejected because the host is a platform-owned name (400)",
  },
  "services.domainAddOwnPlatformHost": {
    message:
      "{name} はすでにこのサービスのプラットフォームサブドメインのため、カスタムドメインとして追加できません",
    description:
      "Toast when a custom-domain add names the service's own platform subdomain (400 CUSTOM_DOMAIN_OWN_PLATFORM_HOST, w4/558)",
  },
  "services.domainAddPaymentRequired": {
    message:
      "{name} を追加すると、プランに含まれるカスタムドメインの数を超えます。追加するには支払い方法を登録してください。",
    description:
      "Inline error in the Add Custom Domain dialog when the add would be charged past the plan's included custom domains and the workspace has no payment method (402 payment_info_required, w33/m919); followed by an Open Billing link",
  },
  "services.domainLimitBanner": {
    message:
      "ワークスペースのプランに含まれる{customDomains}を {used} 使用しています。",
    description:
      "Render's Custom Domains usage line once every included domain is used (w4/m967); {used} is the bold 'N / N', {customDomains} the linked domainLimitDocsLink",
  },
  "services.domainLimitBannerExtra": {
    message:
      "ワークスペースのプランに含まれる{customDomains}を {used} 使用しており、さらに {extra} 件あります。",
    description:
      "Usage line with domains past the plan while bex charges none for them (w4/m967); {extra} is how many more, bold",
  },
  "services.domainLimitBannerExtraPriced": {
    message:
      "ワークスペースのプランに含まれる{customDomains}を {used} 使用しており、さらに {extra} 件をそれぞれ月額 {price} で利用しています。",
    description:
      "Usage line with domains past the plan and their price (w4/m967); {price} is a dollar amount like $0.175, bold",
  },
  "services.domainLimitDocsLink": {
    message: "カスタムドメイン",
    description:
      "Link text inside the custom-domain usage line, to the custom domains docs (w4/m967)",
  },
  "services.domainLimitHelp": {
    message: "カスタムドメインの使用状況について",
    description:
      "Accessible name of the help button beside the custom-domain usage line (w4/m967)",
  },
  "services.domainLimitWorkspace": {
    message: "このワークスペース",
    description:
      "Popover title when the workspace's name is not loaded (w4/m967)",
  },
  "services.domainLimitServicesHeading": {
    message: "次のサービスにカスタムドメインがあります:",
    description:
      "Custom-domain popover: heading of the list of services that have custom domains (w4/m967)",
  },
  "services.domainLimitServiceCount_other": {
    message: "({count} 件のドメイン)",
    description:
      "Custom-domain popover: how many custom domains a listed service has (w4/m967)",
  },
  "services.domainLimitMoreServices": {
    message: "ほか複数のサービス",
    description:
      "Custom-domain popover: shown after the first ten services (w4/m967)",
  },
  "services.domainLimitPrice": {
    message: "追加のカスタムドメインは月額 {price} です。",
    description:
      "Custom-domain popover: what each domain past the plan costs; {price} is a dollar amount, bold (w4/m967)",
  },
  "services.domainLimitUpgrade": {
    message:
      "含まれるドメインを増やすには、ワークスペースのプランをアップグレードしてください。",
    description: "Custom-domain popover on Hobby and Pro (w4/m967)",
  },
  "services.domainAdditionalChargesTitle": {
    message: "追加料金",
    description:
      "Add Custom Domain dialog: heading of Render's Additional Charges box (w4/m967)",
  },
  "services.domainAdditionalCharges": {
    message:
      "ワークスペースのプランに含まれるカスタムドメインを {used} 使用しています。このドメインを追加すると月額 {price} かかります。",
    description:
      "Add Custom Domain dialog: the domain about to be added will be charged; {used} is the bold 'N / N', {price} a dollar amount (w4/m967)",
  },
  "services.domainRefusedPayment": {
    message:
      "カスタムドメインをさらに追加するには、ワークスペースに支払い方法が必要です。",
    description:
      "Replaces the Add button when an add would need a payment method (PAYMENT_METHOD_REQUIRED, w4/m967); followed by an Open Billing link",
  },
  "services.domainRefusedBilling": {
    message: "現在、ワークスペースに追加のカスタムドメインを請求できません。",
    description:
      "Replaces the Add button when billing refuses an add (BILLING_BLOCKED, w4/m967); followed by an Open Billing link",
  },
  "services.domainRefusedPaymentAdmin": {
    message:
      "カスタムドメインをさらに追加するには、まずワークスペースにカードを追加してください。",
    description:
      "Popover of a refused Add Custom Domain button, to a billing manager: a payment method is needed (w4/m967)",
  },
  "services.domainRefusedPaymentMember": {
    message:
      "カスタムドメインをさらに追加するには、ワークスペースの管理者に支払い方法の追加を依頼してください。",
    description:
      "Popover of a refused Add Custom Domain button, to a member who cannot manage billing (w4/m967)",
  },
  "services.domainRefusedPaymentCta": {
    message: "カードを追加",
    description:
      "Button in the refused-add popover that opens Billing to add a card (w4/m967)",
  },
  "services.domainRefusedBillingAdmin": {
    message:
      "現在、ワークスペースに追加のカスタムドメインを請求できません。請求設定を確認するか、問題が続く場合は{support}ください。",
    description:
      "Popover of a refused Add Custom Domain button under billing enforcement, to a billing manager (w4/m967)",
  },
  "services.domainRefusedBillingMember": {
    message:
      "現在、ワークスペースに追加のカスタムドメインを請求できません。ワークスペースの管理者に請求設定の確認を依頼してください。",
    description:
      "Popover of a refused Add Custom Domain button under billing enforcement, to a member (w4/m967)",
  },
  "services.domainRefusedBillingCta": {
    message: "請求を表示",
    description:
      "Button in the refused-add popover that opens Billing (w4/m967)",
  },
  "services.domainDeletePairSuccess": {
    message: "{name} と {sibling} を削除しました",
    description:
      "Toast on a custom-domain delete that also removed its auto-paired sibling (w4/618)",
  },
  "services.domainDeleteSuccess": {
    message: "{name} を削除しました",
    description: "Toast on a successful custom-domain delete",
  },
  "services.domainDeleteError": {
    message: "{name} を削除できませんでした",
    description: "Toast on a failed custom-domain delete",
  },
  "services.domainPropagateNote": {
    message: "DNS と TLS 証明書はバックグラウンドで反映されます。",
    description:
      "Toast description after a custom-domain add (async convergence)",
  },
  "services.domainDnsSubdomainGuidance": {
    message:
      "DNS プロバイダーの {zone} ゾーンに、このレコードを作成してください。ホストはそのゾーンからの相対指定です。名前解決できるようになると、検証と TLS 証明書の発行は自動的に行われます。",
    description:
      "Guidance line above the DNS record for a subdomain — names the zone Host is relative to (w4/092)",
  },
  "services.domainDnsWildcardChallenge": {
    message:
      "ワイルドカードドメインには、このレコードも必要です。bex がドメインの TLS 証明書を発行・更新できるようになります。",
    description:
      "Above a wildcard custom domain's second DNS record, its _acme-challenge CNAME (w4/m326; Render's docs say it enables certificate issuance and renewal)",
  },
  "services.domainDnsApexFallback": {
    message:
      "ALIAS/ANAME や CNAME フラットニングが使えない場合は、代わりにこの A レコードを @ に作成してください。ルートドメインを bex のロードバランサー IP に向けます。",
    description:
      "A-record fallback under an apex domain's DNS instructions, shown with the one committed edge address, bex's load balancer IP, as Render's DNS pages name 216.24.57.1 (w4/740)",
  },
  "services.domainDnsAaaaHint": {
    message:
      "トラフィックと証明書の検証が bex に届くよう、ドメインに設定されている既存の AAAA（IPv6）レコードを削除してください。",
    description:
      "Under every custom domain's DNS records: Render's DNS guides tell tenants to remove existing AAAA records (w6/237; the bex-domains CLI skill says the same)",
  },
  "services.domainDnsCaaHint": {
    message:
      "ドメインに CAA レコードがある場合は、bex の認証局である Let's Encrypt（letsencrypt.org）と Google Trust Services（pki.goog）のレコードを追加してください。ワイルドカードドメインには、それぞれの issuewild レコードも必要です。",
    description:
      "Under every custom domain's DNS records: the CAA values bex's two certificate authorities need, as Render's custom-domains page names its own (w21/m618; the bex-domains CLI skill says the same)",
  },
  "services.domainDnsApexGuidance": {
    message:
      "Apex ドメインでは通常の CNAME は使えません。{zone} ゾーンに、この ALIAS/ANAME（または CNAME フラットニング）レコードを作成してください（@ はゾーンの apex を意味します）。名前解決できるようになると、検証と TLS は自動的に行われ、bex が www ↔ apex のリダイレクトも設定します。",
    description:
      "Guidance line above the DNS record for an apex domain — names the zone Host is relative to (w4/092)",
  },
  "services.domainRecordType": {
    message: "タイプ",
    description: "Label for the DNS record type field (CNAME/ALIAS)",
  },
  "services.domainRecordHost": {
    message: "ホスト",
    description: "Label for the DNS record host/name field",
  },
  "services.domainRecordTarget": {
    message: "ターゲット",
    description: "Label for the DNS record target/value field",
  },
  "services.domainCopyHost": {
    message: "{domain} の {type} ホストをコピー",
    description: "Accessible label for copying a DNS host field",
  },
  "services.domainCopyTarget": {
    message: "{domain} の {type} ターゲットをコピー",
    description: "Accessible label for copying a DNS target/value field",
  },
  "services.domainDnsUnavailable": {
    message:
      "DNS ターゲットはまだ利用できません。サービスが稼働してからもう一度確認してください。",
    description: "Shown when the backend couldn't derive the DNS record target",
  },
  "services.domainCopied": {
    message: "クリップボードにコピーしました",
    description: "Toast when a DNS record value is copied",
  },
  "services.domainCopyError": {
    message: "クリップボードにコピーできませんでした",
    description: "Toast when copying a DNS record value fails",
  },
  "services.domainRedirectsTo": {
    message: "{canonical} にリダイレクト",
    description:
      "Note under an auto-paired sibling domain showing its canonical redirect target",
  },
  "services.domainVerifySuccess": {
    message: "{name} を検証しました",
    description:
      "Toast when Verify verified the domain (Render's words, w4/m968)",
  },
  "services.domainVerifyError": {
    message: "{name} を検証できませんでした。もう一度お試しください。",
    description:
      "Toast when Verify on an unverified domain failed (Render's words, w4/m968)",
  },
  "services.platformSubdomainTitle": {
    message: "プラットフォームのサブドメイン",
    description: "Settings tab platform-subdomain section title",
  },
  "services.platformSubdomainDescription": {
    message:
      "有効にすると、すべてのカスタムドメインに加えて、サービスはプラットフォームのサブドメインでも引き続きアクセスできます。カスタムドメインのみで提供するには無効にします。",
    description: "Settings tab platform-subdomain section description",
  },
  "services.platformSubdomainEnabled": {
    message: "有効",
    description: "Platform-subdomain toggle label when the subdomain is active",
  },
  "services.platformSubdomainDisabled": {
    message: "無効",
    description:
      "Platform-subdomain toggle label when the subdomain is disabled",
  },
  "services.platformSubdomainPending": {
    message: "プラットフォーム URL は、サービスが稼働すると割り当てられます。",
    description: "Platform-subdomain state when the service has no URL yet",
  },
  "services.platformSubdomainReachable": {
    message: "サービスは {url} でアクセスできます。",
    description:
      'Line under the platform-subdomain switch while the subdomain is on; {url} is the platform URL, a link (Render\'s "Your service is reachable at <url>.", w4/844)',
  },
  "services.platformSubdomainNotReachable": {
    message: "サービスは {url} でアクセスできません。",
    description:
      'Line under the platform-subdomain switch while the subdomain is off; {url} is the platform URL, still a link (Render\'s "Your service is not reachable at <url>.", w4/844)',
  },
  "services.platformSubdomainToggleLabel": {
    message: "プラットフォームのサブドメインを切り替え",
    description: "Accessible label for the platform-subdomain Switch",
  },
  "services.platformSubdomainNeedsCustomDomain": {
    message:
      "プラットフォームのサブドメインを削除する前に、カスタムドメインを追加してください。",
    description:
      'Hint beside the platform-subdomain switch when the service has no custom domain, Render\'s "Add a custom domain before removing the Render subdomain." (w4/m965)',
  },
  "services.platformSubdomainDisableTitle": {
    message: "プラットフォームのサブドメインを無効にする",
    description:
      'Title and confirm button of the typed confirmation that turns the platform subdomain off, Render\'s "Disable Render Subdomain" (w4/m965)',
  },
  "services.platformSubdomainEnableTitle": {
    message: "プラットフォームのサブドメインを有効にする",
    description:
      'Title and confirm button of the typed confirmation that turns the platform subdomain back on, Render\'s "Enable Render Subdomain" (w4/m965)',
  },
  "services.platformSubdomainDisableBody": {
    message:
      "このサービスは {url} でパブリックインターネットから到達できなくなります。bex はすべてのカスタムドメインへのトラフィックを引き続き処理します。",
    description:
      "Body of the disable confirmation; {url} is the platform URL, or platformSubdomainItsSubdomain when the service has none yet (w4/m965)",
  },
  "services.platformSubdomainEnableBody": {
    message:
      "{url} でのサービスへのパブリックインターネットトラフィックを再開します。",
    description:
      "Body of the enable confirmation; {url} is the platform URL, or platformSubdomainItsSubdomain when the service has none yet (w4/m965)",
  },
  "services.platformSubdomainSudoPrompt": {
    message: "確認のため、下に {phrase} と入力してください。",
    description:
      "Prompt naming Render's exact 'sudo subdomain <type> <name>' phrase (rendered bold by SudoCommandField)",
  },
  "services.platformSubdomainItsSubdomain": {
    message: "プラットフォームのサブドメイン",
    description:
      "Stands in for {url} in the platform-subdomain confirmation bodies when the service has no URL yet",
  },
  "services.subdomainPolicyEnabled": {
    message: "{name} のプラットフォームサブドメインを有効にしました。",
    description:
      'Toast after the platform subdomain is enabled; {name} is the service name (Render\'s "Render subdomain has been enabled for <name>.", w4/844)',
  },
  "services.subdomainPolicyDisabled": {
    message: "{name} のプラットフォームサブドメインを無効にしました。",
    description:
      'Toast after the platform subdomain is disabled; {name} is the service name (Render\'s "Render subdomain has been disabled for <name>.", w4/844)',
  },
  "services.subdomainPolicyEnableError": {
    message:
      "プラットフォームサブドメインの有効化中にエラーが発生しました。もう一度お試しください。",
    description:
      "Inline error under the platform-subdomain switch when enabling fails and the server gave no reason (w4/844)",
  },
  "services.subdomainPolicyDisableError": {
    message:
      "プラットフォームサブドメインの無効化中にエラーが発生しました。もう一度お試しください。",
    description:
      "Inline error under the platform-subdomain switch when disabling fails and the server gave no reason (w4/844)",
  },
  "services.maintenanceModeTitle": {
    message: "メンテナンスモード",
    description: "Settings tab maintenance-mode section title",
  },
  "services.maintenanceModeDescription": {
    message:
      "サービスを一時停止せずに、メンテナンスページの背後でオフラインにします。Pod は稼働し続け、公開トラフィックだけがリダイレクトされます。",
    description: "Settings tab maintenance-mode section description",
  },
  "services.maintenanceModeEnabled": {
    message: "有効",
    description: "Maintenance-mode toggle label when active",
  },
  "services.maintenanceModeDisabled": {
    message: "無効",
    description: "Maintenance-mode toggle label when inactive",
  },
  "services.maintenanceModeSwitchHint": {
    message:
      "このサービスが配信するすべてのホストが、メンテナンスページで応答します。",
    description: "Maintenance-mode section hint text next to the switch",
  },
  "services.maintenanceModePaidOnly": {
    message: "メンテナンスモードは有料インスタンスでのみ利用できます。",
    description:
      "Footer of a Free web service's Maintenance Mode section, beside the Paid badge and Upgrade (Render's words, w1/m1126)",
  },
  "services.paidOnlyBadge": {
    message: "有料",
    description:
      "Badge in the footer of a Free service's paid-only Settings section (Render's PAID badge, w1/m1126)",
  },
  "services.paidOnlyUpgrade": {
    message: "アップグレード",
    description:
      "Button in the footer of a Free service's paid-only Settings section that opens its Compute page (Render's words, w1/m1126)",
  },
  "services.gatedFeature": {
    message: "制限された機能",
    description:
      "Accessible name of the lock inside a Settings field that the service's plan does not allow (Render's GatedInput, w1/m1126)",
  },
  "services.maintenanceModeToggleLabel": {
    message: "メンテナンスモードを切り替え",
    description: "Accessible label for the maintenance-mode Switch",
  },
  "services.maintenanceModeUriLabel": {
    message: "カスタムメンテナンスページの URL",
    description: "Label for the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriPlaceholder": {
    message: "https://status.example.com/maintenance （任意）",
    description: "Placeholder for the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriHint": {
    message:
      "デフォルトのページの代わりに、取得して配信されます。空欄にすると bex のデフォルトのメンテナンスページを使用します。このサービス自身の URL は指定できません。",
    description: "Hint text under the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriEdit": {
    message: "メンテナンスページの URL を編集",
    description:
      "Accessible label for the maintenance-page URL edit-pencil button",
  },
  "services.maintenanceModeEnableAction": {
    message: "メンテナンスモードを有効にする",
    description: "Confirm-dialog action button for enabling maintenance mode",
  },
  "services.confirmMaintenanceModeTitle": {
    message: "メンテナンスモードを有効にしますか？",
    description: "Confirm-dialog title for enabling maintenance mode",
  },
  "services.confirmMaintenanceModeBody": {
    message:
      "無効にするまで、{name} はすべての訪問者にメンテナンスページを表示します。サービスの Pod は稼働し続けます。",
    description: "Confirm-dialog body for enabling maintenance mode",
  },
  "services.maintenanceModeEnabledSuccess": {
    message: "メンテナンスモードを有効にしました。",
    description: "Toast on successfully enabling maintenance mode",
  },
  "services.maintenanceModeDisabledSuccess": {
    message: "メンテナンスモードを無効にしました。",
    description: "Toast on successfully disabling maintenance mode",
  },
  "services.maintenancePageSavedSuccess": {
    message: "メンテナンスページを保存しました。",
    description: "Toast on saving only the custom maintenance page URL",
  },
  "services.maintenancePageClearedSuccess": {
    message: "デフォルトのメンテナンスページに戻しました。",
    description: "Toast on clearing the custom maintenance page URL",
  },
  "services.maintenanceModeError": {
    message:
      "メンテナンスモードを更新できませんでした。もう一度お試しください。",
    description: "Toast on failed setMaintenanceMode mutation",
  },
  "services.edgeCachingTitle": {
    message: "エッジキャッシュ",
    description: "Settings tab edge-caching section title (Render parity)",
  },
  "services.edgeCachingDescription": {
    message:
      "静的コンテンツをエッジから配信して、パフォーマンスを向上させ、サービスの負荷を軽減します。",
    description:
      "Settings tab edge-caching section description (Render's words, w1/m1127)",
  },
  "services.edgeCachingFileTypesLabel": {
    message: "キャッシュ可能なファイルタイプ",
    description: "Edge-caching radio group label",
  },
  "services.edgeCachingFileTypesHelp": {
    message:
      "bex がサービスのためにキャッシュできるファイルタイプを指定します。{header} ヘッダーでこの動作を細かく調整できます。",
    description:
      "Help under the Cacheable File Types label (Render's words with bex for Render, w1/m1127); {header} is the code-formatted Cache-Control header name",
  },
  "services.edgeCachingFileTypesEdit": {
    message: "キャッシュ可能なファイルタイプを編集",
    description:
      "Accessible label for the Cacheable File Types edit-pencil button",
  },
  "services.edgeCachingOptionNone": {
    message: "なし",
    description: "Edge-caching option: no-cache profile",
  },
  "services.edgeCachingOptionNoneDesc": {
    message:
      "エッジキャッシュを無効にし、すべてのコンテンツをサービスから直接配信します。",
    description:
      "Edge-caching no-cache option description in the open list (Render's words)",
  },
  "services.edgeCachingOptionStatic": {
    message: "一般的な静的ファイル",
    description: "Edge-caching option: origin-controlled profile",
  },
  "services.edgeCachingOptionStaticDesc": {
    message:
      "画像や PDF など、通常は静的なファイルタイプのみをキャッシュします。JS と CSS は含みますが、HTML と JSON は含みません。",
    description:
      "Edge-caching origin-controlled option description in the open list (Render's words)",
  },
  "services.edgeCachingOptionAll": {
    message: "すべてのファイル（上級者向け）",
    description:
      "Edge-caching option: origin-controlled-all profile (Render's words)",
  },
  "services.edgeCachingOptionAllDesc": {
    message:
      "Cache-Control ヘッダーまたは Set-Cookie ヘッダーで妨げられない限り、このサービスのすべてのレスポンスをキャッシュします。",
    description:
      "Edge-caching origin-controlled-all option description in the open list (Render's words)",
  },
  "services.edgeCachingPaidOnly": {
    message: "エッジキャッシュは有料インスタンスでのみ利用できます。",
    description:
      "Footer of a Free web service's Edge Caching section, beside the Paid badge and Upgrade (Render's words, w1/m1126)",
  },
  "services.edgeCachingLastPurged": {
    message: "最終消去",
    description:
      "Label of the row beside Purge cache that says when the edge cache was last purged (Render's words, w1/m1127)",
  },
  "services.edgeCachingLastPurgedHelp": {
    message:
      "キャッシュを消去すると、キャッシュされたファイルが即座に無効になり、最新のコンテンツが表示されます。ホットフィックスの後やコンテンツが古いときに最適です。",
    description: "Tooltip on the Last purged label (Render's words, w1/m1127)",
  },
  "services.edgeCachingLastPurgedNever": {
    message: "なし",
    description:
      "Last purged value when nothing has purged the cache since caching was turned on (Render's words)",
  },
  "services.edgeCachingLastPurgedBy": {
    message: "{time}（{member}）",
    description:
      'Last purged value after a member purged the cache or deployed by hand: {time} is a relative time such as "2 minutes ago", {member} the member\'s avatar and email',
  },
  "services.edgeCachingSaved": {
    message: "エッジキャッシュを更新しました。",
    description: "Toast on successful setCacheProfile mutation",
  },
  "services.edgeCachingError": {
    message: "エッジキャッシュを更新できませんでした。もう一度お試しください。",
    description: "Toast on failed setCacheProfile mutation",
  },
  "services.edgeCachingPurgeAction": {
    message: "キャッシュを消去",
    description: "Edge-caching purge button and confirm action",
  },
  "services.edgeCachingPurgeConfirmTitle": {
    message: "エッジキャッシュを消去しますか？",
    description: "Confirm-dialog title for purging the edge cache",
  },
  "services.edgeCachingPurgeConfirmBody": {
    message:
      "この操作により、エッジからキャッシュされたすべてのファイルが削除され、ユーザーは最新のコンテンツを受け取ります。この操作は元に戻せません。",
    description:
      "Confirm-dialog body for purging the edge cache (Render's words)",
  },
  "services.edgeCachingPurgeConfirmAction": {
    message: "確認して消去",
    description: "Primary button of the purge confirm dialog (Render's words)",
  },
  "services.edgeCachingPurged": {
    message: "キャッシュの消去を開始しました。",
    description: "Toast on successful purgeServiceCache mutation",
  },
  "services.edgeCachingPurgeError": {
    message: "キャッシュを消去できませんでした。もう一度お試しください。",
    description: "Toast on failed purgeServiceCache mutation",
  },
  "services.edgeCachingEnableConfirmTitle": {
    message: "エッジキャッシュを有効にしますか？",
    description:
      "Confirm-dialog title when enabling edge caching from no-cache",
  },
  "services.edgeCachingEnableConfirmHeaders": {
    message:
      "静的アセットは、アプリの Cache-Control ヘッダーに基づいてエッジでキャッシュされます。",
    description:
      "First paragraph of the Enable edge caching? dialog (Render's words)",
  },
  "services.edgeCachingEnableConfirmRedeploy": {
    message: "キャッシュは再デプロイ時に自動的に消去されます。",
    description:
      "Second paragraph of the Enable edge caching? dialog (Render's words)",
  },
  "services.edgeCachingEnableConfirmOrigin": {
    message:
      "キャッシュされたレスポンスはアプリケーションサーバーに届きません。",
    description:
      "Third paragraph of the Enable edge caching? dialog: Render's one sentence of its Note on Logs and Metrics that is true of bex, whose request logs and metrics still count cached hits (w1/m1127)",
  },
  "services.edgeCachingEnableConfirmAction": {
    message: "確認",
    description:
      "Primary button of the Enable edge caching? dialog (Render's words); the choice is then saved with Save changes",
  },
  "services.edgeCachingPendingActivate": {
    message:
      "次回のデプロイで有料コンピュートプランが適用された後に有効になります。",
    description:
      "Notice when an edge-caching profile is saved while the service still runs Free awaiting a paid-plan deploy",
  },
  "services.edgeCachingPendingStop": {
    message:
      "次回のデプロイで Free プランが適用されるまで、エッジキャッシュは有効なままです。",
    description:
      "Notice when a paid-running service with active edge caching has a saved downgrade to Free",
  },
  "services.runtimeLabel": {
    message: "ランタイム",
    description: "Settings runtime select label",
  },
  "services.runtimeNote": {
    message:
      "ランタイムを変更すると、サービスが再ビルドされて再デプロイされます。ネイティブランタイムでは、下のビルドコマンドと開始コマンドを使用します。",
    description: "Note beside the Settings runtime select",
  },
  "services.runtimePlaceholder": {
    message: "ランタイムを選択",
    description:
      "Settings runtime select placeholder for a legacy service with no runtime recorded",
  },
  "services.runtimeSave": {
    message: "ランタイムを保存",
    description: "Settings runtime save button",
  },
  "services.runtimeSaving": {
    message: "保存中…",
    description: "Settings runtime save button while the mutation is in flight",
  },
  "services.runtimeConfirmTitle": {
    message: "ランタイムを {runtime} に変更しますか？",
    description: "Confirm-dialog title for changing a service's runtime",
  },
  "services.runtimeConfirmBody": {
    message:
      "サービスは {runtime} ランタイムで再ビルドされ、再デプロイされます。新しいデプロイが開始されます。",
    description: "Confirm-dialog body for changing a service's runtime",
  },
  "services.runtimeConfirmAction": {
    message: "ランタイムを変更",
    description: "Confirm-dialog action for changing a service's runtime",
  },
  "services.runtimeSaved": {
    message: "ランタイムを更新しました。新しいデプロイが開始されました。",
    description: "Toast on successful setRuntime mutation",
  },
  "services.runtimeError": {
    message: "ランタイムを変更できませんでした。もう一度お試しください。",
    description: "Toast on failed setRuntime mutation without a server message",
  },
  "services.maintenanceModeBannerTitle": {
    message: "メンテナンスモードがオンです",
    description: "Service-detail header banner title while in maintenance",
  },
  "services.maintenanceModeBannerBody": {
    message:
      "訪問者には、このサービスの代わりにメンテナンスページが表示されます。Pod は稼働し続けています。通常の配信に戻すには、設定でメンテナンスモードを無効にしてください。",
    description: "Service-detail header banner body while in maintenance",
  },
  "services.autoDeployDisabledTitle": {
    message: "意図しないデプロイを防ぐため、Auto-Deploy は無効になっています。",
    description:
      "Service-detail header banner title when a rollback or specific-commit deploy turned auto-deploy off (Render parity)",
  },
  "services.autoDeployDisabledRollback": {
    message: "このサービスは以前のデプロイにロールバックされました。",
    description: "Banner body after a dashboard rollback",
  },
  "services.autoDeployDisabledManualDeploy": {
    message: "このサービスは特定のコミットでデプロイされました。",
    description: "Banner body after a dashboard deploy of a specific commit",
  },
  "services.autoDeployDisabledSettings": {
    message: "Auto-Deploy の設定",
    description: "Banner button to the Deploy section of Settings",
  },
  "services.deployTitle": {
    message: "デプロイ",
    description: "Cron job Settings tab: Deploy section title (Render parity)",
  },
  "services.deployDescription": {
    message: "この Cron Job の実行方法です。",
    description: "Cron job Settings tab: Deploy section description",
  },
  "services.deploySuccess": {
    message: "Cron Job の設定を保存しました。",
    description: "Toast after updateCronJob succeeds",
  },
  "services.cronScheduleSaved": {
    message: "次回の実行は新しいスケジュールに従います。",
    description:
      "Toast description after saving a cron job's schedule alone: the next run follows it, nothing deploys (w4/593)",
  },
  "services.cronCommandSaved": {
    message:
      "新しいコマンドを適用するデプロイが実行中です。それ以降の実行で使用されます。",
    description:
      "Toast description after saving a cron job's command: the save rolls a deploy that applies it (w4/593)",
  },
  "services.deployError": {
    message: "Cron Job の設定を保存できませんでした。もう一度お試しください。",
    description: "Toast after updateCronJob fails",
  },
  "services.deployRefreshFailed": {
    message:
      "Cron Job の設定を保存しましたが、このページを更新できませんでした。もう一度試すか、再読み込みして保存された設定を確認してください。",
    description:
      "Warning after a cron save committed but its authoritative re-read failed; the save must not be retried or reported as failed (w4/276)",
  },
  "services.deployRefreshPending": {
    message:
      "設定を保存しました。さらに編集するには、最新の状態の読み込みをお待ちください。",
    description:
      "Reason shown while cron rows stay unwritable after a committed save whose refresh failed (w4/276)",
  },
  "services.deployScheduleLabel": {
    message: "スケジュール",
    description: "Cron job Settings tab: Deploy section schedule field label",
  },
  "services.cronScheduleHelp": {
    message: "{link}で指定するコマンドのスケジュール。",
    description:
      "Cron schedule field help text with a link to Wikipedia's cron expression section",
  },
  "services.cronScheduleHelpLink": {
    message: "cron 式",
    description:
      "Link text inside services.cronScheduleHelp pointing to Wikipedia's cron expression section",
  },
  "services.deploySchedulePlaceholder": {
    message: "*/5 * * * *",
    description: "Cron job Deploy section: schedule input placeholder",
  },
  "services.deployScheduleEdit": {
    message: "スケジュールを編集",
    description: "Accessible label for the cron schedule edit button",
  },
  "services.deployCommandEdit": {
    message: "コマンドを編集",
    description: "Accessible label for the cron command edit button",
  },
  "services.cronScheduleNeverFires": {
    message:
      "このスケジュールは実行されません。日と月に一致する日付がありません（例: 31 2 は 2 月 31 日）。",
    description:
      "Cron schedule validation error when the schedule parses but no date ever matches (w4/197)",
  },
  "services.deployScheduleError": {
    message: "有効な 5 フィールドの cron 式を入力してください。例: 0 * * * *",
    description: "Cron job Deploy section: schedule validation error",
  },
  "services.deployScheduleRequired": {
    message: "スケジュールは必須です。",
    description: "Cron job Deploy section: schedule required validation error",
  },
  "services.deployCommandLabel": {
    message: "コマンド",
    description: "Cron job Settings tab: Deploy section command field label",
  },
  "services.deployCommandPlaceholder": {
    message: "例: python script.py",
    description: "Cron job Deploy section: command input placeholder",
  },
  "services.deployCommandHint": {
    message:
      "任意：Dockerfile の CMD および ENTRYPOINT 命令を別のコマンドで上書きしてサービスを起動します。",
    description: "Cron job Deploy section: command field help text",
  },
  "services.deployCommandNativeHint": {
    message: "定期的に実行するコマンド。",
    description:
      "Cron job Deploy section: command field help text for a native-runtime cron, whose command is its start command (w8/m69)",
  },
  "services.deployCommandRequired": {
    message: "コマンドは必須です。",
    description:
      "Cron job Deploy section: command required validation error for a native-runtime cron (w8/m69)",
  },
  "services.buildTitle": {
    message: "ビルド",
    description:
      "Settings tab: Build card title, Render's split Build section (w5/m52)",
  },
  "services.buildDescription": {
    message: "bex がリポジトリからサービスをビルドする方法を設定します。",
    description: "Settings tab: Build card description",
  },
  "services.deploySectionTitle": {
    message: "デプロイ",
    description:
      "Settings tab: Deploy card title, Render's split Deploy section (w5/m52)",
  },
  "services.deploySectionDescription": {
    message: "bex がサービスをデプロイして実行する方法を設定します。",
    description: "Settings tab: Deploy card description",
  },
  "services.buildDeploySourceLabel": {
    message: "ソース",
    description: "Build & Deploy: repo field label",
  },
  "services.buildDeploySourceHint": {
    message:
      "このサービスのビルド元の Git リポジトリです。連携済みのリポジトリから選択するか、リポジトリの URL を貼り付けてください。",
    description: "Build & Deploy: Source (repo) field help text (w5/m54)",
  },
  "services.buildDeploySourcePlaceholder": {
    message: "https://github.com/owner/repo",
    description: "Build & Deploy: Source combobox input placeholder",
  },
  "services.buildDeploySourceEdit": {
    message: "ソースを編集",
    description: "Accessible label for the Source edit-pencil button",
  },
  "services.buildDeploySourceConfirmTitle": {
    message: "ソースを {value} に切り替えますか？",
    description: "Build & Deploy: Source-change confirm dialog title",
  },
  "services.buildDeployBranchLabel": {
    message: "ブランチ",
    description: "Build & Deploy: branch field label",
  },
  "services.buildDeployBranchHint": {
    message: "ビルドしてデプロイする Git ブランチです。",
    description: "Build & Deploy: branch field hint (Render's copy)",
  },
  "services.buildDeployBranchEmpty": {
    message: "main",
    description:
      "Build & Deploy: branch value shown when unset (the backend default)",
  },
  "services.buildDeployBranchPlaceholder": {
    message: "main",
    description: "Build & Deploy: branch input placeholder",
  },
  "services.buildDeployBranchEdit": {
    message: "ブランチを編集",
    description: "Build & Deploy: branch edit-button aria label",
  },
  "services.buildDeployBranchConfirmTitle": {
    message: "ブランチを「{value}」に変更しますか？",
    description: "Build & Deploy: branch confirm-dialog title",
  },
  "services.buildDeployRootDirLabel": {
    message: "ルートディレクトリ",
    description: "Build & Deploy: root-directory field label",
  },
  "services.buildDeployRootDirOptional": {
    message: "任意",
    description:
      "Build & Deploy: badge next to the Root Directory label (Render parity)",
  },
  "services.buildDeployRootDirHint": {
    message:
      "設定すると、リポジトリのルートではなくこのディレクトリからコマンドを実行します。その外側のコードの変更では、ビルドフィルターの含めるパスに一致しない限り自動デプロイは開始されません。モノレポで最もよく使われます。",
    description: "Build & Deploy: root-directory field help text",
  },
  "services.buildDeployRootDirPlaceholder": {
    message: "例: backend",
    description: "Build & Deploy: root-directory input placeholder",
  },
  "services.buildDeployEdit": {
    message: "ルートディレクトリを編集",
    description: "Build & Deploy: accessible label for the edit-pencil button",
  },
  "services.buildDeployCancel": {
    message: "キャンセル",
    description: "Build & Deploy: root-directory inline-edit cancel button",
  },
  "services.verifyRootDirTitle": {
    message: "設定の確認",
    description:
      "Verify Settings dialog title opened when changing Root Directory (Render parity, w35/m1081)",
  },
  "services.verifyRootDirDescription": {
    message:
      "以下の設定はルートディレクトリを基準に適用されます。必要に応じて確認・更新してください。",
    description:
      "Verify Settings dialog description explaining fields run relative to the root directory (Render parity, w35/m1081)",
  },
  "services.verifyRootDirSubmit": {
    message: "フィールドを更新",
    description:
      "Primary submit button label in the Root Directory Verify Settings dialog (Render parity, w35/m1081)",
  },
  "services.buildDeploySuccess": {
    message: "ルートディレクトリを更新しました。",
    description: "Toast after setRootDir succeeds",
  },
  "services.buildDeployError": {
    message:
      "ルートディレクトリを更新できませんでした。もう一度お試しください。",
    description: "Toast after setRootDir fails",
  },
  "services.sourceUpdateSuccess": {
    message: "ソースを更新しました。",
    description:
      "Toast after a repository, branch, or image source update saves without triggering a deploy (e.g. suspended service or unbuilt build source)",
  },
  "services.sourceUpdateDeploying": {
    message: "ソースを更新しました。新しいデプロイを開始します。",
    description:
      "Toast after Update Source saves and immediately triggers a new deploy",
  },
  "services.sourceUpdateError": {
    message: "ソースを更新できませんでした。もう一度お試しください。",
    description:
      "Fallback toast when a source update fails without a server reason",
  },
  "services.sourceImageTitle": {
    message: "イメージ",
    description:
      "Settings section heading for a service deployed from an image",
  },
  "services.sourceBuildDescription": {
    message: "{type} のビルドソース",
    description:
      "Settings Source row help for a repository or linked build source",
  },
  "services.sourceCredentialLabel": {
    message: "認証情報",
    description:
      "Settings Image section: the registry credential used by the service",
  },
  "services.sourceNoCredentials": {
    message: "認証情報なし",
    description: "Settings Image section: no registry credential is attached",
  },
  "services.sourceImageDescription": {
    message: "{type} のイメージソース",
    description:
      "Settings' Source card description for an image-backed service ({type} = the service-type badge label, e.g. Web Service; Render's Settings > Image > Source help text: 'The image source for your <userFacingType>', without a full stop, w1/234)",
  },
  "services.sourceDialogDescription": {
    message:
      "Git リポジトリ、既存のビルドソース、または Docker イメージを選択してください。送信すると新しいデプロイが開始されます。",
    description:
      "Update Source dialog description for non-static services (Render parity)",
  },
  "services.sourceDialogDescriptionStatic": {
    message:
      "この Static Site の元となる Git リポジトリを選択してください。送信すると新しいデプロイが開始されます。",
    description:
      "Update Source dialog description for static sites (Render parity)",
  },
  "services.sourceMissing": {
    message: "未設定",
    description: "Source card fallback when no source value is available",
  },
  "services.sourceRepoAccessLostTitle": {
    message: "bex の GitHub アプリはこのリポジトリを読み取れません",
    description:
      "Settings → Source warning title: the GitHub App connected this service's repository and can no longer read it (repoAccessLost, w10/m490)",
  },
  "services.sourceRepoAccessLostBody": {
    message:
      "プッシュでこのサービスはデプロイされなくなりました。リポジトリが別の GitHub アカウントに移動した場合は、そのアカウントに GitHub アプリをインストールしてください。そうでない場合は、アプリにリポジトリへのアクセスを再度許可してください。",
    description:
      "Settings → Source warning body: pushes stop reaching bex once the GitHub App loses the repository (moved to an account without the app, or the grant was revoked); what to do (w10/m490)",
  },
  "services.sourceEdit": {
    message: "編集",
    description: "Button opening the Update Source dialog",
  },
  "services.sourceDialogTitle": {
    message: "ソースを更新",
    description: "Update Source dialog title",
  },
  "services.sourcePickerLabel": {
    message: "ソースを選択",
    description: "Label above the source kind picker in Update Source",
  },
  "services.sourceBranchHint": {
    message: "ブランチを選択するか、一覧にないブランチを入力してください。",
    description: "Branch picker free-text fallback hint",
  },
  "services.sourceBranchEmpty": {
    message: "一致するブランチがありません。ブランチ名を入力してください。",
    description: "Empty state for the Update Source branch picker",
  },
  "services.sourceTabBuildSource": {
    message: "ビルドソース",
    description: "Update Source tab: build the service from a build source",
  },
  "services.sourceBuildSourceLabel": {
    message: "ビルドソース",
    description: "Source card and Update Source: build source field label",
  },
  "services.sourceBuildSourceBuildsFrom": {
    message: "ビルド元",
    description:
      "Source card: the repository or image the linked build source builds from",
  },
  "services.sourceBuildSourceEmpty": {
    message:
      "このワークスペースにはまだビルドソースがありません。API または MCP で作成してから、ここでサービスをリンクしてください。",
    description: "Update Source build source tab: empty state",
  },
  "services.sourceBuildSourceLoadError": {
    message:
      "このワークスペースのビルドソースを読み込めませんでした。ダイアログを閉じて、もう一度お試しください。",
    description: "Update Source build source tab: the list failed to load",
  },
  "services.sourceBuildSourcePlaceholder": {
    message: "ビルドソースを選択",
    description: "Update Source build source picker placeholder",
  },
  "services.sourceBuildSourceStartHint": {
    message:
      "このビルドソースはネイティブランタイムを使用するため、サービスには独自の開始コマンドが必要です。",
    description:
      "Update Source: why a native-runtime build source needs a start command",
  },
  "services.sourceBuildCommandOptionalHint": {
    message:
      "任意です。空のままにするとリポジトリのファイルがそのまま公開されます。",
    description:
      "Update Source static-site Build Command helper: build command is optional",
  },
  "services.sourcePublishDirectoryRequired": {
    message: "公開ディレクトリを入力してください。",
    description:
      "Update Source static-site Publish Directory validation error when blank",
  },
  "services.sourceDeploy": {
    message: "デプロイ",
    description:
      "Primary submit button in Update Source for Git and Build Source tabs",
  },
  "services.sourceDeploying": {
    message: "デプロイ中",
    description:
      "In-flight submit button label in Update Source for Git and Build Source tabs",
  },
  "services.sourceConnect": {
    message: "接続",
    description:
      "Primary submit button in Update Source for the Existing Image tab",
  },
  "services.sourceConnecting": {
    message: "接続中",
    description:
      "In-flight submit button label in Update Source for the Existing Image tab",
  },
  "services.startCommandLabel": {
    message: "開始コマンド",
    description: "Build & Deploy: native-runtime start-command label",
  },
  "services.dockerCommandLabel": {
    message: "Docker コマンド",
    description: "Build & Deploy: Docker CMD override label (Render wording)",
  },
  "services.startCommandHint": {
    message: "ビルドが成功した後にこのサービスを開始するコマンドです。",
    description: "Build & Deploy: native start-command help text",
  },
  "services.dockerCommandHint": {
    message:
      "Dockerfile の CMD を上書きします。空欄にすると、イメージのデフォルトのコマンドを使用します。",
    description: "Build & Deploy: Docker Command help text",
  },
  "services.startCommandConfirmEmpty": {
    message: "デフォルトのコマンド",
    description: "Build & Deploy: empty command phrase in confirmation title",
  },
  "services.startCommandPlaceholder": {
    message: "例: npm start",
    description: "Build & Deploy: start-command input placeholder",
  },
  "services.startCommandEdit": {
    message: "開始コマンドを編集",
    description: "Build & Deploy: accessible command edit button label",
  },
  "services.dockerCommandEdit": {
    message: "Docker コマンドを編集",
    description: "Build & Deploy: accessible Docker Command edit button label",
  },
  "services.dockerCommandPlaceholder": {
    message: "例: bin/server",
    description: "Build & Deploy: Docker Command input placeholder",
  },
  "services.startCommandConfirmTitle": {
    message: "開始コマンドを {value} に変更しますか？",
    description: "Build & Deploy: command-change confirmation title",
  },
  "services.dockerCommandConfirmTitle": {
    message: "Docker コマンドを {value} に変更しますか？",
    description: "Build & Deploy: Docker Command confirmation title",
  },
  "services.startCommandConfirmBody": {
    message:
      "サービスは新しいコマンドで再デプロイされます。処理中のリクエストは、古いインスタンスが置き換えられる前に完了します。",
    description: "Build & Deploy: command-change confirmation body",
  },
  "services.startCommandConfirmBodyNeverLive": {
    message:
      "サービスは新しいコマンドでデプロイされます。まだ何も配信されておらず、デプロイが成功すると公開されます。",
    description:
      "Deploy: command change confirm body for a service that has never gone live (w4/548)",
  },
  "services.startCommandSuccess": {
    message: "開始コマンドを更新しました。",
    description: "Toast after setStartCommand succeeds",
  },
  "services.startCommandError": {
    message: "開始コマンドを更新できませんでした。もう一度お試しください。",
    description: "Toast after setStartCommand fails",
  },
  "services.dockerCommandSuccess": {
    message: "Docker コマンドを更新しました。",
    description:
      "Toast after a Dockerfile or Existing Image service's Docker Command is saved",
  },
  "services.dockerCommandError": {
    message: "Docker コマンドを更新できませんでした。もう一度お試しください。",
    description:
      "Toast when saving a Dockerfile or Existing Image service's Docker Command fails",
  },
  "services.buildCommandLabel": {
    message: "ビルドコマンド",
    description:
      "Build & Deploy: build-command field label (all service types' settings + the New Service form)",
  },
  "services.buildCommandHint": {
    message:
      "サービスをビルドするコマンドです（例: npm run build）。空欄にすると、ランタイムのデフォルトを使用します。",
    description:
      "Build & Deploy: build-command help text — shown for every service type, so it must not assume static-site output",
  },
  "services.buildCommandConfirmEmpty": {
    message: "ランタイムのデフォルト",
    description:
      "Build & Deploy: empty build-command phrase in confirmation title",
  },
  "services.buildCommandBlank": {
    message: "空欄にはできません",
    description:
      "Build & Deploy: inline error when a non-static service's build command is saved blank (Render's \"Cannot be blank\")",
  },
  "services.buildCommandPlaceholder": {
    message: "npm run build",
    description: "Build & Deploy: build-command input placeholder",
  },
  "services.buildCommandEdit": {
    message: "ビルドコマンドを編集",
    description: "Build & Deploy: accessible build-command edit button label",
  },
  "services.buildCommandConfirmTitle": {
    message: "ビルドコマンドを {value} に変更しますか？",
    description: "Build & Deploy: build-command change confirmation title",
  },
  "services.buildCommandConfirmBody": {
    message:
      "サービスは新しいビルドコマンドで再デプロイされます。既存のリクエストは、古いインスタンスが置き換えられる前に処理を完了します。",
    description: "Build & Deploy: build-command change confirmation body",
  },
  "services.buildCommandConfirmBodyNeverLive": {
    message:
      "サービスは新しいビルドコマンドでビルドされ、デプロイされます。まだ何も配信されておらず、デプロイが成功すると公開されます。",
    description:
      "Build & Deploy: build-command change confirm body for a service that has never gone live (w4/548)",
  },
  "services.buildCommandConfirmBodyStatic": {
    message:
      "新しいビルドコマンドで再ビルドを開始します。新しいビルドが正常に公開されるまで、サイトは現在公開中のバージョンを配信し続けます。",
    description:
      "Build & Deploy: static-site build-command change confirmation body (atomic publish, no instances)",
  },
  "services.buildCommandConfirmBodyCron": {
    message:
      "新しいビルドコマンドで再ビルドを開始します。新しいビルドが成功すると、以降のスケジュール実行でそのビルドが使用されます。",
    description:
      "Build & Deploy: cron-job build-command change confirmation body (no long-running instances to drain)",
  },
  "services.staticBuildConfirmBodyNeverLive": {
    message:
      "この変更でビルドを開始します。サイトはまだ公開されていません。このビルドが成功すると公開されます。",
    description:
      "Build & Deploy: a static site's build-command or root-directory change confirm body when the site has never been published (w4/548)",
  },
  "services.buildCommandSuccess": {
    message: "ビルドコマンドを更新しました。",
    description: "Toast after setBuildCommand succeeds",
  },
  "services.buildCommandError": {
    message: "ビルドコマンドを更新できませんでした。もう一度お試しください。",
    description: "Toast after setBuildCommand fails",
  },
  "services.dockerfilePathLabel": {
    message: "Dockerfile のパス",
    description: "Build & Deploy: Dockerfile-path field label",
  },
  "services.dockerfilePathHint": {
    message:
      "ルートディレクトリからの相対パスで Dockerfile を指定します。空欄にすると Dockerfile を使用します。",
    description: "Build & Deploy: Dockerfile-path help text",
  },
  "services.dockerfilePathConfirmEmpty": {
    message: "デフォルトの Dockerfile",
    description: "Build & Deploy: empty Dockerfile-path confirmation phrase",
  },
  "services.dockerfilePathPlaceholder": {
    message: "例: docker/Dockerfile.prod",
    description: "Build & Deploy: Dockerfile-path input placeholder",
  },
  "services.dockerfilePathEdit": {
    message: "Dockerfile のパスを編集",
    description: "Build & Deploy: accessible Dockerfile-path edit label",
  },
  "services.dockerfilePathConfirmTitle": {
    message: "Dockerfile のパスを {value} に変更しますか？",
    description: "Build & Deploy: Dockerfile-path confirmation title",
  },
  "services.dockerfilePathConfirmBody": {
    message:
      "サービスは選択した Dockerfile から再ビルドされ、生成されたイメージがデプロイされます。",
    description: "Build & Deploy: Dockerfile-path confirmation body",
  },
  "services.dockerfilePathSuccess": {
    message: "Dockerfile のパスを更新しました。",
    description: "Toast after setDockerfilePath succeeds",
  },
  "services.dockerfilePathError": {
    message:
      "Dockerfile のパスを更新できませんでした。もう一度お試しください。",
    description: "Toast after setDockerfilePath fails",
  },
  "services.dockerContextLabel": {
    message: "Docker ビルドコンテキストのディレクトリ",
    description: "Build & Deploy: Docker build context field label (w8/m128)",
  },
  "services.dockerContextHint": {
    message:
      "ルートディレクトリからの相対パスでビルドコンテキストを指定します。空欄にするとルートディレクトリになります。",
    description: "Build & Deploy: Docker build context help text",
  },
  "services.dockerContextConfirmEmpty": {
    message: "ルートディレクトリ",
    description:
      "Build & Deploy: empty Docker build context confirmation phrase",
  },
  "services.dockerContextPlaceholder": {
    message: "例: .",
    description: "Build & Deploy: Docker build context input placeholder",
  },
  "services.dockerContextEdit": {
    message: "Docker ビルドコンテキストのディレクトリを編集",
    description: "Build & Deploy: accessible Docker build context edit label",
  },
  "services.dockerContextConfirmTitle": {
    message:
      "Docker ビルドコンテキストのディレクトリを {value} に変更しますか？",
    description: "Build & Deploy: Docker build context confirmation title",
  },
  "services.dockerContextConfirmBody": {
    message:
      "サービスは新しいビルドコンテキストで再ビルドされ、生成されたイメージがデプロイされます。",
    description: "Build & Deploy: Docker build context confirmation body",
  },
  "services.dockerContextSuccess": {
    message: "Docker ビルドコンテキストのディレクトリを更新しました。",
    description: "Toast after setDockerContext succeeds",
  },
  "services.dockerContextError": {
    message:
      "Docker ビルドコンテキストのディレクトリを更新できませんでした。もう一度お試しください。",
    description: "Toast after setDockerContext fails",
  },
  "services.buildFilterLabel": {
    message: "ビルドフィルター",
    description: "Build & Deploy: label for the build-filters editor",
  },
  "services.buildFilterHint": {
    message:
      "git push で一致するファイルが変更されたときだけデプロイを開始します。パスは、ルートディレクトリを設定していてもリポジトリのルートからの相対 glob パターンです（例: src/**, **/*.md）。",
    description: "Build & Deploy: help text for the build-filters editor",
  },
  "services.buildFilterIncludedTitle": {
    message: "含めるパス",
    description: "Build & Deploy: title for the included-paths list",
  },
  "services.buildFilterIncludedHint": {
    message:
      "変更されたファイルがいずれかに一致する場合のみ、push でデプロイされます。ルートディレクトリの外側のファイルも同様です。空の場合は、ルートディレクトリ内のすべてのパスが対象です。",
    description: "Build & Deploy: help text for the included-paths list",
  },
  "services.buildFilterIncludedPlaceholder": {
    message: "例: src/**",
    description: "Build & Deploy: placeholder for an included-path input",
  },
  "services.buildFilterAddIncluded": {
    message: "含めるパスを追加",
    description: "Build & Deploy: add-row button for the included-paths list",
  },
  "services.buildFilterRemoveIncluded": {
    message: "含めるパスを削除",
    description: "Build & Deploy: remove-row label for an included path",
  },
  "services.buildFilterIgnoredTitle": {
    message: "無視するパス",
    description: "Build & Deploy: title for the ignored-paths list",
  },
  "services.buildFilterIgnoredHint": {
    message:
      "いずれかに一致する変更ファイルは、含めるパスにも一致していても、デプロイを開始しません。",
    description: "Build & Deploy: help text for the ignored-paths list",
  },
  "services.buildFilterIgnoredPlaceholder": {
    message: "例: docs/**",
    description: "Build & Deploy: placeholder for an ignored-path input",
  },
  "services.buildFilterAddIgnored": {
    message: "無視するパスを追加",
    description: "Build & Deploy: add-row button for the ignored-paths list",
  },
  "services.buildFilterRemoveIgnored": {
    message: "無視するパスを削除",
    description: "Build & Deploy: remove-row label for an ignored path",
  },
  "services.buildPathTooLong": {
    message: "512 バイト以内で入力してください",
    description:
      "Inline error under a Root Directory, Dockerfile Path, Docker Build Context or Build Filter pattern over the server's 512-byte limit; a Chinese character is 3 bytes (w21/045)",
  },
  "services.buildPathControlChar": {
    message: "制御文字やタブは使用できません",
    description:
      "Inline error under a build path or Build Filter pattern with a control character (w21/045)",
  },
  "services.buildPathBackslash": {
    message: "パスの区切りには \\ ではなく / を使用してください",
    description:
      "Inline error under a build path or Build Filter pattern with a backslash (w21/045)",
  },
  "services.buildPathAbsolute": {
    message:
      "リポジトリからの相対パスにしてください。/ で始めることはできません",
    description:
      "Inline error under a build path or Build Filter pattern that starts with / (w21/045)",
  },
  "services.buildPathDotDot": {
    message:
      "リポジトリの外に出ることはできません。.. セグメントは使用できません",
    description:
      "Inline error under a build path or Build Filter pattern with a .. segment (w21/045)",
  },
  "services.buildPathEmptySegment": {
    message: "空のセグメントは使用できません。// や末尾の / は指定できません",
    description:
      "Inline error under a Dockerfile Path or Docker Build Context with an empty path segment; the Root Directory normalizes these away (w21/045)",
  },
  "services.buildFilterUnclosedClass": {
    message: "[ が ] で閉じられていません",
    description:
      "Inline error under a Build Filter glob with an unclosed character class (w21/045)",
  },
  "services.healthCheckPathSlash": {
    message: "/ で始めるか、ポートのみの確認にする場合は空にしてください",
    description:
      "Inline error under a Health Check Path that does not start with / (w21/045)",
  },
  "services.buildFilterSave": {
    message: "ビルドフィルターを保存",
    description: "Build & Deploy: save button for the build-filters editor",
  },
  "services.buildFilterSuccess": {
    message: "ビルドフィルターを更新しました。",
    description: "Toast after setBuildFilter succeeds",
  },
  "services.buildFilterError": {
    message: "ビルドフィルターを更新できませんでした。もう一度お試しください。",
    description: "Toast after setBuildFilter fails",
  },
  "services.preDeployLabel": {
    message: "プレデプロイコマンド",
    description: "Build & Deploy: label for the pre-deploy command field",
  },
  "services.preDeployHint": {
    message:
      "トラフィックを受け付ける前に、新しいイメージに対して一度だけ実行されます（例: データベースのマイグレーション）。ゼロ以外の終了コードでデプロイは失敗し、以前のバージョンが公開されたままになります。",
    description: "Build & Deploy: help text for the pre-deploy command field",
  },
  "services.preDeployPaidOnly": {
    message: "プレデプロイコマンドは有料インスタンスでのみ利用できます。",
    description:
      "Tooltip on the lock of a Free service's Pre-Deploy Command field, and the create form's note under it (Render's words; paid web services, private services and background workers, w8/m131, w1/m1126)",
  },
  "services.preDeployPlaceholder": {
    message: "例: npm run migrate",
    description: "Build & Deploy: placeholder for the pre-deploy command input",
  },
  "services.preDeployEdit": {
    message: "プレデプロイコマンドを編集",
    description:
      "Build & Deploy: accessible label for the pre-deploy edit-pencil button",
  },
  "services.healthCheckPathConfirmTitle": {
    message: "ヘルスチェックパスを {value} に変更しますか？",
    description:
      "Settings: Health Check Path change confirmation title (w4/616)",
  },
  "services.healthCheckPathConfirmEmpty": {
    message: "TCP チェック",
    description:
      "Settings: empty Health Check Path phrase in its confirmation title",
  },
  "services.maxShutdownDelayConfirmTitle": {
    message: "最大シャットダウン遅延を {value} 秒に変更しますか？",
    description:
      "Settings: Max shutdown delay change confirmation title (w4/616)",
  },
  "services.preDeployConfirmTitle": {
    message: "プレデプロイコマンドを {value} に変更しますか？",
    description:
      "Settings: Pre-Deploy Command change confirmation title (w4/616)",
  },
  "services.preDeployConfirmEmpty": {
    message: "プレデプロイコマンドなし",
    description:
      "Settings: empty Pre-Deploy Command phrase in its confirmation title",
  },
  "services.settingRedeployConfirmBody": {
    message:
      "サービスは新しい設定で再デプロイされます。処理中のリクエストは、古いインスタンスが置き換えられる前に完了します。",
    description:
      "Settings: confirmation body for a setting whose save starts a deploy (w4/616)",
  },
  "services.settingRedeployConfirmBodyNeverLive": {
    message:
      "サービスは新しい設定でデプロイされます。まだ何も配信されておらず、デプロイが成功すると公開されます。",
    description:
      "Settings: deploying-setting confirmation body for a service that has never gone live (w4/616)",
  },
  "services.preDeployConfirmBody": {
    message:
      "サービスは再デプロイされ、新しいリリースが公開される前に新しいコマンドが実行されます。処理中のリクエストは、古いインスタンスが置き換えられる前に完了します。",
    description:
      "Settings: Pre-Deploy Command change confirmation body (w4/616)",
  },
  "services.preDeployConfirmBodyNeverLive": {
    message:
      "サービスはデプロイされ、リリースが公開される前に新しいコマンドが実行されます。まだ何も配信されておらず、デプロイが成功すると公開されます。",
    description:
      "Settings: Pre-Deploy Command confirmation body for a service that has never gone live (w4/616)",
  },
  "services.preDeploySuccess": {
    message:
      "プレデプロイコマンドを更新しました。新しいデプロイが開始されました。",
    description: "Toast after setPreDeployCommand succeeds",
  },
  "services.preDeployError": {
    message:
      "プレデプロイコマンドを更新できませんでした。もう一度お試しください。",
    description: "Toast after setPreDeployCommand fails",
  },
  "services.autoDeployLabel": {
    message: "自動デプロイ",
    description: "Build & Deploy: label for the auto-deploy toggle",
  },
  "services.autoDeployOnCommit": {
    message: "コミット時",
    description:
      "Auto-Deploy select option: redeploy on every matching git push (Render's autoDeployTrigger 'commit', w5/m53)",
  },
  "services.autoDeployAfterChecks": {
    message: "CI チェックの成功後",
    description:
      "Auto-Deploy select option: redeploy a pushed commit once all its GitHub checks pass (Render's autoDeployTrigger 'checksPass', w1/m181)",
  },
  "services.autoDeployOn": {
    message: "オン",
    description:
      "Auto-Deploy select option for a Build-Source-linked service: deploy whenever a new build of the Build Source succeeds",
  },
  "services.autoDeployOff": {
    message: "オフ",
    description:
      "Auto-Deploy select option: never redeploy on push (Render's autoDeployTrigger 'off')",
  },
  "services.autoDeployEdit": {
    message: "自動デプロイを編集",
    description:
      "Accessible label for the Auto-Deploy select's edit-pencil button",
  },
  "services.autoDeployViaGitHub": {
    message:
      "追跡中のブランチへの push があると、GitHub アプリ経由で自動的に再デプロイされます。",
    description:
      "Build & Deploy: source indicator when the connected GitHub App installation grants THIS repo (pushDeliveryMethod github_app)",
  },
  "services.autoDeployViaWebhook": {
    message:
      "リポジトリの手動 git Webhook にこのインストールの BEX_WEBHOOK_SECRET が設定されている場合のみ、push で再デプロイされます。",
    description:
      "Build & Deploy: source indicator when the GitHub App cannot deliver a push for this repo — no connection, another git host, or a repo the installation does not grant (pushDeliveryMethod manual_webhook)",
  },
  "services.autoDeployUnavailable": {
    message:
      "このリポジトリでは自動デプロイを実行できません。GitHub が push を bex に送信していません。GitHub アプリでリポジトリを連携するか、Deploy Hook でデプロイを開始してください。",
    description:
      "Build & Deploy: source indicator when no push can reach bex for this repo — the GitHub App does not cover it and this install rejects the shared manual webhook key (pushDeliveryMethod unavailable, w4/483)",
  },
  "services.autoDeployDeliveryUnknown": {
    message:
      "追跡中のブランチへの push が bex にどう届くかを確認しています…。この状態が続く場合は、GitHub に接続できず、配信方法を確認できません。",
    description:
      "Build & Deploy: source indicator while the per-repo push-delivery check is loading or returned unknown (GitHub unreachable) — states the uncertainty instead of naming a mechanism (w6/m99)",
  },
  "services.autoDeployOnSuccess": {
    message: "自動デプロイをオンにしました。",
    description: "Toast after enabling auto-deploy",
  },
  "services.autoDeployChecksSuccess": {
    message: "自動デプロイは CI チェックの成功を待つようになりました。",
    description: "Toast after choosing After CI Checks Pass",
  },
  "services.autoDeployOffSuccess": {
    message: "自動デプロイをオフにしました。",
    description: "Toast after disabling auto-deploy",
  },
  "services.autoDeployError": {
    message: "自動デプロイを変更できませんでした。もう一度お試しください。",
    description: "Toast after setAutoDeploy fails",
  },
  "services.deployHookTitle": {
    message: "Deploy Hook",
    description: "Settings tab: secret Deploy Hook section title",
  },
  "services.deployHookDescription": {
    message: "1 つのシークレット URL で、CI からデプロイを開始します。",
    description: "Settings tab: Deploy Hook section description",
  },
  "services.deployHookURLLabel": {
    message: "Deploy Hook の URL",
    description: "Accessible label for the secret Deploy Hook URL field",
  },
  "services.deployHookReveal": {
    message: "Deploy Hook の URL を表示",
    description: "Accessible label for the reveal-secret button",
  },
  "services.deployHookHide": {
    message: "Deploy Hook の URL を非表示",
    description: "Accessible label for the hide-secret button",
  },
  "services.deployHookCopy": {
    message: "Deploy Hook の URL をコピー",
    description: "Accessible label for the Deploy Hook copy button",
  },
  "services.deployHookCopied": {
    message: "Deploy Hook の URL をコピーしました。",
    description: "Toast after copying the Deploy Hook URL",
  },
  "services.deployHookCopyError": {
    message: "Deploy Hook の URL をコピーできませんでした。",
    description: "Toast after Deploy Hook URL clipboard failure",
  },
  "services.deployHookSecretHint": {
    message:
      "この URL は秘密にしてください。URL を知っている人は誰でも、API キーなしでこのサービスをデプロイできます。",
    description: "Security warning below the Deploy Hook URL",
  },
  "services.deployHookRegenerate": {
    message: "フックを再生成",
    description: "Deploy Hook rotation button",
  },
  "services.deployHookRegenerateTitle": {
    message: "Deploy Hook を再生成しますか？",
    description: "Deploy Hook rotation confirmation title",
  },
  "services.deployHookRegenerateWarning": {
    message:
      "現在の URL はすぐに使用できなくなります。この URL を使用しているすべての CI システム、cron ジョブ、連携を更新してください。",
    description: "Deploy Hook rotation confirmation warning",
  },
  "services.deployHookCancel": {
    message: "キャンセル",
    description: "Deploy Hook rotation confirmation cancel button",
  },
  "services.deployHookRegenerateConfirm": {
    message: "再生成",
    description: "Deploy Hook rotation confirmation action",
  },
  "services.deployHookRegenerated": {
    message:
      "Deploy Hook を再生成しました。古い URL は使用できなくなりました。",
    description: "Toast after successful Deploy Hook rotation",
  },
  "services.deployHookRegenerateError": {
    message: "Deploy Hook を再生成できませんでした。もう一度お試しください。",
    description: "Toast after Deploy Hook rotation fails",
  },
  "services.deployHookLoadError": {
    message: "Deploy Hook の URL を読み込めませんでした。",
    description: "Deploy Hook section query error",
  },
  "services.colType": {
    message: "タイプ",
    description: "Services table column header (service type)",
  },
  "services.typeWeb": {
    message: "Web Service",
    description: "Service-type badge: an HTTP service exposed at a URL",
  },
  "services.typePrivate": {
    message: "Private Service",
    description:
      "Service-type badge: an HTTP service reachable only in-cluster",
  },
  "services.typeWorker": {
    message: "Background Worker",
    description: "Service-type badge: runs with no HTTP port/URL",
  },
  "services.typeCron": {
    message: "Cron Job",
    description: "Service-type badge: runs a command on a schedule",
  },
  "services.typeStatic": {
    message: "Static Site",
    description:
      "Service-type badge: built output served from the object-store origin",
  },
  "services.staticTitle": {
    message: "Static Site",
    description:
      "Settings section title for a static site's publish dir + edge rules",
  },
  "services.staticDescription": {
    message:
      "公開される出力ディレクトリと、配信時に適用されるエッジルールです。",
    description: "Static Site settings section description",
  },
  "services.staticEdgeRulesHint": {
    message:
      "リダイレクト/リライトとレスポンスヘッダーには、それぞれ専用のページがあります:",
    description:
      "Settings hint pointing at the dedicated Redirects/Rewrites + Headers pages",
  },
  "services.staticCancel": {
    message: "キャンセル",
    description: "Cancel an inline edit",
  },
  "services.publishPathEscapes": {
    message:
      "このパスはリポジトリの外に出ています。公開ディレクトリはルートディレクトリを基準に解決されるため、.. セグメントを削除してください。",
    description:
      "Inline error under a repo-backed static site's publish directory whose .. segments leave the checkout (w21/050)",
  },
  "services.publishPathControlChar": {
    message: "制御文字や改行は使用できません",
    description:
      "Inline error under a static site's publish directory with a control character (w21/050)",
  },
  "services.publishPathLabel": {
    message: "公開ディレクトリ",
    description: "Label for a static site's publishPath",
  },
  "services.publishPathPlaceholder": {
    message: "dist",
    description: "Placeholder for the publish directory input",
  },
  "services.publishPathEdit": {
    message: "公開ディレクトリを編集",
    description:
      "Accessible label for the publish-directory edit-pencil button",
  },
  "services.publishPathHint": {
    message:
      "サイトのルートとして配信されるビルド出力ディレクトリです（例: dist, build, public）。変更するとサイトが再公開されます。",
    description: "Help text under the publish directory field",
  },
  "services.publishPathSaved": {
    message: "公開ディレクトリを更新しました",
    description: "Toast after saving a static site's publishPath",
  },
  "services.publishPathRepublishNote": {
    message: "まもなくサイトが再公開されます。",
    description: "Toast description after changing publishPath",
  },
  "services.publishPathError": {
    message: "公開ディレクトリを更新できませんでした",
    description: "Error toast for a failed publishPath change",
  },
  "services.routesTitle": {
    message: "リダイレクトとリライト",
    description: "Title for the static-site routes editor",
  },
  "services.routesHint": {
    message:
      "順番に照合され、最初に一致したものが適用されます。リダイレクトは 301 を返し、リライトは別のパスを配信します（SPA のフォールバックは /* を /index.html にリライトします）。:name セグメントは 1 つのパスセグメントを取得します。例: /blog/posts/:postid → /blog/:postid",
    description: "Help text for the routes editor",
  },
  "services.routeAdd": {
    message: "ルールを追加",
    description: "Add a route rule",
  },
  "services.routeType": {
    message: "アクション",
    description: "Route action column (Redirect or Rewrite)",
  },
  "services.routeSource": {
    message: "ソース",
    description: "Route source-path column",
  },
  "services.routeDestination": {
    message: "宛先",
    description: "Route destination-path column",
  },
  "services.routeRewrite": {
    message: "リライト",
    description: "Route type: rewrite",
  },
  "services.routeRedirect": {
    message: "リダイレクト",
    description: "Route type: redirect",
  },
  "services.routeTypeAria": {
    message: "ルール {n} のアクション",
    description:
      "A route rule's action select (aria-label), named by its row as Remove rule {n} is (w4/541)",
  },
  "services.routeSourceAria": {
    message: "ルール {n} のソース",
    description:
      "A route rule's source field (aria-label), named by its row (w4/541)",
  },
  "services.routeDestinationAria": {
    message: "ルール {n} の宛先",
    description:
      "A route rule's destination field (aria-label), named by its row (w4/541)",
  },
  "services.routeMoveUp": {
    message: "ルール {n} を上へ移動",
    description: "Move a route rule higher in priority order (aria-label)",
  },
  "services.routeMoveDown": {
    message: "ルール {n} を下へ移動",
    description: "Move a route rule lower in priority order (aria-label)",
  },
  "services.routeRemove": {
    message: "ルール {n} を削除",
    description: "Remove a route rule (aria-label)",
  },
  "services.routesLimitReached": {
    message: "ルールの上限（{max} 件）に達しています。",
    description:
      "Helper note shown when the static-site routes editor reaches the 100-rule limit",
  },
  "services.routesLimitExceeded": {
    message:
      "ルールは最大 {max} 件までです。保存するには余分なルールを削除してください。",
    description:
      "Inline error blocking Save when a static-site routes draft exceeds the 100-rule limit",
  },
  "services.routesSave": {
    message: "ルートを保存",
    description: "Save the routes list",
  },
  "services.staticRuleRequired": {
    message: "必須",
    description: "Inline error under an empty static-site rule field (w4/145)",
  },
  "services.staticRulePathSlash": {
    message: "/ で始まるパスにしてください",
    description:
      "Inline error under a static-site rule path that doesn't start with / (w4/145)",
  },
  "services.staticRuleExternalHost": {
    message:
      "固定ホストを持つ通常の http(s) URL を使用してください。例: https://example.org/new",
    description:
      "Inline error under a redirect destination that is an absolute URL without a literal host (w8/162)",
  },
  "services.staticRuleRewritePublicHost": {
    message:
      "プライベート、ループバック、リンクローカル、内部アドレスではなく、公開アクセス可能なホストを指定してください",
    description:
      "Inline error under an external rewrite destination targeting a non-public or cluster-internal host (ADR103 #4)",
  },
  "services.staticRuleLocalPath": {
    message: "//host ではなく、このサイト内のパスにしてください",
    description:
      "Inline error under a redirect/rewrite destination that is a network-path reference (w4/145)",
  },
  "services.staticRuleDestinationPathOrUrl": {
    message: "パスまたは http(s) URL にしてください",
    description:
      "Inline error under a redirect/rewrite destination whose first segment reads as a scheme other than http(s), such as javascript: (w33/007)",
  },
  "services.staticRuleFixRows": {
    message: "保存するには、マークされた行を修正してください。",
    description:
      "Note beside a disabled Save while a static-site rule row is invalid (w4/145)",
  },
  "services.staticRuleEmptyRow": {
    message: "保存するには、空の行を入力するか削除してください。",
    description:
      "Note beside a disabled Save while a static-site rule row is still completely empty (w4/145)",
  },
  "services.staticRuleRow": {
    message: "{row} 行目:",
    description:
      "Prefix naming the 1-based rule row in a server refusal, replacing its zero-based wire index (w4/145)",
  },
  "services.staticRulePathTooLong": {
    message: "2048 バイト以内で入力してください",
    description:
      "Inline error under an over-long static-site rule path; the server counts UTF-8 bytes, so a Chinese character is 3 (w4/402, w21/043)",
  },
  "services.staticRuleSourceRepeatsPlaceholder": {
    message: "各 :name はソース内で 1 回だけ使用できます",
    description:
      "Inline error under a redirect/rewrite source that declares the same :name placeholder twice (w21/043)",
  },
  "services.staticRuleUndeclaredPlaceholder": {
    message: "ソースで宣言されていない :name を使用しています",
    description:
      "Inline error under a redirect/rewrite destination whose :name placeholder (other than :splat) the source never declares (w21/043)",
  },
  "services.staticRuleHeaderNameTooLong": {
    message: "256 文字以内で入力してください",
    description: "Inline error under an over-long header name (w4/402)",
  },
  "services.staticRuleHeaderNameInvalid": {
    message: "有効な HTTP ヘッダー名ではありません",
    description:
      "Inline error under a header name with characters a header name can't hold (w4/402)",
  },
  "services.staticRuleHeaderNameReserved": {
    message: "このヘッダーはサーバーが設定するため、上書きできません",
    description:
      "Inline error under a reserved header name such as Content-Length (w4/402)",
  },
  "services.staticRuleHeaderValueTooLong": {
    message: "4096 バイト以内で入力してください",
    description: "Inline error under an over-long header value (w4/402)",
  },
  "services.staticRuleHeaderValueInvalid": {
    message: "ヘッダー値に使用できない文字が含まれています",
    description:
      "Inline error under a header value with a control character (w4/402)",
  },
  "services.staticRuleCookieDomain": {
    message: "共有ホスティングでは、Set-Cookie で Domain を設定できません",
    description:
      "Inline error under a Set-Cookie value carrying a Domain attribute (w4/402)",
  },
  "services.staticRoutesSaved": {
    message: "ルートを更新しました",
    description: "Toast after saving routes",
  },
  "services.staticRoutesError": {
    message: "ルートを更新できませんでした",
    description: "Error toast for a failed routes save",
  },
  "services.headersTitle": {
    message: "レスポンスヘッダー",
    description: "Title for the static-site custom-headers editor",
  },
  "services.headersHint": {
    message:
      "パスが一致するレスポンスに、カスタムのレスポンスヘッダーを追加します。Content-Length などのボディのフレーミングや接続に関するヘッダーはサーバーが設定するため、上書きできません。Content-Encoding は、実際に圧縮して保存されているファイルにのみ設定してください。",
    description: "Help text for the headers editor",
  },
  "services.headerAdd": {
    message: "ヘッダーを追加",
    description: "Add a custom header",
  },
  "services.headerPath": {
    message: "パス",
    description: "Header path column",
  },
  "services.headerName": {
    message: "名前",
    description: "Header name column",
  },
  "services.headerValue": {
    message: "値",
    description: "Header value column",
  },
  "services.headerPathAria": {
    message: "ヘッダー {n} のパス",
    description:
      "A header rule's path field (aria-label), named by its row as Remove header {n} is (w4/541)",
  },
  "services.headerNameAria": {
    message: "ヘッダー {n} の名前",
    description:
      "A header rule's name field (aria-label), named by its row (w4/541)",
  },
  "services.headerValueAria": {
    message: "ヘッダー {n} の値",
    description:
      "A header rule's value field (aria-label), named by its row (w4/541)",
  },
  "services.headerRemove": {
    message: "ヘッダー {n} を削除",
    description: "Remove a header (aria-label)",
  },
  "services.headersLimitReached": {
    message: "ヘッダーの上限（{max} 件）に達しています。",
    description:
      "Helper note shown when the static-site headers editor reaches the 100-header limit",
  },
  "services.headersLimitExceeded": {
    message:
      "ヘッダーは最大 {max} 件までです。保存するには余分なヘッダーを削除してください。",
    description:
      "Inline error blocking Save when a static-site headers draft exceeds the 100-header limit",
  },
  "services.headersSave": {
    message: "ヘッダーを保存",
    description: "Save the headers list",
  },
  "services.staticHeadersSaved": {
    message: "ヘッダーを更新しました",
    description: "Toast after saving headers",
  },
  "services.staticHeadersError": {
    message: "ヘッダーを更新できませんでした",
    description: "Error toast for a failed headers save",
  },
  "services.typeUnknown": {
    message: "サービス",
    description: "Service-type badge fallback for an unrecognized type",
  },
  "services.cronRunColDuration": {
    message: "所要時間",
    description:
      "Cron Runs page: the Duration column's header, and a row's duration for assistive tech (Render's DURATION, w3/m556)",
  },
  "services.cronRunStatusSucceeded": {
    message: "実行成功",
    description:
      "Cron Runs page: a successful run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusFailed": {
    message: "実行失敗",
    description:
      "Cron Runs page: a failed run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusCanceled": {
    message: "キャンセル済み",
    description:
      "Cron Runs page: a canceled run's status in its icon's tooltip, and its line when no one is named as canceling it (Render's text, w3/m556)",
  },
  "services.cronRunStatusInProgress": {
    message: "進行中",
    description:
      "Cron Runs page: the status of a run that has not ended, started or not, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusLastSuccessful": {
    message: "最後に成功した実行",
    description:
      "Cron Runs page: the newest successful run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunCancel": {
    message: "キャンセル",
    description:
      "Cron Runs page: a run in progress's Cancel button, which cancels it at once (Render's text, w3/m556)",
  },
  "services.cronRunCancelError": {
    message: "Cron の実行をキャンセルできませんでした。",
    description: "Toast after cron run cancellation fails",
  },
  "services.cronTriggerRun": {
    message: "実行をトリガー",
    description: "Button that fires an immediate cron run (Render parity)",
  },
  "services.cronTriggerError": {
    message:
      "実行をトリガーできませんでした。しばらくしてからもう一度お試しください。",
    description:
      "Toast, kept until dismissed, when Trigger Run fails and the server gave no message (Render's text, w3/m555)",
  },
  "services.cronTriggerForbidden": {
    message: "この Cron Job を実行する権限がありません。",
    description:
      "Toast, kept until dismissed, when Trigger Run is refused for permission (Render's text, w3/m555)",
  },
  "services.cronTriggerNoBuild": {
    message: "成功したビルドが見つかりません。{deploys}を確認してください。",
    description:
      "Tooltip of a disabled Trigger Run on a repo-backed cron job whose build never succeeded; {deploys} is a link to its Deploys page, named by services.navDeploys (Render's text, w3/m555)",
  },
  "services.cronTriggerSuspended": {
    message: "実行をトリガーするには、この Cron Job を再開してください。",
    description:
      "Tooltip of a disabled Trigger Run while the cron job is suspended, shown in the Runs page's empty states (Render's text, w3/m556)",
  },
  "services.cronRunsLoadMore": {
    message: "さらに読み込む",
    description: "Cron run history pagination button",
  },
  "services.cronRunsLoadingMore": {
    message: "読み込み中…",
    description: "Cron run history pagination busy label",
  },
  "services.cronRunsLoadError": {
    message: "Cron の実行履歴を読み込めませんでした。",
    description: "Cron run history read error",
  },
  "services.cronRunsLoadFailed": {
    message:
      "申し訳ありません。この Cron Job の実行を読み込めませんでした。ページを更新してもう一度お試しください。",
    description:
      "Cron Runs page: the warning shown in place of the list when the runs could not be read (Render's text, w3/m556)",
  },
  "services.cronRunsSearchPlaceholder": {
    message: "Cron Job の実行を検索",
    description:
      "Cron Runs page: the search field's placeholder and name (Render's text, w3/m556)",
  },
  "services.cronRunsSearchClear": {
    message: "検索をクリア",
    description:
      "Cron Runs page: the search field's clear button, for assistive tech (w3/m556)",
  },
  "services.cronRunsColRun": {
    message: "実行",
    description:
      "Cron Runs page: the list's first column header, before the count (Render's RUN, w3/m556)",
  },
  "services.cronRunsColTrigger": {
    message: "トリガー",
    description:
      "Cron Runs page: the Trigger column's header, and a row's trigger for assistive tech (Render's TRIGGER, w3/m556)",
  },
  "services.cronRunTitle": {
    message: "Cron Job の実行",
    description: "Cron Runs page: a run row's title (Render's text, w3/m556)",
  },
  "services.cronRunStartedAgo": {
    message: "{timestamp} に実行",
    description:
      'Cron Runs page: when a run started, under its title; {timestamp} is elapsed text like "2 hours ago" (Render\'s "Run 21h ago", w3/m556)',
  },
  "services.cronRunBy": {
    message: "{user} が実行",
    description:
      'Cron Runs page: after when a run started, the email of the user who triggered it (Render\'s "by <user>", w3/m556)',
  },
  "services.cronRunByYou": {
    message: "あなたが実行",
    description:
      'Cron Runs page: after when a run started, when the viewer triggered it (Render\'s "by you", w3/m556)',
  },
  "services.cronRunCanceledBy": {
    message: "{user} がキャンセル",
    description:
      "Cron Runs page: a canceled run's line naming the email of the user who canceled it (Render's text, w3/m556)",
  },
  "services.cronRunCanceledByYou": {
    message: "あなたがキャンセル",
    description:
      "Cron Runs page: a canceled run's line when the viewer canceled it (Render's \"Canceled by you\", w3/m556)",
  },
  "services.cronRunTriggerScheduled": {
    message: "スケジュール",
    description:
      "Cron Runs page: the trigger of a run the schedule started (Render's text, w3/m556)",
  },
  "services.cronRunTriggerManual": {
    message: "手動",
    description:
      "Cron Runs page: the trigger of a run a user started (Render's text, w3/m556)",
  },
  "services.cronRunsNoMatchTitle": {
    message: "一致する結果はありません",
    description:
      "Cron Runs page: title when the search matches none of the loaded runs (Render's text, w3/m556)",
  },
  "services.cronRunsNoMatchBody": {
    message:
      "お探しのものが見つかりませんか？検索語を変えるか、入力ミスがないか確認してください。",
    description:
      "Cron Runs page: body when the search matches none of the loaded runs (Render's text, w3/m556)",
  },
  "services.cronRunsResetSearch": {
    message: "検索をリセット",
    description:
      "Cron Runs page: the button that clears a search that matched nothing (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyRecentTitle": {
    message: "この Cron Job は過去 90 日間実行されていません。",
    description:
      "Cron Runs page: title when a cron job whose build succeeded lists no runs (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyRecentBody": {
    message:
      "手動で実行をトリガーするか、次のスケジュール実行を待ってください。",
    description:
      "Cron Runs page: body when a cron job whose build succeeded lists no runs, above Trigger Run (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyNeverTitle": {
    message: "この Cron Job はまだ実行されていません。",
    description:
      "Cron Runs page: title when a cron job whose build never succeeded has no runs (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyNeverBody": {
    message:
      "最初のビルドが完了すると実行されます。手動で実行をトリガーすることもできます。",
    description:
      "Cron Runs page: body when a cron job whose build never succeeded has no runs, above Trigger Run (Render's text, w3/m556)",
  },
  "services.cronRunsCount_other": {
    message: "{count} 件の実行",
    description:
      "Cron Runs page: the list's count, for assistive tech, beside RUN (Render's \"30 runs\", w3/m556)",
  },
  "services.suspendCardDescription": {
    message:
      "サービスを一時停止すると、サービスがシャットダウンし、トラフィックの処理を停止します。URL と証明書は保持され、いつでも再開できます。",
    description:
      "Settings tab suspend section description, for the types served at a public host",
  },
  "services.suspendCardDescriptionNoUrl": {
    message:
      "サービスを一時停止すると、サービスがシャットダウンし、実行を停止します。いつでも再開できます。",
    description:
      "Settings tab suspend section description, for private services and background workers — neither has a public URL or certificates to keep",
  },
  "services.resumeCardDescription": {
    message:
      "サービスを再開すると、再びオンラインになり、トラフィックの処理を再開します。",
    description: "Settings tab resume section description",
  },
  "services.resumeCardDescriptionCrashLoop": {
    message:
      "このサービスは、24 時間にわたって起動と正常化に繰り返し失敗したため、一時停止されました。設定の誤り、アプリケーションコードのバグ、コンピュートプランのサイズ不足が原因であることがよくあります。原因を修正してから再開して、オンラインに戻してください。",
    description:
      "Settings tab resume section description for a service the platform suspended for a crash loop (stuck_crashlooping)",
  },
  "services.resumeCardDescriptionCron": {
    message: "この Cron Job を再開すると、スケジュール実行が再開されます。",
    description: "Settings tab resume section description for a cron job",
  },
  "services.deleteOrSuspendTitle": {
    message: "削除または一時停止",
    description:
      "Settings tab: the last section's title, Render's \"Delete or suspend\": the delete row, then the suspend or resume row (w1/m1125)",
  },
  "services.dangerZoneDescription": {
    message:
      "サービスを削除すると、サービス、そのデプロイ、URL が完全に削除されます。この操作は元に戻せません。",
    description:
      "Settings tab delete section description, for the types served at a public host",
  },
  "services.dangerZoneDescriptionNoUrl": {
    message:
      "サービスを削除すると、サービスとそのデプロイが完全に削除されます。この操作は元に戻せません。",
    description:
      "Settings tab delete section description, for private services, background workers and cron jobs — none of which have a URL to remove",
  },
  "services.deleteButton": {
    message: "サービスを削除",
    description: "Danger-zone button that opens the delete-confirm dialog",
  },
  "services.deleteConfirmTitle": {
    message: "{name} を削除しますか？",
    description: "Delete-confirm dialog title",
  },
  "services.deleteConfirmBody": {
    message:
      "この操作は元に戻せません。この {type} を削除してもよろしいですか？",
    description:
      "Delete-confirm dialog body ({type} = lowercase Render type words, e.g. 'web service')",
  },
  "services.deleteConfirmPrompt": {
    message: "確認のため、下に {phrase} と入力してください。",
    description:
      "Body prompt naming Render's exact 'sudo delete <type> <name>' phrase (rendered bold by SudoCommandField)",
  },
  "services.deleteCancel": {
    message: "キャンセル",
    description: "Delete-confirm dialog cancel button",
  },
  "services.deleteConfirm": {
    message: "サービスを削除",
    description:
      "Delete-confirm dialog submit button (armed once the name matches)",
  },
  "services.deleteSuccess": {
    message: "{name} を削除しました",
    description: "Toast on a successful service delete",
  },
  "services.deleteError": {
    message: "{name} を削除できませんでした",
    description: "Toast on a failed service delete",
  },
  "services.newServiceButton": {
    message: "新しいサービス",
    description:
      "Button on the services list page that opens the create wizard",
  },
  "services.createTitle": {
    message: "新しいサービス",
    description: "Create-wizard page title",
  },
  "services.createWebTitle": {
    message: "新しい Web Service",
    description:
      "Create-wizard page title when the web_service type is selected",
  },
  "services.createWebDescription": {
    message:
      "Git リポジトリまたは Docker イメージから Web Service をデプロイします。",
    description:
      "Create-wizard page subtitle when the web_service type is selected",
  },
  "services.createPrivateTitle": {
    message: "新しい Private Service",
    description:
      "Create-wizard page title when the private_service type is selected",
  },
  "services.createPrivateDescription": {
    message:
      "Git リポジトリまたは Docker イメージから Private Service をデプロイします。",
    description:
      "Create-wizard page subtitle when the private_service type is selected",
  },
  "services.createWorkerTitle": {
    message: "新しい Background Worker",
    description:
      "Create-wizard page title when the background_worker type is selected",
  },
  "services.createWorkerDescription": {
    message:
      "Git リポジトリまたは Docker イメージから Background Worker をデプロイします。",
    description:
      "Create-wizard page subtitle when the background_worker type is selected",
  },
  "services.createStaticTitle": {
    message: "新しい Static Site",
    description:
      "Create-wizard page title when the static_site type is selected",
  },
  "services.createStaticDescription": {
    message: "Git リポジトリから Static Site をビルドしてデプロイします。",
    description:
      "Create-wizard page subtitle when the static_site type is selected",
  },
  "services.createCronTitle": {
    message: "新しい Cron Job",
    description: "Create-wizard page title when the cron_job type is selected",
  },
  "services.createCronDescription": {
    message: "コマンドを定期的なスケジュールで実行します。",
    description:
      "Create-wizard page subtitle when the cron_job type is selected",
  },
  "services.createSourceTitle": {
    message: "ソースコード",
    description: "Create-wizard source-picker section label",
  },
  "services.createTabGitHub": {
    message: "GitHub",
    description: "Create-wizard source-tab label for connected GitHub repos",
  },
  "services.createTabPublicGit": {
    message: "公開 Git URL",
    description: "Create-wizard source-tab label for a public git URL",
  },
  "services.createTabImage": {
    message: "既存のイメージ",
    description: "Create-wizard source-tab label for a pre-built Docker image",
  },
  "services.createRepoSearchShort": {
    message: "検索…",
    description:
      "Repository search placeholder where the field is narrow (a phone); the field keeps its full accessible name",
  },
  "services.createRepoCurrent": {
    message: "現在",
    description:
      "Update Source repository list: tag on the repository the service uses now, shown once another one is chosen",
  },
  "services.createRepoSearchPlaceholder": {
    message: "リポジトリを検索…",
    description: "Create-wizard GitHub tab repo-search input placeholder",
  },
  "services.createRepoPrivateBadge": {
    message: "プライベート",
    description: "Badge on a private GitHub repo row in the repo picker",
  },
  "services.createRepoEmpty": {
    message: "リポジトリが見つかりません。",
    description:
      "Create-wizard GitHub tab empty state (no repos in the installation)",
  },
  "services.createRepoNoMatch": {
    message: "検索に一致するリポジトリがありません。",
    description:
      "Create-wizard GitHub tab empty state when the search filter returns nothing",
  },
  "services.createRepoEmptyHint": {
    message:
      "GitHub で bex にリポジトリへのアクセスを許可するか、別のアカウントを接続してください。",
    description:
      "Source picker GitHub tab, under the empty state: what to do when the connected accounts grant no repository. Credentials is the menu beside the search field",
  },
  "services.createRepoLoadError": {
    message: "リポジトリを読み込めませんでした。",
    description:
      "Source picker GitHub tab: the repository list could not be read, shown with a Try again button. Not the same as having no repositories",
  },
  "services.createRepoListLabel": {
    message: "リポジトリ",
    description:
      "Accessible name of the repository list in the source picker's GitHub tab",
  },
  "services.createRepoClearSearch": {
    message: "検索をクリア",
    description:
      "Source picker GitHub tab: button under the no-match message that empties the repository search field",
  },
  "services.sourceNoChangesDeploy": {
    message: "デプロイする変更はありません。",
    description:
      "Update Source dialog footer, beside a disabled Deploy button (the GitHub, Public Git and Build source tabs): the dialog still shows the service's current source and build settings, so there is nothing to deploy",
  },
  "services.sourceNoChangesConnect": {
    message: "接続する変更はありません。",
    description:
      "Update Source dialog footer, beside a disabled Connect button (the Existing Image tab): the dialog still shows the image and registry credential the service already runs, so there is nothing to connect",
  },
  "services.sourceSelectRepo": {
    message: "リポジトリを選択してください。",
    description:
      "Update Source dialog footer: why Deploy is disabled on the GitHub tab before a repository is picked",
  },
  "services.sourceSelectBuildSource": {
    message: "ビルドソースを選択してください。",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Build source tab before one is picked",
  },
  "services.sourceEnterRepoUrl": {
    message: "リポジトリの URL を入力してください。",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Public Git URL tab while the URL field is empty",
  },
  "services.sourceEnterImage": {
    message: "イメージを入力してください。",
    description:
      "Update Source dialog footer: why Connect is disabled on the Existing Image tab while the image field is empty",
  },
  "services.createRepoOpenCredentials": {
    message: "認証情報を開く",
    description:
      "Source picker GitHub tab: button under the empty repository list that opens the Credentials menu beside the search field",
  },
  "services.sourcePending": {
    message: "新しいソース: {source}",
    description:
      "Update Source dialog footer: names what the primary button (Deploy, or Connect on the Existing Image tab) will deploy. {source} is a repository and branch, an image, or a build source's name",
  },
  "services.sourceBranchLocked": {
    message: "リポジトリを選ぶと使えます。",
    description:
      "Update Source dialog: helper under the disabled Branch field before a repository is picked or a valid URL entered",
  },
  "services.sourceNoBuildSources": {
    message: "選択できるビルドソースがありません。",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Build source tab when the workspace has no build sources",
  },
  "services.sourceFixField": {
    message: "続けるには、上の項目を入力してください。",
    description:
      "Update Source dialog footer: why the primary button (Deploy, or Connect on the Existing Image tab) is disabled while a field is malformed (its own message is under it) or a required one is empty",
  },
  "services.createRepoNoMatchHint": {
    message:
      "一覧にありませんか？GitHub で bex にアクセスを許可するか、別のアカウントを接続してください。",
    description:
      "Source picker GitHub tab, under the no-match message: the usual cause is a repository the connected accounts do not grant. Shown with Clear search and Open Credentials buttons",
  },
  "services.sourceBranchLockedUrl": {
    message: "リポジトリの URL を入力すると使えます。",
    description:
      "Update Source dialog, Public Git URL tab: helper under the disabled Branch field before a valid URL is entered",
  },
  "services.createGitConnectPromptTitle": {
    message: "GitHub に接続",
    description:
      "Create-wizard GitHub tab connect-prompt heading (no GitHub connection yet)",
  },
  "services.createGitConnectPromptBody": {
    message:
      "GitHub アカウントを接続すると、プライベートまたは公開リポジトリからデプロイできます。",
    description:
      "Create-wizard GitHub tab connect-prompt body (no GitHub connection yet)",
  },
  "services.createPublicUrlLabel": {
    message: "リポジトリ URL",
    description: "Create-wizard Public Git URL tab input label",
  },
  "services.createPublicUrlPlaceholder": {
    message: "https://github.com/you/your-repo",
    description: "Create-wizard Public Git URL tab input placeholder",
  },
  "services.createPublicUrlError": {
    message:
      "https:// の URL、または GitHub の SSH URL（git@github.com:owner/repo.git）を入力してください。",
    description: "Create-wizard Public Git URL tab validation message",
  },
  "services.createPublicUrlFileError": {
    message: "ファイルのページではなく、リポジトリの URL を使用してください。",
    description:
      "Create-wizard Public Git URL: a GitHub file (blob) page was pasted, which names no repository to build (w4/576)",
  },
  "services.createImageLabel": {
    message: "イメージ URL",
    description:
      "Image URL label: the Existing Image tab input in the create form, Settings' Update Source and a new Build Source, and a Build Source's Settings input (Render's 'Image URL', w1/173, w1/234)",
  },
  "services.createImagePlaceholder": {
    message: "docker.io/library/nginx:latest",
    description: "Create-wizard Existing Image tab input placeholder",
  },
  "services.createImagePortHint": {
    message:
      "bex はイメージが宣言したポート（EXPOSE）を使用します。イメージが宣言していないポートで待ち受ける場合のみ、下でポートを設定してください。",
    description:
      "Create-wizard Existing Image tab hint: set the port below to the one the image listens on (w9/011, w6/m149)",
  },
  "services.imageCheckFullName": {
    message: "イメージの完全な名前を入力してください。",
    description:
      "Under the Image URL field: the value is not an image reference, so it is not checked (Render's 'Please supply the full name of the image.', w1/173)",
  },
  "services.imageCheckGitRepository": {
    message:
      "イメージ URL が無効です。Git リポジトリをデプロイするつもりでしたか？",
    description:
      "Settings > Update Source, under the Image URL field: a refused URL that looks like a GitHub or GitLab repository (Render's Update Image hint, w1/173)",
  },
  "services.imageUrlDescription": {
    message: "外部イメージのイメージ URL です。",
    description:
      "Settings > Update Source, under the Image URL label (Render's Update Image dialog: 'The image URL for your external image.', w1/173)",
  },
  "services.imageCheckHelper": {
    message: "Docker レジストリのイメージをデプロイします",
    description:
      "Helper line under the Image URL field of the create form's Existing Image tab (Render's 'Deploy an image from a Docker registry', w1/m673)",
  },
  "services.imageCheckChecking": {
    message: "イメージを確認しています",
    description:
      "Accessible name of the spinner at the end of the Image URL field while bex reads the image from its registry (w1/m673)",
  },
  "services.imageCheckDoesNotExist": {
    message:
      "公開イメージが見つかりません。非公開イメージを使用している可能性があります。認証情報を追加するか、イメージ URL に誤りがないか確認してください。",
    description:
      "Under the Image URL field: the registry has no public image at this URL and no credential is chosen (Render's does_not_exist, w1/m673)",
  },
  "services.imageCheckDoesNotExistWithCredential": {
    message: "指定されたイメージ URL とレジストリ認証情報が無効です。",
    description:
      "Under the Image URL field: with the chosen credential the registry still has no image at this URL (Render's does_not_exist with a credential, w1/m673)",
  },
  "services.imageCheckInvalidUrl": {
    message: "指定されたイメージ URL は無効です。",
    description:
      "Under the Image URL field: the URL cannot name an image bex may pull (Render's invalid_input_url, w1/m673), also said without a check for a reference over 512 bytes or with a private registry host (w1/173)",
  },
  "services.imageCheckInvalidCredential": {
    message: "指定されたレジストリ認証情報は無効です。",
    description:
      "Under the Image URL field: the registry refused the chosen credential (Render's invalid_registry_credential, w1/m673)",
  },
  "services.imageCheckUnsupportedPlatform": {
    message:
      "指定されたイメージ URL のイメージは無効なプラットフォーム向けです。イメージは linux/amd64 プラットフォーム向けにビルドする必要があります。",
    description:
      "Under the Image URL field: the image is not built for linux/amd64 (Render's unsupported_platform; keep 'linux/amd64' as is, w1/m673)",
  },
  "services.imageCheckTooLarge": {
    message: "この Docker イメージの圧縮サイズが上限を超えています。",
    description:
      "Under the Image URL field: the image's compressed size is over the 10 GB limit (Render's image_too_large, w1/m673)",
  },
  "services.imageCheckError": {
    message: "エラーが発生しました。",
    description:
      "Under the Image URL field: the image check failed in a way none of the specific messages names (Render's 'An error occurred.', w1/m673)",
  },
  "services.imageCheckPublic": {
    message: "認証情報なしでアクセスできる公開イメージです。",
    description:
      "Settings > Update source, under the Image URL field: the image is public and deployable with no credential (w1/m673)",
  },
  "services.imageCheckAuthorized": {
    message: "選択した認証情報でこのイメージへのアクセスを確認できました。",
    description:
      "Settings > Update source, under the Image URL field: the chosen credential can pull the image (w1/m673)",
  },
  "services.createBlockedImageChecking": {
    message: "イメージを確認しています…",
    description:
      "Create-wizard action bar: why Deploy is held while bex checks the image against its registry (w1/m673)",
  },
  "services.createBlockedImage": {
    message:
      "このイメージはデプロイできません。イメージ URL と認証情報を確認してください。",
    description:
      "Create-wizard action bar: why Deploy is held after the image check failed (w1/m673)",
  },
  "services.sourceCheckingImage": {
    message: "イメージを確認しています…",
    description:
      "Settings > Update source footer: why Connect is held while bex checks the image against its registry (w1/m673)",
  },
  "services.createFieldPort": {
    message: "ポート",
    description: "Create wizard: service port field label",
  },
  "services.createFieldPortFromImage": {
    message: "イメージから取得",
    description:
      "Create wizard: port placeholder for an image-port service (a Docker-built or prebuilt-image web or private service), whose ports come from its image (w6/m148, w4/m243, w4/m323)",
  },
  "services.createFieldPortImageHint": {
    message: "空欄ならイメージが宣言したポートが $PORT になります。",
    description:
      "Create wizard: port hint for an image-port private service (Docker-built or prebuilt image), whose primary is also its $PORT — blank takes the image's declared ports (w6/m148, w4/m323, w4/615)",
  },
  "services.createFieldPortImageHintWeb": {
    message:
      "空欄なら、イメージが宣言したポートへトラフィックを送ります。ポートを設定しない限り、$PORT 変数は 10000 のままです。",
    description:
      "Create wizard: port hint for an image-port web service (Docker-built or prebuilt image) — the selected port gets the traffic, while $PORT stays Render's 10000 unless set (w4/m243, w4/615)",
  },
  "services.createFieldPortHint": {
    message:
      "コンテナはポート {port} で待ち受ける必要があります。bex はそこへトラフィックを送り、$PORT として設定します。",
    description: "Create wizard: service port field hint",
  },
  "services.createRegistryCredentialLabel": {
    message: "レジストリ認証情報",
    description: "Create-wizard private-image registry credential label",
  },
  "services.createRegistryCredentialPlaceholder": {
    message: "レジストリ認証情報を選択",
    description: "Create-wizard registry credential picker placeholder",
  },
  "services.createRegistryCredentialNone": {
    message: "認証情報なし — 公開イメージ",
    description: "Create-wizard registry credential picker empty option",
  },
  "services.createRegistryCredentialDescription": {
    message:
      "イメージまたは Dockerfile のベースイメージがプライベートの場合は、保存済みのワークスペース認証情報を選択してください。",
    description: "Create-wizard registry credential picker help text",
  },
  "services.registryCredentialEmpty": {
    message: "利用できる保存済みのレジストリ認証情報がありません。",
    description: "Registry credential selector empty state",
  },
  "services.registryCredentialListError": {
    message: "レジストリ認証情報を読み込めませんでした。",
    description: "Registry credential selector load error",
  },
  "services.registryCredentialManage": {
    message: "レジストリ認証情報を管理",
    description: "Link from a service credential selector to account settings",
  },
  "services.registryCredentialAdd": {
    message: "認証情報を追加",
    description:
      "First item of every Credential dropdown: opens the Add Credential dialog in place (w4/m670)",
  },
  "services.registryCredentialSave": {
    message: "認証情報を保存",
    description: "Service Settings registry credential save action",
  },
  "services.registryCredentialSaved": {
    message: "レジストリ認証情報を更新しました。",
    description: "Toast after attaching or changing a registry credential",
  },
  "services.registryCredentialCleared": {
    message: "レジストリ認証情報を解除しました。",
    description: "Toast after clearing a registry credential",
  },
  "services.registryCredentialError": {
    message: "レジストリ認証情報を更新できませんでした。",
    description: "Toast after a registry credential update fails",
  },
  "services.headerRegistryCredential": {
    message: "レジストリ認証情報:",
    description: "Service detail header label for a bound registry credential",
  },
  "services.createSettingsTitle": {
    message: "設定",
    description: "Create-wizard settings section heading",
  },
  "services.createFieldName": {
    message: "名前",
    description: "Create-wizard name input label",
  },
  "services.createFieldNamePlaceholder": {
    message: "my-service",
    description: "Create-wizard name input placeholder",
  },
  "services.createFieldNameError": {
    message: "改行や制御文字を含まない、100 文字以内の名前を入力してください。",
    description: "Create-wizard name validation message",
  },
  "services.createFieldNameResourceName": {
    message: "リソース名: {name}",
    description:
      "Create-wizard preview of the resource name (slug) bex derives from a free-form service name (w5/m153)",
  },
  "services.createFieldNameTaken": {
    message: "この名前はすでに使用されています",
    description:
      "Create-wizard inline error when the service name is already taken in the current workspace (w4/m19)",
  },
  "services.createFieldNameUseSuggestion": {
    message: "{name} を使用",
    description:
      "Create-wizard button offering the suggested free name in place of a taken one (w4/m19)",
  },
  "services.createFieldNameChecking": {
    message: "利用可否を確認中…",
    description:
      "Create-wizard transient message while the debounced name-availability check is in flight (w4/m19)",
  },
  "services.createFieldBranch": {
    message: "ブランチ",
    description: "Create-wizard branch input label (git sources)",
  },
  "services.createFieldBranchPlaceholder": {
    message: "リポジトリのデフォルトブランチ",
    description:
      "Create-wizard branch input placeholder when the repo's default is not known client-side: a blank branch builds the repository's default branch (w8/m76)",
  },
  "services.createFieldRootDir": {
    message: "ルートディレクトリ",
    description: "Create-wizard root-directory input label",
  },
  "services.createFieldRootDirPlaceholder": {
    message: "例: backend",
    description: "Create-wizard root-directory input placeholder",
  },
  "services.createFieldRootDirHint": {
    message:
      "ビルドを実行するサブディレクトリです。空欄の場合はリポジトリのルートを使用します。",
    description: "Create-wizard root-directory input hint text",
  },
  "services.createFieldRuntime": {
    message: "ランタイム",
    description: "Create-wizard Render-compatible runtime selector label",
  },
  "services.createFieldBuildCommand": {
    message: "ビルドコマンド",
    description: "Create-wizard Render-compatible build command label",
  },
  "services.createFieldStartCommand": {
    message: "開始コマンド",
    description: "Create-wizard Render-compatible start command label",
  },
  "services.createFieldDockerfilePath": {
    message: "Dockerfile のパス",
    description: "Create-wizard Dockerfile-path label for the Docker runtime",
  },
  "services.createFieldDockerfilePathPlaceholder": {
    message: "Dockerfile",
    description: "Create-wizard Dockerfile-path placeholder",
  },
  "services.createFieldDockerfilePathHint": {
    message:
      "ルートディレクトリからの相対パスです。空欄の場合は Dockerfile を使用します。",
    description: "Create-wizard Dockerfile-path help text",
  },
  "services.createFieldDockerCommand": {
    message: "Docker コマンド",
    description: "Create-wizard Docker CMD override label (Render wording)",
  },
  "services.createFieldDockerCommandPlaceholder": {
    message: "Dockerfile の CMD を使用",
    description: "Create-wizard optional Docker Command placeholder",
  },
  "services.imageCommandPlaceholder": {
    message: "イメージのデフォルトコマンドを使用",
    description:
      "Create-wizard and settings placeholder for an Existing Image service's optional Docker Command",
  },
  "services.imageCommandHint": {
    message:
      "イメージのデフォルトコマンド（CMD）を上書きします。空欄の場合はデフォルトを使用します。",
    description: "Existing Image service Settings: Docker Command help text",
  },
  "services.createRuntimeNode": {
    message: "Node",
    description: "Create-wizard Node runtime option",
  },
  "services.createRuntimePython": {
    message: "Python 3",
    description: "Create-wizard Python runtime option",
  },
  "services.createRuntimeGo": {
    message: "Go",
    description: "Create-wizard Go runtime option",
  },
  "services.createRuntimeRuby": {
    message: "Ruby",
    description: "Create-wizard Ruby runtime option",
  },
  "services.createRuntimeRust": {
    message: "Rust",
    description: "Create-wizard Rust runtime option",
  },
  "services.createRuntimeElixir": {
    message: "Elixir",
    description: "Create-wizard Elixir runtime option",
  },
  "services.createRuntimeDocker": {
    message: "Docker",
    description: "Create-wizard Docker runtime option",
  },
  "services.createFieldPlan": {
    message: "コンピュートプラン",
    description: "Create-wizard plan-picker section label",
  },
  "services.createFieldAutoDeploy": {
    message: "プッシュ時に自動デプロイ",
    description: "Create-wizard auto-deploy toggle label",
  },
  "services.createFieldAutoDeployHint": {
    message: "このブランチにプッシュすると自動的に再デプロイします。",
    description: "Create-wizard auto-deploy toggle hint text",
  },
  "services.createCancel": {
    message: "キャンセル",
    description: "Create-wizard cancel button",
  },
  "services.createSubmit": {
    message: "サービスをデプロイ",
    description: "Create-wizard submit button",
  },
  "services.createSuccess": {
    message: "{name} をデプロイしています…",
    description: "Toast shown after createService succeeds",
  },
  "services.createError": {
    message: "{name} を作成できませんでした。もう一度お試しください。",
    description: "Toast shown after createService fails",
  },
  "services.scaleSuccess_other": {
    message: "{count} 個のインスタンスにスケールしています…",
    description:
      "Toast acknowledging that scaleService accepted the desired count; convergence is still asynchronous (plural)",
  },
  "services.scaleError": {
    message: "インスタンス数を更新できませんでした。",
    description: "Toast shown after scaleService fails",
  },
  "services.createTypePickerTitle": {
    message: "サービスタイプ",
    description: "Label above the service type picker in the create wizard",
  },
  "services.createTypeWebDesc": {
    message: "サービスを公開 URL で公開します",
    description:
      "Description shown under the Web Service type card in the create wizard",
  },
  "services.createTypePrivateDesc": {
    message: "プラットフォームのネットワーク内からのみアクセスできます",
    description: "Description shown under the Private Service type card",
  },
  "services.createTypeWorkerDesc": {
    message: "ポートや URL を持たないバックグラウンド処理を実行します",
    description: "Description shown under the Background Worker type card",
  },
  "services.createTypeCronDesc": {
    message: "コマンドを定期的なスケジュールで実行します",
    description: "Description shown under the Cron Job type card",
  },
  "services.createTypeStaticDesc": {
    message: "静的サイトをビルドし、オブジェクトストレージから配信します",
    description: "Description shown under the Static Site type card",
  },
  "services.createFieldSchedule": {
    message: "スケジュール",
    description: "Label for the cron schedule field in the create wizard",
  },
  "services.createFieldSchedulePlaceholder": {
    message: "*/5 * * * *",
    description: "Placeholder for the cron schedule field",
  },
  "services.createFieldScheduleError": {
    message: "有効な 5 フィールドの cron 式を入力してください。例: 0 0 * * *",
    description: "Validation error for an invalid cron expression",
  },
  "services.createFieldCommand": {
    message: "コマンド",
    description: "Label for the command field in the create wizard",
  },
  "services.createFieldCommandPlaceholder": {
    message: "python script.py",
    description: "Placeholder for the command field",
  },
  "services.createFieldCommandHint": {
    message: "定期的に実行するコマンド。",
    description: "Hint text under the command field",
  },
  "services.createFieldPublishPath": {
    message: "公開ディレクトリ",
    description: "Label for the publish directory field in the create wizard",
  },
  "services.createFieldPublishPathPlaceholder": {
    message: "例: dist",
    description: "Placeholder for the publish directory field",
  },
  "services.createFieldPublishPathHint": {
    message:
      "ビルドしたサイトを置くフォルダー。ルートディレクトリからの相対パスです（例: dist、ルートディレクトリ自体なら .）。",
    description: "Hint text under the publish directory field",
  },
  "services.createFieldPublishPathRequired": {
    message:
      "必須です。サイトのルートとして配信するビルド出力ディレクトリを、ルートディレクトリからの相対パスで入力してください（例: dist、build、public、またはルートディレクトリ自体を指す . — ルートディレクトリが空欄の場合はリポジトリのルート）。",
    description:
      "Hint under the publish directory field while it is blank: the field is required, the placeholder is only an example",
  },
  "services.createNoPublicUrlNote": {
    message: "このサービスタイプには公開 URL がありません。",
    description:
      "Note shown for private/worker types that don't produce a public URL",
  },
  "services.createFieldEnvVarsTitle": {
    message: "環境変数",
    description: "Section heading for env vars in the create wizard",
  },
  "services.createFieldEnvVarsAdd": {
    message: "変数を追加",
    description: "Button to add an env var row in the create wizard",
  },
  "services.envRowKey": {
    message: "変数 {n} のキー",
    description:
      "A create-flow variable row's key field (aria-label), named by its row as its Remove button is (w4/544)",
  },
  "services.envRowValue": {
    message: "変数 {n} の値",
    description:
      "A create-flow variable row's value field (aria-label), named by its row (w4/544)",
  },
  "services.envRowGenerate": {
    message: "変数 {n} の値を生成",
    description:
      "A create-flow variable row's Generate button (aria-label), named by its row (w4/544)",
  },
  "services.envRowRemove": {
    message: "変数 {n} を削除",
    description:
      "A create-flow variable row's Remove button (aria-label), named by its row (w4/544)",
  },
  "services.fileRowName": {
    message: "シークレットファイル {n} のファイル名",
    description:
      "A create-flow secret file row's name field (aria-label), named by its row and starting with the dialog's visible \"File name\" label (w4/544)",
  },
  "services.fileRowContent": {
    message: "シークレットファイル {n} の内容",
    description:
      "A create-flow secret file row's contents field (aria-label), named by its row (w4/544)",
  },
  "services.fileRowRemove": {
    message: "シークレットファイル {n} を削除",
    description:
      "A create-flow secret file row's Remove button (aria-label), named by its row (w4/544)",
  },
  "services.createFieldEnvVarsKey": {
    message: "キー",
    description: "Label for the env var key column in the create wizard",
  },
  "services.createFieldEnvVarsValue": {
    message: "値",
    description: "Label for the env var value column in the create wizard",
  },
  "services.createFieldEnvVarsKeyPlaceholder": {
    message: "KEY_NAME",
    description: "Placeholder for the env var key input in the create wizard",
  },
  "services.createFieldEnvVarsValuePlaceholder": {
    message: "値",
    description: "Placeholder for the env var value input in the create wizard",
  },
  "services.createFieldSecretFilesTitle": {
    message: "シークレットファイル",
    description: "Section heading for secret files in the create wizard",
  },
  "services.createFieldSecretFilesAdd": {
    message: "シークレットファイルを追加",
    description: "Button to add a create-time secret file",
  },
  "services.createFieldSecretFilesNamePlaceholder": {
    message: "credentials.json",
    description: "Placeholder for a secret file name",
  },
  "services.createFieldSecretFilesContentPlaceholder": {
    message: "シークレットの内容を貼り付け",
    description: "Placeholder for secret file contents",
  },
  "services.createFieldEnvironmentTitle": {
    message: "プロジェクトと環境",
    description: "Create wizard grouping section title",
  },
  "services.createFieldProject": {
    message: "プロジェクト",
    description: "Accessible label for the create project picker",
  },
  "services.createFieldProjectNone": {
    message: "プロジェクトなし",
    description: "Unassigned option in the project picker",
  },
  "services.createFieldEnvironment": {
    message: "環境",
    description: "Accessible label for the create environment picker",
  },
  "services.createFieldEnvironmentNone": {
    message: "環境なし",
    description: "Unassigned option in the environment picker",
  },
  "services.createFieldEnvironmentHint": {
    message: "環境を選択すると、サービスはその親プロジェクトにも追加されます。",
    description: "Hint for create-time environment assignment",
  },
  "services.navEvents": {
    message: "イベント",
    description: "Service-detail nav item (events tab)",
  },
  "services.navDeploys": {
    message: "デプロイ",
    description:
      "Service-detail nav item (dedicated deploy-history tab, w9/002)",
  },
  "services.navRuns": {
    message: "実行",
    description:
      "Service-detail nav item for a cron job: its run history, Render's Runs page (w2/m360)",
  },
  "services.navDisk": {
    message: "ディスク",
    description:
      "Service-detail nav item (persistent disk page); Render's label is singular",
  },
  "services.diskDescription": {
    message:
      "SSD をアタッチすると、デプロイをまたいでサービスのファイルシステムのデータを保持できます。ディスクの料金は月額 $0.175/GB です。",
    description:
      "Disk tab card description; bex's rate is 30% below Render's $0.25",
  },
  "services.diskEmptyTitle": {
    message: "ディスクはアタッチされていません",
    description: "Disk tab empty state title",
  },
  "services.diskEmptyBody": {
    message:
      "デプロイや再起動をまたいで保持されるのは、ディスクのマウントパス配下のファイルのみです。",
    description: "Disk tab empty state body",
  },
  "services.diskPaidOnly": {
    message:
      "ディスクには有料のコンピュートプランが必要です。ディスクをアタッチするには、このサービスのプランをアップグレードしてください。",
    description: "Shown instead of the add button on a free service",
  },
  "services.diskPendingPaidDeploy": {
    message:
      "このサービスは現在 Free プランで稼働しています。ディスクを追加する前に、保存済みのコンピュートプランをデプロイしてください。",
    description:
      "Disk tab explanation when a Free-running service has a saved paid upgrade awaiting deploy (w35/m825)",
  },
  "services.diskPendingFreeDeploy": {
    message:
      "次回のデプロイで Free プランへダウングレードされる予定です。ディスクには有料のコンピュートプランが必要です。",
    description:
      "Disk tab explanation when a paid-running service has a saved Free downgrade awaiting deploy (w35/m825)",
  },
  "services.diskSingleInstanceOnly": {
    message:
      "永続ディスクを使用するサービスは 1 インスタンスでのみ実行できます。ディスクを追加する前に 1 インスタンスへスケールダウンしてください。",
    description:
      "Disk tab explanation when a service has more than one instance configured (w35/m825)",
  },
  "services.diskAutoscalingUnsupported": {
    message:
      "永続ディスクを使用するサービスではオートスケーリングを利用できません。ディスクを追加する前にオートスケーリングを無効にしてください。",
    description:
      "Disk tab explanation when a service has autoscaling enabled (w35/m825)",
  },
  "services.diskAddAction": {
    message: "ディスクを追加",
    description: "Button that opens and submits the add-disk form",
  },
  "services.createDiskRemove": {
    message: "ディスクを外す",
    description:
      "Create form Advanced: drops the drafted disk (Render's 'Remove disk', w4/m652)",
  },
  "services.createEnvGroupsDescription": {
    message:
      "環境グループは、複数のサービスで共有できる環境変数とシークレットファイルのまとまりです。",
    description:
      "Create form Advanced: Linked Environment Groups' description, Render's copy (w4/731)",
  },
  "services.createEnvGroupPlaceholder": {
    message: "環境グループを選択…",
    description:
      "Create form Advanced: placeholder of a Linked Environment Groups picker with no group chosen (Render's 'Select an environment group…', w4/731)",
  },
  "services.createEnvGroupRowLabel": {
    message: "リンクされた環境グループ {n}",
    description:
      "Create form Advanced: accessible name of the picker holding the nth linked environment group (w4/731)",
  },
  "services.createEnvGroupAddLabel": {
    message: "環境グループをリンク",
    description:
      "Create form Advanced: accessible name of the empty picker that links one more environment group (w4/731)",
  },
  "services.diskLoadErrorTitle": {
    message: "このサービスのディスクを読み込めませんでした",
    description: "Disk tab error state title",
  },
  "services.diskWarningsTitle": {
    message: "以下の点にご注意ください。",
    description: "Heading above the five add-disk warnings (Render's wording)",
  },
  "services.diskWarningZeroDowntime": {
    message:
      "ディスクをアタッチすると、サービスのゼロダウンタイムデプロイは無効になります。",
    description: "Add-disk warning 1",
  },
  "services.diskWarningSingleInstance": {
    message:
      "ディスクがアタッチされたサービスは、複数のインスタンスにスケールできません。",
    description: "Add-disk warning 2",
  },
  "services.diskWarningOnePerService": {
    message: "1 つのサービスにアタッチできるディスクは最大 1 つです。",
    description: "Add-disk warning 3",
  },
  "services.diskWarningMountPathOnly": {
    message: "ディスクのマウントパス配下のファイルのみが永続化されます。",
    description: "Add-disk warning 4",
  },
  "services.diskWarningNoSharing": {
    message: "他のサービスからこのサービスのディスクにはアクセスできません。",
    description: "Add-disk warning 5",
  },
  "services.diskMountPathLabel": {
    message: "マウントパス",
    description: "Add-disk form field label",
  },
  "services.diskMountPathHint": {
    message:
      "ディスクの絶対マウントパスです。このパス配下のファイルのみがデプロイをまたいで永続化されます。ルートディレクトリ（/）は指定できません。",
    description: "Add-disk mount path helper text",
  },
  "services.diskMountPathRequired": {
    message: "マウントパスを入力してください。",
    description: "Client-side validation: empty mount path",
  },
  "services.diskMountPathAbsolute": {
    message: "マウントパスは絶対パス（/ で始まる）である必要があります。",
    description: "Client-side validation: relative mount path",
  },
  "services.diskMountPathTooLong": {
    message: "マウントパスは255文字以内である必要があります。",
    description: "Client-side validation: mount path over bex-api's length cap",
  },
  "services.diskMountPathNotRoot": {
    message:
      "マウントパスにルートディレクトリは指定できず、末尾にスラッシュも付けられません。",
    description: "Client-side validation: root or trailing slash",
  },
  "services.diskMountPathReserved": {
    message:
      "このパスはプラットフォームで予約されています。代わりにそのサブディレクトリをマウントしてください。",
    description: "Client-side validation: reserved mount path",
  },
  "services.diskMountPathInvalidChars": {
    message: "マウントパスにコロン（:）や制御文字は含められません。",
    description:
      "Client-side validation: mount path contains a colon or ASCII control character",
  },
  "services.diskMountPathNotCanonical": {
    message:
      "マウントパスは '//'、'.'、'..' を含まない正規化されたパスである必要があります。",
    description:
      "Client-side validation: mount path contains duplicate slashes or relative dot segments",
  },
  "services.diskSizeLabel": {
    message: "サイズ",
    description: "Add-disk size field label",
  },
  "services.diskSizeHint": {
    message:
      "サイズは後から増やせますが、減らすことはできません。用途に合う最小の値から始めることをおすすめします。",
    description: "Add-disk size helper text (Render's wording)",
  },
  "services.diskSizeRange": {
    message: "{min}〜{max} の整数（GB）を入力してください。",
    description:
      "Create form: the disk size is not a whole number in bex-api's range",
  },
  "services.diskSizeAboveMax": {
    message: "1 TB を超えるサイズについては、{support}ください。",
    description:
      "Disk size above Render's 1 TB cap, on the create form and the Disk page (Render's words); {support} links bex's support contact (w2/m1124)",
  },
  "services.diskSizeChip": {
    message: "{size} GB",
    description: "Size quick-select chip and size display",
  },
  "services.diskAddSuccess": {
    message: "ディスクをアタッチしました。サービスを再デプロイしています。",
    description: "Toast after a disk is attached",
  },
  "services.diskGrowLabel": {
    message: "サイズを増やす（GB）",
    description: "Grow control label on an attached disk",
  },
  "services.diskGrowAction": {
    message: "サイズを増やす",
    description: "Grow button",
  },
  "services.diskGrowHint": {
    message:
      "サイズを増やしてもダウンタイムは発生せず、追加したストレージは数秒以内に利用可能になります。ディスクを小さくすることはできません。",
    description: "Grow helper text in Render's wording",
  },
  "services.diskResizeSuccess": {
    message: "ディスクのサイズを増やしました。",
    description: "Toast after a successful grow",
  },
  "services.diskDeleteAction": {
    message: "ディスクを削除",
    description: "Destructive action on an attached disk",
  },
  "services.diskDeleteTitle": {
    message: "このディスクを削除しますか？",
    description: "Delete confirmation title",
  },
  "services.diskDeleteWarning": {
    message:
      "ディスク上のすべてのデータが失われ、サービスはただちにディスクにアクセスできなくなります。スナップショットも削除されます。この操作は元に戻せません。",
    description: "Delete confirmation body",
  },
  "services.diskDeleteConfirm": {
    message: "ディスクを削除",
    description: "Delete confirmation action",
  },
  "services.diskDeleteSuccess": {
    message: "ディスクを削除しました。",
    description: "Toast after a disk is deleted",
  },
  "services.diskSnapshotsTitle": {
    message: "スナップショット",
    description: "Snapshots card title",
  },
  "services.diskSnapshotsDescription": {
    message:
      "ディスクを以前取得した状態に復元します。bex は各ディスクのスナップショットを 24 時間ごとに 1 回作成し、作成後 7 日間保持します。{dataLoss}",
    description:
      "Snapshots card description; {dataLoss} is rendered bold as diskSnapshotsDataLossWarning (w35/m827)",
  },
  "services.diskSnapshotsDataLossWarning": {
    message:
      "選択したスナップショット以降にディスクへ加えられた変更はすべて失われます。",
    description:
      "Bold post-snapshot data-loss warning inside the Snapshots card description, Render's wording (w35/m827)",
  },
  "services.diskSnapshotsCadenceNotice": {
    message: "ディスクのスナップショットは 24 時間ごとに作成されます。",
    description:
      "Info banner inside the Snapshots card stating the automatic snapshot cadence, Render's wording (w35/m827)",
  },
  "services.diskSnapshotsNotConfiguredTitle": {
    message: "スナップショットが設定されていません",
    description:
      "Snapshots card heading when the deployment has no snapshot object store configured (not a failure).",
  },
  "services.diskSnapshotsNotConfiguredBody": {
    message:
      "この bex 環境にはディスクスナップショット用のオブジェクトストアが設定されていないため、スナップショットは作成されていません。データには影響ありません。有効化するには運用担当者に依頼してください。",
    description:
      "Explains that snapshots are unconfigured rather than broken, and that an operator enables them.",
  },
  "services.diskSnapshotsEmptyTitle": {
    message: "スナップショットはまだありません",
    description: "Snapshots empty state title",
  },
  "services.diskSnapshotsEmptyBody": {
    message: "最初のスナップショットは、次回の夜間実行時に作成されます。",
    description: "Snapshots empty state body",
  },
  "services.diskSnapshotsFailedTitle": {
    message: "前回のスナップショットに失敗しました",
    description: "A disk's most recent nightly snapshot attempt failed",
  },
  "services.diskSnapshotsFailedReadBody": {
    message:
      "このディスクの一部を読み取れなかったため、スナップショットは作成されず、最近の変更はバックアップされていません。既存のスナップショットには影響ありません。再度発生する場合は、{support}ください。",
    description: "Failed snapshot: the volume could not be read",
  },
  "services.diskSnapshotsFailedUploadBody": {
    message:
      "スナップショットをストレージに保存できなかったため、最近の変更はバックアップされていません。既存のスナップショットには影響ありません。次回の夜間実行で再試行します。",
    description: "Failed snapshot: the object store did not accept it",
  },
  "services.diskSnapshotsFailedConfigBody": {
    message:
      "スナップショットのジョブを正しく開始できなかったため、最近の変更はバックアップされていません。既存のスナップショットには影響ありません。{support}ください。",
    description: "Failed snapshot: the job was misconfigured",
  },
  "services.diskSnapshotsFailedOtherBody": {
    message:
      "前回のスナップショットの試行に失敗したため、最近の変更はバックアップされていません。既存のスナップショットには影響ありません。再度発生する場合は、{support}ください。",
    description: "Failed snapshot: an unrecognized stage",
  },
  "services.diskSnapshotsOverdueTitle": {
    message: "最近のスナップショットがありません",
    description: "A disk's nightly snapshot did not arrive when expected",
  },
  "services.diskSnapshotsOverdueBody": {
    message:
      "{dueBy} までに作成されるはずの夜間スナップショットが作成されていないため、このディスクの最近の変更はバックアップされていません。既存のスナップショットには影響ありません。解消しない場合は、{support}ください。",
    description:
      "Explains an overdue nightly snapshot; {dueBy} is a local date/time",
  },
  "services.diskSnapshotsNotRunningTitle": {
    message: "スナップショットが実行されていません",
    description:
      "The platform could not schedule this disk's nightly snapshots",
  },
  "services.diskSnapshotsNotRunningBody": {
    message:
      "bex がこのディスクの夜間スナップショットをスケジュールできなかったため、新しい変更はバックアップされていません。既存のスナップショットには影響ありません。{support}ください。",
    description:
      "Explains that nightly snapshots cannot be scheduled and whom to contact",
  },
  "services.diskSnapshotsUnavailableTitle": {
    message: "スナップショットを利用できません",
    description: "Snapshots error state title",
  },
  "services.diskRestoreDatabaseWarning": {
    message:
      "ディスク上で稼働しているデータベースを復旧するためにディスクを復元しないでください。稼働中のデータベースの下でファイルを復元すると、データベースが破損するおそれがあります。代わりに、そのデータベース自体のバックアップと復元を使用してください。",
    description:
      "Render's database-recovery warning, carried verbatim in meaning",
  },
  "services.diskRestoreAction": {
    message: "復元",
    description: "Restore button on a snapshot row",
  },
  "services.diskRestoreTitle": {
    message: "このスナップショットを復元しますか？",
    description: "Restore confirmation title",
  },
  "services.diskRestoreWarning": {
    message:
      "サービスが停止し、ディスクがこのスナップショットに置き換えられてから、サービスが再起動します。{dataLoss}この操作は元に戻せません。",
    description:
      "Restore confirmation body; {dataLoss} is rendered bold as diskRestoreDataLossClause (w35/m827)",
  },
  "services.diskRestoreDataLossClause": {
    message: "スナップショット以降に書き込まれた内容はすべて失われます。",
    description:
      "Bold post-snapshot data-loss sentence inside the restore confirmation dialog (w35/m827)",
  },
  "services.diskRestoreConfirm": {
    message: "ディスクを復元",
    description: "Restore confirmation action",
  },
  "services.diskUnsupportedType": {
    message:
      "永続ディスクはマウント先として常時稼働するインスタンスが必要なため、Web Service、Private Service、Background Worker で利用できます。",
    description:
      "Empty-state body on the Disk tab for a service type that cannot have a disk.",
  },
  "services.diskSudoPrompt": {
    message: "続行するには {phrase} と入力してください",
    description:
      "Label above the typed-confirmation input for an irreversible disk action.",
  },
  "services.diskConfigTitle": {
    message: "ディスク設定",
    description:
      "Heading of the card holding the disk's mount path and size settings.",
  },
  "services.diskConfigDescription": {
    message: "このディスクのマウントパスとサイズを設定します。",
    description: "Subtitle of the disk configuration card.",
  },
  "services.diskSizeUnit": {
    message: "GB",
    description: "Unit suffix shown beside the disk size input.",
  },
  "services.diskEditAction": {
    message: "編集",
    description: "Button that unlocks the disk size field for editing.",
  },
  "services.diskDeleteCardTitle": {
    message: "ディスクを削除",
    description:
      "Heading of the delete-disk card. Distinct from diskDeleteTitle, which is the confirmation dialog's question.",
  },
  "services.diskDeleteCardDescription": {
    message:
      "ディスクはこのサービスから切り離され、ディスク上のすべてのデータが完全に削除されます。",
    description: "Subtitle of the delete-disk card, stating what is lost.",
  },
  "services.diskRestoreStarted": {
    message: "ディスクを復元しています。完了するまでサービスは停止します。",
    description: "Toast after a restore is requested",
  },
  "services.diskRestorePendingTitle": {
    message: "スナップショット復元を待機中",
    description:
      "Status alert title while a disk snapshot restore is queued or stopping the service",
  },
  "services.diskRestoreRunningTitle": {
    message: "スナップショット復元を実行中",
    description:
      "Status alert title while a disk snapshot restore Job is actively writing the volume",
  },
  "services.diskRestoreActiveBody": {
    message:
      "スナップショットの復元中はサービスが停止します。この復元が完了するまで別の復元は開始できません。",
    description:
      "Status alert body while a disk snapshot restore is pending or running",
  },
  "services.diskRestoreFailedTitle": {
    message: "スナップショット復元に失敗しました",
    description: "Status alert title when a disk snapshot restore failed",
  },
  "services.diskRestoreFailedBody": {
    message:
      "不完全なデータからディスクを保護するため、サービスはレプリカ数 0 で停止しています。下からスナップショット復元を再試行するか、ディスクを削除して復旧してください。",
    description:
      "Status alert body explaining 0-replica hold and recovery actions after a failed disk restore",
  },
  "services.diskRestoreSucceededTitle": {
    message: "スナップショット復元が完了しました",
    description:
      "Status alert title after the latest disk snapshot restore succeeded",
  },
  "services.diskRestoreSucceededBody": {
    message: "直近のスナップショット復元は {completedAt} に完了しました。",
    description:
      "Status alert body with completion timestamp after a disk snapshot restore succeeded",
  },
  "services.diskRestoreSucceededBodyNoTime": {
    message: "直近のスナップショット復元が完了しました。",
    description:
      "Status alert body without timestamp after a disk snapshot restore succeeded",
  },
  "services.navShell": {
    message: "シェル",
    description: "Service-detail nav item (running-instance SSH page)",
  },
  "services.navCompute": {
    message: "コンピュート",
    description:
      "Service sidebar link to the Compute page: the compute plan, manual scaling and autoscaling, as on Render (w6/m483)",
  },
  "services.eventsCount_other": {
    message: "イベント {count} 件",
    description:
      "Accessible label for the number of visible service events (plural)",
  },
  "services.eventsCountAtLeast_other": {
    message: "イベント {count} 件以上",
    description:
      "Accessible label for the event count badge while older events remain unread (plural)",
  },
  "services.eventsEmptyTitle": {
    message: "イベントはまだありません",
    description: "Events tab empty-state title",
  },
  "services.eventsEmpty": {
    message: "デプロイとサービスの変更がここに表示されます。",
    description: "Events tab empty-state description",
  },
  "services.eventsErrorTitle": {
    message: "イベントを表示できません",
    description: "Events tab query-error title",
  },
  "services.eventsErrorDescription": {
    message: "このサービスのイベントを読み込めませんでした。",
    description: "Events tab query-error description",
  },
  "services.eventsRetry": {
    message: "再試行",
    description: "Events tab query-error retry button",
  },
  "services.eventsLoadOlder": {
    message: "古いイベントを読み込む",
    description: "Button that loads the next page or earlier event window",
  },
  "services.eventsLoadingOlder": {
    message: "古いイベントを読み込み中…",
    description: "Busy label while an older service-event page is loading",
  },
  "services.eventsHistoryEnd": {
    message: "このサービスの履歴の最初まで到達しました。",
    description: "Terminal label after all retained service events are loaded",
  },
  "services.eventsFilter": {
    message: "イベントを絞り込む",
    description: "Button opening the service event-type filter",
  },
  "services.eventsFilterSelected": {
    message: "イベントの種類: {count}",
    description: "Event filter button with selected-type count",
  },
  "services.eventsFilterSearch": {
    message: "イベントの種類を検索",
    description: "Search input for service event types",
  },
  "services.eventsFilterShowAll": {
    message: "すべてのイベントを表示",
    description:
      "Events tab: button in the filtered-to-nothing state that shows every event type again",
  },
  "services.eventsShownOf": {
    message: "{total} 件中 {shown} 件を表示",
    description:
      "Events tab: count over the feed while a filter hides some rows; {total} is the loaded count, '20+' while older events remain",
  },
  "services.eventsFilterAll": {
    message: "すべてのイベント",
    description: "Master service event filter option",
  },
  "services.eventsFilterNoMatches": {
    message: "検索に一致するイベントタイプがありません。",
    description: "Empty search result in the event filter",
  },
  "services.eventsFilterEmptyTitle": {
    message: "一致するイベントがありません",
    description: "Title when loaded history has no selected event types",
  },
  "services.eventsFilterEmpty": {
    message: "イベントタイプをさらに選択するか、古い履歴を読み込んでください。",
    description: "Body when loaded history has no selected event types",
  },
  "services.eventsFilterNoneTitle": {
    message: "イベントの種類が選択されていません",
    description:
      "Events tab: title when the filter has every event type deselected",
  },
  "services.eventsFilterNone": {
    message:
      "イベントを表示するには、少なくとも 1 つの種類を選択してください。",
    description:
      "Events tab: body when the filter has every event type deselected",
  },
  "services.eventsFilterGroup.deploy": {
    message: "デプロイ",
    description: "Deploy event filter group",
  },
  "services.eventsFilterGroup.serviceStatus": {
    message: "サービスの状態",
    description: "Service-status event filter group",
  },
  "services.eventsFilterGroup.scaling": {
    message: "スケーリング",
    description: "Scaling event filter group",
  },
  "services.eventsFilterGroup.maintenanceMode": {
    message: "メンテナンスモード",
    description: "Maintenance-mode event filter group",
  },
  "services.eventsFilterGroup.edgeCache": {
    message: "エッジキャッシュ",
    description: "Edge-cache event filter group",
  },
  "services.eventsFilterGroup.configuration": {
    message: "構成",
    description: "bex configuration event filter group",
  },
  "services.eventsFilterGroup.other": {
    message: "その他",
    description:
      "Event filter group holding types the API returned that the dashboard catalog does not know yet",
  },
  "services.eventsActor": {
    message: "{actor} による操作",
    description: "Actor attribution shown on a service event",
  },
  "services.eventsActorYou": {
    message: "あなたによる操作",
    description:
      'Actor attribution shown on a service event when the viewer acted (Render\'s "Suspended by you", w3-routine/246); another member reads services.eventsActor',
  },
  "services.eventsDeployReference": {
    message: "デプロイ {id}",
    description: "Deploy identifier shown on a deploy activity row",
  },
  "services.eventsTriggerRollback": {
    message: "ロールバック",
    description: "Deploy event trigger: rollback",
  },
  "services.eventsTriggerApi": {
    message: "{client} 経由でトリガー",
    description:
      "Deploy event trigger (w1/260): opened with an API key or token by no known person ({client} is the client's User-Agent as sent, or API: keep it literal)",
  },
  "services.eventsTriggerApiBy": {
    message: "{user} が {client} 経由でトリガー",
    description:
      "Deploy event trigger (w1/260): another person's deploy with an API key or token ({user} is their email, {client} stays literal)",
  },
  "services.eventsTriggerApiByYou": {
    message: "あなたが {client} 経由でトリガー",
    description:
      "Deploy event trigger (w1/260): the viewer's own deploy with an API key or token ({client} stays literal)",
  },
  "services.eventsTriggerManual": {
    message: "ダッシュボードから手動でトリガー",
    description: "Cause of a manual Dashboard deployment",
  },
  "services.eventsTriggerManualByYou": {
    message: "あなたがダッシュボードから手動でトリガー",
    description: "Cause of the viewer's manual Dashboard deployment",
  },
  "services.eventsTriggerManualBy": {
    message: "{user} がダッシュボードから手動でトリガー",
    description: "Cause of a manual Dashboard deployment by {user}",
  },
  "services.eventsTriggerEnvUpdated": {
    message: "環境を更新",
    description: "Cause of a deployment from an environment change",
  },
  "services.eventsTriggerEnvUpdatedByYou": {
    message: "あなたが環境を更新",
    description: "Cause of a deployment from the viewer's environment change",
  },
  "services.eventsTriggerEnvUpdatedBy": {
    message: "{user} が環境を更新",
    description: "Cause of a deployment from an environment change by {user}",
  },
  "services.eventsTriggerProperty": {
    message: "{property}を更新",
    description: "The {property} setting that triggered deployment",
  },
  "services.eventsTriggerPropertyByYou": {
    message: "あなたが{property}を更新",
    description: "The {property} the viewer changed",
  },
  "services.eventsTriggerPropertyBy": {
    message: "{user} が{property}を更新",
    description: "The {property} that {user} changed",
  },
  "services.eventsTriggerRollbackTo": {
    message: "{target} にロールバック",
    description: "The rollback destination, where {target} is a deploy ID",
  },
  "services.eventsTriggerRollbackToByYou": {
    message: "あなたが {target} にロールバック",
    description: "The viewer's rollback to deploy {target}",
  },
  "services.eventsTriggerRollbackToBy": {
    message: "{user} が {target} にロールバック",
    description: "The rollback to deploy {target} by {user}",
  },
  "services.eventsTriggerNewCommit": {
    message: "新しいコミットの自動デプロイ",
    description: "Cause of an automatic deployment from a commit",
  },
  "services.eventsTriggerNewBuild": {
    message: "新しいビルドの自動デプロイ",
    description: "Cause of an automatic deployment using a linked build",
  },
  "services.eventsTriggerDeployHook": {
    message: "Deploy Hook 経由でトリガー",
    description: "Cause of a deployment from a Deploy Hook",
  },
  "services.eventsTriggerClearCache": {
    message: "ビルドキャッシュを消去",
    description:
      "Independent notice that the deployment cleared its build cache",
  },
  "services.eventsTriggerDeployedByRender": {
    message: "プラットフォームはダウンタイムなしで定期メンテナンスを行います。",
    description: "Cause of a platform maintenance deployment",
  },
  "services.eventsTypeFirstDeployStarted": {
    message: "初回デプロイを開始",
    description: "Event title when the first deploy starts",
  },
  "services.eventsTypeFirstBuildStarted": {
    message: "初回ビルドを開始",
    description: "Event title when the first build starts",
  },
  "services.eventsTypeFirstBuildBlocked": {
    message: "初回ビルドをブロック",
    description: "Event title when the first build is blocked",
  },
  "services.eventsTypeDeployStarted": {
    message: "デプロイ開始",
    description: "Service activity type: deploy started",
  },
  "services.eventsTypeDeployFinished": {
    message: "デプロイ終了",
    description: "Service activity type: deploy finished",
  },
  "services.eventsTypeZeroDowntimeRedeployStarted": {
    message: "ゼロダウンタイム再デプロイ開始",
    description:
      "Service activity type: a Bex-initiated zero-downtime deploy started for a service",
  },
  "services.eventsTypeZeroDowntimeRedeployEnded": {
    message: "ゼロダウンタイム再デプロイ終了",
    description:
      "Service activity type: a Bex-initiated zero-downtime deploy completed for a service",
  },
  "services.eventsRedeployTrigger.node_replacement": {
    message: "ノードの入れ替え",
    description:
      "zero_downtime_redeploy_started trigger: drain-guard rolled the service off a node being replaced",
  },
  "services.eventsRedeployTrigger.node_consolidation": {
    message: "オートスケーリングによるノード削除",
    description:
      "zero_downtime_redeploy_started trigger: drain-guard rolled the service off a node marked for Cluster Autoscaler scale-down",
  },
  "services.eventsTypePipelineMinutesExhausted": {
    message: "パイプライン時間を使い切りました",
    description:
      "Service activity type: a build refused because the workspace used its pipeline minutes",
  },
  "services.eventsTypeEdgeCacheEnabled": {
    message: "エッジキャッシュを有効化",
    description: "Service activity type: edge caching turned on",
  },
  "services.eventsTypeEdgeCacheDisabled": {
    message: "エッジキャッシュを無効化",
    description: "Service activity type: edge caching turned off",
  },
  "services.eventsTypeEdgeCachePurged": {
    message: "エッジキャッシュをパージ",
    description: "Service activity type: edge cache purged",
  },
  "services.eventsTypeImagePullFailed": {
    message: "イメージの取得に失敗",
    description: "Service activity type: image pull failed",
  },
  "services.eventsTypeArtifactFetchFailed": {
    message: "アーティファクトの取得に失敗",
    description:
      "Service activity type: a build published by a build source could not be fetched",
  },
  "services.eventsTypeArtifactSourceChanged": {
    message: "ビルドソースを変更",
    description:
      "Service activity type: the service's linked build source changed",
  },
  "services.eventsArtifactSourceChanged": {
    message: "ビルドソース {from} → {to}",
    description:
      "Detail line on artifact_source_changed when switching between two build sources",
  },
  "services.eventsArtifactSourceLinked": {
    message: "ビルドソース {to} にリンク",
    description:
      "Detail line on artifact_source_changed when newly linked to a build source",
  },
  "services.eventsArtifactSourceUnlinked": {
    message: "ビルドソース {from} のリンクを解除",
    description:
      "Detail line on artifact_source_changed when detached from a build source",
  },
  "services.eventsBuildReference": {
    message: "ビルド {id}",
    description:
      "Build identifier shown on an artifact_fetch_failed activity row",
  },
  "services.eventsTypeSuspended": {
    message: "一時停止",
    description: "Service activity type: service suspended",
  },
  "services.eventsTypeResumed": {
    message: "再開",
    description: "Service activity type: service resumed",
  },
  "services.eventsTypeRestarted": {
    message: "サーバーを再起動",
    description: "Service activity type: service restarted",
  },
  "services.eventsTypeInstanceFailed": {
    message: "インスタンスの障害",
    description: "Service activity type: running instance became unhealthy",
  },
  "services.eventsTypeDiskUsageHigh": {
    message: "ディスク使用量が高い状態",
    description:
      "Service activity type: a service disk is over 80% full (service_disk_usage_high)",
  },
  "services.eventsTypeDiskUsageRecovered": {
    message: "ディスク使用量が回復",
    description:
      "Service activity type: a service disk dropped back below 80% (service_disk_usage_recovered)",
  },
  "services.eventsDiskUsage": {
    message:
      "ディスク {disk}（{mountPath}）: {usage}% 使用中（しきい値 {threshold}%）",
    description: "Disk usage event detail line",
  },
  "services.eventsTypeHardwareFailure": {
    message: "ハードウェア障害",
    description:
      "Service activity type: an instance was lost with the machine it ran on",
  },
  "services.eventsTypeServiceSuspended": {
    message: "サービスを一時停止",
    description: "Service activity type: suspension converged",
  },
  "services.eventsTypeServiceResumed": {
    message: "サービスを再開",
    description: "Service activity type: resume converged",
  },
  "services.eventsTypeServiceHibernated": {
    message: "サービスがスリープ状態になりました",
    description:
      "Service activity type: free-tier idle auto-hibernation — deliberately worded apart from a user-driven suspension",
  },
  "services.eventsTypeServiceWoken": {
    message: "サービスが起動しました",
    description:
      "Service activity type: a sleeping free-tier service woke on an incoming request",
  },
  "services.eventsTypeServiceRecovered": {
    message: "サービスが復旧しました",
    description: "Service activity type: unhealthy service recovered",
  },
  "services.eventsTypePlanChanged": {
    message: "インスタンスタイプを変更",
    description: "Service activity type: plan changed",
  },
  "services.eventsTypeInstanceCountChanged": {
    message: "インスタンス数を変更",
    description: "Service activity type: manual scale",
  },
  "services.eventsTypeAutoscalingChanged": {
    message: "オートスケーリング設定を変更",
    description: "Service activity type: autoscaling configuration changed",
  },
  "services.eventsTypeAutoscalingStarted": {
    message: "オートスケーリング開始",
    description: "Service activity type: autoscaler began a replica change",
  },
  "services.eventsTypeAutoscalingEnded": {
    message: "オートスケーリング終了",
    description: "Service activity type: autoscaler replica change converged",
  },
  "services.eventsTypeBranchChanged": {
    message: "ブランチを変更",
    description: "Service activity type: tracked Git branch changed",
  },
  "services.eventsTypeCommitIgnored": {
    message: "コミットを無視",
    description: "Service activity type: matching Git push did not deploy",
  },
  "services.eventsTypeJobStarted": {
    message: "ジョブ開始",
    description: "Service activity type: one-off job started",
  },
  "services.eventsTypeJobCanceled": {
    message: "ジョブをキャンセル",
    description: "Service activity type: one-off job canceled",
  },
  "services.eventsTypeJobRunEnded": {
    message: "ジョブ終了",
    description: "Service activity type: one-off job finished",
  },
  "services.eventsTypeBuildStarted": {
    message: "ビルド開始",
    description: "Service activity type: image build started",
  },
  "services.eventsTypeBuildEnded": {
    message: "ビルド終了",
    description: "Service activity type: image build finished",
  },
  "services.eventsTypePreDeployStarted": {
    message: "プレデプロイ開始",
    description: "Service activity type: pre-deploy command started",
  },
  "services.eventsTypePreDeployEnded": {
    message: "プレデプロイ終了",
    description: "Service activity type: pre-deploy command finished",
  },
  "services.eventsTypeInitialDeployHookStarted": {
    message: "初回デプロイフック開始",
    description: "Service activity type: initial deploy hook started",
  },
  "services.eventsTypeInitialDeployHookEnded": {
    message: "初回デプロイフック終了",
    description: "Service activity type: initial deploy hook finished",
  },
  "services.eventsTypeBranchDeleted": {
    message: "ブランチを削除",
    description: "Service activity type: tracked Git branch deleted",
  },
  "services.eventsTypeMaintenanceModeChanged": {
    message: "メンテナンスモード設定を変更",
    description: "Service activity type: maintenance mode setting changed",
  },
  "services.eventsTypeMaintenanceModeUriUpdated": {
    message: "メンテナンスモードの URI を更新",
    description: "Service activity type: maintenance mode URI changed",
  },
  "services.eventsInstanceReference": {
    message: "インスタンス {id}",
    description: "Instance identifier shown on a service event",
  },
  "services.eventsReplicaChange": {
    message: "インスタンス {from} → {to}",
    description:
      "Instance count from/to summary: an autoscaling start/end's replicas or an instance_count_changed event's counts",
  },
  "services.eventsAutoscalingChange": {
    message: "オートスケーリング {from} → {to}",
    description:
      "autoscaling_config_changed detail line; from/to are services.eventsAutoscalingOff or services.eventsAutoscalingRange (w4/568)",
  },
  "services.eventsAutoscalingOff": {
    message: "オフ",
    description: "One side of an autoscaling change: autoscaling off (w4/568)",
  },
  "services.eventsAutoscalingRange": {
    message: "{min}～{max} インスタンス",
    description:
      "One side of an autoscaling change: its minimum–maximum instances (w4/568)",
  },
  "services.eventsAutoscalingRangeCPU": {
    message: "{min}～{max} インスタンス、CPU {cpu}%",
    description:
      "One side of an autoscaling change: its instance range and CPU target (w4/m335)",
  },
  "services.eventsAutoscalingRangeMemory": {
    message: "{min}～{max} インスタンス、メモリ {memory}%",
    description:
      "One side of an autoscaling change: its instance range and memory target (w4/m335)",
  },
  "services.eventsAutoscalingRangeCPUMemory": {
    message: "{min}～{max} インスタンス、CPU {cpu}%、メモリ {memory}%",
    description:
      "One side of an autoscaling change: its instance range and both targets (w4/m335)",
  },
  "services.eventsPlanChange": {
    message: "コンピュートプラン {from} → {to}",
    description:
      "plan_changed detail line, by the compute plans' names (w4/568, w6/m483)",
  },
  "services.eventsBranchChange": {
    message: "ブランチ {from} → {to}",
    description: "Tracked branch from/to summary",
  },
  "services.eventsAutoDeployDisabledReason.setting_change": {
    message: "設定でオフにしました",
    description:
      "auto_deploy_disabled reason: the auto-deploy setting was turned off (w4/m431)",
  },
  "services.eventsAutoDeployDisabledReason.rollback": {
    message:
      "ロールバックによりオフになりました。以降のプッシュで置き換えられません",
    description:
      "auto_deploy_disabled reason: a dashboard rollback turned auto-deploy off (w4/m431)",
  },
  "services.eventsAutoDeployDisabledReason.manual_deploy": {
    message:
      "特定のコミットのデプロイによりオフになりました。以降のプッシュで置き換えられません",
    description:
      "auto_deploy_disabled reason: a deploy of a specific commit from the dashboard or a deploy hook turned auto-deploy off (w4/m431)",
  },
  "services.eventsBranchDeleted": {
    message: "ブランチ {branch} を削除しました — 自動デプロイは無効です",
    description: "Deleted tracked branch summary",
  },
  "services.eventsStatus.succeeded": {
    message: "成功",
    description: "Lifecycle-step outcome badge: succeeded",
  },
  "services.eventsStatus.failed": {
    message: "失敗",
    description: "Lifecycle-step outcome badge: failed",
  },
  "services.eventsStatus.canceled": {
    message: "キャンセル済み",
    description: "Lifecycle-step outcome badge: canceled",
  },
  "services.eventsReason.superseded": {
    message: "より新しいデプロイにこのデプロイが置き換えられました。",
    description:
      "Deploy/build ended reason: a newer deploy superseded this one",
  },
  "services.eventsReason.image_pull_backoff": {
    message: "ランタイムが設定されたイメージを取得できませんでした。",
    description: "Bounded public image-pull failure reason",
  },
  "services.eventsReason.readiness_failed": {
    message: "実行中のインスタンスがヘルスチェックに失敗しました。",
    description:
      "Bounded public readiness failure reason; names the health check, as Settings and REST do (w4/m327)",
  },
  "services.eventsReason.root_directory": {
    message:
      "サービスのルートディレクトリに一致する変更ファイルがありませんでした。",
    description: "Commit ignored because of root-directory scoping",
  },
  "services.eventsReason.build_filter": {
    message:
      "変更されたファイルがサービスのビルドフィルターを通過しませんでした。",
    description: "Commit ignored because of build filters",
  },
  "services.eventsReason.skip_phrase": {
    message:
      "コミットメッセージにより、このデプロイのスキップが要求されました。",
    description: "Commit ignored because of a Render skip phrase",
  },
  "services.eventsReason.non_zero_exit": {
    message: "実行はステータス {exitCode} で終了しました。",
    description:
      "Cron run failure reason: the container exited non-zero (w4/m114)",
  },
  "services.eventsReason.oom_killed": {
    message: "実行中にメモリが不足し、停止されました。",
    description:
      "Cron run failure reason: the container was OOM-killed (w4/m114)",
  },
  "services.eventsReason.instance.non_zero_exit": {
    message:
      "インスタンスのプロセスがステータス {exitCode} で終了したため、再起動しました。",
    description:
      "Instance failed reason for a running service: its process crashed (w8/m158)",
  },
  "services.eventsReason.instance.oom_killed": {
    message:
      "インスタンスのメモリが不足したため（上限 {memory}）、再起動しました。",
    description:
      "Instance failed reason for a running service: killed at its plan's memory limit (w8/m158)",
  },
  "services.eventsReason.instance.readiness_failed_result": {
    message: "実行中のインスタンスがヘルスチェックに失敗しました: {result}。",
    description:
      'Instance failed reason for a running service whose health check failed, naming what the check got back (w6/m634); {result} is Render\'s English message ("HTTP health check failed with status code 503"), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.instance.oom_killed_no_limit": {
    message: "インスタンスのメモリが不足したため、再起動しました。",
    description:
      "Instance failed reason for a running service: killed for memory, limit unknown (w8/m158)",
  },
  "services.eventsReason.build.oom_killed": {
    message: "ビルドのメモリが不足しました（上限 {memory}）。",
    description:
      "Build ended reason: the build ran out of its memory limit, {memory} (w33/m590)",
  },
  "services.eventsReason.build.oom_killed_no_limit": {
    message: "ビルドのメモリが不足しました。",
    description:
      "Build ended reason: the build ran out of memory, limit unknown (w33/m590)",
  },
  "services.eventsReason.instance.evicted": {
    message: "インスタンスが退避され、置き換えられました。",
    description:
      "Instance failed reason for a running service: the kubelet evicted the instance and a replacement started, no reason recorded (w10/m780)",
  },
  "services.eventsReason.instance.evicted_reason": {
    message: "インスタンスが退避され、置き換えられました。{result}",
    description:
      'Instance failed reason for a running service the kubelet evicted, naming why (w10/m780); {result} is Render\'s English evictionReason ("Size of ephemeral filesystem exceeded the limit of 1GB."), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.early_exit": {
    message:
      "インスタンスのプロセスが終了したため、再起動しました。サービスは動き続けることが想定されています。",
    description:
      "Instance failed reason for a running service: its process ended with status 0 (w8/m158)",
  },
  "services.eventsReason.health_check_restart": {
    message: "インスタンスがヘルスチェックに失敗し続けたため、再起動しました。",
    description:
      "Instance failed reason for a running service: the platform restarted an instance that had been serving because its health check kept failing (w5/m816)",
  },
  "services.eventsReason.instance.health_check_restart_result": {
    message:
      "インスタンスがヘルスチェックに失敗し続けたため、再起動しました。最後の結果: {result}。",
    description:
      'Instance failed reason for a running service restarted for its failing health check, naming what the check last got back (w5/m816); {result} is Render\'s English message ("HTTP health check failed with status code 500"), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.instance.health_check_restart_137": {
    message:
      "終了コード 137 (SIGKILL): ヘルスチェックの失敗が続いたことによる再起動の際、インスタンスが正常にシャットダウンしませんでした。",
    description:
      "How an instance restarted for its failing health check answered the restart when it exited with 137 (w5/m816): Render's own reading of exit code 137 on render.com/docs/troubleshooting-deploys",
  },
  "services.eventsReason.instance.health_check_restart_exit": {
    message: "再起動の際、プロセスはステータス {exitCode} で終了しました。",
    description:
      "How an instance restarted for its failing health check answered the restart when it exited with a status other than 0 or 137 (w5/m816)",
  },
  "services.eventsReason.evicted": {
    message: "実行が完了する前に、ノードから退避されました。",
    description: "Cron run failure reason: the run's pod was evicted (w4/m114)",
  },
  "services.eventsReason.timed_out": {
    message: "実行が 12 時間の上限に達したため、停止されました。",
    description:
      "Cron run failure reason: the run exceeded its deadline (w4/m114)",
  },
  "services.eventsReason.retries_exhausted": {
    message: "すべての再試行に失敗しました。",
    description: "Backup failure reason: all retry attempts failed (w37/m1114)",
  },
  "services.eventsReason.job.non_zero_exit": {
    message: "ジョブはステータス {exitCode} で終了しました。",
    description:
      "One-off job failure reason: the container exited non-zero (w38/m1052)",
  },
  "services.eventsReason.job.oom_killed": {
    message: "ジョブのメモリが不足し（上限 {memory}）、停止されました。",
    description:
      "One-off job failure reason: killed at its container memory limit, {memory} (w38/m1052)",
  },
  "services.eventsReason.job.oom_killed_no_limit": {
    message: "ジョブのメモリが不足し、停止されました。",
    description:
      "One-off job failure reason: killed for memory, limit unknown (w38/m1052)",
  },
  "services.eventsReason.job.evicted": {
    message: "ジョブが完了する前に、ノードから退避されました。",
    description:
      "One-off job failure reason: the job's pod was evicted, no reason recorded (w38/m1052)",
  },
  "services.eventsReason.job.evicted_reason": {
    message: "ジョブが完了する前に、ノードから退避されました。{result}",
    description:
      "One-off job failure reason: the job's pod was evicted, naming why (w38/m1052); {result} is Render's English evictionReason (\"Size of ephemeral filesystem exceeded the limit of 1GB.\"), shown verbatim in every language as Render shows it",
  },
  "services.eventsReason.job.timed_out": {
    message: "ジョブが 30 日間の上限に達したため、停止されました。",
    description:
      "One-off job failure reason: the job exceeded Render's 30-day deadline (w38/m1052)",
  },
  "services.eventsTypeCronRunStarted": {
    message: "Cron 実行開始",
    description: "Service activity type: cron run started",
  },
  "services.eventsTypeCronRunFinished": {
    message: "Cron 実行完了",
    description: "Service activity type: cron run finished",
  },
  "services.eventsTypeEnvVarsChanged": {
    message: "環境変数を変更",
    description: "Service activity type: environment variables changed",
  },
  "services.eventsTypeEnvironmentChanged": {
    message: "環境設定を変更",
    description:
      "Service activity type: environment variables and secret files changed",
  },
  "services.eventsTypeServiceMoved": {
    message: "サービスを移動",
    description:
      "Service activity type: the service was reassigned between projects or environments (service_moved) — distinct from the env-var fact above",
  },
  "services.eventsProjectChange": {
    message: "プロジェクト {from} → {to}",
    description:
      "service_moved detail line: previous and new project name (its id once it no longer exists), or the placement-none placeholder (w4/561)",
  },
  "services.eventsEnvironmentChange": {
    message: "環境 {from} → {to}",
    description:
      "service_moved detail line: previous and new environment name (its id once it no longer exists), or the placement-none placeholder (w4/561)",
  },
  "services.eventsPlacementNone": {
    message: "なし",
    description:
      "Placeholder for an absent side of a service_moved event (assigned from / removed to nothing) or of a plan_changed event (no plan before)",
  },
  "services.eventsTypeEnvGroupLinked": {
    message: "環境グループをリンク",
    description: "Service activity type: environment group linked",
  },
  "services.eventsTypeEnvGroupUnlinked": {
    message: "環境グループのリンクを解除",
    description: "Service activity type: environment group unlinked",
  },
  "services.eventsEnvGroupLinkedNamed": {
    message: "環境グループ {name} をリンクしました",
    description:
      "Service activity title for env_group_linked naming the group, by its name at the time (w4/563)",
  },
  "services.eventsEnvGroupUnlinkedNamed": {
    message: "環境グループ {name} のリンクを解除しました",
    description:
      "Service activity title for env_group_unlinked naming the group, by its name at the time (w4/563)",
  },
  "services.eventsCustomDomainAddedNamed": {
    message: "カスタムドメイン {name} を追加しました",
    description:
      "Service activity title for custom_domain_added naming the domain's hostname (w4/m337)",
  },
  "services.eventsCustomDomainRemovedNamed": {
    message: "カスタムドメイン {name} を削除しました",
    description:
      "Service activity title for custom_domain_removed naming the domain's hostname (w4/m337)",
  },
  "services.eventsCustomDomainVerifiedNamed": {
    message: "カスタムドメイン {name} を検証しました",
    description:
      "Service activity title for custom_domain_verified naming the domain's hostname (w4/m337)",
  },
  "services.eventsDisplayNameChange": {
    message: "名前 {from} → {to}",
    description:
      "display_name_changed detail line: the service's name before and after the rename (w4/m337)",
  },
  "services.eventsTypeAutoDeployChanged": {
    message: "自動デプロイを更新",
    description: "Service activity type: auto-deploy setting changed",
  },
  "services.eventsTypeIdleTimeoutChanged": {
    message: "アイドルタイムアウトを更新",
    description: "Service activity type: idle timeout changed",
  },
  "services.eventsTypeDisplayNameChanged": {
    message: "表示名を変更",
    description: "Service activity type: display name changed",
  },
  "services.eventsTypeCustomDomainAdded": {
    message: "カスタムドメインを追加",
    description: "Service activity type: custom domain added",
  },
  "services.eventsTypeCustomDomainRemoved": {
    message: "カスタムドメインを削除",
    description: "Service activity type: custom domain removed",
  },
  "services.eventsTypeCustomDomainVerified": {
    message: "カスタムドメインを検証",
    description: "Service activity type: custom domain verified",
  },
  "services.eventsTypeDiskCreated": {
    message: "ディスクを作成",
    description: "Service activity type: persistent disk created",
  },
  "services.eventsTypeDiskUpdated": {
    message: "ディスクを更新",
    description: "Service activity type: persistent disk updated",
  },
  "services.eventsTypeDiskDeleted": {
    message: "ディスクを削除",
    description: "Service activity type: persistent disk deleted",
  },
  "services.eventsTypeDiskSnapshotRestored": {
    message: "ディスクのスナップショットを復元",
    description:
      "Service activity type: persistent disk restored from a snapshot",
  },
  "services.eventsTypeNotificationsChanged": {
    message: "障害通知を更新",
    description: "Service activity type: failure notification setting changed",
  },
  "services.eventsTypeSubdomainPolicyChanged": {
    message: "プラットフォームのサブドメインを更新",
    description: "Service activity type: platform subdomain policy changed",
  },
  "services.eventsTypeStaticSiteChanged": {
    message: "Static Site の設定を変更",
    description: "Service activity type: static-site configuration changed",
  },
  "services.eventsFilterType.autoDeployEnabled": {
    message: "自動デプロイを有効化",
    description: "Events filter option for the auto deploy enabled event type",
  },
  "services.eventsFilterType.autoDeployDisabled": {
    message: "自動デプロイを無効化",
    description: "Events filter option for the auto deploy disabled event type",
  },
  "services.eventsFilterType.autoDeployChanged": {
    message: "自動デプロイを更新（旧形式）",
    description: "Events filter option for the auto deploy changed event type",
  },
  "services.eventsFilterType.publishPathChanged": {
    message: "公開ディレクトリを変更",
    description: "Events filter option for the publish path changed event type",
  },
  "services.eventsFilterType.routesChanged": {
    message: "リダイレクトとリライトを変更",
    description: "Events filter option for the routes changed event type",
  },
  "services.eventsFilterType.headersChanged": {
    message: "ヘッダーを変更",
    description: "Events filter option for the headers changed event type",
  },
  "services.eventsFilterType.rootDirectoryChanged": {
    message: "ルートディレクトリを変更",
    description:
      "Events filter option for the root directory changed event type",
  },
  "services.eventsFilterType.dockerfilePathChanged": {
    message: "Dockerfile のパスを変更",
    description:
      "Events filter option for the dockerfile path changed event type",
  },
  "services.eventsFilterType.dockerContextChanged": {
    message: "Docker のビルドコンテキストを変更",
    description:
      "Events filter option for the docker context changed event type (w8/m128)",
  },
  "services.eventsFilterType.buildFilterChanged": {
    message: "ビルドフィルターを変更",
    description: "Events filter option for the build filter changed event type",
  },
  "services.eventsFilterType.commandsChanged": {
    message: "コマンドを変更",
    description: "Events filter option for the commands changed event type",
  },
  "services.eventsFilterType.sourceChanged": {
    message: "ソースを変更",
    description: "Events filter option for the source changed event type",
  },
  "services.eventsFilterType.preDeployCommandChanged": {
    message: "プレデプロイコマンドを変更",
    description:
      "Events filter option for the pre deploy command changed event type",
  },
  "services.eventsFilterType.maxShutdownDelayChanged": {
    message: "最大シャットダウン遅延を変更",
    description:
      "Events filter option for the max shutdown delay changed event type",
  },
  "services.eventsFilterType.deployHookRegenerated": {
    message: "Deploy Hook を再生成",
    description:
      "Events filter option for the deploy hook regenerated event type",
  },
  "services.eventsTypeBuildSettingsChanged": {
    message: "ビルドとデプロイの設定を変更",
    description: "Service activity type: build or deploy configuration changed",
  },
  "services.eventsTypePortChanged": {
    message: "ポートを変更",
    description: "Service activity type: the service's listening port changed",
  },
  "services.eventsTypeServiceChanged": {
    message: "サービス設定を変更",
    description: "Fallback service activity type",
  },
  "services.eventsManualDeploy": {
    message: "手動デプロイ",
    description: "Button to trigger a new deploy",
  },
  "services.deployMenuLatestCommit": {
    message: "最新のコミットをデプロイ",
    description:
      "Manual Deploy dropdown item, repo-backed service: rebuild and redeploy from the branch's HEAD",
  },
  "services.deployMenuClearCache": {
    message: "ビルドキャッシュをクリアしてデプロイ",
    description:
      "Manual Deploy dropdown item (Render parity): rebuild without importing prior build-cache layers when registry caching is enabled; still exports a fresh cache for later deploys",
  },
  "services.deployMenuRestart": {
    message: "サービスを再起動",
    description:
      "Manual Deploy dropdown item: restart on the commit or image that is running; never deploys newer commits",
  },
  "services.deployMenuSpecificCommit": {
    message: "特定のコミットをデプロイ",
    description:
      "Manual Deploy dropdown item, repo-backed service (Render parity): deploy a commit by SHA and turn auto-deploy off",
  },
  "services.deployCommitTitle": {
    message: "特定のコミットをデプロイ",
    description: "Title of the dialog that deploys a commit by SHA",
  },
  "services.deployCommitBody": {
    message: "任意のブランチの指定したコミットでサービスをデプロイします。",
    description:
      "Body of the deploy-a-specific-commit dialog. Render's dashboard disables automatic deploys when a specific commit is deployed",
  },
  "services.deployCommitLabel": {
    message: "コミット SHA",
    description:
      "Label of the commit SHA input in the deploy-a-specific-commit dialog",
  },
  "services.deployCommitInvalid": {
    message: "コミット SHA を入力してください（16 進数の 7～40 文字）。",
    description: "Inline error when the entered commit SHA is malformed",
  },
  "services.deployCommitConfirm": {
    message: "コミットをデプロイ",
    description: "Confirm button of the deploy-a-specific-commit dialog",
  },
  "services.deployCommitAutoDeployWarning": {
    message:
      "誤ったデプロイを防ぐため、このサービスの{autoDeploy}は無効になります。",
    description:
      "The dialog's warning while auto-deploy is on (Render's copy); {autoDeploy} is the bolded services.deployCommitAutoDeploy",
  },
  "services.deployCommitAutoDeploy": {
    message: "自動デプロイ",
    description:
      "The setting's name, bolded inside services.deployCommitAutoDeployWarning",
  },
  "services.deployCommitSearchPlaceholder": {
    message: "コミット SHA を入力...",
    description:
      "Placeholder of the deploy-a-specific-commit picker's search field (Render's copy)",
  },
  "services.deployCommitListLabel": {
    message: "コミットを選択",
    description: "Accessible name of the picker's list of commits",
  },
  "services.deployCommitColumnCommit": {
    message: "コミット",
    description: "Column header of the picker's short commit SHA",
  },
  "services.deployCommitColumnMessage": {
    message: "メッセージ",
    description: "Column header of the picker's commit message",
  },
  "services.deployCommitLoadError": {
    message: "最新のコミットを読み込めませんでした。",
    description:
      "The picker could not read the branch's latest commits; a Retry button follows",
  },
  "services.deployCommitEmpty": {
    message: "{branch} にはまだコミットがありません。",
    description:
      "The branch has no commits; {branch} is the branch name, set as code",
  },
  "services.deployCommitLookupError": {
    message: "{ref} を検索できませんでした。",
    description:
      "Looking up a typed SHA or ref failed; {ref} is the typed text, set as code; a Retry button follows",
  },
  "services.deployCommitNoMatch": {
    message: "{ref} に一致するコミットはありません。",
    description:
      "The repository has no commit for the typed SHA or ref; {ref} is set as code",
  },
  "services.deployCommitNotACommit": {
    message:
      "そのリンクはコミットではありません。コミットの URL を貼り付けてください。",
    description: "The pasted link is not a commit URL",
  },
  "services.deployCommitNoRecentMatch": {
    message:
      "{branch} の最近のコミットに「{text}」と一致するものはありません。古いコミットを探すには SHA で検索してください。",
    description:
      "No listed commit matches the typed words; {branch} is set as code, {text} is the typed text",
  },
  "services.deployCommitLookingUp": {
    message: "{ref} を検索中",
    description: "Screen-reader status while a typed SHA or ref is looked up",
  },
  "services.deployCommitMatches_other": {
    message: "一致するコミット {count} 件",
    description:
      "Screen-reader status: how many listed commits match the search (other)",
  },
  "services.deployCommitRetry": {
    message: "再試行",
    description: "Button that reads the commits again after a failure",
  },
  "services.deployCommitResetSearch": {
    message: "検索をリセット",
    description: "Button that clears the picker's search",
  },
  "services.restartServiceSuccess": {
    message: "実行中のリリースで再起動を開始しました。",
    description: "Toast after the header's Restart service is accepted",
  },
  "services.restartServiceError": {
    message: "サービスを再起動できませんでした。",
    description:
      "Toast when the header's Restart service fails and the server gave no reason",
  },
  "services.eventsCancelDeploy": {
    message: "キャンセル",
    description: "Button to cancel an in-progress deploy",
  },
  "services.eventsCancelConfirmTitle": {
    message: "このデプロイをキャンセルしますか？",
    description: "Cancel deploy confirm dialog title",
  },
  "services.eventsCancelConfirmBody": {
    message:
      "進行中のデプロイを停止します。以前のデプロイが成功している場合はそれが引き続き公開され、そうでない場合は何も提供されなくなります。保存した変更は保持され、次回のデプロイで反映されます。",
    description:
      "Cancel deploy confirm dialog body when it is unknown whether an earlier deploy is live, so both outcomes are stated (w4/334)",
  },
  "services.eventsCancelConfirmBodyFirstDeploy": {
    message:
      "進行中のデプロイを停止します。これはサービスの初回デプロイのため、公開中のバージョンがまだありません。キャンセルすると、サービスは何も提供しない状態になります。",
    description:
      "Cancel deploy confirm dialog body — the service's first deploy, nothing is serving yet (w4/103)",
  },
  "services.eventsRollback": {
    message: "ロールバック",
    description: "Button to roll back to a specific deploy",
  },
  "services.eventsRollbackAria": {
    message: "{target} にロールバック",
    description:
      "Accessible name of a deploy row's Rollback control, naming the deploy it restores (w4/m141)",
  },
  "services.eventsCancelDeployAria": {
    message: "デプロイ {target} をキャンセル",
    description:
      "Accessible name of a deploy row's Cancel control, naming the deploy (w4/m141)",
  },
  "services.eventsDebug": {
    message: "デバッグ",
    description:
      "Dropdown trigger on an Instance failed event row opening Logs, Metrics and SSH for that instance (w3/162)",
  },
  "services.eventsDebugAria": {
    message: "インスタンス {instance} をデバッグ",
    description:
      "Accessible name of an Instance failed row's Debug dropdown trigger, naming the instance (w3/162)",
  },
  "services.eventsDebugSsh": {
    message: "SSH",
    description:
      "SSH shell menu item inside an Instance failed event's Debug dropdown (w3/162)",
  },
  "services.eventsConfirmProceed": {
    message: "続行",
    description: "Confirm dialog proceed button",
  },
  "services.eventsConfirmCancel": {
    message: "戻る",
    description: "Confirm dialog cancel button",
  },
  "services.triggerDeploySuccess": {
    message: "デプロイを開始しました。",
    description: "Toast after triggerDeploy succeeds",
  },
  "services.triggerDeployError": {
    message: "デプロイを開始できませんでした。",
    description: "Toast after triggerDeploy fails",
  },
  "services.cancelDeploySuccess": {
    message: "デプロイをキャンセルしました。",
    description: "Toast after cancelDeploy succeeds",
  },
  "services.cancelDeployError": {
    message: "デプロイをキャンセルできませんでした。",
    description: "Toast after cancelDeploy fails",
  },
  "services.rollbackSuccess": {
    message: "ロールバックを開始しました。",
    description: "Toast after rollbackService succeeds",
  },
  "services.rollbackError": {
    message: "ロールバックできませんでした。",
    description: "Toast after rollbackService fails",
  },
  "services.eventsStatusLive": {
    message: "公開中",
    description: "Deploy status: live",
  },
  "services.eventsStatusInProgress": {
    message: "進行中",
    description: "Deploy status: update_in_progress",
  },
  "services.eventsStatusFailed": {
    message: "失敗",
    description: "Deploy status: update_failed",
  },
  "services.eventsStatusCanceled": {
    message: "キャンセル済み",
    description: "Deploy status: canceled",
  },
  "services.eventsPreDeployRunning": {
    message: "プレデプロイコマンドを実行中",
    description: "Deploy row: the pre-deploy step is in progress",
  },
  "services.eventsPreDeploySucceeded": {
    message: "プレデプロイコマンドが成功しました",
    description: "Deploy row: the pre-deploy step passed",
  },
  "services.eventsPreDeployCanceled": {
    message: "プレデプロイコマンドがキャンセルされました",
    description:
      "Deploy row: the deploy ended (superseded or canceled) while its pre-deploy step was still running",
  },
  "services.eventsPreDeployFailed": {
    message: "プレデプロイコマンドが失敗しました",
    description:
      "Deploy row: the pre-deploy step failed (distinct from a health-check failure)",
  },
  "services.eventsRolledBackFrom": {
    message: "{target} からロールバック",
    description: "Deploy row: provenance note when trigger=rollback",
  },
  "services.capLimitTitle": {
    message: "サービス数の上限に達しました",
    description:
      "Alert title when the workspace's service creation cap is hit (w7/m9)",
  },
  "services.capLimitUpgrade": {
    message: "プランをアップグレード",
    description: "Upgrade CTA button inside the cap-limit Alert (w7/m9)",
  },
  "services.freeInstanceHoursExhausted": {
    message:
      "今月の無料インスタンスの利用上限に達しました。続行するには有料のコンピュートプランを選択してください。",
    description:
      "Create page's form-level error, and the plan review's error on a move to Free, when the workspace's Free instance hours for the month are spent (FREE_INSTANCE_HOURS_EXHAUSTED), Render's own sentence (w4/m725)",
  },
  "services.networkingTitle": {
    message: "ネットワーク",
    description: "Settings Networking card title (w7/m32)",
  },
  "services.networkingDescription": {
    message:
      "インバウンド HTTP トラフィックを、指定した送信元 CIDR に制限します。",
    description: "Settings Networking card description (w7/m32)",
  },
  "services.networkingScalePlanOnly": {
    message:
      "Web Service と Static Site のインバウンド IP ルールには、Scale プラン以上が必要です。すでに設定されているルールは引き続き適用され、すべて許可のルールに置き換えることができます。",
    description:
      "Hint replacing the editable IP rules below the Scale plan (w8/m137)",
  },
  "services.networkingClearAll": {
    message: "すべてのトラフィックを許可",
    description:
      "Button replacing every inbound IP rule with the allow-all rule below the Scale plan (w8/m137, w8/m157)",
  },
  "services.networkingHint": {
    message:
      "CIDR ブロック（例: 203.0.113.0/24）を入力して「追加」を押してください。ルールがない場合、すべてのインバウンドトラフィックがブロックされます。ルール 0.0.0.0/0 はすべての送信元 IP を許可します。",
    description: "Hint below the CIDR list in the Networking card (w7/m32)",
  },
  "services.networkingOpen": {
    message: "すべての送信元 IP に開放",
    description:
      "Shown below the Scale plan when the service has only the allow-all rule (Render default, w7/m32, w8/m157)",
  },
  "services.networkingBlocked": {
    message:
      "ルールなし: このサービスへのすべてのインバウンドトラフィックがブロックされています。すべての送信元 IP を許可するには 0.0.0.0/0 を追加してください。",
    description:
      "Warning shown when a service's inbound IP rule list is empty, saved or about to be saved (w8/m157)",
  },
  "services.networkingAdd": {
    message: "許可リストのエントリを追加",
    description: "Button to add a CIDR to the draft list (w7/m32)",
  },
  "services.networkingEntryDescription": {
    message: "説明（任意）",
    description: "Placeholder for a service allowlist entry description",
  },
  "services.networkingCIDR": {
    message: "新しい CIDR ブロック",
    description: "Accessible label for the add-row CIDR input",
  },
  "services.networkingCIDRRule": {
    message: "ルール {number} の CIDR ブロック",
    description: "Accessible label for an existing allowlist CIDR row",
  },
  "services.networkingDescriptionLabel": {
    message: "新しいルールの説明",
    description: "Accessible label for the add-row description input",
  },
  "services.networkingDescriptionRule": {
    message: "ルール {number} の説明",
    description: "Accessible label for an existing allowlist description row",
  },
  "services.networkingInvalid": {
    message: "有効な IPv4 または IPv6 の CIDR ブロックを入力してください。",
    description: "Validation error for an invalid service allowlist CIDR",
  },
  "services.networkingSave": {
    message: "許可リストを保存",
    description: "Button to persist the CIDR list (w7/m32)",
  },
  "services.networkingRemove": {
    message: "{cidr} を削除",
    description:
      "Accessible label on the trash icon next to a CIDR tag (w7/m32)",
  },
  "services.networkingMoveUp": {
    message: "{cidr} を上に移動",
    description: "Accessible label to move an allowlist entry earlier",
  },
  "services.networkingMoveDown": {
    message: "{cidr} を下に移動",
    description: "Accessible label to move an allowlist entry later",
  },
  "services.networkingSaved": {
    message: "IP 許可リストを更新しました",
    description: "Toast on successful setServiceIpAllowList mutation (w7/m32)",
  },
  "services.networkingError": {
    message: "IP 許可リストを更新できませんでした。もう一度お試しください。",
    description: "Toast on failed setServiceIpAllowList mutation (w7/m32)",
  },
  "services.outboundIpsTitle": {
    message: "アウトバウンド IP アドレス",
    description:
      "Title of the Connect menu's Outbound section, Render's Connect → Outbound tab (w4/m711)",
  },
  "services.outboundIpsLead": {
    message:
      "サービスからパブリックインターネットへのネットワークリクエストは、次のいずれかの IP アドレスまたは範囲から送信されます。",
    description:
      "First line of the Connect menu's Outbound section, Render's words (w4/m711)",
  },
  "services.outboundIpsDescription": {
    message:
      "このサービスの共有エグレスアドレスです。テナントプールのノードの現在のパブリック IP であり、オートスケーラーによるノードの追加や削除に伴って変わることがあります。",
    description:
      "Second line of the Connect menu's Outbound section: where bex's shared egress addresses come from (w8/010, w4/m711)",
  },
  "services.outboundIpsCopy": {
    message: "アウトバウンド IP アドレスをコピー",
    description:
      "Accessible label on the copy button for the whole outbound IP list in the Connect menu (w4/m711)",
  },
  "services.outboundIpsCopied": {
    message: "コピーしました",
    description: "Toast after copying the outbound IP addresses (w8/010)",
  },
  "services.outboundIpsCopyError": {
    message: "コピーできませんでした",
    description:
      "Toast when clipboard write fails for the outbound IP addresses (w8/010)",
  },
  "services.environmentPageDescription": {
    message:
      "このサービスが実行時に読み込むすべての値です。値は表示するまで伏せられます。",
    description: "Service Environment page introduction",
  },
  "services.environmentEdit": {
    message: "編集",
    description: "Enter the coherent service environment draft",
  },
  "services.environmentMaskedValue": {
    message: "マスクされたシークレット値",
    description: "Accessible label for an unrevealed secret",
  },
  "services.environmentUnchangedMasked": {
    message: "変更なし（マスク済み）",
    description: "Placeholder for an opaque unchanged draft value",
  },
  "services.environmentDuplicateKey": {
    message: "重複したキー「{key}」は使用できません。",
    description:
      "Draft validation for a variable key or secret file name another row repeats, in Render's words (w4/771); {key} is the repeated name",
  },
  "services.environmentNameRequired": {
    message: "必須",
    description:
      "Draft validation for a blank variable key or secret file name, in Render's words (w4/771)",
  },
  "services.environmentValueRequired": {
    message: "この新しい変数の値を入力してください。",
    description: "Draft validation for a new variable without a value",
  },
  "services.environmentValueNul": {
    message: "値に NUL バイトを含めることはできません",
    description:
      "Draft validation under an environment variable value with a NUL byte, in Render's words (w21/047, w4/m739)",
  },
  "services.environmentValueWhitespace": {
    message: "値を空白文字だけにすることはできません",
    description:
      "Draft validation under an environment variable value of only whitespace, in Render's words (w4/m739)",
  },
  "services.environmentValueTooLarge": {
    message:
      "KEY=value の 1 エントリは最大 131,071 バイトです。これを超えるとプロセスを起動できません。大きなデータにはシークレットファイルを使用してください。",
    description:
      "Draft validation under an environment variable whose KEY=value entry is over the process limit; the server counts UTF-8 bytes, so a Chinese character is 3 (w21/047)",
  },
  "services.environmentPortInvalid": {
    message:
      "PORT は 1 から 65535 までの整数にしてください。プラットフォームが予約している 18012、18013、19099 は使用できません。",
    description:
      "Draft validation under a PORT environment variable the operator would ignore (w21/047)",
  },
  "services.environmentLimit": {
    message:
      "環境変数は、サービスまたはグループごとに最大 500 個、合計 512 KiB までです。",
    description:
      "Draft validation when the environment variables would exceed bex-api's per-service quota",
  },
  "services.environmentStagedDelete": {
    message: "削除されます",
    description: "Badge on a staged environment deletion",
  },
  "services.environmentUndo": {
    message: "元に戻す",
    description: "Undo a staged environment deletion",
  },
  "services.environmentUnsavedTitle": {
    message: "未保存の変更",
    description: "Combined draft save bar heading",
  },
  "services.environmentRestoredTitle": {
    message: "未保存の変更を復元しました",
    description:
      "Heading of the banner shown when an unsaved env draft is recovered in this tab, after a reload or a session-expiry sign-in (w3/m80)",
  },
  "services.environmentRestoredBody": {
    message:
      "未保存だった環境の編集内容を復元しました。内容を確認して、保存または破棄してください。",
    description:
      "Body of the restored-draft banner. Names no cause: an ordinary reload restores the draft as a sign-in does (w4/337)",
  },
  "services.environmentRestoredDiscard": {
    message: "復元した変更を破棄",
    description: "Button that throws away a recovered env draft",
  },
  "services.environmentUnsavedVariables_other": {
    message: "変数 {count} 件を変更",
    description:
      "Draft variable-operation count, composed with the file count at the call site (plural)",
  },
  "services.environmentUnsavedFiles_other": {
    message: "ファイル {count} 件を変更",
    description:
      "Draft file-operation count, composed with the variable count at the call site (plural)",
  },
  "services.environmentSaveOptions": {
    message: "環境の保存オプション",
    description: "Accessible label for the split save menu",
  },
  "services.environmentSaveOnly": {
    message: "保存のみ",
    description: "Persist and project without rolling the service",
  },
  "services.environmentSaveDeploy": {
    message: "保存してデプロイ",
    description: "Persist and roll the current image once",
  },
  "services.environmentSaveRebuild": {
    message: "保存、再ビルド、デプロイ",
    description: "Persist then start one source build and deploy",
  },
  "services.environmentSave": {
    message: "保存",
    description:
      "The one save button of a suspended service's Environment, which saves without deploying (Render's plain Save, w1/m700)",
  },
  "services.environmentSaveBuild": {
    message: "保存して再ビルド",
    description:
      "Build source Environment save choice: persist, then start one build of the build source (Render's Save and rebuild, w1/m700)",
  },
  "services.environmentSaveRebuildApply": {
    message: "保存、再ビルドして次回の実行で適用",
    description:
      "Cron job Environment save choice: persist, rebuild from source, and use the new values from the next run (w1/m700)",
  },
  "services.environmentSaveApply": {
    message: "保存して次回の実行で適用",
    description:
      "Cron job Environment save choice: persist and use the new values from the next run, without a source build (w1/m700)",
  },
  "services.envVarsUpdatedService": {
    message: "このサービスの環境変数を更新しました。",
    description:
      "Toast after an Environment save that changed the variables of a service whose type is unknown, Render's fallback; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedWebService": {
    message: "この Web Service の環境変数を更新しました。",
    description:
      "Toast after an Environment save that changed the variables of a web service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedPrivateService": {
    message: "この Private Service の環境変数を更新しました。",
    description:
      "Toast after an Environment save that changed the variables of a private service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedBackgroundWorker": {
    message: "この Background Worker の環境変数を更新しました。",
    description:
      "Toast after an Environment save that changed the variables of a background worker, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedCronJob": {
    message: "この Cron Job の環境変数を更新しました。",
    description:
      "Toast after an Environment save that changed the variables of a cron job, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedStaticSite": {
    message: "この Static Site の環境変数を更新しました。",
    description:
      "Toast after an Environment save that changed the variables of a static site, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedBuildSource": {
    message: "このビルドソースの環境変数を更新しました。",
    description:
      "Toast after an Environment save that changed the variables of a build source, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedEnvGroup": {
    message: "この環境グループの環境変数を更新しました。",
    description:
      "Toast after an environment group's save that changed its variables, Render's; a second line says what the save started or why it could not (w4/801)",
  },
  "services.secretFilesUpdatedService": {
    message: "このサービスのシークレットファイルを更新しました。",
    description:
      "Toast after an Environment save that changed only the secret files of a service whose type is unknown, Render's fallback; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedWebService": {
    message: "この Web Service のシークレットファイルを更新しました。",
    description:
      "Toast after an Environment save that changed only the secret files of a web service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedPrivateService": {
    message: "この Private Service のシークレットファイルを更新しました。",
    description:
      "Toast after an Environment save that changed only the secret files of a private service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedBackgroundWorker": {
    message: "この Background Worker のシークレットファイルを更新しました。",
    description:
      "Toast after an Environment save that changed only the secret files of a background worker, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedCronJob": {
    message: "この Cron Job のシークレットファイルを更新しました。",
    description:
      "Toast after an Environment save that changed only the secret files of a cron job, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedStaticSite": {
    message: "この Static Site のシークレットファイルを更新しました。",
    description:
      "Toast after an Environment save that changed only the secret files of a static site, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedBuildSource": {
    message: "このビルドソースのシークレットファイルを更新しました。",
    description:
      "Toast after an Environment save that changed only the secret files of a build source, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedEnvGroup": {
    message: "この環境グループのシークレットファイルを更新しました。",
    description:
      "Toast after an environment group's save that changed only its secret files, Render's; a second line says what the save started or why it could not (w4/801)",
  },
  "services.environmentSavedRefreshFailed": {
    message:
      "環境を保存しましたが、このページを更新できませんでした。最新の値とデプロイの状態を確認するには、再読み込みしてください。",
    description:
      "A committed environment patch must not be retried because a follow-up read failed",
  },
  "services.envVarsSaveError": {
    message: "環境変数を保存できませんでした。下書きはそのまま残っています。",
    description: "Variables card save failure",
  },
  "services.secretFilesSaveError": {
    message:
      "シークレットファイルを保存できませんでした。下書きはそのまま残っています。",
    description: "Secret Files card save failure",
  },
  "services.environmentDraftStale": {
    message:
      "下書きを作成してから、この環境グループが変更された可能性があるため、下書きは保存されませんでした。必要な内容をコピーして下書きを破棄し、最新の状態から編集し直してください。",
    description:
      "Refusal when a group draft's base revision is no longer current (ENV_GROUP_REVISION_CONFLICT) or predates revision tracking (w4/m161)",
  },
  "services.environmentDiscardTitle": {
    message: "環境の変更を破棄しますか？",
    description: "Dirty navigation guard title",
  },
  "services.environmentDiscardBody": {
    message: "これらの変更は保存されておらず、このページを離れると失われます。",
    description: "Dirty navigation guard explanation",
  },
  "services.environmentKeepEditing": {
    message: "編集を続ける",
    description: "Cancel dirty navigation",
  },
  "services.environmentDiscard": {
    message: "破棄して移動",
    description: "Confirm dirty navigation",
  },
  "services.envReveal": {
    message: "表示",
    description: "Reveal one masked environment value",
  },
  "services.envRevealOne": {
    message: "{name} を表示",
    description:
      'aria-label of the per-row Reveal button for one env var or secret file; starts with the visible text "Reveal" (w4/499)',
  },
  "services.envHideOne": {
    message: "{name} を非表示",
    description:
      'aria-label of the per-row Hide button for one env var or secret file; starts with the visible text "Hide" (w4/499)',
  },
  "services.envHide": {
    message: "非表示",
    description: "Mask one revealed environment value",
  },
  "services.envCopy": {
    message: "環境変数をコピー",
    description: "Copy the complete dotenv export",
  },
  "services.envDownload": {
    message: ".env をダウンロード",
    description: "Download the complete dotenv export",
  },
  "services.envCreateEnvGroup": {
    message: "環境グループを作成",
    description:
      "Export menu item: open New Environment Group filled with this service's variables, as Render's does (w4/m739)",
  },
  "services.envCopySuccess": {
    message: "環境をコピーしました",
    description: "Toast after the complete dotenv export is copied",
  },
  "services.envCopyOne": {
    message: "{name} をコピー",
    description:
      "aria-label of the per-row copy button for one env var or secret file — distinct from the bulk envCopy dotenv export",
  },
  "services.envCopyOneSuccess": {
    message: "{name} をコピーしました",
    description:
      "Toast after one env var value or secret file's contents is copied — distinct from the bulk envCopySuccess",
  },
  "services.envCopyOneError": {
    message: "クリップボードにコピーできませんでした",
    description: "Toast when the clipboard refuses one copied value",
  },
  "services.envGenerateOne": {
    message: "{name} を生成",
    description: "aria-label of one row's Generate button",
  },
  "services.envAddVariable": {
    message: "変数を追加",
    description: "Add one blank draft variable",
  },
  "services.envAddGenerated": {
    message: "生成されたシークレット",
    description: "Add one previewable generated secret",
  },
  "services.envImport": {
    message: ".env からインポート",
    description: "Open the dotenv import dialog",
  },
  "services.envAddDatastoreUrl": {
    message: "データストア URL",
    description:
      "Add variable menu item that opens Render's datastore picker, which adds a Postgres or Key Value URL as a variable (Render's \"Datastore URL\", w4/m1190)",
  },
  "services.envDatastoreBack": {
    message: "戻る",
    description:
      "Accessible name of the datastore picker's back button, which returns to the Add variable menu (w4/m1190)",
  },
  "services.envDatastoreSelect": {
    message: "データストアを選択",
    description:
      "Heading of the Add variable › Datastore URL picker (Render's words, w4/m1190)",
  },
  "services.envDatastoreSearchLabel": {
    message: "データストアの検索",
    description:
      "Accessible name of the datastore picker's search field (Render's label, w4/m1190)",
  },
  "services.envDatastoreSearchPlaceholder": {
    message: "検索",
    description:
      "Placeholder of the datastore picker's search field (w4/m1190)",
  },
  "services.envDatastoreSearching": {
    message: "データストアを検索中...",
    description:
      "Datastore picker while the workspace's Postgres and Key Value lists load (Render's words, w4/m1190)",
  },
  "services.envDatastoreSameDataCenter": {
    message: "同じデータセンター（内部 URL）",
    description:
      "Datastore picker group: datastores in the service's data center, which add their Internal URL. Render's \"Same region (internal URL)\", naming the data center as bex's dashboard does where Render's names a region (ADR128, w4/m1190)",
  },
  "services.envDatastoreOtherDataCenter": {
    message: "別のデータセンター（外部 URL）",
    description:
      'Datastore picker group: datastores in another data center, which add their External URL. Render\'s "Cross-region (external URL)" (ADR128, w4/m1190)',
  },
  "services.envDatastoreNoResults": {
    message: "「{query}」に一致する結果はありません",
    description:
      "Datastore picker empty state heading when a search matches nothing; {query} is the search text (Render's words, w4/m1190)",
  },
  "services.envDatastoreMightBe": {
    message: "データストアは次の状態かもしれません:",
    description:
      "Datastore picker empty state: lead-in to the reasons a datastore is not listed (Render's words, w4/m1190)",
  },
  "services.envDatastoreSuspended": {
    message: "一時停止中",
    description:
      "Datastore picker empty state reason: the datastore is suspended (w4/m1190)",
  },
  "services.envDatastoreRestricted": {
    message: "{isolated}または{protected}環境にある",
    description:
      "Datastore picker empty state reason (Render's words, w4/m1190); {isolated} is envDatastoreIsolated and {protected} envDatastoreProtected, each linked to the projects and environments docs",
  },
  "services.envDatastoreIsolated": {
    message: "分離された",
    description:
      "Linked word in envDatastoreRestricted: an environment that blocks cross-environment traffic (w4/m1190)",
  },
  "services.envDatastoreProtected": {
    message: "保護された",
    description:
      "Linked word in envDatastoreRestricted: a protected environment, whose datastores only an Admin may read (w4/m1190)",
  },
  "services.envDatastoreUngrouped": {
    message: "グループ化されていないサービス",
    description:
      "Datastore picker row: the datastore is in no project or environment (Render's words, w4/m1190)",
  },
  "services.envDatastoreUrlError": {
    message:
      "このデータストアの URL を読み取れなかったため、変数を値なしで追加しました。",
    description:
      "Toast when reading a chosen datastore's connection URL failed: its variable is added without a value, as Render's editor adds it (w4/m1190)",
  },
  "services.envExternalUrlWarning": {
    message:
      "この変数は外部 URL を参照しています。外部 URL は {link}からのみ使用してください。",
    description:
      "Warning under an Environment Variables row whose value holds a bex Postgres or Key Value External URL in the service's own region, Render's sentence with bex for Render (w1/m699); {link} is envExternalUrlOutside, linked to the datastore docs' external connections section",
  },
  "services.envExternalUrlOutside": {
    message: "bex の外部にあるサービス",
    description:
      "The linked words in envExternalUrlWarning (Render links these two words); in other languages, whatever phrase reads naturally as the link",
  },
  "services.envUseInternalUrl": {
    message: "内部 URL を使用",
    description:
      "Button beside the External URL warning: opens Review fix, which offers the datastore's Internal URL (w1/m699)",
  },
  "services.envReviewFixTitle": {
    message: "修正を確認",
    description:
      "Title of the dialog showing a variable's current value over the Internal URL that would replace it (w1/m699)",
  },
  "services.envReviewFixUpdate": {
    message: "更新",
    description:
      "Review fix dialog's confirm button: puts the Internal URL in the draft; the editor's Save writes it",
  },
  "services.oidcRecommendationTitle": {
    message: "より安全な認証のために OIDC を使用してください",
    description:
      "Title of the Managed OIDC recommendation under an Environment card holding long-lived OpenAI, Anthropic, AWS or Google Cloud credentials, Render's words (w1/m701)",
  },
  "services.oidcRecommendationBodyApiKeys": {
    message:
      "有効期間の長い {providers} の API キーを使用しています。セキュリティを高めるため、bex が管理する OIDC に切り替えて、自動的にローテーションされる短期間の認証情報を使用することをおすすめします。",
    description:
      "The recommendation's text when every provider found is OpenAI or Anthropic (Render says \"API keys\" then); {providers} is the providers' names joined in the viewer's language, e.g. \"OpenAI and Anthropic\"; Render's sentence with bex for Render (w1/m701)",
  },
  "services.oidcRecommendationBodyKeys": {
    message:
      "有効期間の長い {providers} のキーを使用しています。セキュリティを高めるため、bex が管理する OIDC に切り替えて、自動的にローテーションされる短期間の認証情報を使用することをおすすめします。",
    description:
      "The recommendation's text when an AWS or Google Cloud credential is among those found (Render says \"keys\" then); {providers} is the providers' names joined in the viewer's language, e.g. \"AWS, Google Cloud, and OpenAI\"; Render's sentence with bex for Render (w1/m701)",
  },
  "services.oidcRecommendationSetUp": {
    message: "OIDC を設定",
    description:
      "The recommendation's link to bex's Managed OIDC setup page when one provider is found (w1/m701)",
  },
  "services.oidcRecommendationSetUpProvider": {
    message: "{provider} を設定",
    description:
      "One link per provider to its section of bex's Managed OIDC setup page when several are found; {provider} is the provider's name, e.g. AWS (w1/m701)",
  },
  "services.oidcRecommendationDismiss": {
    message: "閉じる",
    description:
      "Accessible name of the button that dismisses the OIDC recommendation for the providers it names, in this browser (w1/m701)",
  },
  "services.envImportTitle": {
    message: ".env から追加",
    description: "Dotenv import dialog title, Render's (w4/771)",
  },
  "services.envImportDescription": {
    message:
      ".env の内容を貼り付けると、複数の環境変数を一度に追加できます。正しい構文は{docs}をご覧ください。",
    description:
      "Dotenv import dialog explanation, Render's sentence (w4/771); {docs} is the envImportDocsLink link to the environment variables docs",
  },
  "services.envImportDocsLink": {
    message: "ドキュメント",
    description:
      "Dotenv import dialog: the link text of envImportDescription's {docs}, opening the environment variables docs (w4/771)",
  },
  "services.envImportTextLabel": {
    message: "dotenv の内容",
    description: "Accessible label for the dotenv import textarea",
  },
  "services.envImportPlaceholder": {
    message: "KEY_1=VALUE_1\nKEY_2=VALUE_2\nKEY_3=VALUE_3",
    description: "Dotenv import textarea placeholder, Render's (w4/771)",
  },
  "services.envImportChooseFile": {
    message: "ファイルを選択",
    description: "Dotenv file picker button",
  },
  "services.envImportAdd": {
    message: "変数を追加",
    description: "Stage parsed dotenv variables",
  },
  "services.envImportReading": {
    message: "ファイルを読み込み中…",
    description:
      "Status while a chosen dotenv file is being read; Add waits for it",
  },
  "services.envImportFileError": {
    message: "1 MiB 以下の読み取り可能なテキストファイルを選択してください。",
    description: "Dotenv file read or size error",
  },
  "services.envImportInvalid": {
    message: "無効な .env ファイルです",
    description:
      "Dotenv import error: no line of the text is an assignment, in Render's words (w4/m739)",
  },
  "services.secretFileUpload": {
    message: "ファイルをアップロード",
    description: "Stage multiple local text files",
  },
  "services.secretFileUnreadContent": {
    message:
      "このファイルは 10 MiB を超えているため、内容は読み込まれていません。削除するか、ここで内容を置き換えてください。",
    description:
      "Secret-file contents dialog: an uploaded file over the 10 MiB read guard was added unread (w4/804)",
  },
  "services.secretFileContentRequired": {
    message: "この新しいファイルの内容を入力してください。",
    description: "Draft validation for missing new-file content",
  },
  "services.secretFileLimit": {
    message:
      "シークレットファイルはサービスまたはグループごとに 500 個まで、合計サイズは 1 MiB までです。",
    description:
      "Draft validation when the secret files would exceed bex-api's per-service quota: 500 files, 1 MiB of contents (names not counted), Render's 1 MB (w4/m363)",
  },
  "services.secretFileViewContent": {
    message: "内容を表示",
    description: "Reveal or inspect secret-file contents in a dialog",
  },
  "services.secretFileViewContentOne": {
    message: "{name} の内容を表示",
    description:
      "Accessible name for View contents once the file has a name (m101/t013)",
  },
  "services.secretFileViewSecretFile": {
    message: "シークレットファイルを表示",
    description:
      "Read-only linked environment group row button to open a secret file's contents (Render's View secret file)",
  },
  "services.secretFileViewSecretFileOne": {
    message: "シークレットファイル {name} を表示",
    description:
      "Accessible name for View secret file naming the file (starts with the visible label)",
  },
  "services.secretFileEditContent": {
    message: "内容を編集",
    description: "Edit staged secret-file contents in a dialog",
  },
  "services.secretFileEditContentOne": {
    message: "{name} の内容を編集",
    description:
      "Accessible name for Edit contents once the file has a name (m101/t013)",
  },
  "services.secretFileContentDialogTitle": {
    message: "{name} の内容",
    description: "Secret-file content dialog title",
  },
  "services.secretFileContentDialogDescription": {
    message:
      "このファイルは、次回のデプロイ後に /etc/secrets へ読み取り専用でマウントされます。",
    description: "Secret-file content dialog explanation",
  },
  "services.secretFileContentDialogDescriptionDocker": {
    message:
      "このファイルは、次回のデプロイ後に /etc/secrets へ読み取り専用でマウントされます。Docker ビルドでも、ビルドコンテキストのルートにこのファイルが含まれます。イメージに含めないようにするには、.dockerignore に記載してください。",
    description:
      "Secret-file content dialog explanation for a Docker-runtime service: the build context also receives the file, as on Render (w8/253)",
  },
  "services.secretFileLoadingContent": {
    message: "内容を読み込み中…",
    description: "Secret-file content reveal progress",
  },
  "services.secretFileContentDone": {
    message: "完了",
    description: "Close and stage secret-file content edits",
  },
  "services.secretFileUntitled": {
    message: "名前のないファイル",
    description: "Fallback title for a new unnamed secret file",
  },
  "services.secretFileDelete": {
    message: "シークレットファイルを削除",
    description: "Accessible label for a staged secret-file deletion",
  },
  "services.secretFileDeleteOne": {
    message: "シークレットファイル {name} を削除",
    description:
      "Accessible name for Delete secret file once the file has a name (m101/t013)",
  },
  "services.envGroupsLinkedTitle": {
    message: "リンクされた環境グループ",
    description: "Service-side environment group card title",
  },
  "services.envGroupsLinkedCount": {
    message: "リンク済み（{count}）",
    description: "Count of groups linked to this service",
  },
  "services.envGroupsAvailableCount": {
    message: "リンク可能（{count}）",
    description: "Count of groups available to link",
  },
  "services.envGroupsNoneLinked": {
    message: "このサービスにリンクされている環境グループはありません。",
    description: "Service group empty linked state",
  },
  "services.envGroupsAvailableTitle": {
    message: "リンク可能",
    description:
      "Available-groups heading while the service's environment is still resolving (no count yet)",
  },
  "services.envGroupsScopeLoading": {
    message: "このサービスの環境を共有しているグループを確認中…",
    description:
      "Available groups wait for the service's environment scope (w4/217)",
  },
  "services.envGroupsOrderReading": {
    message: "優先されるリンク済みグループを確認中…",
    description:
      "Link order is being re-read after a link change; no winner is claimed until it lands (w4/322)",
  },
  "services.envGroupsOrderFailed": {
    message:
      "リンクしましたが、どのグループが優先されるかを確認できませんでした。順序を再読み込みして確認してください。",
    description:
      "The post-write Server read failed; the write stands, precedence stays unclaimed until a retry succeeds (w4/322)",
  },
  "services.envGroupsScopeError": {
    message: "このサービスにリンクできるグループを確認できませんでした。",
    description:
      "Scope index failed; nothing is offered until a retry succeeds (w4/217)",
  },
  "services.envGroupsScopeEnvironmentMissing": {
    message:
      "このサービスの環境が読み込まれた環境リストにないため、リンクできるグループを表示できません。もう一度試して更新してください。",
    description:
      "The service reports an Environment the authorized scope index lacks even after a refresh; never falls back to Workspace (w4/220)",
  },
  "services.envGroupsNoneInScope": {
    message:
      "このサービスの環境を共有している、未リンクのグループはありません。ここで作成するか、グループをこの環境に移動してください。",
    description:
      "Unlinked groups exist, but none in this service's environment scope (w4/217)",
  },
  "services.envGroupsNoneAvailable": {
    message: "ワークスペースのすべての環境グループがすでにリンクされています。",
    description: "Service group empty available state",
  },
  "services.envGroupsNoneAvailableCreate": {
    message:
      "ワークスペースの環境グループはまだありません。このサービスの変数とシークレットファイルから作成できます。",
    description: "Service group create-first empty state",
  },
  "services.envEditingTitle": {
    message: "環境変数を編集中",
    description:
      "Variables card footer title while the draft is open and holds no change yet (says Unsaved changes once it does)",
  },
  "services.secretFilesEditingTitle": {
    message: "シークレットファイルを編集中",
    description:
      "Secret Files card footer title while the draft is open and holds no change yet (says Unsaved changes once it does)",
  },
  "services.environmentNoChanges": {
    message: "まだ変更はありません。",
    description:
      "Edit bar line while the open environment draft holds no change: what to do next",
  },
  "services.envAddOptions": {
    message: "変数を追加するその他の方法",
    description:
      "Accessible name of the chevron beside Add variable that opens the other ways to add (generated secret, .env import)",
  },
  "services.secretFilesReloadWithVariables": {
    message: "上で再試行すると、変数とあわせて再読み込みされます。",
    description:
      "Secret Files card line when both lists failed to load: the variables card's Try again reloads the files too, so this card has no button of its own",
  },
  "services.createSubmitWeb": {
    message: "Web Service をデプロイ",
    description:
      "Create-wizard submit button for a web service (Render's 'Deploy web service')",
  },
  "services.createSubmitPrivate": {
    message: "Private Service をデプロイ",
    description: "Create-wizard submit button for a private service",
  },
  "services.createSubmitWorker": {
    message: "Background Worker をデプロイ",
    description: "Create-wizard submit button for a background worker",
  },
  "services.createSubmitCron": {
    message: "Cron Job をデプロイ",
    description:
      "Create-wizard submit button for a cron job (Render's 'Deploy cron job')",
  },
  "services.createSubmitStatic": {
    message: "Static Site をデプロイ",
    description: "Create-wizard submit button for a static site",
  },
  "services.createSourceEdit": {
    message: "編集",
    description:
      "Button on the chosen repository's summary row that reopens the source picker",
  },
  "services.createSourceEditLabel": {
    message: "ソースを変更",
    description:
      "Accessible name of the Edit button on the chosen repository's summary row ({repo} = owner/name)",
  },
  "services.createBlockedSource": {
    message: "続行するにはソースを選択してください。",
    description:
      "Create-wizard action bar: why Deploy is held while no source is chosen",
  },
  "services.createFieldNameDescription": {
    message: "このサービスの一意な名前。",
    description: "Create-wizard Name row description",
  },
  "services.createFieldRuntimeDescription": {
    message: "このサービスのランタイム環境を選択します。",
    description: "Create-wizard Language/runtime row description",
  },
  "services.createFieldBranchDescription": {
    message: "ビルドしてデプロイする Git ブランチ。",
    description: "Create-wizard Branch row description",
  },
  "services.createFieldBuildCommandDescription": {
    message: "各デプロイの前に、このコマンドでアプリをビルドします。",
    description:
      "Create-wizard Build Command row description (native runtimes)",
  },
  "services.createFieldStartCommandDescription": {
    message: "各デプロイで、このコマンドによりアプリを起動します。",
    description: "Create-wizard Start Command row description",
  },
  "services.createFieldDockerCommandDescription": {
    message:
      "任意：Dockerfile の CMD および ENTRYPOINT 命令を別のコマンドで上書きしてサービスを起動します。",
    description: "Create-wizard Docker Command row description (Advanced)",
  },
  "services.createFieldPlanDescription": {
    message: "サービスを実行するインスタンス。いつでも変更できます。",
    description: "Create-wizard compute plan row description",
  },
  "services.createEnvVarsDescription": {
    message:
      "環境ごとの設定やシークレット（API キーなど）を設定し、コードから読み取ります。",
    description: "Create-wizard Environment Variables card description",
  },
  "services.createBlockedPublishPath": {
    message: "続行するには公開ディレクトリを入力してください。",
    description:
      "Create-wizard action bar: Deploy is held until a static site has a publish directory",
  },
  "services.createBlockedSchedule": {
    message: "続行するには有効なスケジュールを入力してください。",
    description:
      "Create-wizard action bar: Deploy is held until a cron job has a valid schedule",
  },
  "services.createBlockedCommands": {
    message: "続行するにはビルドコマンドと起動コマンドを入力してください。",
    description:
      "Create-wizard action bar: Deploy is held until the native runtime's build and start commands are filled",
  },
  "services.createBlockedPort": {
    message: "続行するには有効なポートを入力してください。",
    description:
      "Create-wizard action bar: Deploy is held while the port is out of range",
  },
  "services.createBlockedDisk": {
    message:
      "続行するには有効なディスクのマウントパスとサイズを入力してください。",
    description:
      "Create-wizard action bar: Deploy is held while a drafted disk has no valid mount path or size (w4/m652)",
  },
  "services.createBuildSourceAutoDeployHint": {
    message:
      "リンクされたビルドソースの新しいビルドが成功するたびに、このサービスを自動的にデプロイします。",
    description:
      "Create service wizard: Auto-Deploy toggle description when creating from a Build Source",
  },
  "services.buildSourceKindGit": {
    message: "Git リポジトリ",
    description: "Badge or label for a git-backed Build Source",
  },
  "services.buildSourceKindImage": {
    message: "コンテナイメージ",
    description: "Badge or label for an image-backed Build Source",
  },
  "services.sourceBuildSourceIdLabel": {
    message: "ビルドソース ID",
    description: "Accessible field name for copying a Build Source ID",
  },
  "services.sourceBuildSourceIdCopied": {
    message: "ビルドソース ID をコピーしました",
    description: "Toast shown after copying a Build Source ID",
  },
  "services.sourceBuildSourceIdCopyFailed": {
    message: "ビルドソース ID をコピーできませんでした",
    description: "Toast shown when copying a Build Source ID fails",
  },
  "services.deployMenuLatestReference": {
    message: "最新の参照をデプロイ",
    description:
      'Manual Deploy dropdown item, image-backed service (Render\'s "Deploy latest reference"): re-pull the saved image tag',
  },
  "services.deployMenuManageBuilds": {
    message: "ビルドを管理",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: a link to its Build Source's builds",
  },
  "services.deployMenuMinutesUsedUp": {
    message: "ワークスペースのパイプライン分を使い切りました。",
    description:
      "Tooltip on a Manual Deploy item disabled because the workspace's pipeline minutes are spent, for a Build-Source-linked service (Render's text)",
  },
  "services.deployCancelTitle": {
    message: "進行中のデプロイをキャンセルしますか?",
    description:
      "Title of the dialog Manual Deploy opens under the Override policy while a deploy is in progress",
  },
  "services.deployCancelBody": {
    message:
      "別の{deploy}が進行中です。新しいデプロイを開始すると、進行中のデプロイはキャンセルされます。",
    description:
      "Body of that dialog; {deploy} is a link to the in-progress deploy named by services.deployCancelDeployLink",
  },
  "services.deployCancelDeployLink": {
    message: "デプロイ",
    description: "The link text inside services.deployCancelBody",
  },
  "services.deployCancelPolicy": {
    message:
      "代わりに進行中のデプロイの完了を待つには、ワークスペースの{policy}を変更できます。",
    description:
      "Second line of that dialog; {policy} is a link to Workspace Settings named by services.deployCancelPolicyLink",
  },
  "services.deployCancelPolicyLink": {
    message: "重複デプロイのポリシー",
    description: "The link text inside services.deployCancelPolicy",
  },
  "services.deployCancelNeverMind": {
    message: "キャンセル",
    description: "Cancel button of that dialog: triggers nothing",
  },
  "services.deployCancelConfirm": {
    message: "確認",
    description:
      "Confirm button of that dialog: triggers the deploy and cancels the one in progress",
  },
  "services.deployQueuedToast": {
    message: "現在のデプロイが完了してからデプロイが始まります。",
    description:
      "Info toast when Manual Deploy's deploy waits behind the one in progress (Overlapping Deploy Policy Wait)",
  },
  "services.deployQueuedView": {
    message: "サービスのデプロイを表示",
    description: "Action on that toast: opens the service's Deploys list",
  },
  "services.deployMenuLatestBuild": {
    message: "最新のビルドをデプロイ",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: deploy the latest succeeded build from the Build Source",
  },
  "services.deployMenuSpecificBuild": {
    message: "特定のビルドをデプロイ…",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: pick a specific succeeded build (bld-…) to deploy",
  },
  "services.deployBuildTitle": {
    message: "特定のビルドをデプロイ",
    description: "Title of the dialog to pick a specific Build Source build",
  },
  "services.deployBuildBody": {
    message:
      "リンクされたビルドソースから成功したビルドを選択して、このサービスにデプロイします。",
    description:
      "Description in the dialog to pick a specific Build Source build",
  },
  "services.deployBuildConfirm": {
    message: "ビルドをデプロイ",
    description: "Confirm button label in the deploy-a-specific-build dialog",
  },
  "services.deployBuildListLabel": {
    message: "リンクされたビルドソースのビルド一覧",
    description:
      "Accessible label for the build list inside the deploy-a-specific-build dialog",
  },
  "services.deployBuildEmpty": {
    message:
      "このビルドソースにはまだビルドがありません。先にビルドソースでビルドを実行してください。",
    description:
      "Empty state in the deploy-a-specific-build dialog when no builds exist",
  },
  "services.deployBuildLoadError": {
    message: "このビルドソースのビルド一覧を読み込めませんでした。",
    description:
      "Error message in the deploy-a-specific-build dialog when fetching builds fails",
  },
  "services.deployBuildNoSucceeded": {
    message: "デプロイ可能な成功済みビルドはまだありません。",
    description:
      "Notice in the deploy-a-specific-build dialog when builds exist but none succeeded",
  },
  "services.buildStatusCreated": {
    message: "待機中",
    description: "Build Source build status badge: created/queued",
  },
  "services.buildStatusInProgress": {
    message: "ビルド中",
    description: "Build Source build status badge: in_progress",
  },
  "services.buildStatusSucceeded": {
    message: "成功",
    description: "Build Source build status badge: succeeded",
  },
  "services.buildStatusFailed": {
    message: "失敗",
    description: "Build Source build status badge: failed",
  },
  "services.buildStatusCanceled": {
    message: "キャンセル済み",
    description: "Build Source build status badge: canceled",
  },
  "services.navJobs": {
    message: "ワンオフジョブ",
    description:
      "Service-detail nav item: Render's One-Off Jobs page, under Manage (w6/m999)",
  },
  "services.jobsEmptyTitle": {
    message: "ワンオフジョブ",
    description:
      "Title of the One-Off Jobs page's empty state (Render's words, w6/m999)",
  },
  "services.jobsEmptyDescription": {
    message:
      "このサービスの最新のビルドイメージを使って、単独のアクションを実行します。",
    description:
      "First sentence of the One-Off Jobs empty state, before its Learn more link (Render's words, w6/m999)",
  },
  "services.jobsLearnMore": {
    message: "詳しく見る。",
    description:
      "Link in the One-Off Jobs empty state to the docs (Render's words, w6/m999)",
  },
  "services.jobsEmptyLine": {
    message: "この{type}にはワンオフジョブがありません。",
    description:
      "Second line of the One-Off Jobs empty state; {type} is the service type's name in lower case (Render's words, w6/m999)",
  },
  "services.jobsLoadFailed": {
    message: "この{type}のワンオフジョブの読み込み中に問題が発生しました。",
    description:
      "Warning on the One-Off Jobs page when the list could not be read; {type} is the service type's name (Render's words, w6/m999)",
  },
  "services.jobsThisService": {
    message: "サービス",
    description:
      "The word for the service while its type is not known yet, in services.jobsLoadFailed (w6/m999)",
  },
  "services.jobsMore": {
    message: "ワンオフジョブをさらに表示するには、{link}で取得してください。",
    description:
      "Note under a full page of 100 jobs (Render's words, w6/m999); {link} is a link whose text is services.jobsMoreLink",
  },
  "services.jobsMoreLink": {
    message: "API",
    description:
      "Link text inside services.jobsMore, to the list-jobs API docs (w6/m999)",
  },
  "services.jobStatusPending": {
    message: "保留中",
    description:
      "One-off job status badge: created, not started (Render's words, w6/m999)",
  },
  "services.jobStatusRunning": {
    message: "実行中",
    description:
      "One-off job status badge: started, not finished (Render's words, w6/m999)",
  },
  "services.jobStatusSucceeded": {
    message: "成功",
    description:
      "One-off job status badge: finished with exit 0 (Render's words, w6/m999)",
  },
  "services.jobStatusFailed": {
    message: "失敗",
    description:
      "One-off job status badge: finished with an error (Render's words, w6/m999)",
  },
  "services.jobStatusCanceled": {
    message: "キャンセル済み",
    description: "One-off job status badge: canceled (Render's words, w6/m999)",
  },
  "services.jobStatusUnknown": {
    message: "不明",
    description:
      "One-off job status badge: finished with a status the page does not know (Render's words, w6/m999)",
  },
  "services.jobFieldId": {
    message: "ジョブ ID",
    description:
      "Label of a one-off job's id in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldPlan": {
    message: "プラン ID",
    description:
      "Label of a one-off job's plan id in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldCommand": {
    message: "開始コマンド",
    description:
      "Label of a one-off job's start command in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldCreated": {
    message: "作成",
    description:
      "Label of when a one-off job was created in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldStarted": {
    message: "開始",
    description:
      "Label of when a one-off job started in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldFinished": {
    message: "終了",
    description:
      "Label of when a one-off job finished in its open row (Render's words, w6/m999)",
  },
  "services.jobErrorTitle": {
    message: "エラー",
    description:
      "Label of the critical notice above a failed one-off job's logs, carrying the job's failure reason (Render's word, w6/265)",
  },
  "services.jobLogsExpired_other": {
    message: "ジョブのログは {count} 日間のみ保持されます。",
    description:
      "Notice in a one-off job's open row in place of its logs when the job is older than the workspace plan's log retention; count is that plan's days (w6/265, after Render's 7-day notice)",
  },
  "services.jobLogsExpiredStreams": {
    message:
      "{link}を使用すると、ログをリアルタイムでログプロバイダーに送信できます。",
    description:
      "Second sentence of the expired-logs notice in a one-off job's open row, after Render's 'Use Log Streams to ship logs in real time to your logging provider.' (w2/m1102); {link} is services.jobLogsExpiredStreamsLink, linking /observability#log-streams",
  },
  "services.jobLogsExpiredStreamsLink": {
    message: "ログストリーム",
    description:
      "Link text inside services.jobLogsExpiredStreams: Render's name for the Log Streams page",
  },
  "services.jobCopyFailed": {
    message: "クリップボードにコピーできませんでした。",
    description: "Toast when copying a one-off job's field failed (w6/m999)",
  },
  "services.upgradeJobsTitle": {
    message: "ワンオフジョブを有効にする",
    description:
      "Title of the upgrade dialog a Free service's One-Off Jobs tab opens (Render's \"Enable One-Off Jobs\", w6/m999)",
  },
  "services.upgradeJobsUnsupported": {
    message:
      "無料のコンピュートプランではワンオフジョブはサポートされていません。",
    description:
      "Why a Free service has no one-off jobs, the first sentence of the One-Off Jobs tab's upgrade dialog (Render's words, w6/m999); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeIncludesJobs": {
    message: "ワンオフジョブ",
    description:
      'List line in the upgrade dialog: Starter can run one-off jobs (Render\'s "One-off jobs", w6/m999)',
  },
};

export default jaServices;
