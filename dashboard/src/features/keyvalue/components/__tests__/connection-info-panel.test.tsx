import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ConnectionInfoPanel } from "@/features/keyvalue/components/connection-info-panel";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { leaveDisabled, press } from "@/test/press";
import type { KeyValueConnectionInfoView } from "@/features/keyvalue/types";

const PERMISSIVE = mockCapabilities();

const SUSPENDED_NOTE =
  "This instance is suspended and accepts no connections, internal or external, until it is resumed.";
const RESTARTING_NOTE =
  "This instance is restarting and accepts connections again once it is available.";

const reveal = vi.fn();
const hide = vi.fn();
const state: {
  info: KeyValueConnectionInfoView | null;
  loading: boolean;
  error: Error | undefined;
} = { info: null, loading: false, error: undefined };

const enable = vi.fn();
vi.mock("@/features/keyvalue/hooks/use-enable-key-value-internal-auth", () => ({
  useEnableKeyValueInternalAuth: () => ({ enable, loading: false }),
}));

vi.mock("@/features/keyvalue/hooks/use-connection-info", () => ({
  useConnectionInfo: () => ({ ...state, reveal, hide }),
}));

beforeEach(() => {
  state.info = null;
  state.loading = false;
  state.error = undefined;
  reveal.mockReset();
  hide.mockReset();
  enable.mockReset();
  vi.mocked(useCapabilities).mockReturnValue(PERMISSIVE);
});

