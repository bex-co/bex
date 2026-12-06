import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { EnvGroupsDocument } from "@/graphql/definitions";
import { WorkspaceContext } from "@/features/workspaces/context/context";
import type { WorkspaceContextValue } from "@/features/workspaces/context/context";

vi.unmock("@/features/env-groups/hooks/use-cached-env-group-links");

import { useCachedEnvGroupLinkCount } from "@/features/env-groups/hooks/use-cached-env-group-links";

function group(id: string, serviceLinks: string[]) {
  return {
    __typename: "EnvGroup",
    id,
    name: id,
    ownerId: "tea-1",
    environmentId: null,
    createdAt: null,
    updatedAt: null,
    revision: "1",
    availability: null,
    serviceLinks,
    envVars: [],
    secretFiles: [],
  };
}

const LIST = {
  envGroups: [
    group("evg-linked", ["srv-web", "srv-api"]),
    group("evg-none", []),
  ],
};

/** A client that answers the Environment Groups list and records every
 *  operation it is sent. */
function setup() {
  const sent: string[] = [];
  const link = new ApolloLink(
    (operation) =>
      new Observable((observer) => {
        sent.push(operation.operationName ?? "");
        observer.next({ data: LIST } as never);
        observer.complete();
      }),
  );
  const client = new ApolloClient({
    cache: new InMemoryCache(apolloCacheConfig),
    link,
  });
  const workspace = {
    currentWorkspaceId: "tea-1",
    currentWorkspace: null,
  } as WorkspaceContextValue;
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>
      <WorkspaceContext.Provider value={workspace}>
        {children}
      </WorkspaceContext.Provider>
    </ApolloProvider>
  );
  const readList = () =>
    client.query({ query: EnvGroupsDocument, variables: { ownerId: "tea-1" } });
  return { client, readList, sent, wrapper };
}

describe("useCachedEnvGroupLinkCount (w1/214)", () => {
  it("counts each group's links from the list the cache holds, and fetches nothing", async () => {
    const { readList, sent, wrapper } = setup();
    // The Environment Groups list read before the group was opened.
    await readList();
    sent.length = 0;

    const linked = renderHook(() => useCachedEnvGroupLinkCount("evg-linked"), {
      wrapper,
    });
    const none = renderHook(() => useCachedEnvGroupLinkCount("evg-none"), {
      wrapper,
    });
    expect(linked.result.current).toBe(2);
    expect(none.result.current).toBe(0);
    expect(sent).toEqual([]);
  });

  it("knows nothing, and reads nothing, before the list has been read", () => {
    const { sent, wrapper } = setup();
    const frame = renderHook(() => useCachedEnvGroupLinkCount("evg-linked"), {
      wrapper,
    });
    expect(frame.result.current).toBeUndefined();
    expect(sent).toEqual([]);
  });

  it("knows nothing of a group the cached list does not hold", async () => {
    const { readList, wrapper } = setup();
    await readList();
    const frame = renderHook(() => useCachedEnvGroupLinkCount("evg-other"), {
      wrapper,
    });
    expect(frame.result.current).toBeUndefined();
  });

  it("draws again when the list lands while it shows", async () => {
    const { readList, wrapper } = setup();
    const frame = renderHook(() => useCachedEnvGroupLinkCount("evg-linked"), {
      wrapper,
    });
    expect(frame.result.current).toBeUndefined();
    await act(async () => {
      await readList();
    });
    await waitFor(() => expect(frame.result.current).toBe(2));
  });
});
