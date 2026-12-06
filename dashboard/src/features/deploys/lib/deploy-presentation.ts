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

/** A deploy's name: its commit's subject, as Render titles the deploy page,
 *  or the deploy's id when it has none (an image-backed deploy). */
export function deployTitle(
  commitMessage: string | null | undefined,
  deployId: string,
): string {
  return deploySubject(commitMessage) || deployId;
}

/** A commit message's subject: its first line, which titles the deploy page
 *  as it does on Render. Empty for a deploy with no resolved commit. */
export function deploySubject(
  commitMessage: string | null | undefined,
): string {
  return (commitMessage ?? "").split("\n")[0].trim();
}

/** Whether a Deploys list row matches the search: its id, commit, commit
 *  message, or the email of the person who triggered it (Render's
 *  `__search__triggerUserEmail`, w1/220). */
export function deployMatchesSearch(
  deploy: {
    id: string;
    commitId: string;
    commitMessage: string;
    triggerUser: { email: string } | null;
  },
  search: string,
): boolean {
  const needle = search.trim().toLocaleLowerCase();
  if (!needle) return true;
  return [
    deploy.id,
    deploy.commitId,
    deploy.commitMessage,
    deploy.triggerUser?.email ?? "",
  ].some((value) => value.toLocaleLowerCase().includes(needle));
}

function parseTimestamp(iso: string | null): number | null {
  if (!iso) return null;
  const timestamp = Date.parse(iso);
  return Number.isNaN(timestamp) ? null : timestamp;
}
