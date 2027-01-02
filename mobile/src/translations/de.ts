export const de = {
  freshness: {
    notLoaded: "Warte auf das erste Update",
    current: "Aktuell",
    stale: "Veraltet",
  },
  access: {
    offline:
      "Stelle die Verbindung wieder her, um den Zugriff zu prüfen, bevor du fortfährst.",
    checking: "Zugriff wird geprüft…",
    unavailable:
      "Dein Zugriff konnte nicht geprüft werden. Versuche es erneut.",
    changed: "Dein Zugriff in diesem Workspace hat sich geändert.",
    cannotOpen:
      "Dieses Element ist mit deinem aktuellen Zugriff nicht verfügbar.",
    restrictedTitle: "Eingeschränkt",
    unconfirmedTitle: "Zugriff nicht bestätigt",
    backToStatus: "Zurück zum Status",
  },
  navigation: {
    status: "Status",
    activity: "Aktivität",
    sessions: "Sitzungen",
    notifications: "Warnungen",
  },
  notifications: {
    inboxChecking: "Zugriff wird geprüft und Warnungen werden aktualisiert…",
    inboxError:
      "Warnungen konnten nicht aktualisiert werden. Prüfe deine Verbindung und versuche es erneut.",
    benefit:
      "Erhalte wichtige Service- und Deployment-Updates auf deinem Handy.",
    emptyTitle: "Noch keine Warnungen",
    title: "Warnungen",
    body: "Aktuelle Betriebswarnungen für diesen Workspace.",
    settings: "Push-Benachrichtigungen",
    permissionExplanation:
      "bex fragt die Benachrichtigungsberechtigung nur an, wenn du auf Aktivieren tippst. Du kannst die Berechtigung später in den Systemeinstellungen ändern.",
    enable: "Aktivieren",
    disable: "Deaktivieren",
    recent: "Aktuell (%{count})",
    markAllRead: "Alle als gelesen markieren",
    empty: "Service- und Deployment-Updates erscheinen hier.",
    unread: "ungelesen",
    states: {
      checking: "Berechtigung wird geprüft…",
      unconfigured: "Push ist für diesen Build nicht konfiguriert.",
      unavailable: "Push-Zustellung ist auf diesem bex-Server deaktiviert.",
      disabled: "Aus",
      denied: "Berechtigung verweigert",
      revoked: "Berechtigung wurde in den Systemeinstellungen widerrufen",
      enabling: "Wird aktiviert…",
      enabled: "An",
      offline:
        "Offline — die Registrierung wird nach dem Wiederverbinden repariert",
      error: "Die Registrierung konnte nicht abgeschlossen werden",
    },
  },
  status: {
    overview: "Ressourcenzustand",
    healthy: "Fehlerfrei",
    review: "Prüfen",
    unknown: "Unbekannt",
    title: "Status",
    body: "Prüfe deine Services und erkenne, was Aufmerksamkeit braucht.",
  },
  usageGlance: {
    title: "Nutzung seit Monatsbeginn",
    states: {
      complete: "Vollständige Daten",
      partial: "Teilweise Daten",
      unknown: "Abdeckung nicht bestätigt",
      unavailable: "Nicht verfügbar",
      "healthy-empty": "Vollständig · keine Nutzung",
    },
    meters: {
      instance_seconds: "Compute",
      cron_instance_seconds: "Cron-Job-Compute",
      plan_fee_microusd: "Monatliche Tarifgebühr",
      plan_fee_waived_microusd:
        "Erlassene Tarifgebühr (keine Services, keine Aktivität)",
      cron_minimum_microusd: "Cron-Job-Mindestbetrag",
      egress_bytes: "Bandbreite",
      build_seconds: "Build-Minuten",
      storage_gb_seconds: "Belegter Datastore-Speicher",
      storage_capacity_gb_seconds: "Datastore-Speicher",
      disk_gb_seconds: "Disk",
      custom_domain_seconds: "Benutzerdefinierte Domains über den Plan hinaus",
      object_storage_gb_seconds: "Objektspeicher",
      object_storage_ingress_bytes: "Eingehende Bandbreite des Objektspeichers",
      object_storage_egress_bytes: "Ausgehende Bandbreite des Objektspeichers",
      sandbox_compute_seconds: "Sandbox-Compute",
      sandbox_cpu_seconds: "Sandbox-CPU",
      sandbox_memory_gb_seconds: "Sandbox-Arbeitsspeicher",
      sandbox_snapshot_gb_seconds: "Sandbox-Snapshot-Speicher",
      agent_model_cost_microusd: "Modellnutzung",
      agent_model_input_tokens: "Input-Tokens",
      agent_model_output_tokens: "Output-Tokens",
      agent_model_cache_read_tokens: "Cache-Lese-Tokens",
      agent_model_cache_write_tokens: "Cache-Schreib-Tokens",
    },
    otherMeter: "Sonstige Nutzung",
    sources: {
      instance: "Compute",
      build: "Build-Minuten",
      storage: "Datastore-Speicher",
      disk: "Disk",
      sandbox: "Sandboxes",
      http: "HTTP-Antworten",
      websocket: "WebSocket-Antworten",
      direct: "Vom Dienst initiiert",
      postgres: "Postgres-Bandbreite",
      key_value: "Key-Value-Bandbreite",
      other: "Sonstige Quellen",
    },
    units: {
      hours: "%{value} Std.",
      minutes: "%{value} Min.",
      gbHours: "%{value} GB-Std.",
      cpuHours: "%{value} CPU-Std.",
      vcpuHours: "%{value} vCPU-Std.",
      bytes: "%{value} B",
      kilobytes: "%{value} KB",
      megabytes: "%{value} MB",
      gigabytes: "%{value} GB",
      terabytes: "%{value} TB",
    },
    empty: "Diesen Monat bisher keine Nutzung.",
    noEvidence: "Nutzungssummen sind noch nicht verfügbar.",
    through: "Gemessen bis %{time}",
    degraded: "Einige Nutzungsquellen sind verzögert: %{sources}",
    refreshUnavailable:
      "Aktualisieren ist nicht verfügbar. Die zuletzt empfangenen Summen werden angezeigt.",
    loading: "Nutzung seit Monatsbeginn wird geladen…",
  },
  activity: {
    explore: "Service-Aktivität erkunden",
    title: "Aktivität",
    body: "Wähle einen Service, um Deployments, Ereignisse, Metriken und schreibgeschützte Live-Logs einzusehen.",
    bodyWithoutLogs:
      "Wähle einen Service, um Deployments, Ereignisse und Metriken einzusehen.",
    bodyState: "Wähle einen Service, um seinen aktuellen Zustand zu sehen.",
    noServices: "Keine Services",
    noServicesBody:
      "Services werden auf dashboard.bex.co erstellt und erscheinen dann hier.",
    timelineTitle: "Deployments und Ereignisse",
    deploy: "Deployment",
    rollbackTo: "Rollback auf %{deploy}",
    empty: "Noch keine Deployments oder Ereignisse.",
    loadMore: "Frühere Aktivität laden",
  },
  resources: {
    search: "Ressourcen suchen",
    clearSearch: "Suche löschen",
    resetFilters: "Filter zurücksetzen",
    noMatches: "Keine passenden Ressourcen",
    service: "Service",
    unknownStatus: "unbekannt",
    updatedAt: "Aktualisiert %{time}",
    waitingForUpdate: "Warte auf das erste Update",
    filterLabel: "Ressourcen nach Typ filtern",
    filters: {
      all: "Alle",
      service: "Services",
      database: "Postgres",
      keyValue: "Key Value",
    },
    partialError:
      "Einige Ressourcendaten konnten nicht aktualisiert werden. Angezeigte Daten sind möglicherweise veraltet.",
    loadError:
      "Ressourcen konnten nicht geladen werden. Zieh nach unten, um es erneut zu versuchen.",
    loading: "Ressourcenzustand wird geladen…",
    emptyTitle: "Keine Ressourcen",
    emptyBody:
      "Services und Datenbanken werden auf dashboard.bex.co erstellt und erscheinen dann hier.",
    emptyFilter: "Keine Ressourcen passen zu diesem Filter.",
    ungrouped: "Workspace-Ressourcen",
    resourceAccessibility: "%{name}, %{type}, Status %{status}",
  },
  service: {
    title: "Service",
    overview: "Aktueller Zustand",
    replicas: "Instanzen",
    instancesSuspended: "0 (%{n} nach Fortsetzen)",
    instancesSleeping: "0 (%{n} im aktiven Zustand)",
    revision: "Revision",
    latestDeploy: "Neuestes Deployment",
    partialError:
      "Einige Service-Nachweise konnten nicht aktualisiert werden. Angezeigte Daten sind möglicherweise veraltet.",
    loadError: "Service-Nachweise konnten nicht geladen werden.",
    notFoundTitle: "Service nicht gefunden",
    notFoundBody:
      "Dieser Service existiert in diesem Workspace nicht oder du hast keinen Zugriff darauf.",
  },
  cron: {
    title: "Cron-Ausführungsverlauf",
    description: "Letzte Ausführungen und Zeiten vom Server.",
    replacesRun: " Jetzt ausführen ersetzt jede aktuell aktive Ausführung.",
    runNow: "Jetzt ausführen",
    endsRun: "Die laufende Ausführung %{run} wird abgebrochen.",
    cancelCurrent: "Aktuelle Ausführung abbrechen",
    suspended:
      "Jetzt ausführen ist nicht verfügbar, solange dieser Service pausiert ist. Eine bereits aktive Ausführung kann weiterhin abgebrochen werden.",
    refreshRequired:
      "Die vorherige Aktion wurde möglicherweise übernommen. Aktualisiere den Verlauf erfolgreich, bevor du eine weitere Aktion bestätigst.",
    refresh: "Ausführungsverlauf aktualisieren",
    refreshing: "Wird aktualisiert…",
    loadError: "Der Cron-Ausführungsverlauf konnte nicht geladen werden.",
    refreshError:
      "Aktualisieren nicht möglich. Zuvor geladene Ausführungen werden angezeigt.",
    empty: "Noch keine Cron-Ausführungen.",
    loadMore: "Frühere Ausführungen laden",
    started: "Gestartet: %{time}",
    finished: "Beendet: %{time}",
    duration: "Dauer: %{duration}",
    notStarted: "nicht gemeldet",
    status: {
      inProgress: "Läuft",
      succeeded: "Erfolgreich",
      failed: "Fehlgeschlagen",
      canceled: "Abgebrochen",
      unknown: "Unbekannt",
    },
    feedback: {
      ambiguous:
        "Die Antwort endete ohne bestätigtes Ergebnis. Aktualisiere den Ausführungsverlauf, bevor du prüfst und eine weitere Aktion bestätigst.",
      convergenceTimeout:
        "Der Server hat die Aktion angenommen, aber der Ausführungsverlauf war beim Ende des Pollings nicht konsistent. Aktualisiere den Verlauf, bevor du eine weitere Aktion ausführst.",
    },
  },
  // The server's own words; tokenLabel falls back to a readable token.
  vocabulary: {
    status: {
      running: "Läuft",
      available: "Verfügbar",
      live: "Live",
      succeeded: "Erfolgreich",
      successful: "Erfolgreich",
      failed: "Fehlgeschlagen",
      unavailable: "Nicht verfügbar",
      error: "Fehler",
      recovery_failed: "Wiederherstellung fehlgeschlagen",
      build_failed: "Build fehlgeschlagen",
      pre_deploy_failed: "Pre-Deploy fehlgeschlagen",
      update_failed: "Deployment fehlgeschlagen",
      unsuccessful: "Fehlgeschlagen",
      creating: "Wird erstellt",
      pending: "Ausstehend",
      building: "Build läuft",
      deploying: "Wird deployt",
      deleting: "Wird gelöscht",
      recovery_in_progress: "Wiederherstellung läuft",
      config_restart: "Wird neu gestartet",
      upgrading: "Wird aktualisiert",
      suspended: "Pausiert",
      created: "Erstellt",
      queued: "In Warteschlange",
      build_in_progress: "Build läuft",
      pre_deploy_in_progress: "Pre-Deploy läuft",
      update_in_progress: "Deployment läuft",
      canceled: "Abgebrochen",
      deactivated: "Deaktiviert",
      hibernated: "Im Ruhezustand",
    },
    serviceType: {
      web_service: "Webservice",
      private_service: "Privater Service",
      background_worker: "Hintergrund-Worker",
      cron_job: "Cron-Job",
      static_site: "Statische Website",
      build_source: "Build-Quelle",
    },
    prState: {
      open: "Offen",
      merged: "Gemergt",
      closed: "Geschlossen",
    },
  },
  metrics: {
    cores: "%{value} Kerne",
    title: "Metrik-Snapshot",
    window: "Letzte Stunde · Aktualisierung alle 30 Sekunden",
    cpu: "CPU",
    memory: "Arbeitsspeicher",
    network: "Ausgehendes Netzwerk",
    loading: "%{metric} wird geladen",
    unavailable: "Die Metrikquelle ist nicht konfiguriert.",
    error: "Diese Metrik konnte nicht geladen werden.",
    refreshError:
      "Aktualisieren nicht möglich. Zuletzt geladene Werte werden angezeigt.",
    partial:
      "Teilweise Messwerte — die neuesten gültigen Werte werden angezeigt.",
    degraded: "Möglicherweise zu niedrig erfasst: %{sources}",
    noData: "Keine Messwerte in diesem Zeitfenster.",
    lastSample: "Letzter Messwert: %{time}",
    current: "aktuell %{value}",
    samples: "Messwerte in der letzten Stunde: %{points}",
  },
  events: {
    unknown: "Ereignis: %{type}",
    noType: "unbekannter Typ",
    by: "von %{person}",
    byYou: "von dir",
    branchTransition: "Branch %{from} → %{to}",
    countTransition: "Instanzen %{from} → %{to}",
    reason: "Grund: %{reason}",
    reasons: {
      superseded: "Ein neueres Deployment hat dieses Deployment ersetzt.",
      image_pull_backoff:
        "Die Runtime konnte das konfigurierte Image nicht laden.",
      readiness_failed:
        "Eine laufende Instanz hat ihren Health Check nicht bestanden.",
      root_directory:
        "Keine geänderte Datei passte zum Stammverzeichnis des Services.",
      build_filter:
        "Die geänderten Dateien haben die Build-Filter des Services nicht bestanden.",
      skip_phrase:
        "Die Commit-Nachricht hat angefordert, dieses Deployment zu überspringen.",
      non_zero_exit: "Die Ausführung wurde mit Status %{exitCode} beendet.",
      oom_killed:
        "Der Ausführung ging der Arbeitsspeicher aus und sie wurde gestoppt.",
      early_exit:
        "Der Prozess der Instanz wurde beendet und neu gestartet. Ein Service soll dauerhaft laufen.",
      disk_restore_failed:
        "Die Wiederherstellung der Disk aus einem Snapshot ist fehlgeschlagen, daher ist der Service gestoppt.",
      health_check_restart:
        "Die Instanz hat ihren Health Check wiederholt nicht bestanden und wurde neu gestartet.",
      evicted:
        "Die Ausführung wurde von ihrem Node verdrängt, bevor sie fertig war.",
      timed_out:
        "Die Ausführung hat das 12-Stunden-Limit erreicht und wurde gestoppt.",
      retries_exhausted: "Bei jedem Wiederholungsversuch fehlgeschlagen.",
      instance: {
        non_zero_exit:
          "Der Prozess der Instanz wurde mit Status %{exitCode} beendet und neu gestartet.",
        oom_killed:
          "Der Instanz ging der Arbeitsspeicher aus (%{memory} Limit) und sie wurde neu gestartet.",
        readiness_failed_result:
          "Eine laufende Instanz hat ihren Health Check nicht bestanden: %{result}.",
        oom_killed_no_limit:
          "Der Instanz ging der Arbeitsspeicher aus und sie wurde neu gestartet.",
        evicted: "Die Instanz wurde verdrängt und ersetzt.",
        evicted_reason: "Die Instanz wurde verdrängt und ersetzt. %{result}",
        health_check_restart_result:
          "Die Instanz hat ihren Health Check wiederholt nicht bestanden und wurde neu gestartet. Letztes Ergebnis: %{result}.",
        health_check_restart_137:
          "Exit-Code 137 (SIGKILL): Die Instanz wurde beim Neustart wegen wiederholt fehlgeschlagener Health Checks nicht ordnungsgemäß beendet.",
        health_check_restart_exit:
          "Ihr Prozess wurde beim Neustart mit Status %{exitCode} beendet.",
      },
      build: {
        oom_killed: "Dem Build ging der Arbeitsspeicher aus (Limit %{memory}).",
        oom_killed_no_limit: "Dem Build ging der Arbeitsspeicher aus.",
      },
      job: {
        non_zero_exit: "Der Job wurde mit Status %{exitCode} beendet.",
        oom_killed:
          "Dem Job ging der Arbeitsspeicher aus (%{memory} Limit) und er wurde gestoppt.",
        oom_killed_no_limit:
          "Dem Job ging der Arbeitsspeicher aus und er wurde gestoppt.",
        evicted:
          "Der Job wurde von seinem Node verdrängt, bevor er fertig war.",
        evicted_reason:
          "Der Job wurde von seinem Node verdrängt, bevor er fertig war. %{result}",
        timed_out: "Der Job hat das 30-Tage-Limit erreicht und wurde gestoppt.",
      },
    },
    types: {
      deploy_started: "Deployment gestartet",
      deploy_ended: "Deployment beendet",
      zero_downtime_redeploy_started:
        "Unterbrechungsfreies Redeployment gestartet",
      zero_downtime_redeploy_ended: "Unterbrechungsfreies Redeployment beendet",
      build_started: "Build gestartet",
      build_ended: "Build beendet",
      pre_deploy_started: "Pre-Deploy gestartet",
      pre_deploy_ended: "Pre-Deploy beendet",
      initial_deploy_hook_started: "Initial-Deploy-Hook gestartet",
      initial_deploy_hook_ended: "Initial-Deploy-Hook beendet",
      image_pull_failed: "Image-Pull fehlgeschlagen",
      artifact_fetch_failed: "Artefaktabruf fehlgeschlagen",
      pipeline_minutes_exhausted: "Pipeline-Minuten aufgebraucht",
      cron_job_run_started: "Cron-Ausführung gestartet",
      cron_job_run_ended: "Cron-Ausführung abgeschlossen",
      job_started: "Job gestartet",
      job_run_ended: "Job beendet",
      job_canceled: "Job abgebrochen",
      suspender_removed: "Fortgesetzt",
      suspender_added: "Pausiert",
      server_failed: "Instanz fehlgeschlagen",
      server_hardware_failure: "Hardwareausfall",
      server_restarted: "Server neu gestartet",
      service_resumed: "Service fortgesetzt",
      service_suspended: "Service pausiert",
      service_hibernated: "Service ist eingeschlafen",
      service_woken: "Service ist aufgewacht",
      server_available: "Service erholt",
      service_disk_usage_high: "Disk-Auslastung hoch",
      service_disk_usage_recovered: "Disk-Auslastung normalisiert",
      autoscaling_started: "Autoscaling gestartet",
      autoscaling_ended: "Autoscaling beendet",
      autoscaling_config_changed: "Autoscaling-Konfiguration geändert",
      instance_count_changed: "Instanzanzahl geändert",
      branch_changed: "Branch geändert",
      branch_deleted: "Branch gelöscht",
      commit_ignored: "Commit ignoriert",
      plan_changed: "Instanztyp geändert",
      maintenance_mode_enabled: "Wartungsmodus-Konfiguration geändert",
      maintenance_mode_uri_updated: "Wartungsmodus-URI aktualisiert",
      edge_cache_enabled: "Edge-Cache aktiviert",
      edge_cache_disabled: "Edge-Cache deaktiviert",
      edge_cache_purged: "Edge-Cache geleert",
      env_vars_changed: "Umgebungsvariablen geändert",
      service_environment_changed: "Umgebungskonfiguration geändert",
      service_moved: "Service verschoben",
      env_group_linked: "Umgebungsgruppe verknüpft",
      env_group_unlinked: "Umgebungsgruppe getrennt",
      auto_deploy_enabled: "Auto-Deploy aktualisiert",
      auto_deploy_disabled: "Auto-Deploy aktualisiert",
      auto_deploy_changed: "Auto-Deploy aktualisiert",
      idle_timeout_changed: "Leerlauf-Timeout aktualisiert",
      root_directory_changed: "Build- und Deployment-Einstellungen geändert",
      dockerfile_path_changed: "Build- und Deployment-Einstellungen geändert",
      docker_context_changed: "Build- und Deployment-Einstellungen geändert",
      port_changed: "Port geändert",
      build_filter_changed: "Build- und Deployment-Einstellungen geändert",
      commands_changed: "Build- und Deployment-Einstellungen geändert",
      source_changed: "Build- und Deployment-Einstellungen geändert",
      artifact_source_changed: "Build-Quelle geändert",
      display_name_changed: "Anzeigename geändert",
      pre_deploy_command_changed:
        "Build- und Deployment-Einstellungen geändert",
      max_shutdown_delay_changed:
        "Build- und Deployment-Einstellungen geändert",
      publish_path_changed: "Static-Site-Einstellungen geändert",
      routes_changed: "Static-Site-Einstellungen geändert",
      headers_changed: "Static-Site-Einstellungen geändert",
      custom_domain_added: "Benutzerdefinierte Domain hinzugefügt",
      custom_domain_removed: "Benutzerdefinierte Domain entfernt",
      custom_domain_verified: "Benutzerdefinierte Domain verifiziert",
      disk_created: "Disk erstellt",
      disk_updated: "Disk aktualisiert",
      disk_deleted: "Disk gelöscht",
      disk_snapshot_restored: "Disk-Snapshot wiederhergestellt",
      deploy_hook_regenerated: "Build- und Deployment-Einstellungen geändert",
      notify_on_fail_changed: "Fehler-Benachrichtigungen aktualisiert",
      subdomain_policy_changed: "Plattform-Subdomain aktualisiert",
      ip_allow_list_changed: "Service-Einstellungen geändert",
    },
  },
  deploys: {
    reasons: {
      http_port_waiting:
        "Warten auf den Start des Containers, bevor sein HTTP-Port erkannt wird",
      http_port_detecting: "HTTP-Port des Containers wird erkannt",
      http_port_limit:
        "Der erkannte HTTP-Port überschreitet das Limit von 75 Ports des Services; setze PORT explizit",
      http_port_detected:
        "HTTP auf Port %{port} erkannt; wird darüber bereitgestellt",
      http_port_not_answering:
        "Port %{port} hat eine Verbindung angenommen, aber noch kein HTTP beantwortet; der Scan wird fortgesetzt, während der Container startet",
      http_port_none_yet:
        "Noch kein Port antwortet auf HTTP; der Scan wird fortgesetzt, während der Container startet",
      http_port_fallback:
        "Kein Port hat auf HTTP geantwortet; Fallback-Port %{port} wird verwendet. Setze PORT auf den HTTP-Listener, falls er an einen anderen Port bindet",
      http_port_localhost_only:
        "Auf 0.0.0.0 wurde kein offener Port erkannt, aber auf localhost sind Ports offen (%{ports}); binde den Server an Host 0.0.0.0. Der Scan wird fortgesetzt, während der Container startet",
      http_port_none_http:
        "Auf 0.0.0.0 sind Ports offen (%{ports}), aber noch keiner antwortet auf HTTP; der Scan wird fortgesetzt, während der Container startet. Wenn der Service keinen öffentlichen HTTP-Traffic empfangen muss, erstelle stattdessen einen Private Service",
      image_not_found:
        "Das Image %{image} wurde in seiner Registry nicht gefunden: Das Repository oder der Tag existiert nicht. Prüfe die Image-URL und den Tag oder deploye einen Digest, der existiert",
      image_credential_refused:
        "%{host} hat die Registry-Zugangsdaten dieses Services für das Image %{image} abgelehnt (HTTP %{status}). Prüfe Benutzernamen und Token der Zugangsdaten oder entferne die Zugangsdaten von diesem Service, um ein öffentliches Image anonym zu pullen",
      image_access_refused:
        "Die Registry hat den Zugriff auf das Image %{image} verweigert. Wenn das Image privat ist, füge diesem Service Registry-Zugangsdaten für %{host} hinzu",
      image_source_credential_refused:
        "%{host} hat die Registry-Zugangsdaten der Build Source dieses Services für das Image %{image} abgelehnt (HTTP %{status}). Prüfe Benutzernamen und Token der Zugangsdaten oder entferne die Zugangsdaten von der Build Source, um ein öffentliches Image anonym zu pullen",
      image_source_access_refused:
        "Die Registry hat den Zugriff auf das Image %{image} verweigert. Wenn das Image privat ist, füge der Build Source dieses Services Registry-Zugangsdaten für %{host} hinzu",
      image_read_refused:
        "Die Registry hat das Lesen des Images %{image} verweigert (HTTP %{status}). Prüfe die Image-URL und den Tag",
      image_registry_unreachable:
        "Die Registry %{host} hat %{minutes} Minuten lang nicht auf das Lesen des Images %{image} geantwortet. Warte und deploye erneut, oder prüfe die Statusseite des Registry-Anbieters",
      image_registry_unavailable:
        "Die Registry %{host} ist nicht verfügbar und konnte das Image %{image} nicht ausliefern. Warte und deploye erneut, oder prüfe die Statusseite des Registry-Anbieters",
      image_registry_rate_limited:
        "Die Registry %{host} hat das Pullen des Images %{image} wegen ihres Ratenlimits abgelehnt (HTTP 429). Warte, bis das Ratenlimit zurückgesetzt ist, verwende eine Registry-Zugangsberechtigung für ein Konto mit höherem Ratenlimit, oder spiegle das Image in eine andere Registry",
      image_pull_internal_retrying:
        "Das Image %{image} konnte wegen eines internen Systemfehlers nicht gepullt werden, nicht wegen deines Codes oder deiner Einstellungen. Der Pull wird wiederholt",
      image_pull_internal_failed:
        "Das Image %{image} konnte wegen eines internen Systemfehlers nicht gepullt werden, nicht wegen deines Codes oder deiner Einstellungen. Deploye erneut, um es noch einmal zu versuchen",
      image_too_large:
        "Das Image %{image} ist komprimiert %{size} GB groß und überschreitet das Limit von 10 GB für die komprimierte Größe eines Images. Verkleinere das Image, etwa mit einem Multi-Stage-Build oder einem kleineren Basis-Image, und deploye dann erneut",
      image_platform_unsupported:
        "Das Image %{image} ist nicht für %{platform} gebaut, die Plattform, auf der Services laufen. Baue es für diese Plattform, etwa mit docker build --platform %{platform}, pushe es und deploye dann erneut",
      image_unreadable:
        "Das Image %{image} konnte nicht gelesen werden: %{cause}. Prüfe das Image und seine Registry, pushe das Image erneut, falls es beschädigt ist, und deploye dann erneut",
      image_user_unknown:
        "Das Image %{image} konfiguriert den Benutzer %{user}, der in /etc/passwd oder /etc/group des Images nicht gefunden werden konnte. Setze USER auf eine numerische uid:gid oder auf einen im Image definierten Benutzer und deploye dann erneut",
      image_unavailable_serving:
        "%{cause}. Laufende Instanzen sind nicht betroffen, aber jede Aktion, die das Image erneut pullt, etwa ein Neustart oder eine Skalierung nach oben, schlägt fehl, bis das Image wieder erreichbar ist",
      build_timed_out:
        "Der Build wurde nicht innerhalb des Build-Zeitfensters beendet; prüfe die Build-Logs",
      build_out_of_memory:
        "Beim Bauen deines Codes ging der Arbeitsspeicher aus (über %{memory} belegt). Reduziere den Speicherbedarf deines Builds: Verlege Arbeit, die er nicht braucht, etwa die Typprüfung, aus dem Build heraus, oder begrenze den Heap eines Node.js-Builds mit NODE_OPTIONS=--max-old-space-size",
      pre_deploy_timed_out:
        "Der Pre-Deploy-Befehl wurde nicht innerhalb seines Zeitfensters beendet; prüfe die Pre-Deploy-Logs",
      health_timed_out:
        "Das Deployment wurde nicht innerhalb des Health-Gate-Zeitfensters gesund; prüfe die Service-Logs",
      startup_out_of_memory:
        "Der Arbeitsspeicher der Instanz ging beim Start aus (Limit %{memory} für ihren Compute-Plan; Exit-Code %{code}) — reduziere den Speicherverbrauch oder wähle einen größeren Compute-Plan",
      startup_crash_restarting:
        "Der Container wurde kurz nach dem Start beendet und startet wiederholt neu (letzter Exit-Code %{code}) — prüfe die Service-Logs auf die Ausgabe des Absturzes.%{hint}",
      startup_crash_stopped:
        "Der Container wurde kurz nach dem Start beendet und seine Instanz wurde gestoppt (letzter Exit-Code %{code}) — prüfe die Service-Logs auf die Ausgabe des Absturzes.%{hint}",
      startup_early_exit_restarting:
        "Der Container wurde kurz nach dem Start beendet und startet wiederholt neu (letzter Exit-Code 0): Der Prozess wurde „erfolgreich“, aber zu früh beendet. Ein Service läuft dauerhaft und darf sich erst beenden, wenn er SIGTERM erhält; nutze einen Cron Job für eine Aufgabe, die endet, sobald ihre Arbeit erledigt ist. Prüfe in den Service-Logs, warum er beendet wurde.%{hint}",
      startup_early_exit_stopped:
        "Der Container wurde kurz nach dem Start beendet und seine Instanz wurde gestoppt (letzter Exit-Code 0): Der Prozess wurde „erfolgreich“, aber zu früh beendet. Ein Service läuft dauerhaft und darf sich erst beenden, wenn er SIGTERM erhält; nutze einen Cron Job für eine Aufgabe, die endet, sobald ihre Arbeit erledigt ist. Prüfe in den Service-Logs, warum er beendet wurde.%{hint}",
      start_program_missing:
        "Der Container konnte nicht gestartet werden: Das Startprogramm „%{program}“ ist in diesem Image nicht vorhanden. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Prüfe den Docker-Befehl und den Entrypoint des Images.",
      start_program_not_executable:
        "Der Container konnte nicht gestartet werden: Das Startprogramm „%{program}“ ist in diesem Image nicht ausführbar. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Prüfe den Docker-Befehl und den Entrypoint des Images.",
      start_program_not_executed:
        "Der Container konnte nicht gestartet werden: Die Container-Runtime konnte das Startprogramm „%{program}“ nicht ausführen. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Prüfe den Docker-Befehl und den Entrypoint des Images.",
      start_shell_missing:
        "Der Container konnte nicht gestartet werden: Das Startprogramm „%{program}“ ist in diesem Image nicht vorhanden. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Ein Docker-Befehl läuft über %{program} -c: Entferne den Docker-Befehl, um das Standardprogramm des Images zu verwenden, oder nutze ein Image, das %{program} enthält.",
      start_shell_not_executable:
        "Der Container konnte nicht gestartet werden: Das Startprogramm „%{program}“ ist in diesem Image nicht ausführbar. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Ein Docker-Befehl läuft über %{program} -c: Entferne den Docker-Befehl, um das Standardprogramm des Images zu verwenden, oder nutze ein Image, das %{program} enthält.",
      start_shell_not_executed:
        "Der Container konnte nicht gestartet werden: Die Container-Runtime konnte das Startprogramm „%{program}“ nicht ausführen. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Ein Docker-Befehl läuft über %{program} -c: Entferne den Docker-Befehl, um das Standardprogramm des Images zu verwenden, oder nutze ein Image, das %{program} enthält.",
      start_environment_too_large:
        "Der Container konnte nicht gestartet werden: Die Umgebung ist zu groß, um „%{program}“ zu starten: Eine einzelne Variable darf höchstens 128 KiB groß sein, die gesamte Umgebung etwa 2 MiB. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Verschiebe große Werte in Secret-Dateien oder trenne eine Umgebungsgruppe vom Service.",
      start_could_not_launch:
        "Der Container konnte nicht gestartet werden: Die Container-Runtime konnte das Startprogramm nicht starten. Das Programm wurde nie ausgeführt, daher gibt es in den Logs keine Ausgabe der Anwendung. Prüfe den Docker-Befehl und den Entrypoint des Images.",
      probe_http_waiting:
        "Der Container läuft, aber sein %{kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: GET %{path} auf Port %{port}. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.%{hint}",
      probe_http_waiting_restarted:
        "Der Container läuft, aber sein %{kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: GET %{path} auf Port %{port}. Der Liveness-Check hat den Container bereits %{restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.%{hint}",
      probe_http_failed:
        "Der Container läuft, aber sein %{kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: GET %{path} auf Port %{port}. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.%{hint}",
      probe_http_failed_restarted:
        "Der Container läuft, aber sein %{kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: GET %{path} auf Port %{port}. Der Liveness-Check hat den Container bereits %{restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.%{hint}",
      probe_tcp_waiting:
        "Der Container läuft, aber sein %{kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: ein TCP-Connect auf Port %{port}. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf diesem Port lauscht.%{hint}",
      probe_tcp_waiting_restarted:
        "Der Container läuft, aber sein %{kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: ein TCP-Connect auf Port %{port}. Der Liveness-Check hat den Container bereits %{restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf diesem Port lauscht.%{hint}",
      probe_tcp_failed:
        "Der Container läuft, aber sein %{kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: ein TCP-Connect auf Port %{port}. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf diesem Port lauscht.%{hint}",
      probe_tcp_failed_restarted:
        "Der Container läuft, aber sein %{kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: ein TCP-Connect auf Port %{port}. Der Liveness-Check hat den Container bereits %{restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf diesem Port lauscht.%{hint}",
      rollout_deadline_exceeded:
        "Der Rollout wurde nicht innerhalb der Fortschrittsfrist gesund",
      pre_deploy_window_exceeded:
        "Der Pre-Deploy-Befehl wurde nicht innerhalb seines %{minutes}-Minuten-Fensters beendet; prüfe die Pre-Deploy-Logs",
      pre_deploy_out_of_memory:
        "Dem Pre-Deploy-Befehl ist der Arbeitsspeicher ausgegangen (Exit-Code %{code}); prüfe die Pre-Deploy-Logs",
      pre_deploy_exited:
        "Der Pre-Deploy-Befehl wurde mit Code %{code} beendet; prüfe die Pre-Deploy-Logs",
      pre_deploy_failed:
        "Der Pre-Deploy-Befehl ist fehlgeschlagen; prüfe die Pre-Deploy-Logs",
      pre_deploy_could_not_launch:
        "Der Pre-Deploy-Befehl konnte nicht gestartet werden: Die Container-Runtime konnte sein Programm nicht starten; das Programm wurde nie ausgeführt, daher gibt es keine Pre-Deploy-Logs",
      pre_deploy_program_missing:
        "Der Pre-Deploy-Befehl konnte nicht gestartet werden: Das Programm „%{program}“ ist in diesem Image nicht vorhanden; das Programm wurde nie ausgeführt, daher gibt es keine Pre-Deploy-Logs",
      pre_deploy_program_not_executable:
        "Der Pre-Deploy-Befehl konnte nicht gestartet werden: Das Programm „%{program}“ ist in diesem Image nicht ausführbar; das Programm wurde nie ausgeführt, daher gibt es keine Pre-Deploy-Logs",
      pre_deploy_program_not_executed:
        "Der Pre-Deploy-Befehl konnte nicht gestartet werden: Die Container-Runtime konnte „%{program}“ nicht ausführen; das Programm wurde nie ausgeführt, daher gibt es keine Pre-Deploy-Logs",
      build_never_started: "Der Build wurde nie gestartet: %{cause}",
      build_abandoned:
        "Der Build wurde nicht innerhalb des Build-Zeitfensters beendet, und der App-Datensatz dieses Services konnte nicht gelesen werden, um den Grund zu erklären",
      deploy_abandoned:
        "Das Deployment wurde nicht innerhalb seines Zeitfensters beendet, und der App-Datensatz dieses Services konnte nicht gelesen werden, um den Grund zu erklären",
      platform_error:
        "bex konnte diesen Release wegen eines Plattformfehlers nicht anwenden, nicht wegen deines Codes oder deiner Einstellungen. Wende dich an den Support mit der Referenz %{ref}",
      probe_other_waiting:
        "Der Container läuft, aber sein %{kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: der konfigurierte Health-Check. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.%{hint}",
      probe_other_waiting_restarted:
        "Der Container läuft, aber sein %{kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: der konfigurierte Health-Check. Der Liveness-Check hat den Container bereits %{restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.%{hint}",
      probe_other_failed:
        "Der Container läuft, aber sein %{kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: der konfigurierte Health-Check. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.%{hint}",
      probe_other_failed_restarted:
        "Der Container läuft, aber sein %{kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: der konfigurierte Health-Check. Der Liveness-Check hat den Container bereits %{restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Prüfe, ob der Pfad auf dem eigenen Port des Services einen 2xx- oder 3xx-Status zurückgibt.%{hint}",
      probe_open_port_waiting:
        "Der Container läuft, aber sein %{kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: ein TCP-Connect auf einen beliebigen offenen Port der Instanz. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf mindestens einem Port lauscht.%{hint}",
      probe_open_port_waiting_restarted:
        "Der Container läuft, aber sein %{kind}-Health-Check war noch nicht erfolgreich, daher wartet der Rollout: ein TCP-Connect auf einen beliebigen offenen Port der Instanz. Der Liveness-Check hat den Container bereits %{restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf mindestens einem Port lauscht.%{hint}",
      probe_open_port_failed:
        "Der Container läuft, aber sein %{kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: ein TCP-Connect auf einen beliebigen offenen Port der Instanz. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf mindestens einem Port lauscht.%{hint}",
      probe_open_port_failed_restarted:
        "Der Container läuft, aber sein %{kind}-Health-Check war innerhalb des Rollout-Zeitfensters nie erfolgreich, daher ist das Deployment fehlgeschlagen: ein TCP-Connect auf einen beliebigen offenen Port der Instanz. Der Liveness-Check hat den Container bereits %{restarts}-mal neu gestartet, der Check schlägt also fehl und ist nicht nur langsam. Es ist kein Health-Check-Pfad gesetzt, daher ist der Check ein TCP-Connect, der nur fragt, ob der Prozess auf mindestens einem Port lauscht.%{hint}",
      hint_image_default_port:
        " Auf Port %{port} hat nichts eine TCP-Verbindung angenommen; das ist der Standard, weil das Image keine TCP-Ports deklariert. Der Server muss Host 0.0.0.0 auf dem Port in PORT (%{port}) binden.",
      hint_image_declared_ports:
        " Auf Port %{port} hat nichts eine TCP-Verbindung angenommen; das ist der primäre Port, der aus den deklarierten TCP-Ports des Images (%{ports}) gewählt wurde. Binde den Server an 0.0.0.0 auf einem dieser Ports oder setze die Umgebungsvariable PORT auf den Port, auf dem er lauscht.",
      hint_web_image_declared_ports:
        " Auf Port %{port} hat nichts eine TCP-Verbindung angenommen; das ist der primäre Port, der aus den deklarierten TCP-Ports des Images (%{ports}) gewählt wurde. Der Server muss Host 0.0.0.0 auf dem Port in PORT (%{env}) binden oder auf einem der deklarierten Ports des Images.",
      hint_env_port_only:
        " Auf Port %{port} hat nichts eine TCP-Verbindung angenommen; er wurde durch die Umgebungsvariable PORT des Services gesetzt, und das Image deklariert keinen anderen TCP-Port. Binde den Server an 0.0.0.0 auf Port %{port} oder setze die Umgebungsvariable PORT auf den Port, auf dem er lauscht.",
      hint_env_port_closed:
        " Auf Port %{port} hat nichts eine TCP-Verbindung angenommen; er wurde durch die Umgebungsvariable PORT des Services gesetzt. Binde den Server an 0.0.0.0 auf Port %{port}, oder ändere die Umgebungsvariable PORT auf den Port, auf dem er lauscht.",
      hint_last_result: " Letztes Ergebnis: %{result}.",
      hint_configured_port_only:
        " Auf Port %{port} hat nichts eine TCP-Verbindung angenommen; er wurde durch den konfigurierten Port des Services gesetzt, und das Image deklariert keinen anderen TCP-Port. Binde den Server an 0.0.0.0 auf Port %{port} oder setze die Umgebungsvariable PORT auf den Port, auf dem er lauscht.",
      hint_env_port_declared:
        " Auf Port %{port} hat nichts eine TCP-Verbindung angenommen; er wurde durch die Umgebungsvariable PORT des Services gesetzt, und das Image deklariert TCP-Ports (%{ports}). Ändere die Umgebungsvariable PORT auf den Port, auf dem er lauscht, oder entferne sie, um den Port des Images zu verwenden.",
      hint_configured_port_declared:
        " Auf Port %{port} hat nichts eine TCP-Verbindung angenommen; er wurde durch den konfigurierten Port des Services gesetzt, und das Image deklariert TCP-Ports (%{ports}). Setze die Umgebungsvariable PORT auf den Port, auf dem er lauscht.",
      hint_background_worker:
        " Wenn der Service auf keinem Port Traffic empfangen muss, erstelle stattdessen einen Background Worker.",
      hint_no_http_discovered:
        " Beim Erkennen während des Starts hat kein Port auf HTTP geantwortet.",
      hint_listening: " Der Prozess lauscht auf Port %{port}.",
      hint_listening_adopted:
        " Der Prozess lauscht auf Port %{port}, den der Service jetzt verwendet.",
      hint_listening_ports:
        " Der Prozess lauscht auf den Ports %{ports}, nicht auf Port %{port}; setze die Umgebungsvariable PORT auf den, der HTTP bedient.",
      hint_listening_primary:
        " Der Prozess lauscht auf Port %{port}, den der Service jetzt als primären Port verwendet.",
      hint_no_open_port:
        " Auf der Instanz wurde kein offener Port erkannt: Der Server muss Host 0.0.0.0 auf dem Port in PORT (%{port}) binden.",
      hint_no_open_port_before:
        " Auf der Instanz wurde kein offener Port erkannt: Der Server muss Host 0.0.0.0 auf dem Port in PORT (%{port}) binden; zuvor lauschte er auf Port %{previous}.",
      hint_no_open_service_port:
        " Auf der Instanz wurde kein offener Port erkannt: Der Server muss Host 0.0.0.0 auf dem Port des Services (%{port}) binden.",
      hint_no_open_port_localhost:
        " Auf 0.0.0.0 wurde kein offener Port erkannt, aber auf localhost sind Ports offen (%{ports}): Der Server muss Host 0.0.0.0 auf dem Port in PORT (%{port}) binden.",
      hint_no_open_http_port:
        " Auf 0.0.0.0 sind Ports offen (%{ports}), aber keiner antwortet auf HTTP: Der Server muss HTTP auf dem Port in PORT (%{port}) bereitstellen. Wenn der Service keinen öffentlichen HTTP-Traffic empfangen muss, erstelle stattdessen einen Private Service.",
      hint_reserved_port:
        " Der Prozess stellt HTTP auf Port %{reserved} bereit, der reserviert ist: Binde den Server stattdessen an 0.0.0.0 auf dem Port in PORT (%{port}). Reserviert sind die Ports 18012, 18013 und 19099.",
      hint_crash_port_bind:
        " Falls der Absturz an der Port-Bindung liegt: Der Prozess muss auf $PORT (%{port}) lauschen.",
      hint_early_exit_port:
        " Der Server muss auf $PORT (%{port}) lauschen, bis er SIGTERM erhält.",
      queued_build_limit:
        "%{noun} hat %{active}/%{limit} gleichzeitige Builds aktiv; Warten auf einen freien Platz",
      queued_cluster_full:
        "Die Build-Kapazität des Clusters ist ausgelastet; Warten auf einen freien Platz",
      queued_slot_taken:
        "Ein gleichzeitiger Dispatch hat den letzten Build-Platz belegt; Warten auf einen freien Platz",
      queued_database:
        "Warten, bis die verknüpfte Datenbank %{database} verfügbar ist, bevor der Build startet",
      queued_key_value:
        "Warten, bis der verknüpfte Key Value %{keyvalue} verfügbar ist, bevor der Build startet",
      queued_service:
        "Warten, bis der verknüpfte Dienst %{service} live ist, bevor der Build startet",
      queued_datastore:
        "Warten auf die Verbindungsdetails eines verknüpften Datastores, bevor der Build startet",
      waiting_database:
        "Warten, bis die verknüpfte Datenbank %{database} verfügbar ist",
      waiting_key_value:
        "Warten, bis der verknüpfte Key Value %{keyvalue} verfügbar ist",
      waiting_service: "Warten, bis der verknüpfte Dienst %{service} live ist",
      queued_build_credential:
        "Warten, bis die Registry die Build-Zugangsdaten dieser App akzeptiert",
      queued_pull_credential:
        "Warten, bis die Registry die Pull-Zugangsdaten dieser App akzeptiert",
      queued_capacity: "Warten auf Build-Kapazität: %{detail}",
      queued_capacity_pod:
        "Warten auf Build-Kapazität: Build-Job wurde abgesendet; Warten auf die Erstellung seines Build-Pods",
      queued_capacity_no_node:
        "Warten auf Build-Kapazität: Noch kein Build-Node hat dafür Platz",
      queued_capacity_short:
        "Warten auf Build-Kapazität: Noch kein Build-Node hat dafür Platz (nicht genug freie %{resources})",
    },
    reasonParams: {
      kind: { startup: "Startup", readiness: "Readiness" },
      noun: { workspace: "Workspace" },
    },
  },
  datastores: {
    overview: "Aktueller Zustand",
    postgres: "Postgres",
    keyValue: "Key Value",
    plan: "Tarif",
    id: "Ressourcen-ID",
    loadError:
      "Dieser Datastore konnte nicht aktualisiert werden. Der angezeigte Zustand ist möglicherweise veraltet; zieh nach unten, um es erneut zu versuchen.",
    notFoundTitle: "Datastore nicht gefunden",
    notFoundBody:
      "Dieser Datastore existiert in diesem Workspace nicht oder du hast keinen Zugriff darauf.",
  },
  dataCenter: {
    label: "Rechenzentrum",
    names: { fsn1: "Falkenstein, Deutschland" },
  },
  postgresInsights: {
    title: "Postgres-Einblicke",
    connection: "Erreichbarkeit der Datenbank",
    capacity: "Kapazität",
    logicalSize: "Logische Datenbankgröße",
    diskUsed: "Disk belegt",
    diskCapacity: "Disk-Kapazität",
    connections: "Verbindungen",
    tables: "Signale zu Tabellenscans",
    tableSummary: "%{size} · seq %{sequential} · idx %{index} · dead %{dead}",
    noTableData: "Es wurden keine Tabellenbeobachtungen zurückgegeben.",
    sourceUnavailable: "Diese Einblicksquelle ist nicht konfiguriert.",
    transportError: "Diese Einblicksanfrage konnte den Server nicht erreichen.",
    blocked: {
      suspended: "Setze die Datenbank fort, um ihre Einblicke zu sehen.",
      starting: "Einblicke erscheinen, sobald die Datenbank verfügbar ist.",
    },
    state: {
      loading: "Wird geprüft",
      empty: "Keine Beobachtungen",
      current: "Aktuell",
      stale: "Veraltet",
      degraded: "Teilweise",
      suspended: "Pausiert",
      starting: "Noch nicht bereit",
      "source-unavailable": "Quelle nicht verfügbar",
      "transport-error": "Verbindungsfehler",
    },
    connectionState: {
      loading: "Antwort der Datenbank wird geprüft…",
      empty: "Keine Datenbankbeobachtungen",
      current: "Datenbank hat geantwortet",
      stale: "Letzte Antwort ist veraltet",
      degraded: "Nur ein Teil der Prüfung wurde abgeschlossen",
      suspended: "Die Datenbank ist pausiert",
      starting: "Die Datenbank ist noch nicht bereit",
      "source-unavailable": "Datenbank-Einblicksquelle nicht verfügbar",
      "transport-error":
        "Die Datenbankprüfung konnte den Server nicht erreichen",
    },
  },
  keyValueInsights: {
    title: "Key-Value-Einblicke",
    refreshing: "Key-Value-Einblicke werden aktualisiert",
    window: "Letzte Stunde · Aktualisierung alle 30 Sekunden",
    suspended: "Setze die Key-Value-Instanz fort, um ihre Einblicke zu sehen.",
    connectionHealth: "Verfügbarkeit (kein Protokoll-Ping)",
    storage: "Speicher belegt / Kapazität",
    noDisk:
      "Kostenlose Key-Value-Instanzen speichern keine Daten dauerhaft auf der Festplatte",
    memory: "Arbeitsspeicher belegt",
    connections: "Verbundene Clients",
    health: {
      available: "Verfügbar",
      creating: "Wird erstellt",
      restarting: "Wird neu gestartet",
      unavailable: "Nicht verfügbar",
      suspended: "Pausiert",
      unknown: "Unbekannt",
    },
  },
  safeActions: {
    cardTitle: "Sichere Aktionen",
    title: "Aktion bestätigen",
    message:
      "Bestätige genau diese Aktion und dieses Ziel. Die App wiederholt eine Änderung nicht automatisch.",
    serverConfirmation:
      "Diese geschützte Ressource erfordert eine zweite Bestätigung. Server-Phrase: %{confirmation}",
    autoDeployOff:
      "Auto-Deploy wird für diesen Service deaktiviert, um versehentliche Deployments zu verhindern.",
    confirm: "Bestätigen",
    cancel: "Abbrechen",
    pending: "Wird gesendet…",
    accepted:
      "Der Server hat die Aktion angenommen. Warte auf den neuen Zustand…",
    noneAvailable: "Im aktuellen Zustand ist keine sichere Aktion verfügbar.",
    dismiss: "Schließen",
    refreshFirst: "Zuerst aktualisieren",
    actions: {
      triggerDeploy: "Neuestes deployen",
      cancelDeploy: "Aktives Deployment abbrechen",
      rollbackDeploy: "Deployment zurücksetzen",
      restartService: "Service neu starten",
      suspendService: "Service pausieren",
      resumeService: "Service fortsetzen",
      restartDatabase: "Postgres neu starten",
      suspendDatabase: "Postgres pausieren",
      resumeDatabase: "Postgres fortsetzen",
      suspendKeyValue: "Key Value pausieren",
      resumeKeyValue: "Key Value fortsetzen",
    },
    feedback: {
      success:
        "Der Server hat die Aktion angenommen. Der aktualisierte Zustand wird weiterhin vom Server abgerufen.",
      acceptedUnverified:
        "Der Server hat die Aktion angenommen, aber diese API kann nicht belegen, dass die Aktion abgeschlossen wurde. Prüfe weiter den aktuellen Zustand.",
      authorizationDenied:
        "Du bist nicht berechtigt, diese Aktion auszuführen. Es wurde kein Erfolg angenommen.",
      conflict:
        "Der Ressourcenzustand hat sich geändert, daher wurde die Aktion nicht gesendet. Aktualisiere und prüfe sie erneut.",
      timeoutUnknown:
        "Es kam keine Antwort, und die Aktion wurde möglicherweise ausgeführt. Aktualisiere den Serverzustand, bevor du eine weitere Bestätigung erstellst.",
      auditPending:
        "Die Aktion wurde übernommen, aber ihr Audit-Ergebnis steht noch aus.",
      auditUnavailable:
        "Das Ergebnis der Aktion ist unvollständig, weil der Audit-Zustand nicht verfügbar ist.",
      failed:
        "Die Aktion ist fehlgeschlagen. Der aktuelle Serverzustand wurde lokal nicht verändert.",
      canceled: "Die ausstehende Aktion wurde lokal abgebrochen.",
    },
  },
  resourceActions: {
    blocked: {
      protectedConfirmation:
        "Diese geschützte Ressource braucht eine zusätzliche Bestätigung, bevor diese Aktion ausgeführt werden kann.",
      suspended:
        "Nicht verfügbar, solange die Ressource pausiert ist. Setze sie zuerst fort.",
      alreadySuspended:
        "Diese Ressource ist bereits pausiert, es gibt also nichts zu pausieren.",
      noActiveDeploy: "Derzeit gibt es kein aktives Deployment zum Abbrechen.",
      noActiveRun: "Derzeit gibt es keine aktive Ausführung zum Abbrechen.",
      noEligibleRollbackTarget:
        "Kein früheres Deployment kommt als Rollback-Ziel infrage.",
      billingBlocked:
        "Die Abrechnung braucht Aufmerksamkeit, bevor diese Aktion ausgeführt werden kann. Löse das im Dashboard.",
      notSuspended:
        "Diese Ressource ist nicht pausiert, es gibt also nichts fortzusetzen.",
      expired:
        "Der kostenlose Plan ist abgelaufen, daher bleibt diese Ressource pausiert. Wechsle zu einem kostenpflichtigen Plan, um sie fortzusetzen.",
      recoveryFailed:
        "Die Wiederherstellung dieser Datenbank ist fehlgeschlagen, daher bleibt sie in diesem Zustand, bis sie gelöscht wird. Lösche sie und starte eine neue Wiederherstellung.",
      freeHoursExhausted:
        "Dieser Workspace hat seine monatlichen kostenlosen Instanzstunden aufgebraucht, daher bleibt dieser Service pausiert. Kostenlose Services werden nächsten Monat fortgesetzt, oder wechsle zu einem kostenpflichtigen Plan, um ihn jetzt auszuführen.",
      bandwidthExhausted:
        "Dieser Workspace hat seine monatlich enthaltene Bandbreite aufgebraucht, daher bleibt dieser Service pausiert. Services werden nächsten Monat fortgesetzt, oder hinterlege eine Zahlungsmethode, um sie jetzt auszuführen.",
      highEgress:
        "Dieser kostenlose Webservice hat ungewöhnlich viel Traffic ins öffentliche Internet gesendet und bleibt daher pausiert. Upgrade seinen Compute-Plan, um ihn auszuführen.",
      paidPlanRequired:
        "Shell-Zugriff erfordert einen kostenpflichtigen Compute-Plan. Kostenlose Services haben kein SSH und keine Shell.",
      scalePlanRequired:
        "Inbound-IP-Regeln für Webservices und statische Sites erfordern den Scale-Plan oder höher.",
      noRunningInstance:
        "Dieser Service hat noch kein Live-Deployment. Deploye ihn zuerst oder warte, bis ein laufendes Deployment live ist.",
      noSuccessfulBuild:
        "Noch kein erfolgreicher Build erkannt. Warte, bis das erste Deployment live ist.",
      buildSourceNotBuilt:
        "Die Build-Quelle dieses Services wurde noch nicht gebaut. Starte dort zuerst einen Build.",
      diskAttached:
        "Dieser Service hat bereits eine Disk. Ein Service kann nur eine haben.",
      multipleInstances:
        "Services mit einer persistenten Disk können nur eine einzelne Instanz ausführen. Skaliere auf 1 Instanz herunter, bevor du eine Disk hinzufügst.",
      autoscalingEnabled:
        "Services mit einer persistenten Disk können kein Autoscaling verwenden. Deaktiviere Autoscaling, bevor du eine Disk hinzufügst.",
      diskRestoreInProgress:
        "Auf diese Disk wird bereits ein Snapshot wiederhergestellt. Warte, bis diese Wiederherstellung abgeschlossen ist.",
      unavailable:
        "Der Server konnte diese Aktion gerade nicht bestätigen. Versuche es erneut.",
      generic:
        "Der Server erlaubt diese Aktion gerade nicht. Versuche es erneut.",
    },
  },
  sessions: {
    title: "Agent-Sitzungen",
    body: "Weise Coding-Agent-Aufgaben zu und beaufsichtige sie von deinem Handy aus.",
    gated: "Erfordert ADR047 Phase 1",
  },
  agentSessions: {
    heading: "Deine Agents auf einen Blick",
    description:
      "Verfolge den Fortschritt, prüfe Ergebnisse oder starte eine neue Aufgabe.",
    newShort: "Neu",
    loading: "Sitzungen werden geladen…",
    refreshError:
      "Aktualisieren nicht möglich. Zuvor geladene Sitzungen werden angezeigt.",
    unavailable: "Sitzungen konnten nicht geladen werden. Versuche es erneut.",
    loadMore: "Mehr laden",
    emptyTitle: "Noch keine Agent-Sitzungen",
    emptyBody:
      "Weise einem Repository von deinem Handy aus eine Coding-Agent-Aufgabe zu.",
    phase: {
      creating: "Wird gestartet",
      running: "Läuft",
      resuming: "Wird fortgesetzt",
      redispatching: "Wird neu zugewiesen",
      completed: "Abgeschlossen",
      failed: "Fehlgeschlagen",
      canceling: "Wird abgebrochen",
      canceled: "Abgebrochen",
      unknown: "Unbekannt",
    },
    composer: {
      new: "Neue Sitzung",
      title: "Neue Agent-Sitzung",
      close: "Schließen",
      repo: "Repository",
      agent: "Agent",
      agentAuto: "Automatisch",
      model: "Modell",
      modelDefault: "%{model} (Standard)",
      sandbox: "Sandbox",
      sandboxOption: "%{name} · %{cpu} CPU-Kerne, %{memory} GB RAM",
      sandboxDefault: "%{template} (Standard)",
      pickerDone: "Fertig",
      pickerCancel: "Abbrechen",
      searchRepo: "Repositories suchen",
      searchEmpty: "Keine passenden Repositories",
      prompt: "Aufgabe",
      promptPlaceholder: "Frag, was du willst",
      submit: "Aufgabe zuweisen",
      submitted: "Sitzung zugewiesen.",
      openSession: "Sitzung öffnen",
      reposError: "Repositories konnten nicht geladen werden.",
      noRepos:
        "Noch keine Repositories. Gib der bex GitHub App am Desktop Zugriff auf ein Repository.",
      refreshError:
        "Aktualisieren nicht möglich. Zuvor geladene Auswahl wird angezeigt.",
      setupError:
        "Die Einrichtung konnte nicht geladen werden. Prüfe deine Verbindung und versuche es erneut.",
      setupTitle: "Einrichtung am Desktop abschließen",
      needGithub: "Verbinde GitHub am Desktop, um Pull Requests zu öffnen.",
      needModelKey:
        "Ein Workspace-Admin muss im Web-Dashboard unter Workspace-Einstellungen → Agents einen Modellanbieter-Schlüssel hinzufügen, damit Sitzungen laufen können.",
      notEnabledTitle: "Agent-Sitzungen sind nicht konfiguriert",
      notEnabled:
        "Diese Plattform hat Cloud-Agent-Sitzungen nicht aktiviert. Bitte deinen Betreiber, das Agent-Session-Gateway zu konfigurieren.",
      connectGithub: "GitHub verbinden",
    },
    detail: {
      title: "Sitzung",
      overview: "Übersicht",
      phase: "Phase",
      updated: "Aktualisiert %{time}",
      unavailable: "Diese Sitzung ist nicht verfügbar.",
      notFoundTitle: "Sitzung nicht gefunden",
      notFoundBody:
        "Diese Sitzung existiert in diesem Workspace nicht oder du hast keinen Zugriff darauf.",
      failure: "Fehler",
      failureReasons: {
        AGENT_SESSION_STARTER_LOST_ACCESS:
          "Beendet, weil die Person, die diesen Durchgang gestartet hat, in diesem Workspace keine Agent-Durchgänge mehr starten darf. Ein Entwickler oder Admin kann eine Nachricht senden, um fortzufahren.",
      },
      deliveryNote: "Änderungen nicht vollständig übermittelt",
      pullRequest: "Pull Request",
      draftPr: "Draft-Pull-Request",
      openPr: "In GitHub öffnen",
      cancel: "Sitzung abbrechen",
      refreshError:
        "Aktualisieren nicht möglich. Zuvor geladene Sitzungsdetails werden angezeigt.",
      stale:
        "Die Sitzungsdetails sind möglicherweise veraltet. Zieh nach unten, um zu aktualisieren.",
    },
  },
  auth: {
    loadingTitle: "bex wird geöffnet",
    loadingBody: "Deine sichere Sitzung wird wiederhergestellt.",
    signInTitle: "Bei bex anmelden",
    signInBody:
      "Fahre in deinem System-Browser fort. Die App sieht nie dein Passwort oder deine MFA-Antwort.",
    signInAction: "Sicher fortfahren",
    signInError: "Die Anmeldung wurde nicht abgeschlossen. Versuche es erneut.",
    signInOffline:
      "Die Anmeldung wurde nicht abgeschlossen. Prüfe deine Verbindung und versuche es erneut.",
    signInUnsaved:
      "Dieses Gerät konnte deine Anmeldung nicht speichern, deshalb wurde sie beendet. Versuche es erneut. Wenn du das wieder siehst, starte das Gerät neu.",
    signInExpired:
      "Diese Anmeldung hat zu lange gedauert und wurde beendet. Wenn du dich gerade registriert hast, besteht dein Konto bereits. Melde dich jetzt damit an.",
    callbackTitle: "Anmeldung wird abgeschlossen",
    callbackBody: "Deine Sitzung wird gesichert und bex wird geöffnet.",
    expiredTitle: "Sitzung braucht eine Verbindung",
    expiredBody:
      "Dein Zugriffstoken ist abgelaufen, während bex offline war. Stelle die Verbindung wieder her, um es sicher zu erneuern.",
    unansweredTitle: "Sitzung konnte nicht erneuert werden",
    unansweredBody:
      "Der Server hat deine Sitzung nicht bestätigt. bex versucht es von selbst weiter und öffnet sich wieder, sobald es klappt.",
    retry: "Erneut versuchen",
    signOutUnconfirmed:
      "Dieses Gerät ist abgemeldet, aber bex konnte den Server nicht informieren. Sobald du wieder verbunden bist, versucht bex es erneut. Wenn du die App vorher schließt, widerrufe bex mobile auf dashboard.bex.co unter Einstellungen → Verbundene Agents.",
    signOut: "Abmelden",
  },
  invite: {
    title: "Workspace-Einladung",
    organizationTitle: "Organisationseinladung",
    received: {
      title: "Einladungen für dich",
      from: "%{inviter} hat dich zu %{name} eingeladen",
      to: "Du wurdest eingeladen, %{name} beizutreten",
      open: "Zum Workspace",
    },
    loading: "Diese Einladung wird auf deinem Gerät gesichert.",
    signInBody:
      "Melde dich in deinem System-Browser mit der E-Mail-Adresse an, an die diese Einladung gesendet wurde, und kehre dann hierher zurück, um sie zu prüfen.",
    signIn: "Zum Prüfen anmelden",
    notNow: "Nicht jetzt",
    signInError:
      "Die Anmeldung wurde nicht abgeschlossen. Die Einladung bleibt auf diesem Gerät gesichert, sodass du es erneut versuchen kannst.",
    reading: "Diese Einladung wird geladen.",
    readyBody:
      "Mit dem Annehmen erhält dein aktuelles bex-Konto den Zugriff, den dieser Einmal-Link beschreibt. Nur die E-Mail-Adresse, an die die Einladung ging, kann sie annehmen.",
    accept: "Einladung annehmen",
    accepting:
      "Diese Einladung wird einmalig angenommen. Lass die App geöffnet.",
    retryTitle: "Einladung nicht bestätigt",
    retry: "Erneut annehmen",
    retryable: {
      transport:
        "Die Antwort endete, bevor bex das Ergebnis bestätigen konnte. Die Einladung bleibt gesichert; versuche es ausdrücklich erneut, wenn du verbunden bist.",
      unavailable:
        "bex ist vorübergehend nicht verfügbar. Die Einladung bleibt gesichert; versuche es ausdrücklich erneut, wenn du verbunden bist.",
    },
    acceptedTitle: "Einladung angenommen",
    acceptedBody: "Du bist %{name} beigetreten.",
    alreadyMember: "Du bist bereits Mitglied von %{name}.",
    refreshFailed:
      "Die Einladung wurde angenommen, aber die Workspace-Liste konnte nicht aktualisiert werden. Beim erneuten Öffnen von Status wird es noch einmal versucht.",
    openWorkspace: "Status öffnen",
    failedTitle: "Einladung nicht verfügbar",
    showWaiting: "Wartende Einladung anzeigen",
    empty:
      "Hier gibt es keine ausstehende Einladung. Öffne den Link in deiner Einladungs-E-Mail.",
    failures: {
      invalid: "Dieser Einladungslink ist ungültig oder existiert nicht mehr.",
      expired:
        "Diese Einladung ist abgelaufen. Bitte einen Workspace-Admin, sie erneut zu senden.",
      "already-accepted": "Diese Einmal-Einladung wurde bereits angenommen.",
      "plan-limit":
        "Der aktuelle Tarif oder das Platzlimit des Workspace lässt diese Einladung nicht zu. Bitte einen Admin, das zu lösen und die Einladung erneut zu senden.",
      "email-mismatch":
        "Diese Einladung wurde an eine andere E-Mail-Adresse gesendet. Bitte wechsle das Konto, um die Einladung anzunehmen.",
      "email-unverified":
        "Bestätige die E-Mail-Adresse deines Kontos auf dashboard.bex.co und öffne die Einladung dann erneut.",
      "guest-limit":
        "Ein Gast kann nur einem Workspace dieser Organisation angehören. Bitte einen Organisationsadmin, deinen Zugriff zu ändern.",
      authorization:
        "Dein aktuelles Konto ist nicht berechtigt, diese Einladung anzunehmen.",
      "subject-changed":
        "Das angemeldete Konto hat sich geändert, daher wurde die gespeicherte Einladung gelöscht. Öffne den ursprünglichen Link erneut mit dem vorgesehenen Konto.",
      failed:
        "bex hat diese Einladung abgelehnt. Es wurde keine Mitgliedschaft angenommen.",
      storage:
        "Dieses Gerät konnte die Einladung nicht sichern oder löschen. Die App versucht keine Annahme.",
    },
  },
  workspace: {
    current: "Workspace",
    choose: "Workspace auswählen",
    lost: "Dieses Konto hat keinen Zugriff mehr auf %{name}.",
    switchLabel: "Workspace wechseln. Aktueller Workspace: %{name}",
    confirm: "Wechseln",
    cancel: "Abbrechen",
    offline:
      "Offline. Der aktuelle Workspace wird ohne zwischengespeicherte Tenant-Daten angezeigt.",
    loadingBody: "Deine bex-Workspace-Mitgliedschaft wird geprüft.",
    switchingTitle: "Workspace wird gewechselt",
    switchingBody:
      "Der vorherige Workspace wird geleert, bevor der nächste geöffnet wird.",
    emptyTitle: "Noch kein Workspace",
    emptyBody:
      "Tritt auf bex.co einem Workspace bei oder erstelle einen und versuche es dann erneut.",
    errorTitle: "Workspace nicht verfügbar",
    errorBody: "bex konnte deinen Workspace nicht laden. Versuche es erneut.",
    offlineTitle: "Workspace braucht eine Verbindung",
    offlineBody:
      "Stelle die Verbindung wieder her, um Workspace-Daten sicher zu laden.",
  },
  drawer: {
    openMenu: "Menü öffnen",
    openMenuHint: "Zeigt deine Workspaces und dein Konto",
    menuLabel: "Menü für Workspace und Konto",
    opened: "Menü geöffnet",
    closeBackdrop: "Menü schließen",
    workspaces: "Workspaces",
    workspaceRow: "%{name}, %{status}",
    noStatus: "keine Rolle oder kein Tarif",
    roles: {
      admin: "Admin",
      developer: "Entwickler",
      contributor: "Contributor",
      viewer: "Betrachter",
      billing: "Abrechnung",
    },
    plans: {
      hobby: "Hobby",
      pro: "Pro",
      scale: "Scale",
      enterprise: "Enterprise",
      free: "Free",
    },
    signedIn: "Angemeldet",
    identityLoading: "Dein Konto wird geladen…",
    identityOffline: "Offline — Kontodetails nicht verfügbar",
    identityUnavailable: "Kontodetails nicht verfügbar",
    identityRetry: "Erneut versuchen",
    identityAccessibility: "Angemeldet als %{primary} %{secondary}",
    logout: "Abmelden",
    logoutConfirmTitle: "Abmelden?",
    logoutConfirmMessage:
      "Du musst dich erneut anmelden, um deine Workspaces zu beaufsichtigen.",
  },
  settings: {
    title: "Einstellungen",
    open: "Einstellungen öffnen",
    close: "Einstellungen schließen",
    colorScheme: "Farbschema",
    themeSystem: "System",
    themeLight: "Hell",
    themeDark: "Dunkel",
    language: "Sprache",
    version: "Version %{version}",
  },
  deepLink: {
    invalidTitle: "Ungültiger bex-Link",
    invalidBody: "Dieser Link enthält keine gültige bex-Ressourcenkennung.",
    serviceTitle: "Service",
    serviceBody:
      "Details zur Service-Überwachung folgen im nächsten Meilenstein.",
    sessionTitle: "Agent-Sitzung",
    sessionBody:
      "Details zur Sitzungsüberwachung folgen mit den Agent-Operationen.",
  },
  logs: {
    title: "Live-Logs",
    description:
      "Hole aktuelle Logs nach (%{types}) und verfolge dann die Live-Ausgabe, ohne eine Shell zu öffnen.",
    open: "Logs ansehen",
    back: "Zurück zu den Service-Nachweisen",
    searchLabel: "Logs durchsuchen",
    searchPlaceholder: "Meldungen durchsuchen oder %{example}",
    pause: "Pausieren",
    follow: "Folgen",
    storeUnavailable:
      "Diese Log-Filter erfordern den dauerhaften Log-Speicher.",
    unavailable:
      "Logs sind nicht verfügbar. Prüfe deine Verbindung und versuche es erneut.",
    empty: "Keine Log-Zeilen in diesem Zeitraum.",
    emptySearch: "Keine Log-Zeilen in diesem Zeitraum passen zu dieser Suche.",
    searchHelp:
      "Wörter durchsuchen nur die Meldung einer Zeile. Filter für den Rest: %{fields}. Beispiel: %{example}",
    searchRequests:
      "Um Requests nach Pfad oder Status zu durchsuchen, wähle „%{type}“.",
    invalidSearch:
      "Diese Suche ist ungültig. Prüfe den Text nach jedem Doppelpunkt und zwischen Schrägstrichen.",
    updating: "Ergebnisse werden aktualisiert…",
    skipped:
      "Während der Pause kamen zu viele Zeilen an. Nur die neuesten werden angezeigt.",
    type: {
      all: "Alle",
      app: "App",
      build: "Build",
      predeploy: "Pre-Deploy",
      request: "Request",
    },
    phase: {
      idle: "Log-Tail gestoppt",
      catching_up: "Aktuelle Logs werden geladen…",
      connecting: "Verbindung zu Live-Logs wird hergestellt…",
      live: "Live",
      reconnecting: "Verbindung zu Live-Logs wird wiederhergestellt…",
      polling: "Wird alle paar Sekunden aktualisiert",
      error: "Log-Tail nicht verfügbar",
    },
  },
  common: {
    back: "Zurück",
    cancel: "Abbrechen",
    notFoundTitle: "Dieser Bildschirm existiert nicht",
    crashTitle: "Dieser Bildschirm funktioniert nicht mehr",
    crashBody:
      "Der Fehler liegt in der App, nicht in deinen Services. Versuche es erneut.",
    backToStatus: "Zurück zum Status",
    seeAll: "Alle anzeigen",
    olderNotLoaded: "Ältere Einträge konnten nicht geladen werden.",
    notEnoughChartData: "Nicht genügend Daten",
  },
};
