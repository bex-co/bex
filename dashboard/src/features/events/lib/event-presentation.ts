// Style mapping for the service activity feed: a service event's type/status to
// its icon-chip colour and its badge variant. Pure functions, no JSX — kept out
// of event-icon.tsx so the component file exports only a component.

import { isFailedDeployStatus } from "@/features/deploys/lib/deploy-status";

export function eventIconClass(
  type: string,
  status: string,
  factStatus: string,
): string {
  if (
    isFailedDeployStatus(status) ||
    factStatus === "failed" ||
    type === "image_pull_failed" ||
    type === "artifact_fetch_failed" ||
    type === "pipeline_minutes_exhausted" ||
    type === "server_failed" ||
    type === "server_hardware_failure" ||
    type === "service_disk_usage_high"
  ) {
    return "bg-destructive/10 text-destructive";
  }
  if (
    factStatus === "succeeded" ||
    (type === "deploy_ended" && status === "live") ||
    type === "zero_downtime_redeploy_ended"
  ) {
    // The Live badge's own green, so a success reads in one colour.
    return "bg-primary/10 text-primary";
  }
  if (
    type === "deploy_started" ||
    type === "zero_downtime_redeploy_started" ||
    type === "build_started" ||
    type === "pre_deploy_started" ||
    type === "initial_deploy_hook_started"
  ) {
    // Under way, not yet a success: the foreground, not green.
    return "bg-muted text-foreground";
  }
  return "bg-muted text-muted-foreground";
}

// A lifecycle-step fact's status (w7/m66) → a Badge variant. succeeded reads as
// the default (accent), failed as destructive, canceled as a muted outline.
export function lifecycleStatusVariant(
  status: string,
): "default" | "destructive" | "outline" {
  if (status === "failed") return "destructive";
  if (status === "canceled") return "outline";
  return "default";
}
