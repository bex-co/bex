import type { DocumentNode } from "graphql";
import { titleLoaderFetchPolicy } from "@/common/lib/document-head";
import { prefetchInParallel } from "@/common/lib/prefetch";
import type { RouterContext } from "@/common/types/router-context";
import {
  DefaultDataCenterDocument,
  FirstServiceCreationCompletedDocument,
  GitConnectionsDocument,
  ProjectsDocument,
  SandboxGroupsDocument,
  ServicesDocument,
} from "@/graphql/definitions";

/**
 * A create page's loader: warms what its form reads on mount — the plan
 * catalog, the workspace's projects (the Project row), whether this is its
 * first resource, for a form that may then have no such row (w1/m686), and,
 * for a page with a source picker, the Git connection — so a hover on the New
 * menu or the type switcher preloads them and the page opens complete instead
 * of drawing its plan and source skeletons (prefetch.ts). The repository list
 * is left to the page: bex-api refuses it to a viewer and records the denial,
 * and the loader cannot tell the role.
 *
 * The Git connection goes in a request of its own: the page's loading frame
 * draws the repository list or the Connect GitHub prompt from it, read from
 * the cache (w1/189), so it must not wait for the batch's slower reads.
 */
export function prefetchCreatePage(
  {
    context,
    cause,
  }: { context: RouterContext; cause: "preload" | "enter" | "stay" },
  {
    catalog,
    framed = false,
    git = false,
    firstResource = false,
    services = false,
    sandboxGroups = false,
    dataCenter = false,
  }: {
    catalog?: DocumentNode;
    /** The page's loading frame reserves rows from the catalog, read from the
     *  cache (the Postgres and Key Value forms, w1/182): it goes in a request
     *  of its own, so it lands without waiting for the batch's slower reads
     *  (an environment URL's environments). */
    framed?: boolean;
    git?: boolean;
    /** The form may be the workspace's first resource's: no environment is
     *  chosen by its URL. */
    firstResource?: boolean;
    /** The form lists the workspace's services to pick from (New Build
     *  Source's Link Services card), and its frame draws them from the cache
     *  (w1/247). */
    services?: boolean;
    /** The form opens with a name none of the workspace's sandbox groups has
     *  (New Sandbox Group, w3-routine/387). */
    sandboxGroups?: boolean;
    /** The form states the data center a new resource runs in
     *  (CreateDataCenterField, w10/m1021). Its answer is the same for every
     *  workspace and never changes, so it is read from the cache once held. */
    dataCenter?: boolean;
  },
): Promise<void> {
  const ownerId = context.workspaceId;
  const fetchPolicy = titleLoaderFetchPolicy(cause);
  const query =
    (
      document: DocumentNode,
      variables?: { ownerId: string },
      unbatched = false,
    ) =>
    () =>
      context.client.query({
        query: document,
        variables,
        fetchPolicy,
        errorPolicy: "none",
        ...(unbatched ? { context: { unbatched } } : {}),
      });
  return prefetchInParallel([
    ...(catalog ? [query(catalog, undefined, framed)] : []),
    ...(dataCenter
      ? [
          () =>
            context.client.query({
              query: DefaultDataCenterDocument,
              fetchPolicy: "cache-first",
              errorPolicy: "none",
            }),
        ]
      : []),
    ...(ownerId == null
      ? []
      : [
          query(ProjectsDocument, { ownerId }),
          ...(firstResource
            ? [query(FirstServiceCreationCompletedDocument, { ownerId })]
            : []),
          ...(services ? [query(ServicesDocument, { ownerId })] : []),
          ...(sandboxGroups ? [query(SandboxGroupsDocument, { ownerId })] : []),
          ...(git ? [query(GitConnectionsDocument, { ownerId }, true)] : []),
        ]),
  ]);
}
