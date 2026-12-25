const ruGit: Record<string, string> = {
  "git.title": "Подключить GitHub",
  "git.description":
    "Подключите аккаунт GitHub, чтобы развёртывать приватные репозитории и получать деплой при пуше без настройки для каждого установленного репозитория.",
  "git.connectedBadge": "Подключено",
  "git.disconnectedBody":
    "Подключите аккаунты и организации GitHub, из которых деплоит это рабочее пространство. Вы будете перенаправлены на GitHub.",
  "git.connectButton": "Подключить аккаунт GitHub",
  "git.connectAnotherButton": "Подключить другой аккаунт",
  "git.installAnotherButton": "Установить в другой аккаунт GitHub",
  "git.connectedAs": "Подключено как",
  "git.manageAccess": "Управлять доступом к репозиториям на GitHub",
  "git.disconnectButton": "Отключить",
  "git.disconnectConfirmTitle": "Отключить GitHub?",
  "git.disconnectConfirmBody":
    "Деплой приватных репозиториев и автоматический деплой при пуше прекратятся, пока вы не подключитесь снова. Установка приложения останется на GitHub, пока вы не удалите её там.",
  "git.cancel": "Отмена",
  "git.unavailableTitle": "Интеграция с GitHub не настроена",
  "git.unavailableBody":
    "В этой установке bex не настроено GitHub App. Попросите оператора платформы настроить BEX_GITHUB_APP_ID, BEX_GITHUB_APP_PRIVATE_KEY и BEX_GITHUB_APP_SLUG.",
  "git.errorTitle": "Не удалось загрузить подключение GitHub",
  "git.errorBody": "Что-то пошло не так. Повторите попытку через минуту.",
  "git.connectError": "Не удалось начать подключение GitHub.",
  "git.callbackErrorTitle": "Подключение GitHub не завершено",
  "git.callbackErrorExpired":
    "Срок действия этого запроса на подключение истёк. Нажмите «Подключить аккаунт GitHub», чтобы повторить попытку.",
  "git.callbackErrorExpiredInstalled":
    "GitHub установил приложение, но срок действия этого запроса на подключение истёк до завершения привязки. Нажмите «Подключить аккаунт GitHub» и выберите этот аккаунт, чтобы завершить подключение.",
  "git.callbackErrorInvalid":
    "Не удалось проверить этот запрос на подключение. Нажмите «Подключить аккаунт GitHub», чтобы повторить попытку.",
  "git.callbackErrorLoginRequired":
    "Снова войдите в bex способом входа, который разрешён в этом рабочем пространстве, и нажмите «Подключить аккаунт GitHub», чтобы повторить попытку.",
  "git.callbackErrorMissing":
    "Эта установка GitHub ещё не подключена к рабочему пространству. GitHub не может завершить установку для аккаунта, в котором приложение уже есть. Нажмите «Подключить аккаунт GitHub» и выберите этот аккаунт.",
  "git.callbackErrorNoClaimable":
    "Не найден ни один аккаунт GitHub, которым вы управляете. Убедитесь, что вы авторизовали нужного пользователя GitHub, или сначала установите GitHub App bex на аккаунт.",
  "git.callbackErrorAmbiguous":
    "Найдено несколько аккаунтов GitHub, которыми вы управляете, и выбор не удалось записать. Нажмите «Подключить аккаунт GitHub», чтобы начать заново.",
  "git.claimSelectionTitle": "Выберите аккаунт GitHub для подключения",
  "git.claimSelectionBody":
    "В этих аккаунтах GitHub установлено GitHub App bex, и вы ими управляете. Выберите аккаунт для подключения к этому рабочему пространству или установите App в другой аккаунт.",
  "git.claimSelectionEmpty":
    "Ни в одном из аккаунтов GitHub, которыми вы управляете, ещё нет GitHub App bex. Установите его в аккаунт, чтобы подключить его.",
  "git.claimSelectionGoneTitle": "Срок действия этого выбора истёк",
  "git.claimSelectionGoneBody":
    "Нажмите «Подключить аккаунт GitHub», чтобы начать заново.",
  "git.selectClaimError": "Не удалось подключить этот аккаунт GitHub.",
  "git.claimConnectedToast":
    "{account} подключён к этому рабочему пространству.",
  "git.callbackErrorGeneric":
    "GitHub не удалось завершить подключение. Нажмите «Подключить аккаунт GitHub», чтобы повторить попытку.",
  "git.callbackErrorInstallRequested":
    "Ваш запрос на установку GitHub App bex отправлен владельцам организации. Когда один из них одобрит его, подключитесь снова.",
  "git.disconnectSuccess": "GitHub отключён.",
  "git.disconnectError": "Не удалось отключить GitHub.",
  "git.credentialsTrigger": "Учётные данные ({count})",
  "git.credentialsMenuLabel": "Учётные данные",
  "git.credentialsAccountsHeading": "Аккаунты и организации",
  "git.repoCount_one": "{count} репозиторий",
  "git.repoCount_few": "{count} репозитория",
  "git.repoCount_many": "{count} репозиториев",
  "git.repoCount_other": "{count} репозитория",
  "git.openInGitHub": "Открыть на GitHub",
  "git.configureInGitHub": "Настроить на GitHub",
  "git.disconnectAccount": "Отключить {account}",
  "git.branchNotFound":
    "Ветка не найдена в этом репозитории. Выберите другую ветку.",
  "git.branchLookupFailed":
    "Не удалось проверить эту ветку. Попробуйте ещё раз.",
};

export default ruGit;
