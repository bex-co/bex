import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { EnvGroupView } from "@/features/env-groups/types";
import { CreateEnvGroupFields } from "@/features/services/components/create-env-group-fields";
import { press } from "@/test/press";

const group = (id: string): EnvGroupView => ({
  id,
  name: id,
  ownerId: "tea-1",
  environmentId: null,
  createdAt: null,
  updatedAt: null,
  revision: null,
  availability: null,
  serviceLinks: [],
  envVarKeys: [],
  secretFileNames: [],
});

const picker = (name: string) => screen.getByRole("combobox", { name });

/** Opens a picker by keyboard and presses `keys` in its list. */
async function choose(control: HTMLElement, keys: string) {
  const user = userEvent.setup();
  act(() => control.focus());
  await user.keyboard("{Enter}");
  await user.keyboard(keys);
}

const unlinkA = () => screen.getByRole("button", { name: "Unlink a" });

/** The card over the groups a, b and c. `draw` draws it with a value, and
 *  `answer` with the value it last asked the page for. */
function renderCard(value: string[]) {
  const onChange = vi.fn<(value: string[]) => void>();
  const card = (shown: string[], ids: string[]) => (
    <main tabIndex={-1}>
      <CreateEnvGroupFields
        groups={ids.map(group)}
        environmentId={null}
        value={shown}
        onChange={onChange}
        onOpen={() => undefined}
      />
      <input aria-label="Health check path" />
    </main>
  );
  const { rerender } = render(card(value, ["a", "b", "c"]));
  const draw = (shown: string[], ids = ["a", "b", "c"]) =>
    rerender(card(shown, ids));
  return { draw, answer: () => draw(onChange.mock.lastCall![0]) };
}

// w3-routine/360: the card can be drawn once more, unchanged, before the page
// answers the press with the new value.
describe("the focus in Linked Environment Groups, however late the page answers", () => {
  it.each([
    ["not there yet", ["a", "b", "c"]],
    ["already there", ["a", "b"]],
  ])("goes from Unlink to the empty picker, %s", async (_, value) => {
    const { draw, answer } = renderCard(value);
    const unlink = unlinkA();
    await press(userEvent.setup(), unlink);
    draw(value);
    expect(unlink).toHaveFocus();

    answer();
    expect(picker("Link an environment group")).toHaveFocus();
  });

  it("stays on a row's picker when its group changes", async () => {
    const { draw, answer } = renderCard(["a", "b"]);
    const before = picker("Linked environment group 2");
    await choose(before, "{ArrowDown}{Enter}");
    draw(["a", "b"]);

    answer();
    const row = picker("Linked environment group 2");
    expect(row).toHaveTextContent("c");
    expect(row).not.toBe(before);
    expect(row).toHaveFocus();
  });

  it("goes to the new row's picker when the last group is linked", async () => {
    const { draw, answer } = renderCard(["a", "b"]);
    const empty = picker("Link an environment group");
    await choose(empty, "{Enter}");
    draw(["a", "b"]);
    expect(empty).toHaveFocus();

    answer();
    expect(empty).not.toBeInTheDocument();
    const row = picker("Linked environment group 3");
    expect(row).toHaveTextContent("c");
    expect(row).toHaveFocus();
  });

  it("stays on the empty picker while another group can be linked", async () => {
    const { answer } = renderCard(["a"]);
    const empty = picker("Link an environment group");
    await choose(empty, "{Enter}");
    answer();
    expect(picker("Linked environment group 2")).toHaveTextContent("b");
    expect(empty).toHaveFocus();
  });

  it("goes on past the card when the group unlinked can no longer be linked", async () => {
    const { draw } = renderCard(["a"]);
    draw(["a"], []);
    await press(userEvent.setup(), unlinkA());
    draw([], []);
    expect(
      screen.getByRole("textbox", { name: "Health check path" }),
    ).toHaveFocus();
  });

  it("goes to the empty picker by mouse in Safari, which focuses the page and not Unlink", () => {
    const { answer } = renderCard(["a"]);
    act(() => screen.getByRole("main").focus());
    fireEvent.click(unlinkA(), { detail: 1 });
    answer();
    expect(picker("Link an environment group")).toHaveFocus();
  });
});
