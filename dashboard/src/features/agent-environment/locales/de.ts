const deAgentEnvironment: Record<string, string> = {
  "agentEnvironment.title": "Agents",
  "agentEnvironment.description":
    "Wie Agent-Sitzungen in diesem Workspace auf das Netzwerk zugreifen und welches Modell sie verwenden. Gilt für jede neue Sitzung.",
  "agentEnvironment.loadFailed":
    "Die Agent-Einstellungen konnten nicht geladen werden.",
  "agentEnvironment.retry": "Erneut versuchen",
  "agentEnvironment.readOnlyNote":
    "Nur Workspace-Admins können Agent-Einstellungen ändern.",
  "agentEnvironment.networkTitle": "Netzwerkzugriff",
  "agentEnvironment.networkDescription":
    "GitHub und der Modellanbieter sind immer erreichbar. Wähle, was die Sandbox des Agents sonst noch erreichen kann.",
  "agentEnvironment.tierRegistriesTitle": "Paket-Registries (empfohlen)",
  "agentEnvironment.tierRegistriesDescription":
    "Der Agent kann Abhängigkeiten von npm, PyPI, Go, Maven, crates, RubyGems, Docker Hub, Quay, GitHub Container Registry und Alpine installieren und so deinen Code bauen und testen.",
  "agentEnvironment.tierCustomTitle": "Benutzerdefiniert",
  "agentEnvironment.tierCustomDescription":
    "Paket-Registries plus die Hostnamen, die du unten auflistest.",
  "agentEnvironment.tierFullTitle": "Volles Internet",
  "agentEnvironment.tierFullDescription":
    "Jede öffentliche Website über HTTP(S) durch den bex-Egress-Proxy. Direkte Aufrufe von Modellanbieter-APIs bleiben blockiert (das eigene Modell des Agents funktioniert weiterhin), und SSH sowie andere Nicht-HTTP-Protokolle sind nicht verfügbar.",
  "agentEnvironment.registryHostsSummary_one":
    "Enthaltene Paket-Registries ({count} Host)",
  "agentEnvironment.registryHostsSummary_other":
    "Enthaltene Paket-Registries ({count} Hosts)",
  "agentEnvironment.hostsLabel": "Zusätzliche Hostnamen",
  "agentEnvironment.hostsHelp":
    "Ein Hostname pro Zeile, bis zu {max}. Nur exakte Namen: kein Schema, kein Port, kein Pfad und kein Platzhalter.",
  "agentEnvironment.hostsError.too_many_entries":
    "Führe höchstens {max} Hostnamen auf.",
  "agentEnvironment.hostsError.empty": "Hostnamen dürfen nicht leer sein.",
  "agentEnvironment.hostsError.whitespace":
    "„{entry}“ hat umgebende Leerzeichen.",
  "agentEnvironment.hostsError.not_a_hostname":
    "„{entry}“ ist kein exakter Hostname. Verwende einen Namen wie api.example.com, ohne Schema, Port, Pfad oder Platzhalter.",
  "agentEnvironment.hostsError.ip_literal":
    "„{entry}“ ist eine IP-Adresse. Verwende stattdessen einen Hostnamen.",
  "agentEnvironment.hostsError.private_name":
    "„{entry}“ ist ein privater oder clusterlokaler Name und kann nicht erlaubt werden.",
  "agentEnvironment.hostsError.already_baseline":
    "„{entry}“ ist bereits erreichbar (oder nur über den Modell-Proxy erreichbar). Entferne es aus der Liste.",
  "agentEnvironment.hostsError.duplicate": "„{entry}“ ist mehrfach aufgeführt.",
  "agentEnvironment.hostsError.invalid": "Die Hostnamen-Liste ist ungültig.",
  "agentEnvironment.modelLabel": "Standardmodell",
  "agentEnvironment.modelPlaceholder": "Standard des Anbieters",
  "agentEnvironment.modelHelp":
    "Modell-ID, die neue Sitzungen verwenden, z. B. claude-sonnet-4-5. Leer lassen für den Standard des Anbieters.",
  "agentEnvironment.modelPlatformDefault": "Plattform-Standard ({model})",
  "agentEnvironment.modelCatalogHelp":
    "Neue Sitzungen und Automationen ohne eigenes Modell nutzen dieses. Mitglieder können für eine Sitzung weiterhin ein anderes Modell des Plattformkatalogs wählen.",
  "agentEnvironment.modelInvalid":
    "Verwende eine Modell-ID ohne Leerzeichen (höchstens 255 Zeichen).",
  "agentEnvironment.modelNotOfferedError":
    "Das Plattformmodell bietet {model} nicht an. Wähle eines aus der Liste.",
  "agentEnvironment.templateLabel": "Standard-Sandbox",
  "agentEnvironment.templateHelp":
    "Neue Sitzungen und Automationen ohne eigene Sandbox laufen auf dieser. Sie gilt für danach gestartete Sitzungen; Mitglieder können für eine Sitzung weiterhin eine andere wählen.",
  "agentEnvironment.templateInvalidError":
    "{template} ist keine Sandbox-Vorlage. Wähle eine von: {templates}.",
  "agentEnvironment.tierInvalid":
    "Diese Option für den Netzwerkzugriff wird nicht unterstützt.",
  "agentEnvironment.forbidden":
    "Nur Workspace-Admins können Agent-Einstellungen ändern.",
  "agentEnvironment.saveFailed":
    "Die Agent-Einstellungen konnten nicht gespeichert werden. Versuche es erneut.",
  "agentEnvironment.saveFailedReason":
    "Die Agent-Einstellungen konnten nicht gespeichert werden: {reason}",
  "agentEnvironment.save": "Speichern",
  "agentEnvironment.saved": "Agent-Einstellungen gespeichert",
  "agentEnvironment.modelKeyTitle": "Modellanbieter",
  "agentEnvironment.modelKeyDescription":
    "Agent-Sitzungen verwenden das von bex bereitgestellte Modell, solange der Workspace keinen eigenen Anbieter-Schlüssel hinzufügt. Mit deinem eigenen Schlüssel rufen Sitzungen deinen Anbieter direkt auf, und bex berechnet nur die Sandbox-Rechenleistung.",
  "agentEnvironment.modelSourceLabel": "Modellquelle:",
  "agentEnvironment.modelSourcePlatform":
    "Von bex bereitgestellt (abgerechnet zu den Kosten des Modellanbieters + 30 %)",
  "agentEnvironment.modelSourceByo":
    "Dein eigener Schlüssel (keine Token-Kosten von bex)",
  "agentEnvironment.modelSourceNone":
    "Keine: Füge einen Anbieter-Schlüssel hinzu, um Agent-Sitzungen zu starten",
  "agentEnvironment.modelKeyLabel": "API-Schlüssel des Anbieters",
  "agentEnvironment.modelKeyReplaceLabel":
    "API-Schlüssel des Anbieters ersetzen",
  "agentEnvironment.modelKeyPlaceholder": "sk-ant-…",
  "agentEnvironment.modelKeyPlaceholderSet":
    "Ein Schlüssel ist gespeichert; gib einen neuen ein, um ihn zu ersetzen",
  "agentEnvironment.modelKeyHelp":
    "Nur schreibbar: Der Schlüssel wird sicher gespeichert und nie wieder angezeigt.",
  "agentEnvironment.modelKeySave": "Schlüssel speichern",
  "agentEnvironment.modelKeyClear": "Schlüssel entfernen",
  "agentEnvironment.modelKeyClearTitle":
    "Schlüssel des Modellanbieters entfernen?",
  "agentEnvironment.modelKeyClearBody":
    "Agent-Sitzungen verwenden diesen Schlüssel ab ihrer nächsten Modellanfrage nicht mehr. Der Schlüssel kann nicht erneut angezeigt werden, du müsstest ihn also einfügen, um ihn wiederherzustellen.",
  "agentEnvironment.modelKeyClearConfirm": "Schlüssel entfernen",
  "agentEnvironment.modelKeySaved": "Modellschlüssel gespeichert",
  "agentEnvironment.modelKeyCleared": "Modellschlüssel entfernt",
  "agentEnvironment.modelKeyInvalid":
    "Gib den Schlüssel ohne Leerzeichen ein (höchstens 4.096 Zeichen).",
  "agentEnvironment.modelKeySaveFailed":
    "Der Modellschlüssel konnte nicht gespeichert werden. Versuche es erneut.",
  "agentEnvironment.spendTitle": "Ausgaben für Agent-Modelle",
  "agentEnvironment.spendPricing":
    "Abgerechnet zu den Kosten des Modellanbieters + 30 %. Das Limit stoppt neue Modellanfragen für den Rest des Monats.",
  "agentEnvironment.spendSummary": "{used} von {cap} in diesem Monat",
  "agentEnvironment.spendSummaryCeiling":
    "{used} von {cap} über das Abrechnungsguthaben hinaus, {total} in diesem Monat",
  "agentEnvironment.spendMeterValue": "{used} von {cap}",
  "agentEnvironment.spendUnavailable":
    "Die Ausgaben sind gerade nicht verfügbar.",
  "agentEnvironment.spendTierNextCharge":
    "Vertrauensstufe {tier}: Abrechnungsguthaben bezahlen die Ausgaben für Agent-Modelle zuerst; deine Karte wird belastet, sobald die verbleibenden Ausgaben {amount} erreichen.",
  "agentEnvironment.spendTierNextChargeCredit":
    "Vertrauensstufe {tier}: Abrechnungsguthaben decken die ersten {credit} der Ausgaben für Agent-Modelle in diesem Abrechnungszeitraum; deine Karte wird belastet, sobald die darüber hinausgehenden Ausgaben {amount} erreichen.",
  "agentEnvironment.spendTierMonthEnd":
    "Vertrauensstufe {tier}: Die Ausgaben für Agent-Modelle werden zum Monatsende abgerechnet.",
  "agentEnvironment.spendTierNoCharge":
    "Vertrauensstufe {tier}: Für Ausgaben für Agent-Modelle erfolgt keine untermonatliche Kartenbelastung.",
  "agentEnvironment.spendTierNew":
    "Neue Workspaces werden belastet, sobald die Ausgaben für Agent-Modelle über etwaiges Abrechnungsguthaben hinaus {amount} erreichen: Die Karte wird sofort belastet, Sitzungen laufen nach erfolgreicher Zahlung weiter, und das Limit steigt auf die Obergrenze deines Tarifs.",
  "agentEnvironment.spendTierLocked":
    "Eine fehlgeschlagene oder angefochtene Zahlung schränkt diesen Workspace ein; begleiche sie unter Abrechnung, um die Einschränkung aufzuheben.",
  "agentEnvironment.spendCapLabel": "Monatliches Ausgabenlimit (USD)",
  "agentEnvironment.spendCapSave": "Limit speichern",
  "agentEnvironment.spendCapReset": "Auf Tarifstandard zurücksetzen",
  "agentEnvironment.spendCapHelp":
    "Tarifstandard {plan}. Admins können bis zu {max} festlegen.",
  "agentEnvironment.spendCapInvalid":
    "Gib einen Betrag über 0 $ und höchstens {max} ein.",
  "agentEnvironment.spendCapSaved": "Ausgabenlimit gespeichert",
  "agentEnvironment.spendCapResetDone":
    "Ausgabenlimit auf den Tarifstandard zurückgesetzt",
  "agentEnvironment.spendCapSaveFailed":
    "Das Ausgabenlimit konnte nicht gespeichert werden. Versuche es erneut.",
  "agentEnvironment.secrets.title": "Agent-Secrets",
  "agentEnvironment.secrets.description":
    "API-Schlüssel und Tokens, die einer Sitzung als Umgebungsvariablen mitgegeben werden können. Werte sind nur schreibbar: Niemand kann sie zurücklesen, und in Transkripten werden sie geschwärzt.",
  "agentEnvironment.secrets.loadFailed":
    "Die Agent-Secrets konnten nicht geladen werden.",
  "agentEnvironment.secrets.empty": "Noch keine Agent-Secrets.",
  "agentEnvironment.secrets.deleteLabel": "{name} löschen",
  "agentEnvironment.secrets.deleteTitle": "{name} löschen?",
  "agentEnvironment.secrets.deleteBody":
    "Sitzungen, die dieses Secret verwenden, schlagen im nächsten Durchgang fehl, bis es wieder gesetzt ist.",
  "agentEnvironment.secrets.deleteConfirm": "Secret löschen",
  "agentEnvironment.secrets.nameLabel": "Secret-Name",
  "agentEnvironment.secrets.namePlaceholder": "STRIPE_API_KEY",
  "agentEnvironment.secrets.valueLabel": "Secret-Wert",
  "agentEnvironment.secrets.valuePlaceholder": "Wert",
  "agentEnvironment.secrets.save": "Speichern",
  "agentEnvironment.secrets.help":
    "Beim Speichern eines vorhandenen Namens wird dessen Wert ersetzt. Sitzungen übernehmen Änderungen ab ihrem nächsten Durchgang.",
  "agentEnvironment.secrets.readOnly":
    "Nur Workspace-Admins können Agent-Secrets hinzufügen, ändern oder löschen.",
  "agentEnvironment.secrets.saved": "{name} gespeichert",
  "agentEnvironment.secrets.deleted": "{name} gelöscht",
  "agentEnvironment.secrets.nameInvalid":
    "Verwende Buchstaben, Ziffern und _, beginnend mit einem Buchstaben oder _ (höchstens 128).",
  "agentEnvironment.secrets.nameReserved":
    "bex setzt diese Umgebungsvariable selbst, daher kann ein Secret diesen Namen nicht verwenden.",
  "agentEnvironment.secrets.valueRequired": "Gib einen Wert ein.",
  "agentEnvironment.secrets.valueInvalid":
    "Ein Wert darf höchstens 32 KiB groß sein.",
  "agentEnvironment.secrets.limitExceeded":
    "Das Limit für Agent-Secrets ist erreicht.",
  "agentEnvironment.secrets.notFound":
    "Dieses Secret existiert nicht mehr; möglicherweise hat es gerade jemand gelöscht.",
  "agentEnvironment.secrets.unavailable":
    "Agent-Secrets sind in diesem Deployment nicht verfügbar.",
  "agentEnvironment.secrets.forbidden":
    "Nur Workspace-Admins können Agent-Secrets ändern.",
  "agentEnvironment.secrets.saveFailed":
    "Die Änderung konnte nicht gespeichert werden. Versuche es erneut.",
  "agentEnvironment.secrets.valueKeepPlaceholder": "Aktuellen Wert beibehalten",
  "agentEnvironment.secrets.editLabel": "{name} bearbeiten",
  "agentEnvironment.secrets.scopeLabel": "Geltungsbereich",
  "agentEnvironment.secrets.scopeWorkspace": "Alle Sitzungen",
  "agentEnvironment.secrets.scopeRepo": "Ein Repository",
  "agentEnvironment.secrets.scopeExplicit": "Nur wenn ausgewählt",
  "agentEnvironment.secrets.scopeBadgeRepo": "Repository: {repo}",
  "agentEnvironment.secrets.repoLabel": "Repository",
  "agentEnvironment.secrets.repoPlaceholder": "owner/name",
  "agentEnvironment.secrets.repoEmpty": "Kein verbundenes Repository passt.",
  "agentEnvironment.secrets.repoInvalid":
    "Gib das Repository als owner/name ein.",
  "agentEnvironment.repoEnvs.title": "Repository-Umgebungen",
  "agentEnvironment.repoEnvs.description":
    "Wie Agent-Sitzungen jedes Repository vorbereiten. Setup-Schritte laufen der Reihe nach im Repository-Stammverzeichnis, bevor der Agent einer Sitzung startet, und zwar mit den Secrets der Sitzung. Checks sind die Befehle, die der Agent vor der Abgabe ausführt, etwa Lint und Test.",
  "agentEnvironment.repoEnvs.loadFailed":
    "Die Repository-Umgebungen konnten nicht geladen werden.",
  "agentEnvironment.repoEnvs.emptyList": "Noch keine Repository-Umgebungen.",
  "agentEnvironment.repoEnvs.setupSummary": "Setup: {names}",
  "agentEnvironment.repoEnvs.checksSummary": "Checks: {names}",
  "agentEnvironment.repoEnvs.noSetup": "Keine Setup-Schritte",
  "agentEnvironment.repoEnvs.noChecks": "Keine Checks",
  "agentEnvironment.repoEnvs.noEnvironmentSummary":
    "Keine Umgebung · Sitzungen starten von einem Klon davon",
  "agentEnvironment.repoEnvs.editLabel": "{repo} bearbeiten",
  "agentEnvironment.repoEnvs.viewLabel": "{repo} ansehen",
  "agentEnvironment.repoEnvs.deleteLabel": "Umgebung für {repo} löschen",
  "agentEnvironment.repoEnvs.deleteTitle": "Umgebung für {repo} löschen?",
  "agentEnvironment.repoEnvs.deleteBody":
    "Ab ihrem nächsten Durchgang starten Sitzungen für dieses Repository ohne dessen Setup-Schritte und Checks.",
  "agentEnvironment.repoEnvs.deleteConfirm": "Umgebung löschen",
  "agentEnvironment.repoEnvs.add": "Umgebung hinzufügen",
  "agentEnvironment.repoEnvs.help":
    "Beim Speichern wird die gesamte Umgebung des Repositorys ersetzt. Sitzungen übernehmen Änderungen ab ihrem nächsten Durchgang.",
  "agentEnvironment.repoEnvs.readOnly":
    "Nur Workspace-Admins können Repository-Umgebungen hinzufügen, ändern oder löschen.",
  "agentEnvironment.repoEnvs.saved": "Umgebung für {repo} gespeichert",
  "agentEnvironment.repoEnvs.deleted": "Umgebung für {repo} gelöscht",
  "agentEnvironment.repoEnvs.createTitle": "Repository-Umgebung hinzufügen",
  "agentEnvironment.repoEnvs.editTitle": "{repo} bearbeiten",
  "agentEnvironment.repoEnvs.dialogDescription":
    "Setup-Schritte laufen der Reihe nach im Repository-Stammverzeichnis, bevor der Agent einer Sitzung startet, und zwar mit den Secrets der Sitzung. Schlägt ein Schritt fehl, endet der Durchgang, bevor der Agent startet. Checks führt der Agent vor der Abgabe aus.",
  "agentEnvironment.repoEnvs.repoLabel": "Repository",
  "agentEnvironment.repoEnvs.repoPlaceholder": "owner/name",
  "agentEnvironment.repoEnvs.repoEmpty": "Kein verbundenes Repository passt.",
  "agentEnvironment.repoEnvs.setupTitle": "Setup-Schritte",
  "agentEnvironment.repoEnvs.setupHint":
    "Installiere Tools und Abhängigkeiten. Jeder Schritt läuft der Reihe nach mit bash; höchstens 10 Schritte, je 10 Minuten.",
  "agentEnvironment.repoEnvs.checksTitle": "Checks",
  "agentEnvironment.repoEnvs.checksHint":
    "Befehle wie Lint, Test und Build. Der Agent führt jeden im Repository-Stammverzeichnis aus, bevor er abgibt, und meldet die Ergebnisse; bex führt sie nicht selbst aus. Höchstens 10.",
  "agentEnvironment.repoEnvs.addSetup": "Setup-Schritt hinzufügen",
  "agentEnvironment.repoEnvs.addCheck": "Check hinzufügen",
  "agentEnvironment.repoEnvs.setupNameLabel":
    "Name von Setup-Schritt {position}",
  "agentEnvironment.repoEnvs.setupRunLabel":
    "Befehl von Setup-Schritt {position}",
  "agentEnvironment.repoEnvs.setupMoveUp":
    "Setup-Schritt {position} nach oben verschieben",
  "agentEnvironment.repoEnvs.setupMoveDown":
    "Setup-Schritt {position} nach unten verschieben",
  "agentEnvironment.repoEnvs.setupRemove": "Setup-Schritt {position} entfernen",
  "agentEnvironment.repoEnvs.checkNameLabel": "Name von Check {position}",
  "agentEnvironment.repoEnvs.checkRunLabel": "Befehl von Check {position}",
  "agentEnvironment.repoEnvs.checkMoveUp":
    "Check {position} nach oben verschieben",
  "agentEnvironment.repoEnvs.checkMoveDown":
    "Check {position} nach unten verschieben",
  "agentEnvironment.repoEnvs.checkRemove": "Check {position} entfernen",
  "agentEnvironment.repoEnvs.setupNamePlaceholder": "deps",
  "agentEnvironment.repoEnvs.setupRunPlaceholder": "npm ci",
  "agentEnvironment.repoEnvs.checkNamePlaceholder": "test",
  "agentEnvironment.repoEnvs.checkRunPlaceholder": "npm test",
  "agentEnvironment.repoEnvs.close": "Schließen",
  "agentEnvironment.repoEnvs.cancel": "Abbrechen",
  "agentEnvironment.repoEnvs.save": "Speichern",
  "agentEnvironment.repoEnvs.nameRequired": "Gib einen Namen ein.",
  "agentEnvironment.repoEnvs.nameInvalid":
    "Ein Name beginnt mit einem Buchstaben oder einer Ziffer und besteht aus Buchstaben, Ziffern, Leerzeichen, '.', '_' oder '-' (höchstens 64).",
  "agentEnvironment.repoEnvs.nameDuplicate":
    "Eine andere Zeile in dieser Liste verwendet diesen Namen bereits.",
  "agentEnvironment.repoEnvs.runRequired": "Gib einen Befehl ein.",
  "agentEnvironment.repoEnvs.setupRunTooLong":
    "Ein Setup-Befehl darf höchstens 8 KiB groß sein.",
  "agentEnvironment.repoEnvs.checkRunTooLong":
    "Ein Check-Befehl darf höchstens 2 KiB groß sein.",
  "agentEnvironment.repoEnvs.setupTooMany":
    "Eine Umgebung kann höchstens 10 Setup-Schritte haben.",
  "agentEnvironment.repoEnvs.checksTooMany":
    "Eine Umgebung kann höchstens 10 Checks haben.",
  "agentEnvironment.repoEnvs.environmentEmpty":
    "Füge mindestens einen Setup-Schritt oder Check hinzu. Um alle zu entfernen, lösche stattdessen die Umgebung.",
  "agentEnvironment.repoEnvs.environmentTooLarge":
    "Die Befehle einer Umgebung dürfen insgesamt höchstens 64 KiB umfassen. Kürze einen Befehl, um zu speichern.",
  "agentEnvironment.repoEnvs.repoInvalid":
    "Gib das Repository als owner/name ein.",
  "agentEnvironment.repoEnvs.repoExists":
    "Dieses Repository hat bereits eine Umgebung. Bearbeite sie stattdessen in der Liste.",
  "agentEnvironment.repoEnvs.setupRefused":
    "Ein Setup-Schritt wurde abgelehnt. Prüfe, ob jeder Name gültig und eindeutig ist und jeder Befehl höchstens 8 KiB groß ist.",
  "agentEnvironment.repoEnvs.checksRefused":
    "Ein Check wurde abgelehnt. Prüfe, ob jeder Name gültig und eindeutig ist und jeder Befehl höchstens 2 KiB groß ist.",
  "agentEnvironment.repoEnvs.invalid":
    "Diese Umgebung wurde abgelehnt. Prüfe ihr Repository, ihre Setup-Schritte und ihre Checks.",
  "agentEnvironment.repoEnvs.limitExceeded":
    "Dieser Workspace hat sein Limit von 50 Repository-Umgebungen erreicht. Lösche eine, um eine weitere hinzuzufügen.",
  "agentEnvironment.repoEnvs.notFound":
    "Dieses Repository hat keine Umgebung mehr; möglicherweise hat sie gerade jemand gelöscht.",
  "agentEnvironment.repoEnvs.unavailable":
    "Repository-Umgebungen sind in diesem Deployment nicht verfügbar.",
  "agentEnvironment.repoEnvs.forbidden":
    "Nur Workspace-Admins können Repository-Umgebungen ändern.",
  "agentEnvironment.repoEnvs.saveFailed":
    "Die Änderung konnte nicht gespeichert werden. Versuche es erneut.",
  "agentEnvironment.repoEnvs.builds.status.queued": "In Warteschlange",
  "agentEnvironment.repoEnvs.builds.status.building": "Wird gebaut",
  "agentEnvironment.repoEnvs.builds.status.success": "Bereit",
  "agentEnvironment.repoEnvs.builds.status.failed": "Fehlgeschlagen",
  "agentEnvironment.repoEnvs.builds.status.cancelled": "Abgebrochen",
  "agentEnvironment.repoEnvs.builds.trigger.environmentSaved":
    "Setup-Schritte geändert",
  "agentEnvironment.repoEnvs.builds.trigger.secretChanged":
    "Repository-Secret geändert",
  "agentEnvironment.repoEnvs.builds.trigger.manual": "Manueller Build",
  "agentEnvironment.repoEnvs.builds.trigger.refresh": "Tägliche Aktualisierung",
  "agentEnvironment.repoEnvs.builds.trigger.firstUse": "Erste Sitzung",
  "agentEnvironment.repoEnvs.builds.failure.setupFailed":
    "Ein Setup-Schritt ist fehlgeschlagen.",
  "agentEnvironment.repoEnvs.builds.failure.stepTimeout":
    "Ein Setup-Schritt hat sein Limit von 3 Stunden überschritten.",
  "agentEnvironment.repoEnvs.builds.failure.buildTimeout":
    "Der Build hat sein Limit von 3 Stunden überschritten.",
  "agentEnvironment.repoEnvs.builds.failure.checkoutFailed":
    "Der Standard-Branch des Repositorys konnte nicht ausgecheckt werden.",
  "agentEnvironment.repoEnvs.builds.failure.storageLimitReached":
    "Der Snapshot würde das Sandbox-Speicherlimit dieses Workspace überschreiten.",
  "agentEnvironment.repoEnvs.builds.failure.internalError":
    "bex konnte den Build auf seiner Seite nicht abschließen. Versuche es erneut.",
  "agentEnvironment.repoEnvs.builds.failure.unknown":
    "Der Build ist fehlgeschlagen.",
  "agentEnvironment.repoEnvs.builds.title": "Builds von {repo}",
  "agentEnvironment.repoEnvs.builds.openLabel": "Builds von {repo}",
  "agentEnvironment.repoEnvs.builds.description":
    "Sitzungen starten vom neuesten erfolgreichen Build, dessen Setup-Schritte mit den aktuellen übereinstimmen. Gibt es keinen solchen, führen sie stattdessen zu Beginn jedes Durchgangs die Setup-Schritte aus.",
  "agentEnvironment.repoEnvs.builds.buildNow": "Jetzt bauen",
  "agentEnvironment.repoEnvs.builds.snapshotNote":
    "Dateien, die die Setup-Schritte schreiben, bleiben im Snapshot erhalten. Schreibe daher keine Zugangsdaten in Dateien. Secrets erreichen die Schritte als Umgebungsvariablen, die nicht gespeichert werden.",
  "agentEnvironment.repoEnvs.builds.readOnly":
    "Nur Workspace-Admins können einen Build starten.",
  "agentEnvironment.repoEnvs.builds.forbidden":
    "Nur Workspace-Admins können einen Build starten.",
  "agentEnvironment.repoEnvs.builds.queued":
    "Build von {repo} in die Warteschlange gestellt",
  "agentEnvironment.repoEnvs.builds.rateLimited":
    "Dieses Repository hat in den letzten 24 Stunden bereits 12 Builds gestartet. Versuche es später erneut.",
  "agentEnvironment.repoEnvs.builds.rateLimitedUntil":
    "Dieses Repository hat in den letzten 24 Stunden bereits 12 Builds gestartet. Der nächste Build kann um {time} starten.",
  "agentEnvironment.repoEnvs.builds.unavailable":
    "Umgebungs-Builds sind in diesem Deployment nicht verfügbar.",
  "agentEnvironment.repoEnvs.builds.buildFailed":
    "Der Build konnte nicht gestartet werden. Versuche es erneut.",
  "agentEnvironment.repoEnvs.builds.loadFailed":
    "Die Builds konnten nicht geladen werden.",
  "agentEnvironment.repoEnvs.builds.none": "Noch keine Builds.",
  "agentEnvironment.repoEnvs.builds.noneLog":
    "Dieses Repository wurde noch nicht gebaut. „Jetzt bauen“ klont es, führt seine Setup-Schritte aus, falls es welche hat, und behält das Ergebnis als Snapshot.",
  "agentEnvironment.repoEnvs.builds.historyLabel": "Build-Verlauf",
  "agentEnvironment.repoEnvs.builds.logTitle": "Build-Log",
  "agentEnvironment.repoEnvs.builds.logFailed":
    "Das Log dieses Builds konnte nicht geladen werden.",
  "agentEnvironment.repoEnvs.builds.took": "dauerte {duration}",
  "agentEnvironment.repoEnvs.builds.imageRemoved": "Snapshot entfernt",
  "agentEnvironment.repoEnvs.builds.notBuilt": "Noch nicht gebaut",
  "agentEnvironment.repoEnvs.builds.noSteps.queued":
    "Dieser Build wartet auf den Start. Builds teilen sich das Agent-Sandbox-Limit des Workspace mit Sitzungen.",
  "agentEnvironment.repoEnvs.builds.noSteps.building":
    "Die Setup-Schritte laufen. Ihr Log erscheint hier, sobald der Build abgeschlossen ist.",
  "agentEnvironment.repoEnvs.builds.noSteps.success":
    "Dieser Build hat keine Setup-Schritte ausgeführt: Sein Snapshot ist ein Klon des Repositorys.",
  "agentEnvironment.repoEnvs.builds.noSteps.cancelled":
    "Dieser Build wurde abgebrochen: Ein neuerer Build hat ihn ersetzt, oder seine Umgebung wurde gelöscht oder hat keine Setup-Schritte mehr.",
  "agentEnvironment.repoEnvs.builds.noSteps.failed":
    "Es wurde kein Setup-Schritt ausgeführt.",
  "agentEnvironment.repoEnvs.builds.noSteps.other":
    "Dieser Build hat keine Schritte aufgezeichnet.",
  "agentEnvironment.repoEnvs.builds.stepExit": "Exit {code}",
  "agentEnvironment.repoEnvs.builds.stepKilled": "gestoppt",
  "agentEnvironment.repoEnvs.builds.noOutput": "Keine Ausgabe.",
  "agentEnvironment.skills.title": "Agent-Skills",
  "agentEnvironment.skills.description":
    "Wiederverwendbare Anweisungen, die jede Agent-Sitzung in diesem Workspace als SKILL.md-Dateien erhält. Der Agent wendet einen Skill an, wenn er zur Aufgabe passt, oder nur auf Anfrage.",
  "agentEnvironment.skills.loadFailed":
    "Die Agent-Skills konnten nicht geladen werden.",
  "agentEnvironment.skills.empty": "Noch keine Agent-Skills.",
  "agentEnvironment.skills.onlyWhenAsked": "Nur auf Anfrage",
  "agentEnvironment.skills.enabledLabel": "{name} aktivieren",
  "agentEnvironment.skills.editLabel": "{name} bearbeiten",
  "agentEnvironment.skills.viewLabel": "{name} ansehen",
  "agentEnvironment.skills.exportLabel": "{name} als SKILL.md herunterladen",
  "agentEnvironment.skills.deleteLabel": "{name} löschen",
  "agentEnvironment.skills.deleteTitle": "Skill {name} löschen?",
  "agentEnvironment.skills.deleteBody":
    "Neue Agent-Durchgänge erhalten ihn nicht mehr. Bereits gelaufene Sitzungen behalten ihr Transkript.",
  "agentEnvironment.skills.deleteConfirm": "Skill löschen",
  "agentEnvironment.skills.new": "Neuer Skill",
  "agentEnvironment.skills.import": "SKILL.md importieren",
  "agentEnvironment.skills.help":
    "Mitglieder können Skills verwenden; nur Admins können sie hinzufügen oder ändern.",
  "agentEnvironment.skills.readOnly":
    "Nur Workspace-Admins können Agent-Skills hinzufügen oder ändern.",
  "agentEnvironment.skills.createTitle": "Neuer Skill",
  "agentEnvironment.skills.editTitle": "{name} bearbeiten",
  "agentEnvironment.skills.viewTitle": "{name}",
  "agentEnvironment.skills.dialogDescription":
    "Der Agent liest die Beschreibung, um zu entscheiden, wann der Skill zutrifft, und befolgt die Anweisungen, wenn das der Fall ist.",
  "agentEnvironment.skills.nameLabel": "Name",
  "agentEnvironment.skills.namePlaceholder": "run-integration-tests",
  "agentEnvironment.skills.descriptionLabel": "Beschreibung",
  "agentEnvironment.skills.descriptionPlaceholder":
    "Wann dieser Skill verwendet wird, in einer Zeile",
  "agentEnvironment.skills.onlyWhenAskedLabel": "Nur wenn ich es verlange",
  "agentEnvironment.skills.onlyWhenAskedHint":
    "Rufe ihn über das Eingabefeld oder mit @skills:name in einem Prompt auf.",
  "agentEnvironment.skills.bodyLabel": "Anweisungen",
  "agentEnvironment.skills.bodyPlaceholder":
    "Schritte, denen der Agent folgt, in Markdown.",
  "agentEnvironment.skills.contentLabel": "SKILL.md",
  "agentEnvironment.skills.editAsFile": "Als SKILL.md bearbeiten",
  "agentEnvironment.skills.editAsFields": "Felder bearbeiten",
  "agentEnvironment.skills.history.tab": "Versionsverlauf",
  "agentEnvironment.skills.history.editTab": "Bearbeiten",
  "agentEnvironment.skills.history.current": "Aktuell",
  "agentEnvironment.skills.history.changes": "Änderungen",
  "agentEnvironment.skills.history.content": "Inhalt",
  "agentEnvironment.skills.history.load": "In den Editor laden",
  "agentEnvironment.skills.history.loadMore": "Mehr laden",
  "agentEnvironment.skills.history.noChanges":
    "Diese Version hat nichts geändert.",
  "agentEnvironment.skills.history.loadFailed":
    "Der Versionsverlauf konnte nicht geladen werden.",
  "agentEnvironment.skills.history.versionFailed":
    "Diese Version konnte nicht geladen werden.",
  "agentEnvironment.skills.history.loadedNotice":
    "Version {version} geladen. Speichere, um sie als neue Version zu behalten.",
  "agentEnvironment.skills.viewTab": "Vorschau",
  "agentEnvironment.skills.save": "Skill speichern",
  "agentEnvironment.skills.cancel": "Abbrechen",
  "agentEnvironment.skills.close": "Schließen",
  "agentEnvironment.skills.saved": "{name} gespeichert",
  "agentEnvironment.skills.deleted": "{name} gelöscht",
  "agentEnvironment.skills.readFailed":
    "Der Skill konnte nicht geöffnet werden. Versuche es erneut.",
  "agentEnvironment.skills.importFailed":
    "Diese Datei konnte nicht gelesen werden.",
  "agentEnvironment.skills.nameRequired": "Gib einen Namen ein.",
  "agentEnvironment.skills.nameInvalid":
    "Verwende Kleinbuchstaben, Ziffern und einzelne Bindestriche, bis zu 64 Zeichen.",
  "agentEnvironment.skills.descriptionRequired":
    "Gib eine einzeilige Beschreibung ein.",
  "agentEnvironment.skills.descriptionInvalid":
    "Halte die Beschreibung auf eine Zeile mit höchstens 1.024 Zeichen.",
  "agentEnvironment.skills.bodyInvalid":
    "Anweisungen sind auf 64 KiB begrenzt.",
  "agentEnvironment.skills.invalid":
    "Der Skill ist ungültig. Prüfe Name, Beschreibung und Anweisungen.",
  "agentEnvironment.skills.limitExceeded":
    "Das Limit für Agent-Skills ist erreicht (100 pro Workspace, insgesamt 1 MiB aktiviert).",
  "agentEnvironment.skills.conflict":
    "Dieser Skill hat sich geändert, seit du ihn geöffnet hast, oder der Name ist vergeben. Schließe ihn und öffne ihn erneut, um den aktuellen Stand zu sehen.",
  "agentEnvironment.skills.notFound": "Dieser Skill existiert nicht mehr.",
  "agentEnvironment.skills.unavailable":
    "Agent-Skills sind in diesem Deployment nicht verfügbar.",
  "agentEnvironment.skills.forbidden":
    "Nur Workspace-Admins können Agent-Skills ändern.",
  "agentEnvironment.skills.saveFailed":
    "Die Änderung konnte nicht gespeichert werden. Versuche es erneut.",
  "agentEnvironment.agentsTitle": "Verfügbare Agents",
  "agentEnvironment.agentsDescription":
    "Wähle, mit welchen Agents Mitglieder Sitzungen starten können. Laufende Sitzungen laufen weiter, wenn du einen Agent ausschaltest.",
  "agentEnvironment.agentsDataUseNote":
    "Sein Modellanbieter darf mit dem trainieren, was seine Sitzungen senden.",
  "agentEnvironment.agentsDataUseTitle": "{agent} einschalten?",
  "agentEnvironment.agentsDataUseBody":
    "Der Modellanbieter dieses Agents darf die Prompts, den Code, die Dateien und den Kontext, die seine Sitzungen senden, sowie die erhaltenen Antworten zum Training seiner Modelle verwenden. Beim Einschalten wird festgehalten, dass du als Admin dies für den Workspace zur Kenntnis nimmst.",
  "agentEnvironment.agentsDataUseConfirm":
    "Zur Kenntnis nehmen und einschalten",
  "agentEnvironment.agentsSaved": "Verfügbare Agents aktualisiert",
  "agentEnvironment.agentsSaveFailed":
    "Die verfügbaren Agents konnten nicht aktualisiert werden. Versuche es erneut.",
  "agentEnvironment.githubCliLabel": "GitHub CLI (gh)",
  "agentEnvironment.githubCliHelp":
    "Ausgeschaltet steht gh in keiner Agent-Sitzung dieses Workspaces mehr zur Verfügung, auch nicht in laufenden; Git-Pushes auf den Sitzungs-Branch und die Pull-Request-Tools von bex funktionieren weiter.",
  "agentEnvironment.githubCliTurnedOn":
    "GitHub CLI für Agent-Sitzungen eingeschaltet",
  "agentEnvironment.githubCliTurnedOff":
    "GitHub CLI für Agent-Sitzungen ausgeschaltet",
  "agentEnvironment.githubCliSaveFailed":
    "Die GitHub-CLI-Einstellung konnte nicht geändert werden. Versuche es erneut.",
  "agentEnvironment.githubCliMandatoryLabel": "Aus verbindlich machen",
  "agentEnvironment.githubCliMandatoryHelp":
    "Greift, solange GitHub CLI aus ist: Dann kann keine Automatisierung und keine Sitzung gh wieder einschalten.",
  "agentEnvironment.githubCliMandatoryTurnedOn":
    "GitHub CLI aus ist jetzt verbindlich",
  "agentEnvironment.githubCliMandatoryTurnedOff":
    "GitHub CLI aus ist nicht mehr verbindlich",
  "agentEnvironment.githubCliMandatorySaveFailed":
    "Ob GitHub CLI aus verbindlich ist, konnte nicht geändert werden. Versuche es erneut.",
  "agentEnvironment.githubCliAutomationsLabel":
    "GitHub CLI für Automatisierungen",
  "agentEnvironment.githubCliAutomationsHelp":
    "Das gh der Sitzungen, die Automatisierungen starten, sofern eine Automatisierung nichts Eigenes festlegt. „Übernehmen“ folgt dem Schalter oben.",
  "agentEnvironment.githubCliAutomationsInherited":
    "Automatisierungen übernehmen jetzt die GitHub-CLI-Einstellung",
  "agentEnvironment.githubCliAutomationsTurnedOn":
    "GitHub CLI für Automatisierungen eingeschaltet",
  "agentEnvironment.githubCliAutomationsTurnedOff":
    "GitHub CLI für Automatisierungen ausgeschaltet",
  "agentEnvironment.githubCliAutomationsSaveFailed":
    "GitHub CLI für Automatisierungen konnte nicht geändert werden. Versuche es erneut.",
  "agentEnvironment.githubCliAutomationsLocked":
    "GitHub CLI aus ist verbindlich, daher können Automatisierungen gh nicht einschalten.",
  "agentEnvironment.modelsTitle": "Modelle, die Mitglieder wählen können",
  "agentEnvironment.modelsDescription":
    "Wähle, welche Plattformmodelle Mitglieder für Sitzungen, Nachrichten und Automationen nutzen können: alle Modelle oder nur einige, nach Modell oder nach Anbieter. Eine Sitzung oder Automation, die schon ein Modell nutzt, das du ausschaltest, läuft ab ihrem nächsten Durchgang mit dem Standardmodell.",
  "agentEnvironment.modelsDefaultLocked":
    "Das Standardmodell der Plattform bleibt immer eingeschaltet, weil Sitzungen darauf zurückfallen.",
  "agentEnvironment.modelsNew": "Neu im Katalog",
  "agentEnvironment.modelsTurnedOn": "{model} für Mitglieder eingeschaltet",
  "agentEnvironment.modelsTurnedOff": "{model} für Mitglieder ausgeschaltet",
  "agentEnvironment.modelsInvalid":
    "Die Modelle konnten nicht aktualisiert werden: Das Standardmodell der Plattform muss eingeschaltet bleiben, und die Liste darf nur Modelle des Plattformkatalogs enthalten. Lade die Seite neu, um den aktuellen Katalog zu sehen.",
  "agentEnvironment.modelsSaveFailed":
    "Die Modelle, die Mitglieder wählen können, konnten nicht aktualisiert werden. Versuche es erneut.",
  "agentEnvironment.modelsFilterLabel":
    "Modelle filtern, die Mitglieder wählen können",
  "agentEnvironment.modelsAll": "Alle Modelle",
  "agentEnvironment.modelsByModel": "Nach Modell",
  "agentEnvironment.modelsByProvider": "Nach Anbieter",
  "agentEnvironment.modelsAllHelp":
    "Mitglieder können jedes Plattformmodell wählen, auch Modelle, die die Plattform später hinzufügt. Um Modelle auszuschalten, filtere nach Modell oder nach Anbieter.",
  "agentEnvironment.modelsByModelHelp":
    "Mitglieder können nur die hier eingeschalteten Modelle wählen. Ein Modell, das die Plattform später hinzufügt, bleibt aus, bis du es einschaltest, auch wenn hier alle Modelle eingeschaltet sind.",
  "agentEnvironment.modelsByProviderHelp":
    "Mitglieder können jedes Modell der erlaubten Anbieter wählen, auch Modelle, die die Plattform später hinzufügt. Modelle anderer Anbieter bleiben aus.",
  "agentEnvironment.modelsProviderDefault":
    "{model} (das Standardmodell, immer an)",
  "agentEnvironment.modelsProviderLastLocked":
    "Mindestens ein Anbieter bleibt erlaubt. Um nur das Standardmodell anzubieten, filtere nach Modell.",
  "agentEnvironment.modelsProviderTurnedOn":
    "Modelle von {provider} für Mitglieder eingeschaltet",
  "agentEnvironment.modelsProviderTurnedOff":
    "Modelle von {provider} für Mitglieder ausgeschaltet",
  "agentEnvironment.modelsAllowedAll":
    "Mitglieder wählen jetzt aus allen Modellen, auch aus denen, die die Plattform später hinzufügt",
  "agentEnvironment.modelsFilteredByProvider":
    "Mitglieder wählen jetzt aus den Modellen der erlaubten Anbieter",
  "agentEnvironment.modelsFilteredByModel":
    "Mitglieder wählen jetzt aus den erlaubten Modellen",
  "agentEnvironment.modelsProvidersInvalid":
    "Die Anbieter konnten nicht aktualisiert werden: Die Liste muss mindestens einen Anbieter des Plattformkatalogs nennen. Lade die Seite neu, um den aktuellen Katalog zu sehen.",
  "agentEnvironment.modelsAllowAllInvalid":
    "Die Modelle, die Mitglieder wählen können, konnten nicht geändert werden: Dieser Workspace nutzt den Modellkatalog der Plattform nicht mehr. Lade die Seite neu, um die aktuellen Einstellungen zu sehen.",
  "agentEnvironment.modelOffOption": "{model} (ausgeschaltet)",
  "agentEnvironment.modelDefaultOffNote":
    "{model} ist ausgeschaltet, daher nutzen Sitzungen und Automationen ohne eigenes Modell den Plattform-Standard {fallback}, bis ein Admin ein eingeschaltetes Modell wählt oder {model} wieder einschaltet.",
  "agentEnvironment.modelDefaultRetiredNote":
    "{model} ist nicht mehr im Plattformkatalog, daher nutzen Sitzungen und Automationen ohne eigenes Modell den Plattform-Standard {fallback}, bis ein Admin ein anderes Modell wählt.",
  "agentEnvironment.idleTimeoutTitle": "Leerlauf-Timeout",
  "agentEnvironment.idleTimeoutDescription":
    "Wie lange die Sandbox einer Sitzung weiterläuft, nachdem ihr Durchgang endet oder sich der letzte Editor trennt. Eine Nachricht an eine geschlossene Sitzung startet eine neue Sandbox, die das Gespräch fortsetzt. Die Sandboxes von Automationen und von Sitzungen, die eine andere Sitzung gestartet hat, werden geschlossen, sobald ihr Durchgang endet.",
  "agentEnvironment.idleTimeoutLabel": "Minuten",
  "agentEnvironment.idleTimeoutSave": "Timeout speichern",
  "agentEnvironment.idleTimeoutHelp":
    "{min} bis {max} Minuten. Workspaces ohne eigenen Wert verwenden {min}.",
  "agentEnvironment.idleTimeoutInvalid":
    "Gib eine ganze Zahl von {min} bis {max} Minuten ein.",
  "agentEnvironment.idleTimeoutEnterpriseOnly":
    "Nur Enterprise-Workspaces können das Leerlauf-Timeout ändern.",
  "agentEnvironment.idleTimeoutSaved":
    "Leerlauf-Timeout auf {minutes} Minuten gesetzt",
  "agentEnvironment.idleTimeoutSaveFailed":
    "Das Leerlauf-Timeout konnte nicht gespeichert werden. Versuche es erneut.",
};

export default deAgentEnvironment;
