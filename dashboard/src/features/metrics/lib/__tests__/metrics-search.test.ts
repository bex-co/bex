import { describe, expect, it } from "vitest";
import {
  CLEARED_SERVICE_METRICS_SEARCH,
  appAggregateFromSearch,
  appAggregateToParam,
  groupByFromSearch,
  groupByToParam,
  instanceIdFromParam,
  instanceParamFor,
  instancesFromSearch,
  instancesToParam,
  mergeServiceMetricsSearch,
  filterValuesFromParam,
  parseHostParam,
  parsePathParam,
  parseDatabaseMetricsSearch,
  parseDatastoreMetricsSearch,
  parseServiceMetricsSearch,
  parseStatusCodeParam,
  percentageFromSearch,
  percentileFromSearch,
  percentileToParam,
  unitToParam,
} from "../metrics-search";

describe("parseServiceMetricsSearch (w3/161)", () => {
  it("returns every owned key undefined for an empty search", () => {
    expect(parseServiceMetricsSearch({})).toStrictEqual(
      CLEARED_SERVICE_METRICS_SEARCH,
    );
  });

  it("parses Render's full Metrics query string case-insensitively", () => {
    expect(
      parseServiceMetricsSearch({
        t: "1764237600000,1764241200000",
        i: "my-app-eimng9h5knv8qai2t7b3,my-app-0123456789abcdefghij",
        u: "TOTAL",
        a: "AVG",
        r: "STATUS_CODE",
        l: "P99",
        s: "5XX",
        h: "API.Example.com",
        p: "/API/v1/*",
        ares: "60",
        rres: "1800",
        m: "cpu,memory",
      }),
    ).toStrictEqual({
      range: "custom",
      rangeStart: "2025-11-27T10:00:00.000Z",
      rangeEnd: "2025-11-27T11:00:00.000Z",
      t: undefined,
      i: "my-app-eimng9h5knv8qai2t7b3,my-app-0123456789abcdefghij",
      u: "total",
      a: "avg",
      r: "status_code",
      l: "p99",
      s: "5xx",
      h: "api.example.com",
      p: "/API/v1/*",
      et: undefined,
      event: undefined,
      ares: 60,
      rres: 1800,
      m: undefined,
    });
  });

  it("treats Render's explicit default values as undefined (omitted)", () => {
    expect(
      parseServiceMetricsSearch({
        u: "PERCENTAGE",
        a: "NONE",
        r: "INSTANCE",
        l: "P90",
      }),
    ).toStrictEqual(CLEARED_SERVICE_METRICS_SEARCH);
  });

  it("accepts a numeric status code parsed by TanStack Router (?s=404)", () => {
    expect(parseServiceMetricsSearch({ s: 404 })).toStrictEqual({
      ...CLEARED_SERVICE_METRICS_SEARCH,
      s: "404",
    });
  });

  it("preserves Render's et event-type query param (w37/020)", () => {
    expect(
      parseServiceMetricsSearch({ et: "DeployStarted,ServerFailed" }),
    ).toStrictEqual({
      ...CLEARED_SERVICE_METRICS_SEARCH,
      et: "DeployStarted,ServerFailed",
    });
    expect(parseServiceMetricsSearch({ et: "" })).toStrictEqual(
      CLEARED_SERVICE_METRICS_SEARCH,
    );
  });

  it("accepts every supported value for a, r, l, and s", () => {
    for (const a of ["min", "max", "avg"] as const) {
      expect(parseServiceMetricsSearch({ a }).a).toBe(a);
    }
    for (const r of ["status_code", "method", "host"] as const) {
      expect(parseServiceMetricsSearch({ r }).r).toBe(r);
    }
    for (const l of ["all", "p50", "p75", "p99"] as const) {
      expect(parseServiceMetricsSearch({ l }).l).toBe(l);
    }
    for (const s of ["1xx", "2xx", "3xx", "4xx", "5xx", "200", "502"]) {
      expect(parseServiceMetricsSearch({ s }).s).toBe(s);
    }
  });

  // w6/m870: Render writes s, h and p as comma lists and splits them on ",".
  it("keeps every valid comma-separated s, h and p entry, once each, in order", () => {
    expect(parseStatusCodeParam("bogus, 4XX, 500,502, 500")).toBe(
      "4xx,500,502",
    );
    expect(
      parseHostParam(" , API.Example.com , other.example.com,api.example.com"),
    ).toBe("api.example.com,other.example.com");
    expect(parsePathParam(" , /Health , /metrics,/api/*")).toBe(
      "/Health,/metrics,/api/*",
    );
    expect(parseServiceMetricsSearch({ s: "500,502" }).s).toBe("500,502");
    expect(filterValuesFromParam("500,502")).toEqual(["500", "502"]);
    expect(filterValuesFromParam(undefined)).toEqual([]);
    // Nothing valid in the list leaves the filter off.
    expect(parseStatusCodeParam("bogus,600")).toBeUndefined();
    expect(parsePathParam(" , ")).toBeUndefined();
  });

  it("caps a filter list at the API's 64 values", () => {
    const codes = Array.from({ length: 70 }, (_, i) => String(200 + i));
    expect(parseStatusCodeParam(codes.join(","))?.split(",")).toEqual(
      codes.slice(0, 64),
    );
  });

  it("ignores malformed or unhonourable values without error", () => {
    expect(
      parseServiceMetricsSearch({
        i: " , - , my-app- , ",
        u: "bytes",
        a: "sum",
        r: "1h", // Logs range token, not a Metrics request aggregation
        l: "p95",
        s: "999",
        h: "a".repeat(513),
        p: "/*".repeat(9), // > 8 wildcards (backend limit)
        ares: 0, // Render's takes any integer; bex-api only a positive one
        rres: 1.5,
        m: "cpu",
      }),
    ).toStrictEqual(CLEARED_SERVICE_METRICS_SEARCH);

    expect(
      parseServiceMetricsSearch({
        i: true,
        u: ["total"],
        a: 1,
        r: false,
        l: 99,
        s: "6xx",
        h: {},
        p: "a".repeat(513),
      }),
    ).toStrictEqual(CLEARED_SERVICE_METRICS_SEARCH);
  });

  it("deduplicates i tokens and keeps 16 KiB of them, as a read takes (w6/406)", () => {
    const many = Array.from({ length: 40 }, (_, idx) => `my-app-inst${idx}`);
    const parsed = parseServiceMetricsSearch({
      i: ["my-app-inst0", ...many].join(","),
    });
    expect(parsed.i?.split(",")).toEqual(many);
    // 2,048 eight-byte tokens are 16,384 bytes; the next one is left out.
    const tokens = Array.from(
      { length: 2049 },
      (_, idx) => `a-${String(idx).padStart(6, "0")}`,
    );
    const capped = parseServiceMetricsSearch({ i: tokens.join(",") });
    expect(capped.i?.split(",")).toEqual(tokens.slice(0, 2048));
  });
});

