import { knownEventType, mergeTimeline } from "../timeline";

describe("supervision timeline", () => {
  it("orders deploys and events newest-first", () => {
    const items = mergeTimeline(
      [
        {
          id: "dep-one",
          status: "live",
          createdAt: "2026-01-01T10:00:00Z",
          updatedAt: "2026-01-01T10:03:00Z",
          commitId: null,
          commitMessage: null,
          image: null,
          trigger: null,
        },
      ],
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

  it("places a deploy at its creation, so the live one is above the one it replaced", () => {
    const deploy = (id: string, createdAt: string, updatedAt: string) => ({
      id,
      status: "live",
      createdAt,
      updatedAt,
      commitId: null,
      commitMessage: null,
      image: null,
      trigger: null,
    });
    const items = mergeTimeline(
      [
        deploy("new", "2026-01-01T10:00:00Z", "2026-01-01T10:01:00Z"),
        // Deactivated a moment after the new one went live.
        deploy("old", "2026-01-01T09:00:00Z", "2026-01-01T10:01:01Z"),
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
