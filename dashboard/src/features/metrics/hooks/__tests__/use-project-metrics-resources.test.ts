import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderHook } from "@testing-library/react";
import { useProjectMetricsResources } from "../use-project-metrics-resources";

// What a project's Service Metrics page knows of the project (w2/m853): its
// members joined with the workspace's lists, each in its environment.

const reads = vi.hoisted(() => ({
  project: {} as Record<string, unknown>,
  environments: {} as Record<string, unknown>,
  services: {} as Record<string, unknown>,
  databases: {} as Record<string, unknown>,
  keyValues: {} as Record<string, unknown>,
}));
vi.mock("@/features/projects/hooks/use-project", () => ({
  useProject: () => reads.project,
}));
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: () => reads.environments,
}));
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => reads.services,
}));
vi.mock("@/features/databases/hooks/use-databases", () => ({
  useDatabases: () => reads.databases,
}));
vi.mock("@/features/keyvalue/hooks/use-key-values", () => ({
  useKeyValues: () => reads.keyValues,
}));

const env = (
  id: string,
  name: string,
  ids: {
    serviceIds?: string[];
    databaseIds?: string[];
    keyValueIds?: string[];
  },
) => ({
  id,
  name,
  serviceIds: [],
  databaseIds: [],
  keyValueIds: [],
  ...ids,
});

beforeEach(() => {
  const answered = { loading: false, error: undefined };
  reads.project = {
    ...answered,
    project: {
      // A service in no environment is the project's still.
      serviceIds: ["srv-web", "srv-loose"],
      databaseIds: ["dpg-main"],
      keyValueIds: [],
    },
  };
  reads.environments = {
    ...answered,
    environments: [
      env("evm-prod", "Production", {
        serviceIds: ["srv-web"],
        databaseIds: ["dpg-main"],
      }),
      env("evm-staging", "Staging", { keyValueIds: ["red-cache"] }),
    ],
  };
  reads.services = {
    ...answered,
    services: [
      {
        id: "srv-web",
        name: "web",
        type: "web_service",
        region: "oregon",
        environmentId: "evm-prod",
      },
      {
        id: "srv-loose",
        name: "loose",
        type: "cron_job",
        region: "oregon",
        environmentId: null,
      },
      // Another project's.
      { id: "srv-other", name: "other", type: "web_service", region: "oregon" },
    ],
  };
  reads.databases = {
    ...answered,
    databases: [
      { id: "dpg-main", name: "main-db", region: "frankfurt" },
      { id: "dpg-other", name: "other-db", region: "oregon" },
    ],
  };
  reads.keyValues = {
    ...answered,
    keyValues: [{ id: "red-cache", name: "cache", region: null }],
  };
});

describe("useProjectMetricsResources", () => {
  // The lists name two regions; every resource runs in bex's one data center
  // (ADR128 D5), so the page charts them all and reads no region.
  it("lists the project's resources, each with its kind and environment, whatever region it names", () => {
    const { result } = renderHook(() => useProjectMetricsResources("prj-1"));
    expect(result.current.resources).toEqual([
      {
        id: "srv-web",
        name: "web",
        type: "web_service",
        environmentId: "evm-prod",
      },
      {
        id: "srv-loose",
        name: "loose",
        type: "cron_job",
        environmentId: null,
      },
      {
        id: "dpg-main",
        name: "main-db",
        type: "postgres",
        environmentId: "evm-prod",
      },
      {
        id: "red-cache",
        name: "cache",
        type: "key_value",
        environmentId: "evm-staging",
      },
    ]);
    expect(result.current.environmentNames.get("evm-staging")).toBe("Staging");
    expect(result.current.loading).toBe(false);
    expect(result.current.failed).toBe(false);
  });

  it("is loading while any list has not answered, and failed when one failed", () => {
    reads.databases = { ...reads.databases, loading: true };
    const loading = renderHook(() => useProjectMetricsResources("prj-1"));
    expect(loading.result.current.loading).toBe(true);
    reads.databases = {
      ...reads.databases,
      loading: false,
      error: new Error("boom"),
    };
    const failed = renderHook(() => useProjectMetricsResources("prj-1"));
    expect(failed.result.current.failed).toBe(true);
  });
});
