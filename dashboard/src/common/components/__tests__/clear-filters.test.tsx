import { useRef, useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it } from "vitest";
import { ClearFilters } from "@/common/components/clear-filters";
import { press } from "@/test/press";

/** Filters over a list. Their Clear goes with them, is off without them, or
 *  stays for as long as nothing matches. */
function Filters({ then }: { then: "goes" | "off" | "stays" }) {
  const [filtered, setFiltered] = useState(true);
  const level = useRef<HTMLSelectElement>(null);
  return (
    <>
      <select ref={level} aria-label="Level" />
      {then !== "goes" || filtered ? (
        <ClearFilters
          first={() => level.current}
          disabled={then === "off" && !filtered}
          onClear={() => setFiltered(false)}
        >
          Clear filters
        </ClearFilters>
      ) : null}
    </>
  );
}

const pressClear = () =>
  press(
    userEvent.setup(),
    screen.getByRole("button", { name: "Clear filters" }),
  );

it.each(["goes", "off"] as const)(
  "takes the keyboard to the first filter when it %s",
  async (then) => {
    render(<Filters then={then} />);
    await pressClear();
    expect(screen.getByRole("combobox", { name: "Level" })).toHaveFocus();
  },
);

it("keeps the keyboard for as long as it stays", async () => {
  render(<Filters then="stays" />);
  await pressClear();
  expect(screen.getByRole("button", { name: "Clear filters" })).toHaveFocus();
});
