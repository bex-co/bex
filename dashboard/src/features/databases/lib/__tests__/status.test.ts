import { describe, it, expect } from "vitest";
import {
  toDatabaseView,
  toDatabaseViews,
  toDatabaseDetailView,
  deriveStatus,
  isConverging,
  computeStats,
  databaseQueryBlock,
} from "@/features/databases/lib/status";
import { platformLocked } from "@/features/services/lib/status";
import { statusLabel } from "@/features/databases/lib/labels";

const FSN1 = {
  __typename: "DataCenter" as const,
  id: "fsn1",
  name: "Falkenstein, Germany",
};

describe("toDatabaseViews", () => {
  it("maps wire Database nodes onto normalized views and drops nulls", () => {
    const views = toDatabaseViews([
      {
        __typename: "Database",
        expiresAt: null,
        id: "shop-db",
        name: "shop-db",
        plan: "basic-1gb",
        version: "16",
        status: "available",
        diskSizeGB: 5,
        diskAutoscalingEnabled: false,
        suspended: "not_suspended",
        createdAt: "2026-07-01T00:00:00Z",
        updatedAt: "2026-07-02T00:00:00Z",
        dataCenter: FSN1,
        public: true,
        blueprintId: null,
        projectId: "prj-shop",
      },
      null,
    ]);

    expect(views).toHaveLength(1);
    expect(views[0]).toEqual({
      id: "shop-db",
      name: "shop-db",
      status: "available",
      plan: "basic-1gb",
      version: "16",
      diskSizeGB: 5,
      createdAt: "2026-07-01T00:00:00Z",
      updatedAt: "2026-07-02T00:00:00Z",
      expiresAt: null,
      dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
      public: true,
      suspended: "not_suspended",
      blueprintId: null,
      projectId: "prj-shop",
    });
  });

  it("returns an empty list (not a crash) when data is undefined", () => {
    expect(toDatabaseViews(undefined)).toEqual([]);
  });

  it("falls back name->id and coerces missing nullable fields", () => {
    const v = toDatabaseView({
      __typename: "Database",
      expiresAt: null,
      id: "db1",
      name: null,
      plan: null,
      version: null,
      status: null,
      diskSizeGB: null,
      diskAutoscalingEnabled: null,
      suspended: null,
      createdAt: null,
      updatedAt: null,
      // An older bex-api answers no data center.
      dataCenter: null as never,
      public: null,
      blueprintId: null,
      projectId: null,
    });
    expect(v.name).toBe("db1");
    expect(v.status).toBe("");
    expect(v.plan).toBeNull();
    expect(v.public).toBe(false);
    expect(v.updatedAt).toBeNull();
    expect(v.dataCenter).toBeNull();
  });
});

