import { describe, expect, it } from "vitest";
import type { ParsedLocation } from "@tanstack/react-router";
import {
  RENDER_NEW_LANDING,
  createSlugCasePath,
  createSlugSuffix,
  envGroupAliasPath,
  organizationAliasPath,
  preserveSuffix,
  projectCreatePath,
  redirectPreservingSuffix,
  redirectRenderAlias,
  renderCreateSlugLanding,
  resourceRedirectTarget,
  sandboxGroupAliasPath,
} from "../render-alias";

function locationOf(pathname: string, suffix = ""): ParsedLocation {
  return { pathname, href: `${pathname}${suffix}` } as ParsedLocation;
}

/** redirect() throws; capture the thrown redirect's href. */
function hrefOf(
  segment: Parameters<typeof redirectRenderAlias>[0],
  splat: string | undefined,
  location: ParsedLocation,
): string | undefined {
  try {
    redirectRenderAlias(segment, splat, location);
  } catch (thrown) {
    return (thrown as { options?: { href?: string } }).options?.href;
  }
  return undefined;
}

describe("redirectRenderAlias", () => {
  it("maps every service segment to the canonical service route", () => {
    for (const segment of [
      "web",
      "worker",
      "pserv",
      "static",
      "cron",
    ] as const) {
      expect(
        hrefOf(segment, "srv-abc123", locationOf(`/${segment}/srv-abc123`)),
      ).toBe("/services/srv-abc123");
    }
  });

  it("maps the datastore segments", () => {
    expect(hrefOf("d", "dpg-abc123", locationOf("/d/dpg-abc123"))).toBe(
      "/databases/dpg-abc123",
    );
    expect(hrefOf("r", "red-abc123", locationOf("/r/red-abc123"))).toBe(
      "/keyvalue/red-abc123",
    );
  });

  it("preserves sub-paths (Render deploy deep links)", () => {
    expect(
      hrefOf(
        "web",
        "srv-abc/deploys/dep-xyz",
        locationOf("/web/srv-abc/deploys/dep-xyz"),
      ),
    ).toBe("/services/srv-abc/deploys/dep-xyz");
    expect(
      hrefOf("cron", "srv-abc/settings", locationOf("/cron/srv-abc/settings")),
    ).toBe("/services/srv-abc/settings");
  });

  // Render's cron Builds and Runs pages (changelog 2026-09-03) land on bex's
  // (w2/m360), for both new crn- ids (w35/m936) and legacy srv- ids.
  it("lands a cron job's Builds and Runs deep links on bex's pages", () => {
    for (const id of ["crn-d0ibji4funbc73fd4h30", "srv-abc"]) {
      expect(hrefOf("cron", id, locationOf(`/cron/${id}`))).toBe(
        `/services/${id}`,
      );
      for (const page of ["builds", "runs", "settings", "plan"]) {
        expect(
          hrefOf("cron", `${id}/${page}`, locationOf(`/cron/${id}/${page}`)),
        ).toBe(`/services/${id}/${page}`);
      }
    }
  });

  it("preserves the query string and hash", () => {
    expect(
      hrefOf(
        "web",
        "srv-abc/logs",
        locationOf("/web/srv-abc/logs", "?level=error&range=1d#tail"),
      ),
    ).toBe("/services/srv-abc/logs?level=error&range=1d#tail");
  });

  it("sends a bare segment with no id to the overview", () => {
    expect(hrefOf("web", undefined, locationOf("/web"))).toBe("/");
    expect(hrefOf("d", "", locationOf("/d"))).toBe("/");
  });

  // Render's New menu puts creates under the segment (`/web/new`, `/d/new` —
  // live capture 2026-07-16, w1/m45). `/d/new` used to fall through the
  // generic join onto the nonexistent `/databases/new`. The create pages now
  // live at Render's own paths, so each segment's /new is its own page.
  it("lands each segment's /new on Render's own create path", () => {
    const expected: Record<string, string> = {
      web: "/web/new",
      worker: "/worker/new",
      pserv: "/pserv/new",
      static: "/static/new",
      cron: "/cron/new",
    };
    for (const segment of [
      "web",
      "worker",
      "pserv",
      "static",
      "cron",
    ] as const) {
      expect(hrefOf(segment, "new", locationOf(`/${segment}/new`))).toBe(
        expected[segment],
      );
    }
    expect(hrefOf("d", "new", locationOf("/d/new"))).toBe("/new/database");
    expect(hrefOf("r", "new", locationOf("/r/new"))).toBe("/new/redis");
  });

  it("carries an incoming query onto a bare create landing", () => {
    expect(hrefOf("d", "new", locationOf("/d/new", "?from=cli"))).toBe(
      "/new/database?from=cli",
    );
  });

  it("keeps a create deep link's contextual query", () => {
    expect(
      hrefOf("cron", "new", locationOf("/cron/new", "?projectId=prj-1")),
    ).toBe("/cron/new?projectId=prj-1");
  });

  it("replaces history instead of stacking the alias entry", () => {
    try {
      redirectRenderAlias("web", "srv-abc", locationOf("/web/srv-abc"));
    } catch (thrown) {
      expect(
        (thrown as { options?: { replace?: boolean } }).options?.replace,
      ).toBe(true);
    }
  });
});