describe("instance id mapping (i param ↔ bex instance ids)", () => {
  const serviceId = "srv-dc53fer7laqs73bafj10";
  const suffix = "eimng9h5knv8qai2t7b3";
  const fullId = `${serviceId}-${suffix}`;

  it("maps Render's <slug>-<suffix>, bex's <serviceId>-<suffix>, and bare <suffix>", () => {
    expect(instanceIdFromParam(serviceId, `my-cool-app-${suffix}`)).toBe(
      fullId,
    );
    expect(instanceIdFromParam(serviceId, fullId)).toBe(fullId);
    expect(instanceIdFromParam(serviceId, suffix)).toBe(fullId);
    // Multi-hyphen legacy id already prefixed with serviceId stays intact.
    expect(instanceIdFromParam("srv-1", "srv-1-web-7d9f5c-abcde")).toBe(
      "srv-1-web-7d9f5c-abcde",
    );
    // Empty or trailing-hyphen tokens are ignored.
    expect(instanceIdFromParam(serviceId, "")).toBeNull();
    expect(instanceIdFromParam(serviceId, "-")).toBeNull();
    expect(instanceIdFromParam(serviceId, "my-app-")).toBeNull();
    expect(instanceIdFromParam(serviceId, `${serviceId}-`)).toBeNull();
  });

  it("deduplicates slug and serviceId forms referring to the same instance", () => {
    expect(
      instancesFromSearch(`my-app-${suffix},${fullId},my-app-other`, serviceId),
    ).toEqual([fullId, `${serviceId}-other`]);
  });

  it("writes <slug>-<suffix> when slug is known and falls back to full id otherwise", () => {
    expect(instanceParamFor(fullId, serviceId, "my-cool-app")).toBe(
      `my-cool-app-${suffix}`,
    );
    expect(instanceParamFor(fullId, serviceId, null)).toBe(fullId);
    // Multi-hyphen suffix keeps the full id so reload round-trips losslessly.
    expect(instanceParamFor("srv-1-pod-a", "srv-1", "my-app")).toBe(
      "srv-1-pod-a",
    );
    expect(
      instancesToParam([fullId, `${serviceId}-second`], serviceId, "my-app"),
    ).toBe(`my-app-${suffix},my-app-second`);
    expect(instancesToParam([], serviceId, "my-app")).toBeUndefined();
  });

  it("round-trips through instancesToParam → instancesFromSearch", () => {
    const ids = [fullId, `${serviceId}-second`];
    const encoded = instancesToParam(ids, serviceId, "my-cool-app");
    expect(encoded).toBe(`my-cool-app-${suffix},my-cool-app-second`);
    expect(instancesFromSearch(encoded, serviceId)).toEqual(ids);
  });

  it("resolves the instance ids a read takes, 16 KiB of them (w6/406)", () => {
    // Each id is the 24-byte service id, a hyphen and a 5-byte suffix.
    const tokens = Array.from(
      { length: 600 },
      (_, idx) => `s${String(idx).padStart(4, "0")}`,
    );
    const ids = instancesFromSearch(tokens.join(","), serviceId);
    expect(ids).toHaveLength(Math.floor(16384 / 30));
    expect(ids.at(-1)).toBe(`${serviceId}-s0545`);
  });
});

