import { describe, expect, it } from "vitest";
import { parseLogSearch } from "@/features/logs/lib/log-search";
import {
  instancesFromSearch,
  parseServiceMetricsSearch,
} from "@/features/metrics/lib/metrics-search";
import {
  debuggableFailedInstance,
  instanceFailureDebugTargets,
} from "../instance-debug-links";

describe("debuggableFailedInstance", () => {
  it("returns the instance id for a server_failed event naming an instance", () => {
    expect(
      debuggableFailedInstance("server_failed", "srv-web-abc12", "srv-web"),
    ).toBe("srv-web-abc12");
  });

  it("returns null for whole-service failures (absent id or equal to serviceId)", () => {
    expect(debuggableFailedInstance("server_failed", null, "srv-web")).toBeNull();
    expect(debuggableFailedInstance("server_failed", "", "srv-web")).toBeNull();
    expect(
      debuggableFailedInstance("server_failed", "   ", "srv-web"),
    ).toBeNull();
    expect(
      debuggableFailedInstance("server_failed", "srv-web", "srv-web"),
    ).toBeNull();
  });

  it("returns null for non-server_failed event types", () => {
    expect(
      debuggableFailedInstance("server_available", "srv-web-abc12", "srv-web"),
    ).toBeNull();
    expect(
      debuggableFailedInstance(
        "server_hardware_failure",
        "srv-web-abc12",
        "srv-web",
      ),
    ).toBeNull();
    expect(
      debuggableFailedInstance("deploy_ended", "srv-web-abc12", "srv-web"),
    ).toBeNull();
  });
});

describe("instanceFailureDebugTargets", () => {
  const serviceId = "srv-web";
  const instanceId = "srv-web-abc12";
  const timestamp = "2026-11-27T15:30:00.000Z";

  it("builds Logs [-1h, +1m], Metrics [-1h, +15m] with <slug>-<suffix>, and Shell when running", () => {
    const targets = instanceFailureDebugTargets({
      serviceId,
      serviceSlug: "my-api",
      instanceId,
      timestamp,
      runningInstances: new Set([instanceId]),
    });

    expect(targets.logsSearch).toEqual({
      instance: instanceId,
      range: "custom",
      rangeStart: "2026-11-27T14:30:00.000Z",
      rangeEnd: "2026-11-27T15:31:00.000Z",
    });
    expect(targets.metricsSearch).toEqual({
      i: "my-api-abc12",
      range: "custom",
      rangeStart: "2026-11-27T14:30:00.000Z",
      rangeEnd: "2026-11-27T15:45:00.000Z",
    });
    expect(targets.shellInstance).toBe(instanceId.split("-").at(-1));

    // Both search objects round-trip through the destination routes' validators.
    const parsedLogs = parseLogSearch(
      targets.logsSearch as Record<string, unknown>,
    );
    expect(parsedLogs.instance).toBe(instanceId);
    expect(parsedLogs.range).toBe("custom");
    expect(parsedLogs.rangeStart).toBe("2026-11-27T14:30:00.000Z");
    expect(parsedLogs.rangeEnd).toBe("2026-11-27T15:31:00.000Z");

    const parsedMetrics = parseServiceMetricsSearch(
      targets.metricsSearch as Record<string, unknown>,
    );
    expect(parsedMetrics.i).toBe("my-api-abc12");
    expect(instancesFromSearch(parsedMetrics.i, serviceId)).toEqual([
      instanceId,
    ]);
    expect(parsedMetrics.range).toBe("custom");
    expect(parsedMetrics.rangeStart).toBe("2026-11-27T14:30:00.000Z");
    expect(parsedMetrics.rangeEnd).toBe("2026-11-27T15:45:00.000Z");
  });

  it("returns shellInstance: null when the instance is no longer running", () => {
    const targets = instanceFailureDebugTargets({
      serviceId,
      serviceSlug: "my-api",
      instanceId,
      timestamp,
      runningInstances: new Set(["srv-web-other"]),
    });

    expect(targets.shellInstance).toBeNull();
  });

  it("falls back to the full instance id on Metrics when slug is absent and omits bounds when timestamp is invalid", () => {
    const targets = instanceFailureDebugTargets({
      serviceId,
      serviceSlug: null,
      instanceId,
      timestamp: "not-a-date",
      runningInstances: new Set(),
    });

    expect(targets.logsSearch).toEqual({ instance: instanceId });
    expect(targets.metricsSearch).toEqual({ i: instanceId });
    expect(targets.shellInstance).toBeNull();
  });
});
