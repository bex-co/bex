import { gql, type ApolloClient, type TypedDocumentNode } from "@apollo/client";
import { beforeEach, expect, it, vi } from "vitest";
import { createDeferredMutation } from "../deferred-mutation";

const document: TypedDocumentNode<{ go: boolean }, { id: string }> = gql`
  mutation Go($id: String!) {
    go(id: $id)
  }
`;
const chunkError = new TypeError("Failed to fetch dynamically imported module");
const mutate = vi.fn();
const client = { mutate } as unknown as ApolloClient;
const options = { variables: { id: "a" }, fetchPolicy: "no-cache" } as const;

beforeEach(() => {
  mutate.mockReset().mockResolvedValue({ data: { go: true } });
});

it("loads the document once for the preload and every send", async () => {
  const load = vi.fn(async () => document);
  const go = createDeferredMutation(load);
  go.preload();
  go.preload();
  expect(await go.send(client, options)).toEqual({ data: { go: true } });
  await go.send(client, options);
  expect(load).toHaveBeenCalledOnce();
  expect(mutate).toHaveBeenCalledTimes(2);
  expect(mutate).toHaveBeenCalledWith({ ...options, mutation: document });
});

it("sends when the preload it waited for fails and the next try loads", async () => {
  let fail!: () => void;
  const load = vi
    .fn(async () => document)
    .mockReturnValueOnce(
      new Promise((_, reject) => {
        fail = () => reject(chunkError);
      }),
    );
  const go = createDeferredMutation(load);
  go.preload();
  const sent = go.send(client, options);
  fail();
  await sent;
  expect(load).toHaveBeenCalledTimes(2);
  expect(mutate).toHaveBeenCalledOnce();
});

it("rejects as a failed request does when the document will not load, and can be sent again", async () => {
  const load = vi.fn(async () => document);
  load.mockRejectedValueOnce(chunkError).mockRejectedValueOnce(chunkError);
  const go = createDeferredMutation(load);
  await expect(go.send(client, options)).rejects.toBe(chunkError);
  expect(mutate).not.toHaveBeenCalled();
  await go.send(client, options);
  expect(mutate).toHaveBeenCalledOnce();
});