/** A 24-character id of a prefix, as bex and Render mint them. */
function idOf(prefix: string): string {
  return `${prefix}-${"d".repeat(20)}`;
}

function suffixedHref(path: string, location: ParsedLocation) {
  try {
    redirectPreservingSuffix(path, location);
  } catch (thrown) {
    return (thrown as { options?: { href?: string } }).options?.href;
  }
  return undefined;
}

describe("redirectPreservingSuffix", () => {
  it("keeps a landing's own section and puts the incoming query before it", () => {
    expect(
      suffixedHref(
        "/workspace/settings#build-pipeline",
        locationOf("/settings/spend-limit", "?from=cli#ignored"),
      ),
    ).toBe("/workspace/settings?from=cli#build-pipeline");
  });

  it("folds the incoming query into a landing's own and keeps the hash", () => {
    expect(
      suffixedHref(
        "/env-groups?new=env-group",
        locationOf("/new/env-group", "?from=cli#top"),
      ),
    ).toBe("/env-groups?new=env-group&from=cli#top");
  });
});

// Render's `/:serviceTypeSlug/new` loader (`Ez` over `Tz`, bundle read
// 2026-11-27, w3/m705).
describe("renderCreateSlugLanding", () => {
  it.each([
    ["web", "/web/new"],
    ["WEB", "/web/new"],
    ["Worker", "/worker/new"],
    ["pserv", "/pserv/new"],
    ["static", "/static/new"],
    ["cron", "/cron/new"],
    ["background-worker", "/worker/new"],
    ["background-workers", "/worker/new"],
    ["blueprint", "/blueprint/new"],
    ["Blueprints", "/blueprint/new"],
    ["database", "/new/database"],
    ["postgres", "/new/database"],
    ["POSTGRESQL", "/new/database"],
    ["env-group", "/new/env-group"],
    ["env-groups", "/new/env-group"],
    ["kv", "/new/redis"],
    ["key-value", "/new/redis"],
    ["redis", "/new/redis"],
  ])("opens %s's create page", (slug, landing) => {
    expect(renderCreateSlugLanding(slug)).toBe(landing);
  });

  it.each(["nope", "workflow", "team", "constructor", "__proto__", ""])(
    "sends %j to the /new landing",
    (slug) => {
      expect(renderCreateSlugLanding(slug)).toBe(RENDER_NEW_LANDING);
    },
  );
});

