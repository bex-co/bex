import { afterEach, describe, it, expect, vi } from "vitest";
import { isRedirect, type ParsedLocation } from "@tanstack/react-router";
import {
  EnvironmentsDocument,
  ProjectsDocument,
  ServerDocument,
} from "@/graphql/definitions";
import { loadServiceDetail } from "../service-detail-loader";
import type { RouterContext } from "@/common/types/router-context";

function clientReturning(server: unknown): RouterContext["client"] {
  return {
    query: vi.fn(async () => ({ data: { server }, error: undefined })),
  } as unknown as RouterContext["client"];
}
function locationOf(pathname: string): ParsedLocation {
  return { pathname, href: pathname } as ParsedLocation;
}
function hrefOf(err: unknown): string | undefined {
  return (err as { options?: { href?: string } }).options?.href;
}

describe("loadServiceDetail base canonicalization (w5/m57)", () => {
  it("bounces a static_site under /services to its /static twin, preserving the sub-path", async () => {
    const client = clientReturning({
      id: "srv-1",
      name: "site",
      type: "static_site",
    });
    const err = await loadServiceDetail(
      client,
      "srv-1",
      "/services",
      locationOf("/services/srv-1/settings"),
    ).catch((e) => e);
    expect(isRedirect(err)).toBe(true);
    expect(hrefOf(err)).toBe("/static/srv-1/settings");
  });

  it("bounces a compute service under /static back to /services", async () => {
    const client = clientReturning({
      id: "srv-2",
      name: "api",
      type: "web_service",
    });
    const err = await loadServiceDetail(
      client,
      "srv-2",
      "/static",
      locationOf("/static/srv-2/env"),
    ).catch((e) => e);
    expect(isRedirect(err)).toBe(true);
    expect(hrefOf(err)).toBe("/services/srv-2/env");
  });

  it("renders in place when already on the canonical base", async () => {
    const client = clientReturning({
      id: "srv-1",
      name: "site",
      type: "static_site",
    });
    const result = await loadServiceDetail(
      client,
      "srv-1",
      "/static",
      locationOf("/static/srv-1/events"),
    );
    expect(result).toMatchObject({
      state: "ready",
      resource: { type: "static_site" },
    });
  });

  it("does not redirect a not-found service (keeps the shell's not-found state)", async () => {
    const client = clientReturning(null);
    const result = await loadServiceDetail(
      client,
      "srv-x",
      "/static",
      locationOf("/static/srv-x/events"),
    );
    expect(result).toEqual({ state: "not-found" });
  });
});

// w36/m1147: the topbar breadcrumb reads are warmed beside a browser
// navigation's title load, never during a server render, where they would
// join ServerDocument's batched request and land after dehydration.
describe("loadServiceDetail breadcrumb warming", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  function recordingClient() {
    const query = vi.fn(async ({ query }: { query: unknown }) => {
      if (query === ProjectsDocument) {
        return {
          data: { projects: [{ id: "prj-1", serviceIds: ["srv-1"] }] },
        };
      }
      return {
        data: { server: { id: "srv-1", name: "api", type: "web_service" } },
        error: undefined,
      };
    });
    return {
      client: { query } as unknown as RouterContext["client"],
      documents: () => query.mock.calls.map(([options]) => options.query),
    };
  }

  it("warms the projects and environments reads in the browser, and not the switcher's services list", async () => {
    const { client, documents } = recordingClient();
    await loadServiceDetail(
      client,
      "srv-1",
      "/services",
      locationOf("/services/srv-1"),
      "enter",
      "tea-1",
    );
    // w36/m1149: the service crumb's switcher reads the workspace's services
    // once it is wanted, so the page's load makes no request for them.
    await vi.waitFor(() => expect(documents()).toContain(EnvironmentsDocument));
    expect(new Set(documents())).toEqual(
      new Set([ServerDocument, ProjectsDocument, EnvironmentsDocument]),
    );
  });

  it("reads only the service during a server render", async () => {
    vi.stubGlobal("window", undefined);
    const { client, documents } = recordingClient();
    await loadServiceDetail(
      client,
      "srv-1",
      "/services",
      locationOf("/services/srv-1"),
      "enter",
      "tea-1",
    );
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(documents()).toEqual([ServerDocument]);
  });
});
