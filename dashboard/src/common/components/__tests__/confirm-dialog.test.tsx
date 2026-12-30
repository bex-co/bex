import { afterEach, describe, it, expect, vi } from "vitest";
import { type ComponentProps, type ReactNode, useState } from "react";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/common/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { sudoCommandMatches } from "@/common/lib/sudo-command";

// Radix keeps a closed menu or dialog while its live animation name differs
// from the open one's; jsdom runs no animation and its styles are not live.
function mockFadeOut() {
  const read = window.getComputedStyle;
  return vi
    .spyOn(window, "getComputedStyle")
    .mockImplementation((element, pseudo) =>
      Object.defineProperty(read(element, pseudo), "animationName", {
        configurable: true,
        get: () => element.getAttribute("data-state") ?? "none",
      }),
    );
}

/** Ends the fade-out of `element`, which then leaves the page. */
function endFadeOut(element: HTMLElement) {
  const event = new Event("animationend", { bubbles: true });
  fireEvent(element, Object.assign(event, { animationName: "closed" }));
  expect(element).not.toBeInTheDocument();
}

// Each behavior is asserted once, here at the primitive. The migrated call
// sites keep their own tests for their own logic; re-asserting the dialog's
// mechanics 27 times would be the coverage-gaming the board forbids.
describe("ConfirmDialog", () => {
  it("opens from its trigger and confirms (uncontrolled)", async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    render(
      <ConfirmDialog
        trigger={<button>Delete thing</button>}
        title="Delete thing?"
        description="This cannot be undone."
        confirmLabel="Delete"
        onConfirm={onConfirm}
      />,
    );

    // The dialog's contents must not exist before it is opened.
    expect(
      screen.queryByText("This cannot be undone."),
    ).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Delete thing" }));
    expect(
      await screen.findByText("This cannot be undone."),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Delete" }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it("renders open and reports dismissal (controlled)", async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    render(
      <ConfirmDialog
        open
        onOpenChange={onOpenChange}
        title="Restore?"
        description="Everything after the snapshot is lost."
        confirmLabel="Restore"
        onConfirm={vi.fn()}
      />,
    );

    expect(
      screen.getByText("Everything after the snapshot is lost."),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /cancel/i }));
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
  });

  it("keeps confirm disabled until the phrase matches exactly", async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    render(
      <ConfirmDialog
        open
        title="Delete disk?"
        description="All data is lost."
        confirmLabel="Delete"
        phrase="sudo delete disk /var/data"
        onConfirm={onConfirm}
      />,
    );

    const confirm = screen.getByRole("button", { name: "Delete" });
    expect(confirm).toBeDisabled();

    // A near-miss must not arm it — one character short of the phrase.
    await user.type(
      screen.getByLabelText(/type/i),
      "sudo delete disk /var/dat",
    );
    expect(confirm).toBeDisabled();
    expect(onConfirm).not.toHaveBeenCalled();

    await user.type(screen.getByLabelText(/type/i), "a");
    await waitFor(() => expect(confirm).toBeEnabled());
    await user.click(confirm);
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it("disables confirm while an action is in flight", () => {
    render(
      <ConfirmDialog
        open
        title="Suspend?"
        description="The service stops serving."
        confirmLabel="Suspend"
        pending
        onConfirm={vi.fn()}
      />,
    );

    expect(screen.getByRole("button", { name: "Suspend" })).toBeDisabled();
  });

  it("renders extra content between the description and the footer", () => {
    render(
      <ConfirmDialog
        open
        title="Scale down?"
        description="Instances will be removed."
        confirmLabel="Scale"
        onConfirm={vi.fn()}
      >
        <p>Currently running 3 instances.</p>
      </ConfirmDialog>,
    );

    expect(
      screen.getByText("Currently running 3 instances."),
    ).toBeInTheDocument();
  });
});

