const deRegistryCredentials: Record<string, string> = {
  "registryCredentials.title": "Registry-Zugangsdaten",
  "registryCredentials.description":
    "Zugangsdaten für private externe Image-Registries (Docker Hub, GHCR, GitLab Container Registry, ECR usw.), damit ein Service mit vorhandenem Image von dort pullen kann.",
  "registryCredentials.colName": "Name",
  "registryCredentials.rowCount_one": "{count} Zeile insgesamt",
  "registryCredentials.rowCount_other": "{count} Zeilen insgesamt",
  "registryCredentials.colCreatedBy": "Erstellt von",
  "registryCredentials.colCreated": "Erstellt",
  "registryCredentials.colRegistry": "Registry",
  "registryCredentials.colUpdated": "Aktualisiert",
  "registryCredentials.actions": "Aktionen für {name}",
  "registryCredentials.remove": "Entfernen",
  "registryCredentials.removeTitle": "Zugangsdaten entfernen",
  "registryCredentials.removeBody":
    "Möchtest du {name} wirklich aus deinen Registry-Zugangsdaten entfernen?",
  "registryCredentials.removeWarning":
    "Du kannst sie dann nicht mehr verwenden, um auf private Images zuzugreifen. Das lässt sich nicht rückgängig machen.",
  "registryCredentials.removeConfirm": "Zugangsdaten entfernen",
  "registryCredentials.removeSuccess": "{name} wurde entfernt",
  "registryCredentials.removeError": "{name} konnte nicht entfernt werden",
  "registryCredentials.replaceTitle": "Zugangsdaten ersetzen und entfernen",
  "registryCredentials.replaceBody_one":
    "{count} Dienst verwendet diese Zugangsdaten. Weise ihm vor dem Entfernen einen Ersatz zu.",
  "registryCredentials.replaceBody_other":
    "{count} Dienste verwenden diese Zugangsdaten. Weise ihnen vor dem Entfernen einen Ersatz zu.",
  "registryCredentials.replaceChoice": "Ersatz-Zugangsdaten",
  "registryCredentials.replaceSelect": "Zugangsdaten auswählen",
  "registryCredentials.replaceNew": "Neue Zugangsdaten hinzufügen",
  "registryCredentials.replaceValidate": "Ersatz prüfen",
  "registryCredentials.replaceConfirm": "Ersetzen und entfernen",
  "registryCredentials.replaceInvalidServices":
    "Mit dem Ersatz können keine Images für {services} abgerufen werden.",
  "registryCredentials.replaceError":
    "Die Registry-Zugangsdaten konnten nicht ersetzt werden.",
  "registryCredentials.replaceLoadError":
    "Die Dienste, die diese Zugangsdaten verwenden, konnten nicht ermittelt werden.",
  "registryCredentials.replaceRetry": "Erneut versuchen",
  "registryCredentials.replaceChange": "Ersatz ändern",
  "registryCredentials.replaceSuccess_one":
    "{name} entfernt und {count} Dienst aktualisiert.",
  "registryCredentials.replaceSuccess_other":
    "{name} entfernt und {count} Dienste aktualisiert.",
  "registryCredentials.emptyTitle": "Keine Registry-Zugangsdaten",
  "registryCredentials.emptyBody":
    "Füge Zugangsdaten hinzu, damit ein Service ein Image aus einer privaten Registry pullen kann.",
  "registryCredentials.forbiddenTitle": "Nicht berechtigt",
  "registryCredentials.forbiddenBody":
    "Du hast keine Berechtigung, die Registry-Zugangsdaten dieses Workspace zu verwalten.",
  "registryCredentials.errorTitle":
    "Registry-Zugangsdaten konnten nicht geladen werden",
  "registryCredentials.errorBody":
    "Etwas ist schiefgelaufen. Bitte versuche es erneut.",
  "registryCredentials.create": "Zugangsdaten hinzufügen",
  "registryCredentials.createTitle": "Zugangsdaten hinzufügen",
  "registryCredentials.createDescription":
    "Mehr über das Speichern externer {link}.",
  "registryCredentials.fieldUsername": "Benutzername",
  "registryCredentials.fieldAuthToken": "Persönliches Zugriffstoken",
  "registryCredentials.usernameControl": "Darf keine Steuerzeichen enthalten",
  "registryCredentials.usernameTooLong": "Höchstens 253 Bytes",
  "registryCredentials.authTokenTooLong": "Höchstens 64 KiB",
  "registryCredentials.fieldName": "Name",
  "registryCredentials.createCancel": "Abbrechen",
  "registryCredentials.createSubmit": "Zugangsdaten hinzufügen",
  "registryCredentials.createSuccess": "Zugangsdaten für {host} hinzugefügt",
  "registryCredentials.createError":
    "Die Registry-Zugangsdaten konnten nicht hinzugefügt werden",
  "registryCredentials.edit": "Bearbeiten",
  "registryCredentials.editTitle": "Registry-Zugangsdaten bearbeiten",
  "registryCredentials.editDescription":
    "Benenne die Zugangsdaten um, ändere den Benutzernamen oder rotiere den Token. Die Registry kann nicht geändert werden.",
  "registryCredentials.editSubmit": "Änderungen speichern",
  "registryCredentials.fieldAuthTokenKeep":
    "Leer lassen, um den aktuellen Token zu behalten",
  "registryCredentials.fieldAuthTokenKeepHint":
    "Der gespeicherte Token wird nie angezeigt. Gib nur dann einen neuen Wert ein, wenn du ihn rotieren möchtest.",
  "registryCredentials.updateSuccess": "Registry-Zugangsdaten aktualisiert.",
  "registryCredentials.updateError":
    "Registry-Zugangsdaten konnten nicht aktualisiert werden.",
  "registryCredentials.createDescriptionLink": "Registry-Zugangsdaten",
  "registryCredentials.fieldNamePlaceholder": "Meine Zugangsdaten",
  "registryCredentials.fieldRegistry": "Registry",
  "registryCredentials.fieldRegistryPlaceholder": "Registry auswählen",
  "registryCredentials.fieldAuthTokenOrPassword":
    "Persönliches Zugriffstoken oder Passwort",
  "registryCredentials.helpGithub":
    "Erstelle unter {link} {path} ein persönliches Zugriffstoken mit der Berechtigung {permission}.",
  "registryCredentials.helpGitlab":
    "Erstelle in {link} unter {path} ein persönliches Zugriffstoken mit der Berechtigung {permission}.",
  "registryCredentials.helpDocker":
    "Gib deinen Docker-Hub-Benutzernamen und dein Passwort ein, oder erstelle unter {link} {path} ein Zugriffstoken mit der Berechtigung {permission}, das du statt des Passworts verwendest.",
  "registryCredentials.helpGoogle":
    "Erstelle in {link} ein Dienstkonto mit der Berechtigung {permission}.",
  "registryCredentials.helpEcr":
    "Der Benutzername ist die ID des AWS-Kontos, dem das ECR-Repository gehört. Das persönliche Zugriffstoken ist die Ausgabe des Befehls {command}. Mehr dazu in {link}.",
  "registryCredentials.helpEcrLink": "der AWS-Dokumentation",
  "registryCredentials.fieldRegistryImmutable":
    "Die Registry kann nach dem Erstellen nicht geändert werden.",
};

export default deRegistryCredentials;
