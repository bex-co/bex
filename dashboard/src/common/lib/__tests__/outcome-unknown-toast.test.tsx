import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { toast } from "sonner";
import {
  failureTitle,
  outcomeUnknownMessage,
} from "@/common/lib/graphql-error";
import { dismissOutcomeUnknown } from "@/common/lib/outcome-unknown-toast";
import { AppToaster } from "@/common/providers/app-toaster";
import { ConnectedAgentsPanel } from "@/features/connected-agents/components/connected-agents-panel";
import i18n, { ensureLanguage } from "@/i18n/init";

// The real sonner and the app's one Toaster, on a clock the test moves.
const WORDS =
  "No answer came back in time. This may still have gone through, so refresh the page to check before you try again.";

/** In steps, since React renders, and so starts sonner's next timer, after each. */
async function pass(ms: number) {
  for (let at = 0; at < ms; at += 100) {
    await act(() => vi.advanceTimersByTimeAsync(100));
  }
}
const shown = () => screen.queryAllByText(WORDS).length;

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(async () => {
  toast.dismiss();
  await pass(1_000);
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("a toast that says nobody knows whether a change was made", () => {
  // As the dashboard's surfaces raise it.
  it.each<[string, () => void, string]>([
    ["alone", () => toast.error(outcomeUnknownMessage()), "error"],
    [
      "under its heading",
      () =>
        toast.error(failureTitle("Couldn't save", outcomeUnknownMessage()), {
          description: outcomeUnknownMessage(),
        }),
      "error",
    ],
    [
      "as a warning",
      () => toast.warning(outcomeUnknownMessage(), { closeButton: true }),
      "warning",
    ],
  ])("stays until its × is pressed (%s)", async (_, raise, type) => {
    render(<AppToaster />);
    toast.error("Couldn't load more");
    raise();
    await pass(15_000);

    expect(screen.queryByText("Couldn't load more")).toBeNull();
    expect(shown()).toBe(1);
    expect(screen.getByText(WORDS).closest("li")).toHaveAttribute(
      "data-type",
      type,
    );

    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    await pass(1_000);
    expect(shown()).toBe(0);
  });

  it("stays when it was raised before the page could show it", async () => {
    toast.error(outcomeUnknownMessage());
    render(<AppToaster />);
    await pass(15_000);
    expect(shown()).toBe(1);
  });

  it("is there once, however many changes got no answer", async () => {
    render(<AppToaster />);
    for (let i = 0; i < 3; i++) {
      toast.error(outcomeUnknownMessage());
      await pass(5_000);
    }
    expect(shown()).toBe(1);
  });

  it.each(["success", "error", "warning"] as const)(
    "goes when a later change is answered (%s)",
    async (type) => {
      render(<AppToaster />);
      toast.error(outcomeUnknownMessage());
      await pass(15_000);
      toast[type]("The answer");
      await pass(1_000);
      expect(shown()).toBe(0);
      expect(screen.getByText("The answer")).toBeInTheDocument();
    },
  );

  it("does not go for an earlier answer, nor for a notice that is none", async () => {
    render(<AppToaster />);
    toast.success("Another change");
    await pass(1_000);
    toast.error(outcomeUnknownMessage());
    await pass(1_000);
    toast.info("The list shows running ones now");
    toast("Notifications are off");
    await pass(15_000);
    expect(shown()).toBe(1);
  });

  it("goes alone for an answer that raises no toast", async () => {
    render(<AppToaster />);
    toast.success("Another change");
    toast.error(outcomeUnknownMessage());
    await pass(1_000);
    dismissOutcomeUnknown();
    await pass(1_000);
    expect(shown()).toBe(0);
    expect(screen.getByText("Another change")).toBeInTheDocument();
  });

  it("stays in the person's language, with a × named in it", async () => {
    await ensureLanguage("de");
    await i18n.changeLanguage("de");
    try {
      render(<AppToaster />);
      toast.error(outcomeUnknownMessage());
      await pass(15_000);
      expect(
        screen.getByText(i18n.t("common.outcomeUnknown")),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Schließen" }),
      ).toBeInTheDocument();
    } finally {
      await i18n.changeLanguage("en");
    }
  });
});

describe("Disconnect all in Connected agents", () => {
  it("keeps the message after no answer, until the next try is answered", async () => {
    let status = 504;
    vi.stubGlobal("fetch", async (_: string, init?: RequestInit) =>
      init?.method === "POST"
        ? new Response(null, { status })
        : Response.json([]),
    );
    render(
      <>
        <ConnectedAgentsPanel />
        <AppToaster />
      </>,
    );
    const disconnect = async () => {
      fireEvent.click(screen.getByRole("button", { name: "Disconnect all" }));
      fireEvent.click(
        screen.getAllByRole("button", { name: "Disconnect all" }).at(-1)!,
      );
      await pass(1_000);
    };

    await disconnect();
    await pass(15_000);
    expect(shown()).toBe(1);

    status = 204;
    await disconnect();
    expect(shown()).toBe(0);
    expect(screen.getByRole("listitem")).toHaveAttribute(
      "data-type",
      "success",
    );
  });
});
