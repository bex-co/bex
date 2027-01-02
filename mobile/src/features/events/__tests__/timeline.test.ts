import { deployVersion, knownEventType, mergeTimeline } from "../timeline";

const deploy = {
  id: "dep-one",
  status: "live",
  createdAt: "2026-01-01T10:00:00Z",
  updatedAt: "2026-01-01T10:03:00Z",
  commitId: null,
  commitMessage: null,
  image: null,
  trigger: null,
  rollbackOf: null,
  failureReason: null,
  failureReasonTemplate: null,
};

describe("supervision timeline", () => {
  it("orders deploys and events newest-first", () => {
    const items = mergeTimeline(
      [deploy],
      [
        {
          id: "evt-one",
          cursor: "cursor-one",
          type: "deploy_started",
          timestamp: "2026-01-01T10:04:00Z",
          details: null,
        },
      ],
    );
    expect(items.map((item) => item.key)).toEqual([
      "event:evt-one",
      "deploy:dep-one",
    ]);
  });

  it("names a deploy by its commit's subject, then the commit, then the image", () => {
    const image = "registry.example/web:v1";
    const commitMessage = "Fix login \n\nIt was blank.";
    expect(
      deployVersion({ ...deploy, image, commitId: "abc", commitMessage }),
    ).toBe("Fix login");
    for (const noSubject of ["", "\nIt was blank."])
      expect(
        deployVersion({
          ...deploy,
          image,
          commitId: "abc",
          commitMessage: noSubject,
        }),
      ).toBe("abc");
    expect(deployVersion({ ...deploy, image })).toBe(image);
    expect(deployVersion(deploy)).toBe(null);
  });

  it("places a deploy at its creation, so the live one is above the one it replaced", () => {
    const at = (id: string, createdAt: string, updatedAt: string) => ({
      ...deploy,
      id,
      createdAt,
      updatedAt,
    });
    const items = mergeTimeline(
      [
        at("new", "2026-01-01T10:00:00Z", "2026-01-01T10:01:00Z"),
        // Deactivated a moment after the new one went live.
        at("old", "2026-01-01T09:00:00Z", "2026-01-01T10:01:01Z"),
      ],
      [],
    );
    expect(items.map((item) => item.key)).toEqual(["deploy:new", "deploy:old"]);
  });

  it("falls back for unknown event vocabulary", () => {
    expect(knownEventType("deploy_started")).toBe(true);
    expect(knownEventType("future_platform_event")).toBe(false);
  });
});