describe("toDatabaseDetailView", () => {
  it("extends the list view with the detail-only fields", () => {
    const d = toDatabaseDetailView({
      __typename: "Database",
      expiresAt: null,
      statusReason: null,
      statusReasonCode: null,
      primaryPostgresID: null,
      ownerId: "tea-1",
      projectId: "prj-1",
      environmentId: "evm-1",
      id: "db1",
      name: "db1",
      plan: "free",
      version: "18",
      status: "available",
      databaseName: "db1",
      databaseUser: "db1_user",
      defaultUser: null,
      diskSizeGB: 1,
      diskAutoscalingEnabled: false,
      highAvailabilityEnabled: false,
      highAvailabilityRequested: null,
      highAvailabilityReady: null,
      suspended: "not_suspended",
      suspenders: [],
      createdAt: null,
      updatedAt: null,
      externalHost: "db1.db.bex.co",
      public: true,
      poolerEnabled: true,
      backupsEnabled: null,
      ipAllowList: null,
      dataCenter: FSN1,
      readReplicas: null,
      lastUpgradeRun: null,
      versionUpgradeAvailable: null,
      hasDatadogAPIKey: false,
      nextStorageIncreaseAt: null,
    });
    expect(d.ownerId).toBe("tea-1");
    // A primary's: a read replica's names its Postgres (w6/m1158).
    expect(d.primaryPostgresId).toBeNull();
    // The placement the topbar trail reads (w3-routine/234).
    expect(d.projectId).toBe("prj-1");
    expect(d.environmentId).toBe("evm-1");
    expect(d.databaseName).toBe("db1");
    expect(d.databaseUser).toBe("db1_user");
    expect(d.externalHost).toBe("db1.db.bex.co");
    expect(d.highAvailabilityEnabled).toBe(false);
    // An older bex-api with no spec-intent field reads as the observed state.
    expect(d.highAvailabilityRequested).toBe(false);
    expect(d.poolerEnabled).toBe(true);
    expect(d.dataCenter).toEqual({ id: "fsn1", name: "Falkenstein, Germany" });
  });

  it("normalizes the private-database empty-string externalHost to null (w6/052)", () => {
    const d = toDatabaseDetailView({
      __typename: "Database",
      expiresAt: null,
      statusReason: null,
      statusReasonCode: null,
      primaryPostgresID: null,
      ownerId: "tea-1",
      projectId: null,
      environmentId: null,
      id: "db3",
      name: "db3",
      plan: "free",
      version: "18",
      status: "available",
      databaseName: "db3",
      databaseUser: "db3_user",
      defaultUser: null,
      diskSizeGB: 1,
      diskAutoscalingEnabled: false,
      highAvailabilityEnabled: false,
      highAvailabilityRequested: null,
      highAvailabilityReady: null,
      suspended: "not_suspended",
      suspenders: [],
      createdAt: null,
      updatedAt: null,
      // bex-api sends "" (not null) when public access is off.
      externalHost: "",
      public: false,
      poolerEnabled: null,
      backupsEnabled: null,
      ipAllowList: null,
      dataCenter: FSN1,
      readReplicas: null,
      lastUpgradeRun: null,
      versionUpgradeAvailable: null,
      hasDatadogAPIKey: false,
      nextStorageIncreaseAt: null,
    });
    expect(d.externalHost).toBeNull();
  });

  it("carries the API's data center through, as the API names it (w10/m1021)", () => {
    const d = toDatabaseDetailView({
      __typename: "Database",
      expiresAt: null,
      statusReason: null,
      statusReasonCode: null,
      primaryPostgresID: null,
      ownerId: "tea-1",
      projectId: null,
      environmentId: null,
      id: "db2",
      name: "db2",
      plan: "free",
      version: "18",
      status: "available",
      databaseName: "db2",
      databaseUser: "db2_user",
      defaultUser: null,
      diskSizeGB: 1,
      diskAutoscalingEnabled: false,
      highAvailabilityEnabled: false,
      highAvailabilityRequested: null,
      highAvailabilityReady: null,
      suspended: "not_suspended",
      suspenders: [],
      createdAt: null,
      updatedAt: null,
      externalHost: null,
      public: false,
      poolerEnabled: null,
      backupsEnabled: null,
      ipAllowList: null,
      dataCenter: {
        __typename: "DataCenter",
        id: "xyz9",
        name: "Elsewhere, Mars",
      },
      readReplicas: null,
      lastUpgradeRun: null,
      versionUpgradeAvailable: null,
      hasDatadogAPIKey: false,
      nextStorageIncreaseAt: null,
    });
    expect(d.dataCenter).toEqual({ id: "xyz9", name: "Elsewhere, Mars" });
    expect(d).not.toHaveProperty("region");
  });

  // w5/079: the card translates by code, so dropping it here would silently
  // show bex-api's English sentence in every language.
  it("carries an unavailable database's reason and its code", () => {
    const d = toDatabaseDetailView({
      __typename: "Database",
      expiresAt: null,
      statusReason: "The connection pooler could not be provisioned.",
      statusReasonCode: "PoolerFailed",
      primaryPostgresID: null,
      ownerId: "tea-1",
      projectId: null,
      environmentId: null,
      id: "db4",
      name: "db4",
      plan: "free",
      version: "18",
      status: "unavailable",
      databaseName: "db4",
      databaseUser: "db4_user",
      defaultUser: null,
      diskSizeGB: 1,
      diskAutoscalingEnabled: false,
      highAvailabilityEnabled: false,
      highAvailabilityRequested: null,
      highAvailabilityReady: null,
      suspended: "not_suspended",
      suspenders: [],
      createdAt: null,
      updatedAt: null,
      externalHost: null,
      public: false,
      poolerEnabled: true,
      backupsEnabled: null,
      ipAllowList: null,
      dataCenter: FSN1,
      readReplicas: null,
      lastUpgradeRun: null,
      versionUpgradeAvailable: null,
      hasDatadogAPIKey: false,
      nextStorageIncreaseAt: null,
    });
    expect(d.statusReason).toBe(
      "The connection pooler could not be provisioned.",
    );
    expect(d.statusReasonCode).toBe("PoolerFailed");
  });

  it("carries the server's storage cooldown through to the view", () => {
    const at = "2026-12-09T14:00:00Z";
    const base = {
      __typename: "Database" as const,
      expiresAt: null,
      statusReason: null,
      statusReasonCode: null,
      primaryPostgresID: null,
      ownerId: "tea-1",
      projectId: null,
      environmentId: null,
      id: "db5",
      name: "db5",
      plan: "basic-1gb",
      version: "18",
      status: "available",
      databaseName: "db5",
      databaseUser: "db5_user",
      defaultUser: null,
      diskSizeGB: 10,
      diskAutoscalingEnabled: false,
      highAvailabilityEnabled: false,
      highAvailabilityRequested: null,
      highAvailabilityReady: null,
      suspended: "not_suspended",
      suspenders: [],
      createdAt: null,
      updatedAt: null,
      externalHost: null,
      public: false,
      poolerEnabled: true,
      backupsEnabled: null,
      ipAllowList: null,
      region: null,
      dataCenter: FSN1,
      readReplicas: null,
      lastUpgradeRun: null,
      versionUpgradeAvailable: null,
      hasDatadogAPIKey: false,
    };
    expect(
      toDatabaseDetailView({ ...base, nextStorageIncreaseAt: at })
        .nextStorageIncreaseAt,
    ).toBe(at);
    expect(
      toDatabaseDetailView({ ...base, nextStorageIncreaseAt: null })
        .nextStorageIncreaseAt,
    ).toBeNull();
    // A read replica names its Postgres, whose pages its own link (w6/m1158).
    expect(
      toDatabaseDetailView({
        ...base,
        nextStorageIncreaseAt: null,
        primaryPostgresID: "dpg-main",
      }).primaryPostgresId,
    ).toBe("dpg-main");
  });
});

