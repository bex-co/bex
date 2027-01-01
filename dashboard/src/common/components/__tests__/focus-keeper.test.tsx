import { useEffect, useRef, useState, type ReactNode } from "react";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  ConfirmDialog,
  type ConfirmDialogProps,
} from "@/common/components/confirm-dialog";
import { FocusKeeper } from "@/common/components/focus-keeper";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import {
  focusAfterPress,
  useFocusNext,
  type FindControl,
} from "@/common/hooks/use-focus-next";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { leaveDisabled, press } from "@/test/press";

const button = (name: string) => screen.getByRole("button", { name });

/** The mutations reach the observer in a microtask; it then waits a moment. */
const settle = () =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(200);
  });

const user = () => userEvent.setup({ advanceTimers: vi.advanceTimersByTime });

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  window.history.replaceState(null, "", "/page");
});
afterEach(() => vi.useRealTimers());

function Page({ children }: { children: ReactNode }) {
  return (
    <>
      <FocusKeeper />
      <button>Before</button>
      {children}
      <button>After</button>
    </>
  );
}

/** Shows its children until its button is pressed. */
function Card({
  onDismiss,
  instead,
}: {
  onDismiss?: () => void;
  instead?: ReactNode;
}) {
  const [shown, setShown] = useState(true);
  if (!shown) return instead ?? null;
  return (
    <button
      onClick={() => {
        setShown(false);
        onDismiss?.();
      }}
    >
      Dismiss
    </button>
  );
}

