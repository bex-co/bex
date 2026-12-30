import { afterEach, describe, it, expect, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import i18n from "@/i18n/init";
import { press } from "@/test/press";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogForm,
  DialogHeader,
  DialogTitle,
} from "../dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../dropdown-menu";

describe("Dialog", () => {
  it("should render dialog content with scrollable overflow", () => {
    render(
      <Dialog open>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Test Dialog</DialogTitle>
            <DialogDescription>Test Description</DialogDescription>
          </DialogHeader>
        </DialogContent>
      </Dialog>,
    );

    const dialogContent = document.querySelector(
      '[data-slot="dialog-content"]',
    );
    expect(dialogContent).toBeInTheDocument();
    expect(dialogContent).toHaveClass("overflow-y-auto");
  });

  it("should render dialog content with max height constraint", () => {
    render(
      <Dialog open>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Test Dialog</DialogTitle>
            <DialogDescription>Test Description</DialogDescription>
          </DialogHeader>
        </DialogContent>
      </Dialog>,
    );

    const dialogContent = document.querySelector(
      '[data-slot="dialog-content"]',
    );
    expect(dialogContent).toBeInTheDocument();
    expect(dialogContent).toHaveClass("max-h-[90vh]");
  });

  it("should render dialog with title and description", () => {
    render(
      <Dialog open>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Test Title</DialogTitle>
            <DialogDescription>Test Description</DialogDescription>
          </DialogHeader>
        </DialogContent>
      </Dialog>,
    );

    expect(screen.getByText("Test Title")).toBeInTheDocument();
    expect(screen.getByText("Test Description")).toBeInTheDocument();
  });

  it("should render close button by default", () => {
    render(
      <Dialog open>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Test Dialog</DialogTitle>
            <DialogDescription>Test Description</DialogDescription>
          </DialogHeader>
        </DialogContent>
      </Dialog>,
    );

    const closeButton = document.querySelector('[data-slot="dialog-close"]');
    expect(closeButton).toBeInTheDocument();
    expect(screen.getByText("Close")).toBeInTheDocument();
  });

  it("should hide close button when showCloseButton is false", () => {
    render(
      <Dialog open>
        <DialogContent showCloseButton={false}>
          <DialogHeader>
            <DialogTitle>Test Dialog</DialogTitle>
            <DialogDescription>Test Description</DialogDescription>
          </DialogHeader>
        </DialogContent>
      </Dialog>,
    );

    const closeButton = document.querySelector('[data-slot="dialog-close"]');
    expect(closeButton).not.toBeInTheDocument();
  });

  it("should allow custom className on dialog content", () => {
    render(
      <Dialog open>
        <DialogContent className="custom-class">
          <DialogHeader>
            <DialogTitle>Test Dialog</DialogTitle>
            <DialogDescription>Test Description</DialogDescription>
          </DialogHeader>
        </DialogContent>
      </Dialog>,
    );

    const dialogContent = document.querySelector(
      '[data-slot="dialog-content"]',
    );
    expect(dialogContent).toHaveClass("custom-class");
  });

  describe("built-in close button (w4/310)", () => {
    afterEach(async () => {
      await i18n.changeLanguage("en");
    });

    function Controlled({ showCloseButton }: { showCloseButton?: boolean }) {
      const [open, setOpen] = useState(true);
      return (
        <Dialog open={open} onOpenChange={setOpen}>
          <DialogContent showCloseButton={showCloseButton}>
            <DialogTitle>Title</DialogTitle>
            <DialogDescription>Body</DialogDescription>
          </DialogContent>
        </Dialog>
      );
    }

    it("names the close button in the selected language and follows a switch", async () => {
      render(<Controlled />);
      expect(screen.getByRole("button", { name: "Close" })).toBeInTheDocument();
      await act(() => i18n.changeLanguage("zh"));
      expect(screen.getByRole("button", { name: "关闭" })).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "Close" })).toBeNull();
      await act(() => i18n.changeLanguage("en"));
      expect(screen.getByRole("button", { name: "Close" })).toBeInTheDocument();
    });

    it("still dismisses by click and by Escape in Chinese", async () => {
      await i18n.changeLanguage("zh");
      const user = userEvent.setup();
      const { unmount } = render(<Controlled />);
      await user.click(screen.getByRole("button", { name: "关闭" }));
      expect(screen.queryByRole("dialog")).toBeNull();
      unmount();
      render(<Controlled />);
      await user.keyboard("{Escape}");
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    it("omits the built-in button when the caller suppresses it", async () => {
      await i18n.changeLanguage("zh");
      render(<Controlled showCloseButton={false} />);
      expect(screen.getByRole("dialog")).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "关闭" })).toBeNull();
    });
  });
});

