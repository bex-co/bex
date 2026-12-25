const ruKeyValue: Record<string, string> = {
  "keyvalue.resourceType": "Key Value",
  "keyvalue.statTotal": "Всего хранилищ Key Value",
  "keyvalue.statAvailable": "Доступны",
  "keyvalue.statCreating": "Создаются",
  "keyvalue.cardTitle": "Key Value",
  "keyvalue.colName": "Название",
  "keyvalue.colStatus": "Статус",
  "keyvalue.colPlan": "Тариф вычислений",
  "keyvalue.colVersion": "Версия",
  "keyvalue.colCreated": "Создано",
  "keyvalue.colActions": "Действия",
  "keyvalue.statusAvailable": "Доступно",
  "keyvalue.statusCreating": "Создаётся",
  "keyvalue.statusRestarting": "Перезапускается",
  "keyvalue.statusUnavailable": "Недоступно",
  "keyvalue.statusSuspended": "Приостановлено",
  "keyvalue.statusUnknown": "Неизвестно",
  "keyvalue.statusReasonStatefulSetReadFailed":
    "Не удалось проверить состояние рабочей нагрузки Key Value.",
  "keyvalue.statusReasonStatefulSetFailed":
    "Не удалось обновить рабочую нагрузку Key Value, поэтому последнее изменение не применено.",
  "keyvalue.statusReasonPVCReadFailed":
    "Не удалось проверить состояние тома хранилища.",
  "keyvalue.statusReasonPVCResizeFailed":
    "Не удалось изменить размер тома хранилища Key Value.",
  "keyvalue.statusReasonSecretFailed":
    "Не удалось сохранить данные подключения Key Value.",
  "keyvalue.statusReasonCredentialSecretFailed":
    "Не удалось сохранить учётные данные Key Value.",
  "keyvalue.statusReasonSecretRecreateFailed":
    "Не удалось пересоздать данные подключения Key Value.",
  "keyvalue.statusReasonServiceFailed":
    "Не удалось настроить внутренний адрес Key Value.",
  "keyvalue.statusReasonNetworkPolicyFailed":
    "Не удалось применить сетевую политику Key Value.",
  "keyvalue.statusReasonBackupNetworkPolicyFailed":
    "Не удалось применить сетевую политику задания резервного копирования.",
  "keyvalue.statusReasonBackupCronJobFailed":
    "Не удалось обновить расписание ежедневного резервного копирования.",
  "keyvalue.statusReasonTLSIssuerMissing":
    "Публичный доступ нельзя включить: не настроен издатель сертификатов.",
  "keyvalue.statusReasonCertificateFailed":
    "Не удалось выпустить сертификат для публичного доступа.",
  "keyvalue.statusReasonCertificateCleanupFailed":
    "Не удалось удалить сертификат для публичного доступа.",
  "keyvalue.statusReasonStorageClassMissing":
    "У тома хранилища нет класса хранилища, поэтому он не может расти.",
  "keyvalue.statusReasonStorageClassNotFound":
    "Класс хранилища для тома не найден, поэтому он не может расти.",
  "keyvalue.statusReasonStorageClassNotExpandable":
    "Класс хранилища тома не позволяет ему расти.",
  "keyvalue.statusReasonStorageBlockedByQuota":
    "Том хранилища не может расти: в квоте хранилища рабочего пространства нет места.",
  "keyvalue.statusReasonPersistenceTransitionFailed":
    "Не удалось подготовить сохранённые данные к запуску; данные сохранены, попытка будет повторена.",
  "keyvalue.statusReasonPersistenceSourceUnknown":
    "Режим сохранения хранимых данных неизвестен, поэтому Key Value не запустится, пока оператор платформы не подтвердит его. Данные не изменялись.",
  "keyvalue.statusReasonStorageShrinkRejected":
    "Хранилище Key Value можно только увеличивать: том не может быть меньше текущего размера.",
  "keyvalue.errorTitle": "Не удалось загрузить хранилища Key Value",
  "keyvalue.errorBody":
    "Запрос к bex-api не выполнен. Проверьте подключение и повторите попытку.",
  "keyvalue.emptyTitle": "Хранилищ Key Value пока нет",
  "keyvalue.emptyBody":
    "Создайте первое управляемое хранилище Key Value, и оно появится здесь.",
  "keyvalue.actionsMenu": "Действия для {name}",
  "keyvalue.actionDelete": "Удалить",
  "keyvalue.deleteConfirmTitle": "Удалить инстанс Key Value",
  "keyvalue.deleteConfirmBody":
    "Это действие нельзя отменить. Вы уверены, что хотите удалить этот инстанс Key Value?",
  "keyvalue.deleteConfirmPrompt": "Введите {phrase} ниже для подтверждения.",
  "keyvalue.deleteCancel": "Отмена",
  "keyvalue.deleteConfirm": "Удалить инстанс Key Value",
  "keyvalue.deleteSuccess": "Удаление {name}…",
  "keyvalue.deleteError": "Не удалось удалить {name}. Попробуйте ещё раз.",
  "keyvalue.createButton": "Новый Key Value",
  "keyvalue.createTitle": "Новый Key Value",
  "keyvalue.createDescription":
    "Создайте управляемый инстанс Valkey (совместимый с Redis).",
  "keyvalue.fieldName": "Название",
  "keyvalue.fieldNamePlaceholder": "example-key-value-name",
  "keyvalue.fieldNameError":
    "Введите название длиной до 100 символов без переводов строк и управляющих символов.",
  "keyvalue.fieldPlan": "Тариф вычислений",
  "keyvalue.fieldMaxmemoryPolicy": "Политика maxmemory",
  "keyvalue.fieldMaxmemoryRecommended": "(рекомендуется для кэшей)",
  "keyvalue.fieldMaxmemoryPolicyHint":
    "Как вытесняются ключи, когда хранилище достигает лимита памяти.",
  "keyvalue.fieldPersistenceMode": "Режим сохранения данных",
  "keyvalue.fieldPersistenceModeHint":
    "Как данные сохраняются на диск, чтобы пережить перезапуск.",
  "keyvalue.persistenceJournalSnapshot": "Журнал + снимок",
  "keyvalue.persistenceSnapshot": "Только снимок",
  "keyvalue.persistenceOff": "Выключено",
  "keyvalue.fieldPublic": "Публичный доступ",
  "keyvalue.fieldPublicHint":
    "Разрешить подключения извне вашей частной сети по TLS.",
  "keyvalue.createCancel": "Отмена",
  "keyvalue.createSubmit": "Создать инстанс Key Value",
  "keyvalue.createSuccess": "Создание {name}…",
  "keyvalue.createError": "Не удалось создать {name}. Попробуйте ещё раз.",
  "keyvalue.capLimitTitle": "Достигнут лимит Key Value",
  "keyvalue.capLimitUpgrade": "Перейти на другой тариф",
  "keyvalue.metaTitle": "Сведения",
  "keyvalue.metaId": "ID",
  "keyvalue.metaStatus": "Статус",
  "keyvalue.metaPlan": "Тариф вычислений",
  "keyvalue.metaConnectionLimit": "Лимит подключений",
  "keyvalue.metaVersion": "Версия",
  "keyvalue.metaPublic": "Публичный доступ",
  "keyvalue.metaExternalHost": "Внешний хост",
  "keyvalue.metaCreated": "Создано",
  "keyvalue.yes": "Да",
  "keyvalue.publicPending":
    "Да (внешняя конечная точка открывается: сертификат ожидается)",
  "keyvalue.publicFailed":
    "Да (пока недоступно: не удалось выпустить сертификат)",
  "keyvalue.no": "Нет",
  "keyvalue.connTitle": "Подключения",
  "keyvalue.connDescription":
    "Строки подключения к этому хранилищу Key Value. Показываются только по запросу, автоматически никогда.",
  "keyvalue.internalAuthOff": "Внутренним подключениям пароль не нужен.",
  "keyvalue.internalAuthOn": "Внутренним подключениям нужен пароль.",
  "keyvalue.internalAuthEnable": "Включить внутреннюю аутентификацию",
  "keyvalue.internalAuthConfirmTitle": "Включить внутреннюю аутентификацию?",
  "keyvalue.internalAuthConfirmBody":
    "Всем внутренним подключениям потребуется пароль. Существующие подключения, использующие URL без аутентификации, перестанут работать, а связанные сервисы получат новый URL при следующем деплое; обновите их, указав URL из данных подключения. Это действие нельзя отменить.",
  "keyvalue.internalAuthEnabled":
    "Внутренняя аутентификация для {name} включена.",
  "keyvalue.internalAuthError":
    "Не удалось включить внутреннюю аутентификацию. Попробуйте ещё раз.",
  "keyvalue.connReveal": "Показать данные подключения",
  "keyvalue.connHide": "Скрыть данные подключения",
  "keyvalue.connInternal": "Внутренний URL Key Value",
  "keyvalue.connExternal": "Внешний URL Key Value",
  "keyvalue.connExternalPending":
    "Внешний доступ включается: выпускается публично доверенный сертификат (обычно несколько минут). Внешний URL и команда CLI подключатся, когда хранилище начнёт принимать TLS-подключения; до этого оно доступно только вашим сервисам по внутреннему URL. Скройте и покажите снова, чтобы обновить.",
  "keyvalue.connExternalFailed":
    "Внешний URL и команда CLI пока не подключаются: не удалось выпустить публично доверенный сертификат этого хранилища, и bex повторяет попытку автоматически. Пока это не удастся, хранилище доступно только вашим сервисам по внутреннему URL.",
  "keyvalue.connExternalUnavailable":
    "Не публично. Добавьте правило входящих IP в разделе «Сеть», чтобы включить внешний доступ.",
  "keyvalue.connCli": "Команда Valkey CLI",
  "keyvalue.connErrorTitle": "Не удалось загрузить данные подключения",
  "keyvalue.connErrorBody":
    "Возможно, хранилище ещё создаётся или у вас нет прав на просмотр его учётных данных.",
  "keyvalue.copied": "Скопировано в буфер обмена",
  "keyvalue.copyError": "Не удалось скопировать в буфер обмена",
  "keyvalue.dangerDelete": "Удалить инстанс Key Value",
  "keyvalue.actionSuspend": "Приостановить инстанс Key Value",
  "keyvalue.actionResume": "Возобновить инстанс Key Value",
  "keyvalue.confirmSuspendTitle": "Приостановить инстанс Key Value",
  "keyvalue.confirmSuspendBody":
    "Вы уверены, что хотите приостановить этот инстанс Key Value?",
  "keyvalue.confirmSuspendDetail":
    "Подтвердите, что хотите приостановить {name}. Активные подключения будут разорваны, а возобновить инстанс можно в любой момент. Сохранность данных зависит от режима сохранения: «Выключено» теряет все данные; «Только снимок» сохраняет данные до последнего снимка; «Журнал + снимок» сохраняет записи примерно до последней секунды.",
  "keyvalue.confirmSuspendPrompt": "Введите {phrase} ниже для подтверждения.",
  "keyvalue.confirmCancel": "Отмена",
  "keyvalue.toastSuspendSuccess": "Приостановка {name}…",
  "keyvalue.toastSuspendError":
    "Не удалось приостановить {name}. Попробуйте ещё раз.",
  "keyvalue.toastResumeSuccess": "Возобновление {name}…",
  "keyvalue.toastResumeError":
    "Не удалось возобновить {name}. Попробуйте ещё раз.",
  "keyvalue.planTitle": "Тариф вычислений",
  "keyvalue.planDescription":
    "Перейдите на больший тариф вычислений; на меньший инстанс Key Value перейти нельзя. При изменении хранилище перезапускается и будет недоступно минуту-две. Сохранность данных зависит от режима сохранения; хранилище с режимом «Выключено» теряет все ключи.",
  "keyvalue.planDowngradeUnavailable":
    "Инстанс Key Value нельзя перевести на меньший тариф вычислений. Создайте новый инстанс этого тарифа и перенесите в него данные.",
  "keyvalue.planPausedReason":
    "Тариф Key Value «{name}» временно недоступен; выберите {largest} или меньший тариф.",
  "keyvalue.planPickerSave": "Сохранить",
  "keyvalue.planPickerCancel": "Отмена",
  "keyvalue.reviewComputeLead": "Проверьте выбранные параметры вычислений.",
  "keyvalue.reviewUnavailable":
    "Во время обновления инстанс Key Value будет недоступен.",
  "keyvalue.freePlanNote":
    "У бесплатных инстансов нет постоянного диска. При каждом перезапуске инстанса все его данные теряются. В каждом рабочем пространстве может быть активен только один бесплатный инстанс Key Value.",
  "keyvalue.reviewFreeDataLoss":
    "У бесплатных инстансов нет сохранения данных, поэтому все существующие данные будут удалены.",
  "keyvalue.persistenceFreeHint":
    "У бесплатных инстансов нет постоянного диска, поэтому сохранение данных выключено.",
  "keyvalue.reviewUpgradeCompute": "Повысить тариф вычислений",
  "keyvalue.restartConfirmDataLoss":
    "Сохранение данных выключено, поэтому при перезапуске будут удалены все ключи в {name}. Это действие нельзя отменить.",
  "keyvalue.restartConfirmDataLossUnknown":
    "Режим сохранения данных этого хранилища неизвестен. Если сохранение выключено, при перезапуске будут удалены все ключи в {name}. Это действие нельзя отменить.",
  "keyvalue.planPickerSuccess": "Обновление тарифа до {name}…",
  "keyvalue.planPickerError": "Не удалось обновить тариф. Попробуйте ещё раз.",
  "keyvalue.maxmemoryTitle": "Политика maxmemory",
  "keyvalue.maxmemoryDescription":
    "Измените способ вытеснения ключей, когда хранилище достигает лимита памяти. Новая политика применяется к работающему хранилищу без перезапуска.",
  "keyvalue.maxmemoryLabel": "Политика maxmemory",
  "keyvalue.maxmemoryEdit": "Изменить политику maxmemory",
  "keyvalue.maxmemorySuccess": "Обновление политики maxmemory до {policy}…",
  "keyvalue.maxmemoryError":
    "Не удалось обновить политику maxmemory. Попробуйте ещё раз.",
  "keyvalue.persistenceTitle": "Режим сохранения данных",
  "keyvalue.persistenceDescription":
    "Смена режима перезапускает хранилище и прерывает подключения, пока готовятся данные. Переключение между «Журнал + снимок» и «Только снимок» сохраняет данные. Переключение на «Выключено» или с него удаляет все данные.",
  "keyvalue.persistenceLabel": "Режим сохранения данных",
  "keyvalue.persistenceEdit": "Изменить режим сохранения данных",
  "keyvalue.persistenceSuccess":
    "Обновление режима сохранения данных до {mode}…",
  "keyvalue.persistenceConfirmTitle":
    "Удалить все данные и изменить режим сохранения?",
  "keyvalue.persistenceConfirmDescription":
    "Переключение на «Выключено» или с него удаляет все данные в {name} и перезапускает хранилище. Это действие нельзя отменить.",
  "keyvalue.persistenceConfirmAction": "Удалить данные и изменить режим",
  "keyvalue.persistenceError":
    "Не удалось обновить режим сохранения данных. Попробуйте ещё раз.",
  "keyvalue.networkingTitle": "Сеть",
  "keyvalue.networkingDescription":
    "Ограничьте, с каких исходных IP можно обращаться к внешней точке доступа.",
  "keyvalue.networkingHint":
    "Сохранение правил CIDR включает внешний доступ для подходящих исходных IP. Сохранение пустого списка блокирует внешние подключения. Внутренний доступ не меняется.",
  "keyvalue.networkingHintRestart":
    "Сохранение правил CIDR включает внешний доступ для подходящих исходных IP. У этого хранилища ещё никогда не было внешнего доступа, поэтому первое сохранение перезапустит его, и подключения прервутся до минуты. Сохранение пустого списка блокирует внешние подключения.",
  "keyvalue.networkingRestartConfirmTitle":
    "Удалить все данные и включить внешний доступ?",
  "keyvalue.networkingRestartConfirmDescription":
    "Включение внешнего доступа впервые перезапускает {name}. Его режим сохранения данных — «Выключено», поэтому при перезапуске будут удалены все данные. Это действие нельзя отменить.",
  "keyvalue.networkingRestartConfirmAction":
    "Удалить данные и сохранить правила",
  "keyvalue.networkingInternalOnly":
    "Внешние подключения отключены. Сохраните одно или несколько правил IP, чтобы включить доступ.",
  "keyvalue.networkingEmpty":
    "Правил IP нет. Сохраните пустой список, чтобы заблокировать внешние подключения.",
  "keyvalue.networkingAdd": "Добавить",
  "keyvalue.networkingEntryDescription": "Описание (необязательно)",
  "keyvalue.networkingCIDR": "Новый блок CIDR",
  "keyvalue.networkingCIDRRule": "Блок CIDR для правила {number}",
  "keyvalue.networkingDescriptionLabel": "Описание нового правила",
  "keyvalue.networkingDescriptionRule": "Описание для правила {number}",
  "keyvalue.networkingRemove": "Удалить {cidr}",
  "keyvalue.networkingMoveUp": "Переместить {cidr} выше",
  "keyvalue.networkingMoveDown": "Переместить {cidr} ниже",
  "keyvalue.networkingInvalid":
    "Введите уникальные корректные блоки CIDR IPv4 или IPv6.",
  "keyvalue.networkingSave": "Сохранить список",
  "keyvalue.networkingSaved": "Список обновлён.",
  "keyvalue.networkingError":
    "Не удалось сохранить список. Попробуйте ещё раз.",
  "keyvalue.nameEdit": "Изменить название Key Value",
  "keyvalue.nameDescription":
    "Измените отображаемое название. ID Key Value и все данные подключения остаются прежними.",
  "keyvalue.nameSuccess": "Хранилище Key Value переименовано в {name}.",
  "keyvalue.nameError":
    "Не удалось переименовать хранилище Key Value. Попробуйте ещё раз.",
  "keyvalue.nameConflict":
    "Хранилище Key Value с таким названием уже существует в этом рабочем пространстве.",
  "keyvalue.nameInvalid":
    "Введите название длиной до 100 символов без переводов строк и управляющих символов.",
  // --- Sidebar and page headings (w3/m649) ---
  "keyvalue.navInfo": "Информация",
  "keyvalue.navLogs": "Логи",
  "keyvalue.navMetrics": "Метрики",
  "keyvalue.logsRangeLabel": "Период времени",
  "keyvalue.logsLoading": "Загрузка логов…",
  "keyvalue.logsEmptyTitle": "Строк логов нет",
  "keyvalue.logsEmptyBody":
    "За этот период нет строк логов. Valkey логирует события пространства ключей, медленные запросы и сообщения при запуске.",
  "keyvalue.fieldNameDescription": "Уникальное название инстанса Key Value.",
  "keyvalue.fieldPlanDescription":
    "Определяет доступную память и лимит подключений инстанса.",
  "keyvalue.connectInternalTitle": "Внутренний URL Redis",
  "keyvalue.connectExternalTitle": "Внешний URL Redis",
  "keyvalue.connectCliTitle": "Команда Redis CLI",
  "keyvalue.connectExternalPending":
    "Внешний доступ включается: выпускается публично доверенный сертификат (обычно несколько минут). Внешний URL и команда CLI подключатся, когда хранилище начнёт принимать TLS-подключения; до этого оно доступно только вашим сервисам по внутреннему URL. Откройте «Подключиться» снова, чтобы обновить.",
};

export default ruKeyValue;