describe("FocusKeeper", () => {
  it("hands the keyboard of a button that went to the control after it", async () => {
    render(<Page children={<Card />} />);
    await press(user(), button("Dismiss"));
    expect(document.body).toHaveFocus();
    await settle();
    expect(button("After")).toHaveFocus();
  });

  it("prefers what came in its place", async () => {
    render(<Page children={<Card instead={<a href="/x">Undo</a>} />} />);
    await press(user(), button("Dismiss"));
    await settle();
    expect(screen.getByRole("link", { name: "Undo" })).toHaveFocus();
  });

  it("goes back to the control before when nothing follows", async () => {
    render(
      <>
        <FocusKeeper />
        <button>Before</button>
        <Card />
      </>,
    );
    await press(user(), button("Dismiss"));
    await settle();
    expect(button("Before")).toHaveFocus();
  });

  it("gives a button that was off while it saved its focus back", async () => {
    function Toggle() {
      const [saving, setSaving] = useState(false);
      return (
        <button
          disabled={saving}
          onClick={() => {
            setSaving(true);
            window.setTimeout(() => setSaving(false), 3000);
          }}
        >
          Pause
        </button>
      );
    }
    render(<Page children={<Toggle />} />);
    await press(user(), button("Pause"));
    await settle();
    // Not to its neighbour meanwhile.
    expect(document.body).toHaveFocus();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(3000);
    });
    await settle();
    expect(button("Pause")).toHaveFocus();
  });

  it("stays out of a press by pointer", async () => {
    render(<Page children={<Card />} />);
    await user().click(button("Dismiss"));
    await settle();
    expect(document.body).toHaveFocus();
  });

  it("leaves the focus where the person or the press's own code put it", async () => {
    render(
      <Page children={<Card onDismiss={() => button("Before").focus()} />} />,
    );
    await press(user(), button("Dismiss"));
    await settle();
    expect(button("Before")).toHaveFocus();
    // Nor does it wait for them to leave.
    act(() => button("Before").blur());
    await settle();
    expect(document.body).toHaveFocus();
  });

  it("leaves a press that useFocusNext waits on to it", async () => {
    function Section() {
      const [state, setState] = useState<"off" | "saving" | "on">("off");
      const edit = useRef<HTMLButtonElement>(null);
      const focusNext = useFocusNext();
      if (state === "on") return <button ref={edit}>Edit</button>;
      return state === "saving" ? null : (
        <button
          onClick={() => {
            setState("saving");
            window.setTimeout(() => setState("on"), 1000);
            focusNext(() => edit.current);
          }}
        >
          Enable
        </button>
      );
    }
    render(<Page children={<Section />} />);
    await press(user(), button("Enable"));
    await settle();
    expect(document.body).toHaveFocus();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(button("Edit")).toHaveFocus();
  });

  it("waits for the first control of a form the press opened", async () => {
    function Form() {
      const [loaded, setLoaded] = useState(false);
      const plan = useRef<HTMLButtonElement>(null);
      useFocusNext(() => plan.current);
      useEffect(() => {
        const answer = window.setTimeout(() => setLoaded(true), 1000);
        return () => window.clearTimeout(answer);
      }, []);
      return loaded ? <button ref={plan}>Starter</button> : null;
    }
    render(<Page children={<Card instead={<Form />} />} />);
    await press(user(), button("Dismiss"));
    await settle();
    expect(document.body).toHaveFocus();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(button("Starter")).toHaveFocus();
  });

  it("drops what an earlier press waits for", async () => {
    let answer: () => void = () => undefined;
    function Rows() {
      const [loaded, setLoaded] = useState(false);
      const row = useRef<HTMLButtonElement>(null);
      const focusNext = useFocusNext();
      answer = () => setLoaded(true);
      return (
        <>
          <button onClick={() => focusNext(() => row.current)}>More</button>
          {loaded ? <button ref={row}>Row</button> : null}
        </>
      );
    }
    render(
      <Page>
        <Card />
        <Rows />
      </Page>,
    );
    const person = user();
    await press(person, button("More"));
    await press(person, button("Dismiss"));
    act(() => answer());
    await settle();
    expect(button("More")).toHaveFocus();
  });

  it("keeps what an option chosen by mouse waits for, through the click that ends the press", async () => {
    // A Select as it is in a browser: it chooses as the mouse button comes up,
    // and its closed list fades out. In jsdom a list goes at once.
    function RoleSelect() {
      const [state, setState] = useState<"open" | "saving" | "saved">("open");
      const role = useRef<HTMLButtonElement>(null);
      const focusNext = useFocusNext();
      const choose = () => {
        setState("saving");
        window.setTimeout(() => setState("saved"), 1000);
        focusNext(() => role.current);
      };
      return (
        <>
          <button ref={role} disabled={state === "saving"}>
            Role
          </button>
          {state === "saved" ? null : (
            <ul
              role="listbox"
              data-state={state === "open" ? "open" : "closed"}
            >
              <li role="option" aria-selected={false} onPointerUp={choose}>
                Viewer
              </li>
            </ul>
          )}
        </>
      );
    }
    render(<Page children={<RoleSelect />} />);
    await user().click(screen.getByRole("option"));
    await settle();
    expect(document.body).toHaveFocus();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(button("Role")).toHaveFocus();
  });

  it("starts nowhere on a page the press opened", async () => {
    render(
      <Page
        children={
          <Card onDismiss={() => window.history.pushState(null, "", "/next")} />
        }
      />,
    );
    await press(user(), button("Dismiss"));
    await settle();
    expect(document.body).toHaveFocus();
  });

  it("stays in the dialog of the button, and leaves a closed one alone", async () => {
    function Dialog({ children }: { children: ReactNode }) {
      const [open, setOpen] = useState(true);
      return open ? (
        <div role="dialog" tabIndex={-1} aria-label="Edit">
          {children}
          <button onClick={() => setOpen(false)}>Close</button>
        </div>
      ) : null;
    }
    render(
      <Page
        children={
          <Dialog>
            <Card onDismiss={() => screen.getByRole("dialog").focus()} />
          </Dialog>
        }
      />,
    );
    // Radix takes the focus on the dialog itself when a control in it goes.
    await press(user(), button("Dismiss"));
    await settle();
    expect(button("Close")).toHaveFocus();

    await press(user(), button("Close"));
    await settle();
    expect(document.body).toHaveFocus();
  });

  it("follows the last press alone", async () => {
    let finish: () => void = () => undefined;
    function Slow() {
      const [off, setOff] = useState(false);
      return (
        <button
          disabled={off}
          onClick={() => {
            setOff(true);
            finish = () => setOff(false);
          }}
        >
          Slow
        </button>
      );
    }
    render(
      <Page>
        <Slow />
        <Card />
      </Page>,
    );
    const person = user();
    await press(person, button("Slow"));
    await press(person, button("Dismiss"));
    act(() => finish());
    await settle();
    expect(button("After")).toHaveFocus();
  });

  it("goes on when what it handed the keyboard to goes too", async () => {
    let answer: () => void = () => undefined;
    function Undo() {
      const [shown, setShown] = useState(true);
      answer = () => setShown(false);
      return shown ? <a href="/x">Undo</a> : null;
    }
    render(<Page children={<Card instead={<Undo />} />} />);
    await press(user(), button("Dismiss"));
    await settle();
    expect(screen.getByRole("link", { name: "Undo" })).toHaveFocus();
    act(() => answer());
    await settle();
    expect(button("After")).toHaveFocus();
  });

  it("passes a toast over", async () => {
    render(
      <>
        <FocusKeeper />
        <button>Before</button>
        <Card />
        <ol data-sonner-toaster>
          <li tabIndex={0}>Dismissed.</li>
        </ol>
      </>,
    );
    await press(user(), button("Dismiss"));
    await settle();
    expect(button("Before")).toHaveFocus();
  });
});

