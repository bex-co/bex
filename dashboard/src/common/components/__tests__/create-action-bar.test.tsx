import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  CreateActionBar,
  CreateActionBarSkeleton,
  PlanSummary,
} from "@/common/components/create-form";
import { heldByPlans } from "@/common/lib/create-held";
import i18n from "@/i18n/init";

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
        reason="This image can't be deployed."
        reserve={CHECKING}
      />,
    );
    expect(reasonRow().children[1]).toEqual({
      text: "This image can't be deployed.",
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

  // The frame's bar holds the price's place, so the page's must too: a reason
  // beside that place wrapped onto one more line until the plans arrived.
  it("gives a reason that waits for the price the price's own place", () => {
    const loading = <PlanSummary plan={undefined} loading />;
    const { container: placeholder } = render(loading);
    const width = placeholder
      .querySelector('[data-slot="skeleton"]')!
      .className.match(/\bw-\S+/)![0];
    render(
      <CreateActionBar
        submitLabel="Create database"
        canSubmit={false}
        busy={false}
        cancelLabel="Cancel"
        onCancel={vi.fn()}
        summary={loading}
        blocked={heldByPlans(true, i18n.t)}
      />,
    );
    const reason = screen.getByText("Loading plans…");
    expect(reason).toHaveClass(width);
    expect(reason.parentElement!.children).toHaveLength(1);
  });

  it("holds the line with no summary beside it", () => {
    render(
      <CreateActionBar
        submitLabel="Deploy Blueprint"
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

// w3-routine/m836: Render's line stands above the buttons, where it moves none
// of them as it comes and goes, and never beside a reason for a held Submit.
describe("CreateActionBar errors", () => {
  const ERRORS = "There are errors above. Please fix them to continue.";
  const bar = (props: { canSubmit: boolean; busy?: boolean }) => (
    <CreateActionBar
      submitLabel="Deploy Web Service"
      cancelLabel="Cancel"
      onCancel={vi.fn()}
      busy={false}
      blocked={{ reason: CHECKING }}
      errors={ERRORS}
      {...props}
    />
  );

  it("says the form has errors above the buttons, and nothing while Submit is held or the create is sent", () => {
    const { rerender } = render(bar({ canSubmit: true }));
    const line = screen.getByRole("alert");
    expect(line).toHaveTextContent(ERRORS);
    expect(
      line.compareDocumentPosition(
        screen.getByRole("button", { name: "Deploy Web Service" }),
      ),
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(screen.queryByText(CHECKING)).toBeNull();

    rerender(bar({ canSubmit: false }));
    expect(screen.getByText(CHECKING)).toBeVisible();
    expect(screen.queryByRole("alert")).toBeNull();

    rerender(bar({ canSubmit: true, busy: true }));
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

// w1/190: the bar is pinned to the bottom of the screen, and a form that opens
// with Submit held says why on a line that at 390 px wraps under the price. A
// frame's bar that drew neither the reason nor the plan's words was 22 px
// shorter than the bar the form replaced it with.
describe("CreateActionBarSkeleton (w1/190)", () => {
  const FREE = {
    cpu: "100m",
    memory: "256Mi",
    monthlyUsd: "0.00",
    usdPerMinute: undefined,
  };
  const SOURCE = "Choose a source to continue.";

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
          canSubmit={false}
          busy={false}
          cancelLabel="Cancel"
          onCancel={vi.fn()}
          summary={<PlanSummary plan={FREE} />}
          blocked={{ reason: SOURCE }}
        />,
      ).container,
    );
    const frame = lastRow(
      render(
        <CreateActionBarSkeleton
          submitLabel="Create database"
          cancelLabel="Cancel"
          summary={<PlanSummary plan={FREE} reserved />}
          blocked={SOURCE}
        />,
      ).container,
    );

    // The same row, holding the same words in the same boxes, so it wraps,
    // and stands as tall, as the ready row at every width and in every
    // language.
    expect(frame.className).toBe(ready.className);
    expect(frame.boxes.map((box) => box.text)).toEqual([
      "$0.00/month0.1 CPU256 MB RAM",
      SOURCE,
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
    expect(
      within(frame.row!).queryByRole("button", { name: SOURCE }),
    ).toBeNull();
  });

  it("holds the summary's loading place beside the reason until the catalog is read", () => {
    const { container } = render(
      <CreateActionBarSkeleton
        submitLabel="Create database"
        cancelLabel="Cancel"
        summary={<PlanSummary plan={undefined} loading reserved />}
        blocked={SOURCE}
      />,
    );
    const { row, boxes } = lastRow(container);
    // The ready bar's own placeholder while its catalog loads.
    expect(row!.querySelector(".w-60")).not.toBeNull();
    expect(boxes.map((box) => box.text)).toEqual(["", SOURCE]);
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
