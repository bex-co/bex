import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { MockLink } from "@apollo/client/testing";
import { KeyValueConnectionInfoDocument } from "@/graphql/definitions";
import { KeyValueHeaderActions } from "@/features/keyvalue/components/key-value-header";

// w3-routine/247: the header's Connect ▸ External hands out the rediss:// URL
// that does not connect while the store's publicly trusted certificate is
// pending or failed, so it carries the Info card's sentence for that state,
// above the URL.

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

vi.mock("@tanstack/react-router", async (importOriginal) => {
  const { PlainLink } = await import("@/test/mocks/router-link");
  return {
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: PlainLink,
  };
});

const ID = "red-main";
const EXTERNAL = "rediss://red-main:s3cret@oregon-keyvalue.kv.bex.co:6379";

function renderHeader(externalCertificate: string) {
  const link = new MockLink([
    {
      request: { query: KeyValueConnectionInfoDocument, variables: { id: ID } },
      result: {
        data: {
          keyValueConnectionInfo: {
            __typename: "KeyValueConnectionInfo",
            internalConnectionString: "redis://red-main:s3cret@red-main:6379",
            externalConnectionString: EXTERNAL,
            cliCommand: `redis-cli -u ${EXTERNAL}`,
            externalCertificate,
            externalCertificateReason: null,
          },
        },
      },
    },
  ]);
  const client = new ApolloClient({ link, cache: new InMemoryCache() });
  render(
    <ApolloProvider client={client}>
      <KeyValueHeaderActions keyValue={{ id: ID, public: true }} />
    </ApolloProvider>,
  );
}

async function openExternal() {
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Connect" }));
  await user.click(screen.getByRole("tab", { name: "External" }));
  return waitFor(() => {
    const row = screen.getByRole("group", { name: "External Redis URL" });
    expect(row).toHaveTextContent(EXTERNAL);
    return row;
  });
}

describe("a Key Value header's Connect ▸ External while its certificate is not trusted yet (w3-routine/247)", () => {
  it.each([
    {
      state: "pending",
      note: "External access is being enabled: a publicly trusted certificate is being issued (usually a few minutes). The external URL and the CLI command connect once the store accepts TLS connections; until then it is reachable only from your services, with the internal URL. Reopen Connect to refresh.",
    },
    {
      state: "failed",
      note: "The external URL and the CLI command do not connect yet: issuing this store's publicly trusted certificate failed, and bex retries it automatically. Until it succeeds the store is reachable only from your services, with the internal URL.",
    },
  ])(
    "says why the URL does not connect yet when the certificate is $state",
    async ({ state, note }) => {
      renderHeader(state);
      const url = await openExternal();

      const alert = screen.getByRole("alert");
      // The sentence alone: the card's note has no title.
      expect(alert.textContent).toBe(note);
      // Above the URL, which stays there to copy, as on the Info card.
      expect(
        alert.compareDocumentPosition(url) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
      expect(
        within(url).getByRole("button", { name: "Copy External Redis URL" }),
      ).toBeVisible();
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
