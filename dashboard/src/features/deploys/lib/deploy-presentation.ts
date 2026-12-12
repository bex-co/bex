import { parseDockerImageRef } from "@/common/lib/utils/docker-image";
import { isTerminalDeployStatus } from "./deploy-status";

/**
 * Presentation helpers shared by deploy-history rows and the deploy-detail
 * header. Keeping row timestamp selection and duration parsing here prevents
 * the two surfaces from disagreeing when a timestamp is absent or malformed.
 */

/**
 * The deploy row's subtitle timestamp (w6/051): the verb follows the deploy's
 * terminal state instead of stamping every row "Deployed", and a finished
 * deploy (shipped, failed, or canceled) is stamped with its finish time —
 * falling back to createdAt when no finish time was stored. Rows that haven't
 * finished (created/queued/in-progress, or an unrecognized status) show their
 * creation time under a "Created" verb.
 */
export function deployRowTimestamp(deploy: {
  status: string;
  createdAt: string | null;
  finishedAt: string | null;
}): { key: string; iso: string | null } {
  const finished = deploy.finishedAt ?? deploy.createdAt;
  switch (deploy.status) {
    // A deactivated deploy is a former live one — its finish time is when it
    // went live, so it keeps the "Deployed" verb like Render's history rows.
    case "live":
    case "deactivated":
      return { key: "deploys.deployedAt", iso: finished };
    case "canceled":
      return { key: "deploys.canceledAt", iso: finished };
    case "build_failed":
    case "pre_deploy_failed":
    case "update_failed":
      return { key: "deploys.failedAt", iso: finished };
    default:
      return { key: "deploys.createdAt", iso: deploy.createdAt };
  }
}

export function formatDeployDuration(
  startedAt: string | null,
  finishedAt: string | null,
): string | null {
  const started = parseTimestamp(startedAt);
  const finished = parseTimestamp(finishedAt);
  if (started === null || finished === null || finished < started) return null;

  const elapsedMilliseconds = finished - started;
  const totalSeconds =
    elapsedMilliseconds > 0
      ? Math.max(1, Math.floor(elapsedMilliseconds / 1000))
      : 0;
  if (totalSeconds < 60) return `${totalSeconds}s`;

  const totalMinutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  if (totalMinutes < 60) {
    return seconds === 0 ? `${totalMinutes}m` : `${totalMinutes}m ${seconds}s`;
  }

  const hours = Math.floor(totalMinutes / 60);
  const minutes = totalMinutes % 60;
  return minutes === 0 ? `${hours}h` : `${hours}h ${minutes}m`;
}

/**
 * A deploy's duration: the finished span, "In progress" for one started and
 * still under way, or "" when there is nothing to time yet (the caller
 * decides whether that shows as a dash or as no fact at all).
 */
export function deployDurationValue(
  deploy: {
    status: string;
    startedAt: string | null;
    finishedAt: string | null;
  },
  t: (key: "deploys.durationActive") => string,
): string {
  const duration = formatDeployDuration(deploy.startedAt, deploy.finishedAt);
  if (duration) return duration;
  return deploy.startedAt && !isTerminalDeployStatus(deploy.status)
    ? t("deploys.durationActive")
    : "";
}

/**
 * An image deploy's `imageRef` as Render's header and Deploys row show it
 * (w4/m994): the reference's tag, or its digest when it pins one. Empty for
 * no image or a string Docker's grammar refuses.
 */
export function imageDeployRef(image: string | null | undefined): string {
  if (!image) return "";
  const ref = parseDockerImageRef(image);
  if (!ref) return "";
  return ref.tag ?? ref.digest ?? "latest";
}

/**
 * The digest's first seven hex digits, Render's `ExternalImageSHA`: the part
 * of `sha256:<hex>` after the colon. Empty while the digest is not known.
 */
export function shortImageDigest(imageSha: string | null | undefined): string {
  const hex = (imageSha ?? "").split(":")[1];
  return hex ? hex.slice(0, 7) : "";
}

/** A deploy's name: its commit's subject, as Render titles the deploy page;
 *  an image-backed deploy's image tag (w4/m994), as Render's header does; the
 *  deploy's id when it has neither. */
export function deployTitle(
  commitMessage: string | null | undefined,
  deployId: string,
  image?: string | null,
): string {
  return deploySubject(commitMessage) || imageDeployRef(image) || deployId;
}

/** A commit message's subject: its first line, which titles the deploy page
 *  as it does on Render. Empty for a deploy with no resolved commit. */
export function deploySubject(
  commitMessage: string | null | undefined,
): string {
  return (commitMessage ?? "").split("\n")[0].trim();
}

/** Whether a Deploys list row matches the search by id, commit, commit message,
 *  trigger email, or the Trigger label displayed in the row. */
export function deployMatchesSearch(
  deploy: {
    id: string;
    commitId: string;
    commitMessage: string;
    triggerUser: { email: string } | null;
  },
  search: string,
  triggerLabel = "",
): boolean {
  const needle = search.trim().toLocaleLowerCase();
  if (!needle) return true;
  return [
    deploy.id,
    deploy.commitId,
    deploy.commitMessage,
    deploy.triggerUser?.email ?? "",
    triggerLabel,
  ].some((value) => value.toLocaleLowerCase().includes(needle));
}

function parseTimestamp(iso: string | null): number | null {
  if (!iso) return null;
  const timestamp = Date.parse(iso);
  return Number.isNaN(timestamp) ? null : timestamp;
}

/**
 * When the newest succeeded deploy (live, or live once and replaced) among
 * `deploys` was created, or null when none of them succeeded.
 */
export function newestSucceededCreatedAt(
  deploys: ReadonlyArray<{ status: string; createdAt: string | null }>,
): string | null {
  let newest: string | null = null;
  for (const d of deploys) {
    if (
      (d.status === "live" || d.status === "deactivated") &&
      d.createdAt &&
      (newest === null || isCreatedBefore(newest, d.createdAt))
    ) {
      newest = d.createdAt;
    }
  }
  return newest;
}

/** Whether `createdAt` is strictly before `other`; false for an unknown time. */
export function isCreatedBefore(
  createdAt: string | null,
  other: string,
): boolean {
  if (!createdAt) return false;
  const a = Date.parse(createdAt);
  const b = Date.parse(other);
  return !Number.isNaN(a) && !Number.isNaN(b) && a < b;
}
