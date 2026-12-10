import {
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from "vitest";
import type { ReactNode } from "react";
import { render } from "@testing-library/react";
import { MockedProvider } from "@apollo/client/testing/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type RouteComponent,
} from "@tanstack/react-router";
import { AccountTwoFactorRequirementsDocument } from "@/graphql/definitions";

// w3/m707: Render links three sections bex's pages name otherwise —
// `/settings#account-security`, `/billing#free-usage` and
// `/billing#unbilled-charges` — and each opens scrolled to bex's card.
// Every card is a stub; the pages' own sections and the scroll hook run.

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));
vi.mock("@/features/usage/hooks/use-usage", () => ({
  useUsage: () => ({ summary: null, loading: false, error: undefined }),
}));
for (const [path, name] of [
  ["@/features/usage/components/resource-caps", "WorkspaceResourceCaps"],
  ["@/features/usage/components/plan-card", "PlanCard"],
  ["@/features/usage/components/payment-method-card", "PaymentMethodCard"],
  ["@/features/usage/components/billing-email-card", "BillingEmailCard"],
  ["@/features/usage/components/billing-info-card", "BillingInfoCard"],
  ["@/features/usage/components/charges-card", "ChargesCard"],
  ["@/features/usage/components/agent-model-card", "AgentModelCard"],
  ["@/features/usage/components/usage-navigation", "UsageNavigation"],
  ["@/features/api-keys/components/api-keys-panel", "ApiKeysPanel"],
  ["@/features/ssh-keys/components/ssh-keys-panel", "SSHKeysPanel"],
  ["@/features/git/components/connect-github-card", "ConnectGithubCard"],
  [
    "@/features/auth/pages/settings-page/security-compliance-section",
    "SecurityComplianceSection",
  ],
  [
    "@/features/auth/pages/settings-page/account-deletion-card",
    "AccountDeletionCard",
  ],
  ["@/features/auth/pages/settings-page/appearance-card", "AppearanceCard"],
  [
    "@/features/auth/pages/settings-page/account-avatar-card",
    "AccountAvatarCard",
  ],
  [
    "@/features/environments/components/environment-env-groups-card",
    "EnvironmentEnvGroupsCard",
  ],
  [
    "@/features/environments/components/environment-networking-card",
    "EnvironmentNetworkingCard",
  ],
  [
    "@/features/environments/components/environment-settings-navigation",
    "EnvironmentSettingsNavigation",
  ],
] as const) {
  vi.doMock(path, () => ({ [name]: () => null }));
}
vi.mock(
  "@/features/environments/components/environment-settings-cards",
  () => ({
    EnvironmentNameCard: () => null,
    EnvironmentPermissionsCard: () => null,
    EnvironmentConnectionsCard: () => null,
    EnvironmentDeleteCard: () => null,
  }),
);
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: () => ({ environments: [] }),
}));
vi.mock(
  "@/features/environments/hooks/use-environment-settings-access",
  () => ({
    useEnvironmentSettingsAccess: () => ({
      sections: [
        "name",
        "permissions",
        "cross-environment-connections",
        "environment-groups",
        "networking",
        "delete-environment",
      ],
      createReason: undefined,
      deleteReason: undefined,
      connectionsGated: false,
      belowScale: false,
    }),
  }),
);
vi.mock("@/features/environments/hooks/use-protected-placement", () => ({
  useProtectedPlacement: () => ({ restricts: () => false, reason: undefined }),
}));
vi.mock("@/features/usage/components/billing-summary-cards", () => ({
  CreditBalanceCard: () => null,
  InvoiceHistoryCard: () => null,
}));
vi.mock("@/common/hooks/use-ory-flow", () => ({ useOryFlow: () => null }));

const scrolled: string[] = [];

// The pages' first import transforms their module graphs, about 4 s on its
// own and past the 10 s test timeout on a loaded run, so it happens once here
// (after the mocks above) and each case times only its own page.
beforeAll(async () => {
  await Promise.all([
    import("@/features/usage/components/usage-page"),
    import("@/features/auth/pages/settings-page"),
    import("@/features/environments/pages/environment-settings-page"),
  ]);
}, 60_000);

beforeEach(() => {
  scrolled.length = 0;
  Element.prototype.scrollIntoView = vi.fn(function (this: Element) {
    scrolled.push(this.id);
  });
});

afterEach(() => {
  document.body.innerHTML = "";
});

async function open(path: string, hash: string) {
  const { UsagePage } = await import("@/features/usage/components/usage-page");
  const { default: SettingsPage } =
    await import("@/features/auth/pages/settings-page");
  const { EnvironmentSettingsPage } =
    await import("@/features/environments/pages/environment-settings-page");
  const root = createRootRoute();
  const router = createRouter({
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: "/billing",
        component: UsagePage as RouteComponent,
      }),
      createRoute({
        getParentRoute: () => root,
        path: "/settings",
        component: SettingsPage as RouteComponent,
      }),
      createRoute({
        getParentRoute: () => root,
        path: "/workspace/settings",
        component: () => <section id="build-pipeline" />,
      }),
      createRoute({
        getParentRoute: () => root,
        path: "/project/$projectId/environment/$environmentId/settings",
        loader: () => ({
          projectName: "demo",
          environment: {
            state: "ready" as const,
            resource: {
              id: "env-1",
              name: "Production",
              protectedStatus: "unprotected",
              networkIsolationEnabled: false,
            },
          },
        }),
        component: EnvironmentSettingsPage as RouteComponent,
      }),
    ]),
    history: createMemoryHistory({ initialEntries: [`${path}#${hash}`] }),
  });
  await router.load();
  render(
    <MockedProvider
      mocks={[
        {
          request: { query: AccountTwoFactorRequirementsDocument },
          result: {
            data: {
              accountTwoFactorRequirements: {
                __typename: "AccountTwoFactorRequirements",
                enrolled: false,
                requiredBy: [],
              },
            },
          },
        },
      ]}
    >
      <RouterProvider router={router} />
    </MockedProvider>,
  );
  return router;
}

describe("Render's section anchors land on bex's cards (w3/m707, w3/147)", () => {
  it.each([
    ["/settings", "account-security", "account"],
    ["/billing", "free-usage", "included-usage"],
    ["/billing", "unbilled-charges", "charges"],
    ["/project/prj-1/environment/env-1/settings", "networking", "networking"],
  ])("scrolls %s#%s to #%s", async (path, hash, card) => {
    await open(path, hash);
    await vi.waitFor(() => expect(scrolled).toContain(card));
  });

  it("still scrolls bex's own anchor to its card", async () => {
    await open("/billing", "charges");
    await vi.waitFor(() => expect(scrolled).toContain("charges"));
  });

  // w3/147: a full load of `/u/<id>/settings#build-pipeline` lands on
  // `/settings#build-pipeline` after SSR's 307 redirect, and replaces itself
  // with `/workspace/settings#build-pipeline`.
  it("redirects /settings#build-pipeline to /workspace/settings#build-pipeline", async () => {
    const router = await open("/settings", "build-pipeline");
    await vi.waitFor(() =>
      expect(router.state.location.pathname).toBe("/workspace/settings"),
    );
    expect(router.state.location.hash).toBe("build-pipeline");
    expect(router.history.length).toBe(1);
  });
});
