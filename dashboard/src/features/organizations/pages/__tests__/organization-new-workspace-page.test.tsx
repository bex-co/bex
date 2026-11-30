import { describe, expect, it, vi, beforeEach } from "vitest";
import type { ReactNode } from "react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { toast } from "sonner";
import { OrganizationDocument } from "@/graphql/definitions";
import { OrganizationNewWorkspacePage } from "@/features/organizations/pages/organization-new-workspace-page";
import { OrganizationNewWorkspaceRouteSkeleton } from "@/features/organizations/components/organization-route-skeletons";
import { useOrganizations } from "@/features/organizations/hooks/use-organizations";
import {
  KNOWN_FROM,
  organization,
  pageStructure,
  refusal,
  scriptedClient,
} from "@/features/organizations/__tests__/org-fixtures";
import type { Organization } from "@/features/organizations/types";

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}));

vi.mock("@/features/organizations/hooks/use-organization-login-check", () => ({
  useOrganizationLoginCheck: () => null,
}));

const setCurrentWorkspaceId = vi.fn();
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ setCurrentWorkspaceId }),
}));

beforeEach(() => {
  setCurrentWorkspaceId.mockReset();
  vi.mocked(toast.success).mockReset();
  vi.mocked(toast.error).mockReset();
  vi.mocked(useOrganizations).mockReturnValue({ organizations: [] });
});

const created = (name: string, privacy: string) => ({
  createOrganizationWorkspace: {
    __typename: "Workspace",
    id: "tea-new",
    name,
    slug: name,
    plan: "scale",
    privacy,
  },
});

function sentVariables(
  sent: { name: string; variables: Record<string, unknown> }[],
  name: string,
) {
  return sent.filter((op) => op.name === name).map((op) => op.variables);
}

function renderAtNewWorkspaceRoute(element: ReactNode) {
  const rootRoute = createRootRoute();
  const page = createRoute({
    getParentRoute: () => rootRoute,
    path: "/organization/$orgId/new/workspace",
    component: () => element,
  });
  const orgWorkspaces = createRoute({
    getParentRoute: () => rootRoute,
    path: "/org/$orgId/workspaces",
    component: () => <p>org-workspaces</p>,
  });
  const home = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <p>overview</p>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([page, orgWorkspaces, home]),
    history: createMemoryHistory({
      initialEntries: ["/organization/org-1/new/workspace"],
    }),
    context: { client: {} as never, session: null },
  });
  return { ...render(<RouterProvider router={router} />), router };
}

function renderPage(
  answers: Parameters<typeof scriptedClient>[0],
) {
  const script = scriptedClient({
    Organization: () => ({ organization: organization("OWNER") }),
    Workspaces: () => ({ workspaces: [] }),
    ...answers,
  });
  const view = renderAtNewWorkspaceRoute(
    <ApolloProvider client={script.client}>
      <OrganizationNewWorkspacePage organizationId="org-1" />
    </ApolloProvider>,
  );
  return { ...view, sent: script.sent };
}

function renderPending(
  org: Organization,
  knownFrom: (typeof KNOWN_FROM)[number],
) {
  const client = new ApolloClient({
    link: ApolloLink.empty(),
    cache: new InMemoryCache(),
  });
  if (knownFrom === "org entry") {
    client.writeQuery({
      query: OrganizationDocument,
      variables: { id: org.id },
      data: { organization: org },
    });
  }
  vi.mocked(useOrganizations).mockReturnValue({
    organizations: knownFrom === "org list" ? [org] : [],
  });
  return renderAtNewWorkspaceRoute(
    <ApolloProvider client={client}>
      <OrganizationNewWorkspaceRouteSkeleton />
    </ApolloProvider>,
  );
}

