import { describe, it, expect } from "vitest";
import {
  toKeyValueView,
  toKeyValueViews,
  deriveStatus,
  isConverging,
  computeStats,
} from "@/features/keyvalue/lib/status";
import { statusLabel } from "@/features/keyvalue/lib/labels";

const FSN1 = {
  __typename: "DataCenter" as const,
  id: "fsn1",
  name: "Falkenstein, Germany",
};

describe("toKeyValueViews", () => {
  it("maps wire KeyValue nodes onto normalized views and drops nulls", () => {
    const views = toKeyValueViews([
      {
        __typename: "KeyValue",
        id: "sessions-cache",
        name: "sessions-cache",
        plan: "starter",
        version: "8",
        status: "available",
        suspended: "not_suspended",
        createdAt: "2026-07-01T00:00:00Z",
        updatedAt: "2026-07-02T00:00:00Z",
        dataCenter: FSN1,
        externalHost: "sessions-cache.kv.bex.co",
        public: true,
        blueprintId: null,
        projectId: "prj-shop",
      },
      null,
    ]);

    expect(views).toHaveLength(1);
    expect(views[0]).toEqual({
      id: "sessions-cache",
      name: "sessions-cache",
      status: "available",
      plan: "starter",
      version: "8",
      createdAt: "2026-07-01T00:00:00Z",
      updatedAt: "2026-07-02T00:00:00Z",
      externalHost: "sessions-cache.kv.bex.co",
      public: true,
      suspended: false,
      dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
      statusReason: null,
      statusReasonCode: null,
      blueprintId: null,
      projectId: "prj-shop",
    });
  });

  it("returns an empty list (not a crash) when data is undefined", () => {
    expect(toKeyValueViews(undefined)).toEqual([]);
  });

  it("falls back name->id, coerces missing nullable fields, and derives suspended from the string enum", () => {
    const v = toKeyValueView({
      __typename: "KeyValue",
      id: "kv1",
      name: null,
      plan: null,
      version: null,
      status: null,
      suspended: "suspended",
      createdAt: null,
      updatedAt: null,
      dataCenter: FSN1,
      externalHost: null,
      public: null,
      blueprintId: null,
      projectId: null,
    });
    expect(v.name).toBe("kv1");
    expect(v.status).toBe("");
    expect(v.plan).toBeNull();
    expect(v.public).toBe(false);
    expect(v.suspended).toBe(true);
    expect(v.updatedAt).toBeNull();
  });

  it("normalizes the private-store empty-string externalHost to null (w6/052)", () => {
    // bex-api sends "" (not null) when public access is off.
    const v = toKeyValueView({
      __typename: "KeyValue",
      id: "kv1",
      name: "kv1",
      plan: "starter",
      version: "8",
      status: "available",
      suspended: "not_suspended",
      createdAt: null,
      updatedAt: null,
      dataCenter: FSN1,
      externalHost: "",
      public: false,
      blueprintId: null,
      projectId: null,
    });
    expect(v.externalHost).toBeNull();
  });

  // w4/641: the detail read's owner reaches the view the page adopts from.
  it("carries the detail read's owning workspace onto the view", () => {
    const v = toKeyValueView({
      __typename: "KeyValue",
      id: "kv1",
      name: "kv1",
      ownerId: "tea-2",
      projectId: null,
      environmentId: null,
      plan: "starter",
      version: "8",
      status: "available",
      statusReason: null,
      statusReasonCode: null,
      suspended: "not_suspended",
      suspenders: [],
      createdAt: null,
      updatedAt: null,
      externalHost: null,
      public: false,
      dataCenter: FSN1,
      maxmemoryPolicy: null,
      persistenceMode: null,
      internalAuth: false,
      externalCertificate: null,
      inMemory: true,
    });
    expect(v.ownerId).toBe("tea-2");
    // A store in no project reads null, not "not selected" (w3-routine/234).
    expect(v.projectId).toBeNull();
    expect(v.environmentId).toBeNull();
    expect(v.inMemory).toBe(true);
    expect(v.billingSuspended).toBe(false);
  });
});

describe("deriveStatus", () => {
  it("maps Render's status enum to a badge key + variant, case-insensitively", () => {
    expect(deriveStatus({ status: "available", suspended: false })).toEqual({
      key: "available",
      variant: "default",
    });
    expect(deriveStatus({ status: "Creating", suspended: false })).toEqual({
      key: "creating",
      variant: "outline",
    });
    expect(deriveStatus({ status: "unavailable", suspended: false })).toEqual({
      key: "unavailable",
      variant: "destructive",
    });
  });

  it("lets suspension win over the status enum — via suspended flag or wire status", () => {
    expect(deriveStatus({ status: "available", suspended: true })).toEqual({
      key: "suspended",
      variant: "secondary",
    });
    expect(deriveStatus({ status: "suspended", suspended: false })).toEqual({
      key: "suspended",
      variant: "secondary",
    });
  });

  it("falls back to unknown for an unrecognized status", () => {
    expect(deriveStatus({ status: "weird", suspended: false })).toEqual({
      key: "unknown",
      variant: "outline",
    });
  });
});

describe("config_restart (w4/m137)", () => {
  it("reads Restarting, never Unknown, and keeps the page polling", () => {
    const store = { status: "config_restart", suspended: false };
    expect(deriveStatus(store)).toEqual({
      key: "restarting",
      variant: "outline",
    });
    expect(statusLabel(store)).toBe("keyvalue.statusRestarting");
    expect(isConverging(store)).toBe(true);
  });

  it("still reads a first provision as Creating", () => {
    expect(deriveStatus({ status: "creating", suspended: false }).key).toBe(
      "creating",
    );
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
      { status: "available", suspended: false },
      { status: "available", suspended: false },
      { status: "available", suspended: true },
      { status: "creating", suspended: false },
      { status: "unavailable", suspended: false },
    ] as unknown as Parameters<typeof computeStats>[0]);
    expect(stats).toEqual({ total: 5, available: 2, creating: 1 });
  });
});
