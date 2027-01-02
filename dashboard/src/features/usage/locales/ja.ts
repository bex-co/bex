const jaUsage: Record<string, string> = {
  "usage.pageTitle": "請求",
  "usage.pageSubtitle":
    "お支払い、請求書、今月これまでのワークスペースの使用状況",
  "usage.sectionNavigation": "請求のセクション",
  "usage.resourceCapsServices": "サービス",
  "usage.resourceCapsPostgres": "Postgres",
  "usage.resourceCapsKeyValues": "Key Value",
  "usage.resourceCapsFree": "無料: {used} / {limit}",
  "usage.freeHoursTitle": "月間の無料利用枠",
  "usage.freeHoursDescription":
    "無料の Web Service は、ワークスペースごとに月間のインスタンス時間の枠を共有します。スピンダウン中の時間はカウントされません。",
  "usage.freeHoursUsed":
    "今月の無料インスタンス時間 {included} のうち {used} を使用",
  "usage.freeHoursNear":
    "利用枠の上限に近づいています。使い切ると、無料の Web Service は来月の初めまで停止されます。",
  "usage.freeHoursSpent":
    "利用枠を使い切りました。無料の Web Service は来月の初めまで停止されます。今すぐ実行するには、サービスを有料プランにアップグレードしてください。",
  "usage.buildMinutesTitle": "パイプライン時間",
  "usage.buildMinutesDescription":
    "ビルドとプレデプロイコマンドはパイプライン時間を消費します。プランには毎月一定の時間が含まれ、それを超えた分は 1 分単位で課金されます。",
  "usage.buildMinutesUsed":
    "今月の含まれるビルド時間 {included} のうち {used} を使用",
  "usage.buildMinutesNear":
    "含まれるビルド時間の上限に近づいています。お支払い方法がない場合、使い切ると来月の初めまで新しいビルドとプレデプロイコマンドが停止します。",
  "usage.buildMinutesSpent":
    "含まれるビルド時間を使い切りました。それを超えた分は 1 分単位で課金されます。お支払い方法がない場合、来月の初めまで新しいビルドとプレデプロイコマンドが停止します。",
  "usage.bandwidthTitle": "アウトバウンド帯域幅",
  "usage.bandwidthDescription":
    "サービスからインターネットへ送信するトラフィックと、オブジェクトストレージからのダウンロードは帯域幅を消費します。プランには毎月一定の帯域幅が含まれ、それを超えた分は 1 GB あたり ${rate} で課金されます。",
  "usage.bandwidthUsed":
    "今月の含まれる帯域幅 {included} GB のうち {used} を使用",
  "usage.bandwidthNear":
    "含まれる帯域幅の上限に近づいています。お支払い方法がない場合、使い切るとワークスペースのサービスは来月の初めまでスピンダウンします。",
  "usage.bandwidthSpent":
    "含まれる帯域幅を使い切りました。それを超えた分は GB 単位で課金されます。お支払い方法がない場合、ワークスペースのサービスは来月の初めまでスピンダウンします。",
  "usage.customDomainsTitle": "カスタムドメイン",
  "usage.customDomainsDescription":
    "プランには一定数の検証済みカスタムドメインが含まれます。それを超える各ドメインは、検証されている期間に応じて 1 件ごとに月単位で課金されます。件数を理由にドメインの追加が拒否されることはありません。",
  "usage.customDomainsUsed":
    "プランに含まれる {included} 件中 {used} 件のカスタムドメインを使用中です",
  "usage.customDomainsNear":
    "プランに含まれるカスタムドメインの件数に近づいています。超過したドメインは 1 件ごとに月単位で課金されます。",
  "usage.customDomainsSpent":
    "プランに含まれるカスタムドメインはすべて使用中です。追加で検証されたドメインは 1 件ごとに月単位で課金されます。",
  "usage.categoryCustomDomains": "カスタムドメイン",
  "usage.categoryWorkspacePlan": "ワークスペースプラン",
  "usage.chargePlanFee": "月額料金",
  "usage.chargePlanFeeWaived": "料金免除：サービスとアクティビティなし",
  "usage.chargePlanFeeRate": "プランの利用時間に応じて",
  "usage.planFeeStarts":
    "プラン料金（月額 {price}）は {date}（UTC）から請求されます。それまでプランは無料で、変更もできます。",
  "usage.planFeeCharged":
    "プランの利用時間に応じて月額 {price}。毎月の終了後に請求されます。サービスもアクティビティもない月は請求されません。",
  "usage.chargeCronMinimum": "Cron Job の最低料金",
  "usage.chargeCronMinimumRate": "月額最低 ${minimum}",
  "usage.chargeCustomDomains": "プラン超過分のカスタムドメイン",
  "usage.chargeIncluded": "{included} 含まれる",
  "usage.pipelineTitle": "ビルドパイプライン",
  "usage.pipelineDescription":
    "ビルドとプレデプロイコマンドはパイプライン時間を消費します。プランに含まれる時間を超えた分は 1 分単位で課金され、設定した月間の支出上限までとなります。上限に達すると、来月までビルドが停止します。",
  "usage.pipelineSpendLimitValue": "支出上限: 月額 {limit}",
  "usage.pipelineSpendLimitNone": "支出上限なし",
  "usage.pipelineSpendLimitSet": "支出上限を設定",
  "usage.pipelineSpendLimitEdit": "編集",
  "usage.pipelineSpendLimitRemove": "上限を削除",
  "usage.pipelineSpendLimitDialogTitle": "支出上限を設定",
  "usage.pipelineSpendLimitDialogDescription":
    "プランに含まれるビルド時間を超えた分について、このワークスペースが 1 か月に支出する上限額です。上限に達すると、来月の初めまで新しいビルドとプレデプロイコマンドが停止します。",
  "usage.pipelineSpendLimitLabel": "月間の上限（USD）",
  "usage.pipelineSpendLimitInvalid":
    "金額を米ドルで、小数点以下 2 桁までで入力してください。",
  "usage.pipelineSpendLimitSave": "保存",
  "usage.pipelineSpendLimitSaved": "支出上限を月額 {limit} に設定しました",
  "usage.pipelineSpendLimitRemoved": "支出上限を削除しました",
  "usage.pipelineSpendLimitError": "支出上限を更新できませんでした",
  "usage.pipelineSpendLimitUnreadable":
    "支出上限を読み込めませんでした。再読み込みしてもう一度お試しください。",
  "usage.pipelineSpendLimitForbidden":
    "支出上限を表示・変更できるのは、請求の管理者のみです。",
  "usage.resourceCapsNearLimit": "上限に近づいています",
  "usage.resourceCapsLimitReached": "上限に達しました",
  "usage.resourceCapsFinishingDeletion": "{count} 件が削除処理中",
  "usage.resourceCapsFinishingDeletionHint":
    "削除が完了するまで、上限にカウントされます",
  "usage.billingDetailsDeniedTitle":
    "あなたのロールでは請求の詳細を表示できません",
  "usage.errorTitle": "使用量を読み込めませんでした",
  "usage.monthPickerLabel": "月を選択",
  "usage.currentMonth": "今月",
  "usage.creditsTitle": "クレジット残高",
  "usage.creditsDescription":
    "お支払い方法に請求する前に、請求書へ適用されるプロモーションクレジット",
  "usage.creditsExpiryNote": "うち {amount} は {date} に失効します",
  "usage.creditsCardStillRequired":
    "クレジットがある場合でも、お支払い方法は必要です。クレジットが先に請求書へ充当され、残りの金額がカードで支払われます。",
  "usage.colInvoicePeriod": "期間",
  "usage.colInvoiceStatus": "ステータス",
  "usage.colInvoiceAmount": "金額",
  "usage.colInvoiceActions": "操作",
  "usage.billingSetupTitle": "請求の設定",
  "usage.billingSetupDescription":
    "このワークスペースの支払い回収と税務の準備状況",
  "usage.billingTestMode": "Stripe テストモード",
  "usage.billingMode": "Stripe Billing",
  "usage.billingReady": "準備完了",
  "usage.billingActionNeeded": "対応が必要です",
  "usage.billingCustomerStatus": "顧客",
  "usage.billingSubscriptionStatus": "従量課金サブスクリプション",
  "usage.billingPaymentStatus": "お支払い方法",
  "usage.billingTaxStatus": "自動税計算",
  "usage.billingLifecycleStatus": "回収ライフサイクル",
  "usage.billingLifecycleGrace":
    "お支払いに失敗しました（{reason}）。猶予期間中はワークスペースを引き続き利用できます。{deadline} 以降に、元に戻せる一時停止が予定されています。",
  "usage.billingLifecycleEnforced":
    "請求の執行が有効です（{reason}）。コンピュートは一時停止されていますが、データベース、Key Value のデータ、シークレット、請求の証跡は削除されていません。",
  "usage.billingLifecycleRecovering":
    "お支払いが回復しました。bex は、請求の執行によって変更されたリソースのみを復元しています。",
  "usage.billingLifecycleExcluded":
    "このワークスペースは、運用担当者によって Stripe の回収対象から除外されています。",
  "usage.billingLifecycleComped":
    "このワークスペースは料金が計算されますが、運用担当者によって全額が無償にされています。",
  "usage.billingLifecycleUnknown":
    "請求の状態は {reason} です。請求ポータルを使用するか、{support}ください。",
  "usage.billingNoDeadline": "期限は報告されていません",
  "usage.billingOff": "オフ",
  "usage.billingAddPayment": "お支払い方法を追加",
  "usage.billingUpdatePayment": "お支払い方法を更新",
  "usage.billingAddPaymentTest": "テスト用のお支払い方法を追加",
  "usage.billingUpdatePaymentTest": "テスト用のお支払い方法を更新",
  "usage.billingOpenPortal": "請求ポータルを開く",
  "usage.billingHostedNote":
    "お支払いの詳細は、Stripe がホストするページでのみ入力されます。bex が Stripe のサーバーキーをブラウザーに送信することはありません。",
  "usage.billingUnavailable":
    "現在、請求の詳細を利用できません。しばらくしてからもう一度お試しください。",
  "usage.billingCheckoutError":
    "Stripe Checkout を開けませんでした。もう一度お試しください。",
  "usage.billingPortalError":
    "Stripe の請求ポータルを開けませんでした。もう一度お試しください。",
  "usage.paymentRequiredTitle": "続行するにはお支払い方法を追加してください",
  "usage.paymentRequiredDescription":
    "この操作にはお支払い方法が必要です。新しいタブで Stripe Checkout を完了してください。準備ができると、操作は自動的に再開されます。",
  "usage.paymentRequiredRetrying":
    "お支払い方法が見つかりました。操作を再試行しています…",
  "usage.paymentRequiredCancel": "キャンセル",
  "usage.planTitle": "プラン",
  "usage.planChange": "プランを変更",
  "usage.paymentMethodTitle": "お支払い方法",
  "usage.paymentMethodCard": "{brand}（末尾 {last4}）",
  "usage.paymentMethodOnFile": "お支払い方法が登録されています",
  "usage.paymentMethodNone": "お支払い方法がありません",
  "usage.paymentMethodRemove": "カードを削除",
  "usage.paymentMethodRemoveCharges":
    "未請求の使用量は先にこのカードへ請求されます。その後、登録済みのお支払い方法はすべて削除されます。",
  "usage.paymentMethodRemoveWait": "{date} から再びカードを追加できます。",
  "usage.paymentMethodRemoveConfirm":
    "カードを削除すると、{date} を過ぎるまで有料のサービスと機能を作成・復元できないことを理解しました",
  "usage.paymentMethodRemoveInUse":
    "ワークスペースに稼働中の有料サービスがある間は、有効なカードが必要です。カードを削除するには、有料サービスをダウングレード、一時停止、または削除してください。",
  "usage.paymentMethodRemoveInUsePlan":
    "カードを削除するには、このワークスペースを Hobby プランに変更してください。",
  "usage.paymentMethodRemoveInUseStorage":
    "ディスク、Postgres データベース、Key Value インスタンスは、一時停止中でもカードが必要です。代わりに削除してください。",
  "usage.paymentMethodRemoveError":
    "カードを削除できませんでした。もう一度お試しください。",
  "usage.paymentMethodRemoved":
    "カードを削除しました。{date} から別のカードを追加できます。",
  "usage.paymentMethodLocked":
    "このワークスペースのカードは削除されました。{date} からお支払い方法を追加できます。",
  "usage.billedKind.service": "サービス",
  "usage.billedKind.disk": "ディスク",
  "usage.billedKind.postgres": "Postgres",
  "usage.billedKind.key_value": "Key Value",
  "usage.billedKind.custom_domains": "カスタムドメイン",
  "usage.billedKind.workspace_plan": "ワークスペースプラン",
  "usage.billedKind.sandbox": "サンドボックス",
  "usage.billedKind.sandbox_snapshot": "サンドボックスのスナップショット",
  "usage.billedKind.agent_session": "エージェントセッション",
  "usage.billingEmailTitle": "請求先メールアドレス",
  "usage.billingEmailDescription":
    "このワークスペースの請求に関するお知らせはこのアドレスに届き、請求書もこのアドレス宛てになります。",
  "usage.billingEmailHobbyNote":
    "Hobby ワークスペースではオーナーのアカウントのメールアドレスを使います。別の請求先メールアドレスは Pro 以上で設定できます。",
  "usage.billingEmailNone": "請求先メールアドレスがありません",
  "usage.billingEmailUnreadable":
    "請求先メールアドレスを読み込めませんでした。",
  "usage.billingEmailEdit": "編集",
  "usage.billingEmailDialogTitle": "請求先メールアドレスを編集",
  "usage.billingEmailDialogDescription":
    "請求に関するお知らせは、ワークスペースの管理者それぞれのアドレスにも届きます。",
  "usage.billingEmailLabel": "メールアドレス",
  "usage.billingEmailSave": "保存",
  "usage.billingEmailSaved": "請求先メールアドレスを {email} に設定しました",
  "usage.billingEmailError": "請求先メールアドレスを更新できませんでした",
  "usage.billingInfoTitle": "請求先情報",
  "usage.billingInfoDescription":
    "すべての請求書に記載される会社名、住所、VAT 番号または税番号です。",
  "usage.billingInfoBillTo": "請求先",
  "usage.billingInfoCompanyName": "会社名",
  "usage.billingInfoAddress": "住所",
  "usage.billingInfoTaxId": "税番号",
  "usage.billingInfoNotSet": "未設定",
  "usage.billingInfoUnreadable": "請求先情報を読み込めませんでした。",
  "usage.billingInfoCustomerNotReady":
    "先にお支払い方法を追加してください。請求先情報はお支払い方法とあわせて保存されます。",
  "usage.billingInfoAdd": "請求先情報を追加",
  "usage.billingInfoEdit": "編集",
  "usage.billingInfoDialogTitle": "請求先情報",
  "usage.billingInfoDialogDescription":
    "会社名、住所、VAT 番号などの追加の請求先情報です。今後のすべての請求書に記載されます。",
  "usage.billingInfoCompanyNameHint":
    "空欄の場合、請求書にはワークスペース名が記載されます。",
  "usage.billingInfoCountry": "国または地域",
  "usage.billingInfoCountryPlaceholder": "国または地域を選択",
  "usage.billingInfoNoCountry": "国または地域なし",
  "usage.billingInfoCountryRequired": "国または地域を選択してください",
  "usage.billingInfoLine1": "住所 1",
  "usage.billingInfoLine2": "住所 2",
  "usage.billingInfoCity": "市区町村",
  "usage.billingInfoState": "都道府県 / 州 / 地域",
  "usage.billingInfoPostalCode": "郵便番号",
  "usage.billingInfoTaxIdType": "税番号の種類",
  "usage.billingInfoSave": "保存",
  "usage.billingInfoSaved":
    "請求先情報を保存しました。今後の請求書は {name} 宛てになります。",
  "usage.billingInfoError": "請求先情報を保存できませんでした",
  "usage.includedUsageTitle": "含まれる使用量",
  "usage.includedUsageDescription":
    "このワークスペースのプランに含まれる内容と、その使用状況です。",
  "usage.chargesTitle": "料金",
  "usage.chargesDescriptionEstimate":
    "今期これまでに発生した料金を、bex の料金表に基づいて算出したものです。請求書ではなく、見積もりです。",
  "usage.chargesDescriptionInvoiced":
    "今期これまでに発生した料金を、Stripe が算出したものです。",
  "usage.amountDueAfterCredits": "クレジット適用後の請求額",
  "usage.chargesEmpty": "この期間の使用量はありません。",
  "usage.coveragePartial": "一部のデータのみ",
  "usage.coveragePartialLead":
    "この見積もりは、実際の使用量より少なくなっている可能性があります。",
  "usage.coveragePartialThrough": "計測済みの範囲: {through} まで。",
  "usage.coveragePartialSources": "計測が低下しているソース: {sources}。",
  "usage.expandAll": "すべて展開",
  "usage.collapseAll": "すべて折りたたむ",
  "usage.totalToDate": "今月これまでの合計",
  "usage.totalForPeriod": "期間の合計",
  "usage.totalBillingPeriodWindow": "今回の請求期間の合計（{start} – {end}）",
  "usage.totalBillingPeriod": "今回の請求期間の合計",
  "usage.breakdownMonthToDate": "上記の内訳: {month} のこれまで",
  "usage.projectedTotal": "{month} の予測合計",
  "usage.projectedTotalBillingPeriod": "今回の請求期間の予測",
  "usage.chargeFree": "含まれる",
  "usage.resourceDeleted": "（削除済み）",
  "usage.categoryServices": "サービス",
  "usage.categoryPostgres": "Postgres",
  "usage.categoryKeyValue": "Key Value",
  "usage.categoryObjectStorage": "オブジェクトストレージ",
  "usage.categoryAgentSessions": "エージェントセッション",
  "usage.chargeDisk": "ディスク",
  "usage.chargeAgentModelCost": "モデルの使用量",
  "usage.chargeAgentModelRate": "プロバイダー原価 + 30%",
  "usage.chargeAgentModelInputTokens": "入力トークン",
  "usage.chargeAgentModelOutputTokens": "出力トークン",
  "usage.chargeAgentModelCacheReadTokens": "キャッシュ読み取りトークン",
  "usage.chargeAgentModelCacheWriteTokens": "キャッシュ書き込みトークン",
  "usage.categorySandboxes": "サンドボックス",
  "usage.chargeCompute": "コンピュート",
  "usage.chargeCronCompute": "Cron Job コンピュート",
  "usage.chargeBandwidth": "帯域幅",
  "usage.chargeBuild": "ビルド時間",
  "usage.chargeStorage": "ストレージ",
  "usage.chargeStorageUsed": "使用中のストレージ",
  "usage.chargeStorageCapacityUnbilled": "ストレージ（まだ課金されません）",
  "usage.chargeSandboxCompute": "サンドボックスのコンピュート",
  "usage.chargeSandboxMemory": "サンドボックスのメモリ",
  "usage.chargeSandboxMemoryUnbilled":
    "サンドボックスのメモリ（コンピュートに含まれる）",
  "usage.chargeSandboxCpu": "サンドボックスの CPU",
  "usage.chargeSandboxCpuUnbilled":
    "サンドボックスの CPU（コンピュートに含まれる）",
  "usage.sandboxUsageBilledFromNote":
    "{date} UTC 以降、実行中のサンドボックスは使用した CPU と割り当てられたメモリに対して課金されます。それ以前の利用はサンドボックスのコンピュートとして課金されました。",
  "usage.agentSandboxUsageBilledFromNote":
    "エージェントセッションのサンドボックスは {date} UTC からこの方式で課金されます。それ以前の利用はサンドボックスのコンピュートとして課金されます。",
  "usage.storageCapacityBilledFromNote":
    "{date} UTC から、Postgres データベースは保有するストレージ容量に対して課金され（Render と同様）、使用中のストレージは $0 で表示されます。Key Value のストレージは課金されません。それ以前は、どちらも使用したストレージに対して課金されました。",
  "usage.chargeSandboxSnapshotStorage":
    "サンドボックスのスナップショットストレージ",
  "usage.chargeObjectStorage": "ストレージ",
  "usage.chargeObjectStorageIngress": "インバウンド帯域幅",
  "usage.chargeObjectStorageEgress": "アウトバウンド帯域幅",
  "usage.creditsTotalLabel": "合計残高",
  "usage.invoiceHistoryTitle": "請求書の履歴",
  "usage.invoiceHistoryDescription": "確定済みの請求書です。",
  "usage.invoiceKindAgentModelCharge": "エージェントモデルの料金",
  "usage.invoiceActionsMenu": "{period}の請求書の操作",
  "usage.invoicePayNow": "今すぐ支払う",
  "usage.invoiceDownloadPdf": "PDFをダウンロード",
  "usage.invoiceStatusOpen": "未払い",
  "usage.invoiceStatusPaid": "支払い済み",
  "usage.invoiceStatusVoid": "無効",
  "usage.invoiceStatusUncollectible": "回収不能",
  "usage.invoiceHistoryChargesNote":
    "月中に発生したエージェントモデルの料金は、その月の請求書から差し引かれます。",
  "usage.creditsAppliedLine": "適用されたクレジット −{applied} → 請求額 {due}",
  "usage.chargesDescriptionPending":
    "今期これまでに発生した料金を、bex の料金表に基づいて算出したものです。",
  "usage.paymentMethodRejectedPrepaid":
    "プリペイドカードは使用できません。クレジットカードまたはデビットカードを追加してください。",
  "usage.paymentMethodRejectedUnpaidBalance":
    "このカードには未払いの残高があります。別のカードを追加してください。",
  "usage.paymentMethodRejectedPrepaidKept":
    "最後に追加したカードはプリペイドカードのため使用できませんでした。登録済みのお支払い方法は変わっていません。",
  "usage.paymentMethodRejectedUnpaidBalanceKept":
    "最後に追加したカードには未払いの残高があるため使用できませんでした。登録済みのお支払い方法は変わっていません。",
  "usage.agentModelTitle": "エージェントモデル",
  "usage.agentModelPricing": "モデルプロバイダーの原価 + 30% で課金されます。",
  "usage.agentModelStopped":
    "停止したターンは、すでに生成された分が課金されます。",
  "usage.agentModelEstimated_other":
    "停止したリクエスト {count} 件の推定額 {amount} を含みます",
  "usage.agentModelMonthToDate": "今月これまで",
  "usage.agentModelPeriodTotal": "月の合計",
  "usage.agentModelBreakdown_other": "モデル別の内訳（{count} モデル）",
  "usage.agentModelEmpty": "この期間のエージェントモデルの使用量はありません。",
  "usage.lessThanAmount": "<{amount}",
  "usage.pipelineMinutesExceeded":
    "支出上限で指定された{minutes}の上限をすべて使い切りました。{learnMore}。",
  "usage.pipelineMinutesLink": "パイプライン時間",
  "usage.pipelineMinutesLearnMore": "詳細を見る",
  "usage.invoicePageTitle": "請求書",
  "usage.usagePageTitle": "使用量",
  "usage.pendingInvoicePageTitle": "未確定の請求書",
  "usage.invoiceForPeriodTitle": "{period} の請求書",
  "usage.usageForPeriodTitle": "{period} の使用量",
  "usage.invoiceDownloadButton": "ダウンロード",
  "usage.invoiceDownloadCsv": "CSV でダウンロード",
  "usage.invoiceDownloadPdfMenu": "PDF でダウンロード",
  "usage.unpaidInvoiceBannerTitle": "未払いの請求書",
  "usage.unpaidInvoiceBannerBody": "{period} の請求書が期限を過ぎています。",
  "usage.unpaidInvoicePayAction": "請求書を支払う",
  "usage.noInvoiceForPeriod": "{period} の請求書はありません。",
  "usage.noUsageForPeriod": "{period} の使用量はありません。",
  "usage.invoiceHistoryAction": "請求履歴",
  "usage.pendingInvoiceEntity": "未確定の請求書",
  "usage.invoiceSubtotal": "小計",
  "usage.invoiceCreditsApplied": "適用クレジット",
  "usage.invoiceTotal": "合計",
  "usage.invoiceBreakdownMonthTotal": "従量内訳（{period}）",
  "usage.invoiceSummaryDescription":
    "{start} から {end} までの確定済み請求書です。",
  "usage.invoiceSummaryDescriptionNoRange": "確定済み請求書の概要です。",
};

export default jaUsage;
