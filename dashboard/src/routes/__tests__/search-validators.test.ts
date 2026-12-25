import { describe, expect, it } from "vitest";
import { Route as AgentsRoute } from "../agents";
import { Route as AgentDetailRoute } from "../agents_.$agentSessionId";
import { Route as BuildSourcesRoute } from "../build-sources";
import { Route as BuildSourcesNewRoute } from "../build-sources_.new";
import { Route as BuildSourceBuildsRoute } from "../build-sources_.$buildSourceId.builds.index";
import { Route as DatabaseIndexRoute } from "../databases.$databaseId.index";
import { Route as DatabaseRecoveryRoute } from "../databases.$databaseId.recovery";
import { Route as EnvGroupsRoute } from "../env-groups";
import { Route as NewDatabaseRoute } from "../new.database";
import { Route as NewRedisRoute } from "../new.redis";
import { Route as OrganizationWorkspacesRoute } from "../org.$orgId.workspaces";
import { Route as DatabaseLogsRoute } from "../databases.$databaseId.logs";
import { Route as DatabaseMetricsRoute } from "../databases.$databaseId.metrics";
import { Route as IndexRoute } from "../index";
import { Route as ServicesIndexRoute } from "../services.index";
import { Route as SplatRoute } from "../$";
import { Route as KeyValueIndexRoute } from "../keyvalue.$keyValueId.index";
import { Route as KeyValueLogsRoute } from "../keyvalue.$keyValueId.logs";
import { Route as KeyValueMetricsRoute } from "../keyvalue.$keyValueId.metrics";
import { Route as ServiceDeployRoute } from "../services.$serviceId.deploys.$deployId";
import { Route as ServiceEventsRoute } from "../services.$serviceId.events";
import { Route as ServiceLogsRoute } from "../services.$serviceId.logs";
import { Route as ServiceMetricsRoute } from "../services.$serviceId.metrics";
import { Route as ServiceShellRoute } from "../services.$serviceId.shell";
import { Route as ProjectApplicationLogsRoute } from "../project.$projectId.observability.logs.application";
import { Route as ProjectRequestLogsRoute } from "../project.$projectId.observability.logs.request";
import { Route as ProjectMetricsRoute } from "../project.$projectId.observability.metrics";
import { Route as ProjectOverviewRoute } from "../project.$projectId._overview";
import { Route as ProjectSettingsRoute } from "../project.$projectId.settings";
import { Route as SandboxGroupNewRoute } from "../sandbox-group.new";
import { Route as SandboxGroupIndexRoute } from "../sandbox-groups_.$sandboxGroupId.index";
import { parseDatastoreLogSearch } from "@/features/logs/lib/datastore-log-search";
import { Route as SandboxGroupImagesRoute } from "../sandbox-groups_.$sandboxGroupId.images";
import { Route as SandboxGroupSnapshotsRoute } from "../sandbox-groups_.$sandboxGroupId.snapshots";
import { Route as SettingsRoute } from "../settings";
import { Route as StaticDeployRoute } from "../static.$serviceId.deploys.$deployId";
import { Route as StaticMetricsRoute } from "../static.$serviceId.metrics";
import { Route as WorkspaceSettingsRoute } from "../workspace.settings";

