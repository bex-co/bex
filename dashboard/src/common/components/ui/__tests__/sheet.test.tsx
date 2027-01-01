import { useState } from "react";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { FocusKeeper } from "@/common/components/focus-keeper";
import i18n from "@/i18n/init";
import { clickInSafari, press } from "@/test/press";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../dropdown-menu";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
  SheetTrigger,
} from "../sheet";

const button = (name: string) => screen.getByRole("button", { name });
const closed = () =>
  waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());

/** FocusKeeper waits a moment before it moves the focus. */
const settle = () =>
  act(() => new Promise((resolve) => setTimeout(resolve, 200)));

const content = (
  <SheetContent>
    <SheetTitle>Version history</SheetTitle>
    <SheetDescription>Every version of the rule.</SheetDescription>
  </SheetContent>
);

/** A sheet that a menu item opens by state, as a rule's Version history. */
function FromMenu() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <FocusKeeper />
      <DropdownMenu>
        <DropdownMenuTrigger>Actions</DropdownMenuTrigger>
        <DropdownMenuContent>
          <DropdownMenuItem onSelect={() => setOpen(true)}>
            Version history
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <button>After</button>
      <Sheet open={open} onOpenChange={setOpen}>
        {content}
      </Sheet>
    </>
  );
}

// w3-routine/373
describe("Sheet focus return", () => {
  it.each(["Escape", "the close button"])(
    "gives the focus back to the menu's button on %s",
    async (way) => {
      const user = userEvent.setup();
      render(<FromMenu />);
      await press(user, button("Actions"));
      await user.keyboard("{Enter}");
      expect(screen.getByRole("dialog")).toBeInTheDocument();

      if (way === "Escape") await user.keyboard("{Escape}");
      else await press(user, button("Close"));
      await closed();
      await waitFor(() => expect(button("Actions")).toHaveFocus());
      await settle();
      expect(button("Actions")).toHaveFocus();
    },
  );

  it("gives the focus back to its own trigger after a click in Safari", async () => {
    const user = userEvent.setup();
    render(
      <main tabIndex={-1}>
        <Sheet>
          <SheetTrigger>Filters</SheetTrigger>
          {content}
        </Sheet>
      </main>,
    );
    clickInSafari(button("Filters"));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await closed();
    await waitFor(() => expect(button("Filters")).toHaveFocus());
  });
});

describe("Sheet close button", () => {
  afterEach(async () => {
    await i18n.changeLanguage("en");
  });

  it("is named in the selected language and follows a switch", async () => {
    render(<Sheet open>{content}</Sheet>);
    expect(button("Close")).toBeInTheDocument();
    await act(() => i18n.changeLanguage("zh"));
    expect(button("关闭")).toBeInTheDocument();
  });
});
