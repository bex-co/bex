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
import {
  useCachedDatabasePlans,
  useCachedKeyValuePlans,
} from "@/common/hooks/use-cached-datastore-plans";
import {
  DatabaseInstanceTypesDocument,
  KeyValueInstanceTypesDocument,
} from "@/graphql/definitions";

// w1/182: a create page's loading frame reads the plan catalog its loader is
// fetching, from the cache only — it never asks for it itself — and draws
// again when the loader's read lands.
vi.unmock("@/common/hooks/use-cached-datastore-plans");

const ANSWERS = {
  DatabaseInstanceTypes: {
    databaseInstanceTypes: [
      {
        __typename: "DatabaseInstanceType",
        id: "free",
        name: "Free",
        cpu: "100m",
        memory: "256Mi",
        storageGB: 1,
        maxStorageGB: 1,
        supportsDiskAutoscaling: false,
        supportsConnectionPooling: false,
        maxReadReplicas: 0,
        readReplicaMinStorageGB: 10,
        supportsHighAvailability: false,
        monthlyUsd: "0.00",
        storageMonthlyUsdPerGB: "0.00",
        maxConnections: 100,
      },
    ],
  },
  KeyValueInstanceTypes: {
    keyValueInstanceTypes: [
      {
        __typename: "KeyValueInstanceType",
        id: "free",
        name: "Free",
        cpu: "100m",
        memory: "25Mi",
        storageGB: 0,
        monthlyUsd: "0.00",
        connectionLimit: 50,
        available: true,
        unavailableReason: "",
      },
    ],
  },
} as const;

/** A client whose reads answer only when the test releases them. */
function heldClient() {
  const asked: string[] = [];
  const held: Array<() => void> = [];
  const link = new ApolloLink(
    ({ operationName = "" }) =>
      new Observable((observer) => {
        asked.push(operationName);
        held.push(() => {
          observer.next({
            data: ANSWERS[operationName as keyof typeof ANSWERS],
          });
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

describe.each([
  [
    "useCachedDatabasePlans",
    useCachedDatabasePlans,
    DatabaseInstanceTypesDocument,
  ],
  [
    "useCachedKeyValuePlans",
    useCachedKeyValuePlans,
    KeyValueInstanceTypesDocument,
  ],
] as const)("%s", (_name, useCachedPlans, document) => {
  it("asks for nothing and has the plans once the loader's read lands", async () => {
    const { client, asked, release } = heldClient();
    const { result } = renderHook(() => useCachedPlans(), {
      wrapper: ({ children }: { children: ReactNode }) => (
        <ApolloProvider client={client}>{children}</ApolloProvider>
      ),
    });
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 5));
    });
    expect(result.current).toEqual([]);
    expect(asked).toEqual([]);
    // The loader's read (prefetchCreatePage), held.
    const read = client.query({ query: document });
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 5));
    });
    expect(result.current).toEqual([]);
    expect(asked).toHaveLength(1);
    act(release);
    await read;
    await waitFor(() =>
      expect(result.current.map((plan) => plan.id)).toEqual(["free"]),
    );
    expect(asked).toHaveLength(1);
  });
});
