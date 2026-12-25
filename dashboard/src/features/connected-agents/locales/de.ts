import type { TranslationEntry } from "@/i18n";

const de: Record<string, TranslationEntry> = {
  "connectedAgents.title": {
    message: "Verbundene Agents",
    description: "Connected Agents settings card title",
  },
  "connectedAgents.description": {
    message:
      "OAuth-Clients, die du autorisiert hast, in deinem Namen zu handeln. Beim Widerrufen werden ihre Access-Tokens sofort ungültig. Autorisierungen vom 24. Dezember 2026 oder früher werden hier möglicherweise nicht aufgeführt; „Alle trennen“ beendet auch diese.",
    description:
      "Connected Agents settings card description. Hydra does not list some approvals from that date or earlier; Disconnect all is connectedAgents.disconnectAll",
  },
  "connectedAgents.colClient": {
    message: "Client",
    description: "Connected Agents table column: client name",
  },
  "connectedAgents.colScopes": {
    message: "Scopes",
    description: "Connected Agents table column: granted scopes",
  },
  "connectedAgents.colGranted": {
    message: "Erteilt",
    description: "Connected Agents table column: grant date",
  },
  "connectedAgents.emptyTitle": {
    message: "Keine Agents aufgeführt",
    description:
      "Connected Agents empty state title: the list is empty, which does not mean nothing has access",
  },
  "connectedAgents.emptyBody": {
    message: "Agents und Apps, die du autorisierst, erscheinen hier.",
    description: "Connected Agents empty state body",
  },
  "connectedAgents.errorTitle": {
    message: "Verbundene Agents konnten nicht geladen werden",
    description: "Connected Agents generic error state title",
  },
  "connectedAgents.errorBody": {
    message: "Etwas ist schiefgelaufen. Versuche es gleich noch einmal.",
    description: "Connected Agents generic error state body",
  },
  "connectedAgents.revoke": {
    message: "Widerrufen",
    description: "Connected Agents row revoke confirmation button",
  },
  "connectedAgents.revokeNamed": {
    message: "Verbundenen Agent {name} widerrufen",
    description:
      "Connected Agents row revoke button aria-label identifying the client",
  },
  "connectedAgents.revokeConfirmTitle": {
    message: "Zugriff für „{name}“ widerrufen?",
    description: "Connected Agents revoke confirmation dialog title",
  },
  "connectedAgents.revokeConfirmBody": {
    message:
      "Dadurch werden sofort alle Access-Tokens dieses Clients ungültig. Er muss erneut autorisiert werden, um wieder in deinem Namen zu handeln.",
    description: "Connected Agents revoke confirmation dialog body",
  },
  "connectedAgents.revokeCancel": {
    message: "Abbrechen",
    description: "Connected Agents revoke confirmation dialog cancel button",
  },
  "connectedAgents.revokeSuccess": {
    message: "Zugriff für „{name}“ widerrufen",
    description: "Connected Agents revoke success toast",
  },
  "connectedAgents.revokeError": {
    message: "Zugriff für „{name}“ konnte nicht widerrufen werden",
    description: "Connected Agents revoke failure toast",
  },
  "connectedAgents.disconnectAll": {
    message: "Alle trennen",
    description:
      "Connected Agents button, and its confirmation button, that ends every OAuth client's access at once",
  },
  "connectedAgents.disconnectAllConfirmTitle": {
    message: "Alle Agents und Apps trennen?",
    description: "Connected Agents disconnect-all confirmation dialog title",
  },
  "connectedAgents.disconnectAllConfirmBody": {
    message:
      "Alle Agents und Apps, die du autorisiert hast, verlieren sofort den Zugriff auf dein Konto, auch solche, die hier nicht aufgeführt sind. Außerdem wirst du auf allen Geräten von der bex CLI sowie der Desktop- und der mobilen App von bex abgemeldet. Deine API-Schlüssel und Browser-Sitzungen funktionieren weiterhin.",
    description: "Connected Agents disconnect-all confirmation dialog body",
  },
  "connectedAgents.disconnectAllSuccess": {
    message: "Alle Agents und Apps getrennt",
    description: "Connected Agents disconnect-all success toast",
  },
  "connectedAgents.disconnectAllError": {
    message: "Es konnte nicht alles getrennt werden. Versuche es noch einmal.",
    description: "Connected Agents disconnect-all failure toast",
  },
};

export default de;
