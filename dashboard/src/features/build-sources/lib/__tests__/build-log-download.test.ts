import { describe, expect, it } from "vitest";
import { buildLogDownload } from "../build-log-download";

// w4/m885: a Build Source build's Download logs, as Render's build drawer
// (ArtifactDrawer) builds it: a minute before the build was created to two
// hours after, this build's lines alone.

const build = {
  id: "bld-1",
  status: "succeeded",
  createdAt: "2026-12-09T14:30:00.000Z",
  commitId: "abc1234def5678",
  buildFinishedAt: "2026-12-09T14:35:00.000Z",
};

describe("buildLogDownload", () => {
  it("reads Render's two hours of this build's lines into <source>-build-<commit>-<created>.log", () => {
    expect(
      buildLogDownload({
        buildSourceId: "bds-1",
        buildSourceName: "API Images",
        build,
      }),
    ).toEqual({
      retentionResource: "bds-1",
      start: "2026-12-09T14:29:00.000Z",
      end: "2026-12-09T16:30:00.000Z",
      fileName: "api-images-build-abc1234-2026-12-09-1430.log",
      legs: [{ resource: "bds-1", type: "build", build: ["bld-1"] }],
    });
  });

  it("reads on to now while the build runs", () => {
    expect(
      buildLogDownload({
        buildSourceId: "bds-1",
        buildSourceName: "api",
        build: { ...build, status: "in_progress", buildFinishedAt: null },
      })?.end,
    ).toBeNull();
  });

  it("reads past the two hours to a minute after a build whose log ends later", () => {
    expect(
      buildLogDownload({
        buildSourceId: "bds-1",
        buildSourceName: "api",
        build: { ...build, buildFinishedAt: "2026-12-09T17:00:00.000Z" },
      })?.end,
    ).toBe("2026-12-09T17:01:00.000Z");
  });

  it("offers nothing until the build's creation is known", () => {
    expect(
      buildLogDownload({
        buildSourceId: "bds-1",
        buildSourceName: "api",
        build: { ...build, createdAt: null },
      }),
    ).toBeUndefined();
  });
});
