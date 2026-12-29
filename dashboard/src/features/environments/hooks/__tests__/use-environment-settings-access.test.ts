import { renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { useEnvironmentSettingsAccess } from "@/features/environments/hooks/use-environment-settings-access";
import {
  CREATE_REASON,
  contributorCapabilities,
  mockCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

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

// Render's rule (render.com/docs/inbound-ip-rules): a Developer changes
// "Non-protected environments only".
describe("useEnvironmentSettingsAccess by role and environment (w6/m1175)", () => {
  afterEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  });

  const all = [
    "name",
    "permissions",
    "cross-environment-connections",
    "environment-groups",
    "networking",
    "delete-environment",
  ];
  const withoutAdmins = [
    "name",
    "environment-groups",
    "networking",
    "delete-environment",
  ];
  const least = ["name", "environment-groups", "delete-environment"];
  const roles = {
    Admin: mockCapabilities(),
    Developer: mockCapabilities({ role: "DEVELOPER", canManage: false }),
    Contributor: contributorCapabilities(),
    Viewer: viewerCapabilities(),
  };
  const environments: Record<string, Partial<EnvironmentView>> = {
    open: {},
    "IP-restricted": {
      ipAllowListEntries: [{ cidrBlock: "10.0.0.0/8", description: "" }],
    },
    isolated: { networkIsolationEnabled: true, ipAllowListEntries: [] },
    protected: { protectedStatus: "protected" },
  };
  it.each([
    ["Admin", "open", all, undefined],
    ["Admin", "protected", all, undefined],
    ["Developer", "open", withoutAdmins, undefined],
    ["Developer", "IP-restricted", withoutAdmins, undefined],
    ["Developer", "isolated", withoutAdmins, undefined],
    [
      "Developer",
      "protected",
      least,
      "Only an admin can delete a protected environment.",
    ],
    ["Contributor", "open", least, CREATE_REASON],
    ["Contributor", "isolated", least, CREATE_REASON],
    ["Viewer", "open", least, CREATE_REASON],
    ["Viewer", "protected", least, CREATE_REASON],
  ] as const)(
    "shows %s of an environment that is %s its sections, and why it cannot be deleted",
    (role, kind, sections, deleteReason) => {
      vi.mocked(useCapabilities).mockReturnValue(roles[role]);
      const { result } = renderHook(() =>
        useEnvironmentSettingsAccess({ ...baseEnv, ...environments[kind] }),
      );
      expect(result.current.sections).toEqual(sections);
      expect(result.current.deleteReason).toBe(deleteReason);
    },
  );

  it("shows every section while the role is unknown", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ loaded: false, canCreate: false, canManage: false }),
    );
    const { result } = renderHook(() => useEnvironmentSettingsAccess(baseEnv));
    expect(result.current.sections).toEqual(all);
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
