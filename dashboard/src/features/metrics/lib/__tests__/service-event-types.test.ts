import { describe, expect, it } from "vitest";
import en from "@/features/metrics/locales/en";
import {
  DEFAULT_SERVICE_METRICS_EVENT_TYPES,
  SERVICE_METRICS_EVENT_TYPES,
  SERVICE_METRICS_EVENT_TYPE_IDS,
  serviceEventTypesFromParam,
  serviceEventTypesToParam,
  serviceEventsTypeFilter,
} from "@/features/metrics/lib/service-event-types";

// w37/020: a service's Metrics events picker lists Render's 27 service event
// types (`event-timeline-utils-*.js` `C`, read 2026-12-13) in its menu's
// order, opens on its four default types (`x`), and narrows what
// `serviceEvents` reads for both chart markers and the event timeline.

const label = (id: string) =>
  en[`metrics.serviceEventType.${id}`]?.message ?? "";

const STATUS_WORDS = [
  "Started",
  "Ended",
  "Enabled",
  "Disabled",
  "Available",
  "Failed",
  "Succeeded",
  "Changed",
  "Updated",
  "Resumed",
  "Suspended",
  "Removed",
  "Added",
  "Completed",
  "Ignored",
];
function rank(word: string | undefined): number {
  switch (word) {
    case "Started":
    case "Enabled":
      return 1;
    case "Available":
    case "Resumed":
      return 2;
    case "Succeeded":
    case "Completed":
    case "Ended":
      return 3;
    case "Changed":
    case "Updated":
      return 4;
    case "Disabled":
    case "Suspended":
      return 5;
    case "Failed":
    case "Removed":
    case "Added":
      return 6;
    default:
      return 7;
  }
}
const GROUP_LABELS: Record<string, string> = {
  deploy: "Deploy",
  serviceStatus: "Service Status",
  scaling: "Scaling",
  maintenance: "Maintenance",
  maintenanceMode: "Maintenance Mode",
  edgeCache: "Edge Cache",
};
function groupPriority(group: string | null): number {
  if (group === null) return 4;
  switch (group) {
    case "deploy":
      return 1;
    case "serviceStatus":
      return 2;
    case "scaling":
      return 3;
    case "maintenance":
      return 5;
    case "maintenanceMode":
      return 6;
    default:
      return 7;
  }
}
function renderSortKey(id: string, group: string | null): string {
  const text = label(id);
  const word = STATUS_WORDS.find((w) => text.endsWith(w));
  const key = (word ? text.slice(0, -word.length).trim() : text).toLowerCase();
  const groupOrLabel = (
    group === null ? text : GROUP_LABELS[group]
  ).toLowerCase();
  return [groupPriority(group), groupOrLabel, key, rank(word)].join("\0");
}

describe("SERVICE_METRICS_EVENT_TYPES", () => {
  it("lists Render's 27 types in its menu's order, with six groups and three ungrouped types", () => {
    expect(SERVICE_METRICS_EVENT_TYPE_IDS).toHaveLength(27);
    expect(new Set(SERVICE_METRICS_EVENT_TYPE_IDS).size).toBe(27);
    expect(SERVICE_METRICS_EVENT_TYPE_IDS.map(label)).toEqual([
      "Deploy Started",
      "Deploy Ended",
      "Initial Deploy Hook Started",
      "Initial Deploy Hook Ended",
      "Resumed",
      "Suspended",
      "Disk Snapshot Restored",
      "Instance Failed",
      "Service Resumed",
      "Service Suspended",
      "Service Recovered",
      "Autoscaling Started",
      "Autoscaling Ended",
      "Autoscaling Config Changed",
      "Instance Count Changed",
      "Branch Changed",
      "Commit Ignored",
      "Compute Plan Changed",
      "Maintenance Started",
      "Maintenance Ended",
      "Maintenance Deploy Started",
      "Maintenance Deploy Ended",
      "Maintenance Mode Config Changed",
      "Maintenance Mode URI Updated",
      "Edge Cache Enabled",
      "Edge Cache Disabled",
      "Edge Cache Purged",
    ]);
  });

  it("is the exact order Render's sort (`z`) gives its list (`C`)", () => {
    // Render's own `C` definition order, which lodash `sortBy` keeps on ties.
    const renderList = [
      "DeployStarted",
      "DeployEnded",
      "ServerFailed",
      "ServerAvailable",
      "SystemRedeployStarted",
      "SystemRedeployEnded",
      "MaintenanceStarted",
      "MaintenanceEnded",
      "PlanChanged",
      "CommitIgnored",
      "MaintenanceModeEnabled",
      "MaintenanceModeURIUpdated",
      "AutoscalingStarted",
      "AutoscalingEnded",
      "AutoscalingConfigChanged",
      "BranchDeleted",
      "ExtraInstancesChanged",
      "InitialDeployHookStarted",
      "InitialDeployHookEnded",
      "DiskSnapshotRestored",
      "ServiceResumed",
      "SuspenderRemoved",
      "SuspenderAdded",
      "ServiceSuspended",
      "EdgeCacheDisabled",
      "EdgeCacheEnabled",
      "EdgeCachePurged",
    ];
    const groupById = new Map(
      SERVICE_METRICS_EVENT_TYPES.map((t) => [t.id, t.group]),
    );
    const keyed = renderList.map((id) => ({
      id,
      key: renderSortKey(id, groupById.get(id) ?? null),
    }));
    const sorted = [...keyed]
      .sort((a, b) => (a.key < b.key ? -1 : a.key > b.key ? 1 : 0))
      .map((k) => k.id);
    expect(SERVICE_METRICS_EVENT_TYPE_IDS).toEqual(sorted);
  });

  it("defaults to Render's four types (`x`)", () => {
    expect([...DEFAULT_SERVICE_METRICS_EVENT_TYPES].sort()).toEqual([
      "DeployEnded",
      "DeployStarted",
      "DiskSnapshotRestored",
      "ServerFailed",
    ]);
  });

  it("maps 25 types to unique bex wire types and leaves MaintenanceStarted/Ended unmapped", () => {
    const unmapped = SERVICE_METRICS_EVENT_TYPES.filter(
      (t) => t.bexTypes.length === 0,
    ).map((t) => t.id);
    expect(unmapped).toEqual(["MaintenanceStarted", "MaintenanceEnded"]);
    const bexTypes = SERVICE_METRICS_EVENT_TYPES.flatMap((t) => t.bexTypes);
    expect(new Set(bexTypes).size).toBe(bexTypes.length);
    expect(bexTypes).toHaveLength(25);
  });
});

