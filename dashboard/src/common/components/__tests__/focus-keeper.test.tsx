import { useEffect, useRef, useState, type ReactNode } from "react";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { FocusKeeper } from "@/common/components/focus-keeper";
import { useFocusNext } from "@/common/hooks/use-focus-next";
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
    await settle();
    expect(button("After")).toHaveFocus();
    act(() => button("After").blur());
    act(() => finish());
    leaveDisabled();
    await settle();
    expect(document.body).toHaveFocus();
  });
});
