const deWorkspaces: Record<string, string> = {
  "workspaces.idCopied": "Workspace-ID kopiert",
  "workspaces.idCopyFailed": "Workspace-ID konnte nicht kopiert werden",
  "workspaces.switcherEmpty": "Workspace auswählen",
  "workspaces.switcherLabel": "Workspaces",
  "workspaces.switcherBilling": "Abrechnung",
  "workspaces.switcherSettings": "Workspace-Einstellungen",
  "workspaces.switcherNew": "+ Neuer Workspace",
  "workspaces.newTitle": "Neuer Workspace",
  "workspaces.planPickerLabel": "Tarif",
  "workspaces.planHobbyName": "Hobby",
  "workspaces.planHobbyBilling": "$0/Monat",
  "workspaces.planHobbyDescription": "Für Einzelpersonen zum Einstieg.",
  "workspaces.planHobbyBulletMembers": "1 Mitglied",
  "workspaces.planHobbyBulletServices": "Bis zu 25 Services",
  "workspaces.planHobbyBulletWorkspaces": "5 Hobby-Workspaces pro Nutzer",
  "workspaces.planProName": "Pro",
  "workspaces.planProBilling": "$17.50/Monat",
  "workspaces.planProDescription":
    "Für kleine Teams, die gemeinsam ausliefern.",
  "workspaces.planProBulletMembers": "Unbegrenzt viele Mitglieder",
  "workspaces.planProBulletServices": "Unbegrenzt viele Services",
  "workspaces.planScaleName": "Scale",
  "workspaces.planScaleBilling": "$349.30/Monat pro Organisation",
  "workspaces.planScaleDescription":
    "Für wachsende Teams, die zusätzliche Rollen brauchen.",
  "workspaces.planScaleBulletMembers": "Unbegrenzt viele Mitglieder",
  "workspaces.planScaleBulletServices": "Unbegrenzt viele Services",
  "workspaces.planScaleBulletRoles":
    "Zusätzliche Rollen (Contributor, Betrachter, Abrechnung)",
  "workspaces.planEnterpriseName": "Enterprise",
  "workspaces.planEnterpriseBilling":
    "Individuelle Konditionen pro Organisation",
  "workspaces.planEnterpriseDescription": "Individuelle Limits und Support.",
  "workspaces.planEnterpriseBulletLimits": "Individuelle Limits",
  "workspaces.planEnterpriseBulletSupport": "Individueller Support",
  "workspaces.planSelect": "Tarif auswählen",
  "workspaces.planSelected": "Tarif ausgewählt",
  "workspaces.planUsageBillingNote":
    "Die Nutzung von Services und Datastores wird separat nach Ressourcenstufe abgerechnet.",
  "workspaces.createTitle": "Workspace erstellen",
  "workspaces.createDescription":
    "Wähle Details, Rechnungskontakt, Tarif und Zahlungsmethode.",
  "workspaces.detailsTitle": "Workspace-Details",
  "workspaces.billingEmail": "Abrechnungs-E-Mail",
  "workspaces.billingEmailHelp":
    "Belege und Abrechnungshinweise für diesen Workspace gehen hierhin.",
  "workspaces.billingEmailHobbyHelp":
    "Bei Hobby-Workspaces ist die Abrechnungs-E-Mail deine Konto-E-Mail.",
  "workspaces.billingEmailError": "Gib eine gültige Abrechnungs-E-Mail ein.",
  "workspaces.fieldSlug": "Workspace-Slug",
  "workspaces.fieldSlugHelp":
    "Ein eindeutiger Schlüssel für CLI und API. Kleinbuchstaben, Ziffern und Bindestriche, 1–30 Zeichen.",
  "workspaces.fieldSlugError":
    "Nur Kleinbuchstaben, Ziffern und Bindestriche, 1-30 Zeichen, kein Bindestrich am Anfang oder Ende.",
  "workspaces.paymentTitle": "Zahlungsmethode",
  "workspaces.paymentDescription":
    "Die Abrechnung ist für jeden Workspace eigenständig. Diese Zahlungsmethode gehört nur zum neuen Workspace.",
  "workspaces.paymentRequired":
    "Für diesen Workspace ist eine Zahlungsmethode erforderlich.",
  "workspaces.paymentOptional":
    "Füge jetzt eine Zahlungsmethode hinzu oder fahre ohne fort.",
  "workspaces.paymentSelfHosted":
    "Der Zahlungseinzug ist in dieser selbst gehosteten Installation deaktiviert.",
  "workspaces.paymentAdd": "Zahlungsmethode hinzufügen",
  "workspaces.paymentSave": "Zahlungsmethode speichern",
  "workspaces.paymentAdded":
    "Zahlungsmethode für diesen Workspace verifiziert.",
  "workspaces.paymentError":
    "Diese Zahlungsmethode konnte nicht verifiziert werden. Versuche es erneut.",
  "workspaces.fieldName": "Name",
  "workspaces.fieldDisplayNamePlaceholder": "z. B. Acme Staging",
  "workspaces.fieldNamePlaceholder": "z. B. acme-staging",
  "workspaces.fieldNameError":
    "Gib einen Namen mit 1–100 Zeichen ohne Zeilenumbrüche ein.",
  "workspaces.fieldPlan": "Tarif",
  "workspaces.createErrorTitle": "Workspace konnte nicht erstellt werden",
  "workspaces.createCancel": "Abbrechen",
  "workspaces.createCancelError":
    "Das Erstellen des Workspace konnte nicht abgebrochen werden. Versuche es erneut.",
  "workspaces.createSubmit": "Workspace erstellen",
  "workspaces.createSuccess": "{name} erstellt",
  "workspaces.createError": "Der Workspace konnte nicht erstellt werden",
  "workspaces.creationLoadError":
    "Die Workspace-Einrichtung konnte nicht geladen werden. Lade die Seite neu und versuche es erneut.",
  "workspaces.settingsTitle": "Workspace-Einstellungen",
  "workspaces.settingsDescription":
    "Benenne diesen Workspace um oder sieh dir seinen Tarif und seine Metadaten an.",
  "workspaces.settingsEmpty": "Kein Workspace ausgewählt.",
  "workspaces.settingsNavigation": "Einstellungsbereiche",
  "workspaces.fieldEmail": "E-Mail",
  "workspaces.fieldEmailHelp":
    "E-Mail-Adresse für Neuigkeiten zum Workspace, z. B. Systembenachrichtigungen.",
  "workspaces.fieldEmailVerified":
    "Benachrichtigungen gehen nur an eine Adresse, die ein Workspace-Mitglied bestätigt hat.",
  "workspaces.emailNoPermission":
    "Nur Workspace-Admins können die E-Mail-Adresse des Workspace ändern.",
  "workspaces.emailSaved": "E-Mail-Adresse des Workspace ist jetzt {email}",
  "workspaces.emailError":
    "Die E-Mail-Adresse des Workspace konnte nicht geändert werden",
  "workspaces.emailUnreadable":
    "Die E-Mail-Adresse des Workspace konnte nicht geladen werden.",
  "workspaces.renameSubmit": "Speichern",
  "workspaces.renameErrorTitle": "Workspace konnte nicht umbenannt werden",
  "workspaces.renameSuccess": "Umbenannt in {name}",
  "workspaces.renameError": "Der Workspace konnte nicht umbenannt werden",
  "workspaces.fieldId": "Workspace-ID",
  "workspaces.fieldCreatedAt": "Erstellt",
  "workspaces.dangerZoneTitle": "Gefahrenzone",
  "workspaces.dangerZoneDescription":
    "Dadurch werden alle Ressourcen und Daten deines Workspace gelöscht. Alle Services, Datastores und Umgebungsvariablen gehen verloren. Das kann nicht rückgängig gemacht werden.",
  "workspaces.deleteConfirmLabel": "Gib zur Bestätigung unten {phrase} ein.",
  "workspaces.deleteErrorTitle": "Workspace konnte nicht gelöscht werden",
  "workspaces.deleteSubmit": "Workspace löschen",
  "workspaces.deleteNoPermission":
    "Nur Workspace-Admins können diesen Workspace löschen.",
  "workspaces.deletePrimaryWorkspace":
    "Du kannst den primären Workspace deiner Organisation nicht löschen. Bitte führe zuerst ein Downgrade durch.",
  "workspaces.deleteOnlyWorkspace":
    "Du kannst deinen einzigen Workspace nicht löschen. Wenn du dein Konto löschen möchtest, gehe zu deinen Kontoeinstellungen.",
  "workspaces.deleteSuccess": "{name} gelöscht",
  "workspaces.deleteError": "Der Workspace konnte nicht gelöscht werden",
  "workspaces.changePlanTrigger": "Tarif ändern",
  "workspaces.generalTitle": "Allgemein",
  "workspaces.networkAccessTitle": "Netzwerkzugriff",
  "workspaces.networkAccessDescription":
    "Verwalten Sie den Netzwerkzugriff für Ihre auf bex gehostete Infrastruktur.",
  "workspaces.networkAccessReadDocs": "Dokumentation lesen",
  "workspaces.ipRulesTitle": "Eingehende IP-Regeln",
  "workspaces.ipRulesDescription":
    "Lege fest, welche IP-Adressen jeden Web Service, jede Static Site, jede Postgres-Datenbank und jede Key-Value-Instanz in diesem Workspace erreichen können. Diese Regeln gelten zusätzlich zu den Umgebungs- und Service-Regeln, daher muss eine Quelle auf jeder Ebene erlaubt sein. Private Services, Background Worker und Cron Jobs sind nicht betroffen.",
  "workspaces.ipRulesHint":
    "Gib einen CIDR-Block ein (z. B. 203.0.113.0/24) und drücke auf Quelle hinzufügen. Ohne Regeln wird gesamter eingehender Traffic blockiert; 0.0.0.0/0 und ::/0 erlauben jede IPv4- und IPv6-Quelle.",
  "workspaces.ipRulesBlocked":
    "Keine Regeln: Gesamter eingehender Traffic zu den Services und Datastores dieses Workspace wird blockiert. Füge 0.0.0.0/0 und ::/0 hinzu, um alle Quellen zu erlauben.",
  "workspaces.ipRulesOpen": "Offen für alle Quell-IPs",
  "workspaces.ipRulesScalePlanOnly":
    "Eingehende IP-Regeln für einen Workspace erfordern den Tarif Scale oder höher. Bereits festgelegte Regeln bleiben aktiv und können auf „alles erlauben“ zurückgesetzt werden.",
  "workspaces.ipRulesAdminOnly":
    "Nur Workspace-Admins können diese Regeln ändern.",
  "workspaces.ipRulesPlanRefused":
    "Der Tarif dieses Workspace enthält keine eingehenden IP-Regeln. Upgrade auf Scale oder höher, um Traffic einzuschränken; du kannst die Regeln jederzeit auf „alles erlauben“ zurücksetzen.",
  "workspaces.ipRulesUnreadable":
    "Die eingehenden IP-Regeln dieses Workspace konnten nicht geladen werden.",
  "workspaces.ipRulesResetAllowAll": "Auf „alles erlauben“ zurücksetzen",
  "workspaces.ipRulesCIDR": "Neuer CIDR-Block",
  "workspaces.ipRulesCIDRRule": "CIDR-Block für Regel {number}",
  "workspaces.ipRulesDescriptionLabel": "Beschreibung der neuen Regel",
  "workspaces.ipRulesDescriptionRule": "Beschreibung für Regel {number}",
  "workspaces.ipRulesDescriptionPlaceholder": "Beschreibung (optional)",
  "workspaces.ipRulesAdd": "Quelle hinzufügen",
  "workspaces.ipRulesCancel": "Abbrechen",
  "workspaces.ipRulesSave": "Regeln speichern",
  "workspaces.ipRulesInvalid":
    "Gib eindeutige, gültige IPv4- oder IPv6-CIDR-Blöcke ein.",
  "workspaces.ipRulesRemove": "{cidr} entfernen",
  "workspaces.ipRulesMoveUp": "{cidr} nach oben verschieben",
  "workspaces.ipRulesMoveDown": "{cidr} nach unten verschieben",
  "workspaces.ipRulesSaved": "Eingehende IP-Regeln gespeichert",
  "workspaces.ipRulesSaveErrorTitle":
    "Eingehende IP-Regeln konnten nicht gespeichert werden",
  "workspaces.ipRulesSaveError":
    "Die eingehenden IP-Regeln konnten nicht gespeichert werden. Bitte versuche es erneut.",
  "workspaces.twoFactorTitle": "Zwei-Faktor-Authentifizierung",
  "workspaces.twoFactorDescription":
    "Mitglieder ohne Zwei-Faktor-Authentifizierung (2FA) können nicht auf die Ressourcen oder Einstellungen dieses Workspace zugreifen, bis sie sie aktivieren. Ihre API-Schlüssel und SSH-Schlüssel sind bis dahin ebenfalls gesperrt.",
  "workspaces.twoFactorSwitchLabel":
    "Zwei-Faktor-Authentifizierung (2FA) erzwingen",
  "workspaces.loginRequirementStatusRequired": "Erforderlich",
  "workspaces.loginRequirementStatusNotRequired": "Nicht erforderlich",
  "workspaces.loginRequirementAdminOnly":
    "Nur Workspace-Admins können diese Einstellung ändern.",
  "workspaces.twoFactorProPlanOnly":
    "Das Erzwingen der Zwei-Faktor-Authentifizierung erfordert den Tarif Pro oder höher. Ein Workspace, der sie bereits erzwingt, behält sie, bis ein Admin sie ausschaltet.",
  "workspaces.twoFactorErrorTitle":
    "Die Zwei-Faktor-Einstellung konnte nicht geändert werden",
  "workspaces.twoFactorError":
    "Die Zwei-Faktor-Einstellung konnte nicht geändert werden. Versuche es erneut.",
  "workspaces.twoFactorUnenforceError":
    "Das tut uns leid. Wir konnten die erzwungene Zwei-Faktor-Authentifizierung für dieses Team nicht aufheben. Erneut versuchen?",
  "workspaces.twoFactorErrorUnavailable":
    "Die Erzwingung der Zwei-Faktor-Authentifizierung ist in dieser Installation nicht verfügbar und kann daher nicht aktiviert werden.",
  "workspaces.googleLoginTitle": "Google-Anmeldung",
  "workspaces.googleLoginDescription":
    "Mitglieder, die sich nicht mit dem Google-Konto ihrer bex-E-Mail-Adresse anmelden, können nicht auf die Ressourcen oder Einstellungen dieses Workspace zugreifen. API-Schlüssel und SSH-Schlüssel, die bei einer anderen Anmeldung erstellt wurden, sind ebenfalls gesperrt.",
  "workspaces.googleLoginSwitchLabel": "Google-Anmeldung erzwingen",
  "workspaces.googleLoginProPlanOnly":
    "Das Erzwingen der Google-Anmeldung erfordert den Tarif Pro oder höher. Ein Workspace, der sie bereits erzwingt, behält sie, bis ein Admin sie ausschaltet.",
  "workspaces.googleLoginErrorTitle":
    "Die Einstellung zur Google-Anmeldung konnte nicht geändert werden",
  "workspaces.googleLoginError":
    "Die Einstellung zur Google-Anmeldung konnte nicht geändert werden. Versuche es erneut.",
  "workspaces.googleLoginUnenforceError":
    "Die erzwungene Google-Anmeldung konnte nicht aufgehoben werden. Versuche es erneut.",
  "workspaces.googleLoginErrorUnavailable":
    "Die Erzwingung der Google-Anmeldung ist in dieser Installation nicht verfügbar und kann daher nicht aktiviert werden.",
  "workspaces.googleLoginSignIn": "Mit Google anmelden",
  "workspaces.googleLoginSignInError":
    "Die Anmeldung mit Google konnte nicht gestartet werden. Versuche es erneut.",
  "workspaces.loginPreconditionTitleTwoFactor":
    "Du hast die Zwei-Faktor-Authentifizierung nicht aktiviert",
  "workspaces.loginPreconditionBodyTwoFactor":
    "Du kannst die Zwei-Faktor-Authentifizierung für dein Team erst erzwingen, wenn du sie für dich selbst aktiviert hast.",
  "workspaces.loginPreconditionActionTwoFactor": "Zu den Einstellungen",
  "workspaces.loginPreconditionTitleGoogleLogin":
    "Du hast dich nicht mit Google angemeldet",
  "workspaces.loginPreconditionBodyGoogleLogin":
    "Du kannst Single Sign-On für dein Team erst erzwingen, wenn du dich mit Google angemeldet hast.",
  "workspaces.loginEnforceTitleTwoFactor":
    "Zwei-Faktor-Authentifizierung für das ganze Team verbindlich machen",
  "workspaces.loginEnforceTitleGoogleLogin":
    "Single Sign-On mit Google für das ganze Team verbindlich machen",
  "workspaces.loginEnforceLoseTwoFactor":
    "Mitglieder ohne aktivierte Zwei-Faktor-Authentifizierung {loseAccess} auf den Workspace und seine Ressourcen.",
  "workspaces.loginEnforceLoseGoogleLogin":
    "Mitglieder, die sich nicht mit Google angemeldet haben, {loseAccess} auf den Workspace und seine Ressourcen.",
  "workspaces.loginEnforceLoseAccess": "verlieren den Zugriff",
  "workspaces.loginEnforceForwardTwoFactor":
    "Mitglieder müssen künftig die Zwei-Faktor-Authentifizierung aktivieren, um auf dieses Team und seine Ressourcen zuzugreifen.",
  "workspaces.loginEnforceForwardGoogleLogin":
    "Mitglieder müssen sich künftig mit Google anmelden, um auf dieses Team und seine Ressourcen zuzugreifen.",
  "workspaces.loginEnforceLosing_one":
    "{count} Mitglied verliert den Zugriff auf diesen Workspace",
  "workspaces.loginEnforceLosing_other":
    "{count} Mitglieder verlieren den Zugriff auf diesen Workspace",
  "workspaces.loginEnforceErrorTwoFactor":
    "Das tut uns leid. Wir konnten die Zwei-Faktor-Authentifizierung für dieses Team nicht erzwingen. Erneut versuchen?",
  "workspaces.loginEnforceErrorGoogleLogin":
    "Das tut uns leid. Wir konnten Single Sign-On mit Google für dieses Team nicht erzwingen. Erneut versuchen?",
  "workspaces.loginEnforceAction": "Bestätigen und erzwingen",
  "workspaces.loginImpactRegionLabel": "Wer den Zugriff verlieren würde",
  "workspaces.loginImpactChecking": "Prüfe, wer den Zugriff verlieren würde …",
  "workspaces.loginImpactError":
    "Konnte nicht prüfen, wer den Zugriff verlieren würde. Du kannst es trotzdem aktivieren.",
  "workspaces.loginImpactNobody":
    "Niemand würde den Zugriff verlieren: Alle Mitglieder erfüllen diese Anforderung, und kein API-Schlüssel oder SSH-Schlüssel würde aufhören zu funktionieren.",
  "workspaces.loginImpactMembersTwoFactor":
    "Jedes aufgeführte Mitglied verliert den Zugriff, bis es die Zwei-Faktor-Authentifizierung aktiviert. Jeder aufgeführte API-Schlüssel und SSH-Schlüssel funktioniert nicht mehr, bis sein Besitzer sie aktiviert.",
  "workspaces.loginImpactMembersGoogleLogin":
    "Jedes aufgeführte Mitglied verliert den Zugriff, bis es sich mit dem Google-Konto seiner bex-E-Mail-Adresse anmeldet. Jeder aufgeführte API-Schlüssel und SSH-Schlüssel funktioniert nicht mehr; sein Besitzer kann nach der Anmeldung mit Google einen neuen erstellen.",
  "workspaces.loginImpactLosesAccess": "Verliert Zugriff",
  "workspaces.loginImpactKeepsAccess": "Behält Zugriff",
  "workspaces.loginImpactApiKey": "API-Schlüssel {name}",
  "workspaces.loginImpactApiKeyInWorkspace":
    "API-Schlüssel {name} in {workspace}",
  "workspaces.loginImpactSshKey": "SSH-Schlüssel {name}",
  "workspaces.loginImpactUnattributed":
    "API-Schlüssel ohne erfassten Ersteller oder mit einem Ersteller, der kein Mitglied mehr ist, funktionieren nicht mehr:",
  "workspaces.loginImpactGoogleSessions":
    "Mitglieder, die die Anforderung erfüllen, aber gerade anders angemeldet sind, werden gebeten, sich mit Google anzumelden.",
  "workspaces.loginNoticeMembers_one": "{count} Mitglied",
  "workspaces.loginNoticeMembers_other": "{count} Mitglieder",
  "workspaces.loginNoticeTwoFactor_one":
    "{members} deines Teams hat die Zwei-Faktor-Authentifizierung noch nicht aktiviert.",
  "workspaces.loginNoticeTwoFactor_other":
    "{members} deines Teams haben die Zwei-Faktor-Authentifizierung noch nicht aktiviert.",
  "workspaces.loginNoticeGoogleLogin_one":
    "{members} deines Teams hat sich noch nicht mit Google angemeldet.",
  "workspaces.loginNoticeGoogleLogin_other":
    "{members} deines Teams haben sich noch nicht mit Google angemeldet.",
  "workspaces.loginNoticeViewMembers_one": "Mitglied anzeigen",
  "workspaces.loginNoticeViewMembers_other": "Mitglieder anzeigen",
  "workspaces.loginNoticeAllMembers": "Alle Mitglieder",
  "workspaces.loginNoticeAllTwoFactor":
    "{members} deines Teams haben die Zwei-Faktor-Authentifizierung aktiviert!",
  "workspaces.loginNoticeAllGoogleLogin":
    "{members} deines Teams haben sich mit Google angemeldet!",
  "workspaces.loginMembersTitleTwoFactor":
    "Mitglieder ohne Zwei-Faktor-Authentifizierung",
  "workspaces.loginMembersTitleGoogleLogin": "Mitglieder ohne Google-Anmeldung",
  "workspaces.loginMembersDescription_one":
    "Diesem Mitglied ist der Zugriff auf diesen Team-Workspace und seine Ressourcen derzeit untersagt.",
  "workspaces.loginMembersDescription_other":
    "Diesen Mitgliedern ist der Zugriff auf diesen Team-Workspace und seine Ressourcen derzeit untersagt.",
  "workspaces.twoFactorRemindTitle_one":
    "Diesen Benutzer daran erinnern, 2FA zu aktivieren?",
  "workspaces.twoFactorRemindTitle_other":
    "Diese Benutzer daran erinnern, 2FA zu aktivieren?",
  "workspaces.twoFactorRemindBody_one":
    "Sende diesem Benutzer eine Erinnerung per E-Mail.",
  "workspaces.twoFactorRemindBody_other":
    "Sende diesen Benutzern Erinnerungen per E-Mail.",
  "workspaces.twoFactorRemindAction_one": "Erinnerung senden",
  "workspaces.twoFactorRemindAction_other": "Erinnerungen senden",
  "workspaces.twoFactorRemindError":
    "Das tut uns leid. Wir konnten diesen Teammitgliedern keine Erinnerungen senden. Erneut versuchen?",
  "workspaces.twoFactorRemindSentToast":
    "Erinnerungen per E-Mail an Mitglieder ohne Zwei-Faktor-Authentifizierung gesendet!",
  "workspaces.twoFactorRemindLimitTitle": "Erinnerungslimit erreicht!",
  "workspaces.twoFactorRemindLimitBody":
    "Wir haben heute bereits Erinnerungen gesendet. Du kannst morgen wieder Erinnerungen senden.",
  "workspaces.twoFactorConfirmReminder_one":
    "Dieses Mitglied erhält eine Erinnerung, 2FA zu aktivieren.",
  "workspaces.twoFactorConfirmReminder_other":
    "Diese Mitglieder erhalten Erinnerungen, 2FA zu aktivieren.",
  "workspaces.overlappingDeployPolicyTitle":
    "Richtlinie für überlappende Deployments",
  "workspaces.overlappingDeployPolicyDescription":
    "Lege fest, was passiert, wenn das Deployment eines Service ausgelöst wird, während noch ein anderes Deployment desselben Service läuft.",
  "workspaces.overlappingDeployPolicyWait": "Warten",
  "workspaces.overlappingDeployPolicyWaitDescription":
    "Lasse das laufende Deployment abschließen und fahre dann direkt mit dem zuletzt ausgelösten Deployment fort.",
  "workspaces.overlappingDeployPolicyOverride": "Überschreiben",
  "workspaces.overlappingDeployPolicyOverrideDescription":
    "Das laufende Deployment sofort abbrechen und das neue starten.",
  "workspaces.overlappingDeployPolicySave": "Speichern",
  "workspaces.overlappingDeployPolicySaving": "Wird gespeichert…",
  "workspaces.overlappingDeployPolicySaved":
    "Richtlinie für überlappende Deployments gespeichert",
  "workspaces.overlappingDeployPolicyError":
    "Die Richtlinie für überlappende Deployments konnte nicht gespeichert werden. Bitte versuche es erneut.",
  "workspaces.overlappingDeployPolicyAdminOnly":
    "Nur Workspace-Admins können diese Richtlinie ändern.",
  "workspaces.orgDowngradePersonRole": "{person} ({role})",
  "workspaces.orgDowngradeIpRuleWorkspace": "dieser Workspace",
  "workspaces.orgDowngradeIpRuleEnvironment": "Umgebung {name}",
  "workspaces.orgDowngradeIpRuleService": "Service {name}",
  "workspaces.orgPlanOnPrimaryError":
    "Der Tarif dieses Workspace ist der Tarif seiner Organisation. Ändere ihn im primären Workspace der Organisation.",
  "workspaces.orgPlanSecondaryNote":
    "Im Tarif deiner Organisation enthalten. Der primäre Workspace der Organisation verwaltet Tarif und Abrechnung.",
  "workspaces.orgPlanPrimarySettingsLink": "Zum primären Workspace",
  "workspaces.orgPlanPrimaryBillingLink":
    "Zur Abrechnung des primären Workspace",
  "workspaces.privacyTitle": "Workspace-Sichtbarkeit",
  "workspaces.privacyDescription":
    "Wähle, wer aus deiner Organisation diesem Workspace beitreten kann.",
  "workspaces.privacyPublic": "Öffentlich",
  "workspaces.privacyPublicDescription":
    "Jedes Mitglied deiner Organisation kann sich selbst zu diesem Workspace hinzufügen.",
  "workspaces.privacyInviteOnly": "Nur auf Einladung",
  "workspaces.privacyInviteOnlyDescription":
    "Nur Workspace-Admins können Personen zu diesem Workspace einladen.",
  "workspaces.privacySave": "Speichern",
  "workspaces.privacySaving": "Wird gespeichert…",
  "workspaces.privacySaved": "Workspace-Sichtbarkeit gespeichert",
  "workspaces.privacyError":
    "Die Workspace-Sichtbarkeit konnte nicht gespeichert werden. Bitte versuche es erneut.",
  "workspaces.loginRequirementRequiredByOrganization":
    "Von {organization} in allen Workspaces der Organisation verlangt.",
  "workspaces.loginRequirementOrganizationSettingsLink":
    "In den Einstellungen der Organisation ändern",
  "workspaces.loginMethodRequiredByOrganization":
    "{organization} erfordert die Anmeldung mit {methods} in allen Workspaces.",
  "workspaces.loginMethodRequiredTitle":
    "Melde dich mit {methods} an, um auf dieses Team zuzugreifen",
  "workspaces.loginMethodRequiredBody":
    "Für dieses Team ist die Anmeldung mit {methods} erforderlich. Bis du dich mit der richtigen Methode anmeldest, kannst du nicht auf dieses Team zugreifen.",
  "workspaces.requiredDialogSettings": "Zu den Einstellungen",
  "workspaces.loginMethodRequiredSignOut": "Abmelden und erneut anmelden",
  "workspaces.twoFactorRequiredTitle":
    "Aktiviere die Zwei-Faktor-Authentifizierung, um auf dieses Team zuzugreifen",
  "workspaces.twoFactorRequiredBody":
    "Für dieses Team ist die Zwei-Faktor-Authentifizierung erforderlich. Bis du sie für dein persönliches Konto aktivierst, kannst du nicht auf dieses Team zugreifen.",
  "workspaces.twoFactorSetupTitle":
    "Zeit, die Zwei-Faktor-Authentifizierung für dein Konto einzurichten",
  "workspaces.twoFactorSetupBodyOne":
    "Dein Team erfordert jetzt die Zwei-Faktor-Authentifizierung. Bis du 2FA aktivierst, kannst du nicht auf das Team und seine Ressourcen zugreifen.",
  "workspaces.twoFactorSetupBodyMany":
    "Deine Teams erfordern jetzt die Zwei-Faktor-Authentifizierung. Bis du 2FA aktivierst, kannst du nicht auf diese Teams und ihre Ressourcen zugreifen.",
  "workspaces.loginMethodNamePassword": "deiner E-Mail und deinem Passwort",
  "workspaces.loginMethodNameGoogle": "Google",
  "workspaces.updatePlanPageTitle": "Plan ändern",
  "workspaces.updatePlanTitle": "Plan für {name} ändern",
  "workspaces.updatePlanConfirmTitle": "Plan für {name} ändern",
  "workspaces.updatePlanBack": "Zurück",
  "workspaces.updatePlanSelectTitle": "Plan auswählen",
  "workspaces.updatePlanCompare":
    "Mehr über die Pläne erfährst du und vergleichen kannst du sie auf unserer {link}.",
  "workspaces.updatePlanPricingLink": "Preisseite",
  "workspaces.updatePlanPaymentTitle": "Zahlungsmethode",
  "workspaces.updatePlanCardRequired":
    "Für diesen Workspace-Plan ist eine Karte für kostenpflichtige Services und Rechenleistung erforderlich.",
  "workspaces.updatePlanHowBillingWorks": "So funktioniert die Abrechnung",
  "workspaces.updatePlanWorkspaceBillingTitle": "Workspace-Abrechnung",
  "workspaces.updatePlanWorkspaceBillingBody":
    "Die Abrechnung erfolgt für jeden Workspace einzeln. Deine Karte wird mit den Gebühren für kostenpflichtige Services oder Rechenleistung in diesem Workspace belastet.",
  "workspaces.updatePlanErrorsSummary":
    "Deine Auswahl enthält Fehler. Bitte prüfe und behebe sie, um fortzufahren.",
  "workspaces.updatePlanErrorPrefix": "Ein Fehler ist aufgetreten. {message}",
  "workspaces.updatePlanPaymentRequired":
    "Füge eine gültige Karte hinzu, um auf einen kostenpflichtigen Plan zu wechseln.",
  "workspaces.updatePlanServerError":
    "Serverfehler beim Absenden. Bitte versuche es erneut",
  "workspaces.updatePlanSubmit": "Plan auswählen",
  "workspaces.updatePlanCancel": "Abbrechen",
  "workspaces.updatePlanNoPermission":
    "Deine Rolle kann den Plan dieses Workspace nicht ändern. Wende dich an einen Workspace-Admin.",
  "workspaces.planCurrentBadge": "Aktueller Plan",
  "workspaces.planNewBadge": "Neuer Plan",
  "workspaces.planContact": "Kontakt aufnehmen",
  "workspaces.updatePlanSummaryTitle": "Übersicht des neuen Plans",
  "workspaces.updatePlanConfirmDowngradeTitle": "Downgrade bestätigen",
  "workspaces.updatePlanConfirmChangesIncluding":
    "Um die Änderungen an deinem Plan einzuleiten, darunter:",
  "workspaces.updatePlanConfirmTypeAfterList":
    "Gib {phrase} in das Textfeld ein und klicke auf die Bestätigungsschaltfläche.",
  "workspaces.updatePlanConfirmType":
    "Um die Änderungen an deinem Plan einzuleiten, gib {phrase} in das Textfeld ein und klicke auf die Bestätigungsschaltfläche.",
  "workspaces.updatePlanConfirmSubmit": "Bestätigen",
  "workspaces.updatePlanErrorTitle": "Ein Fehler ist aufgetreten.",
  "workspaces.updatePlanError": "Fehler beim Aktualisieren des Plans.",
  "workspaces.updatePlanRemovesOrganization": "Die Organisation wird entfernt.",
  "workspaces.updatePlanRemovesOrganizationDetail":
    "Ihre Funktionen auf Organisationsebene enden, und dieser Workspace besteht als eigenständiger Workspace weiter.",
  "workspaces.planEffectItemsAndMore_one": "{items} und {count} weiterer",
  "workspaces.planEffectItemsAndMore_other": "{items} und {count} weitere",
  "workspaces.planEffectOrgLoginEnforcementLead":
    "Die Anmeldeerzwingung auf Organisationsebene wird entfernt.",
  "workspaces.planEffectOrgLoginEnforcementDetail":
    "Teammitglieder können andere Anmeldemethoden entsprechend den Workspace-Anmeldeeinstellungen verwenden.",
  "workspaces.planEffectLoginEnforcementLead":
    "Die Anmeldeerzwingung des Workspace wird deaktiviert.",
  "workspaces.planEffectLoginEnforcementDetail":
    "Mitglieder können sich ohne {list} anmelden.",
  "workspaces.planEffectLoginEnforcementTwoFactor":
    "Zwei-Faktor-Authentifizierung",
  "workspaces.planEffectLoginEnforcementGoogleLogin": "Google-Anmeldung",
  "workspaces.planEffectPitrRetentionLead":
    "Der Aufbewahrungszeitraum für Point-in-Time-Recovery wird von {from} Tagen auf {to} Tage verkürzt.",
  "workspaces.planEffectPitrRetentionDetail":
    "Kostenpflichtige Postgres-Datenbanken lassen sich nur innerhalb der letzten {to} Tage wiederherstellen.",
  "workspaces.planEffectPitrRetentionAffectedDetail_one":
    "Betrifft {count} Datenbank ({list}).",
  "workspaces.planEffectPitrRetentionAffectedDetail_other":
    "Betrifft {count} Datenbanken ({list}).",
  "workspaces.planEffectLogsMetricsRetentionLead":
    "Die Aufbewahrung von Logs und Metriken wird von {from} Tagen auf {to} Tage verkürzt.",
  "workspaces.planEffectLogsMetricsRetentionDetail":
    "Logs und Metriken, die älter als {to} Tage sind, sind nicht mehr verfügbar.",
  "workspaces.planEffectKeptBuildsLead":
    "Die für sofortiges Rollback aufbewahrten Builds werden von {from} auf {to} reduziert.",
  "workspaces.planEffectKeptBuildsDetail":
    "Ältere Builds über die {to} neuesten pro Dienst hinaus werden entfernt.",
  "workspaces.planEffectAutoscalingActiveLead":
    "Die automatische Skalierung wird deaktiviert",
  "workspaces.planEffectAutoscalingActiveDetail_one":
    "für {count} aktiven Dienst ({list}). Der Dienst kehrt zur manuell festgelegten Instanzanzahl zurück.",
  "workspaces.planEffectAutoscalingActiveDetail_other":
    "für {count} aktive Dienste ({list}). Die Dienste kehren zu ihrer manuell festgelegten Instanzanzahl zurück.",
  "workspaces.planEffectAutoscalingUnavailableLead":
    "Autoscaling ist nicht verfügbar.",
  "workspaces.planEffectAutoscalingUnavailableDetail":
    "Künftig kannst du die Anzahl der Instanzen manuell festlegen.",
  "workspaces.planEffectWebhooksExistingLead":
    "Neue Webhooks sind nicht verfügbar.",
  "workspaces.planEffectWebhooksExistingDetail":
    "Bestehende Webhooks ({list}) senden weiter, aber du kannst keine neuen hinzufügen.",
  "workspaces.planEffectWebhooksUnavailableLead":
    "Webhooks sind nicht verfügbar.",
  "workspaces.planEffectWebhooksUnavailableDetail":
    "Im Hobby-Plan kannst du keine Webhook-Ziele hinzufügen.",
  "workspaces.planEffectWebhooksLimitLead":
    "Das Limit für Webhook-Ziele sinkt von {from} auf {to}.",
  "workspaces.planEffectWebhooksLimitExistingDetail":
    "Bestehende Webhooks ({list}) senden weiter, aber du kannst erst dann weitere hinzufügen, wenn du weniger als {to} hast.",
  "workspaces.planEffectWebhooksLimitOneDetail":
    "Du kannst bis zu {to} Webhook-Ziel konfigurieren.",
  "workspaces.planEffectWebhooksLimitManyDetail":
    "Du kannst bis zu {to} Webhook-Ziele konfigurieren.",
  "workspaces.planEffectRequestLogsLead":
    "HTTP-Anfrageprotokolle und Antwortlatenzmetriken sind nicht verfügbar.",
  "workspaces.planEffectRequestLogsDetail":
    "Hobby-Workspaces enthalten nur einfache Anwendungslogs und Ressourcenmetriken.",
  "workspaces.planEffectAuditLogsLead":
    "Workspace-Audit-Logs sind nicht verfügbar.",
  "workspaces.planEffectAuditLogsDetail":
    "Ein späteres Upgrade beginnt eine neue Audit-Log-Historie ab dem Upgrade-Datum.",
  "workspaces.planEffectManagedOidcLead":
    "Managed-OIDC-Token werden nicht mehr eingebunden",
  "workspaces.planEffectManagedOidcDetail_one":
    "beim nächsten Deploy für {count} Dienst ({list}).",
  "workspaces.planEffectManagedOidcDetail_other":
    "beim nächsten Deploy für {count} Dienste ({list}).",
  "workspaces.planEffectBillingEmailLead":
    "Die benutzerdefinierte Abrechnungs-E-Mail wird zurückgesetzt.",
  "workspaces.planEffectBillingEmailDetail":
    "Rechnungen und Abrechnungshinweise gehen an die Konto-E-Mail des Workspace-Eigentümers.",
  "workspaces.planEffectCustomDomainsLead":
    "Benutzerdefinierte Domains über {to} hinaus werden abgerechnet.",
  "workspaces.planEffectCustomDomainsDetail":
    "Dieser Workspace hat derzeit {from} benutzerdefinierte Domains; Domains über die {to} enthaltenen hinaus kosten {price}/Domain pro Monat.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_one":
    "{count} Workspace ({list}) überschreitet die {to} enthaltenen benutzerdefinierten Domains; Domains über {to} pro Workspace hinaus kosten {price}/Domain pro Monat.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_other":
    "{count} Workspaces ({list}) überschreiten die {to} enthaltenen benutzerdefinierten Domains; Domains über {to} pro Workspace hinaus kosten {price}/Domain pro Monat.",
  "workspaces.planEffectAgentIdleTimeoutLead":
    "Benutzerdefinierte Leerlauf-Timeouts für Agent-Sitzungen sind nicht verfügbar.",
  "workspaces.planEffectAgentIdleTimeoutDetail":
    "Neue Agent-Sitzungen verwenden das Standard-Leerlauf-Timeout von 5 Minuten.",
  "workspaces.planUpdated": "Dein Workspace nutzt jetzt den Plan {plan}.",
  "workspaces.planUpdatedWelcome": "Willkommen im Plan {plan}.",
  "workspaces.planComparisonCurrent": "Aktueller Plan",
  "workspaces.planComparisonNew": "Neuer Plan",
  "workspaces.planComparisonHighlights": "Highlights",
  "workspaces.planComparisonMissing": "Nicht enthalten:",
  "workspaces.planHighlightJustForMe": "Nur für mich",
  "workspaces.planHighlightUnlimitedMembers": "Unbegrenzt viele Teammitglieder",
  "workspaces.planHighlightIncludedDomains":
    "{included} Custom Domains inklusive, danach {price}/Domain",
  "workspaces.planHighlightUnlimitedDomains": "Unbegrenzt viele Custom Domains",
  "workspaces.planHighlightTwoEnvironments": "2 Umgebungen pro Projekt",
  "workspaces.planHighlightUnlimitedEnvironments":
    "Unbegrenzt viele Projekte und Umgebungen",
  "workspaces.planHighlightRetention":
    "{days}-Tage-Fenster für Logs und Metriken",
  "workspaces.planHighlightBasicLogs": "Einfache Logs und Metriken",
  "workspaces.planHighlightRequestLogs":
    "HTTP-Request-Logs und Antwortzeit-Metriken",
  "workspaces.planHighlightKeptBuilds":
    "{builds} aufbewahrte Builds für sofortiges Rollback",
  "workspaces.planHighlightAuditLogs": "Workspace-Audit-Logs",
  "workspaces.planHighlightOrganization":
    "Eine Organisation mit weiteren Workspaces, zusätzlichen Rollen und Regeln für eingehende IPs",
  "workspaces.planBlockerMemberLimitTitle": "Zu viele Benutzer im Team.",
  "workspaces.planBlockerMemberLimitOne":
    "{plan}-Workspaces können nur 1 Benutzer haben.",
  "workspaces.planBlockerMemberLimitMany":
    "{plan}-Workspaces können höchstens {limit} Benutzer haben.",
  "workspaces.planBlockerUpdateTeamMembers": "Teammitglieder bearbeiten",
  "workspaces.planBlockerServiceLimitTitle": "Zu viele Services im Workspace.",
  "workspaces.planBlockerServiceLimit":
    "{plan}-Workspaces können höchstens {limit} Services haben.",
  "workspaces.planBlockerUpdateServices": "Services bearbeiten",
  "workspaces.planBlockerWorkspaceLimitTitle": "Zu viele Hobby-Workspaces.",
  "workspaces.planBlockerWorkspaceLimit":
    "Du kannst nicht mehr als {limit} Hobby-Workspaces haben. Wechsle auf einen höheren Plan oder lösche einen anderen Hobby-Workspace.",
  "workspaces.planBlockerWorkspaceLimitsDocs": "Workspace-Limits",
  "workspaces.planBlockerWorkspacesTitle": "Zu viele Workspaces.",
  "workspaces.planBlockerWorkspaces":
    "{plan} unterstützt nicht mehr als einen Workspace.",
  "workspaces.planBlockerUpdateWorkspaces": "Workspaces bearbeiten",
  "workspaces.planBlockerOwnerTitle":
    "Nur Inhaber können den Tarif der Organisation ändern.",
  "workspaces.planBlockerOwner":
    "Der Tarif dieses Workspace ist der Tarif der Organisation. Bitte einen Inhaber der Organisation, ihn zu ändern.",
  "workspaces.planBlockerViewOrgMembers": "Mitglieder der Organisation ansehen",
  "workspaces.planBlockerRolesTitle":
    "Downgrade nicht möglich, solange nicht verfügbare Rollen verwendet werden",
  "workspaces.planBlockerRolesOne":
    "{plan} unterstützt die Rolle {roles} nicht. Um deinen Workspace herabzustufen, ändere zuerst betroffene Teammitglieder und ausstehende Einladungen auf Developer oder Admin.",
  "workspaces.planBlockerRolesMany":
    "{plan} unterstützt die Rollen {roles} nicht. Um deinen Workspace herabzustufen, ändere zuerst betroffene Teammitglieder und ausstehende Einladungen auf Developer oder Admin.",
  "workspaces.planBlockerIpRulesTitle":
    "IP-Allowlists müssen vor dem Downgrade entfernt werden.",
  "workspaces.planBlockerIpRules":
    "Entferne vor dem Planwechsel alle IP-Allowlist-Konfigurationen aus deinem Workspace, deinen Umgebungen und Services.",
  "workspaces.planBlockerUpdateIpRules": "Regeln für eingehende IPs bearbeiten",
  "workspaces.planBlockerOtherTitle":
    "Dieser Plan kann noch nicht ausgewählt werden.",
  "workspaces.planBlockerOther":
    "Dieser Workspace erfüllt die Limits des Plans {plan} noch nicht.",
  "workspaces.paywallUpgrade": "Upgraden",
  "workspaces.paywallLearnMore": "Mehr erfahren",
};

export default deWorkspaces;
