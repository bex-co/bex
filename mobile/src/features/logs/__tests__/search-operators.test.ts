import fs from "fs";
import {
  isInvalidSearch,
  operatorNames,
  parseSearchOperators,
  searchFields,
  searchFilters,
  type SearchField,
} from "../search-operators";
import { LogApiError } from "../types";

const all = searchFields({ requests: true, instances: true });

describe("log search operators", () => {
  // The dashboard's parser asserts the same table.
  const vectors = JSON.parse(
    fs.readFileSync(
      "../dashboard/src/features/logs/lib/__tests__/log-search-operator-vectors.json",
      "utf8",
    ),
  ) as {
    name: string;
    in: string;
    fields?: SearchField[];
    text: string;
    filters: Partial<Record<SearchField, string>>;
  }[];

  for (const vector of vectors)
    it(`reads ${vector.name}`, () => {
      expect(parseSearchOperators(vector.in, vector.fields)).toEqual({
        text: vector.text,
        filters: vector.filters,
      });
    });

  it("offers the request fields and the instance only where lines have them", () => {
    expect(operatorNames(all)).toBe(
      "level, method, status_code, host, path, instance",
    );
    expect(searchFields({ requests: false, instances: true })).toEqual([
      "level",
      "instance",
    ]);
    expect(searchFields({ requests: false, instances: false })).toEqual([
      "level",
    ]);
  });

  it("sends each operator as its filter and the rest as text", () => {
    expect(
      searchFilters("status_code:/4../ path:/zzz* timeout", "srv-1", all),
    ).toEqual({
      text: "timeout",
      textMode: "display",
      statusCode: ["/4../"],
      path: ["/zzz*"],
    });
    expect(searchFilters("path:/zzz", "srv-1", all)).toEqual({
      path: ["/zzz"],
    });
    expect(searchFilters("path:/zzz", "srv-1", ["level"])).toEqual({
      text: "path:/zzz",
      textMode: "display",
    });
    expect(searchFilters("", "srv-1", all)).toEqual({});
  });

  it("sends an instance's slug as the id it names", () => {
    const sent = (value: string) =>
      searchFilters(`instance:${value}`, "srv-1", all).instance;
    expect(sent("18cfc")).toEqual(["srv-1-18cfc"]);
    // An id goes as typed, and so does a pattern, which bex-api refuses.
    for (const value of ["srv-1-18cfc", "18*", "/18/"])
      expect(sent(value)).toEqual([value]);
  });

  it("tells a refused search from another refusal", () => {
    const refused = (message: string) =>
      isInvalidSearch(new LogApiError("invalid_filter", message, 400));
    expect(
      refused(
        "bad request: invalid path filter: a /…/ value must be an RE2 regular expression (missing closing ])",
      ),
    ).toBe(true);
    expect(refused("invalid instance ID srv-1")).toBe(true);
    expect(refused("invalid instance ID")).toBe(true);
    expect(
      refused(
        "bad request: type: HTTP request logs require the Pro plan or higher; this workspace is on Hobby",
      ),
    ).toBe(false);
  });
});
