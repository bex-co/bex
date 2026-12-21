import { describe, it, expect } from "vitest";
import {
  serviceHeaderHidden,
  serviceNavGroups,
  serviceRootLandingLabelKey,
  serviceTabLabelKey,
} from "../service-nav";
import type { SidebarNavGroup } from "@/common/components/dashboard-layout/sidebar-nav-groups";

const labels = (groups: SidebarNavGroup[]) =>
  groups.map((g) => g.items.map((i) => i.labelKey));
const tos = (groups: SidebarNavGroup[]) =>
  groups.flatMap((g) => g.items.map((i) => i.to));

describe("serviceNavGroups (w5/m48, w5/m57)", () => {
  // w4/841: Render's sidebar (`KW`, its public dashboard bundle, entry
  // `index-srwP8GAU.js`, read 2026-12-11) leads every type with Deploys and
  // Settings and puts Events under Monitor, a static site's included.
  it("static_site: Deploys-first, Events under Monitor, edge-rule pages, all under /static", () => {
    const groups = serviceNavGroups("static", "/static");
    expect(labels(groups)).toEqual([
      ["services.navDeploys", "services.navSettings"],
      ["services.navEvents", "services.navMetrics"],
      [
        "services.navEnvironment",
        "services.navRedirects",
        "services.navHeaders",
      ],
    ]);
    expect(groups.map((group) => group.labelKey)).toEqual([
      undefined,
      "common.navMonitorGroup",
      "common.navManageGroup",
    ]);
    // Every link stays within the /static tree; no Logs/Shell/Compute.
    expect(tos(groups).every((to) => to.startsWith("/static/$serviceId"))).toBe(
      true,
    );
    expect(tos(groups)[0]).toBe("/static/$serviceId/deploys");
    expect(tos(groups)).not.toContain("/static/$serviceId/logs");
  });

  it("compute type: Deploys-first under /services with the runtime tabs", () => {
    const groups = serviceNavGroups("web", "/services");
    expect(labels(groups)).toEqual([
      ["services.navDeploys", "services.navSettings"],
      ["services.navEvents", "services.navLogs", "services.navMetrics"],
      [
        "services.navCompute",
        "services.navEnvironment",
        "services.navShell",
        "services.navDisk",
        "services.navJobs",
      ],
    ]);
    expect(
      tos(groups).every((to) => to.startsWith("/services/$serviceId")),
    ).toBe(true);
  });

  // w6/m483: one Compute entry replaces bex's Scaling and Plan entries for
  // every type that runs instances. w4/843: Render's sidebar (`KW`, entry
  // `index-srwP8GAU.js`, read 2026-12-11) orders Manage as Compute,
  // Environment, Shell, Previews, Disk, One-Off Jobs; bex has no Previews.
  it.each(["web", "private", "worker"] as const)(
    "%s's Manage reads Compute, Environment, Shell, Disk, One-Off Jobs, with neither Scaling nor Plan",
    (type) => {
      const groups = serviceNavGroups(type);
      expect(groups[2].labelKey).toBe("common.navManageGroup");
      expect(groups[2].items.map((i) => [i.labelKey, i.to])).toEqual([
        ["services.navCompute", "/services/$serviceId/compute"],
        ["services.navEnvironment", "/services/$serviceId/env"],
        ["services.navShell", "/services/$serviceId/shell"],
        ["services.navDisk", "/services/$serviceId/disk"],
        ["services.navJobs", "/services/$serviceId/jobs"],
      ]);
      expect(tos(groups)).not.toContain("/services/$serviceId/plan");
      expect(tos(groups)).not.toContain("/services/$serviceId/scaling");
    },
  );

  // w1/m693, w6/m999: Render marks a Free service's Shell, Disk and One-Off
  // Jobs with its upgrade badge; nothing else carries it, and without one
  // nothing does.
  it("puts the upgrade badge on Shell, Disk and One-Off Jobs only", () => {
    const badge = "badge";
    const badged = (groups: SidebarNavGroup[]) =>
      groups.flatMap((g) =>
        g.items.filter((i) => i.badge === badge).map((i) => i.labelKey),
      );
    expect(
      badged(
        serviceNavGroups("web", "/services", {
          upgradeBadges: { shell: badge, disk: badge, jobs: badge },
        }),
      ),
    ).toEqual(["services.navShell", "services.navDisk", "services.navJobs"]);
    // w5/m928: each tab's badge stands alone, so a service whose instances
    // run Free with a paid plan saved marks Shell without Disk.
    expect(
      badged(
        serviceNavGroups("web", "/services", {
          upgradeBadges: { shell: badge },
        }),
      ),
    ).toEqual(["services.navShell"]);
    expect(
      badged(
        serviceNavGroups("web", "/services", {
          upgradeBadges: { disk: badge, jobs: badge },
        }),
      ),
    ).toEqual(["services.navDisk", "services.navJobs"]);
    expect(
      serviceNavGroups("web")
        .flatMap((g) => g.items)
        .some((i) => i.badge !== undefined),
    ).toBe(false);
  });

  // Render's signed-in cron sidebar (w3/m554,
  // docs/render-artifacts/cron-dashboard.md): Runs, Deploys, Settings; Events,
  // Logs, Metrics; Environment, Shell, One-Off Jobs.
  it("cron: Runs, Deploys, Settings / Events, Logs, Metrics / Environment, Shell, One-Off Jobs", () => {
    const groups = serviceNavGroups("cron", "/services");
    expect(labels(groups)).toEqual([
      ["services.navRuns", "services.navDeploys", "services.navSettings"],
      ["services.navEvents", "services.navLogs", "services.navMetrics"],
      ["services.navEnvironment", "services.navShell", "services.navJobs"],
    ]);
    expect(groups.map((group) => group.labelKey)).toEqual([
      undefined,
      "common.navMonitorGroup",
      "common.navManageGroup",
    ]);
    expect(tos(groups).slice(0, 3)).toEqual([
      "/services/$serviceId/runs",
      "/services/$serviceId/deploys",
      "/services/$serviceId/settings",
    ]);
    // No Builds page, no Disk (no long-running instance to mount one on) and
    // no Compute page: a cron job's plan is its Settings' Compute section.
    expect(tos(groups)).not.toContain("/services/$serviceId/builds");
    expect(tos(groups)).not.toContain("/services/$serviceId/disk");
    expect(tos(groups)).not.toContain("/services/$serviceId/compute");
  });

  it("gives only a cron job a Runs entry", () => {
    for (const type of ["web", "private", "worker", "static", null] as const) {
      expect(labels(serviceNavGroups(type)).flat()).not.toContain(
        "services.navRuns",
      );
    }
  });

  it("null (still loading): only the shared entries, so nothing type-specific flashes", () => {
    const groups = serviceNavGroups(null, "/services");
    const flat = labels(groups).flat();
    // Deploys and Shell/Compute wait for the type — a cron job puts Runs
    // above Deploys, and a static site has no Shell or Compute.
    expect(groups[0].items.map((i) => i.labelKey)).toEqual([
      "services.navSettings",
    ]);
    expect(flat).not.toContain("services.navDeploys");
    expect(flat).not.toContain("services.navShell");
    expect(flat).not.toContain("services.navCompute");
  });

  it("defaults the base to /services", () => {
    expect(serviceNavGroups("web")[0].items[0].to).toBe(
      "/services/$serviceId/deploys",
    );
  });

  // w9/m621, w38/m1054: a Billing member views no service events (a cron job's
  // runs among them), deploys, metrics or one-off jobs, as on Render.
  describe("for a role confirmed unable to view service activity", () => {
    const denied = { activityDenied: true };

    it.each(["web", "private", "worker"] as const)(
      "%s: drops Deploys, Events, Metrics and One-Off Jobs, keeps the rest",
      (type) => {
        expect(labels(serviceNavGroups(type, "/services", denied))).toEqual([
          ["services.navSettings"],
          ["services.navLogs"],
          [
            "services.navCompute",
            "services.navEnvironment",
            "services.navShell",
            "services.navDisk",
          ],
        ]);
      },
    );

    it("cron: drops Runs and One-Off Jobs too", () => {
      expect(labels(serviceNavGroups("cron", "/services", denied))).toEqual([
        ["services.navSettings"],
        ["services.navLogs"],
        ["services.navEnvironment", "services.navShell"],
      ]);
    });

    it("static_site: drops Deploys, Events and the Monitor group Metrics leaves empty", () => {
      const groups = serviceNavGroups("static", "/static", denied);
      expect(labels(groups)).toEqual([
        ["services.navSettings"],
        [
          "services.navEnvironment",
          "services.navRedirects",
          "services.navHeaders",
        ],
      ]);
      expect(groups.map((group) => group.labelKey)).toEqual([
        undefined,
        "common.navManageGroup",
      ]);
    });

    it("leaves the tab headings alone: a denied page still names itself", () => {
      expect(serviceTabLabelKey("/services/srv-1/deploys", "srv-1")).toBe(
        "services.navDeploys",
      );
    });
  });

  // w9/145: neither a Viewer nor a Billing member views service logs, as on
  // Render ("View service logs" ❌ for both).
  describe("for a role confirmed unable to view logs", () => {
    it("a Viewer's compute type: drops Logs alone", () => {
      expect(
        labels(serviceNavGroups("web", "/services", { logsDenied: true })),
      ).toEqual([
        ["services.navDeploys", "services.navSettings"],
        ["services.navEvents", "services.navMetrics"],
        [
          "services.navCompute",
          "services.navEnvironment",
          "services.navShell",
          "services.navDisk",
          "services.navJobs",
        ],
      ]);
    });

    it("a Billing member's: drops the Monitor group it leaves empty and omits One-Off Jobs", () => {
      const groups = serviceNavGroups("cron", "/services", {
        activityDenied: true,
        logsDenied: true,
      });
      expect(labels(groups)).toEqual([
        ["services.navSettings"],
        ["services.navEnvironment", "services.navShell"],
      ]);
      expect(groups.map((group) => group.labelKey)).toEqual([
        undefined,
        "common.navManageGroup",
      ]);
    });

    it("static_site: unchanged, it has no Logs to drop", () => {
      expect(
        serviceNavGroups("static", "/static", { logsDenied: true }),
      ).toEqual(serviceNavGroups("static", "/static"));
    });

    it("leaves the Logs heading alone: a deep link still names its tab", () => {
      expect(serviceTabLabelKey("/services/srv-1/logs", "srv-1")).toBe(
        "services.navLogs",
      );
    });
  });
});

