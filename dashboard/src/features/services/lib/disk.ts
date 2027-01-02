import type { en } from "@/i18n";
import { scalingPlanState } from "@/features/services/lib/autoscaling-lock";
import { opensUpgradeDialog } from "@/features/services/lib/free-upgrade";

/**
 * The persistent-disk rules the Disk tab and the create form share
 * (docs/ADR082-persistent-disks.md), mirroring bex-api's validateDisk
 * (lego/backend/internal/apps/disks.go) so both mark a disk the server would
 * refuse before it is sent.
 */
type Reason = keyof typeof en;

/**
 * The name a dashboard-added disk gets. Render's dashboard asks for no name,
 * on its create form or its Disk page, and sends `disk` from both.
 */
export const DASHBOARD_DISK_NAME = "disk";

/**
 * Render's quick-select sizes, 1 GB and up as on Render (.pm/w8/215.md).
 *
 * Hetzner's smallest Cloud Volume is 10 GB, so a 1 or 5 GB disk sits on a
 * 10 GB volume; bex absorbs the difference and reports and bills the size
 * chosen here (ADR082 D6/D8).
 */
export const DISK_SIZE_CHIPS = [1, 5, 10, 50, 100] as const;
export const DISK_DEFAULT_SIZE_GB = 10;
export const DISK_MIN_SIZE_GB = 1;
/**
 * Render's cap on both disk forms, 1 TB: a larger size is a support request,
 * and bex-api refuses it too (w4/732).
 */
export const DISK_MAX_SIZE_GB = 1000;
/** bex-api's mount-path cap, in bytes (`validateDiskMountPath`). */
export const DISK_MOUNT_PATH_MAX_BYTES = 255;

/** The service types validateDisk accepts: a long-running instance to mount on. */
const DISK_ELIGIBLE_TYPES: readonly string[] = [
  "web_service",
  "private_service",
  "background_worker",
];

export function diskEligibleType(serviceType: string): boolean {
  return DISK_ELIGIBLE_TYPES.includes(serviceType);
}

/**
 * Whether a service of this type on this plan may have a disk: a paid plan,
 * so not Free and not before the catalog has picked one.
 */
export function diskAllowed(serviceType: string, plan: string): boolean {
  return diskEligibleType(serviceType) && plan !== "" && plan !== "free";
}

/**
 * Whether the Disk tab opens the Free-plan upgrade dialog: a disk-eligible
 * service whose saved and running plans are both Free. A paid-running service
 * with a saved Free downgrade keeps the disk card to explain the pending
 * downgrade instead of asking to upgrade a running paid plan.
 */
export function opensDiskUpgradeDialog(
  service:
    | {
        type?: string | null;
        plan?: string | null;
        runningPlan?: string | null;
      }
    | null
    | undefined,
): boolean {
  return (
    opensUpgradeDialog(service) &&
    (service?.runningPlan ?? service?.plan) === "free"
  );
}

export interface DiskAttachEligibilityInput {
  serviceType: string | null;
  plan: string | null;
  runningPlan?: string | null;
  /** A deploy in flight already carries the saved plan (`deployAppliesSavedPlan`), so no other deploy is asked for. */
  deployApplying?: boolean;
  numInstances?: number | null;
  autoscalingEnabled?: boolean;
}

/**
 * Why a persistent disk cannot be attached to this service, or null when Add
 * Disk is allowed. Mirrors bex-api's `validateDisk`
 * (`lego/backend/internal/apps/disks.go`): long-running service type, paid
 * running and saved compute plans (`App.RunningTier`), single instance, and
 * autoscaling disabled.
 */
