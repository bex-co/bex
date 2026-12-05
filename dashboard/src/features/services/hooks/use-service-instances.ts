import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useLastAnswer } from "@/common/hooks/use-last-answer";
import { ServiceInstancesDocument } from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";

export interface ServiceInstance {
  id: string;
  /** Whether a shell opens on it: a Ready instance of the release that
   *  serves. The SSH gateway refuses any other, a new release's included. */
  acceptsShell: boolean;
}

/**
 * A service's instances, from bex-api's `serviceInstances(id)`. `instances`
 * are the running ones, which a shell opens on (w1/m691): Render's Shell,
 * Logs, Metrics and Events share one list of those. `listed` also has the
 * ones still starting, and those that stopped accepting a shell.
 *
 * A read that fails keeps the last list, as Render's does: the Shell's open
 * session is on one of these, and a failed read says nothing about it.
 * `answered` turns true with the first read, even one that failed.
 *
 * `poll: false` reads it only when the caller asks, as Render's Shell does
 * (w1/199).
 */
export function useServiceInstances(
  id: string,
  { skip = false, poll = true }: { skip?: boolean; poll?: boolean } = {},
) {
  const { data, loading, refetch } = useQuery(ServiceInstancesDocument, {
    variables: { id },
    // A Logs tab reads them only for a service whose Shell can open (w3/m528).
    skip,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    pollInterval: poll ? RESOURCE_POLL_INTERVAL_MS : undefined,
    skipPollAttempt: skipPollWhenHidden,
  });

  // Null when the read failed, which keeps the last list. It changes only
  // when its instances do, whatever array holds them.
  const read = useLastAnswer(
    id,
    data?.serviceInstances?.flatMap<ServiceInstance>((instance) =>
      instance?.id
        ? { id: instance.id, acceptsShell: instance.acceptsShell }
        : [],
    ) ?? null,
    sameInstance,
  );
  const listed = read ?? NO_INSTANCES;
  const instances = useMemo(
    () => listed.filter((instance) => instance.acceptsShell),
    [listed],
  );

  return {
    instances,
    listed,
    answered: read !== null || (!skip && !loading),
    refetch,
  };
}

const NO_INSTANCES: ServiceInstance[] = [];

function sameInstance(a: ServiceInstance, b: ServiceInstance) {
  return a.id === b.id && a.acceptsShell === b.acceptsShell;
}
