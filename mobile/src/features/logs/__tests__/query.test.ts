import { buildLogQuery, hasLiveTail } from "../query";
import type { LogFilters } from "../types";

describe("log query", () => {
  it("preserves repeatable Render filters", () => {
    const query = buildLogQuery(
      {
        resource: "srv-1",
        types: ["app", "request"],
        statusCode: ["404", "5xx"],
        method: ["GET"],
        text: "timeout & retry",
        limit: 500,
      },
      "tea-a",
    );
    const params = new URLSearchParams(query);
    expect(params.getAll("resource")).toEqual(["srv-1"]);
    expect(params.get("ownerId")).toBe("tea-a");
    expect(params.getAll("type")).toEqual(["app", "request"]);
    expect(params.getAll("statusCode")).toEqual(["404", "5xx"]);
    expect(params.getAll("method")).toEqual(["GET"]);
    expect(params.get("text")).toBe("timeout & retry");
    expect(params.get("limit")).toBe("100");
  });

  it("preserves smaller page sizes and leaves the API default unset", () => {
    expect(
      new URLSearchParams(
        buildLogQuery({ resource: "srv-1", limit: 20 }, "tea-a"),
      ).get("limit"),
    ).toBe("20");
    expect(
      new URLSearchParams(buildLogQuery({ resource: "srv-1" }, "tea-a")).get(
        "limit",
      ),
    ).toBe(null);
  });

  it("sends textMode only when text is present and opted in", () => {
    const withDisplay = new URLSearchParams(
      buildLogQuery(
        {
          resource: "srv-1",
          text: "==> Deploying...",
          textMode: "display",
        },
        "tea-a",
      ),
    );
    expect(withDisplay.get("text")).toBe("==> Deploying...");
    expect(withDisplay.get("textMode")).toBe("display");

    const withoutText = new URLSearchParams(
      buildLogQuery({ resource: "srv-1", textMode: "display" }, "tea-a"),
    );
    expect(withoutText.get("textMode")).toBe(null);

    const withoutMode = new URLSearchParams(
      buildLogQuery({ resource: "srv-1", text: "==> Deploying..." }, "tea-a"),
    );
    expect(withoutMode.get("textMode")).toBe(null);
  });

  it("knows which filters bex-api streams", () => {
    for (const filters of [
      {},
      { types: [] },
      { text: "ready", instance: ["web-abc"], level: ["error"] },
      { types: ["request"], statusCode: ["5xx"], path: ["/x"] },
      { types: ["app", "request"], method: ["GET"] },
      { host: ["a.onbex.co"] },
    ] satisfies Partial<LogFilters>[])
      expect(hasLiveTail({ resource: "srv-1", ...filters })).toBe(true);
    for (const filters of [
      { types: ["predeploy"] },
      { types: ["app"], statusCode: ["500"] },
      { types: ["build"], path: ["/x"] },
    ] satisfies Partial<LogFilters>[])
      expect(hasLiveTail({ resource: "srv-1", ...filters })).toBe(false);
  });
});
