import { beforeEach, describe, it, expect, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { PlatformSubdomainRow } from "@/features/services/components/platform-subdomain-section";

// Stub the mutation hook so tests don't need an Apollo context.
const mockSetSubdomainPolicy = vi.fn().mockResolvedValue(true);
let mockError: string | null = null;
vi.mock("@/features/services/hooks/use-subdomain-policy", () => ({
  useSubdomainPolicy: () => ({
    setSubdomainPolicy: mockSetSubdomainPolicy,
    busy: false,
    error: mockError,
  }),
}));

const WEB = { name: "web", type: "web_service" };

/** A custom domain as bex-api answers it: its record targets the platform host. */
const domain = (name: string, value = "web.onbex.co") => ({
  name,
  dnsRecord: { type: "CNAME", name: name.split(".")[0], value },
});

describe("PlatformSubdomainRow", () => {
  beforeEach(() => {
    mockSetSubdomainPolicy.mockClear();
    mockError = null;
  });

  // w4/844: Render's description, with "platform" for Render.
  it("describes the setting in Render's words", () => {
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="https://web.onbex.co"
        renderSubdomainPolicy="enabled"
      />,
    );
    expect(
      screen.getByText(
        "If enabled, your service remains reachable at its platform subdomain in addition to all custom domains. Disable to serve exclusively from custom domains.",
      ),
    ).toBeInTheDocument();
  });

  it("says the service is reachable at the URL link while enabled", () => {
    const { container } = render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="https://web.onbex.co"
        renderSubdomainPolicy="enabled"
      />,
    );
    expect(container).toHaveTextContent(
      "Your service is reachable at https://web.onbex.co.",
    );
  });

  it("shows the inline error under the switch", () => {
    mockError =
      "An error occurred while disabling platform subdomain. Please try again.";
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="https://web.onbex.co"
        renderSubdomainPolicy="enabled"
      />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(mockError);
  });

  it("shows the service URL as a link when policy is enabled", () => {
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="https://web.onbex.co"
        renderSubdomainPolicy="enabled"
      />,
    );

    const link = screen.getByRole("link", { name: /web\.onbex\.co/ });
    expect(link).toHaveAttribute("href", "https://web.onbex.co");
    expect(link).toHaveAttribute("target", "_blank");
    expect(screen.getByText("Enabled")).toBeInTheDocument();
  });

  it.each([null, ""])(
    "names the platform subdomain when enabled but the service has no URL yet (%j)",
    (url) => {
      const { container } = render(
        <PlatformSubdomainRow
          serviceId="my-svc"
          service={WEB}
          url={url}
          renderSubdomainPolicy="enabled"
        />,
      );

      expect(screen.queryByRole("link")).not.toBeInTheDocument();
      expect(container).toHaveTextContent(
        "Your service is reachable at its platform subdomain.",
      );
    },
  );

  // w3-routine/271: `url` is the address that serves, so with the subdomain
  // off bex-api answers "" or the first verified custom domain.
  it.each([
    ["no address serves", ""],
    ["a verified custom domain serves", "https://app.example.com"],
  ])(
    "names the platform address, as a link and in the Enable dialog, while disabled and %s",
    async (_, url) => {
      const user = userEvent.setup();
      const { container } = render(
        <PlatformSubdomainRow
          serviceId="my-svc"
          service={WEB}
          url={url}
          renderSubdomainPolicy="disabled"
          domains={[domain("app.example.com")]}
        />,
      );

      expect(
        screen.getByRole("link", { name: /web\.onbex\.co/ }),
      ).toHaveAttribute("href", "https://web.onbex.co");
      expect(container).toHaveTextContent(
        "Your service is not reachable at https://web.onbex.co.",
      );
      expect(screen.getByText("Disabled")).toBeInTheDocument();

      await user.click(screen.getByRole("switch"));
      expect(screen.getByRole("alertdialog")).toHaveTextContent(
        "This will resume public internet traffic to your service at https://web.onbex.co.",
      );
    },
  );

  it.each(["", "https://app.example.com"])(
    "names no address while disabled and the domains are not read yet (url %j)",
    (url) => {
      const { container } = render(
        <PlatformSubdomainRow
          serviceId="my-svc"
          service={WEB}
          url={url}
          renderSubdomainPolicy="disabled"
          domains={[]}
        />,
      );
      expect(screen.queryByRole("link")).not.toBeInTheDocument();
      expect(container).toHaveTextContent(
        "Your service is not reachable at its platform subdomain.",
      );
    },
  );

  // A Blueprint's primary domain is the service's url with the subdomain on.
  it("names the platform address in the Disable dialog when a custom domain is the url", async () => {
    const user = userEvent.setup();
    const { container } = render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="https://app.example.com"
        renderSubdomainPolicy="enabled"
        domains={[domain("app.example.com")]}
      />,
    );
    expect(container).toHaveTextContent(
      "Your service is reachable at https://web.onbex.co.",
    );
    await user.click(screen.getByRole("switch"));
    expect(screen.getByRole("alertdialog")).toHaveTextContent(
      "unreachable from the public internet at https://web.onbex.co.",
    );
  });

  it("defaults to enabled when policy is null", () => {
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="https://web.onbex.co"
        renderSubdomainPolicy={null}
      />,
    );

    const link = screen.getByRole("link", { name: /web\.onbex\.co/ });
    expect(link).toBeInTheDocument();
  });

  // codex-security target #4: a non-http(s) URL must never become a live href.
  it("renders a non-http(s) URL as inert text, not a link", () => {
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="javascript:alert(document.domain)"
        renderSubdomainPolicy="enabled"
      />,
    );

    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    // The value is still shown (as escaped text), just not clickable.
    expect(
      screen.getByText("javascript:alert(document.domain)"),
    ).toBeInTheDocument();
  });

  // w4/m965: Render's switch opens a typed confirmation before it changes
  // anything ("Toggle the Render Subdomain setting to Disabled and confirm."),
  // titled for the action, with the service's type words and name as the phrase.
  it("turns the subdomain off only after Render's typed confirmation", async () => {
    const user = userEvent.setup();
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="https://web.onbex.co"
        renderSubdomainPolicy="enabled"
        domains={[domain("app.example.com")]}
      />,
    );

    await user.click(screen.getByRole("switch"));
    const dialog = screen.getByRole("alertdialog", {
      name: "Disable Platform Subdomain",
    });
    expect(dialog).toHaveTextContent(
      "This service will be unreachable from the public internet at https://web.onbex.co. bex will still serve traffic for all custom domains.",
    );
    expect(dialog).toHaveTextContent(
      "Type sudo subdomain web service web below to confirm.",
    );
    const confirm = within(dialog).getByRole("button", {
      name: "Disable Platform Subdomain",
    });
    expect(confirm).toBeDisabled();

    const input = within(dialog).getByRole("textbox");
    // The action is not part of Render's phrase.
    await user.type(input, "sudo subdomain disable web");
    expect(confirm).toBeDisabled();
    await user.clear(input);
    await user.type(input, "sudo subdomain web service web");
    expect(confirm).toBeEnabled();
    expect(mockSetSubdomainPolicy).not.toHaveBeenCalled();

    await user.click(confirm);
    expect(mockSetSubdomainPolicy).toHaveBeenCalledExactlyOnceWith(
      "my-svc",
      "disabled",
      "web",
    );
    await waitFor(() =>
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument(),
    );
  });

  it("changes nothing when the confirmation is cancelled", async () => {
    const user = userEvent.setup();
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="https://web.onbex.co"
        renderSubdomainPolicy="enabled"
        domains={[domain("app.example.com")]}
      />,
    );

    await user.click(screen.getByRole("switch"));
    const dialog = screen.getByRole("alertdialog");
    await user.type(
      within(dialog).getByRole("textbox"),
      "sudo subdomain web service web",
    );
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));

    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(mockSetSubdomainPolicy).not.toHaveBeenCalled();
    expect(screen.getByRole("switch")).toBeChecked();

    // Opening it again starts from an empty phrase.
    await user.click(screen.getByRole("switch"));
    expect(
      within(screen.getByRole("alertdialog")).getByRole("textbox"),
    ).toHaveValue("");
  });

  it("turns the subdomain back on behind Render's Enable confirmation, with the same phrase", async () => {
    const user = userEvent.setup();
    render(
      <PlatformSubdomainRow
        serviceId="my-site"
        service={{ name: "docs", type: "static_site" }}
        url=""
        renderSubdomainPolicy="disabled"
        domains={[domain("docs.example.com", "docs.onbex.co")]}
      />,
    );

    await user.click(screen.getByRole("switch"));
    const dialog = screen.getByRole("alertdialog", {
      name: "Enable Platform Subdomain",
    });
    expect(dialog).toHaveTextContent(
      "This will resume public internet traffic to your service at https://docs.onbex.co.",
    );
    // Render's ConfirmDeleteModal sets extra spaces aside (w1/294).
    await user.type(
      within(dialog).getByRole("textbox"),
      " sudo  subdomain static site docs",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Enable Platform Subdomain" }),
    );
    expect(mockSetSubdomainPolicy).toHaveBeenCalledExactlyOnceWith(
      "my-site",
      "enabled",
      "docs",
    );
  });

  it("names the platform subdomain when the service has no URL yet", async () => {
    const user = userEvent.setup();
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url={null}
        renderSubdomainPolicy="enabled"
        domains={[{ name: "app.example.com", dnsRecord: null }]}
      />,
    );

    await user.click(screen.getByRole("switch"));
    expect(screen.getByRole("alertdialog")).toHaveTextContent(
      "This service will be unreachable from the public internet at its platform subdomain.",
    );
  });

  // w4/m965: Render's switch reads only domains.length > 0, so a domain still
  // waiting on DNS, or only the redirect half of a pair, is enough.
  it("lets a service whose only domain is pending turn the subdomain off", () => {
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="https://web.onbex.co"
        renderSubdomainPolicy="enabled"
        domains={[domain("qa-20260925.example.com")]}
      />,
    );

    const toggle = screen.getByRole("switch", {
      name: "Toggle platform subdomain",
    });
    expect(toggle).toBeEnabled();
    expect(toggle).not.toHaveAccessibleDescription();
  });

  // w4/142: the switch says what to do before the click, in Render's words,
  // instead of a refusal toast after it.
  it("explains before the click that a custom domain must come first", () => {
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="https://web.onbex.co"
        renderSubdomainPolicy="enabled"
        domains={[]}
      />,
    );

    const toggle = screen.getByRole("switch", {
      name: "Toggle platform subdomain",
    });
    expect(toggle).toBeDisabled();
    expect(toggle).toHaveAccessibleDescription(
      "Add a custom domain before removing the platform subdomain.",
    );
  });

  it("never blocks turning a disabled subdomain back on", () => {
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="https://web.onbex.co"
        renderSubdomainPolicy="disabled"
        domains={[]}
      />,
    );
    expect(
      screen.getByRole("switch", { name: "Toggle platform subdomain" }),
    ).toBeEnabled();
  });
});
