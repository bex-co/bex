import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Session } from "@ory/client-fetch";
import { resetTabAccountForTests } from "@/common/lib/ory/tab-account";

const { mockFetchSession } = vi.hoisted(() => ({ mockFetchSession: vi.fn() }));
vi.mock("@/common/server-fn/session", () => ({
  fetchSession: (...args: unknown[]) => mockFetchSession(...args),
}));
vi.mock(
  "@/common/components/dashboard-layout/contextual-rails",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/common/components/dashboard-layout/contextual-rails")
    >()),
    preloadContextualRailForMatches: () => Promise.resolve(),
  }),
);

import { Route as RootRoute } from "@/routes/__root";

const signedIn = (verified: boolean) =>
  ({
    id: "ses-1",
    active: true,
    identity: {
      id: "usr-1",
      traits: { email: "dev@example.com" },
      verifiable_addresses: [
        { via: "email", value: "dev@example.com", verified },
      ],
    },
  }) as unknown as Session;

/** Where the root route sends a navigation to `href`: undefined lets it through. */
async function sentTo(href: string, session: Session | null) {
  mockFetchSession.mockResolvedValue({ session, aal2Required: false });
  const beforeLoad = RootRoute.options.beforeLoad as unknown as (args: {
    matches: unknown[];
    location: { pathname: string; href: string };
    preload: boolean;
  }) => Promise<unknown>;
  try {
    await beforeLoad({
      matches: [],
      location: { pathname: href.split(/[?#]/)[0], href },
      preload: false,
    });
    return undefined;
  } catch (thrown) {
    return (thrown as { options: { href?: string } }).options.href;
  }
}

// ADR075 D8: an unverified person sees the verification page and nothing else.
// The root route decides it for every route, those outside the dashboard shell
// included.
describe("the verification wall", () => {
  beforeEach(() => resetTabAccountForTests());

  it.each([
    "/",
    "/services/srv-1/logs?tab=live",
    "/settings",
    "/billing",
    "/no/such/page",
    "/setup/password",
    "/setup/payment?next=%2Fservices",
    "/invite",
    "/auth/login?login_challenge=lc-1",
    "/auth/sign-up",
    "/auth/forgot-password",
    "/auth/reset-password",
    "/auth/consent?consent_challenge=cc-1",
    "/auth/device?user_code=ABCDEFGH&device_challenge=dc-1",
    "/auth/device/success",
    "/auth/verification-help",
  ])("replaces %s with the wall, which comes back to it", async (href) => {
    const next = href === "/" ? "" : `?next=${encodeURIComponent(href)}`;
    expect(await sentTo(href, signedIn(false))).toBe(
      `/auth/verification${next}`,
    );
  });

  it.each(["/auth/error?id=e-1", "/auth/account-deleted"])(
    "replaces %s, which has nothing to come back to",
    async (href) => {
      expect(await sentTo(href, signedIn(false))).toBe("/auth/verification");
    },
  );

  it.each([
    "/auth/verification?flow=f-1",
    "/auth/logout",
    "/team-invite/0123456789abcdef0123456789abcdef",
    "/org-invite/0123456789abcdef0123456789abcdef",
    // The router matches a path in any case.
    "/Team-Invite/0123456789abcdef0123456789abcdef",
    "/ORG-INVITE/0123456789abcdef0123456789abcdef",
    "/Auth/Logout",
  ])("leaves %s open", async (href) => {
    expect(await sentTo(href, signedIn(false))).toBeUndefined();
  });

  it("never stands before a verified or a signed-out visitor", async () => {
    for (const href of ["/", "/settings", "/auth/login", "/invite"]) {
      expect(await sentTo(href, signedIn(true))).toBeUndefined();
      expect(await sentTo(href, null)).toBeUndefined();
    }
  });
});
