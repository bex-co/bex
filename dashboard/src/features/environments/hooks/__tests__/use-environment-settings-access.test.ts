import { renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { useEnvironmentSettingsAccess } from "@/features/environments/hooks/use-environment-settings-access";
import { mockCapabilities } from "@/test/mocks/capabilities";

const workspace = { plan: "scale" };
vi.mock("@/features/workspaces/context", () => ({
  useWorkspace: () => ({ currentWorkspace: workspace }),
}));

const baseEnv: EnvironmentView = {
  id: "evm-1",
  projectId: "prj-1",
  name: "production",
  ownerId: "tea-1",
  createdAt: null,
  serviceIds: [],
  databaseIds: [],
  keyValueIds: [],
  envGroupIds: [],
  protectedStatus: "unprotected",
  networkIsolationEnabled: false,
  ipAllowListEntries: [{ cidrBlock: "0.0.0.0/0", description: "everywhere" }],
};

describe("useEnvironmentSettingsAccess renameReason (w6/m815)", () => {
  afterEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  });

  it("refuses a Developer renaming a protected environment with Render's admin-only sentence", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const { result } = renderHook(() =>
      useEnvironmentSettingsAccess({
        ...baseEnv,
        protectedStatus: "protected",
      }),
    );
    expect(result.current.renameReason).toBe(
      "This action is limited to admins.",
    );
  });

  it("allows an Admin to rename a protected environment", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "ADMIN", canManage: true }),
    );
    const { result } = renderHook(() =>
      useEnvironmentSettingsAccess({
        ...baseEnv,
        protectedStatus: "protected",
      }),
    );
    expect(result.current.renameReason).toBeUndefined();
  });

  it("allows a Developer to rename an unprotected environment, even when isolated", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const { result } = renderHook(() =>
      useEnvironmentSettingsAccess({
        ...baseEnv,
        protectedStatus: "unprotected",
        networkIsolationEnabled: true,
      }),
    );
    expect(result.current.renameReason).toBeUndefined();
  });

  it("gives a Viewer the role reason rather than the protected-environment reason", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({
        role: "VIEWER",
        canCreate: false,
        canManage: false,
      }),
    );
    const { result } = renderHook(() =>
      useEnvironmentSettingsAccess({
        ...baseEnv,
        protectedStatus: "protected",
      }),
    );
    expect(result.current.renameReason).toBe(result.current.createReason);
    expect(result.current.renameReason).toBeDefined();
    expect(result.current.renameReason).not.toBe(
      "This action is limited to admins.",
    );
  });
});

describe("useEnvironmentSettingsAccess permissionsGated (w41/m3)", () => {
  afterEach(() => {
    workspace.plan = "scale";
  });

  it.each([
    ["hobby", "unprotected", true],
    ["hobby", "protected", false],
    ["pro", "unprotected", false],
    ["scale", "unprotected", false],
  ])(
    "on %s, the Permissions card of an environment %s is gated: %s",
    (plan, protectedStatus, gated) => {
      workspace.plan = plan;
      const { result } = renderHook(() =>
        useEnvironmentSettingsAccess({ ...baseEnv, protectedStatus }),
      );
      expect(result.current.permissionsGated).toBe(gated);
    },
  );
});
