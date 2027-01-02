export const en = {
  freshness: {
    notLoaded: "Waiting for the first update",
    current: "Current",
    stale: "Stale",
  },
  access: {
    offline: "Reconnect to check access before continuing.",
    checking: "Checking access…",
    unavailable: "We couldn't check your access. Try again.",
    changed: "Your access in this workspace has changed.",
    cannotOpen: "This item isn't available with your current access.",
    restrictedTitle: "Restricted",
    unconfirmedTitle: "Access not confirmed",
    backToStatus: "Back to Status",
  },
  navigation: {
    status: "Status",
    activity: "Activity",
    sessions: "Sessions",
    notifications: "Alerts",
  },
  notifications: {
    inboxChecking: "Checking access and refreshing alerts…",
    inboxError: "Couldn’t refresh alerts. Check your connection and try again.",
    benefit: "Get important service and deployment updates on your phone.",
    emptyTitle: "No alerts yet",

    title: "Alerts",
    body: "Recent operational alerts for this workspace.",
    settings: "Push notifications",
    permissionExplanation:
      "bex asks for notification permission only when you tap Enable. You can change permission later in system settings.",
    enable: "Enable",
    disable: "Disable",
    recent: "Recent (%{count})",
    markAllRead: "Mark all read",
    empty: "Service and deployment updates appear here.",
    unread: "unread",
    states: {
      checking: "Checking permission…",
      unconfigured: "Push is not configured for this build.",
      unavailable: "Push delivery is disabled on this bex server.",
      disabled: "Off",
      denied: "Permission denied",
      revoked: "Permission was revoked in system settings",
      enabling: "Enabling…",
      enabled: "On",
      offline: "Offline — registration will repair after reconnecting",
      error: "Registration could not be completed",
    },
  },
  status: {
    overview: "Resource health",
    healthy: "Healthy",
    review: "Review",
    unknown: "Unknown",

    title: "Status",
    body: "Check your services and spot what needs attention.",
  },
  usageGlance: {
    title: "Month-to-date usage",
    states: {
      complete: "Complete data",
      partial: "Partial data",
      unknown: "Coverage unconfirmed",
      unavailable: "Unavailable",
      "healthy-empty": "Complete · no usage",
    },
    meters: {
      instance_seconds: "Compute",
      cron_instance_seconds: "Cron job compute",
      plan_fee_microusd: "Workspace plan fee",
      plan_fee_waived_microusd: "Plan fee waived (no services or activity)",
      cron_minimum_microusd: "Cron job minimum",
      egress_bytes: "Bandwidth",
      build_seconds: "Build minutes",
      storage_gb_seconds: "Datastore storage used",
      storage_capacity_gb_seconds: "Datastore storage",
      disk_gb_seconds: "Disk",
      custom_domain_seconds: "Custom domains beyond the plan",
      object_storage_gb_seconds: "Object storage",
      object_storage_ingress_bytes: "Object storage inbound bandwidth",
      object_storage_egress_bytes: "Object storage outbound bandwidth",
      sandbox_compute_seconds: "Sandbox compute",
      sandbox_cpu_seconds: "Sandbox CPU",
      sandbox_memory_gb_seconds: "Sandbox memory",
      sandbox_snapshot_gb_seconds: "Sandbox snapshot storage",
      agent_model_cost_microusd: "Model usage",
      agent_model_input_tokens: "Input tokens",
      agent_model_output_tokens: "Output tokens",
      agent_model_cache_read_tokens: "Cache read tokens",
      agent_model_cache_write_tokens: "Cache write tokens",
    },
    otherMeter: "Other usage",
    sources: {
      instance: "Compute",
      build: "Build minutes",
      storage: "Datastore storage",
      disk: "Disk",
      sandbox: "Sandboxes",
      http: "HTTP Responses",
      websocket: "WebSocket Responses",
      direct: "Service-Initiated",
      postgres: "Postgres bandwidth",
      key_value: "Key Value bandwidth",
      other: "Other sources",
    },
    units: {
      hours: "%{value} h",
      minutes: "%{value} min",
      gbHours: "%{value} GB-h",
      cpuHours: "%{value} CPU-h",
      vcpuHours: "%{value} vCPU-h",
      bytes: "%{value} B",
      kilobytes: "%{value} KB",
      megabytes: "%{value} MB",
      gigabytes: "%{value} GB",
      terabytes: "%{value} TB",
    },
    empty: "No usage so far this month.",
    noEvidence: "Usage totals are not available yet.",
    through: "Metered through %{time}",
    degraded: "Some usage sources are delayed: %{sources}",
    refreshUnavailable:
      "Refresh is unavailable. Showing the last received totals.",
    loading: "Loading month-to-date usage…",
  },
  activity: {
    explore: "Explore service activity",

    title: "Activity",
    body: "Choose a service to inspect deploys, events, metrics, and read-only live logs.",
    bodyWithoutLogs:
      "Choose a service to inspect deploys, events, and metrics.",
    bodyState: "Choose a service to see its current state.",
    noServices: "No services",
    noServicesBody:
      "Services are created on dashboard.bex.co, then appear here.",
    timelineTitle: "Deploys and events",
    deploy: "Deploy",
    rollbackTo: "Rollback to %{deploy}",
    empty: "No deploys or events yet.",
    loadMore: "Load earlier activity",
  },
  resources: {
    search: "Search resources",
    clearSearch: "Clear search",
    resetFilters: "Clear filters",
    noMatches: "No matching resources",

    service: "Service",
    unknownStatus: "unknown",
    updatedAt: "Updated %{time}",
    waitingForUpdate: "Waiting for the first update",
    filterLabel: "Filter resources by type",
    filters: {
      all: "All",
      service: "Services",
      database: "Postgres",
      keyValue: "Key Value",
    },
    partialError:
      "Some resource data could not refresh. Visible data may be stale.",
    loadError: "Resources could not be loaded. Pull down to try again.",
    loading: "Loading resource health…",
    emptyTitle: "No resources",
    emptyBody:
      "Services and databases are created on dashboard.bex.co, then appear here.",
    emptyFilter: "No resources match this filter.",
    ungrouped: "Workspace resources",
    resourceAccessibility: "%{name}, %{type}, status %{status}",
  },
  service: {
    title: "Service",
    overview: "Current state",
    replicas: "Instances",
    instancesSuspended: "0 (%{n} when resumed)",
    instancesSleeping: "0 (%{n} when awake)",
    revision: "Revision",
    latestDeploy: "Latest deploy",
    partialError:
      "Some service evidence could not refresh. Visible data may be stale.",
    loadError: "Service evidence could not be loaded.",
    notFoundTitle: "Service not found",
    notFoundBody:
      "This service does not exist in this workspace, or you do not have access to it.",
  },
  cron: {
    title: "Cron run history",
    description: "Recent runs and timing from the server.",
    replacesRun: " Run now replaces any currently active run.",
    runNow: "Run now",
    endsRun: "The run in progress, %{run}, will be canceled.",
    cancelCurrent: "Cancel current run",
    suspended:
      "Run now is unavailable while this service is suspended. An already-active run can still be canceled.",
    refreshRequired:
      "The previous action may have committed. Refresh history successfully before confirming another action.",
    refresh: "Refresh run history",
    refreshing: "Refreshing…",
    loadError: "Cron run history could not be loaded.",
    refreshError: "Could not refresh. Showing previously loaded runs.",
    empty: "No cron runs yet.",
    loadMore: "Load earlier runs",
    started: "Started: %{time}",
    finished: "Finished: %{time}",
    duration: "Duration: %{duration}",
    notStarted: "not reported",
    status: {
      inProgress: "In progress",
      succeeded: "Succeeded",
      failed: "Failed",
      canceled: "Canceled",
      unknown: "Unknown",
    },
    feedback: {
      ambiguous:
        "The response ended without a confirmed result. Refresh run history before reviewing and confirming another action.",
      convergenceTimeout:
        "The server accepted the action, but run history did not converge before polling ended. Refresh history before another action.",
    },
  },
  // The server's own words; tokenLabel falls back to a readable token.
  vocabulary: {
    status: {
      running: "Running",
      available: "Available",
      live: "Live",
      succeeded: "Succeeded",
      successful: "Successful",
      failed: "Failed",
      unavailable: "Unavailable",
      error: "Error",
      recovery_failed: "Recovery failed",
      build_failed: "Build failed",
      pre_deploy_failed: "Pre deploy failed",
      update_failed: "Update failed",
      unsuccessful: "Unsuccessful",
      creating: "Creating",
      pending: "Pending",
      building: "Building",
      deploying: "Deploying",
      deleting: "Deleting",
      recovery_in_progress: "Recovery in progress",
      config_restart: "Restarting",
      upgrading: "Upgrading",
      suspended: "Suspended",
      created: "Created",
      queued: "Queued",
      build_in_progress: "Build in progress",
      pre_deploy_in_progress: "Pre deploy in progress",
      update_in_progress: "Update in progress",
      canceled: "Canceled",
      deactivated: "Deactivated",
      hibernated: "Sleeping",
    },
    serviceType: {
      web_service: "Web service",
      private_service: "Private service",
      background_worker: "Background worker",
      cron_job: "Cron job",
      static_site: "Static site",
      build_source: "Build source",
    },
    prState: {
      open: "Open",
      merged: "Merged",
      closed: "Closed",
    },
  },
  metrics: {
    cores: "%{value} cores",
    title: "Metrics snapshot",
    window: "Last hour · refreshes every 30 seconds",
    cpu: "CPU",
    memory: "Memory",
    network: "Outbound network",
    loading: "Loading %{metric}",
    unavailable: "Metrics source is not configured.",
    error: "Could not load this metric.",
    refreshError: "Could not refresh. Showing the last loaded values.",
    partial: "Partial samples — the latest valid values are shown.",
    degraded: "May be undercounted: %{sources}",
    noData: "No samples in this window.",
    lastSample: "Last sample: %{time}",
    current: "current %{value}",
    samples: "samples in the last hour: %{points}",
  },
  events: {
    unknown: "Event: %{type}",
    noType: "unknown type",
    by: "by %{person}",
    byYou: "by you",
    branchTransition: "Branch %{from} → %{to}",
    countTransition: "Instances %{from} → %{to}",
    reason: "Reason: %{reason}",
    reasons: {
      superseded: "A newer deploy replaced this deploy.",
      image_pull_backoff: "The runtime could not pull the configured image.",
      readiness_failed: "A running instance failed its health check.",
      root_directory: "No changed file matched the service's root directory.",
      build_filter:
        "The changed files did not pass the service's build filters.",
      skip_phrase: "The commit message requested that this deploy be skipped.",
      non_zero_exit: "The run exited with status %{exitCode}.",
      oom_killed: "The run ran out of memory and was stopped.",
      early_exit:
        "The instance's process exited and was restarted. A service is expected to keep running.",
      disk_restore_failed:
        "Restoring the disk from a snapshot failed, so the service is stopped.",
      health_check_restart:
        "The instance kept failing its health check and was restarted.",
      evicted: "The run was evicted from its node before it finished.",
      timed_out: "The run hit the 12-hour limit and was stopped.",
      retries_exhausted: "Failed on every retry.",
      instance: {
        non_zero_exit:
          "The instance's process exited with status %{exitCode} and was restarted.",
        oom_killed:
          "The instance ran out of memory (%{memory} limit) and was restarted.",
        readiness_failed_result:
          "A running instance failed its health check: %{result}.",
        oom_killed_no_limit:
          "The instance ran out of memory and was restarted.",
        evicted: "The instance was evicted and replaced.",
        evicted_reason: "The instance was evicted and replaced. %{result}",
        health_check_restart_result:
          "The instance kept failing its health check and was restarted. Last result: %{result}.",
        health_check_restart_137:
          "Exit code 137 (SIGKILL): the instance did not shut down gracefully when it was restarted because of repeated health check failures.",
        health_check_restart_exit:
          "Its process exited with status %{exitCode} when it was restarted.",
      },
      build: {
        oom_killed: "The build ran out of memory (%{memory} limit).",
        oom_killed_no_limit: "The build ran out of memory.",
      },
      job: {
        non_zero_exit: "The job exited with status %{exitCode}.",
        oom_killed:
          "The job ran out of memory (%{memory} limit) and was stopped.",
        oom_killed_no_limit: "The job ran out of memory and was stopped.",
        evicted: "The job was evicted from its node before it finished.",
        evicted_reason:
          "The job was evicted from its node before it finished. %{result}",
        timed_out: "The job hit the 30-day limit and was stopped.",
      },
    },
    types: {
      deploy_started: "Deploy started",
      deploy_ended: "Deploy ended",
      zero_downtime_redeploy_started: "Zero-downtime redeploy started",
      zero_downtime_redeploy_ended: "Zero-downtime redeploy ended",
      build_started: "Build started",
      build_ended: "Build ended",
      pre_deploy_started: "Pre-deploy started",
      pre_deploy_ended: "Pre-deploy ended",
      initial_deploy_hook_started: "Initial deploy hook started",
      initial_deploy_hook_ended: "Initial deploy hook ended",
      image_pull_failed: "Image pull failed",
      artifact_fetch_failed: "Artifact fetch failed",
      pipeline_minutes_exhausted: "Pipeline minutes exhausted",
      cron_job_run_started: "Cron run started",
      cron_job_run_ended: "Cron run finished",
      job_started: "Job started",
      job_run_ended: "Job ended",
      job_canceled: "Job canceled",
      suspender_removed: "Resumed",
      suspender_added: "Suspended",
      server_failed: "Instance failed",
      server_hardware_failure: "Hardware failure",
      server_restarted: "Server restarted",
      service_resumed: "Service resumed",
      service_suspended: "Service suspended",
      service_hibernated: "Service went to sleep",
      service_woken: "Service woke up",
      server_available: "Service recovered",
      service_disk_usage_high: "Disk usage high",
      service_disk_usage_recovered: "Disk usage recovered",
      autoscaling_started: "Autoscaling started",
      autoscaling_ended: "Autoscaling ended",
      autoscaling_config_changed: "Autoscaling config changed",
      instance_count_changed: "Instance count changed",
      branch_changed: "Branch changed",
      branch_deleted: "Branch deleted",
      commit_ignored: "Commit ignored",
      plan_changed: "Instance type changed",
      maintenance_mode_enabled: "Maintenance mode config changed",
      maintenance_mode_uri_updated: "Maintenance mode URI updated",
      edge_cache_enabled: "Edge cache enabled",
      edge_cache_disabled: "Edge cache disabled",
      edge_cache_purged: "Edge cache purged",
      env_vars_changed: "Environment variables changed",
      service_environment_changed: "Environment configuration changed",
      service_moved: "Service moved",
      env_group_linked: "Environment group linked",
      env_group_unlinked: "Environment group unlinked",
      auto_deploy_enabled: "Auto-deploy updated",
      auto_deploy_disabled: "Auto-deploy updated",
      auto_deploy_changed: "Auto-deploy updated",
      idle_timeout_changed: "Idle timeout updated",
      root_directory_changed: "Build and deploy settings changed",
      dockerfile_path_changed: "Build and deploy settings changed",
      docker_context_changed: "Build and deploy settings changed",
      port_changed: "Port changed",
      build_filter_changed: "Build and deploy settings changed",
      commands_changed: "Build and deploy settings changed",
      source_changed: "Build and deploy settings changed",
      artifact_source_changed: "Build source changed",
      display_name_changed: "Display name changed",
      pre_deploy_command_changed: "Build and deploy settings changed",
      max_shutdown_delay_changed: "Build and deploy settings changed",
      publish_path_changed: "Static site settings changed",
      routes_changed: "Static site settings changed",
      headers_changed: "Static site settings changed",
      custom_domain_added: "Custom domain added",
      custom_domain_removed: "Custom domain removed",
      custom_domain_verified: "Custom domain verified",
      disk_created: "Disk created",
      disk_updated: "Disk updated",
      disk_deleted: "Disk deleted",
      disk_snapshot_restored: "Disk snapshot restored",
      deploy_hook_regenerated: "Build and deploy settings changed",
      notify_on_fail_changed: "Failure notifications updated",
      subdomain_policy_changed: "Platform subdomain updated",
      ip_allow_list_changed: "Service settings changed",
    },
  },
  deploys: {
    reasons: {
      http_port_waiting:
        "Waiting for the container to start before detecting its HTTP port",
      http_port_detecting: "Detecting the container's HTTP port",
      http_port_limit:
        "The detected HTTP port exceeds the service's 75-port limit; set PORT explicitly",
      http_port_detected: "Detected HTTP on port %{port}; serving it",
      http_port_not_answering:
        "Port %{port} accepted a connection but has not answered HTTP yet; continuing to scan while the container starts",
      http_port_none_yet:
        "No port answers HTTP yet; continuing to scan while the container starts",
      http_port_fallback:
        "No port answered HTTP; using fallback port %{port}. Set PORT to the HTTP listener if it binds elsewhere",
      http_port_localhost_only:
        "No open port was detected on 0.0.0.0, but ports are open on localhost (%{ports}); bind the server to host 0.0.0.0. Continuing to scan while the container starts",
      http_port_none_http:
        "Ports are open on 0.0.0.0 (%{ports}) but none answers HTTP yet; continuing to scan while the container starts. If the service does not need to receive public HTTP traffic, create a private service instead",
      image_not_found:
        "The image %{image} was not found in its registry: the repository or tag does not exist. Check the image URL and tag, or deploy a digest that exists",
      image_credential_refused:
        "%{host} refused this service's registry credential for the image %{image} (HTTP %{status}). Check the credential's username and token, or remove the credential from this service to pull a public image anonymously",
      image_access_refused:
        "The registry refused access to the image %{image}. If the image is private, add a registry credential for %{host} to this service",
      image_source_credential_refused:
        "%{host} refused the registry credential of this service's build source for the image %{image} (HTTP %{status}). Check the credential's username and token, or remove the credential from the build source to pull a public image anonymously",
      image_source_access_refused:
        "The registry refused access to the image %{image}. If the image is private, add a registry credential for %{host} to this service's build source",
      image_read_refused:
        "The registry refused to read the image %{image} (HTTP %{status}). Check the image URL and tag",
      image_registry_unreachable:
        "The registry %{host} did not answer the read of the image %{image} for %{minutes} minutes. Wait and deploy again, or check the registry provider's status page",
      image_registry_unavailable:
        "The registry %{host} is unavailable and could not serve the image %{image}. Wait and deploy again, or check the registry provider's status page",
      image_registry_rate_limited:
        "The registry %{host} rate-limited the pull of the image %{image} (HTTP 429). Wait for the rate limit to reset, use a registry credential for an account with a higher rate limit, or mirror the image to another registry",
      image_pull_internal_retrying:
        "The image %{image} could not be pulled because of an internal system error, not a problem with your code or settings. The pull is retried",
      image_pull_internal_failed:
        "The image %{image} could not be pulled because of an internal system error, not a problem with your code or settings. Deploy again to retry",
      image_too_large:
        "The image %{image} is %{size} GB compressed, over the 10 GB limit on an image's compressed size. Reduce the image's size, for example with a multi-stage build or a smaller base image, then deploy again",
      image_platform_unsupported:
        "The image %{image} is not built for %{platform}, the platform services run on. Build it for that platform, for example with docker build --platform %{platform}, push it, then deploy again",
      image_unreadable:
        "The image %{image} could not be read: %{cause}. Check the image and its registry, push the image again if it is damaged, then deploy again",
      image_user_unknown:
        "The image %{image} configures user %{user}, which could not be found in the image's /etc/passwd or /etc/group. Set USER to a numeric uid:gid or a user defined in the image, then deploy again",
      image_unavailable_serving:
        "%{cause}. Running instances are unaffected, but any action that pulls the image again, such as a restart or a scale-up, will fail until the image is reachable again",
      build_timed_out:
        "The build did not finish within the build window; check the build logs",
      build_out_of_memory:
        "Ran out of memory (used over %{memory}) while building your code. Reduce the memory your build uses: move work it does not need, such as type-checking, out of the build, or cap a Node.js build's heap with NODE_OPTIONS=--max-old-space-size",
      pre_deploy_timed_out:
        "The pre-deploy command did not finish within its window; check the pre-deploy logs",
      health_timed_out:
        "The deploy did not become healthy within the health-gate window; check the service logs",
      startup_out_of_memory:
        "The instance ran out of memory during startup (%{memory} limit on its compute plan; exit code %{code}) — reduce memory use or choose a larger compute plan",
      startup_crash_restarting:
        "Container exited shortly after start and is restarting repeatedly (last exit code %{code}) — check the service logs for the crash output.%{hint}",
      startup_crash_stopped:
        "Container exited shortly after start and its instance has stopped (last exit code %{code}) — check the service logs for the crash output.%{hint}",
      startup_early_exit_restarting:
        'Container exited shortly after start and is restarting repeatedly (last exit code 0): the process exited "successfully" but early. A service runs continuously and must not exit until it receives SIGTERM; use a cron job for a task that ends when its work is done. Check the service logs for why it ended.%{hint}',
      startup_early_exit_stopped:
        'Container exited shortly after start and its instance has stopped (last exit code 0): the process exited "successfully" but early. A service runs continuously and must not exit until it receives SIGTERM; use a cron job for a task that ends when its work is done. Check the service logs for why it ended.%{hint}',
      start_program_missing:
        'Container could not start: the startup program "%{program}" does not exist in this image. The program never ran, so there is no application output in the logs. Check the Docker Command and the image\'s entrypoint.',
      start_program_not_executable:
        'Container could not start: the startup program "%{program}" is not executable in this image. The program never ran, so there is no application output in the logs. Check the Docker Command and the image\'s entrypoint.',
      start_program_not_executed:
        'Container could not start: the container runtime could not execute the startup program "%{program}". The program never ran, so there is no application output in the logs. Check the Docker Command and the image\'s entrypoint.',
      start_shell_missing:
        'Container could not start: the startup program "%{program}" does not exist in this image. The program never ran, so there is no application output in the logs. A Docker Command runs through %{program} -c, so clear the Docker Command to use the image\'s default program, or use an image that includes %{program}.',
      start_shell_not_executable:
        'Container could not start: the startup program "%{program}" is not executable in this image. The program never ran, so there is no application output in the logs. A Docker Command runs through %{program} -c, so clear the Docker Command to use the image\'s default program, or use an image that includes %{program}.',
      start_shell_not_executed:
        'Container could not start: the container runtime could not execute the startup program "%{program}". The program never ran, so there is no application output in the logs. A Docker Command runs through %{program} -c, so clear the Docker Command to use the image\'s default program, or use an image that includes %{program}.',
      start_environment_too_large:
        'Container could not start: the environment is too large to start "%{program}": one variable can be at most 128 KiB and the whole environment about 2 MiB. The program never ran, so there is no application output in the logs. Move large values into secret files, or unlink an environment group.',
      start_could_not_launch:
        "Container could not start: the container runtime could not launch the startup program. The program never ran, so there is no application output in the logs. Check the Docker Command and the image's entrypoint.",
      probe_http_waiting:
        "The container is running but its %{kind} health check has not succeeded, so the rollout is waiting: GET %{path} on port %{port}. Check that the path returns a 2xx or 3xx status on the service's own port.%{hint}",
      probe_http_waiting_restarted:
        "The container is running but its %{kind} health check has not succeeded, so the rollout is waiting: GET %{path} on port %{port}. The liveness check has already restarted the container %{restarts} time(s), so the check is failing rather than merely slow. Check that the path returns a 2xx or 3xx status on the service's own port.%{hint}",
      probe_http_failed:
        "The container is running but its %{kind} health check never succeeded within the rollout window, so the deploy failed: GET %{path} on port %{port}. Check that the path returns a 2xx or 3xx status on the service's own port.%{hint}",
      probe_http_failed_restarted:
        "The container is running but its %{kind} health check never succeeded within the rollout window, so the deploy failed: GET %{path} on port %{port}. The liveness check has already restarted the container %{restarts} time(s), so the check is failing rather than merely slow. Check that the path returns a 2xx or 3xx status on the service's own port.%{hint}",
      probe_tcp_waiting:
        "The container is running but its %{kind} health check has not succeeded, so the rollout is waiting: a TCP connect to port %{port}. No Health Check Path is set, so the check is a TCP connect, which only asks whether the process is listening on that port.%{hint}",
      probe_tcp_waiting_restarted:
        "The container is running but its %{kind} health check has not succeeded, so the rollout is waiting: a TCP connect to port %{port}. The liveness check has already restarted the container %{restarts} time(s), so the check is failing rather than merely slow. No Health Check Path is set, so the check is a TCP connect, which only asks whether the process is listening on that port.%{hint}",
      probe_tcp_failed:
        "The container is running but its %{kind} health check never succeeded within the rollout window, so the deploy failed: a TCP connect to port %{port}. No Health Check Path is set, so the check is a TCP connect, which only asks whether the process is listening on that port.%{hint}",
      probe_tcp_failed_restarted:
        "The container is running but its %{kind} health check never succeeded within the rollout window, so the deploy failed: a TCP connect to port %{port}. The liveness check has already restarted the container %{restarts} time(s), so the check is failing rather than merely slow. No Health Check Path is set, so the check is a TCP connect, which only asks whether the process is listening on that port.%{hint}",
      rollout_deadline_exceeded:
        "Rollout did not become healthy within the progress deadline",
      pre_deploy_window_exceeded:
        "The pre-deploy command did not finish within its %{minutes}-minute window; check the pre-deploy logs",
      pre_deploy_out_of_memory:
        "The pre-deploy command ran out of memory (exit code %{code}); check the pre-deploy logs",
      pre_deploy_exited:
        "The pre-deploy command exited with code %{code}; check the pre-deploy logs",
      pre_deploy_failed:
        "The pre-deploy command failed; check the pre-deploy logs",
      pre_deploy_could_not_launch:
        "The pre-deploy command could not start: the container runtime could not launch its program; the program never ran, so there are no pre-deploy logs",
      pre_deploy_program_missing:
        'The pre-deploy command could not start: the program "%{program}" does not exist in this image; the program never ran, so there are no pre-deploy logs',
      pre_deploy_program_not_executable:
        'The pre-deploy command could not start: the program "%{program}" is not executable in this image; the program never ran, so there are no pre-deploy logs',
      pre_deploy_program_not_executed:
        'The pre-deploy command could not start: the container runtime could not execute "%{program}"; the program never ran, so there are no pre-deploy logs',
      build_never_started: "The build never started: %{cause}",
      build_abandoned:
        "The build did not finish within the build window, and this service's App record could not be read to explain why",
      deploy_abandoned:
        "The deploy did not finish within its window, and this service's App record could not be read to explain why",
      platform_error:
        "bex could not apply this release because of a platform error, not a problem with your code or settings. Contact support with reference %{ref}",
      probe_other_waiting:
        "The container is running but its %{kind} health check has not succeeded, so the rollout is waiting: the configured health check. Check that the path returns a 2xx or 3xx status on the service's own port.%{hint}",
      probe_other_waiting_restarted:
        "The container is running but its %{kind} health check has not succeeded, so the rollout is waiting: the configured health check. The liveness check has already restarted the container %{restarts} time(s), so the check is failing rather than merely slow. Check that the path returns a 2xx or 3xx status on the service's own port.%{hint}",
      probe_other_failed:
        "The container is running but its %{kind} health check never succeeded within the rollout window, so the deploy failed: the configured health check. Check that the path returns a 2xx or 3xx status on the service's own port.%{hint}",
      probe_other_failed_restarted:
        "The container is running but its %{kind} health check never succeeded within the rollout window, so the deploy failed: the configured health check. The liveness check has already restarted the container %{restarts} time(s), so the check is failing rather than merely slow. Check that the path returns a 2xx or 3xx status on the service's own port.%{hint}",
      probe_open_port_waiting:
        "The container is running but its %{kind} health check has not succeeded, so the rollout is waiting: a TCP connect to any open port on the instance. No Health Check Path is set, so the check is a TCP connect, which only asks whether the process is listening on at least one port.%{hint}",
      probe_open_port_waiting_restarted:
        "The container is running but its %{kind} health check has not succeeded, so the rollout is waiting: a TCP connect to any open port on the instance. The liveness check has already restarted the container %{restarts} time(s), so the check is failing rather than merely slow. No Health Check Path is set, so the check is a TCP connect, which only asks whether the process is listening on at least one port.%{hint}",
      probe_open_port_failed:
        "The container is running but its %{kind} health check never succeeded within the rollout window, so the deploy failed: a TCP connect to any open port on the instance. No Health Check Path is set, so the check is a TCP connect, which only asks whether the process is listening on at least one port.%{hint}",
      probe_open_port_failed_restarted:
        "The container is running but its %{kind} health check never succeeded within the rollout window, so the deploy failed: a TCP connect to any open port on the instance. The liveness check has already restarted the container %{restarts} time(s), so the check is failing rather than merely slow. No Health Check Path is set, so the check is a TCP connect, which only asks whether the process is listening on at least one port.%{hint}",
      hint_image_default_port:
        " Nothing accepted a TCP connection on port %{port}, the default because the image declares no TCP ports. The server must bind host 0.0.0.0 on the port in PORT (%{port}).",
      hint_image_declared_ports:
        " Nothing accepted a TCP connection on port %{port}, the primary port selected from the image's declared TCP ports (%{ports}). Bind the server to 0.0.0.0 on one of those ports, or set the PORT environment variable to the port it listens on.",
      hint_web_image_declared_ports:
        " Nothing accepted a TCP connection on port %{port}, the primary port selected from the image's declared TCP ports (%{ports}). The server must bind host 0.0.0.0 on the port in PORT (%{env}), or on one of the image's declared ports.",
      hint_env_port_only:
        " Nothing accepted a TCP connection on port %{port}, set by the service's PORT environment variable; the image declares no other TCP port. Bind the server to 0.0.0.0 on port %{port}, or set the PORT environment variable to the port it listens on.",
      hint_env_port_closed:
        " Nothing accepted a TCP connection on port %{port}, set by the service's PORT environment variable. Bind the server to 0.0.0.0 on port %{port}, or update the PORT environment variable to the port it listens on.",
      hint_last_result: " Last result: %{result}.",
      hint_configured_port_only:
        " Nothing accepted a TCP connection on port %{port}, set by the service's configured port; the image declares no other TCP port. Bind the server to 0.0.0.0 on port %{port}, or set the PORT environment variable to the port it listens on.",
      hint_env_port_declared:
        " Nothing accepted a TCP connection on port %{port}, set by the service's PORT environment variable; the image declares TCP ports (%{ports}). Change the PORT environment variable to the port it listens on, or remove it to use the image's port.",
      hint_configured_port_declared:
        " Nothing accepted a TCP connection on port %{port}, set by the service's configured port; the image declares TCP ports (%{ports}). Set the PORT environment variable to the port it listens on.",
      hint_background_worker:
        " If the service does not need to receive traffic on any port, create a background worker instead.",
      hint_no_http_discovered:
        " No port answered HTTP during startup discovery.",
      hint_listening: " The process is listening on port %{port}.",
      hint_listening_adopted:
        " The process is listening on port %{port}, which the service now uses.",
      hint_listening_ports:
        " The process is listening on ports %{ports}, not on port %{port}; set the PORT environment variable to the one that serves HTTP.",
      hint_listening_primary:
        " The process is listening on port %{port}, which the service now uses as its primary port.",
      hint_no_open_port:
        " No open port was detected on the instance: the server must bind host 0.0.0.0 on the port in PORT (%{port}).",
      hint_no_open_port_before:
        " No open port was detected on the instance: the server must bind host 0.0.0.0 on the port in PORT (%{port}); it listened on port %{previous} before.",
      hint_no_open_service_port:
        " No open port was detected on the instance: the server must bind host 0.0.0.0 on the service's port (%{port}).",
      hint_no_open_port_localhost:
        " No open port was detected on 0.0.0.0, but ports are open on localhost (%{ports}): the server must bind host 0.0.0.0 on the port in PORT (%{port}).",
      hint_no_open_http_port:
        " Ports are open on 0.0.0.0 (%{ports}) but none answers HTTP: the server must serve HTTP on the port in PORT (%{port}). If the service does not need to receive public HTTP traffic, create a private service instead.",
      hint_reserved_port:
        " The process serves HTTP on port %{reserved}, which is reserved: bind the server to 0.0.0.0 on the port in PORT (%{port}) instead. The reserved ports are 18012, 18013 and 19099.",
      hint_crash_port_bind:
        " If the crash is a port bind: the process must listen on $PORT (%{port}).",
      hint_early_exit_port:
        " The server must keep listening on $PORT (%{port}) until it receives SIGTERM.",
      queued_build_limit:
        "%{noun} has %{active}/%{limit} concurrent builds active; waiting for a slot",
      queued_cluster_full:
        "The cluster's build capacity is full; waiting for a slot",
      queued_slot_taken:
        "A concurrent dispatch took the last build slot; waiting for a slot",
      queued_database:
        "Waiting for linked database %{database} to become available before building",
      queued_key_value:
        "Waiting for linked Key Value %{keyvalue} to become available before building",
      queued_service:
        "Waiting for linked service %{service} to go live before building",
      queued_datastore:
        "Waiting for a linked datastore's connection details before building",
      waiting_database:
        "Waiting for linked database %{database} to become available",
      waiting_key_value:
        "Waiting for linked Key Value %{keyvalue} to become available",
      waiting_service: "Waiting for linked service %{service} to go live",
      queued_build_credential:
        "Waiting for the registry to accept this app's build credential",
      queued_pull_credential:
        "Waiting for the registry to accept this app's pull credential",
      queued_capacity: "Waiting for build capacity: %{detail}",
      queued_capacity_pod:
        "Waiting for build capacity: build job dispatched; waiting for its build pod to be created",
      queued_capacity_no_node:
        "Waiting for build capacity: no build node has room for it yet",
      queued_capacity_short:
        "Waiting for build capacity: no build node has room for it yet (not enough %{resources} free)",
    },
    reasonParams: {
      kind: { startup: "startup", readiness: "readiness" },
      noun: { workspace: "workspace" },
    },
  },
  datastores: {
    overview: "Current state",
    postgres: "Postgres",
    keyValue: "Key Value",
    plan: "Plan",
    id: "Resource ID",
    loadError:
      "This datastore could not refresh. Visible state may be stale; pull down to try again.",
    notFoundTitle: "Datastore not found",
    notFoundBody:
      "This datastore does not exist in this workspace, or you do not have access to it.",
  },
  dataCenter: {
    label: "Data center",
    names: { fsn1: "Falkenstein, Germany" },
  },
  postgresInsights: {
    title: "Postgres insights",
    connection: "Database reachability",
    capacity: "Capacity",
    logicalSize: "Logical database size",
    diskUsed: "Disk used",
    diskCapacity: "Disk capacity",
    connections: "Connections",
    tables: "Table scan signals",
    tableSummary: "%{size} · seq %{sequential} · idx %{index} · dead %{dead}",
    noTableData: "No table observations were returned.",
    sourceUnavailable: "This insight source is not configured.",
    transportError: "This insight request could not reach the server.",
    blocked: {
      suspended: "Resume the database to see its insights.",
      starting: "Insights appear once the database is available.",
    },
    state: {
      loading: "Checking",
      empty: "No observations",
      current: "Current",
      stale: "Stale",
      degraded: "Partial",
      suspended: "Suspended",
      starting: "Not ready yet",
      "source-unavailable": "Source unavailable",
      "transport-error": "Connection error",
    },
    connectionState: {
      loading: "Checking database response…",
      empty: "No database observations",
      current: "Database responded",
      stale: "Last response is stale",
      degraded: "Only part of the check completed",
      suspended: "Database is suspended",
      starting: "Database is not ready yet",
      "source-unavailable": "Database insight source unavailable",
      "transport-error": "Database check could not reach the server",
    },
  },
  keyValueInsights: {
    title: "Key Value insights",
    refreshing: "Refreshing Key Value insights",
    window: "Last hour · refreshes every 30 seconds",
    suspended: "Resume the Key Value instance to see its insights.",
    connectionHealth: "Availability (not a protocol ping)",
    storage: "Storage used / capacity",
    noDisk: "Free Key Value instances do not persist data to disk",
    memory: "Memory used",
    connections: "Connected clients",
    health: {
      available: "Available",
      creating: "Creating",
      restarting: "Restarting",
      unavailable: "Unavailable",
      suspended: "Suspended",
      unknown: "Unknown",
    },
  },
  safeActions: {
    cardTitle: "Safe actions",
    title: "Confirm action",
    message:
      "Confirm this exact action and target. The app will not retry a mutation automatically.",
    serverConfirmation:
      "This protected resource requires a second confirmation. Server phrase: %{confirmation}",
    autoDeployOff:
      "Auto-Deploy will be disabled for this service to prevent accidental deploys.",
    confirm: "Confirm",
    cancel: "Cancel",
    pending: "Sending…",
    accepted: "The server accepted the action. Waiting for the new state…",
    noneAvailable: "No safe action is available in the current state.",
    dismiss: "Dismiss",
    refreshFirst: "Refresh first",
    actions: {
      triggerDeploy: "Deploy latest",
      cancelDeploy: "Cancel active deploy",
      rollbackDeploy: "Rollback deploy",
      restartService: "Restart service",
      suspendService: "Suspend service",
      resumeService: "Resume service",
      restartDatabase: "Restart Postgres",
      suspendDatabase: "Suspend Postgres",
      resumeDatabase: "Resume Postgres",
      suspendKeyValue: "Suspend Key Value",
      resumeKeyValue: "Resume Key Value",
    },
    feedback: {
      success:
        "The server accepted the action. Updated state will continue to refresh from the server.",
      acceptedUnverified:
        "The server accepted the action, but this API cannot prove that the action finished. Continue checking current state.",
      authorizationDenied:
        "You are not authorized to perform this action. No success was assumed.",
      conflict:
        "The resource state changed, so the action was not sent. Refresh and review it again.",
      timeoutUnknown:
        "No answer came, and the action may have been carried out. Refresh server state before creating another confirmation.",
      auditPending:
        "The action committed, but its audit result is still pending.",
      auditUnavailable:
        "The action result is incomplete because audit state is unavailable.",
      failed:
        "The action failed. Current server state was not changed locally.",
      canceled: "The pending action was canceled locally.",
    },
  },
  resourceActions: {
    blocked: {
      protectedConfirmation:
        "This protected resource needs an extra confirmation before this action can run.",
      suspended:
        "Unavailable while the resource is suspended. Resume it first.",
      alreadySuspended:
        "This resource is already suspended, so there is nothing to suspend.",
      noActiveDeploy: "There is no active deploy to cancel right now.",
      noActiveRun: "There is no active run to cancel right now.",
      noEligibleRollbackTarget:
        "No earlier deploy is eligible as a rollback target.",
      billingBlocked:
        "Billing needs attention before this action can run. Resolve it on the dashboard.",
      notSuspended:
        "This resource is not suspended, so there is nothing to resume.",
      expired:
        "The free plan expired, so this resource stays suspended. Upgrade to a paid plan to resume it.",
      recoveryFailed:
        "This database's recovery failed, so it stays in this state until it is deleted. Delete it and start a new recovery.",
      freeHoursExhausted:
        "This workspace used its monthly Free instance hours, so this service stays suspended. Free services resume next month, or upgrade to a paid plan to run it now.",
      bandwidthExhausted:
        "This workspace used its monthly included bandwidth, so this service stays suspended. Services resume next month, or add a payment method to run them now.",
      highEgress:
        "This Free web service sent an unusually high volume of traffic to the public internet, so it stays suspended. Upgrade its compute plan to run it.",
      paidPlanRequired:
        "Shell access needs a paid compute plan. Free services have no SSH or shell.",
      scalePlanRequired:
        "Inbound IP rules for web services and static sites need the Scale plan or higher.",
      noRunningInstance:
        "This service has no live deploy yet. Deploy it first, or wait for a running deploy to go live.",
      noSuccessfulBuild:
        "No successful build detected yet. Wait for the first deploy to go live.",
      buildSourceNotBuilt:
        "This service's build source has not built yet. Build it first.",
      diskAttached:
        "This service already has a disk. A service can have only one.",
      multipleInstances:
        "Services with a persistent disk can only run a single instance. Scale down to 1 instance before adding a disk.",
      autoscalingEnabled:
        "Services with a persistent disk cannot use autoscaling. Disable autoscaling before adding a disk.",
      diskRestoreInProgress:
        "A snapshot is already being restored to this disk. Wait for that restore to finish.",
      unavailable:
        "The server could not confirm this action right now. Try again.",
      generic: "The server is not allowing this action right now. Try again.",
    },
  },
  sessions: {
    title: "Agent sessions",
    body: "Assign and supervise coding-agent work from your phone.",
    gated: "Requires ADR047 phase 1",
  },
  agentSessions: {
    heading: "Your agents, at a glance",
    description: "Follow progress, review results, or start a new task.",
    newShort: "New",
    loading: "Loading sessions…",
    refreshError: "Could not refresh. Showing previously loaded sessions.",

    unavailable: "Sessions could not be loaded. Try again.",
    loadMore: "Load more",
    emptyTitle: "No agent sessions yet",
    emptyBody: "Assign a coding-agent task to a repository from your phone.",
    phase: {
      creating: "Starting",
      running: "Running",
      resuming: "Resuming",
      redispatching: "Re-dispatching",
      completed: "Completed",
      failed: "Failed",
      canceling: "Canceling",
      canceled: "Canceled",
      unknown: "Unknown",
    },
    composer: {
      new: "New session",
      title: "New agent session",
      close: "Close",
      repo: "Repository",
      agent: "Agent",
      agentAuto: "Auto",
      model: "Model",
      modelDefault: "%{model} (default)",
      sandbox: "Sandbox",
      sandboxOption: "%{name} · %{cpu} CPU, %{memory} GB",
      sandboxDefault: "%{template} (default)",
      pickerDone: "Done",
      pickerCancel: "Cancel",
      searchRepo: "Search repositories",
      searchEmpty: "No repositories match",
      prompt: "Task",
      promptPlaceholder: "Ask anything",
      submit: "Assign task",
      submitted: "Session assigned.",
      openSession: "Open session",
      reposError: "Repositories could not be loaded.",
      noRepos:
        "No repositories yet. Give the bex GitHub App access to a repository on desktop.",
      refreshError: "Could not refresh. Showing previously loaded choices.",
      setupError:
        "The setup could not be loaded. Check your connection and try again.",
      setupTitle: "Finish setup on desktop",
      needGithub: "Connect GitHub on desktop to open pull requests.",
      needModelKey:
        "A workspace admin needs to add a model provider key in workspace Settings → Agents on the web dashboard to run sessions.",
      notEnabledTitle: "Agent sessions aren't configured",
      notEnabled:
        "This platform hasn't enabled cloud agent sessions. Ask your operator to configure the agent-session gateway.",
      connectGithub: "Connect GitHub",
    },
    detail: {
      title: "Session",
      overview: "Overview",
      phase: "Phase",
      updated: "Updated %{time}",
      unavailable: "This session is unavailable.",
      notFoundTitle: "Session not found",
      notFoundBody:
        "This session does not exist in this workspace, or you do not have access to it.",
      failure: "Failure",
      failureReasons: {
        AGENT_SESSION_STARTER_LOST_ACCESS:
          "Stopped because the person who started this turn can no longer start agent turns in this workspace. A Developer or Admin can send a message to continue.",
      },
      deliveryNote: "Changes not fully delivered",
      pullRequest: "Pull request",
      draftPr: "Draft pull request",
      openPr: "Open in GitHub",
      cancel: "Cancel session",
      refreshError:
        "Could not refresh. Showing previously loaded session details.",
      stale: "Session details may be stale. Pull down to refresh.",
    },
  },
  auth: {
    loadingTitle: "Opening bex",
    loadingBody: "Restoring your secure session.",
    signInTitle: "Sign in to bex",
    signInBody:
      "Continue in your system browser. The app never sees your password or MFA response.",
    signInAction: "Continue securely",
    signInError: "Sign-in did not complete. Try again.",
    signInOffline:
      "Sign-in did not complete. Check your connection and try again.",
    signInUnsaved:
      "This device could not keep your sign-in, so it has ended. Try again. If you see this again, restart the device.",
    signInExpired:
      "This sign-in took too long and has ended. If you just signed up, your account is there. Sign in with it now.",
    callbackTitle: "Finishing sign-in",
    callbackBody: "Securing your session and opening bex.",
    expiredTitle: "Session needs a connection",
    expiredBody:
      "Your access token expired while bex was offline. Reconnect to refresh it safely.",
    unansweredTitle: "Couldn't refresh your session",
    unansweredBody:
      "The server did not confirm your session. bex keeps trying by itself and opens again when it does.",
    retry: "Try again",
    signOutUnconfirmed:
      "This device is signed out, but bex could not tell the server. It tries again when you reconnect. If you close the app before that, revoke bex mobile under Settings → Connected agents on dashboard.bex.co.",
    signOut: "Log out",
  },
  invite: {
    title: "Workspace invitation",
    organizationTitle: "Organization invitation",
    received: {
      title: "Invitations for you",
      from: "%{inviter} invited you to %{name}",
      to: "You've been invited to join %{name}",
      open: "Go to workspace",
    },
    loading: "Securing this invitation on your device.",
    signInBody:
      "Sign in in your system browser with the email address this invitation was sent to, then return here to review it.",
    signIn: "Sign in to review",
    notNow: "Not now",
    signInError:
      "Sign-in did not complete. The invitation remains secured on this device so you can try again.",
    reading: "Loading this invitation.",
    readyBody:
      "Accepting gives your current bex account the access this single-use link describes. Only the email address it was sent to can accept it.",
    accept: "Accept invitation",
    accepting: "Accepting this invitation once. Keep the app open.",
    retryTitle: "Invitation not confirmed",
    retry: "Try accepting again",
    retryable: {
      transport:
        "The response ended before bex could confirm the result. The invitation remains secured; retry explicitly when connected.",
      unavailable:
        "bex is temporarily unavailable. The invitation remains secured; retry explicitly when connected.",
    },
    acceptedTitle: "Invitation accepted",
    acceptedBody: "You joined %{name}.",
    alreadyMember: "You are already a member of %{name}.",
    refreshFailed:
      "The invitation was accepted, but the workspace list could not refresh. Reopening Status will retry it.",
    openWorkspace: "Open Status",
    failedTitle: "Invitation unavailable",
    showWaiting: "Show the waiting invitation",
    empty:
      "There is no pending invitation here. Open the link in your invitation email.",
    failures: {
      invalid: "This invitation link is invalid or no longer exists.",
      expired:
        "This invitation has expired. Ask a workspace admin to resend it.",
      "already-accepted": "This single-use invitation was already accepted.",
      "plan-limit":
        "The workspace's current plan or seat limit cannot accept this invitation. Ask an admin to resolve it and resend the invitation.",
      "email-mismatch":
        "This invite was sent to a different email address. Please switch accounts to accept the invite.",
      "email-unverified":
        "Verify your account's email address on dashboard.bex.co, then open the invitation again.",
      "guest-limit":
        "A guest can belong to only one workspace in this organization. Ask an organization admin to change your access.",
      authorization:
        "Your current account is not authorized to accept this invitation.",
      "subject-changed":
        "The signed-in account changed, so the stored invitation was cleared. Open the original link again for the intended account.",
      failed: "bex refused this invitation. No membership was assumed.",
      storage:
        "This device could not secure or clear the invitation. The app will not attempt acceptance.",
    },
  },
  workspace: {
    current: "Workspace",
    choose: "Choose workspace",
    lost: "This account no longer has access to %{name}.",
    switchLabel: "Switch workspace. Current workspace: %{name}",
    confirm: "Switch",
    cancel: "Cancel",
    offline:
      "Offline. Showing the current workspace without cached tenant data.",
    loadingBody: "Checking your bex workspace membership.",
    switchingTitle: "Switching workspace",
    switchingBody: "Clearing the previous workspace before opening the next.",
    emptyTitle: "No workspace yet",
    emptyBody: "Join or create a workspace on bex.co, then try again.",
    errorTitle: "Workspace unavailable",
    errorBody: "bex could not load your workspace. Try again.",
    offlineTitle: "Workspace needs a connection",
    offlineBody: "Reconnect to load workspace data safely.",
  },
  drawer: {
    openMenu: "Open menu",
    openMenuHint: "Shows your workspaces and account",
    menuLabel: "Workspace and account menu",
    opened: "Menu opened",
    closeBackdrop: "Close menu",
    workspaces: "Workspaces",
    workspaceRow: "%{name}, %{status}",
    noStatus: "no role or plan",
    roles: {
      admin: "Admin",
      developer: "Developer",
      contributor: "Contributor",
      viewer: "Viewer",
      billing: "Billing",
    },
    plans: {
      hobby: "Hobby",
      pro: "Pro",
      scale: "Scale",
      enterprise: "Enterprise",
      free: "Free",
    },
    signedIn: "Signed in",
    identityLoading: "Loading your account…",
    identityOffline: "Offline — account details unavailable",
    identityUnavailable: "Account details unavailable",
    identityRetry: "Retry",
    identityAccessibility: "Signed in as %{primary} %{secondary}",
    logout: "Log out",
    logoutConfirmTitle: "Log out?",
    logoutConfirmMessage:
      "You will need to sign in again to supervise your workspaces.",
  },
  settings: {
    title: "Settings",
    open: "Open settings",
    close: "Close settings",
    colorScheme: "Color scheme",
    themeSystem: "System",
    themeLight: "Light",
    themeDark: "Dark",
    language: "Language",
    version: "Version %{version}",
  },
  deepLink: {
    invalidTitle: "Invalid bex link",
    invalidBody: "This link does not contain a valid bex resource identifier.",
    serviceTitle: "Service",
    serviceBody: "Service supervision details arrive in the next milestone.",
    sessionTitle: "Agent session",
    sessionBody: "Session supervision details arrive with agent operations.",
  },
  logs: {
    title: "Live logs",
    description:
      "Catch up on recent logs (%{types}), then follow live output without opening a shell.",
    open: "Inspect logs",
    back: "Back to service evidence",
    searchLabel: "Search logs",
    searchPlaceholder: "Search messages, or %{example}",
    pause: "Pause",
    follow: "Follow",
    storeUnavailable: "These log filters require the durable log store.",
    unavailable: "Logs are unavailable. Check your connection and try again.",
    empty: "No log lines in this range.",
    emptySearch: "No log lines in this range match this search.",
    searchHelp:
      "Words search only the message of a line. Filters for the rest: %{fields}. Example: %{example}",
    searchRequests: "To search requests by path or status, choose %{type}.",
    invalidSearch:
      "This search is not valid. Check the text after each colon and between slashes.",
    updating: "Updating results…",
    skipped: "Too many lines arrived while paused. Only the newest are shown.",
    type: {
      all: "All",
      app: "App",
      build: "Build",
      predeploy: "Pre-deploy",
      request: "Request",
    },
    phase: {
      idle: "Log tail stopped",
      catching_up: "Loading recent logs…",
      connecting: "Connecting to live logs…",
      live: "Live",
      reconnecting: "Reconnecting to live logs…",
      polling: "Refreshes every few seconds",
      error: "Log tail unavailable",
    },
  },
  common: {
    back: "Go back",

    cancel: "Cancel",
    notFoundTitle: "This screen does not exist",
    crashTitle: "This screen stopped working",
    crashBody: "The error is in the app, not in your services. Try again.",
    backToStatus: "Back to Status",
    seeAll: "See all",
    olderNotLoaded: "Older entries could not be loaded.",
    notEnoughChartData: "Not enough data",
  },
};
