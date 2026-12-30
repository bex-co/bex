import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it, vi } from "vitest";
import { PagingControls } from "@/features/sandbox-group-pages/components/parts";
import { leaveDisabled, press } from "@/test/press";

const pager = (page: number, hasMore: boolean) => (
  <PagingControls
    page={page}
    hasMore={hasMore}
    onPrevious={vi.fn()}
    onNext={vi.fn()}
  />
);
const button = (name: string) => screen.getByRole("button", { name });

// w3-routine/343: a page keeps the last answer until its own arrives, so Next
// goes off, or both leave, some time after the press.
it("hands the keyboard to Previous once the last page is read", async () => {
  const { rerender } = render(pager(0, true));
  await press(userEvent.setup(), button("Next"));
  rerender(pager(1, true));
  expect(button("Next")).toHaveFocus();
  rerender(pager(1, false));
  leaveDisabled();
  rerender(pager(1, false));
  expect(button("Previous")).toHaveFocus();
});

it("hands it to Next when both were away while the first page was read", async () => {
  const { rerender } = render(pager(1, false));
  await press(userEvent.setup(), button("Previous"));
  rerender(pager(0, false));
  expect(screen.queryByRole("button")).toBeNull();
  expect(document.body).toHaveFocus();
  rerender(pager(0, true));
  expect(button("Next")).toHaveFocus();
});
