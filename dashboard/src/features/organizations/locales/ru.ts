const ruOrganizations: Record<string, string> = {
  "organizations.switcherOrganization": "Организация",
  "organizations.navLabel": "Страницы организации",
  "organizations.navWorkspaces": "Рабочие пространства",
  "organizations.navMembers": "Участники",
  "organizations.navSettings": "Настройки",
  "organizations.untitled": "Организация",
  "organizations.workspacesTitle": "Рабочие пространства организации",
  "organizations.membersTitle": "Участники организации",
  "organizations.settingsTitle": "Настройки организации",
  "organizations.workspacesDescription":
    "В организации может быть сколько угодно рабочих пространств, и каждое работает на тарифе организации без доплаты.",
  "organizations.membersDescription":
    "Владельцы управляют организацией, участники присоединяются к её рабочим пространствам, а гости имеют доступ только к одному рабочему пространству.",
  "organizations.settingsDescription":
    "Название организации и её журнал аудита.",
  "organizations.roleOwner": "Владелец",
  "organizations.roleMember": "Участник",
  "organizations.roleGuest": "Гость",
  "organizations.notFoundTitle": "Организация не найдена",
  "organizations.notFoundBody": "Её не существует, или вы не состоите в ней.",
  "organizations.errorTitle": "Не удалось загрузить организацию",
  "organizations.errorBody": "Попробуйте ещё раз через минуту.",

  "organizations.workspacesCardTitle": "Рабочие пространства",
  "organizations.workspacesCardDescription":
    "К публичному рабочему пространству может присоединиться любой участник. Для пространства только по приглашению нужно приглашение одного из его администраторов.",
  "organizations.colWorkspace": "Рабочее пространство",
  "organizations.colPrivacy": "Доступ",
  "organizations.primary": "Основное",
  "organizations.workspacesEmptyTitle": "Нет рабочих пространств для показа",
  "organizations.workspacesEmptyBody":
    "Здесь появятся рабочие пространства этой организации, которые вам доступны.",
  "organizations.open": "Открыть",
  "organizations.join": "Присоединиться",
  "organizations.joinAsAdmin": "Присоединиться как администратор",
  "organizations.joined": "Вы присоединились к {workspace}.",
  "organizations.joinedAsAdmin": "Теперь вы администратор {workspace}.",
  "organizations.joinFailed": "Не удалось присоединиться к {workspace}.",
  "organizations.newWorkspace": "Новое рабочее пространство",
  "organizations.createDescription":
    "Вы станете его первым администратором и сможете сразу создавать сервисы.",
  "organizations.fieldName": "Название",
  "organizations.fieldOrganization": "Организация",
  "organizations.fieldPrivacy": "Доступ",
  "organizations.planIncluded": "Входит в тариф вашей организации",
  "organizations.planIncludedDetail": "Тариф {plan}, без доплаты",
  "organizations.createSubmit": "Создать рабочее пространство",
  "organizations.createOwnerOnlyTitle":
    "Создавать рабочие пространства могут только владельцы",
  "organizations.createOwnerOnlyBody":
    "Попросите владельца организации создать рабочее пространство в этой организации.",
  "organizations.backToWorkspaces": "Назад к рабочим пространствам",
  "organizations.cancel": "Отмена",
  "organizations.workspaceCreated": "Рабочее пространство {workspace} создано.",
  "organizations.createFailed": "Не удалось создать рабочее пространство.",

  "organizations.membersCardTitle": "Участники",
  "organizations.membersCardDescription":
    "Все, кто состоит в организации, и их роль в ней. Роли в рабочих пространствах задаются в каждом пространстве.",
  "organizations.colMemberEmail": "Email участника",
  "organizations.colWorkspaces": "Рабочие пространства",
  "organizations.removeTitle": "Удалить этого участника?",
  "organizations.removed": "{identity} удалён из этой организации.",
  "organizations.removeFailed":
    "Не удалось удалить {identity} из этой организации. Попробовать ещё раз?",
  "organizations.roleChanged": "Новая роль {identity}: {role}.",
  "organizations.roleChangeFailed": "Не удалось изменить роль.",
  "organizations.membersForbiddenTitle": "Гости не видят участников",
  "organizations.membersForbiddenBody":
    "Видеть, кто состоит в организации, могут только её владельцы и участники.",
  "organizations.membersErrorTitle": "Не удалось загрузить участников",
  "organizations.invite": "Пригласить",
  "organizations.inviteTitle": "Пригласить участников команды в {organization}",
  "organizations.inviteDescription": "Ожидающие приглашения действуют 7 дней.",
  "organizations.fieldEmail": "Адрес email",
  "organizations.fieldEmailInvalid": "Введите корректный адрес email",
  "organizations.inviteSubmit": "Отправить приглашение",
  "organizations.inviteFailed":
    "Извините, не удалось отправить приглашения. Попробовать ещё раз?",
  "organizations.pendingTitle": "Ожидающие приглашения",
  "organizations.colEmail": "Почта",

  "organizations.nameTitle": "Название организации",
  "organizations.nameDescription":
    "Отображается в списке рабочих пространств у всех участников организации.",
  "organizations.nameSaved": "Организация переименована в {name}.",
  "organizations.renameFailed": "Не удалось переименовать организацию.",
  "organizations.nameOwnerOnly":
    "Переименовать организацию могут только владельцы.",
  "organizations.nameEdit": "Изменить название организации",
  "organizations.auditTitle": "Журналы аудита",
  "organizations.auditDescription":
    "Экспортируйте в CSV события самой организации: участники, рабочие пространства, настройки. Их нет в журнале ни одного рабочего пространства, а один экспорт охватывает не более {days} дней.",

  "organizations.errorNotFound":
    "Этой организации не существует, или вы не состоите в ней.",
  "organizations.errorForbidden":
    "У вас нет прав на это действие в этой организации.",
  "organizations.errorLastOwner":
    "У организации должен быть хотя бы один владелец. Сначала сделайте владельцем кого-то другого.",
  "organizations.errorMemberLastAdmin":
    "Это последний администратор {workspace}. Сначала назначьте администратором кого-то другого.",
  "organizations.errorAlreadyMember": "Этот человек уже состоит в организации.",
  "organizations.errorGuestSingleWorkspace":
    "Гость состоит только в одном рабочем пространстве организации. Сделайте его участником, чтобы дать доступ к другим.",
  "organizations.errorOwnRole":
    "Вы не можете изменить свою роль в организации. Попросите другого владельца.",
  "organizations.errorRemoveSelf": "Вы не можете удалить себя из организации.",
  "organizations.errorInvalidPrivacy":
    "Выберите «Публичное» или «Только по приглашению».",
  "organizations.securityTitle": "Безопасность",
  "organizations.securityDescription":
    "Настройте дополнительные меры безопасности для всех участников этой организации.",
  "organizations.securityOwnerOnly":
    "Изменить эти настройки могут только владельцы.",
  "organizations.securityEdit": "Изменить",
  "organizations.securitySave": "Сохранить",
  "organizations.loginMethodTitle": "Обязательный способ входа",
  "organizations.loginMethodDescription":
    "Требовать, чтобы участники входили одним из выбранных способов.",
  "organizations.loginMethodsLabel": "Способы входа",
  "organizations.loginMethodOptionPassword": "Электронная почта и пароль",
  "organizations.loginMethodOptionGoogle": "Вход через Google",
  "organizations.loginMethodLabelNone": "любой включённый способ входа",
  "organizations.loginMethodLabelPassword": "электронная почта и пароль",
  "organizations.loginMethodLabelGoogle": "Google",
  "organizations.loginMethodLabelPasswordGoogle":
    "пароль или вход через Google",
  "organizations.loginMethodRequireTitle": "Требовать «{label}»",
  "organizations.loginMethodRequireImpact":
    "Если требовать «{label}», некоторые участники потеряют доступ к вашей организации.",
  "organizations.loginMethodRequireImpactKeys":
    "Их API-ключи также будут отключены, что нарушит работу сервисов, которые от них зависят.",
  "organizations.loginMethodRequireNoImpact":
    "Участникам вашей организации нужно будет использовать для входа «{label}».",
  "organizations.loginMethodImpactSummary": "Сводка",
  "organizations.loginMethodImpactMembersTab": "Участники ({total})",
  "organizations.loginMethodImpactApiKeysTab": "API-ключи ({total})",
  "organizations.loginMethodImpactSshKeysTab": "SSH-ключи ({total})",
  "organizations.loginMethodImpactHeading": "Последствия требования «{label}»",
  "organizations.loginMethodImpactReauth":
    "Участникам нужно будет повторно пройти аутентификацию через SSO",
  "organizations.loginMethodImpactApiKeys":
    "API-ключи будут <critical>отключены</critical>",
  "organizations.loginMethodImpactSshKeys":
    "SSH-ключи будут <critical>отключены</critical>",
  "organizations.loginMethodImpactKeysWarning":
    "Пока эти API-ключи отключены, API-вызовы с ними будут завершаться ошибкой.",
  "organizations.loginMethodImpactMembersIntro":
    "Этим участникам нужно будет повторно пройти аутентификацию через SSO, чтобы получить доступ к вашей организации и её ресурсам.",
  "organizations.loginMethodImpactApiKeysIntro":
    "Эти API-ключи будут <critical>отключены</critical>, пока владелец не пройдёт повторную аутентификацию через SSO.",
  "organizations.loginMethodImpactSshKeysIntro":
    "Эти SSH-ключи будут <critical>отключены</critical>, пока их владелец не войдёт обязательным способом и не добавит их снова.",
  "organizations.loginMethodImpactColEmail": "Почта",
  "organizations.loginMethodImpactColApiKeyOwner": "Владелец API-ключа",
  "organizations.loginMethodImpactColSshKeyOwner": "Владелец SSH-ключа",
  "organizations.loginMethodImpactColLastUsed": "Последнее использование",
  "organizations.loginMethodImpactColKeyName": "Имя",
  "organizations.sudoPrompt": "Введите {phrase} ниже для подтверждения.",
  "organizations.loginMethodAllowAnyTitle": "Разрешить любой способ входа",
  "organizations.loginMethodAllowAnyBody":
    "Участникам вашей организации больше не нужно будет использовать для входа «{label}».",
  "organizations.securityCloseModal": "Закрыть диалог",
  "organizations.loginMethodSignInTitle": "Войти через {label}",
  "organizations.loginMethodSignInBody":
    "Вы не можете требовать единый вход для своей организации, пока не войдёте через {label}.",
  "organizations.loginMethodRequiredToast":
    "Способ входа «{label}» теперь обязателен.",
  "organizations.loginMethodNoLongerRequiredToast":
    "Способ входа «{label}» больше не обязателен.",
  "organizations.loginMethodError":
    "Нам не удалось обновить обязательный способ аутентификации для вашей организации. Повторить попытку?",
  "organizations.loginMethodErrorOwnerNotSignedIn":
    "Прежде чем требовать «{label}» в этой организации, войдите этим способом сами, иначе вы заблокируете себе доступ.",
  "organizations.loginMethodErrorUnavailable":
    "Обязательный способ входа недоступен: эта установка не может проверить, как входят участники.",
  "organizations.loginMethodErrorPlan":
    "Тариф вашей организации не включает обязательный способ входа.",
  "organizations.twoFactorTitle":
    "Обязательная двухфакторная аутентификация (2FA)",
  "organizations.twoFactorDescription":
    "Выберите, должны ли участники при входе использовать второй фактор аутентификации.",
  "organizations.twoFactorSelectLabel":
    "Требовать двухфакторную аутентификацию",
  "organizations.twoFactorSelectPlaceholder": "Выберите вариант",
  "organizations.twoFactorChoiceNone": "Не требовать 2FA",
  "organizations.twoFactorChoiceEveryone":
    "Требовать 2FA от всех пользователей",
  "organizations.twoFactorEnforceTitle":
    "Требовать двухфакторную аутентификацию",
  "organizations.twoFactorEnforceBody":
    "Участники потеряют доступ к вашей организации и её ресурсам, пока не включат двухфакторную аутентификацию.",
  "organizations.twoFactorNeededTitle":
    "У вас не включена двухфакторная аутентификация",
  "organizations.twoFactorNeededBody":
    "Вы не можете требовать двухфакторную аутентификацию в своей организации, пока не включите её для себя.",
  "organizations.twoFactorEnforcedToast":
    "Двухфакторная аутентификация теперь обязательна.",
  "organizations.twoFactorAllowedToast":
    "Теперь разрешён вход без двухфакторной аутентификации.",
  "organizations.twoFactorError":
    "Нам не удалось обновить настройки двухфакторной аутентификации для вашей организации. Повторить попытку?",
  "organizations.auditNoPermission": "У вас нет прав на это действие.",
  "organizations.auditKeysTitle": "API-ключи журналов аудита",
  "organizations.auditKeysDescription":
    "Создавайте API-ключи с доступом только на чтение ко всем журналам аудита этой организации и её рабочих пространств.",
  "organizations.auditKeysCreate": "Создать API-ключ",
  "organizations.auditKeysNoPermission":
    "У вас нет прав на управление API-ключами этой организации.",
  "organizations.auditKeysLoading": "Загрузка API-ключей…",
  "organizations.auditKeysLoadFailed":
    "Не удалось загрузить API-ключи вашей организации.",
  "organizations.auditKeysRetry": "Повторить",
  "organizations.auditKeysEmpty": "Выпущенных API-ключей нет.",
  "organizations.auditKeysColName": "Имя",
  "organizations.auditKeysColKey": "Ключ",
  "organizations.auditKeysColCreated": "Создан",
  "organizations.auditKeysColLastUsed": "Последнее использование",
  "organizations.auditKeysNeverUsed": "Никогда",
  "organizations.auditKeysActions": "Действия для {label}",
  "organizations.auditKeysRevoke": "Отозвать",
  "organizations.auditKeysRevokeTitle": "Отозвать API-ключ",
  "organizations.auditKeysRevokeBody":
    "«{label}» больше не сможет получать доступ к журналам аудита вашей организации.",
  "organizations.auditKeysRevokeCancel": "Отмена",
  "organizations.auditKeysRevokeConfirm": "Отозвать API-ключ",
  "organizations.auditKeysRevokeFailed":
    "Не удалось отозвать API-ключ. Попробуйте ещё раз.",
  "organizations.auditKeysCreateTitle": "Создать API-ключ",
  "organizations.auditKeysCreatedTitle": "API-ключ создан",
  "organizations.auditKeysCreateHint":
    "Дайте API-ключу уникальное имя, например «agent» или «laptop».",
  "organizations.auditKeysNameLabel": "Имя API-ключа",
  "organizations.auditKeysNamePlaceholder": "имя",
  "organizations.auditKeysGenerate": "Сгенерировать API-ключ",
  "organizations.auditKeysClose": "Закрыть",
  "organizations.auditKeysDone": "Готово",
  "organizations.auditKeysSaveNow":
    "Сохраните этот API-ключ сейчас. Больше вы его не увидите.",
  "organizations.auditKeysKeyLabel": "API-ключ",
  "organizations.auditKeysCopy": "Скопировать API-ключ",
  "organizations.auditKeysCopied": "Скопировано",
  "organizations.auditKeysCopyFailed": "Не удалось скопировать ключ.",
  "organizations.auditKeysCreateFailed":
    "Не удалось создать API-ключ. Попробуйте ещё раз.",
  "organizations.auditKeysTooMany":
    "Вы создали слишком много ключей. Попробуйте позже.",
  "organizations.memberActions": "Действия для {identity}",
  "organizations.viewDetails": "Подробнее",
  "organizations.removeMemberItem": "Удалить участника",
  "organizations.membersTab": "Участники",
  "organizations.colInviteExpiry": "Срок приглашения",
  "organizations.inviteActions": "Действия для {email}",
  "organizations.cancelInvite": "Отменить приглашение",
  "organizations.cancelInviteTitle": "Отменить приглашение?",
  "organizations.cancelInviteBody":
    "Если отменить приглашение, отправленное <b>{email}</b>, этот человек больше не сможет присоединиться к вашей организации.",
  "organizations.inviteCanceled": "Приглашение для {email} отменено.",
  "organizations.cancelInviteFailed":
    "Не удалось отменить приглашение для {email}. Попробовать ещё раз?",
  "organizations.promoteItem": "Сделать владельцем",
  "organizations.demoteItem": "Снять роль владельца",
  "organizations.makeGuestItem": "Сделать гостем",
  "organizations.makeMemberItem": "Сделать участником",
  "organizations.promoteTitle": "Повысить этого участника?",
  "organizations.promoteDescription":
    "Подтвердите, что хотите повысить <who>{identity}</who>",
  "organizations.promoteBody":
    "Повышение <b>{identity}</b> до роли <b>Владелец</b> даст доступ к конфиденциальной информации организации.",
  "organizations.promoteConfirm": "Сделать владельцем",
  "organizations.promoted": "{identity} теперь владелец.",
  "organizations.promoteFailed":
    "Не удалось сделать {identity} владельцем. Попробовать ещё раз?",
  "organizations.demoted": "{identity} больше не владелец.",
  "organizations.demoteFailed":
    "Не удалось снять с {identity} роль владельца. Попробовать ещё раз?",
  "organizations.removeDescription":
    "Подтвердите, что хотите удалить <who>{identity}</who>",
  "organizations.removeBody":
    "Удаление <b>{identity}</b> из организации также удалит этого человека из всех рабочих пространств организации:",
  "organizations.detailsOwner": "Владелец",
  "organizations.detailsWorkspaces": "Рабочие пространства",
  "organizations.detailsNoWorkspaces": "Нет рабочих пространств",
  "organizations.detailsNoWorkspacesBody":
    "Этот участник ещё не приглашён ни в одно рабочее пространство.",
  "organizations.detailsLoginStatus": "Вход и аутентификация",
  "organizations.detailsLoginStatusLoading": "Загрузка статуса входа…",
  "organizations.loginMethodPassword": "Пароль",
  "organizations.loginSignedIn": "Входил",
  "organizations.loginNotSignedIn": "Не входил",
  "organizations.loginTwoFactor": "Двухфакторная аутентификация",
  "organizations.loginTwoFactorEnabled": "Включена",
  "organizations.loginTwoFactorNotEnabled": "Не включена",
  "organizations.detailsClose": "Закрыть",
  "organizations.fieldEmailPlaceholder": "sara@example.com, tom@example.com, …",
  "organizations.fieldEmailRequired": "Введите адрес email",
  "organizations.inviteSent": "Приглашения уже в пути!",
  "organizations.inviteErrorTitle": "Произошла ошибка.",
  "organizations.invitePartial": "Не удалось отправить приглашения: {emails}",
  "organizations.inviteAlreadyMembers":
    "Эти пользователи уже состоят в вашей организации.",
  "organizations.inviteAlreadyInvited":
    "Эти пользователи уже приглашены в вашу организацию.",
};

export default ruOrganizations;
