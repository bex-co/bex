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
    description: "Accessible label for the accepted-member search field",
  },
  "team.searchPlaceholder": {
    message: "Поиск участников",
    description: "Placeholder for the accepted-member search field",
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
    message: "Нет подходящих участников",
    description: "Accepted-member search no-results title",
  },
  "team.noMatchesBody": {
    message: "Попробуйте другой email или идентификатор.",
    description: "Accepted-member search no-results description",
  },
  "team.colMember": {
    message: "Участник",
    description: "Team table column header — the member identity",
  },
  "team.colRole": {
    message: "Роль",
    description: "Team table column header — the member's role",
  },
  "team.colEmail": {
    message: "Email",
    description: "Pending invites table column header",
  },
  "team.pendingTitle": {
    message: "Ожидающие приглашения",
    description: "Heading above the pending-invites table",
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
  "team.remove": {
    message: "Удалить",
    description: "Remove-member button / confirm label",
  },
  "team.roleFor": {
    message: "Роль: {identity}",
    description:
      "Accessible name of a member row's role picker, naming the member (w4/150)",
  },
  "team.removeMember": {
    message: "Удалить {identity}",
    description:
      "Accessible name of a member row's remove control, naming the member (w4/150)",
  },
  "team.removeTitle": {
    message: "Удалить участника?",
    description: "Remove-member confirmation dialog title",
  },
  "team.removeConfirm": {
    message:
      "{identity} немедленно потеряет доступ к этому рабочему пространству.",
    description: "Remove-member confirmation dialog body",
  },
  "team.removeRevokesKeys": {
    message:
      "Также будут отозваны все API-ключи, созданные здесь пользователем {identity}, — это может нарушить работу автоматизации, которая использует их для аутентификации.",
    description:
      "Remove-member dialog warning (w2/m163): removal disposes of the member's machine credentials, so an admin must see the cost before confirming rather than discovering it as an outage",
  },
  "team.removeCancel": {
    message: "Отмена",
    description: "Remove-member confirmation cancel button",
  },
  "team.removeSuccess": {
    message: "Участник удалён",
    description: "Toast after a successful remove",
  },
  "team.removeError": {
    message: "Не удалось удалить этого участника",
    description: "Toast after a failed remove",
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
  "team.revokeInvite": {
    message: "Отозвать",
    description: "Revoke pending-invite button",
  },
  "team.resendInvite": {
    message: "Отправить повторно",
    description: "Resend pending-invite button (fresh email, refreshed expiry)",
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
    message: "Покинуть рабочее пространство",
    description: "Title of the leave-workspace card in workspace settings",
  },
  "team.leaveDescription": {
    message:
      "Откажитесь от участия в {workspace}. Вы потеряете доступ к его сервисам и данным, а созданные вами здесь API-ключи перестанут работать. Администратор сможет пригласить вас снова.",
    description: "Description of the leave-workspace card",
  },
  "team.leaveAction": {
    message: "Покинуть рабочее пространство",
    description: "Label of the leave-workspace button",
  },
  "team.leaveConfirmTitle": {
    message: "Покинуть это рабочее пространство?",
    description: "Title of the leave-workspace confirmation dialog",
  },
  "team.leaveConfirm": {
    message:
      "Вы потеряете доступ к {workspace}, а созданные в нём API-ключи будут отозваны. Вернуться можно только по приглашению администратора.",
    description: "Body of the leave-workspace confirmation dialog",
  },
  "team.leaveCancel": {
    message: "Отмена",
    description: "Cancel label in the leave-workspace confirmation dialog",
  },
  "team.leaveErrorTitle": {
    message: "Не удалось покинуть рабочее пространство",
    description: "Title of the inline error when leaving is refused",
  },
  "team.leaveError": {
    message: "Не удалось покинуть рабочее пространство. Повторите попытку.",
    description: "Fallback message when leaving fails without a server reason",
  },
  "team.leaveLastAdminReason": {
    message:
      "Вы последний администратор. Сначала назначьте администратором кого-то другого, чтобы в рабочем пространстве остался администратор.",
    description: "Reason the Leave action is disabled for the last admin",
  },
  "team.you": {
    message: "Вы",
    description: "Badge marking the caller's own row in the members table",
  },
  "team.removeSelfReason": {
    message:
      "Нельзя удалить самого себя. Вместо этого покиньте рабочее пространство.",
    description:
      "Reason the Remove control is disabled on the caller's own row",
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
  "team.revokeInviteSuccess": {
    message: "Приглашение отозвано",
    description: "Toast after a successful invite revoke",
  },
  "team.revokeInviteError": {
    message: "Не удалось отозвать это приглашение",
    description: "Toast after a failed invite revoke",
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
      "Title of the invite dialog's inline error alert (Render's words)",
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
  "team.inviteSeatLimit": {
    message:
      "Превышен лимит мест в рабочем пространстве. Перейдите на более высокий тариф или уберите адрес email.",
    description:
      "Invite dialog: the entered addresses outnumber the plan's seats left, or the server refused the invite at the seat cap (Render's words)",
  },
};

export default ruTeam;
