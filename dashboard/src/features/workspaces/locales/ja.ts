const jaWorkspaces: Record<string, string> = {
  "workspaces.idCopied": "ワークスペース ID をコピーしました",
  "workspaces.idCopyFailed": "ワークスペース ID をコピーできませんでした",
  "workspaces.switcherEmpty": "ワークスペースを選択",
  "workspaces.switcherLabel": "ワークスペース",
  "workspaces.switcherBilling": "請求",
  "workspaces.switcherSettings": "ワークスペース設定",
  "workspaces.switcherNew": "+ 新規ワークスペース",
  "workspaces.newTitle": "新規ワークスペース",
  "workspaces.planPickerLabel": "プラン",
  "workspaces.planHobbyName": "Hobby",
  "workspaces.planHobbyBilling": "$0/月",
  "workspaces.planHobbyDescription": "はじめて使う個人向けです。",
  "workspaces.planHobbyBulletMembers": "メンバー 1 人",
  "workspaces.planHobbyBulletServices": "サービス最大 25 件",
  "workspaces.planHobbyBulletWorkspaces":
    "ユーザーあたり Hobby ワークスペース 5 つ",
  "workspaces.planProName": "Pro",
  "workspaces.planProBilling": "$17.50/月",
  "workspaces.planProDescription": "一緒にリリースする小規模チーム向けです。",
  "workspaces.planProBulletMembers": "メンバー数無制限",
  "workspaces.planProBulletServices": "サービス数無制限",
  "workspaces.planScaleName": "Scale",
  "workspaces.planScaleBilling": "組織ごとに $349.30/月",
  "workspaces.planScaleDescription":
    "追加のロールが必要な成長中のチーム向けです。",
  "workspaces.planScaleBulletMembers": "メンバー数無制限",
  "workspaces.planScaleBulletServices": "サービス数無制限",
  "workspaces.planScaleBulletRoles":
    "追加のロール（コントリビューター、閲覧者、請求担当）",
  "workspaces.planEnterpriseName": "Enterprise",
  "workspaces.planEnterpriseBilling": "組織ごとの個別契約",
  "workspaces.planEnterpriseDescription":
    "カスタムの上限とサポートを提供します。",
  "workspaces.planEnterpriseBulletLimits": "カスタムの上限",
  "workspaces.planEnterpriseBulletSupport": "カスタムのサポート",
  "workspaces.planSelect": "プランを選択",
  "workspaces.planSelected": "選択中のプラン",
  "workspaces.planUsageBillingNote":
    "サービスとデータストアの使用料は、リソースのティアごとに別途請求されます。",
  "workspaces.createTitle": "ワークスペースを作成",
  "workspaces.createDescription":
    "詳細、請求先、プラン、お支払い方法を選択してください。",
  "workspaces.detailsTitle": "ワークスペースの詳細",
  "workspaces.billingEmail": "請求先メールアドレス",
  "workspaces.billingEmailHelp":
    "このワークスペースの領収書と請求に関するお知らせが送信されます。",
  "workspaces.billingEmailHobbyHelp":
    "Hobby ワークスペースの請求先メールアドレスは、アカウントのメールアドレスです。",
  "workspaces.billingEmailError":
    "有効な請求先メールアドレスを入力してください。",
  "workspaces.fieldSlug": "ワークスペースのスラッグ",
  "workspaces.fieldSlugHelp":
    "CLI と API で使用する一意のキーです。小文字の英字、数字、ハイフンを 1～30 文字で指定します。",
  "workspaces.fieldSlugError":
    "小文字の英字、数字、ハイフンのみを 1～30 文字で指定してください。先頭と末尾にハイフンは使用できません。",
  "workspaces.paymentTitle": "お支払い方法",
  "workspaces.paymentDescription":
    "請求はワークスペースごとに独立しています。このお支払い方法は、新しいワークスペースにのみ適用されます。",
  "workspaces.paymentRequired":
    "このワークスペースにはお支払い方法が必要です。",
  "workspaces.paymentOptional":
    "今すぐお支払い方法を追加するか、追加せずに続行してください。",
  "workspaces.paymentSelfHosted":
    "このセルフホスト環境では、支払いの回収は無効になっています。",
  "workspaces.paymentAdd": "お支払い方法を追加",
  "workspaces.paymentSave": "お支払い方法を保存",
  "workspaces.paymentAdded": "このワークスペースのお支払い方法を確認しました。",
  "workspaces.paymentError":
    "そのお支払い方法を確認できませんでした。もう一度お試しください。",
  "workspaces.fieldName": "名前",
  "workspaces.fieldDisplayNamePlaceholder": "例: Acme Staging",
  "workspaces.fieldNamePlaceholder": "例: acme-staging",
  "workspaces.fieldNameError":
    "改行を含まない、1～100 文字の名前を入力してください。",
  "workspaces.fieldPlan": "プラン",
  "workspaces.createErrorTitle": "ワークスペースを作成できませんでした",
  "workspaces.createCancel": "キャンセル",
  "workspaces.createCancelError":
    "ワークスペースの作成をキャンセルできませんでした。もう一度お試しください。",
  "workspaces.createSubmit": "ワークスペースを作成",
  "workspaces.createSuccess": "{name} を作成しました",
  "workspaces.createError": "ワークスペースを作成できませんでした",
  "workspaces.creationLoadError":
    "ワークスペースのセットアップを読み込めませんでした。ページを更新してもう一度お試しください。",
  "workspaces.settingsTitle": "ワークスペース設定",
  "workspaces.settingsDescription":
    "このワークスペースの名前を変更したり、プランとメタデータを確認したりできます。",
  "workspaces.settingsEmpty": "ワークスペースが選択されていません。",
  "workspaces.settingsNavigation": "設定のセクション",
  "workspaces.fieldEmail": "メール",
  "workspaces.fieldEmailHelp":
    "システム通知など、ワークスペースの最新情報を受け取るメールアドレス。",
  "workspaces.fieldEmailVerified":
    "通知は、ワークスペースのメンバーが確認済みのアドレスにのみ届きます。",
  "workspaces.emailNoPermission":
    "ワークスペースのメールを変更できるのはワークスペース管理者のみです。",
  "workspaces.emailSaved": "ワークスペースのメールを {email} に設定しました",
  "workspaces.emailError": "ワークスペースのメールを更新できませんでした",
  "workspaces.emailUnreadable":
    "ワークスペースのメールを読み込めませんでした。",
  "workspaces.renameSubmit": "保存",
  "workspaces.renameErrorTitle": "ワークスペースの名前を変更できませんでした",
  "workspaces.renameSuccess": "名前を {name} に変更しました",
  "workspaces.renameError": "ワークスペースの名前を変更できませんでした",
  "workspaces.fieldId": "ワークスペース ID",
  "workspaces.fieldCreatedAt": "作成日",
  "workspaces.dangerZoneTitle": "危険な操作",
  "workspaces.dangerZoneDescription":
    "ワークスペースのすべてのリソースとデータが削除されます。すべてのサービス、データストア、環境変数が失われます。この操作は元に戻せません。",
  "workspaces.deleteConfirmLabel":
    "確認のため、下に {phrase} と入力してください。",
  "workspaces.deleteErrorTitle": "ワークスペースを削除できませんでした",
  "workspaces.deleteSubmit": "ワークスペースを削除",
  "workspaces.deleteNoPermission":
    "このワークスペースを削除できるのはワークスペース管理者だけです。",
  "workspaces.deletePrimaryWorkspace":
    "組織のプライマリワークスペースは削除できません。先にダウングレードしてください。",
  "workspaces.deleteOnlyWorkspace":
    "唯一のワークスペースは削除できません。アカウントを削除する場合は、アカウント設定に移動してください。",
  "workspaces.deleteSuccess": "{name} を削除しました",
  "workspaces.deleteError": "ワークスペースを削除できませんでした",
  "workspaces.changePlanTrigger": "プランを変更",
  "workspaces.generalTitle": "一般",
  "workspaces.networkAccessTitle": "ネットワークアクセス",
  "workspaces.networkAccessDescription":
    "bex でホストされているインフラストラクチャのネットワークアクセスを管理します。",
  "workspaces.networkAccessReadDocs": "ドキュメントを読む",
  "workspaces.ipRulesTitle": "インバウンド IP ルール",
  "workspaces.ipRulesDescription":
    "このワークスペース内のすべての Web Service、Static Site、Postgres データベース、Key Value インスタンスにアクセスできる IP アドレスを選択します。これらのルールは環境やサービスのルールに加えて適用されるため、送信元は各レベルで許可されている必要があります。Private Service、Background Worker、Cron Job は対象外です。",
  "workspaces.ipRulesHint":
    "CIDR ブロック（例: 203.0.113.0/24）を入力して「送信元を追加」を押してください。ルールがない場合、すべてのインバウンドトラフィックがブロックされます。0.0.0.0/0 と ::/0 は、すべての IPv4 と IPv6 の送信元を許可します。",
  "workspaces.ipRulesBlocked":
    "ルールなし: このワークスペースのサービスとデータストアへのすべてのインバウンドトラフィックがブロックされています。すべての送信元を許可するには、0.0.0.0/0 と ::/0 を追加してください。",
  "workspaces.ipRulesOpen": "すべての送信元 IP に開放",
  "workspaces.ipRulesScalePlanOnly":
    "ワークスペースのインバウンド IP ルールには、Scale プラン以上が必要です。すでに設定されているルールは引き続き適用され、すべて許可にリセットできます。",
  "workspaces.ipRulesAdminOnly":
    "これらのルールを変更できるのは、ワークスペースの管理者のみです。",
  "workspaces.ipRulesPlanRefused":
    "このワークスペースのプランには、インバウンド IP ルールが含まれていません。トラフィックを制限するには、Scale 以上にアップグレードしてください。ルールをすべて許可にリセットすることは、いつでもできます。",
  "workspaces.ipRulesUnreadable":
    "このワークスペースのインバウンド IP ルールを読み込めませんでした。",
  "workspaces.ipRulesResetAllowAll": "すべて許可にリセット",
  "workspaces.ipRulesCIDR": "新しい CIDR ブロック",
  "workspaces.ipRulesCIDRRule": "ルール {number} の CIDR ブロック",
  "workspaces.ipRulesDescriptionLabel": "新しいルールの説明",
  "workspaces.ipRulesDescriptionRule": "ルール {number} の説明",
  "workspaces.ipRulesDescriptionPlaceholder": "説明（任意）",
  "workspaces.ipRulesAdd": "送信元を追加",
  "workspaces.ipRulesCancel": "キャンセル",
  "workspaces.ipRulesSave": "ルールを保存",
  "workspaces.ipRulesInvalid":
    "重複しない、有効な IPv4 または IPv6 の CIDR ブロックを入力してください。",
  "workspaces.ipRulesRemove": "{cidr} を削除",
  "workspaces.ipRulesMoveUp": "{cidr} を上に移動",
  "workspaces.ipRulesMoveDown": "{cidr} を下に移動",
  "workspaces.ipRulesSaved": "インバウンド IP ルールを保存しました",
  "workspaces.ipRulesSaveErrorTitle":
    "インバウンド IP ルールを保存できませんでした",
  "workspaces.ipRulesSaveError":
    "インバウンド IP ルールを保存できませんでした。もう一度お試しください。",
  "workspaces.twoFactorTitle": "二要素認証",
  "workspaces.twoFactorDescription":
    "二要素認証（2FA）が有効でないメンバーは、有効にするまでこのワークスペースのリソースや設定にアクセスできません。その間は、API キーと SSH キーもブロックされます。",
  "workspaces.twoFactorSwitchLabel": "二要素認証（2FA）を必須にする",
  "workspaces.loginRequirementStatusRequired": "必須",
  "workspaces.loginRequirementStatusNotRequired": "必須ではない",
  "workspaces.loginRequirementAdminOnly":
    "この設定を変更できるのはワークスペースの管理者のみです。",
  "workspaces.twoFactorProPlanOnly":
    "二要素認証の強制には、Pro プラン以上が必要です。すでに強制しているワークスペースは、管理者がオフにするまで引き続き適用されます。",
  "workspaces.twoFactorErrorTitle": "二要素認証の設定を変更できませんでした",
  "workspaces.twoFactorError":
    "二要素認証の設定を変更できませんでした。もう一度お試しください。",
  "workspaces.twoFactorUnenforceError":
    "申し訳ありません。このチームの二要素認証の必須設定を解除できませんでした。もう一度お試しください。",
  "workspaces.twoFactorErrorUnavailable":
    "この環境では二要素認証の強制を利用できないため、有効にできません。",
  "workspaces.googleLoginTitle": "Google ログイン",
  "workspaces.googleLoginDescription":
    "bex のメールアドレスの Google アカウントでログインしていないメンバーは、このワークスペースのリソースや設定にアクセスできません。ほかの方法でログインしているときに作成された API キーと SSH キーもブロックされます。",
  "workspaces.googleLoginSwitchLabel": "Google ログインを必須にする",
  "workspaces.googleLoginProPlanOnly":
    "Google ログインの強制には、Pro プラン以上が必要です。すでに強制しているワークスペースは、管理者がオフにするまで引き続き適用されます。",
  "workspaces.googleLoginErrorTitle":
    "Google ログインの設定を変更できませんでした",
  "workspaces.googleLoginError":
    "Google ログインの設定を変更できませんでした。もう一度お試しください。",
  "workspaces.googleLoginUnenforceError":
    "Google ログインの必須設定を解除できませんでした。もう一度お試しください。",
  "workspaces.googleLoginErrorUnavailable":
    "この環境では Google ログインの強制を利用できないため、有効にできません。",
  "workspaces.googleLoginSignIn": "Google でログイン",
  "workspaces.googleLoginSignInError":
    "Google でのログインを開始できませんでした。もう一度お試しください。",
  "workspaces.loginPreconditionTitleTwoFactor":
    "二要素認証が有効になっていません",
  "workspaces.loginPreconditionBodyTwoFactor":
    "自分の二要素認証を有効にするまで、チームに二要素認証を必須にすることはできません。",
  "workspaces.loginPreconditionActionTwoFactor": "設定に移動",
  "workspaces.loginPreconditionTitleGoogleLogin":
    "Google でログインしていません",
  "workspaces.loginPreconditionBodyGoogleLogin":
    "Google でログインするまで、チームにシングルサインオンを必須にすることはできません。",
  "workspaces.loginEnforceTitleTwoFactor":
    "チーム全体での二要素認証の必須化を確認",
  "workspaces.loginEnforceTitleGoogleLogin":
    "チーム全体での Google によるシングルサインオンの必須化を確認",
  "workspaces.loginEnforceLoseTwoFactor":
    "二要素認証を有効にしていないメンバーは、ワークスペースとそのリソースへの{loseAccess}。",
  "workspaces.loginEnforceLoseGoogleLogin":
    "Google でログインしていないメンバーは、ワークスペースとそのリソースへの{loseAccess}。",
  "workspaces.loginEnforceLoseAccess": "アクセスを失います",
  "workspaces.loginEnforceForwardTwoFactor":
    "今後、メンバーはこのチームとそのリソースにアクセスするために二要素認証を有効にする必要があります。",
  "workspaces.loginEnforceForwardGoogleLogin":
    "今後、メンバーはこのチームとそのリソースにアクセスするために Google でログインする必要があります。",
  "workspaces.loginEnforceLosing_other":
    "{count} 人のメンバーがこのワークスペースへのアクセスを失います",
  "workspaces.loginEnforceErrorTwoFactor":
    "申し訳ありません。このチームに二要素認証を必須にできませんでした。もう一度お試しください。",
  "workspaces.loginEnforceErrorGoogleLogin":
    "申し訳ありません。このチームに Google によるシングルサインオンを必須にできませんでした。もう一度お試しください。",
  "workspaces.loginEnforceAction": "確認して必須にする",
  "workspaces.loginImpactRegionLabel": "アクセスできなくなるユーザー",
  "workspaces.loginImpactChecking":
    "アクセスできなくなるユーザーを確認しています…",
  "workspaces.loginImpactError":
    "アクセスできなくなるユーザーを確認できませんでした。このまま有効にすることもできます。",
  "workspaces.loginImpactNobody":
    "アクセスできなくなる人はいません。すべてのメンバーがこの要件を満たしており、使用できなくなる API キーや SSH キーもありません。",
  "workspaces.loginImpactMembersTwoFactor":
    "一覧の各メンバーは、二要素認証を有効にするまでアクセスできなくなります。一覧の各 API キーと SSH キーは、所有者が有効にするまで使用できなくなります。",
  "workspaces.loginImpactMembersGoogleLogin":
    "一覧の各メンバーは、bex のメールアドレスの Google アカウントでログインするまでアクセスできなくなります。一覧の各 API キーと SSH キーは使用できなくなります。所有者は Google でログインしてから新しいキーを作成できます。",
  "workspaces.loginImpactLosesAccess": "アクセス不可",
  "workspaces.loginImpactKeepsAccess": "アクセス可",
  "workspaces.loginImpactApiKey": "API キー {name}",
  "workspaces.loginImpactApiKeyInWorkspace": "{workspace} の API キー {name}",
  "workspaces.loginImpactSshKey": "SSH キー {name}",
  "workspaces.loginImpactUnattributed":
    "作成者の記録がない API キー、または作成者がメンバーでなくなった API キーは使用できなくなります：",
  "workspaces.loginImpactGoogleSessions":
    "要件を満たしていても、現在ほかの方法でログインしているメンバーは、Google でログインするよう求められます。",
  "workspaces.loginNoticeMembers_other": "{count} 人のメンバー",
  "workspaces.loginNoticeTwoFactor_other":
    "チームの{members}がまだ二要素認証を有効にしていません。",
  "workspaces.loginNoticeGoogleLogin_other":
    "チームの{members}がまだ Google でログインしていません。",
  "workspaces.loginNoticeViewMembers_other": "メンバーを表示",
  "workspaces.loginNoticeAllMembers": "すべてのメンバー",
  "workspaces.loginNoticeAllTwoFactor":
    "チームの{members}が二要素認証を有効にしています！",
  "workspaces.loginNoticeAllGoogleLogin":
    "チームの{members}が Google でログインしています！",
  "workspaces.loginMembersTitleTwoFactor": "二要素認証を使用していないメンバー",
  "workspaces.loginMembersTitleGoogleLogin":
    "Google でログインしていないメンバー",
  "workspaces.loginMembersDescription_other":
    "一覧のメンバーは現在、このチームワークスペースとそのリソースへのアクセスが禁止されています。",
  "workspaces.twoFactorRemindTitle_other":
    "2FA を有効にするようリマインドしますか？",
  "workspaces.twoFactorRemindBody_other": "メールでリマインダーを送信します。",
  "workspaces.twoFactorRemindAction_other": "リマインダーを送信",
  "workspaces.twoFactorRemindError":
    "申し訳ありません。これらのチームメンバーにリマインダーを送信できませんでした。もう一度お試しください。",
  "workspaces.twoFactorRemindSentToast":
    "二要素認証を使用していないメンバーにリマインダーメールを送信しました！",
  "workspaces.twoFactorRemindLimitTitle": "リマインダーの上限に達しました！",
  "workspaces.twoFactorRemindLimitBody":
    "本日はすでにリマインダーを送信しています。明日またリマインダーを送信できます。",
  "workspaces.twoFactorConfirmReminder_other":
    "一覧のメンバーに 2FA を有効にするリマインダーが送信されます。",
  "workspaces.overlappingDeployPolicyTitle": "重複デプロイポリシー",
  "workspaces.overlappingDeployPolicyDescription":
    "サービスのデプロイが進行中に、同じサービスの別のデプロイがトリガーされたときの動作を選択します。",
  "workspaces.overlappingDeployPolicyWait": "待機",
  "workspaces.overlappingDeployPolicyWaitDescription":
    "進行中のデプロイの完了を待ち、その後、最後にトリガーされたデプロイにそのまま進みます。",
  "workspaces.overlappingDeployPolicyOverride": "上書き",
  "workspaces.overlappingDeployPolicyOverrideDescription":
    "進行中のデプロイをただちにキャンセルし、新しいデプロイを開始します。",
  "workspaces.overlappingDeployPolicySave": "保存",
  "workspaces.overlappingDeployPolicySaving": "保存中…",
  "workspaces.overlappingDeployPolicySaved":
    "重複デプロイポリシーを保存しました",
  "workspaces.overlappingDeployPolicyError":
    "重複デプロイポリシーを保存できませんでした。もう一度お試しください。",
  "workspaces.overlappingDeployPolicyAdminOnly":
    "このポリシーを変更できるのはワークスペースの管理者のみです。",
  "workspaces.orgDowngradePersonRole": "{person}（{role}）",
  "workspaces.orgDowngradeIpRuleWorkspace": "このワークスペース",
  "workspaces.orgDowngradeIpRuleEnvironment": "環境 {name}",
  "workspaces.orgDowngradeIpRuleService": "サービス {name}",
  "workspaces.orgPlanOnPrimaryError":
    "このワークスペースのプランは組織のプランです。組織のプライマリワークスペースで変更してください。",
  "workspaces.orgPlanSecondaryNote":
    "組織のプランに含まれています。プランと請求は組織のプライマリワークスペースで管理されます。",
  "workspaces.orgPlanPrimarySettingsLink": "プライマリワークスペースへ移動",
  "workspaces.orgPlanPrimaryBillingLink":
    "プライマリワークスペースの請求へ移動",
  "workspaces.privacyTitle": "ワークスペースの公開設定",
  "workspaces.privacyDescription":
    "組織内の誰がこのワークスペースに参加できるかを選択します。",
  "workspaces.privacyPublic": "公開",
  "workspaces.privacyPublicDescription":
    "組織のメンバーなら誰でも、自分でこのワークスペースに参加できます。",
  "workspaces.privacyInviteOnly": "招待制",
  "workspaces.privacyInviteOnlyDescription":
    "このワークスペースに招待できるのはワークスペースの管理者のみです。",
  "workspaces.privacySave": "保存",
  "workspaces.privacySaving": "保存中…",
  "workspaces.privacySaved": "ワークスペースの公開設定を保存しました",
  "workspaces.privacyError":
    "ワークスペースの公開設定を保存できませんでした。もう一度お試しください。",
  "workspaces.loginRequirementRequiredByOrganization":
    "{organization} のすべてのワークスペースで必須です。",
  "workspaces.loginRequirementOrganizationSettingsLink": "組織の設定で変更する",
  "workspaces.loginMethodRequiredByOrganization":
    "{organization} ではすべてのワークスペースで、ログイン方法として{methods}が必須です。",
  "workspaces.loginMethodRequiredTitle":
    "このチームにアクセスするには{methods}でログインしてください",
  "workspaces.loginMethodRequiredBody":
    "このチームでは{methods}でのログインが必要です。正しい方法でログインするまで、このチームにはアクセスできません。",
  "workspaces.requiredDialogSettings": "設定に移動",
  "workspaces.loginMethodRequiredSignOut": "ログアウトして再度ログイン",
  "workspaces.twoFactorRequiredTitle":
    "このチームにアクセスするには二要素認証を有効にしてください",
  "workspaces.twoFactorRequiredBody":
    "このチームでは二要素認証が必要です。個人アカウントで有効にするまで、このチームにはアクセスできません。",
  "workspaces.twoFactorSetupTitle": "アカウントの二要素認証を設定しましょう",
  "workspaces.twoFactorSetupBodyOne":
    "所属するチームで二要素認証が必須になりました。2FAを有効にするまで、このチームとそのリソースにはアクセスできません。",
  "workspaces.twoFactorSetupBodyMany":
    "所属する複数のチームで二要素認証が必須になりました。2FAを有効にするまで、これらのチームとそのリソースにはアクセスできません。",
  "workspaces.loginMethodNamePassword": "メールアドレスとパスワード",
  "workspaces.loginMethodNameGoogle": "Google",
  "workspaces.updatePlanPageTitle": "プランを変更",
  "workspaces.updatePlanTitle": "{name} のプランを変更",
  "workspaces.updatePlanConfirmTitle": "{name} のプランを変更",
  "workspaces.updatePlanBack": "戻る",
  "workspaces.updatePlanSelectTitle": "プランを選択",
  "workspaces.updatePlanCompare": "プランの詳細や比較は{link}をご覧ください。",
  "workspaces.updatePlanPricingLink": "料金ページ",
  "workspaces.updatePlanPaymentTitle": "お支払い方法",
  "workspaces.updatePlanCardRequired":
    "このワークスペースプランでは、有料サービスとコンピュートのためにカードが必要です。",
  "workspaces.updatePlanHowBillingWorks": "請求の仕組み",
  "workspaces.updatePlanWorkspaceBillingTitle": "ワークスペースの請求",
  "workspaces.updatePlanWorkspaceBillingBody":
    "請求はワークスペースごとに行われます。このワークスペースの有料サービスやコンピュートの料金がカードに請求されます。",
  "workspaces.updatePlanErrorsSummary":
    "選択内容にエラーがあります。確認して修正してから続行してください。",
  "workspaces.updatePlanErrorPrefix": "エラーが発生しました。{message}",
  "workspaces.updatePlanPaymentRequired":
    "有料プランにアップグレードするには、有効なカードを追加してください。",
  "workspaces.updatePlanServerError":
    "送信中にサーバーエラーが発生しました。もう一度お試しください",
  "workspaces.updatePlanSubmit": "プランを選択",
  "workspaces.updatePlanCancel": "キャンセル",
  "workspaces.updatePlanNoPermission":
    "あなたのロールでは、このワークスペースのプランを変更できません。ワークスペース管理者に依頼してください。",
  "workspaces.planCurrentBadge": "現在のプラン",
  "workspaces.planNewBadge": "新しいプラン",
  "workspaces.planContact": "お問い合わせ",
  "workspaces.updatePlanSummaryTitle": "新しいプランの概要",
  "workspaces.updatePlanConfirmDowngradeTitle": "ダウングレードの確認",
  "workspaces.updatePlanConfirmChangesIncluding":
    "プランの変更（以下を含む）を開始するには:",
  "workspaces.updatePlanConfirmTypeAfterList":
    "テキストボックスに {phrase} と入力し、確認ボタンをクリックしてください。",
  "workspaces.updatePlanConfirmType":
    "プランの変更を開始するには、テキストボックスに {phrase} と入力し、確認ボタンをクリックしてください。",
  "workspaces.updatePlanConfirmSubmit": "確認",
  "workspaces.updatePlanErrorTitle": "エラーが発生しました。",
  "workspaces.updatePlanError": "プランの更新中にエラーが発生しました。",
  "workspaces.updatePlanRemovesOrganization": "組織は削除されます。",
  "workspaces.updatePlanRemovesOrganizationDetail":
    "組織レベルの機能は終了し、このワークスペースは独立したワークスペースとして存続します。",
  "workspaces.planEffectItemsAndMore_other": "{items}、ほか {count} 件",
  "workspaces.planEffectOrgLoginEnforcementLead":
    "組織レベルのログイン強制設定が削除されます。",
  "workspaces.planEffectOrgLoginEnforcementDetail":
    "チームメンバーはワークスペースのログイン強制設定に基づき、他のサインイン方法を利用できるようになります。",
  "workspaces.planEffectLoginEnforcementLead":
    "ワークスペースのログイン強制設定が無効になります。",
  "workspaces.planEffectLoginEnforcementDetail":
    "メンバーは{list}なしでサインインできるようになります。",
  "workspaces.planEffectLoginEnforcementTwoFactor": "二要素認証",
  "workspaces.planEffectLoginEnforcementGoogleLogin": "Google ログイン",
  "workspaces.planEffectPitrRetentionLead":
    "ポイントインタイムリカバリの保持期間が {from} 日間から {to} 日間に短縮されます。",
  "workspaces.planEffectPitrRetentionDetail":
    "有料の Postgres データベースは過去 {to} 日間のみ復元可能になります。",
  "workspaces.planEffectPitrRetentionAffectedDetail_other":
    "{count} 件のデータベース（{list}）に影響します。",
  "workspaces.planEffectLogsMetricsRetentionLead":
    "ログとメトリクスの保持期間が {from} 日間から {to} 日間に短縮されます。",
  "workspaces.planEffectLogsMetricsRetentionDetail":
    "{to} 日より古いログとメトリクスは利用できなくなります。",
  "workspaces.planEffectKeptBuildsLead":
    "即時ロールバック用に保持されるビルド数が {from} 件から {to} 件に減ります。",
  "workspaces.planEffectKeptBuildsDetail":
    "各サービスで直近 {to} 件を超える古いビルドは削除されます。",
  "workspaces.planEffectAutoscalingActiveLead":
    "オートスケーリングが無効になります",
  "workspaces.planEffectAutoscalingActiveDetail_other":
    "対象は稼働中の {count} 件のサービス（{list}）です。各サービスは手動で設定したインスタンス数に戻ります。",
  "workspaces.planEffectAutoscalingUnavailableLead":
    "オートスケーリングは利用できなくなります。",
  "workspaces.planEffectAutoscalingUnavailableDetail":
    "今後はインスタンス数を手動で設定できます。",
  "workspaces.planEffectWebhooksExistingLead":
    "新しい Webhook は追加できなくなります。",
  "workspaces.planEffectWebhooksExistingDetail":
    "既存の Webhook（{list}）は引き続き配信されますが、新しく追加することはできません。",
  "workspaces.planEffectWebhooksUnavailableLead":
    "Webhook は利用できなくなります。",
  "workspaces.planEffectWebhooksUnavailableDetail":
    "Hobby ワークスペースでは Webhook 送信先を追加できません。",
  "workspaces.planEffectWebhooksLimitLead":
    "Webhook 送信先の上限が {from} 件から {to} 件に減ります。",
  "workspaces.planEffectWebhooksLimitExistingDetail":
    "既存の Webhook（{list}）は引き続き配信されますが、{to} 件未満になるまで新規追加できません。",
  "workspaces.planEffectWebhooksLimitOneDetail":
    "最大 {to} 件の Webhook 送信先を設定できます。",
  "workspaces.planEffectWebhooksLimitManyDetail":
    "最大 {to} 件の Webhook 送信先を設定できます。",
  "workspaces.planEffectRequestLogsLead":
    "HTTP リクエストログとレスポンス遅延メトリクスは利用できなくなります。",
  "workspaces.planEffectRequestLogsDetail":
    "Hobby ワークスペースには基本的なアプリケーションログとリソースメトリクスのみが含まれます。",
  "workspaces.planEffectAuditLogsLead":
    "ワークスペース監査ログは利用できなくなります。",
  "workspaces.planEffectAuditLogsDetail":
    "後でアップグレードすると、そのアップグレード日から新しい監査ログ履歴が開始されます。",
  "workspaces.planEffectManagedOidcLead":
    "マネージド OIDC トークンのマウントが停止します",
  "workspaces.planEffectManagedOidcDetail_other":
    "（{count} サービスの次回デプロイ時: {list}）。",
  "workspaces.planEffectBillingEmailLead":
    "カスタム請求先メールアドレスがリセットされます。",
  "workspaces.planEffectBillingEmailDetail":
    "請求書および請求通知はワークスペース所有者のアカウントメールに送信されます。",
  "workspaces.planEffectCustomDomainsLead":
    "{to} 件を超えるカスタムドメインは従量課金になります。",
  "workspaces.planEffectCustomDomainsDetail":
    "このワークスペースには現在 {from} 件のカスタムドメインがあります。含まれる {to} 件を超えるドメインは月額 {price}/ドメインで課金されます。",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_other":
    "{count} 件のワークスペース（{list}）が含まれる {to} 件のカスタムドメインを超えています。ワークスペースあたり {to} 件を超えるドメインは月額 {price}/ドメインで課金されます。",
  "workspaces.planEffectAgentIdleTimeoutLead":
    "カスタムのエージェントセッションアイドルタイムアウトは利用できなくなります。",
  "workspaces.planEffectAgentIdleTimeoutDetail":
    "新しいエージェントセッションでは既定の 5 分のアイドルタイムアウトが使用されます。",
  "workspaces.planUpdated": "ワークスペースは {plan} プランになりました。",
  "workspaces.planUpdatedWelcome": "{plan} プランへようこそ。",
  "workspaces.planComparisonCurrent": "現在のプラン",
  "workspaces.planComparisonNew": "新しいプラン",
  "workspaces.planComparisonHighlights": "主な特徴",
  "workspaces.planComparisonMissing": "含まれません：",
  "workspaces.planHighlightJustForMe": "自分専用",
  "workspaces.planHighlightUnlimitedMembers": "チームメンバー無制限",
  "workspaces.planHighlightIncludedDomains":
    "カスタムドメイン {included} 個まで込み、以降は 1 ドメインあたり {price}",
  "workspaces.planHighlightUnlimitedDomains": "カスタムドメイン無制限",
  "workspaces.planHighlightTwoEnvironments": "プロジェクトごとに 2 環境",
  "workspaces.planHighlightUnlimitedEnvironments": "プロジェクトと環境は無制限",
  "workspaces.planHighlightRetention": "ログとメトリクスは {days} 日間",
  "workspaces.planHighlightBasicLogs": "基本的なログとメトリクス",
  "workspaces.planHighlightRequestLogs":
    "HTTP リクエストログとレスポンスタイムのメトリクス",
  "workspaces.planHighlightKeptBuilds":
    "即時ロールバック用に {builds} 件のビルドを保持",
  "workspaces.planHighlightAuditLogs": "ワークスペース監査ログ",
  "workspaces.planHighlightOrganization":
    "組織（追加のワークスペース、追加ロール、受信 IP ルール）",
  "workspaces.planBlockerMemberLimitTitle": "チームのユーザーが多すぎます。",
  "workspaces.planBlockerMemberLimitOne":
    "{plan} ワークスペースのユーザーは 1 人までです。",
  "workspaces.planBlockerMemberLimitMany":
    "{plan} ワークスペースのユーザーは最大 {limit} 人です。",
  "workspaces.planBlockerUpdateTeamMembers": "チームメンバーを更新",
  "workspaces.planBlockerServiceLimitTitle":
    "ワークスペースのサービスが多すぎます。",
  "workspaces.planBlockerServiceLimit":
    "{plan} ワークスペースのサービスは最大 {limit} 個です。",
  "workspaces.planBlockerUpdateServices": "サービスを更新",
  "workspaces.planBlockerWorkspaceLimitTitle":
    "Hobby ワークスペースが多すぎます。",
  "workspaces.planBlockerWorkspaceLimit":
    "Hobby ワークスペースは {limit} 個までです。アップグレードするか、別の Hobby ワークスペースを削除してください。",
  "workspaces.planBlockerWorkspaceLimitsDocs": "ワークスペースの上限",
  "workspaces.planBlockerWorkspacesTitle": "ワークスペースが多すぎます。",
  "workspaces.planBlockerWorkspaces":
    "{plan} では複数のワークスペースを利用できません。",
  "workspaces.planBlockerUpdateWorkspaces": "ワークスペースを更新",
  "workspaces.planBlockerOwnerTitle":
    "組織のプランを変更できるのはオーナーだけです。",
  "workspaces.planBlockerOwner":
    "このワークスペースのプランは組織のプランです。変更は組織オーナーに依頼してください。",
  "workspaces.planBlockerViewOrgMembers": "組織のメンバーを表示",
  "workspaces.planBlockerRolesTitle":
    "利用できないロールを使用中のためダウングレードできません",
  "workspaces.planBlockerRolesOne":
    "{plan} は {roles} ロールに対応していません。ワークスペースをダウングレードするには、まず該当するチームメンバーと保留中の招待を Developer または Admin に変更してください。",
  "workspaces.planBlockerRolesMany":
    "{plan} は {roles} ロールに対応していません。ワークスペースをダウングレードするには、まず該当するチームメンバーと保留中の招待を Developer または Admin に変更してください。",
  "workspaces.planBlockerIpRulesTitle":
    "ダウングレードの前に IP 許可リストを削除する必要があります。",
  "workspaces.planBlockerIpRules":
    "プランを変更する前に、ワークスペース、環境、サービスからすべての IP 許可リスト設定を削除してください。",
  "workspaces.planBlockerUpdateIpRules": "受信 IP ルールを更新",
  "workspaces.planBlockerOtherTitle": "このプランはまだ選択できません。",
  "workspaces.planBlockerOther":
    "このワークスペースはまだ {plan} プランの上限を満たしていません。",
  "workspaces.paywallUpgrade": "アップグレード",
  "workspaces.paywallLearnMore": "詳細を見る",
};

export default jaWorkspaces;