describe("serviceTabLabelKey (the detail layout's tab heading)", () => {
  it("names the tab a path is exactly on with its sidebar label", () => {
    expect(serviceTabLabelKey("/services/srv-1/logs", "srv-1")).toBe(
      "services.navLogs",
    );
    expect(serviceTabLabelKey("/services/srv-1/env/", "srv-1")).toBe(
      "services.navEnvironment",
    );
    // A cron job's Runs and a static site's Headers are tabs too.
    expect(serviceTabLabelKey("/services/srv-1/runs", "srv-1")).toBe(
      "services.navRuns",
    );
    expect(serviceTabLabelKey("/services/srv-1/compute", "srv-1")).toBe(
      "services.navCompute",
    );
    expect(
      serviceTabLabelKey("/static/site-1/headers", "site-1", "/static"),
    ).toBe("services.navHeaders");
  });

  // w1/m691: the Shell's URL names its instance, so a switch of URL must not
  // take the tab's heading away.
  it("names the Shell tab on one of its instances", () => {
    for (const path of ["/shell", "/shell/lqtnn", "/shell/srv-1-lqtnn/"]) {
      expect(serviceTabLabelKey(`/services/srv-1${path}`, "srv-1")).toBe(
        "services.navShell",
      );
    }
    expect(serviceTabLabelKey("/services/srv-2/shell/lqtnn", "srv-1")).toBe(
      null,
    );
    expect(serviceTabLabelKey("/services/srv-1/shell/a/b", "srv-1")).toBe(null);
  });

  it("names nothing below a tab, off the tree, or for another service", () => {
    expect(serviceTabLabelKey("/services/srv-1/deploys/dep-1", "srv-1")).toBe(
      null,
    );
    expect(serviceTabLabelKey("/services/srv-1/logs/x", "srv-1")).toBe(null);
    expect(serviceTabLabelKey("/services/srv-1", "srv-1")).toBe(null);
    expect(serviceTabLabelKey("/services/srv-2/logs", "srv-1")).toBe(null);
  });
});

