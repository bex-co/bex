import { describe, it, expect } from "vitest";
import {
  toChartEventMarkers,
  toDatabaseEventMarkers,
  databaseEventTime,
  clusterMarkers,
  chartEventLabel,
  type ChartEventMarker,
} from "../chart-events";
import en from "@/i18n/resources-en";
import type { ServiceEventView } from "@/features/events/hooks/use-service-events";
import type { DatabaseEventView } from "@/features/metrics/hooks/use-database-events";

const WINDOW_START = "2026-07-17T10:00:00Z";
const WINDOW_END = "2026-07-17T11:00:00Z";

/** English with `{name}` params filled in, as the dashboard's t() renders it. */
const enLabel = (key: string, params?: Record<string, string>) =>
  (en[key as keyof typeof en] ?? key).replace(
    /\{(\w+)\}/g,
    (_, name) => params?.[name] ?? `{${name}}`,
  );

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

  it("orders a build's and a pre-deploy step's events in one second by their fraction (w37/069)", () => {
    // Newest first, as the feed lists them: a step's start read to the
    // microsecond after a build end recorded to the whole second, and a
    // fraction trimmed of its trailing zeros, as Render's are.
    const markers = toChartEventMarkers(
      [
        event({
          id: "pre-started",
          type: "pre_deploy_started",
          timestamp: "2026-07-17T10:20:08.373257Z",
        }),
        event({
          id: "build-ended",
          type: "build_ended",
          timestamp: "2026-07-17T10:20:08.0531Z",
        }),
        event({
          id: "older-build-ended",
          type: "build_ended",
          timestamp: "2026-07-17T10:20:08Z",
        }),
        event({
          id: "build-started",
          type: "build_started",
          timestamp: "2026-07-17T10:19:57.718395Z",
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(markers.map((m) => m.id)).toEqual([
      "build-started",
      "older-build-ended",
      "build-ended",
      "pre-started",
    ]);
  });

  it("marks deploy_started with the neutral start treatment and short commit or image digest", () => {
    const digest = `sha256:9f86d08${"0".repeat(57)}`;
    const markers = toChartEventMarkers(
      [
        event({
          id: "evt-plain",
          type: "deploy_started",
          timestamp: "2026-07-17T10:10:00Z",
        }),
        event({
          id: "evt-commit",
          type: "deploy_started",
          timestamp: "2026-07-17T10:15:00Z",
          details: {
            deployId: "dep-commit",
            commitId: "a1318dbcafe0123",
            image: `ghcr.io/org/app@${digest}`,
          } as ServiceEventView["details"],
        }),
        event({
          id: "evt-digest",
          type: "deploy_started",
          timestamp: "2026-07-17T10:20:00Z",
          details: {
            deployId: "dep-digest",
            image: `ghcr.io/org/app:v1@${digest}`,
          } as ServiceEventView["details"],
        }),
        event({
          id: "evt-tag",
          type: "deploy_started",
          timestamp: "2026-07-17T10:25:00Z",
          details: {
            deployId: "dep-tag",
            image: "nginx:1.27",
          } as ServiceEventView["details"],
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(markers[0]).toMatchObject({
      kind: "start",
      labelKey: "metrics.eventDeployStarted",
    });
    expect(markers[0].labelParams).toBeUndefined();
    // Commit SHA wins over image digest, matching Render's `P`.
    expect(markers[1]).toMatchObject({
      kind: "start",
      labelKey: "metrics.eventDeployStartedFor",
      labelParams: { commit: "a1318db" },
    });
    expect(markers[2]).toMatchObject({
      kind: "start",
      labelKey: "metrics.eventDeployStartedFor",
      labelParams: { commit: "9f86d08" },
    });
    // Tag-only image references carry no digest and fall back to the plain title.
    expect(markers[3]).toMatchObject({
      kind: "start",
      labelKey: "metrics.eventDeployStarted",
    });
    expect(markers[3].labelParams).toBeUndefined();
  });

  it("marks succeeded, failed, and canceled deploy_ended with short commit or image digest", () => {
    const digest = `sha256:9f86d08${"0".repeat(57)}`;
    const [liveCommit, liveDigest, failedCommit, canceledDigest, unknown] =
      toChartEventMarkers(
        [
          event({
            id: "evt-live-commit",
            type: "deploy_ended",
            timestamp: "2026-07-17T10:10:00Z",
            details: {
              deployId: "dep-1",
              deployStatus: "succeeded",
              commitId: "a1318dbcafe0123",
            } as ServiceEventView["details"],
          }),
          event({
            id: "evt-live-digest",
            type: "deploy_ended",
            timestamp: "2026-07-17T10:15:00Z",
            details: {
              deployId: "dep-2",
              deployStatus: "live",
              image: `ghcr.io/org/app@${digest}`,
            } as ServiceEventView["details"],
          }),
          event({
            id: "evt-failed-commit",
            type: "deploy_ended",
            timestamp: "2026-07-17T10:20:00Z",
            details: {
              deployId: "dep-3",
              deployStatus: "failed",
              commitId: "deadbeef1234",
            } as ServiceEventView["details"],
          }),
          event({
            id: "evt-canceled-digest",
            type: "deploy_ended",
            timestamp: "2026-07-17T10:25:00Z",
            details: {
              deployId: "dep-4",
              deployStatus: "canceled",
              image: digest,
            } as ServiceEventView["details"],
          }),
          event({
            id: "evt-unknown",
            type: "deploy_ended",
            timestamp: "2026-07-17T10:30:00Z",
            details: {
              deployId: "dep-5",
              deployStatus: "mystery",
              commitId: "a1318dbcafe0123",
            } as ServiceEventView["details"],
          }),
        ],
        WINDOW_START,
        WINDOW_END,
      );
    expect(liveCommit).toMatchObject({
      kind: "success",
      labelKey: "metrics.eventDeployLiveFor",
      labelParams: { commit: "a1318db" },
      deployId: "dep-1",
    });
    expect(liveDigest).toMatchObject({
      kind: "success",
      labelKey: "metrics.eventDeployLiveFor",
      labelParams: { commit: "9f86d08" },
      deployId: "dep-2",
    });
    expect(failedCommit).toMatchObject({
      kind: "failure",
      icon: "close",
      labelKey: "metrics.eventDeployFailedFor",
      labelParams: { commit: "deadbee" },
      deployId: "dep-3",
    });
    expect(canceledDigest).toMatchObject({
      kind: "info",
      icon: "close",
      labelKey: "metrics.eventDeployCanceledFor",
      labelParams: { commit: "9f86d08" },
      deployId: "dep-4",
    });
    expect(unknown).toMatchObject({
      kind: "info",
      labelKey: "metrics.eventDeployEnded",
      deployId: "dep-5",
    });
    expect(unknown.labelParams).toBeUndefined();
  });

  // w37/m1121: a tag-only image deploy is titled with the digest its image
  // resolved to (`imageSha`), as Render's `P` titles it with `imageSHA`.
  it.each([
    [
      "deploy_started",
      null,
      "metrics.eventDeployStartedFor",
      "Deploy started for 9f86d08",
    ],
    [
      "deploy_ended",
      "live",
      "metrics.eventDeployLiveFor",
      "Deploy live for 9f86d08",
    ],
    [
      "deploy_ended",
      "failed",
      "metrics.eventDeployFailedFor",
      "Deploy failed for 9f86d08",
    ],
    [
      "deploy_ended",
      "canceled",
      "metrics.eventDeployCanceledFor",
      "Deploy canceled for 9f86d08",
    ],
  ] as const)(
    "titles a tag-only image %s %s with its resolved imageSha",
    (type, deployStatus, labelKey, rendered) => {
      const [marker] = toChartEventMarkers(
        [
          event({
            type,
            details: {
              deployId: "dep-tag",
              deployStatus,
              image: "nginx:latest",
              imageSha: "sha256:9f86d081884c7d659a2feaa0c55ad015",
              commitId: null,
            } as ServiceEventView["details"],
          }),
        ],
        WINDOW_START,
        WINDOW_END,
      );
      expect(marker).toMatchObject({
        labelKey,
        labelParams: { commit: "9f86d08" },
        deployId: "dep-tag",
      });
      expect(chartEventLabel(marker, enLabel)).toBe(rendered);
    },
  );

  it("prefers commitId, then imageSha, then the image's own digest for a deploy title", () => {
    const pinned = `sha256:abcdef1${"0".repeat(57)}`;
    const resolved = `sha256:9f86d08${"1".repeat(57)}`;
    const title = (details: Record<string, unknown>) => {
      const [marker] = toChartEventMarkers(
        [
          event({
            type: "deploy_ended",
            details: {
              deployStatus: "live",
              ...details,
            } as ServiceEventView["details"],
          }),
        ],
        WINDOW_START,
        WINDOW_END,
      );
      return [marker.labelKey, marker.labelParams?.commit];
    };
    expect(
      title({
        commitId: "a1318dbcafe0123",
        imageSha: resolved,
        image: `ghcr.io/org/app@${pinned}`,
      }),
    ).toEqual(["metrics.eventDeployLiveFor", "a1318db"]);
    expect(
      title({ imageSha: resolved, image: `ghcr.io/org/app@${pinned}` }),
    ).toEqual(["metrics.eventDeployLiveFor", "9f86d08"]);
    // No resolved digest yet: the image's pinned digest still titles it.
    expect(
      title({ imageSha: null, image: `ghcr.io/org/app@${pinned}` }),
    ).toEqual(["metrics.eventDeployLiveFor", "abcdef1"]);
    // An imageSha without its algorithm is no digest Render's ExternalImageSHA
    // reads, as on the selected deploy's Source row.
    expect(title({ imageSha: "9f86d081884c", image: "nginx:latest" })).toEqual([
      "metrics.eventDeployLive",
      undefined,
    ]);
    expect(title({ imageSha: null, image: "nginx:latest" })).toEqual([
      "metrics.eventDeployLive",
      undefined,
    ]);
    expect(title({ imageSha: "", image: null, commitId: null })).toEqual([
      "metrics.eventDeployLive",
      undefined,
    ]);
  });

  it("marks failed and canceled deploy_ended statuses without commit or digest using plain titles", () => {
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
              image: "nginx:latest",
            } as ServiceEventView["details"],
          }),
        ],
        WINDOW_START,
        WINDOW_END,
      );
      expect(marker.kind).toBe("failure");
      expect(marker.icon).toBe("close");
      expect(marker.labelKey).toBe("metrics.eventDeployFailed");
      expect(marker.labelParams).toBeUndefined();
    }

    const [canceled] = toChartEventMarkers(
      [
        event({
          type: "deploy_ended",
          details: {
            deployStatus: "canceled",
            image: "localhost:5000/app:v1",
          } as ServiceEventView["details"],
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(canceled).toMatchObject({
      kind: "info",
      icon: "close",
      labelKey: "metrics.eventDeployCanceled",
    });
    expect(canceled.labelParams).toBeUndefined();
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

  it("titles autoscaling_started and autoscaling_ended by scale direction (Render `P`)", () => {
    const markers = toChartEventMarkers(
      [
        event({
          id: "evt-scale-up-start",
          type: "autoscaling_started",
          timestamp: "2026-07-17T10:10:00Z",
          details: {
            fromInstances: 1,
            toInstances: 3,
          } as ServiceEventView["details"],
        }),
        event({
          id: "evt-scale-up-end",
          type: "autoscaling_ended",
          timestamp: "2026-07-17T10:15:00Z",
          details: {
            fromCount: 1,
            toCount: 3,
          } as ServiceEventView["details"],
        }),
        event({
          id: "evt-scale-down-start",
          type: "autoscaling_started",
          timestamp: "2026-07-17T10:20:00Z",
          details: {
            fromInstances: 3,
            toInstances: 1,
          } as ServiceEventView["details"],
        }),
        event({
          id: "evt-scale-down-end",
          type: "autoscaling_ended",
          timestamp: "2026-07-17T10:25:00Z",
          details: {
            fromInstances: 3,
            toInstances: 1,
          } as ServiceEventView["details"],
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(markers).toHaveLength(4);
    expect(markers[0]).toMatchObject({
      kind: "start",
      labelKey: "metrics.eventAutoscalingStartingUp",
    });
    expect(markers[0].labelParams).toBeUndefined();
    expect(markers[0].typeLabelKey).toBeUndefined();
    expect(markers[1]).toMatchObject({
      kind: "success",
      labelKey: "metrics.eventAutoscalingScaledUp",
    });
    expect(markers[1].labelParams).toBeUndefined();
    expect(markers[2]).toMatchObject({
      kind: "start",
      labelKey: "metrics.eventAutoscalingStartingDown",
    });
    expect(markers[3]).toMatchObject({
      kind: "success",
      labelKey: "metrics.eventAutoscalingScaledDown",
    });
  });

  it("falls back to plain autoscaling labels when replica counts are absent, partial, or equal", () => {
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
        event({
          id: "evt-end-equal",
          type: "autoscaling_ended",
          timestamp: "2026-07-17T10:30:00Z",
          details: {
            fromInstances: 2,
            toInstances: 2,
          } as ServiceEventView["details"],
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(markers[0]).toMatchObject({
      kind: "start",
      labelKey: "metrics.eventAutoscalingStarted",
    });
    expect(markers[0].labelParams).toBeUndefined();
    expect(markers[0].typeLabelKey).toBeUndefined();

    expect(markers[1]).toMatchObject({
      kind: "success",
      labelKey: "metrics.eventAutoscalingEnded",
    });
    expect(markers[1].labelParams).toBeUndefined();

    expect(markers[2]).toMatchObject({
      kind: "start",
      labelKey: "metrics.eventAutoscalingStartingUp",
    });
    expect(markers[3]).toMatchObject({
      kind: "success",
      labelKey: "metrics.eventAutoscalingEnded",
    });
  });

  // Render's `P` dynamic titles (w37/033): every service event type whose
  // required fields events.graphql already selects.
  it.each([
    [
      "server_failed with instanceId",
      "server_failed",
      { instanceId: "srv-d0cjkelq67qs70c2pugg-abcde" },
      {
        kind: "failure",
        icon: "warning",
        labelKey: "metrics.eventServerFailedFor",
        labelParams: { instance: "abcde" },
        rendered: "Instance failed: abcde",
      },
    ],
    [
      "server_failed without instanceId",
      "server_failed",
      null,
      {
        kind: "failure",
        icon: "warning",
        typeLabelKey: "services.eventsTypeInstanceFailed",
        rendered: "Instance failed",
      },
    ],
    [
      "commit_ignored with commitId",
      "commit_ignored",
      { commitId: "deadbeef1234567890" },
      {
        kind: "info",
        labelKey: "metrics.eventCommitIgnoredFor",
        labelParams: { commit: "deadbee" },
        rendered: "Deploy skipped for deadbee",
      },
    ],
    [
      "commit_ignored without commitId",
      "commit_ignored",
      null,
      {
        kind: "info",
        typeLabelKey: "services.eventsTypeCommitIgnored",
        rendered: "Commit ignored",
      },
    ],
    [
      "maintenance_mode_enabled turned on",
      "maintenance_mode_enabled",
      { maintenanceEnabled: true },
      {
        kind: "info",
        labelKey: "metrics.eventMaintenanceModeEnabled",
        rendered: "Maintenance mode enabled",
      },
    ],
    [
      "maintenance_mode_enabled turned off",
      "maintenance_mode_enabled",
      { maintenanceEnabled: false },
      {
        kind: "info",
        labelKey: "metrics.eventMaintenanceModeDisabled",
        rendered: "Maintenance mode disabled",
      },
    ],
    [
      "maintenance_mode_enabled pre-migration (null)",
      "maintenance_mode_enabled",
      { maintenanceEnabled: null },
      {
        kind: "info",
        typeLabelKey: "services.eventsTypeMaintenanceModeChanged",
        rendered: "Maintenance mode config changed",
      },
    ],
    [
      "autoscaling_config_changed enabled",
      "autoscaling_config_changed",
      { autoscalingMinTo: 1, autoscalingMaxTo: 3 },
      {
        kind: "info",
        labelKey: "metrics.eventAutoscalingChanged",
        rendered: "Autoscaling config changed",
      },
    ],
    [
      "autoscaling_config_changed disabled",
      "autoscaling_config_changed",
      {
        autoscalingMinFrom: 1,
        autoscalingMaxFrom: 3,
        autoscalingMinTo: null,
        autoscalingMaxTo: null,
      },
      {
        kind: "info",
        labelKey: "metrics.eventAutoscalingDisabled",
        rendered: "Autoscaling disabled",
      },
    ],
    [
      "autoscaling_config_changed pre-migration (all bounds null)",
      "autoscaling_config_changed",
      null,
      {
        kind: "info",
        labelKey: "metrics.eventAutoscalingChanged",
        rendered: "Autoscaling config changed",
      },
    ],
    [
      "instance_count_changed",
      "instance_count_changed",
      { fromInstances: 1, toInstances: 3 },
      {
        kind: "info",
        labelKey: "metrics.eventManuallyScaledInstances",
        rendered: "Manually scaled instances",
      },
    ],
    [
      "initial_deploy_hook_ended succeeded",
      "initial_deploy_hook_ended",
      { status: "succeeded" },
      {
        kind: "info",
        labelKey: "metrics.eventInitialDeployHookSucceeded",
        rendered: "Initial deploy hook succeeded",
      },
    ],
    [
      "initial_deploy_hook_ended failed",
      "initial_deploy_hook_ended",
      { status: "failed" },
      {
        kind: "info",
        labelKey: "metrics.eventInitialDeployHookFailed",
        rendered: "Initial deploy hook failed",
      },
    ],
    [
      "initial_deploy_hook_ended canceled",
      "initial_deploy_hook_ended",
      { status: "canceled" },
      {
        kind: "info",
        labelKey: "metrics.eventInitialDeployHookCanceled",
        rendered: "Initial deploy hook canceled",
      },
    ],
    [
      "initial_deploy_hook_ended missing status",
      "initial_deploy_hook_ended",
      null,
      {
        kind: "info",
        typeLabelKey: "services.eventsTypeInitialDeployHookEnded",
        rendered: "Initial deploy hook ended",
      },
    ],
    [
      "initial_deploy_hook_ended unknown status",
      "initial_deploy_hook_ended",
      { status: "toString" },
      {
        kind: "info",
        typeLabelKey: "services.eventsTypeInitialDeployHookEnded",
        rendered: "Initial deploy hook ended",
      },
    ],
  ] as const)(
    "formats Render's dynamic title for %s",
    (_, type, details, expected) => {
      const [marker] = toChartEventMarkers(
        [event({ type, details: details as ServiceEventView["details"] })],
        WINDOW_START,
        WINDOW_END,
      );
      expect(marker.kind).toBe(expected.kind);
      if ("icon" in expected) expect(marker.icon).toBe(expected.icon);
      if ("labelKey" in expected)
        expect(marker.labelKey).toBe(expected.labelKey);
      if ("labelParams" in expected)
        expect(marker.labelParams).toEqual(expected.labelParams);
      else expect(marker.labelParams).toBeUndefined();
      if ("typeLabelKey" in expected)
        expect(marker.typeLabelKey).toBe(expected.typeLabelKey);
      else expect(marker.typeLabelKey).toBeUndefined();

      expect(chartEventLabel(marker, enLabel)).toBe(expected.rendered);
    },
  );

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

  // Render's `P` and `A` (w37/032): a service's suspend/resume markers follow
  // the same actor + viewer rule and icons as a Postgres's.
  const viewer = "viewer@example.com";
  const by = (email: string) => ({
    __typename: "EventUser" as const,
    email,
  });
  it.each([
    [
      "the viewer's suspend",
      "suspender_added",
      { actor: "user", suspendedByUser: by("Viewer@Example.com") },
      "metrics.eventSuspendedByYou",
      "pause",
    ],
    [
      "a teammate's suspend",
      "suspender_added",
      { actor: "user", suspendedByUser: by("teammate@example.com") },
      "metrics.eventSuspendedByTeamMember",
      "pause",
    ],
    [
      "billing's suspend",
      "suspender_added",
      { actor: "billing" },
      "metrics.eventSuspendedByPlatform",
      "pause",
    ],
    [
      "a crash-loop suspend",
      "suspender_added",
      { actor: "stuck_crashlooping" },
      "metrics.eventSuspendedByPlatform",
      "pause",
    ],
    [
      "an admin suspend",
      "suspender_added",
      { actor: "admin" },
      "metrics.eventSuspendedByPlatform",
      "pause",
    ],
    [
      "a user suspend naming nobody",
      "suspender_added",
      { actor: "user" },
      "metrics.eventSuspendedByPlatform",
      "pause",
    ],
    [
      "the viewer's resume",
      "suspender_removed",
      { actor: "user", resumedByUser: by(viewer) },
      "metrics.eventResumedByYou",
      "resume",
    ],
    [
      "a teammate's resume",
      "suspender_removed",
      { actor: "user", resumedByUser: by("teammate@example.com") },
      "metrics.eventResumedByTeamMember",
      "resume",
    ],
    [
      "billing lifting its suspension",
      "suspender_removed",
      { actor: "billing" },
      "metrics.eventResumedByPlatform",
      "allowed",
    ],
    [
      "a crash-loop suspension lifted",
      "suspender_removed",
      { actor: "stuck_crashlooping", resumedByUser: by(viewer) },
      "metrics.eventResumedByPlatform",
      "resume",
    ],
  ] as const)("titles %s for a service", (_, type, details, labelKey, icon) => {
    const [marker] = toChartEventMarkers(
      [event({ type, details: details as ServiceEventView["details"] })],
      WINDOW_START,
      WINDOW_END,
      viewer,
    );
    expect({
      kind: marker.kind,
      labelKey: marker.labelKey,
      icon: marker.icon,
      typeLabelKey: marker.typeLabelKey,
      fallbackLabel: marker.fallbackLabel,
    }).toEqual({
      kind: "info",
      labelKey,
      icon,
      typeLabelKey: undefined,
      fallbackLabel: undefined,
    });
  });

  it("reads a teammate's suspend for a service when no viewer is known", () => {
    const [marker] = toChartEventMarkers(
      [
        event({
          type: "suspender_added",
          details: {
            actor: "user",
            suspendedByUser: by(viewer),
          } as ServiceEventView["details"],
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(marker).toMatchObject({
      kind: "info",
      labelKey: "metrics.eventSuspendedByTeamMember",
      icon: "pause",
    });
  });

  it("gives service_resumed Render's resume icon while keeping its catalog label", () => {
    const [resumed, suspended] = toChartEventMarkers(
      [
        event({
          id: "evt-resumed",
          type: "service_resumed",
          timestamp: "2026-07-17T10:15:00Z",
        }),
        event({
          id: "evt-suspended",
          type: "service_suspended",
          timestamp: "2026-07-17T10:20:00Z",
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(resumed).toMatchObject({
      kind: "info",
      icon: "resume",
      typeLabelKey: "services.eventsTypeServiceResumed",
    });
    expect(suspended).toMatchObject({
      kind: "info",
      typeLabelKey: "services.eventsTypeServiceSuspended",
    });
    expect(suspended.icon).toBeUndefined();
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

  it("marks server_failed as failure warning and server_available as success check", () => {
    const markers = toChartEventMarkers(
      [
        event({
          id: "evt-fail",
          type: "server_failed",
          timestamp: "2026-07-17T10:15:00Z",
        }),
        event({
          id: "evt-ok",
          type: "server_available",
          timestamp: "2026-07-17T10:20:00Z",
        }),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(markers[0]).toMatchObject({
      kind: "failure",
      icon: "warning",
      typeLabelKey: "services.eventsTypeInstanceFailed",
    });
    expect(markers[1]).toMatchObject({
      kind: "success",
      icon: "check",
      typeLabelKey: "services.eventsTypeServiceRecovered",
    });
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

// w37/m969: a Postgres's markers read Render's title and badge status for
// each type (docs/render-artifacts/metrics-page.md, Postgres event markers).
describe("toDatabaseEventMarkers", () => {
  function dbEvent(
    type: string,
    details: Partial<NonNullable<DatabaseEventView["details"]>> = {},
    timestamp = "2026-07-17T10:30:00Z",
  ): DatabaseEventView {
    return {
      __typename: "ServiceEvent",
      id: `evt-${type}`,
      type,
      timestamp,
      details: {
        __typename: "ServiceEventDetails",
        coverageEnd: null,
        enabled: null,
        leaderId: null,
        message: null,
        oom: null,
        reasonCode: null,
        planFrom: null,
        planTo: null,
        user: null,
        system: null,
        runtimeInSeconds: null,
        backupFailureReason: null,
        sourceDatabaseId: null,
        targetTime: null,
        actor: null,
        suspendedByUser: null,
        resumedByUser: null,
        ...details,
      },
    };
  }
  const look = (
    event: DatabaseEventView,
    viewerEmail: string | null = null,
  ) => {
    const [marker] = toDatabaseEventMarkers(
      [event],
      WINDOW_START,
      WINDOW_END,
      viewerEmail,
    );
    return {
      kind: marker.kind,
      labelKey: marker.labelKey,
      icon: marker.icon,
      fallbackLabel: marker.fallbackLabel,
    };
  };

  // Render's success, outlined, critical and neutral, by type.
  it.each([
    [
      "postgres_available",
      "success",
      "metrics.eventDatabaseAvailable",
      "check",
    ],
    [
      "postgres_restore_succeeded",
      "success",
      "metrics.eventDatabaseRestored",
      "check",
    ],
    [
      "postgres_upgrade_succeeded",
      "success",
      "metrics.eventDatabaseUpgradeSucceeded",
      "check",
    ],
    [
      "postgres_backup_completed",
      "success",
      "metrics.eventDatabaseBackupCompleted",
      "check",
    ],
    [
      "postgres_pitr_checkpoint_completed",
      "success",
      "metrics.eventDatabasePitrCheckpointCompleted",
      "check",
    ],
    [
      "postgres_upgrade_started",
      "start",
      "metrics.eventDatabaseUpgradeStarted",
      "info",
    ],
    [
      "postgres_backup_started",
      "start",
      "metrics.eventDatabaseBackupStarted",
      "info",
    ],
    [
      "postgres_pitr_checkpoint_started",
      "start",
      "metrics.eventDatabasePitrCheckpointStarted",
      "info",
    ],
    [
      "postgres_unavailable",
      "failure",
      "metrics.eventDatabaseUnavailable",
      "warning",
    ],
    [
      "postgres_wal_archive_failed",
      "failure",
      "metrics.eventDatabaseWalArchiveFailed",
      "warning",
    ],
    [
      "postgres_restore_failed",
      "failure",
      "metrics.eventDatabaseRestoreFailed",
      "close",
    ],
    [
      "postgres_upgrade_failed",
      "failure",
      "metrics.eventDatabaseUpgradeFailed",
      "close",
    ],
    [
      "postgres_backup_failed",
      "failure",
      "metrics.eventDatabaseBackupFailed",
      "close",
    ],
    [
      "postgres_pitr_checkpoint_failed",
      "failure",
      "metrics.eventDatabasePitrCheckpointFailed",
      "close",
    ],
    ["postgres_created", "info", "metrics.eventDatabaseCreated", undefined],
    ["postgres_restarted", "info", "metrics.eventDatabaseRestarted", undefined],
    [
      "postgres_ha_status_changed",
      "info",
      "metrics.eventDatabaseHaStatusChanged",
      undefined,
    ],
    [
      "postgres_read_replicas_changed",
      "info",
      "metrics.eventDatabaseReadReplicasChanged",
      undefined,
    ],
    [
      "postgres_read_replica_stale",
      "info",
      "metrics.eventDatabaseReadReplicaStale",
      undefined,
    ],
    ["plan_changed", "info", "metrics.eventDatabasePlanChanged", undefined],
    [
      "postgres_disk_size_changed",
      "info",
      "metrics.eventDatabaseDiskSizeChanged",
      undefined,
    ],
    [
      "postgres_credentials_created",
      "info",
      "metrics.eventDatabaseCredentialsCreated",
      undefined,
    ],
    [
      "postgres_credentials_deleted",
      "info",
      "metrics.eventDatabaseCredentialsDeleted",
      undefined,
    ],
  ] as const)(
    "marks %s as Render's %s with its title",
    (type, kind, labelKey, icon) => {
      expect(look(dbEvent(type))).toEqual({
        kind,
        labelKey,
        icon,
        fallbackLabel: undefined,
      });
    },
  );

  it("titles an outage out of memory apart, as Render's OOM variant", () => {
    expect(look(dbEvent("postgres_unavailable", { oom: true }))).toMatchObject({
      kind: "failure",
      labelKey: "metrics.eventDatabaseUnavailableOom",
    });
    expect(
      look(dbEvent("postgres_unavailable", { reasonCode: "oom_killed" })),
    ).toMatchObject({
      kind: "failure",
      labelKey: "metrics.eventDatabaseUnavailableOom",
    });
  });

  it("reads a failover with its new leader as completed, without one as started", () => {
    expect(
      look(
        dbEvent("postgres_cluster_leader_changed", { leaderId: "dpg-abc-2" }),
      ),
    ).toEqual({
      kind: "success",
      labelKey: "metrics.eventDatabaseFailoverCompleted",
      icon: "info",
      fallbackLabel: undefined,
    });
    expect(look(dbEvent("postgres_cluster_leader_changed"))).toMatchObject({
      kind: "start",
      labelKey: "metrics.eventDatabaseFailoverStarted",
    });
  });

  it("titles the HA change by its message when it has one", () => {
    expect(
      look(dbEvent("postgres_ha_status_changed", { message: "HA enabled" })),
    ).toMatchObject({
      labelKey: "metrics.eventDatabaseHaStatusChanged",
      fallbackLabel: "HA enabled",
    });
  });

  it.each([
    [
      "postgres_connection_pool_enabled_changed",
      true,
      "metrics.eventDatabaseConnectionPoolEnabled",
    ],
    [
      "postgres_connection_pool_enabled_changed",
      false,
      "metrics.eventDatabaseConnectionPoolDisabled",
    ],
    [
      "postgres_connection_pool_enabled_changed",
      null,
      "metrics.eventDatabaseConnectionPoolToggled",
    ],
    [
      "postgres_disk_autoscaling_enabled_changed",
      true,
      "metrics.eventDatabaseDiskAutoscalingEnabled",
    ],
    [
      "postgres_disk_autoscaling_enabled_changed",
      false,
      "metrics.eventDatabaseDiskAutoscalingDisabled",
    ],
    [
      "postgres_disk_autoscaling_enabled_changed",
      null,
      "metrics.eventDatabaseDiskAutoscalingChanged",
    ],
  ] as const)(
    "titles %s set to %s by the way it turned",
    (type, enabled, labelKey) => {
      expect(look(dbEvent(type, { enabled }))).toEqual({
        kind: "info",
        labelKey,
        icon: undefined,
        fallbackLabel: undefined,
      });
    },
  );

  // Render's `P` (w37/m1013): the owner's suspend or resume reads by you or
  // by team member against the viewer, any other actor, or a person-less
  // user one, by the platform; Render's icon switch pauses a suspend and
  // resumes a resume, a billing suspension's end with its allowed icon.
  const viewer = "viewer@example.com";
  const by = (email: string) => ({
    __typename: "EventUser" as const,
    email,
  });
  it.each([
    [
      "the viewer's suspend",
      "suspender_added",
      { actor: "user", suspendedByUser: by("Viewer@Example.com") },
      "metrics.eventSuspendedByYou",
      "pause",
    ],
    [
      "a teammate's suspend",
      "suspender_added",
      { actor: "user", suspendedByUser: by("teammate@example.com") },
      "metrics.eventSuspendedByTeamMember",
      "pause",
    ],
    [
      "billing's suspend",
      "suspender_added",
      { actor: "billing" },
      "metrics.eventSuspendedByPlatform",
      "pause",
    ],
    [
      "a storage-full suspend",
      "suspender_added",
      { actor: "admin" },
      "metrics.eventSuspendedByPlatform",
      "pause",
    ],
    [
      "a user suspend naming nobody",
      "suspender_added",
      { actor: "user" },
      "metrics.eventSuspendedByPlatform",
      "pause",
    ],
    [
      "the viewer's resume",
      "suspender_removed",
      { actor: "user", resumedByUser: by(viewer) },
      "metrics.eventResumedByYou",
      "resume",
    ],
    [
      "a teammate's resume",
      "suspender_removed",
      { actor: "user", resumedByUser: by("teammate@example.com") },
      "metrics.eventResumedByTeamMember",
      "resume",
    ],
    [
      "billing lifting its suspension",
      "suspender_removed",
      { actor: "billing" },
      "metrics.eventResumedByPlatform",
      "allowed",
    ],
    [
      "a person lifting another actor's suspension",
      "suspender_removed",
      { actor: "admin", resumedByUser: by(viewer) },
      "metrics.eventResumedByPlatform",
      "resume",
    ],
  ] as const)("titles %s", (_, type, details, labelKey, icon) => {
    expect(look(dbEvent(type, details), viewer)).toEqual({
      kind: "info",
      labelKey,
      icon,
      fallbackLabel: undefined,
    });
  });

  it("reads a teammate's suspend for a viewer it does not know", () => {
    expect(
      look(
        dbEvent("suspender_added", {
          actor: "user",
          suspendedByUser: by(viewer),
        }),
      ).labelKey,
    ).toBe("metrics.eventSuspendedByTeamMember");
  });

  it("humanizes a type it has no title for", () => {
    expect(look(dbEvent("postgres_something_new"))).toMatchObject({
      kind: "info",
      labelKey: "metrics.eventDatabaseChanged",
      fallbackLabel: "postgres something new",
    });
  });

  it("places a WAL archive failure at its coverage end when recorded, else at its timestamp", () => {
    const withCoverage = dbEvent(
      "postgres_wal_archive_failed",
      { coverageEnd: "2026-07-17T10:15:00Z" },
      "2026-07-17T10:50:00Z",
    );
    const withoutCoverage = {
      ...dbEvent("postgres_wal_archive_failed", {}, "2026-07-17T10:35:00Z"),
      id: "evt-wal-no-coverage",
    };
    const coverageBeforeWindow = {
      ...dbEvent(
        "postgres_wal_archive_failed",
        { coverageEnd: "2026-07-17T09:50:00Z" },
        "2026-07-17T10:10:00Z",
      ),
      id: "evt-wal-before-window",
    };

    expect(databaseEventTime(withCoverage)).toBe("2026-07-17T10:15:00Z");
    expect(databaseEventTime(withoutCoverage)).toBe("2026-07-17T10:35:00Z");

    const markers = toDatabaseEventMarkers(
      [
        dbEvent("postgres_restarted", {}, "2026-07-17T10:45:00Z"),
        withCoverage,
        withoutCoverage,
        coverageBeforeWindow,
        dbEvent("postgres_available", {}, "2026-07-17T09:59:00Z"),
        dbEvent("postgres_created", {}, "not a time"),
      ],
      WINDOW_START,
      WINDOW_END,
    );
    expect(markers.map((m) => [m.id, m.time])).toEqual([
      ["evt-postgres_wal_archive_failed", Date.parse("2026-07-17T10:15:00Z")],
      ["evt-wal-no-coverage", Date.parse("2026-07-17T10:35:00Z")],
      ["evt-postgres_restarted", Date.parse("2026-07-17T10:45:00Z")],
    ]);
  });
});
