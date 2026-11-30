import type { ReactNode } from "react";
import { describe, expect, it, vi, beforeEach } from "vitest";
import { screen, waitFor } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { GraphQLError } from "graphql";
import { Observable } from "rxjs";
import { OrganizationDocument } from "@/graphql/definitions";
import { loadOrganizationRoute } from "@/features/organizations/lib/organization-route-loader";
import { OrganizationWorkspacesPage } from "@/features/organizations/pages/organization-workspaces-page";
import { OrganizationMembersPage } from "@/features/organizations/pages/organization-members-page";
import { OrganizationSettingsPage } from "@/features/organizations/pages/organization-settings-page";
import { useOrganizations } from "@/features/organizations/hooks/use-organizations";
import {
  organization,
  refusal,
  renderAtOrgRoute,
} from "@/features/organizations/__tests__/org-fixtures";
import type { RouterContext } from "@/common/types/router-context";
import type { OrganizationSection } from "@/features/organizations/types";

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ setCurrentWorkspaceId: vi.fn() }),
}));

type WireAnswer =
  { data?: Record<string, unknown>; errors?: GraphQLError[] } | Error;

/**
 * A real Apollo client whose link returns the exact wire shape bex-api sends —
 * including `{ data: { organization: null }, errors: [...] }` for nullable
 * GraphQL field errors and `observer.error(err)` for transport failures.
 */
function wireClient(
  respond: (name: string, variables: Record<string, unknown>) => WireAnswer,
) {
  const sent: Array<{ name: string; variables: Record<string, unknown> }> = [];
  const link = new ApolloLink(
    (operation) =>
      new Observable((observer) => {
        const name = operation.operationName ?? "";
        sent.push({ name, variables: operation.variables });
        const answer = respond(name, operation.variables);
        if (answer instanceof Error) {
          observer.error(answer);
          return;
        }
        observer.next(answer);
        observer.complete();
      }),
  );
  const client = new ApolloClient({
    link,
    cache: new InMemoryCache(),
  });
  return { client, sent };
}

function pageFor(section: OrganizationSection, orgId: string) {
  if (section === "workspaces") {
    return <OrganizationWorkspacesPage organizationId={orgId} />;
  }
  if (section === "members") {
    return <OrganizationMembersPage organizationId={orgId} />;
  }
  return <OrganizationSettingsPage organizationId={orgId} />;
}

beforeEach(() => {
  vi.mocked(useOrganizations).mockReturnValue({ organizations: [] });
});

