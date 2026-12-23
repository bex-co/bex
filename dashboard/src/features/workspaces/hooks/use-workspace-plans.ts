import { useQuery } from "@apollo/client/react";
import { WorkspacePlansDocument } from "@/graphql/definitions";
import type { WorkspacePlanFacts } from "@/features/workspaces/lib/plan-comparison";

export type { WorkspacePlanFacts };

export interface UseWorkspacePlansResult {
  /** Every plan's facts by id, from bex-api's `workspacePlans` catalog. */
  catalog: ReadonlyMap<string, WorkspacePlanFacts>;
  /** The metered price of one extra custom domain, formatted ("$0.175");
   *  empty until the catalog answers or when it prices none. */
  customDomainPrice: string;
  /** True until the catalog answer is known. */
  loading: boolean;
  /** True when the read failed, so callers can degrade cleanly. */
  failed: boolean;
}

/**
 * The workspace plan facts the plan pages compare, read from bex-api so the
 * confirmation renders the numbers bex enforces (seats, included domains,
 * retention, kept builds, gates, the extra-domain price) rather than a
 * hand-kept dashboard copy. Network-only, like the plan-change effects:
 * a cached catalog would render a stale price after a pricing change.
 */
export function useWorkspacePlans(): UseWorkspacePlansResult {
  const { data, loading, error } = useQuery(WorkspacePlansDocument, {
    fetchPolicy: "network-only",
    errorPolicy: "all",
  });
  const plans = data?.workspacePlans ?? [];
  const catalog = new Map(plans.map((plan) => [plan.id, plan]));
  const priceUsd =
    plans.find((plan) => plan.customDomainPriceUsd)?.customDomainPriceUsd ??
    null;
  return {
    catalog,
    customDomainPrice: priceUsd ? `$${priceUsd}` : "",
    loading,
    failed: Boolean(error) && !data?.workspacePlans,
  };
}
