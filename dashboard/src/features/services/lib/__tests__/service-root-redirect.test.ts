import { describe, expect, it } from "vitest";
import { isRedirect, type ParsedLocation } from "@tanstack/react-router";
import {
  redirectBuildsByType,
  redirectCronCompute,
  redirectCronRollback,
  redirectPlanByType,
  redirectRunsByType,
  redirectServiceRoot,
  redirectServiceRootByType,
  redirectServiceSubpath,
} from "../service-root-redirect";
import type { RouterContext } from "@/common/types/router-context";
import { FailedDeployBuildsDocument } from "@/graphql/definitions";

/** Capture the redirect `redirectServiceRoot` throws (it never returns). */
function caught(serviceId: string, type?: string | null): unknown {
  try {
    redirectServiceRoot(serviceId, type);
    throw new Error("expected a redirect");
  } catch (error) {
    return error;
  }
}

describe("redirectServiceRoot", () => {
  it("lands a compute service on Deploys", () => {
    const error = caught("srv-web", "web_service");
    expect(isRedirect(error)).toBe(true);
    expect(error).toMatchObject({
      options: {
        to: "/services/$serviceId/deploys",
        params: { serviceId: "srv-web" },
        replace: true,
      },
    });
  });

  // w4/841: Render's service tree draws the Deploys list at every type's bare
  // URL, a static site's `/static/<id>` included.
  it("lands a static_site on Deploys under /static, as Render's bare URL draws its deploys", () => {
    const error = caught("srv-static", "static_site");
    expect(isRedirect(error)).toBe(true);
    expect(error).toMatchObject({
      options: {
        to: "/static/$serviceId/deploys",
        params: { serviceId: "srv-static" },
        replace: true,
      },
    });
  });

  it("falls back to Deploys for an unknown/absent type", () => {
    expect(caught("srv-x")).toMatchObject({
      options: { to: "/services/$serviceId/deploys" },
    });
    expect(caught("srv-y", null)).toMatchObject({
      options: { to: "/services/$serviceId/deploys" },
    });
  });
});

/** A router client whose ServerDocument read answers `type` and wire `suspended`. */
function clientFor(
  type: string | null,
  suspended: string | null = "not_suspended",
): RouterContext["client"] {
  return {
    query: async () => ({
      data: type === null ? null : { server: { type, suspended } },
    }),
  } as unknown as RouterContext["client"];
}

/** The redirect a beforeLoad helper throws, or null when it lets the page render. */
async function thrown(load: Promise<unknown>): Promise<unknown> {
  try {
    await load;
    return null;
  } catch (error) {
    return error;
  }
}

describe("the bare service URL (w3/m706)", () => {
  it("lands a live service on its type's primary tab", async () => {
    expect(
      await thrown(
        redirectServiceRootByType(clientFor("web_service"), "srv-1"),
      ),
    ).toMatchObject({ options: { to: "/services/$serviceId/deploys" } });
    expect(
      await thrown(
        redirectServiceRootByType(clientFor("static_site"), "srv-1"),
      ),
    ).toMatchObject({ options: { to: "/static/$serviceId/deploys" } });
  });

  it("keeps the URL of an id the read finds nothing for, where the layout draws its state", async () => {
    // Render draws "Service not found" at /web/<dead id> itself; landing on
    // /deploys changed the URL of the link Render's API hands out.
    expect(
      await thrown(redirectServiceRootByType(clientFor(null), "srv-gone")),
    ).toBeNull();
  });
});

