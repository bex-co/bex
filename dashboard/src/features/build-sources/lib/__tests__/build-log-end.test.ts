import { describe, expect, it } from "vitest";
import { buildLogEnd } from "../build-status";

// w32/123: a Build Source build canceled while it ran can print after the
// cancel, and bex-api holds `==> Build canceled` after that line, looking up
// to a minute past the cancel. The build's page reads that far.
describe("buildLogEnd", () => {
  const buildFinishedAt = "2026-12-01T09:28:05.310329Z";

  it("reads a canceled build a minute past the cancel", () => {
    expect(buildLogEnd({ status: "canceled", buildFinishedAt })).toBe(
      "2026-12-01T09:29:05.312Z",
    );
  });

  it("ends any other finished build at its finish", () => {
    for (const status of ["succeeded", "failed"]) {
      expect(buildLogEnd({ status, buildFinishedAt })).toBe(buildFinishedAt);
    }
  });

  it("is open while the build has no finish", () => {
    expect(
      buildLogEnd({ status: "canceled", buildFinishedAt: null }),
    ).toBeUndefined();
  });

  it("keeps a finish it cannot read", () => {
    expect(
      buildLogEnd({ status: "canceled", buildFinishedAt: "not a time" }),
    ).toBe("not a time");
  });
});
