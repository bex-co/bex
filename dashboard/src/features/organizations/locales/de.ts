import type { TranslationEntry } from "@/i18n";

const deOrganizations: Record<string, TranslationEntry> = {
  "organizations.switcherOrganization": {
    message: "Organisation",
    description:
      "Workspace switcher: the sublabel under an organization's name, which opens the org's Workspaces page",
  },
  "organizations.navLabel": {
    message: "Seiten der Organisation",
    description:
      "Accessible name of the org page navigation (Workspaces, Members, Settings)",
  },
  "organizations.navWorkspaces": {
    message: "Workspaces",
    description: "Org page navigation: the Workspaces page",
  },
  "organizations.navMembers": {
    message: "Mitglieder",
    description: "Org page navigation: the Members page",
  },
  "organizations.navSettings": {
    message: "Einstellungen",
    description: "Org page navigation: the Settings page",
  },
  "organizations.untitled": {
    message: "Organisation",
    description: "Org page title when the organization could not be read",
  },
  "organizations.workspacesTitle": {
    message: "Workspaces der Organisation",
    description: "Document title of the org's Workspaces page",
  },
  "organizations.membersTitle": {
    message: "Mitglieder der Organisation",
    description: "Document title of the org's Members page",
  },
  "organizations.settingsTitle": {
    message: "Einstellungen der Organisation",
    description: "Document title of the org's Settings page",
  },
  "organizations.workspacesDescription": {
    message:
      "Eine Organisation fasst beliebig viele Workspaces, jeden im Plan der Organisation und ohne Aufpreis.",
    description:
      "Org Workspaces page header description (Render's organizations doc)",
  },
  "organizations.membersDescription": {
    message:
      "Inhaber verwalten die Organisation, Mitglieder treten ihren Workspaces bei, und Gäste erreichen einen einzigen Workspace.",
    description: "Org Members page header description",
  },
  "organizations.settingsDescription": {
    message: "Der Name der Organisation und ihr Audit-Log.",
    description: "Org Settings page header description",
  },
  "organizations.roleOwner": {
    message: "Inhaber",
    description: "Org role: Owner (Render's Org Owner)",
  },
  "organizations.roleMember": {
    message: "Mitglied",
    description: "Org role: Member (a standard org member)",
  },
  "organizations.roleGuest": {
    message: "Gast",
    description: "Org role: Guest (reaches a single workspace)",
  },
  "organizations.notFoundTitle": {
    message: "Organisation nicht gefunden",
    description: "Org pages: ORGANIZATION_NOT_FOUND state title",
  },
  "organizations.notFoundBody": {
    message: "Sie existiert nicht, oder du bist kein Mitglied.",
    description: "Org pages: ORGANIZATION_NOT_FOUND state body",
  },
  "organizations.errorTitle": {
    message: "Die Organisation konnte nicht geladen werden",
    description: "Org pages: read failure state title",
  },
  "organizations.errorBody": {
    message: "Versuche es gleich noch einmal.",
    description: "Org pages: read failure state body",
  },

  "organizations.workspacesCardTitle": {
    message: "Workspaces",
    description: "Org Workspaces page: the workspace list card title",
  },
  "organizations.workspacesCardDescription": {
    message:
      "Jedes Mitglied kann einem öffentlichen Workspace beitreten. Für einen Workspace nur auf Einladung braucht es die Einladung eines seiner Admins.",
    description: "Org Workspaces page: the workspace list card description",
  },
  "organizations.colWorkspace": {
    message: "Workspace",
    description: "Org workspace table column: the workspace name",
  },
  "organizations.colPrivacy": {
    message: "Zugang",
    description: "Org workspace table column: Public or Invite-only",
  },
  "organizations.primary": {
    message: "Primär",
    description:
      "Badge on the org's primary workspace (the one that holds the org's plan and billing)",
  },
  "organizations.workspacesEmptyTitle": {
    message: "Keine Workspaces zum Anzeigen",
    description: "Org Workspaces page: empty list title",
  },
  "organizations.workspacesEmptyBody": {
    message:
      "Hier erscheinen die Workspaces dieser Organisation, die du sehen kannst.",
    description: "Org Workspaces page: empty list body",
  },
  "organizations.open": {
    message: "Öffnen",
    description:
      "Org workspace row action: switch to a workspace the caller belongs to",
  },
  "organizations.join": {
    message: "Beitreten",
    description:
      "Org workspace row action: a Member or Owner adds themselves to a Public workspace (Developer role)",
  },
  "organizations.joinAsAdmin": {
    message: "Als Admin beitreten",
    description:
      "Org workspace row action: an Owner adds themselves to any org workspace as admin",
  },
  "organizations.joined": {
    message: "Du bist {workspace} beigetreten.",
    description: "Toast after joining a Public workspace",
  },
  "organizations.joinedAsAdmin": {
    message: "Du bist jetzt Admin von {workspace}.",
    description: "Toast after an Owner joins a workspace as admin",
  },
  "organizations.joinFailed": {
    message: "Beitritt zu {workspace} fehlgeschlagen.",
    description: "Toast when joining a workspace failed for no stated reason",
  },
  "organizations.newWorkspace": {
    message: "Neuer Workspace",
    description:
      "Org Workspaces page: the Owner's link to /organization/<id>/new/workspace (Render: + New Workspace)",
  },
  "organizations.createDescription": {
    message: "Du wirst sein erster Admin und kannst sofort Services anlegen.",
    description: "Create org workspace page description",
  },
  "organizations.fieldName": {
    message: "Name",
    description: "Create workspace / rename organization: the name field label",
  },
  "organizations.fieldOrganization": {
    message: "Organisation",
    description:
      "Create org workspace page: the read-only organization field label",
  },
  "organizations.fieldPrivacy": {
    message: "Zugang",
    description: "Create org workspace page: the privacy choice's legend",
  },
  "organizations.planIncluded": {
    message: "Im Plan deiner Organisation enthalten",
    description:
      "Create org workspace page: the new workspace takes the org's plan, no price and no payment step",
  },
  "organizations.planIncludedDetail": {
    message: "Plan {plan}, ohne Aufpreis",
    description:
      "Create org workspace page: the org's plan name under 'Included in your organization's plan'",
  },
  "organizations.createSubmit": {
    message: "Workspace erstellen",
    description: "Create org workspace page: submit button (Render's label)",
  },
  "organizations.createOwnerOnlyTitle": {
    message: "Nur Inhaber können Workspaces erstellen",
    description:
      "Create org workspace page: heading shown to Members and Guests",
  },
  "organizations.createOwnerOnlyBody": {
    message:
      "Bitte einen Inhaber der Organisation, einen Workspace in dieser Organisation zu erstellen.",
    description:
      "Create org workspace page: explanation shown to Members and Guests",
  },
  "organizations.backToWorkspaces": {
    message: "Zurück zu Workspaces",
    description:
      "Create org workspace page: link back to the org Workspaces list",
  },
  "organizations.cancel": {
    message: "Abbrechen",
    description: "Org dialogs: cancel button",
  },
  "organizations.workspaceCreated": {
    message: "{workspace} wurde erstellt.",
    description: "Toast after creating an org workspace",
  },
  "organizations.createFailed": {
    message: "Der Workspace konnte nicht erstellt werden.",
    description: "Create org workspace: failure with no stated reason",
  },

  "organizations.membersCardTitle": {
    message: "Mitglieder",
    description: "Org Members page: the member list card title",
  },
  "organizations.membersCardDescription": {
    message:
      "Alle Personen der Organisation mit ihrer Rolle darin. Workspace-Rollen legst du im jeweiligen Workspace fest.",
    description: "Org Members page: the member list card description",
  },
  "organizations.colMember": {
    message: "Mitglied",
    description: "Org member table column: the person",
  },
  "organizations.colRole": {
    message: "Rolle",
    description: "Org member table column: the org role",
  },
  "organizations.guestWorkspace": {
    message: "Im Workspace {workspace}",
    description: "Org member table: the one workspace a Guest belongs to",
  },
  "organizations.guestNoWorkspace": {
    message: "Noch in keinem Workspace",
    description: "Org member table: a Guest who belongs to no workspace",
  },
  "organizations.removeTitle": {
    message: "Dieses Mitglied entfernen?",
    description: "Org member remove confirmation title",
  },
  "organizations.removed": {
    message: "{identity} wurde aus dieser Organisation entfernt.",
    description: "Toast after removing an org member",
  },
  "organizations.removeFailed": {
    message:
      "Wir konnten {identity} nicht aus dieser Organisation entfernen. Erneut versuchen?",
    description: "Org member removal failure with no stated reason",
  },
  "organizations.roleChanged": {
    message: "{identity} ist jetzt {role}.",
    description: "Toast after changing an org member's role",
  },
  "organizations.roleChangeFailed": {
    message: "Die Rolle konnte nicht geändert werden.",
    description: "Org role change failure with no stated reason",
  },
  "organizations.membersForbiddenTitle": {
    message: "Gäste sehen keine Mitglieder",
    description:
      "Org Members page: a Guest's state (the API answers FORBIDDEN)",
  },
  "organizations.membersForbiddenBody": {
    message:
      "Nur Inhaber und Mitglieder der Organisation sehen, wer dazugehört.",
    description: "Org Members page: a Guest's state body",
  },
  "organizations.membersErrorTitle": {
    message: "Die Mitglieder konnten nicht geladen werden",
    description: "Org Members page: read failure title",
  },
  "organizations.invite": {
    message: "Einladen",
    description: "Org Members page: the Owner's invite button",
  },
  "organizations.inviteTitle": {
    message: "Teammitglieder zu {organization} einladen",
    description:
      "Org invite dialog title, naming the organization (Render's words)",
  },
  "organizations.inviteDescription": {
    message: "Ausstehende Einladungen laufen nach 7 Tagen ab.",
    description:
      "Invite dialog description: how long a pending invite lasts (Render's words)",
  },
  "organizations.fieldEmail": {
    message: "E-Mail-Adresse",
    description: "Org invite dialog: email field label",
  },
  "organizations.fieldEmailInvalid": {
    message: "Bitte gib eine gültige E-Mail-Adresse ein",
    description:
      "Invite dialog: an entered address is malformed (Render's words)",
  },
  "organizations.fieldRole": {
    message: "Rolle",
    description: "Org invite dialog: role field label",
  },
  "organizations.inviteSubmit": {
    message: "Einladung senden",
    description: "Org invite dialog: submit button",
  },
  "organizations.inviteFailed": {
    message:
      "Das tut uns leid. Wir konnten diese Einladung(en) nicht senden. Erneut versuchen?",
    description:
      "Invite dialog: nothing went out and the server gave no usable reason (Render's words)",
  },
  "organizations.pendingTitle": {
    message: "Ausstehende Einladungen",
    description: "Org Members page: the Pending invites tab (Render's words)",
  },
  "organizations.colEmail": {
    message: "E-Mail",
    description: "Org pending invite table column: the invitee's email",
  },

  "organizations.nameTitle": {
    message: "Name der Organisation",
    description: "Org Settings page: the name card title",
  },
  "organizations.nameDescription": {
    message: "Erscheint für alle in der Organisation im Workspace-Menü.",
    description: "Org Settings page: the name card description",
  },
  "organizations.nameSave": {
    message: "Speichern",
    description: "Org Settings page: save the new name",
  },
  "organizations.nameSaved": {
    message: "Die Organisation heißt jetzt {name}.",
    description: "Toast after renaming the org",
  },
  "organizations.renameFailed": {
    message: "Die Organisation konnte nicht umbenannt werden.",
    description: "Org rename failure with no stated reason",
  },
  "organizations.nameOwnerOnly": {
    message: "Nur Inhaber können die Organisation umbenennen.",
    description:
      "Org Settings page: why the name is read-only for a Member or Guest",
  },
  "organizations.auditTitle": {
    message: "Audit-Logs",
    description:
      "Org Settings page: the audit log section title (Render's label)",
  },
  "organizations.auditDescription": {
    message:
      "Exportiere die eigenen Ereignisse der Organisation, etwa zu Mitgliedern, Workspaces und Einstellungen, als CSV. Sie stehen in keinem Workspace-Log, und jeder Export umfasst höchstens {days} Tage.",
    description: "Org Settings page: the audit log section description",
  },

  "organizations.errorNotFound": {
    message: "Diese Organisation existiert nicht, oder du bist kein Mitglied.",
    description: "ORGANIZATION_NOT_FOUND refusal",
  },
  "organizations.errorForbidden": {
    message: "Dazu hast du in dieser Organisation keine Berechtigung.",
    description: "FORBIDDEN refusal of an org action",
  },
  "organizations.errorLastOwner": {
    message:
      "Eine Organisation braucht mindestens einen Inhaber. Mach zuerst jemand anderen zum Inhaber.",
    description: "ORGANIZATION_LAST_OWNER refusal",
  },
  "organizations.errorMemberLastAdmin": {
    message:
      "Diese Person ist der letzte Admin von {workspace}. Mach zuerst jemand anderen zum Admin.",
    description: "ORGANIZATION_MEMBER_LAST_ADMIN refusal, naming the workspace",
  },
  "organizations.errorAlreadyMember": {
    message: "Diese Person ist bereits in der Organisation.",
    description: "ORGANIZATION_ALREADY_MEMBER refusal of an org invite",
  },
  "organizations.errorGuestSingleWorkspace": {
    message:
      "Ein Gast gehört zu genau einem Workspace der Organisation. Mach die Person zum Mitglied, um ihr mehr zu geben.",
    description: "ORGANIZATION_GUEST_SINGLE_WORKSPACE refusal",
  },
  "organizations.errorOwnRole": {
    message:
      "Du kannst deine eigene Rolle in der Organisation nicht ändern. Bitte einen anderen Inhaber darum.",
    description: "CANNOT_CHANGE_OWN_ROLE refusal",
  },
  "organizations.errorRemoveSelf": {
    message: "Du kannst dich nicht selbst aus der Organisation entfernen.",
    description: "CANNOT_REMOVE_SELF refusal",
  },
  "organizations.errorInvalidPrivacy": {
    message: "Wähle Öffentlich oder Nur auf Einladung.",
    description: "INVALID_PRIVACY refusal",
  },
  "organizations.securityTitle": {
    message: "Sicherheit",
    description:
      "Org Settings page: title of the login requirements card (Render's section name, where it puts Require Login Method; w7/m466)",
  },
  "organizations.securityDescription": {
    message:
      "Konfiguriere zusätzliche Sicherheitsmaßnahmen für alle Mitglieder dieser Organisation.",
    description: "Org Settings page: what the Security card's settings do",
  },
  "organizations.securityOwnerOnly": {
    message: "Nur Inhaber können diese Einstellungen ändern.",
    description:
      "Org Settings page: why the Security settings are read-only for a Member or Guest",
  },
  "organizations.securityEdit": {
    message: "Bearbeiten",
    description:
      "Org Settings → Security: the ghost button with a pencil that starts editing a setting (Render's)",
  },
  "organizations.securitySave": {
    message: "Speichern",
    description:
      "Org Settings → Security: the button that saves a setting being edited (Render's)",
  },
  "organizations.loginMethodTitle": {
    message: "Anmeldemethode erzwingen",
    description:
      "Org Settings → Security: heading of the login-method setting (Render's)",
  },
  "organizations.loginMethodDescription": {
    message:
      "Verlange von Mitgliedern, sich mit einer der ausgewählten Methoden anzumelden.",
    description:
      "Org Settings → Security: what the login-method setting does (Render's)",
  },
  "organizations.loginMethodsLabel": {
    message: "Anmeldemethoden",
    description:
      "Org Settings → Security: the hidden label of the login-method checkboxes (Render's)",
  },
  "organizations.loginMethodOptionPassword": {
    message: "E-Mail und Passwort",
    description:
      "Org Settings → Security: the checkbox that allows email and password sign-ins (Render's)",
  },
  "organizations.loginMethodOptionGoogle": {
    message: "Mit Google anmelden",
    description:
      "Org Settings → Security: the checkbox that allows Google sign-ins (Render's)",
  },
  "organizations.loginMethodLabelNone": {
    message: "einer beliebigen aktivierten Anmeldemethode",
    description:
      "Org Settings → Security: the name of an empty login-method selection, used inside other sentences (Render's)",
  },
  "organizations.loginMethodLabelPassword": {
    message: "E-Mail und Passwort",
    description:
      "Org Settings → Security: the name of the email-and-password selection, used inside sentences such as 'Require {label}' and '{label} is now required.' (Render's, lowercase as Render writes it)",
  },
  "organizations.loginMethodLabelGoogle": {
    message: "Google",
    description:
      "Org Settings → Security: the name of the Google-only selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodLabelPasswordGoogle": {
    message: "Passwort oder Google",
    description:
      "Org Settings → Security: the name of the email-and-password-or-Google selection, used inside sentences such as 'Require {label}' (Render's)",
  },
  "organizations.loginMethodRequireTitle": {
    message: "Anmeldung mit {label} verlangen",
    description:
      "Title and confirm button of the dialog before an Owner requires a login method; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpact": {
    message:
      "Wenn du die Anmeldung mit {label} verlangst, verlieren einige Mitglieder den Zugriff auf deine Organisation.",
    description:
      "The require dialog's description when someone would lose access; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodRequireImpactKeys": {
    message:
      "Ihre API-Schlüssel werden ebenfalls deaktiviert, was Dienste beeinträchtigt, die auf sie angewiesen sind.",
    description:
      "Second sentence of the require dialog's description when API keys would stop working (Render's)",
  },
  "organizations.loginMethodRequireNoImpact": {
    message:
      "Mitglieder deiner Organisation müssen sich künftig mit {label} anmelden.",
    description:
      "The require dialog's description when nobody would lose access, or while the check loads; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactSummary": {
    message: "Zusammenfassung",
    description:
      "The require dialog: the first tab of who would be affected (Render's)",
  },
  "organizations.loginMethodImpactMembersTab": {
    message: "Mitglieder ({total})",
    description:
      "The require dialog: the tab listing members who would need to sign in again (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactApiKeysTab": {
    message: "API-Schlüssel ({total})",
    description:
      "The require dialog: the tab listing API keys that would stop working (Render's; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactSshKeysTab": {
    message: "SSH-Schlüssel ({total})",
    description:
      "The require dialog: the tab listing SSH keys that would stop working (bex's, beside Render's API keys tab; {total} is the number shown in brackets, not a counted noun)",
  },
  "organizations.loginMethodImpactHeading": {
    message: "Auswirkungen beim Erzwingen der Anmeldung mit {label}",
    description:
      "The require dialog's Summary tab: heading over the counts; {label} is the selection's name (Render's)",
  },
  "organizations.loginMethodImpactReauth": {
    message: "Mitglieder müssen sich erneut per SSO authentifizieren",
    description:
      "The Summary tab: the row counting members who would need to sign in again (Render's words, SSO included)",
  },
  "organizations.loginMethodImpactApiKeys": {
    message: "API-Schlüssel werden <critical>deaktiviert</critical>",
    description:
      "The Summary tab: the row counting API keys that would stop working (Render's)",
  },
  "organizations.loginMethodImpactSshKeys": {
    message: "SSH-Schlüssel werden <critical>deaktiviert</critical>",
    description:
      "The Summary tab: the row counting SSH keys that would stop working (bex's, beside Render's API keys row)",
  },
  "organizations.loginMethodImpactKeysWarning": {
    message:
      "API-Aufrufe mit diesen API-Schlüsseln schlagen fehl, solange sie deaktiviert sind.",
    description:
      "The require dialog: the warning under the Summary and API keys tabs (Render's)",
  },
  "organizations.loginMethodImpactMembersIntro": {
    message:
      "Diese Mitglieder müssen sich erneut per SSO authentifizieren, um auf deine Organisation und ihre Ressourcen zuzugreifen.",
    description:
      "The Members tab: the sentence over the table (Render's words, as Render writes them)",
  },
  "organizations.loginMethodImpactApiKeysIntro": {
    message:
      "Diese API-Schlüssel bleiben <critical>deaktiviert</critical>, bis ihr Besitzer sich erneut per SSO authentifiziert.",
    description: "The API keys tab: the sentence over the table (Render's)",
  },
  "organizations.loginMethodImpactSshKeysIntro": {
    message:
      "Diese SSH-Schlüssel bleiben <critical>deaktiviert</critical>, bis ihr Besitzer sich mit einer erforderlichen Methode anmeldet und sie erneut hinzufügt.",
    description: "The SSH keys tab: the sentence over the table (bex's)",
  },
  "organizations.loginMethodImpactColEmail": {
    message: "E-Mail",
    description: "The Members tab: the table's column (Render's)",
  },
  "organizations.loginMethodImpactColApiKeyOwner": {
    message: "Besitzer des API-Schlüssels",
    description:
      "The API keys tab: the column naming who created each key (Render's)",
  },
  "organizations.loginMethodImpactColSshKeyOwner": {
    message: "Besitzer des SSH-Schlüssels",
    description: "The SSH keys tab: the column naming whose key it is (bex's)",
  },
  "organizations.loginMethodImpactColLastUsed": {
    message: "Zuletzt verwendet",
    description:
      "The API keys tab: the column of when each key was last used (Render's)",
  },
  "organizations.loginMethodImpactColKeyName": {
    message: "Name",
    description: "The SSH keys tab: the column of each key's name",
  },
  "organizations.sudoPrompt": {
    message: "Gib unten {phrase} ein, um zu bestätigen.",
    description:
      "Org Settings → Security dialogs: the instruction over the type-to-confirm field; {phrase} is the English sudo phrase, shown in bold (Render's)",
  },
  "organizations.loginMethodAllowAnyTitle": {
    message: "Jede Anmeldemethode erlauben",
    description:
      "Title and confirm button of the dialog before an Owner stops requiring a login method (Render's)",
  },
  "organizations.loginMethodAllowAnyBody": {
    message:
      "Mitglieder deiner Organisation müssen sich nicht mehr mit {label} anmelden.",
    description:
      "The allow-any dialog's description; {label} is the saved selection's name (Render's)",
  },
  "organizations.securityCloseModal": {
    message: "Dialog schließen",
    description:
      "Accessible label of the corner close button in organization Security dialogs",
  },
  "organizations.loginMethodSignInTitle": {
    message: "Mit {label} anmelden",
    description:
      "Title and button of the dialog when an Owner who is not signed in with Google tries to require it; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodSignInBody": {
    message:
      "Du kannst Single Sign-On für deine Organisation erst erzwingen, wenn du dich mit {label} angemeldet hast.",
    description:
      "The sign-in dialog's description; {label} is 'Google' (Render's)",
  },
  "organizations.loginMethodRequiredToast": {
    message: "Die Anmeldung mit {label} ist jetzt erforderlich.",
    description:
      "Toast after an Owner requires a login method; {label} is the selection's name, lowercase as Render writes it (Render's)",
  },
  "organizations.loginMethodNoLongerRequiredToast": {
    message: "Die Anmeldung mit {label} ist nicht mehr erforderlich.",
    description:
      "Toast after an Owner allows any login method again; {label} is the previous selection's name (Render's)",
  },
  "organizations.loginMethodError": {
    message:
      "Wir konnten die erforderliche Authentifizierungsmethode für deine Organisation nicht aktualisieren. Erneut versuchen?",
    description:
      "The failure line of a login-method change, in the dialog and under the section (Render's)",
  },
  "organizations.loginMethodErrorOwnerNotSignedIn": {
    message:
      "Melde dich mit {label} an, bevor du das in dieser Organisation verlangst, sonst sperrst du dich selbst aus.",
    description:
      "Refusal for code WORKSPACE_LOGIN_METHOD_ADMIN_NOT_SIGNED_IN: the acting Owner's own sign-in is not one of the methods; {label} is the selection's name (bex's)",
  },
  "organizations.loginMethodErrorUnavailable": {
    message:
      "Die Erzwingung der Anmeldemethode ist nicht verfügbar: Diese Installation kann nicht prüfen, wie sich Mitglieder anmelden.",
    description:
      "Refusal for codes WORKSPACE_LOGIN_METHOD_UNAVAILABLE and WORKSPACE_GOOGLE_LOGIN_UNAVAILABLE (bex's)",
  },
  "organizations.loginMethodErrorPlan": {
    message:
      "Der Tarif deiner Organisation enthält keine Erzwingung der Anmeldemethode.",
    description:
      "Refusal for code PLAN_FEATURE_REQUIRED on the login-method setting (bex's)",
  },
  "organizations.twoFactorTitle": {
    message: "Zwei-Faktor-Authentifizierung (2FA) erzwingen",
    description:
      "Org Settings → Security: heading of the 2FA setting (Render's)",
  },
  "organizations.twoFactorDescription": {
    message:
      "Lege fest, ob sich Mitglieder mit einer zweiten Form der Authentifizierung anmelden müssen.",
    description:
      "Org Settings → Security: what the 2FA setting does (Render's)",
  },
  "organizations.twoFactorSelectLabel": {
    message: "Zwei-Faktor-Authentifizierung verlangen",
    description:
      "Org Settings → Security: the hidden label of the 2FA dropdown (Render's)",
  },
  "organizations.twoFactorSelectPlaceholder": {
    message: "Option auswählen",
    description:
      "Org Settings → Security: the 2FA dropdown with nothing chosen (Render's)",
  },
  "organizations.twoFactorChoiceNone": {
    message: "2FA nicht erzwingen",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that does not require 2FA (Render's)",
  },
  "organizations.twoFactorChoiceEveryone": {
    message: "2FA für alle Benutzer erzwingen",
    description:
      "Org Settings → Security: the 2FA dropdown's choice that requires 2FA of everyone (Render's)",
  },
  "organizations.twoFactorEnforceTitle": {
    message: "Zwei-Faktor-Authentifizierung erzwingen",
    description:
      "Title and confirm button of the dialog before an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorEnforceBody": {
    message:
      "Mitglieder verlieren den Zugriff auf deine Organisation und ihre Ressourcen, bis sie die Zwei-Faktor-Authentifizierung aktivieren.",
    description: "The enforce-2FA dialog's description (Render's)",
  },
  "organizations.twoFactorNeededTitle": {
    message: "Du hast die Zwei-Faktor-Authentifizierung nicht aktiviert",
    description:
      "Title of the dialog when an Owner without 2FA tries to require it (Render's)",
  },
  "organizations.twoFactorNeededBody": {
    message:
      "Du kannst die Zwei-Faktor-Authentifizierung für deine Organisation erst erzwingen, wenn du sie für dich selbst aktiviert hast.",
    description: "The 2FA-needed dialog's description (Render's)",
  },
  "organizations.twoFactorEnforcedToast": {
    message: "Zwei-Faktor-Authentifizierung wird jetzt erzwungen.",
    description: "Toast after an Owner requires 2FA (Render's)",
  },
  "organizations.twoFactorAllowedToast": {
    message: "Anmeldung ohne Zwei-Faktor-Authentifizierung ist jetzt erlaubt.",
    description: "Toast after an Owner stops requiring 2FA (Render's)",
  },
  "organizations.twoFactorError": {
    message:
      "Wir konnten die Einstellungen zur Zwei-Faktor-Authentifizierung für deine Organisation nicht aktualisieren. Erneut versuchen?",
    description:
      "The failure line of a 2FA change, under the section (Render's)",
  },
  "organizations.auditNoPermission": {
    message: "Du hast keine Berechtigung für diese Aktion.",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads in place of the CSV export (Render's text)",
  },
  "organizations.auditKeysTitle": {
    message: "API-Schlüssel für Audit-Logs",
    description:
      "Org Settings → Audit Logs: the API keys section heading (Render's)",
  },
  "organizations.auditKeysDescription": {
    message:
      "Erstelle API-Schlüssel mit reinem Lesezugriff auf alle Audit-Logs dieser Organisation und ihrer Workspaces.",
    description:
      "Org Settings → Audit Logs: the API keys section description (Render's)",
  },
  "organizations.auditKeysCreate": {
    message: "API-Schlüssel erstellen",
    description:
      "Org Settings → Audit Logs: the button that opens the create dialog",
  },
  "organizations.auditKeysNoPermission": {
    message:
      "Du hast keine Berechtigung, die API-Schlüssel dieser Organisation zu verwalten.",
    description:
      "Org Settings → Audit Logs: what a Member or Guest reads under the disabled Create API key button (Render's text)",
  },
  "organizations.auditKeysLoading": {
    message: "API-Schlüssel werden geladen…",
    description: "Org Settings → Audit Logs: while the org's API keys load",
  },
  "organizations.auditKeysLoadFailed": {
    message:
      "Die API-Schlüssel deiner Organisation konnten nicht geladen werden.",
    description:
      "Org Settings → Audit Logs: the org's API keys could not be read",
  },
  "organizations.auditKeysRetry": {
    message: "Erneut versuchen",
    description:
      "Org Settings → Audit Logs: reload the org's API keys after a failure",
  },
  "organizations.auditKeysEmpty": {
    message: "Keine API-Schlüssel ausgestellt.",
    description: "Org Settings → Audit Logs: the org has no API keys",
  },
  "organizations.auditKeysColName": {
    message: "Name",
    description: "Org API keys table: the key's name column",
  },
  "organizations.auditKeysColKey": {
    message: "Schlüssel",
    description:
      "Org API keys table: the key's id column, shown truncated as Render's key prefix",
  },
  "organizations.auditKeysColCreated": {
    message: "Erstellt",
    description: "Org API keys table: when the key was created",
  },
  "organizations.auditKeysColLastUsed": {
    message: "Zuletzt verwendet",
    description: "Org API keys table: when the key was last used",
  },
  "organizations.auditKeysNeverUsed": {
    message: "Nie",
    description: "Org API keys table: a key that has not been used",
  },
  "organizations.auditKeysActions": {
    message: "Aktionen für {label}",
    description: "Accessible name of an org API key row's actions menu",
  },
  "organizations.auditKeysRevoke": {
    message: "Widerrufen",
    description: "Org API key row menu: revoke the key",
  },
  "organizations.auditKeysRevokeTitle": {
    message: "API-Schlüssel widerrufen",
    description: "Org API key revoke confirmation: title",
  },
  "organizations.auditKeysRevokeBody": {
    message:
      "„{label}“ kann nicht mehr auf die Audit-Logs deiner Organisation zugreifen.",
    description:
      "Org API key revoke confirmation: what revoking does (Render's text)",
  },
  "organizations.auditKeysRevokeCancel": {
    message: "Abbrechen",
    description: "Org API key revoke confirmation: cancel",
  },
  "organizations.auditKeysRevokeConfirm": {
    message: "API-Schlüssel widerrufen",
    description: "Org API key revoke confirmation: confirm",
  },
  "organizations.auditKeysRevokeFailed": {
    message:
      "Dein API-Schlüssel konnte nicht widerrufen werden. Versuche es erneut.",
    description: "Org API key revoke failed",
  },
  "organizations.auditKeysCreateTitle": {
    message: "API-Schlüssel erstellen",
    description: "Org API key create dialog: title before the key exists",
  },
  "organizations.auditKeysCreatedTitle": {
    message: "API-Schlüssel erstellt",
    description: "Org API key create dialog: title once the key exists",
  },
  "organizations.auditKeysCreateHint": {
    message:
      "Gib deinem API-Schlüssel einen eindeutigen Namen, etwa „agent“ oder „laptop“.",
    description: "Org API key create dialog: the name hint (Render's text)",
  },
  "organizations.auditKeysNameLabel": {
    message: "Name des API-Schlüssels",
    description: "Org API key create dialog: the name field's label",
  },
  "organizations.auditKeysNamePlaceholder": {
    message: "Name",
    description: "Org API key create dialog: the name field's placeholder",
  },
  "organizations.auditKeysGenerate": {
    message: "API-Schlüssel generieren",
    description: "Org API key create dialog: submit",
  },
  "organizations.auditKeysClose": {
    message: "Schließen",
    description: "Org API key create dialog: close before a key exists",
  },
  "organizations.auditKeysDone": {
    message: "Fertig",
    description: "Org API key create dialog: close once the key is shown",
  },
  "organizations.auditKeysSaveNow": {
    message:
      "Speichere diesen API-Schlüssel jetzt. Du kannst ihn später nicht mehr sehen.",
    description:
      "Org API key create dialog: the key is shown only once (Render's text)",
  },
  "organizations.auditKeysKeyLabel": {
    message: "API-Schlüssel",
    description: "Org API key create dialog: the label of the new key's field",
  },
  "organizations.auditKeysCopy": {
    message: "API-Schlüssel kopieren",
    description: "Org API key create dialog: copy the new key",
  },
  "organizations.auditKeysCopied": {
    message: "Kopiert",
    description: "Org API key create dialog: the key was copied",
  },
  "organizations.auditKeysCopyFailed": {
    message: "Der Schlüssel konnte nicht kopiert werden.",
    description: "Org API key create dialog: copying the key failed",
  },
  "organizations.auditKeysCreateFailed": {
    message:
      "Dein API-Schlüssel konnte nicht erstellt werden. Versuche es erneut.",
    description: "Org API key create failed",
  },
  "organizations.auditKeysTooMany": {
    message: "Du hast zu viele Schlüssel erstellt. Versuche es später erneut.",
    description: "Org API key create refused: too many keys (Render's text)",
  },
  "organizations.memberActions": {
    message: "Aktionen für {identity}",
    description: "Accessible name of an org member row's actions menu",
  },
  "organizations.viewDetails": {
    message: "Details anzeigen",
    description: "Org member row menu: open the member's details",
  },
  "organizations.removeMemberItem": {
    message: "Mitglied entfernen",
    description: "Org member row menu: remove the member from the org",
  },
  "organizations.membersTab": {
    message: "Mitglieder",
    description:
      "Org Members page: the tab listing the members (Render's words)",
  },
  "organizations.colInviteExpiry": {
    message: "Ablauf der Einladung",
    description:
      "Org Pending invites table column: when the invite lapses, or lapsed (Render's words)",
  },
  "organizations.inviteActions": {
    message: "Aktionen für {email}",
    description: "Accessible name of an org pending invite row's actions menu",
  },
  "organizations.cancelInvite": {
    message: "Einladung zurückziehen",
    description:
      "Org pending invite row menu item and the Cancel invite dialog's confirm button (Render's words)",
  },
  "organizations.cancelInviteTitle": {
    message: "Einladung zurückziehen?",
    description: "Title of Render's dialog cancelling a pending org invite",
  },
  "organizations.cancelInviteBody": {
    message:
      "Wenn du die an <b>{email}</b> gesendete Einladung zurückziehst, kann diese Person deiner Organisation nicht mehr beitreten.",
    description:
      "Cancel invite dialog body; <b> wraps the invitee's email (Render's words)",
  },
  "organizations.inviteCanceled": {
    message: "Einladung für {email} zurückgezogen.",
    description: "Toast after cancelling an org invite (Render's words)",
  },
  "organizations.cancelInviteFailed": {
    message:
      "Wir konnten die Einladung für {email} nicht zurückziehen. Erneut versuchen?",
    description:
      "Cancel invite dialog: the cancellation failed with no stated reason (Render's words)",
  },
  "organizations.promoteItem": {
    message: "Zum Inhaber machen",
    description:
      "Org member row menu: make the member an Owner, after Render's dialog (Render's words)",
  },
  "organizations.demoteItem": {
    message: "Als Inhaber zurückstufen",
    description:
      "Org member row menu: make an Owner a Member, at once as on Render (Render's words)",
  },
  "organizations.makeGuestItem": {
    message: "Zum Gast machen",
    description:
      "Org member row menu: make a Member a Guest, who reaches a single workspace (bex's own item)",
  },
  "organizations.makeMemberItem": {
    message: "Zum Mitglied machen",
    description: "Org member row menu: make a Guest a Member (bex's own item)",
  },
  "organizations.promoteTitle": {
    message: "Dieses Mitglied befördern?",
    description: "Title of Render's dialog promoting an org member to Owner",
  },
  "organizations.promoteDescription": {
    message: "Bestätige, dass du <who>{identity}</who> befördern möchtest",
    description:
      "Promote dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.promoteBody": {
    message:
      "Wenn du <b>{identity}</b> zum <b>Inhaber</b> machst, erhält diese Person Zugriff auf vertrauliche Informationen der Organisation.",
    description:
      "Promote dialog body; <b> wraps the member's email and the role (Render's words)",
  },
  "organizations.promoteConfirm": {
    message: "Zum Inhaber machen",
    description: "Promote dialog confirm button (Render's words)",
  },
  "organizations.promoted": {
    message: "{identity} ist jetzt Inhaber.",
    description:
      "Toast after promoting an org member to Owner (Render's words)",
  },
  "organizations.promoteFailed": {
    message:
      "Wir konnten {identity} nicht zum Inhaber machen. Erneut versuchen?",
    description:
      "Toast when promoting an org member to Owner failed with no stated reason (Render's words)",
  },
  "organizations.demoted": {
    message: "{identity} ist kein Inhaber mehr.",
    description: "Toast after demoting an org Owner to Member (Render's words)",
  },
  "organizations.demoteFailed": {
    message:
      "Wir konnten {identity} nicht als Inhaber zurückstufen. Erneut versuchen?",
    description:
      "Toast when demoting an org Owner failed with no stated reason (Render's words)",
  },
  "organizations.removeDescription": {
    message: "Bestätige, dass du <who>{identity}</who> entfernen möchtest",
    description:
      "Remove member dialog description; <who> wraps the member's name, drawn with their avatar (Render's words)",
  },
  "organizations.removeBody": {
    message:
      "Wenn du <b>{identity}</b> aus deiner Organisation entfernst, wird diese Person auch aus allen Workspaces der Organisation entfernt:",
    description:
      "Remove member dialog: over the org workspaces the member leaves; <b> wraps their email (Render's words)",
  },
  "organizations.detailsOwner": {
    message: "Inhaber",
    description: "Org member details: shown under an Org Owner's name",
  },
  "organizations.detailsWorkspaces": {
    message: "Workspaces",
    description: "Org member details: the member's workspaces section heading",
  },
  "organizations.detailsNoWorkspaces": {
    message: "Keine Workspaces",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsNoWorkspacesBody": {
    message: "Dieses Mitglied wurde noch in keinen Workspace eingeladen.",
    description: "Org member details: the member belongs to no workspace",
  },
  "organizations.detailsLoginStatus": {
    message: "Anmelde- und Authentifizierungsstatus",
    description:
      "Org member details: the login methods and 2FA section heading (Render's)",
  },
  "organizations.detailsLoginStatusLoading": {
    message: "Anmeldestatus wird geladen…",
    description: "Org member details: while the member's login status loads",
  },
  "organizations.loginMethodPassword": {
    message: "Passwort",
    description: "Org member details: the password login method",
  },
  "organizations.loginSignedIn": {
    message: "Angemeldet",
    description:
      "Org member details: the member has signed in with this method",
  },
  "organizations.loginNotSignedIn": {
    message: "Nicht angemeldet",
    description:
      "Org member details: the member has not signed in with this method",
  },
  "organizations.loginTwoFactor": {
    message: "Zwei-Faktor-Authentifizierung",
    description: "Org member details: the 2FA row",
  },
  "organizations.loginTwoFactorEnabled": {
    message: "Aktiviert",
    description: "Org member details: the member has 2FA",
  },
  "organizations.loginTwoFactorNotEnabled": {
    message: "Nicht aktiviert",
    description: "Org member details: the member has no 2FA",
  },
  "organizations.detailsClose": {
    message: "Schließen",
    description: "Org member details: close the dialog",
  },
  "organizations.fieldEmailPlaceholder": {
    message: "sara@example.com, tom@example.com, …",
    description:
      "Invite dialog email field placeholder: several addresses, comma-separated (Render's words)",
  },
  "organizations.fieldEmailRequired": {
    message: "Bitte gib eine E-Mail-Adresse ein",
    description:
      "Invite dialog: Send pressed with no address entered (Render's words)",
  },
  "organizations.inviteSent": {
    message: "Deine Einladungen sind unterwegs!",
    description: "Toast after every invite went out (Render's words)",
  },
  "organizations.inviteErrorTitle": {
    message: "Ein Fehler ist aufgetreten.",
    description:
      "Title of the invite dialog's inline error alert (Render's words)",
  },
  "organizations.invitePartial": {
    message: "Einladungen konnten nicht gesendet werden an: {emails}",
    description:
      "Invite dialog: some invites went out, these addresses' did not; {emails} is a comma-separated list (Render's words)",
  },
  "organizations.inviteAlreadyMembers": {
    message: "Diese Person(en) sind bereits Mitglieder deiner Organisation.",
    description:
      "Org invite dialog: nothing went out because the addresses already belong to the org (Render's words)",
  },
  "organizations.inviteAlreadyInvited": {
    message: "Diese Person(en) sind bereits in deine Organisation eingeladen.",
    description:
      "Org invite dialog: nothing went out; some addresses already hold a pending invite (Render's words)",
  },
};

export default deOrganizations;
