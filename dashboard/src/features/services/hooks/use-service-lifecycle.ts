import { shownName } from "@/common/lib/utils/shown-name";
import { createElement, useCallback, useState, type ReactNode } from "react";
import { useMutation } from "@apollo/client/react";
import { useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import {
  SuspendServiceDocument,
  ResumeServiceDocument,
  RestartServerDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { isAdminOnlyRefusal } from "@/features/capabilities/lib/admin-only";
import { relayableReason } from "@/common/lib/graphql-error";
import { PLACEHOLDER_SENTINEL } from "@/common/lib/i18n-placeholder";
import { sleep } from "@/common/lib/utils/time";
import { NamedToast } from "@/features/services/components/named-toast";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import { deriveStatus } from "@/features/services/lib/status";
import type { ServiceView, LifecycleAction } from "@/features/services/types";
import {
  protectedConfirmationFromError,
  type ProtectedActionResult,
} from "@/features/services/lib/protected-confirmation";

/** The action currently in flight for a given service id (or null). */
export interface PendingLifecycle {
  id: string;
  action: LifecycleAction;
}

export interface UseServiceLifecycleOptions {
  /** Re-runs the services query and resolves the fresh list; used to poll. */
  refetch: () => Promise<ServiceView[]>;
  /** Poll cadence while waiting for the operator to converge. Default 2.5s. */
  pollIntervalMs?: number;
  /** Max polls before giving up (the UI still reflects the latest state). Default 12. */
  maxPolls?: number;
}

export type RunServiceAction = (
  action: LifecycleAction,
  service: ServiceView,
  confirmation?: string,
) => Promise<ProtectedActionResult>;

export interface UseServiceLifecycleResult {
  pending: PendingLifecycle | null;
  run: RunServiceAction;
}

// A service has converged once the observed state reflects the requested verb.
// suspend/resume flip `suspended`; restart rolls the pods and lands back on
// Running (the operator stamps a new template, Kubernetes rolls with no downtime).
// "running" reuses the sealed derivation (`deriveStatus`) so the phase-casing
// rule stays in lib/status.ts, not re-spelled here.
const CONVERGED: Record<LifecycleAction, (s: ServiceView) => boolean> = {
  suspend: (s) => s.suspended,
  resume: (s) => !s.suspended,
  restart: (s) => deriveStatus(s).key === "running",
};

/**
 * Wires the services list's row actions to bex-api's Render-named mutations
 * (`suspendService`/`resumeService`/`restartServer`). The patch is accepted
 * synchronously but the operator reconciles asynchronously, so after each verb
 * this polls the list until the row's observed state converges — the badge
 * reflects the operator, not an optimistic guess.
 *
 * `restartServer` opens a deploy-history row like every other rollout (w2/m30)
 * and restarts on the commit or image that is live, never the branch head
 * (w1/m148).
 *
 * A resume opens a deploy too, Render's service_resumed (w3/m643): as Render's
 * Resume service does, it toasts "<name> has been resumed." and opens the
 * deploy the mutation answers, staying put when it answers none (a Free web
 * service resumes without one, w5/m773); a failure toasts Render's "An error
 * occurred while resuming <name>. Please try again." A suspend toasts Render's
 * "<name> has been suspended." or "An error occurred while suspending <name>.
 * Please try again." (w1/m1200).
 */
export function useServiceLifecycle(
  opts: UseServiceLifecycleOptions,
): UseServiceLifecycleResult {
  const { refetch, pollIntervalMs = 2500, maxPolls = 12 } = opts;
  const { t } = useTranslations();
  const navigate = useNavigate();
  const [pending, setPending] = useState<PendingLifecycle | null>(null);

  const [suspend] = useMutation(SuspendServiceDocument);
  const [resume] = useMutation(ResumeServiceDocument, {
    // The resume's deploy joins the history and the Events feed.
    refetchQueries: ["ServiceEvents", "Deploys"],
  });
  const [restartServer] = useMutation(RestartServerDocument, {
    // Restart opens a deploy-history row, so refresh the active Events feed
    // and Deploys queries (history tab + the detail header's latest-deploy
    // chrome) wherever they're mounted.
    refetchQueries: ["ServiceEvents", "Deploys"],
  });
  // A resume resolves to the deploy it opened (Render's service_resumed),
  // null when it opened none; the other verbs open nothing to follow.
  const mutate: Record<
    LifecycleAction,
    (id: string, confirmation?: string) => Promise<string | null>
  > = {
    suspend: async (id, confirmation) => {
      await suspend({ variables: { id, confirm: confirmation } });
      return null;
    },
    resume: async (id) =>
      (await resume({ variables: { id } })).data?.resumeService
        ?.latestDeployId ?? null,
    restart: async (id) => {
      await restartServer({ variables: { serviceId: id } });
      return null;
    },
  };

  // Render's suspend and resume toasts set the name in bold.
  const named = (key: string, name: string): ReactNode =>
    createElement(NamedToast, {
      text: t(key, { name: PLACEHOLDER_SENTINEL }),
      name,
    });
  const succeeded: Record<LifecycleAction, (name: string) => ReactNode> = {
    suspend: (name) => named("services.toastSuspended", name),
    resume: (name) => named("services.toastResumed", name),
    restart: (name) => t("services.toastRestartSuccess", { name }),
  };
  const failed: Record<LifecycleAction, (name: string) => ReactNode> = {
    suspend: (name) => named("services.toastSuspendError", name),
    resume: (name) => named("services.toastResumeError", name),
    restart: (name) => t("services.toastError", { name }),
  };

  const pollUntilConverged = useCallback(
    async (action: LifecycleAction, id: string) => {
      const done = CONVERGED[action];
      for (let i = 0; i < maxPolls; i++) {
        await sleep(pollIntervalMs);
        const list = await refetch();
        const svc = list.find((s) => s.id === id);
        if (svc && done(svc)) return;
      }
    },
    [refetch, pollIntervalMs, maxPolls],
  );

  const run = useCallback(
    async (
      action: LifecycleAction,
      service: ServiceView,
      confirmation?: string,
    ) => {
      setPending({ id: service.id, action });
      try {
        const deployId = await mutate[action](service.id, confirmation);
        toast.success(succeeded[action](shownName(service.name, service.id)));
        if (deployId) {
          // The service reads suspended until this deploy is live (w5/m773),
          // so its page is what follows the resume, not the list's poll.
          void navigate({
            to: `${serviceBaseForType(service.type)}/$serviceId/deploys/$deployId`,
            params: { serviceId: service.id, deployId },
          });
        } else {
          await pollUntilConverged(action, service.id);
        }
        return { status: "success" } as const;
      } catch (err) {
        const requiredConfirmation = protectedConfirmationFromError(err);
        if (requiredConfirmation) {
          return {
            status: "confirmation_required",
            confirmation: requiredConfirmation,
          } as const;
        }
        // The server's refusal when it names one, else the verb's own
        // sentence (Render's, for a resume).
        toast.error(
          isAdminOnlyRefusal(err)
            ? t("capabilities.actionAdminOnly")
            : relayableReason(err) ||
                failed[action](shownName(service.name, service.id)),
        );
        return { status: "error" } as const;
      } finally {
        setPending(null);
      }
    },
    // mutate and the toast tables close over the stable mutate fns and t;
    // navigate and pollUntilConverged are stable.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [t, navigate, pollUntilConverged],
  );

  return { pending, run };
}
