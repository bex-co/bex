import { describe, expect, it } from "vitest";
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type AnyRoute,
} from "@tanstack/react-router";
import { Route as DatabasesNew } from "../databases.new";
import { Route as EnvGroupAlias } from "../env-group.$";
import { Route as EnvGroupsNew } from "../env-groups_.new";
import { Route as ProjectNew } from "../project.new";
import { Route as SandboxGroupAlias } from "../sandbox-group.$";
import { Route as SandboxGroupsNew } from "../sandbox-groups_.new";
import { Route as WebhookNew } from "../webhook.new";
import { Route as OrganizationAlias } from "../organization.$";
import { Route as SlugNew } from "../$serviceTypeSlug.new";
import { Route as EnvironmentSlugNew } from "../project.$projectId_.environment.$environmentId.$serviceTypeSlug.new";
import { Route as ServiceCreate } from "../_serviceCreate";
import { Route as TeamAlias } from "../t.$";
import { Route as UserAlias } from "../u.$";
import { Route as SpendLimit } from "../settings_.spend-limit";
import { Route as Jules } from "../jules";
import { Route as ResourceAlias } from "../resource.$";
import { Route as BuildSourceBuilds } from "../build-sources_.$buildSourceId.builds.index";
import { Route as SelectRepo } from "../select-repo";
import { Route as EnvironmentSelectRepo } from "../project.$projectId_.environment.$environmentId.select-repo";
import { Route as ProjectSlugNew } from "../project.$projectId_.$serviceTypeSlug.new";
import { Route as ProjectNewDatabase } from "../project.$projectId_.new.database";
import { Route as ProjectNewRedis } from "../project.$projectId_.new.redis";
import { Route as ProjectSandboxGroupNew } from "../project.$projectId_.sandbox-group.new";
import { Route as ProjectBuildSourcesNew } from "../project.$projectId_.build-sources.new";

// w3/m705: Render's resource and create URLs open bex's pages. The real alias
// routes' beforeLoad runs in a router of their own; every landing is one
// catch-all stub, so the test reads where each URL ends up, query and hash
// included. The literal routes that answer before a splat (`/new/database`,
// `/web/new`, …) are stubs too.

const ALIASES: Array<[string, AnyRoute]> = [
  ["/databases/new", DatabasesNew as unknown as AnyRoute],
  ["/env-group/$", EnvGroupAlias as unknown as AnyRoute],
  ["/env-groups/new", EnvGroupsNew as unknown as AnyRoute],
  ["/project/new", ProjectNew as unknown as AnyRoute],
  ["/sandbox-group/$", SandboxGroupAlias as unknown as AnyRoute],
  ["/sandbox-groups/new", SandboxGroupsNew as unknown as AnyRoute],
  ["/webhook/new", WebhookNew as unknown as AnyRoute],
  ["/organization/$", OrganizationAlias as unknown as AnyRoute],
  ["/$serviceTypeSlug/new", SlugNew as unknown as AnyRoute],
  ["/t/$", TeamAlias as unknown as AnyRoute],
  ["/u/$", UserAlias as unknown as AnyRoute],
  ["/settings/spend-limit", SpendLimit as unknown as AnyRoute],
  ["/jules", Jules as unknown as AnyRoute],
  ["/resource/$", ResourceAlias as unknown as AnyRoute],
  [
    "/build-sources/$buildSourceId/builds/",
    BuildSourceBuilds as unknown as AnyRoute,
  ],
  ["/select-repo", SelectRepo as unknown as AnyRoute],
  [
    "/project/$projectId/environment/$environmentId/select-repo",
    EnvironmentSelectRepo as unknown as AnyRoute,
  ],
  [
    "/project/$projectId/$serviceTypeSlug/new",
    ProjectSlugNew as unknown as AnyRoute,
  ],
  [
    "/project/$projectId/new/database",
    ProjectNewDatabase as unknown as AnyRoute,
  ],
  ["/project/$projectId/new/redis", ProjectNewRedis as unknown as AnyRoute],
  [
    "/project/$projectId/sandbox-group/new",
    ProjectSandboxGroupNew as unknown as AnyRoute,
  ],
  [
    "/project/$projectId/build-sources/new",
    ProjectBuildSourcesNew as unknown as AnyRoute,
  ],
];

