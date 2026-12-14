import type { TranslationEntry } from "@/i18n";

const jaOrganizations: Record<string, TranslationEntry> = {
  "organizations.switcherOrganization": {
    message: "組織",
    description:
      "Workspace switcher: the sublabel under an organization's name, which opens the org's Workspaces page",
  },
  "organizations.navLabel": {
    message: "組織のページ",
    description:
      "Accessible name of the org page navigation (Workspaces, Members, Settings)",
  },
  "organizations.navWorkspaces": {
    message: "ワークスペース",
    description: "Org page navigation: the Workspaces page",
  },
  "organizations.navMembers": {
    message: "メンバー",
    description: "Org page navigation: the Members page",
  },
  "organizations.navSettings": {
    message: "設定",
    description: "Org page navigation: the Settings page",
  },
  "organizations.untitled": {
    message: "組織",
    description: "Org page title when the organization could not be read",
  },
  "organizations.workspacesTitle": {
    message: "組織のワークスペース",
    description: "Document title of the org's Workspaces page",
  },
  "organizations.membersTitle": {
    message: "組織のメンバー",
    description: "Document title of the org's Members page",
  },
  "organizations.settingsTitle": {
    message: "組織の設定",
    description: "Document title of the org's Settings page",
  },
  "organizations.workspacesDescription": {
    message:
      "組織にはワークスペースを無制限に置けます。各ワークスペースは追加費用なしで組織のプランを使います。",
    description:
      "Org Workspaces page header description (Render's organizations doc)",
  },
  "organizations.membersDescription": {
    message:
      "オーナーは組織を管理し、メンバーは組織のワークスペースに参加し、ゲストは 1 つのワークスペースだけにアクセスします。",
    description: "Org Members page header description",
  },
  "organizations.settingsDescription": {
    message: "組織の名前と監査ログです。",
    description: "Org Settings page header description",
  },
  "organizations.roleOwner": {
    message: "オーナー",
    description: "Org role: Owner (Render's Org Owner)",
  },
  "organizations.roleMember": {
    message: "メンバー",
    description: "Org role: Member (a standard org member)",
  },
  "organizations.roleGuest": {
    message: "ゲスト",
    description: "Org role: Guest (reaches a single workspace)",
  },
  "organizations.notFoundTitle": {
    message: "組織が見つかりません",
    description: "Org pages: ORGANIZATION_NOT_FOUND state title",
  },
  "organizations.notFoundBody": {
    message: "存在しないか、あなたがこの組織のメンバーではありません。",
    description: "Org pages: ORGANIZATION_NOT_FOUND state body",
  },
  "organizations.errorTitle": {
    message: "組織を読み込めませんでした",
    description: "Org pages: read failure state title",
  },
  "organizations.errorBody": {
    message: "しばらくしてからもう一度お試しください。",
    description: "Org pages: read failure state body",
  },

  "organizations.workspacesCardTitle": {
    message: "ワークスペース",
    description: "Org Workspaces page: the workspace list card title",
  },
  "organizations.workspacesCardDescription": {
    message:
      "公開ワークスペースにはどのメンバーも参加できます。招待制のワークスペースには管理者からの招待が必要です。",
    description: "Org Workspaces page: the workspace list card description",
  },
  "organizations.colWorkspace": {
    message: "ワークスペース",
    description: "Org workspace table column: the workspace name",
  },
  "organizations.colPrivacy": {
    message: "公開範囲",
    description: "Org workspace table column: Public or Invite-only",
  },
  "organizations.primary": {
    message: "プライマリ",
    description:
      "Badge on the org's primary workspace (the one that holds the org's plan and billing)",
  },
  "organizations.workspacesEmptyTitle": {
    message: "表示するワークスペースがありません",
    description: "Org Workspaces page: empty list title",
  },
  "organizations.workspacesEmptyBody": {
    message: "この組織で表示できるワークスペースがここに並びます。",
    description: "Org Workspaces page: empty list body",
  },
  "organizations.open": {
    message: "開く",
    description:
      "Org workspace row action: switch to a workspace the caller belongs to",
  },
  "organizations.join": {
    message: "参加",
    description:
      "Org workspace row action: a Member or Owner adds themselves to a Public workspace (Developer role)",
  },
  "organizations.joinAsAdmin": {
    message: "管理者として参加",
    description:
      "Org workspace row action: an Owner adds themselves to any org workspace as admin",
  },
  "organizations.joined": {
    message: "{workspace} に参加しました。",
    description: "Toast after joining a Public workspace",
  },
  "organizations.joinedAsAdmin": {
    message: "{workspace} の管理者になりました。",
    description: "Toast after an Owner joins a workspace as admin",
  },
  "organizations.joinFailed": {
    message: "{workspace} に参加できませんでした。",
    description: "Toast when joining a workspace failed for no stated reason",
  },
  "organizations.newWorkspace": {
    message: "新しいワークスペース",
    description:
      "Org Workspaces page: the Owner's link to /organization/<id>/new/workspace (Render: + New Workspace)",
  },
  "organizations.createDescription": {
    message: "あなたが最初の管理者になり、すぐにサービスを作成できます。",
    description: "Create org workspace page description",
  },
  "organizations.fieldName": {
    message: "名前",
    description: "Create workspace / rename organization: the name field label",
  },
  "organizations.fieldOrganization": {
    message: "組織",
    description:
      "Create org workspace page: the read-only organization field label",
  },
  "organizations.fieldPrivacy": {
    message: "公開範囲",
    description: "Create org workspace page: the privacy choice's legend",
  },
  "organizations.planIncluded": {
    message: "組織のプランに含まれます",
    description:
      "Create org workspace page: the new workspace takes the org's plan, no price and no payment step",
  },
  "organizations.planIncludedDetail": {
    message: "{plan} プラン、追加費用なし",
    description:
      "Create org workspace page: the org's plan name under 'Included in your organization's plan'",
  },
  "organizations.createSubmit": {
    message: "ワークスペースを作成",
    description: "Create org workspace page: submit button (Render's label)",
  },
  "organizations.createOwnerOnlyTitle": {
    message: "オーナーのみがワークスペースを作成できます",
    description:
      "Create org workspace page: heading shown to Members and Guests",
  },
  "organizations.createOwnerOnlyBody": {
    message:
      "この組織にワークスペースを作成するよう組織オーナーに依頼してください。",
    description:
      "Create org workspace page: explanation shown to Members and Guests",
  },
  "organizations.backToWorkspaces": {
    message: "ワークスペースに戻る",
    description:
      "Create org workspace page: link back to the org Workspaces list",
  },
  "organizations.cancel": {
    message: "キャンセル",
    description: "Org dialogs: cancel button",
  },
  "organizations.workspaceCreated": {
    message: "{workspace} を作成しました。",
    description: "Toast after creating an org workspace",
  },
  "organizations.createFailed": {
    message: "ワークスペースを作成できませんでした。",
    description: "Create org workspace: failure with no stated reason",
  },

  "organizations.membersCardTitle": {
    message: "メンバー",
    description: "Org Members page: the member list card title",
  },
  "organizations.membersCardDescription": {
    message:
      "組織に属するすべての人と、その組織ロールです。ワークスペースのロールは各ワークスペースで設定します。",
    description: "Org Members page: the member list card description",
  },
  "organizations.colMember": {
    message: "メンバー",
    description: "Org member table column: the person",
  },
  "organizations.colRole": {
    message: "ロール",
    description: "Org member table column: the org role",
  },
  "organizations.guestWorkspace": {
    message: "ワークスペース: {workspace}",
    description: "Org member table: the one workspace a Guest belongs to",
  },
  "organizations.guestNoWorkspace": {
    message: "まだワークスペースに所属していません",
    description: "Org member table: a Guest who belongs to no workspace",
  },
  "organizations.removeTitle": {
    message: "このメンバーを削除しますか？",
    description: "Org member remove confirmation title",
  },
  "organizations.removed": {
    message: "{identity} をこの組織から削除しました。",
    description: "Toast after removing an org member",
  },
  "organizations.removeFailed": {
    message:
      "{identity} をこの組織から削除できませんでした。もう一度お試しください。",
    description: "Org member removal failure with no stated reason",
  },
  "organizations.roleChanged": {
    message: "{identity} のロールを{role}に変更しました。",
    description: "Toast after changing an org member's role",
  },
  "organizations.roleChangeFailed": {
    message: "ロールを変更できませんでした。",
    description: "Org role change failure with no stated reason",
  },
  "organizations.membersForbiddenTitle": {
    message: "ゲストにはメンバーが表示されません",
    description:
      "Org Members page: a Guest's state (the API answers FORBIDDEN)",
  },
  "organizations.membersForbiddenBody": {
    message:
      "組織に誰が属しているかを見られるのは、オーナーとメンバーだけです。",
    description: "Org Members page: a Guest's state body",
  },
  "organizations.membersErrorTitle": {
    message: "メンバーを読み込めませんでした",
    description: "Org Members page: read failure title",
  },
  "organizations.invite": {
    message: "招待",
    description: "Org Members page: the Owner's invite button",
  },
  "organizations.inviteTitle": {
    message: "{organization} にチームメンバーを招待",
    description:
      "Org invite dialog title, naming the organization (Render's words)",
  },
  "organizations.inviteDescription": {
    message: "保留中の招待は 7 日で期限切れになります。",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "organizations.fieldEmail": {
    message: "メールアドレス",
    description: "Org invite dialog: email field label",
  },
  "organizations.fieldEmailInvalid": {
    message: "有効なメールアドレスを入力してください",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "organizations.fieldRole": {
    message: "ロール",
    description: "Org invite dialog: role field label",
  },
  "organizations.inviteSubmit": {
    message: "招待を送信",
    description: "Org invite dialog: submit button",
  },
  "organizations.inviteFailed": {
    message:
      "申し訳ありません。招待を送信できませんでした。もう一度お試しください。",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "organizations.pendingTitle": {
    message: "保留中の招待",
    description: "Org Members page: the Pending invites tab (Render's words)",
  },
  "organizations.colEmail": {
    message: "メール",
    description: "Org pending invite table column: the invitee's email",
  },

  "organizations.nameTitle": {
    message: "組織名",
    description: "Org Settings page: the name card title",
  },
  "organizations.nameDescription": {
    message: "組織のすべての人のワークスペースのドロップダウンに表示されます。",
    description: "Org Settings page: the name card description",
  },
  "organizations.nameSave": {
    message: "保存",
    description: "Org Settings page: save the new name",
  },
  "organizations.nameSaved": {
    message: "組織名を {name} に変更しました。",
    description: "Toast after renaming the org",
  },
  "organizations.renameFailed": {
    message: "組織名を変更できませんでした。",
    description: "Org rename failure with no stated reason",
  },
  "organizations.nameOwnerOnly": {
    message: "組織名を変更できるのはオーナーだけです。",
    description:
      "Org Settings page: why the name is read-only for a Member or Guest",
  },
  "organizations.auditTitle": {
    message: "監査ログ",
    description:
      "Org Settings page: the audit log section title (Render's label)",
  },
  "organizations.auditDescription": {
    message:
      "メンバー、ワークスペース、設定など、組織そのもののイベントを CSV でエクスポートします。これらはどのワークスペースのログにも含まれず、1 回のエクスポートは最大 {days} 日分です。",
    description: "Org Settings page: the audit log section description",
  },

  "organizations.errorNotFound": {
    message:
      "この組織は存在しないか、あなたはこの組織のメンバーではありません。",
    description: "ORGANIZATION_NOT_FOUND refusal",
  },
  "organizations.errorForbidden": {
    message: "この組織でその操作を行う権限がありません。",
    description: "FORBIDDEN refusal of an org action",
  },
  "organizations.errorLastOwner": {
    message:
      "組織には少なくとも 1 人のオーナーが必要です。先に別の人をオーナーにしてください。",
    description: "ORGANIZATION_LAST_OWNER refusal",
  },
  "organizations.errorMemberLastAdmin": {
    message:
      "この人は {workspace} の最後の管理者です。先に別の人を管理者にしてください。",
    description: "ORGANIZATION_MEMBER_LAST_ADMIN refusal, naming the workspace",
  },
  "organizations.errorAlreadyMember": {
    message: "この人はすでに組織に所属しています。",
    description: "ORGANIZATION_ALREADY_MEMBER refusal of an org invite",
  },
  "organizations.errorGuestSingleWorkspace": {
    message:
      "ゲストは組織のワークスペース 1 つだけに所属します。複数のワークスペースに参加させるには、メンバーにしてください。",
    description: "ORGANIZATION_GUEST_SINGLE_WORKSPACE refusal",
  },
  "organizations.errorOwnRole": {
    message:
      "自分の組織ロールは変更できません。別のオーナーに変更を依頼してください。",
    description: "CANNOT_CHANGE_OWN_ROLE refusal",
  },
  "organizations.errorRemoveSelf": {
    message: "自分自身を組織から削除することはできません。",
    description: "CANNOT_REMOVE_SELF refusal",
  },
  "organizations.errorInvalidPrivacy": {
    message: "公開か招待制のどちらかを選んでください。",
    description: "INVALID_PRIVACY refusal",
  },
  "organizations.securityTitle": {
    message: "セキュリティ",
    description:
      "Org Settings page: title of the login requirements card (Render's section name, where it puts Require Login Method; w7/m466)",
  },
  "organizations.securityDescription": {
    message:
      "この組織のすべてのメンバーに対する追加のセキュリティ対策を設定します。",
    description: "Org Settings page: what the Security card's settings do",
  },
  "organizations.securityOwnerOnly": {
    message: "これらの設定を変更できるのはオーナーだけです。",
    description:
      "Org Settings page: why the Security settings are read-only for a Member or Guest",
  },
  "organizations.securityEdit": {
    message: "編集",
    description:
      "Org Settings → Security: the ghost button with a pencil that starts editing a setting (Render's)",
  },
  "organizations.securitySave": {
    message: "保存",
    description:
      "Org Settings → Security: the button that saves a setting being edited (Render's)",
  },
  "organizations.loginMethodTitle": {
    message: "ログイン方法の強制",
    description:
      "Org Settings → Security: heading of the login-method setting (Render's)",
  },
  "organizations.loginMethodDescription": {
    message: "メンバーに、選択した方法のいずれかでログインするよう求めます。",
    description:
      "Org Settings → Security: what the login-method setting does (Render's)",
  },
  "organizations.loginMethodsLabel": {
    message: "ログイン方法",
    description:
      "Org Settings → Security: the hidden label of the login-method checkboxes (Render's)",
  },
  "organizations.loginMethodOptionPassword": {
    message: "メールアドレスとパスワード",
    description:
      "Org Settings → Security: the checkbox that allows email and password sign-ins (Render's)",
  },
  "organizations.loginMethodOptionGoogle": {
    message: "Google でログイン",
    description:
      "Org Settings → Security: the checkbox that allows Google sign-ins (Render's)",
  },
  "organizations.loginMethodLabelNone": {
    message: "有効ないずれかのログイン方法",
    description:
      "Org Settings → Security: the name of an empty login-method selection, used inside other sentences (Render's)",
  },
  "organizations.loginMethodLabelPassword": {
    message: "メールアドレスとパスワード",
    description:
      "Org Settings → Security: the name of the email-and-password selection, used inside sentences such as 'Require {label}' and '{label} is now required.' (Render's, lowercase as Render writes it)",
  },
  "organizations.loginMethodLabelGoogle": {
    message: "Google",
    description:
      "Org Settings → Security: the name of the Google-only selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodLabelPasswordGoogle": {
    message: "パスワードまたは Google ログイン",
    description:
      "Org Settings → Security: the name of the email-and-password-or-Google selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodRequireTitle": {
    message: "{label}を必須にする",
    description:
      "Title and confirm button of the dialog before an Owner requires a login method; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpact": {
    message:
      "{label}を必須にすると、一部のメンバーが組織にアクセスできなくなります。",
    description:
      "The require dialog's description when someone would lose access; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpactKeys": {
    message:
      "それらのメンバーの API キーも無効になり、そのキーを利用しているサービスに支障が生じます。",
    description:
      "Second sentence of the require dialog's description when API keys would stop working (Render's)",
  },
  "organizations.loginMethodRequireNoImpact": {
    message:
      "組織のメンバーは、ログイン方法として{label}を使用する必要があります。",
    description:
      "The require dialog's description when nobody would lose access, or while the check loads; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactSummary": {
    message: "概要",
    description:
      "The require dialog: the first tab of who would be affected (Render's)",
  },
  "organizations.loginMethodImpactMembersTab": {
    message: "メンバー（{total}）",
    description:
      "The require dialog: the tab listing members who would need to sign in again (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactApiKeysTab": {
    message: "API キー（{total}）",
    description:
      "The require dialog: the tab listing API keys that would stop working (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactSshKeysTab": {
    message: "SSH キー（{total}）",
    description:
      "The require dialog: the tab listing SSH keys that would stop working (bex's, beside Render's API keys tab; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactHeading": {
    message: "{label}を強制した場合の影響",
    description:
      "The require dialog's Summary tab: heading over the counts; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactReauth": {
    message: "メンバーは SSO で再認証する必要があります",
    description:
      "The Summary tab: the row counting members who would need to sign in again (Render's words, SSO included)",
  },
  "organizations.loginMethodImpactApiKeys": {
    message: "API キーが<critical>無効</critical>になります",
    description:
      "The Summary tab: the row counting API keys that would stop working (Render's)",
  },
  "organizations.loginMethodImpactSshKeys": {
    message: "SSH キーが<critical>無効</critical>になります",
    description:
      "The Summary tab: the row counting SSH keys that would stop working (bex's, beside Render's API keys row)",
  },
  "organizations.loginMethodImpactKeysWarning": {
    message:
      "これらの API キーを使用する API 呼び出しは、キーが無効になっている間は失敗します。",
    description:
      "The require dialog: the warning under the Summary and API keys tabs (Render's)",
  },
  "organizations.loginMethodImpactMembersIntro": {
    message:
      "これらのメンバーは、組織とそのリソースにアクセスするために SSO で再認証する必要があります。",
    description:
      "The Members tab: the sentence over the table (Render's words, as Render writes them)",
  },
  "organizations.loginMethodImpactApiKeysIntro": {
    message:
      "これらの API キーは、所有者が SSO で再認証するまで<critical>無効</critical>になります。",
    description: "The API keys tab: the sentence over the table (Render's)",
  },
  "organizations.loginMethodImpactSshKeysIntro": {
    message:
      "これらの SSH キーは、所有者が必須の方法でログインして再度追加するまで<critical>無効</critical>になります。",
    description: "The SSH keys tab: the sentence over the table (bex's)",
  },
  "organizations.loginMethodImpactColEmail": {
    message: "メール",
    description: "The Members tab: the table's column (Render's)",
  },
  "organizations.loginMethodImpactColApiKeyOwner": {
    message: "API キーの所有者",
    description:
      "The API keys tab: the column naming who created each key (Render's)",
  },
  "organizations.loginMethodImpactColSshKeyOwner": {
    message: "SSH キーの所有者",
    description: "The SSH keys tab: the column naming whose key it is (bex's)",
  },
  "organizations.loginMethodImpactColLastUsed": {
    message: "最終使用",
    description:
      "The API keys tab: the column of when each key was last used (Render's)",
  },
  "organizations.loginMethodImpactColKeyName": {
    message: "名前",
    description: "The SSH keys tab: the column of each key's name",
  },
  "organizations.sudoPrompt": {
    message: "確認のため、下に {phrase} と入力してください。",
    description:
      "Org Settings → Security dialogs: the instruction over the type-to-confirm field; {phrase} is the English sudo phrase, shown in bold (Render's)",
  },
  "organizations.loginMethodAllowAnyTitle": {
    message: "任意のログイン方法を許可",
    description:
      "Title and confirm button of the dialog before an Owner stops requiring a login method (Render's)",
  },
  "organizations.loginMethodAllowAnyBody": {
    message:
      "組織のメンバーは、ログイン方法として{label}を使用する必要がなくなります。",
    description:
      "The allow-any dialog's description; {label} is the saved selection's name (Render's)",
  },
  "organizations.securityCloseModal": {
    message: "ダイアログを閉じる",
    description:
      "Accessible label of the corner close button in organization Security dialogs",
  },
  "organizations.loginMethodSignInTitle": {
    message: "{label} でログイン",
    description:
      "Title and button of the dialog when an Owner who is not signed in with Google tries to require it; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodSignInBody": {
    message:
      "{label} でログインするまで、組織にシングルサインオンを必須にすることはできません。",
    description:
      "The sign-in dialog's description; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodRequiredToast": {
    message: "{label}が必須になりました。",
    description:
      "Toast after an Owner requires a login method; {label} is the selection's name, lowercase as Render writes it (Render's)",
  },
  "organizations.loginMethodNoLongerRequiredToast": {
    message: "{label}は必須ではなくなりました。",
    description:
      "Toast after an Owner allows any login method again; {label} is the previous selection's name (Render's)",
  },
  "organizations.loginMethodError": {
    message:
      "組織の必須の認証方法を更新できませんでした。もう一度お試しください。",
    description:
      "The failure line of a login-method change, in the dialog and under the section (Render's)",
  },
  "organizations.loginMethodErrorOwnerNotSignedIn": {
    message:
      "この組織で{label}を必須にする前に、ご自身もその方法でログインしてください。そうしないと、自分自身がアクセスできなくなります。",
    description:
      "Refusal for code WORKSPACE_LOGIN_METHOD_ADMIN_NOT_SIGNED_IN: the acting Owner's own sign-in is not one of the methods; {label} is the selection's name (bex's)",
  },
  "organizations.loginMethodErrorUnavailable": {
    message:
      "ログイン方法の強制は利用できません。この環境ではメンバーのログイン方法を確認できません。",
    description:
      "Refusal for codes WORKSPACE_LOGIN_METHOD_UNAVAILABLE and WORKSPACE_GOOGLE_LOGIN_UNAVAILABLE (bex's)",
  },
  "organizations.loginMethodErrorPlan": {
    message: "組織のプランにはログイン方法の強制が含まれていません。",
    description:
      "Refusal for code PLAN_FEATURE_REQUIRED on the login-method setting (bex's)",
  },
  "organizations.twoFactorTitle": {
    message: "二要素認証（2FA）の強制",
    description:
      "Org Settings → Security: heading of the 2FA setting (Render's)",
  },
  "organizations.twoFactorDescription": {
    message:
      "メンバーに 2 つ目の認証手段でのログインを求めるかどうかを選択します。",
    description:
      "Org Settings → Security: what the 2FA setting does (Render's)",
  },
  "organizations.twoFactorSelectLabel": {
    message: "二要素認証を必須にする",
    description:
      "Org Settings → Security: the hidden label of the 2FA dropdown (Render's)",
  },
  "organizations.twoFactorSelectPlaceholder": {
    message: "オプションを選択",
    description:
      "Org Settings → Security: the 2FA dropdown with nothing chosen (Render's)",
  },
  "organizations.twoFactorChoiceNone": {
    message: "2FA を強制しない",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that does not require 2FA (Render's)",
  },
  "organizations.twoFactorChoiceEveryone": {
    message: "すべてのユーザーに 2FA を強制する",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that requires 2FA of everyone (Render's)",
  },
  "organizations.twoFactorEnforceTitle": {
    message: "二要素認証を強制",
    description:
      "Title and confirm button of the dialog before an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorEnforceBody": {
    message:
      "メンバーは、二要素認証を有効にするまで、組織とそのリソースにアクセスできなくなります。",
    description: "The enforce-2FA dialog's description (Render's)",
  },
  "organizations.twoFactorNeededTitle": {
    message: "二要素認証が有効になっていません",
    description:
      "Title of the dialog when an Owner without 2FA tries to require it (Render's)",
  },
  "organizations.twoFactorNeededBody": {
    message:
      "自分の二要素認証を有効にするまで、組織に二要素認証を必須にすることはできません。",
    description: "The 2FA-needed dialog's description (Render's)",
  },
  "organizations.twoFactorEnforcedToast": {
    message: "二要素認証を必須にしました。",
    description: "Toast after an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorAllowedToast": {
    message: "二要素認証なしでのログインを許可しました。",
    description: "Toast after an Owner stops requiring 2FA (Render's)",
  },
  "organizations.twoFactorError": {
    message:
      "組織の二要素認証の設定を更新できませんでした。もう一度お試しください。",
    description:
      "The failure line of a 2FA change, under the section (Render's)",
  },
  "organizations.auditNoPermission": {
    message: "この操作を行う権限がありません。",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads in place of the CSV export (Render's text)",
  },
  "organizations.auditKeysTitle": {
    message: "監査ログ API キー",
    description:
      "Org Settings → Audit Logs: the API keys section heading (Render's)",
  },
  "organizations.auditKeysDescription": {
    message:
      "この組織とそのすべてのワークスペースの監査ログを読み取り専用で参照できる API キーを作成します。",
    description:
      "Org Settings → Audit Logs: the API keys section description (Render's)",
  },
  "organizations.auditKeysCreate": {
    message: "API キーを作成",
    description:
      "Org Settings → Audit Logs: the button that opens the create dialog",
  },
  "organizations.auditKeysNoPermission": {
    message: "この組織の API キーを管理する権限がありません。",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads under the disabled Create API key button (Render's text)",
  },
  "organizations.auditKeysLoading": {
    message: "API キーを読み込んでいます…",
    description: "Org Settings → Audit Logs: while the org's API keys load",
  },
  "organizations.auditKeysLoadFailed": {
    message: "組織の API キーを読み込めませんでした。",
    description:
      "Org Settings → Audit Logs: the org's API keys could not be read",
  },
  "organizations.auditKeysRetry": {
    message: "再試行",
    description:
      "Org Settings → Audit Logs: reload the org's API keys after a failure",
  },
  "organizations.auditKeysEmpty": {
    message: "発行済みの API キーはありません。",
    description: "Org Settings → Audit Logs: the org has no API keys",
  },
  "organizations.auditKeysColName": {
    message: "名前",
    description: "Org API keys table: the key's name column",
  },
  "organizations.auditKeysColKey": {
    message: "キー",
    description:
      "Org API keys table: the key's id column, shown truncated as Render's key prefix",
  },
  "organizations.auditKeysColCreated": {
    message: "作成日",
    description: "Org API keys table: when the key was created",
  },
  "organizations.auditKeysColLastUsed": {
    message: "最終使用",
    description: "Org API keys table: when the key was last used",
  },
  "organizations.auditKeysNeverUsed": {
    message: "未使用",
    description: "Org API keys table: a key that has not been used",
  },
  "organizations.auditKeysActions": {
    message: "{label} の操作",
    description: "Accessible name of an org API key row's actions menu",
  },
  "organizations.auditKeysRevoke": {
    message: "失効",
    description: "Org API key row menu: revoke the key",
  },
  "organizations.auditKeysRevokeTitle": {
    message: "API キーを失効",
    description: "Org API key revoke confirmation: title",
  },
  "organizations.auditKeysRevokeBody": {
    message: "「{label}」は組織の監査ログにアクセスできなくなります。",
    description:
      "Org API key revoke confirmation: what revoking does (Render's text)",
  },
  "organizations.auditKeysRevokeCancel": {
    message: "キャンセル",
    description: "Org API key revoke confirmation: cancel",
  },
  "organizations.auditKeysRevokeConfirm": {
    message: "API キーを失効",
    description: "Org API key revoke confirmation: confirm",
  },
  "organizations.auditKeysRevokeFailed": {
    message: "API キーを失効できませんでした。もう一度お試しください。",
    description: "Org API key revoke failed",
  },
  "organizations.auditKeysCreateTitle": {
    message: "API キーを作成",
    description: "Org API key create dialog: title before the key exists",
  },
  "organizations.auditKeysCreatedTitle": {
    message: "API キーを作成しました",
    description: "Org API key create dialog: title once the key exists",
  },
  "organizations.auditKeysCreateHint": {
    message:
      "API キーには「agent」や「laptop」のような一意の名前を付けてください。",
    description: "Org API key create dialog: the name hint (Render's text)",
  },
  "organizations.auditKeysNameLabel": {
    message: "API キー名",
    description: "Org API key create dialog: the name field's label",
  },
  "organizations.auditKeysNamePlaceholder": {
    message: "名前",
    description: "Org API key create dialog: the name field's placeholder",
  },
  "organizations.auditKeysGenerate": {
    message: "API キーを生成",
    description: "Org API key create dialog: submit",
  },
  "organizations.auditKeysClose": {
    message: "閉じる",
    description: "Org API key create dialog: close before a key exists",
  },
  "organizations.auditKeysDone": {
    message: "完了",
    description: "Org API key create dialog: close once the key is shown",
  },
  "organizations.auditKeysSaveNow": {
    message: "この API キーを今すぐ保存してください。二度と表示されません。",
    description:
      "Org API key create dialog: the key is shown only once (Render's text)",
  },
  "organizations.auditKeysKeyLabel": {
    message: "API キー",
    description: "Org API key create dialog: the label of the new key's field",
  },
  "organizations.auditKeysCopy": {
    message: "API キーをコピー",
    description: "Org API key create dialog: copy the new key",
  },
  "organizations.auditKeysCopied": {
    message: "コピーしました",
    description: "Org API key create dialog: the key was copied",
  },
  "organizations.auditKeysCopyFailed": {
    message: "キーをコピーできませんでした。",
    description: "Org API key create dialog: copying the key failed",
  },
  "organizations.auditKeysCreateFailed": {
    message: "API キーを作成できませんでした。もう一度お試しください。",
    description: "Org API key create failed",
  },
  "organizations.auditKeysTooMany": {
    message:
      "作成したキーが多すぎます。しばらくしてからもう一度お試しください。",
    description: "Org API key create refused: too many keys (Render's text)",
  },
  "organizations.memberActions": {
    message: "{identity} の操作",
    description: "Accessible name of an org member row's actions menu",
  },
  "organizations.viewDetails": {
    message: "詳細を表示",
    description: "Org member row menu: open the member's details",
  },
  "organizations.removeMemberItem": {
    message: "メンバーを削除",
    description: "Org member row menu: remove the member from the org",
  },
  "organizations.membersTab": {
    message: "メンバー",
    description:
      "Org Members page: the tab listing the members (Render's words)",
  },
  "organizations.colInviteExpiry": {
    message: "招待の有効期限",
    description:
      "Org Pending invites table column: when the invite lapses, or lapsed (Render's words)",
  },
  "organizations.inviteActions": {
    message: "{email} の操作",
    description: "Accessible name of an org pending invite row's actions menu",
  },
  "organizations.cancelInvite": {
    message: "招待をキャンセル",
    description:
      "Org pending invite row menu item and the Cancel invite dialog's confirm button (Render's words)",
  },
  "organizations.cancelInviteTitle": {
    message: "招待をキャンセルしますか？",
    description: "Title of Render's dialog cancelling a pending org invite",
  },
  "organizations.cancelInviteBody": {
    message:
      "<b>{email}</b> に送った招待をキャンセルすると、この相手は組織に参加できなくなります。",
    description:
      "Cancel invite dialog body; <b> wraps the invitee's email (Render's words)",
  },
  "organizations.inviteCanceled": {
    message: "{email} への招待をキャンセルしました。",
    description: "Toast after cancelling an org invite (Render's words)",
  },
  "organizations.cancelInviteFailed": {
    message:
      "{email} への招待をキャンセルできませんでした。もう一度お試しください。",
    description:
      "Cancel invite dialog: the cancellation failed with no stated reason (Render's words)",
  },
  "organizations.promoteItem": {
    message: "オーナーに昇格",
    description:
      "Org member row menu: make the member an Owner, after Render's dialog (Render's words)",
  },
  "organizations.demoteItem": {
    message: "オーナーから降格",
    description:
      "Org member row menu: make an Owner a Member, at once as on Render (Render's words)",
  },
  "organizations.makeGuestItem": {
    message: "ゲストにする",
    description:
      "Org member row menu: make a Member a Guest, who reaches a single workspace (bex's own item)",
  },
  "organizations.makeMemberItem": {
    message: "メンバーにする",
    description: "Org member row menu: make a Guest a Member (bex's own item)",
  },
  "organizations.promoteTitle": {
    message: "このメンバーを昇格しますか？",
    description: "Title of Render's dialog promoting an org member to Owner",
  },
  "organizations.promoteDescription": {
    message: "<who>{identity}</who> を昇格することを確認してください",
    description:
      "Promote dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.promoteBody": {
    message:
      "<b>{identity}</b> を<b>オーナー</b>に昇格すると、組織の機密情報にアクセスできるようになります。",
    description:
      "Promote dialog body; <b> wraps the member's email and the role (Render's words)",
  },
  "organizations.promoteConfirm": {
    message: "オーナーに昇格",
    description: "Promote dialog confirm button (Render's words)",
  },
  "organizations.promoted": {
    message: "{identity} をオーナーに昇格しました。",
    description:
      "Toast after promoting an org member to Owner (Render's words)",
  },
  "organizations.promoteFailed": {
    message:
      "{identity} をオーナーに昇格できませんでした。もう一度お試しください。",
    description:
      "Toast when promoting an org member to Owner failed with no stated reason (Render's words)",
  },
  "organizations.demoted": {
    message: "{identity} をオーナーから降格しました。",
    description: "Toast after demoting an org Owner to Member (Render's words)",
  },
  "organizations.demoteFailed": {
    message:
      "{identity} をオーナーから降格できませんでした。もう一度お試しください。",
    description:
      "Toast when demoting an org Owner failed with no stated reason (Render's words)",
  },
  "organizations.removeDescription": {
    message: "<who>{identity}</who> を削除することを確認してください",
    description:
      "Remove member dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.removeBody": {
    message:
      "<b>{identity}</b> を組織から削除すると、組織のすべてのワークスペースからも削除されます：",
    description:
      "Remove member dialog: over the org workspaces the member leaves; <b> wraps their email (Render's words)",
  },
  "organizations.detailsOwner": {
    message: "オーナー",
    description: "Org member details: shown under an Org Owner's name",
  },
  "organizations.detailsWorkspaces": {
    message: "ワークスペース",
    description: "Org member details: the member's workspaces section heading",
  },
  "organizations.detailsNoWorkspaces": {
    message: "ワークスペースはありません",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsNoWorkspacesBody": {
    message: "このメンバーはまだどのワークスペースにも招待されていません。",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsLoginStatus": {
    message: "ログインと認証の状態",
    description:
      "Org member details: the login methods and 2FA section heading (Render's)",
  },
  "organizations.detailsLoginStatusLoading": {
    message: "ログイン状態を読み込んでいます…",
    description: "Org member details: while the member's login status loads",
  },
  "organizations.loginMethodPassword": {
    message: "パスワード",
    description: "Org member details: the password login method",
  },
  "organizations.loginSignedIn": {
    message: "サインイン済み",
    description:
      "Org member details: the member has signed in with this method",
  },
  "organizations.loginNotSignedIn": {
    message: "未サインイン",
    description:
      "Org member details: the member has not signed in with this method",
  },
  "organizations.loginTwoFactor": {
    message: "2 要素認証",
    description: "Org member details: the 2FA row",
  },
  "organizations.loginTwoFactorEnabled": {
    message: "有効",
    description: "Org member details: the member has 2FA",
  },
  "organizations.loginTwoFactorNotEnabled": {
    message: "無効",
    description: "Org member details: the member has no 2FA",
  },
  "organizations.detailsClose": {
    message: "閉じる",
    description: "Org member details: close the dialog",
  },
  "organizations.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "organizations.fieldEmailRequired": {
    message: "メールアドレスを入力してください",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "organizations.inviteSent": {
    message: "招待を送信しました！",
    description: "Toast after every invite went out (Render's words)",
  },
  "organizations.inviteErrorTitle": {
    message: "エラーが発生しました。",
    description:
      "Title of the invite dialog's inline error alert (Render's words)",
  },
  "organizations.invitePartial": {
    message: "次の宛先に招待を送信できませんでした: {emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "organizations.inviteAlreadyMembers": {
    message: "これらのユーザーはすでに組織のメンバーです。",
    description:
      "Org invite dialog: nothing went out because the addresses already belong to the org (Render's words)",
  },
  "organizations.inviteAlreadyInvited": {
    message: "これらのユーザーはすでに組織に招待されています。",
    description:
      "Org invite dialog: nothing went out; some addresses already hold a pending invite (Render's words)",
  },
};

export default jaOrganizations;
