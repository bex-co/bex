import type { TranslationEntry } from "@/i18n";

const ruTeam: Record<string, TranslationEntry> = {
  "team.title": {
    message: "Команда",
    description: "Settings Team section card title",
  },
  "team.description": {
    message:
      "Люди в этом рабочем пространстве и их возможности. Приглашайте коллег по email и назначайте роль; роли действуют для всех ресурсов.",
    description: "Settings Team section card description",
  },
  "team.searchLabel": {
    message: "Поиск участников",
    description:
      "Accessible label for the member search field over the Team and org Members tables",
  },
  "team.searchPlaceholder": {
    message: "Поиск участников",
    description:
      "Placeholder for the member search field over the Team and org Members tables (Render's words)",
  },
  "team.emptyTitle": {
    message: "Участников пока нет",
    description: "Accepted-member table empty-state title",
  },
  "team.emptyBody": {
    message:
      "Пригласите кого-нибудь, чтобы начать совместную работу в этом рабочем пространстве.",
    description: "Accepted-member table empty-state description",
  },
  "team.noMatchesTitle": {
    message: "Нет подходящих результатов",
    description:
      "Team or org Members table: the search matches no row (Render's words)",
  },
  "team.colMember": {
    message: "Email участника",
    description:
      "Team table column header — the member's or invite's email (Render's words)",
  },
  "team.colRole": {
    message: "Роль",
    description: "Team table column header — the member's role",
  },
  "team.invite": {
    message: "Пригласить",
    description: "Button that opens the invite dialog",
  },
  "team.inviteTitle": {
    message: "Пригласить участников команды",
    description: "Invite dialog title (Render's words)",
  },
  "team.inviteDescription": {
    message: "Ожидающие приглашения действуют 7 дней.",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "team.fieldEmail": {
    message: "Адрес email",
    description: "Invite dialog email field label",
  },
  "team.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "team.fieldEmailInvalid": {
    message: "Введите корректный адрес email",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "team.fieldRole": {
    message: "Роль",
    description: "Invite dialog role field label",
  },
  "team.inviteCancel": {
    message: "Отмена",
    description: "Invite dialog cancel button",
  },
  "team.inviteSubmit": {
    message: "Отправить приглашение",
    description: "Invite dialog submit button",
  },
  "team.inviteErrorPlanTitle": {
    message: "Ваш тариф не позволяет отправить это приглашение",
    description:
      "Title of the inline alert when the workspace plan's member cap or role set blocks an invite",
  },
  "team.inviteErrorPlanCta": {
    message: "Сменить тариф",
    description:
      "Link from the blocked-invite alert to the workspace settings plan section",
  },
  "team.inviteErrorPlanLimitRole": {
    message:
      "На тарифе {plan} эта роль недоступна. Перейдите на более высокий тариф, чтобы получить все роли.",
    description:
      "Plan role-gate refusal in the invite dialog — shown when the chosen role isn't available on the current plan",
  },
  "team.roleFor": {
    message: "Роль: {identity}",
    description:
      "Accessible name of a member row's role picker, naming the member (w4/150)",
  },
  "team.removeTitle": {
    message: "Удалить участника команды?",
    description: "Title of Render's dialog removing another member",
  },
  "team.removeSuccess": {
    message: "{identity} удалён из {workspace}.",
    description: "Toast after another member is removed (Render's words)",
  },
  "team.removeError": {
    message:
      "Извините, не удалось удалить этого участника команды. Попробовать ещё раз?",
    description:
      "Remove dialog: the removal failed without a server reason (Render's words)",
  },
  "team.lastAdminError": {
    message:
      "В рабочем пространстве должен остаться хотя бы один администратор.",
    description: "Toast when the last-admin guard refuses a demote/remove",
  },
  "team.roleChangeTitleSelf": {
    message: "Изменить вашу роль на <b>{role}</b>",
    description:
      "Title of Render's role dialog on the caller's own row; <b> marks the role",
  },
  "team.roleChangeTitleMember": {
    message: "Изменить роль этого участника на <b>{role}</b>",
    description:
      "Title of Render's role dialog promoting another member; <b> marks the role",
  },
  "team.roleChangeToAdminSelf": {
    message:
      "С ролью <a>администратора</a> вы получите доступ к конфиденциальной информации рабочего пространства.",
    description:
      "Role dialog body when the caller would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeToAdminMember": {
    message:
      "С ролью <a>администратора</a> этот участник получит доступ к конфиденциальной информации рабочего пространства.",
    description:
      "Role dialog body when another member would become Admin; <a> links the role to the members docs",
  },
  "team.roleChangeDemoteSelf": {
    message:
      "С ролью «<a>{role}</a>» вы больше не сможете получать доступ к конфиденциальной информации рабочего пространства.",
    description:
      "Role dialog body when the caller steps down; {role} is the role with its article; <a> links it to the members docs",
  },
  "team.roleChangeNoUndo": {
    message: "Это действие нельзя будет отменить.",
    description: "Bold warning in the role dialog when the caller steps down",
  },
  "team.roleChangeConfirm": {
    message: "Изменить",
    description: "Confirm button of the role dialog",
  },
  "team.lastAdminTitle": {
    message: "В рабочем пространстве должен быть хотя бы один администратор",
    description:
      "Title of Render's dialog when the only Admin chooses another role",
  },
  "team.lastAdminRoleBody": {
    message:
      "Чтобы изменить свою роль, сначала назначьте другому участнику роль <b>администратора</b>.",
    description: "Body of the last-admin dialog; <b> marks the role name",
  },
  "team.roleChangedSelf": {
    message: "Ваша роль изменена на «{role}».",
    description:
      "Toast after the caller changes their own role; {role} is the role in a sentence",
  },
  "team.roleChangedMember": {
    message: "Теперь у {identity} роль «{role}» в {workspace}.",
    description:
      "Toast after another member's role changes; {role} is the role with its article",
  },
  "team.roleChangeErrorSelf": {
    message: "К сожалению, не удалось изменить вашу роль. Попробовать ещё раз?",
    description:
      "Toast when the caller's own role change fails without a server reason",
  },
  "team.roleChangeErrorMember": {
    message:
      "К сожалению, не удалось изменить роль этого участника. Попробовать ещё раз?",
    description:
      "Toast when another member's role change fails without a server reason",
  },
  "team.roleLower.VIEWER": {
    message: "наблюдатель",
    description:
      "The VIEWER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.CONTRIBUTOR": {
    message: "участник-исполнитель",
    description:
      "The CONTRIBUTOR role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.DEVELOPER": {
    message: "разработчик",
    description:
      "The DEVELOPER role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.ADMIN": {
    message: "администратор",
    description:
      "The ADMIN role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleLower.BILLING": {
    message: "оплата",
    description:
      "The BILLING role inside a sentence (Render writes it lowercase in English)",
  },
  "team.roleWithArticle.VIEWER": {
    message: "наблюдатель",
    description:
      'The VIEWER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.CONTRIBUTOR": {
    message: "участник-исполнитель",
    description:
      'The CONTRIBUTOR role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.DEVELOPER": {
    message: "разработчик",
    description:
      'The DEVELOPER role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.ADMIN": {
    message: "администратор",
    description:
      'The ADMIN role inside a sentence with its article, as in "as a developer"',
  },
  "team.roleWithArticle.BILLING": {
    message: "оплата",
    description:
      'The BILLING role inside a sentence with its article, as in "as a developer"',
  },
  "team.resendInvite": {
    message: "Отправить приглашение повторно",
    description:
      "Pending invite row menu item: resend the invite (fresh email, refreshed expiry)",
  },
  "team.resendInviteSuccess": {
    message: "Приглашение повторно отправлено на {email}",
    description: "Toast after a successful invite resend",
  },
  "team.resendInviteError": {
    message: "Не удалось повторно отправить это приглашение",
    description: "Toast after a failed invite resend",
  },
  "team.seatUsage": {
    message: "{used} из {limit} мест",
    description:
      "Seat usage in the Team card title on a limited plan — accepted members plus pending invites over the plan cap",
  },
  "team.seatCount_one": {
    message: "{count} место занято",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, singular)",
  },
  "team.seatCount_few": {
    message: "{count} места занято",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, plural)",
  },
  "team.seatCount_many": {
    message: "{count} мест занято",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, plural)",
  },
  "team.seatCount_other": {
    message: "{count} места занято",
    description:
      "Seat count in the Team card title on an unlimited plan (no cap to show, plural)",
  },
  "team.mfaEnabled": {
    message: "2FA",
    description:
      "Badge on a member row whose account has a second factor enrolled",
  },
  "team.leaveTitle": {
    message: "Покинуть рабочее пространство?",
    description:
      "Title of Render's dialog leaving the workspace from your own row",
  },
  "team.leaveAction": {
    message: "Покинуть рабочее пространство",
    description:
      "Your own row's menu item and the Leave dialog's confirm button (Render's words)",
  },
  "team.leaveError": {
    message:
      "Извините, не удалось вывести вас из этого рабочего пространства. Попробовать ещё раз?",
    description:
      "Leave dialog: leaving failed without a server reason (Render's words)",
  },
  "team.you": {
    message: "Вы",
    description: "Badge marking the caller's own row in the members table",
  },
  "team.mfaEnabledTooltip": {
    message: "Двухфакторная аутентификация включена",
    description: "Tooltip for the member-row 2FA badge",
  },
  "team.identityUnresolved": {
    message: "Не определён",
    description:
      "Badge on a member row whose Kratos identity lookup missed (w4/070)",
  },
  "team.identityUnresolvedTooltip": {
    message:
      "Не удалось найти учётную запись этого участника. Он занимает место, пока администратор не удалит его.",
    description: "Tooltip for the unresolved-identity member badge",
  },
  "team.inviteAcceptedAlready": {
    message: "Это приглашение уже использовано",
    description: "Toast when an invite token was already redeemed",
  },
  "team.inviteAcceptExpired": {
    message: "Срок действия приглашения истёк — запросите новое",
    description: "Toast when an invite token is past its expiry",
  },
  "team.inviteAcceptError": {
    message: "Не удалось принять это приглашение",
    description: "Toast when redeeming an invite token fails",
  },
  "team.errorTitle": {
    message: "Не удалось загрузить команду",
    description: "Team panel generic error title",
  },
  "team.errorBody": {
    message:
      "Не удалось загрузить участников этого рабочего пространства. Повторите попытку.",
    description: "Team panel generic error body",
  },
  "team.role.VIEWER": {
    message: "Наблюдатель",
    description: "Role label — read-only",
  },
  "team.role.CONTRIBUTOR": {
    message: "Участник-исполнитель",
    description: "Role label — works on resources, no sensitive fields",
  },
  "team.role.DEVELOPER": {
    message: "Разработчик",
    description: "Role label — full resource access",
  },
  "team.role.ADMIN": {
    message: "Администратор",
    description: "Role label — full access incl. settings, members, billing",
  },
  "team.role.BILLING": {
    message: "Оплата",
    description: "Role label — billing only",
  },
  "team.twoFactorRequiredNotEnabled": {
    message: "Требуется 2FA, не включена",
    description:
      "Badge on a member row while the workspace requires 2FA and the member has none (w22/m402)",
  },
  "team.twoFactorRequiredNotEnabledTooltip": {
    message:
      "Этому рабочему пространству требуется двухфакторная аутентификация. Пока участник не включит 2FA, доступа у него не будет.",
    description: "Tooltip for the required-but-not-enabled member badge",
  },
  "team.fieldEmailRequired": {
    message: "Введите адрес email",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "team.inviteSent": {
    message: "Приглашения уже в пути!",
    description: "Toast after every invite went out (Render's words)",
  },
  "team.inviteErrorTitle": {
    message: "Произошла ошибка.",
    description:
      "Title of the inline error in the invite dialog and in the Cancel invite, Leave and Remove dialogs (Render's words)",
  },
  "team.invitePartial": {
    message: "Не удалось отправить приглашения: {emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "team.inviteFailed": {
    message: "Извините, не удалось отправить приглашения. Попробовать ещё раз?",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "team.inviteAlreadyMembers": {
    message: "Эти пользователи уже состоят в рабочем пространстве.",
    description:
      "Invite dialog: nothing went out because the addresses already belong to the workspace (Render's words)",
  },
  "team.hobbyWall": {
    message:
      "Перейдите на тариф {plan}, чтобы работать вместе с неограниченным числом участников команды.",
    description:
      "Footer of a Hobby workspace's Team card, beside the Pro badge and Upgrade, where Render hides Invite; {plan} is the Pro plan's name (Render's words, w10/081)",
  },
  "team.inviteSeatLimit": {
    message:
      "Превышен лимит мест в рабочем пространстве. Перейдите на более высокий тариф или уберите адрес email.",
    description:
      "Invite dialog: the entered addresses outnumber the plan's seats left, or the server refused the invite at the seat cap (Render's words)",
  },
  "team.invitePaymentInfo": {
    message:
      "Добавьте платёжную информацию для этой команды, прежде чем приглашать участников.",
    description:
      "Invite dialog: bex-api refused the invite because the workspace needs payment info, a paid plan with no payment method (PAYMENT_REQUIRED) or billing enforcement (BILLING_ENFORCED) (Render's words, w10/071)",
  },
  "team.youSuffix": {
    message: "(вы)",
    description:
      "Muted marker after the caller's own email in the Team table (Render's words)",
  },
  "team.rowActions": {
    message: "Действия для {identity}",
    description:
      "Accessible name of a Team row's menu button, naming the member or invite",
  },
  "team.pendingInvite": {
    message: "Приглашение ожидает",
    description:
      "Badge on a pending invite's row in the Team table (Render's words)",
  },
  "team.inviteExpires": {
    message: "Истекает {when}",
    description:
      "Pending invite badge tooltip; {when} is a relative time such as 'in 7 days' (Render's words)",
  },
  "team.inviteExpired": {
    message: "Истекло {when}",
    description:
      "Pending invite badge tooltip once the invite lapsed; {when} is a relative time such as '2 days ago' (Render's words)",
  },
  "team.resetSearch": {
    message: "Сбросить поиск",
    description:
      "Link clearing a Team or org Members search that matched nothing (Render's words)",
  },
  "team.inviteSearched": {
    message: "Пригласить {email}",
    description:
      "Link opening the invite dialog with the searched address when a Team search for a valid email matches nothing (Render's words)",
  },
  "team.removeAction": {
    message: "Удалить участника команды",
    description:
      "Another member's row menu item and the Remove dialog's confirm button (Render's words)",
  },
  "team.cancelInviteAction": {
    message: "Отменить приглашение",
    description:
      "Pending invite row menu item and the Cancel invite dialog's confirm button (Render's words)",
  },
  "team.cancelInviteTitle": {
    message: "Отменить приглашение?",
    description: "Title of Render's dialog cancelling a pending invite",
  },
  "team.cancelInviteBody": {
    message:
      "Если отменить приглашение, <b>{email}</b> больше не сможет присоединиться к вашему рабочему пространству.",
    description:
      "Body of the Cancel invite dialog; <b> marks the invited email (Render's words)",
  },
  "team.cancelInviteSuccess": {
    message: "Приглашение {email} в {workspace} отменено.",
    description: "Toast after a pending invite is cancelled (Render's words)",
  },
  "team.cancelInviteError": {
    message: "Извините, не удалось отменить приглашение. Попробовать ещё раз?",
    description:
      "Cancel invite dialog: cancelling failed without a server reason (Render's words)",
  },
  "team.leaveBody": {
    message: "Вы потеряете доступ к ресурсам этого рабочего пространства.",
    description: "Body of the Leave workspace dialog (Render's words)",
  },
  "team.leaveSuccess": {
    message: "Вы покинули {workspace}.",
    description: "Toast after you leave a workspace (Render's words)",
  },
  "team.removeBody": {
    message:
      "Этот участник потеряет доступ к ресурсам этого рабочего пространства.",
    description: "Body of the Remove team member dialog (Render's words)",
  },
  "team.removeKeysBody": {
    message:
      "Обновите сервисы и рабочие процессы, которые используют учётные данные Git или API-ключи <b>{identity}</b>.",
    description:
      "Remove dialog: removal also ends the member's API keys here (w2/m163), so whatever uses them must be updated; <b> marks the member (Render's words)",
  },
  "team.lastAdminLeaveBody": {
    message:
      "Чтобы покинуть рабочее пространство, сначала назначьте другому участнику роль <b>администратора</b>.",
    description:
      "Body of the last-admin dialog when the only Admin chooses Leave workspace; <b> marks the role name (Render's words)",
  },
  "team.fieldRoleHelp": {
    message: "Подробнее о <a>ролях участников</a>.",
    description:
      "Help under the invite dialog's role picker; <a> links to the members docs (Render's words)",
  },
  "team.roleDescription.VIEWER": {
    message: "Может только просматривать ресурсы рабочего пространства",
    description:
      "The Viewer role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.CONTRIBUTOR": {
    message: "Имеет ограниченный доступ к управлению существующими ресурсами",
    description:
      "The Contributor role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.DEVELOPER": {
    message:
      "Имеет полный доступ к ресурсам рабочего пространства (кроме защищённых окружений)",
    description:
      "The Developer role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.ADMIN": {
    message:
      "Имеет полный доступ ко всем ресурсам, настройкам и оплате рабочего пространства",
    description:
      "The Admin role's description under it in the role pickers (Render's words)",
  },
  "team.roleDescription.BILLING": {
    message: "Управляет оплатой и платёжными данными рабочего пространства",
    description:
      "The Billing role's description under it in the role pickers (Render's words)",
  },
};

export default ruTeam;
