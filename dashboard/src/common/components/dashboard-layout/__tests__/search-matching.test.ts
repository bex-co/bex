import { describe, expect, it } from "vitest";
import {
  groupRows,
  newestDate,
  searchResources,
  type SearchResource,
} from "../search-matching";

const day = (n: number) => new Date(Date.UTC(2026, 0, n)).toISOString();

function resource(
  name: string,
  over: Partial<SearchResource> = {},
): SearchResource {
  return {
    group: "services",
    type: "server",
    id: "srv-0",
    name,
    kind: "Web Service",
    kindKeywords: ["web", "web service", "web services"],
    changedAt: null,
    ...over,
  };
}

const found = (resources: SearchResource[], query: string) =>
  searchResources(resources, query).map((r) => r.name);

describe("searchResources names", () => {
  it.each([
    ["stapi", "storefront-api"],
    ["webprod", "web-prod"],
    ["api store", "storefront-api"],
    ["api/store", "storefront-api"],
    ["STAPI", "storefront-api"],
  ])("%s finds %s", (query, name) => {
    expect(found([resource(name)], query)).toEqual([name]);
  });

  it("puts a padded name the query spells out first, as any exact one (w6/465)", () => {
    const listed = [resource("api-web"), resource(" api "), resource("my-api")];
    expect(found(listed, "api")[0]).toBe(" api ");
  });

  it("does not find a name by letters scattered over it", () => {
    expect(
      found([resource("production-customer-notifications-worker")], "cat"),
    ).toEqual([]);
  });

  it("finds for 'db' exactly the names that score 0.4 or more", () => {
    const names = [
      "primary-db",
      "dev-backend",
      "storefront-api",
      "queue-worker",
      "session-cache",
      "orders-database-backup",
      // These hold a "d" and a later "b", and score 0.35 and 0.32.
      "dashboard",
      "scheduled-jobs",
    ];
    const listed = names.map((name) => resource(name));
    expect(found(listed, "db")).toEqual([
      "primary-db",
      "dev-backend",
      "orders-database-backup",
    ]);
  });

  it("answers to a renamed service's original name and slug", () => {
    const renamed = resource("eden-dash-v3", {
      otherNames: ["block-eden-mono", "block-eden-mono-x1y2"],
    });
    expect(found([renamed], "blockmono")).toEqual(["eden-dash-v3"]);
    expect(found([renamed], "x1y2")).toEqual(["eden-dash-v3"]);
  });

  it("does not count a slug equal to the name twice", () => {
    const weak = resource("production-customer-notifications-worker", {
      otherNames: ["production-customer-notifications-worker", null],
    });
    expect(found([weak], "cat")).toEqual([]);
  });
});

describe("searchResources ids, details and kinds", () => {
  it("matches an id by any part of it, and never by scattered letters", () => {
    const listed = [resource("web", { id: "srv-d1a2b3c4e5f6" })];
    expect(found(listed, "srv-d1a2b3c4e5f6")).toEqual(["web"]);
    expect(found(listed, "2B3C")).toEqual(["web"]);
    expect(found(listed, "abc")).toEqual([]);
  });

  it("matches a build source's repository and branch by any part", () => {
    const source = resource("monorepo", {
      details: ["https://github.com/acme/payments", "release", null],
    });
    expect(found([source], "acme/pay")).toEqual(["monorepo"]);
    expect(found([source], "eleas")).toEqual(["monorepo"]);
    expect(found([source], "rls")).toEqual([]);
  });

  it("matches the kind word the row shows, in any language", () => {
    const job = resource("nightly", { kind: "定时任务" });
    expect(found([job], "定时")).toEqual(["nightly"]);
  });

  it("matches Render's kind word whole, or from four characters", () => {
    const redis = resource("sessions", {
      kind: "Key Value",
      kindKeywords: ["key value", "redis"],
    });
    expect(found([redis], "redis")).toEqual(["sessions"]);
    expect(found([redis], "redi")).toEqual(["sessions"]);
    expect(found([redis], "red")).toEqual([]);
    expect(found([redis], "edis")).toEqual([]);
  });

  it("cuts each type only a kind word matched to its newest 8", () => {
    const servers = Array.from({ length: 9 }, (_, i) =>
      resource(`shop-${i}`, { changedAt: day(i + 1) }),
    );
    const jobs = Array.from({ length: 2 }, (_, i) =>
      resource(`job-${i}`, { type: "cronJob" }),
    );
    const names = found([...servers, ...jobs], "web service");
    expect(names).toHaveLength(10);
    expect(names).not.toContain("shop-0");
    // Once a name of that type matches, all of the type are kept.
    const named = resource("web service", { id: "named" });
    expect(found([...servers, named], "web service")).toHaveLength(10);
  });
});

describe("groupRows", () => {
  const names = (rows: SearchResource[]) => rows.map((r) => r.name);
  const filler = (count: number, name: (i: number) => string) =>
    Array.from({ length: count }, (_, i) =>
      resource(name(i), { changedAt: day(i + 10) }),
    );

  it("keeps an old exact name in the 50, and lists it by its age", () => {
    const old = resource("api", { changedAt: day(1) });
    const ranked = searchResources(
      [...filler(50, (i) => `api-${i}`), old],
      "api",
    );
    const { rows, total } = groupRows(ranked, "services", false);
    expect(total).toBe(51);
    expect(rows).toHaveLength(50);
    expect(rows.at(-1)?.name).toBe("api");
    expect(names(rows)).not.toContain("api-0");
  });

  it("keeps the newest when every match starts with the query", () => {
    // The oldest is the shortest, so its own score is the best.
    const ranked = searchResources(
      [
        resource("api-", { changedAt: day(1) }),
        ...filler(50, (i) => `api-long-name-${i}`),
      ],
      "api",
    );
    expect(names(groupRows(ranked, "services", false).rows)).not.toContain(
      "api-",
    );
  });

  it("keeps the best scores otherwise, over newer weak ones", () => {
    const strong = resource("api-gateway", { changedAt: day(1) });
    const ranked = searchResources(
      [...filler(50, (i) => `storefront-api-${i}`), strong],
      "api",
    );
    expect(names(groupRows(ranked, "services", false).rows)).toContain(
      "api-gateway",
    );
  });

  it("puts undated rows last and lists one heading's alone", () => {
    const ranked = searchResources(
      [
        resource("undated"),
        resource("dated", { changedAt: day(1) }),
        resource("other", { group: "projects", type: "projects" }),
      ],
      "",
    );
    expect(names(groupRows(ranked, "services", false).rows)).toEqual([
      "dated",
      "undated",
    ]);
  });
});

describe("newestDate", () => {
  it("skips what has no date, and answers null for nothing", () => {
    expect(newestDate([null, day(2), undefined, day(5), day(3)])).toBe(day(5));
    expect(newestDate([undefined, null])).toBeNull();
  });
});