// What Render's create slug loader keeps of the URL (`cK`, bundle read
// 2026-12-07, w1/244): a type's own slug is drawn in place, another case of
// one is rewritten with the query, and every other name opens its page bare.
describe("createSlugSuffix", () => {
  it.each([
    ["web", "query-and-hash"],
    ["cron", "query-and-hash"],
    ["WEB", "query"],
    ["Worker", "query"],
    ["postgres", "none"],
    ["background-worker", "none"],
    ["blueprint", "none"],
    ["workflow", "none"],
    ["bogus", "none"],
  ])("keeps %s's %s", (slug, carry) => {
    expect(createSlugSuffix(slug)).toBe(carry);
  });
});

describe("createSlugCasePath", () => {
  it.each([
    ["/WEB/new", "/web/new"],
    ["/Worker/new/", "/worker/new"],
    ["/web/new", undefined],
    ["/web/NEW", undefined],
  ])("moves %s to %s", (pathname, lowerCase) => {
    expect(createSlugCasePath(pathname)).toBe(lowerCase);
  });
});

describe("preserveSuffix", () => {
  const href = "/WEB/new?ref=docs#top";
  it("carries the query and the hash by default", () => {
    expect(preserveSuffix("/web/new", href)).toBe("/web/new?ref=docs#top");
  });

  it("drops the hash, or both, when told to", () => {
    expect(preserveSuffix("/web/new", href, "query")).toBe("/web/new?ref=docs");
    expect(preserveSuffix("/new/database", href, "none")).toBe("/new/database");
  });

  it("keeps a landing's own query and section whatever it carries", () => {
    expect(preserveSuffix("/web/new?projectId=prj-1", href, "query")).toBe(
      "/web/new?projectId=prj-1&ref=docs",
    );
    expect(preserveSuffix("/settings#api-keys", href, "none")).toBe(
      "/settings#api-keys",
    );
  });
});

describe("projectCreatePath", () => {
  it.each([
    ["web", "/web/new?projectId=prj-1"],
    ["WEB", "/web/new?projectId=prj-1"],
    ["static", "/static/new?projectId=prj-1"],
    ["background-worker", "/worker/new"],
    ["postgres", "/new/database"],
    ["kv", "/new/redis"],
    ["blueprint", "/blueprint/new"],
    ["env-group", "/new/env-group"],
    ["bogus", "/new"],
  ])(
    "opens %s at %s, choosing the project only for a type's own page",
    (slug, path) => {
      expect(projectCreatePath(slug, "prj-1")).toBe(path);
    },
  );
});

describe("envGroupAliasPath", () => {
  it("opens the group, whatever the sub-path", () => {
    expect(envGroupAliasPath(["evg-x"])).toBe("/env-groups/evg-x");
    expect(envGroupAliasPath(["evg-x", "settings", "more"])).toBe(
      "/env-groups/evg-x",
    );
  });

  it("opens New Environment Group for Render's create slug", () => {
    expect(envGroupAliasPath(["new"])).toBe("/new/env-group");
  });

  it("names nothing without an id", () => {
    expect(envGroupAliasPath([])).toBeUndefined();
  });
});

