import { describe, expect, it } from "vitest";
import en from "@/features/metrics/locales/en";
import {
  DATABASE_EVENT_GROUPS,
  DATABASE_EVENT_TYPES,
  DATABASE_EVENT_TYPE_IDS,
  databaseEventTypesFromParam,
  databaseEventTypesToParam,
  databaseEventsInclude,
} from "@/features/metrics/lib/database-event-types";

// w37/m1007: a Postgres's Metrics events picker lists Render's 32 database
// event types (`event-timeline-utils-*.js` `w`, read 2026-12-11) in its menu's
// order, and its pick decides what `databaseEvents` reads.

const label = (id: string) =>
  en[`metrics.databaseEventType.${id}`]?.message ?? "";

// Render's menu order (`H` in `event-timeline-utils-*.js`): its groups in
// order, then the label without its status word, then that word's rank, as
// a string sort over the parts joined by NULs, which keeps an equal key's
// order of the list.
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
function renderSortKey(id: string, group: string): string {
  const text = label(id);
  const word = STATUS_WORDS.find((w) => text.endsWith(w));
  const key = (word ? text.slice(0, -word.length).trim() : text).toLowerCase();
  const groupIndex = DATABASE_EVENT_GROUPS.indexOf(
    group as (typeof DATABASE_EVENT_GROUPS)[number],
  );
  return [groupIndex, key, rank(word)].join("\0");
}

describe("DATABASE_EVENT_TYPES", () => {
  it("lists Render's 32 types in its menu's order, under its seven groups", () => {
    expect(DATABASE_EVENT_TYPE_IDS).toHaveLength(32);
    expect(new Set(DATABASE_EVENT_TYPE_IDS).size).toBe(32);
    expect(DATABASE_EVENT_TYPE_IDS.map(label)).toEqual([
      "Database Available",
      "Database Resumed",
      "Database Suspended",
      "Database Created",
      "Database Restarted",
      "Database Unavailable",
      "Backup Started",
      "Backup Completed",
      "Backup Failed",
      "Restore Succeeded",
      "Restore Failed",
      "WAL Archive Failed",
      "PITR Checkpoint Started",
      "PITR Checkpoint Completed",
      "PITR Checkpoint Failed",
      "Upgrade Started",
      "Upgrade Succeeded",
      "Upgrade Failed",
      "HA Failover",
      "HA Status Changed",
      "Read Replica Stale",
      "Read Replicas Changed",
      "Maintenance Started",
      "Maintenance Ended",
      "Connection Pool Changed",
      "Connection Pool Toggled",
      "Credentials Created",
      "Credentials Deleted",
      "Disk Autoscaling Changed",
      "Disk Size Changed",
      "Parameter Overrides Changed",
      "Plan Changed",
    ]);
  });

  it("is the order Render's sort gives its list", () => {
    // Render's own list order (`w`), which its sort keeps for equal keys.
    const renderList = [
      "DatabaseCreated",
      "DatabaseAvailable",
      "DatabaseUnavailable",
      "DatabaseRestarted",
      "SuspenderAdded",
      "SuspenderRemoved",
      "DatabaseBackupStarted",
      "DatabaseBackupCompleted",
      "DatabaseBackupFailed",
      "DatabaseRestoreSucceeded",
      "DatabaseRestoreFailed",
      "DatabaseWalArchiveFailed",
      "DatabasePitrCheckpointStarted",
      "DatabasePitrCheckpointCompleted",
      "DatabasePitrCheckpointFailed",
      "DatabaseUpgradeStarted",
      "DatabaseUpgradeSucceeded",
      "DatabaseUpgradeFailed",
      "DatabaseHAStatusChanged",
      "DatabaseClusterLeaderChanged",
      "ReadReplicasChanged",
      "DatabaseReadReplicaStale",
      "MaintenanceStarted",
      "MaintenanceEnded",
      "DatabasePlanChanged",
      "DatabaseDiskSizeGiBChanged",
      "DatabaseDiskAutoscalingEnabledChanged",
      "DatabaseConnectionPoolChanged",
      "DatabaseConnectionPoolEnabledChanged",
      "DatabaseParameterOverridesChanged",
      "DatabaseCredentialsCreated",
      "DatabaseCredentialsDeleted",
    ];
    const group = new Map(DATABASE_EVENT_TYPES.map((t) => [t.id, t.group]));
    const keyed = renderList.map((id) => ({
      id,
      key: renderSortKey(id, group.get(id) ?? ""),
    }));
    // Array.prototype.sort is stable, as lodash's sortBy.
    const sorted = [...keyed]
      .sort((a, b) => (a.key < b.key ? -1 : a.key > b.key ? 1 : 0))
      .map((k) => k.id);
    expect(DATABASE_EVENT_TYPE_IDS).toEqual(sorted);
  });

  it("maps each type to bex's, and the four bex never emits to none", () => {
    const unmapped = DATABASE_EVENT_TYPES.filter(
      (t) => t.bexTypes.length === 0,
    ).map((t) => t.id);
    expect(unmapped).toEqual([
      "MaintenanceStarted",
      "MaintenanceEnded",
      "DatabaseConnectionPoolChanged",
      "DatabaseParameterOverridesChanged",
    ]);
    const bexTypes = DATABASE_EVENT_TYPES.flatMap((t) => t.bexTypes);
    expect(new Set(bexTypes).size).toBe(bexTypes.length);
    expect(bexTypes).toHaveLength(28);
  });

  it("reads a suspend as Database Suspended and a resume as Database Resumed (w37/m1013)", () => {
    const byId = new Map(DATABASE_EVENT_TYPES.map((t) => [t.id, t]));
    expect(byId.get("SuspenderAdded")?.bexTypes).toEqual(["suspender_added"]);
    expect(byId.get("SuspenderRemoved")?.bexTypes).toEqual([
      "suspender_removed",
    ]);
    expect(databaseEventsInclude(["SuspenderAdded"])).toEqual({
      skip: false,
      include: ["suspender_added"],
    });
  });
});

