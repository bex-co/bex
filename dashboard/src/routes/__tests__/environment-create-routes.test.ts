import { describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "@tanstack/react-router";
import { routeTree } from "@/routeTree.gen";
import { Route as ServiceRoute } from "../project.$projectId_.environment.$environmentId.$serviceTypeSlug.new";
import { Route as SlugRoute } from "../project.$projectId_.environment.$environmentId.new.$serviceTypeSlug";
import { Route as ChooserRoute } from "../project.$projectId_.environment.$environmentId.new.index";
import { Route as SandboxRoute } from "../project.$projectId_.environment.$environmentId.sandbox-group.new";

// w1/m684: Render's create URLs inside an environment.
const params = { projectId: "prj-1", environmentId: "evm-staging" };
const PREFIX = "/project/prj-1/environment/evm-staging";

/** What a route's beforeLoad redirects to, or null when it does not. */
function redirectOf(
  beforeLoad: unknown,
  ctx: { params: Record<string, string>; href?: string },
): Record<string, unknown> | null {
  const href = ctx.href ?? "/x";
  try {
    (beforeLoad as (ctx: unknown) => void)({
      params: ctx.params,
      location: { href, pathname: href.split("?")[0] },
      context: { session: { id: "session" } },
    });
  } catch (thrown) {
    return (thrown as { options: Record<string, unknown> }).options;
  }
  return null;
}

describe("environment create routes", () => {
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never },
  });
  const match = (path: string) => router.matchRoutes(path);

  it.each([
    ["/new", "new/"],
    ["/web/new", "$serviceTypeSlug/new"],
    ["/pserv/new", "$serviceTypeSlug/new"],
    ["/bogus/new", "$serviceTypeSlug/new"],
    ["/new/database", "new/database"],
    ["/new/redis", "new/redis"],
    ["/new/env-group", "new/env-group"],
    ["/new/web", "new/$serviceTypeSlug"],
    ["/sandbox-group/new", "sandbox-group/new"],
  ])("serves %s outside the project's own layout", (suffix, route) => {
    const matches = match(`${PREFIX}${suffix}`);
    expect(matches.at(-1)?.routeId).toBe(
      `/project/$projectId_/environment/$environmentId/${route}`,
    );
    // The create pages draw their own frame; the project's layout would put
    // its skeleton over theirs while it loads.
    expect(matches.map((entry) => entry.routeId)).not.toContain(
      "/project/$projectId",
    );
  });

  it("keeps the environment's own pages where they were", () => {
    expect(match(PREFIX).at(-1)?.routeId).toBe(
      "/project/$projectId/_overview/environment/$environmentId",
    );
    expect(match(`${PREFIX}/settings`).at(-1)?.routeId).toBe(
      "/project/$projectId/environment/$environmentId/settings",
    );
  });

  it("serves the workspace's New Environment Group page", () => {
    expect(match("/new/env-group").at(-1)?.routeId).toBe("/new/env-group");
  });

  it("renders a service type's own slug, and redirects the rest in the environment", () => {
    const before = ServiceRoute.options.beforeLoad;
    const slug = (serviceTypeSlug: string) =>
      redirectOf(before, {
        params: { ...params, serviceTypeSlug },
        href: `${PREFIX}/${serviceTypeSlug}/new?ref=docs`,
      });
    expect(slug("web")).toBeNull();
    expect(slug("WEB")).toMatchObject({
      href: `${PREFIX}/web/new?ref=docs`,
      replace: true,
    });
    expect(slug("postgres")).toMatchObject({
      href: `${PREFIX}/new/database?ref=docs`,
    });
    expect(slug("bogus")).toMatchObject({ href: `${PREFIX}/new?ref=docs` });
  });

  // The router decodes params but not the pathname: judged by its path, an id
  // holding an escape never matched its own URL and redirected to itself.
  it("never redirects a type's own URL to itself, whatever its ids hold", () => {
    expect(
      redirectOf(ServiceRoute.options.beforeLoad, {
        params: {
          projectId: "a b",
          environmentId: "évm",
          serviceTypeSlug: "web",
        },
        href: "/project/a%20b/environment/%C3%A9vm/web/new",
      }),
    ).toBeNull();
  });

  it("redirects new/<type> to the type's page in the environment", () => {
    const slug = (serviceTypeSlug: string) =>
      redirectOf(SlugRoute.options.beforeLoad, {
        params: { ...params, serviceTypeSlug },
        href: `${PREFIX}/new/${serviceTypeSlug}`,
      });
    expect(slug("cron")).toMatchObject({ href: `${PREFIX}/cron/new` });
    expect(slug("kv")).toMatchObject({ href: `${PREFIX}/new/redis` });
    expect(slug("bogus")).toMatchObject({ href: `${PREFIX}/new` });
  });

  it("opens the sandbox group dialog with the environment chosen", () => {
    expect(
      redirectOf(SandboxRoute.options.beforeLoad, { params }),
    ).toMatchObject({
      to: "/",
      search: { new: "sandbox-group", environmentId: "evm-staging" },
    });
  });

  type Loader = (ctx: unknown) => Promise<{
    projectName: string;
    environment: unknown;
  }>;
  const load = (environmentId: string) =>
    (ChooserRoute.options.loader as unknown as Loader)({
      context: {
        client: {
          query: vi.fn(
            async ({ variables }: { variables: Record<string, string> }) =>
              "id" in variables
                ? { data: { project: { id: "prj-1", name: "storefront" } } }
                : {
                    data: {
                      environments: [
                        {
                          id: "evm-staging",
                          projectId: "prj-1",
                          name: "Staging",
                        },
                      ],
                    },
                  },
          ),
        },
      },
      params: { projectId: "prj-1", environmentId },
      cause: "enter",
    });

  it("titles the chooser as Render does, with the project and environment", async () => {
    const loaderData = await load("evm-staging");
    const head = ChooserRoute.options.head as unknown as (ctx: {
      loaderData: unknown;
      match: object;
    }) => { meta: Array<{ title?: string }> };
    expect(head({ loaderData, match: {} }).meta[0]?.title).toMatch(
      /^Add new service \/ storefront \/ Staging ・ /,
    );
  });

  it("lands an environment the project does not have on the project", async () => {
    await expect(load("evm-gone")).rejects.toMatchObject({
      options: { to: "/project/$projectId", params: { projectId: "prj-1" } },
    });
  });
});
