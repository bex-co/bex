const ruTeam: Record<string, string> = {
  "team.title": "Команда",
  "team.description":
    "Люди в этом рабочем пространстве и их возможности. Приглашайте коллег по email и назначайте роль; роли действуют для всех ресурсов.",
  "team.searchLabel": "Поиск участников",
  "team.searchPlaceholder": "Поиск участников",
  "team.emptyTitle": "Участников пока нет",
  "team.emptyBody":
    "Пригласите кого-нибудь, чтобы начать совместную работу в этом рабочем пространстве.",
  "team.noMatchesTitle": "Нет подходящих результатов",
  "team.colMember": "Email участника",
  "team.colRole": "Роль",
  "team.invite": "Пригласить",
  "team.inviteTitle": "Пригласить участников команды",
  "team.inviteDescription": "Ожидающие приглашения действуют 7 дней.",
  "team.fieldEmail": "Адрес email",
  "team.fieldEmailPlaceholder": "sara@example.com, tom@example.com, …",
  "team.fieldEmailInvalid": "Введите корректный адрес email",
  "team.fieldRole": "Роль",
  "team.inviteCancel": "Отмена",
  "team.inviteSubmit": "Отправить приглашение",
  "team.inviteErrorPlanTitle":
    "Ваш тариф не позволяет отправить это приглашение",
  "team.inviteErrorPlanCta": "Сменить тариф",
  "team.inviteErrorPlanLimitRole":
    "На тарифе {plan} эта роль недоступна. Перейдите на более высокий тариф, чтобы получить все роли.",
  "team.roleFor": "Роль: {identity}",
  "team.removeTitle": "Удалить участника команды?",
  "team.removeSuccess": "{identity} удалён из {workspace}.",
  "team.removeError":
    "Извините, не удалось удалить этого участника команды. Попробовать ещё раз?",
  "team.lastAdminError":
    "В рабочем пространстве должен остаться хотя бы один администратор.",
  "team.roleChangeTitleSelf": "Изменить вашу роль на <b>{role}</b>",
  "team.roleChangeTitleMember":
    "Изменить роль этого участника на <b>{role}</b>",
  "team.roleChangeToAdminSelf":
    "С ролью <a>администратора</a> вы получите доступ к конфиденциальной информации рабочего пространства.",
  "team.roleChangeToAdminMember":
    "С ролью <a>администратора</a> этот участник получит доступ к конфиденциальной информации рабочего пространства.",
  "team.roleChangeDemoteSelf":
    "С ролью «<a>{role}</a>» вы больше не сможете получать доступ к конфиденциальной информации рабочего пространства.",
  "team.roleChangeNoUndo": "Это действие нельзя будет отменить.",
  "team.roleChangeConfirm": "Изменить",
  "team.lastAdminTitle":
    "В рабочем пространстве должен быть хотя бы один администратор",
  "team.lastAdminRoleBody":
    "Чтобы изменить свою роль, сначала назначьте другому участнику роль <b>администратора</b>.",
  "team.roleChangedSelf": "Ваша роль изменена на «{role}».",
  "team.roleChangedMember": "Теперь у {identity} роль «{role}» в {workspace}.",
  "team.roleChangeErrorSelf":
    "К сожалению, не удалось изменить вашу роль. Попробовать ещё раз?",
  "team.roleChangeErrorMember":
    "К сожалению, не удалось изменить роль этого участника. Попробовать ещё раз?",
  "team.roleLower.VIEWER": "наблюдатель",
  "team.roleLower.CONTRIBUTOR": "участник-исполнитель",
  "team.roleLower.DEVELOPER": "разработчик",
  "team.roleLower.ADMIN": "администратор",
  "team.roleLower.BILLING": "оплата",
  "team.roleWithArticle.VIEWER": "наблюдатель",
  "team.roleWithArticle.CONTRIBUTOR": "участник-исполнитель",
  "team.roleWithArticle.DEVELOPER": "разработчик",
  "team.roleWithArticle.ADMIN": "администратор",
  "team.roleWithArticle.BILLING": "оплата",
  "team.resendInvite": "Отправить приглашение повторно",
  "team.resendInviteSuccess": "Приглашение повторно отправлено на {email}",
  "team.resendInviteError": "Не удалось повторно отправить это приглашение",
  "team.seatUsage": "{used} из {limit} мест",
  "team.seatCount_one": "{count} место занято",
  "team.seatCount_few": "{count} места занято",
  "team.seatCount_many": "{count} мест занято",
  "team.seatCount_other": "{count} места занято",
  "team.mfaEnabled": "2FA",
  "team.leaveTitle": "Покинуть рабочее пространство?",
  "team.leaveAction": "Покинуть рабочее пространство",
  "team.leaveError":
    "Извините, не удалось вывести вас из этого рабочего пространства. Попробовать ещё раз?",
  "team.you": "Вы",
  "team.mfaEnabledTooltip": "Двухфакторная аутентификация включена",
  "team.identityUnresolved": "Не определён",
  "team.identityUnresolvedTooltip":
    "Не удалось найти учётную запись этого участника. Он занимает место, пока администратор не удалит его.",
  "team.inviteAcceptedAlready": "Это приглашение уже использовано",
  "team.inviteAcceptExpired":
    "Срок действия приглашения истёк — запросите новое",
  "team.inviteAcceptError": "Не удалось принять это приглашение",
  "team.errorTitle": "Не удалось загрузить команду",
  "team.errorBody":
    "Не удалось загрузить участников этого рабочего пространства. Повторите попытку.",
  "team.role.VIEWER": "Наблюдатель",
  "team.role.CONTRIBUTOR": "Участник-исполнитель",
  "team.role.DEVELOPER": "Разработчик",
  "team.role.ADMIN": "Администратор",
  "team.role.BILLING": "Оплата",
  "team.twoFactorRequiredNotEnabled": "Требуется 2FA, не включена",
  "team.twoFactorRequiredNotEnabledTooltip":
    "Этому рабочему пространству требуется двухфакторная аутентификация. Пока участник не включит 2FA, доступа у него не будет.",
  "team.fieldEmailRequired": "Введите адрес email",
  "team.inviteSent": "Приглашения уже в пути!",
  "team.inviteErrorTitle": "Произошла ошибка.",
  "team.invitePartial": "Не удалось отправить приглашения: {emails}",
  "team.inviteFailed":
    "Извините, не удалось отправить приглашения. Попробовать ещё раз?",
  "team.inviteAlreadyMembers":
    "Эти пользователи уже состоят в рабочем пространстве.",
  "team.hobbyWall":
    "Перейдите на тариф {plan}, чтобы работать вместе с неограниченным числом участников команды.",
  "team.inviteSeatLimit":
    "Превышен лимит мест в рабочем пространстве. Перейдите на более высокий тариф или уберите адрес email.",
  "team.invitePaymentInfo":
    "Добавьте платёжную информацию для этой команды, прежде чем приглашать участников.",
  "team.youSuffix": "(вы)",
  "team.rowActions": "Действия для {identity}",
  "team.pendingInvite": "Приглашение ожидает",
  "team.inviteExpires": "Истекает {when}",
  "team.inviteExpired": "Истекло {when}",
  "team.resetSearch": "Сбросить поиск",
  "team.inviteSearched": "Пригласить {email}",
  "team.removeAction": "Удалить участника команды",
  "team.cancelInviteAction": "Отменить приглашение",
  "team.cancelInviteTitle": "Отменить приглашение?",
  "team.cancelInviteBody":
    "Если отменить приглашение, <b>{email}</b> больше не сможет присоединиться к вашему рабочему пространству.",
  "team.cancelInviteSuccess": "Приглашение {email} в {workspace} отменено.",
  "team.cancelInviteError":
    "Извините, не удалось отменить приглашение. Попробовать ещё раз?",
  "team.leaveBody":
    "Вы потеряете доступ к ресурсам этого рабочего пространства.",
  "team.leaveSuccess": "Вы покинули {workspace}.",
  "team.removeBody":
    "Этот участник потеряет доступ к ресурсам этого рабочего пространства.",
  "team.removeKeysBody":
    "Обновите сервисы и рабочие процессы, которые используют учётные данные Git или API-ключи <b>{identity}</b>.",
  "team.lastAdminLeaveBody":
    "Чтобы покинуть рабочее пространство, сначала назначьте другому участнику роль <b>администратора</b>.",
  "team.fieldRoleHelp": "Подробнее о <a>ролях участников</a>.",
  "team.roleDescription.VIEWER":
    "Может только просматривать ресурсы рабочего пространства",
  "team.roleDescription.CONTRIBUTOR":
    "Имеет ограниченный доступ к управлению существующими ресурсами",
  "team.roleDescription.DEVELOPER":
    "Имеет полный доступ к ресурсам рабочего пространства (кроме защищённых окружений)",
  "team.roleDescription.ADMIN":
    "Имеет полный доступ ко всем ресурсам, настройкам и оплате рабочего пространства",
  "team.roleDescription.BILLING":
    "Управляет оплатой и платёжными данными рабочего пространства",
};

export default ruTeam;