const LITERALS = [
  "/new/",
  "/new/database",
  "/new/redis",
  "/new/env-group",
  "/new/project",
  "/new/team",
  "/new/workspace",
  "/web/new",
  "/pserv/new",
  "/worker/new",
  "/cron/new",
  "/static/new",
  "/blueprint/new",
  "/sandbox-group/new",
  "/build-sources/new",
  "/webhooks/new",
  "/env-groups",
  "/env-groups/$groupId",
  "/organization/$orgId/new/workspace",
  "/project/$projectId/environment/$environmentId/new",
  "/project/$projectId/environment/$environmentId/$serviceTypeSlug/new",
];

async function land(href: string) {
  const root = createRootRoute();
  // The file Routes' options are typed for the generated tree, not this one.
  const aliases = ALIASES.map(
    ([path, route]) =>
      createRoute({
        getParentRoute: () => root,
        path,
        validateSearch: route.options.validateSearch as never,
        beforeLoad: route.options.beforeLoad as never,
      }) as unknown as AnyRoute,
  );
  const stubs = [...LITERALS, "/$"].map(
    (path) =>
      createRoute({
        getParentRoute: () => root,
        path,
        component: () => null,
      }) as unknown as AnyRoute,
  );
  const router = createRouter({
    routeTree: root.addChildren([...aliases, ...stubs]),
    history: createMemoryHistory({ initialEntries: [href] }),
    context: { client: {} as never, session: {} as never },
  });
  await router.load();
  return router;
}

async function landing(href: string): Promise<string> {
  const router = await land(href);
  const { pathname, searchStr, hash } = router.state.location;
  return `${pathname}${searchStr}${hash ? `#${hash}` : ""}`;
}

const SBG = "sbg-dddddddddddddddddddd";
const SBX = "sbx-dddddddddddddddddddd";
const SNP = "snp-dddddddddddddddddddd";
const SBB = "sbb-dddddddddddddddddddd";

