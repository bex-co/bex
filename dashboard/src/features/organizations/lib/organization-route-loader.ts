import { OrganizationDocument } from "@/graphql/definitions";
import { titleLoaderFetchPolicy } from "@/common/lib/document-head";
import { isNotFoundError } from "@/common/lib/graphql-error";
import { prefetchInParallel } from "@/common/lib/prefetch";
import type { RouterContext } from "@/common/types/router-context";
import { readCachedOrganization } from "@/features/organizations/hooks/use-cached-organization";
import {
  toOrganizationRole,
  type OrganizationSection,
} from "@/features/organizations/types";

/**
 * The org routes' loader (w7/m464): every page reads the org, which names the
 * page and fills its header. Members also primes its list (but for a Guest)
 * and an Owner's pending invites, by the role the cache already gives the
 * caller (the org's own entry, else the caller's org list; w4/706), so the
 * page's hooks (`PRIMED_FETCH_POLICY`) render from the cache. Network on
 * entry and preload, the cache on a retained match (`titleLoaderFetchPolicy`).
 */
export function loadOrganizationRoute(
  {
    context: { client },
    params: { orgId },
    cause,
  }: {
    context: RouterContext;
    params: { orgId: string };
    cause: "preload" | "enter" | "stay";
  },
  section: OrganizationSection,
): Promise<void> {
  const fetchPolicy = titleLoaderFetchPolicy(cause);
  const reads: Array<() => Promise<unknown>> = [
    async () => {
      try {
        await client.query({
          query: OrganizationDocument,
          variables: { id: orgId },
          fetchPolicy,
          errorPolicy: "none",
        });
      } catch (err) {
        if (isNotFoundError(err)) {
          // Cache `{ organization: null }` only for a definitive
          // ORGANIZATION_NOT_FOUND so `useOrganization` (cache-first) draws
          // "Organization not found" on SSR and client navigations with no
          // second read, while server/transport errors stay out of the cache
          // and draw the read-failure card (w3/167).
          client.writeQuery({
            query: OrganizationDocument,
            variables: { id: orgId },
            data: { organization: null },
          });
        } else if (
          client.readQuery({
            query: OrganizationDocument,
            variables: { id: orgId },
          })?.organization === null
        ) {
          client.cache.evict({
            id: "ROOT_QUERY",
            fieldName: "organization",
            args: { id: orgId },
          });
        }
      }
    },
  ];
  if (section === "members") {
    const variables = { organizationId: orgId };
    const role = toOrganizationRole(
      readCachedOrganization(client, orgId)?.viewerRole,
    );
    // A Guest is refused the list (FORBIDDEN), which the cache does not keep.
    if (role !== "GUEST") {
      reads.push(async () => {
        const { OrganizationMembersDocument } =
          await import("@/graphql/documents/OrganizationMembersDocument");
        return client.query({
          query: OrganizationMembersDocument,
          variables,
          fetchPolicy,
          errorPolicy: "all",
        });
      });
    }
    if (role === "OWNER") {
      reads.push(async () => {
        const { OrganizationInvitesDocument } =
          await import("@/graphql/documents/OrganizationInvitesDocument");
        return client.query({
          query: OrganizationInvitesDocument,
          variables,
          fetchPolicy,
          errorPolicy: "all",
        });
      });
    }
  }
  return prefetchInParallel(reads);
}
