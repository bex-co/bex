import type { TranslationEntry } from "@/i18n";

const jaInvites: Record<string, TranslationEntry> = {
  "invites.title": {
    message: "ワークスペースへの招待",
    description: "Invitation review: title",
  },
  "invites.authenticate": {
    message:
      "ワークスペースへの招待を確認するには、アカウントを作成するかログインしてください。",
    description: "Invitation review: authenticate",
  },
  "invites.signUp": {
    message: "登録",
    description: "Invitation review: signUp",
  },
  "invites.signIn": {
    message: "ログイン",
    description: "Invitation review: signIn",
  },
  "invites.join": {
    message: "ワークスペースに参加",
    description: "Invitation review: join",
  },
  "invites.notNow": {
    message: "今はしない",
    description: "Invitation review: notNow",
  },
  "invites.continue": {
    message: "bex に進む",
    description: "Invitation review: continue",
  },
  "invites.unavailableTitle": {
    message: "招待は利用できません",
    description: "Invitation review: unavailableTitle",
  },
  "invites.invalid": {
    message:
      "この招待リンクは無効か、取り消されています。ワークスペースの管理者に新しい招待を依頼してください。",
    description: "Invitation review: invalid",
  },
  "invites.expired": {
    message:
      "この招待は期限切れです。ワークスペースの管理者に再送を依頼してください。",
    description: "Invitation review: expired",
  },
  "invites.used": {
    message:
      "この招待はすでに使用されています。参加したアカウントでログインするか、新しい招待を依頼してください。",
    description: "Invitation review: used",
  },
  "invites.planLimit": {
    message:
      "このワークスペースは、現在のプランではこれ以上メンバーを受け入れられません。ワークスペースの管理者にプランと席数の確認を依頼してから、もう一度お試しください。",
    description: "Invitation review: planLimit",
  },
  "invites.retryError": {
    message:
      "リクエストを完了できませんでした。招待はこのタブに保存されています。もう一度お試しください。",
    description: "Invitation review: retryError",
  },
  "invites.accessPending": {
    message:
      "メンバーシップは確認されましたが、ワークスペースへのアクセスの準備がまだできていません。もう一度ワークスペースを開いてみてください。",
    description: "Invitation review: accessPending",
  },
  "invites.storageUnavailable": {
    message:
      "このブラウザーに招待を保存できませんでした。サイトのストレージを許可してから、招待リンクをもう一度開いてください。",
    description: "Invitation review: storageUnavailable",
  },
  "invites.retry": {
    message: "もう一度試す",
    description: "Invitation review: retry",
  },
  "invites.orgTitle": {
    message: "組織への招待",
    description: "Invitation review: orgTitle",
  },
  "invites.orgAuthenticate": {
    message:
      "組織への招待を確認するには、アカウントを作成するかサインインしてください。",
    description: "Invitation review: orgAuthenticate",
  },
  "invites.orgJoin": {
    message: "組織に参加",
    description: "Invitation review: orgJoin",
  },
  "invites.orgInvalid": {
    message:
      "この招待リンクは無効か、取り消されています。組織のオーナーに新しい招待を依頼してください。",
    description: "Invitation review: orgInvalid",
  },
  "invites.orgExpired": {
    message:
      "この招待は期限切れです。組織のオーナーにもう一度招待するよう依頼してください。",
    description: "Invitation review: orgExpired",
  },
  "invites.orgAccessPending": {
    message:
      "メンバーシップは確認されましたが、組織へのアクセスはまだ準備できていません。もう一度組織を開いてください。",
    description: "Invitation review: orgAccessPending",
  },
  "invites.invitedYouTo": {
    message: "<b>{inviter}</b> から <b>{workspace}</b> に招待されました",
    description:
      "Render's invite dialog title (w10/m1104): <b> marks the inviter and the workspace",
  },
  "invites.invitedYou": {
    message: "<b>{workspace}</b> への参加に招待されました",
    description: "Render's invite dialog title when the inviter is unknown",
  },
  "invites.orgInvitedYou": {
    message: "<b>{organization}</b> への参加に招待されました",
    description: "Render's organization invite dialog title",
  },
  "invites.joinWith": {
    message:
      "<b>{workspace}</b> に参加して、<b>{inviter}</b> やほかのチームメンバーとアプリを構築・デプロイしましょう。",
    description: "Render's invite dialog sentence under the title",
  },
  "invites.joinWithTeam": {
    message:
      "<b>{workspace}</b> に参加して、ほかのチームメンバーとアプリを構築・デプロイしましょう。",
    description: "Render's invite dialog sentence when the inviter is unknown",
  },
  "invites.orgJoinWith": {
    message:
      "<b>{organization}</b> に参加して、組織のほかのメンバーとアプリを構築・デプロイしましょう。",
    description: "Render's organization invite dialog sentence under the title",
  },
  "invites.differentAccount": {
    message: "別のアカウントで参加しますか？",
    description: "Render's invite dialog: the question beside Switch accounts",
  },
  "invites.switchAccounts": {
    message: "アカウントを切り替える",
    description:
      "Render's invite dialog: sign out and sign in as another account",
  },
  "invites.emailMismatch": {
    message:
      "この招待は別のメールアドレスに送信されました。招待を承諾するにはアカウントを切り替えてください。",
    description:
      "Render's invite dialog: Join refused because the invite was sent to another email",
  },
  "invites.joinFailed": {
    message:
      "申し訳ありません。このチームに追加できませんでした。もう一度お試しになりますか？",
    description: "Render's invite dialog: Join failed for a workspace invite",
  },
  "invites.orgJoinFailed": {
    message:
      "申し訳ありません。この組織に追加できませんでした。もう一度お試しになりますか？",
    description:
      "Render's invite dialog: Join failed for an organization invite",
  },
  "invites.dismiss": {
    message: "招待を閉じる",
    description: "Render's invite dialog: hide this invite in this browser",
  },
  "invites.joinedTitle": {
    message: "<b>{name}</b> の一員になりました！",
    description:
      "Render's joined dialog after Join; <b> marks the workspace or organization",
  },
  "invites.goToWorkspace": {
    message: "ワークスペースへ移動",
    description: "Render's joined dialog: open the workspace just joined",
  },
  "invites.goToOrganization": {
    message: "組織へ移動",
    description: "Render's joined dialog: open the organization just joined",
  },
  "invites.noLongerValid": {
    message: "この招待は無効になりました",
    description: "Render's expired invite dialog: title",
  },
  "invites.noLongerValidBody": {
    message: "招待を待っている場合は、管理者に新しい招待を依頼してください。",
    description: "Render's expired invite dialog: sentence",
  },
};

export default jaInvites;
