import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import i18n from "@/i18n/init";
import { Combobox } from "../combobox";
import { Command, CommandItem, CommandList } from "../command";
import { Dialog, DialogContent, DialogTitle } from "../dialog";

const options = [
  { value: "alpha", label: "Alpha" },
  { value: "beta", label: "Beta" },
];

describe("Combobox keyboard selection", () => {
  it.each([
    ["ArrowDown", "alpha"],
    ["ArrowUp", "beta"],
  ])(
    "opens a closed list with %s and selects its boundary option",
    (key, value) => {
      const onValueChange = vi.fn();
      render(
        <Combobox options={options} value="" onValueChange={onValueChange} />,
      );
      const input = screen.getByRole("combobox");
      fireEvent.keyDown(input, { key });
      expect(input).toHaveAttribute("aria-expanded", "true");
      fireEvent.keyDown(input, { key: "Enter" });
      expect(onValueChange).toHaveBeenCalledWith(value);
      expect(input).toHaveValue(value);
      expect(input).toHaveAttribute("aria-expanded", "false");
    },
  );

  it("clamps arrow navigation at both ends of an open list", () => {
    const onValueChange = vi.fn();
    render(
      <Combobox options={options} value="" onValueChange={onValueChange} />,
    );
    const input = screen.getByRole("combobox");
    fireEvent.click(input);
    for (let i = 0; i < 3; i++) fireEvent.keyDown(input, { key: "ArrowDown" });
    expect(screen.getByRole("option", { name: "Beta" })).toHaveClass(
      "bg-accent",
    );
    for (let i = 0; i < 3; i++) fireEvent.keyDown(input, { key: "ArrowUp" });
    expect(screen.getByRole("option", { name: "Alpha" })).toHaveClass(
      "bg-accent",
    );
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onValueChange).toHaveBeenCalledWith("alpha");
  });

  it.each([true, false])(
    "keeps custom Enter behavior with allowCustom=%s",
    (allowCustom) => {
      const onValueChange = vi.fn();
      render(
        <Combobox
          options={options}
          value="custom"
          allowCustom={allowCustom}
          onValueChange={onValueChange}
        />,
      );
      const input = screen.getByRole("combobox");
      fireEvent.click(input);
      fireEvent.keyDown(input, { key: "ArrowDown" });
      fireEvent.keyDown(input, { key: "Enter" });
      expect(onValueChange.mock.calls).toEqual(allowCustom ? [["custom"]] : []);
      expect(input).toHaveAttribute("aria-expanded", String(!allowCustom));
    },
  );

  // w4/607: the option list's panel was an unnamed dialog; it takes the
  // combobox's own label.
  it("names its open panel after the field", () => {
    render(
      <Combobox
        options={options}
        value=""
        onValueChange={vi.fn()}
        ariaLabel="Region"
      />,
    );
    fireEvent.keyDown(screen.getByRole("combobox"), { key: "ArrowDown" });
    expect(screen.getByRole("dialog", { name: "Region" })).toBeInTheDocument();
  });

  it("Escape closes and clears the highlight without selecting an option", () => {
    const onValueChange = vi.fn();
    render(
      <Combobox options={options} value="" onValueChange={onValueChange} />,
    );
    const input = screen.getByRole("combobox");
    fireEvent.keyDown(input, { key: "ArrowDown" });
    fireEvent.keyDown(input, { key: "Escape" });
    expect(input).toHaveAttribute("aria-expanded", "false");
    expect(onValueChange).not.toHaveBeenCalled();
    fireEvent.click(input);
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onValueChange).toHaveBeenCalledWith("");
  });
});

