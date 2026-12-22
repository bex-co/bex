import { useCallback, useRef, useState } from "react";
import { useApolloClient, useMutation } from "@apollo/client/react";
import {
  LinkedServicesDocument,
  TriggerBuildDocument,
} from "@/graphql/definitions";
import { relayableReason } from "@/common/lib/graphql-error";
import {
  deployResults,
  notStartedCount,
  refusedResults,
  type DeployResults,
} from "@/features/build-sources/lib/linked-services";
import { mapBuildSourceBuild } from "@/features/build-sources/types";

/** What one Rebuild and deploy did. */
export interface DeployAttempt {
  /** The build it started; null when the build was refused. */
  buildId: string | null;
  results: DeployResults;
  /**
   * Null when the build started. Otherwise the server's reason for refusing
   * it, "" when it gave none worth showing.
   */
  error: string | null;
}

/** What the build itself takes: Render's clearCache and the commit Build a
 *  specific commit chose (w2/m862). Unset builds the branch head, with the
 *  cache. */
export interface BuildOptions {
  clearCache?: boolean;
  commitId?: string;
}

export interface RebuildAndDeployState {
  /**
   * Builds the source once and deploys the build to `serviceIds`, or to none
   * when it is empty. Resolves null when a run is already in flight.
   */
  start: (
    serviceIds: string[],
    options?: BuildOptions,
  ) => Promise<DeployAttempt | null>;
  /** Every service's latest result, across the dialog's attempts. */
  results: DeployResults;
  buildError: string | null;
  running: boolean;
  reset: () => void;
}

/**
 * Render's BuildAndDeployLinkedServices, behind its "Rebuild and deploy"
 * (w3/177) and a Build Source's Build a specific commit and Clear build cache
 * & build (w2/m862): one build of a Build Source, deployed to the linked
 * services chosen (`deploy.serviceScope: custom`), or to none
 * (`serviceScope: none`). It reports each service's result (started, queued
 * behind a deploy in progress, or not started) instead of toasting, and after
 * a deploy that did not start reads the dialog's rows again, since a service
 * suspended meanwhile can no longer be chosen.
 */
export function useRebuildAndDeploy(
  buildSourceId: string,
  afterAttempt?: (attempt: DeployAttempt) => Promise<unknown>,
): RebuildAndDeployState {
  const client = useApolloClient();
  const [mutate] = useMutation(TriggerBuildDocument);
  const [results, setResults] = useState<DeployResults>({});
  const [buildError, setBuildError] = useState<string | null>(null);
  const [running, setRunning] = useState(false);
  const inFlight = useRef(false);

  const attemptOnce = useCallback(
    async (
      serviceIds: string[],
      { clearCache, commitId }: BuildOptions,
    ): Promise<DeployAttempt> => {
      try {
        const { data } = await mutate({
          variables: {
            buildSourceId,
            ...(commitId !== undefined && { commitId }),
            ...(clearCache !== undefined && {
              clearCache: clearCache ? "clear" : "do_not_clear",
            }),
            deploy:
              serviceIds.length === 0
                ? { serviceScope: "none" }
                : { serviceScope: "custom", serviceIds },
          },
        });
        const raw = data?.triggerBuild;
        const build = mapBuildSourceBuild(raw, buildSourceId);
        if (!build) {
          return {
            buildId: null,
            results: refusedResults(serviceIds, ""),
            error: "",
          };
        }
        return {
          buildId: build.id,
          results: deployResults(serviceIds, {
            ...build,
            queuedServices: (raw?.queuedServices ?? []).flatMap((queued) =>
              queued?.serviceId ? [{ serviceId: queued.serviceId }] : [],
            ),
          }),
          error: null,
        };
      } catch (err) {
        const reason = relayableReason(err);
        return {
          buildId: null,
          results: refusedResults(serviceIds, reason),
          error: reason,
        };
      }
    },
    [buildSourceId, mutate],
  );

  const start = useCallback(
    async (serviceIds: string[], options: BuildOptions = {}) => {
      if (inFlight.current) return null;
      inFlight.current = true;
      setRunning(true);
      setBuildError(null);
      try {
        setResults((previous) => ({
          ...previous,
          ...Object.fromEntries(
            serviceIds.map((id) => [id, { status: "starting" } as const]),
          ),
        }));
        const attempt = await attemptOnce(serviceIds, options);
        setResults((previous) => ({ ...previous, ...attempt.results }));
        setBuildError(attempt.error);
        const followUps: Promise<unknown>[] = [];
        if (notStartedCount(attempt.results) > 0) {
          followUps.push(
            client.refetchQueries({ include: [LinkedServicesDocument] }),
          );
        }
        if (afterAttempt) followUps.push(afterAttempt(attempt));
        await Promise.all(followUps.map((p) => p.catch(() => undefined)));
        return attempt;
      } finally {
        inFlight.current = false;
        setRunning(false);
      }
    },
    [afterAttempt, attemptOnce, client],
  );

  const reset = useCallback(() => {
    setResults({});
    setBuildError(null);
  }, []);

  return { start, results, buildError, running, reset };
}
