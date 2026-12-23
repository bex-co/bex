import { describe, expect, it } from "vitest";
import type { Session } from "@ory/client-fetch";
import { Route as SetupPasswordRoute } from "@/routes/setup.password";
import { Route as SetupPaymentRoute } from "@/routes/setup.payment";

const session = (...methods: string[]) =>
  ({
    id: "ses-1",
    authentication_methods: methods.map((method) => ({ method, aal: "aal1" })),
    identity: {
      traits: { email: "dev@example.com" },
      verifiable_addresses: [{ value: "dev@example.com", verified: true }],
    },
  }) as unknown as Session;

/** Where a route's beforeLoad sends a session, or undefined when it renders. */
function redirectOf(
  route: { options: { beforeLoad?: unknown } },
  current: Session | null,
  next?: string,
) {
  const beforeLoad = route.options.beforeLoad as (ctx: object) => void;
  try {
    beforeLoad({
      context: { session: current },
      location: { href: "/here" },
      search: { next },
    });
  } catch (thrown) {
    const { options } = thrown as { options: { href?: string; to?: string } };
    return options.href ?? options.to;
  }
  return undefined;
}

describe("/setup/password", () => {
  it("opens for a sign-up that still owes its password", () => {
    expect(redirectOf(SetupPasswordRoute, session("code"))).toBeUndefined();
  });

  it("sends anyone else on, and a session-less visitor to sign in", () => {
    expect(
      redirectOf(SetupPasswordRoute, session("password"), "/services"),
    ).toBe("/setup/payment?next=%2Fservices");
    expect(
      redirectOf(
        SetupPasswordRoute,
        session("code", "password"),
        "//evil.example",
      ),
    ).toBe("/setup/payment");
    expect(redirectOf(SetupPasswordRoute, null)).toBe("/auth/login");
  });

  it("comes before the payment step", () => {
    expect(redirectOf(SetupPaymentRoute, session("code"), "/services")).toBe(
      "/setup/password?next=%2Fservices",
    );
    expect(
      redirectOf(SetupPaymentRoute, session("code", "password"), "/services"),
    ).toBeUndefined();
  });
});