// w4/408: a controlled dialog opened from the caller's own button (no Radix
// trigger) returns focus to that button on close, instead of dropping it to
// the page top.
describe("ConfirmDialog focus return", () => {
  function Harness() {
    const [open, setOpen] = useState(false);
    return (
      <>
        <button onClick={() => setOpen(true)}>Suspend service</button>
        <ConfirmDialog
          open={open}
          onOpenChange={setOpen}
          title="Suspend service?"
          description="It stops serving."
          confirmLabel="Suspend"
          onConfirm={() => setOpen(false)}
        />
      </>
    );
  }

  it("returns focus to the opener on Escape", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    const opener = screen.getByRole("button", { name: "Suspend service" });
    opener.focus();
    await user.keyboard("{Enter}");
    expect(await screen.findByRole("alertdialog")).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(document.activeElement).toBe(opener);
  });

  it("returns focus to the opener on Cancel", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    const opener = screen.getByRole("button", { name: "Suspend service" });
    opener.focus();
    await user.keyboard("{Enter}");
    expect(await screen.findByRole("alertdialog")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /cancel/i }));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(document.activeElement).toBe(opener);
  });

  it("returns focus to the opener each time it is pressed (w3-routine/331)", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    const opener = screen.getByRole("button", { name: "Suspend service" });
    opener.focus();
    for (let time = 0; time < 2; time++) {
      await user.keyboard("{Enter}");
      expect(await screen.findByRole("alertdialog")).toBeInTheDocument();
      await user.keyboard("{Escape}");
      await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
      expect(opener).toHaveFocus();
    }
  });

  // The menu closes as its item opens the dialog, so the item is gone by then.
  it("returns focus to the menu's button when a menu item opened it", async () => {
    function MenuHarness() {
      const [open, setOpen] = useState(false);
      return (
        <>
          <DropdownMenu>
            <DropdownMenuTrigger>Actions</DropdownMenuTrigger>
            <DropdownMenuContent>
              <DropdownMenuItem onSelect={() => setOpen(true)}>
                Suspend
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
          <ConfirmDialog
            open={open}
            onOpenChange={setOpen}
            title="Suspend service?"
            description="It stops serving."
            confirmLabel="Suspend"
            onConfirm={() => setOpen(false)}
          />
        </>
      );
    }
    const user = userEvent.setup();
    render(<MenuHarness />);
    const button = screen.getByRole("button", { name: "Actions" });
    await user.click(button);
    await user.click(await screen.findByRole("menuitem", { name: "Suspend" }));
    expect(await screen.findByRole("alertdialog")).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(button).toHaveFocus();
  });
});

