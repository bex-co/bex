import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it } from "vitest";
import { PaginationBar } from "@/common/components/pagination-bar";
import { usePagination } from "@/common/hooks/use-pagination";
import { press } from "@/test/press";

const ROWS = Array.from({ length: 70 }, (_, i) => i);

function Paged() {
  const { bar } = usePagination(ROWS);
  return bar ? <PaginationBar {...bar} /> : null;
}

// w3-routine/343: Previous and Next are each off at their own end.
it("keeps the keyboard on the step pressed, and on the other at the end", async () => {
  const user = userEvent.setup();
  render(<Paged />);
  const previous = screen.getByRole("button", { name: "Previous page" });
  const next = screen.getByRole("button", { name: "Next page" });

  await press(user, next);
  expect(next).toHaveFocus();
  await press(user, next);
  expect(next).toBeDisabled();
  expect(previous).toHaveFocus();

  await press(user, previous);
  await press(user, previous);
  expect(previous).toBeDisabled();
  expect(next).toHaveFocus();
});
