import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type AnyRoute,
} from "@tanstack/react-router";
import { Route as WebAlias } from "../web.$";
import { Route as WorkerAlias } from "../worker.$";
import { Route as PservAlias } from "../pserv.$";
import { Route as CronAlias } from "../cron.$";
import { Route as ServiceSubpath } from "../services.$serviceId.$";
import { Route as ServiceBuilds } from "../services.$serviceId.builds.$";
import { Route as StaticSubpath } from "../static.$serviceId.$";
import { Route as LogsRoute } from "../services.$serviceId.logs";
import { Route as MetricsRoute } from "../services.$serviceId.metrics";
import { Route as EventsRoute } from "../services.$serviceId.events";
import { Route as DeploysRoute } from "../services.$serviceId.deploys.index";
import { Route as StaticMetricsRoute } from "../static.$serviceId.metrics";
import { Route as StaticLogsRoute } from "../static.$serviceId.logs";
import { Route as StaticEventsRoute } from "../static.$serviceId.events";
import { Route as StaticDiskRoute } from "../static.$serviceId.disk";
import { Route as StaticShellRoute } from "../static.$serviceId.shell";
import { Route as StaticScaling } from "../static.$serviceId.scaling";
import { Route as StaticIndex } from "../static.$serviceId.index";
import { Route as StaticDeploysRoute } from "../static.$serviceId.deploys.index";
import { Route as ServiceIndex } from "../services.$serviceId.index";
import { FailedDeployBuildsDocument } from "@/graphql/definitions";

// w3/m707: a link Render's dashboard builds into a service's sub-page opens
// the same bex page in the same state (the Shell's:
// service-shell-instance-routes.test.tsx). The real alias routes, sub-path
// landings and search validators run; each page is a stub naming itself, and
// the router client answers the service's type, and its failed deploys
// (w4/836, w4/839).

const SERVICE_PAGES = ["disk", "logs", "metrics", "events", "deploys"];
const VALIDATORS: Record<string, AnyRoute> = {
  logs: LogsRoute as unknown as AnyRoute,
  metrics: MetricsRoute as unknown as AnyRoute,
  events: EventsRoute as unknown as AnyRoute,
  deploys: DeploysRoute as unknown as AnyRoute,
};

async function land(
  href: string,
  type = "web_service",
  failedDeploys: Array<string | { id: string; buildId: string }> = [],
) {
  const root = createRootRoute({ component: Outlet });
  const route = (path: string, from: AnyRoute, parent: AnyRoute = root) =>
    createRoute({
      getParentRoute: () => parent,
      path,
      validateSearch: from.options.validateSearch as never,
      beforeLoad: from.options.beforeLoad as never,
    }) as unknown as AnyRoute;
  const stub = (parent: AnyRoute, path: string, from?: AnyRoute) =>
    createRoute({
      getParentRoute: () => parent,
      path,
      validateSearch: from?.options.validateSearch as never,
      component: () => <p>page:{path}</p>,
    }) as unknown as AnyRoute;
  const services = createRoute({
    getParentRoute: () => root,
    path: "/services/$serviceId",
    component: Outlet,
  }) as unknown as AnyRoute;
  const statics = createRoute({
    getParentRoute: () => root,
    path: "/static/$serviceId",
    component: Outlet,
  }) as unknown as AnyRoute;
  const router = createRouter({
    routeTree: root.addChildren([
      route("/web/$", WebAlias as unknown as AnyRoute),
      route("/worker/$", WorkerAlias as unknown as AnyRoute),
      route("/pserv/$", PservAlias as unknown as AnyRoute),
      route("/cron/$", CronAlias as unknown as AnyRoute),
      services.addChildren([
        ...SERVICE_PAGES.map((page) => stub(services, page, VALIDATORS[page])),
        stub(services, "deploys/$deployId"),
        route("/", ServiceIndex as unknown as AnyRoute, services),
        route("builds/$", ServiceBuilds as unknown as AnyRoute, services),
        route("$", ServiceSubpath as unknown as AnyRoute, services),
      ]),
      statics.addChildren([
        stub(statics, "events", StaticEventsRoute as unknown as AnyRoute),
        stub(statics, "deploys", StaticDeploysRoute as unknown as AnyRoute),
        stub(statics, "deploys/$deployId"),
        route("/", StaticIndex as unknown as AnyRoute, statics),
        stub(statics, "metrics", StaticMetricsRoute as unknown as AnyRoute),
        stub(statics, "logs", StaticLogsRoute as unknown as AnyRoute),
        stub(statics, "disk", StaticDiskRoute as unknown as AnyRoute),
        stub(statics, "shell", StaticShellRoute as unknown as AnyRoute),
        stub(statics, "shell/$instance"),
        stub(statics, "compute"),
        route("scaling", StaticScaling as unknown as AnyRoute, statics),
        route("$", StaticSubpath as unknown as AnyRoute, statics),
      ]),
    ]),
    history: createMemoryHistory({ initialEntries: [href] }),
    context: {
      client: {
        query: async ({ query }: { query: unknown }) =>
          query === FailedDeployBuildsDocument
            ? {
                data: {
                  deploys: failedDeploys.map((deploy) =>
                    typeof deploy === "string"
                      ? { id: deploy, buildId: null }
                      : deploy,
                  ),
                },
              }
            : { data: { server: { type } } },
      } as never,
      session: null,
    },
  });
  await router.load();
  render(<RouterProvider router={router} />);
  return router.state.location;
}