// w4/m727: a bare service URL's pending frame previews the tab the URL lands
// on (service-root-redirect.ts), and names it.
describe("serviceRootLandingLabelKey (the bare URL's frame heading)", () => {
  it("names the landing tab: Deploys, a static site's included, and a cron job's Runs", () => {
    expect(
      serviceRootLandingLabelKey("/services/srv-1", "srv-1", "/services", null),
    ).toBe("services.navDeploys");
    expect(
      serviceRootLandingLabelKey(
        "/services/srv-1/",
        "srv-1",
        "/services",
        "web_service",
      ),
    ).toBe("services.navDeploys");
    expect(
      serviceRootLandingLabelKey(
        "/services/crn-1",
        "crn-1",
        "/services",
        "cron_job",
      ),
    ).toBe("services.navRuns");
    // w4/841: a static site's bare URL lands on Deploys, as Render's does,
    // with its type known or not.
    for (const type of ["static_site", null]) {
      expect(
        serviceRootLandingLabelKey("/static/site-1", "site-1", "/static", type),
      ).toBe("services.navDeploys");
    }
  });

  it("names nothing on a tab, below one, or for another service", () => {
    for (const path of [
      "/services/srv-1/settings",
      "/services/srv-1/deploys/dep-1",
      "/services/srv-2",
      "/static/srv-1",
    ]) {
      expect(
        serviceRootLandingLabelKey(path, "srv-1", "/services", "cron_job"),
      ).toBe(null);
    }
  });
});

