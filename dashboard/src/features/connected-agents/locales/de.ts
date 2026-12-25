const de: Record<string, string> = {
  "connectedAgents.title": "Verbundene Agents",
  "connectedAgents.description":
    "OAuth-Clients, die du autorisiert hast, in deinem Namen zu handeln. Beim Widerrufen werden ihre Access-Tokens sofort ungültig. Autorisierungen vom 24. Dezember 2026 oder früher werden hier möglicherweise nicht aufgeführt; „Alle trennen“ beendet auch diese.",
  "connectedAgents.colClient": "Client",
  "connectedAgents.colScopes": "Scopes",
  "connectedAgents.colGranted": "Erteilt",
  "connectedAgents.emptyTitle": "Keine Agents aufgeführt",
  "connectedAgents.emptyBody":
    "Agents und Apps, die du autorisierst, erscheinen hier.",
  "connectedAgents.errorTitle":
    "Verbundene Agents konnten nicht geladen werden",
  "connectedAgents.errorBody":
    "Etwas ist schiefgelaufen. Versuche es gleich noch einmal.",
  "connectedAgents.revoke": "Widerrufen",
  "connectedAgents.revokeNamed": "Verbundenen Agent {name} widerrufen",
  "connectedAgents.revokeConfirmTitle": "Zugriff für „{name}“ widerrufen?",
  "connectedAgents.revokeConfirmBody":
    "Dadurch werden sofort alle Access-Tokens dieses Clients ungültig. Er muss erneut autorisiert werden, um wieder in deinem Namen zu handeln.",
  "connectedAgents.revokeCancel": "Abbrechen",
  "connectedAgents.revokeSuccess": "Zugriff für „{name}“ widerrufen",
  "connectedAgents.revokeError":
    "Zugriff für „{name}“ konnte nicht widerrufen werden",
  "connectedAgents.disconnectAll": "Alle trennen",
  "connectedAgents.disconnectAllConfirmTitle": "Alle Agents und Apps trennen?",
  "connectedAgents.disconnectAllConfirmBody":
    "Alle Agents und Apps, die du autorisiert hast, verlieren sofort den Zugriff auf dein Konto, auch solche, die hier nicht aufgeführt sind. Außerdem wirst du auf allen Geräten von der bex CLI sowie der Desktop- und der mobilen App von bex abgemeldet. Deine API-Schlüssel und Browser-Sitzungen funktionieren weiterhin.",
  "connectedAgents.disconnectAllSuccess": "Alle Agents und Apps getrennt",
  "connectedAgents.disconnectAllError":
    "Es konnte nicht alles getrennt werden. Versuche es noch einmal.",
};

export default de;
