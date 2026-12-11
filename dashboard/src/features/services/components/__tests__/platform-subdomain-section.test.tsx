import { beforeEach, describe, it, expect, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { PlatformSubdomainRow } from "@/features/services/components/platform-subdomain-section";

// Stub the mutation hook so tests don't need an Apollo context.
const mockSetSubdomainPolicy = vi.fn().mockResolvedValue(true);
vi.mock("@/features/services/hooks/use-subdomain-policy", () => ({
  useSubdomainPolicy: () => ({
    setSubdomainPolicy: mockSetSubdomainPolicy,
    busy: false,
  }),
}));

const WEB = { name: "web", type: "web_service" };

describe("PlatformSubdomainRow", () => {
  beforeEach(() => mockSetSubdomainPolicy.mockClear());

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

  it("shows a pending note when enabled but service has no URL yet", () => {
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url={null}
        renderSubdomainPolicy="enabled"
      />,
    );

    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(
      screen.getByText(/platform URL is assigned once the service is running/),
    ).toBeInTheDocument();
  });

  it("shows disabled note when policy is disabled", () => {
    render(
      <PlatformSubdomainRow
        serviceId="my-svc"
        service={WEB}
        url="https://web.onbex.co"
        renderSubdomainPolicy="disabled"
      />,
    );

    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(
      screen.getByText(/only reachable via custom domains/),
    ).toBeInTheDocument();
    expect(screen.getByText("Disabled")).toBeInTheDocument();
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
        domains={[{ name: "app.example.com" }]}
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
        domains={[{ name: "app.example.com" }]}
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
        url="https://docs.onbex.co"
        renderSubdomainPolicy="disabled"
        domains={[]}
      />,
    );

    await user.click(screen.getByRole("switch"));
    const dialog = screen.getByRole("alertdialog", {
      name: "Enable Platform Subdomain",
    });
    expect(dialog).toHaveTextContent(
      "This will resume public internet traffic to your service at https://docs.onbex.co.",
    );
    // Render's SudoCommand ignores case and repeated spaces.
    await user.type(
      within(dialog).getByRole("textbox"),
      "Sudo  subdomain static site docs",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Enable Platform Subdomain" }),
    );
    expect(mockSetSubdomainPolicy).toHaveBeenCalledExactlyOnceWith(
      "my-site",
      "enabled",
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
        domains={[{ name: "app.example.com" }]}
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
        domains={[{ name: "qa-20260925.example.com" }]}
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
