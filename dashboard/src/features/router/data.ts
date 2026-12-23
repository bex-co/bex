import { useApolloClient, useQuery, useMutation } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { useWorkspace } from "@/features/workspaces/context";
import {
  RouterOverviewDocument,
  RouterAccessKeyDocument,
  CreateRouterKeyDocument as CreateDocument,
  UpdateRouterKeyDocument as UpdateDocument,
  DeleteRouterKeyDocument as DeleteDocument,
  type RouterOverviewQuery,
} from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
export type RouterOverview = NonNullable<RouterOverviewQuery["routerOverview"]>;
export type RouterKey = RouterOverview["keys"][number];
export type RouterKeyOptions = Omit<
  NonNullable<RouterKey["options"]>,
  "__typename"
>;

export function useRouterOverview() {
  const { currentWorkspaceId } = useWorkspace();
  const ownerId = currentWorkspaceId ?? "";
  const query = useKeptAnswer(
    useQuery(RouterOverviewDocument, {
      variables: { ownerId },
      skip: !ownerId,
      fetchPolicy: "no-cache",
      pollInterval: RESOURCE_POLL_INTERVAL_MS,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );
  const client = useApolloClient();
  const [create] = useMutation(CreateDocument);
  const [update] = useMutation(UpdateDocument);
  const [remove] = useMutation(DeleteDocument);
  return {
    ...query,
    overview: query.data?.routerOverview ?? undefined,
    ownerId,
    // The list carries each key masked: the whole key is its own read, made
    // when the member reveals or copies it and never kept in Apollo's cache.
    reveal: async (id: string) => {
      const result = await client.query({
        query: RouterAccessKeyDocument,
        variables: { ownerId, id },
        fetchPolicy: "no-cache",
        errorPolicy: "none",
      });
      const accessKey = result.data?.routerAccessKey;
      if (!accessKey) throw new Error("Router key read failed");
      return accessKey;
    },
    create: async (name: string) => {
      const result = await create({ variables: { ownerId, name } });
      if (!result.data?.createRouterKey)
        throw new Error("Router mutation failed");
      // The mutation already succeeded; a refresh error belongs to the page retry.
      await query.refetch().catch(() => undefined);
    },
    update: async (id: string, name: string, options: RouterKeyOptions) => {
      const result = await update({
        variables: { ownerId, id, name, ...options },
      });
      if (!result.data?.updateRouterKey)
        throw new Error("Router mutation failed");
      // The mutation already succeeded; a refresh error belongs to the page retry.
      await query.refetch().catch(() => undefined);
    },
    remove: async (id: string) => {
      const result = await remove({ variables: { ownerId, id } });
      if (!result.data?.deleteRouterKey)
        throw new Error("Router mutation failed");
      // The mutation already succeeded; a refresh error belongs to the page retry.
      await query.refetch().catch(() => undefined);
    },
  };
}
