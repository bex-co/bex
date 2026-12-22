import { beforeEach, describe, expect, it, vi } from "vitest";
import { render } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { EnvironmentSettingsPageSkeleton } from "@/common/components/route-skeletons";
import { EnvironmentsDocument } from "@/graphql/definitions";
import type { Capabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  WorkspaceContext,
  type WorkspaceContextValue,
} from "@/features/workspaces/context/context";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";

// The settings page's loading frame draws what the cache already knows of the
// environment (w1/m683): opened from its project's page, the list is there.

const route = vi.hoisted(() => ({ environmentId: "" }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useParams: () => ({
    projectId: "prj-shop",
    environmentId: route.environmentId,
  }),
}));

const viewer = vi.hoisted(() => ({ capabilities: {} as Capabilities }));
vi.mock(
  "@/features/capabilities/hooks/use-capabilities",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/capabilities/hooks/use-capabilities")
    >()),
    useCapabilities: () => viewer.capabilities,
  }),
);

const STAGING = "evm-d9m8su2ju7hc73cp2v4g";
const rule = (cidrBlock: string) => ({
  __typename: "IPAllowListEntry",
  cidrBlock,
  description: "office",
});

function environment(overrides: Record<string, unknown> = {}) {
  return {
    __typename: "Environment",
    id: STAGING,
    projectId: "prj-shop",
    name: "Staging",
    ownerId: "tea-1",
    createdAt: "2026-11-29T00:00:00Z",
    serviceIds: [],
    databaseIds: [],
    keyValueIds: [],
    envGroupIds: [],
    protectedStatus: "unprotected",
    networkIsolationEnabled: false,
    ipAllowList: ["0.0.0.0/0", "::/0"],
    ipAllowListEntries: [rule("0.0.0.0/0"), rule("::/0")],
    ipAllowListProxiedDomains: [],
    ...overrides,
  };
}

const other = environment({
  id: "evm-d9m8su2ju7hc73cp2v50",
  name: "Production",
  envGroupIds: ["evg-1", "evg-2", "evg-3", "evg-4"],
});

/** The frame over a cache holding `environments` (none when not given). */
function frame(
  environments?: Array<Record<string, unknown>>,
  plan = "scale",
): { container: HTMLElement; text: string; requests: string[] } {
  const requests: string[] = [];
  const cache = new InMemoryCache(apolloCacheConfig);
  if (environments) {
    cache.writeQuery({
      query: EnvironmentsDocument,
      variables: { projectId: "prj-shop" },
      data: { environments } as never,
    });
  }
  const client = new ApolloClient({
    cache,
    link: new ApolloLink((operation) => {
      requests.push(operation.operationName ?? "");
      return new Observable(() => undefined);
    }),
  });
  const workspace = {
    currentWorkspaceId: "tea-1",
    currentWorkspace: { id: "tea-1", plan },
  } as WorkspaceContextValue;
  const { container } = render(
    <ApolloProvider client={client}>
      <WorkspaceContext.Provider value={workspace}>
        <EnvironmentSettingsPageSkeleton />
      </WorkspaceContext.Provider>
    </ApolloProvider>,
  );
  return { container, text: container.textContent ?? "", requests };
}

const envGroupRows = (container: HTMLElement) =>
  container.querySelectorAll(
    '[data-skeleton-region="env-groups-table"] tbody tr',
  ).length;
const ruleRows = (container: HTMLElement) =>
  container.querySelector('[data-preview="ip-rule-rows"]')?.children.length ??
  0;

const NONE = "No environment groups found";
const ONLY = "projects require at least one environment";
const PAYWALL = "by upgrading to the Pro plan";

beforeEach(() => {
  route.environmentId = STAGING;
  viewer.capabilities = mockCapabilities();
});