describe("databaseEventTypesFromParam", () => {
  it("reads no et, or an empty one, as every type", () => {
    expect(databaseEventTypesFromParam(undefined)).toEqual(
      DATABASE_EVENT_TYPE_IDS,
    );
    expect(databaseEventTypesFromParam("")).toEqual(DATABASE_EVENT_TYPE_IDS);
  });

  it("keeps the ids the list has, in its order", () => {
    expect(
      databaseEventTypesFromParam(
        "DatabasePlanChanged,Bogus,DatabaseRestarted",
      ),
    ).toEqual(["DatabaseRestarted", "DatabasePlanChanged"]);
  });

  it("reads an et naming none of the list as nothing picked", () => {
    expect(databaseEventTypesFromParam("Bogus,DeployStarted")).toEqual([]);
  });
});

describe("databaseEventTypesToParam", () => {
  it("writes the picked ids in the list's order", () => {
    expect(
      databaseEventTypesToParam(["DatabasePlanChanged", "DatabaseRestarted"]),
    ).toBe("DatabaseRestarted,DatabasePlanChanged");
  });

  it("writes nothing while every type, or none, is picked", () => {
    expect(databaseEventTypesToParam(DATABASE_EVENT_TYPE_IDS)).toBeUndefined();
    expect(databaseEventTypesToParam([])).toBeUndefined();
  });
});

describe("databaseEventsInclude", () => {
  it("omits include while every type is picked", () => {
    expect(databaseEventsInclude(DATABASE_EVENT_TYPE_IDS)).toEqual({
      skip: false,
    });
  });

  it("reads the picked types' bex names, sorted", () => {
    expect(
      databaseEventsInclude(["DatabasePlanChanged", "DatabaseRestarted"]),
    ).toEqual({
      skip: false,
      include: ["plan_changed", "postgres_restarted"],
    });
  });

  it("reads nothing for no pick, or one of types bex never emits, never include: []", () => {
    expect(databaseEventsInclude([])).toEqual({ skip: true });
    expect(
      databaseEventsInclude(["MaintenanceStarted", "MaintenanceEnded"]),
    ).toEqual({ skip: true });
  });

  it("drops the types bex never emits from a pick holding others", () => {
    expect(
      databaseEventsInclude(["MaintenanceStarted", "DatabaseCreated"]),
    ).toEqual({ skip: false, include: ["postgres_created"] });
  });

  it("reads include once every type but one is picked", () => {
    const all = DATABASE_EVENT_TYPE_IDS.filter(
      (id) => id !== "DatabaseRestarted",
    );
    const { skip, include } = databaseEventsInclude(all);
    expect(skip).toBe(false);
    expect(include).toHaveLength(27);
    expect(include).not.toContain("postgres_restarted");
  });
});