// The router builds a match's search as {...raw, ...validated}, so a validator
// that omits a rejected key hands its raw value to every reader (w5/078,
// w5/100): `?r=12h` threw in the deploy log viewer, `?type=bogus` reached
// bex-api from the Logs tab, `?git_error=1` showed a GitHub error on /settings.
// Each validator returns exactly the keys it owns, undefined when rejected.
// toStrictEqual is the point: toEqual cannot tell an omitted key from an
// undefined one. The expectations are spelled out rather than built from the
// code's own constants, so a key dropped there fails here.
const NO_DEPLOY_CONTEXT = {
  r: undefined,
  c: undefined,
  p: undefined,
  m: undefined,
  scope: undefined,
};
const fixedDeployRange = "2026-07-13@23:51:00~2026-07-14@00:11:00";
const deployCenter = "2026-07-14T00:01:00.123Z";
const NO_RANGE = {
  range: undefined,
  rangeStart: undefined,
  rangeEnd: undefined,
};
// A datastore Metrics page's keys: the range, and Render's `t` as a tombstone (w3/m707).
const NO_METRICS_RANGE = { ...NO_RANGE, t: undefined };
// ...and its Percentage/Total unit and a Postgres's read replica (w6/m871).
const NO_DATASTORE_METRICS_SEARCH = {
  ...NO_METRICS_RANGE,
  u: undefined,
  replica: undefined,
};
// A Postgres's Metrics adds Render's events picker and selected event (w37/m1007).
const NO_DATABASE_METRICS_SEARCH = {
  ...NO_DATASTORE_METRICS_SEARCH,
  et: undefined,
  event: undefined,
};
// A service/static Metrics page's keys: range + Render's short filter keys
// (w3/161), selected event (w37/006), and events picker filter (w37/020).
const NO_SERVICE_METRICS_SEARCH = {
  ...NO_METRICS_RANGE,
  i: undefined,
  u: undefined,
  a: undefined,
  r: undefined,
  l: undefined,
  s: undefined,
  h: undefined,
  p: undefined,
  et: undefined,
  event: undefined,
  ares: undefined,
  rres: undefined,
  m: undefined,
};
// The datastore Logs tab's own keys (w4/228, w5/m139): range + text +
// instance + level, View in context's marked line (w3/m528), and Render's
// inbound-only `r`, `l`, `q` tombstones (w3/163).
const NO_DATASTORE_LOG_FILTERS = {
  ...NO_RANGE,
  text: undefined,
  instance: undefined,
  level: undefined,
  contextLine: undefined,
  r: undefined,
  l: undefined,
  q: undefined,
};
const NO_LOG_FILTERS = {
  t: undefined,
  r: undefined,
  l: undefined,
  q: undefined,
  ...NO_RANGE,
  type: undefined,
  level: undefined,
  method: undefined,
  statusCode: undefined,
  instance: undefined,
  path: undefined,
  host: undefined,
  text: undefined,
  live: undefined,
  contextLine: undefined,
};
// A project log view's keys (w3/m505), and View in context's marked line.
const NO_PROJECT_SEARCH = {
  savedSearchId: undefined,
  r: undefined,
  rangeStart: undefined,
  rangeEnd: undefined,
  contextLine: undefined,
};

const NO_PROJECT_LOG_SEARCH = {
  ...NO_PROJECT_SEARCH,
  q: undefined,
  l: undefined,
};

