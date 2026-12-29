import type {
  ApolloClient,
  OperationVariables,
  TypedDocumentNode,
} from "@apollo/client";
import { createPreloadable } from "@/common/lib/preloadable";

/**
 * A mutation only a click sends, whose document stays out of the chunk every
 * page loads before hydration. `preload` it once the button that sends it is
 * on its way, so that the click waits on bex-api alone. A document that will
 * not load rejects `send` as a failed request does, so a caller shows the one
 * error for both.
 */
export function createDeferredMutation<
  TData,
  TVariables extends OperationVariables,
>(load: () => Promise<TypedDocumentNode<TData, TVariables>>) {
  const chunk = createPreloadable(load);
  return {
    preload: () => void chunk.preload().catch(() => undefined),
    send: async (
      client: ApolloClient,
      options: Pick<ApolloClient.MutateOptions, "fetchPolicy"> & {
        variables: TVariables;
      },
    ) => {
      // A preload still pending at the click can fail after it: try once more.
      const mutation = await chunk.preload().catch(() => chunk.preload());
      return client.mutate<TData>({ ...options, mutation });
    },
  };
}
