import { useRef, useState } from "react";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it } from "vitest";
import { useFocusNext } from "@/common/hooks/use-focus-next";
import { press } from "@/test/press";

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
