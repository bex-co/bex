import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { useVerifiedDomains } from "../use-verified-domains";

// w4/817: the Request host hint reads the service's verified domains as
// Render's Logs page does, with its ServerVerifiedDomains query.

function transport(domains: string[]) {
  const reads: { operation: string; variables: Record<string, unknown> }[] = [];
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: new ApolloLink(
      (operation) =>
        new Observable<ApolloLink.Result>((observer) => {
          reads.push({
            operation: operation.operationName ?? "",
            variables: operation.variables,
          });
          observer.next({
            data: {
              server: {
                __typename: "Service",
                id: operation.variables.id,
                verifiedDomains: domains,
              },
            },
          });
          observer.complete();
        }),
    ),
  });
  return { client, reads };
}

function Probe({ skip }: { skip?: boolean }) {
  const domains = useVerifiedDomains("srv-1", { skip });
  return (
    <p data-testid="probe">
      {domains === undefined ? "unread" : domains.join(",")}
    </p>
  );
}

describe("useVerifiedDomains (w4/817)", () => {
  it("reads the service's domains with Render's ServerVerifiedDomains", async () => {
    const { client, reads } = transport(["web.onbex.co", "example.com"]);
    render(
      <ApolloProvider client={client}>
        <Probe />
      </ApolloProvider>,
    );
    expect(screen.getByTestId("probe")).toHaveTextContent("unread");
    expect(await screen.findByText("web.onbex.co,example.com")).toBeVisible();
    expect(reads).toEqual([
      { operation: "ServerVerifiedDomains", variables: { id: "srv-1" } },
    ]);
  });

  it("reads nothing when skipped", () => {
    const { client, reads } = transport(["web.onbex.co"]);
    render(
      <ApolloProvider client={client}>
        <Probe skip />
      </ApolloProvider>,
    );
    expect(screen.getByTestId("probe")).toHaveTextContent("unread");
    expect(reads).toEqual([]);
  });
});
