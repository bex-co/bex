import type { TranslationEntry } from "@/i18n";

const deWorkspaces: Record<string, TranslationEntry> = {
  "workspaces.idCopied": {
    message: "Workspace-ID kopiert",
    description: "Toast after copying the workspace ID",
  },
  "workspaces.idCopyFailed": {
    message: "Workspace-ID konnte nicht kopiert werden",
    description: "Toast when copying the workspace ID fails",
  },
  "workspaces.switcherEmpty": {
    message: "Workspace auswählen",
    description: "Switcher trigger label before any workspace is selected",
  },
  "workspaces.switcherLabel": {
    message: "Workspaces",
    description: "Switcher dropdown label above the workspace list",
  },
  "workspaces.switcherBilling": {
    message: "Abrechnung",
    description: "Switcher menu item linking to /billing",
  },
  "workspaces.switcherSettings": {
    message: "Workspace-Einstellungen",
    description: "Switcher menu item linking to /workspace/settings",
  },
  "workspaces.switcherNew": {
    message: "+ Neuer Workspace",
    description: "Switcher menu item linking to /new/workspace",
  },
  "workspaces.newTitle": {
    message: "Neuer Workspace",
    description: "New-workspace page document title",
  },
  "workspaces.planPickerLabel": {
    message: "Tarif",
    description: "Accessible label for the plan-card radiogroup",
  },
  "workspaces.planHobbyName": {
    message: "Hobby",
    description: "Workspace plan card name",
  },
  "workspaces.planHobbyBilling": {
    message: "$0/Monat",
    description:
      "Workspace plan card billing label (pricing.yaml hobby usdPerMonth)",
  },
  "workspaces.planHobbyDescription": {
    message: "Für Einzelpersonen zum Einstieg.",
    description: "Workspace plan card one-line pitch",
  },
  "workspaces.planHobbyBulletMembers": {
    message: "1 Mitglied",
    description: "Hobby plan LimitsFor.MaxMembers bullet",
  },
  "workspaces.planHobbyBulletServices": {
    message: "Bis zu 25 Services",
    description: "Hobby plan LimitsFor.MaxServices bullet",
  },
  "workspaces.planHobbyBulletWorkspaces": {
    message: "5 Hobby-Workspaces pro Nutzer",
    description: "Hobby plan LimitsFor.MaxWorkspacesPerUser bullet",
  },
  "workspaces.planProName": {
    message: "Pro",
    description: "Workspace plan card name",
  },
  "workspaces.planProBilling": {
    message: "$17.50/Monat",
    description:
      "Workspace plan card billing label (pricing.yaml pro usdPerMonth)",
  },
  "workspaces.planProDescription": {
    message: "Für kleine Teams, die gemeinsam ausliefern.",
    description: "Workspace plan card one-line pitch",
  },
  "workspaces.planProBulletMembers": {
    message: "Unbegrenzt viele Mitglieder",
    description: "Pro plan unlimited MaxMembers bullet",
  },
  "workspaces.planProBulletServices": {
    message: "Unbegrenzt viele Services",
    description: "Pro plan unlimited MaxServices bullet",
  },
  "workspaces.planScaleName": {
    message: "Scale",
    description: "Workspace plan card name",
  },
  "workspaces.planScaleBilling": {
    message: "$349.30/Monat pro Organisation",
    description:
      "Workspace plan card billing label (pricing.yaml scale usdPerMonth, per: organization; w7/m464)",
  },
  "workspaces.planScaleDescription": {
    message: "Für wachsende Teams, die zusätzliche Rollen brauchen.",
    description: "Workspace plan card one-line pitch",
  },
  "workspaces.planScaleBulletMembers": {
    message: "Unbegrenzt viele Mitglieder",
    description: "Scale plan unlimited MaxMembers bullet",
  },
  "workspaces.planScaleBulletServices": {
    message: "Unbegrenzt viele Services",
    description: "Scale plan unlimited MaxServices bullet",
  },
  "workspaces.planScaleBulletRoles": {
    message: "Zusätzliche Rollen (Contributor, Betrachter, Abrechnung)",
    description: "Scale plan AllowedRoles beyond Pro bullet",
  },
  "workspaces.planEnterpriseName": {
    message: "Enterprise",
    description: "Workspace plan card name",
  },
  "workspaces.planEnterpriseBilling": {
    message: "Individuelle Konditionen pro Organisation",
    description:
      "Workspace plan card billing label: Enterprise is charged once per organization like Scale (w7/m464)",
  },
  "workspaces.planEnterpriseDescription": {
    message: "Individuelle Limits und Support.",
    description: "Workspace plan card one-line pitch",
  },
  "workspaces.planEnterpriseBulletLimits": {
    message: "Individuelle Limits",
    description: "Enterprise plan custom-limits bullet",
  },
  "workspaces.planEnterpriseBulletSupport": {
    message: "Individueller Support",
    description: "Enterprise plan custom-support bullet",
  },
  "workspaces.planSelect": {
    message: "Tarif auswählen",
    description: "Unselected plan card action label",
  },
  "workspaces.planSelected": {
    message: "Tarif ausgewählt",
    description: "Selected plan card action label",
  },
  "workspaces.planUsageBillingNote": {
    message:
      "Die Nutzung von Services und Datastores wird separat nach Ressourcenstufe abgerechnet.",
    description: "Billing note below the workspace plan picker",
  },
  "workspaces.createTitle": {
    message: "Workspace erstellen",
    description: "/new/workspace page heading",
  },
  "workspaces.createDescription": {
    message: "Wähle Details, Rechnungskontakt, Tarif und Zahlungsmethode.",
    description: "/new/workspace page subtitle",
  },
  "workspaces.detailsTitle": {
    message: "Workspace-Details",
    description: "/new/workspace details section heading",
  },
  "workspaces.billingEmail": {
    message: "Abrechnungs-E-Mail",
    description: "/new/workspace billing email label",
  },
  "workspaces.billingEmailHelp": {
    message:
      "Belege und Abrechnungshinweise für diesen Workspace gehen hierhin.",
    description: "Editable paid-plan billing email help",
  },
  "workspaces.billingEmailHobbyHelp": {
    message:
      "Bei Hobby-Workspaces ist die Abrechnungs-E-Mail deine Konto-E-Mail.",
    description: "Read-only Hobby billing email help",
  },
  "workspaces.billingEmailError": {
    message: "Gib eine gültige Abrechnungs-E-Mail ein.",
    description: "Billing email validation error",
  },
  "workspaces.fieldSlug": {
    message: "Workspace-Slug",
    description: "/new/workspace slug field label",
  },
  "workspaces.fieldSlugHelp": {
    message:
      "Ein eindeutiger Schlüssel für CLI und API. Kleinbuchstaben, Ziffern und Bindestriche, 1–30 Zeichen.",
    description: "/new/workspace slug helper text",
  },
  "workspaces.fieldSlugError": {
    message:
      "Nur Kleinbuchstaben, Ziffern und Bindestriche, 1-30 Zeichen, kein Bindestrich am Anfang oder Ende.",
    description: "Workspace slug validation error",
  },
  "workspaces.paymentTitle": {
    message: "Zahlungsmethode",
    description: "/new/workspace payment panel heading",
  },
  "workspaces.paymentDescription": {
    message:
      "Die Abrechnung ist für jeden Workspace eigenständig. Diese Zahlungsmethode gehört nur zum neuen Workspace.",
    description: "/new/workspace workspace-specific payment copy",
  },
  "workspaces.paymentRequired": {
    message: "Für diesen Workspace ist eine Zahlungsmethode erforderlich.",
    description: "Required payment policy copy",
  },
  "workspaces.paymentOptional": {
    message: "Füge jetzt eine Zahlungsmethode hinzu oder fahre ohne fort.",
    description: "Optional payment policy copy",
  },
  "workspaces.paymentSelfHosted": {
    message:
      "Der Zahlungseinzug ist in dieser selbst gehosteten Installation deaktiviert.",
    description: "Billing-off create-flow copy",
  },
  "workspaces.paymentAdd": {
    message: "Zahlungsmethode hinzufügen",
    description: "Open Payment Element action",
  },
  "workspaces.paymentSave": {
    message: "Zahlungsmethode speichern",
    description: "Confirm SetupIntent action",
  },
  "workspaces.paymentAdded": {
    message: "Zahlungsmethode für diesen Workspace verifiziert.",
    description: "Successful payment setup state",
  },
  "workspaces.paymentError": {
    message:
      "Diese Zahlungsmethode konnte nicht verifiziert werden. Versuche es erneut.",
    description: "Payment Element fallback error",
  },
  "workspaces.fieldName": {
    message: "Name",
    description: "Workspace name field label (shared by create + settings)",
  },
  "workspaces.fieldDisplayNamePlaceholder": {
    message: "z. B. Acme Staging",
    description: "/new/workspace freeform name placeholder",
  },
  "workspaces.fieldNamePlaceholder": {
    message: "z. B. acme-staging",
    description: "Workspace name field placeholder",
  },
  "workspaces.fieldNameError": {
    message: "Gib einen Namen mit 1–100 Zeichen ohne Zeilenumbrüche ein.",
    description: "Workspace name validation error",
  },
  "workspaces.fieldPlan": {
    message: "Tarif",
    description: "Workspace plan field label (create picker + settings badge)",
  },
  "workspaces.createErrorTitle": {
    message: "Workspace konnte nicht erstellt werden",
    description: "/new/workspace inline error alert title",
  },
  "workspaces.createCancel": {
    message: "Abbrechen",
    description: "/new/workspace cancel button",
  },
  "workspaces.createCancelError": {
    message:
      "Das Erstellen des Workspace konnte nicht abgebrochen werden. Versuche es erneut.",
    description:
      "/new/workspace toast when cancelling the pending creation fails",
  },
  "workspaces.createSubmit": {
    message: "Workspace erstellen",
    description: "/new/workspace submit button",
  },
  "workspaces.createSuccess": {
    message: "{name} erstellt",
    description: "Toast on a successful workspace create",
  },
  "workspaces.createError": {
    message: "Der Workspace konnte nicht erstellt werden",
    description: "Fallback toast/inline message on a failed create",
  },
  "workspaces.creationLoadError": {
    message:
      "Die Workspace-Einrichtung konnte nicht geladen werden. Lade die Seite neu und versuche es erneut.",
    description:
      "Inline message when the workspace-creation plan policy or a resumed setup attempt fails to load",
  },
  "workspaces.settingsTitle": {
    message: "Workspace-Einstellungen",
    description: "Workspace settings page and card title",
  },
  "workspaces.settingsDescription": {
    message:
      "Benenne diesen Workspace um oder sieh dir seinen Tarif und seine Metadaten an.",
    description: "Workspace settings card description",
  },
  "workspaces.settingsEmpty": {
    message: "Kein Workspace ausgewählt.",
    description: "Workspace settings page empty state",
  },
  "workspaces.settingsNavigation": {
    message: "Einstellungsbereiche",
    description:
      "Accessible label for the workspace settings section navigation",
  },
  "workspaces.fieldEmail": {
    message: "E-Mail",
    description: "Workspace email field label (w39/m6)",
  },
  "workspaces.fieldEmailHelp": {
    message:
      "E-Mail-Adresse für Neuigkeiten zum Workspace, z. B. Systembenachrichtigungen.",
    description: "Help under the workspace email field, in Render's words",
  },
  "workspaces.fieldEmailVerified": {
    message:
      "Benachrichtigungen erreichen eine Adresse erst, wenn ein bex-Konto sie bestätigt hat.",
    description:
      "After the workspace email help: bex mails only verified addresses",
  },
  "workspaces.emailNoPermission": {
    message:
      "Nur Workspace-Admins können die E-Mail-Adresse des Workspace ändern.",
    description:
      "Why the workspace email is disabled for a member who is not an admin",
  },
  "workspaces.emailSaved": {
    message: "E-Mail-Adresse des Workspace ist jetzt {email}",
    description:
      "Toast after the workspace email was saved; {email} is the address",
  },
  "workspaces.emailError": {
    message: "Die E-Mail-Adresse des Workspace konnte nicht geändert werden",
    description: "Fallback when the workspace email could not be saved",
  },
  "workspaces.emailUnreadable": {
    message: "Die E-Mail-Adresse des Workspace konnte nicht geladen werden.",
    description: "Shown when the workspace email could not be read",
  },
  "workspaces.renameSubmit": {
    message: "Speichern",
    description: "Workspace rename form submit button",
  },
  "workspaces.renameErrorTitle": {
    message: "Workspace konnte nicht umbenannt werden",
    description: "Workspace rename inline error alert title",
  },
  "workspaces.renameSuccess": {
    message: "Umbenannt in {name}",
    description: "Toast on a successful rename",
  },
  "workspaces.renameError": {
    message: "Der Workspace konnte nicht umbenannt werden",
    description: "Fallback toast/inline message on a failed rename",
  },
  "workspaces.fieldId": {
    message: "Workspace-ID",
    description: "Workspace settings metadata field label",
  },
  "workspaces.fieldCreatedAt": {
    message: "Erstellt",
    description: "Workspace settings metadata field label",
  },
  "workspaces.dangerZoneTitle": {
    message: "Gefahrenzone",
    description: "Workspace settings delete section title",
  },
  "workspaces.dangerZoneDescription": {
    message:
      "Dadurch werden alle Ressourcen und Daten deines Workspace gelöscht. Alle Services, Datastores und Umgebungsvariablen gehen verloren. Das kann nicht rückgängig gemacht werden.",
    description: "Workspace settings delete section description",
  },
  "workspaces.deleteConfirmLabel": {
    message: "Gib zur Bestätigung unten {phrase} ein.",
    description:
      "Body prompt naming the exact 'sudo delete workspace <name>' phrase (rendered bold by SudoCommandField)",
  },
  "workspaces.deleteErrorTitle": {
    message: "Workspace konnte nicht gelöscht werden",
    description: "Delete danger-zone inline error alert title",
  },
  "workspaces.deleteSubmit": {
    message: "Workspace löschen",
    description: "Delete danger-zone submit button",
  },
  "workspaces.deleteNoPermission": {
    message: "Nur Workspace-Admins können diesen Workspace löschen.",
    description:
      "Tooltip on Delete Workspace for a member who is not an admin (w10/074)",
  },
  "workspaces.deletePrimaryWorkspace": {
    message:
      "Du kannst den primären Workspace deiner Organisation nicht löschen. Bitte führe zuerst ein Downgrade durch.",
    description:
      "Tooltip on Delete Workspace for an organization's primary workspace (Render's words, w10/074)",
  },
  "workspaces.deleteOnlyWorkspace": {
    message:
      "Du kannst deinen einzigen Workspace nicht löschen. Wenn du dein Konto löschen möchtest, gehe zu deinen Kontoeinstellungen.",
    description:
      "Tooltip on Delete Workspace for the caller's only workspace on Hobby (Render's words, w10/074)",
  },
  "workspaces.deleteSuccess": {
    message: "{name} gelöscht",
    description: "Toast on a successful delete",
  },
  "workspaces.deleteError": {
    message: "Der Workspace konnte nicht gelöscht werden",
    description: "Fallback toast/inline message on a failed delete",
  },
  "workspaces.changePlanTrigger": {
    message: "Tarif ändern",
    description:
      "Plan link on Workspace Settings, the plan gates and the webhooks gate, opening Render's plan page (w3/m708)",
  },
  "workspaces.generalTitle": {
    message: "Allgemein",
    description: "Title of the general card on the workspace settings page",
  },
  "workspaces.networkAccessTitle": {
    message: "Netzwerkzugriff",
    description:
      "Title and document title of the Network Access page (/network-access, Render's NetworkAccess, w3/155)",
  },
  "workspaces.networkAccessDescription": {
    message:
      "Verwalten Sie den Netzwerkzugriff für Ihre auf bex gehostete Infrastruktur.",
    description:
      "Subtitle of the Network Access page (/network-access, Render's NetworkAccess, w3/155)",
  },
  "workspaces.networkAccessReadDocs": {
    message: "Dokumentation lesen",
    description:
      "Documentation link label in the Network Access page header (/network-access, Render's NetworkAccess, w3/155)",
  },
  "workspaces.ipRulesTitle": {
    message: "Eingehende IP-Regeln",
    description:
      "Workspace Settings → Inbound IP Rules card title and section link (w9/m388)",
  },
  "workspaces.ipRulesDescription": {
    message:
      "Lege fest, welche IP-Adressen jeden Web Service, jede Static Site, jede Postgres-Datenbank und jede Key-Value-Instanz in diesem Workspace erreichen können. Diese Regeln gelten zusätzlich zu den Umgebungs- und Service-Regeln, daher muss eine Quelle auf jeder Ebene erlaubt sein. Private Services, Background Worker und Cron Jobs sind nicht betroffen.",
    description:
      "Inbound IP Rules card description: scope and layering of workspace rules (Render's workspace-level inbound IP rules, w9/m388)",
  },
  "workspaces.ipRulesHint": {
    message:
      "Gib einen CIDR-Block ein (z. B. 203.0.113.0/24) und drücke auf Quelle hinzufügen. Ohne Regeln wird gesamter eingehender Traffic blockiert; 0.0.0.0/0 und ::/0 erlauben jede IPv4- und IPv6-Quelle.",
    description: "Hint above the editable workspace inbound IP rules (w9/m388)",
  },
  "workspaces.ipRulesBlocked": {
    message:
      "Keine Regeln: Gesamter eingehender Traffic zu den Services und Datastores dieses Workspace wird blockiert. Füge 0.0.0.0/0 und ::/0 hinzu, um alle Quellen zu erlauben.",
    description:
      "Warning shown when the workspace rule list is empty (deny-all), saved or about to be saved (w9/m388)",
  },
  "workspaces.ipRulesOpen": {
    message: "Offen für alle Quell-IPs",
    description:
      "Shown in the read-only view when the workspace rules restrict nothing (Render's allow-all default, w9/m388)",
  },
  "workspaces.ipRulesScalePlanOnly": {
    message:
      "Eingehende IP-Regeln für einen Workspace erfordern den Tarif Scale oder höher. Bereits festgelegte Regeln bleiben aktiv und können auf „alles erlauben“ zurückgesetzt werden.",
    description:
      "Notice replacing the editable workspace rules below the Scale plan (w9/m388)",
  },
  "workspaces.ipRulesAdminOnly": {
    message: "Nur Workspace-Admins können diese Regeln ändern.",
    description:
      "Notice for a member who cannot edit the workspace inbound IP rules, and the forbidden-save explanation (w9/m388)",
  },
  "workspaces.ipRulesPlanRefused": {
    message:
      "Der Tarif dieses Workspace enthält keine eingehenden IP-Regeln. Upgrade auf Scale oder höher, um Traffic einzuschränken; du kannst die Regeln jederzeit auf „alles erlauben“ zurücksetzen.",
    description:
      "Inline explanation when bex-api refuses a workspace rule change with PLAN_FEATURE_REQUIRED (w9/m388)",
  },
  "workspaces.ipRulesUnreadable": {
    message:
      "Die eingehenden IP-Regeln dieses Workspace konnten nicht geladen werden.",
    description:
      "Shown in place of the rules when the workspace inbound IP rules read fails (w9/m388)",
  },
  "workspaces.ipRulesResetAllowAll": {
    message: "Auf „alles erlauben“ zurücksetzen",
    description:
      "Button replacing the workspace inbound IP rules with the allow-all pair below the Scale plan (w9/m388)",
  },
  "workspaces.ipRulesCIDR": {
    message: "Neuer CIDR-Block",
    description:
      "Accessible label for the add-row CIDR input of the workspace inbound IP rules",
  },
  "workspaces.ipRulesCIDRRule": {
    message: "CIDR-Block für Regel {number}",
    description:
      "Accessible label for an existing workspace inbound IP rule CIDR",
  },
  "workspaces.ipRulesDescriptionLabel": {
    message: "Beschreibung der neuen Regel",
    description:
      "Accessible label for the add-row description input of the workspace inbound IP rules",
  },
  "workspaces.ipRulesDescriptionRule": {
    message: "Beschreibung für Regel {number}",
    description:
      "Accessible label for an existing workspace inbound IP rule description",
  },
  "workspaces.ipRulesDescriptionPlaceholder": {
    message: "Beschreibung (optional)",
    description: "Placeholder for a workspace inbound IP rule description",
  },
  "workspaces.ipRulesAdd": {
    message: "Quelle hinzufügen",
    description: "Button adding a CIDR to the draft workspace inbound IP rules",
  },
  "workspaces.ipRulesCancel": {
    message: "Abbrechen",
    description:
      "Button discarding unsaved changes to the workspace inbound IP rules",
  },
  "workspaces.ipRulesSave": {
    message: "Regeln speichern",
    description:
      "Button saving the workspace inbound IP rules (setWorkspaceIPAllowList)",
  },
  "workspaces.ipRulesInvalid": {
    message: "Gib eindeutige, gültige IPv4- oder IPv6-CIDR-Blöcke ein.",
    description:
      "Inline validation when a workspace rule block is not a unique, valid CIDR",
  },
  "workspaces.ipRulesRemove": {
    message: "{cidr} entfernen",
    description:
      "Accessible label for a workspace inbound IP rule remove button",
  },
  "workspaces.ipRulesMoveUp": {
    message: "{cidr} nach oben verschieben",
    description: "Accessible label to move a workspace inbound IP rule earlier",
  },
  "workspaces.ipRulesMoveDown": {
    message: "{cidr} nach unten verschieben",
    description: "Accessible label to move a workspace inbound IP rule later",
  },
  "workspaces.ipRulesSaved": {
    message: "Eingehende IP-Regeln gespeichert",
    description: "Toast after setWorkspaceIPAllowList succeeds (w9/m388)",
  },
  "workspaces.ipRulesSaveErrorTitle": {
    message: "Eingehende IP-Regeln konnten nicht gespeichert werden",
    description:
      "Title of the inline alert when a workspace rule change is refused (w9/m388)",
  },
  "workspaces.ipRulesSaveError": {
    message:
      "Die eingehenden IP-Regeln konnten nicht gespeichert werden. Bitte versuche es erneut.",
    description:
      "Fallback inline message when a workspace rule change fails without a server reason (w9/m388)",
  },
  "workspaces.twoFactorTitle": {
    message: "Zwei-Faktor-Authentifizierung",
    description:
      "Title of the two-factor card on the workspace settings page, and its quick-nav label (w22/m402)",
  },
  "workspaces.twoFactorDescription": {
    message:
      "Mitglieder ohne Zwei-Faktor-Authentifizierung (2FA) können nicht auf die Ressourcen oder Einstellungen dieses Workspace zugreifen, bis sie sie aktivieren. Ihre API-Schlüssel und SSH-Schlüssel sind bis dahin ebenfalls gesperrt.",
    description:
      "Description under the two-factor card title; follows Render's login-settings wording",
  },
  "workspaces.twoFactorSwitchLabel": {
    message: "Zwei-Faktor-Authentifizierung (2FA) erzwingen",
    description:
      "Label of the switch that requires 2FA of every member (Render's control name)",
  },
  "workspaces.loginRequirementStatusRequired": {
    message: "Erforderlich",
    description:
      "Read-only status shown to a non-admin when the workspace requires 2FA",
  },
  "workspaces.loginRequirementStatusNotRequired": {
    message: "Nicht erforderlich",
    description:
      "Read-only status shown to a non-admin when the workspace does not require 2FA",
  },
  "workspaces.loginRequirementAdminOnly": {
    message: "Nur Workspace-Admins können diese Einstellung ändern.",
    description: "Hint shown to a non-admin in place of the switch",
  },
  "workspaces.twoFactorProPlanOnly": {
    message:
      "Das Erzwingen der Zwei-Faktor-Authentifizierung erfordert den Tarif Pro oder höher. Ein Workspace, der sie bereits erzwingt, behält sie, bis ein Admin sie ausschaltet.",
    description:
      "Notice on the two-factor card below the Pro plan, and the refusal for code PLAN_FEATURE_REQUIRED (Render's plan table, w7/070)",
  },
  "workspaces.twoFactorErrorTitle": {
    message: "Die Zwei-Faktor-Einstellung konnte nicht geändert werden",
    description: "Title of the inline error when the 2FA switch is refused",
  },
  "workspaces.twoFactorError": {
    message:
      "Die Zwei-Faktor-Einstellung konnte nicht geändert werden. Versuche es erneut.",
    description:
      "Generic message when the 2FA switch fails without a recognised code",
  },
  "workspaces.twoFactorUnenforceError": {
    message:
      "Das tut uns leid. Wir konnten die erzwungene Zwei-Faktor-Authentifizierung für dieses Team nicht aufheben. Erneut versuchen?",
    description:
      "Error toast, up until dismissed, when turning the 2FA requirement off fails (Render's wording, w1/216)",
  },
  "workspaces.twoFactorErrorUnavailable": {
    message:
      "Die Erzwingung der Zwei-Faktor-Authentifizierung ist in dieser Installation nicht verfügbar und kann daher nicht aktiviert werden.",
    description:
      "Refusal for code WORKSPACE_2FA_UNAVAILABLE: the deployment has no identity lookup",
  },
  "workspaces.googleLoginTitle": {
    message: "Google-Anmeldung",
    description:
      "Title of the Google login card on the workspace settings page, and its quick-nav label (w7/m465)",
  },
  "workspaces.googleLoginDescription": {
    message:
      "Mitglieder, die sich nicht mit dem Google-Konto ihrer bex-E-Mail-Adresse anmelden, können nicht auf die Ressourcen oder Einstellungen dieses Workspace zugreifen. API-Schlüssel und SSH-Schlüssel, die bei einer anderen Anmeldung erstellt wurden, sind ebenfalls gesperrt.",
    description:
      "Description under the Google login card title; follows Render's login-settings wording",
  },
  "workspaces.googleLoginSwitchLabel": {
    message: "Google-Anmeldung erzwingen",
    description:
      "Label of the switch that requires every member to sign in with Google (Render's control name)",
  },
  "workspaces.googleLoginProPlanOnly": {
    message:
      "Das Erzwingen der Google-Anmeldung erfordert den Tarif Pro oder höher. Ein Workspace, der sie bereits erzwingt, behält sie, bis ein Admin sie ausschaltet.",
    description:
      "Notice on the Google login card below the Pro plan, and the refusal for code PLAN_FEATURE_REQUIRED (Render's plan table)",
  },
  "workspaces.googleLoginErrorTitle": {
    message:
      "Die Einstellung zur Google-Anmeldung konnte nicht geändert werden",
    description:
      "Title of the inline error when the Google login switch is refused",
  },
  "workspaces.googleLoginError": {
    message:
      "Die Einstellung zur Google-Anmeldung konnte nicht geändert werden. Versuche es erneut.",
    description:
      "Generic message when the Google login switch fails without a recognised code",
  },
  "workspaces.googleLoginUnenforceError": {
    message:
      "Die erzwungene Google-Anmeldung konnte nicht aufgehoben werden. Versuche es erneut.",
    description:
      "Error toast, up until dismissed, when turning the Google login requirement off fails and the server gave no reason (Render's wording, w1/216)",
  },
  "workspaces.googleLoginErrorUnavailable": {
    message:
      "Die Erzwingung der Google-Anmeldung ist in dieser Installation nicht verfügbar und kann daher nicht aktiviert werden.",
    description:
      "Refusal for code WORKSPACE_GOOGLE_LOGIN_UNAVAILABLE: the deployment cannot look up Google accounts",
  },
  "workspaces.googleLoginSignIn": {
    message: "Mit Google anmelden",
    description:
      "Button that signs the session in again with Google and returns to the page: on the blocked page and in the admin's lock-out refusal",
  },
  "workspaces.googleLoginSignInError": {
    message:
      "Die Anmeldung mit Google konnte nicht gestartet werden. Versuche es erneut.",
    description: "Shown when Kratos did not start the Google sign-in",
  },
  "workspaces.loginPreconditionTitleTwoFactor": {
    message: "Du hast die Zwei-Faktor-Authentifizierung nicht aktiviert",
    description:
      "Heading of the dialog shown instead of the confirmation when the admin turning 2FA on has not enabled it themselves (Render's wording, w1/m755)",
  },
  "workspaces.loginPreconditionBodyTwoFactor": {
    message:
      "Du kannst die Zwei-Faktor-Authentifizierung für dein Team erst erzwingen, wenn du sie für dich selbst aktiviert hast.",
    description:
      "Why the admin cannot require 2FA yet; also the refusal for code WORKSPACE_2FA_ADMIN_NOT_ENROLLED (Render's wording, w1/m755)",
  },
  "workspaces.loginPreconditionActionTwoFactor": {
    message: "Zu den Einstellungen",
    description:
      "Button in the 2FA precondition dialog that opens account security (Render's wording, w1/m755)",
  },
  "workspaces.loginPreconditionTitleGoogleLogin": {
    message: "Du hast dich nicht mit Google angemeldet",
    description:
      "Heading of the dialog shown instead of the confirmation when the admin turning Google login on is not signed in with Google (Render's wording, w1/m755)",
  },
  "workspaces.loginPreconditionBodyGoogleLogin": {
    message:
      "Du kannst Single Sign-On für dein Team erst erzwingen, wenn du dich mit Google angemeldet hast.",
    description:
      "Why the admin cannot require Google login yet; also the refusal for code WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceTitleTwoFactor": {
    message:
      "Zwei-Faktor-Authentifizierung für das ganze Team verbindlich machen",
    description:
      "Title of the confirmation before an admin requires 2FA in the workspace (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceTitleGoogleLogin": {
    message: "Single Sign-On mit Google für das ganze Team verbindlich machen",
    description:
      "Title of the confirmation before an admin requires Google login in the workspace (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceLoseTwoFactor": {
    message:
      "Mitglieder ohne aktivierte Zwei-Faktor-Authentifizierung {loseAccess} auf den Workspace und seine Ressourcen.",
    description:
      "Description of the 2FA confirmation while members would lose access; {loseAccess} is the bold workspaces.loginEnforceLoseAccess (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceLoseGoogleLogin": {
    message:
      "Mitglieder, die sich nicht mit Google angemeldet haben, {loseAccess} auf den Workspace und seine Ressourcen.",
    description:
      "Description of the Google login confirmation while members would lose access; {loseAccess} is the bold workspaces.loginEnforceLoseAccess (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceLoseAccess": {
    message: "verlieren den Zugriff",
    description:
      "The bold words in the confirmations' description while members would lose access (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceForwardTwoFactor": {
    message:
      "Mitglieder müssen künftig die Zwei-Faktor-Authentifizierung aktivieren, um auf dieses Team und seine Ressourcen zuzugreifen.",
    description:
      "Description of the 2FA confirmation when nobody would lose access (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceForwardGoogleLogin": {
    message:
      "Mitglieder müssen sich künftig mit Google anmelden, um auf dieses Team und seine Ressourcen zuzugreifen.",
    description:
      "Description of the Google login confirmation when nobody would lose access (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceLosing_one": {
    message: "{count} Mitglied verliert den Zugriff auf diesen Workspace",
    description:
      "Heading over the members a login requirement would lock out, in its confirmation (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceLosing_other": {
    message: "{count} Mitglieder verlieren den Zugriff auf diesen Workspace",
    description:
      "Heading over the members a login requirement would lock out, in its confirmation (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceErrorTwoFactor": {
    message:
      "Das tut uns leid. Wir konnten die Zwei-Faktor-Authentifizierung für dieses Team nicht erzwingen. Erneut versuchen?",
    description:
      "Shown in the 2FA confirmation when turning it on failed without a code that says why (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceErrorGoogleLogin": {
    message:
      "Das tut uns leid. Wir konnten Single Sign-On mit Google für dieses Team nicht erzwingen. Erneut versuchen?",
    description:
      "Shown in the Google login confirmation when turning it on failed without a code that says why (Render's wording, w1/m755)",
  },
  "workspaces.loginEnforceAction": {
    message: "Bestätigen und erzwingen",
    description:
      "Confirm button of the require-2FA and require-Google-login confirmations (Render's wording, w1/m755)",
  },
  "workspaces.loginImpactRegionLabel": {
    message: "Wer den Zugriff verlieren würde",
    description:
      "Accessible name of the confirmation's list of members and keys a login requirement would block (w7/m471)",
  },
  "workspaces.loginImpactChecking": {
    message: "Prüfe, wer den Zugriff verlieren würde …",
    description:
      "Screen-reader text while the confirmation checks who a login requirement would block",
  },
  "workspaces.loginImpactError": {
    message:
      "Konnte nicht prüfen, wer den Zugriff verlieren würde. Du kannst es trotzdem aktivieren.",
    description:
      "Shown in the confirmation when bex could not check who a login requirement would block; confirming stays possible",
  },
  "workspaces.loginImpactNobody": {
    message:
      "Niemand würde den Zugriff verlieren: Alle Mitglieder erfüllen diese Anforderung, und kein API-Schlüssel oder SSH-Schlüssel würde aufhören zu funktionieren.",
    description:
      "Shown in the confirmation when a login requirement would block nobody",
  },
  "workspaces.loginImpactMembersTwoFactor": {
    message:
      "Jedes aufgeführte Mitglied verliert den Zugriff, bis es die Zwei-Faktor-Authentifizierung aktiviert. Jeder aufgeführte API-Schlüssel und SSH-Schlüssel funktioniert nicht mehr, bis sein Besitzer sie aktiviert.",
    description:
      "Sentence above the members and keys requiring 2FA would block, after Render's SSO enforcement list",
  },
  "workspaces.loginImpactMembersGoogleLogin": {
    message:
      "Jedes aufgeführte Mitglied verliert den Zugriff, bis es sich mit dem Google-Konto seiner bex-E-Mail-Adresse anmeldet. Jeder aufgeführte API-Schlüssel und SSH-Schlüssel funktioniert nicht mehr; sein Besitzer kann nach der Anmeldung mit Google einen neuen erstellen.",
    description:
      "Sentence above the members and keys requiring Google login would block, after Render's SSO enforcement list",
  },
  "workspaces.loginImpactLosesAccess": {
    message: "Verliert Zugriff",
    description: "Badge on a listed member who would lose access",
  },
  "workspaces.loginImpactKeepsAccess": {
    message: "Behält Zugriff",
    description:
      "Badge on a listed member who keeps access while their listed keys stop working",
  },
  "workspaces.loginImpactApiKey": {
    message: "API-Schlüssel {name}",
    description:
      "A listed API key that would stop working; {name} is the key's name",
  },
  "workspaces.loginImpactApiKeyInWorkspace": {
    message: "API-Schlüssel {name} in {workspace}",
    description:
      "A listed API key on an org's confirmation; {workspace} is the workspace it belongs to",
  },
  "workspaces.loginImpactSshKey": {
    message: "SSH-Schlüssel {name}",
    description:
      "A listed SSH key that would stop working; {name} is the key's name",
  },
  "workspaces.loginImpactUnattributed": {
    message:
      "API-Schlüssel ohne erfassten Ersteller oder mit einem Ersteller, der kein Mitglied mehr ist, funktionieren nicht mehr:",
    description:
      "Heading of the API keys no current member created, which would stop working",
  },
  "workspaces.loginImpactGoogleSessions": {
    message:
      "Mitglieder, die die Anforderung erfüllen, aber gerade anders angemeldet sind, werden gebeten, sich mit Google anzumelden.",
    description:
      "One line under the Google login confirmation's list: who the list cannot show",
  },
  "workspaces.loginNoticeMembers_one": {
    message: "{count} Mitglied",
    description:
      "The bold count in the notice under an enforced login requirement: how many members do not meet it (w1/m647, Render's wording)",
  },
  "workspaces.loginNoticeMembers_other": {
    message: "{count} Mitglieder",
    description:
      "The bold count in the notice under an enforced login requirement: how many members do not meet it (w1/m647, Render's wording)",
  },
  "workspaces.loginNoticeTwoFactor_one": {
    message:
      "{members} deines Teams hat die Zwei-Faktor-Authentifizierung noch nicht aktiviert.",
    description:
      "Notice under enforced 2FA when members have not enabled it; {members} is the bold count (Render's wording)",
  },
  "workspaces.loginNoticeTwoFactor_other": {
    message:
      "{members} deines Teams haben die Zwei-Faktor-Authentifizierung noch nicht aktiviert.",
    description:
      "Notice under enforced 2FA when members have not enabled it; {members} is the bold count (Render's wording)",
  },
  "workspaces.loginNoticeGoogleLogin_one": {
    message:
      "{members} deines Teams hat sich noch nicht mit Google angemeldet.",
    description:
      "Notice under enforced Google login when members have not signed in with Google; {members} is the bold count (Render's wording)",
  },
  "workspaces.loginNoticeGoogleLogin_other": {
    message:
      "{members} deines Teams haben sich noch nicht mit Google angemeldet.",
    description:
      "Notice under enforced Google login when members have not signed in with Google; {members} is the bold count (Render's wording)",
  },
  "workspaces.loginNoticeViewMembers_one": {
    message: "Mitglied anzeigen",
    description:
      "Button on the notice that opens the list of members who do not meet the requirement (Render's wording)",
  },
  "workspaces.loginNoticeViewMembers_other": {
    message: "Mitglieder anzeigen",
    description:
      "Button on the notice that opens the list of members who do not meet the requirement (Render's wording)",
  },
  "workspaces.loginNoticeAllMembers": {
    message: "Alle Mitglieder",
    description:
      "The bold words of the all-compliant notice (Render's wording)",
  },
  "workspaces.loginNoticeAllTwoFactor": {
    message:
      "{members} deines Teams haben die Zwei-Faktor-Authentifizierung aktiviert!",
    description:
      "Notice under enforced 2FA when every member has enabled it; {members} is the bold 'All members' (Render's wording)",
  },
  "workspaces.loginNoticeAllGoogleLogin": {
    message: "{members} deines Teams haben sich mit Google angemeldet!",
    description:
      "Notice under enforced Google login when every member has signed in with Google; {members} is the bold 'All members' (Render's wording)",
  },
  "workspaces.loginMembersTitleTwoFactor": {
    message: "Mitglieder ohne Zwei-Faktor-Authentifizierung",
    description:
      "Title of the dialog listing members without 2FA (Render's wording)",
  },
  "workspaces.loginMembersTitleGoogleLogin": {
    message: "Mitglieder ohne Google-Anmeldung",
    description:
      "Title of the dialog listing members who have not signed in with Google (Render's wording)",
  },
  "workspaces.loginMembersDescription_one": {
    message:
      "Diesem Mitglied ist der Zugriff auf diesen Team-Workspace und seine Ressourcen derzeit untersagt.",
    description:
      "Description of the dialog listing members who do not meet the enforced requirement (Render's wording)",
  },
  "workspaces.loginMembersDescription_other": {
    message:
      "Diesen Mitgliedern ist der Zugriff auf diesen Team-Workspace und seine Ressourcen derzeit untersagt.",
    description:
      "Description of the dialog listing members who do not meet the enforced requirement (Render's wording)",
  },
  "workspaces.twoFactorRemindTitle_one": {
    message: "Diesen Benutzer daran erinnern, 2FA zu aktivieren?",
    description:
      "Title of the reminder callout in the members-without-2FA dialog (Render's wording)",
  },
  "workspaces.twoFactorRemindTitle_other": {
    message: "Diese Benutzer daran erinnern, 2FA zu aktivieren?",
    description:
      "Title of the reminder callout in the members-without-2FA dialog (Render's wording)",
  },
  "workspaces.twoFactorRemindBody_one": {
    message: "Sende diesem Benutzer eine Erinnerung per E-Mail.",
    description:
      "Body of the reminder callout in the members-without-2FA dialog (Render's wording)",
  },
  "workspaces.twoFactorRemindBody_other": {
    message: "Sende diesen Benutzern Erinnerungen per E-Mail.",
    description:
      "Body of the reminder callout in the members-without-2FA dialog (Render's wording)",
  },
  "workspaces.twoFactorRemindAction_one": {
    message: "Erinnerung senden",
    description: "Button that emails the 2FA reminders (Render's wording)",
  },
  "workspaces.twoFactorRemindAction_other": {
    message: "Erinnerungen senden",
    description: "Button that emails the 2FA reminders (Render's wording)",
  },
  "workspaces.twoFactorRemindError": {
    message:
      "Das tut uns leid. Wir konnten diesen Teammitgliedern keine Erinnerungen senden. Erneut versuchen?",
    description:
      "Shown in the members dialog when the reminders could not be sent (Render's wording)",
  },
  "workspaces.twoFactorRemindSentToast": {
    message:
      "Erinnerungen per E-Mail an Mitglieder ohne Zwei-Faktor-Authentifizierung gesendet!",
    description: "Toast after the 2FA reminders are sent (Render's wording)",
  },
  "workspaces.twoFactorRemindLimitTitle": {
    message: "Erinnerungslimit erreicht!",
    description:
      "Title of the dialog shown when reminders were already sent today (Render's wording)",
  },
  "workspaces.twoFactorRemindLimitBody": {
    message:
      "Wir haben heute bereits Erinnerungen gesendet. Du kannst morgen wieder Erinnerungen senden.",
    description:
      "Body of the dialog shown when reminders were already sent today; the day is UTC (Render's wording)",
  },
  "workspaces.twoFactorConfirmReminder_one": {
    message: "Dieses Mitglied erhält eine Erinnerung, 2FA zu aktivieren.",
    description:
      "Line in the require-2FA confirmation: turning it on emails a reminder to each member listed (Render's wording)",
  },
  "workspaces.twoFactorConfirmReminder_other": {
    message: "Diese Mitglieder erhalten Erinnerungen, 2FA zu aktivieren.",
    description:
      "Line in the require-2FA confirmation: turning it on emails a reminder to each member listed (Render's wording)",
  },
  "workspaces.overlappingDeployPolicyTitle": {
    message: "Richtlinie für überlappende Deployments",
    description:
      "Workspace Settings section title, Render's name for the setting (w4/653)",
  },
  "workspaces.overlappingDeployPolicyDescription": {
    message:
      "Lege fest, was passiert, wenn das Deployment eines Service ausgelöst wird, während noch ein anderes Deployment desselben Service läuft.",
    description:
      "Workspace Settings → Overlapping Deploy Policy description (w4/653)",
  },
  "workspaces.overlappingDeployPolicyWait": {
    message: "Warten",
    description: "The Wait policy's label, Render's wording (w4/653)",
  },
  "workspaces.overlappingDeployPolicyWaitDescription": {
    message:
      "Lasse das laufende Deployment abschließen und fahre dann direkt mit dem zuletzt ausgelösten Deployment fort.",
    description:
      "The Wait policy's sentence, Render's wording (render.com/docs/deploys, w4/653)",
  },
  "workspaces.overlappingDeployPolicyOverride": {
    message: "Überschreiben",
    description: "The Override policy's label, Render's wording (w4/653)",
  },
  "workspaces.overlappingDeployPolicyOverrideDescription": {
    message: "Das laufende Deployment sofort abbrechen und das neue starten.",
    description:
      "The Override policy's sentence, Render's wording (render.com/docs/deploys, w4/653)",
  },
  "workspaces.overlappingDeployPolicySave": {
    message: "Speichern",
    description: "Saves the selected Overlapping Deploy Policy (w4/653)",
  },
  "workspaces.overlappingDeployPolicySaving": {
    message: "Wird gespeichert…",
    description: "The Save button while the policy saves (w4/653)",
  },
  "workspaces.overlappingDeployPolicySaved": {
    message: "Richtlinie für überlappende Deployments gespeichert",
    description:
      "Toast after setWorkspaceOverlappingDeployPolicy succeeds (w4/653)",
  },
  "workspaces.overlappingDeployPolicyError": {
    message:
      "Die Richtlinie für überlappende Deployments konnte nicht gespeichert werden. Bitte versuche es erneut.",
    description:
      "Fallback toast when a policy save fails without a server reason (w4/653)",
  },
  "workspaces.overlappingDeployPolicyAdminOnly": {
    message: "Nur Workspace-Admins können diese Richtlinie ändern.",
    description:
      "Shown in place of Save to a member who cannot manage the workspace (w4/653)",
  },
  "workspaces.orgDowngradePersonRole": {
    message: "{person} ({role})",
    description:
      "A member or invitee in a downgrade precondition: {person} is their id or email, {role} the role to change (w7/m464)",
  },
  "workspaces.orgDowngradeIpRuleWorkspace": {
    message: "dieser Workspace",
    description:
      "The workspace's own inbound IP rules, in the inbound_ip_rules precondition (w7/m464)",
  },
  "workspaces.orgDowngradeIpRuleEnvironment": {
    message: "Umgebung {name}",
    description:
      "An environment with inbound IP rules, in the inbound_ip_rules precondition (w7/m464)",
  },
  "workspaces.orgDowngradeIpRuleService": {
    message: "Service {name}",
    description:
      "A service with inbound IP rules, in the inbound_ip_rules precondition (w7/m464)",
  },
  "workspaces.orgPlanOnPrimaryError": {
    message:
      "Der Tarif dieses Workspace ist der Tarif seiner Organisation. Ändere ihn im primären Workspace der Organisation.",
    description:
      "Refusal for code ORGANIZATION_PLAN_ON_PRIMARY: a secondary workspace's plan changes only on the org's primary (w7/m464)",
  },
  "workspaces.orgPlanSecondaryNote": {
    message:
      "Im Tarif deiner Organisation enthalten. Der primäre Workspace der Organisation verwaltet Tarif und Abrechnung.",
    description:
      "Workspace Settings and Billing on an org's secondary workspace: its plan is the org's, managed on the primary (ADR115, w7/m464)",
  },
  "workspaces.orgPlanPrimarySettingsLink": {
    message: "Zum primären Workspace",
    description:
      "Link from a secondary workspace's settings to the org's primary workspace settings (w7/m464)",
  },
  "workspaces.orgPlanPrimaryBillingLink": {
    message: "Zur Abrechnung des primären Workspace",
    description:
      "Button on a secondary workspace's Billing plan card linking to the org's primary workspace's Billing (w7/m464)",
  },
  "workspaces.privacyTitle": {
    message: "Workspace-Sichtbarkeit",
    description:
      "Workspace Settings → Workspace privacy card title, radio group name and section link (w7/m464)",
  },
  "workspaces.privacyDescription": {
    message:
      "Wähle, wer aus deiner Organisation diesem Workspace beitreten kann.",
    description: "Description under the Workspace privacy card title (w7/m464)",
  },
  "workspaces.privacyPublic": {
    message: "Öffentlich",
    description: "The Public privacy setting's label, Render's name (w7/m464)",
  },
  "workspaces.privacyPublicDescription": {
    message:
      "Jedes Mitglied deiner Organisation kann sich selbst zu diesem Workspace hinzufügen.",
    description:
      "What the Public privacy setting allows, Render's wording (render.com/docs/organizations, w7/m464)",
  },
  "workspaces.privacyInviteOnly": {
    message: "Nur auf Einladung",
    description:
      "The Invite-only privacy setting's label, Render's name (w7/m464)",
  },
  "workspaces.privacyInviteOnlyDescription": {
    message:
      "Nur Workspace-Admins können Personen zu diesem Workspace einladen.",
    description:
      "What the Invite-only privacy setting allows, Render's wording (render.com/docs/organizations, w7/m464)",
  },
  "workspaces.privacySave": {
    message: "Speichern",
    description: "Saves the selected workspace privacy (w7/m464)",
  },
  "workspaces.privacySaving": {
    message: "Wird gespeichert…",
    description: "The Save button while the workspace privacy saves (w7/m464)",
  },
  "workspaces.privacySaved": {
    message: "Workspace-Sichtbarkeit gespeichert",
    description: "Toast after setWorkspacePrivacy succeeds (w7/m464)",
  },
  "workspaces.privacyError": {
    message:
      "Die Workspace-Sichtbarkeit konnte nicht gespeichert werden. Bitte versuche es erneut.",
    description:
      "Fallback toast when a privacy save fails without a server reason (w7/m464)",
  },
  "workspaces.loginRequirementRequiredByOrganization": {
    message:
      "Von {organization} in allen Workspaces der Organisation verlangt.",
    description:
      "Workspace Settings, under the 2FA or Google login switch: why it is on and locked, the workspace's organization requires it in all of its workspaces (w7/m466)",
  },
  "workspaces.loginRequirementOrganizationSettingsLink": {
    message: "In den Einstellungen der Organisation ändern",
    description:
      "Link for an org Owner after the required-by-organization note, to the organization's Settings page (w7/m466)",
  },
  "workspaces.loginMethodRequiredByOrganization": {
    message:
      "{organization} erfordert die Anmeldung mit {methods} in allen Workspaces.",
    description:
      "Workspace Settings → Google login card: the note when the workspace's organization allows only some login methods that include email and password (w1/m792); {methods} is the set's name, such as 'email and password' or 'password or Sign in with Google'",
  },
  "workspaces.loginMethodRequiredTitle": {
    message: "Melde dich mit {methods} an, um auf dieses Team zuzugreifen",
    description:
      "Heading of Render's dialog for a member whose sign-in the workspace's or organization's login requirement does not allow; {methods} is the allowed methods joined with 'or', such as 'your email and password or Google' (Render's wording, w1/219)",
  },
  "workspaces.loginMethodRequiredBody": {
    message:
      "Für dieses Team ist die Anmeldung mit {methods} erforderlich. Bis du dich mit der richtigen Methode anmeldest, kannst du nicht auf dieses Team zugreifen.",
    description:
      "Why the dialog is shown; {methods} as in the heading (Render's wording, w1/219)",
  },
  "workspaces.requiredDialogSettings": {
    message: "Zu den Einstellungen",
    description:
      "The button that opens account security on Render's login-requirement and 2FA dialogs (Render's wording, w1/219, w1/259)",
  },
  "workspaces.loginMethodRequiredSignOut": {
    message: "Abmelden und erneut anmelden",
    description:
      "The dialog's button that signs out at once, so the member can sign in with an allowed method (Render's wording, w1/219)",
  },
  "workspaces.twoFactorRequiredTitle": {
    message:
      "Aktiviere die Zwei-Faktor-Authentifizierung, um auf dieses Team zuzugreifen",
    description:
      "Heading of Render's dialog for a member without 2FA whom the workspace's or organization's 2FA requirement refuses (Render's wording, w1/259)",
  },
  "workspaces.twoFactorRequiredBody": {
    message:
      "Für dieses Team ist die Zwei-Faktor-Authentifizierung erforderlich. Bis du sie für dein persönliches Konto aktivierst, kannst du nicht auf dieses Team zugreifen.",
    description: "Why that dialog is shown (Render's wording, w1/259)",
  },
  "workspaces.twoFactorSetupTitle": {
    message:
      "Zeit, die Zwei-Faktor-Authentifizierung für dein Konto einzurichten",
    description:
      "Heading of Render's reminder dialog when another of the user's workspaces requires 2FA and they have none (Render's wording, w1/259)",
  },
  "workspaces.twoFactorSetupBodyOne": {
    message:
      "Dein Team erfordert jetzt die Zwei-Faktor-Authentifizierung. Bis du 2FA aktivierst, kannst du nicht auf das Team und seine Ressourcen zugreifen.",
    description:
      "The reminder's body when it lists one workspace (Render's wording, w1/259)",
  },
  "workspaces.twoFactorSetupBodyMany": {
    message:
      "Deine Teams erfordern jetzt die Zwei-Faktor-Authentifizierung. Bis du 2FA aktivierst, kannst du nicht auf diese Teams und ihre Ressourcen zugreifen.",
    description:
      "The reminder's body when it lists more than one workspace (Render's wording, w1/259)",
  },
  "workspaces.loginMethodNamePassword": {
    message: "deiner E-Mail und deinem Passwort",
    description:
      "Email and password as the dialog names it inside {methods} (Render's wording, w1/219)",
  },
  "workspaces.loginMethodNameGoogle": {
    message: "Google",
    description:
      "Google sign-in as the dialog names it inside {methods} (Render's wording, w1/219)",
  },
  "workspaces.updatePlanPageTitle": {
    message: "Plan ändern",
    description: "Document title of the plan pages (w3/m708)",
  },
  "workspaces.updatePlanTitle": {
    message: "Plan für {name} ändern",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): page title with the workspace's name",
  },
  "workspaces.updatePlanConfirmTitle": {
    message: "Plan für {name} ändern",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): page title with the workspace's name (Render capitalizes Plan here)",
  },
  "workspaces.updatePlanBack": {
    message: "Zurück",
    description:
      "Accessible label of the plan pages' Back button, and the confirmation's Back action (w3/m708)",
  },
  "workspaces.updatePlanSelectTitle": {
    message: "Plan auswählen",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): heading of the plan cards",
  },
  "workspaces.updatePlanCompare": {
    message:
      "Mehr über die Pläne erfährst du und vergleichen kannst du sie auf unserer {link}.",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): line under Select a plan; {link} is the updatePlanPricingLink link to bex's pricing page",
  },
  "workspaces.updatePlanPricingLink": {
    message: "Preisseite",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): the link in updatePlanCompare",
  },
  "workspaces.updatePlanPaymentTitle": {
    message: "Zahlungsmethode",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): heading of the payment method section",
  },
  "workspaces.updatePlanCardRequired": {
    message:
      "Für diesen Workspace-Plan ist eine Karte für kostenpflichtige Services und Rechenleistung erforderlich.",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): notice while a plan other than Hobby is selected",
  },
  "workspaces.updatePlanHowBillingWorks": {
    message: "So funktioniert die Abrechnung",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): link beside updatePlanCardRequired to bex's billing docs",
  },
  "workspaces.updatePlanWorkspaceBillingTitle": {
    message: "Workspace-Abrechnung",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): heading beside the card on file",
  },
  "workspaces.updatePlanWorkspaceBillingBody": {
    message:
      "Die Abrechnung erfolgt für jeden Workspace einzeln. Deine Karte wird mit den Gebühren für kostenpflichtige Services oder Rechenleistung in diesem Workspace belastet.",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): line under updatePlanWorkspaceBillingTitle",
  },
  "workspaces.updatePlanErrorsSummary": {
    message:
      "Deine Auswahl enthält Fehler. Bitte prüfe und behebe sie, um fortzufahren.",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): summary under the plan rules a selection breaks",
  },
  "workspaces.updatePlanErrorPrefix": {
    message: "Ein Fehler ist aufgetreten. {message}",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): a refused change; {message} is the reason",
  },
  "workspaces.updatePlanPaymentRequired": {
    message:
      "Füge eine gültige Karte hinzu, um auf einen kostenpflichtigen Plan zu wechseln.",
    description:
      "The plan pages' message when bex-api refuses a paid plan with PAYMENT_REQUIRED (w3/m708)",
  },
  "workspaces.updatePlanServerError": {
    message: "Serverfehler beim Absenden. Bitte versuche es erneut",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): fallback reason when an upgrade fails without one",
  },
  "workspaces.updatePlanSubmit": {
    message: "Plan auswählen",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): submit button",
  },
  "workspaces.updatePlanCancel": {
    message: "Abbrechen",
    description:
      "Render's plan page, /billing/update-plan (w3/m708): cancel button, back to where the page was opened from",
  },
  "workspaces.updatePlanNoPermission": {
    message:
      "Deine Rolle kann den Plan dieses Workspace nicht ändern. Wende dich an einen Workspace-Admin.",
    description:
      "The plan pages' notice for a member who cannot change the plan (can_manage) (w3/m708)",
  },
  "workspaces.planCurrentBadge": {
    message: "Aktueller Plan",
    description:
      "Badge on the workspace's own plan card on the plan page (Render's TeamPlanPicker, w3/m708)",
  },
  "workspaces.planNewBadge": {
    message: "Neuer Plan",
    description:
      "Badge on the chosen plan card on the plan page (Render's TeamPlanPicker, w3/m708)",
  },
  "workspaces.planContact": {
    message: "Kontakt aufnehmen",
    description:
      "Enterprise card's contact action on the plan page, Render's Get in touch (w3/m708)",
  },
  "workspaces.updatePlanSummaryTitle": {
    message: "Übersicht des neuen Plans",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): heading of the plan comparison and the card on file",
  },
  "workspaces.updatePlanConfirmDowngradeTitle": {
    message: "Downgrade bestätigen",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): heading of the typed confirmation a downgrade asks for",
  },
  "workspaces.updatePlanConfirmChangesIncluding": {
    message: "Um die Änderungen an deinem Plan einzuleiten, darunter:",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): lead-in above the list of what a downgrade changes",
  },
  "workspaces.updatePlanConfirmTypeAfterList": {
    message:
      "Gib {phrase} in das Textfeld ein und klicke auf die Bestätigungsschaltfläche.",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): the typed phrase after the list of changes; {phrase} is 'sudo downgrade workspace <name>' (rendered bold)",
  },
  "workspaces.updatePlanConfirmType": {
    message:
      "Um die Änderungen an deinem Plan einzuleiten, gib {phrase} in das Textfeld ein und klicke auf die Bestätigungsschaltfläche.",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): the typed phrase when the downgrade lists no changes; {phrase} is 'sudo downgrade workspace <name>' (rendered bold)",
  },
  "workspaces.updatePlanConfirmSubmit": {
    message: "Bestätigen",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): confirm button",
  },
  "workspaces.updatePlanErrorTitle": {
    message: "Ein Fehler ist aufgetreten.",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): title of a refused change",
  },
  "workspaces.updatePlanError": {
    message: "Fehler beim Aktualisieren des Plans.",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): fallback reason when the change fails without one",
  },
  "workspaces.updatePlanRemovesOrganization": {
    message: "Die Organisation wird entfernt.",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): bold start of the change an org primary's downgrade below Scale makes (ADR115 D6)",
  },
  "workspaces.updatePlanRemovesOrganizationDetail": {
    message:
      "Ihre Funktionen auf Organisationsebene enden, und dieser Workspace besteht als eigenständiger Workspace weiter.",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): rest of the org removal line after updatePlanRemovesOrganization",
  },
  "workspaces.planEffectItemsAndMore_one": {
    message: "{items} und {count} weiterer",
    description:
      "Downgrade confirmation effects list (w3/165): names up to 3 affected resources plus 1 more, Render's warning builder format",
  },
  "workspaces.planEffectItemsAndMore_other": {
    message: "{items} und {count} weitere",
    description:
      "Downgrade confirmation effects list (w3/165): names up to 3 affected resources plus {count} more, Render's warning builder format",
  },
  "workspaces.planEffectOrgLoginEnforcementLead": {
    message: "Die Anmeldeerzwingung auf Organisationsebene wird entfernt.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when dissolving an org that enforces 2FA or Google login",
  },
  "workspaces.planEffectOrgLoginEnforcementDetail": {
    message:
      "Teammitglieder können andere Anmeldemethoden entsprechend den Workspace-Anmeldeeinstellungen verwenden.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectOrgLoginEnforcementLead",
  },
  "workspaces.planEffectLoginEnforcementLead": {
    message: "Die Anmeldeerzwingung des Workspace wird deaktiviert.",
    description:
      "Downgrade confirmation effect (w3/165 follow-up): bold lead when a downgrade below Pro disables the workspace's own 2FA or Google login enforcement",
  },
  "workspaces.planEffectLoginEnforcementDetail": {
    message: "Mitglieder können sich ohne {list} anmelden.",
    description:
      "Downgrade confirmation effect (w3/165 follow-up): detail after planEffectLoginEnforcementLead, naming each disabled requirement",
  },
  "workspaces.planEffectLoginEnforcementTwoFactor": {
    message: "Zwei-Faktor-Authentifizierung",
    description:
      "Downgrade confirmation effect (w3/165 follow-up): name of the 2FA requirement inside planEffectLoginEnforcementDetail",
  },
  "workspaces.planEffectLoginEnforcementGoogleLogin": {
    message: "Google-Anmeldung",
    description:
      "Downgrade confirmation effect (w3/165 follow-up): name of the Google login requirement inside planEffectLoginEnforcementDetail",
  },
  "workspaces.planEffectPitrRetentionLead": {
    message:
      "Der Aufbewahrungszeitraum für Point-in-Time-Recovery wird von {from} Tagen auf {to} Tage verkürzt.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead in Render's words when PITR window narrows from {from} to {to} days",
  },
  "workspaces.planEffectPitrRetentionDetail": {
    message:
      "Kostenpflichtige Postgres-Datenbanken lassen sich nur innerhalb der letzten {to} Tage wiederherstellen.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectPitrRetentionLead when no paid Postgres databases are present yet",
  },
  "workspaces.planEffectPitrRetentionAffectedDetail_one": {
    message: "Betrifft {count} Datenbank ({list}).",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectPitrRetentionLead naming 1 paid Postgres database",
  },
  "workspaces.planEffectPitrRetentionAffectedDetail_other": {
    message: "Betrifft {count} Datenbanken ({list}).",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectPitrRetentionLead naming {count} paid Postgres databases",
  },
  "workspaces.planEffectLogsMetricsRetentionLead": {
    message:
      "Die Aufbewahrung von Logs und Metriken wird von {from} Tagen auf {to} Tage verkürzt.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when log and metrics retention narrows from {from} to {to} days",
  },
  "workspaces.planEffectLogsMetricsRetentionDetail": {
    message:
      "Logs und Metriken, die älter als {to} Tage sind, sind nicht mehr verfügbar.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectLogsMetricsRetentionLead",
  },
  "workspaces.planEffectKeptBuildsLead": {
    message:
      "Die für sofortiges Rollback aufbewahrten Builds werden von {from} auf {to} reduziert.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when kept builds per service narrows from {from} to {to}",
  },
  "workspaces.planEffectKeptBuildsDetail": {
    message:
      "Ältere Builds über die {to} neuesten pro Dienst hinaus werden entfernt.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectKeptBuildsLead",
  },
  "workspaces.planEffectAutoscalingActiveLead": {
    message: "Die automatische Skalierung wird deaktiviert",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when services already have autoscaling enabled",
  },
  "workspaces.planEffectAutoscalingActiveDetail_one": {
    message:
      "für {count} aktiven Dienst ({list}). Der Dienst kehrt zur manuell festgelegten Instanzanzahl zurück.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectAutoscalingActiveLead for 1 service",
  },
  "workspaces.planEffectAutoscalingActiveDetail_other": {
    message:
      "für {count} aktive Dienste ({list}). Die Dienste kehren zu ihrer manuell festgelegten Instanzanzahl zurück.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectAutoscalingActiveLead for {count} services",
  },
  "workspaces.planEffectAutoscalingUnavailableLead": {
    message: "Autoscaling ist nicht verfügbar.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when autoscaling is gated below Pro and no service uses it",
  },
  "workspaces.planEffectAutoscalingUnavailableDetail": {
    message: "Künftig kannst du die Anzahl der Instanzen manuell festlegen.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectAutoscalingUnavailableLead (Render's wording)",
  },
  "workspaces.planEffectWebhooksExistingLead": {
    message: "Neue Webhooks sind nicht verfügbar.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when moving to Hobby with existing webhooks",
  },
  "workspaces.planEffectWebhooksExistingDetail": {
    message:
      "Bestehende Webhooks ({list}) senden weiter, aber du kannst keine neuen hinzufügen.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectWebhooksExistingLead",
  },
  "workspaces.planEffectWebhooksUnavailableLead": {
    message: "Webhooks sind nicht verfügbar.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when moving to Hobby with no existing webhooks",
  },
  "workspaces.planEffectWebhooksUnavailableDetail": {
    message: "Im Hobby-Plan kannst du keine Webhook-Ziele hinzufügen.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectWebhooksUnavailableLead",
  },
  "workspaces.planEffectWebhooksLimitLead": {
    message: "Das Limit für Webhook-Ziele sinkt von {from} auf {to}.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when webhook destination cap narrows from {from} to {to}",
  },
  "workspaces.planEffectWebhooksLimitExistingDetail": {
    message:
      "Bestehende Webhooks ({list}) senden weiter, aber du kannst erst dann weitere hinzufügen, wenn du weniger als {to} hast.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectWebhooksLimitLead when existing webhooks exceed {to}",
  },
  "workspaces.planEffectWebhooksLimitOneDetail": {
    message: "Du kannst bis zu {to} Webhook-Ziel konfigurieren.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectWebhooksLimitLead when cap is 1",
  },
  "workspaces.planEffectWebhooksLimitManyDetail": {
    message: "Du kannst bis zu {to} Webhook-Ziele konfigurieren.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectWebhooksLimitLead when cap is more than 1",
  },
  "workspaces.planEffectRequestLogsLead": {
    message:
      "HTTP-Anfrageprotokolle und Antwortlatenzmetriken sind nicht verfügbar.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when request logs and latency metrics are gated below Pro",
  },
  "workspaces.planEffectRequestLogsDetail": {
    message:
      "Hobby-Workspaces enthalten nur einfache Anwendungslogs und Ressourcenmetriken.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectRequestLogsLead",
  },
  "workspaces.planEffectAuditLogsLead": {
    message: "Workspace-Audit-Logs sind nicht verfügbar.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when audit logs are gated below Pro",
  },
  "workspaces.planEffectAuditLogsDetail": {
    message:
      "Ein späteres Upgrade beginnt eine neue Audit-Log-Historie ab dem Upgrade-Datum.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectAuditLogsLead",
  },
  "workspaces.planEffectManagedOidcLead": {
    message: "Managed-OIDC-Token werden nicht mehr eingebunden",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when services currently mount Managed OIDC tokens",
  },
  "workspaces.planEffectManagedOidcDetail_one": {
    message: "beim nächsten Deploy für {count} Dienst ({list}).",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectManagedOidcLead for 1 service",
  },
  "workspaces.planEffectManagedOidcDetail_other": {
    message: "beim nächsten Deploy für {count} Dienste ({list}).",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectManagedOidcLead for {count} services",
  },
  "workspaces.planEffectBillingEmailLead": {
    message: "Die benutzerdefinierte Abrechnungs-E-Mail wird zurückgesetzt.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when moving to Hobby clears a custom billing email",
  },
  "workspaces.planEffectBillingEmailDetail": {
    message:
      "Rechnungen und Abrechnungshinweise gehen an die Konto-E-Mail des Workspace-Eigentümers.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectBillingEmailLead",
  },
  "workspaces.planEffectCustomDomainsLead": {
    message: "Benutzerdefinierte Domains über {to} hinaus werden abgerechnet.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when workspace has more custom domains than target plan includes",
  },
  "workspaces.planEffectCustomDomainsDetail": {
    message:
      "Dieser Workspace hat derzeit {from} benutzerdefinierte Domains; Domains über die {to} enthaltenen hinaus kosten {price}/Domain pro Monat.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectCustomDomainsLead",
  },
  "workspaces.planEffectCustomDomainsWorkspacesDetail_one": {
    message:
      "{count} Workspace ({list}) überschreitet die {to} enthaltenen benutzerdefinierten Domains; Domains über {to} pro Workspace hinaus kosten {price}/Domain pro Monat.",
    description:
      "Downgrade confirmation effect (w33/m1048): detail after planEffectCustomDomainsLead naming 1 affected org workspace",
  },
  "workspaces.planEffectCustomDomainsWorkspacesDetail_other": {
    message:
      "{count} Workspaces ({list}) überschreiten die {to} enthaltenen benutzerdefinierten Domains; Domains über {to} pro Workspace hinaus kosten {price}/Domain pro Monat.",
    description:
      "Downgrade confirmation effect (w33/m1048): detail after planEffectCustomDomainsLead naming {count} affected org workspaces",
  },
  "workspaces.planEffectAgentIdleTimeoutLead": {
    message:
      "Benutzerdefinierte Leerlauf-Timeouts für Agent-Sitzungen sind nicht verfügbar.",
    description:
      "Downgrade confirmation effect (w3/165): bold lead when downgrading below Enterprise drops custom agent idle timeouts",
  },
  "workspaces.planEffectAgentIdleTimeoutDetail": {
    message:
      "Neue Agent-Sitzungen verwenden das Standard-Leerlauf-Timeout von 5 Minuten.",
    description:
      "Downgrade confirmation effect (w3/165): detail after planEffectAgentIdleTimeoutLead",
  },
  "workspaces.planUpdated": {
    message: "Dein Workspace nutzt jetzt den Plan {plan}.",
    description:
      "Toast after a plan change, Render's plan-updated toast; {plan} is the plan's name (w3/m708)",
  },
  "workspaces.planUpdatedWelcome": {
    message: "Willkommen im Plan {plan}.",
    description:
      "Toast after a change to Scale, Render's welcome; {plan} is the plan's name (w3/m708)",
  },
  "workspaces.planComparisonCurrent": {
    message: "Aktueller Plan",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): badge on the current plan's side of the comparison",
  },
  "workspaces.planComparisonNew": {
    message: "Neuer Plan",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): badge on the new plan's side of the comparison",
  },
  "workspaces.planComparisonHighlights": {
    message: "Highlights",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3/m708): label above each side's highlights (shown in capitals)",
  },
  "workspaces.planComparisonMissing": {
    message: "Nicht enthalten:",
    description:
      "Render's plan confirmation, /billing/update-plan-confirm (w3-routine/273): read by a screen reader before a crossed-out highlight, a feature that plan does not have; never shown",
  },
  "workspaces.planHighlightJustForMe": {
    message: "Nur für mich",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): Hobby's one seat",
  },
  "workspaces.planHighlightUnlimitedMembers": {
    message: "Unbegrenzt viele Teammitglieder",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): unlimited seats",
  },
  "workspaces.planHighlightIncludedDomains": {
    message: "{included} Custom Domains inklusive, danach {price}/Domain",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): custom domains included before they are metered; {included} is the count, {price} bex's price per domain (ADR030 §16)",
  },
  "workspaces.planHighlightUnlimitedDomains": {
    message: "Unbegrenzt viele Custom Domains",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): every custom domain included (Enterprise)",
  },
  "workspaces.planHighlightTwoEnvironments": {
    message: "2 Umgebungen pro Projekt",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): Hobby's environments per project",
  },
  "workspaces.planHighlightUnlimitedEnvironments": {
    message: "Unbegrenzt viele Projekte und Umgebungen",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): unlimited projects and environments",
  },
  "workspaces.planHighlightRetention": {
    message: "{days}-Tage-Fenster für Logs und Metriken",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): how far back logs and metrics reach; {days} is the number of days",
  },
  "workspaces.planHighlightBasicLogs": {
    message: "Einfache Logs und Metriken",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): Hobby's logs and metrics, without request logs",
  },
  "workspaces.planHighlightRequestLogs": {
    message: "HTTP-Request-Logs und Antwortzeit-Metriken",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): Pro's HTTP request logs and response time metrics",
  },
  "workspaces.planHighlightKeptBuilds": {
    message: "{builds} aufbewahrte Builds für sofortiges Rollback",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): builds kept for rollback; {builds} is the count (core.KeptBuilds)",
  },
  "workspaces.planHighlightAuditLogs": {
    message: "Workspace-Audit-Logs",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): workspace audit logs (Pro and higher)",
  },
  "workspaces.planHighlightOrganization": {
    message:
      "Eine Organisation mit weiteren Workspaces, zusätzlichen Rollen und Regeln für eingehende IPs",
    description:
      "A highlight in the confirmation's plan comparison (w3/m708): what an organization adds (Scale and higher, ADR115)",
  },
  "workspaces.planBlockerMemberLimitTitle": {
    message: "Zu viele Benutzer im Team.",
    description:
      "Render's plan rule on its plan page (w3/m708): title when the workspace has more people than the plan seats",
  },
  "workspaces.planBlockerMemberLimitOne": {
    message: "{plan}-Workspaces können nur 1 Benutzer haben.",
    description:
      "Render's plan rule on its plan page (w3/m708): a plan with one seat; {plan} is the plan's name",
  },
  "workspaces.planBlockerMemberLimitMany": {
    message: "{plan}-Workspaces können höchstens {limit} Benutzer haben.",
    description:
      "Render's plan rule on its plan page (w3/m708): a plan with several seats; {plan} is the plan's name, {limit} its seats",
  },
  "workspaces.planBlockerUpdateTeamMembers": {
    message: "Teammitglieder bearbeiten",
    description:
      "Render's plan rule on its plan page (w3/m708): link to Workspace Settings' Team section",
  },
  "workspaces.planBlockerServiceLimitTitle": {
    message: "Zu viele Services im Workspace.",
    description:
      "Render's plan rule on its plan page (w3/m708): title when the workspace has more services than the plan allows",
  },
  "workspaces.planBlockerServiceLimit": {
    message: "{plan}-Workspaces können höchstens {limit} Services haben.",
    description:
      "Render's plan rule on its plan page (w3/m708): the plan's service cap; {plan} is the plan's name, {limit} its cap",
  },
  "workspaces.planBlockerUpdateServices": {
    message: "Services bearbeiten",
    description:
      "Render's plan rule on its plan page (w3/m708): link to the workspace's services",
  },
  "workspaces.planBlockerWorkspaceLimitTitle": {
    message: "Zu viele Hobby-Workspaces.",
    description:
      "Render's plan rule on its plan page (w3/m708): title when the caller already has the most Hobby workspaces allowed",
  },
  "workspaces.planBlockerWorkspaceLimit": {
    message:
      "Du kannst nicht mehr als {limit} Hobby-Workspaces haben. Wechsle auf einen höheren Plan oder lösche einen anderen Hobby-Workspace.",
    description:
      "Render's plan rule on its plan page (w3/m708): the cap on a person's Hobby workspaces; {limit} is the cap",
  },
  "workspaces.planBlockerWorkspaceLimitsDocs": {
    message: "Workspace-Limits",
    description:
      "Render's plan rule on its plan page (w3/m708): link to bex's docs on workspace limits",
  },
  "workspaces.planBlockerWorkspacesTitle": {
    message: "Zu viele Workspaces.",
    description:
      "Render's plan rule on its plan page (w3/m708): title when an org primary's downgrade leaves secondary workspaces",
  },
  "workspaces.planBlockerWorkspaces": {
    message: "{plan} unterstützt nicht mehr als einen Workspace.",
    description:
      "Render's plan rule on its plan page (w3/m708): a plan without an organization; {plan} is the plan's name",
  },
  "workspaces.planBlockerUpdateWorkspaces": {
    message: "Workspaces bearbeiten",
    description:
      "Render's plan rule on its plan page (w3/m708): link to the organization's workspaces",
  },
  "workspaces.planBlockerRolesTitle": {
    message:
      "Downgrade nicht möglich, solange nicht verfügbare Rollen verwendet werden",
    description:
      "Render's plan rule on its plan page (w3/m708): title when members or invites hold roles the plan does not offer",
  },
  "workspaces.planBlockerRolesOne": {
    message:
      "{plan} unterstützt die Rolle {roles} nicht. Um deinen Workspace herabzustufen, ändere zuerst betroffene Teammitglieder und ausstehende Einladungen auf Developer oder Admin.",
    description:
      "Render's plan rule on its plan page (w3/m708): one role the plan lacks; {plan} is the plan's name, {roles} the role",
  },
  "workspaces.planBlockerRolesMany": {
    message:
      "{plan} unterstützt die Rollen {roles} nicht. Um deinen Workspace herabzustufen, ändere zuerst betroffene Teammitglieder und ausstehende Einladungen auf Developer oder Admin.",
    description:
      "Render's plan rule on its plan page (w3/m708): several roles the plan lacks; {plan} is the plan's name, {roles} the roles",
  },
  "workspaces.planBlockerIpRulesTitle": {
    message: "IP-Allowlists müssen vor dem Downgrade entfernt werden.",
    description:
      "Render's plan rule on its plan page (w3/m708): title when inbound IP rules stand in the way (Render's words for them on its confirmation)",
  },
  "workspaces.planBlockerIpRules": {
    message:
      "Entferne vor dem Planwechsel alle IP-Allowlist-Konfigurationen aus deinem Workspace, deinen Umgebungen und Services.",
    description:
      "Render's plan rule on its plan page (w3/m708): what to remove for planBlockerIpRulesTitle",
  },
  "workspaces.planBlockerUpdateIpRules": {
    message: "Regeln für eingehende IPs bearbeiten",
    description:
      "Render's plan rule on its plan page (w3/m708): link to Workspace Settings' inbound IP rules",
  },
  "workspaces.planBlockerOtherTitle": {
    message: "Dieser Plan kann noch nicht ausgewählt werden.",
    description:
      "Render's plan rule on its plan page (w3/m708): title of a refusal kind this dashboard does not know yet",
  },
  "workspaces.planBlockerOther": {
    message: "Dieser Workspace erfüllt die Limits des Plans {plan} noch nicht.",
    description:
      "Render's plan rule on its plan page (w3/m708): line under planBlockerOtherTitle; {plan} is the plan's name",
  },
  "workspaces.paywallUpgrade": {
    message: "Upgraden",
    description:
      "A plan paywall's button to the workspace's change-plan dialog (Render's words; environments per project, services per workspace)",
  },
  "workspaces.paywallLearnMore": {
    message: "Mehr erfahren",
    description:
      "A plan paywall's link to the docs on the limit (Render's words)",
  },
};

export default deWorkspaces;
