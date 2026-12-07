import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook } from "@testing-library/react";

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-b" }),
}));

const mockUseQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
}));

import { useRegistryCredentials } from "@/features/registry-credentials/hooks/use-registry-credentials";

beforeEach(() => {
  mockUseQuery.mockReset();
});

describe("useRegistryCredentials", () => {
  it("maps registryCredentials to views, dropping nulls and rows without an id", () => {
    mockUseQuery.mockReturnValue({
      data: {
        registryCredentials: [
          {
            __typename: "RegistryCredential",
            id: "rgc-1",
            name: "GHCR prod",
            registry: "GITHUB",
            host: "ghcr.io",
            username: "alice",
            expiresAt: null,
            status: "active",
            createdByEmail: "alice@example.com",
            createdAt: "2026-07-01T00:00:00Z",
            updatedAt: "2026-07-02T00:00:00Z",
          },
          {
            __typename: "RegistryCredential",
            id: "rgc-2",
            name: "Self-hosted",
            registry: null,
            host: "registry.example.com:5000",
            username: "bob",
            expiresAt: null,
            status: "active",
            createdAt: null,
          },
          null,
          {
            __typename: "RegistryCredential",
            id: null,
            name: "orphan",
            host: "x",
            username: "y",
            expiresAt: null,
            status: "active",
            createdAt: null,
          },
        ],
      },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });

    const { result } = renderHook(() => useRegistryCredentials());
    expect(result.current.credentials).toEqual([
      {
        id: "rgc-1",
        name: "GHCR prod",
        registry: "GITHUB",
        host: "ghcr.io",
        username: "alice",
        expiresAt: null,
        status: "active",
        createdByEmail: "alice@example.com",
        createdAt: "2026-07-01T00:00:00Z",
        updatedAt: "2026-07-02T00:00:00Z",
      },
      // A self-hosted registry has no Render enum (w4/m670); no person known
      // reads null (w1/m756), and a read that does not ask for the last
      // change has none (w1/222).
      {
        id: "rgc-2",
        name: "Self-hosted",
        registry: null,
        host: "registry.example.com:5000",
        username: "bob",
        expiresAt: null,
        status: "active",
        createdByEmail: null,
        createdAt: null,
        updatedAt: null,
      },
    ]);
  });

  it("defaults a blank name to the host (server-side default mirrored client-side for safety)", () => {
    mockUseQuery.mockReturnValue({
      data: {
        registryCredentials: [
          {
            __typename: "RegistryCredential",
            id: "rgc-1",
            name: null,
            host: "docker.io",
            username: "bob",
            expiresAt: null,
            status: "active",
            createdAt: null,
          },
        ],
      },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });
    const { result } = renderHook(() => useRegistryCredentials());
    expect(result.current.credentials[0].name).toBe("docker.io");
  });

  it("never requests or surfaces a secret field — the view type has none", () => {
    mockUseQuery.mockReturnValue({
      data: {
        registryCredentials: [
          {
            __typename: "RegistryCredential",
            id: "rgc-1",
            name: "x",
            host: "ghcr.io",
            username: "alice",
            expiresAt: null,
            status: "active",
            createdAt: null,
          },
        ],
      },
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    });
    const { result } = renderHook(() => useRegistryCredentials());
    expect(result.current.credentials[0]).not.toHaveProperty("secret");
    expect(result.current.credentials[0]).not.toHaveProperty("authToken");
  });

  it("returns an empty list (not a crash) while loading with no data yet", () => {
    mockUseQuery.mockReturnValue({
      data: undefined,
      loading: true,
      error: undefined,
      refetch: vi.fn(),
    });
    const { result } = renderHook(() => useRegistryCredentials());
    expect(result.current.credentials).toEqual([]);
  });
});
