const ruWorkspaces: Record<string, string> = {
  "workspaces.idCopyFailed": "Не удалось скопировать ID рабочего пространства",
  "workspaces.switcherEmpty": "Выберите рабочее пространство",
  "workspaces.switcherLabel": "Рабочие пространства",
  "workspaces.switcherBilling": "Оплата",
  "workspaces.switcherSettings": "Настройки рабочего пространства",
  "workspaces.switcherNew": "+ Новое рабочее пространство",
  "workspaces.newTitle": "Новое рабочее пространство",
  "workspaces.planPickerLabel": "Тариф",
  "workspaces.planHobbyName": "Hobby",
  "workspaces.planHobbyBilling": "$0/мес.",
  "workspaces.planHobbyDescription": "Для тех, кто только начинает.",
  "workspaces.planHobbyBulletMembers": "1 участник",
  "workspaces.planHobbyBulletServices": "До 25 сервисов",
  "workspaces.planHobbyBulletWorkspaces":
    "5 рабочих пространств Hobby на пользователя",
  "workspaces.planProName": "Pro",
  "workspaces.planProBilling": "$17.50/мес.",
  "workspaces.planProDescription":
    "Для небольших команд, которые выпускают продукт вместе.",
  "workspaces.planProBulletMembers": "Неограниченное число участников",
  "workspaces.planProBulletServices": "Неограниченное число сервисов",
  "workspaces.planScaleName": "Scale",
  "workspaces.planScaleBilling": "$349.30/мес. за организацию",
  "workspaces.planScaleDescription":
    "Для растущих команд, которым нужны дополнительные роли.",
  "workspaces.planScaleBulletMembers": "Неограниченное число участников",
  "workspaces.planScaleBulletServices": "Неограниченное число сервисов",
  "workspaces.planScaleBulletRoles":
    "Дополнительные роли (участник-исполнитель, наблюдатель, оплата)",
  "workspaces.planEnterpriseName": "Enterprise",
  "workspaces.planEnterpriseBilling": "Индивидуальные условия для организации",
  "workspaces.planEnterpriseDescription": "Индивидуальные лимиты и поддержка.",
  "workspaces.planEnterpriseBulletLimits": "Индивидуальные лимиты",
  "workspaces.planEnterpriseBulletSupport": "Индивидуальная поддержка",
  "workspaces.planSelect": "Выбрать тариф",
  "workspaces.planSelected": "Тариф выбран",
  "workspaces.planFeeChargedNote":
    "Ежемесячная плата за тариф {plan} начисляется с момента перехода на него за время, которое рабочее пространство на нём находится, а счёт выставляется по окончании каждого месяца.",
  "workspaces.planUsageBillingNote":
    "Использование сервисов и хранилищ данных оплачивается отдельно в зависимости от уровня ресурса.",
  "workspaces.createTitle": "Создать рабочее пространство",
  "workspaces.createDescription":
    "Укажите данные, платёжный контакт, тариф и способ оплаты.",
  "workspaces.detailsTitle": "Данные рабочего пространства",
  "workspaces.billingEmail": "Email для оплаты",
  "workspaces.billingEmailHelp":
    "Сюда приходят квитанции и уведомления об оплате этого рабочего пространства.",
  "workspaces.billingEmailHobbyHelp":
    "Для рабочих пространств Hobby email для оплаты совпадает с email вашей учётной записи.",
  "workspaces.billingEmailError": "Введите корректный email для оплаты.",
  "workspaces.fieldSlug": "Слаг рабочего пространства",
  "workspaces.fieldSlugHelp":
    "Уникальный ключ для CLI и API. Строчные буквы, цифры и дефисы, 1–30 символов.",
  "workspaces.fieldSlugError":
    "Только строчные буквы, цифры и дефисы, 1–30 символов, без дефиса в начале и в конце.",
  "workspaces.paymentTitle": "Способ оплаты",
  "workspaces.paymentDescription":
    "Оплата отдельная для каждого рабочего пространства. Этот способ оплаты относится только к новому рабочему пространству.",
  "workspaces.paymentRequired":
    "Для этого рабочего пространства нужен способ оплаты.",
  "workspaces.paymentOptional":
    "Добавьте способ оплаты сейчас или продолжите без него.",
  "workspaces.paymentSelfHosted":
    "В этой самостоятельно размещённой установке приём платежей отключён.",
  "workspaces.paymentAdd": "Добавить способ оплаты",
  "workspaces.paymentSave": "Сохранить способ оплаты",
  "workspaces.paymentAdded":
    "Способ оплаты подтверждён для этого рабочего пространства.",
  "workspaces.paymentError":
    "Не удалось подтвердить этот способ оплаты. Повторите попытку.",
  "workspaces.fieldName": "Название",
  "workspaces.fieldDisplayNamePlaceholder": "напр. Acme Staging",
  "workspaces.fieldNamePlaceholder": "напр. acme-staging",
  "workspaces.fieldNameError":
    "Введите название длиной 1–100 символов без переводов строки.",
  "workspaces.nameEdit": "Изменить название рабочего пространства",
  "workspaces.nameNoPermission":
    "Переименовать рабочее пространство могут только его администраторы.",
  "workspaces.fieldPlan": "Тариф",
  "workspaces.createErrorTitle": "Не удалось создать рабочее пространство",
  "workspaces.createCancel": "Отмена",
  "workspaces.createCancelError":
    "Не удалось отменить создание рабочего пространства. Повторите попытку.",
  "workspaces.createSubmit": "Создать рабочее пространство",
  "workspaces.createSuccess": "Создано: {name}",
  "workspaces.createError": "Не удалось создать рабочее пространство",
  "workspaces.creationLoadError":
    "Не удалось загрузить настройку рабочего пространства. Обновите страницу и повторите попытку.",
  "workspaces.settingsTitle": "Настройки рабочего пространства",
  "workspaces.settingsDescription":
    "Переименуйте рабочее пространство или посмотрите его тариф и метаданные.",
  "workspaces.settingsEmpty": "Рабочее пространство не выбрано.",
  "workspaces.settingsNavigation": "Разделы настроек",
  "workspaces.fieldEmail": "Эл. почта",
  "workspaces.fieldEmailHelp":
    "Адрес для новостей рабочего пространства, например системных уведомлений.",
  "workspaces.fieldEmailVerified":
    "Уведомления отправляются только на адрес, подтверждённый участником рабочего пространства.",
  "workspaces.emailNoPermission":
    "Изменить адрес рабочего пространства могут только его администраторы.",
  "workspaces.emailEdit": "Изменить адрес рабочего пространства",
  "workspaces.fieldEmailInvalid": "Введите корректный адрес email",
  "workspaces.emailSaved": "Адрес рабочего пространства: {email}",
  "workspaces.emailError": "Не удалось изменить адрес рабочего пространства",
  "workspaces.emailUnreadable":
    "Не удалось загрузить адрес рабочего пространства.",
  "workspaces.renameErrorTitle":
    "Не удалось переименовать рабочее пространство",
  "workspaces.renameSuccess": "Переименовано в {name}",
  "workspaces.renameError": "Не удалось переименовать рабочее пространство",
  "workspaces.fieldId": "ID рабочего пространства",
  "workspaces.fieldCreatedAt": "Создано",
  "workspaces.dangerZoneTitle": "Опасная зона",
  "workspaces.dangerZoneDescription":
    "Это удалит все ресурсы и данные вашего рабочего пространства. Все сервисы, хранилища данных и переменные окружения будут потеряны. Это действие нельзя отменить.",
  "workspaces.deleteConfirmLabel": "Введите {phrase} ниже для подтверждения.",
  "workspaces.deleteErrorTitle": "Не удалось удалить рабочее пространство",
  "workspaces.deleteSubmit": "Удалить рабочее пространство",
  "workspaces.deleteNoPermission":
    "Удалить это рабочее пространство могут только его администраторы.",
  "workspaces.deletePrimaryWorkspace":
    "Нельзя удалить основное рабочее пространство организации. Сначала понизьте тариф.",
  "workspaces.deleteOnlyWorkspace":
    "Нельзя удалить единственное рабочее пространство. Если вы хотите удалить аккаунт, перейдите в настройки аккаунта.",
  "workspaces.deleteSuccess": "Удалено: {name}",
  "workspaces.deleteError": "Не удалось удалить рабочее пространство",
  "workspaces.changePlanTrigger": "Сменить тариф",
  "workspaces.generalTitle": "Общие",
  "workspaces.networkAccessTitle": "Сетевой доступ",
  "workspaces.networkAccessDescription":
    "Управляйте сетевым доступом к вашей инфраструктуре, размещённой на bex.",
  "workspaces.networkAccessReadDocs": "Документация",
  "workspaces.ipRulesTitle": "Правила входящих IP",
  "workspaces.ipRulesDescription":
    "Выберите, какие IP-адреса могут обращаться к каждому Web Service, Static Site, базе данных Postgres и экземпляру Key Value в этом рабочем пространстве. Эти правила действуют вместе с правилами окружения и сервиса, поэтому источник должен быть разрешён на каждом уровне. Private Service, Background Worker и Cron Job это не затрагивает.",
  "workspaces.ipRulesHint":
    "Введите блок CIDR (напр. 203.0.113.0/24) и нажмите «Добавить источник». Без правил весь входящий трафик блокируется; 0.0.0.0/0 и ::/0 разрешают все источники IPv4 и IPv6.",
  "workspaces.ipRulesBlocked":
    "Нет правил: весь входящий трафик к сервисам и хранилищам данных этого рабочего пространства заблокирован. Добавьте 0.0.0.0/0 и ::/0, чтобы разрешить все источники.",
  "workspaces.ipRulesOpen": "Открыто для всех исходных IP",
  "workspaces.ipRulesScalePlanOnly":
    "Правила входящих IP для рабочего пространства доступны на тарифе Scale и выше. Уже заданные правила продолжают действовать и могут быть сброшены до «разрешить всё».",
  "workspaces.ipRulesAdminOnly":
    "Изменять эти правила могут только администраторы рабочего пространства.",
  "workspaces.ipRulesPlanRefused":
    "Тариф этого рабочего пространства не включает правила входящих IP. Перейдите на Scale или выше, чтобы ограничивать трафик; правила всегда можно сбросить до «разрешить всё».",
  "workspaces.ipRulesUnreadable":
    "Не удалось загрузить правила входящих IP этого рабочего пространства.",
  "workspaces.ipRulesResetAllowAll": "Сбросить до «разрешить всё»",
  "workspaces.ipRulesCIDR": "Новый блок CIDR",
  "workspaces.ipRulesCIDRRule": "Блок CIDR для правила {number}",
  "workspaces.ipRulesDescriptionLabel": "Описание нового правила",
  "workspaces.ipRulesDescriptionRule": "Описание для правила {number}",
  "workspaces.ipRulesDescriptionPlaceholder": "Описание (необязательно)",
  "workspaces.ipRulesAdd": "Добавить источник",
  "workspaces.ipRulesCancel": "Отмена",
  "workspaces.ipRulesSave": "Сохранить правила",
  "workspaces.ipRulesInvalid":
    "Введите уникальные корректные блоки CIDR IPv4 или IPv6.",
  "workspaces.ipRulesRemove": "Удалить {cidr}",
  "workspaces.ipRulesMoveUp": "Переместить {cidr} вверх",
  "workspaces.ipRulesMoveDown": "Переместить {cidr} вниз",
  "workspaces.ipRulesSaved": "Правила входящих IP сохранены",
  "workspaces.ipRulesSaveErrorTitle":
    "Не удалось сохранить правила входящих IP",
  "workspaces.ipRulesSaveError":
    "Не удалось сохранить правила входящих IP. Повторите попытку.",
  "workspaces.twoFactorTitle": "Двухфакторная аутентификация",
  "workspaces.twoFactorDescription":
    "Участники без двухфакторной аутентификации (2FA) не могут получить доступ к ресурсам и настройкам этого рабочего пространства, пока не включат её. Их API-ключи и SSH-ключи до этого момента тоже блокируются.",
  "workspaces.twoFactorSwitchLabel":
    "Требовать двухфакторную аутентификацию (2FA)",
  "workspaces.loginRequirementStatusRequired": "Требуется",
  "workspaces.loginRequirementStatusNotRequired": "Не требуется",
  "workspaces.loginRequirementAdminOnly":
    "Изменить эту настройку могут только администраторы рабочего пространства.",
  "workspaces.twoFactorProPlanOnly":
    "Обязательная двухфакторная аутентификация доступна на тарифе Pro и выше. Рабочее пространство, где она уже включена, сохраняет её, пока администратор её не отключит.",
  "workspaces.twoFactorUnenforceError":
    "Извините, нам не удалось отключить обязательную двухфакторную аутентификацию для этой команды. Повторить попытку?",
  "workspaces.twoFactorErrorUnavailable":
    "Обязательная двухфакторная аутентификация недоступна в этой установке, поэтому включить её нельзя.",
  "workspaces.googleLoginTitle": "Вход через Google",
  "workspaces.googleLoginDescription":
    "Участники, которые не входят через аккаунт Google своего адреса электронной почты в bex, не могут получить доступ к ресурсам и настройкам этого рабочего пространства. API-ключи и SSH-ключи, созданные при входе другим способом, тоже блокируются.",
  "workspaces.googleLoginSwitchLabel": "Требовать вход через Google",
  "workspaces.googleLoginProPlanOnly":
    "Обязательный вход через Google доступен на тарифе Pro и выше. Рабочее пространство, где он уже включён, сохраняет его, пока администратор его не отключит.",
  "workspaces.googleLoginUnenforceError":
    "Не удалось отключить обязательный вход через Google. Повторите попытку.",
  "workspaces.googleLoginErrorUnavailable":
    "Обязательный вход через Google недоступен в этой установке, поэтому включить его нельзя.",
  "workspaces.googleLoginSignIn": "Войти через Google",
  "workspaces.googleLoginSignInError":
    "Не удалось начать вход через Google. Повторите попытку.",
  "workspaces.loginPreconditionTitleTwoFactor":
    "У вас не включена двухфакторная аутентификация",
  "workspaces.loginPreconditionBodyTwoFactor":
    "Вы не можете требовать двухфакторную аутентификацию от своей команды, пока не включите её для себя.",
  "workspaces.loginPreconditionActionTwoFactor": "Перейти в настройки",
  "workspaces.loginPreconditionTitleGoogleLogin": "Вы не вошли через Google",
  "workspaces.loginPreconditionBodyGoogleLogin":
    "Вы не можете требовать единый вход от своей команды, пока не войдёте через Google.",
  "workspaces.loginEnforceTitleTwoFactor":
    "Подтвердите требование двухфакторной аутентификации для всей команды",
  "workspaces.loginEnforceTitleGoogleLogin":
    "Подтвердите требование единого входа через Google для всей команды",
  "workspaces.loginEnforceLoseTwoFactor":
    "Участники без включённой двухфакторной аутентификации {loseAccess} к рабочему пространству и его ресурсам.",
  "workspaces.loginEnforceLoseGoogleLogin":
    "Участники, не вошедшие через Google, {loseAccess} к рабочему пространству и его ресурсам.",
  "workspaces.loginEnforceLoseAccess": "потеряют доступ",
  "workspaces.loginEnforceForwardTwoFactor":
    "Теперь участникам нужно будет включить двухфакторную аутентификацию, чтобы получить доступ к этой команде и её ресурсам.",
  "workspaces.loginEnforceForwardGoogleLogin":
    "Теперь участникам нужно будет входить через Google, чтобы получить доступ к этой команде и её ресурсам.",
  "workspaces.loginEnforceLosing_one":
    "{count} участник потеряет доступ к этому рабочему пространству",
  "workspaces.loginEnforceLosing_few":
    "{count} участника потеряют доступ к этому рабочему пространству",
  "workspaces.loginEnforceLosing_many":
    "{count} участников потеряют доступ к этому рабочему пространству",
  "workspaces.loginEnforceLosing_other":
    "{count} участника потеряют доступ к этому рабочему пространству",
  "workspaces.loginEnforceErrorTwoFactor":
    "Извините, нам не удалось включить обязательную двухфакторную аутентификацию для этой команды. Повторить попытку?",
  "workspaces.loginEnforceErrorGoogleLogin":
    "Извините, нам не удалось включить обязательный единый вход через Google для этой команды. Повторить попытку?",
  "workspaces.loginEnforceAction": "Подтвердить и включить",
  "workspaces.loginImpactRegionLabel": "Кто потеряет доступ",
  "workspaces.loginImpactChecking": "Проверяем, кто потеряет доступ…",
  "workspaces.loginImpactError":
    "Не удалось проверить, кто потеряет доступ. Вы всё равно можете включить требование.",
  "workspaces.loginImpactNobody":
    "Никто не потеряет доступ: все участники соответствуют требованию, и ни один API-ключ или SSH-ключ не перестанет работать.",
  "workspaces.loginImpactMembersTwoFactor":
    "Каждый участник из списка потеряет доступ, пока не включит двухфакторную аутентификацию. Каждый API-ключ и SSH-ключ из списка перестанет работать, пока его владелец её не включит.",
  "workspaces.loginImpactMembersGoogleLogin":
    "Каждый участник из списка потеряет доступ, пока не войдёт через аккаунт Google своего адреса электронной почты в bex. Каждый API-ключ и SSH-ключ из списка перестанет работать; владелец может создать новый после входа через Google.",
  "workspaces.loginImpactLosesAccess": "Теряет доступ",
  "workspaces.loginImpactKeepsAccess": "Сохраняет доступ",
  "workspaces.loginImpactApiKey": "API-ключ {name}",
  "workspaces.loginImpactApiKeyInWorkspace": "API-ключ {name} в {workspace}",
  "workspaces.loginImpactSshKey": "SSH-ключ {name}",
  "workspaces.loginImpactUnattributed":
    "API-ключи без записанного создателя или с создателем, который больше не участник, перестанут работать:",
  "workspaces.loginImpactGoogleSessions":
    "Участников, которые соответствуют требованию, но сейчас вошли другим способом, попросят войти через Google.",
  "workspaces.loginNoticeMembers_one": "{count} участник",
  "workspaces.loginNoticeMembers_few": "{count} участника",
  "workspaces.loginNoticeMembers_many": "{count} участников",
  "workspaces.loginNoticeMembers_other": "{count} участника",
  "workspaces.loginNoticeTwoFactor_one":
    "{members} вашей команды ещё не включил двухфакторную аутентификацию.",
  "workspaces.loginNoticeTwoFactor_few":
    "{members} вашей команды ещё не включили двухфакторную аутентификацию.",
  "workspaces.loginNoticeTwoFactor_many":
    "{members} вашей команды ещё не включили двухфакторную аутентификацию.",
  "workspaces.loginNoticeTwoFactor_other":
    "{members} вашей команды ещё не включили двухфакторную аутентификацию.",
  "workspaces.loginNoticeGoogleLogin_one":
    "{members} вашей команды ещё не вошёл через Google.",
  "workspaces.loginNoticeGoogleLogin_few":
    "{members} вашей команды ещё не вошли через Google.",
  "workspaces.loginNoticeGoogleLogin_many":
    "{members} вашей команды ещё не вошли через Google.",
  "workspaces.loginNoticeGoogleLogin_other":
    "{members} вашей команды ещё не вошли через Google.",
  "workspaces.loginNoticeViewMembers_one": "Показать участника",
  "workspaces.loginNoticeViewMembers_few": "Показать участников",
  "workspaces.loginNoticeViewMembers_many": "Показать участников",
  "workspaces.loginNoticeViewMembers_other": "Показать участников",
  "workspaces.loginNoticeAllMembers": "Все участники",
  "workspaces.loginNoticeAllTwoFactor":
    "{members} вашей команды включили двухфакторную аутентификацию!",
  "workspaces.loginNoticeAllGoogleLogin":
    "{members} вашей команды вошли через Google!",
  "workspaces.loginMembersTitleTwoFactor":
    "Участники без двухфакторной аутентификации",
  "workspaces.loginMembersTitleGoogleLogin": "Участники без входа через Google",
  "workspaces.loginMembersDescription_one":
    "Этому участнику сейчас запрещён доступ к этому рабочему пространству команды и его ресурсам.",
  "workspaces.loginMembersDescription_few":
    "Этим участникам сейчас запрещён доступ к этому рабочему пространству команды и его ресурсам.",
  "workspaces.loginMembersDescription_many":
    "Этим участникам сейчас запрещён доступ к этому рабочему пространству команды и его ресурсам.",
  "workspaces.loginMembersDescription_other":
    "Этим участникам сейчас запрещён доступ к этому рабочему пространству команды и его ресурсам.",
  "workspaces.twoFactorRemindTitle_one":
    "Напомнить этому пользователю включить 2FA?",
  "workspaces.twoFactorRemindTitle_few":
    "Напомнить этим пользователям включить 2FA?",
  "workspaces.twoFactorRemindTitle_many":
    "Напомнить этим пользователям включить 2FA?",
  "workspaces.twoFactorRemindTitle_other":
    "Напомнить этим пользователям включить 2FA?",
  "workspaces.twoFactorRemindBody_one":
    "Отправить этому пользователю напоминание по электронной почте.",
  "workspaces.twoFactorRemindBody_few":
    "Отправить этим пользователям напоминания по электронной почте.",
  "workspaces.twoFactorRemindBody_many":
    "Отправить этим пользователям напоминания по электронной почте.",
  "workspaces.twoFactorRemindBody_other":
    "Отправить этим пользователям напоминания по электронной почте.",
  "workspaces.twoFactorRemindAction_one": "Отправить напоминание",
  "workspaces.twoFactorRemindAction_few": "Отправить напоминания",
  "workspaces.twoFactorRemindAction_many": "Отправить напоминания",
  "workspaces.twoFactorRemindAction_other": "Отправить напоминания",
  "workspaces.twoFactorRemindError":
    "Извините, нам не удалось отправить напоминания этим участникам команды. Повторить попытку?",
  "workspaces.twoFactorRemindSentToast":
    "Напоминания отправлены по электронной почте участникам без двухфакторной аутентификации!",
  "workspaces.twoFactorRemindLimitTitle": "Достигнут лимит напоминаний!",
  "workspaces.twoFactorRemindLimitBody":
    "Похоже, сегодня мы уже отправили напоминания. Вы сможете отправить их снова завтра.",
  "workspaces.twoFactorConfirmReminder_one":
    "Этому участнику будет отправлено напоминание включить 2FA.",
  "workspaces.twoFactorConfirmReminder_few":
    "Этим участникам будут отправлены напоминания включить 2FA.",
  "workspaces.twoFactorConfirmReminder_many":
    "Этим участникам будут отправлены напоминания включить 2FA.",
  "workspaces.twoFactorConfirmReminder_other":
    "Этим участникам будут отправлены напоминания включить 2FA.",
  "workspaces.overlappingDeployPolicyTitle": "Политика перекрывающихся деплоев",
  "workspaces.overlappingDeployPolicyDescription":
    "Выберите, что произойдёт, если деплой сервиса запускается, пока другой его деплой ещё выполняется.",
  "workspaces.overlappingDeployPolicyWait": "Ожидание",
  "workspaces.overlappingDeployPolicyWaitDescription":
    "Дождаться завершения выполняющегося деплоя, а затем сразу перейти к последнему из запущенных деплоев.",
  "workspaces.overlappingDeployPolicyOverride": "Переопределение",
  "workspaces.overlappingDeployPolicyOverrideDescription":
    "Сразу отменить выполняющийся деплой и запустить новый.",
  "workspaces.overlappingDeployPolicySave": "Сохранить",
  "workspaces.overlappingDeployPolicySaving": "Сохранение…",
  "workspaces.overlappingDeployPolicySaved":
    "Политика перекрывающихся деплоев сохранена",
  "workspaces.overlappingDeployPolicyError":
    "Не удалось сохранить политику перекрывающихся деплоев. Повторите попытку.",
  "workspaces.overlappingDeployPolicyAdminOnly":
    "Изменить эту политику могут только администраторы рабочего пространства.",
  "workspaces.orgDowngradePersonRole": "{person} ({role})",
  "workspaces.orgDowngradeIpRuleWorkspace": "это рабочее пространство",
  "workspaces.orgDowngradeIpRuleEnvironment": "окружение {name}",
  "workspaces.orgDowngradeIpRuleService": "сервис {name}",
  "workspaces.orgPlanOnPrimaryError":
    "Тариф этого рабочего пространства — тариф его организации. Измените его в основном рабочем пространстве организации.",
  "workspaces.orgPlanSecondaryNote":
    "Входит в тариф вашей организации. Тарифом и оплатой управляет основное рабочее пространство организации.",
  "workspaces.orgPlanPrimarySettingsLink":
    "Перейти в основное рабочее пространство",
  "workspaces.orgPlanPrimaryBillingLink":
    "Перейти к оплате основного рабочего пространства",
  "workspaces.privacyTitle": "Доступ к рабочему пространству",
  "workspaces.privacyDescription":
    "Выберите, кто из вашей организации может присоединиться к этому рабочему пространству.",
  "workspaces.privacyPublic": "Открытое",
  "workspaces.privacyPublicDescription":
    "Любой участник вашей организации может сам добавить себя в это рабочее пространство.",
  "workspaces.privacyInviteOnly": "Только по приглашению",
  "workspaces.privacyInviteOnlyDescription":
    "Приглашать людей в это рабочее пространство могут только его администраторы.",
  "workspaces.privacySave": "Сохранить",
  "workspaces.privacySaving": "Сохранение…",
  "workspaces.privacySaved":
    "Настройка доступа к рабочему пространству сохранена",
  "workspaces.privacyError":
    "Не удалось сохранить настройку доступа к рабочему пространству. Повторите попытку.",
  "workspaces.loginRequirementRequiredByOrganization":
    "Этого требует {organization} во всех своих рабочих пространствах.",
  "workspaces.loginRequirementOrganizationSettingsLink":
    "Изменить в настройках организации",
  "workspaces.loginMethodRequiredByOrganization":
    "{organization} требует использовать для входа «{methods}» во всех своих рабочих пространствах.",
  "workspaces.loginMethodRequiredTitle":
    "Войдите с помощью {methods}, чтобы получить доступ к этой команде",
  "workspaces.loginMethodRequiredBody":
    "Эта команда требует входа с помощью {methods}. Пока вы не войдёте нужным способом, у вас не будет доступа к этой команде.",
  "workspaces.requiredDialogSettings": "Перейти в настройки",
  "workspaces.loginMethodRequiredSignOut": "Выйти и войти снова",
  "workspaces.twoFactorRequiredTitle":
    "Включите двухфакторную аутентификацию, чтобы получить доступ к этой команде",
  "workspaces.twoFactorRequiredBody":
    "Эта команда требует двухфакторной аутентификации. Пока вы не включите её в своём личном аккаунте, у вас не будет доступа к этой команде.",
  "workspaces.twoFactorSetupTitle":
    "Пора настроить двухфакторную аутентификацию для вашего аккаунта",
  "workspaces.twoFactorSetupBodyOne":
    "Ваша команда теперь требует двухфакторной аутентификации. Пока вы не включите 2FA, у вас не будет доступа к этой команде и её ресурсам.",
  "workspaces.twoFactorSetupBodyMany":
    "Ваши команды теперь требуют двухфакторной аутентификации. Пока вы не включите 2FA, у вас не будет доступа к этим командам и их ресурсам.",
  "workspaces.loginMethodNamePassword": "электронной почты и пароля",
  "workspaces.loginMethodNameGoogle": "Google",
  "workspaces.updatePlanPageTitle": "Изменить тариф",
  "workspaces.updatePlanTitle": "Изменить тариф для {name}",
  "workspaces.updatePlanConfirmTitle": "Изменить тариф для {name}",
  "workspaces.updatePlanBack": "Назад",
  "workspaces.updatePlanSelectTitle": "Выберите тариф",
  "workspaces.updatePlanCompare":
    "Подробнее о тарифах и их сравнение — на нашей {link}.",
  "workspaces.updatePlanPricingLink": "странице цен",
  "workspaces.updatePlanPaymentTitle": "Способ оплаты",
  "workspaces.updatePlanCardRequired":
    "Для этого тарифа рабочего пространства нужна карта для платных сервисов и вычислений.",
  "workspaces.updatePlanHowBillingWorks": "Как устроена оплата",
  "workspaces.updatePlanWorkspaceBillingTitle": "Оплата рабочего пространства",
  "workspaces.updatePlanWorkspaceBillingBody":
    "Оплата ведётся отдельно для каждого рабочего пространства. С вашей карты будут списываться платежи за платные сервисы и вычисления в этом рабочем пространстве.",
  "workspaces.updatePlanErrorsSummary":
    "В выбранных параметрах есть ошибки. Проверьте и исправьте их, чтобы продолжить.",
  "workspaces.updatePlanErrorPrefix": "Произошла ошибка. {message}",
  "workspaces.updatePlanPaymentRequired":
    "Добавьте действующую карту, чтобы перейти на платный тариф.",
  "workspaces.updatePlanServerError":
    "Ошибка сервера при отправке. Попробуйте ещё раз",
  "workspaces.updatePlanSubmit": "Выбрать тариф",
  "workspaces.updatePlanCancel": "Отмена",
  "workspaces.updatePlanNoPermission":
    "Ваша роль не позволяет менять тариф этого рабочего пространства. Обратитесь к администратору.",
  "workspaces.planCurrentBadge": "Текущий тариф",
  "workspaces.planNewBadge": "Новый тариф",
  "workspaces.planContact": "Связаться с нами",
  "workspaces.updatePlanSummaryTitle": "Сводка нового тарифа",
  "workspaces.updatePlanConfirmDowngradeTitle": "Подтвердите понижение тарифа",
  "workspaces.updatePlanConfirmChangesIncluding":
    "Чтобы начать изменение тарифа, включая:",
  "workspaces.updatePlanConfirmTypeAfterList":
    "Введите {phrase} в текстовое поле и нажмите кнопку подтверждения.",
  "workspaces.updatePlanConfirmType":
    "Чтобы начать изменение тарифа, введите {phrase} в текстовое поле и нажмите кнопку подтверждения.",
  "workspaces.updatePlanConfirmSubmit": "Подтвердить",
  "workspaces.updatePlanErrorTitle": "Произошла ошибка.",
  "workspaces.updatePlanError": "Ошибка при обновлении тарифа.",
  "workspaces.updatePlanRemovesOrganization": "Организация будет удалена.",
  "workspaces.updatePlanRemovesOrganizationDetail":
    "Функции уровня организации отключатся, а это рабочее пространство продолжит работать как самостоятельное.",
  "workspaces.planEffectItemsAndMore_one": "{items} и ещё {count}",
  "workspaces.planEffectItemsAndMore_few": "{items} и ещё {count}",
  "workspaces.planEffectItemsAndMore_many": "{items} и ещё {count}",
  "workspaces.planEffectItemsAndMore_other": "{items} и ещё {count}",
  "workspaces.planEffectOrgLoginEnforcementLead":
    "Требования к входу на уровне организации будут сняты.",
  "workspaces.planEffectOrgLoginEnforcementDetail":
    "Участники смогут использовать другие способы входа согласно настройкам рабочего пространства.",
  "workspaces.planEffectLoginEnforcementLead":
    "Требования к входу в рабочее пространство будут отключены.",
  "workspaces.planEffectLoginEnforcementDetail":
    "Участники смогут входить без {list}.",
  "workspaces.planEffectLoginEnforcementTwoFactor":
    "двухфакторной аутентификации",
  "workspaces.planEffectLoginEnforcementGoogleLogin": "входа через Google",
  "workspaces.planEffectPitrRetentionLead":
    "Срок хранения для восстановления на момент времени сократится с {from} дн. до {to} дн.",
  "workspaces.planEffectPitrRetentionDetail":
    "Платные базы данных Postgres можно будет восстановить только в пределах последних {to} дн.",
  "workspaces.planEffectPitrRetentionAffectedDetail_one":
    "Затронет {count} базу данных ({list}).",
  "workspaces.planEffectPitrRetentionAffectedDetail_few":
    "Затронет {count} базы данных ({list}).",
  "workspaces.planEffectPitrRetentionAffectedDetail_many":
    "Затронет {count} баз данных ({list}).",
  "workspaces.planEffectPitrRetentionAffectedDetail_other":
    "Затронет {count} баз данных ({list}).",
  "workspaces.planEffectLogsMetricsRetentionLead":
    "Срок хранения логов и метрик сократится с {from} дн. до {to} дн.",
  "workspaces.planEffectLogsMetricsRetentionDetail":
    "Логи и метрики старше {to} дн. станут недоступны.",
  "workspaces.planEffectKeptBuildsLead":
    "Количество сохраняемых сборок для мгновенного отката сократится с {from} до {to}.",
  "workspaces.planEffectKeptBuildsDetail":
    "Более старые сборки сверх последних {to} для каждого сервиса будут удалены.",
  "workspaces.planEffectAutoscalingActiveLead":
    "Автомасштабирование будет отключено",
  "workspaces.planEffectAutoscalingActiveDetail_one":
    "для {count} активного сервиса ({list}). Сервис вернётся к заданному вручную числу экземпляров.",
  "workspaces.planEffectAutoscalingActiveDetail_few":
    "для {count} активных сервисов ({list}). Сервисы вернутся к заданному вручную числу экземпляров.",
  "workspaces.planEffectAutoscalingActiveDetail_many":
    "для {count} активных сервисов ({list}). Сервисы вернутся к заданному вручную числу экземпляров.",
  "workspaces.planEffectAutoscalingActiveDetail_other":
    "для {count} активных сервисов ({list}). Сервисы вернутся к заданному вручную числу экземпляров.",
  "workspaces.planEffectAutoscalingUnavailableLead":
    "Автомасштабирование станет недоступно.",
  "workspaces.planEffectAutoscalingUnavailableDetail":
    "В дальнейшем вы сможете настраивать число инстансов вручную.",
  "workspaces.planEffectWebhooksExistingLead":
    "Добавление новых вебхуков станет недоступно.",
  "workspaces.planEffectWebhooksExistingDetail":
    "Существующие вебхуки ({list}) продолжат доставку, но добавлять новые будет нельзя.",
  "workspaces.planEffectWebhooksUnavailableLead": "Вебхуки станут недоступны.",
  "workspaces.planEffectWebhooksUnavailableDetail":
    "На тарифе Hobby нельзя добавлять адреса вебхуков.",
  "workspaces.planEffectWebhooksLimitLead":
    "Лимит адресов вебхуков сократится с {from} до {to}.",
  "workspaces.planEffectWebhooksLimitExistingDetail":
    "Существующие вебхуки ({list}) продолжат доставку, но добавить ещё один можно будет только когда их останется меньше {to}.",
  "workspaces.planEffectWebhooksLimitOneDetail":
    "Вы сможете настроить до {to} адреса вебхука.",
  "workspaces.planEffectWebhooksLimitManyDetail":
    "Вы сможете настроить до {to} адресов вебхуков.",
  "workspaces.planEffectRequestLogsLead":
    "Логи HTTP-запросов и метрики задержки станут недоступны.",
  "workspaces.planEffectRequestLogsDetail":
    "Тариф Hobby включает только базовые логи приложений и метрики ресурсов.",
  "workspaces.planEffectAuditLogsLead":
    "Журнал аудита рабочего пространства станет недоступен.",
  "workspaces.planEffectAuditLogsDetail":
    "При последующем повышении тарифа история аудита начнётся заново с даты перехода.",
  "workspaces.planEffectManagedOidcLead":
    "Токены управляемого OIDC перестанут монтироваться",
  "workspaces.planEffectManagedOidcDetail_one":
    "при следующем деплое для {count} сервиса ({list}).",
  "workspaces.planEffectManagedOidcDetail_few":
    "при следующем деплое для {count} сервисов ({list}).",
  "workspaces.planEffectManagedOidcDetail_many":
    "при следующем деплое для {count} сервисов ({list}).",
  "workspaces.planEffectManagedOidcDetail_other":
    "при следующем деплое для {count} сервисов ({list}).",
  "workspaces.planEffectBillingEmailLead":
    "Пользовательский email для счетов будет сброшен.",
  "workspaces.planEffectBillingEmailDetail":
    "Счета и платёжные уведомления будут отправляться на email аккаунта владельца рабочего пространства.",
  "workspaces.planEffectCustomDomainsLead":
    "Пользовательские домены сверх {to} будут тарифицироваться.",
  "workspaces.planEffectCustomDomainsDetail":
    "Сейчас пользовательских доменов в этом рабочем пространстве: {from}; домены сверх включённых {to} оплачиваются по {price}/домен в месяц.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_one":
    "{count} рабочее пространство ({list}) превышает лимит в {to} включённых пользовательских доменов; домены сверх {to} на рабочее пространство оплачиваются по {price}/домен в месяц.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_few":
    "{count} рабочих пространства ({list}) превышают лимит в {to} включённых пользовательских доменов; домены сверх {to} на рабочее пространство оплачиваются по {price}/домен в месяц.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_many":
    "{count} рабочих пространств ({list}) превышают лимит в {to} включённых пользовательских доменов; домены сверх {to} на рабочее пространство оплачиваются по {price}/домен в месяц.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_other":
    "{count} рабочих пространств ({list}) превышают лимит в {to} включённых пользовательских доменов; домены сверх {to} на рабочее пространство оплачиваются по {price}/домен в месяц.",
  "workspaces.planEffectAgentIdleTimeoutLead":
    "Пользовательский таймаут простоя сессий агентов станет недоступен.",
  "workspaces.planEffectAgentIdleTimeoutDetail":
    "Новые сессии агентов будут использовать стандартный таймаут простоя 5 минут.",
  "workspaces.planUpdated":
    "Теперь ваше рабочее пространство на тарифе {plan}.",
  "workspaces.planUpdatedWelcome": "Добро пожаловать на тариф {plan}.",
  "workspaces.planComparisonCurrent": "Текущий тариф",
  "workspaces.planComparisonNew": "Новый тариф",
  "workspaces.planComparisonHighlights": "Основное",
  "workspaces.planComparisonMissing": "Не входит:",
  "workspaces.planHighlightJustForMe": "Только для меня",
  "workspaces.planHighlightUnlimitedMembers": "Неограниченное число участников",
  "workspaces.planHighlightIncludedDomains":
    "Включено пользовательских доменов: {included}, далее {price} за домен",
  "workspaces.planHighlightUnlimitedDomains":
    "Неограниченное число пользовательских доменов",
  "workspaces.planHighlightTwoEnvironments": "2 окружения на проект",
  "workspaces.planHighlightUnlimitedEnvironments":
    "Неограниченное число проектов и окружений",
  "workspaces.planHighlightRetention": "Логи и метрики за {days} дн.",
  "workspaces.planHighlightBasicLogs": "Базовые логи и метрики",
  "workspaces.planHighlightRequestLogs":
    "Логи HTTP-запросов и метрики времени ответа",
  "workspaces.planHighlightKeptBuilds":
    "Хранится сборок для мгновенного отката: {builds}",
  "workspaces.planHighlightAuditLogs": "Журнал аудита рабочего пространства",
  "workspaces.planHighlightOrganization":
    "Организация: дополнительные рабочие пространства, роли и правила входящих IP",
  "workspaces.planBlockerMemberLimitTitle":
    "Слишком много пользователей в команде.",
  "workspaces.planBlockerMemberLimitOne":
    "В рабочем пространстве {plan} может быть только 1 пользователь.",
  "workspaces.planBlockerMemberLimitMany":
    "В рабочем пространстве {plan} может быть не более {limit} польз.",
  "workspaces.planBlockerUpdateTeamMembers": "Изменить участников",
  "workspaces.planBlockerServiceLimitTitle":
    "Слишком много сервисов в рабочем пространстве.",
  "workspaces.planBlockerServiceLimit":
    "В рабочем пространстве {plan} может быть не более {limit} сервисов.",
  "workspaces.planBlockerUpdateServices": "Изменить сервисы",
  "workspaces.planBlockerWorkspaceLimitTitle":
    "Слишком много рабочих пространств Hobby.",
  "workspaces.planBlockerWorkspaceLimit":
    "Нельзя иметь больше {limit} рабочих пространств Hobby. Перейдите на другой тариф или удалите другое пространство Hobby.",
  "workspaces.planBlockerWorkspaceLimitsDocs": "Лимиты рабочих пространств",
  "workspaces.planBlockerWorkspacesTitle": "Слишком много рабочих пространств.",
  "workspaces.planBlockerWorkspaces":
    "{plan} не поддерживает больше одного рабочего пространства.",
  "workspaces.planBlockerUpdateWorkspaces": "Изменить рабочие пространства",
  "workspaces.planBlockerOwnerTitle":
    "Изменить тариф организации могут только владельцы.",
  "workspaces.planBlockerOwner":
    "Тариф этого рабочего пространства — тариф организации. Попросите владельца организации изменить его.",
  "workspaces.planBlockerViewOrgMembers": "Посмотреть участников организации",
  "workspaces.planBlockerRolesTitle":
    "Нельзя понизить тариф, пока используются недоступные роли",
  "workspaces.planBlockerRolesOne":
    "{plan} не поддерживает роль {roles}. Чтобы понизить тариф, сначала смените роль затронутых участников и ожидающих приглашений на Developer или Admin.",
  "workspaces.planBlockerRolesMany":
    "{plan} не поддерживает роли {roles}. Чтобы понизить тариф, сначала смените роль затронутых участников и ожидающих приглашений на Developer или Admin.",
  "workspaces.planBlockerIpRulesTitle":
    "Перед понижением тарифа нужно удалить списки разрешённых IP.",
  "workspaces.planBlockerIpRules":
    "Перед сменой тарифа удалите все настройки списков разрешённых IP из рабочего пространства, окружений и сервисов.",
  "workspaces.planBlockerUpdateIpRules": "Изменить правила входящих IP",
  "workspaces.planBlockerOtherTitle": "Этот тариф пока нельзя выбрать.",
  "workspaces.planBlockerOther":
    "Это рабочее пространство пока не укладывается в лимиты тарифа {plan}.",
  "workspaces.paywallUpgrade": "Повысить тариф",
  "workspaces.paywallLearnMore": "Подробнее",
};

export default ruWorkspaces;
