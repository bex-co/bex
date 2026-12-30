import { describe, it, expect, vi, beforeEach } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { toast } from "sonner";

const mockUseQuery = vi.fn();
const mockUseMutation = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
  useApolloClient: () => ({ query: vi.fn(async () => ({})) }),
}));

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}));

vi.mock("@/common/hooks/use-translations", () => ({
  useTranslations: () => ({
    t: (k: string, values?: Record<string, unknown>) =>
      values ? `${k} ${JSON.stringify(values)}` : k,
  }),
}));

import {
  useDisk,
  useDiskMutations,
  useDiskSnapshotHealth,
  useDiskSnapshotWarning,
  useDiskSnapshots,
} from "@/features/services/hooks/use-disks";
import {
  CONVERGING_POLL_INTERVAL_MS,
  RESOURCE_POLL_INTERVAL_MS,
} from "@/common/lib/polling";

beforeEach(() => {
  vi.clearAllMocks();
  mockUseMutation.mockReturnValue([vi.fn()]);
});

// The Disk tab has nothing to render for a diskless service except its add
// form, so the caller shows a skeleton while `loading`. This query is
// cache-and-network AND polls, so Apollo raises `loading` again on every
// background refetch — which swapped the open add form for a skeleton and
// destroyed the mount path the tenant was typing.
//
// Caught on production 2026-08-24: the form vanished ~2s after opening, with
// the skeleton appearing in the same frame. `loading` must therefore mean
// "nothing to show yet", not "a request is in flight".
describe("useDisk loading semantics", () => {
  it("reports loading before the first result arrives", () => {
    mockUseQuery.mockReturnValue({ data: undefined, loading: true, error: undefined, refetch: vi.fn() });

    const { result } = renderHook(() => useDisk("srv-1"));

    expect(result.current.loading).toBe(true);
    expect(result.current.disk).toBeNull();
  });

  it("does NOT report loading during a background refetch of a diskless service", () => {
    // Apollo's shape mid-poll: data already delivered, request in flight again.
    mockUseQuery.mockReturnValue({ data: { disks: [] }, loading: true, error: undefined, refetch: vi.fn() });

    const { result } = renderHook(() => useDisk("srv-1"));

    // An empty list is a real answer — "this service has no disk" — not a
    // pending one. Reporting loading here is what unmounted the add form.
    expect(result.current.loading).toBe(false);
    expect(result.current.disk).toBeNull();
  });

  it("does NOT report loading during a background refetch of a service with a disk", () => {
    mockUseQuery.mockReturnValue({
      data: { disks: [{ id: "dsk-1", name: "data", mountPath: "/var/data", sizeGB: 10, serviceId: "srv-1" }] },
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useDisk("srv-1"));

    expect(result.current.loading).toBe(false);
    expect(result.current.disk?.mountPath).toBe("/var/data");
  });

  // GraphQL marks every field nullable; the hook is the boundary that asserts
  // a well-formed disk so no component has to defend against a null mount path.
  it("normalizes a partially-null disk rather than passing nulls through", () => {
    mockUseQuery.mockReturnValue({
      data: { disks: [{ id: null, name: null, mountPath: null, sizeGB: null, serviceId: null }] },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useDisk("srv-1"));

    expect(result.current.disk).toEqual({ id: "", name: "", mountPath: "", sizeGB: 0, serviceId: "" });
  });
});

describe("useDiskSnapshots loading semantics", () => {
  it("does NOT report loading during a background refetch, so the list never flashes a skeleton", () => {
    mockUseQuery.mockReturnValue({
      data: { diskSnapshots: [{ createdAt: "2026-08-24T02:00:00Z", snapshotKey: "k1", instanceId: "srv-1" }] },
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useDiskSnapshots("dsk-1"));

    expect(result.current.loading).toBe(false);
    expect(result.current.snapshots).toHaveLength(1);
  });

  it("drops a snapshot with no key rather than rendering an unrestorable row", () => {
    mockUseQuery.mockReturnValue({
      data: { diskSnapshots: [{ createdAt: "2026-08-24T02:00:00Z", snapshotKey: null, instanceId: "srv-1" }] },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useDiskSnapshots("dsk-1"));

    // snapshotKey is the argument to restore; a row without one is a button
    // that cannot work.
    expect(result.current.snapshots).toEqual([]);
  });
});

// w6/m152: the card warns only on a verdict it can render. Anything else —
// on schedule, loading, an error, an unknown state from another server
// version, or overdue with no due time — shows the list alone.
describe("useDiskSnapshotWarning", () => {
  const reply = (diskSnapshotHealth: unknown) =>
    mockUseQuery.mockReturnValue({ data: { diskSnapshotHealth }, loading: false, error: undefined });
  const warningFor = () => renderHook(() => useDiskSnapshotWarning("dsk-1")).result.current;

  it("passes overdue and unavailable through", () => {
    reply({ state: "overdue", dueBy: "2026-10-22T10:00:00Z" });
    expect(warningFor()).toEqual({ state: "overdue", dueBy: "2026-10-22T10:00:00Z" });
    reply({ state: "unavailable", dueBy: null });
    expect(warningFor()).toEqual({ state: "unavailable" });
  });

  it("passes a failed attempt's stage through, and an unknown one as other", () => {
    reply({ state: "failing", reason: "upload", dueBy: "2026-10-22T10:00:00Z" });
    expect(warningFor()).toEqual({ state: "failing", stage: "upload" });
    reply({ state: "failing", reason: "quota", dueBy: "2026-10-22T10:00:00Z" });
    expect(warningFor()).toEqual({ state: "failing", stage: "other" });
  });

  it("is null when on schedule, unknown, overdue without a due time, or unanswered", () => {
    for (const health of [
      { state: "ok", dueBy: "2026-10-22T10:00:00Z" },
      { state: "paused", dueBy: "" },
      { state: "overdue", dueBy: null },
      null,
    ]) {
      reply(health);
      expect(warningFor()).toBeNull();
    }
  });

  it("does not ask for a diskless service", () => {
    renderHook(() => useDiskSnapshotWarning(null));
    expect(mockUseQuery).toHaveBeenLastCalledWith(expect.anything(), expect.objectContaining({ skip: true }));
  });
});

describe("useDiskSnapshotHealth restore lifecycle & polling (w35/m826)", () => {
  it("projects pending/running/failed/succeeded restore states and ignores idle", () => {
    const startPolling = vi.fn();
    const stopPolling = vi.fn();
    const reply = (restore: unknown) =>
      mockUseQuery.mockReturnValue({
        data: { diskSnapshotHealth: { state: "ok", reason: "", dueBy: null, restore } },
        loading: false,
        error: undefined,
        refetch: vi.fn(),
        startPolling,
        stopPolling,
      });

    reply({ state: "idle", reason: "", message: "", requestedAt: null, completedAt: null });
    expect(renderHook(() => useDiskSnapshotHealth("dsk-1")).result.current.restore).toBeNull();
    expect(startPolling).toHaveBeenLastCalledWith(RESOURCE_POLL_INTERVAL_MS);

    reply({
      state: "pending",
      reason: "DiskRestorePending",
      message: "stopping service",
      requestedAt: "2026-12-07T10:00:00Z",
      completedAt: null,
    });
    expect(renderHook(() => useDiskSnapshotHealth("dsk-1")).result.current.restore).toEqual({
      state: "pending",
      reason: "DiskRestorePending",
      message: "stopping service",
      requestedAt: "2026-12-07T10:00:00Z",
      completedAt: null,
    });
    expect(startPolling).toHaveBeenLastCalledWith(CONVERGING_POLL_INTERVAL_MS);

    reply({
      state: "running",
      reason: "DiskRestoreRunning",
      message: "restoring disk",
      requestedAt: "2026-12-07T10:00:00Z",
      completedAt: null,
    });
    expect(renderHook(() => useDiskSnapshotHealth("dsk-1")).result.current.restore?.state).toBe("running");
    expect(startPolling).toHaveBeenLastCalledWith(CONVERGING_POLL_INTERVAL_MS);

    reply({
      state: "failed",
      reason: "DiskRestoreFailed",
      message: "restore failed",
      requestedAt: "2026-12-07T10:00:00Z",
      completedAt: "2026-12-07T10:02:00Z",
    });
    expect(renderHook(() => useDiskSnapshotHealth("dsk-1")).result.current.restore).toEqual({
      state: "failed",
      reason: "DiskRestoreFailed",
      message: "restore failed",
      requestedAt: "2026-12-07T10:00:00Z",
      completedAt: "2026-12-07T10:02:00Z",
    });
    expect(startPolling).toHaveBeenLastCalledWith(RESOURCE_POLL_INTERVAL_MS);

    reply({
      state: "succeeded",
      reason: "DiskRestored",
      message: "restored",
      requestedAt: "2026-12-07T10:00:00Z",
      completedAt: "2026-12-07T10:03:00Z",
    });
    expect(renderHook(() => useDiskSnapshotHealth("dsk-1")).result.current.restore?.state).toBe("succeeded");
    expect(startPolling).toHaveBeenLastCalledWith(RESOURCE_POLL_INTERVAL_MS);
  });
});

// Render's dashboard asks for no disk name and sends `disk`, from its Disk
// page and its create form alike; bex's Disk tab and create form do too
// (w4/m652), so the two never name a disk differently.
describe("useDiskMutations.addDisk", () => {
  it("names the disk `disk`, as Render's dashboard does", async () => {
    const mutate = vi.fn().mockResolvedValue({ data: { addDisk: { id: "dsk-1" } } });
    mockUseMutation.mockReturnValue([mutate]);
    const refetch = vi.fn().mockResolvedValue(undefined);
    const { result } = renderHook(() => useDiskMutations("srv-1", refetch));

    await act(async () => {
      expect(await result.current.addDisk({ mountPath: "/var/data", sizeGB: 10 })).toBe(true);
    });

    expect(mutate).toHaveBeenCalledWith({
      variables: { serviceId: "srv-1", name: "disk", mountPath: "/var/data", sizeGB: 10 },
    });
  });

  it("maps a raced PROTECTED_ENVIRONMENT_ADMIN_REQUIRED refusal to the admin-only reason", async () => {
    const refusal = new CombinedGraphQLErrors({
      errors: [
        {
          message: "only workspace Admins can create resources in a protected environment",
          extensions: { code: "PROTECTED_ENVIRONMENT_ADMIN_REQUIRED" },
        },
      ],
    } as never);
    mockUseMutation.mockReturnValue([vi.fn().mockRejectedValue(refusal)]);
    const refetch = vi.fn().mockResolvedValue(undefined);
    const { result } = renderHook(() => useDiskMutations("srv-1", refetch));

    await act(async () => {
      expect(await result.current.addDisk({ mountPath: "/var/data", sizeGB: 10 })).toBe(false);
    });

    expect(result.current.addError).toBe("capabilities.actionAdminOnly");
    expect(toast.error).toHaveBeenCalledWith("capabilities.actionAdminOnly");
  });
});

// Render's Disk page answers a grow with "Updating disk size to N GB."
// (w3-routine/325).
describe("useDiskMutations.growDisk", () => {
  it("names the new size once the grow is accepted", async () => {
    const mutate = vi.fn().mockResolvedValue({ data: { updateDisk: { id: "dsk-1" } } });
    mockUseMutation.mockReturnValue([mutate]);
    const { result } = renderHook(() => useDiskMutations("srv-1", async () => {}));

    await act(async () => {
      expect(await result.current.growDisk("dsk-1", 25)).toBe(true);
    });

    expect(mutate).toHaveBeenCalledExactlyOnceWith({ variables: { id: "dsk-1", sizeGB: 25 } });
    expect(toast.success).toHaveBeenCalledExactlyOnceWith(
      'services.diskResizeSuccess {"size":"25"}',
    );
  });
});
