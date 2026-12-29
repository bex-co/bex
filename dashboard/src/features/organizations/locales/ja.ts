const jaOrganizations: Record<string, string> = {
  "organizations.switcherOrganization": "組織",
  "organizations.navLabel": "組織のページ",
  "organizations.navWorkspaces": "ワークスペース",
  "organizations.navMembers": "メンバー",
  "organizations.navSettings": "設定",
  "organizations.untitled": "組織",
  "organizations.workspacesTitle": "組織のワークスペース",
  "organizations.membersTitle": "組織のメンバー",
  "organizations.settingsTitle": "組織の設定",
  "organizations.workspacesDescription":
    "組織にはワークスペースを無制限に置けます。各ワークスペースは追加費用なしで組織のプランを使います。",
  "organizations.membersDescription":
    "オーナーは組織を管理し、メンバーは組織のワークスペースに参加し、ゲストは 1 つのワークスペースだけにアクセスします。",
  "organizations.settingsDescription": "組織の名前と監査ログです。",
  "organizations.roleOwner": "オーナー",
  "organizations.roleMember": "メンバー",
  "organizations.roleGuest": "ゲスト",
  "organizations.notFoundTitle": "組織が見つかりません",
  "organizations.notFoundBody":
    "存在しないか、あなたがこの組織のメンバーではありません。",
  "organizations.errorTitle": "組織を読み込めませんでした",
  "organizations.errorBody": "しばらくしてからもう一度お試しください。",

  "organizations.workspacesCardTitle": "ワークスペース",
  "organizations.workspacesCardDescription":
    "公開ワークスペースにはどのメンバーも参加できます。招待制のワークスペースには管理者からの招待が必要です。",
  "organizations.colWorkspace": "ワークスペース",
  "organizations.colPrivacy": "公開範囲",
  "organizations.primary": "プライマリ",
  "organizations.workspacesEmptyTitle": "表示するワークスペースがありません",
  "organizations.workspacesEmptyBody":
    "この組織で表示できるワークスペースがここに並びます。",
  "organizations.open": "開く",
  "organizations.join": "参加",
  "organizations.joinAsAdmin": "管理者として参加",
  "organizations.joined": "{workspace} に参加しました。",
  "organizations.joinedAsAdmin": "{workspace} の管理者になりました。",
  "organizations.joinFailed": "{workspace} に参加できませんでした。",
  "organizations.newWorkspace": "新しいワークスペース",
  "organizations.createDescription":
    "あなたが最初の管理者になり、すぐにサービスを作成できます。",
  "organizations.fieldName": "名前",
  "organizations.fieldOrganization": "組織",
  "organizations.fieldPrivacy": "公開範囲",
  "organizations.planIncluded": "組織のプランに含まれます",
  "organizations.planIncludedDetail": "{plan} プラン、追加費用なし",
  "organizations.createSubmit": "ワークスペースを作成",
  "organizations.createOwnerOnlyTitle":
    "オーナーのみがワークスペースを作成できます",
  "organizations.createOwnerOnlyBody":
    "この組織にワークスペースを作成するよう組織オーナーに依頼してください。",
  "organizations.backToWorkspaces": "ワークスペースに戻る",
  "organizations.cancel": "キャンセル",
  "organizations.workspaceCreated": "{workspace} を作成しました。",
  "organizations.createFailed": "ワークスペースを作成できませんでした。",

  "organizations.membersCardTitle": "メンバー",
  "organizations.membersCardDescription":
    "組織に属するすべての人と、その組織ロールです。ワークスペースのロールは各ワークスペースで設定します。",
  "organizations.colMemberEmail": "メンバーのメール",
  "organizations.colWorkspaces": "ワークスペース",
  "organizations.removeTitle": "このメンバーを削除しますか？",
  "organizations.removed": "{identity} をこの組織から削除しました。",
  "organizations.removeFailed":
    "{identity} をこの組織から削除できませんでした。もう一度お試しください。",
  "organizations.roleChanged": "{identity} のロールを{role}に変更しました。",
  "organizations.roleChangeFailed": "ロールを変更できませんでした。",
  "organizations.membersForbiddenTitle": "ゲストにはメンバーが表示されません",
  "organizations.membersForbiddenBody":
    "組織に誰が属しているかを見られるのは、オーナーとメンバーだけです。",
  "organizations.membersErrorTitle": "メンバーを読み込めませんでした",
  "organizations.invite": "招待",
  "organizations.inviteTitle": "{organization} にチームメンバーを招待",
  "organizations.inviteDescription":
    "保留中の招待は 7 日で期限切れになります。",
  "organizations.fieldEmail": "メールアドレス",
  "organizations.fieldEmailInvalid": "有効なメールアドレスを入力してください",
  "organizations.inviteSubmit": "招待を送信",
  "organizations.inviteFailed":
    "申し訳ありません。招待を送信できませんでした。もう一度お試しください。",
  "organizations.pendingTitle": "保留中の招待",
  "organizations.colEmail": "メール",

  "organizations.nameTitle": "組織名",
  "organizations.nameDescription":
    "組織のすべての人のワークスペースのドロップダウンに表示されます。",
  "organizations.nameSaved": "組織名を {name} に変更しました。",
  "organizations.renameFailed": "組織名を変更できませんでした。",
  "organizations.nameOwnerOnly": "組織名を変更できるのはオーナーだけです。",
  "organizations.nameEdit": "組織名を編集",
  "organizations.auditTitle": "監査ログ",
  "organizations.auditDescription":
    "メンバー、ワークスペース、設定など、組織そのもののイベントを CSV でエクスポートします。これらはどのワークスペースのログにも含まれず、1 回のエクスポートは最大 {days} 日分です。",

  "organizations.errorNotFound":
    "この組織は存在しないか、あなたはこの組織のメンバーではありません。",
  "organizations.errorForbidden": "この組織でその操作を行う権限がありません。",
  "organizations.errorLastOwner":
    "組織には少なくとも 1 人のオーナーが必要です。先に別の人をオーナーにしてください。",
  "organizations.errorMemberLastAdmin":
    "この人は {workspace} の最後の管理者です。先に別の人を管理者にしてください。",
  "organizations.errorAlreadyMember": "この人はすでに組織に所属しています。",
  "organizations.errorGuestSingleWorkspace":
    "ゲストは組織のワークスペース 1 つだけに所属します。複数のワークスペースに参加させるには、メンバーにしてください。",
  "organizations.errorOwnRole":
    "自分の組織ロールは変更できません。別のオーナーに変更を依頼してください。",
  "organizations.errorRemoveSelf":
    "自分自身を組織から削除することはできません。",
  "organizations.errorInvalidPrivacy":
    "公開か招待制のどちらかを選んでください。",
  "organizations.securityTitle": "セキュリティ",
  "organizations.securityDescription":
    "この組織のすべてのメンバーに対する追加のセキュリティ対策を設定します。",
  "organizations.securityOwnerOnly":
    "これらの設定を変更できるのはオーナーだけです。",
  "organizations.securityEdit": "編集",
  "organizations.securitySave": "保存",
  "organizations.loginMethodTitle": "ログイン方法の強制",
  "organizations.loginMethodDescription":
    "メンバーに、選択した方法のいずれかでログインするよう求めます。",
  "organizations.loginMethodsLabel": "ログイン方法",
  "organizations.loginMethodOptionPassword": "メールアドレスとパスワード",
  "organizations.loginMethodOptionGoogle": "Google でログイン",
  "organizations.loginMethodLabelNone": "有効ないずれかのログイン方法",
  "organizations.loginMethodLabelPassword": "メールアドレスとパスワード",
  "organizations.loginMethodLabelGoogle": "Google",
  "organizations.loginMethodLabelPasswordGoogle":
    "パスワードまたは Google ログイン",
  "organizations.loginMethodRequireTitle": "{label}を必須にする",
  "organizations.loginMethodRequireImpact":
    "{label}を必須にすると、一部のメンバーが組織にアクセスできなくなります。",
  "organizations.loginMethodRequireImpactKeys":
    "それらのメンバーの API キーも無効になり、そのキーを利用しているサービスに支障が生じます。",
  "organizations.loginMethodRequireNoImpact":
    "組織のメンバーは、ログイン方法として{label}を使用する必要があります。",
  "organizations.loginMethodImpactSummary": "概要",
  "organizations.loginMethodImpactMembersTab": "メンバー（{total}）",
  "organizations.loginMethodImpactApiKeysTab": "API キー（{total}）",
  "organizations.loginMethodImpactSshKeysTab": "SSH キー（{total}）",
  "organizations.loginMethodImpactHeading": "{label}を強制した場合の影響",
  "organizations.loginMethodImpactReauth":
    "メンバーは SSO で再認証する必要があります",
  "organizations.loginMethodImpactApiKeys":
    "API キーが<critical>無効</critical>になります",
  "organizations.loginMethodImpactSshKeys":
    "SSH キーが<critical>無効</critical>になります",
  "organizations.loginMethodImpactKeysWarning":
    "これらの API キーを使用する API 呼び出しは、キーが無効になっている間は失敗します。",
  "organizations.loginMethodImpactMembersIntro":
    "これらのメンバーは、組織とそのリソースにアクセスするために SSO で再認証する必要があります。",
  "organizations.loginMethodImpactApiKeysIntro":
    "これらの API キーは、所有者が SSO で再認証するまで<critical>無効</critical>になります。",
  "organizations.loginMethodImpactSshKeysIntro":
    "これらの SSH キーは、所有者が必須の方法でログインして再度追加するまで<critical>無効</critical>になります。",
  "organizations.loginMethodImpactColEmail": "メール",
  "organizations.loginMethodImpactColApiKeyOwner": "API キーの所有者",
  "organizations.loginMethodImpactColSshKeyOwner": "SSH キーの所有者",
  "organizations.loginMethodImpactColLastUsed": "最終使用",
  "organizations.loginMethodImpactColKeyName": "名前",
  "organizations.sudoPrompt": "確認のため、下に {phrase} と入力してください。",
  "organizations.loginMethodAllowAnyTitle": "任意のログイン方法を許可",
  "organizations.loginMethodAllowAnyBody":
    "組織のメンバーは、ログイン方法として{label}を使用する必要がなくなります。",
  "organizations.securityCloseModal": "ダイアログを閉じる",
  "organizations.loginMethodSignInTitle": "{label} でログイン",
  "organizations.loginMethodSignInBody":
    "{label} でログインするまで、組織にシングルサインオンを必須にすることはできません。",
  "organizations.loginMethodRequiredToast": "{label}が必須になりました。",
  "organizations.loginMethodNoLongerRequiredToast":
    "{label}は必須ではなくなりました。",
  "organizations.loginMethodError":
    "組織の必須の認証方法を更新できませんでした。もう一度お試しください。",
  "organizations.loginMethodErrorOwnerNotSignedIn":
    "この組織で{label}を必須にする前に、ご自身もその方法でログインしてください。そうしないと、自分自身がアクセスできなくなります。",
  "organizations.loginMethodErrorUnavailable":
    "ログイン方法の強制は利用できません。この環境ではメンバーのログイン方法を確認できません。",
  "organizations.loginMethodErrorPlan":
    "組織のプランにはログイン方法の強制が含まれていません。",
  "organizations.twoFactorTitle": "二要素認証（2FA）の強制",
  "organizations.twoFactorDescription":
    "メンバーに 2 つ目の認証手段でのログインを求めるかどうかを選択します。",
  "organizations.twoFactorSelectLabel": "二要素認証を必須にする",
  "organizations.twoFactorSelectPlaceholder": "オプションを選択",
  "organizations.twoFactorChoiceNone": "2FA を強制しない",
  "organizations.twoFactorChoiceEveryone": "すべてのユーザーに 2FA を強制する",
  "organizations.twoFactorEnforceTitle": "二要素認証を強制",
  "organizations.twoFactorEnforceBody":
    "メンバーは、二要素認証を有効にするまで、組織とそのリソースにアクセスできなくなります。",
  "organizations.twoFactorNeededTitle": "二要素認証が有効になっていません",
  "organizations.twoFactorNeededBody":
    "自分の二要素認証を有効にするまで、組織に二要素認証を必須にすることはできません。",
  "organizations.twoFactorEnforcedToast": "二要素認証を必須にしました。",
  "organizations.twoFactorAllowedToast":
    "二要素認証なしでのログインを許可しました。",
  "organizations.twoFactorError":
    "組織の二要素認証の設定を更新できませんでした。もう一度お試しください。",
  "organizations.auditNoPermission": "この操作を行う権限がありません。",
  "organizations.auditKeysTitle": "監査ログ API キー",
  "organizations.auditKeysDescription":
    "この組織とそのすべてのワークスペースの監査ログを読み取り専用で参照できる API キーを作成します。",
  "organizations.auditKeysCreate": "API キーを作成",
  "organizations.auditKeysNoPermission":
    "この組織の API キーを管理する権限がありません。",
  "organizations.auditKeysLoading": "API キーを読み込んでいます…",
  "organizations.auditKeysLoadFailed":
    "組織の API キーを読み込めませんでした。",
  "organizations.auditKeysRetry": "再試行",
  "organizations.auditKeysEmpty": "発行済みの API キーはありません。",
  "organizations.auditKeysColName": "名前",
  "organizations.auditKeysColKey": "キー",
  "organizations.auditKeysColCreated": "作成日",
  "organizations.auditKeysColLastUsed": "最終使用",
  "organizations.auditKeysNeverUsed": "未使用",
  "organizations.auditKeysActions": "{label} の操作",
  "organizations.auditKeysRevoke": "失効",
  "organizations.auditKeysRevokeTitle": "API キーを失効",
  "organizations.auditKeysRevokeBody":
    "「{label}」は組織の監査ログにアクセスできなくなります。",
  "organizations.auditKeysRevokeCancel": "キャンセル",
  "organizations.auditKeysRevokeConfirm": "API キーを失効",
  "organizations.auditKeysRevokeFailed":
    "API キーを失効できませんでした。もう一度お試しください。",
  "organizations.auditKeysCreateTitle": "API キーを作成",
  "organizations.auditKeysCreatedTitle": "API キーを作成しました",
  "organizations.auditKeysCreateHint":
    "API キーには「agent」や「laptop」のような一意の名前を付けてください。",
  "organizations.auditKeysNameLabel": "API キー名",
  "organizations.auditKeysNamePlaceholder": "名前",
  "organizations.auditKeysGenerate": "API キーを生成",
  "organizations.auditKeysClose": "閉じる",
  "organizations.auditKeysDone": "完了",
  "organizations.auditKeysSaveNow":
    "この API キーを今すぐ保存してください。二度と表示されません。",
  "organizations.auditKeysKeyLabel": "API キー",
  "organizations.auditKeysCopy": "API キーをコピー",
  "organizations.auditKeysCopied": "コピーしました",
  "organizations.auditKeysCopyFailed": "キーをコピーできませんでした。",
  "organizations.auditKeysCreateFailed":
    "API キーを作成できませんでした。もう一度お試しください。",
  "organizations.auditKeysTooMany":
    "作成したキーが多すぎます。しばらくしてからもう一度お試しください。",
  "organizations.memberActions": "{identity} の操作",
  "organizations.viewDetails": "詳細を表示",
  "organizations.removeMemberItem": "メンバーを削除",
  "organizations.membersTab": "メンバー",
  "organizations.colInviteExpiry": "招待の有効期限",
  "organizations.inviteActions": "{email} の操作",
  "organizations.cancelInvite": "招待をキャンセル",
  "organizations.cancelInviteTitle": "招待をキャンセルしますか？",
  "organizations.cancelInviteBody":
    "<b>{email}</b> に送った招待をキャンセルすると、この相手は組織に参加できなくなります。",
  "organizations.inviteCanceled": "{email} への招待をキャンセルしました。",
  "organizations.cancelInviteFailed":
    "{email} への招待をキャンセルできませんでした。もう一度お試しください。",
  "organizations.promoteItem": "オーナーに昇格",
  "organizations.demoteItem": "オーナーから降格",
  "organizations.makeGuestItem": "ゲストにする",
  "organizations.makeMemberItem": "メンバーにする",
  "organizations.promoteTitle": "このメンバーを昇格しますか？",
  "organizations.promoteDescription":
    "<who>{identity}</who> を昇格することを確認してください",
  "organizations.promoteBody":
    "<b>{identity}</b> を<b>オーナー</b>に昇格すると、組織の機密情報にアクセスできるようになります。",
  "organizations.promoteConfirm": "オーナーに昇格",
  "organizations.promoted": "{identity} をオーナーに昇格しました。",
  "organizations.promoteFailed":
    "{identity} をオーナーに昇格できませんでした。もう一度お試しください。",
  "organizations.demoted": "{identity} をオーナーから降格しました。",
  "organizations.demoteFailed":
    "{identity} をオーナーから降格できませんでした。もう一度お試しください。",
  "organizations.removeDescription":
    "<who>{identity}</who> を削除することを確認してください",
  "organizations.removeBody":
    "<b>{identity}</b> を組織から削除すると、組織のすべてのワークスペースからも削除されます：",
  "organizations.detailsOwner": "オーナー",
  "organizations.detailsWorkspaces": "ワークスペース",
  "organizations.detailsNoWorkspaces": "ワークスペースはありません",
  "organizations.detailsNoWorkspacesBody":
    "このメンバーはまだどのワークスペースにも招待されていません。",
  "organizations.detailsLoginStatus": "ログインと認証の状態",
  "organizations.detailsLoginStatusLoading": "ログイン状態を読み込んでいます…",
  "organizations.loginMethodPassword": "パスワード",
  "organizations.loginSignedIn": "サインイン済み",
  "organizations.loginNotSignedIn": "未サインイン",
  "organizations.loginTwoFactor": "2 要素認証",
  "organizations.loginTwoFactorEnabled": "有効",
  "organizations.loginTwoFactorNotEnabled": "無効",
  "organizations.detailsClose": "閉じる",
  "organizations.fieldEmailPlaceholder": "sara@example.com, tom@example.com, …",
  "organizations.fieldEmailRequired": "メールアドレスを入力してください",
  "organizations.inviteSent": "招待を送信しました！",
  "organizations.inviteErrorTitle": "エラーが発生しました。",
  "organizations.invitePartial":
    "次の宛先に招待を送信できませんでした: {emails}",
  "organizations.inviteAlreadyMembers":
    "これらのユーザーはすでに組織のメンバーです。",
  "organizations.inviteAlreadyInvited":
    "これらのユーザーはすでに組織に招待されています。",
};

export default jaOrganizations;
