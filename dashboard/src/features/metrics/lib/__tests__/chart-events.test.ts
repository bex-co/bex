import { describe, it, expect } from "vitest";
import {
  toChartEventMarkers,
  clusterMarkers,
  type ChartEventMarker,
} from "../chart-events";
import type { ServiceEventView } from "@/features/events/hooks/use-service-events";

const WINDOW_START = "2026-07-17T10:00:00Z";
const WINDOW_END = "2026-07-17T11:00:00Z";

function event(overrides: Partial<ServiceEventView>): ServiceEventView {
  return {
    id: "evt-1",
    type: "deploy_started",
    timestamp: "2026-07-17T10:30:00Z",
    cursor: null,
    details: null,
    ...overrides,
  } as ServiceEventView;
}

describe("toChartEventMarkers", () => {
  it("keeps only events inside the window, sorted by time", () => {
    const markers = toChartEventMarkers(
      [
        event({ id: "evt-late", timestamp: "2026-07-17T10:45:00Z" }),
        event({ id: "evt-early", timestamp: "2026-07-17T10:15:00Z" }),
        event({ id: "evt-before", timestamp: "2026-07-17T09:59:00Z" }),
        event({ id: "evt-after", timestamp: "2026-07-17T11:01:00Z" }),
        event({ id: "evt-unstamped", timestamp: null }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(markers.map((m) => m.id)).toEqual(["evt-early", "evt-late"]);
  });

  it("marks deploy_started with the neutral start treatment", () => {
    const [marker] = toChartEventMarkers(
      [event({ type: "deploy_started" })],
      WINDOW_START,
      WINDOW_END,
    );
    expect(marker.kind).toBe("start");
    expect(marker.labelKey).toBe("metrics.eventDeployStarted");
  });

  it("marks a succeeded deploy_ended green with the commit short id", () => {
    const [marker] = toChartEventMarkers(
      [
        event({
          type: "deploy_ended",
          details: {
            deployId: "dep-1",
            deployStatus: "succeeded",
            commitId: "a1318dbcafe0123",
          } as ServiceEventView["details"],
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(marker.kind).toBe("success");
    expect(marker.labelKey).toBe("metrics.eventDeployLiveFor");
    expect(marker.labelParams).toEqual({ commit: "a1318db" });
    expect(marker.deployId).toBe("dep-1");
  });

  it("marks failed deploy_ended statuses as failures", () => {
    // "failed" is the wire enum (store.RenderDeployStatus); the raw internal
    // statuses are accepted defensively.
    for (const status of [
      "failed",
      "build_failed",
      "pre_deploy_failed",
      "update_failed",
    ]) {
      const [marker] = toChartEventMarkers(
        [
          event({
            type: "deploy_ended",
            details: {
              deployStatus: status,
            } as ServiceEventView["details"],
          }),
        ],
        WINDOW_START,
        WINDOW_END,
      );
      expect(marker.kind).toBe("failure");
      expect(marker.labelKey).toBe("metrics.eventDeployFailed");
    }
  });

  it("maps lifecycle events to the neutral info treatment", () => {
    const [marker] = toChartEventMarkers(
      [event({ type: "server_restarted" })],
      WINDOW_START,
      WINDOW_END,
    );
    expect(marker.kind).toBe("info");
    expect(marker.labelKey).toBe("metrics.eventServerRestarted");
  });

  it("marks autoscaling_started as start and autoscaling_ended as success with from→to counts", () => {
    const markers = toChartEventMarkers(
      [
        event({
          id: "evt-scale-start",
          type: "autoscaling_started",
          timestamp: "2026-07-17T10:15:00Z",
          details: {
            fromInstances: 1,
            toInstances: 3,
          } as ServiceEventView["details"],
        }),
        event({
          id: "evt-scale-end",
          type: "autoscaling_ended",
          timestamp: "2026-07-17T10:20:00Z",
          details: {
            fromCount: 1,
            toCount: 3,
          } as ServiceEventView["details"],
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(markers).toHaveLength(2);
    expect(markers[0].kind).toBe("start");
    expect(markers[0].labelKey).toBe("metrics.eventAutoscalingStartedRange");
    expect(markers[0].labelParams).toEqual({ from: "1", to: "3" });
    expect(markers[0].typeLabelKey).toBeUndefined();
    expect(markers[1].kind).toBe("success");
    expect(markers[1].labelKey).toBe("metrics.eventAutoscalingEndedRange");
    expect(markers[1].labelParams).toEqual({ from: "1", to: "3" });
    expect(markers[1].typeLabelKey).toBeUndefined();
  });

  it("falls back to plain autoscaling labels when replica counts are absent or partial", () => {
    const markers = toChartEventMarkers(
      [
        event({
          id: "evt-start-plain",
          type: "autoscaling_started",
          timestamp: "2026-07-17T10:15:00Z",
        }),
        event({
          id: "evt-end-partial",
          type: "autoscaling_ended",
          timestamp: "2026-07-17T10:20:00Z",
          details: {
            fromCount: 2,
            toCount: null,
          } as ServiceEventView["details"],
        }),
        event({
          id: "evt-start-zero",
          type: "autoscaling_started",
          timestamp: "2026-07-17T10:25:00Z",
          details: {
            fromCount: 0,
            toCount: 1,
          } as ServiceEventView["details"],
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(markers[0].kind).toBe("start");
    expect(markers[0].labelKey).toBe("metrics.eventAutoscalingStarted");
    expect(markers[0].labelParams).toBeUndefined();
    expect(markers[0].typeLabelKey).toBeUndefined();

    expect(markers[1].kind).toBe("success");
    expect(markers[1].labelKey).toBe("metrics.eventAutoscalingEnded");
    expect(markers[1].labelParams).toBeUndefined();
    expect(markers[1].typeLabelKey).toBeUndefined();

    expect(markers[2].kind).toBe("start");
    expect(markers[2].labelKey).toBe("metrics.eventAutoscalingStartedRange");
    expect(markers[2].labelParams).toEqual({ from: "0", to: "1" });
  });

  it("falls back to a humanized type for unknown events", () => {
    const [marker] = toChartEventMarkers(
      [event({ type: "image_updated" })],
      WINDOW_START,
      WINDOW_END,
    );
    expect(marker.kind).toBe("info");
    expect(marker.labelKey).toBe("metrics.eventsChanged");
    expect(marker.fallbackLabel).toBe("image updated");
  });
});

describe("catalogued event types (w21/017)", () => {
  it("names a catalogued type by its Events-tab label key", () => {
    const [marker] = toChartEventMarkers(
      [event({ type: "commit_ignored" })],
      WINDOW_START,
      WINDOW_END,
    );
    expect(marker.typeLabelKey).toBe("services.eventsTypeCommitIgnored");
  });

  it("keeps the dedicated wording of the explicit cases", () => {
    const [marker] = toChartEventMarkers(
      [event({ type: "server_restarted" })],
      WINDOW_START,
      WINDOW_END,
    );
    expect(marker.labelKey).toBe("metrics.eventServerRestarted");
    expect(marker.typeLabelKey).toBeUndefined();
  });

  it("marks zero_downtime_redeploy_started as start and _ended as success with catalog labels", () => {
    const markers = toChartEventMarkers(
      [
        event({
          id: "evt-1",
          type: "zero_downtime_redeploy_started",
          timestamp: "2026-07-17T10:15:00Z",
        }),
        event({
          id: "evt-2",
          type: "zero_downtime_redeploy_ended",
          timestamp: "2026-07-17T10:16:00Z",
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(markers).toHaveLength(2);
    expect(markers[0].kind).toBe("start");
    expect(markers[0].typeLabelKey).toBe(
      "services.eventsTypeZeroDowntimeRedeployStarted",
    );
    expect(markers[1].kind).toBe("success");
    expect(markers[1].typeLabelKey).toBe(
      "services.eventsTypeZeroDowntimeRedeployEnded",
    );
  });

  it("marks artifact_fetch_failed as failure and artifact_source_changed as info with catalog labels", () => {
    const markers = toChartEventMarkers(
      [
        event({
          id: "evt-1",
          type: "artifact_source_changed",
          timestamp: "2026-07-17T10:15:00Z",
        }),
        event({
          id: "evt-2",
          type: "artifact_fetch_failed",
          timestamp: "2026-07-17T10:16:00Z",
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(markers).toHaveLength(2);
    expect(markers[0].kind).toBe("info");
    expect(markers[0].typeLabelKey).toBe(
      "services.eventsTypeArtifactSourceChanged",
    );
    expect(markers[1].kind).toBe("failure");
    expect(markers[1].typeLabelKey).toBe(
      "services.eventsTypeArtifactFetchFailed",
    );
  });
});

describe("clusterMarkers", () => {
  const T0 = Date.parse("2026-07-17T10:00:00Z");
  // A 0..600 mapping over one hour: 1 minute = 10 viewBox units.
  const xForT = (t: number) => ((t - T0) / 3_600_000) * 600;

  function marker(id: string, minutes: number): ChartEventMarker {
    return {
      id,
      time: T0 + minutes * 60_000,
      kind: "info",
      labelKey: "metrics.eventsChanged",
    };
  }

  it("collapses markers within the overlap threshold into one cluster", () => {
    const clusters = clusterMarkers(
      [marker("a", 10), marker("b", 11), marker("c", 40)],
      xForT,
      0,
      600,
    );
    expect(clusters).toHaveLength(2);
    expect(clusters[0].markers.map((m) => m.id)).toEqual(["a", "b"]);
    // The cluster sits between its members.
    expect(clusters[0].x).toBeCloseTo(105);
    expect(clusters[1].markers.map((m) => m.id)).toEqual(["c"]);
  });

  it("keeps markers apart when they don't overlap", () => {
    const clusters = clusterMarkers(
      [marker("a", 10), marker("b", 20)],
      xForT,
      0,
      600,
    );
    expect(clusters).toHaveLength(2);
  });

  it("clamps out-of-domain markers to the plot edges", () => {
    const clusters = clusterMarkers(
      [marker("before", -30), marker("after", 90)],
      xForT,
      44,
      592,
    );
    expect(clusters.map((c) => c.x)).toEqual([44, 592]);
  });
});