describe("sandboxGroupAliasPath", () => {
  const base = "/sandbox-groups/sbg-x";
  it.each([
    [["sbg-x"], base],
    [["sbg-x", "sandboxes"], base],
    [["sbg-x", "sandboxes", "sbx-y"], `${base}?sandbox=sbx-y`],
    [["sbg-x", "sandboxes", "sbx-y", "events"], `${base}?sandbox=sbx-y`],
    [
      ["sbg-x", "sandboxes", "sbx-y", "configurations"],
      `${base}?sandbox=sbx-y&tab=details`,
    ],
    // w8-routine/503: Render's drawer has no Snapshots tab since 2026-12-24,
    // so its `snapshots` path opens Events, as any unknown tab does there.
    [["sbg-x", "sandboxes", "sbx-y", "snapshots"], `${base}?sandbox=sbx-y`],
    [
      ["sbg-x", "sandboxes", "sbx-y", "logs"],
      `${base}?sandbox=sbx-y&tab=logs`,
    ],
    [
      ["sbg-x", "sandboxes", "sbx-y", "shell"],
      `${base}?sandbox=sbx-y&tab=shell`,
    ],
    [["sbg-x", "snapshots"], `${base}/snapshots`],
    [["sbg-x", "snapshots", "snp-z"], `${base}/snapshots?snapshot=snp-z`],
    [["sbg-x", "builds"], `${base}/images`],
    [
      ["sbg-x", "builds", "agent runtime"],
      `${base}/images?image=agent+runtime`,
    ],
    // w22/066: Render's image drawer tabs; `builds` is its Versions.
    [
      ["sbg-x", "builds", "runtime", "details"],
      `${base}/images?image=runtime&tab=details`,
    ],
    [
      ["sbg-x", "builds", "runtime", "sandboxes"],
      `${base}/images?image=runtime&tab=sandboxes`,
    ],
    [["sbg-x", "builds", "runtime", "builds"], `${base}/images?image=runtime`],
    // w6/283: Render's Images page is `images`; `builds` only redirects to it.
    [["sbg-x", "images"], `${base}/images`],
    [["sbg-x", "images", "runtime"], `${base}/images?image=runtime`],
    [
      ["sbg-x", "images", "runtime", "details"],
      `${base}/images?image=runtime&tab=details`,
    ],
    [
      ["sbg-x", "images", "runtime", "sandboxes"],
      `${base}/images?image=runtime&tab=sandboxes`,
    ],
    [["sbg-x", "images", "runtime", "builds"], `${base}/images?image=runtime`],
    [["sbg-x", "settings"], `${base}/settings`],
    // w6/m865: Render's Credentials page, not Sandboxes.
    [["sbg-x", "credentials"], `${base}/credentials`],
    [["sbg-x", "unknown", "page"], base],
    [["new"], "/sandbox-group/new"],
  ])("maps %j to %s", (parts, landing) => {
    expect(sandboxGroupAliasPath(parts)).toBe(landing);
  });

  it("names nothing without an id", () => {
    expect(sandboxGroupAliasPath([])).toBeUndefined();
  });

  // Render's "View in logs" links a sandbox's Logs tab with its range in
  // `r` (w1/m757); the redirect keeps it for the drawer's Logs tab to read.
  it("keeps a Logs link's range", () => {
    const path = sandboxGroupAliasPath(["sbg-x", "sandboxes", "sbx-y", "logs"]);
    const landing = preserveSuffix(
      path!,
      "/sandbox-group/sbg-x/sandboxes/sbx-y/logs?r=2026-12-03%4012%3A00%3A00~2026-12-03%4012%3A05%3A00",
    );
    const [pathname, query] = landing.split("?");
    const params = new URLSearchParams(query);
    expect([pathname, params.get("sandbox"), params.get("tab"), params.get("r")]).toEqual([
      base,
      "sbx-y",
      "logs",
      "2026-12-03@12:00:00~2026-12-03@12:05:00",
    ]);
  });

  // w8-routine/520: a failed snapshot's View in timeline links its source
  // sandbox's Events tab with the snapshot's event, which the redirect keeps.
  it("keeps a View in timeline link's event", () => {
    const path = sandboxGroupAliasPath(["sbg-x", "sandboxes", "sbx-y"]);
    const landing = preserveSuffix(
      path!,
      "/sandbox-group/sbg-x/sandboxes/sbx-y?event=snp-z",
    );
    expect(landing).toBe(`${base}?sandbox=sbx-y&event=snp-z`);
  });
});

describe("organizationAliasPath", () => {
  it.each([
    [["org-x"], "/org/org-x/workspaces"],
    [["org-x", "members"], "/org/org-x/members"],
    [["org-x", "settings"], "/org/org-x/settings"],
    [["org-x", "new", "workspace"], "/organization/org-x/new/workspace"],
    [["org-x", "anything", "else"], "/org/org-x/workspaces"],
  ])("maps %j to %s", (parts, landing) => {
    expect(organizationAliasPath(parts)).toBe(landing);
  });

  it("names nothing without an id", () => {
    expect(organizationAliasPath([])).toBeUndefined();
  });
});

