import type { TranslationEntry } from "@/i18n";

const ruEnvironments: Record<string, TranslationEntry> = {
  "environments.heading": {
    message: "Окружения",
    description: "Section heading above a project page's environments list",
  },
  "environments.selectorLabel": {
    message: "Выбранное окружение",
    description:
      "Accessible label for the Project overview Environment selector",
  },
  "environments.newButton": {
    message: "Новое окружение",
    description: "Button that opens the new-environment dialog",
  },
  "environments.emptyBody": {
    message:
      "Окружений пока нет. Создайте одно (например, staging или production), чтобы сгруппировать ресурсы этого проекта.",
    description: "Empty state shown when a project has no environments",
  },
  "environments.errorBody": {
    message: "Не удалось загрузить окружения. Повторите попытку чуть позже.",
    description: "Error state shown when the environments query fails",
  },
  "environments.refreshErrorBody": {
    message:
      "Не удалось обновить окружения. Показаны последние загруженные данные.",
    description:
      "Inline notice when a background refresh of environments fails while the previously loaded environments stay on screen",
  },
  "environments.resourceCount_one": {
    message: "{count} ресурс",
    description:
      "Count of visible services+databases+key-value instances assigned to an environment, next to its name (singular)",
  },
  "environments.resourceCount_few": {
    message: "{count} ресурса",
    description:
      "Count of visible services+databases+key-value instances assigned to an environment, next to its name (plural)",
  },
  "environments.resourceCount_many": {
    message: "{count} ресурсов",
    description:
      "Count of visible services+databases+key-value instances assigned to an environment, next to its name (plural)",
  },
  "environments.resourceCount_other": {
    message: "{count} ресурса",
    description:
      "Count of visible services+databases+key-value instances assigned to an environment, next to its name (plural)",
  },
  "environments.moreActions": {
    message: "Другие действия",
    description:
      "Accessible label for an environment card's overflow (•••) menu",
  },
  "environments.cardEmpty": {
    message: "В этом окружении пока нет ресурсов.",
    description:
      "Shown inside an environment card when it has no assigned resources",
  },
  "environments.createTitle": {
    message: "Новое окружение",
    description: "New-environment dialog title",
  },
  "environments.createDescription": {
    message:
      "Сгруппируйте часть ресурсов этого проекта под одним названием, например staging или production.",
    description: "New-environment dialog description",
  },
  "environments.fieldName": {
    message: "Название",
    description: "New-environment dialog name field label",
  },
  "environments.fieldNamePlaceholder": {
    message: "staging",
    description: "New-environment dialog name field placeholder",
  },
  "environments.cancel": {
    message: "Отмена",
    description: "Cancel button shared by the environment dialogs",
  },
  "environments.createSubmit": {
    message: "Создать окружение",
    description: "New-environment dialog submit button",
  },
  "environments.createSuccess": {
    message: "Окружение «{name}» создано.",
    description: "Toast shown after an environment is created",
  },
  "environments.createRefreshFailed": {
    message:
      "Окружение «{name}» создано, но список не удалось обновить. Повторите попытку или перезагрузите страницу, чтобы увидеть его.",
    description:
      "Warning after the environment was created but re-reading the list failed; creation must not be retried or reported as failed (w4/231)",
  },
  "environments.createError": {
    message: "Не удалось создать окружение «{name}».",
    description: "Toast shown when creating an environment fails",
  },
  "environments.deleteSuccess": {
    message: "Окружение {name} успешно удалено.",
    description:
      "Toast shown after an environment is deleted (Render's words, w1/m683)",
  },
  "environments.deleteRefreshFailed": {
    message:
      "Окружение «{name}» удалено, но список не удалось обновить. Повторите попытку или перезагрузите страницу, чтобы обновить его.",
    description:
      "Warning after the environment was deleted but re-reading the list failed; deletion must not be retried or reported as failed (w4/290)",
  },
  "environments.moveServicesTitle": {
    message: "Перенос сервисов",
    description: "Move Services modal title (Render's words, w1/m685)",
  },
  "environments.moveServicesDescription": {
    message: "Перенести следующие сервисы в моё окружение {environment}.",
    description:
      "Move Services modal description; {environment} = the environment's name as a chip that links to it",
  },
  "environments.moveServicesLabel": {
    message: "Сервисы",
    description: "Move Services modal field label",
  },
  "environments.moveServicesSearch": {
    message: "Найдите сервисы для переноса…",
    description: "Placeholder of the Move Services modal's search",
  },
  "environments.moveServicesUngroupedHeading": {
    message: "Сервисы вне проектов",
    description:
      "Move Services modal: heading over the resources that are in no project",
  },
  "environments.moveServicesFrom": {
    message: "Из {project} / {environment}",
    description:
      "Tooltip of a resource chosen in the Move Services modal: where it is now",
  },
  "environments.moveServicesUngrouped": {
    message: "Вне проектов",
    description:
      "Tooltip of a resource chosen in the Move Services modal that is in no project",
  },
  "environments.moveServicesNone": {
    message: "Нет доступных сервисов",
    description: "Move Services modal: nothing is left to choose",
  },
  "environments.moveServicesNoMatch": {
    message: "Нет сервисов по запросу «{query}»",
    description:
      "Move Services modal: the search matches nothing; {query} = the text searched for",
  },
  "environments.moveServicesRemove": {
    message: "Удалить {name}",
    description:
      "Accessible name of the button that takes a chosen resource back out of the Move Services modal's field",
  },
  "environments.moveServicesUnavailable": {
    message:
      "Некоторые ресурсы не удалось загрузить, поэтому сейчас их нельзя перенести.",
    description:
      "Move Services modal: a list it offers resources from failed to load; offers Try again",
  },
  "environments.moveServicesSubmit": {
    message: "Перенести сервис",
    description: "Move Services modal button with none or one resource chosen",
  },
  "environments.moveServicesSubmitCount_one": {
    message: "Перенести {count} сервис",
    description:
      "Move Services modal button with two or more resources chosen; {count} = how many",
  },
  "environments.moveServicesSubmitCount_other": {
    message: "Перенести {count} сервиса",
    description:
      "Move Services modal button with two or more resources chosen; {count} = how many",
  },
  "environments.moveServicesSubmitCount_many": {
    message: "Перенести {count} сервисов",
    description:
      "Move Services modal button with two or more resources chosen; {count} = how many",
  },
  "environments.moveServicesSubmitCount_few": {
    message: "Перенести {count} сервиса",
    description:
      "Move Services modal button with two or more resources chosen; {count} = how many",
  },
  "environments.moveErrorTitle": {
    message: "Произошла ошибка.",
    description: "Move Services modal: title of the error box",
  },
  "environments.moveError": {
    message: "Ошибка: {message}",
    description:
      "Move Services modal: why nothing could be moved, under the error box's title",
  },
  "environments.moveRefused": {
    message: "{name}: {reason}",
    description:
      "Move Services modal: one line per resource that did not move; {name} = the resource, {reason} = why",
  },
  "environments.moveFailed_one": {
    message: "Перенос не удался. Попробуйте ещё раз чуть позже. Извините!",
    description:
      "Why a move failed when bex-api gives no reason (Render's words); the plural is for several resources",
  },
  "environments.moveFailed_other": {
    message: "Перенос не удался. Попробуйте ещё раз чуть позже. Извините!",
    description:
      "Why a move failed when bex-api gives no reason (Render's words); the plural is for several resources",
  },
  "environments.moveFailed_many": {
    message: "Перенос не удался. Попробуйте ещё раз чуть позже. Извините!",
    description:
      "Why a move failed when bex-api gives no reason (Render's words); the plural is for several resources",
  },
  "environments.moveFailed_few": {
    message: "Перенос не удался. Попробуйте ещё раз чуть позже. Извините!",
    description:
      "Why a move failed when bex-api gives no reason (Render's words); the plural is for several resources",
  },
  "environments.moveNeedsAdmin": {
    message: "Вывести его из {environment} может только администратор.",
    description:
      "Why a resource could not move: the environment it is in is isolated or restricts inbound IPs, so an admin has to move it out",
  },
  "environments.moveRefreshFailed": {
    message:
      "Не удалось обновить, где сейчас находятся сервисы. Повторите попытку или перезагрузите страницу, прежде чем переносить их снова.",
    description:
      "Warning after a move whose result could not be read back; its action reads again, it never moves again",
  },
  "environments.movedServiceInto": {
    message: "{name} теперь в окружении {environment} проекта {project}.",
    description:
      "Toast after one resource moved into an environment; {name} and {project} link to their pages",
  },
  "environments.movedServicesInto_one": {
    message:
      "{count} сервис теперь в окружении {environment} проекта {project}.",
    description:
      "Toast after several resources moved into an environment; {project} links to its page",
  },
  "environments.movedServicesInto_other": {
    message:
      "{count} сервиса теперь в окружении {environment} проекта {project}.",
    description:
      "Toast after several resources moved into an environment; {project} links to its page",
  },
  "environments.movedServicesInto_many": {
    message:
      "{count} сервисов теперь в окружении {environment} проекта {project}.",
    description:
      "Toast after several resources moved into an environment; {project} links to its page",
  },
  "environments.movedServicesInto_few": {
    message:
      "{count} сервиса теперь в окружении {environment} проекта {project}.",
    description:
      "Toast after several resources moved into an environment; {project} links to its page",
  },
  "environments.movedServiceOut": {
    message: "{name} больше не в проекте {project}.",
    description:
      "Toast after one resource left its project; {name} and {project} link to their pages",
  },
  "environments.movedServicesOut_one": {
    message: "{count} сервис больше не в проекте {project}.",
    description:
      "Toast after several resources left their project; {project} links to its page",
  },
  "environments.movedServicesOut_other": {
    message: "{count} сервиса больше не в проекте {project}.",
    description:
      "Toast after several resources left their project; {project} links to its page",
  },
  "environments.movedServicesOut_many": {
    message: "{count} сервисов больше не в проекте {project}.",
    description:
      "Toast after several resources left their project; {project} links to its page",
  },
  "environments.movedServicesOut_few": {
    message: "{count} сервиса больше не в проекте {project}.",
    description:
      "Toast after several resources left their project; {project} links to its page",
  },
  "environments.settingsAction": {
    message: "Все настройки",
    description: "Environment overflow-menu action opening ACL settings",
  },
  "environments.protectedBadge": {
    message: "Защищено",
    description: "Badge shown beside a protected environment name",
  },
  "environments.ipAllowListLabel": {
    message: "Ограничения входящих IP",
    description: "Environment inbound-IP allowlist heading",
  },
  "environments.ipAllowListHint": {
    message:
      "Только перечисленные диапазоны CIDR могут обращаться к публичным сервисам, Static Site и хранилищам данных этого окружения. Источник также должен соответствовать собственным правилам IP каждого ресурса.",
    description: "Environment inbound-IP allowlist explanation",
  },
  "environments.ipAllowListOpen": {
    message:
      "Правил нет — публичные ресурсы этого окружения будут БЛОКИРОВАТЬ весь трафик. Добавьте 0.0.0.0/0 и ::/0, чтобы разрешить всё.",
    description: "Empty environment inbound-IP allowlist state (deny-all)",
  },
  "environments.ipAllowListRemove": {
    message: "Удалить {cidr}",
    description: "Accessible label for an inbound-IP rule remove button",
  },
  "environments.ipAllowListRuleCIDR": {
    message: "Блок CIDR для правила {number}",
    description: "Accessible label for an existing inbound-IP rule CIDR",
  },
  "environments.ipAllowListRuleDescription": {
    message: "Описание для правила {number}",
    description: "Accessible label for an existing inbound-IP rule description",
  },
  "environments.ipAllowListNewCIDR": {
    message: "Новый блок CIDR",
    description: "Accessible label for a new inbound-IP rule CIDR",
  },
  "environments.ipAllowListNewDescription": {
    message: "Описание нового правила",
    description: "Accessible label for a new inbound-IP rule description",
  },
  "environments.ipAllowListDescriptionPlaceholder": {
    message: "Описание (необязательно)",
    description: "Placeholder for an inbound-IP rule description",
  },
  "environments.ipAllowListScalePlanOnly": {
    message:
      "Правила входящих IP для окружений требуют тарифа Scale или выше. Уже заданные правила продолжают действовать и могут быть сброшены.",
    description:
      "Hint replacing the editable IP rules below the Scale plan (w8/m137)",
  },
  "environments.ipAllowListResetAllowAll": {
    message: "Сбросить и разрешить всё",
    description:
      "Button resetting an environment's inbound IP rules to allow-all below the Scale plan (w8/m137)",
  },
  "environments.ipAllowListInvalid": {
    message: "Введите уникальные корректные блоки CIDR IPv4 или IPv6.",
    description:
      "Inline validation when an environment allow list block is not a unique, valid CIDR",
  },
  "environments.ipAllowListAdd": {
    message: "Добавить источник",
    description: "Button adding an inbound-IP CIDR rule",
  },
  "environments.resourceCountLoading": {
    message: "Подсчёт…",
    description:
      "Environment card header while its resource lists are still loading, instead of a count",
  },
  "environments.resourceCountUnknown": {
    message: "Количество недоступно",
    description:
      "Environment card header when a resource list has not answered, instead of a count",
  },
  "environments.resourcesUnavailable": {
    message:
      "Некоторые ресурсы не удалось загрузить, поэтому это окружение может быть неполным или устаревшим.",
    description:
      "Inline alert on a Project environment card when a resource list failed to load; offers Try again",
  },
  "environments.resourcesLoading": {
    message: "Загрузка ресурсов…",
    description:
      "Environment card line while its resource lists are still loading, instead of the empty message",
  },
  "environments.assignmentTitle": {
    message: "Проект",
    description: "Shared create-form Project/Environment selector heading",
  },
  "environments.assignmentProject": {
    message: "Проект",
    description: "Accessible label for a create-form Project selector",
  },
  "environments.assignmentProjectNone": {
    message: "Без проекта",
    description: "Unassigned Project selector option",
  },
  "environments.assignmentEnvironment": {
    message: "Окружение",
    description: "Accessible label for a create-form Environment selector",
  },
  "environments.assignmentEnvironmentNone": {
    message: "Без окружения",
    description: "Unassigned Environment selector option",
  },
  "environments.assignmentSelectedLoading": {
    message: "Загрузка…",
    description:
      "Label for a kept Project/Environment selection while its list is still loading",
  },
  "environments.assignmentSelectedUnavailable": {
    message: "Выбрано (название недоступно)",
    description:
      "Label for a kept Project/Environment selection whose list failed to load",
  },
  "environments.assignmentReadError": {
    message:
      "Не удалось загрузить проекты или окружения. Повторите попытку; сделанный вами выбор сохранён.",
    description:
      "Inline alert when the create form's Project or Environment list fails to load; the selection is kept",
  },
  "environments.assignmentHint": {
    message:
      "При создании ресурса выбор проекта отфильтровывает его окружения. Выберите окружение, чтобы добавить ресурс в этот проект. Если оставить «Без окружения», ресурс будет создан вне проектов. Если в проекте ещё нет окружений, сначала создайте одно на странице проекта.",
    description: "Shared create-form Environment-assignment hint",
  },
  "environments.protectedPlacementAdminOnly": {
    message:
      "Только администратор может создавать ресурсы в защищённом окружении и перемещать их в него или из него.",
    description:
      "Why a create or move control that targets (or leaves) a protected environment is disabled for a non-admin, and the message for the same server refusal (w3/m281)",
  },
  "environments.moveLinkedEnvGroups": {
    message:
      "Нельзя переместить сервис со связанными группами окружения. Вместо этого создайте новый сервис.",
    description:
      "Render's words for bex-api's refusal to move a service out of an environment while an env group there links it (SERVICE_MOVE_LINKED_ENV_GROUPS, w1/191)",
  },
  "environments.envGroupMoveLinkedServices": {
    message:
      "Нельзя переместить группу окружения, так как в этом окружении есть связанные с ней сервисы. Вместо этого клонируйте группу окружения в нужное окружение.",
    description:
      "Render's words for bex-api's refusal to move an env group out of its environment while a service there links it (ENV_GROUP_MOVE_LINKED_SERVICES, w1/191)",
  },
  "environments.protectedOptionAdminOnly": {
    message: "{environment} (только для администраторов)",
    description:
      "A protected environment in a create or move picker that a non-admin cannot choose ({environment} = its name)",
  },
  "environments.assignmentDescription": {
    message: "После создания он попадёт в выбранные проект и окружение.",
    description: "Shared create-form Project row description",
  },
  "environments.assignmentNoEnvironments": {
    message:
      "В этом проекте пока нет окружений. Сначала создайте окружение на странице проекта.",
    description:
      "Shared create-form note when the chosen Project has no Environment to add the resource to",
  },
  "environments.assignmentPickEnvironment": {
    message:
      "Выберите окружение, чтобы добавить ресурс в этот проект. С вариантом «Без окружения» он будет создан вне проектов.",
    description:
      "Shared create-form note when a Project is chosen but No environment is: only an Environment adds the resource to the Project",
  },
  "environments.assignmentEnvironmentPickProject": {
    message: "Сначала выберите проект",
    description:
      "Shared create-form Environment select while no Project is chosen (it is disabled until one is)",
  },
  "environments.protectedDescription": {
    message: "Защищённое окружение",
    description:
      "Line under a protected environment's section heading on the project page (Render's words, w1/m682); also the title of the Web Shell's permission block in a protected environment (w1/253)",
  },
  "environments.emptyTitle": {
    message: "Окружение {name} пусто",
    description:
      "Heading of an environment section with no services, Postgres or Key Value; {name} is the environment (Render's words, w1/m682)",
  },
  "environments.emptyBodyCreate": {
    message: "Начните работу с окружением: создайте новый сервис.",
    description:
      "An empty environment's sentence when the workspace has nothing to move into it (Render's words, w1/m682)",
  },
  "environments.emptyBodyCreateOrMove": {
    message:
      "Начните работу с окружением: создайте новый сервис или перенесите существующий.",
    description:
      "An empty environment's sentence when the workspace has resources that could move into it (Render's words, w1/m682)",
  },
  "environments.createNewService": {
    message: "Создать новый сервис",
    description:
      "An empty environment's button to the create flow with the project and environment chosen (Render's words, w1/m682)",
  },
  "environments.moveExistingServices": {
    message: "Перенести существующие сервисы",
    description:
      "An empty environment's button that moves existing resources into it (Render's words, w1/m682)",
  },
  "environments.noEnvGroups": {
    message: "В этом окружении нет групп окружения.",
    description:
      "An environment section's Env Groups view when the environment has none (Render's words, w1/m682)",
  },
  "environments.settingsPageTitle": {
    message: "Настройки окружения",
    description:
      "Heading of an environment's settings page, /project/<id>/environment/<envId>/settings (Render's words, w1/m683)",
  },
  "environments.settingsNavigation": {
    message: "Разделы настроек окружения",
    description:
      "Accessible name of the environment settings page's section navigation (w1/m683)",
  },
  "environments.settingsEdit": {
    message: "Изменить",
    description:
      "Button on an environment settings card that makes its field editable (Render's words, w1/m683)",
  },
  "environments.settingsCardSave": {
    message: "Сохранить",
    description:
      "Button that saves an environment settings card's change (Render's words, w1/m683)",
  },
  "environments.settingsUpdateError": {
    message: "При обновлении окружения произошла ошибка. Попробуйте ещё раз.",
    description:
      "Inline error on an environment settings card when the save failed for a reason the server did not name (Render's words, w1/m683)",
  },
  "environments.nameCardTitle": {
    message: "Название",
    description:
      "Title of the environment settings page's Name card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.nameCardDescription": {
    message: "Уникальное название вашего окружения",
    description:
      "Description of the environment settings page's Name card (Render's words, w1/m683)",
  },
  "environments.nameFieldLabel": {
    message: "Название окружения",
    description:
      "Accessible label of the Name card's field (Render's words, w1/m683)",
  },
  "environments.nameRequired": {
    message: "Название окружения обязательно",
    description:
      "Error under the Name card's field when it is saved empty (Render's words, w1/m683)",
  },
  "environments.nameInUse": {
    message: "Это название уже используется другим окружением в этом проекте",
    description:
      "Error under the Name card's field when another environment of the project has the name (Render's words, w1/m683)",
  },
  "environments.permissionsCardTitle": {
    message: "Разрешения",
    description:
      "Title of the environment settings page's Permissions card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.permissionsDefaultBody": {
    message:
      "По умолчанию все участники команды могут удалять и приостанавливать ресурсы, перемещать сервисы и управлять сетью баз данных.",
    description:
      "First paragraph of the Permissions card (Render's words, w1/m683)",
  },
  "environments.permissionsProtectedBody": {
    message:
      "Если пометить окружение как {protectedEnvironment}, удалять и приостанавливать ресурсы, перемещать сервисы и управлять сетью баз данных смогут только администраторы.",
    description:
      "Second paragraph of the Permissions card; {protectedEnvironment} is a link whose text is environments.permissionsProtectedLink (Render's words, w1/m683)",
  },
  "environments.permissionsProtectedLink": {
    message: "защищённое окружение",
    description:
      "Link text inside environments.permissionsProtectedBody, to the projects and environments docs (Render's words, w1/m683)",
  },
  "environments.permissionsLegend": {
    message: "Разрешения окружения",
    description:
      "Accessible name of the Permissions card's Default / Protected choice (Render's words, w1/m683)",
  },
  "environments.permissionsDefault": {
    message: "По умолчанию",
    description:
      "The Permissions card's option for an unprotected environment (Render's words, w1/m683)",
  },
  "environments.permissionsDefaultHint": {
    message: "Для staging и разработки",
    description:
      "Line under the Permissions card's Default option (Render's words, w1/m683)",
  },
  "environments.permissionsProtected": {
    message: "Защищённое",
    description:
      "The Permissions card's option for a protected environment (Render's words, w1/m683)",
  },
  "environments.permissionsProtectedHint": {
    message: "Лучше всего для продакшена",
    description:
      "Line under the Permissions card's Protected option (Render's words, w1/m683)",
  },
  "environments.removeRestrictionsTitle": {
    message: "Снять ограничения",
    description:
      "Title of the dialog that confirms unprotecting an environment, or allowing its cross-environment connections again (Render's words, w1/m683)",
  },
  "environments.removeProtectionBody": {
    message:
      "Если снять ограничения для окружения {name}, все участники команды смогут выполнять деструктивные действия. Вы уверены, что хотите это сделать?",
    description:
      "Body of the dialog that confirms unprotecting an environment; {name} is the environment (Render's words, w1/m683)",
  },
  "environments.removeRestrictionsConfirm": {
    message: "Да, снять ограничения",
    description:
      "Confirm button that unprotects an environment, or allows its cross-environment connections again (Render's words, w1/m683)",
  },
  "environments.connectionsNavLabel": {
    message: "Подключения",
    description:
      "Navigation entry of the environment settings page's Cross-Environment Connections card (Render's words, w1/m683)",
  },
  "environments.connectionsCardTitle": {
    message: "Подключения между окружениями",
    description:
      "Title of the environment settings page's connections card (Render's words, w1/m683)",
  },
  "environments.connectionsBody": {
    message:
      "Запретите трафику частной сети пересекать границу окружения, сохранив трафик между сервисами этого окружения.",
    description:
      "First paragraph of the Cross-Environment Connections card (Render's words, w1/m683)",
  },
  "environments.connectionsBodyOutside": {
    message:
      "Сервисы в этом окружении не смогут взаимодействовать с сервисами bex за его пределами.",
    description:
      "Second paragraph of the Cross-Environment Connections card (Render's words, with bex for Render, w1/m683)",
  },
  "environments.connectionsLegend": {
    message: "Подключения между окружениями",
    description:
      "Accessible name of the Cross-Environment Connections card's Allowed / Blocked choice (w1/m683)",
  },
  "environments.connectionsAllowed": {
    message: "Разрешены",
    description:
      "The Cross-Environment Connections card's option for an environment whose private traffic may cross its boundary (Render's words, w1/m683)",
  },
  "environments.connectionsAllowedHint": {
    message: "По умолчанию для новых окружений",
    description:
      "Line under the Cross-Environment Connections card's Allowed option (Render's words, w1/m683)",
  },
  "environments.connectionsBlocked": {
    message: "Заблокированы",
    description:
      "The Cross-Environment Connections card's option for an isolated environment (Render's words, w1/m683)",
  },
  "environments.connectionsBlockedHint": {
    message: "Рекомендуется для продакшен-окружений",
    description:
      "Line under the Cross-Environment Connections card's Blocked option (Render's words, w1/m683)",
  },
  "environments.connectionsPaywall": {
    message:
      "Перейдите на тариф {plan}, чтобы блокировать подключения между окружениями.",
    description:
      "Notice on the Cross-Environment Connections card below Pro; {plan} is the Pro plan's name (Render's words, w1/m683)",
  },
  "environments.permissionsPaywall": {
    message:
      "Защищённые окружения и командная работа доступны на тарифе {plan}.",
    description:
      "Notice on the Permissions card below Pro, unless the environment is already protected; {plan} is the Pro plan's name (Render's words, w41/m3)",
  },
  "environments.upgrade": {
    message: "Повысить тариф",
    description:
      "Button or link that opens Render's plan page from an environment's plan gate (Render's words, w1/m683, w3/m708)",
  },
  "environments.isolateTitle": {
    message: "Ограничить подключения",
    description:
      "Title of the dialog that confirms blocking an environment's cross-environment connections, and its confirm button (Render's words, w1/m683)",
  },
  "environments.isolateDescription": {
    message:
      "Подтвердите, что хотите изолировать подключения для {environment}",
    description:
      "Description of the dialog that confirms blocking or allowing an environment's cross-environment connections; {environment} is <project> / <environment> (Render's words, w1/m683)",
  },
  "environments.isolateRestrictBody": {
    message:
      "Трафик частной сети между этим окружением и вашими сервисами bex за его пределами будет заблокирован. Это может нарушить работу сервисов, которые зависят от трафика между окружениями.",
    description:
      "First paragraph of the dialog that confirms blocking cross-environment connections (Render's words, with bex for Render, w1/m683)",
  },
  "environments.isolateRestrictRestart": {
    message:
      "Уже открытые сетевые подключения не затрагиваются. Перезапустите сервисы в этом окружении, чтобы гарантированно закрыть все существующие подключения.",
    description:
      "Second paragraph of the dialog that confirms blocking cross-environment connections (Render's words, w1/m683)",
  },
  "environments.isolateRemoveBody": {
    message:
      "Трафик частной сети между этим окружением и вашими сервисами bex за его пределами больше не будет блокироваться.",
    description:
      "Body of the dialog that confirms allowing cross-environment connections again (Render's words, with bex for Render, w1/m683)",
  },
  "environments.isolateQuestion": {
    message: "Вы уверены, что хотите это сделать?",
    description:
      "Last line of the dialog that confirms blocking or allowing cross-environment connections (Render's words, w1/m683)",
  },
  "environments.isolationBlockedToast": {
    message: "Подключения между окружениями для {name} заблокированы.",
    description:
      "Toast after the section menu's toggle blocks an environment's cross-environment connections (Render's words, w1/m683)",
  },
  "environments.isolationAllowedToast": {
    message: "Подключения между окружениями для {name} разрешены.",
    description:
      "Toast after the section menu's toggle allows an environment's cross-environment connections again (Render's words, w1/m683)",
  },
  "environments.menuBlockConnections": {
    message: "Блокировать подключения между окружениями",
    description:
      "The environment section's ••• menu toggle that isolates the environment (Render's words, w1/m683)",
  },
  "environments.menuBlockConnectionsHint": {
    message: "Запретить трафику частной сети пересекать границу окружения.",
    description:
      "Line under the ••• menu's Block cross-environment connections toggle (Render's words, w1/m683)",
  },
  "environments.menuUpgradeToUnlock": {
    message: "{upgrade}, чтобы разблокировать эту функцию",
    description:
      "The ••• menu's plan gate on Block cross-environment connections below Pro; {upgrade} is a link whose text is environments.upgrade (Render's words, w1/m683)",
  },
  "environments.envGroupsCardTitle": {
    message: "Группы окружения",
    description:
      "Title of the environment settings page's Environment Groups card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.envGroupsNew": {
    message: "Новая группа окружения",
    description:
      "Button on the Environment Groups card that creates an env group in the environment (Render's words, w1/m683)",
  },
  "environments.envGroupsSearch": {
    message: "Поиск групп окружения",
    description:
      "Placeholder and accessible name of the Environment Groups card's search (Render's words, w1/m683)",
  },
  "environments.envGroupsNone": {
    message: "Группы окружения не найдены",
    description:
      "The Environment Groups card when the environment has no env groups (Render's words, w1/m683)",
  },
  "environments.networkingCardTitle": {
    message: "Сеть",
    description:
      "Title of the environment settings page's Networking card (inbound IP rules), and its navigation entry (Render's words, w1/m683)",
  },
  "environments.ipAllowListMoveUp": {
    message: "Переместить {cidr} вверх",
    description:
      "Accessible name of an environment IP rule's move-up button; {cidr} is the rule's CIDR block",
  },
  "environments.ipAllowListMoveDown": {
    message: "Переместить {cidr} вниз",
    description:
      "Accessible name of an environment IP rule's move-down button; {cidr} is the rule's CIDR block",
  },
  "environments.ipAllowListAllowsAll": {
    message: "Открыто для всех исходных IP",
    description:
      "The Networking card below Scale when the environment's rules are the allow-all pair",
  },
  "environments.ipAllowListSaved": {
    message: "Правила входящих IP для {name} сохранены.",
    description:
      "Toast after the Networking card saves an environment's inbound IP rules",
  },
  "environments.deleteCardTitle": {
    message: "Удалить окружение",
    description:
      "Title of the environment settings page's delete card, and its navigation entry (Render's words, w1/m683)",
  },
  "environments.deleteCardDescription": {
    message:
      "Это окружение вместе с его сервисами будет удалено навсегда. Это действие нельзя отменить.",
    description:
      "Description of the Delete Environment card (Render's words, w1/m683)",
  },
  "environments.deleteLastEnvironment": {
    message:
      "Это окружение нельзя удалить: в проекте должно быть хотя бы одно окружение. Вместо этого можно удалить {project}.",
    description:
      "Notice on the Delete Environment card for a project's only environment; {project} is a link whose text is environments.deleteLastEnvironmentProject (Render's words, w1/m683)",
  },
  "environments.deleteLastEnvironmentProject": {
    message: "проект",
    description:
      "Link text inside environments.deleteLastEnvironment, to the project's settings (Render's words, w1/m683)",
  },
  "environments.deleteButton": {
    message: "Удалить окружение",
    description:
      "The Delete Environment card's button, the confirmation dialog's title and its confirm button (Render's words, w1/m683)",
  },
  "environments.deleteDialogBody": {
    message:
      "Это окружение будет удалено навсегда вместе со всеми его сервисами. Чтобы сохранить какие-либо сервисы, сначала перенесите их из окружения.",
    description:
      "Body of the dialog that confirms deleting an environment (Render's words, w1/m683)",
  },
  "environments.deleteDialogEnvGroupsKept": {
    message:
      "Его группы окружения сохранятся, но станут неназначенными: они больше не относятся к этому окружению или проекту и останутся в разделе «Группы окружения».",
    description:
      "Added to the delete dialog's body when the environment holds env groups, which bex keeps (w1/m683)",
  },
  "environments.deleteFailed": {
    message:
      "Не удалось удалить окружение. Попробуйте ещё раз чуть позже. Извините!",
    description:
      "Error in the delete dialog when the delete failed for a reason the server did not name (Render's words, w1/m683)",
  },
  "environments.deleteLastEnvironmentRefused": {
    message:
      "Нельзя удалить последнее окружение проекта. Удалить весь проект по-прежнему можно.",
    description:
      "Error in the delete dialog when bex-api refuses deleting a project's only environment (LAST_ENVIRONMENT), as after another tab deleted its other one (Render's words, w1/181)",
  },
  "environments.deleteDefaultSandboxGroupRefused": {
    message:
      "Это окружение содержит группу песочниц по умолчанию. Сначала сделайте группой по умолчанию другую группу.",
    description:
      "Error in the delete dialog when bex-api refuses deleting an environment that contains the workspace's default sandbox group (default_sandbox_group_not_deletable; Render's words, w22/030)",
  },
  "environments.deleteCardDenied": {
    message: "Удаление окружения",
    description:
      "Title of the card that replaces Delete Environment for a member who may not delete the environment (Render's words, w1/m683)",
  },
  "environments.protectedDeleteAdminOnly": {
    message:
      "Только администратор может удалить защищённое окружение или окружение с изоляцией сети или правилами входящих IP.",
    description:
      "Why a non-Admin cannot delete an environment that is protected, isolated or has inbound IP rules (w1/m683)",
  },
  "environments.newMenuTrigger": {
    message: "Создать",
    description:
      "The full-width row under an environment section's resource table that opens Render's New menu (Render's words, w1/m684)",
  },
  "environments.newMenuCreateNew": {
    message: "Создать",
    description:
      "Header over the create items of an environment section's New menu (Render's words, w1/m684)",
  },
  "environments.newMenuEnvGroup": {
    message: "Группа окружения",
    description:
      "An environment section's New menu item that opens the New Environment Group page in that environment (Render's words, w1/m684)",
  },
  "environments.serviceLimitTitle": {
    message: "Больше сервисов с тарифом Pro",
    description:
      "Title of the paywall an environment's New row opens at the plan's services per workspace (Render's words, w1/m684)",
  },
  "environments.serviceLimitBody": {
    message:
      "Повысьте тариф, чтобы создавать неограниченное число сервисов и получить все возможности тарифа Pro.",
    description:
      "Body of the services-per-workspace paywall (Render's words, naming bex's Pro plan, w1/m684)",
  },
  "environments.noEnvGroupsBody": {
    message:
      "Группы окружения — это наборы переменных окружения и секретных файлов, которые можно использовать в нескольких сервисах внутри {name}.",
    description:
      "Under an environment's 'This environment has no env groups.'; {name} is the environment, drawn in bold (Render's words, w1/m684)",
  },
  "environments.chooserTitle": {
    message: "Создать {type}",
    description:
      "Heading of an environment's service-type chooser; {type} is 'Service' or the type under the pointer (Render's words, w1/m684)",
  },
  "environments.chooserTypeService": {
    message: "сервис",
    description:
      "The chooser heading's {type} before the pointer is on a type (Render's words, w1/m684)",
  },
  "environments.chooserDescription": {
    message: "Выберите тип сервиса, который хотите создать",
    description:
      "Line under the service-type chooser's heading (Render's words, w1/m684)",
  },
  "environments.chooserPageTitle": {
    message: "Добавить новый сервис",
    description:
      "The chooser's document title, before ' / <project> / <environment>' (Render's words, w1/m684)",
  },
  "environments.chooserCard.static_site.title": {
    message: "Static Sites",
    description:
      "Title of the chooser's static_site card (Render's words, w1/m684)",
  },
  "environments.chooserCard.static_site.description": {
    message:
      "Статический контент, раздаваемый через глобальную CDN. Подходит для фронтенда, блогов и контентных сайтов.",
    description:
      "Description on the chooser's static_site card (Render's words, w1/m684)",
  },
  "environments.chooserCard.web_service.title": {
    message: "Web Services",
    description:
      "Title of the chooser's web_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.web_service.description": {
    message:
      "Динамическое веб-приложение. Подходит для full-stack-приложений, API-серверов и мобильных бэкендов.",
    description:
      "Description on the chooser's web_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.private_service.title": {
    message: "Private Services",
    description:
      "Title of the chooser's private_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.private_service.description": {
    message:
      "Веб-приложение в частной сети, доступное только из других ваших сервисов bex.",
    description:
      "Description on the chooser's private_service card (Render's words, w1/m684)",
  },
  "environments.chooserCard.background_worker.title": {
    message: "Background Workers",
    description:
      "Title of the chooser's background_worker card (Render's words, w1/m684)",
  },
  "environments.chooserCard.background_worker.description": {
    message:
      "Долгоживущие сервисы, обрабатывающие асинхронные задачи, обычно из очереди заданий.",
    description:
      "Description on the chooser's background_worker card (Render's words, w1/m684)",
  },
  "environments.chooserCard.background_worker.link": {
    message: "Новый Worker",
    description:
      "Link on the chooser's background_worker card, apart from the create page's heading (Render's words, w1/183)",
  },
  "environments.chooserCard.background_worker.type": {
    message: "Worker",
    description:
      "The chooser heading's {type} with the pointer on the background_worker card: its link's words after 'New' (Render's words, w1/183)",
  },
  "environments.chooserCard.cron_job.title": {
    message: "Cron Jobs",
    description:
      "Title of the chooser's cron_job card (Render's words, w1/m684)",
  },
  "environments.chooserCard.cron_job.description": {
    message:
      "Кратковременные задачи, запускаемые по периодическому расписанию.",
    description:
      "Description on the chooser's cron_job card (Render's words, w1/m684)",
  },
  "environments.chooserCard.postgres.title": {
    message: "Postgres",
    description:
      "Title of the chooser's postgres card (Render's words, w1/m684)",
  },
  "environments.chooserCard.postgres.description": {
    message:
      "Реляционное хранилище данных. Поддерживает восстановление на момент времени, реплики для чтения и высокую доступность.",
    description:
      "Description on the chooser's postgres card (Render's words, w1/m684)",
  },
  "environments.chooserCard.keyvalue.title": {
    message: "Key Value",
    description:
      "Title of the chooser's keyvalue card (Render's words, w1/m684)",
  },
  "environments.chooserCard.keyvalue.description": {
    message:
      "Управляемое хранилище, совместимое с Redis®. Подходит в качестве общего кэша, брокера сообщений или очереди заданий.",
    description:
      "Description on the chooser's keyvalue card (Render's words, w1/m684)",
  },
  "environments.chooserCard.keyvalue.link": {
    message: "Новый инстанс Key Value",
    description:
      "Link on the chooser's keyvalue card, apart from the create page's heading (Render's words, w1/183)",
  },
  "environments.chooserCard.keyvalue.type": {
    message: "инстанс Key Value",
    description:
      "The chooser heading's {type} with the pointer on the keyvalue card: its link's words after 'New' (Render's words, w1/183)",
  },
  "environments.chooserCard.sandbox-group.title": {
    message: "Группа песочниц",
    description:
      "Title of the chooser's sandbox-group card (Render's words, w1/m684)",
  },
  "environments.chooserCard.sandbox-group.description": {
    message:
      "Изолированные временные вычислительные среды для запуска недоверенного кода.",
    description:
      "Description on the chooser's sandbox-group card (Render's words, w1/m684)",
  },
  "environments.movedServiceUngrouped": {
    message: "{name} перемещён в несгруппированные.",
    description: "Toast after one resource left an unknown project (Render's words, w2/m814)",
  },
  "environments.movedServicesUngrouped_one": {
    message: "{count} сервис перемещён в несгруппированные.",
    description: "Toast after one resource left an unknown project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesUngrouped_few": {
    message: "{count} сервиса перемещены в несгруппированные.",
    description: "Toast after few resources left an unknown project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesUngrouped_many": {
    message: "{count} сервисов перемещены в несгруппированные.",
    description: "Toast after many resources left an unknown project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesUngrouped_other": {
    message: "{count} сервиса перемещены в несгруппированные.",
    description: "Toast after other counts of resources left an unknown project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServiceIntoNewProject": {
    message: "{name} перемещён в новый проект {project}.",
    description: "Toast after one resource moved into an inline-created project (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewProject_one": {
    message: "{count} сервис перемещён в новый проект {project}.",
    description: "Toast after one resource moved into an inline-created project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewProject_few": {
    message: "{count} сервиса перемещены в новый проект {project}.",
    description: "Toast after few resources moved into an inline-created project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewProject_many": {
    message: "{count} сервисов перемещены в новый проект {project}.",
    description: "Toast after many resources moved into an inline-created project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewProject_other": {
    message: "{count} сервиса перемещены в новый проект {project}.",
    description: "Toast after other counts of resources moved into an inline-created project in bulk (Render's words, w2/m814)",
  },
  "environments.movedServiceIntoNewEnvironment": {
    message: "{name} перемещён в новое окружение {environment}.",
    description: "Toast after one resource moved into an inline-created environment (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewEnvironment_one": {
    message: "{count} сервис перемещён в новое окружение {environment}.",
    description: "Toast after one resource moved into an inline-created environment in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewEnvironment_few": {
    message: "{count} сервиса перемещены в новое окружение {environment}.",
    description: "Toast after few resources moved into an inline-created environment in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewEnvironment_many": {
    message: "{count} сервисов перемещены в новое окружение {environment}.",
    description: "Toast after many resources moved into an inline-created environment in bulk (Render's words, w2/m814)",
  },
  "environments.movedServicesIntoNewEnvironment_other": {
    message: "{count} сервиса перемещены в новое окружение {environment}.",
    description: "Toast after other counts of resources moved into an inline-created environment in bulk (Render's words, w2/m814)",
  },
};

export default ruEnvironments;