// w6/523: `{deleting ? <ConfirmDialog open … /> : null}` is never on the page
// while closed, so nothing in it can have seen its opener.
describe("ConfirmDialog mounted already open", () => {
  function Deleting() {
    const [deleting, setDeleting] = useState(false);
    const [deleted, setDeleted] = useState(false);
    return (
      <>
        <button>Earlier</button>
        {deleted ? null : (
          <>
            <button onClick={() => setDeleting(true)}>Delete stream</button>
            <DropdownMenu>
              <DropdownMenuTrigger>Actions</DropdownMenuTrigger>
              <DropdownMenuContent>
                <DropdownMenuItem onSelect={() => setDeleting(true)}>
                  Delete stream
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </>
        )}
        {deleting ? (
          <ConfirmDialog
            open
            onOpenChange={setDeleting}
            title="Delete stream?"
            description="It stops sending."
            confirmLabel="Delete"
            onConfirm={() => setDeleted(true)}
          />
        ) : null}
      </>
    );
  }

  const openers = {
    button: async () => {
      const opener = screen.getByRole("button", { name: "Delete stream" });
      opener.focus();
      await userEvent.keyboard("{Enter}");
      return opener;
    },
    "menu item": async () => {
      const opener = screen.getByRole("button", { name: "Actions" });
      opener.focus();
      await userEvent.keyboard("{Enter}");
      expect(screen.getByRole("menuitem")).toHaveFocus();
      await userEvent.keyboard("{Enter}");
      return opener;
    },
  };

  it.each([
    ["button", "Escape"],
    ["button", "Cancel"],
    ["menu item", "Escape"],
    ["menu item", "Cancel"],
  ] as const)(
    "opened by a %s, returns focus there on %s",
    async (from, close) => {
      render(<Deleting />);
      const opener = await openers[from]();
      const cancel = screen.getByRole("button", { name: "Cancel" });
      expect(cancel).toHaveFocus();
      if (close === "Escape") await userEvent.keyboard("{Escape}");
      else await userEvent.click(cancel);
      expect(screen.queryByRole("alertdialog")).toBeNull();
      await waitFor(() => expect(opener).toHaveFocus());
    },
  );

  it("leaves the focus alone once its opener is deleted", async () => {
    render(<Deleting />);
    screen.getByRole("button", { name: "Earlier" }).focus();
    await openers.button();
    await userEvent.click(screen.getByRole("button", { name: "Delete" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    // Radix hands the focus back a task after the dialog is gone.
    await new Promise((resolve) => setTimeout(resolve));
    expect(document.body).toHaveFocus();
  });

  it("opened inside another dialog, returns focus to its button there", async () => {
    function Outer() {
      const [open, setOpen] = useState(false);
      return (
        <>
          <button onClick={() => setOpen(true)}>Streams</button>
          <Dialog open={open} onOpenChange={setOpen}>
            <DialogContent>
              <DialogTitle>Streams</DialogTitle>
              <DialogDescription>Yours</DialogDescription>
              <Deleting />
            </DialogContent>
          </Dialog>
        </>
      );
    }
    render(<Outer />);
    const page = screen.getByRole("button", { name: "Streams" });
    page.focus();
    await userEvent.keyboard("{Enter}");
    const inner = await openers.button();
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(inner).toHaveFocus());
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(page).toHaveFocus());
  });
});

// Render's phrase field has the focus when its dialog opens (w6/492), and its
// dialog is a form, so Enter there runs the command once it matches (w6/471).
// What must hold is that Enter never confirms anything the button would not.
describe("ConfirmDialog phrase field", () => {
  const PHRASE = "sudo delete disk";
  const onConfirm = vi.fn();
  afterEach(() => onConfirm.mockReset());

  type DialogProps = Partial<ComponentProps<typeof ConfirmDialog>>;

  function OwnField(props: DialogProps) {
    return (
      <ConfirmDialog
        open
        title="Delete disk?"
        description="All data is lost."
        confirmLabel="Delete"
        phrase={PHRASE}
        onConfirm={onConfirm}
        {...props}
      />
    );
  }

  function CallersField(props: DialogProps) {
    const [typed, setTyped] = useState("");
    return (
      <OwnField
        {...props}
        phrase={undefined}
        confirmDisabled={!sudoCommandMatches(typed, PHRASE)}
      >
        <SudoCommandField
          id="sudo"
          promptKey="services.deleteConfirmPrompt"
          phrase={PHRASE}
          value={typed}
          onValueChange={setTyped}
        />
      </OwnField>
    );
  }

  describe.each([
    ["the dialog's own field", OwnField],
    ["a SudoCommandField in its children", CallersField],
  ])("%s", (_, Dialog) => {
    const openers: Record<
      string,
      (setOpen: (open: true) => void) => ReactNode
    > = {
      "the caller's button": (setOpen) => (
        <button onClick={() => setOpen(true)}>Delete disk</button>
      ),
      // Its menu is still closing, and still traps focus, as the dialog opens.
      "a menu item": (setOpen) => (
        <DropdownMenu>
          <DropdownMenuTrigger>Actions</DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuItem onSelect={() => setOpen(true)}>
              Delete disk
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      ),
    };
    function Opened({ by }: { by: string }) {
      const [open, setOpen] = useState(false);
      return (
        <>
          {openers[by](setOpen)}
          <Dialog open={open} onOpenChange={setOpen} />
        </>
      );
    }

    it.each(Object.keys(openers))(
      "takes the typing at once when %s opens the dialog",
      async (by) => {
        const user = userEvent.setup();
        render(<Opened by={by} />);
        await user.tab();
        await user.keyboard("{Enter}");
        if (by === "a menu item") await user.keyboard("{Enter}");

        const field = await screen.findByRole("textbox");
        await waitFor(() => expect(screen.queryByRole("menu")).toBeNull());
        expect(field).toHaveFocus();
        // On Cancel, this Enter would have closed the dialog.
        await user.keyboard("{Enter}");
        expect(field).toBeInTheDocument();
        expect(onConfirm).not.toHaveBeenCalled();

        await user.keyboard(`${PHRASE}{Enter}`);
        expect(onConfirm).toHaveBeenCalledTimes(1);
      },
    );

    it("takes the typing at once when the dialog's own trigger opens it", async () => {
      const user = userEvent.setup();
      render(
        <Dialog open={undefined} trigger={<button>Delete disk</button>} />,
      );
      await user.click(screen.getByRole("button", { name: "Delete disk" }));
      expect(screen.getByRole("textbox")).toHaveFocus();
    });

    it("keeps a phone's keyboard from starting the command with a capital", () => {
      render(<Dialog />);
      expect(screen.getByRole("textbox")).toHaveAttribute(
        "autocapitalize",
        "none",
      );
    });

    it("does nothing before the phrase matches, then confirms once", async () => {
      const user = userEvent.setup();
      render(<Dialog closeOnConfirm={false} />);
      const field = screen.getByRole("textbox");

      await user.type(field, "{Enter}sudo delete dis{Enter}");
      expect(onConfirm).not.toHaveBeenCalled();

      await user.type(field, "k{Enter}");
      expect(onConfirm).toHaveBeenCalledTimes(1);
    });

    it("does nothing while an action is in flight", async () => {
      const user = userEvent.setup();
      const { rerender } = render(<Dialog closeOnConfirm={false} />);
      await user.type(screen.getByRole("textbox"), PHRASE);
      rerender(<Dialog closeOnConfirm={false} pending />);

      await user.keyboard("{Enter}");
      expect(onConfirm).not.toHaveBeenCalled();
    });

    it.each([
      ["an input method is composing", { isComposing: true }],
      ["Safari ends a composition", { keyCode: 229 }],
      ["the key is held", { repeat: true }],
    ])("does nothing when %s", async (_when, init) => {
      const user = userEvent.setup();
      render(<Dialog closeOnConfirm={false} />);
      const field = screen.getByRole("textbox");
      await user.type(field, PHRASE);

      fireEvent.keyDown(field, { key: "Enter", ...init });
      expect(onConfirm).not.toHaveBeenCalled();

      fireEvent.keyDown(field, { key: "Enter", keyCode: 13 });
      expect(onConfirm).toHaveBeenCalledTimes(1);
    });
  });

  it("does nothing while the caller's own condition holds confirm", async () => {
    const user = userEvent.setup();
    render(<OwnField confirmDisabled />);
    await user.type(screen.getByRole("textbox"), `${PHRASE}{Enter}`);
    expect(onConfirm).not.toHaveBeenCalled();
  });

  it("closes the dialog and hands focus back to its opener", async () => {
    function Harness() {
      const [open, setOpen] = useState(false);
      return (
        <>
          <button onClick={() => setOpen(true)}>Delete disk</button>
          <OwnField open={open} onOpenChange={setOpen} />
        </>
      );
    }
    const user = userEvent.setup();
    render(<Harness />);
    const opener = screen.getByRole("button", { name: "Delete disk" });
    await user.click(opener);
    await user.type(screen.getByRole("textbox"), `${PHRASE}{Enter}`);

    await waitFor(() => expect(opener).toHaveFocus());
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  // The closed dialog stays on screen until its fade-out ends, still focused.
  it("confirms once when pressed again while the dialog fades out", async () => {
    const styles = mockFadeOut();
    try {
      const user = userEvent.setup();
      const { rerender } = render(<CallersField closeOnConfirm={false} />);
      const field = screen.getByRole("textbox");
      await user.type(field, `${PHRASE}{Enter}`);
      rerender(<CallersField closeOnConfirm={false} open={false} />);
      expect(field).toBeInTheDocument();
      expect(screen.getByText("Delete")).toBeEnabled();

      fireEvent.keyDown(field, { key: "Enter", keyCode: 13 });
      fireEvent.click(screen.getByText("Delete"));
      expect(onConfirm).toHaveBeenCalledTimes(1);
    } finally {
      styles.mockRestore();
    }
  });

  it("asks for the phrase again after its caller closes it", async () => {
    const user = userEvent.setup();
    const { rerender } = render(<OwnField closeOnConfirm={false} />);
    await user.type(screen.getByRole("textbox"), PHRASE);
    rerender(<OwnField closeOnConfirm={false} open={false} />);
    rerender(<OwnField closeOnConfirm={false} />);

    expect(screen.getByRole("textbox")).toHaveValue("");
    await user.type(screen.getByRole("textbox"), "{Enter}");
    expect(onConfirm).not.toHaveBeenCalled();
  });

  // A row's menu replaces its Suspend item as it closes, once it stops asking
  // whether the action is allowed.
  it("keeps what is typed while the menu that opened it fades out, and returns to its button", async () => {
    function FadingMenu() {
      const [menuOpen, setMenuOpen] = useState(false);
      const [open, setOpen] = useState(false);
      return (
        <>
          <DropdownMenu open={menuOpen} onOpenChange={setMenuOpen}>
            <DropdownMenuTrigger>Actions</DropdownMenuTrigger>
            <DropdownMenuContent>
              <DropdownMenuItem
                key={menuOpen ? "ready" : "checking"}
                onSelect={() => setOpen(true)}
              >
                Delete disk
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
          <OwnField open={open} onOpenChange={setOpen} />
        </>
      );
    }
    const styles = mockFadeOut();
    const user = userEvent.setup();
    try {
      render(<FadingMenu />);
      await user.click(screen.getByRole("button", { name: "Actions" }));
      const menu = screen.getByRole("menu");
      await user.click(screen.getByRole("menuitem"));
      await user.keyboard("sudo delete");
      expect(menu).toBeInTheDocument();

      endFadeOut(menu);
      // Radix hands the focus back a task after the menu is gone.
      await new Promise((resolve) => setTimeout(resolve));
      await user.keyboard(" disk");
      expect(screen.getByRole("textbox")).toHaveValue(PHRASE);

      const dialog = screen.getByRole("alertdialog");
      await user.keyboard("{Escape}");
      endFadeOut(dialog);
      await waitFor(() =>
        expect(screen.getByRole("button", { name: "Actions" })).toHaveFocus(),
      );
    } finally {
      styles.mockRestore();
    }
  });

  it("leaves the focus on Cancel when there is no phrase to type", () => {
    render(
      <OwnField phrase={undefined}>
        <input aria-label="Name" />
      </OwnField>,
    );
    expect(screen.getByRole("button", { name: "Cancel" })).toHaveFocus();
  });

  it("leaves a SudoCommandField outside a dialog to its owner: its focus, its Enter", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(
      <form onSubmit={onSubmit}>
        <SudoCommandField
          id="sudo"
          promptKey="services.deleteConfirmPrompt"
          phrase={PHRASE}
          value={PHRASE}
          onValueChange={vi.fn()}
          onEnter={onConfirm}
        />
      </form>,
    );
    // A card on a page, as the workspace and account deletes are.
    expect(document.body).toHaveFocus();
    await user.type(screen.getByRole("textbox"), "{Enter}");
    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("still cancels from Cancel, with the phrase typed", async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    render(<OwnField onOpenChange={onOpenChange} />);
    await user.type(screen.getByRole("textbox"), PHRASE);
    await user.tab();
    expect(screen.getByRole("button", { name: "Cancel" })).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(onConfirm).not.toHaveBeenCalled();
  });

  it("confirms from no other field or button of the dialog", async () => {
    const user = userEvent.setup();
    const onRetry = vi.fn();
    render(
      <OwnField phrase={undefined}>
        <input aria-label="Name" />
        <Button onClick={onRetry}>Retry</Button>
      </OwnField>,
    );
    await user.type(screen.getByLabelText("Name"), "api{Enter}");
    screen.getByRole("button", { name: "Retry" }).focus();
    await user.keyboard("{Enter}");

    expect(onRetry).toHaveBeenCalledTimes(1);
    expect(onConfirm).not.toHaveBeenCalled();
  });
});