describe("ConnectionInfoPanel", () => {
  it("shows only the Reveal button until asked — nothing password-bearing on screen", () => {
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic={false}
      />,
    );
    expect(
      screen.getByRole("button", { name: /reveal connection info/i }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/redis:\/\//)).not.toBeInTheDocument();
    expect(reveal).not.toHaveBeenCalled();
  });

  it("calls reveal on click", async () => {
    const user = userEvent.setup();
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic={false}
      />,
    );
    await user.click(
      screen.getByRole("button", { name: /reveal connection info/i }),
    );
    expect(reveal).toHaveBeenCalledTimes(1);
  });

  it("disables Reveal for a member without can_view_sensitive — the URI is never fetched or rendered (w1/m76)", async () => {
    vi.mocked(useCapabilities).mockReturnValue({
      ...PERMISSIVE,
      role: "CONTRIBUTOR",
      canViewSensitive: false,
    });
    const user = userEvent.setup();
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic={false}
      />,
    );

    const revealButton = screen.getByRole("button", {
      name: /reveal connection info/i,
    });
    expect(revealButton).toBeDisabled();
    // A click on the disabled control never fires the fetch, and no
    // password-bearing redis:// URI ever reaches the screen.
    await user.click(revealButton);
    expect(reveal).not.toHaveBeenCalled();
    expect(screen.queryByText(/redis:\/\//)).not.toBeInTheDocument();
  });

  it("keeps Reveal enabled with can_view_sensitive, matching the databases panel", () => {
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic={false}
      />,
    );
    expect(
      screen.getByRole("button", { name: /reveal connection info/i }),
    ).toBeEnabled();
  });

  // w9/134: a private store's answer carries the external URL and a CLI
  // command over it, as Render's does, but its endpoint admits nothing. As in
  // Render's Connections section, both fields say external traffic is not
  // allowed and where to add a rule, and neither string reaches the screen.
  it("shows a private store's internal URL, and a note instead of its external URL and CLI command", () => {
    state.info = {
      internalConnectionString: "redis://kv:6379",
      externalConnectionString: "rediss://kv:s3cr3t@kv.kv.bex.co:6379",
      cliCommand:
        " REDISCLI_AUTH=s3cr3t valkey-cli --user kv -h kv.kv.bex.co --sni kv.kv.bex.co -p 6379 --tls",
    };
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic={false}
      />,
    );

    expect(screen.getByText("Internal Key Value URL")).toBeInTheDocument();
    expect(screen.getByText("redis://kv:6379")).toBeInTheDocument();
    expect(screen.getByText("External Key Value URL")).toBeInTheDocument();
    expect(screen.getByText("Valkey CLI command")).toBeInTheDocument();
    // The note names the control that publishes the store: an inbound IP rule
    // under Networking (w4/m116).
    expect(
      screen.getAllByText(/Add an inbound IP rule under Networking/i),
    ).toHaveLength(2);
    expect(screen.queryByText(/rediss:\/\//)).not.toBeInTheDocument();
    expect(screen.queryByText(/s3cr3t/)).not.toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: /^copy /i })).toHaveLength(1);
    expect(
      screen.queryByText(/External access is being enabled/i),
    ).not.toBeInTheDocument();
  });

  // w9/m521: the external URL is answered from the create, as on Render, and
  // shown at once; the note under it says the endpoint is not open yet.
  it("shows a public store's external URL with a pending note while its TLS listener opens", () => {
    state.info = {
      internalConnectionString: "redis://kv:6379",
      externalConnectionString: "rediss://kv:s3cr3t@kv.kv.bex.co:6379",
      cliCommand:
        " REDISCLI_AUTH=s3cr3t valkey-cli --user kv -h kv.kv.bex.co --sni kv.kv.bex.co -p 6379 --tls",
      externalCertificate: "pending",
    };
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic
      />,
    );
    expect(screen.getByText("External Key Value URL")).toBeInTheDocument();
    expect(
      screen.getByText("rediss://kv:s3cr3t@kv.kv.bex.co:6379"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/External access is being enabled/i),
    ).toBeInTheDocument();
    expect(screen.queryByText(/certificate failed/i)).not.toBeInTheDocument();
    expect(
      screen.queryByText(/Add an inbound IP rule under Networking/i),
    ).not.toBeInTheDocument();
  });

  // w4/m357 (rounds 254/304): issuance failed for hours and the card kept
  // promising "usually within a minute". It now says the URL does not connect
  // yet, and why, under the URL itself.
  it("shows a public store's external URL with a failed note when its certificate failed", () => {
    state.info = {
      internalConnectionString: "redis://kv:6379",
      externalConnectionString: "rediss://kv:s3cr3t@kv.kv.bex.co:6379",
      cliCommand:
        " REDISCLI_AUTH=s3cr3t valkey-cli --user kv -h kv.kv.bex.co --sni kv.kv.bex.co -p 6379 --tls",
      externalCertificate: "failed",
    };
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic
      />,
    );
    expect(
      screen.getByText("rediss://kv:s3cr3t@kv.kv.bex.co:6379"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/certificate failed, and bex retries it automatically/i),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/External access is being enabled/i),
    ).not.toBeInTheDocument();
  });

  it("adds no note under a public store's open external URL", () => {
    state.info = {
      internalConnectionString: "redis://kv:6379",
      externalConnectionString: "rediss://kv:s3cr3t@kv.kv.bex.co:6379",
      cliCommand:
        " REDISCLI_AUTH=s3cr3t valkey-cli --user kv -h kv.kv.bex.co --sni kv.kv.bex.co -p 6379 --tls",
      externalCertificate: "publiclyTrusted",
    };
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic
      />,
    );
    expect(
      screen.getByText("rediss://kv:s3cr3t@kv.kv.bex.co:6379"),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/External access is being enabled/i),
    ).not.toBeInTheDocument();
    expect(screen.queryByText(/certificate failed/i)).not.toBeInTheDocument();
  });

  // An older bex-api withheld the URL until the listener opened (w8/237).
  it("says a public store's external URL is still being enabled when the answer has none", () => {
    state.info = {
      internalConnectionString: "redis://kv:6379",
      externalConnectionString: "",
      cliCommand: " valkey-cli -h kv -p 6379",
    };
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic
      />,
    );
    expect(
      screen.queryByText("External Key Value URL"),
    ).not.toBeInTheDocument();
    expect(
      screen.getByText(/External access is being enabled/i),
    ).toBeInTheDocument();
  });

  // w3-routine/274: a suspended store has no process, so its listener is
  // closed and bex-api answers "pending" even for an issued certificate. The
  // card said to wait for it and to use the internal URL, which is as dead.
  it.each(["pending", "failed", "publiclyTrusted"])(
    "says a suspended public store accepts no connections, not that its certificate is %s",
    (externalCertificate) => {
      state.info = {
        internalConnectionString: "redis://kv:6379",
        externalConnectionString: "rediss://kv:s3cr3t@kv.kv.bex.co:6379",
        cliCommand: " REDISCLI_AUTH=s3cr3t valkey-cli --user kv --tls",
        externalCertificate,
      };
      render(
        <ConnectionInfoPanel
          id="kv"
          name="cache"
          internalAuth={false}
          isPublic
          closedNote={SUSPENDED_NOTE}
        />,
      );
      const note = screen.getByText(SUSPENDED_NOTE);
      // Under every string it speaks for, the last of them the CLI command.
      const cli = screen.getByText(/valkey-cli --user kv/);
      expect(
        cli.compareDocumentPosition(note) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
      expect(
        screen.getByText("rediss://kv:s3cr3t@kv.kv.bex.co:6379"),
      ).toBeInTheDocument();
      expect(screen.queryByText(/certificate/i)).not.toBeInTheDocument();
      expect(
        screen.queryByText(/External access is being enabled/i),
      ).not.toBeInTheDocument();
    },
  );

  // w3-routine/284: a restart closes the listener as a suspension does.
  it.each(["pending", "failed", "publiclyTrusted"])(
    "says a restarting public store is restarting, not that its certificate is %s",
    (externalCertificate) => {
      state.info = {
        internalConnectionString: "redis://kv:6379",
        externalConnectionString: "rediss://kv:s3cr3t@kv.kv.bex.co:6379",
        cliCommand: " REDISCLI_AUTH=s3cr3t valkey-cli --user kv --tls",
        externalCertificate,
      };
      render(
        <ConnectionInfoPanel
          id="kv"
          name="cache"
          internalAuth={false}
          isPublic
          externalCertificate={externalCertificate}
          closedNote={RESTARTING_NOTE}
        />,
      );
      expect(screen.getByText(RESTARTING_NOTE)).toBeInTheDocument();
      expect(
        screen.getByText("rediss://kv:s3cr3t@kv.kv.bex.co:6379"),
      ).toBeInTheDocument();
      expect(screen.queryByText(/certificate/i)).not.toBeInTheDocument();
    },
  );

  // Strings revealed while the store was down keep the "pending" read then.
  // The polled state is what says the endpoint is open again, or is not yet.
  it.each([
    ["publiclyTrusted", 0],
    ["pending", 1],
    [undefined, 1],
  ])(
    "once the store is back, a polled %s leaves %i note under strings revealed as pending",
    (externalCertificate, notes) => {
      state.info = {
        internalConnectionString: "redis://kv:6379",
        externalConnectionString: "rediss://kv:s3cr3t@kv.kv.bex.co:6379",
        cliCommand: " REDISCLI_AUTH=s3cr3t valkey-cli --user kv --tls",
        externalCertificate: "pending",
      };
      render(
        <ConnectionInfoPanel
          id="kv"
          name="cache"
          internalAuth={false}
          isPublic
          externalCertificate={externalCertificate}
        />,
      );
      expect(screen.queryAllByText(/certificate/i)).toHaveLength(notes);
    },
  );

  it("says so for a suspended private store's internal URL too", () => {
    state.info = {
      internalConnectionString: "redis://kv:6379",
      externalConnectionString: "rediss://kv:s3cr3t@kv.kv.bex.co:6379",
      cliCommand: " REDISCLI_AUTH=s3cr3t valkey-cli --user kv --tls",
    };
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic={false}
        closedNote={SUSPENDED_NOTE}
      />,
    );
    expect(screen.getByText("redis://kv:6379")).toBeInTheDocument();
    expect(screen.getByText(SUSPENDED_NOTE)).toBeInTheDocument();
  });

  it("says nothing of a suspension before the strings are revealed", () => {
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic
        closedNote={SUSPENDED_NOTE}
      />,
    );
    expect(screen.queryByText(SUSPENDED_NOTE)).not.toBeInTheDocument();
  });

  it("renders an error state when the reveal failed", () => {
    state.error = new Error("forbidden");
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic={false}
      />,
    );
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
      <ConnectionInfoPanel id="kv" name="cache" internalAuth isPublic />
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
        internalConnectionString: "redis://kv:6379",
        externalConnectionString: "rediss://kv:s3cr3t@kv.kv.bex.co:6379",
        cliCommand: " REDISCLI_AUTH=s3cr3t valkey-cli --user kv",
        externalCertificate: "publiclyTrusted",
      },
    });
    expect(
      screen.getByRole("button", { name: "Copy Internal Key Value URL" }),
    ).toHaveFocus();

    await press(
      user,
      screen.getByRole("button", { name: "Hide connection info" }),
    );
    rerender(card());
    expect(revealButton()).toHaveFocus();
  });

  // w5/m268: Render's Info → Connections "Enable Internal Authentication",
  // behind a confirmation that names what breaks; enable-only. It asks for
  // Render's command (w6/491).
  it("enables internal authentication once, and only after Render's command", async () => {
    const user = userEvent.setup();
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic={false}
      />,
    );
    expect(
      screen.getByText("Internal connections don't require a password."),
    ).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: "Enable Internal Authentication" }),
    );
    expect(enable).not.toHaveBeenCalled();
    const dialog = await screen.findByRole("alertdialog", {
      name: "Enable Internal Authentication",
    });
    expect(dialog).toHaveTextContent("This is an irreversible action.");
    expect(dialog).toHaveTextContent(
      "Any existing unauthenticated connections will stop working. To prevent disruption to your existing connections, follow these steps before enabling.",
    );
    // Render's link opens its own steps (w6/521).
    const steps = within(dialog).getByRole("link", { name: "these steps" });
    expect(steps).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/key-value#internal-authentication",
    );
    expect(steps).toHaveAttribute("target", "_blank");
    expect(dialog).toHaveTextContent(
      "Every open connection to this Key Value instance will close once, and clients have to reconnect.",
    );
    // Render's warns of a restart; bex restarts nothing of the store's.
    expect(dialog).not.toHaveTextContent(/restart/i);

    const field = within(dialog).getByLabelText("Sudo Command");
    const confirm = within(dialog).getByRole("button", {
      name: "Enable Internal Authentication",
    });
    await user.type(field, "sudo enable internal authentication on{Enter}");
    expect(confirm).toBeDisabled();
    await user.click(confirm);
    expect(enable).not.toHaveBeenCalled();

    await user.type(field, " cache{Enter}");
    expect(enable).toHaveBeenCalledExactlyOnceWith("kv", "cache");
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("offers no control once internal authentication is on", () => {
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth
        isPublic={false}
      />,
    );
    expect(
      screen.getByText("Internal connections require the password."),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Enable Internal Authentication" }),
    ).not.toBeInTheDocument();
  });

  it("disables enabling for a role that cannot change the store", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ canCreate: false }),
    );
    render(
      <ConnectionInfoPanel
        id="kv"
        name="cache"
        internalAuth={false}
        isPublic={false}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Enable Internal Authentication" }),
    ).toBeDisabled();
  });
});
