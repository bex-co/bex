import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { render, screen, waitFor } from "@testing-library/react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { ProjectDocument } from "@/graphql/definitions";
import { useProject } from "../use-project";

function Probe({ id }: { id: string }) {
  const { project, loading } = useProject(id);
  return (
    <div data-testid="probe">
      {loading ? "loading" : (project?.name ?? `missing:${id}`)}
    </div>
  );
}

function makeClient(
  handler: (vars: { id: string }) => Observable<ApolloLink.Result>,
  { ssrMode = false }: { ssrMode?: boolean } = {},
) {
  const calls = vi.fn();
  const link = new ApolloLink((operation) => {
    calls(operation.operationName, operation.variables);
    return handler(operation.variables as { id: string });
  });
  const client = new ApolloClient({
    ssrMode,
    link,
    cache: new InMemoryCache(apolloCacheConfig),
    defaultOptions: apolloDefaultOptions,
  });
  return { client, calls };
}

describe("useProject (w3/172)", () => {
  it("reads a loader-primed live project from cache with no second request on SSR and CSR", async () => {
    const { client: ssrClient, calls: ssrCalls } = makeClient(
      ({ id }) =>
        new Observable((observer) => {
          observer.next({
            data: {
              project: {
                __typename: "Project",
                id,
                name: "storefront",
                ownerId: "tea-1",
                environmentIds: ["evm-1"],
                serviceIds: ["srv-1"],
                databaseIds: [],
                keyValueIds: [],
              },
            },
          });
          observer.complete();
        }),
      { ssrMode: true },
    );

    await ssrClient.query({
      query: ProjectDocument,
      variables: { id: "prj-live" },
      fetchPolicy: "network-only",
      errorPolicy: "all",
    });
    expect(ssrCalls).toHaveBeenCalledTimes(1);

    const html = renderToStaticMarkup(
      <ApolloProvider client={ssrClient}>
        <Probe id="prj-live" />
      </ApolloProvider>,
    );
    expect(html).toContain("storefront");
    expect(ssrCalls).toHaveBeenCalledTimes(1);

    const { client: csrClient, calls: csrCalls } = makeClient(
      () => new Observable(() => undefined),
    );
    csrClient.cache.restore(ssrClient.cache.extract());

    render(
      <ApolloProvider client={csrClient}>
        <Probe id="prj-live" />
      </ApolloProvider>,
    );
    expect(screen.getByTestId("probe")).toHaveTextContent("storefront");
    expect(csrCalls).not.toHaveBeenCalled();
  });

  it.each([
    ["NOT_FOUND", "project not found"],
    ["FORBIDDEN", "forbidden"],
  ])(
    "settles synchronously on null from the loader's cache for %s on SSR and hydrated CSR",
    async (code, message) => {
      const { client: ssrClient, calls: ssrCalls } = makeClient(
        () =>
          new Observable((observer) => {
            observer.next({
              data: { project: null },
              errors: [{ message, extensions: { code } }],
            });
            observer.complete();
          }),
        { ssrMode: true },
      );

      await ssrClient.query({
        query: ProjectDocument,
        variables: { id: "prj-dead" },
        fetchPolicy: "network-only",
        errorPolicy: "all",
      });
      expect(ssrCalls).toHaveBeenCalledTimes(1);

      const html = renderToStaticMarkup(
        <ApolloProvider client={ssrClient}>
          <Probe id="prj-dead" />
        </ApolloProvider>,
      );
      expect(html).toContain("missing:prj-dead");
      expect(html).not.toContain("loading");
      expect(ssrCalls).toHaveBeenCalledTimes(1);

      const { client: csrClient, calls: csrCalls } = makeClient(
        () => new Observable(() => undefined),
      );
      csrClient.cache.restore(ssrClient.cache.extract());

      render(
        <ApolloProvider client={csrClient}>
          <Probe id="prj-dead" />
        </ApolloProvider>,
      );
      expect(screen.getByTestId("probe")).toHaveTextContent("missing:prj-dead");
      expect(csrCalls).not.toHaveBeenCalled();
    },
  );

  it("reports loading while an uncached project read is in flight, then resolves to the project", async () => {
    let finish!: () => void;
    const { client } = makeClient(
      ({ id }) =>
        new Observable((observer) => {
          finish = () => {
            observer.next({
              data: {
                project: {
                  __typename: "Project",
                  id,
                  name: "storefront",
                  ownerId: "tea-1",
                  environmentIds: [],
                  serviceIds: [],
                  databaseIds: [],
                  keyValueIds: [],
                },
              },
            });
            observer.complete();
          };
        }),
    );

    render(
      <ApolloProvider client={client}>
        <Probe id="prj-1" />
      </ApolloProvider>,
    );
    expect(screen.getByTestId("probe")).toHaveTextContent("loading");

    finish();
    await waitFor(() =>
      expect(screen.getByTestId("probe")).toHaveTextContent("storefront"),
    );
  });
});