function renderTitle({
  className,
  showCloseButton,
}: {
  className?: string;
  showCloseButton?: boolean;
} = {}) {
  render(
    <Dialog open>
      <DialogContent showCloseButton={showCloseButton}>
        <DialogHeader>
          <DialogTitle className={className}>Title</DialogTitle>
          <DialogDescription>Body</DialogDescription>
        </DialogHeader>
      </DialogContent>
    </Dialog>,
  );
  return screen.getByRole("heading", { name: "Title" });
}

// w28-routine/006: a title that fills its line stops short of the ✕.
describe("Dialog title beside the close button", () => {
  it("keeps the same space on both sides while centered, then on the right alone", () => {
    expect(renderTitle()).toHaveClass("px-6", "sm:pl-0");
  });

  it("keeps no space in a dialog without the button", () => {
    const title = renderTitle({ showCloseButton: false });
    expect(title).not.toHaveClass("px-6");
    expect(title).not.toHaveClass("sm:pl-0");
  });

  it("lets a title that sits below the button take the whole line", () => {
    const title = renderTitle({ className: "px-0" });
    expect(title).toHaveClass("px-0");
    expect(title).not.toHaveClass("px-6");
  });
});

// w28-routine/009: on a phone a title often takes two lines, which touch at
// `leading-none`.
describe("Dialog title that takes two lines", () => {
  it("has space between its lines", () => {
    expect(renderTitle()).toHaveClass("text-lg", "leading-snug");
  });

  it("takes the line height of a caller's own text size", () => {
    const title = renderTitle({ className: "text-sm" });
    expect(title).toHaveClass("text-sm");
    expect(title).not.toHaveClass("leading-snug");
  });
});

// w4/459: a controlled Dialog with no Trigger returns focus to its opener.
describe("Dialog focus return", () => {
  function Harness({ withTrigger = false }: { withTrigger?: boolean }) {
    const [open, setOpen] = useState(false);
    const [mounted, setMounted] = useState(true);
    return (
      <>
        {mounted && <button onClick={() => setOpen(true)}>opener</button>}
        <button onClick={() => setMounted(false)}>remove opener</button>
        <Dialog open={open} onOpenChange={setOpen}>
          {withTrigger && <span />}
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Title</DialogTitle>
              <DialogDescription>Body</DialogDescription>
            </DialogHeader>
          </DialogContent>
        </Dialog>
      </>
    );
  }

  it("returns focus to the opener on Escape and on the close button", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    const opener = screen.getByRole("button", { name: "opener" });
    for (const close of ["escape", "button"]) {
      opener.focus();
      await user.keyboard("{Enter}");
      expect(screen.getByRole("dialog")).toBeInTheDocument();
      if (close === "escape") await user.keyboard("{Escape}");
      else await user.click(screen.getByRole("button", { name: /close/i }));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      await waitFor(() => expect(opener, close).toHaveFocus());
    }
  });

  it("does not force focus onto an opener that was removed", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    screen.getByRole("button", { name: "opener" }).focus();
    await user.keyboard("{Enter}");
    // Remove the opener while the dialog is open (programmatic, like a
    // create that navigates away), then close.
    fireEvent.click(screen.getByText("remove opener"));
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(document.body).toHaveFocus();
  });
});

