import { useCallback, useMemo, useState } from "react";
import { useMutation, useQuery } from "@apollo/client/react";
import {
  ApproveBlueprintDocument,
  BlueprintSyncDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { useBlueprintSyncWatch } from "./use-blueprint-sync-watch";
import { skipPollWhenHidden } from "@/common/lib/polling";
import {
  hasGraphQLErrorCode,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import { usePaymentRequiredGate } from "@/features/usage/context/payment-required-context";
import { isPaymentOnboardingCancelled } from "@/features/usage/context/payment-required-error";
import { toBlueprintSyncDetailView } from "@/features/blueprints/lib/views";
import {
  isApplyingSyncState,
  isSettledSyncState,
} from "@/features/blueprints/lib/sync-state";
import type {
  BlueprintManualEnvVar,
  BlueprintSyncDetailView,
} from "@/features/blueprints/types";

/** manualEnvVarKey names one required value in the Approve form. */
export function manualEnvVarKey(v: BlueprintManualEnvVar): string {
  return `${v.serviceName}/${v.key}`;
}

export interface UseBlueprintSyncResult {
  sync: BlueprintSyncDetailView | null;
  loading: boolean;
  error: Error | undefined;
  refetch: () => void;
  approving: boolean;
  /** The last Approve's failure, Render's inline alert; null otherwise. */
  approveError: string | null;
  /** Applies the waiting plan with values keyed by `manualEnvVarKey`. One that
   * is blank or absent leaves its variable unset, as on Create Blueprint. */
  approve: (values: Record<string, string>) => Promise<void>;
}

/**
 * One sync of a Blueprint for its page (w3/m678), Render's iacExecution
 * query: read until it settles, fast while it applies, so the page follows a
 * sync to its end without a reload (Render subscribes until success or
 * error). Approve applies a waiting plan, bound to this sync's id so a plan
 * made since is refused, not applied (w5/m384).
 */
export function useBlueprintSync(
  blueprintId: string,
  syncId: string,
  ownerId?: string | null,
): UseBlueprintSyncResult {
  const { t } = useTranslations();
  const query = useQuery(BlueprintSyncDocument, {
    variables: { id: blueprintId, syncId, ...(ownerId ? { ownerId } : {}) },
    fetchPolicy: "no-cache",
    errorPolicy: "all",
    skipPollAttempt: skipPollWhenHidden,
  });
  const { data, loading, error, refetch } = query;
  const sync = useMemo(
    () =>
      data?.blueprintSync?.id
        ? toBlueprintSyncDetailView(data.blueprintSync)
        : null,
    [data],
  );
  useBlueprintSyncWatch(
    query,
    blueprintId,
    ownerId,
    syncId,
    !!sync && !isSettledSyncState(sync.state),
    !!sync && isApplyingSyncState(sync.state),
  );

  // Approving applies the plan: the Blueprint's status, its history and this
  // sync all move, so each is read again.
  const [approveMutation] = useMutation(ApproveBlueprintDocument, {
    refetchQueries: ["BlueprintSync", "Blueprint", "BlueprintSyncs"],
  });
  const paymentGate = usePaymentRequiredGate();
  const review = JSON.stringify([ownerId, blueprintId, syncId]);
  const [approval, setApproval] = useState<{
    review: string;
    pending: boolean;
    error: string | null;
  } | null>(null);
  const approve = useCallback(
    async (values: Record<string, string>) => {
      if (sync?.state !== "created") return;
      const request = { review, pending: true, error: null };
      setApproval(request);
      let failure: string | null = null;
      try {
        await paymentGate.run(() =>
          approveMutation({
            variables: {
              id: blueprintId,
              syncId: sync.id,
              ...(ownerId ? { ownerId } : {}),
              manualEnvVars: sync.requiredManualEnvVars.map((v) => {
                const value = values[manualEnvVarKey(v)];
                return value ? { ...v, value } : { ...v, leaveUnset: true };
              }),
            },
          }),
        );
      } catch (err) {
        if (isPaymentOnboardingCancelled(err)) return;
        failure = hasGraphQLErrorCode(err, "BLUEPRINT_PLAN_CHANGED")
          ? t("blueprints.plannedChanged")
          : mutationErrorMessage(err, t("blueprints.syncApproveFailed"));
      } finally {
        setApproval((prev) =>
          prev === request ? { review, pending: false, error: failure } : prev,
        );
      }
    },
    [approveMutation, blueprintId, ownerId, paymentGate, review, sync, t],
  );

  return {
    sync,
    loading: loading && !sync,
    error,
    refetch: () => void refetch().catch(() => undefined),
    approving: approval?.review === review && approval.pending,
    approveError: approval?.review === review ? approval.error : null,
    approve,
  };
}
