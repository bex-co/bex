import type { ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { describe, expect, it, vi } from "vitest";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { useCachedGitConnected } from "@/features/git/hooks/use-cached-git-connected";
import { GitConnectionsDocument } from "@/graphql/definitions";

// w1/189: the create pages' loading frames read the workspace's Git
// connections their loader is fetching, from the cache only — they never ask
// for them themselves — and draw again when the loader's read lands.
vi.unmock("@/features/git/hooks/use-cached-git-connected");

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));

const CONNECTION = {
  __typename: "GitConnection",
  connected: true,
  accountLogin: "acme",
  installationId: 42,
  createdAt: "2026-09-01T00:00:00Z",
  installUrl: "https://github.com/settings/installations/42",
};

/** A client whose reads answer only when the test releases them. */
function heldClient(connections: unknown[]) {
  const asked: string[] = [];
  const held: Array<() => void> = [];
  const link = new ApolloLink(
    ({ operationName = "" }) =>
      new Observable((observer) => {
        asked.push(operationName);
        held.push(() => {
          observer.next({ data: { gitConnections: connections } });
          observer.complete();
        });
      }),
  );
  const client = new ApolloClient({
    link,
    cache: new InMemoryCache(apolloCacheConfig),
    defaultOptions: apolloDefaultOptions,
  });
  const release = () => held.splice(0).forEach((answer) => answer());
  return { client, asked, release };
}

describe("useCachedGitConnected", () => {
  it.each([
    ["one connection", [CONNECTION], true],
    ["none", [], false],
  ] as const)(
    "asks for nothing, then says whether the loader's read listed any (%s)",
    async (_name, connections, connected) => {
      const { client, asked, release } = heldClient([...connections]);
      const { result } = renderHook(() => useCachedGitConnected(), {
        wrapper: ({ children }: { children: ReactNode }) => (
          <ApolloProvider client={client}>{children}</ApolloProvider>
        ),
      });
      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 5));
      });
      expect(result.current).toBeUndefined();
      expect(asked).toEqual([]);
      // The loader's read (prefetchCreatePage), held.
      const read = client.query({
        query: GitConnectionsDocument,
        variables: { ownerId: "tea-1" },
      });
      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 5));
      });
      expect(result.current).toBeUndefined();
      act(release);
      await read;
      await waitFor(() => expect(result.current).toBe(connected));
      expect(asked).toEqual(["GitConnections"]);
    },
  );
});