describe("a cron job's Runs, Deploys and Compute URLs (w3/m554)", () => {
  it("lands a cron job's root on Runs, the page Render shows at /cron/<id>", () => {
    expect(caught("srv-cron", "cron_job")).toMatchObject({
      options: {
        to: "/services/$serviceId/runs",
        params: { serviceId: "srv-cron" },
        replace: true,
      },
    });
  });

  it("renders Runs for a cron job, or when the type is unknown", async () => {
    expect(
      await thrown(redirectRunsByType(clientFor("cron_job"), "srv-1")),
    ).toBeNull();
    expect(
      await thrown(redirectRunsByType(clientFor(null), "srv-1")),
    ).toBeNull();
  });

  it("sends another type's Runs URL to its primary tab", async () => {
    expect(
      await thrown(redirectRunsByType(clientFor("web_service"), "srv-1")),
    ).toMatchObject({ options: { to: "/services/$serviceId/deploys" } });
    expect(
      await thrown(redirectRunsByType(clientFor("static_site"), "srv-1")),
    ).toMatchObject({ options: { to: "/static/$serviceId/deploys" } });
  });

  it("lands a cron job's Builds URL on Deploys, keeping its query", async () => {
    for (const type of ["cron_job", null]) {
      const error = await thrown(
        redirectBuildsByType(clientFor(type), "srv-1", undefined),
      );
      expect(isRedirect(error)).toBe(true);
      expect(error).toMatchObject({
        options: {
          to: "/services/$serviceId/deploys",
          params: { serviceId: "srv-1" },
          search: true,
          replace: true,
        },
      });
    }
  });

  it("lands a cron job's build on that deploy's detail", async () => {
    expect(
      await thrown(
        redirectBuildsByType(clientFor("cron_job"), "srv-1", "dep-2"),
      ),
    ).toMatchObject({
      options: {
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "srv-1", deployId: "dep-2" },
        search: true,
        replace: true,
      },
    });
  });

  it("sends another type's Builds URL to its primary tab", async () => {
    expect(
      await thrown(
        redirectBuildsByType(
          clientFor("background_worker"),
          "srv-1",
          undefined,
        ),
      ),
    ).toMatchObject({ options: { to: "/services/$serviceId/deploys" } });
    expect(
      await thrown(
        redirectBuildsByType(clientFor("static_site"), "srv-1", undefined),
      ),
    ).toMatchObject({ options: { to: "/static/$serviceId/deploys" } });
  });

  it("lands a static site's build as its /static URL does (w4/836)", async () => {
    expect(
      await thrown(
        redirectBuildsByType(
          withFailedDeploys("static_site", ["dep-2"]),
          "srv-1",
          "dep-2",
        ),
      ),
    ).toMatchObject({
      options: {
        to: "/static/$serviceId/deploys/$deployId",
        params: { serviceId: "srv-1", deployId: "dep-2" },
      },
    });
  });

  it("sends a cron job's Compute URL to Settings' Compute section", async () => {
    const error = await thrown(
      redirectCronCompute(clientFor("cron_job"), "srv-1"),
    );
    expect(isRedirect(error)).toBe(true);
    expect(error).toMatchObject({
      options: {
        to: "/services/$serviceId/settings",
        params: { serviceId: "srv-1" },
        hash: "compute",
        replace: true,
      },
    });
    const search = (
      error as { options: { search: (prev: unknown) => unknown } }
    ).options.search;
    expect(search({ lang: "de" })).toEqual({ lang: "de" });
  });

  it("renders the Compute page for every other type, and an unknown one", async () => {
    for (const type of [
      "web_service",
      "private_service",
      "background_worker",
      null,
    ]) {
      expect(
        await thrown(redirectCronCompute(clientFor(type), "srv-1")),
      ).toBeNull();
    }
  });
});

// Render's cron deploy page has no `/rollback` route (w1/157).
describe("a deploy's Confirm Rollback URL", () => {
  it("lands a cron job's on that deploy's page", async () => {
    const error = await thrown(
      redirectCronRollback(clientFor("cron_job"), "srv-1", "dep-2"),
    );
    expect(isRedirect(error)).toBe(true);
    expect(error).toMatchObject({
      options: {
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "srv-1", deployId: "dep-2" },
        replace: true,
      },
    });
  });

  it("renders the page for every other type, and an unknown one", async () => {
    for (const type of [
      "web_service",
      "private_service",
      "background_worker",
      null,
    ]) {
      expect(
        await thrown(redirectCronRollback(clientFor(type), "srv-1", "dep-2")),
      ).toBeNull();
    }
  });
});

