import { useState, type ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  EnvironmentResourceSwitcher,
  EnvironmentResourceSwitcherSkeleton,
} from "../project-resource-filters";
import { EnvironmentSectionHeader } from "@/features/environments/components/environment-section-header";
import { switchLanguage } from "@/i18n/init";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import type { EnvironmentResourceFilter } from "@/features/projects/lib/resource-filter";

const counts = { all: 3, services: 2, envgroups: 1 };

function pressedNames() {
  const group = screen.getByRole("group", { name: "Resource type" });
  return within(group)
    .getAllByRole("button")
    .filter((button) => button.getAttribute("aria-pressed") === "true")
    .map((button) => button.textContent);
}

// Selection state must reach assistive technology, not just the styling.
describe("EnvironmentResourceSwitcher selection state (w4/333, w1/m682)", () => {
  it("offers Render's three categories and presses exactly the current one", async () => {
    const onChange = vi.fn();
    function Harness() {
      const [filter, setFilter] = useState<EnvironmentResourceFilter>("all");
      return (
        <EnvironmentResourceSwitcher
          filter={filter}
          counts={counts}
          onChange={(next) => {
            onChange(next);
            setFilter(next);
          }}
        />
      );
    }
    const user = userEvent.setup();
    render(<Harness />);
    const group = screen.getByRole("group", { name: "Resource type" });
    expect(
      within(group)
        .getAllByRole("button")
        .map((button) => button.textContent),
    ).toEqual(["All (3)", "Services (2)", "Env Groups (1)"]);
    for (const button of within(group).getAllByRole("button")) {
      expect(button).toHaveAttribute("aria-pressed");
    }
    expect(pressedNames()).toEqual(["All (3)"]);

    await user.click(screen.getByRole("button", { name: "Services (2)" }));
    expect(onChange).toHaveBeenLastCalledWith("services");
    expect(pressedNames()).toEqual(["Services (2)"]);

    screen.getByRole("button", { name: "Env Groups (1)" }).focus();
    await user.keyboard("[Enter]");
    expect(pressedNames()).toEqual(["Env Groups (1)"]);
  });

  it("shows an unread category's count as unknown, never zero (w4/m227)", () => {
    render(
      <EnvironmentResourceSwitcher
        filter="all"
        counts={{ all: null, services: null, envgroups: 0 }}
        onChange={vi.fn()}
      />,
    );
    expect(screen.getByRole("button", { name: "All (—)" })).toBeVisible();
    expect(screen.getByRole("button", { name: "Services (—)" })).toBeVisible();
    expect(
      screen.getByRole("button", { name: "Env Groups (0)" }),
    ).toBeVisible();
  });
});

// jsdom lays nothing out, so this holds what decides where the row wraps. In
// English at 390px the loading row wrapped the ••• menu and the ready one did
// not: `0` is wider than most digits, and the pills were 4px wider loading
// (w1/m682).
describe("EnvironmentResourceSwitcher loading frame (w1/m682)", () => {
  it.each(SUPPORTED_LANGUAGES)(
    "reserves each ready pill's box in %s",
    async (language) => {
      await switchLanguage(language);
      try {
        const ready = render(
          <EnvironmentResourceSwitcher
            filter="all"
            counts={counts}
            onChange={vi.fn()}
          />,
        );
        const frame = render(<EnvironmentResourceSwitcherSkeleton />);
        const pills = within(ready.container).getAllByRole("button");
        const boxes = [
          ...frame.container.querySelectorAll<HTMLElement>(".invisible"),
        ];
        expect(boxes).toHaveLength(pills.length);
        pills.forEach((pill, index) => {
          // Any single digit is as wide as the frame's 0.
          expect(pill).toHaveClass("tabular-nums");
          expect(boxes[index].textContent).toBe(
            pill.textContent!.replace(/\d/, "0"),
          );
          // All, filled by default, has no border to reserve.
          expect(boxes[index]).toHaveClass(...pill.className.split(" "));
        });
        expect(boxes[0]).not.toHaveClass("border");
      } finally {
        await switchLanguage("en");
      }
    },
  );
});

// A count of 10 or more widened a pill until the row wrapped the ••• menu (in
// English at 390px), or the pills themselves (Japanese), so the finished
// section was 48–56px taller than its frame, which reserves one digit per
// count (w1/194). Render's row never wraps. jsdom lays nothing out, so this
// holds what keeps the row one control tall at any count: nothing in it
// wraps, the pills scroll in a slot that may shrink, and the menu keeps its
// width, loading and ready alike.
describe("EnvironmentSectionHeader's one row (w1/194)", () => {
  const header = (switcher: ReactNode) =>
    render(
      <EnvironmentSectionHeader
        title="Production"
        switcher={switcher}
        actions={<button type="button">menu</button>}
      />,
    ).container;
  const parts = (container: HTMLElement) => {
    const actions = within(container).getByRole("button", {
      name: "menu",
    }).parentElement!;
    const row = actions.parentElement!;
    const slot = row.firstElementChild as HTMLElement;
    return {
      row,
      slot,
      switcher: slot.firstElementChild as HTMLElement,
      actions,
    };
  };

  it.each([
    [9, 9, 9],
    [10, 9, 1],
    [24, 12, 12],
    [120, 100, 20],
  ])(
    "keeps the ••• menu beside the pills with counts %i / %i / %i",
    (all, services, envgroups) => {
      const ready = parts(
        header(
          <EnvironmentResourceSwitcher
            filter="all"
            counts={{ all, services, envgroups }}
            onChange={vi.fn()}
          />,
        ),
      );
      const frame = parts(header(<EnvironmentResourceSwitcherSkeleton />));

      expect(
        within(ready.switcher)
          .getAllByRole("button")
          .map((pill) => pill.textContent),
      ).toEqual([
        `All (${all})`,
        `Services (${services})`,
        `Env Groups (${envgroups})`,
      ]);
      for (const part of ["row", "slot", "switcher", "actions"] as const) {
        expect(ready[part]).not.toHaveClass("flex-wrap");
        // The frame lays out the same row around its one-digit pills.
        expect(frame[part].className).toBe(ready[part].className);
      }
      expect(ready.row).toHaveClass("flex", "items-center", "gap-x-2");
      expect(ready.slot).toHaveClass(
        "min-w-0",
        "flex-1",
        "overflow-x-auto",
        "scrollbar-none",
      );
      expect(ready.actions).toHaveClass("shrink-0");
      for (const pill of within(ready.switcher).getAllByRole("button")) {
        expect(pill).toHaveClass("shrink-0", "whitespace-nowrap");
      }
      for (const pill of Array.from(frame.switcher.children)) {
        expect(pill).toHaveClass("shrink-0");
      }
    },
  );

  it("brings a clipped pill whole into view when it takes the focus", async () => {
    const scrollIntoView = vi.mocked(Element.prototype.scrollIntoView);
    scrollIntoView.mockClear();
    const user = userEvent.setup();
    const { slot } = parts(
      header(
        <EnvironmentResourceSwitcher
          filter="all"
          counts={{ all: 120, services: 100, envgroups: 20 }}
          onChange={vi.fn()}
        />,
      ),
    );
    expect(slot).toHaveClass("scroll-px-1");
    await user.tab();
    await user.tab();
    await user.tab();
    const pill = screen.getByRole("button", { name: "Env Groups (20)" });
    expect(pill).toHaveFocus();
    expect(scrollIntoView).toHaveBeenLastCalledWith({
      block: "nearest",
      inline: "nearest",
    });
    expect(scrollIntoView.mock.contexts.at(-1)).toBe(pill);
  });
});