export function diskAttachIneligibleReason({
  serviceType,
  plan,
  runningPlan,
  deployApplying = false,
  numInstances,
  autoscalingEnabled = false,
}: DiskAttachEligibilityInput): Reason | null {
  if (serviceType !== null && !diskEligibleType(serviceType)) {
    return "services.diskUnsupportedType";
  }
  if (plan === null) {
    return "services.diskPaidOnly";
  }
  // The saved/running-paid derivation autoscaling eligibility uses
  // (scalingPlanState), so the two cannot drift apart.
  const { canScale, pendingFreeDeploy, pendingPaidDeploy } = scalingPlanState(
    plan,
    runningPlan,
  );
  if (pendingPaidDeploy) {
    return deployApplying
      ? "services.diskApplyingPaidDeploy"
      : "services.diskPendingPaidDeploy";
  }
  if (pendingFreeDeploy) {
    return deployApplying
      ? "services.diskApplyingFreeDeploy"
      : "services.diskPendingFreeDeploy";
  }
  if (!canScale) {
    return "services.diskPaidOnly";
  }
  if (autoscalingEnabled) {
    return "capabilities.blockedAutoscalingEnabled";
  }
  if ((numInstances ?? 1) > 1) {
    return "capabilities.blockedMultipleInstances";
  }
  return null;
}

/** Paths the platform populates; a disk may mount a subdirectory of each. */
const RESERVED_MOUNT_PATHS = [
  "/etc",
  "/etc/secrets",
  "/home",
  "/home/render",
  "/opt",
  "/opt/render",
  "/opt/render/project",
  "/opt/render/project/src",
  "/bex-health",
];

function hasControlChar(value: string): boolean {
  for (let i = 0; i < value.length; i++) {
    const code = value.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) return true;
  }
  return false;
}

/** POSIX `path.Clean` for an absolute path, matching Go's `path.Clean`. */
function cleanPosixPath(path: string): string {
  const segments: string[] = [];
  for (const segment of path.split("/")) {
    if (segment === "" || segment === ".") continue;
    if (segment === "..") {
      segments.pop();
    } else {
      segments.push(segment);
    }
  }
  return `/${segments.join("/")}`;
}

/**
 * The mount-path rules the CRD enforces, for a trimmed path. The length cap
 * counts UTF-8 bytes, as Go's `len` does on bex-api, so a short-looking
 * multibyte path still refuses past 255 bytes. The order matches bex-api's
 * `validateDiskMountPath`, so a path breaking two rules names the same one on
 * both sides.
 */
export function diskMountPathError(path: string): Reason | null {
  if (path === "") return "services.diskMountPathRequired";
  if (!path.startsWith("/")) return "services.diskMountPathAbsolute";
  if (new TextEncoder().encode(path).length > DISK_MOUNT_PATH_MAX_BYTES)
    return "services.diskMountPathTooLong";
  if (path.endsWith("/")) return "services.diskMountPathNotRoot";
  if (hasControlChar(path) || path.includes(":"))
    return "services.diskMountPathInvalidChars";
  const cleaned = cleanPosixPath(path);
  if (cleaned === "/") return "services.diskMountPathNotRoot";
  if (RESERVED_MOUNT_PATHS.includes(cleaned)) {
    return "services.diskMountPathReserved";
  }
  if (cleaned !== path) return "services.diskMountPathNotCanonical";
  return null;
}

/**
 * Why a size cannot be sent: past the 1 TB cap, Render's words sending the
 * user to support; otherwise not a whole number of GB in bex-api's range.
 */
export function diskSizeError(sizeGB: number): Reason | null {
  if (sizeGB > DISK_MAX_SIZE_GB) return "services.diskSizeAboveMax";
  return Number.isInteger(sizeGB) && sizeGB >= DISK_MIN_SIZE_GB
    ? null
    : "services.diskSizeRange";
}

/**
 * Why a disk of `currentGB` cannot grow to the size typed, in Render's words
 * and the order its Disk page checks: a blank field, like any other text that
 * is no number, is not an integer.
 */
export function diskGrowError(text: string, currentGB: number): Reason | null {
  const sizeGB = text.trim() === "" ? NaN : Number(text);
  if (!Number.isInteger(sizeGB)) return "services.diskSizeInteger";
  if (sizeGB < currentGB) return "services.diskSizeMin";
  if (sizeGB > DISK_MAX_SIZE_GB) return "services.diskSizeAboveMax";
  return null;
}
