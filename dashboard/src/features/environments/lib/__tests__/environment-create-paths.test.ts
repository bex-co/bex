import { describe, expect, it } from "vitest";
import {
  SERVICE_TYPE_SLUGS,
  environmentCreatePath,
  environmentSlugCreatePath,
  isEnvironmentCreatePath,
} from "@/features/environments/lib/environment-create-paths";
import { isServiceTypeSlug } from "@/common/lib/render-alias";
import { splitEnvironmentPath } from "@/features/environments/lib/environment-path";
import { serviceTypeFromCreatePath } from "@/features/services/lib/create-context";
import { currentCreateType } from "@/common/components/dashboard-layout/create-type-items";

const scope = { projectId: "prj-1", environmentId: "evm-1" };
const PREFIX = "/project/prj-1/environment/evm-1";

describe("environment create paths (w1/m684)", () => {
  // `…/environment/<envId>/<slug>/new` (w1/183): Render's loader keeps a
  // service type's own slug, in any case, in the environment, and sends every
  // other name where the workspace's `/<slug>/new` does.
  it.each([
    ["web", `${PREFIX}/web/new`],
    ["WEB", `${PREFIX}/web/new`],
    ["pserv", `${PREFIX}/pserv/new`],
    ["Worker", `${PREFIX}/worker/new`],
    ["cron", `${PREFIX}/cron/new`],
    ["static", `${PREFIX}/static/new`],
    ["background-worker", "/worker/new"],
    ["background-workers", "/worker/new"],
    ["database", "/new/database"],
    ["postgres", "/new/database"],
    ["PostgreSQL", "/new/database"],
    ["redis", "/new/redis"],
    ["kv", "/new/redis"],
    ["key-value", "/new/redis"],
    ["env-group", "/new/env-group"],
    ["env-groups", "/new/env-group"],
    ["blueprint", "/blueprint/new"],
    ["blueprints", "/blueprint/new"],
    ["workflow", "/new"],
    ["bogus", "/new"],
    ["constructor", "/new"],
  ])("…/%s/new leads to %s", (slug, path) => {
    expect(environmentSlugCreatePath(slug, scope)).toBe(path);
  });

  // render-alias.ts names the slugs Render's loader draws in place without
  // reading the service types; the two lists must stay one (w1/244).
  it("reads the service types' slugs as Render's loader does", () => {
    const slugs = Object.values(SERVICE_TYPE_SLUGS);
    expect(slugs.every(isServiceTypeSlug)).toBe(true);
    expect(
      [...slugs, "blueprint", "workflow", "WEB"].filter(isServiceTypeSlug),
    ).toEqual(slugs);
  });

  // `…/environment/<envId>/select-repo?type=<slug>` (w3/148): Render's
  // repository picker is in the environment, so bex's stand-in stays there.
  it.each([
    ["web", "/web/new"],
    ["WEB", "/web/new"],
    ["pserv", "/pserv/new"],
    ["worker", "/worker/new"],
    ["cron", "/cron/new"],
    ["static", "/static/new"],
    ["background-worker", "/worker/new"],
    ["background-workers", "/worker/new"],
    ["database", "/new/database"],
    ["postgres", "/new/database"],
    ["postgresql", "/new/database"],
    ["redis", "/new/redis"],
    ["kv", "/new/redis"],
    ["Key-Value", "/new/redis"],
    ["env-group", "/new/env-group"],
    ["env-groups", "/new/env-group"],
    // Anything else, an Object.prototype name included, is the chooser.
    ["workflow", "/new"],
    ["bogus", "/new"],
    ["constructor", "/new"],
  ])("select-repo?type=%s opens %s in the environment", (slug, suffix) => {
    expect(environmentCreatePath(slug, scope)).toBe(`${PREFIX}${suffix}`);
  });

  it("sends a Blueprint's select-repo to its own page, which has no environment", () => {
    for (const slug of ["blueprint", "blueprints"]) {
      expect(environmentCreatePath(slug, scope)).toBe("/blueprint/new");
    }
  });

  it("splits an environment off a pathname only where there is one", () => {
    expect(splitEnvironmentPath(`${PREFIX}/web/new`)).toEqual({
      scope,
      path: "/web/new",
    });
    expect(splitEnvironmentPath(PREFIX)).toEqual({ scope, path: "" });
    expect(splitEnvironmentPath("/web/new")).toEqual({
      scope: null,
      path: "/web/new",
    });
    expect(splitEnvironmentPath("/project/prj-1/settings")).toEqual({
      scope: null,
      path: "/project/prj-1/settings",
    });
  });

  it("names a page's type the same in and out of an environment", () => {
    for (const prefix of ["", PREFIX]) {
      expect(serviceTypeFromCreatePath(`${prefix}/cron/new`)).toBe("cron_job");
      expect(currentCreateType(`${prefix}/new/database`)?.id).toBe("postgres");
      expect(currentCreateType(`${prefix}/new/redis`)?.id).toBe("keyvalue");
      expect(currentCreateType(`${prefix}/new/env-group`)).toBeNull();
    }
  });

  it.each([
    ["/new", true],
    ["/new/", true],
    ["/new/database", true],
    ["/new/env-group", true],
    ["/web/new", true],
    ["", false],
    ["/settings", false],
  ])("%s under an environment is a create page: %s", (suffix, expected) => {
    expect(isEnvironmentCreatePath(`${PREFIX}${suffix}`)).toBe(expected);
  });

  it("is never a create page outside an environment", () => {
    expect(isEnvironmentCreatePath("/web/new")).toBe(false);
    expect(isEnvironmentCreatePath("/new/env-group")).toBe(false);
  });
});
