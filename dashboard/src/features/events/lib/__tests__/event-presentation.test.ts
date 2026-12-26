import { describe, expect, it } from "vitest";
import { eventIconClass } from "../event-presentation";

const FAILED = "bg-destructive/10 text-destructive";
const SUCCEEDED = "bg-primary/10 text-primary";
const STARTED = "bg-muted text-foreground";
const OTHER = "bg-muted text-muted-foreground";

describe("eventIconClass", () => {
  it.each([
    "image_pull_failed",
    "artifact_fetch_failed",
    "pipeline_minutes_exhausted",
    "server_failed",
    "server_hardware_failure",
    "service_disk_usage_high",
  ])("reads %s as failed", (type) => {
    expect(eventIconClass(type, "", "")).toBe(FAILED);
  });

  it.each(["build_failed", "pre_deploy_failed", "update_failed"])(
    "reads a failed deploy status %s as failed",
    (status) => {
      expect(eventIconClass("deploy_ended", status, "")).toBe(FAILED);
    },
  );

  it("reads a failed fact status as failed for any type", () => {
    expect(eventIconClass("build_ended", "", "failed")).toBe(FAILED);
  });

  it("reads a succeeded fact status and a live deploy as succeeded", () => {
    expect(eventIconClass("build_ended", "", "succeeded")).toBe(SUCCEEDED);
    expect(eventIconClass("deploy_ended", "live", "")).toBe(SUCCEEDED);
    expect(eventIconClass("zero_downtime_redeploy_ended", "", "")).toBe(
      SUCCEEDED,
    );
  });

  it.each([
    "deploy_started",
    "zero_downtime_redeploy_started",
    "build_started",
    "pre_deploy_started",
    "initial_deploy_hook_started",
  ])("reads %s as under way", (type) => {
    expect(eventIconClass(type, "", "")).toBe(STARTED);
  });

  it("reads anything else as muted", () => {
    expect(eventIconClass("service_created", "", "")).toBe(OTHER);
  });

  it("lets failed win over succeeded when both name a failure", () => {
    expect(eventIconClass("deploy_ended", "update_failed", "succeeded")).toBe(
      FAILED,
    );
    expect(eventIconClass("image_pull_failed", "", "succeeded")).toBe(FAILED);
  });
});
