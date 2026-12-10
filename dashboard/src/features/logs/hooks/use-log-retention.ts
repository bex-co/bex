import { useCallback, useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useRefetchOnFocus } from "@/common/hooks/use-refetch-on-focus";
import { useTranslations } from "@/common/hooks/use-translations";
import type { RangeBound } from "@/features/metrics/lib/range";
import {
  proFeaturesPlan,
  workspacePlanNameKey,
} from "@/features/workspaces/types";
import { LogRetentionDocument } from "@/graphql/definitions";

const DAY_SECONDS = 24 * 60 * 60;

/** A log explorer's range bound, with the plan above the workspace's that
 *  keeps logs longer, none on the longest window: an empty custom range
 *  before the window suggests it (w4/819). */
export interface LogRangeBound extends RangeBound {
  upgradePlan?: string;
}

/**
 * The range bound a resource's log viewer applies (w9/m389): how far back its
 * workspace plan keeps logs, read from bex-api's `logRetention` — the same
 * floor every log read is clamped to — never from a client-side plan table.
 * The hint names the plan's window and, below the longest, the next plan's.
 *
 * The answer holds still between reads (the window's own floor slides on the
 * client's clock, `boundFloorMs`), so it is read once and again when the tab
 * regains focus, which is how an upgrade made elsewhere reaches an open page.
 * Undefined until it arrives, on an error, and where no plan applies (local
 * dev, no store): the picker is then unbounded, as the server is. An empty
 * `resource` asks nothing: a project view before its first page names one
 * (every resource of a project shares its workspace's plan, w3/m505).
 */
export function useLogRetentionBound(
  resource: string,
): LogRangeBound | undefined {
  const { t } = useTranslations();
  const retention = useLogRetention(resource);
  return useMemo(() => {
    if (!retention) return undefined;
    const planName = (plan: string) => {
      const key = workspacePlanNameKey(plan);
      return key ? t(key) : plan;
    };
    const kept = t("logs.retentionWindow", {
      count: retention.days,
      plan: planName(retention.plan),
    });
    const hint =
      retention.upgradePlan && retention.upgradeDays
        ? `${kept} ${t("logs.retentionUpgrade", {
            count: retention.upgradeDays,
            plan: planName(retention.upgradePlan),
          })}`
        : kept;
    return {
      maxSpanSeconds: retention.days * DAY_SECONDS,
      notBeforeMs: retention.visibleFrom
        ? Date.parse(retention.visibleFrom)
        : undefined,
      hint,
      upgradePlan: retention.upgradePlan ?? undefined,
    };
  }, [retention, t]);
}

/**
 * Whether the resource's workspace plan is known to have no HTTP request logs
 * (Hobby; Render: Pro and higher), read from the plan `logRetention` reports:
 * the plan bex-api's request-log gate applies to the same resource (w3/122).
 * False until the answer arrives and where no plan applies, where the
 * refusal's own plan notice still answers a request read.
 */
export function useRequestLogsLocked(resource: string): boolean {
  const plan = useLogRetention(resource)?.plan;
  return plan != null && !proFeaturesPlan(plan);
}

/** The resource's `logRetention` answer: read once, and again on focus.
 *  An empty `resource` asks nothing. */
export function useLogRetention(resource: string) {
  const { data, refetch } = useQuery(LogRetentionDocument, {
    variables: { resource },
    skip: !resource,
    errorPolicy: "all",
  });
  useRefetchOnFocus(
    useCallback(() => (resource ? refetch() : undefined), [resource, refetch]),
  );
  return data?.logRetention;
}
