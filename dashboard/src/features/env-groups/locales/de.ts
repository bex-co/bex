const deEnvGroups: Record<string, string> = {
  "envGroups.resourceType": "Umgebungsgruppe",
  "envGroups.pageTitle": "Umgebungsgruppen",
  "envGroups.pageDescription":
    "Teile Umgebungsvariablen und Secret-Dateien über mehrere Services hinweg.",
  "envGroups.newButton": "Neue Umgebungsgruppe",
  "envGroups.createVarsTitle": "Umgebungsvariablen",
  "envGroups.createVarsDescription":
    "Lege Klartextwerte fest oder generiere bei der Erstellung starke Secrets.",
  "envGroups.varKeyLabel": "Schlüssel",
  "envGroups.varKeyPlaceholder": "API_TOKEN",
  "envGroups.varValueLabel": "Wert",
  "envGroups.varValuePlaceholder": "Secret-Wert",
  "envGroups.generateValue": "Generieren",
  "envGroups.addInitialVar": "Umgebungsvariable hinzufügen",
  "envGroups.importEnv": "Aus .env importieren",
  "envGroups.createFilesTitle": "Secret-Dateien",
  "envGroups.createFilesDescription":
    "Dateien werden verschlüsselt und unter /etc/secrets eingebunden.",
  "envGroups.fileNameLabel": "Dateiname",
  "envGroups.fileNamePlaceholder": "credentials.json",
  "envGroups.fileContentLabel": "Inhalt",
  "envGroups.fileContentPlaceholder": "Dateiinhalt",
  "envGroups.addInitialFile": "Secret-Datei hinzufügen",
  "envGroups.servicesLoading": "Workspace-Services werden geladen…",
  "envGroups.invalidInitialContents":
    "Korrigiere die oben markierten Variablen und Dateien, bevor du die Gruppe erstellst.",
  "envGroups.nameLabel": "Gruppenname",
  "envGroups.namePlaceholder": "shared-production",
  "envGroups.invalidName": "Gib einen Gruppennamen ein.",
  "envGroups.cancel": "Abbrechen",
  "envGroups.createSubmit": "Umgebungsgruppe erstellen",
  "envGroups.emptyTitle": "Du hast keine Umgebungsgruppen.",
  "envGroups.emptyBody":
    "Erstelle eine Gruppe, um gemeinsame Konfiguration zu verwalten, bevor du sie mit einem Service verknüpfst.",
  "envGroups.serviceCount_one": "{count} verknüpfter Service",
  "envGroups.serviceCount_other": "{count} verknüpfte Services",
  "envGroups.metadataTitle": "Gruppen-Metadaten",
  "envGroups.ownerLabel": "Owner",
  "envGroups.environmentLabel": "Umgebung",
  "envGroups.workspaceLabel": "Workspace",
  "envGroups.workspaceScope": "Workspace (keine Umgebung)",
  "envGroups.environmentLookupLoading": "Umgebung wird geladen…",
  "envGroups.environmentLookupFailed": "Umgebung konnte nicht geladen werden",
  "envGroups.unknownEnvironment": "Unbekannte Umgebung ({id})",
  "envGroups.createdAtLabel": "Erstellt",
  "envGroups.updatedAtLabel": "Aktualisiert",
  "envGroups.availabilityLabel": "Status",
  "envGroups.availabilityBusy": "Speichern läuft – versuche es gleich erneut",
  "envGroups.availabilityRepairRequired":
    "Wiederherstellung nötig – {support}, falls dies bestehen bleibt",
  "envGroups.unavailableTitle": "Umgebungsgruppen nicht verfügbar",
  "envGroups.unavailableBody":
    "Der Secret-Speicher ist für dieses Deployment nicht konfiguriert.",
  "envGroups.forbiddenTitle": "Nicht autorisiert",
  "envGroups.forbiddenBody":
    "Du hast keine Berechtigung, Umgebungsgruppen anzuzeigen oder zu verwalten.",
  "envGroups.genericTitle": "Umgebungsgruppen konnten nicht geladen werden",
  "envGroups.genericBody":
    "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
  "envGroups.errorTitle": "Gruppeninhalte konnten nicht geladen werden",
  "envGroups.errorBody": "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
  "envGroups.backToList": "Zurück zu den Umgebungsgruppen",
  "envGroups.renameButton": "Umbenennen",
  "envGroups.manageButton": "Verwalten",
  "envGroups.moveButton": "Gruppe verschieben",
  "envGroups.moveTitle": "Umgebungsgruppe verschieben",
  "envGroups.moveDescription":
    "Wähle eine kompatible Umgebung oder gib diese Gruppe an den Workspace-Bereich zurück.",
  "envGroups.moveSubmit": "Gruppe verschieben",
  "envGroups.moveSuccess": "Umgebungsgruppe verschoben",
  "envGroups.moveSuccessEnvironment":
    "{name} in die Umgebung {environment} von {project} verschoben.",
  "envGroups.moveSuccessWorkspace": "{name} nach {workspace} verschoben.",
  "envGroups.moveError": "Die Gruppe konnte nicht verschoben werden",
  "envGroups.cloneButton": "Gruppe klonen",
  "envGroups.cloneEnvGroupButton": "Umgebungsgruppe klonen",
  "envGroups.cloneTitle": "Umgebungsgruppe klonen",
  "envGroups.cloneDescription":
    "Kopiere Variablen und Dateien in eine neue Gruppe. Service-Verknüpfungen werden nicht kopiert.",
  "envGroups.cloneSubmit": "Gruppe klonen",
  "envGroups.cloneSuccess": "{name} geklont",
  "envGroups.cloneSuccessEnvironment":
    "{name} als {cloneName} in die Umgebung {environment} von {project} geklont.",
  "envGroups.cloneSuccessWorkspace":
    "{name} als {cloneName} nach {workspace} geklont.",
  "envGroups.cloneError": "Die Gruppe konnte nicht geklont werden",
  "envGroups.environmentPlaceholder": "Umgebung auswählen",
  "envGroups.renameTitle": "Umgebungsgruppe umbenennen",
  "envGroups.renameDescription":
    "Beim Umbenennen bleiben die Variablen, Dateien und Service-Verknüpfungen der Gruppe erhalten.",
  "envGroups.renameSubmit": "Namen speichern",
  "envGroups.deleteButton": "Gruppe löschen",
  "envGroups.deleteTitle": "Umgebungsgruppe löschen",
  "envGroups.deleteDescription":
    "Diese Aktion kann nicht rückgängig gemacht werden. Möchtest du diese Umgebungsgruppe wirklich löschen?",
  "envGroups.deleteDescriptionLinked":
    "Diese Aktion kann nicht rückgängig gemacht werden. Wenn du diese Gruppe löschst, verlieren alle verknüpften Services den Zugriff darauf. Für verknüpfte Services mit aktivem Auto-Deploy wird außerdem ein Deploy gestartet. Möchtest du diese Umgebungsgruppe wirklich löschen?",
  "envGroups.deletePrompt": "Gib unten {phrase} ein, um zu bestätigen.",
  "envGroups.deleteConfirm": "Umgebungsgruppe löschen",
  "envGroups.varsTitle": "Umgebungsvariablen",
  "envGroups.varsDescription":
    "Werte werden verschlüsselt und auf jeden verknüpften Service angewendet.",
  "envGroups.varsEmptyTitle": "Keine Umgebungsvariablen",
  "envGroups.varsEmptyBody":
    "Füge jetzt eine Variable hinzu; die Gruppe muss vorher nicht verknüpft sein.",
  "envGroups.varDeleteConfirmBody":
    "Verknüpfte Services werden ohne diese Variable neu deployt. Ausgenommen ist ein Repository-basierter Service mit deaktiviertem Auto-Deploy: Er liefert weiter seinen aktuellen Release aus und übernimmt die Änderung bei seinem nächsten Deployment.",
  "envGroups.filesTitle": "Secret-Dateien",
  "envGroups.filesDescription":
    "Verschlüsselte Dateien werden in jeden verknüpften Service unter /etc/secrets eingebunden.",
  "envGroups.varsHiddenTitle": "Umgebungsvariablen sind ausgeblendet",
  "envGroups.filesHiddenTitle": "Secret-Dateien sind ausgeblendet",
  "envGroups.contentsHidden": "Variablen und Secret-Dateien sind ausgeblendet.",
  "envGroups.countHidden": "Ausgeblendet",
  "envGroups.filesEmptyTitle": "Keine Secret-Dateien",
  "envGroups.filesEmptyBody":
    "Füge jetzt eine Datei hinzu; die Gruppe muss vorher nicht verknüpft sein.",
  "envGroups.fileDeleteConfirmBody":
    "Verknüpfte Services werden ohne diese Datei neu deployt. Ausgenommen ist ein Repository-basierter Service mit deaktiviertem Auto-Deploy: Er liefert weiter seinen aktuellen Release aus und übernimmt die Änderung bei seinem nächsten Deployment.",
  "envGroups.servicesTitle": "Verknüpfte Services",
  "envGroups.servicesDescription":
    "Das Verknüpfen oder Trennen ändert die Konfiguration des Services: Ein Repository-basierter Service mit deaktiviertem Auto-Deploy übernimmt das bei seinem nächsten Deployment; jeder andere Service deployt es sofort.",
  "envGroups.selectService": "Service auswählen",
  "envGroups.linkButton": "Service verknüpfen",
  "envGroups.unlinkButton": "Trennen",
  "envGroups.unlinkServiceAria": "{name} trennen",
  "envGroups.noLinkedServices":
    "Diese Gruppe ist noch mit keinem Service verknüpft. Sie ist trotzdem vollständig bearbeitbar.",
  "envGroups.servicesLoadError":
    "Workspace-Services konnten nicht geladen werden. Bestehende Verknüpfungen bleiben unten verfügbar.",
  "envGroups.incompatibleLink":
    "Außerhalb der Umgebung dieser Gruppe verknüpft",
  "envGroups.searchPlaceholder": "Umgebungsgruppen durchsuchen",
  "envGroups.searchLabel": "Umgebungsgruppen nach Namen oder ID durchsuchen",
  "envGroups.resetSearch": "Suche zurücksetzen",
  "envGroups.noMatchesTitle": "Keine passenden Umgebungsgruppen",
  "envGroups.noMatchesBody":
    "Versuche einen anderen Namen oder eine andere ID oder setze die Suche zurück.",
  "envGroups.colName": "Name der Umgebungsgruppe",
  "envGroups.colEnvironment": "Umgebung",
  "envGroups.colEnvVars": "Umgebungsvariablen",
  "envGroups.colSecretFiles": "Secret-Dateien",
  "envGroups.colUpdated": "Aktualisiert",
  "envGroups.rolloutNote":
    "Verknüpfte Services werden neu deployt, um die Änderung anzuwenden. Ausgenommen ist ein Repository-basierter Service mit deaktiviertem Auto-Deploy, der sie bei seinem nächsten Deployment übernimmt.",
  "envGroups.linkChangeNote":
    "Die Konfiguration des Services hat sich geändert. Ein Repository-basierter Service mit deaktiviertem Auto-Deploy übernimmt sie bei seinem nächsten Deployment; jeder andere Service deployt sie sofort.",
  "envGroups.unlinkChangeNote":
    "Die Konfiguration des Services hat sich geändert. Ein Repository-basierter Service mit deaktiviertem Auto-Deploy übernimmt sie bei seinem nächsten Deployment; jeder andere Service deployt sie sofort.",
  "envGroups.createSuccess": "{name} erstellt",
  "envGroups.createError": "{name} konnte nicht erstellt werden",
  "envGroups.renameSuccess": "Umbenannt in {name}",
  "envGroups.renameError": "Die Gruppe konnte nicht umbenannt werden",
  "envGroups.deleteSuccess": "{name} gelöscht.",
  "envGroups.deleteError": "Die Gruppe konnte nicht gelöscht werden",
  "envGroups.linkSuccess": "Service verknüpft",
  "envGroups.linkError": "Der Service konnte nicht verknüpft werden",
  "envGroups.unlinkSuccess": "Service getrennt",
  "envGroups.unlinkError": "Der Service konnte nicht getrennt werden",
  "envGroups.linkedToService": "{name} ist jetzt mit diesem Service verknüpft.",
  "envGroups.linkedToWebService":
    "{name} ist jetzt mit diesem Web Service verknüpft.",
  "envGroups.linkedToPrivateService":
    "{name} ist jetzt mit diesem Private Service verknüpft.",
  "envGroups.linkedToBackgroundWorker":
    "{name} ist jetzt mit diesem Background Worker verknüpft.",
  "envGroups.linkedToCronJob":
    "{name} ist jetzt mit diesem Cron Job verknüpft.",
  "envGroups.linkedToStaticSite":
    "{name} ist jetzt mit dieser Static Site verknüpft.",
  "envGroups.linkedToBuildSource":
    "{name} ist jetzt mit dieser Build-Quelle verknüpft.",
  "envGroups.unlinkedFromService":
    "Die Verknüpfung von {name} mit diesem Service ist aufgehoben.",
  "envGroups.unlinkedFromWebService":
    "Die Verknüpfung von {name} mit diesem Web Service ist aufgehoben.",
  "envGroups.unlinkedFromPrivateService":
    "Die Verknüpfung von {name} mit diesem Private Service ist aufgehoben.",
  "envGroups.unlinkedFromBackgroundWorker":
    "Die Verknüpfung von {name} mit diesem Background Worker ist aufgehoben.",
  "envGroups.unlinkedFromCronJob":
    "Die Verknüpfung von {name} mit diesem Cron Job ist aufgehoben.",
  "envGroups.unlinkedFromStaticSite":
    "Die Verknüpfung von {name} mit dieser Static Site ist aufgehoben.",
  "envGroups.unlinkedFromBuildSource":
    "Die Verknüpfung von {name} mit dieser Build-Quelle ist aufgehoben.",
  "envGroups.triggeringDeploy": "Ein Deploy wird gestartet.",
  "envGroups.triggeringBuild": "Ein Build wird gestartet.",
  "envGroups.triggeringLinkedDeploys":
    "Für jede verknüpfte Ressource wird ein Deploy gestartet.",
  "envGroups.linkRefused":
    "{name} konnte nicht mit {service} verknüpft werden. Lade die Seite neu und versuch es noch einmal.",
  "envGroups.unlinkRefused":
    "Die Verknüpfung von {name} mit {service} konnte nicht aufgehoben werden. Lade die Seite neu und versuch es noch einmal.",
  "envGroups.deployNotTriggered":
    "Ein Deploy konnte nicht gestartet werden. {reason}",
  "envGroups.buildNotTriggered":
    "Ein Build konnte nicht gestartet werden. {reason}",
  "envGroups.linkedDeploysNotTriggered":
    "Ein oder mehrere Deploys konnten nicht gestartet werden. {reason}",
  "envGroups.varSaveSuccess": "{key} gespeichert",
  "envGroups.varsSaveSuccess": "Umgebungsvariablen gespeichert",
  "envGroups.varsSaveError":
    "Umgebungsvariablen konnten nicht gespeichert werden",
  "envGroups.varSaveError": "{key} konnte nicht gespeichert werden",
  "envGroups.varDeleteSuccess": "{key} entfernt",
  "envGroups.varDeleteError": "{key} konnte nicht entfernt werden",
};

export default deEnvGroups;