// The list opens when it is asked for and belongs to the focused field.
// Opening on focus dropped a panel over the next field of every form a
// keyboard user tabbed through, and it stayed there after they tabbed on, so
// the first Escape closed the panel instead of the dialog around it.
describe("Combobox opening and closing", () => {
  it("stays closed on focus alone, and opens on a click", () => {
    render(<Combobox options={options} value="" onValueChange={vi.fn()} />);
    const input = screen.getByRole("combobox");
    fireEvent.focus(input);
    expect(input).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("option")).toBeNull();

    fireEvent.click(input);
    expect(input).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("option", { name: "Alpha" })).toBeInTheDocument();
  });

  it("opens on typing", () => {
    render(<Combobox options={options} value="" onValueChange={vi.fn()} />);
    const input = screen.getByRole("combobox");
    fireEvent.change(input, { target: { value: "be" } });
    expect(input).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("option", { name: "Beta" })).toBeInTheDocument();
  });

  it("closes when focus leaves the field", () => {
    render(<Combobox options={options} value="" onValueChange={vi.fn()} />);
    const input = screen.getByRole("combobox");
    fireEvent.click(input);
    expect(input).toHaveAttribute("aria-expanded", "true");
    fireEvent.blur(input);
    expect(input).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("option")).toBeNull();
  });

  it("picks an option with the pointer without losing the field's focus first", () => {
    const onValueChange = vi.fn();
    render(
      <Combobox options={options} value="" onValueChange={onValueChange} />,
    );
    const input = screen.getByRole("combobox");
    fireEvent.click(input);
    const option = screen.getByRole("option", { name: "Beta" });
    // A press that blurred the input would close the list before the click.
    expect(fireEvent.mouseDown(option)).toBe(false);
    fireEvent.click(option);
    expect(onValueChange).toHaveBeenCalledWith("beta");
  });

  it("shows no panel for a free-text field that has nothing to list", () => {
    render(<Combobox options={[]} value="main" onValueChange={vi.fn()} />);
    const input = screen.getByRole("combobox");
    fireEvent.click(input);
    fireEvent.keyDown(input, { key: "ArrowDown" });
    fireEvent.change(input, { target: { value: "release" } });
    expect(input).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByText("No results found")).toBeNull();
  });

  it("still says so when a pick-only field has nothing to list", () => {
    render(
      <Combobox
        options={[]}
        value=""
        allowCustom={false}
        onValueChange={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole("combobox"));
    expect(screen.getByText("No results found")).toBeInTheDocument();
  });
});

// A field that code takes the focus from is not where the next Tab starts: it
// went to the top of the page (w3-routine/395).
describe("Combobox keeps the keyboard in the field", () => {
  const field = () => screen.getByRole("combobox");

  it.each([
    ["Enter on typed text", "be{Enter}", "be"],
    ["Enter on an option", "{ArrowDown}{Enter}", "alpha"],
    ["Escape", "be{Escape}", "be"],
  ])(
    "closes the list on %s and goes on to what follows it",
    async (_, keys, text) => {
      const user = userEvent.setup();
      const onSubmit = vi.fn();
      render(
        <form onSubmit={onSubmit}>
          <Combobox options={options} value="" onValueChange={vi.fn()} />
          <button>Save</button>
        </form>,
      );
      await user.click(field());
      expect(field()).toHaveAttribute("aria-expanded", "true");

      await user.keyboard(keys);
      expect(field()).toHaveAttribute("aria-expanded", "false");
      expect(field()).toHaveValue(text);
      expect(field()).toHaveFocus();

      // With the list closed too, Enter is the field's and not the form's.
      await user.keyboard("{Enter}");
      expect(onSubmit).not.toHaveBeenCalled();

      await user.tab();
      expect(screen.getByRole("button", { name: "Save" })).toHaveFocus();
    },
  );

  it("closes the list on the first Escape and the dialog around it on the next", async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    render(
      <Dialog open onOpenChange={onOpenChange}>
        <DialogContent aria-describedby={undefined}>
          <DialogTitle>Source</DialogTitle>
          <Combobox options={options} value="" onValueChange={vi.fn()} />
        </DialogContent>
      </Dialog>,
    );
    await user.type(field(), "be");

    await user.keyboard("{Escape}");
    expect(field()).toHaveAttribute("aria-expanded", "false");
    expect(field()).toHaveFocus();
    expect(onOpenChange).not.toHaveBeenCalled();

    await user.keyboard("{Escape}");
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("lets a phone's keyboard close once an option is tapped", async () => {
    const user = userEvent.setup();
    render(<Combobox options={options} value="" onValueChange={vi.fn()} />);
    await user.click(field());
    await user.click(screen.getByRole("option", { name: "Beta" }));
    expect(field()).toHaveValue("beta");
    expect(field()).not.toHaveFocus();
  });

  it("leaves the list open on the Enter that accepts composed text", () => {
    const onValueChange = vi.fn();
    render(
      <Combobox options={options} value="" onValueChange={onValueChange} />,
    );
    fireEvent.keyDown(field(), { key: "ArrowDown" });
    fireEvent.keyDown(field(), { key: "Enter", isComposing: true });
    expect(field()).toHaveAttribute("aria-expanded", "true");
    expect(onValueChange).not.toHaveBeenCalled();
  });
});

describe("Combobox state that follows its inputs", () => {
  it("shows a value the caller changes from outside", () => {
    const { rerender } = render(
      <Combobox options={options} value="alpha" onValueChange={vi.fn()} />,
    );
    const input = screen.getByRole("combobox");
    expect(input).toHaveValue("alpha");
    rerender(
      <Combobox options={options} value="beta" onValueChange={vi.fn()} />,
    );
    expect(input).toHaveValue("beta");
  });

  it("drops the keyboard highlight when typing changes the list", () => {
    const onValueChange = vi.fn();
    render(
      <Combobox options={options} value="" onValueChange={onValueChange} />,
    );
    const input = screen.getByRole("combobox");
    fireEvent.click(input);
    fireEvent.keyDown(input, { key: "ArrowDown" });
    expect(screen.getByRole("option", { name: "Alpha" })).toHaveClass(
      "bg-accent",
    );

    fireEvent.change(input, { target: { value: "a" } });
    expect(screen.getByRole("option", { name: "Alpha" })).not.toHaveClass(
      "bg-accent",
    );
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onValueChange).toHaveBeenLastCalledWith("a");
    expect(onValueChange).not.toHaveBeenCalledWith("alpha");
  });

  it("reopens without the highlight it closed with", () => {
    render(
      <Combobox options={options} value="alpha" onValueChange={vi.fn()} />,
    );
    const input = screen.getByRole("combobox");
    fireEvent.click(input);
    fireEvent.keyDown(input, { key: "ArrowDown" });
    // Re-selecting the option already typed closes the list without
    // changing what it shows.
    fireEvent.keyDown(input, { key: "Enter" });
    expect(input).toHaveAttribute("aria-expanded", "false");

    fireEvent.click(input);
    expect(input).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("option", { name: "Alpha" })).not.toHaveClass(
      "bg-accent",
    );
  });
});

