import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  CreateActionBar,
  CreateActionBarSkeleton,
  PlanSummary,
} from "@/common/components/create-form";

// w1/184: at 390 px a held reason wraps onto a line of its own under the
// price, and the bar is pinned to the bottom of the screen. The image check
// reruns on every edit, so the bar grew each time a check started and shrank
// each time one passed, moving Deploy. A `reserve` keeps the check's own
// words in the reason's place, inkless, while nothing holds Submit.
const CHECKING = "Checking the image…";

function Bar({
  canSubmit,
  busy = false,
  reason = CHECKING,
  reserve,
}: {
  canSubmit: boolean;
  busy?: boolean;
  reason?: string;
  reserve?: string | null;
}) {
  return (
    <CreateActionBar
      submitLabel="Deploy Web Service"
      onSubmit={vi.fn()}
      canSubmit={canSubmit}
      busy={busy}
      cancelLabel="Cancel"
      onCancel={vi.fn()}
      summary={
        <span data-testid="summary">$0.00/month 0.1 CPU 512 MB RAM</span>
      }
      blocked={{ reason, fieldId: "svc-image" }}
      reserve={reserve}
    />
  );
}

/** The bar's last row: the price, then the reason or its reserved line. */
function reasonRow() {
  const row = screen.getByTestId("summary").parentElement!;
  return {
    className: row.className,
    children: [...row.children].map((child) => ({
      text: child.textContent,
      hidden: child.getAttribute("aria-hidden") === "true",
      invisible: child.classList.contains("invisible"),
    })),
    reason: row.lastElementChild as HTMLElement,
  };
}

describe("CreateActionBar reserve (w1/184)", () => {
  it("keeps the checking reason's line, inkless, once the check frees Submit", () => {
    const { rerender } = render(<Bar canSubmit={false} reserve={CHECKING} />);
    const deploy = screen.getByRole("button", { name: "Deploy Web Service" });
    const checking = reasonRow();
    expect(deploy).toBeDisabled();
    expect(deploy).toHaveAccessibleDescription(CHECKING);
    expect(checking.children).toEqual([
      {
        text: "$0.00/month 0.1 CPU 512 MB RAM",
        hidden: false,
        invisible: false,
      },
      { text: CHECKING, hidden: false, invisible: false },
    ]);

    rerender(<Bar canSubmit reserve={CHECKING} />);
    const passed = reasonRow();
    expect(deploy).toBeEnabled();
    expect(deploy).not.toHaveAccessibleDescription();
    // The same row, holding the same words in the same place: it wraps, and
    // so stands as tall, as it did while the check ran.
    expect(passed.className).toBe(checking.className);
    expect(passed.children).toEqual([
      checking.children[0],
      { text: CHECKING, hidden: true, invisible: true },
    ]);
    // Nothing to read, focus or click: only its box remains.
    expect(passed.reason.tagName).toBe("SPAN");
    expect(
      screen.queryByRole("button", { name: CHECKING }),
    ).not.toBeInTheDocument();
    // Neither box sets a size, leading, padding or margin of its own, so both
    // lay out on the row's text-sm line, the same width and height.
    expect(checking.className).toContain("text-sm");
    for (const box of [checking.reason, passed.reason]) {
      expect(box.className).not.toMatch(
        /(^|\s)(text-(xs|sm|base|lg)|leading-|p[xy]?-|m[xy]?-)/,
      );
    }

    // The next edit starts the check again: the words take their line back.
    rerender(<Bar canSubmit={false} reserve={CHECKING} />);
    expect(reasonRow().children).toEqual(checking.children);
  });

  it("keeps the line while the create is sent", () => {
    render(<Bar canSubmit={false} busy reserve={CHECKING} />);
    expect(reasonRow().children[1]).toEqual({
      text: CHECKING,
      hidden: true,
      invisible: true,
    });
  });

  it("shows another reason in the reserved place", () => {
    render(
      <Bar
        canSubmit={false}
        reason="Enter a name to continue."
        reserve={CHECKING}
      />,
    );
    expect(reasonRow().children[1]).toEqual({
      text: "Enter a name to continue.",
      hidden: false,
      invisible: false,
    });
    expect(screen.queryByText(CHECKING)).not.toBeInTheDocument();
  });

  it("drops the reason with no reserve, as every page without a check does", () => {
    render(<Bar canSubmit />);
    expect(reasonRow().children).toEqual([
      {
        text: "$0.00/month 0.1 CPU 512 MB RAM",
        hidden: false,
        invisible: false,
      },
    ]);
  });

  it("holds the line with no summary beside it", () => {
    render(
      <CreateActionBar
        submitLabel="Deploy Blueprint"
        onSubmit={vi.fn()}
        canSubmit
        busy={false}
        cancelLabel="Cancel"
        onCancel={vi.fn()}
        blocked={null}
        reserve="Reviewing the Blueprint file…"
      />,
    );
    const reserved = screen.getByText("Reviewing the Blueprint file…");
    expect(reserved).toHaveAttribute("aria-hidden", "true");
    expect(reserved).toHaveClass("invisible");
  });
});