describe("deriveStatus", () => {
  it("maps Render's status enum to a badge key + variant, case-insensitively", () => {
    expect(
      deriveStatus({ status: "available", suspended: "not_suspended" }),
    ).toEqual({
      key: "available",
      variant: "default",
    });
    expect(
      deriveStatus({ status: "Creating", suspended: "not_suspended" }),
    ).toEqual({
      key: "creating",
      variant: "outline",
    });
    expect(
      deriveStatus({ status: "unavailable", suspended: "not_suspended" }),
    ).toEqual({
      key: "unavailable",
      variant: "destructive",
    });
  });

  it("lets suspension win over the status enum — via suspended flag or wire status", () => {
    expect(
      deriveStatus({ status: "available", suspended: "suspended" }),
    ).toEqual({
      key: "suspended",
      variant: "secondary",
    });
    expect(
      deriveStatus({ status: "suspended", suspended: "not_suspended" }),
    ).toEqual({
      key: "suspended",
      variant: "secondary",
    });
  });

  it("falls back to unknown for an unrecognized status", () => {
    expect(
      deriveStatus({ status: "weird", suspended: "not_suspended" }),
    ).toEqual({
      key: "unknown",
      variant: "outline",
    });
  });
});

describe("config_restart (w4/m137)", () => {
  it("reads Restarting, never Unknown, and keeps the page polling", () => {
    const db = { status: "config_restart", suspended: "not_suspended" };
    expect(deriveStatus(db)).toEqual({ key: "restarting", variant: "outline" });
    expect(statusLabel(db)).toBe("databases.statusRestarting");
    expect(isConverging(db)).toBe(true);
    expect(isConverging({ status: "upgrading" })).toBe(true);
  });
});

describe("recovery statuses (w6/m731)", () => {
  it("reads Render's Recovery In Progress and keeps the page polling", () => {
    const db = { status: "recovery_in_progress", suspended: "not_suspended" };
    expect(deriveStatus(db)).toEqual({ key: "recovering", variant: "outline" });
    expect(statusLabel(db)).toBe("databases.statusRecovering");
    expect(isConverging(db)).toBe(true);
    expect(databaseQueryBlock(deriveStatus(db).key)).toBe("recovering");
  });

  it("reads Render's Recovery Failed as a failure that stops polling", () => {
    const db = { status: "recovery_failed", suspended: "not_suspended" };
    expect(deriveStatus(db)).toEqual({
      key: "recoveryFailed",
      variant: "destructive",
    });
    expect(statusLabel(db)).toBe("databases.statusRecoveryFailed");
    expect(isConverging(db)).toBe(false);
    // A failed recovery never becomes available, so the console says so
    // instead of sending SQL to a cluster that does not exist (w6/203).
    expect(databaseQueryBlock(deriveStatus(db).key)).toBe("recoveryFailed");
  });

  it("leaves an unavailable database's SQL to the server, which may recover", () => {
    const db = { status: "unavailable", suspended: "not_suspended" };
    expect(databaseQueryBlock(deriveStatus(db).key)).toBeNull();
  });

  it("lets suspension win over a recovery status", () => {
    expect(
      deriveStatus({ status: "recovery_in_progress", suspended: "suspended" })
        .key,
    ).toBe("suspended");
  });
});