// w3/106: Render's service and cron layouts pass `hideResourceHeader` on
// Logs, Metrics and Shell and on a deploy's (or a build's) detail.
describe("serviceHeaderHidden (Render's hideResourceHeader)", () => {
  it.each([
    "/services/srv-1/logs",
    "/services/srv-1/logs/",
    "/services/srv-1/metrics",
    "/services/srv-1/shell",
    // Render's `/:type/:serverId/shell/*` (w1/m691).
    "/services/srv-1/shell/lqtnn",
    "/services/srv-1/deploys/dep-1",
    // The deploy's Confirm Rollback page is the deploy page (w1/m646).
    "/services/srv-1/deploys/dep-1/rollback",
  ])("hides the header on %s", (path) => {
    expect(serviceHeaderHidden(path, "srv-1")).toBe(true);
  });

  it("hides it on a static site's Metrics and deploy, under /static", () => {
    expect(
      serviceHeaderHidden("/static/site-1/metrics", "site-1", "/static"),
    ).toBe(true);
    expect(
      serviceHeaderHidden("/static/site-1/deploys/dep-1", "site-1", "/static"),
    ).toBe(true);
  });

  it.each([
    "/services/srv-1",
    "/services/srv-1/",
    "/services/srv-1/deploys",
    "/services/srv-1/events",
    "/services/srv-1/runs",
    "/services/srv-1/env",
    "/services/srv-1/settings",
    "/services/srv-1/compute",
    "/services/srv-1/disk",
    "/services/srv-1/logsx",
    "/services/srv-1/shell/lqtnn/extra",
    "/services/srv-1/deploys/dep-1/extra",
    "/services/srv-2/logs",
    "/static/srv-1/logs",
  ])("keeps the header on %s", (path) => {
    expect(serviceHeaderHidden(path, "srv-1")).toBe(false);
  });
});
