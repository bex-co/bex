import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook, act } from "@testing-library/react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";

const mockUseMutation = vi.fn();
// The post-save publish settles in-flight Server reads, then re-reads by id;
// with no watchers in these wire-level tests both steps resolve empty.
const mockRefetchQueries = vi.fn(() => {
  const settled = Promise.resolve([]);
  return Object.assign(settled, { results: [] });
});
const mockClientQuery = vi.fn().mockResolvedValue({});
vi.mock("@apollo/client/react", () => ({
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
  useApolloClient: () => ({
    refetchQueries: mockRefetchQueries,
    query: mockClientQuery,
  }),
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
const toastWarning = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...a: unknown[]) => toastSuccess(...a),
    error: (...a: unknown[]) => toastError(...a),
    warning: (...a: unknown[]) => toastWarning(...a),
  },
}));

const ask = vi.fn();
vi.mock("@/common/providers/protected-retry-context", () => ({
  useAskForProtectedConfirmation: () => ask,
}));

import { useCronJob } from "@/features/services/hooks/use-cron-job";
import {
  SetStartCommandDocument,
  UpdateCronJobDocument,
} from "@/graphql/definitions";
import { codedGraphQLError } from "@/test/mocks/apollo";

beforeEach(() => {
  mockUseMutation.mockReset();
  mockRefetchQueries.mockClear();
  mockClientQuery.mockClear();
  mockClientQuery.mockResolvedValue({});
  toastSuccess.mockReset();
  toastError.mockReset();
  toastWarning.mockReset();
  ask.mockReset();
});

describe("useCronJob", () => {
  it("fires updateCronJob with id, schedule, and command; toasts success", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCronJob());
    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.updateCronJob(
        "nightly",
        "0 6 * * *",
        "node daily.js",
        "command",
      );
    });

    expect(ok).toBe(true);
    expect(mutate).toHaveBeenCalledWith({
      variables: {
        id: "nightly",
        schedule: "0 6 * * *",
        command: "node daily.js",
      },
    });
    expect(toastSuccess).toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
  });

  // w4/593: the toast names what the save changes, never bex internals.
  it.each([
    ["command", "A deploy is applying the new command; runs after it use it."],
    ["schedule", "The next run follows the new schedule."],
  ] as const)(
    "describes a %s save in product terms",
    async (changed, description) => {
      mockUseMutation.mockReturnValue([vi.fn().mockResolvedValue({})]);
      const { result } = renderHook(() => useCronJob());
      await act(async () => {
        await result.current.updateCronJob(
          "nightly",
          "0 6 * * *",
          null,
          changed,
        );
      });
      const shown = JSON.stringify(toastSuccess.mock.calls);
      expect(shown).toContain(description);
      expect(shown).not.toMatch(/operator|reconcile/i);
    },
  );

  // w4/137: this used to assert the defect. `command || null` collapsed an
  // explicit clear into "keep the existing command", so emptying the field
  // saved successfully, preserved the old command, and toasted success — the
  // backend's nil-means-keep / empty-means-clear contract was never reached.
  it('sends an explicit empty command through as "", which clears the override', async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCronJob());
    await act(async () => {
      await result.current.updateCronJob("nightly", "0 6 * * *", "", "command");
    });

    expect(mutate).toHaveBeenCalledWith({
      variables: { id: "nightly", schedule: "0 6 * * *", command: "" },
    });
  });

  it("still sends null when the caller means keep-the-existing-command", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCronJob());
    await act(async () => {
      await result.current.updateCronJob(
        "nightly",
        "0 6 * * *",
        null,
        "command",
      );
    });

    expect(mutate).toHaveBeenCalledWith({
      variables: { id: "nightly", schedule: "0 6 * * *", command: null },
    });
  });

  it("toasts an error and resolves false when the mutation rejects", async () => {
    const mutate = vi.fn().mockRejectedValue(new Error("forbidden"));
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCronJob());
    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.updateCronJob(
        "nightly",
        "0 6 * * *",
        "",
        "command",
      );
    });

    expect(ok).toBe(false);
    expect(toastError).toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  // w1/m145: bex-api's refusal is the only thing that says what to fix, and no
  // retry saves a schedule the server refuses.
  it("toasts bex-api's own reason when the server refuses the update", async () => {
    const mutate = vi.fn().mockRejectedValue(
      new CombinedGraphQLErrors({
        data: null,
        errors: [
          {
            message:
              "bad request: schedule must be a valid 5-field cron expression (e.g. '0 * * * *')",
          },
        ],
      }),
    );
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCronJob());
    await act(async () => {
      await result.current.updateCronJob("nightly", "0 0 * * 7", "", "command");
    });

    expect(toastError).toHaveBeenCalledWith(
      "Schedule must be a valid 5-field cron expression (e.g. '0 * * * *')",
    );
  });

  it("keeps the generic copy when the request never got an answer", async () => {
    const mutate = vi.fn().mockRejectedValue(new TypeError("Failed to fetch"));
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCronJob());
    await act(async () => {
      await result.current.updateCronJob("nightly", "0 6 * * *", "", "command");
    });

    expect(toastError).toHaveBeenCalledWith(
      "Couldn't save cron job settings. Please try again.",
    );
  });

  it("tracks busy only for the duration of the in-flight mutation", async () => {
    let resolve: (v: unknown) => void = () => {};
    const mutate = vi.fn(
      () =>
        new Promise((r) => {
          resolve = r;
        }),
    );
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCronJob());
    expect(result.current.busy).toBe(false);

    let pending!: Promise<boolean>;
    act(() => {
      pending = result.current.updateCronJob(
        "nightly",
        "0 6 * * *",
        "",
        "command",
      );
    });
    expect(result.current.busy).toBe(true);

    await act(async () => {
      resolve({});
      await pending;
    });
    expect(result.current.busy).toBe(false);
  });
});

