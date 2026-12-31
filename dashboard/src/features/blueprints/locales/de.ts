const deBlueprints: Record<string, string> = {
  "blueprints.resourceType": "Blueprint",
  "blueprints.pageTitle": "Blueprints",
  "blueprints.cardTitle": "Blueprints",
  "blueprints.colName": "Name",
  "blueprints.colRepo": "Repository",
  "blueprints.colBranch": "Branch",
  "blueprints.colStatus": "Status",
  "blueprints.colUpdated": "Zuletzt aktualisiert",
  "blueprints.createButton": "Neue Blueprint-Instanz",
  "blueprints.createTitle": "Neue Blueprint-Instanz",
  "blueprints.createDescription":
    "Verbinde ein Repository mit einem render.yaml-Blueprint, um einen vollständigen Stack aus Services zu erstellen und zu synchronisieren.",
  "blueprints.createSourceTitle": "Repository verbinden",
  "blueprints.createBranchLabel": "Branch",
  "blueprints.createBranchPlaceholder": "main",
  "blueprints.createBranchHint":
    "Der Repository-Branch mit der render.yaml-Datei.",
  "blueprints.createPathLabel": "Blueprint-Pfad",
  "blueprints.createNamePlaceholder": "my-stack",
  "blueprints.createPathPlaceholder": "render.yaml",
  "blueprints.createPathHint":
    "Der Pfad zur Blueprint-Datei in deinem Repository — jede .yaml-/.yml-Datei funktioniert (z. B. infra/bex/stack.yaml). Standard ist render.yaml im Stammverzeichnis deines Repositorys.",
  "blueprints.createNameLabel": "Blueprint-Name",
  "blueprints.createNameTaken":
    "In diesem Workspace gibt es bereits einen Blueprint namens {name}. Wähle einen anderen Namen.",
  "blueprints.createAction": "Blueprint deployen",
  "blueprints.createCancel": "Abbrechen",
  "blueprints.createSuccess": "Blueprint erstellt",
  "blueprints.createError": "Blueprint konnte nicht erstellt werden",
  "blueprints.previewTitle": "Blueprint-Konfiguration prüfen",
  "blueprints.previewSelectSource":
    "Wähle ein Repository und einen Branch, um die Blueprint-Datei vor dem Deployen zu prüfen.",
  "blueprints.previewLoading": "{path} wird aus deinem Repository abgerufen…",
  "blueprints.previewNotFoundTitle": "Blueprint-Datei nicht gefunden",
  "blueprints.previewNotFoundBody":
    "Blueprint-Datei {path} wurde auf dem Branch {branch} nicht gefunden.",
  "blueprints.previewFileNotFoundTitle": "Blueprint-Datei nicht gefunden",
  "blueprints.previewFileNotFoundBody":
    "{path} existiert auf dem Branch {branch} nicht. Prüfe den Pfad oder committe die Datei auf diesen Branch.",
  "blueprints.previewFileTooLargeTitle": "Blueprint-Datei zu groß",
  "blueprints.previewFileTooLargeBody":
    "{path} ist größer als das Blueprint-Limit von 1 MiB. Verkleinere die Datei unter das Limit und versuche es erneut.",
  "blueprints.previewBranchNotFoundTitle": "Branch nicht gefunden",
  "blueprints.previewBranchNotFoundBody":
    "Der Branch {branch} existiert in diesem Repository nicht.",
  "blueprints.previewRepoNotFoundTitle": "Repository nicht gefunden",
  "blueprints.previewRepoNotFoundBody":
    "Dieses Repository existiert nicht, oder die GitHub App von bex kann nicht darauf zugreifen. Prüfe das Repository und den Repository-Zugriff der App.",
  "blueprints.previewAccessDeniedTitle": "Zugriff verweigert",
  "blueprints.previewAccessDeniedBody":
    "Die GitHub App von bex ist nicht berechtigt, dieses Repository zu lesen. Prüfe die Installation und die Repositories, auf die sie Zugriff hat.",
  "blueprints.previewPublicRepoNotFoundBody":
    "Dieses Repository existiert auf {host} nicht oder ist nicht öffentlich. bex liest einen Blueprint dort aus einem öffentlichen Repository.",
  "blueprints.previewPublicAccessDeniedBody":
    "{host} hat bex das Lesen dieses Repositorys verweigert. bex liest einen Blueprint dort aus einem öffentlichen Repository.",
  "blueprints.previewHostUnsupportedTitle": "Git-Host nicht unterstützt",
  "blueprints.previewHostUnsupportedBody":
    "bex liest einen Blueprint wie Render aus einem öffentlichen Repository auf github.com, gitlab.com oder bitbucket.org. {host} gehört nicht dazu.",
  "blueprints.previewRateLimitedTitle": "{host} begrenzt die Anfragen von bex",
  "blueprints.previewRateLimitedBody":
    "Gerade zu viele Anfragen an {host}. Versuche es in ein paar Minuten erneut.",
  "blueprints.previewAmbiguousTitle": "Zwei Blueprint-Dateien",
  "blueprints.previewAmbiguousBody":
    "Dieses Repository enthält auf dem Branch {branch} sowohl render.yaml als auch bex.yml. Entferne eine der Dateien oder gib den Dateinamen oben ausdrücklich an.",
  "blueprints.previewUnavailableTitle": "{host} nicht erreichbar",
  "blueprints.previewUnavailableBody":
    "bex konnte die Blueprint-Datei nicht von {host} lesen. Versuche es in ein paar Minuten erneut.",
  "blueprints.previewInvalidPathExtension":
    "Der Blueprint-Pfad muss auf eine .yaml- oder .yml-Datei zeigen.",
  "blueprints.previewInvalidPathShape":
    "Der Blueprint-Pfad muss ein sauberer, relativer Repository-Pfad sein (kein führender Schrägstrich, kein ..).",
  "blueprints.previewRetry": "Erneut versuchen",
  "blueprints.takeoverResourceTitle": "„{name}“ übernehmen?",
  "blueprints.takeoverResourceBody":
    "{kind} „{name}“ wird vom Blueprint {owner} verwaltet. Wenn du fortfährst, wird es auf diesen Blueprint übertragen. Gib den Befehl unten ein, um fortzufahren.",
  "blueprints.takeoverResourceBodyOtherOwner":
    "{kind} „{name}“ wird von einem anderen Blueprint verwaltet. Wenn du fortfährst, wird es auf diesen Blueprint übertragen. Gib den Befehl unten ein, um fortzufahren.",
  "blueprints.previewConflictBody":
    "Ein anderer Blueprint verwaltet bereits einige dieser Ressourcen. Beim Deployen werden sie auf diesen Blueprint übertragen; im nächsten Schritt bestätigst du genau, was übernommen wird.",
  "blueprints.previewConflict":
    "Bereits verwaltet — beim Deployen wird es übernommen",
  "blueprints.previewMatchTitle": "Entspricht vorhandenen Ressourcen",
  "blueprints.previewMatchBody":
    "Dieser Blueprint entspricht Ressourcen, die in deinem Workspace bereits existieren. Neue Ressourcen werden mit dem Suffix „-{suffix}“ am Namen erstellt. Die vorhandenen Ressourcen bleiben unverändert.",
  "blueprints.previewMatchListLabel": "Bereits in deinem Workspace:",
  "blueprints.previewInvalid": "Blueprint-Datei enthält Fehler",
  "blueprints.fileWarnings": "Blueprint-Datei enthält Warnungen",
  "blueprints.previewValid_one":
    "Blueprint-Datei erfolgreich geparst — {count} Ressource wird geändert.",
  "blueprints.previewValid_other":
    "Blueprint-Datei erfolgreich geparst — {count} Ressourcen werden geändert.",
  "blueprints.previewValidEnvironments_one":
    "Blueprint-Datei erfolgreich geparst — {count} Umgebung wird geändert.",
  "blueprints.previewValidEnvironments_other":
    "Blueprint-Datei erfolgreich geparst — {count} Umgebungen werden geändert.",
  "blueprints.previewValidWithEnvironments_one":
    "Blueprint-Datei erfolgreich geparst — {count} Ressource und {environments} werden geändert.",
  "blueprints.previewValidWithEnvironments_other":
    "Blueprint-Datei erfolgreich geparst — {count} Ressourcen und {environments} werden geändert.",
  "blueprints.previewEnvironmentCount_one": "{count} Umgebung",
  "blueprints.previewEnvironmentCount_other": "{count} Umgebungen",
  "blueprints.errorAtLineColumn": "Zeile {line}, Spalte {column}",
  "blueprints.errorAtLine": "Zeile {line}",
  "blueprints.previewNoChanges":
    "Blueprint-Datei erfolgreich geparst — keine Änderungen. Jede Ressource entspricht bereits dieser Datei.",
  "blueprints.previewOpCreate": "Erstellen",
  "blueprints.previewOpUpdate": "Aktualisieren",
  "blueprints.previewOpAssociate": "Verknüpfen",
  "blueprints.previewOpNoop": "Keine Änderung",
  "blueprints.previewOpError": "Nicht anwendbar",
  "blueprints.previewChangedFields": "Änderungen: {fields}",
  "blueprints.previewRenameDisk":
    "Datenträger von {resource} von {from} in {to} umbenennen",
  "blueprints.previewKindService": "Service",
  "blueprints.previewKindPostgres": "Postgres",
  "blueprints.previewKindKeyValue": "Key Value",
  "blueprints.previewKindEnvGroup": "Umgebungsgruppe",
  "blueprints.previewKindBuildSource": "Build-Quelle",
  "blueprints.previewKindEnvironment": "Umgebung",
  "blueprints.previewServices": "Services",
  "blueprints.previewDatabases": "Datenbanken",
  "blueprints.previewKeyValue": "Key Value",
  "blueprints.previewEnvGroups": "Umgebungsgruppen",
  "blueprints.previewManualSyncNote":
    "bex erhält die Pushes dieses Repositorys nicht, daher werden spätere Änderungen an deiner Blueprint-Datei nicht automatisch synchronisiert. Synchronisiere den Blueprint nach jeder Änderung oder verbinde das Repository über die GitHub App.",
  "blueprints.regionsDataCenter_one":
    "Was diese Datei mit {regions} angibt, läuft im Rechenzentrum von bex in {dataCenter}.",
  "blueprints.regionsDataCenter_other":
    "Was diese Datei mit {regions} angibt, läuft im Rechenzentrum von bex in {dataCenter}.",
  "blueprints.previewAutoSyncNote":
    "Alle künftigen Änderungen an deiner Blueprint-Datei auf diesem Branch werden automatisch synchronisiert. Du kannst die Auto-Synchronisierung nach dem Erstellen pausieren.",
  "blueprints.previewError":
    "Die Blueprint-Vorschau konnte nicht geladen werden.",
  "blueprints.promptTitle": "Secret-Werte",
  "blueprints.promptServiceGroup": "Secret-Werte für {service}",
  "blueprints.promptHint":
    "Dieser Blueprint deklariert Umgebungsvariablen mit sync: false — ihre Werte liegen nur in bex, nie im Repository. Lege sie jetzt fest; sie werden einmalig gesetzt und spätere Synchronisierungen überschreiben sie nie.",
  "blueprints.promptEmptyWarning":
    "Leere Werte werden als nicht gesetzt deployt — der Service kann fehlschlagen, bis du sie im Tab „Umgebung“ festlegst.",
  "blueprints.promptGenerate": "Generieren",
  "blueprints.promptGenerateFor": "Wert für {key} generieren",
  "blueprints.promptShowValue": "{key} anzeigen",
  "blueprints.promptHideValue": "{key} ausblenden",
  "blueprints.pricingTitle": "Geschätzte Preise",
  "blueprints.pricingSubtitle":
    "Rechenkosten werden sekundengenau anteilig berechnet. Die Abrechnung erfolgt zu Monatsbeginn.",
  "blueprints.pricingLineAmount": "({tier}) ${amount} / Monat",
  "blueprints.pricingLineBreakdown":
    "Instanz ${instance} + Disk ({gb} GB) ${storage}",
  "blueprints.pricingVariable": "Variabel",
  "blueprints.pricingReasonAutoscaling": "Autoscaling",
  "blueprints.pricingReasonMultiInstance": "Mehrere Instanzen",
  "blueprints.pricingReasonCron": "Cron Job",
  "blueprints.pricingTotalLabel": "Gesamt",
  "blueprints.pricingTotalAmount": "${amount}{marker} pro Monat",
  "blueprints.pricingExclusions": "* Ohne {items}.",
  "blueprints.pricingExcludeAutoscaling": "Autoscaling",
  "blueprints.pricingExcludeMultiInstance": "zusätzliche feste Instanzen",
  "blueprints.pricingExcludeCron": "Cron Jobs",
  "blueprints.pricingEstimateNote":
    "Nur eine Schätzung — Speicher wird nach bereitgestellter Größe berechnet; deine Rechnung misst die tatsächliche Nutzung.",
  "blueprints.generateButton": "Blueprint generieren",
  "blueprints.generatePageTitle":
    "Einen neuen Blueprint aus deinen Services erstellen",
  "blueprints.generatePageTitleEnvironment":
    "Einen neuen Blueprint aus {project} / {environment} erstellen",
  "blueprints.generateBreadcrumb": "Blueprint erstellen",
  "blueprints.generateStepDownload": "Generierte render.yaml herunterladen",
  "blueprints.generateIncludes_one": "Enthält {count} Service:",
  "blueprints.generateIncludes_other": "Enthält {count} Services:",
  "blueprints.generating": "render.yaml wird generiert...",
  "blueprints.generateCopiedLabel": "Kopiert!",
  "blueprints.generateStepCommit": "render.yaml zu Git hinzufügen",
  "blueprints.generateStepCommitBody":
    "Committe render.yaml in das Stammverzeichnis deines Repositorys und pushe zu deinem Git-Anbieter.",
  "blueprints.generateStepConnect": "Deinen neuen Blueprint verbinden",
  "blueprints.generateStepConnectBody":
    "Erstelle eine neue Blueprint-Instanz und verbinde dein Repository.",
  "blueprints.generateSeeDocs": "Siehe Dokumentation.",
  "blueprints.generateConnect": "Einen neuen Blueprint verbinden",
  "blueprints.generateHelpfulResources": "Hilfreiche Ressourcen",
  "blueprints.generateLearnBlueprints": "Mehr über Blueprints",
  "blueprints.snippetCopyFailed": "Kopieren fehlgeschlagen",
  "blueprints.snippetExpand": "Codeausschnitt erweitern",
  "blueprints.snippetExpandedTitle": "Codeausschnitt",
  "blueprints.generateCopy": "Kopieren",
  "blueprints.generateCopyFailed":
    "render.yaml konnte nicht kopiert werden. Erlaube den Zugriff auf die Zwischenablage und versuche es erneut, oder lade die Datei herunter.",
  "blueprints.generateDownload": "render.yaml herunterladen",
  "blueprints.generateError": "Der Blueprint konnte nicht generiert werden",
  "blueprints.emptyTitle": "Du hast noch keine Blueprint-Instanzen erstellt.",
  "blueprints.emptyBody":
    "Blueprints werden automatisch registriert, sobald du eine repository-basierte render.yaml deployst. Nach dem Deployment erscheint dein Stack hier, und du kannst ihn synchronisieren oder validieren.",
  "blueprints.errorTitle": "Deine Blueprints konnten nicht geladen werden",
  "blueprints.statusActive": "Aktiv",
  "blueprints.statusInSync": "Synchron",
  "blueprints.statusSyncing": "Wird synchronisiert",
  "blueprints.statusError": "Fehler",
  "blueprints.statusPaused": "Pausiert",
  "blueprints.statusUnknown": "{status}",
  "blueprints.resourceSuffixLabel": "Suffix des Ressourcennamens",
  "blueprints.metaRepo": "Repository",
  "blueprints.metaCreated": "Erstellt",
  "blueprints.metaUpdated": "Zuletzt synchronisiert",
  "blueprints.detailsTitle": "Details",
  "blueprints.settingsNameHint": "Ein eindeutiger Name für deinen Blueprint.",
  "blueprints.settingsRequired": "Erforderlich",
  "blueprints.settingsNameTaken": "Name bereits vergeben",
  "blueprints.settingsAutoSync": "Auto-Sync",
  "blueprints.settingsAutoSyncHint":
    "Änderungen an deiner Blueprint-Datei automatisch synchronisieren? Wähle „Nein“, um Synchronisierungen manuell auszuführen.",
  "blueprints.settingsYes": "Ja",
  "blueprints.settingsNo": "Nein",
  "blueprints.settingsBranch": "Branch",
  "blueprints.settingsBranchHint":
    "Der Git-Branch, der gebaut und deployt wird.",
  "blueprints.settingsBranchNotFound":
    "Branch in diesem Repository nicht gefunden. Wähle einen anderen Branch.",
  "blueprints.settingsPath": "Blueprint-Pfad",
  "blueprints.settingsPathHint":
    "Der Pfad zur Blueprint-Datei in deinem Repository (z. B. infra/render.yaml). Standard ist render.yaml im Stammverzeichnis deines Repositorys.",
  "blueprints.settingsFileNotFound":
    "Blueprint-Datei „{path}“ im Branch „{branch}“ nicht gefunden. Prüfe, ob die Datei in diesem Branch existiert.",
  "blueprints.settingsUpdateFailed":
    "Blueprint konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "blueprints.disconnectNoSync":
    "Ressourcen werden nicht mehr automatisch aus deiner Blueprint-Datei synchronisiert.",
  "blueprints.disconnectKeeps":
    "Die Datei selbst wird nicht gelöscht. Die verwalteten Ressourcen werden nicht gelöscht. Du kannst deine Datei jederzeit später über die Blueprints-Seite wieder verbinden.",
  "blueprints.managedWarningTitle":
    "Diese Ressource wird von einem Blueprint verwaltet",
  "blueprints.managedWarningBody":
    "Damit diese Ressource nach dem Löschen nicht neu erstellt wird, entferne sie zuerst aus dem Blueprint {blueprint} oder trenne den Blueprint vollständig.",
  "blueprints.managedWarningProjectTitle":
    "Einige dieser Ressourcen werden von einem Blueprint verwaltet",
  "blueprints.managedWarningProjectBody":
    "Damit diese Ressourcen nach dem Löschen nicht neu erstellt werden, entferne sie zuerst aus dem Blueprint {blueprint} oder trenne den Blueprint vollständig.",
  "blueprints.disconnectConfirm":
    "Möchtest du deine Blueprint-Spezifikation {name} wirklich trennen?",
  "blueprints.resourcesEmpty":
    "Keine Ressourcen von diesem Blueprint verwaltet",
  "blueprints.resourcesRepoInaccessibleHeading":
    "bex kann auf das folgende Repository nicht zugreifen:",
  "blueprints.resourcesRepoInaccessibleBody":
    "Stelle sicher, dass das Repository existiert, oder verbinde deinen Git-Anbieter mit bex, falls es sich um ein privates Repository handelt.",
  "blueprints.resourcesFileProblems_one":
    "Beim Synchronisieren mit deiner Blueprint-Datei ist ein Problem aufgetreten:",
  "blueprints.resourcesFileProblems_other":
    "Beim Synchronisieren mit deiner Blueprint-Datei sind einige Probleme aufgetreten:",
  "blueprints.colBuildSourceName": "Name der Build-Quelle",
  "blueprints.colBuildSourceLatestBuild": "Letzter Build",
  "blueprints.buildSourceUnlinked": "Nicht verknüpft",
  "blueprints.buildSourcesUngrouped": "Nicht gruppiert",
  "blueprints.syncHistoryEmpty": "Noch keine Synchronisierungen.",
  "blueprints.detachPreviewTitle": "Ressourcen werden nicht mehr verwaltet",
  "blueprints.detachEstimateNote":
    "Ihre Kosten sind in der Schätzung unten nicht enthalten.",
  "blueprints.detachWarning":
    "Diese Ressourcen laufen weiter und können weiterhin Kosten verursachen. Dieser Blueprint verwaltet sie nicht mehr.",
  "blueprints.manifestTitle": "render.yaml-Manifest",
  "blueprints.plannedActions": "Geplante Änderungen",
  "blueprints.plannedManualEnvVars":
    "Diese Werte stehen nicht in der Blueprint-Datei (sync: false). Gib sie zur Genehmigung ein.",
  "blueprints.plannedManualEnvVarLabel": "{service}: {key}",
  "blueprints.plannedApprove": "Genehmigen",
  "blueprints.plannedChanged":
    "Jemand hat diesen Blueprint erneut geplant. Prüfe den neuesten Plan und genehmige ihn dann.",
  "blueprints.plannedReplanFailed":
    "Eine neue Synchronisierung konnte nicht geplant werden",
  "blueprints.syncButton": "Manuell synchronisieren",
  "blueprints.editField": "{field} bearbeiten",
  "blueprints.pathInvalid":
    "Muss ein sauberer, relativer Repository-Pfad zu einer .yaml- oder .yml-Datei sein (kein führender Schrägstrich, kein '..').",
  "blueprints.updateSuccess": "Blueprint aktualisiert",
  "blueprints.disconnectButton": "Blueprint trennen",
  "blueprints.disconnectTitle": "Blueprint trennen",
  "blueprints.disconnectAction": "Blueprint trennen",
  "blueprints.disconnectCancel": "Abbrechen",
  "blueprints.disconnectSuccess": "Blueprint getrennt",
  "blueprints.disconnectError": "Trennen fehlgeschlagen",
  "blueprints.disconnectBusy":
    "Gerade wird eine Synchronisierung angewendet — versuche das Trennen erneut, nachdem sie abgeschlossen ist",
  "blueprints.validateTitle": "Validieren",
  "blueprints.validateRun": "Validierung ausführen",
  "blueprints.validateValid":
    "Das Manifest ist gültig — keine Fehler gefunden.",
  "blueprints.validateInvalid": "Das Manifest enthält Fehler:",
  "blueprints.validateNoResult": "Noch kein Ergebnis.",
  "blueprints.stateCreated": "Wartet auf Genehmigung",
  "blueprints.stateRunning": "Läuft",
  "blueprints.stateSuccess": "Erfolgreich",
  "blueprints.createNameDescription":
    "Ein eindeutiger Name für diese Blueprint-Instanz.",
  "blueprints.createBlockedSource":
    "Wählen Sie ein Repository, um fortzufahren.",
  "blueprints.createBlockedBranch":
    "Geben Sie einen Branch ein, um fortzufahren.",
  "blueprints.createBlockedReviewing": "Blueprint-Datei wird geprüft …",
  "blueprints.createBlockedReview":
    "Beheben Sie die bei der Prüfung gefundenen Probleme, um fortzufahren.",
  "blueprints.navResources": "Ressourcen",
  "blueprints.navSyncs": "Synchronisierungen",
  "blueprints.navSettings": "Einstellungen",
  "blueprints.resourcesViewSyncs": "Zu den Synchronisierungen",
  "blueprints.syncViewDetails": "Details anzeigen",
  "blueprints.syncsLoadMore": "Mehr laden",
  "blueprints.syncsLoadMoreError":
    "Ältere Synchronisierungen konnten nicht geladen werden.",
  "blueprints.syncPageTitle": "Synchronisierung: {sha}",
  "blueprints.syncPageTitleNoCommit": "Synchronisierung",
  "blueprints.syncDocumentTitle": "Synchronisierung",
  "blueprints.syncUpToDate": "Ressourcen sind bereits auf dem neuesten Stand",
  "blueprints.syncNotFullySynced":
    "Wir konnten diese Ressourcen nicht vollständig synchronisieren.",
  "blueprints.syncNotFullySyncedBody":
    "Wenn dieser Fehler weiterhin auftritt, {support}.",
  "blueprints.syncActionsNotRecorded":
    "Diese Synchronisierung wurde erfasst, bevor Synchronisierungen ihre Aktionen speicherten, daher können sie nicht angezeigt werden.",
  "blueprints.syncActionCreate": "{kind} {name} erstellen",
  "blueprints.syncActionUpdate": "{kind} {name} aktualisieren",
  "blueprints.syncActionDetach": "{kind} {name} nicht mehr verwalten",
  "blueprints.syncActionAssociate":
    "{kind} {name} mit diesem Blueprint verknüpfen",
  "blueprints.syncActionError": "{kind} {name} kann nicht angewendet werden",
  "blueprints.syncActionDetachNote":
    "Sie läuft weiter und kann Kosten verursachen.",
  "blueprints.syncActionNotApplied": "Nicht angewendet",
  "blueprints.syncActionStateUnknown": "Status unbekannt",
  "blueprints.syncApproveFailed":
    "Diese Synchronisierung konnte nicht genehmigt werden. Versuche es erneut.",
  "blueprints.syncNotFound":
    "Diese Synchronisierung existiert nicht. Eine geplante Synchronisierung wird gelöscht, sobald ein neuerer Plan sie ersetzt oder wenn sie nicht innerhalb von 24 Stunden genehmigt wird.",
  "blueprints.syncErrorBannerTitle": "Synchronisierungsfehler",
  "blueprints.syncErrorBannerDismiss": "Schließen",
  "blueprints.syncErrorsIntro_one":
    "Beim Synchronisieren mit deinem Blueprint ist ein Problem aufgetreten:",
  "blueprints.syncErrorsIntro_other":
    "Beim Synchronisieren mit deinem Blueprint sind einige Probleme aufgetreten:",

  // --- Sync action sentences, inline file errors & scroll (w3/m719) ---
  "blueprints.syncTypeWebService": "Web-Service",
  "blueprints.syncTypePrivateService": "privater Service",
  "blueprints.syncTypeBackgroundWorker": "Background Worker",
  "blueprints.syncTypeCronJob": "Cron-Job",
  "blueprints.syncTypeStaticSite": "statische Website",
  "blueprints.syncTypeService": "Service",
  "blueprints.syncTypePostgres": "Datenbank",
  "blueprints.syncTypeBuildSource": "Build-Quelle",
  "blueprints.syncTypeEnvGroup": "Umgebungsgruppe",
  "blueprints.syncTypeEnvironment": "Umgebung",
  "blueprints.syncActionCreateWithBuildSource":
    "{resource} mit Build-Quelle {buildSource} erstellen",
  "blueprints.syncActionUpdateFieldTo":
    "{field} von {resource} auf {value} aktualisieren",
  "blueprints.syncActionUpdateField": "{field} von {resource} aktualisieren",
  "blueprints.syncActionRemoveReplica":
    "Lesereplikat {replica} aus {database} entfernen",
  "blueprints.syncActionAddReplica":
    "Lesereplikat {replica} zu {database} hinzufügen",
  "blueprints.syncActionUpdateDiskSize":
    "Datenträgergröße von {resource} von {from} GB auf {to} GB aktualisieren",
  "blueprints.syncActionEnableSetting": "{setting} für {resource} aktivieren",
  "blueprints.syncActionDisableSetting":
    "{setting} für {resource} deaktivieren",
  "blueprints.syncActionDefaultMaintenancePage":
    "Standardwartungsseite für {resource} verwenden",
  "blueprints.syncActionUpdateMaintenanceUri":
    "Wartungsmodus-URI für {resource} auf {value} aktualisieren",
  "blueprints.syncActionAddDisk":
    "Datenträger zu {resource} unter {value} hinzufügen",
  "blueprints.syncActionUpdateDisk":
    "Datenträger von {resource} unter {value} aktualisieren",
  "blueprints.syncActionAddAutoscaling":
    "Autoskalierung zu {resource} hinzufügen · {value}",
  "blueprints.syncActionUpdateAutoscaling":
    "Autoskalierung für {resource} aktualisieren · {value}",
  "blueprints.syncActionRemoveAutoscaling":
    "Autoskalierung von {resource} entfernen",
  "blueprints.syncActionAddBuildFilter":
    "Build-Filter zu {resource} hinzufügen",
  "blueprints.syncActionUpdateBuildFilter":
    "Build-Filter für {resource} aktualisieren",
  "blueprints.syncActionRemoveBuildFilter":
    "Build-Filter von {resource} entfernen",
  "blueprints.syncActionUpdateBuildSource":
    "Build-Quelle von {resource} auf {buildSource} aktualisieren",
  "blueprints.syncActionRemoveBuildSource":
    "Build-Quelle {buildSource} von {resource} entfernen",
  "blueprints.syncActionUpdateImageFromTo":
    "Image für {resource} von {from} auf {to} aktualisieren",
  "blueprints.syncActionUpdateImageTo":
    "Image für {resource} auf {to} aktualisieren",
  "blueprints.syncActionRemoveImage": "Image von {resource} entfernen",
  "blueprints.syncActionUpdateBuildFromTo":
    "Build für {resource} von {from} auf {to} aktualisieren",
  "blueprints.syncActionUpdateCommitFromTo":
    "Commit für {resource} von {from} auf den neuesten von {branch} aktualisieren",
  "blueprints.syncActionAddEnvGroup":
    "Umgebungsgruppe {group} zu {resource} hinzufügen",
  "blueprints.syncActionCreateEnvVar":
    "Umgebungsvariable mit dem Schlüssel {key} für {resource} erstellen",
  "blueprints.syncActionUpdateEnvVar":
    "Umgebungsvariable mit dem Schlüssel {key} für {resource} aktualisieren",
  "blueprints.syncActionReleaseEnvVar":
    "Verwaltung von {key} beenden und die Variable für {resource} beibehalten",
  "blueprints.syncActionPossibleEnvChanges":
    "Die Umgebungsvariablen für {resource} können sich ändern",
  "blueprints.syncActionUpdateEnvVars":
    "Umgebungsvariablen für {resource} aktualisieren",
  "blueprints.syncActionAddEnvironment":
    "{resource} zur Umgebung {to} hinzufügen",
  "blueprints.syncActionUpdateEnvironment":
    "Umgebung von {resource} von {from} auf {to} aktualisieren",
  "blueprints.syncActionRemoveEnvironment":
    "{resource} aus der Umgebung {from} entfernen",
  "blueprints.syncActionUpdateState": "{resource} auf {value} aktualisieren",
  "blueprints.syncActionRename": "{resource} von {from} in {to} umbenennen",
  "blueprints.syncSecondsValue": "{seconds} Sekunden",
  "blueprints.syncEmptyValue": "<leer>",
  "blueprints.syncSettingHighAvailability": "Hochverfügbarkeit",
  "blueprints.syncSettingStorageAutoscaling": "Speicher-Autoskalierung",
  "blueprints.syncSettingConnectionPooling": "Verbindungspooling",
  "blueprints.syncSettingSubdomain": "Standard-Subdomain",
  "blueprints.syncSettingMaintenanceMode": "Wartungsmodus",
  "blueprints.syncFieldPlan": "Tarif",
  "blueprints.syncFieldRuntime": "Laufzeit",
  "blueprints.syncFieldRepo": "Repository",
  "blueprints.syncFieldBranch": "Branch",
  "blueprints.syncFieldBuilder": "Builder",
  "blueprints.syncFieldRootDir": "Stammverzeichnis",
  "blueprints.syncFieldBuildCommand": "Build-Befehl",
  "blueprints.syncFieldStartCommand": "Startbefehl",
  "blueprints.syncFieldPreDeployCommand": "Pre-Deploy-Befehl",
  "blueprints.syncFieldDockerCommand": "Docker-Befehl",
  "blueprints.syncFieldDockerfilePath": "Dockerfile-Pfad",
  "blueprints.syncFieldDockerContext": "Basisverzeichnis",
  "blueprints.syncFieldRegistryCredential": "Registry-Zugangsdaten",
  "blueprints.syncFieldSchedule": "Zeitplan",
  "blueprints.syncFieldHealthCheckPath": "Health-Check-Pfad",
  "blueprints.syncFieldStaticPublishPath": "statischer Veröffentlichungspfad",
  "blueprints.syncFieldNumInstances": "Anzahl der Instanzen",
  "blueprints.syncFieldMaxShutdownDelay": "maximale Abschaltverzögerung",
  "blueprints.syncFieldAutoDeploy": "Auto-Deploy-Einstellung",
  "blueprints.syncFieldAutoDeployTrigger": "Auto-Deploy-Auslöser",
  "blueprints.syncFieldInitialDeployHook": "Initial-Deploy-Hook",
  "blueprints.syncFieldPostgresVersion": "Postgres-Version",
  "blueprints.syncFieldMaxmemoryPolicy": "Maxmemory-Richtlinie",
  "blueprints.syncFieldPersistenceMode": "Persistenzmodus",
  "blueprints.syncFieldDiskSize": "Datenträgergröße",
  "blueprints.syncFieldDisk": "Datenträger",
  "blueprints.syncFieldAutoscaling": "Autoskalierung",
  "blueprints.syncFieldRoutes": "Routen",
  "blueprints.syncFieldHeaders": "Header",
  "blueprints.syncFieldIpAllowList": "IP-Zulassungsliste",
  "blueprints.syncFieldDomains": "Domains",
  "blueprints.syncFieldReadReplicas": "Lesereplikate",
  "blueprints.syncFieldServiceType": "Servicetyp",
  "blueprints.syncFieldImage": "Image",
  "blueprints.syncFieldBuildSource": "Build-Quelle",
  "blueprints.syncFieldEnvironment": "Umgebung",
  "blueprints.syncFieldNetworkIsolation": "Netzwerkisolation",
  "blueprints.errorFileLineSrError": "Fehler:",
  "blueprints.errorFileRegionLabel":
    "Blueprint-Datei mit hervorgehobenen Fehlern",
  "blueprints.syncsLoadingMore": "Ältere Synchronisierungen werden geladen…",
};

export default deBlueprints;
