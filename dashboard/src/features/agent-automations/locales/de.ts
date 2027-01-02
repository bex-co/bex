const deAgentAutomations: Record<string, string> = {
  "agentAutomations.pageTitle": "Automatisierungen",
  "agentAutomations.detailTitle": "Automatisierung",
  "agentAutomations.pageDescription":
    "Starte nach Zeitplan eine Agent-Sitzung. Jeder Lauf verwendet die Aufgabe und die Einstellungen, die du hier speicherst.",
  "agentAutomations.create": "Automatisierung erstellen",
  "agentAutomations.createTitle": "Automatisierung erstellen",
  "agentAutomations.editTitle": "Automatisierung bearbeiten",
  "agentAutomations.createSubmit": "Automatisierung erstellen",
  "agentAutomations.editSubmit": "Änderungen speichern",
  "agentAutomations.createDenied":
    "Nur Mitglieder mit der Rolle Entwickler oder höher können Automatisierungen erstellen.",
  "agentAutomations.backToList": "Zurück zu den Automatisierungen",
  "agentAutomations.backToAutomation": "Zurück zur Automatisierung",
  "agentAutomations.tabMine": "Meine",
  "agentAutomations.tabAll": "Alle",
  "agentAutomations.emptyMineTitle": "Du hast noch keine Automatisierungen",
  "agentAutomations.emptyAllTitle":
    "Dieser Workspace hat noch keine Automatisierungen",
  "agentAutomations.emptyBody":
    "Eine Automatisierung startet nach Zeitplan eine Agent-Sitzung, z. B. jeden Werktag um 09:00, mit der Aufgabe, dem Repository und den Limits, die du wählst.",
  "agentAutomations.loadMore": "Mehr laden",
  "agentAutomations.loadFailed":
    "Automatisierungen konnten nicht geladen werden.",
  "agentAutomations.retry": "Erneut versuchen",
  "agentAutomations.forbidden":
    "Nur Mitglieder mit der Rolle Entwickler oder höher können Automatisierungen nutzen.",
  "agentAutomations.notFound":
    "Diese Automatisierung existiert nicht oder wurde gelöscht.",
  "agentAutomations.noTrigger": "Kein Zeitplan",
  "agentAutomations.nextRun": "Nächster Lauf",
  "agentAutomations.lastRun": "Letzter Lauf",
  "agentAutomations.neverRun": "nie",
  "agentAutomations.lastSession": "Sitzung ansehen",
  "agentAutomations.pauseLabel": "{name} pausieren",
  "agentAutomations.resumeLabel": "{name} fortsetzen",
  "agentAutomations.pausedBadge": "Pausiert",
  "agentAutomations.ended": "Beendet",
  "agentAutomations.active": "Aktiv",
  "agentAutomations.paused.repeated_failures": "Pausiert: wiederholte Fehler",
  "agentAutomations.paused.creator_lost_access":
    "Pausiert: Ersteller hat keinen Zugriff mehr",
  "agentAutomations.paused.template_invalid": "Pausiert: Vorlage ungültig",
  "agentAutomations.paused.app_disconnected":
    "Pausiert: verbundene App getrennt",
  "agentAutomations.paused.unknown": "Von der Plattform pausiert",
  "agentAutomations.pausedExplain.repeated_failures":
    "Diese Automatisierung wurde nach {failures} fehlgeschlagenen Läufen in Folge pausiert. Prüfe den Laufverlauf, behebe die Ursache und setze sie dann fort.",
  "agentAutomations.pausedExplain.creator_lost_access":
    "Das Mitglied, das diese Automatisierung erstellt hat, darf keine Sitzungen mehr starten. Ein Workspace-Admin kann sie übernehmen, wodurch sie fortgesetzt wird.",
  "agentAutomations.pausedExplain.template_invalid":
    "Die Sitzungsvorlage besteht die Validierung nicht mehr, zum Beispiel weil sich ein Secret oder eine Modelleinstellung geändert hat. Ihr Ersteller kann sie bearbeiten und dann fortsetzen.",
  "agentAutomations.pausedExplain.app_disconnected":
    "Die verbundene App, die diese Automatisierung erstellt oder zuletzt geändert hat, wurde getrennt. Prüfe, was sie ausführt, und setze sie dann fort, damit sie weiter nach Zeitplan läuft.",
  "agentAutomations.pausedExplain.unknown":
    "Die Plattform hat diese Automatisierung pausiert. Setze sie fort, sobald die Ursache behoben ist.",
  "agentAutomations.pausedToast": "{name} pausiert.",
  "agentAutomations.resumedToast": "{name} fortgesetzt.",
  "agentAutomations.resumeTimePast":
    "{name} kann nicht fortgesetzt werden: Der Zeitpunkt für den Lauf ist vorbei. Bearbeite die Automatisierung, wähle einen anderen Zeitpunkt und setze sie dann fort.",
  "agentAutomations.resumeEnded":
    "{name} kann nicht fortgesetzt werden: Vor dem Enddatum des Zeitplans gibt es keinen Lauf mehr. Bearbeite die Automatisierung, wähle ein späteres Enddatum und setze sie dann fort.",
  "agentAutomations.runStartedToast": "{name} hat eine Sitzung gestartet.",
  "agentAutomations.runSettledToast": "{name} ausgeführt: {outcome}.",
  "agentAutomations.tookOverToast": "{name} gehört jetzt dir.",
  "agentAutomations.deletedToast": "{name} gelöscht.",
  "agentAutomations.createdToast": "{name} erstellt.",
  "agentAutomations.updatedToast": "{name} gespeichert.",
  "agentAutomations.actionFailed":
    "Das hat nicht geklappt. Versuche es erneut.",
  "agentAutomations.saveFailed":
    "Die Automatisierung konnte nicht gespeichert werden. Versuche es erneut.",
  "agentAutomations.actionsLabel": "Aktionen der Automatisierung",
  "agentAutomations.runNow": "Jetzt ausführen",
  "agentAutomations.runNowPausedHint":
    "Setze diese Automatisierung fort, bevor du sie ausführst.",
  "agentAutomations.pause": "Pausieren",
  "agentAutomations.resume": "Fortsetzen",
  "agentAutomations.edit": "Bearbeiten",
  "agentAutomations.editCreatorOnly":
    "Nur das Mitglied, das diese Automatisierung erstellt hat, kann sie bearbeiten.",
  "agentAutomations.takeOver": "Übernehmen",
  "agentAutomations.takeOverAdminOnly":
    "Nur ein Workspace-Admin, der diese Automatisierung nicht erstellt hat, kann sie übernehmen.",
  "agentAutomations.takeOverTitle": "{name} übernehmen?",
  "agentAutomations.takeOverBody":
    "Künftige Läufe starten Sitzungen als du, mit deinem Zugriff, und die Vorlage wird mit deinem Zugriff erneut geprüft. Eine Automatisierung, die pausiert wurde, weil ihr Ersteller den Zugriff verloren hat, wird fortgesetzt.",
  "agentAutomations.delete": "Löschen",
  "agentAutomations.deleteTitle": "{name} löschen?",
  "agentAutomations.deleteBody":
    "Die Automatisierung und ihr Laufverlauf werden gelöscht. Bereits gestartete Sitzungen bleiben erhalten.",
  "agentAutomations.settingsTitle": "Einstellungen",
  "agentAutomations.row.status": "Status",
  "agentAutomations.row.schedule": "Zeitplan",
  "agentAutomations.row.nextRun": "Nächster Lauf",
  "agentAutomations.row.lastRun": "Letzter Lauf",
  "agentAutomations.row.createdBy": "Erstellt von",
  "agentAutomations.row.repo": "Repository",
  "agentAutomations.row.agent": "Agent",
  "agentAutomations.row.spendLimit": "Ausgabenlimit pro Lauf",
  "agentAutomations.row.emailNotifications": "E-Mail-Benachrichtigungen",
  "agentAutomations.row.secrets": "Secrets",
  "agentAutomations.row.skills": "Skills",
  "agentAutomations.taskTitle": "Aufgabe",
  "agentAutomations.noRepo": "Keines (reine Chat-Sitzung)",
  "agentAutomations.noSpendLimit": "Kein Limit",
  "agentAutomations.none": "Keine",
  "agentAutomations.runsTitle": "Laufverlauf",
  "agentAutomations.runsDescription":
    "Jeder geplante und manuelle Lauf, neueste zuerst.",
  "agentAutomations.runsEmpty": "Noch keine Läufe.",
  "agentAutomations.runs.fireAt": "Auslösezeit",
  "agentAutomations.runs.outcome": "Ergebnis",
  "agentAutomations.runs.session": "Sitzung",
  "agentAutomations.runs.missed": "Verpasst",
  "agentAutomations.runs.error": "Fehler",
  "agentAutomations.runs.openSession": "Sitzung öffnen",
  "agentAutomations.outcome.started": "Gestartet",
  "agentAutomations.outcome.claimed": "In Bearbeitung",
  "agentAutomations.outcome.skipped_overlap": "Übersprungen",
  "agentAutomations.outcome.failed_create": "Fehlgeschlagen",
  "agentAutomations.outcome.denied": "Abgelehnt",
  "agentAutomations.outcome.didNotStart": "Nicht gestartet",
  "agentAutomations.outcome.unknown": "Unbekannt",
  "agentAutomations.section.details": "Details",
  "agentAutomations.section.schedule": "Zeitplan",
  "agentAutomations.section.scheduleDescription":
    "Wann die Automatisierung läuft. Die Zeitzone legt fest, was 09:00 bedeutet.",
  "agentAutomations.section.session": "Sitzung",
  "agentAutomations.section.sessionDescription":
    "Die Agent-Sitzung, die jeder Lauf startet, mit denselben Optionen wie eine neue Sitzung auf der Seite „Agents“.",
  "agentAutomations.field.name": "Name",
  "agentAutomations.field.frequency": "Wiederholung",
  "agentAutomations.field.minute": "Minute nach der vollen Stunde",
  "agentAutomations.field.at": "Uhrzeit",
  "agentAutomations.field.weekdays": "Tage",
  "agentAutomations.field.runAt": "Datum und Uhrzeit",
  "agentAutomations.field.cron": "Cron-Ausdruck",
  "agentAutomations.field.timezone": "Zeitzone",
  "agentAutomations.field.endsOn": "Endet am (optional)",
  "agentAutomations.field.task": "Aufgabe",
  "agentAutomations.field.repo": "Repository",
  "agentAutomations.field.agent": "Agent",
  "agentAutomations.field.model": "Modell",
  "agentAutomations.field.template": "Sandbox",
  "agentAutomations.field.spendLimit": "Ausgabenlimit pro Lauf (USD)",
  "agentAutomations.field.emailNotifications": "E-Mail-Benachrichtigungen",
  "agentAutomations.field.secrets": "Secrets",
  "agentAutomations.field.skills": "Skills",
  "agentAutomations.frequency.hour": "Jede Stunde",
  "agentAutomations.frequency.day": "Jeden Tag",
  "agentAutomations.frequency.week": "Jede Woche",
  "agentAutomations.frequency.once": "Einmalig",
  "agentAutomations.frequency.custom": "Benutzerdefiniert (Cron)",
  "agentAutomations.emailNotifications.always": "Immer",
  "agentAutomations.emailNotifications.on_failure": "Bei Fehlschlag",
  "agentAutomations.emailNotifications.on_success": "Bei Erfolg",
  "agentAutomations.emailNotifications.never": "Nie",
  "agentAutomations.weekday.mon": "Mo",
  "agentAutomations.weekday.tue": "Di",
  "agentAutomations.weekday.wed": "Mi",
  "agentAutomations.weekday.thu": "Do",
  "agentAutomations.weekday.fri": "Fr",
  "agentAutomations.weekday.sat": "Sa",
  "agentAutomations.weekday.sun": "So",
  "agentAutomations.help.name":
    "Kleinbuchstaben, Ziffern und einzelne Bindestriche, bis zu 64 Zeichen.",
  "agentAutomations.help.minute": "0 bis 59.",
  "agentAutomations.help.runAt":
    "Wird in der unten gewählten Zeitzone gelesen ({zone}).",
  "agentAutomations.help.cron":
    "Fünf Felder: Minute Stunde Tag-des-Monats Monat Wochentag. Läufe dürfen nicht näher als 5 Minuten beieinander liegen.",
  "agentAutomations.help.endsOn":
    "Der letzte Tag, an dem sie laufen kann. Leer lassen, damit sie läuft, bis du sie pausierst.",
  "agentAutomations.help.task":
    "Was der Agent bei jedem Lauf tun soll. Nenne das erwartete Ergebnis.",
  "agentAutomations.help.repo":
    "Optional. Ohne Repository ist jeder Lauf eine reine Chat-Sitzung. Jeder Lauf arbeitet auf einem neuen bex-agent-Branch.",
  "agentAutomations.help.spendLimit":
    "Eine Obergrenze für die Modellkosten pro Lauf. Erforderlich, wenn Läufe das Plattformmodell verwenden.",
  "agentAutomations.help.model":
    "Das Modell, das jeder Lauf nutzt. Beim Standard folgt es dem Workspace.",
  "agentAutomations.help.modelUnoffered":
    "{model} wird in diesem Workspace nicht mehr angeboten: Ein Admin hat es ausgeschaltet, oder es ist nicht mehr im Plattformkatalog. Läufe nutzen stattdessen den Workspace-Standard {fallback}. Wähle ein angebotenes Modell, um Änderungen zu speichern.",
  "agentAutomations.help.template":
    "Die Maschine, die die Sandbox jedes Laufs bekommt. Der Workspace-Standard folgt bei jedem Lauf Einstellungen → Agents.",
  "agentAutomations.help.githubCli":
    "Ob ihre Sitzungen gh bekommen. „Übernehmen“ folgt „GitHub CLI für Automatisierungen“ unter Einstellungen → Agents.",
  "agentAutomations.help.emailNotifications":
    "Bei welchen Läufen du eine E-Mail bekommst. Bei einer Pausierung durch die Plattform immer.",
  "agentAutomations.field.includeFinalResponse":
    "Die letzte Antwort des Agenten in die E-Mail aufnehmen",
  "agentAutomations.help.includeFinalResponse":
    "Fügt der E-Mail nach einem abgeschlossenen oder fehlgeschlagenen Lauf die letzte Nachricht des Agenten hinzu. Lange Antworten werden gekürzt.",
  "agentAutomations.row.finalResponse": "Letzte Antwort in E-Mail",
  "agentAutomations.finalResponse.included": "Enthalten",
  "agentAutomations.finalResponse.notIncluded": "Nicht enthalten",
  "agentAutomations.help.secrets":
    "Workspace-Secrets, die der Agent als Umgebungsvariablen erhält. Füge sie in den Workspace-Einstellungen hinzu.",
  "agentAutomations.noSecrets": "Keine Secrets",
  "agentAutomations.noSkills": "Keine Skills",
  "agentAutomations.placeholder.name": "nightly-dependency-check",
  "agentAutomations.placeholder.repo": "owner/repository",
  "agentAutomations.placeholder.model": "Workspace-Standard",
  "agentAutomations.placeholder.template": "Workspace-Standard",
  "agentAutomations.summary": "Läuft: {schedule}",
  "agentAutomations.schedule.hour": "Jede Stunde um :{minute}",
  "agentAutomations.schedule.day": "Jeden Tag um {at}",
  "agentAutomations.schedule.week": "Jeden {days} um {at}",
  "agentAutomations.schedule.once": "Einmalig am {when}",
  "agentAutomations.schedule.custom": "Cron {cron}",
  "agentAutomations.schedule.until": "bis {date}",
  "agentAutomations.problem.nameRequired": "Gib einen Namen ein.",
  "agentAutomations.problem.nameInvalid":
    "Verwende Kleinbuchstaben, Ziffern und einzelne Bindestriche, bis zu 64 Zeichen.",
  "agentAutomations.problem.nameTaken":
    "In diesem Workspace gibt es bereits eine Automatisierung mit diesem Namen. Wähle einen anderen Namen.",
  "agentAutomations.problem.taskRequired": "Beschreibe die Aufgabe.",
  "agentAutomations.problem.spendLimit":
    "Gib einen Betrag über 0 und bis zu 100000 ein oder lass das Feld leer.",
  "agentAutomations.problem.spendLimitRequired":
    "Gib einen Betrag über 0 und bis zu 100000 ein. Läufe mit dem Plattformmodell brauchen ein Ausgabenlimit.",
  "agentAutomations.problem.skills":
    "Die Argumente eines Skills müssen eine einzelne Zeile mit höchstens 4 KB sein.",
  "agentAutomations.problem.githubCliMandatory":
    "GitHub CLI aus ist in diesem Workspace verbindlich, daher kann eine Automatisierung gh nicht einschalten. Wähle „Aus“ oder „Übernehmen“.",
  "agentAutomations.problem.githubCliAdminRequired":
    "Nur Workspace-Admins können GitHub CLI für eine Automatisierung festlegen oder ändern. Lass die bisherige Auswahl stehen.",
  "agentAutomations.problem.timezone": "Wähle eine gültige Zeitzone.",
  "agentAutomations.problem.minute": "Gib eine Minute von 0 bis 59 ein.",
  "agentAutomations.problem.at": "Gib eine Uhrzeit ein.",
  "agentAutomations.problem.weekdays": "Wähle mindestens einen Tag.",
  "agentAutomations.problem.runAtRequired": "Wähle ein Datum und eine Uhrzeit.",
  "agentAutomations.problem.runAtPast": "Wähle einen Zeitpunkt in der Zukunft.",
  "agentAutomations.problem.cron":
    "Gib fünf Felder ein: Minute Stunde Tag-des-Monats Monat Wochentag.",
  "agentAutomations.problem.endsOn": "Gib ein gültiges Datum ein.",
  "agentAutomations.problem.endsOnPast": "Wähle ein Datum in der Zukunft.",
  "agentAutomations.problem.cronInvalid":
    "Dieser Ausdruck ist ungültig. Mögliche Werte: Minute 0–59, Stunde 0–23, Tag des Monats 1–31, Monat 1–12 und Wochentag 0–6 (0 ist Sonntag).",
  "agentAutomations.problem.cronTooFrequent":
    "Bei diesem Ausdruck liegen Läufe weniger als 5 Minuten auseinander. Lass zwischen zwei Läufen mindestens 5 Minuten.",
  "agentAutomations.problem.endsOnTooEarly":
    "Bis zu diesem Datum gibt es keinen Lauf. Wähle ein späteres Datum oder lass das Feld leer.",
  "agentAutomations.startedBy": "Von Automatisierung gestartet",
};

export default deAgentAutomations;
