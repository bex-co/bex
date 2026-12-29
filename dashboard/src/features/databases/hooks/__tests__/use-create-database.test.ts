import { describe, it, expect, vi, beforeEach } from "vitest";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";
import { renderHook, act } from "@testing-library/react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";

const mockUseMutation = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...a: unknown[]) => toastSuccess(...a),
    error: (...a: unknown[]) => toastError(...a),
  },
}));

// The workspace a create lands in is the switcher's selection (WorkspaceProvider),
// never one the hook resolves itself — w6/m14.
let currentWorkspaceId: string | null = "tea-1";
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId }),
}));

import { useCreateDatabase } from "@/features/databases/hooks/use-create-database";

const input = {
  name: "db",
  databaseName: "orders_data",
  databaseUser: "orders_owner",
  plan: "starter",
  version: "16",
  diskSizeGB: 10,
  public: false,
};

beforeEach(() => {
  mockUseMutation.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
  currentWorkspaceId = "tea-1";
});

describe("useCreateDatabase", () => {
  it("sends the switcher's workspace as ownerId", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createDatabase: { id: "dpg-1" } } });
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCreateDatabase());
    let id: string | null | undefined;
    await act(async () => {
      id = await result.current.create(input);
    });

    expect(id).toBe("dpg-1");
    expect(mutate).toHaveBeenCalledWith(
      expect.objectContaining({
        variables: {
          name: "db",
          databaseName: "orders_data",
          databaseUser: "orders_owner",
          ownerId: "tea-1",
          plan: "starter",
          version: "16",
          diskSizeGB: 10,
          public: false,
          environmentId: undefined,
        },
      }),
    );
    expect(toastSuccess).toHaveBeenCalledWith("Creating db…");
  });

  it("sends the Datadog key and site only with a key (w2/130)", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createDatabase: { id: "dpg-1" } } });
    mockUseMutation.mockReturnValue([mutate]);
    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await result.current.create({
        ...input,
        datadogApiKey: "dd-key",
        datadogSite: "EU1",
      });
    });
    expect(mutate.mock.calls[0][0].variables).toMatchObject({
      datadogAPIKey: "dd-key",
      datadogSite: "EU1",
    });
    await act(async () => {
      await result.current.create({
        ...input,
        datadogApiKey: "",
        datadogSite: "EU1",
      });
    });
    const keyless = mutate.mock.calls[1][0].variables;
    expect(keyless.datadogAPIKey).toBeUndefined();
    expect(keyless.datadogSite).toBeUndefined();
  });

  it("forwards an optional environment assignment", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createDatabase: { id: "dpg-1" } } });
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await result.current.create({ ...input, environmentId: "env-1" });
    });

    expect(mutate.mock.calls[0][0].variables.environmentId).toBe("env-1");
  });

  // w3-routine/305: like enableHighAvailability below, it travels only when
  // asked for.
  it("sends enableDiskAutoscaling only when it is switched on", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createDatabase: { id: "dpg-1" } } });
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await result.current.create({ ...input, diskAutoscaling: true });
      await result.current.create({ ...input, diskAutoscaling: false });
      await result.current.create(input);
    });

    const sent = mutate.mock.calls.map(
      (call) => call[0].variables.enableDiskAutoscaling,
    );
    expect(sent).toStrictEqual([true, undefined, undefined]);
  });

  // w2/m171: like Render's create body, enableHighAvailability travels only
  // when asked for; false or absent leaves it off the wire entirely.
  it("sends enableHighAvailability only when HA is requested", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createDatabase: { id: "dpg-1" } } });
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await result.current.create({ ...input, highAvailability: true });
      await result.current.create({ ...input, highAvailability: false });
      await result.current.create(input);
    });

    const sent = mutate.mock.calls.map(
      (call) => call[0].variables.enableHighAvailability,
    );
    expect(sent).toStrictEqual([true, undefined, undefined]);
  });

  it("follows a workspace switch — the next create carries the new ownerId", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createDatabase: { id: "dpg-2" } } });
    mockUseMutation.mockReturnValue([mutate]);

    const { result, rerender } = renderHook(() => useCreateDatabase());
    currentWorkspaceId = "tea-2";
    rerender();

    await act(async () => {
      await result.current.create(input);
    });

    expect(mutate.mock.calls[0][0].variables.ownerId).toBe("tea-2");
  });

  it("refuses to create until the workspace selection resolves", async () => {
    const mutate = vi.fn();
    mockUseMutation.mockReturnValue([mutate]);
    currentWorkspaceId = null;

    const { result } = renderHook(() => useCreateDatabase());
    let id: string | null | undefined;
    await act(async () => {
      id = await result.current.create(input);
    });

    expect(mutate).not.toHaveBeenCalled();
    expect(id).toBeNull();
    expect(toastError).toHaveBeenCalledWith(
      "Couldn't create db. Please try again.",
    );
  });

  it("does not invent a name-based id when the create response omits its id", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createDatabase: { id: null } } });
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCreateDatabase());
    let id: string | null | undefined;
    await act(async () => {
      id = await result.current.create(input);
    });

    expect(id).toBeNull();
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).toHaveBeenCalledWith(
      "Couldn't create db. Please try again.",
    );
  });

  // w6/m49: a duplicate-name conflict shows the backend's specific reason
  // instead of the generic "Please try again" toast.
  it("shows the backend's specific reason on a name conflict", async () => {
    const mutate = vi.fn().mockRejectedValue(
      new CombinedGraphQLErrors({
        data: null,
        errors: [
          {
            message:
              'a Postgres database named "db" already exists in this workspace',
            extensions: { code: "CONFLICT" },
          },
        ],
      }),
    );
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await result.current.create(input);
    });

    expect(toastError).toHaveBeenCalledWith(
      'A Postgres database named "db" already exists in this workspace',
    );
  });

  // w5/m118: a name PostgreSQL owns is refused by code, and the toast words
  // it locally with the value of the field the server named.
  it.each([
    ["databaseUser", "orders_owner"],
    ["databaseName", "orders_data"],
  ])("words a reserved %s refusal from its code", async (field, name) => {
    const mutate = vi.fn().mockRejectedValue(
      new CombinedGraphQLErrors({
        data: null,
        errors: [
          {
            message: `${field} "${name}" is reserved by PostgreSQL; choose another name`,
            extensions: { code: "POSTGRES_IDENTIFIER_RESERVED", field },
          },
        ],
      }),
    );
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await result.current.create(input);
    });

    expect(toastError).toHaveBeenCalledWith(
      `“${name}” is reserved by PostgreSQL. Choose another name.`,
    );
  });

  // w6/290: datadog is Datadog monitoring's, not PostgreSQL's.
  it("words a refused datadog owner for Datadog monitoring", async () => {
    const mutate = vi.fn().mockRejectedValue(
      new CombinedGraphQLErrors({
        data: null,
        errors: [
          {
            message:
              "databaseUser is reserved for Datadog monitoring; choose another name",
            extensions: {
              code: "POSTGRES_IDENTIFIER_RESERVED",
              field: "databaseUser",
            },
          },
        ],
      }),
    );
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await result.current.create({ ...input, databaseUser: "datadog" });
    });

    expect(toastError).toHaveBeenCalledWith(
      "“datadog” is reserved for Datadog monitoring. Choose another name.",
    );
  });

  // The conflict branch must be additive: a non-conflict, non-cap-limit error
  // still falls through to the generic toast unchanged.
  it("falls through to the generic toast for a non-conflict error", async () => {
    const mutate = vi.fn().mockRejectedValue(new Error("network error"));
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await result.current.create(input);
    });

    expect(toastError).toHaveBeenCalledWith(
      "Couldn't create db. Please try again.",
    );
  });
});

