import type { TranslationEntry } from "@/i18n";

const deProjects: Record<string, TranslationEntry> = {
  "projects.overviewTitle": {
    message: "Übersicht",
    description: "Page title of the Overview page (workspace homepage)",
  },
  "projects.projectsHeading": {
    message: "Projekte",
    description: "Section heading above the Overview page's project grid",
  },
  "projects.ungroupedHeading": {
    message: "Nicht gruppierte Ressourcen",
    description:
      "Section heading above the Overview page's ungrouped resource table",
  },
  "projects.allResourcesHeading": {
    message: "Alle Ressourcen",
    description:
      "Heading above a project page's full resource table, below the environments section",
  },
  "projects.filterTypeLabel": {
    message: "Ressourcentyp",
    description: "Accessible label for project environment type filters",
  },
  "projects.filterAll": {
    message: "Alle",
    description: "All project environment resource types",
  },
  "projects.filterServices": {
    message: "Services",
    description: "Service resource filter",
  },
  "projects.filterDatabases": {
    message: "Datenbanken",
    description: "Database resource filter",
  },
  "projects.filterKeyValues": {
    message: "Key Values",
    description: "Key-value resource filter",
  },
  "projects.filterEnvGroups": {
    message: "Umgebungsgruppen",
    description: "Environment-group resource filter",
  },
  "projects.searchLabel": {
    message: "Ressourcen in {environment} suchen",
    description: "Accessible project environment resource-search label",
  },
  "projects.searchPlaceholder": {
    message: "Ressourcen in {environment} suchen",
    description: "Project environment resource-search placeholder",
  },
  "projects.noMatchesTitle": {
    message: "Keine passenden Ressourcen",
    description: "Project environment filtered no-results title",
  },
  "projects.noMatchesBody": {
    message: "Versuche eine andere Suche oder einen anderen Ressourcentyp.",
    description: "Project environment filtered no-results body",
  },
  "projects.eyebrow": {
    message: "Projekt",
    description: "Small uppercase label above a project page's name heading",
  },
  "projects.cardEmpty": {
    message: "Noch keine Ressourcen",
    description: "Project card status line when the project has no resources",
  },
  "projects.cardHealthy": {
    message: "Alle Ressourcen laufen",
    description: "Project card status line when every resource is healthy",
  },
  "projects.cardInProgress_one": {
    message: "{count} Ressource in Bearbeitung",
    description:
      "Project card status line when resources are provisioning or deploying without a failure (singular)",
  },
  "projects.cardInProgress_other": {
    message: "{count} Ressourcen in Bearbeitung",
    description:
      "Project card status line when resources are provisioning or deploying without a failure (plural)",
  },
  "projects.cardUnhealthy_one": {
    message: "{count} Ressource braucht Aufmerksamkeit",
    description: "Project card status line when one resource is unhealthy",
  },
  "projects.cardUnhealthy_other": {
    message: "{count} Ressourcen brauchen Aufmerksamkeit",
    description:
      "Project card status line when more than one resource is unhealthy",
  },
  "projects.newProjectCard": {
    message: "Neues Projekt erstellen",
    description:
      'The dashed "+ create project" tile at the end of the project grid',
  },
  "projects.errorTitle": {
    message: "Ressourcen konnten nicht geladen werden",
    description: "Error state heading on the unified Projects page",
  },
  "projects.errorBody": {
    message:
      "Beim Laden deiner Ressourcen ist etwas schiefgelaufen. Versuche es in Kürze erneut.",
    description: "Error state body on the unified Projects page",
  },
  "projects.emptyTitle": {
    message: "Noch keine Ressourcen",
    description: "Empty state heading on the unified Projects page",
  },
  "projects.emptyBody": {
    message:
      "Erstelle einen Service, eine Datenbank oder einen Key-Value-Store, um loszulegen.",
    description: "Empty state body on the unified Projects page",
  },
  "projects.emptyCreateService": {
    message: "Service erstellen",
    description: "Primary action of the empty Projects page (ADR075 D1)",
  },
  "projects.newButton": {
    message: "Neu",
    description: "Button that opens the new-resource menu",
  },
  "projects.newDatabase": {
    message: "Neue Datenbank",
    description: "New-resource menu item that opens the database create dialog",
  },
  "projects.newKeyValue": {
    message: "Neuer Key Value",
    description: "New-resource menu item that starts the key value create form",
  },
  "projects.colServiceName": {
    message: "Dienstname",
    description:
      "Merged resource table primary column header (Render's ServicesTable, w3/m721)",
  },
  "projects.blueprintBadge": {
    message: "Blueprint",
    description:
      "Inline badge beside Service Name when the resource is managed by a Blueprint (w3/m721)",
  },
  "projects.blueprintManagedTooltip": {
    message: "Von einem Blueprint verwaltet",
    description:
      "Tooltip for the Blueprint badge beside a Blueprint-managed resource's name (w3/m721)",
  },
  "projects.rowActionMetrics": {
    message: "Metriken",
    description:
      "Resource row menu item linking to the resource's Metrics page (w3/m721)",
  },
  "projects.rowActionSettings": {
    message: "Einstellungen",
    description:
      "Resource row menu item linking to the resource's Settings page (w3/m721)",
  },
  "projects.rowActionSuspend": {
    message: "Pausieren",
    description: "Resource row menu item that suspends the resource (w3/m721)",
  },
  "projects.rowActionResume": {
    message: "Fortsetzen",
    description: "Resource row menu item that resumes the resource (w3/m721)",
  },
  "projects.colType": {
    message: "Typ",
    description: "Merged resource table column header",
  },
  "projects.colStatus": {
    message: "Status",
    description: "Merged resource table column header",
  },
  "projects.colRuntime": {
    message: "Runtime",
    description:
      "Authoritative runtime/product column in a Project resource table",
  },
  "projects.colRegion": {
    message: "Region",
    description:
      "Explicit installation placement column in a Project resource table",
  },
  "projects.colUpdated": {
    message: "Aktualisiert",
    description:
      "Authoritative resource update-time column in a Project resource table",
  },
  "projects.colActions": {
    message: "Aktionen",
    description: "Merged resource table column header (screen-reader only)",
  },
  "projects.typeService": {
    message: "Service",
    description: "Type badge for a service row in the merged resource table",
  },
  "projects.typeDatabase": {
    message: "Datenbank",
    description: "Type badge for a database row in the merged resource table",
  },
  "projects.typeKeyValue": {
    message: "Key Value",
    description: "Type badge for a key value row in the merged resource table",
  },
  "projects.typeEnvGroup": {
    message: "Umgebungsgruppe",
    description: "Type badge for an environment-group row",
  },
  "projects.metadataNotApplicable": {
    message: "Nicht zutreffend",
    description:
      "Accessible label for a status, runtime or region cell on an environment group row, which has none of them (w4/549)",
  },
  "projects.metadataUnavailable": {
    message: "Nicht verfügbar",
    description:
      "Accessible label for an unavailable runtime, region, status, or timestamp",
  },
  "projects.selectAllVisible": {
    message: "Alle sichtbaren Ressourcen auswählen",
    description: "Accessible label for the Project table header checkbox",
  },
  "projects.selectResource": {
    message: "{name} auswählen",
    description: "Accessible label for one Project resource row checkbox",
  },
  "projects.selectedCount": {
    message: "Ausgewählt: {count}",
    description: "Bulk action toolbar selection count",
  },
  "projects.moveSelected": {
    message: "Verschieben",
    description:
      "Bulk action that moves selected resources to another Environment",
  },
  "projects.bulkResume": {
    message: "Fortsetzen",
    description:
      "Selection toolbar action that resumes every selected suspended resource (Render's bulk Resume, w4/m550)",
  },
  "projects.bulkSuspend": {
    message: "Pausieren",
    description:
      "Selection toolbar action that suspends every selected running resource (Render's bulk Suspend, w4/m550)",
  },
  "projects.bulkSuspendTitle": {
    message: "Dienste pausieren",
    description: "Title of the bulk Suspend dialog",
  },
  "projects.bulkSuspendBody": {
    message:
      "Die folgenden Dienste werden pausiert und funktionieren sofort nicht mehr. Du kannst das rückgängig machen, indem du die Dienste fortsetzt.",
    description:
      "Body of the bulk Suspend dialog, above the list of resources it suspends",
  },
  "projects.bulkSuspendConfirm": {
    message: "Dienste pausieren",
    description: "Confirm button of the bulk Suspend dialog",
  },
  "projects.bulkResumeTitle": {
    message: "Dienste fortsetzen",
    description: "Title of the bulk Resume dialog",
  },
  "projects.bulkResumeBody": {
    message: "Die folgenden Dienste werden fortgesetzt:",
    description:
      "Body of the bulk Resume dialog, above the list of resources it resumes",
  },
  "projects.bulkResumeConfirm": {
    message: "Dienste fortsetzen",
    description: "Confirm button of the bulk Resume dialog",
  },
  "projects.bulkRetry": {
    message: "Erneut versuchen",
    description:
      "Button on a bulk Suspend/Resume row whose call failed; runs that row again",
  },
  "projects.bulkRetryRow": {
    message: "{name} erneut versuchen",
    description:
      "Accessible label of a row's Retry button ({name} = the resource)",
  },
  "projects.bulkRowSuspending": {
    message: "Wird pausiert",
    description:
      "Screen-reader state of a bulk Suspend row whose call is in flight",
  },
  "projects.bulkRowSuspended": {
    message: "Pausiert",
    description: "Screen-reader state of a bulk Suspend row that succeeded",
  },
  "projects.bulkRowResuming": {
    message: "Wird fortgesetzt",
    description:
      "Screen-reader state of a bulk Resume row whose call is in flight",
  },
  "projects.bulkRowResumed": {
    message: "Fortgesetzt",
    description: "Screen-reader state of a bulk Resume row that succeeded",
  },
  "projects.bulkRowError": {
    message: "Die Anfrage ist fehlgeschlagen. Versuche es erneut.",
    description:
      "Fallback reason on a bulk Suspend/Resume row whose call failed without a server reason",
  },
  "projects.newProjectButton": {
    message: "Neues Projekt",
    description: "Button that opens the new-project dialog",
  },
  "projects.createTitle": {
    message: "Neues Projekt",
    description: "New-project dialog title",
  },
  "projects.createDescription": {
    message:
      "Fasse Services, Datenbanken und Key-Value-Stores zusammen. Jedes Projekt beginnt mit einer Umgebung.",
    description: "New-project dialog description",
  },
  "projects.fieldName": {
    message: "Name",
    description: "New-project dialog name field label",
  },
  "projects.fieldFirstEnvironment": {
    message: "Name der ersten Umgebung",
    description:
      "New-project dialog: name of the environment created with the project (w4/m264, Render parity)",
  },
  "projects.fieldNamePlaceholder": {
    message: "mein-projekt",
    description: "New-project dialog name field placeholder",
  },
  "projects.createCancel": {
    message: "Abbrechen",
    description: "New-project dialog cancel button",
  },
  "projects.createSubmit": {
    message: "Projekt erstellen",
    description: "New-project dialog submit button",
  },
  "projects.createSuccess": {
    message: "Projekt „{name}“ erstellt.",
    description: "Toast shown after a project is created",
  },
  "projects.createError": {
    message: "Projekt „{name}“ konnte nicht erstellt werden.",
    description: "Toast shown when creating a project fails",
  },
  "projects.editNameButton": {
    message: "Bearbeiten",
    description:
      "Accessible label for the project page's inline pencil-edit button, and the Settings page's Project Name \"Edit\" button",
  },
  "projects.renameFieldLabel": {
    message: "Projektname",
    description:
      'Accessible/visible label for the project rename field, on both the overview dialog and the Settings card. Deliberately more specific than projects.fieldName\'s bare "Name": these controls are identified by value alone otherwise (w4/134)',
  },
  "projects.renameTitle": {
    message: "Projekt umbenennen",
    description: "Rename-project dialog title",
  },
  "projects.renameSubmit": {
    message: "Speichern",
    description: "Rename-project dialog submit button",
  },
  "projects.renameSuccess": {
    message: "Projekt in „{name}“ umbenannt.",
    description: "Toast shown after a project is renamed",
  },
  "projects.renameRefreshFailed": {
    message:
      "Projekt in „{name}“ umbenannt, aber diese Seite konnte nicht aktualisiert werden. Versuche es erneut oder lade neu, um den gespeicherten Namen zu sehen.",
    description:
      "Warning after the rename saved but re-reading the project failed; the rename must not be retried or reported as failed (w4/m186)",
  },
  "projects.renameError": {
    message: "Projekt konnte nicht in „{name}“ umbenannt werden.",
    description: "Toast shown when renaming a project fails",
  },
  "projects.settingsTitle": {
    message: "Projekteinstellungen",
    description: "Project settings page heading",
  },
  "projects.nameCardTitle": {
    message: "Projektname",
    description: "Project settings page's name card title",
  },
  "projects.nameCardDescription": {
    message: "Ein eindeutiger Name für dein Projekt",
    description: "Project settings page's name card description",
  },
  "projects.deleteCardTitle": {
    message: "Projekt löschen",
    description: "Project settings page's danger-zone card title",
  },
  "projects.deleteCardDescription": {
    message:
      "Seine Umgebungen und alle zugehörigen Services, Datenbanken, Key-Value-Stores und nicht standardmäßigen Sandbox-Gruppen werden mit gelöscht. Seine Umgebungsgruppen werden keinem Projekt mehr zugeordnet. Diese Aktion kann nicht rückgängig gemacht werden.",
    description: "Project settings page's danger-zone card description",
  },
  "projects.deleteCardButton": {
    message: "Projekt löschen",
    description:
      "Project settings page's danger-zone card button, and the delete-confirmation dialog's confirm button",
  },
  "projects.deleteConfirmTitle": {
    message: "Projekt „{name}“ löschen?",
    description: "Delete-project confirmation dialog title",
  },
  "projects.deleteConfirmBody": {
    message:
      "Seine Umgebungen, deren Konfiguration und alle nicht standardmäßigen Sandbox-Gruppen darin werden gelöscht. Seine Umgebungsgruppen werden keinem Projekt mehr zugeordnet, aber nicht gelöscht.",
    description: "Delete-project confirmation dialog body",
  },
  "projects.deleteConfirmBodyResources": {
    message:
      "Beim Löschen dieses Projekts werden alle seine Umgebungen und deren Services, Datenbanken und Key-Value-Stores gelöscht: {resources}, sowie alle nicht standardmäßigen Sandbox-Gruppen darin. Seine Umgebungsgruppen werden keinem Projekt mehr zugeordnet, aber nicht gelöscht. Diese Aktion kann nicht rückgängig gemacht werden.",
    description:
      "Delete-project confirmation body naming every service, database and key value store it deletes, as the environment delete does (w4/m264, w6/m290, w4/542, w22/044)",
  },
  "projects.deleteSuccess": {
    message: "Projekt „{name}“ gelöscht.",
    description: "Toast shown after a project is deleted",
  },
  "projects.deleteError": {
    message: "Projekt „{name}“ konnte nicht gelöscht werden.",
    description: "Toast shown when deleting a project fails",
  },
  "projects.deleteDefaultSandboxGroupRefused": {
    message:
      "Dieses Projekt enthält die Standard-Sandbox-Gruppe. Lege zuerst eine andere Gruppe als Standard fest.",
    description:
      "Toast shown when bex-api refuses deleting a project one of whose environments contains the workspace's default sandbox group (default_sandbox_group_not_deletable; Render's words, w22/030)",
  },
  "projects.moveToProject": {
    message: "Verschieben",
    description:
      "Row menu submenu that moves a resource into one of a project's environments, or out of its project (Render's Move, w1/m764)",
  },
  "projects.moveMenuProjects": {
    message: "Projekte",
    description:
      "Heading over the projects in a row menu's Move (Render's words, w1/m764)",
  },
  "projects.moveMenuEnvironments": {
    message: "Umgebungen",
    description:
      "Heading over a project's environments in a row menu's Move (Render's words, w1/m764)",
  },
  "projects.moveMenuNoEnvironments": {
    message: "Keine Umgebungen",
    description:
      "A project with no environment to move a resource into, in a row menu's Move",
  },
  "projects.moveMenuLoading": {
    message: "Projekte werden geladen…",
    description:
      "A row menu's Move while the workspace's projects and environments load",
  },
  "projects.moveMenuUnavailable": {
    message: "Projekte konnten nicht geladen werden.",
    description:
      "A row menu's Move when the workspace's projects and environments could not be read; a Try again item follows",
  },
  "projects.editProjectName": {
    message: "Projektnamen bearbeiten",
    description:
      "Screen-reader text of the project page's name link, which opens Project Settings with the Name card editing (Render's words, w1/m682)",
  },
  "projects.addEnvironment": {
    message: "Umgebung hinzufügen",
    description:
      "The project page header's button and the card under a project's only environment that open the new-environment dialog (Render's words, w1/m682)",
  },
  "projects.environmentLimitTitle": {
    message: "Mehr Umgebungen mit {plan}",
    description:
      "Title of the paywall Add environment opens at the plan's environments per project; {plan} is the plan name (Render's words, w1/m682)",
  },
  "projects.environmentLimitBody": {
    message:
      "Mach ein Upgrade für unbegrenzte Umgebungen und alle Funktionen des {plan}-Plans.",
    description:
      "Body of the environments-per-project paywall; {plan} is the plan name (Render's words, w1/m682)",
  },
  "projects.moveMenuNoProject": {
    message: "Kein Projekt",
    description: "Fallback workspace label in OverflowMove when the workspace name is unknown (Render's words, w2/m814)",
  },
  "projects.createNewProject": {
    message: "Neues Projekt erstellen",
    description: "Action in OverflowMove Step 1 to create a new project and move selected resource(s) into it (Render's words, w2/m814)",
  },
  "projects.createNewEnvironment": {
    message: "Neue Umgebung erstellen",
    description: "Action in OverflowMove Step 2 to create a new environment and move selected resource(s) into it (Render's words, w2/m814)",
  },
  "projects.projectLimitReached": {
    message: "Projektlimit erreicht",
    description: "Disabled label replacing Create new project in OverflowMove when the workspace is at its plan's project cap (Render's words, w2/m814)",
  },
  "projects.projectLimitDescription": {
    message: "Ihr aktueller Tarif ist auf {limit} Projekte begrenzt. Führen Sie ein Upgrade durch, um mehr zu erstellen.",
    description: "Plan-limit guidance under Project limit reached in OverflowMove (Render's words, w2/m814)",
  },
  "projects.environmentLimitReached": {
    message: "Umgebungslimit erreicht",
    description: "Disabled label replacing Create new environment in OverflowMove when the project is at its plan's environment cap (Render's words, w2/m814)",
  },
  "projects.environmentLimitDescription": {
    message: "Ihr aktueller Tarif ist auf {limit} Umgebungen begrenzt. Führen Sie ein Upgrade durch, um mehr zu erstellen.",
    description: "Plan-limit guidance under Environment limit reached in OverflowMove (Render's words, w2/m814)",
  },
  "projects.moveService_one": {
    message: "Service verschieben",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation for one resource (Render's words, w2/m814)",
  },
  "projects.moveService_other": {
    message: "{count} Services verschieben",
    description: "Primary confirm button in OverflowMove and protected Build Source confirmation for multiple resources (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveTitle": {
    message: "In geschützte Umgebung verschieben",
    description: "Title of confirmation dialog before moving a Build-Source-linked service into a protected environment (w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_one": {
    message: "Der folgende Service wird in die geschützte Umgebung {environment} verschoben.",
    description: "Description of confirmation dialog for one Build-Source-linked service entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveDescription_other": {
    message: "Die folgenden Services werden in die geschützte Umgebung {environment} verschoben.",
    description: "Description of confirmation dialog for multiple Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_one": {
    message: "Dieser Service kann nicht vollständig geschützt werden, da er eine Build Source verwendet.",
    description: "Warning callout in confirmation dialog for one Build-Source-linked service entering a protected environment (Render's words, w2/m814)",
  },
  "projects.buildSourceProtectedMoveWarning_other": {
    message: "Diese Services können nicht vollständig geschützt werden, da sie eine Build Source verwenden.",
    description: "Warning callout in confirmation dialog for multiple Build-Source-linked services entering a protected environment (Render's words, w2/m814)",
  },
};

export default deProjects;
