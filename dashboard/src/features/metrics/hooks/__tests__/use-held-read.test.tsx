import type { ReactNode } from "react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { expect, it } from "vitest";
import { useMetrics } from "../use-metrics";

const windowAt = (minute: number) => ({
  startTime: `2026-12-22T11:0${minute}:00.000Z`,
  endTime: `2026-12-22T12:0${minute}:00.000Z`,
  windowKey: "1h",
  pollIntervalMs: 0,
});

// w39/m2/t003: a superseded window leaves the cache only once every chart
// that reads it has moved on.
it("keeps a window another mounted chart still reads, and evicts it when that one leaves too", async () => {
  const sent: string[] = [];
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: new ApolloLink(
      ({ variables }) =>
        new Observable((observer) => {
          sent.push(variables.query.end);
          void Promise.resolve().then(() => {
            observer.next({
              data: { metrics: { __typename: "MetricsResult", series: [] } },
            });
            observer.complete();
          });
        }),
    ),
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  const cached = () =>
    Object.keys(
      (client.cache.extract() as { ROOT_QUERY: object }).ROOT_QUERY,
    ).flatMap((field) => /"end":"([^"]+)"/.exec(field)?.[1] ?? []);
  const { result, rerender } = renderHook(
    ({ a, b }) => [
      useMetrics("srv-1", "cpu", windowAt(a)),
      useMetrics("srv-1", "cpu", windowAt(b)),
    ],
    { wrapper, initialProps: { a: 0, b: 0 } },
  );
  const answered = () =>
    waitFor(() =>
      expect(result.current.every((read) => !read.loading)).toBe(true),
    );
  await answered();
  expect(sent).toEqual([windowAt(0).endTime]);

  rerender({ a: 1, b: 0 });
  await act(() => new Promise((resolve) => setTimeout(resolve, 10)));
  expect(cached()).toEqual([windowAt(0).endTime, windowAt(1).endTime]);

  rerender({ a: 1, b: 1 });
  await act(() => new Promise((resolve) => setTimeout(resolve, 10)));
  expect(cached()).toEqual([windowAt(1).endTime]);
  expect(new Set(sent)).toEqual(
    new Set([windowAt(0).endTime, windowAt(1).endTime]),
  );
});