describe("a Plan URL (w3/105)", () => {
  const plan = (client: RouterContext["client"], hash = "") =>
    thrown(redirectPlanByType(client, "srv-1", { hash }));

  it("renders a cron job's plan page, Render's /cron/<id>/plan", async () => {
    expect(await plan(clientFor("cron_job", "not_suspended"))).toBeNull();
    expect(await plan(clientFor("cron_job", null))).toBeNull();
  });

  it("sends a suspended cron job's to Settings with its query, as Render's redirects", async () => {
    const error = await plan(clientFor("cron_job", "suspended"));
    expect(isRedirect(error)).toBe(true);
    expect(error).toMatchObject({
      options: {
        to: "/services/$serviceId/settings",
        params: { serviceId: "srv-1" },
        replace: true,
      },
    });
    const { options } = error as {
      options: { hash?: unknown; search: (prev: unknown) => unknown };
    };
    expect(options.hash).toBeUndefined();
    expect(options.search({ lang: "de" })).toEqual({ lang: "de" });
  });

  // w4/836, w4/840: Render's plan page sends a static site to its root, and
  // its Compute URL now draws a page of its own.
  it("sends a static site's to its root, Deploys, with no query or hash", async () => {
    expect(await plan(clientFor("static_site"), "top")).toMatchObject({
      options: {
        to: "/static/$serviceId/deploys",
        params: { serviceId: "srv-1" },
        replace: true,
      },
    });
  });

  it("sends every other type's, and an unknown one's, to its Compute page", async () => {
    for (const type of [
      "web_service",
      "background_worker",
      "private_service",
      null,
    ]) {
      expect(await plan(clientFor(type), "top")).toMatchObject({
        options: {
          to: "/services/$serviceId/compute",
          params: { serviceId: "srv-1" },
          hash: "top",
          replace: true,
        },
      });
    }
  });
});

/** A location whose query is already parsed, as beforeLoad hands it over. */
function at(
  href: string,
  search: Record<string, unknown> = {},
  hash = "",
): ParsedLocation {
  return { href, search, hash } as unknown as ParsedLocation;
}

describe("a service URL's sub-path with no page of its own (w3/m707)", () => {
  it("lands Render's /disks on the Disk page, query and hash kept", async () => {
    const error = await thrown(
      redirectServiceSubpath(
        clientFor("web_service"),
        "srv-1",
        "disks",
        "/services",
        at("/services/srv-1/disks?x=1#top", { x: 1 }, "top"),
      ),
    );
    expect(isRedirect(error)).toBe(true);
    expect(error).toMatchObject({
      options: { href: "/services/srv-1/disk?x=1#top", replace: true },
    });
  });

  it("sets the period's window over the link's own range", async () => {
    expect(
      await thrown(
        redirectServiceSubpath(
          clientFor("background_worker"),
          "srv-1",
          "metrics/1w",
          "/services",
          at("/services/srv-1/metrics/1w?range=1h", { range: "1h" }),
        ),
      ),
    ).toMatchObject({ options: { href: "/services/srv-1/metrics?range=7d" } });
  });

  it("sends anything else to the type's primary tab", async () => {
    expect(
      await thrown(
        redirectServiceSubpath(
          clientFor("cron_job"),
          "srv-1",
          "jobs",
          "/services",
          at("/services/srv-1/jobs"),
        ),
      ),
    ).toMatchObject({ options: { to: "/services/$serviceId/runs" } });
  });

  it("moves a service under the other base to its own, sub-path kept", async () => {
    expect(
      await thrown(
        redirectServiceSubpath(
          clientFor("web_service"),
          "srv-1",
          "logs",
          "/static",
          at("/static/srv-1/logs?level=error", { level: "error" }),
        ),
      ),
    ).toMatchObject({ options: { href: "/services/srv-1/logs?level=error" } });
    expect(
      await thrown(
        redirectServiceSubpath(
          clientFor("static_site"),
          "srv-2",
          "disks",
          "/services",
          at("/services/srv-2/disks"),
        ),
      ),
    ).toMatchObject({ options: { href: "/static/srv-2/disks" } });
  });

  it("opens a static site's own pages, and its root, Deploys, for one it has not", async () => {
    expect(
      await thrown(
        redirectServiceSubpath(
          clientFor("static_site"),
          "srv-2",
          "metrics/24h",
          "/static",
          at("/static/srv-2/metrics/24h"),
        ),
      ),
    ).toMatchObject({ options: { href: "/static/srv-2/metrics?range=24h" } });
    // Render's `disks` is bex's Disk, which Render's tree draws for a static
    // site too (w4/840).
    expect(
      await thrown(
        redirectServiceSubpath(
          clientFor("static_site"),
          "srv-2",
          "disks",
          "/static",
          at("/static/srv-2/disks?x=1", { x: 1 }, "top"),
        ),
      ),
    ).toMatchObject({ options: { href: "/static/srv-2/disk?x=1#top" } });
    // Logs, Shell, Compute and Scaling are pages of their own (w4/828,
    // w4/840), so their URLs never reach here. Render's plan page sends a
    // static site to its root, and a build URL with more segments is
    // Render's `*`, the root.
    for (const splat of ["plan", "builds", "builds/dep-1/logs"]) {
      expect(
        await thrown(
          redirectServiceSubpath(
            clientFor("static_site"),
            "srv-2",
            splat,
            "/static",
            at(`/static/srv-2/${splat}`),
          ),
        ),
      ).toMatchObject({ options: { to: "/static/$serviceId/deploys" } });
    }
  });

  it("stays under the URL's base when the service cannot be read", async () => {
    expect(
      await thrown(
        redirectServiceSubpath(
          clientFor(null),
          "srv-gone",
          "metrics/1h",
          "/static",
          at("/static/srv-gone/metrics/1h"),
        ),
      ),
    ).toMatchObject({ options: { href: "/static/srv-gone/metrics?range=1h" } });
  });
});

