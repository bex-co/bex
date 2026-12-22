import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { MockLink } from "@apollo/client/testing";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { WorkspaceOverlappingDeployPolicyDocument } from "@/graphql/definitions";
import { OverlappingDeployPolicyCard } from "@/features/workspaces/components/overlapping-deploy-policy-card";

const request = {
  query: WorkspaceOverlappingDeployPolicyDocument,
  variables: { id: "tea-a" },
};
const failures: Array<[string, MockLink.MockedResponse]> = [
  [
    "GraphQL error",
    {
      request,
      result: { data: { workspace: null }, errors: [{ message: "down" }] },
    },
  ],
  ["network error", { request, error: new TypeError("offline") }],
];

// w35/m1144: a failed read drew Wait selected and locked, whatever was saved.
describe("OverlappingDeployPolicyCard whose policy cannot be read", () => {
  it.each(failures)(
    "selects neither option on a %s, and a retry shows the saved policy",
    async (_name, failure) => {
      const client = new ApolloClient({
        cache: new InMemoryCache(apolloCacheConfig),
        defaultOptions: apolloDefaultOptions,
        link: new MockLink([
          failure,
          {
            request,
            result: {
              data: {
                workspace: {
                  __typename: "Workspace",
                  id: "tea-a",
                  overlappingDeployPolicy: "override",
                },
              },
            },
          },
        ]),
      });
      render(
        <ApolloProvider client={client}>
          <OverlappingDeployPolicyCard workspaceId="tea-a" />
        </ApolloProvider>,
      );
      const retry = await screen.findByRole("button", { name: "Try again" });
      expect(screen.queryByRole("radio", { checked: true })).toBeNull();
      expect(screen.queryByRole("button", { name: "Save" })).toBeNull();

      await userEvent.click(retry);
      expect(
        await screen.findByRole("radio", { name: /^Override/ }),
      ).toHaveAttribute("aria-checked", "true");
    },
  );
});
