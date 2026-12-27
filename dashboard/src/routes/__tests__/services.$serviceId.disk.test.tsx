import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import type { UseServerResult } from "@/features/services/hooks/use-server";
import type { ServiceView } from "@/features/services/types";

const mockUseServer = vi.fn<() => UseServerResult>();
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => mockUseServer(),
}));

vi.mock("@/features/services/hooks/use-disks", () => ({
  useDisk: () => ({
    disk: null,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useDiskSnapshots: () => ({
    snapshots: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
  useDiskSnapshotWarning: () => null,
  useDiskSnapshotHealth: () => ({
    warning: null,
    restore: null,
    refetch: vi.fn(),
  }),
  useDiskMutations: () => ({
    addDisk: vi.fn(),
    growDisk: vi.fn(),
    deleteDisk: vi.fn(),
    restoreSnapshot: vi.fn(),
    addError: null,
    clearAddError: vi.fn(),
    busy: false,
  }),
}));

import { Route as ServiceDiskRoute } from "../services.$serviceId.disk";
import { ServiceDiskTab } from "@/features/services/components/service-disk-tab";
import { Route as StaticDiskRoute } from "../static.$serviceId.disk";

function serverResult(
  service: Partial<ServiceView>,
  autoscaling?: UseServerResult["autoscaling"],
): UseServerResult {
  return {
    service: {
      id: "srv-1",
      name: "api",
      type: "web_service",
      plan: "starter",
      runningPlan: "starter",
      replicas: 1,
      ...service,
    } as ServiceView,
    autoscaling,
    loading: false,
    error: undefined,
    stale: false,
    refetch: vi.fn(async () => []),
  };
}

describe("ServiceDiskTab (w35/m825)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(useAdminOnlyActions).mockReturnValue(() => undefined);
  });

  it("threads runningPlan from useServer so a Free-running save-only upgrade disables Add Disk", () => {
    mockUseServer.mockReturnValue(
      serverResult({ plan: "starter", runningPlan: "free", replicas: 1 }),
    );

    render(<ServiceDiskTab serviceId="srv-1" />);

    expect(
      screen.getByText(/still running on the Free plan/i),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /add disk/i })).toBeDisabled();
  });

  // w3-routine/268: while a deploy already carries the saved plan, the tab says
  // so instead of asking for a second one; Add Disk stays locked as it was. So
  // does a save the operator has not flagged yet (w3-routine/276).
  it.each([
    {
      change: "upgrade",
      plan: "starter",
      runningPlan: "free",
      undeployed: false,
      applying: false,
      text: "This service is still running on the Free plan. You can add a disk when the current deploy finishes.",
    },
    {
      change: "upgrade",
      plan: "starter",
      runningPlan: "free",
      undeployed: true,
      applying: true,
      text: "This service is still running on the Free plan. You can add a disk when the current deploy finishes.",
    },
    {
      change: "upgrade",
      plan: "starter",
      runningPlan: "free",
      undeployed: true,
      applying: false,
      text: "This service is still running on the Free plan. Deploy the saved compute plan before adding a disk.",
    },
    {
      change: "downgrade",
      plan: "free",
      runningPlan: "starter",
      undeployed: true,
      applying: true,
      text: "A downgrade to the Free plan takes effect when the current deploy finishes. Disks require a paid compute plan.",
    },
    {
      change: "downgrade",
      plan: "free",
      runningPlan: "starter",
      undeployed: true,
      applying: false,
      text: "A downgrade to the Free plan is saved for the next deploy. Disks require a paid compute plan.",
    },
  ])(
    "$change with undeployedChanges=$undeployed, applying=$applying says when the plan applies",
    ({ plan, runningPlan, undeployed, applying, text }) => {
      mockUseServer.mockReturnValue(
        serverResult({
          plan,
          runningPlan,
          undeployedChanges: undeployed,
          undeployedChangesApplying: applying,
        }),
      );

      render(<ServiceDiskTab serviceId="srv-1" />);

      expect(screen.getByText(text)).toBeInTheDocument();
      expect(screen.getByRole("button", { name: /add disk/i })).toBeDisabled();
    },
  );

  it("threads autoscaling.enabled from useServer without an extra query", () => {
    mockUseServer.mockReturnValue(
      serverResult(
        { plan: "starter", runningPlan: "starter", replicas: 1 },
        {
          __typename: "Autoscaling",
          enabled: true,
          minInstances: 1,
          maxInstances: 3,
          targetCPUPercent: 60,
          targetMemoryPercent: null,
          disabledCPUPercent: null,
          disabledMemoryPercent: null,
          metricsUnavailable: false,
        },
      ),
    );

    render(<ServiceDiskTab serviceId="srv-1" />);

    expect(screen.getByText(/cannot use autoscaling/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /add disk/i })).toBeDisabled();
  });

  it("threads replicas from useServer so multi-instance services disable Add Disk", () => {
    mockUseServer.mockReturnValue(
      serverResult({ plan: "starter", runningPlan: "starter", replicas: 2 }),
    );

    render(<ServiceDiskTab serviceId="srv-1" />);

    expect(screen.getByText(/only run a single instance/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /add disk/i })).toBeDisabled();
  });

  it("keeps Add Disk enabled for a single-instance paid service with autoscaling off", () => {
    mockUseServer.mockReturnValue(
      serverResult(
        { plan: "starter", runningPlan: "starter", replicas: 1 },
        {
          __typename: "Autoscaling",
          enabled: false,
          minInstances: 1,
          maxInstances: 3,
          targetCPUPercent: null,
          targetMemoryPercent: null,
          disabledCPUPercent: null,
          disabledMemoryPercent: null,
          metricsUnavailable: false,
        },
      ),
    );

    render(<ServiceDiskTab serviceId="srv-1" />);

    expect(screen.getByRole("button", { name: /add disk/i })).toBeEnabled();
  });

  // w37/018: Render's Disk page has no range picker and keeps no range in its URL.
  it("declares no URL range search validator on the service or static Disk routes", () => {
    expect(ServiceDiskRoute.options.validateSearch).toBeUndefined();
    expect(StaticDiskRoute.options.validateSearch).toBeUndefined();
  });
});
