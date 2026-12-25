const deGit: Record<string, string> = {
  "git.title": "GitHub verbinden",
  "git.description":
    "Verbinde einen GitHub-Account, um private Repositories zu deployen und Push-to-Deploy ohne Konfiguration für jedes installierte Repository zu erhalten.",
  "git.connectedBadge": "Verbunden",
  "git.disconnectedBody":
    "Verbinde die GitHub-Accounts und -Organisationen, aus denen dieser Workspace deployt. Du wirst zu GitHub weitergeleitet.",
  "git.connectButton": "GitHub-Account verbinden",
  "git.connectAnotherButton": "Weiteren Account verbinden",
  "git.installAnotherButton": "In einem anderen GitHub-Account installieren",
  "git.connectedAs": "Verbunden als",
  "git.manageAccess": "Repository-Zugriff auf GitHub verwalten",
  "git.disconnectButton": "Trennen",
  "git.disconnectConfirmTitle": "GitHub trennen?",
  "git.disconnectConfirmBody":
    "Deployments aus privaten Repositories und automatisches Push-to-Deploy stoppen, bis du die Verbindung wiederherstellst. Die App-Installation bleibt auf GitHub bestehen, bis du sie dort entfernst.",
  "git.cancel": "Abbrechen",
  "git.unavailableTitle": "GitHub-Integration nicht konfiguriert",
  "git.unavailableBody":
    "In diesem bex-Deployment ist keine GitHub App eingerichtet. Bitte den Plattformbetreiber, BEX_GITHUB_APP_ID, BEX_GITHUB_APP_PRIVATE_KEY und BEX_GITHUB_APP_SLUG zu konfigurieren.",
  "git.errorTitle": "Die GitHub-Verbindung konnte nicht geladen werden",
  "git.errorBody": "Etwas ist schiefgelaufen. Versuche es gleich noch einmal.",
  "git.connectError": "Die GitHub-Verbindung konnte nicht gestartet werden.",
  "git.callbackErrorTitle": "Die GitHub-Verbindung wurde nicht abgeschlossen",
  "git.callbackErrorExpired":
    "Diese Verbindungsanfrage ist abgelaufen. Wähle „GitHub-Account verbinden“, um es erneut zu versuchen.",
  "git.callbackErrorExpiredInstalled":
    "GitHub hat die App installiert, aber diese Verbindungsanfrage ist abgelaufen, bevor sie verknüpft werden konnte. Wähle „GitHub-Account verbinden“ und dann diesen Account, um die Verbindung abzuschließen.",
  "git.callbackErrorInvalid":
    "Diese Verbindungsanfrage konnte nicht verifiziert werden. Wähle „GitHub-Account verbinden“, um es erneut zu versuchen.",
  "git.callbackErrorLoginRequired":
    "Melde dich erneut bei bex mit einer Anmeldemethode an, die dieser Workspace zulässt, und wähle dann „GitHub-Account verbinden“, um es erneut zu versuchen.",
  "git.callbackErrorMissing":
    "Diese GitHub-Installation ist noch mit keinem Workspace verbunden. GitHub kann den Installationsablauf für einen Account, der die App bereits hat, nicht abschließen. Wähle „GitHub-Account verbinden“ und dann diesen Account.",
  "git.callbackErrorNoClaimable":
    "Es wurde kein GitHub-Account gefunden, den du administrierst. Prüfe, ob du den richtigen GitHub-Benutzer autorisiert hast, oder installiere zuerst die bex GitHub App im Account.",
  "git.callbackErrorAmbiguous":
    "Es wurden mehrere GitHub-Accounts gefunden, die du administrierst, und die Auswahl konnte nicht gespeichert werden. Wähle „GitHub-Account verbinden“, um von vorn zu beginnen.",
  "git.claimSelectionTitle": "GitHub-Account zum Verbinden auswählen",
  "git.claimSelectionBody":
    "Diese GitHub-Accounts haben die bex GitHub App, und du administrierst sie. Wähle einen aus, der mit diesem Workspace verbunden werden soll, oder installiere die App in einem anderen Account.",
  "git.claimSelectionEmpty":
    "Keiner der GitHub-Accounts, die du administrierst, hat die bex GitHub App bisher. Installiere sie in einem Account, um ihn zu verbinden.",
  "git.claimSelectionGoneTitle": "Diese Auswahl ist abgelaufen",
  "git.claimSelectionGoneBody":
    "Wähle „GitHub-Account verbinden“, um von vorn zu beginnen.",
  "git.selectClaimError":
    "Dieser GitHub-Account konnte nicht verbunden werden.",
  "git.claimConnectedToast": "{account} ist mit diesem Workspace verbunden.",
  "git.callbackErrorGeneric":
    "GitHub konnte die Verbindung nicht abschließen. Wähle „GitHub-Account verbinden“, um es erneut zu versuchen.",
  "git.callbackErrorInstallRequested":
    "Deine Anfrage zur Installation der bex GitHub App wurde an die Owner der Organisation gesendet. Sobald einer von ihnen sie genehmigt, verbinde erneut.",
  "git.disconnectSuccess": "GitHub getrennt.",
  "git.disconnectError": "GitHub konnte nicht getrennt werden.",
  "git.credentialsTrigger": "Zugangsdaten ({count})",
  "git.credentialsMenuLabel": "Zugangsdaten",
  "git.credentialsAccountsHeading": "Accounts & Organisationen",
  "git.repoCount_one": "{count} Repository",
  "git.repoCount_other": "{count} Repositories",
  "git.openInGitHub": "In GitHub öffnen",
  "git.configureInGitHub": "In GitHub konfigurieren",
  "git.disconnectAccount": "{account} trennen",
  "git.branchNotFound":
    "Branch in diesem Repository nicht gefunden. Wähle einen anderen Branch.",
  "git.branchLookupFailed":
    "Der Branch konnte nicht geprüft werden. Versuche es erneut.",
};

export default deGit;