// w4/137: a protected cron's clear must survive the confirmation round trip.
// The retry re-sends the SAME variables with only `confirm` added, so if the
// clear intent were lost anywhere it would be lost here too — the retry is the
// call that actually persists.
describe("useCronJob protected retry preserves an explicit clear", () => {
  const REFUSAL = codedGraphQLError(
    "PROTECTED_ENVIRONMENT_CONFIRMATION_REQUIRED",
    { confirm: "sudo repoint service nightly" },
  );

  it("retries the empty command with only the confirmation added", async () => {
    const mutate = vi
      .fn()
      .mockRejectedValueOnce(REFUSAL)
      .mockResolvedValueOnce({});
    mockUseMutation.mockReturnValue([mutate]);
    ask.mockResolvedValue("sudo repoint service nightly");

    const { result } = renderHook(() => useCronJob());
    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.updateCronJob(
        "nightly",
        "0 6 * * *",
        "",
        "command",
      );
    });

    expect(ok).toBe(true);
    expect(mutate).toHaveBeenCalledTimes(2);
    expect(mutate.mock.calls[0]?.[0]).toEqual({
      variables: {
        id: "nightly",
        schedule: "0 6 * * *",
        command: "",
        confirm: undefined,
      },
    });
    expect(mutate.mock.calls[1]?.[0]).toEqual({
      variables: {
        id: "nightly",
        schedule: "0 6 * * *",
        command: "",
        confirm: "sudo repoint service nightly",
      },
    });
  });

  it("reports failure without a success toast when the dialog is dismissed", async () => {
    const mutate = vi.fn().mockRejectedValue(REFUSAL);
    mockUseMutation.mockReturnValue([mutate]);
    ask.mockResolvedValue(null);

    const { result } = renderHook(() => useCronJob());
    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.updateCronJob(
        "nightly",
        "0 6 * * *",
        "",
        "command",
      );
    });

    expect(ok).toBe(false);
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
  });
});

describe("useCronJob setStartCommand (w8/m69, w10/m866)", () => {
  function mutations() {
    const cron = vi.fn().mockResolvedValue({});
    const start = vi.fn().mockResolvedValue({});
    mockUseMutation.mockImplementation((document: unknown) => {
      if (document === UpdateCronJobDocument) return [cron];
      if (document === SetStartCommandDocument) return [start];
      throw new Error("unexpected document");
    });
    return { cron, start };
  }

  // A native cron's command reaches the next run with no deploy, as Render's
  // updateCronJobCommand (w10/m866), whose Command row then leaves Edit with
  // no toast (w9/149): the save resolves once the refreshed read publishes.
  it("sets the command, then publishes without a success toast", async () => {
    const { cron, start } = mutations();
    const { result } = renderHook(() => useCronJob());
    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.setStartCommand("nightly", "[[ 1 = 1 ]] ");
    });

    expect(ok).toBe(true);
    expect(start).toHaveBeenCalledWith({
      variables: { id: "nightly", command: "[[ 1 = 1 ]] " },
    });
    expect(cron).not.toHaveBeenCalled();
    expect(mockClientQuery).toHaveBeenCalledWith(
      expect.objectContaining({ variables: { id: "nightly" } }),
    );
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
    expect(toastWarning).not.toHaveBeenCalled();
  });

  it("refuses while the last save's refresh has not published", async () => {
    const { cron, start } = mutations();
    mockClientQuery.mockRejectedValueOnce(new Error("503"));
    const { result } = renderHook(() => useCronJob());
    await act(async () => {
      await result.current.updateCronJob(
        "nightly",
        "0 6 * * *",
        null,
        "command",
      );
    });
    expect(cron).toHaveBeenCalledTimes(1);
    expect(result.current.staleId).toBe("nightly");

    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.setStartCommand("nightly", "npm start");
    });
    expect(ok).toBe(false);
    expect(start).not.toHaveBeenCalled();
  });

  it.each([
    [
      "setStartCommand",
      (r: ReturnType<typeof useCronJob>) =>
        r.setStartCommand("nightly", "npm start"),
    ],
    [
      "updateCronJob",
      (r: ReturnType<typeof useCronJob>) =>
        r.updateCronJob("nightly", "0 6 * * *", "npm start", "command"),
    ],
  ])("%s clears busy after a failed save", async (_name, run) => {
    const { cron, start } = mutations();
    cron.mockRejectedValue(new Error("forbidden"));
    start.mockRejectedValue(new Error("forbidden"));
    const { result } = renderHook(() => useCronJob());
    await act(async () => {
      await run(result.current);
    });

    expect(toastError).toHaveBeenCalledWith(
      "Couldn't save cron job settings. Please try again.",
    );
    expect(result.current.busy).toBe(false);
  });
});
