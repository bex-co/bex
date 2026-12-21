import { useApolloClient } from "@apollo/client/react";
import {
  AutoscalingConfigDocument,
  DeploysDocument,
  ServerDocument,
  ServicesDocument,
} from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  deriveServiceType,
  isCronType,
  secretFilesAccess,
  supportsScalingType,
  type SecretFilesAccess,
} from "@/features/services/lib/service-type";
import { latestDeployVariables } from "@/features/deploys/lib/deploy-notices";
import {
  scalesOut,
  scalingBarShows,
} from "@/features/deploys/lib/deploy-scaling";
import {
  isSleeping,
  isSuspended,
  rawRunsInstances,
  suspendedNoticeKindFor,
  type SuspendedNoticeKind,
} from "@/features/services/lib/status";
import {
  shellAccess,
  type ShellAccess,
} from "@/features/services/lib/ssh-remedy";
import { showsFreeSpinDownNotice } from "@/features/services/lib/auto-sleep";
import { showsFreeMetricsCard } from "@/features/metrics/lib/free-plan";
import { opensUpgradeDialog } from "@/features/services/lib/free-upgrade";
import {
  autoDeployDisabledBanner,
  type AutoDeployDisabledBannerReason,
} from "@/features/deploys/lib/auto-deploy-off";

/**
 * The service as already held in Apollo's cache — its own `server(id)` read,
 * else the workspace `services` list (sidebar/breadcrumb warm) — without
 * issuing a request. Both name the same normalized `Service` entity, so a
 * field either query wrote reads back here. Partial reads: a skeleton needs
 * only a field or two, so a document missing an unrelated field still
 * answers, and a field no query has written yet reads `undefined`.
 */
function useCachedService(serviceId: string) {
  const client = useApolloClient();
  const { currentWorkspaceId } = useWorkspace();
  const server = client.cache.readQuery({
    query: ServerDocument,
    variables: { id: serviceId },
    returnPartialData: true,
  })?.server;
  if (server) return server;
  if (currentWorkspaceId == null) return null;
  return (
    client.cache
      .readQuery({
        query: ServicesDocument,
        variables: { ownerId: currentWorkspaceId },
        returnPartialData: true,
      })
      ?.services?.find((service) => service?.id === serviceId) ?? null
  );
}

/**
 * A service's type from the cache. Loading skeletons use it to shape
 * type-dependent regions (the plan picker's Free group); null means the type
 * is still undecided.
 */
export function useCachedServiceType(serviceId: string): string | null {
  return useCachedService(serviceId)?.type ?? null;
}

/**
 * Whether the service runs instances now (not suspended, not asleep), from
 * the cache: its Metrics frame then draws the instance filter the Application
 * card will (w3/124). Null while no cached read has said.
 */
export function useCachedRunsInstances(serviceId: string): boolean | null {
  return rawRunsInstances(useCachedService(serviceId));
}

/**
 * What the service's Shell page will draw, from the cache (w3/124): its own
 * read names the SSH address, the services list its type, plan and
 * suspension. Null while neither has named its type.
 */
export function useCachedServiceShellAccess(
  serviceId: string,
): ShellAccess | null {
  return shellAccess(useCachedService(serviceId));
}

/**
 * Whether the service's Events and Deploys pages open on Render's spin-down
 * notice, from the cache (w4/m727): its own read or the services list names
 * its type, plan and suspension. False while no cached read has, so a frame
 * never draws a notice its page may not have.
 */
export function useCachedFreeSpinDown(serviceId: string): boolean {
  const service = useCachedService(serviceId);
  return showsFreeSpinDownNotice(
    service?.type
      ? {
          type: service.type,
          plan: service.plan,
          runningPlan: service.runningPlan,
          suspended: isSuspended(service.suspended ?? null),
        }
      : null,
  );
}

/**
 * Whether the service's Metrics page is Render's Free one, from the cache
 * (w4/m728): its own read or the services list names its type and plan.
 * False while neither has, so the frame never draws a card its page may not
 * have.
 */
export function useCachedFreeMetricsCard(serviceId: string): boolean {
  const service = useCachedService(serviceId);
  return showsFreeMetricsCard(
    service?.type
      ? {
          type: service.type,
          plan: service.plan,
          runningPlan: service.runningPlan,
        }
      : null,
  );
}

/**
 * Whether the service's Disk tab opens Render's upgrade dialog and its
 * sidebar marks it, from the cache (w1/m693): its own read or the services
 * list names its type and plan. False while neither has, so a frame never
 * leaves out a card its page may have. The Shell tab's follows the running
 * plan instead (`useCachedServiceShellAccess`, w5/m928).
 */
export function useCachedUpgradeDialog(serviceId: string): boolean {
  return opensUpgradeDialog(useCachedService(serviceId));
}

/**
 * Which Secret Files card the service's Environment page draws, from the
 * cache, so the page's frame lays out that card's description (w1/211). Null
 * while no cached read has named the service's runtime.
 */