describe("Render's resource and create URLs (w3/m705)", () => {
  it.each([
    // Environment groups.
    ["/env-group/evg-x?a=1#b", "/env-groups/evg-x?a=1#b"],
    ["/env-group/evg-x/anything", "/env-groups/evg-x"],
    // `/env-group/new` and `/env-groups/new` reach Render's create slug
    // loader, which opens New Environment Group bare (w1/244).
    ["/env-group/new", "/new/env-group"],
    ["/env-group/new?from=cli#h", "/new/env-group"],
    ["/env-groups/new?from=cli#h", "/new/env-group"],
    // Sandbox groups.
    [`/sandbox-group/${SBG}?a=1#b`, `/sandbox-groups/${SBG}?a=1#b`],
    [`/sandbox-group/${SBG}/sandboxes`, `/sandbox-groups/${SBG}`],
    [
      `/sandbox-group/${SBG}/sandboxes/${SBX}/configurations#b`,
      `/sandbox-groups/${SBG}?sandbox=${SBX}&tab=details#b`,
    ],
    [
      `/sandbox-group/${SBG}/snapshots/${SNP}`,
      `/sandbox-groups/${SBG}/snapshots?snapshot=${SNP}`,
    ],
    [
      `/sandbox-group/${SBG}/builds/agent%20runtime?version=v2`,
      `/sandbox-groups/${SBG}/images?image=agent+runtime&version=v2`,
    ],
    // w22/066: a version's link, from the Versions tab or Render's `urls`.
    [
      `/sandbox-group/${SBG}/builds/agent-runtime?version=${SBB}`,
      `/sandbox-groups/${SBG}/images?image=agent-runtime&version=${SBB}`,
    ],
    [
      `/sandbox-group/${SBG}/builds/agent-runtime/details`,
      `/sandbox-groups/${SBG}/images?image=agent-runtime&tab=details`,
    ],
    [`/sandbox-group/${SBG}/settings`, `/sandbox-groups/${SBG}/settings`],
    ["/sandbox-group/new", "/sandbox-group/new"],
    ["/sandbox-group/new/extra?a=1", "/sandbox-group/new?a=1"],
    ["/sandbox-groups/new", "/sandbox-group/new"],
    [
      "/sandbox-groups/new?projectId=prj-1#x",
      "/sandbox-group/new?projectId=prj-1#x",
    ],
    // Databases, webhooks, and projects `/<segment>/new` create aliases (w3-routine/215).
    ["/databases/new", "/new/database"],
    ["/databases/new?projectId=prj-1#x", "/new/database?projectId=prj-1#x"],
    ["/webhook/new", "/webhooks/new"],
    ["/webhook/new?x=1#h", "/webhooks/new?x=1#h"],
    ["/project/new", "/?new=project"],
    ["/project/new?x=1#h", "/?new=project&x=1#h"],
    ["/project/new#h", "/?new=project#h"],
    // Organizations (Billing is the component's; see organization-alias).
    ["/organization/org-x?a=1#b", "/org/org-x/workspaces?a=1#b"],
    ["/organization/org-x/members", "/org/org-x/members"],
    ["/organization/org-x/settings", "/org/org-x/settings"],
    [
      "/organization/org-x/new/workspace",
      "/organization/org-x/new/workspace",
    ],
    [
      "/organization/org-x/new/workspace/extra?a=1",
      "/organization/org-x/new/workspace?a=1",
    ],
    // Create: Render's `/new` chooser and its slug table on `/<slug>/new`,
    // whose loader opens every page bare (w3/m705, w3/154, w1/244). Render
    // routes no `/new/<slug>`, so it falls to the home page with the URL
    // kept, and draws its New Workspace page at `/new/team`.
    ["/new", "/new"],
    ["/new/WEB?x=1#h", "/new/WEB?x=1#h"],
    ["/new/postgresql", "/new/postgresql"],
    ["/new/nope", "/new/nope"],
    ["/new/team?x=1#h", "/new/team?x=1#h"],
    ["/new/database", "/new/database"],
    ["/postgres/new?x=1#h", "/new/database"],
    ["/background-worker/new?x=1", "/worker/new"],
    ["/kv/new", "/new/redis"],
    ["/blueprints-nope/new?x=1#h", "/new"],
    ["/web/new", "/web/new"],
    // Render's older team scheme opens what /w/ opens.
    ["/t/tea-x/settings?a=1#b", "/w/tea-x/settings?a=1#b"],
    ["/t/tea-x/settings/members", "/w/tea-x/settings/members"],
    // Render's account settings aliases; `#build-pipeline` lives in Workspace
    // Settings on bex (w3/147).
    ["/u/usr-x/settings#cli-tokens", "/settings#cli-tokens"],
    ["/u/settings#account-security", "/settings#account-security"],
    ["/u/usr-x/settings#build-pipeline", "/workspace/settings#build-pipeline"],
    ["/u/settings#build-pipeline", "/workspace/settings#build-pipeline"],
    [
      "/u/usr-x/settings?from=docs#build-pipeline",
      "/workspace/settings?from=docs#build-pipeline",
    ],
    // Workspace pages bex keeps as cards.
    ["/settings/spend-limit", "/workspace/settings#build-pipeline"],
    // Render's `/jules` shortcut lands on the API Keys card (w3/146).
    ["/jules", "/settings#api-keys"],
    ["/jules?from=docs", "/settings?from=docs#api-keys"],
    // `/resource/<id>` unknown prefix / short id go home in beforeLoad
    // (known prefixes read the id in loader; see resource-alias.test.tsx).
    ["/resource/prj-dddddddddddddddddddd", "/"],
    ["/resource/srv-short", "/"],
    ["/resource/nonsense", "/"],
    // Render's build source Builds page and a build in it.
    ["/build-sources/bds-x/builds?a=1", "/build-sources/bds-x?a=1"],
    [
      "/build-sources/bds-x/builds?build=bld-y",
      "/build-sources/bds-x/builds/bld-y",
    ],
    // Render's repository picker and project-scoped create URLs (w3/148, w3/154).
    ["/select-repo", "/new"],
    [
      "/select-repo?type=blueprint&repo=https%3A%2F%2Fgithub.com%2Fa%2Fb",
      "/blueprint/new?type=blueprint&repo=https%3A%2F%2Fgithub.com%2Fa%2Fb",
    ],
    ["/select-repo?type=worker&ref=docs#h", "/worker/new?type=worker&ref=docs#h"],
    ["/select-repo?type=static", "/static/new?type=static"],
    ["/select-repo?type=cron", "/cron/new?type=cron"],
    ["/select-repo?type=pserv", "/pserv/new?type=pserv"],
    ["/select-repo?type=workflow&ref=1", "/new?type=workflow&ref=1"],
    [
      "/project/prj-1/environment/evm-2/select-repo?type=web&ref=docs#h",
      "/project/prj-1/environment/evm-2/web/new?type=web&ref=docs#h",
    ],
    [
      "/project/prj-1/environment/evm-2/select-repo?type=blueprint&repo=https%3A%2F%2Fgithub.com%2Fa%2Fb",
      "/blueprint/new?type=blueprint&repo=https%3A%2F%2Fgithub.com%2Fa%2Fb",
    ],
    [
      "/project/prj-1/environment/evm-2/select-repo",
      "/project/prj-1/environment/evm-2/new",
    ],
    [
      "/project/prj-1/environment/evm-2/select-repo?type=workflow",
      "/project/prj-1/environment/evm-2/new?type=workflow",
    ],
    // A project's `/<slug>/new` (w1/244): Render draws a type's own page
    // there, so its query and hash stay; another case of one keeps the query;
    // any other name leaves the project, bare.
    [
      "/project/prj-1/web/new?ref=docs#h",
      "/web/new?projectId=prj-1&ref=docs#h",
    ],
    [
      "/project/prj-1/WEB/new?projectId=prj-other&ref=docs#h",
      "/web/new?projectId=prj-1&ref=docs",
    ],
    ["/project/prj-1/background-worker/new?ref=1", "/worker/new"],
    ["/project/prj-1/postgres/new?ref=docs#h", "/new/database"],
    ["/project/prj-1/kv/new", "/new/redis"],
    ["/project/prj-1/blueprint/new?ref=1", "/blueprint/new"],
    ["/project/prj-1/env-group/new", "/new/env-group"],
    ["/project/prj-1/bogus/new?ref=1#h", "/new"],
    [
      "/project/prj-1/new/database?ref=docs#h",
      "/new/database?projectId=prj-1&ref=docs#h",
    ],
    ["/project/prj-1/new/redis?ref=docs", "/new/redis?projectId=prj-1&ref=docs"],
    [
      "/project/prj-1/sandbox-group/new?new=project&ref=docs#h",
      "/sandbox-group/new?projectId=prj-1&new=project&ref=docs#h",
    ],
    // Render's New menu links a project's Build Source here (w22/113).
    [
      "/project/prj-1/build-sources/new?ref=docs#h",
      "/build-sources/new?projectId=prj-1&ref=docs#h",
    ],
  ])("opens %s at %s", async (from, to) => {
    expect(await landing(from)).toBe(to);
  });

  it.each([
    "/env-group",
    "/sandbox-group",
    "/organization",
    "/resource/wfl-dddddddddddddddddddd",
  ])(
    "answers %s, which names nothing, with the not-found page",
    async (href) => {
      const router = await land(href);
      expect(router.state.matches.at(-1)?.status).toBe("notFound");
      expect(router.state.location.pathname).toBe(href);
    },
  );

  // A server redirect cannot see the hash, and the browser carries it to the
  // new URL, so the create slug redirects run in the browser, as Render's
  // loader does (w1/244); an environment still draws its own type's page on
  // the server.
  it("redirects create slugs in the browser, where the hash is", () => {
    for (const route of [SlugNew, ProjectSlugNew, EnvGroupsNew]) {
      expect(route.options.ssr).toBe(false);
    }
    type Ssr = (ctx: { params: unknown }) => boolean;
    const ok = (value: object) => ({ params: { status: "success", value } });
    const envGroup = EnvGroupAlias.options.ssr as unknown as Ssr;
    expect(envGroup(ok({ _splat: "new" }))).toBe(false);
    expect(envGroup(ok({ _splat: "evg-x/settings" }))).toBe(true);
    const environment = EnvironmentSlugNew.options.ssr as unknown as Ssr;
    expect(environment(ok({ serviceTypeSlug: "web" }))).toBe(true);
    for (const serviceTypeSlug of ["WEB", "postgres", "bogus"]) {
      expect(environment(ok({ serviceTypeSlug }))).toBe(false);
    }
  });

  // bex's router matches `/WEB/new` to `/web/new`'s page whatever the case;
  // the page moves to Render's lower-case URL with the query, in the browser.
  it("rewrites another case of a type's own slug in place, with the query", () => {
    const ssr = ServiceCreate.options.ssr as unknown as (ctx: {
      location: { pathname: string };
    }) => boolean;
    expect(ssr({ location: { pathname: "/WEB/new" } })).toBe(false);
    expect(ssr({ location: { pathname: "/web/new" } })).toBe(true);
    const beforeLoad = ServiceCreate.options.beforeLoad as unknown as (
      ctx: unknown,
    ) => void;
    const redirectHref = (href: string) => {
      try {
        beforeLoad({
          location: { href, pathname: href.split(/[?#]/)[0] },
          context: { session: { id: "session" } },
        });
      } catch (thrown) {
        return (thrown as { options?: { href?: string } }).options?.href;
      }
      return null;
    };
    expect(redirectHref("/WEB/new?x=1#h")).toBe("/web/new?x=1");
    expect(redirectHref("/Static/new")).toBe("/static/new");
    expect(redirectHref("/web/new?x=1#h")).toBeNull();
  });

  it("replaces the alias in history instead of stacking it", async () => {
    const router = await land("/env-group/evg-x");
    expect(router.history.length).toBe(1);
  });
});