describe("state ↔ URL param conversions and mergeServiceMetricsSearch", () => {
  it("maps u, a, r, l bidirectionally and omits defaults", () => {
    expect(percentageFromSearch(undefined)).toBe(true);
    expect(percentageFromSearch("total")).toBe(false);
    expect(unitToParam(true)).toBeUndefined();
    expect(unitToParam(false)).toBe("total");

    expect(appAggregateFromSearch(undefined)).toBe("");
    expect(appAggregateFromSearch("min")).toBe("MIN");
    expect(appAggregateFromSearch("max")).toBe("MAX");
    expect(appAggregateFromSearch("avg")).toBe("AVG");
    expect(appAggregateToParam("")).toBeUndefined();
    expect(appAggregateToParam("MIN")).toBe("min");
    expect(appAggregateToParam("MAX")).toBe("max");
    expect(appAggregateToParam("AVG")).toBe("avg");

    expect(groupByFromSearch(undefined)).toBeUndefined();
    expect(groupByFromSearch("status_code")).toBe("status");
    expect(groupByFromSearch("method")).toBe("method");
    expect(groupByFromSearch("host")).toBe("host");
    expect(groupByToParam(undefined)).toBeUndefined();
    expect(groupByToParam("status")).toBe("status_code");
    expect(groupByToParam("method")).toBe("method");
    expect(groupByToParam("host")).toBe("host");

    expect(percentileFromSearch(undefined)).toBe("0.9");
    expect(percentileFromSearch("all")).toBe("all");
    expect(percentileFromSearch("p50")).toBe("0.5");
    expect(percentileFromSearch("p75")).toBe("0.75");
    expect(percentileFromSearch("p99")).toBe("0.99");
    expect(percentileToParam("0.9")).toBeUndefined();
    expect(percentileToParam("all")).toBe("all");
    expect(percentileToParam("0.5")).toBe("p50");
    expect(percentileToParam("0.75")).toBe("p75");
    expect(percentileToParam("0.99")).toBe("p99");
  });

  it("preserves sibling keys on partial update and keeps tombstones cleared", () => {
    const start = parseServiceMetricsSearch({
      t: "4h",
      u: "total",
      s: "5xx",
      ares: "60",
      m: "cpu",
    });
    const next = mergeServiceMetricsSearch(start, { a: "avg" });
    // Render's `ares` stays in its URL as `u` does (w22/108); `t` and `m`
    // leave it.
    expect(next).toStrictEqual({
      ...CLEARED_SERVICE_METRICS_SEARCH,
      range: "4h",
      u: "total",
      a: "avg",
      s: "5xx",
      ares: 60,
    });
    const cleared = mergeServiceMetricsSearch(next, {
      u: undefined,
      s: undefined,
    });
    expect(cleared).toStrictEqual({
      ...CLEARED_SERVICE_METRICS_SEARCH,
      range: "4h",
      a: "avg",
      ares: 60,
    });
  });
});

describe("parseDatabaseMetricsSearch (w37/m1007)", () => {
  it("keeps a Postgres's events picker pick and selected event", () => {
    expect(
      parseDatabaseMetricsSearch({
        range: "12h",
        u: "total",
        replica: "east",
        et: "DatabaseRestarted,DatabasePlanChanged",
        event: "2026-12-10T10:00:00Z",
      }),
    ).toMatchObject({
      range: "12h",
      u: "total",
      replica: "east",
      et: "DatabaseRestarted,DatabasePlanChanged",
      event: "2026-12-10T10:00:00Z",
    });
  });

  it("reads an empty et as no key: every type picked", () => {
    expect(parseDatabaseMetricsSearch({ et: "" }).et).toBeUndefined();
  });

  it("is a Postgres's alone: a Key Value's page keeps neither key", () => {
    const search = parseDatastoreMetricsSearch({
      et: "DatabaseRestarted",
      event: "2026-12-10T10:00:00Z",
    });
    expect(search).not.toHaveProperty("et");
    expect(search).not.toHaveProperty("event");
  });
});
