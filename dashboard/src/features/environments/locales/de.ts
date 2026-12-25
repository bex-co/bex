const deEnvironments: Record<string, string> = {
  "environments.heading": "Umgebungen",
  "environments.selectorLabel": "Ausgewählte Umgebung",
  "environments.newButton": "Neue Umgebung",
  "environments.emptyBody":
    "Noch keine Umgebungen. Erstelle eine (z. B. staging oder production), um die Ressourcen dieses Projekts zu gruppieren.",
  "environments.errorBody":
    "Beim Laden der Umgebungen ist etwas schiefgelaufen. Versuche es gleich noch einmal.",
  "environments.refreshErrorBody":
    "Die Umgebungen konnten nicht aktualisiert werden. Die zuletzt geladenen Daten werden angezeigt.",
  "environments.resourceCount_one": "{count} Ressource",
  "environments.resourceCount_other": "{count} Ressourcen",
  "environments.moreActions": "Weitere Aktionen",
  "environments.cardEmpty": "Noch keine Ressourcen in dieser Umgebung.",
  "environments.createTitle": "Neue Umgebung",
  "environments.createDescription":
    "Gruppiere eine Auswahl der Ressourcen dieses Projekts unter einem Namen, z. B. staging oder production.",
  "environments.fieldName": "Name",
  "environments.fieldNamePlaceholder": "staging",
  "environments.cancel": "Abbrechen",
  "environments.createSubmit": "Umgebung erstellen",
  "environments.createSuccess": "Umgebung „{name}“ erstellt.",
  "environments.createRefreshFailed":
    "Umgebung „{name}“ erstellt, aber die Liste konnte nicht aktualisiert werden. Versuche es erneut oder lade die Seite neu, um sie zu sehen.",
  "environments.createError": "Umgebung „{name}“ konnte nicht erstellt werden.",
  "environments.deleteSuccess": "Umgebung {name} erfolgreich gelöscht.",
  "environments.deleteRefreshFailed":
    "Umgebung „{name}“ gelöscht, aber die Liste konnte nicht aktualisiert werden. Versuche es erneut oder lade die Seite neu, um sie zu aktualisieren.",
  "environments.moveServicesTitle": "Services verschieben",
  "environments.moveServicesDescription":
    "Die folgenden Services in meine Umgebung {environment} verschieben.",
  "environments.moveServicesLabel": "Services",
  "environments.moveServicesSearch": "Zu verschiebende Services suchen…",
  "environments.moveServicesUngroupedHeading": "Nicht gruppierte Services",
  "environments.moveServicesFrom": "Aus {project} / {environment}",
  "environments.moveServicesUngrouped": "Nicht gruppiert",
  "environments.moveServicesNone": "Keine Services verfügbar",
  "environments.moveServicesNoMatch": "Keine Services für „{query}“ gefunden",
  "environments.moveServicesRemove": "{name} entfernen",
  "environments.moveServicesUnavailable":
    "Einige Ressourcen konnten nicht geladen werden und lassen sich daher gerade nicht verschieben.",
  "environments.moveServicesSubmit": "Service verschieben",
  "environments.moveServicesSubmitCount_one": "{count} Service verschieben",
  "environments.moveServicesSubmitCount_other": "{count} Services verschieben",
  "environments.moveErrorTitle": "Ein Fehler ist aufgetreten.",
  "environments.moveError": "Fehler: {message}",
  "environments.moveRefused": "{name}: {reason}",
  "environments.moveFailed_one":
    "Der Service konnte nicht verschoben werden. Bitte versuche es gleich noch einmal. Entschuldigung!",
  "environments.moveFailed_other":
    "Die Services konnten nicht verschoben werden. Bitte versuche es gleich noch einmal. Entschuldigung!",
  "environments.moveNeedsAdmin":
    "Nur ein Admin kann sie aus {environment} verschieben.",
  "environments.moveRefreshFailed":
    "Wo die Services jetzt sind, konnte nicht aktualisiert werden. Versuche es erneut oder lade die Seite neu, bevor du sie noch einmal verschiebst.",
  "environments.movedServiceInto":
    "{name} wurde in die Umgebung {environment} von {project} verschoben.",
  "environments.movedServicesInto_one":
    "{count} Service wurde in die Umgebung {environment} von {project} verschoben.",
  "environments.movedServicesInto_other":
    "{count} Services wurden in die Umgebung {environment} von {project} verschoben.",
  "environments.movedServiceOut": "{name} wurde aus {project} entfernt.",
  "environments.movedServicesOut_one":
    "{count} Service wurde aus {project} entfernt.",
  "environments.movedServicesOut_other":
    "{count} Services wurden aus {project} entfernt.",
  "environments.settingsAction": "Alle Einstellungen",
  "environments.protectedBadge": "Geschützt",
  "environments.ipAllowListLabel": "Einschränkungen für eingehende IPs",
  "environments.ipAllowListHint":
    "Nur die aufgeführten CIDR-Bereiche können die öffentlichen Services, Static Sites und Datastores dieser Umgebung erreichen. Eine Quelle muss außerdem die eigenen IP-Regeln jeder Ressource erfüllen.",
  "environments.ipAllowListOpen":
    "Keine Regeln – öffentliche Mitglieder dieser Umgebung lehnen jeden Traffic ab. Füge 0.0.0.0/0 und ::/0 hinzu, um alles zu erlauben.",
  "environments.ipAllowListRemove": "{cidr} entfernen",
  "environments.ipAllowListRuleCIDR": "CIDR-Block für Regel {number}",
  "environments.ipAllowListRuleDescription": "Beschreibung für Regel {number}",
  "environments.ipAllowListNewCIDR": "Neuer CIDR-Block",
  "environments.ipAllowListNewDescription": "Beschreibung der neuen Regel",
  "environments.ipAllowListDescriptionPlaceholder": "Beschreibung (optional)",
  "environments.ipAllowListScalePlanOnly":
    "Eingehende IP-Regeln für Umgebungen erfordern den Scale-Tarif oder höher. Bereits gesetzte Regeln bleiben wirksam und können zurückgesetzt werden.",
  "environments.ipAllowListResetAllowAll": "Auf „Alle erlauben“ zurücksetzen",
  "environments.ipAllowListInvalid":
    "Gib eindeutige, gültige IPv4- oder IPv6-CIDR-Blöcke ein.",
  "environments.ipAllowListAdd": "Quelle hinzufügen",
  "environments.resourceCountLoading": "Wird gezählt…",
  "environments.resourceCountUnknown": "Anzahl nicht verfügbar",
  "environments.resourcesUnavailable":
    "Einige Ressourcen konnten nicht geladen werden, daher ist diese Umgebung möglicherweise unvollständig oder veraltet.",
  "environments.resourcesLoading": "Ressourcen werden geladen…",
  "environments.assignmentTitle": "Projekt",
  "environments.assignmentProject": "Projekt",
  "environments.assignmentProjectNone": "Kein Projekt",
  "environments.assignmentEnvironment": "Umgebung",
  "environments.assignmentEnvironmentNone": "Keine Umgebung",
  "environments.assignmentSelectedLoading": "Wird geladen…",
  "environments.assignmentSelectedUnavailable":
    "Ausgewählt (Name nicht verfügbar)",
  "environments.assignmentReadError":
    "Projekte oder Umgebungen konnten nicht geladen werden. Versuche es erneut; deine Auswahl bleibt erhalten.",
  "environments.assignmentHint":
    "Beim Erstellen einer Ressource filtert die Auswahl eines Projekts dessen Umgebungen. Wähle eine Umgebung, um die Ressource zu diesem Projekt hinzuzufügen. Bleibt „Keine Umgebung“ ausgewählt, wird die Ressource außerhalb jedes Projekts erstellt. Hat das Projekt noch keine Umgebung, erstelle zuerst eine auf der Seite des Projekts.",
  "environments.protectedPlacementAdminOnly":
    "Nur ein Admin kann Ressourcen in einer geschützten Umgebung erstellen oder sie in oder aus ihr verschieben.",
  "environments.moveLinkedEnvGroups":
    "Ein Service mit verknüpften Umgebungsgruppen kann nicht verschoben werden. Erstelle stattdessen einen neuen Service.",
  "environments.envGroupMoveLinkedServices":
    "Die Umgebungsgruppe kann nicht verschoben werden, da sie verknüpfte Services in dieser Umgebung hat. Klone die Umgebungsgruppe stattdessen in die Umgebung.",
  "environments.protectedOptionAdminOnly": "{environment} (nur Admins)",
  "environments.assignmentDescription":
    "Fügen Sie es nach dem Erstellen einem Projekt und einer Umgebung hinzu.",
  "environments.assignmentNoEnvironments":
    "Dieses Projekt hat noch keine Umgebung. Legen Sie zuerst auf der Projektseite eine an.",
  "environments.assignmentPickEnvironment":
    "Wählen Sie eine Umgebung, um die Ressource diesem Projekt hinzuzufügen. Mit „Keine Umgebung“ wird sie außerhalb jedes Projekts erstellt.",
  "environments.assignmentEnvironmentPickProject": "Zuerst ein Projekt wählen",
  "environments.protectedDescription": "Geschützte Umgebung",
  "environments.emptyTitle": "{name} ist leer",
  "environments.emptyBodyCreate":
    "Starte deine Umgebung, indem du einen neuen Service erstellst.",
  "environments.emptyBodyCreateOrMove":
    "Starte deine Umgebung, indem du einen neuen Service erstellst oder einen vorhandenen verschiebst.",
  "environments.createNewService": "Neuen Service erstellen",
  "environments.moveExistingServices": "Vorhandene Services verschieben",
  "environments.noEnvGroups": "Diese Umgebung hat keine Umgebungsgruppen.",
  "environments.settingsPageTitle": "Umgebungseinstellungen",
  "environments.settingsNavigation": "Bereiche der Umgebungseinstellungen",
  "environments.settingsEdit": "Bearbeiten",
  "environments.settingsCardSave": "Speichern",
  "environments.settingsUpdateError":
    "Beim Aktualisieren der Umgebung ist ein Fehler aufgetreten. Bitte versuche es erneut.",
  "environments.nameCardTitle": "Name",
  "environments.nameCardDescription": "Ein eindeutiger Name für deine Umgebung",
  "environments.nameFieldLabel": "Name der Umgebung",
  "environments.nameRequired": "Name der Umgebung ist erforderlich",
  "environments.nameInUse":
    "Der Name wird bereits von einer anderen Umgebung in diesem Projekt verwendet",
  "environments.permissionsCardTitle": "Berechtigungen",
  "environments.permissionsDefaultBody":
    "Standardmäßig können alle Teammitglieder Ressourcen löschen und pausieren, Services verschieben und das Netzwerk von Datenbanken verwalten.",
  "environments.permissionsProtectedBody":
    "Ist die Umgebung als {protectedEnvironment} markiert, können nur Admins Ressourcen löschen und pausieren, Services verschieben und das Netzwerk von Datenbanken verwalten.",
  "environments.permissionsProtectedLink": "geschützte Umgebung",
  "environments.permissionsLegend": "Berechtigungen der Umgebung",
  "environments.permissionsDefault": "Standard",
  "environments.permissionsDefaultHint": "Für Staging und Entwicklung",
  "environments.permissionsProtected": "Geschützt",
  "environments.permissionsProtectedHint": "Ideal für die Produktion",
  "environments.removeRestrictionsTitle": "Einschränkungen aufheben",
  "environments.removeProtectionBody":
    "Wenn du die Einschränkungen für die Umgebung {name} aufhebst, können alle Teammitglieder destruktive Aktionen ausführen. Möchtest du das wirklich tun?",
  "environments.removeRestrictionsConfirm": "Ja, Einschränkungen aufheben",
  "environments.connectionsNavLabel": "Verbindungen",
  "environments.connectionsCardTitle": "Umgebungsübergreifende Verbindungen",
  "environments.connectionsBody":
    "Verhindere, dass privater Netzwerkverkehr die Grenze der Umgebung überschreitet, und erlaube weiterhin Datenverkehr zwischen Services in dieser Umgebung.",
  "environments.connectionsBodyOutside":
    "Services in dieser Umgebung können nicht mit bex-Services außerhalb der Umgebung kommunizieren.",
  "environments.connectionsLegend": "Umgebungsübergreifende Verbindungen",
  "environments.connectionsAllowed": "Erlaubt",
  "environments.connectionsAllowedHint": "Standard für neue Umgebungen",
  "environments.connectionsBlocked": "Blockiert",
  "environments.connectionsBlockedHint": "Empfohlen für Produktionsumgebungen",
  "environments.connectionsPaywall":
    "Blockiere umgebungsübergreifende Verbindungen mit einem Upgrade auf den {plan}-Tarif.",
  "environments.permissionsPaywall":
    "Geschützte Umgebungen und Zusammenarbeit im Team sind im {plan}-Tarif verfügbar.",
  "environments.upgrade": "Upgraden",
  "environments.isolateTitle": "Verbindungen einschränken",
  "environments.isolateDescription":
    "Bestätige, dass du die Verbindungen für {environment} isolieren möchtest",
  "environments.isolateRestrictBody":
    "Blockiere privaten Netzwerkverkehr von und zu deinen bex-Services außerhalb dieser Umgebung. Das kann Services stören, die auf umgebungsübergreifenden Datenverkehr angewiesen sind.",
  "environments.isolateRestrictRestart":
    "Bestehende offene Netzwerkverbindungen sind nicht betroffen. Starte die Services in dieser Umgebung neu, damit alle bestehenden Verbindungen sicher geschlossen werden.",
  "environments.isolateRemoveBody":
    "Privater Netzwerkverkehr von und zu deinen bex-Services außerhalb dieser Umgebung wird nicht mehr blockiert.",
  "environments.isolateQuestion": "Möchtest du das wirklich tun?",
  "environments.isolationBlockedToast":
    "Umgebungsübergreifende Verbindungen für {name} blockiert.",
  "environments.isolationAllowedToast":
    "Umgebungsübergreifende Verbindungen für {name} erlaubt.",
  "environments.menuBlockConnections":
    "Umgebungsübergreifende Verbindungen blockieren",
  "environments.menuBlockConnectionsHint":
    "Verhindere, dass privater Netzwerkverkehr die Grenze der Umgebung überschreitet.",
  "environments.menuUpgradeToUnlock":
    "{upgrade}, um diese Funktion freizuschalten",
  "environments.envGroupsCardTitle": "Umgebungsgruppen",
  "environments.envGroupsNew": "Neue Umgebungsgruppe",
  "environments.envGroupsSearch": "Umgebungsgruppen durchsuchen",
  "environments.envGroupsNone": "Keine Umgebungsgruppen gefunden",
  "environments.networkingCardTitle": "Netzwerk",
  "environments.ipAllowListMoveUp": "{cidr} nach oben verschieben",
  "environments.ipAllowListMoveDown": "{cidr} nach unten verschieben",
  "environments.ipAllowListAllowsAll": "Offen für alle Quell-IPs",
  "environments.ipAllowListSaved":
    "Eingehende IP-Regeln für {name} gespeichert.",
  "environments.deleteCardTitle": "Umgebung löschen",
  "environments.deleteCardDescription":
    "Diese Umgebung wird einschließlich ihrer Services endgültig gelöscht. Diese Aktion kann nicht rückgängig gemacht werden.",
  "environments.deleteLastEnvironment":
    "Diese Umgebung kann nicht gelöscht werden, da Projekte mindestens eine Umgebung benötigen. Erwäge stattdessen, das {project} zu löschen.",
  "environments.deleteLastEnvironmentProject": "Projekt",
  "environments.deleteButton": "Umgebung löschen",
  "environments.deleteDialogBody":
    "Diese Umgebung wird zusammen mit allen ihren Services endgültig gelöscht. Wenn du Services behalten möchtest, verschiebe sie zuerst aus der Umgebung.",
  "environments.deleteDialogEnvGroupsKept":
    "Ihre Umgebungsgruppen bleiben erhalten, werden aber nicht zugewiesen: Sie gehören nicht mehr zu dieser Umgebung oder diesem Projekt und bleiben unter Umgebungsgruppen.",
  "environments.deleteFailed":
    "Die Umgebung konnte nicht gelöscht werden. Bitte versuche es gleich noch einmal. Entschuldigung!",
  "environments.deleteLastEnvironmentRefused":
    "Die letzte Umgebung eines Projekts kann nicht gelöscht werden. Du kannst aber das gesamte Projekt löschen.",
  "environments.deleteDefaultSandboxGroupRefused":
    "Diese Umgebung enthält die Standard-Sandbox-Gruppe. Lege zuerst eine andere Gruppe als Standard fest.",
  "environments.deleteCardDenied": "Löschen der Umgebung",
  "environments.protectedDeleteAdminOnly":
    "Nur ein Admin kann eine geschützte Umgebung löschen oder eine mit Netzwerkisolation oder eingehenden IP-Regeln.",
  "environments.newMenuTrigger": "Neu",
  "environments.newMenuCreateNew": "Neu erstellen",
  "environments.newMenuEnvGroup": "Umgebungsgruppe",
  "environments.serviceLimitTitle": "Mehr Services mit einem Pro-Plan",
  "environments.serviceLimitBody":
    "Mach ein Upgrade für unbegrenzte Services und alle Funktionen des Pro-Plans.",
  "environments.noEnvGroupsBody":
    "Umgebungsgruppen sind Sammlungen von Umgebungsvariablen und Secret-Dateien, die du mit mehreren Services in {name} teilen kannst.",
  "environments.chooserTitle": "{type} erstellen",
  "environments.chooserTypeService": "Service",
  "environments.chooserDescription":
    "Wähle den Typ des Service, den du erstellen möchtest",
  "environments.chooserPageTitle": "Neuen Service hinzufügen",
  "environments.chooserCard.static_site.title": "Static Sites",
  "environments.chooserCard.static_site.description":
    "Statische Inhalte, ausgeliefert über ein globales CDN. Ideal für Frontends, Blogs und Content-Seiten.",
  "environments.chooserCard.web_service.title": "Web Services",
  "environments.chooserCard.web_service.description":
    "Dynamische Web-App. Ideal für Full-Stack-Apps, API-Server und mobile Backends.",
  "environments.chooserCard.private_service.title": "Private Services",
  "environments.chooserCard.private_service.description":
    "Web-App in einem privaten Netzwerk, nur von deinen anderen bex-Services aus erreichbar.",
  "environments.chooserCard.background_worker.title": "Background Workers",
  "environments.chooserCard.background_worker.description":
    "Langlebige Services, die asynchrone Aufgaben verarbeiten, meist aus einer Job-Warteschlange.",
  "environments.chooserCard.background_worker.link": "Neuer Worker",
  "environments.chooserCard.background_worker.type": "Worker",
  "environments.chooserCard.cron_job.title": "Cron Jobs",
  "environments.chooserCard.cron_job.description":
    "Kurzlebige Aufgaben, die nach einem regelmäßigen Zeitplan laufen.",
  "environments.chooserCard.postgres.title": "Postgres",
  "environments.chooserCard.postgres.description":
    "Relationaler Datenspeicher. Unterstützt Point-in-Time-Recovery, Read-Replicas und Hochverfügbarkeit.",
  "environments.chooserCard.keyvalue.title": "Key Value",
  "environments.chooserCard.keyvalue.description":
    "Verwalteter Redis®-kompatibler Speicher. Ideal als gemeinsamer Cache, Message Broker oder Job-Warteschlange.",
  "environments.chooserCard.keyvalue.link": "Neue Key-Value-Instanz",
  "environments.chooserCard.keyvalue.type": "Key-Value-Instanz",
  "environments.chooserCard.sandbox-group.title": "Sandbox-Gruppe",
  "environments.chooserCard.sandbox-group.description":
    "Isolierte, kurzlebige Rechenumgebungen zum Ausführen von nicht vertrauenswürdigem Code.",
  "environments.movedServiceUngrouped":
    "{name} wurde aus der Gruppierung entfernt.",
  "environments.movedServicesUngrouped_one":
    "{count} Service wurde aus der Gruppierung entfernt.",
  "environments.movedServicesUngrouped_other":
    "{count} Services wurden aus der Gruppierung entfernt.",
  "environments.movedServiceIntoNewProject":
    "{name} wurde in das neue Projekt {project} verschoben.",
  "environments.movedServicesIntoNewProject_one":
    "{count} Service wurde in das neue Projekt {project} verschoben.",
  "environments.movedServicesIntoNewProject_other":
    "{count} Services wurden in das neue Projekt {project} verschoben.",
  "environments.movedServiceIntoNewEnvironment":
    "{name} wurde in die neue Umgebung {environment} verschoben.",
  "environments.movedServicesIntoNewEnvironment_one":
    "{count} Service wurde in die neue Umgebung {environment} verschoben.",
  "environments.movedServicesIntoNewEnvironment_other":
    "{count} Services wurden in die neue Umgebung {environment} verschoben.",
};

export default deEnvironments;