// w4/463: Radix skips its open-autofocus event when a child with `autoFocus`
// already holds focus, which used to leave the opener unrecorded.
describe("Dialog focus return with an autofocused field", () => {
  it("returns focus to the opener when the first field autofocuses", async () => {
    const user = userEvent.setup();
    function Harness() {
      const [open, setOpen] = useState(false);
      return (
        <>
          <button onClick={() => setOpen(true)}>opener</button>
          <Dialog open={open} onOpenChange={setOpen}>
            <DialogContent>
              <DialogHeader>
                <DialogTitle>Title</DialogTitle>
                <DialogDescription>Body</DialogDescription>
              </DialogHeader>
              <input aria-label="field" autoFocus />
            </DialogContent>
          </Dialog>
        </>
      );
    }
    render(<Harness />);
    const opener = screen.getByRole("button", { name: "opener" });
    opener.focus();
    await user.keyboard("{Enter}");
    expect(screen.getByLabelText("field")).toHaveFocus();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(opener).toHaveFocus());
  });

  it("returns to the menu's trigger when the opening menu item unmounts", async () => {
    const user = userEvent.setup();
    function Harness() {
      const [open, setOpen] = useState(false);
      return (
        <>
          <DropdownMenu>
            <DropdownMenuTrigger>menu trigger</DropdownMenuTrigger>
            <DropdownMenuContent>
              <DropdownMenuItem onSelect={() => setOpen(true)}>
                menu item
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
          <Dialog open={open} onOpenChange={setOpen}>
            <DialogContent>
              <DialogHeader>
                <DialogTitle>Title</DialogTitle>
                <DialogDescription>Body</DialogDescription>
              </DialogHeader>
              <input aria-label="field" autoFocus />
            </DialogContent>
          </Dialog>
        </>
      );
    }
    render(<Harness />);
    const trigger = screen.getByRole("button", { name: "menu trigger" });
    trigger.focus();
    await user.keyboard("{Enter}");
    expect(screen.getByRole("menuitem", { name: "menu item" })).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(screen.getByLabelText("field")).toHaveFocus();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(trigger).toHaveFocus());
  });
});

// w3-routine/344: Enter in a field is a press of the submit button.
describe("DialogForm", () => {
  const save = vi.fn();
  const saveAround = vi.fn();
  const close = vi.fn();
  afterEach(() => vi.clearAllMocks());

  /** A dialog of two fields, opened from inside a form of the page. */
  function open(off = false) {
    render(
      <form onSubmit={saveAround}>
        <Dialog open>
          <DialogContent aria-describedby={undefined}>
            <DialogTitle>Add</DialogTitle>
            <DialogForm onSubmit={save}>
              <input aria-label="First" />
              <input aria-label="Last" type="password" />
              <button type="button" onClick={close}>
                Cancel
              </button>
              <button type="submit" disabled={off}>
                Add
              </button>
            </DialogForm>
          </DialogContent>
        </Dialog>
      </form>,
    );
    return userEvent.setup();
  }

  it.each(["First", "Last"])(
    "submits once from %s, and not the form around the dialog",
    async (field) => {
      const user = open();
      const submitted = vi.fn((event: Event) => event.defaultPrevented);
      window.addEventListener("submit", submitted);
      await user.type(screen.getByLabelText(field), "{Enter}");
      window.removeEventListener("submit", submitted);
      expect(save).toHaveBeenCalledOnce();
      expect(saveAround).not.toHaveBeenCalled();
      // Its own submit is prevented, so the page does not load again.
      expect(submitted).not.toHaveReturnedWith(false);
    },
  );

  it("submits nothing while the button is off", async () => {
    const user = open(true);
    await user.type(screen.getByLabelText("First"), "{Enter}");
    await user.type(screen.getByLabelText("Last"), "{Enter}");
    expect(save).not.toHaveBeenCalled();
  });

  it("submits nothing from Cancel", async () => {
    const user = open();
    await press(user, screen.getByRole("button", { name: "Cancel" }));
    expect(close).toHaveBeenCalledOnce();
    expect(save).not.toHaveBeenCalled();
  });
});
