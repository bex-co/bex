import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ConnectionInfoPanel } from "@/features/databases/components/connection-info-panel";
import { DatastoreConnectionsPreview } from "@/common/components/datastore-overview-previews";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { leaveDisabled, press } from "@/test/press";
import { CONVERGING_POLL_INTERVAL_MS } from "@/common/lib/polling";
import type { ConnectionInfoView } from "@/features/databases/types";

const PERMISSIVE = mockCapabilities();

const reveal = vi.fn();
const hide = vi.fn();
const state: {
  info: ConnectionInfoView | null;
  loading: boolean;
  error: Error | undefined;
} = { info: null, loading: false, error: undefined };

vi.mock("@/features/databases/hooks/use-connection-info", () => ({
  useConnectionInfo: () => ({ ...state, reveal, hide }),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => {
  const { PlainLink } = await import("@/test/mocks/router-link");
  return {
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: PlainLink,
  };
});

const CLOSED =
  "External traffic not allowed. Add IP addresses in the Networking section.";

/** The row of the card labelled `label`: its label, and its value or note. */
function row(label: string): HTMLElement {
  return screen.getByText(label).closest<HTMLElement>(".space-y-1")!;
}

beforeEach(() => {
  state.info = null;
  state.loading = false;
  state.error = undefined;
  reveal.mockReset();
  hide.mockReset();
  vi.mocked(useCapabilities).mockReturnValue(PERMISSIVE);
});

describe("ConnectionInfoPanel", () => {
  it("shows only the Reveal button until asked — no credentials on screen", () => {
    render(<ConnectionInfoPanel id="db" isPublic poolerEnabled={false} />);
    expect(
      screen.getByRole("button", { name: /reveal connection info/i }),
    ).toBeInTheDocument();
    // Nothing sensitive is rendered before reveal.
    expect(screen.queryByText("Password")).not.toBeInTheDocument();
    expect(reveal).not.toHaveBeenCalled();
  });

  // Render's logical-replication rules (w34/m541, m542): off by default,
  // enabled on request for publishers and subscribers, subscribers on the
  // external URL; a subscriber needs PostgreSQL 16 or later (ADR018 § Managed
  // Postgres). Shown before and after a reveal, and by the route-pending
  // preview, so the card never changes height.
  // Logical replication publishes from a primary; a read replica's own
  // Connections card carries no such note (w6/m1158).
  it("has no logical replication note on a read replica's card", () => {
    render(
      <ConnectionInfoPanel
        id="dpg-main-ro-reports"
        isPublic
        poolerEnabled={false}
      />,
    );
    expect(screen.queryByText("Logical replication")).not.toBeInTheDocument();
  });

  it("says logical replication is enabled on request, before and after a reveal", () => {
    const { rerender } = render(
      <ConnectionInfoPanel id="db" isPublic poolerEnabled={false} />,
    );
    expect(screen.getByText("Logical replication")).toBeInTheDocument();
    const note = screen.getByText(/off by default/i);
    for (const rule of [
      /pro workspace/i,
      /10 gb/i,
      /contact support/i,
      /create publication … for table/i,
      /external url, never the pooled one/i,
      /subscribe to another database inside or outside bex/i,
      /create subscription once the tables exist/i,
      /a subscriber needs postgresql 16 or later/i,
    ]) {
      expect(note.textContent).toMatch(rule);
    }
    state.info = {
      password: "pw",
      internalConnectionString: "postgresql://u:pw@h/db",
      externalConnectionString: "",
      psqlCommand: "psql postgresql://u:pw@h/db",
      serverCaCertificate: "",
      readReplicaConnectionStrings: [],
    };
    rerender(<ConnectionInfoPanel id="db" isPublic poolerEnabled={false} />);
    expect(screen.getByText("Logical replication")).toBeInTheDocument();
    render(<DatastoreConnectionsPreview kind="postgres" />);
    expect(screen.getAllByText("Logical replication")).toHaveLength(2);
  });

  // w2/m1124 (w34-routine/002): "contact support" writes to bex's support with
  // Render's four inputs already asked for, the database's id in the subject.
  it("opens a mail to support that asks for logical replication's four inputs", () => {
    render(
      <ConnectionInfoPanel id="dpg-abc123" isPublic poolerEnabled={false} />,
    );
    const href = screen
      .getByRole("link", { name: "contact support" })
      .getAttribute("href")!;
    expect(href.startsWith("mailto:support@bex.co?subject=")).toBe(true);
    const query = new URL(href).searchParams;
    expect(query.get("subject")).toBe(
      "Enable logical replication for dpg-abc123",
    );
    const body = query.get("body")!;
    expect(body).toContain("Database ID: dpg-abc123");
    expect(body).toMatch(/Publisher, subscriber or both:/);
    expect(body).toMatch(/Role that subscribers connect as/);
    expect(body).toMatch(/Schemas that subscribers read:/);
    expect(body).toMatch(/Publish all tables\?/);
    expect(body.split("\n").length).toBeGreaterThan(5);
  });

  it("links plain support from the route-pending preview, which has no database id", () => {
    render(<DatastoreConnectionsPreview kind="postgres" />);
    expect(
      screen.getByRole("link", { name: "contact support" }),
    ).toHaveAttribute("href", "mailto:support@bex.co");
  });

  it("calls reveal on click", async () => {
    const user = userEvent.setup();
    render(<ConnectionInfoPanel id="db" isPublic poolerEnabled={false} />);
    await user.click(
      screen.getByRole("button", { name: /reveal connection info/i }),
    );
    expect(reveal).toHaveBeenCalledTimes(1);
  });

  it("disables Reveal for a member without can_view_sensitive (w9/m84)", () => {
    vi.mocked(useCapabilities).mockReturnValue({
      ...PERMISSIVE,
      role: "CONTRIBUTOR",
      canViewSensitive: false,
    });
    render(<ConnectionInfoPanel id="db" isPublic poolerEnabled={false} />);
    expect(
      screen.getByRole("button", { name: /reveal connection info/i }),
    ).toBeDisabled();
  });

  it("masks the password until the show toggle, then unmasks the real value", async () => {
    state.info = {
      password: "s3cretpw",
      internalConnectionString: "postgresql://u:s3cretpw@db-rw.default:5432/db",
      externalConnectionString: "",
      psqlCommand: "PGPASSWORD=s3cretpw psql …",
      serverCaCertificate: "",
      readReplicaConnectionStrings: [],
    };
    const user = userEvent.setup();
    render(<ConnectionInfoPanel id="db" isPublic poolerEnabled={false} />);

    // Masked initially — the raw password is not on screen.
    expect(screen.getByText("Password")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /Copy .*[Pp]assword/ }),
    ).toBeInTheDocument();
    expect(screen.queryByText("s3cretpw")).not.toBeInTheDocument();
    expect(screen.getAllByText(/•+/).length).toBeGreaterThan(0);

    await user.click(screen.getByRole("button", { name: "Show password" }));
    expect(screen.getByText("s3cretpw")).toBeInTheDocument();

    // The internal string and psql command are shown (external omitted when empty).
    expect(screen.getByText("Internal connection string")).toBeInTheDocument();
    expect(screen.getByText("psql command")).toBeInTheDocument();
    expect(
      screen.queryByText("External connection string"),
    ).not.toBeInTheDocument();
  });

  // w4/586: one toggle governs the password everywhere it appears, and Copy
  // always copies the full value.
  it("masks the password inside the connection strings and psql command until shown", async () => {
    state.info = {
      password: "s3cretpw",
      internalConnectionString: "postgresql://u:s3cretpw@db-rw.default:5432/db",
      externalConnectionString:
        "postgresql://u:s3cretpw@dpg-x.db.bex.co:5432/db",
      psqlCommand: "PGPASSWORD=s3cretpw psql -h dpg-x.db.bex.co -U u db",
      serverCaCertificate: "",
      readReplicaConnectionStrings: [],
    };
    const user = userEvent.setup();
    const { container } = render(
      <ConnectionInfoPanel id="db" isPublic poolerEnabled={false} />,
    );
    expect(container.textContent).not.toContain("s3cretpw");
    expect(
      screen.getByText("PGPASSWORD=•••••••• psql -h dpg-x.db.bex.co -U u db"),
    ).toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: /Copy .*External connection string/ }),
    );
    expect(await navigator.clipboard.readText()).toBe(
      "postgresql://u:s3cretpw@dpg-x.db.bex.co:5432/db",
    );

    await user.click(screen.getByRole("button", { name: "Show password" }));
    expect(
      screen.getByText("PGPASSWORD=s3cretpw psql -h dpg-x.db.bex.co -U u db"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("postgresql://u:s3cretpw@db-rw.default:5432/db"),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Hide password" }));
    expect(container.textContent).not.toContain("s3cretpw");
  });

  it("renders an error state when the reveal failed", () => {
    state.error = new Error("forbidden");
    render(<ConnectionInfoPanel id="db" isPublic poolerEnabled={false} />);
    expect(
      screen.getByText("Couldn't load connection info"),
    ).toBeInTheDocument();
  });

  // Reveal is off while the strings are read, then Hide takes its place
  // (w3-routine/331).
  it("keeps the keyboard in the card through Reveal, a refusal and Hide", async () => {
    const user = userEvent.setup();
    reveal.mockImplementation(() => void (state.loading = true));
    hide.mockImplementation(() => void (state.info = null));
    const card = () => (
      <ConnectionInfoPanel id="db" isPublic poolerEnabled={false} />
    );
    const { rerender } = render(card());
    const revealButton = () =>
      screen.getByRole("button", { name: "Reveal connection info" });
    expect(document.body).toHaveFocus();

    const pressReveal = async (answer: Partial<typeof state>) => {
      await press(user, revealButton());
      rerender(card());
      leaveDisabled();
      expect(document.body).toHaveFocus();
      Object.assign(state, { loading: false }, answer);
      rerender(card());
    };
    await pressReveal({ error: new Error("forbidden") });
    expect(revealButton()).toHaveFocus();

    await pressReveal({
      error: undefined,
      info: {
        password: "s3cretpw",
        internalConnectionString: "postgresql://u:s3cretpw@db-rw:5432/db",
        externalConnectionString: "postgresql://u:s3cretpw@x.db.bex.co/db",
        psqlCommand: "PGPASSWORD=s3cretpw psql -h x.db.bex.co -U u db",
        serverCaCertificate: "",
        readReplicaConnectionStrings: [],
      },
    });
    expect(screen.getByRole("button", { name: "Show password" })).toHaveFocus();

    await press(
      user,
      screen.getByRole("button", { name: "Hide connection info" }),
    );
    rerender(card());
    expect(revealButton()).toHaveFocus();
  });

  // w4/m95: the external string pins sslmode=verify-full against a private
  // server CA, so a public database's reveal must hand over that CA and the
  // trust-file instructions — without ever weakening the TLS mode.
  it("offers the server CA download with verify-full trust instructions", async () => {
    state.info = {
      password: "s3cretpw",
      internalConnectionString: "postgresql://u:s3cretpw@db-rw.default:5432/db",
      externalConnectionString:
        "postgresql://u:s3cretpw@db.db.bex.co:5432/db?sslmode=verify-full",
      psqlCommand: "PGPASSWORD=s3cretpw psql 'host=db.db.bex.co …'",
      serverCaCertificate:
        "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n",
      readReplicaConnectionStrings: [],
    };
    const user = userEvent.setup();
    const createObjectURL = vi.fn(() => "blob:ca");
    const revokeObjectURL = vi.fn();
    vi.stubGlobal("URL", {
      ...URL,
      createObjectURL,
      revokeObjectURL,
    });
    // jsdom's Blob lacks .text(); capture the constructor input instead.
    const blobParts: unknown[] = [];
    vi.stubGlobal(
      "Blob",
      class {
        constructor(parts: unknown[]) {
          blobParts.push(...parts);
        }
      },
    );
    const click = vi
      .spyOn(HTMLAnchorElement.prototype, "click")
      .mockImplementation(() => {});
    try {
      render(<ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled={false} />);

      expect(screen.getByText("Server CA certificate")).toBeInTheDocument();
      // Instructions reference the per-database filename + PGSSLROOTCERT and
      // never suggest downgrading the TLS mode.
      expect(screen.getByText(/Download dpg-x-ca\.pem/)).toBeInTheDocument();
      expect(
        screen.getByText(/PGSSLROOTCERT="\/path\/to\/dpg-x-ca\.pem"/),
      ).toBeInTheDocument();
      expect(screen.queryByText(/sslmode=disable|sslmode=require/)).toBeNull();

      await user.click(
        screen.getByRole("button", { name: /download ca certificate/i }),
      );
      expect(createObjectURL).toHaveBeenCalledTimes(1);
      expect(blobParts).toEqual([
        "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n",
      ]);
      expect(click).toHaveBeenCalledTimes(1);
      expect(revokeObjectURL).toHaveBeenCalledWith("blob:ca");
    } finally {
      click.mockRestore();
      vi.unstubAllGlobals();
    }
  });

  // w2/m245: a public database serving a publicly trusted certificate returns
  // Render's URL and no CA, so nothing tells the user to download or trust one.
  it("asks for no CA download when the public certificate is publicly trusted", () => {
    state.info = {
      password: "s3cretpw",
      internalConnectionString: "postgresql://u:s3cretpw@db-rw.default:5432/db",
      externalConnectionString:
        "postgresql://u:s3cretpw@dpg-x.db.bex.co:5432/db",
      psqlCommand: "PGPASSWORD=s3cretpw psql -h dpg-x.db.bex.co -U u db",
      serverCaCertificate: "",
      readReplicaConnectionStrings: [],
    };
    render(<ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled={false} />);
    expect(screen.getByText("External connection string")).toBeInTheDocument();
    // The password stays masked in the URL until Show password (w4/586).
    expect(
      screen.getByText("postgresql://u:••••••••@dpg-x.db.bex.co:5432/db"),
    ).toBeInTheDocument();
    expect(screen.queryByText("Server CA certificate")).toBeNull();
    expect(
      screen.queryByRole("button", { name: /download ca certificate/i }),
    ).toBeNull();
    expect(screen.queryByText(/PGSSLROOTCERT|root\.crt|\.pem/)).toBeNull();
  });

  // w3-routine/288: the API answers a private database's external URL and
  // psql command, as Render's does (w9-routine/140), but nothing admits a
  // connection to them. As on Render, each reads why, and where to change it.
  describe("while no IP rule admits external traffic", () => {
    const PRIVATE: ConnectionInfoView = {
      password: "s3cretpw",
      internalConnectionString: "postgresql://u:s3cretpw@dpg-x-a:5432/db",
      externalConnectionString:
        "postgresql://u:s3cretpw@dpg-x.db.bex.co:5432/db",
      psqlCommand: "PGPASSWORD=s3cretpw psql -h dpg-x.db.bex.co -U u db",
      serverCaCertificate: "",
      readReplicaConnectionStrings: [],
    };
    /** Pooling on, one replica: a private database's routed hosts are empty. */
    const PRIVATE_POOLED: ConnectionInfoView = {
      ...PRIVATE,
      internalConnectionPoolString: "postgresql://u:s3cretpw@dpg-x-a:6432/db",
      externalConnectionPoolString: "",
      readReplicaConnectionStrings: [
        {
          name: "reports",
          internalConnectionString:
            "postgresql://u:s3cretpw@dpg-x-ro-reports.ns.svc:5432/db",
          externalConnectionString: null,
        },
      ],
      replicaConnectionPoolStrings: [
        {
          name: "reports",
          internal: "postgresql://u:s3cretpw@dpg-x-ro-reports.ns.svc:6432/db",
          external: "",
        },
      ],
    };
    const expectClosed = (label: string, networkingOf = "dpg-x") => {
      const closed = row(label);
      expect(closed).toHaveTextContent(`${label}${CLOSED}`);
      expect(
        within(closed).getByRole("link", { name: "Networking" }),
      ).toHaveAttribute("href", `/databases/${networkingOf}/info#networking`);
      expect(within(closed).queryByRole("button")).toBeNull();
    };

    it("says so in place of the external URL and the psql command, and keeps the rest", () => {
      state.info = PRIVATE;
      const { container } = render(
        <ConnectionInfoPanel
          id="dpg-x"
          isPublic={false}
          poolerEnabled={false}
        />,
      );
      expectClosed("External connection string");
      expectClosed("psql command");
      expect(container.textContent).not.toContain("db.bex.co");
      expect(screen.getByText("Password")).toBeInTheDocument();
      expect(
        screen.getByText("postgresql://u:••••••••@dpg-x-a:5432/db"),
      ).toBeInTheDocument();
      expect(screen.queryByText(/pooled connection/)).toBeNull();
    });

    it("says so for the pooled URL and each replica's external URLs too", () => {
      state.info = PRIVATE_POOLED;
      render(<ConnectionInfoPanel id="dpg-x" isPublic={false} poolerEnabled />);
      for (const label of [
        "External connection string",
        "psql command",
        "External connection string, read replica reports",
        "External pooled connection",
        "External pooled connection, read replica reports",
      ]) {
        expectClosed(label);
      }
      for (const internal of [
        "Internal connection string",
        "Internal connection string, read replica reports",
        "Internal pooled connection",
        "Internal pooled connection, read replica reports",
      ]) {
        expect(within(row(internal)).getByRole("button")).toBeInTheDocument();
      }
    });

    it("still says pooling is starting while the pooler has no hosts", () => {
      state.info = { ...PRIVATE, internalConnectionPoolString: "" };
      render(<ConnectionInfoPanel id="dpg-x" isPublic={false} poolerEnabled />);
      expect(
        screen.getByText(/Connection pooling is starting/),
      ).toBeInTheDocument();
      expect(screen.queryByText("External pooled connection")).toBeNull();
    });

    it("links a read replica's card to its Postgres's rules", () => {
      state.info = PRIVATE;
      render(
        <ConnectionInfoPanel
          id="dpg-main-ro-reports"
          isPublic={false}
          poolerEnabled={false}
        />,
      );
      expectClosed("External connection string", "dpg-main");
      expectClosed("psql command", "dpg-main");
    });

    // Both are about external connections, so a snapshot taken while public
    // stops showing them with the strings.
    it("shows no certificate note and no server CA", () => {
      state.info = {
        ...PRIVATE,
        externalCertificate: "pending",
        serverCaCertificate:
          "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n",
      };
      render(
        <ConnectionInfoPanel
          id="dpg-x"
          isPublic={false}
          poolerEnabled={false}
        />,
      );
      expect(screen.queryByText(/Publicly trusted certificate/)).toBeNull();
      expect(screen.queryByText("Server CA certificate")).toBeNull();
    });

    describe("and when that changes under a revealed card", () => {
      const card = (isPublic: boolean) => (
        <ConnectionInfoPanel id="dpg-x" isPublic={isPublic} poolerEnabled />
      );
      const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

      beforeEach(() => {
        vi.useFakeTimers();
      });
      afterEach(() => {
        vi.useRealTimers();
      });

      it("shows the strings from the first rule, then reads once more for the hosts it publishes", async () => {
        state.info = PRIVATE_POOLED;
        const { rerender } = render(card(false));
        await wait(CONVERGING_POLL_INTERVAL_MS * 2);
        expect(reveal).not.toHaveBeenCalled();

        rerender(card(true));
        expect(screen.queryByText(/External traffic not allowed/)).toBeNull();
        expect(row("External connection string")).toHaveTextContent(
          "postgresql://u:••••••••@dpg-x.db.bex.co:5432/db",
        );
        expect(row("psql command")).toHaveTextContent(
          "psql -h dpg-x.db.bex.co -U u db",
        );
        expect(reveal).not.toHaveBeenCalled();

        await wait(CONVERGING_POLL_INTERVAL_MS);
        expect(reveal).toHaveBeenCalledTimes(1);
        state.info = {
          ...PRIVATE_POOLED,
          externalConnectionPoolString:
            "postgresql://u:s3cretpw@dpg-x-pool.db.bex.co:5432/db",
        };
        rerender(card(true));
        expect(row("External pooled connection")).toHaveTextContent(
          "dpg-x-pool.db.bex.co",
        );
        await wait(CONVERGING_POLL_INTERVAL_MS * 2);
        expect(reveal).toHaveBeenCalledTimes(1);
      });

      it("takes the strings away with the last rule, without another read", async () => {
        state.info = PRIVATE_POOLED;
        const { container, rerender } = render(card(true));
        expect(container.textContent).toContain("dpg-x.db.bex.co");

        rerender(card(false));
        expect(container.textContent).not.toContain("db.bex.co");
        expectClosed("External connection string");
        expectClosed("psql command");
        await wait(CONVERGING_POLL_INTERVAL_MS * 2);
        expect(reveal).not.toHaveBeenCalled();
      });

      // The answer was asked for while private, so it is the private one.
      it("reads again for a reveal that was in flight when the first rule was added", async () => {
        const { rerender } = render(card(false));
        act(() =>
          screen
            .getByRole("button", { name: /reveal connection info/i })
            .click(),
        );
        expect(reveal).toHaveBeenCalledTimes(1);
        rerender(card(true));
        await wait(CONVERGING_POLL_INTERVAL_MS);
        expect(reveal).toHaveBeenCalledTimes(1);

        state.info = PRIVATE;
        rerender(card(true));
        await wait(CONVERGING_POLL_INTERVAL_MS);
        expect(reveal).toHaveBeenCalledTimes(2);
      });

      // w3-routine/292: the card keeps its strings through a return to the tab,
      // whose permission check may outlast the wait for that one read.
      it("leaves the read for after a permission check that is still running", async () => {
        state.info = PRIVATE;
        const { rerender } = render(card(false));
        vi.mocked(useCapabilities).mockReturnValue(
          mockCapabilities({ loaded: false, canViewSensitive: false }),
        );
        rerender(card(true));
        await wait(CONVERGING_POLL_INTERVAL_MS * 2);
        expect(reveal).not.toHaveBeenCalled();

        vi.mocked(useCapabilities).mockReturnValue(PERMISSIVE);
        rerender(card(true));
        await wait(CONVERGING_POLL_INTERVAL_MS);
        expect(reveal).toHaveBeenCalledTimes(1);
      });

      it("reads nothing for a card that was never revealed, or was hidden again", async () => {
        const { rerender } = render(card(false));
        rerender(card(true));
        await wait(CONVERGING_POLL_INTERVAL_MS * 2);
        expect(reveal).not.toHaveBeenCalled();

        rerender(card(false));
        state.info = PRIVATE;
        rerender(card(true));
        state.info = null;
        rerender(card(true));
        await wait(CONVERGING_POLL_INTERVAL_MS * 2);
        expect(reveal).not.toHaveBeenCalled();
      });

      it("reads a public database once, on the click", async () => {
        const { rerender } = render(card(true));
        act(() =>
          screen
            .getByRole("button", { name: /reveal connection info/i })
            .click(),
        );
        state.info = PRIVATE;
        rerender(card(true));
        await wait(CONVERGING_POLL_INTERVAL_MS * 2);
        expect(reveal).toHaveBeenCalledTimes(1);
      });
    });
  });

  // w4/m357: a new public database whose publicly trusted certificate is
  // still issuing (or failed) said nothing, so a copied verify-full URL just
  // failed on a stock client. The card now says why, and how to connect.
  describe("publicly trusted certificate note", () => {
    const privateCA = (externalCertificate: string): ConnectionInfoView => ({
      password: "pw",
      internalConnectionString: "postgresql://u:pw@db-rw.default:5432/db",
      externalConnectionString:
        "postgresql://u:pw@dpg-x.db.bex.co:5432/db?sslmode=verify-full",
      psqlCommand:
        "PGPASSWORD=pw psql 'host=dpg-x.db.bex.co sslmode=verify-full'",
      serverCaCertificate:
        "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n",
      externalCertificate,
      readReplicaConnectionStrings: [],
    });

    it("says the certificate is being issued while pending", () => {
      state.info = privateCA("pending");
      render(<ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled={false} />);
      expect(
        screen.getByText("Publicly trusted certificate is being issued"),
      ).toBeInTheDocument();
      expect(screen.getByText(/sslmode=require/)).toBeInTheDocument();
      expect(screen.getByText("Server CA certificate")).toBeInTheDocument();
    });

    it("says issuance failed and the CA path works", () => {
      state.info = privateCA("failed");
      render(<ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled={false} />);
      expect(
        screen.getByText("Publicly trusted certificate not issued yet"),
      ).toBeInTheDocument();
      expect(
        screen.getByText(/The CA path works meanwhile/),
      ).toBeInTheDocument();
      expect(
        screen.queryByText("Publicly trusted certificate is being issued"),
      ).toBeNull();
    });

    it("says nothing once trusted, or without a managed certificate", () => {
      for (const externalCertificate of ["publiclyTrusted", ""]) {
        state.info = {
          ...privateCA(externalCertificate),
          externalConnectionString: "postgresql://u:pw@dpg-x.db.bex.co:5432/db",
          serverCaCertificate: "",
        };
        const { unmount } = render(
          <ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled={false} />,
        );
        expect(screen.queryByText(/Publicly trusted certificate/)).toBeNull();
        unmount();
      }
    });
  });

  // w6/m1096: Render's Connections lists the Connection Pool URLs while
  // pooling is on, so the pooled strings moved here from Access control. They
  // carry the password, masked under the card's one toggle (w5/185, w4/586).
  describe("pooled URLs", () => {
    const pooledInfo = (
      overrides: Partial<ConnectionInfoView> = {},
    ): ConnectionInfoView => ({
      password: "s3cretPw",
      internalConnectionString: "postgresql://app_user:s3cretPw@app-a:5432/app",
      externalConnectionString: "",
      psqlCommand: "PGPASSWORD=s3cretPw psql -h app-a -U app_user app",
      serverCaCertificate: "",
      readReplicaConnectionStrings: [],
      internalConnectionPoolString:
        "postgresql://app_user:s3cretPw@app-a:6432/app",
      externalConnectionPoolString:
        "postgresql://app_user:s3cretPw@app-pool.db.bex.co:5432/app",
      replicaConnectionPoolStrings: [],
      ...overrides,
    });

    it("lists them after the direct strings, masked until shown", async () => {
      state.info = pooledInfo();
      const user = userEvent.setup();
      const { container } = render(
        <ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled />,
      );
      const labels = [
        "Internal connection string",
        "psql command",
        "Internal pooled connection",
        "External pooled connection",
      ].map((label) => screen.getByText(label));
      for (let i = 1; i < labels.length; i++) {
        expect(
          labels[i - 1].compareDocumentPosition(labels[i]) &
            Node.DOCUMENT_POSITION_FOLLOWING,
        ).toBeTruthy();
      }
      expect(container.textContent).not.toContain("s3cretPw");
      expect(
        screen.getByText("postgresql://app_user:••••••••@app-a:6432/app"),
      ).toBeInTheDocument();
      await user.click(
        screen.getByRole("button", {
          name: /Copy .*External pooled connection/,
        }),
      );
      expect(await navigator.clipboard.readText()).toBe(
        "postgresql://app_user:s3cretPw@app-pool.db.bex.co:5432/app",
      );
      await user.click(screen.getByRole("button", { name: "Show password" }));
      expect(
        screen.getByText(
          "postgresql://app_user:s3cretPw@app-pool.db.bex.co:5432/app",
        ),
      ).toBeInTheDocument();
    });

    // A password a URL percent-encodes is masked as the URL spells it.
    it("masks a percent-encoded password in a pooled URL", () => {
      state.info = pooledInfo({
        password: "p@ss",
        internalConnectionPoolString:
          "postgresql://app_user:p%40ss@app-a:6432/app",
        externalConnectionPoolString: "",
      });
      const { container } = render(
        <ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled />,
      );
      expect(container.textContent).not.toContain("p%40ss");
      expect(
        screen.getByText("postgresql://app_user:••••••••@app-a:6432/app"),
      ).toBeInTheDocument();
    });

    // w6/m458, w6/m467: Render pools every read replica of a pooled
    // database, each in its own pool.
    it("lists each read replica's pooled strings", () => {
      const replicaString = (name: string, host: string, port: number) =>
        `postgresql://app_user:s3cretPw@app-rp-${name}.${host}:${port}/app`;
      state.info = pooledInfo({
        externalConnectionPoolString: "",
        replicaConnectionPoolStrings: ["analytics", "reports"].map((name) => ({
          name,
          internal: replicaString(name, "ns.svc", 6432),
          external: replicaString(name, "db.bex.co", 5432),
        })),
      });
      const { container } = render(
        <ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled />,
      );
      for (const name of ["analytics", "reports"]) {
        expect(
          screen.getByText(`Internal pooled connection, read replica ${name}`),
        ).toBeInTheDocument();
        expect(
          screen.getByText(
            `postgresql://app_user:••••••••@app-rp-${name}.db.bex.co:5432/app`,
          ),
        ).toBeInTheDocument();
      }
      expect(container.textContent).not.toContain("s3cretPw");
    });

    it("says pooling is starting until the operator publishes the pooler", () => {
      state.info = pooledInfo({
        internalConnectionPoolString: "",
        externalConnectionPoolString: "",
      });
      render(<ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled />);
      expect(
        screen.getByText(/Connection pooling is starting/),
      ).toBeInTheDocument();
      expect(screen.queryByText(/pooled connection$/)).toBeNull();
    });

    it("shows none while pooling is off", () => {
      state.info = pooledInfo();
      render(<ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled={false} />);
      expect(screen.queryByText(/pooled connection/)).toBeNull();
      expect(screen.queryByText(/Connection pooling is starting/)).toBeNull();
    });
  });

  // w5/m1055: direct read-replica connection strings sit in the Connections
  // card under the same password toggle and copy rules as the primary.
  describe("read replica direct connection strings", () => {
    it("renders no replica fields when readReplicaConnectionStrings is empty", () => {
      state.info = {
        password: "pw",
        internalConnectionString: "postgresql://u:pw@db-rw.default:5432/db",
        externalConnectionString: "",
        psqlCommand: "PGPASSWORD=pw psql …",
        serverCaCertificate: "",
        readReplicaConnectionStrings: [],
      };
      render(<ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled={false} />);
      expect(screen.queryByText(/read replica/i)).toBeNull();
    });

    it("shows a private read replica's internal string and copies the full credentialed URL", async () => {
      state.info = {
        password: "s3cretpw",
        internalConnectionString:
          "postgresql://u:s3cretpw@db-rw.default:5432/db",
        externalConnectionString: "",
        psqlCommand: "PGPASSWORD=s3cretpw psql …",
        serverCaCertificate: "",
        readReplicaConnectionStrings: [
          {
            name: "analytics",
            internalConnectionString:
              "postgresql://u:s3cretpw@db-ro-analytics-ro.default:5432/db",
            externalConnectionString: null,
          },
        ],
      };
      const user = userEvent.setup();
      const { container } = render(
        <ConnectionInfoPanel
          id="dpg-x"
          isPublic={false}
          poolerEnabled={false}
        />,
      );

      expect(
        screen.getByText("Internal connection string, read replica analytics"),
      ).toBeInTheDocument();
      expect(
        row("External connection string, read replica analytics"),
      ).toHaveTextContent(CLOSED);
      expect(container.textContent).not.toContain("s3cretpw");
      expect(
        screen.getByText(
          "postgresql://u:••••••••@db-ro-analytics-ro.default:5432/db",
        ),
      ).toBeInTheDocument();

      await user.click(
        screen.getByRole("button", {
          name: /Copy .*Internal connection string, read replica analytics/,
        }),
      );
      expect(await navigator.clipboard.readText()).toBe(
        "postgresql://u:s3cretpw@db-ro-analytics-ro.default:5432/db",
      );

      await user.click(screen.getByRole("button", { name: "Show password" }));
      expect(
        screen.getByText(
          "postgresql://u:s3cretpw@db-ro-analytics-ro.default:5432/db",
        ),
      ).toBeInTheDocument();
    });

    it("renders internal and external strings for multiple public replicas under the shared password toggle", async () => {
      state.info = {
        password: "s3cretpw",
        internalConnectionString:
          "postgresql://u:s3cretpw@db-rw.default:5432/db",
        externalConnectionString:
          "postgresql://u:s3cretpw@dpg-x.db.bex.co:5432/db",
        psqlCommand: "PGPASSWORD=s3cretpw psql -h dpg-x.db.bex.co -U u db",
        serverCaCertificate: "",
        readReplicaConnectionStrings: [
          {
            name: "analytics",
            internalConnectionString:
              "postgresql://u:s3cretpw@dpg-x-ro-analytics-ro.default:5432/db",
            externalConnectionString:
              "postgresql://u:s3cretpw@dpg-x-ro-analytics.db.bex.co:5432/db",
          },
          {
            name: "reporting",
            internalConnectionString:
              "postgresql://u:s3cretpw@dpg-x-ro-reporting-ro.default:5432/db",
            externalConnectionString:
              "postgresql://u:s3cretpw@dpg-x-ro-reporting.db.bex.co:5432/db",
          },
        ],
      };
      const user = userEvent.setup();
      const { container } = render(
        <ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled={false} />,
      );

      for (const name of ["analytics", "reporting"]) {
        expect(
          screen.getByText(`Internal connection string, read replica ${name}`),
        ).toBeInTheDocument();
        expect(
          screen.getByText(`External connection string, read replica ${name}`),
        ).toBeInTheDocument();
        expect(
          screen.getByText(
            `postgresql://u:••••••••@dpg-x-ro-${name}-ro.default:5432/db`,
          ),
        ).toBeInTheDocument();
        expect(
          screen.getByText(
            `postgresql://u:••••••••@dpg-x-ro-${name}.db.bex.co:5432/db`,
          ),
        ).toBeInTheDocument();
      }
      expect(container.textContent).not.toContain("s3cretpw");

      await user.click(
        screen.getByRole("button", {
          name: /Copy .*External connection string, read replica reporting/,
        }),
      );
      expect(await navigator.clipboard.readText()).toBe(
        "postgresql://u:s3cretpw@dpg-x-ro-reporting.db.bex.co:5432/db",
      );

      await user.click(screen.getByRole("button", { name: "Show password" }));
      expect(
        screen.getByText(
          "postgresql://u:s3cretpw@dpg-x-ro-analytics.db.bex.co:5432/db",
        ),
      ).toBeInTheDocument();
      expect(
        screen.getByText(
          "postgresql://u:s3cretpw@dpg-x-ro-reporting.db.bex.co:5432/db",
        ),
      ).toBeInTheDocument();

      await user.click(screen.getByRole("button", { name: "Hide password" }));
      expect(container.textContent).not.toContain("s3cretpw");
    });

    // A pooled database lists each replica twice: its direct URL with the
    // primary's direct strings, then its pooled URL with the pooled ones.
    it("lists a pooled replica's direct URL before the pooled URLs", () => {
      state.info = {
        password: "s3cretpw",
        internalConnectionString: "postgresql://u:s3cretpw@dpg-x-a:5432/db",
        externalConnectionString: "",
        psqlCommand: "PGPASSWORD=s3cretpw psql …",
        serverCaCertificate: "",
        internalConnectionPoolString: "postgresql://u:s3cretpw@dpg-x-a:6432/db",
        externalConnectionPoolString: "",
        readReplicaConnectionStrings: [
          {
            name: "analytics",
            internalConnectionString:
              "postgresql://u:s3cretpw@dpg-x-ro-analytics-a:5432/db",
            externalConnectionString: null,
          },
        ],
        replicaConnectionPoolStrings: [
          {
            name: "analytics",
            internal: "postgresql://u:s3cretpw@dpg-x-ro-analytics-a:6432/db",
            external: "",
          },
        ],
      };
      const { container } = render(
        <ConnectionInfoPanel id="dpg-x" isPublic poolerEnabled />,
      );
      const labels = [
        "psql command",
        "Internal connection string, read replica analytics",
        "Internal pooled connection",
        "Internal pooled connection, read replica analytics",
      ].map((label) => screen.getByText(label));
      for (let i = 1; i < labels.length; i++) {
        expect(
          labels[i - 1].compareDocumentPosition(labels[i]) &
            Node.DOCUMENT_POSITION_FOLLOWING,
        ).toBeTruthy();
      }
      expect(container.textContent).not.toContain("s3cretpw");
    });
  });
});