describe("OrganizationNewWorkspacePage (w3/157)", () => {
  it("shows Workspace Details with the organization chosen, Invite-only selected, and the org's plan without a price or payment step", async () => {
    renderPage({});

    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Create a workspace",
      }),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("heading", {
        level: 2,
        name: "Workspace Details",
      }),
    ).toBeInTheDocument();

    const nameInput = screen.getByLabelText("Name");
    expect(nameInput).toHaveFocus();

    const orgInput = screen.getByLabelText("Organization");
    expect(orgInput).toHaveValue("Acme");
    expect(orgInput).toHaveAttribute("readonly");

    expect(screen.getByRole("radio", { name: /^Invite-only/ })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    expect(screen.getByRole("radio", { name: /^Public/ })).toHaveAttribute(
      "aria-checked",
      "false",
    );

    const plan = screen.getByTestId("organization-plan-included");
    expect(plan).toHaveTextContent("Included in your organization's plan");
    expect(plan).toHaveTextContent("Scale plan, at no additional cost");
    expect(screen.getByRole("main")).not.toHaveTextContent("$");
    expect(screen.queryByLabelText("Billing Email")).toBeNull();
  });

  it("creates an Invite-only workspace by default, selects it, and opens overview", async () => {
    const { sent, router } = renderPage({
      CreateOrganizationWorkspace: () => created("acme-ml", "invite_only"),
    });
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Name"), "  acme-ml ");
    await user.click(screen.getByRole("button", { name: "Create Workspace" }));

    await waitFor(() =>
      expect(sentVariables(sent, "CreateOrganizationWorkspace")).toEqual([
        { organizationId: "org-1", name: "acme-ml", privacy: "invite_only" },
      ]),
    );
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith("Created acme-ml."),
    );
    expect(setCurrentWorkspaceId).toHaveBeenCalledWith("tea-new");
    await screen.findByText("overview");
    expect(router.state.location.pathname).toBe("/");
  });

  it("creates a Public workspace when Public is chosen", async () => {
    const { sent } = renderPage({
      CreateOrganizationWorkspace: () => created("acme-web", "public"),
    });
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Name"), "acme-web");
    await user.click(screen.getByRole("radio", { name: /^Public/ }));
    await user.click(screen.getByRole("button", { name: "Create Workspace" }));

    await waitFor(() =>
      expect(sentVariables(sent, "CreateOrganizationWorkspace")).toEqual([
        { organizationId: "org-1", name: "acme-web", privacy: "public" },
      ]),
    );
    await screen.findByText("overview");
  });

  it("returns to the organization's Workspaces page on Cancel", async () => {
    const { router } = renderPage({});
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Cancel" }));
    await screen.findByText("org-workspaces");
    expect(router.state.location.pathname).toBe("/org/org-1/workspaces");
  });

  it("shows bex-api's refusal in the user's words without leaving the page", async () => {
    const { router } = renderPage({
      CreateOrganizationWorkspace: () => refusal("FORBIDDEN") as never,
    });
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Name"), "acme-ml");
    await user.click(screen.getByRole("button", { name: "Create Workspace" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "You don't have permission to do that in this organization.",
    );
    expect(setCurrentWorkspaceId).not.toHaveBeenCalled();
    expect(router.state.location.pathname).toBe(
      "/organization/org-1/new/workspace",
    );
  });

  it.each(["MEMBER", "GUEST"] as const)(
    "tells a %s that only Owners can create workspaces and links back",
    async (role) => {
      renderPage({
        Organization: () => ({ organization: organization(role) }),
      });
      expect(
        await screen.findByText("Only Owners can create workspaces"),
      ).toBeInTheDocument();
      expect(screen.queryByLabelText("Name")).toBeNull();
      expect(
        screen.getByRole("link", { name: "Back to Workspaces" }),
      ).toHaveAttribute("href", "/org/org-1/workspaces");
    },
  );

  it("says when the organization is not found", async () => {
    renderPage({
      Organization: () => refusal("ORGANIZATION_NOT_FOUND") as never,
    });
    expect(
      await screen.findByText("Organization not found"),
    ).toBeInTheDocument();
  });

  it.each(
    (["OWNER", "MEMBER", "GUEST"] as const).flatMap((role) =>
      KNOWN_FROM.map((knownFrom) => [role, knownFrom] as const),
    ),
  )(
    "pending skeleton matches ready structure for an %s known from the %s",
    async (role, knownFrom) => {
      const org = organization(role);
      const ready = renderPage({
        Organization: () => ({ organization: org }),
      });
      if (role === "OWNER") {
        await screen.findByLabelText("Organization");
      } else {
        await screen.findByText("Only Owners can create workspaces");
      }
      const readyStructure = pageStructure(ready.container);
      ready.unmount();

      const pending = renderPending(org, knownFrom);
      await waitFor(() =>
        expect(
          pending.container.querySelector(
            '[data-route-skeleton="organization-new-workspace"]',
          ),
        ).not.toBeNull(),
      );
      expect(pageStructure(pending.container)).toEqual(readyStructure);
    },
  );
});
