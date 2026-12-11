import { useCallback } from "react";
import { useQuery } from "@apollo/client/react";
import {
  CustomDomainCountsByServiceDocument,
  CustomDomainOwnerDocument,
  type CustomDomainCreateEligibilityReason,
} from "@/graphql/definitions";

/** How many services the popover lists; Render asks for one more to know
 *  whether to add "and more services". */
export const SERVICES_SHOWN = 10;

/** The plan's custom domains once the workspace has used them all (Render's
 *  `limitReached`): `used` counted against `limit` included, and what each
 *  domain beyond them costs a month (`"0.175"`), null while bex charges none
 *  (the custom-domain meter is held). */
export interface CustomDomainLimit {
  used: number;
  limit: number;
  monthlyCostUsd: string | null;
}

export interface CustomDomainOwnerState {
  /** Why the next add would be refused, null while it would be allowed or
   *  the answer is not in yet. */
  refusal: CustomDomainCreateEligibilityReason | null;
  /** Set once every included domain is used; null below the plan's limit,
   *  on Enterprise and where no plan applies. */
  limitReached: CustomDomainLimit | null;
  refetch: () => void;
}

/**
 * Reads Render's `owner(ownerId)` for the Custom Domains section (w4/m967):
 * whether one more domain may be added (`customDomainCreateEligibility`,
 * decided by the gates the add itself runs) and the workspace's counted
 * domains against its plan.
 */
export function useCustomDomainOwner(
  ownerId: string | null | undefined,
): CustomDomainOwnerState {
  const { data, refetch } = useQuery(CustomDomainOwnerDocument, {
    variables: { ownerId: ownerId ?? "" },
    skip: !ownerId,
    fetchPolicy: "cache-and-network",
  });
  const refetchOwner = useCallback(() => {
    if (ownerId) void refetch();
  }, [ownerId, refetch]);
  const owner = data?.owner;
  const eligibility = owner?.customDomainCreateEligibility;
  const usage = owner?.usage.customDomains;
  return {
    refusal: eligibility && !eligibility.allowed ? eligibility.reason : null,
    limitReached:
      usage && !usage.isUnlimited && usage.used >= usage.limit
        ? {
            used: usage.used,
            limit: usage.limit,
            monthlyCostUsd: usage.monthlyCostUsd,
          }
        : null,
    refetch: refetchOwner,
  };
}

export interface ServiceDomainCount {
  id: string;
  name: string;
  count: number;
}

/**
 * The workspace's services with counted custom domains, the most first
 * (Render's `customDomainCountsByService`). Only an open popover mounts it, so
 * it is read once the plan's domains are all used, as Render's section does.
 * `hasMore` says there are more than the SERVICES_SHOWN listed.
 */
export function useCustomDomainCountsByService(ownerId: string): {
  services: ServiceDomainCount[];
  hasMore: boolean;
} {
  const { data } = useQuery(CustomDomainCountsByServiceDocument, {
    variables: { ownerId, limit: SERVICES_SHOWN + 1 },
    fetchPolicy: "cache-first",
  });
  const rows = data?.customDomainCountsByService ?? [];
  return {
    services: rows.slice(0, SERVICES_SHOWN).map(({ count, service }) => ({
      id: service.id,
      name: service.name,
      count,
    })),
    hasMore: rows.length > SERVICES_SHOWN,
  };
}
