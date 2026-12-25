const ru: Record<string, string> = {
  "connectedAgents.title": "Подключённые агенты",
  "connectedAgents.description":
    "Клиенты OAuth, которым вы разрешили действовать от вашего имени. Отзыв сразу делает недействительными их токены доступа. Разрешения, выданные 24 декабря 2026 г. или раньше, могут здесь не отображаться; «Отключить всё» прекращает и их действие.",
  "connectedAgents.colClient": "Клиент",
  "connectedAgents.colScopes": "Права",
  "connectedAgents.colGranted": "Предоставлено",
  "connectedAgents.emptyTitle": "В списке нет агентов",
  "connectedAgents.emptyBody":
    "Здесь появятся агенты и приложения, которым вы дадите доступ.",
  "connectedAgents.errorTitle": "Не удалось загрузить подключённых агентов",
  "connectedAgents.errorBody":
    "Что-то пошло не так. Повторите попытку чуть позже.",
  "connectedAgents.revoke": "Отозвать",
  "connectedAgents.revokeNamed": "Отозвать подключённого агента {name}",
  "connectedAgents.revokeConfirmTitle": "Отозвать доступ для «{name}»?",
  "connectedAgents.revokeConfirmBody":
    "Все токены доступа этого клиента сразу станут недействительными. Чтобы он снова мог действовать от вашего имени, его нужно будет авторизовать заново.",
  "connectedAgents.revokeCancel": "Отменить",
  "connectedAgents.revokeSuccess": "Доступ для «{name}» отозван",
  "connectedAgents.revokeError": "Не удалось отозвать доступ для «{name}»",
  "connectedAgents.disconnectAll": "Отключить всё",
  "connectedAgents.disconnectAllConfirmTitle":
    "Отключить всех агентов и все приложения?",
  "connectedAgents.disconnectAllConfirmBody":
    "Все агенты и приложения, которым вы дали доступ, сразу потеряют доступ к вашему аккаунту, включая те, которых здесь нет. Вы также выйдете из bex CLI и из приложений bex для компьютера и телефона на всех устройствах. Ваши API-ключи и сессии в браузере продолжат работать.",
  "connectedAgents.disconnectAllSuccess": "Все агенты и приложения отключены",
  "connectedAgents.disconnectAllError":
    "Не удалось отключить всё. Повторите попытку.",
};

export default ru;
