import { describe, expect, it } from "vitest";
import {
  toDatabaseRow,
  toEnvGroupRow,
  toKeyValueRow,
  toSandboxGroupRow,
  toServiceRow,
} from "../use-grouped-resources";

/** A data center the API answers (ADR128), carried onto the row as it is. */
const ELSEWHERE = { id: "xyz9", name: "Elsewhere, Mars" };

describe("Project resource metadata normalization", () => {
  it("uses authoritative service facts and never substitutes createdAt", () => {
    const row = toServiceRow({
      id: "srv-api",
      name: "API",
      runtime: "node",
      region: "oregon",
      dataCenter: ELSEWHERE,
      createdAt: "2026-01-01T00:00:00Z",
      updatedAt: "2026-07-01T00:00:00Z",
    } as never);

    expect(row.runtime).toBe("Node");
    // The Data center column reads the service's data center, never its
    // Render region (w10/m1021).
    expect(row.dataCenter).toEqual(ELSEWHERE);
    expect(row).not.toHaveProperty("region");
    expect(row.updatedAt).toBe("2026-07-01T00:00:00Z");
    expect(row.updatedAt).not.toBe(row.createdAt);
  });

  it("keeps missing service runtime, data center, and updatedAt unavailable", () => {
    const row = toServiceRow({
      id: "srv-legacy",
      name: "Legacy",
      runtime: null,
      dataCenter: null,
      createdAt: "2026-01-01T00:00:00Z",
      updatedAt: null,
    } as never);

    expect(row.runtime).toBeNull();
    expect(row.dataCenter).toBeNull();
    expect(row.updatedAt).toBeNull();
  });

  it("names a static site's runtime Static even though the server sends none (w4/481)", () => {
    const base = {
      id: "srv-s",
      name: "Site",
      runtime: "",
      dataCenter: ELSEWHERE,
      createdAt: "2026-01-01T00:00:00Z",
      updatedAt: null,
    };
    expect(
      toServiceRow({ ...base, type: "static_site" } as never).runtime,
    ).toBe("Static");
    expect(
      toServiceRow({ ...base, type: "web_service" } as never).runtime,
    ).toBeNull();
  });

  it("maps datastore product versions and leaves Env Group placement unknown", () => {
    expect(
      toDatabaseRow({
        id: "dpg-main",
        name: "Main DB",
        version: "16",
        createdAt: null,
        updatedAt: null,
        dataCenter: ELSEWHERE,
      } as never),
    ).toMatchObject({ runtime: "PostgreSQL 16", dataCenter: ELSEWHERE });
    expect(
      toKeyValueRow({
        id: "red-cache",
        name: "Cache",
        version: "8.1",
        createdAt: null,
        updatedAt: null,
        dataCenter: ELSEWHERE,
      } as never),
    ).toMatchObject({ runtime: "Valkey 8.1", dataCenter: ELSEWHERE });
    expect(
      toEnvGroupRow({
        id: "evg-shared",
        name: "Shared",
        createdAt: null,
        updatedAt: null,
      } as never),
    ).toMatchObject({ runtime: null, dataCenter: null });
  });

  // w10/m1021: a sandbox group's row names the data center its wire answer
  // carries, without the wire's __typename.
  it("carries a sandbox group's data center from the wire", () => {
    const row = toSandboxGroupRow({
      __typename: "SandboxGroup",
      id: "sbg-agents",
      name: "agents",
      region: "oregon",
      dataCenter: { __typename: "DataCenter", ...ELSEWHERE },
    } as never);
    expect(row.runtime).toBeNull();
    expect(row.dataCenter).toStrictEqual(ELSEWHERE);
  });
});
