const deBuildSources: Record<string, string> = {
  "buildSources.pageTitle": "Build-Quellen",
  "buildSources.pageDescription":
    "Erstelle einmal aus einem Git-Repository oder Docker-Image und stelle das Artefakt für mehrere Dienste bereit.",
  "buildSources.resourceType": "Build-Quelle",
  "buildSources.newButton": "Neue Build-Quelle",
  "buildSources.backToList": "Zurück zu Build-Quellen",
  "buildSources.viewAll": "Alle anzeigen",
  "buildSources.viewBuildSources": "Build-Quellen anzeigen",
  "buildSources.emptyTitle": "Noch keine Build-Quellen",
  "buildSources.emptyDescription":
    "Erstelle eine Build-Quelle, um einen einzelnen Git-Build oder ein Docker-Image für Web Services, Private Services, Background Workers und Cron Jobs zu teilen.",
  "buildSources.refreshError":
    "Build-Quellen konnten nicht aktualisiert werden. Zwischengespeicherte Ergebnisse werden angezeigt.",
  "buildSources.searchPlaceholder":
    "Nach Name, Repository, Image oder Projekt suchen…",
  "buildSources.searchLabel": "Build-Quellen durchsuchen",
  "buildSources.resetFilters": "Filter zurücksetzen",
  "buildSources.filterKindLabel": "Nach Quelltyp filtern",
  "buildSources.filterAll": "Alle",
  "buildSources.kindGit": "Git",
  "buildSources.kindImage": "Docker-Image",
  "buildSources.noMatchesTitle": "Keine passenden Build-Quellen",
  "buildSources.noMatchesDescription":
    "Passe deine Suche an oder setze den Quelltyp-Filter zurück.",
  "buildSources.colName": "Name",
  "buildSources.colSource": "Quelle",
  "buildSources.colLinkedServices": "Verknüpfte Dienste",
  "buildSources.colProject": "Projekt",
  "buildSources.colUpdated": "Aktualisiert",
  "buildSources.copyId": "Build-Quellen-ID kopieren",
  "buildSources.copied": "Kopiert",
  "buildSources.copyError": "Kopieren fehlgeschlagen",
  "buildSources.linkedServicesCount_one": "{count} Dienst",
  "buildSources.linkedServicesCount_other": "{count} Dienste",
  "buildSources.workspaceScope": "Workspace",
  "buildSources.createTitle": "Neue Build-Quelle",
  "buildSources.createDescription":
    "Konfiguriere einen gemeinsamen Git-Build oder ein Docker-Image, aus dem mehrere Dienste bereitgestellt werden können.",
  "buildSources.createSubmit": "Build-Quelle erstellen",
  "buildSources.createSuccess": "Build-Quelle „{name}“ erstellt",
  "buildSources.createError":
    "Build-Quelle konnte nicht erstellt werden. Bitte versuche es erneut.",
  "buildSources.updateSuccess": "Build-Quelle „{name}“ aktualisiert",
  "buildSources.updateError":
    "Build-Quelle konnte nicht aktualisiert werden. Bitte versuche es erneut.",
  "buildSources.deleteSuccess": "Build-Quelle „{name}“ gelöscht",
  "buildSources.deleteError":
    "Build-Quelle konnte nicht gelöscht werden. Bitte versuche es erneut.",
  "buildSources.triggerBuildError":
    "Build konnte nicht gestartet werden. Bitte versuche es erneut.",
  "buildSources.createPermissionDenied":
    "Du benötigst Entwickler- oder Admin-Rechte in diesem Workspace, um eine Build-Quelle zu erstellen.",
  "buildSources.createBlockedSource":
    "Wähle ein Git-Repository oder Docker-Image aus, um fortzufahren.",
  "buildSources.partiallyLinkedTitle":
    "Build-Quelle mit teilweisen Dienstverknüpfungen erstellt",
  "buildSources.partiallyLinkedDescription":
    "Die Build-Quelle {id} wurde erstellt, aber nicht alle ausgewählten Dienste konnten verknüpft werden.",
  "buildSources.partiallyLinkedSucceeded": "Verknüpft: {services}",
  "buildSources.partiallyLinkedFailed": "Verknüpfung fehlgeschlagen: {service}",
  "buildSources.fieldSource": "Quelle",
  "buildSources.fieldSourceDescription":
    "Wähle ein verbundenes GitHub-Repository, eine öffentliche Git-URL oder ein bestehendes Docker-Image.",
  "buildSources.fieldName": "Name",
  "buildSources.fieldNameDescription":
    "Eindeutiger Name innerhalb dieses Workspaces.",
  "buildSources.fieldNamePlaceholder": "my-shared-api",
  "buildSources.errorNameTaken":
    "Eine Build-Quelle mit dem Namen „{name}“ existiert in diesem Workspace bereits.",
  "buildSources.errorNameRequired": "Ein Name ist erforderlich",
  "buildSources.errorBuildCommandRequired": "Ein Build-Befehl ist erforderlich",
  "buildSources.fieldProject": "Projekt",
  "buildSources.fieldProjectDescription":
    "Optional auf ein einzelnes Projekt beschränken.",
  "buildSources.fieldProjectNone": "Keines (Workspace-weit)",
  "buildSources.fieldRuntime": "Laufzeit",
  "buildSources.fieldRuntimeDescription":
    "Wähle eine native Laufzeit oder Docker.",
  "buildSources.fieldBranch": "Branch",
  "buildSources.fieldBranchDescription":
    "Der Git-Branch für den Build. Standardmäßig der Standard-Branch des Repositories.",
  "buildSources.fieldGitRegistryDescription":
    "Optionale Zugangsdaten zum Abrufen privater Basis-Images bei Docker-Builds.",
  "buildSources.fieldEnvGroups": "Umgebungsgruppen zur Build-Zeit",
  "buildSources.fieldEnvGroupsDescription":
    "Verknüpfe Workspace-weite Umgebungsgruppen für die Build-Zeit. Umgebungsgebundene Gruppen sind nicht zulässig.",
  "buildSources.fieldEnvGroupsEmpty":
    "Keine Workspace-weiten Umgebungsgruppen verfügbar.",
  "buildSources.linkServicesTitle": "Bestehende Dienste verknüpfen",
  "buildSources.linkServicesDescription":
    "Verknüpfe optional bestehende Web Services, Private Services, Background Workers oder Cron Jobs. Static Sites unterstützen keine Build-Quellen.",
  "buildSources.linkServicesEmpty":
    "Noch keine verknüpfbaren Dienste in diesem Workspace.",
  "buildSources.projectSectionTitle": "Build-Quellen",
  "buildSources.projectLoadError":
    "Build-Quellen für dieses Projekt konnten nicht geladen werden.",
  "buildSources.projectEmptyDescription":
    "Diesem Projekt sind noch keine Build-Quellen zugeordnet.",
  "buildSources.viewBuildSource": "Build-Quelle öffnen",
  "buildSources.detailTabsLabel": "Bereiche der Build-Quelle",
  "buildSources.tabBuilds": "Build-Verlauf",
  "buildSources.tabServices": "Dienste",
  "buildSources.tabEnvironment": "Umgebung",
  "buildSources.tabSettings": "Einstellungen",
  "buildSources.triggerResultSkippedTitle_one":
    "{count} verknüpfter Dienst übersprungen",
  "buildSources.triggerResultSkippedTitle_other":
    "{count} verknüpfte Dienste übersprungen",
  "buildSources.skippedReasonSuspended": "Pausiert",
  "buildSources.buildStatusSucceeded": "Erfolgreich",
  "buildSources.buildStatusFailed": "Fehlgeschlagen",
  "buildSources.buildStatusCanceled": "Abgebrochen",
  "buildSources.buildStatusInProgress": "Wird gebaut",
  "buildSources.buildStatusCreated": "In Warteschlange",
  "buildSources.buildStatusUnknown": "Unbekannt",
  "buildSources.buildsEmptyTitle": "Noch keine Builds",
  "buildSources.buildsEmptyGitDescription":
    "Löse manuell einen Build aus oder pushe auf den verfolgten Branch, um dein erstes Build-Artefakt zu erstellen.",
  "buildSources.buildsEmptyImageDescription":
    "Docker-Image-Build-Quellen zeichnen Image-Revisionen auf, sobald verknüpfte Dienste deployt werden.",
  "buildSources.buildsRefreshError":
    "Builds konnten nicht aktualisiert werden. Zwischengespeicherte Ergebnisse werden angezeigt.",
  "buildSources.buildsLoadMore": "Weitere Builds laden",
  "buildSources.colBuildId": "Build-ID",
  "buildSources.colStatus": "Zustand",
  "buildSources.colArtifact": "Commit / Image",
  "buildSources.colDuration": "Dauer",
  "buildSources.colDeploys": "Deployments",
  "buildSources.colStarted": "Gestartet",
  "buildSources.buildDeploysCount_one": "{count} Deployment",
  "buildSources.buildDeploysCount_other": "{count} Deployments",
  "buildSources.buildSkippedCount_one": "{count} übersprungen",
  "buildSources.buildSkippedCount_other": "{count} übersprungen",
  "buildSources.backToBuilds": "Zurück zum Build-Verlauf",
  "buildSources.copyBuildId": "Build-ID kopieren",
  "buildSources.buildDetailSubtitle": "Build für {name}",
  "buildSources.buildDetailRefreshError":
    "Build-Details konnten nicht aktualisiert werden. Letzter geladener Stand wird angezeigt.",
  "buildSources.factStarted": "Gestartet",
  "buildSources.factCommit": "Git-Commit",
  "buildSources.copyImageReference": "Image-Referenz kopieren",
  "buildSources.factArtifact": "Artefakt",
  "buildSources.imageBuildLogsNotice":
    "Docker-Image-Build-Quellen verwenden ein vorhandenes Image weiter und erzeugen keine Build-Logs.",
  "buildSources.servicesTabTitle": "Verknüpfte Dienste",
  "buildSources.servicesTabDescription":
    "Dienste, die mit dieser Build-Quelle verknüpft sind, deployen die von ihren Builds erzeugten Artefakte.",
  "buildSources.servicesEmptyTitle": "Keine verknüpften Dienste",
  "buildSources.servicesEmptyDescription":
    "Verknüpfe bestehende Web Services, Private Services, Background Workers oder Cron Jobs, um Builds aus dieser Quelle zu teilen.",
  "buildSources.autoDeployOn": "Auto-Deploy an",
  "buildSources.autoDeployOff": "Auto-Deploy aus",
  "buildSources.changeOrUnlinkSource": "Quelle ändern",
  "buildSources.envImageUnsupportedTitle":
    "Build-Zeit-Umgebung ist für Docker-Image-Quellen nicht verfügbar",
  "buildSources.envImageUnsupportedBody":
    "Nur Git-basierte Build-Quellen führen Builds mit Build-Zeit-Umgebungsvariablen und Secret-Dateien aus.",
  "buildSources.envSaveNote":
    "Nur speichern übernimmt Änderungen beim nächsten Build. Speichern und neu bauen startet ihn sofort.",
  "buildSources.envVarsDescription":
    "Während der Builds dieser Build-Quelle verfügbar. Änderungen gelten ab dem nächsten Build.",
  "buildSources.envVarsEmptyBody":
    "Füge eine Variable für die Builds dieser Build-Quelle hinzu.",
  "buildSources.envVarsForbiddenBody":
    "Du hast keine Berechtigung, die Umgebungsvariablen dieser Build-Quelle einzusehen.",
  "buildSources.secretFilesEmptyBody":
    "Füge eine Datei hinzu, die die Builds dieser Build-Quelle lesen können.",
  "buildSources.secretFilesForbiddenBody":
    "Du hast keine Berechtigung, die Secret-Dateien dieser Build-Quelle einzusehen.",
  "buildSources.secretFileDialogDescription":
    "Die Builds dieser Build-Quelle können diese Datei ab dem nächsten Build unter /etc/secrets lesen.",
  "buildSources.secretFileDialogDescriptionDocker":
    "Ein Docker-Build findet diese Datei ab dem nächsten Build im Root seines Build-Kontexts. Trage sie in .dockerignore ein, damit sie nicht in dein Image gelangt.",
  "buildSources.envGroupsPanelDescription":
    "Workspace-weite Umgebungsgruppen für die Build-Zeit. Änderungen gelten ab dem nächsten Build ohne Deploy.",
  "buildSources.envGroupsNoneLinked":
    "Mit dieser Build-Quelle sind keine Umgebungsgruppen verknüpft.",
  "buildSources.settingsIdentityTitle": "Identität & Bereich",
  "buildSources.settingsIdentityDescription":
    "Unveränderliche Kennungen und Geltungsbereich dieser Build-Quelle.",
  "buildSources.settingsFieldId": "Build-Quellen-ID",
  "buildSources.settingsConfigTitle": "Build-Konfiguration",
  "buildSources.settingsNoBuildNote":
    "Das Speichern der Einstellungen aktualisiert diese Build-Quelle, ohne einen Build zu starten.",
  "buildSources.settingsFieldRepoUrl": "Repository-URL",
  "buildSources.settingsInvalidRepoUrl":
    "Gib eine gültige Git-Repository-URL ein.",
  "buildSources.settingsInvalidImageUrl":
    "Gib eine gültige Docker-Image-Referenz ein.",
  "buildSources.settingsSaveButton": "Änderungen speichern",
  "buildSources.settingsSaving": "Wird gespeichert…",
  "buildSources.dangerZoneTitle": "Gefahrenzone",
  "buildSources.dangerZoneDescription":
    "Lösche diese Build-Quelle und ihre Build-Zeit-Konfiguration dauerhaft. Diese Aktion kann nicht rückgängig gemacht werden.",
  "buildSources.deleteBlockedTitle_one":
    "Trenne zuerst {count} Dienst vor dem Löschen",
  "buildSources.deleteBlockedTitle_other":
    "Trenne zuerst {count} Dienste vor dem Löschen",
  "buildSources.deleteBlockedDescription":
    "Eine Build-Quelle kann nicht gelöscht werden, solange noch Dienste darauf verweisen. Stelle zuerst jeden verknüpften Dienst auf eine andere Quelle um:",
  "buildSources.deleteButton": "Build-Quelle löschen",
  "buildSources.deleteConfirmTitle": "„{name}“ löschen?",
  "buildSources.deleteConfirmBody":
    "Dadurch werden die Build-Quelle und ihre Build-Zeit-Umgebung dauerhaft gelöscht. Build-Verlauf und Konfiguration können nicht wiederhergestellt werden.",
  "buildSources.deleteConfirmPrompt": "Gib unten {phrase} zur Bestätigung ein.",
  "buildSources.deleteConfirmButton": "Build-Quelle löschen",
  "buildSources.rebuildAndDeploy": "Neu bauen und deployen",
  "buildSources.rebuildDialogDescription":
    "bex baut den neuesten Commit von {name} einmal und deployt ihn dann auf jeden Dienst, den du auswählst.",
  "buildSources.linkedServicesLoading": "Verknüpfte Dienste werden geladen",
  "buildSources.linkedColumnBuild": "Build",
  "buildSources.linkedThisService": "Dieser Dienst",
  "buildSources.linkedBuildsBehind_one": "{count} zurück",
  "buildSources.linkedBuildsBehind_other": "{count} zurück",
  "buildSources.linkedSelectService": "Auf {name} deployen",
  "buildSources.deployResultStarting": "Wird gestartet",
  "buildSources.deployResultStarted": "Deployment gestartet",
  "buildSources.deployResultNotStarted": "Nicht gestartet",
  "buildSources.deployResultQueued": "In der Warteschlange",
  "buildSources.deployQueuedReason":
    "Für diesen Dienst läuft ein Deployment. Die Richtlinie für überlappende Deployments deines Workspaces ist „Warten“, daher startet dieses Deployment, wenn das laufende endet.",
  "buildSources.deployNotStartedSuspended":
    "Dieser Dienst ist pausiert und wurde deshalb nicht deployt.",
  "buildSources.deployNotStartedShutOff":
    "Deployments sind für diesen Dienst gerade abgeschaltet, deshalb wurde er nicht deployt.",
  "buildSources.deployNotStartedUnknown":
    "Für diesen Dienst konnte kein Deployment gestartet werden.",
  "buildSources.deployBlockedResumeService":
    "Setze diesen Dienst fort, um einen Build darauf zu deployen.",
  "buildSources.deployBlockedResumeCronJob":
    "Setze diesen Cron Job fort, um einen Build darauf zu deployen.",
  "buildSources.deployBlockedByPlatformService":
    "bex hat diesen Dienst pausiert, deshalb kann kein Build darauf deployt werden.",
  "buildSources.deployBlockedByPlatformCronJob":
    "bex hat diesen Cron Job pausiert, deshalb kann kein Build darauf deployt werden.",
  "buildSources.deployBlockedSuspendedService":
    "Dieser Dienst ist pausiert, deshalb kann kein Build darauf deployt werden.",
  "buildSources.deployBlockedSuspendedCronJob":
    "Dieser Cron Job ist pausiert, deshalb kann kein Build darauf deployt werden.",
  "buildSources.rebuildBuildError": "Der Build konnte nicht gestartet werden.",
  "buildSources.rebuildNotStarted_one":
    "{count} Deployment wurde nicht gestartet.",
  "buildSources.rebuildNotStarted_other":
    "{count} Deployments wurden nicht gestartet.",
  "buildSources.linkedServicesLoadError":
    "Die mit dieser Build-Quelle verknüpften Dienste konnten nicht geladen werden.",
  "buildSources.linkedServicesGone":
    "Diese Build-Quelle existiert nicht mehr, oder du kannst sie nicht ansehen.",
  "buildSources.rebuildSubmitNone": "Dienste deployen",
  "buildSources.rebuildSubmit_one": "{count} Dienst deployen",
  "buildSources.rebuildSubmit_other": "{count} Dienste deployen",
  "buildSources.rebuildSubmitting": "Deployments werden gestartet",
  "buildSources.rebuildStarted_one": "{count} Deployment gestartet",
  "buildSources.rebuildStarted_other": "{count} Deployments gestartet",
  "buildSources.rebuildQueued_one":
    "{count} Deployment hinter einem laufenden Deployment eingereiht",
  "buildSources.rebuildQueued_other":
    "{count} Deployments hinter laufenden Deployments eingereiht",
  "buildSources.rebuildStartedAndQueued_one":
    "{started} und {count} hinter einem laufenden Deployment eingereiht",
  "buildSources.rebuildStartedAndQueued_other":
    "{started} und {count} hinter laufenden Deployments eingereiht",
  "buildSources.rebuildStartedCount_one": "{count} Deployment gestartet",
  "buildSources.rebuildStartedCount_other": "{count} Deployments gestartet",
  "buildSources.linkServices": "Services verknüpfen",
  "buildSources.linkCapReachedTooltip":
    "Eine Build-Quelle kann höchstens {max} verknüpfte Services haben.",
  "buildSources.linkServicesModalTitle": "Services verknüpfen",
  "buildSources.linkServicesModalDescription":
    "Wähle Services aus, die mit „{name}“ verknüpft werden sollen.",
  "buildSources.linkServicesLoadError":
    "Workspace-Services konnten nicht geladen werden.",
  "buildSources.linkServicesSearchPlaceholder": "Services suchen…",
  "buildSources.linkTableSelectAll": "Alle geeigneten Services auswählen",
  "buildSources.linkTableSelectService": "{name} auswählen",
  "buildSources.linkTableService": "Service",
  "buildSources.linkTableEnvironment": "Umgebung",
  "buildSources.linkTableAutoDeploy": "Auto-Deploy",
  "buildSources.linkTableAutoDeployOn": "Ein",
  "buildSources.linkTableAutoDeployOff": "Aus",
  "buildSources.linkServicesNoEligible":
    "Keine geeigneten Services zum Verknüpfen.",
  "buildSources.linkServicesNoSearchResults": "Keine passenden Services.",
  "buildSources.linkNotSeeingService": "Fehlt ein Service? {summary}",
  "buildSources.ineligibleAlreadyLinkedThis":
    "Bereits mit dieser Build-Quelle verknüpft",
  "buildSources.ineligibleAlreadyLinkedOther":
    "Bereits mit einer anderen Build-Quelle verknüpft",
  "buildSources.ineligibleDifferentProject": "In einem anderen Projekt",
  "buildSources.ineligibleNotInProject": "In keinem Projekt",
  "buildSources.ineligibleDifferentRuntime":
    "Verwendet eine andere Laufzeitumgebung als diese Build-Quelle",
  "buildSources.ineligibleNoStartCommand": "Hat keinen Startbefehl",
  "buildSources.ineligibleStaticSite":
    "Statische Websites können nicht mit einer Build-Quelle verknüpft werden",
  "buildSources.ineligibleNoPermission":
    "Du hast keine Berechtigung, diesen Service zu ändern",
  "buildSources.linkProtectedEnvWarning":
    "Build-Quellen liegen außerhalb der Kontrollen geschützter Umgebungen. Jede Person mit Zugriff auf diese Quelle kann beeinflussen, was in {environments} bereitgestellt wird.",
  "buildSources.linkFooterDeploy_one":
    "{count} Service wird sofort bereitgestellt",
  "buildSources.linkFooterDeploy_other":
    "{count} Services werden sofort bereitgestellt",
  "buildSources.linkFooterDeployNone":
    "Kein Service wird sofort bereitgestellt",
  "buildSources.linkServicesSubmit_one": "{count} Service verknüpfen",
  "buildSources.linkServicesSubmit_other": "{count} Services verknüpfen",
  "buildSources.linkBatchLinked_one": "{count} Service verknüpft",
  "buildSources.linkBatchLinked_other": "{count} Services verknüpft",
  "buildSources.linkBatchDeploying_one": "{count} wird bereitgestellt",
  "buildSources.linkBatchDeploying_other": "{count} werden bereitgestellt",
  "buildSources.linkBatchAutoDeployOff_one":
    "{count} mit deaktiviertem Auto-Deploy",
  "buildSources.linkBatchAutoDeployOff_other":
    "{count} mit deaktiviertem Auto-Deploy",
  "buildSources.linkBatchSuspended_one": "{count} pausiert",
  "buildSources.linkBatchSuspended_other": "{count} pausiert",
  "buildSources.linkBatchFailedTitle_one":
    "{count} Service konnte nicht verknüpft werden",
  "buildSources.linkBatchFailedTitle_other":
    "{count} Services konnten nicht verknüpft werden",
  "buildSources.manualBuild": "Manueller Build",
  "buildSources.buildLatestCommit": "Neuesten Commit bauen",
  "buildSources.buildSpecificCommit": "Bestimmten Commit bauen",
  "buildSources.clearCacheAndBuild": "Build-Cache leeren und bauen",
  "buildSources.buildCommitDescription":
    "Wähle einen Commit aus einem beliebigen Branch. Wähle dann die verknüpften Dienste, auf die er deployt wird.",
  "buildSources.buildCommitClearCache": "Build-Cache leeren",
  "buildSources.buildNext": "Weiter",
  "buildSources.buildBack": "Zurück",
  "buildSources.buildCommitServicesDescription":
    "bex baut Commit {commit} von {name} einmal und deployt ihn dann auf jeden Dienst, den du auswählst.",
  "buildSources.clearCacheServicesDescription":
    "bex leert den Build-Cache, baut den neuesten Commit von {name} einmal und deployt ihn dann auf jeden Dienst, den du auswählst.",
  "buildSources.buildAndDeploySubmit_one":
    "Bauen und auf {count} Dienst deployen",
  "buildSources.buildAndDeploySubmit_other":
    "Bauen und auf {count} Dienste deployen",
  "buildSources.buildCommitSubmit": "Commit bauen",
  "buildSources.buildSubmit": "Bauen",
  "buildSources.buildSubmittingBuild": "Build wird gestartet",
  "buildSources.commitsTitle": "Commits",
  "buildSources.commitsSearchPlaceholder": "Commits durchsuchen…",
  "buildSources.commitsLoading": "Commits werden geladen",
  "buildSources.commitsLoadErrorTitle": "Commits konnten nicht geladen werden",
  "buildSources.commitsLoadErrorBody":
    "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
  "buildSources.commitsProviderErrorBody":
    "Die Commits auf {branch} konnten nicht von deinem Git-Anbieter abgerufen werden. Bitte versuche es erneut.",
  "buildSources.commitsEmptyTitle": "Keine Commits gefunden",
  "buildSources.commitsEmptyBody":
    "Die neuesten Commits auf {branch} erscheinen hier.",
  "buildSources.linkedTitle": "Verknüpfte Dienste",
  "buildSources.linkedSearchPlaceholder": "Dienste durchsuchen…",
  "buildSources.linkedColService": "Dienst",
  "buildSources.linkedColTrigger": "Auslöser",
  "buildSources.linkedColDeployed": "Deployt",
  "buildSources.linkedEmptyTitle": "Keine verknüpften Dienste",
  "buildSources.linkedEmptyBody":
    "Dienste, die diesen Build deployen, werden hier angezeigt.",
  "buildSources.linkedTriggerManual": "Manuell",
  "buildSources.linkedTriggerAutoDeploy": "Auto-Deploy",
  "buildSources.linkedTriggerApi": "API",
  "buildSources.linkedTriggerDeployHook": "Deploy Hook",
  "buildSources.linkedTriggerFirstDeploy": "Erstes Deploy",
  "buildSources.linkedTriggerRollback": "Rollback",
  "buildSources.linkedTriggerEnvUpdated": "Umgebung aktualisiert",
  "buildSources.linkedTriggerConfigUpdated": "Konfiguration aktualisiert",
  "buildSources.linkedTriggerMaintenance": "Wartung",
  "buildSources.linkedTriggerBlueprint": "Blueprint",
  "buildSources.linkedTriggerResumed": "Fortgesetzt",
  "buildSources.deployNoBuilds":
    "Diese Build-Quelle hat keine Builds zum Deployen.",
  "buildSources.deployLatestInProgress": "Der neueste Build läuft noch.",
  "buildSources.deployLatestUnavailable":
    "Der neueste Build kann nicht deployt werden. Deploye stattdessen einen bestimmten Build.",
  "buildSources.deployBuildToServiceBody":
    "Einen bestimmten Build auf {name} deployen.",
  "buildSources.deployingBuildToast": "Der Build wird auf {name} deployt.",
  "buildSources.deployingBuildView": "Deploy ansehen",
};

export default deBuildSources;
