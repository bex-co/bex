import type { ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { describe, expect, it, vi } from "vitest";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { useCachedLinkableServices } from "@/features/build-sources/hooks/use-cached-linkable-services";
import { ServicesDocument, type ServicesQuery } from "@/graphql/definitions";

// w1/247: New Build Source's loading frame reads the services list the route's
// loader is fetching, from the cache only, and draws the Link Services rows
// the form will: the linkable ones, under the names the form shows.
vi.unmock("@/features/build-sources/hooks/use-cached-linkable-services");

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));

/** A row with every field the list selects, as bex-api answers it. */
type ServiceRow = NonNullable<NonNullable<ServicesQuery["services"]>[number]>;

function service(
  id: string,
  type: string,
  extra: Partial<ServiceRow> = {},
): ServiceRow {
  return {
    __typename: "Service",
    id,
    name: id,
    immutableName: id,
    slug: id,
    displayName: null,
    type,
    suspended: "not_suspended",
    suspenders: [],
    billingSuspension: null,
    dashboardUrl: null,
    url: null,
    createdAt: null,
    updatedAt: null,
    lastDeployedAt: null,
    runtime: null,
    dataCenter: {
      __typename: "DataCenter",
      id: "fsn1",
      name: "Falkenstein, Germany",
    },
    phase: "Running",
    replicas: 1,
    runningInstances: null,
    revision: null,
    plan: "starter",
    runningPlan: null,
    undeployedChangesApplying: false,
    repo: null,
    branch: null,
    imagePath: null,
    registryCredentialId: null,
    blueprintId: null,
    projectId: null,
    autoDeploy: null,
    buildSourceId: null,
    ...extra,
  };
}

const SERVICES = [
  service("api-web", "web_service", { displayName: "API" }),
  service("jobs", "background_worker"),
  service("docs", "static_site"),
];

/** A client whose reads answer only when the test releases them. */
function heldClient() {
  const asked: string[] = [];
  const held: Array<() => void> = [];
  const link = new ApolloLink(
    ({ operationName = "" }) =>
      new Observable((observer) => {
        asked.push(operationName);
        held.push(() => {
          observer.next({ data: { services: SERVICES } });
          observer.complete();
        });
      }),
  );
  const client = new ApolloClient({
    link,
    cache: new InMemoryCache(apolloCacheConfig),
    defaultOptions: apolloDefaultOptions,
  });
  const release = () => held.splice(0).forEach((answer) => answer());
  return { client, asked, release };
}

describe("useCachedLinkableServices", () => {
  it("asks for nothing, then lists the loader's linkable services by the names the form shows", async () => {
    const { client, asked, release } = heldClient();
    const { result } = renderHook(() => useCachedLinkableServices(), {
      wrapper: ({ children }: { children: ReactNode }) => (
        <ApolloProvider client={client}>{children}</ApolloProvider>
      ),
    });
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 5));
    });
    expect(result.current).toBeUndefined();
    expect(asked).toEqual([]);
    // The loader's read (prefetchCreatePage), held.
    const read = client.query({
      query: ServicesDocument,
      variables: { ownerId: "tea-1" },
    });
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 5));
    });
    expect(result.current).toBeUndefined();
    act(release);
    await read;
    await waitFor(() =>
      expect(
        result.current?.map(({ id, name, type, dataCenter }) => ({
          id,
          name,
          type,
          dataCenter,
        })),
      ).toEqual([
        {
          id: "api-web",
          name: "API",
          type: "web_service",
          dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
        },
        {
          id: "jobs",
          name: "jobs",
          type: "background_worker",
          dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
        },
      ]),
    );
    expect(asked).toEqual(["Services"]);
  });
});
