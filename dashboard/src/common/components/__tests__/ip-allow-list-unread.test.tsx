import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { DatabaseCredentialsCard } from "@/features/databases/components/database-credentials-card";
import { DatabaseNetworkingCard } from "@/features/databases/components/database-networking-card";
import { KeyValueNetworkingPanel } from "@/features/keyvalue/components/key-value-networking-panel";

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

type Failure = "graphql" | "field" | "network";
type Read = string[] | Failure;

const EMPTY = /No IP rules/;
const LOAD_ERROR = "Something went wrong";

const datastores = [
  {
    name: "Key Value",
    field: "keyValue",
    typename: "KeyValue",
    read: "KeyValueIpAllowList",
    save: "SetKeyValueIpAllowList",
    panel: <KeyValueNetworkingPanel id="ds-1" />,
  },
  {
    name: "Postgres",
    field: "database",
    typename: "Database",
    read: "DatabaseIpAllowList",
    save: "SetDatabaseIpAllowList",
    // Info's Networking card, then Credential Rotation (w6/m1096).
    panel: (
      <>
        <DatabaseNetworkingCard databaseId="ds-1" />
        <DatabaseCredentialsCard
          database={{
            id: "ds-1",
            name: "shop",
            status: "available",
            suspended: "not_suspended",
          }}
          onChanged={() => {}}
        />
      </>
    ),
  },
];

// w35/m1144: a failed read became `[]`, so the panel said there were no rules
// over a working editor, whose save replaces the rules it never showed. Real
// Apollo client, so `errorPolicy: "all"` and the poll are the app's own.
describe.each(datastores)("$name allowlist that cannot be read", (store) => {
  let answer: Read;
  let reads: number;
  let saves: unknown[];

  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    reads = 0;
    saves = [];
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  function resource(entries: string[] | null) {
    return {
      __typename: store.typename,
      id: "ds-1",
      public: entries === null || entries.length > 0,
      environmentId: null,
      externalAccessRestarts: false,
      ipAllowListEntries:
        entries?.map((cidrBlock) => ({
          __typename: "IPAllowListEntry",
          cidrBlock,
          description: "",
        })) ?? null,
    };
  }

  function respond(operation: ApolloLink.Operation): ApolloLink.Result {
    if (operation.operationName === store.save) {
      saves.push(operation.variables["entries"]);
      return { errors: [{ message: "not under test" }] };
    }
    if (operation.operationName !== store.read) {
      return {
        data: {
          databaseCredentials: [
            {
              __typename: "DatabaseCredential",
              username: "shop_user",
              default: true,
              createdAt: "2026-12-01T00:00:00Z",
              openConnections: 2,
            },
          ],
        },
      };
    }
    reads++;
    if (answer === "network") throw new TypeError("offline");
    const errors = [{ message: "allowlist unavailable" }];
    if (answer === "graphql") return { data: { [store.field]: null }, errors };
    if (answer === "field") {
      return { data: { [store.field]: resource(null) }, errors };
    }
    return { data: { [store.field]: resource(answer) } };
  }

  function open() {
    const client = new ApolloClient({
      cache: new InMemoryCache(apolloCacheConfig),
      defaultOptions: apolloDefaultOptions,
      link: new ApolloLink(
        (operation) =>
          new Observable((observer) => {
            const timer = setTimeout(() => {
              try {
                observer.next(respond(operation));
                observer.complete();
              } catch (error) {
                observer.error(error);
              }
            }, 0);
            return () => clearTimeout(timer);
          }),
      ),
    });
    const view = render(
      <ApolloProvider client={client}>{store.panel}</ApolloProvider>,
    );
    return {
      ...view,
      user: userEvent.setup({ advanceTimers: vi.advanceTimersByTime }),
    };
  }

  /** Lets one poll tick answer, and proves that it did ask. */
  async function poll() {
    const before = reads;
    await act(() => vi.advanceTimersByTimeAsync(RESOURCE_POLL_INTERVAL_MS));
    expect(reads).toBeGreaterThan(before);
  }

  const rule = (number: number) =>
    screen.findByRole("textbox", { name: `CIDR block for rule ${number}` });

  function expectNoEditor() {
    expect(screen.queryByText(EMPTY)).toBeNull();
    expect(
      screen.queryByRole("textbox", { name: "New CIDR block" }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: "Save allowlist" })).toBeNull();
  }

  it.each<Failure>(["graphql", "field", "network"])(
    "a failed first read (%s) offers a retry and no edit, and the retry brings the rules",
    async (failure) => {
      answer = failure;
      const { user } = open();
      expect(await screen.findByText(LOAD_ERROR)).toBeVisible();
      expectNoEditor();

      await poll();
      expect(screen.getByText(LOAD_ERROR)).toBeVisible();
      expectNoEditor();

      answer = ["203.0.113.0/24"];
      await user.click(screen.getByRole("button", { name: "Try again" }));
      expect(await rule(1)).toHaveValue("203.0.113.0/24");
      expect(screen.queryByText(LOAD_ERROR)).toBeNull();

      // The save is built on the list that was read, never on an unread one.
      await user.type(
        screen.getByRole("textbox", { name: "New CIDR block" }),
        "198.51.100.0/24",
      );
      await user.click(screen.getByRole("button", { name: "Add" }));
      await user.click(screen.getByRole("button", { name: "Save allowlist" }));
      await vi.waitFor(() =>
        expect(saves).toEqual([
          [
            { cidrBlock: "203.0.113.0/24", description: "" },
            { cidrBlock: "198.51.100.0/24", description: "" },
          ],
        ]),
      );
    },
  );

  it.each<Failure>(["graphql", "field", "network"])(
    "a failed poll (%s) keeps the rules and the unsaved draft",
    async (failure) => {
      answer = ["203.0.113.0/24", "192.0.2.0/24"];
      const { user } = open();
      const edited = await rule(1);
      await user.clear(edited);
      await user.type(edited, "10.0.0.0/8");

      answer = failure;
      await poll();
      expect(await rule(1)).toBe(edited);
      expect(edited).toHaveValue("10.0.0.0/8");
      expect(await rule(2)).toHaveValue("192.0.2.0/24");
      expect(screen.queryByText(LOAD_ERROR)).toBeNull();
      expect(
        screen.queryByText(/External connections are disabled/),
      ).toBeNull();

      // A later good poll with other rules is believed again.
      answer = ["198.51.100.0/24"];
      await poll();
      expect(await rule(1)).toHaveValue("198.51.100.0/24");
    },
  );

  it("a list that is really empty reads as empty and can be edited", async () => {
    answer = [];
    const { user } = open();
    expect(await screen.findByText(EMPTY)).toBeVisible();
    expect(screen.queryByText(LOAD_ERROR)).toBeNull();
    await user.type(
      screen.getByRole("textbox", { name: "New CIDR block" }),
      "203.0.113.0/24",
    );
    await user.click(screen.getByRole("button", { name: "Add" }));
    expect(
      screen.getByRole("button", { name: "Save allowlist" }),
    ).toBeEnabled();
  });

  if (store.name === "Postgres") {
    it("leaves the credentials usable when only the allowlist read failed", async () => {
      answer = "graphql";
      open();
      expect(await screen.findByText(LOAD_ERROR)).toBeVisible();
      expect(
        await within(screen.getByRole("table")).findByText("shop_user"),
      ).toBeVisible();
      expect(
        screen.getByRole("button", { name: "New default credential" }),
      ).toBeEnabled();
    });
  }
});