export function useCachedSecretFilesAccess(
  serviceId: string,
): SecretFilesAccess | null {
  const service = useCachedService(serviceId);
  if (!service?.type || service.runtime === undefined) return null;
  return secretFilesAccess({
    type: service.type,
    runtime: service.runtime,
    buildSourceId: service.buildSourceId,
  });
}

/**
 * The service's name from the cache, which the header's loading frame lays
 * out invisibly so its first row wraps where the ready one does (w3/m555),
 * and the sidebar and breadcrumb show while the read loads (w3/119). It is
 * the name the ready view shows (`toServiceView`): a renamed service's
 * display name, else its name. Null while no cached read has named it.
 */
export function useCachedServiceName(serviceId: string): string | null {
  const service = useCachedService(serviceId);
  return service?.displayName?.trim() || service?.name || null;
}

/** The source facts the service header draws beside its Service ID. */
export interface CachedServiceSource {
  /** It builds from a repository: the header shows the repository and branch. */
  repository: boolean;
  /** It pulls its image with a registry credential, which the header names. */
  registryCredential: boolean;
  /** A cron job: its header's action is Trigger Run and its facts are the
   *  two "Runs …" lines (w3/m555). */
  cron: boolean;
  /** While it is suspended, which notice its header then has in place of
   *  any action (w3/107, w3/125); null while it runs. */
  suspendedNotice: SuspendedNoticeKind | null;
  /** Render's Auto-Deploy disabled banner reason (w35/m1083): rollback or
   *  manual_deploy when active and not suspended/cron; null otherwise. */
  autoDeployDisabledReason?: AutoDeployDisabledBannerReason | null;
  /** Asleep: the header draws Render's "Sleeping to save resources" line
   *  under its facts (w1/205). */
  sleeping?: boolean;
  /** Its wire type, which a crash-looped service's Resume names (w3/125). */
  type?: string | null;
  /** The words of the row's items, where the cache has them: the service's
   *  id, its repository and branch, its live URL. The frame lays them out
   *  invisibly, so the row wraps where the ready one does (w3/112); an item
   *  whose words are absent keeps its fixed bar. */
  id?: string | null;
  repo?: string | null;
  branch?: string | null;
  url?: string | null;
}

/**
 * Which source facts the header will show, from the cache, so its loading
 * frame wraps where the ready header does (w3/094): an image-backed service
 * has no repository item, and its row is a line shorter at some widths. Null
 * while no cached read has said whether the service has a repository.
 */
export function useCachedServiceSource(
  serviceId: string,
): CachedServiceSource | null {
  const service = useCachedService(serviceId);
  const { currentWorkspace } = useWorkspace();
  if (service?.repo === undefined) return null;
  const suspended = isSuspended(service.suspended ?? null);
  const cron = service.type != null && isCronType(service.type);
  return {
    repository: Boolean(service.repo),
    registryCredential: Boolean(service.registryCredentialId),
    cron,
    suspendedNotice: suspended
      ? suspendedNoticeKindFor(
          service.suspenders,
          service.billingSuspension,
          currentWorkspace?.plan,
        )
      : null,
    autoDeployDisabledReason:
      !suspended && !cron
        ? autoDeployDisabledBanner({
            autoDeploy: service.autoDeploy ?? null,
            autoDeployDisabledReason:
              "autoDeployDisabledReason" in service
                ? (service.autoDeployDisabledReason ?? null)
                : null,
          })
        : null,
    sleeping: isSleeping({
      suspended,
      phase: service.phase ?? "",
      type: service.type ?? "",
      plan: service.plan ?? null,
    }),
    type: service.type ?? null,
    id: service.id ?? null,
    repo: service.repo || null,
    branch: service.branch ?? null,
    url: service.url ?? null,
  };
}

/** The service's newest deploy as the cache holds it, for the header's
 *  loading frame. */
export interface CachedLatestDeploy {
  /** Its status, which the frame lays its badge out in. */
  status: string;
  /** The ready header opens with its Instances fact (w1/168): the deploy is
   *  one Render's most-recent-deploy bar shows, and the cached service runs
   *  more than one instance or autoscales. */
  instances: boolean;
}

/**
 * The service's newest deploy from the cache, the read the header's deploy
 * badge makes (useLatestDeploy): the ready header opens with it, so its
 * loading frame lays the badge and the Instances fact out as the header will.
 * Null while no read has named it.
 */
export function useCachedLatestDeploy(
  serviceId: string,
): CachedLatestDeploy | null {
  const client = useApolloClient();
  const service = useCachedService(serviceId);
  const status = client.cache
    .readQuery({
      query: DeploysDocument,
      variables: latestDeployVariables(serviceId),
      returnPartialData: true,
    })
    ?.deploys?.find((deploy) => !!deploy?.id)?.status;
  const autoscaling = client.cache.readQuery({
    query: AutoscalingConfigDocument,
    variables: { id: serviceId },
    returnPartialData: true,
  })?.autoscalingConfig;
  if (!status) return null;
  return {
    status,
    instances:
      scalingBarShows(status, false) &&
      supportsScalingType(deriveServiceType(service?.type ?? "")) &&
      scalesOut(service?.replicas ?? null, autoscaling),
  };
}
