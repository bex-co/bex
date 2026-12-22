import { describe, expect, it } from "vitest";
import {
  eventTypesHiddenBy,
  eventTypesQueryFor,
  renderEventType,
  SERVICE_EVENT_TYPES,
} from "../service-event-catalog";

/** The catalogued types `et` leaves showing. */
function shown(et: string | undefined): string[] {
  const hidden = eventTypesHiddenBy(et);
  return SERVICE_EVENT_TYPES.filter((type) => !hidden.has(type));
}

/** The hidden set leaving only `keep` shown. */
function hidingAllExcept(...keep: string[]): Set<string> {
  const keepSet = new Set(keep);
  return new Set(SERVICE_EVENT_TYPES.filter((type) => !keepSet.has(type)));
}

// w3/m707, w3/160: Render's Events filter in its URL names types by their
// GraphQL `ServiceEvent` union names, with bex's snake_case where Render has
// no name.
describe("eventTypesHiddenBy (Render's ?et=)", () => {
  it.each([
    ["DeployEnded", "deploy_ended"],
    ["ServerFailed", "server_failed"],
    ["CronJobRunEnded", "cron_job_run_ended"],
    ["MaintenanceModeURIUpdated", "maintenance_mode_uri_updated"],
    ["ExtraInstancesChanged", "instance_count_changed"],
    ["EdgeCachePurged", "edge_cache_purged"],
    ["deploy_started", "deploy_started"],
    ["custom_domain_added", "custom_domain_added"],
  ])("shows %s as bex's %s alone", (name, type) => {
    expect(shown(name)).toEqual([type]);
  });

  it("shows each type of a comma-separated list, ignoring spaces and names bex has not", () => {
    expect(shown(" DeployStarted , DeployEnded,,MaintenanceStarted")).toEqual([
      "deploy_started",
      "deploy_ended",
    ]);
  });

  it("hides nothing for no value, or one naming no type bex has", () => {
    for (const et of [undefined, "", "MaintenanceStarted", "constructor"]) {
      expect(eventTypesHiddenBy(et).size).toBe(0);
    }
  });
});

describe("eventTypesQueryFor (writing Render's ?et=, w3/160)", () => {
  it.each([
    ["deploy_ended", "DeployEnded"],
    ["server_failed", "ServerFailed"],
    ["instance_count_changed", "ExtraInstancesChanged"],
    ["maintenance_mode_uri_updated", "MaintenanceModeURIUpdated"],
    ["edge_cache_purged", "EdgeCachePurged"],
    ["pre_deploy_started", "PreDeployStarted"],
    ["initial_deploy_hook_started", "InitialDeployHookStarted"],
    ["initial_deploy_hook_ended", "InitialDeployHookEnded"],
    ["server_hardware_failure", "ServerHardwareFailure"],
    ["disk_snapshot_restored", "DiskSnapshotRestored"],
    // Types absent from Render's GraphQL ServiceEvent union keep snake_case.
    ["custom_domain_added", "custom_domain_added"],
    ["service_moved", "service_moved"],
    ["zero_downtime_redeploy_started", "zero_downtime_redeploy_started"],
    ["disk_created", "disk_created"],
    ["auto_deploy_enabled", "auto_deploy_enabled"],
    ["constructor", "constructor"],
  ])("writes %s as %s", (type, expected) => {
    expect(renderEventType(type)).toBe(expected);
  });

  it("writes a comma-separated list of Render and bex names for a partial selection", () => {
    expect(
      eventTypesQueryFor(
        hidingAllExcept(
          "deploy_ended",
          "instance_count_changed",
          "maintenance_mode_uri_updated",
          "custom_domain_added",
        ),
      ),
    ).toBe(
      "DeployEnded,ExtraInstancesChanged,MaintenanceModeURIUpdated,custom_domain_added",
    );
  });

  it("removes et when every catalogued type is selected or none is", () => {
    expect(eventTypesQueryFor(new Set())).toBeUndefined();
    expect(
      eventTypesQueryFor(new Set(["a_future_backend_type"])),
    ).toBeUndefined();
    expect(eventTypesQueryFor(new Set(SERVICE_EVENT_TYPES))).toBeUndefined();
  });

  it("round-trips every catalogued type through eventTypesHiddenBy", () => {
    for (const type of SERVICE_EVENT_TYPES) {
      const hidden = hidingAllExcept(type);
      const et = eventTypesQueryFor(hidden);
      expect(et).toBeDefined();
      expect(eventTypesHiddenBy(et)).toEqual(hidden);
    }
  });
});

describe("eventTypesHiddenBy stays linear in the value's length", () => {
  it("skips a name longer than any type in linear time and still reads the rest", () => {
    const started = performance.now();
    const types = shown(`${"A".repeat(100_000)},DeployEnded`);
    expect(performance.now() - started).toBeLessThan(1_000);
    expect(types).toEqual(["deploy_ended"]);
  });
});
