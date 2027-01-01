import { useRef, useState } from "react";
import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { useFocusNext } from "@/common/hooks/use-focus-next";
import { clickInSafari, press } from "@/test/press";

let finishSave: () => void = () => undefined;

/** A card whose Save leaves with the answer, and Edit comes back in its place,
 *  turned off until `ready`. */
function Card({ ready = true }: { ready?: boolean }) {
  const [editing, setEditing] = useState(true);
  const editRef = useRef<HTMLButtonElement>(null);
  const focusNext = useFocusNext();
  return (
    <>
      <input aria-label="Elsewhere" />
      {editing ? (
        <button
          key="save"
          onClick={() => {
            finishSave = () => {
              setEditing(false);
              focusNext(() => editRef.current);
            };
          }}
        >
          Save
        </button>
      ) : (
        <button key="edit" ref={editRef} disabled={!ready}>
          Edit
        </button>
      )}
    </>
  );
}

/** A form that a press put on the page: its field is read a moment later. */
function OpenedForm({ loaded }: { loaded: boolean }) {
  const fieldRef = useRef<HTMLInputElement>(null);
  useFocusNext(() => fieldRef.current);
  return loaded ? <input ref={fieldRef} aria-label="Size" /> : <p>Loading</p>;
}

const button = (name: string) => screen.getByRole("button", { name });

it("moves the focus from a button that left to the one that follows it", async () => {
  render(<Card />);
  await press(userEvent.setup(), button("Save"));
  act(() => finishSave());
  expect(button("Edit")).toHaveFocus();
});

it("leaves the focus where the person put it while the save ran", async () => {
  const user = userEvent.setup();
  const { rerender } = render(<Card />);
  await press(user, button("Save"));
  const elsewhere = screen.getByRole("textbox", { name: "Elsewhere" });
  await user.click(elsewhere);
  act(() => finishSave());
  expect(elsewhere).toHaveFocus();

  // Nor does it wait for them to leave that field.
  act(() => elsewhere.blur());
  rerender(<Card />);
  expect(document.body).toHaveFocus();
});

it("leaves the focus on a popover the person opened meanwhile", async () => {
  render(
    <>
      <Card />
      <div role="dialog" tabIndex={-1} aria-label="Filters" />
    </>,
  );
  await press(userEvent.setup(), button("Save"));
  const popover = screen.getByRole("dialog");
  act(() => popover.focus());
  act(() => finishSave());
  expect(popover).toHaveFocus();
});

it("moves the focus on from the dialog that took it, when the control is in it", async () => {
  render(
    <div role="dialog" tabIndex={-1}>
      <Card />
    </div>,
  );
  await press(userEvent.setup(), button("Save"));
  act(() => screen.getByRole("dialog").focus());
  act(() => finishSave());
  expect(button("Edit")).toHaveFocus();
});

it("waits until the control that follows is on, and moves the focus once", async () => {
  const { rerender } = render(<Card ready={false} />);
  await press(userEvent.setup(), button("Save"));
  act(() => finishSave());
  expect(document.body).toHaveFocus();
  rerender(<Card ready />);
  expect(button("Edit")).toHaveFocus();

  act(() => button("Edit").blur());
  rerender(<Card ready />);
  expect(document.body).toHaveFocus();
});

it("moves nothing on a load or a refresh", () => {
  const { rerender } = render(<Card />);
  rerender(<Card />);
  expect(document.body).toHaveFocus();
});

it("focuses an opened form's first control once it is there", () => {
  const { rerender } = render(<OpenedForm loaded={false} />);
  expect(document.body).toHaveFocus();
  rerender(<OpenedForm loaded />);
  expect(screen.getByRole("textbox", { name: "Size" })).toHaveFocus();
});

// w3-routine/367: Safari focuses no button on a click, but the page around it.
describe("after a click in Safari", () => {
  let answer: (saved: boolean) => void = () => undefined;

  /** A form whose Save is off while it saves. Then it leaves for Edit, or a
   *  refusal turns it on again and goes back to the field. */
  function Form() {
    const [state, setState] = useState<"open" | "saving" | "saved">("open");
    const field = useRef<HTMLInputElement>(null);
    const edit = useRef<HTMLButtonElement>(null);
    const focusNext = useFocusNext();
    return (
      <main tabIndex={-1}>
        {state === "saved" ? (
          <button ref={edit}>Edit</button>
        ) : (
          <>
            <input ref={field} aria-label="Name" />
            <button
              disabled={state === "saving"}
              onClick={() => {
                setState("saving");
                answer = (saved) => {
                  setState(saved ? "saved" : "open");
                  focusNext(() => (saved ? edit : field).current);
                };
              }}
            >
              Save
            </button>
          </>
        )}
        <button onClick={() => focusNext(() => field.current)}>Check</button>
        <div role="dialog" tabIndex={-1}>
          <button>Confirm</button>
        </div>
      </main>
    );
  }
  const page = () => screen.getByRole("main");
  const field = () => screen.getByRole("textbox", { name: "Name" });
  const answered = async (saved: boolean) => {
    // That Save is off is seen in a microtask.
    await act(async () => undefined);
    act(() => answer(saved));
  };

  it("moves the focus on from the button that left", async () => {
    render(<Form />);
    clickInSafari(button("Save"));
    expect(page()).toHaveFocus();
    await answered(true);
    expect(button("Edit")).toHaveFocus();
  });

  it("moves it on from a button that is on again", async () => {
    render(<Form />);
    clickInSafari(button("Save"));
    await answered(false);
    expect(button("Save")).toBeEnabled();
    expect(field()).toHaveFocus();
  });

  it("leaves it alone while the button stays on", () => {
    render(<Form />);
    clickInSafari(button("Check"));
    expect(page()).toHaveFocus();
  });

  it("moves it on once a dialog that the button opened gives it back", async () => {
    render(<Form />);
    clickInSafari(button("Save"));
    clickInSafari(button("Confirm"));
    act(() => page().focus());
    await answered(true);
    expect(button("Edit")).toHaveFocus();
  });

  it("leaves a person who has pressed the page meanwhile there", async () => {
    render(<Form />);
    clickInSafari(button("Save"));
    // The start of a selection, which need not end in a click.
    fireEvent.mouseDown(page());
    await answered(true);
    expect(page()).toHaveFocus();
  });
});

it("leaves the focus on the page, where a click in another browser put it", async () => {
  const user = userEvent.setup();
  render(
    <main tabIndex={-1}>
      <Card />
    </main>,
  );
  await user.click(button("Save"));
  await user.click(screen.getByRole("main"));
  act(() => finishSave());
  expect(screen.getByRole("main")).toHaveFocus();
});