describe("useOrganization after loadOrganizationRoute (w3/167)", () => {
  const orgId = "org-d0000000000000000000";

  it.each(["workspaces", "members", "settings"] as const)(
    "draws 'Organization not found' on %s after client-side navigation when bex-api answers ORGANIZATION_NOT_FOUND with data.organization: null",
    async (section) => {
      const { client, sent } = wireClient((name) => {
        if (name === "Organization") {
          return {
            data: { organization: null },
            errors: [refusal("ORGANIZATION_NOT_FOUND")],
          };
        }
        if (name === "OrganizationMembers") {
          return { errors: [refusal("ORGANIZATION_NOT_FOUND")] };
        }
        return { data: {} };
      });

      await loadOrganizationRoute(
        {
          context: { client } as unknown as RouterContext,
          params: { orgId },
          cause: "enter",
        },
        section,
      );

      renderAtOrgRoute(
        section,
        <ApolloProvider client={client}>
          {pageFor(section, orgId)}
        </ApolloProvider>,
      );

      expect(
        await screen.findByText("Organization not found"),
      ).toBeInTheDocument();
      expect(
        screen.getByText("It doesn't exist, or you're not one of its members."),
      ).toBeInTheDocument();
      expect(screen.queryByText("Couldn't load the organization")).toBeNull();
      expect(sent.filter((op) => op.name === "Organization")).toHaveLength(1);
    },
  );

  it.each(["workspaces", "members", "settings"] as const)(
    "draws 'Organization not found' on %s on a full load (dehydrated SSR cache)",
    async (section) => {
      const server = wireClient((name) => {
        if (name === "Organization") {
          return {
            data: { organization: null },
            errors: [refusal("ORGANIZATION_NOT_FOUND")],
          };
        }
        if (name === "OrganizationMembers") {
          return { errors: [refusal("ORGANIZATION_NOT_FOUND")] };
        }
        return { data: {} };
      });

      await loadOrganizationRoute(
        {
          context: { client: server.client } as unknown as RouterContext,
          params: { orgId },
          cause: "enter",
        },
        section,
      );

      // Hydrate a fresh browser client from the SSR cache; no second fetch runs.
      const browser = wireClient(() => new Error("unexpected network call"));
      browser.client.cache.restore(server.client.cache.extract());

      renderAtOrgRoute(
        section,
        <ApolloProvider client={browser.client}>
          {pageFor(section, orgId)}
        </ApolloProvider>,
      );

      expect(
        await screen.findByText("Organization not found"),
      ).toBeInTheDocument();
      expect(screen.queryByText("Couldn't load the organization")).toBeNull();
      expect(browser.sent).toHaveLength(0);
    },
  );

  it("still draws 'Couldn't load the organization' when the read fails with INTERNAL", async () => {
    const { client } = wireClient((name) => {
      if (name === "Organization") {
        return {
          data: { organization: null },
          errors: [refusal("INTERNAL")],
        };
      }
      return { data: {} };
    });

    await loadOrganizationRoute(
      {
        context: { client } as unknown as RouterContext,
        params: { orgId },
        cause: "enter",
      },
      "workspaces",
    );

    renderAtOrgRoute(
      "workspaces",
      <ApolloProvider client={client}>
        <OrganizationWorkspacesPage organizationId={orgId} />
      </ApolloProvider>,
    );

    expect(
      await screen.findByText("Couldn't load the organization"),
    ).toBeInTheDocument();
    expect(screen.getByText("Try again in a moment.")).toBeInTheDocument();
    expect(screen.queryByText("Organization not found")).toBeNull();
  });

  it("still draws 'Couldn't load the organization' on a transport failure", async () => {
    const { client } = wireClient(() => new Error("Failed to fetch"));

    await loadOrganizationRoute(
      {
        context: { client } as unknown as RouterContext,
        params: { orgId },
        cause: "enter",
      },
      "workspaces",
    );

    renderAtOrgRoute(
      "workspaces",
      <ApolloProvider client={client}>
        <OrganizationWorkspacesPage organizationId={orgId} />
      </ApolloProvider>,
    );

    expect(
      await screen.findByText("Couldn't load the organization"),
    ).toBeInTheDocument();
    expect(screen.queryByText("Organization not found")).toBeNull();
  });

  it("replaces a previously cached org with 'Organization not found' after removal", async () => {
    const { client } = wireClient(() => ({
      data: { organization: null },
      errors: [refusal("ORGANIZATION_NOT_FOUND")],
    }));
    client.writeQuery({
      query: OrganizationDocument,
      variables: { id: "org-1" },
      data: { organization: organization("OWNER") },
    });

    await loadOrganizationRoute(
      {
        context: { client } as unknown as RouterContext,
        params: { orgId: "org-1" },
        cause: "enter",
      },
      "workspaces",
    );

    renderAtOrgRoute(
      "workspaces",
      <ApolloProvider client={client}>
        <OrganizationWorkspacesPage organizationId="org-1" />
      </ApolloProvider>,
    );

    expect(
      await screen.findByText("Organization not found"),
    ).toBeInTheDocument();
  });

  it("evicts a stale cached not-found if a later navigation fails with a transport error", async () => {
    let fail = false;
    const { client } = wireClient(() =>
      fail
        ? new Error("Failed to fetch")
        : {
            data: { organization: null },
            errors: [refusal("ORGANIZATION_NOT_FOUND")],
          },
    );

    await loadOrganizationRoute(
      {
        context: { client } as unknown as RouterContext,
        params: { orgId },
        cause: "enter",
      },
      "workspaces",
    );

    fail = true;
    await loadOrganizationRoute(
      {
        context: { client } as unknown as RouterContext,
        params: { orgId },
        cause: "enter",
      },
      "workspaces",
    );

    renderAtOrgRoute(
      "workspaces",
      <ApolloProvider client={client}>
        <OrganizationWorkspacesPage organizationId={orgId} />
      </ApolloProvider>,
    );

    await waitFor(() =>
      expect(
        screen.getByText("Couldn't load the organization"),
      ).toBeInTheDocument(),
    );
    expect(screen.queryByText("Organization not found")).toBeNull();
  });
});
