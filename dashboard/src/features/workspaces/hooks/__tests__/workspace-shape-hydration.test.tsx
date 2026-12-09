import { beforeEach, describe, expect, it, vi } from "vitest";
import Cookies from "js-cookie";
import { WorkspaceSettingsPageSkeleton } from "@/common/components/route-skeletons";
import { NetworkAccessPageSkeleton } from "@/features/workspaces/components/network-access-skeleton";
import { WorkspaceProvider } from "@/features/workspaces/context";
import {
  WORKSPACE_SELECTION_KEY,
  WORKSPACE_SHAPE_KEY,
  persistWorkspaceId,
  persistWorkspaceShape,
  type WorkspaceShape,
} from "@/features/workspaces/lib/selection";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import {
  BROWSER_ENVIRONMENT,
  SERVER_ENVIRONMENT,
  hydrateAcrossEnvironments,
} from "@/test/hydration";

const { mockFetchSession } = vi.hoisted(() => ({
  mockFetchSession: vi.fn(),
}));

vi.mock("@/features/workspaces/hooks/use-workspaces", () => ({
  useWorkspaces: () => ({
    workspaces: [],
    loading: true,
    error: undefined,
    ready: false,
    verified: true,
    refetch: vi.fn(),
  }),
}));

vi.mock("@tanstack/react-router", async () => {
  const actual = await vi.importActual<typeof import("@tanstack/react-router")>(
    "@tanstack/react-router",
  );
  return {
    ...actual,
    useNavigate: () => vi.fn(),
  };
});

vi.mock("@/common/server-fn/session", () => ({
  fetchSession: (...args: unknown[]) => mockFetchSession(...args),
}));

vi.mock("@/common/hooks/use-root-context", () => ({
  useRootContext: () => ({ session: null }),
}));

vi.mock("@/common/components/dashboard-layout/contextual-rails", async (importOriginal) => {
  const actual =
    await importOriginal<
      typeof import("@/common/components/dashboard-layout/contextual-rails")
    >();
  return {
    ...actual,
    preloadContextualRailForMatches: () => Promise.resolve(),
  };
});

import { Route as RootRoute } from "@/routes/__root";

const ORG_SHAPE: WorkspaceShape = {
  role: "admin",
  plan: "scale",
  organization: {
    id: "org-1",
    name: "Acme",
    primaryWorkspaceId: "tea-org",
    requireTwoFactor: false,
    requireGoogleLogin: false,
  },
  planOwner: null,
  otherWorkspaces: true,
};

const HOBBY_SHAPE: WorkspaceShape = {
  role: "admin",
  plan: "hobby",
  organization: null,
  planOwner: null,
  otherWorkspaces: false,
};

function encodedShapeCookie(id: string, shape: WorkspaceShape): string {
  return JSON.stringify({ v: 1, id, ...shape });
}

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  mockFetchSession.mockReset();
  Cookies.remove(WORKSPACE_SELECTION_KEY, { path: "/" });
  Cookies.remove(WORKSPACE_SHAPE_KEY, { path: "/" });
});

