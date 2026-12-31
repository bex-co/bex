import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { CreateDiskFields } from "@/features/services/components/create-disk-fields";
import type { DiskDraft } from "@/features/services/lib/create-service-input";
import { press } from "@/test/press";

const DISK: DiskDraft = { mountPath: "/var/data", sizeGB: 10 };

const onChange = vi.fn<(disk: DiskDraft | null) => void>();
const card = (disk: DiskDraft | null) => (
  <main tabIndex={-1}>
    <CreateDiskFields disk={disk} onChange={onChange} />
  </main>
);
const button = (name: string) => screen.getByRole("button", { name });

describe.each([
  {
    pressed: "Add Disk",
    from: null,
    next: () => screen.getByRole("textbox", { name: "Mount path" }),
  },
  { pressed: "Remove disk", from: DISK, next: () => button("Add Disk") },
])("the focus after $pressed", ({ pressed, from, next }) => {
  // w3-routine/360: the card can be drawn once more, unchanged, before the page
  // answers the press with the new value.
  it("moves on, however late the page answers", async () => {
    const { rerender } = render(card(from));
    const before = button(pressed);
    await press(userEvent.setup(), before);
    rerender(card(from));
    expect(before).toHaveFocus();

    rerender(card(onChange.mock.lastCall![0]));
    expect(next()).toHaveFocus();
  });

  it("moves on by mouse in Safari, which focuses the page and not the button", () => {
    const { rerender } = render(card(from));
    act(() => screen.getByRole("main").focus());
    fireEvent.click(button(pressed), { detail: 1 });
    rerender(card(onChange.mock.lastCall![0]));
    expect(next()).toHaveFocus();
  });
});