// Render's ResourceRedirector (bundle read 2026-11-27, w3/m705, w3/159).
describe("resourceRedirectTarget", () => {
  it.each([
    ["srv", "/services"],
    ["crn", "/services"],
    ["dpg", "/databases"],
    ["red", "/keyvalue"],
    ["exs", "/blueprints"],
    ["blp", "/blueprints"],
    ["whk", "/webhook"],
  ])("classifies a %s- id for lookup with its sub-path", (prefix, base) => {
    const id = idOf(prefix);
    expect(resourceRedirectTarget([id])).toEqual({
      outcome: "lookup",
      prefix,
      id,
      rest: [],
      path: `${base}/${id}`,
    });
    expect(resourceRedirectTarget([id, "settings"])).toEqual({
      outcome: "lookup",
      prefix,
      id,
      rest: ["settings"],
      path: `${base}/${id}/settings`,
    });
  });

  it("classifies an environment group, a sandbox group, a sandbox and a snapshot", () => {
    const evg = idOf("evg");
    const sbg = idOf("sbg");
    const sbx = idOf("sbx");
    const snp = idOf("snp");
    expect(resourceRedirectTarget([evg, "anything"])).toEqual({
      outcome: "lookup",
      prefix: "evg",
      id: evg,
      rest: ["anything"],
      path: `/env-groups/${evg}`,
    });
    expect(resourceRedirectTarget([sbg, "settings"])).toEqual({
      outcome: "lookup",
      prefix: "sbg",
      id: sbg,
      rest: ["settings"],
      path: `/sandbox-groups/${sbg}/settings`,
    });
    expect(resourceRedirectTarget([sbx, "events"])).toEqual({
      outcome: "lookup",
      prefix: "sbx",
      id: sbx,
      rest: ["events"],
      path: `/sandboxes/${sbx}`,
    });
    expect(resourceRedirectTarget([snp])).toEqual({
      outcome: "lookup",
      prefix: "snp",
      id: snp,
      rest: [],
      path: `/sandbox-snapshots/${snp}`,
    });
  });

  it("classifies a build source, keeping the sub-path", () => {
    const bds = idOf("bds");
    expect(resourceRedirectTarget([bds, "builds", "bld-1"])).toEqual({
      outcome: "lookup",
      prefix: "bds",
      id: bds,
      rest: ["builds", "bld-1"],
      path: `/build-sources/${bds}/builds/bld-1`,
    });
    expect(resourceRedirectTarget([bds])).toMatchObject({
      path: `/build-sources/${bds}`,
    });
    expect(resourceRedirectTarget(["bds-short"])).toEqual({ outcome: "home" });
  });

  it("sends a project's id home, as Render's redirector does", () => {
    expect(resourceRedirectTarget([idOf("prj")])).toEqual({ outcome: "home" });
  });

  it("sends an unknown prefix, a short id and no id home", () => {
    expect(resourceRedirectTarget([idOf("dep")])).toEqual({ outcome: "home" });
    expect(resourceRedirectTarget([idOf("SRV")])).toEqual({ outcome: "home" });
    expect(resourceRedirectTarget(["srv-short"])).toEqual({ outcome: "home" });
    expect(resourceRedirectTarget(["nonsense"])).toEqual({ outcome: "home" });
    expect(resourceRedirectTarget([])).toEqual({ outcome: "home" });
  });

  it("finds nothing for a workflow id, which bex never mints", () => {
    for (const prefix of ["wfl", "tsk", "trn", "flw", "frn"]) {
      expect(resourceRedirectTarget([idOf(prefix)])).toEqual({
        outcome: "not-found",
      });
    }
  });
});