// The workspace cap is recognized by its code, WORKSPACE_RESOURCE_LIMIT, not by
// "workspace is limited" in its wording; its own message fills the cap dialog
// (w5/m130).
describe("useCreateDatabase at the workspace cap", () => {
  const cap =
    "workspace is limited to 1 Postgres database; delete an existing Postgres database to create another";

  it("opens the cap dialog with the refusal's message", async () => {
    mockUseMutation.mockReturnValue([
      vi
        .fn()
        .mockRejectedValue(
          codedGraphQLError("WORKSPACE_RESOURCE_LIMIT", { limit: 1 }, cap),
        ),
      { loading: false },
    ]);
    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await result.current.create(input);
    });
    expect(result.current.capLimit).toBe(cap);
    expect(toastError).not.toHaveBeenCalled();
  });

  it("shows the free-instance refusal without an upgrade CTA", async () => {
    mockUseMutation.mockReturnValue([
      vi
        .fn()
        .mockRejectedValue(
          codedGraphQLError(
            "FREE_INSTANCE_LIMIT",
            { limit: 1 },
            "this workspace already has a free Postgres database (db); delete it or choose a paid instance type",
          ),
        ),
      { loading: false },
    ]);
    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await result.current.create(input);
    });
    expect(result.current.capLimit).toContain("already has a free");
    expect(result.current.capLimitUpgrade).toBe(false);
    expect(toastError).not.toHaveBeenCalled();
  });

  it("does not read the cap from the wording alone", async () => {
    mockUseMutation.mockReturnValue([
      vi.fn().mockRejectedValue(uncodedGraphQLError(cap)),
      { loading: false },
    ]);
    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await result.current.create(input);
    });
    expect(result.current.capLimit).toBeNull();
    expect(toastError).toHaveBeenCalledTimes(1);
  });
});

// w1/192: a workspace's first create asks bex-api for the create as a dry run
// before it makes its project.
describe("useCreateDatabase dryRun", () => {
  it("sends the create's own variables as a dry run, kept out of the cache", async () => {
    const mutate = vi
      .fn()
      .mockResolvedValue({ data: { createDatabase: { id: "dpg-1" } } });
    mockUseMutation.mockReturnValue([mutate]);
    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await result.current.dryRun(input);
      await result.current.create(input);
    });
    const [[asked], [created]] = mutate.mock.calls;
    expect(asked).toEqual({
      variables: { ...created.variables, dryRun: true },
      fetchPolicy: "no-cache",
    });
    expect(created.variables).not.toHaveProperty("dryRun");
    expect(toastSuccess).toHaveBeenCalledOnce(); // the create's, not the dry run's
  });

  it("hands its refusal back, and shows nothing", async () => {
    const refusal = codedGraphQLError("payment_info_required");
    mockUseMutation.mockReturnValue([vi.fn().mockRejectedValue(refusal)]);
    const { result } = renderHook(() => useCreateDatabase());
    await act(async () => {
      await expect(result.current.dryRun(input)).rejects.toBe(refusal);
    });
    expect(toastError).not.toHaveBeenCalled();
    expect(result.current.capLimit).toBeNull();
  });

  it("sends nothing before the workspace is known", async () => {
    currentWorkspaceId = null;
    const mutate = vi.fn();
    mockUseMutation.mockReturnValue([mutate]);
    const { result } = renderHook(() => useCreateDatabase());
    await act(() => result.current.dryRun(input));
    expect(mutate).not.toHaveBeenCalled();
  });
});