describe("a service's Render sub-page links (w3/m707)", () => {
  it.each(["web", "worker", "pserv", "cron"])(
    "opens /%s/<id>/disks on the Disk page, query and hash kept",
    async (segment) => {
      const location = await land(`/${segment}/srv-a/disks?from=1#size`);
      expect(location.pathname).toBe("/services/srv-a/disk");
      expect(location.search).toEqual({ from: 1 });
      expect(location.hash).toBe("size");
      expect(await screen.findByText("page:disk")).toBeVisible();
    },
  );

  it("opens a legacy Metrics period on its window", async () => {
    const location = await land("/worker/srv-a/metrics/1w");
    expect(location.pathname).toBe("/services/srv-a/metrics");
    expect(location.search).toEqual({ range: "7d" });
  });

  it("opens a deploy's page for its sub-path", async () => {
    const location = await land("/web/srv-a/deploys/dep-b/logs");
    expect(location.pathname).toBe("/services/srv-a/deploys/dep-b");
  });

  it.each(["jobs", "previews", "pulls", "sharing", "no-such-page"])(
    "sends /web/<id>/%s to the service's Deploys, as Render's * route sends it to the root",
    async (page) => {
      const location = await land(`/web/srv-a/${page}`);
      expect(location.pathname).toBe("/services/srv-a/deploys");
    },
  );

  it("opens Render's Instance failed Logs link filtered to the instance and window", async () => {
    const location = await land(
      `/web/srv-a/logs?l=${encodeURIComponent('[["INSTANCE","srv-a-lqtnn"]]')}&r=2026-11-27%4009%3A00%3A00~2026-11-27%4010%3A01%3A00`,
    );
    expect(location.pathname).toBe("/services/srv-a/logs");
    expect(location.search).toMatchObject({
      instance: "srv-a-lqtnn",
      range: "custom",
      rangeStart: "2026-11-27T09:00:00.000Z",
      rangeEnd: "2026-11-27T10:01:00.000Z",
    });
  });

  it("opens Render's Metrics t, filter keys, and Events et", async () => {
    expect((await land("/web/srv-a/metrics?t=1h")).search).toMatchObject({
      range: "1h",
    });
    expect(
      (
        await land(
          "/web/srv-a/metrics?i=my-app-lqtnn&t=1764237600000,1764241200000&u=total&a=avg&r=status_code&l=p99&s=5xx&h=api.example.com&p=/health",
        )
      ).search,
    ).toMatchObject({
      range: "custom",
      rangeStart: "2025-11-27T10:00:00.000Z",
      rangeEnd: "2025-11-27T11:00:00.000Z",
      i: "my-app-lqtnn",
      u: "total",
      a: "avg",
      r: "status_code",
      l: "p99",
      s: "5xx",
      h: "api.example.com",
      p: "/health",
    });
    expect(
      (await land("/web/srv-a/events?et=DeployEnded")).search,
    ).toMatchObject({ et: "DeployEnded" });
  });

  it("opens a static site's legacy Metrics period", async () => {
    const metrics = await land("/static/srv-s/metrics/24h", "static_site");
    expect(metrics.pathname).toBe("/static/srv-s/metrics");
    expect(metrics.search).toEqual({ range: "24h" });
  });

  // w4/841: Render's service tree draws the Deploys list at a static site's
  // bare URL, as at every type's (its `*` route).
  it.each(["/static/srv-s", "/static/srv-s/", "/services/srv-s"])(
    "lands a static site's bare URL %s on its Deploys",
    async (href) => {
      const location = await land(href, "static_site");
      expect(location.pathname).toBe("/static/srv-s/deploys");
      expect(location.search).toEqual({});
      expect(await screen.findByText("page:deploys")).toBeVisible();
    },
  );

  // Render's `*` replaces a path it does not route with the root.
  it("lands a static site's one-off jobs URL on its Deploys", async () => {
    const location = await land("/static/srv-s/jobs", "static_site");
    expect(location.pathname).toBe("/static/srv-s/deploys");
    expect(await screen.findByText("page:deploys")).toBeVisible();
  });

  // w4/836: Render's plan page sends a static site to its root.
  it("lands a static site's /plan on its root, Deploys", async () => {
    const location = await land("/static/srv-s/plan?from=1", "static_site");
    expect(location.pathname).toBe("/static/srv-s/deploys");
    expect(location.search).toEqual({});
    expect(await screen.findByText("page:deploys")).toBeVisible();
  });

  // w4/840: Render's tree draws its Shell, Disk and Compute pages for a
  // static site, with no static-site check, and Scaling replaces itself
  // with Compute, query and hash kept.
  it.each([
    ["shell", "/static/srv-s/shell", "page:shell"],
    ["shell/lqtnn", "/static/srv-s/shell/lqtnn", "page:shell/$instance"],
    ["disk", "/static/srv-s/disk", "page:disk"],
    ["compute", "/static/srv-s/compute", "page:compute"],
  ])("opens a static site's /%s on its own page", async (page, path, stub) => {
    const location = await land(`/static/srv-s/${page}`, "static_site");
    expect(location.pathname).toBe(path);
    expect(await screen.findByText(stub)).toBeVisible();
  });

  it("opens a static site's Shell maximized when its URL says so", async () => {
    const location = await land(
      "/static/srv-s/shell?mode=maximize",
      "static_site",
    );
    expect(location.search).toEqual({ mode: "maximize" });
  });

  it("opens Render's /disks on a static site's Disk, its window kept", async () => {
    const location = await land(
      "/static/srv-s/disks?range=24h#size",
      "static_site",
    );
    expect(location.pathname).toBe("/static/srv-s/disk");
    expect(location.search).toEqual({ range: "24h" });
    expect(location.hash).toBe("size");
    expect(await screen.findByText("page:disk")).toBeVisible();
  });

  it("replaces a static site's /scaling with its Compute, query and hash kept", async () => {
    const location = await land(
      "/static/srv-s/scaling?from=1#size",
      "static_site",
    );
    expect(location.pathname).toBe("/static/srv-s/compute");
    expect(location.search).toEqual({ from: 1 });
    expect(location.hash).toBe("size");
    expect(await screen.findByText("page:compute")).toBeVisible();
  });

  // w4/836: Render's `builds/:buildId` for every type, a static site's too.
  it("opens a static site's build on the failed deploy that ran it", async () => {
    const location = await land("/static/srv-s/builds/dep-b", "static_site", [
      "dep-a",
      "dep-b",
    ]);
    expect(location.pathname).toBe("/static/srv-s/deploys/dep-b");
    expect(await screen.findByText("page:deploys/$deployId")).toBeVisible();
  });

  it("opens a static site's build that did not fail recently on Deploys with ?et=DeployEnded", async () => {
    const location = await land(
      "/static/srv-s/builds/dep-b?from=1",
      "static_site",
      ["dep-a"],
    );
    expect(location.pathname).toBe("/static/srv-s/deploys");
    expect(location.search).toEqual({ et: "DeployEnded" });
    expect(await screen.findByText("page:deploys")).toBeVisible();
  });

  // w4/839: Render's `builds/:buildId` lands a web service's, private
  // service's and background worker's build as a static site's, the root
  // being their Deploys.
  it.each([
    ["web", "web_service"],
    ["pserv", "private_service"],
    ["worker", "background_worker"],
  ])(
    "opens /%s/<id>/builds/<id> on the failed deploy that ran it",
    async (segment, type) => {
      const location = await land(
        `/${segment}/srv-a/builds/dep-b?from=1#top`,
        type,
        ["dep-a", "dep-b"],
      );
      expect(location.pathname).toBe("/services/srv-a/deploys/dep-b");
      expect(location.search).toEqual({});
      expect(location.hash).toBe("");
      expect(await screen.findByText("page:deploys/$deployId")).toBeVisible();
    },
  );

  it("opens a Build Source build on the failed deploy that ran it", async () => {
    const location = await land("/web/srv-a/builds/bld-c", "web_service", [
      "dep-a",
      { id: "dep-b", buildId: "bld-c" },
    ]);
    expect(location.pathname).toBe("/services/srv-a/deploys/dep-b");
  });

  it.each([
    ["web", "web_service"],
    ["pserv", "private_service"],
    ["worker", "background_worker"],
  ])(
    "opens /%s/<id>/builds/<id> that did not fail recently on Deploys with ?et=DeployEnded",
    async (segment, type) => {
      const location = await land(
        `/${segment}/srv-a/builds/dep-b?from=1#top`,
        type,
        ["dep-a"],
      );
      expect(location.pathname).toBe("/services/srv-a/deploys");
      expect(location.search).toEqual({ et: "DeployEnded" });
      expect(location.hash).toBe("");
      expect(await screen.findByText("page:deploys")).toBeVisible();
    },
  );

  it("opens a cron job's build on its deploy, as Render's cron tree does", async () => {
    const location = await land("/cron/srv-c/builds/dep-b?x=1", "cron_job");
    expect(location.pathname).toBe("/services/srv-c/deploys/dep-b");
    expect(location.search).toEqual({ x: 1 });
  });

  // w4/828: Render's route tree serves `logs` (its ServerLogs) for a static
  // site too, where its Metrics' Open in logs lands.
  it("opens a static site's Logs on the window its link names", async () => {
    const location = await land(
      "/static/srv-s/logs?range=custom&rangeStart=2026-12-10T09%3A00%3A00.000Z&rangeEnd=2026-12-10T10%3A00%3A00.000Z",
      "static_site",
    );
    expect(location.pathname).toBe("/static/srv-s/logs");
    expect(location.search).toEqual({
      range: "custom",
      rangeStart: "2026-12-10T09:00:00.000Z",
      rangeEnd: "2026-12-10T10:00:00.000Z",
    });
    expect(await screen.findByText("page:logs")).toBeVisible();
  });
});
