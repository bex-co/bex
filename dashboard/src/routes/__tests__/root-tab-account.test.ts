import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Session } from "@ory/client-fetch";
import {
  installTabAccountSync,
  resetTabAccountForTests,
} from "@/common/lib/ory/tab-account";

const { mockFetchSession } = vi.hoisted(() => ({
  mockFetchSession: vi.fn(),
}));

vi.mock("@/common/server-fn/session", () => ({
  fetchSession: (...args: unknown[]) => mockFetchSession(...args),
}));

vi.mock(
  "@/common/components/dashboard-layout/contextual-rails",
  async (importOriginal) => {
    const actual =
      await importOriginal<
        typeof import("@/common/components/dashboard-layout/contextual-rails")
      >();
    return {
      ...actual,
      preloadContextualRailForMatches: () => Promise.resolve(),
    };
  },
);

import { Route as RootRoute } from "@/routes/__root";

function signedIn(account: string): Session {
  return {
    id: `ses-${account}`,
    active: true,
    identity: {
      id: account,
      verifiable_addresses: [{ verified: true, via: "email", value: "a@b.c" }],
    },
  } as unknown as Session;
}

function navigate(href: string): Promise<unknown> {
  const beforeLoad = RootRoute.options.beforeLoad as unknown as (args: {
    matches: unknown[];
    location: { pathname: string; href: string };
    preload: boolean;
  }) => Promise<unknown>;
  return beforeLoad({
    matches: [],
    location: { pathname: href.split(/[?#]/)[0], href },
    preload: false,
  });
}

describe("the root route and the tab's account", () => {
  let reload: ReturnType<typeof vi.fn<(href: string) => void>>;

  beforeEach(() => {
    resetTabAccountForTests();
    reload = vi.fn<(href: string) => void>();
    installTabAccountSync(reload);
    mockFetchSession.mockReset();
  });

  afterEach(() => {
    resetTabAccountForTests();
  });

  it("renders a navigation while the same account is signed in", async () => {
    mockFetchSession.mockResolvedValue({
      session: signedIn("usr-a"),
      aal2Required: false,
    });
    await navigate("/");

    await expect(navigate("/services/srv-1")).resolves.toMatchObject({
      session: { identity: { id: "usr-a" } },
    });
    expect(reload).not.toHaveBeenCalled();
  });

  it("reloads the destination instead of rendering it once another account is signed in", async () => {
    mockFetchSession.mockResolvedValue({
      session: signedIn("usr-a"),
      aal2Required: false,
    });
    await navigate("/");

    mockFetchSession.mockResolvedValue({
      session: signedIn("usr-b"),
      aal2Required: false,
    });
    const rendered = vi.fn();
    void navigate("/services/srv-1?tab=logs#latest").then(rendered);
    await vi.waitFor(() =>
      expect(reload).toHaveBeenCalledWith(
        `${window.location.origin}/services/srv-1?tab=logs`,
      ),
    );
    await new Promise((resolve) => setTimeout(resolve, 50));

    expect(rendered).not.toHaveBeenCalled();
  });
});