/** Lets `ms` pass, and what turned off lose the focus as in a browser. */
const pass = async (ms: number) => {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
  leaveDisabled();
};

/** Opens Restart's dialog and confirms it, both by keyboard. */
async function confirmByKeyboard(
  person: ReturnType<typeof user>,
  opener = "Restart",
) {
  await press(person, button(opener));
  await pass(50);
  await press(person, button("Confirm"));
  await pass(200);
  expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
}

const DIALOG = {
  title: "Sure?",
  description: "It cannot be undone.",
  confirmLabel: "Confirm",
};

type Kind = Pick<ConfirmDialogProps, "phrase"> & { trigger?: boolean };

/** A button that asks first, is off for 3 seconds while its action runs, and
 *  for good after it with `forGood`: the keyboard then goes on to `next`. */
function Restart({
  trigger,
  phrase,
  forGood = false,
  next,
}: Kind & { forGood?: boolean; next?: FindControl }) {
  const [open, setOpen] = useState(false);
  const [state, setState] = useState<"on" | "busy" | "done">("on");
  const off = state === "busy" || (forGood && state === "done");
  const opener = (
    <button disabled={off} onClick={() => setOpen(true)}>
      Restart
    </button>
  );
  return (
    <>
      {trigger ? null : opener}
      <ConfirmDialog
        {...DIALOG}
        {...(trigger ? { trigger: opener } : { open, onOpenChange: setOpen })}
        phrase={phrase}
        onConfirm={() => {
          const focusNext = focusAfterPress();
          setState("busy");
          window.setTimeout(() => {
            setState("done");
            if (forGood) focusNext(next);
          }, 3000);
        }}
      />
    </>
  );
}