describe("bex.selectedWorkspaceShape SSR hydration (w3-routine/229)", () => {
  it("hydrates /workspace/settings pending frame cleanly when bex.selectedWorkspaceShape is written between SSR and hydration", async () => {
    const probe = await hydrateAcrossEnvironments(
      () => (
        <WorkspaceProvider
          initialWorkspaceId="tea-org"
          initialWorkspaceShape={null}
        >
          <WorkspaceSettingsPageSkeleton />
        </WorkspaceProvider>
      ),
      {
        server: SERVER_ENVIRONMENT,
        client: {
          ...BROWSER_ENVIRONMENT,
          cookies: {
            [WORKSPACE_SHAPE_KEY]: encodedShapeCookie("tea-org", ORG_SHAPE),
          },
        },
      },
    );

    expect(probe.serverErrored).toBe(false);
    expect(probe.failed).toHaveLength(0);
    expect(probe.recovered).toHaveLength(0);
    expect(probe.html).not.toContain('href="#privacy"');
    expect(probe.html).not.toContain("delete-workspace-skeleton");
  });

  it("hydrates /workspace/settings with SSR-captured shape cleanly even if the cookie disappears before hydration (w3/073)", async () => {
    const probe = await hydrateAcrossEnvironments(
      () => (
        <WorkspaceProvider
          initialWorkspaceId="tea-org"
          initialWorkspaceShape={ORG_SHAPE}
        >
          <WorkspaceSettingsPageSkeleton />
        </WorkspaceProvider>
      ),
      {
        server: {
          ...SERVER_ENVIRONMENT,
          cookies: {
            [WORKSPACE_SHAPE_KEY]: encodedShapeCookie("tea-org", ORG_SHAPE),
          },
        },
        client: BROWSER_ENVIRONMENT,
      },
    );

    expect(probe.serverErrored).toBe(false);
    expect(probe.failed).toHaveLength(0);
    expect(probe.recovered).toHaveLength(0);
    expect(probe.html).toContain('href="#privacy"');
    expect(probe.html).toContain("delete-workspace-skeleton");
  });

  it("hydrates /network-access pending frame cleanly when bex.selectedWorkspaceShape is written between SSR and hydration", async () => {
    const probe = await hydrateAcrossEnvironments(
      () => (
        <WorkspaceProvider
          initialWorkspaceId="tea-hobby"
          initialWorkspaceShape={null}
        >
          <NetworkAccessPageSkeleton />
        </WorkspaceProvider>
      ),
      {
        server: SERVER_ENVIRONMENT,
        client: {
          ...BROWSER_ENVIRONMENT,
          cookies: {
            [WORKSPACE_SHAPE_KEY]: encodedShapeCookie("tea-hobby", HOBBY_SHAPE),
          },
        },
      },
    );

    expect(probe.serverErrored).toBe(false);
    expect(probe.failed).toHaveLength(0);
    expect(probe.recovered).toHaveLength(0);
    expect(probe.html).toContain('data-variant="editor"');
  });

  it("hydrates /network-access with SSR-captured Hobby shape cleanly even if the cookie disappears before hydration", async () => {
    const probe = await hydrateAcrossEnvironments(
      () => (
        <WorkspaceProvider
          initialWorkspaceId="tea-hobby"
          initialWorkspaceShape={HOBBY_SHAPE}
        >
          <NetworkAccessPageSkeleton />
        </WorkspaceProvider>
      ),
      {
        server: {
          ...SERVER_ENVIRONMENT,
          cookies: {
            [WORKSPACE_SHAPE_KEY]: encodedShapeCookie("tea-hobby", HOBBY_SHAPE),
          },
        },
        client: BROWSER_ENVIRONMENT,
      },
    );

    expect(probe.serverErrored).toBe(false);
    expect(probe.failed).toHaveLength(0);
    expect(probe.recovered).toHaveLength(0);
    expect(probe.html).toContain('data-variant="read-only"');
  });
});

describe("__root beforeLoad / loader workspaceShape capture (w3-routine/229)", () => {
  const verifiedSession = {
    id: "sess-1",
    active: true,
    identity: {
      id: "id-1",
      traits: { email: "qa@example.com" },
      verifiable_addresses: [{ value: "qa@example.com", verified: true }],
    },
  };

  async function runRootBeforeLoad() {
    const beforeLoad = RootRoute.options.beforeLoad as unknown as (args: {
      matches: unknown[];
      location: { pathname: string };
      preload: boolean;
    }) => Promise<{
      session: unknown;
      aal2Required: boolean;
      language: string;
      dashboardOrigin: string;
      workspaceId: string | null;
      workspaceShape: WorkspaceShape | null;
    }>;
    return beforeLoad({
      matches: [],
      location: { pathname: "/workspace/settings" },
      preload: false,
    });
  }

  function runRootLoader(context: Awaited<ReturnType<typeof runRootBeforeLoad>>) {
    const loader = RootRoute.options.loader as unknown as (args: {
      context: typeof context;
    }) => {
      workspaceId: string | null;
      workspaceShape: WorkspaceShape | null;
    };
    return loader({ context });
  }

  it("captures workspaceShape beside workspaceId when the session is verified", async () => {
    mockFetchSession.mockResolvedValue({
      session: verifiedSession,
      aal2Required: false,
    });
    persistWorkspaceId("tea-org");
    persistWorkspaceShape("tea-org", ORG_SHAPE);

    const ctx = await runRootBeforeLoad();
    expect(ctx.workspaceId).toBe("tea-org");
    expect(ctx.workspaceShape).toEqual(ORG_SHAPE);
    expect(runRootLoader(ctx)).toMatchObject({
      workspaceId: "tea-org",
      workspaceShape: ORG_SHAPE,
    });
  });

  it("returns null workspaceShape when the shape cookie belongs to another workspace", async () => {
    mockFetchSession.mockResolvedValue({
      session: verifiedSession,
      aal2Required: false,
    });
    persistWorkspaceId("tea-org");
    persistWorkspaceShape("tea-other", ORG_SHAPE);

    const ctx = await runRootBeforeLoad();
    expect(ctx.workspaceId).toBe("tea-org");
    expect(ctx.workspaceShape).toBeNull();
  });

  it("returns null workspaceId and workspaceShape when the session is unverified", async () => {
    mockFetchSession.mockResolvedValue({
      session: null,
      aal2Required: false,
    });
    persistWorkspaceId("tea-org");
    persistWorkspaceShape("tea-org", ORG_SHAPE);

    const ctx = await runRootBeforeLoad();
    expect(ctx.workspaceId).toBeNull();
    expect(ctx.workspaceShape).toBeNull();
    expect(runRootLoader(ctx)).toMatchObject({
      workspaceId: null,
      workspaceShape: null,
    });
  });
});
