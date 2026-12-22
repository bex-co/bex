import {
  Ban,
  CheckCircle2,
  Eraser,
  FolderInput,
  Globe,
  GitBranch,
  HardDrive,
  Hammer,
  History,
  Hourglass,
  Link2,
  Moon,
  PauseCircle,
  PlayCircle,
  Sunrise,
  RefreshCcw,
  Rocket,
  Scale,
  Settings2,
  Terminal,
  Unplug,
  XCircle,
  Zap,
  ZapOff,
  type LucideIcon,
} from "lucide-react";
import { deployStatusKind } from "@/features/deploys/lib/deploy-status";

// Presentation mapping for the service activity feed: a service event's
// type/status to its icon, its icon chip colour, and its badge variant. Pure
// functions with no route dependency, kept beside the event vocabulary in
// service-event-catalog.ts rather than inside the route module.

const EVENT_ICONS: Record<string, LucideIcon> = {
  deploy_started: Rocket,
  zero_downtime_redeploy_started: RefreshCcw,
  zero_downtime_redeploy_ended: CheckCircle2,
  build_started: Hammer,
  pre_deploy_started: Terminal,
  initial_deploy_hook_started: Terminal,
  branch_deleted: GitBranch,
  image_pull_failed: XCircle,
  artifact_fetch_failed: XCircle,
  artifact_source_changed: Link2,
  // A build the workspace's pipeline minutes did not cover (w9/m345).
  pipeline_minutes_exhausted: Hourglass,
  server_failed: XCircle,
  server_hardware_failure: XCircle,
  suspender_added: PauseCircle,
  service_suspended: PauseCircle,
  // Idle sleep/wake stays distinct from an explicit suspend/resume (w6/m47).
  service_hibernated: Moon,
  service_woken: Sunrise,
  suspender_removed: PlayCircle,
  service_resumed: PlayCircle,
  server_available: PlayCircle,
  server_restarted: RefreshCcw,
  custom_domain_verified: Globe,
  service_moved: FolderInput,
  disk_created: HardDrive,
  service_disk_usage_high: HardDrive,
  service_disk_usage_recovered: HardDrive,
  disk_updated: HardDrive,
  disk_deleted: Unplug,
  disk_snapshot_restored: History,
  instance_count_changed: Scale,
  autoscaling_config_changed: Scale,
  autoscaling_started: Scale,
  autoscaling_ended: Scale,
  edge_cache_enabled: Zap,
  edge_cache_disabled: ZapOff,
  edge_cache_purged: Eraser,
};

export function EventIcon({
  type,
  status,
  factStatus,
}: {
  type: string;
  status: string;
  factStatus: string;
}) {
  const iconProps = { className: "size-4", "aria-hidden": true } as const;

  // Lifecycle-step endings (w7/m66) render by their outcome: check / cross / ban.
  if (
    type === "build_ended" ||
    type === "pre_deploy_ended" ||
    type === "initial_deploy_hook_ended" ||
    type === "job_run_ended"
  ) {
    if (factStatus === "failed") return <XCircle {...iconProps} />;
    if (factStatus === "canceled") return <Ban {...iconProps} />;
    return <CheckCircle2 {...iconProps} />;
  }
  if (type === "deploy_ended") {
    const kind = deployStatusKind(status);
    if (kind === "failed") return <XCircle {...iconProps} />;
    if (kind === "canceled") return <Ban {...iconProps} />;
    return <CheckCircle2 {...iconProps} />;
  }
  // The fallback type's label is "Service settings changed".
  const Icon = Object.hasOwn(EVENT_ICONS, type) ? EVENT_ICONS[type] : Settings2;
  return <Icon {...iconProps} />;
}