// w1/190: the bar is pinned to the bottom of the screen, and the Postgres and
// Key Value forms open with Submit held by "Enter a name to continue.", which
// at 390 px wraps onto a line of its own under the price. The frame's bar
// drew neither the reason nor the plan's words, so it was 22 px shorter than
// the bar the form replaced it with.
describe("CreateActionBarSkeleton (w1/190)", () => {
  const FREE = {
    cpu: "100m",
    memory: "256Mi",
    monthlyUsd: "0.00",
    usdPerMinute: undefined,
  };
  const NAME = "Enter a name to continue.";

  /** The bar's last row: what the choice costs, then why Submit is held. */
  function lastRow(container: HTMLElement) {
    const row = container.querySelector<HTMLElement>(".gap-y-0\\.5");
    return {
      className: row?.className,
      boxes: [...(row?.children ?? [])].map((box) => ({
        text: box.textContent,
        words: [...box.children]
          .filter((word) => word.getAttribute("data-slot") !== "skeleton")
          .map((word) => [word.textContent, word.className]),
      })),
      row,
    };
  }

  it("draws the row the ready form opens with: its plan's words and its reason, inkless", () => {
    const ready = lastRow(
      render(
        <CreateActionBar
          submitLabel="Create database"
          onSubmit={vi.fn()}
          canSubmit={false}
          busy={false}
          cancelLabel="Cancel"
          onCancel={vi.fn()}
          summary={<PlanSummary plan={FREE} />}
          blocked={{ reason: NAME, fieldId: "db-name" }}
        />,
      ).container,
    );
    const frame = lastRow(
      render(
        <CreateActionBarSkeleton
          submitLabel="Create database"
          cancelLabel="Cancel"
          summary={<PlanSummary plan={FREE} reserved />}
          blocked={NAME}
        />,
      ).container,
    );

    // The same row, holding the same words in the same boxes, so it wraps,
    // and stands as tall, as the ready row at every width and in every
    // language.
    expect(frame.className).toBe(ready.className);
    expect(frame.boxes.map((box) => box.text)).toEqual([
      "$0.00/month0.1 CPU256 MB RAM",
      NAME,
    ]);
    expect(frame.boxes.map((box) => box.text)).toEqual(
      ready.boxes.map((box) => box.text),
    );
    // The plan's words keep the ready summary's own type classes.
    expect(
      frame.boxes[0].words.map(([text, className]) => [
        text,
        className?.replace(/ ?invisible/, ""),
      ]),
    ).toEqual(ready.boxes[0].words);

    // Inkless under a bar: nothing to read, focus or click.
    const [summary, reason] = [...frame.row!.children];
    expect(summary).toHaveAttribute("aria-hidden", "true");
    for (const word of summary.querySelectorAll(
      ":scope > span:not([data-slot])",
    )) {
      expect(word).toHaveClass("invisible");
    }
    expect(
      summary.querySelector(':scope > [data-slot="skeleton"]'),
    ).not.toBeNull();
    expect(reason.firstElementChild).toHaveClass("invisible");
    expect(reason.lastElementChild).toHaveAttribute("data-slot", "skeleton");
    expect(within(frame.row!).queryByRole("button", { name: NAME })).toBeNull();
  });

  it("holds the summary's loading place beside the reason until the catalog is read", () => {
    const { container } = render(
      <CreateActionBarSkeleton
        submitLabel="Create database"
        cancelLabel="Cancel"
        summary={<PlanSummary plan={undefined} loading reserved />}
        blocked={NAME}
      />,
    );
    const { row, boxes } = lastRow(container);
    // The ready bar's own placeholder while its catalog loads.
    expect(row!.querySelector(".w-60")).not.toBeNull();
    expect(boxes.map((box) => box.text)).toEqual(["", NAME]);
  });

  it("draws no row for a form that opens with Submit free and no summary", () => {
    const { container } = render(
      <CreateActionBarSkeleton
        submitLabel="Select plan"
        cancelLabel="Cancel"
        blocked={null}
      />,
    );
    expect(lastRow(container).row).toBeNull();
    expect(screen.getByRole("button", { name: "Select plan" })).toBeDisabled();
  });
});
