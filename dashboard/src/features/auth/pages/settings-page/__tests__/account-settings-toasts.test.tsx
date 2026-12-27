import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import type { SettingsFlow } from "@ory/client-fetch";
import { toast } from "sonner";
import { AppToaster } from "@/common/providers/app-toaster";
import { AccountSettingsFlow } from "../account-settings-flow";

// The real settings card, the real sonner and the page's one Toaster: a
// message of Ory's is a toast like the dashboard's own.
const saved = {
  id: "flow-1",
  type: "browser",
  state: "success",
  ui: {
    action: "https://auth.bex.co/self-service/settings?flow=flow-1",
    method: "POST",
    nodes: [],
    messages: [
      { id: 1050001, type: "success", text: "Your changes have been saved!" },
    ],
  },
} as unknown as SettingsFlow;

const page = (settings: boolean) => (
  <>
    {settings && <AccountSettingsFlow flow={saved} />}
    <AppToaster />
  </>
);

beforeEach(() => {
  vi.stubGlobal("fetch", async () => Response.json({}));
});
afterEach(() => {
  act(() => {
    toast.dismiss();
  });
});

describe("a message on Account Settings", () => {
  it("shows once, beside the dashboard's own, and stays when the page is left", async () => {
    const { rerender } = render(page(true));
    act(() => {
      toast.success("API key created");
    });

    expect(await screen.findAllByText("Settings updated")).toHaveLength(1);
    expect(await screen.findAllByText("API key created")).toHaveLength(1);
    expect(screen.getAllByLabelText(/^Notifications/)).toHaveLength(1);

    rerender(page(false));
    expect(screen.getByText("Settings updated")).toBeInTheDocument();
  });

  it("goes when its Close button is pressed", async () => {
    render(page(true));
    await screen.findByText("Settings updated");

    fireEvent.click(screen.getByRole("button", { name: "Close" }));

    await waitFor(() =>
      expect(screen.queryByText("Settings updated")).toBeNull(),
    );
  });
});
