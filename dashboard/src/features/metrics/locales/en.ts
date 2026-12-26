import type { TranslationEntry } from "@/i18n";

const enMetrics: Record<string, TranslationEntry> = {
  "metrics.cpuCores": {
    message: "{value} cores",
    description:
      "A CPU amount in cores (a limit or the latest usage); value is a decimal such as 0.100 (w4/566)",
  },
  "metrics.eventsTitle": {
    message: "Event timeline",
    description:
      "Metrics-page timeline of service events in the selected range",
  },
  "metrics.eventsFilterLabel": {
    message: "Filter events",
    description: "Accessible label for the Metrics event category filter",
  },
  "metrics.eventsFilterAll": {
    message: "All events",
    description: "All event categories",
  },
  "metrics.eventsLoading": {
    message: "Loading events…",
    description: "Event timeline loading state",
  },
  "metrics.eventsError": {
    message: "Couldn't load events.",
    description: "Event timeline error state",
  },
  "metrics.eventsEmptyTitle": {
    message: "No events",
    description: "Event timeline empty-state title",
  },
  "metrics.eventsChanged": {
    message: "Service changed",
    description: "Fallback event timeline label",
  },
  "metrics.eventMarkersLabel": {
    message: "Service events",
    description: "Accessible label for the event-marker strip above a chart",
  },
  "metrics.eventMarkerCluster_one": {
    message: "{count} event",
    description:
      "Accessible label for a clustered chart event marker (count badge, singular)",
  },
  "metrics.eventMarkerCluster_other": {
    message: "{count} events",
    description:
      "Accessible label for a clustered chart event marker (count badge, plural)",
  },
  "metrics.eventMarkerClusterHint_one": {
    message: "Click to view {count} event",
    description:
      "Footer line of a chart event cluster's hover tooltip on a page whose charts zoom: clicking the count badge zooms to the cluster's events (Render's wording, w37/m925)",
  },
  "metrics.eventMarkerClusterHint_other": {
    message: "Click to view {count} events",
    description:
      "Footer line of a chart event cluster's hover tooltip on a page whose charts zoom: clicking the count badge zooms to the cluster's events (Render's wording, w37/m925)",
  },
  "metrics.eventMarkerClusterZoom_one": {
    message: "Zoom to {count} event",
    description:
      "Accessible label for a chart event cluster's count badge that zooms the page's time range to the cluster's events (w37/m925)",
  },
  "metrics.eventMarkerClusterZoom_other": {
    message: "Zoom to {count} events",
    description:
      "Accessible label for a chart event cluster's count badge that zooms the page's time range to the cluster's events (w37/m925)",
  },
  "metrics.lineChartLabel_one": {
    message: "Line chart with {count} data point",
    description:
      "Accessible name of a metrics line chart; count is the number of distinct sample times (singular)",
  },
  "metrics.lineChartLabel_other": {
    message: "Line chart with {count} data points",
    description:
      "Accessible name of a metrics line chart; count is the number of distinct sample times (plural)",
  },
  "metrics.chartClickToFilter": {
    message: "Click to filter",
    description:
      "Tooltip hint for a request series that applies a filter when clicked",
  },
  "metrics.barChartLabel_one": {
    message: "Bar chart with {count} data point",
    description:
      "Accessible name of a metrics bar chart; count is the number of time buckets (singular)",
  },
  "metrics.barChartLabel_other": {
    message: "Bar chart with {count} data points",
    description:
      "Accessible name of a metrics bar chart; count is the number of time buckets (plural)",
  },
  "metrics.barValueAt": {
    message: "{value} at {time}",
    description:
      "Accessible name of one focusable bar: its formatted value (e.g. 42 or 1.2K) and its local sample time",
  },
  "metrics.chartEmptyRange.30m": {
    message: "No data captured in the last 30 min",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.1h": {
    message: "No data captured in the last hour",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.4h": {
    message: "No data captured in the last 4 hours",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.12h": {
    message: "No data captured in the last 12 hours",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.24h": {
    message: "No data captured in the last 24 hours",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.2d": {
    message: "No data captured in the last 2 days",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.7d": {
    message: "No data captured in the last 7 days",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.14d": {
    message: "No data captured in the last 14 days",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.30d": {
    message: "No data captured in the last 30 days",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.chartEmptyRange.custom": {
    message: "No data captured {range}",
    description:
      "Empty service or cron Metrics chart for the selected time range",
  },
  "metrics.resetZoom": {
    message: "Reset zoom",
    description:
      "Button on a Recent Metrics card while a drag zooms it: returns the card to its 48 hours (Render's wording, w37/005)",
  },
  "metrics.chartEmpty": {
    message: "No data in range",
    description:
      "Default empty state of a metrics chart when the settled query returned no samples in the selected time range",
  },
  "metrics.eventMarkerHint": {
    message: "Click to view event details",
    description:
      "Footer line of a single chart event badge's tooltip on a page whose badges select their event: a click opens the event in the event timeline (Render's wording, w37/006)",
  },
  "metrics.eventMarkerDeselectHint": {
    message: "Click to deselect",
    description:
      "Footer line of the selected chart event badge's tooltip: a second click deselects the event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineBack": {
    message: "Return to overview",
    description:
      "Accessible label of the event timeline's back button while it shows one event: returns to the list of events (Render's wording, w37/006)",
  },
  "metrics.eventTimelinePrevious": {
    message: "Previous",
    description:
      "Event timeline button while it shows one event: shows the next older event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineNext": {
    message: "Next",
    description:
      "Event timeline button while it shows one event: shows the next newer event (Render's wording, w37/006)",
  },
  "metrics.eventTimelineViewDeployLogs": {
    message: "View deploy logs",
    description:
      "Event timeline action on a deploy's event: opens the deploy's page with its logs in a new tab (Render's wording, w37/006)",
  },
  "metrics.eventDeployStarted": {
    message: "Deploy started",
    description: "Chart event-marker label: a deploy began",
  },
  "metrics.eventDeployStartedFor": {
    message: "Deploy started for {commit}",
    description:
      "Chart event-marker label, Render's `P`: a deploy began, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployLiveFor": {
    message: "Deploy live for {commit}",
    description:
      "Chart event-marker label, Render's `P`: a deploy went live, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployLive": {
    message: "Deploy live",
    description: "Chart event-marker label: a deploy went live (no commit id)",
  },
  "metrics.eventDeployFailedFor": {
    message: "Deploy failed for {commit}",
    description:
      "Chart event-marker label, Render's `P`: a deploy failed, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployFailed": {
    message: "Deploy failed",
    description: "Chart event-marker label: a deploy failed",
  },
  "metrics.eventDeployCanceledFor": {
    message: "Deploy canceled for {commit}",
    description:
      "Chart event-marker label, Render's `P`: a deploy was canceled, with its short commit SHA or image digest (w37/033)",
  },
  "metrics.eventDeployCanceled": {
    message: "Deploy canceled",
    description: "Chart event-marker label: a deploy was canceled",
  },
  "metrics.eventDeployEnded": {
    message: "Deploy ended",
    description:
      "Chart event-marker label: a deploy finished with an unrecognized status",
  },
  "metrics.eventServerFailedFor": {
    message: "Instance failed: {instance}",
    description:
      "Chart event-marker label, Render's `P`: an instance failed, naming its last five instance-id characters (w37/033)",
  },
  "metrics.eventCommitIgnoredFor": {
    message: "Deploy skipped for {commit}",
    description:
      "Chart event-marker label, Render's `P`: a commit was ignored, with its short commit SHA (w37/033)",
  },
  "metrics.eventMaintenanceModeEnabled": {
    message: "Maintenance mode enabled",
    description:
      "Chart event-marker label and Events row title, Render's `P`: maintenance mode was turned on (w37/033, w3-routine/254)",
  },
  "metrics.eventMaintenanceModeDisabled": {
    message: "Maintenance mode disabled",
    description:
      "Chart event-marker label and Events row title, Render's `P`: maintenance mode was turned off (w37/033, w3-routine/254)",
  },
  "metrics.eventInitialDeployHookSucceeded": {
    message: "Initial deploy hook succeeded",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook succeeded (w37/033)",
  },
  "metrics.eventInitialDeployHookFailed": {
    message: "Initial deploy hook failed",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook failed (w37/033)",
  },
  "metrics.eventInitialDeployHookCanceled": {
    message: "Initial deploy hook canceled",
    description:
      "Chart event-marker label, Render's `P`: the initial deploy hook was canceled (w37/033)",
  },
  "metrics.eventBuildStarted": {
    message: "Build started",
    description: "Chart event-marker label: an image build began",
  },
  "metrics.eventBuildEnded": {
    message: "Build ended",
    description: "Chart event-marker label: an image build finished",
  },
  "metrics.eventPreDeployStarted": {
    message: "Pre-deploy started",
    description: "Chart event-marker label: the pre-deploy command began",
  },
  "metrics.eventPreDeployEnded": {
    message: "Pre-deploy ended",
    description: "Chart event-marker label: the pre-deploy command finished",
  },
  "metrics.eventJobRunEnded": {
    message: "Job ended",
    description: "Chart event-marker label: a one-off job finished",
  },
  "metrics.eventBranchDeleted": {
    message: "Branch deleted",
    description: "Chart event-marker label: the tracked Git branch was deleted",
  },
  "metrics.eventServerRestarted": {
    message: "Server restarted",
    description: "Chart event-marker label: the service was restarted",
  },
  "metrics.eventSuspendedByYou": {
    message: "Suspended by you",
    description:
      "Chart event-marker label, Render's: the viewer suspended the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventSuspendedByTeamMember": {
    message: "Suspended by team member",
    description:
      "Chart event-marker label, Render's: another member suspended the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventSuspendedByPlatform": {
    message: "Suspended by bex",
    description:
      'Chart event-marker label: the platform suspended the service or database (Render\'s "Suspended by Render", w37/m1013, w37/032)',
  },
  "metrics.eventResumedByYou": {
    message: "Resumed by you",
    description:
      "Chart event-marker label, Render's: the viewer resumed the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventResumedByTeamMember": {
    message: "Resumed by team member",
    description:
      "Chart event-marker label, Render's: another member resumed the service or database (w37/m1013, w37/032)",
  },
  "metrics.eventResumedByPlatform": {
    message: "Resumed by bex",
    description:
      'Chart event-marker label: the platform lifted its suspension of the service or database (Render\'s "Resumed by Render", w37/m1013, w37/032)',
  },
  "metrics.eventManuallyScaledInstances": {
    message: "Manually scaled instances",
    description:
      "Chart event-marker label, Render's `P`: manual scaling changed the instance count (w37/033)",
  },
  "metrics.eventAutoscalingStarted": {
    message: "Autoscaling started",
    description:
      "Chart event-marker label: autoscaling began (no instance counts)",
  },
  "metrics.eventAutoscalingStartingUp": {
    message: "Autoscaler starting to scale up",
    description:
      "Chart event-marker label, Render's `P`: autoscaler began scaling up (w37/033)",
  },
  "metrics.eventAutoscalingStartingDown": {
    message: "Autoscaler starting to scale down",
    description:
      "Chart event-marker label, Render's `P`: autoscaler began scaling down (w37/033)",
  },
  "metrics.eventAutoscalingEnded": {
    message: "Autoscaling ended",
    description:
      "Chart event-marker label: autoscaling finished (no instance counts)",
  },
  "metrics.eventAutoscalingScaledUp": {
    message: "Autoscaler scaled up",
    description:
      "Chart event-marker label, Render's `P`: autoscaler finished scaling up (w37/033)",
  },
  "metrics.eventAutoscalingScaledDown": {
    message: "Autoscaler scaled down",
    description:
      "Chart event-marker label, Render's `P`: autoscaler finished scaling down (w37/033)",
  },
  "metrics.eventAutoscalingChanged": {
    message: "Autoscaling config changed",
    description: "Chart event-marker label: autoscaling settings changed",
  },
  "metrics.eventAutoscalingDisabled": {
    message: "Autoscaling disabled",
    description:
      "Chart event-marker label, Render's `P`: autoscaling was turned off (w37/033)",
  },
  "metrics.eventPlanChanged": {
    message: "Instance type changed",
    description: "Chart event-marker label: the service's plan changed",
  },
  "metrics.databaseEventMarkersLabel": {
    message: "Database events",
    description:
      "Accessible label for the event-marker strip above a Postgres's chart (w37/m969)",
  },
  "metrics.eventDatabaseCreated": {
    message: "Database created",
    description:
      "Postgres chart event-marker label, Render's: the database was created (w37/m969)",
  },
  "metrics.eventDatabaseAvailable": {
    message: "Database available",
    description:
      "Postgres chart event-marker label, Render's: the database became available (w37/m969)",
  },
  "metrics.eventDatabaseUnavailable": {
    message: "Database unavailable",
    description:
      "Postgres chart event-marker label, Render's: the database became unavailable (w37/m969)",
  },
  "metrics.eventDatabaseUnavailableOom": {
    message: "Database unavailable (OOM)",
    description:
      "Postgres chart event-marker label, Render's: the database became unavailable because it ran out of memory (w37/m969)",
  },
  "metrics.eventDatabaseRestarted": {
    message: "Database restarted",
    description:
      "Postgres chart event-marker label, Render's: the database was restarted (w37/m969)",
  },
  "metrics.eventDatabaseBackupStarted": {
    message: "Backup started",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) started (w37/m969)",
  },
  "metrics.eventDatabaseBackupCompleted": {
    message: "Backup completed",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) completed (w37/m969)",
  },
  "metrics.eventDatabaseBackupFailed": {
    message: "Backup failed",
    description:
      "Postgres chart event-marker label, Render's: a backup (export) failed (w37/m969)",
  },
  "metrics.eventDatabaseRestored": {
    message: "Database restored",
    description:
      "Postgres chart event-marker label, Render's: a restore into the database succeeded (w37/m969)",
  },
  "metrics.eventDatabaseRestoreFailed": {
    message: "Database restore failed",
    description:
      "Postgres chart event-marker label, Render's: a restore into the database failed (w37/m969)",
  },
  "metrics.eventDatabaseWalArchiveFailed": {
    message: "Database WAL archive failed",
    description:
      "Postgres chart event-marker label, Render's: WAL stopped reaching the archive (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointStarted": {
    message: "PITR checkpoint started",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint (base backup) started (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointCompleted": {
    message: "PITR checkpoint completed",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint completed (w37/m969)",
  },
  "metrics.eventDatabasePitrCheckpointFailed": {
    message: "PITR checkpoint failed",
    description:
      "Postgres chart event-marker label, Render's: a point-in-time-recovery checkpoint failed (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeStarted": {
    message: "Database upgrade started",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade started (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeSucceeded": {
    message: "Database upgrade succeeded",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade succeeded (w37/m969)",
  },
  "metrics.eventDatabaseUpgradeFailed": {
    message: "Database upgrade failed",
    description:
      "Postgres chart event-marker label, Render's: a major-version upgrade failed (w37/m969)",
  },
  "metrics.eventDatabaseHaStatusChanged": {
    message: "HA status changed",
    description:
      "Postgres chart event-marker label, Render's: high availability was turned on or off (w37/m969)",
  },
  "metrics.eventDatabaseFailoverStarted": {
    message: "HA failover started",
    description:
      "Postgres chart event-marker label, Render's: an HA failover started, no new primary yet (w37/m969)",
  },
  "metrics.eventDatabaseFailoverCompleted": {
    message: "HA failover completed",
    description:
      "Postgres chart event-marker label, Render's: an HA failover completed, a standby became the primary (w37/m969)",
  },
  "metrics.eventDatabaseReadReplicasChanged": {
    message: "Read replicas changed",
    description:
      "Postgres chart event-marker label, Render's: the read replicas were changed (w37/m969)",
  },
  "metrics.eventDatabaseReadReplicaStale": {
    message: "Database read replica stale",
    description:
      "Postgres chart event-marker label, Render's: a read replica stopped syncing with its primary (w37/m969)",
  },
  "metrics.eventDatabasePlanChanged": {
    message: "Database plan changed",
    description:
      "Postgres chart event-marker label, Render's: the database's plan changed (w37/m969)",
  },
  "metrics.eventDatabaseDiskSizeChanged": {
    message: "Disk size changed",
    description:
      "Postgres chart event-marker label, Render's: the database's disk was resized (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingEnabled": {
    message: "Database disk autoscaling enabled",
    description:
      "Postgres chart event-marker label, Render's: disk autoscaling was turned on (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingDisabled": {
    message: "Database disk autoscaling disabled",
    description:
      "Postgres chart event-marker label, Render's: disk autoscaling was turned off (w37/m969)",
  },
  "metrics.eventDatabaseDiskAutoscalingChanged": {
    message: "Disk autoscaling changed",
    description:
      "Postgres chart event-marker label, Render's events-picker name: disk autoscaling was turned on or off, an event that did not record which (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolEnabled": {
    message: "Database connection pool enabled",
    description:
      "Postgres chart event-marker label, Render's: the connection pool was turned on (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolDisabled": {
    message: "Database connection pool disabled",
    description:
      "Postgres chart event-marker label, Render's: the connection pool was turned off (w37/m969)",
  },
  "metrics.eventDatabaseConnectionPoolToggled": {
    message: "Connection pool toggled",
    description:
      "Postgres chart event-marker label, Render's events-picker name: the connection pool was turned on or off, an event that did not record which (w37/m969)",
  },
  "metrics.eventDatabaseCredentialsCreated": {
    message: "Database credentials created",
    description:
      "Postgres chart event-marker label, Render's: database credentials were created (w37/m969)",
  },
  "metrics.eventDatabaseCredentialsDeleted": {
    message: "Database credentials deleted",
    description:
      "Postgres chart event-marker label, Render's: database credentials were deleted (w37/m969)",
  },
  "metrics.eventDatabaseChanged": {
    message: "Database changed",
    description:
      "Postgres chart event-marker fallback label for an event without a type (w37/m969)",
  },
  "metrics.networkTitle": {
    message: "Network Metrics",
    description: "Network metrics card title",
  },
  "metrics.networkDescription": {
    message: "Aggregated across all instances",
    description: "Network metrics card description",
  },
  "metrics.totalRequests": {
    message: "Total Requests",
    description: "Network metrics chart section title",
  },
  "metrics.totalRequestsSeries": {
    message: "Total requests",
    description:
      "Name of an ungrouped Total Requests series in its tooltip and in the legend under its bars, as Render names it (w2/100)",
  },
  "metrics.responseTimes": {
    message: "Response Times",
    description: "Network metrics chart section title",
  },
  "metrics.percentile": {
    message: "Percentile",
    description: "Response Times section control label",
  },
  "metrics.percentileAll": {
    message: "All",
    description:
      "Percentile dropdown option that overlays p50/p75/p90/p99 on one chart",
  },
  "metrics.requestsCount_one": {
    message: "{formatted} request",
    description:
      "Aggregate request count beside the Total Requests section title (singular; {formatted} is the locale-formatted count)",
  },
  "metrics.requestsCount_other": {
    message: "{formatted} requests",
    description:
      "Aggregate request count beside the Total Requests section title (plural; {formatted} is the locale-formatted count)",
  },
  "metrics.bandwidthResolution": {
    message: "This graph's resolution is fixed at one data point per hour.",
    description: "Resolution note below the Outbound Bandwidth chart",
  },
  "metrics.outboundBandwidth": {
    message: "Outbound Bandwidth",
    description: "Network metrics chart section title",
  },
  "metrics.trafficSourceHttp": {
    message: "HTTP Responses",
    description:
      "Outbound Bandwidth line and Usage this month row for HTTP responses to visitors, Render's traffic type http (w6/m868)",
  },
  "metrics.trafficSourceWebsocket": {
    message: "WebSocket Responses",
    description:
      "Outbound Bandwidth line for WebSocket responses, Render's traffic type websocket (w6/m868)",
  },
  "metrics.trafficSourceNat": {
    message: "Service-Initiated",
    description:
      "Outbound Bandwidth line and Usage this month row for traffic the service starts itself to the internet (and all of a Postgres's or Key Value's), Render's traffic type nat (w6/m868)",
  },
  "metrics.trafficSourcePrivateLink": {
    message: "Service-Initiated (Private Link)",
    description:
      "Usage this month row for traffic over a private link, Render's traffic type privatelink; bex has none, so it reads 0 (w6/m868)",
  },
  "metrics.usageThisMonth": {
    message: "Usage this month",
    description:
      "Title of the box under the Outbound Bandwidth chart; the month's total sits beside it and each traffic type's figure under it (w6/m868)",
  },
  "metrics.usageWebsocket": {
    message: "Websocket Responses",
    description:
      "Usage this month row for WebSocket responses; Render spells it Websocket here and WebSocket on the chart (w6/m868)",
  },
  "metrics.monthToDateBandwidthError": {
    message: "Couldn't load this month's bandwidth — try refreshing",
    description:
      "Month-to-date bandwidth footer when the query failed with no value — distinct from a known zero and from the chart's bandwidthError (w4/090)",
  },
  "metrics.bandwidthDegraded": {
    message: "Partial data",
    description:
      "Badge on the Outbound Bandwidth chart when an egress source's health check failed inside the window (w1/m50)",
  },
  "metrics.bandwidthDegradedDetail": {
    message:
      "Bandwidth may be undercounted for part of this window. Affected sources: {sources}.",
    description:
      "Tooltip expanding the Partial data badge; {sources} is a comma-separated list of source names, such as metrics.trafficSourceHttp",
  },
  "metrics.bandwidthError": {
    message: "Couldn't load bandwidth — try refreshing",
    description:
      "Bandwidth chart body when the query itself failed (network/server error, not an empty window)",
  },
  "metrics.sourceNotConfigured": {
    message: "Metrics source not configured",
    description: "Shown when bex-api reports no metrics backend is wired up",
  },
  "metrics.chartError": {
    message: "Couldn't load this metric",
    description:
      "Shown when a metrics query fails with a real error (not a 503/no-data) — distinct from the empty 'No data in range' state (w9/m86)",
  },
  "metrics.chartThrottled": {
    message: "Catching up — traffic was briefly limited",
    description:
      "Cold-load state when a metrics read was shed (RATE_LIMITED / AUTH_OVERLOADED) with no cached series — transient, not 'metrics unavailable' (w4/m100)",
  },
  "metrics.refreshStale": {
    message: "Couldn't refresh. Showing the last loaded data.",
    description:
      "Notice over a Metrics chart or the event timeline when a live refresh failed and the data already loaded stays on screen (w39/m2)",
  },
  "metrics.chartStaleThrottled": {
    message: "Showing cached data — refreshing after a brief limit",
    description:
      "Warm-cache banner when a metrics refetch was throttled; cached series remain visible but must not read as current (w4/m100)",
  },
  "metrics.applicationTitle": {
    message: "Application Metrics",
    description: "Application metrics card title",
  },
  "metrics.freeUpgradeNotice": {
    message:
      "Upgrade to any paid compute plan to view {link} like memory and CPU usage.",
    description:
      "Banner on a Free service's greyed Application Metrics card (Render's words, w4/m728); {link} is a link whose text is metrics.freeUpgradeNoticeLink, to bex's metrics docs",
  },
  "metrics.freeUpgradeNoticeLink": {
    message: "application metrics",
    description:
      "Link text inside metrics.freeUpgradeNotice, opening bex's metrics docs (Render's words, w4/m728)",
  },
  "metrics.freeUpgradeAction": {
    message: "Upgrade",
    description:
      "Button on a Free service's Application Metrics banner that opens its Compute page (Render's words, w4/m728)",
  },
  "metrics.streamPrompt": {
    message: "Want to stream your metrics to another observability tool?",
    description:
      "Metrics pages of services, cron jobs, Postgres and Key Value (w6/m1100, Render's words): the dismissible banner above the charts and the centred line under them",
  },
  "metrics.streamPromptAction": {
    message: "Visit Integrations",
    description:
      "Metrics pages (w6/m1100, Render's words): link after metrics.streamPrompt to the Observability page's Metrics Stream section (Render's Integrations)",
  },
  "metrics.streamPromptDismiss": {
    message: "Dismiss",
    description:
      "Metrics pages (w6/m1100): accessible label of the button that hides the metrics.streamPrompt banner on every Metrics page in this browser",
  },
  "metrics.freeUpgradeBadge": {
    message: "Paid",
    description:
      "Badge on a Free service's Application Metrics banner: the metrics need a paid compute plan (Render's PAID badge, w4/m728)",
  },
  "metrics.freeKeyValueNoDisk": {
    message: "Free Key Value instances do not persist data to disk",
    description:
      "Empty-chart message in place of Disk Activity for an in-memory Free Key Value instance (Render's words, w5/m855)",
  },
  "metrics.freeKeyValueDiskUpgradeNotice": {
    message: "Upgrade to a paid compute plan to unlock this feature.",
    description:
      "Paywall footer message beneath an in-memory Free Key Value's Disk Activity section, beside the Paid badge and Upgrade button (Render's words, w5/m855)",
  },
  "metrics.limitLink": {
    message: "Limit",
    description:
      "Link to the Compute page on the Memory/CPU chart headers, followed by the limit value when configured",
  },
  "metrics.manageScaling": {
    message: "Manage scaling",
    description:
      "Link to the Compute page's Manual Scaling section on the Total Instances chart header",
  },
  "metrics.noLimitConfigured": {
    message: "No limit configured — percentage is undefined",
    description:
      "Shown instead of a percentage chart when the App's pods declare no resource limit",
  },
  "metrics.limitsVary": {
    message: "Limits vary",
    description:
      "Memory/CPU chart header annotation when the selected replicas declare different limits — each replica is percentized against its own limit, so no single limit value applies",
  },
  "metrics.percentageUnavailable": {
    message: "Percentages unavailable — no trustworthy limit for this window",
    description:
      "Shown instead of a percentage chart when usage samples exist but every denominator was missing, zero, or otherwise untrustworthy (deleted pods, predated limit history, a mid-window rollout gap) — distinct from no usage samples or a source failure",
  },
  "metrics.targetLabel": {
    message: "Target {value}",
    description:
      "Autoscale-target annotation on the Memory/CPU chart headers (percentage mode only), e.g. 'Target 70%'",
  },
  "metrics.diskTitle": {
    message: "Disk",
    description: "Datastore metrics panel: disk usage chart section title",
  },
  "metrics.diskCapacityLabel": {
    message: "Capacity {value}",
    description:
      "Disk usage chart header annotation showing the datastore's billed/provisioned disk size",
  },
  "metrics.connectionsTitle": {
    message: "Active Connections",
    description:
      "Datastore metrics panel: active-connections chart section title (Postgres client connections; Key Value connected clients), as Render titles both",
  },
  "metrics.memoryTitle": {
    message: "Memory",
    description:
      "Datastore metrics panel: memory chart section title (Postgres container memory; Key Value used memory)",
  },
  "metrics.datastoreCpuTitle": {
    message: "CPU",
    description: "Datastore metrics panel: CPU usage chart section title",
  },
  "metrics.datastoreLimitLabel": {
    message: "Limit {value}",
    description:
      "Datastore CPU/memory/connections chart header annotation showing the instance's configured limit (a Key Value's connection limit is its plan's)",
  },
  "metrics.replicationReplayLine": {
    message: "{replica} replay lag",
    description: "Replica replay lag tooltip",
  },
  "metrics.replicationApplyLine": {
    message: "{replica} apply lag",
    description: "Replica apply lag tooltip",
  },
  "metrics.replicationLagApplyHint": {
    message:
      "Apply lag can indicate that queries on a replica are delaying replication.",
    description: "Replication Lag chart explanation",
  },
  "metrics.replicationSlotLagTitle": {
    message: "Replication Slot Lag",
    description: "Title of the Postgres replication slot lag chart",
  },
  "metrics.replicationSlotLagDescription": {
    message:
      "WAL bytes that each logical replication client has yet to confirm. A steady increase can indicate a stalled or disconnected client.",
    description: "Explains lag for logical replication slots",
  },
  "metrics.replicationSlotRetainedWalTitle": {
    message: "Replication Slot Retained WAL",
    description: "Title of the Postgres replication slot retained WAL chart",
  },
  "metrics.replicationSlotRetainedWalDescription": {
    message:
      "WAL bytes kept on disk for each logical replication slot. A slot can become invalid if it exceeds its WAL limit.",
    description: "Explains retained WAL for logical replication slots",
  },
  "metrics.noLogicalReplicationSlots": {
    message: "No logical replication slots.",
    description: "Empty state on the logical replication slot charts",
  },
  "metrics.transactionExhaustionTitle": {
    message: "Transaction Exhaustion",
    description: "Title of the Postgres transaction exhaustion chart",
  },
  "metrics.transactionExhaustionDescription": {
    message:
      "How close Postgres is to transaction ID wraparound. Postgres freezes old rows to reclaim IDs. Forced vacuum starts at 10% by default, and writes stop at 100%.",
    description: "Explains the exhaustion percentage and its effect on writes",
  },
  "metrics.forcedVacuum": {
    message: "Forced vacuum",
    description: "Name of the forced vacuum threshold series",
  },
  "metrics.forcedVacuumValue": {
    message: "Forced vacuum {value}",
    description: "Exhaustion chart subtitle, with a localized percentage",
  },
  "metrics.databaseSizeTitle": {
    message: "Database Size",
    description: "Title of the Postgres database size chart",
  },
  "metrics.databaseIndexesLine": {
    message: "{database} indexes",
    description: "Tooltip label for a database's index-size series",
  },
  "metrics.databaseChartPicker": {
    message: "Charts",
    description: "Button to pick the visible Postgres metrics charts",
  },
  "metrics.databaseChartSearch": {
    message: "Search charts",
    description: "Search field in the Postgres chart picker",
  },
  "metrics.databaseChartSearchEmpty": {
    message: "No matching charts.",
    description: "Shown when no chart matches the search",
  },
  "metrics.replicationLagTitle": {
    message: "Replication Lag",
    description:
      "Datastore metrics panel: Postgres replication-lag chart section title",
  },
  "metrics.diskActivityTitle": {
    message: "Disk Activity",
    description:
      "Datastore metrics panel: Render's Disk Activity chart title — bytes read from and written to the data volume per bucket (Postgres, Key Value, a service's disk; w7/m430)",
  },
  "metrics.diskOperationsTitle": {
    message: "Disk Operations",
    description:
      "Datastore metrics panel: Render's Disk Operations chart title — read and write operations on the data volume per bucket (Postgres, a service's disk; w7/m430)",
  },
  "metrics.networkActivityTitle": {
    message: "Network Activity",
    description:
      "Datastore metrics panel: Render's Network Activity chart title — bytes a Postgres read from and wrote to the network per bucket (w7/m430)",
  },
  "metrics.transactionVolumeTitle": {
    message: "Transaction Volume",
    description:
      "Datastore metrics panel: Render's Transaction Volume chart title — transactions a Postgres executed per bucket (w7/m430)",
  },
  "metrics.lockDelayedQueriesTitle": {
    message: "Lock-Delayed Queries",
    description:
      "Datastore metrics panel: Render's Lock-Delayed Queries chart title — completed queries that waited a second or more on a lock (w7/m430)",
  },
  "metrics.queriesDelayedSeries": {
    message: "Queries delayed",
    description:
      "Name of the Lock-Delayed Queries series (queries a lock delayed) in its tooltip and in the legend under its bars, as Render names it (w2/100)",
  },
  "metrics.totalTimeDelayedSeries": {
    message: "Total time delayed (s)",
    description:
      "Name of the Lock-Delayed Queries series that adds up the seconds the delayed queries waited on a lock, in its tooltip and in the legend under its bars, as Render names it; (s) is the unit, seconds (w2/104)",
  },
  "metrics.legendShowMore": {
    message: "Show {count} more",
    description:
      "Link after the 25th entry of a bar chart's legend, as Render's: shows the rest; count is how many are hidden (w2/103)",
  },
  "metrics.legendShowLess": {
    message: "Show less",
    description:
      "Link at the end of an opened bar chart legend of more than 25 entries, as Render's: hides all but the first 25 again (w2/103)",
  },
  "metrics.readThroughput": {
    message: "Read throughput",
    description:
      "Name of the read series of Disk Activity and Network Activity (bytes read or received), as Render names it (w2/103)",
  },
  "metrics.writeThroughput": {
    message: "Write throughput",
    description:
      "Name of the write series of Disk Activity and Network Activity (bytes written or sent), as Render names it (w2/103)",
  },
  "metrics.readOperations": {
    message: "Read operations",
    description:
      "Name of the read series of Disk Operations in its tooltip and legend, as Render names it (w2/103)",
  },
  "metrics.writeOperations": {
    message: "Write operations",
    description:
      "Name of the write series of Disk Operations in its tooltip and legend, as Render names it (w2/103)",
  },
  "metrics.seriesInstanceLine": {
    message: "{instance} · {line}",
    description:
      "Name of a datastore chart's line when it has several instances: the instance id, then the line's name such as Working set or Read throughput (w6/m871, w2/103)",
  },
  "metrics.memoryWorkingSet": {
    message: "Working set",
    description:
      "Datastore Memory chart: Render's name for the working-set line (w6/m871)",
  },
  "metrics.memoryRss": {
    message: "Resident set size (RSS)",
    description:
      "Datastore Memory chart: Render's name for the resident-set line (w6/m871)",
  },
  "metrics.memoryPageCache": {
    message: "Page cache",
    description:
      "Datastore Memory chart: Render's name for the page-cache line (w6/m871)",
  },
  "metrics.lockDelayedStoreUnavailable": {
    message: "Lock-delayed queries need the log store",
    description:
      "Shown instead of the Lock-Delayed Queries chart on a deployment with no durable log store (503): the count comes from Postgres log lines",
  },
  "metrics.datastoreMetricsTitle": {
    message: "Metrics",
    description: "Database/Key Value detail page metrics panel card title",
  },
  "metrics.datastoreMetricsDescription": {
    message: "Live resource usage for this instance",
    description:
      "Database/Key Value detail page metrics panel card description",
  },
  "metrics.statusCode": {
    message: "Status Code",
    description: "Toolbar filter label for HTTP status code",
  },
  "metrics.statusCodeAll": {
    message: "All",
    description: "Status-code filter option meaning no filtering",
  },
  "metrics.host": {
    message: "Host",
    description: "Network-card filter label for the request Host",
  },
  "metrics.hostAll": {
    message: "All",
    description: "Host filter option meaning no filtering",
  },
  "metrics.path": {
    message: "Path",
    description: "Network-card filter label for the request Path",
  },
  "metrics.statusCodeSearch": {
    message: "Search status codes",
    description: "Placeholder of the Status Code filter's search box (w6/m870)",
  },
  "metrics.statusCodeMostCommon": {
    message: "Most common",
    description:
      "Caption over the Status Code filter's options, Render's (w6/m870)",
  },
  "metrics.hostSearch": {
    message: "Search hosts",
    description: "Placeholder of the Host filter's search box (w6/m870)",
  },
  "metrics.pathAll": {
    message: "All",
    description: "Path filter button value while no path is picked (w6/m870)",
  },
  "metrics.pathNoRecent": {
    message: "No recent searches",
    description:
      "What the Path filter's menu says with no recent or suggested path to list (w6/m870)",
  },
  "metrics.filterNoResults": {
    message: "No results",
    description:
      "A Network-card filter menu with nothing matching its search box (w6/m870)",
  },
  "metrics.filtersReset": {
    message: "Reset",
    description:
      "Button clearing the Status Code, Host and Path filters at once (w6/m870)",
  },
  "metrics.emptyNewServiceTitle": {
    message: "No activity to show",
    description:
      "A service Metrics chart with no data when the service was created under 30 minutes ago, Render's (w6/m870)",
  },
  "metrics.emptyNewServiceBody": {
    message: "New activity that matches your filters will appear here.",
    description: "Line under metrics.emptyNewServiceTitle (w6/m870)",
  },
  "metrics.emptySuspended": {
    message: "Metrics aren't available for suspended services",
    description:
      "A service Metrics chart with no data while the service is manually suspended, Render's (w6/m870)",
  },
  "metrics.hostPathStoreUnavailable": {
    message: "Host and Path filters and the Host breakdown need the log store",
    description:
      "Per-section state when a host/path-filtered or host-grouped request metric hits a deployment with no durable log store (503) — served from the request-log store (Loki), unavailable here",
  },
  "metrics.groupBy": {
    message: "Group by",
    description: "Total Requests chart control label",
  },
  "metrics.groupByAllRequests": {
    message: "All requests",
    description: "Group-by option: one aggregate series",
  },
  "metrics.groupByStatus": {
    message: "Status code",
    description: "Group-by option: one series per HTTP status code",
  },
  "metrics.groupByMethod": {
    message: "Method",
    description: "Group-by option: one series per HTTP method",
  },
  "metrics.groupByHost": {
    message: "Host",
    description: "Group-by option: one series per request host",
  },
  "metrics.memory": {
    message: "Memory",
    description: "Application metrics stat tile label",
  },
  "metrics.cpu": {
    message: "CPU",
    description: "Application metrics stat tile label",
  },
  "metrics.totalInstances": {
    message: "Total Instances",
    description: "Application metrics stat tile label",
  },
  "metrics.filterPercentage": {
    message: "Percentage",
    description: "Metrics filter tab: show values as a percentage",
  },
  "metrics.filterTotal": {
    message: "Total",
    description: "Metrics filter tab: show values as an absolute total",
  },
  "metrics.instanceFilter": {
    message: "Instances",
    description: "Application metrics instance multi-select label",
  },
  "metrics.instanceFilterAll": {
    message: "All",
    description:
      "Instances filter trigger's value when no instance is picked (every instance is shown)",
  },
  "metrics.instanceShowAll": {
    message: "Show all",
    description:
      "Explicit action that clears the retained instance selection back to all instances (w5/m91)",
  },
  "metrics.instanceUnavailableSuffix": {
    message: " (unavailable)",
    description:
      "Suffix appended to a retained instance option that is no longer in the window or discovery (w5/m91)",
  },
  "metrics.instancesUnavailable_one": {
    message: "{count} selected instance is unavailable in this window",
    description:
      "Note when one retained instance selection has no samples in the window (singular; w5/m91)",
  },
  "metrics.instancesUnavailable_other": {
    message: "{count} selected instances are unavailable in this window",
    description:
      "Note when retained instance selections have no samples in the window (plural; w5/m91)",
  },
  "metrics.noDataForSelection": {
    message: "No data for the selected instances in this range",
    description:
      "Empty-result copy when an explicit instance filter yields no samples — distinct from query errors (w5/m91)",
  },
  "metrics.aggregateFilter": {
    message: "Aggregation",
    description: "Application metrics replica aggregation control",
  },
  "metrics.aggregateRaw": {
    message: "Raw",
    description: "Show one series per selected instance",
  },
  "metrics.aggregateMin": {
    message: "Min",
    description: "Minimum across selected replicas at each timestamp",
  },
  "metrics.aggregateMax": {
    message: "Max",
    description: "Maximum across selected replicas at each timestamp",
  },
  "metrics.aggregateAvg": {
    message: "Avg",
    description: "Average across selected replicas at each timestamp",
  },
  "metrics.rangeLast30Minutes": {
    message: "Last 30 minutes",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLastHour": {
    message: "Last hour",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast4Hours": {
    message: "Last 4 hours",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast12Hours": {
    message: "Last 12 hours",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast24Hours": {
    message: "Last 24 hours",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast2Days": {
    message: "Last 2 days",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast7Days": {
    message: "Last 7 days",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast14Days": {
    message: "Last 14 days",
    description: "Metrics time-range filter option",
  },
  "metrics.rangeLast30Days": {
    message: "Last 30 days",
    description:
      "Metrics time-range filter option (w5/m56; Render plan-gates it)",
  },
  "metrics.rangeCustom": {
    message: "Custom…",
    description: "Time-range dropdown option that opens the start/end picker",
  },
  "metrics.rangeCustomEdit": {
    message: "Edit custom range",
    description:
      "Button beside the time-range dropdown that reopens the picker for the active custom range",
  },
  "metrics.rangeCustomTitle": {
    message: "Custom range",
    description: "Custom time-range picker dialog title",
  },
  "metrics.rangeCustomDescription": {
    message:
      "Choose an absolute start and end. Windows over 30 days aren't available.",
    description: "Custom time-range picker dialog description",
  },
  "metrics.rangeCustomStart": {
    message: "Start",
    description: "Custom range start datetime field label",
  },
  "metrics.rangeCustomEnd": {
    message: "End",
    description: "Custom range end datetime field label",
  },
  "metrics.rangeCustomApply": {
    message: "Apply",
    description: "Custom range apply button",
  },
  "metrics.rangeCustomCancel": {
    message: "Cancel",
    description: "Custom range cancel button",
  },
  "metrics.openInLogs": {
    message: "Open in logs",
    description:
      "Metrics pages (w4/818, Render's words): link in the Custom time range dialog of a service's, Postgres's or Key Value's Metrics, opening its Logs page on the same window in a new tab",
  },
  "metrics.rangeCustomErrorOrder": {
    message: "The end must be after the start.",
    description: "Custom range validation: end not after start",
  },
  "metrics.rangeCustomErrorTooLong": {
    message: "Choose a window of 30 days or less.",
    description: "Custom range validation: window exceeds the max query window",
  },
  "metrics.rangeCustomErrorTooEarly": {
    message: "The range must start on or after {date}.",
    description:
      "Custom range validation: the start is before the oldest instant the range may reach (e.g. a log plan's retention)",
  },
  "metrics.retentionWindow_one": {
    message: "Metrics are kept for {count} day on the {plan} plan.",
    description:
      "Metrics range picker hint: how many days the workspace plan keeps metrics (w7/m427, from bex-api metricsRetention)",
  },
  "metrics.retentionWindow_other": {
    message: "Metrics are kept for {count} days on the {plan} plan.",
    description:
      "Metrics range picker hint: how many days the workspace plan keeps metrics (w7/m427, from bex-api metricsRetention)",
  },
  "metrics.retentionUpgrade_one": {
    message: "The {plan} plan keeps {count} day.",
    description:
      "Metrics range picker hint: a plan that keeps metrics longer, and its days; one sentence per longer window (w7/m427)",
  },
  "metrics.retentionUpgrade_other": {
    message: "The {plan} plan keeps {count} days.",
    description:
      "Metrics range picker hint: a plan that keeps metrics longer, and its days; one sentence per longer window (w7/m427)",
  },
  "metrics.rangeLabel": {
    message: "Time range",
    description: "Accessible label for the time-range dropdown",
  },
  "metrics.latencyPlanRequired": {
    message:
      "Response latency metrics require the Pro plan or higher. This workspace is on Hobby.",
    description:
      "Response Times section on a Hobby workspace (PLAN_FEATURE_REQUIRED, w8/m138)",
  },
  "metrics.proPlanRequired": {
    message: "Requires a Pro plan or higher.",
    description:
      "Tooltip on the Metrics page's disabled Host and Path filters and Group by Host option below the Pro plan, Render's words (w37/m924); followed by the metrics.proPlanUpgrade link",
  },
  "metrics.proPlanUpgrade": {
    message: "Upgrade your plan",
    description:
      "Link after metrics.proPlanRequired in the tooltip of a Metrics control the plan does not include; opens the plan page (Render's words, w37/m924)",
  },
  "metrics.requestFiltersPlanRequired": {
    message:
      "Host and Path filters and the Host breakdown require the Pro plan or higher. This workspace is on Hobby.",
    description:
      "Total Requests section when bex-api refuses a host or path filter or the host breakdown below Pro (PLAN_FEATURE_REQUIRED requestFilters, w37/m924)",
  },
  "metrics.serviceMetricsTitle": {
    message: "Service Metrics",
    description:
      "A project's Service Metrics view type: New View's menu, a new view's name and its page title (w3/m508)",
  },
  "metrics.missingViewToast": {
    message: "Couldn't load that saved search. Showing default filters.",
    description:
      "Info toast on a Service Metrics page whose savedSearchId names no view it could load: the page opens on the default filters (Render's words, w2/086)",
  },
  "metrics.groupByResource": {
    message: "Resource",
    description:
      "Total Requests Group by option on a project Service Metrics view: one line per resource (Render's RESOURCE, w3/m508)",
  },
  "metrics.diskUsageTitle": {
    message: "Disk Usage",
    description:
      "The Disk Usage chart's title in Application Metrics and Postgres Metrics on the project Service Metrics page (w2/m853) and on a service's Metrics page with a disk (w6/m870), as Render titles it",
  },
  "metrics.postgresMetricsTitle": {
    message: "Postgres Metrics",
    description:
      "Project Service Metrics page: the Postgres section's title, as Render titles it (w2/m853)",
  },
  "metrics.keyValueMetricsTitle": {
    message: "Key Value Metrics",
    description:
      "Project Service Metrics page: the Key Value section's title, as Render titles it (w2/m853); Key Value is the product name",
  },
  "metrics.projectEnvironment": {
    message: "Environment",
    description:
      "Toolbar select on a project's Service Metrics page: the environment every chart reads (Render's Environment, w2/m854)",
  },
  "metrics.projectResourceType": {
    message: "Resource type",
    description:
      "Toolbar multi-select on a project's Service Metrics page: the resource types the sections read (Render's Resource type, w2/m854)",
  },
  "metrics.projectResourceTypeFilter": {
    message: "Filter",
    description:
      "Placeholder of the Filter box atop the Resource type menu on a project's Service Metrics page (Render's Filter, w2/090)",
  },
  "metrics.projectFilterAll": {
    message: "All",
    description:
      "Value of the Environment and Resource type controls when none is picked (Render's All, w2/m854)",
  },
  "metrics.projectAggregationNone": {
    message: "None",
    description:
      "Aggregation option on Application Metrics: each instance its own series (Render's None, w2/m854)",
  },
  "metrics.projectAggregationAverage": {
    message: "Average",
    description:
      "Aggregation option on Application Metrics: a resource's instances averaged (Render's Average, w2/m854)",
  },
  "metrics.projectNothingToChartTitle": {
    message: "Nothing to chart yet",
    description:
      "Project Service Metrics page for a project with no service, cron job or data store (Render's words, w2/m854)",
  },
  "metrics.projectNothingToChartBody": {
    message:
      "This project doesn't have any services, cron jobs, or data stores yet. Metrics will appear here once you add one.",
    description:
      "Body of the Nothing to chart yet state (Render's words, w2/m854)",
  },
  "metrics.projectNoMatchTitle": {
    message: "No resources match the filters",
    description:
      "Project Service Metrics page when the Resource type control keeps no section (Render's words, w2/m854)",
  },
  "metrics.projectNoMatchBody": {
    message:
      "This project doesn't have any resources of the selected types. Reset the filters to chart everything in the project.",
    description:
      "Body of the No resources match the filters state (Render's words, w2/m854)",
  },
  "metrics.projectNoMetricsTitle": {
    message: "No metrics yet",
    description:
      "Project Service Metrics page when every chart answered with no data (Render's words, w2/m854)",
  },
  "metrics.projectNoMetricsBody": {
    message:
      "None of this project's resources have reported metrics for the selected time range and filters. If everything was just created, data usually appears shortly after a resource starts running; otherwise, try resetting the filters below.",
    description:
      "Body of the No metrics yet state; its button resets the filters (Render's words, w2/m854)",
  },
  "metrics.projectBackToProject": {
    message: "Back to project",
    description:
      "Button back to the project's overview from an empty or refused Service Metrics page (Render's words, w2/m854)",
  },
  "metrics.projectResetFilters": {
    message: "Reset filters",
    description:
      "Button that returns the Service Metrics page's controls to their defaults (Render's words, w2/m854)",
  },
  "metrics.projectUnavailableTitle": {
    message: "Metrics aren't available for this project",
    description:
      "Title when a project's metrics are refused for too many resources (Render's words, w2/m854)",
  },
  "metrics.projectTooManyResourcesBody": {
    message:
      "This project has too many resources for metrics to cover in one view yet.",
    description:
      "Body when a project has more resources than one metrics read covers (Render's too_many_resources, w2/m854)",
  },
  "metrics.viewActionsFor": {
    message: "View actions for {instance}",
    description:
      "Tooltip hint at the bottom of a Memory or CPU chart when hovering an instance's series (w4/717; Render's 'View actions for <slug>')",
  },
  "metrics.instanceActionsMenu": {
    message: "Actions for instance {instance}",
    description:
      "Accessible name of the instance action card on Memory and CPU charts (w4/717)",
  },
  "metrics.filterToInstance": {
    message: "Filter to instance",
    description:
      "Chart instance menu item: filters the Application Metrics card to this instance (w4/717; Render's 'Filter to instance')",
  },
  "metrics.resetInstanceFilter": {
    message: "Reset instance filter",
    description:
      "Chart instance menu item: removes this instance from the card's Instances filter (w4/717; Render's 'Reset instance filter')",
  },
  "metrics.viewInstanceLogs": {
    message: "View instance logs",
    description:
      "Chart instance menu item: opens the service's Logs tab filtered to this instance in a new tab (w4/717; Render's 'View instance logs')",
  },
  "metrics.copyInstanceId": {
    message: "Copy instance ID",
    description:
      "Chart instance menu item: copies the instance's full ID to the clipboard (w4/717; Render's 'Copy instance ID')",
  },
  "metrics.instanceIdCopied": {
    message: "Copied instance ID",
    description:
      "Toast after Copy instance ID wrote the instance ID to the clipboard (w4/717)",
  },
  "metrics.instanceIdCopyFailed": {
    message: "Couldn't copy the instance ID",
    description: "Toast when the clipboard refused Copy instance ID (w4/717)",
  },
  "metrics.databaseEventGroup.databaseStatus": {
    message: "Database Status",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.backups": {
    message: "Backups",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.pitr": {
    message: "PITR",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007); PITR is point-in-time recovery",
  },
  "metrics.databaseEventGroup.upgrades": {
    message: "Upgrades",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.highAvailability": {
    message: "High Availability",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.maintenance": {
    message: "Maintenance",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventGroup.configuration": {
    message: "Configuration",
    description:
      "A Postgres's Metrics events picker group, Render's (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseAvailable": {
    message: "Database Available",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.SuspenderRemoved": {
    message: "Database Resumed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.SuspenderAdded": {
    message: "Database Suspended",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCreated": {
    message: "Database Created",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestarted": {
    message: "Database Restarted",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUnavailable": {
    message: "Database Unavailable",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupStarted": {
    message: "Backup Started",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupCompleted": {
    message: "Backup Completed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseBackupFailed": {
    message: "Backup Failed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestoreSucceeded": {
    message: "Restore Succeeded",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseRestoreFailed": {
    message: "Restore Failed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseWalArchiveFailed": {
    message: "WAL Archive Failed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointStarted": {
    message: "PITR Checkpoint Started",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointCompleted": {
    message: "PITR Checkpoint Completed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePitrCheckpointFailed": {
    message: "PITR Checkpoint Failed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeStarted": {
    message: "Upgrade Started",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeSucceeded": {
    message: "Upgrade Succeeded",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseUpgradeFailed": {
    message: "Upgrade Failed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseClusterLeaderChanged": {
    message: "HA Failover",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseHAStatusChanged": {
    message: "HA Status Changed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseReadReplicaStale": {
    message: "Read Replica Stale",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.ReadReplicasChanged": {
    message: "Read Replicas Changed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.MaintenanceStarted": {
    message: "Maintenance Started",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.MaintenanceEnded": {
    message: "Maintenance Ended",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseConnectionPoolChanged": {
    message: "Connection Pool Changed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseConnectionPoolEnabledChanged": {
    message: "Connection Pool Toggled",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCredentialsCreated": {
    message: "Credentials Created",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseCredentialsDeleted": {
    message: "Credentials Deleted",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseDiskAutoscalingEnabledChanged": {
    message: "Disk Autoscaling Changed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseDiskSizeGiBChanged": {
    message: "Disk Size Changed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabaseParameterOverridesChanged": {
    message: "Parameter Overrides Changed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.databaseEventType.DatabasePlanChanged": {
    message: "Plan Changed",
    description:
      "A Postgres's Metrics events picker type, Render's startCase'd label (w37/m1007)",
  },
  "metrics.eventsPicker": {
    message: "Events",
    description:
      "Metrics toolbar button opening the events picker, beside the count of picked event types (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerSearch": {
    message: "Search events",
    description:
      "Search box of the Metrics events picker (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerHideGroup": {
    message: "Hide {group} items",
    description:
      "Accessible label of the button collapsing a group of the Metrics events picker; group is the group's name (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerShowGroup": {
    message: "Show {group} items",
    description:
      "Accessible label of the button expanding a collapsed group of the Metrics events picker; group is the group's name (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerNoMatches": {
    message: "No matching results.",
    description:
      "The Metrics events picker when its search matches no event type (Render's wording, w37/m1007)",
  },
  "metrics.eventsPickerResetSearch": {
    message: "Reset search",
    description:
      "Link clearing the Metrics events picker's search when it matches nothing (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineShow": {
    message: "Show event timeline",
    description:
      "Tooltip and accessible label of the Metrics toolbar toggle while the event timeline is hidden (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineHide": {
    message: "Hide event timeline",
    description:
      "Tooltip and accessible label of the Metrics toolbar toggle while the event timeline shows (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineCollapse": {
    message: "Collapse timeline",
    description:
      "Accessible label of the button closing the event timeline's small-screen overlay (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.30m": {
    message: "It’s been quiet for last 30 min.",
    description:
      "The event timeline's empty state under No events, for the last 30 min range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.1h": {
    message: "It’s been quiet for last hour.",
    description:
      "The event timeline's empty state under No events, for the last hour range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.4h": {
    message: "It’s been quiet for last 4 hours.",
    description:
      "The event timeline's empty state under No events, for the last 4 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.12h": {
    message: "It’s been quiet for last 12 hours.",
    description:
      "The event timeline's empty state under No events, for the last 12 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.24h": {
    message: "It’s been quiet for last 24 hours.",
    description:
      "The event timeline's empty state under No events, for the last 24 hours range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.2d": {
    message: "It’s been quiet for last 2 days.",
    description:
      "The event timeline's empty state under No events, for the last 2 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.7d": {
    message: "It’s been quiet for last 7 days.",
    description:
      "The event timeline's empty state under No events, for the last 7 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.14d": {
    message: "It’s been quiet for last 14 days.",
    description:
      "The event timeline's empty state under No events, for the last 14 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.30d": {
    message: "It’s been quiet for last 30 days.",
    description:
      "The event timeline's empty state under No events, for the last 30 days range (Render's wording, with the range's label lowercased, w37/m1007)",
  },
  "metrics.eventTimelineQuiet.custom": {
    message: "It’s been quiet for this time range.",
    description:
      "The event timeline's empty state under No events, for a custom range (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineResetFilters": {
    message: "Reset filters",
    description:
      "Link under the event timeline's empty state while the events picker picks nothing: picks every event type again (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineOlderNotLoaded": {
    message: "Older events not loaded",
    description:
      "Event timeline title when the 2,000 loaded events hold none of the window's older part (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineLoadedFrom": {
    message: "Loaded events start at {time}.",
    description:
      "Event timeline line under Older events not loaded; time is the oldest loaded event's date and time (Render's wording, w37/m1007)",
  },
  "metrics.eventTimelineBeforeNotLoaded": {
    message: "Events before {time} aren’t loaded.",
    description:
      "Line closing an event timeline the 2,000-event cap cut short; time is the oldest loaded event's date and time (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailFrom": {
    message: "From",
    description:
      "Label of a selected database event's detail in the event timeline: the plan before the change (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailTo": {
    message: "To",
    description:
      "Label of a selected database event's detail in the event timeline: the plan after the change (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailUpdatePlan": {
    message: "Update compute plan",
    description:
      "Action on a selected plan change in the event timeline when the database is still on that plan: opens its plan page in a new tab (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailReason": {
    message: "Reason",
    description:
      "Label of a selected database event's detail in the event timeline: why it happened (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailDatabaseOom": {
    message: "The database ran out of memory.",
    description:
      "The Reason of a selected database outage the database's running out of memory caused (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailTrigger": {
    message: "Trigger",
    description:
      "Label of a selected database event's detail in the event timeline: who or what started it (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailRestartedByYou": {
    message: "Restarted by you",
    description:
      "The Trigger of a database restart the viewer made (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailRestartedBy": {
    message: "Restarted by {user}",
    description:
      "The Trigger of a database restart another member made; user is their email (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailStartedByYou": {
    message: "Started by you",
    description:
      "The Trigger of a database upgrade the viewer started (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailStartedBy": {
    message: "Started by {user}",
    description:
      "The Trigger of a database upgrade or backup another member started; user is their email (Render's wording, w37/m1007, w37/m1114)",
  },
  "metrics.eventDetailChangedByYou": {
    message: "Changed by you",
    description:
      "The Trigger of a database HA status change the viewer made (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailChangedBy": {
    message: "Changed by {user}",
    description:
      "The Trigger of a database HA status change another member made; user is their email (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailSystemTrigger": {
    message: "bex",
    description:
      "The Trigger of a system-initiated database HA status change (Render's 'Render' with bex for Render, w37/m1114)",
  },
  "metrics.eventDetailDuration": {
    message: "Duration",
    description:
      "Label of a selected backup or PITR checkpoint event's runtime detail in the event timeline (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailBackupRetriesExhausted": {
    message: "Failed on every retry",
    description:
      "Reason row on a failed backup or PITR checkpoint event whose retries were exhausted (Render's RETRIES_EXHAUSTED wording, w37/m1114)",
  },
  "metrics.eventDetailBackupTimedOut": {
    message: "Timed out",
    description:
      "Reason row on a failed backup or PITR checkpoint event that hit its deadline (Render's TIMED_OUT wording, w37/m1114)",
  },
  "metrics.eventDetailSourceDatabase": {
    message: "Source database",
    description:
      "Label of the source database link on a selected Database restored event (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailRestoredTo": {
    message: "Restored to",
    description:
      "Label of the point-in-time target timestamp on a selected Database restored event (Render's wording, w37/m1114)",
  },
  "metrics.eventDetailBilling": {
    message: "Billing",
    description:
      "The Trigger of a selected database suspension billing made (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailManuallySuspendedBy": {
    message: "Manually suspended by {user}",
    description:
      "The Trigger of a selected database suspension a member made; user is their email, the viewer's too (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailBillingSuspensionResolved": {
    message: "Billing Suspension Resolved",
    description:
      "The Trigger of a selected database resumption that ended a billing suspension (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailManuallyResumedBy": {
    message: "Manually resumed by {user}",
    description:
      "The Trigger of a selected database resumption a member made; user is their email, the viewer's too (Render's wording, w37/m1013)",
  },
  "metrics.eventDetailNewPrimary": {
    message: "New primary",
    description:
      "Label of a selected database event's detail in the event timeline: the instance a failover promoted (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailAbout": {
    message: "About",
    description:
      "Label of a selected database event's detail in the event timeline: a note on what it means (Render's wording, w37/m1007)",
  },
  "metrics.eventDetailWalArchiveFailed": {
    message:
      "bex couldn't archive write-ahead log (WAL) files after this time. Point-in-time recovery might not reach a later time.",
    description:
      "The About of a selected WAL archive failure (Render's wording with bex for Render, w37/m1007)",
  },
  "metrics.eventDetailStatus": {
    message: "Status",
    description:
      "Label of a selected deploy event's status row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSource": {
    message: "Source",
    description:
      "Label of a selected deploy event's commit or image source row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployId": {
    message: "Deploy ID",
    description:
      "Label of a selected deploy event's copyable deploy ID row in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRollback": {
    message: "Rollback",
    description:
      "Action button on a selected deploy event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusLive": {
    message: "Live",
    description:
      "Status badge for a live deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusPreviouslyLive": {
    message: "Previously live",
    description:
      "Status badge for a deactivated deploy that was previously live in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusFailed": {
    message: "Failed",
    description:
      "Status badge for a failed deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusCanceled": {
    message: "Canceled",
    description:
      "Status badge for a canceled deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployStatusInProgress": {
    message: "In-progress",
    description:
      "Status badge for an in-progress deploy in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailBuildCacheCleared": {
    message: "(build cache cleared)",
    description:
      "Suffix appended to a deploy event trigger when the build cache was cleared (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeployLoadError": {
    message: "Couldn't load the commit, trigger, and reason for this deploy.",
    description:
      "Fallback notice shown in a selected deploy event when deploy details fail to load (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailCopyDeployId": {
    message: "Copy deploy ID",
    description:
      "Accessible label for the copy deploy ID button in the event timeline (w37/m1064)",
  },
  "metrics.eventDetailDeployIdCopied": {
    message: "Deploy ID copied",
    description:
      "Toast shown after copying a deploy ID from the event timeline (w37/m1064)",
  },
  "metrics.eventDetailCopyFailed": {
    message: "Couldn't copy to clipboard",
    description:
      "Toast shown if copying a deploy ID from the event timeline fails (w37/m1064)",
  },
  "metrics.eventDetailCanceledViaApi": {
    message: "Canceled via API",
    description:
      "Cancel reason for a deploy canceled with an API key without a named user (w37/m1064)",
  },
  "metrics.eventDetailCanceledWhenBuildStarted": {
    message: "Canceled when build {build} started",
    description:
      "Cancel reason for a deploy superseded by a new build; build is the build ID (w37/m1064)",
  },
  "metrics.eventDetailDeployTimedOut": {
    message: "Timed out after {seconds} seconds.",
    description:
      "Fallback failure reason for a deploy that timed out; seconds is the timeout duration (w37/m1064)",
  },
  "metrics.eventDetailBuildExited": {
    message: "Exited with status {exitCode} while building your code.",
    description:
      "Fallback failure reason when a deploy ended because its build exited non-zero; exitCode is the build's exit status (Render's wording, w6/396)",
  },
  "metrics.eventDetailBuildFailedUnknown": {
    message:
      "The build failed, and the cause of failure could not be determined.",
    description:
      "Fallback failure reason when a deploy ended because its build failed with no recorded exit status (w6/396)",
  },
  "metrics.eventDetailServerAvailableAbout": {
    message: "Recently failed instances are now reporting healthy.",
    description:
      "About text for a selected Service recovered event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewAppLogs": {
    message: "View app logs",
    description:
      "Action button on a selected Instance failed event opening filtered app logs (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailFilterMetrics": {
    message: "Filter metrics",
    description:
      "Action button on a selected Instance failed event opening metrics filtered to the instance (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailOomSamplingNote": {
    message:
      "Our charts sample data every 15 seconds. If this instance ran out of memory quickly, you may or may not see a corresponding spike in memory.",
    description:
      "Ghost notice shown on an OOM-killed Instance failed event in the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSystemRedeployAbout": {
    message:
      "bex periodically runs zero-downtime maintenance to ensure platform reliability.",
    description:
      "About text for a selected zero-downtime redeploy event in the event timeline (Render's wording with bex for Render, w37/m1064)",
  },
  "metrics.eventDetailSkippedCommit": {
    message: "Skipped Commit",
    description:
      "Label for the skipped commit SHA row of a Commit ignored event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailCommitIgnoredAbout": {
    message:
      "A {link} was found in the commit message, so this commit was not deployed.",
    description:
      "About text for a selected Commit ignored event in the event timeline (Render's wording, w37/m1064); {link} is a link whose text is metrics.eventDetailCommitIgnoredSkipPhrase, to bex's docs listing the skip phrases (w2/147)",
  },
  "metrics.eventDetailCommitIgnoredSkipPhrase": {
    message: "skip phrase",
    description:
      "Link text inside metrics.eventDetailCommitIgnoredAbout, opening bex's docs that list the commit-message phrases which skip an auto-deploy (Render's wording, w2/147)",
  },
  "metrics.eventDetailManageSettings": {
    message: "Manage settings",
    description:
      "Action button opening a service's relevant Settings or Compute section from the event timeline (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewDocs": {
    message: "View docs",
    description:
      "Action button opening autoscaling documentation from a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailInstances_one": {
    message: "{count} instance",
    description:
      "Instance count in From/To scaling event details in the event timeline (singular, w37/m1064)",
  },
  "metrics.eventDetailInstances_other": {
    message: "{count} instances",
    description:
      "Instance count in From/To scaling event details in the event timeline (plural, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingCpuAboveTarget": {
    message: "CPU above target",
    description:
      "Autoscaling reason when CPU utilization exceeded its target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingMemoryAboveTarget": {
    message: "Memory above target",
    description:
      "Autoscaling reason when memory utilization exceeded its target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailAutoscalingBelowTarget": {
    message: "All metrics below target",
    description:
      "Autoscaling reason when scaling down because all tracked metrics are below target (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailTargetCpu": {
    message: "Target CPU utilization",
    description:
      "Label for target CPU percentage on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailTargetMemory": {
    message: "Target memory utilization",
    description:
      "Label for target memory percentage on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailMinInstances": {
    message: "Min instances",
    description:
      "Label for minimum instance count on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailMaxInstances": {
    message: "Max instances",
    description:
      "Label for maximum instance count on a selected Autoscaling config changed event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailNewBranch": {
    message: "New branch",
    description:
      "Label for the replacement branch on a selected Branch deleted event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailDeletedBranch": {
    message: "Deleted branch",
    description:
      "Label for the deleted branch on a selected Branch deleted event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailBranchDeletedAbout": {
    message:
      "The branch this service was tracking was deleted. This service is now tracking the branch {branch}.",
    description:
      "About text for a selected Branch deleted event; branch is the new branch name (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderParentService": {
    message: "Parent service",
    description:
      "Trigger row for a suspension caused by a parent service (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderMonthlyQuota": {
    message: "Monthly quota exceeded",
    description:
      "Trigger row for a suspension caused by exceeding monthly quota (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderStuckCrashlooping": {
    message:
      "This service reported multiple startup failures over a 24-hour period. It was automatically suspended to pause billing for its usage.",
    description:
      "Trigger row for a suspension caused by repeated startup failures (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSuspenderFreeTierEgress": {
    message: "Free tier usage exceeded",
    description:
      "Trigger row for a suspension caused by exceeding free tier usage (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailViewDisk": {
    message: "View disk",
    description:
      "Action button on a selected Disk snapshot restored event opening the Disk page (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRestoredByYou": {
    message: "Restored by you",
    description:
      "Trigger row for a disk snapshot restored by the viewer (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailRestoredBy": {
    message: "Restored by {user}",
    description:
      "Trigger row for a disk snapshot restored by another member; user is their email (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSnapshot": {
    message: "Snapshot",
    description:
      "Label for the snapshot timestamp row on a selected Disk snapshot restored event (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailSnapshotTaken": {
    message: "Taken {time}",
    description:
      "Value for the Snapshot row on a Disk snapshot restored event; time is the snapshot creation timestamp (Render's wording, w37/m1064)",
  },
  "metrics.eventDetailInstance": {
    message: "Instance",
    description:
      "Label for the instance ID row on a selected Disk snapshot restored event (Render's wording, w37/m1064)",
  },
  "metrics.serviceEventGroup.deploy": {
    message: "Deploy",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.serviceStatus": {
    message: "Service Status",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.scaling": {
    message: "Scaling",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.maintenance": {
    message: "Maintenance",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.maintenanceMode": {
    message: "Maintenance Mode",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventGroup.edgeCache": {
    message: "Edge Cache",
    description: "A service's Metrics events picker group, Render's (w37/020)",
  },
  "metrics.serviceEventType.DeployStarted": {
    message: "Deploy Started",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.DeployEnded": {
    message: "Deploy Ended",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.InitialDeployHookStarted": {
    message: "Initial Deploy Hook Started",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.InitialDeployHookEnded": {
    message: "Initial Deploy Hook Ended",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SuspenderRemoved": {
    message: "Resumed",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SuspenderAdded": {
    message: "Suspended",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.DiskSnapshotRestored": {
    message: "Disk Snapshot Restored",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServerFailed": {
    message: "Instance Failed",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServiceResumed": {
    message: "Service Resumed",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServiceSuspended": {
    message: "Service Suspended",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ServerAvailable": {
    message: "Service Recovered",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingStarted": {
    message: "Autoscaling Started",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingEnded": {
    message: "Autoscaling Ended",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.AutoscalingConfigChanged": {
    message: "Autoscaling Config Changed",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.ExtraInstancesChanged": {
    message: "Instance Count Changed",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.BranchDeleted": {
    message: "Branch Changed",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.CommitIgnored": {
    message: "Commit Ignored",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.PlanChanged": {
    message: "Compute Plan Changed",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceStarted": {
    message: "Maintenance Started",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceEnded": {
    message: "Maintenance Ended",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SystemRedeployStarted": {
    message: "Maintenance Deploy Started",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.SystemRedeployEnded": {
    message: "Maintenance Deploy Ended",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceModeEnabled": {
    message: "Maintenance Mode Config Changed",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.MaintenanceModeURIUpdated": {
    message: "Maintenance Mode URI Updated",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCacheEnabled": {
    message: "Edge Cache Enabled",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCacheDisabled": {
    message: "Edge Cache Disabled",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
  "metrics.serviceEventType.EdgeCachePurged": {
    message: "Edge Cache Purged",
    description:
      "A service's Metrics events picker type, Render's startCase'd label (w37/020)",
  },
};

export default enMetrics;
