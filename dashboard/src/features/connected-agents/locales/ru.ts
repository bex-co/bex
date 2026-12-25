import type { TranslationEntry } from "@/i18n";

const ru: Record<string, TranslationEntry> = {
  "connectedAgents.title": {
    message: "Подключённые агенты",
    description: "Connected Agents settings card title",
  },
  "connectedAgents.description": {
    message:
      "Клиенты OAuth, которым вы разрешили действовать от вашего имени. Отзыв сразу делает недействительными их токены доступа. Разрешения, выданные 24 декабря 2026 г. или раньше, могут здесь не отображаться; «Отключить всё» прекращает и их действие.",
    description:
      "Connected Agents settings card description. Hydra does not list some approvals from that date or earlier; Disconnect all is connectedAgents.disconnectAll",
  },
  "connectedAgents.colClient": {
    message: "Клиент",
    description: "Connected Agents table column: client name",
  },
  "connectedAgents.colScopes": {
    message: "Права",
    description: "Connected Agents table column: granted scopes",
  },
  "connectedAgents.colGranted": {
    message: "Предоставлено",
    description: "Connected Agents table column: grant date",
  },
  "connectedAgents.emptyTitle": {
    message: "В списке нет агентов",
    description:
      "Connected Agents empty state title: the list is empty, which does not mean nothing has access",
  },
  "connectedAgents.emptyBody": {
    message: "Здесь появятся агенты и приложения, которым вы дадите доступ.",
    description: "Connected Agents empty state body",
  },
  "connectedAgents.errorTitle": {
    message: "Не удалось загрузить подключённых агентов",
    description: "Connected Agents generic error state title",
  },
  "connectedAgents.errorBody": {
    message: "Что-то пошло не так. Повторите попытку чуть позже.",
    description: "Connected Agents generic error state body",
  },
  "connectedAgents.revoke": {
    message: "Отозвать",
    description: "Connected Agents row revoke confirmation button",
  },
  "connectedAgents.revokeNamed": {
    message: "Отозвать подключённого агента {name}",
    description:
      "Connected Agents row revoke button aria-label identifying the client",
  },
  "connectedAgents.revokeConfirmTitle": {
    message: "Отозвать доступ для «{name}»?",
    description: "Connected Agents revoke confirmation dialog title",
  },
  "connectedAgents.revokeConfirmBody": {
    message:
      "Все токены доступа этого клиента сразу станут недействительными. Чтобы он снова мог действовать от вашего имени, его нужно будет авторизовать заново.",
    description: "Connected Agents revoke confirmation dialog body",
  },
  "connectedAgents.revokeCancel": {
    message: "Отменить",
    description: "Connected Agents revoke confirmation dialog cancel button",
  },
  "connectedAgents.revokeSuccess": {
    message: "Доступ для «{name}» отозван",
    description: "Connected Agents revoke success toast",
  },
  "connectedAgents.revokeError": {
    message: "Не удалось отозвать доступ для «{name}»",
    description: "Connected Agents revoke failure toast",
  },
  "connectedAgents.disconnectAll": {
    message: "Отключить всё",
    description:
      "Connected Agents button, and its confirmation button, that ends every OAuth client's access at once",
  },
  "connectedAgents.disconnectAllConfirmTitle": {
    message: "Отключить всех агентов и все приложения?",
    description: "Connected Agents disconnect-all confirmation dialog title",
  },
  "connectedAgents.disconnectAllConfirmBody": {
    message:
      "Все агенты и приложения, которым вы дали доступ, сразу потеряют доступ к вашему аккаунту, включая те, которых здесь нет. Вы также выйдете из bex CLI и из приложений bex для компьютера и телефона на всех устройствах. Ваши API-ключи и сессии в браузере продолжат работать.",
    description: "Connected Agents disconnect-all confirmation dialog body",
  },
  "connectedAgents.disconnectAllSuccess": {
    message: "Все агенты и приложения отключены",
    description: "Connected Agents disconnect-all success toast",
  },
  "connectedAgents.disconnectAllError": {
    message: "Не удалось отключить всё. Повторите попытку.",
    description: "Connected Agents disconnect-all failure toast",
  },
};

export default ru;