describe.each([
  [
    "/agents",
    AgentsRoute,
    { phase: "bogus", view: "grid", archived: "no", prState: "draft" },
    {
      view: undefined,
      archived: undefined,
      phase: undefined,
      tag: undefined,
      prState: undefined,
    },
  ],
  // The list's PR-state filter (w9/m386).
  [
    "/agents",
    AgentsRoute,
    { prState: "merged" },
    {
      view: undefined,
      archived: undefined,
      phase: undefined,
      tag: undefined,
      prState: "merged",
    },
  ],
  [
    "/agents/$agentSessionId",
    AgentDetailRoute,
    { fromPhase: "bogus", fromArchived: 1 },
    { fromArchived: undefined, fromPhase: undefined },
  ],
  [
    "/settings",
    SettingsRoute,
    { git_error: 1, addKey: 1, returnTo: 123, flow: 7, git_claim_selection: 2 },
    {
      flow: undefined,
      git_error: undefined,
      git_claim_selection: undefined,
      returnTo: undefined,
      addKey: undefined,
      "add-api-key": undefined,
    },
  ],
  [
    "/settings",
    SettingsRoute,
    { "add-api-key": "" },
    {
      flow: undefined,
      git_error: undefined,
      git_claim_selection: undefined,
      returnTo: undefined,
      addKey: undefined,
      "add-api-key": true,
    },
  ],
  // A Key Value instance's bare URL owns only the old ?tab=logs and
  // ?tab=metrics, which it sends to their pages (w3/m649); the Logs and
  // Metrics pages own their keys.
  [
    "/keyvalue/$keyValueId/",
    KeyValueIndexRoute,
    { tab: "bogus", range: "12y", text: "", instance: true },
    { tab: undefined },
  ],
  [
    "/keyvalue/$keyValueId/",
    KeyValueIndexRoute,
    { tab: "metrics", range: "24h" },
    { tab: "metrics" },
  ],
  [
    "/keyvalue/$keyValueId/logs",
    KeyValueLogsRoute,
    { tab: "logs", range: "12y", text: "", instance: true },
    NO_DATASTORE_LOG_FILTERS,
  ],
  [
    "/keyvalue/$keyValueId/metrics",
    KeyValueMetricsRoute,
    { range: "4h", rangeStart: "x", text: "boom", u: "percent" },
    { ...NO_DATASTORE_METRICS_SEARCH, range: "4h" },
  ],
  [
    "/keyvalue/$keyValueId/metrics",
    KeyValueMetricsRoute,
    { u: "TOTAL" },
    { ...NO_DATASTORE_METRICS_SEARCH, u: "total" },
  ],
  // A Postgres database's bare URL owns only the old ?tab=logs, which it
  // sends to the Logs page (w3/m641); the Logs and Metrics pages own their
  // keys.
  [
    "/databases/$databaseId/",
    DatabaseIndexRoute,
    { tab: "metrics", range: "24h", text: 404 },
    { tab: undefined },
  ],
  [
    "/databases/$databaseId/logs",
    DatabaseLogsRoute,
    { tab: "logs", range: "custom", rangeStart: "x", text: 404 },
    { ...NO_DATASTORE_LOG_FILTERS, text: "404" },
  ],
  [
    "/databases/$databaseId/metrics",
    DatabaseMetricsRoute,
    { range: "4h", rangeStart: "x", text: "boom", replica: "", et: "" },
    { ...NO_DATABASE_METRICS_SEARCH, range: "4h" },
  ],
  [
    "/databases/$databaseId/metrics",
    DatabaseMetricsRoute,
    {
      u: "total",
      replica: "reader-a",
      et: "DatabaseRestarted",
      event: "2026-12-10T10:00:00Z",
    },
    {
      ...NO_DATABASE_METRICS_SEARCH,
      u: "total",
      replica: "reader-a",
      et: "DatabaseRestarted",
      event: "2026-12-10T10:00:00Z",
    },
  ],
  // Render's `/d/<id>/recovery/new/database` lands with `?restore=true` (w3/148).
  [
    "/databases/$databaseId/recovery",
    DatabaseRecoveryRoute,
    { restore: "true", extra: 1 },
    { restore: true },
  ],
  [
    "/databases/$databaseId/recovery",
    DatabaseRecoveryRoute,
    { restore: 1 },
    { restore: undefined },
  ],
  // Project-scoped datastore creates pass `?projectId=` (w3/148).
  [
    "/new/database",
    NewDatabaseRoute,
    { projectId: " prj-1 ", extra: "x" },
    { projectId: "prj-1" },
  ],
  [
    "/new/database",
    NewDatabaseRoute,
    { projectId: "  " },
    { projectId: undefined },
  ],
  ["/new/redis", NewRedisRoute, { projectId: "prj-2" }, { projectId: "prj-2" }],
  ["/new/redis", NewRedisRoute, { projectId: 42 }, { projectId: undefined }],
  [
    "/sandbox-group/new",
    SandboxGroupNewRoute,
    { projectId: " prj-3 ", extra: "x" },
    { projectId: "prj-3" },
  ],
  [
    "/sandbox-group/new",
    SandboxGroupNewRoute,
    { projectId: "  " },
    { projectId: undefined },
  ],
  // w3/m705: the create dialogs Render's URLs open.
  ["/env-groups", EnvGroupsRoute, { new: "env-group" }, { new: "env-group" }],
  ["/env-groups", EnvGroupsRoute, { new: "project" }, { new: undefined }],
  [
    "/org/$orgId/workspaces",
    OrganizationWorkspacesRoute,
    { new: "workspace" },
    { new: "workspace" },
  ],
  [
    "/org/$orgId/workspaces",
    OrganizationWorkspacesRoute,
    { new: true },
    { new: undefined },
  ],
  [
    "/build-sources/$buildSourceId/builds/",
    BuildSourceBuildsRoute,
    { build: "bld-1" },
    { build: "bld-1" },
  ],
  [
    "/build-sources/$buildSourceId/builds/",
    BuildSourceBuildsRoute,
    { build: "" },
    { build: undefined },
  ],
  [
    "/",
    IndexRoute,
    { new: "bogus", projectId: "prj-1" },
    { new: undefined, projectId: undefined },
  ],
  [
    "/services/",
    ServicesIndexRoute,
    { new: "bogus", projectId: "prj-1" },
    { new: undefined, projectId: undefined },
  ],
  [
    "/$",
    SplatRoute,
    { new: "bogus", projectId: "prj-1" },
    { new: undefined, projectId: undefined },
  ],
  // The overview's Project create dialog plus legacy `?new=database` and
  // `?new=sandbox-group` redirect params (w1/m45, w3/156).
  [
    "/",
    IndexRoute,
    { new: "database" },
    { new: "database", projectId: undefined },
  ],
  [
    "/",
    IndexRoute,
    { new: "project", projectId: "prj-1" },
    { new: "project", projectId: undefined },
  ],
  [
    "/",
    IndexRoute,
    { new: "sandbox-group" },
    { new: "sandbox-group", projectId: undefined },
  ],
  [
    "/",
    IndexRoute,
    { new: "sandbox-group", projectId: " prj-1 " },
    { new: "sandbox-group", projectId: "prj-1" },
  ],
  [
    "/workspace/settings",
    WorkspaceSettingsRoute,
    { plan: "upgrade", slack: "yes", slack_error: "Not A Code" },
    { plan: undefined, slack: undefined, slack_error: undefined },
  ],
  [
    "/workspace/settings",
    WorkspaceSettingsRoute,
    { slack: "connected", slack_error: "expired_state" },
    { plan: undefined, slack: "connected", slack_error: "expired_state" },
  ],
  // The project page's pre-w1/m682 keys, read only to redirect them.
  [
    "/project/$projectId",
    ProjectOverviewRoute,
    { env: "env-davm6imde41s73canq0g", q: "", kind: 3, other: "x" },
    { env: "evm-davm6imde41s73canq0g", q: undefined, kind: undefined },
  ],
  [
    "/project/$projectId/settings",
    ProjectSettingsRoute,
    { edit: "name" },
    { edit: "name" },
  ],
  [
    "/project/$projectId/settings",
    ProjectSettingsRoute,
    { edit: "delete" },
    { edit: undefined },
  ],
  [
    "/services/$serviceId/metrics",
    ServiceMetricsRoute,
    { range: "1h", rangeStart: "2026-10-01T00:00:00Z" },
    { ...NO_SERVICE_METRICS_SEARCH, range: "1h" },
  ],
  // Render's Metrics `t` (w3/m707): a preset, or the `<startMs>,<endMs>`
  // window its Instance failed card links; bex's own range wins.
  [
    "/services/$serviceId/metrics",
    ServiceMetricsRoute,
    { t: "7d" },
    { ...NO_SERVICE_METRICS_SEARCH, range: "7d" },
  ],
  [
    "/services/$serviceId/metrics",
    ServiceMetricsRoute,
    { t: "1764237600000,1764241200000" },
    {
      ...NO_SERVICE_METRICS_SEARCH,
      range: "custom",
      rangeStart: "2025-11-27T10:00:00.000Z",
      rangeEnd: "2025-11-27T11:00:00.000Z",
    },
  ],
  [
    "/services/$serviceId/metrics",
    ServiceMetricsRoute,
    { range: "4h", t: "7d" },
    { ...NO_SERVICE_METRICS_SEARCH, range: "4h" },
  ],
  [
    "/services/$serviceId/metrics",
    ServiceMetricsRoute,
    { t: "forever" },
    NO_SERVICE_METRICS_SEARCH,
  ],
  // Render's Metrics filter keys beyond its window (w3/161): i, u, a, r, l, s, h, p,
  // its step overrides ares and rres (w22/108), and tombstoned m; numeric s
  // (TanStack Router JSON-parses ?s=404).
  [
    "/services/$serviceId/metrics",
    ServiceMetricsRoute,
    {
      i: "my-app-abcde",
      u: "TOTAL",
      a: "AVG",
      r: "STATUS_CODE",
      l: "P99",
      s: 404,
      h: "API.Example.com",
      p: "/health",
      ares: 60,
      rres: 60,
      m: "cpu",
    },
    {
      ...NO_SERVICE_METRICS_SEARCH,
      i: "my-app-abcde",
      u: "total",
      a: "avg",
      r: "status_code",
      l: "p99",
      s: "404",
      h: "api.example.com",
      p: "/health",
      ares: 60,
      rres: 60,
    },
  ],
  [
    "/services/$serviceId/metrics",
    ServiceMetricsRoute,
    {
      i: "my-app-",
      u: "bogus",
      a: "sum",
      r: "1h",
      l: "p95",
      s: "999",
      h: " ",
      p: "/*".repeat(9),
      ares: "0",
      rres: "60s",
      m: "cpu",
    },
    NO_SERVICE_METRICS_SEARCH,
  ],
  // Render's selected event (w37/006) and events picker (w37/020).
  [
    "/services/$serviceId/metrics",
    ServiceMetricsRoute,
    { event: "2026-12-10T12:20:00.123Z", et: "DeployStarted,ServerFailed" },
    {
      ...NO_SERVICE_METRICS_SEARCH,
      event: "2026-12-10T12:20:00.123Z",
      et: "DeployStarted,ServerFailed",
    },
  ],
  [
    "/static/$serviceId/metrics",
    StaticMetricsRoute,
    { t: "24h", r: "host", l: "all", s: "5xx", h: "cdn.example.com", p: "/" },
    {
      ...NO_SERVICE_METRICS_SEARCH,
      range: "24h",
      r: "host",
      l: "all",
      s: "5xx",
      h: "cdn.example.com",
      p: "/",
    },
  ],
  // Render's log link (w3/m707): its label filters, search text and a
  // custom window, each read into bex's keys.
  [
    "/services/$serviceId/logs",
    ServiceLogsRoute,
    {
      l: [
        ["INSTANCE", "srv-web-abc"],
        ["LEVEL", "error"],
      ],
      q: "timeout",
      r: "2026-11-27@10:00:00~2026-11-27@11:00:00",
    },
    {
      ...NO_LOG_FILTERS,
      range: "custom",
      rangeStart: "2026-11-27T10:00:00.000Z",
      rangeEnd: "2026-11-27T11:00:00.000Z",
      instance: "srv-web-abc",
      level: "error",
      text: "timeout",
    },
  ],
  [
    "/services/$serviceId/events",
    ServiceEventsRoute,
    { et: "DeployEnded", type: "deploy" },
    { et: "DeployEnded" },
  ],
  [
    "/services/$serviceId/events",
    ServiceEventsRoute,
    { et: "   " },
    { et: undefined },
  ],
  [
    "/services/$serviceId/events",
    ServiceEventsRoute,
    { et: 7 },
    { et: undefined },
  ],
  [
    "/services/$serviceId/logs",
    ServiceLogsRoute,
    { type: "bogus", r: "1h", level: true, live: "yes" },
    { ...NO_LOG_FILTERS, range: "1h" },
  ],
  // View in context's link (w3/m528): a custom window, its line marked by
  // key. A link written before w3/m537 carries the Live switch's `live=0`,
  // which is a tombstone now: a custom range never tails.
  [
    "/services/$serviceId/logs",
    ServiceLogsRoute,
    {
      range: "custom",
      rangeStart: "2026-11-20T10:00:00.000Z",
      rangeEnd: "2026-11-20T10:20:00.000Z",
      live: 0,
      contextLine: "id:abc",
    },
    {
      ...NO_LOG_FILTERS,
      range: "custom",
      rangeStart: "2026-11-20T10:00:00.000Z",
      rangeEnd: "2026-11-20T10:20:00.000Z",
      contextLine: "id:abc",
    },
  ],
  // Live tail is a range (w3/m537): Render's `live`, in bex's `range` key
  // or Render's `r`.
  [
    "/services/$serviceId/logs",
    ServiceLogsRoute,
    { r: "live", live: 0 },
    { ...NO_LOG_FILTERS, range: "live" },
  ],
  [
    "/databases/$databaseId/logs",
    DatabaseLogsRoute,
    { range: "live", rangeEnd: "2026-11-20T10:20:00.000Z" },
    { ...NO_DATASTORE_LOG_FILTERS, range: "live" },
  ],
  [
    "/project/$projectId/observability/logs/application",
    ProjectApplicationLogsRoute,
    { savedSearchId: "svs-1", r: "live" },
    { ...NO_PROJECT_LOG_SEARCH, savedSearchId: "svs-1", r: "live" },
  ],
  [
    "/project/$projectId/observability/logs/application",
    ProjectApplicationLogsRoute,
    {
      q: 404,
      l: [
        ["LEVEL", "warn"],
        ["METHOD", "GET"],
        ["LEVEL", "error"],
      ],
      r: "2026-02-30@01:00:00~2026-03-02@02:00:00",
      rangeStart: "stale",
    },
    { ...NO_PROJECT_LOG_SEARCH, q: "404", l: [["LEVEL", "warn"]] },
  ],
  [
    "/project/$projectId/observability/logs/request",
    ProjectRequestLogsRoute,
    {
      q: "a + &",
      l: '[["STATUS_CODE",500],["BAD","x"],["METHOD","GET"]]',
      r: "2026-01-02@01:00:00~2026-01-02@02:00:00",
      rangeEnd: "stale",
    },
    {
      ...NO_PROJECT_LOG_SEARCH,
      q: "a + &",
      l: [
        ["METHOD", "GET"],
        ["STATUS_CODE", "500"],
      ],
      r: "2026-01-02@01:00:00~2026-01-02@02:00:00",
    },
  ],
  [
    "/project/$projectId/observability/logs/request",
    ProjectRequestLogsRoute,
    { q: {}, l: "{", r: "custom", rangeEnd: "stale" },
    NO_PROJECT_LOG_SEARCH,
  ],
  // A Service Metrics view's URL names the view alone, as Render's: its
  // range and filters are the page's own (w2/m854).
  [
    "/project/$projectId/observability/metrics",
    ProjectMetricsRoute,
    { savedSearchId: "svs-1", r: "live" },
    { ...NO_PROJECT_SEARCH, savedSearchId: "svs-1" },
  ],
  [
    "/project/$projectId/observability/metrics",
    ProjectMetricsRoute,
    {
      savedSearchId: "svs-1",
      r: "custom",
      rangeStart: "2026-12-01T00:00:00.000Z",
      rangeEnd: "2026-12-02T00:00:00.000Z",
    },
    { ...NO_PROJECT_SEARCH, savedSearchId: "svs-1" },
  ],
  [
    "/databases/$databaseId/logs",
    DatabaseLogsRoute,
    { contextLine: "id:abc" },
    { ...NO_DATASTORE_LOG_FILTERS, contextLine: "id:abc" },
  ],
  [
    "/keyvalue/$keyValueId/logs",
    KeyValueLogsRoute,
    { contextLine: true },
    NO_DATASTORE_LOG_FILTERS,
  ],
  // Render's log link on Postgres and Key Value Logs (w3/163): `l` (LEVEL,
  // INSTANCE; service-only labels dropped), `q` and `r` (custom window,
  // preset, live), with bex's own keys winning and Render's tombstoned.
  [
    "/databases/$databaseId/logs",
    DatabaseLogsRoute,
    {
      l: [
        ["INSTANCE", "dpg-main-0"],
        ["LEVEL", "error"],
        ["METHOD", "GET"],
        ["STATUS_CODE", 500],
      ],
      q: "checkpoint",
      r: "2026-11-27@09:00:00~2026-11-27@10:01:00",
    },
    {
      ...NO_DATASTORE_LOG_FILTERS,
      range: "custom",
      rangeStart: "2026-11-27T09:00:00.000Z",
      rangeEnd: "2026-11-27T10:01:00.000Z",
      instance: "dpg-main-0",
      level: "error",
      text: "checkpoint",
    },
  ],
  [
    "/databases/$databaseId/logs",
    DatabaseLogsRoute,
    {
      range: "4h",
      r: "2026-11-27@09:00:00~2026-11-27@10:01:00",
      text: "mine",
      q: "theirs",
      instance: "dpg-mine",
      level: "warn",
      l: [
        ["INSTANCE", "dpg-theirs"],
        ["LEVEL", "error"],
      ],
    },
    {
      ...NO_DATASTORE_LOG_FILTERS,
      range: "4h",
      text: "mine",
      instance: "dpg-mine",
      level: "warn",
    },
  ],
  [
    "/keyvalue/$keyValueId/logs",
    KeyValueLogsRoute,
    {
      l: JSON.stringify([
        ["LEVEL", "warning"],
        ["INSTANCE", "red-cache-1"],
        ["HOST", "api.example.com"],
        ["PATH", "/health"],
      ]),
      q: 404,
      r: "2026-11-27@09:00:00~2026-11-27@10:01:00",
    },
    {
      ...NO_DATASTORE_LOG_FILTERS,
      range: "custom",
      rangeStart: "2026-11-27T09:00:00.000Z",
      rangeEnd: "2026-11-27T10:01:00.000Z",
      instance: "red-cache-1",
      level: "warning",
      text: "404",
    },
  ],
  [
    "/keyvalue/$keyValueId/logs",
    KeyValueLogsRoute,
    {
      r: "live",
      l: "[[",
      q: "",
    },
    {
      ...NO_DATASTORE_LOG_FILTERS,
      range: "live",
    },
  ],
  [
    "/keyvalue/$keyValueId/logs",
    KeyValueLogsRoute,
    {
      range: "7d",
      r: "live",
      text: "mine",
      q: "theirs",
      instance: "red-mine",
      level: "info",
      l: [
        ["INSTANCE", "red-theirs"],
        ["LEVEL", "warning"],
      ],
    },
    {
      ...NO_DATASTORE_LOG_FILTERS,
      range: "7d",
      text: "mine",
      instance: "red-mine",
      level: "info",
    },
  ],
  [
    "/project/$projectId/observability/logs/application",
    ProjectApplicationLogsRoute,
    { savedSearchId: "svs-1", contextLine: "id:abc", text: "x" },
    { ...NO_PROJECT_LOG_SEARCH, savedSearchId: "svs-1", contextLine: "id:abc" },
  ],
  [
    "/project/$projectId/observability/logs/request",
    ProjectRequestLogsRoute,
    { contextLine: 1 },
    { ...NO_PROJECT_LOG_SEARCH, contextLine: "1" },
  ],
  // SSH into instance opens the Shell on a line's instance (w3/m528).
  [
    "/services/$serviceId/shell",
    ServiceShellRoute,
    { instance: "srv-abc-0123456789abcdefghij", tab: "x" },
    { instance: "srv-abc-0123456789abcdefghij", mode: undefined },
  ],
  [
    "/services/$serviceId/shell",
    ServiceShellRoute,
    { instance: true },
    { instance: undefined, mode: undefined },
  ],
  // Render's maximized terminal (w1/m763): only `maximize` counts.
  [
    "/services/$serviceId/shell",
    ServiceShellRoute,
    { mode: "maximize" },
    { instance: undefined, mode: "maximize" },
  ],
  [
    "/services/$serviceId/shell",
    ServiceShellRoute,
    { mode: "fullscreen" },
    { instance: undefined, mode: undefined },
  ],
  [
    "/services/$serviceId/deploys/$deployId",
    ServiceDeployRoute,
    { r: "12h", c: "no", p: deployCenter, m: "max", scope: "service" },
    NO_DEPLOY_CONTEXT,
  ],
  [
    "/services/$serviceId/deploys/$deployId",
    ServiceDeployRoute,
    { r: "1h", c: "no", p: deployCenter },
    { ...NO_DEPLOY_CONTEXT, r: "1h" },
  ],
  [
    "/static/$serviceId/deploys/$deployId",
    StaticDeployRoute,
    { r: "2026-02-30@00:00:00~2026-03-02@00:01:00" },
    NO_DEPLOY_CONTEXT,
  ],
  [
    "/static/$serviceId/deploys/$deployId",
    StaticDeployRoute,
    {
      r: fixedDeployRange,
      c: 123,
      p: deployCenter,
      m: "max",
      scope: "service",
      q: "removed",
    },
    {
      r: fixedDeployRange,
      c: "123",
      p: deployCenter,
      m: "max",
      scope: "service",
    },
  ],
  [
    "/services/$serviceId/deploys/$deployId",
    ServiceDeployRoute,
    {
      r: fixedDeployRange,
      c: "log-a",
      p: deployCenter,
      m: "wrong",
      scope: "all",
    },
    { ...NO_DEPLOY_CONTEXT, r: fixedDeployRange, c: "log-a", p: deployCenter },
  ],
  [
    "/services/$serviceId/deploys/$deployId",
    ServiceDeployRoute,
    {
      r: fixedDeployRange,
      c: "log-a",
      p: "2026-07-14T00:30:00Z",
      scope: "service",
    },
    { ...NO_DEPLOY_CONTEXT, r: fixedDeployRange },
  ],
  [
    "/build-sources",
    BuildSourcesRoute,
    { q: "  ", kind: "bogus", extra: "ignored" },
    { q: undefined, kind: undefined },
  ],
  [
    "/build-sources",
    BuildSourcesRoute,
    { q: "api", kind: "git" },
    { q: "api", kind: "git" },
  ],
  [
    "/build-sources/new",
    BuildSourcesNewRoute,
    { projectId: "   " },
    { projectId: undefined },
  ],
  [
    "/build-sources/new",
    BuildSourcesNewRoute,
    { projectId: "prj-123" },
    { projectId: "prj-123" },
  ],
  // A sandbox group's drawers (w1/m658): a sandbox, snapshot or image and
  // the drawer's tab; a malformed id or an unknown tab is dropped. The
  // sandbox drawer's Logs tab keeps the datastore Logs keys (w1/m757).
  [
    "/sandbox-groups/$sandboxGroupId/",
    SandboxGroupIndexRoute,
    { sandbox: "sbx-dc44tha9086ovmjtv6c0", tab: "details", extra: 1 },
    {
      ...parseDatastoreLogSearch({}),
      sandbox: "sbx-dc44tha9086ovmjtv6c0",
      tab: "details",
      event: undefined,
    },
  ],
  // w8-routine/503: Render's drawer has no Snapshots tab, so an old
  // `tab=snapshots` link opens the drawer on Events.
  [
    "/sandbox-groups/$sandboxGroupId/",
    SandboxGroupIndexRoute,
    { sandbox: "sbx-dc44tha9086ovmjtv6c0", tab: "snapshots" },
    {
      ...parseDatastoreLogSearch({}),
      sandbox: "sbx-dc44tha9086ovmjtv6c0",
      tab: undefined,
      event: undefined,
    },
  ],
  // w8-routine/520: the event the drawer's Events tab focuses, Render's
  // `?event=`; an empty or non-string one is dropped.
  [
    "/sandbox-groups/$sandboxGroupId/",
    SandboxGroupIndexRoute,
    { sandbox: "sbx-dc44tha9086ovmjtv6c0", event: "snp-dc44tha9086ovmjtv6c0" },
    {
      ...parseDatastoreLogSearch({}),
      sandbox: "sbx-dc44tha9086ovmjtv6c0",
      tab: undefined,
      event: "snp-dc44tha9086ovmjtv6c0",
    },
  ],
  [
    "/sandbox-groups/$sandboxGroupId/",
    SandboxGroupIndexRoute,
    { sandbox: "sbx-dc44tha9086ovmjtv6c0", event: "" },
    {
      ...parseDatastoreLogSearch({}),
      sandbox: "sbx-dc44tha9086ovmjtv6c0",
      tab: undefined,
      event: undefined,
    },
  ],
  [
    "/sandbox-groups/$sandboxGroupId/",
    SandboxGroupIndexRoute,
    { sandbox: "srv-123", tab: "terminal" },
    {
      ...parseDatastoreLogSearch({}),
      sandbox: undefined,
      tab: undefined,
      event: undefined,
    },
  ],
  [
    "/sandbox-groups/$sandboxGroupId/",
    SandboxGroupIndexRoute,
    { sandbox: "sbx-dc44tha9086ovmjtv6c0", tab: "shell" },
    {
      ...parseDatastoreLogSearch({}),
      sandbox: "sbx-dc44tha9086ovmjtv6c0",
      tab: "shell",
      event: undefined,
    },
  ],
  [
    "/sandbox-groups/$sandboxGroupId/",
    SandboxGroupIndexRoute,
    {
      sandbox: "sbx-dc44tha9086ovmjtv6c0",
      tab: "logs",
      range: "live",
      level: "error",
    },
    {
      ...parseDatastoreLogSearch({ range: "live", level: "error" }),
      sandbox: "sbx-dc44tha9086ovmjtv6c0",
      tab: "logs",
      event: undefined,
    },
  ],
  [
    "/sandbox-groups/$sandboxGroupId/snapshots",
    SandboxGroupSnapshotsRoute,
    { snapshot: "snp-dc44tha9086ovmjtv6c0" },
    { snapshot: "snp-dc44tha9086ovmjtv6c0" },
  ],
  [
    "/sandbox-groups/$sandboxGroupId/snapshots",
    SandboxGroupSnapshotsRoute,
    { snapshot: 7 },
    { snapshot: undefined },
  ],
  [
    "/sandbox-groups/$sandboxGroupId/images",
    SandboxGroupImagesRoute,
    { image: "agent-runtime", tab: "sandboxes" },
    { image: "agent-runtime", tab: "sandboxes", version: undefined },
  ],
  [
    "/sandbox-groups/$sandboxGroupId/images",
    SandboxGroupImagesRoute,
    { image: "  ", tab: "logs", version: " " },
    { image: undefined, tab: undefined, version: undefined },
  ],
  // w22/066: Render's `builds/<name>?version=<id>` lands here with its
  // version kept, which the drawer opens.
  [
    "/sandbox-groups/$sandboxGroupId/images",
    SandboxGroupImagesRoute,
    { image: "agent-runtime", version: "sbb-dddddddddddddddddddd" },
    {
      image: "agent-runtime",
      tab: undefined,
      version: "sbb-dddddddddddddddddddd",
    },
  ],
])("%s validates %j", (_path, route, input, want) => {
  it("to exactly the keys it owns", () => {
    const validate = route.options.validateSearch as (
      search: Record<string, unknown>,
    ) => Record<string, unknown>;
    expect(validate(input)).toStrictEqual(want);
  });
});
