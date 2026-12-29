const deAgentSessions: Record<string, string> = {
  "agentSessions.pageTitle": "Agent-Sitzungen",
  "agentSessions.colTask": "Aufgabe",
  "agentSessions.colPhase": "Phase",
  "agentSessions.colPr": "PR",
  "agentSessions.colCreated": "Erstellt",
  "agentSessions.prBadge": "#{number}",
  "agentSessions.prState.open": "Offen",
  "agentSessions.prState.merged": "Gemergt",
  "agentSessions.prState.closed": "Geschlossen",
  "agentSessions.prAutoMerge": "Auto-Merge",
  "agentSessions.prMergeQueued": "In Merge-Queue",
  "agentSessions.prMergeQueuedHint":
    "In der Merge-Queue: GitHub führt ihn zusammen, sobald er an der Reihe ist.",
  "agentSessions.prAutoMergeEnabledBy": "Auto-Merge aktiviert von {login}",
  "agentSessions.prAutoMergeEnabled": "Auto-Merge aktiviert",
  "agentSessions.prAutoMergeHint":
    "GitHub führt ihn zusammen, sobald die erforderlichen Reviews und Checks bestanden sind.",
  "agentSessions.prAutoMergeMethod.merge": "Merge-Commit erstellen",
  "agentSessions.prAutoMergeMethod.squash": "Squash und Merge",
  "agentSessions.prAutoMergeMethod.rebase": "Rebase und Merge",
  "agentSessions.prStateFilter": "Nach Pull-Request-Status filtern",
  "agentSessions.prStateFilterAny": "Beliebig",
  "agentSessions.errorTitle": "Sitzungen konnten nicht geladen werden.",
  "agentSessions.retry": "Erneut versuchen",
  "agentSessions.emptyBody": "Sitzungen, die du startest, erscheinen hier.",
  "agentSessions.emptyArchivedTitle": "Keine archivierten Sitzungen",
  "agentSessions.emptyArchivedBody":
    "Sitzungen, die du archivierst, erscheinen hier.",
  "agentSessions.emptyFilteredTitle": "Keine passenden Sitzungen",
  "agentSessions.emptyFilteredBody":
    "Probiere eine andere Phase oder entferne die Filter.",
  "agentSessions.clearFilters": "Filter zurücksetzen",
  "agentSessions.phase.creating": "Wird erstellt",
  "agentSessions.phase.running": "Läuft",
  "agentSessions.phase.resuming": "Wird fortgesetzt",
  "agentSessions.phase.redispatching": "Wird neu zugewiesen",
  "agentSessions.phase.completed": "Abgeschlossen",
  "agentSessions.phase.failed": "Fehlgeschlagen",
  "agentSessions.phase.canceling": "Wird abgebrochen",
  "agentSessions.phase.canceled": "Abgebrochen",
  "agentSessions.taskLabel": "Aufgabe",
  "agentSessions.taskPlaceholder": "Beschreibe eine Coding-Aufgabe…",
  "agentSessions.mentionButton": "Repository oder Sitzung hinzufügen",
  "agentSessions.repoChip": "Repository {repo}",
  "agentSessions.keyboardHint":
    "Eingabetaste zum Starten · Umschalt+Eingabetaste für eine neue Zeile",
  "agentSessions.connectGitHubTitle": "Verbinde GitHub, um zu starten",
  "agentSessions.connectGitHubBody":
    "Cloud-Agents brauchen ein verbundenes GitHub-Repository. Verbinde die GitHub App für diesen Workspace und komm dann zurück, um eine Sitzung zu starten.",
  "agentSessions.connectGitHubSettings": "GitHub-Einstellungen",
  "agentSessions.exampleFixTests":
    "Behebe die fehlschlagenden Tests und öffne einen Draft-PR",
  "agentSessions.exampleAddReadme":
    "Füge eine README hinzu, die erklärt, wie das Projekt ausgeführt wird",
  "agentSessions.mentionCategoryRepos": "Repositories",
  "agentSessions.mentionCategoryReposDesc":
    "Beschränke die Sitzung auf ein verbundenes GitHub-Repository",
  "agentSessions.mentionCategorySessions": "Sitzungen",
  "agentSessions.mentionCategorySessionsDesc":
    "Verweise auf eine frühere Agent-Sitzung als Kontext",
  "agentSessions.mentionNoResults": "Keine Treffer",
  "agentSessions.mentionReposEmpty":
    "Noch keine Repositories. Verbinde ein GitHub-Konto oder gib der bex GitHub App Zugriff auf ein Repository.",
  "agentSessions.mentionSessionsEmpty": "Noch keine Sitzungen",
  "agentSessions.mentionConnected": "Über GitHub App verbunden",
  "agentSessions.mentionDefaultBranch": "Standard-Branch: {branch}",
  "agentSessions.agentLabel": "Agent",
  "agentSessions.modelLabel": "Modell",
  "agentSessions.modelDefaultOption": "{model} (Standard)",
  "agentSessions.modelFixed": "Dieser Agent nutzt immer {model}",
  "agentSessions.metaModel": "Modell: {model}",
  "agentSessions.sandboxLabel": "Sandbox",
  "agentSessions.sandboxSize": "{cpu} CPU-Kerne, {memory} GB RAM",
  "agentSessions.sandboxOption": "{name} · {size}",
  "agentSessions.sandboxDefaultOption": "{template} (Standard)",
  "agentSessions.sandboxWorkspaceDefault": "Workspace-Standard ({template})",
  "agentSessions.metaSandbox": "Sandbox: {template}",
  "agentSessions.githubCliInherit": "Übernehmen",
  "agentSessions.githubCliInheritOn": "Übernehmen (an)",
  "agentSessions.githubCliInheritOff": "Übernehmen (aus)",
  "agentSessions.githubCliOn": "An",
  "agentSessions.githubCliOff": "Aus",
  "agentSessions.githubCliOnMandatory":
    "Nicht verfügbar, solange GitHub CLI aus in diesem Workspace verbindlich ist.",
  "agentSessions.githubCliAdminOnly": "Nur Workspace-Admins können das ändern.",
  "agentSessions.githubCliTitle": "GitHub CLI für diese Sitzung: {choice}",
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED":
    "GitHub CLI aus ist in diesem Workspace verbindlich, daher kann eine Sitzung gh nicht einschalten. Wähle „Aus“ oder „Übernehmen“.",
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED_adminRequired":
    "Nur Workspace-Admins können GitHub CLI für eine Sitzung festlegen. Wähle „Übernehmen“.",
  "agentSessions.agent.claude": "Claude",
  "agentSessions.agent.gemini": "Gemini",
  "agentSessions.agent.codex": "Codex",
  "agentSessions.agent.muse": "Muse Code",
  "agentSessions.agent.deepseek": "DeepSeek Harness",
  "agentSessions.submit": "Sitzung starten",
  "agentSessions.submitting": "Wird gestartet…",
  "agentSessions.unavailableTitle": "Agent-Sitzungen sind nicht konfiguriert",
  "agentSessions.unavailableBody":
    "Diese Plattform hat Cloud-Agent-Sitzungen nicht aktiviert. Bitte deinen Betreiber, das Agent-Session-Gateway zu konfigurieren.",
  "agentSessions.dependencyUnavailableTitle":
    "Agent-Sitzungen sind vorübergehend nicht verfügbar",
  "agentSessions.dependencyUnavailableBody":
    "Eine Abhängigkeit der Plattform hat gerade Probleme. Deine Einrichtung ist unverändert; warte einen Moment und versuche es erneut.",
  "agentSessions.modelKeyMissingTitle":
    "Füge zuerst einen Schlüssel für den Modellanbieter hinzu",
  "agentSessions.modelKeyMissingBody":
    "Dieser Workspace hat noch keinen Modellzugriff. Ein Workspace-Admin kann unter Einstellungen → Agents den eigenen Schlüssel des Workspace für den Modellanbieter hinzufügen; komm danach hierher zurück.",
  "agentSessions.modelKeyMissingAction": "Einstellungen → Agents öffnen",
  "agentSessions.createErrorTitle": "Die Sitzung konnte nicht gestartet werden",
  "agentSessions.detailTitle": "Sitzung",
  "agentSessions.untitled": "Unbenannte Sitzung",
  "agentSessions.backToList": "Alle Sitzungen",
  "agentSessions.detailErrorTitle": "Diese Sitzung konnte nicht geladen werden",
  "agentSessions.failureTitle": "Sitzung fehlgeschlagen",
  "agentSessions.deliveryNoteTitle": "Änderungen nicht vollständig übergeben",
  "agentSessions.deliveryNoteHint":
    "Sende eine Folgenachricht und bitte den Agent, das Committen, Pushen und Aktualisieren des Pull Requests abzuschließen.",
  "agentSessions.failureReasonFallback":
    "Die Sitzung konnte nicht gestartet werden.",
  "agentSessions.failureRetry": "Erneut versuchen",
  "agentSessions.failureRetrying": "Neuer Versuch…",
  "agentSessions.capacityFailureTitle": "Sandbox-Kapazität erschöpft",
  "agentSessions.capacityFailureBody":
    "Dieser Workspace hat das Limit seines Tarifs für gleichzeitige Sandboxes erreicht. Wechsle auf einen höheren Tarif, um mehr gleichzeitig auszuführen, oder beende eine inaktive Sitzung und versuche es erneut.",
  "agentSessions.upgradePlan": "Tarif upgraden",
  "agentSessions.failureCause.pool_full": "Keine Sandbox-Maschine hatte Platz",
  "agentSessions.failureCause.image_pull":
    "Das Sandbox-Image konnte nicht geladen werden",
  "agentSessions.failureCause.runtime":
    "Die Sandbox-Runtime konnte nicht starten",
  "agentSessions.failureCause.quota":
    "Das Sandbox-Kontingent des Workspace hat sie abgelehnt",
  "agentSessions.failureCause.unknown": "Plattformproblem",
  "agentSessions.failureCause.turn_timeout":
    "Der Durchgang hat die maximale Laufzeit erreicht",
  "agentSessions.failureCause.no_progress":
    "Der Agent machte keinen Fortschritt mehr",
  "agentSessions.failureCause.tool_call_timeout":
    "Ein Tool-Aufruf dauerte zu lange",
  "agentSessions.failureCause.max_tokens":
    "Die Antwort des Modells hat ihr Ausgabelimit erreicht",
  "agentSessions.failureCause.max_turn_requests":
    "Der Agent hat sein Limit an Modellanfragen erreicht",
  "agentSessions.failureCause.model_request_size":
    "Die Unterhaltung ist zu groß für eine Modellanfrage",
  "agentSessions.failureCause.model_concurrency":
    "Zu viele Modellanfragen gleichzeitig",
  "agentSessions.failureCause.session_model_requests":
    "Die Sitzung hat ihr Limit an Modellanfragen erreicht",
  "agentSessions.failureCause.workspace_model_requests":
    "Der Workspace hat sein Limit an Modellanfragen erreicht",
  "agentSessions.provisioning": "Sandbox wird gestartet…",
  "agentSessions.metaDuration": "Dauer {duration}",
  "agentSessions.metaTurns_one": "{count} Durchgang",
  "agentSessions.metaTurns_other": "{count} Durchgänge",
  "agentSessions.cancel": "Abbrechen",
  "agentSessions.cancelDisabledCanceling": "Der Abbruch läuft bereits.",
  "agentSessions.canceling": "Wird abgebrochen…",
  "agentSessions.cancelSuccess": "Sitzung wird abgebrochen…",
  "agentSessions.cancelConfirmTitle": "Diese Sitzung abbrechen?",
  "agentSessions.cancelConfirmBody":
    "Dadurch wird der Agent gestoppt. Bereits in den Branch gepushte Commits und der PR bleiben erhalten.",
  "agentSessions.cancelConfirmDismiss": "Weiterlaufen lassen",
  "agentSessions.cancelConfirmProceed": "Sitzung abbrechen",
  "agentSessions.stopTurn": "Durchgang stoppen",
  "agentSessions.stoppingTurn": "Wird gestoppt…",
  "agentSessions.stopTurnHint":
    "Beendet nur den laufenden Durchgang. Die Sitzung bleibt offen, und Nachrichten in der Warteschlange behalten ihren Platz. Tastenkürzel: Ctrl/Cmd+Shift+Backspace.",
  "agentSessions.stopTurnStarting":
    "Der Durchgang startet noch. Du kannst ihn stoppen, sobald er läuft.",
  "agentSessions.stopTurnSuccess":
    "Der Durchgang wird gestoppt. Er endet innerhalb weniger Sekunden.",
  "agentSessions.steerErrorTitle": "Senden fehlgeschlagen",
  "agentSessions.steerPlaceholderIdle":
    "Sende eine Folgeanweisung, um einen neuen Durchgang auf demselben Branch zu starten.",
  "agentSessions.steerPlaceholderQueue":
    "Stelle eine Nachricht in die Warteschlange. Sie läuft, wenn der aktuelle Durchgang endet.",
  "agentSessions.steerHintIdle":
    "Diese Sitzung ist inaktiv — beim Senden einer Nachricht wird die Unterhaltung in einer frischen Sandbox auf demselben Branch fortgesetzt.",
  "agentSessions.steerHintQueue":
    "Der Agent arbeitet. Deine Nachricht steht in der Warteschlange und läuft als eigener Durchgang, wenn dieser endet.",
  "agentSessions.steerDisabledCanceling":
    "Diese Sitzung wird abgebrochen. Bereits gepushte Arbeit bleibt erhalten.",
  "agentSessions.steerDisabledCanceled": "Diese Sitzung wurde abgebrochen.",
  "agentSessions.steerDisabledStream":
    "Der Unterhaltungs-Stream ist nicht verfügbar, daher ist die Live-Steuerung pausiert.",
  "agentSessions.steerSubmit": "Senden",
  "agentSessions.steerSending": "Wird gesendet…",
  "agentSessions.steerSuccess":
    "Gesendet — ein neuer Durchgang wird zugewiesen.",
  "agentSessions.steerQueued":
    "In die Warteschlange gestellt. Sie läuft, wenn der aktuelle Durchgang endet.",
  "agentSessions.queueRegion": "Nachrichten in der Warteschlange",
  "agentSessions.queueTitle_one": "{count} Nachricht in der Warteschlange",
  "agentSessions.queueTitle_other": "{count} Nachrichten in der Warteschlange",
  "agentSessions.queueHint":
    "Sie laufen nacheinander in dieser Reihenfolge, nach dem aktuellen Durchgang.",
  "agentSessions.queuePosition": "Platz {position} in der Warteschlange",
  "agentSessions.queueAttachments_one": "{count} Anhang",
  "agentSessions.queueAttachments_other": "{count} Anhänge",
  "agentSessions.queueBlocked":
    "Konnte noch nicht starten: {reason}. Es wird automatisch erneut versucht.",
  "agentSessions.queueModel": "Wechselt die Sitzung zu {model}",
  "agentSessions.queueSendNow": "Jetzt senden",
  "agentSessions.queueMoveUp": "Nach oben",
  "agentSessions.queueMoveDown": "Nach unten",
  "agentSessions.queueEdit": "Bearbeiten",
  "agentSessions.queueRemove": "Entfernen",
  "agentSessions.queueEditLabel": "Nachricht in der Warteschlange bearbeiten",
  "agentSessions.queueEditSave": "Speichern",
  "agentSessions.queueEditSaveSendNow": "Speichern und jetzt senden",
  "agentSessions.queueEditDiscard": "Verwerfen",
  "agentSessions.queueEditHint":
    "Enter speichert, Shift+Enter fügt eine Zeile hinzu, Ctrl/Cmd+Enter speichert und sendet sofort, Esc verwirft.",
  "agentSessions.queueSendNowStopping":
    "Der aktuelle Durchgang wird gestoppt. Diese Nachricht läuft als Nächstes.",
  "agentSessions.queueSendNowNext": "Diese Nachricht läuft als Nächstes.",
  "agentSessions.errors.AGENT_SESSION_INPUT_INVALID":
    "Diese Eingabe ist ungültig. Prüfe Repository, Branch und Aufgabe und versuche es dann erneut.",
  "agentSessions.errors.AGENT_SESSION_ID_INVALID":
    "Diese Sitzungs-ID ist ungültig.",
  "agentSessions.errors.AGENT_SESSION_NOT_FOUND":
    "Diese Sitzung existiert nicht mehr.",
  "agentSessions.errors.AGENT_SESSION_CONFLICT":
    "Diese Sitzung ist mit einem anderen Vorgang beschäftigt. Versuche es gleich noch einmal.",
  "agentSessions.errors.AGENT_SESSION_BRANCH_IN_USE":
    "Eine andere Sitzung arbeitet bereits auf diesem Branch. Sende dieser Sitzung eine Nachricht oder verwende einen anderen bex-agent/-Branch.",
  "agentSessions.errors.AGENT_SESSION_FORK_REVIEW":
    "Diese Sitzung prüft den Pull Request eines Forks und nimmt daher keine Nachrichten an. Kommentieren Sie /bex review im Pull Request, um eine weitere Prüfung zu starten.",
  "agentSessions.errors.AGENT_SESSION_NOT_STEERABLE":
    "Diese Sitzung kann in ihrer aktuellen Phase ({phase}) nicht gesteuert werden.",
  "agentSessions.errors.AGENT_SESSION_NOT_RESUMABLE":
    "Diese Sitzung kann in ihrer aktuellen Phase ({phase}) nicht fortgesetzt werden.",
  "agentSessions.errors.AGENT_SESSION_NOT_ATTACHABLE":
    "Mit dieser Sitzung kann man sich in ihrer aktuellen Phase ({phase}) nicht verbinden.",
  "agentSessions.errors.AGENT_SESSION_TURN_IN_FLIGHT":
    "Ein Durchgang läuft bereits. Warte, bis er beendet ist, bevor du einen weiteren sendest.",
  "agentSessions.errors.AGENT_SESSION_QUEUE_FULL":
    "In dieser Sitzung warten bereits {max} Nachrichten. Warte, bis eine läuft, oder entferne eine, und sende dann erneut.",
  "agentSessions.errors.AGENT_SESSION_QUEUE_INLINE_SECRETS":
    "Eine Nachricht mit Inline-Secrets kann nicht in der Warteschlange warten, weil ihre Werte nie gespeichert werden. Sende sie, wenn die Sitzung inaktiv ist, oder nutze ein Workspace-Secret.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_DISPATCHED":
    "Diese Nachricht läuft bereits und kann nicht mehr geändert werden.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_NOT_FOUND":
    "Diese Nachricht ist nicht mehr in der Warteschlange.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_ATTACHMENTS_OWNED":
    "Diese Nachricht enthält Anhänge ihres Absenders, daher kann nur der Absender sie bearbeiten. Du kannst sie weiterhin verschieben oder entfernen.",
  "agentSessions.errors.AGENT_SESSION_NO_TURN_RUNNING":
    "Es läuft kein Durchgang, daher gibt es nichts zu stoppen.",
  "agentSessions.errors.AGENT_SESSION_TURN_STARTING":
    "Der Durchgang startet noch, daher gibt es noch nichts zu stoppen. Versuche es in ein paar Sekunden erneut.",
  "agentSessions.errors.AGENT_SESSION_MODEL_ENDPOINT_INVALID":
    "Der Modell-Endpunkt muss eine gültige HTTPS-URL sein.",
  "agentSessions.errors.AGENT_SESSION_MODEL_NOT_OFFERED":
    "Das Plattformmodell dieses Workspaces bietet {model} nicht an. Wähle ein Modell aus der Liste.",
  "agentSessions.errors.AGENT_SESSION_REPO_NOT_CONNECTED":
    "Dieses Repository ist nicht mit diesem Workspace verbunden. Verbinde sein GitHub-Konto oder gib der bex GitHub App Zugriff darauf, unter Kontoeinstellungen → Integrationen. Bei einem öffentlichen Repository kannst du auch ohne Repository starten und den Agent bitten, es zu klonen.",
  "agentSessions.errors.AGENT_SESSION_MODEL_PINNED":
    "Dieser Agent nutzt nur {pinnedModel}.",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID":
    "Der Egress-Allowlist-Eintrag „{entry}“ ist ungültig: {reason}",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID_unnamed":
    "Ein Eintrag der Egress-Allowlist ist ungültig: {reason}",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_IMMUTABLE":
    "Die Egress-Allowlist kann nach dem Start der Sitzung nicht mehr geändert werden.",
  "agentSessions.errors.AGENT_SESSION_EGRESS_PHASE_INVALID":
    "Die Egress-Allowlist kann in der aktuellen Phase dieser Sitzung nicht gesetzt werden.",
  "agentSessions.conversationLoading": "Unterhaltung wird geladen…",
  "agentSessions.conversationConnecting":
    "Verbindung zum Sitzungs-Stream wird hergestellt…",
  "agentSessions.conversationNotStarted":
    "Die Unterhaltung erscheint, sobald die Sandbox bereit ist.",
  "agentSessions.conversationEmpty": "Noch keine Unterhaltung.",
  "agentSessions.turnInterrupted":
    "Durchgang {turn} wurde unterbrochen, bevor er beendet war.",
  "agentSessions.turnRetentionSaving":
    "Deine Änderungen werden gespeichert, damit die nächste Nachricht daran anknüpfen kann.",
  "agentSessions.turnRetentionKept":
    "Deine Änderungen werden bis {time} aufbewahrt.",
  "agentSessions.turnRetentionKeptNoTime":
    "Deine Änderungen werden für deine nächste Nachricht aufbewahrt.",
  "agentSessions.turnRetentionContinued":
    "Die nächste Nachricht hat mit diesen Änderungen weitergemacht.",
  "agentSessions.turnRetentionLostExpired":
    "Deine nicht gepushten Änderungen gingen verloren, als die aufbewahrte Sandbox ablief.",
  "agentSessions.turnRetentionLostStorageFull":
    "Deine nicht gepushten Änderungen wurden nicht aufbewahrt, weil der Sandbox-Speicher des Workspace voll war.",
  "agentSessions.turnRetentionLostSaveFailed":
    "Deine nicht gepushten Änderungen konnten nicht gespeichert werden und gingen verloren.",
  "agentSessions.turnRetentionLostEditorOpen":
    "Deine nicht gepushten Änderungen wurden nicht aufbewahrt, weil in der Sandbox ein Editor geöffnet war.",
  "agentSessions.turnRetentionLostNotRestored":
    "Deine nicht gepushten Änderungen konnten nicht wiederhergestellt werden, daher begann die nächste Nachricht mit einem frischen Checkout.",
  "agentSessions.turnRetentionLost":
    "Deine nicht gepushten Änderungen gingen verloren.",
  "agentSessions.turnRetentionLostSandboxLost":
    "Deine nicht gepushten Änderungen gingen verloren, als der Durchgang fehlschlug und seine Sandbox nicht mehr da war.",
  "agentSessions.turnStakeCommits_one": "{count} nicht gepushter Commit",
  "agentSessions.turnStakeCommits_other": "{count} nicht gepushte Commits",
  "agentSessions.turnStakeChanges": "nicht committete Änderungen",
  "agentSessions.turnError": "Durchgang {turn} fehlgeschlagen",
  "agentSessions.continuitySessionLoad":
    "Der Agent wurde mit seinem wiederhergestellten Unterhaltungsstatus fortgesetzt.",
  "agentSessions.continuityReprime":
    "Agent neu gestartet — Kontext aus dem Sitzungsverlauf neu aufgebaut.",
  "agentSessions.continuityTaskRedelivery":
    "Agent neu gestartet — die ursprüngliche Aufgabe wurde erneut zugestellt.",
  "agentSessions.conversationEndedEmpty":
    "Diese Sitzung endete, bevor eine Unterhaltung aufgezeichnet wurde.",
  "agentSessions.conversationEnded": "Sitzung beendet.",
  "agentSessions.conversationIncomplete":
    "Ein Teil der Assistant-Ausgabe konnte nicht gesichert werden",
  "agentSessions.conversationUnavailable":
    "Der Unterhaltungs-Stream ist gerade nicht verfügbar.",
  "agentSessions.conversationUnavailableTerminal":
    "Das Unterhaltungsprotokoll ist für diese Sitzung nicht verfügbar.",
  "agentSessions.groupThought": "Überlegt",
  "agentSessions.groupPlan": "Plan",
  "agentSessions.planStepDone": "Fertig:",
  "agentSessions.planStepRunning": "Läuft:",
  "agentSessions.planStepPending": "Ausstehend:",
  "agentSessions.groupTerminal": "Terminal",
  "agentSessions.groupDiff": "Diff",
  "agentSessions.terminalNoOutput": "(keine Ausgabe)",
  "agentSessions.toolStateRunning": "Läuft",
  "agentSessions.toolStateDone": "Fertig",
  "agentSessions.toolStateDenied": "Abgelehnt",
  "agentSessions.toolStateInterrupted": "Unterbrochen",
  "agentSessions.toolStateError": "Fehlgeschlagen",
  "agentSessions.activityEdited_one": "{count} Datei bearbeitet",
  "agentSessions.activityEdited_other": "{count} Dateien bearbeitet",
  "agentSessions.activityRan_one": "{count} Befehl ausgeführt",
  "agentSessions.activityRan_other": "{count} Befehle ausgeführt",
  "agentSessions.activityRead_one": "{count} Datei gelesen",
  "agentSessions.activityRead_other": "{count} Dateien gelesen",
  "agentSessions.activitySearched_one": "{count} Mal gesucht",
  "agentSessions.activitySearched_other": "{count} Mal gesucht",
  "agentSessions.activitySubagents_one": "{count} Subagent ausgeführt",
  "agentSessions.activitySubagents_other": "{count} Subagents ausgeführt",
  "agentSessions.activityTools_one": "{count} Tool verwendet",
  "agentSessions.activityTools_other": "{count} Tools verwendet",
  "agentSessions.activityThought_one": "{count} Mal überlegt",
  "agentSessions.activityThought_other": "{count} Mal überlegt",
  "agentSessions.activityThinking": "Überlegt…",
  "agentSessions.activityFailed_one": "{count} fehlgeschlagen",
  "agentSessions.activityFailed_other": "{count} fehlgeschlagen",
  "agentSessions.outputClipped_one": "{formatted} Zeichen gekürzt",
  "agentSessions.outputClipped_other": "{formatted} Zeichen gekürzt",
  "agentSessions.showFullOutput": "Gesamte Ausgabe anzeigen",
  "agentSessions.hideFullOutput": "Gesamte Ausgabe ausblenden",
  "agentSessions.fullOutputNotRetained": "Gesamte Ausgabe nicht aufbewahrt",
  "agentSessions.fullOutputLoading": "Gesamte Ausgabe wird geladen…",
  "agentSessions.fullOutputError":
    "Die gesamte Ausgabe konnte nicht geladen werden.",
  "agentSessions.fullOutputCopy": "Gesamte Ausgabe kopieren",
  "agentSessions.fullOutputCopied": "Gesamte Ausgabe kopiert",
  "agentSessions.fullOutputCopyError":
    "Die gesamte Ausgabe konnte nicht kopiert werden",
  "agentSessions.conversationPartial":
    "Die Unterhaltung wurde nur teilweise geladen.",
  "agentSessions.liveStatus": "Agent-Status",
  "agentSessions.scrollToBottom": "Zum Neuesten scrollen",
  "agentSessions.recentSessions": "Zuletzt",
  "agentSessions.sidebarEmpty": "Noch keine Sitzungen",
  "agentSessions.sidebarLabel": "Agent-Sitzungen",
  "agentSessions.sidebarSearch": "Sitzungen durchsuchen",
  "agentSessions.sidebarSearchPlaceholder": "Sitzungen durchsuchen…",
  "agentSessions.sidebarNoMatches": "Keine passenden Sitzungen",
  "agentSessions.statusPhrase.prReady": "PR ist bereit",
  "agentSessions.statusPhrase.working": "Arbeitet…",
  "agentSessions.statusPhrase.waitingForSandbox":
    "Wartet auf eine Sandbox-Maschine",
  "agentSessions.menuMore": "Weitere Aktionen",
  "agentSessions.openPr": "Pull Request öffnen",
  "agentSessions.connect": "Verbinden",
  "agentSessions.openInZed": "In Zed öffnen",
  "agentSessions.openInZedHint":
    "Öffnet das /workspace der Sandbox über SSH. Erfordert den Zed-Editor. Eine geschlossene Sandbox startet, wenn Sie sich verbinden.",
  "agentSessions.connectSSH": "SSH",
  "agentSessions.sshCopy": "SSH-Befehl kopieren",
  "agentSessions.sshCopied": "SSH-Befehl kopiert",
  "agentSessions.sshCopyError": "Kopieren fehlgeschlagen",
  "agentSessions.groupThoughtFor": "{duration} überlegt",
  "agentSessions.terminalStatus.completed": "Agent fertig",
  "agentSessions.terminalStatus.failed": "Sitzung mit einem Fehler beendet",
  "agentSessions.terminalStatus.canceled": "Sitzung wurde abgebrochen",
  "agentSessions.tagsLabel": "Tags",
  "agentSessions.filterByTag": "Sitzungen mit dem Tag {tag} anzeigen",
  "agentSessions.filterTagged": "Getaggt mit {tag}",
  "agentSessions.archive": "Archivieren",
  "agentSessions.unarchive": "Aus Archiv holen",
  "agentSessions.archiveSuccess": "Sitzung archiviert",
  "agentSessions.undoArchive": "Rückgängig",
  "agentSessions.unarchiveSuccess": "Sitzung aus dem Archiv geholt",
  "agentSessions.archivedBadge": "Archiviert",
  "agentSessions.startedFromSnapshot": "Aus Snapshot gestartet",
  "agentSessions.startedFromSnapshotTitle":
    "Der letzte Durchgang wurde aus dem Umgebungs-Build {id} gestartet, wobei die Setup-Schritte bereits ausgeführt waren.",
  "agentSessions.delete": "Löschen",
  "agentSessions.deleting": "Wird gelöscht…",
  "agentSessions.deleteSuccess": "Sitzung gelöscht",
  "agentSessions.deleteConfirmTitle": "Diese Sitzung löschen?",
  "agentSessions.deleteConfirmBody":
    "Der Sitzungseintrag und sein Unterhaltungsprotokoll werden dauerhaft gelöscht. Gepushte Branches und Pull Requests auf GitHub bleiben unberührt. Das lässt sich nicht rückgängig machen.",
  "agentSessions.deleteConfirmDismiss": "Sitzung behalten",
  "agentSessions.deleteConfirmProceed": "Sitzung löschen",
  "agentSessions.colActions": "Aktionen",
  "agentSessions.filterActive": "Zuletzt",
  "agentSessions.filterArchived": "Archiviert",
  "agentSessions.filterAll": "Alle",
  "agentSessions.loadMore": "Mehr laden",
  "agentSessions.loadingMore": "Wird geladen…",
  "agentSessions.attachFiles": "Dateien anhängen",
  "agentSessions.attachmentRemove": "{name} entfernen",
  "agentSessions.attachmentTooLarge": "Größer als {max}",
  "agentSessions.attachmentTooMany": "Bis zu {max} Dateien pro Nachricht",
  "agentSessions.attachmentDropHint": "Dateien zum Anhängen hierher ziehen",
  "agentSessions.sharedFileLabel": "Hat eine Datei geteilt",
  "agentSessions.filesButton": "Dateien",
  "agentSessions.filesTitle": "Sitzungsdateien",
  "agentSessions.filesDescription":
    "Dateien, die du angehängt hast, und Dateien, die der Agent in dieser Sitzung geteilt hat.",
  "agentSessions.filesEmpty":
    "Noch keine Dateien. Hänge Dateien an eine Nachricht an oder bitte den Agent, eine zu teilen.",
  "agentSessions.filesError":
    "Die Dateien der Sitzung konnten nicht geladen werden.",
  "agentSessions.filesColumnName": "Name",
  "agentSessions.filesColumnFrom": "Von",
  "agentSessions.filesColumnTurn": "Durchgang",
  "agentSessions.filesColumnSize": "Größe",
  "agentSessions.filesFromInput": "Du",
  "agentSessions.filesFromOutput": "Agent",
  "agentSessions.filesLoadMore": "Mehr laden",
  "agentSessions.attachmentsBlockSend":
    "Entferne die Dateien, deren Upload fehlgeschlagen ist, um zu senden",
  "agentSessions.attachmentOpen": "{name} öffnen",
  "agentSessions.attachmentDownload": "{name} herunterladen",
  "agentSessions.attachmentUnavailable": "Nicht verfügbar",
  "agentSessions.attachmentUploading": "Wird hochgeladen, {percent} %",
  "agentSessions.attachmentReady": "Hochgeladen",
  "agentSessions.attachmentHttpError": "Upload fehlgeschlagen (HTTP {status})",
  "agentSessions.attachmentNetworkError":
    "Upload fehlgeschlagen: Netzwerkfehler",
  "agentSessions.attachmentsUploading":
    "Warte, bis die Dateien fertig hochgeladen sind…",
  "agentSessions.spendWarningTitle":
    "Die Ausgaben für Agent-Modelle liegen bei {percent} % des Limits dieses Monats",
  "agentSessions.spendWarningBody":
    "{used} von {cap} verbraucht. Neue Modellanfragen stoppen am Limit.",
  "agentSessions.spendWarningBodyCharge":
    "{used} von {cap} über das Abrechnungsguthaben hinaus verbraucht. Abrechnungsguthaben wird zuerst verwendet; sobald die darüber hinausgehenden Ausgaben {cap} erreichen, wird die hinterlegte Karte belastet und Sitzungen laufen weiter. Neue Modellanfragen stoppen nur, wenn die Belastung fehlschlägt.",
  "agentSessions.spendWarningBodyCeiling":
    "{used} von {cap} über das Abrechnungsguthaben hinaus verbraucht. Abrechnungsguthaben wird zuerst verwendet; neue Modellanfragen stoppen, sobald die darüber hinausgehenden Ausgaben {cap} erreichen.",
  "agentSessions.spendReachedTitle.cap":
    "Monatliches Ausgabenlimit für Agent-Modelle erreicht",
  "agentSessions.spendReachedTitle.newWorkspace":
    "Ausgabenlimit für neue Workspaces erreicht",
  "agentSessions.spendReachedTitle.locked":
    "Ausgaben für Agent-Modelle sind angehalten",
  "agentSessions.spendReachedBody.cap":
    "Dieser Workspace hat {used} seines monatlichen Limits von {cap} verbraucht, daher können keine neuen Sitzungen starten. Ein Workspace-Admin kann das Limit erhöhen, oder es wird am 1. (UTC) zurückgesetzt.",
  "agentSessions.spendReachedBody.capMax":
    "Dieser Workspace hat {used} seines monatlichen Limits von {cap} verbraucht, dem Höchstwert, auf den es sich setzen lässt, daher können keine neuen Sitzungen starten. Das Limit wird am 1. (UTC) zurückgesetzt; {support}, wenn du ein höheres Limit brauchst.",
  "agentSessions.spendReachedBody.newWorkspace":
    "Neue Workspaces können bis zu {cap} für das von bex bereitgestellte Modell ausgeben, bis ihre erste Zahlung erfolgreich war. Danach steigt das Limit, oder es wird am 1. (UTC) zurückgesetzt.",
  "agentSessions.spendReachedBody.locked":
    "Eine fehlgeschlagene oder angefochtene Zahlung begrenzt die Ausgaben dieses Workspaces für Agent-Modelle auf {cap}. Begleiche die offene Zahlung unter Abrechnung und starte dann eine neue Sitzung.",
  "agentSessions.spendIncreaseCap": "Limit erhöhen",
  "agentSessions.spendGoToBilling": "Zur Abrechnung",
  "agentSessions.spendBalanceDueTitle": "Eine Zahlung ist fehlgeschlagen",
  "agentSessions.spendBalanceDueBody":
    "Agent-Sitzungen mit dem von bex bereitgestellten Modell sind pausiert, bis die offene Rechnung bezahlt ist.",
  "agentSessions.spendReachedHiddenTitle":
    "Ausgabenlimit für Agent-Modelle erreicht",
  "agentSessions.spendReachedHiddenBody":
    "Dieser Workspace hat sein Ausgabenlimit für Agent-Modelle erreicht, daher können keine neuen Sitzungen mit dem von bex bereitgestellten Modell starten. Frag einen Workspace-Admin.",
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT":
    "Neue Workspaces können bis zu ihrer ersten erfolgreichen Zahlung höchstens {limit} Agent-Sitzungen gleichzeitig mit dem von bex bereitgestellten Modell ausführen. Warte, bis eine laufende Sitzung beendet ist, oder beende eine, und versuche es dann erneut.",
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT_locked":
    "Nach einer fehlgeschlagenen oder angefochtenen Zahlung kann dieser Workspace höchstens {limit} Agent-Sitzungen gleichzeitig mit dem von bex bereitgestellten Modell ausführen. Begleiche die offene Zahlung unter Abrechnung, um die Einschränkung aufzuheben.",
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_INVALID":
    "Das Ausgabenlimit muss über 0 $ und höchstens 100.000 $ liegen.",
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE":
    "Ein Ausgabenlimit gilt nur für Sitzungen mit dem von bex bereitgestellten Modell. Dieser Workspace verwendet seinen eigenen Modellschlüssel; entferne daher das Limit oder stelle den Workspace unter Einstellungen → Agents auf das bex-Modell um.",
  "agentSessions.spendLimitLabel": "Ausgabenlimit (USD)",
  "agentSessions.spendLimitPlaceholder": "Ausgabenlimit",
  "agentSessions.spendLimitHint":
    "Optional. Die Sitzung stoppt, sobald ihre Ausgaben für das bex-Modell diesen Betrag erreichen (über 0 $, höchstens 100.000 $).",
  "agentSessions.spendLimitInvalid":
    "Gib einen Betrag über 0 $ und höchstens 100.000 $ ein oder lass das Feld leer.",
  "agentSessions.failureSessionSpendLimitReached":
    "Diese Sitzung wurde gestoppt, weil ihre Modellausgaben das Sitzungslimit von {limit} erreicht haben. Starte eine neue Sitzung mit einem höheren Limit, um fortzufahren.",
  "agentSessions.spendNote": "Modellausgaben {spent}",
  "agentSessions.spendNoteWithLimit":
    "Modellausgaben {spent} vom Sitzungslimit von {limit}",
  "agentSessions.costNote":
    "Kosten {total} · Modell {model}, Compute {compute}",
  "agentSessions.costNoteWithLimit":
    "Kosten {total} · Modell {model} vom Sitzungslimit von {limit}, Compute {compute}",
  "agentSessions.resultTitle": "Ergebnis",
  "agentSessions.resultDraftTitle": "Ergebnisentwurf",
  "agentSessions.resultDraftHint":
    "Noch nicht final. Der Agent kann es noch ändern.",
  "agentSessions.resultCopy": "JSON kopieren",
  "agentSessions.resultCopied": "Kopiert",
  "agentSessions.failureSpendCapReached":
    "Dieser Workspace hat sein Ausgabenlimit für Agent-Modelle für den Monat erreicht. Ein Admin kann das Limit unter Einstellungen → Agents erhöhen, oder es wird am 1. (UTC) zurückgesetzt.",
  "agentSessions.failureRepoNotConnected":
    "Die GitHub-Verbindungen dieses Workspace erreichen das Repository der Sitzung nicht mehr, daher konnte bex es nicht klonen. Verbinde es unter Kontoeinstellungen → Integrationen erneut und versuche es dann noch einmal.",
  "agentSessions.failureStarterLostAccess":
    "Beendet, weil die Person, die diesen Durchgang gestartet hat, in diesem Workspace keine Agent-Durchgänge mehr starten darf. Ein Entwickler oder Admin kann eine Nachricht senden, um fortzufahren.",
  "agentSessions.failureBalanceDue":
    "Eine Zahlung für diesen Workspace ist fehlgeschlagen. Bezahle die offene Rechnung unter Abrechnung und starte dann eine neue Sitzung.",
  "agentSessions.failureProviderScheduleHint":
    "Der nächste geplante Lauf der Automatisierung findet wie gewohnt statt.",
  "agentSessions.failureLimitTitle": "Durchgang an einem Limit beendet",
  "agentSessions.failureSetupTitle": "Repository-Setup fehlgeschlagen",
  "agentSessions.failureSetupHint":
    "Ein Setup-Schritt in der Umgebung dieses Repositorys ist fehlgeschlagen, daher ist der Agent nicht gestartet und es sind keine Modellausgaben angefallen. Behebe den Schritt unter Einstellungen → Agents → Repository-Umgebungen und versuche es dann erneut.",
  "agentSessions.failureSetupAction": "Repository-Umgebung bearbeiten",
  "agentSessions.costTotal": "{amount} Modellkosten",
  "agentSessions.costTotalAll": "{amount} Gesamtkosten",
  "agentSessions.costBreakdown": "Modell {model} · Compute {compute}",
  "agentSessions.costByo": "Von deinem Anbieter abgerechnet",
  "agentSessions.costTitle": "Modellkosten pro Durchgang",
  "agentSessions.costTurn": "Durchgang {turn}",
  "agentSessions.costSetup": "Vor dem ersten Durchgang",
  "agentSessions.costTurnTokens":
    "{input} Input · {output} Output · {cache} Cache-Tokens",
  "agentSessions.costTurnEstimated_one":
    "Enthält {count} gestoppte Anfrage, nach Schätzung berechnet",
  "agentSessions.costTurnEstimated_other":
    "Enthält {count} gestoppte Anfragen, nach Schätzung berechnet",
  "agentSessions.costPricing":
    "Abgerechnet zu den Kosten des Modellanbieters + 30 %.",
  "agentSessions.secretsButton": "Secrets",
  "agentSessions.secretsButtonCount_one": "Secrets ({count} angehängt)",
  "agentSessions.secretsButtonCount_other": "Secrets ({count} angehängt)",
  "agentSessions.secretsTitle": "Secrets für diese Sitzung",
  "agentSessions.secretsDescription":
    "Der Agent liest jedes als Umgebungsvariable. Werte werden nie wieder angezeigt und im Protokoll geschwärzt.",
  "agentSessions.secretsWorkspace": "Workspace-Secrets",
  "agentSessions.secretsWorkspaceLoadFailed":
    "Die Agent-Secrets des Workspace konnten nicht geladen werden.",
  "agentSessions.secretsWorkspaceEmpty": "Noch keine Workspace-Secrets.",
  "agentSessions.secretsManage": "In den Einstellungen verwalten",
  "agentSessions.secretsInline": "Nur für diese Sitzung",
  "agentSessions.secretsRemove": "{name} entfernen",
  "agentSessions.secretsNamePlaceholder": "NAME",
  "agentSessions.secretsNameLabel": "Secret-Name",
  "agentSessions.secretsValuePlaceholder": "Wert",
  "agentSessions.secretsValueLabel": "Secret-Wert",
  "agentSessions.secretsAdd": "Hinzufügen",
  "agentSessions.secretsHint": "Wird mit der Sitzung gelöscht.",
  "agentSessions.secretsFull": "Eine Sitzung nimmt höchstens 20 Secrets auf.",
  "agentSessions.secretsDuplicate":
    "Diese Sitzung hat bereits ein Secret mit diesem Namen.",
  "agentSessions.secretsScopeRepo": "Dieses Repository",
  "agentSessions.secretsScopeOtherRepo": "Nur für {repo}",
  "agentSessions.appliedSecretsTitle": "Secrets im letzten Durchgang",
  "agentSessions.appliedSecretSource.inline": "diese Sitzung",
  "agentSessions.appliedSecretSource.explicit": "ausgewählt",
  "agentSessions.appliedSecretSource.repo": "Repository",
  "agentSessions.appliedSecretSource.workspace": "Workspace",
  "agentSessions.metaSecrets_one": "{count} Secret",
  "agentSessions.metaSecrets_other": "{count} Secrets",
  "agentSessions.skillsButton": "Skills",
  "agentSessions.skillsButtonCount_one": "Skills ({count} ausgewählt)",
  "agentSessions.skillsButtonCount_other": "Skills ({count} ausgewählt)",
  "agentSessions.skillsTitle": "Skills für diesen Durchgang",
  "agentSessions.skillsDescription":
    "Der Agent befolgt jeden ausgewählten Skill. Aktivierte Skills darf er auch von sich aus anwenden.",
  "agentSessions.skillsLoadFailed":
    "Die Skills des Workspace konnten nicht geladen werden.",
  "agentSessions.skillsEmpty": "Noch keine Skills in diesem Workspace.",
  "agentSessions.skillsManage": "Skills verwalten",
  "agentSessions.skillsArgumentsLabel": "Argumente für {name}",
  "agentSessions.skillsArgumentsPlaceholder": "Argumente (optional)",
  "agentSessions.skillsArgumentsInvalid":
    "Argumente bestehen aus einer Zeile, bis zu 4 KiB.",
  "agentSessions.skillsFull":
    "Ein Durchgang kann höchstens 5 Skills verwenden.",
  "agentSessions.skillsHint": "Argumente füllen $ARGUMENTS im Skill.",
  "agentSessions.skillsRemove": "{name} entfernen",
  "agentSessions.turnSkills": "In diesem Durchgang verwendete Skills",
  "agentSessions.turnOrigins": "Was diesen Durchgang gesteuert hat",
  "agentSessions.turnOriginReview": "Gesteuert durch ein Review von @{author}",
  "agentSessions.turnOriginReviewAnonymous": "Gesteuert durch ein PR-Review",
  "agentSessions.turnOriginComment":
    "Gesteuert durch einen PR-Kommentar von @{author}",
  "agentSessions.turnOriginCommentAnonymous":
    "Gesteuert durch einen PR-Kommentar",
  "agentSessions.turnOriginCiFailure":
    "Gesteuert durch einen fehlgeschlagenen CI-Lauf",
  "agentSessions.turnOriginCiFailureOnBase":
    "Gesteuert durch einen fehlgeschlagenen CI-Lauf; einige Checks schlagen auch auf {base} fehl, nicht wegen dieser Änderung",
  "agentSessions.turnOriginsStart": "Was diese Sitzung gestartet hat",
  "agentSessions.turnOriginStartComment":
    "Gestartet durch den Kommentar von @{author}",
  "agentSessions.turnOriginStartCommentAnonymous":
    "Gestartet durch einen PR-Kommentar",
  "agentSessions.lineage.childSessions": "Untergeordnete Sitzungen",
  "agentSessions.lineage.childCardTitle": "Hat eine Sitzung erstellt",
  "agentSessions.lineage.agentsPanel": "Agents",
  "agentSessions.lineage.viewSession": "Sitzung ansehen",
  "agentSessions.lineage.parentSession": "Übergeordnete Sitzung",
  "agentSessions.lineage.collapsePanel": "Agents-Bereich einklappen",
  "agentSessions.lineage.expandPanel": "Agents-Bereich ausklappen",
  "agentSessions.lineage.collapseChildren":
    "Untergeordnete Sitzungen ausblenden",
  "agentSessions.lineage.expandChildren": "Untergeordnete Sitzungen anzeigen",
  "agentSessions.lineage.status.working": "Arbeitet",
  "agentSessions.lineage.status.done": "Fertig",
  "agentSessions.lineage.status.failed": "Fehlgeschlagen",
  "agentSessions.lineage.status.canceled": "Abgebrochen",
  "agentSessions.sidebarMine": "Meine",
  "agentSessions.sidebarEveryone": "Alle",
  "agentSessions.sidebarOwnerFilter": "Wessen Sitzungen",
  "agentSessions.sidebarEmptyMine":
    "Keine von dir gestarteten Sitzungen. Ältere Sitzungen findest du unter Alle.",
  "agentSessions.startedByPerson": "Gestartet von {name}",
  "agentSessions.startedForPerson": "für {name}",
  "agentSessions.editTags": "Tags bearbeiten",
  "agentSessions.editTagsTitle": "Tags bearbeiten",
  "agentSessions.editTagsDescription":
    "Tags ersetzen die aktuellen Tags der Sitzung. Trenne sie mit Kommas oder Leerzeichen; leer lassen, um alle zu entfernen.",
  "agentSessions.editTagsHint":
    "Bis zu 20 Tags: Kleinbuchstaben, Ziffern, Doppelpunkt, Unterstrich oder Bindestrich.",
  "agentSessions.editTagsSave": "Tags speichern",
  "agentSessions.editTagsSaved": "Tags gespeichert",
  "agentSessions.settings": "Einstellungen",
  "agentSessions.settingsTitle": "Sitzungseinstellungen",
  "agentSessions.settingsDescription":
    "Was für diese Sitzung gilt, während sie läuft. Nur Workspace-Admins können das ändern.",
  "agentSessions.settingsGithubCliHint":
    "Aus schaltet gh für diese Sitzung und die von ihr gestarteten Sitzungen ab ihrem nächsten gh-Aufruf ab. Ein oder Übernehmen gibt gh ab dem nächsten Durchgang der Sitzung zurück.",
  "agentSessions.settingsSave": "Einstellungen speichern",
  "agentSessions.settingsSaved": "Einstellungen gespeichert",
  "agentSessions.terminalButton": "Terminal",
  "agentSessions.terminalTitle": "Terminal",
  "agentSessions.terminalDescription":
    "Eine Shell in der Sandbox dieser Sitzung, in /workspace. Beim Öffnen startet eine geschlossene Sandbox.",
  "agentSessions.terminalConnecting":
    "Verbindung zur Sandbox wird hergestellt…",
  "agentSessions.terminalStarting": "Sandbox wird gestartet…",
  "agentSessions.terminalStartingDetail":
    "Die Shell öffnet sich, sobald die Sandbox läuft, meist innerhalb einer Minute.",
  "agentSessions.terminalStillStarting":
    "Die Sandbox wird noch gestartet ({elapsed}). Die Shell öffnet sich, sobald sie läuft.",
  "agentSessions.terminalConnected": "Verbunden",
  "agentSessions.terminalClosed": "Sitzung geschlossen",
  "agentSessions.terminalErrorStatus": "Verbindungsfehler",
  "agentSessions.terminalEnded": "Sitzung beendet",
  "agentSessions.terminalReconnect": "Neu verbinden",
  "agentSessions.terminalErrorGeneric":
    "Es konnte keine Shell in der Sandbox geöffnet werden.",
  "agentSessions.terminalUnavailable":
    "Das Terminal im Browser ist auf dieser Plattform nicht aktiviert. Öffne die Sandbox stattdessen über Verbinden per SSH.",
  "agentSessions.terminalCanceled":
    "Diese Sitzung wurde abgebrochen und hat keine Sandbox zum Öffnen.",
  "agentSessions.terminalArchived":
    "Diese Sitzung ist archiviert, und ihre Sandbox wurde geschlossen. Hebe die Archivierung auf, um ihr Terminal zu öffnen.",
  "agentSessions.terminalCannotStart":
    "Diese Sitzung läuft nicht, und ihre Sandbox wurde geschlossen. Um sie erneut zu starten, sende der Sitzung eine Nachricht und öffne dann das Terminal erneut.",
  "agentSessions.terminalStartRefused":
    "Die Sandbox konnte nicht starten: {reason}",
  "agentSessions.terminalEndRevoked":
    "Dein Zugriff auf diese Sitzung wurde beendet.",
  "agentSessions.terminalEndSandboxGone":
    "Die Sandbox wurde gestoppt. Verbinde dich neu, um sie wieder zu starten.",
  "agentSessions.terminalEndTimeout":
    "Das Terminal hat sein Zeitlimit erreicht. Verbinde dich neu, um weiterzuarbeiten.",
  "agentSessions.terminalEndUnverified":
    "Dein Zugriff konnte nicht erneut geprüft werden, daher wurde das Terminal geschlossen. Verbinde dich neu, um es erneut zu versuchen.",
  "agentSessions.terminalEndNoSandbox":
    "Die Sandbox ist nicht gestartet. Verbinde dich neu, um es erneut zu versuchen.",
  "agentSessions.terminalEndWakeTimeout":
    "Die Sandbox ist nicht rechtzeitig gestartet. Verbinde dich neu, um es erneut zu versuchen.",
  "agentSessions.terminalSandboxClosed":
    "Die Sandbox dieser Sitzung wurde geschlossen. Starte sie, um eine Shell zu öffnen.",
  "agentSessions.terminalStartSandbox": "Sandbox starten",
};

export default deAgentSessions;