describe("isConverging", () => {
  it("is true only while creating", () => {
    expect(isConverging({ status: "creating" })).toBe(true);
    expect(isConverging({ status: "available" })).toBe(false);
    expect(isConverging({ status: "unavailable" })).toBe(false);
  });
});

describe("computeStats", () => {
  it("counts total / available / creating, excluding suspended from available", () => {
    const stats = computeStats([
      { status: "available", suspended: "not_suspended" },
      { status: "available", suspended: "not_suspended" },
      { status: "available", suspended: "suspended" },
      { status: "creating", suspended: "not_suspended" },
      { status: "unavailable", suspended: "not_suspended" },
    ] as unknown as Parameters<typeof computeStats>[0]);
    expect(stats).toEqual({ total: 5, available: 2, creating: 1 });
  });
});

describe("databaseQueryBlock (w4/177)", () => {
  it("blocks only the known not-serving lifecycle states", () => {
    expect(databaseQueryBlock("suspended")).toBe("suspended");
    expect(databaseQueryBlock("creating")).toBe("creating");
    expect(databaseQueryBlock("upgrading")).toBe("upgrading");
    expect(databaseQueryBlock("restarting")).toBe("restarting");
    // Available runs; unavailable/unknown are left to the server's answer.
    expect(databaseQueryBlock("available")).toBeNull();
    expect(databaseQueryBlock("unavailable")).toBeNull();
    expect(databaseQueryBlock("unknown")).toBeNull();
  });
});

describe("toDatabaseDetailView high availability (w2/059) and holds (w1/305)", () => {
  const node = (
    enabled: boolean | null,
    requested: boolean | null,
    ready: boolean | null,
    suspenders: string[] = [],
  ) =>
    toDatabaseDetailView({
      __typename: "Database",
      expiresAt: null,
      statusReason: null,
      statusReasonCode: null,
      primaryPostgresID: null,
      ownerId: "tea-1",
      projectId: null,
      environmentId: null,
      id: "db",
      name: "db",
      plan: "1c-2g",
      version: "18",
      status: "creating",
      databaseName: "db",
      databaseUser: "db_user",
      defaultUser: null,
      diskSizeGB: 10,
      diskAutoscalingEnabled: false,
      highAvailabilityEnabled: enabled,
      highAvailabilityRequested: requested,
      highAvailabilityReady: ready,
      suspended: "not_suspended",
      suspenders,
      createdAt: null,
      updatedAt: null,
      externalHost: null,
      public: true,
      poolerEnabled: false,
      backupsEnabled: null,
      ipAllowList: null,
      dataCenter: FSN1,
      readReplicas: null,
      lastUpgradeRun: null,
      versionUpgradeAvailable: null,
      hasDatadogAPIKey: false,
      nextStorageIncreaseAt: null,
    });

  it("treats the wire's enabled field as the request and ready as the standby", () => {
    // Enabling: the API already says enabled (as on Render); no standby yet.
    const starting = node(true, true, false);
    expect(starting.highAvailabilityRequested).toBe(true);
    expect(starting.highAvailabilityEnabled).toBe(false);
    // Disabling: the request is off while the standby still runs.
    const stopping = node(false, false, true);
    expect(stopping.highAvailabilityRequested).toBe(false);
    expect(stopping.highAvailabilityEnabled).toBe(true);
  });

  it("still reads an older API, whose enabled field was the observed value", () => {
    // Requested on, standby not up yet: older API said enabled=false.
    const old = node(false, true, null);
    expect(old.highAvailabilityEnabled).toBe(false);
    expect(old.highAvailabilityRequested).toBe(true);
  });

  // w1/305: the storage-full notice sends its owner to Resume Database, so an
  // `admin` hold must not hide the button.
  it("locks Suspend and Resume for a billing hold alone", () => {
    const locked = (suspenders: string[]) =>
      platformLocked(node(false, false, false, suspenders));
    expect(locked(["billing"])).toBe(true);
    expect(locked(["admin"])).toBe(false);
    expect(locked(["user"])).toBe(false);
    expect(locked([])).toBe(false);
  });
});
