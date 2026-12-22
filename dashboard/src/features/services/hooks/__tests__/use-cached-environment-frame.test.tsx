import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { EnvVarKeysDocument, ServerDocument } from "@/graphql/definitions";
import { WorkspaceContext } from "@/features/workspaces/context/context";
import type { WorkspaceContextValue } from "@/features/workspaces/context/context";
import { useEnvVarKeys } from "@/features/services/hooks/use-env-vars";
import { envVarKeysFirstPage } from "@/features/services/lib/env-frame-helpers";
import { useSecretFileNames } from "@/features/services/hooks/use-secret-files";

vi.unmock("@/features/services/hooks/use-cached-environment-frame");
const params = vi.hoisted(() => ({ value: {} as Record<string, string> }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useParams: () => params.value,
}));

import { useCachedEnvironmentFrame } from "@/features/services/hooks/use-cached-environment-frame";

const ENV = {
  envVars: [
    {
      __typename: "EnvVarWithCursor",
      envVar: {
        __typename: "EnvVarListValue",
        id: "QUEUE_NAME",
        key: "QUEUE_NAME",
        managedBy: null,
      },
      cursor: "QUEUE_NAME",
    },
  ],
};
const FILES = { secretFiles: [] };

/** A client that answers the Environment page's two list reads and records
 *  every operation it is sent. */
function setup() {
  const sent: string[] = [];
  const link = new ApolloLink(
    (operation) =>
      new Observable((observer) => {
        sent.push(operation.operationName ?? "");
        observer.next({
          data: operation.operationName === "EnvVarKeys" ? ENV : FILES,
        } as never);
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
  return { client, sent, wrapper };
}

describe("useCachedEnvironmentFrame (w1/211)", () => {
  it("counts the lists the page's own reads left in the cache", async () => {
    params.value = { serviceId: "srv-1" };
    const { sent, wrapper } = setup();
    // An earlier visit: the page's hooks read both lists.
    const page = renderHook(
      () => ({
        env: useEnvVarKeys("srv-1"),
        files: useSecretFileNames("srv-1"),
      }),
      { wrapper },
    );
    await waitFor(() => expect(page.result.current.env.loading).toBe(false));
    await waitFor(() => expect(page.result.current.files.loading).toBe(false));
    page.unmount();
    sent.length = 0;

    const frame = renderHook(() => useCachedEnvironmentFrame("serviceId"), {
      wrapper,
    });
    expect(frame.result.current).toMatchObject({ env: 1, files: 0 });
    // The frame never asks the server for the names itself.
    expect(sent).toEqual([]);
  });

  it("knows nothing, and reads nothing, before the page has read the lists", () => {
    params.value = { serviceId: "srv-1" };
    const { sent, wrapper } = setup();
    const frame = renderHook(() => useCachedEnvironmentFrame("serviceId"), {
      wrapper,
    });
    expect(frame.result.current.env).toBeUndefined();
    expect(frame.result.current.files).toBeUndefined();
    expect(sent).toEqual([]);
  });

  it("draws again when a read of the lists lands while it shows", async () => {
    params.value = { buildSourceId: "bds-1" };
    const { client, wrapper } = setup();
    const frame = renderHook(() => useCachedEnvironmentFrame("buildSourceId"), {
      wrapper,
    });
    expect(frame.result.current.env).toBeUndefined();
    await act(async () => {
      await client.query({
        query: EnvVarKeysDocument,
        variables: envVarKeysFirstPage("bds-1"),
      });
    });
    await waitFor(() => expect(frame.result.current.env).toBe(1));
    expect(frame.result.current.files).toBeUndefined();
  });

  it("names a service's Secret Files card from its cached read", () => {
    params.value = { serviceId: "srv-img" };
    const { client, wrapper } = setup();
    client.cache.writeQuery({
      query: ServerDocument,
      variables: { id: "srv-img" },
      data: {
        server: {
          __typename: "Service",
          id: "srv-img",
          type: "web_service",
          runtime: "image",
          buildSourceId: null,
        },
      } as never,
    });
    const frame = renderHook(() => useCachedEnvironmentFrame("serviceId"), {
      wrapper,
    });
    expect(frame.result.current.secretFilesAccess).toBe("run-time-only");
  });

  it("names a service's type, and none before a read has", () => {
    params.value = { serviceId: "srv-site" };
    const { client, wrapper } = setup();
    const before = renderHook(() => useCachedEnvironmentFrame("serviceId"), {
      wrapper,
    });
    expect(before.result.current.serviceType).toBeUndefined();
    before.unmount();

    client.cache.writeQuery({
      query: ServerDocument,
      variables: { id: "srv-site" },
      data: {
        server: { __typename: "Service", id: "srv-site", type: "static_site" },
      } as never,
    });
    const after = renderHook(() => useCachedEnvironmentFrame("serviceId"), {
      wrapper,
    });
    expect(after.result.current.serviceType).toBe("static_site");
  });

  it("leaves a service's Secret Files card unnamed until its runtime is read", () => {
    params.value = { serviceId: "srv-web" };
    const { client, wrapper } = setup();
    client.cache.writeQuery({
      query: ServerDocument,
      variables: { id: "srv-web" },
      data: {
        server: { __typename: "Service", id: "srv-web", type: "web_service" },
      } as never,
    });
    const frame = renderHook(() => useCachedEnvironmentFrame("serviceId"), {
      wrapper,
    });
    expect(frame.result.current.secretFilesAccess).toBeUndefined();
  });
});
