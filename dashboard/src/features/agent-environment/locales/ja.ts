const jaAgentEnvironment: Record<string, string> = {
  "agentEnvironment.title": "エージェント",
  "agentEnvironment.description":
    "このワークスペースのエージェントセッションがネットワークにアクセスする方法と、使用するモデルを設定します。新しいセッションすべてに適用されます。",
  "agentEnvironment.loadFailed": "エージェント設定を読み込めませんでした。",
  "agentEnvironment.retry": "再試行",
  "agentEnvironment.readOnlyNote":
    "エージェント設定を変更できるのは、ワークスペースの管理者のみです。",
  "agentEnvironment.networkTitle": "ネットワークアクセス",
  "agentEnvironment.networkDescription":
    "GitHub とモデルプロバイダーには常にアクセスできます。エージェントのサンドボックスがそれ以外にアクセスできる範囲を選択してください。",
  "agentEnvironment.tierRegistriesTitle": "パッケージレジストリ（推奨）",
  "agentEnvironment.tierRegistriesDescription":
    "エージェントは npm、PyPI、Go、Maven、crates、RubyGems、Docker Hub、Quay、GitHub Container Registry、Alpine から依存関係をインストールできるため、コードのビルドとテストが可能です。",
  "agentEnvironment.tierCustomTitle": "カスタム",
  "agentEnvironment.tierCustomDescription":
    "パッケージレジストリに加えて、下に指定したホスト名にアクセスできます。",
  "agentEnvironment.tierFullTitle": "インターネット全体",
  "agentEnvironment.tierFullDescription":
    "bex の下り通信プロキシを経由して、HTTP(S) で任意の公開ウェブサイトにアクセスできます。モデルプロバイダー API への直接呼び出しはブロックされたままです（エージェント自身のモデルは引き続き動作します）。SSH などの HTTP 以外のプロトコルは利用できません。",
  "agentEnvironment.registryHostsSummary_other":
    "含まれるパッケージレジストリ（{count} ホスト）",
  "agentEnvironment.hostsLabel": "追加のホスト名",
  "agentEnvironment.hostsHelp":
    "1 行に 1 つのホスト名、最大 {max} 件。完全一致のホスト名のみ（スキーム、ポート、パス、ワイルドカードは使用できません）。",
  "agentEnvironment.hostsError.too_many_entries":
    "ホスト名は最大 {max} 件まで指定できます。",
  "agentEnvironment.hostsError.empty": "ホスト名を空にすることはできません。",
  "agentEnvironment.hostsError.whitespace":
    "「{entry}」の前後に空白があります。",
  "agentEnvironment.hostsError.not_a_hostname":
    "「{entry}」は完全一致のホスト名ではありません。スキーム、ポート、パス、ワイルドカードを含まない api.example.com のような名前を使用してください。",
  "agentEnvironment.hostsError.ip_literal":
    "「{entry}」は IP アドレスです。代わりにホスト名を使用してください。",
  "agentEnvironment.hostsError.private_name":
    "「{entry}」はプライベート名またはクラスターローカル名のため、許可できません。",
  "agentEnvironment.hostsError.already_baseline":
    "「{entry}」はすでにアクセス可能です（またはモデルプロキシ経由でのみアクセス可能です）。リストから削除してください。",
  "agentEnvironment.hostsError.duplicate":
    "「{entry}」が複数回指定されています。",
  "agentEnvironment.hostsError.invalid": "ホスト名リストが無効です。",
  "agentEnvironment.modelLabel": "デフォルトモデル",
  "agentEnvironment.modelPlaceholder": "プロバイダーのデフォルト",
  "agentEnvironment.modelHelp":
    "新しいセッションが使用するモデル ID（claude-sonnet-4-5 など）。空のままにすると、プロバイダーのデフォルトが使われます。",
  "agentEnvironment.modelPlatformDefault":
    "プラットフォームのデフォルト（{model}）",
  "agentEnvironment.modelCatalogHelp":
    "モデルを指定しない新しいセッションと自動化はこのモデルを使用します。メンバーはセッションごとにプラットフォームカタログの別のモデルを選ぶこともできます。",
  "agentEnvironment.modelInvalid":
    "空白を含まないモデル ID を使用してください（255 文字以内）。",
  "agentEnvironment.modelNotOfferedError":
    "プラットフォームモデルでは {model} を利用できません。一覧から選んでください。",
  "agentEnvironment.templateLabel": "デフォルトのサンドボックス",
  "agentEnvironment.templateHelp":
    "サンドボックスを指定しない新しいセッションと自動化はこれで実行されます。以降に開始したセッションに適用され、メンバーはセッションごとに別のものを選ぶこともできます。",
  "agentEnvironment.templateInvalidError":
    "{template} はサンドボックスのテンプレートではありません。次のいずれかを選んでください: {templates}",
  "agentEnvironment.tierInvalid":
    "そのネットワークアクセスのオプションはサポートされていません。",
  "agentEnvironment.forbidden":
    "エージェント設定を変更できるのは、ワークスペースの管理者のみです。",
  "agentEnvironment.saveFailed":
    "エージェント設定を保存できませんでした。もう一度お試しください。",
  "agentEnvironment.saveFailedReason":
    "エージェント設定を保存できませんでした: {reason}",
  "agentEnvironment.save": "保存",
  "agentEnvironment.saved": "エージェント設定を保存しました",
  "agentEnvironment.modelKeyTitle": "モデルプロバイダー",
  "agentEnvironment.modelKeyDescription":
    "ワークスペースが独自のプロバイダーキーを追加しない限り、エージェントセッションは bex が提供するモデルを使用します。独自のキーを使うと、セッションはプロバイダーを直接呼び出し、bex が請求するのはサンドボックスのコンピュートのみです。",
  "agentEnvironment.modelSourceLabel": "モデルの提供元:",
  "agentEnvironment.modelSourcePlatform":
    "bex 提供（モデルプロバイダーの原価 + 30% で請求）",
  "agentEnvironment.modelSourceByo": "独自のキー（bex からのトークン課金なし）",
  "agentEnvironment.modelSourceNone":
    "なし: エージェントセッションを開始するにはプロバイダーキーを追加してください",
  "agentEnvironment.modelKeyLabel": "プロバイダーの API キー",
  "agentEnvironment.modelKeyReplaceLabel": "プロバイダーの API キーを置き換え",
  "agentEnvironment.modelKeyPlaceholder": "sk-ant-…",
  "agentEnvironment.modelKeyPlaceholderSet":
    "キーは保存済みです。置き換えるには新しいキーを入力してください",
  "agentEnvironment.modelKeyHelp":
    "書き込み専用: キーは安全に保存され、再表示されることはありません。",
  "agentEnvironment.modelKeySave": "キーを保存",
  "agentEnvironment.modelKeyClear": "キーを削除",
  "agentEnvironment.modelKeyClearTitle":
    "モデルプロバイダーのキーを削除しますか？",
  "agentEnvironment.modelKeyClearBody":
    "エージェントセッションは、次のモデルリクエストからこのキーを使用しなくなります。キーは再表示できないため、復元するには貼り付け直す必要があります。",
  "agentEnvironment.modelKeyClearConfirm": "キーを削除",
  "agentEnvironment.modelKeySaved": "モデルキーを保存しました",
  "agentEnvironment.modelKeyCleared": "モデルキーを削除しました",
  "agentEnvironment.modelKeyInvalid":
    "空白を含まないキーを入力してください（4,096 文字以内）。",
  "agentEnvironment.modelKeySaveFailed":
    "モデルキーを保存できませんでした。もう一度お試しください。",
  "agentEnvironment.spendTitle": "エージェントのモデル支出",
  "agentEnvironment.spendPricing":
    "モデルプロバイダーの原価 + 30% で請求されます。上限に達すると、今月の残りの期間は新しいモデルリクエストが停止されます。",
  "agentEnvironment.spendSummary": "今月 {cap} のうち {used}",
  "agentEnvironment.spendSummaryCeiling":
    "請求クレジット超過分 {cap} のうち {used}、今月の合計 {total}",
  "agentEnvironment.spendMeterValue": "{cap} のうち {used}",
  "agentEnvironment.spendUnavailable": "現在、支出を取得できません。",
  "agentEnvironment.spendTierNextCharge":
    "信頼ティア {tier}: エージェントのモデル支出には、まず請求クレジットが充当されます。クレジットで賄いきれない支出が {amount} に達すると、カードに請求されます。",
  "agentEnvironment.spendTierNextChargeCredit":
    "信頼ティア {tier}: この請求期間のエージェントのモデル支出のうち、最初の {credit} は請求クレジットで賄われます。それを超える支出が {amount} に達すると、カードに請求されます。",
  "agentEnvironment.spendTierMonthEnd":
    "信頼ティア {tier}: エージェントのモデル支出は月末に請求されます。",
  "agentEnvironment.spendTierNoCharge":
    "信頼ティア {tier}: エージェントのモデル支出が月中にカードへ請求されることはありません。",
  "agentEnvironment.spendTierNew":
    "新しいワークスペースでは、請求クレジットを超えたエージェントのモデル支出が {amount} に達した時点でカードに請求されます。請求が成功するとセッションは継続して実行され、上限はプランの上限まで引き上げられます。",
  "agentEnvironment.spendTierLocked":
    "支払いの失敗または異議申し立てにより、このワークスペースは制限されています。制限を解除するには、請求ページで解決してください。",
  "agentEnvironment.spendCapLabel": "月間支出上限（USD）",
  "agentEnvironment.spendCapSave": "上限を保存",
  "agentEnvironment.spendCapReset": "プランのデフォルトに戻す",
  "agentEnvironment.spendCapHelp":
    "プランのデフォルトは {plan} です。管理者は最大 {max} まで設定できます。",
  "agentEnvironment.spendCapInvalid":
    "$0 より大きく {max} 以下の金額を入力してください。",
  "agentEnvironment.spendCapSaved": "支出上限を保存しました",
  "agentEnvironment.spendCapResetDone":
    "支出上限をプランのデフォルトに戻しました",
  "agentEnvironment.spendCapSaveFailed":
    "支出上限を保存できませんでした。もう一度お試しください。",
  "agentEnvironment.secrets.title": "エージェントのシークレット",
  "agentEnvironment.secrets.description":
    "セッションに環境変数として渡せる API キーやトークンです。値は書き込み専用で、誰も読み戻すことはできず、トランスクリプトでは伏せ字になります。",
  "agentEnvironment.secrets.loadFailed":
    "エージェントのシークレットを読み込めませんでした。",
  "agentEnvironment.secrets.empty":
    "エージェントのシークレットはまだありません。",
  "agentEnvironment.secrets.deleteLabel": "{name} を削除",
  "agentEnvironment.secrets.deleteTitle": "{name} を削除しますか？",
  "agentEnvironment.secrets.deleteBody":
    "このシークレットを使用しているセッションは、再設定するまで次のターンが失敗します。",
  "agentEnvironment.secrets.deleteConfirm": "シークレットを削除",
  "agentEnvironment.secrets.nameLabel": "シークレット名",
  "agentEnvironment.secrets.namePlaceholder": "STRIPE_API_KEY",
  "agentEnvironment.secrets.valueLabel": "シークレットの値",
  "agentEnvironment.secrets.valuePlaceholder": "値",
  "agentEnvironment.secrets.save": "保存",
  "agentEnvironment.secrets.help":
    "既存の名前で保存すると、その値が置き換えられます。変更は、セッションの次のターンから反映されます。",
  "agentEnvironment.secrets.readOnly":
    "エージェントのシークレットを追加、変更、削除できるのは、ワークスペースの管理者のみです。",
  "agentEnvironment.secrets.saved": "{name} を保存しました",
  "agentEnvironment.secrets.deleted": "{name} を削除しました",
  "agentEnvironment.secrets.nameInvalid":
    "英字、数字、_ を使用し、先頭は英字または _ にしてください（128 文字以内）。",
  "agentEnvironment.secrets.nameReserved":
    "この環境変数は bex 自身が設定するため、シークレットの名前には使用できません。",
  "agentEnvironment.secrets.valueRequired": "値を入力してください。",
  "agentEnvironment.secrets.valueInvalid": "値は 32 KiB 以内にしてください。",
  "agentEnvironment.secrets.limitExceeded":
    "エージェントのシークレットの上限に達しました。",
  "agentEnvironment.secrets.notFound":
    "このシークレットはすでに存在しません。他の誰かが削除した可能性があります。",
  "agentEnvironment.secrets.unavailable":
    "このデプロイメントではエージェントのシークレットを利用できません。",
  "agentEnvironment.secrets.forbidden":
    "エージェントのシークレットを変更できるのは、ワークスペースの管理者のみです。",
  "agentEnvironment.secrets.saveFailed":
    "変更を保存できませんでした。もう一度お試しください。",
  "agentEnvironment.secrets.valueKeepPlaceholder": "現在の値を維持",
  "agentEnvironment.secrets.editLabel": "{name} を編集",
  "agentEnvironment.secrets.scopeLabel": "スコープ",
  "agentEnvironment.secrets.scopeWorkspace": "すべてのセッション",
  "agentEnvironment.secrets.scopeRepo": "1 つのリポジトリ",
  "agentEnvironment.secrets.scopeExplicit": "選択した場合のみ",
  "agentEnvironment.secrets.scopeBadgeRepo": "リポジトリ: {repo}",
  "agentEnvironment.secrets.repoLabel": "リポジトリ",
  "agentEnvironment.secrets.repoPlaceholder": "owner/name",
  "agentEnvironment.secrets.repoEmpty":
    "一致する接続済みリポジトリはありません。",
  "agentEnvironment.secrets.repoInvalid":
    "リポジトリを owner/name の形式で入力してください。",
  "agentEnvironment.repoEnvs.title": "リポジトリ環境",
  "agentEnvironment.repoEnvs.description":
    "エージェントセッションが各リポジトリをどのように準備するかを設定します。セットアップステップは、各セッションのエージェントが起動する前に、リポジトリのルートから順に、セッションのシークレットを使って実行されます。チェックは、lint やテストなど、エージェントが成果物を提出する前に実行するコマンドです。",
  "agentEnvironment.repoEnvs.loadFailed":
    "リポジトリ環境を読み込めませんでした。",
  "agentEnvironment.repoEnvs.emptyList": "リポジトリ環境はまだありません。",
  "agentEnvironment.repoEnvs.setupSummary": "セットアップ: {names}",
  "agentEnvironment.repoEnvs.checksSummary": "チェック: {names}",
  "agentEnvironment.repoEnvs.noSetup": "セットアップステップなし",
  "agentEnvironment.repoEnvs.noChecks": "チェックなし",
  "agentEnvironment.repoEnvs.noEnvironmentSummary":
    "環境なし · セッションはこのリポジトリのクローンから開始されます",
  "agentEnvironment.repoEnvs.editLabel": "{repo} を編集",
  "agentEnvironment.repoEnvs.viewLabel": "{repo} を表示",
  "agentEnvironment.repoEnvs.deleteLabel": "{repo} の環境を削除",
  "agentEnvironment.repoEnvs.deleteTitle": "{repo} の環境を削除しますか？",
  "agentEnvironment.repoEnvs.deleteBody":
    "次のターンから、このリポジトリのセッションはセットアップステップとチェックなしで開始されます。",
  "agentEnvironment.repoEnvs.deleteConfirm": "環境を削除",
  "agentEnvironment.repoEnvs.add": "環境を追加",
  "agentEnvironment.repoEnvs.help":
    "保存すると、リポジトリの環境全体が置き換えられます。変更は、セッションの次のターンから反映されます。",
  "agentEnvironment.repoEnvs.readOnly":
    "リポジトリ環境を追加、変更、削除できるのは、ワークスペースの管理者のみです。",
  "agentEnvironment.repoEnvs.saved": "{repo} の環境を保存しました",
  "agentEnvironment.repoEnvs.deleted": "{repo} の環境を削除しました",
  "agentEnvironment.repoEnvs.createTitle": "リポジトリ環境を追加",
  "agentEnvironment.repoEnvs.editTitle": "{repo} を編集",
  "agentEnvironment.repoEnvs.dialogDescription":
    "セットアップステップは、各セッションのエージェントが起動する前に、リポジトリのルートから順に、セッションのシークレットを使って実行されます。ステップが失敗すると、エージェントが起動する前にターンが終了します。チェックは、エージェントが成果物を提出する前に実行するものです。",
  "agentEnvironment.repoEnvs.repoLabel": "リポジトリ",
  "agentEnvironment.repoEnvs.repoPlaceholder": "owner/name",
  "agentEnvironment.repoEnvs.repoEmpty":
    "一致する接続済みリポジトリはありません。",
  "agentEnvironment.repoEnvs.setupTitle": "セットアップステップ",
  "agentEnvironment.repoEnvs.setupHint":
    "ツールと依存関係をインストールします。各ステップは bash で順に実行されます。最大 10 ステップ、各 10 分までです。",
  "agentEnvironment.repoEnvs.checksTitle": "チェック",
  "agentEnvironment.repoEnvs.checksHint":
    "lint、テスト、ビルドなどのコマンドです。エージェントは成果物を提出する前に、リポジトリのルートから各コマンドを実行して結果を報告します。bex 自体は実行しません。最大 10 件です。",
  "agentEnvironment.repoEnvs.addSetup": "セットアップステップを追加",
  "agentEnvironment.repoEnvs.addCheck": "チェックを追加",
  "agentEnvironment.repoEnvs.setupNameLabel":
    "セットアップステップ {position} の名前",
  "agentEnvironment.repoEnvs.setupRunLabel":
    "セットアップステップ {position} のコマンド",
  "agentEnvironment.repoEnvs.setupMoveUp":
    "セットアップステップ {position} を上へ移動",
  "agentEnvironment.repoEnvs.setupMoveDown":
    "セットアップステップ {position} を下へ移動",
  "agentEnvironment.repoEnvs.setupRemove":
    "セットアップステップ {position} を削除",
  "agentEnvironment.repoEnvs.checkNameLabel": "チェック {position} の名前",
  "agentEnvironment.repoEnvs.checkRunLabel": "チェック {position} のコマンド",
  "agentEnvironment.repoEnvs.checkMoveUp": "チェック {position} を上へ移動",
  "agentEnvironment.repoEnvs.checkMoveDown": "チェック {position} を下へ移動",
  "agentEnvironment.repoEnvs.checkRemove": "チェック {position} を削除",
  "agentEnvironment.repoEnvs.setupNamePlaceholder": "deps",
  "agentEnvironment.repoEnvs.setupRunPlaceholder": "npm ci",
  "agentEnvironment.repoEnvs.checkNamePlaceholder": "test",
  "agentEnvironment.repoEnvs.checkRunPlaceholder": "npm test",
  "agentEnvironment.repoEnvs.close": "閉じる",
  "agentEnvironment.repoEnvs.cancel": "キャンセル",
  "agentEnvironment.repoEnvs.save": "保存",
  "agentEnvironment.repoEnvs.nameRequired": "名前を入力してください。",
  "agentEnvironment.repoEnvs.nameInvalid":
    "名前は英字または数字で始め、英字、数字、スペース、「.」、「_」、「-」を使用してください（64 文字以内）。",
  "agentEnvironment.repoEnvs.nameDuplicate":
    "このリストの別の行がすでにこの名前を使用しています。",
  "agentEnvironment.repoEnvs.runRequired": "コマンドを入力してください。",
  "agentEnvironment.repoEnvs.setupRunTooLong":
    "セットアップのコマンドは 8 KiB 以内にしてください。",
  "agentEnvironment.repoEnvs.checkRunTooLong":
    "チェックのコマンドは 2 KiB 以内にしてください。",
  "agentEnvironment.repoEnvs.setupTooMany":
    "1 つの環境に設定できるセットアップステップは最大 10 個です。",
  "agentEnvironment.repoEnvs.checksTooMany":
    "1 つの環境に設定できるチェックは最大 10 件です。",
  "agentEnvironment.repoEnvs.environmentEmpty":
    "セットアップステップまたはチェックを 1 つ以上追加してください。すべて削除する場合は、代わりに環境を削除してください。",
  "agentEnvironment.repoEnvs.environmentTooLarge":
    "環境のコマンドは合計で最大 64 KiB までです。コマンドを短くして保存してください。",
  "agentEnvironment.repoEnvs.repoInvalid":
    "リポジトリを owner/name の形式で入力してください。",
  "agentEnvironment.repoEnvs.repoExists":
    "このリポジトリにはすでに環境があります。代わりにリストから編集してください。",
  "agentEnvironment.repoEnvs.setupRefused":
    "セットアップステップが拒否されました。各名前が有効で重複がなく、各コマンドが 8 KiB 以内であることを確認してください。",
  "agentEnvironment.repoEnvs.checksRefused":
    "チェックが拒否されました。各名前が有効で重複がなく、各コマンドが 2 KiB 以内であることを確認してください。",
  "agentEnvironment.repoEnvs.invalid":
    "この環境は拒否されました。リポジトリ、セットアップステップ、チェックを確認してください。",
  "agentEnvironment.repoEnvs.limitExceeded":
    "このワークスペースはリポジトリ環境の上限である 50 件に達しました。追加するには、いずれかを削除してください。",
  "agentEnvironment.repoEnvs.notFound":
    "このリポジトリにはすでに環境がありません。他の誰かが削除した可能性があります。",
  "agentEnvironment.repoEnvs.unavailable":
    "このデプロイメントではリポジトリ環境を利用できません。",
  "agentEnvironment.repoEnvs.forbidden":
    "リポジトリ環境を変更できるのは、ワークスペースの管理者のみです。",
  "agentEnvironment.repoEnvs.saveFailed":
    "変更を保存できませんでした。もう一度お試しください。",
  "agentEnvironment.repoEnvs.builds.status.queued": "待機中",
  "agentEnvironment.repoEnvs.builds.status.building": "ビルド中",
  "agentEnvironment.repoEnvs.builds.status.success": "準備完了",
  "agentEnvironment.repoEnvs.builds.status.failed": "失敗",
  "agentEnvironment.repoEnvs.builds.status.cancelled": "キャンセル済み",
  "agentEnvironment.repoEnvs.builds.trigger.environmentSaved":
    "セットアップ手順の変更",
  "agentEnvironment.repoEnvs.builds.trigger.secretChanged":
    "リポジトリのシークレットの変更",
  "agentEnvironment.repoEnvs.builds.trigger.manual": "手動ビルド",
  "agentEnvironment.repoEnvs.builds.trigger.refresh": "毎日の更新",
  "agentEnvironment.repoEnvs.builds.trigger.firstUse": "最初のセッション",
  "agentEnvironment.repoEnvs.builds.failure.setupFailed":
    "セットアップ手順の 1 つが失敗しました。",
  "agentEnvironment.repoEnvs.builds.failure.stepTimeout":
    "セットアップ手順の 1 つが 3 時間の制限を超えました。",
  "agentEnvironment.repoEnvs.builds.failure.buildTimeout":
    "ビルドが 3 時間の制限を超えました。",
  "agentEnvironment.repoEnvs.builds.failure.checkoutFailed":
    "リポジトリのデフォルトブランチをチェックアウトできませんでした。",
  "agentEnvironment.repoEnvs.builds.failure.storageLimitReached":
    "スナップショットがこのワークスペースのサンドボックスストレージ上限を超えてしまいます。",
  "agentEnvironment.repoEnvs.builds.failure.internalError":
    "bex 側でビルドを完了できませんでした。もう一度お試しください。",
  "agentEnvironment.repoEnvs.builds.failure.unknown": "ビルドに失敗しました。",
  "agentEnvironment.repoEnvs.builds.title": "{repo} のビルド",
  "agentEnvironment.repoEnvs.builds.openLabel": "{repo} のビルド",
  "agentEnvironment.repoEnvs.builds.description":
    "セッションは、セットアップ手順が現在のものと一致する最新の成功したビルドから開始されます。一致するビルドがない場合は、代わりに各ターンの開始時にセットアップ手順を実行します。",
  "agentEnvironment.repoEnvs.builds.buildNow": "今すぐビルド",
  "agentEnvironment.repoEnvs.builds.snapshotNote":
    "セットアップ手順が書き込んだファイルはスナップショットに保存されるため、認証情報をファイルに書き込まないでください。シークレットは環境変数として手順に渡され、保存されません。",
  "agentEnvironment.repoEnvs.builds.readOnly":
    "ビルドを開始できるのはワークスペースの管理者のみです。",
  "agentEnvironment.repoEnvs.builds.forbidden":
    "ビルドを開始できるのはワークスペースの管理者のみです。",
  "agentEnvironment.repoEnvs.builds.queued":
    "{repo} のビルドをキューに追加しました",
  "agentEnvironment.repoEnvs.builds.rateLimited":
    "このリポジトリは過去 24 時間にすでに 12 回ビルドを開始しています。しばらくしてからもう一度お試しください。",
  "agentEnvironment.repoEnvs.builds.rateLimitedUntil":
    "このリポジトリは過去 24 時間にすでに 12 回ビルドを開始しています。次のビルドは {time} に開始できます。",
  "agentEnvironment.repoEnvs.builds.unavailable":
    "このデプロイ環境では環境ビルドを利用できません。",
  "agentEnvironment.repoEnvs.builds.buildFailed":
    "ビルドを開始できませんでした。もう一度お試しください。",
  "agentEnvironment.repoEnvs.builds.loadFailed":
    "ビルドを読み込めませんでした。",
  "agentEnvironment.repoEnvs.builds.none": "ビルドはまだありません。",
  "agentEnvironment.repoEnvs.builds.noneLog":
    "このリポジトリはまだビルドされていません。「今すぐビルド」はリポジトリをクローンし、セットアップ手順があれば実行して、結果をスナップショットとして保存します。",
  "agentEnvironment.repoEnvs.builds.historyLabel": "ビルド履歴",
  "agentEnvironment.repoEnvs.builds.logTitle": "ビルドログ",
  "agentEnvironment.repoEnvs.builds.logFailed":
    "このビルドのログを読み込めませんでした。",
  "agentEnvironment.repoEnvs.builds.took": "所要時間 {duration}",
  "agentEnvironment.repoEnvs.builds.imageRemoved":
    "スナップショットは削除されました",
  "agentEnvironment.repoEnvs.builds.notBuilt": "未ビルド",
  "agentEnvironment.repoEnvs.builds.noSteps.queued":
    "このビルドは開始を待っています。ビルドはワークスペースのエージェントサンドボックス上限をセッションと共有します。",
  "agentEnvironment.repoEnvs.builds.noSteps.building":
    "セットアップ手順を実行中です。ビルドが完了すると、そのログがここに表示されます。",
  "agentEnvironment.repoEnvs.builds.noSteps.success":
    "このビルドではセットアップ手順を実行していません。スナップショットはリポジトリのクローンです。",
  "agentEnvironment.repoEnvs.builds.noSteps.cancelled":
    "このビルドはキャンセルされました。新しいビルドに置き換えられたか、環境が削除されたか、環境のセットアップ手順がなくなりました。",
  "agentEnvironment.repoEnvs.builds.noSteps.failed":
    "実行されたセットアップ手順はありません。",
  "agentEnvironment.repoEnvs.builds.noSteps.other":
    "このビルドには記録された手順がありません。",
  "agentEnvironment.repoEnvs.builds.stepExit": "終了コード {code}",
  "agentEnvironment.repoEnvs.builds.stepKilled": "停止",
  "agentEnvironment.repoEnvs.builds.noOutput": "出力なし。",
  "agentEnvironment.skills.title": "エージェントのスキル",
  "agentEnvironment.skills.description":
    "このワークスペースのすべてのエージェントセッションが SKILL.md ファイルとして受け取る、再利用可能な指示です。エージェントは、タスクに合う場合、または依頼されたときのみスキルを適用します。",
  "agentEnvironment.skills.loadFailed":
    "エージェントのスキルを読み込めませんでした。",
  "agentEnvironment.skills.empty": "エージェントのスキルはまだありません。",
  "agentEnvironment.skills.onlyWhenAsked": "依頼時のみ",
  "agentEnvironment.skills.enabledLabel": "{name} を有効にする",
  "agentEnvironment.skills.editLabel": "{name} を編集",
  "agentEnvironment.skills.viewLabel": "{name} を表示",
  "agentEnvironment.skills.exportLabel":
    "{name} を SKILL.md としてダウンロード",
  "agentEnvironment.skills.deleteLabel": "{name} を削除",
  "agentEnvironment.skills.deleteTitle": "スキル {name} を削除しますか？",
  "agentEnvironment.skills.deleteBody":
    "新しいエージェントのターンでは、このスキルを受け取らなくなります。すでに実行されたセッションのトランスクリプトは保持されます。",
  "agentEnvironment.skills.deleteConfirm": "スキルを削除",
  "agentEnvironment.skills.new": "新しいスキル",
  "agentEnvironment.skills.import": "SKILL.md をインポート",
  "agentEnvironment.skills.help":
    "メンバーはスキルを使用できます。追加や変更ができるのは管理者のみです。",
  "agentEnvironment.skills.readOnly":
    "エージェントのスキルを追加または変更できるのは、ワークスペースの管理者のみです。",
  "agentEnvironment.skills.createTitle": "新しいスキル",
  "agentEnvironment.skills.editTitle": "{name} を編集",
  "agentEnvironment.skills.viewTitle": "{name}",
  "agentEnvironment.skills.dialogDescription":
    "エージェントは説明を読んでスキルを適用するタイミングを判断し、適用する際には指示に従います。",
  "agentEnvironment.skills.nameLabel": "名前",
  "agentEnvironment.skills.namePlaceholder": "run-integration-tests",
  "agentEnvironment.skills.descriptionLabel": "説明",
  "agentEnvironment.skills.descriptionPlaceholder":
    "このスキルを使用するタイミングを 1 行で",
  "agentEnvironment.skills.onlyWhenAskedLabel": "私が依頼したときのみ",
  "agentEnvironment.skills.onlyWhenAskedHint":
    "コンポーザーから、またはプロンプトで @skills:name を使って呼び出します。",
  "agentEnvironment.skills.bodyLabel": "指示",
  "agentEnvironment.skills.bodyPlaceholder":
    "エージェントが従う手順を Markdown で記述します。",
  "agentEnvironment.skills.contentLabel": "SKILL.md",
  "agentEnvironment.skills.editAsFile": "SKILL.md として編集",
  "agentEnvironment.skills.editAsFields": "フィールドを編集",
  "agentEnvironment.skills.history.tab": "バージョン履歴",
  "agentEnvironment.skills.history.editTab": "編集",
  "agentEnvironment.skills.history.current": "現在",
  "agentEnvironment.skills.history.changes": "変更点",
  "agentEnvironment.skills.history.content": "内容",
  "agentEnvironment.skills.history.load": "エディターに読み込む",
  "agentEnvironment.skills.history.loadMore": "さらに読み込む",
  "agentEnvironment.skills.history.noChanges":
    "このバージョンでは何も変更されていません。",
  "agentEnvironment.skills.history.loadFailed":
    "バージョン履歴を読み込めませんでした。",
  "agentEnvironment.skills.history.versionFailed":
    "このバージョンを読み込めませんでした。",
  "agentEnvironment.skills.history.loadedNotice":
    "バージョン {version} を読み込みました。新しいバージョンとして保持するには保存してください。",
  "agentEnvironment.skills.viewTab": "プレビュー",
  "agentEnvironment.skills.save": "スキルを保存",
  "agentEnvironment.skills.cancel": "キャンセル",
  "agentEnvironment.skills.close": "閉じる",
  "agentEnvironment.skills.saved": "{name} を保存しました",
  "agentEnvironment.skills.deleted": "{name} を削除しました",
  "agentEnvironment.skills.readFailed":
    "スキルを開けませんでした。もう一度お試しください。",
  "agentEnvironment.skills.importFailed":
    "そのファイルを読み取れませんでした。",
  "agentEnvironment.skills.nameRequired": "名前を入力してください。",
  "agentEnvironment.skills.nameInvalid":
    "小文字の英字、数字、単一のハイフンのみ、64 文字以内で入力してください。",
  "agentEnvironment.skills.descriptionRequired":
    "1 行の説明を入力してください。",
  "agentEnvironment.skills.descriptionInvalid":
    "説明は 1,024 文字以内の 1 行にしてください。",
  "agentEnvironment.skills.bodyInvalid": "指示は 64 KiB までです。",
  "agentEnvironment.skills.invalid":
    "このスキルは無効です。名前、説明、指示を確認してください。",
  "agentEnvironment.skills.limitExceeded":
    "エージェントのスキルの上限に達しました（ワークスペースあたり 100 件、有効なものの合計 1 MiB）。",
  "agentEnvironment.skills.conflict":
    "このスキルは開いた後に変更されたか、名前がすでに使われています。閉じてもう一度開き、最新の状態を確認してください。",
  "agentEnvironment.skills.notFound": "そのスキルはすでに存在しません。",
  "agentEnvironment.skills.unavailable":
    "このデプロイメントではエージェントのスキルを利用できません。",
  "agentEnvironment.skills.forbidden":
    "エージェントのスキルを変更できるのは、ワークスペースの管理者のみです。",
  "agentEnvironment.skills.saveFailed":
    "変更を保存できませんでした。もう一度お試しください。",
  "agentEnvironment.agentsTitle": "利用可能なエージェント",
  "agentEnvironment.agentsDescription":
    "メンバーがセッションを開始できるエージェントを選択します。エージェントをオフにしても、実行中のセッションは引き続き実行されます。",
  "agentEnvironment.agentsDataUseNote":
    "モデルプロバイダーは、セッションが送信する内容を学習に使用する場合があります。",
  "agentEnvironment.agentsDataUseTitle": "{agent} をオンにしますか？",
  "agentEnvironment.agentsDataUseBody":
    "このエージェントのモデルプロバイダーは、セッションが送信するプロンプト、コード、ファイル、コンテキストと、それに対する応答を、モデルの学習に使用する場合があります。オンにすると、管理者であるあなたがワークスペースを代表してこれを承諾したことが記録されます。",
  "agentEnvironment.agentsDataUseConfirm": "承諾してオンにする",
  "agentEnvironment.agentsSaved": "利用可能なエージェントを更新しました",
  "agentEnvironment.agentsSaveFailed":
    "利用可能なエージェントを更新できませんでした。もう一度お試しください。",
  "agentEnvironment.githubCliLabel": "GitHub CLI（gh）",
  "agentEnvironment.githubCliHelp":
    "オフにすると、このワークスペースのすべてのエージェントセッション（実行中のものを含む）で gh を使えなくなります。セッションブランチへの Git プッシュと bex のプルリクエストツールは引き続き使えます。",
  "agentEnvironment.githubCliTurnedOn":
    "エージェントセッションの GitHub CLI をオンにしました",
  "agentEnvironment.githubCliTurnedOff":
    "エージェントセッションの GitHub CLI をオフにしました",
  "agentEnvironment.githubCliSaveFailed":
    "GitHub CLI の設定を変更できませんでした。もう一度お試しください。",
  "agentEnvironment.githubCliMandatoryLabel": "オフを必須にする",
  "agentEnvironment.githubCliMandatoryHelp":
    "GitHub CLI がオフの間に適用されます。その間、オートメーションやセッションで gh をオンに戻すことはできません。",
  "agentEnvironment.githubCliMandatoryTurnedOn":
    "GitHub CLI のオフを必須にしました",
  "agentEnvironment.githubCliMandatoryTurnedOff":
    "GitHub CLI のオフの必須設定を解除しました",
  "agentEnvironment.githubCliMandatorySaveFailed":
    "GitHub CLI のオフを必須にするかどうかを変更できませんでした。もう一度お試しください。",
  "agentEnvironment.githubCliAutomationsLabel": "オートメーションの GitHub CLI",
  "agentEnvironment.githubCliAutomationsHelp":
    "オートメーションが開始するセッションの gh です。オートメーション側で個別に設定しない限り、これが使われます。「継承」は上のスイッチに従います。",
  "agentEnvironment.githubCliAutomationsInherited":
    "オートメーションは GitHub CLI の設定を継承するようになりました",
  "agentEnvironment.githubCliAutomationsTurnedOn":
    "オートメーションの GitHub CLI をオンにしました",
  "agentEnvironment.githubCliAutomationsTurnedOff":
    "オートメーションの GitHub CLI をオフにしました",
  "agentEnvironment.githubCliAutomationsSaveFailed":
    "オートメーションの GitHub CLI を変更できませんでした。もう一度お試しください。",
  "agentEnvironment.githubCliAutomationsLocked":
    "GitHub CLI のオフが必須のため、オートメーションで gh をオンにすることはできません。",
  "agentEnvironment.modelsTitle": "メンバーが選べるモデル",
  "agentEnvironment.modelsDescription":
    "メンバーがセッション、メッセージ、自動化で選べるプラットフォームのモデルを選択します。すべてのモデルを許可するか、モデルごとまたはプロバイダーごとに一部だけを許可できます。オフにしたモデルをすでに使っているセッションや自動化は、次のターンからデフォルトのモデルで実行されます。",
  "agentEnvironment.modelsDefaultLocked":
    "セッションのフォールバック先となるため、プラットフォームのデフォルトモデルは常にオンのままです。",
  "agentEnvironment.modelsNew": "カタログに新規追加",
  "agentEnvironment.modelsTurnedOn": "メンバー向けに {model} をオンにしました",
  "agentEnvironment.modelsTurnedOff": "メンバー向けに {model} をオフにしました",
  "agentEnvironment.modelsInvalid":
    "モデルを更新できませんでした。プラットフォームのデフォルトモデルはオンのままにする必要があり、リストに含められるのはプラットフォームカタログのモデルだけです。ページを再読み込みして現在のカタログを確認してください。",
  "agentEnvironment.modelsSaveFailed":
    "メンバーが選べるモデルを更新できませんでした。もう一度お試しください。",
  "agentEnvironment.modelsFilterLabel": "メンバーが選べるモデルの絞り込み方法",
  "agentEnvironment.modelsAll": "全モデル",
  "agentEnvironment.modelsByModel": "モデルごと",
  "agentEnvironment.modelsByProvider": "プロバイダーごと",
  "agentEnvironment.modelsAllHelp":
    "メンバーは、後からプラットフォームに追加されたモデルも含め、プラットフォームのすべてのモデルを選べます。モデルをオフにするには、モデルごとまたはプロバイダーごとに絞り込んでください。",
  "agentEnvironment.modelsByModelHelp":
    "メンバーが選べるのは、ここでオンにしたモデルだけです。後からプラットフォームに追加されたモデルは、ここのモデルがすべてオンでも、オンにするまでオフのままです。",
  "agentEnvironment.modelsByProviderHelp":
    "メンバーは、許可したプロバイダーのすべてのモデルを選べます。後からプラットフォームに追加されたモデルも含みます。ほかのプロバイダーのモデルはオフのままです。",
  "agentEnvironment.modelsProviderDefault": "{model}（デフォルト、常にオン）",
  "agentEnvironment.modelsProviderLastLocked":
    "少なくとも1つのプロバイダーは許可されたままです。デフォルトのモデルだけを提供するには、モデルごとに絞り込んでください。",
  "agentEnvironment.modelsProviderTurnedOn":
    "メンバー向けに {provider} のモデルをオンにしました",
  "agentEnvironment.modelsProviderTurnedOff":
    "メンバー向けに {provider} のモデルをオフにしました",
  "agentEnvironment.modelsAllowedAll":
    "メンバーは、後からプラットフォームに追加されたモデルも含め、すべてのモデルから選ぶようになりました",
  "agentEnvironment.modelsFilteredByProvider":
    "メンバーは許可したプロバイダーのモデルから選ぶようになりました",
  "agentEnvironment.modelsFilteredByModel":
    "メンバーは許可したモデルから選ぶようになりました",
  "agentEnvironment.modelsProvidersInvalid":
    "プロバイダーを更新できませんでした。リストにはプラットフォームカタログのプロバイダーを少なくとも1つ含める必要があります。ページを再読み込みして現在のカタログを確認してください。",
  "agentEnvironment.modelsAllowAllInvalid":
    "メンバーが選べるモデルを変更できませんでした。このワークスペースは、プラットフォームのモデルカタログを使用しなくなりました。ページを再読み込みして現在の設定を確認してください。",
  "agentEnvironment.modelOffOption": "{model}（オフ）",
  "agentEnvironment.modelDefaultOffNote":
    "{model} はオフになっているため、モデルを指定しないセッションと自動化は、管理者がオンのモデルを選ぶか {model} を再びオンにするまで、プラットフォームのデフォルト {fallback} を使用します。",
  "agentEnvironment.modelDefaultRetiredNote":
    "{model} はプラットフォームカタログから外れたため、モデルを指定しないセッションと自動化は、管理者が別のモデルを選ぶまで、プラットフォームのデフォルト {fallback} を使用します。",
  "agentEnvironment.idleTimeoutTitle": "アイドルタイムアウト",
  "agentEnvironment.idleTimeoutDescription":
    "ターンの終了後、または最後のエディターが切断された後に、セッションのサンドボックスが起動したままになる時間です。終了したセッションにメッセージを送ると、会話を引き継ぐ新しいサンドボックスが起動します。自動化のセッションと、別のセッションが開始したセッションのサンドボックスは、ターンが終わるとすぐに終了します。",
  "agentEnvironment.idleTimeoutLabel": "分",
  "agentEnvironment.idleTimeoutSave": "タイムアウトを保存",
  "agentEnvironment.idleTimeoutHelp":
    "{min}〜{max} 分。設定していないワークスペースは {min} 分です。",
  "agentEnvironment.idleTimeoutInvalid":
    "{min}〜{max} の整数で分数を入力してください。",
  "agentEnvironment.idleTimeoutEnterpriseOnly":
    "アイドルタイムアウトを変更できるのは Enterprise ワークスペースのみです。",
  "agentEnvironment.idleTimeoutSaved":
    "アイドルタイムアウトを {minutes} 分に設定しました",
  "agentEnvironment.idleTimeoutSaveFailed":
    "アイドルタイムアウトを保存できませんでした。もう一度お試しください。",
};

export default jaAgentEnvironment;
