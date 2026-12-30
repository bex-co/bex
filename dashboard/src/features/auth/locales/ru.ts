const ruAuth: Record<string, string> = {
  "auth.loginTitle": "С возвращением",
  "auth.loginSubtitle": "Войдите в свой аккаунт",
  "auth.registerTitle": "Создайте аккаунт",
  "auth.registerSubtitle": "Введите свои данные, чтобы начать",
  "auth.alreadySignedInTitle": "Вход уже выполнен",
  "auth.loginSignedInSubtitle":
    "В этом браузере выполнен вход как {email}, поэтому этот вход нельзя продолжить. Если использовать другой аккаунт, из этого будет выполнен выход, и вы войдёте заново.",
  "auth.registerSignedInSubtitle":
    "В этом браузере выполнен вход как {email}, поэтому эту регистрацию нельзя продолжить. Если использовать другой аккаунт, из этого будет выполнен выход, и вы зарегистрируетесь заново с новым кодом.",
  "auth.forgotPasswordTitle": "Сброс пароля",
  "auth.forgotPasswordSubtitle":
    "Введите адрес эл. почты вашего аккаунта, чтобы получить одноразовый код доступа",
  "auth.forgotPasswordSignedInSubtitle":
    "В этом браузере выполнен вход как {email}, поэтому этот сброс пароля нельзя продолжить. Сначала выйдите, затем сбросьте пароль этого или другого аккаунта с помощью кода из письма.",
  "auth.forgotPasswordSignOut": "Выйти и сбросить пароль",
  "auth.resetPasswordTitle": "Задайте новый пароль",
  "auth.registerResetPassword": "Сбросить или задать пароль",
  "auth.verificationTitle": "Подтвердите адрес эл. почты",
  "auth.verificationSubtitle":
    "Введите адрес эл. почты, связанный с вашим аккаунтом, чтобы продолжить",
  "auth.verificationRequiredSubtitle":
    "Подтвердите адрес эл. почты, чтобы продолжить пользоваться bex",
  "auth.verificationWrongAccount": "Не ваш аккаунт?",
  "auth.verificationSignOut": "Выйти",
  "auth.settingsTitle": "Настройки",
  "auth.settingsSubtitle":
    "Управляйте профилем, интеграциями, доступом и безопасностью.",
  "auth.settingsNavigation": "Разделы настроек",
  "auth.accountSection": "Аккаунт",
  "auth.accountSectionSubtitle":
    "Обновите профиль, пароль и двухфакторную аутентификацию.",
  "auth.appearanceSection": "Оформление",
  "auth.appearanceSectionSubtitle":
    "Выберите, как выглядит панель. Выбор сохраняется в вашей учётной записи.",
  "auth.dashboardTheme": "Тема панели",
  "auth.dashboardThemeSystem": "Системная (по умолчанию)",
  "auth.logExplorerTheme": "Тема обозревателя логов",
  "auth.logExplorerThemeMatch": "Как у панели (по умолчанию)",
  "auth.highContrastMode": "Режим высокой контрастности",
  "auth.highContrastModeDescription": "Делает интерактивные элементы заметнее.",
  "auth.highContrastEnabled": "Включено",
  "auth.highContrastDisabled": "Выключено",
  "auth.appearanceEdit": "Изменить",
  "auth.appearanceCancel": "Отменить",
  "auth.appearanceSaveChanges": "Сохранить изменения",
  "auth.appearanceSaving": "Сохранение",
  "auth.integrationsSection": "Интеграции",
  "auth.integrationsSectionSubtitle":
    "Подключите систему управления исходным кодом.",
  "auth.accessSection": "Учётные данные доступа",
  "auth.accessSectionSubtitle":
    "Управляйте программным доступом и SSH-идентификаторами.",
  "auth.securityComplianceSection": "Безопасность",
  "auth.securityComplianceSectionSubtitle":
    "Средства безопасности аккаунта: подключённые агенты и активные сессии.",
  "auth.dangerZoneSection": "Опасная зона",
  "auth.dangerZoneSectionSubtitle":
    "Безвозвратно удалите аккаунт и отзовите весь доступ.",
  "auth.deleteAccountTitle": "Удалить аккаунт",
  "auth.deleteAccountDescription":
    "Это безвозвратно удалит вашу учётную запись, учётные данные и рабочие пространства, в которых вы единственный участник. Общие рабочие пространства останутся доступными другим их администраторам.",
  "auth.deleteAccountWillDelete": "Эти рабочие пространства будут удалены",
  "auth.deleteAccountWillLeave": "Вы покинете эти рабочие пространства",
  "auth.deleteAccountBlockedTitle":
    "Сначала разберитесь с владением рабочими пространствами",
  "auth.deleteAccountBlockedDescription":
    "В каждом из рабочих пространств ниже есть другие участники, но нет другого администратора. Назначьте администратором другого участника, удалите остальных участников или удалите рабочее пространство, прежде чем удалять аккаунт.",
  "auth.deleteAccountBlockedAction": "Открыть настройки",
  "auth.deleteAccountBlockedOrganizationPrimary":
    "Каждое рабочее пространство ниже — основное в организации, которой пользуются другие. Прежде чем удалять аккаунт, назначьте администратором другого его участника или попросите другого владельца организации присоединиться к нему как администратор. Если вы единственный владелец, сначала сделайте владельцем кого-то другого.",
  "auth.deleteAccountBlockedLastOrganizationOwner":
    "У организации каждого рабочего пространства ниже нет владельцев, кроме вас. Прежде чем удалять аккаунт, сделайте владельцем организации кого-то другого.",
  "auth.deleteAccountBlockedOrganizationAction":
    "Открыть участников организации",
  "auth.deleteAccountConfirmLabel": "Введите {phrase} ниже для подтверждения.",
  "auth.deleteAccountSubmit": "Удалить мой аккаунт",
  "auth.deleteAccountErrorTitle": "Не удалось начать удаление аккаунта",
  "auth.deleteAccountError":
    "Нам не удалось начать удаление аккаунта. Повторите попытку.",
  "auth.deleteAccountPreviewErrorTitle":
    "Предварительный просмотр удаления недоступен",
  "auth.deleteAccountPreviewError":
    "Мы не смогли безопасно определить, что произойдёт с вашими рабочими пространствами. Ничего не удалено.",
  "auth.deleteAccountRetry": "Повторить",
  "auth.errorTitle": "Что-то пошло не так",
  "auth.errorSubtitle": "Нам не удалось завершить этот шаг.",
  "auth.errorGeneric":
    "Шаг входа истёк или не удалось его завершить. Начните заново со страницы входа.",
  "auth.errorBackToSignIn": "Назад ко входу",
  "auth.errorFlowExpired":
    "Этот шаг входа занял слишком много времени и истёк. Начните заново со страницы входа.",
  "auth.errorCsrf":
    "Проверка безопасности браузера не совпала — обычно из-за второй вкладки или очищенных cookie. Начните заново со страницы входа.",
  "auth.errorIdentityMismatch":
    "Этот шаг относится к другому аккаунту, не к тому, в который выполнен вход. Выйдите и начните заново.",
  "auth.errorReturnToForbidden": "Адрес для возврата после входа не разрешён.",
  "auth.accountDeletedTitle": "Удаление аккаунта начато",
  "auth.accountDeletedSubtitle": "Вы безопасно вышли из аккаунта.",
  "auth.accountDeletedStatus":
    "Ваши рабочие пространства и учётные данные удаляются. Эту страницу можно закрыть; дополнительных действий не требуется.",
  "auth.accountDeletedHome": "Вернуться в bex",
  "auth.loggingOutTitle": "Выход...",
  "auth.loggingOutSubtitle": "Завершаем вашу сессию, одну секунду.",
  "auth.loggedOutTitle": "Вы вышли",
  "auth.loggedOutSubtitle": "Переход на страницу входа…",
  "auth.logoutFailedTitle": "Не удалось выйти",
  "auth.logoutFailedSubtitle":
    "Нам не удалось завершить вашу сессию. Возможно, вы всё ещё в аккаунте — повторите попытку.",
  "auth.logoutRetry": "Повторить",
  "auth.logoutConfirmTitle": "Выйти?",
  "auth.logoutConfirmSubtitle": "Вы уверены, что хотите завершить сессию?",
  "auth.logoutConfirm": "Выйти",
  "auth.logoutCancel": "Отменить",
  "auth.logoutTitle": "Выйти",
  "auth.featureSecureTitle": "Безопасность по умолчанию",
  "auth.featureSecureDescription":
    "Сессиями управляет Ory Kratos — проверенная временем инфраструктура идентификации, а не самодельная система аутентификации.",
  "auth.featureDashboardTitle": "Одна панель для всех сервисов",
  "auth.featureDashboardDescription":
    "Развёртывайте, отслеживайте и контролируйте всё, что работает на bex, из одного места.",
  "auth.featureOpenSourceTitle": "Создано в открытую",
  "auth.featureOpenSourceDescription": "bex — открытая альтернатива Render.",
  "auth.consentTitle": "Разрешить доступ",
  "auth.consentSubtitle":
    "{client} запрашивает право действовать от вашего имени в bex.",
  "auth.consentThirdPartyClient":
    "bex не владеет приложением {client} и не управляет им.",
  "auth.consentPlatformClient":
    "Разрешайте, только если вы только что сами начали вход из этого приложения.",
  "auth.consentDeviceLogin":
    "Разрешайте, только если вы только что сами запустили bex login или render login и этот код совпадает с кодом в терминале.",
  "auth.consentDeviceCode": "Код этого входа",
  "auth.consentClientId": "ID клиента",
  "auth.consentRedirectOrigin": "Адрес получения кода авторизации",
  "auth.consentNoRedirectOrigin": "Без перенаправления (device flow)",
  "auth.consentScopesTitle": "Запрашиваемые права",
  "auth.consentScopeOpenid": "Подтвердить, кто вы",
  "auth.consentScopeOfflineAccess":
    "Оставаться подключённым без повторных запросов (refresh-токен)",
  "auth.consentScopeProfile": "Читать ваш базовый профиль",
  "auth.consentScopeEmail": "Читать ваш адрес эл. почты",
  "auth.consentScopeRead":
    "Читать обычные ресурсы рабочего пространства (сервисы, логи, метрики)",
  "auth.consentScopeWrite":
    "Изменять ресурсы рабочего пространства (деплой, перезапуск, создание, удаление)",
  "auth.consentScopeSensitive":
    "Читать секреты и строки подключения (переменные окружения, URL баз данных, файлы)",
  "auth.consentScopeCloudAgents":
    "Запускать облачных агентов для программирования от вашего имени (запускает задачи, которые расходуют вычислительные ресурсы и кредиты модели и используют секреты агентов рабочего пространства, и может отправить ветку)",
  "auth.consentScopeApiCompat":
    "Полный доступ к плоскости управления (совместимость с устаревшими клиентами платформы)",
  "auth.consentAudienceTitle": "Где работает токен",
  "auth.consentRememberHint":
    "Разрешение запоминается на час — после этого агент спросит снова.",
  "auth.consentApprove": "Разрешить",
  "auth.consentDeny": "Отклонить",
  "auth.consentFailed":
    "При выполнении что-то пошло не так. Повторите попытку.",
  "auth.consentExpiredTitle": "Авторизация истекла",
  "auth.consentExpiredSubtitle":
    "Начните подключение заново из приложения, которое отправило вас сюда.",
  "auth.consentExpiredAccountReady":
    "Ваш аккаунт готов, но срок запроса приложения истёк. Начните подключение заново из приложения, которое отправило вас сюда.",
  "auth.consentInvalidRequestTitle": "Недопустимый запрос авторизации",
  "auth.consentPkceRequiredSubtitle":
    "В запросе этого приложения отсутствуют необходимые параметры безопасности. Свяжитесь с разработчиком приложения.",
  "auth.consentScopeRequiredSubtitle":
    "Это приложение запросило доступ к API, не указав, что ему нужно. Оно должно запросить хотя бы одно из: {scopes}.",
  "auth.consentUnavailableTitle": "Авторизация недоступна",
  "auth.consentUnavailableSubtitle":
    "Скоро это должно решиться — повторите попытку чуть позже.",
  "auth.consentSwitchAccount": "Выйти и использовать другой аккаунт",
  "auth.consentChooseAccountTitle": "Выберите аккаунт",
  "auth.consentChooseAccountSubtitle":
    "{client} получит доступ к выбранному аккаунту.",
  "auth.consentContinueAs": "Продолжить как {email}",
  "auth.consentUseAnotherAccount": "Использовать другой аккаунт",
  "auth.consentWrongUserTitle": "Выполнен вход не в тот аккаунт",
  "auth.consentWrongUserSubtitle":
    "Сессия этого браузера относится к другому аккаунту, не к тому, который начал эту авторизацию. Выйдите и повторите попытку.",
  "auth.deviceSuccessTitle": "Устройство подключено",
  "auth.deviceTitle": "Подключить устройство",
  "auth.devicePairing": "Проверяем код…",
  "auth.deviceContinue": "Продолжить",
  "auth.deviceExpiredTitle": "Код устройства истёк",
  "auth.deviceExpiredSubtitle":
    "Для этой страницы нужен код устройства, либо срок его действия истёк. Начните вход заново на своём устройстве.",
  "auth.deviceUnavailableTitle": "Авторизация устройства недоступна",
  "auth.deviceUnavailableSubtitle":
    "Скоро это должно решиться — повторите попытку чуть позже.",
  "auth.deviceRefusedTitle": "В авторизации отказано",
  "auth.deviceRefusedSubtitle":
    "Не удалось проверить этот запрос устройства. Начните вход заново на своём устройстве.",
  "auth.deviceDeniedTitle": "Вход не разрешён",
  "auth.deviceDeniedSubtitle":
    "Устройство не получило доступ к вашему аккаунту. Команда в терминале ждёт, пока не истечёт срок действия кода. Чтобы остановить её сейчас, нажмите Ctrl+C.",
  "auth.deviceSuccessSubtitle": "Авторизация в браузере завершена.",
  "auth.deviceSuccessHint":
    "Вернитесь в приложение, в которое входите, чтобы продолжить.",
  "auth.deviceSuccessWaiting": "Ожидание авторизации в браузере…",
  "auth.deviceSuccessDone": "Авторизация завершена. Вы вошли.",
  "auth.deviceSuccessClose": "Эту вкладку можно закрыть.",
  "auth.deviceSuccessDashboard": "Открыть панель",
  "auth.profileEmailLabel": "Эл. почта",
  "auth.profileEmailPlaceholder": "Введите адрес эл. почты",
  "auth.profileNameLabel": "Имя",
  "auth.profileNamePlaceholder": "Введите своё имя",
  "auth.inputPlaceholder": "Введите: {placeholder}",
  "auth.showPassword": "Показать пароль",
  "auth.hidePassword": "Скрыть пароль",
  "auth.ssoMoreOptions": "Другие варианты",
  "auth.ssoContinueWith": "Или продолжите с помощью",
  "auth.emailChangeOff": "Сейчас изменить адрес электронной почты нельзя.",
  "auth.settingsGuardUnlinkRefused":
    "Вы не можете отключить аккаунт Google, пока состоите в рабочем пространстве, где требуется вход через Google. Сначала покиньте эти рабочие пространства: {workspaces}.",
  "auth.settingsGuardLinkUnverified":
    "Подтвердите адрес электронной почты, прежде чем подключать другой способ входа.",
  "auth.providerEmailUnverified":
    "Адрес электронной почты этого аккаунта не подтверждён. Подтвердите его у провайдера и повторите попытку или зарегистрируйтесь по адресу электронной почты.",
  "auth.submitThrottled":
    "Слишком много попыток. Повторите попытку через несколько минут.",
  "auth.submitUnanswered": "Ответ не пришёл. Повторите попытку чуть позже.",
  "auth.signedInMeanwhile":
    "В этом браузере уже выполнен вход. Перезагрузите страницу.",
  "auth.securityKeyNameMissing":
    "Введите название ключа безопасности и повторите попытку.",
  "auth.accountTwoFactorRequiredTitle":
    "Требуется двухфакторная аутентификация",
  "auth.accountTwoFactorRequiredBody":
    "Включите двухфакторную аутентификацию для доступа к командам, которые её требуют: {teams}",
  "auth.accountTwoFactorMoreTeams": "{teams} и ещё {count}…",
  "auth.accountTwoFactorSetup": "Включить двухфакторную аутентификацию",
};

export default ruAuth;
