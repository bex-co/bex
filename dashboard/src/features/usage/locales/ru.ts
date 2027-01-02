const ruUsage: Record<string, string> = {
  "usage.pageTitle": "Оплата",
  "usage.pageSubtitle":
    "Платежи, счета и потребление рабочего пространства с начала месяца",
  "usage.sectionNavigation": "Разделы оплаты",
  "usage.resourceCapsServices": "Сервисы",
  "usage.resourceCapsPostgres": "Postgres",
  "usage.resourceCapsKeyValues": "Key Value",
  "usage.resourceCapsFree": "Бесплатных: {used} из {limit}",
  "usage.freeHoursTitle": "Включённое ежемесячное использование",
  "usage.freeHoursDescription":
    "Бесплатные Web Service делят ежемесячный лимит часов работы инстансов на рабочее пространство. Время в остановленном состоянии не учитывается.",
  "usage.freeHoursUsed":
    "Использовано {used} из {included} бесплатных часов работы инстансов в этом месяце",
  "usage.freeHoursNear":
    "Вы близки к лимиту. Когда он будет исчерпан, ваши бесплатные Web Service будут приостановлены до начала следующего месяца.",
  "usage.freeHoursSpent":
    "Лимит исчерпан. Бесплатные Web Service приостановлены до начала следующего месяца; переведите сервис на платный тариф, чтобы запустить его сейчас.",
  "usage.buildMinutesTitle": "Минуты пайплайна",
  "usage.buildMinutesDescription":
    "Сборки и команды перед деплоем расходуют минуты пайплайна. Ваш тариф включает некоторое их количество каждый месяц; минуты сверх него оплачиваются поминутно.",
  "usage.buildMinutesUsed":
    "Использовано {used} из {included} включённых минут сборки в этом месяце",
  "usage.buildMinutesNear":
    "Вы близки к лимиту включённых минут сборки. Без способа оплаты новые сборки и команды перед деплоем остановятся после их исчерпания до начала следующего месяца.",
  "usage.buildMinutesSpent":
    "Включённые минуты сборки исчерпаны. Дополнительные минуты оплачиваются поминутно; без способа оплаты новые сборки и команды перед деплоем остановятся до начала следующего месяца.",
  "usage.bandwidthTitle": "Исходящая пропускная способность",
  "usage.bandwidthDescription":
    "Трафик, который ваши сервисы отправляют в интернет, и скачивания из вашего объектного хранилища расходуют пропускную способность. Ваш тариф включает некоторый объём каждый месяц; трафик сверх него оплачивается по ${rate} за ГБ.",
  "usage.bandwidthUsed":
    "Использовано {used} из {included} ГБ включённого трафика в этом месяце",
  "usage.bandwidthNear":
    "Вы близки к лимиту включённого трафика. Без способа оплаты сервисы вашего рабочего пространства будут остановлены после его исчерпания до начала следующего месяца.",
  "usage.bandwidthSpent":
    "Включённый трафик исчерпан. Дополнительный трафик оплачивается за ГБ; без способа оплаты сервисы вашего рабочего пространства остановлены до начала следующего месяца.",
  "usage.customDomainsTitle": "Пользовательские домены",
  "usage.customDomainsDescription":
    "Ваш тариф включает определённое число подтверждённых пользовательских доменов. Каждый домен сверх них оплачивается помесячно за время, пока он подтверждён. Добавление домена никогда не отклоняется из-за их числа.",
  "usage.customDomainsUsed":
    "Используется {used} из {included} включённых пользовательских доменов",
  "usage.customDomainsNear":
    "Вы приближаетесь к числу пользовательских доменов, включённых в тариф. Каждый домен сверх него оплачивается помесячно.",
  "usage.customDomainsSpent":
    "Все пользовательские домены, включённые в тариф, используются. Каждый следующий подтверждённый домен оплачивается помесячно.",
  "usage.categoryCustomDomains": "Пользовательские домены",
  "usage.categoryWorkspacePlan": "Тариф рабочего пространства",
  "usage.chargePlanFee": "Ежемесячная плата",
  "usage.chargePlanFeeWaived": "Плата не взимается: нет сервисов и активности",
  "usage.chargePlanFeeRate": "По времени на тарифе",
  "usage.planFeeStarts":
    "Плата за тариф, {price} в месяц, взимается с {date} (UTC). До этого тариф ничего не стоит, и его можно сменить.",
  "usage.planFeeCharged":
    "{price} в месяц за время на тарифе, счёт выставляется по окончании каждого месяца. Месяц без сервисов и без активности не оплачивается.",
  "usage.chargeCronMinimum": "Минимальная плата за Cron Job",
  "usage.chargeCronMinimumRate": "Минимум ${minimum}/мес.",
  "usage.chargeCustomDomains": "Пользовательские домены сверх тарифа",
  "usage.chargeIncluded": "{included} включено",
  "usage.pipelineTitle": "Пайплайн сборки",
  "usage.pipelineDescription":
    "Сборки и команды перед деплоем расходуют минуты пайплайна. Минуты сверх включённых в ваш тариф оплачиваются поминутно, до заданного вами месячного лимита расходов. По достижении лимита сборки останавливаются до следующего месяца.",
  "usage.pipelineSpendLimitValue": "Лимит расходов: {limit} в месяц",
  "usage.pipelineSpendLimitNone": "Без лимита расходов",
  "usage.pipelineSpendLimitSet": "Задать лимит расходов",
  "usage.pipelineSpendLimitEdit": "Изменить",
  "usage.pipelineSpendLimitRemove": "Убрать лимит",
  "usage.pipelineSpendLimitDialogTitle": "Задать лимит расходов",
  "usage.pipelineSpendLimitDialogDescription":
    "Максимум, который это рабочее пространство тратит в месяц на минуты сборки сверх включённых в тариф. При его достижении новые сборки и команды перед деплоем останавливаются до начала следующего месяца.",
  "usage.pipelineSpendLimitLabel": "Месячный лимит (USD)",
  "usage.pipelineSpendLimitInvalid":
    "Введите сумму в долларах США, не более двух знаков после запятой.",
  "usage.pipelineSpendLimitSave": "Сохранить",
  "usage.pipelineSpendLimitSaved": "Лимит расходов установлен: {limit} в месяц",
  "usage.pipelineSpendLimitRemoved": "Лимит расходов убран",
  "usage.pipelineSpendLimitError": "Не удалось обновить лимит расходов",
  "usage.pipelineSpendLimitUnreadable":
    "Не удалось загрузить лимит расходов. Перезагрузите страницу и повторите попытку.",
  "usage.pipelineSpendLimitForbidden":
    "Видеть и менять лимит расходов могут только менеджеры по оплате.",
  "usage.resourceCapsNearLimit": "Близко к лимиту",
  "usage.resourceCapsLimitReached": "Лимит достигнут",
  "usage.resourceCapsFinishingDeletion": "Завершается удаление: {count}",
  "usage.resourceCapsFinishingDeletionHint":
    "Учитывается в лимите, пока удаление не завершится",
  "usage.billingDetailsDeniedTitle":
    "Сведения об оплате недоступны для вашей роли",
  "usage.errorTitle": "Не удалось загрузить данные об использовании",
  "usage.monthPickerLabel": "Выберите месяц",
  "usage.currentMonth": "Текущий месяц",
  "usage.creditsTitle": "Остаток кредитов",
  "usage.creditsDescription":
    "Промокредиты применяются к счетам до списания средств с вашего способа оплаты",
  "usage.creditsExpiryNote": "{amount} из них истекает {date}",
  "usage.creditsCardStillRequired":
    "Способ оплаты нужен, даже если есть кредиты: сначала счёт покрывают кредиты, а остаток списывается с вашей карты.",
  "usage.colInvoicePeriod": "Период",
  "usage.colInvoiceStatus": "Статус",
  "usage.colInvoiceAmount": "Сумма",
  "usage.colInvoiceActions": "Действия",
  "usage.billingSetupTitle": "Настройка оплаты",
  "usage.billingSetupDescription":
    "Приём платежей и готовность налогов для этого рабочего пространства",
  "usage.billingTestMode": "Тестовый режим Stripe",
  "usage.billingMode": "Stripe Billing",
  "usage.billingReady": "Готово",
  "usage.billingActionNeeded": "Требуется действие",
  "usage.billingCustomerStatus": "Клиент",
  "usage.billingSubscriptionStatus": "Подписка с учётом потребления",
  "usage.billingPaymentStatus": "Способ оплаты",
  "usage.billingTaxStatus": "Автоматический расчёт налогов",
  "usage.billingLifecycleStatus": "Жизненный цикл списаний",
  "usage.billingLifecycleGrace":
    "Платёж не прошёл ({reason}). В льготный период рабочее пространство остаётся доступным; обратимая приостановка запланирована после {deadline}.",
  "usage.billingLifecycleEnforced":
    "Действует ограничение из-за оплаты ({reason}). Вычисления приостановлены, но базы данных, данные Key Value, секреты и платёжные записи не удалены.",
  "usage.billingLifecycleRecovering":
    "Платёж восстановлен. bex возвращает только те ресурсы, которые были изменены из-за ограничения по оплате.",
  "usage.billingLifecycleExcluded":
    "Оператор исключил это рабочее пространство из списаний Stripe.",
  "usage.billingLifecycleComped":
    "Для этого рабочего пространства ведётся учёт, но оператор полностью освободил его от оплаты.",
  "usage.billingLifecycleUnknown":
    "Состояние оплаты: {reason}. Воспользуйтесь порталом оплаты или {support}.",
  "usage.billingNoDeadline": "срок не указан",
  "usage.billingOff": "Выкл.",
  "usage.billingAddPayment": "Добавить способ оплаты",
  "usage.billingUpdatePayment": "Обновить способ оплаты",
  "usage.billingAddPaymentTest": "Добавить тестовый способ оплаты",
  "usage.billingUpdatePaymentTest": "Обновить тестовый способ оплаты",
  "usage.billingOpenPortal": "Открыть портал оплаты",
  "usage.billingHostedNote":
    "Платёжные данные вводятся только на страницах Stripe. bex никогда не передаёт серверный ключ Stripe в ваш браузер.",
  "usage.billingUnavailable":
    "Сведения об оплате сейчас недоступны. Повторите попытку позже.",
  "usage.billingCheckoutError":
    "Не удалось открыть Stripe Checkout. Повторите попытку.",
  "usage.billingPortalError":
    "Не удалось открыть портал оплаты Stripe. Повторите попытку.",
  "usage.paymentRequiredTitle": "Добавьте способ оплаты, чтобы продолжить",
  "usage.paymentRequiredDescription":
    "Для этого действия нужен способ оплаты. Завершите Stripe Checkout в новой вкладке; действие возобновится автоматически, когда всё будет готово.",
  "usage.paymentRequiredRetrying":
    "Способ оплаты найден. Повторяем ваше действие…",
  "usage.paymentRequiredCancel": "Отмена",
  "usage.planTitle": "Тариф",
  "usage.planChange": "Сменить тариф",
  "usage.paymentMethodTitle": "Способ оплаты",
  "usage.paymentMethodCard": "{brand} •••• {last4}",
  "usage.paymentMethodOnFile": "Способ оплаты сохранён",
  "usage.paymentMethodNone": "Нет способа оплаты",
  "usage.paymentMethodRemove": "Удалить карту",
  "usage.paymentMethodRemoveCharges":
    "Сначала с этой карты будет списана плата за ещё не оплаченное использование. Затем будут удалены все сохранённые способы оплаты.",
  "usage.paymentMethodRemoveWait": "Добавить карту снова можно будет с {date}.",
  "usage.paymentMethodRemoveConfirm":
    "Я понимаю, что после удаления карты не смогу создавать и восстанавливать платные сервисы и функции раньше, чем после {date}",
  "usage.paymentMethodRemoveInUse":
    "Пока в рабочем пространстве есть активный платный сервис, нужна действующая карта. Чтобы удалить карту, понизьте тариф, приостановите или удалите платные сервисы.",
  "usage.paymentMethodRemoveInUsePlan":
    "Чтобы удалить карту, переведите это рабочее пространство на тариф Hobby.",
  "usage.paymentMethodRemoveInUseStorage":
    "Диску, базе данных Postgres и экземпляру Key Value карта нужна даже в приостановленном состоянии: удалите их.",
  "usage.paymentMethodRemoveError":
    "Не удалось удалить карту. Повторите попытку.",
  "usage.paymentMethodRemoved":
    "Карта удалена. Добавить другую можно будет с {date}.",
  "usage.paymentMethodLocked":
    "Карта этого рабочего пространства удалена. Добавить способ оплаты можно будет с {date}.",
  "usage.billedKind.service": "Сервис",
  "usage.billedKind.disk": "Диск",
  "usage.billedKind.postgres": "Postgres",
  "usage.billedKind.key_value": "Key Value",
  "usage.billedKind.custom_domains": "Пользовательские домены",
  "usage.billedKind.workspace_plan": "Тариф рабочего пространства",
  "usage.billedKind.sandbox": "Песочница",
  "usage.billedKind.sandbox_snapshot": "Снимок песочницы",
  "usage.billedKind.agent_session": "Сессия агента",
  "usage.billingEmailTitle": "Email для счетов",
  "usage.billingEmailDescription":
    "Уведомления о расчётах этого рабочего пространства приходят на этот адрес, и счета выставляются на него.",
  "usage.billingEmailHobbyNote":
    "В рабочих пространствах Hobby используется email аккаунта владельца. Отдельный email для счетов доступен на тарифе Pro и выше.",
  "usage.billingEmailNone": "Email для счетов не указан",
  "usage.billingEmailUnreadable": "Не удалось загрузить email для счетов.",
  "usage.billingEmailEdit": "Изменить",
  "usage.billingEmailDialogTitle": "Изменить email для счетов",
  "usage.billingEmailDialogDescription":
    "Уведомления о расчётах также приходят администраторам рабочего пространства на их собственные адреса.",
  "usage.billingEmailLabel": "Адрес email",
  "usage.billingEmailSave": "Сохранить",
  "usage.billingEmailSaved": "Email для счетов изменён на {email}",
  "usage.billingEmailError": "Не удалось обновить email для счетов",
  "usage.billingInfoTitle": "Платёжные реквизиты",
  "usage.billingInfoDescription":
    "Название компании, адрес и номер плательщика НДС или налоговый номер, которые указываются в каждом счёте.",
  "usage.billingInfoBillTo": "Плательщик",
  "usage.billingInfoCompanyName": "Название компании",
  "usage.billingInfoAddress": "Адрес",
  "usage.billingInfoTaxId": "Налоговый номер",
  "usage.billingInfoNotSet": "Не указано",
  "usage.billingInfoUnreadable": "Не удалось загрузить платёжные реквизиты.",
  "usage.billingInfoCustomerNotReady":
    "Сначала добавьте способ оплаты: платёжные реквизиты хранятся вместе с ним.",
  "usage.billingInfoAdd": "Добавить реквизиты",
  "usage.billingInfoEdit": "Изменить",
  "usage.billingInfoDialogTitle": "Платёжные реквизиты",
  "usage.billingInfoDialogDescription":
    "Дополнительные платёжные реквизиты, например название компании, адрес или номер плательщика НДС, — с этого момента они указываются во всех счетах.",
  "usage.billingInfoCompanyNameHint":
    "Оставьте пустым, чтобы в счетах указывалось название рабочего пространства.",
  "usage.billingInfoCountry": "Страна",
  "usage.billingInfoCountryPlaceholder": "Выберите страну",
  "usage.billingInfoNoCountry": "Без страны",
  "usage.billingInfoCountryRequired": "Выберите страну",
  "usage.billingInfoLine1": "Адрес, строка 1",
  "usage.billingInfoLine2": "Адрес, строка 2",
  "usage.billingInfoCity": "Город",
  "usage.billingInfoState": "Штат / провинция / регион",
  "usage.billingInfoPostalCode": "Почтовый индекс",
  "usage.billingInfoTaxIdType": "Тип налогового номера",
  "usage.billingInfoSave": "Сохранить",
  "usage.billingInfoSaved":
    "Реквизиты сохранены. Новые счета будут выставляться на {name}.",
  "usage.billingInfoError": "Не удалось сохранить платёжные реквизиты",
  "usage.includedUsageTitle": "Включённое использование",
  "usage.includedUsageDescription":
    "Что включает тариф этого рабочего пространства и сколько из этого уже использовано.",
  "usage.chargesTitle": "Начисления",
  "usage.chargesDescriptionEstimate":
    "Начислено за текущий период по прайс-листу bex. Это оценка, а не счёт.",
  "usage.chargesDescriptionInvoiced":
    "Начислено за текущий период по расчёту Stripe.",
  "usage.amountDueAfterCredits": "К оплате после кредитов",
  "usage.chargesEmpty": "В этом периоде нет использования.",
  "usage.coveragePartial": "Неполные данные",
  "usage.coveragePartialLead": "Эта оценка может занижать использование.",
  "usage.coveragePartialThrough": "Измерения учтены по {through}.",
  "usage.coveragePartialSources": "Источники измерений со сбоями: {sources}.",
  "usage.expandAll": "Развернуть все",
  "usage.collapseAll": "Свернуть все",
  "usage.totalToDate": "Итого с начала месяца",
  "usage.totalForPeriod": "Итого за период",
  "usage.totalBillingPeriodWindow":
    "Итого за этот расчётный период ({start} – {end})",
  "usage.totalBillingPeriod": "Итого за этот расчётный период",
  "usage.breakdownMonthToDate": "Детализация выше: {month} с начала месяца",
  "usage.projectedTotal": "Прогноз итога за {month}",
  "usage.projectedTotalBillingPeriod": "Прогноз за этот расчётный период",
  "usage.chargeFree": "Включено",
  "usage.resourceDeleted": "(удалён)",
  "usage.categoryServices": "Сервисы",
  "usage.categoryPostgres": "Postgres",
  "usage.categoryKeyValue": "Key Value",
  "usage.categoryObjectStorage": "Объектное хранилище",
  "usage.categoryAgentSessions": "Сессии агентов",
  "usage.chargeDisk": "Диск",
  "usage.chargeAgentModelCost": "Использование моделей",
  "usage.chargeAgentModelRate": "Стоимость провайдера + 30%",
  "usage.chargeAgentModelInputTokens": "Входные токены",
  "usage.chargeAgentModelOutputTokens": "Выходные токены",
  "usage.chargeAgentModelCacheReadTokens": "Токены чтения кеша",
  "usage.chargeAgentModelCacheWriteTokens": "Токены записи кеша",
  "usage.categorySandboxes": "Песочницы",
  "usage.chargeCompute": "Вычисления",
  "usage.chargeCronCompute": "Вычисления Cron Job",
  "usage.chargeBandwidth": "Трафик",
  "usage.chargeBuild": "Минуты сборки",
  "usage.chargeStorage": "Хранилище",
  "usage.chargeStorageUsed": "Использованное хранилище",
  "usage.chargeStorageCapacityUnbilled": "Хранилище (пока не оплачивается)",
  "usage.chargeSandboxCompute": "Вычисления песочницы",
  "usage.chargeSandboxMemory": "Память песочницы",
  "usage.chargeSandboxMemoryUnbilled": "Память песочницы (входит в вычисления)",
  "usage.chargeSandboxCpu": "CPU песочницы",
  "usage.chargeSandboxCpuUnbilled": "CPU песочницы (входит в вычисления)",
  "usage.sandboxUsageBilledFromNote":
    "С {date} UTC работающая песочница оплачивается по использованному CPU и выделенной памяти. Более раннее использование оплачивалось как вычисления песочницы.",
  "usage.agentSandboxUsageBilledFromNote":
    "Песочница сессии агента оплачивается так с {date} UTC; до этого её использование оплачивается как вычисления песочницы.",
  "usage.storageCapacityBilledFromNote":
    "С {date} UTC база данных Postgres оплачивается за выделенный ей объём хранилища, как в Render, а использованное хранилище показывается по $0; хранилище Key Value не оплачивается. До этого оба оплачивались за использованное хранилище.",
  "usage.chargeSandboxSnapshotStorage": "Хранение снимков песочницы",
  "usage.chargeObjectStorage": "Хранилище",
  "usage.chargeObjectStorageIngress": "Входящий трафик",
  "usage.chargeObjectStorageEgress": "Исходящий трафик",
  "usage.creditsTotalLabel": "Общий баланс",
  "usage.invoiceHistoryTitle": "История счетов",
  "usage.invoiceHistoryDescription": "Ваши выставленные счета.",
  "usage.invoiceKindAgentModelCharge": "Списание за модели агентов",
  "usage.invoiceActionsMenu": "Действия со счётом за {period}",
  "usage.invoicePayNow": "Оплатить",
  "usage.invoiceDownloadPdf": "Скачать PDF",
  "usage.invoiceStatusOpen": "Не оплачен",
  "usage.invoiceStatusPaid": "Оплачен",
  "usage.invoiceStatusVoid": "Аннулирован",
  "usage.invoiceStatusUncollectible": "Безнадёжный",
  "usage.invoiceHistoryChargesNote":
    "Списания за модели агентов, сделанные в течение месяца, вычитаются из счёта за этот месяц.",
  "usage.creditsAppliedLine": "Применено кредитов −{applied} → к оплате {due}",
  "usage.chargesDescriptionPending":
    "Начислено за текущий период по прайс-листу bex.",
  "usage.paymentMethodRejectedPrepaid":
    "Предоплаченные карты не принимаются; добавьте кредитную или дебетовую карту.",
  "usage.paymentMethodRejectedUnpaidBalance":
    "Эта карта связана с неоплаченной задолженностью; добавьте другую карту.",
  "usage.paymentMethodRejectedPrepaidKept":
    "Последняя добавленная карта не принята, потому что она предоплаченная. Сохранённый способ оплаты не изменился.",
  "usage.paymentMethodRejectedUnpaidBalanceKept":
    "Последняя добавленная карта не принята, потому что она связана с неоплаченной задолженностью. Сохранённый способ оплаты не изменился.",
  "usage.agentModelTitle": "Модель агента",
  "usage.agentModelPricing": "Оплата по стоимости провайдера модели + 30%.",
  "usage.agentModelStopped":
    "За остановленный ход взимается плата за уже сгенерированное.",
  "usage.agentModelEstimated_one":
    "Включая {amount} по оценке за {count} остановленный запрос",
  "usage.agentModelEstimated_few":
    "Включая {amount} по оценке за {count} остановленных запроса",
  "usage.agentModelEstimated_many":
    "Включая {amount} по оценке за {count} остановленных запросов",
  "usage.agentModelEstimated_other":
    "Включая {amount} по оценке за {count} остановленного запроса",
  "usage.agentModelMonthToDate": "С начала месяца",
  "usage.agentModelPeriodTotal": "Итого за месяц",
  "usage.agentModelBreakdown_one": "Разбивка по моделям ({count} модель)",
  "usage.agentModelBreakdown_few": "Разбивка по моделям ({count} модели)",
  "usage.agentModelBreakdown_many": "Разбивка по моделям ({count} моделей)",
  "usage.agentModelBreakdown_other": "Разбивка по моделям ({count} модели)",
  "usage.agentModelEmpty": "В этом периоде нет использования моделей агентов.",
  "usage.lessThanAmount": "<{amount}",
  "usage.pipelineMinutesExceeded":
    "Вы израсходовали максимум {minutes}, заданный вашим лимитом расходов. {learnMore}.",
  "usage.pipelineMinutesLink": "минут пайплайна",
  "usage.pipelineMinutesLearnMore": "Подробнее",
  "usage.invoicePageTitle": "Счёт",
  "usage.usagePageTitle": "Использование",
  "usage.pendingInvoicePageTitle": "Ожидающий счёт",
  "usage.invoiceForPeriodTitle": "Счёт за {period}",
  "usage.usageForPeriodTitle": "Использование за {period}",
  "usage.invoiceDownloadButton": "Скачать",
  "usage.invoiceDownloadCsv": "Скачать CSV",
  "usage.invoiceDownloadPdfMenu": "Скачать PDF",
  "usage.unpaidInvoiceBannerTitle": "Неоплаченный счёт",
  "usage.unpaidInvoiceBannerBody": "Ваш счёт за {period} просрочен.",
  "usage.unpaidInvoicePayAction": "Оплатить счёт",
  "usage.noInvoiceForPeriod": "Счёт за {period} отсутствует.",
  "usage.noUsageForPeriod": "Использование за {period} отсутствует.",
  "usage.invoiceHistoryAction": "История счетов",
  "usage.pendingInvoiceEntity": "ожидающий счёт",
  "usage.invoiceSubtotal": "Подытог",
  "usage.invoiceCreditsApplied": "Применённые кредиты",
  "usage.invoiceTotal": "Итого",
  "usage.invoiceBreakdownMonthTotal": "Учтённая детализация ({period})",
  "usage.invoiceSummaryDescription": "Сформированный счёт с {start} по {end}.",
  "usage.invoiceSummaryDescriptionNoRange": "Сводка по сформированному счёту.",
};

export default ruUsage;
