const deSSHKeys: Record<string, string> = {
  "sshKeys.title": "Öffentliche SSH-Schlüssel",
  "sshKeys.description":
    "Öffentliche Schlüssel, die deiner Identität zugeordnet sind. Private Schlüssel verlassen nie dein Gerät.",
  "sshKeys.add": "SSH-Schlüssel hinzufügen",
  "sshKeys.addTitle": "Öffentlichen SSH-Schlüssel hinzufügen",
  "sshKeys.addDescription":
    "Füge einen öffentlichen OpenSSH-Schlüssel ein. Kommentare werden beim Speichern entfernt.",
  "sshKeys.name": "Name",
  "sshKeys.publicKey": "Öffentlicher Schlüssel",
  "sshKeys.invalid":
    "Gib einen unterstützten öffentlichen OpenSSH-Schlüssel ein (RSA muss mindestens 2048 Bit haben).",
  "sshKeys.cancel": "Abbrechen",
  "sshKeys.save": "Schlüssel hinzufügen",
  "sshKeys.fingerprint": "Fingerprint",
  "sshKeys.created": "Erstellt",
  "sshKeys.actions": "Aktionen",
  "sshKeys.emptyTitle": "Keine SSH-Schlüssel",
  "sshKeys.emptyBody":
    "Füge einen öffentlichen Schlüssel hinzu, bevor du dich mit einem laufenden Service verbindest.",
  "sshKeys.errorTitle": "SSH-Schlüssel konnten nicht geladen werden",
  "sshKeys.errorBody":
    "Versuche es erneut oder frage einen Workspace-Admin, falls der Zugriff verweigert wird.",
  "sshKeys.createSuccess": "{name} hinzugefügt",
  "sshKeys.createError":
    "Dieser SSH-Schlüssel konnte nicht hinzugefügt werden. Prüfe das Format und verwende RSA mit 2048 Bit oder stärker.",
  "sshKeys.duplicateError":
    "Dieser öffentliche Schlüssel ist bereits registriert",
  "sshKeys.delete": "Löschen",
  "sshKeys.deleteNamed": "SSH-Schlüssel {name} löschen",
  "sshKeys.deleteTitle": "{name} löschen?",
  "sshKeys.deleteBody":
    "Neue SSH-Verbindungen mit diesem Schlüssel werden sofort abgelehnt.",
  "sshKeys.deleteSuccess": "{name} gelöscht",
  "sshKeys.deleteError": "Dieser SSH-Schlüssel konnte nicht gelöscht werden",
  "sshKeys.gateTitle": "Füge einen SSH-Schlüssel hinzu, um dich zu verbinden",
  "sshKeys.gateBody":
    "Die Verbindung läuft über SSH mit deinem eigenen Schlüssel. Füge deinen öffentlichen Schlüssel einmalig hinzu und komm dann zurück, um dich zu verbinden.",
  "sshKeys.gateAddKey": "SSH-Schlüssel hinzufügen",
};

export default deSSHKeys;