/**
 * A service whose Server read answers `type` and whose ten most recent failed
 * deploys are `failed`, each a `dep-` id or a deploy built by a Build Source
 * with its `bld-` id, recording each read's variables.
 */
function withFailedDeploys(
  type: string,
  failed: Array<string | { id: string; buildId: string }>,
  reads: unknown[] = [],
): RouterContext["client"] {
  return {
    query: async ({
      query,
      variables,
    }: {
      query: unknown;
      variables: unknown;
    }) => {
      if (query !== FailedDeployBuildsDocument) {
        return { data: { server: { type } } };
      }
      reads.push(variables);
      return {
        data: {
          deploys: failed.map((deploy) =>
            typeof deploy === "string" ? { id: deploy, buildId: null } : deploy,
          ),
        },
      };
    },
  } as unknown as RouterContext["client"];
}

// Render's service tree routes `builds/:buildId` for every type, a static
// site's included (w4/836): the failed deploy that ran the build, among the
// ten most recent, else the root with `?et=DeployEnded`.
describe("a static site's build URL (w4/836)", () => {
  it("opens the failed deploy that ran the build", async () => {
    const reads: unknown[] = [];
    const error = await thrown(
      redirectServiceSubpath(
        withFailedDeploys("static_site", ["dep-9", "dep-2"], reads),
        "srv-2",
        "builds/dep-2",
        "/static",
        at("/static/srv-2/builds/dep-2?x=1#top", { x: 1 }, "top"),
      ),
    );
    expect(isRedirect(error)).toBe(true);
    expect(error).toMatchObject({
      options: {
        to: "/static/$serviceId/deploys/$deployId",
        params: { serviceId: "srv-2", deployId: "dep-2" },
        replace: true,
      },
    });
    // Render keeps neither the link's query nor its hash.
    expect(error).not.toHaveProperty("options.search");
    expect(error).not.toHaveProperty("options.hash");
    expect(reads).toEqual([
      {
        serviceId: "srv-2",
        status: ["build_failed", "pre_deploy_failed", "update_failed"],
        limit: 10,
      },
    ]);
  });

  it("opens the root, Deploys, with ?et=DeployEnded for a build that did not fail recently", async () => {
    for (const failed of [["dep-9"], []]) {
      const error = await thrown(
        redirectServiceSubpath(
          withFailedDeploys("static_site", failed),
          "srv-2",
          "builds/dep-2",
          "/static",
          at("/static/srv-2/builds/dep-2"),
        ),
      );
      expect(isRedirect(error)).toBe(true);
      expect(error).toMatchObject({
        options: {
          to: "/static/$serviceId/deploys",
          params: { serviceId: "srv-2" },
          search: { et: "DeployEnded" },
          replace: true,
        },
      });
    }
  });

  it("sends another type's build under /static to its own base", async () => {
    expect(
      await thrown(
        redirectServiceSubpath(
          clientFor("web_service"),
          "srv-1",
          "builds/dep-2",
          "/static",
          at("/static/srv-1/builds/dep-2"),
        ),
      ),
    ).toMatchObject({ options: { href: "/services/srv-1/builds/dep-2" } });
  });
});

