import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { NotificationSettingsPanel } from "@/features/notifications/components/notification-settings-panel";

const settingsState: {
  settings: {
    deployFailed: boolean;
  };
  loading: boolean;
  error: Error | undefined;
} = {
  settings: { deployFailed: true },
  loading: false,
  error: undefined,
};
vi.mock("@/features/notifications/hooks/use-notification-settings", () => ({
  useNotificationSettings: () => settingsState,
}));

const update = vi.fn();
vi.mock(
  "@/features/notifications/hooks/use-update-notification-settings",
  () => ({
    useUpdateNotificationSettings: () => ({ update, busy: false }),
  }),
);

beforeEach(() => {
  settingsState.settings = { deployFailed: true };
  settingsState.loading = false;
  settingsState.error = undefined;
  update.mockReset();
  update.mockResolvedValue(true);
});

describe("NotificationSettingsPanel", () => {
  it("offers only the failures switch: a deploy start or live is not emailed, as on Render", () => {
    render(<NotificationSettingsPanel />);

    const switches = screen.getAllByRole("switch");
    expect(switches).toHaveLength(1);
    expect(switches[0]).toHaveAttribute("aria-checked", "true"); // deployFailed
    expect(screen.getByText("Failures")).toBeInTheDocument();
    expect(screen.queryByText("Deploy started")).toBeNull();
    expect(screen.queryByText("Deploy succeeded")).toBeNull();
  });

  it("toggling the switch calls update with deployFailed flipped", async () => {
    const user = userEvent.setup();
    render(<NotificationSettingsPanel />);

    await user.click(screen.getByRole("switch")); // flip deployFailed true -> false

    expect(update).toHaveBeenCalledWith({ deployFailed: false });
  });

  it("shows an error state and no switches when the query fails", () => {
    settingsState.error = new Error("boom");
    render(<NotificationSettingsPanel />);

    expect(
      screen.getByText("Couldn't load notification settings"),
    ).toBeInTheDocument();
    expect(screen.queryAllByRole("switch")).toHaveLength(0);
  });
});

// w4/410: the page's one h1 is the /notifications PageHeader; this card
// titles its own section, the email channel.
describe("NotificationSettingsPanel heading", () => {
  it("titles its section as an h2", async () => {
    render(<NotificationSettingsPanel />);
    expect(
      await screen.findByRole("heading", { level: 2, name: "Email" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("heading", { level: 1 })).toBeNull();
  });
});
