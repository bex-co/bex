import { en } from "../../translations/en";
import type { DeployReasonTemplate } from "../deploys/reason";

export type TimelineDeploy = {
  id: string | null;
  status: string | null;
  createdAt: string | null;
  updatedAt: string | null;
  commitId: string | null;
  commitMessage: string | null;
  image: string | null;
  trigger: string | null;
  rollbackOf: string | null;
  failureReason: string | null;
  failureReasonTemplate: DeployReasonTemplate | null;
};

type Person = { email: string | null } | null;

export type TimelineEvent = {
  id: string | null;
  cursor: string | null;
  type: string | null;
  timestamp: string | null;
  details: {
    deployId?: string | null;
    deployStatus?: string | null;
    status?: string | null;
    suspendedByUser?: Person;
    resumedByUser?: Person;
    trigger?: { user: Person } | null;
    edgeCacheTrigger?: { user: Person } | null;
    user?: Person;
    commitId?: string | null;
    commitMessage?: string | null;
    image?: string | null;
    branchFrom?: string | null;
    branchTo?: string | null;
    fromCount?: number | null;
    toCount?: number | null;
    reasonCode?: string | null;
    exitCode?: number | null;
    memoryLimit?: string | null;
    evictionReason?: string | null;
    unhealthy?: string | null;
    failureReason?: string | null;
    failureReasonTemplate?: DeployReasonTemplate | null;
  } | null;
};

export type TimelineItem =
  | { kind: "deploy"; key: string; timestamp: string; deploy: TimelineDeploy }
  | { kind: "event"; key: string; timestamp: string; event: TimelineEvent };

const validTimestamp = (value: string | null): string | null => {
  if (!value || Number.isNaN(Date.parse(value))) return null;
  return value;
};

/** When a deploy was created: `updatedAt` moves when a newer one replaces it. */
export const deployTime = (deploy: TimelineDeploy): string | null =>
  deploy.createdAt ?? deploy.updatedAt;

/** A commit in one line: its message's subject, or its id when that is empty. */
export const commitName = (
  commit: { commitId?: string | null; commitMessage?: string | null } | null,
): string | null =>
  commit?.commitMessage?.split("\n")[0].trim() || commit?.commitId || null;

/** What a deploy runs, in one line: its commit's subject or id, or its image. */
export const deployVersion = (deploy: TimelineDeploy): string | null =>
  commitName(deploy) || deploy.image || null;

/**
 * The email of the person who caused an event, as the dashboard's `eventActor`
 * finds it. `user` is who restarted a service, restored its disk or ran its
 * cron job, and for a canceled run who canceled it. Null where nobody did, and
 * where the API knows no email.
 */
export const eventActor = (details: TimelineEvent["details"]): string | null =>
  details?.suspendedByUser?.email ||
  details?.resumedByUser?.email ||
  details?.trigger?.user?.email ||
  details?.edgeCacheTrigger?.user?.email ||
  details?.user?.email ||
  null;

/**
 * One timeline, newest first. `completeFrom` is the oldest time both lists
 * reach (see completeFrom in paged-feed): older rows wait until the other list
 * is loaded that far, so nothing is missing between two rows.
 */
export function mergeTimeline(
  deploys: readonly (TimelineDeploy | null)[],
  events: readonly (TimelineEvent | null)[],
  completeFrom = -Infinity,
): TimelineItem[] {
  const deployItems: TimelineItem[] = deploys.flatMap((deploy) => {
    if (!deploy?.id) return [];
    const timestamp = validTimestamp(deployTime(deploy));
    return timestamp
      ? [{ kind: "deploy", key: `deploy:${deploy.id}`, timestamp, deploy }]
      : [];
  });
  const eventItems: TimelineItem[] = events.flatMap((event) => {
    if (!event?.id) return [];
    const timestamp = validTimestamp(event.timestamp);
    return timestamp
      ? [{ kind: "event", key: `event:${event.id}`, timestamp, event }]
      : [];
  });
  return [...deployItems, ...eventItems]
    .filter((item) => Date.parse(item.timestamp) >= completeFrom)
    .sort(
      (left, right) => Date.parse(right.timestamp) - Date.parse(left.timestamp),
    );
}

/** Whether the type has copy; `backend-vocabulary.test.ts` holds the catalog to
 * the server's vocabulary, and a newer server's type reads generically. */
export function knownEventType(type: string | null): type is string {
  return type !== null && Object.hasOwn(en.events.types, type);
}
