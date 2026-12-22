import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { eventIconClass } from "../../lib/event-presentation";
import { EventIcon } from "../event-icon";

describe("EventIcon", () => {
  it.each([
    ["deploy_started", "rocket"],
    ["zero_downtime_redeploy_started", "refresh-ccw"],
    ["zero_downtime_redeploy_ended", "circle-check"],
    ["build_started", "hammer"],
    ["pre_deploy_started", "terminal"],
    ["initial_deploy_hook_started", "terminal"],
    ["branch_deleted", "git-branch"],
    ["image_pull_failed", "circle-x"],
    ["artifact_fetch_failed", "circle-x"],
    ["artifact_source_changed", "link-2"],
    ["server_failed", "circle-x"],
    ["suspender_added", "circle-pause"],
    ["service_suspended", "circle-pause"],
    ["service_hibernated", "moon"],
    ["service_woken", "sunrise"],
    ["suspender_removed", "circle-play"],
    ["service_resumed", "circle-play"],
    ["server_available", "circle-play"],
    ["server_restarted", "refresh-ccw"],
    ["custom_domain_verified", "globe"],
    ["service_moved", "folder-input"],
    ["disk_created", "hard-drive"],
    ["disk_updated", "hard-drive"],
    ["disk_deleted", "unplug"],
    ["disk_snapshot_restored", "history"],
    ["instance_count_changed", "scale"],
    ["autoscaling_config_changed", "scale"],
    ["autoscaling_started", "scale"],
    ["autoscaling_ended", "scale"],
    ["pipeline_minutes_exhausted", "hourglass"],
    ["edge_cache_enabled", "zap"],
    ["edge_cache_disabled", "zap-off"],
    ["edge_cache_purged", "eraser"],
    ["unknown_event", "settings-2"],
    ["constructor", "settings-2"],
  ])("shows %s independently of unrelated outcome fields", (type, icon) => {
    const { container } = render(
      <EventIcon type={type} status="update_failed" factStatus="failed" />,
    );
    expect(container.querySelector("svg")).toHaveClass(
      `lucide-${icon}`,
      "size-4",
    );
    expect(container.querySelector("svg")).toHaveAttribute(
      "aria-hidden",
      "true",
    );
  });

  it.each([
    "build_ended",
    "pre_deploy_ended",
    "initial_deploy_hook_ended",
    "job_run_ended",
  ])(
    "uses the lifecycle outcome for %s",
    (type) => {
      const { container, rerender } = render(
        <EventIcon type={type} status="update_failed" factStatus="failed" />,
      );
      expect(container.querySelector("svg")).toHaveClass("lucide-circle-x");
      rerender(
        <EventIcon type={type} status="update_failed" factStatus="canceled" />,
      );
      expect(container.querySelector("svg")).toHaveClass("lucide-ban");
      rerender(<EventIcon type={type} status="update_failed" factStatus="" />);
      expect(container.querySelector("svg")).toHaveClass("lucide-circle-check");
    },
  );

  it.each([
    ["build_failed", "circle-x"],
    ["pre_deploy_failed", "circle-x"],
    ["update_failed", "circle-x"],
    ["canceled", "ban"],
    ["live", "circle-check"],
    ["deactivated", "circle-check"],
  ])("shows a deploy that ended %s as %s", (status, icon) => {
    const { container } = render(
      <EventIcon type="deploy_ended" status={status} factStatus="" />,
    );
    expect(container.querySelector("svg")).toHaveClass(`lucide-${icon}`);
  });

  it.each([
    ["build_failed", true],
    ["pre_deploy_failed", true],
    ["update_failed", true],
    ["canceled", false],
    ["deactivated", false],
  ])("draws a deploy that ended %s in red: %s", (status, red) => {
    expect(
      eventIconClass("deploy_ended", status, "").includes("text-destructive"),
    ).toBe(red);
  });

  it("uses deploy status for deploy endings, including its success fallback", () => {
    const { container, rerender } = render(
      <EventIcon
        type="deploy_ended"
        status="update_failed"
        factStatus="succeeded"
      />,
    );
    expect(container.querySelector("svg")).toHaveClass("lucide-circle-x");
    rerender(<EventIcon type="deploy_ended" status="" factStatus="failed" />);
    expect(container.querySelector("svg")).toHaveClass("lucide-circle-check");
  });
});
