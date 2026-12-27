const deCapabilities: Record<string, string> = {
  "capabilities.reasonCanCreate":
    "Deine Rolle darf diese Änderung nicht vornehmen. Frag einen Workspace-Admin.",
  "capabilities.reasonCanOperate":
    "Deine Rolle darf diesen Service nur ansehen. Bitte einen Workspace-Admin, Änderungen vorzunehmen.",
  "capabilities.reasonCanViewSensitive":
    "Deine Rolle darf Secret-Werte nicht anzeigen. Frag einen Workspace-Admin.",
  "capabilities.reasonCanManageBilling":
    "Deine Rolle darf die Abrechnung nicht verwalten. Frag einen Workspace-Admin oder ein Abrechnungsmitglied.",
  "capabilities.reasonCanViewBilling":
    "Deine Rolle darf die Abrechnungsdetails nicht sehen. Frag einen Workspace-Admin.",
  "capabilities.reasonCanViewActivity":
    "Deine Rolle darf Service-Ereignisse, Deployments und Metriken nicht sehen. Frag einen Workspace-Admin.",
  "capabilities.reasonCanViewLogs":
    "Deine Rolle darf keine Logs sehen. Frag einen Workspace-Admin.",
  "capabilities.roleDeniedTitle": "Für deine Rolle nicht verfügbar",
  "capabilities.reasonCanManage":
    "Deine Rolle darf Mitglieder nicht verwalten. Frag einen Workspace-Admin.",
  "capabilities.actionDenied":
    "Deine Rolle darf diese Aktion nicht ausführen. Frag einen Workspace-Admin.",
  "capabilities.actionAdminOnly": "Diese Aktion ist Admins vorbehalten.",
  "capabilities.actionPrimaryOnly":
    "Diese Aktion gilt für die primäre Datenbank, nicht für ein Lesereplikat.",
  "capabilities.actionUnavailable":
    "Der Server konnte diese Aktion gerade nicht bestätigen. Versuche es erneut.",
  "capabilities.actionChecking":
    "Es wird geprüft, ob du diese Aktion ausführen darfst…",
  "capabilities.blockedProtectedConfirmation":
    "Diese geschützte Ressource braucht eine zusätzliche Bestätigung, bevor diese Aktion ausgeführt werden kann.",
  "capabilities.blockedSuspended":
    "Nicht verfügbar, solange der Service pausiert ist. Setze ihn zuerst fort.",
  "capabilities.blockedNotSuspended":
    "Diese Ressource läuft bereits, es gibt also nichts fortzusetzen.",
  "capabilities.blockedNoActiveDeploy":
    "Es gibt gerade kein aktives Deployment, das abgebrochen werden könnte.",
  "capabilities.blockedNoActiveRun":
    "Es gibt gerade keinen aktiven Lauf, der abgebrochen werden könnte.",
  "capabilities.blockedNoEligibleRollbackTarget":
    "Kein früheres Deployment kommt als Rollback-Ziel infrage.",
  "capabilities.blockedBillingBlocked":
    "Die Abrechnung braucht Aufmerksamkeit, bevor diese Aktion ausgeführt werden kann. Kläre das unter Abrechnung.",
  "capabilities.blockedExpired":
    "Der kostenlose Plan ist abgelaufen, daher bleibt diese Ressource pausiert. Wechsle zu einem kostenpflichtigen Plan, um sie fortzusetzen.",
  "capabilities.blockedRecoveryFailed":
    "Die Wiederherstellung dieser Datenbank ist fehlgeschlagen, daher bleibt sie in diesem Zustand, bis sie gelöscht wird. Lösche sie und starte eine neue Wiederherstellung.",
  "capabilities.blockedFreeHoursExhausted":
    "Dieser Workspace hat seine monatlichen kostenlosen Instanzstunden aufgebraucht, daher bleibt dieser Service pausiert. Kostenlose Services werden nächsten Monat fortgesetzt, oder wechsle zu einem kostenpflichtigen Plan, um ihn jetzt auszuführen.",
  "capabilities.blockedBandwidthExhausted":
    "Dieser Workspace hat seine monatlich enthaltene Bandbreite aufgebraucht, daher bleibt dieser Service pausiert. Services werden nächsten Monat fortgesetzt, oder hinterlege eine Zahlungsmethode, um sie jetzt auszuführen.",
  "capabilities.blockedHighEgress":
    "Dieser kostenlose Webservice hat ungewöhnlich viel Traffic ins öffentliche Internet gesendet und bleibt daher pausiert. Upgrade seinen Compute-Plan, um ihn auszuführen.",
  "capabilities.blockedPaidPlanRequired":
    "Shell-Zugriff erfordert einen kostenpflichtigen Compute-Plan. Kostenlose Services haben kein SSH und keine Shell.",
  "capabilities.blockedScalePlanRequired":
    "Inbound-IP-Regeln für Webservices und statische Sites erfordern den Scale-Plan oder höher.",
  "capabilities.blockedNoRunningInstance":
    "Dieser Service hat noch kein Live-Deployment. Deploye ihn zuerst oder warte, bis ein laufendes Deployment live ist.",
  "capabilities.blockedNoSuccessfulBuild":
    "Noch kein erfolgreicher Build erkannt. Warte, bis das erste Deployment live ist.",
  "capabilities.blockedBuildSourceNotBuilt":
    "Die Build-Quelle dieses Services wurde noch nicht gebaut. Starte dort zuerst einen Build.",
  "capabilities.blockedDiskAttached":
    "Dieser Service hat bereits eine Disk. Ein Service kann nur eine haben.",
  "capabilities.blockedMultipleInstances":
    "Services mit einer persistenten Disk können nur eine einzelne Instanz ausführen. Skaliere auf 1 Instanz herunter, bevor du eine Disk hinzufügst.",
  "capabilities.blockedAutoscalingEnabled":
    "Services mit einer persistenten Disk können kein Autoscaling verwenden. Deaktiviere Autoscaling, bevor du eine Disk hinzufügst.",
  "capabilities.blockedDiskRestoreInProgress":
    "Auf diese Disk wird bereits ein Snapshot wiederhergestellt. Warte, bis diese Wiederherstellung abgeschlossen ist.",
  "capabilities.blockedUnavailable":
    "Der Server konnte diese Aktion gerade nicht bestätigen. Versuche es erneut.",
  "capabilities.blockedGeneric":
    "Der Server erlaubt diese Aktion gerade nicht. Versuche es erneut.",
  "capabilities.grantUnavailable":
    "Die Berechtigungen konnten nicht aktualisiert werden. Versuche es erneut — das ist keine Rollenänderung.",
  "capabilities.grantStale":
    "Die Berechtigungen müssen aktualisiert werden, bevor diese Aktion ausgeführt werden kann.",
};

export default deCapabilities;
