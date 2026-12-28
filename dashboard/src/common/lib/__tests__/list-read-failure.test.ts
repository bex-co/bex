import { ApolloClient, ApolloLink, gql, InMemoryCache } from "@apollo/client";
import { Observable } from "rxjs";
import { describe, expect, it } from "vitest";
import { UnavailableError } from "@/common/lib/unavailable-error";
import { transportError } from "@/test/log-read-failures";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";
import { listReadFailure, type ListReadFailure } from "../list-read-failure";

/** The error a query ends with when its link fails with `error`. */
async function readError(error: Error): Promise<unknown> {
  const client = new ApolloClient({
    link: new ApolloLink(() => new Observable((sub) => sub.error(error))),
    cache: new InMemoryCache(),
  });
  try {
    await client.query({
      query: gql`
        {
          projects
        }
      `,
    });
  } catch (caught) {
    return caught;
  }
  throw new Error("the read did not fail");
}

// w6/478: a failed list takes one of the kinds Render's dashboard words, by
// bex-api's code or the transport's status and never by the wording.
describe("listReadFailure", () => {
  it.each<[string, Error, ListReadFailure]>([
    ["FORBIDDEN", codedGraphQLError("FORBIDDEN"), "forbidden"],
    ["RATE_LIMITED", codedGraphQLError("RATE_LIMITED"), "rate-limited"],
    ["AUTH_OVERLOADED", codedGraphQLError("AUTH_OVERLOADED"), "rate-limited"],
    ["QUERY_TIMEOUT", codedGraphQLError("QUERY_TIMEOUT"), "unavailable"],
    [
      "a store that is down",
      codedGraphQLError("SANDBOX_GROUPS_UNAVAILABLE"),
      "unavailable",
    ],
    ["INTERNAL", codedGraphQLError("INTERNAL"), "unknown"],
    ["a refusal of another kind", codedGraphQLError("CONFLICT"), "unknown"],
    [
      "wording without a code",
      uncodedGraphQLError("rate limit exceeded"),
      "unknown",
    ],
    ["an error of the page's own", new TypeError("x is undefined"), "unknown"],
  ])("reads %s", (_, error, kind) => {
    expect(listReadFailure(error)).toBe(kind);
  });

  it.each<[string, Error, ListReadFailure]>([
    ["a 429", transportError(429), "rate-limited"],
    ["a 502", transportError(502), "unavailable"],
    ["a 503", transportError(503), "unavailable"],
    ["a 504", transportError(504), "unavailable"],
    ["a 500", transportError(500), "unknown"],
    ["a request out of time", new UnavailableError("bex-api"), "unavailable"],
    ["a lost connection", new TypeError("Failed to fetch"), "offline"],
  ])("reads %s from the link", async (_, error, kind) => {
    expect(listReadFailure(await readError(error))).toBe(kind);
  });
});
