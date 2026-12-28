import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { MockLink } from "@apollo/client/testing";
import { KeyValueConnectionInfoDocument } from "@/graphql/definitions";
import { KeyValueHeaderActions } from "@/features/keyvalue/components/key-value-header";
import type { KeyValueView } from "@/features/keyvalue/types";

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

function renderHeader(
  externalCertificate: string,
  store: Partial<KeyValueView> = {},
) {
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
  const header = (now: Partial<KeyValueView>) => (
    <ApolloProvider client={client}>
      <KeyValueHeaderActions
        keyValue={{
          id: ID,
          public: true,
          status: "available",
          suspended: false,
          ...now,
        }}
      />
    </ApolloProvider>
  );
  const { rerender } = render(header(store));
  /** The store as a later poll answers it. */
  return (now: Partial<KeyValueView>) => rerender(header(now));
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

// w3-routine/274: a suspended store has no process, so neither URL connects,
// and bex-api answers "pending" for its closed listener even when the
// certificate was issued.
// The same goes while it restarts (w3-routine/284).
describe("a Key Value header's Connect while the store is suspended or restarts (w3-routine/274)", () => {
  const SUSPENDED: Partial<KeyValueView> = {
    status: "suspended",
    suspended: true,
  };
  const SUSPENDED_NOTE =
    "This instance is suspended and accepts no connections, internal or external, until it is resumed.";
  const RESTARTING: Partial<KeyValueView> = { status: "config_restart" };
  const RESTARTING_NOTE =
    "This instance is restarting and accepts connections again once it is available.";

  it.each([
    { store: SUSPENDED, state: "pending", NOTE: SUSPENDED_NOTE },
    { store: SUSPENDED, state: "failed", NOTE: SUSPENDED_NOTE },
    { store: RESTARTING, state: "pending", NOTE: RESTARTING_NOTE },
    { store: RESTARTING, state: "failed", NOTE: RESTARTING_NOTE },
  ])(
    "says so above both tabs of a $store.status store, and nothing of a certificate that reads $state",
    async ({ store, state, NOTE }) => {
      renderHeader(state, store);
      await userEvent.click(screen.getByRole("button", { name: "Connect" }));
      expect(screen.getByRole("alert")).toHaveTextContent(NOTE);
      expect(
        screen
          .getByRole("alert")
          .compareDocumentPosition(screen.getByRole("tablist")) &
          Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();

      await userEvent.click(screen.getByRole("tab", { name: "External" }));
      const url = await waitFor(() => {
        const row = screen.getByRole("group", { name: "External Redis URL" });
        expect(row).toHaveTextContent(EXTERNAL);
        return row;
      });
      // One note, still there, and the URL stays there to copy.
      expect(screen.getAllByRole("alert")).toHaveLength(1);
      expect(screen.getByRole("alert").textContent).toBe(NOTE);
      expect(
        within(url).getByRole("button", { name: "Copy External Redis URL" }),
      ).toBeVisible();
    },
  );

  it("says so for a private store, whose External tab keeps Render's note", async () => {
    renderHeader("", { ...SUSPENDED, public: false });
    await userEvent.click(screen.getByRole("button", { name: "Connect" }));
    expect(screen.getByRole("alert").textContent).toBe(SUSPENDED_NOTE);
    await userEvent.click(screen.getByRole("tab", { name: "External" }));
    expect(
      screen.getByRole("tabpanel", { name: "External" }),
    ).toHaveTextContent(/External traffic not allowed/);
  });

  it.each(["creating", "available"])(
    "keeps the pending certificate's note while the store is %s",
    async (status) => {
      renderHeader("pending", { status, externalCertificate: "pending" });
      await openExternal();
      expect(screen.getByRole("alert")).toHaveTextContent(
        /a publicly trusted certificate is being issued/,
      );
    },
  );

  // The menu read its values once, when it opened: "pending", for the listener
  // was closed.
  it("shows no note in a menu left open until the store is back", async () => {
    const poll = renderHeader("pending", {
      ...RESTARTING,
      externalCertificate: "pending",
    });
    await openExternal();
    expect(screen.getByRole("alert").textContent).toBe(RESTARTING_NOTE);

    poll({ status: "available", externalCertificate: "publiclyTrusted" });
    expect(screen.queryByRole("alert")).toBeNull();
    expect(
      screen.getByRole("group", { name: "External Redis URL" }),
    ).toHaveTextContent(EXTERNAL);
  });
});
