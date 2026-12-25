const jaTeam: Record<string, string> = {
  "team.title": "チーム",
  "team.description":
    "このワークスペースのメンバーと、それぞれができる操作です。メールでチームメンバーを招待してロールを割り当てます。ロールはすべてのリソースに適用されます。",
  "team.searchLabel": "メンバーを検索",
  "team.searchPlaceholder": "メンバーを検索",
  "team.emptyTitle": "メンバーはまだいません",
  "team.emptyBody":
    "このワークスペースで共同作業を始めるには、メンバーを招待してください。",
  "team.noMatchesTitle": "一致する結果がありません",
  "team.colMember": "メンバーのメール",
  "team.colRole": "ロール",
  "team.invite": "招待",
  "team.inviteTitle": "チームメンバーを招待",
  "team.inviteDescription": "保留中の招待は 7 日で期限切れになります。",
  "team.fieldEmail": "メールアドレス",
  "team.fieldEmailPlaceholder": "sara@example.com, tom@example.com, …",
  "team.fieldEmailInvalid": "有効なメールアドレスを入力してください",
  "team.fieldRole": "ロール",
  "team.inviteCancel": "キャンセル",
  "team.inviteSubmit": "招待を送信",
  "team.inviteErrorPlanTitle": "お使いのプランではこの招待を受け付けられません",
  "team.inviteErrorPlanCta": "プランを変更",
  "team.inviteErrorPlanLimitRole":
    "{plan} プランではこのロールを利用できません。すべてのロールを利用するにはアップグレードしてください。",
  "team.roleFor": "{identity} のロール",
  "team.removeTitle": "チームメンバーを削除しますか？",
  "team.removeSuccess": "{identity} を {workspace} から削除しました。",
  "team.removeError":
    "申し訳ありません。このチームメンバーを削除できませんでした。もう一度お試しください。",
  "team.lastAdminError":
    "ワークスペースには、少なくとも 1 人の管理者が必要です。",
  "team.roleChangeTitleSelf": "自分のロールを <b>{role}</b> に変更",
  "team.roleChangeTitleMember": "このメンバーのロールを <b>{role}</b> に変更",
  "team.roleChangeToAdminSelf":
    "ロールを<a>管理者</a>に変更すると、ワークスペースの機密情報にアクセスできるようになります。",
  "team.roleChangeToAdminMember":
    "このメンバーのロールを<a>管理者</a>に変更すると、そのメンバーはワークスペースの機密情報にアクセスできるようになります。",
  "team.roleChangeDemoteSelf":
    "<a>{role}</a>になると、ワークスペースの機密情報にアクセスできなくなります。",
  "team.roleChangeNoUndo": "この操作は元に戻せません。",
  "team.roleChangeConfirm": "変更",
  "team.lastAdminTitle": "ワークスペースには少なくとも 1 人の管理者が必要です",
  "team.lastAdminRoleBody":
    "自分のロールを変更するには、先に別のメンバーに<b>管理者</b>ロールを割り当ててください。",
  "team.roleChangedSelf": "ロールを{role}に変更しました。",
  "team.roleChangedMember":
    "{identity} のロールが {workspace} で{role}になりました。",
  "team.roleChangeErrorSelf":
    "申し訳ありません。ロールを変更できませんでした。もう一度お試しください。",
  "team.roleChangeErrorMember":
    "申し訳ありません。このメンバーのロールを変更できませんでした。もう一度お試しください。",
  "team.roleLower.VIEWER": "閲覧者",
  "team.roleLower.CONTRIBUTOR": "コントリビューター",
  "team.roleLower.DEVELOPER": "開発者",
  "team.roleLower.ADMIN": "管理者",
  "team.roleLower.BILLING": "請求担当",
  "team.roleWithArticle.VIEWER": "閲覧者",
  "team.roleWithArticle.CONTRIBUTOR": "コントリビューター",
  "team.roleWithArticle.DEVELOPER": "開発者",
  "team.roleWithArticle.ADMIN": "管理者",
  "team.roleWithArticle.BILLING": "請求担当",
  "team.resendInvite": "招待を再送信",
  "team.resendInviteSuccess": "{email} に招待を再送信しました",
  "team.resendInviteError": "その招待を再送信できませんでした",
  "team.seatUsage": "{used} / {limit} シート",
  "team.seatCount_other": "{count} シート使用中",
  "team.mfaEnabled": "2FA",
  "team.leaveTitle": "ワークスペースから退出しますか？",
  "team.leaveAction": "ワークスペースから退出",
  "team.leaveError":
    "申し訳ありません。このワークスペースから退出できませんでした。もう一度お試しください。",
  "team.you": "あなた",
  "team.mfaEnabledTooltip": "二要素認証が有効です",
  "team.identityUnresolved": "未解決",
  "team.identityUnresolvedTooltip":
    "このメンバーのアカウントを照会できませんでした。管理者が削除するまで、シートは引き続き使用されます。",
  "team.inviteAcceptedAlready": "その招待はすでに使用されています",
  "team.inviteAcceptExpired":
    "その招待は有効期限が切れています。新しい招待を依頼してください",
  "team.inviteAcceptError": "その招待を承諾できませんでした",
  "team.errorTitle": "チームを読み込めませんでした",
  "team.errorBody":
    "このワークスペースのメンバーの読み込み中に問題が発生しました。もう一度お試しください。",
  "team.role.VIEWER": "閲覧者",
  "team.role.CONTRIBUTOR": "コントリビューター",
  "team.role.DEVELOPER": "開発者",
  "team.role.ADMIN": "管理者",
  "team.role.BILLING": "請求担当",
  "team.twoFactorRequiredNotEnabled": "2FA が必要、未有効",
  "team.twoFactorRequiredNotEnabledTooltip":
    "このワークスペースでは二要素認証が必須です。このメンバーは、2FA を有効にするまでアクセスできません。",
  "team.fieldEmailRequired": "メールアドレスを入力してください",
  "team.inviteSent": "招待を送信しました！",
  "team.inviteErrorTitle": "エラーが発生しました。",
  "team.invitePartial": "次の宛先に招待を送信できませんでした: {emails}",
  "team.inviteFailed":
    "申し訳ありません。招待を送信できませんでした。もう一度お試しください。",
  "team.inviteAlreadyMembers":
    "これらのユーザーはすでにワークスペースに参加しています。",
  "team.hobbyWall":
    "{plan} プランにアップグレードすると、無制限のチームメンバーと共同作業できます。",
  "team.inviteSeatLimit":
    "ワークスペースのシート上限を超えています。アップグレードするか、メールアドレスを減らしてください。",
  "team.invitePaymentInfo":
    "メンバーを招待する前に、このチームの支払い情報を追加してください。",
  "team.youSuffix": "（あなた）",
  "team.rowActions": "{identity} の操作",
  "team.pendingInvite": "保留中の招待",
  "team.inviteExpires": "{when}に期限切れになります",
  "team.inviteExpired": "{when}に期限切れになりました",
  "team.resetSearch": "検索をリセット",
  "team.inviteSearched": "{email} を招待",
  "team.removeAction": "チームメンバーを削除",
  "team.cancelInviteAction": "招待をキャンセル",
  "team.cancelInviteTitle": "招待をキャンセルしますか？",
  "team.cancelInviteBody":
    "招待をキャンセルすると、<b>{email}</b> はワークスペースに参加できなくなります。",
  "team.cancelInviteSuccess":
    "{email} への {workspace} の招待をキャンセルしました。",
  "team.cancelInviteError":
    "申し訳ありません。招待をキャンセルできませんでした。もう一度お試しください。",
  "team.leaveBody": "このワークスペースのリソースにアクセスできなくなります。",
  "team.leaveSuccess": "{workspace} から退出しました。",
  "team.removeBody":
    "このメンバーはこのワークスペースのリソースにアクセスできなくなります。",
  "team.removeKeysBody":
    "<b>{identity}</b> の Git 認証情報や API キーに依存しているサービスやワークフローを必ず更新してください。",
  "team.lastAdminLeaveBody":
    "ワークスペースから退出するには、先に別のメンバーに<b>管理者</b>ロールを割り当ててください。",
  "team.fieldRoleHelp": "<a>メンバーのロール</a>の詳細をご覧ください。",
  "team.roleDescription.VIEWER": "ワークスペースのリソースを閲覧のみできます",
  "team.roleDescription.CONTRIBUTOR":
    "既存のリソースに対する限定的な管理権限があります",
  "team.roleDescription.DEVELOPER":
    "ワークスペースのリソースにフルアクセスできます（保護された環境を除く）",
  "team.roleDescription.ADMIN":
    "ワークスペースのすべてのリソース、設定、請求にフルアクセスできます",
  "team.roleDescription.BILLING":
    "ワークスペースの請求と支払い情報を管理します",
};

export default jaTeam;
