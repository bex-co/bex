const deAudit: Record<string, string> = {
  "audit.title": "Audit-Log",
  "audit.description":
    "Wer in diesem Workspace was getan hat, erlaubt oder abgelehnt — neueste zuerst. Nur für Workspace-Admins sichtbar.",
  "audit.columnTimestamp": "Zeitstempel",
  "audit.columnActor": "Akteur",
  "audit.columnSource": "Quelle",
  "audit.columnAction": "Aktion",
  "audit.columnStatus": "Status",
  "audit.columnResource": "Ressource",
  "audit.changeRename": "Name {from} → {to}",
  "audit.changeDomain": "Domain {domain}",
  "audit.changeEnvGroup": "Umgebungsgruppe {name}",
  "audit.changeEnvVars": "Variablen {keys}",
  "audit.changeSecretFiles": "Secret-Dateien {names}",
  "audit.changeGrantScopes": "Scopes {scopes}",
  "audit.changeInstance": "Instanz {instance}",
  "audit.statusAllowed": "Erlaubt",
  "audit.statusDenied": "Abgelehnt",
  "audit.actorUnknown": "Unbekannt",
  "audit.actorOutsider": "Kein Mitglied",
  "audit.oauthDelegation": "{client} · {scopes}",
  "audit.loadMore": "Mehr laden",
  "audit.emptyTitle": "Noch keine Audit-Ereignisse",
  "audit.emptyBody":
    "Schreibende Aktionen in diesem Workspace erscheinen hier.",
  "audit.errorTitle": "Das Audit-Log konnte nicht geladen werden",
  "audit.errorBody":
    "Beim Laden des Audit-Trails dieses Workspace ist etwas schiefgelaufen. Versuche es erneut.",
  "audit.unavailableTitle": "Audit-Log nicht konfiguriert",
  "audit.unavailableBody":
    "Für dieses bex-Deployment ist kein Audit-Log-Speicher konfiguriert.",
  "audit.planTitle": "Audit-Logs erfordern den Pro-Tarif",
  "audit.planBody":
    "Audit-Logs sind im Pro-Tarif und höher verfügbar. Dieser Workspace nutzt Hobby.",
  "audit.exportStart": "Startdatum (UTC)",
  "audit.exportEnd": "Enddatum (UTC)",
  "audit.exportCSV": "Als CSV exportieren",
  "audit.exportHint":
    "Exportiert Ereignisse von bis zu {days} Tagen: Zeitstempel, Akteur, Ereignis, Status und Metadaten.",
  "audit.exportRangeOrder":
    "Das Enddatum darf nicht vor dem Startdatum liegen.",
  "audit.exportRangeTooLong": "Ein Export kann höchstens {days} Tage umfassen.",
  "audit.exportTooLarge":
    "Dieser Zeitraum enthält zu viele Ereignisse für einen einzelnen Export. Wähle einen kürzeren Zeitraum.",
  "audit.exportFailed": "Der Export ist fehlgeschlagen. Versuche es erneut.",
  "audit.exportRangeMissing": "Wähle ein Start- und ein Enddatum.",
};

export default deAudit;
