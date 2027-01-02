import { describe, expect, it, vi } from "vitest";
import {
  DatabaseInstanceTypesDocument,
  DefaultDataCenterDocument,
  FirstServiceCreationCompletedDocument,
  GitConnectionsDocument,
  ProjectsDocument,
  SandboxGroupsDocument,
  ServicesDocument,
} from "@/graphql/definitions";
import type { RouterContext } from "@/common/types/router-context";
import { prefetchCreatePage } from "../create-page-prefetch";

function contextWith(workspaceId: string | null) {
  const query = vi.fn().mockResolvedValue({});
  const context = {
    client: { query },
    workspaceId,
  } as unknown as RouterContext;
  return { context, query };
}

describe("prefetchCreatePage", () => {
  // A New-menu hover preloads the route, so the page opens on a warm cache:
  // the plan catalog, the Project row's projects, whether this first resource
  // leaves that row out (w1/m686) and the source picker's Git connection.
  it("warms the catalog, the workspace's projects and its Git connection", async () => {
    const { context, query } = contextWith("tea-1");
    await prefetchCreatePage(
      { context, cause: "preload" },
      {
        catalog: DatabaseInstanceTypesDocument,
        git: true,
        firstResource: true,
      },
    );
    expect(query.mock.calls.map(([options]) => options)).toEqual([
      expect.objectContaining({
        query: DatabaseInstanceTypesDocument,
        fetchPolicy: "network-only",
      }),
      expect.objectContaining({
        query: ProjectsDocument,
        variables: { ownerId: "tea-1" },
      }),
      expect.objectContaining({
        query: FirstServiceCreationCompletedDocument,
        variables: { ownerId: "tea-1" },
        fetchPolicy: "network-only",
      }),
      expect.objectContaining({
        query: GitConnectionsDocument,
        variables: { ownerId: "tea-1" },
      }),
    ]);
  });

  // A Blueprint has no Project row, and an environment's create URL keeps its
  // own choice: neither form needs the answer.
  it("leaves the first resource's record to the forms it can change", async () => {
    const { context, query } = contextWith("tea-1");
    await prefetchCreatePage({ context, cause: "enter" }, { git: true });
    expect(query.mock.calls.map(([options]) => options.query)).toEqual([
      ProjectsDocument,
      GitConnectionsDocument,
    ]);
  });

  // w10/m1021: a create page's Data center row reads the catalog's default
  // data center, the same for every workspace and never changing, so the
  // loader warms it from the cache once held, even on entry.
  it("warms the default data center from the cache for a form that states it", async () => {
    const { context, query } = contextWith("tea-1");
    await prefetchCreatePage(
      { context, cause: "enter" },
      { catalog: DatabaseInstanceTypesDocument, dataCenter: true },
    );
    expect(query.mock.calls.map(([options]) => options)).toContainEqual(
      expect.objectContaining({
        query: DefaultDataCenterDocument,
        fetchPolicy: "cache-first",
      }),
    );
    const { context: other, query: otherQuery } = contextWith("tea-1");
    await prefetchCreatePage({ context: other, cause: "enter" }, {});
    expect(
      otherQuery.mock.calls.map(([options]) => options.query),
    ).not.toContain(DefaultDataCenterDocument);
  });

  // w1/247: New Build Source's frame draws its Link Services rows from the
  // cached services list, which the form lists too.
  it("warms the workspace's services for a form that lists them", async () => {
    const { context, query } = contextWith("tea-1");
    await prefetchCreatePage(
      { context, cause: "enter" },
      { git: true, services: true },
    );
    expect(query.mock.calls.map(([options]) => options)).toEqual([
      expect.objectContaining({ query: ProjectsDocument }),
      expect.objectContaining({
        query: ServicesDocument,
        variables: { ownerId: "tea-1" },
      }),
      expect.objectContaining({ query: GitConnectionsDocument }),
    ]);
  });

  // w3-routine/387: New Sandbox Group opens with a name no group has.
  it("warms the workspace's sandbox groups for the form that names one", async () => {
    const { context, query } = contextWith("tea-1");
    await prefetchCreatePage(
      { context, cause: "enter" },
      { sandboxGroups: true },
    );
    expect(query.mock.calls.map(([options]) => options)).toEqual([
      expect.objectContaining({ query: ProjectsDocument }),
      expect.objectContaining({
        query: SandboxGroupsDocument,
        variables: { ownerId: "tea-1" },
        fetchPolicy: "network-only",
      }),
    ]);
  });

  it("reads the cache on a re-run and skips workspace reads with no workspace", async () => {
    const { context, query } = contextWith(null);
    await prefetchCreatePage(
      { context, cause: "stay" },
      { catalog: DatabaseInstanceTypesDocument, git: true },
    );
    expect(query).toHaveBeenCalledTimes(1);
    expect(query).toHaveBeenCalledWith(
      expect.objectContaining({ fetchPolicy: "cache-first" }),
    );
  });

  // w1/182: the Postgres and Key Value frames reserve rows from the catalog,
  // so it goes alone and lands before an environment URL's environments; every
  // other read, and any other page's catalog, keeps the batch.
  it.each([
    [true, { unbatched: true }],
    [false, undefined],
  ])(
    "sends a framed page's catalog in a request of its own (framed: %s)",
    async (framed, catalogContext) => {
      const { context, query } = contextWith("tea-1");
      await prefetchCreatePage(
        { context, cause: "enter" },
        {
          catalog: DatabaseInstanceTypesDocument,
          framed,
          firstResource: true,
        },
      );
      expect(query.mock.calls.map(([options]) => options.context)).toEqual([
        catalogContext,
        undefined,
        undefined,
      ]);
    },
  );

  // w1/189: the service and Blueprint frames draw the repository list or the
  // Connect GitHub prompt from the cached connections, so they go alone too.
  it("sends the Git connection in a request of its own", async () => {
    const { context, query } = contextWith("tea-1");
    await prefetchCreatePage(
      { context, cause: "enter" },
      { catalog: DatabaseInstanceTypesDocument, git: true },
    );
    expect(
      query.mock.calls.map(([options]) => [options.query, options.context]),
    ).toEqual([
      [DatabaseInstanceTypesDocument, undefined],
      [ProjectsDocument, undefined],
      [GitConnectionsDocument, { unbatched: true }],
    ]);
  });

  it("never blocks the page on a failed read", async () => {
    const { context, query } = contextWith("tea-1");
    query.mockRejectedValue(new Error("offline"));
    await expect(
      prefetchCreatePage({ context, cause: "enter" }, { git: true }),
    ).resolves.toBeUndefined();
  });
});
