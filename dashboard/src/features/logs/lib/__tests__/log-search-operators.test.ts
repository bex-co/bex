import { describe, expect, it } from "vitest";
import {
  hostExample,
  parseSearchOperators,
  SEARCH_FIELD_NAMES,
  searchFields,
} from "@/features/logs/lib/log-search-operators";
import type { StructuredFilterKey } from "@/features/logs/types";
import { readRepoVectors } from "@/test/repo-vectors";

// w4/538: Render's log search field operators (render.com/docs/logging). The
// mobile app reads the same ones and asserts the same table
// (mobile/src/features/logs/search-operators.ts, w42-routine/048).
describe("parseSearchOperators", () => {
  const vectors = readRepoVectors<{
    name: string;
    in: string;
    fields?: StructuredFilterKey[];
    text: string;
    filters: Partial<Record<StructuredFilterKey, string>>;
  }>(
    "dashboard/src/features/logs/lib/__tests__/log-search-operator-vectors.json",
  );

  it.each(vectors.map((v) => [v.name, v] as const))("%s", (_, v) => {
    expect(parseSearchOperators(v.in, v.fields)).toEqual({
      text: v.text,
      filters: v.filters,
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
