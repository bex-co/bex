import { afterEach, describe, expect, it } from "vitest";
import { act, render, screen } from "@testing-library/react";
import { useEffect } from "react";
import { toast } from "sonner";
import { AppToaster } from "@/common/providers/app-toaster";
import i18n from "@/i18n/init";

afterEach(async () => {
  act(() => {
    toast.dismiss();
  });
  await act(async () => {
    await i18n.changeLanguage("en");
  });
});

/** Lets sonner's deferred delivery run. */
const settle = () =>
  act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 20));
  });

// w4/158: an effect of the page can raise a toast before the Toaster has mounted.
// sonner shows it once it has, since 2.0.8; these pin that it still does.
describe("AppToaster", () => {
  it("names its landmark in the selected language (w21/017)", async () => {
    const { container, unmount } = render(<AppToaster />);
    expect(
      container.ownerDocument.querySelector(
        'section[aria-label^="Notifications"]',
      ),
    ).not.toBeNull();
    unmount();
    await act(async () => {
      await i18n.changeLanguage("zh");
    });
    render(<AppToaster />);
    expect(
      document.querySelector('section[aria-label^="通知"]'),
    ).not.toBeNull();
    expect(
      document.querySelector('section[aria-label^="Notifications"]'),
    ).toBeNull();
  });

  it.each(["error", "success", "warning", "info"] as const)(
    "shows an early %s toast once, with its icon",
    async (type) => {
      function RaiseOnMount() {
        useEffect(() => {
          toast[type]("Raised on mount");
        }, []);
        return null;
      }
      toast[type]("Raised before mount");

      render(
        <>
          <RaiseOnMount />
          <AppToaster />
        </>,
      );
      await screen.findByText("Raised before mount");
      await settle();

      for (const words of ["Raised before mount", "Raised on mount"]) {
        const shown = screen.getByText(words).closest("li");
        expect(shown).toHaveAttribute("data-type", type);
        expect(shown?.querySelector("[data-icon] svg")).not.toBeNull();
      }
    },
  );

  it("shows an early toast once, even if it is raised again after mount", async () => {
    toast.error("Early and repeated", { id: "repeat" });
    function RaiseAgain() {
      useEffect(() => {
        toast.error("Early and repeated", { id: "repeat" });
      }, []);
      return null;
    }

    render(
      <>
        <AppToaster />
        <RaiseAgain />
      </>,
    );

    expect(await screen.findAllByText("Early and repeated")).toHaveLength(1);
  });

  it("does not resurrect a toast dismissed before the Toaster mounted", async () => {
    toast.error("Dismissed early", { id: "gone" });
    toast.dismiss("gone");

    render(<AppToaster />);
    await settle();
    expect(screen.queryByText("Dismissed early")).not.toBeInTheDocument();
  });
});
