import { useRef } from "react";
import type { TypedDocumentNode } from "@apollo/client";
import { useQuery } from "@apollo/client/react";
import { useLastAnswer } from "@/common/apollo/use-last-answer";
import { useForegroundPollInterval } from "@/common/hooks/use-recovery";

type PlanCatalog = {
  plans: ({ id: string | null; name: string | null } | null)[] | null;
};

/**
 * A datastore's plan by its name in the server's catalog, as on the dashboard.
 * Undefined until the catalog is read, so that the id does not flash; the id
 * for a plan that is not in it, and after a read that failed, until one answers.
 */
export function usePlanName(
  catalog: TypedDocumentNode<PlanCatalog, Record<string, never>>,
  id: string | null | undefined,
  { skip }: { skip: boolean },
): string | null | undefined {
  const read = useRef(false);
  const query = useQuery(catalog, {
    skip,
    fetchPolicy: "cache-first",
    notifyOnNetworkStatusChange: true,
    pollInterval: useForegroundPollInterval(),
    // Plans change with a release of the server: one answer is enough.
    skipPollAttempt: () => read.current,
  });
  const { data, error } = useLastAnswer(query);
  read.current = data !== undefined;
  if (!data && !error) return undefined;
  return data?.plans?.find((plan) => plan?.id === id)?.name || id;
}