// w4/839: Render's `builds/:buildId` lands a web service's, private
// service's and background worker's build as it lands a static site's, the
// root being their Deploys.
describe("a web service's, private service's and background worker's build URL (w4/839)", () => {
  it.each(["web_service", "private_service", "background_worker"])(
    "opens a %s's failed deploy that ran the build",
    async (type) => {
      const reads: unknown[] = [];
      const error = await thrown(
        redirectBuildsByType(
          withFailedDeploys(type, ["dep-9", "dep-2"], reads),
          "srv-1",
          "dep-2",
        ),
      );
      expect(isRedirect(error)).toBe(true);
      expect(error).toMatchObject({
        options: {
          to: "/services/$serviceId/deploys/$deployId",
          params: { serviceId: "srv-1", deployId: "dep-2" },
          replace: true,
        },
      });
      // Render keeps neither the link's query nor its hash.
      expect(error).not.toHaveProperty("options.search");
      expect(error).not.toHaveProperty("options.hash");
      expect(reads).toEqual([
        {
          serviceId: "srv-1",
          status: ["build_failed", "pre_deploy_failed", "update_failed"],
          limit: 10,
        },
      ]);
    },
  );

  it("opens the failed deploy a Build Source build ran, named by its bld- id", async () => {
    expect(
      await thrown(
        redirectBuildsByType(
          withFailedDeploys("web_service", [
            "dep-9",
            { id: "dep-3", buildId: "bld-7" },
          ]),
          "srv-1",
          "bld-7",
        ),
      ),
    ).toMatchObject({
      options: {
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "srv-1", deployId: "dep-3" },
      },
    });
  });

  // bex names a service's build by its deploy's bld- id (w6/m1167), the id
  // its build events and build lines carry.
  it("opens the failed deploy that ran a service's build, named by its bld- id", async () => {
    expect(
      await thrown(
        redirectBuildsByType(
          withFailedDeploys("web_service", [
            "dep-cvmlr5rlg21ba85q68ta",
            "dep-cvmlr5rlg21ba85q68tb",
          ]),
          "srv-1",
          "bld-cvmlr5rlg21ba85q68tb",
        ),
      ),
    ).toMatchObject({
      options: {
        to: "/services/$serviceId/deploys/$deployId",
        params: { serviceId: "srv-1", deployId: "dep-cvmlr5rlg21ba85q68tb" },
      },
    });
  });

  it("opens Deploys with ?et=DeployEnded for a build that did not fail recently", async () => {
    for (const failed of [["dep-9"], []]) {
      const error = await thrown(
        redirectBuildsByType(
          withFailedDeploys("private_service", failed),
          "srv-1",
          "dep-2",
        ),
      );
      expect(isRedirect(error)).toBe(true);
      expect(error).toMatchObject({
        options: {
          to: "/services/$serviceId/deploys",
          params: { serviceId: "srv-1" },
          search: { et: "DeployEnded" },
          replace: true,
        },
      });
      expect(error).not.toHaveProperty("options.hash");
    }
  });

  it("sends a build URL with more segments, Render's *, to the root", async () => {
    const reads: unknown[] = [];
    const error = await thrown(
      redirectBuildsByType(
        withFailedDeploys("background_worker", ["dep-2"], reads),
        "srv-1",
        "dep-2/logs",
      ),
    );
    expect(error).toMatchObject({
      options: { to: "/services/$serviceId/deploys" },
    });
    expect(error).not.toHaveProperty("options.search");
    expect(reads).toEqual([]);
  });
});
