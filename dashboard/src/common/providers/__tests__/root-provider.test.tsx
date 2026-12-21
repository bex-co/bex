import { afterEach, describe, it, expect, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import { toast } from "sonner";
import { OryLocales } from "@ory/elements-react";
import { OryToast } from "@/common/lib/ory/ory-toast";
import { RootProvider } from "@/common/providers/root-provider";
import i18n, { ensureLanguage } from "@/i18n/init";

// The WorkspaceProvider pulls in Apollo/GraphQL; stub it out — this suite is
// about sonner-portaled Ory toasts inside RootProvider's bare AppToaster.
vi.mock("@/features/workspaces/context", () => ({
  WorkspaceProvider: ({ children }: { children: React.ReactNode }) => children,
}));
vi.mock("@/features/capabilities/context/capabilities-provider", () => ({
  CapabilitiesProvider: ({ children }: { children: React.ReactNode }) =>
    children,
}));
vi.mock("@/features/usage/context/payment-required", () => ({
  PaymentRequiredProvider: ({ children }: { children: React.ReactNode }) =>
    children,
}));

const SETTINGS_SAVED_MESSAGE = {
  id: 1050001,
  type: "success" as const,
  text: "Your changes have been saved!",
};

afterEach(async () => {
  act(() => {
    toast.dismiss();
  });
  await act(async () => {
    await i18n.changeLanguage("en");
  });
});

describe("RootProvider", () => {
  it("renders a real sonner-portaled OryToast without an ancestor IntlProvider and survives route unmount (w36/m1146)", async () => {
    const { rerender } = render(
      <RootProvider>
        <div data-testid="settings-route">Settings</div>
      </RootProvider>,
    );

    expect(screen.getByLabelText(/Notifications/)).toBeInTheDocument();

    // Fire the toast the way Ory's SettingsMessageToaster does via toast.custom
    // — the content portals into RootProvider's bare <AppToaster /> outside any
    // Ory <Settings> IntlProvider.
    act(() => {
      toast.custom((id) => (
        <OryToast id={id} message={SETTINGS_SAVED_MESSAGE} />
      ));
    });

    await waitFor(() =>
      expect(screen.getByTestId("ory/message/1050001")).toBeInTheDocument(),
    );
    expect(screen.getByText("Settings updated")).toBeInTheDocument();
    expect(
      screen.getByText(OryLocales.en["identities.messages.1050001"]),
    ).toBeInTheDocument();

    // Navigating away from `/settings` to `/` unmounts the Ory page while the
    // toast stays open in the root AppToaster; it must keep rendering cleanly.
    rerender(
      <RootProvider>
        <div data-testid="home-route">Home</div>
      </RootProvider>,
    );
    expect(screen.getByTestId("home-route")).toBeInTheDocument();
    expect(screen.getByTestId("ory/message/1050001")).toBeInTheDocument();
  });

  it("translates a sonner-portaled OryToast using the active i18next language", async () => {
    await ensureLanguage("de");
    await act(async () => {
      await i18n.changeLanguage("de");
    });

    render(<RootProvider>{null}</RootProvider>);

    act(() => {
      toast.custom((id) => (
        <OryToast id={id} message={SETTINGS_SAVED_MESSAGE} />
      ));
    });

    await waitFor(() =>
      expect(screen.getByTestId("ory/message/1050001")).toHaveTextContent(
        OryLocales.de["identities.messages.1050001"],
      ),
    );
    expect(screen.getByTestId("ory/message/1050001")).toHaveTextContent(
      OryLocales.de["settings.messages.toast-title.success"],
    );
  });
});
