import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { MockLink } from "@apollo/client/testing";
import { DatabaseConnectionInfoDocument } from "@/graphql/definitions";
import { DatabaseHeaderActions } from "@/features/databases/components/database-header";

// w3-routine/247: the header's Connect ▸ External hands out the external URL
// that a stock client cannot verify while the publicly trusted certificate is
// pending or failed, so it carries the Info card's note for that state, above
// the URL, pointing at the Connections card where the CA is.

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

vi.mock("@tanstack/react-router", async (importOriginal) => {
  const { PlainLink } = await import("@/test/mocks/router-link");
  return {
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: PlainLink,
  };
});

const ID = "dpg-main";
const EXTERNAL =
  "postgresql://orders_user:s3cret@dpg-main.db.bex.co:5432/orders?sslmode=verify-full";

function renderHeader(externalCertificate: string) {
  const link = new MockLink([
    {
      request: { query: DatabaseConnectionInfoDocument, variables: { id: ID } },
      result: {
        data: {
          databaseConnectionInfo: {
            __typename: "PostgresConnectionInfo",
            password: "s3cret",
            internalConnectionString:
              "postgresql://orders_user:s3cret@dpg-main-rw.ns.svc:5432/orders",
            externalConnectionString: EXTERNAL,
            internalConnectionPoolString: null,
            externalConnectionPoolString: null,
            psqlCommand: "PGPASSWORD=s3cret psql …",
            serverCaCertificate: "-----BEGIN CERTIFICATE-----",
            externalCertificate,
            externalCertificateReason: null,
            readReplicaConnectionStrings: [],
          },
        },
      },
    },
  ]);
  const client = new ApolloClient({ link, cache: new InMemoryCache() });
  render(
    <ApolloProvider client={client}>
      <DatabaseHeaderActions database={{ id: ID, public: true }} />
    </ApolloProvider>,
  );
}

async function openExternal() {
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Connect" }));
  await user.click(screen.getByRole("tab", { name: "External" }));
  const url = await waitFor(() => {
    const row = screen.getByRole("group", { name: "External Database URL" });
    expect(row).toHaveTextContent(EXTERNAL);
    return row;
  });
  return { user, url };
}

describe("a database header's Connect ▸ External while its certificate is not trusted yet (w3-routine/247)", () => {
  it.each([
    {
      state: "pending",
      title: "Publicly trusted certificate is being issued",
      body: "A publicly trusted certificate is being issued (usually a few minutes). Until then, connect with the CA on Info's Connections card or sslmode=require. Once it is issued, the external URL needs no CA, as on Render; reopen Connect to refresh.",
    },
    {
      state: "failed",
      title: "Publicly trusted certificate not issued yet",
      body: "Issuing this database's publicly trusted certificate failed, and bex retries it automatically. The CA path works meanwhile: connect with the CA on Info's Connections card or sslmode=require.",
    },
  ])(
    "says why the URL does not connect yet when the certificate is $state, linking the CA's card",
    async ({ state, title, body }) => {
      renderHeader(state);
      const { url } = await openExternal();

      const note = screen.getByRole("alert");
      expect(note).toHaveTextContent(`${title}${body}`);
      // Above the URL, which stays there to copy, as on the Info card.
      expect(
        note.compareDocumentPosition(url) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
      expect(
        within(url).getByRole("button", { name: "Copy External Database URL" }),
      ).toBeVisible();
      const connections = within(note).getByRole("link", {
        name: "Connections",
      });
      expect(connections).toHaveAttribute(
        "href",
        `/databases/${ID}/info#connection`,
      );
      // The link sits inside one paragraph with the rest of the body: bare in
      // the grid AlertDescription, it took a line of its own on production.
      expect(connections.closest("p")).toHaveTextContent(body);
    },
  );

  it.each(["publiclyTrusted", ""])(
    "adds nothing when the certificate reads %j",
    async (state) => {
      renderHeader(state);
      await openExternal();

      expect(screen.queryByRole("alert")).toBeNull();
      expect(
        screen.queryByText(/publicly trusted certificate/i),
      ).not.toBeInTheDocument();
    },
  );
});
