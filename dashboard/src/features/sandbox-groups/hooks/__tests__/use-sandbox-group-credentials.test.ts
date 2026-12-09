import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { codedGraphQLError } from "@/test/mocks/apollo";

const useQueryMock = vi.fn();
const mutateMock = vi.fn();

vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => useQueryMock(...args),
  useMutation: () => [mutateMock],
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccess(...args),
    error: (...args: unknown[]) => toastError(...args),
  },
}));

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-owner" }),
}));

import {
  useSandboxGroupCredentialMutations,
  useSandboxGroupCredentials,
} from "@/features/sandbox-groups/hooks/use-sandbox-group-credentials";

const CRED = {
  __typename: "SandboxGroupCredential" as const,
  id: "openai-key",
  domain: "api.openai.com",
  enabled: true,
  methods: ["POST"],
  paths: ["/v1/**"],
  injection: {
    __typename: "SandboxGroupCredentialInjection" as const,
    type: "header",
    name: "Authorization",
    template: "Bearer ${SECRET}",
  },
  version: {
    __typename: "SandboxGroupCredentialVersion" as const,
    id: 1,
    updatedAt: "2026-11-20T00:00:00Z",
    updatedBy: "usr-admin",
    fingerprint: "a".repeat(64),
    restoredFromVersionId: null,
  },
};

beforeEach(() => {
  useQueryMock.mockReset();
  mutateMock.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useSandboxGroupCredentials", () => {
  it("keeps loading false when cached data is already present during background refresh", () => {
    useQueryMock.mockReturnValue({
      data: { sandboxGroupCredentials: [CRED] },
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });
    const { result } = renderHook(() =>
      useSandboxGroupCredentials("sbg-1", "tea-owner"),
    );
    expect(result.current.loading).toBe(false);
    expect(result.current.credentials).toEqual([CRED]);
  });

  it("flags unavailable when OpenBao credential storage returns SANDBOX_CREDENTIALS_UNAVAILABLE", () => {
    useQueryMock.mockReturnValue({
      data: undefined,
      loading: false,
      error: codedGraphQLError("SANDBOX_CREDENTIALS_UNAVAILABLE"),
      refetch: vi.fn(),
    });
    const { result } = renderHook(() =>
      useSandboxGroupCredentials("sbg-1", "tea-owner"),
    );
    expect(result.current.unavailable).toBe(true);
  });
});

describe("useSandboxGroupCredentialMutations (w6/m865)", () => {
  const mutations = () =>
    renderHook(() => useSandboxGroupCredentialMutations("sbg-1", "tea-owner"))
      .result.current;

  it("answers null once the server acknowledges each write, with no toast", async () => {
    mutateMock
      .mockResolvedValueOnce({ data: { createSandboxGroupCredential: CRED } })
      .mockResolvedValueOnce({ data: { updateSandboxGroupCredential: CRED } })
      .mockResolvedValueOnce({ data: { restoreSandboxGroupCredential: CRED } })
      .mockResolvedValueOnce({ data: { deleteSandboxGroupCredential: true } });
    const m = mutations();
    await act(async () => {
      expect(
        await m.createCredential({
          id: "openai",
          domain: "api.openai.com",
          value: "sk-secret",
          injection: { type: "header", name: "Authorization" },
        }),
      ).toBeNull();
      expect(await m.updateCredential("openai", { enabled: false })).toBeNull();
      expect(await m.restoreCredential("openai", 1)).toBeNull();
      expect(await m.deleteCredential("openai")).toBeNull();
    });
    expect(mutateMock).toHaveBeenCalledTimes(4);
    expect(mutateMock.mock.calls[2][0]).toEqual({
      variables: {
        sandboxGroupId: "sbg-1",
        id: "openai",
        versionId: 1,
        ownerId: "tea-owner",
      },
    });
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
  });

  it("names bex's coded refusals in the reader's language", async () => {
    const m = mutations();
    mutateMock.mockRejectedValueOnce(
      codedGraphQLError("SANDBOX_CREDENTIAL_ALREADY_EXISTS"),
    );
    mutateMock.mockRejectedValueOnce(
      codedGraphQLError("SANDBOX_CREDENTIAL_CONFLICT"),
    );
    mutateMock.mockRejectedValueOnce(
      codedGraphQLError("SANDBOX_CREDENTIAL_VERSION_NOT_FOUND"),
    );
    await act(async () => {
      expect(
        await m.createCredential({
          id: "openai",
          domain: "api.openai.com",
          value: "sk-secret",
          injection: { type: "header", name: "Authorization" },
        }),
      ).toBe('A credential with ID "openai" already exists in this group.');
      expect(await m.updateCredential("openai", { enabled: false })).toMatch(
        /in progress/,
      );
      expect(await m.restoreCredential("openai", 1)).toBe(
        "That credential version is no longer retained.",
      );
    });
  });

  it("shows the server's own reason, else Render's fallback for the write", async () => {
    const m = mutations();
    mutateMock.mockRejectedValueOnce(
      codedGraphQLError(
        "BAD_USER_INPUT",
        {},
        'header "Host" cannot be injected',
      ),
    );
    mutateMock.mockRejectedValueOnce(new Error("network down"));
    mutateMock.mockResolvedValueOnce({
      data: { deleteSandboxGroupCredential: false },
    });
    mutateMock.mockRejectedValueOnce(new Error("network down"));
    await act(async () => {
      // refusalReason capitalizes the server's sentence.
      expect(await m.updateCredential("openai", { enabled: true })).toBe(
        'Header "Host" cannot be injected',
      );
      expect(await m.updateCredential("openai", { enabled: true })).toBe(
        "Could not save the credential. Check the configuration and your permissions, then try again.",
      );
      // An unacknowledged delete is a failure, as Render's is.
      expect(await m.deleteCredential("openai")).toBe(
        "Could not delete the credential. Try again.",
      );
      expect(await m.restoreCredential("openai", 1)).toBe(
        "Could not restore this version. It may no longer be retained. Close and reopen version history to refresh it.",
      );
    });
  });
});
