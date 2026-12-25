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

vi.unmock("@/features/env-groups/hooks/use-cached-env-group");

import { useCachedEnvGroup } from "@/features/env-groups/hooks/use-cached-env-group";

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
    envVars: [{ __typename: "EnvGroupVar", key: "DATABASE_URL" }],
    secretFiles: [{ __typename: "EnvGroupSecretFile", name: ".env" }],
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

describe("useCachedEnvGroup (w1/214)", () => {
  it("reads the group from the list the cache holds, and fetches nothing", async () => {
    const { readList, sent, wrapper } = setup();
    // The Environment Groups list read before the group was opened.
    await readList();
    sent.length = 0;

    const linked = renderHook(() => useCachedEnvGroup("evg-linked"), {
      wrapper,
    });
    const none = renderHook(() => useCachedEnvGroup("evg-none"), {
      wrapper,
    });
    expect(linked.result.current).toMatchObject({
      serviceLinks: ["srv-web", "srv-api"],
      envVarKeys: ["DATABASE_URL"],
      secretFileNames: [".env"],
    });
    expect(none.result.current?.serviceLinks).toEqual([]);
    expect(sent).toEqual([]);
  });

  it("knows nothing, and reads nothing, before the list has been read", () => {
    const { sent, wrapper } = setup();
    const frame = renderHook(() => useCachedEnvGroup("evg-linked"), {
      wrapper,
    });
    expect(frame.result.current).toBeNull();
    expect(sent).toEqual([]);
  });

  it("knows nothing of a group the cached list does not hold", async () => {
    const { readList, wrapper } = setup();
    await readList();
    const frame = renderHook(() => useCachedEnvGroup("evg-other"), {
      wrapper,
    });
    expect(frame.result.current).toBeNull();
  });

  it("draws again when the list lands while it shows", async () => {
    const { readList, wrapper } = setup();
    const frame = renderHook(() => useCachedEnvGroup("evg-linked"), {
      wrapper,
    });
    expect(frame.result.current).toBeNull();
    await act(async () => {
      await readList();
    });
    await waitFor(() =>
      expect(frame.result.current?.serviceLinks).toHaveLength(2),
    );
  });
});