describe("results list name (w4/312)", () => {
  afterEach(async () => {
    await i18n.changeLanguage("en");
  });

  it("names a Chinese picker's listbox in Chinese", async () => {
    await i18n.changeLanguage("zh");
    render(<Combobox options={options} value="" onValueChange={vi.fn()} />);
    fireEvent.keyDown(screen.getByRole("combobox"), { key: "ArrowDown" });
    expect(screen.getByRole("listbox", { name: "建议" })).toBeInTheDocument();
    expect(screen.queryByRole("listbox", { name: "Suggestions" })).toBeNull();
  });

  it("keeps a caller's explicit list label", async () => {
    await i18n.changeLanguage("zh");
    render(
      <Command>
        <CommandList label="Branches">
          <CommandItem>main</CommandItem>
        </CommandList>
      </Command>,
    );
    expect(
      screen.getByRole("listbox", { name: "Branches" }),
    ).toBeInTheDocument();
  });
});

describe("application-authored copy follows the selected language (w4/313)", () => {
  afterEach(async () => {
    await i18n.changeLanguage("en");
  });

  const typeMissing = (value: string) => {
    const input = screen.getByRole("combobox");
    fireEvent.click(input);
    fireEvent.change(input, { target: { value } });
    return input;
  };

  it("translates the empty guidance, custom-value hint and clear name", async () => {
    await i18n.changeLanguage("zh");
    render(<Combobox options={options} value="" onValueChange={vi.fn()} />);
    const input = typeMissing("qa-missing-branch");
    expect(input).toHaveAttribute("placeholder", "选择一个选项");
    expect(screen.getByText("未找到结果")).toBeInTheDocument();
    expect(
      screen.getByText("按 Enter 使用“qa-missing-branch”"),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "清除输入" }));
    expect(input).toHaveValue("");
  });

  it("keeps English copy and the literal typed value", () => {
    render(<Combobox options={options} value="" onValueChange={vi.fn()} />);
    typeMissing('a"<b>{x}');
    expect(screen.getByText("No results found")).toBeInTheDocument();
    expect(
      screen.getByText('Press Enter to use "a"<b>{x}"'),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Clear input" }),
    ).toBeInTheDocument();
  });

  it("keeps caller placeholder and empty text, and omits the hint without custom values", async () => {
    await i18n.changeLanguage("zh");
    render(
      <Combobox
        options={options}
        value=""
        onValueChange={vi.fn()}
        placeholder="选择分支"
        emptyText="没有匹配的分支"
        allowCustom={false}
      />,
    );
    const input = typeMissing("qa-missing-branch");
    expect(input).toHaveAttribute("placeholder", "选择分支");
    expect(screen.getByText("没有匹配的分支")).toBeInTheDocument();
    expect(screen.queryByText(/按 Enter/)).toBeNull();
  });
});
