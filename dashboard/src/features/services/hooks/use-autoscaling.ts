import { useCallback, useState } from "react";
import type { ApolloClient } from "@apollo/client";
import { useApolloClient, useQuery, useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import {
  AutoscalingConfigDocument,
  MetricsDocument,
  SetAutoscalingDocument,
  DisableAutoscalingDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";

// Refreshes active CPU_TARGET / MEMORY_TARGET reads for this service so the
// Compute page's Recent Metrics target lines update right after save/disable
// without waiting for the 24-minute live-range tick (w6/232).
function refreshAutoscaleTargets(client: ApolloClient, serviceId: string) {
  const reads = client.refetchQueries({
    include: [MetricsDocument],
    onQueryUpdated: (query) => {
      const q = (
        query.variables as {
          query?: {
            name?: string;
            filters?: Array<{ field?: string; values?: string[] }>;
          };
        }
      )?.query;
      return (
        (q?.name === "CPU_TARGET" || q?.name === "MEMORY_TARGET") &&
        Boolean(
          q.filters?.some(
            (f) => f.field === "RESOURCE" && f.values?.includes(serviceId),
          ),
        )
      );
    },
  });
  void reads.catch(() => undefined);
}

export interface AutoscalingFormValues {
  minInstances: number;
  maxInstances: number;
  targetCPUPercent?: number | null;
  targetMemoryPercent?: number | null;
}

export interface UseAutoscalingResult {
  enabled: boolean;
  loading: boolean;
  saving: boolean;
  minInstances: number;
  maxInstances: number;
  targetCPUPercent: number | null;
  targetMemoryPercent: number | null;
  /** Autoscaling is on but paused: utilization metrics are unavailable (w4/m364). */
  metricsUnavailable: boolean;
  save: (values: AutoscalingFormValues) => Promise<boolean>;
  disable: () => Promise<boolean>;
}

/** `skip`: a service that cannot scale (a cron job) has no config to read. */
export function useAutoscaling(
  serviceId: string,
  { skip = false }: { skip?: boolean } = {},
): UseAutoscalingResult {
  const { t } = useTranslations();
  const client = useApolloClient();
  const [saving, setSaving] = useState(false);

  const { data, loading } = useQuery(AutoscalingConfigDocument, {
    variables: { id: serviceId },
    skip,
  });

  const [mutateSet] = useMutation(SetAutoscalingDocument);
  const [mutateDisable] = useMutation(DisableAutoscalingDocument);

  const cfg = data?.autoscalingConfig;

  const save = useCallback(
    async (values: AutoscalingFormValues) => {
      setSaving(true);
      try {
        await mutateSet({
          variables: {
            id: serviceId,
            minInstances: values.minInstances,
            maxInstances: values.maxInstances,
            targetCPUPercent: values.targetCPUPercent ?? undefined,
            targetMemoryPercent: values.targetMemoryPercent ?? undefined,
          },
          refetchQueries: [
            { query: AutoscalingConfigDocument, variables: { id: serviceId } },
          ],
        });
        refreshAutoscaleTargets(client, serviceId);
        toast.success(t("services.scalingSaved"));
        return true;
      } catch (err) {
        toast.error(mutationErrorMessage(err, t("services.scalingError")));
        return false;
      } finally {
        setSaving(false);
      }
    },
    [client, mutateSet, serviceId, t],
  );

  const disable = useCallback(async () => {
    setSaving(true);
    try {
      await mutateDisable({
        variables: { id: serviceId },
        refetchQueries: [
          { query: AutoscalingConfigDocument, variables: { id: serviceId } },
        ],
      });
      refreshAutoscaleTargets(client, serviceId);
      toast.success(t("services.scalingDisabled"));
      return true;
    } catch (err) {
      toast.error(mutationErrorMessage(err, t("services.scalingError")));
      return false;
    } finally {
      setSaving(false);
    }
  }, [client, mutateDisable, serviceId, t]);

  return {
    enabled: cfg?.enabled ?? false,
    loading,
    saving,
    minInstances: cfg?.minInstances ?? 1,
    maxInstances: cfg?.maxInstances ?? 3,
    targetCPUPercent: cfg?.targetCPUPercent ?? null,
    targetMemoryPercent: cfg?.targetMemoryPercent ?? null,
    metricsUnavailable: cfg?.metricsUnavailable ?? false,
    save,
    disable,
  };
}
