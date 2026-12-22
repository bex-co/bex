import type { TranslationEntry } from "@/i18n";

const deBuildSources: Record<string, TranslationEntry> = {
  "buildSources.pageTitle": {
    message: "Build-Quellen",
    description: "Title of the Build Sources list page",
  },
  "buildSources.pageDescription": {
    message:
      "Erstelle einmal aus einem Git-Repository oder Docker-Image und stelle das Artefakt für mehrere Dienste bereit.",
    description: "Subtitle of the Build Sources list page",
  },
  "buildSources.resourceType": {
    message: "Build-Quelle",
    description: "Singular resource type label shown in global search results",
  },
  "buildSources.newButton": {
    message: "Neue Build-Quelle",
    description: "Primary CTA button to create a new Build Source",
  },
  "buildSources.backToList": {
    message: "Zurück zu Build-Quellen",
    description: "Back button label returning to /build-sources",
  },
  "buildSources.viewAll": {
    message: "Alle anzeigen",
    description: "Link from Project Overview Build Sources section to /build-sources",
  },
  "buildSources.viewBuildSources": {
    message: "Build-Quellen anzeigen",
    description: "Button in partial-link alert navigating to /build-sources",
  },
  "buildSources.emptyTitle": {
    message: "Noch keine Build-Quellen",
    description: "Empty state heading when the workspace has no build sources",
  },
  "buildSources.emptyDescription": {
    message:
      "Erstelle eine Build-Quelle, um einen einzelnen Git-Build oder ein Docker-Image für Web Services, Private Services, Background Workers und Cron Jobs zu teilen.",
    description: "Empty state explanation on /build-sources",
  },
  "buildSources.refreshError": {
    message:
      "Build-Quellen konnten nicht aktualisiert werden. Zwischengespeicherte Ergebnisse werden angezeigt.",
    description: "Inline error banner when a background refresh fails over cached rows",
  },
  "buildSources.searchPlaceholder": {
    message: "Nach Name, Repository, Image oder Projekt suchen…",
    description: "Placeholder for the /build-sources search input",
  },
  "buildSources.searchLabel": {
    message: "Build-Quellen durchsuchen",
    description: "Accessible label for the /build-sources search input",
  },
  "buildSources.resetFilters": {
    message: "Filter zurücksetzen",
    description: "Button to clear active search and kind filters on /build-sources",
  },
  "buildSources.filterKindLabel": {
    message: "Nach Quelltyp filtern",
    description: "Accessible label for the source-kind filter button group",
  },
  "buildSources.filterAll": {
    message: "Alle",
    description: "Filter button showing both Git and Docker image build sources",
  },
  "buildSources.kindGit": {
    message: "Git",
    description: "Source kind badge and filter label for Git-backed build sources",
  },
  "buildSources.kindImage": {
    message: "Docker-Image",
    description: "Source kind badge and filter label for Docker-image-backed build sources",
  },
  "buildSources.noMatchesTitle": {
    message: "Keine passenden Build-Quellen",
    description: "Heading when search or kind filter matches zero build sources",
  },
  "buildSources.noMatchesDescription": {
    message: "Passe deine Suche an oder setze den Quelltyp-Filter zurück.",
    description: "Body copy when search or kind filter matches zero build sources",
  },
  "buildSources.colName": {
    message: "Name",
    description: "Table column header for Build Source name",
  },
  "buildSources.colSource": {
    message: "Quelle",
    description: "Table column header for Git repo/branch or Docker image",
  },
  "buildSources.colLinkedServices": {
    message: "Verknüpfte Dienste",
    description: "Table column header for linked service count",
  },
  "buildSources.colProject": {
    message: "Projekt",
    description: "Table column header for optional project scope",
  },
  "buildSources.colUpdated": {
    message: "Aktualisiert",
    description: "Table column header for last updated timestamp",
  },
  "buildSources.copyId": {
    message: "Build-Quellen-ID kopieren",
    description: "Accessible label for copying a bds- ID",
  },
  "buildSources.copied": {
    message: "Kopiert",
    description: "Copy button confirmation tooltip",
  },
  "buildSources.copyError": {
    message: "Kopieren fehlgeschlagen",
    description: "Copy button failure tooltip",
  },
  "buildSources.linkedServicesCount_one": {
    message: "{count} Dienst",
    description: "Singular count of services linked to a build source",
  },
  "buildSources.linkedServicesCount_other": {
    message: "{count} Dienste",
    description: "Plural count of services linked to a build source",
  },
  "buildSources.workspaceScope": {
    message: "Workspace",
    description: "Label when a build source is workspace-wide (not scoped to a project)",
  },
  "buildSources.createTitle": {
    message: "Neue Build-Quelle",
    description: "Page heading of /build-sources/new",
  },
  "buildSources.createDescription": {
    message:
      "Konfiguriere einen gemeinsamen Git-Build oder ein Docker-Image, aus dem mehrere Dienste bereitgestellt werden können.",
    description: "Subtitle of /build-sources/new",
  },
  "buildSources.createSubmit": {
    message: "Build-Quelle erstellen",
    description: "Submit button label on /build-sources/new",
  },
  "buildSources.createSuccess": {
    message: 'Build-Quelle „{name}“ erstellt',
    description: "Toast shown after creating a Build Source",
  },
  "buildSources.createError": {
    message:
      "Build-Quelle konnte nicht erstellt werden. Bitte versuche es erneut.",
    description: "Fallback error toast when createBuildSource fails",
  },
  "buildSources.updateSuccess": {
    message: 'Build-Quelle „{name}“ aktualisiert',
    description: "Toast shown after updating a Build Source",
  },
  "buildSources.updateError": {
    message:
      "Build-Quelle konnte nicht aktualisiert werden. Bitte versuche es erneut.",
    description: "Fallback error toast when updateBuildSource fails",
  },
  "buildSources.deleteSuccess": {
    message: 'Build-Quelle „{name}“ gelöscht',
    description: "Toast shown after deleting a Build Source",
  },
  "buildSources.deleteError": {
    message:
      "Build-Quelle konnte nicht gelöscht werden. Bitte versuche es erneut.",
    description: "Fallback error toast when deleteBuildSource fails",
  },
  "buildSources.triggerBuildError": {
    message: "Build konnte nicht gestartet werden. Bitte versuche es erneut.",
    description: "Fallback error toast when triggerBuild fails",
  },
  "buildSources.createPermissionDenied": {
    message:
      "Du benötigst Entwickler- oder Admin-Rechte in diesem Workspace, um eine Build-Quelle zu erstellen.",
    description: "Read-only notice shown on /build-sources/new when can_create is false",
  },
  "buildSources.createBlockedSource": {
    message: "Wähle ein Git-Repository oder Docker-Image aus, um fortzufahren.",
    description: "Action bar hint while no source is selected",
  },
  "buildSources.partiallyLinkedTitle": {
    message: "Build-Quelle mit teilweisen Dienstverknüpfungen erstellt",
    description: "Alert heading when createBuildSource returns 409 BUILD_SOURCE_PARTIALLY_LINKED",
  },
  "buildSources.partiallyLinkedDescription": {
    message:
      "Die Build-Quelle {id} wurde erstellt, aber nicht alle ausgewählten Dienste konnten verknüpft werden.",
    description: "Alert summary naming the newly created bds- ID on partial link conflict",
  },
  "buildSources.partiallyLinkedSucceeded": {
    message: "Verknüpft: {services}",
    description: "List of services that were successfully linked before the conflict",
  },
  "buildSources.partiallyLinkedFailed": {
    message: "Verknüpfung fehlgeschlagen: {service}",
    description: "The service whose link failed during create",
  },
  "buildSources.fieldSource": {
    message: "Quelle",
    description: "Create form label for Git repository vs Docker image picker",
  },
  "buildSources.fieldSourceDescription": {
    message:
      "Wähle ein verbundenes GitHub-Repository, eine öffentliche Git-URL oder ein bestehendes Docker-Image.",
    description: "Help text for the source picker row on /build-sources/new",
  },
  "buildSources.fieldName": {
    message: "Name",
    description: "Create form label for Build Source name",
  },
  "buildSources.fieldNameDescription": {
    message: "Eindeutiger Name innerhalb dieses Workspaces.",
    description: "Help text for Build Source name",
  },
  "buildSources.fieldNamePlaceholder": {
    message: "my-shared-api",
    description: "Placeholder for Build Source name input",
  },
  "buildSources.errorNameTaken": {
    message:
      'Eine Build-Quelle mit dem Namen „{name}“ existiert in diesem Workspace bereits.',
    description: "Inline error when BUILD_SOURCE_NAME_TAKEN is returned",
  },
  "buildSources.fieldProject": {
    message: "Projekt",
    description: "Create form label for optional Project scope",
  },
  "buildSources.fieldProjectDescription": {
    message: "Optional auf ein einzelnes Projekt beschränken.",
    description: "Help text for optional Project selector",
  },
  "buildSources.fieldProjectNone": {
    message: "Keines (Workspace-weit)",
    description: "Option leaving the build source unscoped at workspace level",
  },
  "buildSources.fieldRuntime": {
    message: "Laufzeit",
    description: "Create form label for Git build source runtime",
  },
  "buildSources.fieldRuntimeDescription": {
    message: "Wähle eine native Laufzeit oder Docker.",
    description: "Help text for Git build source runtime selector",
  },
  "buildSources.fieldBranch": {
    message: "Branch",
    description: "Create form label for Git branch",
  },
  "buildSources.fieldBranchDescription": {
    message:
      "Der Git-Branch für den Build. Standardmäßig der Standard-Branch des Repositories.",
    description: "Help text for Git branch input",
  },
  "buildSources.fieldGitRegistryDescription": {
    message:
      "Optionale Zugangsdaten zum Abrufen privater Basis-Images bei Docker-Builds.",
    description: "Help text for registry credential on Docker Git build sources",
  },
  "buildSources.fieldEnvGroups": {
    message: "Umgebungsgruppen zur Build-Zeit",
    description: "Label for selecting workspace env groups in build-time environment",
  },
  "buildSources.fieldEnvGroupsDescription": {
    message:
      "Verknüpfe Workspace-weite Umgebungsgruppen für die Build-Zeit. Umgebungsgebundene Gruppen sind nicht zulässig.",
    description: "Help text for build-time env group checkboxes",
  },
  "buildSources.fieldEnvGroupsEmpty": {
    message: "Keine Workspace-weiten Umgebungsgruppen verfügbar.",
    description: "Empty message when no workspace-level env groups exist",
  },
  "buildSources.linkServicesTitle": {
    message: "Bestehende Dienste verknüpfen",
    description: "Section heading for optional initial serviceIds linking",
  },
  "buildSources.linkServicesDescription": {
    message:
      "Verknüpfe optional bestehende Web Services, Private Services, Background Workers oder Cron Jobs. Static Sites unterstützen keine Build-Quellen.",
    description: "Section description for optional initial serviceIds linking",
  },
  "buildSources.linkServicesEmpty": {
    message: "Noch keine verknüpfbaren Dienste in diesem Workspace.",
    description: "Empty message when workspace has no linkable services",
  },
  "buildSources.projectSectionTitle": {
    message: "Build-Quellen",
    description: "Heading of the Build Sources section on Project Overview",
  },
  "buildSources.projectLoadError": {
    message: "Build-Quellen für dieses Projekt konnten nicht geladen werden.",
    description: "Error text inside Project Overview Build Sources section",
  },
  "buildSources.projectEmptyDescription": {
    message: "Diesem Projekt sind noch keine Build-Quellen zugeordnet.",
    description: "Empty state text inside Project Overview Build Sources section",
  },
  "buildSources.viewBuildSource": {
    message: "Build-Quelle öffnen",
    description: "Button navigating to a newly created Build Source detail page",
  },
  "buildSources.detailTabsLabel": {
    message: "Bereiche der Build-Quelle",
    description: "Accessible label for the Build Source detail tab navigation",
  },
  "buildSources.tabBuilds": {
    message: "Build-Verlauf",
    description: "Tab label for Build Source build history",
  },
  "buildSources.tabServices": {
    message: "Dienste",
    description: "Tab label for Build Source linked services",
  },
  "buildSources.tabEnvironment": {
    message: "Umgebung",
    description: "Tab label for Build Source build-time environment",
  },
  "buildSources.tabSettings": {
    message: "Einstellungen",
    description: "Tab label for Build Source settings and danger zone",
  },
  "buildSources.triggerResultSkippedTitle_one": {
    message: "{count} verknüpfter Dienst übersprungen",
    description: "Singular alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.triggerResultSkippedTitle_other": {
    message: "{count} verknüpfte Dienste übersprungen",
    description: "Plural alert heading when triggerBuild returns skippedServices",
  },
  "buildSources.skippedReasonSuspended": {
    message: "Pausiert",
    description: "Badge label when a service was skipped because it is suspended",
  },
  "buildSources.buildStatusSucceeded": {
    message: "Erfolgreich",
    description: "Build status badge for succeeded builds",
  },
  "buildSources.buildStatusFailed": {
    message: "Fehlgeschlagen",
    description: "Build status badge for failed builds",
  },
  "buildSources.buildStatusCanceled": {
    message: "Abgebrochen",
    description: "Build status badge for canceled builds",
  },
  "buildSources.buildStatusInProgress": {
    message: "Wird gebaut",
    description: "Build status badge for in-progress builds",
  },
  "buildSources.buildStatusCreated": {
    message: "In Warteschlange",
    description: "Build status badge for newly queued builds",
  },
  "buildSources.buildStatusUnknown": {
    message: "Unbekannt",
    description: "Fallback build status badge",
  },
  "buildSources.buildsEmptyTitle": {
    message: "Noch keine Builds",
    description: "Empty state heading on the Builds tab",
  },
  "buildSources.buildsEmptyGitDescription": {
    message: "Löse manuell einen Build aus oder pushe auf den verfolgten Branch, um dein erstes Build-Artefakt zu erstellen.",
    description: "Empty state description on Builds tab for Git build sources",
  },
  "buildSources.buildsEmptyImageDescription": {
    message: "Docker-Image-Build-Quellen zeichnen Image-Revisionen auf, sobald verknüpfte Dienste deployt werden.",
    description: "Empty state description on Builds tab for image build sources",
  },
  "buildSources.buildsRefreshError": {
    message: "Builds konnten nicht aktualisiert werden. Zwischengespeicherte Ergebnisse werden angezeigt.",
    description: "Inline error banner when polling builds fails over cached rows",
  },
  "buildSources.buildsLoadMore": {
    message: "Weitere Builds laden",
    description: "Pagination button loading older builds",
  },
  "buildSources.colBuildId": {
    message: "Build-ID",
    description: "Table header for build ID column",
  },
  "buildSources.colStatus": {
    message: "Zustand",
    description: "Table header for build status column",
  },
  "buildSources.colArtifact": {
    message: "Commit / Image",
    description: "Table header for commit SHA or image digest column",
  },
  "buildSources.colDuration": {
    message: "Dauer",
    description: "Table header for build duration column",
  },
  "buildSources.colDeploys": {
    message: "Deployments",
    description: "Table header for fan-out deploys count column",
  },
  "buildSources.colStarted": {
    message: "Gestartet",
    description: "Table header for build start timestamp column",
  },
  "buildSources.buildDeploysCount_one": {
    message: "{count} Deployment",
    description: "Singular badge count of fan-out deploys on a build",
  },
  "buildSources.buildDeploysCount_other": {
    message: "{count} Deployments",
    description: "Plural badge count of fan-out deploys on a build",
  },
  "buildSources.buildSkippedCount_one": {
    message: "{count} übersprungen",
    description: "Singular badge count of skipped services on a build",
  },
  "buildSources.buildSkippedCount_other": {
    message: "{count} übersprungen",
    description: "Plural badge count of skipped services on a build",
  },
  "buildSources.backToBuilds": {
    message: "Zurück zum Build-Verlauf",
    description: "Back link from Build Detail to the Builds tab",
  },
  "buildSources.copyBuildId": {
    message: "Build-ID kopieren",
    description: "Accessible label for copying a bld- ID",
  },
  "buildSources.buildDetailSubtitle": {
    message: "Build für {name}",
    description: "Subtitle under the bld- ID on Build Detail",
  },
  "buildSources.buildDetailRefreshError": {
    message: "Build-Details konnten nicht aktualisiert werden. Letzter geladener Stand wird angezeigt.",
    description: "Inline error banner when build detail polling fails",
  },
  "buildSources.factStarted": {
    message: "Gestartet",
    description: "Fact label for build start timestamp",
  },
  "buildSources.factCommit": {
    message: "Git-Commit",
    description: "Fact label for build commit SHA",
  },
  "buildSources.copyImageReference": {
    message: "Image-Referenz kopieren",
    description: "Accessible name for copying the full built image reference",
  },
  "buildSources.factArtifact": {
    message: "Artefakt",
    description: "Fact label for built image reference and digest",
  },
  "buildSources.imageBuildLogsNotice": {
    message: "Docker-Image-Build-Quellen verwenden ein vorhandenes Image weiter und erzeugen keine Build-Logs.",
    description: "Notice shown on Build Detail for image-backed build sources",
  },
  "buildSources.servicesTabTitle": {
    message: "Verknüpfte Dienste",
    description: "Heading of the Linked Services tab",
  },
  "buildSources.servicesTabDescription": {
    message: "Dienste, die mit dieser Build-Quelle verknüpft sind, deployen die von ihren Builds erzeugten Artefakte.",
    description: "Description of the Linked Services tab",
  },
  "buildSources.linkExistingService": {
    message: "Bestehenden Dienst verknüpfen",
    description: "Button opening the Link Existing Service dialog",
  },
  "buildSources.servicesEmptyTitle": {
    message: "Keine verknüpften Dienste",
    description: "Empty state heading on Linked Services tab",
  },
  "buildSources.servicesEmptyDescription": {
    message: "Verknüpfe bestehende Web Services, Private Services, Background Workers oder Cron Jobs, um Builds aus dieser Quelle zu teilen.",
    description: "Empty state description on Linked Services tab",
  },
  "buildSources.autoDeployOn": {
    message: "Auto-Deploy an",
    description: "Badge indicating a linked service auto-deploys new builds",
  },
  "buildSources.autoDeployOff": {
    message: "Auto-Deploy aus",
    description: "Badge indicating a linked service requires manual deploys",
  },
  "buildSources.changeOrUnlinkSource": {
    message: "Quelle ändern",
    description: "Link to a service's settings page to switch or unlink its source",
  },
  "buildSources.linkDialogTitle": {
    message: "Bestehenden Dienst verknüpfen",
    description: "Heading of the Link Existing Service dialog",
  },
  "buildSources.linkDialogDescription": {
    message: 'Verbinde einen bestehenden Workspace-Dienst mit „{name}“. Beim Verknüpfen wird die Quelle gespeichert, ohne ein Deploy auszulösen.',
    description: "Description of the Link Existing Service dialog",
  },
  "buildSources.linkDialogNoEligible": {
    message: "Alle zulässigen Dienste in diesem Workspace sind bereits verknüpft oder noch nicht vorhanden.",
    description: "Message when no linkable unlinked services exist",
  },
  "buildSources.linkDialogServiceLabel": {
    message: "Dienst",
    description: "Select label in Link Existing Service dialog",
  },
  "buildSources.linkDialogServicePlaceholder": {
    message: "Dienst auswählen…",
    description: "Select placeholder in Link Existing Service dialog",
  },
  "buildSources.linkDialogStartCommandHint": {
    message: "Für Build-Quellen mit nativer Runtime erforderlich, damit der Dienst gestartet werden kann.",
    description: "Help text for startCommand input in Link Existing Service dialog",
  },
  "buildSources.linkDialogSubmit": {
    message: "Dienst verknüpfen",
    description: "Submit button label in Link Existing Service dialog",
  },
  "buildSources.envImageUnsupportedTitle": {
    message: "Build-Zeit-Umgebung ist für Docker-Image-Quellen nicht verfügbar",
    description: "Fallback heading if an image build source visits /environment",
  },
  "buildSources.envImageUnsupportedBody": {
    message: "Nur Git-basierte Build-Quellen führen Builds mit Build-Zeit-Umgebungsvariablen und Secret-Dateien aus.",
    description: "Fallback body if an image build source visits /environment",
  },
  "buildSources.envSaveNote": {
    message: "Nur speichern übernimmt Änderungen beim nächsten Build. Speichern und neu bauen startet ihn sofort.",
    description: "Top note on Build-time Environment tab: what its two save choices do (w1/m700)",
  },
  "buildSources.envVarsDescription": {
    message: "Während der Builds dieser Build-Quelle verfügbar. Änderungen gelten ab dem nächsten Build.",
    description: "Environment Variables card description on Build-time Environment tab",
  },
  "buildSources.envGroupsPanelDescription": {
    message: "Workspace-weite Umgebungsgruppen für die Build-Zeit. Änderungen gelten ab dem nächsten Build ohne Deploy.",
    description: "Environment Groups card description on Build-time Environment tab",
  },
  "buildSources.envGroupsNoneLinked": {
    message: "Mit dieser Build-Quelle sind keine Umgebungsgruppen verknüpft.",
    description: "Empty state when no env groups are linked to a build source",
  },
  "buildSources.settingsIdentityTitle": {
    message: "Identität & Bereich",
    description: "Heading of read-only identity card on Settings tab",
  },
  "buildSources.settingsIdentityDescription": {
    message: "Unveränderliche Kennungen und Geltungsbereich dieser Build-Quelle.",
    description: "Description of read-only identity card on Settings tab",
  },
  "buildSources.settingsFieldId": {
    message: "Build-Quellen-ID",
    description: "Label for read-only bds- ID field on Settings tab",
  },
  "buildSources.settingsConfigTitle": {
    message: "Build-Konfiguration",
    description: "Heading of editable settings card on Settings tab",
  },
  "buildSources.settingsNoBuildNote": {
    message: "Das Speichern der Einstellungen aktualisiert diese Build-Quelle, ohne einen Build zu starten.",
    description: "Inline note explaining Settings edits do not rebuild",
  },
  "buildSources.settingsFieldRepoUrl": {
    message: "Repository-URL",
    description: "Input label for Git repository URL on Settings tab",
  },
  "buildSources.settingsInvalidRepoUrl": {
    message: "Gib eine gültige Git-Repository-URL ein.",
    description: "Validation error for malformed repo URL on Settings tab",
  },
  "buildSources.settingsInvalidImageUrl": {
    message: "Gib eine gültige Docker-Image-Referenz ein.",
    description: "Validation error for malformed image URL on Settings tab",
  },
  "buildSources.settingsSaveButton": {
    message: "Änderungen speichern",
    description: "Submit button label on Settings tab",
  },
  "buildSources.settingsSaving": {
    message: "Wird gespeichert…",
    description: "Submit button label while updateBuildSource is in flight",
  },
  "buildSources.dangerZoneTitle": {
    message: "Gefahrenzone",
    description: "Heading of Delete Build Source card on Settings tab",
  },
  "buildSources.dangerZoneDescription": {
    message: "Lösche diese Build-Quelle und ihre Build-Zeit-Konfiguration dauerhaft. Diese Aktion kann nicht rückgängig gemacht werden.",
    description: "Description of Delete Build Source card",
  },
  "buildSources.deleteBlockedTitle_one": {
    message: "Trenne zuerst {count} Dienst vor dem Löschen",
    description: "Singular alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedTitle_other": {
    message: "Trenne zuerst {count} Dienste vor dem Löschen",
    description: "Plural alert heading blocking delete when services remain linked",
  },
  "buildSources.deleteBlockedDescription": {
    message: "Eine Build-Quelle kann nicht gelöscht werden, solange noch Dienste darauf verweisen. Stelle zuerst jeden verknüpften Dienst auf eine andere Quelle um:",
    description: "Explanation under delete-blocked alert",
  },
  "buildSources.deleteButton": {
    message: "Build-Quelle löschen",
    description: "Destructive button opening the delete confirmation dialog",
  },
  "buildSources.deleteConfirmTitle": {
    message: "„{name}“ löschen?",
    description: "Title of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmBody": {
    message: "Dadurch werden die Build-Quelle und ihre Build-Zeit-Umgebung dauerhaft gelöscht. Build-Verlauf und Konfiguration können nicht wiederhergestellt werden.",
    description: "Body of Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmPrompt": {
    message: "Gib unten {phrase} zur Bestätigung ein.",
    description: "Sudo command prompt inside Delete Build Source confirmation dialog",
  },
  "buildSources.deleteConfirmButton": {
    message: "Build-Quelle löschen",
    description: "Confirm action label inside Delete Build Source confirmation dialog",
  },
  "buildSources.rebuildAndDeploy": {
    message: "Neu bauen und deployen",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the dialog's title, and the button on a failed build's deploy page that opens it",
  },
  "buildSources.rebuildDialogDescription": {
    message: "bex baut den neuesten Commit von {name} einmal und deployt ihn dann auf jeden Dienst, den du auswählst.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): what the dialog does; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.linkedServicesLoading": {
    message: "Verknüpfte Dienste werden geladen",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of the linked services table while its rows load",
  },
  "buildSources.linkedColumnBuild": {
    message: "Build",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): column heading for the build each linked service runs now",
  },
  "buildSources.linkedThisService": {
    message: "Dieser Dienst",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside the name of the service whose deploy page opened the dialog",
  },
  "buildSources.linkedBuildsBehind_one": {
    message: "{count} zurück",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedBuildsBehind_other": {
    message: "{count} zurück",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): badge beside a linked service's running build, counting the Build Source's newer succeeded builds",
  },
  "buildSources.linkedSelectService": {
    message: "Auf {name} deployen",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): accessible name of a linked service's checkbox; {name} is the service's name",
  },
  "buildSources.deployResultStarting": {
    message: "Wird gestartet",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a selected service's status while the build and its deploys are being started",
  },
  "buildSources.deployResultStarted": {
    message: "Deployment gestartet",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status once its deploy was started",
  },
  "buildSources.deployResultNotStarted": {
    message: "Nicht gestartet",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): a service's status when its deploy was not started; the reason is in its tooltip",
  },
  "buildSources.deployResultQueued": {
    message: "In der Warteschlange",
    description: "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): a service's status when its deploy waits behind one in progress; the reason is in its tooltip",
  },
  "buildSources.deployQueuedReason": {
    message: "Für diesen Dienst läuft ein Deployment. Die Richtlinie für überlappende Deployments deines Workspaces ist „Warten“, daher startet dieses Deployment, wenn das laufende endet.",
    description: "Build and deploy dialogs (w41/003, Render's BuildAndDeployLinkedServices): tooltip on a queued service's status, why its deploy waits",
  },
  "buildSources.deployNotStartedSuspended": {
    message: "Dieser Dienst ist pausiert und wurde deshalb nicht deployt.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the build skipped it as suspended",
  },
  "buildSources.deployNotStartedShutOff": {
    message: "Deployments sind für diesen Dienst gerade abgeschaltet, deshalb wurde er nicht deployt.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when its deploys are shut off (Render's DEPLOYS_SHUT_OFF)",
  },
  "buildSources.deployNotStartedUnknown": {
    message: "Für diesen Dienst konnte kein Deployment gestartet werden.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): why a service's deploy did not start, when the answer gives no reason",
  },
  "buildSources.deployBlockedResumeService": {
    message: "Setze diesen Dienst fort, um einen Build darauf zu deployen.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service its owner suspended",
  },
  "buildSources.deployBlockedResumeCronJob": {
    message: "Setze diesen Cron Job fort, um einen Build darauf zu deployen.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job its owner suspended",
  },
  "buildSources.deployBlockedByPlatformService": {
    message: "bex hat diesen Dienst pausiert, deshalb kann kein Build darauf deployt werden.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a service bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedByPlatformCronJob": {
    message: "bex hat diesen Cron Job pausiert, deshalb kann kein Build darauf deployt werden.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a cron job bex suspended (billing or a crash loop)",
  },
  "buildSources.deployBlockedSuspendedService": {
    message: "Dieser Dienst ist pausiert, deshalb kann kein Build darauf deployt werden.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended service, when nothing says who suspended it",
  },
  "buildSources.deployBlockedSuspendedCronJob": {
    message: "Dieser Cron Job ist pausiert, deshalb kann kein Build darauf deployt werden.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): tooltip on the disabled checkbox of a suspended cron job, when nothing says who suspended it",
  },
  "buildSources.rebuildBuildError": {
    message: "Der Build konnte nicht gestartet werden.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the build could not be started and the server gave no reason worth showing",
  },
  "buildSources.rebuildNotStarted_one": {
    message: "{count} Deployment wurde nicht gestartet.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.rebuildNotStarted_other": {
    message: "{count} Deployments wurden nicht gestartet.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error counting the selected services whose deploy did not start",
  },
  "buildSources.linkedServicesLoadError": {
    message: "Die mit dieser Build-Quelle verknüpften Dienste konnten nicht geladen werden.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the linked services could not be read, beside Try again",
  },
  "buildSources.linkedServicesGone": {
    message: "Diese Build-Quelle existiert nicht mehr, oder du kannst sie nicht ansehen.",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): inline error when the Build Source was deleted or the member may not read it",
  },
  "buildSources.rebuildSubmitNone": {
    message: "Dienste deployen",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the disabled submit button when no service is selected",
  },
  "buildSources.rebuildSubmit_one": {
    message: "{count} Dienst deployen",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmit_other": {
    message: "{count} Dienste deployen",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button, counting the selected services whose deploy has not started",
  },
  "buildSources.rebuildSubmitting": {
    message: "Deployments werden gestartet",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): the submit button while the build and its deploys are being started",
  },
  "buildSources.rebuildStarted_one": {
    message: "{count} Deployment gestartet",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildStarted_other": {
    message: "{count} Deployments gestartet",
    description: "Rebuild and deploy dialog (w3/177, Render's Rebuild and deploy): toast after every selected service's deploy started, counting them",
  },
  "buildSources.rebuildQueued_one": {
    message: "{count} Deployment hinter einem laufenden Deployment eingereiht",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildQueued_other": {
    message: "{count} Deployments hinter laufenden Deployments eingereiht",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when every chosen deploy queued behind one in progress, counting them",
  },
  "buildSources.rebuildStartedAndQueued_one": {
    message: "{started} und {count} hinter einem laufenden Deployment eingereiht",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedAndQueued_other": {
    message: "{started} und {count} hinter laufenden Deployments eingereiht",
    description: "Build and deploy dialogs (w41/003, Render's toast): toast when some chosen deploys started and the rest queued behind one in progress; {started} is rebuildStartedCount, {count} the queued ones",
  },
  "buildSources.rebuildStartedCount_one": {
    message: "{count} Deployment gestartet",
    description: "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.rebuildStartedCount_other": {
    message: "{count} Deployments gestartet",
    description: "Build and deploy dialogs (w41/003, Render's toast): the started deploys inside rebuildStartedAndQueued, counting them; a language may carry its verb here so it agrees with the count",
  },
  "buildSources.linkServices": {
    message: "Services verknüpfen",
    description: "Button opening Render's multi-select Link services modal on the Build Source Services tab (w36/m838)",
  },
  "buildSources.linkCapReachedTooltip": {
    message: "Eine Build-Quelle kann höchstens {max} verknüpfte Services haben.",
    description: "Tooltip when a Build Source has reached Render's 150-linked-services limit",
  },
  "buildSources.linkServicesModalTitle": {
    message: "Services verknüpfen",
    description: "Heading of the Build Source Link services modal",
  },
  "buildSources.linkServicesModalDescription": {
    message: 'Wähle Services aus, die mit „{name}“ verknüpft werden sollen.',
    description: "Description of the Build Source Link services modal",
  },
  "buildSources.linkServicesLoadError": {
    message: "Workspace-Services konnten nicht geladen werden.",
    description: "Error alert when the Link services modal fails to load workspace services",
  },
  "buildSources.linkServicesSearchPlaceholder": {
    message: "Services suchen…",
    description: "Search input placeholder in the Build Source Link services modal",
  },
  "buildSources.linkServicesClearSearch": {
    message: "Suche löschen",
    description: "Accessible label for the button that clears the Link services search box",
  },
  "buildSources.linkTableSelectAll": {
    message: "Alle geeigneten Services auswählen",
    description: "Accessible label for the header checkbox in the Link services table",
  },
  "buildSources.linkTableSelectService": {
    message: "{name} auswählen",
    description: "Accessible label for a service row checkbox in the Link services table",
  },
  "buildSources.linkTableService": {
    message: "Service",
    description: "Service column header in the Link services modal table",
  },
  "buildSources.linkTableEnvironment": {
    message: "Umgebung",
    description: "Environment column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeploy": {
    message: "Auto-Deploy",
    description: "Auto-deploy column header in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOn": {
    message: "Ein",
    description: "Auto-deploy enabled badge in the Link services modal table",
  },
  "buildSources.linkTableAutoDeployOff": {
    message: "Aus",
    description: "Auto-deploy disabled badge in the Link services modal table",
  },
  "buildSources.linkServicesNoEligible": {
    message: "Keine geeigneten Services zum Verknüpfen.",
    description: "Empty state in the unsearched Link services modal when no eligible services exist",
  },
  "buildSources.linkServicesNoSearchResults": {
    message: "Keine passenden Services.",
    description: "Empty state when search matches no services in the Link services modal",
  },
  "buildSources.linkNotSeeingService": {
    message: "Fehlt ein Service? {summary}",
    description: "Summary sentence below the unsearched Link services table counting ineligible service reasons",
  },
  "buildSources.ineligibleAlreadyLinkedThis": {
    message: "Bereits mit dieser Build-Quelle verknüpft",
    description: "Ineligibility reason when a service is already linked to the current Build Source",
  },
  "buildSources.ineligibleAlreadyLinkedOther": {
    message: "Bereits mit einer anderen Build-Quelle verknüpft",
    description: "Ineligibility reason when a service is already linked to another Build Source",
  },
  "buildSources.ineligibleDifferentProject": {
    message: "In einem anderen Projekt",
    description: "Ineligibility reason when a service belongs to a different project than a project-scoped Build Source",
  },
  "buildSources.ineligibleNotInProject": {
    message: "In keinem Projekt",
    description: "Ineligibility reason when a service is not in any project while the Build Source is project-scoped",
  },
  "buildSources.ineligibleDifferentRuntime": {
    message: "Verwendet eine andere Laufzeitumgebung als diese Build-Quelle",
    description: "Ineligibility reason when a service's runtime is incompatible with the Build Source's runtime",
  },
  "buildSources.ineligibleNoStartCommand": {
    message: "Hat keinen Startbefehl",
    description: "Ineligibility reason when a service has no start command for a native Git Build Source",
  },
  "buildSources.ineligibleStaticSite": {
    message: "Statische Websites können nicht mit einer Build-Quelle verknüpft werden",
    description: "Ineligibility reason for static site services in the Link services modal",
  },
  "buildSources.ineligibleNoPermission": {
    message: "Du hast keine Berechtigung, diesen Service zu ändern",
    description: "Ineligibility reason when the caller lacks permission to modify a service (including non-Admins on a Protected Environment)",
  },
  "buildSources.linkProtectedEnvWarning": {
    message: "Build-Quellen liegen außerhalb der Kontrollen geschützter Umgebungen. Jede Person mit Zugriff auf diese Quelle kann beeinflussen, was in {environments} bereitgestellt wird.",
    description: "Inline warning banner in Link services modal when one or more selected services belong to a Protected Environment",
  },
  "buildSources.linkFooterDeploy_one": {
    message: "{count} Service wird sofort bereitgestellt",
    description: "Footer status in Link services modal when 1 selected service will deploy immediately",
  },
  "buildSources.linkFooterDeploy_other": {
    message: "{count} Services werden sofort bereitgestellt",
    description: "Footer status in Link services modal when multiple selected services will deploy immediately",
  },
  "buildSources.linkFooterDeployNone": {
    message: "Kein Service wird sofort bereitgestellt",
    description: "Footer status in Link services modal when no selected service will deploy immediately",
  },
  "buildSources.linkServicesSubmit_one": {
    message: "{count} Service verknüpfen",
    description: "Submit button label in Link services modal when 1 service is selected",
  },
  "buildSources.linkServicesSubmit_other": {
    message: "{count} Services verknüpfen",
    description: "Submit button label in Link services modal when multiple services are selected",
  },
  "buildSources.linkBatchLinked_one": {
    message: "{count} Service verknüpft",
    description: "Toast title after batch-linking 1 service to a Build Source",
  },
  "buildSources.linkBatchLinked_other": {
    message: "{count} Services verknüpft",
    description: "Toast title after batch-linking multiple services to a Build Source",
  },
  "buildSources.linkBatchDeploying_one": {
    message: "{count} wird bereitgestellt",
    description: "Batch link summary clause when 1 linked service started deploying",
  },
  "buildSources.linkBatchDeploying_other": {
    message: "{count} werden bereitgestellt",
    description: "Batch link summary clause when multiple linked services started deploying",
  },
  "buildSources.linkBatchAutoDeployOff_one": {
    message: "{count} mit deaktiviertem Auto-Deploy",
    description: "Batch link summary clause when 1 linked service has auto-deploy disabled",
  },
  "buildSources.linkBatchAutoDeployOff_other": {
    message: "{count} mit deaktiviertem Auto-Deploy",
    description: "Batch link summary clause when multiple linked services have auto-deploy disabled",
  },
  "buildSources.linkBatchSuspended_one": {
    message: "{count} pausiert",
    description: "Batch link summary clause when 1 linked service is suspended",
  },
  "buildSources.linkBatchSuspended_other": {
    message: "{count} pausiert",
    description: "Batch link summary clause when multiple linked services are suspended",
  },
  "buildSources.linkBatchFailedTitle_one": {
    message: "{count} Service konnte nicht verknüpft werden",
    description: "Inline error alert title when 1 service failed to link in a batch",
  },
  "buildSources.linkBatchFailedTitle_other": {
    message: "{count} Services konnten nicht verknüpft werden",
    description: "Inline error alert title when multiple services failed to link in a batch",
  },
  "buildSources.manualBuild": {
    message: "Manueller Build",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the menu button on a git Build Source's page",
  },
  "buildSources.buildLatestCommit": {
    message: "Neuesten Commit bauen",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry that builds the branch's latest commit at once and deploys it to the linked services with Auto-Deploy on; also the Builds tab's empty-state button",
  },
  "buildSources.buildSpecificCommit": {
    message: "Bestimmten Commit bauen",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds a chosen commit",
  },
  "buildSources.clearCacheAndBuild": {
    message: "Build-Cache leeren und bauen",
    description: "Manual Build menu (w2/m862, Render's Manual Build on a git Build Source): the entry, and the title of its dialog, that builds the latest commit without the build cache",
  },
  "buildSources.buildCommitDescription": {
    message: "Wähle einen Commit aus einem beliebigen Branch. Wähle dann die verknüpften Dienste, auf die er deployt wird.",
    description: "Build a specific commit dialog (w2/m862, Render's): the commit step's description",
  },
  "buildSources.buildCommitClearCache": {
    message: "Build-Cache leeren",
    description: "Build a specific commit dialog (w2/m862, Render's): the checkbox that builds the chosen commit without the build cache",
  },
  "buildSources.buildNext": {
    message: "Weiter",
    description: "Build a specific commit dialog (w2/m862, Render's): the button from the commit step to the linked services step",
  },
  "buildSources.buildBack": {
    message: "Zurück",
    description: "Build a specific commit dialog (w2/m862, Render's): the button from the linked services step back to the commit step",
  },
  "buildSources.buildCommitServicesDescription": {
    message: "bex baut Commit {commit} von {name} einmal und deployt ihn dann auf jeden Dienst, den du auswählst.",
    description: "Build a specific commit dialog (w2/m862, Render's): the linked services step's description; {commit} is the chosen commit's short SHA, shown as code, and {name} the Build Source's name, shown in bold",
  },
  "buildSources.clearCacheServicesDescription": {
    message: "bex leert den Build-Cache, baut den neuesten Commit von {name} einmal und deployt ihn dann auf jeden Dienst, den du auswählst.",
    description: "Clear build cache & build dialog (w2/m862, Render's): the dialog's description; {name} is the Build Source's name, shown in bold",
  },
  "buildSources.buildAndDeploySubmit_one": {
    message: "Bauen und auf {count} Dienst deployen",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildAndDeploySubmit_other": {
    message: "Bauen und auf {count} Dienste deployen",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button, counting the selected services the build deploys to",
  },
  "buildSources.buildCommitSubmit": {
    message: "Commit bauen",
    description: "Build a specific commit dialog (w2/m862, Render's): the submit button when no service is selected: the commit builds and deploys nowhere",
  },
  "buildSources.buildSubmit": {
    message: "Bauen",
    description: "Clear build cache & build dialog (w2/m862, Render's): the submit button when no service is selected: the build deploys nowhere",
  },
  "buildSources.buildSubmittingBuild": {
    message: "Build wird gestartet",
    description: "Build a specific commit and Clear build cache & build dialogs (w2/m862, Render's): the submit button while a build that deploys nowhere is starting",
  },
  "buildSources.commitsTitle": {
    message: "Commits",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the section's heading",
  },
  "buildSources.commitsSearchPlaceholder": {
    message: "Commits durchsuchen…",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): the search box's placeholder and accessible name",
  },
  "buildSources.commitsLoading": {
    message: "Commits werden geladen",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): accessible name of the loading frame",
  },
  "buildSources.commitsLoadErrorTitle": {
    message: "Commits konnten nicht geladen werden",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the commits could not be read",
  },
  "buildSources.commitsLoadErrorBody": {
    message: "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the read failed on the way to bex",
  },
  "buildSources.commitsProviderErrorBody": {
    message: "Die Commits auf {branch} konnten nicht von deinem Git-Anbieter abgerufen werden. Bitte versuche es erneut.",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the git provider gave no commits; {branch} is the source's branch",
  },
  "buildSources.commitsEmptyTitle": {
    message: "Keine Commits gefunden",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): title when the branch has no commits",
  },
  "buildSources.commitsEmptyBody": {
    message: "Die neuesten Commits auf {branch} erscheinen hier.",
    description: "Build page's Commits section (w2/m862, Render's Commits tab in a build's drawer): body when the branch has no commits; {branch} is the source's branch",
  },
  "buildSources.linkedTitle": {
    message: "Verknüpfte Dienste",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the section's heading",
  },
  "buildSources.linkedSearchPlaceholder": {
    message: "Dienste durchsuchen…",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): the search box's placeholder and accessible name; it searches the services' names and triggers",
  },
  "buildSources.linkedColService": {
    message: "Dienst",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: the service the build deployed to",
  },
  "buildSources.linkedColTrigger": {
    message: "Auslöser",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: what triggered the deploy",
  },
  "buildSources.linkedColDeployed": {
    message: "Deployt",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): column heading: when the deploy was triggered",
  },
  "buildSources.linkedEmptyTitle": {
    message: "Keine verknüpften Dienste",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): title when no service has deployed the build",
  },
  "buildSources.linkedEmptyBody": {
    message: "Dienste, die diesen Build deployen, werden hier angezeigt.",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): body when no service has deployed the build",
  },
  "buildSources.linkedTriggerManual": {
    message: "Manuell",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a person started from the dashboard",
  },
  "buildSources.linkedTriggerAutoDeploy": {
    message: "Auto-Deploy",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a new commit started (the Auto-Deploy setting's name)",
  },
  "buildSources.linkedTriggerApi": {
    message: "API",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy started through the API when its client is unknown (keep API as is)",
  },
  "buildSources.linkedTriggerDeployHook": {
    message: "Deploy Hook",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the service's deploy hook started",
  },
  "buildSources.linkedTriggerFirstDeploy": {
    message: "Erstes Deploy",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a service's first deploy",
  },
  "buildSources.linkedTriggerRollback": {
    message: "Rollback",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a rollback",
  },
  "buildSources.linkedTriggerEnvUpdated": {
    message: "Umgebung aktualisiert",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy an environment change started",
  },
  "buildSources.linkedTriggerConfigUpdated": {
    message: "Konfiguration aktualisiert",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a settings change started",
  },
  "buildSources.linkedTriggerMaintenance": {
    message: "Wartung",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy the platform started for maintenance",
  },
  "buildSources.linkedTriggerBlueprint": {
    message: "Blueprint",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy a Blueprint sync started",
  },
  "buildSources.linkedTriggerResumed": {
    message: "Fortgesetzt",
    description: "Build page's Linked Services section (w2/091, Render's Linked Services tab in a build's drawer): Trigger of a deploy resuming a suspended service started",
  },
  "buildSources.deployNoBuilds": {
    message: "Diese Build-Quelle hat keine Builds zum Deployen.",
    description: "Build Source Services tab row menu (w35/m1082, Render's bce): tooltip when the source has no builds yet",
  },
  "buildSources.deployLatestInProgress": {
    message: "Der neueste Build läuft noch.",
    description: "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build while the newest build is still running",
  },
  "buildSources.deployLatestUnavailable": {
    message: "Der neueste Build kann nicht deployt werden. Deploye stattdessen einen bestimmten Build.",
    description: "Build Source Services tab row menu (w35/m1082, Render's xce): tooltip on Deploy latest build when the newest build failed or was canceled",
  },
  "buildSources.deployBuildToServiceBody": {
    message: "Einen bestimmten Build auf {name} deployen.",
    description: "Build Source Services tab Deploy a specific build dialog (w35/m1082, Render's xle): description naming the target service {name}",
  },
  "buildSources.deployingBuildToast": {
    message: "Der Build wird auf {name} deployt.",
    description: "Build Source Services tab row menu (w35/m1082, Render's nue): success toast after deploying a build to {name}",
  },
  "buildSources.deployingBuildView": {
    message: "Deploy ansehen",
    description: "Build Source Services tab row menu (w35/m1082, Render's nue): action button on the deployingBuildToast opening the new deploy",
  },
};

export default deBuildSources;
