import { describe, expect, it } from "vitest";
import {
  hostExample,
  parseSearchOperators,
  SEARCH_FIELD_NAMES,
  searchFields,
} from "@/features/logs/lib/log-search-operators";

// w4/538: Render's log search field operators (render.com/docs/logging).
describe("parseSearchOperators", () => {
  it("lifts each documented operator into its filter", () => {
    expect(
      parseSearchOperators(
        "level:error instance:web-1 method:/(GET|POST)/ status_code:/4../ host:a.onbex.co path:api/resource/*/sub",
      ),
    ).toEqual({
      text: "",
      filters: {
        level: "error",
        instance: "web-1",
        method: "/(GET|POST)/",
        statusCode: "/4../",
        host: "a.onbex.co",
        path: "api/resource/*/sub",
      },
    });
  });

  it("keeps free text, unknown names and empty values as text", () => {
    expect(
      parseSearchOperators("  boom  color:red  level:  STATUS_CODE:500 "),
    ).toEqual({
      text: "boom  color:red  level:",
      filters: { statusCode: "500" },
    });
    expect(parseSearchOperators("plain words")).toEqual({
      text: "plain words",
      filters: {},
    });
  });

  it("keeps literal whitespace and regex terms intact", () => {
    const text = "  method:GET  200  ";
    expect(parseSearchOperators(text, ["level"])).toEqual({
      text,
      filters: {},
    });
    expect(parseSearchOperators("level:info /foo  level:error bar/")).toEqual({
      text: "/foo  level:error bar/",
      filters: { level: "info" },
    });
  });

  // w4/824: a datastore's box lifts only the fields its read takes.
  it("keeps an operator outside the explorer's fields as text", () => {
    expect(
      parseSearchOperators("level:warning BGSAVE status_code:500", ["level"]),
    ).toEqual({
      text: "BGSAVE status_code:500",
      filters: { level: "warning" },
    });
  });
});

// Render's per-type fields (`log-filters-*.js`, w4/m887): application lines
// carry a level and an instance; request lines add method, status code, host
// and path. "Add a filter" lists them in Render's order.
describe("searchFields", () => {
  it("lists Render's fields per log type, in its order", () => {
    expect(searchFields(true)).toEqual([
      "level",
      "method",
      "statusCode",
      "host",
      "path",
      "instance",
    ]);
    expect(searchFields(false)).toEqual(["level", "instance"]);
  });

  // w4/824: Render's `shouldDisplayInstanceId: false` (a Postgres, a Key
  // Value, a sandbox) drops `instance:` from either type.
  it("offers no instance: where the lines name none", () => {
    expect(searchFields(false, { instances: false })).toEqual(["level"]);
    expect(searchFields(true, { instances: false })).toEqual([
      "level",
      "method",
      "statusCode",
      "host",
      "path",
    ]);
  });

  it("parses every field it offers back from its name", () => {
    for (const key of searchFields(true)) {
      expect(parseSearchOperators(`${SEARCH_FIELD_NAMES[key]}:x`)).toEqual({
        text: "",
        filters: { [key]: "x" },
      });
    }
  });
});

// w4/817: Render's formatLabelValue for the host field's example.
describe("hostExample", () => {
  it("leaves Render's [domain name] example in place with no domains", () => {
    expect(hostExample(undefined)).toBeUndefined();
    expect(hostExample([])).toBeUndefined();
  });

  it("names the first domain while there are one or two", () => {
    expect(hostExample(["web.onbex.co"])).toBe("web.onbex.co");
    expect(hostExample(["web.onbex.co", "api.example.com"])).toBe(
      "web.onbex.co",
    );
  });

  it("names the first two and '...' past two", () => {
    expect(
      hostExample(["web.onbex.co", "example.com", "www.example.com"]),
    ).toBe("web.onbex.co, example.com, ...");
  });
});
