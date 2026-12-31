const ruAudit: Record<string, string> = {
  "audit.title": "Журнал аудита",
  "audit.description":
    "Кто что сделал в этом рабочем пространстве, с разрешением или отказом — сначала новые. Виден только администраторам рабочего пространства.",
  "audit.columnTimestamp": "Метка времени",
  "audit.columnActor": "Исполнитель",
  "audit.columnSource": "Источник",
  "audit.columnAction": "Действие",
  "audit.columnStatus": "Статус",
  "audit.columnResource": "Ресурс",
  "audit.changeRename": "Название {from} → {to}",
  "audit.changeDomain": "Домен {domain}",
  "audit.changeEnvGroup": "Группа окружения {name}",
  "audit.changeEnvVars": "Переменные {keys}",
  "audit.changeSecretFiles": "Секретные файлы {names}",
  "audit.changeGrantScopes": "Права {scopes}",
  "audit.changeInstance": "Экземпляр {instance}",
  "audit.statusAllowed": "Разрешено",
  "audit.statusDenied": "Отклонено",
  "audit.actorUnknown": "Неизвестно",
  "audit.actorOutsider": "Не участник",
  "audit.oauthDelegation": "{client} · {scopes}",
  "audit.loadMore": "Показать ещё",
  "audit.emptyTitle": "Событий аудита пока нет",
  "audit.emptyBody":
    "Действия записи в этом рабочем пространстве появятся здесь.",
  "audit.errorTitle": "Не удалось загрузить журнал аудита",
  "audit.errorBody":
    "При загрузке журнала аудита этого рабочего пространства что-то пошло не так. Повторите попытку.",
  "audit.unavailableTitle": "Журнал аудита не настроен",
  "audit.unavailableBody":
    "В этом развёртывании bex не настроено хранилище журнала аудита.",
  "audit.planTitle": "Журнал аудита требует тарифа Pro",
  "audit.planBody":
    "Журнал аудита доступен на тарифе Pro и выше. Это рабочее пространство находится на тарифе Hobby.",
  "audit.exportStart": "Дата начала (UTC)",
  "audit.exportEnd": "Дата окончания (UTC)",
  "audit.exportCSV": "Экспортировать в CSV",
  "audit.exportHint":
    "Экспортирует события за период до {days} дн.: метка времени, исполнитель, событие, статус и метаданные.",
  "audit.exportRangeOrder": "Дата окончания не должна быть раньше даты начала.",
  "audit.exportRangeTooLong": "Экспорт может охватывать не более {days} дн.",
  "audit.exportTooLarge":
    "В этом диапазоне слишком много событий для разового экспорта. Выберите период короче.",
  "audit.exportFailed": "Не удалось выполнить экспорт. Повторите попытку.",
  "audit.exportRangeMissing": "Выберите дату начала и дату окончания.",
};

export default ruAudit;