describe("FocusKeeper after a confirmed action (w3-routine/353)", () => {
  it.each([
    ["its caller opens", false],
    ["its own trigger opens", true],
  ])(
    "gives the focus back to a button that was off, from a dialog %s",
    async (_name, trigger) => {
      render(<Page children={<Restart trigger={trigger} />} />);
      await confirmByKeyboard(user());
      expect(button("Restart")).toBeDisabled();
      expect(document.body).toHaveFocus();
      await pass(3000);
      await settle();
      expect(button("Restart")).toHaveFocus();
    },
  );

  it("does so after Enter in the dialog's own field", async () => {
    render(<Page children={<Restart phrase="sudo restart" />} />);
    const person = user();
    await press(person, button("Restart"));
    await pass(50);
    await person.type(screen.getByRole("textbox"), "sudo restart{Enter}");
    await pass(3200);
    await settle();
    expect(button("Restart")).toHaveFocus();
  });

  it("leaves a person who has moved on where they are", async () => {
    render(<Page children={<Restart />} />);
    const person = user();
    await confirmByKeyboard(person);
    await person.tab();
    const chosen = document.activeElement;
    expect(chosen).not.toBe(document.body);
    await pass(3000);
    await settle();
    expect(chosen).toHaveFocus();
  });

  it.each([
    ["comes on again", false],
    ["stays off", true],
  ])(
    "moves nothing after a press by mouse, when the button %s",
    async (_name, forGood) => {
      render(<Page children={<Restart forGood={forGood} />} />);
      const person = user();
      await person.click(button("Restart"));
      await pass(50);
      await person.click(button("Confirm"));
      await pass(3200);
      await settle();
      expect(document.body).toHaveFocus();
    },
  );

  /** Suspend, and then Resume in its place: made anew each time its state
   *  changes, as `PermissionTooltip` does while access is checked. */
  function Suspend({ refused = false }) {
    const [state, setState] = useState<"on" | "checking" | "busy" | "off">(
      "on",
    );
    const [open, setOpen] = useState(false);
    if (state === "on") {
      return (
        <div>
          <button onClick={() => setOpen(true)}>Suspend</button>
          <ConfirmDialog
            {...DIALOG}
            open={open}
            onOpenChange={setOpen}
            onConfirm={() => {
              setState("checking");
              if (refused) return;
              window.setTimeout(() => setState("busy"), 500);
              window.setTimeout(() => setState("off"), 3000);
            }}
          />
        </div>
      );
    }
    return (
      <div>
        <PermissionTooltip
          reason={state === "checking" ? "Checking your access" : undefined}
        >
          <button disabled={state !== "off"}>Resume</button>
        </PermissionTooltip>
      </div>
    );
  }

  it("goes to the button that took its place, once that is on", async () => {
    render(<Page children={<Suspend />} />);
    await confirmByKeyboard(user(), "Suspend");
    for (const ms of [200, 400, 1500]) {
      expect(button("Resume")).toBeDisabled();
      expect(document.body).toHaveFocus();
      await pass(ms);
    }
    await pass(1000);
    await settle();
    expect(button("Resume")).toHaveFocus();
  });

  it("goes to the box that says why the button in its place stays off", async () => {
    render(<Page children={<Suspend refused />} />);
    await confirmByKeyboard(user(), "Suspend");
    await pass(1500);
    expect(button("Resume").parentElement).toHaveFocus();
  });

  /** Rows whose menu removes them, each with a dialog of its own as a deploy's
   *  Cancel has: it goes with the row while it is still open. */
  function Rows({ closeOnConfirm }: { closeOnConfirm: boolean }) {
    const [rows, setRows] = useState(["a", "b", "c"]);
    return (
      <ul>
        {rows.map((row) => (
          <Row
            key={row}
            name={row}
            closeOnConfirm={closeOnConfirm}
            onRemove={() => setRows((now) => now.filter((r) => r !== row))}
          />
        ))}
      </ul>
    );
  }
  function Row({
    name,
    closeOnConfirm,
    onRemove,
  }: {
    name: string;
    closeOnConfirm: boolean;
    onRemove: () => void;
  }) {
    const [open, setOpen] = useState(false);
    return (
      <li>
        <DropdownMenu>
          <DropdownMenuTrigger>Actions for {name}</DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuItem onSelect={() => setOpen(true)}>
              Remove
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <ConfirmDialog
          {...DIALOG}
          open={open}
          onOpenChange={setOpen}
          closeOnConfirm={closeOnConfirm}
          onConfirm={() => window.setTimeout(onRemove, 500)}
        />
      </li>
    );
  }

  it.each([
    ["with its dialog open", false],
    ["once its dialog has closed", true],
  ])("goes on from a row that has gone %s", async (_name, closeOnConfirm) => {
    render(<Page children={<Rows closeOnConfirm={closeOnConfirm} />} />);
    const person = user();
    await press(person, button("Actions for b"));
    await pass(50);
    await press(person, screen.getByRole("menuitem", { name: "Remove" }));
    await pass(200);
    await press(person, button("Confirm"));
    await pass(700);
    await settle();
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(button("Actions for c")).toHaveFocus();
  });

  it("gives the focus back to a menu's button that was off", async () => {
    function Menu() {
      const [busy, setBusy] = useState(false);
      return (
        <DropdownMenu>
          <DropdownMenuTrigger disabled={busy}>Actions</DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuItem
              onSelect={() => {
                setBusy(true);
                window.setTimeout(() => setBusy(false), 3000);
              }}
            >
              Resume
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      );
    }
    render(<Page children={<Menu />} />);
    const person = user();
    await press(person, button("Actions"));
    await pass(50);
    await press(person, screen.getByRole("menuitem", { name: "Resume" }));
    await pass(200);
    expect(document.body).toHaveFocus();
    await pass(3000);
    await settle();
    expect(button("Actions")).toHaveFocus();
  });

  it.each<[string, FindControl | undefined, string]>([
    ["the control its page names", () => button("Before"), "Before"],
    ["the one after it", undefined, "After"],
  ])(
    "goes on from a button that stays off to %s",
    async (_name, next, expected) => {
      render(<Page children={<Restart forGood next={next} />} />);
      await confirmByKeyboard(user());
      await pass(3000);
      await settle();
      expect(button("Restart")).toBeDisabled();
      expect(button(expected)).toHaveFocus();
    },
  );

  it("does not go on from it once another button is pressed", async () => {
    let focusNext: ReturnType<typeof focusAfterPress> = () => undefined;
    render(
      <Page>
        <button onClick={() => (focusNext = focusAfterPress())}>Save</button>
        <Card />
      </Page>,
    );
    const person = user();
    await press(person, button("Save"));
    await press(person, button("Dismiss"));
    act(() => focusNext(() => button("Before")));
    await settle();
    expect(button("After")).toHaveFocus();
  });
});
