import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { codedGraphQLError } from "@/test/mocks/apollo";

const mockUseMutation = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
}));

const toastSuccess = vi.fn();
const toastWarning = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccess(...args),
    warning: (...args: unknown[]) => toastWarning(...args),
  },
}));

import { useUpdateDatabaseVersion } from "@/features/databases/hooks/use-update-database-version";

beforeEach(() => {
  mockUseMutation.mockReset();
  toastSuccess.mockReset();
  toastWarning.mockReset();
});

function accepted(upgradeNotice: string | null) {
  return vi.fn().mockResolvedValue({
    data: {
      updateDatabaseVersion: {
        id: "dpg-orders",
        version: "16",
        status: "upgrading",
        upgradeNotice,
      },
    },
  });
}

describe("useUpdateDatabaseVersion", () => {
  it("confirms an accepted upgrade that drops nothing", async () => {
    mockUseMutation.mockReturnValue([accepted(null)]);
    const { result } = renderHook(() => useUpdateDatabaseVersion());

    let ok = false;
    await act(async () => {
      ok = await result.current.updateVersion("dpg-orders", "17");
    });

    expect(ok).toBe(true);
    expect(toastSuccess).toHaveBeenCalledWith(
      "Starting upgrade to PostgreSQL 17",
    );
    expect(toastWarning).not.toHaveBeenCalled();
  });

  // w34/m543: an upgrade from before PostgreSQL 17 drops a publisher's
  // logical replication slots, and the server says so; the toast warns with
  // its words and stays until dismissed.
  it("warns with the server's notice when the upgrade drops slots", async () => {
    const notice =
      "PostgreSQL 16's pg_upgrade does not carry logical replication slots, so this upgrade drops cdc";
    mockUseMutation.mockReturnValue([accepted(notice)]);
    const { result } = renderHook(() => useUpdateDatabaseVersion());

    await act(async () => {
      await result.current.updateVersion("dpg-orders", "17");
    });

    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastWarning).toHaveBeenCalledWith(
      "Starting upgrade to PostgreSQL 17",
      { description: notice, duration: Infinity },
    );
  });

  // A lagging slot's refusal reaches the upgrade page's inline error as the
  // server words it, naming the slot.
  it("surfaces a lagging-slot refusal inline", async () => {
    const message =
      "PostgreSQL's pg_upgrade refuses to upgrade PostgreSQL 17 while a logical replication slot has not consumed all WAL: cdc (no subscriber is connected to it)";
    mockUseMutation.mockReturnValue([
      vi
        .fn()
        .mockRejectedValue(
          codedGraphQLError(
            "POSTGRES_UPGRADE_LOGICAL_SLOTS_BEHIND",
            {},
            message,
          ),
        ),
    ]);
    const { result } = renderHook(() => useUpdateDatabaseVersion());

    let ok = true;
    await act(async () => {
      ok = await result.current.updateVersion("dpg-orders", "18");
    });

    expect(ok).toBe(false);
    expect(result.current.error).toContain("cdc (no subscriber is connected");
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  // w3/m748: the page never offers PostgreSQL 19, but a stale tab or a
  // hand-made request can still ask for it; the server's refusal, which says
  // how to get there, is what the page shows.
  it("surfaces the refusal of an in-place upgrade to PostgreSQL 19", async () => {
    const message =
      "PostgreSQL 18 cannot be upgraded in place to 19 yet: in-place upgrades go up to PostgreSQL 18. Move this database to PostgreSQL 19 by migrating to a new instance.";
    mockUseMutation.mockReturnValue([
      vi.fn().mockRejectedValue(
        codedGraphQLError(
          "POSTGRES_UPGRADE_TARGET_UNSUPPORTED",
          {
            currentVersion: "18",
            targetVersion: "19",
            maximumTargetVersion: "18",
          },
          message,
        ),
      ),
    ]);
    const { result } = renderHook(() => useUpdateDatabaseVersion());

    let ok = true;
    await act(async () => {
      ok = await result.current.updateVersion("dpg-orders", "19");
    });

    expect(ok).toBe(false);
    expect(result.current.error).toBe(message);
    expect(toastSuccess).not.toHaveBeenCalled();
  });
});