describe("serviceEventTypesFromParam", () => {
  it("reads no et, or an empty one, as Render's four default types", () => {
    expect(serviceEventTypesFromParam(undefined)).toEqual(
      DEFAULT_SERVICE_METRICS_EVENT_TYPES,
    );
    expect(serviceEventTypesFromParam("")).toEqual(
      DEFAULT_SERVICE_METRICS_EVENT_TYPES,
    );
  });

  it("keeps the ids the list has, in Render's menu order", () => {
    expect(
      serviceEventTypesFromParam("PlanChanged,Bogus,DeployStarted"),
    ).toEqual(["DeployStarted", "PlanChanged"]);
  });

  it("reads an et naming none of the list as nothing picked", () => {
    expect(serviceEventTypesFromParam("Bogus,DatabaseCreated")).toEqual([]);
  });
});

describe("serviceEventTypesToParam", () => {
  it("writes nothing for the four default types (in any order) or an empty pick", () => {
    expect(
      serviceEventTypesToParam(DEFAULT_SERVICE_METRICS_EVENT_TYPES),
    ).toBeUndefined();
    expect(
      serviceEventTypesToParam([
        "ServerFailed",
        "DeployEnded",
        "DiskSnapshotRestored",
        "DeployStarted",
      ]),
    ).toBeUndefined();
    expect(serviceEventTypesToParam([])).toBeUndefined();
  });

  it("writes non-default picks in list order, including picking all 27 types", () => {
    expect(serviceEventTypesToParam(["PlanChanged", "DeployStarted"])).toBe(
      "DeployStarted,PlanChanged",
    );
    expect(serviceEventTypesToParam(SERVICE_METRICS_EVENT_TYPE_IDS)).toBe(
      SERVICE_METRICS_EVENT_TYPE_IDS.join(","),
    );
  });
});

describe("serviceEventsTypeFilter", () => {
  it("maps the default four types to their sorted comma-separated bex wire names", () => {
    expect(
      serviceEventsTypeFilter(DEFAULT_SERVICE_METRICS_EVENT_TYPES),
    ).toEqual({
      skip: false,
      type: "deploy_ended,deploy_started,disk_snapshot_restored,server_failed",
    });
  });

  it("still passes all 25 emitted bex types when all 27 Render types are picked", () => {
    const result = serviceEventsTypeFilter(SERVICE_METRICS_EVENT_TYPE_IDS);
    expect(result.skip).toBe(false);
    expect(result.type?.split(",")).toHaveLength(25);
    expect(result.type).not.toContain("env_vars_changed");
  });

  it("skips the read for an empty pick or one of only unemitted maintenance types", () => {
    expect(serviceEventsTypeFilter([])).toEqual({ skip: true });
    expect(
      serviceEventsTypeFilter(["MaintenanceStarted", "MaintenanceEnded"]),
    ).toEqual({ skip: true });
  });

  it("drops unemitted maintenance types when mixed with emitted types", () => {
    expect(
      serviceEventsTypeFilter(["MaintenanceStarted", "PlanChanged"]),
    ).toEqual({ skip: false, type: "plan_changed" });
  });
});
