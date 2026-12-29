import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import {
  RestartServerDocument,
  TriggerDeployDocument,
} from "@/graphql/definitions";
import { DEPLOY_REFETCH_QUERIES } from "@/common/lib/fetch-policy";
import { refetchAfterWrite } from "@/common/lib/refetch-after-write";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { useAskForProtectedConfirmation } from "@/common/providers/protected-retry-context";
import {
  ProtectedConfirmationDismissed,
  withProtectedRetry,
} from "@/features/services/lib/protected-confirmation";

const REFETCH_DEPLOYS = refetchAfterWrite(DEPLOY_REFETCH_QUERIES);

export interface TriggerOptions {
  /** Pin the build to a specific Git ref instead of Branch HEAD. Repo-backed only. */
  commitId?: string;
  /** Deploy a specific succeeded build (`bld-…`) from the linked Build Source. */
  buildId?: string;
  /**
   * "deploy_only" deploys the commit of the service's newest deploy again, on
   * its stored build when there is one (cannot be combined with commitId, imageUrl,
   * clearCache "clear", or buildId).
   * Omit or pass "build_and_deploy" for the branch's latest commit.
   */
  deployMode?: string;
  /**
   * Render's "clear" | "do_not_clear" enum ("Clear build cache and deploy").
   * With the operator's build cache on (BEX_BUILD_CACHE=s3 in production,
   * w9/m492), "clear" purges the service's cached layers, rebuilds without
   * them and caches the fresh build (w7/m88). With the gate off both values
   * are no-ops (ephemeral Jobs start empty).
   */
  clearCache?: string;
  /**
   * Turn auto-deploy off in the same write that pins `commitId`, as Render's
   * dashboard "Deploy a specific commit" does (w4/m431). Needs `commitId`.
   */
  disableAutoDeploy?: boolean;
  /**
   * Toast only a failure, and keep it until it is closed: Render's Manual
   * Build opens the new build instead of toasting it (w3/m643). Manual
   * Deploy leaves it off and toasts both.
   */
  toastOnlyFailure?: boolean;
  /**
   * Open the service's Deploys list. With it, a deploy that waits behind the
   * one in progress (status "queued", Overlapping Deploy Policy Wait) shows
   * Render's info toast "Deploy will start after the current deploy
   * completes." with this as its link, and resolves null, so the caller stays
   * on the page (w4/m993).
   */
  onViewDeploys?: () => void;
}

export interface UseTriggerDeployResult {
  /** True while the deploy mutation (and its Events refetch) is in flight. */
  deploying: boolean;
  /**
   * Trigger a manual deploy of `serviceId`, toasting the outcome (only a
   * failure with `toastOnlyFailure`). Resolves the
   * new deploy's id on success (w9/m1/t004 — callers navigate to its page), or
   * null on failure (the toast already reported it; the caller shouldn't also
   * navigate).
   */
  trigger: (serviceId: string, opts?: TriggerOptions) => Promise<string | null>;
  /**
   * Restart `serviceId` on the commit or image it is running (`restartServer`,
   * w1/m148), toasting the outcome. Resolves the deploy id it opens, or null
   * on failure — the same contract as `trigger`.
   */
  restart: (serviceId: string) => Promise<string | null>;
}

/**
 * Render's header-level "Manual Deploy" verb. It lives in the service header
 * (not on the Events tab), but the Events list and the deploy history are what
 * show its result, so the mutation refetches exactly DEPLOY_REFETCH_QUERIES
 * after success rather than every active query (which refetched 6-10 queries
 * per trigger, including unrelated polling lists).
 *
 * "Restart service" is a separate mutation, not a parameter-free trigger: a
 * trigger builds the branch head, while a restart keeps the running commit
 * (w1/m148). Both open a deploy-history row.
 */
export function useTriggerDeploy(): UseTriggerDeployResult {
  const { t } = useTranslations();
  const [triggerDeploy, { loading }] = useMutation(
    TriggerDeployDocument,
    REFETCH_DEPLOYS,
  );
  const [restartServer, { loading: restarting }] = useMutation(
    RestartServerDocument,
    REFETCH_DEPLOYS,
  );
  const askForConfirmation = useAskForProtectedConfirmation();

  async function restart(serviceId: string): Promise<string | null> {
    try {
      const { data } = await restartServer({ variables: { serviceId } });
      toast.success(t("services.restartServiceSuccess"));
      return data?.restartServer?.id ?? null;
    } catch (err) {
      toast.error(mutationErrorMessage(err, t("services.restartServiceError")));
      return null;
    }
  }

  async function trigger(
    serviceId: string,
    opts?: TriggerOptions,
  ): Promise<string | null> {
    try {
      // Deploying a specific commit swaps the running code, so a protected
      // environment asks for the server-issued phrase (w4/m176).
      const { data } = await withProtectedRetry(askForConfirmation, (confirm) =>
        triggerDeploy({
          variables: {
            serviceId,
            commitId: opts?.commitId,
            buildId: opts?.buildId,
            deployMode: opts?.deployMode,
            clearCache: opts?.clearCache,
            disableAutoDeploy: opts?.disableAutoDeploy,
            confirm,
          },
        }),
      );
      if (opts?.onViewDeploys && data?.triggerDeploy?.status === "queued") {
        toast.info(t("services.deployQueuedToast"), {
          action: {
            label: t("services.deployQueuedView"),
            onClick: opts.onViewDeploys,
          },
        });
        return null;
      }
      if (!opts?.toastOnlyFailure) {
        toast.success(t("services.triggerDeploySuccess"));
      }
      return data?.triggerDeploy?.id ?? null;
    } catch (err) {
      if (err instanceof ProtectedConfirmationDismissed) return null;
      toast.error(
        // Render's dashboard matches the refusal's sentence, and shows its
        // own copy (w4/m995).
        /git repository is empty/i.test(mutationErrorMessage(err, ""))
          ? t("services.deployRepoEmptyError")
          : mutationErrorMessage(err, t("services.triggerDeployError")),
        opts?.toastOnlyFailure
          ? { duration: Infinity, closeButton: true }
          : undefined,
      );
      return null;
    }
  }

  return { deploying: loading || restarting, trigger, restart };
}
