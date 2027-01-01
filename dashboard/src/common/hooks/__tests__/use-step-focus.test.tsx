import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { useStepFocus } from "@/common/hooks/use-step-focus";
import { clickInSafari } from "@/test/press";

/** A pager that learns it is at the end once the page has loaded. */
function Steps({ atEnd = false }) {
  const [steps, step] = useStepFocus();
  return (
    <main tabIndex={-1}>
      <div ref={steps}>
        <button>Previous</button>
        <button disabled={atEnd} onClick={() => step(() => undefined)}>
          Next
        </button>
      </div>
    </main>
  );
}

it("goes on to Previous after a click in Safari only once Next is off (w3-routine/367)", () => {
  const { rerender } = render(<Steps />);
  clickInSafari(screen.getByRole("button", { name: "Next" }));
  expect(screen.getByRole("main")).toHaveFocus();
  rerender(<Steps atEnd />);
  expect(screen.getByRole("button", { name: "Previous" })).toHaveFocus();
});
