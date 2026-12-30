const ruAgentSessions: Record<string, string> = {
  "agentSessions.pageTitle": "Сессии агентов",
  "agentSessions.colTask": "Задача",
  "agentSessions.colPhase": "Фаза",
  "agentSessions.colPr": "PR",
  "agentSessions.colCreated": "Создана",
  "agentSessions.prBadge": "#{number}",
  "agentSessions.prState.open": "Открыт",
  "agentSessions.prState.merged": "Слит",
  "agentSessions.prState.closed": "Закрыт",
  "agentSessions.prAutoMerge": "Автослияние",
  "agentSessions.prMergeQueued": "В очереди слияния",
  "agentSessions.prMergeQueuedHint":
    "В очереди слияния: GitHub сольёт его, когда подойдёт очередь.",
  "agentSessions.prAutoMergeEnabledBy": "Автослияние включил {login}",
  "agentSessions.prAutoMergeEnabled": "Автослияние включено",
  "agentSessions.prAutoMergeHint":
    "GitHub сольёт его, когда пройдут обязательные ревью и проверки.",
  "agentSessions.prAutoMergeMethod.merge": "Создать коммит слияния",
  "agentSessions.prAutoMergeMethod.squash": "Squash и слияние",
  "agentSessions.prAutoMergeMethod.rebase": "Rebase и слияние",
  "agentSessions.prStateFilter": "Фильтр по состоянию pull request",
  "agentSessions.prStateFilterAny": "Любое",
  "agentSessions.errorTitle": "Не удалось загрузить сессии.",
  "agentSessions.retry": "Повторить",
  "agentSessions.emptyBody": "Запущенные вами сессии появятся здесь.",
  "agentSessions.emptyArchivedTitle": "Нет архивных сессий",
  "agentSessions.emptyArchivedBody":
    "Сессии, которые вы архивируете, появятся здесь.",
  "agentSessions.emptyFilteredTitle": "Нет подходящих сессий",
  "agentSessions.emptyFilteredBody":
    "Попробуйте другую фазу или сбросьте фильтры.",
  "agentSessions.clearFilters": "Сбросить фильтры",
  "agentSessions.phase.creating": "Создаётся",
  "agentSessions.phase.running": "Выполняется",
  "agentSessions.phase.resuming": "Возобновляется",
  "agentSessions.phase.redispatching": "Повторная отправка",
  "agentSessions.phase.completed": "Завершена",
  "agentSessions.phase.failed": "Сбой",
  "agentSessions.phase.canceling": "Отменяется",
  "agentSessions.phase.canceled": "Отменена",
  "agentSessions.taskLabel": "Задача",
  "agentSessions.taskPlaceholder": "Опишите задачу по программированию…",
  "agentSessions.mentionButton": "Добавить репозиторий или сессию",
  "agentSessions.repoChip": "Репозиторий {repo}",
  "agentSessions.keyboardHint":
    "Enter — запустить · Shift+Enter — новая строка",
  "agentSessions.connectGitHubTitle": "Подключите GitHub, чтобы начать",
  "agentSessions.connectGitHubBody":
    "Облачным агентам нужен подключённый репозиторий GitHub. Подключите GitHub App для этого рабочего пространства, затем вернитесь, чтобы запустить сессию.",
  "agentSessions.connectGitHubSettings": "Настройки GitHub",
  "agentSessions.exampleFixTests":
    "Исправь падающие тесты и открой черновой PR",
  "agentSessions.exampleAddReadme": "Добавь README с описанием запуска проекта",
  "agentSessions.mentionCategoryRepos": "Репозитории",
  "agentSessions.mentionCategoryReposDesc":
    "Привязать сессию к подключённому репозиторию GitHub",
  "agentSessions.mentionCategorySessions": "Сессии",
  "agentSessions.mentionCategorySessionsDesc":
    "Сослаться на предыдущую сессию агента как на контекст",
  "agentSessions.mentionNoResults": "Совпадений нет",
  "agentSessions.mentionReposEmpty":
    "Репозиториев пока нет. Подключите аккаунт GitHub или откройте приложению bex GitHub App доступ к репозиторию.",
  "agentSessions.mentionSessionsEmpty": "Сессий пока нет",
  "agentSessions.mentionConnected": "Подключён через GitHub App",
  "agentSessions.mentionDefaultBranch": "Ветка по умолчанию: {branch}",
  "agentSessions.agentLabel": "Агент",
  "agentSessions.modelLabel": "Модель",
  "agentSessions.modelDefaultOption": "{model} (по умолчанию)",
  "agentSessions.modelFixed": "Этот агент всегда использует {model}",
  "agentSessions.metaModel": "Модель: {model}",
  "agentSessions.sandboxLabel": "Песочница",
  "agentSessions.sandboxSize": "{cpu} CPU, {memory} ГБ памяти",
  "agentSessions.sandboxOption": "{name} · {size}",
  "agentSessions.sandboxDefaultOption": "{template} (по умолчанию)",
  "agentSessions.sandboxWorkspaceDefault":
    "По умолчанию для рабочего пространства ({template})",
  "agentSessions.metaSandbox": "Песочница: {template}",
  "agentSessions.githubCliInherit": "Наследовать",
  "agentSessions.githubCliInheritOn": "Наследовать (вкл.)",
  "agentSessions.githubCliInheritOff": "Наследовать (выкл.)",
  "agentSessions.githubCliOn": "Вкл.",
  "agentSessions.githubCliOff": "Выкл.",
  "agentSessions.githubCliOnMandatory":
    "Недоступно, пока выключение GitHub CLI обязательно в этом рабочем пространстве.",
  "agentSessions.githubCliAdminOnly":
    "Изменить это может только администратор рабочего пространства.",
  "agentSessions.githubCliTitle": "GitHub CLI для этой сессии: {choice}",
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED":
    "В этом рабочем пространстве выключение GitHub CLI обязательно, поэтому сессия не может включить gh. Выберите «Выкл.» или «Наследовать».",
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED_adminRequired":
    "Выбрать GitHub CLI для сессии может только администратор рабочего пространства. Выберите «Наследовать».",
  "agentSessions.agent.claude": "Claude",
  "agentSessions.agent.gemini": "Gemini",
  "agentSessions.agent.codex": "Codex",
  "agentSessions.agent.muse": "Muse Code",
  "agentSessions.agent.deepseek": "DeepSeek Harness",
  "agentSessions.submit": "Запустить сессию",
  "agentSessions.submitting": "Запуск…",
  "agentSessions.unavailableTitle": "Сессии агентов не настроены",
  "agentSessions.unavailableBody":
    "На этой платформе не включены облачные сессии агентов. Попросите оператора настроить шлюз сессий агентов.",
  "agentSessions.dependencyUnavailableTitle":
    "Сессии агентов временно недоступны",
  "agentSessions.dependencyUnavailableBody":
    "У одной из зависимостей платформы сейчас неполадки. Ваши настройки не затронуты; подождите немного и повторите попытку.",
  "agentSessions.modelKeyMissingTitle":
    "Сначала добавьте ключ поставщика модели",
  "agentSessions.modelKeyMissingBody":
    "У этого рабочего пространства пока нет доступа к модели. Администратор рабочего пространства может добавить собственный ключ поставщика модели в разделе «Настройки → Агенты», после чего можно вернуться сюда.",
  "agentSessions.modelKeyMissingAction": "Открыть «Настройки → Агенты»",
  "agentSessions.createErrorTitle": "Не удалось запустить сессию",
  "agentSessions.detailTitle": "Сессия",
  "agentSessions.untitled": "Сессия без названия",
  "agentSessions.backToList": "Все сессии",
  "agentSessions.detailErrorTitle": "Не удалось загрузить эту сессию",
  "agentSessions.failureTitle": "Сбой сессии",
  "agentSessions.deliveryNoteTitle": "Изменения доставлены не полностью",
  "agentSessions.deliveryNoteHint":
    "Отправьте дополнительное сообщение, чтобы агент завершил коммит, отправку изменений и обновление pull request.",
  "agentSessions.failureReasonFallback": "Не удалось запустить сессию.",
  "agentSessions.failureRetry": "Повторить",
  "agentSessions.failureRetrying": "Повторный запуск…",
  "agentSessions.capacityFailureTitle": "Не хватает ёмкости песочниц",
  "agentSessions.capacityFailureBody":
    "Это рабочее пространство достигло лимита своего тарифа на одновременные песочницы. Перейдите на другой тариф, чтобы запускать больше одновременно, или остановите простаивающую сессию и повторите попытку.",
  "agentSessions.upgradePlan": "Повысить тариф",
  "agentSessions.failureCause.pool_full":
    "Ни на одной машине для песочниц не нашлось места",
  "agentSessions.failureCause.image_pull":
    "Не удалось загрузить образ песочницы",
  "agentSessions.failureCause.runtime":
    "Среда выполнения песочницы не смогла запуститься",
  "agentSessions.failureCause.quota":
    "Квота песочниц рабочего пространства не позволила запуск",
  "agentSessions.failureCause.unknown": "Проблема платформы",
  "agentSessions.failureCause.turn_timeout":
    "Ход достиг максимальной длительности",
  "agentSessions.failureCause.no_progress": "Агент перестал продвигаться",
  "agentSessions.failureCause.tool_call_timeout":
    "Один вызов инструмента выполнялся слишком долго",
  "agentSessions.failureCause.max_tokens": "Ответ модели достиг лимита вывода",
  "agentSessions.failureCause.max_turn_requests":
    "Агент достиг лимита запросов к модели",
  "agentSessions.failureCause.model_request_size":
    "Диалог слишком велик для одного запроса к модели",
  "agentSessions.failureCause.model_concurrency":
    "Слишком много одновременных запросов к модели",
  "agentSessions.failureCause.session_model_requests":
    "Сессия достигла лимита запросов к модели",
  "agentSessions.failureCause.workspace_model_requests":
    "Рабочее пространство достигло лимита запросов к модели",
  "agentSessions.provisioning": "Запуск песочницы…",
  "agentSessions.metaDuration": "Длительность {duration}",
  "agentSessions.metaTurns_one": "{count} ход",
  "agentSessions.metaTurns_few": "{count} хода",
  "agentSessions.metaTurns_many": "{count} ходов",
  "agentSessions.metaTurns_other": "{count} хода",
  "agentSessions.cancel": "Отменить",
  "agentSessions.cancelDisabledCanceling": "Отмена уже выполняется.",
  "agentSessions.canceling": "Отмена…",
  "agentSessions.cancelSuccess": "Сессия отменяется…",
  "agentSessions.cancelConfirmTitle": "Отменить эту сессию?",
  "agentSessions.cancelConfirmBody":
    "Агент будет остановлен. Коммиты, уже отправленные в ветку, и PR сохранятся.",
  "agentSessions.cancelConfirmDismiss": "Продолжить работу",
  "agentSessions.cancelConfirmProceed": "Отменить сессию",
  "agentSessions.stopTurn": "Остановить ход",
  "agentSessions.stoppingTurn": "Остановка…",
  "agentSessions.stopTurnHint":
    "Завершает только выполняющийся ход. Сессия остаётся открытой, а сообщения в очереди сохраняют свои места. Сочетание клавиш: Ctrl/Cmd+Shift+Backspace.",
  "agentSessions.stopTurnStarting":
    "Ход ещё запускается. Остановить его можно после начала выполнения.",
  "agentSessions.stopTurnSuccess":
    "Ход останавливается. Он завершится через несколько секунд.",
  "agentSessions.steerErrorTitle": "Не удалось отправить",
  "agentSessions.steerPlaceholderIdle":
    "Отправьте дополнительную инструкцию, чтобы начать новый ход в той же ветке.",
  "agentSessions.steerPlaceholderQueue":
    "Поставьте сообщение в очередь. Оно выполнится после завершения текущего хода.",
  "agentSessions.steerHintIdle":
    "Сессия простаивает — отправка сообщения продолжит диалог в новой песочнице в той же ветке.",
  "agentSessions.steerHintQueue":
    "Агент работает. Ваше сообщение поставлено в очередь и выполнится отдельным ходом после завершения текущего.",
  "agentSessions.steerDisabledCanceling":
    "Эта сессия отменяется. Уже отправленные изменения сохранятся.",
  "agentSessions.steerDisabledCanceled": "Эта сессия отменена.",
  "agentSessions.steerDisabledStream":
    "Поток диалога недоступен, поэтому корректировка в реальном времени приостановлена.",
  "agentSessions.steerSubmit": "Отправить",
  "agentSessions.steerSending": "Отправка…",
  "agentSessions.steerSuccess": "Отправлено — запускается новый ход.",
  "agentSessions.steerQueued":
    "Поставлено в очередь. Выполнится после завершения текущего хода.",
  "agentSessions.queueRegion": "Сообщения в очереди",
  "agentSessions.queueTitle_one": "{count} сообщение в очереди",
  "agentSessions.queueTitle_few": "{count} сообщения в очереди",
  "agentSessions.queueTitle_many": "{count} сообщений в очереди",
  "agentSessions.queueTitle_other": "{count} сообщения в очереди",
  "agentSessions.queueHint":
    "Они выполняются по одному, в этом порядке, после текущего хода.",
  "agentSessions.queuePosition": "Место {position} в очереди",
  "agentSessions.queueAttachments_one": "{count} вложение",
  "agentSessions.queueAttachments_few": "{count} вложения",
  "agentSessions.queueAttachments_many": "{count} вложений",
  "agentSessions.queueAttachments_other": "{count} вложения",
  "agentSessions.queueBlocked":
    "Пока не удалось запустить: {reason}. Попытка будет повторена автоматически.",
  "agentSessions.queueModel": "Переключает сессию на {model}",
  "agentSessions.queueSendNow": "Отправить сейчас",
  "agentSessions.queueMoveUp": "Поднять выше",
  "agentSessions.queueMoveDown": "Опустить ниже",
  "agentSessions.queueEdit": "Изменить",
  "agentSessions.queueRemove": "Удалить",
  "agentSessions.queueEditLabel": "Изменить сообщение в очереди",
  "agentSessions.queueEditSave": "Сохранить",
  "agentSessions.queueEditSaveSendNow": "Сохранить и отправить сейчас",
  "agentSessions.queueEditDiscard": "Отменить изменения",
  "agentSessions.queueEditHint":
    "Enter сохраняет, Shift+Enter добавляет строку, Ctrl/Cmd+Enter сохраняет и сразу отправляет, Esc отменяет изменения.",
  "agentSessions.queueSendNowStopping":
    "Текущий ход останавливается. Это сообщение выполнится следующим.",
  "agentSessions.queueSendNowNext": "Это сообщение выполнится следующим.",
  "agentSessions.errors.AGENT_SESSION_INPUT_INVALID":
    "Эти данные недопустимы. Проверьте репозиторий, ветку и задачу и повторите попытку.",
  "agentSessions.errors.AGENT_SESSION_ID_INVALID":
    "Этот идентификатор сессии недопустим.",
  "agentSessions.errors.AGENT_SESSION_NOT_FOUND": "Этой сессии больше нет.",
  "agentSessions.errors.AGENT_SESSION_CONFLICT":
    "Сессия занята другой операцией. Повторите попытку чуть позже.",
  "agentSessions.errors.AGENT_SESSION_BRANCH_IN_USE":
    "Другая сессия уже работает в этой ветке. Отправьте сообщение той сессии или используйте другую ветку bex-agent/.",
  "agentSessions.errors.AGENT_SESSION_FORK_REVIEW":
    "Эта сессия проверяет pull request из форка, поэтому не принимает сообщения. Чтобы запустить ещё одну проверку, оставьте в pull request комментарий /bex review.",
  "agentSessions.errors.AGENT_SESSION_NOT_STEERABLE":
    "Эту сессию нельзя скорректировать в её текущей фазе ({phase}).",
  "agentSessions.errors.AGENT_SESSION_NOT_RESUMABLE":
    "Эту сессию нельзя возобновить в её текущей фазе ({phase}).",
  "agentSessions.errors.AGENT_SESSION_NOT_ATTACHABLE":
    "К этой сессии нельзя подключиться в её текущей фазе ({phase}).",
  "agentSessions.errors.AGENT_SESSION_TURN_IN_FLIGHT":
    "Ход уже выполняется. Дождитесь его завершения, прежде чем отправлять следующее сообщение.",
  "agentSessions.errors.AGENT_SESSION_QUEUE_FULL":
    "В очереди этой сессии уже {max} сообщений. Дождитесь выполнения одного из них или удалите одно, затем отправьте снова.",
  "agentSessions.errors.AGENT_SESSION_QUEUE_INLINE_SECRETS":
    "Сообщение со встроенными секретами нельзя поставить в очередь, потому что их значения нигде не хранятся. Отправьте его, когда сессия простаивает, или используйте секрет рабочего пространства.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_DISPATCHED":
    "Это сообщение уже начало выполняться, поэтому его больше нельзя изменить.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_NOT_FOUND":
    "Этого сообщения больше нет в очереди.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_ATTACHMENTS_OWNED":
    "К этому сообщению приложены вложения отправителя, поэтому изменить его может только он. Вы по-прежнему можете переместить или удалить его.",
  "agentSessions.errors.AGENT_SESSION_NO_TURN_RUNNING":
    "Ни один ход не выполняется, поэтому останавливать нечего.",
  "agentSessions.errors.AGENT_SESSION_TURN_STARTING":
    "Ход ещё запускается, поэтому останавливать пока нечего. Повторите попытку через несколько секунд.",
  "agentSessions.errors.AGENT_SESSION_MODEL_ENDPOINT_INVALID":
    "Конечная точка модели должна быть допустимым HTTPS URL.",
  "agentSessions.errors.AGENT_SESSION_MODEL_NOT_OFFERED":
    "Модель платформы этого рабочего пространства не предлагает {model}. Выберите модель из списка.",
  "agentSessions.errors.AGENT_SESSION_REPO_NOT_CONNECTED":
    "Этот репозиторий не подключён к этому рабочему пространству. Подключите его аккаунт GitHub или дайте к нему доступ приложению bex GitHub App в разделе «Настройки аккаунта → Интеграции». Если репозиторий публичный, можно также начать без репозитория и попросить агента клонировать его.",
  "agentSessions.errors.AGENT_SESSION_MODEL_PINNED":
    "Этот агент использует только {pinnedModel}.",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID":
    "Запись списка разрешённого исходящего трафика «{entry}» недопустима: {reason}",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID_unnamed":
    "Запись списка разрешённого исходящего трафика недопустима: {reason}",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_IMMUTABLE":
    "Список разрешённого исходящего трафика нельзя изменить после запуска сессии.",
  "agentSessions.errors.AGENT_SESSION_EGRESS_PHASE_INVALID":
    "Список разрешённого исходящего трафика нельзя задать в текущей фазе этой сессии.",
  "agentSessions.conversationLoading": "Загрузка диалога…",
  "agentSessions.conversationConnecting": "Подключение к потоку сессии…",
  "agentSessions.conversationNotStarted":
    "Диалог появится, когда песочница будет готова.",
  "agentSessions.conversationEmpty": "Диалога пока нет.",
  "agentSessions.turnInterrupted": "Ход {turn} был прерван до завершения.",
  "agentSessions.turnRetentionSaving":
    "Сохраняем ваши изменения, чтобы следующее сообщение могло продолжить с них.",
  "agentSessions.turnRetentionKept": "Ваши изменения хранятся до {time}.",
  "agentSessions.turnRetentionKeptNoTime":
    "Ваши изменения сохранены для следующего сообщения.",
  "agentSessions.turnRetentionContinued":
    "Следующее сообщение продолжило работу с этими изменениями.",
  "agentSessions.turnRetentionLostExpired":
    "Ваши неотправленные изменения потеряны: срок хранения песочницы истёк.",
  "agentSessions.turnRetentionLostStorageFull":
    "Ваши неотправленные изменения не сохранены: хранилище песочниц рабочего пространства было заполнено.",
  "agentSessions.turnRetentionLostSaveFailed":
    "Не удалось сохранить ваши неотправленные изменения, и они потеряны.",
  "agentSessions.turnRetentionLostEditorOpen":
    "Ваши неотправленные изменения не сохранены: в песочнице был открыт редактор.",
  "agentSessions.turnRetentionLostNotRestored":
    "Не удалось восстановить ваши неотправленные изменения, поэтому следующее сообщение началось со свежего checkout.",
  "agentSessions.turnRetentionLost": "Ваши неотправленные изменения потеряны.",
  "agentSessions.turnRetentionLostSandboxLost":
    "Ваши неотправленные изменения потеряны: ход завершился ошибкой, и его песочницы уже нет.",
  "agentSessions.turnStakeCommits_one": "{count} неотправленный коммит",
  "agentSessions.turnStakeCommits_few": "{count} неотправленных коммита",
  "agentSessions.turnStakeCommits_many": "{count} неотправленных коммитов",
  "agentSessions.turnStakeCommits_other": "{count} неотправленного коммита",
  "agentSessions.turnStakeChanges": "незакоммиченные изменения",
  "agentSessions.turnError": "Сбой хода {turn}",
  "agentSessions.continuitySessionLoad":
    "Агент возобновил работу с восстановленным состоянием диалога.",
  "agentSessions.continuityReprime":
    "Агент перезапущен — контекст восстановлен из истории сессии.",
  "agentSessions.continuityTaskRedelivery":
    "Агент перезапущен — исходная задача отправлена повторно.",
  "agentSessions.conversationEndedEmpty":
    "Эта сессия завершилась, прежде чем был записан диалог.",
  "agentSessions.conversationEnded": "Сессия завершена.",
  "agentSessions.conversationIncomplete":
    "Часть ответа ассистента не удалось сохранить",
  "agentSessions.conversationUnavailable": "Поток диалога сейчас недоступен.",
  "agentSessions.conversationUnavailableTerminal":
    "Транскрипт диалога для этой сессии недоступен.",
  "agentSessions.groupThought": "Размышления",
  "agentSessions.groupPlan": "План",
  "agentSessions.planStepDone": "Готово:",
  "agentSessions.planStepRunning": "Выполняется:",
  "agentSessions.planStepPending": "Ожидает:",
  "agentSessions.groupTerminal": "Терминал",
  "agentSessions.groupDiff": "Diff",
  "agentSessions.terminalNoOutput": "(нет вывода)",
  "agentSessions.toolStateRunning": "Выполняется",
  "agentSessions.toolStateDone": "Готово",
  "agentSessions.toolStateDenied": "Отклонено",
  "agentSessions.toolStateInterrupted": "Прервано",
  "agentSessions.toolStateError": "Сбой",
  "agentSessions.activityEdited_one": "Изменён {count} файл",
  "agentSessions.activityEdited_few": "Изменено {count} файла",
  "agentSessions.activityEdited_many": "Изменено {count} файлов",
  "agentSessions.activityEdited_other": "Изменено {count} файла",
  "agentSessions.activityRan_one": "Выполнена {count} команда",
  "agentSessions.activityRan_few": "Выполнено {count} команды",
  "agentSessions.activityRan_many": "Выполнено {count} команд",
  "agentSessions.activityRan_other": "Выполнено {count} команды",
  "agentSessions.activityRead_one": "Прочитан {count} файл",
  "agentSessions.activityRead_few": "Прочитано {count} файла",
  "agentSessions.activityRead_many": "Прочитано {count} файлов",
  "agentSessions.activityRead_other": "Прочитано {count} файла",
  "agentSessions.activitySearched_one": "Выполнен {count} поиск",
  "agentSessions.activitySearched_few": "Выполнено {count} поиска",
  "agentSessions.activitySearched_many": "Выполнено {count} поисков",
  "agentSessions.activitySearched_other": "Выполнено {count} поиска",
  "agentSessions.activitySubagents_one": "Запущен {count} субагент",
  "agentSessions.activitySubagents_few": "Запущено {count} субагента",
  "agentSessions.activitySubagents_many": "Запущено {count} субагентов",
  "agentSessions.activitySubagents_other": "Запущено {count} субагента",
  "agentSessions.activityTools_one": "Использован {count} инструмент",
  "agentSessions.activityTools_few": "Использовано {count} инструмента",
  "agentSessions.activityTools_many": "Использовано {count} инструментов",
  "agentSessions.activityTools_other": "Использовано {count} инструмента",
  "agentSessions.activityThought_one": "Размышлял {count} раз",
  "agentSessions.activityThought_few": "Размышлял {count} раза",
  "agentSessions.activityThought_many": "Размышлял {count} раз",
  "agentSessions.activityThought_other": "Размышлял {count} раза",
  "agentSessions.activityThinking": "Размышляет…",
  "agentSessions.activityFailed_one": "{count} с ошибкой",
  "agentSessions.activityFailed_few": "{count} с ошибкой",
  "agentSessions.activityFailed_many": "{count} с ошибкой",
  "agentSessions.activityFailed_other": "{count} с ошибкой",
  "agentSessions.outputClipped_one": "Обрезан {formatted} символ",
  "agentSessions.outputClipped_few": "Обрезано {formatted} символа",
  "agentSessions.outputClipped_many": "Обрезано {formatted} символов",
  "agentSessions.outputClipped_other": "Обрезано {formatted} символа",
  "agentSessions.showFullOutput": "Показать весь вывод",
  "agentSessions.hideFullOutput": "Скрыть весь вывод",
  "agentSessions.fullOutputNotRetained": "Полный вывод не сохранён",
  "agentSessions.fullOutputLoading": "Загрузка полного вывода…",
  "agentSessions.fullOutputError": "Не удалось загрузить полный вывод.",
  "agentSessions.fullOutputCopy": "Копировать весь вывод",
  "agentSessions.fullOutputCopied": "Полный вывод скопирован",
  "agentSessions.fullOutputCopyError": "Не удалось скопировать полный вывод",
  "agentSessions.conversationPartial": "Диалог загружен лишь частично.",
  "agentSessions.liveStatus": "Статус агента",
  "agentSessions.scrollToBottom": "К последнему сообщению",
  "agentSessions.recentSessions": "Недавние",
  "agentSessions.sidebarEmpty": "Сессий пока нет",
  "agentSessions.sidebarLabel": "Сессии агентов",
  "agentSessions.sidebarSearch": "Поиск сессий",
  "agentSessions.sidebarSearchPlaceholder": "Поиск сессий…",
  "agentSessions.sidebarNoMatches": "Нет подходящих сессий",
  "agentSessions.statusPhrase.prReady": "PR готов",
  "agentSessions.statusPhrase.working": "Работает…",
  "agentSessions.statusPhrase.waitingForSandbox":
    "Ожидание машины для песочницы",
  "agentSessions.menuMore": "Другие действия",
  "agentSessions.openPr": "Открыть pull request",
  "agentSessions.connect": "Подключиться",
  "agentSessions.openInZed": "Открыть в Zed",
  "agentSessions.openInZedHint":
    "Открывает /workspace песочницы по SSH. Требуется редактор Zed. Закрытая песочница запускается при подключении.",
  "agentSessions.connectSSH": "SSH",
  "agentSessions.sshCopy": "Копировать команду SSH",
  "agentSessions.sshCopied": "Команда SSH скопирована",
  "agentSessions.sshCopyError": "Не удалось скопировать",
  "agentSessions.groupThoughtFor": "Размышления: {duration}",
  "agentSessions.terminalStatus.completed": "Агент завершил работу",
  "agentSessions.terminalStatus.failed": "Сессия завершилась с ошибкой",
  "agentSessions.terminalStatus.canceled": "Сессия была отменена",
  "agentSessions.tagsLabel": "Теги",
  "agentSessions.filterByTag": "Показать сессии с тегом {tag}",
  "agentSessions.filterTagged": "С тегом {tag}",
  "agentSessions.archive": "Архивировать",
  "agentSessions.unarchive": "Вернуть из архива",
  "agentSessions.archiveSuccess": "Сессия архивирована",
  "agentSessions.undoArchive": "Отменить",
  "agentSessions.unarchiveSuccess": "Сессия возвращена из архива",
  "agentSessions.archivedBadge": "В архиве",
  "agentSessions.startedFromSnapshot": "Запущено из снимка",
  "agentSessions.startedFromSnapshotTitle":
    "Последний ход запущен из сборки окружения {id}, в которой шаги настройки уже выполнены.",
  "agentSessions.delete": "Удалить",
  "agentSessions.deleting": "Удаление…",
  "agentSessions.deleteSuccess": "Сессия удалена",
  "agentSessions.deleteConfirmTitle": "Удалить эту сессию?",
  "agentSessions.deleteConfirmBody":
    "Запись сессии и транскрипт её диалога будут удалены без возможности восстановления. Отправленные ветки и pull request в GitHub не затрагиваются. Это действие нельзя отменить.",
  "agentSessions.deleteConfirmDismiss": "Оставить сессию",
  "agentSessions.deleteConfirmProceed": "Удалить сессию",
  "agentSessions.colActions": "Действия",
  "agentSessions.filterActive": "Недавние",
  "agentSessions.filterArchived": "В архиве",
  "agentSessions.filterAll": "Все",
  "agentSessions.loadMore": "Показать ещё",
  "agentSessions.loadingMore": "Загрузка…",
  "agentSessions.attachFiles": "Прикрепить файлы",
  "agentSessions.attachmentRemove": "Удалить {name}",
  "agentSessions.attachmentTooLarge": "Больше {max}",
  "agentSessions.attachmentTooMany": "Не более {max} файлов в сообщении",
  "agentSessions.attachmentDropHint": "Перетащите файлы, чтобы прикрепить",
  "agentSessions.sharedFileLabel": "Поделился файлом",
  "agentSessions.filesButton": "Файлы",
  "agentSessions.filesTitle": "Файлы сессии",
  "agentSessions.filesDescription":
    "Файлы, которые вы прикрепили, и файлы, которыми поделился агент в этой сессии.",
  "agentSessions.filesEmpty":
    "Файлов пока нет. Прикрепите файлы к сообщению или попросите агента поделиться файлом.",
  "agentSessions.filesError": "Не удалось загрузить файлы сессии.",
  "agentSessions.filesColumnName": "Имя",
  "agentSessions.filesColumnFrom": "От кого",
  "agentSessions.filesColumnTurn": "Ход",
  "agentSessions.filesColumnSize": "Размер",
  "agentSessions.filesFromInput": "Вы",
  "agentSessions.filesFromOutput": "Агент",
  "agentSessions.filesLoadMore": "Показать ещё",
  "agentSessions.attachmentsBlockSend":
    "Удалите файлы, которые не удалось загрузить, чтобы отправить",
  "agentSessions.attachmentOpen": "Открыть {name}",
  "agentSessions.attachmentDownload": "Скачать {name}",
  "agentSessions.attachmentUnavailable": "Недоступно",
  "agentSessions.attachmentUploading": "Загрузка, {percent}%",
  "agentSessions.attachmentReady": "Загружено",
  "agentSessions.attachmentHttpError": "Не удалось загрузить (HTTP {status})",
  "agentSessions.attachmentNetworkError":
    "Не удалось загрузить: сетевая ошибка",
  "agentSessions.attachmentsUploading": "Ожидание завершения загрузки файлов…",
  "agentSessions.spendWarningTitle":
    "Расходы на модель агентов достигли {percent}% лимита этого месяца",
  "agentSessions.spendWarningBody":
    "Использовано {used} из {cap}. Новые запросы к модели прекратятся по достижении лимита.",
  "agentSessions.spendWarningBodyCharge":
    "Использовано {used} из {cap} сверх кредитов на оплату. Сначала расходуются кредиты на оплату; когда расходы сверх них достигнут {cap}, с карты на счёте будет списана сумма, а сессии продолжат работу. Новые запросы к модели прекратятся, только если списание не удастся.",
  "agentSessions.spendWarningBodyCeiling":
    "Использовано {used} из {cap} сверх кредитов на оплату. Сначала расходуются кредиты на оплату; новые запросы к модели прекратятся, когда расходы сверх них достигнут {cap}.",
  "agentSessions.spendReachedTitle.cap":
    "Достигнут месячный лимит расходов на модель агентов",
  "agentSessions.spendReachedTitle.newWorkspace":
    "Достигнут лимит расходов для нового рабочего пространства",
  "agentSessions.spendReachedTitle.locked":
    "Расходы на модель агентов приостановлены",
  "agentSessions.spendReachedBody.cap":
    "Это рабочее пространство израсходовало {used} из месячного лимита {cap}, поэтому новые сессии запустить нельзя. Администратор рабочего пространства может повысить лимит, либо он сбросится 1-го числа (UTC).",
  "agentSessions.spendReachedBody.capMax":
    "Это рабочее пространство израсходовало {used} из месячного лимита {cap} — максимально возможного, поэтому новые сессии запустить нельзя. Лимит сбросится 1-го числа (UTC); если вам нужен более высокий лимит, {support}.",
  "agentSessions.spendReachedBody.newWorkspace":
    "Новые рабочие пространства могут потратить до {cap} на модель от bex до первого успешного платежа. После этого лимит повысится, либо сбросится 1-го числа (UTC).",
  "agentSessions.spendReachedBody.locked":
    "Неудачный или оспоренный платёж ограничивает расходы этого рабочего пространства на модель агентов суммой {cap}. Урегулируйте неоплаченный платёж в разделе «Оплата», затем запустите новую сессию.",
  "agentSessions.spendIncreaseCap": "Повысить лимит",
  "agentSessions.spendGoToBilling": "Перейти к оплате",
  "agentSessions.spendBalanceDueTitle": "Платёж не прошёл",
  "agentSessions.spendBalanceDueBody":
    "Сессии агентов на модели от bex приостановлены, пока не будет оплачен неоплаченный счёт.",
  "agentSessions.spendReachedHiddenTitle":
    "Достигнут лимит расходов на модель агентов",
  "agentSessions.spendReachedHiddenBody":
    "Это рабочее пространство достигло лимита расходов на модель агентов, поэтому новые сеансы с моделью от bex запустить нельзя. Обратитесь к администратору рабочего пространства.",
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT":
    "Новые рабочие пространства могут одновременно запускать не более {limit} сессий агентов на модели от bex до первого успешного платежа. Дождитесь завершения выполняющейся сессии или остановите одну из них и повторите попытку.",
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT_locked":
    "После неудачного или оспоренного платежа это рабочее пространство может одновременно запускать не более {limit} сессий агентов на модели от bex. Урегулируйте неоплаченный платёж в разделе «Оплата», чтобы снять ограничение.",
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_INVALID":
    "Лимит расходов должен быть больше $0 и не более $100 000.",
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE":
    "Лимит расходов применяется только к сессиям на модели от bex. Это рабочее пространство использует собственный ключ модели, поэтому уберите лимит или переключите рабочее пространство на модель bex в разделе «Настройки → Агенты».",
  "agentSessions.spendLimitLabel": "Лимит расходов (USD)",
  "agentSessions.spendLimitPlaceholder": "Лимит расходов",
  "agentSessions.spendLimitHint":
    "Необязательно. Сессия остановится, когда расходы на модель bex достигнут этой суммы (больше $0, не более $100 000).",
  "agentSessions.spendLimitInvalid":
    "Введите сумму больше $0 и не более $100 000 или оставьте поле пустым.",
  "agentSessions.failureSessionSpendLimitReached":
    "Эта сессия остановлена, потому что расходы на модель достигли лимита сессии в {limit}. Запустите новую сессию с более высоким лимитом, чтобы продолжить.",
  "agentSessions.spendNote": "Расходы на модель: {spent}",
  "agentSessions.spendNoteWithLimit":
    "Расходы на модель: {spent} из лимита сессии {limit}",
  "agentSessions.costNote":
    "Стоимость {total} · модель {model}, вычисления {compute}",
  "agentSessions.costNoteWithLimit":
    "Стоимость {total} · модель {model} из лимита сессии {limit}, вычисления {compute}",
  "agentSessions.resultTitle": "Результат",
  "agentSessions.resultDraftTitle": "Черновой результат",
  "agentSessions.resultDraftHint":
    "Пока не окончательный. Агент ещё может его изменить.",
  "agentSessions.resultCopy": "Копировать JSON",
  "agentSessions.resultCopied": "Скопировано",
  "agentSessions.failureSpendCapReached":
    "Это рабочее пространство достигло месячного лимита расходов на модель агентов. Администратор может повысить лимит в разделе «Настройки → Агенты», либо он сбросится 1-го числа (UTC).",
  "agentSessions.failureRepoNotConnected":
    "Подключения GitHub этого рабочего пространства больше не дают доступа к репозиторию сессии, поэтому bex не удалось его клонировать. Подключите его снова в разделе «Настройки аккаунта → Интеграции» и повторите попытку.",
  "agentSessions.failureStarterLostAccess":
    "Остановлено: человек, который начал этот ход, больше не может запускать ходы агента в этом рабочем пространстве. Чтобы продолжить, разработчик или администратор может отправить сообщение.",
  "agentSessions.failureBalanceDue":
    "Платёж для этого рабочего пространства не прошёл. Оплатите неоплаченный счёт в разделе «Оплата», затем запустите новую сессию.",
  "agentSessions.failureProviderScheduleHint":
    "Следующий запуск автоматизации по расписанию состоится как обычно.",
  "agentSessions.failureLimitTitle": "Ход остановлен по достижении лимита",
  "agentSessions.failureSetupTitle": "Не удалось настроить репозиторий",
  "agentSessions.failureSetupHint":
    "Шаг настройки в окружении этого репозитория завершился ошибкой, поэтому агент не запустился и расходы на модель не начислялись. Исправьте шаг в разделе «Настройки → Агенты → Окружения репозиториев» и повторите попытку.",
  "agentSessions.failureSetupAction": "Редактировать окружение репозитория",
  "agentSessions.costTotal": "Стоимость модели: {amount}",
  "agentSessions.costTotalAll": "Общая стоимость: {amount}",
  "agentSessions.costBreakdown": "Модель {model} · вычисления {compute}",
  "agentSessions.costByo": "Оплачивается вашим поставщиком",
  "agentSessions.costTitle": "Стоимость модели по ходам",
  "agentSessions.costTurn": "Ход {turn}",
  "agentSessions.costSetup": "До первого хода",
  "agentSessions.costTurnTokens":
    "Токены: входные {input} · выходные {output} · кэш {cache}",
  "agentSessions.costTurnEstimated_one":
    "Включая {count} остановленный запрос, оплата по оценке",
  "agentSessions.costTurnEstimated_few":
    "Включая {count} остановленных запроса, оплата по оценке",
  "agentSessions.costTurnEstimated_many":
    "Включая {count} остановленных запросов, оплата по оценке",
  "agentSessions.costTurnEstimated_other":
    "Включая {count} остановленного запроса, оплата по оценке",
  "agentSessions.costPricing": "Оплата по стоимости поставщика модели + 30%.",
  "agentSessions.secretsButton": "Секреты",
  "agentSessions.secretsButtonCount_one": "Секреты (прикреплено: {count})",
  "agentSessions.secretsButtonCount_few": "Секреты (прикреплено: {count})",
  "agentSessions.secretsButtonCount_many": "Секреты (прикреплено: {count})",
  "agentSessions.secretsButtonCount_other": "Секреты (прикреплено: {count})",
  "agentSessions.secretsTitle": "Секреты для этой сессии",
  "agentSessions.secretsDescription":
    "Агент читает каждый из них как переменную окружения. Значения больше не показываются и скрываются в транскрипте.",
  "agentSessions.secretsWorkspace": "Секреты рабочего пространства",
  "agentSessions.secretsWorkspaceLoadFailed":
    "Не удалось загрузить секреты агентов рабочего пространства.",
  "agentSessions.secretsWorkspaceEmpty":
    "Секретов рабочего пространства пока нет.",
  "agentSessions.secretsManage": "Управлять в настройках",
  "agentSessions.secretsInline": "Только для этой сессии",
  "agentSessions.secretsRemove": "Удалить {name}",
  "agentSessions.secretsNamePlaceholder": "NAME",
  "agentSessions.secretsNameLabel": "Название секрета",
  "agentSessions.secretsValuePlaceholder": "Значение",
  "agentSessions.secretsValueLabel": "Значение секрета",
  "agentSessions.secretsAdd": "Добавить",
  "agentSessions.secretsHint": "Удаляется вместе с сессией.",
  "agentSessions.secretsFull": "Сессия может содержать не более 20 секретов.",
  "agentSessions.secretsDuplicate":
    "В этой сессии уже есть секрет с таким названием.",
  "agentSessions.secretsScopeRepo": "Этот репозиторий",
  "agentSessions.secretsScopeOtherRepo": "Только в {repo}",
  "agentSessions.appliedSecretsTitle": "Секреты в последнем ходе",
  "agentSessions.appliedSecretSource.inline": "эта сессия",
  "agentSessions.appliedSecretSource.explicit": "выбран",
  "agentSessions.appliedSecretSource.repo": "репозиторий",
  "agentSessions.appliedSecretSource.workspace": "рабочее пространство",
  "agentSessions.metaSecrets_one": "{count} секрет",
  "agentSessions.metaSecrets_few": "{count} секрета",
  "agentSessions.metaSecrets_many": "{count} секретов",
  "agentSessions.metaSecrets_other": "{count} секрета",
  "agentSessions.skillsButton": "Навыки",
  "agentSessions.skillsButtonCount_one": "Навыки (выбрано: {count})",
  "agentSessions.skillsButtonCount_few": "Навыки (выбрано: {count})",
  "agentSessions.skillsButtonCount_many": "Навыки (выбрано: {count})",
  "agentSessions.skillsButtonCount_other": "Навыки (выбрано: {count})",
  "agentSessions.skillsTitle": "Навыки для этого хода",
  "agentSessions.skillsDescription":
    "Агент следует каждому выбранному навыку. Включённые навыки он может применять и сам.",
  "agentSessions.skillsLoadFailed":
    "Не удалось загрузить навыки рабочего пространства.",
  "agentSessions.skillsEmpty": "В этом рабочем пространстве пока нет навыков.",
  "agentSessions.skillsManage": "Управление навыками",
  "agentSessions.skillsArgumentsLabel": "Аргументы для {name}",
  "agentSessions.skillsArgumentsPlaceholder": "Аргументы (необязательно)",
  "agentSessions.skillsArgumentsInvalid": "Аргументы — одна строка, до 4 КиБ.",
  "agentSessions.skillsFull":
    "В одном ходе можно использовать не более 5 навыков.",
  "agentSessions.skillsHint":
    "Аргументы подставляются вместо $ARGUMENTS в навыке.",
  "agentSessions.skillsRemove": "Удалить {name}",
  "agentSessions.turnSkills": "Навыки, использованные в этом ходе",
  "agentSessions.turnOrigins": "Что скорректировало этот ход",
  "agentSessions.turnOriginReview": "Скорректировано по ревью от @{author}",
  "agentSessions.turnOriginReviewAnonymous": "Скорректировано по ревью PR",
  "agentSessions.turnOriginComment":
    "Скорректировано по комментарию к PR от @{author}",
  "agentSessions.turnOriginCommentAnonymous":
    "Скорректировано по комментарию к PR",
  "agentSessions.turnOriginCiFailure":
    "Скорректировано из-за неудачного запуска CI",
  "agentSessions.turnOriginCiFailureOnBase":
    "Скорректировано из-за неудачного запуска CI; некоторые проверки также не проходят в {base}, и дело не в этом изменении",
  "agentSessions.turnOriginsStart": "Что запустило эту сессию",
  "agentSessions.turnOriginStartComment": "Запущено по комментарию @{author}",
  "agentSessions.turnOriginStartCommentAnonymous":
    "Запущено по комментарию к PR",
  "agentSessions.lineage.childSessions": "Дочерние сессии",
  "agentSessions.lineage.childCardTitle": "Создана сессия",
  "agentSessions.lineage.agentsPanel": "Агенты",
  "agentSessions.lineage.viewSession": "Открыть сессию",
  "agentSessions.lineage.parentSession": "Родительская сессия",
  "agentSessions.lineage.collapsePanel": "Свернуть панель «Агенты»",
  "agentSessions.lineage.expandPanel": "Развернуть панель «Агенты»",
  "agentSessions.lineage.collapseChildren": "Скрыть дочерние сессии",
  "agentSessions.lineage.expandChildren": "Показать дочерние сессии",
  "agentSessions.lineage.status.working": "Работает",
  "agentSessions.lineage.status.done": "Готово",
  "agentSessions.lineage.status.failed": "Сбой",
  "agentSessions.lineage.status.canceled": "Отменена",
  "agentSessions.sidebarMine": "Мои",
  "agentSessions.sidebarEveryone": "Все",
  "agentSessions.sidebarOwnerFilter": "Чьи сессии",
  "agentSessions.sidebarEmptyMine":
    "Вы не запускали сессий. Более старые сессии — на вкладке «Все».",
  "agentSessions.startedByPerson": "Запустил(а) {name}",
  "agentSessions.startedForPerson": "для {name}",
  "agentSessions.editTags": "Редактировать теги",
  "agentSessions.editTagsTitle": "Редактирование тегов",
  "agentSessions.editTagsDescription":
    "Теги заменяют текущие теги сессии. Разделяйте их запятыми или пробелами; оставьте поле пустым, чтобы очистить.",
  "agentSessions.editTagsHint":
    "До 20 тегов: строчные буквы, цифры, двоеточие, подчёркивание или дефис.",
  "agentSessions.editTagsSave": "Сохранить теги",
  "agentSessions.editTagsSaved": "Теги сохранены",
  "agentSessions.settings": "Настройки",
  "agentSessions.settingsTitle": "Настройки сессии",
  "agentSessions.settingsDescription":
    "Что действует для этой сессии, пока она работает. Изменить это может только администратор рабочего пространства.",
  "agentSessions.settingsGithubCliHint":
    "«Выкл.» отключает gh для этой сессии и запущенных ею сессий со следующего вызова gh. «Вкл.» или «Наследовать» возвращает gh со следующего хода сессии.",
  "agentSessions.settingsSave": "Сохранить настройки",
  "agentSessions.settingsSaved": "Настройки сохранены",
  "agentSessions.terminalButton": "Терминал",
  "agentSessions.terminalTitle": "Терминал",
  "agentSessions.terminalDescription":
    "Оболочка в песочнице этой сессии, в /workspace. При открытии закрытая песочница запускается.",
  "agentSessions.terminalConnecting": "Подключение к песочнице…",
  "agentSessions.terminalStarting": "Запуск песочницы…",
  "agentSessions.terminalStartingDetail":
    "Оболочка откроется, как только песочница запустится, обычно в течение минуты.",
  "agentSessions.terminalStillStarting":
    "Песочница всё ещё запускается ({elapsed}). Оболочка откроется, как только она запустится.",
  "agentSessions.terminalConnected": "Подключено",
  "agentSessions.terminalClosed": "Сессия закрыта",
  "agentSessions.terminalErrorStatus": "Ошибка подключения",
  "agentSessions.terminalEnded": "Сессия завершена",
  "agentSessions.terminalReconnect": "Переподключиться",
  "agentSessions.terminalErrorGeneric":
    "Не удалось открыть оболочку в песочнице.",
  "agentSessions.terminalUnavailable":
    "Терминал в браузере не включён на этой платформе. Откройте песочницу по SSH через «Подключиться».",
  "agentSessions.terminalCanceled":
    "Эта сессия отменена, поэтому открывать нечего.",
  "agentSessions.terminalArchived":
    "Эта сессия в архиве, и её песочница закрыта. Разархивируйте её, чтобы открыть терминал.",
  "agentSessions.terminalCannotStart":
    "Эта сессия не выполняется, и её песочница закрыта. Чтобы снова запустить её, отправьте сессии сообщение, а затем снова откройте терминал.",
  "agentSessions.terminalStartRefused":
    "Не удалось запустить песочницу: {reason}",
  "agentSessions.terminalEndRevoked": "Ваш доступ к этой сессии прекращён.",
  "agentSessions.terminalEndSandboxGone":
    "Песочница остановилась. Переподключитесь, чтобы снова запустить её.",
  "agentSessions.terminalEndTimeout":
    "Терминал достиг ограничения по времени. Переподключитесь, чтобы продолжить работу.",
  "agentSessions.terminalEndUnverified":
    "Не удалось повторно проверить ваш доступ, поэтому терминал закрыт. Переподключитесь, чтобы попробовать снова.",
  "agentSessions.terminalEndNoSandbox":
    "Песочница не запустилась. Переподключитесь, чтобы попробовать снова.",
  "agentSessions.terminalEndWakeTimeout":
    "Песочница не запустилась вовремя. Переподключитесь, чтобы попробовать снова.",
  "agentSessions.terminalSandboxClosed":
    "Песочница этой сессии закрыта. Запустите её, чтобы открыть оболочку.",
  "agentSessions.terminalStartSandbox": "Запустить песочницу",
};

export default ruAgentSessions;