describe("EnvironmentSettingsPageSkeleton (w1/m683)", () => {
  it("draws a row per env group and per rule, and no notice beside another environment", () => {
    const { container, text, requests } = frame([
      other,
      environment({
        envGroupIds: ["evg-a", "evg-b"],
        ipAllowListEntries: ["0.0.0.0/0", "::/0", "203.0.113.0/24"].map(rule),
      }),
    ]);
    expect(envGroupRows(container)).toBe(2);
    expect(text).not.toContain(NONE);
    expect(ruleRows(container)).toBe(3);
    expect(text).not.toContain(ONLY);
    expect(requests).toEqual([]);
  });

  it("draws the line, not a table, for an environment with no env groups", () => {
    const { container, text } = frame([other, environment()]);
    expect(envGroupRows(container)).toBe(0);
    expect(
      container.querySelector('[data-skeleton-region="env-groups-table"]'),
    ).toBeNull();
    expect(text).toContain(NONE);
  });

  it("draws the notice on a project's only environment", () => {
    expect(frame([environment()]).text).toContain(ONLY);
  });

  it("draws the blocked line for an emptied list, and the proxied-domain notice", () => {
    const { container, text } = frame([
      other,
      environment({
        ipAllowListEntries: [],
        ipAllowListProxiedDomains: ["www.example.com"],
      }),
    ]);
    expect(ruleRows(container)).toBe(0);
    expect(text).toContain("will DENY all traffic");
    expect(
      container.querySelector(
        '[data-skeleton-region="ip-allow-list-proxied-notice"]',
      ),
    ).not.toBeNull();
  });

  it("below Scale draws the reset only where the rules restrict something", () => {
    const open = frame([other, environment()], "hobby").text;
    expect(open).toContain("Open to all source IPs");
    expect(open).not.toContain("Reset to allow all");

    const restricted = frame(
      [other, environment({ ipAllowListEntries: [rule("203.0.113.0/24")] })],
      "hobby",
    ).text;
    expect(restricted).not.toContain("Open to all source IPs");
    expect(restricted).toContain("Reset to allow all");
    // The rules themselves are not shown.
    expect(restricted).not.toContain("203.0.113.0/24");
  });

  it("below Pro draws the Connections gate unless the environment is isolated", () => {
    expect(frame([other, environment()], "hobby").text).toContain(PAYWALL);
    expect(
      frame([other, environment({ networkIsolationEnabled: true })], "hobby")
        .text,
    ).not.toContain(PAYWALL);
  });

  it("below Pro draws the Permissions gate unless the environment is protected (w41/m3)", () => {
    const gate =
      "Protected environments and team collaboration are available on the Pro plan.";
    expect(frame([other, environment()], "hobby").text).toContain(gate);
    expect(
      frame([other, environment({ protectedStatus: "protected" })], "hobby")
        .text,
    ).not.toContain(gate);
    expect(frame([other, environment()], "pro").text).not.toContain(gate);
  });

  it("draws the Delete card a member will get", () => {
    viewer.capabilities = mockCapabilities({
      role: "DEVELOPER",
      canManage: false,
    });
    const own = frame([other, environment()]).text;
    expect(own).toContain("Delete Environment");
    expect(own).not.toContain("Environment Deletion");

    const refused = frame([
      other,
      environment({ protectedStatus: "protected" }),
    ]).text;
    expect(refused).toContain("Environment Deletion");
    expect(refused).toContain("Only an admin can delete a protected");

    viewer.capabilities = mockCapabilities({
      role: "VIEWER",
      canManage: false,
      canCreate: false,
    });
    expect(frame([other, environment()]).text).toContain(CREATE_REASON);
  });

  it("finds the environment by the URL's id in either spelling", () => {
    route.environmentId = STAGING.replace("evm-", "env-");
    const { container } = frame([
      other,
      environment({ envGroupIds: ["evg-a"] }),
    ]);
    expect(envGroupRows(container)).toBe(1);
  });

  it.each([
    ["nothing is cached", undefined],
    ["the cached list does not have it", [other]],
  ])(
    "draws a new environment's cards when %s, without a request",
    (_, cached) => {
      const { container, text, requests } = frame(cached);
      expect(text).toContain(NONE);
      expect(ruleRows(container)).toBe(2);
      expect(text).not.toContain(ONLY);
      expect(text).toContain("Delete Environment");
      expect(requests).toEqual([]);
    },
  );
});
